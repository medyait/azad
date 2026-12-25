// Azad — MedyaIT · designed by Saeed

package service

import (
	"errors"
	"log"
	"time"

	"azad/internal/auth"
	"azad/internal/store"
	"azad/internal/xray"
)

// SetPlaces puts the customer of client id on exactly the given inbounds; with none they stay as a customer who is on
// no inbound (link, quota and expiry kept).
func (s *Service) SetPlaces(id int64, inbounds []int64) (store.PlaceChange, error) {
	if len(inbounds) > store.MaxPlaces {
		return store.PlaceChange{}, store.ErrTooManyPlaces
	}
	s.rows.Lock()
	defer s.rows.Unlock()
	ch, err := s.St.SetPlaces(id, inbounds, auth.UUID, time.Now().Unix())
	if err != nil {
		return ch, err
	}
	s.syncPlaces([]store.PlaceChange{ch})
	return ch, nil
}

// EditPlaces adds inbound to the customers in add and takes it from those in remove.
func (s *Service) EditPlaces(inbound int64, add, remove []int64) (int, error) {
	if _, err := s.St.Inbound(inbound); err != nil {
		return 0, store.ErrNoPlace
	}
	s.rows.Lock()
	defer s.rows.Unlock()
	ch, err := s.St.EditPlaces(inbound, add, remove, auth.UUID, time.Now().Unix())
	if err != nil {
		return 0, err
	}
	s.syncPlaces(ch)
	return len(ch), nil
}

// syncPlaces brings the running core in line with rows that moved, appeared or went away. A node does this by
// itself at its next sync.
func (s *Service) syncPlaces(changes []store.PlaceChange) {
	type at struct {
		inbound     int64
		email, uuid string
	}
	var gone, added []store.Client
	for _, ch := range changes {
		was, is := map[at]bool{}, map[at]bool{}
		for _, r := range ch.Before {
			was[at{r.InboundID, r.Email, r.UUID}] = true
		}
		for _, r := range ch.After {
			is[at{r.InboundID, r.Email, r.UUID}] = true
		}
		for _, r := range ch.Before {
			if !is[at{r.InboundID, r.Email, r.UUID}] {
				gone = append(gone, r)
			}
		}
		for _, r := range ch.After {
			if !was[at{r.InboundID, r.Email, r.UUID}] {
				added = append(added, r)
			}
		}
	}
	restart := func() {
		if err := s.X.Restart(); err != nil {
			log.Printf("xray sync after a location change failed: %v", err)
		}
	}
	local := func(r store.Client) (store.Inbound, bool) {
		inb, err := s.St.Inbound(r.InboundID)
		return inb, err == nil && inb.NodeID == 0 && inb.Enable
	}
	// one restart is cheaper and safer than dozens of single calls
	if len(gone)+len(added) > 40 {
		for _, r := range append(gone, added...) {
			if _, ok := local(r); ok {
				restart()
				return
			}
		}
		return
	}
	failed := false
	for _, r := range gone { // removals first: a moved row keeps its name
		if inb, ok := local(r); ok {
			if err := s.X.RemoveUser(inb, r.Email); err != nil {
				failed = true
			}
		}
	}
	now := time.Now().Unix()
	for _, r := range added {
		if inb, ok := local(r); ok && xray.Eligible(r, now) {
			if err := s.X.AddUser(inb, r); err != nil {
				failed = true
			}
		}
	}
	if failed {
		restart()
	}
}

// Impact is what deleting some inbounds would do, shown to the owner before anything happens.
type Impact struct {
	Users int      `json:"users"` // customers on any of them
	Alone int      `json:"alone"` // of those, the ones who have no other place
	Plans []string `json:"plans"` // plans that sell one of them and could not be delivered any more
}

func (s *Service) Impact(inbounds []int64) (Impact, error) {
	gone := map[int64]bool{}
	for _, id := range inbounds {
		gone[id] = true
	}
	out := Impact{Plans: []string{}}
	all, err := s.St.Clients("")
	if err != nil {
		return out, err
	}
	// a customer is one shared group, or one row that shares with nobody
	type who struct {
		sub string
		id  int64
	}
	on, elsewhere := map[who]bool{}, map[who]bool{}
	for _, c := range all {
		k := who{id: c.ID}
		if c.Shared && c.SubID != "" {
			k = who{sub: c.SubID}
		}
		switch {
		case gone[c.InboundID]:
			on[k] = true
		case c.InboundID != 0:
			elsewhere[k] = true
		}
	}
	for k := range on {
		out.Users++
		if !elsewhere[k] {
			out.Alone++
		}
	}
	plans, err := s.St.Plans(false)
	if err != nil {
		return out, err
	}
	for _, p := range plans {
		for _, id := range p.InboundIDs {
			if gone[id] {
				out.Plans = append(out.Plans, p.Name)
				break
			}
		}
	}
	return out, nil
}

// ErrHasUsers means the owner has to say what happens to the users first.
var ErrHasUsers = errors.New("there are users here: choose whether to keep them without a location or move them")

// What happens to the users of an inbound that is being deleted.
const (
	KeepUsers = "keep" // they stay as users, without this place
	MoveUsers = "move" // they go to another inbound
)

// RemoveInbounds deletes inbounds (all the node's, with the node itself, when node is not 0). No user is deleted.
func (s *Service) RemoveInbounds(ids []int64, users string, moveTo, node int64) (int, error) {
	imp, err := s.Impact(ids)
	if err != nil {
		return 0, err
	}
	switch users {
	case KeepUsers:
		moveTo = 0
	case MoveUsers:
		if _, err := s.St.Inbound(moveTo); err != nil {
			return 0, store.ErrNoPlace
		}
	case "":
		if imp.Users > 0 {
			return 0, ErrHasUsers
		}
		moveTo = 0
	default:
		return 0, errors.New("users: keep or move")
	}
	s.rows.Lock()
	defer s.rows.Unlock()
	ch, err := s.St.RemoveInbounds(ids, moveTo, node, auth.UUID, time.Now().Unix())
	if err != nil {
		return 0, err
	}
	return len(ch), nil // the caller restarts the core: its inbounds changed
}
