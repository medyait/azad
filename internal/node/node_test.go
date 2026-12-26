package node

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"azad/internal/store"
)

const tok = "0123456789abcdef0123456789abcdef0123456789abcdef"

func openStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		if strings.Contains(err.Error(), "unknown driver") {
			t.Skip("no SQLite driver linked in this build")
		}
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

// panel makes a store with one node, one inbound and one client on it, and the node API on a test server.
func panel(t *testing.T) (*store.Store, store.Node, *Server, *httptest.Server) {
	t.Helper()
	st := openStore(t)
	n := store.Node{Name: "de", Country: "DE", Host: "203.0.113.7", Enable: true, CreatedAt: time.Now().Unix()}
	if err := st.InsertNode(&n, tok); err != nil {
		t.Fatal(err)
	}
	in := store.Inbound{Remark: "r", Port: 20551, Protocol: "vmess", Network: "ws", Security: "none", Path: "/x", Enable: true, NodeID: n.ID}
	if err := st.SaveInbound(&in); err != nil {
		t.Fatal(err)
	}
	c := store.Client{InboundID: in.ID, Email: "a@x", UUID: "aaaaaaaa-2222-4333-8444-555555555555", SubID: "sub-aaaaaaaa", Enable: true}
	if err := st.InsertClient(&c); err != nil {
		t.Fatal(err)
	}
	srv := &Server{St: st, Poll: 20 * time.Millisecond}
	mux := http.NewServeMux()
	srv.Mount(mux)
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return st, n, srv, ts
}

func call(t *testing.T, ts *httptest.Server, method, path, token string, body any) (int, []byte) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = strings.NewReader(string(b))
	}
	req, _ := http.NewRequest(method, ts.URL+APIPrefix+path, rd)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}

func TestTokenIsRequiredAndWrongOnesAreRateLimited(t *testing.T) {
	_, _, _, ts := panel(t)
	for _, tk := range []string{"", "short", strings.Repeat("x", 48)} {
		if c, _ := call(t, ts, "GET", "/sync?wait=0", tk, nil); c != 401 {
			t.Errorf("token %q: %d, want 401", tk, c)
		}
		if c, _ := call(t, ts, "POST", "/report", tk, ReportReq{}); c != 401 && c != 429 {
			t.Errorf("report with token %q: %d", tk, c)
		}
	}
	if c, _ := call(t, ts, "GET", "/sync?wait=0", tok, nil); c != 200 && c != 429 {
		t.Errorf("right token: %d", c)
	}
	// ten wrong tries lock the address out for a while
	for k := 0; k < 12; k++ {
		call(t, ts, "GET", "/sync?wait=0", "wrong-"+strings.Repeat("y", 40), nil)
	}
	if c, _ := call(t, ts, "GET", "/sync?wait=0", tok, nil); c != 429 {
		t.Errorf("after many wrong tokens even the right one waits: %d, want 429", c)
	}
}

func TestSyncSendsOnlyThisNodesEligibleClientsAndWaitsForChanges(t *testing.T) {
	st, n, _, ts := panel(t)
	// another node and a local inbound with clients: none of them may leak into this node's state
	other := store.Node{Name: "nl", Host: "198.51.100.9", Enable: true}
	_ = st.InsertNode(&other, strings.Repeat("o", 40))
	oi := store.Inbound{Remark: "o", Port: 20551, Protocol: "vmess", Network: "ws", Security: "none", Path: "/o", Enable: true, NodeID: other.ID}
	_ = st.SaveInbound(&oi)
	li := store.Inbound{Remark: "l", Port: 20552, Protocol: "vmess", Network: "ws", Security: "none", Path: "/l", Enable: true}
	_ = st.SaveInbound(&li)
	_ = st.InsertClient(&store.Client{InboundID: oi.ID, Email: "other@x", UUID: "u", SubID: "s-other-1", Enable: true})
	_ = st.InsertClient(&store.Client{InboundID: li.ID, Email: "local@x", UUID: "u", SubID: "s-local-1", Enable: true})
	// an expired, a disabled and an over-quota client on this node are not served either
	cs, _ := st.Clients("")
	mine := cs[0].InboundID
	for _, c := range []store.Client{
		{InboundID: mine, Email: "expired@x", UUID: "u", SubID: "s-exp-111", Enable: true, Expiry: 1},
		{InboundID: mine, Email: "off@x", UUID: "u", SubID: "s-off-111", Enable: false},
		{InboundID: mine, Email: "full@x", UUID: "u", SubID: "s-full-11", Enable: true, TotalBytes: 10, Up: 10},
	} {
		c := c
		if err := st.InsertClient(&c); err != nil {
			t.Fatal(err)
		}
	}
	code, b := call(t, ts, "GET", "/sync?wait=0", tok, nil)
	if code != 200 {
		t.Fatalf("sync: %d %s", code, b)
	}
	var rep SyncReply
	_ = json.Unmarshal(b, &rep)
	if len(rep.State.Inbounds) != 1 || rep.State.Inbounds[0].Remark != "r" || len(rep.State.Clients) != 1 || rep.State.Clients[0].Email != Alias(rep.State.Clients[0].ID) {
		t.Fatalf("state: %+v", rep.State)
	}
	if rep.Hash != rep.State.Hash() {
		t.Error("the hash must be the hash of the state it came with")
	}
	// nothing changed: the request is held for its wait time and then ends without a body
	t0 := time.Now()
	if code, _ := call(t, ts, "GET", "/sync?wait=1&have="+rep.Hash, tok, nil); code != 204 || time.Since(t0) < 900*time.Millisecond {
		t.Errorf("unchanged state: %d after %v, want 204 after about 1s", code, time.Since(t0))
	}
	// a change while it waits is delivered at once
	done := make(chan SyncReply, 1)
	go func() {
		c, b := call(t, ts, "GET", "/sync?wait=10&have="+rep.Hash, tok, nil)
		var r SyncReply
		if c == 200 {
			_ = json.Unmarshal(b, &r)
		}
		done <- r
	}()
	time.Sleep(200 * time.Millisecond)
	_ = st.InsertClient(&store.Client{InboundID: mine, Email: "new@x", UUID: "u2", SubID: "s-new-1111", Enable: true})
	select {
	case r := <-done:
		if len(r.State.Clients) != 2 {
			t.Errorf("after the change: %+v", r.State.Clients)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("a new client did not reach a waiting node")
	}
	// traffic that fills a quota takes the client out of the next state, without anyone announcing it
	cs, _ = st.Clients("email=?", "new@x")
	cs[0].TotalBytes = 10
	_ = st.SaveClient(cs[0])
	_ = st.AddUsage("new@x", 5, 5)
	_, b = call(t, ts, "GET", "/sync?wait=0&have="+rep.Hash, tok, nil)
	_ = json.Unmarshal(b, &rep)
	if len(rep.State.Clients) != 1 {
		t.Errorf("an over-quota client is still served: %+v", rep.State.Clients)
	}
	// a switched-off node is told to serve nothing, and keeps being told so
	n.Enable = false
	_ = st.SaveNode(n)
	_, b = call(t, ts, "GET", "/sync?wait=0", tok, nil)
	_ = json.Unmarshal(b, &rep)
	if len(rep.State.Inbounds) != 0 || len(rep.State.Clients) != 0 {
		t.Errorf("a disabled node still gets work: %+v", rep.State)
	}
}

func TestReportCountsEachBatchOnce(t *testing.T) {
	st, n, _, ts := panel(t)
	post := func(seq int64, d map[string][2]int64) (int, ReportReply) {
		c, b := call(t, ts, "POST", "/report", tok, ReportReq{Seq: seq, Deltas: d, Running: true, Xray: "Xray 1.2.3", AgentVer: "t"})
		var r ReportReply
		_ = json.Unmarshal(b, &r)
		return c, r
	}
	if c, r := post(0, nil); c != 200 || r.StatsSeq != 0 {
		t.Fatalf("hello: %d %+v", c, r)
	}
	if c, r := post(1, map[string][2]int64{"a@x": {100, 200}}); c != 200 || r.StatsSeq != 1 {
		t.Fatalf("batch 1: %d %+v", c, r)
	}
	if c, r := post(1, map[string][2]int64{"a@x": {100, 200}}); c != 200 || r.StatsSeq != 1 {
		t.Fatalf("batch 1 again: %d %+v", c, r)
	}
	if c, r := post(3, map[string][2]int64{"a@x": {1, 1}}); c != 409 || r.StatsSeq != 1 {
		t.Fatalf("a gap: %d %+v, want 409 with the panel's own number", c, r)
	}
	cs, _ := st.Clients("email=?", "a@x")
	if cs[0].Up != 100 || cs[0].Down != 200 {
		t.Errorf("usage %d/%d, want 100/200", cs[0].Up, cs[0].Down)
	}
	got, _ := st.Node(n.ID)
	if !got.Running || got.XrayVer != "Xray 1.2.3" || got.AgentVer != "t" || got.LastSeen == 0 {
		t.Errorf("health not recorded: %+v", got)
	}
}

// lossy lets the panel apply the first batch and then drops the answer, which is what a flaky network does.
type lossy struct {
	h    http.Handler
	mu   sync.Mutex
	lost int
	seen []int64
}

func (l *lossy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !strings.HasSuffix(r.URL.Path, "/report") {
		l.h.ServeHTTP(w, r)
		return
	}
	b, _ := io.ReadAll(r.Body)
	var req ReportReq
	_ = json.Unmarshal(b, &req)
	r.Body = io.NopCloser(strings.NewReader(string(b)))
	l.mu.Lock()
	if req.Seq > 0 {
		l.seen = append(l.seen, req.Seq)
	}
	drop := req.Seq > 0 && l.lost == 0
	if drop {
		l.lost++
	}
	l.mu.Unlock()
	if drop {
		l.h.ServeHTTP(httptest.NewRecorder(), r) // applied, but nobody hears about it
		hj, _ := w.(http.Hijacker)
		conn, _, _ := hj.Hijack()
		conn.Close()
		return
	}
	l.h.ServeHTTP(w, r)
}

func TestAgentResendsALostBatchWithoutDoubleCounting(t *testing.T) {
	st, _, srv, _ := panel(t)
	mux := http.NewServeMux()
	srv.Mount(mux)
	lo := &lossy{h: mux}
	ts := httptest.NewServer(lo)
	defer ts.Close()

	a, err := NewAgent(ts.URL, tok, t.TempDir(), "/nonexistent/xray", true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.St.Close()
	ctx := context.Background()
	a.reportOnce(ctx) // hello: learns the panel's batch number
	if a.acked != 0 {
		t.Fatalf("acked after hello: %d", a.acked)
	}
	add := func(up, down int64) {
		a.mu.Lock()
		p := a.pend["a@x"]
		a.pend["a@x"] = [2]int64{p[0] + up, p[1] + down}
		a.mu.Unlock()
	}
	add(10, 20)
	a.reportOnce(ctx) // applied by the panel, answer lost
	if a.batch == nil || a.batch.seq != 1 {
		t.Fatalf("the unconfirmed batch must stay: %+v", a.batch)
	}
	add(1, 2) // new traffic while batch 1 is still unconfirmed goes into the next one
	a.reportOnce(ctx)
	if a.batch != nil || a.acked != 1 {
		t.Fatalf("after the resend: batch %+v acked %d", a.batch, a.acked)
	}
	a.reportOnce(ctx) // now the newer traffic goes out as batch 2
	if a.acked != 2 || a.batch != nil {
		t.Fatalf("second batch: acked %d batch %+v", a.acked, a.batch)
	}
	cs, _ := st.Clients("email=?", "a@x")
	if cs[0].Up != 11 || cs[0].Down != 22 {
		t.Errorf("usage %d/%d, want 11/22: every byte once", cs[0].Up, cs[0].Down)
	}
	lo.mu.Lock()
	defer lo.mu.Unlock()
	if len(lo.seen) != 3 || lo.seen[0] != 1 || lo.seen[1] != 1 || lo.seen[2] != 2 {
		t.Errorf("batches on the wire: %v, want [1 1 2]", lo.seen)
	}
}

func TestAgentRenumbersWhenThePanelIsBehind(t *testing.T) {
	st, n, _, ts := panel(t)
	a, _ := NewAgent(ts.URL, tok, t.TempDir(), "/nonexistent/xray", true)
	defer a.St.Close()
	ctx := context.Background()
	a.reportOnce(ctx)
	// the agent believes the panel is at 5 (a restored panel backup is a way to get here)
	a.mu.Lock()
	a.acked = 5
	a.pend["a@x"] = [2]int64{7, 8}
	a.mu.Unlock()
	a.reportOnce(ctx) // seq 6 to a panel at 0: refused with 409
	a.mu.Lock()
	if a.acked != 0 || a.batch == nil || a.batch.seq != 1 {
		t.Fatalf("after the conflict: acked %d batch %+v", a.acked, a.batch)
	}
	a.mu.Unlock()
	a.reportOnce(ctx)
	cs, _ := st.Clients("email=?", "a@x")
	got, _ := st.Node(n.ID)
	if cs[0].Up != 7 || cs[0].Down != 8 || got.StatsSeq != 1 {
		t.Errorf("usage %d/%d seq %d, want 7/8 and 1", cs[0].Up, cs[0].Down, got.StatsSeq)
	}
}

func TestAgentRefusesAnInsecurePanelAndShortTokens(t *testing.T) {
	d := t.TempDir()
	if _, err := NewAgent("http://panel.example.com/x", tok, d, "x", false); err == nil {
		t.Error("a plain http panel was accepted")
	}
	if _, err := NewAgent("https://panel.example.com/x", "short", d, "x", false); err == nil {
		t.Error("a short token was accepted")
	}
	if _, err := NewAgent("not a url", tok, d, "x", false); err == nil {
		t.Error("garbage was accepted as a panel address")
	}
	a, err := NewAgent("https://panel.example.com:2053/x/", tok, d, "x", false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.St.Close()
	if a.Panel != "https://panel.example.com:2053/x" {
		t.Errorf("panel %q", a.Panel)
	}
}

// The panel's "refuse Iran" switch reaches a node's core: turning it on rewrites the node's config and
// restarts it, turning it off takes the rules out again, and an unchanged state does not restart anything.
func TestAgentAppliesTheIranBlockFromThePanel(t *testing.T) {
	bin := os.Getenv("XRAY_TEST_BIN")
	if bin == "" {
		t.Skip("XRAY_TEST_BIN not set")
	}
	dir := t.TempDir()
	a, err := NewAgent("https://panel.test/x", tok, dir, bin, false)
	if err != nil {
		if strings.Contains(err.Error(), "unknown driver") {
			t.Skip("no SQLite driver linked in this build")
		}
		t.Fatal(err)
	}
	defer a.St.Close()
	defer a.X.Stop()
	in := store.Inbound{ID: 1, Remark: "r", Port: 20561, Protocol: "vmess", Network: "ws", Security: "none", Path: "/x", Enable: true}
	st := State{Inbounds: []store.Inbound{in}, Clients: []NodeClient{{ID: 1, InboundID: 1, Email: "a@x", UUID: "aaaaaaaa-2222-4333-8444-555555555555"}}}
	cfg := func() string {
		b, err := os.ReadFile(filepath.Join(dir, "xray-config.json"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	restarts := func() int { a.mu.Lock(); defer a.mu.Unlock(); return a.restarts }

	if err := a.apply(st); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(cfg(), "geoip:ir") || a.St.Setting("block_ir") == "1" {
		t.Fatal("off by default")
	}
	r0 := restarts()
	if err := a.apply(st); err != nil || restarts() != r0 {
		t.Fatalf("the same state again must not restart the core (restarts %d -> %d, err %v)", r0, restarts(), err)
	}

	st.BlockIR = true
	if err := a.apply(st); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cfg(), "geoip:ir") || !strings.Contains(cfg(), "domain:ir") || a.St.Setting("block_ir") != "1" {
		t.Fatalf("on: the node's config lacks the Iran rules:\n%s", cfg())
	}
	if restarts() != r0+1 {
		t.Errorf("a change of the rules needs exactly one restart, restarts %d -> %d", r0, restarts())
	}
	r1 := restarts()
	if err := a.apply(st); err != nil || restarts() != r1 {
		t.Errorf("the same state again must not restart the core (restarts %d -> %d, err %v)", r1, restarts(), err)
	}

	st.BlockIR = false
	if err := a.apply(st); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(cfg(), "geoip:ir") || strings.Contains(cfg(), "domain:ir") || a.St.Setting("block_ir") != "0" {
		t.Fatalf("off again: the rules must be gone:\n%s", cfg())
	}
	if restarts() != r1+1 {
		t.Errorf("turning it off needs one restart, restarts %d -> %d", r1, restarts())
	}
}
