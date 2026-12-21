// Azad — medyait · designed by Saeed

package scan

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"
)

func local(netip.Addr) bool { return true }

// start runs a TLS server. mode: "h2" (TLS1.3+h2), "tls12", "noh2".
func start(t *testing.T, mode string) (*httptest.Server, *x509.CertPool, int) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	srv.TLS = &tls.Config{}
	switch mode {
	case "h2":
		srv.EnableHTTP2 = true
	case "tls12":
		srv.EnableHTTP2 = true
		srv.TLS.MaxVersion = tls.VersionTLS12
	case "noh2":
		srv.TLS.NextProtos = []string{"http/1.1"}
	}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	_, p, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(p)
	return srv, pool, port
}

func scanner(pool *x509.CertPool) *Scanner {
	return &Scanner{Timeout: 3 * time.Second, AllowIP: local, RootCAs: pool,
		Resolve: func(ctx context.Context, h string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
		}}
}

func TestProbeFeasible(t *testing.T) {
	_, pool, port := start(t, "h2")
	r := scanner(pool).Probe(context.Background(), "example.com:"+strconv.Itoa(port), "")
	if !r.Feasible || r.TLS != "TLS 1.3" || r.ALPN != "h2" || !r.CertOK || r.Error != "" {
		t.Fatalf("%+v", r)
	}
	if r.SNI != "example.com" || r.ChainLen != 1 || r.ChainBytes < 200 || r.DaysLeft < 1 || r.Subject == "" || r.NotAfter == 0 || r.IP != "127.0.0.1" {
		t.Fatalf("details missing: %+v", r)
	}
}

func TestProbeNotFeasible(t *testing.T) {
	_, pool, port := start(t, "tls12")
	r := scanner(pool).Probe(context.Background(), "example.com:"+strconv.Itoa(port), "")
	if r.Feasible || r.TLS != "TLS 1.2" || len(r.Reasons) == 0 || !strings.Contains(r.Reasons[0], "TLS 1.3") {
		t.Fatalf("tls1.2-only server must not be feasible: %+v", r)
	}
	_, pool, port = start(t, "noh2")
	r = scanner(pool).Probe(context.Background(), "example.com:"+strconv.Itoa(port), "")
	if r.Feasible || r.TLS != "TLS 1.3" || len(r.Reasons) == 0 || !strings.Contains(r.Reasons[0], "h2") {
		t.Fatalf("server without h2 must not be feasible: %+v", r)
	}
}

func TestProbeCertWarnings(t *testing.T) {
	_, _, port := start(t, "h2")
	// untrusted root: still usable, but flagged
	r := scanner(x509.NewCertPool()).Probe(context.Background(), "example.com:"+strconv.Itoa(port), "")
	if !r.Feasible || r.CertOK || len(r.Warnings) == 0 {
		t.Fatalf("%+v", r)
	}
	// wrong SNI for the certificate
	_, pool, port := start(t, "h2")
	r = scanner(pool).Probe(context.Background(), "127.0.0.1:"+strconv.Itoa(port), "other.test")
	if !r.Feasible || r.CertOK || r.SNI != "other.test" || len(r.Warnings) == 0 {
		t.Fatalf("%+v", r)
	}
}

func TestProbeErrors(t *testing.T) {
	s := scanner(nil)
	for _, bad := range []string{"", "bad host", "a b.com", "host:99999", "host:0", "host:abc", "http://", "exa$mple.com", strings.Repeat("a", 300) + ".com", "a..b.com"} {
		if r := s.Probe(context.Background(), bad, ""); r.Error == "" || r.Feasible {
			t.Errorf("%q was accepted: %+v", bad, r)
		}
	}
	// closed port
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	_, p, _ := net.SplitHostPort(ln.Addr().String())
	ln.Close()
	if r := s.Probe(context.Background(), "example.com:"+p, ""); r.Error == "" || r.Feasible {
		t.Errorf("closed port: %+v", r)
	}
	// a server that accepts and never answers must time out, not hang
	ln, _ = net.Listen("tcp", "127.0.0.1:0")
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			defer c.Close()
		}
	}()
	_, p, _ = net.SplitHostPort(ln.Addr().String())
	s.Timeout = 500 * time.Millisecond
	t0 := time.Now()
	if r := s.Probe(context.Background(), "example.com:"+p, ""); r.Error == "" || time.Since(t0) > 5*time.Second {
		t.Errorf("silent server: %+v after %v", r, time.Since(t0))
	}
}

func TestPublicIPGuard(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "127.8.8.8", "10.0.0.1", "172.16.5.5", "192.168.1.1", "169.254.169.254", "100.64.0.1", "0.0.0.0", "224.0.0.1",
		"::1", "::", "fe80::1", "fd00:ec2::254", "fc00::1", "::ffff:127.0.0.1", "::ffff:10.1.2.3", "64:ff9b::a00:1", "2002:a00:1::1", "198.18.0.1", "240.0.0.1", "ff02::1"} {
		if PublicIP(netip.MustParseAddr(ip)) {
			t.Errorf("%s must not be allowed", ip)
		}
	}
	for _, ip := range []string{"8.8.8.8", "1.1.1.1", "13.107.42.14", "2606:4700:4700::1111", "::ffff:8.8.8.8"} {
		if !PublicIP(netip.MustParseAddr(ip)) {
			t.Errorf("%s must be allowed", ip)
		}
	}
	// default policy: internal targets never reach the network
	s := &Scanner{Timeout: time.Second}
	for _, tg := range []string{"127.0.0.1:443", "169.254.169.254:80", "[::1]:443", "10.0.0.5", "192.168.0.1:8443", "::ffff:127.0.0.1"} {
		r := s.Probe(context.Background(), tg, "x.test")
		if r.Error == "" || !strings.Contains(r.Error, "not allowed") || r.Feasible {
			t.Errorf("%s: %+v", tg, r)
		}
	}
	// a name that resolves to a mix: only the public address may be used
	s = &Scanner{Timeout: time.Second, Resolve: func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("10.0.0.1"), netip.MustParseAddr("8.8.8.8")}, nil
	}}
	if ip, err := s.resolve(context.Background(), "mixed.test"); err != nil || ip.String() != "8.8.8.8" {
		t.Errorf("mixed: %v %v", ip, err)
	}
	s.Resolve = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("192.168.1.1")}, nil
	}
	if _, err := s.resolve(context.Background(), "internal.test"); err == nil {
		t.Error("a name that only resolves to a private address was allowed")
	}
}

func TestParseTarget(t *testing.T) {
	ok := map[string][2]string{
		"www.Microsoft.com":               {"www.microsoft.com", "443"},
		"https://example.com:8443/path?x": {"example.com", "8443"},
		"[2606:4700::1]:2053":             {"2606:4700::1", "2053"},
		"1.2.3.4":                         {"1.2.3.4", "443"},
	}
	for in, want := range ok {
		h, p, err := ParseTarget(in)
		if err != nil || h != want[0] || strconv.Itoa(p) != want[1] {
			t.Errorf("%q → %q %d %v", in, h, p, err)
		}
	}
}

func TestManyAndRank(t *testing.T) {
	_, pool, p1 := start(t, "h2")
	_, _, p2 := start(t, "tls12")
	s := scanner(pool)
	in := []string{"example.com:" + strconv.Itoa(p2), "example.com:" + strconv.Itoa(p1), "bad host"}
	rs := s.Many(context.Background(), in, "")
	if len(rs) != 3 || rs[0].Feasible || !rs[1].Feasible || rs[2].Error == "" || rs[1].Port != p1 {
		t.Fatalf("order or results wrong: %+v", rs)
	}
	got := Rank([]Result{{Target: "c", Feasible: true, LatencyMs: 90}, {Target: "x"}, {Target: "a", Feasible: true, LatencyMs: 10}, {Target: "b", Feasible: true, LatencyMs: 50}}, 2)
	if len(got) != 2 || got[0].Target != "a" || got[1].Target != "b" {
		t.Fatalf("%+v", got)
	}
	if len(Candidates) < 20 {
		t.Fatal("candidate list too short")
	}
	seen := map[string]bool{}
	for _, c := range Candidates {
		if _, _, err := ParseTarget(c); err != nil || seen[c] {
			t.Errorf("bad or duplicate candidate %q", c)
		}
		seen[c] = true
	}
}
