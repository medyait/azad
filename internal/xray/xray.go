// Azad — MedyaIT · designed by Saeed

// Package xray: generates Xray-core config from the database, supervises the process,
// reads traffic stats and adds/removes users live via the Xray API (CLI based, no gRPC deps).
package xray

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"azad/internal/adblock"
	"azad/internal/store"
	warpconfig "azad/internal/warp"
)

const apiPort = 10085

func Tag(id int64) string { return fmt.Sprintf("in-%d", id) }

// Eligible reports whether a client may currently connect.
func Eligible(c store.Client, now int64) bool {
	if !c.Enable {
		return false
	}
	if c.Expiry > 0 && c.Expiry <= now {
		return false
	}
	if c.TotalBytes > 0 && c.Used() >= c.TotalBytes {
		return false
	}
	return true
}

type Manager struct {
	St      *store.Store
	Bin     string
	Dir     string
	APIAddr string

	mu     sync.Mutex
	emu    sync.Mutex
	probeM sync.Mutex // one WARP self-test at a time
	lerr   string
	cmd    *exec.Cmd
	done   chan struct{}
	rules  []json.RawMessage // routing rules of the running core (guarded by mu)
	ports  []int             // its proxy ports (guarded by mu)

	logSeen atomic.Bool // the log left by an older version was looked at once
	dirty   atomic.Bool // the running core may differ from the database (a restart that was needed failed)

	smu   sync.Mutex          // guards prev and carry
	prev  map[string][2]int64 // absolute counters at the last successful read (this core's lifetime)
	carry map[string][2]int64 // traffic read from a core just before it was stopped, not yet handed out
}

func New(st *store.Store, bin, dir string) *Manager {
	return &Manager{St: st, Bin: bin, Dir: dir, APIAddr: fmt.Sprintf("127.0.0.1:%d", apiPort)}
}

func (m *Manager) env() []string {
	return append(os.Environ(), "XRAY_LOCATION_ASSET="+m.AssetDir())
}

// OverrideDir is where an updated geosite.dat lives. It sits in the data dir because the service cannot write next to the binary.
func (m *Manager) OverrideDir() string { return filepath.Join(m.Dir, "assets") }

// BinAssetDir holds the geoip.dat/geosite.dat that the installer put next to xray.
func (m *Manager) BinAssetDir() string { return filepath.Dir(m.Bin) }

// AssetDir is the folder Xray reads its geo files from: the updated copy when there is one, else the installer's.
func (m *Manager) AssetDir() string {
	if _, err := os.Stat(filepath.Join(m.OverrideDir(), "geosite.dat")); err == nil {
		if _, err := os.Stat(filepath.Join(m.OverrideDir(), "geoip.dat")); err == nil {
			return m.OverrideDir()
		}
	}
	return m.BinAssetDir()
}

// CheckAssets runs `xray run -test` on a minimal config that uses the ad list, with dir as the asset folder.
func (m *Manager) CheckAssets(dir string) error {
	cfg, err := withBlockOutbound([]byte(`{"outbounds":[{"protocol":"freedom","tag":"direct"},{"tag":"block"}],`+
		`"routing":{"rules":[{"type":"field","domain":["geosite:category-ads-all"],"outboundTag":"block"}]}}`), m.Version())
	if err != nil {
		return err
	}
	f := filepath.Join(dir, "check.json")
	if err := os.WriteFile(f, cfg, 0o600); err != nil {
		return err
	}
	defer os.Remove(f)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, m.Bin, "run", "-test", "-c", f)
	cmd.Env = append(os.Environ(), "XRAY_LOCATION_ASSET="+dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (m *Manager) runCmd(timeout time.Duration, stdoutOnly bool, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, m.Bin, args...)
	cmd.Env = m.env()
	if stdoutOnly {
		return cmd.Output()
	}
	return cmd.CombinedOutput()
}

// ---------- config ----------

func clientSettings(i store.Inbound, cs []store.Client) []map[string]any {
	out := make([]map[string]any, 0, len(cs))
	for _, c := range cs {
		switch i.Protocol {
		case "vless":
			m := map[string]any{"id": c.UUID, "email": c.Email}
			if i.Security == "reality" && i.Network == "tcp" {
				m["flow"] = "xtls-rprx-vision"
			}
			out = append(out, m)
		case "vmess":
			out = append(out, map[string]any{"id": c.UUID, "email": c.Email, "alterId": 0})
		case "trojan":
			out = append(out, map[string]any{"password": c.UUID, "email": c.Email})
		}
	}
	return out
}

func streamSettings(i store.Inbound, cert, key string) (map[string]any, error) {
	st := map[string]any{"network": i.Network, "security": i.Security}
	switch i.Network {
	case "ws":
		ws := map[string]any{"path": i.Path}
		if i.Host != "" {
			ws["headers"] = map[string]any{"Host": i.Host}
		}
		st["wsSettings"] = ws
	case "grpc":
		st["grpcSettings"] = map[string]any{"serviceName": i.Path}
	}
	switch i.Security {
	case "reality":
		st["realitySettings"] = map[string]any{
			"show": false, "dest": i.RealityDest, "xver": 0,
			"serverNames": []string{i.RealitySNI}, "privateKey": i.RealityPriv, "shortIds": []string{i.RealitySID},
		}
	case "tls":
		if cert == "" || key == "" {
			return nil, fmt.Errorf("inbound %q uses TLS but no certificate is configured", i.Remark)
		}
		tls := map[string]any{"certificates": []any{map[string]any{"certificateFile": cert, "keyFile": key}}}
		if i.Host != "" {
			tls["serverName"] = i.Host
		}
		st["tlsSettings"] = tls
	}
	return st, nil
}

// BuildConfig renders the full Xray config from the database, applying the optional ad blocker, in the form the
// installed core understands.
func (m *Manager) BuildConfig() ([]byte, error) {
	b, err := m.buildConfig()
	if err != nil {
		return nil, err
	}
	return withBlockOutbound(b, m.Version())
}

func (m *Manager) buildConfig() ([]byte, error) {
	b, err := m.buildBase()
	if err == nil && m.St.Setting("block_ir") == "1" {
		b, err = withBlockIR(b, m.hasGeoList(iranList))
	}
	if err != nil || m.St.Setting("adblock") != "1" {
		return b, err
	}
	custom, err := adblock.ParseCustom(m.St.Setting("adblock_custom"))
	if err != nil {
		log.Printf("adblock: ignoring the custom list: %v", err) // the panel validates on save, so this only happens with a hand-edited database
		custom = nil
	}
	return withAdBlock(b, custom)
}

// withAdBlock routes well-known ad and tracker domains (geosite:category-ads-all, shipped with Xray)
// to the blackhole outbound. It is inserted right after the leading private-network and bittorrent
// blocks so it also wins over any rule appended after them (for example WARP routes).
func withAdBlock(cfg []byte, custom []string) ([]byte, error) {
	var doc map[string]any
	if err := json.Unmarshal(cfg, &doc); err != nil {
		return nil, err
	}
	rt, ok := doc["routing"].(map[string]any)
	if !ok {
		return cfg, nil
	}
	rules, _ := rt["rules"].([]any)
	at := 0
	for i, r := range rules {
		if rm, ok := r.(map[string]any); ok {
			if _, isProto := rm["protocol"]; isProto {
				at = i + 1
			}
		}
	}
	rule := map[string]any{"type": "field", "domain": append([]string{"geosite:category-ads-all"}, custom...), "outboundTag": "block"}
	out := append(append(append([]any{}, rules[:at]...), rule), rules[at:]...)
	rt["rules"] = out
	return json.MarshalIndent(doc, "", "  ")
}

// iranList is the list of Iranian sites in geosite.dat, most of them outside .ir (digikala.com, aparat.com, ...).
const iranList = "CATEGORY-IR"

// hasGeoList reports whether the geosite.dat in use has the list. A config that names a missing list is rejected
// as a whole by the core, so a rule is only written for a list that is really there.
func (m *Manager) hasGeoList(code string) bool {
	data, err := os.ReadFile(filepath.Join(m.AssetDir(), "geosite.dat"))
	if err != nil {
		return false
	}
	lists, err := adblock.Inspect(data)
	return err == nil && lists[code] > 0
}

// withBlockIR refuses connections to Iran: addresses in geoip:ir, names under .ir and, when the geo file has the
// list, well-known Iranian sites under other endings go to the blackhole.
// Two rules, because one rule needs all its conditions to match: an address rule never sees a request that
// arrives as a name, and the name rule catches those. It sits right after the leading private-network and
// bittorrent blocks, like the ad blocker, so WARP routes added later cannot win over it.
//
// What it does not do: a site outside .ir and outside that list, reached by name, is not matched (the core
// does not resolve names for routing). A client that splits traffic itself never sends Iranian traffic here.
func withBlockIR(cfg []byte, listed bool) ([]byte, error) {
	var doc map[string]any
	if err := json.Unmarshal(cfg, &doc); err != nil {
		return nil, err
	}
	rt, ok := doc["routing"].(map[string]any)
	if !ok {
		return cfg, nil
	}
	rules, _ := rt["rules"].([]any)
	at := 0
	for i, r := range rules {
		if rm, ok := r.(map[string]any); ok {
			if _, isProto := rm["protocol"]; isProto {
				at = i + 1
			}
		}
	}
	names := []string{"domain:ir"}
	if listed {
		names = append(names, "geosite:category-ir")
	}
	add := []any{
		map[string]any{"type": "field", "domain": names, "outboundTag": "block"},
		map[string]any{"type": "field", "ip": []string{"geoip:ir"}, "outboundTag": "block"},
	}
	out := append(append(append([]any{}, rules[:at]...), add...), rules[at:]...)
	rt["rules"] = out
	return json.MarshalIndent(doc, "", "  ")
}

// LocalOnly keeps the inbounds this machine runs itself (node_id 0) and their clients. Inbounds assigned to
// a node are served by that node's agent from the same database rows, never by the core on the panel server.
func LocalOnly(inbs []store.Inbound, clients []store.Client) ([]store.Inbound, []store.Client) {
	local := map[int64]bool{}
	var oi []store.Inbound
	for _, i := range inbs {
		if i.NodeID == 0 {
			local[i.ID] = true
			oi = append(oi, i)
		}
	}
	var oc []store.Client
	for _, c := range clients {
		if local[c.InboundID] {
			oc = append(oc, c)
		}
	}
	return oi, oc
}

// Version returns the core's version line ("Xray 26.x.y ..."), or "" when the binary cannot say.
func (m *Manager) Version() string {
	out, err := m.runCmd(5*time.Second, true, "version")
	if err != nil {
		return ""
	}
	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	return strings.TrimSpace(line)
}

func (m *Manager) buildBase() ([]byte, error) {
	inbs, err := m.St.Inbounds()
	if err != nil {
		return nil, err
	}
	clients, err := m.St.Clients("")
	if err != nil {
		return nil, err
	}
	inbs, clients = LocalOnly(inbs, clients)
	cert, key := m.St.PublicCert() // TLS inbounds use the certificate customers meet, not the panel's own
	routes := map[int64]bool{}
	if m.St.Setting("warp_xray_enabled") == "1" {
		for _, raw := range strings.Split(m.St.Setting("warp_inbound_ids"), ",") {
			if id, e := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); e == nil && id > 0 {
				routes[id] = true
			}
		}
	}
	here := false // WARP is only set up when an inbound of this server goes through it
	for _, i := range inbs {
		here = here || i.Enable && routes[i.ID]
	}
	if here {
		dataDir := m.Dir // the same data directory the panel keeps the WARP files in
		profilePath := filepath.Join(dataDir, "warp", "wgcf-profile.conf")
		profile, err := warpconfig.LoadWithAccount(profilePath, filepath.Join(dataDir, "warp", "wgcf-account.toml"))
		if err != nil {
			return nil, fmt.Errorf("WARP is enabled but its profile cannot be loaded: %w", err)
		}
		profile = m.tuneWarp(m.pinWarp(profile))
		return BuildWithWarpRoutes(inbs, clients, cert, key, time.Now().Unix(), &profile, routes)
	}
	return Build(inbs, clients, cert, key, time.Now().Unix())
}

// Build is the pure config generator (no I/O), kept separate so it can be unit-tested.
func Build(inbs []store.Inbound, clients []store.Client, cert, key string, now int64) ([]byte, error) {
	return BuildWithWarp(inbs, clients, cert, key, now, nil)
}

// BuildWithWarp optionally adds the Cloudflare WARP WireGuard outbound and routes each
// enabled inbound through it. Private-network and bittorrent blocks remain higher priority.
func BuildWithWarp(inbs []store.Inbound, clients []store.Client, cert, key string, now int64, warpProfile *warpconfig.Profile) ([]byte, error) {
	routes := map[int64]bool{}
	for _, i := range inbs {
		if i.Enable {
			routes[i.ID] = true
		}
	}
	return BuildWithWarpRoutes(inbs, clients, cert, key, now, warpProfile, routes)
}

func BuildWithWarpRoutes(inbs []store.Inbound, clients []store.Client, cert, key string, now int64, warpProfile *warpconfig.Profile, routes map[int64]bool) ([]byte, error) {
	byInb := map[int64][]store.Client{}
	for _, c := range usable(inbs, clients) {
		if Eligible(c, now) {
			byInb[c.InboundID] = append(byInb[c.InboundID], c)
		}
	}
	ins := []any{map[string]any{
		"tag": "api", "listen": "127.0.0.1", "port": apiPort, "protocol": "dokodemo-door",
		"settings": map[string]any{"address": "127.0.0.1"},
	}}
	for _, i := range inbs {
		if !i.Enable {
			continue
		}
		ss, err := streamSettings(i, cert, key)
		if err != nil {
			return nil, err
		}
		settings := map[string]any{"clients": clientSettings(i, byInb[i.ID])}
		if i.Protocol == "vless" {
			settings["decryption"] = "none"
		}
		ins = append(ins, map[string]any{
			"tag": Tag(i.ID), "listen": "0.0.0.0", "port": i.Port, "protocol": i.Protocol,
			"settings": settings, "streamSettings": ss,
			"sniffing": map[string]any{"enabled": true, "destOverride": []string{"http", "tls", "quic"}},
		})
	}
	cfg := map[string]any{
		// access must be "none": left out, the core writes every customer's address and every site they open to its log
		"log":   map[string]any{"loglevel": "warning", "access": "none"},
		"api":   map[string]any{"tag": "api", "services": []string{"StatsService", "HandlerService", "RoutingService"}},
		"stats": map[string]any{},
		"policy": map[string]any{"levels": map[string]any{"0": map[string]any{
			"statsUserUplink": true, "statsUserDownlink": true, "statsUserOnline": true}}},
		"inbounds": ins,
		"outbounds": []any{
			map[string]any{"protocol": "freedom", "tag": "direct"},
			map[string]any{"protocol": "blackhole", "tag": "block"},
		},
		"routing": map[string]any{"rules": []any{
			map[string]any{"type": "field", "inboundTag": []string{"api"}, "outboundTag": "api"},
			// Never let users reach the server's own network (e.g. cloud metadata at 169.254.169.254).
			map[string]any{"type": "field", "ip": []string{"geoip:private"}, "outboundTag": "block"},
			map[string]any{"type": "field", "protocol": []string{"bittorrent"}, "outboundTag": "block"},
		}},
	}
	if warpProfile != nil {
		outbounds := cfg["outbounds"].([]any)
		cfg["outbounds"] = append(outbounds, warpProfile.XrayOutbound("warp"))
		// how the panel notices that WARP stopped answering (see OutboundBytes)
		cfg["policy"].(map[string]any)["system"] = map[string]any{"statsOutboundUplink": true, "statsOutboundDownlink": true}
		rules := cfg["routing"].(map[string]any)["rules"].([]any)
		for _, i := range inbs {
			if i.Enable && routes[i.ID] {
				rules = append(rules, map[string]any{"type": "field", "inboundTag": []string{Tag(i.ID)}, "outboundTag": "warp"})
			}
		}
		cfg["routing"].(map[string]any)["rules"] = rules
	}
	return json.MarshalIndent(cfg, "", "  ")
}

// ---------- process ----------

// Dirty reports that the running core may not match the database and a restart is still owed.
func (m *Manager) Dirty() bool { return m.dirty.Load() }

// LastError returns why the last (re)start failed, or "" if it succeeded.
func (m *Manager) LastError() string {
	m.emu.Lock()
	defer m.emu.Unlock()
	return m.lerr
}

// Restart rebuilds the config, validates it with `xray run -test`, then (re)starts the core.
func (m *Manager) Restart() error {
	err := m.restart()
	// A restart that fails leaves the core on its old config while the database already holds the change
	// (a live add/remove failed and its fallback restart failed too, or an edit was saved but could not be
	// applied). The flag makes the watchdog try again; a successful restart is built from the database, so it
	// clears it.
	m.dirty.Store(err != nil)
	m.emu.Lock()
	m.lerr = ""
	if err != nil {
		m.lerr = err.Error()
	}
	m.emu.Unlock()
	return err
}

func (m *Manager) restart() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cfg, err := m.BuildConfig()
	if err != nil {
		return err
	}
	path, err := m.installConfig(cfg)
	if err != nil {
		return err
	}
	m.stopLocked()
	return m.startLocked(path)
}

// installConfig validates cfg with `xray run -test` and atomically installs it as xray-config.json.
// NOTE: Xray picks the config parser from the file extension, so the temp file must also end in .json.
func (m *Manager) installConfig(cfg []byte) (string, error) {
	path := filepath.Join(m.Dir, "xray-config.json")
	tmp := filepath.Join(m.Dir, "xray-config.new.json")
	if err := os.WriteFile(tmp, cfg, 0o600); err != nil {
		return "", err
	}
	if out, err := m.runCmd(15*time.Second, false, "run", "-test", "-c", tmp); err != nil {
		os.Remove(tmp)
		return "", fmt.Errorf("xray rejected the config: %v: %s", err, strings.TrimSpace(string(out)))
	}
	if err := os.Rename(tmp, path); err != nil {
		return "", err
	}
	return path, nil
}

func (m *Manager) startLocked(cfgPath string) error {
	m.TrimLog()
	logf, err := os.OpenFile(m.logPath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	var logStart int64
	if st, e := logf.Stat(); e == nil {
		logStart = st.Size()
	}
	cmd := exec.Command(m.Bin, "run", "-c", cfgPath)
	cmd.Env = m.env()
	cmd.Stdout, cmd.Stderr = logf, logf
	if err := cmd.Start(); err != nil {
		logf.Close()
		return err
	}
	done := make(chan struct{})
	m.cmd, m.done = cmd, done
	m.readRunning(cfgPath)
	m.smu.Lock()
	m.prev = nil // a new core counts from zero
	m.smu.Unlock()
	go func() { _ = cmd.Wait(); logf.Close(); close(done) }()
	// cmd.Start only means the process exists. A config that passes `-test` can still make the core exit
	// at once (a busy port, a WireGuard outbound that cannot start), so wait a moment and say why it died.
	select {
	case <-done:
		m.cmd = nil
		return fmt.Errorf("xray exited right after start: %s", lastLines(filepath.Join(m.Dir, "xray.log"), logStart, 8))
	case <-time.After(startCheck):
	}
	return nil
}

// startCheck is how long a fresh core must stay alive before a restart counts as successful.
const startCheck = 700 * time.Millisecond

// lastLines returns the last n non-empty lines written to path after offset from.
func lastLines(path string, from int64, n int) string {
	b, err := os.ReadFile(path)
	if err != nil || int64(len(b)) <= from {
		return "(no output in xray.log)"
	}
	lines := strings.Split(strings.TrimSpace(string(b[from:])), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, " | ")
}

func (m *Manager) stopLocked() {
	if m.cmd == nil {
		return
	}
	m.finalStats()
	_ = m.cmd.Process.Signal(os.Interrupt)
	select {
	case <-m.done:
	case <-time.After(5 * time.Second):
		_ = m.cmd.Process.Kill()
		<-m.done
	}
	m.cmd = nil
}

func (m *Manager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopLocked()
}

func (m *Manager) Running() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.runningLocked()
}

func (m *Manager) runningLocked() bool {
	if m.cmd == nil {
		return false
	}
	select {
	case <-m.done:
		return false
	default:
		return true
	}
}

// ---------- live user management & stats ----------

// AddUser adds a client to a running inbound without restarting the core.
func (m *Manager) AddUser(i store.Inbound, c store.Client) error {
	if !m.Running() {
		return errors.New("xray not running")
	}
	// `xray api adu` builds a full inbound config from this document before it touches the user
	// manager, so it needs "port" (and "decryption":"none" for VLESS) or it builds nothing.
	settings := map[string]any{"clients": clientSettings(i, []store.Client{c})}
	if i.Protocol == "vless" {
		settings["decryption"] = "none"
	}
	doc := map[string]any{"inbounds": []any{map[string]any{
		"tag": Tag(i.ID), "port": i.Port, "protocol": i.Protocol,
		"settings": settings,
	}}}
	b, _ := json.Marshal(doc)
	f, err := os.CreateTemp(m.Dir, "adu-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, _ = f.Write(b)
	f.Close()
	out, err := m.runCmd(10*time.Second, false, "api", "adu", "--server="+m.APIAddr, f.Name())
	if err != nil {
		return fmt.Errorf("adu: %v: %s", err, nameless(out, c.Email))
	}
	// adu exits 0 even when it fails (bad config, unknown tag, duplicate email); the only
	// reliable success signal is its own summary line.
	if !strings.Contains(string(out), "Added 1 user(s)") {
		return fmt.Errorf("adu: user was not added: %s", nameless(out, c.Email))
	}
	return nil
}

// RemoveUser removes a client from a running inbound without restarting the core.
// Connections the user already has open would go on working after the removal, so they are closed too.
func (m *Manager) RemoveUser(i store.Inbound, email string) error {
	if !m.Running() {
		return errors.New("xray not running")
	}
	var from []string
	if on, err := m.OnlineIPs(); err == nil { // read first: a removed user is no longer listed
		for _, ip := range on[email] {
			from = append(from, ip.IP)
		}
	}
	if err := m.removeUser(i, email); err != nil {
		return err
	}
	if _, err := cutSockets([]int{i.Port}, from); err != nil {
		log.Printf("xray: a user was removed, but open connections could not be closed: %v", err)
	}
	return nil
}

// nameless is a command's output without the user it was about: these errors end up in the system journal.
func nameless(out []byte, email string) string {
	s := strings.TrimSpace(string(out))
	if email != "" {
		s = regexp.MustCompile("(?i)"+regexp.QuoteMeta(email)).ReplaceAllString(s, "(user)")
	}
	return s
}

func (m *Manager) removeUser(i store.Inbound, email string) error {
	out, err := m.runCmd(10*time.Second, false, "api", "rmu", "--server="+m.APIAddr, "-tag="+Tag(i.ID), email)
	if err != nil {
		return fmt.Errorf("rmu: %v: %s", err, nameless(out, email))
	}
	// rmu also exits 0 on failure. A user that is already gone is fine; an unknown inbound
	// ("handler not found") or any other failure is not, so the caller can fall back to a restart.
	res := string(out)
	if strings.Contains(res, "Removed 1 user(s)") {
		return nil
	}
	if strings.Contains(res, "not found") && !strings.Contains(res, "handler not found") {
		return nil
	}
	return fmt.Errorf("rmu: user was not removed: %s", nameless(out, email))
}

type flex int64

func (f *flex) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	*f = flex(n)
	return err
}

// QueryStats returns per-user [up, down] byte deltas since the last successful call.
//
// It reads the core's absolute counters and keeps the previous reading, instead of asking the core to
// reset them. With a reset, a read whose answer was lost (timeout, parse error, panel killed before the
// bytes reached the database) took that traffic with it. Here a failed read changes nothing, and the next
// one returns everything since the last good reading.
//
// A counter that went down means the core was restarted (or the counter was recreated): its value is then
// all new traffic. Traffic read from the old core just before a restart (finalStats) is added once.
func (m *Manager) QueryStats() (map[string][2]int64, error) {
	if !m.Running() {
		return nil, errors.New("xray not running")
	}
	cur, err := m.readAbs(15 * time.Second)
	if err != nil {
		return nil, err
	}
	m.smu.Lock()
	defer m.smu.Unlock()
	return m.takeLocked(cur), nil
}

// takeLocked turns absolute counters into deltas and stores them as the new reference.
func (m *Manager) takeLocked(cur map[string][2]int64) map[string][2]int64 {
	out := map[string][2]int64{}
	for email, c := range cur {
		p := m.prev[email] // zero when unknown: a user first seen on this core
		var d [2]int64
		for k := 0; k < 2; k++ {
			d[k] = c[k] - p[k]
			if d[k] < 0 {
				d[k] = c[k]
			}
		}
		if d[0] != 0 || d[1] != 0 {
			out[email] = d
		}
	}
	for email, c := range m.carry {
		o := out[email]
		o[0] += c[0]
		o[1] += c[1]
		out[email] = o
	}
	m.carry = nil
	if m.prev == nil {
		m.prev = map[string][2]int64{}
	}
	for email, c := range cur { // users missing from this reading keep their old reference
		m.prev[email] = c
	}
	return out
}

// finalStats reads the counters of the core that is about to stop, so the traffic since the last sample is
// not lost on every restart. The caller holds m.mu.
func (m *Manager) finalStats() {
	select {
	case <-m.done:
		return // already dead
	default:
	}
	cur, err := m.readAbs(3 * time.Second)
	if err != nil {
		return
	}
	m.smu.Lock()
	defer m.smu.Unlock()
	d := m.takeLocked(cur)
	if m.carry == nil {
		m.carry = map[string][2]int64{}
	}
	for email, v := range d {
		c := m.carry[email]
		c[0] += v[0]
		c[1] += v[1]
		m.carry[email] = c
	}
}

// readAbs returns the core's absolute per-user [up, down] counters.
// OutboundBytes returns what the running core has sent and received through one outbound since it started.
func (m *Manager) OutboundBytes(tag string) (up, down int64, err error) {
	v, err := m.readCounters(5*time.Second, "outbound", "outbound>>>"+tag+">>>")
	return v[tag][0], v[tag][1], err
}

func (m *Manager) readAbs(timeout time.Duration) (map[string][2]int64, error) {
	return m.readCounters(timeout, "user", "user>>>")
}

func (m *Manager) readCounters(timeout time.Duration, kind, pattern string) (map[string][2]int64, error) {
	out, err := m.runCmd(timeout, true, "api", "statsquery", "--server="+m.APIAddr, "-pattern", pattern)
	if err != nil {
		return nil, err
	}
	var r struct {
		Stat []struct {
			Name  string `json:"name"`
			Value flex   `json:"value"`
		} `json:"stat"`
	}
	if err := json.Unmarshal(out, &r); err != nil {
		return nil, fmt.Errorf("parse stats: %w", err)
	}
	res := map[string][2]int64{}
	for _, s := range r.Stat {
		p := strings.Split(s.Name, ">>>") // user>>>EMAIL>>>traffic>>>uplink, or outbound>>>TAG>>>...
		if len(p) != 4 || p[0] != kind {
			continue
		}
		v := res[p[1]]
		if p[3] == "uplink" {
			v[0] += int64(s.Value)
		} else if p[3] == "downlink" {
			v[1] += int64(s.Value)
		}
		res[p[1]] = v
	}
	return res, nil
}

// ---------- keys ----------

func GenRealityKeys() (priv, pub string, err error) {
	k, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	enc := base64.RawURLEncoding
	return enc.EncodeToString(k.Bytes()), enc.EncodeToString(k.PublicKey().Bytes()), nil
}

func GenShortID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
