package service

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"azad/internal/store"
)

// A service on an inbound of a node, so nothing here needs a local Xray.
func quotaSvc(t *testing.T) (*Service, store.Client) {
	t.Helper()
	s := accessSvc(t)
	inb := store.Inbound{Remark: "n", Port: 24999, Protocol: "vless", Network: "tcp", Security: "none", Enable: true, NodeID: 7}
	if err := s.St.SaveInbound(&inb); err != nil {
		t.Fatal(err)
	}
	c := store.Client{InboundID: inb.ID, Email: "u1", UUID: "x", Enable: true, SubID: "abc", TgUserID: 5,
		TotalBytes: 1 << 30, Up: 2 << 30, Expiry: time.Now().Add(-time.Hour).Unix()}
	if err := s.St.InsertClient(&c); err != nil {
		t.Fatal(err)
	}
	return s, c
}

// The job reads the finished services, then switches them off one by one. A renewal that lands in between must
// survive: the job's copy is old.
func TestSwitchOffDoesNotOverwriteARenewal(t *testing.T) {
	s, stale := quotaSvc(t)
	renewed := stale
	renewed.TotalBytes, renewed.Up, renewed.Expiry = 50<<30, 0, time.Now().Add(720*time.Hour).Unix()
	if err := s.St.SaveClient(renewed); err != nil {
		t.Fatal(err)
	}
	if off, err := s.DisableClient(stale); err != nil || off {
		t.Fatalf("switched off: %v %v", off, err)
	}
	// and the write itself refuses an old copy, should the renewal land after the second read
	if ok, err := s.St.SwitchOff(stale); err != nil || ok {
		t.Fatalf("an old copy was written: %v %v", ok, err)
	}
	got, _ := s.St.Client(stale.ID)
	if !got.Enable || got.TotalBytes != 50<<30 || got.Up != 0 || got.Expiry != renewed.Expiry {
		t.Errorf("the renewal was undone: %+v", got)
	}
}

// A renewal the customer paid for may land while a seller's charge is being worked out. The trigger plays the
// renewal at exactly that moment: after the charge has read the service, before it writes.
func TestChargeDoesNotOverwriteARenewal(t *testing.T) {
	s, c := quotaSvc(t)
	v := store.Seller{Name: "a", Code: "c", Enable: true}
	if err := s.St.InsertSeller(&v); err != nil {
		t.Fatal(err)
	}
	_, _ = s.St.BindCustomer(v.ID, c.TgUserID, "", true)
	_ = s.St.Give(v.ID, 5<<30, "")
	paid := time.Now().Add(90 * 24 * time.Hour).Unix()
	if _, err := s.St.DB.Exec(fmt.Sprintf(`CREATE TRIGGER renew AFTER INSERT ON seller_ledger WHEN NEW.kind='spend'
		BEGIN UPDATE clients SET total_bytes=%d,up=0,down=0,expiry=%d; END`, int64(50)<<30, paid)); err != nil {
		t.Fatal(err)
	}
	_, err := s.SellerCharge(v.ID, c.ID, 2)
	got, _ := s.St.Client(c.ID)
	if got.TotalBytes != 50<<30 || got.Expiry != paid {
		t.Errorf("the paid renewal was lost: total %d GB, ends %d", got.TotalBytes>>30, got.Expiry)
	}
	if !errors.Is(err, ErrChanged) {
		t.Errorf("err = %v", err)
	}
	if bal, _ := s.St.Balance(v.ID); bal != 5<<30 {
		t.Errorf("the wallet was charged for nothing: %d GB left", bal>>30)
	}
}

// A wallet is not charged for something that did not happen.
func TestFailedChargeGivesTheTrafficBack(t *testing.T) {
	s, c := quotaSvc(t)
	v := store.Seller{Name: "a", Code: "c", Enable: true}
	_ = s.St.InsertSeller(&v)
	_, _ = s.St.BindCustomer(v.ID, c.TgUserID, "", true)
	_ = s.St.Give(v.ID, 5<<30, "")
	if _, err := s.St.DB.Exec("CREATE TRIGGER no_update BEFORE UPDATE ON clients BEGIN SELECT RAISE(FAIL,'disk'); END"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SellerCharge(v.ID, c.ID, 2); err == nil {
		t.Fatal("the charge reported success")
	}
	if bal, _ := s.St.Balance(v.ID); bal != 5<<30 {
		t.Errorf("balance %d GB", bal>>30)
	}
}

// What has really run out is still switched off.
func TestSwitchOffStillWorks(t *testing.T) {
	s, c := quotaSvc(t)
	if off, err := s.DisableClient(c); err != nil || !off {
		t.Fatalf("%v %v", off, err)
	}
	if got, _ := s.St.Client(c.ID); got.Enable {
		t.Error("still on")
	}
}

// A switched-off seller is credited with the sale but earns nothing.
func TestSwitchedOffSellerEarnsNothing(t *testing.T) {
	s, c := quotaSvc(t)
	p := store.Plan{Name: "Gold", TotalGB: 50, Days: 30, Price: 9, Active: true}
	_ = s.St.SavePlan(&p)
	v := store.Seller{Name: "a", Code: "c", Percent: 10, Enable: true}
	_ = s.St.InsertSeller(&v)
	_, _ = s.St.BindCustomer(v.ID, c.TgUserID, "", true)
	o := store.Order{TgUserID: c.TgUserID, PlanID: p.ID, PlanName: p.Name, Amount: 9, ClientID: c.ID, Status: "review"}
	if err := s.St.InsertOrder(&o); err != nil {
		t.Fatal(err)
	}
	v.Enable = false
	_ = s.St.SaveSeller(v)
	if _, err := s.ApproveOrder(o.ID); err != nil {
		t.Fatal(err)
	}
	if tot, _ := s.St.Totals(v.ID, 0); tot.Sales != 1 || tot.Balance != 0 {
		t.Fatalf("%+v", tot)
	}
}
