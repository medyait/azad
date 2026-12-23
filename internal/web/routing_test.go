package web

import (
	"encoding/base64"
	"encoding/json"
	"net/http/cookiejar"
	"strings"
	"testing"

	"azad/internal/store"
)

// routingEnv has one inbound and one client; the helper returns the subscription path.
func routingEnv(t *testing.T) (*env, string) {
	t.Helper()
	e := newEnv(t)
	e.login()
	c, b, _ := e.do("POST", "/secret/api/inbounds", map[string]any{"remark": "r1", "port": 20443, "protocol": "vless", "network": "tcp", "security": "reality", "enable": true})
	mustCode(t, 200, c, b)
	var inb store.Inbound
	_ = json.Unmarshal(b, &inb)
	c, b, _ = e.do("POST", "/secret/api/clients", map[string]any{"inboundId": inb.ID, "email": "r@x", "note": "R", "enable": true})
	mustCode(t, 200, c, b)
	var cl store.Client
	_ = json.Unmarshal(b, &cl)
	return e, "/sub/" + cl.SubID
}

func (e *env) subHeaders(path, ua string) (int, map[string][]string, string) {
	e.t.Helper()
	c, b, h := e.do("GET", path, nil, "Accept", "*/*", "User-Agent", ua)
	return c, h, string(b)
}

func routingProfile(t *testing.T, header string) map[string]any {
	t.Helper()
	const pre = "happ://routing/onadd/"
	if !strings.HasPrefix(header, pre) {
		t.Fatalf("routing header: %.60q", header)
	}
	raw, err := base64.StdEncoding.DecodeString(header[len(pre):])
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestRoutingHeaderOffByDefaultAndOnWhenChosen(t *testing.T) {
	e, sub := routingEnv(t)
	// the subscription is public: look at it without the panel session
	e.cl.Jar, _ = cookiejar.New(nil)
	c, h, body := e.subHeaders(sub, "Happ/1.0")
	if c != 200 || h["Routing"] != nil {
		t.Fatalf("default: status %d Routing=%v (feature must be off until the owner turns it on)", c, h["Routing"])
	}
	plain, err := base64.StdEncoding.DecodeString(body)
	if err != nil || !strings.HasPrefix(string(plain), "vless://") {
		t.Fatalf("the subscription body must stay a plain base64 list of links: %v %.40q", err, plain)
	}

	e.login()
	if c, b, _ := e.do("POST", "/secret/api/settings", map[string]string{"routing_on": "1"}); c != 200 {
		t.Fatalf("save: %d %s", c, b)
	}
	e.cl.Jar, _ = cookiejar.New(nil)
	c, h, body2 := e.subHeaders(sub, "Happ/1.0")
	if c != 200 || len(h["Routing"]) != 1 {
		t.Fatalf("after turning on: status %d Routing=%v", c, h["Routing"])
	}
	if body2 != body {
		t.Error("the routing profile must not change the subscription body")
	}
	m := routingProfile(t, h["Routing"][0])
	if m["Name"] != "Azad" || len(m["DirectSites"].([]any)) == 0 || len(m["BlockSites"].([]any)) == 0 {
		t.Errorf("profile: %v", m)
	}
	if m["LastUpdated"] == "" || m["LastUpdated"] == "0" {
		t.Errorf("LastUpdated must carry the time of the change: %v", m["LastUpdated"])
	}
	// every app gets the header; the ones that do not know it ignore it (checked against vendor docs, not run)
	if _, h2, _ := e.subHeaders(sub, "v2rayNG/1.9"); len(h2["Routing"]) != 1 {
		t.Error("header is sent to all clients")
	}
	// browsers get a button to apply it by hand
	c2, page, _ := e.do("GET", sub, nil, "Accept", "text/html", "User-Agent", "Mozilla/5.0 Chrome")
	if c2 != 200 || !strings.Contains(string(page), `href="happ://routing/onadd/`) {
		t.Errorf("landing page lacks the routing button (page=%.80q)", page)
	}
}

func TestRoutingSettingsAreValidatedAndVersioned(t *testing.T) {
	e, sub := routingEnv(t)
	post := func(m map[string]string) (int, string) {
		c, b, _ := e.do("POST", "/secret/api/settings", m)
		return c, string(b)
	}
	for name, bad := range map[string]map[string]string{
		"bad domain":      {"routing_direct": "not a domain at all\nhttp://x.ir/p"},
		"bad geo address": {"routing_geoip": "http://example.com/geoip.dat"},
		"credentials":     {"routing_geosite": "https://u:p@example.com/g.dat"},
		"bad resolver":    {"routing_dns": "dns.example.com"},
	} {
		if c, b := post(bad); c != 400 {
			t.Errorf("%s accepted: %d %s", name, c, b)
		}
	}
	if c, b := post(map[string]string{"routing_on": "1", "routing_direct": "Shaparak.IR\n, example.ir", "routing_block": "ads.example.net", "routing_proxy": "domain:example.org", "routing_dns": "1.1.1.1"}); c != 200 {
		t.Fatalf("valid settings: %d %s", c, b)
	}
	c, b, _ := e.do("GET", "/secret/api/settings", nil)
	mustCode(t, 200, c, b)
	var got map[string]string
	_ = json.Unmarshal(b, &got)
	if got["routing_direct"] != "domain:shaparak.ir\ndomain:example.ir" || got["routing_ir"] != "1" || got["routing_ads"] != "1" || got["routing_malware"] != "1" {
		t.Errorf("stored/defaulted values: %v", got)
	}
	e.cl.Jar, _ = cookiejar.New(nil)
	_, h, _ := e.subHeaders(sub, "Happ/1.0")
	m := routingProfile(t, h["Routing"][0])
	ds := map[string]bool{}
	for _, v := range m["DirectSites"].([]any) {
		ds[v.(string)] = true
	}
	if !ds["geosite:ir"] || !ds["domain:shaparak.ir"] || !ds["domain:example.ir"] || m["DomesticDNSIP"] != "1.1.1.1" {
		t.Errorf("profile ignores settings: %v", m)
	}
	rev1 := m["LastUpdated"]

	// a change moves LastUpdated; saving the same values again does not
	e.login()
	post(map[string]string{"routing_direct": "domain:shaparak.ir\ndomain:example.ir"})
	e.cl.Jar, _ = cookiejar.New(nil)
	_, h, _ = e.subHeaders(sub, "Happ/1.0")
	if routingProfile(t, h["Routing"][0])["LastUpdated"] != rev1 {
		t.Error("an unchanged save must not move LastUpdated")
	}
	e.login()
	_ = e.st.SetSetting("routing_rev", "1")
	post(map[string]string{"routing_ads": "0"})
	e.cl.Jar, _ = cookiejar.New(nil)
	_, h, _ = e.subHeaders(sub, "Happ/1.0")
	m = routingProfile(t, h["Routing"][0])
	if m["LastUpdated"] == "1" {
		t.Errorf("a change must move LastUpdated: %v", m["LastUpdated"])
	}
	for _, v := range m["BlockSites"].([]any) {
		if v == "geosite:category-ads-all" {
			t.Error("ads switch off but ads are still blocked")
		}
	}

	// everything off -> nothing to say -> no header, even though the feature is on
	e.login()
	post(map[string]string{"routing_ir": "0", "routing_ads": "0", "routing_malware": "0", "routing_direct": "", "routing_proxy": "", "routing_block": ""})
	e.cl.Jar, _ = cookiejar.New(nil)
	if _, h, _ = e.subHeaders(sub, "Happ/1.0"); h["Routing"] != nil {
		t.Errorf("an empty profile must not be sent: %v", h["Routing"])
	}
}

func TestRoutingSettingsAreOwnerOnly(t *testing.T) {
	e, _ := routingEnv(t)
	e.newStaff("sam", []string{"clients"}, 0)
	sam := e.asUser("sam", "staff-pass-1")
	if c, _, _ := sam.do("POST", "/secret/api/settings", map[string]string{"routing_on": "1"}); c != 403 {
		t.Errorf("staff changed routing settings: %d", c)
	}
}
