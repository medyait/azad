// Azad — medyait · designed by Saeed

// Package notify tells people what is about to happen to their service, once.
//
// Customers get a warning before a service expires or runs out of traffic, and a note when an extra
// device was blocked. Admins get an alert when something on the server needs a human. Every message
// is remembered in the store so a panel restart never repeats it.
package notify

import (
	"fmt"
	"html"
	"strconv"
	"strings"
	"sync"
	"time"

	"azad/internal/store"
)

const (
	day = 86400
	// blockedEvery is the shortest gap between two "extra device blocked" notes to the same person.
	blockedEvery = 3600
	// adminEvery is the shortest gap between two identical alerts to the admins.
	adminEvery = 3600
)

// Sender delivers HTML text to a Telegram chat. SendRenew additionally attaches a "renew" button for the
// given client; it may be nil, in which case Send is used.
type Sender struct {
	Send      func(chat int64, text string)
	SendRenew func(chat int64, text string, clientID int64)
}

// Store is the part of the database the notifier uses (a fake stands in for it in tests).
type Store interface {
	Setting(key string) string
	Clients(where string, args ...any) ([]store.Client, error)
	NoticeSent(clientID int64, kind, stamp string) bool
	NoticeAt(clientID int64, kind string) int64
	MarkNotice(clientID int64, kind, stamp string, now int64)
}

type Notifier struct {
	St     Store
	Out    Sender
	Admins func() []int64

	mu sync.Mutex
}

// enabled reports whether a notification kind is switched on. Everything is on unless set to "0".
func (n *Notifier) enabled(key string) bool { return n.St.Setting(key) != "0" }

func (n *Notifier) tell(chat int64, text string, renewClient int64) {
	if renewClient != 0 && n.Out.SendRenew != nil {
		n.Out.SendRenew(chat, text, renewClient)
		return
	}
	if n.Out.Send != nil {
		n.Out.Send(chat, text)
	}
}

func gb(b int64) string { return strconv.FormatFloat(float64(b)/(1<<30), 'f', 2, 64) }

// Scan looks at every active customer service and sends the warnings that are due.
func (n *Notifier) Scan(now time.Time) {
	n.mu.Lock()
	defer n.mu.Unlock()
	cs, err := n.St.Clients("enable=1 AND tg_user_id<>0")
	if err != nil {
		return
	}
	t := now.Unix()
	for _, c := range cs {
		if n.enabled("notify_expiry") && c.Expiry > 0 {
			left := c.Expiry - t
			stamp := strconv.FormatInt(c.Expiry, 10)
			switch {
			case left <= 0:
			case left <= day:
				if !n.St.NoticeSent(c.ID, "exp1", stamp) {
					// "3 days left" is moot once "1 day left" goes out
					n.St.MarkNotice(c.ID, "exp3", stamp, t)
					n.St.MarkNotice(c.ID, "exp1", stamp, t)
					n.tell(c.TgUserID, fmt.Sprintf("⏰ کمتر از <b>۲۴ ساعت</b> تا پایان سرویس شما مانده است (%s).\nبرای اینکه قطع نشوید همین حالا تمدید کنید.",
						time.Unix(c.Expiry, 0).Format("2006-01-02 15:04")), c.ID)
				}
			case left <= 3*day:
				if !n.St.NoticeSent(c.ID, "exp3", stamp) {
					n.St.MarkNotice(c.ID, "exp3", stamp, t)
					n.tell(c.TgUserID, fmt.Sprintf("⏰ حدود <b>%d روز</b> تا پایان سرویس شما مانده است (%s).\nبرای تمدید از دکمه‌ی زیر استفاده کنید.",
						(left+day-1)/day, time.Unix(c.Expiry, 0).Format("2006-01-02")), c.ID)
				}
			}
		}
		if n.enabled("notify_quota") && c.TotalBytes > 0 {
			used := c.Up + c.Down
			if used < c.TotalBytes && used*100 >= c.TotalBytes*80 && !n.St.NoticeSent(c.ID, "q80", "") {
				n.St.MarkNotice(c.ID, "q80", "", t)
				n.tell(c.TgUserID, fmt.Sprintf("📊 بیش از <b>۸۰٪</b> حجم سرویس شما مصرف شده است.\nمصرف: %s از %s گیگابایت.",
					gb(used), gb(c.TotalBytes)), c.ID)
			}
		}
	}
}

// Blocked is called when the device limiter refused an extra device for this client.
func (n *Notifier) Blocked(email string, now time.Time) {
	if !n.enabled("notify_blocked") {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	cs, err := n.St.Clients("email=?", email)
	if err != nil || len(cs) == 0 || cs[0].TgUserID == 0 {
		return
	}
	c := cs[0]
	t := now.Unix()
	if t-n.St.NoticeAt(c.ID, "blocked") < blockedEvery {
		return
	}
	n.St.MarkNotice(c.ID, "blocked", "", t)
	n.tell(c.TgUserID, fmt.Sprintf("🚫 یک دستگاه اضافه برای سرویس شما مسدود شد.\nسرویس شما حداکثر روی <b>%d دستگاه</b> هم‌زمان کار می‌کند. دستگاه‌هایی که استفاده نمی‌کنید را قطع کنید؛ چند دقیقه بعد دستگاه جدید وصل می‌شود.", c.IPLimit), 0)
}

// Admin sends an alert to every admin. The same key is not repeated within an hour.
func (n *Notifier) Admin(key, text string, now time.Time) {
	if !n.enabled("notify_admin") || n.Admins == nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	t := now.Unix()
	if t-n.St.NoticeAt(0, "admin:"+key) < adminEvery {
		return
	}
	n.St.MarkNotice(0, "admin:"+key, "", t)
	for _, a := range n.Admins() {
		n.tell(a, "🛠 "+html.EscapeString(strings.TrimSpace(text)), 0)
	}
}
