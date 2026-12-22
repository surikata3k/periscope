package main

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/miekg/dns"
)

// DNSService runs DNS queries against the system resolver or a chosen server.
type DNSService struct{}

// DNSQuery is what the user asked for.
type DNSQuery struct {
	Name   string `json:"name"`
	Type   string `json:"type"`   // A, AAAA, CNAME, MX, TXT, NS, SOA, PTR, SRV, CAA, ANY
	Server string `json:"server"` // empty = system DNS
}

// DNSRecord is one answer.
type DNSRecord struct {
	Section string `json:"section"` // answer, authority
	Name    string `json:"name"`
	Type    string `json:"type"`
	TTL     uint32 `json:"ttl"`
	Value   string `json:"value"`
}

// DNSResult is the full response.
type DNSResult struct {
	Server  string      `json:"server"`
	Query   string      `json:"query"`
	Type    string      `json:"type"`
	RTT     float64     `json:"rtt"` // ms
	Rcode   string      `json:"rcode"`
	Records []DNSRecord `json:"records"`
}

// DNSServerChoice is an entry in the server picker.
type DNSServerChoice struct {
	Label   string `json:"label"`
	Address string `json:"address"`
}

// RecordTypes lists the types offered in the UI.
func (s *DNSService) RecordTypes() []string {
	return []string{"A", "AAAA", "CNAME", "MX", "TXT", "NS", "SOA", "PTR", "SRV", "CAA"}
}

// Servers lists the system DNS servers plus well-known public resolvers.
func (s *DNSService) Servers() []DNSServerChoice {
	out := []DNSServerChoice{{Label: "System default", Address: ""}}
	for _, ip := range systemDNSServers() {
		out = append(out, DNSServerChoice{Label: "System (" + ip + ")", Address: ip})
	}
	return append(out,
		DNSServerChoice{Label: "Cloudflare (1.1.1.1)", Address: "1.1.1.1"},
		DNSServerChoice{Label: "Google (8.8.8.8)", Address: "8.8.8.8"},
		DNSServerChoice{Label: "Quad9 (9.9.9.9)", Address: "9.9.9.9"},
		DNSServerChoice{Label: "OpenDNS (208.67.222.222)", Address: "208.67.222.222"},
	)
}

// Lookup runs one query.
func (s *DNSService) Lookup(q DNSQuery) (DNSResult, error) {
	name := strings.TrimSpace(q.Name)
	name = strings.TrimPrefix(strings.TrimPrefix(name, "https://"), "http://")
	if i := strings.IndexAny(name, "/?#"); i >= 0 {
		name = name[:i]
	}
	if name == "" {
		return DNSResult{}, errors.New("enter a domain name or IP address")
	}
	qtype, ok := dns.StringToType[strings.ToUpper(q.Type)]
	if !ok {
		return DNSResult{}, fmt.Errorf("unknown record type %q", q.Type)
	}
	// An IP address can only be looked up in reverse.
	if ip := net.ParseIP(name); ip != nil {
		arpa, err := dns.ReverseAddr(ip.String())
		if err != nil {
			return DNSResult{}, err
		}
		name, qtype = arpa, dns.TypePTR
	}

	server := strings.TrimSpace(q.Server)
	if server == "" {
		servers := systemDNSServers()
		if len(servers) == 0 {
			return DNSResult{}, errors.New("no system DNS server found; pick one from the list")
		}
		server = servers[0]
	}
	addr := server
	if _, _, err := net.SplitHostPort(server); err != nil {
		addr = net.JoinHostPort(server, "53")
	}

	msg := new(dns.Msg)
	msg.SetQuestion(dns.Fqdn(name), qtype)
	msg.RecursionDesired = true
	msg.SetEdns0(4096, false)

	client := &dns.Client{Timeout: 4 * time.Second}
	resp, rtt, err := client.Exchange(msg, addr)
	if err == nil && resp.Truncated {
		client.Net = "tcp"
		resp, rtt, err = client.Exchange(msg, addr)
	}
	if err != nil {
		return DNSResult{}, fmt.Errorf("query to %s failed: %w", server, err)
	}

	out := DNSResult{
		Server: server,
		Query:  strings.TrimSuffix(dns.Fqdn(name), "."),
		Type:   dns.TypeToString[qtype],
		RTT:    ms(rtt),
		Rcode:  dns.RcodeToString[resp.Rcode],
	}
	for _, rr := range resp.Answer {
		out.Records = append(out.Records, toRecord("answer", rr))
	}
	for _, rr := range resp.Ns {
		out.Records = append(out.Records, toRecord("authority", rr))
	}
	return out, nil
}

func toRecord(section string, rr dns.RR) DNSRecord {
	h := rr.Header()
	value := strings.TrimPrefix(rr.String(), h.String())
	switch v := rr.(type) {
	case *dns.TXT:
		value = strings.Join(v.Txt, "")
	case *dns.MX:
		target := strings.TrimSuffix(v.Mx, ".")
		if target == "" {
			target = ". (null MX: this domain accepts no mail)"
		}
		value = fmt.Sprintf("%d %s", v.Preference, target)
	case *dns.CNAME:
		value = strings.TrimSuffix(v.Target, ".")
	case *dns.NS:
		value = strings.TrimSuffix(v.Ns, ".")
	case *dns.PTR:
		value = strings.TrimSuffix(v.Ptr, ".")
	}
	return DNSRecord{
		Section: section,
		Name:    strings.TrimSuffix(h.Name, "."),
		Type:    dns.TypeToString[h.Rrtype],
		TTL:     h.Ttl,
		Value:   strings.TrimSpace(value),
	}
}
