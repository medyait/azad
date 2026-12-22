package store

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

// A database from before nodes: port was UNIQUE on the table itself. Opening it must keep every inbound
// and client, and afterwards two machines may use the same port while one machine may not use it twice.
func TestOldDatabaseGetsPerNodePorts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	raw, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Skip("no SQLite driver linked in this build")
	}
	raw.SetMaxOpenConns(1)
	for _, q := range []string{
		`CREATE TABLE settings(key TEXT PRIMARY KEY, value TEXT NOT NULL DEFAULT '')`,
		`CREATE TABLE inbounds(
			id INTEGER PRIMARY KEY AUTOINCREMENT, remark TEXT NOT NULL DEFAULT '',
			port INTEGER NOT NULL UNIQUE, protocol TEXT NOT NULL, network TEXT NOT NULL DEFAULT 'tcp',
			security TEXT NOT NULL DEFAULT 'none', host TEXT NOT NULL DEFAULT '', path TEXT NOT NULL DEFAULT '',
			reality_dest TEXT NOT NULL DEFAULT '', reality_sni TEXT NOT NULL DEFAULT '',
			reality_priv TEXT NOT NULL DEFAULT '', reality_pub TEXT NOT NULL DEFAULT '',
			reality_sid TEXT NOT NULL DEFAULT '', fingerprint TEXT NOT NULL DEFAULT 'chrome', enable INTEGER NOT NULL DEFAULT 1)`,
		`CREATE TABLE clients(
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			inbound_id INTEGER NOT NULL REFERENCES inbounds(id) ON DELETE CASCADE,
			email TEXT NOT NULL UNIQUE, uuid TEXT NOT NULL,
			total_bytes INTEGER NOT NULL DEFAULT 0, up INTEGER NOT NULL DEFAULT 0, down INTEGER NOT NULL DEFAULT 0,
			expiry INTEGER NOT NULL DEFAULT 0, enable INTEGER NOT NULL DEFAULT 1, sub_id TEXT NOT NULL,
			tg_user_id INTEGER NOT NULL DEFAULT 0, note TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL DEFAULT 0, ip_limit INTEGER NOT NULL DEFAULT 0)`,
		`INSERT INTO inbounds(remark,port,protocol,security,reality_priv,reality_pub) VALUES('a',443,'vless','reality','PRIV','PUB')`,
		`INSERT INTO inbounds(remark,port,protocol) VALUES('b',8443,'vless')`,
		`INSERT INTO inbounds(remark,port,protocol) VALUES('gone',9000,'vless')`,
		`DELETE FROM inbounds WHERE id=3`,
		`INSERT INTO clients(inbound_id,email,uuid,sub_id,up,down) VALUES(1,'x','u1','s1',5,6)`,
		`INSERT INTO clients(inbound_id,email,uuid,sub_id) VALUES(2,'y','u2','s2')`,
	} {
		if _, err := raw.Exec(q); err != nil {
			t.Fatalf("%v: %s", err, q)
		}
	}
	raw.Close()

	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	inbs, _ := st.Inbounds()
	if len(inbs) != 2 || inbs[0].RealityPriv != "PRIV" || inbs[0].Port != 443 || inbs[0].NodeID != 0 || inbs[1].Remark != "b" {
		t.Fatalf("inbounds after migration: %+v", inbs)
	}
	cs, _ := st.Clients("")
	if len(cs) != 2 || cs[0].Up != 5 || cs[0].Down != 6 || cs[0].InboundID != 1 {
		t.Fatalf("clients after migration: %+v", cs)
	}
	// ids that were used before are not handed out again
	n := Inbound{Remark: "n", Port: 9001, Protocol: "vless", Enable: true}
	if err := st.SaveInbound(&n); err != nil || n.ID != 4 {
		t.Fatalf("new inbound id %d (%v), want 4", n.ID, err)
	}
	// same port on another machine is fine, on the same machine it is not
	node := Node{Name: "de", Host: "1.2.3.4", Enable: true}
	if err := st.InsertNode(&node, strings.Repeat("t", 40)); err != nil {
		t.Fatal(err)
	}
	same := Inbound{Remark: "remote", Port: 443, Protocol: "vless", Enable: true, NodeID: node.ID}
	if err := st.SaveInbound(&same); err != nil {
		t.Fatalf("443 on a node while the main server has 443: %v", err)
	}
	dup := Inbound{Remark: "dup", Port: 443, Protocol: "vless", Enable: true, NodeID: node.ID}
	if err := st.SaveInbound(&dup); err == nil || !strings.Contains(err.Error(), "UNIQUE") {
		t.Errorf("443 twice on one node: %v", err)
	}
	dup = Inbound{Remark: "dup", Port: 443, Protocol: "vless", Enable: true}
	if err := st.SaveInbound(&dup); err == nil {
		t.Error("443 twice on the main server was accepted")
	}
	// the clients still follow their inbound when it is deleted with foreign keys on
	if err := st.DeleteInbound(1); err == nil {
		t.Error("an inbound with clients was deleted")
	}
	// opening it again does nothing
	st.Close()
	st2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	if l, _ := st2.Inbounds(); len(l) != 4 {
		t.Errorf("after a second open: %d inbounds", len(l))
	}
}

func TestNodeTokensAndStatsBatches(t *testing.T) {
	st := openT(t)
	tok := strings.Repeat("a", 40)
	n := Node{Name: "de", Country: "DE", Host: "de.example.com", Enable: true}
	if err := st.InsertNode(&n, tok); err != nil {
		t.Fatal(err)
	}
	other := Node{Name: "nl", Host: "nl.example.com", Enable: true}
	_ = st.InsertNode(&other, strings.Repeat("b", 40))
	if got, err := st.NodeByToken(tok); err != nil || got.ID != n.ID {
		t.Fatalf("token lookup: %+v %v", got, err)
	}
	if _, err := st.NodeByToken(strings.Repeat("a", 39) + "b"); err == nil {
		t.Error("a wrong token was accepted")
	}
	if _, err := st.NodeByToken("short"); err == nil {
		t.Error("a short token was accepted")
	}
	if got, _ := st.Node(n.ID); got.StatsSeq != 0 {
		t.Fatal("seq")
	}
	// a replaced token ends the old one, a disabled node is not found
	if err := st.SetNodeToken(n.ID, strings.Repeat("c", 40)); err != nil {
		t.Fatal(err)
	}
	if _, err := st.NodeByToken(tok); err == nil {
		t.Error("the old token still works")
	}
	n.Enable = false
	_ = st.SaveNode(n)
	if got, err := st.NodeByToken(strings.Repeat("c", 40)); err != nil || got.Enable {
		t.Errorf("a disabled node must be found, as disabled: %+v %v", got, err)
	}
	n.Enable = true
	_ = st.SaveNode(n)

	// traffic: only clients on this node's inbounds are credited, each batch exactly once
	in1 := Inbound{Remark: "r", Port: 443, Protocol: "vless", Enable: true, NodeID: n.ID}
	_ = st.SaveInbound(&in1)
	in2 := Inbound{Remark: "other", Port: 444, Protocol: "vless", Enable: true, NodeID: other.ID}
	_ = st.SaveInbound(&in2)
	c1 := Client{InboundID: in1.ID, Email: "mine", UUID: "u", SubID: "s1", Enable: true}
	c2 := Client{InboundID: in2.ID, Email: "theirs", UUID: "u", SubID: "s2", Enable: true}
	_ = st.InsertClient(&c1)
	_ = st.InsertClient(&c2)
	b := map[string][2]int64{"mine": {10, 20}, "theirs": {99, 99}, "ghost": {1, 1}}
	if last, applied, err := st.ApplyNodeStats(n.ID, 1, b); err != nil || !applied || last != 1 {
		t.Fatalf("first batch: %d %v %v", last, applied, err)
	}
	if last, applied, err := st.ApplyNodeStats(n.ID, 1, b); err != nil || applied || last != 1 {
		t.Fatalf("the same batch again (lost answer): %d %v %v", last, applied, err)
	}
	if _, _, err := st.ApplyNodeStats(n.ID, 3, b); err == nil {
		t.Error("a gap in batch numbers was accepted")
	}
	if last, applied, err := st.ApplyNodeStats(n.ID, 2, map[string][2]int64{"mine": {1, 2}}); err != nil || !applied || last != 2 {
		t.Fatalf("second batch: %d %v %v", last, applied, err)
	}
	m, _ := st.Client(c1.ID)
	o, _ := st.Client(c2.ID)
	if m.Up != 11 || m.Down != 22 {
		t.Errorf("mine: %d/%d, want 11/22 (each batch once)", m.Up, m.Down)
	}
	if o.Up != 0 || o.Down != 0 {
		t.Errorf("another node's client was credited: %d/%d", o.Up, o.Down)
	}
	// a node that still has inbounds cannot be deleted
	if err := st.DeleteNode(n.ID); err == nil {
		t.Error("deleted a node that has inbounds")
	}
	l, _ := st.NodeList()
	if len(l) != 2 || l[0].Inbounds != 1 || l[0].Clients != 1 {
		t.Errorf("list: %+v", l)
	}
}

func TestReplaceNodeStateKeepsIDs(t *testing.T) {
	st := openT(t)
	inb := []Inbound{{ID: 7, Remark: "r", Port: 443, Protocol: "vless", Network: "tcp", Security: "reality", Fingerprint: "chrome", Enable: true, NodeID: 3, RealityPriv: "p", RealityPub: "q", RealityDest: "a:443", RealitySNI: "a", RealitySID: "ab"}}
	cl := []Client{{ID: 11, InboundID: 7, Email: "e1", UUID: "u1"}, {ID: 12, InboundID: 7, Email: "e2", UUID: "u2"}}
	for k := 0; k < 2; k++ { // twice: the second call replaces, not appends
		if err := st.ReplaceNodeState(inb, cl); err != nil {
			t.Fatal(err)
		}
	}
	gi, _ := st.Inbounds()
	gc, _ := st.Clients("")
	if len(gi) != 1 || gi[0].ID != 7 || gi[0].NodeID != 0 || gi[0].RealityPriv != "p" || len(gc) != 2 || gc[1].ID != 12 || !gc[0].Enable {
		t.Fatalf("state: %+v %+v", gi, gc)
	}
	if err := st.ReplaceNodeState(nil, nil); err != nil {
		t.Fatal(err)
	}
	if gi, _ = st.Inbounds(); len(gi) != 0 {
		t.Error("an empty state must clear everything")
	}
}
