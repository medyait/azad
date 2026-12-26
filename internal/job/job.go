// Azad — MedyaIT · designed by Saeed

// Package job: periodic usage flush, quota/expiry enforcement, watchdog and backups.
package job

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"time"

	"azad/internal/adblock"
	"azad/internal/bot"
	"azad/internal/live"
	"azad/internal/notify"
	"azad/internal/service"
	"azad/internal/store"
	"azad/internal/xray"
)

func Run(ctx context.Context, st *store.Store, svc *service.Service, xm *xray.Manager, b *bot.Bot, tr *live.Tracker, nt *notify.Notifier, dir, version string) {
	tick := time.NewTicker(15 * time.Second)
	bak := time.NewTicker(24 * time.Hour)
	adb := time.NewTicker(30 * time.Minute)
	defer tick.Stop()
	defer bak.Stop()
	defer adb.Stop()
	warned := false
	started := time.Now()
	var syncTry syncState
	seen := watch{mon: notify.Monitor{N: nt}}
	for {
		select {
		case <-ctx.Done():
			tr.Flush(st)
			return
		case <-tick.C:
			tr.Flush(st) // traffic is sampled every few seconds by the tracker and written here in batches
			enforce(st, svc)
			svc.PurgeTrials(time.Now())
			nt.Scan(time.Now())
			watchNodes(st, nt, started, time.Now())
			seen.tick(st, xm, tr, nt, dir, version, time.Now())
			xm.TrimLog()
			if xm.Running() && xm.Dirty() {
				reconcile(xm, nt, &syncTry)
			}
			if !xm.Running() {
				nt.Admin("xray-down", "Xray کار نمی‌کرد و دوباره راه‌اندازی می‌شود.", time.Now())
				if err := xm.Restart(); err != nil {
					if !warned {
						log.Printf("watchdog: xray is not running and could not be started: %v", err)
						nt.Admin("xray-failed", "Xray بالا نیامد: "+err.Error(), time.Now())
						warned = true
					}
				} else {
					warned = false
				}
			}
		case <-bak.C:
			backup(st, b, svc, nt, dir)
		case <-adb.C:
			if adblock.AutoDue(st, time.Now()) {
				go autoUpdateAdblock(st, xm) // downloads and restarts Xray; must not hold up the 15-second loop
			}
		}
	}
}

const (
	nodeQuiet = 60  // seconds without a word after which a node counts as gone (it reports every 10)
	nodeGrace = 180 // seconds after a panel start in which a silent node is not judged yet
)

// watchNodes tells the admins when a node stays unreachable or without its core, and when it is back. One
// message per outage: what is known about it is kept in the database, so a panel restart does not repeat it.
func watchNodes(st *store.Store, nt *notify.Notifier, started, now time.Time) {
	ns, err := st.NodeList()
	if err != nil {
		return
	}
	t := now.Unix()
	grace := int64(notify.NodeGrace(st) / time.Second)
	for _, n := range ns {
		if !n.Enable || n.LastSeen == 0 { // switched off on purpose, or never installed
			if n.DownSince != 0 {
				st.SetNodeDown(n.ID, 0, false)
			}
			continue
		}
		offline := t-n.LastSeen > nodeQuiet
		// Right after a panel start every node looks silent: give them time to come back first.
		if offline && now.Sub(started) < nodeGrace*time.Second {
			continue
		}
		if !offline && (n.Running || n.Inbounds == 0) {
			if n.DownTold {
				nt.Admin(fmt.Sprintf("node-up-%d", n.ID), "نود «"+n.Name+"» دوباره سالم است.", now)
			}
			if n.DownSince != 0 {
				st.SetNodeDown(n.ID, 0, false)
			}
			continue
		}
		since := n.DownSince
		if since == 0 {
			since = t
			if offline {
				since = n.LastSeen
			}
		}
		told := n.DownTold
		if !told && t-since >= grace {
			what := "با پنل در ارتباط نیست"
			if !offline {
				what = "وصل است ولی Xray روی آن کار نمی‌کند"
			}
			nt.Admin(fmt.Sprintf("node-down-%d", n.ID), fmt.Sprintf("نود «%s» %s (%d دقیقه).", n.Name, what, (t-since)/60), now)
			told = true
		}
		if since != n.DownSince || told != n.DownTold {
			st.SetNodeDown(n.ID, since, told)
		}
	}
}

// syncState paces the retries of a restart the database is waiting for.
type syncState struct {
	next  time.Time
	wait  time.Duration
	asked bool // an admin was told about the current failure
}

// reconcile retries a restart that failed earlier, so a change that is saved in the database but never
// reached the running core does not stay that way until someone notices. Retries back off (15 s up to 10
// min) and the admins hear about it once per streak of failures, because a config that cannot be built
// will keep failing until a person fixes it.
func reconcile(xm *xray.Manager, nt *notify.Notifier, ss *syncState) {
	now := time.Now()
	if now.Before(ss.next) {
		return
	}
	err := xm.Restart()
	if err == nil {
		log.Printf("watchdog: the pending Xray restart succeeded; the core matches the database again")
		*ss = syncState{}
		return
	}
	if ss.wait == 0 {
		ss.wait = 15 * time.Second
	} else if ss.wait < 10*time.Minute {
		ss.wait *= 2
	}
	ss.next = now.Add(ss.wait)
	if !ss.asked {
		log.Printf("watchdog: Xray still runs an old configuration, restart failed: %v", err)
		nt.Admin("xray-sync", "تغییر ذخیره شده ولی روی Xray اعمال نشد: "+err.Error(), now)
		ss.asked = true
	}
}

// autoUpdateAdblock refreshes the ad list. RunRecorded stores the outcome and schedules the next try
// (a week after a success, a day after a failure).
func autoUpdateAdblock(st *store.Store, xm *xray.Manager) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	res, err := adblock.New(xm).RunRecorded(ctx, st, adblock.SourceOf(st))
	switch {
	case errors.Is(err, adblock.ErrBusy):
	case err != nil:
		log.Printf("adblock: automatic update failed: %v", err)
	default:
		log.Printf("adblock: updated from %s (%d ad entries)", res.Source, res.Ads)
	}
}

func enforce(st *store.Store, svc *service.Service) {
	cs, err := st.Clients("enable=1")
	if err != nil {
		return
	}
	now := time.Now().Unix()
	for _, c := range cs {
		if xray.Eligible(c, now) {
			continue
		}
		off, err := svc.DisableClient(c)
		if err != nil {
			log.Printf("disable client %d: %v", c.ID, err)
		}
		if !off {
			continue
		}
		if c.TgUserID != 0 && svc.Notify != nil && (!c.Shared || c.Lead) {
			msg := "⚠️ حجم یا زمان سرویس شما به پایان رسید. برای ادامه از منوی «سرویس‌های من» تمدید کنید."
			if c.Trial {
				msg = "🧪 اکانت تست شما تمام شد. اگر راضی بودید، از منو «خرید سرویس جدید» را بزنید: /menu"
			}
			svc.Notify(c.TgUserID, msg)
		}
	}
}

func backup(st *store.Store, b *bot.Bot, svc *service.Service, nt *notify.Notifier, dir string) {
	bd := filepath.Join(dir, "backups")
	path := filepath.Join(bd, fmt.Sprintf("azad-%s.db.gz", time.Now().Format("20060102-150405")))
	if err := st.BackupFile(path, ""); err != nil {
		log.Printf("auto backup: %v", err)
		nt.Admin("backup-failed", "بک‌آپ خودکار ناموفق بود: "+err.Error(), time.Now())
		return
	}
	// A backup that cannot be restored is worse than none, because nobody looks for another one.
	if _, err := store.CheckBackup(path, ""); err != nil {
		log.Printf("auto backup %s is not usable: %v", path, err)
		nt.Admin("backup-unusable", "بک‌آپ خودکار ساخته شد ولی قابل استفاده نیست: "+err.Error(), time.Now())
		_ = os.Remove(path) // do not let it push a good older backup out of the newest 7
		return
	}
	// keep the newest 7
	files, _ := filepath.Glob(filepath.Join(bd, "azad-*.db.gz"))
	sort.Strings(files)
	for len(files) > 7 {
		_ = os.Remove(files[0])
		files = files[1:]
	}
	st.DropStaleOrders(time.Now().AddDate(0, 0, -30).Unix())
	if st.Setting("backup_to_bot") != "1" {
		return
	}
	// What leaves the server is sealed. Without a password nothing is sent: a chat history is not a safe place for
	// every customer's credentials.
	pass := st.Setting("backup_pass")
	if pass == "" {
		nt.Admin("backup-nopass", "بک‌آپ به تلگرام ارسال نشد، چون رمز بک‌آپ تنظیم نشده. از پنل ← تنظیمات ← ربات یک رمز بگذارید. نسخهٔ محلی روی سرور ساخته شده است.", time.Now())
		return
	}
	sealed := filepath.Join(bd, fmt.Sprintf("azad-%s.azb", time.Now().Format("20060102-150405")))
	defer os.Remove(sealed)
	if err := st.BackupFile(sealed, pass); err != nil {
		log.Printf("sealed backup: %v", err)
		nt.Admin("backup-failed", "بک‌آپ رمزدار برای تلگرام ساخته نشد: "+err.Error(), time.Now())
		return
	}
	for _, a := range svc.AdminIDs() {
		if err := b.SendFile(a, sealed, "azad backup "+time.Now().Format("2006-01-02")); err != nil {
			log.Printf("send backup: %v", err)
		}
	}
}
