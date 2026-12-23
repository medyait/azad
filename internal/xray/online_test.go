// Azad — MedyaIT · designed by Saeed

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

func TestParseOnline(t *testing.T) {
	m, err := parseOnline([]byte(`{"users":[{"email":"a@x","ips":[{"ip":"1.2.3.4","lastSeen":1797382651},{"ip":"5.6.7.8","lastSeen":"1797382600"}]}]}`))
	if err != nil || len(m["a@x"]) != 2 || m["a@x"][1].LastSeen != 1797382600 {
		t.Fatalf("bad parse: %v %v", m, err)
	}
	if m, err := parseOnline([]byte(`{}`)); err != nil || len(m) != 0 {
		t.Fatalf("empty should parse: %v %v", m, err)
	}
}

func nonLoopbackIP() string {
	as, _ := net.InterfaceAddrs()
	for _, a := range as {
		if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && n.IP.To4() != nil {
			return n.IP.String()
		}
	}
	return ""
}

// Real Xray: a user downloading through the proxy must show up online with their source IP,
// and traffic stats must be non-zero while the download runs.
func TestLiveOnline(t *testing.T) {
	bin := os.Getenv("XRAY_TEST_BIN")
	host := nonLoopbackIP()
	if bin == "" || host == "" {
		t.Skip("needs XRAY_TEST_BIN and a non-loopback IPv4")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 missing")
	}
	dir := t.TempDir()
	uuid := "cccccccc-2222-4333-8444-555555555555"
	inbs := []store.Inbound{{ID: 6, Port: 20448, Protocol: "vmess", Network: "ws", Security: "none", Path: "/x", Enable: true}}
	cfg, _ := Build(inbs, []store.Client{{ID: 1, InboundID: 6, Email: "online@x", UUID: uuid, Enable: true}}, "", "", time.Now().Unix())
	// TEST ONLY: Xray blocks private targets by default; allow our local download server.
	cfg = []byte(strings.Replace(string(cfg), `"protocol": "freedom"`, `"protocol": "freedom", "settings": {"finalRules": [{"action": "allow"}]}`, 1))
	cfg = []byte(strings.Replace(string(cfg), "geoip:private", "203.0.113.0/24", 1))
	m := &Manager{Bin: bin, Dir: dir, APIAddr: "127.0.0.1:10085"}
	sp := filepath.Join(dir, "s.json")
	_ = os.WriteFile(sp, cfg, 0o600)
	if err := m.startLocked(sp); err != nil {
		t.Fatal(err)
	}
	defer m.Stop()
	if m.Pid() == 0 {
		t.Fatal("Pid() should be set while running")
	}
	client := `{"inbounds":[{"listen":"127.0.0.1","port":20800,"protocol":"socks"}],"outbounds":[{"protocol":"vmess","settings":{"vnext":[{"address":"` + host + `","port":20448,"users":[{"id":"` + uuid + `","security":"auto"}]}]},"streamSettings":{"network":"ws","wsSettings":{"path":"/x"}}}]}`
	cp := filepath.Join(dir, "c.json")
	_ = os.WriteFile(cp, []byte(client), 0o600)
	cc := exec.Command(bin, "run", "-c", cp)
	cc.Env = m.env()
	_ = cc.Start()
	defer func() { _ = cc.Process.Kill(); _ = cc.Wait() }()
	_ = os.WriteFile(filepath.Join(dir, "big.bin"), make([]byte, 40<<20), 0o600)
	web := exec.Command("python3", "-m", "http.server", "18081", "--bind", "0.0.0.0", "--directory", dir)
	_ = web.Start()
	defer func() { _ = web.Process.Kill(); _ = web.Wait() }()
	time.Sleep(2 * time.Second)
	dl := exec.Command("curl", "-s", "-o", "/dev/null", "--limit-rate", "2M", "-m", "20", "--socks5-hostname", "127.0.0.1:20800", "http://"+host+":18081/big.bin")
	_ = dl.Start()
	defer func() { _ = dl.Process.Kill(); _ = dl.Wait() }()
	time.Sleep(4 * time.Second)

	on, err := m.OnlineIPs()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("online: %v", on)
	ips := on["online@x"]
	if len(ips) == 0 || ips[0].IP != host {
		t.Fatalf("expected online@x from %s, got %v", host, on)
	}
	st, err := m.QueryStats()
	if err != nil || st["online@x"][1] == 0 {
		t.Fatalf("expected downlink traffic while downloading: %v %v", st, err)
	}
	t.Logf("downlink bytes in window: %d", st["online@x"][1])

	_ = dl.Process.Kill()
	time.Sleep(26 * time.Second) // Xray drops idle IPs after ~20s
	on, _ = m.OnlineIPs()
	if len(on["online@x"]) != 0 {
		t.Fatalf("user should be offline after idle, still: %v", on)
	}
}
