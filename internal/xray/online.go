// Azad — MedyaIT · designed by Saeed

package xray

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// OnlineIP is one source address of a connected user and when it was last seen (unix seconds).
type OnlineIP struct {
	IP       string `json:"ip"`
	LastSeen int64  `json:"lastSeen"`
}

// OnlineIPs returns every currently online user (by email) with their source IPs, using one
// `xray api statsonlineiplist -all` call. Needs policy statsUserOnline (set in Build).
// Xray ignores 127.0.0.1 sources, and drops an IP ~20 s after its last packet.
func (m *Manager) OnlineIPs() (map[string][]OnlineIP, error) {
	if !m.Running() {
		return nil, errors.New("xray not running")
	}
	out, err := m.runCmd(10*time.Second, true, "api", "statsonlineiplist", "--server="+m.APIAddr, "-all")
	if err != nil {
		return nil, err
	}
	return parseOnline(out)
}

func parseOnline(out []byte) (map[string][]OnlineIP, error) {
	var r struct {
		Users []struct {
			Email string `json:"email"`
			IPs   []struct {
				IP       string `json:"ip"`
				LastSeen flex   `json:"lastSeen"`
			} `json:"ips"`
		} `json:"users"`
	}
	if err := json.Unmarshal(out, &r); err != nil {
		return nil, fmt.Errorf("parse online list: %w", err)
	}
	res := make(map[string][]OnlineIP, len(r.Users))
	for _, u := range r.Users {
		ips := make([]OnlineIP, 0, len(u.IPs))
		for _, i := range u.IPs {
			// the core writes an IPv6 address in brackets, which no address parser and no routing rule accepts
			ips = append(ips, OnlineIP{IP: strings.TrimSuffix(strings.TrimPrefix(i.IP, "["), "]"), LastSeen: int64(i.LastSeen)})
		}
		res[u.Email] = ips
	}
	return res, nil
}

// Pid returns the running core's process id (0 if not running); used for resource stats.
func (m *Manager) Pid() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cmd == nil || m.cmd.Process == nil {
		return 0
	}
	select {
	case <-m.done:
		return 0
	default:
		return m.cmd.Process.Pid
	}
}

// StartFile (re)starts the core from an already-written config file, without touching the database.
func (m *Manager) StartFile(path string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopLocked()
	return m.startLocked(path)
}
