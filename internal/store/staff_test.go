package store

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func openT(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		if strings.Contains(err.Error(), "unknown driver") {
			t.Skip("no SQLite driver linked in this build")
		}
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func names(c []SNICandidate) string {
	var n []string
	for _, x := range c {
		n = append(n, x.Domain)
	}
	return strings.Join(n, ",")
}

func TestAggregateOrder(t *testing.T) {
	rs := []SNIReport{
		// slow but fine and usable
		{At: 10, Staff: "a", ISP: "MCI", Domain: "usable-slow.com", OK: 3, RTT: 900, ScanOK: 1},
		// fastest, but this server says it cannot be a Reality target
		{At: 10, Staff: "a", ISP: "MCI", Domain: "fast-unusable.com", OK: 3, RTT: 40, ScanOK: 0},
		// usable, but half the samples failed
		{At: 10, Staff: "a", ISP: "MCI", Domain: "usable-flaky.com", OK: 1, Fail: 1, RTT: 100, ScanOK: 1},
		// usable, all good, fast, confirmed by two people on two networks
		{At: 10, Staff: "a", ISP: "MCI", Domain: "best.com", OK: 3, RTT: 120, ScanOK: 1},
		{At: 11, Staff: "b", ISP: "Irancell", Domain: "best.com", OK: 3, RTT: 80, ScanOK: -1},
		// blocked everywhere (the server scan alone says usable, so it sorts last among the usable ones)
		{At: 10, Staff: "a", ISP: "MCI", Domain: "blocked.com", Fail: 3, ScanOK: 1},
	}
	got := Aggregate(rs, map[string]bool{"blocked.com": true})
	if want := "best.com,usable-slow.com,usable-flaky.com,blocked.com,fast-unusable.com"; names(got) != want {
		t.Fatalf("order\n got %s\nwant %s", names(got), want)
	}
	b := got[0]
	if b.Tests != 2 || strings.Join(b.Testers, ",") != "a,b" || strings.Join(b.Networks, ",") != "Irancell,MCI" ||
		b.OKRate != 1 || b.Usable != 1 || b.Last != 11 || b.MedianRTT != 120 {
		t.Errorf("best.com folded wrongly: %+v", b)
	}
	if !got[3].Dismissed || got[3].OKRate != 0 {
		t.Errorf("blocked.com: %+v", got[3])
	}
	// an unknown verdict never overwrites a known one, however new
	if b.Usable != 1 {
		t.Error("a later report with unknown scan result wiped the verdict")
	}
}

func TestSNIReportsPerPersonAndScanCache(t *testing.T) {
	st := openT(t)
	now := time.Now().Unix()
	for _, r := range []SNIReport{
		{At: now, Staff: "a", Domain: "x.com", OK: 1, ScanOK: 1, ScanNote: "tls1.3 h2"},
		{At: now, Staff: "b", Domain: "y.com", OK: 1, ScanOK: -1},
		{At: now - 3*3600*24, Staff: "a", Domain: "old.com", OK: 1, ScanOK: 0, ScanNote: "no h2"},
	} {
		if err := st.AddSNIReport(r); err != nil {
			t.Fatal(err)
		}
	}
	if l, _ := st.SNIReports("a"); len(l) != 2 {
		t.Errorf("a has %d reports", len(l))
	}
	if l, _ := st.SNIReports(""); len(l) != 3 {
		t.Errorf("all: %d", len(l))
	}
	if ok, note, found := st.LastScan("x.com", time.Hour); !found || ok != 1 || note != "tls1.3 h2" {
		t.Errorf("x.com: %v %q %v", ok, note, found)
	}
	if _, _, found := st.LastScan("y.com", time.Hour); found {
		t.Error("an unknown verdict must not count as a cached scan")
	}
	if _, _, found := st.LastScan("old.com", time.Hour); found {
		t.Error("a verdict older than maxAge was used")
	}
	// reports older than 90 days are dropped on the next write
	_ = st.AddSNIReport(SNIReport{At: now - 100*24*3600, Staff: "a", Domain: "ancient.com", OK: 1, ScanOK: -1})
	_ = st.AddSNIReport(SNIReport{At: now, Staff: "a", Domain: "z.com", OK: 1, ScanOK: -1})
	for _, r := range func() []SNIReport { l, _ := st.SNIReports(""); return l }() {
		if r.Domain == "ancient.com" {
			t.Error("old report kept")
		}
	}
	st.SetSNIDismissed("x.com", true)
	if !st.SNIDismissed()["x.com"] {
		t.Error("dismiss")
	}
	st.SetSNIDismissed("x.com", false)
	if st.SNIDismissed()["x.com"] {
		t.Error("undo dismiss")
	}
}

func TestAuditKeepsTheNewestAndCutsOnRuneBoundaries(t *testing.T) {
	st := openT(t)
	for i := 0; i < 5010; i++ {
		st.Audit("owner", "x", "n")
	}
	st.Audit("staff:a", "y", strings.Repeat("ی", 500))
	var n int
	_ = st.DB.QueryRow("SELECT count(*) FROM audit").Scan(&n)
	if n != 5000 {
		t.Errorf("rows kept: %d", n)
	}
	l, _ := st.AuditList(5, "staff:a")
	if len(l) != 1 || []rune(l[0].Detail)[399] != 'ی' || len([]rune(l[0].Detail)) != 400 {
		t.Errorf("detail not cut cleanly: %d runes", len([]rune(l[0].Detail)))
	}
	if l, _ := st.AuditList(3, ""); len(l) != 3 || l[0].Actor != "staff:a" {
		t.Errorf("newest first: %+v", l)
	}
}

// Early 2.0 builds could give team members an "orders" right. It is gone; the word must not survive a start.
func TestOldOrdersRightIsDroppedOnOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	st, err := Open(path)
	if err != nil {
		if strings.Contains(err.Error(), "unknown driver") {
			t.Skip("no SQLite driver linked in this build")
		}
		t.Fatal(err)
	}
	for _, s := range []Staff{
		{Username: "a", PasswordHash: "h", Perms: []string{"orders", "view"}, Enable: true},
		{Username: "b", PasswordHash: "h", Perms: []string{"orders"}, Enable: true},
		{Username: "c", PasswordHash: "h", Perms: []string{"sni", "clients"}, Enable: true},
	} {
		s := s
		if err := st.InsertStaff(&s); err != nil {
			t.Fatal(err)
		}
	}
	st.Close()
	st, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	want := map[string]string{"a": "view", "b": "", "c": "clients,sni"}
	list, _ := st.StaffList()
	if len(list) != 3 {
		t.Fatalf("accounts: %d", len(list))
	}
	for _, s := range list {
		got := strings.Join(s.Perms, ",")
		if s.Username == "c" {
			if got != "sni,clients" && got != "clients,sni" {
				t.Errorf("c: %q", got)
			}
			continue
		}
		if got != want[s.Username] {
			t.Errorf("%s: %q, want %q", s.Username, got, want[s.Username])
		}
	}
}
