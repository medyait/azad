package job

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"azad/internal/notify"
	"azad/internal/service"
	"azad/internal/store"
	"azad/internal/xray"
)

// A restart the database is waiting for is retried with a growing pause, the admins are told once, and the
// state resets as soon as it works.
func TestReconcileRetriesWithBackoffAndTellsAdminsOnce(t *testing.T) {
	bin := os.Getenv("XRAY_TEST_BIN")
	if bin == "" {
		t.Skip("XRAY_TEST_BIN not set")
	}
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		if strings.Contains(err.Error(), "unknown driver") {
			t.Skip("no SQLite driver linked in this build")
		}
		t.Fatal(err)
	}
	defer st.Close()
	xm := xray.New(st, bin, dir)
	defer xm.Stop()
	var told []string
	nt := &notify.Notifier{St: st, Admins: func() []int64 { return []int64{1} },
		Out: notify.Sender{Send: func(chat int64, text string) { told = append(told, text) }}}

	in := &store.Inbound{Remark: "bad", Port: 20772, Protocol: "vless", Network: "ws", Security: "tls", Path: "/x", Enable: true}
	if err := st.SaveInbound(in); err != nil {
		t.Fatal(err)
	}
	if err := xm.Restart(); err == nil { // saved but cannot be applied
		t.Fatal("expected a failing restart")
	}
	var ss syncState
	reconcile(xm, nt, &ss)
	if ss.wait != 15*time.Second || !ss.asked || len(told) != 1 {
		t.Fatalf("first failure: wait=%v asked=%v told=%d", ss.wait, ss.asked, len(told))
	}
	// Too early: nothing is attempted, nobody is told again.
	next := ss.next
	reconcile(xm, nt, &ss)
	if !ss.next.Equal(next) || len(told) != 1 {
		t.Fatalf("a retry before the pause ended: next moved=%v told=%d", !ss.next.Equal(next), len(told))
	}
	// Pause over, still failing: the pause doubles, still one message.
	ss.next = time.Now().Add(-time.Second)
	reconcile(xm, nt, &ss)
	if ss.wait != 30*time.Second || len(told) != 1 {
		t.Fatalf("second failure: wait=%v told=%d", ss.wait, len(told))
	}
	// The person fixes the config: the next retry succeeds and the state resets.
	if err := st.DeleteInbound(in.ID); err != nil {
		t.Fatal(err)
	}
	ss.next = time.Now().Add(-time.Second)
	reconcile(xm, nt, &ss)
	if xm.Dirty() || ss != (syncState{}) {
		t.Fatalf("after a successful retry: dirty=%v state=%+v", xm.Dirty(), ss)
	}
}

// The daily backup is opened again after it is written; a good one stays on disk.
func TestDailyBackupIsCheckedAndKept(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		if strings.Contains(err.Error(), "unknown driver") {
			t.Skip("no SQLite driver linked in this build")
		}
		t.Fatal(err)
	}
	defer st.Close()
	for k, v := range map[string]string{"username": "admin", "password_hash": "h", "session_secret": "s"} {
		_ = st.SetSetting(k, v)
	}
	nt := &notify.Notifier{St: st, Admins: func() []int64 { return nil }}
	backup(st, nil, &service.Service{St: st}, nt, dir)
	files, _ := filepath.Glob(filepath.Join(dir, "backups", "azad-*.db.gz"))
	if len(files) != 1 {
		t.Fatalf("want one usable backup on disk, got %v", files)
	}
	if _, err := store.CheckBackup(files[0], ""); err != nil {
		t.Fatalf("the kept backup is not usable: %v", err)
	}
}
