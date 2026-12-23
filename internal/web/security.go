package web

import (
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"

	"net/http"

	"azad/internal/auth"
	"azad/internal/qr"
)

// ---------- two-factor login (owner) ----------

const (
	twoFAWindow = 30 * time.Minute
	twoFAMax    = 8 // wrong codes from anyone inside the window before every two-factor check waits
)

func (s *Server) twoFAOn() bool { return s.St.Setting("totp_secret") != "" }

func splitCSV(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// secondFactor checks the six-digit code of the app, or one of the recovery codes. An app code is good once
// (a step at or below the last accepted one is refused); a recovery code is removed when used.
func (s *Server) secondFactor(code, ip string) bool {
	s.totpMu.Lock()
	defer s.totpMu.Unlock()
	secret := s.St.Setting("totp_secret")
	if secret == "" {
		return false
	}
	last, _ := strconv.ParseInt(s.St.Setting("totp_last"), 10, 64)
	if step, ok := auth.CheckTOTP(secret, code, time.Now(), last); ok {
		if err := s.St.SetSetting("totp_last", strconv.FormatInt(step, 10)); err != nil {
			return false // cannot remember the code was used: do not accept it
		}
		return true
	}
	if n := auth.NormRecovery(code); n != "" {
		h := auth.HashRecovery(n)
		list := splitCSV(s.St.Setting("totp_recovery"))
		for i, x := range list {
			if subtle.ConstantTimeCompare([]byte(x), []byte(h)) == 1 {
				rest := append(append([]string{}, list[:i]...), list[i+1:]...)
				if err := s.St.SetSetting("totp_recovery", strings.Join(rest, ",")); err != nil {
					return false
				}
				s.St.Audit("owner", "2fa.recovery-used", fmt.Sprintf("%s, %d left", ip, len(rest)))
				return true
			}
		}
	}
	return false
}

// twoFAGate runs the second step of an owner login (or of a sensitive change). It answers the request itself
// and returns false when the code is missing or wrong.
func (s *Server) twoFAGate(w http.ResponseWriter, code, ip string, login bool) bool {
	// Outside the login a 401 would make the page think the session ended, so those answer 403.
	status := 403
	if login {
		status = 401
	}
	if !s.lim2fa.take("*", twoFAWindow, twoFAMax) { // counted before the check, so parallel guesses gain nothing
		fail(w, 429, errors.New("too many failed attempts, try again in a few minutes"))
		return false
	}
	if strings.TrimSpace(code) == "" {
		s.lim2fa.forgive("*")
		writeJSON(w, status, map[string]any{"error": "two-factor code required", "need2fa": true})
		return false
	}
	if !s.lim.take(ipKey(ip), loginWindow, loginMax) {
		s.lim2fa.forgive("*")
		fail(w, 429, errors.New("too many failed attempts, try again in a few minutes"))
		return false
	}
	if !s.secondFactor(code, ip) {
		s.St.Audit("owner", "2fa.fail", ip)
		time.Sleep(500 * time.Millisecond)
		writeJSON(w, status, map[string]any{"error": "wrong two-factor code", "need2fa": true, "bad2fa": true})
		return false
	}
	s.lim.forgive(ipKey(ip))
	s.lim2fa.forgive("*")
	return true
}

func (s *Server) recoveryLeft() int { return len(splitCSV(s.St.Setting("totp_recovery"))) }

func (s *Server) twoFASetup(w http.ResponseWriter, r *http.Request) {
	if s.twoFAOn() {
		fail(w, 409, errors.New("two-factor login is already on; turn it off first to set it up again"))
		return
	}
	secret := auth.NewTOTPSecret()
	if err := s.St.SetSetting("totp_pending", secret); err != nil {
		fail(w, 500, err)
		return
	}
	account := strings.TrimSpace(s.St.Setting("username"))
	if h := s.panelHostFor(r); h != "" {
		account += "@" + h
	}
	uri := auth.TOTPURI("Azad", account, secret)
	png, err := qr.PNG(uri, 256)
	if err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"secret": secret, "uri": uri, "qr": "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)})
}

func (s *Server) twoFAEnable(w http.ResponseWriter, r *http.Request) {
	var in struct{ Code string }
	if !readJSON(w, r, &in) {
		return
	}
	ip := s.clientIP(r)
	if !s.lim.take(ipKey(ip), loginWindow, loginMax) {
		fail(w, 429, errors.New("too many failed attempts, try again in a few minutes"))
		return
	}
	s.totpMu.Lock()
	defer s.totpMu.Unlock()
	if s.twoFAOn() {
		fail(w, 409, errors.New("two-factor login is already on"))
		return
	}
	pending := s.St.Setting("totp_pending")
	if pending == "" {
		fail(w, 400, errors.New("start the setup first"))
		return
	}
	step, ok := auth.CheckTOTP(pending, in.Code, time.Now(), 0)
	if !ok {
		fail(w, 400, errors.New("wrong code; check the clock of your phone and try the next code"))
		return
	}
	s.lim.forgive(ipKey(ip))
	codes := auth.NewRecoveryCodes(8)
	hashes := make([]string, len(codes))
	for i, c := range codes {
		hashes[i] = auth.HashRecovery(c)
	}
	for k, v := range map[string]string{"totp_secret": pending, "totp_pending": "", "totp_last": strconv.FormatInt(step, 10), "totp_recovery": strings.Join(hashes, ",")} {
		if err := s.St.SetSetting(k, v); err != nil {
			fail(w, 500, err)
			return
		}
	}
	// A session opened with the password alone, by whoever, ends here.
	if p, ok := principalOf(r); ok {
		if _, err := s.St.EndOwnerSessions(p.Session.ID); err != nil {
			fail(w, 500, err)
			return
		}
	}
	s.Svc.Record(actorOf(r), "2fa.enable", ip)
	writeJSON(w, 200, map[string]any{"ok": true, "recovery": codes})
}

func (s *Server) twoFADisable(w http.ResponseWriter, r *http.Request) {
	var in struct{ Password, Code string }
	if !readJSON(w, r, &in) {
		return
	}
	ip := s.clientIP(r)
	if !s.twoFAOn() {
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	if !s.lim.take(ipKey(ip), loginWindow, loginMax) {
		fail(w, 429, errors.New("too many failed attempts, try again in a few minutes"))
		return
	}
	// A stolen session alone must not be enough to turn the second factor off: it takes the password and a code.
	if !checkPassword(r.Context(), in.Password, s.St.Setting("password_hash"))[0] {
		time.Sleep(500 * time.Millisecond)
		fail(w, 403, errors.New("wrong password"))
		return
	}
	s.lim.forgive(ipKey(ip))
	if !s.twoFAGate(w, in.Code, ip, false) {
		return
	}
	for _, k := range []string{"totp_secret", "totp_pending", "totp_last", "totp_recovery"} {
		if err := s.St.SetSetting(k, ""); err != nil {
			fail(w, 500, err)
			return
		}
	}
	s.Svc.Record(actorOf(r), "2fa.disable", ip)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------- who may reach the panel ----------

func validBind(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", nil
	}
	a, err := netip.ParseAddr(v)
	if err != nil {
		return "", errors.New("the bind address must be an IP address such as 127.0.0.1, or empty for all")
	}
	a = a.Unmap()
	if a.IsUnspecified() {
		return "", nil
	}
	if !localAddr(a) {
		return "", fmt.Errorf("%s is not an address of this machine", a)
	}
	return a.String(), nil
}

func (s *Server) securityAccess(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Allow           *string
		Bind            *string
		ConfirmLoopback bool
	}
	if !readJSON(w, r, &in) {
		return
	}
	me, merr := netip.ParseAddr(s.clientIP(r))
	restart := false
	allow := s.St.Setting("panel_allow")
	if in.Allow != nil {
		clean, err := CheckTrustedSetting(*in.Allow)
		if err != nil {
			fail(w, 400, err)
			return
		}
		if clean != "" {
			ps, _ := ParseTrusted(clean)
			// The request that sets the list must come from inside it, or the owner locks themselves out at once.
			if merr != nil || !(me.Unmap().IsLoopback() || inPrefixes(me.Unmap(), ps)) {
				fail(w, 400, fmt.Errorf("your own address (%s) is not in the list; add it first or you would lock yourself out", s.clientIP(r)))
				return
			}
		}
		allow = clean
	}
	bind := s.St.Setting("panel_bind")
	if in.Bind != nil {
		b, err := validBind(*in.Bind)
		if err != nil {
			fail(w, 400, err)
			return
		}
		if b != "" {
			if a, _ := netip.ParseAddr(b); a.IsLoopback() && !in.ConfirmLoopback {
				fail(w, 400, errors.New("binding to 127.0.0.1 makes the panel reachable only from this machine (SSH tunnel or a local reverse proxy); confirm to continue"))
				return
			}
		}
		bind = b
	}
	if allow != s.St.Setting("panel_allow") {
		if err := s.St.SetSetting("panel_allow", allow); err != nil {
			fail(w, 500, err)
			return
		}
		s.Svc.Record(actorOf(r), "security.allowlist", fmt.Sprintf("%d rules", len(splitCSV(allow))))
	}
	if bind != s.St.Setting("panel_bind") {
		if err := s.St.SetSetting("panel_bind", bind); err != nil {
			fail(w, 500, err)
			return
		}
		s.Svc.Record(actorOf(r), "security.bind", map[bool]string{true: bind, false: "all addresses"}[bind != ""])
		restart = true // the listener is opened once, at start
	}
	s.refreshNodeAddrs()
	writeJSON(w, 200, map[string]any{"ok": true, "restartRequired": restart})
}

// ---------- the security overview ----------

type secCheck struct {
	ID    string `json:"id"`
	Level string `json:"level"` // ok, warn, bad
	N     int    `json:"n,omitempty"`
}

func (s *Server) securityChecks() (list []secCheck, level string) {
	strangers, blocked := s.exp.stats()
	bind := strings.TrimSpace(s.St.Setting("panel_bind"))
	loop := false
	if a, err := netip.ParseAddr(bind); err == nil && a.IsLoopback() {
		loop = true
	}
	switch {
	case s.allowOn():
		if blocked > 0 {
			list = append(list, secCheck{"allow_works", "ok", blocked})
		}
	case loop:
		// only this machine can connect
	case strangers > 0:
		list = append(list, secCheck{"panel_exposed", "bad", strangers})
	default:
		list = append(list, secCheck{"panel_open", "warn", 0})
	}
	if !s.twoFAOn() {
		list = append(list, secCheck{"no_2fa", "warn", 0})
	}
	if s.St.Setting("backup_to_bot") == "1" && s.St.Setting("backup_pass") == "" {
		list = append(list, secCheck{"backup_pass", "warn", 0})
	}
	if !s.Svc.TLSEnabled() {
		list = append(list, secCheck{"panel_http", "warn", 0})
	}
	panel, sub := strings.TrimSpace(s.St.Setting("server_domain")), strings.TrimSpace(s.St.Setting("sub_domain"))
	if panel != "" && (sub == "" || strings.EqualFold(sub, panel)) {
		list = append(list, secCheck{"shared_domain", "warn", 0})
	}
	if sub != "" && !strings.EqualFold(sub, panel) && !s.Svc.SubCertSeparate() {
		list = append(list, secCheck{"sub_cert", "warn", 0})
	}
	level = "ok"
	for _, c := range list {
		if c.Level == "bad" {
			level = "bad"
		} else if c.Level == "warn" && level == "ok" {
			level = "warn"
		}
	}
	return list, level
}

func (s *Server) securityState(w http.ResponseWriter, r *http.Request) {
	checks, level := s.securityChecks()
	strangers, blocked := s.exp.stats()
	allow := s.St.Setting("panel_allow")
	me := s.clientIP(r)
	myOK := true
	if a, err := netip.ParseAddr(me); err == nil && s.allowOn() {
		myOK = s.ipAllowed(a)
	}
	panel, sub := strings.TrimSpace(s.St.Setting("server_domain")), strings.TrimSpace(s.St.Setting("sub_domain"))
	writeJSON(w, 200, map[string]any{
		"level": level, "checks": checks,
		"twoFA":    map[string]any{"on": s.twoFAOn(), "recoveryLeft": s.recoveryLeft()},
		"sessions": s.St.OwnerSessions(time.Now()),
		"access":   map[string]any{"allow": allow, "bind": s.St.Setting("panel_bind"), "myIP": me, "myAllowed": myOK, "nodeIPs": s.nodeIPs.list()},
		"domains":  map[string]any{"panel": panel, "sub": sub, "subHost": s.Svc.SubHost(), "subCertSeparate": s.Svc.SubCertSeparate(), "panelTLS": s.Svc.TLSEnabled(), "subTLS": s.Svc.SubTLSEnabled(), "subExample": s.Svc.SubURL("example")},
		"blockIr":  s.St.Setting("block_ir") == "1",
		"exposure": map[string]any{"strangers": strangers, "blocked": blocked, "hours": int(exposureWindow.Hours())},
	})
}

var domainRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)

// CheckHostname cleans a domain typed into a setting and refuses what is not one (a scheme, a port, a path).
func CheckHostname(v string) (string, error) {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" {
		return "", nil
	}
	if len(v) > 253 || !domainRe.MatchString(v) {
		return "", errors.New("not a domain name: use only the name, like sub.example.com (no http://, no port, no path)")
	}
	return v, nil
}
