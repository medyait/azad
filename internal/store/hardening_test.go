package store

import (
	"bytes"
	"compress/gzip"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A backup must not be a way into the panel: no session, no old signing secret, not even in the file's free pages.
func TestBackupHoldsNoLogin(t *testing.T) {
	st, dir := seeded(t)
	for k, v := range map[string]string{"session_secret": "OLD-SIGNING-SECRET", "totp_pending": "PENDING-SECRET", "backup_pass": "THE-BACKUP-PASS"} {
		_ = st.SetSetting(k, v)
	}
	tok, err := st.NewSession("o:admin", "198.51.100.7", time.Now(), time.Hour, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	bak := filepath.Join(dir, "b.db.gz")
	if err := st.BackupFile(bak, ""); err != nil {
		t.Fatal(err)
	}
	f, _ := os.Open(bak)
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(zr)
	for _, s := range []string{"OLD-SIGNING-SECRET", "PENDING-SECRET", "THE-BACKUP-PASS", tok, hashToken(tok), "198.51.100.7"} {
		if bytes.Contains(raw, []byte(s)) {
			t.Errorf("the backup contains %q", s)
		}
	}
	if _, ok := st.SessionByToken(tok, time.Now()); !ok || st.Setting("backup_pass") == "" {
		t.Error("making a backup must not change the live database")
	}
}

// Files made by older versions carry the signing secret. Restoring one must drop it.
func TestRestoreDropsLoginsOfAnOldBackup(t *testing.T) {
	st, dir := seeded(t)
	_ = st.SetSetting("session_secret", "OLD-SIGNING-SECRET")
	tok, _ := st.NewSession("o:admin", "", time.Now(), time.Hour, time.Hour)
	old := filepath.Join(dir, "copy.db")
	if _, err := st.DB.Exec("VACUUM INTO '" + old + "'"); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(old)
	gz(t, old+".gz", raw)
	target := filepath.Join(dir, "new", "azad.db")
	if err := Restore(target, old+".gz", ""); err != nil {
		t.Fatal(err)
	}
	rs, err := Open(target)
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	if _, ok := rs.SessionByToken(tok, time.Now()); ok || rs.Setting("session_secret") != "" {
		t.Error("a login from the backup survived the restore")
	}
	if cs, _ := rs.Clients(""); len(cs) != 2 {
		t.Errorf("customers lost: %d", len(cs))
	}
}

func TestSealedBackupOpensOnlyWithItsPassword(t *testing.T) {
	st, dir := seeded(t)
	p := filepath.Join(dir, "b.azb")
	if err := st.BackupFile(p, "short"); err == nil {
		t.Error("a short password must be refused")
	}
	if err := st.BackupFile(p, "correct horse 1"); err != nil {
		t.Fatal(err)
	}
	if err := st.BackupFile(p, "short"); err == nil {
		t.Error("a short password must be refused")
	}
	if fi, err := os.Stat(p); err != nil || fi.Size() == 0 || fi.Mode().Perm() != 0o600 {
		t.Errorf("a refused backup damaged the file that was there: %v", err)
	}
	raw, _ := os.ReadFile(p)
	if bytes.Contains(raw, []byte("SQLite")) || bytes.Contains(raw, []byte{0x1f, 0x8b, 8}) && bytes.Index(raw, []byte{0x1f, 0x8b, 8}) < 64 {
		t.Error("the sealed file is not encrypted")
	}
	for _, bad := range []string{"", "correct horse 2"} {
		if _, err := CheckBackup(p, bad); err != ErrBackupPass {
			t.Errorf("password %q: %v", bad, err)
		}
	}
	if r, err := CheckBackup(p, "correct horse 1"); err != nil || r.Clients != 2 {
		t.Errorf("right password: %+v %v", r, err)
	}
	raw[len(raw)-20] ^= 1
	_ = os.WriteFile(p, raw, 0o600)
	if _, err := CheckBackup(p, "correct horse 1"); err != ErrBackupPass {
		t.Errorf("a changed file must be refused: %v", err)
	}
}

func TestSessionsEndAndExpire(t *testing.T) {
	st, _ := seeded(t)
	now := time.Now()
	a, _ := st.NewSession("o:admin", "", now, time.Hour, 0)
	b, _ := st.NewSession("o:admin", "", now, time.Hour, 0)
	s1, _ := st.NewSession("s:1:1", "", now, time.Hour, 0)
	x, ok := st.SessionByToken(a, now)
	if !ok || x.Who != "o:admin" {
		t.Fatal("fresh session not found")
	}
	if _, ok := st.SessionByToken(a, now.Add(2*time.Hour)); ok {
		t.Error("an expired session works")
	}
	if n, _ := st.EndOwnerSessions(x.ID); n != 1 {
		t.Errorf("ended %d", n)
	}
	if _, ok := st.SessionByToken(b, now); ok {
		t.Error("the other owner session is still alive")
	}
	if _, ok := st.SessionByToken(s1, now); !ok {
		t.Error("a team member was signed out with the owner")
	}
	for i := 0; i < maxSessionsPerUser+5; i++ {
		_, _ = st.NewSession("o:admin", "", now, time.Hour, 0)
	}
	if n := st.OwnerSessions(now); n != maxSessionsPerUser {
		t.Errorf("%d sessions kept", n)
	}
}

// Numbers from a node are not trusted: they must never make the clients unreadable.
func TestHugeNodeTrafficCannotBreakTheDatabase(t *testing.T) {
	st, _ := seeded(t)
	n := &Node{Name: "n", Host: "203.0.113.5", Enable: true}
	if err := st.InsertNode(n, "test-token-0123456789"); err != nil {
		t.Fatal(err)
	}
	in := &Inbound{Remark: "n", Port: 20002, Protocol: "vless", Network: "tcp", Security: "none", Enable: true, NodeID: n.ID}
	if err := st.SaveInbound(in); err != nil {
		t.Fatal(err)
	}
	for _, e := range []string{"x", "y"} {
		if err := st.InsertClient(&Client{InboundID: in.ID, Email: e, UUID: "u" + e, SubID: "group-1", Enable: true, Shared: true}); err != nil {
			t.Fatal(err)
		}
	}
	for i := int64(1); i <= 6; i++ {
		v := int64(math.MaxInt64)
		if i%2 == 0 {
			v = MaxTraffic
		}
		if _, ok, err := st.ApplyNodeStats(n.ID, i, map[string][2]int64{"x": {v, v}, "y": {v, v}}); err != nil || !ok {
			t.Fatalf("batch %d: %v %v", i, ok, err)
		}
		_ = st.AddUsage("x", v, v)
	}
	cs, err := st.Clients("")
	if err != nil {
		t.Fatalf("the clients cannot be read any more: %v", err)
	}
	for _, c := range cs {
		if c.Up < 0 || c.Up > MaxTraffic || c.GroupUsed < 0 {
			t.Errorf("%s: up=%d group=%d", c.Email, c.Up, c.GroupUsed)
		}
	}
}

// A database an earlier version already damaged is repaired when it is opened.
func TestOpenRepairsOverflowedCounters(t *testing.T) {
	st, dir := seeded(t)
	if _, err := st.DB.Exec("UPDATE clients SET up=1.8e19, down=-5 WHERE email='a'"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Clients(""); err == nil {
		t.Fatal("this test needs a row that cannot be read")
	}
	path := st.Path
	st.Close()
	_ = dir
	re, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer re.Close()
	cs, err := re.Clients("email='a'")
	if err != nil || len(cs) != 1 || cs[0].Up != MaxTraffic || cs[0].Down != 0 {
		t.Fatalf("not repaired: %+v %v", cs, err)
	}
}
