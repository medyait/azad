package service

import (
	"fmt"
	"html"
	"sort"
	"strings"

	"azad/internal/store"
)

// Rights a staff account can be given. The owner (the account in the settings) has all of them and the
// ones that are not listed here: settings, inbounds, plans, WARP, backups, staff accounts, the audit log.
const (
	PermOrders  = "orders"  // see, approve and reject purchases (also from the bot)
	PermSNI     = "sni"     // run SNI tests from their own network and send the results
	PermClients = "clients" // create, edit, delete customers' services, reset usage, new links (includes view)
	PermView    = "view"    // read-only: dashboard, inbound and client lists, who is online
)

var AllPerms = []string{PermOrders, PermSNI, PermClients, PermView}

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

// OrderApprovers lists the Telegram accounts that get the receipts: the owners and every enabled staff
// member with the orders right who linked a Telegram id.
func (s *Service) OrderApprovers() []int64 {
	seen := map[int64]bool{}
	var out []int64
	for _, a := range s.AdminIDs() {
		if !seen[a] {
			seen[a] = true
			out = append(out, a)
		}
	}
	if list, err := s.St.StaffList(); err == nil {
		for _, st := range list {
			if st.TgUserID != 0 && !seen[st.TgUserID] && StaffCan(st, PermOrders) {
				seen[st.TgUserID] = true
				out = append(out, st.TgUserID)
			}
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
	if st, err := s.St.StaffByTG(tg); err == nil && StaffCan(st, PermOrders) {
		return "staff:" + st.Username, true
	}
	return "", false
}

// Record writes the audit log. When a staff member did something that moves money (tell=true) the owners
// get a message as well, so a bad approval is seen the same day, not at the next look at the log.
func (s *Service) Record(actor, action, detail string, tell bool) {
	s.St.Audit(actor, action, detail)
	if !tell || !strings.HasPrefix(actor, "staff:") || s.Notify == nil || s.St.Setting("notify_staff") == "0" {
		return
	}
	text := "👤 <b>" + html.EscapeString(strings.TrimPrefix(actor, "staff:")) + "</b>: " + html.EscapeString(action) + " " + html.EscapeString(detail)
	for _, a := range s.AdminIDs() {
		s.Notify(a, text)
	}
}
