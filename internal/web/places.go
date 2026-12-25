// Azad — MedyaIT · designed by Saeed

package web

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"

	"azad/internal/service"
	"azad/internal/store"
)

func placeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNoPlace), errors.Is(err, store.ErrTooManyPlaces), errors.Is(err, store.ErrTrialPlaces):
		fail(w, 400, err)
	default:
		fail(w, 500, err)
	}
}

// setClientPlaces puts one customer on exactly the inbounds that were ticked.
func (s *Server) setClientPlaces(w http.ResponseWriter, r *http.Request) {
	c, err := s.St.Client(pathID(r))
	if err != nil {
		fail(w, 404, errors.New("client not found"))
		return
	}
	var in struct {
		InboundIDs *[]int64 `json:"inboundIds"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.InboundIDs == nil { // an empty list means "no location"; a missing one is a mistake
		fail(w, 400, errors.New("inboundIds is required"))
		return
	}
	ch, err := s.Svc.SetPlaces(c.ID, *in.InboundIDs)
	if err != nil {
		placeError(w, err)
		return
	}
	s.St.Audit(actorOf(r), "client.locations", fmt.Sprintf("%s: %d → %d", c.Email, placed(ch.Before), placed(ch.After)))
	writeJSON(w, 200, ch.After)
}

func placed(rows []store.Client) (n int) {
	for _, r := range rows {
		if r.InboundID != 0 {
			n++
		}
	}
	return n
}

// editInboundUsers adds and removes many users on one inbound in one step.
func (s *Server) editInboundUsers(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	var in struct {
		Add    []int64 `json:"add"`
		Remove []int64 `json:"remove"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if len(in.Add)+len(in.Remove) > 5000 {
		fail(w, 400, errors.New("invalid list (at most 5000 users at a time)"))
		return
	}
	n, err := s.Svc.EditPlaces(id, in.Add, in.Remove)
	if err != nil {
		placeError(w, err)
		return
	}
	s.St.Audit(actorOf(r), "inbound.users", fmt.Sprintf("inbound %d: +%d -%d", id, len(in.Add), len(in.Remove)))
	writeJSON(w, 200, map[string]int{"changed": n})
}

// ---------- deleting an inbound or a node without deleting anyone ----------

func (s *Server) nodeInbounds(node int64) ([]int64, error) {
	all, err := s.St.Inbounds()
	if err != nil {
		return nil, err
	}
	var ids []int64
	for _, i := range all {
		if i.NodeID == node {
			ids = append(ids, i.ID)
		}
	}
	return ids, nil
}

func (s *Server) inboundImpact(w http.ResponseWriter, r *http.Request) {
	imp, err := s.Svc.Impact([]int64{pathID(r)})
	if err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, imp)
}

func (s *Server) nodeImpact(w http.ResponseWriter, r *http.Request) {
	ids, err := s.nodeInbounds(pathID(r))
	if err != nil {
		fail(w, 500, err)
		return
	}
	imp, err := s.Svc.Impact(ids)
	if err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"users": imp.Users, "alone": imp.Alone, "plans": imp.Plans, "inbounds": len(ids)})
}

// removeChoice reads ?users=keep|move&to=ID. Without a choice an inbound with users is not deleted.
func removeChoice(r *http.Request) (users string, to int64) {
	users = r.URL.Query().Get("users")
	to, _ = strconv.ParseInt(r.URL.Query().Get("to"), 10, 64)
	return users, to
}

func removeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrHasUsers), errors.Is(err, store.ErrTooManyPlaces):
		fail(w, 409, err)
	default:
		fail(w, 400, err)
	}
}

func (s *Server) deleteInbound(w http.ResponseWriter, r *http.Request) {
	cur, err := s.St.Inbound(pathID(r))
	if err != nil {
		fail(w, 409, errors.New("inbound not found"))
		return
	}
	users, to := removeChoice(r)
	n, err := s.Svc.RemoveInbounds([]int64{cur.ID}, users, to, 0)
	if err != nil {
		removeError(w, err)
		return
	}
	s.St.Audit(actorOf(r), "inbound.delete", fmt.Sprintf("%s:%d users=%d %s", cur.Remark, cur.Port, n, users))
	target, _ := s.St.Inbound(to)
	if cur.NodeID == 0 || (users == service.MoveUsers && target.NodeID == 0) {
		if err := s.X.Restart(); err != nil {
			log.Printf("restart after inbound delete: %v", err)
		}
	}
	writeJSON(w, 200, map[string]any{"ok": true, "users": n})
}

// deleteClient removes a user. A user on several locations has one row per location; deleting one row takes that
// location away and keeps the user, their link and their used traffic. ?all=1 deletes the whole user.
func (s *Server) deleteClient(w http.ResponseWriter, r *http.Request) {
	c, err := s.St.Client(pathID(r))
	if err != nil {
		writeJSON(w, 200, map[string]bool{"ok": true}) // already gone
		return
	}
	rows, err := s.St.Group(c.ID)
	if err != nil {
		fail(w, 500, err)
		return
	}
	if r.URL.Query().Get("all") != "1" && len(rows) > 1 {
		var keep []int64
		for _, g := range rows {
			if g.InboundID != 0 && g.InboundID != c.InboundID {
				keep = append(keep, g.InboundID)
			}
		}
		if _, err := s.Svc.SetPlaces(c.ID, keep); err != nil {
			placeError(w, err)
			return
		}
		s.St.Audit(actorOf(r), "client.locations", fmt.Sprintf("%s: %d → %d", c.Email, placed(rows), len(keep)))
		writeJSON(w, 200, map[string]bool{"ok": true, "removedLocation": true})
		return
	}
	for i := len(rows) - 1; i >= 0; i-- { // the first row last: until then the user is still there to try again
		if err := s.Svc.DeleteClient(rows[i].ID); err != nil {
			fail(w, 500, err)
			return
		}
	}
	s.Svc.NoteRemoved(rows[0])
	writeJSON(w, 200, map[string]bool{"ok": true})
}
