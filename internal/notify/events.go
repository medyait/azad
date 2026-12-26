// Azad — MedyaIT · designed by Saeed

package notify

import (
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"
	"sync"
	"time"

	"azad/internal/store"
)

// The events the admins can be told about, and the periodic report. Every key is a setting.
var defaults = map[string]string{
	"report_every": "daily", "report_hour": "0",
	"ev_xray": "1", "ev_node_down": "1", "ev_node_up": "1", "node_down_min": "3",
	"ev_out_down": "0", "ev_out_up": "0",
	"ev_traffic": "0", "traffic_gb": "20",
	"ev_cpu": "1", "cpu_pct": "80", "ev_mem": "0", "mem_pct": "90",
	"ev_login": "1",
}

// Keys lists the settings of this file.
var Keys = []string{"report_every", "report_hour", "ev_xray", "ev_node_down", "ev_node_up", "node_down_min", "ev_out_down", "ev_out_up",
	"ev_traffic", "traffic_gb", "ev_cpu", "cpu_pct", "ev_mem", "mem_pct", "ev_login"}

var ranges = map[string][2]int{"report_hour": {0, 23}, "node_down_min": {1, 60}, "traffic_gb": {1, 10000}, "cpu_pct": {10, 100}, "mem_pct": {10, 100}}

// Known reports whether k is a setting of this file.
func Known(k string) bool { _, ok := defaults[k]; return ok }

// Check validates one setting. An empty number means the default.
func Check(k, v string) (string, error) {
	if k == "report_every" {
		switch v {
		case "off", "hourly", "12h", "daily", "weekly":
			return v, nil
		case "":
			return defaults[k], nil
		}
		return "", errors.New("the report can be off, hourly, 12h, daily or weekly")
	}
	if r, ok := ranges[k]; ok {
		if v == "" {
			return defaults[k], nil
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < r[0] || n > r[1] {
			return "", fmt.Errorf("%s must be a number from %d to %d", k, r[0], r[1])
		}
		return strconv.Itoa(n), nil
	}
	if v != "1" {
		return "0", nil
	}
	return "1", nil
}

type settings interface{ Setting(key string) string }

// value is what is in force for a key. An owner who had switched admin alerts off before these existed gets none
// of them until they switch one on.
func value(st settings, k string) string {
	if v, err := Check(k, st.Setting(k)); err == nil && st.Setting(k) != "" {
		return v
	}
	if st.Setting("notify_admin") == "0" {
		if k == "report_every" {
			return "off"
		}
		if strings.HasPrefix(k, "ev_") {
			return "0"
		}
	}
	return defaults[k]
}

func number(st settings, k string) int { n, _ := strconv.Atoi(value(st, k)); return n }

// Current returns every setting of this file as it is in force.
func Current(st settings) map[string]string {
	out := map[string]string{}
	for _, k := range Keys {
		out[k] = value(st, k)
	}
	return out
}

// On reports whether an event is wanted.
func (n *Notifier) On(ev string) bool { return value(n.St, ev) == "1" }

// NodeGrace is how long a node must stay broken before the admins hear of it.
func NodeGrace(st settings) time.Duration {
	return time.Duration(number(st, "node_down_min")) * time.Minute
}

// eventOf names the event an alert belongs to; the rest are faults of the panel itself, under "notify_admin".
func eventOf(key string) string {
	for p, ev := range map[string]string{"xray-down": "ev_xray", "xray-failed": "ev_xray", "node-down-": "ev_node_down", "node-up-": "ev_node_up",
		"out-down": "ev_out_down", "out-up": "ev_out_up", "cpu-": "ev_cpu", "mem-": "ev_mem"} {
		if strings.HasPrefix(key, p) {
			return ev
		}
	}
	return ""
}

func (n *Notifier) toAdmins(text string) {
	if n.Admins == nil {
		return
	}
	for _, a := range n.Admins() {
		n.tell(a, text, 0)
	}
}

// ---------- logins ----------

const failEvery = 10 * time.Minute // the shortest gap between two notes about failed logins

type loginWatch struct {
	mu    sync.Mutex
	fails int
	last  time.Time
}

// Login tells the admins that somebody signed in to the panel or tried to. who is empty for a name that no account
// has: people type their password into the wrong box, and it must not end up in a chat. A flood of failures is
// one message with a count.
func (n *Notifier) Login(ok, codeWrong bool, who, ip string, now time.Time) {
	if !n.On("ev_login") {
		return
	}
	at := now.Format("2006-01-02 15:04")
	if ok {
		n.toAdmins(fmt.Sprintf("🔐 ورود به پنل: <b>%s</b>\nآدرس: <code>%s</code>\n%s\nاگر شما نبودید، رمز را عوض کنید؛ همه‌ی نشست‌ها بسته می‌شوند.",
			html.EscapeString(who), html.EscapeString(ip), at))
		return
	}
	n.logins.mu.Lock()
	n.logins.fails++
	count := n.logins.fails
	if !codeWrong && !n.logins.last.IsZero() && now.Sub(n.logins.last) < failEvery {
		n.logins.mu.Unlock()
		return
	}
	n.logins.fails, n.logins.last = 0, now
	n.logins.mu.Unlock()
	if who == "" {
		who = "نامی که وجود ندارد"
	}
	head := "⚠️ ورود ناموفق به پنل"
	if codeWrong {
		head = "🚨 رمز پنل درست وارد شد ولی کد دومرحله‌ای اشتباه بود"
	}
	text := fmt.Sprintf("%s: <b>%s</b>\nآدرس: <code>%s</code>\n%s", head, html.EscapeString(who), html.EscapeString(ip), at)
	if count > 1 {
		text += fmt.Sprintf("\nتعداد تلاش ناموفق از پیام قبلی: %d", count)
	}
	n.toAdmins(text)
}

// ---------- the machine, the outbound and heavy users ----------

const (
	highFor  = 4                // samples in a row (one minute) before a load counts as high
	outQuiet = 60 * time.Second // sending without an answer for this long means the way out is broken
	outBytes = 1000             // and at least this much was sent; an idle tunnel sends far less in a minute
)

// Monitor remembers what it saw between two calls. It is used by one goroutine.
type Monitor struct {
	N *Notifier

	load map[string]*loadState

	outAt   time.Time // when the last answer came (or when watching began)
	outUp   int64     // bytes sent since then
	outTold bool

	day  string
	base map[string]int64
}

type loadState struct {
	high, low int
	told      bool
}

// System looks at the CPU and memory use in percent.
func (m *Monitor) System(cpu, mem float64, now time.Time) {
	m.one("cpu", "پردازنده", cpu, number(m.N.St, "cpu_pct"), now)
	m.one("mem", "حافظه", mem, number(m.N.St, "mem_pct"), now)
}

func (m *Monitor) one(key, name string, v float64, limit int, now time.Time) {
	if m.load == nil {
		m.load = map[string]*loadState{}
	}
	s := m.load[key]
	if s == nil {
		s = &loadState{}
		m.load[key] = s
	}
	if v >= float64(limit) {
		s.high, s.low = s.high+1, 0
	} else {
		s.high, s.low = 0, s.low+1
	}
	switch {
	case s.high >= highFor && !s.told:
		s.told = true
		m.N.Admin(key+"-high", fmt.Sprintf("مصرف %s سرور یک دقیقه است بالای %d٪ مانده (الان %.0f٪).", name, limit, v), now)
	case s.told && s.low >= highFor:
		s.told = false
	}
}

// Outbound is told how many bytes went out through WARP and came back since the last call. Going out with nothing
// coming back is what a broken tunnel looks like from here; no traffic at all says nothing either way.
func (m *Monitor) Outbound(up, down int64, now time.Time) {
	if m.outAt.IsZero() || down > 0 {
		if m.outTold && down > 0 {
			m.outTold = false
			m.N.Admin("out-up", "خروجی WARP دوباره کار می‌کند.", now)
		}
		m.outAt, m.outUp = now, 0
		return
	}
	m.outUp += max(up, 0)
	if !m.outTold && m.outUp >= outBytes && now.Sub(m.outAt) >= outQuiet {
		m.outTold = true
		m.N.Admin("out-down", "خروجی WARP جواب نمی‌دهد: ترافیک کاربرها می‌رود ولی چیزی برنمی‌گردد. از پنل ← WARP تست بگیرید یا مسیر اینباندها را از WARP بردارید.", now)
	}
}

// OutboundOff forgets the state when WARP is switched off or the core was restarted.
func (m *Monitor) OutboundOff() { m.outAt, m.outUp, m.outTold = time.Time{}, 0, false }

// Traffic tells the admins about a customer who used more than the limit in one day. Days follow the server's
// clock, and a panel that starts in the middle of a day counts from there.
func (m *Monitor) Traffic(cs []store.Client, now time.Time) {
	if !m.N.On("ev_traffic") {
		m.base = nil
		return
	}
	day := now.Format("2006-01-02")
	if m.base == nil || m.day != day {
		m.base, m.day = map[string]int64{}, day
	}
	limit := int64(number(m.N.St, "traffic_gb"))
	used, lead := map[string]int64{}, map[string]store.Client{}
	for _, c := range cs {
		k := c.SubID
		used[k] += c.Up + c.Down
		if l, ok := lead[k]; !ok || c.Lead && !l.Lead {
			lead[k] = c
		}
	}
	for k, u := range used {
		b, ok := m.base[k]
		if !ok || u < b { // first seen, or the usage was reset
			m.base[k] = u
			continue
		}
		c := lead[k]
		if u-b < limit<<30 || m.N.St.NoticeSent(c.ID, "traffic", day) {
			continue
		}
		m.N.St.MarkNotice(c.ID, "traffic", day, now.Unix())
		m.N.toAdmins(fmt.Sprintf("📈 مصرف بالا: <b>%s</b> امروز %s گیگابایت مصرف کرده (حد هشدار: %d).", html.EscapeString(c.Email), gb(u-b), limit))
	}
}

// ---------- the periodic report ----------

// Slot returns the moment the latest report of this kind was due at or before now; zero when reports are off.
func Slot(every string, hour int, now time.Time) time.Time {
	day := time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, now.Location())
	switch every {
	case "hourly":
		return now.Truncate(time.Hour)
	case "12h":
		for t := day.Add(24 * time.Hour); ; t = t.Add(-12 * time.Hour) {
			if !t.After(now) {
				return t
			}
		}
	case "daily", "weekly":
		if day.After(now) {
			day = day.AddDate(0, 0, -1)
		}
		for every == "weekly" && day.Weekday() != time.Saturday { // the week starts on Saturday
			day = day.AddDate(0, 0, -1)
		}
		return day
	}
	return time.Time{}
}

// lateBy is how long after its time a report still goes out. A panel that was off for longer skips it.
const lateBy = time.Hour

// ReportDue says whether to send a report now, given when the last one was handled (0 = never). The caller stores
// now as handled whenever handled is true: a new installation then waits for the next time instead of sending at once.
func ReportDue(st settings, last int64, now time.Time) (send, handled bool) {
	slot := Slot(value(st, "report_every"), number(st, "report_hour"), now)
	if slot.IsZero() || last >= slot.Unix() {
		return false, false
	}
	return last != 0 && now.Sub(slot) < lateBy, true
}

// Report is what the periodic message says. It has numbers only, no customer by name: the message stays in a chat.
type Report struct {
	Version                                  string
	CPU, Mem, Disk                           float64
	Uptime                                   int64
	XrayUp                                   bool
	Online                                   int // on this server
	Clients, Active, Ending, Ended, Depleted int
	Up, Down                                 int64
	Orders                                   int
	Nodes, NodesDown                         int
	Backup                                   string
}

// Text renders the report for Telegram.
func (r Report) Text(now time.Time) string {
	core := "🟢 روشن"
	if !r.XrayUp {
		core = "🔴 خاموش"
	}
	l := []string{
		"📋 <b>گزارش پنل</b> · " + now.Format("2006-01-02 15:04"),
		"",
		fmt.Sprintf("🖥 پردازنده %.0f٪ · حافظه %.0f٪ · دیسک %.0f٪", r.CPU, r.Mem, r.Disk),
		fmt.Sprintf("⏱ روشن: %d روز و %d ساعت · Xray: %s", r.Uptime/86400, r.Uptime%86400/3600, core),
		"",
		fmt.Sprintf("👥 کاربر: %d · فعال: %d · آنلاین روی این سرور: %d", r.Clients, r.Active, r.Online),
		fmt.Sprintf("⏳ تا ۳ روز دیگر تمام می‌شود: %d", r.Ending),
		fmt.Sprintf("⛔️ تمام‌شده: %d زمان · %d حجم", r.Ended, r.Depleted),
		fmt.Sprintf("📊 مصرف ثبت‌شده: ↑ %s · ↓ %s گیگابایت", gb(r.Up), gb(r.Down)),
		fmt.Sprintf("🧾 سفارش منتظر تأیید: %d", r.Orders),
	}
	if r.Nodes > 0 {
		l = append(l, fmt.Sprintf("🌍 نود: %d · قطع: %d", r.Nodes, r.NodesDown))
	}
	if r.Backup != "" {
		l = append(l, "💾 آخرین بکاپ روی سرور: "+r.Backup)
	}
	if r.Version != "" {
		l = append(l, "", "Azad "+r.Version)
	}
	return strings.Join(l, "\n") // numbers, dates and our own words only: nothing to escape
}

// SendReport sends a report to the admins now and says to how many.
func (n *Notifier) SendReport(r Report, now time.Time) int {
	if n.Admins == nil {
		return 0
	}
	n.toAdmins(r.Text(now))
	return len(n.Admins())
}
