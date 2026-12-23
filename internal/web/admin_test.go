package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"azad/internal/store"
	"azad/internal/tgapp"
	warpconfig "azad/internal/warp"
)

func TestAdminListAndConnectionTest(t *testing.T) {
	e := newEnv(t)
	e.login()
	// typed on a Persian keyboard: Persian digits and comma, plus a @username
	c, b, _ := e.do("POST", "/secret/api/settings", map[string]string{"bot_admin_ids": "۱۲۳،@Foo_bar"})
	mustCode(t, 200, c, b)
	if got := e.st.Setting("bot_admin_ids"); got != "123, @foo_bar" {
		t.Fatalf("stored %q", got)
	}
	if c, b, _ := e.do("POST", "/secret/api/settings", map[string]string{"bot_admin_ids": "123, x!y"}); c != 400 || !strings.Contains(string(b), "x") {
		t.Fatalf("a bad entry must be refused and named: %d %s", c, b)
	}
	if e.st.Setting("bot_admin_ids") != "123, @foo_bar" {
		t.Fatal("a refused save must not change the setting")
	}

	var mu sync.Mutex
	var probed []int64
	e.svc.BotName = func() (string, error) { return "azadbot", nil }
	e.svc.Probe = func(chat int64, text string) error {
		mu.Lock()
		probed = append(probed, chat)
		mu.Unlock()
		if chat == 123 {
			return errors.New("telegram sendMessage: Bad Request: chat not found")
		}
		return nil
	}
	type res struct {
		Bot     string   `json:"bot"`
		Pending []string `json:"pending"`
		Admins  []struct {
			ID   int64  `json:"id"`
			OK   bool   `json:"ok"`
			Code string `json:"code"`
		} `json:"admins"`
	}
	check := func() res {
		c, b, _ := e.do("POST", "/secret/api/bot/test", map[string]string{})
		mustCode(t, 200, c, b)
		var r res
		if err := json.Unmarshal(b, &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := check()
	if r.Bot != "azadbot" || len(r.Admins) != 1 || r.Admins[0].OK || r.Admins[0].Code != "notStarted" || len(r.Pending) != 1 || r.Pending[0] != "foo_bar" {
		t.Fatalf("first check: %+v", r)
	}

	// the person behind @Foo_bar writes to the bot once: the entry becomes their numeric id
	if e.svc.BindAdmin(999, "someone_else") {
		t.Fatal("an unrelated username must not bind")
	}
	if !e.svc.BindAdmin(555, "Foo_Bar") {
		t.Fatal("the listed username must bind")
	}
	if got := e.st.Setting("bot_admin_ids"); got != "123, 555" {
		t.Fatalf("after binding: %q", got)
	}
	r = check()
	if len(r.Admins) != 2 || !r.Admins[1].OK || r.Admins[1].ID != 555 || len(r.Pending) != 0 {
		t.Fatalf("second check: %+v", r)
	}

	// a stolen username later cannot take over: the entry is a number now
	if e.svc.BindAdmin(666, "foo_bar") {
		t.Fatal("a bound admin must not be re-bound to another account")
	}

	// no token: the panel says so instead of probing
	if err := e.st.SetSetting("bot_token", ""); err != nil {
		t.Fatal(err)
	}
	c, b, _ = e.do("POST", "/secret/api/bot/test", map[string]string{})
	mustCode(t, 200, c, b)
	if !strings.Contains(string(b), `"tokenCode":"noToken"`) {
		t.Fatalf("no token: %s", b)
	}
}

func TestMiniAppBindsAdminByUsername(t *testing.T) {
	e := newEnv(t)
	if err := e.st.SetSetting("bot_admin_ids", "@zed_admin"); err != nil {
		t.Fatal(err)
	}
	init := tgapp.SignWith(tgTestKey, "123456:test-token", tgapp.User{ID: 777, Username: "Zed_Admin"}, time.Now())
	if c, b, _ := e.do("GET", "/app-test/api/admin/status", nil, "X-Tg-Init", init); c != 200 {
		t.Fatalf("admin by username: %d %s", c, b)
	}
	if got := e.st.Setting("bot_admin_ids"); got != "777" {
		t.Fatalf("stored %q", got)
	}
	other := tgapp.SignWith(tgTestKey, "123456:test-token", tgapp.User{ID: 778, Username: "zed_admin"}, time.Now())
	if c, _, _ := e.do("GET", "/app-test/api/admin/status", nil, "X-Tg-Init", other); c != 403 {
		t.Fatalf("someone who takes the name later must not be admin: %d", c)
	}
}

func TestManagerChangesAreReported(t *testing.T) {
	e := newEnv(t)
	e.login()
	c, b, _ := e.do("POST", "/secret/api/inbounds", map[string]any{"port": 20631, "protocol": "vless", "network": "tcp", "security": "none"})
	mustCode(t, 200, c, b)
	var inb store.Inbound
	_ = json.Unmarshal(b, &inb)
	cl := &store.Client{InboundID: inb.ID, Email: "cust", UUID: "00000000-0000-4000-8000-000000000009", SubID: "subcust000000009", Enable: true, TgUserID: 42, TotalBytes: 1 << 30}
	if err := e.st.InsertClient(cl); err != nil {
		t.Fatal(err)
	}
	type ev struct {
		before, after store.Client
		reset         bool
	}
	evs := make(chan ev, 8)
	gone := make(chan store.Client, 1)
	e.svc.Changed = func(b, a store.Client, reset bool) { evs <- ev{b, a, reset} }
	e.svc.Removed = func(c store.Client) { gone <- c }
	next := func() ev {
		select {
		case v := <-evs:
			return v
		case <-time.After(3 * time.Second):
			t.Fatal("no change report")
			return ev{}
		}
	}

	e.st.MarkNotice(cl.ID, "q80", "", 1)
	e.st.MarkNotice(cl.ID, "exp3", "5", 1)
	body := *cl
	body.TotalBytes = 20 << 30
	c, b, _ = e.do("PUT", "/secret/api/clients/"+itoa(cl.ID), body)
	mustCode(t, 200, c, b)
	v := next()
	if v.reset || v.before.TotalBytes != 1<<30 || v.after.TotalBytes != 20<<30 {
		t.Fatalf("volume change: %+v", v)
	}
	if e.st.NoticeAt(cl.ID, "q80") != 0 {
		t.Fatal("a new quota must get its own 80% warning")
	}
	if e.st.NoticeAt(cl.ID, "exp3") == 0 {
		t.Fatal("changing the quota must not repeat the expiry warning")
	}

	c, b, _ = e.do("POST", "/secret/api/clients/"+itoa(cl.ID)+"/reset", map[string]any{})
	mustCode(t, 200, c, b)
	if v := next(); !v.reset {
		t.Fatalf("reset: %+v", v)
	}

	c, b, _ = e.do("DELETE", "/secret/api/clients/"+itoa(cl.ID), nil)
	mustCode(t, 200, c, b)
	select {
	case g := <-gone:
		if g.Email != "cust" || g.TgUserID != 42 {
			t.Fatalf("removed: %+v", g)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no removal report")
	}
}

func TestWarpTestEndpoint(t *testing.T) {
	e := newEnv(t)
	e.login()
	if c, _, _ := e.do("POST", "/secret/api/warp/test", map[string]any{}); c != 400 {
		t.Fatalf("no account: want 400, got %d", c)
	}
	dir := filepath.Join(e.dir, "warp")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	profile := "[Interface]\nPrivateKey = priv\nAddress = 172.16.0.2/32\nMTU = 1280\n\n[Peer]\nPublicKey = pub\nAllowedIPs = 0.0.0.0/0\nEndpoint = no-such-host.invalid:2408\n"
	_ = os.WriteFile(filepath.Join(dir, "wgcf-profile.conf"), []byte(profile), 0600)
	_ = os.WriteFile(filepath.Join(dir, "wgcf-account.toml"), []byte("access_token = 't'\ndevice_id = 'd'\nclient_id = 'qBoV'\n"), 0600)
	c, b, _ := e.do("POST", "/secret/api/warp/test", map[string]any{})
	mustCode(t, 200, c, b)
	var rep struct {
		OK       bool   `json:"ok"`
		Step     string `json:"step"`
		Error    string `json:"error"`
		Endpoint string `json:"endpoint"`
	}
	_ = json.Unmarshal(b, &rep)
	if rep.OK || rep.Step != "endpoint" || !strings.Contains(rep.Error, "no-such-host.invalid") || rep.Endpoint != "no-such-host.invalid:2408" {
		t.Fatalf("an endpoint that cannot be resolved must be reported as such: %s", b)
	}
}

// The reported failure: the WARP endpoint name also has an IPv6 address, the server has no IPv6 route,
// and the core's handshake never completed. The config must carry an IPv4 address, not the name.
func TestWarpEndpointIsPinnedToIPv4(t *testing.T) {
	e := newEnv(t)
	e.login()
	old := warpconfig.Lookup4
	warpconfig.Lookup4 = func(_ context.Context, host string) ([]string, error) {
		return []string{"2606:4700:d0::a29f:c001", "127.0.0.9"}, nil
	}
	defer func() { warpconfig.Lookup4 = old }()

	dir := filepath.Join(e.dir, "warp")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	key := "gNoDO8SXaZVRsn6mXSyIL2tIFe17YVgGnS4rGoDBcF0="
	pub := "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo="
	profile := "[Interface]\nPrivateKey = " + key + "\nAddress = 172.16.0.2/32\nMTU = 1280\n\n[Peer]\nPublicKey = " + pub + "\nAllowedIPs = 0.0.0.0/0\nEndpoint = engage.example.test:2408\n"
	_ = os.WriteFile(filepath.Join(dir, "wgcf-profile.conf"), []byte(profile), 0600)
	_ = os.WriteFile(filepath.Join(dir, "wgcf-account.toml"), []byte("access_token = 't'\ndevice_id = 'd'\nclient_id = 'qBoV'\n"), 0600)

	c, b, _ := e.do("POST", "/secret/api/inbounds", map[string]any{"port": 20641, "protocol": "vless", "network": "tcp", "security": "none"})
	mustCode(t, 200, c, b)
	var inb store.Inbound
	_ = json.Unmarshal(b, &inb)
	c, b, _ = e.do("POST", "/secret/api/warp/routes", map[string]any{"ids": []int64{inb.ID}})
	mustCode(t, 200, c, b)
	c, b, _ = e.do("POST", "/secret/api/warp/xray", map[string]any{"enabled": true})
	mustCode(t, 200, c, b)

	cfg, err := os.ReadFile(filepath.Join(e.dir, "xray-config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cfg), "127.0.0.9:2408") || strings.Contains(string(cfg), "engage.example.test") {
		t.Fatalf("the running config must use the IPv4 address:\n%s", cfg)
	}
	// and the next restart still works when the name cannot be resolved: the last good address is reused
	warpconfig.Lookup4 = func(context.Context, string) ([]string, error) { return nil, errors.New("dns down") }
	if err := e.svc.X.Restart(); err != nil {
		t.Fatal(err)
	}
	cfg, _ = os.ReadFile(filepath.Join(e.dir, "xray-config.json"))
	if !strings.Contains(string(cfg), "127.0.0.9:2408") {
		t.Fatalf("the last good address must be reused when DNS fails:\n%s", cfg)
	}
}

// Behind a trusted proxy, failed logins are counted per visitor, not per proxy; from anyone else the
// header means nothing.
func TestLoginLimitUsesTheRealClientBehindATrustedProxy(t *testing.T) {
	e := newEnv(t)
	bad := func(ip string) int {
		h := []string{}
		if ip != "" {
			h = []string{"CF-Connecting-IP", ip}
		}
		c, _, _ := e.do("POST", "/secret/api/login", map[string]string{"username": "admin", "password": "wrong"}, h...)
		return c
	}
	// Not trusted: 127.0.0.1 is the client whatever the header says, so rotating the header does not help.
	for i := 0; i < 5; i++ {
		if c := bad("203.0.113." + string(rune('1'+i))); c != 401 {
			t.Fatalf("attempt %d: %d", i, c)
		}
	}
	if c := bad("203.0.113.99"); c != 429 {
		t.Fatalf("a spoofed header got around the limit: %d", c)
	}

	// Trusted: the test client is 127.0.0.1, which is now a proxy. Fresh limiter state.
	e2 := newEnv(t)
	e2.login() // establishes a session for the settings call
	if c, b, _ := e2.do("POST", "/secret/api/settings", map[string]string{"trusted_proxies": "127.0.0.1, nonsense"}); c != 400 {
		t.Fatalf("invalid list accepted: %d %s", c, b)
	}
	if c, b, _ := e2.do("POST", "/secret/api/settings", map[string]string{"trusted_proxies": "127.0.0.1"}); c != 200 {
		t.Fatalf("save: %d %s", c, b)
	}
	if got := e2.st.Setting("trusted_proxies"); got != "127.0.0.1/32" {
		t.Fatalf("stored %q", got)
	}
	e2.cl.Jar, _ = cookiejar.New(nil) // log out
	badFrom := func(ip string) int {
		c, _, _ := e2.do("POST", "/secret/api/login", map[string]string{"username": "admin", "password": "wrong"}, "X-Forwarded-For", ip)
		return c
	}
	for i := 0; i < 5; i++ {
		if c := badFrom("198.51.100.1"); c != 401 {
			t.Fatalf("attempt %d: %d", i, c)
		}
	}
	if c := badFrom("198.51.100.1"); c != 429 {
		t.Fatalf("visitor A should be blocked: %d", c)
	}
	if c := badFrom("198.51.100.2"); c != 401 {
		t.Fatalf("visitor B must not be blocked by A's failures: %d", c)
	}
}

// A new subscription link: the old one dies at once, all of a customer's clients move together, the customer
// is told on Telegram, and the proxy credentials (UUID) are not touched.
func TestRotateSubscriptionLink(t *testing.T) {
	e := newEnv(t)
	e.login()
	_ = e.st.SetSetting("sub_path", "/sub")
	_ = e.st.SetSetting("sub_port", "2083")
	c, b, _ := e.do("POST", "/secret/api/inbounds", map[string]any{"port": 20641, "protocol": "vless", "network": "tcp", "security": "none"})
	mustCode(t, 200, c, b)
	var i1 store.Inbound
	_ = json.Unmarshal(b, &i1)
	c, b, _ = e.do("POST", "/secret/api/inbounds", map[string]any{"port": 20642, "protocol": "vless", "network": "tcp", "security": "none"})
	mustCode(t, 200, c, b)
	var i2 store.Inbound
	_ = json.Unmarshal(b, &i2)
	mk := func(in store.Inbound, email, uuid, sub string, tg int64) *store.Client {
		cl := &store.Client{InboundID: in.ID, Email: email, UUID: uuid, SubID: sub, Enable: true, TgUserID: tg, TotalBytes: 1 << 30}
		if err := e.st.InsertClient(cl); err != nil {
			t.Fatal(err)
		}
		return cl
	}
	a := mk(i1, "a-one", "00000000-0000-4000-8000-0000000000a1", "oldsubid00000001", 77)
	a2 := mk(i2, "a-two", "00000000-0000-4000-8000-0000000000a2", "oldsubid00000001", 77) // same customer
	other := mk(i1, "other", "00000000-0000-4000-8000-0000000000b1", "othersub00000002", 88)
	e.st.NoteSubFetch("oldsubid00000001", "198.51.100.4", "Hiddify/2", time.Now().Unix())

	var mu sync.Mutex
	var sent []string
	e.svc.Notify = func(chat int64, text string) { mu.Lock(); sent = append(sent, text); mu.Unlock() }

	// not logged in
	e.cl.Jar, _ = cookiejar.New(nil)
	if c, _, _ := e.do("POST", "/secret/api/clients/"+strconv.FormatInt(a.ID, 10)+"/rotate-sub", nil); c != 401 {
		t.Fatalf("anonymous rotate: %d", c)
	}
	e.login()
	if c, _, _ := e.do("POST", "/secret/api/clients/999999/rotate-sub", nil); c != 404 {
		t.Fatalf("unknown client: %d", c)
	}
	c, b, _ = e.do("POST", "/secret/api/clients/"+strconv.FormatInt(a.ID, 10)+"/rotate-sub", nil)
	mustCode(t, 200, c, b)
	var out struct {
		Client store.Client `json:"client"`
		Sub    string       `json:"sub"`
		Told   bool         `json:"told"`
	}
	_ = json.Unmarshal(b, &out)
	if out.Client.SubID == "" || out.Client.SubID == "oldsubid00000001" || len(out.Client.SubID) < 16 || !strings.Contains(out.Sub, out.Client.SubID) {
		t.Fatalf("new id: %+v sub=%q", out.Client, out.Sub)
	}
	if !out.Told {
		t.Fatalf("customer with Telegram and a public address must be told: %s", b)
	}
	mu.Lock()
	if len(sent) != 1 || !strings.Contains(sent[0], out.Client.SubID) || strings.Contains(sent[0], "oldsubid") {
		t.Fatalf("message to the customer: %q", sent)
	}
	mu.Unlock()

	// both clients of that customer moved, the UUID did not, the other customer is untouched
	got1, _ := e.st.Client(a.ID)
	got2, _ := e.st.Client(a2.ID)
	gotO, _ := e.st.Client(other.ID)
	if got1.SubID != out.Client.SubID || got2.SubID != out.Client.SubID {
		t.Fatalf("a customer's clients must share the new id: %q %q", got1.SubID, got2.SubID)
	}
	if got1.UUID != a.UUID || got2.UUID != a2.UUID {
		t.Fatal("the proxy credentials must not change")
	}
	if gotO.SubID != "othersub00000002" {
		t.Fatalf("another customer's link changed: %q", gotO.SubID)
	}
	if ag, _ := e.st.SubAgents("oldsubid00000001"); len(ag) != 0 {
		t.Fatalf("downloads of the dead link were kept: %v", ag)
	}

	// old link dead, new one works, other customer's link still works
	e.cl.Jar, _ = cookiejar.New(nil)
	if c, _, _ := e.do("GET", "/sub/oldsubid00000001", nil, "Accept", "*/*"); c != 404 {
		t.Fatalf("old link still answers: %d", c)
	}
	if c, b, _ := e.do("GET", "/sub/"+out.Client.SubID, nil, "Accept", "*/*"); c != 200 {
		t.Fatalf("new link: %d %s", c, b)
	}
	if c, _, _ := e.do("GET", "/sub/othersub00000002", nil, "Accept", "*/*"); c != 200 {
		t.Fatalf("other customer's link: %d", c)
	}
}
