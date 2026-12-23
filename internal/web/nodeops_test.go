package web

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"azad/internal/live"
	"azad/internal/node"
	"azad/internal/store"
)

func okSys() live.Sys {
	return live.Sys{CPU: 12, Cores: 4, MemTotal: 8 << 30, MemUsed: 2 << 30, DiskTotal: 100 << 30, DiskUsed: 40 << 30, Load1: 0.4, Uptime: 86400}
}

func healthOf(sys live.Sys, update bool, why string) string {
	b, _ := json.Marshal(node.Health{Sys: sys, Started: time.Now().Unix() - 600, Caps: node.Caps{Update: update, UpdateWhy: why}})
	return string(b)
}

func seenNode(agentVer, health string, running bool, errText string) store.Node {
	return store.Node{ID: 1, Enable: true, LastSeen: time.Now().Unix(), Running: running, AgentVer: agentVer, Health: health, LastError: errText, Inbounds: 1}
}

func TestNodeHealthLevelsAndReasons(t *testing.T) {
	bigDisk, bigMem, busy := okSys(), okSys(), okSys()
	bigDisk.DiskUsed = 91 << 30
	full := okSys()
	full.DiskUsed = 98 << 30
	bigMem.MemUsed = 7600 << 20
	busy.Load1 = 9
	off := seenNode("2.5.0", healthOf(okSys(), true, ""), true, "")
	off.Enable = false
	gone := seenNode("2.5.0", healthOf(okSys(), true, ""), true, "")
	gone.LastSeen = time.Now().Unix() - 300
	noCore := seenNode("2.5.0", healthOf(okSys(), true, ""), false, "")
	cases := []struct {
		name   string
		n      store.Node
		level  string
		reason string // must be among the reasons ("" = none expected)
	}{
		{"all fine", seenNode("2.5.0", healthOf(okSys(), true, ""), true, ""), "ok", ""},
		{"switched off", off, "off", ""},
		{"not heard from", gone, "bad", "offline"},
		{"core down with inbounds", noCore, "bad", "core"},
		{"last error", seenNode("2.5.0", healthOf(okSys(), true, ""), true, "apply failed"), "warn", "error"},
		{"disk 91%", seenNode("2.5.0", healthOf(bigDisk, true, ""), true, ""), "warn", "disk"},
		{"disk 98%", seenNode("2.5.0", healthOf(full, true, ""), true, ""), "bad", "disk"},
		{"memory 95%", seenNode("2.5.0", healthOf(bigMem, true, ""), true, ""), "warn", "mem"},
		{"load over twice the cores", seenNode("2.5.0", healthOf(busy, true, ""), true, ""), "warn", "load"},
		{"older agent", seenNode("2.4.1", healthOf(okSys(), true, ""), true, ""), "warn", "version"},
	}
	for _, c := range cases {
		v := viewOf(c.n, "2.5.0")
		if v.Health.Level != c.level {
			t.Errorf("%s: level %q (reasons %v), want %q", c.name, v.Health.Level, v.Health.Reasons, c.level)
		}
		if c.reason != "" && !contains(v.Health.Reasons, c.reason) {
			t.Errorf("%s: reasons %v lack %q", c.name, v.Health.Reasons, c.reason)
		}
		if c.reason == "" && len(v.Health.Reasons) != 0 {
			t.Errorf("%s: unexpected reasons %v", c.name, v.Health.Reasons)
		}
	}
	// a node with no inbounds has no core to be down
	idle := seenNode("2.5.0", healthOf(okSys(), true, ""), false, "")
	idle.Inbounds = 0
	if v := viewOf(idle, "2.5.0"); v.Health.Level != "ok" {
		t.Errorf("a node without inbounds is fine without a core, got %q %v", v.Health.Level, v.Health.Reasons)
	}
	// a panel without a release number cannot say "outdated"
	if v := viewOf(seenNode("2.4.1", healthOf(okSys(), true, ""), true, ""), "dev"); v.Health.Level != "ok" || v.Update.Why != "dev" {
		t.Errorf("a dev panel must not call a node outdated: %q %v why=%q", v.Health.Level, v.Health.Reasons, v.Update.Why)
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func TestUpdateOptionsExplainThemselves(t *testing.T) {
	good := healthOf(okSys(), true, "")
	ro := healthOf(okSys(), false, "the service cannot write to /usr/local/azad (read-only file system)")
	busy := seenNode("2.4.1", good, true, "")
	busy.UpdateTo, busy.UpdateState = "2.5.0", "downloading"
	gone := seenNode("2.4.1", good, true, "")
	gone.LastSeen = 1
	cases := []struct {
		name, panel string
		n           store.Node
		why         string
		can         bool
	}{
		{"can", "2.5.0", seenNode("2.4.1", good, true, ""), "", true},
		{"same version", "2.5.0", seenNode("2.5.0", good, true, ""), "same", false},
		{"node is newer", "2.5.0", seenNode("2.6.0", good, true, ""), "newer", false},
		{"dev panel", "dev", seenNode("2.4.1", good, true, ""), "dev", false},
		{"offline", "2.5.0", gone, "offline", false},
		{"agent before 2.5.0 sends no health", "2.5.0", seenNode("2.4.1", "", true, ""), "oldAgent", false},
		{"service cannot write", "2.5.0", seenNode("2.4.1", ro, true, ""), "readonly", false},
		{"already updating", "2.5.0", busy, "busy", false},
	}
	for _, c := range cases {
		u := viewOf(c.n, c.panel).Update
		if u.CanAsk != c.can || u.Why != c.why {
			t.Errorf("%s: canAsk=%v why=%q, want %v %q", c.name, u.CanAsk, u.Why, c.can, c.why)
		}
	}
	if u := viewOf(seenNode("2.4.1", ro, true, ""), "2.5.0").Update; !strings.Contains(u.WhyText, "read-only") {
		t.Errorf("the agent's own reason must reach the page, got %q", u.WhyText)
	}
}

// report plays an agent: it sends a report with the node's token and returns the panel's answer.
func (e *env) report(token string, r node.ReportReq) node.ReportReply {
	e.t.Helper()
	b, _ := json.Marshal(r)
	req, _ := http.NewRequest("POST", e.srv.URL+"/secret/node/v1/report", bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		e.t.Fatalf("report: %d", resp.StatusCode)
	}
	var rr node.ReportReply
	_ = json.NewDecoder(resp.Body).Decode(&rr)
	return rr
}

func (e *env) nodeView(id int64) nodeView {
	e.t.Helper()
	c, b, _ := e.do("GET", "/secret/api/nodes", nil)
	mustCode(e.t, 200, c, b)
	var l struct {
		Nodes []nodeView `json:"nodes"`
	}
	_ = json.Unmarshal(b, &l)
	for _, n := range l.Nodes {
		if n.ID == id {
			return n
		}
	}
	e.t.Fatalf("node %d not in the list", id)
	return nodeView{}
}

func TestOwnerAsksANodeToUpdateAndFollowsTheAnswer(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.app.Version = "2.5.0"
	n := e.makeNode("Berlin", "DE", "203.0.113.7")
	path := "/secret/api/nodes/" + itoa(n.Node.ID) + "/update"
	ask := func() (int, string) { c, b, _ := e.do("POST", path, nil); return c, string(b) }
	rep := func(ver, health, state string, id int64, why string) node.ReportReq {
		var h *node.Health
		if health != "" {
			h = &node.Health{}
			_ = json.Unmarshal([]byte(health), h)
		}
		return node.ReportReq{Running: true, AgentVer: ver, Xray: "Xray 26.1", Health: h, UpdateID: id, UpdateState: state, UpdateErr: why}
	}

	if c, b := ask(); c != 409 || !strings.Contains(b, "offline") {
		t.Fatalf("a node that never connected: %d %s", c, b)
	}
	e.report(n.Token, rep("2.4.1", "", "", 0, "")) // an agent from before 2.5.0 sends no health
	if c, b := ask(); c != 409 || !strings.Contains(b, "before 2.5.0") {
		t.Fatalf("an old agent: %d %s", c, b)
	}
	e.report(n.Token, rep("2.4.1", healthOf(okSys(), false, "the service cannot write to /usr/local/azad"), "", 0, ""))
	if c, b := ask(); c != 409 || !strings.Contains(b, "cannot write to /usr/local/azad") {
		t.Fatalf("a service that cannot write must say why: %d %s", c, b)
	}
	if v := e.nodeView(n.Node.ID); v.Update.Why != "readonly" || v.Health.Sys == nil || v.Health.Sys.Cores != 4 {
		t.Fatalf("the list must carry the reason and the reported numbers: %+v", v.Update)
	}

	e.report(n.Token, rep("2.4.1", healthOf(okSys(), true, ""), "", 0, ""))
	if r := e.report(n.Token, rep("2.4.1", healthOf(okSys(), true, ""), "", 0, "")); r.Update != nil {
		t.Fatalf("no order may be sent before the owner asks: %+v", r.Update)
	}
	e.newStaff("vic", []string{"clients", "view"}, 0)
	vic := e.asUser("vic", "staff-pass-1")
	if c := code(vic, "POST", "nodes/"+itoa(n.Node.ID)+"/update", nil); c != 403 {
		t.Fatalf("a team member must not start an update: %d", c)
	}
	if c, b := ask(); c != 200 {
		t.Fatalf("asking: %d %s", c, b)
	}
	if v := e.nodeView(n.Node.ID); v.UpdateState != "pending" || v.UpdateTo != "2.5.0" || v.Update.Why != "busy" {
		t.Fatalf("after asking: state=%q to=%q why=%q", v.UpdateState, v.UpdateTo, v.Update.Why)
	}
	if c, b := ask(); c != 409 || !strings.Contains(b, "in progress") {
		t.Fatalf("a second press while one is running: %d %s", c, b)
	}
	r := e.report(n.Token, rep("2.4.1", healthOf(okSys(), true, ""), "", 0, ""))
	if r.Update == nil || r.Update.To != "2.5.0" || r.Update.ID == 0 {
		t.Fatalf("the next report must carry the order: %+v", r.Update)
	}
	id := r.Update.ID
	if r := e.report(n.Token, rep("2.4.1", healthOf(okSys(), true, ""), "downloading", id, "")); r.Update == nil {
		t.Fatalf("the order stays while the agent works on it")
	}
	if v := e.nodeView(n.Node.ID); v.UpdateState != "downloading" {
		t.Fatalf("progress must show, got %q", v.UpdateState)
	}
	// a failure ends the request: the agent is not told again, and the reason is kept
	r = e.report(n.Token, rep("2.4.1", healthOf(okSys(), true, ""), "failed", id, "checksum mismatch for azad_linux_amd64.tar.gz"))
	if r.Update != nil {
		t.Fatalf("a failed request must not be sent again: %+v", r.Update)
	}
	v := e.nodeView(n.Node.ID)
	if v.UpdateState != "failed" || !strings.Contains(v.UpdateErr, "checksum mismatch") || v.UpdateTo != "" || !v.Update.CanAsk {
		t.Fatalf("after a failure: state=%q err=%q to=%q canAsk=%v", v.UpdateState, v.UpdateErr, v.UpdateTo, v.Update.CanAsk)
	}
	// the owner presses again: a new request id; the new agent then reports the wanted version
	if c, b := ask(); c != 200 {
		t.Fatalf("asking again: %d %s", c, b)
	}
	r = e.report(n.Token, rep("2.4.1", healthOf(okSys(), true, ""), "", 0, ""))
	if r.Update == nil || r.Update.ID == id {
		t.Fatalf("a new press must make a new request id: %+v (old %d)", r.Update, id)
	}
	if r := e.report(n.Token, rep("2.5.0", healthOf(okSys(), true, ""), "", 0, "")); r.Update != nil {
		t.Fatalf("an agent that runs the wanted version gets no order")
	}
	if v := e.nodeView(n.Node.ID); v.UpdateState != "done" || v.UpdateTo != "" || v.Update.Outdated || contains(v.Health.Reasons, "version") {
		t.Fatalf("after the update: state=%q to=%q outdated=%v reasons=%v", v.UpdateState, v.UpdateTo, v.Update.Outdated, v.Health.Reasons)
	}
	if c, b := ask(); c != 409 || !strings.Contains(b, "already runs") {
		t.Fatalf("an up-to-date node: %d %s", c, b)
	}
	// a failure report with another request's id cannot end the pending one
	e.report(n.Token, rep("2.4.1", healthOf(okSys(), true, ""), "", 0, ""))
	if c, b := ask(); c != 200 {
		t.Fatalf("asking a third time: %d %s", c, b)
	}
	e.report(n.Token, rep("2.4.1", healthOf(okSys(), true, ""), "failed", 12345, "someone else's failure"))
	if v := e.nodeView(n.Node.ID); v.UpdateState != "pending" || v.UpdateTo != "2.5.0" {
		t.Fatalf("a report about another request id ended the pending one: state=%q to=%q", v.UpdateState, v.UpdateTo)
	}
	e.report(n.Token, rep("2.5.0", healthOf(okSys(), true, ""), "", 0, ""))
	e.report(n.Token, rep("2.4.1", healthOf(okSys(), true, ""), "", 0, ""))
	e.app.Version = "dev"
	if c, b := ask(); c != 409 || !strings.Contains(b, "release number") {
		t.Fatalf("a panel without a release number: %d %s", c, b)
	}
	if rows, _ := e.st.AuditList(20, ""); !strings.Contains(fmt.Sprint(rows), "node.update") {
		t.Fatalf("the request must be in the activity log")
	}
}

func TestReportedHealthIsHeldToSaneRanges(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.app.Version = "2.5.0"
	n := e.makeNode("Berlin", "DE", "203.0.113.7")
	wild := live.Sys{CPU: 9e9, Cores: -5, MemTotal: 10, MemUsed: 1 << 40, DiskTotal: 10, DiskUsed: 1 << 40, Load1: -3, Uptime: -9}
	e.report(n.Token, node.ReportReq{Running: true, AgentVer: "2.5.0", Health: &node.Health{Sys: wild, CoreRestarts: -2, Caps: node.Caps{UpdateWhy: strings.Repeat("x", 5000)}}})
	v := e.nodeView(n.Node.ID)
	s := v.Health.Sys
	if s == nil || s.CPU != 100 || s.Cores != 0 || s.MemUsed != s.MemTotal || s.DiskUsed != s.DiskTotal || s.Load1 != 0 || s.Uptime != 0 || v.Health.CoreRestarts != 0 {
		t.Fatalf("nonsense must be clamped: %+v restarts=%d", s, v.Health.CoreRestarts)
	}
	if len(v.Update.WhyText) > 300 {
		t.Fatalf("the agent's free text is cut to 300 characters, got %d", len(v.Update.WhyText))
	}
}

// ---- an agent that updates itself from a (fake) release server, end to end ----

func fakeRelease(t *testing.T, ver string) string {
	t.Helper()
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skip("no release build for this machine")
	}
	asset := "azad_linux_" + runtime.GOARCH + ".tar.gz"
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	script := "#!/bin/sh\necho " + ver + "\n"
	_ = tw.WriteHeader(&tar.Header{Name: "azad", Mode: 0o755, Size: int64(len(script)), Typeflag: tar.TypeReg})
	_, _ = tw.Write([]byte(script))
	_ = tw.Close()
	_ = gz.Close()
	sum := sha256.Sum256(buf.Bytes())
	mux := http.NewServeMux()
	mux.HandleFunc("/v"+ver+"/checksums.txt", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s  %s\n", hex.EncodeToString(sum[:]), asset)
	})
	mux.HandleFunc("/v"+ver+"/"+asset, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(buf.Bytes()) })
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts.URL
}

func TestRealAgentUpdatesItselfWhenTheOwnerAsks(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.app.Version = "2.5.0"
	n := e.makeNode("Berlin", "DE", "127.0.0.1")
	exe := filepath.Join(t.TempDir(), "azad")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\necho 2.4.1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	a, err := node.NewAgent(e.srv.URL+"/secret", n.Token, t.TempDir(), os.Getenv("XRAY_TEST_BIN"), true)
	if err != nil {
		t.Fatal(err)
	}
	a.Version, a.ExePath, a.UpdateBase = "2.4.1", exe, fakeRelease(t, "2.5.0")
	a.ReportEvery, a.Wait = 150*time.Millisecond, 2*time.Second
	ended := make(chan error, 1)
	go func() { ended <- a.Run(context.Background()) }()
	t.Cleanup(func() { a.St.Close() })

	eventually(t, 15*time.Second, "the node to report its health and say it can update", func() bool {
		v := e.nodeView(n.Node.ID)
		return v.Online && v.Health.Sys != nil && v.Health.Sys.MemTotal > 0 && v.Health.Sys.Cores > 0 && v.Update.CanAsk && v.Update.Outdated
	})
	if v := e.nodeView(n.Node.ID); v.Health.Level != "warn" || !contains(v.Health.Reasons, "version") {
		t.Fatalf("an agent one release behind shows as a warning: %q %v", v.Health.Level, v.Health.Reasons)
	}
	if c, b, _ := e.do("POST", "/secret/api/nodes/"+itoa(n.Node.ID)+"/update", nil); c != 200 {
		t.Fatalf("asking: %d %s", c, b)
	}
	select {
	case err := <-ended:
		if err != node.ErrRestartForUpdate {
			t.Fatalf("Run ended with %v, want ErrRestartForUpdate", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the agent did not finish the update")
	}
	if b, _ := os.ReadFile(exe); !strings.Contains(string(b), "2.5.0") {
		t.Fatalf("the binary was not replaced: %q", b)
	}
	if b, _ := os.ReadFile(exe + ".old"); !strings.Contains(string(b), "2.4.1") {
		t.Fatalf("the old binary must be kept")
	}
	// the service manager starts the new binary, which reports the new version
	e.report(n.Token, node.ReportReq{Running: true, AgentVer: "2.5.0", Health: &node.Health{Sys: okSys(), Caps: node.Caps{Update: true}}})
	if v := e.nodeView(n.Node.ID); v.UpdateState != "done" || v.Update.Outdated {
		t.Fatalf("after the restart: state=%q outdated=%v", v.UpdateState, v.Update.Outdated)
	}
}

func TestRealAgentRefusesAnUpdateWhoseChecksumIsWrongAndSaysSo(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.app.Version = "2.5.0"
	n := e.makeNode("Berlin", "DE", "127.0.0.1")
	exe := filepath.Join(t.TempDir(), "azad")
	_ = os.WriteFile(exe, []byte("#!/bin/sh\necho 2.4.1\n"), 0o755)
	// a release server whose archive does not match its checksums.txt
	asset := "azad_linux_" + runtime.GOARCH + ".tar.gz"
	mux := http.NewServeMux()
	mux.HandleFunc("/v2.5.0/checksums.txt", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s  %s\n", strings.Repeat("0", 64), asset)
	})
	mux.HandleFunc("/v2.5.0/"+asset, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("not the release")) })
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	a, err := node.NewAgent(e.srv.URL+"/secret", n.Token, t.TempDir(), os.Getenv("XRAY_TEST_BIN"), true)
	if err != nil {
		t.Fatal(err)
	}
	a.Version, a.ExePath, a.UpdateBase = "2.4.1", exe, ts.URL
	a.ReportEvery, a.Wait = 150*time.Millisecond, 2*time.Second
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() { _ = a.Run(ctx); close(ended) }()
	t.Cleanup(func() { cancel(); <-ended; a.St.Close() })
	eventually(t, 15*time.Second, "the node to be ready to update", func() bool { return e.nodeView(n.Node.ID).Update.CanAsk })
	if c, b, _ := e.do("POST", "/secret/api/nodes/"+itoa(n.Node.ID)+"/update", nil); c != 200 {
		t.Fatalf("asking: %d %s", c, b)
	}
	eventually(t, 15*time.Second, "the failure to reach the panel", func() bool { return e.nodeView(n.Node.ID).UpdateState == "failed" })
	v := e.nodeView(n.Node.ID)
	if !strings.Contains(v.UpdateErr, "checksum mismatch") || v.UpdateTo != "" {
		t.Fatalf("the reason must reach the owner: %q (to=%q)", v.UpdateErr, v.UpdateTo)
	}
	if b, _ := os.ReadFile(exe); !strings.Contains(string(b), "2.4.1") {
		t.Fatalf("a failed update must leave the binary alone: %q", b)
	}
}
