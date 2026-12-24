// Azad — MedyaIT · designed by Saeed

package bot

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"azad/internal/brand"
	"azad/internal/live"
	"azad/internal/service"
	"azad/internal/store"
	"azad/internal/xray"
)

type call struct {
	Method  string
	JSON    map[string]any
	Form    map[string]string
	FileLen int
}

// fakeTG is a minimal Telegram Bot API: it queues updates for getUpdates and records everything else.
type fakeTG struct {
	mu      sync.Mutex
	calls   []call
	updates []map[string]any
	nextID  int
}

func (f *fakeTG) push(u map[string]any) {
	f.mu.Lock()
	f.nextID++
	u["update_id"] = f.nextID
	f.updates = append(f.updates, u)
	f.mu.Unlock()
}

func (f *fakeTG) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/") // bot<token>/<method>
	method := parts[len(parts)-1]
	c := call{Method: method}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		_ = r.ParseMultipartForm(8 << 20)
		c.Form = map[string]string{}
		for k, v := range r.MultipartForm.Value {
			c.Form[k] = v[0]
		}
		for _, fh := range r.MultipartForm.File {
			c.FileLen += int(fh[0].Size)
		}
	} else {
		_ = json.NewDecoder(r.Body).Decode(&c.JSON)
	}
	w.Header().Set("Content-Type", "application/json")
	if method == "getUpdates" {
		f.mu.Lock()
		ups := f.updates
		f.updates = nil
		f.mu.Unlock()
		if len(ups) == 0 {
			time.Sleep(30 * time.Millisecond)
			_, _ = w.Write([]byte(`{"ok":true,"result":[]}`))
			return
		}
		b, _ := json.Marshal(ups)
		_, _ = w.Write([]byte(`{"ok":true,"result":` + string(b) + `}`))
		return
	}
	f.mu.Lock()
	f.calls = append(f.calls, c)
	f.mu.Unlock()
	switch chat, _ := c.JSON["chat_id"].(float64); {
	case method == "getChat" && chat == -1002: // a public channel
		_, _ = w.Write([]byte(`{"ok":true,"result":{"type":"channel","username":"openchannel"}}`))
	case method == "getChat":
		_, _ = w.Write([]byte(`{"ok":true,"result":{"type":"channel"}}`))
	case method == "getMe":
		_, _ = w.Write([]byte(`{"ok":true,"result":{"username":"azadbot"}}`))
	case (method == "copyMessage" || method == "sendPhoto") && chat == -1003: // a channel the bot was removed from
		_, _ = w.Write([]byte(`{"ok":false,"description":"chat not found"}`))
	default:
		_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
	}
}

func (f *fakeTG) find(method string, pred func(call) bool) *call {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.calls {
		if f.calls[i].Method == method && (pred == nil || pred(f.calls[i])) {
			c := f.calls[i]
			return &c
		}
	}
	return nil
}

func (f *fakeTG) count(method string, pred func(call) bool) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if c.Method == method && (pred == nil || pred(c)) {
			n++
		}
	}
	return n
}

func wait(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if cond() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for: %s", what)
}

func text(c call) string  { s, _ := c.JSON["text"].(string); return s }
func chatOf(c call) int64 { v, _ := c.JSON["chat_id"].(float64); return int64(v) }

func msg(from int64, extra map[string]any) map[string]any {
	m := map[string]any{"message_id": 100 + from, "from": map[string]any{"id": from, "username": "u"},
		"chat": map[string]any{"id": from, "type": "private"}}
	for k, v := range extra {
		m[k] = v
	}
	return map[string]any{"message": m}
}

func cbq(from int64, data string) map[string]any {
	return map[string]any{"callback_query": map[string]any{"id": "cb-" + data, "from": map[string]any{"id": from, "username": "u"},
		"message": map[string]any{"message_id": 1, "chat": map[string]any{"id": from, "type": "private"}}, "data": data}}
}

func TestSalesFlow(t *testing.T) {
	bin := os.Getenv("XRAY_TEST_BIN")
	if bin == "" {
		t.Skip("XRAY_TEST_BIN not set")
	}
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		if strings.Contains(err.Error(), "unknown driver") {
			t.Skip("no SQLite driver in this build")
		}
		t.Fatal(err)
	}
	defer st.Close()
	tg := &fakeTG{}
	ts := httptest.NewServer(tg)
	defer ts.Close()
	t.Setenv("AZAD_TG_API", ts.URL)
	for k, v := range map[string]string{"bot_token": "TESTTOKEN", "bot_admin_ids": "999", "bot_card_info": "CARD-6037-1234",
		"server_domain": "panel.test", "web_port": "2053"} {
		_ = st.SetSetting(k, v)
	}
	inb := store.Inbound{Remark: "in", Port: 20601, Protocol: "vless", Network: "tcp", Security: "none", Enable: true}
	_ = st.SaveInbound(&inb)
	plan := store.Plan{Name: "Gold", TotalGB: 50, Days: 30, Price: 99000, Active: true}
	_ = st.SavePlan(&plan)

	xm := xray.New(st, bin, dir)
	defer xm.Stop()
	svc := &service.Service{St: st, X: xm}
	b := New(st, svc)
	svc.Notify = b.Send
	svc.NotifyPhoto = b.SendPhoto
	_ = live.New(xm, time.Second) // compile-time proof the packages compose
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go b.Run(ctx)
	wait(t, "webhook cleanup before polling", func() bool {
		return tg.find("deleteWebhook", func(c call) bool { return c.JSON["drop_pending_updates"] == false }) != nil
	})

	// 1) /start shows the menu
	tg.push(msg(555, map[string]any{"text": "/start"}))
	wait(t, "menu", func() bool {
		return tg.find("sendMessage", func(c call) bool {
			return chatOf(c) == 555 && strings.Contains(text(c), "Azad") && strings.Contains(text(c), "خوش آمدید") &&
				strings.Contains(text(c), brand.SloganFA) && strings.Contains(text(c), brand.SloganCKB) && strings.Contains(text(c), brand.SloganEN)
		}) != nil
	})
	// 2) buy -> plan list -> order with payment instructions
	tg.push(cbq(555, "buy"))
	wait(t, "plan list", func() bool {
		return tg.find("sendMessage", func(c call) bool { return strings.Contains(text(c), "پلن مورد نظر") }) != nil
	})
	tg.push(cbq(555, "plan:1"))
	wait(t, "order + payment info", func() bool {
		return tg.find("sendMessage", func(c call) bool {
			return strings.Contains(text(c), "CARD-6037-1234") && strings.Contains(text(c), "99,000")
		}) != nil
	})
	o, err := st.Order(1)
	if err != nil || o.Status != "pending" || o.TgUserID != 555 || o.Amount != 99000 {
		t.Fatalf("order not created correctly: %+v %v", o, err)
	}
	// 3) receipt photo -> status review, forwarded to the admin with approve/reject buttons
	tg.push(msg(555, map[string]any{"photo": []any{map[string]any{"file_id": "x"}}}))
	wait(t, "receipt forwarded to admin", func() bool {
		return tg.find("copyMessage", func(c call) bool {
			if chatOf(c) != 999 {
				return false
			}
			rm, _ := json.Marshal(c.JSON["reply_markup"])
			return strings.Contains(string(rm), "ap:1") && strings.Contains(string(rm), "rj:1")
		}) != nil
	})
	if o, _ := st.Order(1); o.Status != "review" {
		t.Fatalf("order should be in review, is %q", o.Status)
	}
	// 4) a non-admin cannot approve
	tg.push(cbq(555, "ap:1"))
	wait(t, "non-admin denied", func() bool {
		return tg.find("answerCallbackQuery", func(c call) bool {
			s, _ := c.JSON["text"].(string)
			return strings.Contains(s, "دسترسی ندارید")
		}) != nil
	})
	if o, _ := st.Order(1); o.Status != "review" {
		t.Fatalf("non-admin changed the order: %q", o.Status)
	}
	// 5) admin approves -> buyer gets the link message AND a QR photo
	tg.push(cbq(999, "ap:1"))
	wait(t, "delivery message", func() bool {
		return tg.find("sendMessage", func(c call) bool {
			return chatOf(c) == 555 && strings.Contains(text(c), "آماده شد") && strings.Contains(text(c), "http://panel.test:2053/sub/")
		}) != nil
	})
	wait(t, "QR photo delivered", func() bool {
		return tg.find("sendPhoto", func(c call) bool { return c.Form["chat_id"] == "555" && c.FileLen > 500 }) != nil
	})
	cs, _ := st.Clients("tg_user_id=?", 555)
	if len(cs) != 1 || cs[0].TotalBytes != 50<<30 || !cs[0].Enable {
		t.Fatalf("client not created: %+v", cs)
	}
	// double click by the admin must not create a second service
	tg.push(cbq(999, "ap:1"))
	wait(t, "already-processed notice", func() bool {
		return tg.find("answerCallbackQuery", func(c call) bool {
			s, _ := c.JSON["text"].(string)
			return strings.Contains(s, "قبلاً بررسی")
		}) != nil
	})
	if cs, _ := st.Clients("tg_user_id=?", 555); len(cs) != 1 {
		t.Fatalf("duplicate delivery! %d clients", len(cs))
	}
	// 6) my services + QR button; another user cannot fetch someone else's QR
	tg.push(cbq(555, "my"))
	wait(t, "my services", func() bool {
		return tg.find("sendMessage", func(c call) bool {
			b, _ := json.Marshal(c.JSON["reply_markup"])
			return strings.Contains(text(c), "لینک اشتراک") && strings.Contains(string(b), "🟢 فعال") && chatOf(c) == 555
		}) != nil
	})
	before := tg.count("sendPhoto", nil)
	tg.push(cbq(555, "qr:1"))
	wait(t, "own QR", func() bool { return tg.count("sendPhoto", nil) == before+1 })
	tg.push(cbq(556, "qr:1"))
	wait(t, "foreign QR denied", func() bool {
		return tg.find("answerCallbackQuery", func(c call) bool {
			s, _ := c.JSON["text"].(string)
			return strings.Contains(s, "سرویس پیدا نشد")
		}) != nil
	})
	if tg.count("sendPhoto", nil) != before+1 {
		t.Fatal("someone else's QR code was sent to another user")
	}
	// 7) renewal order only for the owner
	tg.push(cbq(556, "rplan:1:1"))
	tg.push(cbq(555, "rplan:1:1"))
	wait(t, "renewal order", func() bool {
		o, err := st.Order(2)
		return err == nil && o.ClientID == 1 && o.TgUserID == 555 && o.Status == "pending"
	})
	if _, err := st.Order(3); err == nil {
		t.Fatal("a stranger created a renewal order for someone else's service")
	}
}
