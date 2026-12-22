package web

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"azad/internal/auth"
	"azad/internal/node"
	"azad/internal/store"
	"azad/internal/xray"
)

// A node counts as online while its agent has been in touch recently. The agent holds a sync request open
// for 25 seconds and reports every 10, so 45 seconds of silence means something is wrong.
const nodeOnlineWindow = 45

var hostRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$`)

type nodeView struct {
	store.Node
	Online bool `json:"online"`
}

func nodeViews(ns []store.Node) []nodeView {
	now := time.Now().Unix()
	out := make([]nodeView, len(ns))
	for k, n := range ns {
		out[k] = nodeView{Node: n, Online: n.Enable && n.LastSeen > 0 && now-n.LastSeen < nodeOnlineWindow}
	}
	return out
}

func (s *Server) listNodes(w http.ResponseWriter, r *http.Request) {
	ns, err := s.St.NodeList()
	if err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"nodes": nodeViews(ns), "panel": s.panelURL(r), "secure": s.Svc.TLSEnabled()})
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
	}
	out := []brief{}
	for _, v := range nodeViews(ns) {
		out = append(out, brief{v.ID, v.Name, v.Country, v.Enable, v.Online})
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
	return scheme + "://" + net.JoinHostPort(s.hostFor(r), port) + normBase(s.St.Setting("web_base"))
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
	writeJSON(w, 200, map[string]any{"node": n, "token": tok, "panel": s.panelURL(r), "secure": s.Svc.TLSEnabled()})
}

func (s *Server) updateNode(w http.ResponseWriter, r *http.Request) {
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
	}
	if !readJSON(w, r, &in) {
		return
	}
	cur.Name, cur.Country, cur.Host = in.Name, in.Country, in.Host
	if in.Enable != nil {
		cur.Enable = *in.Enable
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
	writeJSON(w, 200, map[string]any{"node": cur, "token": tok, "panel": s.panelURL(r), "secure": s.Svc.TLSEnabled()})
}

func (s *Server) deleteNode(w http.ResponseWriter, r *http.Request) {
	cur, err := s.St.Node(pathID(r))
	if err != nil {
		fail(w, 404, errors.New("node not found"))
		return
	}
	if err := s.St.DeleteNode(cur.ID); err != nil {
		fail(w, 409, err)
		return
	}
	s.St.Audit(actorOf(r), "node.delete", cur.Name)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// nodeServer is the endpoint set a node's agent talks to. It has its own authentication (the node token),
// so it is not behind the login or the CSRF header.
func (s *Server) nodeServer() *node.Server {
	return &node.Server{St: s.St, ClientIP: s.clientIP}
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
