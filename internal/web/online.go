// Azad — MedyaIT · designed by Saeed

package web

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"azad/internal/limit"
	"azad/internal/live"
	"azad/internal/store"
)

// liveAll is this machine's realtime state joined with what the nodes last reported, so a customer on a node
// shows up on the online page, in the live numbers and under the device limit like one on this server. The
// third result names the node that carries each of those customers.
func (s *Server) liveAll() (live.Snapshot, map[string]limit.Info, map[string]string) {
	snap := s.Live.Snapshot()
	lim := map[string]limit.Info{}
	if s.Limits != nil {
		lim = s.Limits.Snapshot()
	}
	where := map[string]string{}
	for _, nl := range s.nodeServer().Live(time.Now().Unix()) {
		for email, u := range nl.Users {
			if _, mine := snap.Users[email]; mine {
				continue // an email is on one machine; this server's own reading wins
			}
			c := *u
			snap.Users[email] = &c
			where[email] = nl.Name
			snap.UserUpBps += u.UpBps
			snap.UserDownBps += u.DownBps
			if u.Online || u.UpBps+u.DownBps > 0 {
				snap.OnlineCount++
			}
		}
		for email, li := range nl.Limits {
			lim[email] = li
			where[email] = nl.Name
		}
	}
	return snap, lim, where
}

// onlineIP is one connected source address of an online user.
type onlineIP struct {
	IP       string `json:"ip"`
	LastSeen int64  `json:"lastSeen"`
	App      string `json:"app,omitempty"` // best guess from the last subscription download from this IP
	OS       string `json:"os,omitempty"`
	UA       string `json:"ua,omitempty"`
	Blocked  bool   `json:"blocked"`
}

type onlineUser struct {
	ID         int64      `json:"id"`
	Email      string     `json:"email"`
	InboundID  int64      `json:"inboundId"`
	Note       string     `json:"note"`
	Enable     bool       `json:"enable"`
	IPLimit    int        `json:"ipLimit"`
	Online     bool       `json:"online"`
	UpBps      int64      `json:"upBps"`
	DownBps    int64      `json:"downBps"`
	Up         int64      `json:"up"`
	Down       int64      `json:"down"`
	TotalBytes int64      `json:"totalBytes"`
	Expiry     int64      `json:"expiry"`
	IPs        []onlineIP `json:"ips"`
	Devices    int        `json:"devices"`        // addresses that currently count against the limit
	Blocked    []string   `json:"blocked"`        // addresses refused right now
	Node       string     `json:"node,omitempty"` // the node that carries this customer; empty = this server
}

// onlineList joins the realtime tracker, the device limiter and the subscription log into one
// table of everyone who is connected (or is being kept out) right now.
func (s *Server) onlineList(w http.ResponseWriter, r *http.Request) {
	s.Live.Touch() // per-IP lookups only run while a page asks for them
	snap, lim, where := s.liveAll()
	cs, err := s.St.Clients("")
	if err != nil {
		fail(w, 500, err)
		return
	}
	rows := []onlineUser{}
	totalIPs, blockedTotal := 0, 0
	for _, c := range cs {
		u := snap.Users[c.Email]
		on := u != nil && (u.Online || u.UpBps+u.DownBps > 0)
		li := lim[c.Email]
		if !on && len(li.Blocked) == 0 {
			continue
		}
		row := onlineUser{ID: c.ID, Email: c.Email, InboundID: c.InboundID, Note: c.Note, Enable: c.Enable,
			IPLimit: c.IPLimit, Online: on, Up: c.Up, Down: c.Down, TotalBytes: c.TotalBytes, Expiry: c.Expiry,
			IPs: []onlineIP{}, Devices: len(li.Devices), Blocked: li.Blocked, Node: where[c.Email]}
		if row.Blocked == nil {
			row.Blocked = []string{}
		}
		if u != nil {
			row.UpBps, row.DownBps = u.UpBps, u.DownBps
		}
		agents, _ := s.St.SubAgents(c.SubID)
		blocked := map[string]bool{}
		for _, b := range li.Blocked {
			blocked[b] = true
		}
		if u != nil {
			for _, ip := range u.IPs {
				o := onlineIP{IP: ip.IP, LastSeen: ip.LastSeen, Blocked: blocked[limit.Key(ip.IP)]}
				if a, ok := matchAgent(agents, ip.IP); ok {
					app, osName := ParseAgent(a.UA)
					o.App, o.OS, o.UA = app, osName, a.UA
				}
				row.IPs = append(row.IPs, o)
			}
		}
		totalIPs += len(row.IPs)
		blockedTotal += len(row.Blocked)
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.DownBps+a.UpBps != b.DownBps+b.UpBps {
			return a.DownBps+a.UpBps > b.DownBps+b.UpBps
		}
		return a.Email < b.Email
	})
	writeJSON(w, 200, map[string]any{
		"now": time.Now().Unix(), "xrayRunning": snap.XrayRunning, "users": rows,
		"totalIPs": totalIPs, "blocked": blockedTotal, "limitProblem": s.Limits.Problem(),
		"defaultLimit": s.St.SettingInt("default_ip_limit", 0),
	})
}

// matchAgent finds the newest subscription download made from the same address (or the same
// IPv6 /64). It is a guess: the app that fetched the subscription is usually, not always, the one
// that connects from that address.
func matchAgent(as []store.SubAgent, ip string) (store.SubAgent, bool) {
	k := limit.Key(ip)
	for _, a := range as { // newest first
		if a.IP == ip || limit.Key(a.IP) == k {
			return a, true
		}
	}
	return store.SubAgent{}, false
}

var knownApps = []struct{ token, name, os string }{
	{"v2rayng", "v2rayNG", "Android"}, {"v2rayn", "v2rayN", "Windows"}, {"hiddify", "Hiddify", ""},
	{"streisand", "Streisand", "iOS"}, {"shadowrocket", "Shadowrocket", "iOS"}, {"foxray", "FoXray", "iOS"},
	{"v2box", "V2Box", "iOS"}, {"nekobox", "NekoBox", "Android"}, {"nekoray", "NekoRay", ""},
	{"sing-box", "sing-box", ""}, {"singbox", "sing-box", ""}, {"happ", "Happ", ""}, {"karing", "Karing", ""},
	{"clash", "Clash", ""}, {"mihomo", "Mihomo", ""}, {"quantumult", "Quantumult X", "iOS"}, {"loon", "Loon", "iOS"},
	{"v2rayu", "V2rayU", "macOS"}, {"v2rayx", "V2RayX", "macOS"}, {"nekoray", "NekoRay", ""},
}

// ParseAgent turns a User-Agent into an app name and, when it says so, an operating system.
// Either may be empty. The proxy protocols themselves carry neither.
func ParseAgent(ua string) (app, osName string) {
	l := strings.ToLower(ua)
	for _, k := range knownApps {
		if strings.Contains(l, k.token) {
			app, osName = k.name, k.os
			break
		}
	}
	switch {
	case strings.Contains(l, "android"):
		osName = "Android"
	case strings.Contains(l, "iphone") || strings.Contains(l, "ipad") || strings.Contains(l, "ios") || strings.Contains(l, "cfnetwork"):
		osName = "iOS"
	case strings.Contains(l, "windows"):
		osName = "Windows"
	case strings.Contains(l, "mac os") || strings.Contains(l, "macos") || strings.Contains(l, "darwin"):
		if osName == "" {
			osName = "macOS"
		}
	case strings.Contains(l, "linux"):
		if osName == "" {
			osName = "Linux"
		}
	}
	if app == "" {
		if i := strings.IndexAny(ua, "/ "); i > 0 && i <= 24 {
			app = ua[:i]
		}
	}
	return app, osName
}
