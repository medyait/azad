package store

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

var uid int

func newID() string {
	uid++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", uid)
}

func placeStore(t *testing.T, ports ...int) (*Store, []int64) {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	var ids []int64
	for _, p := range ports {
		i := Inbound{Remark: "in", Port: p, Protocol: "vless", Network: "tcp", Security: "none", Enable: true}
		if err := st.SaveInbound(&i); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, i.ID)
	}
	return st, ids
}

func (s *Store) put(t *testing.T, c Client) Client {
	t.Helper()
	if c.UUID == "" {
		c.UUID = newID()
	}
	if c.SubID == "" {
		c.SubID = "sub-" + c.Email
	}
	if err := s.InsertClient(&c); err != nil {
		t.Fatal(err)
	}
	return c
}

func on(rows []Client) string {
	var out []string
	for _, r := range rows {
		out = append(out, fmt.Sprint(r.InboundID))
	}
	return strings.Join(out, ",")
}

// A database from 2.11 deleted a client together with its inbound. Opening it must remove that link without losing a
// row, an index, or the memory of which ids were already used.
func TestOldClientsTableIsDetachedFromInbounds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"DROP TABLE clients",
		`CREATE TABLE clients(
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		inbound_id INTEGER NOT NULL REFERENCES inbounds(id) ON DELETE CASCADE,
		email TEXT NOT NULL UNIQUE, uuid TEXT NOT NULL,
		total_bytes INTEGER NOT NULL DEFAULT 0, up INTEGER NOT NULL DEFAULT 0, down INTEGER NOT NULL DEFAULT 0,
		expiry INTEGER NOT NULL DEFAULT 0, enable INTEGER NOT NULL DEFAULT 1, sub_id TEXT NOT NULL,
		tg_user_id INTEGER NOT NULL DEFAULT 0, note TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL DEFAULT 0)`,
		`INSERT INTO inbounds(id,remark,port,protocol) VALUES(1,'a',1001,'vless')`,
		`INSERT INTO clients(id,inbound_id,email,uuid,total_bytes,up,sub_id,note) VALUES(1,1,'ali','u1',100,7,'s1','n'),(9,1,'gone','u9',0,0,'s9','')`,
		`DELETE FROM clients WHERE id=9`,
	} {
		if _, err := st.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	st.Close()
	st, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var def string
	if err := st.DB.QueryRow("SELECT sql FROM sqlite_master WHERE name='clients'").Scan(&def); err != nil || strings.Contains(def, "REFERENCES") {
		t.Fatalf("still tied to inbounds (%v): %s", err, def)
	}
	c, err := st.Client(1)
	if err != nil || c.Email != "ali" || c.TotalBytes != 100 || c.Up != 7 || c.Note != "n" || c.InboundID != 1 {
		t.Fatalf("row changed: %v %+v", err, c)
	}
	var idx int
	if err := st.DB.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='index' AND name IN ('idx_clients_sub','idx_clients_tg')").Scan(&idx); err != nil || idx != 2 {
		t.Fatalf("indexes lost: %d %v", idx, err)
	}
	if n := st.put(t, Client{InboundID: 1, Email: "new"}); n.ID <= 9 {
		t.Fatalf("id %d was used before; an old order could now point at another customer", n.ID)
	}
	if _, err := st.DB.Exec("DELETE FROM inbounds WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if all, _ := st.Clients(""); len(all) != 2 {
		t.Fatalf("deleting an inbound deleted users: %d left", len(all))
	}
}

func TestSetPlacesKeepsTheCustomerTheirUsageAndTheirIDs(t *testing.T) {
	st, in := placeStore(t, 1, 2, 3)
	a := st.put(t, Client{InboundID: in[0], Email: "ali", TotalBytes: 1000, Up: 10, Down: 20, Expiry: 99, Enable: true, TgUserID: 5, Note: "n", IPLimit: 2})
	ch, err := st.SetPlaces(a.ID, []int64{in[0], in[1], in[2], in[1]}, newID, 1)
	if err != nil || on(ch.After) != fmt.Sprintf("%d,%d,%d", in[0], in[1], in[2]) {
		t.Fatalf("%v %s", err, on(ch.After))
	}
	lead := ch.After[0]
	if lead.ID != a.ID || lead.UUID != a.UUID || lead.GroupSize != 3 || lead.GroupUsed != 30 || lead.Paid != 1 {
		t.Fatalf("first row changed: %+v", lead)
	}
	for _, r := range ch.After[1:] {
		if r.TotalBytes != 1000 || r.Expiry != 99 || r.SubID != a.SubID || r.TgUserID != 5 || r.Note != "n" || r.IPLimit != 2 || !r.Shared || r.Lead || r.Up != 0 || r.UUID == a.UUID {
			t.Fatalf("new row: %+v", r)
		}
	}
	if ch.After[1].Email != "ali-2" || ch.After[2].Email != "ali-3" {
		t.Fatalf("names %s %s", ch.After[1].Email, ch.After[2].Email)
	}
	second := ch.After[1]
	if _, err := st.DB.Exec("UPDATE clients SET up=100 WHERE id=?", second.ID); err != nil {
		t.Fatal(err)
	}
	// take away the second place: what was used there stays counted
	ch, err = st.SetPlaces(a.ID, []int64{in[0], in[2]}, newID, 1)
	if err != nil || len(ch.After) != 2 || ch.After[0].GroupUsed != 130 || ch.After[0].Up != 110 {
		t.Fatalf("%v %+v", err, ch.After)
	}
	// take away the first row's place: the row keeps its id and takes over the other place with its UUID
	third := ch.After[1]
	ch, err = st.SetPlaces(a.ID, []int64{in[2]}, newID, 1)
	if err != nil || len(ch.After) != 1 || ch.After[0].ID != a.ID || ch.After[0].InboundID != in[2] || ch.After[0].UUID != third.UUID || ch.After[0].Used() != 130 {
		t.Fatalf("%v %+v", err, ch.After)
	}
	// none at all: the customer stays, with the same link and usage
	ch, err = st.SetPlaces(a.ID, nil, newID, 1)
	if err != nil || len(ch.After) != 1 || ch.After[0].InboundID != 0 || ch.After[0].SubID != a.SubID || ch.After[0].Used() != 130 {
		t.Fatalf("%v %+v", err, ch.After)
	}
	ch, err = st.SetPlaces(a.ID, []int64{in[1]}, newID, 1)
	if err != nil || len(ch.After) != 1 || ch.After[0].ID != a.ID || ch.After[0].InboundID != in[1] {
		t.Fatalf("%v %+v", err, ch.After)
	}
}

func TestSetPlacesRefusals(t *testing.T) {
	st, in := placeStore(t, 1, 2)
	a := st.put(t, Client{InboundID: in[0], Email: "ali"})
	if _, err := st.SetPlaces(a.ID, []int64{in[0], 999}, newID, 1); !errors.Is(err, ErrNoPlace) {
		t.Fatalf("unknown inbound: %v", err)
	}
	trial := st.put(t, Client{InboundID: in[0], Email: "trial", Trial: true})
	if _, err := st.SetPlaces(trial.ID, in, newID, 1); !errors.Is(err, ErrTrialPlaces) {
		t.Fatalf("a free test on two servers: %v", err)
	}
	var many []int64
	for p := 0; p < MaxPlaces+1; p++ {
		i := Inbound{Port: 100 + p, Protocol: "vless", Network: "tcp", Security: "none"}
		if err := st.SaveInbound(&i); err != nil {
			t.Fatal(err)
		}
		many = append(many, i.ID)
	}
	if _, err := st.SetPlaces(a.ID, many, newID, 1); !errors.Is(err, ErrTooManyPlaces) {
		t.Fatalf("too many: %v", err)
	}
	if all, _ := st.Clients(""); len(all) != 2 || all[0].InboundID != in[0] || all[0].Shared {
		t.Fatalf("a refused change changed something: %+v", all)
	}
}

func TestMovingATrojanPasswordToVlessGivesAnID(t *testing.T) {
	st, in := placeStore(t, 1)
	tr := Inbound{Port: 2, Protocol: "trojan", Network: "tcp", Security: "none", Enable: true}
	if err := st.SaveInbound(&tr); err != nil {
		t.Fatal(err)
	}
	a := st.put(t, Client{InboundID: tr.ID, Email: "ali", UUID: "my-long-trojan-password-that-is-no-uuid-at-all"})
	ch, err := st.SetPlaces(a.ID, []int64{in[0]}, newID, 1)
	if err != nil || ch.After[0].InboundID != in[0] || !uuidShape.MatchString(ch.After[0].UUID) {
		t.Fatalf("%v %+v", err, ch.After)
	}
}

func TestRemoveInboundsNeverDeletesAUser(t *testing.T) {
	st, in := placeStore(t, 1, 2, 3)
	both := st.put(t, Client{InboundID: in[0], Email: "both", Up: 5})
	only := st.put(t, Client{InboundID: in[0], Email: "only", Up: 7})
	other := st.put(t, Client{InboundID: in[2], Email: "other"})
	if _, err := st.SetPlaces(both.ID, []int64{in[0], in[1]}, newID, 1); err != nil {
		t.Fatal(err)
	}
	_ = st.SetSetting("default_inbound_id", fmt.Sprint(in[0]))
	_ = st.SetSetting("warp_inbound_ids", fmt.Sprintf("%d,%d", in[0], in[2]))
	if _, err := st.RemoveInbounds([]int64{in[0]}, in[0], 0, newID, 1); err == nil {
		t.Fatal("moved users onto the inbound being deleted")
	}
	if _, err := st.RemoveInbounds([]int64{in[0]}, 999, 0, newID, 1); err == nil {
		t.Fatal("moved users onto nothing")
	}
	if all, _ := st.Clients(""); len(all) != 4 {
		t.Fatalf("a refused delete changed rows: %d", len(all))
	}
	ch, err := st.RemoveInbounds([]int64{in[0]}, 0, 0, newID, 1)
	if err != nil || len(ch) != 2 {
		t.Fatal(err, len(ch))
	}
	b, _ := st.Client(both.ID)
	o, _ := st.Client(only.ID)
	x, _ := st.Client(other.ID)
	if b.InboundID != in[1] || b.GroupSize != 1 || b.Used() != 5 || o.InboundID != 0 || o.Used() != 7 || x.InboundID != in[2] {
		t.Fatalf("%+v\n%+v\n%+v", b, o, x)
	}
	if d, w := st.Setting("default_inbound_id"), st.Setting("warp_inbound_ids"); d != "" || w != fmt.Sprint(in[2]) {
		t.Fatalf("the deleted inbound is still named: %q %q", d, w)
	}
	// move: "both" is on the two that are left after this, one of which is deleted
	if _, err := st.SetPlaces(both.ID, []int64{in[1], in[2]}, newID, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := st.RemoveInbounds([]int64{in[2]}, in[1], 0, newID, 1); err != nil {
		t.Fatal(err)
	}
	b, _ = st.Client(both.ID)
	x, _ = st.Client(other.ID)
	all, _ := st.Clients("")
	if b.InboundID != in[1] || x.InboundID != in[1] || len(all) != 3 {
		t.Fatalf("move: %+v %+v rows=%d", b, x, len(all))
	}
}

func TestSaveClientNeverMovesARow(t *testing.T) {
	st, in := placeStore(t, 1, 2)
	a := st.put(t, Client{InboundID: in[0], Email: "ali"})
	if _, err := st.SetPlaces(a.ID, []int64{in[1]}, newID, 1); err != nil {
		t.Fatal(err)
	}
	a.Note = "read before the move" // a.InboundID is still the old one
	if err := st.SaveClient(a); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.Client(a.ID); got.InboundID != in[1] || got.Note != a.Note {
		t.Fatalf("%+v", got)
	}
}
