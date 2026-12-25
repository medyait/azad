// Azad — MedyaIT · designed by Saeed

package store

import (
	"path/filepath"
	"testing"
)

// What the panel says belongs together must still belong together in the node's own database.
func TestNodeStateKeepsOneCustomerTogether(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "n.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	inbs := []Inbound{{ID: 1, Port: 1000, Protocol: "vless", Network: "tcp", Security: "none", Enable: true}}
	cs := []Client{
		{ID: 1, InboundID: 1, Email: "a", UUID: "u1", IPLimit: 1, Shared: true, SubID: "g1"},
		{ID: 2, InboundID: 1, Email: "a-2", UUID: "u2", IPLimit: 1, Shared: true, SubID: "g1"},
		{ID: 3, InboundID: 1, Email: "b", UUID: "u3", IPLimit: 1},
	}
	if err := st.ReplaceNodeState(inbs, cs); err != nil {
		t.Fatal(err)
	}
	got, err := st.Clients("")
	if err != nil || len(got) != 3 {
		t.Fatal(got, err)
	}
	if !got[0].Shared || got[0].SubID != got[1].SubID || got[2].Shared || got[2].SubID == got[0].SubID {
		t.Fatalf("%+v", got)
	}
}
