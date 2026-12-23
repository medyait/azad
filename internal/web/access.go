package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"azad/internal/auth"
	"azad/internal/service"
	"azad/internal/store"
)

// Who is asking. The owner is the account in the settings and may do everything. A staff member is an
// account in the staff table with a list of rights; each route says which right it needs, and a route
// without a right is for the owner only. Rights are read from the database on every request, so removing
// one (or disabling the account) takes effect at once.

type principal struct {
	Owner   bool
	Staff   store.Staff
	Session store.Session
}

type pKey struct{}

func (p principal) Name() string {
	if p.Owner {
		return "owner"
	}
	return p.Staff.Username
}

// Actor is the label written to the audit log.
func (p principal) Actor() string {
	if p.Owner {
		return "owner"
	}
	return "staff:" + p.Staff.Username
}

func (p principal) Can(perm string) bool {
	return p.Owner || service.StaffCan(p.Staff, perm)
}

// principalOf returns the logged-in principal of a panel request. Requests that did not come through a
// panel guard (the Telegram mini app, which only lets owners in) have none.
func principalOf(r *http.Request) (principal, bool) {
	p, ok := r.Context().Value(pKey{}).(principal)
	return p, ok
}

// actorOf names whoever is acting, for the audit log: the panel principal, or the Telegram owner.
func actorOf(r *http.Request) string {
	if p, ok := principalOf(r); ok {
		return p.Actor()
	}
	if u := tgUserOf(r); u.ID != 0 {
		return fmt.Sprintf("owner:tg%d", u.ID)
	}
	return "owner"
}

func contextWith(r *http.Request, p principal) context.Context {
	return context.WithValue(r.Context(), pKey{}, p)
}

func ownerToken(user string) string { return "o:" + user }

func staffToken(st store.Staff) string { return fmt.Sprintf("s:%d:%d", st.ID, st.TokenVer) }

// whoIs checks the session cookie.
func (s *Server) whoIs(r *http.Request) (principal, bool) {
	ck, err := r.Cookie(cookieName)
	if err != nil {
		return principal{}, false
	}
	sess, ok := s.St.SessionByToken(ck.Value, time.Now())
	if !ok {
		return principal{}, false
	}
	user := sess.Who
	switch {
	case strings.HasPrefix(user, "o:"):
		if user == ownerToken(s.St.Setting("username")) {
			return principal{Owner: true, Session: sess}, true
		}
	case strings.HasPrefix(user, "s:"):
		parts := strings.Split(user, ":")
		if len(parts) != 3 {
			return principal{}, false
		}
		id, e1 := strconv.ParseInt(parts[1], 10, 64)
		ver, e2 := strconv.ParseInt(parts[2], 10, 64)
		if e1 != nil || e2 != nil {
			return principal{}, false
		}
		if st, err := s.St.StaffByID(id); err == nil && st.Enable && st.TokenVer == ver {
			return principal{Staff: st, Session: sess}, true
		}
	}
	return principal{}, false
}

func (s *Server) authed(r *http.Request) bool {
	_, ok := s.whoIs(r)
	return ok
}

type statusRec struct {
	http.ResponseWriter
	code int
}

func (w *statusRec) WriteHeader(c int) { w.code = c; w.ResponseWriter.WriteHeader(c) }

// Unwrap lets http.ResponseController reach the real writer (flushing, deadlines).
func (w *statusRec) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// guardFor wraps a handler: CSRF header, a valid session, and the check (nil = any logged-in account).
// Changes made by staff are written to the audit log; handlers that log more precisely themselves are
// listed in selfAudited.
func (s *Server) guardFor(check func(principal) bool, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !csrfOK(r) {
			fail(w, 403, errors.New("missing X-Requested-With header"))
			return
		}
		p, ok := s.whoIs(r)
		if !ok {
			fail(w, 401, errors.New("unauthorized"))
			return
		}
		if check != nil && !check(p) {
			fail(w, 403, errors.New("you do not have access to this"))
			return
		}
		r = r.WithContext(contextWith(r, p))
		if p.Owner || r.Method == http.MethodGet {
			h(w, r)
			return
		}
		rec := &statusRec{ResponseWriter: w, code: 200}
		h(rec, r)
		if rec.code < 300 && !strings.Contains(r.URL.Path, "/sni/") {
			s.St.Audit(p.Actor(), r.Method+" "+r.URL.Path, "")
		}
	}
}

// ---------- API: who am I, staff accounts, audit log ----------

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	p, _ := principalOf(r)
	perms := service.AllPerms
	name := s.St.Setting("username")
	if !p.Owner {
		perms, name = []string{}, p.Staff.Username
		for _, x := range service.AllPerms {
			if service.StaffCan(p.Staff, x) {
				perms = append(perms, x)
			}
		}
	}
	writeJSON(w, 200, map[string]any{"name": name, "owner": p.Owner, "perms": perms})
}

var staffName = regexp.MustCompile(`^[A-Za-z0-9_.-]{3,32}$`)

func (s *Server) checkStaffName(name string, self int64) error {
	if !staffName.MatchString(name) {
		return errors.New("username: 3 to 32 letters, digits, dot, dash or underscore")
	}
	if strings.EqualFold(name, s.St.Setting("username")) {
		return errors.New("this username belongs to the owner")
	}
	if other, err := s.St.StaffByName(name); err == nil && other.ID != self {
		return errors.New("this username is already taken")
	}
	return nil
}

func (s *Server) listStaff(w http.ResponseWriter, r *http.Request) {
	v, err := s.St.StaffList()
	if err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, v)
}

type staffIn struct {
	Username string   `json:"username"`
	Password string   `json:"password"`
	Perms    []string `json:"perms"`
	TgUserID *int64   `json:"tgUserId"`
	Enable   *bool    `json:"enable"`
}

func (s *Server) createStaff(w http.ResponseWriter, r *http.Request) {
	var in staffIn
	if !readJSON(w, r, &in) {
		return
	}
	in.Username = strings.TrimSpace(in.Username)
	if err := s.checkStaffName(in.Username, 0); err != nil {
		fail(w, 400, err)
		return
	}
	if len(in.Password) < 8 {
		fail(w, 400, errors.New("password must be at least 8 characters"))
		return
	}
	perms, err := service.CleanPerms(in.Perms)
	if err != nil {
		fail(w, 400, err)
		return
	}
	st := store.Staff{Username: in.Username, PasswordHash: auth.HashPassword(in.Password), Perms: perms, Enable: true}
	if in.TgUserID != nil {
		if *in.TgUserID < 0 {
			fail(w, 400, errors.New("invalid Telegram id"))
			return
		}
		st.TgUserID = *in.TgUserID
	}
	if err := s.St.InsertStaff(&st); err != nil {
		fail(w, 400, err)
		return
	}
	s.St.Audit(actorOf(r), "staff.create", fmt.Sprintf("%s [%s]", st.Username, strings.Join(st.Perms, ",")))
	writeJSON(w, 200, st)
}

func (s *Server) updateStaff(w http.ResponseWriter, r *http.Request) {
	st, err := s.St.StaffByID(pathID(r))
	if err != nil {
		fail(w, 404, errors.New("staff member not found"))
		return
	}
	var in staffIn
	if !readJSON(w, r, &in) {
		return
	}
	bump := false
	changes := []string{}
	if in.Password != "" {
		if len(in.Password) < 8 {
			fail(w, 400, errors.New("password must be at least 8 characters"))
			return
		}
		st.PasswordHash, bump = auth.HashPassword(in.Password), true
		changes = append(changes, "password")
	}
	if in.Perms != nil {
		perms, err := service.CleanPerms(in.Perms)
		if err != nil {
			fail(w, 400, err)
			return
		}
		if strings.Join(perms, ",") != strings.Join(st.Perms, ",") {
			changes = append(changes, "perms=["+strings.Join(perms, ",")+"]")
		}
		st.Perms = perms
	}
	if in.TgUserID != nil {
		if *in.TgUserID < 0 {
			fail(w, 400, errors.New("invalid Telegram id"))
			return
		}
		if st.TgUserID != *in.TgUserID {
			changes = append(changes, fmt.Sprintf("tg=%d", *in.TgUserID))
		}
		st.TgUserID = *in.TgUserID
	}
	if in.Enable != nil {
		if st.Enable != *in.Enable {
			changes = append(changes, "enable="+strconv.FormatBool(*in.Enable))
			if !*in.Enable {
				bump = true
			}
		}
		st.Enable = *in.Enable
	}
	if err := s.St.SaveStaff(st, bump); err != nil {
		fail(w, 500, err)
		return
	}
	s.St.Audit(actorOf(r), "staff.update", st.Username+" "+strings.Join(changes, " "))
	st.PasswordHash = ""
	writeJSON(w, 200, st)
}

func (s *Server) deleteStaff(w http.ResponseWriter, r *http.Request) {
	st, err := s.St.StaffByID(pathID(r))
	if err != nil {
		fail(w, 404, errors.New("staff member not found"))
		return
	}
	if err := s.St.DeleteStaff(st.ID); err != nil {
		fail(w, 500, err)
		return
	}
	s.St.Audit(actorOf(r), "staff.delete", st.Username)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) auditList(w http.ResponseWriter, r *http.Request) {
	n, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	v, err := s.St.AuditList(n, strings.TrimSpace(r.URL.Query().Get("actor")))
	if err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, v)
}

// myPassword lets a staff member change their own password; every other session of theirs ends.
func (s *Server) myPassword(w http.ResponseWriter, r *http.Request) {
	p, _ := principalOf(r)
	if p.Owner {
		fail(w, 400, errors.New("the owner changes the password in the settings"))
		return
	}
	var in struct{ Old, New string }
	if !readJSON(w, r, &in) {
		return
	}
	key := ipKey(s.clientIP(r))
	if !s.lim.take(key, loginWindow, loginMax) {
		fail(w, 429, errors.New("too many failed attempts, try again in a few minutes"))
		return
	}
	if !checkPassword(r.Context(), in.Old, p.Staff.PasswordHash)[0] {
		time.Sleep(500 * time.Millisecond)
		fail(w, 403, errors.New("the current password is wrong"))
		return
	}
	s.lim.forgive(key)
	if len(in.New) < 8 {
		fail(w, 400, errors.New("password must be at least 8 characters"))
		return
	}
	st := p.Staff
	st.PasswordHash = auth.HashPassword(in.New)
	if err := s.St.SaveStaff(st, true); err != nil {
		fail(w, 500, err)
		return
	}
	s.St.Audit(p.Actor(), "password.change", "")
	if cur, err := s.St.StaffByID(st.ID); err == nil {
		if err := s.setSession(w, r, staffToken(cur)); err != nil {
			fail(w, 500, err)
			return
		}
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
