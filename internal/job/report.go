// Azad — MedyaIT · designed by Saeed

package job

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"azad/internal/live"
	"azad/internal/notify"
	"azad/internal/store"
	"azad/internal/xray"
)

// watch feeds the event monitor with what the 15-second loop can see.
type watch struct {
	mon              notify.Monitor
	seen             bool
	warpUp, warpDown int64
}

func (w *watch) tick(st *store.Store, xm *xray.Manager, tr *live.Tracker, nt *notify.Notifier, dir, version string, now time.Time) {
	sys := tr.Snapshot().Sys
	if sys.MemTotal > 0 { // the first sample has not been taken yet otherwise
		w.mon.System(sys.CPU, percent(sys.MemUsed, sys.MemTotal), now)
	}
	w.warp(st, xm, nt, now)
	if nt.On("ev_traffic") {
		if cs, err := st.Clients(""); err == nil {
			w.mon.Traffic(cs, now)
		}
	}
	last, _ := strconv.ParseInt(st.Setting("report_last"), 10, 64)
	send, handled := notify.ReportDue(st, last, now)
	if !handled {
		return
	}
	// Stored first: a report that is sent twice is worse than one that is missed.
	if err := st.SetSetting("report_last", strconv.FormatInt(now.Unix(), 10)); err != nil || !send {
		return
	}
	go nt.SendReport(BuildReport(st, xm, tr, dir, version, now), now) // Telegram may be slow; the loop must go on
}

// warp compares what went out through the WARP outbound with what came back.
func (w *watch) warp(st *store.Store, xm *xray.Manager, nt *notify.Notifier, now time.Time) {
	if st.Setting("warp_xray_enabled") != "1" || !xm.Running() || !nt.On("ev_out_down") && !nt.On("ev_out_up") {
		w.seen = false
		w.mon.OutboundOff()
		return
	}
	up, down, err := xm.OutboundBytes("warp")
	if err != nil {
		return
	}
	if !w.seen || up < w.warpUp || down < w.warpDown { // first look, or a new core that counts from zero
		w.seen, w.warpUp, w.warpDown = true, up, down
		return
	}
	du, dd := up-w.warpUp, down-w.warpDown
	w.warpUp, w.warpDown = up, down
	w.mon.Outbound(du, dd, now)
}

func percent(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return 100 * float64(used) / float64(total)
}

// BuildReport gathers the numbers of the periodic report.
func BuildReport(st *store.Store, xm *xray.Manager, tr *live.Tracker, dir, version string, now time.Time) notify.Report {
	sys := tr.Snapshot().Sys
	r := notify.Report{Version: version, CPU: sys.CPU, Mem: percent(sys.MemUsed, sys.MemTotal), Disk: percent(sys.DiskUsed, sys.DiskTotal),
		Uptime: sys.Uptime, XrayUp: xm.Running()}
	if on, err := xm.OnlineIPs(); err == nil {
		r.Online = len(on)
	}
	t := now.Unix()
	if cs, err := st.Clients(""); err == nil {
		groups := map[string][]store.Client{}
		for _, c := range cs { // one customer with several locations counts once
			groups[c.SubID] = append(groups[c.SubID], c)
		}
		r.Clients = len(groups)
		for _, g := range groups {
			var used, total, expiry int64
			active := false
			for _, c := range g {
				used += c.Up + c.Down
				r.Up += c.Up
				r.Down += c.Down
				if !c.Shared || c.Lead {
					total += c.TotalBytes
				}
				if c.Expiry > 0 && (expiry == 0 || c.Expiry < expiry) {
					expiry = c.Expiry
				}
				active = active || xray.Eligible(c, t)
			}
			switch {
			case active:
				r.Active++
				if expiry > t && expiry-t <= 3*86400 {
					r.Ending++
				}
			case expiry > 0 && expiry <= t:
				r.Ended++
			case total > 0 && used >= total:
				r.Depleted++
			}
		}
	}
	_ = st.DB.QueryRow("SELECT count(*) FROM orders WHERE status='review'").Scan(&r.Orders)
	if ns, err := st.NodeList(); err == nil {
		for _, n := range ns {
			if !n.Enable || n.LastSeen == 0 {
				continue
			}
			r.Nodes++
			if t-n.LastSeen > nodeQuiet || !n.Running && n.Inbounds > 0 {
				r.NodesDown++
			}
		}
	}
	if files, _ := filepath.Glob(filepath.Join(dir, "backups", "azad-*.db.gz")); len(files) > 0 {
		sort.Strings(files)
		if fi, err := os.Stat(files[len(files)-1]); err == nil {
			r.Backup = fi.ModTime().Format("2006-01-02 15:04")
		}
	}
	return r
}
