// Azad — MedyaIT · designed by Saeed

// Package limit enforces a per-client cap on simultaneous devices.
//
// Xray does not know what a "device" is: the only thing it reports for a connected user is the set
// of source IPs. So a device here is a distinct source address (an IPv6 address is folded to its
// /64, because phones rotate privacy addresses inside it). The first addresses to show up keep
// the free slots; any further address is blocked with a routing rule until a slot frees up.
package limit

import (
	"context"
	"log"
	"net"
	"sort"
	"sync"
	"time"

	"azad/internal/store"
	"azad/internal/xray"
)

const (
	// slotGrace keeps a slot for an address that went quiet, so a phone that drops Wi-Fi for a
	// moment does not lose its place to a neighbour. Xray itself forgets an idle IP after ~20 s.
	slotGrace = 60 // seconds
	// banTTL drops a block that nobody asked to lift, so rules never pile up.
	banTTL = 10 * 60 // seconds
	// every is how often the online list is examined.
	every = 10 * time.Second
)

// Core is the part of the Xray manager the limiter needs.
type Core interface {
	OnlineIPs() (map[string][]xray.OnlineIP, error)
	SetBans([]xray.SrcBan) error // the complete set in force
	CutSources([]string) (int, error)
	Pid() int
}

// Info is what the panel shows for one limited client.
type Info struct {
	Limit   int      `json:"limit"`
	Devices []string `json:"devices"` // addresses that currently hold a slot
	Blocked []string `json:"blocked"` // addresses refused because every slot is taken
}

type slot struct{ last, since int64 }

type Limiter struct {
	X Core
	// OnBlock, when set, is called (in its own goroutine) once per client each time new blocks
	// were installed for it. The caller decides how often a person may be told.
	OnBlock func(email string)

	imu     sync.Mutex // guards info and problem only, so the panel never waits for a slow xray call
	info    map[string]Info
	problem string // why the limit is not being enforced this round, for the panel
	uncut   string // why open connections could not be closed; stays until a later close works

	mu      sync.Mutex
	slots   map[string]map[string]*slot // email → address → slot
	bans    map[string]map[string]int64 // email → address → when it was blocked
	applied map[xray.SrcBan]bool        // rules currently installed in the core
	pid     int
}

func New(x Core) *Limiter {
	return &Limiter{X: x, slots: map[string]map[string]*slot{}, bans: map[string]map[string]int64{},
		applied: map[xray.SrcBan]bool{}, info: map[string]Info{}}
}

// Key folds an address into the unit that counts as one device.
func Key(ip string) string {
	p := net.ParseIP(ip)
	if p == nil {
		return ip
	}
	if v4 := p.To4(); v4 != nil {
		return v4.String()
	}
	return (&net.IPNet{IP: p.Mask(net.CIDRMask(64, 128)), Mask: net.CIDRMask(64, 128)}).String()
}

// Snapshot returns the current state for the panel, keyed by client email.
func (l *Limiter) Snapshot() map[string]Info {
	if l == nil {
		return map[string]Info{}
	}
	l.imu.Lock()
	defer l.imu.Unlock()
	out := make(map[string]Info, len(l.info))
	for k, v := range l.info {
		out[k] = v
	}
	return out
}

// step moves the state forward one round and returns the complete set of blocks that should be in
// force afterwards. It only touches memory, so it can be tested without a core.
func (l *Limiter) step(now int64, limits map[string]int, online map[string][]xray.OnlineIP) map[xray.SrcBan]bool {
	for e := range l.slots {
		if limits[e] <= 0 {
			delete(l.slots, e)
		}
	}
	for e := range l.bans {
		if limits[e] <= 0 {
			delete(l.bans, e)
		}
	}
	info := map[string]Info{}
	for email, lim := range limits {
		if lim <= 0 {
			continue
		}
		active := map[string]bool{}
		for _, ip := range online[email] {
			active[Key(ip.IP)] = true
		}
		sl, bn := l.slots[email], l.bans[email]
		if sl == nil {
			sl = map[string]*slot{}
			l.slots[email] = sl
		}
		if bn == nil {
			bn = map[string]int64{}
			l.bans[email] = bn
		}
		// 1. refresh slots of addresses that are still talking, free those that left
		for k, s := range sl {
			if active[k] {
				s.last = now
			} else if now-s.last > slotGrace {
				delete(sl, k)
			}
		}
		// 2. a limit that was lowered evicts the newest devices first
		if len(sl) > lim {
			keys := sortedKeys(sl, func(a, b string) bool { return sl[a].since > sl[b].since || (sl[a].since == sl[b].since && a > b) })
			for _, k := range keys[:len(sl)-lim] {
				delete(sl, k)
				bn[k] = now
			}
		}
		// 3. blocks that were never lifted expire on their own
		for k, at := range bn {
			if now-at > banTTL {
				delete(bn, k)
			}
		}
		// 4. addresses without a slot take a free one, the rest are blocked. Addresses that appear
		// in the same round are ordered by address; later rounds never reshuffle held slots.
		var fresh []string
		for k := range active {
			if _, ok := sl[k]; !ok {
				if _, banned := bn[k]; !banned {
					fresh = append(fresh, k)
				}
			}
		}
		sort.Strings(fresh)
		free := lim - len(sl)
		admitted := 0
		for _, k := range fresh {
			if admitted < free {
				sl[k] = &slot{last: now, since: now}
				admitted++
			} else {
				bn[k] = now
			}
		}
		// 5. room left over: let the longest-waiting blocked address try again
		if lim-len(sl) > 0 && len(bn) > 0 {
			oldest := ""
			for k, at := range bn {
				if oldest == "" || at < bn[oldest] || (at == bn[oldest] && k < oldest) {
					oldest = k
				}
			}
			delete(bn, oldest)
		}
		in := Info{Limit: lim, Devices: []string{}, Blocked: []string{}}
		for k := range sl {
			in.Devices = append(in.Devices, k)
		}
		for k := range bn {
			in.Blocked = append(in.Blocked, k)
		}
		sort.Strings(in.Devices)
		sort.Strings(in.Blocked)
		info[email] = in
	}
	l.setInfo(info)
	want := map[xray.SrcBan]bool{}
	for email, bn := range l.bans {
		for k := range bn {
			want[xray.SrcBan{Email: email, Source: k}] = true
		}
	}
	return want
}

func (l *Limiter) setInfo(i map[string]Info) {
	l.imu.Lock()
	l.info = i
	l.imu.Unlock()
}

func sortedKeys[V any](m map[string]V, less func(a, b string) bool) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Slice(ks, func(i, j int) bool { return less(ks[i], ks[j]) })
	return ks
}

// Problem says why the limit is not (fully) enforced right now, or "".
func (l *Limiter) Problem() string {
	if l == nil {
		return ""
	}
	l.imu.Lock()
	defer l.imu.Unlock()
	if l.problem != "" {
		return l.problem
	}
	return l.uncut
}

func (l *Limiter) report(p string) { l.note(&l.problem, p) }

func (l *Limiter) note(field *string, p string) {
	l.imu.Lock()
	changed := *field != p
	*field = p
	l.imu.Unlock()
	if changed && p != "" {
		log.Printf("limit: %s", p)
	}
}

// Tick runs one round against the core, counting every email on its own.
func (l *Limiter) Tick(now int64, limits map[string]int) { l.TickPeople(now, limits, nil) }

// TickPeople runs one round against the core. person maps an email to the customer it belongs to: one customer
// on several locations has one row (and one email) per location, and the limit is for the customer, not per row.
// An email that is not in person is a customer of its own.
func (l *Limiter) TickPeople(now int64, limits map[string]int, person map[string]string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	limited := false
	for _, v := range limits {
		if v > 0 {
			limited = true
		}
	}
	if !limited && len(l.applied) == 0 {
		l.setInfo(map[string]Info{})
		l.report("")
		l.note(&l.uncut, "")
		return
	}
	var online map[string][]xray.OnlineIP
	if limited {
		o, err := l.X.OnlineIPs()
		if err != nil {
			if l.X.Pid() != 0 { // a core that is down or restarting is tried again next round
				l.report("the core cannot list who is connected, so no device limit is enforced: " + err.Error())
			}
			return
		}
		online = o
	}
	// a restarted core has lost every rule we installed
	if p := l.X.Pid(); p != l.pid {
		l.pid = p
		l.applied = map[xray.SrcBan]bool{}
	}

	key := func(email string) string {
		if p := person[email]; p != "" {
			return "\x00" + p // cannot collide with an email
		}
		return email
	}
	members := map[string][]string{}
	pl := map[string]int{}
	po := map[string][]xray.OnlineIP{}
	for email, lim := range limits {
		if lim <= 0 {
			continue
		}
		k := key(email)
		members[k] = append(members[k], email)
		if pl[k] == 0 || lim < pl[k] {
			pl[k] = lim
		}
		po[k] = append(po[k], online[email]...)
	}
	want := map[xray.SrcBan]bool{}
	for b := range l.step(now, pl, po) {
		for _, email := range members[b.Email] {
			want[xray.SrcBan{Email: email, Source: b.Source}] = true
		}
	}
	l.spread(members)

	var add []xray.SrcBan
	changed := false
	for b := range want {
		if !l.applied[b] {
			add = append(add, b)
		}
	}
	for b := range l.applied {
		changed = changed || !want[b]
	}
	if len(add) == 0 && !changed {
		l.report("")
		return
	}
	all := make([]xray.SrcBan, 0, len(want))
	for b := range want {
		all = append(all, b)
	}
	sortBans(all)
	if err := l.X.SetBans(all); err != nil {
		l.report("the blocks could not be installed: " + err.Error())
		return
	}
	l.applied = want
	l.report("")
	if len(add) == 0 {
		return
	}
	sortBans(add)
	var sources []string
	seen, told := map[string]bool{}, map[string]bool{}
	// Counts only: a name with an address says who the customer is and where. The Users page shows both.
	log.Printf("limit: %d new block(s) for devices over a limit", len(add))
	for _, b := range add {
		if !seen[b.Source] {
			seen[b.Source] = true
			sources = append(sources, b.Source)
		}
		if l.OnBlock != nil && !told[key(b.Email)] {
			told[key(b.Email)] = true
			go l.OnBlock(b.Email)
		}
	}
	// the rule only refuses new connections; what the device already has open must be closed
	if _, err := l.X.CutSources(sources); err != nil {
		l.note(&l.uncut, "new connections are blocked, but open ones cannot be closed: "+err.Error())
		return
	}
	l.note(&l.uncut, "")
}

// spread turns what step recorded per customer back into one entry per email, which is what the panel shows.
func (l *Limiter) spread(members map[string][]string) {
	l.imu.Lock()
	defer l.imu.Unlock()
	out := map[string]Info{}
	for k, v := range l.info {
		for _, email := range members[k] {
			out[email] = v
		}
	}
	l.info = out
}

func sortBans(b []xray.SrcBan) {
	sort.Slice(b, func(i, j int) bool {
		return b[i].Email < b[j].Email || (b[i].Email == b[j].Email && b[i].Source < b[j].Source)
	})
}

// Run examines the online list every few seconds until ctx ends. It does nothing (not even
// running the xray tool) while no client has a limit.
func (l *Limiter) Run(ctx context.Context, st *store.Store) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			cs, err := st.Clients("enable=1")
			if err != nil {
				continue
			}
			limits, person := people(cs)
			l.TickPeople(time.Now().Unix(), limits, person)
		}
	}
}

// people returns the device limit of each email and, for the rows of a customer who is on several locations,
// which customer they are.
func people(cs []store.Client) (map[string]int, map[string]string) {
	limits, person := map[string]int{}, map[string]string{}
	for _, c := range cs {
		if c.IPLimit <= 0 {
			continue
		}
		limits[c.Email] = c.IPLimit
		if c.Shared && c.SubID != "" {
			person[c.Email] = c.SubID
		}
	}
	return limits, person
}
