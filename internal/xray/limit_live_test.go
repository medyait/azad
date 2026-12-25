// Azad — MedyaIT · designed by Saeed

package xray

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"azad/internal/store"
)

// Real Xray: a source-IP ban for one user must block new connections from that IP, leave other
// sources alone, and disappear again after the ban is gone.
func TestLiveBan(t *testing.T) {
	bin := os.Getenv("XRAY_TEST_BIN")
	host := nonLoopbackIP()
	if bin == "" || host == "" {
		t.Skip("needs XRAY_TEST_BIN and a non-loopback IPv4")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 missing")
	}
	dir := t.TempDir()
	uuid := "dddddddd-2222-4333-8444-555555555555"
	inbs := []store.Inbound{{ID: 7, Port: 20449, Protocol: "vmess", Network: "ws", Security: "none", Path: "/x", Enable: true}}
	cfg, _ := Build(inbs, []store.Client{{ID: 1, InboundID: 7, Email: "ban@x", UUID: uuid, Enable: true}}, "", "", time.Now().Unix())
	// TEST ONLY: allow our local web server (Xray blocks private targets by default).
	cfg = []byte(strings.Replace(string(cfg), `"protocol": "freedom"`, `"protocol": "freedom", "settings": {"finalRules": [{"action": "allow"}]}`, 1))
	cfg = []byte(strings.Replace(string(cfg), "geoip:private", "203.0.113.0/24", 1))
	m := &Manager{Bin: bin, Dir: dir, APIAddr: "127.0.0.1:10085"}
	sp := filepath.Join(dir, "s.json")
	_ = os.WriteFile(sp, cfg, 0o600)
	if err := m.startLocked(sp); err != nil {
		t.Fatal(err)
	}
	defer m.Stop()
	client := `{"inbounds":[{"listen":"127.0.0.1","port":20801,"protocol":"socks"}],"outbounds":[{"protocol":"vmess","settings":{"vnext":[{"address":"` + host + `","port":20449,"users":[{"id":"` + uuid + `","security":"auto"}]}]},"streamSettings":{"network":"ws","wsSettings":{"path":"/x"}}}]}`
	cp := filepath.Join(dir, "c.json")
	_ = os.WriteFile(cp, []byte(client), 0o600)
	cc := exec.Command(bin, "run", "-c", cp)
	cc.Env = m.env()
	_ = cc.Start()
	defer func() { _ = cc.Process.Kill(); _ = cc.Wait() }()
	_ = os.WriteFile(filepath.Join(dir, "ok.txt"), []byte("ok"), 0o600)
	web := exec.Command("python3", "-m", "http.server", "18082", "--bind", "0.0.0.0", "--directory", dir)
	_ = web.Start()
	defer func() { _ = web.Process.Kill(); _ = web.Wait() }()
	time.Sleep(2 * time.Second)

	fetch := func() bool {
		cmd := exec.Command("curl", "-s", "-m", "5", "--socks5-hostname", "127.0.0.1:20801", "http://"+host+":18082/ok.txt")
		cmd.Env = []string{"PATH=" + os.Getenv("PATH")} // no *_proxy / no_proxy from the environment
		out, _ := cmd.Output()
		return string(out) == "ok"
	}
	if !fetch() {
		t.Fatal("baseline: the proxy should work before any ban")
	}
	other := SrcBan{Email: "ban@x", Source: "198.51.100.7"}
	if err := m.SetBans([]SrcBan{other}); err != nil {
		t.Fatal(err)
	}
	if !fetch() {
		t.Fatal("a ban for a different source IP must not affect this connection")
	}
	mine := SrcBan{Email: "ban@x", Source: host}
	if err := m.SetBans([]SrcBan{other, mine}); err != nil {
		t.Fatal(err)
	}
	if fetch() {
		t.Fatal("ban on this source IP did not block new connections")
	}
	if err := m.SetBans([]SrcBan{other}); err != nil {
		t.Fatal(err)
	}
	if !fetch() {
		t.Fatal("connection should work again after the ban is gone")
	}
	// a rule for another user must not block this one
	if err := m.SetBans([]SrcBan{{Email: "someone@else", Source: host}}); err != nil {
		t.Fatal(err)
	}
	if !fetch() {
		t.Fatal("ban for a different user must not affect this user")
	}
	// the control port and the stats must still work after all the rule changes
	if _, err := m.QueryStats(); err != nil {
		t.Fatalf("stats broke after rule changes: %v", err)
	}
	// removing a rule that is already gone must not fail
	if err := m.SetBans([]SrcBan{other}); err != nil {
		t.Fatalf("removing an absent rule: %v", err)
	}
}
