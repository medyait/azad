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
	"sort"

	"azad/internal/limit"
	"azad/internal/live"
	"azad/internal/store"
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
}

// State is the part of the database one node must serve right now. Only clients that may connect are in it,
// so an expired or over-quota client disappears from the node without any extra signal.
type State struct {
	Inbounds []store.Inbound `json:"inbounds"`
	Clients  []NodeClient    `json:"clients"`
	// BlockIR is the panel's "refuse connections to Iran" switch. It is left out when off, so a panel that
	// never turns it on sends exactly the state it always did.
	BlockIR bool `json:"blockIr,omitempty"`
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
			out.Inbounds = append(out.Inbounds, i)
		}
	}
	if len(mine) == 0 {
		return out, nil
	}
	cs, err := st.Clients("")
	if err != nil {
		return out, err
	}
	for _, c := range cs {
		if mine[c.InboundID] && xray.Eligible(c, now) {
			out.Clients = append(out.Clients, NodeClient{ID: c.ID, InboundID: c.InboundID, Email: c.Email, UUID: c.UUID, Limit: max(c.IPLimit, 0)})
		}
	}
	sort.Slice(out.Clients, func(a, b int) bool { return out.Clients[a].ID < out.Clients[b].ID })
	return out, nil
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
}

// Health is the machine and agent side of a report: what the panel shows as the node's health.
type Health struct {
	Sys          live.Sys `json:"sys"`
	CoreRestarts int      `json:"coreRestarts"` // times the agent had to restart a dead or out-of-sync core since it started
	Started      int64    `json:"started"`      // when this agent process started, unix seconds
	Caps         Caps     `json:"caps"`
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
