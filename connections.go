package main

import (
	"encoding/binary"
	"fmt"
	"net"
	"sort"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ConnectionsService lists TCP connections and listening TCP/UDP ports
// together with the process that owns each one.
type ConnectionsService struct{}

// Connection is one row of the table.
type Connection struct {
	Proto       string `json:"proto"` // TCP, TCP6, UDP, UDP6
	LocalAddr   string `json:"localAddr"`
	LocalPort   int    `json:"localPort"`
	RemoteAddr  string `json:"remoteAddr"`
	RemotePort  int    `json:"remotePort"`
	State       string `json:"state"`
	PID         uint32 `json:"pid"`
	Process     string `json:"process"`
	ServiceHint string `json:"serviceHint"`
}

var (
	procGetExtendedTcpTable = iphlpapi.NewProc("GetExtendedTcpTable")
	procGetExtendedUdpTable = iphlpapi.NewProc("GetExtendedUdpTable")
)

const (
	tcpTableOwnerPidAll = 5
	udpTableOwnerPid    = 1
)

var tcpStates = map[uint32]string{
	1: "CLOSED", 2: "LISTEN", 3: "SYN_SENT", 4: "SYN_RECEIVED", 5: "ESTABLISHED",
	6: "FIN_WAIT_1", 7: "FIN_WAIT_2", 8: "CLOSE_WAIT", 9: "CLOSING", 10: "LAST_ACK",
	11: "TIME_WAIT", 12: "DELETE_TCB",
}

// List returns every TCP and UDP endpoint.
func (s *ConnectionsService) List() ([]Connection, error) {
	names := processNames()
	var out []Connection

	for _, af := range []uint32{windows.AF_INET, windows.AF_INET6} {
		buf, err := extendedTable(procGetExtendedTcpTable, af, tcpTableOwnerPidAll)
		if err != nil {
			return nil, fmt.Errorf("reading TCP table: %w", err)
		}
		out = append(out, parseTCP(buf, af)...)

		buf, err = extendedTable(procGetExtendedUdpTable, af, udpTableOwnerPid)
		if err != nil {
			return nil, fmt.Errorf("reading UDP table: %w", err)
		}
		out = append(out, parseUDP(buf, af)...)
	}

	for i := range out {
		out[i].Process = names[out[i].PID]
		if out[i].PID == 0 {
			out[i].Process = "System Idle"
		} else if out[i].PID == 4 {
			out[i].Process = "System"
		}
		port := out[i].RemotePort
		if out[i].State == "LISTEN" || out[i].Proto[:3] == "UDP" {
			port = out[i].LocalPort
		}
		out[i].ServiceHint = serviceName(port)
	}
	sort.SliceStable(out, func(i, j int) bool {
		pi, pj := strings.ToLower(out[i].Process), strings.ToLower(out[j].Process)
		if pi != pj {
			return pi < pj
		}
		return out[i].LocalPort < out[j].LocalPort
	})
	return out, nil
}

// EndProcess terminates the process that owns a connection.
func (s *ConnectionsService) EndProcess(pid uint32) error {
	if pid <= 4 {
		return fmt.Errorf("process %d is part of Windows and can't be ended", pid)
	}
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		return fmt.Errorf("could not open process %d: %w (try running Periscope as administrator)", pid, err)
	}
	defer windows.CloseHandle(h)
	return windows.TerminateProcess(h, 1)
}

func extendedTable(proc *windows.LazyProc, af uint32, class uint32) ([]byte, error) {
	var size uint32
	proc.Call(0, uintptr(unsafe.Pointer(&size)), 0, uintptr(af), uintptr(class), 0)
	for range 4 {
		if size == 0 {
			size = 4096
		}
		size += 1024 // the table can grow between calls
		buf := make([]byte, size)
		ret, _, _ := proc.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)),
			1, uintptr(af), uintptr(class), 0)
		switch windows.Errno(ret) {
		case 0:
			return buf, nil
		case windows.ERROR_INSUFFICIENT_BUFFER:
			continue
		default:
			return nil, windows.Errno(ret)
		}
	}
	return nil, windows.ERROR_INSUFFICIENT_BUFFER
}

func netPort(v uint32) int { return int(v&0xff)<<8 | int(v>>8&0xff) }

func ip4(v uint32) string {
	b := make(net.IP, 4)
	binary.LittleEndian.PutUint32(b, v)
	return b.String()
}

func parseTCP(buf []byte, af uint32) []Connection {
	n := binary.LittleEndian.Uint32(buf)
	var out []Connection
	if af == windows.AF_INET {
		const rowSize = 24
		for i := range n {
			r := buf[4+i*rowSize:]
			u := func(k int) uint32 { return binary.LittleEndian.Uint32(r[k*4:]) }
			c := Connection{
				Proto: "TCP", State: tcpStates[u(0)],
				LocalAddr: ip4(u(1)), LocalPort: netPort(u(2)),
				RemoteAddr: ip4(u(3)), RemotePort: netPort(u(4)),
				PID: u(5),
			}
			if c.State == "LISTEN" {
				c.RemoteAddr, c.RemotePort = "", 0
			}
			out = append(out, c)
		}
		return out
	}
	const rowSize = 56
	for i := range n {
		r := buf[4+i*rowSize:]
		u := func(off int) uint32 { return binary.LittleEndian.Uint32(r[off:]) }
		c := Connection{
			Proto:      "TCP6",
			LocalAddr:  net.IP(append([]byte(nil), r[0:16]...)).String(),
			LocalPort:  netPort(u(20)),
			RemoteAddr: net.IP(append([]byte(nil), r[24:40]...)).String(),
			RemotePort: netPort(u(44)),
			State:      tcpStates[u(48)],
			PID:        u(52),
		}
		if c.State == "LISTEN" {
			c.RemoteAddr, c.RemotePort = "", 0
		}
		out = append(out, c)
	}
	return out
}

func parseUDP(buf []byte, af uint32) []Connection {
	n := binary.LittleEndian.Uint32(buf)
	var out []Connection
	if af == windows.AF_INET {
		const rowSize = 12
		for i := range n {
			r := buf[4+i*rowSize:]
			u := func(k int) uint32 { return binary.LittleEndian.Uint32(r[k*4:]) }
			out = append(out, Connection{
				Proto: "UDP", LocalAddr: ip4(u(0)), LocalPort: netPort(u(1)), PID: u(2),
			})
		}
		return out
	}
	const rowSize = 28
	for i := range n {
		r := buf[4+i*rowSize:]
		out = append(out, Connection{
			Proto:     "UDP6",
			LocalAddr: net.IP(append([]byte(nil), r[0:16]...)).String(),
			LocalPort: netPort(binary.LittleEndian.Uint32(r[20:])),
			PID:       binary.LittleEndian.Uint32(r[24:]),
		})
	}
	return out
}

// processNames maps PIDs to executable names.
func processNames() map[uint32]string {
	names := map[uint32]string{}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return names
	}
	defer windows.CloseHandle(snap)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		names[e.ProcessID] = windows.UTF16ToString(e.ExeFile[:])
	}
	return names
}
