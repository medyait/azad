package web

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"azad/internal/scan"
	"azad/internal/store"
)

// names returns the server names a customer's app shows, by inbound port.
func (e *env) names(subID string) map[float64]string {
	e.t.Helper()
	out := map[float64]string{}
	for _, l := range e.subLines(subID) {
		raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(l, "vmess://"))
		var v map[string]any
		if err != nil || json.Unmarshal(raw, &v) != nil {
			e.t.Fatalf("not a vmess link: %q", l)
		}
		out[v["port"].(float64)] = v["ps"].(string)
	}
	return out
}

func TestTheFlagInTheCustomersAppIsTheInboundsElseTheNodes(t *testing.T) {
	e := newEnv(t)
	e.login()
	n := e.makeNode("Berlin", "de", "203.0.113.7")
	here, far := e.inb("aa", 20721, 0), e.inb("bb", 20722, n.Node.ID)
	code, body, _ := e.do("POST", "/secret/api/clients", map[string]any{"inboundId": here.ID, "inboundIds": []int64{here.ID, far.ID}, "email": "ali", "enable": true})
	mustCode(t, 200, code, body)
	var ali store.Client
	_ = json.Unmarshal(body, &ali)

	set := func(i store.Inbound, body map[string]any) int {
		full := map[string]any{"remark": i.Remark, "port": i.Port, "protocol": i.Protocol, "network": i.Network, "security": i.Security, "path": i.Path}
		for k, v := range body {
			full[k] = v
		}
		c, _, _ := e.do("PUT", fmt.Sprintf("/secret/api/inbounds/%d", i.ID), full)
		return c
	}
	check := func(what, a, b string) {
		t.Helper()
		if got := e.names(ali.SubID); got[20721] != a || got[20722] != b {
			t.Fatalf("%s: %q / %q, want %q / %q", what, got[20721], got[20722], a, b)
		}
	}
	check("no country yet", "aa-ali", "🇩🇪 Berlin-bb-ali-2")

	if c := set(here, map[string]any{"country": " nl "}); c != 200 {
		t.Fatalf("set: %d", c)
	}
	if c := set(far, map[string]any{"country": "FI"}); c != 200 {
		t.Fatalf("set: %d", c)
	}
	check("own country", "🇳🇱 aa-ali", "🇫🇮 Berlin-bb-ali-2")

	// a body that does not mention the country (an older page, a script) keeps it
	if c := set(here, nil); c != 200 {
		t.Fatalf("plain edit: %d", c)
	}
	check("kept", "🇳🇱 aa-ali", "🇫🇮 Berlin-bb-ali-2")

	for _, bad := range []string{"D", "DEU", "D1", "<b", "ال", "🇩🇪"} {
		if c := set(here, map[string]any{"country": bad}); c != 400 {
			t.Fatalf("%q was accepted: %d", bad, c)
		}
	}
	check("refused values change nothing", "🇳🇱 aa-ali", "🇫🇮 Berlin-bb-ali-2")

	set(here, map[string]any{"country": ""})
	set(far, map[string]any{"country": ""})
	check("removed", "aa-ali", "🇩🇪 Berlin-bb-ali-2")
}

func TestAnIranianSiteNeverLeadsTheSNIReport(t *testing.T) {
	msg := sniLinkMessage(store.SNILink{Label: "x"}, sniRun{ISP: "MCI"}, []store.SNIReport{
		{Domain: "tapsi.ir", OK: 3, RTT: 20, ScanOK: 1},
		{Domain: "digikala.com", OK: 3, RTT: 25, ScanOK: 1},
		{Domain: "www.nvidia.com", OK: 2, Fail: 1, RTT: 300, ScanOK: 0},
	}, 1800000000)
	n, ta := strings.Index(msg, "www.nvidia.com"), strings.Index(msg, "tapsi.ir")
	if n < 0 || ta < 0 || n > ta {
		t.Fatalf("an Iranian site ranks above a foreign one:\n%s", msg)
	}
	if strings.Count(msg, "سایت ایرانی") != 2 {
		t.Fatalf("Iranian sites are not marked:\n%s", msg)
	}
}

func TestThePageGetsTheIranianSitesApartFromTheSuggestions(t *testing.T) {
	e := newEnv(t)
	e.login()
	for _, path := range []string{"/secret/api/sni", "/secret/api/sni/links"} {
		code, body, _ := e.do("GET", path, nil)
		mustCode(t, 200, code, body)
		var v struct {
			Candidates []string `json:"candidates"`
			IranSites  []string `json:"iranSites"`
		}
		if err := json.Unmarshal(body, &v); err != nil || len(v.IranSites) != len(scan.IranSites) {
			t.Fatalf("%s: %v %s", path, err, body)
		}
		for _, c := range v.Candidates {
			if scan.Iranian(c) {
				t.Fatalf("%s suggests %s", path, c)
			}
		}
	}
}

func TestATeamTestNeverMakesTheServerContactAnIranianSite(t *testing.T) {
	e := newEnv(t)
	e.login()
	code, body, _ := e.do("POST", "/secret/api/sni/report", map[string]any{"isp": "MCI", "results": []map[string]any{{"domain": "tapsi.ir", "ok": 3, "fail": 0, "rtts": []int{20, 21, 22}}}})
	mustCode(t, 200, code, body)
	// a scan would leave a resolver or handshake message here
	if !strings.Contains(string(body), "not checked from this server") || !strings.Contains(string(body), `"usable":0`) {
		t.Fatalf("%s", body)
	}
}
