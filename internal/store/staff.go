package store

import (
	"database/sql"
	"errors"
	"sort"
	"strings"
	"time"
)

// ---------- staff accounts ----------

// Staff is a panel account with limited rights. The owner (the account in the settings) is not stored here.
type Staff struct {
	ID        int64    `json:"id"`
	Username  string   `json:"username"`
	Perms     []string `json:"perms"`
	TgUserID  int64    `json:"tgUserId"`
	Enable    bool     `json:"enable"`
	CreatedAt int64    `json:"createdAt"`
	LastLogin int64    `json:"lastLogin"`

	PasswordHash string `json:"-"`
	TokenVer     int64  `json:"-"`
}

const staffCols = "id,username,password_hash,perms,tg_user_id,enable,token_ver,created_at,last_login"

func scanStaff(row interface{ Scan(...any) error }) (Staff, error) {
	var st Staff
	var perms string
	var en int
	err := row.Scan(&st.ID, &st.Username, &st.PasswordHash, &perms, &st.TgUserID, &en, &st.TokenVer, &st.CreatedAt, &st.LastLogin)
	st.Enable = en != 0
	st.Perms = []string{}
	for _, p := range strings.Split(perms, ",") {
		if p = strings.TrimSpace(p); p != "" {
			st.Perms = append(st.Perms, p)
		}
	}
	return st, err
}

func (s *Store) StaffList() ([]Staff, error) {
	rows, err := s.DB.Query("SELECT " + staffCols + " FROM staff ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Staff{}
	for rows.Next() {
		st, err := scanStaff(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

func (s *Store) StaffByID(id int64) (Staff, error) {
	return scanStaff(s.DB.QueryRow("SELECT "+staffCols+" FROM staff WHERE id=?", id))
}

func (s *Store) StaffByName(name string) (Staff, error) {
	return scanStaff(s.DB.QueryRow("SELECT "+staffCols+" FROM staff WHERE username=?", name))
}

// StaffByTG returns the enabled staff member linked to a Telegram account, if any.
func (s *Store) StaffByTG(tg int64) (Staff, error) {
	if tg == 0 {
		return Staff{}, sql.ErrNoRows
	}
	return scanStaff(s.DB.QueryRow("SELECT "+staffCols+" FROM staff WHERE tg_user_id=? AND enable=1 ORDER BY id LIMIT 1", tg))
}

func (s *Store) InsertStaff(st *Staff) error {
	st.CreatedAt = time.Now().Unix()
	st.TokenVer = 1
	res, err := s.DB.Exec(`INSERT INTO staff(username,password_hash,perms,tg_user_id,enable,token_ver,created_at) VALUES(?,?,?,?,?,1,?)`,
		st.Username, st.PasswordHash, strings.Join(st.Perms, ","), st.TgUserID, st.Enable, st.CreatedAt)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return errors.New("this username is already taken")
		}
		return err
	}
	st.ID, _ = res.LastInsertId()
	return nil
}

// SaveStaff writes every editable field. Changing the password hash, disabling the account or removing it
// invalidates its sessions through token_ver; the caller bumps it with bump=true.
func (s *Store) SaveStaff(st Staff, bump bool) error {
	q := "UPDATE staff SET password_hash=?,perms=?,tg_user_id=?,enable=? WHERE id=?"
	if bump {
		q = "UPDATE staff SET password_hash=?,perms=?,tg_user_id=?,enable=?,token_ver=token_ver+1 WHERE id=?"
	}
	res, err := s.DB.Exec(q, st.PasswordHash, strings.Join(st.Perms, ","), st.TgUserID, st.Enable, st.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("staff member not found")
	}
	return nil
}

func (s *Store) NoteStaffLogin(id int64) {
	_, _ = s.DB.Exec("UPDATE staff SET last_login=? WHERE id=?", time.Now().Unix(), id)
}

func (s *Store) DeleteStaff(id int64) error {
	_, err := s.DB.Exec("DELETE FROM staff WHERE id=?", id)
	return err
}

// ---------- audit ----------

type AuditEntry struct {
	ID     int64  `json:"id"`
	At     int64  `json:"at"`
	Actor  string `json:"actor"`
	Action string `json:"action"`
	Detail string `json:"detail"`
}

// Audit records who did what. It never fails the caller; the newest 5000 entries are kept.
func (s *Store) Audit(actor, action, detail string) {
	if r := []rune(detail); len(r) > 400 {
		detail = string(r[:400])
	}
	_, _ = s.DB.Exec("INSERT INTO audit(at,actor,action,detail) VALUES(?,?,?,?)", time.Now().Unix(), actor, action, detail)
	_, _ = s.DB.Exec("DELETE FROM audit WHERE id <= (SELECT coalesce(max(id),0)-5000 FROM audit)")
}

func (s *Store) AuditList(limit int, actor string) ([]AuditEntry, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	q, args := "SELECT id,at,actor,action,detail FROM audit", []any{}
	if actor != "" {
		q += " WHERE actor=?"
		args = append(args, actor)
	}
	rows, err := s.DB.Query(q+" ORDER BY id DESC LIMIT ?", append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditEntry{}
	for rows.Next() {
		var a AuditEntry
		if err := rows.Scan(&a.ID, &a.At, &a.Actor, &a.Action, &a.Detail); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ---------- SNI reports ----------

// SNIReport is one person's browser test of one domain from their own network.
type SNIReport struct {
	At       int64
	Staff    string
	ISP      string
	Domain   string
	OK, Fail int
	RTT      int // median of the successful samples, ms
	ScanOK   int // -1 unknown, 0 not usable as a Reality target from this server, 1 usable
	ScanNote string
	LinkID   int64 // the test link the report came through, 0 for a team member's own test
	ASN      int   // AS number guessed from the sender's address, 0 when unknown
	Foreign  bool  // the sender's address is not Iranian (a VPN, a proxy, or outside Iran): kept, but never ranked
}

func (s *Store) AddSNIReport(r SNIReport) error {
	_, err := s.DB.Exec(`INSERT INTO sni_reports(at,staff,isp,domain,ok_n,fail_n,rtt_med,scan_ok,scan_note,link_id,asn,foreign_ip) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.At, r.Staff, r.ISP, r.Domain, r.OK, r.Fail, r.RTT, r.ScanOK, r.ScanNote, r.LinkID, r.ASN, b2i(r.Foreign))
	if err != nil {
		return err
	}
	_, _ = s.DB.Exec("DELETE FROM sni_reports WHERE at < ?", time.Now().AddDate(0, 0, -90).Unix())
	return nil
}

// SNIReports returns the reports of the last 90 days, newest first; staff != "" keeps only that person's.
func (s *Store) SNIReports(staff string) ([]SNIReport, error) {
	q, args := "SELECT at,staff,isp,domain,ok_n,fail_n,rtt_med,scan_ok,scan_note,link_id,asn,foreign_ip FROM sni_reports", []any{}
	if staff != "" {
		q += " WHERE staff=?"
		args = append(args, staff)
	}
	rows, err := s.DB.Query(q+" ORDER BY id DESC LIMIT 5000", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SNIReport
	for rows.Next() {
		var r SNIReport
		var fr int
		if err := rows.Scan(&r.At, &r.Staff, &r.ISP, &r.Domain, &r.OK, &r.Fail, &r.RTT, &r.ScanOK, &r.ScanNote, &r.LinkID, &r.ASN, &fr); err != nil {
			return nil, err
		}
		r.Foreign = fr != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

// LastScan returns the newest server-side verdict for a domain no older than maxAge.
func (s *Store) LastScan(domain string, maxAge time.Duration) (ok int, note string, found bool) {
	err := s.DB.QueryRow("SELECT scan_ok,scan_note FROM sni_reports WHERE domain=? AND scan_ok>=0 AND at>=? ORDER BY id DESC LIMIT 1",
		domain, time.Now().Add(-maxAge).Unix()).Scan(&ok, &note)
	return ok, note, err == nil
}

func (s *Store) SNIDismissed() map[string]bool {
	out := map[string]bool{}
	rows, err := s.DB.Query("SELECT domain FROM sni_dismissed")
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var d string
		if rows.Scan(&d) == nil {
			out[d] = true
		}
	}
	return out
}

func (s *Store) SetSNIDismissed(domain string, on bool) {
	if on {
		_, _ = s.DB.Exec("INSERT OR REPLACE INTO sni_dismissed(domain,at) VALUES(?,?)", domain, time.Now().Unix())
	} else {
		_, _ = s.DB.Exec("DELETE FROM sni_dismissed WHERE domain=?", domain)
	}
}

// SNICandidate is everything the team reported about one domain, combined.
type SNICandidate struct {
	Domain    string   `json:"domain"`
	Tests     int      `json:"tests"`   // number of reports
	Testers   []string `json:"testers"` // who
	Networks  []string `json:"networks"`
	OKRate    float64  `json:"okRate"` // successful samples / all samples, 0..1
	MedianRTT int      `json:"medianRtt"`
	Usable    int      `json:"usable"` // server-side verdict of the newest report that has one: -1 unknown, 0 no, 1 yes
	Note      string   `json:"note"`
	Last      int64    `json:"last"`
	Dismissed bool     `json:"dismissed"`
}

// Aggregate combines reports per domain and sorts the result: usable from this server first, then the share
// of successful samples (to 5 %), then the median RTT, then how many people confirmed it.
func Aggregate(rs []SNIReport, dismissed map[string]bool) []SNICandidate {
	type acc struct {
		c          SNICandidate
		ok, all    int
		rtts       []int
		testers    map[string]bool
		nets       map[string]bool
		scanAt     int64
		haveScanAt bool
	}
	m := map[string]*acc{}
	for _, r := range rs {
		if r.Foreign {
			continue // measured from outside Iran: it says nothing about the network that matters
		}
		a := m[r.Domain]
		if a == nil {
			// the lists start empty, not nil: the panel reads them as arrays, and nil would arrive as null
			a = &acc{c: SNICandidate{Domain: r.Domain, Usable: -1, Testers: []string{}, Networks: []string{}}, testers: map[string]bool{}, nets: map[string]bool{}}
			m[r.Domain] = a
		}
		a.c.Tests++
		a.ok += r.OK
		a.all += r.OK + r.Fail
		if r.OK > 0 && r.RTT > 0 {
			a.rtts = append(a.rtts, r.RTT)
		}
		a.testers[r.Staff] = true
		if r.ISP != "" {
			a.nets[r.ISP] = true
		}
		if r.At > a.c.Last {
			a.c.Last = r.At
		}
		if r.ScanOK >= 0 && (!a.haveScanAt || r.At >= a.scanAt) {
			a.c.Usable, a.c.Note, a.scanAt, a.haveScanAt = r.ScanOK, r.ScanNote, r.At, true
		}
	}
	out := make([]SNICandidate, 0, len(m))
	for d, a := range m {
		if a.all > 0 {
			a.c.OKRate = float64(a.ok) / float64(a.all)
		}
		if len(a.rtts) > 0 {
			sort.Ints(a.rtts)
			a.c.MedianRTT = a.rtts[len(a.rtts)/2]
		}
		for t := range a.testers {
			a.c.Testers = append(a.c.Testers, t)
		}
		for n := range a.nets {
			a.c.Networks = append(a.c.Networks, n)
		}
		sort.Strings(a.c.Testers)
		sort.Strings(a.c.Networks)
		a.c.Dismissed = dismissed[d]
		out = append(out, a.c)
	}
	sort.Slice(out, func(i, j int) bool {
		x, y := out[i], out[j]
		if (x.Usable == 1) != (y.Usable == 1) {
			return x.Usable == 1
		}
		if rx, ry := int(x.OKRate*20), int(y.OKRate*20); rx != ry {
			return rx > ry
		}
		if x.MedianRTT != y.MedianRTT && x.MedianRTT > 0 && y.MedianRTT > 0 {
			return x.MedianRTT < y.MedianRTT
		}
		if len(x.Testers) != len(y.Testers) {
			return len(x.Testers) > len(y.Testers)
		}
		return x.Domain < y.Domain
	})
	return out
}

// dropStaffOrdersRight removes the "orders" right that early 2.0 builds could give to team members. Purchases
// are the owner's alone now; an account that still carries the word would be misleading, and it must never
// matter if the word comes back by an old backup. Runs on every start; it changes nothing when none is left.
func dropStaffOrdersRight(db *sql.DB) error {
	rows, err := db.Query("SELECT id,perms FROM staff WHERE perms LIKE '%orders%'")
	if err != nil {
		return err
	}
	type fix struct {
		id    int64
		perms string
	}
	var todo []fix
	for rows.Next() {
		var id int64
		var perms string
		if err := rows.Scan(&id, &perms); err != nil {
			rows.Close()
			return err
		}
		var keep []string
		for _, p := range strings.Split(perms, ",") {
			if p = strings.TrimSpace(p); p != "" && p != "orders" {
				keep = append(keep, p)
			}
		}
		todo = append(todo, fix{id, strings.Join(keep, ",")})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, f := range todo {
		if _, err := db.Exec("UPDATE staff SET perms=? WHERE id=?", f.perms, f.id); err != nil {
			return err
		}
	}
	return nil
}
