package web

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"azad/internal/node"
	"azad/internal/service"
	"azad/internal/store"
	"azad/internal/xray"
)

func (e *env) inb(name string, port int, nodeID int64) store.Inbound {
	e.t.Helper()
	c, i := e.makeInbound(map[string]any{"remark": name, "port": port, "protocol": "vmess", "network": "ws", "security": "none", "path": "/" + name, "enable": true, "nodeId": nodeID})
	if c != 200 || i.ID == 0 {
		e.t.Fatalf("inbound %s: %d", name, c)
	}
	return i
}

func (e *env) rows(subID string) []store.Client {
	e.t.Helper()
	cs, err := e.st.Clients("sub_id=?", subID)
	if err != nil {
		e.t.Fatal(err)
	}
	return cs
}

func where(cs []store.Client) string {
	var out []string
	for _, c := range cs {
		out = append(out, fmt.Sprint(c.InboundID))
	}
	return strings.Join(out, ",")
}

func (e *env) subLines(subID string) []string {
	e.t.Helper()
	code, _, body := e.subHeaders("/sub/"+subID, "v2rayNG")
	if code != 200 {
		e.t.Fatalf("sub: %d", code)
	}
	raw, _ := base64.StdEncoding.DecodeString(body)
	return strings.Fields(string(raw))
}

// running asks the live core which users it has, on every inbound this server runs.
func (e *env) running(email string) bool {
	e.t.Helper()
	inbs, err := e.st.Inbounds()
	if err != nil {
		e.t.Fatal(err)
	}
	for _, i := range inbs {
		if i.NodeID != 0 || !i.Enable {
			continue
		}
		out, err := exec.Command(os.Getenv("XRAY_TEST_BIN"), "api", "inbounduser", "--server="+e.app.X.APIAddr, "-tag="+xray.Tag(i.ID)).CombinedOutput()
		if err != nil {
			e.t.Fatalf("asking the core: %v: %s", err, out)
		}
		if strings.Contains(string(out), `"`+email+`"`) {
			return true
		}
	}
	return false
}

func TestOwnerChoosesTheLocationsOfAUser(t *testing.T) {
	e := newEnv(t)
	e.login()
	n := e.makeNode("Berlin", "de", "203.0.113.7")
	a, b, far := e.inb("aa", 20701, 0), e.inb("bb", 20702, 0), e.inb("cc", 20703, n.Node.ID)

	// created on three locations at once: one link, one quota
	code, body, _ := e.do("POST", "/secret/api/clients", map[string]any{"inboundId": a.ID, "inboundIds": []int64{a.ID, far.ID}, "email": "ali", "totalBytes": 1 << 30, "enable": true})
	mustCode(t, 200, code, body)
	var ali store.Client
	_ = json.Unmarshal(body, &ali)
	if got := e.rows(ali.SubID); where(got) != fmt.Sprintf("%d,%d", a.ID, far.ID) || got[1].TotalBytes != 1<<30 {
		t.Fatalf("%+v", got)
	}
	if l := e.subLines(ali.SubID); len(l) != 2 {
		t.Fatalf("links: %v", l)
	}
	if c, _, _ := e.do("POST", "/secret/api/clients", map[string]any{"inboundId": a.ID, "inboundIds": []int64{a.ID, 999}, "email": "bad", "enable": true}); c != 400 {
		t.Fatalf("an unknown location: %d", c)
	}
	if all, _ := e.st.Clients(""); len(all) != 2 {
		t.Fatalf("a refused create left rows behind: %d", len(all))
	}

	// an edit of the quota reaches every location; the edit form cannot move anybody
	ali.InboundID, ali.TotalBytes = b.ID, 2<<30
	code, body, _ = e.do("PUT", fmt.Sprintf("/secret/api/clients/%d", ali.ID), ali)
	mustCode(t, 200, code, body)
	if got := e.rows(ali.SubID); where(got) != fmt.Sprintf("%d,%d", a.ID, far.ID) || got[0].TotalBytes != 2<<30 || got[1].TotalBytes != 2<<30 {
		t.Fatalf("%+v", got)
	}

	code, body, _ = e.do("POST", fmt.Sprintf("/secret/api/clients/%d/locations", ali.ID), map[string]any{"inboundIds": []int64{b.ID}})
	mustCode(t, 200, code, body)
	got := e.rows(ali.SubID)
	if len(got) != 1 || got[0].ID != ali.ID || got[0].InboundID != b.ID || !e.running("ali") {
		t.Fatalf("%+v", got)
	}
	if c, _, _ := e.do("POST", fmt.Sprintf("/secret/api/clients/%d/locations", ali.ID), map[string]any{}); c != 400 {
		t.Fatalf("a body without the list must not mean 'none': %d", c)
	}
	code, body, _ = e.do("POST", fmt.Sprintf("/secret/api/clients/%d/locations", ali.ID), map[string]any{"inboundIds": []int64{}})
	mustCode(t, 200, code, body)
	if e.running("ali") || len(e.subLines(ali.SubID)) != 0 {
		t.Fatal("a user on no location can still connect")
	}
	code, body, _ = e.do("GET", fmt.Sprintf("/secret/api/clients/%d/links", ali.ID), nil)
	mustCode(t, 200, code, body)

	// many at once, from the inbound's side
	bo := e.makeClient(a.ID, "bo")
	code, body, _ = e.do("POST", fmt.Sprintf("/secret/api/inbounds/%d/users", b.ID), map[string]any{"add": []int64{ali.ID, bo.ID}})
	mustCode(t, 200, code, body)
	if where(e.rows(ali.SubID)) != fmt.Sprint(b.ID) || where(e.rows(bo.SubID)) != fmt.Sprintf("%d,%d", a.ID, b.ID) || !e.running("ali") || !e.running("bo-2") {
		t.Fatalf("%+v %+v", e.rows(ali.SubID), e.rows(bo.SubID))
	}

	// deleting one row takes that location away; all=1 deletes the user
	code, body, _ = e.do("DELETE", fmt.Sprintf("/secret/api/clients/%d", e.rows(bo.SubID)[1].ID), nil)
	mustCode(t, 200, code, body)
	if where(e.rows(bo.SubID)) != fmt.Sprint(a.ID) || e.running("bo-2") {
		t.Fatalf("%+v", e.rows(bo.SubID))
	}
	e.do("POST", fmt.Sprintf("/secret/api/clients/%d/locations", bo.ID), map[string]any{"inboundIds": []int64{a.ID, b.ID}})
	code, body, _ = e.do("DELETE", fmt.Sprintf("/secret/api/clients/%d?all=1", bo.ID), nil)
	mustCode(t, 200, code, body)
	if len(e.rows(bo.SubID)) != 0 || e.running("bo") || e.running("bo-2") {
		t.Fatalf("%+v", e.rows(bo.SubID))
	}
}

func TestDeletingAnInboundOrANodeKeepsEveryUser(t *testing.T) {
	e := newEnv(t)
	e.login()
	n := e.makeNode("Berlin", "de", "203.0.113.7")
	a, b, far := e.inb("aa", 20711, 0), e.inb("bb", 20712, 0), e.inb("cc", 20713, n.Node.ID)
	ali, bo := e.makeClient(a.ID, "ali"), e.makeClient(far.ID, "bo")
	p := e.planWith("on-a", 5, []int64{a.ID})

	code, body, _ := e.do("GET", fmt.Sprintf("/secret/api/inbounds/%d/impact", a.ID), nil)
	mustCode(t, 200, code, body)
	if !strings.Contains(string(body), `"users":1`) || !strings.Contains(string(body), `"alone":1`) || !strings.Contains(string(body), "on-a") {
		t.Fatalf("impact: %s", body)
	}
	// without saying what happens to the users nothing is deleted
	for _, path := range []string{fmt.Sprintf("inbounds/%d", a.ID), fmt.Sprintf("nodes/%d", n.Node.ID), fmt.Sprintf("inbounds/%d?users=drop", a.ID), fmt.Sprintf("inbounds/%d?users=move", a.ID)} {
		if c, _, _ := e.do("DELETE", "/secret/api/"+path, nil); c < 400 {
			t.Fatalf("DELETE %s: %d", path, c)
		}
	}
	code, body, _ = e.do("DELETE", fmt.Sprintf("/secret/api/inbounds/%d?users=keep", a.ID), nil)
	mustCode(t, 200, code, body)
	if got := e.rows(ali.SubID); len(got) != 1 || got[0].InboundID != 0 || e.running("ali") {
		t.Fatalf("%+v", got)
	}
	// the plan that sold the deleted inbound is not sold any more, and is not silently changed
	if got, _ := e.st.Plan(p.ID); len(got.InboundIDs) != 1 || e.svc.Sellable(got) {
		t.Fatalf("%+v", got)
	}
	// a node goes with its inbounds; its users move where the owner says
	dir := node.WarpDir(e.st, n.Node.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	code, body, _ = e.do("DELETE", fmt.Sprintf("/secret/api/nodes/%d?users=move&to=%d", n.Node.ID, b.ID), nil)
	mustCode(t, 200, code, body)
	if got := e.rows(bo.SubID); len(got) != 1 || got[0].InboundID != b.ID || !e.running("bo") {
		t.Fatalf("%+v", got)
	}
	if _, err := e.st.Node(n.Node.ID); err == nil {
		t.Fatal("the node is still there")
	}
	if _, err := e.st.Inbound(far.ID); err == nil {
		t.Fatal("its inbound is still there")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("the node's WARP key is still on disk")
	}
}

// Nobody is asked for money for a service that is on no server: not the customer, not a seller's wallet.
func TestNoMoneyForAUserOnNoLocation(t *testing.T) {
	e := newEnv(t)
	e.login()
	a := e.inb("aa", 20741, 0)
	one := e.planWith("one", 5, []int64{a.ID})
	oid := e.order(79, one, 0)
	code, body, _ := e.do("POST", fmt.Sprintf("/secret/api/orders/%d/approve", oid), nil)
	mustCode(t, 200, code, body)
	c := e.group(79)[0]
	v := store.Seller{Name: "shop", TgUserID: 555, Enable: true}
	if err := e.st.InsertSeller(&v); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.DB.Exec("UPDATE clients SET seller_id=? WHERE id=?", v.ID, c.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.st.Give(v.ID, 100<<30, ""); err != nil {
		t.Fatal(err)
	}
	code, body, _ = e.do("DELETE", fmt.Sprintf("/secret/api/inbounds/%d?users=keep", a.ID), nil)
	mustCode(t, 200, code, body)
	c, _ = e.st.Client(c.ID)
	if _, err := e.svc.SellerCharge(v.ID, c.ID, 10); !errors.Is(err, service.ErrNoLocation) {
		t.Fatalf("seller charge: %v", err)
	}
	b := e.inb("bb", 20742, 0) // there is something to sell again, but not to this user yet
	two := e.planWith("two", 5, []int64{b.ID})
	if len(e.svc.PlansFor([]store.Plan{two}, c)) != 0 {
		t.Fatal("a renewal is offered for nothing")
	}
	if _, _, err := e.svc.CreateOrder(79, "u", two.ID, c.ID); err == nil {
		t.Fatal("a renewal order was taken for nothing")
	}
	code, body, _ = e.do("GET", "/sub/"+c.SubID, nil)
	req, _ := http.NewRequest("GET", e.srv.URL+"/sub/"+c.SubID, nil)
	req.Header.Set("Accept", "text/html")
	req.Header.Set("User-Agent", "Mozilla/5.0")
	res, err := e.cl.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if !strings.Contains(string(page), "فعلاً سروری ندارد") {
		t.Fatalf("the page does not say why it cannot connect: %d", res.StatusCode)
	}
	code, body, _ = e.do("POST", fmt.Sprintf("/secret/api/clients/%d/locations", c.ID), map[string]any{"inboundIds": []int64{b.ID}})
	mustCode(t, 200, code, body)
	c, _ = e.st.Client(c.ID)
	if _, err := e.svc.SellerCharge(v.ID, c.ID, 10); err != nil {
		t.Fatalf("after getting a location: %v", err)
	}
}

func TestAddedLocationsDoNotMakeARenewalDearer(t *testing.T) {
	e := newEnv(t)
	e.login()
	a, b := e.inb("aa", 20721, 0), e.inb("bb", 20722, 0)
	one := e.planWith("one", 5, []int64{a.ID})
	oid := e.order(77, one, 0)
	code, body, _ := e.do("POST", fmt.Sprintf("/secret/api/orders/%d/approve", oid), nil)
	mustCode(t, 200, code, body)
	c := e.group(77)[0]
	code, body, _ = e.do("POST", fmt.Sprintf("/secret/api/clients/%d/locations", c.ID), map[string]any{"inboundIds": []int64{a.ID, b.ID}})
	mustCode(t, 200, code, body)
	c, _ = e.st.Client(c.ID)
	if len(e.svc.PlansFor([]store.Plan{one}, c)) != 1 {
		t.Fatal("the owner's gift blocks the renewal")
	}
	if _, _, err := e.svc.CreateOrder(77, "u", one.ID, c.ID); err != nil {
		t.Fatal(err)
	}
	ren := e.order(77, one, c.ID)
	code, body, _ = e.do("POST", fmt.Sprintf("/secret/api/orders/%d/approve", ren), nil)
	mustCode(t, 200, code, body)
	for _, r := range e.group(77) {
		if r.TotalBytes != 5<<30 || r.Expiry == 0 {
			t.Fatalf("a location was not renewed: %+v", r)
		}
	}
	// a customer who paid for two cannot renew them with a plan for one
	two := e.planWith("two", 5, []int64{a.ID, b.ID})
	oid = e.order(78, two, 0)
	code, body, _ = e.do("POST", fmt.Sprintf("/secret/api/orders/%d/approve", oid), nil)
	mustCode(t, 200, code, body)
	c = e.group(78)[0]
	if len(e.svc.PlansFor([]store.Plan{one}, c)) != 0 {
		t.Fatal("two bought locations renewed at the price of one")
	}
}

// fakeWgcf puts a stand-in for wgcf first in PATH: it registers an account and writes a profile.
func fakeWgcf(t *testing.T) {
	t.Helper()
	bin := t.TempDir()
	script := `#!/bin/sh
case "$1" in
register) printf "access_token = 'x'\ndevice_id = 'd'\nclient_id = 'AQID'\nprivate_key = 'k'\n" > wgcf-account.toml ;;
generate) n=$(basename "$PWD")
printf '[Interface]\nPrivateKey = yAnz5TF+lXXJte14tji3zlMNq+hd2rYUIgJBgB3fBmk=\nAddress = 172.16.0.2/32\nMTU = 1280\n[Peer]\nPublicKey = bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=\nAllowedIPs = 0.0.0.0/0\nEndpoint = 127.0.0.1:2408\n' > wgcf-profile.conf ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "wgcf"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestWarpForANodeAndALeftOverSelection(t *testing.T) {
	fakeWgcf(t)
	e := newEnv(t)
	e.login()
	n := e.makeNode("Berlin", "de", "203.0.113.7")
	far := e.inb("cc", 20733, n.Node.ID)

	// the number of an inbound deleted by an earlier version is still stored
	if err := e.st.SetSetting("warp_inbound_ids", "555"); err != nil {
		t.Fatal(err)
	}
	code, body, _ := e.do("GET", "/secret/api/warp", nil)
	mustCode(t, 200, code, body)
	if !strings.Contains(string(body), `"routes":{}`) {
		t.Fatalf("a deleted inbound is still shown as ticked: %s", body)
	}
	code, body, _ = e.do("POST", "/secret/api/warp/routes", map[string]any{"ids": []int64{555, far.ID}})
	mustCode(t, 200, code, body)
	if got := e.st.Setting("warp_inbound_ids"); got != fmt.Sprint(far.ID) {
		t.Fatalf("saved %q", got)
	}
	// only a node's inbound is ticked: this server needs no account of its own, the node gets one
	code, body, _ = e.do("POST", "/secret/api/warp/xray", map[string]any{"enabled": true})
	mustCode(t, 200, code, body)
	if !strings.Contains(string(body), `"nodeErrors":[]`) {
		t.Fatalf("%s", body)
	}
	if _, err := os.Stat(filepath.Join(node.WarpDir(e.st, n.Node.ID), "wgcf-profile.conf")); err != nil {
		t.Fatal(err)
	}
	st, err := node.Build(e.st, n.Node, 0)
	if err != nil || st.Warp == nil || len(st.Warp.Inbounds) != 1 || !strings.Contains(st.Warp.Profile, "# reserved = 1, 2, 3") {
		t.Fatalf("%v %+v", err, st.Warp)
	}
	code, body, _ = e.do("GET", "/secret/api/warp", nil)
	mustCode(t, 200, code, body)
	if !strings.Contains(string(body), `"account":true`) || strings.Contains(string(body), "PrivateKey =") || strings.Contains(string(body), "yAnz5TF") {
		t.Fatalf("%s", body)
	}
	code, body, _ = e.do("DELETE", "/secret/api/warp", nil)
	mustCode(t, 200, code, body)
	if _, err := os.Stat(node.WarpDir(e.st, n.Node.ID)); !os.IsNotExist(err) {
		t.Fatal("deleting the WARP account left the node's key")
	}
}
