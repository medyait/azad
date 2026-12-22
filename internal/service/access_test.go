package service

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"azad/internal/store"
)

func accessSvc(t *testing.T) *Service {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		if strings.Contains(err.Error(), "unknown driver") {
			t.Skip("no SQLite driver linked in this build")
		}
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	_ = st.SetSetting("bot_admin_ids", "900, @boss")
	return &Service{St: st}
}

func addStaff(t *testing.T, s *Service, name string, perms []string, tg int64, on bool) {
	t.Helper()
	st := store.Staff{Username: name, PasswordHash: "h", Perms: perms, TgUserID: tg, Enable: on}
	if err := s.St.InsertStaff(&st); err != nil {
		t.Fatal(err)
	}
}

func TestCleanPerms(t *testing.T) {
	got, err := CleanPerms([]string{" Orders ", "view", "orders", ""})
	if err != nil || !reflect.DeepEqual(got, []string{"orders", "view"}) {
		t.Errorf("%v %v", got, err)
	}
	if _, err := CleanPerms([]string{"orders", "root"}); err == nil {
		t.Error("unknown right accepted")
	}
	if !StaffCan(store.Staff{Enable: true, Perms: []string{"clients"}}, PermView) {
		t.Error("clients must include view")
	}
	if StaffCan(store.Staff{Enable: true, Perms: []string{"view"}}, PermClients) {
		t.Error("view must not include clients")
	}
	if StaffCan(store.Staff{Enable: false, Perms: []string{"orders"}}, PermOrders) {
		t.Error("a disabled account has rights")
	}
}

func TestOrderApprovers(t *testing.T) {
	s := accessSvc(t)
	addStaff(t, s, "ann", []string{"orders"}, 111, true)
	addStaff(t, s, "off", []string{"orders"}, 222, false) // disabled
	addStaff(t, s, "vic", []string{"view"}, 333, true)    // wrong right
	addStaff(t, s, "web", []string{"orders"}, 0, true)    // no telegram
	addStaff(t, s, "dup", []string{"orders"}, 900, true)  // same id as an owner
	got := s.OrderApprovers()
	if !reflect.DeepEqual(got, []int64{900, 111}) {
		t.Errorf("receipts go to %v, want [900 111]", got)
	}
	for tg, want := range map[int64]string{900: "owner:tg900", 111: "staff:ann"} {
		if a, ok := s.ApproverFor(tg); !ok || a != want {
			t.Errorf("%d: %q %v", tg, a, ok)
		}
	}
	for _, tg := range []int64{222, 333, 0, 12345} {
		if a, ok := s.ApproverFor(tg); ok {
			t.Errorf("%d may approve as %q", tg, a)
		}
	}
}

func TestRecordTellsTheOwnersOnlyAboutStaff(t *testing.T) {
	s := accessSvc(t)
	var sent []string
	s.Notify = func(chat int64, text string) { sent = append(sent, text) }
	s.Record("owner:tg900", "order.approve", "#1", true)
	if len(sent) != 0 {
		t.Fatalf("owner action was announced: %v", sent)
	}
	s.Record("staff:<b>x", "order.approve", "#2 <i>", true)
	if len(sent) != 1 || strings.Contains(sent[0], "<b>x") && !strings.Contains(sent[0], "&lt;b&gt;x") || strings.Contains(sent[0], "<i>") {
		t.Fatalf("message must escape names: %q", sent)
	}
	s.Record("staff:ann", "client.reset", "x", false)
	if len(sent) != 1 {
		t.Error("tell=false still messaged")
	}
	_ = s.St.SetSetting("notify_staff", "0")
	s.Record("staff:ann", "order.approve", "#3", true)
	if len(sent) != 1 {
		t.Error("notify_staff=0 ignored")
	}
	if l, _ := s.St.AuditList(10, ""); len(l) != 4 {
		t.Errorf("every call must reach the log, got %d", len(l))
	}
}
