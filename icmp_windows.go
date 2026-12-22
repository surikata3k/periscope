package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ICMP echo through iphlpapi.dll. Unlike raw sockets it works without
// administrator rights.

var (
	iphlpapi          = windows.NewLazySystemDLL("iphlpapi.dll")
	procIcmpCreate    = iphlpapi.NewProc("IcmpCreateFile")
	procIcmpClose     = iphlpapi.NewProc("IcmpCloseHandle")
	procIcmpSendEcho  = iphlpapi.NewProc("IcmpSendEcho")
	errIcmpNotCreated = errors.New("could not open an ICMP handle")
)

const (
	ipSuccess             = 0
	ipDestNetUnreachable  = 11002
	ipDestHostUnreachable = 11003
	ipDestProtUnreachable = 11004
	ipDestPortUnreachable = 11005
	ipReqTimedOut         = 11010
	ipTTLExpiredTransit   = 11013
	ipTTLExpiredReassem   = 11014
	ipGeneralFailure      = 11050
)

type ipOptionInformation struct {
	TTL         uint8
	Tos         uint8
	Flags       uint8
	OptionsSize uint8
	OptionsData uintptr
}

type icmpEchoReply struct {
	Address       uint32
	Status        uint32
	RoundTripTime uint32
	DataSize      uint16
	Reserved      uint16
	Data          uintptr
	Options       ipOptionInformation
}

// echoResult is one ICMP probe's outcome.
type echoResult struct {
	From   net.IP
	Status uint32
	RTT    time.Duration
	TTL    uint8
}

type icmpHandle uintptr

func openICMP() (icmpHandle, error) {
	h, _, _ := procIcmpCreate.Call()
	if h == 0 || h == uintptr(windows.InvalidHandle) {
		return 0, errIcmpNotCreated
	}
	return icmpHandle(h), nil
}

func (h icmpHandle) Close() { procIcmpClose.Call(uintptr(h)) }

// echo sends one ICMP echo request to an IPv4 address with the given TTL.
func (h icmpHandle) echo(dst net.IP, ttl uint8, timeout time.Duration, payload []byte) (echoResult, error) {
	ip4 := dst.To4()
	if ip4 == nil {
		return echoResult{}, fmt.Errorf("%s is not an IPv4 address", dst)
	}
	opts := ipOptionInformation{TTL: ttl}
	reply := make([]byte, int(unsafe.Sizeof(icmpEchoReply{}))+len(payload)+64)

	start := time.Now()
	n, _, callErr := procIcmpSendEcho.Call(
		uintptr(h),
		uintptr(binary.LittleEndian.Uint32(ip4)),
		uintptr(unsafe.Pointer(&payload[0])),
		uintptr(len(payload)),
		uintptr(unsafe.Pointer(&opts)),
		uintptr(unsafe.Pointer(&reply[0])),
		uintptr(len(reply)),
		uintptr(timeout.Milliseconds()),
	)
	elapsed := time.Since(start)

	r := (*icmpEchoReply)(unsafe.Pointer(&reply[0]))
	if n == 0 {
		// A TTL-expired answer may come back as a failure with the reply filled in.
		errno, _ := callErr.(windows.Errno)
		if uint32(errno) == ipTTLExpiredTransit && r.Address != 0 {
			return toResult(r, elapsed), nil
		}
		if uint32(errno) == ipReqTimedOut || errno == 0 {
			return echoResult{Status: ipReqTimedOut}, nil
		}
		return echoResult{Status: uint32(errno)}, nil
	}
	return toResult(r, elapsed), nil
}

func toResult(r *icmpEchoReply, elapsed time.Duration) echoResult {
	from := make(net.IP, 4)
	binary.LittleEndian.PutUint32(from, r.Address)
	rtt := time.Duration(r.RoundTripTime) * time.Millisecond
	if r.RoundTripTime == 0 && elapsed < time.Millisecond {
		rtt = elapsed
	}
	return echoResult{From: from, Status: r.Status, RTT: rtt, TTL: r.Options.TTL}
}

func icmpStatusText(status uint32) string {
	switch status {
	case ipSuccess:
		return "Reply"
	case ipReqTimedOut:
		return "Request timed out"
	case ipDestNetUnreachable:
		return "Destination network unreachable"
	case ipDestHostUnreachable:
		return "Destination host unreachable"
	case ipDestProtUnreachable:
		return "Destination protocol unreachable"
	case ipDestPortUnreachable:
		return "Destination port unreachable"
	case ipTTLExpiredTransit, ipTTLExpiredReassem:
		return "TTL expired in transit"
	case ipGeneralFailure:
		return "General failure"
	default:
		return fmt.Sprintf("ICMP error %d", status)
	}
}
