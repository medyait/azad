package web

import (
	"bytes"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"time"

	"azad/internal/geo"
	"azad/internal/scan"
	"azad/internal/store"
)

// Test links.
//
// The owner makes a link, sends it to someone inside Iran, and that person only has to open it and press one
// button. Their browser tests the sites, the result comes back here with the time, the network the person is
// on (guessed from their address) and is shown to the owner, who decides what goes into an inbound.
//
// The link is a public door, so it is narrow on purpose: it can only send results for the sites that were
// fixed when the link was made, it expires, it can be revoked, and it is rate limited per address and per link.
// Nothing a visitor sends is ever applied to an inbound.

//go:embed tui
var tuiFS embed.FS

const (
	linkMaxDays     = 30
	linkDefaultDays = 7
	linkRunsPerHour = 6  // tests one address may send per hour
	badTokenMax     = 20 // wrong links one address may try in 5 minutes
	unknownISP      = "نامشخص"
	foreignISP      = "خارج از ایران"
)

// hitWindow counts events per key inside a sliding window.
type hitWindow struct {
	mu sync.Mutex
	m  map[string][]time.Time
}

func (h *hitWindow) recent(key string, win time.Duration) []time.Time {
	if h.m == nil {
		h.m = map[string][]time.Time{}
	}
	if len(h.m) > 20000 { // an attacker with many addresses must not grow this without bound
		h.m = map[string][]time.Time{}
	}
	cut := time.Now().Add(-win)
	var keep []time.Time
	for _, t := range h.m[key] {
		if t.After(cut) {
			keep = append(keep, t)
		}
	}
	if len(keep) == 0 {
		delete(h.m, key)
	} else {
		h.m[key] = keep
	}
	return keep
}

// over reports whether key already has max events inside the window.
func (h *hitWindow) over(key string, max int, win time.Duration) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.recent(key, win)) >= max
}

func (h *hitWindow) hit(key string, win time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.recent(key, win)
	h.m[key] = append(h.m[key], time.Now())
}

// netGuess is what the sender's address says about their network.
type netGuess struct {
	Operator string `json:"operator"` // "" when it is not an Iranian address or cannot be told
	ASN      int    `json:"asn"`
	Name     string `json:"name"`
	Foreign  bool   `json:"foreign"` // a public address outside the Iranian ranges: a VPN, a proxy or a visitor abroad
	Unknown  bool   `json:"unknown"` // a private or loopback address: the panel cannot see who is really there
}

func (s *Server) guessNet(r *http.Request) netGuess {
	ip, err := netip.ParseAddr(s.clientIP(r))
	if err != nil || geo.Local(ip) {
		return netGuess{Unknown: true}
	}
	if n, ok := geo.Lookup(ip); ok {
		return netGuess{Operator: n.Operator, ASN: n.ASN, Name: n.Name}
	}
	return netGuess{Foreign: true}
}

// pubBase is the address people reach the public listener on, without a path: https://host:port
func (s *Server) pubBase(r *http.Request) string {
	const mark = "zzmark"
	u := s.absSub(r, mark)
	return strings.TrimSuffix(u, s.subPath()+"/"+mark)
}

// ---------- owner side ----------

type linkOut struct {
	store.SNILink
	URL    string `json:"url"`
	Status string `json:"status"` // live, expired, revoked, full
}

func (s *Server) linkView(r *http.Request, l store.SNILink) linkOut {
	st := "live"
	switch {
	case l.Revoked:
		st = "revoked"
	case !l.Live(time.Now()):
		st = "expired"
	case l.Runs >= store.MaxSNILinkRuns:
		st = "full"
	}
	return linkOut{SNILink: l, URL: s.pubBase(r) + "/t/" + l.Token, Status: st}
}

// GET /api/sni/links
func (s *Server) sniLinks(w http.ResponseWriter, r *http.Request) {
	ls, err := s.St.SNILinks()
	if err != nil {
		fail(w, 500, err)
		return
	}
	out := make([]linkOut, 0, len(ls))
	for _, l := range ls {
		out = append(out, s.linkView(r, l))
	}
	writeJSON(w, 200, map[string]any{"links": out, "candidates": scan.Candidates, "iranSites": scan.IranSites, "max": maxSNIDomains})
}

// POST /api/sni/links {label, days, domains[]}
func (s *Server) sniLinkCreate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Label   string   `json:"label"`
		Days    int      `json:"days"`
		Domains []string `json:"domains"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	label := cleanISP(in.Label)
	if label == "" {
		fail(w, 400, errors.New("give the link a name, e.g. who it is for"))
		return
	}
	if in.Days == 0 {
		in.Days = linkDefaultDays
	}
	if in.Days < 1 || in.Days > linkMaxDays {
		fail(w, 400, fmt.Errorf("a link lasts 1 to %d days", linkMaxDays))
		return
	}
	var doms []string
	seen := map[string]bool{}
	for _, d := range in.Domains {
		if strings.TrimSpace(d) == "" {
			continue
		}
		h, err := normSNI(d)
		if err != nil {
			fail(w, 400, fmt.Errorf("%s: %v", d, err))
			return
		}
		if !seen[h] {
			seen[h] = true
			doms = append(doms, h)
		}
	}
	if len(doms) == 0 {
		doms = append(doms, scan.Candidates...)
	}
	if len(doms) > maxSNIDomains {
		fail(w, 400, fmt.Errorf("at most %d sites per link", maxSNIDomains))
		return
	}
	l, err := s.St.AddSNILink(label, doms, time.Now().Add(time.Duration(in.Days)*24*time.Hour))
	if err != nil {
		if errors.Is(err, store.ErrTooManyLinks) {
			fail(w, 400, err)
			return
		}
		fail(w, 500, err)
		return
	}
	p, _ := principalOf(r)
	s.St.Audit(p.Actor(), "sni.link.create", fmt.Sprintf("%q, %d sites, %d days", label, len(doms), in.Days))
	writeJSON(w, 200, s.linkView(r, l))
}

// POST /api/sni/links/{id}/revoke {revoked}
func (s *Server) sniLinkRevoke(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Revoked bool `json:"revoked"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.St.SetSNILinkRevoked(pathID(r), in.Revoked); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, 404, errors.New("link not found"))
			return
		}
		fail(w, 500, err)
		return
	}
	p, _ := principalOf(r)
	s.St.Audit(p.Actor(), "sni.link.revoke", fmt.Sprintf("link %d revoked=%v", pathID(r), in.Revoked))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// DELETE /api/sni/links/{id}
func (s *Server) sniLinkDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.St.DeleteSNILink(pathID(r)); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, 404, errors.New("link not found"))
			return
		}
		fail(w, 500, err)
		return
	}
	p, _ := principalOf(r)
	s.St.Audit(p.Actor(), "sni.link.delete", fmt.Sprintf("link %d", pathID(r)))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// GET /api/sni/runs: the newest tests with their time, sender and network.
func (s *Server) sniRuns(w http.ResponseWriter, r *http.Request) {
	runs, err := s.St.SNIRuns(60)
	if err != nil {
		fail(w, 500, err)
		return
	}
	if runs == nil {
		runs = []store.SNIRun{}
	}
	writeJSON(w, 200, map[string]any{"runs": runs})
}

// ---------- the visitor's side ----------

// testerPage serves the page only for a link that was really made (an ended one still explains itself). For any other
// address the answer is the same as for an address that does not exist.
func (s *Server) testerPage(w http.ResponseWriter, r *http.Request) {
	l, ok := s.findLink(r)
	b, err := tuiFS.ReadFile("tui/index.html")
	if !ok || err != nil {
		gone(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", testerCSP)
	w.Header().Set("X-Robots-Tag", "noindex")
	_, _ = w.Write(bytes.ReplaceAll(b, []byte("/ta/"), []byte("/t/"+l.Token+"/a/")))
}

// findLink looks a link up by its token. Wrong tokens count against the address that tries them.
func (s *Server) findLink(r *http.Request) (store.SNILink, bool) {
	key := "bad:" + ipKey(s.clientIP(r))
	if s.pub.over(key, badTokenMax, 5*time.Minute) {
		return store.SNILink{}, false
	}
	l, err := s.St.SNILinkByToken(r.PathValue("token"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			s.pub.hit(key, 5*time.Minute)
		}
		return store.SNILink{}, false
	}
	return l, true
}

const testerCSP = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self' https:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// testerAsset serves the page's script and style, only under a real link.
func (s *Server) testerAsset(w http.ResponseWriter, r *http.Request) {
	f := r.PathValue("file")
	types := map[string]string{"t.js": "text/javascript; charset=utf-8", "t.css": "text/css; charset=utf-8"}
	b, err := tuiFS.ReadFile("tui/" + f)
	if _, ok := s.findLink(r); !ok || types[f] == "" || err != nil {
		gone(w, r)
		return
	}
	w.Header().Set("Content-Type", types[f])
	w.Header().Set("Content-Security-Policy", testerCSP)
	_, _ = w.Write(b)
}

func pubFail(w http.ResponseWriter, code int, kind string, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error(), "code": kind})
}

// testerLink finds the live link of a request, or answers the visitor and returns false.
func (s *Server) testerLink(w http.ResponseWriter, r *http.Request) (store.SNILink, bool) {
	l, ok := s.findLink(r)
	if !ok {
		gone(w, r)
		return store.SNILink{}, false
	}
	switch {
	case l.Revoked:
		pubFail(w, 410, "revoked", errors.New("this link was cancelled"))
	case !l.Live(time.Now()):
		pubFail(w, 410, "expired", errors.New("this link has expired"))
	case l.Runs >= store.MaxSNILinkRuns:
		pubFail(w, 410, "full", errors.New("this link has been used too many times"))
	default:
		return l, true
	}
	return store.SNILink{}, false
}

// GET /t/{token}/info
func (s *Server) testerInfo(w http.ResponseWriter, r *http.Request) {
	l, ok := s.testerLink(w, r)
	if !ok {
		return
	}
	writeJSON(w, 200, map[string]any{
		"label": l.Label, "domains": l.Domains, "expires": l.ExpiresAt,
		"net": s.guessNet(r), "operators": geo.Operators(),
	})
}

// POST /t/{token}/report {isp, results[]}
func (s *Server) testerReport(w http.ResponseWriter, r *http.Request) {
	l, ok := s.testerLink(w, r)
	if !ok {
		return
	}
	if !csrfOK(r) {
		pubFail(w, 403, "csrf", errors.New("bad request"))
		return
	}
	ip := ipKey(s.clientIP(r))
	if s.pub.over("run:"+ip, linkRunsPerHour, time.Hour) {
		pubFail(w, 429, "slow", errors.New("you already sent several tests; try again later"))
		return
	}
	var in struct {
		ISP     string        `json:"isp"`
		Results []sniResultIn `json:"results"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	g := s.guessNet(r)
	run := sniRun{Staff: "لینک: " + l.Label, LinkID: l.ID, Results: in.Results, Allowed: map[string]bool{}}
	for _, d := range l.Domains {
		run.Allowed[d] = true
	}
	switch {
	case g.Foreign:
		run.ISP, run.Foreign = foreignISP, true
	case geo.ValidOperator(in.ISP): // the person knows better than a guess: a mobile virtual operator, a shared line
		run.ISP, run.ASN = in.ISP, g.ASN
	case g.Operator != "":
		run.ISP, run.ASN = g.Operator, g.ASN
	default:
		run.ISP = unknownISP
	}
	s.pub.hit("run:"+ip, time.Hour)
	reps, err := s.recordSNI(r.Context(), run)
	if err != nil {
		failErr(w, err)
		return
	}
	at := time.Now().Unix()
	if len(reps) > 0 {
		at = reps[0].At
	}
	s.St.NoteSNILinkRun(l.ID, at)
	s.St.Audit("link:"+l.Label, "sni.link.report", fmt.Sprintf("%d sites, network %q AS%d foreign=%v", len(reps), run.ISP, run.ASN, run.Foreign))
	s.tellOwners(l, run, reps, at)
	ans := sniAnswer(reps)
	ans["net"] = map[string]any{"operator": run.ISP, "foreign": run.Foreign}
	writeJSON(w, 200, ans)
}

// tellOwners sends the owner a short summary on Telegram, so a test does not wait until the panel is opened.
func (s *Server) tellOwners(l store.SNILink, run sniRun, reps []store.SNIReport, at int64) {
	if s.Svc == nil || s.Svc.Notify == nil || len(reps) == 0 {
		return
	}
	notify := s.Svc.Notify
	ids := s.Svc.AdminIDs()
	if len(ids) == 0 {
		return
	}
	msg := sniLinkMessage(l, run, reps, at)
	go func() {
		for _, id := range ids {
			notify(id, msg)
		}
	}()
}

func sniLinkMessage(l store.SNILink, run sniRun, reps []store.SNIReport, at int64) string {
	var b strings.Builder
	fmt.Fprintf(&b, "📡 <b>گزارش جدید تست SNI</b>\nلینک: %s\nزمان: %s (وقت تهران)\n", html.EscapeString(l.Label), tehranStamp(time.Unix(at, 0)))
	net := run.ISP
	if run.ASN != 0 {
		net += fmt.Sprintf(" (AS%d)", run.ASN)
	}
	fmt.Fprintf(&b, "شبکه: %s\n", html.EscapeString(net))
	if run.Foreign {
		b.WriteString("⚠️ آدرس فرستنده ایرانی نیست (VPN یا خارج از ایران). این گزارش در رتبه‌بندی حساب نمی‌شود.\n")
	}
	type row struct {
		d        string
		rate     float64
		rtt      int
		usable   bool
		okSample int
	}
	var rows []row
	reach := 0
	for _, r := range reps {
		all := r.OK + r.Fail
		rate := 0.0
		if all > 0 {
			rate = float64(r.OK) / float64(all)
		}
		if r.OK > 0 {
			reach++
		}
		rows = append(rows, row{r.Domain, rate, r.RTT, r.ScanOK == 1, r.OK})
	}
	fmt.Fprintf(&b, "سایت‌ها: %d، بازشده: %d\n", len(reps), reach)
	sort.SliceStable(rows, func(i, j int) bool {
		x, y := rows[i], rows[j]
		// an Iranian site always opens from Iran, so it must not crowd out the sites that say something
		if xi, yi := scan.Iranian(x.d), scan.Iranian(y.d); xi != yi {
			return yi
		}
		if x.usable != y.usable {
			return x.usable
		}
		if x.rate != y.rate {
			return x.rate > y.rate
		}
		return x.rtt != 0 && (y.rtt == 0 || x.rtt < y.rtt)
	})
	n := 0
	for _, r := range rows {
		if r.okSample == 0 || n == 3 {
			continue
		}
		if n == 0 {
			b.WriteString("بهترین‌ها:\n")
		}
		n++
		tag := ""
		if r.usable {
			tag = " ✅"
		}
		if scan.Iranian(r.d) {
			tag = " ⚠️ سایت ایرانی، برای Reality روی سرور خارج مناسب نیست"
		}
		fmt.Fprintf(&b, "%d. <code>%s</code> — %d%%، %dms%s\n", n, html.EscapeString(r.d), int(r.rate*100+0.5), r.rtt, tag)
	}
	if n == 0 {
		b.WriteString("هیچ سایتی از آن شبکه باز نشد.\n")
	}
	b.WriteString("برای دیدن همه‌ی نتیجه‌ها: پنل ← تست SNI")
	return b.String()
}

// mountTester adds the visitor routes to a mux.
func (s *Server) mountTester(mux *http.ServeMux) {
	h := func(p string, f http.HandlerFunc) { mux.Handle(p, secure(f)) }
	h("GET /t/{token}", s.testerPage)
	h("GET /t/{token}/a/{file}", s.testerAsset)
	h("GET /t/{token}/info", s.testerInfo)
	h("POST /t/{token}/report", s.testerReport)
}
