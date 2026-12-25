// Azad — MedyaIT · designed by Saeed

package limit

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"azad/internal/store"
	"azad/internal/xray"
)

// rig is one real core with two locations and two real customer apps that come from different addresses:
// device A from this machine's address, device B from 127.0.0.2.
type rig struct {
	t      *testing.T
	m      *xray.Manager
	dir    string
	host   string
	stream map[int]string // socks port -> file the endless download is written to
}

const uid = "eeeeeeee-2222-4333-8444-555555555555"

var loc = []store.Inbound{
	{ID: 8, Port: 20470, Protocol: "vmess", Network: "ws", Security: "none", Path: "/x", Enable: true},
	{ID: 9, Port: 20471, Protocol: "vmess", Network: "ws", Security: "none", Path: "/x", Enable: true},
}

// newRig starts the core with a route on the first inbound that catches all of its traffic, the way the WARP
// builder writes it (the outbound is a plain one, so the sandbox can carry it).
func newRig(t *testing.T) *rig {
	bin, host := os.Getenv("XRAY_TEST_BIN"), localIP()
	if bin == "" || host == "" || os.Geteuid() != 0 {
		t.Skip("needs root, XRAY_TEST_BIN and a non-loopback IPv4")
	}
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl missing")
	}
	r := &rig{t: t, dir: t.TempDir(), host: host, stream: map[int]string{}}
	cs := []store.Client{
		{ID: 1, InboundID: 8, Email: "ali", UUID: uid, Enable: true},
		{ID: 2, InboundID: 9, Email: "ali-2", UUID: uid, Enable: true},
	}
	cfg, err := xray.Build(loc, cs, "", "", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(cfg, &doc); err != nil {
		t.Fatal(err)
	}
	// TEST ONLY: let the proxy reach the local web server.
	open := map[string]any{"finalRules": []any{map[string]any{"action": "allow"}}}
	outs := doc["outbounds"].([]any)
	outs[0].(map[string]any)["settings"] = open
	doc["outbounds"] = append(outs, map[string]any{"protocol": "freedom", "tag": "warp", "settings": open})
	rt := doc["routing"].(map[string]any)
	rt["rules"] = append(rt["rules"].([]any), map[string]any{"type": "field", "inboundTag": []any{xray.Tag(8)}, "outboundTag": "warp"})
	cfg, _ = json.Marshal(doc)
	cfg = []byte(strings.Replace(string(cfg), "geoip:private", "203.0.113.0/24", 1))
	sp := filepath.Join(r.dir, "s.json")
	_ = os.WriteFile(sp, cfg, 0o600)
	r.m = &xray.Manager{Bin: bin, Dir: r.dir, APIAddr: "127.0.0.1:10085"}
	if err := r.m.StartFile(sp); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.m.Stop)

	ln, err := net.Listen("tcp", host+":18094")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.URL.Path == "/ok" {
			io.WriteString(w, "ok")
			return
		}
		for q.Context().Err() == nil {
			if _, err := io.WriteString(w, "tick\n"); err != nil {
				return
			}
			w.(http.Flusher).Flush()
			time.Sleep(200 * time.Millisecond)
		}
	})}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return r
}

func (r *rig) run(name string, args ...string) {
	c := exec.Command(name, args...)
	c.Env = []string{"PATH=" + os.Getenv("PATH"), "XRAY_LOCATION_ASSET=" + r.m.AssetDir()} // no *_proxy from outside
	if err := c.Start(); err != nil {
		r.t.Fatal(err)
	}
	r.t.Cleanup(func() { _ = c.Process.Kill(); _ = c.Wait() })
}

// app starts a customer app for one location and returns the local port it listens on.
func (r *rig) app(socks, port int, deviceB bool) int {
	addr, through := r.host, ""
	if deviceB {
		addr, through = "127.0.0.1", `"sendThrough":"127.0.0.2",`
	}
	c := fmt.Sprintf(`{"inbounds":[{"listen":"127.0.0.1","port":%d,"protocol":"socks"}],"outbounds":[{%s"protocol":"vmess","settings":{"vnext":[{"address":"%s","port":%d,"users":[{"id":"%s","security":"auto"}]}]},"streamSettings":{"network":"ws","wsSettings":{"path":"/x"}}}]}`, socks, through, addr, port, uid)
	cp := filepath.Join(r.dir, fmt.Sprintf("c%d.json", socks))
	_ = os.WriteFile(cp, []byte(c), 0o600)
	r.run(r.m.Bin, "run", "-c", cp)
	time.Sleep(1200 * time.Millisecond)
	return socks
}

// works: a new connection through this app gets an answer.
func (r *rig) works(socks int) bool {
	c := exec.Command("curl", "-s", "-m", "4", "--socks5-hostname", fmt.Sprintf("127.0.0.1:%d", socks), "http://"+r.host+":18094/ok")
	c.Env = []string{"PATH=" + os.Getenv("PATH")}
	out, _ := c.Output()
	return string(out) == "ok"
}

// download starts an endless download through the app: a connection that stays open.
func (r *rig) download(socks int) {
	f := filepath.Join(r.dir, fmt.Sprintf("d%d", socks))
	r.stream[socks] = f
	r.run("curl", "-s", "-N", "--socks5-hostname", fmt.Sprintf("127.0.0.1:%d", socks), "-o", f, "http://"+r.host+":18094/stream")
	time.Sleep(800 * time.Millisecond)
	if !r.flowing(socks) {
		r.t.Fatalf("the download on %d did not start", socks)
	}
}

func (r *rig) flowing(socks int) bool {
	size := func() int64 {
		st, err := os.Stat(r.stream[socks])
		if err != nil {
			return 0
		}
		return st.Size()
	}
	before := size()
	time.Sleep(900 * time.Millisecond)
	return size() > before
}

// A device over the limit loses new connections and the ones it already has, also on an inbound whose traffic
// is all routed elsewhere (WARP), and the device that holds the slot notices nothing.
func TestExtraDeviceIsCutOffForReal(t *testing.T) {
	r := newRig(t)
	a := r.app(20821, 20470, false)
	l := New(r.m)
	one := map[string]int{"ali": 1}
	r.download(a)
	l.Tick(time.Now().Unix(), one) // A takes the slot
	b := r.app(20822, 20470, true)
	r.download(b)
	l.Tick(time.Now().Unix(), one)
	if p := l.Problem(); p != "" {
		t.Fatal(p)
	}
	if in := l.Snapshot()["ali"]; len(in.Blocked) != 1 || in.Blocked[0] != "127.0.0.2" {
		t.Fatalf("B is the extra device: %+v", in)
	}
	if r.flowing(b) {
		t.Fatal("the download B already had must be closed")
	}
	if r.works(b) {
		t.Fatal("B must not open new connections")
	}
	if !r.flowing(a) || !r.works(a) {
		t.Fatal("A holds the slot and must notice nothing")
	}
	// the limit is taken away: B works again, without a restart
	l.Tick(time.Now().Unix(), map[string]int{})
	if !r.works(b) || !r.works(a) {
		t.Fatal("with no limit both devices must work")
	}
}

// One customer on two locations is still one customer: a limit of one is not one per location.
func TestLimitCountsTheCustomerNotTheLocation(t *testing.T) {
	r := newRig(t)
	a, b := r.app(20823, 20470, false), 0
	l := New(r.m)
	limits, person := people([]store.Client{
		{Email: "ali", IPLimit: 1, Shared: true, SubID: "s1"},
		{Email: "ali-2", IPLimit: 1, Shared: true, SubID: "s1"},
	})
	r.download(a)
	l.TickPeople(time.Now().Unix(), limits, person)
	b = r.app(20824, 20471, true) // the other location
	r.download(b)
	l.TickPeople(time.Now().Unix(), limits, person)
	if r.flowing(b) || r.works(b) {
		t.Fatalf("a second device on another location must be refused: %+v", l.Snapshot())
	}
	if !r.works(a) {
		t.Fatal("the first device must keep working")
	}
	for _, email := range []string{"ali", "ali-2"} {
		if in := l.Snapshot()[email]; len(in.Blocked) != 1 || len(in.Devices) != 1 {
			t.Fatalf("%s: the panel should show the customer's devices on each row: %+v", email, in)
		}
	}
}

// Switching a customer off (expired, out of quota, disabled, deleted) ends what they have open, without
// restarting the core for everyone else.
func TestRemovedUserLosesOpenConnections(t *testing.T) {
	r := newRig(t)
	a := r.app(20825, 20470, false)
	other := r.app(20826, 20471, true)
	r.download(a)
	r.download(other)
	pid := r.m.Pid()
	if err := r.m.RemoveUser(loc[0], "ali"); err != nil {
		t.Fatal(err)
	}
	if r.flowing(a) {
		t.Fatal("the removed user's download is still running")
	}
	if !r.flowing(other) || r.m.Pid() != pid {
		t.Fatal("everyone else must go on as before")
	}
}
