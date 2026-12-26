// Azad — MedyaIT · designed by Saeed

package node

import (
	"strconv"

	"azad/internal/limit"
	"azad/internal/xray"
)

const aliasPrefix = "azad-id-"

// Alias is what a node calls an account. A node is a rented machine somewhere else, and an account's name can be the
// customer's Telegram username; the node needs something to count traffic by, not to know who it is.
func Alias(clientID int64) string { return aliasPrefix + strconv.FormatInt(clientID, 10) }

// realNames puts the panel's own account names back into a report. Names that are no alias stay as they are: a node
// may still hold traffic it counted before 2.19.0 gave it aliases. An alias of an account that is not on this node
// is dropped.
func (s *Server) realNames(nodeID int64, in *ReportReq) error {
	if len(in.Deltas)+len(in.Online)+len(in.Rates)+len(in.Limits)+len(in.Blocked) == 0 {
		return nil
	}
	inbs, err := s.St.Inbounds()
	if err != nil {
		return err
	}
	own := map[int64]bool{}
	for _, i := range inbs {
		if i.NodeID == nodeID {
			own[i.ID] = true
		}
	}
	cs, err := s.St.Clients("")
	if err != nil {
		return err
	}
	name, mine := map[string]string{}, map[string]bool{}
	for _, c := range cs {
		if own[c.InboundID] {
			name[Alias(c.ID)], mine[c.Email] = c.Email, true
		}
	}
	real := func(k string) (string, bool) {
		if v, ok := name[k]; ok {
			return v, true
		}
		return k, mine[k]
	}
	in.Deltas = rename(in.Deltas, real, func(a, b [2]int64) [2]int64 { return [2]int64{a[0] + b[0], a[1] + b[1]} })
	in.Rates = rename(in.Rates, real, func(a, b [2]int64) [2]int64 { return b })
	in.Online = rename(in.Online, real, func(a, b []xray.OnlineIP) []xray.OnlineIP { return append(a, b...) })
	in.Limits = rename(in.Limits, real, func(a, b limit.Info) limit.Info { return b })
	var blocked []string
	for _, k := range in.Blocked {
		if v, ok := real(k); ok {
			blocked = append(blocked, v)
		}
	}
	in.Blocked = blocked
	return nil
}

// rename changes the keys of m; join is for two keys that turn out to be the same account.
func rename[V any](m map[string]V, real func(string) (string, bool), join func(a, b V) V) map[string]V {
	if m == nil {
		return nil
	}
	out := make(map[string]V, len(m))
	for k, v := range m {
		n, ok := real(k)
		if !ok {
			continue
		}
		if old, dup := out[n]; dup {
			v = join(old, v)
		}
		out[n] = v
	}
	return out
}
