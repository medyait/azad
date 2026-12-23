package web

import (
	"encoding/json"
	"sync"
	"testing"
	"time"

	"azad/internal/limit"
	"azad/internal/node"
	"azad/internal/xray"
)

// A customer on a node shows up on the online page and in the live numbers like one on this server, with the
// node's name, the addresses the node saw and the device limit the node enforces; a block on the node reaches
// the customer through the same notifier as a local one. Opening the page also tells the agents to look.
func TestOnlinePageShowsCustomersOfNodesAndTheirDeviceLimit(t *testing.T) {
	e := newEnv(t)
	e.login()
	n := e.makeNode("Berlin", "DE", "203.0.113.7")
	c, ib := e.makeInbound(map[string]any{"remark": "b", "port": 20771, "protocol": "vmess", "network": "ws", "security": "none", "path": "/x", "nodeId": n.Node.ID, "enable": true})
	if c != 200 {
		t.Fatalf("node inbound: %d", c)
	}
	cl := e.makeClient(ib.ID, "bob@node")
	cl.IPLimit = 2
	if err := e.st.SaveClient(cl); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var told []string
	e.app.Limits = limit.New(nil)
	e.app.Limits.OnBlock = func(email string) { mu.Lock(); told = append(told, email); mu.Unlock() }

	online := func() (rows []struct {
		Email   string   `json:"email"`
		Node    string   `json:"node"`
		Online  bool     `json:"online"`
		Devices int      `json:"devices"`
		Blocked []string `json:"blocked"`
		IPLimit int      `json:"ipLimit"`
		DownBps int64    `json:"downBps"`
		IPs     []struct {
			IP      string `json:"ip"`
			Blocked bool   `json:"blocked"`
		} `json:"ips"`
	}) {
		c, b, _ := e.do("GET", "/secret/api/online", nil)
		mustCode(t, 200, c, b)
		var d struct {
			Users []struct {
				Email   string   `json:"email"`
				Node    string   `json:"node"`
				Online  bool     `json:"online"`
				Devices int      `json:"devices"`
				Blocked []string `json:"blocked"`
				IPLimit int      `json:"ipLimit"`
				DownBps int64    `json:"downBps"`
				IPs     []struct {
					IP      string `json:"ip"`
					Blocked bool   `json:"blocked"`
				} `json:"ips"`
			} `json:"users"`
		}
		_ = json.Unmarshal(b, &d)
		return d.Users
	}
	if len(online()) != 0 {
		t.Fatal("nobody is connected yet")
	}
	// the page was just opened, so the next report is told to send addresses
	if rr := e.report(n.Token, node.ReportReq{Running: true}); !rr.Watch {
		t.Error("a page is open: the agent must be told to send who is connected")
	}

	now := time.Now().Unix()
	e.report(n.Token, node.ReportReq{Running: true,
		Online:  map[string][]xray.OnlineIP{"bob@node": {{IP: "198.51.100.10", LastSeen: now}, {IP: "198.51.100.20", LastSeen: now}, {IP: "198.51.100.30", LastSeen: now}}},
		Rates:   map[string][2]int64{"bob@node": {1000, 250000}},
		Limits:  map[string]limit.Info{"bob@node": {Limit: 2, Devices: []string{"198.51.100.10", "198.51.100.20"}, Blocked: []string{"198.51.100.30"}}},
		Blocked: []string{"bob@node"}})
	rows := online()
	if len(rows) != 1 {
		t.Fatalf("one customer of the node should be listed: %+v", rows)
	}
	r := rows[0]
	if r.Email != "bob@node" || r.Node != "Berlin" || !r.Online || r.Devices != 2 || r.IPLimit != 2 || r.DownBps != 250000 || len(r.IPs) != 3 {
		t.Fatalf("row: %+v", r)
	}
	if len(r.Blocked) != 1 || r.Blocked[0] != "198.51.100.30" {
		t.Errorf("the refused address must be listed: %+v", r.Blocked)
	}
	for _, ip := range r.IPs {
		if ip.Blocked != (ip.IP == "198.51.100.30") {
			t.Errorf("only the refused address is marked: %+v", r.IPs)
		}
	}
	time.Sleep(60 * time.Millisecond)
	mu.Lock()
	if len(told) != 1 || told[0] != "bob@node" {
		t.Errorf("the block must reach the notifier once: %v", told)
	}
	mu.Unlock()

	c2, b2, _ := e.do("GET", "/secret/api/live", nil)
	mustCode(t, 200, c2, b2)
	var snap struct {
		OnlineCount int `json:"onlineCount"`
		UserDownBps int64
		Users       map[string]struct {
			Online  bool  `json:"online"`
			DownBps int64 `json:"downBps"`
		} `json:"users"`
		DownBps int64 `json:"userDownBps"`
	}
	_ = json.Unmarshal(b2, &snap)
	if snap.OnlineCount != 1 || snap.DownBps != 250000 || !snap.Users["bob@node"].Online {
		t.Errorf("live numbers must include the node's customer: %s", b2)
	}

	// a node that reports nothing any more leaves the page
	e.report(n.Token, node.ReportReq{Running: true})
	if got := online(); len(got) != 0 {
		t.Errorf("a node that stopped saying who is connected must show nobody: %+v", got)
	}
}
