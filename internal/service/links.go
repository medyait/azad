package service

import (
	"strings"
	"time"

	"azad/internal/store"
	"azad/internal/xray"
)

// Served is false for an inbound that nobody can reach right now: disabled, or on a node that is switched off.
func (s *Service) Served(inb store.Inbound) bool { return inb.Enable && s.nodeUsable(inb) }

// LinkFor builds a client's direct link. An inbound on a node is reached at the node's address and carries the
// node's name. The name starts with the flag of the inbound's country, or else the node's, so a customer can tell
// the servers apart in their app.
func (s *Service) LinkFor(inb store.Inbound, c store.Client, host string) string {
	remark, country := inb.Remark+"-"+c.Email, inb.Country
	if inb.NodeID != 0 {
		if n, err := s.St.Node(inb.NodeID); err == nil {
			host = n.Host
			remark = n.Name + "-" + remark
			if country == "" {
				country = n.Country
			}
		}
	}
	if flag := FlagOf(country); flag != "" {
		remark = flag + " " + remark
	}
	return xray.Link(inb, c, host, remark)
}

// DirectLinks are the links a subscription holds right now, one per location that works. Without a public address
// there is nothing to hand out.
func (s *Service) DirectLinks(subID string) ([]string, error) {
	host := s.SubHost()
	if host == "" || subID == "" {
		return nil, nil
	}
	cs, err := s.St.Clients("sub_id=?", subID)
	if err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	var out []string
	for _, c := range cs {
		if !xray.Eligible(c, now) {
			continue
		}
		inb, err := s.St.Inbound(c.InboundID)
		if err != nil || !s.Served(inb) {
			continue
		}
		out = append(out, s.LinkFor(inb, c, host))
	}
	return out, nil
}

// FlagOf turns a two-letter country code into its flag.
func FlagOf(cc string) string {
	if len(cc) != 2 {
		return ""
	}
	var b strings.Builder
	for _, c := range strings.ToUpper(cc) {
		if c < 'A' || c > 'Z' {
			return ""
		}
		b.WriteRune(0x1F1E6 + (c - 'A'))
	}
	return b.String()
}
