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
	got, err := CleanPerms([]string{" View ", "sni", "view", ""})
	if err != nil || !reflect.DeepEqual(got, []string{"sni", "view"}) {
		t.Errorf("%v %v", got, err)
	}
	for _, bad := range []string{"root", "orders"} {
		if _, err := CleanPerms([]string{"view", bad}); err == nil {
			t.Errorf("%q accepted as a right", bad)
		}
	}
	if !StaffCan(store.Staff{Enable: true, Perms: []string{"clients"}}, PermView) {
		t.Error("clients must include view")
	}
	if StaffCan(store.Staff{Enable: true, Perms: []string{"view"}}, PermClients) {
		t.Error("view must not include clients")
	}
	if StaffCan(store.Staff{Enable: false, Perms: []string{"sni"}}, PermSNI) {
		t.Error("a disabled account has rights")
	}
}

// Receipts and the approve buttons are for the owners, whatever a staff row says.
func TestOnlyOwnersApproveOrders(t *testing.T) {
	s := accessSvc(t)
	addStaff(t, s, "ann", []string{"sni", "clients", "view"}, 111, true)
	// a row that still carries the old word (restored from a backup) must not matter either
	addStaff(t, s, "old", []string{"orders"}, 222, true)
	if got := s.OrderApprovers(); !reflect.DeepEqual(got, []int64{900}) {
		t.Errorf("receipts go to %v, want [900]", got)
	}
	if a, ok := s.ApproverFor(900); !ok || a != "owner:tg900" {
		t.Errorf("owner: %q %v", a, ok)
	}
	for _, tg := range []int64{111, 222, 0, 12345} {
		if a, ok := s.ApproverFor(tg); ok {
			t.Errorf("%d may approve as %q", tg, a)
		}
	}
}

func TestRecordWritesTheLog(t *testing.T) {
	s := accessSvc(t)
	s.Record("owner:tg900", "order.approve", "#1")
	s.Record("staff:ann", "client.reset", "x")
	if l, _ := s.St.AuditList(10, ""); len(l) != 2 || l[0].Actor != "staff:ann" {
		t.Errorf("log: %+v", l)
	}
}
