// Azad — MedyaIT · designed by Saeed

package node

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	warpconfig "azad/internal/warp"
	"azad/internal/xray"
)

// The node keeps three things about WARP in its own settings: the profile that passed the test (warp_ok, a hash),
// and the two the config builder reads (warp_xray_enabled, warp_inbound_ids). The panel only says what is wanted;
// routing through the tunnel starts after real traffic got through from here, so a tunnel that does not work never
// takes the users' internet away.

const warpRetry = 5 * time.Minute

func (a *Agent) warpFile() string { return filepath.Join(a.Dir, "warp", "wgcf-profile.conf") }

func warpSig(profile string) string {
	h := sha256.Sum256([]byte(profile))
	return hex.EncodeToString(h[:8])
}

func (a *Agent) setWarpState(v string) {
	a.mu.Lock()
	a.warpState = v
	a.mu.Unlock()
}

// applyWarp takes over what the panel wants and reports whether the core has to be rebuilt.
func (a *Agent) applyWarp(w *Warp) (bool, error) {
	a.warpMu.Lock()
	defer a.warpMu.Unlock()
	on, ids := "0", ""
	if w != nil {
		p, err := warpconfig.Parse([]byte(w.Profile))
		if err != nil || len(p.Reserved) != 3 {
			a.setWarpState("failed: the panel sent an unusable WARP profile")
			w = nil
		}
	}
	if w != nil {
		if err := os.MkdirAll(filepath.Dir(a.warpFile()), 0o700); err != nil {
			return false, err
		}
		if old, _ := os.ReadFile(a.warpFile()); string(old) != w.Profile {
			if err := os.WriteFile(a.warpFile(), []byte(w.Profile), 0o600); err != nil {
				return false, err
			}
		}
		var parts []string
		for _, id := range w.Inbounds {
			parts = append(parts, strconv.FormatInt(id, 10))
		}
		ids = strings.Join(parts, ",")
		if a.St.Setting("warp_ok") == warpSig(w.Profile) {
			on = "1"
			a.setWarpState("on")
		}
	} else {
		_ = os.Remove(a.warpFile())
		if err := a.St.SetSetting("warp_ok", ""); err != nil {
			return false, err
		}
		a.mu.Lock()
		if !strings.HasPrefix(a.warpState, "failed: the panel") {
			a.warpState = ""
		}
		a.mu.Unlock()
	}
	was, wasIDs := a.St.Setting("warp_xray_enabled"), a.St.Setting("warp_inbound_ids")
	changed := (was == "1") != (on == "1") || on == "1" && wasIDs != ids
	if err := a.St.SetSetting("warp_xray_enabled", on); err != nil {
		return false, err
	}
	if err := a.St.SetSetting("warp_inbound_ids", ids); err != nil {
		return false, err
	}
	if w != nil && on == "0" {
		a.setWarpState("testing")
		select {
		case a.warpKick <- struct{}{}:
		default:
		}
	}
	return changed, nil
}

// warpLoop tests a new profile and switches WARP on when it works; a profile that failed is tried again later.
func (a *Agent) warpLoop(ctx context.Context) {
	t := time.NewTicker(warpRetry)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-a.warpKick:
		case <-t.C:
		}
		a.TryWarp(ctx)
	}
}

// TryWarp runs one test if a profile is waiting for it.
func (a *Agent) TryWarp(ctx context.Context) {
	if a.St.Setting("warp_inbound_ids") == "" || a.St.Setting("warp_xray_enabled") == "1" {
		return
	}
	raw, err := os.ReadFile(a.warpFile())
	if err != nil {
		return
	}
	p, err := warpconfig.Parse(raw)
	if err != nil {
		return
	}
	probe := a.WarpProbe
	if probe == nil {
		probe = func(ctx context.Context, p warpconfig.Profile) xray.WarpReport { return a.X.TestWarp(ctx, p) }
	}
	a.setWarpState("testing")
	tc, cancel := context.WithTimeout(ctx, 60*time.Second)
	rep := probe(tc, p)
	cancel()
	a.warpMu.Lock() // the panel's newer wish must not be overwritten by the answer to an older one
	defer a.warpMu.Unlock()
	if now, _ := os.ReadFile(a.warpFile()); ctx.Err() != nil || string(now) != string(raw) || a.St.Setting("warp_inbound_ids") == "" {
		return // the panel changed its mind while we were testing
	}
	if !rep.OK {
		log.Printf("node: WARP does not work from this server: %s", rep.Error)
		msg := rep.Error
		if len(rep.Tried) > 0 {
			msg += " (tried " + strings.Join(rep.Tried, ", ") + ")"
		}
		a.setWarpState("failed: " + msg)
		return
	}
	a.X.KeepWarpChoice(rep)
	if err := a.St.SetSetting("warp_ok", warpSig(string(raw))); err != nil {
		a.setWarpState("failed: " + err.Error())
		return
	}
	_ = a.St.SetSetting("warp_xray_enabled", "1")
	if err := a.X.Restart(); err != nil { // WARP must never be the reason the node serves nobody
		log.Printf("node: the core does not start with WARP, leaving it off: %v", err)
		_ = a.St.SetSetting("warp_xray_enabled", "0")
		_ = a.St.SetSetting("warp_ok", "")
		if err2 := a.X.Restart(); err2 != nil {
			a.setErr(err2)
		}
		a.setWarpState("failed: " + err.Error())
		return
	}
	a.setWarpState("on")
}
