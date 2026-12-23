package store

import (
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func seeded(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "live.db"))
	if err != nil {
		if strings.Contains(err.Error(), "unknown driver") {
			t.Skip("no SQLite driver linked in this build")
		}
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	for k, v := range map[string]string{"username": "admin", "password_hash": "h", "session_secret": "s"} {
		if err := st.SetSetting(k, v); err != nil {
			t.Fatal(err)
		}
	}
	in := &Inbound{Remark: "r", Port: 20001, Protocol: "vless", Network: "tcp", Security: "none", Enable: true}
	if err := st.SaveInbound(in); err != nil {
		t.Fatal(err)
	}
	for _, e := range []string{"a", "b"} {
		if err := st.InsertClient(&Client{InboundID: in.ID, Email: e, UUID: "u" + e, SubID: "s" + e, Enable: true}); err != nil {
			t.Fatal(err)
		}
	}
	return st, dir
}

func gz(t *testing.T, path string, data []byte) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := gzip.NewWriter(f)
	_, _ = w.Write(data)
	_ = w.Close()
	_ = f.Close()
}

func TestCheckBackupReadsAGoodBackupWithoutTouchingAnything(t *testing.T) {
	st, dir := seeded(t)
	bak := filepath.Join(dir, "good.db.gz")
	if err := st.BackupFile(bak, ""); err != nil {
		t.Fatal(err)
	}
	r, err := CheckBackup(bak, "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Inbounds != 1 || r.Clients != 2 || r.Settings != 2 {
		t.Fatalf("report: %+v", r)
	}
	// the live database was not changed by the check
	if cs, _ := st.Clients("1=1"); len(cs) != 2 {
		t.Fatalf("live clients: %d", len(cs))
	}
}

func TestCheckBackupRefusesBrokenFiles(t *testing.T) {
	st, dir := seeded(t)
	good := filepath.Join(dir, "good.db.gz")
	if err := st.BackupFile(good, ""); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(good)

	cases := map[string]func(p string){
		"not gzip":       func(p string) { _ = os.WriteFile(p, []byte("hello"), 0o600) },
		"truncated gzip": func(p string) { _ = os.WriteFile(p, raw[:len(raw)/2], 0o600) },
		"gzip of text":   func(p string) { gz(t, p, []byte("this is not sqlite")) },
		"empty":          func(p string) { gz(t, p, nil) },
	}
	for name, mk := range cases {
		p := filepath.Join(dir, strings.ReplaceAll(name, " ", "-")+".db.gz")
		mk(p)
		if _, err := CheckBackup(p, ""); err == nil {
			t.Errorf("%s: a broken backup was accepted", name)
		}
	}
	if _, err := CheckBackup(filepath.Join(dir, "missing.db.gz"), ""); err == nil {
		t.Error("a missing file was accepted")
	}
}

// A database without the admin login would restore into a panel nobody can open.
func TestCheckBackupRefusesABackupWithoutALogin(t *testing.T) {
	st, dir := seeded(t)
	if _, err := st.DB.Exec("DELETE FROM settings WHERE key='password_hash'"); err != nil {
		t.Fatal(err)
	}
	bak := filepath.Join(dir, "nologin.db.gz")
	if err := st.BackupFile(bak, ""); err != nil {
		t.Fatal(err)
	}
	_, err := CheckBackup(bak, "")
	if err == nil || !strings.Contains(err.Error(), "password_hash") {
		t.Fatalf("want a refusal naming password_hash, got %v", err)
	}
}

// A failed restore must leave the existing database exactly as it was.
func TestRestoreGzKeepsTheCurrentDatabaseWhenTheBackupIsBad(t *testing.T) {
	st, dir := seeded(t)
	st.Close()
	db := filepath.Join(dir, "live.db")
	before, _ := os.ReadFile(db)
	bad := filepath.Join(dir, "bad.db.gz")
	gz(t, bad, []byte("this is not sqlite"))
	if err := Restore(db, bad, ""); err == nil {
		t.Fatal("restore accepted a bad backup")
	}
	after, _ := os.ReadFile(db)
	if string(before) != string(after) {
		t.Fatal("the live database was modified by a failed restore")
	}
	if _, err := os.Stat(db + ".restore"); err == nil {
		t.Fatal("a half-restored file was left behind")
	}
}

func TestRestoreGzRestoresAGoodBackup(t *testing.T) {
	st, dir := seeded(t)
	bak := filepath.Join(dir, "good.db.gz")
	if err := st.BackupFile(bak, ""); err != nil {
		t.Fatal(err)
	}
	st.Close()
	target := filepath.Join(t.TempDir(), "new.db")
	if err := Restore(target, bak, ""); err != nil {
		t.Fatal(err)
	}
	st2, err := Open(target)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	if cs, _ := st2.Clients("1=1"); len(cs) != 2 {
		t.Fatalf("restored clients: %d", len(cs))
	}
}
