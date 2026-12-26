// Package node connects the panel to other machines that run Xray for it.
//
// The panel owns every inbound, client and usage counter. A node runs `azad node`, an agent that pulls the
// part of the database it must serve (long-poll), applies it to a local Xray core, and sends back traffic
// counters in numbered batches and its health.
package node

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"azad/internal/limit"
	"azad/internal/live"
	"azad/internal/store"
	warpconfig "azad/internal/warp"
	"azad/internal/xray"
)

// APIPrefix is where the node endpoints live under the panel's base path.
const APIPrefix = "/node/v1"

// NodeClient is what a node needs to know about one customer: nothing about quota, plan or owner.
type NodeClient struct {
	ID        int64  `json:"id"`
	InboundID int64  `json:"inboundId"`
	Email     string `json:"email"`
	UUID      string `json:"uuid"`
	// Limit is the client's device limit (0 = none). The node enforces it against its own core, since only the
	// core that carries the connection can see which addresses are connected. Left out when 0, so a panel with
	// no limits sends exactly the state it always did.
	Limit int `json:"limit,omitempty"`
	// Group is set when one customer has several rows on this node, so the limit counts them together. It is a
	// client id and says nothing else about the customer (their subscription token never leaves the panel).
	Group int64 `json:"group,omitempty"`
}

// State is the part of the database one node must serve right now. Only clients that may connect are in it,
// so an expired or over-quota client disappears from the node without any extra signal.
type State struct {
	Inbounds []store.Inbound `json:"inbounds"`
	Clients  []NodeClient    `json:"clients"`
	// BlockIR is the panel's "refuse connections to Iran" switch. It is left out when off, so a panel that
	// never turns it on sends exactly the state it always did.
	BlockIR bool `json:"blockIr,omitempty"`
	// AdBlock and AdCustom are the panel's ad blocker and its own list of sites. Left out when off, like BlockIR.
	AdBlock  bool   `json:"adBlock,omitempty"`
	AdCustom string `json:"adCustom,omitempty"`
	// Warp is set when some of this node's inbounds should leave through Cloudflare WARP.
	Warp *Warp `json:"warp,omitempty"`
}

// Warp is a node's own WARP account (two servers cannot share one: WireGuard would follow whichever spoke last)
// and the inbounds that go through it. The node uses it only after real traffic got through.
type Warp struct {
	Profile  string  `json:"profile"`
	Inbounds []int64 `json:"inbounds"`
}

// WarpDir is where the panel keeps the account it made for a node, next to its database.
func WarpDir(st *store.Store, node int64) string {
	return filepath.Join(filepath.Dir(st.Path), "warp", "node-"+strconv.FormatInt(node, 10))
}

// warpFor is what the panel tells a node about WARP, or nil.
func warpFor(st *store.Store, node int64, mine map[int64]bool) *Warp {
	if st.Setting("warp_xray_enabled") != "1" {
		return nil
	}
	var ids []int64
	for _, raw := range strings.Split(st.Setting("warp_inbound_ids"), ",") {
		if id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil && mine[id] {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	sort.Slice(ids, func(a, b int) bool { return ids[a] < ids[b] })
	dir := WarpDir(st, node)
	p, err := warpconfig.LoadWithAccount(filepath.Join(dir, "wgcf-profile.conf"), filepath.Join(dir, "wgcf-account.toml"))
	if err != nil {
		return nil // no account yet; the panel shows that next to the node
	}
	return &Warp{Profile: p.Wire(), Inbounds: ids}
}

// Hash identifies a State; the agent sends the hash it has and the panel answers only when it differs.
func (s State) Hash() string {
	b, _ := json.Marshal(s)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:16])
}

// Build derives the state of one node from the database. A disabled node gets an empty state.
func Build(st *store.Store, n store.Node, now int64) (State, error) {
	out := State{Inbounds: []store.Inbound{}, Clients: []NodeClient{}, BlockIR: st.Setting("block_ir") == "1"}
	if st.Setting("adblock") == "1" {
		out.AdBlock, out.AdCustom = true, st.Setting("adblock_custom")
	}
	if !n.Enable {
		return out, nil
	}
	all, err := st.Inbounds()
	if err != nil {
		return out, err
	}
	mine := map[int64]bool{}
	for _, i := range all {
		if i.NodeID == n.ID && i.Enable {
			mine[i.ID] = true
			i.Country = "" // only the panel writes links; sending it would restart the node's core when a flag changes
			out.Inbounds = append(out.Inbounds, i)
		}
	}
	if len(mine) == 0 {
		return out, nil
	}
	out.Warp = warpFor(st, n.ID, mine)
	cs, err := st.Clients("")
	if err != nil {
		return out, err
	}
	for _, c := range cs {
		if mine[c.InboundID] && xray.Eligible(c, now) {
			out.Clients = append(out.Clients, NodeClient{ID: c.ID, InboundID: c.InboundID, Email: Alias(c.ID), UUID: c.UUID, Limit: max(c.IPLimit, 0)})
		}
	}
	sort.Slice(out.Clients, func(a, b int) bool { return out.Clients[a].ID < out.Clients[b].ID })
	group(out.Clients, cs)
	return out, nil
}

// group marks the rows that belong to one customer with a device limit. rows are sorted by id.
func group(rows []NodeClient, all []store.Client) {
	person := map[int64]string{}
	for _, c := range all {
		if c.Shared && c.SubID != "" && c.IPLimit > 0 {
			person[c.ID] = c.SubID
		}
	}
	first, many := map[string]int64{}, map[string]int{}
	for _, r := range rows {
		if p := person[r.ID]; p != "" {
			if first[p] == 0 {
				first[p] = r.ID
			}
			many[p]++
		}
	}
	for k := range rows {
		if p := person[rows[k].ID]; many[p] > 1 {
			rows[k].Group = first[p]
		}
	}
}

// SyncReply is the answer to a sync that found a difference.
type SyncReply struct {
	Hash  string `json:"hash"`
	State State  `json:"state"`
}

// Caps tells the panel what an agent can do. An agent from before 2.5.0 sends none, which the panel reads as
// "cannot update itself".
type Caps struct {
	Update    bool   `json:"update"`              // can replace its own binary
	UpdateWhy string `json:"updateWhy,omitempty"` // when it cannot: the reason, from the agent's own check
	Xray      bool   `json:"xray,omitempty"`      // can replace its Xray binary (2.9.0 and later)
	Warp      bool   `json:"warp,omitempty"`      // can run WARP (2.12.0 and later)
}

// Health is the machine and agent side of a report: what the panel shows as the node's health.
type Health struct {
	Sys          live.Sys `json:"sys"`
	CoreRestarts int      `json:"coreRestarts"` // times the agent had to restart a dead or out-of-sync core since it started
	Started      int64    `json:"started"`      // when this agent process started, unix seconds
	Caps         Caps     `json:"caps"`
	Warp         string   `json:"warp,omitempty"` // "", "testing", "on" or why it did not work
}

// UpdateOrder is the owner's request to install a version. ID names the request.
type UpdateOrder struct {
	To string `json:"to"`
	ID int64  `json:"id"`
}

// ReportReq is what the agent sends every few seconds. Seq 0 means "no traffic in this one".
type ReportReq struct {
	Seq      int64               `json:"seq"`
	Deltas   map[string][2]int64 `json:"deltas,omitempty"`
	Running  bool                `json:"running"`
	Error    string              `json:"error,omitempty"`
	Xray     string              `json:"xray,omitempty"`
	AgentVer string              `json:"agentVer,omitempty"`
	Health   *Health             `json:"health,omitempty"`
	// Progress of the update the panel asked for: the request id, "downloading", "installing", "restarting"
	// or "failed" with the reason.
	UpdateID    int64  `json:"updateId,omitempty"`
	UpdateState string `json:"updateState,omitempty"`
	UpdateErr   string `json:"updateErr,omitempty"`

	// What the node sees right now, for the online page and the device limit. Online and Rates are sent only
	// while a panel page is open (the reply's Watch) or a limit is in force; Limits and Blocked whenever there is
	// something to say. All of it is untrusted input to the panel and is cleaned before it is kept.
	Online  map[string][]xray.OnlineIP `json:"online,omitempty"`  // email -> connected source addresses
	Rates   map[string][2]int64        `json:"rates,omitempty"`   // email -> up, down bytes per second
	Limits  map[string]limit.Info      `json:"limits,omitempty"`  // email -> slots held and addresses refused
	Blocked []string                   `json:"blocked,omitempty"` // emails that got a new block since the last report
}

// ReportReply carries the last batch number the panel has applied, and the update the agent must install.
type ReportReply struct {
	StatsSeq int64        `json:"statsSeq"`
	Update   *UpdateOrder `json:"update,omitempty"`
	// XrayUpdate names an Xray version to install. It has its own field because an agent that does not know it
	// must not mistake the number for an Azad release.
	XrayUpdate *UpdateOrder `json:"xrayUpdate,omitempty"`
	// Watch tells the agent that someone has the online page open, so it should send who is connected, and
	// report more often for a while.
	Watch bool `json:"watch,omitempty"`
}
