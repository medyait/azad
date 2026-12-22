package xray

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func probeManager(t *testing.T) *Manager {
	bin := os.Getenv("XRAY_TEST_BIN")
	if bin == "" {
		t.Skip("XRAY_TEST_BIN not set")
	}
	return &Manager{Bin: bin, Dir: t.TempDir(), APIAddr: "127.0.0.1:10085"}
}

// The probe machinery (throw-away core, SOCKS port, fetch, parse, clean-up) with a plain "freedom"
// outbound and a local page that looks like Cloudflare's trace.
func TestProbeFetchesThroughTheCore(t *testing.T) {
	m := probeManager(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("fl=1\nip=203.0.113.9\ncolo=LHR\nloc=GB\nwarp=on\n"))
	}))
	defer srv.Close()
	rep := m.probe(context.Background(), map[string]any{"protocol": "freedom", "tag": "warp"}, []string{srv.URL, srv.URL + "/x"}, WarpReport{})
	if !rep.OK || rep.IP != "203.0.113.9" || rep.Warp != "on" || rep.Loc != "GB" || rep.Colo != "LHR" || rep.DNS != "ok" {
		t.Fatalf("%+v", rep)
	}
	left, _ := os.ReadDir(m.Dir)
	if len(left) != 0 {
		t.Fatalf("the throw-away core must clean up after itself: %v", left)
	}
}

func TestProbeReportsADeadTunnel(t *testing.T) {
	m := probeManager(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ip=1.2.3.4\n")) }))
	defer srv.Close()
	// a black hole stands in for a tunnel that never completes its handshake
	start := time.Now()
	rep := m.probe(context.Background(), map[string]any{"protocol": "blackhole", "tag": "warp"}, []string{srv.URL}, WarpReport{})
	if rep.OK || rep.Step != "tunnel" || !strings.Contains(rep.Error, "nothing came back") {
		t.Fatalf("%+v", rep)
	}
	if time.Since(start) > 20*time.Second {
		t.Fatalf("took %s", time.Since(start))
	}
}

func TestProbeReportsABrokenConfig(t *testing.T) {
	m := probeManager(t)
	rep := m.probe(context.Background(), map[string]any{"protocol": "wireguard", "tag": "warp", "settings": map[string]any{"secretKey": "not-a-key"}}, []string{"http://127.0.0.1:1/"}, WarpReport{})
	if rep.OK || (rep.Step != "config" && rep.Step != "start") || rep.Error == "" {
		t.Fatalf("%+v", rep)
	}
}
