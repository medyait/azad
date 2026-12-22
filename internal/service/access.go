package service

import (
	"fmt"
	"sort"
	"strings"

	"azad/internal/store"
)

// Rights a staff account can be given. The owner (the account in the settings) has all of them and the
// ones that are not listed here: settings, inbounds, plans, orders (see and approve purchases), WARP, backups,
// staff accounts, the audit log.
const (
	PermSNI     = "sni"     // run SNI tests from their own network and send the results
	PermClients = "clients" // create, edit, delete customers' services, reset usage, new links (includes view)
	PermView    = "view"    // read-only: dashboard, inbound and client lists, who is online
)

var AllPerms = []string{PermSNI, PermClients, PermView}

// CleanPerms checks a list of rights, drops duplicates and returns it sorted.
func CleanPerms(in []string) ([]string, error) {
	known := map[string]bool{}
	for _, p := range AllPerms {
		known[p] = true
	}
	seen := map[string]bool{}
	out := []string{}
	for _, p := range in {
		p = strings.TrimSpace(strings.ToLower(p))
		if p == "" || seen[p] {
			continue
		}
		if !known[p] {
			return nil, fmt.Errorf("unknown permission %q", p)
		}
		seen[p] = true
		out = append(out, p)
	}
	sort.Strings(out)
	return out, nil
}

// StaffCan reports whether a staff member has a right. "clients" includes "view".
func StaffCan(st store.Staff, perm string) bool {
	if !st.Enable {
		return false
	}
	for _, p := range st.Perms {
		if p == perm || (perm == PermView && p == PermClients) {
			return true
		}
	}
	return false
}

// OrderApprovers lists the Telegram accounts that get purchase receipts and may approve or reject them:
// the owners only. Team members never handle money; a fake receipt approved by the wrong person is a real loss.
func (s *Service) OrderApprovers() []int64 {
	seen := map[int64]bool{}
	var out []int64
	for _, a := range s.AdminIDs() {
		if !seen[a] {
			seen[a] = true
			out = append(out, a)
		}
	}
	return out
}

// ApproverFor says whether a Telegram account may approve or reject orders, and under which name to log it.
func (s *Service) ApproverFor(tg int64) (actor string, ok bool) {
	for _, a := range s.AdminIDs() {
		if a == tg {
			return fmt.Sprintf("owner:tg%d", tg), true
		}
	}
	return "", false
}

// Record writes the audit log.
func (s *Service) Record(actor, action, detail string) {
	s.St.Audit(actor, action, detail)
}
