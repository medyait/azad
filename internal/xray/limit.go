// Azad — MedyaIT · designed by Saeed

package xray

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"time"
)

// SrcBan blocks one user when they connect from one source address (an IP, or an IPv6 /64).
type SrcBan struct {
	Email  string
	Source string
}

// BanTag is the routing rule tag of a ban; it is stable and unique per user and address.
func BanTag(b SrcBan) string {
	h := sha1.Sum([]byte(b.Email + "\x00" + b.Source))
	return "azad-lim-" + hex.EncodeToString(h[:6])
}

// SetBans makes bs the complete set of device blocks on the running core, without restarting it. A block only
// refuses new connections; CutSources ends the ones that are already open.
//
// The whole routing table is written each time, with the blocks right after the api rule. They cannot simply be
// appended: the core takes the first rule that matches, so a WARP route (which catches everything on its
// inbound) would win and the device limit would do nothing there. The core swaps the table in one step, so no
// connection is ever routed by half of it. The api rule must stay in the table, or the control port loops back
// into itself until the core runs out of files.
func (m *Manager) SetBans(bs []SrcBan) error {
	// held until the core has the table: a restart in between would put the rules of the old config on the new core
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.runningLocked() {
		return errors.New("xray not running")
	}
	if len(m.rules) == 0 {
		return errors.New("the routing rules of the running core are unknown")
	}
	rules := []any{m.rules[0]}
	for _, b := range bs {
		if !validSource(b.Source) { // one bad address would make the core refuse the whole table
			continue
		}
		rules = append(rules, map[string]any{
			"type": "field", "ruleTag": BanTag(b), "user": []string{b.Email},
			"source": []string{b.Source}, "outboundTag": "block",
		})
	}
	for _, r := range m.rules[1:] {
		rules = append(rules, r)
	}
	doc, _ := json.Marshal(map[string]any{"routing": map[string]any{"rules": rules}})
	f, err := os.CreateTemp(m.Dir, "adrules-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, _ = f.Write(doc)
	f.Close()
	out, err := m.runCmd(20*time.Second, false, "api", "adrules", "--server="+m.APIAddr, f.Name())
	if err != nil {
		return fmt.Errorf("adrules: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func validSource(s string) bool {
	if _, _, err := net.ParseCIDR(s); err == nil {
		return true
	}
	return net.ParseIP(s) != nil
}

// readRunning keeps what SetBans and CutSources need to know about the config the core was started with: its
// routing rules and the ports customers connect to.
func (m *Manager) readRunning(cfgPath string) {
	m.rules, m.ports = nil, nil
	b, err := os.ReadFile(cfgPath)
	if err != nil {
		return
	}
	var c struct {
		Inbounds []struct {
			Tag  string `json:"tag"`
			Port int    `json:"port"`
		} `json:"inbounds"`
		Routing struct {
			Rules []json.RawMessage `json:"rules"`
		} `json:"routing"`
	}
	if json.Unmarshal(b, &c) != nil {
		return
	}
	m.rules = c.Routing.Rules
	for _, i := range c.Inbounds {
		if i.Tag != "api" && i.Port > 0 {
			m.ports = append(m.ports, i.Port)
		}
	}
}

// CutSources closes the open connections that come from these addresses (an IP, or an IPv6 /64) to any proxy
// port. The core has no call for this, so the kernel is asked. Customers who share such an address (mobile
// carriers put many behind one) are reconnected by their app once.
func (m *Manager) CutSources(sources []string) (int, error) {
	m.mu.Lock()
	ports := append([]int(nil), m.ports...)
	m.mu.Unlock()
	return cutSockets(ports, sources)
}
