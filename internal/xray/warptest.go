// Azad — MedyaIT · designed by Saeed

package xray

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	warpconfig "azad/internal/warp"
)

// WarpReport is the result of sending real traffic through a WARP profile.
type WarpReport struct {
	OK          bool     `json:"ok"`
	Step        string   `json:"step,omitempty"`  // endpoint, config, start, tunnel: where it broke
	Error       string   `json:"error,omitempty"` // the reason, as exact as we have it
	Warp        string   `json:"warp,omitempty"`  // Cloudflare's own verdict: on, plus or off
	IP          string   `json:"ip,omitempty"`
	Loc         string   `json:"loc,omitempty"`
	Colo        string   `json:"colo,omitempty"`
	DNS         string   `json:"dns,omitempty"` // ok, or why a domain name could not be fetched through the tunnel
	Endpoint    string   `json:"endpoint,omitempty"`
	EndpointIPs []string `json:"endpointIps,omitempty"`
	Via         string   `json:"via,omitempty"` // the IPv4 address actually used for the endpoint
	Log         string   `json:"log,omitempty"`
	Ms          int64    `json:"ms"`
	Port        int      `json:"port,omitempty"`       // the UDP port that answered
	NoReserved  bool     `json:"noReserved,omitempty"` // it only answered without the reserved bytes
	Tried       []string `json:"tried,omitempty"`      // what was tried, when nothing answered
}

// WarpPorts are the UDP ports Cloudflare documents for WARP's WireGuard endpoint. A provider or a firewall on the
// way may drop one and let another through.
var WarpPorts = []string{"2408", "500", "1701", "4500"}

// warpAttempt is how long one port gets: the handshake is sent at once and repeated after five seconds.
var warpAttempt = 7 * time.Second

type warpCandidate struct {
	port     string
	reserved bool
}

// warpCandidates lists what to try, best first: what worked last time, the profile as it is, the same without the
// reserved bytes, then the other documented ports.
func (m *Manager) warpCandidates(port string) []warpCandidate {
	var out []warpCandidate
	seen := map[warpCandidate]bool{}
	add := func(c warpCandidate) {
		if c.port != "" && !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	if m.St != nil {
		if p := m.St.Setting("warp_port"); validPort(p) {
			add(warpCandidate{p, m.St.Setting("warp_no_reserved") != "1"})
		}
	}
	add(warpCandidate{port, true})
	add(warpCandidate{port, false})
	for _, p := range WarpPorts {
		add(warpCandidate{p, true})
	}
	return out
}

func validPort(p string) bool {
	n, err := strconv.Atoi(p)
	return err == nil && n > 0 && n < 65536
}

// tuneWarp applies the port (and the reserved choice) that last worked on this server.
func (m *Manager) tuneWarp(p warpconfig.Profile) warpconfig.Profile {
	if m.St == nil {
		return p
	}
	if port := m.St.Setting("warp_port"); validPort(port) {
		if host, _, err := net.SplitHostPort(p.Endpoint); err == nil {
			p.Endpoint = net.JoinHostPort(host, port)
		}
	}
	if m.St.Setting("warp_no_reserved") == "1" {
		p.Reserved = nil
	}
	return p
}

// KeepWarpChoice stores what a successful test found, so the running core uses it. It reports whether it changed.
func (m *Manager) KeepWarpChoice(rep WarpReport) bool {
	if m.St == nil || !rep.OK || rep.Port == 0 {
		return false
	}
	port, nores := strconv.Itoa(rep.Port), ""
	if rep.NoReserved {
		nores = "1"
	}
	if m.St.Setting("warp_port") == port && m.St.Setting("warp_no_reserved") == nores {
		return false
	}
	_ = m.St.SetSetting("warp_port", port)
	_ = m.St.SetSetting("warp_no_reserved", nores)
	return true
}

// traceTargets: Cloudflare's trace page names the egress IP and tells whether the request came through
// WARP. The first is fetched by address (tunnel only), the second by name (tunnel and DNS).
var traceTargets = []string{"https://1.1.1.1/cdn-cgi/trace", "https://www.cloudflare.com/cdn-cgi/trace"}

// TestWarp runs the profile in a throw-away core on a local SOCKS port, fetches Cloudflare's trace page
// through it and reports what happened. It does not touch the running core or the stored settings.
func (m *Manager) TestWarp(ctx context.Context, p warpconfig.Profile) WarpReport {
	rep := WarpReport{Endpoint: p.Endpoint}
	host, _, _ := net.SplitHostPort(p.Endpoint)
	if ip := net.ParseIP(host); ip != nil {
		rep.EndpointIPs = []string{ip.String()}
	} else {
		rc, cancel := context.WithTimeout(ctx, 6*time.Second)
		ips, err := net.DefaultResolver.LookupHost(rc, host)
		cancel()
		if err != nil || len(ips) == 0 {
			rep.Step, rep.Error = "endpoint", fmt.Sprintf("this server cannot resolve %s: %v", host, err)
			return rep
		}
		rep.EndpointIPs = ips
	}
	pinned := m.pinWarp(p)
	if pinned.Endpoint != p.Endpoint {
		rep.Via = pinned.Endpoint
	}
	rep = m.tryWarp(ctx, pinned, traceTargets, rep)
	if rep.OK && rep.Warp != "on" && rep.Warp != "plus" {
		rep.OK, rep.Step = false, "tunnel"
		rep.Error = fmt.Sprintf("traffic got out, but Cloudflare says it did not use WARP (warp=%s)", rep.Warp)
	}
	return rep
}

// tryWarp probes one candidate after another until one carries traffic. When none does, the report of the
// profile's own setting is returned, with the list of what else was tried.
func (m *Manager) tryWarp(ctx context.Context, p warpconfig.Profile, targets []string, rep WarpReport) WarpReport {
	host, port, err := net.SplitHostPort(p.Endpoint)
	if err != nil {
		return m.probe(ctx, p.XrayOutbound("warp"), targets, rep)
	}
	var first *WarpReport
	var tried []string
	t0 := time.Now()
	for _, c := range m.warpCandidates(port) {
		if first != nil && ctx.Err() != nil {
			break
		}
		if !c.reserved && len(p.Reserved) == 0 {
			continue // there are none to leave out
		}
		q := p
		q.Endpoint = net.JoinHostPort(host, c.port)
		label := "udp/" + c.port
		if !c.reserved {
			q.Reserved = nil
			label += " without reserved"
		}
		one, cancel := context.WithTimeout(ctx, warpAttempt)
		r := m.probe(one, q.XrayOutbound("warp"), targets[:1], rep)
		cancel()
		if r.OK {
			if full := m.probe(ctx, q.XrayOutbound("warp"), targets, rep); full.OK {
				r = full
			}
			r.Port, _ = strconv.Atoi(c.port)
			r.NoReserved = !c.reserved
			r.Ms = time.Since(t0).Milliseconds()
			if c.port != port {
				r.Via = q.Endpoint
			}
			return r
		}
		if r.Step != "tunnel" {
			return r // the core itself does not start: another port would not change that
		}
		tried = append(tried, label)
		if first == nil {
			first = &r
		}
	}
	if first == nil {
		return m.probe(ctx, p.XrayOutbound("warp"), targets, rep)
	}
	first.Tried, first.Ms = tried, time.Since(t0).Milliseconds()
	return *first
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

var logHint = regexp.MustCompile(`(?i)wireguard|handshake|error|fail|reserved|timeout|refused|denied`)

func hintLines(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var keep []string
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" && logHint.MatchString(l) {
			keep = append(keep, l)
		}
	}
	if len(keep) > 6 {
		keep = keep[len(keep)-6:]
	}
	out := strings.Join(keep, " | ")
	if len(out) > 900 {
		out = out[len(out)-900:]
	}
	return out
}

func parseTrace(body string) map[string]string {
	kv := map[string]string{}
	for _, l := range strings.Split(body, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), "="); ok {
			kv[k] = v
		}
	}
	return kv
}

// probe starts a core whose only outbound is `outbound` and fetches each target through it.
func (m *Manager) probe(ctx context.Context, outbound map[string]any, targets []string, rep WarpReport) WarpReport {
	m.probeM.Lock()
	defer m.probeM.Unlock()
	t0 := time.Now()
	defer func() { rep.Ms = time.Since(t0).Milliseconds() }()

	dir, err := os.MkdirTemp(m.Dir, "warp-test-")
	if err != nil {
		rep.Step, rep.Error = "config", err.Error()
		return rep
	}
	defer os.RemoveAll(dir)
	port, err := freePort()
	if err != nil {
		rep.Step, rep.Error = "config", err.Error()
		return rep
	}
	cfg, _ := json.Marshal(map[string]any{
		"log": map[string]any{"loglevel": "debug"},
		"inbounds": []any{map[string]any{"tag": "in", "listen": "127.0.0.1", "port": port, "protocol": "socks",
			"settings": map[string]any{"auth": "noauth", "udp": false}}},
		"outbounds": []any{outbound},
	})
	cfgPath, logPath := filepath.Join(dir, "config.json"), filepath.Join(dir, "xray.log")
	if err := os.WriteFile(cfgPath, cfg, 0o600); err != nil {
		rep.Step, rep.Error = "config", err.Error()
		return rep
	}
	if out, err := m.runCmd(15*time.Second, false, "run", "-test", "-c", cfgPath); err != nil {
		rep.Step, rep.Error = "config", "xray rejected the WARP configuration: "+strings.TrimSpace(string(out))
		return rep
	}
	logf, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		rep.Step, rep.Error = "config", err.Error()
		return rep
	}
	cmd := exec.Command(m.Bin, "run", "-c", cfgPath)
	cmd.Env = m.env()
	cmd.Stdout, cmd.Stderr = logf, logf
	if err := cmd.Start(); err != nil {
		logf.Close()
		rep.Step, rep.Error = "start", err.Error()
		return rep
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); logf.Close(); close(done) }()
	defer func() {
		_ = cmd.Process.Signal(os.Interrupt)
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
	}()

	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	ready := false
	for i := 0; i < 50 && !ready; i++ {
		select {
		case <-done:
			rep.Step, rep.Error, rep.Log = "start", "xray stopped right after start", hintLines(logPath)
			return rep
		case <-ctx.Done():
			rep.Step, rep.Error = "start", ctx.Err().Error()
			return rep
		case <-time.After(100 * time.Millisecond):
		}
		if c, err := net.DialTimeout("tcp", addr, 200*time.Millisecond); err == nil {
			c.Close()
			ready = true
		}
	}
	if !ready {
		rep.Step, rep.Error, rep.Log = "start", "the test core did not open its local port", hintLines(logPath)
		return rep
	}

	proxy, _ := url.Parse("socks5://" + addr)
	cl := &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true, TLSHandshakeTimeout: 12 * time.Second}}
	fetch := func(target string) (map[string]string, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return nil, err
		}
		resp, err := cl.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("answered HTTP %d", resp.StatusCode)
		}
		return parseTrace(string(b)), nil
	}
	var firstErr error
	for i, target := range targets {
		kv, err := fetch(target)
		if err != nil {
			if i == 0 {
				firstErr = err
			} else if rep.IP != "" {
				rep.DNS = "failed: " + err.Error() // the tunnel works, name lookups through it do not
			}
			continue
		}
		if rep.IP == "" {
			rep.IP, rep.Warp, rep.Loc, rep.Colo = kv["ip"], kv["warp"], kv["loc"], kv["colo"]
		}
		if i > 0 {
			rep.DNS = "ok"
		}
	}
	if rep.IP == "" {
		rep.Step = "tunnel"
		rep.Error = "nothing came back through the WARP tunnel"
		if firstErr != nil {
			rep.Error += ": " + firstErr.Error()
		}
		rep.Log = hintLines(logPath)
		return rep
	}
	rep.OK = true
	return rep
}

// pinWarp makes the WARP endpoint an IPv4 address (see Profile.PinIPv4). When the name cannot be
// resolved right now it falls back to the address that worked last time, if there is one.
func (m *Manager) pinWarp(p warpconfig.Profile) warpconfig.Profile {
	host, _, err := net.SplitHostPort(p.Endpoint)
	if err != nil {
		return p
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	q, err := p.PinIPv4(ctx)
	key := "warp_ep4_" + host
	if err == nil {
		if m.St != nil && q.Endpoint != p.Endpoint && m.St.Setting(key) != q.Endpoint {
			_ = m.St.SetSetting(key, q.Endpoint)
		}
		return q
	}
	if m.St != nil {
		if cached := m.St.Setting(key); cached != "" {
			p.Endpoint = cached
		}
	}
	return p
}

// PinWarp is pinWarp for other packages (the system tunnel config).
func (m *Manager) PinWarp(p warpconfig.Profile) warpconfig.Profile { return m.tuneWarp(m.pinWarp(p)) }
