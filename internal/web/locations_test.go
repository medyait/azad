package web

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http/cookiejar"
	"strings"
	"testing"
	"time"

	"azad/internal/store"
	"azad/internal/xray"
)

func (e *env) planWith(name string, gb int64, ids []int64) store.Plan {
	e.t.Helper()
	c, b, _ := e.do("POST", "/secret/api/plans", map[string]any{"name": name, "totalGb": gb, "days": 30, "price": 1000, "active": true, "inboundIds": ids})
	mustCode(e.t, 200, c, b)
	var p store.Plan
	_ = json.Unmarshal(b, &p)
	return p
}

func (e *env) order(tg int64, p store.Plan, clientID int64) int64 {
	e.t.Helper()
	o := store.Order{TgUserID: tg, TgUsername: "u", PlanID: p.ID, PlanName: p.Name, Amount: 1000, Status: "review", ClientID: clientID}
	if err := e.st.InsertOrder(&o); err != nil {
		e.t.Fatal(err)
	}
	return o.ID
}

func (e *env) group(tg int64) []store.Client {
	e.t.Helper()
	cs, err := e.st.Clients("tg_user_id=?", tg)
	if err != nil {
		e.t.Fatal(err)
	}
	return cs
}

func TestPlanLocationsShareOneQuota(t *testing.T) {
	e := newEnv(t)
	e.login()
	var told []string
	e.svc.Notify = func(chat int64, text string) { told = append(told, text) }
	n := e.makeNode("Berlin", "de", "203.0.113.7")
	_, a := e.makeInbound(map[string]any{"remark": "A-local", "port": 20601, "protocol": "vmess", "network": "ws", "security": "none", "path": "/a", "enable": true})
	_, b := e.makeInbound(map[string]any{"remark": "B-berlin", "port": 20602, "protocol": "vmess", "network": "ws", "security": "none", "path": "/b", "nodeId": n.Node.ID, "enable": true})
	if a.ID == 0 || b.ID == 0 {
		t.Fatal("inbounds were not created")
	}

	// a plan cannot name a location that does not exist
	if c, _, _ := e.do("POST", "/secret/api/plans", map[string]any{"name": "bad", "totalGb": 1, "days": 1, "price": 1, "active": true, "inboundIds": []int64{a.ID, 9999}}); c != 400 {
		t.Errorf("plan with an unknown location: %d, want 400", c)
	}
	p := e.planWith("10GB x2", 10, []int64{a.ID, b.ID, a.ID})
	if len(p.InboundIDs) != 2 {
		t.Fatalf("duplicate location kept: %v", p.InboundIDs)
	}
	if got, _ := e.st.Plan(p.ID); len(got.InboundIDs) != 2 || got.InboundIDs[0] != a.ID || got.InboundIDs[1] != b.ID {
		t.Fatalf("plan locations not stored in order: %v", got.InboundIDs)
	}

	// ---- buying: one client per location, one subscription, one quota
	oid := e.order(901, p, 0)
	if c, body, _ := e.do("POST", fmt.Sprintf("/secret/api/orders/%d/approve", oid), nil); c != 200 {
		t.Fatalf("approve: %d %s", c, body)
	}
	cs := e.group(901)
	if len(cs) != 2 {
		t.Fatalf("want 2 clients, got %d", len(cs))
	}
	if cs[0].SubID == "" || cs[0].SubID != cs[1].SubID || cs[0].Email == cs[1].Email || cs[0].UUID == cs[1].UUID {
		t.Errorf("rows must share the subscription id and nothing else: %+v", cs)
	}
	if !cs[0].Shared || !cs[1].Shared || cs[0].GroupSize != 2 || !cs[0].Lead || cs[1].Lead {
		t.Errorf("group flags: %+v", cs)
	}
	if cs[0].InboundID != a.ID || cs[1].InboundID != b.ID || cs[0].TotalBytes != 10<<30 || cs[1].TotalBytes != 10<<30 || cs[0].Expiry != cs[1].Expiry {
		t.Errorf("rows: %+v", cs)
	}
	if o, _ := e.st.Order(oid); o.Status != "delivered" || o.ClientID != cs[0].ID {
		t.Errorf("the order points at the lead row: %+v", o)
	}
	if len(told) != 1 || !strings.Contains(told[0], "مشترک بین 2") {
		t.Errorf("one delivery message that says the quota is shared: %q", told)
	}

	// ---- the subscription lists both places and shows the quota once
	e.cl.Jar, _ = cookiejar.New(nil)
	sc, sh, sbody := e.subHeaders("/sub/"+cs[0].SubID, "v2rayNG/1.9")
	if sc != 200 {
		t.Fatalf("subscription: %d", sc)
	}
	raw, _ := base64.StdEncoding.DecodeString(sbody)
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	hosts := map[string]bool{}
	for _, l := range lines {
		j, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(l, "vmess://"))
		var m struct{ Add string }
		if err != nil || json.Unmarshal(j, &m) != nil {
			t.Fatalf("not a vmess link: %q", l)
		}
		hosts[m.Add] = true
	}
	if len(lines) != 2 || len(hosts) != 2 || !hosts["203.0.113.7"] {
		t.Errorf("one link per location, the second on the node's address: %v", hosts)
	}
	if ui := sh["Subscription-Userinfo"]; len(ui) != 1 || !strings.Contains(ui[0], fmt.Sprintf("total=%d;", int64(10)<<30)) {
		t.Errorf("quota must be 10 GB once, not per location: %v", ui)
	}
	e.login()

	// ---- the traffic of the places adds up: 6 + 5 GB is over a 10 GB quota although neither row is
	_ = e.st.AddUsage(cs[0].Email, 3<<30, 3<<30)
	_ = e.st.AddUsage(cs[1].Email, 2<<30, 3<<30)
	now := time.Now().Unix()
	for _, c := range e.group(901) {
		if c.GroupUsed != 11<<30 || c.Used() != 11<<30 || xray.Eligible(c, now) {
			t.Errorf("row %d: used %d, eligible %v; the group is over its quota", c.ID, c.Used(), xray.Eligible(c, now))
		}
	}
	if c, _, sb := e.subHeaders("/sub/"+cs[0].SubID, "v2rayNG/1.9"); c != 200 {
		t.Errorf("an over-quota subscription still answers: %d", c)
	} else if raw, _ := base64.StdEncoding.DecodeString(sb); strings.TrimSpace(string(raw)) != "" {
		t.Errorf("an over-quota customer must not be offered links: %q", raw)
	}

	// ---- raising the quota on one row raises it everywhere and brings both back
	lead := e.group(901)[0]
	lead.TotalBytes = 50 << 30
	if c, body, _ := e.do("PUT", fmt.Sprintf("/secret/api/clients/%d", lead.ID), lead); c != 200 {
		t.Fatalf("edit: %d %s", c, body)
	}
	for _, c := range e.group(901) {
		if c.TotalBytes != 50<<30 || !xray.Eligible(c, now) {
			t.Errorf("row %d after the edit: total %d eligible %v", c.ID, c.TotalBytes, xray.Eligible(c, now))
		}
	}
	// switching one row off switches the customer off
	second := e.group(901)[1]
	second.Enable = false
	if c, body, _ := e.do("PUT", fmt.Sprintf("/secret/api/clients/%d", second.ID), second); c != 200 {
		t.Fatalf("disable: %d %s", c, body)
	}
	for _, c := range e.group(901) {
		if c.Enable {
			t.Errorf("row %d is still on", c.ID)
		}
	}
	second.Enable = true
	_, _, _ = e.do("PUT", fmt.Sprintf("/secret/api/clients/%d", second.ID), second)

	// ---- reset zeroes every location
	if c, body, _ := e.do("POST", fmt.Sprintf("/secret/api/clients/%d/reset", second.ID), nil); c != 200 {
		t.Fatalf("reset: %d %s", c, body)
	}
	for _, c := range e.group(901) {
		if c.Up != 0 || c.Down != 0 || c.GroupUsed != 0 {
			t.Errorf("row %d after reset: %+v", c.ID, c)
		}
	}

	// ---- renewal covers all rows of the customer, and revives them
	for _, c := range e.group(901) {
		c.Up, c.Down, c.Enable = 6<<30, 6<<30, false
		_ = e.st.SaveClient(c)
	}
	told = nil
	rid := e.order(901, e.planWith("20GB x2", 20, []int64{a.ID}), lead.ID) // the plan's own locations are not used when renewing
	if c, body, _ := e.do("POST", fmt.Sprintf("/secret/api/orders/%d/approve", rid), nil); c != 200 {
		t.Fatalf("renew: %d %s", c, body)
	}
	rows := e.group(901)
	if len(rows) != 2 {
		t.Fatalf("a renewal must not add or drop rows: %d", len(rows))
	}
	for _, c := range rows {
		if c.Up != 0 || c.Down != 0 || !c.Enable || c.TotalBytes != 20<<30 || !xray.Eligible(c, now) {
			t.Errorf("row %d after renewal: %+v", c.ID, c)
		}
	}

	// ---- deleting a location keeps the customer; the quota stays shared (of the rows left)
	if c, _, _ := e.do("DELETE", fmt.Sprintf("/secret/api/clients/%d", rows[1].ID), nil); c != 200 {
		t.Fatalf("delete: %d", c)
	}
	if left := e.group(901); len(left) != 1 || left[0].GroupSize != 1 || !left[0].Lead {
		t.Errorf("after deleting a location: %+v", left)
	}
}

func TestPlanLocationsAreAllOrNothing(t *testing.T) {
	e := newEnv(t)
	e.login()
	_, a := e.makeInbound(map[string]any{"remark": "A", "port": 20611, "protocol": "vmess", "network": "ws", "security": "none", "path": "/a", "enable": true})
	_, b := e.makeInbound(map[string]any{"remark": "B", "port": 20612, "protocol": "vmess", "network": "ws", "security": "none", "path": "/b", "enable": true})
	p := e.planWith("two", 5, []int64{a.ID, b.ID})
	// switch the second location off: the plan must not sell a half service
	b.Enable = false
	if c, body, _ := e.do("PUT", fmt.Sprintf("/secret/api/inbounds/%d", b.ID), b); c != 200 {
		t.Fatalf("switch off: %d %s", c, body)
	}
	oid := e.order(902, p, 0)
	if c, _, _ := e.do("POST", fmt.Sprintf("/secret/api/orders/%d/approve", oid), nil); c == 200 {
		t.Error("an order for a plan with a switched-off location was approved")
	}
	if got := e.group(902); len(got) != 0 {
		t.Errorf("no client may be left behind: %+v", got)
	}
	if o, _ := e.st.Order(oid); o.Status != "review" {
		t.Errorf("the order goes back to review so it can be approved after the fix: %q", o.Status)
	}
	// once it is back on, the same order goes through
	b.Enable = true
	_, _, _ = e.do("PUT", fmt.Sprintf("/secret/api/inbounds/%d", b.ID), b)
	if c, body, _ := e.do("POST", fmt.Sprintf("/secret/api/orders/%d/approve", oid), nil); c != 200 {
		t.Fatalf("approve after fix: %d %s", c, body)
	}
	if got := e.group(902); len(got) != 2 {
		t.Errorf("after the fix: %d clients", len(got))
	}
}

func TestOldPlansAndHandMadeClientsKeepSeparateQuotas(t *testing.T) {
	e := newEnv(t)
	e.login()
	_, a := e.makeInbound(map[string]any{"remark": "A", "port": 20621, "protocol": "vmess", "network": "ws", "security": "none", "path": "/a", "enable": true})
	_, b := e.makeInbound(map[string]any{"remark": "B", "port": 20622, "protocol": "vmess", "network": "ws", "security": "none", "path": "/b", "enable": true})
	// two rows with one subscription id made by hand, as in 2.1/2.2: two quotas
	c1 := e.makeClient(a.ID, "h1")
	c, body, _ := e.do("POST", "/secret/api/clients", map[string]any{"inboundId": b.ID, "email": "h2", "enable": true, "subId": c1.SubID, "totalBytes": 1 << 30})
	mustCode(t, 200, c, body)
	_ = e.st.AddUsage("h2", 1<<30, 1<<30)
	now := time.Now().Unix()
	rows, _ := e.st.Clients("sub_id=?", c1.SubID)
	if len(rows) != 2 {
		t.Fatalf("rows: %d", len(rows))
	}
	for _, r := range rows {
		if r.Shared || r.GroupSize != 1 || !r.Lead || r.GroupUsed != 0 {
			t.Errorf("hand-made rows must not be shared: %+v", r)
		}
		if r.Email == "h1" && !xray.Eligible(r, now) {
			t.Error("h1 has no limit and no usage, but is off because of h2's traffic")
		}
		if r.Email == "h2" && xray.Eligible(r, now) {
			t.Error("h2 used more than its own quota but is still on")
		}
	}
	// a plan with no locations still sells one client on the default inbound
	p := e.planWith("plain", 5, nil)
	oid := e.order(903, p, 0)
	if c, body, _ := e.do("POST", fmt.Sprintf("/secret/api/orders/%d/approve", oid), nil); c != 200 {
		t.Fatalf("approve: %d %s", c, body)
	}
	if got := e.group(903); len(got) != 1 || got[0].Shared || got[0].GroupSize != 1 {
		t.Errorf("a plan without locations: %+v", got)
	}
}
