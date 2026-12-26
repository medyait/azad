// Azad — MedyaIT · designed by Saeed
package web

import (
	"encoding/json"
	"net"
	"strconv"
	"testing"

	"azad/internal/store"
)

// "Free port" answers for the number in the box. It may move an inbound only off a port that inbound cannot
// use: in 2.17.0 it counted the edited inbound's own port as taken and offered 8443 for a working 443.
func TestFreePortKeepsAPortThatIsFine(t *testing.T) {
	e := newEnv(t)
	e.login()
	free := func() int {
		l, err := net.Listen("tcp", ":0")
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		return l.Addr().(*net.TCPAddr).Port
	}
	mk := func(remark string, port int, on bool) store.Inbound {
		c, b, _ := e.do("POST", "/secret/api/inbounds", map[string]any{"remark": remark, "port": port, "protocol": "vless", "network": "tcp", "security": "none", "enable": on})
		mustCode(t, 200, c, b)
		var in store.Inbound
		_ = json.Unmarshal(b, &in)
		return in
	}
	type hint struct {
		Ports  map[string]int `json:"ports"`
		Holder string         `json:"holder"`
	}
	ask := func(q string) hint {
		c, b, _ := e.do("GET", "/secret/api/inbounds/hints?"+q, nil)
		mustCode(t, 200, c, b)
		var h hint
		_ = json.Unmarshal(b, &h)
		return h
	}
	mine, other := free(), free()
	a := mk("A", mine, true) // the real core now holds this port
	mk("B", other, false)
	num := strconv.Itoa
	id := strconv.FormatInt(a.ID, 10)

	if h := ask("inbound=" + id + "&port=" + num(mine)); h.Ports["reality"] != mine || h.Ports["tls"] != mine {
		t.Errorf("editing A, its own running port %d was moved to %v", mine, h.Ports)
	}
	// a typed number that another inbound holds: back to the edited inbound's own port, and say who holds it
	if h := ask("inbound=" + id + "&port=" + num(other)); h.Ports["reality"] != mine || h.Holder != "B" {
		t.Errorf("editing A with B's port: %v holder %q", h.Ports, h.Holder)
	}
	// a new inbound may not have A's port
	if h := ask("port=" + num(mine)); h.Ports["reality"] == mine || h.Holder != "A" {
		t.Errorf("new inbound with A's port: %v holder %q", h.Ports, h.Holder)
	}
	// a port that nobody holds stays
	if p := free(); ask("port=" + num(p)).Ports["reality"] != p {
		t.Errorf("a free port %d was not kept", p)
	}
	// the panel's own ports are never kept
	if h := ask("inbound=" + id + "&port=2053"); h.Ports["reality"] == 2053 {
		t.Errorf("the panel port was kept: %v", h.Ports)
	}
	// another program's port is not kept
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	busy := l.Addr().(*net.TCPAddr).Port
	if h := ask("port=" + num(busy)); h.Ports["reality"] == busy {
		t.Errorf("a busy port was kept: %v", h.Ports)
	}
}
