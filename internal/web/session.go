package web

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"time"

	"azad/internal/auth"
	"azad/internal/node"
)

// ---------- rate limiting ----------

// limiter allows max events per key inside a window. An attempt is counted when it starts (take) and handed back
// when it turns out to be a good one (forgive). Counting only after the password was checked would let any number of
// parallel guesses through before the first one is recorded.
type limiter struct {
	mu   sync.Mutex
	fail map[string][]time.Time
}

const (
	loginWindow = 5 * time.Minute
	loginMax    = 5
)

// keep returns the events of key that are still inside the window. The caller holds l.mu.
func (l *limiter) keep(key string, win time.Duration) []time.Time {
	if l.fail == nil || len(l.fail) > 50000 { // an attacker with many addresses must not grow this without bound
		l.fail = map[string][]time.Time{}
	}
	cut := time.Now().Add(-win)
	var out []time.Time
	for _, t := range l.fail[key] {
		if t.After(cut) {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		delete(l.fail, key)
	} else {
		l.fail[key] = out
	}
	return out
}

// take counts one attempt and reports false, counting nothing, when the key is already at its limit.
func (l *limiter) take(key string, win time.Duration, max int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	k := l.keep(key, win)
	if len(k) >= max {
		return false
	}
	l.fail[key] = append(k, time.Now())
	return true
}

// forgive hands back the latest attempt.
func (l *limiter) forgive(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if n := len(l.fail[key]); n > 1 {
		l.fail[key] = l.fail[key][:n-1]
	} else {
		delete(l.fail, key)
	}
}

// ipKey folds an IPv6 address to its /64: one line has 2^64 of them.
func ipKey(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	if a = a.Unmap(); a.Is4() {
		return a.String()
	}
	p, _ := a.WithZone("").Prefix(64)
	return p.String()
}

// pwSlots bounds how many password checks run at once. Each costs a good part of a second of CPU by design, so
// without a bound a flood of logins from many addresses would starve the proxy itself.
var pwSlots = make(chan struct{}, 2)

func checkPassword(ctx context.Context, pw string, hashes ...string) []bool {
	out := make([]bool, len(hashes))
	select {
	case pwSlots <- struct{}{}:
		defer func() { <-pwSlots }()
	case <-ctx.Done():
		return out
	}
	for i, h := range hashes {
		out[i] = auth.CheckPassword(pw, h)
	}
	return out
}

// ---------- sessions ----------

const (
	sessionTTL = 24 * time.Hour
	sudoTTL    = 10 * time.Minute
)

func (s *Server) setSession(w http.ResponseWriter, r *http.Request, who string) error {
	tok, err := s.St.NewSession(who, s.clientIP(r), time.Now(), sessionTTL, sudoTTL)
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: tok, Path: "/", HttpOnly: true, Secure: s.Svc.TLSEnabled(),
		SameSite: http.SameSiteStrictMode, MaxAge: int(sessionTTL / time.Second)})
	return nil
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if p, ok := principalOf(r); ok {
		s.St.EndSession(p.Session.ID)
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// endOtherSessions signs the owner out everywhere but here.
func (s *Server) endOtherSessions(w http.ResponseWriter, r *http.Request) {
	p, _ := principalOf(r)
	n, err := s.St.EndOwnerSessions(p.Session.ID)
	if err != nil {
		fail(w, 500, err)
		return
	}
	s.Svc.Record(actorOf(r), "sessions.end-others", "")
	writeJSON(w, 200, map[string]any{"ok": true, "ended": n})
}

// ---------- confirming it is really the owner ----------
//
// A session cookie alone must not be enough to take the panel over for good. Changes that would (the login, the
// Telegram admins, a backup, team accounts, node tokens) need the password, and the two-factor code when it is on,
// typed within the last ten minutes. Signing in counts. The page asks when the answer says needSudo.

func (s *Server) hasSudo(r *http.Request) bool {
	p, ok := principalOf(r)
	return ok && p.Owner && p.Session.SudoUntil > time.Now().Unix()
}

func (s *Server) askSudo(w http.ResponseWriter) {
	writeJSON(w, 403, map[string]any{"error": "confirm your password to do this", "needSudo": true, "need2fa": s.twoFAOn()})
}

// sudo wraps an owner route that needs a fresh confirmation.
func (s *Server) sudo(h http.HandlerFunc) http.HandlerFunc {
	return s.guard(func(w http.ResponseWriter, r *http.Request) {
		if !s.hasSudo(r) {
			s.askSudo(w)
			return
		}
		h(w, r)
	})
}

// POST /api/sudo {password, code}
func (s *Server) postSudo(w http.ResponseWriter, r *http.Request) {
	var in struct{ Password, Code string }
	if !readJSON(w, r, &in) {
		return
	}
	ip := s.clientIP(r)
	if !s.lim.take(ipKey(ip), loginWindow, loginMax) {
		fail(w, 429, errors.New("too many failed attempts, try again in a few minutes"))
		return
	}
	if !checkPassword(r.Context(), in.Password, s.St.Setting("password_hash"))[0] {
		time.Sleep(500 * time.Millisecond)
		fail(w, 403, errors.New("wrong password"))
		return
	}
	s.lim.forgive(ipKey(ip))
	if s.twoFAOn() && !s.twoFAGate(w, in.Code, ip, false) {
		return
	}
	p, _ := principalOf(r)
	if err := s.St.SetSudo(p.Session.ID, time.Now().Add(sudoTTL)); err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------- addresses the panel and the public pages are served under ----------

var urlPath = regexp.MustCompile(`^(/[A-Za-z0-9_-]+)+$`)

// reservedPaths are first segments the public listener uses itself.
var reservedPaths = map[string]bool{"t": true, "ta": true}

func firstSegment(p string) string {
	seg, _, _ := strings.Cut(strings.Trim(p, "/"), "/")
	return seg
}

// CheckBasePath cleans the panel's base path: letters, digits, dash and underscore between slashes, or empty.
func CheckBasePath(v string) (string, error) {
	v = normBase(v)
	if v != "" && (len(v) > 100 || !urlPath.MatchString(v)) {
		return "", errors.New("invalid panel path; use letters, numbers, slash, dash or underscore")
	}
	return v, nil
}

// CheckSubPath cleans the public subscription path. appPath is the mini app's path on the same listener.
func CheckSubPath(v, appPath string) (string, error) {
	v = "/" + strings.Trim(strings.TrimSpace(v), "/")
	if len(v) > 100 || !urlPath.MatchString(v) {
		return "", errors.New("invalid subscription path; use letters, numbers, slash, dash or underscore")
	}
	if seg := firstSegment(v); reservedPaths[seg] || (appPath != "" && seg == firstSegment(appPath)) {
		return "", errors.New("this subscription path is used by another page; choose a different one")
	}
	return v, nil
}

// panelBase and subPath are what the listeners really use. A stored value that would crash the router (saved by an
// older version or by hand) is replaced by a safe one, so a typing mistake cannot keep the panel from starting.
func (s *Server) panelBase() string {
	b, err := CheckBasePath(s.St.Setting("web_base"))
	if err != nil {
		return "/panel"
	}
	return b
}

func (s *Server) subPath() string {
	p, err := CheckSubPath(s.St.Setting("sub_path"), s.St.Setting("tg_app_path"))
	if err != nil {
		return "/sub"
	}
	return p
}

// onNodePath reports whether a request is for the agents' own API.
func (s *Server) onNodePath(r *http.Request) bool {
	return strings.HasPrefix(r.URL.Path, s.panelBase()+node.APIPrefix+"/")
}

// ---------- the public listener's answer to anything it does not know ----------

// quiet404 makes every unknown address on the public port look the same: a bare 404. Without it a wrong method (405),
// a page for a made-up link or a header only the panel sends would tell someone scanning the Internet for this
// software what runs here.
func quiet404(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pattern := mux.Handler(r); pattern == "" {
			http.NotFound(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// gone answers like an address that never existed: the headers set so far are taken back.
func gone(w http.ResponseWriter, r *http.Request) {
	for _, k := range []string{"X-Content-Type-Options", "X-Frame-Options", "Referrer-Policy", "Cache-Control", "Content-Security-Policy", "X-Robots-Tag"} {
		w.Header().Del(k)
	}
	http.NotFound(w, r)
}
