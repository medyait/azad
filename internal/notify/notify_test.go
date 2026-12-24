package notify

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"azad/internal/store"
)

type fakeStore struct {
	settings map[string]string
	clients  []store.Client
	notices  map[string]string
	at       map[string]int64
}

func newFake() *fakeStore {
	return &fakeStore{settings: map[string]string{}, notices: map[string]string{}, at: map[string]int64{}}
}
func (f *fakeStore) Setting(k string) string { return f.settings[k] }
func (f *fakeStore) Clients(where string, args ...any) ([]store.Client, error) {
	if strings.HasPrefix(where, "email=") {
		var out []store.Client
		for _, c := range f.clients {
			if c.Email == args[0] {
				out = append(out, c)
			}
		}
		return out, nil
	}
	var out []store.Client
	for _, c := range f.clients {
		if c.Enable && c.TgUserID != 0 && !(c.Trial && strings.Contains(where, "trial=0")) {
			out = append(out, c)
		}
	}
	return out, nil
}
func key(id int64, kind string) string { return fmt.Sprintf("%d/%s", id, kind) }
func (f *fakeStore) NoticeSent(id int64, kind, stamp string) bool {
	v, ok := f.notices[key(id, kind)]
	return ok && v == stamp
}
func (f *fakeStore) NoticeAt(id int64, kind string) int64 { return f.at[key(id, kind)] }
func (f *fakeStore) MarkNotice(id int64, kind, stamp string, now int64) {
	f.notices[key(id, kind)], f.at[key(id, kind)] = stamp, now
}

type sent struct {
	chat  int64
	text  string
	renew int64
}

func setup() (*Notifier, *fakeStore, *[]sent) {
	f := newFake()
	var out []sent
	n := &Notifier{St: f, Admins: func() []int64 { return []int64{900, 901} }, Out: Sender{
		Send:      func(c int64, t string) { out = append(out, sent{c, t, 0}) },
		SendRenew: func(c int64, t string, id int64) { out = append(out, sent{c, t, id}) },
	}}
	return n, f, &out
}

var t0 = time.Unix(1_800_000_000, 0)

func TestThreeDayThenOneDay(t *testing.T) {
	n, f, out := setup()
	f.clients = []store.Client{{ID: 1, Enable: true, TgUserID: 500, Expiry: t0.Add(100 * time.Hour).Unix()}}
	n.Scan(t0) // 100 h left: no warning
	if len(*out) != 0 {
		t.Fatalf("got %v", *out)
	}
	n.Scan(t0.Add(40 * time.Hour)) // 60 h left
	n.Scan(t0.Add(41 * time.Hour)) // again: must not repeat
	if len(*out) != 1 || (*out)[0].renew != 1 || (*out)[0].chat != 500 || !strings.Contains((*out)[0].text, "روز") {
		t.Fatalf("3-day warning: %v", *out)
	}
	n.Scan(t0.Add(80 * time.Hour)) // 20 h left
	n.Scan(t0.Add(81 * time.Hour))
	if len(*out) != 2 || !strings.Contains((*out)[1].text, "۲۴ ساعت") {
		t.Fatalf("1-day warning: %v", *out)
	}
}

func TestOnlyOneDayWarningWhenFirstSeenLate(t *testing.T) {
	n, f, out := setup()
	f.clients = []store.Client{{ID: 1, Enable: true, TgUserID: 500, Expiry: t0.Add(10 * time.Hour).Unix()}}
	n.Scan(t0)
	n.Scan(t0.Add(time.Hour))
	if len(*out) != 1 || !strings.Contains((*out)[0].text, "۲۴ ساعت") {
		t.Fatalf("a service first seen with 10 h left gets only the 1-day warning: %v", *out)
	}
}

func TestRenewalWarnsAgain(t *testing.T) {
	n, f, out := setup()
	exp := t0.Add(48 * time.Hour).Unix()
	f.clients = []store.Client{{ID: 1, Enable: true, TgUserID: 500, Expiry: exp}}
	n.Scan(t0)
	// renewed: expiry moves 30 days on, then comes near again
	f.clients[0].Expiry = t0.Add(30 * 24 * time.Hour).Unix()
	n.Scan(t0.Add(29 * 24 * time.Hour))
	if len(*out) != 2 {
		t.Fatalf("a new expiry date must be warned about again: %v", *out)
	}
}

func TestExpiredAndUnlimitedAreSilent(t *testing.T) {
	n, f, out := setup()
	f.clients = []store.Client{
		{ID: 1, Enable: true, TgUserID: 500, Expiry: t0.Add(-time.Hour).Unix()}, // enforce() handles this one
		{ID: 2, Enable: true, TgUserID: 501, Expiry: 0},
		{ID: 3, Enable: true, TgUserID: 0, Expiry: t0.Add(time.Hour).Unix()}, // admin-made, no Telegram user
	}
	n.Scan(t0)
	if len(*out) != 0 {
		t.Fatalf("got %v", *out)
	}
}

func TestQuotaWarning(t *testing.T) {
	n, f, out := setup()
	gb := int64(1 << 30)
	f.clients = []store.Client{{ID: 1, Enable: true, TgUserID: 500, TotalBytes: 10 * gb, Up: 4 * gb, Down: 3 * gb}}
	n.Scan(t0)
	if len(*out) != 0 {
		t.Fatalf("70%% must not warn: %v", *out)
	}
	f.clients[0].Down = 4*gb + gb/2 // 8.5 of 10
	n.Scan(t0)
	n.Scan(t0.Add(time.Minute))
	if len(*out) != 1 || !strings.Contains((*out)[0].text, "۸۰٪") || !strings.Contains((*out)[0].text, "8.50") {
		t.Fatalf("80%% warning: %v", *out)
	}
	f.clients[0].Down = 7 * gb // full: enforce() sends its own message, no second warning from here
	f.clients[0].Up = 4 * gb
	n.Scan(t0.Add(2 * time.Minute))
	if len(*out) != 1 {
		t.Fatalf("used up: %v", *out)
	}
}

func TestSwitches(t *testing.T) {
	n, f, out := setup()
	f.settings["notify_expiry"], f.settings["notify_quota"] = "0", "0"
	gb := int64(1 << 30)
	f.clients = []store.Client{{ID: 1, Enable: true, TgUserID: 500, Expiry: t0.Add(time.Hour).Unix(), TotalBytes: 10 * gb, Up: 9 * gb}}
	n.Scan(t0)
	if len(*out) != 0 {
		t.Fatalf("switched off, got %v", *out)
	}
}

func TestBlockedIsRateLimited(t *testing.T) {
	n, f, out := setup()
	f.clients = []store.Client{{ID: 1, Email: "a", Enable: true, TgUserID: 500, IPLimit: 2}}
	n.Blocked("a", t0)
	n.Blocked("a", t0.Add(10*time.Minute))
	if len(*out) != 1 || !strings.Contains((*out)[0].text, "2 دستگاه") || (*out)[0].renew != 0 {
		t.Fatalf("one note in the first hour: %v", *out)
	}
	n.Blocked("a", t0.Add(61*time.Minute))
	if len(*out) != 2 {
		t.Fatalf("a new note after an hour: %v", *out)
	}
	n.Blocked("nobody", t0)
	f.clients = append(f.clients, store.Client{ID: 2, Email: "b", Enable: true, TgUserID: 0, IPLimit: 1})
	n.Blocked("b", t0) // not a Telegram customer
	if len(*out) != 2 {
		t.Fatalf("unknown or non-Telegram client must stay silent: %v", *out)
	}
	f.settings["notify_blocked"] = "0"
	n.Blocked("a", t0.Add(5*time.Hour))
	if len(*out) != 2 {
		t.Fatal("switched off")
	}
}

func TestAdminAlertsAreRateLimitedPerKey(t *testing.T) {
	n, f, out := setup()
	n.Admin("xray-down", "x <b>", t0)
	n.Admin("xray-down", "x", t0.Add(5*time.Minute))
	if len(*out) != 2 { // two admins, one alert
		t.Fatalf("want 2 messages (two admins), got %d", len(*out))
	}
	if strings.Contains((*out)[0].text, "<b>") {
		t.Fatalf("alert text must be escaped: %q", (*out)[0].text)
	}
	n.Admin("backup-failed", "y", t0.Add(5*time.Minute))
	if len(*out) != 4 {
		t.Fatalf("another key is independent: %d", len(*out))
	}
	n.Admin("xray-down", "x", t0.Add(2*time.Hour))
	if len(*out) != 6 {
		t.Fatalf("the same alert again after an hour: %d", len(*out))
	}
	f.settings["notify_admin"] = "0"
	n.Admin("other", "z", t0.Add(9*time.Hour))
	if len(*out) != 6 {
		t.Fatal("switched off")
	}
}

func TestChangedTellsTheCustomer(t *testing.T) {
	n, f, out := setup()
	before := store.Client{ID: 1, Email: "a@x", Enable: true, TgUserID: 500, TotalBytes: 10 << 30, Expiry: t0.Add(10 * 24 * time.Hour).Unix(), IPLimit: 2}
	after := before
	after.TotalBytes = 50 << 30
	n.Changed(before, after, false, t0)
	if len(*out) != 1 || (*out)[0].chat != 500 || !strings.Contains((*out)[0].text, "50.00") || !strings.Contains((*out)[0].text, "10.00") {
		t.Fatalf("volume change: %v", *out)
	}
	*out = nil
	after = before
	n.Changed(before, after, true, t0) // reset only
	if len(*out) != 1 || !strings.Contains((*out)[0].text, "صفر") {
		t.Fatalf("reset: %v", *out)
	}
	*out = nil
	after = before
	after.Enable, after.Expiry, after.IPLimit = false, 0, 0
	n.Changed(before, after, false, t0)
	if len(*out) != 1 {
		t.Fatalf("one message for several changes, got %v", *out)
	}
	for _, want := range []string{"غیرفعال", "بدون محدودیت زمانی", "نامحدود"} {
		if !strings.Contains((*out)[0].text, want) {
			t.Errorf("missing %q in %q", want, (*out)[0].text)
		}
	}
	// nothing the customer would notice: silence (a note edit, for example)
	*out = nil
	after = before
	after.Note = "changed"
	n.Changed(before, after, false, t0)
	if len(*out) != 0 {
		t.Fatalf("note edit must not message anyone: %v", *out)
	}
	// switched off
	f.settings["notify_changes"] = "0"
	after.TotalBytes = 1
	n.Changed(before, after, false, t0)
	if len(*out) != 0 {
		t.Fatalf("switch off: %v", *out)
	}
}

func TestChangedSkipsCustomersWithoutTelegramAndAudits(t *testing.T) {
	n, f, out := setup()
	before := store.Client{ID: 2, Email: "web@x", Enable: true}
	after := before
	after.TotalBytes = 5 << 30
	n.Changed(before, after, false, t0)
	if len(*out) != 0 {
		t.Fatalf("no telegram id, no audit: %v", *out)
	}
	f.settings["notify_audit"] = "1"
	n.Changed(before, after, false, t0)
	if len(*out) != 2 || (*out)[0].chat != 900 || !strings.Contains((*out)[0].text, "web@x") {
		t.Fatalf("audit goes to both admins: %v", *out)
	}
	*out = nil
	n.Removed(store.Client{Email: "web@x", TgUserID: 77})
	if len(*out) != 3 || (*out)[0].chat != 77 { // customer + two admins
		t.Fatalf("removed: %v", *out)
	}
}

// One customer with three locations is one customer: one warning, and the 80% mark counts the whole group.
func TestSharedQuotaWarnsOnceFromTheLeadRow(t *testing.T) {
	n, f, out := setup()
	exp := t0.Add(10 * time.Hour).Unix()
	rows := []store.Client{
		{ID: 1, Enable: true, TgUserID: 500, Expiry: exp, TotalBytes: 10 << 30, Shared: true, GroupSize: 3, Lead: true, GroupUsed: 9 << 30, Up: 3 << 30},
		{ID: 2, Enable: true, TgUserID: 500, Expiry: exp, TotalBytes: 10 << 30, Shared: true, GroupSize: 3, GroupUsed: 9 << 30, Up: 3 << 30},
		{ID: 3, Enable: true, TgUserID: 500, Expiry: exp, TotalBytes: 10 << 30, Shared: true, GroupSize: 3, GroupUsed: 9 << 30, Up: 3 << 30},
	}
	f.clients = rows
	n.Scan(t0)
	n.Scan(t0.Add(time.Minute))
	var day, quota int
	for _, m := range *out {
		switch {
		case strings.Contains(m.text, "۲۴ ساعت"):
			day++
		case strings.Contains(m.text, "۸۰٪"):
			quota++
		}
	}
	if day != 1 || quota != 1 || len(*out) != 2 {
		t.Fatalf("want one expiry and one quota message in total, got %d/%d: %v", day, quota, *out)
	}
	// each row alone is at 30%: only the group total (90%) can have raised the quota warning
}

// A test account lasts a day: a "less than 24 hours left, renew" message the moment it is made helps nobody.
func TestTestAccountsGetNoReminders(t *testing.T) {
	n, f, out := setup()
	f.clients = []store.Client{{ID: 1, Enable: true, TgUserID: 500, Trial: true, Expiry: t0.Add(10 * time.Hour).Unix(), TotalBytes: 100, Up: 90}}
	n.Scan(t0)
	if len(*out) != 0 {
		t.Fatalf("got %v", *out)
	}
}
