package main

import (
	"net"
	"strconv"
	"testing"
	"time"
)

func TestParsePorts(t *testing.T) {
	got, err := parsePorts("443, 80;22 8000-8002,80")
	if err != nil {
		t.Fatal(err)
	}
	want := []int{22, 80, 443, 8000, 8001, 8002}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	for _, bad := range []string{"", "0", "70000", "10-5", "abc", "1-2000"} {
		if _, err := parsePorts(bad); err == nil {
			t.Errorf("parsePorts(%q) should fail", bad)
		}
	}
}

func TestChannelOf(t *testing.T) {
	cases := map[int]int{2412: 1, 2437: 6, 2484: 14, 5180: 36, 5500: 100, 5955: 1}
	for mhz, want := range cases {
		if got, _ := channelOf(mhz); got != want {
			t.Errorf("channelOf(%d) = %d, want %d", mhz, got, want)
		}
	}
}

func TestFillStats(t *testing.T) {
	s := PingSummary{Sent: 4, Received: 3}
	fillStats(&s, []float64{10, 20, 30})
	if s.Loss != 25 || s.Min != 10 || s.Max != 30 || s.Avg != 20 || s.Jitter != 10 {
		t.Fatalf("unexpected stats: %+v", s)
	}
}

// The tests below talk to Windows APIs on the machine running them.

func TestAdapters(t *testing.T) {
	ov, err := (&NetInfoService{}).GetOverview()
	if err != nil {
		t.Fatal(err)
	}
	if len(ov.Adapters) == 0 {
		t.Fatal("no adapters")
	}
	t.Logf("host=%s local=%s gw=%s dns=%v adapters=%d", ov.Hostname, ov.LocalIP, ov.Gateway, ov.DNS, len(ov.Adapters))
}

func TestLoopbackPing(t *testing.T) {
	h, err := openICMP()
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	res, err := h.echo(net.IPv4(127, 0, 0, 1), 64, time.Second, make([]byte, 32))
	if err != nil || res.Status != ipSuccess {
		t.Fatalf("ping 127.0.0.1: err=%v status=%s", err, icmpStatusText(res.Status))
	}
	if !res.From.Equal(net.IPv4(127, 0, 0, 1)) {
		t.Fatalf("reply from %s", res.From)
	}
}

func TestConnections(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	conns, err := (&ConnectionsService{}).List()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range conns {
		if c.Proto == "TCP" && c.LocalPort == port && c.State == "LISTEN" {
			if c.LocalAddr != "127.0.0.1" || c.Process == "" {
				t.Fatalf("bad row: %+v", c)
			}
			t.Logf("found our listener: %+v (of %d rows)", c, len(conns))
			return
		}
	}
	t.Fatalf("listener on %d not found in %d rows", port, len(conns))
}

func TestLocalPortCheck(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	rep, err := (&PortService{}).Check(PortCheck{Host: "127.0.0.1", Ports: strconv.Itoa(port) + ",1", TimeoutMs: 500})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rep.Results {
		if r.Port == port && !r.Open {
			t.Fatalf("port %d should be open", port)
		}
		if r.Port == 1 && r.Open {
			t.Fatal("port 1 should be closed")
		}
	}
}

func TestWifi(t *testing.T) {
	st, err := (&WifiService{}).Status()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("wifi: %+v", st)
}

