// Azad — medyait · designed by Saeed

package limit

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

// fakeOnline keeps the real core for the rules but lets the test decide who is "online", because a
// sandbox has only one non-loopback source address to connect from.
type fakeOnline struct {
	*xray.Manager
	on map[string][]xray.OnlineIP
}

func (f *fakeOnline) OnlineIPs() (map[string][]xray.OnlineIP, error) { return f.on, nil }

func localIP() string {
	as, _ := net.InterfaceAddrs()
	for _, a := range as {
		if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && n.IP.To4() != nil {
			return n.IP.String()
		}
	}
	return ""
}

// Real Xray + the real limiter: when the connecting address is over the limit the proxy stops
// working for it, and it works again once a slot is free.
func TestLimiterWithRealXray(t *testing.T) {
	bin, host := os.Getenv("XRAY_TEST_BIN"), localIP()
	if bin == "" || host == "" {
		t.Skip("needs XRAY_TEST_BIN and a non-loopback IPv4")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 missing")
	}
	dir := t.TempDir()
	uuid := "eeeeeeee-2222-4333-8444-555555555555"
	inbs := []store.Inbound{{ID: 8, Port: 20450, Protocol: "vmess", Network: "ws", Security: "none", Path: "/x", Enable: true}}
	cfg, _ := xray.Build(inbs, []store.Client{{ID: 1, InboundID: 8, Email: "lim@x", UUID: uuid, Enable: true}}, "", "", time.Now().Unix())
	// TEST ONLY: allow our local web server (Xray blocks private targets by default).
	cfg = []byte(strings.Replace(string(cfg), `"protocol": "freedom"`, `"protocol": "freedom", "settings": {"finalRules": [{"action": "allow"}]}`, 1))
	cfg = []byte(strings.Replace(string(cfg), "geoip:private", "203.0.113.0/24", 1))
	sp := filepath.Join(dir, "s.json")
	_ = os.WriteFile(sp, cfg, 0o600)
	m := &xray.Manager{Bin: bin, Dir: dir, APIAddr: "127.0.0.1:10085"}
	if err := m.StartFile(sp); err != nil {
		t.Fatal(err)
	}
	defer m.Stop()
	client := `{"inbounds":[{"listen":"127.0.0.1","port":20802,"protocol":"socks"}],"outbounds":[{"protocol":"vmess","settings":{"vnext":[{"address":"` + host + `","port":20450,"users":[{"id":"` + uuid + `","security":"auto"}]}]},"streamSettings":{"network":"ws","wsSettings":{"path":"/x"}}}]}`
	cp := filepath.Join(dir, "c.json")
	_ = os.WriteFile(cp, []byte(client), 0o600)
	cc := exec.Command(bin, "run", "-c", cp)
	cc.Env = append(os.Environ(), "XRAY_LOCATION_ASSET="+m.AssetDir())
	_ = cc.Start()
	defer func() { _ = cc.Process.Kill(); _ = cc.Wait() }()
	_ = os.WriteFile(filepath.Join(dir, "ok.txt"), []byte("ok"), 0o600)
	web := exec.Command("python3", "-m", "http.server", "18083", "--bind", "0.0.0.0", "--directory", dir)
	_ = web.Start()
	defer func() { _ = web.Process.Kill(); _ = web.Wait() }()
	time.Sleep(2 * time.Second)
	fetch := func() bool {
		cmd := exec.Command("curl", "-s", "-m", "5", "--socks5-hostname", "127.0.0.1:20802", "http://"+host+":18083/ok.txt")
		cmd.Env = []string{"PATH=" + os.Getenv("PATH")} // no *_proxy / no_proxy from the environment
		out, _ := cmd.Output()
		return string(out) == "ok"
	}
	if !fetch() {
		t.Fatal("baseline: proxy must work")
	}
	f := &fakeOnline{Manager: m, on: map[string][]xray.OnlineIP{}}
	l := New(f)
	one := map[string]int{"lim@x": 1}
	at := func(ips ...string) {
		var o []xray.OnlineIP
		for _, ip := range ips {
			o = append(o, xray.OnlineIP{IP: ip})
		}
		f.on["lim@x"] = o
	}
	now := time.Now().Unix()

	// our address is first (sorts before 7.7.7.7), so the other one is the extra device
	at(host, "7.7.7.7")
	l.Tick(now, one)
	if !fetch() {
		t.Fatal("the device that holds the slot must keep working")
	}
	// a second device that sorts first takes the slot of a fresh limiter state, our address is the extra one
	l = New(f)
	at("1.1.1.1", host)
	l.Tick(now, one)
	if fetch() {
		t.Fatalf("our address is over the limit and must be blocked: %+v", l.Snapshot())
	}
	if in := l.Snapshot()["lim@x"]; len(in.Blocked) != 1 || in.Blocked[0] != host {
		t.Fatalf("snapshot should list the blocked address: %+v", in)
	}
	// the other device leaves; after its grace the slot is free and the block is lifted
	at(host)
	l.Tick(now+slotGrace+20, one)
	if !fetch() {
		t.Fatalf("block must be lifted once the slot is free: %+v", l.Snapshot())
	}
	// limit removed: nothing is left behind
	l.Tick(now+slotGrace+40, map[string]int{})
	if !fetch() {
		t.Fatal("proxy must work with no limit")
	}
}
