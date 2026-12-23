// Azad — MedyaIT · designed by Saeed

package live

import (
	"context"
	"log"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"azad/internal/store"
	"azad/internal/xray"
)

const (
	histLen     = 100              // points kept for the dashboard sparkline
	watchWindow = 20 * time.Second // IP lookups only run while a panel page is polling
	pruneAfter  = 10 * time.Minute
)

// UserLive is the realtime state of one client.
type UserLive struct {
	UpBps      int64           `json:"upBps"`   // bytes/s uploaded by the user
	DownBps    int64           `json:"downBps"` // bytes/s downloaded by the user
	Online     bool            `json:"online"`
	IPs        []xray.OnlineIP `json:"ips"`
	LastActive int64           `json:"lastActive"`
}

type Point struct {
	T        int64 `json:"t"`
	UserUp   int64 `json:"userUp"`
	UserDown int64 `json:"userDown"`
	NicRx    int64 `json:"nicRx"`
	NicTx    int64 `json:"nicTx"`
}

type Snapshot struct {
	Now         int64                `json:"now"`
	XrayRunning bool                 `json:"xrayRunning"`
	Users       map[string]*UserLive `json:"users"`
	OnlineCount int                  `json:"onlineCount"`
	UserUpBps   int64                `json:"userUpBps"`
	UserDownBps int64                `json:"userDownBps"`
	Sys         Sys                  `json:"sys"`
	History     []Point              `json:"history"`
}

type Tracker struct {
	X        *xray.Manager
	Interval time.Duration

	mu         sync.Mutex
	users      map[string]*UserLive
	pending    map[string][2]int64 // bytes seen but not yet written to the DB
	hist       []Point
	sys        Sys
	userUp     int64
	userDown   int64
	watchUntil time.Time

	prevCPUTotal, prevCPUIdle uint64
	prevRx, prevTx            uint64
	haveSys                   bool
}

func New(x *xray.Manager, interval time.Duration) *Tracker {
	if interval <= 0 {
		interval = 3 * time.Second
	}
	return &Tracker{X: x, Interval: interval, users: map[string]*UserLive{}, pending: map[string][2]int64{}}
}

// Touch tells the tracker that a panel page is watching, enabling per-IP lookups for a short while.
func (t *Tracker) Touch() {
	t.mu.Lock()
	t.watchUntil = time.Now().Add(watchWindow)
	t.mu.Unlock()
}

// Watching reports whether a panel page has asked for per-IP data in the last few seconds.
func (t *Tracker) Watching() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return time.Now().Before(t.watchUntil)
}

// Run samples until ctx ends. It is the ONLY consumer of Xray's resetting traffic counters.
func (t *Tracker) Run(ctx context.Context) {
	tick := time.NewTicker(t.Interval)
	defer tick.Stop()
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			dt := now.Sub(last).Seconds()
			last = now
			if dt <= 0 {
				dt = t.Interval.Seconds()
			}
			t.sample(now, dt)
		}
	}
}

// SampleSys reads the machine's health once. dt is the number of seconds since the previous call, for the
// rates; the first call has no CPU or network rate. It is for a caller that runs no Run loop (a node's agent)
// and must not be mixed with a running Run on the same Tracker.
func (t *Tracker) SampleSys(dt float64) Sys { return t.sampleSys(dt) }

func (t *Tracker) sampleSys(dt float64) Sys {
	s := Sys{Cores: runtime.NumCPU()}
	if tot, idle, ok := parseCPU(readFirstLine("/proc/stat")); ok {
		if t.haveSys && tot > t.prevCPUTotal {
			dTot, dIdle := float64(tot-t.prevCPUTotal), float64(idle-t.prevCPUIdle)
			s.CPU = 100 * (1 - dIdle/dTot)
			if s.CPU < 0 {
				s.CPU = 0
			}
		}
		t.prevCPUTotal, t.prevCPUIdle = tot, idle
	}
	s.MemTotal, s.MemUsed = parseMeminfo(readFile("/proc/meminfo"))
	s.DiskTotal, s.DiskUsed = diskUsage("/")
	s.Load1, s.Load5, s.Load15 = parseLoad(readFirstLine("/proc/loadavg"))
	if f := strings.Fields(readFirstLine("/proc/uptime")); len(f) > 0 {
		if v, err := strconv.ParseFloat(f[0], 64); err == nil {
			s.Uptime = int64(v)
		}
	}
	rx, tx := parseNetDev(readFile("/proc/net/dev"))
	if t.haveSys && dt > 0 {
		if rx >= t.prevRx {
			s.NicRx = int64(float64(rx-t.prevRx) / dt)
		}
		if tx >= t.prevTx {
			s.NicTx = int64(float64(tx-t.prevTx) / dt)
		}
	}
	t.prevRx, t.prevTx = rx, tx
	t.haveSys = true
	if pid := t.X.Pid(); pid > 0 {
		s.XrayRSS = parseRSS(readFile("/proc/" + strconv.Itoa(pid) + "/status"))
	}
	return s
}

func (t *Tracker) sample(now time.Time, dt float64) {
	sys := t.sampleSys(dt)

	var stats map[string][2]int64
	var haveStats bool
	if t.X.Running() {
		if st, err := t.X.QueryStats(); err == nil {
			stats, haveStats = st, true
		}
	}

	t.mu.Lock()
	watching := now.Before(t.watchUntil)
	t.mu.Unlock()
	var online map[string][]xray.OnlineIP
	var haveOnline bool
	if watching && t.X.Running() {
		if o, err := t.X.OnlineIPs(); err == nil {
			online, haveOnline = o, true
		}
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	t.sys = sys
	unix := now.Unix()
	var sumUp, sumDown int64
	if haveStats {
		for _, u := range t.users {
			u.UpBps, u.DownBps = 0, 0
		}
		for email, d := range stats {
			u := t.users[email]
			if u == nil {
				u = &UserLive{}
				t.users[email] = u
			}
			u.UpBps, u.DownBps = int64(float64(d[0])/dt), int64(float64(d[1])/dt)
			if d[0]+d[1] > 0 {
				u.LastActive = unix
			}
			sumUp += u.UpBps
			sumDown += u.DownBps
			p := t.pending[email]
			p[0] += d[0]
			p[1] += d[1]
			t.pending[email] = p
		}
	}
	if haveOnline {
		for _, u := range t.users {
			u.Online, u.IPs = false, nil
		}
		for email, ips := range online {
			u := t.users[email]
			if u == nil {
				u = &UserLive{}
				t.users[email] = u
			}
			u.Online, u.IPs, u.LastActive = true, ips, unix
		}
	}
	for email, u := range t.users { // keep the map small
		if !u.Online && u.UpBps == 0 && u.DownBps == 0 && unix-u.LastActive > int64(pruneAfter.Seconds()) {
			delete(t.users, email)
		}
	}
	t.userUp, t.userDown = sumUp, sumDown
	t.hist = append(t.hist, Point{T: unix, UserUp: sumUp, UserDown: sumDown, NicRx: sys.NicRx, NicTx: sys.NicTx})
	if len(t.hist) > histLen {
		t.hist = t.hist[len(t.hist)-histLen:]
	}
}

// Snapshot returns a copy safe to serialise.
func (t *Tracker) Snapshot() Snapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := Snapshot{Now: time.Now().Unix(), XrayRunning: t.X.Running(), Users: make(map[string]*UserLive, len(t.users)),
		UserUpBps: t.userUp, UserDownBps: t.userDown, Sys: t.sys, History: append([]Point(nil), t.hist...)}
	for k, u := range t.users {
		c := *u
		c.IPs = append([]xray.OnlineIP(nil), u.IPs...)
		s.Users[k] = &c
		if u.Online || u.UpBps+u.DownBps > 0 {
			s.OnlineCount++
		}
	}
	return s
}

// Flush writes accumulated traffic to the database. On failure the bytes stay pending (nothing is lost).
func (t *Tracker) Flush(st *store.Store) {
	t.mu.Lock()
	batch := t.pending
	t.pending = map[string][2]int64{}
	t.mu.Unlock()
	for email, d := range batch {
		if d[0] == 0 && d[1] == 0 {
			continue
		}
		if err := st.AddUsage(email, d[0], d[1]); err != nil {
			log.Printf("flush usage for %s: %v", email, err)
			t.mu.Lock()
			p := t.pending[email]
			p[0] += d[0]
			p[1] += d[1]
			t.pending[email] = p
			t.mu.Unlock()
		}
	}
}
