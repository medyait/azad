package web

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"azad/internal/auth"
	"azad/internal/node"
)

// try is do() that hands back a transport error (an aborted connection) instead of failing the test, and can
// use any client. A request "from" an address is a request through the trusted proxy 127.0.0.1 that says so.
func (e *env) try(cl *http.Client, from, method, path string, body any) (int, []byte, error) {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, rd)
	req.Header.Set("X-Requested-With", "azad")
	req.Header.Set("Content-Type", "application/json")
	if from != "" {
		req.Header.Set("X-Forwarded-For", from)
	}
	resp, err := cl.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b, nil
}

func (e *env) freshClient() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

var codeBase sync.Map

func (e *env) codeAt(secret string, stepDelta int64) string {
	e.t.Helper()
	// the step is fixed the first time a secret is used, so a 30-second boundary passing in the middle of a
	// test cannot turn "the code that was just spent" into "the next one"
	base, _ := codeBase.LoadOrStore(secret, auth.TOTPStep(time.Now()))
	c, err := auth.TOTPCode(secret, base.(int64)+stepDelta)
	if err != nil {
		e.t.Fatal(err)
	}
	return c
}

type loginAnswer struct {
	Error   string `json:"error"`
	Need2FA bool   `json:"need2fa"`
	Bad2FA  bool   `json:"bad2fa"`
}

func (e *env) loginAs(cl *http.Client, from, user, pass, code string) (int, loginAnswer) {
	e.t.Helper()
	body := map[string]string{"username": user, "password": pass}
	if code != "" {
		body["code"] = code
	}
	c, b, err := e.try(cl, from, "POST", "/secret/api/login", body)
	if err != nil {
		e.t.Fatal(err)
	}
	var a loginAnswer
	_ = json.Unmarshal(b, &a)
	return c, a
}

func (e *env) sessionWorks(cl *http.Client) bool {
	c, _, err := e.try(cl, "", "GET", "/secret/api/status", nil)
	return err == nil && c == 200
}

// ---------- two-factor login ----------

func TestTwoFactorLoginFlow(t *testing.T) {
	e := newEnv(t)
	_ = e.st.SetSetting("trusted_proxies", "127.0.0.1") // so tests can come "from" other addresses
	e.login()

	// setup hands out a secret, an otpauth address and a QR image; nothing is on yet
	c, b, _ := e.do("POST", "/secret/api/security/2fa/setup", map[string]any{})
	mustCode(t, 200, c, b)
	var setup struct{ Secret, URI, QR string }
	_ = json.Unmarshal(b, &setup)
	if len(setup.Secret) != 32 || !strings.HasPrefix(setup.URI, "otpauth://totp/Azad:admin@panel.test?") || !strings.HasPrefix(setup.QR, "data:image/png;base64,") {
		t.Fatalf("setup answer: %+v", setup)
	}
	if e.app.twoFAOn() {
		t.Fatal("two-factor must not be on before a code is confirmed")
	}
	if c, _, _ := e.do("POST", "/secret/api/security/2fa/enable", map[string]string{"code": "000000"}); c != 400 {
		t.Errorf("a wrong code must not turn it on: %d", c)
	}
	if e.app.twoFAOn() {
		t.Fatal("a wrong code turned two-factor on")
	}

	// enabling with the right code returns eight recovery codes, once
	c, b, _ = e.do("POST", "/secret/api/security/2fa/enable", map[string]string{"code": e.codeAt(setup.Secret, 0)})
	mustCode(t, 200, c, b)
	var en struct{ Recovery []string }
	_ = json.Unmarshal(b, &en)
	if len(en.Recovery) != 8 || !e.app.twoFAOn() {
		t.Fatalf("enable: %s", b)
	}
	if st := e.st.Setting("totp_recovery"); strings.Contains(st, en.Recovery[0]) || strings.Count(st, ",") != 7 {
		t.Errorf("recovery codes must be stored hashed, not as typed: %q", st)
	}
	if c, _, _ := e.do("POST", "/secret/api/security/2fa/setup", map[string]any{}); c != 409 {
		t.Errorf("setup while on: %d, want 409", c)
	}
	if !e.sessionWorks(e.cl) {
		t.Error("the session that turned it on must keep working")
	}

	// a new login: the password alone is not enough, and says what is missing
	cl := e.freshClient()
	if c, a := e.loginAs(cl, "198.51.100.1", "admin", "correct-horse-1", ""); c != 401 || !a.Need2FA || a.Bad2FA {
		t.Errorf("password only: %d %+v", c, a)
	}
	if e.sessionWorks(cl) {
		t.Fatal("a login without the code gave a session")
	}
	if c, a := e.loginAs(cl, "198.51.100.1", "admin", "wrong-password", e.codeAt(setup.Secret, 1)); c != 401 || a.Need2FA {
		t.Errorf("a wrong password must not even ask for a code: %d %+v", c, a)
	}
	if c, a := e.loginAs(cl, "198.51.100.1", "admin", "correct-horse-1", "123456"); c != 401 || !a.Bad2FA {
		t.Errorf("wrong code: %d %+v", c, a)
	}
	if e.sessionWorks(cl) {
		t.Fatal("a wrong code gave a session")
	}
	// the code used to turn it on is spent; the next one is good
	if c, _ := e.loginAs(cl, "198.51.100.1", "admin", "correct-horse-1", e.codeAt(setup.Secret, 0)); c == 200 {
		t.Error("the code that confirmed the setup was accepted a second time")
	}
	next := e.codeAt(setup.Secret, 1)
	if c, a := e.loginAs(cl, "198.51.100.1", "admin", "correct-horse-1", next); c != 200 {
		t.Fatalf("right code: %d %+v", c, a)
	}
	if !e.sessionWorks(cl) {
		t.Fatal("login with a right code gave no session")
	}
	// the same code again, from another browser: refused
	cl2 := e.freshClient()
	if c, _ := e.loginAs(cl2, "198.51.100.2", "admin", "correct-horse-1", next); c == 200 || e.sessionWorks(cl2) {
		t.Error("a code was accepted twice")
	}

	// a recovery code works once
	rc := en.Recovery[0]
	cl3 := e.freshClient()
	if c, a := e.loginAs(cl3, "198.51.100.3", "admin", "correct-horse-1", strings.ToLower(rc)); c != 200 {
		t.Fatalf("recovery code: %d %+v", c, a)
	}
	if left := e.app.recoveryLeft(); left != 7 {
		t.Errorf("recovery codes left = %d, want 7", left)
	}
	cl4 := e.freshClient()
	if c, _ := e.loginAs(cl4, "198.51.100.4", "admin", "correct-horse-1", rc); c == 200 || e.sessionWorks(cl4) {
		t.Error("a recovery code was accepted twice")
	}
	_, b, _ = e.do("GET", "/secret/api/security", nil)
	if !strings.Contains(string(b), `"recoveryLeft":7`) {
		t.Errorf("the overview must show the codes left: %s", b)
	}

	// staff accounts are not asked for the owner's code
	e.newStaff("vic", []string{"view"}, 0)
	if v := e.asUser("vic", "staff-pass-1"); !e.sessionWorks(v.cl) {
		t.Error("a staff login must not need the owner's second factor")
	}
	if a := e.audit("2fa.fail"); a == 0 {
		t.Error("wrong codes must be written to the audit log")
	}
}

func (e *env) audit(action string) int {
	rows, err := e.st.AuditList(200, "")
	if err != nil {
		e.t.Fatal(err)
	}
	n := 0
	for _, r := range rows {
		if r.Action == action {
			n++
		}
	}
	return n
}

func TestTwoFactorDisableNeedsPasswordAndCode(t *testing.T) {
	e := newEnv(t)
	e.login()
	_, b, _ := e.do("POST", "/secret/api/security/2fa/setup", map[string]any{})
	var setup struct{ Secret string }
	_ = json.Unmarshal(b, &setup)
	if c, b, _ := e.do("POST", "/secret/api/security/2fa/enable", map[string]string{"code": e.codeAt(setup.Secret, 0)}); c != 200 {
		t.Fatal(string(b))
	}
	dis := func(pw, code string) int {
		c, _, _ := e.do("POST", "/secret/api/security/2fa/disable", map[string]string{"password": pw, "code": code})
		return c
	}
	if c := dis("wrong", e.codeAt(setup.Secret, 1)); c != 403 || !e.app.twoFAOn() {
		t.Errorf("wrong password: %d (still on: %v)", c, e.app.twoFAOn())
	}
	if c := dis("correct-horse-1", ""); c != 403 || !e.app.twoFAOn() {
		t.Errorf("no code: %d (a 401 would log the page out; still on: %v)", c, e.app.twoFAOn())
	}
	if c := dis("correct-horse-1", "111111"); c != 403 || !e.app.twoFAOn() {
		t.Errorf("wrong code: %d (still on: %v)", c, e.app.twoFAOn())
	}
	if !e.sessionWorks(e.cl) {
		t.Error("a refused disable must not end the session")
	}
	if c := dis("correct-horse-1", e.codeAt(setup.Secret, 1)); c != 200 || e.app.twoFAOn() {
		t.Fatalf("right password and code: %d (still on: %v)", c, e.app.twoFAOn())
	}
	for _, k := range []string{"totp_secret", "totp_pending", "totp_last", "totp_recovery"} {
		if v := e.st.Setting(k); v != "" {
			t.Errorf("%s still holds %q after turning two-factor off", k, v)
		}
	}
	// back to password only
	cl := e.freshClient()
	if c, _ := e.loginAs(cl, "", "admin", "correct-horse-1", ""); c != 200 {
		t.Errorf("password-only login after turning it off: %d", c)
	}
	if e.audit("2fa.enable") != 1 || e.audit("2fa.disable") != 1 {
		t.Error("turning it on and off must both be in the audit log")
	}
}

// Wrong codes are counted across all addresses: a 6-digit code must not be guessable by spreading tries.
func TestTwoFactorGlobalGuessLimit(t *testing.T) {
	e := newEnv(t)
	_ = e.st.SetSetting("trusted_proxies", "127.0.0.1")
	e.login()
	_, b, _ := e.do("POST", "/secret/api/security/2fa/setup", map[string]any{})
	var setup struct{ Secret string }
	_ = json.Unmarshal(b, &setup)
	e.do("POST", "/secret/api/security/2fa/enable", map[string]string{"code": e.codeAt(setup.Secret, 0)})
	for i := 0; i < twoFAMax; i++ { // each guess from a different address
		cl := e.freshClient()
		ip := "198.51.100." + string(rune('1'+i))
		if c, _ := e.loginAs(cl, ip, "admin", "correct-horse-1", "000001"); c != 401 {
			t.Fatalf("guess %d: %d", i, c)
		}
	}
	cl := e.freshClient()
	if c, _ := e.loginAs(cl, "203.0.113.77", "admin", "correct-horse-1", e.codeAt(setup.Secret, 1)); c != 429 {
		t.Errorf("after %d wrong codes even a right one from a new address must wait: %d", twoFAMax, c)
	}
	if e.sessionWorks(cl) {
		t.Error("a session was given while the two-factor check was locked")
	}
}

// ---------- who may reach the panel ----------

func TestAllowlistGate(t *testing.T) {
	e := newEnv(t)
	_ = e.st.SetSetting("trusted_proxies", "127.0.0.1")
	e.login()
	set := func(from string, allow string, ok int) []byte {
		t.Helper()
		c, b, err := e.try(e.cl, from, "POST", "/secret/api/security/access", map[string]any{"allow": allow})
		if err != nil || c != ok {
			t.Fatalf("set %q from %q: %d %v %s", allow, from, c, err, b)
		}
		return b
	}
	// the list must contain whoever sets it
	if b := set("203.0.113.9", "198.51.100.0/24", 400); !strings.Contains(string(b), "203.0.113.9") || e.st.Setting("panel_allow") != "" {
		t.Errorf("a list without the caller must be refused and say why: %s", b)
	}
	set("", "not-an-ip", 400)
	set("198.51.100.7", "", 200) // empty is always fine
	set("198.51.100.7", "198.51.100.0/24, 192.0.2.5", 200)
	if got := e.st.Setting("panel_allow"); got != "198.51.100.0/24, 192.0.2.5/32" {
		t.Errorf("stored list: %q", got)
	}

	for _, v := range []struct {
		from string
		pass bool
	}{{"198.51.100.200", true}, {"192.0.2.5", true}, {"", true}, {"203.0.113.9", false}, {"192.0.2.6", false}, {"2001:db8::1", false}} {
		c, _, err := e.try(e.freshClient(), v.from, "GET", "/secret/", nil)
		switch {
		case v.pass && (err != nil || c != 200):
			t.Errorf("from %q the login page must open: %d %v", v.from, c, err)
		case !v.pass && err == nil:
			t.Errorf("from %q the request must be dropped with no answer, got %d", v.from, c)
		}
	}
	// the secret path does not matter: a refused address learns nothing, not even a 404
	if _, _, err := e.try(e.freshClient(), "203.0.113.9", "GET", "/nothing-here", nil); err == nil {
		t.Error("a refused address got an answer to a wrong path")
	}
	// someone who locked a node out: nodes are let through by their registered address
	_, b, _ := e.do("POST", "/secret/api/nodes", map[string]any{"name": "Oslo", "country": "NO", "host": "203.0.113.50"})
	var nm nodeMade
	_ = json.Unmarshal(b, &nm)
	e.app.refreshNodeAddrs()
	if c, _, err := e.try(e.freshClient(), "203.0.113.50", "GET", "/secret/node/v1/sync", nil); err != nil || c != 401 {
		t.Errorf("the node's own address must reach the agents' API (got %d %v)", c, err)
	}
	if _, _, err := e.try(e.freshClient(), "203.0.113.50", "GET", "/secret/", nil); err == nil {
		t.Error("a node must not reach the panel itself")
	}
	if _, _, err := e.try(e.freshClient(), "203.0.113.51", "GET", "/secret/", nil); err == nil {
		t.Error("an address next to the node's must not be let through")
	}
	if got := e.app.nodeIPs.list(); len(got) != 1 || got[0] != "203.0.113.50" {
		t.Errorf("node addresses: %v", got)
	}
	// a disabled node is not an exception
	e.do("PUT", "/secret/api/nodes/"+itoa(nm.Node.ID), map[string]any{"name": "Oslo", "country": "NO", "host": "203.0.113.50", "enable": false})
	e.app.refreshNodeAddrs()
	if _, _, err := e.try(e.freshClient(), "203.0.113.50", "GET", "/secret/", nil); err == nil {
		t.Error("a disabled node's address must not be let through")
	}

	// turning it off lets everyone in again
	set("198.51.100.7", "", 200)
	if c, _, err := e.try(e.freshClient(), "203.0.113.9", "GET", "/secret/", nil); err != nil || c != 200 {
		t.Errorf("with the list empty everyone may come in: %d %v", c, err)
	}
}

func TestAllowlistRules(t *testing.T) {
	e := newEnv(t)
	a := e.app
	_ = e.st.SetSetting("panel_allow", "198.51.100.0/24")
	for ip, want := range map[string]bool{"198.51.100.1": true, "198.51.101.1": false, "127.0.0.1": true, "::1": true, "::ffff:198.51.100.9": true, "10.0.0.1": false} {
		if got := a.ipAllowed(netip.MustParseAddr(ip)); got != want {
			t.Errorf("ipAllowed(%s) = %v, want %v", ip, got, want)
		}
	}
	// a trusted proxy may connect even when it is not on the list; the request behind it is checked by address
	_ = e.st.SetSetting("trusted_proxies", "172.71.0.0/16")
	if !a.peerAllowed(netip.MustParseAddr("172.71.4.4")) {
		t.Error("a trusted proxy's connection must be let through to the HTTP check")
	}
	if a.ipAllowed(netip.MustParseAddr("172.71.4.4")) {
		t.Error("but a proxy address is not itself a client allowed to log in")
	}
	if a.peerAllowed(netip.MustParseAddr("203.0.113.1")) {
		t.Error("a stranger's connection must be dropped")
	}
	_ = e.st.SetSetting("panel_allow", "")
	if !a.ipAllowed(netip.MustParseAddr("203.0.113.1")) {
		t.Error("no list means everyone")
	}
}

// The point of the TCP check: a refused peer gets a closed connection and never sees the certificate, which
// would tie the server's address to the panel's domain.
func TestGuardedListenerClosesBeforeTLS(t *testing.T) {
	cert, key := selfSignedFiles(t)
	pair, err := tls.LoadX509KeyPair(cert, key)
	if err != nil {
		t.Fatal(err)
	}
	for _, allowed := range []bool{false, true} {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		var mu sync.Mutex
		var noted []bool
		gl := &guardedListener{Listener: ln, allow: func(netip.Addr) bool { return allowed }, note: func(_ netip.Addr, blocked bool) { mu.Lock(); noted = append(noted, blocked); mu.Unlock() }}
		srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("hi")) })}
		go func() { _ = srv.Serve(tls.NewListener(gl, &tls.Config{Certificates: []tls.Certificate{pair}})) }()
		sawCert := false
		conf := &tls.Config{InsecureSkipVerify: true, VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
			sawCert = len(raw) > 0
			return nil
		}}
		c, err := tls.DialWithDialer(&net.Dialer{Timeout: 3 * time.Second}, "tcp", ln.Addr().String(), conf)
		if allowed {
			if err != nil {
				t.Fatalf("an allowed peer must complete the handshake: %v", err)
			}
			c.Close()
		} else {
			if err == nil {
				c.Close()
				t.Fatal("a refused peer completed a TLS handshake")
			}
			if sawCert {
				t.Fatal("a refused peer was shown the certificate")
			}
		}
		time.Sleep(50 * time.Millisecond)
		mu.Lock()
		if len(noted) == 0 || noted[0] == allowed {
			t.Errorf("allowed=%v but the connection was noted as blocked=%v", allowed, noted)
		}
		mu.Unlock()
		_ = srv.Close()
	}
}

// ---------- bind address ----------

func TestBindAddress(t *testing.T) {
	e := newEnv(t)
	e.login()
	post := func(m map[string]any) (int, []byte) {
		c, b, _ := e.do("POST", "/secret/api/security/access", m)
		return c, b
	}
	if c, _ := post(map[string]any{"bind": "not-an-ip"}); c != 400 {
		t.Errorf("garbage: %d", c)
	}
	if c, b := post(map[string]any{"bind": "203.0.113.77"}); c != 400 || !strings.Contains(string(b), "not an address of this machine") {
		t.Errorf("an address that is not on this machine would stop the panel from starting: %d %s", c, b)
	}
	if c, _ := post(map[string]any{"bind": "127.0.0.1"}); c != 400 || e.st.Setting("panel_bind") != "" {
		t.Errorf("loopback needs a confirmation: %d, stored %q", c, e.st.Setting("panel_bind"))
	}
	c, b := post(map[string]any{"bind": "127.0.0.1", "confirmLoopback": true})
	if c != 200 || e.st.Setting("panel_bind") != "127.0.0.1" || !strings.Contains(string(b), `"restartRequired":true`) {
		t.Errorf("confirmed loopback: %d %s stored %q", c, b, e.st.Setting("panel_bind"))
	}
	if c, b := post(map[string]any{"bind": "0.0.0.0"}); c != 200 || e.st.Setting("panel_bind") != "" {
		t.Errorf("0.0.0.0 means all addresses: %d %s stored %q", c, b, e.st.Setting("panel_bind"))
	}
	// an unchanged bind does not ask for a restart
	if _, b := post(map[string]any{"bind": ""}); strings.Contains(string(b), `"restartRequired":true`) {
		t.Errorf("no change, no restart: %s", b)
	}
}

// ---------- evidence that the port is open ----------

func TestExposureEvidenceAndChecks(t *testing.T) {
	e := newEnv(t)
	a := e.app
	level := func() (string, map[string]secCheck) {
		l, lv := a.securityChecks()
		m := map[string]secCheck{}
		for _, c := range l {
			m[c.ID] = c
		}
		return lv, m
	}
	// nothing seen yet, nothing set: the port is open by configuration (a warning), not proven open
	if lv, m := level(); lv != "warn" || m["panel_open"].Level != "warn" || m["panel_exposed"].ID != "" || m["no_2fa"].ID == "" {
		t.Errorf("fresh panel: %s %+v", lv, m)
	}
	// private and loopback peers are not evidence
	a.exp.hit(netip.MustParseAddr("127.0.0.1"), false)
	a.exp.hit(netip.MustParseAddr("10.1.2.3"), false)
	if s, _ := a.exp.stats(); s != 0 {
		t.Errorf("private addresses counted as strangers: %d", s)
	}
	// two public addresses that were never answered prove the port is open to the Internet
	a.exp.hit(netip.MustParseAddr("203.0.113.1"), false)
	a.exp.hit(netip.MustParseAddr("203.0.113.2"), false)
	if lv, m := level(); lv != "bad" || m["panel_exposed"].N != 2 || m["panel_open"].ID != "" {
		t.Errorf("two strangers: %s %+v", lv, m)
	}
	// an address that got a real answer (the admin, a node) is not a stranger
	a.exp.know(netip.MustParseAddr("203.0.113.1"))
	if _, m := level(); m["panel_exposed"].N != 1 {
		t.Errorf("a known address must not count: %+v", m)
	}
	// with an allowlist the same visitors are "turned away", which is good news
	_ = e.st.SetSetting("panel_allow", "198.51.100.0/24")
	a.exp.hit(netip.MustParseAddr("203.0.113.3"), true)
	if lv, m := level(); m["panel_exposed"].ID != "" || m["panel_open"].ID != "" || m["allow_works"].N != 1 || m["allow_works"].Level != "ok" {
		t.Errorf("with a list: %s %+v", lv, m)
	}
	// bound to this machine only: no exposure check at all
	_ = e.st.SetSetting("panel_allow", "")
	_ = e.st.SetSetting("panel_bind", "127.0.0.1")
	if _, m := level(); m["panel_exposed"].ID != "" || m["panel_open"].ID != "" {
		t.Errorf("loopback bind: %+v", m)
	}
	// two-factor on removes its warning
	_ = e.st.SetSetting("totp_secret", auth.NewTOTPSecret())
	if _, m := level(); m["no_2fa"].ID != "" {
		t.Errorf("two-factor is on: %+v", m)
	}
	// the memory of addresses is bounded
	for i := 0; i < 5000; i++ {
		a.exp.hit(netip.AddrFrom4([4]byte{198, 18, byte(i >> 8), byte(i)}), false) // 198.18/15 is public (benchmarking) space
	}
	a.exp.mu.Lock()
	n := len(a.exp.hits)
	a.exp.mu.Unlock()
	if n > 2100 {
		t.Errorf("the address memory grew to %d", n)
	}
}

func TestSecurityEndpointsAreOwnerOnly(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.newStaff("cal", []string{"view", "clients", "sni"}, 0)
	cal := e.asUser("cal", "staff-pass-1")
	for _, r := range [][2]string{{"GET", "security"}, {"POST", "security/access"}, {"POST", "security/2fa/setup"}, {"POST", "security/2fa/enable"}, {"POST", "security/2fa/disable"}} {
		if c := code(cal, r[0], r[1], map[string]any{}); c != 403 {
			t.Errorf("staff %s %s = %d, want 403", r[0], r[1], c)
		}
	}
	if c := code(e, "GET", "security", nil); c != 200 {
		t.Errorf("owner: %d", c)
	}
}

// ---------- separate domain for subscriptions ----------

func TestSubscriptionDomainAndCertificate(t *testing.T) {
	e := newEnv(t)
	e.login()
	postS := func(m map[string]string) (int, []byte) {
		c, b, _ := e.do("POST", "/secret/api/settings", m)
		return c, b
	}
	for _, bad := range []string{"https://sub.example.org", "sub.example.org:2083", "sub.example.org/x", "nodots", "-a.example.org", "a b.example.org", "ünï.example.org"} {
		if c, _ := postS(map[string]string{"sub_domain": bad}); c != 400 {
			t.Errorf("%q must be refused, got %d", bad, c)
		}
	}
	if c, b := postS(map[string]string{"sub_domain": " Sub.Example.ORG "}); c != 200 || e.st.Setting("sub_domain") != "sub.example.org" {
		t.Fatalf("sub_domain: %d %s stored %q", c, b, e.st.Setting("sub_domain"))
	}
	if c, _ := postS(map[string]string{"sub_cert_file": filepath.Join(t.TempDir(), "nope.pem")}); c != 400 {
		t.Errorf("a missing certificate file must be refused: %d", c)
	}

	// links and the subscription address use the new domain, the panel keeps its own
	_, inb := e.makeInbound(map[string]any{"remark": "A", "protocol": "vless", "network": "tcp", "security": "reality", "port": 20443, "enable": true, "realityDest": "www.microsoft.com:443", "realitySni": "www.microsoft.com"})
	if inb.ID == 0 {
		t.Fatal("no inbound")
	}
	cl := e.makeClient(inb.ID, "u1")
	if got := e.app.Svc.SubURL(cl.SubID); !strings.HasPrefix(got, "http://sub.example.org:") {
		t.Errorf("subscription address: %s", got)
	}
	c, b, _ := e.do("GET", "/secret/api/clients/"+itoa(cl.ID)+"/links", nil)
	mustCode(t, 200, c, b)
	if !strings.Contains(string(b), "@sub.example.org:20443") || strings.Contains(string(b), "panel.test") {
		t.Errorf("a customer's link must carry the subscription domain and never the panel's: %s", b)
	}
	c, b, _ = e.do("GET", "/secret/api/nodes", nil)
	if !strings.Contains(string(b), "panel.test") || strings.Contains(string(b), "sub.example.org") {
		t.Errorf("a node reaches the panel at the panel's domain: %s", b)
	}
	if h := e.app.Svc.SubHost(); h != "sub.example.org" {
		t.Errorf("SubHost = %q", h)
	}
	// clearing it goes back to one domain for everything
	postS(map[string]string{"sub_domain": ""})
	if got := e.app.Svc.SubURL(cl.SubID); !strings.HasPrefix(got, "http://panel.test:") {
		t.Errorf("without a sub domain: %s", got)
	}

	// certificates: the subscription listener and TLS inbounds use the subscription pair when it exists
	dir := t.TempDir()
	pc, pk := filepath.Join(dir, "panel.pem"), filepath.Join(dir, "panel.key")
	sc, sk := filepath.Join(dir, "sub.pem"), filepath.Join(dir, "sub.key")
	for _, f := range []string{pc, pk, sc, sk} {
		_ = os.WriteFile(f, []byte("x"), 0o600)
	}
	if c, _ := postS(map[string]string{"cert_file": pc, "key_file": pk}); c != 200 {
		t.Fatal("cert settings")
	}
	if cert, key := e.st.PublicCert(); cert != pc || key != pk {
		t.Errorf("with only a panel certificate the public one is the same: %s %s", cert, key)
	}
	if !e.app.Svc.SubTLSEnabled() || e.app.Svc.SubCertSeparate() {
		t.Error("sub TLS must follow the panel's certificate until a separate one is set")
	}
	postS(map[string]string{"sub_domain": "sub.example.org", "sub_cert_file": sc, "sub_key_file": sk})
	if cert, key := e.st.PublicCert(); cert != sc || key != sk {
		t.Errorf("public certificate after setting the pair: %s %s", cert, key)
	}
	if cert, _ := e.app.Svc.SubCerts(); cert != sc || !e.app.Svc.SubCertSeparate() {
		t.Error("the subscription listener must serve its own certificate")
	}
	if got := e.app.Svc.SubURL(cl.SubID); !strings.HasPrefix(got, "https://sub.example.org:") {
		t.Errorf("subscription address with TLS: %s", got)
	}
	if e.st.Setting("cert_file") != pc {
		t.Error("the panel keeps its own certificate")
	}
	// only one of the two files: not a pair, so the panel's is used
	_ = os.Remove(sk)
	if cert, _ := e.st.PublicCert(); cert != pc {
		t.Errorf("half a pair must not be used: %s", cert)
	}
	_ = os.WriteFile(sk, []byte("x"), 0o600)
	// a subscription pair left behind after the subscription domain is removed must not be served on the public listener
	_ = e.st.SetSetting("sub_domain", "")
	if cert, _ := e.st.PublicCert(); cert != pc {
		t.Errorf("without a subscription domain the leftover pair must not be used: %s", cert)
	}
	_ = e.st.SetSetting("sub_domain", "sub.example.org")

	// the inbound builder reads the same pair
	_ = e.st.SetSetting("sub_domain", "sub.example.org")
	_, ws := e.makeInbound(map[string]any{"remark": "W", "protocol": "vless", "network": "ws", "security": "tls", "port": 20444, "enable": true, "host": "sub.example.org", "path": "/ws"})
	if ws.ID == 0 {
		t.Fatal("a TLS inbound must be allowed once a certificate exists")
	}
	cfg, err := e.app.X.BuildConfig()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cfg), sc) || strings.Contains(string(cfg), pc) {
		t.Errorf("a TLS inbound must use the subscription certificate:\n%s", cfg)
	}

	// the overview tells the owner what is separate
	c, b, _ = e.do("GET", "/secret/api/security", nil)
	var ov struct {
		Domains struct {
			Panel, Sub, SubHost string
			SubCertSeparate     bool
		}
		Checks []secCheck
	}
	_ = json.Unmarshal(b, &ov)
	if ov.Domains.Panel != "panel.test" || ov.Domains.Sub != "sub.example.org" || !ov.Domains.SubCertSeparate {
		t.Errorf("overview domains: %s", b)
	}
	for _, c := range ov.Checks {
		if c.ID == "shared_domain" || c.ID == "sub_cert" {
			t.Errorf("a separated setup must not be warned about: %+v", c)
		}
	}
}

func TestSharedDomainAndMissingSubCertWarnings(t *testing.T) {
	e := newEnv(t)
	ids := func() map[string]bool {
		l, _ := e.app.securityChecks()
		m := map[string]bool{}
		for _, c := range l {
			m[c.ID] = true
		}
		return m
	}
	if m := ids(); !m["shared_domain"] || m["sub_cert"] {
		t.Errorf("one domain for both: %+v", m)
	}
	_ = e.st.SetSetting("sub_domain", "sub.example.org")
	if m := ids(); m["shared_domain"] || !m["sub_cert"] {
		t.Errorf("a separate domain without its own certificate: %+v", m)
	}
	_ = e.st.SetSetting("sub_domain", "PANEL.test")
	if m := ids(); !m["shared_domain"] {
		t.Errorf("the same domain in another case is still shared: %+v", m)
	}
}

// ---------- refuse Iran ----------

func TestBlockIRSettingReachesCoreAndNodes(t *testing.T) {
	e := newEnv(t)
	e.login()
	nm := e.makeNode("Oslo", "NO", "203.0.113.50")
	nodeState := func() node.State {
		st, err := node.Build(e.st, nm.Node, time.Now().Unix())
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	h0 := nodeState().Hash()
	if nodeState().BlockIR {
		t.Fatal("off by default")
	}
	if b, _ := json.Marshal(nodeState()); strings.Contains(string(b), "blockIr") {
		t.Errorf("when off, the state must be exactly what it was before this setting existed: %s", b)
	}
	cfg, _ := e.app.X.BuildConfig()
	if strings.Contains(string(cfg), "geoip:ir") {
		t.Error("off: the core's config must not mention Iran")
	}
	c, b, _ := e.do("POST", "/secret/api/settings", map[string]string{"block_ir": "1"})
	mustCode(t, 200, c, b)
	if e.st.Setting("block_ir") != "1" {
		t.Fatal("not stored")
	}
	cfg, err := e.app.X.BuildConfig()
	if err != nil || !strings.Contains(string(cfg), "geoip:ir") || !strings.Contains(string(cfg), "domain:ir") {
		t.Errorf("on: the core's config lacks the rules (%v)", err)
	}
	if st := nodeState(); !st.BlockIR || st.Hash() == h0 {
		t.Errorf("on: the node's state must carry it and change its hash: %+v", st.BlockIR)
	}
	e.do("POST", "/secret/api/settings", map[string]string{"block_ir": "0"})
	if nodeState().Hash() != h0 {
		t.Error("turning it off again must give back the original state")
	}
	// an odd value is read as off, never as something else
	e.do("POST", "/secret/api/settings", map[string]string{"block_ir": "yes please"})
	if e.st.Setting("block_ir") != "0" {
		t.Errorf("block_ir = %q, want 0", e.st.Setting("block_ir"))
	}
}

func selfSignedFiles(t *testing.T) (cert, key string) {
	t.Helper()
	dir := t.TempDir()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "panel.test"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		DNSNames: []string{"panel.test"}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	kb, _ := x509.MarshalECPrivateKey(k)
	cert, key = filepath.Join(dir, "c.pem"), filepath.Join(dir, "k.pem")
	_ = os.WriteFile(cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600)
	_ = os.WriteFile(key, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}), 0o600)
	return cert, key
}
