// Azad — MedyaIT · designed by Saeed

package live

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"azad/internal/store"
	"azad/internal/xray"
)

func hostIP() string {
	as, _ := net.InterfaceAddrs()
	for _, a := range as {
		if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && n.IP.To4() != nil {
			return n.IP.String()
		}
	}
	return ""
}

// Real Xray + real traffic: the tracker must report the user online, with IP and non-zero speed.
func TestTrackerLive(t *testing.T) {
	bin, host := os.Getenv("XRAY_TEST_BIN"), hostIP()
	if bin == "" || host == "" {
		t.Skip("needs XRAY_TEST_BIN and a non-loopback IPv4")
	}
	dir := t.TempDir()
	uuid := "dddddddd-2222-4333-8444-555555555555"
	inbs := []store.Inbound{{ID: 6, Port: 20448, Protocol: "vmess", Network: "ws", Security: "none", Path: "/x", Enable: true}}
	cfg, _ := xray.Build(inbs, []store.Client{{ID: 1, InboundID: 6, Email: "tracker@x", UUID: uuid, Enable: true}}, "", "", time.Now().Unix())
	cfg = []byte(strings.Replace(string(cfg), `"protocol": "freedom"`, `"protocol": "freedom", "settings": {"finalRules": [{"action": "allow"}]}`, 1)) // TEST ONLY
	cfg = []byte(strings.Replace(string(cfg), "geoip:private", "203.0.113.0/24", 1))
	sp := filepath.Join(dir, "s.json")
	_ = os.WriteFile(sp, cfg, 0o600)
	m := xray.New(nil, bin, dir)
	if err := m.StartFile(sp); err != nil {
		t.Fatal(err)
	}
	defer m.Stop()
	client := `{"inbounds":[{"listen":"127.0.0.1","port":20800,"protocol":"socks"}],"outbounds":[{"protocol":"vmess","settings":{"vnext":[{"address":"` + host + `","port":20448,"users":[{"id":"` + uuid + `","security":"auto"}]}]},"streamSettings":{"network":"ws","wsSettings":{"path":"/x"}}}]}`
	cp := filepath.Join(dir, "c.json")
	_ = os.WriteFile(cp, []byte(client), 0o600)
	cc := exec.Command(bin, "run", "-c", cp)
	_ = cc.Start()
	defer func() { _ = cc.Process.Kill(); _ = cc.Wait() }()
	_ = os.WriteFile(filepath.Join(dir, "big.bin"), make([]byte, 60<<20), 0o600)
	web := exec.Command("python3", "-m", "http.server", "18082", "--bind", "0.0.0.0", "--directory", dir)
	_ = web.Start()
	defer func() { _ = web.Process.Kill(); _ = web.Wait() }()
	time.Sleep(2 * time.Second)
	dl := exec.Command("curl", "-s", "-o", "/dev/null", "--limit-rate", "2M", "-m", "40", "--socks5-hostname", "127.0.0.1:20800", "http://"+host+":18082/big.bin")
	_ = dl.Start()
	defer func() { _ = dl.Process.Kill(); _ = dl.Wait() }()

	tr := New(m, 3*time.Second)
	tr.Touch()
	now := time.Now()
	tr.sample(now, 3) // prime
	time.Sleep(3 * time.Second)
	now = time.Now()
	tr.sample(now, 3)
	snap := tr.Snapshot()
	u := snap.Users["tracker@x"]
	if u == nil {
		t.Fatalf("user missing from snapshot: %+v", snap.Users)
	}
	t.Logf("user: online=%v ips=%v down=%d B/s up=%d B/s | total down=%d | cpu=%.1f%% mem=%d/%d xrayRSS=%d",
		u.Online, u.IPs, u.DownBps, u.UpBps, snap.UserDownBps, snap.Sys.CPU, snap.Sys.MemUsed, snap.Sys.MemTotal, snap.Sys.XrayRSS)
	if !u.Online || len(u.IPs) == 0 || u.IPs[0].IP != host {
		t.Errorf("expected online from %s, got %+v", host, u)
	}
	if u.DownBps < 100_000 {
		t.Errorf("expected a visible download speed (~2 MB/s limit), got %d B/s", u.DownBps)
	}
	if snap.OnlineCount != 1 || snap.UserDownBps != u.DownBps || len(snap.History) != 2 {
		t.Errorf("bad aggregates: online=%d total=%d hist=%d", snap.OnlineCount, snap.UserDownBps, len(snap.History))
	}
	if snap.Sys.XrayRSS == 0 || snap.Sys.MemTotal == 0 {
		t.Errorf("system stats missing: %+v", snap.Sys)
	}
	if p := tr.pending["tracker@x"]; p[1] == 0 {
		t.Errorf("traffic not queued for the database: %v", tr.pending)
	}
}
