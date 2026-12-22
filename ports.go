package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// PortService checks whether TCP ports accept connections.
type PortService struct{}

const maxPortsPerCheck = 1024

// PortCheck is what the user asked for.
type PortCheck struct {
	Host      string `json:"host"`
	Ports     string `json:"ports"` // e.g. "22,80,443,8000-8010"
	TimeoutMs int    `json:"timeoutMs"`
}

// PortResult is one port's state.
type PortResult struct {
	Port    int     `json:"port"`
	Open    bool    `json:"open"`
	Service string  `json:"service"`
	RTT     float64 `json:"rtt"`
	Detail  string  `json:"detail"` // "open", "closed", "filtered"
}

// PortReport is the whole result.
type PortReport struct {
	Host    string       `json:"host"`
	IP      string       `json:"ip"`
	Results []PortResult `json:"results"`
	Elapsed float64      `json:"elapsed"` // ms
}

// CommonPorts is the preset list shown in the UI.
func (s *PortService) CommonPorts() string {
	return "21,22,23,25,53,80,110,143,443,445,465,587,993,995,1433,3306,3389,5432,5900,6379,8080,8443"
}

// Check connects to each port concurrently.
func (s *PortService) Check(req PortCheck) (PortReport, error) {
	host := strings.TrimSpace(req.Host)
	host = strings.TrimPrefix(strings.TrimPrefix(host, "https://"), "http://")
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	if host == "" {
		return PortReport{}, errors.New("enter a hostname or IP address")
	}
	ports, err := parsePorts(req.Ports)
	if err != nil {
		return PortReport{}, err
	}
	timeout := time.Duration(req.TimeoutMs) * time.Millisecond
	if timeout <= 0 || timeout > 10*time.Second {
		timeout = 1500 * time.Millisecond
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
	cancel()
	if err != nil || len(ips) == 0 {
		return PortReport{}, fmt.Errorf("could not resolve %q", host)
	}
	ip := ips[0]
	for _, candidate := range ips {
		if candidate.To4() != nil {
			ip = candidate
			break
		}
	}

	start := time.Now()
	results := make([]PortResult, len(ports))
	sem := make(chan struct{}, 128)
	var wg sync.WaitGroup
	for i, p := range ports {
		wg.Add(1)
		sem <- struct{}{}
		go func(i, p int) {
			defer wg.Done()
			defer func() { <-sem }()
			results[i] = probe(ip, p, timeout)
		}(i, p)
	}
	wg.Wait()

	return PortReport{
		Host:    host,
		IP:      ip.String(),
		Results: results,
		Elapsed: ms(time.Since(start)),
	}, nil
}

func probe(ip net.IP, port int, timeout time.Duration) PortResult {
	r := PortResult{Port: port, Service: serviceName(port)}
	start := time.Now()
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(ip.String(), strconv.Itoa(port)), timeout)
	if err == nil {
		conn.Close()
		r.Open, r.Detail, r.RTT = true, "open", ms(time.Since(start))
		return r
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		r.Detail = "filtered"
	} else {
		r.Detail = "closed"
	}
	return r
}

func parsePorts(spec string) ([]int, error) {
	seen := map[int]bool{}
	var out []int
	add := func(p int) error {
		if p < 1 || p > 65535 {
			return fmt.Errorf("port %d is out of range (1-65535)", p)
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
		if len(out) > maxPortsPerCheck {
			return fmt.Errorf("too many ports: check at most %d at a time", maxPortsPerCheck)
		}
		return nil
	}
	for _, part := range strings.FieldsFunc(spec, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		if lo, hi, ok := strings.Cut(part, "-"); ok {
			a, err1 := strconv.Atoi(strings.TrimSpace(lo))
			b, err2 := strconv.Atoi(strings.TrimSpace(hi))
			if err1 != nil || err2 != nil || a > b {
				return nil, fmt.Errorf("invalid range %q", part)
			}
			if b-a >= maxPortsPerCheck {
				return nil, fmt.Errorf("too many ports: check at most %d at a time", maxPortsPerCheck)
			}
			for p := a; p <= b; p++ {
				if err := add(p); err != nil {
					return nil, err
				}
			}
			continue
		}
		p, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			return nil, fmt.Errorf("invalid port %q", part)
		}
		if err := add(p); err != nil {
			return nil, err
		}
	}
	if len(out) == 0 {
		return nil, errors.New("enter at least one port, e.g. 80,443 or 8000-8010")
	}
	sort.Ints(out)
	return out, nil
}

var wellKnownPorts = map[int]string{
	20: "FTP data", 21: "FTP", 22: "SSH", 23: "Telnet", 25: "SMTP", 53: "DNS",
	67: "DHCP", 69: "TFTP", 80: "HTTP", 110: "POP3", 123: "NTP", 135: "MS RPC",
	137: "NetBIOS", 139: "NetBIOS", 143: "IMAP", 161: "SNMP", 389: "LDAP",
	443: "HTTPS", 445: "SMB", 465: "SMTPS", 514: "Syslog", 587: "SMTP submission",
	631: "IPP", 636: "LDAPS", 853: "DNS over TLS", 873: "rsync", 993: "IMAPS",
	995: "POP3S", 1080: "SOCKS", 1194: "OpenVPN", 1433: "SQL Server",
	1521: "Oracle", 1723: "PPTP", 1883: "MQTT", 2049: "NFS", 2375: "Docker",
	2376: "Docker TLS", 3000: "Dev server", 3306: "MySQL", 3389: "Remote Desktop",
	5000: "Dev server", 5060: "SIP", 5173: "Vite", 5222: "XMPP", 5432: "PostgreSQL",
	5672: "AMQP", 5900: "VNC", 5985: "WinRM", 5986: "WinRM HTTPS", 6379: "Redis",
	6443: "Kubernetes API", 8000: "HTTP alt", 8080: "HTTP proxy", 8443: "HTTPS alt",
	8883: "MQTT TLS", 9000: "HTTP alt", 9090: "Prometheus", 9200: "Elasticsearch",
	11211: "Memcached", 25565: "Minecraft", 27017: "MongoDB", 51820: "WireGuard",
}

func serviceName(port int) string { return wellKnownPorts[port] }
