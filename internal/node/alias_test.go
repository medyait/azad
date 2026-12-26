// Azad — MedyaIT · designed by Saeed

package node

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"azad/internal/limit"
	"azad/internal/store"
	"azad/internal/xray"
)

// A node is a rented machine: it gets numbers instead of names, and what it reports lands on the right customer.
func TestANodeNeverLearnsANameAndStillCounts(t *testing.T) {
	st, _, srv, ts := panel(t)
	var bl blockLog
	srv.OnBlock = bl.add
	cs, _ := st.Clients("email=?", "a@x")
	c := cs[0]
	if _, err := st.DB.Exec("UPDATE clients SET email='reza+ZagrosNet_bot', note='reza', tg_user_id=555000111 WHERE id=?", c.ID); err != nil {
		t.Fatal(err)
	}
	other := store.Node{Name: "nl", Host: "198.51.100.9", Enable: true}
	_ = st.InsertNode(&other, strings.Repeat("o", 40))
	oi := store.Inbound{Remark: "o", Port: 20551, Protocol: "vmess", Network: "ws", Security: "none", Path: "/o", Enable: true, NodeID: other.ID}
	_ = st.SaveInbound(&oi)
	oc := store.Client{InboundID: oi.ID, Email: "other@x", UUID: "u", SubID: "s-other-1", Enable: true}
	_ = st.InsertClient(&oc)

	_, b := call(t, ts, "GET", "/sync?wait=0", tok, nil)
	for _, secret := range []string{"reza", "ZagrosNet", "555000111", c.SubID} {
		if strings.Contains(string(b), secret) {
			t.Errorf("the node's state holds %q", secret)
		}
	}
	if !strings.Contains(string(b), Alias(c.ID)) {
		t.Fatalf("no alias in the state: %s", b)
	}

	now := time.Now().Unix()
	me, him := Alias(c.ID), Alias(oc.ID)
	code, b := call(t, ts, "POST", "/report", tok, ReportReq{Seq: 1, Running: true,
		// the old name too: traffic the node counted before it was given aliases
		Deltas:  map[string][2]int64{me: {100, 200}, "reza+ZagrosNet_bot": {1, 2}, him: {9, 9}, "other@x": {9, 9}, "azad-id-99999": {9, 9}},
		Online:  map[string][]xray.OnlineIP{me: {{IP: "203.0.113.5", LastSeen: now}}, him: {{IP: "203.0.113.6", LastSeen: now}}},
		Rates:   map[string][2]int64{me: {5, 6}},
		Limits:  map[string]limit.Info{me: {Limit: 1, Devices: []string{"203.0.113.5"}}},
		Blocked: []string{me, him}})
	if code != 200 {
		t.Fatalf("report: %d %s", code, b)
	}
	got, _ := st.Client(c.ID)
	theirs, _ := st.Client(oc.ID)
	if got.Up != 101 || got.Down != 202 || theirs.Up+theirs.Down != 0 {
		t.Errorf("usage %d/%d (want 101/202), another node's customer %d/%d (want 0/0)", got.Up, got.Down, theirs.Up, theirs.Down)
	}
	lv := srv.Live(now)
	if len(lv) != 1 || len(lv[0].Users) != 1 || lv[0].Users["reza+ZagrosNet_bot"] == nil || lv[0].Users["reza+ZagrosNet_bot"].UpBps != 5 || lv[0].Limits["reza+ZagrosNet_bot"].Limit != 1 {
		t.Errorf("the panel shows %+v", lv)
	}
	deadline := time.Now().Add(2 * time.Second)
	for len(bl.get()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if l := bl.get(); len(l) != 1 || l[0] != "reza+ZagrosNet_bot" {
		t.Errorf("blocked: %v", l)
	}
}

// Go puts the whole address into a connection error, and the panel's path is what keeps strangers off its login page.
func TestTheSecretPathStaysOutOfTheNodeLog(t *testing.T) {
	a := &Agent{Panel: "https://panel.example.com:1358/k3j2h"}
	err := errors.New(`Post "https://panel.example.com:1358/k3j2h/node/v1/report": connection refused`)
	if s := a.pathless(err); strings.Contains(s, "k3j2h") || !strings.Contains(s, "refused") {
		t.Errorf("%q", s)
	}
}

func TestOldNamesLeaveTheNodeDatabaseFile(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir + "/agent.db")
	if err != nil {
		if strings.Contains(err.Error(), "unknown driver") {
			t.Skip("no SQLite driver linked in this build")
		}
		t.Fatal(err)
	}
	defer st.Close()
	_, _ = st.DB.Exec("PRAGMA secure_delete=0") // as before 2.19.0
	var old, now []store.Client
	for i := int64(1); i <= 400; i++ {
		old = append(old, store.Client{ID: i, InboundID: 1, Email: "telegramname" + itoa(int(i)), UUID: "u", Enable: true})
	}
	in := []store.Inbound{{ID: 1, Remark: "r", Port: 20551, Protocol: "vmess", Network: "ws", Security: "none", Enable: true}}
	raw := func() bool {
		all := ""
		for _, f := range []string{"/agent.db", "/agent.db-wal"} {
			b, _ := os.ReadFile(dir + f)
			all += string(b)
		}
		return strings.Contains(all, "telegramname")
	}
	a := &Agent{St: st}
	if err := st.ReplaceNodeState(in, old); err != nil {
		t.Fatal(err)
	}
	a.scrubOnce(old)
	if st.Setting("scrubbed") == "1" {
		t.Fatal("an older panel still sends names: nothing is done yet")
	}
	now = append(now, store.Client{ID: 1, InboundID: 1, Email: Alias(1), UUID: "u", Enable: true})
	if err := st.ReplaceNodeState(in, now); err != nil {
		t.Fatal(err)
	}
	if !raw() {
		t.Skip("this driver leaves nothing behind, so there is nothing to prove")
	}
	a.scrubOnce(now)
	if raw() {
		t.Error("the old names can still be read out of the file")
	}
}
