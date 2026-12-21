// Azad — medyait · designed by Saeed

package xray

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// SrcBan blocks one user when they connect from one source address (an IP, or an IPv6 /64).
type SrcBan struct {
	Email  string
	Source string
}

// BanTag is the routing rule tag used for a ban; it is stable so the rule can be removed later.
func BanTag(b SrcBan) string {
	h := sha1.Sum([]byte(b.Email + "\x00" + b.Source))
	return "azad-lim-" + hex.EncodeToString(h[:6])
}

// AddBans installs block rules on the running core without restarting it. A rule only
// matches new connections: a connection that is already open keeps running until it ends.
// "-append" is essential: without it adrules REPLACES the whole routing table, which drops the
// api rule and makes the control port loop back into itself until the core runs out of files.
// Appended rules sit after the config's own rules; those only block or route inbound-wide
// (WARP), so a ban cannot beat a WARP route on the same inbound.
func (m *Manager) AddBans(bs []SrcBan) error {
	if len(bs) == 0 {
		return nil
	}
	if !m.Running() {
		return errors.New("xray not running")
	}
	rules := make([]any, 0, len(bs))
	for _, b := range bs {
		rules = append(rules, map[string]any{
			"type": "field", "ruleTag": BanTag(b), "user": []string{b.Email},
			"source": []string{b.Source}, "outboundTag": "block",
		})
	}
	doc, _ := json.Marshal(map[string]any{"routing": map[string]any{"rules": rules}})
	f, err := os.CreateTemp(m.Dir, "adrules-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, _ = f.Write(doc)
	f.Close()
	out, err := m.runCmd(10*time.Second, false, "api", "adrules", "--server="+m.APIAddr, "-append", f.Name())
	if err != nil {
		return fmt.Errorf("adrules: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// RemoveBans removes ban rules. A rule that is already gone is not an error.
func (m *Manager) RemoveBans(bs []SrcBan) error {
	if len(bs) == 0 {
		return nil
	}
	if !m.Running() {
		return errors.New("xray not running")
	}
	args := []string{"api", "rmrules", "--server=" + m.APIAddr}
	for _, b := range bs {
		args = append(args, BanTag(b))
	}
	out, err := m.runCmd(10*time.Second, false, args...)
	if err != nil {
		return fmt.Errorf("rmrules: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
