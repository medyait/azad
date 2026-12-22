package bot

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"azad/internal/service"
	"azad/internal/store"
)

func TestAdminListedByUsernameIsBoundOnFirstMessage(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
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
	_ = st.SetSetting("bot_token", "TESTTOKEN")
	_ = st.SetSetting("bot_admin_ids", "@Boss_One, 4242")
	svc := &service.Service{St: st}
	b := New(st, svc)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go b.Run(ctx)
	wait(t, "polling", func() bool { return tg.find("deleteWebhook", nil) != nil })

	from := func(id int, name, txt string) map[string]any {
		return map[string]any{"message": map[string]any{"message_id": id, "from": map[string]any{"id": id, "username": name},
			"chat": map[string]any{"id": id, "type": "private"}, "text": txt}}
	}
	// somebody else asks for /id: not an admin, and told what to do
	tg.push(from(777, "stranger", "/id"))
	wait(t, "/id for a stranger", func() bool {
		return tg.find("sendMessage", func(c call) bool {
			return chatOf(c) == 777 && strings.Contains(text(c), "<code>777</code>") && strings.Contains(text(c), "نیست")
		}) != nil
	})
	if st.Setting("bot_admin_ids") != "@Boss_One, 4242" {
		t.Fatalf("a stranger changed the list: %q", st.Setting("bot_admin_ids"))
	}
	// the real admin writes once: bound, told so, and from now on an admin
	tg.push(from(555, "boss_one", "/start"))
	wait(t, "binding notice", func() bool {
		return tg.find("sendMessage", func(c call) bool {
			return chatOf(c) == 555 && strings.Contains(text(c), "ادمین ثبت شدید") && strings.Contains(text(c), "555")
		}) != nil
	})
	if got := st.Setting("bot_admin_ids"); got != "555, 4242" {
		t.Fatalf("stored %q", got)
	}
	tg.push(from(555, "boss_one", "/id"))
	wait(t, "/id for the admin", func() bool {
		return tg.find("sendMessage", func(c call) bool { return chatOf(c) == 555 && strings.Contains(text(c), "ادمین این ربات") }) != nil
	})
}
