// Azad — MedyaIT · designed by Saeed

package web

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"azad/internal/store"
)

// The panel's own ports: the panel, the subscriptions, and optionally a second subscription port so links made
// with the old number keep working after it is changed.
var portKeys = []string{"web_port", "sub_port", "sub_port_also"}

// CheckPorts vets the panel's ports before they are saved. next gives the value a key will have afterwards.
//
// A mistake here is worse than a broken inbound: the panel ends when it cannot listen, systemd starts it into the
// same wall again, and the page that could fix it is gone. So a port that changes must be free: not taken by an
// inbound of this server and not held by another program. Unchanged values are left alone. listening are ports
// this process holds itself, which after a change and before the restart are not the ones in the settings.
func CheckPorts(st *store.Store, next func(string) string, listening ...int) error {
	mine := map[int]bool{} // what the panel may be listening on right now: moving between these is fine
	for _, n := range listening {
		mine[n] = true
	}
	for _, k := range portKeys {
		if n, err := strconv.Atoi(st.Setting(k)); err == nil {
			mine[n] = true
		}
	}
	seen := map[int]bool{}
	for _, k := range portKeys {
		v := strings.TrimSpace(next(k))
		if v == "" && (k == "sub_port_also" || v == strings.TrimSpace(st.Setting(k))) {
			continue
		}
		n, err := strconv.Atoi(v)
		changed := v != strings.TrimSpace(st.Setting(k))
		if changed && (err != nil || n < 1 || n > 65535 || n == 10085) {
			return errors.New("invalid port")
		}
		if err != nil {
			continue
		}
		if seen[n] {
			return errors.New("panel and subscription ports must be different")
		}
		seen[n] = true
		if !changed {
			continue
		}
		inbs, err := st.Inbounds()
		if err != nil {
			return err
		}
		for _, i := range inbs {
			if i.NodeID == 0 && i.Port == n {
				return fmt.Errorf("port %d belongs to the inbound %q; the panel could not start on it", n, i.Remark)
			}
		}
		if !mine[n] && portBusy(n) {
			return fmt.Errorf("port %d is already in use on this server (if the panel's ports were just changed, restart it first)", n)
		}
	}
	return nil
}

// AlsoPort is the second subscription port, or 0 when there is none.
func AlsoPort(st *store.Store) int { return st.SettingInt("sub_port_also", 0) }
