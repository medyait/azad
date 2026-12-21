// Azad — medyait · designed by Saeed

// Package job: periodic usage flush, quota/expiry enforcement, watchdog and backups.
package job

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"time"

	"azad/internal/bot"
	"azad/internal/live"
	"azad/internal/service"
	"azad/internal/store"
	"azad/internal/xray"
)

func Run(ctx context.Context, st *store.Store, svc *service.Service, xm *xray.Manager, b *bot.Bot, tr *live.Tracker, dir string) {
	tick := time.NewTicker(15 * time.Second)
	bak := time.NewTicker(24 * time.Hour)
	defer tick.Stop()
	defer bak.Stop()
	warned := false
	for {
		select {
		case <-ctx.Done():
			tr.Flush(st)
			return
		case <-tick.C:
			tr.Flush(st) // traffic is sampled every few seconds by the tracker and written here in batches
			enforce(st, svc)
			if !xm.Running() {
				if err := xm.Restart(); err != nil {
					if !warned {
						log.Printf("watchdog: xray is not running and could not be started: %v", err)
						warned = true
					}
				} else {
					warned = false
				}
			}
		case <-bak.C:
			backup(st, b, svc, dir)
		}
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
		if err := svc.DisableClient(c); err != nil {
			log.Printf("disable %s: %v", c.Email, err)
			continue
		}
		if c.TgUserID != 0 && svc.Notify != nil {
			svc.Notify(c.TgUserID, "⚠️ حجم یا زمان سرویس شما به پایان رسید. برای ادامه از منوی «سرویس‌های من» تمدید کنید.")
		}
	}
}

func backup(st *store.Store, b *bot.Bot, svc *service.Service, dir string) {
	bd := filepath.Join(dir, "backups")
	path := filepath.Join(bd, fmt.Sprintf("azad-%s.db.gz", time.Now().Format("20060102-150405")))
	if err := st.BackupFile(path); err != nil {
		log.Printf("auto backup: %v", err)
		return
	}
	// keep the newest 7
	files, _ := filepath.Glob(filepath.Join(bd, "azad-*.db.gz"))
	sort.Strings(files)
	for len(files) > 7 {
		_ = os.Remove(files[0])
		files = files[1:]
	}
	if st.Setting("backup_to_bot") == "1" {
		for _, a := range svc.AdminIDs() {
			if err := b.SendFile(a, path, "backup "+time.Now().Format("2006-01-02")); err != nil {
				log.Printf("send backup: %v", err)
			}
		}
	}
}
