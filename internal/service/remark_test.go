// Azad — MedyaIT · designed by Saeed

package service

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"azad/internal/store"
)

func remarkSetup(t *testing.T) (*Service, *store.Store) {
	t.Helper()
	st, err := store.Open(t.TempDir() + "/t.db")
	if err != nil {
		if strings.Contains(err.Error(), "unknown driver") {
			t.Skip("no SQLite driver linked in this build")
		}
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return &Service{St: st}, st
}

func nameOf(t *testing.T, link string) string {
	t.Helper()
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	return u.Fragment
}

func TestSubscriptionNames(t *testing.T) {
	s, st := remarkSetup(t)
	set := func(kv ...string) {
		for i := 0; i < len(kv); i += 2 {
			_ = st.SetSetting(kv[i], kv[i+1])
		}
	}
	var ids []int64
	for i, n := range []string{"Germany", "Turkey"} {
		in := store.Inbound{Remark: n, Port: 23000 + i, Protocol: "vless", Network: "tcp", Security: "none", Enable: true, Country: []string{"DE", ""}[i]}
		if err := st.SaveInbound(&in); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, in.ID)
	}
	now := time.Now().Unix()
	row := func(k int, tg int64) store.Client {
		return store.Client{ID: int64(k + 1), InboundID: ids[k], Email: []string{"reza+Shop", "reza+Shop-2"}[k], UUID: "11111111-2222-4333-8444-555555555555", SubID: "sub", Enable: true,
			Shared: true, Lead: k == 0, TotalBytes: 50 << 30, Up: 1 << 30, Down: 3 << 30, Expiry: now + 12*86400 - 60, TgUserID: tg}
	}
	names := func(tg int64, change func(*store.Client)) []string {
		cs := []store.Client{row(0, tg), row(1, tg)}
		var out []string
		for i := range cs {
			if change != nil {
				change(&cs[i])
			}
		}
		for _, l := range s.SubLines(cs, "h.example", now) {
			out = append(out, nameOf(t, l))
		}
		return out
	}
	check := func(what string, got []string, want ...string) {
		t.Helper()
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s:\n got %q\nwant %q", what, got, want)
		}
	}
	check("nothing set, bought in the bot", names(7, nil), "🇩🇪 Germany", "Turkey")
	check("nothing set, made by hand", names(0, nil), "🇩🇪 Germany-reza+Shop", "Turkey-reza+Shop-2")

	// used is the whole customer's (2 x 4 GB), the quota is one shared number, usage is said once
	set("sub_remark", "{{INBOUND}}|📊{{TRAFFIC_LEFT}}|⏳{{DAYS_LEFT}}D")
	check("the template", names(7, nil), "🇩🇪 Germany|📊42.00GB|⏳12D", "Turkey")
	set("sub_remark", "{{INBOUND}} {{EMAIL}}|{{INBOUND}}")
	check("the name needs the switch", names(7, nil), "🇩🇪 Germany", "Turkey")
	set("sub_show_id", "1")
	check("with the switch", names(7, nil), "🇩🇪 Germany reza+Shop|Germany", "Turkey reza+Shop-2|Turkey")
	set("sub_show_id", "0", "sub_remark", "{{FLAG}} {{TRAFFIC_USED}}/{{TRAFFIC_TOTAL}} {{EXPIRE_DATE}}")
	check("no limits", names(7, func(c *store.Client) { c.TotalBytes, c.Expiry = 0, 0 }), "🇩🇪 8.00GB/∞ ∞", "Turkey")

	// a config copied on its own keeps its name for good, so nothing that changes goes into it
	set("sub_remark", "{{INBOUND}}|📊{{TRAFFIC_LEFT}}")
	in, _ := st.Inbound(ids[0])
	if n := nameOf(t, s.LinkFor(in, row(0, 7), "h.example")); n != "🇩🇪 Germany" {
		t.Errorf("a single config: %q", n)
	}

	// the info line: first, once, and alone when the service has ended
	set("sub_info", "1")
	check("info", names(7, nil), "📊 42.00GB|⏳ 12 روز", "🇩🇪 Germany", "Turkey")
	check("expired", names(7, func(c *store.Client) { c.Enable, c.Expiry = false, now-5 }), "⛔️ زمان سرویس تمام شد|\u200e"+time.Unix(now-5, 0).Format("2006-01-02"))
	check("used up", names(7, func(c *store.Client) { c.Enable, c.Down = false, 30<<30 }), "🚫 حجم سرویس تمام شد|\u200e62.00GB/50.00GB")
	check("switched off", names(7, func(c *store.Client) { c.Enable = false }), offText)
	set("sub_tpl_expired", "⛔️ {{EMAIL}} | Expired: {{EXPIRE_DATE}}")
	if n := names(7, func(c *store.Client) { c.Enable, c.Expiry = false, now-5 }); len(n) != 1 || strings.Contains(n[0], "reza") || !strings.Contains(n[0], "Expired") {
		t.Errorf("the owner's text without the switch: %q", n)
	}
	// picking the info line must not leave the phone with an open connection
	if l := s.SubLines([]store.Client{row(0, 7)}, "h.example", now)[0]; !strings.HasPrefix(l, "vless://") || !strings.Contains(l, "@127.0.0.1:1?") {
		t.Errorf("info line: %s", l)
	}
	set("sub_info", "0")
	check("ended without the info line", names(7, func(c *store.Client) { c.Enable = false }))
}

func TestSubscriptionInputs(t *testing.T) {
	for v, ok := range map[string]bool{"": true, "{{INBOUND}}|{{DAYS_LEFT}}": true, "plain": true, "{{NOPE}}": false, "{{INBOUND": false, "a\nb": false,
		"{{inbound}}": false, strings.Repeat("ا", 200): true, strings.Repeat("a", 201): false, "x\u202ey": false} {
		if err := CheckTemplate(v); (err == nil) != ok {
			t.Errorf("template %q: %v", v, err)
		}
	}
	for v, want := range map[string]string{"": "", "@zagros_support": "https://t.me/zagros_support", "http://t.me/zagrosnet_support": "https://t.me/zagrosnet_support",
		"t.me/abc": "https://t.me/abc", "https://example.com/a?b=1": "https://example.com/a?b=1"} {
		if got, err := CheckSubURL(v); err != nil || got != want {
			t.Errorf("address %q: %q %v", v, got, err)
		}
	}
	for _, v := range []string{"http://example.com", "javascript:alert(1)", "https://u:p@example.com", "https://", "https://e.com/\r\nX: 1", "https://e.com/\"x", "ftp://x", "https://" + strings.Repeat("a", 300)} {
		if got, err := CheckSubURL(v); err == nil {
			t.Errorf("address %q was accepted as %q", v, got)
		}
	}
	for v, want := range map[string]string{"": "", "@ZagrosNet_bot": "ZagrosNet_bot", "+Shop": "Shop"} {
		if got, err := CheckNameSuffix(v); err != nil || got != want {
			t.Errorf("suffix %q: %q %v", v, got, err)
		}
	}
	for _, v := range []string{"a b", "a>>>b", "شاپ", strings.Repeat("a", 25), "a|b"} {
		if _, err := CheckNameSuffix(v); err == nil {
			t.Errorf("suffix %q was accepted", v)
		}
	}
}
