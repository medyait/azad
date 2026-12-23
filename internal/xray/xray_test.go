// Azad — MedyaIT · designed by Saeed

package xray

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"azad/internal/store"
	warpconfig "azad/internal/warp"
)

func selfSigned(t *testing.T, dir string) (string, string) {
	t.Helper()
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "example.com"},
		DNSNames: []string{"example.com"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	kb, _ := x509.MarshalECPrivateKey(k)
	cp, kp := filepath.Join(dir, "c.pem"), filepath.Join(dir, "k.pem")
	_ = os.WriteFile(cp, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600)
	_ = os.WriteFile(kp, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}), 0o600)
	return cp, kp
}

func TestEligible(t *testing.T) {
	now := int64(1000)
	cases := []struct {
		c    store.Client
		want bool
	}{
		{store.Client{Enable: true}, true},
		{store.Client{Enable: false}, false},
		{store.Client{Enable: true, Expiry: 999}, false},
		{store.Client{Enable: true, Expiry: 1001}, true},
		{store.Client{Enable: true, TotalBytes: 10, Up: 5, Down: 5}, false},
		{store.Client{Enable: true, TotalBytes: 10, Up: 5, Down: 4}, true},
	}
	for i, c := range cases {
		if got := Eligible(c.c, now); got != c.want {
			t.Errorf("case %d: got %v want %v", i, got, c.want)
		}
	}
}

func TestLinks(t *testing.T) {
	c := store.Client{UUID: "11111111-2222-4333-8444-555555555555"}
	l := Link(store.Inbound{Port: 443, Protocol: "vless", Network: "tcp", Security: "reality", RealityPub: "PUB", RealitySNI: "a.com", RealitySID: "ab"}, c, "h.example", "r")
	l = Link(store.Inbound{Port: 443, Protocol: "vless", Network: "tcp", Security: "reality", RealityPub: "PUB", RealitySNI: "a.com", RealitySID: "ab", Fingerprint: "firefox"}, c, "h.example", "r")
	for _, want := range []string{"vless://" + c.UUID + "@h.example:443?", "security=reality", "pbk=PUB", "fp=firefox", "flow=xtls-rprx-vision", "#r"} {
		if !strings.Contains(l, want) {
			t.Errorf("link %q missing %q", l, want)
		}
	}
	if v := Link(store.Inbound{Port: 1, Protocol: "vmess", Network: "ws", Security: "tls", Host: "x.com", Path: "/p"}, c, "h", "r"); !strings.HasPrefix(v, "vmess://") {
		t.Errorf("bad vmess link %q", v)
	}
}

// Needs a real Xray: XRAY_TEST_BIN=/path/to/xray go test ./internal/xray -run Live -v
func TestLive(t *testing.T) {
	bin := os.Getenv("XRAY_TEST_BIN")
	if bin == "" {
		t.Skip("XRAY_TEST_BIN not set")
	}
	dir := t.TempDir()
	cert, key := selfSigned(t, dir)
	priv, pub, err := GenRealityKeys()
	if err != nil {
		t.Fatal(err)
	}
	inbs := []store.Inbound{
		{ID: 1, Port: 20443, Protocol: "vless", Network: "tcp", Security: "reality", RealityDest: "www.microsoft.com:443", RealitySNI: "www.microsoft.com", RealityPriv: priv, RealityPub: pub, RealitySID: GenShortID(), Enable: true},
		{ID: 2, Port: 20444, Protocol: "vless", Network: "ws", Security: "tls", Host: "example.com", Path: "/ws", Enable: true},
		{ID: 3, Port: 20445, Protocol: "vmess", Network: "grpc", Security: "tls", Path: "svc", Enable: true},
		{ID: 4, Port: 20446, Protocol: "trojan", Network: "tcp", Security: "tls", Enable: true},
		{ID: 5, Port: 20447, Protocol: "vless", Network: "grpc", Security: "reality", Path: "g", RealityDest: "www.microsoft.com:443", RealitySNI: "www.microsoft.com", RealityPriv: priv, RealityPub: pub, RealitySID: "ab12", Enable: true},
		{ID: 6, Port: 20448, Protocol: "vmess", Network: "ws", Security: "none", Path: "/x", Enable: true},
	}
	var clients []store.Client
	for _, i := range inbs {
		clients = append(clients, store.Client{ID: i.ID, InboundID: i.ID, Email: "u" + string(rune('0'+i.ID)), UUID: "11111111-2222-4333-8444-55555555555" + string(rune('0'+i.ID)), Enable: true})
	}
	cfg, err := Build(inbs, clients, cert, key, time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	m := &Manager{Bin: bin, Dir: dir, APIAddr: "127.0.0.1:10085"}
	path := filepath.Join(dir, "xray-config.json")
	_ = os.WriteFile(path, cfg, 0o600)
	if out, err := m.runCmd(20*time.Second, false, "run", "-test", "-c", path); err != nil {
		t.Fatalf("xray rejected config: %v\n%s\n%s", err, out, cfg)
	}
	t.Log("config accepted by xray -test")

	if err := m.startLocked(path); err != nil {
		t.Fatal(err)
	}
	defer m.Stop()
	time.Sleep(2 * time.Second)
	if !m.Running() {
		b, _ := os.ReadFile(filepath.Join(dir, "xray.log"))
		t.Fatalf("xray exited: %s", b)
	}
	// live add / stats / remove
	nc := store.Client{ID: 99, InboundID: 1, Email: "live@x", UUID: "99999999-2222-4333-8444-555555555555", Enable: true}
	if err := m.AddUser(inbs[0], nc); err != nil {
		t.Fatalf("AddUser (reality/vless): %v", err)
	}
	if err := m.AddUser(inbs[1], store.Client{Email: "live2@x", UUID: "99999999-2222-4333-8444-555555555556", Enable: true}); err != nil {
		t.Fatalf("AddUser (ws): %v", err)
	}
	if err := m.AddUser(inbs[3], store.Client{Email: "live3@x", UUID: "pw", Enable: true}); err != nil {
		t.Fatalf("AddUser (trojan): %v", err)
	}
	// adu exits 0 even on failure; AddUser must still report an unknown inbound and a duplicate email.
	if err := m.AddUser(store.Inbound{ID: 999, Port: 20999, Protocol: "vless", Network: "tcp", Security: "none", Enable: true}, nc); err == nil {
		t.Fatal("AddUser on a missing inbound must return an error")
	}
	if err := m.AddUser(inbs[0], nc); err == nil {
		t.Fatal("AddUser with a duplicate email must return an error")
	}
	raw, err := m.runCmd(10*time.Second, true, "api", "statsquery", "--server="+m.APIAddr, "-pattern", "user>>>")
	t.Logf("raw statsquery output: %s", raw)
	if err != nil {
		t.Fatalf("statsquery: %v", err)
	}
	st, err := m.QueryStats()
	if err != nil {
		t.Fatalf("QueryStats: %v", err)
	}
	t.Logf("parsed stats: %v", st)
	if err := m.RemoveUser(inbs[0], "live@x"); err != nil {
		t.Fatalf("RemoveUser: %v", err)
	}
	if err := m.RemoveUser(inbs[0], "live@x"); err == nil {
		t.Log("note: removing a missing user did not error")
	}
}

// End-to-end: a second Xray acts as client, traffic flows through our generated server config,
// and QueryStats must report the per-user traffic once (as a delta, without resetting the core).
func TestLiveTraffic(t *testing.T) {
	bin := os.Getenv("XRAY_TEST_BIN")
	if bin == "" {
		t.Skip("XRAY_TEST_BIN not set")
	}
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl not available")
	}
	dir := t.TempDir()
	uuid := "aaaaaaaa-2222-4333-8444-555555555555"
	inbs := []store.Inbound{{ID: 6, Port: 20448, Protocol: "vmess", Network: "ws", Security: "none", Path: "/x", Enable: true}}
	cfg, err := Build(inbs, []store.Client{{ID: 1, InboundID: 6, Email: "traffic@x", UUID: uuid, Enable: true}}, "", "", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	m := &Manager{Bin: bin, Dir: dir, APIAddr: "127.0.0.1:10085"}
	sp := filepath.Join(dir, "server.json")
	_ = os.WriteFile(sp, cfg, 0o600)
	if err := m.startLocked(sp); err != nil {
		t.Fatal(err)
	}
	defer m.Stop()

	client := `{"inbounds":[{"listen":"127.0.0.1","port":20800,"protocol":"socks","settings":{"udp":false}}],
	"outbounds":[{"protocol":"vmess","settings":{"vnext":[{"address":"127.0.0.1","port":20448,"users":[{"id":"` + uuid + `","security":"auto"}]}]},
	"streamSettings":{"network":"ws","wsSettings":{"path":"/x"}}}]}`
	cp := filepath.Join(dir, "client.json")
	_ = os.WriteFile(cp, []byte(client), 0o600)
	cc := exec.Command(bin, "run", "-c", cp)
	cc.Env = m.env()
	if err := cc.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cc.Process.Kill(); _ = cc.Wait() }()
	time.Sleep(2 * time.Second)

	// 127.0.0.1 destination is blocked by our geoip:private rule — the request must fail,
	// but the bytes sent through the user's connection are still accounted.
	out, err := exec.Command("curl", "-s", "-m", "6", "--socks5-hostname", "127.0.0.1:20800", "http://127.0.0.1:9/").CombinedOutput()
	t.Logf("curl through proxy to a private IP (expected to fail/blocked): err=%v out=%q", err, out)
	if err == nil {
		t.Error("private-IP destination was reachable through the proxy; geoip:private block rule is not effective")
	}
	time.Sleep(1 * time.Second)

	st, err := m.QueryStats()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("stats: %v", st)
	v, ok := st["traffic@x"]
	if !ok || v[0]+v[1] == 0 {
		t.Fatalf("expected traffic for traffic@x, got %v", st)
	}
	st2, _ := m.QueryStats()
	if v2 := st2["traffic@x"]; v2[0]+v2[1] != 0 {
		t.Errorf("the same bytes were reported twice: %v", st2)
	}
	// The core's own counters are not reset any more: the absolute value is still there.
	abs, err := m.readAbs(10 * time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if a := abs["traffic@x"]; a[0]+a[1] < v[0]+v[1] {
		t.Errorf("core counters went down after QueryStats (reset still in use?): abs=%v first=%v", abs, v)
	}

	// Traffic that arrives after the last sample must survive a stop/restart: Stop reads the counters first.
	_, _ = exec.Command("curl", "-s", "-m", "6", "--socks5-hostname", "127.0.0.1:20800", "http://127.0.0.1:9/").CombinedOutput()
	time.Sleep(1 * time.Second)
	m.Stop()
	m.smu.Lock()
	carried := m.carry["traffic@x"]
	m.smu.Unlock()
	if carried[0]+carried[1] == 0 {
		t.Errorf("traffic since the last sample was lost when the core stopped: carry=%v", m.carry)
	}
}

func TestBuildWithWarpRoutes(t *testing.T) {
	profile, err := warpconfig.Parse([]byte(`[Interface]
PrivateKey = private
Address = 172.16.0.2/32
DNS = 1.1.1.1
[Peer]
PublicKey = public
AllowedIPs = 0.0.0.0/0, ::/0
Endpoint = engage.cloudflareclient.com:2408
`))
	if err != nil {
		t.Fatal(err)
	}
	inbs := []store.Inbound{{ID: 1, Port: 20001, Protocol: "vless", Network: "tcp", Security: "none", Enable: true}, {ID: 2, Port: 20002, Protocol: "vless", Network: "tcp", Security: "none", Enable: true}}
	cfg, err := BuildWithWarpRoutes(inbs, nil, "", "", time.Now().Unix(), &profile, map[int64]bool{2: true})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(cfg, &got); err != nil {
		t.Fatal(err)
	}
	outs := got["outbounds"].([]any)
	found := false
	for _, raw := range outs {
		o := raw.(map[string]any)
		if o["tag"] == "warp" && o["protocol"] == "wireguard" {
			found = true
		}
	}
	if !found {
		t.Fatal("WARP WireGuard outbound missing")
	}
	rules := got["routing"].(map[string]any)["rules"].([]any)
	routed := map[string]bool{}
	for _, raw := range rules {
		r := raw.(map[string]any)
		if r["outboundTag"] == "warp" {
			for _, tag := range r["inboundTag"].([]any) {
				routed[tag.(string)] = true
			}
		}
	}
	if !routed["in-2"] || routed["in-1"] {
		t.Fatalf("unexpected WARP routes: %#v", routed)
	}
}

func TestWithAdBlock(t *testing.T) {
	base, err := Build([]store.Inbound{{ID: 1, Port: 20001, Protocol: "vless", Network: "tcp", Security: "none", Enable: true}}, nil, "", "", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	out, err := withAdBlock(base, nil)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Routing struct {
			Rules []struct {
				Protocol    []string `json:"protocol"`
				Domain      []string `json:"domain"`
				OutboundTag string   `json:"outboundTag"`
			} `json:"rules"`
		} `json:"routing"`
	}
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	r := doc.Routing.Rules
	if len(r) < 4 || len(r[2].Protocol) == 0 || len(r[3].Domain) != 1 || r[3].Domain[0] != "geosite:category-ads-all" || r[3].OutboundTag != "block" {
		t.Fatalf("ad rule must directly follow the bittorrent block: %+v", r)
	}

	// the admin's own list goes into the same block rule, after the built-in list
	out, err = withAdBlock(base, []string{"domain:ads.example.org", "full:x.example.com", "tracker"})
	if err != nil {
		t.Fatal(err)
	}
	doc.Routing.Rules = nil
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	d := strings.Join(doc.Routing.Rules[3].Domain, ",")
	if d != "geosite:category-ads-all,domain:ads.example.org,full:x.example.com,tracker" {
		t.Fatalf("custom domains missing from the rule: %s", d)
	}
}

// With a real Xray: the update check accepts a working geosite.dat, rejects a broken one, and the custom rules
// block exactly what they say.
func TestCheckAssetsLive(t *testing.T) {
	bin := os.Getenv("XRAY_TEST_BIN")
	if bin == "" {
		t.Skip("XRAY_TEST_BIN not set")
	}
	m := &Manager{Bin: bin, Dir: t.TempDir()}
	if err := m.CheckAssets(filepath.Dir(bin)); err != nil {
		t.Fatalf("installer assets should pass: %v", err)
	}
	bad := t.TempDir()
	os.WriteFile(filepath.Join(bad, "geosite.dat"), []byte("not a geosite file, definitely not"), 0o644)
	os.WriteFile(filepath.Join(bad, "geoip.dat"), []byte("x"), 0o644)
	if err := m.CheckAssets(bad); err == nil {
		t.Fatal("a broken geosite.dat passed the check")
	}

	// AssetDir prefers the updated copy only when both files are there
	if m.AssetDir() != filepath.Dir(bin) {
		t.Fatalf("asset dir = %s", m.AssetDir())
	}
	os.MkdirAll(m.OverrideDir(), 0o755)
	os.WriteFile(filepath.Join(m.OverrideDir(), "geosite.dat"), []byte("x"), 0o644)
	if m.AssetDir() != filepath.Dir(bin) {
		t.Fatal("half-installed override must be ignored")
	}
	os.WriteFile(filepath.Join(m.OverrideDir(), "geoip.dat"), []byte("x"), 0o644)
	if m.AssetDir() != m.OverrideDir() {
		t.Fatal("complete override must be used")
	}
}

func TestWithBlockIRPlacement(t *testing.T) {
	base, err := Build([]store.Inbound{{ID: 1, Port: 20001, Protocol: "vless", Network: "tcp", Security: "none", Enable: true}}, nil, "", "", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	out, err := withBlockIR(base)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Routing struct {
			Rules []struct {
				Protocol    []string `json:"protocol"`
				Domain      []string `json:"domain"`
				IP          []string `json:"ip"`
				OutboundTag string   `json:"outboundTag"`
			} `json:"rules"`
		} `json:"routing"`
	}
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	r := doc.Routing.Rules
	if len(r) < 5 || len(r[2].Protocol) == 0 {
		t.Fatalf("expected the base rules plus two: %+v", r)
	}
	if len(r[3].Domain) != 1 || r[3].Domain[0] != "domain:ir" || r[3].OutboundTag != "block" {
		t.Errorf("the name rule must follow the bittorrent block: %+v", r[3])
	}
	if len(r[4].IP) != 1 || r[4].IP[0] != "geoip:ir" || r[4].OutboundTag != "block" {
		t.Errorf("the address rule must follow the name rule: %+v", r[4])
	}
	// it still comes before a WARP route
	w, err := BuildWithWarpRoutes([]store.Inbound{{ID: 1, Port: 20001, Protocol: "vless", Network: "tcp", Security: "none", Enable: true}}, nil, "", "", time.Now().Unix(), &warpconfig.Profile{PrivateKey: "x", Addresses: []string{"172.16.0.2/32"}, PublicKey: "y", Endpoint: "engage.cloudflareclient.com:2408"}, map[int64]bool{1: true})
	if err != nil {
		t.Fatal(err)
	}
	out, err = withBlockIR(w)
	if err != nil {
		t.Fatal(err)
	}
	doc.Routing.Rules = nil
	_ = json.Unmarshal(out, &doc)
	last := doc.Routing.Rules[len(doc.Routing.Rules)-1]
	if last.OutboundTag != "warp" || doc.Routing.Rules[3].Domain[0] != "domain:ir" {
		t.Errorf("block rules must come before the WARP route: %+v", doc.Routing.Rules)
	}
}

// With a real Xray: a request for a .ir name or an address in Iran is sent to the blackhole, anything else is not.
func TestBlockIRLive(t *testing.T) {
	bin := os.Getenv("XRAY_TEST_BIN")
	if bin == "" {
		t.Skip("XRAY_TEST_BIN not set")
	}
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl not available")
	}
	dir := t.TempDir()
	uuid := "bbbbbbbb-2222-4333-8444-555555555555"
	inbs := []store.Inbound{{ID: 6, Port: 20458, Protocol: "vmess", Network: "ws", Security: "none", Path: "/x", Enable: true}}
	base, err := Build(inbs, []store.Client{{ID: 1, InboundID: 6, Email: "ir@x", UUID: uuid, Enable: true}}, "", "", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := withBlockIR(base)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	_ = json.Unmarshal(cfg, &doc)
	doc["log"] = map[string]any{"loglevel": "info"} // routing decisions are logged at info
	cfg, _ = json.Marshal(doc)
	m := &Manager{Bin: bin, Dir: dir, APIAddr: "127.0.0.1:10085"}
	sp := filepath.Join(dir, "server.json")
	if err := os.WriteFile(sp, cfg, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := m.runCmd(20*time.Second, false, "run", "-test", "-c", sp); err != nil {
		t.Fatalf("xray rejected the config with the Iran rules: %v\n%s", err, out)
	}
	if err := m.startLocked(sp); err != nil {
		t.Fatal(err)
	}
	defer m.Stop()
	client := `{"inbounds":[{"listen":"127.0.0.1","port":20810,"protocol":"socks","settings":{"udp":false}}],
	"outbounds":[{"protocol":"vmess","settings":{"vnext":[{"address":"127.0.0.1","port":20458,"users":[{"id":"` + uuid + `","security":"auto"}]}]},
	"streamSettings":{"network":"ws","wsSettings":{"path":"/x"}}}]}`
	cp := filepath.Join(dir, "client.json")
	_ = os.WriteFile(cp, []byte(client), 0o600)
	cc := exec.Command(bin, "run", "-c", cp)
	cc.Env = m.env()
	if err := cc.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cc.Process.Kill(); _ = cc.Wait() }()
	time.Sleep(2 * time.Second)
	for _, u := range []string{"http://shop.example.ir/", "http://2.144.1.1/", "http://example.com/"} {
		_, _ = exec.Command("curl", "-s", "-m", "4", "--socks5-hostname", "127.0.0.1:20810", u).CombinedOutput()
	}
	time.Sleep(time.Second)
	logb, _ := os.ReadFile(filepath.Join(dir, "xray.log"))
	log := string(logb)
	routed := func(dest string) string { // the dispatcher logs "taking detour [tag] for [tcp:dest:80]" or the default route
		for _, ln := range strings.Split(log, "\n") {
			if strings.Contains(ln, dest+":80") && (strings.Contains(ln, "detour") || strings.Contains(ln, "default route")) {
				return ln
			}
		}
		return ""
	}
	if ln := routed("shop.example.ir"); !strings.Contains(ln, "[block]") {
		t.Errorf("a .ir name must go to the blackhole, log line: %q", ln)
	}
	if ln := routed("2.144.1.1"); !strings.Contains(ln, "[block]") {
		t.Errorf("an address in Iran must go to the blackhole, log line: %q", ln)
	}
	if ln := routed("example.com"); ln == "" || strings.Contains(ln, "[block]") {
		t.Errorf("an ordinary site must not be blocked, log line: %q", ln)
	}
	if t.Failed() {
		t.Logf("xray log:\n%s", log)
	}
}
