// Azad — MedyaIT · designed by Saeed

package node

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"azad/internal/store"
)

// A customer with two locations on one node is one customer for the device limit. The node learns which rows
// belong together from a client id; the subscription token never leaves the panel.
func TestNodeRowsOfOneCustomerAreGrouped(t *testing.T) {
	all := []store.Client{
		{ID: 3, Email: "a", SubID: "secret-a", Shared: true, IPLimit: 1},
		{ID: 5, Email: "a-2", SubID: "secret-a", Shared: true, IPLimit: 1},
		{ID: 6, Email: "b", SubID: "secret-b", Shared: true, IPLimit: 1}, // the other row is not on this node
		{ID: 7, Email: "c", SubID: "secret-c", IPLimit: 1},
		{ID: 8, Email: "d", SubID: "secret-d", Shared: true}, // no limit
		{ID: 9, Email: "d-2", SubID: "secret-d", Shared: true},
	}
	var rows []NodeClient
	for _, c := range all {
		rows = append(rows, NodeClient{ID: c.ID, Email: c.Email})
	}
	group(rows, all)
	for k, want := range []int64{3, 3, 0, 0, 0, 0} {
		if rows[k].Group != want {
			t.Fatalf("%s: group %d, want %d", rows[k].Email, rows[k].Group, want)
		}
	}
}

func TestGroupedRowsReachTheNodeState(t *testing.T) {
	st, n, _, _ := panel(t)
	cs, err := st.Clients("")
	if err != nil || len(cs) != 1 {
		t.Fatal(cs, err)
	}
	for k, email := range []string{"two", "two-2"} {
		c := store.Client{InboundID: cs[0].InboundID, Email: email, UUID: "u" + email, SubID: "the-subscription", Enable: true, Shared: true, IPLimit: 1}
		if err := st.InsertClient(&c); err != nil {
			t.Fatal(k, err)
		}
	}
	s, err := Build(st, n, time.Now().Unix())
	if err != nil || len(s.Clients) != 3 {
		t.Fatal(s.Clients, err)
	}
	if s.Clients[0].Group != 0 || s.Clients[1].Group != s.Clients[1].ID || s.Clients[2].Group != s.Clients[1].ID {
		t.Fatalf("%+v", s.Clients)
	}
	if b, _ := json.Marshal(s); strings.Contains(string(b), "the-subscription") {
		t.Fatalf("the subscription token left the panel: %s", b)
	}
}

func TestAgentKeepsTheGroup(t *testing.T) {
	got := nodeRows([]NodeClient{{ID: 1, Email: "a", Limit: 1, Group: 1}, {ID: 2, Email: "a-2", Limit: 1, Group: 1}, {ID: 3, Email: "b", Limit: 1}})
	if !got[0].Shared || got[0].SubID == "" || got[0].SubID != got[1].SubID || got[2].Shared || got[2].SubID != "" {
		t.Fatalf("%+v", got)
	}
}
