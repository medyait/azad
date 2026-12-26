package node

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"azad/internal/limit"
	"azad/internal/live"
	"azad/internal/store"
	"azad/internal/xray"
)

// Server is the panel side of the node API.
type Server struct {
	St       *store.Store
	ClientIP func(*http.Request) string // the address to rate-limit by (the panel's trusted-proxy aware one)
	Poll     time.Duration              // how often a waiting sync looks for a change; default 1s

	// Watching tells whether someone has the online page open; the answer goes to the agents as "Watch".
	Watching func() bool
	// OnBlock is called (in its own goroutine) for each email a node blocked for being over its device limit.
	OnBlock func(email string)

	mu   sync.Mutex
	fail map[string][]time.Time
	live map[int64]NodeLive
}

// Mount registers the endpoints on the panel's mux (the base path is already stripped there).
func (s *Server) Mount(mux *http.ServeMux) {
	mux.HandleFunc("GET "+APIPrefix+"/sync", s.sync)
	mux.HandleFunc("POST "+APIPrefix+"/report", s.report)
}

func (s *Server) ip(r *http.Request) string {
	if s.ClientIP != nil {
		return s.ClientIP(r)
	}
	return r.RemoteAddr
}

func (s *Server) blocked(ip string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	cut := time.Now().Add(-5 * time.Minute)
	var keep []time.Time
	for _, t := range s.fail[ip] {
		if t.After(cut) {
			keep = append(keep, t)
		}
	}
	if s.fail == nil || len(s.fail) > 20000 {
		s.fail = map[string][]time.Time{}
	}
	if len(keep) == 0 {
		delete(s.fail, ip)
	} else {
		s.fail[ip] = keep
	}
	return len(keep) >= 10
}

func (s *Server) hit(ip string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail == nil {
		s.fail = map[string][]time.Time{}
	}
	s.fail[ip] = append(s.fail[ip], time.Now())
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	reply(w, code, map[string]string{"error": msg})
}

// auth finds the node behind the bearer token. A wrong token counts against the caller's address; a right
// one never does, so a healthy agent is not locked out by its own earlier mistakes.
func (s *Server) auth(w http.ResponseWriter, r *http.Request) (store.Node, bool) {
	ip := s.ip(r)
	if s.blocked(ip) {
		fail(w, http.StatusTooManyRequests, "too many wrong tokens, wait a few minutes")
		return store.Node{}, false
	}
	tok := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	n, err := s.St.NodeByToken(tok)
	if err != nil {
		s.hit(ip)
		fail(w, http.StatusUnauthorized, "unknown node token")
		return store.Node{}, false
	}
	return n, true
}

// sync answers with the node's state when it differs from the one the agent has, and otherwise holds the
// request open (up to `wait` seconds) until it does. The state is derived from the database every time, so
// every kind of change reaches the node without anyone having to announce it: a new client, a deleted one,
// an expiry, a quota that ran out, an edited inbound.
func (s *Server) sync(w http.ResponseWriter, r *http.Request) {
	n, ok := s.auth(w, r)
	if !ok {
		return
	}
	have := r.URL.Query().Get("have")
	wait, _ := strconv.Atoi(r.URL.Query().Get("wait"))
	if wait < 0 {
		wait = 0
	}
	if wait > 30 {
		wait = 30
	}
	poll := s.Poll
	if poll <= 0 {
		poll = time.Second
	}
	deadline := time.Now().Add(time.Duration(wait) * time.Second)
	s.St.NoteNodeSeen(n.ID, time.Now().Unix())
	for {
		cur, err := s.St.Node(n.ID)
		if err != nil {
			fail(w, http.StatusInternalServerError, "node lookup failed")
			return
		}
		st, err := Build(s.St, cur, time.Now().Unix())
		if err != nil {
			fail(w, http.StatusInternalServerError, "could not build the node state")
			return
		}
		if h := st.Hash(); h != have {
			reply(w, http.StatusOK, SyncReply{Hash: h, State: st})
			return
		}
		if !time.Now().Before(deadline) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(poll):
		}
	}
}

func (s *Server) report(w http.ResponseWriter, r *http.Request) {
	n, ok := s.auth(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	var in ReportReq
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		fail(w, http.StatusBadRequest, "invalid report")
		return
	}
	if err := s.realNames(n.ID, &in); err != nil {
		fail(w, http.StatusInternalServerError, "could not read the accounts")
		return
	}
	now := time.Now().Unix()
	last := n.StatsSeq
	if in.Seq > 0 && n.Enable {
		l, _, err := s.St.ApplyNodeStats(n.ID, in.Seq, in.Deltas)
		if err != nil {
			// a gap: tell the agent where the panel really is so it can renumber and resend
			var gap bool
			if cur, e := s.St.Node(n.ID); e == nil {
				l, gap = cur.StatsSeq, in.Seq != cur.StatsSeq+1
			}
			if gap {
				reply(w, http.StatusConflict, ReportReply{StatsSeq: l})
				return
			}
			fail(w, http.StatusInternalServerError, errors.New("could not store traffic").Error())
			return
		}
		last = l
	}
	s.St.NoteNodeHealth(n.ID, in.Running, clip(in.Xray, 80), clip(in.AgentVer, 40), in.Error, healthJSON(in.Health), now)
	s.keepLive(n, in, now)
	rep := ReportReply{StatsSeq: last}
	if s.Watching != nil && s.Watching() {
		rep.Watch = true
	}
	if n.UpdateTo != "" {
		s.progressUpdate(n, in)
		if cur, err := s.St.Node(n.ID); err == nil && cur.UpdateTo != "" {
			o := &UpdateOrder{To: cur.UpdateTo, ID: cur.UpdateID}
			if cur.UpdateKind == "xray" {
				rep.XrayUpdate = o
			} else {
				rep.Update = o
			}
		}
	}
	reply(w, http.StatusOK, rep)
}

// progressUpdate follows a pending update request by what the agent reports: done when it runs the wanted
// version, failed when it says so (the request is then cleared, so the agent is not told again), and a
// state change otherwise.
func (s *Server) progressUpdate(n store.Node, in ReportReq) {
	switch {
	case n.UpdateKind == "xray" && XrayNumber(in.Xray) == n.UpdateTo,
		n.UpdateKind == "" && in.AgentVer == n.UpdateTo:
		s.St.FinishNodeUpdate(n.ID, "done", "")
	case in.UpdateID == n.UpdateID && in.UpdateState == "failed":
		s.St.FinishNodeUpdate(n.ID, "failed", clip(in.UpdateErr, 300))
	case in.UpdateID == n.UpdateID && (in.UpdateState == "downloading" || in.UpdateState == "installing" || in.UpdateState == "restarting"):
		s.St.NoteNodeUpdate(n.ID, n.UpdateID, in.UpdateState)
	}
}

// healthJSON keeps what the agent sent about the machine, with every number held to a sane range: the panel
// shows it, so a broken or hostile agent must not be able to put nonsense in the page.
func healthJSON(h *Health) string {
	if h == nil {
		return ""
	}
	c := *h
	f := func(v, lo, hi float64) float64 {
		if v != v || v < lo { // NaN or too small
			return lo
		}
		if v > hi {
			return hi
		}
		return v
	}
	c.Sys.CPU = f(c.Sys.CPU, 0, 100)
	c.Sys.Load1, c.Sys.Load5, c.Sys.Load15 = f(c.Sys.Load1, 0, 1e6), f(c.Sys.Load5, 0, 1e6), f(c.Sys.Load15, 0, 1e6)
	if c.Sys.Cores < 0 || c.Sys.Cores > 4096 {
		c.Sys.Cores = 0
	}
	if c.Sys.MemUsed > c.Sys.MemTotal {
		c.Sys.MemUsed = c.Sys.MemTotal
	}
	if c.Sys.DiskUsed > c.Sys.DiskTotal {
		c.Sys.DiskUsed = c.Sys.DiskTotal
	}
	if c.Sys.Uptime < 0 {
		c.Sys.Uptime = 0
	}
	if c.CoreRestarts < 0 {
		c.CoreRestarts = 0
	}
	c.Caps.UpdateWhy = clip(c.Caps.UpdateWhy, 300)
	c.Warp = clip(c.Warp, 300)
	b, err := json.Marshal(c)
	if err != nil {
		return ""
	}
	return string(b)
}

const (
	liveFresh   = 45 * time.Second // a node that has not reported for this long shows nobody online
	maxLiveRows = 5000             // users per report that are kept
	maxLiveIPs  = 64               // addresses per user that are kept
)

// NodeLive is what one node last said about who is connected to it.
type NodeLive struct {
	NodeID int64
	Name   string
	At     int64
	Users  map[string]*live.UserLive
	Limits map[string]limit.Info
}

// keepLive stores the node's view of its users. The report is untrusted: only emails that belong to this node
// are kept, addresses must parse, numbers are held to a sane range and the amount is bounded, because the
// panel shows all of it.
func (s *Server) keepLive(n store.Node, in ReportReq, now int64) {
	if !n.Enable || (len(in.Online) == 0 && len(in.Rates) == 0 && len(in.Limits) == 0 && len(in.Blocked) == 0) {
		s.mu.Lock()
		delete(s.live, n.ID) // the agent sent nothing: show nobody rather than stale rows
		s.mu.Unlock()
		return
	}
	mine := map[string]bool{}
	if inbs, err := s.St.Inbounds(); err == nil {
		own := map[int64]bool{}
		for _, i := range inbs {
			if i.NodeID == n.ID {
				own[i.ID] = true
			}
		}
		if cs, err := s.St.Clients(""); err == nil {
			for _, c := range cs {
				if own[c.InboundID] {
					mine[c.Email] = true
				}
			}
		}
	}
	nl := NodeLive{NodeID: n.ID, Name: n.Name, At: now, Users: map[string]*live.UserLive{}, Limits: map[string]limit.Info{}}
	user := func(email string) *live.UserLive {
		u := nl.Users[email]
		if u == nil {
			u = &live.UserLive{IPs: []xray.OnlineIP{}}
			nl.Users[email] = u
		}
		return u
	}
	rows := 0
	for email, ips := range in.Online {
		if !mine[email] || rows >= maxLiveRows {
			continue
		}
		rows++
		u := user(email)
		for _, ip := range ips {
			if len(u.IPs) >= maxLiveIPs || net.ParseIP(ip.IP) == nil {
				continue
			}
			ls := ip.LastSeen
			if ls < 0 || ls > now+60 {
				ls = now
			}
			u.IPs = append(u.IPs, xray.OnlineIP{IP: ip.IP, LastSeen: ls})
		}
		u.Online, u.LastActive = len(u.IPs) > 0, now
	}
	for email, r := range in.Rates {
		if !mine[email] || (rows >= maxLiveRows && nl.Users[email] == nil) {
			continue
		}
		u := user(email)
		u.UpBps, u.DownBps = clampRate(r[0]), clampRate(r[1])
		if u.UpBps+u.DownBps > 0 {
			u.LastActive = now
		}
	}
	for email, li := range in.Limits {
		if !mine[email] || len(nl.Limits) >= maxLiveRows {
			continue
		}
		c := limit.Info{Limit: li.Limit, Devices: []string{}, Blocked: []string{}}
		if c.Limit < 0 || c.Limit > 1000 {
			c.Limit = 0
		}
		for _, d := range li.Devices {
			if len(c.Devices) < maxLiveIPs && len(d) <= 64 {
				c.Devices = append(c.Devices, d)
			}
		}
		for _, d := range li.Blocked {
			if len(c.Blocked) < maxLiveIPs && len(d) <= 64 {
				c.Blocked = append(c.Blocked, d)
			}
		}
		nl.Limits[email] = c
	}
	s.mu.Lock()
	if s.live == nil {
		s.live = map[int64]NodeLive{}
	}
	s.live[n.ID] = nl
	s.mu.Unlock()
	if s.OnBlock != nil {
		told := map[string]bool{}
		for _, e := range in.Blocked {
			if mine[e] && !told[e] && len(told) < 200 {
				told[e] = true
				go s.OnBlock(e)
			}
		}
	}
}

func clampRate(v int64) int64 {
	if v < 0 {
		return 0
	}
	if v > 1<<40 { // 1 TB/s is not a rate any node has
		return 1 << 40
	}
	return v
}

// Live returns what the nodes that reported recently say about their users, newest data only. A node that has
// gone quiet, is switched off or was deleted contributes nothing.
func (s *Server) Live(now int64) []NodeLive {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []NodeLive
	for id, nl := range s.live {
		if now-nl.At > int64(liveFresh/time.Second) {
			delete(s.live, id)
			continue
		}
		out = append(out, nl)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].NodeID < out[j].NodeID })
	return out
}

// ForgetLive drops a node's live data at once (it was deleted or switched off).
func (s *Server) ForgetLive(id int64) {
	s.mu.Lock()
	delete(s.live, id)
	s.mu.Unlock()
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
