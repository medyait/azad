package bot

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"azad/internal/store"
)

func (r *rig) markup(chat int64, part string) string {
	c := r.tg.find("sendMessage", func(c call) bool { return chatOf(c) == chat && strings.Contains(text(c), part) })
	if c == nil {
		r.t.Fatalf("no message to %d with %q", chat, part)
	}
	b, _ := json.Marshal(c.JSON["reply_markup"])
	return string(b)
}

func (r *rig) clients(tg int64) []store.Client {
	cs, err := r.st.Clients("tg_user_id=?", tg)
	if err != nil {
		r.t.Fatal(err)
	}
	return cs
}

func TestMenuTariffsAndGuides(t *testing.T) {
	r := newRig(t, 27614)
	r.say(555, "/start")
	m := r.markup(555, "خوش آمدید")
	for _, want := range []string{`"callback_data":"buy","style":"success"`, `"my"`, `"renews"`, `"help"`, `"price"`, `"sup"`} {
		if !strings.Contains(m, want) {
			t.Errorf("menu lacks %s: %s", want, m)
		}
	}
	if strings.Contains(m, `"trial"`) || strings.Count(m, "style") != 1 {
		t.Errorf("test accounts are off by default, and only buying is coloured: %s", m)
	}
	r.tap(555, "price", 2)
	if r.sent(555, "99,000 تومان") != 1 {
		t.Error("no tariffs")
	}
	r.tap(555, "renews", 3)
	if r.sent(555, "سرویسی برای تمدید ندارید") != 1 {
		t.Error("an empty renew list says nothing")
	}
	r.tap(555, "help", 4)
	if hm := r.markup(555, "دستگاه شما چیست"); !strings.Contains(hm, "tut:android") || !strings.Contains(hm, "tut:ios") || !strings.Contains(hm, "tut:windows") || !strings.Contains(hm, "tut:other") ||
		!strings.Contains(hm, "tut:hiddify_android") || !strings.Contains(hm, "tut:hiddify_ios") || !strings.Contains(hm, "tut:hiddify_windows") {
		t.Errorf("guides: %s", hm)
	}
	r.tap(555, "tut:android", 5)
	if r.sent(555, "v2rayNG") != 2 { // the button that names the app, then the guide itself
		t.Error("no built-in guide")
	}
	_ = r.st.SetSetting("tut_ios", "متن خودم <b>x</b> & y")
	r.tap(555, "tut:ios", 6)
	if r.sent(555, "متن خودم &lt;b&gt;x&lt;/b&gt; &amp; y") != 1 {
		t.Error("the owner's text must arrive as written, not as HTML")
	}
	r.tap(555, "tut:nope", 7)
	r.tap(555, "noop", 8)
}

func TestTrialAccount(t *testing.T) {
	r := newRig(t, 27615)
	ali := store.Seller{Name: "Ali", Code: "alicode", TgUserID: 700, Percent: 10, Enable: true}
	if err := r.st.InsertSeller(&ali); err != nil {
		t.Fatal(err)
	}
	r.tap(555, "trial", 1) // switched off: an old button does nothing
	if r.sent(555, "فعال نیست") != 1 || len(r.clients(555)) != 0 {
		t.Fatal("a test account while they are off")
	}
	_ = r.st.SetSetting("trial_enabled", "1")
	r.say(555, "/start")
	if !strings.Contains(r.markup(555, "خوش آمدید"), `"trial"`) {
		t.Fatal("no test button in the menu")
	}
	start := time.Now().Unix()
	r.tap(555, "trial", 2)
	cs := r.clients(555)
	if len(cs) != 1 {
		t.Fatalf("clients: %+v", cs)
	}
	c := cs[0]
	if !c.Trial || c.TotalBytes != 500<<20 || c.IPLimit != 1 || c.Expiry < start+86400 || c.Expiry > time.Now().Unix()+86400 || !c.Enable {
		t.Fatalf("trial: %+v", c)
	}
	id := strconv.FormatInt(c.ID, 10)
	card := r.markup(555, "<b>اکانت تست</b>")
	if strings.Contains(card, "renew:") || !strings.Contains(card, "cfg:"+id) || !strings.Contains(card, "qr:"+id) || !strings.Contains(card, "ساعت") || !strings.Contains(card, "500 از 500 مگ") {
		t.Fatalf("card: %s", card)
	}

	shown := r.sent(555, `"callback_data":"trial"`)
	r.say(555, "/menu")
	if r.sent(555, `"callback_data":"trial"`) != shown {
		t.Fatal("the button is still offered to somebody who had the test account")
	}

	// once per person, also after the account is gone
	r.tap(555, "trial", 3)
	if r.sent(555, "فقط یک بار") != 1 || len(r.clients(555)) != 1 {
		t.Fatal("a second test account")
	}
	// it cannot be renewed, whatever is sent
	r.tap(555, "renew:"+id, 4)
	r.tap(555, "rplan:"+id+":1", 5)
	if o, _ := r.st.OrdersFor(555, 5); len(o) != 0 {
		t.Fatalf("an order to renew a test account: %+v", o)
	}
	if r.sent(555, "rplan:") != 0 {
		t.Fatal("renewal plans were offered")
	}
	r.tap(555, "renews", 6)
	if r.sent(555, "سرویسی برای تمدید ندارید") != 1 {
		t.Fatal("a test account is listed for renewal")
	}

	// it does not make a customer: a seller's link still binds, and the seller does not see the test account
	if had, _ := r.st.HasHistory(555); had {
		t.Fatal("a test account counts as a purchase")
	}
	r.say(555, "/start s_alicode")
	if v, err := r.st.SellerOfCustomer(555); err != nil || v.ID != ali.ID {
		t.Fatalf("after a trial the link no longer binds: %+v %v", v, err)
	}
	if sc, _ := r.st.SellerClients(ali.ID); len(sc) != 0 {
		t.Fatalf("seller sees the test account: %+v", sc)
	}
	if _, err := r.st.SellerClient(ali.ID, c.ID); err == nil {
		t.Fatal("seller reaches the test account by id")
	}

	// ended ones are removed after three days, others stay
	now := time.Now()
	c.Expiry = now.Unix() - 2*86400
	_ = r.st.SaveClient(c)
	r.svc.PurgeTrials(now)
	if len(r.clients(555)) != 1 {
		t.Fatal("removed too early")
	}
	c.Expiry = now.Unix() - 4*86400
	_ = r.st.SaveClient(c)
	paid := store.Client{InboundID: c.InboundID, Email: "paid", Enable: true, TgUserID: 556, Expiry: c.Expiry}
	if err := r.svc.CreateClient(&paid); err != nil {
		t.Fatal(err)
	}
	r.svc.PurgeTrials(now)
	if len(r.clients(555)) != 0 || len(r.clients(556)) != 1 {
		t.Fatalf("purge: %+v %+v", r.clients(555), r.clients(556))
	}
	r.tap(555, "trial", 7)
	if r.sent(555, "فقط یک بار") != 2 || len(r.clients(555)) != 0 {
		t.Fatal("a second test account after the first was removed")
	}
	// somebody who already has a service is not a new customer
	r.tap(556, "trial", 8)
	if r.sent(556, "مشتری‌های جدید") != 1 || len(r.clients(556)) != 1 {
		t.Fatal("an existing customer got a test account")
	}
}

func TestTrialDailyLimitAndFailure(t *testing.T) {
	r := newRig(t, 27616)
	_ = r.st.SetSetting("trial_enabled", "1")
	_ = r.st.SetSetting("trial_daily", "2")

	// a failed creation gives the place back
	ibs, _ := r.st.Inbounds()
	ibs[0].Enable = false
	_ = r.st.SaveInbound(&ibs[0])
	r.tap(600, "trial", 1)
	if used, _ := r.st.TrialUsed(600); used || r.sent(600, "خطایی رخ داد") != 1 {
		t.Fatal("a failure used up the person's test account")
	}
	ibs[0].Enable = true
	_ = r.st.SaveInbound(&ibs[0])

	for i, who := range []int64{600, 601, 602} {
		r.tap(who, "trial", 2+i)
	}
	if len(r.clients(600)) != 1 || len(r.clients(601)) != 1 || len(r.clients(602)) != 0 || r.sent(602, "امروز تمام") != 1 {
		t.Fatalf("daily limit: %d %d %d", len(r.clients(600)), len(r.clients(601)), len(r.clients(602)))
	}

	// many at once still cannot pass the limit
	now := time.Now().Unix()
	var wg sync.WaitGroup
	var mu sync.Mutex
	got := 0
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func(who int64) {
			defer wg.Done()
			if ok, err := r.st.ClaimTrial(who, now, now-86400, 7); err == nil && ok {
				mu.Lock()
				got++
				mu.Unlock()
			}
		}(int64(9000 + i))
	}
	wg.Wait()
	if got != 5 {
		t.Fatalf("7 a day with 2 given: %d more were claimed", got)
	}
}

func TestConfigsOnlyForTheirOwner(t *testing.T) {
	r := newRig(t, 27617)
	o := r.buy(555)
	if _, err := r.svc.ApproveOrder(o.ID); err != nil {
		t.Fatal(err)
	}
	c := r.clients(555)[0]
	id := strconv.FormatInt(c.ID, 10)
	r.tap(556, "cfg:"+id, 2)
	if r.sent(556, "vless://") != 0 {
		t.Fatal("somebody else got the configs")
	}
	// the same button under a message in another chat answers nothing there
	u := cbq(555, "cfg:"+id)
	u["callback_query"].(map[string]any)["message"].(map[string]any)["chat"] = map[string]any{"id": -500, "type": "group"}
	r.tg.push(u)
	r.sync()
	if r.sent(-500, "vless://") != 0 {
		t.Fatal("configs went to a group")
	}
	r.tap(555, "cfg:"+id, 3)
	if r.sent(555, "<code>vless://"+c.UUID+"@panel.test:27617") != 1 {
		t.Fatalf("no configs: %d", r.sent(555, "vless://"))
	}
	// the card is a two-column table, the value left of its name
	r.tap(555, "my", 4)
	card := r.markup(555, "<b>سرویس 1</b>")
	for _, want := range []string{" روز\"", "50 از 50 گیگ", "🟢 فعال", "♻️ تمدید سرویس", "renew:" + id} {
		if !strings.Contains(card, want) {
			t.Errorf("card lacks %q: %s", want, card)
		}
	}
	r.tap(555, "renews", 5)
	if !strings.Contains(r.markup(555, "کدام سرویس"), "renew:"+id) {
		t.Error("renew list")
	}
	// a finished service hands out nothing
	c.Expiry = time.Now().Unix() - 10
	_ = r.st.SaveClient(c)
	r.tap(555, "cfg:"+id, 6)
	if r.sent(555, "کانفیگی برای این سرویس در دسترس نیست") != 1 || r.sent(555, "vless://") != 1 {
		t.Error("configs of a finished service")
	}
}

func TestLongConfigListIsSplit(t *testing.T) {
	r := newRig(t, 27618)
	inbs, _ := r.st.Inbounds()
	first := store.Client{InboundID: inbs[0].ID, Email: "many-0", SubID: "manylocations123", Enable: true, TgUserID: 555}
	if err := r.svc.CreateClient(&first); err != nil {
		t.Fatal(err)
	}
	for i := 1; i < 40; i++ {
		c := store.Client{InboundID: inbs[0].ID, Email: fmt.Sprintf("many-%d", i), SubID: first.SubID, Enable: true, TgUserID: 555}
		if err := r.st.InsertClient(&c); err != nil {
			t.Fatal(err)
		}
	}
	r.tap(555, "cfg:"+strconv.FormatInt(first.ID, 10), 1)
	n, links := 0, 0
	r.tg.mu.Lock() // the fake server may still be writing
	defer r.tg.mu.Unlock()
	for _, c := range r.tg.calls {
		if c.Method == "sendMessage" && chatOf(c) == 555 && strings.Contains(text(c), "vless://") {
			n++
			links += strings.Count(text(c), "vless://")
			if l := len([]rune(text(c))); l > 4096 {
				t.Fatalf("message of %d characters", l)
			}
		}
	}
	if links != 40 || n < 2 {
		t.Fatalf("%d links in %d messages", links, n)
	}
}

func TestManyPlansStayInOneMessage(t *testing.T) {
	r := newRig(t, 27621)
	for i := 0; i < 200; i++ {
		if err := r.st.SavePlan(&store.Plan{Name: fmt.Sprintf("plan-%03d-with-a-rather-long-name", i), TotalGB: 50, Days: 30, Price: 99000, Active: true}); err != nil {
			t.Fatal(err)
		}
	}
	r.tap(555, "price", 1)
	c := r.tg.find("sendMessage", func(c call) bool { return chatOf(c) == 555 && strings.Contains(text(c), "تعرفهٔ") })
	if c == nil {
		t.Fatal("no tariffs")
	}
	if n := len([]rune(text(*c))); n > 4096 {
		t.Fatalf("%d characters", n)
	}
}
