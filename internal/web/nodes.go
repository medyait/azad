package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"azad/internal/auth"
	"azad/internal/live"
	"azad/internal/node"
	"azad/internal/store"
	"azad/internal/xray"
)

// A node counts as online while its agent has been in touch recently. The agent holds a sync request open
// for 25 seconds and reports every 10, so 45 seconds of silence means something is wrong.
const nodeOnlineWindow = 45

var hostRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$`)

// nodeHealth is what the Nodes page shows about one node's condition: one level, the reasons behind it, and
// the numbers the agent reported. Level is "off" (switched off in the panel), "ok", "warn" or "bad".
type nodeHealth struct {
	Level        string    `json:"level"`
	Reasons      []string  `json:"reasons"`
	Sys          *live.Sys `json:"sys,omitempty"`
	CoreRestarts int       `json:"coreRestarts"`
	AgentUptime  int64     `json:"agentUptime"` // seconds since the agent process started; 0 if unknown
}

// nodeUpdate is the version side: whether the agent runs the panel's release, whether the panel may ask it to
// update now, and how the last request went. Why is a code when it may not: "dev" (this panel has no release
// number), "offline", "same", "newer", "oldAgent" (before 2.5.0, cannot update itself), "readonly" (its service
// cannot write the binary; WhyText has the agent's own words) or "busy".
type nodeUpdate struct {
	Target   string `json:"target"`
	Outdated bool   `json:"outdated"`
	CanAsk   bool   `json:"canAsk"`
	Why      string `json:"why,omitempty"`
	WhyText  string `json:"whyText,omitempty"`
}

type nodeView struct {
	store.Node
	Online bool       `json:"online"`
	Health nodeHealth `json:"health"`
	Update nodeUpdate `json:"update"`
	Xray   nodeUpdate `json:"xray"` // the same for the node's Xray, compared with this server's
}

// Thresholds are deliberately plain: a disk or memory at 90% is worth a look, 97% on the disk is not far from
// the node failing to write anything.
const (
	warnPct     = 90.0
	badDiskPct  = 97.0
	loadPerCore = 2.0
)

func pct(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return 100 * float64(used) / float64(total)
}

func updateBusy(state string) bool {
	return state == "pending" || state == "downloading" || state == "installing" || state == "restarting"
}

// xrayOf tells whether a node runs the same Xray as this server, and whether the panel may ask it to change.
// Why adds "oldAgent": only agents from 2.9.0 on can replace Xray.
func xrayOf(v nodeView, panelXray string) nodeUpdate {
	n := v.Node
	u := nodeUpdate{Target: panelXray}
	have := node.XrayNumber(n.XrayVer)
	var h node.Health
	able := n.Health != "" && json.Unmarshal([]byte(n.Health), &h) == nil && h.Caps.Xray
	u.Outdated = panelXray != "" && have != "" && have != panelXray
	switch {
	case panelXray == "":
		u.Why = "dev"
	case !v.Online:
		u.Why = "offline"
	case updateBusy(n.UpdateState) && n.UpdateTo != "":
		u.Why = "busy"
	case !u.Outdated:
		u.Why = "same"
	case !able:
		u.Why = "oldAgent"
	default:
		u.CanAsk = true
	}
	return u
}

// ownXray is this server's Xray version, looked up at most once a minute.
func (s *Server) ownXray() string {
	if s.X == nil {
		return ""
	}
	s.xrayMu.Lock()
	defer s.xrayMu.Unlock()
	if time.Since(s.xrayAt) > time.Minute {
		s.xrayNum, s.xrayAt = node.XrayNumber(s.X.Version()), time.Now()
	}
	return s.xrayNum
}

// updateNodeXray asks a node to run the same Xray version as this server. The owner does not type a version:
// matching the panel is what keeps inbound settings meaning the same on every server.
func (s *Server) updateNodeXray(w http.ResponseWriter, r *http.Request) {
	cur, err := s.St.Node(pathID(r))
	if err != nil {
		fail(w, 404, errors.New("node not found"))
		return
	}
	want := s.ownXray()
	u := xrayOf(viewOf(cur, s.Version), want)
	if !u.CanAsk {
		msg := map[string]string{
			"dev":      "this server's Xray version could not be read",
			"offline":  "the node is offline; an update can only be asked of a node that is connected",
			"busy":     "an update of this node is already in progress",
			"same":     "the node already runs this server's Xray version",
			"oldAgent": "update the node's agent first (2.9.0 or later can replace Xray)",
		}[u.Why]
		fail(w, 409, errors.New(msg))
		return
	}
	if err := s.St.AskNodeUpdate(cur.ID, "xray", want, time.Now().UnixMilli()); err != nil {
		fail(w, 500, err)
		return
	}
	s.St.Audit(actorOf(r), "node.xray", cur.Name+" "+node.XrayNumber(cur.XrayVer)+" -> "+want)
	cur, _ = s.St.Node(cur.ID)
	v := viewOf(cur, s.Version)
	v.Xray = xrayOf(v, want)
	writeJSON(w, 200, v)
}

// viewOf derives the health and the update options of one node. panelVer is this panel's own version.
func viewOf(n store.Node, panelVer string) nodeView {
	now := time.Now().Unix()
	online := n.Enable && n.LastSeen > 0 && now-n.LastSeen < nodeOnlineWindow
	v := nodeView{Node: n, Online: online}
	var h node.Health
	haveH := n.Health != "" && json.Unmarshal([]byte(n.Health), &h) == nil
	hl := nodeHealth{Reasons: []string{}}
	bad, warn := false, false
	switch {
	case !n.Enable:
		hl.Level = "off"
	case !online:
		bad = true
		hl.Reasons = append(hl.Reasons, "offline")
	default:
		if !n.Running && n.Inbounds > 0 {
			bad = true
			hl.Reasons = append(hl.Reasons, "core")
		}
		if n.LastError != "" {
			warn = true
			hl.Reasons = append(hl.Reasons, "error")
		}
		if haveH {
			sy := h.Sys
			hl.Sys, hl.CoreRestarts = &sy, h.CoreRestarts
			if h.Started > 0 && now >= h.Started {
				hl.AgentUptime = now - h.Started
			}
			if d := pct(sy.DiskUsed, sy.DiskTotal); d >= badDiskPct {
				bad = true
				hl.Reasons = append(hl.Reasons, "disk")
			} else if d >= warnPct {
				warn = true
				hl.Reasons = append(hl.Reasons, "disk")
			}
			if pct(sy.MemUsed, sy.MemTotal) >= warnPct {
				warn = true
				hl.Reasons = append(hl.Reasons, "mem")
			}
			if sy.Cores > 0 && sy.Load1 > loadPerCore*float64(sy.Cores) {
				warn = true
				hl.Reasons = append(hl.Reasons, "load")
			}
		}
	}
	u := nodeUpdate{}
	if _, ok := node.ParseVersion(panelVer); ok {
		u.Target = panelVer
	}
	cmp, comparable := node.CompareVersions(n.AgentVer, panelVer)
	if comparable && cmp != 0 {
		u.Outdated = cmp < 0
		if n.Enable && online {
			warn = true
			hl.Reasons = append(hl.Reasons, "version")
		}
	}
	switch {
	case u.Target == "":
		u.Why = "dev"
	case !online:
		u.Why = "offline"
	case updateBusy(n.UpdateState) && n.UpdateTo != "":
		u.Why = "busy"
	case comparable && cmp == 0:
		u.Why = "same"
	case comparable && cmp > 0:
		u.Why = "newer"
	case !haveH:
		u.Why = "oldAgent"
	case !h.Caps.Update:
		u.Why, u.WhyText = "readonly", h.Caps.UpdateWhy
	default:
		u.CanAsk = true
	}
	if hl.Level == "" {
		switch {
		case bad:
			hl.Level = "bad"
		case warn:
			hl.Level = "warn"
		default:
			hl.Level = "ok"
		}
	}
	v.Health, v.Update = hl, u
	return v
}

func (s *Server) nodeViews(ns []store.Node) []nodeView {
	out := make([]nodeView, len(ns))
	x := s.ownXray()
	for k, n := range ns {
		out[k] = viewOf(n, s.Version)
		out[k].Xray = xrayOf(out[k], x)
	}
	return out
}

func (s *Server) listNodes(w http.ResponseWriter, r *http.Request) {
	ns, err := s.St.NodeList()
	if err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"nodes": s.nodeViews(ns), "panel": s.panelURL(r), "secure": s.Svc.TLSEnabled(), "version": s.Version})
}

// nodeBrief is what any team member who can see inbounds needs to read the inbound table: which server an
// inbound runs on and whether that server is up. No address, no token.
func (s *Server) nodeBrief(w http.ResponseWriter, r *http.Request) {
	ns, err := s.St.NodeList()
	if err != nil {
		fail(w, 500, err)
		return
	}
	type brief struct {
		ID      int64  `json:"id"`
		Name    string `json:"name"`
		Country string `json:"country"`
		Enable  bool   `json:"enable"`
		Online  bool   `json:"online"`
		Health  string `json:"health"` // the level only: team members see whether a server is fine, not its numbers
	}
	out := []brief{}
	for _, v := range s.nodeViews(ns) {
		out = append(out, brief{v.ID, v.Name, v.Country, v.Enable, v.Online, v.Health.Level})
	}
	writeJSON(w, 200, out)
}

// panelURL is the address a node's agent must use: the panel's own port, under its random base path.
func (s *Server) panelURL(r *http.Request) string {
	scheme := "http"
	if s.Svc.TLSEnabled() {
		scheme = "https"
	}
	port := strconv.Itoa(s.St.SettingInt("web_port", 2053))
	return scheme + "://" + net.JoinHostPort(s.panelHostFor(r), port) + normBase(s.St.Setting("web_base"))
}

func cleanNode(n *store.Node) error {
	n.Name = strings.TrimSpace(n.Name)
	n.Host = strings.ToLower(strings.TrimSpace(n.Host))
	n.Country = strings.ToUpper(strings.TrimSpace(n.Country))
	if n.Name == "" || len([]rune(n.Name)) > 40 {
		return errors.New("give the node a name (up to 40 characters)")
	}
	if !hostRe.MatchString(n.Host) || len(n.Host) > 253 {
		return errors.New("the address must be a domain or an IPv4 address, without http:// or a port")
	}
	if n.Country != "" && (len(n.Country) != 2 || n.Country[0] < 'A' || n.Country[0] > 'Z' || n.Country[1] < 'A' || n.Country[1] > 'Z') {
		return errors.New("the country is a two-letter code such as DE, NL or TR")
	}
	return nil
}

func (s *Server) createNode(w http.ResponseWriter, r *http.Request) {
	defer func() { go s.refreshNodeAddrs() }() // the panel-port allowlist admits the registered nodes
	var n store.Node
	if !readJSON(w, r, &n) {
		return
	}
	n.ID, n.Enable, n.CreatedAt = 0, true, time.Now().Unix()
	if err := cleanNode(&n); err != nil {
		fail(w, 400, err)
		return
	}
	tok := auth.RandString(48)
	if err := s.St.InsertNode(&n, tok); err != nil {
		fail(w, 500, err)
		return
	}
	s.St.Audit(actorOf(r), "node.create", n.Name+" "+n.Host)
	writeJSON(w, 200, map[string]any{"node": n, "token": tok, "panel": s.panelURL(r), "secure": s.Svc.TLSEnabled(), "version": s.Version})
}

func (s *Server) updateNode(w http.ResponseWriter, r *http.Request) {
	defer func() { go s.refreshNodeAddrs() }() // the panel-port allowlist admits the registered nodes
	cur, err := s.St.Node(pathID(r))
	if err != nil {
		fail(w, 404, errors.New("node not found"))
		return
	}
	var in struct {
		Name    string `json:"name"`
		Country string `json:"country"`
		Host    string `json:"host"`
		Enable  *bool  `json:"enable"`
		Drain   *bool  `json:"drain"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	cur.Name, cur.Country, cur.Host = in.Name, in.Country, in.Host
	if in.Enable != nil {
		cur.Enable = *in.Enable
	}
	if in.Drain != nil && *in.Drain != cur.Drain {
		cur.Drain = *in.Drain
		s.St.Audit(actorOf(r), "node.drain", cur.Name+" "+map[bool]string{true: "on", false: "off"}[cur.Drain])
	}
	if err := cleanNode(&cur); err != nil {
		fail(w, 400, err)
		return
	}
	if err := s.St.SaveNode(cur); err != nil {
		fail(w, 500, err)
		return
	}
	s.St.Audit(actorOf(r), "node.update", cur.Name)
	writeJSON(w, 200, cur)
}

// rotateNodeToken replaces the secret. The old agent is refused from this moment; the new token is shown once.
func (s *Server) rotateNodeToken(w http.ResponseWriter, r *http.Request) {
	cur, err := s.St.Node(pathID(r))
	if err != nil {
		fail(w, 404, errors.New("node not found"))
		return
	}
	tok := auth.RandString(48)
	if err := s.St.SetNodeToken(cur.ID, tok); err != nil {
		fail(w, 500, err)
		return
	}
	s.St.Audit(actorOf(r), "node.token", cur.Name)
	writeJSON(w, 200, map[string]any{"node": cur, "token": tok, "panel": s.panelURL(r), "secure": s.Svc.TLSEnabled(), "version": s.Version})
}

func (s *Server) deleteNode(w http.ResponseWriter, r *http.Request) {
	defer func() { go s.refreshNodeAddrs() }() // the panel-port allowlist admits the registered nodes
	cur, err := s.St.Node(pathID(r))
	if err != nil {
		fail(w, 404, errors.New("node not found"))
		return
	}
	if err := s.St.DeleteNode(cur.ID); err != nil {
		fail(w, 409, err)
		return
	}
	s.nodeServer().ForgetLive(cur.ID)
	s.St.Audit(actorOf(r), "node.delete", cur.Name)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// nodeServer is the endpoint set a node's agent talks to. It has its own authentication (the node token),
// so it is not behind the login or the CSRF header. It is the one node API of this panel, kept and not
// rebuilt, because it holds what the nodes last said about who is connected.
func (s *Server) nodeServer() *node.Server {
	s.nodesOnce.Do(func() {
		s.nodes = &node.Server{St: s.St, ClientIP: s.clientIP}
		if s.Live != nil {
			s.nodes.Watching = s.Live.Watching
		}
		s.nodes.OnBlock = func(email string) {
			if s.Limits != nil && s.Limits.OnBlock != nil {
				s.Limits.OnBlock(email)
			}
		}
	})
	return s.nodes
}

// flagOf turns a two-letter country code into its flag emoji ("" for anything else).
func flagOf(cc string) string {
	if len(cc) != 2 {
		return ""
	}
	var b strings.Builder
	for _, c := range strings.ToUpper(cc) {
		if c < 'A' || c > 'Z' {
			return ""
		}
		b.WriteRune(0x1F1E6 + (c - 'A'))
	}
	return b.String()
}

// linkFor builds a client's direct link. An inbound on a node is reached at the node's address, and its name
// starts with the country flag and the node's name so a customer can tell the servers apart in their app.
func (s *Server) linkFor(r *http.Request, inb store.Inbound, c store.Client) string {
	host, remark := s.hostFor(r), inb.Remark+"-"+c.Email
	if inb.NodeID != 0 {
		if n, err := s.St.Node(inb.NodeID); err == nil {
			host = n.Host
			remark = strings.TrimSpace(fmt.Sprintf("%s %s", flagOf(n.Country), n.Name)) + "-" + remark
		}
	}
	return xray.Link(inb, c, host, remark)
}

// served is false for an inbound that nobody can reach right now: disabled, or on a node that is switched off.
func (s *Server) served(inb store.Inbound) bool {
	if !inb.Enable {
		return false
	}
	if inb.NodeID == 0 {
		return true
	}
	n, err := s.St.Node(inb.NodeID)
	return err == nil && n.Enable
}

// updateNodeAgent asks a node's agent to install this panel's release. The panel only names the version; the
// agent downloads that release from its own repository and checks it before it replaces itself.
func (s *Server) updateNodeAgent(w http.ResponseWriter, r *http.Request) {
	cur, err := s.St.Node(pathID(r))
	if err != nil {
		fail(w, 404, errors.New("node not found"))
		return
	}
	v := viewOf(cur, s.Version)
	if !v.Update.CanAsk {
		msg := map[string]string{
			"dev":      "this panel was built without a release number, so there is no version to install",
			"offline":  "the node is offline; an update can only be asked of a node that is connected",
			"busy":     "an update of this node is already in progress",
			"same":     "the node already runs this panel's version",
			"newer":    "the node runs a newer version than this panel; update the panel first",
			"oldAgent": "this agent is from before 2.5.0 and cannot update itself; run the install command from the Nodes page once on that server",
			"readonly": "the node's service cannot replace its own binary: " + v.Update.WhyText,
		}[v.Update.Why]
		if msg == "" {
			msg = "this node cannot be updated now"
		}
		fail(w, 409, errors.New(msg))
		return
	}
	if err := s.St.AskNodeUpdate(cur.ID, "", s.Version, time.Now().UnixMilli()); err != nil {
		fail(w, 500, err)
		return
	}
	s.St.Audit(actorOf(r), "node.update", cur.Name+" "+cur.AgentVer+" -> "+s.Version)
	cur, _ = s.St.Node(cur.ID)
	writeJSON(w, 200, viewOf(cur, s.Version))
}
