// Azad — MedyaIT · designed by Saeed

package web

import (
	"encoding/json"
	"strconv"
	"testing"

	"azad/internal/store"
)

func TestParseAgent(t *testing.T) {
	cases := []struct{ ua, app, os string }{
		{"v2rayNG/1.8.29", "v2rayNG", "Android"},
		{"Hiddify/2.0.5 (android)", "Hiddify", "Android"},
		{"Hiddify/2.0.5 (ios)", "Hiddify", "iOS"},
		{"Streisand/1.5 CFNetwork/1485 Darwin/23.1.0", "Streisand", "iOS"},
		{"Shadowrocket/2070 CFNetwork/1485 Darwin/23.1.0", "Shadowrocket", "iOS"},
		{"v2rayN/6.42", "v2rayN", "Windows"},
		{"Mozilla/5.0 (Windows NT 10.0)", "Mozilla", "Windows"},
		{"", "", ""},
	}
	for _, c := range cases {
		app, os := ParseAgent(c.ua)
		if app != c.app || os != c.os {
			t.Errorf("%q: got (%q,%q) want (%q,%q)", c.ua, app, os, c.app, c.os)
		}
	}
}

func TestMatchAgentByIPAndV6Prefix(t *testing.T) {
	as := []store.SubAgent{{IP: "5.5.5.5", UA: "newest", Seen: 3}, {IP: "2001:db8:1:2::9", UA: "v6", Seen: 2}, {IP: "5.5.5.5", UA: "old", Seen: 1}}
	if a, ok := matchAgent(as, "5.5.5.5"); !ok || a.UA != "newest" {
		t.Fatalf("exact IP: %+v %v", a, ok)
	}
	if a, ok := matchAgent(as, "2001:db8:1:2:aaaa::1"); !ok || a.UA != "v6" {
		t.Fatalf("same /64 must match: %+v %v", a, ok)
	}
	if _, ok := matchAgent(as, "9.9.9.9"); ok {
		t.Fatal("unknown IP must not match")
	}
}

func TestClientDeviceLimit(t *testing.T) {
	e := newEnv(t)
	e.login()
	c, b, _ := e.do("POST", "/secret/api/inbounds", map[string]any{"port": 20511, "protocol": "vless", "network": "tcp", "security": "none"})
	mustCode(t, 200, c, b)
	var inb store.Inbound
	_ = json.Unmarshal(b, &inb)

	for _, bad := range []string{"x", "-1", "101"} {
		if c, _, _ := e.do("POST", "/secret/api/settings", map[string]string{"default_ip_limit": bad}); c != 400 {
			t.Fatalf("default_ip_limit %q must be refused, got %d", bad, c)
		}
	}
	c, b, _ = e.do("POST", "/secret/api/settings", map[string]string{"default_ip_limit": "2"})
	mustCode(t, 200, c, b)

	mk := func(body map[string]any) (int, store.Client) {
		t.Helper()
		body["inboundId"] = inb.ID
		c, b, _ := e.do("POST", "/secret/api/clients", body)
		var cl store.Client
		_ = json.Unmarshal(b, &cl)
		return c, cl
	}
	if c, cl := mk(map[string]any{"email": "d-default"}); c != 200 || cl.IPLimit != 2 {
		t.Fatalf("no ipLimit in the request must use the default 2: %d %+v", c, cl)
	}
	if c, cl := mk(map[string]any{"email": "d-zero", "ipLimit": 0}); c != 200 || cl.IPLimit != 0 {
		t.Fatalf("an explicit 0 means unlimited: %d %+v", c, cl)
	}
	c, five := mk(map[string]any{"email": "d-five", "ipLimit": 5})
	if c != 200 || five.IPLimit != 5 {
		t.Fatalf("explicit limit: %d %+v", c, five)
	}
	for _, bad := range []int{-1, 101} {
		if c, _ := mk(map[string]any{"email": "d-bad", "ipLimit": bad}); c != 400 {
			t.Fatalf("limit %d must be refused, got %d", bad, c)
		}
	}
	id := strconv.FormatInt(five.ID, 10)
	// an edit that does not mention ipLimit keeps it; one that does changes it
	c, b, _ = e.do("PUT", "/secret/api/clients/"+id, map[string]any{"enable": true, "note": "n"})
	mustCode(t, 200, c, b)
	if got, _ := e.st.Client(five.ID); got.IPLimit != 5 || got.Note != "n" {
		t.Fatalf("edit without ipLimit must keep it: %+v", got)
	}
	c, b, _ = e.do("PUT", "/secret/api/clients/"+id, map[string]any{"enable": true, "ipLimit": 3})
	mustCode(t, 200, c, b)
	if got, _ := e.st.Client(five.ID); got.IPLimit != 3 {
		t.Fatalf("edit must change the limit: %+v", got)
	}
	// the online list works with nobody connected
	c, b, _ = e.do("GET", "/secret/api/online", nil)
	mustCode(t, 200, c, b)
	var on struct {
		Users        []any `json:"users"`
		DefaultLimit int   `json:"defaultLimit"`
	}
	if err := json.Unmarshal(b, &on); err != nil || on.Users == nil || on.DefaultLimit != 2 {
		t.Fatalf("online payload: %s %v", b, err)
	}
}

func TestSubscriptionFetchIsRemembered(t *testing.T) {
	e := newEnv(t)
	e.login()
	c, b, _ := e.do("POST", "/secret/api/inbounds", map[string]any{"port": 20512, "protocol": "vless", "network": "tcp", "security": "none"})
	mustCode(t, 200, c, b)
	var inb store.Inbound
	_ = json.Unmarshal(b, &inb)
	c, b, _ = e.do("POST", "/secret/api/clients", map[string]any{"inboundId": inb.ID, "email": "ua@x"})
	mustCode(t, 200, c, b)
	var cl store.Client
	_ = json.Unmarshal(b, &cl)
	if c, _, _ := e.do("GET", "/sub/"+cl.SubID, nil, "Accept", "*/*", "User-Agent", "Hiddify/2.0.5 (android)"); c != 200 {
		t.Fatalf("subscription: %d", c)
	}
	as, err := e.st.SubAgents(cl.SubID)
	if err != nil || len(as) != 1 || as[0].UA != "Hiddify/2.0.5 (android)" || as[0].IP == "" {
		t.Fatalf("the app that downloaded the subscription must be remembered: %+v %v", as, err)
	}
}
