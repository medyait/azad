package node

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"azad/internal/store"
)

// Server is the panel side of the node API.
type Server struct {
	St       *store.Store
	ClientIP func(*http.Request) string // the address to rate-limit by (the panel's trusted-proxy aware one)
	Poll     time.Duration              // how often a waiting sync looks for a change; default 1s

	mu   sync.Mutex
	fail map[string][]time.Time
}

// Mount registers the endpoints on the panel's mux (the base path is already stripped there).
func (s *Server) Mount(mux *http.ServeMux) {
	mux.HandleFunc("GET "+APIPrefix+"/sync", s.sync)
	mux.HandleFunc("POST "+APIPrefix+"/report", s.report)
}

func (s *Server) ip(r *http.Request) string {
	if s.ClientIP != nil {
		return s.ClientIP(r)
	}
	return r.RemoteAddr
}

func (s *Server) blocked(ip string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	cut := time.Now().Add(-5 * time.Minute)
	var keep []time.Time
	for _, t := range s.fail[ip] {
		if t.After(cut) {
			keep = append(keep, t)
		}
	}
	if s.fail == nil {
		s.fail = map[string][]time.Time{}
	}
	s.fail[ip] = keep
	return len(keep) >= 10
}

func (s *Server) hit(ip string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail == nil {
		s.fail = map[string][]time.Time{}
	}
	s.fail[ip] = append(s.fail[ip], time.Now())
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	reply(w, code, map[string]string{"error": msg})
}

// auth finds the node behind the bearer token. A wrong token counts against the caller's address; a right
// one never does, so a healthy agent is not locked out by its own earlier mistakes.
func (s *Server) auth(w http.ResponseWriter, r *http.Request) (store.Node, bool) {
	ip := s.ip(r)
	if s.blocked(ip) {
		fail(w, http.StatusTooManyRequests, "too many wrong tokens, wait a few minutes")
		return store.Node{}, false
	}
	tok := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	n, err := s.St.NodeByToken(tok)
	if err != nil {
		s.hit(ip)
		fail(w, http.StatusUnauthorized, "unknown node token")
		return store.Node{}, false
	}
	return n, true
}

// sync answers with the node's state when it differs from the one the agent has, and otherwise holds the
// request open (up to `wait` seconds) until it does. The state is derived from the database every time, so
// every kind of change reaches the node without anyone having to announce it: a new client, a deleted one,
// an expiry, a quota that ran out, an edited inbound.
func (s *Server) sync(w http.ResponseWriter, r *http.Request) {
	n, ok := s.auth(w, r)
	if !ok {
		return
	}
	have := r.URL.Query().Get("have")
	wait, _ := strconv.Atoi(r.URL.Query().Get("wait"))
	if wait < 0 {
		wait = 0
	}
	if wait > 30 {
		wait = 30
	}
	poll := s.Poll
	if poll <= 0 {
		poll = time.Second
	}
	deadline := time.Now().Add(time.Duration(wait) * time.Second)
	s.St.NoteNodeSeen(n.ID, time.Now().Unix())
	for {
		cur, err := s.St.Node(n.ID)
		if err != nil {
			fail(w, http.StatusInternalServerError, "node lookup failed")
			return
		}
		st, err := Build(s.St, cur, time.Now().Unix())
		if err != nil {
			fail(w, http.StatusInternalServerError, "could not build the node state")
			return
		}
		if h := st.Hash(); h != have {
			reply(w, http.StatusOK, SyncReply{Hash: h, State: st})
			return
		}
		if !time.Now().Before(deadline) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(poll):
		}
	}
}

func (s *Server) report(w http.ResponseWriter, r *http.Request) {
	n, ok := s.auth(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	var in ReportReq
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		fail(w, http.StatusBadRequest, "invalid report")
		return
	}
	now := time.Now().Unix()
	last := n.StatsSeq
	if in.Seq > 0 && n.Enable {
		l, _, err := s.St.ApplyNodeStats(n.ID, in.Seq, in.Deltas)
		if err != nil {
			// a gap: tell the agent where the panel really is so it can renumber and resend
			var gap bool
			if cur, e := s.St.Node(n.ID); e == nil {
				l, gap = cur.StatsSeq, in.Seq != cur.StatsSeq+1
			}
			if gap {
				reply(w, http.StatusConflict, ReportReply{StatsSeq: l})
				return
			}
			fail(w, http.StatusInternalServerError, errors.New("could not store traffic").Error())
			return
		}
		last = l
	}
	s.St.NoteNodeHealth(n.ID, in.Running, clip(in.Xray, 80), clip(in.AgentVer, 40), in.Error, now)
	reply(w, http.StatusOK, ReportReply{StatsSeq: last})
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
