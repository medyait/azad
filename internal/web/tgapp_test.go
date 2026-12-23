// Azad — MedyaIT · designed by Saeed

package web

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"azad/internal/store"
	"azad/internal/tgapp"
)

func TestMiniApp(t *testing.T) {
	e := newEnv(t)
	const tok = "123456:test-token" // same as newEnv's bot_token
	sign := func(id int64, age time.Duration) string {
		return tgapp.SignWith(tgTestKey, tok, tgapp.User{ID: id, Username: "u"}, time.Now().Add(-age))
	}
	admin, cust, other := sign(900, 0), sign(111, 0), sign(222, 0)
	call := func(init, method, path string, body any) (int, []byte, http.Header) {
		t.Helper()
		return e.do(method, "/app-test"+path, body, "X-Tg-Init", init)
	}

	// --- the page itself: Telegram's web clients embed it in an iframe
	c, b, h := e.do("GET", "/app-test/", nil)
	mustCode(t, 200, c, b)
	if h.Get("X-Frame-Options") != "" || !strings.Contains(h.Get("Content-Security-Policy"), "frame-ancestors https://web.telegram.org") {
		t.Fatalf("framing headers: xfo=%q csp=%q", h.Get("X-Frame-Options"), h.Get("Content-Security-Policy"))
	}
	if !strings.Contains(h.Get("Content-Security-Policy"), "script-src 'self'") || strings.Contains(h.Get("Content-Security-Policy"), "unsafe-eval") {
		t.Fatalf("csp: %q", h.Get("Content-Security-Policy"))
	}
	for _, p := range []string{"/app-test/static/app.js", "/app-test/static/app.css", "/app-test/vendor/preact-htm.js"} {
		if c, b, _ := e.do("GET", p, nil); c != 200 || len(b) < 100 {
			t.Fatalf("%s: %d", p, c)
		}
	}
	// the panel's own pages are not served from here, and the panel does not serve the mini app
	if c, _, _ := e.do("GET", "/app-test/api/login", nil); c == 200 {
		t.Fatal("panel login must not exist under the mini app path")
	}

	// --- who is calling
	for name, init := range map[string]string{"none": "", "garbage": "hash=1", "wrong bot": tgapp.Sign("999:other", tgapp.User{ID: 900}, time.Now())} {
		if c, _, _ := call(init, "GET", "/api/me", nil); c != 401 {
			t.Fatalf("%s must be refused, got %d", name, c)
		}
	}
	c, b, _ = call(cust, "GET", "/api/me", nil)
	mustCode(t, 200, c, b)
	var me map[string]any
	_ = json.Unmarshal(b, &me)
	if me["admin"] != false || me["id"].(float64) != 111 {
		t.Fatalf("customer: %v", me)
	}
	c, b, _ = call(admin, "GET", "/api/me", nil)
	mustCode(t, 200, c, b)
	_ = json.Unmarshal(b, &me)
	if me["admin"] != true {
		t.Fatalf("admin: %v", me)
	}

	// --- admin routes
	if c, _, _ := call(cust, "GET", "/api/admin/status", nil); c != 403 {
		t.Fatalf("a customer must not reach admin routes, got %d", c)
	}
	if c, _, _ := call(sign(900, 3*time.Hour), "GET", "/api/admin/status", nil); c != 401 {
		t.Fatalf("admin launch data older than 2 h must be refused, got %d", c)
	}
	if c, _, _ := call(sign(900, 3*time.Hour), "GET", "/api/me", nil); c != 200 {
		t.Fatalf("the same launch data still works for ordinary calls, got %d", c)
	}
	c, b, _ = call(admin, "GET", "/api/admin/status", nil)
	mustCode(t, 200, c, b)
	for _, p := range []string{"/api/admin/settings", "/api/admin/backup", "/api/admin/warp", "/api/settings", "/api/backup", "/api/xray/restart"} {
		if c, _, _ := call(admin, "GET", p, nil); c != 404 && c != 405 {
			t.Fatalf("%s must not exist in the mini app, got %d", p, c)
		}
	}

	// --- set up a sale
	e.login()
	c, b, _ = e.do("POST", "/secret/api/inbounds", map[string]any{"port": 20621, "protocol": "vless", "network": "tcp", "security": "none"})
	mustCode(t, 200, c, b)
	var inb store.Inbound
	_ = json.Unmarshal(b, &inb)
	c, b, _ = e.do("POST", "/secret/api/plans", map[string]any{"name": "30GB", "totalGb": 30, "days": 30, "price": 150000, "active": true})
	mustCode(t, 200, c, b)
	var plan store.Plan
	_ = json.Unmarshal(b, &plan)
	c, b, _ = e.do("POST", "/secret/api/plans", map[string]any{"name": "old", "totalGb": 1, "days": 1, "price": 1, "active": false})
	mustCode(t, 200, c, b)
	var hidden store.Plan
	_ = json.Unmarshal(b, &hidden)
	mine := &store.Client{InboundID: inb.ID, Email: "mine", UUID: "00000000-0000-4000-8000-000000000001", SubID: "subminemine0001", Enable: true, TgUserID: 111, TotalBytes: 1 << 30}
	theirs := &store.Client{InboundID: inb.ID, Email: "theirs", UUID: "00000000-0000-4000-8000-000000000002", SubID: "subtheirs000002", Enable: true, TgUserID: 222, TotalBytes: 1 << 30}
	for _, cl := range []*store.Client{mine, theirs} {
		if err := e.st.InsertClient(cl); err != nil {
			t.Fatal(err)
		}
	}

	// --- a customer sees only their own things
	c, b, _ = call(cust, "GET", "/api/plans", nil)
	mustCode(t, 200, c, b)
	if strings.Contains(string(b), `"old"`) || !strings.Contains(string(b), `"30GB"`) {
		t.Fatalf("only plans on sale: %s", b)
	}
	var svcs []tgService
	c, b, _ = call(cust, "GET", "/api/my", nil)
	mustCode(t, 200, c, b)
	_ = json.Unmarshal(b, &svcs)
	if len(svcs) != 1 || svcs[0].ID != mine.ID || !strings.Contains(svcs[0].SubURL, mine.SubID) || svcs[0].Used != 0 {
		t.Fatalf("customer services: %+v", svcs)
	}
	if strings.Contains(string(b), "theirs") || strings.Contains(string(b), theirs.SubID) {
		t.Fatalf("another customer's data leaked: %s", b)
	}
	c, b, _ = call(other, "GET", "/api/my", nil)
	mustCode(t, 200, c, b)
	if strings.Contains(string(b), mine.SubID) {
		t.Fatalf("customer 222 sees customer 111's link: %s", b)
	}
	id := func(n int64) string { return "/api/my/" + itoa(n) + "/qr" }
	if c, b, h := call(cust, "GET", id(mine.ID), nil); c != 200 || h.Get("Content-Type") != "image/png" || len(b) < 100 {
		t.Fatalf("own QR: %d %s", c, h.Get("Content-Type"))
	}
	if c, _, _ := call(cust, "GET", id(theirs.ID), nil); c != 404 {
		t.Fatalf("someone else's QR must be 404, got %d", c)
	}

	// --- ordering: the buyer comes from the signed data, never from the body
	c, b, _ = call(cust, "POST", "/api/order", map[string]any{"planId": plan.ID, "tgUserId": 999})
	mustCode(t, 200, c, b)
	var got struct {
		Order store.Order `json:"order"`
	}
	_ = json.Unmarshal(b, &got)
	if got.Order.TgUserID != 111 || got.Order.Status != "pending" || got.Order.Amount != 150000 || got.Order.ClientID != 0 {
		t.Fatalf("order: %+v", got.Order)
	}
	if c, _, _ := call(cust, "POST", "/api/order", map[string]any{"planId": hidden.ID}); c != 400 {
		t.Fatalf("a plan that is not for sale must be refused, got %d", c)
	}
	if c, _, _ := call(cust, "POST", "/api/order", map[string]any{"planId": plan.ID, "clientId": theirs.ID}); c != 400 {
		t.Fatalf("renewing someone else's service must be refused, got %d", c)
	}
	// a second order cancels the unpaid first one, exactly like the bot
	c, b, _ = call(cust, "POST", "/api/order", map[string]any{"planId": plan.ID, "clientId": mine.ID})
	mustCode(t, 200, c, b)
	var renew struct {
		Order store.Order `json:"order"`
	}
	_ = json.Unmarshal(b, &renew)
	first, _ := e.st.Order(got.Order.ID)
	if first.Status != "cancelled" || renew.Order.ClientID != mine.ID {
		t.Fatalf("first=%s renew=%+v", first.Status, renew.Order)
	}

	// --- admin: orders and approving a renewal clears the "already warned" memory
	e.st.MarkNotice(mine.ID, "q80", "", 123)
	if _, err := e.st.DB.Exec("UPDATE orders SET status='review' WHERE id=?", renew.Order.ID); err != nil {
		t.Fatal(err)
	}
	c, b, _ = call(admin, "GET", "/api/admin/orders", nil)
	mustCode(t, 200, c, b)
	if !strings.Contains(string(b), `"status":"review"`) {
		t.Fatalf("orders: %s", b)
	}
	if c, _, _ := call(cust, "POST", "/api/admin/orders/"+itoa(renew.Order.ID)+"/approve", map[string]any{}); c != 403 {
		t.Fatalf("a customer must not approve orders, got %d", c)
	}
	c, b, _ = call(admin, "POST", "/api/admin/orders/"+itoa(renew.Order.ID)+"/approve", map[string]any{})
	mustCode(t, 200, c, b)
	if e.st.NoticeAt(mine.ID, "q80") != 0 {
		t.Fatal("a renewed service must get its warnings again")
	}
	if c, _, _ := call(admin, "POST", "/api/admin/orders/"+itoa(renew.Order.ID)+"/approve", map[string]any{}); c != 409 {
		t.Fatalf("approving twice must be refused, got %d", c)
	}

	// --- admin creates a service and fetches its link
	c, b, _ = call(admin, "POST", "/api/admin/clients", map[string]any{"inboundId": inb.ID, "enable": true, "email": "madebyadmin", "totalBytes": 5 << 30})
	mustCode(t, 200, c, b)
	var made store.Client
	_ = json.Unmarshal(b, &made)
	c, b, _ = call(admin, "GET", "/api/admin/sub/"+itoa(made.ID), nil)
	mustCode(t, 200, c, b)
	if !strings.Contains(string(b), made.SubID) {
		t.Fatalf("sub link: %s", b)
	}

	// --- switch off
	if err := e.st.SetSetting("tg_app_enabled", "0"); err != nil {
		t.Fatal(err)
	}
	if c, _, _ := e.do("GET", "/app-test/", nil); c != 404 {
		t.Fatalf("disabled app page: %d", c)
	}
	if c, _, _ := call(admin, "GET", "/api/me", nil); c != 404 {
		t.Fatalf("disabled app api: %d", c)
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }
