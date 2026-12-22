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
}

// State is the part of the database one node must serve right now. Only clients that may connect are in it,
// so an expired or over-quota client disappears from the node without any extra signal.
type State struct {
	Inbounds []store.Inbound `json:"inbounds"`
	Clients  []NodeClient    `json:"clients"`
}

// Hash identifies a State; the agent sends the hash it has and the panel answers only when it differs.
func (s State) Hash() string {
	b, _ := json.Marshal(s)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:16])
}

// Build derives the state of one node from the database. A disabled node gets an empty state.
func Build(st *store.Store, n store.Node, now int64) (State, error) {
	out := State{Inbounds: []store.Inbound{}, Clients: []NodeClient{}}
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
			out.Clients = append(out.Clients, NodeClient{ID: c.ID, InboundID: c.InboundID, Email: c.Email, UUID: c.UUID})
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

// ReportReq is what the agent sends every few seconds. Seq 0 means "no traffic in this one".
type ReportReq struct {
	Seq      int64               `json:"seq"`
	Deltas   map[string][2]int64 `json:"deltas,omitempty"`
	Running  bool                `json:"running"`
	Error    string              `json:"error,omitempty"`
	Xray     string              `json:"xray,omitempty"`
	AgentVer string              `json:"agentVer,omitempty"`
}

// ReportReply carries the last batch number the panel has applied.
type ReportReply struct {
	StatsSeq int64 `json:"statsSeq"`
}
