// Azad — MedyaIT · designed by Saeed

package web

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"azad/internal/auth"
	"azad/internal/brand"
	"azad/internal/live"
	"azad/internal/node"
	"azad/internal/service"
	"azad/internal/store"
	"azad/internal/tgapp"
	warpconfig "azad/internal/warp"
	"azad/internal/xray"
)

// tgTestKey stands in for Telegram's own signing key.
var tgTestPub, tgTestKey, _ = ed25519.GenerateKey(nil)

func TestMain(m *testing.M) {
	node.ReleaseKeys = func() []string { return nil }
	auth.Iterations = 1000 // the real cost would make every login in the suite take a second
	tgapp.TelegramKey = tgTestPub
	os.Exit(m.Run())
}

type env struct {
	t   *testing.T
	st  *store.Store
	svc *service.Service
	srv *httptest.Server
	app *Server // the server behind srv, for tests that change its fields
	cl  *http.Client
	dir string
}

// newEnv needs a real SQLite driver and a real Xray; it skips itself when either is missing.
func newEnv(t *testing.T) *env {
	t.Helper()
	bin := os.Getenv("XRAY_TEST_BIN")
	if bin == "" {
		t.Skip("XRAY_TEST_BIN not set")
	}
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		if strings.Contains(err.Error(), "unknown driver") {
			t.Skip("no SQLite driver linked in this build")
		}
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	for k, v := range map[string]string{"username": "admin", "password_hash": auth.HashPassword("correct-horse-1"),
		"web_port": "2053", "web_base": "/secret", "server_domain": "panel.test",
		"bot_token": "123456:test-token", "bot_admin_ids": "900", "tg_app_path": "/app-test"} {
		_ = st.SetSetting(k, v)
	}
	xm := xray.New(st, bin, dir)
	svc := &service.Service{St: st, X: xm}
	tr := live.New(xm, time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	go tr.Run(ctx)
	t.Cleanup(cancel)
	s := &Server{St: st, Svc: svc, X: xm, Live: tr, Version: "test"}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(func() { ts.Close(); xm.Stop() })
	jar, _ := cookiejar.New(nil)
	return &env{t: t, st: st, svc: svc, srv: ts, app: s, cl: &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, dir: dir}
}

func (e *env) do(method, path string, body any, hdr ...string) (int, []byte, http.Header) {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, rd)
	req.Header.Set("X-Requested-With", "azad")
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(hdr); i += 2 {
		if hdr[i+1] == "" {
			req.Header.Del(hdr[i])
		} else {
			req.Header.Set(hdr[i], hdr[i+1])
		}
	}
	resp, err := e.cl.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b, resp.Header
}

func (e *env) login() {
	e.t.Helper()
	if c, b, _ := e.do("POST", "/secret/api/login", map[string]string{"username": "admin", "password": "correct-horse-1"}); c != 200 {
		e.t.Fatalf("login failed: %d %s", c, b)
	}
}

func mustCode(t *testing.T, want, got int, body []byte) {
	t.Helper()
	if want != got {
		t.Fatalf("status %d, want %d: %s", got, want, body)
	}
}

func TestAuthAndCSRF(t *testing.T) {
	e := newEnv(t)
	if c, _, _ := e.do("GET", "/secret/api/status", nil); c != 401 {
		t.Errorf("status without login = %d, want 401", c)
	}
	if c, _, _ := e.do("GET", "/api/status", nil); c != 404 {
		t.Errorf("panel must not exist outside its secret path, got %d", c)
	}
	if c, _, _ := e.do("POST", "/secret/api/login", map[string]string{"username": "admin", "password": "x"}, "X-Requested-With", ""); c != 403 {
		t.Errorf("login without CSRF header = %d, want 403", c)
	}
	// branding: logo is public (needed by the login page + favicon), page carries name and all three slogans
	if c, b, h := e.do("GET", "/secret/logo.svg", nil); c != 200 || !strings.HasPrefix(h.Get("Content-Type"), "image/svg+xml") || !strings.Contains(string(b), "<svg") {
		t.Errorf("logo.svg: %d %s", c, h.Get("Content-Type"))
	}
	c, b, _ := e.do("GET", "/secret/", nil)
	for _, want := range []string{"Azad", `href="logo.svg"`} {
		if c != 200 || !strings.Contains(string(b), want) {
			t.Errorf("panel page missing %q", want)
		}
	}
	// the slogans live in the login screen of the UI script
	c, b, _ = e.do("GET", "/secret/ui/app.js", nil)
	for _, want := range []string{brand.SloganFA, brand.SloganCKB, "Internet is everyone"} {
		if c != 200 || !strings.Contains(string(b), want) {
			t.Errorf("login screen missing slogan %q", want)
		}
	}
	e.login()
	if c, _, _ := e.do("GET", "/secret/api/status", nil); c != 200 {
		t.Errorf("status after login = %d", c)
	}
	if c, _, _ := e.do("POST", "/secret/api/plans", map[string]any{"name": "x"}, "X-Requested-With", ""); c != 403 {
		t.Errorf("mutation without CSRF header = %d, want 403", c)
	}
	// brute force: 5 failures then blocked, even with the right password
	e2 := newEnv(t)
	for i := 0; i < 5; i++ {
		if c, _, _ := e2.do("POST", "/secret/api/login", map[string]string{"username": "admin", "password": "bad"}); c != 401 {
			t.Fatalf("attempt %d: %d", i, c)
		}
	}
	if c, _, _ := e2.do("POST", "/secret/api/login", map[string]string{"username": "admin", "password": "correct-horse-1"}); c != 429 {
		t.Errorf("expected rate limit 429, got %d", c)
	}
}

func TestFullFlow(t *testing.T) {
	e := newEnv(t)
	e.login()

	// inbound: Reality keys are generated server-side, Xray accepts the config and starts
	c, b, _ := e.do("POST", "/secret/api/inbounds", map[string]any{"remark": "r1", "port": 20443, "protocol": "vless", "network": "tcp", "security": "reality", "enable": true})
	mustCode(t, 200, c, b)
	var inb store.Inbound
	_ = json.Unmarshal(b, &inb)
	if inb.ID == 0 || inb.RealityPriv == "" || inb.RealityPub == "" || inb.RealitySID == "" {
		t.Fatalf("reality material not generated: %+v", inb)
	}
	if !e.statusRunning() {
		t.Fatal("xray should be running after creating an inbound")
	}
	if c, b, _ := e.do("POST", "/secret/api/inbounds", map[string]any{"port": 20443, "protocol": "vless", "security": "none"}); c != 409 {
		t.Errorf("duplicate port should be 409, got %d %s", c, b)
	}
	if c, _, _ := e.do("POST", "/secret/api/inbounds", map[string]any{"port": 20444, "protocol": "vmess", "security": "reality"}); c != 400 {
		t.Errorf("reality+vmess must be rejected, got %d", c)
	}
	if c, _, _ := e.do("POST", "/secret/api/inbounds", map[string]any{"port": 10085, "protocol": "vless", "security": "none"}); c != 400 {
		t.Errorf("reserved API port must be rejected, got %d", c)
	}

	// client
	c, b, _ = e.do("POST", "/secret/api/clients", map[string]any{"inboundId": inb.ID, "email": "alice@x", "totalBytes": 5 << 30, "note": "Alice", "enable": true})
	mustCode(t, 200, c, b)
	var cl store.Client
	_ = json.Unmarshal(b, &cl)
	if cl.UUID == "" || len(cl.SubID) < 16 {
		t.Fatalf("client defaults missing: %+v", cl)
	}
	if c, _, _ := e.do("POST", "/secret/api/clients", map[string]any{"inboundId": inb.ID, "email": "alice@x", "enable": true}); c != 409 {
		t.Errorf("duplicate email should be 409, got %d", c)
	}

	// links + QR (panel)
	c, b, _ = e.do("GET", "/secret/api/clients/1/links", nil)
	mustCode(t, 200, c, b)
	var l map[string]string
	_ = json.Unmarshal(b, &l)
	if !strings.HasPrefix(l["link"], "vless://"+cl.UUID+"@panel.test:20443?") || !strings.Contains(l["link"], "security=reality") ||
		!strings.Contains(l["sub"], "/sub/"+cl.SubID) {
		t.Fatalf("bad links: %v", l)
	}
	for _, kind := range []string{"sub", "link"} {
		c, b, h := e.do("GET", "/secret/api/clients/1/qr?kind="+kind, nil)
		mustCode(t, 200, c, b)
		img, err := png.Decode(bytes.NewReader(b))
		if h.Get("Content-Type") != "image/png" || err != nil || img.Bounds().Dx() < 200 {
			t.Errorf("qr kind=%s not a PNG: %v %s", kind, err, h.Get("Content-Type"))
		}
	}
	if c, _, _ := e.do("GET", "/secret/api/clients/999/qr", nil); c != 404 {
		t.Errorf("qr for unknown client = %d, want 404", c)
	}

	// public subscription: raw for apps, landing page for browsers
	e.cl.Jar, _ = cookiejar.New(nil) // anonymous from here on
	c, b, h := e.do("GET", "/sub/"+cl.SubID, nil, "Accept", "*/*", "User-Agent", "v2rayNG/1.9")
	mustCode(t, 200, c, b)
	dec, err := base64.StdEncoding.DecodeString(string(b))
	if err != nil || !strings.HasPrefix(string(dec), "vless://") {
		t.Fatalf("sub body is not base64 vless links: %v %q", err, b)
	}
	if !strings.Contains(h.Get("Subscription-Userinfo"), "total=5368709120") || h.Get("Profile-Update-Interval") == "" {
		t.Errorf("missing sub headers: %v", h)
	}
	browser := []string{"Accept", "text/html,application/xhtml+xml", "User-Agent", "Mozilla/5.0 (iPhone)"}
	c, b, h = e.do("GET", "/sub/"+cl.SubID, nil, browser...)
	mustCode(t, 200, c, b)
	page := string(b)
	if strings.Contains(page, "Alice") {
		t.Error("the note is the owner's own (for a buyer, their Telegram username) and must not be on the public page")
	}
	for _, want := range []string{brand.SloganFA, brand.SloganCKB, "everyone", "<svg", "azg", "/sub/" + cl.SubID + "/qr.png", "hiddify://import/", "v2rayng://install-sub?url=", "0.0 MB", "5.00 GB"} {
		if !strings.Contains(page, want) {
			t.Errorf("landing page missing %q", want)
		}
	}
	if !strings.HasPrefix(h.Get("Content-Type"), "text/html") || !strings.Contains(h.Get("Content-Security-Policy"), "default-src 'self'") {
		t.Errorf("landing headers wrong: %v", h)
	}
	if strings.Contains(page, "ZgotmplZ") {
		t.Error("deep links were sanitised away by html/template")
	}
	c, b, _ = e.do("GET", "/sub/"+cl.SubID+"?raw=1", nil, browser...)
	if _, err := base64.StdEncoding.DecodeString(string(b)); c != 200 || err != nil {
		t.Errorf("?raw=1 must return the plain subscription even for browsers")
	}
	c, b, h = e.do("GET", "/sub/"+cl.SubID+"/qr.png", nil)
	if _, err := png.Decode(bytes.NewReader(b)); c != 200 || err != nil || h.Get("Content-Type") != "image/png" {
		t.Errorf("public sub QR failed: %d %v", c, err)
	}
	if c, _, _ := e.do("GET", "/sub/doesnotexist1234", nil); c != 404 {
		t.Errorf("unknown sub id = %d, want 404", c)
	}
	if c, _, _ := e.do("GET", "/sub/short", nil); c != 404 {
		t.Errorf("short sub id = %d, want 404", c)
	}
	e.login()

	// live endpoint: shape + system stats present
	time.Sleep(2500 * time.Millisecond) // let the tracker take a couple of samples
	c, b, _ = e.do("GET", "/secret/api/live", nil)
	mustCode(t, 200, c, b)
	var snap live.Snapshot
	if err := json.Unmarshal(b, &snap); err != nil || snap.Sys.MemTotal == 0 || snap.Sys.Cores == 0 || !snap.XrayRunning {
		t.Fatalf("bad live snapshot: %v %s", err, b)
	}

	// plan -> order -> approve (idempotent) / reject
	c, b, _ = e.do("POST", "/secret/api/plans", map[string]any{"name": "30GB", "totalGb": 30, "days": 30, "price": 150000, "active": true})
	mustCode(t, 200, c, b)
	o := store.Order{TgUserID: 777, TgUsername: "bob", PlanID: 1, PlanName: "30GB", Amount: 150000, Status: "review"}
	_ = e.st.InsertOrder(&o)
	c, b, _ = e.do("POST", "/secret/api/orders/1/approve", nil)
	mustCode(t, 200, c, b)
	if c, _, _ := e.do("POST", "/secret/api/orders/1/approve", nil); c != 409 {
		t.Errorf("second approve = %d, want 409 (idempotent)", c)
	}
	cs, _ := e.st.Clients("tg_user_id=?", 777)
	if len(cs) != 1 || cs[0].TotalBytes != 30<<30 || cs[0].Expiry == 0 || !cs[0].Enable {
		t.Fatalf("order did not create exactly one correct client: %+v", cs)
	}
	oo, _ := e.st.Order(1)
	if oo.Status != "delivered" || oo.ClientID != cs[0].ID {
		t.Errorf("order not finalised: %+v", oo)
	}
	// renewal resets usage and extends
	cs[0].Up, cs[0].Down, cs[0].Enable = 1<<30, 1<<30, false
	_ = e.st.SaveClient(cs[0])
	o2 := store.Order{TgUserID: 777, PlanID: 1, PlanName: "30GB", Amount: 150000, Status: "review", ClientID: cs[0].ID}
	_ = e.st.InsertOrder(&o2)
	c, b, _ = e.do("POST", "/secret/api/orders/2/approve", nil)
	mustCode(t, 200, c, b)
	re, _ := e.st.Client(cs[0].ID)
	if re.Up != 0 || re.Down != 0 || !re.Enable || re.Expiry <= time.Now().Unix() {
		t.Errorf("renewal wrong: %+v", re)
	}
	o3 := store.Order{TgUserID: 778, PlanID: 1, PlanName: "30GB", Status: "review"}
	_ = e.st.InsertOrder(&o3)
	if c, b, _ := e.do("POST", "/secret/api/orders/3/reject", nil); c != 200 {
		t.Errorf("reject: %d %s", c, b)
	}
	if c, _, _ := e.do("POST", "/secret/api/orders/3/approve", nil); c != 409 {
		t.Errorf("approve after reject must be 409, got %d", c)
	}

	// settings: password change kills the old session
	c, b, _ = e.do("POST", "/secret/api/settings", map[string]string{"password": "new-password-22"})
	mustCode(t, 200, c, b)
	if c, _, _ := e.do("GET", "/secret/api/status", nil); c != 401 {
		t.Errorf("old session must be invalid after password change, got %d", c)
	}
	if c, b, _ := e.do("POST", "/secret/api/login", map[string]string{"username": "admin", "password": "new-password-22"}); c != 200 {
		t.Errorf("login with new password: %d %s", c, b)
	}
	if c, _, _ := e.do("POST", "/secret/api/settings", map[string]string{"password": "short"}); c != 400 {
		t.Errorf("short password must be rejected, got %d", c)
	}

	// backup download is a valid, restorable snapshot containing our data
	c, b, _ = e.do("POST", "/secret/api/backup", map[string]string{"pass": "travel-pass-1"})
	mustCode(t, 200, c, b)
	bf := filepath.Join(e.dir, "dl.azb")
	_ = os.WriteFile(bf, b, 0o600)
	rp := filepath.Join(e.dir, "restored.db")
	if err := store.Restore(rp, bf, "travel-pass-1"); err != nil {
		t.Fatal(err)
	}
	rs, err := store.Open(rp)
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	if cs, _ := rs.Clients(""); len(cs) != 2 {
		t.Errorf("restored DB should have 2 clients, has %d", len(cs))
	}
	if rs.Setting("username") != "admin" {
		t.Error("restored settings missing")
	}

	// An inbound with attached clients must not be deleted: preserve users and subscriptions.
	c, b, _ = e.do("DELETE", "/secret/api/inbounds/1", nil)
	mustCode(t, http.StatusConflict, c, b)
	if cs, _ := e.st.Clients(""); len(cs) != 2 {
		t.Errorf("clients must be preserved when inbound deletion is rejected, %d left", len(cs))
	}
	if _, err := e.st.Inbound(1); err != nil {
		t.Errorf("inbound must remain after rejected deletion: %v", err)
	}
}

func (e *env) statusRunning() bool {
	_, b, _ := e.do("GET", "/secret/api/status", nil)
	var s struct {
		XrayRunning bool   `json:"xrayRunning"`
		XrayError   string `json:"xrayError"`
	}
	_ = json.Unmarshal(b, &s)
	if !s.XrayRunning {
		e.t.Logf("xray error: %s", s.XrayError)
	}
	return s.XrayRunning
}

// The panel lives under a random base path; the page and its assets must work there,
// and nothing may be served outside it.
func TestPanelUIUnderBasePath(t *testing.T) {
	e := newEnv(t)
	c, b, h := e.do("GET", "/secret/", nil)
	if c != 200 || !bytes.Contains(b, []byte(`src="ui/app.js"`)) || !strings.Contains(h.Get("Content-Type"), "text/html") {
		t.Fatalf("panel root: %d %s", c, b)
	}
	if bytes.Contains(b, []byte(`"/ui/`)) || bytes.Contains(b, []byte(`="../`)) {
		t.Fatal("panel page must use paths relative to the base, not absolute or parent paths")
	}
	for _, p := range []string{"ui/app.js", "ui/app.css", "ui/vendor/preact-htm.js", "logo.svg"} {
		if c, b, _ := e.do("GET", "/secret/"+p, nil); c != 200 || len(b) == 0 {
			t.Fatalf("%s: %d", p, c)
		}
	}
	// the old single-file panel is gone for good
	if c, _, _ := e.do("GET", "/secret/legacy.html", nil); c != 404 {
		t.Fatalf("legacy page must not exist any more, got %d", c)
	}
	if c, _, _ := e.do("GET", "/ui/app.js", nil); c != 404 {
		t.Fatalf("assets must not be reachable outside the base path, got %d", c)
	}
}

// New inbounds are enabled unless the request says otherwise; an edit that does not mention "enable" keeps the state.
func TestInboundEnableDefaults(t *testing.T) {
	e := newEnv(t)
	e.login()
	mk := func(body map[string]any) store.Inbound {
		t.Helper()
		c, b, _ := e.do("POST", "/secret/api/inbounds", body)
		mustCode(t, 200, c, b)
		var i store.Inbound
		_ = json.Unmarshal(b, &i)
		return i
	}
	a := mk(map[string]any{"port": 20501, "protocol": "vless", "network": "tcp", "security": "reality", "realityDest": "https://www.example.com/x"})
	if !a.Enable {
		t.Fatalf("an inbound created without \"enable\" must be enabled: %+v", a)
	}
	if a.RealityDest != "www.example.com:443" || a.RealitySNI != "www.example.com" {
		t.Fatalf("dest must become host:port and give the SNI: %+v", a)
	}
	if got, _ := e.st.Inbound(a.ID); !got.Enable {
		t.Fatal("the stored inbound is disabled")
	}
	b := mk(map[string]any{"port": 20502, "protocol": "vless", "network": "tcp", "security": "none", "enable": false})
	if b.Enable {
		t.Fatal("an explicit enable:false must be kept")
	}
	// edit without "enable": both keep what they had
	for _, in := range []store.Inbound{a, b} {
		body := map[string]any{"remark": "renamed", "port": in.Port, "protocol": "vless", "network": "tcp", "security": in.Security,
			"realityPrivateKey": in.RealityPriv, "realityPublicKey": in.RealityPub, "realityShortId": in.RealitySID}
		c, out, _ := e.do("PUT", "/secret/api/inbounds/"+strconv.FormatInt(in.ID, 10), body)
		mustCode(t, 200, c, out)
		if got, _ := e.st.Inbound(in.ID); got.Enable != in.Enable || got.Remark != "renamed" {
			t.Fatalf("edit changed the enabled state: before %v, after %+v", in.Enable, got)
		}
	}
}

// A port that another program holds is refused up front with a clear message; disabled inbounds do not need the port.
func TestInboundPortInUse(t *testing.T) {
	e := newEnv(t)
	e.login()
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Skip("cannot listen: ", err)
	}
	defer l.Close()
	port := l.Addr().(*net.TCPAddr).Port
	c, b, _ := e.do("POST", "/secret/api/inbounds", map[string]any{"port": port, "protocol": "vless", "network": "tcp", "security": "none"})
	if c != 409 || !strings.Contains(string(b), "already in use") {
		t.Fatalf("busy port: %d %s", c, b)
	}
	c, b, _ = e.do("POST", "/secret/api/inbounds", map[string]any{"port": port, "protocol": "vless", "network": "tcp", "security": "none", "enable": false})
	mustCode(t, 200, c, b)
	var in store.Inbound
	_ = json.Unmarshal(b, &in)
	// enabling it later hits the same check
	c, b, _ = e.do("PUT", "/secret/api/inbounds/"+strconv.FormatInt(in.ID, 10), map[string]any{"port": port, "protocol": "vless", "network": "tcp", "security": "none", "enable": true})
	if c != 409 {
		t.Fatalf("enabling on a busy port: %d %s", c, b)
	}
	// hints propose a free port that is not the busy one and not a reserved one
	c, b, _ = e.do("GET", "/secret/api/inbounds/hints", nil)
	mustCode(t, 200, c, b)
	var h struct {
		TLS   bool           `json:"tls"`
		Ports map[string]int `json:"ports"`
	}
	_ = json.Unmarshal(b, &h)
	for k, p := range h.Ports {
		if p < 1 || p == port || p == 10085 || p == 2053 || p == 2083 {
			t.Errorf("hint %s = %d", k, p)
		}
	}
	if h.TLS {
		t.Error("no certificate is configured, tls must be false")
	}
}

func TestRealityScanEndpoint(t *testing.T) {
	e := newEnv(t)
	e.login()
	if c, _, _ := e.do("POST", "/secret/api/reality/scan", map[string]any{"targets": []string{}}); c != 400 {
		t.Errorf("empty scan: %d", c)
	}
	many := make([]string, 13)
	for i := range many {
		many[i] = "site" + strconv.Itoa(i) + ".example.com"
	}
	if c, _, _ := e.do("POST", "/secret/api/reality/scan", map[string]any{"targets": many}); c != 400 {
		t.Errorf("13 targets: %d", c)
	}
	// internal addresses are refused without any connection being made
	c, b, _ := e.do("POST", "/secret/api/reality/scan", map[string]any{"targets": []string{"127.0.0.1:2053", "169.254.169.254:80", "10.0.0.1"}})
	mustCode(t, 200, c, b)
	var out struct {
		Results []struct {
			Error    string `json:"error"`
			Feasible bool   `json:"feasible"`
		} `json:"results"`
	}
	_ = json.Unmarshal(b, &out)
	if len(out.Results) != 3 {
		t.Fatalf("results: %s", b)
	}
	for _, r := range out.Results {
		if r.Feasible || !strings.Contains(r.Error, "not allowed") {
			t.Errorf("internal target was not refused: %+v", r)
		}
	}
	if c, _, _ := e.do("POST", "/secret/api/reality/scan", map[string]any{"targets": []string{"a.com"}}, "X-Requested-With", ""); c == 200 {
		t.Error("scan must require the CSRF header")
	}
}

func TestAdblockEndpoints(t *testing.T) {
	e := newEnv(t)
	e.login()
	if c, b, _ := e.do("POST", "/secret/api/inbounds", map[string]any{"port": 20511, "protocol": "vless", "network": "tcp", "security": "none"}); c != 200 {
		t.Fatalf("%d %s", c, b)
	}
	get := func() map[string]any {
		t.Helper()
		c, b, _ := e.do("GET", "/secret/api/adblock", nil)
		mustCode(t, 200, c, b)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		return m
	}
	st := get()
	if st["enabled"] != false || st["source"] != "loyalsoldier" || st["customCount"].(float64) != 0 {
		t.Fatalf("initial state: %v", st)
	}
	if d := st["data"].(map[string]any); d["ads"].(float64) < 100 || d["updated"] != false {
		t.Fatalf("installer data not described: %v", d)
	}
	// invalid lines are refused with the line number and nothing is saved
	c, b, _ := e.do("POST", "/secret/api/adblock", map[string]any{"enabled": true, "custom": "ok.example.com\nnot a domain"})
	if c != 400 || !strings.Contains(string(b), "line 2") {
		t.Fatalf("bad list: %d %s", c, b)
	}
	if get()["enabled"] != false {
		t.Fatal("a refused request must not change anything")
	}
	if c, _, _ := e.do("POST", "/secret/api/adblock", map[string]any{"source": "http://evil.example/x.dat"}); c != 400 {
		t.Errorf("unknown source: %d", c)
	}
	if c, _, _ := e.do("POST", "/secret/api/adblock/update", map[string]any{"source": "http://evil.example/x.dat"}); c != 400 {
		t.Errorf("update with an arbitrary source: %d", c)
	}
	// enabling with a custom list reaches the real Xray config and Xray accepts and runs it
	c, b, _ = e.do("POST", "/secret/api/adblock", map[string]any{"enabled": true, "custom": "# mine\nAds.Example.org\nfull:x.example.com", "auto": true})
	mustCode(t, 200, c, b)
	st = get()
	if st["enabled"] != true || st["customCount"].(float64) != 2 || st["auto"] != true {
		t.Fatalf("state after save: %v", st)
	}
	cfg, err := os.ReadFile(filepath.Join(e.dir, "xray-config.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"geosite:category-ads-all", "domain:ads.example.org", "full:x.example.com"} {
		if !strings.Contains(string(cfg), want) {
			t.Errorf("xray config lacks %q", want)
		}
	}
	if !e.statusRunning() {
		t.Fatal("xray did not start with the custom list")
	}
	// the dashboard switch (settings API) and this API agree
	e.do("POST", "/secret/api/settings", map[string]string{"adblock": "0"})
	if get()["enabled"] != false {
		t.Fatal("settings and adblock endpoints disagree")
	}
	// reset with nothing to reset is a harmless no-op
	if c, b, _ := e.do("POST", "/secret/api/adblock/reset", nil); c != 200 {
		t.Fatalf("reset: %d %s", c, b)
	}
}

func TestWarpRepairAndReset(t *testing.T) {
	e := newEnv(t)
	e.login()
	cf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"config":{"client_id":"qBoV"}}`))
	}))
	defer cf.Close()
	old := warpconfig.APIBase
	warpconfig.APIBase = cf.URL
	defer func() { warpconfig.APIBase = old }()

	dir := filepath.Join(e.dir, "warp")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	profile := "[Interface]\nPrivateKey = priv\nAddress = 172.16.0.2/32\nDNS = 1.1.1.1\nMTU = 1280\n\n[Peer]\nPublicKey = pub\nAllowedIPs = 0.0.0.0/0\nEndpoint = engage.cloudflareclient.com:2408\n"
	if err := os.WriteFile(filepath.Join(dir, "wgcf-profile.conf"), []byte(profile), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "wgcf-account.toml"), []byte("access_token = 't'\ndevice_id = 'd'\n"), 0600); err != nil {
		t.Fatal(err)
	}

	get := func() map[string]any {
		t.Helper()
		c, b, _ := e.do("GET", "/secret/api/warp", nil)
		mustCode(t, 200, c, b)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		return m
	}
	if m := get(); m["configured"] != false || m["profileExists"] != true || m["problem"] == "" {
		t.Fatalf("a profile without client_id must show up as broken, not as missing: %v", m)
	}
	// the exact situation from the bug report: profile on disk, no client_id
	c, b, _ := e.do("POST", "/secret/api/warp/provision", map[string]any{})
	mustCode(t, 200, c, b)
	if m := get(); m["configured"] != true || m["problem"] != "" {
		t.Fatalf("repair must make the account usable: %v", m)
	}
	if c, _, _ := e.do("POST", "/secret/api/warp/provision", map[string]any{}); c != 409 {
		t.Fatalf("a working account must not be replaced silently, got %d", c)
	}
	c, b, _ = e.do("DELETE", "/secret/api/warp", nil)
	mustCode(t, 200, c, b)
	for _, f := range []string{"wgcf-profile.conf", "wgcf-account.toml"} {
		if _, err := os.Stat(filepath.Join(dir, f)); !os.IsNotExist(err) {
			t.Fatalf("%s must be gone after reset: %v", f, err)
		}
	}
	if m := get(); m["configured"] != false || m["profileExists"] != false {
		t.Fatalf("after reset: %v", m)
	}
	// resetting when nothing exists is fine
	c, b, _ = e.do("DELETE", "/secret/api/warp", nil)
	mustCode(t, 200, c, b)
}
