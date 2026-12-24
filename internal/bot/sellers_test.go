package bot

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"azad/internal/service"
	"azad/internal/store"
	"azad/internal/xray"
)

type rig struct {
	t    *testing.T
	tg   *fakeTG
	st   *store.Store
	svc  *service.Service
	msgs int
}

func newRig(t *testing.T, port int) *rig {
	t.Helper()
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
	tg := &fakeTG{}
	ts := httptest.NewServer(tg)
	t.Setenv("AZAD_TG_API", ts.URL)
	for k, v := range map[string]string{"bot_token": "TESTTOKEN", "bot_admin_ids": "999", "bot_card_info": "CARD", "server_domain": "panel.test", "web_port": "2053"} {
		_ = st.SetSetting(k, v)
	}
	inb := store.Inbound{Remark: "in", Port: port, Protocol: "vless", Network: "tcp", Security: "none", Enable: true}
	_ = st.SaveInbound(&inb)
	_ = st.SavePlan(&store.Plan{Name: "Gold", TotalGB: 50, Days: 30, Price: 99000, Active: true})
	xm := xray.New(st, bin, dir)
	svc := &service.Service{St: st, X: xm}
	b := New(st, svc)
	svc.Notify = b.Send
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { b.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done; xm.Stop(); ts.Close(); st.Close() })
	wait(t, "polling", func() bool { return tg.find("deleteWebhook", nil) != nil })
	return &rig{t: t, tg: tg, st: st, svc: svc}
}

// sync waits until everything pushed so far has been handled: the bot works through updates one by one.
func (r *rig) sync() {
	r.t.Helper()
	r.msgs++
	mark := "sync-" + strconv.Itoa(r.msgs)
	u := cbq(int64(100000+r.msgs), "menu") // a new person each time, so the flood limit stays out of it
	u["callback_query"].(map[string]any)["id"] = mark
	r.tg.push(u)
	wait(r.t, mark, func() bool {
		return r.tg.find("answerCallbackQuery", func(c call) bool { return c.JSON["callback_query_id"] == mark }) != nil
	})
}

func (r *rig) say(from int64, s string) { r.tg.push(msg(from, map[string]any{"text": s})); r.sync() }

// tap presses a button under message number mid of the person's own chat.
func (r *rig) tap(from int64, data string, mid int) {
	u := cbq(from, data)
	u["callback_query"].(map[string]any)["message"].(map[string]any)["message_id"] = mid
	r.tg.push(u)
	r.sync()
}

func (r *rig) sent(chat int64, part string) int {
	return r.tg.count("sendMessage", func(c call) bool {
		b, _ := json.Marshal(c.JSON["reply_markup"])
		return chatOf(c) == chat && strings.Contains(text(c)+string(b), part)
	})
}

func (r *rig) buy(who int64) store.Order {
	r.t.Helper()
	r.tap(who, "plan:1", 1)
	r.tg.push(msg(who, map[string]any{"photo": []any{map[string]any{"file_id": "x"}}}))
	r.sync()
	o, err := r.st.OrdersFor(who, 1)
	if err != nil || len(o) != 1 || o[0].Status != "review" {
		r.t.Fatalf("no order in review for %d: %+v %v", who, o, err)
	}
	return o[0]
}

// buyPending opens an order and leaves it unpaid.
func (r *rig) buyPending(who int64) store.Order {
	r.t.Helper()
	r.tap(who, "plan:1", 1)
	o, err := r.st.OrdersFor(who, 1)
	if err != nil || len(o) != 1 || o[0].Status != "pending" {
		r.t.Fatalf("no pending order for %d: %+v %v", who, o, err)
	}
	return o[0]
}

func channelTap(from, channel int64, data string) map[string]any {
	return map[string]any{"callback_query": map[string]any{"id": "ch-" + data, "from": map[string]any{"id": from, "username": "u"},
		"message": map[string]any{"message_id": 7, "caption": "سفارش", "chat": map[string]any{"id": channel, "type": "channel"}}, "data": data}}
}

const gb = int64(1) << 30

func TestSellerSaleWalletAndScope(t *testing.T) {
	r := newRig(t, 27611)
	ali := store.Seller{Name: "Ali", Code: "alicode", TgUserID: 700, Percent: 10, Enable: true}
	sam := store.Seller{Name: "Sam", Code: "samcode", TgUserID: 800, Percent: 20, Enable: true}
	for _, v := range []*store.Seller{&ali, &sam} {
		if err := r.st.InsertSeller(v); err != nil {
			t.Fatal(err)
		}
	}

	// the link binds a new person, once; a second link does not move them
	r.say(555, "/start s_alicode")
	r.say(555, "/start s_samcode")
	if v, err := r.st.SellerOfCustomer(555); err != nil || v.ID != ali.ID {
		t.Fatalf("555 belongs to %+v %v", v, err)
	}
	// someone who bought on their own cannot be taken over by a link afterwards
	own := r.buy(556)
	if _, err := r.svc.ApproveOrder(own.ID); err != nil {
		t.Fatal(err)
	}
	r.say(556, "/start s_samcode")
	if _, err := r.st.SellerOfCustomer(556); err == nil {
		t.Fatal("an existing customer was moved to a seller by a link")
	}
	// neither a seller nor the manager becomes anybody's customer
	r.say(700, "/start s_samcode")
	r.say(999, "/start s_samcode")
	for _, id := range []int64{700, 999} {
		if _, err := r.st.SellerOfCustomer(id); err == nil {
			t.Fatalf("%d was bound", id)
		}
	}

	// the receipt names the seller; the share arrives only after approval
	o := r.buy(555)
	if r.tg.find("copyMessage", func(c call) bool {
		s, _ := c.JSON["caption"].(string)
		return chatOf(c) == 999 && strings.Contains(s, "فروشنده: Ali")
	}) == nil {
		t.Fatal("the receipt does not name the seller")
	}
	if n, _ := r.st.Balance(ali.ID); n != 0 {
		t.Fatalf("paid before approval: %d", n)
	}
	r.tap(700, "ap:"+strconv.FormatInt(o.ID, 10), 2)
	if x, _ := r.st.Order(o.ID); x.Status != "review" {
		t.Fatal("a seller approved an order")
	}
	r.tap(999, "ap:"+strconv.FormatInt(o.ID, 10), 2)
	r.tap(999, "ap:"+strconv.FormatInt(o.ID, 10), 2)
	if n, _ := r.st.Balance(ali.ID); n != 5*gb {
		t.Fatalf("10%% of 50 GB should be 5 GB, wallet holds %d", n)
	}
	tot, _ := r.st.Totals(ali.ID, 0)
	if tot.Sales != 1 || tot.Amount != 99000 || tot.SoldBytes != 50*gb || tot.MonthSales != 1 {
		t.Fatalf("totals: %+v", tot)
	}

	// what a seller sees
	cs, _ := r.st.SellerClients(ali.ID)
	if len(cs) != 1 || cs[0].TgUserID != 555 {
		t.Fatalf("ali sees %+v", cs)
	}
	bought := cs[0]
	id := strconv.FormatInt(bought.ID, 10)
	r.tap(700, "selq:"+id, 3)
	if r.sent(700, "/sub/") != 0 {
		t.Fatal("a seller got a customer's own link")
	}
	before := r.sent(800, "selv:"+id) + r.sent(800, "از "+"50")
	_ = r.st.Give(sam.ID, 5*gb, "") // with traffic of his own, so only ownership can stop him
	for _, d := range []string{"selv:" + id, "selq:" + id, "selt:" + id, "selg:" + id + ":1"} {
		r.tap(800, d, 4)
	}
	if after := r.sent(800, "selv:"+id) + r.sent(800, "از "+"50"); after != before || r.sent(800, "/sub/") != 0 {
		t.Fatal("another seller reached this customer")
	}
	if x, _ := r.st.Client(bought.ID); x.TotalBytes != 50*gb {
		t.Fatal("another seller changed this customer")
	}
	if n, _ := r.st.Balance(sam.ID); n != 5*gb {
		t.Fatal("another seller paid for this customer")
	}
	for _, d := range []string{"sel", "selc:0", "selv:" + id, "seln", "selg:" + id + ":1"} {
		r.tap(555, d, 5)
	}
	if r.sent(555, "پنل فروشنده") != 0 || r.sent(555, "موجودی کیف") != 0 {
		t.Fatal("a customer reached the seller pages")
	}

	// a new account from the wallet: the name is asked, the account lasts 30 days, the seller gets the link
	r.tap(700, "selm:2", 6)
	r.say(700, "reza <b>")
	cs, _ = r.st.SellerClients(ali.ID)
	if len(cs) != 2 || cs[1].TotalBytes != 2*gb || cs[1].TgUserID != 0 || cs[1].Note != "reza <b>" {
		t.Fatalf("account: %+v", cs)
	}
	if d := cs[1].Expiry - time.Now().Unix(); d < 29*86400 || d > 31*86400 {
		t.Fatalf("expiry in %d s", d)
	}
	if r.sent(700, "/sub/"+cs[1].SubID) == 0 || r.sent(700, "reza <b>") != 0 {
		t.Fatal("link not sent, or the name went out unescaped")
	}
	if r.sent(999, "از کیفش 2 گیگ") != 1 {
		t.Fatal("the manager was not told")
	}
	// a photo sent while a name is being asked for is a receipt, not swallowed
	o2 := r.buyPending(700)
	r.tap(700, "selm:1", 6)
	r.tg.push(msg(700, map[string]any{"photo": []any{map[string]any{"file_id": "p"}}}))
	r.sync()
	if x, _ := r.st.Order(o2.ID); x.Status != "review" {
		t.Fatalf("the seller's own receipt was swallowed: %s", x.Status)
	}
	// more than the wallet holds is refused
	r.tap(700, "selm:4", 7)
	r.say(700, "too much")
	if cs, _ = r.st.SellerClients(ali.ID); len(cs) != 2 {
		t.Fatal("an account beyond the balance was made")
	}
	// charging keeps the end date of a running service, and one keyboard charges once
	old := bought.Expiry
	r.tap(700, "selg:"+id+":1", 8)
	r.tap(700, "selg:"+id+":1", 8)
	c, _ := r.st.Client(bought.ID)
	if c.TotalBytes != 51*gb || c.Expiry != old {
		t.Fatalf("after charge: %d GB, expiry moved %d", c.TotalBytes/gb, c.Expiry-old)
	}
	if n, _ := r.st.Balance(ali.ID); n != 2*gb {
		t.Fatalf("balance %d", n/gb)
	}
	// an expired one starts again with the new gigabytes only
	c.Up, c.Down, c.Expiry, c.Enable = 3*gb, 0, time.Now().Unix()-10, false
	if err := r.st.SaveClient(c); err != nil {
		t.Fatal(err)
	}
	r.tap(700, "selg:"+id+":1", 9)
	c, _ = r.st.Client(bought.ID)
	if !c.Enable || c.TotalBytes != 4*gb || c.Expiry < time.Now().Unix()+29*86400 || c.Up != 3*gb {
		t.Fatalf("revived: %+v", c)
	}
	// one the manager switched off stays off, and costs nothing
	c.Enable = false
	_ = r.st.SaveClient(c)
	r.tap(700, "selg:"+id+":1", 10)
	if x, _ := r.st.Client(c.ID); x.Enable {
		t.Fatal("a seller switched on what the manager switched off")
	}
	if n, _ := r.st.Balance(ali.ID); n != gb {
		t.Fatalf("balance %d", n/gb)
	}
	// a switched-off seller can do nothing
	ali.Enable = false
	_ = r.st.SaveSeller(ali)
	r.tap(700, "selm:1", 11)
	r.say(700, "x")
	if _, err := r.svc.SellerNewAccount(ali.ID, 1, "x"); err != service.ErrSellerOff {
		t.Fatalf("switched-off seller: %v", err)
	}
	if n, _ := r.st.Balance(ali.ID); n != gb {
		t.Fatalf("balance %d", n/gb)
	}
}

func TestReceiptChannel(t *testing.T) {
	r := newRig(t, 27612)
	forward := func(from, channel int64) {
		r.tg.push(msg(from, map[string]any{"text": "post", "forward_origin": map[string]any{"type": "channel", "chat": map[string]any{"id": channel, "title": "R"}}}))
		r.sync()
	}
	// only the manager can point the receipts anywhere
	forward(555, -1001)
	r.tap(555, "rcset:-1001", 1)
	if r.st.Setting("receipt_chat_id") != "" || r.sent(555, "rcset") != 0 {
		t.Fatal("a stranger set the receipts channel")
	}
	forward(999, -1002)
	r.tap(999, "rcset:-1002", 2)
	if r.st.Setting("receipt_chat_id") != "" {
		t.Fatal("a public channel was accepted")
	}
	forward(999, -1001)
	r.tap(999, "rcset:-1001", 3)
	if r.st.Setting("receipt_chat_id") != "-1001" {
		t.Fatal("the channel was not saved")
	}

	o := r.buy(555)
	n := func(chat int64) int { return r.tg.count("copyMessage", func(c call) bool { return chatOf(c) == chat }) }
	if n(-1001) != 1 || n(999) != 0 {
		t.Fatalf("channel %d, manager %d", n(-1001), n(999))
	}
	// somebody else in the channel cannot approve; the manager can, and the receipt records it
	ap := "ap:" + strconv.FormatInt(o.ID, 10)
	r.tg.push(channelTap(555, -1001, ap))
	r.sync()
	if x, _ := r.st.Order(o.ID); x.Status != "review" {
		t.Fatal("approved by a channel member")
	}
	r.tg.push(channelTap(999, -1001, ap))
	r.sync()
	if x, _ := r.st.Order(o.ID); x.Status != "delivered" {
		t.Fatalf("status %s", x.Status)
	}
	if r.tg.find("editMessageCaption", func(c call) bool { return chatOf(c) == -1001 }) == nil {
		t.Fatal("the receipt was not marked")
	}
	if r.tg.count("sendMessage", func(c call) bool { return chatOf(c) == -1001 && strings.Contains(text(c), "تأیید شد") }) != 0 {
		t.Fatal("an extra message in the channel")
	}
	// a channel that was made public after it was chosen gets no more receipts
	_ = r.st.SetSetting("receipt_chat_id", "-1002")
	r.buy(558)
	if n(-1002) != 0 || n(999) != 1 {
		t.Fatalf("public channel got %d, manager %d", n(-1002), n(999))
	}
	// a channel the bot lost does not swallow receipts
	_ = r.st.SetSetting("receipt_chat_id", "-1003")
	r.buy(557)
	if n(999) != 2 {
		t.Fatal("the receipt did not fall back to the manager")
	}
}

func TestSellerSalesAlert(t *testing.T) {
	r := newRig(t, 27613)
	v := store.Seller{Name: "Ali", Code: "alicode", Percent: 0, Enable: true}
	_ = r.st.InsertSeller(&v)
	_ = r.st.SetSetting("seller_alert_gb", "100")
	for i := range 4 { // 50 GB each: the 2nd and 4th cross a step
		who := int64(600 + i)
		r.say(who, "/start s_alicode")
		o := r.buy(who)
		if _, err := r.svc.ApproveOrder(o.ID); err != nil {
			t.Fatal(err)
		}
	}
	if n := r.sent(999, "📈"); n != 2 {
		t.Fatalf("%d alerts, want 2", n)
	}
	if tot, _ := r.st.Totals(v.ID, 0); tot.Sales != 4 || tot.Earned != 0 || tot.Customers != 4 {
		t.Fatalf("%+v", tot)
	}
}
