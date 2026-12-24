package web

import (
	"testing"

	"azad/internal/service"
)

// A drained node keeps its customers and takes no new ones; what was ordered before is still delivered.
func TestDrainedNodeSellsNothingNew(t *testing.T) {
	e := newEnv(t)
	e.login()
	n := e.makeNode("Berlin", "DE", "203.0.113.7")
	_, far := e.makeInbound(map[string]any{"remark": "far", "port": 22601, "protocol": "vmess", "network": "ws", "security": "none", "path": "/x", "nodeId": n.Node.ID, "enable": true})
	_, near := e.makeInbound(map[string]any{"remark": "near", "port": 22602, "protocol": "vmess", "network": "ws", "security": "none", "path": "/y", "enable": true})
	onNode := e.planWith("node-only", 10, []int64{far.ID})
	if _, err := e.svc.ApproveOrder(e.order(5555, onNode, 0)); err != nil {
		t.Fatal(err)
	}
	old := e.group(5555)[0]
	paid := e.order(6666, onNode, 0) // ordered and paid before the drain

	drain := func(on bool) {
		t.Helper()
		c, b, _ := e.do("PUT", "/secret/api/nodes/"+itoa(n.Node.ID), map[string]any{"name": "Berlin", "country": "DE", "host": "203.0.113.7", "drain": on})
		mustCode(t, 200, c, b)
	}
	drain(true)
	// an ordinary edit, without the field, leaves the drain as it is
	c, b, _ := e.do("PUT", "/secret/api/nodes/"+itoa(n.Node.ID), map[string]any{"name": "Berlin", "country": "DE", "host": "203.0.113.7"})
	mustCode(t, 200, c, b)
	if got, _ := e.st.Node(n.Node.ID); !got.Drain || !got.Enable {
		t.Fatalf("after the edit: %+v", got)
	}
	all, _ := e.st.Plans(true)
	if len(all) != 1 || len(e.svc.ForSale(all)) != 0 {
		t.Errorf("a plan on a drained node is still offered: %+v", e.svc.ForSale(all))
	}
	if _, _, err := e.svc.CreateOrder(7777, "u", onNode.ID, 0); err != service.ErrPlanGone {
		t.Errorf("a new order on a drained node: %v", err)
	}
	if _, _, err := e.svc.CreateOrder(5555, "u", onNode.ID, old.ID); err != nil {
		t.Errorf("an existing customer cannot renew: %v", err)
	}
	if _, err := e.svc.ApproveOrder(paid); err != nil {
		t.Errorf("an order paid before the drain was not delivered: %v", err)
	}
	if got, _ := e.st.Client(old.ID); !got.Enable {
		t.Error("draining cut off a customer")
	}
	// a plan without a location list goes to another server
	def := e.planWith("default", 10, nil)
	_ = e.st.SetSetting("default_inbound_id", itoa(far.ID))
	if _, err := e.svc.ApproveOrder(e.order(8888, def, 0)); err != nil {
		t.Fatal(err)
	}
	if g := e.group(8888)[0]; g.InboundID != near.ID {
		t.Errorf("a new customer landed on the drained node (inbound %d)", g.InboundID)
	}
	ns, _ := e.st.NodeList()
	if ns[0].Active != 2 || ns[0].LastExpiry == 0 {
		t.Errorf("what is left on the node: %d active, last %d", ns[0].Active, ns[0].LastExpiry)
	}
	// nobody is asked to pay for a plan whose location is switched off (the order would fail at approval)
	drain(false)
	far.Enable = false
	if err := e.st.SaveInbound(&far); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.svc.CreateOrder(9999, "u", onNode.ID, 0); err != service.ErrPlanGone {
		t.Errorf("an order for a switched-off location: %v", err)
	}
	far.Enable = true
	if err := e.st.SaveInbound(&far); err != nil {
		t.Fatal(err)
	}
	if len(e.svc.ForSale(all)) != 1 {
		t.Error("the plan did not come back on sale")
	}
}
