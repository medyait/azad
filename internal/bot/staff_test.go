package bot

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"azad/internal/service"
	"azad/internal/store"
	"azad/internal/xray"
)

// A staff member with the orders right and a linked Telegram account gets the receipt, can approve it from
// the chat, is written to the audit log by name and the owner is told. Someone without that right is refused.
func TestStaffApproveReceiptsInTelegram(t *testing.T) {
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
	for k, v := range map[string]string{"bot_token": "TESTTOKEN", "bot_admin_ids": "999", "bot_card_info": "CARD-1",
		"server_domain": "panel.test", "web_port": "2053"} {
		_ = st.SetSetting(k, v)
	}
	inb := store.Inbound{Remark: "in", Port: 20611, Protocol: "vless", Network: "tcp", Security: "none", Enable: true}
	_ = st.SaveInbound(&inb)
	plan := store.Plan{Name: "Gold", TotalGB: 50, Days: 30, Price: 99000, Active: true}
	_ = st.SavePlan(&plan)
	for _, s := range []store.Staff{
		{Username: "ann", PasswordHash: "h", Perms: []string{"orders"}, TgUserID: 444, Enable: true},
		{Username: "vic", PasswordHash: "h", Perms: []string{"view"}, TgUserID: 445, Enable: true},
	} {
		s := s
		if err := st.InsertStaff(&s); err != nil {
			t.Fatal(err)
		}
	}
	xm := xray.New(st, bin, dir)
	defer xm.Stop()
	svc := &service.Service{St: st, X: xm}
	b := New(st, svc)
	svc.Notify = b.Send
	svc.NotifyPhoto = b.SendPhoto
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go b.Run(ctx)
	wait(t, "polling", func() bool { return tg.find("deleteWebhook", nil) != nil })

	tg.push(cbq(555, "buy"))
	wait(t, "plan list", func() bool {
		return tg.find("sendMessage", func(c call) bool { return strings.Contains(text(c), "پلن مورد نظر") }) != nil
	})
	tg.push(cbq(555, "plan:1"))
	wait(t, "order", func() bool {
		return tg.find("sendMessage", func(c call) bool { return strings.Contains(text(c), "CARD-1") }) != nil
	})
	tg.push(msg(555, map[string]any{"photo": []any{map[string]any{"file_id": "x"}}}))
	copied := func(chat int64) func() bool {
		return func() bool {
			return tg.find("copyMessage", func(c call) bool {
				rm, _ := json.Marshal(c.JSON["reply_markup"])
				return chatOf(c) == chat && strings.Contains(string(rm), "ap:1")
			}) != nil
		}
	}
	wait(t, "receipt to the owner", copied(999))
	wait(t, "receipt to the staff member with the orders right", copied(444))
	if tg.find("copyMessage", func(c call) bool { return chatOf(c) == 445 }) != nil {
		t.Error("a read-only staff member received a receipt")
	}

	// read-only staff cannot approve, the order stays in review
	tg.push(cbq(445, "ap:1"))
	wait(t, "denied", func() bool {
		return tg.find("answerCallbackQuery", func(c call) bool {
			s, _ := c.JSON["text"].(string)
			return strings.Contains(s, "دسترسی ندارید")
		}) != nil
	})
	if o, _ := st.Order(1); o.Status != "review" {
		t.Fatalf("order changed by someone without the right: %q", o.Status)
	}

	// the staff member approves
	tg.push(cbq(444, "ap:1"))
	wait(t, "delivery", func() bool {
		return tg.find("sendMessage", func(c call) bool { return chatOf(c) == 555 && strings.Contains(text(c), "آماده شد") }) != nil
	})
	if o, _ := st.Order(1); o.Status != "delivered" {
		t.Errorf("status after approval: %q", o.Status)
	}
	wait(t, "owner told", func() bool {
		return tg.find("sendMessage", func(c call) bool {
			return chatOf(c) == 999 && strings.Contains(text(c), "ann") && strings.Contains(text(c), "order.approve")
		}) != nil
	})
	l, _ := st.AuditList(10, "staff:ann")
	if len(l) != 1 || l[0].Action != "order.approve" || !strings.Contains(l[0].Detail, "#1") {
		t.Errorf("audit: %+v", l)
	}
	// a second tap does nothing and logs nothing
	tg.push(cbq(444, "ap:1"))
	wait(t, "already processed", func() bool {
		return tg.find("answerCallbackQuery", func(c call) bool {
			s, _ := c.JSON["text"].(string)
			return strings.Contains(s, "قبلاً بررسی")
		}) != nil
	})
	time.Sleep(100 * time.Millisecond)
	if l, _ := st.AuditList(10, "staff:ann"); len(l) != 1 {
		t.Errorf("a repeated tap was logged again: %d", len(l))
	}
	if cs, _ := st.Clients("tg_user_id=?", 555); len(cs) != 1 {
		t.Errorf("clients: %d", len(cs))
	}
}
