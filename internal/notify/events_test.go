// Azad — MedyaIT · designed by Saeed

package notify

import (
	"strings"
	"testing"
	"time"

	"azad/internal/store"
)

func joined(out *[]sent) string {
	var l []string
	for _, s := range *out {
		if s.chat == 900 {
			l = append(l, s.text)
		}
	}
	return strings.Join(l, "\n--\n")
}

func TestEventSwitches(t *testing.T) {
	n, f, out := setup()
	now := time.Unix(1700000000, 0)
	for _, s := range []struct {
		key, setting string
		on           bool // when never saved
	}{{"xray-down", "ev_xray", true}, {"xray-failed", "ev_xray", true}, {"node-down-3", "ev_node_down", true}, {"node-up-3", "ev_node_up", true},
		{"out-down", "ev_out_down", false}, {"out-up", "ev_out_up", false}, {"cpu-high", "ev_cpu", true}, {"mem-high", "ev_mem", false}, {"backup-failed", "notify_admin", true}} {
		try := func(v string) bool {
			f.settings, f.at, *out = map[string]string{}, map[string]int64{}, nil
			if v != "" {
				f.settings[s.setting] = v
			}
			n.Admin(s.key, "x", now)
			return len(*out) > 0
		}
		if try("") != s.on || !try("1") || try("0") {
			t.Errorf("%s: default %v on %v off %v", s.key, try(""), try("1"), try("0"))
		}
	}
	// an owner who had switched the alerts off before this version hears nothing new
	f.settings = map[string]string{"notify_admin": "0"}
	for k, v := range Current(f) {
		if strings.HasPrefix(k, "ev_") && v != "0" || k == "report_every" && v != "off" {
			t.Errorf("%s=%s although admin alerts are off", k, v)
		}
	}
	for k, vs := range map[string][]string{"cpu_pct": {"9", "101", "x", "-1", "1e9"}, "node_down_min": {"0", "61"}, "report_hour": {"24", "-1"}, "report_every": {"monthly", "* * * * *"}} {
		for _, v := range vs {
			if got, err := Check(k, v); err == nil {
				t.Errorf("%s=%q was accepted as %q", k, v, got)
			}
		}
	}
}

func TestLoad(t *testing.T) {
	n, _, out := setup()
	m := Monitor{N: n}
	now := time.Unix(1700000000, 0)
	step := func(cpu float64, times int) {
		for i := 0; i < times; i++ {
			now = now.Add(15 * time.Second)
			m.System(cpu, 10, now)
		}
	}
	step(95, 3)
	step(20, 1)
	step(95, 3)
	if len(*out) != 0 {
		t.Fatalf("a short peak was reported: %v", joined(out))
	}
	step(95, 1000) // four hours
	if c := strings.Count(joined(out), "پردازنده"); c != 1 {
		t.Errorf("one long episode is one message, got %d", c)
	}
	step(20, 10)
	step(95, 4)
	if c := strings.Count(joined(out), "پردازنده"); c != 2 {
		t.Errorf("the next episode is a new message, got %d", c)
	}
}

func TestOutbound(t *testing.T) {
	n, f, out := setup()
	f.settings["ev_out_down"], f.settings["ev_out_up"] = "1", "1"
	m := Monitor{N: n}
	now := time.Unix(1700000000, 0)
	step := func(up, down int64, times int) {
		for i := 0; i < times; i++ {
			now = now.Add(15 * time.Second)
			m.Outbound(up, down, now)
		}
	}
	step(0, 0, 500)       // nobody uses it
	step(30, 0, 8)        // an idle tunnel's keepalives
	step(5000, 90000, 20) // in use
	step(5000, 0, 3)      // a short gap
	step(100, 40, 1)      //
	if s := joined(out); s != "" {
		t.Fatalf("a working way out was reported: %s", s)
	}
	step(450, 0, 200) // handshakes without an answer
	if s := joined(out); strings.Count(s, "جواب نمی‌دهد") != 1 {
		t.Errorf("down must be said once: %q", s)
	}
	step(450, 92, 5)
	if s := joined(out); strings.Count(s, "دوباره کار می‌کند") != 1 {
		t.Errorf("up must be said once: %q", s)
	}
}

func TestHeavyUser(t *testing.T) {
	n, f, out := setup()
	f.settings["ev_traffic"], f.settings["traffic_gb"] = "1", "10"
	m := Monitor{N: n}
	now := time.Date(2026, 1, 5, 10, 0, 0, 0, time.Local)
	const g = int64(1) << 30
	see := func(a, b int64) {
		now = now.Add(time.Minute)
		m.Traffic([]store.Client{{ID: 1, Email: "reza", SubID: "s", Shared: true, Lead: true, Down: a}, {ID: 2, Email: "reza-2", SubID: "s", Shared: true, Down: b}, {ID: 3, Email: "ali", SubID: "t", Down: 3 * g}}, now)
	}
	see(100*g, 50*g) // what was used before the panel started does not count
	see(104*g, 55*g)
	if len(*out) != 0 {
		t.Fatalf("9 GB of 10: %s", joined(out))
	}
	see(106*g, 55*g)
	see(120*g, 90*g)
	if s := joined(out); strings.Count(s, "مصرف بالا") != 1 || !strings.Contains(s, "<b>reza</b>") {
		t.Errorf("one message a day, for the customer as a whole: %q", s)
	}
	now = now.AddDate(0, 0, 1)
	see(121*g, 90*g)
	see(5*g, 0) // renewed: usage starts at zero
	see(9*g, 0)
	if s := joined(out); strings.Count(s, "مصرف بالا") != 1 {
		t.Errorf("a new day and a reset start over: %q", s)
	}
	see(20*g, 0)
	if s := joined(out); strings.Count(s, "مصرف بالا") != 2 {
		t.Errorf("the second day: %q", s)
	}
}

func TestLogins(t *testing.T) {
	n, _, out := setup()
	now := time.Unix(1700000000, 0)
	n.Login(true, false, "boss<b>", "203.0.113.9", now)
	if s := joined(out); !strings.Contains(s, "boss&lt;b&gt;") || !strings.Contains(s, "203.0.113.9") {
		t.Fatalf("a login: %q", s)
	}
	*out = nil
	for i := 0; i < 500; i++ { // a flood of guesses
		n.Login(false, false, "", "203.0.113.9", now.Add(time.Duration(i)*time.Second))
	}
	if s := joined(out); strings.Count(s, "ناموفق به پنل") != 1 {
		t.Errorf("500 guesses in 8 minutes made %d messages", strings.Count(s, "ناموفق به پنل"))
	}
	n.Login(false, false, "", "203.0.113.9", now.Add(11*time.Minute))
	if s := joined(out); !strings.Contains(s, "500") {
		t.Errorf("the next message must say how many there were: %q", s)
	}
	*out = nil
	n.Login(false, true, "boss", "203.0.113.9", now.Add(11*time.Minute+time.Second))
	if s := joined(out); !strings.Contains(s, "رمز پنل درست وارد شد") {
		t.Errorf("a known password with a wrong code cannot wait: %q", s)
	}
}

func TestReportTimes(t *testing.T) {
	at := func(d, h, m int) time.Time { return time.Date(2026, 1, d, h, m, 0, 0, time.UTC) } // 3 January 2026 is a Saturday
	for _, c := range []struct {
		every string
		hour  int
		now   time.Time
		want  time.Time
	}{{"daily", 0, at(6, 0, 0), at(6, 0, 0)}, {"daily", 9, at(6, 8, 59), at(5, 9, 0)}, {"daily", 9, at(6, 9, 1), at(6, 9, 0)}, {"hourly", 0, at(6, 13, 40), at(6, 13, 0)},
		{"12h", 9, at(6, 8, 0), at(5, 21, 0)}, {"12h", 9, at(6, 21, 0), at(6, 21, 0)}, {"weekly", 9, at(6, 12, 0), at(3, 9, 0)}, {"weekly", 9, at(10, 9, 0), at(10, 9, 0)}, {"off", 0, at(6, 0, 0), time.Time{}}} {
		if got := Slot(c.every, c.hour, c.now); !got.Equal(c.want) {
			t.Errorf("%s at %d, now %v: %v, want %v", c.every, c.hour, c.now, got, c.want)
		}
	}
	f := newFake()
	f.settings["report_hour"] = "9"
	if send, handled := ReportDue(f, 0, at(5, 9, 10)); send || !handled {
		t.Errorf("right after an installation: send %v handled %v", send, handled)
	}
	last, sends := int64(0), 0
	for now := at(5, 12, 0); now.Before(at(8, 12, 0)); now = now.Add(15 * time.Second) {
		send, handled := ReportDue(f, last, now)
		if handled {
			last = now.Unix()
		}
		if send {
			sends++
		}
	}
	if sends != 3 {
		t.Errorf("three days, %d reports (a new installation must not send at once, and none twice)", sends)
	}
	if send, handled := ReportDue(f, last, at(12, 15, 0)); send || !handled {
		t.Errorf("a panel that was off at the time skips that report: send %v handled %v", send, handled)
	}
}
