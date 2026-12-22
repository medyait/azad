package store

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A database from 2.0/2.1 has sni_reports without the three new columns. Opening it keeps the reports
// and adds the columns with neutral values.
func TestOldSNIReportsGetNewColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	st, err := Open(path)
	if err != nil {
		t.Skip("no SQLite driver linked in this build")
	}
	for _, q := range []string{
		`DROP TABLE sni_reports`,
		`CREATE TABLE sni_reports(
			id INTEGER PRIMARY KEY AUTOINCREMENT, at INTEGER NOT NULL, staff TEXT NOT NULL, isp TEXT NOT NULL DEFAULT '',
			domain TEXT NOT NULL, ok_n INTEGER NOT NULL DEFAULT 0, fail_n INTEGER NOT NULL DEFAULT 0, rtt_med INTEGER NOT NULL DEFAULT 0,
			scan_ok INTEGER NOT NULL DEFAULT -1, scan_note TEXT NOT NULL DEFAULT '')`,
		`INSERT INTO sni_reports(at,staff,isp,domain,ok_n,fail_n,rtt_med,scan_ok,scan_note) VALUES(1700000000,'sam','MCI','a.example.com',3,0,90,1,'TLS1.3 h2')`,
	} {
		if _, err := st.DB.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	st.Close()

	st, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	rs, err := st.SNIReports("")
	if err != nil || len(rs) != 1 {
		t.Fatalf("reports: %v %v", rs, err)
	}
	r := rs[0]
	if r.Staff != "sam" || r.ISP != "MCI" || r.OK != 3 || r.LinkID != 0 || r.ASN != 0 || r.Foreign {
		t.Errorf("old row changed: %+v", r)
	}
	// a second open is a no-op
	st.Close()
	if st, err = Open(path); err != nil {
		t.Fatal(err)
	}
}

func TestSNILinkStore(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Skip("no SQLite driver linked in this build")
	}
	defer st.Close()
	exp := time.Now().Add(48 * time.Hour)
	l, err := st.AddSNILink("  علی  ", []string{"a.example.com", "b.example.com"}, exp)
	if err != nil {
		t.Fatal(err)
	}
	if l.Label != "علی" || len(l.Token) != 24 || len(l.Domains) != 2 || l.ExpiresAt != exp.Unix() || l.Revoked || !l.Live(time.Now()) {
		t.Fatalf("link: %+v", l)
	}
	l2, _ := st.AddSNILink("x", []string{"c.example.com"}, exp)
	if l2.Token == l.Token {
		t.Fatal("two links share a token")
	}
	got, err := st.SNILinkByToken(l.Token)
	if err != nil || got.ID != l.ID {
		t.Fatalf("by token: %+v %v", got, err)
	}
	for _, bad := range []string{"", "short", strings.Repeat("a", 65), l.Token + "x", strings.ToUpper(l.Token)} {
		if _, err := st.SNILinkByToken(bad); err != sql.ErrNoRows {
			t.Errorf("%.10q found a link: %v", bad, err)
		}
	}
	if !st.NoteSNILinkRun(l.ID, 1234) {
		t.Fatal("first run refused")
	}
	if g, _ := st.SNILink(l.ID); g.Runs != 1 || g.LastAt != 1234 {
		t.Errorf("run counter: %+v", g)
	}
	// the cap
	_, _ = st.DB.Exec("UPDATE sni_links SET runs=? WHERE id=?", MaxSNILinkRuns-1, l.ID)
	if !st.NoteSNILinkRun(l.ID, 1) || st.NoteSNILinkRun(l.ID, 2) {
		t.Error("the run cap does not hold")
	}
	if err := st.SetSNILinkRevoked(l.ID, true); err != nil {
		t.Fatal(err)
	}
	if g, _ := st.SNILink(l.ID); !g.Revoked || g.Live(time.Now()) {
		t.Errorf("revoked: %+v", g)
	}
	if g, _ := st.SNILink(l2.ID); g.Revoked {
		t.Error("revoking one link touched another")
	}
	if g := (SNILink{ExpiresAt: time.Now().Add(-time.Second).Unix()}); g.Live(time.Now()) {
		t.Error("an expired link is live")
	}
	if err := st.SetSNILinkRevoked(999, true); err != sql.ErrNoRows {
		t.Errorf("unknown id: %v", err)
	}
	ls, _ := st.SNILinks()
	if len(ls) != 2 || ls[0].ID != l2.ID {
		t.Errorf("list (newest first): %+v", ls)
	}
	if err := st.DeleteSNILink(l.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteSNILink(l.ID); err != sql.ErrNoRows {
		t.Errorf("second delete: %v", err)
	}
	// at most MaxSNILinks
	for i := 0; ; i++ {
		_, err := st.AddSNILink("n", nil, exp)
		if err == ErrTooManyLinks {
			break
		}
		if err != nil || i > MaxSNILinks {
			t.Fatalf("cap not reached: %v after %d", err, i)
		}
	}
}

func TestForeignReportsAreKeptButNeverRanked(t *testing.T) {
	now := time.Now().Unix()
	rs := []SNIReport{
		{At: now, Staff: "a", ISP: "ایرانسل", Domain: "x.example.com", OK: 3, RTT: 100, ScanOK: -1},
		{At: now, Staff: "b", ISP: "خارج از ایران", Domain: "x.example.com", Fail: 3, ScanOK: -1, Foreign: true},
		{At: now, Staff: "b", ISP: "خارج از ایران", Domain: "only-abroad.example.com", OK: 3, RTT: 5, ScanOK: -1, Foreign: true},
	}
	got := Aggregate(rs, nil)
	if len(got) != 1 || got[0].Domain != "x.example.com" || got[0].Tests != 1 || got[0].OKRate != 1 || len(got[0].Testers) != 1 || len(got[0].Networks) != 1 {
		t.Fatalf("aggregate: %+v", got)
	}
}

func TestSNIRunsGroupByTestAndKeepTheNetwork(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "r.db"))
	if err != nil {
		t.Skip("no SQLite driver linked in this build")
	}
	defer st.Close()
	add := func(at int64, staff, isp, d string, ok, fail, asn int, foreign bool, link int64) {
		if err := st.AddSNIReport(SNIReport{At: at, Staff: staff, ISP: isp, Domain: d, OK: ok, Fail: fail, ScanOK: -1, ASN: asn, Foreign: foreign, LinkID: link}); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().Unix()
	add(now-100, "sam", "رایتل", "a.example.com", 2, 1, 57218, false, 0)
	add(now-100, "sam", "رایتل", "b.example.com", 3, 0, 57218, false, 0)
	add(now-50, "لینک: ب", "خارج از ایران", "a.example.com", 0, 3, 0, true, 7)
	runs, err := st.SNIRuns(10)
	if err != nil || len(runs) != 2 {
		t.Fatalf("runs: %+v %v", runs, err)
	}
	if r := runs[0]; r.At != now-50 || !r.Foreign || r.LinkID != 7 || r.Sites != 1 || r.OK != 0 || r.Fail != 3 {
		t.Errorf("newest: %+v", r)
	}
	if r := runs[1]; r.Sites != 2 || r.OK != 5 || r.Fail != 1 || r.ASN != 57218 || r.ISP != "رایتل" || r.Foreign {
		t.Errorf("older: %+v", r)
	}
	if one, _ := st.SNIRuns(1); len(one) != 1 {
		t.Errorf("limit: %d", len(one))
	}
}
