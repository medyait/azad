// Azad — MedyaIT · designed by Saeed

package web

import (
	"encoding/base64"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

func (e *env) set(kv map[string]string) (int, string) {
	c, b, _ := e.do("POST", "/secret/api/settings", kv)
	return c, string(b)
}

// Everything the owner types for the customers' apps, and what the apps get.
func TestSubscriptionSettings(t *testing.T) {
	e := newEnv(t)
	e.login()
	code, in := e.makeInbound(map[string]any{"remark": "Germany", "port": 20791, "protocol": "vless", "network": "tcp", "security": "none", "enable": true})
	mustCode(t, 200, code, nil)
	cl := e.makeClient(in.ID, "reza-ZagrosNet")
	if _, err := e.st.DB.Exec("UPDATE clients SET note='reza', tg_user_id=555000111, email='reza+ZagrosNet_bot' WHERE id=?", cl.ID); err != nil {
		t.Fatal(err)
	}
	get := func(ua string, more ...string) (string, http.Header, int) {
		c, b, h := e.do("GET", "/sub/"+cl.SubID, nil, append([]string{"Accept", "*/*", "User-Agent", ua}, more...)...)
		if d, err := base64.StdEncoding.DecodeString(string(b)); err == nil && c == 200 {
			b = d
		}
		return string(b), h, c
	}
	un64 := func(v string) string {
		d, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(v, "base64:"))
		return string(d)
	}
	// nothing set: as before, and no trace of who the customer is
	body, h, _ := get("v2rayNG/1.9")
	if n, _ := url.PathUnescape(body); !strings.HasSuffix(n, "#Germany") || strings.Contains(n, "reza") || strings.Contains(n, "555000111") {
		t.Errorf("config name: %s", n)
	}
	if h.Get("Profile-Update-Interval") != "12" || h.Get("Profile-Title") != "" || h.Get("Announce") != "" || h.Get("Support-Url") != "" || h.Get("Hide-Settings") != "" {
		t.Errorf("headers with nothing set: %v", h)
	}
	browser := []string{"Accept", "text/html", "User-Agent", "Mozilla/5.0"}
	_, page, _ := e.do("GET", "/sub/"+cl.SubID, nil, browser...)
	if strings.Contains(string(page), "reza") || strings.Contains(string(page), "555000111") {
		t.Error("the subscription page says who the customer is")
	}

	e.sudoNow()
	msg := "سایت‌های ایرانی با این سرویس باز نمی‌شن.\n<script>alert(1)</script>"
	if c, b := e.set(map[string]string{"sub_title": "Zagros Net", "sub_support_url": "http://t.me/zagrosnet_support", "sub_page": "custom", "sub_page_url": "@zagrosnet_bot",
		"sub_announce": msg, "sub_interval": "1", "sub_encode": "0", "sub_remark": "{{INBOUND}}|📊{{TRAFFIC_LEFT}}", "happ_provider": "abc123", "happ_hide": "1", "happ_nolimit": "1"}); c != 200 {
		t.Fatalf("save: %d %s", c, b)
	}
	body, h, _ = get("Happ/3.2.1/ios")
	if !strings.HasPrefix(body, "vless://") {
		t.Errorf("without encoding the body is plain: %q", body)
	}
	if n, _ := url.PathUnescape(body); !strings.HasSuffix(n, "#Germany|📊∞") {
		t.Errorf("template: %s", n)
	}
	if un64(h.Get("Profile-Title")) != "Zagros Net" || h.Get("Support-Url") != "https://t.me/zagrosnet_support" || h.Get("Profile-Web-Page-Url") != "https://t.me/zagrosnet_bot" ||
		un64(h.Get("Announce")) != msg || h.Get("Profile-Update-Interval") != "1" || h.Get("Providerid") != "abc123" || h.Get("Hide-Settings") != "1" || h.Get("No-Limit-Enabled") != "1" {
		t.Errorf("headers: %v", h)
	}
	if _, h, _ = get("v2rayNG/1.9"); h.Get("Providerid") != "" || h.Get("Hide-Settings") != "" {
		t.Error("Happ's own headers went to another app")
	}
	_, page, _ = e.do("GET", "/sub/"+cl.SubID, nil, browser...)
	if p := string(page); !strings.Contains(p, "Zagros Net") || !strings.Contains(p, "سایت‌های ایرانی") || strings.Contains(p, "<script>alert(1)") || !strings.Contains(p, "https://t.me/zagrosnet_support") {
		t.Errorf("the page lacks the title, the message or the support button, or runs the message as code")
	}

	// one bad field saves nothing
	for k, v := range map[string]string{"sub_support_url": "javascript:alert(1)", "sub_title": strings.Repeat("a", 26), "sub_announce": strings.Repeat("a", 201), "sub_interval": "0",
		"sub_limit_rpm": "1", "sub_page": "x", "happ_provider": "a\r\nX: 1", "sub_remark": "{{SECRET}}", "tg_name_suffix": "a b", "cpu_pct": "500", "report_every": "x"} {
		if c, _ := e.set(map[string]string{k: v, "sub_info": "1"}); c != 400 {
			t.Errorf("%s=%q: %d, want 400", k, v, c)
		}
	}
	if e.st.Setting("sub_info") == "1" {
		t.Error("a refused save left another field changed")
	}

	// what customers see as a message or a button from the shop needs the password again
	if _, err := e.st.DB.Exec("UPDATE sessions SET sudo_until=0"); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"sub_support_url", "sub_page_url", "sub_announce", "happ_provider"} {
		if c, b := e.set(map[string]string{k: "https://evil.example"}); c != 403 && c != 400 || c == 403 && !strings.Contains(b, "needSudo") {
			t.Errorf("%s without a recent password: %d %s", k, c, b)
		}
		if e.st.Setting(k) == "https://evil.example" {
			t.Errorf("%s was changed", k)
		}
	}
}

func TestSubscriptionRateLimit(t *testing.T) {
	e := newEnv(t)
	e.login()
	_ = e.st.SetSetting("trusted_proxies", "127.0.0.1")
	in := e.inb("Germany", 20792, 0)
	cl := e.makeClient(in.ID, "ali")
	if c, b := e.set(map[string]string{"sub_limit_on": "1", "sub_limit_rpm": "5"}); c != 200 {
		t.Fatalf("save: %d %s", c, b)
	}
	e.cl.Jar, _ = cookiejar.New(nil)
	get := func(id, ip string) (int, http.Header) {
		c, _, h := e.do("GET", "/sub/"+id, nil, "Accept", "*/*", "User-Agent", "v2rayNG/1.9", "X-Forwarded-For", ip)
		return c, h
	}
	for i := 0; i < 5; i++ {
		if c, _ := get(cl.SubID, "198.51.100.7"); c != 200 {
			t.Fatalf("request %d: %d", i+1, c)
		}
	}
	if c, h := get(cl.SubID, "198.51.100.7"); c != 429 || h.Get("Retry-After") == "" {
		t.Errorf("the sixth: %d %v", c, h)
	}
	if c, _ := get(cl.SubID, "198.51.100.8"); c != 200 {
		t.Errorf("another address must not suffer: %d", c)
	}
	if c, _ := get("nosuchsubscription", "198.51.100.7"); c != 404 {
		t.Errorf("an unknown address must look like any other missing page: %d", c)
	}
}

func TestLoginsAreReported(t *testing.T) {
	e := newEnv(t)
	var mu sync.Mutex
	var got []string
	e.app.OnLogin = func(ok, codeWrong bool, who, ip string) {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, map[bool]string{true: "ok", false: "bad"}[ok]+map[bool]string{true: "+code"}[codeWrong]+":"+who)
	}
	seen := func(n int) string {
		eventually(t, 3*time.Second, "login events", func() bool { mu.Lock(); defer mu.Unlock(); return len(got) >= n })
		mu.Lock()
		defer mu.Unlock()
		return strings.Join(got, " ")
	}
	try := func(u, p string) {
		_, _, _ = e.do("POST", "/secret/api/login", map[string]string{"username": u, "password": p})
	}
	try("admin", "wrong-pass-1")
	seen(1)
	try("correct-horse-1", "x") // the password in the wrong box
	seen(2)
	e.login()
	if s := seen(3); s != "bad:admin bad: ok:admin" {
		t.Errorf("got %q", s)
	}
}

func TestReportButton(t *testing.T) {
	e := newEnv(t)
	n := 0
	e.app.Report = func() int { n++; return 1 }
	if c, _, _ := e.do("POST", "/secret/api/report/send", map[string]string{}); c != 401 || n != 0 {
		t.Fatalf("without a login: %d", c)
	}
	e.login()
	if c, b, _ := e.do("POST", "/secret/api/report/send", map[string]string{}); c != 200 || n != 1 {
		t.Fatalf("owner: %d %s", c, b)
	}
}
