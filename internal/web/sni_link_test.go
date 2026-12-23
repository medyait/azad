package web

import (
	"encoding/json"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"azad/internal/geo"
	"azad/internal/store"
)

// Addresses used as the visitor. The first is checked against the embedded table so a data update that moves
// it fails here, loudly, instead of quietly changing what the tests mean.
const (
	ipMCI     = "5.208.1.1"
	ipForeign = "8.8.8.8"
)

type linkEnv struct {
	*env
	anon  *env
	mu    sync.Mutex
	sent  []string
	token string
	id    int64
}

func newLinkEnv(t *testing.T, domains ...string) *linkEnv {
	t.Helper()
	if n, ok := geo.Lookup(netip.MustParseAddr(ipMCI)); !ok || n.Operator != "همراه اول" {
		t.Fatalf("%s is no longer a Mobile Communication Company address in the table: %+v", ipMCI, n)
	}
	e := newEnv(t)
	e.login()
	// the test client reaches the server from 127.0.0.1: trust it as a proxy so X-Forwarded-For counts
	if c, b, _ := e.do("POST", "/secret/api/settings", map[string]string{"trusted_proxies": "127.0.0.1"}); c != 200 {
		t.Fatalf("settings: %d %s", c, b)
	}
	le := &linkEnv{env: e, anon: e.asUser("", "")}
	e.svc.Notify = func(chat int64, text string) { le.mu.Lock(); le.sent = append(le.sent, text); le.mu.Unlock() }
	// the server-side TLS check needs the internet; fresh verdicts keep the test off it
	for _, d := range []string{"good.example.com", "bad.example.com", "other.example.com"} {
		sc := 1
		if d == "bad.example.com" {
			sc = 0
		}
		_ = e.st.AddSNIReport(store.SNIReport{At: time.Now().Unix(), Staff: "seed", Domain: d, OK: 0, Fail: 0, ScanOK: sc, ScanNote: "seed", Foreign: true})
	}
	if len(domains) == 0 {
		domains = []string{"good.example.com", "bad.example.com"}
	}
	le.create("علی – تهران", 3, domains)
	return le
}

func (e *linkEnv) create(label string, days int, domains []string) (code int, body []byte) {
	c, b, _ := e.do("POST", "/secret/api/sni/links", map[string]any{"label": label, "days": days, "domains": domains})
	if c == 200 {
		var l struct {
			ID     int64  `json:"id"`
			URL    string `json:"url"`
			Status string `json:"status"`
		}
		_ = json.Unmarshal(b, &l)
		e.id, e.token = l.ID, l.URL[strings.LastIndex(l.URL, "/")+1:]
		if !strings.Contains(l.URL, "/t/"+e.token) || l.Status != "live" {
			e.t.Fatalf("link answer: %s", b)
		}
	}
	return c, b
}

func (e *linkEnv) visit(method, path string, body any, ip string) (int, []byte) {
	h := []string{}
	if ip != "" {
		h = append(h, "X-Forwarded-For", ip)
	}
	c, b, _ := e.anon.do(method, path, body, h...)
	return c, b
}

func res(domain string, ok, fail int, rtts ...int) map[string]any {
	return map[string]any{"domain": domain, "ok": ok, "fail": fail, "rtts": rtts}
}

func (e *linkEnv) report(ip, isp string, rs ...map[string]any) (int, []byte) {
	return e.visit("POST", "/t/"+e.token+"/report", map[string]any{"isp": isp, "results": rs}, ip)
}

func (e *linkEnv) messages() []string {
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		e.mu.Lock()
		n := len(e.sent)
		e.mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.sent...)
}

func TestSNILinkVisitorSendsResultOwnerSeesIt(t *testing.T) {
	e := newLinkEnv(t)

	// the page and its files are public, with a strict policy
	c, b, h := e.anon.do("GET", "/t/"+e.token, nil)
	if c != 200 || !strings.Contains(string(b), "تست اتصال") || !strings.Contains(h.Get("Content-Security-Policy"), "script-src 'self'") || !strings.Contains(h.Get("Content-Security-Policy"), "default-src 'none'") {
		t.Fatalf("page: %d %s csp=%q", c, b, h.Get("Content-Security-Policy"))
	}
	if strings.Contains(string(b), "<script>") || strings.Contains(string(b), " style=") || strings.Contains(string(b), " onclick") {
		t.Error("the page must not carry inline script or style")
	}
	if c, b, _ = e.anon.do("GET", "/t/"+e.token+"/a/t.js", nil); c != 200 || !strings.Contains(string(b), "X-Requested-With") {
		t.Fatalf("script: %d", c)
	}
	if c, _, _ = e.anon.do("GET", "/t/"+e.token+"/a/index.html", nil); c != 404 {
		t.Errorf("index.html must only be reachable through a link, got %d", c)
	}

	// what the link tells a visitor: the sites and a guess of their network
	var info struct {
		Label     string   `json:"label"`
		Domains   []string `json:"domains"`
		Operators []string `json:"operators"`
		Net       netGuess `json:"net"`
	}
	c, b = e.visit("GET", "/t/"+e.token+"/info", nil, ipMCI)
	mustCode(t, 200, c, b)
	_ = json.Unmarshal(b, &info)
	if info.Label != "علی – تهران" || len(info.Domains) != 2 || info.Net.Operator != "همراه اول" || info.Net.ASN != 197207 || info.Net.Foreign || len(info.Operators) < 5 {
		t.Fatalf("info: %s", b)
	}
	if strings.Contains(string(b), ipMCI) {
		t.Error("the visitor's address must not be sent back")
	}
	_, b = e.visit("GET", "/t/"+e.token+"/info", nil, ipForeign)
	_ = json.Unmarshal(b, &info)
	if !info.Net.Foreign || info.Net.Operator != "" {
		t.Errorf("a foreign address must be flagged: %s", b)
	}
	_, b = e.visit("GET", "/t/"+e.token+"/info", nil, "")
	_ = json.Unmarshal(b, &info)
	if !info.Net.Unknown || info.Net.Foreign {
		t.Errorf("a local address cannot be judged: %s", b)
	}

	// a test from an Iranian address
	before := time.Now().Unix()
	c, b = e.report(ipMCI, "", res("good.example.com", 3, 0, 120, 80, 100), res("bad.example.com", 2, 1, 30, 30))
	mustCode(t, 200, c, b)
	var out struct {
		Saved   int `json:"saved"`
		Results []struct {
			Domain string `json:"domain"`
			Usable int    `json:"usable"`
		} `json:"results"`
		Net struct {
			Operator string `json:"operator"`
			Foreign  bool   `json:"foreign"`
		} `json:"net"`
	}
	_ = json.Unmarshal(b, &out)
	if out.Saved != 2 || out.Results[0].Usable != 1 || out.Results[1].Usable != 0 || out.Net.Operator != "همراه اول" || out.Net.Foreign {
		t.Fatalf("answer: %s", b)
	}

	// stored with time, network, AS number and the link
	rs, _ := e.st.SNIReports("")
	var got []store.SNIReport
	for _, r := range rs {
		if r.LinkID == e.id {
			got = append(got, r)
		}
	}
	if len(got) != 2 {
		t.Fatalf("stored: %+v", got)
	}
	for _, r := range got {
		if r.ISP != "همراه اول" || r.ASN != 197207 || r.Foreign || r.Staff != "لینک: علی – تهران" || r.At < before || r.At > time.Now().Unix() {
			t.Errorf("row: %+v", r)
		}
	}

	// the owner sees it in the ranking and in the list of tests
	var st struct {
		Team []store.SNICandidate `json:"team"`
	}
	c, b, _ = e.do("GET", "/secret/api/sni", nil)
	mustCode(t, 200, c, b)
	_ = json.Unmarshal(b, &st)
	found := false
	for _, cd := range st.Team {
		if cd.Domain == "good.example.com" && cd.Tests == 1 && len(cd.Networks) == 1 && cd.Networks[0] == "همراه اول" && cd.Usable == 1 {
			found = true
		}
	}
	if !found {
		t.Errorf("team view: %s", b)
	}
	var runs struct{ Runs []store.SNIRun }
	c, b, _ = e.do("GET", "/secret/api/sni/runs", nil)
	mustCode(t, 200, c, b)
	_ = json.Unmarshal(b, &runs)
	if len(runs.Runs) == 0 || runs.Runs[0].ISP != "همراه اول" || runs.Runs[0].ASN != 197207 || runs.Runs[0].Sites != 2 || runs.Runs[0].OK != 5 || runs.Runs[0].Fail != 1 || runs.Runs[0].LinkID != e.id || runs.Runs[0].At < before {
		t.Fatalf("runs: %s", b)
	}

	// and gets a Telegram message with the time (Persian calendar) and the best sites
	msgs := e.messages()
	if len(msgs) != 1 {
		t.Fatalf("messages: %v", msgs)
	}
	m := msgs[0]
	if !strings.Contains(m, "علی – تهران") || !strings.Contains(m, "همراه اول (AS197207)") || !strings.Contains(m, "good.example.com") || !strings.Contains(m, "✅") ||
		!regexp.MustCompile(`زمان: 14\d\d/\d\d/\d\d \d\d:\d\d`).MatchString(m) || strings.Contains(m, "⚠️") {
		t.Errorf("message:\n%s", m)
	}
	if strings.Index(m, "good.example.com") > strings.Index(m, "bad.example.com") && strings.Contains(m, "bad.example.com") {
		t.Errorf("the usable site must be listed first:\n%s", m)
	}
}

func TestSNILinkNetworkChoiceAndVPN(t *testing.T) {
	e := newLinkEnv(t)
	last := func() store.SNIReport {
		rs, _ := e.st.SNIReports("")
		for _, r := range rs { // newest first
			if r.LinkID == e.id {
				return r
			}
		}
		t.Fatal("no row")
		return store.SNIReport{}
	}
	// the person corrects the guess
	c, b := e.report(ipMCI, "ایرانسل", res("good.example.com", 3, 0, 10))
	mustCode(t, 200, c, b)
	if r := last(); r.ISP != "ایرانسل" || r.ASN != 197207 {
		t.Errorf("chosen network: %+v", r)
	}
	// something that is not on the list is ignored, the guess stands
	c, b = e.report(ipMCI, "<script>x</script>", res("good.example.com", 3, 0, 10))
	mustCode(t, 200, c, b)
	if r := last(); r.ISP != "همراه اول" {
		t.Errorf("bad network name: %+v", r)
	}
	// a public address outside Iran: stored, flagged, never ranked, and the owner is warned
	e.mu.Lock()
	e.sent = nil
	e.mu.Unlock()
	var base store.SNICandidate
	teamOf := func() store.SNICandidate {
		rs, _ := e.st.SNIReports("")
		for _, cd := range store.Aggregate(rs, nil) {
			if cd.Domain == "good.example.com" {
				return cd
			}
		}
		return store.SNICandidate{}
	}
	base = teamOf()
	c, b = e.report(ipForeign, "همراه اول", res("good.example.com", 0, 3), res("bad.example.com", 0, 3))
	mustCode(t, 200, c, b)
	if r := last(); !r.Foreign || r.ISP != "خارج از ایران" || r.ASN != 0 {
		t.Errorf("foreign row: %+v", r)
	}
	if now := teamOf(); now.Tests != base.Tests || now.OKRate != base.OKRate {
		t.Errorf("a foreign test changed the ranking: %+v -> %+v", base, now)
	}
	if m := e.messages(); len(m) != 1 || !strings.Contains(m[0], "⚠️") || !strings.Contains(m[0], "هیچ سایتی از آن شبکه باز نشد") {
		t.Errorf("foreign message: %v", m)
	}
	var runs struct{ Runs []store.SNIRun }
	_, b, _ = e.do("GET", "/secret/api/sni/runs", nil)
	_ = json.Unmarshal(b, &runs)
	if !runs.Runs[0].Foreign {
		t.Errorf("runs must show the foreign flag: %s", b)
	}
	// a private address (a proxy that was not listed): not judged, stored as unknown, still counted
	c, b = e.report("", "", res("good.example.com", 3, 0, 10))
	mustCode(t, 200, c, b)
	if r := last(); r.Foreign || r.ISP != "نامشخص" || r.ASN != 0 {
		t.Errorf("local row: %+v", r)
	}
}

func TestSNILinkIsNarrow(t *testing.T) {
	e := newLinkEnv(t)
	// only the listed sites
	c, b := e.report(ipMCI, "", res("good.example.com", 1, 0, 5), res("other.example.com", 1, 0, 5))
	if c != 400 || !strings.Contains(string(b), "not part of the test") {
		t.Errorf("a site outside the link: %d %s", c, b)
	}
	// not an address, not a port, not the wrong shape
	for _, d := range []string{"10.0.0.1", "good.example.com:8443", "localhost"} {
		if c, b = e.report(ipMCI, "", res(d, 1, 0, 5)); c != 400 {
			t.Errorf("%s accepted: %d %s", d, c, b)
		}
	}
	if c, _ = e.report(ipMCI, ""); c != 400 {
		t.Errorf("an empty test: %d", c)
	}
	if c, b = e.report(ipMCI, "", res("good.example.com", 9, 9, 5)); c != 400 {
		t.Errorf("too many attempts: %d %s", c, b)
	}
	// the custom header is required, as everywhere else
	c, b, _ = e.anon.do("POST", "/t/"+e.token+"/report", map[string]any{"results": []any{res("good.example.com", 1, 0, 5)}}, "X-Requested-With", "")
	if c != 403 {
		t.Errorf("no header: %d %s", c, b)
	}
	// nothing was stored by any of this beyond the seeds
	rs, _ := e.st.SNIReports("")
	for _, r := range rs {
		if r.LinkID == e.id {
			t.Errorf("a refused test left a row: %+v", r)
		}
	}
	// a visitor cannot reach the owner's side
	for _, p := range []string{"/secret/api/sni/links", "/secret/api/sni/runs", "/secret/api/sni"} {
		if c, _, _ := e.anon.do("GET", p, nil); c != 401 {
			t.Errorf("%s without a session: %d", p, c)
		}
	}
	// the secret token is not in the list the owner reads back as a field of its own
	c, b, _ = e.do("GET", "/secret/api/sni/links", nil)
	mustCode(t, 200, c, b)
	if strings.Contains(string(b), `"token"`) {
		t.Errorf("token leaked as a field: %s", b)
	}
}

func TestSNILinkLifecycleAndLimits(t *testing.T) {
	e := newLinkEnv(t)
	info := func() (int, string) {
		c, b := e.visit("GET", "/t/"+e.token+"/info", nil, ipMCI)
		var j struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(b, &j)
		return c, j.Code
	}
	if c, _ := info(); c != 200 {
		t.Fatal("fresh link")
	}
	// revoke and bring back
	for _, step := range []struct {
		revoked bool
		code    int
		kind    string
	}{{true, 410, "revoked"}, {false, 200, ""}} {
		c, b, _ := e.do("POST", "/secret/api/sni/links/"+itoa(e.id)+"/revoke", map[string]bool{"revoked": step.revoked})
		mustCode(t, 200, c, b)
		if c, k := info(); c != step.code || k != step.kind {
			t.Errorf("revoked=%v: %d %q", step.revoked, c, k)
		}
	}
	if c, _, _ := e.do("POST", "/secret/api/sni/links/9999/revoke", map[string]bool{"revoked": true}); c != 404 {
		t.Errorf("unknown id: %d", c)
	}
	// expiry
	_, _ = e.st.DB.Exec("UPDATE sni_links SET expires_at=? WHERE id=?", time.Now().Add(-time.Minute).Unix(), e.id)
	if c, k := info(); c != 410 || k != "expired" {
		t.Errorf("expired: %d %q", c, k)
	}
	if c, _ := e.report(ipMCI, "", res("good.example.com", 1, 0, 5)); c != 410 {
		t.Errorf("an expired link accepted a report: %d", c)
	}
	_, _ = e.st.DB.Exec("UPDATE sni_links SET expires_at=? WHERE id=?", time.Now().Add(time.Hour).Unix(), e.id)
	// the link has a cap on tests
	_, _ = e.st.DB.Exec("UPDATE sni_links SET runs=? WHERE id=?", store.MaxSNILinkRuns, e.id)
	if c, k := info(); c != 410 || k != "full" {
		t.Errorf("full: %d %q", c, k)
	}
	_, _ = e.st.DB.Exec("UPDATE sni_links SET runs=0 WHERE id=?", e.id)

	// one address may send a few tests an hour
	ok := 0
	for i := 0; i < linkRunsPerHour+2; i++ {
		if c, _ := e.report(ipMCI, "", res("good.example.com", 1, 0, 5)); c == 200 {
			ok++
		} else if c != 429 {
			t.Fatalf("test %d: %d", i, c)
		}
	}
	if ok != linkRunsPerHour {
		t.Errorf("%d tests accepted, want %d", ok, linkRunsPerHour)
	}
	// another address is not affected
	if c, b := e.report("5.208.7.7", "", res("good.example.com", 1, 0, 5)); c != 200 {
		t.Errorf("a different address was limited: %d %s", c, b)
	}
	l, _ := e.st.SNILink(e.id)
	if l.Runs != linkRunsPerHour+1 || l.LastAt == 0 {
		t.Errorf("run counter: %+v", l)
	}

	// guessing links is limited per address, and a good link does not get through from that address either
	for i := 0; i < badTokenMax; i++ {
		if c, _ := e.visit("GET", "/t/"+strings.Repeat("x", 24)+"/info", nil, "5.208.9.9"); c != 404 {
			t.Fatalf("wrong link %d: %d", i, c)
		}
	}
	if c, _ := e.visit("GET", "/t/"+e.token+"/info", nil, "5.208.9.9"); c != 404 {
		t.Errorf("after too many wrong links: %d", c)
	}
	if c, _ := e.visit("GET", "/t/"+e.token+"/info", nil, "5.208.9.10"); c != 200 {
		t.Errorf("another address: %d", c)
	}
	// short or odd tokens never reach the database
	for _, tok := range []string{"a", "short", strings.Repeat("z", 200)} {
		if c, _ := e.visit("GET", "/t/"+tok+"/info", nil, "5.208.20.1"); c != 404 {
			t.Errorf("token %.8q: %d", tok, c)
		}
	}

	// deleting a link keeps what it collected
	rows := func() int {
		n := 0
		rs, _ := e.st.SNIReports("")
		for _, r := range rs {
			if r.LinkID == e.id {
				n++
			}
		}
		return n
	}
	before := rows()
	c, b, _ := e.do("DELETE", "/secret/api/sni/links/"+itoa(e.id), nil)
	mustCode(t, 200, c, b)
	if c, k := info(); c != 404 || k != "" {
		t.Errorf("deleted link: %d %q", c, k)
	}
	if rows() != before || before == 0 {
		t.Errorf("reports after delete: %d, before %d", rows(), before)
	}
	if c, _, _ := e.do("DELETE", "/secret/api/sni/links/"+itoa(e.id), nil); c != 404 {
		t.Errorf("second delete: %d", c)
	}
}

func TestSNILinkCreateRules(t *testing.T) {
	e := newLinkEnv(t)
	post := func(body map[string]any) (int, []byte) {
		c, b, _ := e.do("POST", "/secret/api/sni/links", body)
		return c, b
	}
	for name, body := range map[string]map[string]any{
		"no name":      {"label": "  ", "days": 3},
		"too long":     {"label": "x", "days": 31},
		"negative":     {"label": "x", "days": -1},
		"bad site":     {"label": "x", "days": 3, "domains": []string{"10.1.1.1"}},
		"site + port":  {"label": "x", "days": 3, "domains": []string{"a.example.com:8443"}},
		"too many":     {"label": "x", "days": 3, "domains": manySites(maxSNIDomains + 1)},
		"unknown site": {"label": "x", "days": 3, "domains": []string{"nodots"}},
	} {
		if c, b := post(body); c != 400 {
			t.Errorf("%s: %d %s", name, c, b)
		}
	}
	// no list: the suggested sites; a pasted URL becomes a bare name, and duplicates collapse
	c, b := post(map[string]any{"label": "با پیش‌فرض", "domains": []string{}})
	mustCode(t, 200, c, b)
	var l store.SNILink
	_ = json.Unmarshal(b, &l)
	if len(l.Domains) < 20 || l.ExpiresAt-l.CreatedAt != int64(linkDefaultDays*24*3600) {
		t.Errorf("defaults: %d sites, %ds", len(l.Domains), l.ExpiresAt-l.CreatedAt)
	}
	c, b = post(map[string]any{"label": "x", "days": 1, "domains": []string{"https://A.Example.com/x", "a.example.com", " "}})
	mustCode(t, 200, c, b)
	_ = json.Unmarshal(b, &l)
	if len(l.Domains) != 1 || l.Domains[0] != "a.example.com" {
		t.Errorf("domains: %v", l.Domains)
	}
	// a name with control characters is cleaned and cut
	c, b = post(map[string]any{"label": "a\x00b" + strings.Repeat("ی", 80), "days": 1})
	mustCode(t, 200, c, b)
	_ = json.Unmarshal(b, &l)
	if strings.ContainsRune(l.Label, 0) || len([]rune(l.Label)) != 40 {
		t.Errorf("label %q", l.Label)
	}
	// the number of links is capped
	n, _ := e.st.SNILinks()
	for i := len(n); i < store.MaxSNILinks; i++ {
		if c, b := post(map[string]any{"label": "n", "days": 1}); c != 200 {
			t.Fatalf("link %d: %d %s", i, c, b)
		}
	}
	if c, b := post(map[string]any{"label": "one too many", "days": 1}); c != 400 || !strings.Contains(string(b), "too many") {
		t.Errorf("cap: %d %s", c, b)
	}
}

func manySites(n int) []string {
	var out []string
	for i := 0; i < n; i++ {
		out = append(out, "s"+itoa(int64(i))+".example.com")
	}
	return out
}

func TestSNIStaffSeesTheirNetworkGuess(t *testing.T) {
	e := newLinkEnv(t)
	c, b, _ := e.do("GET", "/secret/api/sni", nil, "X-Forwarded-For", ipMCI)
	mustCode(t, 200, c, b)
	var v struct {
		Detected  netGuess `json:"detected"`
		Operators []string `json:"operators"`
	}
	_ = json.Unmarshal(b, &v)
	if v.Detected.Operator != "همراه اول" || len(v.Operators) < 5 {
		t.Errorf("detected: %s", b)
	}
	// a team member's own test records the AS number, and a typed network name still wins
	e.newStaff("sam", []string{"sni"}, 0)
	sam := e.asUser("sam", "staff-pass-1")
	c, b, _ = sam.do("POST", "/secret/api/sni/report", map[string]any{"isp": "Shatel home", "results": []any{res("good.example.com", 2, 1, 40, 50)}}, "X-Forwarded-For", ipMCI)
	mustCode(t, 200, c, b)
	rs, _ := e.st.SNIReports("sam")
	if len(rs) != 1 || rs[0].ISP != "Shatel home" || rs[0].ASN != 197207 || rs[0].Foreign || rs[0].LinkID != 0 {
		t.Errorf("staff row: %+v", rs)
	}
}
