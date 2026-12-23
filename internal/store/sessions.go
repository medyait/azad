package store

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"time"
)

// Login sessions live on the server. The browser holds a random token; the database keeps only its SHA-256, so
// neither a copy of the database nor a backup can be turned into a login. Because the row is the session, it can
// be ended at once: signing out deletes it, and so does everything that must cut old logins (a new password, a
// new username, two-factor login being switched on).

// Session is one signed-in browser. Who is "o:<username>" for the owner and "s:<id>:<version>" for a team member.
type Session struct {
	ID        string
	Who       string
	CreatedAt int64
	ExpiresAt int64
	SudoUntil int64 // until then sensitive changes need no new password; see web.sudo
	IP        string
}

const maxSessionsPerUser = 20

func hashToken(tok string) string {
	h := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(h[:])
}

// NewSession stores a session and returns the token for the cookie.
func (s *Store) NewSession(who, ip string, now time.Time, ttl, sudo time.Duration) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := base64.RawURLEncoding.EncodeToString(b)
	_, _ = s.DB.Exec("DELETE FROM sessions WHERE expires_at<=?", now.Unix())
	if _, err := s.DB.Exec("INSERT INTO sessions(id,who,created_at,expires_at,sudo_until,ip) VALUES(?,?,?,?,?,?)",
		hashToken(tok), who, now.Unix(), now.Add(ttl).Unix(), now.Add(sudo).Unix(), ip); err != nil {
		return "", err
	}
	// the oldest go first, so the table cannot grow with every login
	_, _ = s.DB.Exec("DELETE FROM sessions WHERE who=? AND id NOT IN (SELECT id FROM sessions WHERE who=? ORDER BY created_at DESC, rowid DESC LIMIT ?)", who, who, maxSessionsPerUser)
	return tok, nil
}

// SessionByToken finds a live session.
func (s *Store) SessionByToken(tok string, now time.Time) (Session, bool) {
	var x Session
	if tok == "" || len(tok) > 128 {
		return x, false
	}
	err := s.DB.QueryRow("SELECT id,who,created_at,expires_at,sudo_until,ip FROM sessions WHERE id=? AND expires_at>?", hashToken(tok), now.Unix()).
		Scan(&x.ID, &x.Who, &x.CreatedAt, &x.ExpiresAt, &x.SudoUntil, &x.IP)
	return x, err == nil
}

// EndSession signs one session out.
func (s *Store) EndSession(id string) { _, _ = s.DB.Exec("DELETE FROM sessions WHERE id=?", id) }

// EndOwnerSessions signs the owner out everywhere, except in the session keep ("" = really everywhere).
func (s *Store) EndOwnerSessions(keep string) (int64, error) {
	res, err := s.DB.Exec("DELETE FROM sessions WHERE who LIKE 'o:%' AND id<>?", keep)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// EndAllSessions signs everybody out, team members included.
func (s *Store) EndAllSessions() error {
	_, err := s.DB.Exec("DELETE FROM sessions")
	return err
}

// OwnerSessions counts the owner's live sessions.
func (s *Store) OwnerSessions(now time.Time) (n int) {
	_ = s.DB.QueryRow("SELECT count(*) FROM sessions WHERE who LIKE 'o:%' AND expires_at>?", now.Unix()).Scan(&n)
	return n
}

// SetSudo moves the moment until which a session may make sensitive changes.
func (s *Store) SetSudo(id string, until time.Time) error {
	_, err := s.DB.Exec("UPDATE sessions SET sudo_until=? WHERE id=?", until.Unix(), id)
	return err
}
