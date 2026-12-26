// Azad — MedyaIT · designed by Saeed

package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"azad/internal/adblock"
	"azad/internal/scan"
	"azad/internal/store"
)

// ---------- inbound helpers: port checks and defaults for the "new inbound" form ----------

// portBusy is true only when another program is listening there. Other errors (for example a permission
// error for ports below 1024) are not treated as "busy": Xray runs with the rights needed for them.
func portBusy(port int) bool {
	l, err := net.Listen("tcp", ":"+strconv.Itoa(port))
	if err == nil {
		_ = l.Close()
		return false
	}
	return errors.Is(err, syscall.EADDRINUSE)
}

// portConflict explains why an inbound can not use its port, or returns nil.
func (s *Server) portConflict(i *store.Inbound) error {
	all, err := s.St.Inbounds()
	if err != nil {
		return err
	}
	var old *store.Inbound
	for k := range all {
		if all[k].ID == i.ID {
			old = &all[k]
		} else if all[k].Port == i.Port && all[k].NodeID == i.NodeID { // two machines may use the same port
			return errors.New("this port is already used by another inbound")
		}
	}
	if i.NodeID != 0 {
		return nil // the node's own free ports are not known here; its agent reports a clash in the node's error
	}
	if !i.Enable || (old != nil && old.Enable && old.Port == i.Port) {
		return nil // a disabled inbound does not listen; an unchanged running one holds its own port
	}
	if portBusy(i.Port) {
		return fmt.Errorf("port %d is already in use by another program on this server", i.Port)
	}
	return nil
}

// freePort picks a port that no inbound of the same machine uses; node 0 is this server, whose own listening
// ports are also checked. The panel cannot look at a node's sockets, so a node only avoids its own inbounds.
// self is the inbound being edited (0 for a new one): its own port is not "taken", and while it runs here the
// listener on that port is its own core.
func (s *Server) freePort(prefer []int, node, self int64) int {
	used := map[int]bool{10085: true}
	if node == 0 {
		used[s.St.SettingInt("web_port", 2053)] = true
		used[s.St.SettingInt("sub_port", 2083)] = true
		used[AlsoPort(s.St)] = true
	}
	if all, err := s.St.Inbounds(); err == nil {
		for _, i := range all {
			if i.NodeID == node && i.ID != self {
				used[i.Port] = true
			}
		}
	}
	running := 0
	if old := s.inboundByID(self); old != nil && old.Enable && old.NodeID == node {
		running = old.Port
	}
	ok := func(p int) bool { return !used[p] && (node != 0 || p == running || !portBusy(p)) }
	for _, p := range prefer {
		if ok(p) {
			return p
		}
	}
	for k := 0; k < 60; k++ {
		if p := 20000 + rand.IntN(40000); ok(p) {
			return p
		}
	}
	return 0
}

func (s *Server) inboundByID(id int64) *store.Inbound {
	if id <= 0 {
		return nil
	}
	all, err := s.St.Inbounds()
	if err != nil {
		return nil
	}
	for k := range all {
		if all[k].ID == id {
			return &all[k]
		}
	}
	return nil
}

// inboundHints gives the new-inbound form what it needs to pre-fill itself.
func (s *Server) inboundHints(w http.ResponseWriter, r *http.Request) {
	node, _ := strconv.ParseInt(r.URL.Query().Get("node"), 10, 64)
	reserved := []int{10085}
	if node == 0 {
		reserved = append(reserved, s.St.SettingInt("web_port", 2053), s.St.SettingInt("sub_port", 2083))
		if p := AlsoPort(s.St); p > 0 {
			reserved = append(reserved, p)
		}
	}
	// "Free port" sends the number in the box and the inbound being edited. The box keeps its number when it is
	// usable; otherwise the inbound's own port comes first, so a running inbound is not moved by accident.
	self, _ := strconv.ParseInt(r.URL.Query().Get("inbound"), 10, 64)
	want, _ := strconv.Atoi(r.URL.Query().Get("port"))
	prefer := []int{443, 8443, 2096, 2087}
	if old := s.inboundByID(self); old != nil && old.NodeID == node {
		prefer = append([]int{old.Port}, prefer...)
	}
	if want > 0 && want < 65536 {
		prefer = append([]int{want}, prefer...)
	}
	holder := "" // the other inbound that has the number in the box
	if all, err := s.St.Inbounds(); err == nil {
		for _, i := range all {
			if i.NodeID == node && i.ID != self && i.Port == want {
				holder = i.Remark
			}
		}
	}
	port := s.freePort(prefer, node, self)
	writeJSON(w, 200, map[string]any{
		"holder":   holder,
		"tls":      node == 0 && s.Svc.SubTLSEnabled(),
		"domain":   s.Svc.SubHost(),
		"dest":     scan.DefaultTarget + ":443",
		"ports":    map[string]int{"reality": port, "tls": port},
		"reserved": reserved,
	})
}

// ---------- Reality target scan ----------

var scanBusy sync.Mutex

// findTargets probes the suggested sites from this server. A variable so a test needs no network.
var findTargets = func(ctx context.Context) []scan.Result {
	return (&scan.Scanner{Timeout: 4 * time.Second}).Many(ctx, scan.Candidates, "")
}

func (s *Server) realityScan(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Targets []string `json:"targets"`
		SNI     string   `json:"sni"`
		Find    bool     `json:"find"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	var targets []string
	if !in.Find {
		seen := map[string]bool{}
		for _, t := range in.Targets {
			if t = strings.TrimSpace(t); t != "" && !seen[t] {
				seen[t] = true
				targets = append(targets, t)
			}
		}
		if len(targets) == 0 {
			fail(w, 400, errors.New("enter a site to scan, like www.nvidia.com"))
			return
		}
		if len(targets) > 12 {
			fail(w, 400, errors.New("too many targets (max 12)"))
			return
		}
	}
	if !scanBusy.TryLock() {
		fail(w, 429, errors.New("another scan is still running, try again in a few seconds"))
		return
	}
	defer scanBusy.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	if in.Find {
		rs := findTargets(ctx)
		// every usable one, fastest first: a short "best of" hid sites the owner was looking for
		writeJSON(w, 200, map[string]any{"results": scan.Rank(rs, 0), "scanned": len(rs)})
		return
	}
	sni := ""
	if len(targets) == 1 {
		sni = in.SNI
	}
	rs := (&scan.Scanner{Timeout: 6 * time.Second}).Many(ctx, targets, sni)
	writeJSON(w, 200, map[string]any{"results": rs, "scanned": len(rs)})
}

// ---------- ad blocker: data updates and the custom list ----------

func (s *Server) adblockUpdater() *adblock.Updater {
	u := adblock.New(s.X)
	u.SkipRestart = s.St.Setting("adblock") != "1" // the data is only read while the blocker is on
	return u
}

func (s *Server) adblockState() map[string]any {
	var updated, next int64
	fmt.Sscan(s.St.Setting("adblock_updated"), &updated)
	fmt.Sscan(s.St.Setting("adblock_next"), &next)
	custom, _ := adblock.ParseCustom(s.St.Setting("adblock_custom"))
	return map[string]any{
		"enabled":     s.St.Setting("adblock") == "1",
		"custom":      s.St.Setting("adblock_custom"),
		"customCount": len(custom),
		"source":      adblock.SourceOf(s.St),
		"sources":     []map[string]string{{"id": "loyalsoldier", "name": adblock.Sources["loyalsoldier"].Name}, {"id": "v2fly", "name": adblock.Sources["v2fly"].Name}},
		"auto":        s.St.Setting("adblock_auto") == "1",
		"nextAuto":    next,
		"updatedAt":   updated,
		"used":        s.St.Setting("adblock_used"),
		"error":       s.St.Setting("adblock_error"),
		"data":        adblock.Describe(s.X),
	}
}

func (s *Server) getAdblock(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.adblockState())
}

func (s *Server) postAdblock(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled *bool   `json:"enabled"`
		Custom  *string `json:"custom"`
		Source  *string `json:"source"`
		Auto    *bool   `json:"auto"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	norm := func(text string) string { r, _ := adblock.ParseCustom(text); return strings.Join(r, "\n") }
	oldOn, oldCustom := s.St.Setting("adblock") == "1", norm(s.St.Setting("adblock_custom"))
	flag := func(b bool) string {
		if b {
			return "1"
		}
		return "0"
	}
	if in.Custom != nil {
		if _, err := adblock.ParseCustom(*in.Custom); err != nil {
			fail(w, 400, err)
			return
		}
	}
	if in.Source != nil && adblock.Sources[*in.Source].URL == "" {
		fail(w, 400, errors.New("unknown source"))
		return
	}
	set := func(k, v string) bool {
		if s.St.Setting(k) == v {
			return true
		}
		if err := s.St.SetSetting(k, v); err != nil {
			fail(w, 500, err)
			return false
		}
		return true
	}
	if in.Enabled != nil && !set("adblock", flag(*in.Enabled)) {
		return
	}
	if in.Custom != nil && !set("adblock_custom", strings.TrimSpace(*in.Custom)) {
		return
	}
	if in.Source != nil && !set("adblock_source", *in.Source) {
		return
	}
	if in.Auto != nil && !set("adblock_auto", flag(*in.Auto)) {
		return
	}
	newOn := s.St.Setting("adblock") == "1"
	if newOn != oldOn || (newOn && norm(s.St.Setting("adblock_custom")) != oldCustom) {
		if err := s.X.Restart(); err != nil {
			fail(w, 500, fmt.Errorf("saved, but xray restart failed: %w", err))
			return
		}
	}
	writeJSON(w, 200, s.adblockState())
}

func (s *Server) updateAdblock(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Source string `json:"source"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in)
	src := in.Source
	if src == "" {
		src = adblock.SourceOf(s.St)
	}
	if adblock.Sources[src].URL == "" {
		fail(w, 400, errors.New("unknown source"))
		return
	}
	if s.St.Setting("adblock_source") != src {
		_ = s.St.SetSetting("adblock_source", src)
	}
	// the download can take longer than the server's normal write timeout
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(4 * time.Minute))
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	res, err := s.adblockUpdater().RunRecorded(ctx, s.St, src)
	if err != nil {
		code := 502
		if errors.Is(err, adblock.ErrBusy) {
			code = 409
		}
		fail(w, code, err)
		return
	}
	st := s.adblockState()
	st["result"] = res
	writeJSON(w, 200, st)
}

func (s *Server) resetAdblock(w http.ResponseWriter, r *http.Request) {
	if err := s.adblockUpdater().Reset(); err != nil {
		code := 500
		if errors.Is(err, adblock.ErrBusy) {
			code = 409
		}
		fail(w, code, err)
		return
	}
	writeJSON(w, 200, s.adblockState())
}
