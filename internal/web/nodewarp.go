// Azad — MedyaIT · designed by Saeed

package web

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"azad/internal/node"
	"azad/internal/store"
	warpconfig "azad/internal/warp"
)

// Every node gets a WARP account of its own: two servers on one WireGuard key take the tunnel from each other. The
// panel makes the account (wgcf is installed here) and the node tests it before using it.

func (s *Server) nodeWarpReady(id int64) bool {
	dir := node.WarpDir(s.St, id)
	_, err := warpconfig.LoadWithAccount(filepath.Join(dir, "wgcf-profile.conf"), filepath.Join(dir, "wgcf-account.toml"))
	return err == nil
}

// nodesWanting lists the nodes that have an inbound ticked for WARP.
func nodesWanting(inbs []store.Inbound, selected map[int64]bool) map[int64]bool {
	out := map[int64]bool{}
	for _, i := range inbs {
		if i.NodeID != 0 && i.Enable && selected[i.ID] {
			out[i.NodeID] = true
		}
	}
	return out
}

func selectedWarp(setting string) map[int64]bool {
	out := map[int64]bool{}
	for _, raw := range strings.Split(setting, ",") {
		if id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil && id > 0 {
			out[id] = true
		}
	}
	return out
}

// ensureNodeWarp makes the accounts that are missing while WARP is on, and returns what went wrong, by node name.
func (s *Server) ensureNodeWarp(ctx context.Context) []string {
	problems := []string{}
	if s.St.Setting("warp_xray_enabled") != "1" {
		return problems
	}
	inbs, err := s.St.Inbounds()
	if err != nil {
		return append(problems, err.Error())
	}
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second) // the answer has to get out before the server gives up
	defer cancel()
	s.warpMake.Lock()
	defer s.warpMake.Unlock()
	for id := range nodesWanting(inbs, selectedWarp(s.St.Setting("warp_inbound_ids"))) {
		if s.nodeWarpReady(id) {
			continue
		}
		n, err := s.St.Node(id)
		if err != nil {
			continue
		}
		if err := s.makeNodeWarp(ctx, id); err != nil {
			log.Printf("warp account for node %d: %v", id, err)
			problems = append(problems, n.Name+": "+err.Error())
		}
	}
	return problems
}

func (s *Server) makeNodeWarp(ctx context.Context, id int64) error {
	dir := node.WarpDir(s.St, id)
	// a half-made account (no profile or no client_id) is started over
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := registerWarp(ctx, dir); err != nil {
		return err
	}
	account := filepath.Join(dir, "wgcf-account.toml")
	profile := filepath.Join(dir, "wgcf-profile.conf")
	if _, err := warpconfig.LoadWithAccount(profile, account); err != nil {
		if err := warpconfig.FetchClientID(ctx, account); err != nil {
			return err
		}
		if _, err := warpconfig.LoadWithAccount(profile, account); err != nil {
			return err
		}
	}
	for _, f := range []string{profile, account} {
		if err := os.Chmod(f, 0o600); err != nil {
			return err
		}
	}
	return nil
}

// removeNodeWarp forgets a node's account; 0 forgets all of them.
func (s *Server) removeNodeWarp(id int64) {
	if id != 0 {
		_ = os.RemoveAll(node.WarpDir(s.St, id))
		return
	}
	dirs, _ := filepath.Glob(filepath.Join(s.warpDir(), "node-*"))
	for _, d := range dirs {
		_ = os.RemoveAll(d)
	}
}

type warpNode struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Account bool   `json:"account"`
	// State is what the node last reported: "", "testing", "on" or "failed: …"; "old" for an agent that cannot.
	State string `json:"state"`
}

func (s *Server) warpNodes(inbs []store.Inbound, selected map[int64]bool) []warpNode {
	out := []warpNode{}
	want := nodesWanting(inbs, selected)
	nodes, err := s.St.NodeList()
	if err != nil {
		return out
	}
	for _, n := range nodes {
		if !want[n.ID] {
			continue
		}
		v := warpNode{ID: n.ID, Name: n.Name, Account: s.nodeWarpReady(n.ID)}
		var h node.Health
		if json.Unmarshal([]byte(n.Health), &h) == nil {
			v.State = h.Warp
			if !h.Caps.Warp {
				v.State = "old"
			}
		}
		out = append(out, v)
	}
	return out
}
