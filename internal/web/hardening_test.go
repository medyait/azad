package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"azad/internal/auth"
	"azad/internal/node"
	"azad/internal/service"
	"azad/internal/store"
	"azad/internal/tgapp"
	"azad/internal/xray"
)

// The checks of the security review of 2.8.0. Each test states a rule the panel must keep.

func (e *env) cookie() string {
	for _, c := range e.cl.Jar.Cookies(mustURL(e.srv.URL)) {
		if c.Name == cookieName {
			return c.Value
		}
	}
	return ""
}

func (e *env) with(cookie, method, path string, body any) (int, []byte) {
	b, _ := json.Marshal(body)
	rq, _ := http.NewRequest(method, e.srv.URL+path, bytes.NewReader(b))
	rq.Header.Set("X-Requested-With", "azad")
	rq.AddCookie(&http.Cookie{Name: cookieName, Value: cookie})
	rs, err := http.DefaultClient.Do(rq)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rs.Body.Close()
	out, _ := io.ReadAll(rs.Body)
	return rs.StatusCode, out
}

func TestSigningOutEndsTheSessionOnTheServer(t *testing.T) {
	e := newEnv(t)
	e.login()
	ck := e.cookie()
	if c, _ := e.with(ck, "GET", "/secret/api/me", nil); c != 200 {
		t.Fatal(c)
	}
	e.do("POST", "/secret/api/logout", map[string]string{})
	if c, _ := e.with(ck, "GET", "/secret/api/me", nil); c != 401 {
		t.Errorf("the cookie still works after signing out: %d", c)
	}
	e.login()
	other := e.cookie()
	e.login()
	if c, _, _ := e.do("POST", "/secret/api/sessions/end-others", map[string]string{}); c != 200 {
		t.Fatal(c)
	}
	if c, _ := e.with(other, "GET", "/secret/api/me", nil); c != 401 {
		t.Errorf("another device is still signed in: %d", c)
	}
	if c, _, _ := e.do("GET", "/secret/api/me", nil); c != 200 {
		t.Errorf("this device was signed out too: %d", c)
	}
}

func TestTurningTwoFactorOnEndsOtherSessions(t *testing.T) {
	e := newEnv(t)
	e.login()
	other := e.cookie()
	e.login()
	_, b, _ := e.do("POST", "/secret/api/security/2fa/setup", map[string]any{})
	var su struct{ Secret string }
	_ = json.Unmarshal(b, &su)
	c, b, _ := e.do("POST", "/secret/api/security/2fa/enable", map[string]string{"code": e.codeAt(su.Secret, 0)})
	mustCode(t, 200, c, b)
	if c, _ := e.with(other, "GET", "/secret/api/me", nil); c != 401 {
		t.Errorf("a session opened without a code survived: %d", c)
	}
}

// A session alone, without the password typed recently, cannot take the panel over.
func TestSensitiveChangesNeedThePasswordAgain(t *testing.T) {
	e := newEnv(t)
	e.login()
	if _, err := e.st.DB.Exec("UPDATE sessions SET sudo_until=0"); err != nil {
		t.Fatal(err)
	}
	type call struct {
		method, path string
		body         any
	}
	calls := []call{
		{"POST", "/secret/api/backup", map[string]string{"pass": "travel-pass-1"}},
		{"POST", "/secret/api/staff", map[string]any{"username": "newone", "password": "longpassword", "perms": []string{"clients"}}},
		{"POST", "/secret/api/nodes", map[string]any{"name": "n", "country": "DE", "host": "203.0.113.4"}},
		{"POST", "/secret/api/security/2fa/setup", map[string]any{}},
		{"POST", "/secret/api/security/access", map[string]any{"allow": ""}},
		{"POST", "/secret/api/settings", map[string]string{"password": "another-pass-1"}},
		{"POST", "/secret/api/settings", map[string]string{"username": "mallory"}},
		{"POST", "/secret/api/settings", map[string]string{"bot_admin_ids": "666"}},
		{"POST", "/secret/api/settings", map[string]string{"bot_card_info": "another card"}},
		{"POST", "/secret/api/settings", map[string]string{"trial_enabled": "1"}},
		{"POST", "/secret/api/settings", map[string]string{"trial_mb": "900"}},
		{"POST", "/secret/api/settings", map[string]string{"trial_hours": "48"}},
		{"POST", "/secret/api/settings", map[string]string{"trial_daily": "500"}},
		{"POST", "/secret/api/settings", map[string]string{"tut_android": "get it here"}},
		{"POST", "/secret/api/settings", map[string]string{"tut_ios": "x"}},
		{"POST", "/secret/api/settings", map[string]string{"tut_windows": "x"}},
		{"POST", "/secret/api/settings", map[string]string{"tut_other": "x"}},
		{"POST", "/secret/api/settings", map[string]string{"bot_token": "1:other"}},
		{"POST", "/secret/api/settings", map[string]string{"backup_pass": "0123456789ab"}},
		{"POST", "/secret/api/sellers", map[string]any{"name": "x", "percent": 100}},
		{"PUT", "/secret/api/sellers/1", map[string]any{"percent": 100}},
		{"POST", "/secret/api/sellers/1/wallet", map[string]any{"gb": 500}},
		{"POST", "/secret/api/sellers/1/customers", map[string]any{"tgUserId": 5}},
		{"DELETE", "/secret/api/sellers/1/customers/5", nil},
		{"DELETE", "/secret/api/receipt-channel", nil},
	}
	for _, x := range calls {
		c, b, _ := e.do(x.method, x.path, x.body)
		if c != 403 || !bytes.Contains(b, []byte(`"needSudo":true`)) {
			t.Errorf("%s %s %v: %d %.80s", x.method, x.path, x.body, c, b)
		}
	}
	if e.st.Setting("bot_admin_ids") != "900" || e.st.Setting("username") != "admin" {
		t.Error("a refused change was saved")
	}
	if c, b, _ := e.do("POST", "/secret/api/settings", map[string]string{"support_text": "hi"}); c != 200 {
		t.Errorf("an ordinary setting must not ask: %d %s", c, b)
	}
	if c, _, _ := e.do("POST", "/secret/api/sudo", map[string]string{"password": "wrong"}); c != 403 {
		t.Errorf("wrong password: %d", c)
	}
	c, b, _ := e.do("POST", "/secret/api/sudo", map[string]string{"password": "correct-horse-1"})
	mustCode(t, 200, c, b)
	c, b, _ = e.do("POST", "/secret/api/settings", map[string]string{"bot_admin_ids": "901"})
	mustCode(t, 200, c, b)
}

func TestSecretsAreNotSentBackToThePage(t *testing.T) {
	e := newEnv(t)
	e.login()
	c, b, _ := e.do("POST", "/secret/api/settings", map[string]string{"backup_pass": "a-long-backup-pass"})
	mustCode(t, 200, c, b)
	_, b, _ = e.do("GET", "/secret/api/settings", nil)
	if bytes.Contains(b, []byte("test-token")) || bytes.Contains(b, []byte("a-long-backup-pass")) {
		t.Error("a secret is in the settings answer")
	}
	var m map[string]string
	_ = json.Unmarshal(b, &m)
	if m["bot_token_set"] != "1" || m["backup_pass_set"] != "1" {
		t.Errorf("the page must learn that they are set: %v %v", m["bot_token_set"], m["backup_pass_set"])
	}
	e.do("POST", "/secret/api/settings", map[string]string{"bot_token": "", "support_text": "x"})
	if e.st.Setting("bot_token") == "" {
		t.Error("an empty field erased the token")
	}
	e.do("POST", "/secret/api/settings", map[string]string{"bot_token_clear": "1"})
	if e.st.Setting("bot_token") != "" {
		t.Error("the token was not cleared when asked")
	}
}

func TestParallelGuessesDoNotPassTheLimit(t *testing.T) {
	e := newEnv(t)
	var wg sync.WaitGroup
	var mu sync.Mutex
	n := map[int]int{}
	for i := 0; i < 60; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, _ := e.with("", "POST", "/secret/api/login", map[string]string{"username": "admin", "password": "not-it"})
			mu.Lock()
			n[c]++
			mu.Unlock()
		}()
	}
	wg.Wait()
	if n[401] != loginMax || n[429] != 60-loginMax {
		t.Errorf("%v: want %d checked and the rest refused", n, loginMax)
	}
}

func TestHeadersCannotPassForTheMachineItself(t *testing.T) {
	tp := trusted(t, "10.0.0.5, 173.245.48.0/20")
	for name, r := range map[string]*http.Request{
		"cf header, plain proxy":   req("10.0.0.5:1", "CF-Connecting-IP", "127.0.0.1", "X-Forwarded-For", "198.51.100.66"),
		"cf header, other address": req("10.0.0.5:1", "CF-Connecting-IP", "192.0.2.99", "X-Forwarded-For", "198.51.100.66"),
	} {
		if got := ClientIP(r, tp); got != "198.51.100.66" {
			t.Errorf("%s: %s", name, got)
		}
	}
	for name, r := range map[string]*http.Request{
		"forwarded loopback": req("10.0.0.5:1", "X-Forwarded-For", "127.0.0.1"),
		"real-ip loopback":   req("10.0.0.5:1", "X-Real-IP", "::1"),
		"mapped loopback":    req("10.0.0.5:1", "X-Forwarded-For", "::ffff:127.0.0.1"),
		"cloudflare":         req("173.245.48.9:1", "CF-Connecting-IP", "127.0.0.1"),
	} {
		if got := ClientIP(r, tp); strings.HasPrefix(got, "127.") || got == "::1" {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestAllowlistKeepsNodesAndHiddenProxiesOut(t *testing.T) {
	e := newEnv(t)
	_ = e.st.SetSetting("panel_allow", "198.51.100.1/32")
	e.app.nodeIPs.refresh([]store.Node{{Host: "203.0.113.7", Enable: true}})
	r := func(remote, path string, hdr ...string) *http.Request {
		x := req(remote, hdr...)
		x.URL.Path = path
		return x
	}
	for _, c := range []struct {
		name string
		r    *http.Request
		want bool
	}{
		{"listed", r("198.51.100.1:5", "/secret/"), true},
		{"stranger", r("198.51.100.2:5", "/secret/"), false},
		{"node, its API", r("203.0.113.7:5", "/secret"+node.APIPrefix+"/sync"), true},
		{"node, login page", r("203.0.113.7:5", "/secret/api/login"), false},
		{"ssh tunnel", r("127.0.0.1:5", "/secret/"), true},
		{"unlisted local proxy", r("127.0.0.1:5", "/secret/", "X-Forwarded-For", "198.51.100.2"), false},
	} {
		if got := e.app.requestAllowed(c.r); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestClientFieldsThatWouldBreakTheCoreAreRefused(t *testing.T) {
	e := newEnv(t)
	e.login()
	_, ib := e.makeInbound(map[string]any{"remark": "b", "port": 21772, "protocol": "vmess", "network": "ws", "security": "none", "path": "/x", "enable": true})
	e.newStaff("sales", []string{"clients"}, 0)
	st := e.asUser("sales", "staff-pass-1")
	mk := func(m map[string]any) int {
		m["inboundId"], m["enable"] = ib.ID, true
		c, _, _ := st.do("POST", "/secret/api/clients", m)
		return c
	}
	if c := mk(map[string]any{"email": "bob"}); c != 200 {
		t.Fatal(c)
	}
	for name, m := range map[string]map[string]any{
		"same name, other case": {"email": "BOB"},
		"uncountable name":      {"email": "a>>>b"},
		"bad uuid":              {"email": "x1", "uuid": strings.Repeat("z", 60)},
		"negative quota":        {"email": "x2", "totalBytes": -1},
		"odd sub id":            {"email": "x3", "subId": "../../x"},
	} {
		if c := mk(m); c != 400 && c != 409 {
			t.Errorf("%s: %d", name, c)
		}
	}
	cs, _ := e.st.Clients("")
	if len(cs) != 1 {
		t.Fatalf("%d clients", len(cs))
	}
	in := cs[0]
	in.TotalBytes = -5
	if c, _, _ := st.do("PUT", fmt.Sprintf("/secret/api/clients/%d", in.ID), in); c != 400 {
		t.Errorf("a negative quota (unlimited) on edit: %d", c)
	}
	if err := e.svc.X.Restart(); err != nil {
		t.Errorf("the core does not start: %v", err)
	}
}

func TestPathsThatWouldCrashTheRouterAreRefusedAndSurvived(t *testing.T) {
	e := newEnv(t)
	e.login()
	for _, x := range [][2]string{{"sub_path", "/t"}, {"sub_path", "/t/x"}, {"sub_path", "/ta"}, {"sub_path", "/app-test"}, {"sub_path", "/a b"}, {"web_base", "/a{b"}, {"web_base", "/a b"}, {"web_base", "/a/../b"}} {
		if c, _, _ := e.do("POST", "/secret/api/settings", map[string]string{x[0]: x[1], "support_text": "half-saved"}); c != 400 {
			t.Errorf("%s=%s: %d", x[0], x[1], c)
		}
		old := e.st.Setting(x[0])
		_ = e.st.SetSetting(x[0], x[1]) // stored by an older version
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s=%s keeps the panel from starting: %v", x[0], x[1], r)
				}
			}()
			e.app.panelHandler()
			e.app.SubscriptionHandler()
		}()
		_ = e.st.SetSetting(x[0], old)
	}
	if e.st.Setting("support_text") != "" {
		t.Error("a refused save left other fields changed")
	}
}

func TestPublicPortAnswersEveryUnknownAddressTheSame(t *testing.T) {
	e := newEnv(t)
	h := httptest.NewServer(e.app.SubscriptionHandler())
	defer h.Close()
	get := func(m, p string) string {
		rq, _ := http.NewRequest(m, h.URL+p, nil)
		rs, err := http.DefaultClient.Do(rq)
		if err != nil {
			t.Fatal(err)
		}
		defer rs.Body.Close()
		b, _ := io.ReadAll(rs.Body)
		rs.Header.Del("Date")
		return fmt.Sprint(rs.StatusCode, rs.Header, string(b))
	}
	want := get("GET", "/")
	for _, x := range [][2]string{{"GET", "/t/anything"}, {"GET", "/t/anything-longer-than-that-0/info"}, {"GET", "/t/x/a/t.js"}, {"POST", "/t/x/report"}, {"GET", "/ta/t.js"},
		{"GET", "/sub/nonexistent1"}, {"GET", "/sub/nonexistent1/qr.png"}, {"POST", "/sub/nonexistent1"}, {"GET", "/sub"}, {"DELETE", "/t/x"}} {
		if got := get(x[0], x[1]); got != want {
			t.Errorf("%s %s stands out:\n%s\n%s", x[0], x[1], got, want)
		}
	}
}

func TestRenewalCannotShrinkThePriceAndKeepTheLocations(t *testing.T) {
	e := newEnv(t)
	e.login()
	var ids []int64
	for i := 0; i < 3; i++ {
		_, ib := e.makeInbound(map[string]any{"remark": fmt.Sprint("L", i), "port": 21780 + i, "protocol": "vmess", "network": "ws", "security": "none", "path": "/x", "enable": true})
		ids = append(ids, ib.ID)
	}
	big, small := e.planWith("three", 100, ids), e.planWith("one", 100, ids[:1])
	if _, err := e.svc.ApproveOrder(e.order(5555, big, 0)); err != nil {
		t.Fatal(err)
	}
	c := e.group(5555)[0]
	if _, _, err := e.svc.CreateOrder(5555, "u", small.ID, c.ID); err != service.ErrPlanTooSmall {
		t.Errorf("renewing three locations with a one-location plan: %v", err)
	}
	all, _ := e.st.Plans(true)
	if ps := e.svc.PlansFor(all, c); len(ps) != 1 || ps[0].ID != big.ID {
		t.Errorf("plans offered for the renewal: %+v", ps)
	}
	if _, _, err := e.svc.CreateOrder(5555, "u", big.ID, c.ID); err != nil {
		t.Errorf("the right plan: %v", err)
	}
	if _, err := e.svc.ApproveOrder(e.order(6666, small, 0)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.svc.CreateOrder(6666, "u", big.ID, e.group(6666)[0].ID); err != nil {
		t.Errorf("one location may be renewed with any plan: %v", err)
	}
}

func TestMiniAppAdminNeedsTelegramsSignature(t *testing.T) {
	e := newEnv(t)
	e.login()
	priv, pub, _ := xray.GenRealityKeys()
	_ = e.st.SaveInbound(&store.Inbound{Remark: "r", Port: 21790, Protocol: "vless", Network: "tcp", Security: "reality", RealityDest: "a.com:443", RealitySNI: "a.com", RealityPriv: priv, RealityPub: pub, RealitySID: "ab", Enable: true})
	h := httptest.NewServer(e.app.SubscriptionHandler())
	defer h.Close()
	call := func(init, path string, body any) (int, []byte) {
		m, rd := "GET", io.Reader(nil)
		if body != nil {
			b, _ := json.Marshal(body)
			m, rd = "POST", bytes.NewReader(b)
		}
		rq, _ := http.NewRequest(m, h.URL+"/app-test/api/"+path, rd)
		rq.Header.Set("X-Tg-Init", init)
		rq.Header.Set("X-Requested-With", "azad")
		rs, err := http.DefaultClient.Do(rq)
		if err != nil {
			t.Fatal(err)
		}
		defer rs.Body.Close()
		b, _ := io.ReadAll(rs.Body)
		return rs.StatusCode, b
	}
	const tk = "123456:test-token"
	if c, _ := call(tgapp.Sign(tk, tgapp.User{ID: 900}, time.Now()), "admin/inbounds", nil); c != 401 {
		t.Errorf("the bot token alone opens the admin section: %d", c)
	}
	adm := tgapp.SignWith(tgTestKey, tk, tgapp.User{ID: 900}, time.Now())
	c, b := call(adm, "admin/inbounds", nil)
	mustCode(t, 200, c, b)
	if bytes.Contains(b, []byte(priv)) {
		t.Error("the Reality private key is sent to the mini app")
	}
	_ = e.st.SetSetting("tg_app_admin", "0")
	if c, _ := call(adm, "admin/inbounds", nil); c != 403 {
		t.Errorf("the admin section is switched off: %d", c)
	}

	p := e.planWith("p", 1, nil)
	cust, got := tgapp.Sign(tk, tgapp.User{ID: 4242}, time.Now()), map[int]int{}
	for i := 0; i < 40; i++ {
		c, _ := call(cust, "order", map[string]any{"planId": p.ID})
		got[c]++
	}
	var rows int
	_ = e.st.DB.QueryRow("SELECT count(*) FROM orders WHERE tg_user_id=4242").Scan(&rows)
	if rows != 1 || got[200] != 8 || got[429] != 32 {
		t.Errorf("one user, 40 identical orders: %d rows, answers %v", rows, got)
	}
}

// The core must not keep a record of who connects where.
func TestCoreConfigKeepsNoAccessLog(t *testing.T) {
	e := newEnv(t)
	b, err := e.svc.X.BuildConfig()
	if err != nil {
		t.Fatal(err)
	}
	var d struct{ Log map[string]string }
	_ = json.Unmarshal(b, &d)
	if d.Log["access"] != "none" {
		t.Errorf("log section: %v", d.Log)
	}
}

func TestPasswordHashIsUpgradedAtLogin(t *testing.T) {
	e := newEnv(t)
	old := e.st.Setting("password_hash")
	auth.Iterations = 2000
	defer func() { auth.Iterations = 1000 }()
	e.login()
	if now := e.st.Setting("password_hash"); now == old || auth.NeedsRehash(now) || !auth.CheckPassword("correct-horse-1", now) {
		t.Error("the hash was not replaced with a stronger one")
	}
}

func mustURL(s string) *url.URL {
	u, err := url.Parse(s)
	if err != nil {
		panic(err)
	}
	return u
}
