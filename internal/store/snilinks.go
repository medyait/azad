package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"azad/internal/auth"
)

// A test link lets a person inside Iran run the SNI test with one click, without an account. The link only
// carries a fixed list of sites and can only send test results back; it cannot read or change anything.

type SNILink struct {
	ID        int64    `json:"id"`
	Token     string   `json:"-"` // the secret part of the URL; shown to the owner only when the link is built
	Label     string   `json:"label"`
	Domains   []string `json:"domains"`
	CreatedAt int64    `json:"createdAt"`
	ExpiresAt int64    `json:"expiresAt"`
	Revoked   bool     `json:"revoked"`
	Runs      int      `json:"runs"`
	LastAt    int64    `json:"lastAt"`
}

// Live reports whether the link may still be used.
func (l SNILink) Live(now time.Time) bool { return !l.Revoked && now.Unix() < l.ExpiresAt }

const (
	MaxSNILinks    = 50
	MaxSNILinkRuns = 300 // per link, so a leaked link cannot fill the database
)

var ErrTooManyLinks = errors.New("too many test links; delete old ones first")

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func scanLink(sc interface{ Scan(...any) error }) (SNILink, error) {
	var l SNILink
	var doms string
	var rev int
	if err := sc.Scan(&l.ID, &l.Token, &l.Label, &doms, &l.CreatedAt, &l.ExpiresAt, &rev, &l.Runs, &l.LastAt); err != nil {
		return l, err
	}
	l.Revoked = rev != 0
	_ = json.Unmarshal([]byte(doms), &l.Domains)
	return l, nil
}

const linkCols = "id,token,label,domains,created_at,expires_at,revoked,runs,last_at"

func (s *Store) AddSNILink(label string, domains []string, expires time.Time) (SNILink, error) {
	var n int
	_ = s.DB.QueryRow("SELECT COUNT(*) FROM sni_links").Scan(&n)
	if n >= MaxSNILinks {
		return SNILink{}, ErrTooManyLinks
	}
	b, _ := json.Marshal(domains)
	tok := auth.RandString(24)
	now := time.Now().Unix()
	res, err := s.DB.Exec("INSERT INTO sni_links(token,label,domains,created_at,expires_at) VALUES(?,?,?,?,?)",
		tok, strings.TrimSpace(label), string(b), now, expires.Unix())
	if err != nil {
		return SNILink{}, err
	}
	id, _ := res.LastInsertId()
	return s.SNILink(id)
}

func (s *Store) SNILink(id int64) (SNILink, error) {
	return scanLink(s.DB.QueryRow("SELECT "+linkCols+" FROM sni_links WHERE id=?", id))
}

// SNILinkByToken finds a link by the secret in its URL. Expired and revoked links are returned too, so the
// caller can tell a person why it does not work.
func (s *Store) SNILinkByToken(tok string) (SNILink, error) {
	if len(tok) < 16 || len(tok) > 64 {
		return SNILink{}, sql.ErrNoRows
	}
	return scanLink(s.DB.QueryRow("SELECT "+linkCols+" FROM sni_links WHERE token=?", tok))
}

func (s *Store) SNILinks() ([]SNILink, error) {
	rows, err := s.DB.Query("SELECT " + linkCols + " FROM sni_links ORDER BY id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SNILink
	for rows.Next() {
		l, err := scanLink(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Store) SetSNILinkRevoked(id int64, revoked bool) error {
	res, err := s.DB.Exec("UPDATE sni_links SET revoked=? WHERE id=?", b2i(revoked), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// DeleteSNILink removes the link; the reports that came through it stay.
func (s *Store) DeleteSNILink(id int64) error {
	res, err := s.DB.Exec("DELETE FROM sni_links WHERE id=?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// NoteSNILinkRun counts one finished test on the link. It refuses (false) once the link has used up its runs.
func (s *Store) NoteSNILinkRun(id int64, at int64) bool {
	res, err := s.DB.Exec("UPDATE sni_links SET runs=runs+1,last_at=? WHERE id=? AND runs<?", at, id, MaxSNILinkRuns)
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n == 1
}

// SNIRun is one test as a person sent it: a batch of sites with the same time, sender and network.
type SNIRun struct {
	At      int64  `json:"at"`
	Staff   string `json:"staff"`
	ISP     string `json:"isp"`
	ASN     int    `json:"asn"`
	Foreign bool   `json:"foreign"`
	LinkID  int64  `json:"linkId"`
	Sites   int    `json:"sites"`
	OK      int    `json:"ok"`
	Fail    int    `json:"fail"`
}

// SNIRuns lists the newest tests, newest first.
func (s *Store) SNIRuns(limit int) ([]SNIRun, error) {
	rows, err := s.DB.Query(`SELECT at,staff,isp,asn,foreign_ip,link_id,COUNT(*),SUM(ok_n),SUM(fail_n) FROM sni_reports
		GROUP BY at,staff,isp,asn,foreign_ip,link_id ORDER BY at DESC, MAX(id) DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SNIRun
	for rows.Next() {
		var r SNIRun
		var fr int
		if err := rows.Scan(&r.At, &r.Staff, &r.ISP, &r.ASN, &fr, &r.LinkID, &r.Sites, &r.OK, &r.Fail); err != nil {
			return nil, err
		}
		r.Foreign = fr != 0
		out = append(out, r)
	}
	return out, rows.Err()
}
