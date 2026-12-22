package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// NetInfoService reports the machine's network adapters and public IP.
type NetInfoService struct{}

// Adapter describes one network interface.
type Adapter struct {
	Index       uint32   `json:"index"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Type        string   `json:"type"`
	Up          bool     `json:"up"`
	MAC         string   `json:"mac"`
	MTU         uint32   `json:"mtu"`
	SpeedMbps   uint64   `json:"speedMbps"`
	IPv4        []string `json:"ipv4"`
	IPv6        []string `json:"ipv6"`
	Gateways    []string `json:"gateways"`
	DNS         []string `json:"dns"`
	DNSSuffix   string   `json:"dnsSuffix"`
	DHCP        bool     `json:"dhcp"`
	Primary     bool     `json:"primary"`
}

// Overview is the summary shown on the first page.
type Overview struct {
	Hostname string    `json:"hostname"`
	LocalIP  string    `json:"localIp"`
	Gateway  string    `json:"gateway"`
	DNS      []string  `json:"dns"`
	Adapters []Adapter `json:"adapters"`
}

// PublicIP holds the addresses seen from the internet.
type PublicIP struct {
	IPv4 string `json:"ipv4"`
	IPv6 string `json:"ipv6"`
}

// GetOverview returns the hostname, the primary addresses and every adapter.
func (s *NetInfoService) GetOverview() (Overview, error) {
	adapters, err := listAdapters()
	if err != nil {
		return Overview{}, err
	}
	host, _ := os.Hostname()
	ov := Overview{Hostname: host, Adapters: adapters}
	for _, a := range adapters {
		if a.Primary {
			if len(a.IPv4) > 0 {
				ov.LocalIP = stripPrefix(a.IPv4[0])
			}
			if len(a.Gateways) > 0 {
				ov.Gateway = a.Gateways[0]
			}
			ov.DNS = a.DNS
			break
		}
	}
	return ov, nil
}

// GetPublicIP asks ipify which IPv4 and IPv6 addresses the internet sees.
func (s *NetInfoService) GetPublicIP() (PublicIP, error) {
	var (
		out PublicIP
		wg  sync.WaitGroup
		e4  error
	)
	wg.Add(2)
	go func() { defer wg.Done(); out.IPv4, e4 = fetchIP("https://api.ipify.org?format=json") }()
	go func() { defer wg.Done(); out.IPv6, _ = fetchIP("https://api6.ipify.org?format=json") }()
	wg.Wait()
	if out.IPv4 == "" && out.IPv6 == "" {
		if e4 == nil {
			e4 = errors.New("no response")
		}
		return out, fmt.Errorf("could not reach ipify.org: %w", e4)
	}
	return out, nil
}

func fetchIP(url string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("User-Agent", "Periscope/"+version)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var body struct {
		IP string `json:"ip"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", err
	}
	return body.IP, nil
}

// primaryLocalIP returns the IPv4 address of the adapter that has the default route.
func primaryLocalIP() string {
	adapters, err := listAdapters()
	if err != nil {
		return ""
	}
	for _, a := range adapters {
		if a.Primary && len(a.IPv4) > 0 {
			return stripPrefix(a.IPv4[0])
		}
	}
	return ""
}

// systemDNSServers returns the DNS servers of the primary adapter, IPv4 first.
func systemDNSServers() []string {
	adapters, err := listAdapters()
	if err != nil {
		return nil
	}
	for _, a := range adapters {
		if a.Primary && len(a.DNS) > 0 {
			return a.DNS
		}
	}
	for _, a := range adapters {
		if a.Up && len(a.DNS) > 0 {
			return a.DNS
		}
	}
	return nil
}

func stripPrefix(cidr string) string {
	if i := strings.IndexByte(cidr, '/'); i >= 0 {
		return cidr[:i]
	}
	return cidr
}

func listAdapters() ([]Adapter, error) {
	const ipAdapterDHCPEnabled = 0x4
	const flags = windows.GAA_FLAG_INCLUDE_GATEWAYS | windows.GAA_FLAG_INCLUDE_PREFIX
	size := uint32(15 * 1024)
	var buf []byte
	for range 4 {
		buf = make([]byte, size)
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, flags, 0,
			(*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])), &size)
		if err == nil {
			break
		}
		if err != windows.ERROR_BUFFER_OVERFLOW {
			return nil, fmt.Errorf("GetAdaptersAddresses: %w", err)
		}
	}

	var out []Adapter
	for aa := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])); aa != nil; aa = aa.Next {
		if aa.IfType == windows.IF_TYPE_SOFTWARE_LOOPBACK {
			continue
		}
		a := Adapter{
			Index:       aa.IfIndex,
			Name:        windows.UTF16PtrToString(aa.FriendlyName),
			Description: windows.UTF16PtrToString(aa.Description),
			Type:        ifTypeName(aa.IfType),
			Up:          aa.OperStatus == windows.IfOperStatusUp,
			MTU:         aa.Mtu,
			DNSSuffix:   windows.UTF16PtrToString(aa.DnsSuffix),
			DHCP:        aa.Flags&ipAdapterDHCPEnabled != 0,
		}
		if aa.TransmitLinkSpeed != ^uint64(0) {
			a.SpeedMbps = aa.TransmitLinkSpeed / 1_000_000
		}
		if aa.PhysicalAddressLength > 0 {
			a.MAC = net.HardwareAddr(aa.PhysicalAddress[:aa.PhysicalAddressLength]).String()
		}
		for u := aa.FirstUnicastAddress; u != nil; u = u.Next {
			ip := u.Address.IP()
			if ip == nil {
				continue
			}
			cidr := fmt.Sprintf("%s/%d", ip, u.OnLinkPrefixLength)
			if ip.To4() != nil {
				a.IPv4 = append(a.IPv4, cidr)
			} else {
				a.IPv6 = append(a.IPv6, cidr)
			}
		}
		for g := aa.FirstGatewayAddress; g != nil; g = g.Next {
			if ip := g.Address.IP(); ip != nil {
				a.Gateways = append(a.Gateways, ip.String())
			}
		}
		for d := aa.FirstDnsServerAddress; d != nil; d = d.Next {
			if ip := d.Address.IP(); ip != nil && !isSiteLocalDNS(ip) {
				a.DNS = append(a.DNS, ip.String())
			}
		}
		sortIPv4First(a.Gateways)
		sortIPv4First(a.DNS)
		out = append(out, a)
	}

	// The primary adapter is the one that is up and has an IPv4 default gateway.
	for i := range out {
		if out[i].Up && hasIPv4(out[i].Gateways) {
			out[i].Primary = true
			break
		}
	}
	// Up adapters first, then by name.
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Primary != out[j].Primary {
			return out[i].Primary
		}
		if out[i].Up != out[j].Up {
			return out[i].Up
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

// isSiteLocalDNS filters the fec0:0:0:ffff::/64 placeholders Windows reports
// when no IPv6 DNS server is configured.
func isSiteLocalDNS(ip net.IP) bool {
	return ip.To4() == nil && len(ip) == 16 && ip[0] == 0xfe && ip[1] == 0xc0
}

func hasIPv4(ips []string) bool {
	for _, s := range ips {
		if ip := net.ParseIP(s); ip != nil && ip.To4() != nil {
			return true
		}
	}
	return false
}

func sortIPv4First(ips []string) {
	sort.SliceStable(ips, func(i, j int) bool {
		a, b := net.ParseIP(ips[i]), net.ParseIP(ips[j])
		return a != nil && a.To4() != nil && (b == nil || b.To4() == nil)
	})
}

func ifTypeName(t uint32) string {
	switch t {
	case windows.IF_TYPE_ETHERNET_CSMACD:
		return "Ethernet"
	case windows.IF_TYPE_IEEE80211:
		return "Wi-Fi"
	case windows.IF_TYPE_PPP:
		return "PPP"
	case windows.IF_TYPE_TUNNEL:
		return "Tunnel"
	case 243, 244: // WWAN
		return "Mobile broadband"
	default:
		return "Other"
	}
}
