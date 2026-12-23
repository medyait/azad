package web

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"azad/internal/node"
	"azad/internal/store"
)

func eventually(t *testing.T, d time.Duration, what string, f func() bool) {
	t.Helper()
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		if f() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for: %s", what)
}

type nodeMade struct {
	Node  store.Node `json:"node"`
	Token string     `json:"token"`
	Panel string     `json:"panel"`
	// Version is the panel's own release; the install command pins it so a node never gets a different one.
	Version string `json:"version"`
}

func (e *env) makeNode(name, cc, host string) nodeMade {
	e.t.Helper()
	c, b, _ := e.do("POST", "/secret/api/nodes", map[string]any{"name": name, "country": cc, "host": host})
	mustCode(e.t, 200, c, b)
	var m nodeMade
	_ = json.Unmarshal(b, &m)
	return m
}

func (e *env) makeInbound(body map[string]any) (int, store.Inbound) {
	e.t.Helper()
	c, b, _ := e.do("POST", "/secret/api/inbounds", body)
	var i store.Inbound
	_ = json.Unmarshal(b, &i)
	return c, i
}

func (e *env) makeClient(inbound int64, email string) store.Client {
	e.t.Helper()
	c, b, _ := e.do("POST", "/secret/api/clients", map[string]any{"inboundId": inbound, "email": email, "enable": true})
	mustCode(e.t, 200, c, b)
	var cl store.Client
	_ = json.Unmarshal(b, &cl)
	return cl
}

func TestNodeCRUDRulesAndSubscription(t *testing.T) {
	e := newEnv(t)
	e.login()
	if c, _, _ := e.do("POST", "/secret/api/nodes", map[string]any{"name": "x", "host": "a.example.com"}, "X-Requested-With", ""); c != 403 {
		t.Errorf("creating a node without the CSRF header: %d", c)
	}
	for _, bad := range []map[string]any{
		{"name": "", "host": "a.example.com"},
		{"name": "x", "host": "https://a.example.com"},
		{"name": "x", "host": "a.example.com:443"},
		{"name": "x", "host": "a b"},
		{"name": "x", "host": "a.example.com", "country": "GERMANY"},
		{"name": "x", "host": "a.example.com", "country": "d1"},
	} {
		if c := code(e, "POST", "nodes", bad); c != 400 {
			t.Errorf("%v: %d, want 400", bad, c)
		}
	}
	n := e.makeNode("Berlin", "de", "203.0.113.7")
	if n.Node.Country != "DE" || len(n.Token) < 40 || !strings.HasSuffix(n.Panel, "/secret") {
		t.Fatalf("created: %+v", n)
	}
	// the token is shown once: the list never carries it, nor its hash
	_, b, _ := e.do("GET", "/secret/api/nodes", nil)
	if strings.Contains(string(b), n.Token) || strings.Contains(string(b), store.TokenHash(n.Token)) {
		t.Error("the node list leaks the token")
	}

	// inbound rules
	if c, _ := e.makeInbound(map[string]any{"remark": "t", "port": 20560, "protocol": "vless", "network": "ws", "security": "tls", "host": "x.example.com", "nodeId": n.Node.ID}); c != 400 {
		t.Errorf("a TLS inbound on a node: %d, want 400", c)
	}
	if c, _ := e.makeInbound(map[string]any{"remark": "t", "port": 10085, "protocol": "vmess", "network": "ws", "security": "none", "nodeId": n.Node.ID}); c != 400 {
		t.Errorf("port 10085 on a node: %d, want 400", c)
	}
	if c, _ := e.makeInbound(map[string]any{"remark": "t", "port": 20560, "protocol": "vmess", "network": "ws", "security": "none", "nodeId": 999}); c != 400 {
		t.Errorf("an unknown node: %d, want 400", c)
	}
	c, in := e.makeInbound(map[string]any{"remark": "B", "port": 20551, "protocol": "vmess", "network": "ws", "security": "none", "path": "/x", "nodeId": n.Node.ID})
	if c != 200 || in.NodeID != n.Node.ID {
		t.Fatalf("node inbound: %d %+v", c, in)
	}
	if e.svc.X.Running() {
		t.Error("creating an inbound on a node started the core on the panel server")
	}
	if c, _ := e.makeInbound(map[string]any{"remark": "dup", "port": 20551, "protocol": "vmess", "network": "ws", "security": "none", "nodeId": n.Node.ID}); c != 409 {
		t.Errorf("the same port twice on one node: %d, want 409", c)
	}
	// the same port on the panel server itself is fine, it is another machine
	c, local := e.makeInbound(map[string]any{"remark": "L", "port": 20551, "protocol": "vmess", "network": "ws", "security": "none", "path": "/l"})
	if c != 200 || local.NodeID != 0 {
		t.Fatalf("the same port on the main server: %d %+v", c, local)
	}
	// the panel's own core is built from its own inbounds only: the node's inbound is not in it
	cfgb, _ := os.ReadFile(filepath.Join(e.dir, "xray-config.json"))
	if !strings.Contains(string(cfgb), `"in-`+itoa(local.ID)+`"`) || strings.Contains(string(cfgb), `"in-`+itoa(in.ID)+`"`) || strings.Contains(string(cfgb), `"/x"`) {
		t.Errorf("the panel server's own config must hold its inbound and not the node's:\n%s", cfgb)
	}
	// an edit never moves an inbound to another machine
	in.NodeID = 0
	in.Remark = "B2"
	if c, b, _ := e.do("PUT", "/secret/api/inbounds/"+itoa(in.ID), in); c != 200 {
		t.Fatalf("edit: %d %s", c, b)
	}
	if got, _ := e.st.Inbound(in.ID); got.NodeID != n.Node.ID || got.Remark != "B2" {
		t.Errorf("after the edit: %+v", got)
	}
	// hints for a node do not offer the panel's own ports and know port 10085 is taken
	var h struct {
		Reserved []int          `json:"reserved"`
		Ports    map[string]int `json:"ports"`
		TLS      bool           `json:"tls"`
	}
	_, b, _ = e.do("GET", "/secret/api/inbounds/hints?node="+itoa(n.Node.ID), nil)
	_ = json.Unmarshal(b, &h)
	if len(h.Reserved) != 1 || h.Reserved[0] != 10085 || h.Ports["reality"] == 20551 || h.TLS {
		t.Errorf("node hints: %+v", h)
	}

	// clients on a node are made and removed without the panel's own core being involved
	cl := e.makeClient(in.ID, "n1")
	e.makeClient(local.ID, "l1")
	if c := code(e, "DELETE", "clients/"+itoa(cl.ID), nil); c != 200 {
		t.Errorf("delete: %d", c)
	}
	cl = e.makeClient(in.ID, "n2")

	// the subscription carries the node's address and a name that starts with the flag and the node name
	subURL := func(id string) string { return e.srv.URL + "/sub/" + id }
	body := func() string {
		c, b, _ := e.do("GET", strings.TrimPrefix(subURL(cl.SubID), e.srv.URL), nil)
		if c != 200 {
			t.Fatalf("sub: %d %s", c, b)
		}
		raw, err := base64.StdEncoding.DecodeString(string(b))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	link := body()
	if !strings.HasPrefix(link, "vmess://") {
		t.Fatalf("sub: %q", link)
	}
	var vm struct {
		Add, Ps string
		Port    int
	}
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(link, "vmess://"))
	_ = json.Unmarshal(raw, &vm)
	if vm.Add != "203.0.113.7" || vm.Port != 20551 || !strings.HasPrefix(vm.Ps, "🇩🇪 Berlin-") || !strings.HasSuffix(vm.Ps, "-n2") {
		t.Errorf("vmess link: %+v", vm)
	}
	// the direct-link API says the same
	_, b, _ = e.do("GET", "/secret/api/clients/"+itoa(cl.ID)+"/links", nil)
	if !strings.Contains(string(b), "vmess://") {
		t.Errorf("links: %s", b)
	}
	// a switched-off node disappears from subscriptions
	if c, b, _ := e.do("PUT", "/secret/api/nodes/"+itoa(n.Node.ID), map[string]any{"name": "Berlin", "country": "DE", "host": "203.0.113.7", "enable": false}); c != 200 {
		t.Fatalf("disable: %d %s", c, b)
	}
	if got := body(); got != "" {
		t.Errorf("a disabled node is still in the subscription: %q", got)
	}
	// and nothing is sold on it
	if id, err := e.svc.DefaultInboundForTest(); err != nil || id != local.ID {
		t.Errorf("default inbound %d (%v), want the main server's %d", id, err, local.ID)
	}
	// a node that still carries inbounds cannot be deleted; rotating the token ends the old one
	if c := code(e, "DELETE", "nodes/"+itoa(n.Node.ID), nil); c != 409 {
		t.Errorf("deleting a node with inbounds: %d, want 409", c)
	}
	_, b, _ = e.do("POST", "/secret/api/nodes/"+itoa(n.Node.ID)+"/token", nil)
	var rot nodeMade
	_ = json.Unmarshal(b, &rot)
	if rot.Token == "" || rot.Token == n.Token {
		t.Fatalf("rotate: %s", b)
	}
	if got, err := e.st.NodeByToken(n.Token); err == nil {
		t.Errorf("the old token still finds %+v", got)
	}
	if _, err := e.st.NodeByToken(rot.Token); err != nil {
		t.Errorf("the new token: %v", err)
	}
	// every node action is in the audit log
	_, b, _ = e.do("GET", "/secret/api/audit", nil)
	for _, w := range []string{"node.create", "node.update", "node.token"} {
		if !strings.Contains(string(b), w) {
			t.Errorf("audit has no %s", w)
		}
	}
	// team members cannot touch nodes at all
	e.newStaff("cal", []string{"clients", "view", "sni"}, 0)
	cal := e.asUser("cal", "staff-pass-1")
	// a member who may see inbounds gets the short list, without addresses or tokens
	if c, b, _ := cal.do("GET", "/secret/api/nodes/brief", nil); c != 200 || strings.Contains(string(b), "203.0.113.7") || strings.Contains(string(b), "host") || !strings.Contains(string(b), `"name":"Berlin"`) {
		t.Errorf("brief for staff: %d %s", c, b)
	}
	for _, r := range [][2]string{{"GET", "nodes"}, {"POST", "nodes"}, {"PUT", "nodes/1"}, {"DELETE", "nodes/1"}, {"POST", "nodes/1/token"}} {
		if c := code(cal, r[0], r[1], map[string]any{}); c != 403 {
			t.Errorf("staff %s %s: %d, want 403", r[0], r[1], c)
		}
	}
}

// The whole path with real programs: a panel, an agent with its own Xray, and a customer's client sending
// real traffic through the node.
func TestNodeEndToEndWithRealXray(t *testing.T) {
	e := newEnv(t)
	bin := os.Getenv("XRAY_TEST_BIN")
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl not available")
	}
	e.login()
	n := e.makeNode("Berlin", "DE", "127.0.0.1")
	_, in := e.makeInbound(map[string]any{"remark": "B", "port": 20551, "protocol": "vmess", "network": "ws", "security": "none", "path": "/x", "nodeId": n.Node.ID})
	c1 := e.makeClient(in.ID, "n1")

	a, err := node.NewAgent(e.srv.URL+"/secret", n.Token, t.TempDir(), bin, true)
	if err != nil {
		t.Fatal(err)
	}
	a.ReportEvery, a.Wait = 300*time.Millisecond, 3*time.Second
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = a.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done; a.St.Close() })

	eventually(t, 20*time.Second, "the node to come online and run its core", func() bool {
		got, _ := e.st.Node(n.Node.ID)
		return got.Running && got.LastSeen > 0 && got.XrayVer != ""
	})
	if e.svc.X.Running() {
		t.Fatal("the panel's own core must not be running: there are no local inbounds")
	}
	if !a.X.Running() {
		t.Fatal("the agent's core is not running")
	}
	restarts0, _ := a.Counters()
	if restarts0 == 0 {
		t.Error("the first state needs one start")
	}

	// a customer connects through the node with real Xray, exactly as a phone would
	cdir := t.TempDir()
	cfg := `{"inbounds":[{"listen":"127.0.0.1","port":20801,"protocol":"socks","settings":{"udp":false}}],
	"outbounds":[{"protocol":"vmess","settings":{"vnext":[{"address":"127.0.0.1","port":20551,"users":[{"id":"` + c1.UUID + `","security":"auto"}]}]},
	"streamSettings":{"network":"ws","wsSettings":{"path":"/x"}}}]}`
	cp := filepath.Join(cdir, "client.json")
	_ = os.WriteFile(cp, []byte(cfg), 0o600)
	cc := exec.Command(bin, "run", "-c", cp)
	if err := cc.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cc.Process.Kill(); _ = cc.Wait() }()
	time.Sleep(1500 * time.Millisecond)
	fetch := func() {
		// 127.0.0.1 is blocked as a destination by the server's rules, but the bytes of the attempt are the user's traffic
		_ = exec.Command("curl", "-s", "-m", "5", "--socks5-hostname", "127.0.0.1:20801", "http://127.0.0.1:9/").Run()
	}
	fetch()
	var seen int64
	eventually(t, 20*time.Second, "traffic to reach the panel", func() bool {
		cur, _ := e.st.Client(c1.ID)
		seen = cur.Up + cur.Down
		return seen > 0
	})
	// quiet for a few report intervals: nothing is counted twice
	time.Sleep(1500 * time.Millisecond)
	if cur, _ := e.st.Client(c1.ID); cur.Up+cur.Down != seen {
		t.Errorf("usage moved from %d to %d without new traffic", seen, cur.Up+cur.Down)
	}

	// a client bought later is added to the running core, without a restart
	r1, l1 := a.Counters()
	c2 := e.makeClient(in.ID, "n2")
	eventually(t, 10*time.Second, "the new client on the node", func() bool {
		cs, _ := a.St.Clients("")
		return len(cs) == 2
	})
	r2, l2 := a.Counters()
	if r2 != r1 || l2 <= l1 {
		t.Errorf("a new client needed %d restarts and %d live calls, want 0 and >0", r2-r1, l2-l1)
	}
	// a quota that runs out takes the client off the node, again without a restart
	c2.TotalBytes = 1
	c2.Up = 5
	if err := e.st.SaveClient(c2); err != nil {
		t.Fatal(err)
	}
	eventually(t, 10*time.Second, "the over-quota client to leave the node", func() bool {
		cs, _ := a.St.Clients("")
		return len(cs) == 1 && cs[0].Email == "n1"
	})
	if r3, _ := a.Counters(); r3 != r1 {
		t.Errorf("removing a client restarted the node's core (%d -> %d)", r1, r3)
	}
	// changing the inbound itself is a restart on the node, and the customer still gets in
	in.Path = "/x"
	in.RealitySID = ""
	in.Remark = "B-renamed"
	in.Port = 20552
	if c, b, _ := e.do("PUT", "/secret/api/inbounds/"+itoa(in.ID), in); c != 200 {
		t.Fatalf("edit: %d %s", c, b)
	}
	eventually(t, 15*time.Second, "the node to move to the new port", func() bool {
		is, _ := a.St.Inbounds()
		r, _ := a.Counters()
		return len(is) == 1 && is[0].Port == 20552 && r > r1 && a.X.Running()
	})
	// a switched-off node stops serving, and the panel shows it as not online
	if c, b, _ := e.do("PUT", "/secret/api/nodes/"+itoa(n.Node.ID), map[string]any{"name": "Berlin", "country": "DE", "host": "127.0.0.1", "enable": false}); c != 200 {
		t.Fatalf("disable: %d %s", c, b)
	}
	eventually(t, 10*time.Second, "a disabled node to be emptied", func() bool {
		is, _ := a.St.Inbounds()
		return len(is) == 0
	})
	// the panel's list reports health
	_, b, _ := e.do("GET", "/secret/api/nodes", nil)
	if !strings.Contains(string(b), `"xrayVersion":"Xray`) {
		t.Errorf("node list has no core version: %s", b)
	}
}

func TestNodeInstallInfoCarriesThePanelVersion(t *testing.T) {
	e := newEnv(t)
	e.login()
	const want = "test" // newEnv builds the server with Version "test"
	m := e.makeNode("Frankfurt", "DE", "fra.example.com")
	if m.Version != want {
		t.Fatalf("a new node's install info must carry the panel version %q, got %q", want, m.Version)
	}
	c, b, _ := e.do("POST", "/secret/api/nodes/"+itoa(m.Node.ID)+"/token", nil)
	mustCode(t, 200, c, b)
	var again nodeMade
	_ = json.Unmarshal(b, &again)
	if again.Version != want {
		t.Fatalf("a new token must carry the panel version too, got %q", again.Version)
	}
	c, b, _ = e.do("GET", "/secret/api/nodes", nil)
	mustCode(t, 200, c, b)
	var list struct {
		Version string `json:"version"`
	}
	_ = json.Unmarshal(b, &list)
	if list.Version != want {
		t.Fatalf("the node list must carry the panel version, got %q", list.Version)
	}
}
