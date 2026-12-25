package web

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"sort"
	"strings"
	"time"
	"unicode"

	"azad/internal/geo"
	"azad/internal/scan"
	"azad/internal/store"
	"net/http"
)

// SNI testing by the team.
//
// A Reality inbound borrows the TLS identity of a well-known site (its "dest" and SNI). Whether such a site
// is a good choice depends on the censor's network, which this server cannot see: from AWS every site looks
// fine. So the people who are inside that network run the test in their own browser: the panel page tries
// to open each site and times it, then sends the numbers here. The server adds the one thing a browser
// cannot check, whether the site is usable as a Reality target at all (TLS 1.3 with h2), and the owner
// sees everything side by side and puts the winner into an inbound.
//
// A site that opens in the tester's browser is not proof that Reality through this server works. It shows
// that the site itself is not blocked on that network and how fast it answers there. The last check is
// always a real connection from a client app.

const (
	maxSNIDomains = 40
	sniScanAge    = 6 * time.Hour
)

// normSNI turns what a person typed ("https://www.Example.com/x") into a bare host name.
func normSNI(in string) (string, error) {
	host, port, err := scan.ParseTarget(in)
	if err != nil {
		return "", err
	}
	if port != 443 {
		return "", errors.New("only port 443 can be a Reality target")
	}
	if _, e := netip.ParseAddr(host); e == nil {
		return "", errors.New("use a site name, not an IP address")
	}
	if !strings.Contains(host, ".") {
		return "", errors.New("not a site name")
	}
	return host, nil
}

func cleanISP(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if r := []rune(s); len(r) > 40 {
		s = string(r[:40])
	}
	return s
}

func median(v []int) int {
	if len(v) == 0 {
		return 0
	}
	c := append([]int(nil), v...)
	sort.Ints(c)
	return c[len(c)/2]
}

// GET /api/sni: the starting list, this person's own results and, for the owner, the whole team's.
func (s *Server) sniState(w http.ResponseWriter, r *http.Request) {
	p, _ := principalOf(r)
	dis := s.St.SNIDismissed()
	out := map[string]any{"candidates": scan.Candidates, "iranSites": scan.IranSites, "detected": s.guessNet(r), "operators": geo.Operators()}
	mine, err := s.St.SNIReports(p.Name())
	if err != nil {
		fail(w, 500, err)
		return
	}
	out["mine"] = store.Aggregate(mine, dis)
	if p.Owner {
		all, err := s.St.SNIReports("")
		if err != nil {
			fail(w, 500, err)
			return
		}
		out["team"] = store.Aggregate(all, dis)
	}
	writeJSON(w, 200, out)
}

type sniResultIn struct {
	Domain string `json:"domain"`
	OK     int    `json:"ok"`
	Fail   int    `json:"fail"`
	RTTs   []int  `json:"rtts"`
}

// POST /api/sni/report {isp, results[]}: a team member sends what their own browser measured.
func (s *Server) sniReport(w http.ResponseWriter, r *http.Request) {
	p, _ := principalOf(r)
	var in struct {
		ISP     string        `json:"isp"`
		Results []sniResultIn `json:"results"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	run := sniRun{Staff: p.Name(), ISP: cleanISP(in.ISP), Results: in.Results}
	// the network the request came from is recorded next to what the person typed; it never replaces it
	if ip, err := netip.ParseAddr(s.clientIP(r)); err == nil {
		if n, ok := geo.Lookup(ip); ok {
			run.ASN = n.ASN
		}
	}
	reps, err := s.recordSNI(r.Context(), run)
	if err != nil {
		failErr(w, err)
		return
	}
	s.St.Audit(p.Actor(), "sni.report", fmt.Sprintf("%d sites, network %q", len(reps), run.ISP))
	writeJSON(w, 200, sniAnswer(reps))
}

// sniRun is one test as received, from a team member or from a test link.
type sniRun struct {
	Staff   string
	ISP     string
	ASN     int
	Foreign bool
	LinkID  int64
	Results []sniResultIn
	Allowed map[string]bool // when set, only these sites may be reported
}

type httpError struct {
	Code int
	Err  error
}

func (e *httpError) Error() string { return e.Err.Error() }

func failErr(w http.ResponseWriter, err error) {
	var he *httpError
	if errors.As(err, &he) {
		fail(w, he.Code, he.Err)
		return
	}
	fail(w, 500, err)
}

func sniAnswer(reps []store.SNIReport) map[string]any {
	type back struct {
		Domain string `json:"domain"`
		Usable int    `json:"usable"`
		Note   string `json:"note"`
	}
	res := []back{}
	for _, r := range reps {
		res = append(res, back{r.Domain, r.ScanOK, r.ScanNote})
	}
	return map[string]any{"saved": len(reps), "results": res}
}

// recordSNI checks a test, asks this server whether each site can be a Reality target, and stores one row per
// site, all with the same time. It returns the stored rows.
func (s *Server) recordSNI(ctx context.Context, run sniRun) ([]store.SNIReport, error) {
	bad := func(err error) error { return &httpError{400, err} }
	if len(run.Results) == 0 || len(run.Results) > maxSNIDomains {
		return nil, bad(fmt.Errorf("send 1 to %d sites at a time", maxSNIDomains))
	}
	type item struct {
		domain  string
		ok, bad int
		rtt     int
	}
	var items []item
	seen := map[string]bool{}
	var hosts []string
	for _, x := range run.Results {
		d, err := normSNI(x.Domain)
		if err != nil {
			return nil, bad(fmt.Errorf("%s: %v", x.Domain, err))
		}
		if run.Allowed != nil && !run.Allowed[d] {
			return nil, bad(fmt.Errorf("%s: this site is not part of the test", d))
		}
		if seen[d] {
			continue
		}
		seen[d] = true
		if x.OK < 0 || x.Fail < 0 || x.OK+x.Fail < 1 || x.OK+x.Fail > 10 || len(x.RTTs) > 10 {
			return nil, bad(fmt.Errorf("%s: 1 to 10 attempts per site", d))
		}
		var rtts []int
		for _, v := range x.RTTs {
			if v > 0 && v <= 60000 {
				rtts = append(rtts, v)
			}
		}
		items = append(items, item{d, x.OK, x.Fail, median(rtts)})
		// an Iranian site is never a Reality target for this server, and asking it would only show our address there
		if _, _, fresh := s.St.LastScan(d, sniScanAge); !fresh && !scan.Iranian(d) {
			hosts = append(hosts, d)
		}
	}
	// What a browser cannot see: can this site serve as a Reality target (TLS 1.3 + h2)?
	verdict := map[string]scan.Result{}
	if len(hosts) > 0 && scanBusy.TryLock() {
		sc, cancel := context.WithTimeout(ctx, 40*time.Second)
		for _, res := range (&scan.Scanner{Timeout: 5 * time.Second}).Many(sc, hosts, "") {
			verdict[res.Host] = res
		}
		cancel()
		scanBusy.Unlock()
	}
	now := time.Now().Unix()
	var out []store.SNIReport
	for _, it := range items {
		rep := store.SNIReport{At: now, Staff: run.Staff, ISP: run.ISP, Domain: it.domain, OK: it.ok, Fail: it.bad, RTT: it.rtt,
			ScanOK: -1, LinkID: run.LinkID, ASN: run.ASN, Foreign: run.Foreign}
		if v, ok := verdict[it.domain]; ok {
			rep.ScanOK, rep.ScanNote = 0, strings.Join(v.Reasons, "; ")
			switch {
			case v.Feasible:
				rep.ScanOK, rep.ScanNote = 1, strings.TrimSpace(v.TLS+" "+v.ALPN)
			case v.Error != "":
				rep.ScanOK, rep.ScanNote = -1, v.Error // this server could not reach it: unknown, not "bad"
			}
		} else if okv, note, found := s.St.LastScan(it.domain, sniScanAge); found {
			rep.ScanOK, rep.ScanNote = okv, note
		}
		if _, asked := verdict[it.domain]; !asked && scan.Iranian(it.domain) {
			rep.ScanOK, rep.ScanNote = 0, "Iranian site: not checked from this server"
		}
		if err := s.St.AddSNIReport(rep); err != nil {
			return nil, err
		}
		out = append(out, rep)
	}
	return out, nil
}

// POST /api/sni/use {domain, inboundId}: the owner puts a tested site into a Reality inbound.
func (s *Server) sniUse(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Domain    string `json:"domain"`
		InboundID int64  `json:"inboundId"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	d, err := normSNI(in.Domain)
	if err != nil {
		fail(w, 400, err)
		return
	}
	inb, err := s.St.Inbound(in.InboundID)
	if err != nil {
		fail(w, 404, errors.New("inbound not found"))
		return
	}
	if inb.Security != "reality" {
		fail(w, 400, errors.New("this inbound does not use Reality"))
		return
	}
	old := inb
	inb.RealityDest, inb.RealitySNI = d+":443", d
	if err := s.St.SaveInbound(&inb); err != nil {
		fail(w, 500, err)
		return
	}
	if err := s.X.Restart(); err != nil { // Xray refused it: put the old values back
		_ = s.St.SaveInbound(&old)
		_ = s.X.Restart()
		fail(w, 500, fmt.Errorf("Xray did not accept the new target, nothing was changed: %v", err))
		return
	}
	s.St.Audit(actorOf(r), "sni.use", fmt.Sprintf("%s -> inbound %d (%s)", d, inb.ID, inb.Remark))
	writeJSON(w, 200, inb)
}

// POST /api/sni/dismiss {domain, dismissed}
func (s *Server) sniDismiss(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Domain    string `json:"domain"`
		Dismissed bool   `json:"dismissed"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	d, err := normSNI(in.Domain)
	if err != nil {
		fail(w, 400, err)
		return
	}
	s.St.SetSNIDismissed(d, in.Dismissed)
	writeJSON(w, 200, map[string]bool{"ok": true})
}
