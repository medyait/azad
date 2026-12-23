package node

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"azad/internal/limit"
	"azad/internal/store"
	"azad/internal/xray"
)

// A client with a device limit travels with it, and a panel with no limits sends exactly the state it always
// did (so a node's state hash does not change just because the panel was updated).
func TestStateCarriesTheDeviceLimitOnlyWhenThereIsOne(t *testing.T) {
	st, n, _, _ := panel(t)
	s0, err := Build(st, n, time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	b0, _ := json.Marshal(s0)
	if strings.Contains(string(b0), "limit") {
		t.Fatalf("no limit set, but the state mentions one: %s", b0)
	}
	cs, _ := st.Clients("")
	cs[0].IPLimit = 2
	if err := st.SaveClient(cs[0]); err != nil {
		t.Fatal(err)
	}
	s1, _ := Build(st, n, time.Now().Unix())
	if len(s1.Clients) != 1 || s1.Clients[0].Limit != 2 {
		t.Fatalf("the limit must reach the node: %+v", s1.Clients)
	}
	if s0.Hash() == s1.Hash() {
		t.Error("a changed limit must change the state, or the node never hears of it")
	}
	cs[0].IPLimit = -3
	_ = st.SaveClient(cs[0])
	if s2, _ := Build(st, n, time.Now().Unix()); s2.Clients[0].Limit != 0 {
		t.Errorf("a nonsense limit must not reach the node: %+v", s2.Clients[0])
	}
}

type blockLog struct {
	mu sync.Mutex
	l  []string
}

func (b *blockLog) add(e string) { b.mu.Lock(); b.l = append(b.l, e); b.mu.Unlock() }
func (b *blockLog) get() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.l...)
}

// What a node says about who is connected is kept only for its own customers, cleaned, bounded and dropped
// when it goes stale; the panel tells agents when a page is watching; blocks reach the notifier.
func TestPanelKeepsOnlyCleanLiveDataFromItsOwnNode(t *testing.T) {
	st, n, srv, ts := panel(t)
	watching := false
	srv.Watching = func() bool { return watching }
	var bl blockLog
	srv.OnBlock = bl.add
	other := store.Node{Name: "nl", Host: "198.51.100.9", Enable: true}
	_ = st.InsertNode(&other, strings.Repeat("o", 40))
	oi := store.Inbound{Remark: "o", Port: 20551, Protocol: "vmess", Network: "ws", Security: "none", Path: "/o", Enable: true, NodeID: other.ID}
	_ = st.SaveInbound(&oi)
	_ = st.InsertClient(&store.Client{InboundID: oi.ID, Email: "other@x", UUID: "u", SubID: "s-other-1", Enable: true})

	post := func(r ReportReq) ReportReply {
		code, b := call(t, ts, "POST", "/report", tok, r)
		if code != 200 {
			t.Fatalf("report: %d %s", code, b)
		}
		var rr ReportReply
		_ = json.Unmarshal(b, &rr)
		return rr
	}
	now := time.Now().Unix()
	big := make([]xray.OnlineIP, 0, 200)
	for i := 0; i < 200; i++ {
		big = append(big, xray.OnlineIP{IP: "203.0.113." + itoa(i%250)})
	}
	if rr := post(ReportReq{Running: true, Online: map[string][]xray.OnlineIP{
		"a@x":     append([]xray.OnlineIP{{IP: "not-an-ip", LastSeen: now}, {IP: "198.51.100.77", LastSeen: now - 3}, {IP: "2001:db8::1", LastSeen: now + 100000}}, big...),
		"other@x": {{IP: "198.51.100.1", LastSeen: now}}, // a customer of another node
		"ghost@x": {{IP: "198.51.100.2", LastSeen: now}}, // nobody
	}, Rates: map[string][2]int64{"a@x": {-5, 1 << 50}, "other@x": {1, 1}},
		Limits:  map[string]limit.Info{"a@x": {Limit: 2, Devices: []string{"198.51.100.77"}, Blocked: []string{"2001:db8::/64"}}, "other@x": {Limit: 1}},
		Blocked: []string{"a@x", "other@x", "ghost@x"}}); rr.Watch {
		t.Error("nobody is watching, the agent must not be told to")
	}
	lv := srv.Live(now)
	if len(lv) != 1 || lv[0].NodeID != n.ID || lv[0].Name != "de" {
		t.Fatalf("one node should report: %+v", lv)
	}
	u := lv[0].Users["a@x"]
	if u == nil || len(lv[0].Users) != 1 || lv[0].Limits["a@x"].Limit != 2 || len(lv[0].Limits) != 1 {
		t.Fatalf("only this node's customer is kept: users %v limits %v", lv[0].Users, lv[0].Limits)
	}
	if !u.Online || len(u.IPs) != 64 {
		t.Errorf("addresses must be bounded to 64 and not-an-ip dropped: online %v n=%d", u.Online, len(u.IPs))
	}
	for _, ip := range u.IPs {
		if net.ParseIP(ip.IP) == nil || ip.LastSeen > now+60 || ip.LastSeen < 0 {
			t.Errorf("unclean address kept: %+v", ip)
		}
	}
	if u.UpBps != 0 || u.DownBps != 1<<40 {
		t.Errorf("rates must be clamped to a sane range: %d %d", u.UpBps, u.DownBps)
	}
	time.Sleep(50 * time.Millisecond)
	if got := bl.get(); len(got) != 1 || got[0] != "a@x" {
		t.Errorf("only a block on this node's own customer is announced: %v", got)
	}

	watching = true
	if rr := post(ReportReq{Running: true}); !rr.Watch {
		t.Error("someone is watching: the agent must be told")
	}
	if len(srv.Live(now)) != 0 {
		t.Error("a report with nothing in it must clear the node's rows, not keep stale ones")
	}

	post(ReportReq{Running: true, Online: map[string][]xray.OnlineIP{"a@x": {{IP: "198.51.100.77"}}}})
	if len(srv.Live(now)) != 1 {
		t.Fatal("rows expected")
	}
	if len(srv.Live(now+60)) != 0 {
		t.Error("a node that went quiet must show nobody")
	}
	post(ReportReq{Running: true, Online: map[string][]xray.OnlineIP{"a@x": {{IP: "198.51.100.77"}}}})
	srv.ForgetLive(n.ID)
	if len(srv.Live(now)) != 0 {
		t.Error("a forgotten node must show nobody")
	}
	// switched off: reports are accepted but show nobody
	cur, _ := st.Node(n.ID)
	cur.Enable = false
	if err := st.SaveNode(cur); err != nil {
		t.Fatal(err)
	}
	post(ReportReq{Running: true, Online: map[string][]xray.OnlineIP{"a@x": {{IP: "198.51.100.77"}}}})
	if len(srv.Live(now)) != 0 {
		t.Error("a switched-off node must show nobody")
	}
}

// fakeOnline keeps the real core for the rules but lets the test decide who is "online", because a sandbox
// has only one non-loopback source address to connect from.
type fakeOnline struct {
	*xray.Manager
	on map[string][]xray.OnlineIP
}

func (f *fakeOnline) OnlineIPs() (map[string][]xray.OnlineIP, error) { return f.on, nil }

func itoa(i int) string {
	b, _ := json.Marshal(i)
	return string(b)
}

func firstIPv4() string {
	as, _ := net.InterfaceAddrs()
	for _, a := range as {
		if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && n.IP.To4() != nil {
			return n.IP.String()
		}
	}
	return ""
}

// A real agent with a real core: the limit arrives in the agent's own store, the panel's "watch" turns on the
// sending of addresses, and a real connection shows up on the panel as an online customer of that node.
func TestAgentReportsARealConnectionWhenAPageIsWatching(t *testing.T) {
	bin, host := os.Getenv("XRAY_TEST_BIN"), firstIPv4()
	if bin == "" || host == "" {
		t.Skip("needs XRAY_TEST_BIN and a non-loopback IPv4")
	}
	st, n, srv, ts := panel(t)
	srv.Watching = func() bool { return true }
	cs, _ := st.Clients("")
	cs[0].IPLimit = 3
	if err := st.SaveClient(cs[0]); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	a, err := NewAgent(ts.URL, tok, dir, bin, true)
	if err != nil {
		if strings.Contains(err.Error(), "unknown driver") {
			t.Skip("no SQLite driver linked in this build")
		}
		t.Fatal(err)
	}
	defer a.St.Close()
	defer a.X.Stop()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	state, err := Build(st, n, time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	if err := a.apply(state); err != nil {
		t.Fatal(err)
	}
	if got, _ := a.St.Clients(""); len(got) != 1 || got[0].IPLimit != 3 {
		t.Fatalf("the limit must be stored on the node: %+v", got)
	}
	a.reportOnce(ctx) // the panel answers "watch"
	if a.pace() != 3*time.Second {
		t.Errorf("while watched the agent reports every 3 seconds, got %v", a.pace())
	}
	client := `{"inbounds":[{"listen":"127.0.0.1","port":20803,"protocol":"socks"}],"outbounds":[{"protocol":"vmess","settings":{"vnext":[{"address":"` + host + `","port":20551,"users":[{"id":"` + cs[0].UUID + `","security":"auto"}]}]},"streamSettings":{"network":"ws","wsSettings":{"path":"/x"}}}]}`
	cp := filepath.Join(dir, "c.json")
	_ = os.WriteFile(cp, []byte(client), 0o600)
	cc := exec.Command(bin, "run", "-c", cp)
	cc.Env = append(os.Environ(), "XRAY_LOCATION_ASSET="+a.X.AssetDir())
	if err := cc.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cc.Process.Kill(); _ = cc.Wait() }()
	time.Sleep(1500 * time.Millisecond)
	// a connection that stays open for a few seconds (the target does not answer)
	curl := exec.Command("curl", "-s", "-m", "6", "--socks5-hostname", "127.0.0.1:20803", "http://8.8.8.8:80/")
	curl.Env = []string{"PATH=" + os.Getenv("PATH")}
	if err := curl.Start(); err != nil {
		t.Skip("curl missing")
	}
	defer func() { _ = curl.Process.Kill(); _ = curl.Wait() }()
	deadline := time.Now().Add(5 * time.Second)
	found := false
	for time.Now().Before(deadline) && !found {
		time.Sleep(700 * time.Millisecond)
		a.reportOnce(ctx)
		for _, nl := range srv.Live(time.Now().Unix()) {
			if x := nl.Users["a@x"]; x != nil && x.Online && len(x.IPs) > 0 {
				found = true
				if nl.NodeID != n.ID {
					t.Errorf("wrong node: %d", nl.NodeID)
				}
				if x.IPs[0].IP != host && x.IPs[0].IP != "127.0.0.1" {
					t.Errorf("the connection came from %s, expected %s or loopback", x.IPs[0].IP, host)
				}
				if li, ok := nl.Limits["a@x"]; ok && li.Limit != 3 {
					t.Errorf("the limit in force on the node is 3: %+v", li)
				}
			}
		}
	}
	if !found {
		t.Fatal("the panel never saw the real connection as online")
	}

	// A second device over the limit: the node's limiter blocks it, the agent reports the block once, the panel
	// announces it and shows it. (The limiter itself is tested against real traffic in the limit package.)
	var bl blockLog
	srv.OnBlock = bl.add
	srv.Watching = func() bool { return true }
	fo := &fakeOnline{Manager: a.X, on: map[string][]xray.OnlineIP{"a@x": {{IP: "1.1.1.1"}, {IP: "2.2.2.2"}}}}
	a.lim = limit.New(fo)
	a.lim.OnBlock = func(email string) { a.mu.Lock(); a.blocked = append(a.blocked, email); a.mu.Unlock() }
	a.lim.Tick(time.Now().Unix(), map[string]int{"a@x": 1})
	a.mu.Lock()
	a.watchUntil = time.Now().Add(time.Minute)
	a.mu.Unlock()
	time.Sleep(50 * time.Millisecond)
	a.reportOnce(ctx)
	time.Sleep(50 * time.Millisecond)
	if got := bl.get(); len(got) != 1 || got[0] != "a@x" {
		t.Fatalf("the panel must be told about the block: %v", got)
	}
	var li limit.Info
	for _, nl := range srv.Live(time.Now().Unix()) {
		li = nl.Limits["a@x"]
	}
	if li.Limit != 1 || len(li.Devices) != 1 || len(li.Blocked) != 1 {
		t.Errorf("the panel must see one device holding the slot and one refused: %+v", li)
	}
	a.reportOnce(ctx)
	time.Sleep(50 * time.Millisecond)
	if got := bl.get(); len(got) != 1 {
		t.Errorf("a block is announced once, not on every report: %v", got)
	}
}
