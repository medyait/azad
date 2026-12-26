package node

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"azad/internal/limit"
	"azad/internal/live"
	"azad/internal/store"
	warpconfig "azad/internal/warp"
	"azad/internal/xray"
)

// Agent runs on a node. It keeps a small database of its own (agent.db) that always holds the last state the
// panel sent, so a reboot of the node brings the customers back before the panel is reachable again.
type Agent struct {
	Panel    string // panel URL including its base path, e.g. https://panel.example.com/k3j2h
	Token    string
	Dir      string
	Bin      string // the xray binary
	Insecure bool   // allow a plain http:// panel (tests, or a private network you trust)
	Version  string

	ReportEvery time.Duration // default 10s
	Wait        time.Duration // how long one sync request may be held open by the panel; default 25s
	HC          *http.Client  // optional

	XrayBase   string // Xray release download address up to the version folder's parent; default: GitHub
	ExePath    string // the running binary, replaced by an update; default: this process's executable
	UpdateBase string // release download address up to the version folder's parent; default: GitHub of the installed repo

	St *store.Store
	X  *xray.Manager

	mu      sync.Mutex
	have    string
	acked   int64 // last batch number the panel confirmed; -1 until the first answer
	batch   *batch
	pend    map[string][2]int64
	lastErr string
	xrayVer string

	lim        *limit.Limiter // the device limit, enforced against this node's own core
	blocked    []string       // emails that got a new block since the last report
	watchUntil time.Time      // the panel said someone is looking at the online page, until then
	lastStats  time.Time

	sysT         *live.Tracker
	lastSys      time.Time
	started      int64
	coreRestarts int
	cancel       context.CancelFunc
	updating     bool
	updated      bool
	updID        int64 // the last update request this agent took
	updState     string
	updErr       string

	restarts, liveOps int // what apply did, for the tests and for the log

	warpKick  chan struct{}
	warpMu    sync.Mutex // the panel's wish for WARP and the outcome of a test are written one at a time
	warpState string     // what the panel is told about WARP
	// WarpProbe replaces the real tunnel test in tests.
	WarpProbe func(context.Context, warpconfig.Profile) xray.WarpReport
}

// Counters tells how many times a new state needed a core restart and how many live add/remove calls it used.
func (a *Agent) Counters() (restarts, liveOps int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.restarts, a.liveOps
}

func (a *Agent) count(restart bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if restart {
		a.restarts++
	} else {
		a.liveOps++
	}
}

// batch is a numbered package of traffic. Once it is made it never changes, and it is resent until the panel
// confirms it, so a lost answer cannot make the panel count it twice or never.
type batch struct {
	seq    int64
	deltas map[string][2]int64
}

// NewAgent checks the settings and opens the agent's own database.
func NewAgent(panel, token, dir, bin string, insecure bool) (*Agent, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(panel), "/"))
	if err != nil || u.Host == "" {
		return nil, errors.New("the panel address is not a valid URL")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && insecure) {
		return nil, errors.New("the panel address must start with https:// (the token and the Reality keys travel over it); --insecure allows http for a network you trust")
	}
	if len(strings.TrimSpace(token)) < 32 {
		return nil, errors.New("the node token is missing or too short")
	}
	st, err := store.Open(filepath.Join(dir, "agent.db"))
	if err != nil {
		return nil, err
	}
	a := &Agent{Panel: u.String(), Token: strings.TrimSpace(token), Dir: dir, Bin: bin, Insecure: insecure,
		St: st, X: xray.New(st, bin, dir), acked: -1, pend: map[string][2]int64{}, started: time.Now().Unix(),
		warpKick: make(chan struct{}, 1)}
	a.sysT = live.New(a.X, 0)
	a.lim = limit.New(a.X)
	a.lim.OnBlock = func(email string) {
		a.mu.Lock()
		if len(a.blocked) < 200 {
			a.blocked = append(a.blocked, email)
		}
		a.mu.Unlock()
	}
	return a, nil
}

func (a *Agent) client() *http.Client {
	if a.HC != nil {
		return a.HC
	}
	return &http.Client{Timeout: a.wait() + 20*time.Second}
}

func (a *Agent) wait() time.Duration {
	if a.Wait > 0 {
		return a.Wait
	}
	return 25 * time.Second
}

func (a *Agent) every() time.Duration {
	if a.ReportEvery > 0 {
		return a.ReportEvery
	}
	return 10 * time.Second
}

// watchFor is how long the agent keeps sending who is connected after the panel last asked.
const watchFor = 30 * time.Second

// pace is the time between reports: short while someone is looking at the online page, so it moves, and the
// normal one otherwise.
func (a *Agent) pace() time.Duration {
	a.mu.Lock()
	w := time.Now().Before(a.watchUntil)
	a.mu.Unlock()
	if w && a.every() > 3*time.Second {
		return 3 * time.Second
	}
	return a.every()
}

func (a *Agent) setErr(err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err == nil {
		a.lastErr = ""
		return
	}
	a.lastErr = err.Error()
}

// Run blocks until ctx ends.
func (a *Agent) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	a.mu.Lock()
	a.cancel = cancel
	a.mu.Unlock()
	a.xrayVer = a.X.Version()
	if inbs, _ := a.St.Inbounds(); len(inbs) > 0 { // serve the last known state at once
		if err := a.X.Restart(); err != nil {
			log.Printf("node: starting from the saved state failed: %v", err)
			a.setErr(err)
		}
	}
	go a.lim.Run(ctx, a.St)
	warpDone := make(chan struct{})
	go func() { defer close(warpDone); a.warpLoop(ctx) }()
	done := make(chan struct{})
	go func() { defer close(done); a.reportLoop(ctx) }()
	a.syncLoop(ctx)
	<-done
	<-warpDone
	a.X.Stop()
	a.mu.Lock()
	updated := a.updated
	a.mu.Unlock()
	if updated {
		return ErrRestartForUpdate
	}
	return ctx.Err()
}

func sleepCtx(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

func (a *Agent) syncLoop(ctx context.Context) {
	backoff := time.Second
	for ctx.Err() == nil {
		rep, err := a.fetch(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("node: sync: %s", a.pathless(err))
			a.setErr(err)
			sleepCtx(ctx, backoff)
			if backoff *= 2; backoff > 30*time.Second {
				backoff = 30 * time.Second
			}
			continue
		}
		if rep == nil { // nothing changed during the wait
			backoff = time.Second
			continue
		}
		if err := a.apply(rep.State); err != nil {
			log.Printf("node: applying the new state: %v", err)
			a.setErr(err)
			sleepCtx(ctx, backoff) // the old hash stays, so the same state comes again and is retried
			if backoff *= 2; backoff > 30*time.Second {
				backoff = 30 * time.Second
			}
			continue
		}
		backoff = time.Second
		a.setErr(nil)
		a.mu.Lock()
		a.have = rep.Hash
		a.mu.Unlock()
	}
}

func (a *Agent) do(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.Panel+APIPrefix+path, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+a.Token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return a.client().Do(req)
}

func httpErr(resp *http.Response) error {
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
	msg := strings.TrimSpace(string(b))
	var j struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(b, &j) == nil && j.Error != "" {
		msg = j.Error
	}
	return fmt.Errorf("the panel answered %d: %s", resp.StatusCode, msg)
}

// fetch asks for a change; nil means there was none.
func (a *Agent) fetch(ctx context.Context) (*SyncReply, error) {
	a.mu.Lock()
	have := a.have
	a.mu.Unlock()
	q := url.Values{"have": {have}, "wait": {fmt.Sprint(int(a.wait() / time.Second))}}
	resp, err := a.do(ctx, http.MethodGet, "/sync?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNoContent:
		return nil, nil
	case http.StatusOK:
		var rep SyncReply
		if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(&rep); err != nil {
			return nil, fmt.Errorf("unreadable state: %w", err)
		}
		return &rep, nil
	}
	return nil, httpErr(resp)
}

// applyAdBlock keeps the panel's ad blocker in the node's own settings, where the config builder reads it.
func (a *Agent) applyAdBlock(on bool, custom string) (changed bool, err error) {
	want := map[string]string{"adblock": "0", "adblock_custom": custom}
	if on {
		want["adblock"] = "1"
	}
	changed = (a.St.Setting("adblock") == "1") != on || a.St.Setting("adblock_custom") != custom
	if !changed {
		return false, nil
	}
	for k, v := range want {
		if err := a.St.SetSetting(k, v); err != nil {
			return false, err
		}
	}
	return true, nil
}

// pathless is an error without the panel's address: its path is secret, and the journal gets pasted into chats.
func (a *Agent) pathless(err error) string {
	return strings.ReplaceAll(err.Error(), a.Panel, "(panel)")
}

// scrubOnce takes the names a node was given before 2.19.0 out of its database file. Deleting a row leaves its bytes
// in the file until something writes over them.
func (a *Agent) scrubOnce(now []store.Client) {
	if a.St.Setting("scrubbed") == "1" {
		return
	}
	for _, c := range now {
		if !strings.HasPrefix(c.Email, aliasPrefix) {
			return // an older panel that still sends names
		}
	}
	if err := a.St.Scrub(); err != nil {
		log.Printf("node: rewriting the database: %v", err)
		return
	}
	_ = a.St.SetSetting("scrubbed", "1")
}

func ckey(c store.Client) string { return fmt.Sprintf("%d/%s/%s", c.InboundID, c.Email, c.UUID) }

// nodeRows turns the panel's list into the rows of the node's own database. Rows the panel put in one group
// belong to one customer, and the device limit counts them together.
func nodeRows(in []NodeClient) []store.Client {
	out := make([]store.Client, len(in))
	for k, c := range in {
		out[k] = store.Client{ID: c.ID, InboundID: c.InboundID, Email: c.Email, UUID: c.UUID, Enable: true, IPLimit: max(c.Limit, 0)}
		if c.Group > 0 {
			out[k].Shared, out[k].SubID = true, fmt.Sprintf("g%d", c.Group)
		}
	}
	return out
}

// apply makes the local core match the state. A change to the set of inbounds (or to any of their settings)
// needs a restart; clients coming and going on unchanged inbounds are added and removed live, so connected
// users are not cut off every time someone buys a plan.
func (a *Agent) apply(s State) error {
	inbs := make([]store.Inbound, len(s.Inbounds))
	for k, i := range s.Inbounds {
		i.NodeID = 0 // on the node everything is local
		inbs[k] = i
	}
	clients := nodeRows(s.Clients)
	oldI, err := a.St.Inbounds()
	if err != nil {
		return err
	}
	oldC, err := a.St.Clients("")
	if err != nil {
		return err
	}
	if err := a.St.ReplaceNodeState(inbs, clients); err != nil {
		return err
	}
	a.scrubOnce(clients)
	// The panel's switch for refusing Iranian destinations is kept in the node's own settings, where the
	// config builder reads it; a change needs a restart like any other change of the core's rules.
	wantIR := "0"
	if s.BlockIR {
		wantIR = "1"
	}
	irChanged := (a.St.Setting("block_ir") == "1") != s.BlockIR
	if irChanged {
		if err := a.St.SetSetting("block_ir", wantIR); err != nil {
			return err
		}
	}
	adChanged, err := a.applyAdBlock(s.AdBlock, s.AdCustom)
	if err != nil {
		return err
	}
	warpChanged, err := a.applyWarp(s.Warp)
	if err != nil {
		return err
	}
	ob, _ := json.Marshal(oldI)
	nb, _ := json.Marshal(inbs)
	if !a.X.Running() || a.X.Dirty() || irChanged || adChanged || warpChanged || !bytes.Equal(ob, nb) {
		a.count(true)
		return a.X.Restart()
	}
	have := map[string]bool{}
	for _, c := range oldC {
		have[ckey(c)] = true
	}
	want := map[string]bool{}
	for _, c := range clients {
		want[ckey(c)] = true
	}
	byInb := map[int64]store.Inbound{}
	for _, i := range inbs {
		byInb[i.ID] = i
	}
	for _, c := range oldC {
		if !want[ckey(c)] {
			a.count(false)
			if err := a.X.RemoveUser(byInb[c.InboundID], c.Email); err != nil {
				log.Printf("node: live remove failed, restarting: %v", err)
				a.count(true)
				return a.X.Restart()
			}
		}
	}
	for _, c := range clients {
		if !have[ckey(c)] {
			a.count(false)
			if err := a.X.AddUser(byInb[c.InboundID], c); err != nil {
				log.Printf("node: live add failed, restarting: %v", err)
				a.count(true)
				return a.X.Restart()
			}
		}
	}
	return nil
}

func (a *Agent) reportLoop(ctx context.Context) {
	for ctx.Err() == nil {
		a.reportOnce(ctx)
		sleepCtx(ctx, a.pace())
	}
}

// reportOnce also watches the core: a dead one, or one a failed change left behind, is restarted here.
func (a *Agent) reportOnce(ctx context.Context) {
	a.X.TrimLog()
	if !a.X.Running() || a.X.Dirty() {
		if inbs, _ := a.St.Inbounds(); len(inbs) > 0 {
			a.mu.Lock()
			a.coreRestarts++
			a.mu.Unlock()
		}
		if err := a.X.Restart(); err != nil {
			a.setErr(err)
		}
	}
	running := a.X.Running()
	a.mu.Lock()
	watching := time.Now().Before(a.watchUntil)
	a.mu.Unlock()
	var rates map[string][2]int64
	if running {
		if d, err := a.X.QueryStats(); err == nil {
			a.mu.Lock()
			now := time.Now()
			dt := now.Sub(a.lastStats).Seconds()
			if watching && !a.lastStats.IsZero() && dt > 0 {
				rates = map[string][2]int64{}
			}
			a.lastStats = now
			for e, v := range d {
				p := a.pend[e]
				a.pend[e] = [2]int64{p[0] + v[0], p[1] + v[1]}
				if rates != nil {
					rates[e] = [2]int64{int64(float64(v[0]) / dt), int64(float64(v[1]) / dt)}
				}
			}
			a.mu.Unlock()
		}
	}
	var online map[string][]xray.OnlineIP
	if running && watching {
		if o, err := a.X.OnlineIPs(); err == nil {
			online = o
		}
	}
	limits := a.lim.Snapshot()
	a.mu.Lock()
	blocked := a.blocked
	a.blocked = nil
	if a.acked >= 0 && a.batch == nil && len(a.pend) > 0 {
		a.batch = &batch{seq: a.acked + 1, deltas: a.pend}
		a.pend = map[string][2]int64{}
	}
	req := ReportReq{Running: running, Error: a.lastErr, Xray: a.xrayVer, AgentVer: a.Version}
	if req.Error == "" {
		req.Error = a.X.LastError()
	}
	req.Health = a.health()
	req.Online, req.Rates, req.Blocked = online, rates, blocked
	if len(limits) > 0 {
		req.Limits = limits
	}
	req.UpdateID, req.UpdateState, req.UpdateErr = a.updID, a.updState, a.updErr
	if a.batch != nil {
		req.Seq, req.Deltas = a.batch.seq, a.batch.deltas
	}
	a.mu.Unlock()

	resp, err := a.do(ctx, http.MethodPost, "/report", req)
	if err != nil {
		a.keepBlocked(blocked)
		if ctx.Err() == nil {
			log.Printf("node: report: %s", a.pathless(err))
		}
		return
	}
	defer resp.Body.Close()
	var rr ReportReply
	switch resp.StatusCode {
	case http.StatusOK, http.StatusConflict:
		if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&rr); err != nil {
			return
		}
	default:
		a.keepBlocked(blocked)
		log.Printf("node: report: %v", httpErr(resp))
		return
	}
	a.mu.Lock()
	if rr.Watch {
		a.watchUntil = time.Now().Add(watchFor)
	} else {
		a.watchUntil = time.Time{}
	}
	a.acked = rr.StatsSeq
	if a.batch != nil {
		if resp.StatusCode == http.StatusConflict {
			a.batch.seq = rr.StatsSeq + 1 // the panel is somewhere else than we thought: renumber, same content
		} else if rr.StatsSeq >= a.batch.seq {
			a.batch = nil
		}
	}
	a.mu.Unlock()
	if rr.Update != nil {
		a.takeOrder(*rr.Update)
	}
	if rr.XrayUpdate != nil {
		a.takeXrayOrder(*rr.XrayUpdate)
	}
}

// keepBlocked puts back the blocks a failed report did not deliver, so the customer is still told.
func (a *Agent) keepBlocked(b []string) {
	if len(b) == 0 {
		return
	}
	a.mu.Lock()
	a.blocked = append(b, a.blocked...)
	if len(a.blocked) > 200 {
		a.blocked = a.blocked[:200]
	}
	a.mu.Unlock()
}

// health reads the machine once. It is called under a.mu from reportOnce, so it only touches fields of the
// agent and the sampler, which no other goroutine uses.
func (a *Agent) health() *Health {
	now := time.Now()
	dt := now.Sub(a.lastSys).Seconds()
	if a.lastSys.IsZero() || dt <= 0 {
		dt = a.every().Seconds()
	}
	a.lastSys = now
	h := &Health{Sys: a.sysT.SampleSys(dt), CoreRestarts: a.coreRestarts, Started: a.started}
	if err := CanReplace(a.exe()); err != nil {
		h.Caps = Caps{Update: false, UpdateWhy: err.Error()}
	} else {
		h.Caps = Caps{Update: true}
	}
	h.Caps.Xray = CanReplace(a.Bin) == nil
	h.Caps.Warp = true
	h.Warp = a.warpState
	return h
}

func (a *Agent) exe() string {
	if a.ExePath != "" {
		return a.ExePath
	}
	if p, err := os.Executable(); err == nil {
		return p
	}
	return "/usr/local/azad/azad"
}

func (a *Agent) releaseBase(ver string) string {
	if a.UpdateBase != "" {
		return strings.TrimRight(a.UpdateBase, "/") + "/v" + ver
	}
	return "https://github.com/" + repoOf(a.exe()) + "/releases/download/v" + ver
}

// takeOrder starts the update the panel asked for, once per request.
func (a *Agent) takeOrder(o UpdateOrder) {
	a.mu.Lock()
	if a.updating || o.ID == a.updID || o.To == a.Version {
		a.mu.Unlock()
		return
	}
	a.updID, a.updErr = o.ID, ""
	if _, ok := ParseVersion(o.To); !ok {
		a.updState, a.updErr = "failed", fmt.Sprintf("%q is not a release number", o.To)
		a.mu.Unlock()
		return
	}
	if c, ok := CompareVersions(o.To, a.Version); ok && c < 0 {
		a.updState, a.updErr = "failed", "refusing to go back to an older version ("+a.Version+" to "+o.To+")"
		a.mu.Unlock()
		return
	}
	a.updating, a.updState = true, "downloading"
	a.mu.Unlock()
	go a.runUpdate(o)
}

func (a *Agent) runUpdate(o UpdateOrder) {
	hc := a.HC
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Minute}
	}
	ctx, stop := context.WithTimeout(context.Background(), 12*time.Minute)
	defer stop()
	err := InstallRelease(ctx, hc, a.releaseBase(o.To), o.To, a.exe(), func(state string) {
		a.mu.Lock()
		a.updState = state
		a.mu.Unlock()
	})
	a.mu.Lock()
	a.updating = false
	if err != nil {
		a.updState, a.updErr = "failed", err.Error()
		a.mu.Unlock()
		log.Printf("node: update to %s failed: %v", o.To, err)
		return
	}
	a.updState, a.updated = "restarting", true
	cancel := a.cancel
	a.mu.Unlock()
	log.Printf("node: %s is in place, restarting", o.To)
	if cancel != nil {
		cancel()
	}
}
