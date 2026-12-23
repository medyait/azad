package xray

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"azad/internal/store"
)

// A customer's connection goes through the real core; afterwards the server's log must not say who it was or where
// they went.
func TestNoAccessLogWithRealTraffic(t *testing.T) {
	bin := os.Getenv("XRAY_TEST_BIN")
	if bin == "" {
		t.Skip("XRAY_TEST_BIN not set")
	}
	const uuid = "4b8f2c1e-4a5d-4c3b-9f6e-1a2b3c4d5e6f"
	cfg, err := Build([]store.Inbound{{ID: 1, Port: 20471, Protocol: "vmess", Network: "ws", Security: "none", Path: "/x", Enable: true}},
		[]store.Client{{ID: 1, InboundID: 1, Email: "some-customer", UUID: uuid, Enable: true}}, "", "", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	m := New(nil, bin, t.TempDir())
	path, err := m.installConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.startLocked(path); err != nil {
		t.Fatal(err)
	}
	defer m.stopLocked()
	cf := filepath.Join(t.TempDir(), "c.json")
	_ = os.WriteFile(cf, []byte(`{"inbounds":[{"listen":"127.0.0.1","port":20472,"protocol":"dokodemo-door","settings":{"address":"visited-site.example","port":80,"network":"tcp"}}],
	"outbounds":[{"protocol":"vmess","settings":{"vnext":[{"address":"127.0.0.1","port":20471,"users":[{"id":"`+uuid+`","security":"auto"}]}]},"streamSettings":{"network":"ws","wsSettings":{"path":"/x"}}}]}`), 0o600)
	c := exec.Command(bin, "run", "-c", cf)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Process.Kill(); _ = c.Wait() }()
	time.Sleep(time.Second)
	for i := 0; i < 3; i++ {
		if conn, err := net.DialTimeout("tcp", "127.0.0.1:20472", 2*time.Second); err == nil {
			_, _ = conn.Write([]byte("GET / HTTP/1.0\r\n\r\n"))
			_ = conn.SetReadDeadline(time.Now().Add(700 * time.Millisecond))
			_, _ = conn.Read(make([]byte, 64))
			_ = conn.Close()
		} else {
			t.Fatal(err)
		}
	}
	time.Sleep(500 * time.Millisecond)
	if used, err := m.readAbs(5 * time.Second); err != nil || used["some-customer"] == [2]int64{} {
		t.Fatalf("no traffic went through the core, so this proves nothing: %v %v", used, err)
	}
	b, err := os.ReadFile(m.logPath())
	if err != nil {
		t.Fatal(err)
	}
	if s := string(b); strings.Contains(s, "visited-site") || strings.Contains(s, "some-customer") || strings.Contains(s, "accepted") {
		t.Errorf("the log says who went where:\n%s", s)
	}
}
