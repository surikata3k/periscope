package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// PingService runs ping and traceroute sessions and streams their results
// to the frontend as events.
type PingService struct {
	mu      sync.Mutex
	nextID  atomic.Uint64
	cancels map[string]context.CancelFunc
}

func NewPingService() *PingService {
	return &PingService{cancels: map[string]context.CancelFunc{}}
}

// PingOptions configures a ping session.
type PingOptions struct {
	Host       string `json:"host"`
	Count      int    `json:"count"`      // 0 = until stopped
	IntervalMs int    `json:"intervalMs"` // between probes
	TimeoutMs  int    `json:"timeoutMs"`
	Size       int    `json:"size"` // payload bytes
}

// PingReply is one probe's result.
type PingReply struct {
	Session string  `json:"session"`
	Seq     int     `json:"seq"`
	IP      string  `json:"ip"`
	OK      bool    `json:"ok"`
	RTT     float64 `json:"rtt"` // milliseconds
	TTL     int     `json:"ttl"`
	Status  string  `json:"status"`
	Time    int64   `json:"time"` // unix ms
}

// PingSummary is sent when a session ends.
type PingSummary struct {
	Session  string  `json:"session"`
	Sent     int     `json:"sent"`
	Received int     `json:"received"`
	Loss     float64 `json:"loss"` // percent
	Min      float64 `json:"min"`
	Avg      float64 `json:"avg"`
	Max      float64 `json:"max"`
	Jitter   float64 `json:"jitter"`
	Error    string  `json:"error"`
}

// TraceHop is one hop of a traceroute.
type TraceHop struct {
	Session  string    `json:"session"`
	TTL      int       `json:"ttl"`
	IP       string    `json:"ip"`
	Hostname string    `json:"hostname"`
	RTTs     []float64 `json:"rtts"` // -1 = timeout
	Reached  bool      `json:"reached"`
}

// TraceDone is sent when a traceroute ends.
type TraceDone struct {
	Session string `json:"session"`
	Reached bool   `json:"reached"`
	Error   string `json:"error"`
}

// StartResult tells the frontend which session to listen for.
type StartResult struct {
	Session string `json:"session"`
	IP      string `json:"ip"`
}

// StartPing resolves the host and starts pinging it in the background.
func (s *PingService) StartPing(opts PingOptions) (StartResult, error) {
	ip, err := resolveIPv4(opts.Host)
	if err != nil {
		return StartResult{}, err
	}
	if opts.IntervalMs < 200 {
		opts.IntervalMs = 1000
	}
	if opts.TimeoutMs <= 0 {
		opts.TimeoutMs = 2000
	}
	if opts.Size <= 0 || opts.Size > 65500 {
		opts.Size = 32
	}
	id, ctx := s.newSession()
	go s.runPing(ctx, id, ip, opts)
	return StartResult{Session: id, IP: ip.String()}, nil
}

// StartTrace resolves the host and starts a traceroute in the background.
func (s *PingService) StartTrace(host string, maxHops int) (StartResult, error) {
	ip, err := resolveIPv4(host)
	if err != nil {
		return StartResult{}, err
	}
	if maxHops <= 0 || maxHops > 64 {
		maxHops = 30
	}
	id, ctx := s.newSession()
	go s.runTrace(ctx, id, ip, maxHops)
	return StartResult{Session: id, IP: ip.String()}, nil
}

// Stop cancels a running ping or traceroute.
func (s *PingService) Stop(session string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cancel, ok := s.cancels[session]; ok {
		cancel()
		delete(s.cancels, session)
	}
}

func (s *PingService) newSession() (string, context.Context) {
	id := fmt.Sprintf("s%d", s.nextID.Add(1))
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.cancels[id] = cancel
	s.mu.Unlock()
	return id, ctx
}

func (s *PingService) finish(id string) {
	s.mu.Lock()
	if cancel, ok := s.cancels[id]; ok {
		cancel()
		delete(s.cancels, id)
	}
	s.mu.Unlock()
}

func emit(name string, data any) {
	if app := application.Get(); app != nil {
		app.Event.Emit(name, data)
	}
}

func (s *PingService) runPing(ctx context.Context, id string, ip net.IP, opts PingOptions) {
	defer s.finish(id)
	sum := PingSummary{Session: id}
	defer func() { emit("ping:done", sum) }()

	h, err := openICMP()
	if err != nil {
		sum.Error = err.Error()
		return
	}
	defer h.Close()

	payload := make([]byte, opts.Size)
	for i := range payload {
		payload[i] = byte('a' + i%23)
	}

	var rtts []float64
	ticker := time.NewTicker(time.Duration(opts.IntervalMs) * time.Millisecond)
	defer ticker.Stop()

	for seq := 1; opts.Count <= 0 || seq <= opts.Count; seq++ {
		res, err := h.echo(ip, 128, time.Duration(opts.TimeoutMs)*time.Millisecond, payload)
		if ctx.Err() != nil {
			break
		}
		sum.Sent++
		r := PingReply{Session: id, Seq: seq, IP: ip.String(), Time: time.Now().UnixMilli()}
		switch {
		case err != nil:
			r.Status = err.Error()
		case res.Status == ipSuccess:
			r.OK = true
			r.RTT = ms(res.RTT)
			r.TTL = int(res.TTL)
			r.Status = icmpStatusText(res.Status)
			sum.Received++
			rtts = append(rtts, r.RTT)
		default:
			r.Status = icmpStatusText(res.Status)
			if res.From != nil && !res.From.Equal(net.IPv4zero) {
				r.Status += " (from " + res.From.String() + ")"
			}
		}
		emit("ping:reply", r)

		if opts.Count > 0 && seq == opts.Count {
			break
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
		if ctx.Err() != nil {
			break
		}
	}
	fillStats(&sum, rtts)
}

func fillStats(sum *PingSummary, rtts []float64) {
	if sum.Sent > 0 {
		sum.Loss = round2(float64(sum.Sent-sum.Received) / float64(sum.Sent) * 100)
	}
	if len(rtts) == 0 {
		return
	}
	sum.Min, sum.Max = math.Inf(1), 0
	var total, jitter float64
	for i, v := range rtts {
		total += v
		sum.Min = math.Min(sum.Min, v)
		sum.Max = math.Max(sum.Max, v)
		if i > 0 {
			jitter += math.Abs(v - rtts[i-1])
		}
	}
	sum.Avg = round2(total / float64(len(rtts)))
	if len(rtts) > 1 {
		sum.Jitter = round2(jitter / float64(len(rtts)-1))
	}
	sum.Min, sum.Max = round2(sum.Min), round2(sum.Max)
}

func (s *PingService) runTrace(ctx context.Context, id string, dst net.IP, maxHops int) {
	defer s.finish(id)
	done := TraceDone{Session: id}
	defer func() { emit("trace:done", done) }()

	h, err := openICMP()
	if err != nil {
		done.Error = err.Error()
		return
	}
	defer h.Close()
	payload := make([]byte, 32)

	var lookups sync.WaitGroup
	defer lookups.Wait()

	for ttl := 1; ttl <= maxHops; ttl++ {
		hop := TraceHop{Session: id, TTL: ttl}
		for range 3 {
			if ctx.Err() != nil {
				return
			}
			res, err := h.echo(dst, uint8(ttl), 2*time.Second, payload)
			if err != nil || res.From == nil || res.Status == ipReqTimedOut {
				hop.RTTs = append(hop.RTTs, -1)
				continue
			}
			hop.RTTs = append(hop.RTTs, ms(res.RTT))
			if hop.IP == "" {
				hop.IP = res.From.String()
			}
			if res.Status == ipSuccess || res.From.Equal(dst) {
				hop.Reached = true
			}
		}
		emit("trace:hop", hop)

		// Resolve the router's name without holding up the next hop.
		if hop.IP != "" {
			lookups.Add(1)
			go func(h TraceHop) {
				defer lookups.Done()
				if name := reverseLookup(h.IP); name != "" {
					h.Hostname = name
					emit("trace:hop", h)
				}
			}(hop)
		}
		if hop.Reached {
			done.Reached = true
			return
		}
	}
}

func reverseLookup(ip string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	names, err := net.DefaultResolver.LookupAddr(ctx, ip)
	if err != nil || len(names) == 0 {
		return ""
	}
	return strings.TrimSuffix(names[0], ".")
}

// resolveIPv4 turns a hostname or IP into an IPv4 address.
func resolveIPv4(host string) (net.IP, error) {
	host = strings.TrimSpace(host)
	host = strings.TrimPrefix(strings.TrimPrefix(host, "https://"), "http://")
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	if host == "" {
		return nil, errors.New("enter a hostname or IP address")
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.To4() == nil {
			return nil, errors.New("IPv6 targets are not supported yet; use an IPv4 address")
		}
		return ip.To4(), nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", host)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("could not resolve %q", host)
	}
	return ips[0].To4(), nil
}

func ms(d time.Duration) float64 { return round2(float64(d) / float64(time.Millisecond)) }

func round2(v float64) float64 { return math.Round(v*100) / 100 }
