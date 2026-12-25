package node

import (
	"testing"
	"time"
)

// A flag only changes the links the panel writes. If it travelled to the node, choosing one would restart the
// node's core and cut its users off.
func TestAFlagIsNotSentToTheNode(t *testing.T) {
	st, n, _, _ := panel(t)
	before, err := Build(st, n, time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	inbs, _ := st.Inbounds()
	inbs[0].Country = "FI"
	if err := st.SaveInbound(&inbs[0]); err != nil {
		t.Fatal(err)
	}
	after, err := Build(st, n, time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Inbounds) != 1 || after.Inbounds[0].Country != "" || before.Hash() != after.Hash() {
		t.Fatalf("%+v", after.Inbounds)
	}
}
