package web

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"azad/internal/store"
	"azad/internal/tgapp"
)

func TestTrialSettingsAndClients(t *testing.T) {
	e := newEnv(t)
	e.login()
	c, b, _ := e.do("POST", "/secret/api/sudo", map[string]string{"password": "correct-horse-1"})
	mustCode(t, 200, c, b)

	var set map[string]string
	c, b, _ = e.do("GET", "/secret/api/settings", nil)
	mustCode(t, 200, c, b)
	_ = json.Unmarshal(b, &set)
	if set["trial_enabled"] == "1" || set["trial_mb"] != "500" || set["trial_hours"] != "24" || set["trial_daily"] != "10" ||
		!strings.Contains(set["tut_android_default"], "v2rayNG") || set["tut_android"] != "" {
		t.Fatalf("defaults: %v", set)
	}
	for k, v := range map[string]string{"trial_mb": "5", "trial_hours": "999", "trial_daily": "0", "tut_ios": strings.Repeat("ا", 3501)} {
		c, b, _ = e.do("POST", "/secret/api/settings", map[string]string{k: v, "support_text": "half saved"})
		mustCode(t, 400, c, b)
	}
	if e.st.Setting("support_text") != "" {
		t.Fatal("a refused save left a part behind")
	}
	c, b, _ = e.do("POST", "/secret/api/settings", map[string]string{"trial_enabled": "1", "trial_mb": "200", "tut_ios": strings.Repeat("ا", 3500)})
	mustCode(t, 200, c, b)
	if r := e.svc.TrialRules(); !r.On || r.MB != 200 || r.Hours != 24 {
		t.Fatalf("%+v", r)
	}

	inb := store.Inbound{Remark: "in", Port: 27619, Protocol: "vless", Network: "tcp", Security: "none", Enable: true}
	if err := e.st.SaveInbound(&inb); err != nil {
		t.Fatal(err)
	}
	// the panel cannot make test accounts by naming the field
	c, b, _ = e.do("POST", "/secret/api/clients", map[string]any{"inboundId": inb.ID, "email": "byhand", "trial": true, "enable": true})
	mustCode(t, 200, c, b)
	if cs, _ := e.st.Clients("email=?", "byhand"); len(cs) != 1 || cs[0].Trial {
		t.Fatalf("%+v", cs)
	}
	tr, err := e.svc.StartTrial(555, "someone")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(tr.Email, "555") {
		t.Fatalf("the name is part of the link a customer may pass on, it must not carry the Telegram id: %s", tr.Email)
	}
	// the mini app shows it, and cannot renew it either
	init := tgapp.SignWith(tgTestKey, "123456:test-token", tgapp.User{ID: 555, Username: "u"}, time.Now())
	if err := e.st.SavePlan(&store.Plan{Name: "Gold", TotalGB: 50, Days: 30, Price: 99000, Active: true}); err != nil {
		t.Fatal(err)
	}
	c, b, _ = e.do("GET", "/app-test/api/my", nil, "X-Tg-Init", init)
	mustCode(t, 200, c, b)
	if !strings.Contains(string(b), `"trial":true`) {
		t.Fatalf("my services: %s", b)
	}
	c, b, _ = e.do("POST", "/app-test/api/order", map[string]any{"planId": 1, "clientId": tr.ID}, "X-Tg-Init", init)
	mustCode(t, 400, c, b)
	if o, _ := e.st.OrdersFor(555, 5); len(o) != 0 {
		t.Fatalf("%+v", o)
	}
	put := func(body map[string]any) store.Client {
		c, b, _ := e.do("PUT", "/secret/api/clients/"+strconv.FormatInt(tr.ID, 10), body)
		mustCode(t, 200, c, b)
		x, _ := e.st.Client(tr.ID)
		return x
	}
	body := map[string]any{"totalBytes": tr.TotalBytes, "expiry": tr.Expiry, "enable": true, "tgUserId": 555, "note": "n", "trial": false}
	if x := put(body); !x.Trial {
		t.Fatal("a note or a field named trial took the mark away")
	}
	body["expiry"] = tr.Expiry + 86400*30
	if x := put(body); x.Trial {
		t.Fatal("an account the owner extended must be a real service, or the purge would delete it")
	}
}
