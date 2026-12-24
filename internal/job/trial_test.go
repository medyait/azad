package job

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"azad/internal/service"
	"azad/internal/store"
	"azad/internal/xray"
)

// A finished test account is not told to renew: it cannot be.
func TestEndOfTestAccountDoesNotAskToRenew(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		if strings.Contains(err.Error(), "unknown driver") {
			t.Skip("no SQLite driver in this build")
		}
		t.Fatal(err)
	}
	defer st.Close()
	inb := store.Inbound{Remark: "in", Port: 27620, Protocol: "vless", Network: "tcp", Security: "none", Enable: true}
	if err := st.SaveInbound(&inb); err != nil {
		t.Fatal(err)
	}
	said := map[int64]string{}
	svc := &service.Service{St: st, X: xray.New(st, "/nonexistent-xray", dir), Notify: func(chat int64, text string) { said[chat] = text }}
	past := time.Now().Unix() - 60
	for i, c := range []store.Client{{Email: "t", TgUserID: 1, Trial: true}, {Email: "p", TgUserID: 2}} {
		c.InboundID, c.Enable, c.Expiry, c.UUID, c.SubID = inb.ID, true, past, c.Email, "sub-of-"+c.Email
		if err := st.InsertClient(&c); err != nil {
			t.Fatal(i, err)
		}
	}
	enforce(st, svc)
	if !strings.Contains(said[1], "اکانت تست") || strings.Contains(said[1], "تمدید") || !strings.Contains(said[2], "تمدید") {
		t.Fatalf("%q / %q", said[1], said[2])
	}
}
