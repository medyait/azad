package web

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"azad/internal/store"
)

type sniView struct {
	Candidates []string             `json:"candidates"`
	Mine       []store.SNICandidate `json:"mine"`
	Team       []store.SNICandidate `json:"team"`
}

func getSNI(t *testing.T, e *env) (sniView, map[string]json.RawMessage) {
	t.Helper()
	c, b, _ := e.do("GET", "/secret/api/sni", nil)
	mustCode(t, 200, c, b)
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(b, &raw)
	var v sniView
	_ = json.Unmarshal(b, &v)
	return v, raw
}

func TestSNIWorkflowStaffTestsOwnerApplies(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.newStaff("sam", []string{"sni"}, 0)
	e.newStaff("tom", []string{"sni"}, 0)
	sam, tom := e.asUser("sam", "staff-pass-1"), e.asUser("tom", "staff-pass-1")

	// The server-side check needs the internet; the test pre-seeds a fresh verdict so it never depends on it.
	_ = e.st.AddSNIReport(store.SNIReport{At: time.Now().Unix(), Staff: "seed", Domain: "good.example.com", OK: 1, ScanOK: 1, ScanNote: "TLS1.3 h2"})
	_ = e.st.AddSNIReport(store.SNIReport{At: time.Now().Unix(), Staff: "seed", Domain: "bad.example.com", OK: 1, ScanOK: 0, ScanNote: "no h2"})
	// seed rows belong to nobody who can log in; remove their effect on the views below by using "mine"/"team" checks on specific domains

	rep := func(who *env, isp string, rs ...map[string]any) (int, []byte) {
		c, b, _ := who.do("POST", "/secret/api/sni/report", map[string]any{"isp": isp, "results": rs})
		return c, b
	}
	c, b := rep(sam, "MCI\x00 ", map[string]any{"domain": "https://Good.Example.com/path", "ok": 3, "fail": 0, "rtts": []int{120, 80, 100}},
		map[string]any{"domain": "bad.example.com", "ok": 3, "fail": 0, "rtts": []int{30, 30, 30}})
	mustCode(t, 200, c, b)
	var out struct {
		Saved   int `json:"saved"`
		Results []struct {
			Domain string `json:"domain"`
			Usable int    `json:"usable"`
			Note   string `json:"note"`
		} `json:"results"`
	}
	_ = json.Unmarshal(b, &out)
	if out.Saved != 2 || out.Results[0].Domain != "good.example.com" || out.Results[0].Usable != 1 || out.Results[1].Usable != 0 {
		t.Fatalf("report answer: %s", b)
	}
	if c, b := rep(tom, "Irancell", map[string]any{"domain": "good.example.com", "ok": 2, "fail": 1, "rtts": []int{200, 220}}); c != 200 {
		t.Fatalf("tom: %d %s", c, b)
	}

	// each tester sees only their own results; the owner sees both together
	mine, raw := getSNI(t, sam)
	if _, has := raw["team"]; has {
		t.Error("a tester received the team view")
	}
	var samGood *store.SNICandidate
	for i := range mine.Mine {
		if mine.Mine[i].Domain == "good.example.com" {
			samGood = &mine.Mine[i]
		}
	}
	if samGood == nil || samGood.Tests != 1 || strings.Join(samGood.Testers, ",") != "sam" || samGood.OKRate != 1 || samGood.MedianRTT != 100 {
		t.Errorf("sam's own view: %+v", samGood)
	}
	if len(mine.Candidates) == 0 {
		t.Error("the starting list is missing")
	}
	team, _ := getSNI(t, e)
	var g *store.SNICandidate
	for i := range team.Team {
		if team.Team[i].Domain == "good.example.com" {
			g = &team.Team[i]
		}
	}
	if g == nil || g.Tests < 2 || !strings.Contains(strings.Join(g.Testers, ","), "sam") || !strings.Contains(strings.Join(g.Testers, ","), "tom") ||
		!strings.Contains(strings.Join(g.Networks, ","), "MCI") || !strings.Contains(strings.Join(g.Networks, ","), "Irancell") {
		t.Errorf("owner's team view: %+v", g)
	}
	for _, n := range g.Networks {
		if strings.ContainsAny(n, "\x00") {
			t.Errorf("control characters in a network name: %q", n)
		}
	}
	// the report shows up in the audit log, with the tester's name
	_, b, _ = e.do("GET", "/secret/api/audit?actor=staff:sam", nil)
	if !strings.Contains(string(b), "sni.report") {
		t.Errorf("audit: %s", b)
	}

	// testers cannot apply or dismiss
	if c := code(sam, "POST", "sni/use", map[string]any{"domain": "good.example.com", "inboundId": 1}); c != 403 {
		t.Errorf("a tester applied a target: %d", c)
	}
	if c := code(sam, "POST", "sni/dismiss", map[string]any{"domain": "good.example.com", "dismissed": true}); c != 403 {
		t.Errorf("a tester dismissed: %d", c)
	}

	// owner: dismiss then undo
	if c := code(e, "POST", "sni/dismiss", map[string]any{"domain": "bad.example.com", "dismissed": true}); c != 200 {
		t.Fatal("dismiss")
	}
	team, _ = getSNI(t, e)
	for _, x := range team.Team {
		if x.Domain == "bad.example.com" && !x.Dismissed {
			t.Error("dismissed flag missing")
		}
	}

	// owner applies the winner to a Reality inbound
	c, b, _ = e.do("POST", "/secret/api/inbounds", map[string]any{"port": 20681, "protocol": "vless", "network": "tcp", "security": "reality",
		"realityDest": "www.microsoft.com:443", "realitySni": "www.microsoft.com"})
	mustCode(t, 200, c, b)
	var rin store.Inbound
	_ = json.Unmarshal(b, &rin)
	c, b, _ = e.do("POST", "/secret/api/sni/use", map[string]any{"domain": "good.example.com", "inboundId": rin.ID})
	mustCode(t, 200, c, b)
	got, err := e.st.Inbound(rin.ID)
	if err != nil || got.RealityDest != "good.example.com:443" || got.RealitySNI != "good.example.com" {
		t.Fatalf("inbound after use: %+v %v", got, err)
	}
	if got.RealityPriv != rin.RealityPriv || got.RealityPub != rin.RealityPub {
		t.Error("applying a target must not touch the keys")
	}
	_, b, _ = e.do("GET", "/secret/api/audit", nil)
	if !strings.Contains(string(b), "sni.use") || !strings.Contains(string(b), "good.example.com") {
		t.Errorf("sni.use not logged: %s", b)
	}

	// a non-Reality inbound and an unknown inbound are refused and nothing changes
	c, b, _ = e.do("POST", "/secret/api/inbounds", map[string]any{"port": 20682, "protocol": "vless", "network": "tcp", "security": "none"})
	mustCode(t, 200, c, b)
	var plain store.Inbound
	_ = json.Unmarshal(b, &plain)
	if c := code(e, "POST", "sni/use", map[string]any{"domain": "good.example.com", "inboundId": plain.ID}); c != 400 {
		t.Errorf("non-reality inbound: %d", c)
	}
	if c := code(e, "POST", "sni/use", map[string]any{"domain": "good.example.com", "inboundId": 99999}); c != 404 {
		t.Errorf("unknown inbound: %d", c)
	}
	if c := code(e, "POST", "sni/use", map[string]any{"domain": "1.2.3.4", "inboundId": rin.ID}); c != 400 {
		t.Errorf("ip as target: %d", c)
	}
	if again, _ := e.st.Inbound(rin.ID); again.RealitySNI != "good.example.com" {
		t.Error("a refused request changed the inbound")
	}
	_ = strconv.Itoa
}

func TestSNIReportRejectsBadInput(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.newStaff("sam", []string{"sni"}, 0)
	sam := e.asUser("sam", "staff-pass-1")
	ok := map[string]any{"domain": "fine.example.com", "ok": 1, "fail": 0}
	many := []map[string]any{}
	for i := 0; i < 41; i++ {
		many = append(many, map[string]any{"domain": "s" + strconv.Itoa(i) + ".example.com", "ok": 1})
	}
	cases := map[string][]map[string]any{
		"empty":            {},
		"41 sites":         many,
		"ip address":       {{"domain": "8.8.8.8", "ok": 1}},
		"port 8443":        {{"domain": "fine.example.com:8443", "ok": 1}},
		"no dot":           {{"domain": "localhost", "ok": 1}},
		"no attempts":      {{"domain": "fine.example.com"}},
		"11 attempts":      {{"domain": "fine.example.com", "ok": 6, "fail": 5}},
		"negative":         {{"domain": "fine.example.com", "ok": -1, "fail": 3}},
		"bad one in a set": {ok, {"domain": "nope", "ok": 1}},
	}
	for name, rs := range cases {
		if c, _, _ := sam.do("POST", "/secret/api/sni/report", map[string]any{"isp": "x", "results": rs}); c != 400 {
			t.Errorf("%s: %d", name, c)
		}
	}
	if l, _ := e.st.SNIReports(""); len(l) != 0 {
		t.Errorf("a refused report left %d rows behind", len(l))
	}
}
