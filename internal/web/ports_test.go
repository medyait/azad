// Azad — MedyaIT · designed by Saeed

package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"azad/internal/scan"
)

// spare returns a port nothing listens on.
func spare(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// A panel port the panel cannot listen on kept it from starting at all, and then there was no page left to fix it
// on. The settings page used to accept an inbound's port for the subscriptions.
func TestPortsThatWouldStopThePanelAreRefused(t *testing.T) {
	e := newEnv(t)
	e.login()
	inPort, busy, free := spare(t), 0, spare(t)
	code, inb := e.makeInbound(map[string]any{"remark": "A", "protocol": "vless", "network": "tcp", "security": "none", "port": inPort, "enable": false})
	if code != 200 {
		t.Fatalf("inbound: %d %+v", code, inb)
	}
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	busy = l.Addr().(*net.TCPAddr).Port
	_ = e.st.SetSetting("sub_port", "2083")
	save := func(kv map[string]string) (int, string) {
		c, b, _ := e.do("POST", "/secret/api/settings", kv)
		return c, string(b)
	}
	for _, bad := range []map[string]string{
		{"sub_port": strconv.Itoa(inPort)},
		{"sub_port_also": strconv.Itoa(inPort)},
		{"web_port": strconv.Itoa(inPort)},
		{"sub_port": strconv.Itoa(busy)},
		{"sub_port_also": strconv.Itoa(busy)},
		{"sub_port_also": "2053"}, // the panel port
		{"sub_port_also": "2083"}, // the subscription port
		{"sub_port_also": "10085"},
		{"sub_port_also": "0"},
		{"sub_port_also": "70000"},
		{"sub_port_also": "abc"},
		{"sub_port": ""},
	} {
		if c, b := save(bad); c != 400 {
			t.Errorf("%v was accepted: %d %s", bad, c, b)
		}
	}
	if v := e.st.Setting("sub_port"); v != "2083" || e.st.Setting("sub_port_also") != "" {
		t.Fatalf("a refused save changed something: %q %q", v, e.st.Setting("sub_port_also"))
	}
	// the everyday move: the new number becomes the main one, the old one stays as the second
	if c, b := save(map[string]string{"sub_port": strconv.Itoa(free), "sub_port_also": "2083"}); c != 200 || !strings.Contains(b, `"restartRequired":true`) {
		t.Fatalf("%d %s", c, b)
	}
	// and neither of them can then be taken by an inbound
	for _, p := range []int{free, 2083} {
		if c, _ := e.makeInbound(map[string]any{"remark": "B", "protocol": "vless", "network": "tcp", "security": "none", "port": p, "enable": false}); c != 400 {
			t.Errorf("an inbound took the panel's own port %d (%d)", p, c)
		}
	}
	// the second port can be removed again
	if c, b := save(map[string]string{"sub_port_also": ""}); c != 200 {
		t.Fatalf("%d %s", c, b)
	}
}

// Between saving new ports and restarting, the panel still holds the old ones; they are not "another program".
func TestPortsHeldByThePanelItselfAreNotBusy(t *testing.T) {
	e := newEnv(t)
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	p := l.Addr().(*net.TCPAddr).Port
	next := func(k string) string {
		if k == "sub_port_also" {
			return strconv.Itoa(p)
		}
		return e.st.Setting(k)
	}
	if err := CheckPorts(e.st, next); err == nil {
		t.Fatal("a busy port was accepted")
	}
	if err := CheckPorts(e.st, next, p); err != nil {
		t.Fatalf("the panel's own port was refused: %v", err)
	}
}

// The real listeners: the same subscription answers on both ports, and a second port that cannot be opened never
// takes the panel or the main port down with it.
func TestSubscriptionAnswersOnTwoPorts(t *testing.T) {
	for _, blocked := range []bool{false, true} {
		e := newEnv(t)
		e.login()
		_, inb := e.makeInbound(map[string]any{"remark": "A", "protocol": "vless", "network": "tcp", "security": "none", "port": spare(t), "enable": true})
		cl := e.makeClient(inb.ID, "two")
		web, sub, also := spare(t), spare(t), spare(t)
		for k, v := range map[string]string{"web_port": strconv.Itoa(web), "sub_port": strconv.Itoa(sub), "sub_port_also": strconv.Itoa(also)} {
			_ = e.st.SetSetting(k, v)
		}
		if blocked {
			l, err := net.Listen("tcp", ":"+strconv.Itoa(also))
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
		}
		ctx, cancel := context.WithCancel(context.Background())
		ended := make(chan error, 1)
		go func() { ended <- e.app.Run(ctx) }()
		get := func(port int) (int, string) {
			hc := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
			for i := 0; ; i++ {
				res, err := hc.Get("http://127.0.0.1:" + strconv.Itoa(port) + e.app.subPath() + "/" + cl.SubID)
				if err == nil {
					b, _ := io.ReadAll(res.Body)
					res.Body.Close()
					return res.StatusCode, string(b)
				}
				if i > 40 {
					return 0, err.Error()
				}
				time.Sleep(50 * time.Millisecond)
			}
		}
		code, body := get(sub)
		if code != 200 || body == "" {
			t.Fatalf("main port: %d %s", code, body)
		}
		if !blocked {
			if c, b := get(also); c != 200 || b != body {
				t.Fatalf("second port: %d, same subscription: %v", c, b == body)
			}
			// Saved but not restarted: the old number is still held by this very process and may be chosen again.
			for _, kv := range []map[string]string{{"sub_port": strconv.Itoa(spare(t))}, {"sub_port_also": strconv.Itoa(sub)}} {
				if c, b, _ := e.do("POST", "/secret/api/settings", kv); c != 200 {
					t.Fatalf("%v: %d %s", kv, c, b)
				}
			}
		}
		select {
		case err := <-ended:
			t.Fatalf("blocked=%v: the server stopped: %v", blocked, err)
		case <-time.After(300 * time.Millisecond):
		}
		cancel()
		select {
		case <-ended:
		case <-time.After(20 * time.Second):
			t.Fatal("the server did not stop")
		}
		if !blocked {
			if l, err := net.Listen("tcp", ":"+strconv.Itoa(also)); err != nil {
				t.Fatalf("the second port is still held after shutdown: %v", err)
			} else {
				l.Close()
			}
		}
	}
}

// Xray itself warns that these names raise the chance of the server being blocked; none is offered or pre-filled.
func TestNoRiskyNameIsSuggested(t *testing.T) {
	for _, c := range append([]string{scan.DefaultTarget}, scan.Candidates...) {
		if scan.Risky(c) {
			t.Errorf("%s is one Xray warns against", c)
		}
	}
	for _, h := range []string{"www.microsoft.com", "Apple.com", "gateway.icloud.com", "ya.ru", "tapsi.ir", "qq.cn", "tapsi.ir."} {
		if !scan.Risky(h) {
			t.Errorf("%s is not flagged", h)
		}
	}
	if scan.Risky("www.nvidia.com") || scan.Risky("www.google.com") {
		t.Error("an ordinary name is flagged")
	}
	e := newEnv(t)
	e.login()
	code, body, _ := e.do("GET", "/secret/api/inbounds/hints", nil)
	mustCode(t, 200, code, body)
	if strings.Contains(string(body), "microsoft") || !strings.Contains(string(body), scan.DefaultTarget+":443") {
		t.Fatalf("hints: %s", body)
	}
}

// The config the panel really installs, not only the helper, carries the block outbound that suits the core.
func TestPanelConfigBlocksInTheFormOfItsCore(t *testing.T) {
	e := newEnv(t)
	b, err := e.svc.X.BuildConfig()
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Outbounds []struct {
			Protocol, Tag string
		}
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	want := "blackhole"
	var a, bb, c int
	if _, err := fmt.Sscanf(e.svc.X.Version(), "Xray %d.%d.%d", &a, &bb, &c); err != nil {
		t.Fatalf("version %q: %v", e.svc.X.Version(), err)
	}
	if a*10000+bb*100+c >= 261222 {
		want = "freedom"
	}
	for _, o := range doc.Outbounds {
		if o.Tag == "block" && o.Protocol == want {
			return
		}
	}
	t.Fatalf("core %q wants a %s block outbound: %s", e.svc.X.Version(), want, b)
}
