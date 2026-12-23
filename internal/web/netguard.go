package web

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"time"

	"azad/internal/store"
)

// Who may even reach the panel port.
//
// The allowlist (`panel_allow`) is checked twice. First on the TCP connection, before a single TLS byte is
// sent: a stranger gets a closed connection and never sees the panel's certificate, which is what would link
// this IP to the panel's domain (certificates are public in Certificate Transparency logs). Then on the HTTP
// request, with the client address read the usual way, so a panel behind a trusted CDN is covered too.
//
// This is a second wall. The cloud firewall (security group) is the first; it never lets the packet in at all.

// exposure remembers which public addresses touched the panel port, so the panel can tell the owner the
// port is open to the Internet from evidence instead of a guess: any public address that connected and never
// got a real answer from the panel (scanners find an open port within hours) proves it.
type exposure struct {
	mu      sync.Mutex
	hits    map[netip.Addr]time.Time
	blocked map[netip.Addr]time.Time
	known   map[netip.Addr]bool
}

const exposureWindow = 24 * time.Hour

func publicAddr(a netip.Addr) bool {
	return a.IsValid() && !a.IsPrivate() && !a.IsLoopback() && !a.IsLinkLocalUnicast() && !a.IsUnspecified() && !a.IsMulticast()
}

func (e *exposure) hit(a netip.Addr, blocked bool) {
	if !publicAddr(a) {
		return
	}
	now := time.Now()
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.hits == nil {
		e.hits, e.blocked, e.known = map[netip.Addr]time.Time{}, map[netip.Addr]time.Time{}, map[netip.Addr]bool{}
	}
	e.hits[a] = now
	if blocked {
		e.blocked[a] = now
	}
	if len(e.hits) > 2000 { // a scan can bring thousands of addresses: forget the old ones
		cut := now.Add(-exposureWindow)
		for k, t := range e.hits {
			if t.Before(cut) {
				delete(e.hits, k)
				delete(e.blocked, k)
			}
		}
		for k := range e.hits { // still too many: drop arbitrary entries, the count only needs to be "many"
			if len(e.hits) <= 1500 {
				break
			}
			delete(e.hits, k)
			delete(e.blocked, k)
		}
	}
}

// know marks an address that got a real answer from the panel (someone who has the secret path, an agent).
func (e *exposure) know(a netip.Addr) {
	if !publicAddr(a) {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.known == nil {
		e.hits, e.blocked, e.known = map[netip.Addr]time.Time{}, map[netip.Addr]time.Time{}, map[netip.Addr]bool{}
	}
	e.known[a] = true
}

// stats counts, over the last 24 hours, public addresses the panel let in but never knew (strangers) and
// those the allowlist turned away (blocked).
func (e *exposure) stats() (strangers, blocked int) {
	cut := time.Now().Add(-exposureWindow)
	e.mu.Lock()
	defer e.mu.Unlock()
	for a, t := range e.hits {
		if t.Before(cut) || e.known[a] {
			continue
		}
		if bt, ok := e.blocked[a]; ok && !bt.Before(cut) {
			blocked++
		} else {
			strangers++
		}
	}
	return
}

// nodeAddrCache holds the addresses of the registered nodes: an agent reaches the panel port from its own
// machine, so the allowlist lets those through without the owner typing them in.
type nodeAddrCache struct {
	mu sync.RWMutex
	m  map[netip.Addr]bool
}

func (c *nodeAddrCache) has(a netip.Addr) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.m[a]
}

func (c *nodeAddrCache) list() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	var out []string
	for a := range c.m {
		out = append(out, a.String())
	}
	sort.Strings(out)
	return out
}

// refresh resolves the node hosts. A host that does not resolve keeps no entry; the others are unaffected.
func (c *nodeAddrCache) refresh(ns []store.Node) {
	m := map[netip.Addr]bool{}
	for _, n := range ns {
		h := strings.TrimSpace(n.Host)
		if h == "" || !n.Enable {
			continue
		}
		if a, err := netip.ParseAddr(h); err == nil {
			m[a.Unmap()] = true
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", h)
		cancel()
		if err != nil {
			continue
		}
		for _, a := range ips {
			m[a.Unmap()] = true
		}
	}
	c.mu.Lock()
	c.m = m
	c.mu.Unlock()
}

func (s *Server) refreshNodeAddrs() {
	if ns, err := s.St.NodeList(); err == nil {
		s.nodeIPs.refresh(ns)
	}
}

// allowOn reports whether an allowlist is set.
func (s *Server) allowOn() bool { return len(s.allowRules()) > 0 }

func (s *Server) allowRules() []netip.Prefix { return s.allow.get(s.St.Setting("panel_allow")) }

// ipAllowed decides one address. With no list everything is allowed; with one, the machine itself (so an SSH
// tunnel or a local reverse proxy always works), the listed addresses and the registered nodes are.
func (s *Server) ipAllowed(a netip.Addr) bool {
	a = a.Unmap()
	rules := s.allowRules()
	if len(rules) == 0 || a.IsLoopback() || inPrefixes(a, rules) {
		return true
	}
	return s.nodeIPs.has(a)
}

// peerAllowed is the check on a raw connection. A connection from a trusted proxy is let through here: the
// address behind it is only known once the request is read, and the HTTP check decides it.
func (s *Server) peerAllowed(a netip.Addr) bool {
	if s.ipAllowed(a) {
		return true
	}
	return inPrefixes(a, s.trust.get(s.St.Setting("trusted_proxies")))
}

// requestAllowed decides one request while an allowlist is on.
//   - The machine itself passes (an SSH tunnel). A loopback connection that carries a forwarding header is not that:
//     it is a local reverse proxy that was not listed as trusted, so who is behind it is unknown, and it is refused.
//   - A registered node passes for the agents' API only. A node that was taken over must not reach the login page.
func (s *Server) requestAllowed(r *http.Request) bool {
	a, err := netip.ParseAddr(s.clientIP(r))
	if err != nil {
		return false
	}
	a = a.Unmap()
	if a.IsLoopback() {
		for _, h := range []string{"X-Forwarded-For", "X-Real-IP", "CF-Connecting-IP", "Forwarded"} {
			if r.Header.Get(h) != "" {
				return false
			}
		}
		return true
	}
	return inPrefixes(a, s.allowRules()) || s.nodeIPs.has(a) && s.onNodePath(r)
}

// allowGate is the second check, on the request. A refused request is dropped with no answer at all.
func (s *Server) allowGate(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.allowOn() {
			if !s.requestAllowed(r) {
				s.exp.hit(peerOf(r.RemoteAddr), true)
				panic(http.ErrAbortHandler)
			}
		}
		rec := &statusRec{ResponseWriter: w}
		h.ServeHTTP(rec, r)
		if rec.code < 400 { // the panel really answered: whoever this is has the secret path
			s.exp.know(peerOf(r.RemoteAddr))
		}
	})
}

func peerOf(remote string) netip.Addr {
	h, _, err := net.SplitHostPort(remote)
	if err != nil {
		h = remote
	}
	a, err := netip.ParseAddr(h)
	if err != nil {
		return netip.Addr{}
	}
	return a.Unmap()
}

// guardedListener drops connections the check refuses, before the TLS handshake.
type guardedListener struct {
	net.Listener
	allow func(netip.Addr) bool
	note  func(a netip.Addr, blocked bool)
}

func (l *guardedListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		a := peerOf(c.RemoteAddr().String())
		if !a.IsValid() {
			return c, nil
		}
		ok := l.allow(a)
		l.note(a, !ok)
		if ok {
			return c, nil
		}
		_ = c.Close()
	}
}

// localAddr reports whether an address belongs to this machine (so a panel_bind that names it can work).
func localAddr(a netip.Addr) bool {
	a = a.Unmap()
	if a.IsLoopback() {
		return true
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, x := range addrs {
		if ip, ok := x.(*net.IPNet); ok {
			if b, ok := netip.AddrFromSlice(ip.IP); ok && b.Unmap() == a {
				return true
			}
		}
	}
	return false
}
