// Azad — MedyaIT · designed by Saeed

// Package bot: Telegram sales bot using the Bot API over plain HTTPS (no third-party deps).
// Flow: buy plan -> pay (card-to-card) -> send receipt photo -> admin approves -> service delivered.
package bot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"azad/internal/brand"
	"azad/internal/service"
	"azad/internal/store"
	"azad/internal/xray"
)

type Bot struct {
	st  *store.Store
	svc *service.Service
	hc  *http.Client
	api string // Bot API base URL

	menuApplied string    // mini app URL currently set as the chat menu button
	menuTried   time.Time // last attempt, so a failing call is not repeated every poll

	recent map[int64][]time.Time // updates per user in the last minute; only the polling loop touches it
	names  map[int64]naming      // sellers asked for a customer name
	tapped map[[2]int64]bool
}

// New creates the bot. AZAD_TG_API overrides https://api.telegram.org (mirror/reverse proxy, or tests).
func New(st *store.Store, svc *service.Service) *Bot {
	api := strings.TrimRight(os.Getenv("AZAD_TG_API"), "/")
	if api == "" {
		api = "https://api.telegram.org"
	}
	b := &Bot{st: st, svc: svc, hc: &http.Client{Timeout: 50 * time.Second}, api: api, names: map[int64]naming{}, tapped: map[[2]int64]bool{}}
	if svc.PromptPayment == nil { // an order from any front end reaches the buyer through this bot
		svc.PromptPayment = b.PromptPayment
	}
	if svc.Probe == nil {
		svc.Probe = b.probe
	}
	if svc.BotName == nil {
		svc.BotName = b.botName
	}
	return b
}

type user struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}
type message struct {
	MessageID int64 `json:"message_id"`
	From      *user `json:"from"`
	Chat      struct {
		ID   int64  `json:"id"`
		Type string `json:"type"`
	} `json:"chat"`
	Text     string            `json:"text"`
	Caption  string            `json:"caption"`
	Photo    []json.RawMessage `json:"photo"`
	Document *json.RawMessage  `json:"document"`
	Forward  *forwardOrigin    `json:"forward_origin"`
}
type forwardOrigin struct {
	Type string `json:"type"`
	Chat struct {
		ID    int64  `json:"id"`
		Title string `json:"title"`
	} `json:"chat"`
}
type callback struct {
	ID      string   `json:"id"`
	From    user     `json:"from"`
	Message *message `json:"message"`
	Data    string   `json:"data"`
}
type update struct {
	UpdateID int64     `json:"update_id"`
	Message  *message  `json:"message"`
	Callback *callback `json:"callback_query"`
}

func (b *Bot) token() string { return strings.TrimSpace(b.st.Setting("bot_token")) }

func (b *Bot) scrub(err error) error {
	if err == nil {
		return nil
	}
	if t := b.token(); t != "" {
		return errors.New(strings.ReplaceAll(err.Error(), t, "***"))
	}
	return err
}

func (b *Bot) call(method string, payload any, out any) error {
	tok := b.token()
	if tok == "" {
		return errors.New("bot token not set")
	}
	body, _ := json.Marshal(payload)
	resp, err := b.hc.Post(b.api+"/bot"+tok+"/"+method, "application/json", bytes.NewReader(body))
	if err != nil {
		return b.scrub(err)
	}
	defer resp.Body.Close()
	var r struct {
		OK     bool            `json:"ok"`
		Result json.RawMessage `json:"result"`
		Desc   string          `json:"description"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&r); err != nil {
		return b.scrub(err)
	}
	if !r.OK {
		return fmt.Errorf("telegram %s: %s", method, r.Desc)
	}
	if out != nil {
		return json.Unmarshal(r.Result, out)
	}
	return nil
}

type btn struct {
	Text string `json:"text"`
	Data string `json:"callback_data"`
}

func kb(rows ...[]btn) map[string]any { return map[string]any{"inline_keyboard": rows} }
func one(text, data string) []btn     { return []btn{{text, data}} }

// kbApp is kb with a first row that opens the mini app inside Telegram.
func kbApp(appURL, label string, rows ...[]btn) map[string]any {
	out := [][]any{{map[string]any{"text": label, "web_app": map[string]string{"url": appURL}}}}
	for _, r := range rows {
		row := make([]any, len(r))
		for i, b := range r {
			row[i] = b
		}
		out = append(out, row)
	}
	return map[string]any{"inline_keyboard": out}
}

// syncMenu makes the chat menu button open the mini app when it is available, and restores the
// default button when it is not. It runs between polls, so a changed setting takes effect without a restart.
func (b *Bot) syncMenu() {
	want := b.svc.AppURL()
	if want == b.menuApplied || time.Since(b.menuTried) < 5*time.Minute {
		return
	}
	b.menuTried = time.Now()
	mb := map[string]any{"type": "default"}
	if want != "" {
		mb = map[string]any{"type": "web_app", "text": "📱 مینی‌اپ", "web_app": map[string]string{"url": want}}
	}
	if err := b.call("setChatMenuButton", map[string]any{"menu_button": mb}, nil); err != nil {
		log.Printf("bot menu button: %v", err)
		return
	}
	b.menuApplied = want
}

// Send sends an HTML message. Safe to call from other packages (used as service.Notify).
func (b *Bot) Send(chat int64, text string) { b.send(chat, text, nil) }

// probe sends a plain message and returns Telegram's own error text (used by the panel's "test admins").
func (b *Bot) probe(chat int64, text string) error {
	return b.call("sendMessage", map[string]any{"chat_id": chat, "text": text}, nil)
}

// botName asks Telegram who the token belongs to.
func (b *Bot) botName() (string, error) {
	var me struct {
		Username string `json:"username"`
	}
	if err := b.call("getMe", map[string]any{}, &me); err != nil {
		return "", err
	}
	return me.Username, nil
}

// bindAdmin matches a @username in bot_admin_ids to the person who just wrote, and says so.
func (b *Bot) bindAdmin(chat int64, from *user) {
	if from == nil || from.Username == "" || len(b.svc.AdminNames()) == 0 {
		return
	}
	if b.svc.BindAdmin(from.ID, from.Username) {
		log.Printf("admin @%s bound to id %d", from.Username, from.ID)
		b.send(chat, "✅ شما به‌عنوان ادمین ثبت شدید. شناسه‌ی عددی شما (<code>"+strconv.FormatInt(from.ID, 10)+"</code>) به‌جای @"+html.EscapeString(from.Username)+" در تنظیمات ذخیره شد؛ از این به بعد سفارش‌ها و هشدارها به همین چت می‌آید.", nil)
	}
}

func (b *Bot) send(chat int64, text string, markup any) {
	p := map[string]any{"chat_id": chat, "text": text, "parse_mode": "HTML", "disable_web_page_preview": true}
	if markup != nil {
		p["reply_markup"] = markup
	}
	if err := b.call("sendMessage", p, nil); err != nil {
		log.Printf("bot send: %v", err)
	}
}

// SendPhoto uploads a PNG image with a caption.
func (b *Bot) SendPhoto(chat int64, png []byte, caption string) {
	tok := b.token()
	if tok == "" {
		return
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("chat_id", strconv.FormatInt(chat, 10))
	_ = mw.WriteField("caption", caption)
	fw, _ := mw.CreateFormFile("photo", "qr.png")
	_, _ = fw.Write(png)
	mw.Close()
	resp, err := b.hc.Post(b.api+"/bot"+tok+"/sendPhoto", mw.FormDataContentType(), &buf)
	if err != nil {
		log.Printf("bot sendPhoto: %v", b.scrub(err))
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		log.Printf("bot sendPhoto: HTTP %d", resp.StatusCode)
	}
}

// SendFile uploads a document (used for automatic DB backups to admins).
func (b *Bot) SendFile(chat int64, path, caption string) error {
	tok := b.token()
	if tok == "" {
		return errors.New("bot token not set")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("chat_id", strconv.FormatInt(chat, 10))
	_ = mw.WriteField("caption", caption)
	fw, _ := mw.CreateFormFile("document", filepath.Base(path))
	if _, err := io.Copy(fw, f); err != nil {
		return err
	}
	mw.Close()
	resp, err := b.hc.Post(b.api+"/bot"+tok+"/sendDocument", mw.FormDataContentType(), &buf)
	if err != nil {
		return b.scrub(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("sendDocument: HTTP %d", resp.StatusCode)
	}
	return nil
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// Run long-polls Telegram. It idles until a token is configured, so no restart is needed after setting it.
func (b *Bot) Run(ctx context.Context) {
	var offset int64
	var pollingToken string
	for ctx.Err() == nil {
		tok := b.token()
		if tok == "" || b.st.Setting("bot_enabled") == "0" {
			pollingToken = "" // force webhook cleanup if polling is enabled again
			sleep(ctx, 15*time.Second)
			continue
		}
		// getUpdates cannot run while a webhook is configured. Clear it once per
		// token activation, preserving queued updates for users and admins.
		if tok != pollingToken {
			if err := b.call("deleteWebhook", map[string]any{"drop_pending_updates": false}, nil); err != nil {
				log.Printf("bot webhook cleanup: %v", err)
				sleep(ctx, 5*time.Second)
				continue
			}
			pollingToken = tok
			b.menuApplied, b.menuTried = "", time.Time{}
			log.Printf("telegram bot polling initialized")
		}
		b.syncMenu()
		var ups []update
		err := b.call("getUpdates", map[string]any{"offset": offset, "timeout": 25,
			"allowed_updates": []string{"message", "callback_query"}}, &ups)
		if err != nil {
			log.Printf("bot poll: %v", err)
			sleep(ctx, 5*time.Second)
			continue
		}
		for _, u := range ups {
			offset = u.UpdateID + 1
			b.safeHandle(u)
		}
	}
}

func (b *Bot) safeHandle(u update) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("bot panic: %v", r)
		}
	}()
	var from int64
	switch {
	case u.Message != nil && u.Message.From != nil:
		from = u.Message.From.ID
	case u.Callback != nil:
		from = u.Callback.From.ID
	}
	if from != 0 && !b.isAdmin(from) && !b.calm(from, time.Now()) {
		return // one person must not keep the bot busy for everybody else, or fill the admins' chat
	}
	switch {
	case u.Message != nil:
		b.onMessage(u.Message)
	case u.Callback != nil:
		b.onCallback(u.Callback)
	}
}

const updatesPerMinute = 20

// calm counts one update of a user and reports false once they send more in a minute than a person would.
func (b *Bot) calm(id int64, now time.Time) bool {
	if b.recent == nil || len(b.recent) > 20000 {
		b.recent = map[int64][]time.Time{}
	}
	var keep []time.Time
	for _, t := range b.recent[id] {
		if now.Sub(t) < time.Minute {
			keep = append(keep, t)
		}
	}
	if len(keep) >= updatesPerMinute {
		b.recent[id] = keep
		return false
	}
	b.recent[id] = append(keep, now)
	return true
}

func (b *Bot) isAdmin(id int64) bool {
	for _, a := range b.svc.AdminIDs() {
		if a == id {
			return true
		}
	}
	return false
}

// ---------- user side ----------

func (b *Bot) menu(chat int64) {
	rows := [][]btn{one("🛒 خرید سرویس", "buy"), one("📦 سرویس‌های من", "my"), one("🆘 پشتیبانی", "sup")}
	markup := kb(rows...)
	if u := b.svc.AppURL(); u != "" {
		markup = kbApp(u, "📱 مینی‌اپ", rows...)
	}
	if _, ok := b.seller(chat); ok { // in a private chat the chat id is the person's id
		rows = append(rows, one("👤 پنل فروشنده", "sel"))
		markup = kb(rows...)
		if u := b.svc.AppURL(); u != "" {
			markup = kbApp(u, "📱 مینی‌اپ", rows...)
		}
	}
	b.send(chat, "به <b>"+brand.Name+"</b> خوش آمدید 👋\n"+brand.SloganFA+"\n"+brand.SloganCKB+"\n"+brand.SloganEN+"\n<i>"+brand.Company+" · "+brand.Website+"</i>\n\nیکی از گزینه‌ها را انتخاب کنید:", markup)
}

func (b *Bot) onMessage(m *message) {
	if m.Chat.Type != "private" || m.From == nil {
		return
	}
	b.bindAdmin(m.Chat.ID, m.From)
	if b.isAdmin(m.From.ID) && strings.HasPrefix(m.Text, "/reply ") {
		b.adminSupportReply(m)
		return
	}
	if b.isAdmin(m.From.ID) && strings.HasPrefix(m.Text, "/close ") {
		b.adminSupportClose(m)
		return
	}
	if b.sellerName(m) || b.offerChannel(m) {
		return
	}
	switch {
	case strings.HasPrefix(m.Text, "/start"), strings.HasPrefix(m.Text, "/menu"):
		b.startParam(m)
		b.menu(m.Chat.ID)
	case strings.HasPrefix(m.Text, "/end"):
		id, err := b.st.OpenSupportForUser(m.From.ID)
		if err == nil {
			_ = b.st.CloseSupport(id)
			b.send(m.Chat.ID, "گفت‌وگوی پشتیبانی بسته شد.", kb(one("⬅️ منو", "menu")))
		} else {
			b.send(m.Chat.ID, "گفت‌وگوی بازی برای بستن وجود ندارد.", nil)
		}
	case strings.HasPrefix(m.Text, "/id"):
		msg := "Telegram ID شما: <code>" + strconv.FormatInt(m.From.ID, 10) + "</code>"
		if b.isAdmin(m.From.ID) {
			msg += "\n✅ شما ادمین این ربات هستید."
		} else if st, err := b.st.StaffByTG(m.From.ID); err == nil {
			msg += "\n✅ شما کارمند هستید (" + html.EscapeString(st.Username) + ")."
			msg += " رسید خریدها و تأیید آن‌ها فقط با مدیر اصلی است."
		} else {
			msg += "\nاین شناسه در لیست ادمین‌ها نیست. برای ادمین شدن، همین عدد را در پنل ← تنظیمات ← «آیدی تلگرام ادمین‌ها» بگذارید. اگر کارمند هستید، همین عدد را به مدیر بدهید تا به حساب کارمندی شما وصل کند."
		}
		b.send(m.Chat.ID, msg, nil)
	default:
		if id, err := b.st.OpenSupportForUser(m.From.ID); err == nil {
			b.forwardSupport(m, id)
			return
		}
		if len(m.Photo) > 0 || m.Document != nil {
			b.onReceipt(m)
			return
		}
		b.menu(m.Chat.ID)
	}
}

func (b *Bot) forwardSupport(m *message, ticketID int64) {
	admins := b.svc.AdminIDs()
	if len(admins) == 0 {
		b.send(m.Chat.ID, "پشتیبانی موقتاً در دسترس نیست؛ لطفاً بعداً تلاش کنید.", nil)
		return
	}
	for _, admin := range admins {
		b.send(admin, fmt.Sprintf("🆘 پیام پشتیبانی #%d از %s (%d)\nبرای پاسخ: /reply %d متن پاسخ | بستن: /close %d", ticketID, html.EscapeString(m.From.Username), m.From.ID, ticketID, ticketID), nil)
		err := b.copyMessage(admin, m.Chat.ID, m.MessageID)
		if err != nil {
			log.Printf("support copy ticket %d: %v", ticketID, err)
		}
	}
	b.send(m.Chat.ID, "پیام شما به پشتیبانی ارسال شد. برای پایان گفتگو /end را بفرستید.", nil)
}

func (b *Bot) copyMessage(to, from, messageID int64) error {
	return b.call("copyMessage", map[string]any{"chat_id": to, "from_chat_id": from, "message_id": messageID}, nil)
}

func (b *Bot) adminSupportReply(m *message) {
	parts := strings.SplitN(strings.TrimSpace(strings.TrimPrefix(m.Text, "/reply ")), " ", 2)
	if len(parts) != 2 || strings.TrimSpace(parts[1]) == "" {
		b.send(m.Chat.ID, "فرمت پاسخ: /reply شماره_تیکت متن پاسخ", nil)
		return
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		b.send(m.Chat.ID, "شماره تیکت نامعتبر است.", nil)
		return
	}
	tg, status, err := b.st.SupportTicket(id)
	if err != nil || status != "open" {
		b.send(m.Chat.ID, "تیکت باز پیدا نشد.", nil)
		return
	}
	b.send(tg, "💬 پاسخ پشتیبانی:\n"+html.EscapeString(parts[1]), nil)
	b.send(m.Chat.ID, fmt.Sprintf("پاسخ تیکت #%d ارسال شد.", id), nil)
}

func (b *Bot) adminSupportClose(m *message) {
	id, err := strconv.ParseInt(strings.TrimSpace(strings.TrimPrefix(m.Text, "/close ")), 10, 64)
	if err != nil || b.st.CloseSupport(id) != nil {
		b.send(m.Chat.ID, "تیکت باز پیدا نشد.", nil)
		return
	}
	tg, _, _ := b.st.SupportTicket(id)
	b.send(tg, "گفت‌وگوی پشتیبانی توسط اپراتور بسته شد.", nil)
	b.send(m.Chat.ID, fmt.Sprintf("تیکت #%d بسته شد.", id), nil)
}

// listPlans offers the plans on sale; for a renewal, only those that fit the service being renewed.
func (b *Bot) listPlans(chat int64, prefix string, renew *store.Client) {
	plans, err := b.st.Plans(true)
	if err == nil && renew == nil {
		plans = b.svc.ForSale(plans)
	}
	if err == nil && renew != nil {
		if plans = b.svc.PlansFor(plans, *renew); len(plans) == 0 {
			b.send(chat, "برای تمدید این سرویس فعلاً پلنی با همین تعداد لوکیشن نداریم؛ با پشتیبانی تماس بگیرید.", kb(one("🆘 پشتیبانی", "sup")))
			return
		}
	}
	if err != nil || len(plans) == 0 {
		b.send(chat, "در حال حاضر پلنی برای فروش موجود نیست.", nil)
		return
	}
	var rows [][]btn
	for _, p := range plans {
		vol := "نامحدود"
		if p.TotalGB > 0 {
			vol = fmt.Sprintf("%dGB", p.TotalGB)
		}
		days := "بدون انقضا"
		if p.Days > 0 {
			days = fmt.Sprintf("%d روز", p.Days)
		}
		rows = append(rows, one(fmt.Sprintf("%s | %s | %s | %s تومان", p.Name, vol, days, commas(p.Price)), prefix+strconv.FormatInt(p.ID, 10)))
	}
	rows = append(rows, one("⬅️ بازگشت", "menu"))
	b.send(chat, "پلن مورد نظر را انتخاب کنید:", kb(rows...))
}

func commas(n int64) string {
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func (b *Bot) createOrder(chat int64, from user, planID, clientID int64) {
	if _, _, err := b.svc.CreateOrder(from.ID, from.Username, planID, clientID); err != nil {
		if errors.Is(err, service.ErrPlanGone) {
			b.send(chat, "این پلن دیگر موجود نیست.", nil)
		} else if errors.Is(err, service.ErrTooManyOrders) {
			b.send(chat, "در زمان کوتاه سفارش‌های زیادی ثبت کرده‌اید؛ چند دقیقه بعد دوباره تلاش کنید.", nil)
		} else if errors.Is(err, service.ErrPlanTooSmall) {
			b.send(chat, "این پلن لوکیشن‌های کمتری از سرویس فعلی شما دارد؛ برای تمدید پلن دیگری انتخاب کنید.", nil)
		} else {
			log.Printf("create order: %v", err)
			b.send(chat, "خطایی رخ داد، دوباره تلاش کنید.", nil)
		}
	}
}

// PromptPayment sends the payment instructions for a new order. The service layer calls it, so an
// order made in the mini app reaches the buyer exactly like one made in the chat.
func (b *Bot) PromptPayment(o store.Order, p store.Plan) {
	pay := strings.TrimSpace(b.st.Setting("bot_card_info"))
	if pay == "" {
		pay = "اطلاعات پرداخت هنوز تنظیم نشده است؛ با پشتیبانی تماس بگیرید."
	}
	kind := "خرید"
	if o.ClientID != 0 {
		kind = "تمدید"
	}
	b.send(o.TgUserID, fmt.Sprintf("🧾 سفارش #%d (%s)\nپلن: %s\nمبلغ: <b>%s تومان</b>\n\n%s\n\nپس از پرداخت، <b>عکس رسید</b> را همین‌جا ارسال کنید.",
		o.ID, kind, html.EscapeString(p.Name), commas(p.Price), html.EscapeString(pay)),
		kb(one("❌ لغو سفارش", "cancel:"+strconv.FormatInt(o.ID, 10))))
}

// SendRenew sends a message with a "renew" button for one of the user's services.
func (b *Bot) SendRenew(chat int64, text string, clientID int64) {
	b.send(chat, text, kb(one("🔄 تمدید سرویس", "renew:"+strconv.FormatInt(clientID, 10))))
}

func (b *Bot) onReceipt(m *message) {
	o, err := b.st.LatestPendingOrder(m.From.ID)
	if err != nil {
		b.send(m.Chat.ID, "سفارش بازی برای شما وجود ندارد. ابتدا از منو یک پلن انتخاب کنید.", kb(one("🛒 خرید سرویس", "buy")))
		return
	}
	if err := b.st.SetReceipt(o.ID, m.MessageID); err != nil {
		b.send(m.Chat.ID, "خطایی رخ داد، دوباره تلاش کنید.", nil)
		return
	}
	b.send(m.Chat.ID, "✅ رسید دریافت شد. پس از تأیید ادمین، سرویس برای شما ارسال می‌شود.", nil)
	caption := fmt.Sprintf("سفارش #%d\nکاربر: @%s (%d)\nپلن: %s\nمبلغ: %s تومان", o.ID, m.From.Username, m.From.ID, o.PlanName, commas(o.Amount))
	if o.ClientID != 0 {
		caption += "\n(تمدید)"
	}
	if v, err := b.st.Seller(b.st.OrderSeller(o.ID)); err == nil {
		caption += "\nفروشنده: " + v.Name
	}
	markup := kb([]btn{{"✅ تأیید", "ap:" + strconv.FormatInt(o.ID, 10)}, {"❌ رد", "rj:" + strconv.FormatInt(o.ID, 10)}})
	admins := b.svc.OrderApprovers() // owners only: purchases are never a team right
	// With a receipts channel the receipt goes there; if that fails it reaches the managers as before, so none
	// gets lost. The buttons check who tapped them wherever they are.
	if ch := b.receiptChat(); ch != 0 {
		if b.stillPrivate(ch) && b.sendReceipt(ch, m, caption, markup) {
			return
		}
		log.Printf("order %d: the receipts channel did not take the receipt; sending it to the managers", o.ID)
	}
	if len(admins) == 0 {
		log.Printf("order %d needs approval but bot_admin_ids is empty", o.ID)
	}
	for _, a := range admins {
		if !b.sendReceipt(a, m, caption, markup) {
			b.send(a, html.EscapeString(caption)+"\n⚠️ ارسال فایل رسید ناموفق بود.", markup)
		}
	}
}

// sendReceipt copies the receipt to a chat; copyMessage can fail on restricted media, then the file id is used.
func (b *Bot) sendReceipt(to int64, m *message, caption string, markup any) bool {
	err := b.call("copyMessage", map[string]any{"chat_id": to, "from_chat_id": m.Chat.ID, "message_id": m.MessageID,
		"caption": caption, "reply_markup": markup}, nil)
	return err == nil || b.forwardReceiptFallback(to, m, html.EscapeString(caption), markup)
}

func (b *Bot) forwardReceiptFallback(admin int64, m *message, caption string, markup any) bool {
	var method string
	var payload map[string]any
	if len(m.Photo) > 0 {
		var photo struct {
			FileID string `json:"file_id"`
		}
		if json.Unmarshal(m.Photo[len(m.Photo)-1], &photo) != nil || photo.FileID == "" {
			return false
		}
		method = "sendPhoto"
		payload = map[string]any{"chat_id": admin, "photo": photo.FileID, "caption": caption, "reply_markup": markup, "parse_mode": "HTML"}
	} else if m.Document != nil {
		var doc struct {
			FileID string `json:"file_id"`
		}
		if json.Unmarshal(*m.Document, &doc) != nil || doc.FileID == "" {
			return false
		}
		method = "sendDocument"
		payload = map[string]any{"chat_id": admin, "document": doc.FileID, "caption": caption, "reply_markup": markup, "parse_mode": "HTML"}
	} else {
		return false
	}
	if err := b.call(method, payload, nil); err != nil {
		log.Printf("receipt fallback %s: %v", method, err)
		return false
	}
	return true
}

func (b *Bot) myServices(chat int64, tg int64) {
	cs, err := b.st.Clients("tg_user_id=?", tg)
	if err != nil || len(cs) == 0 {
		b.send(chat, "هنوز سرویسی ندارید.", kb(one("🛒 خرید سرویس", "buy"), one("⬅️ بازگشت", "menu")))
		return
	}
	now := time.Now().Unix()
	for _, c := range cs {
		if c.Shared && !c.Lead {
			continue // the other locations of this customer share this service's link and quota
		}
		used := float64(c.Used()) / (1 << 30)
		vol := "نامحدود"
		if c.TotalBytes > 0 {
			vol = fmt.Sprintf("%.2f / %.0f GB", used, float64(c.TotalBytes)/(1<<30))
			if c.GroupSize > 1 {
				vol += fmt.Sprintf(" (مشترک بین %d لوکیشن)", c.GroupSize)
			}
		} else {
			vol = fmt.Sprintf("%.2f GB مصرف‌شده (نامحدود)", used)
		}
		exp := "نامحدود"
		if c.Expiry > 0 {
			d := (c.Expiry - now) / 86400
			exp = time.Unix(c.Expiry, 0).Format("2006-01-02")
			if d >= 0 {
				exp += fmt.Sprintf(" (%d روز مانده)", d)
			} else {
				exp += " (منقضی)"
			}
		}
		state := "🟢 فعال"
		if !xray.Eligible(c, now) {
			state = "🔴 غیرفعال/تمام‌شده"
		}
		b.send(chat, fmt.Sprintf("%s\nحجم: %s\nانقضا: %s\n\nلینک اشتراک:\n<code>%s</code>",
			state, vol, exp, html.EscapeString(b.svc.SubURL(c.SubID))),
			kb([]btn{{"📷 QR کد", "qr:" + strconv.FormatInt(c.ID, 10)}, {"🔄 تمدید", "renew:" + strconv.FormatInt(c.ID, 10)}}))
	}
}

// ---------- callbacks ----------

func (b *Bot) onCallback(cb *callback) {
	if cb.Message == nil {
		return
	}
	chat := cb.Message.Chat.ID
	b.bindAdmin(cb.From.ID, &cb.From) // never into the channel the button may sit in
	ack := func(text string) {
		_ = b.call("answerCallbackQuery", map[string]any{"callback_query_id": cb.ID, "text": text}, nil)
	}
	data := cb.Data
	if cb.Message.Chat.Type == "channel" && !strings.HasPrefix(data, "ap:") && !strings.HasPrefix(data, "rj:") {
		ack("") // a channel only carries the approve and reject buttons
		return
	}
	if strings.HasPrefix(data, "sel") {
		if data == "sel" || data == "seln" {
			delete(b.names, cb.From.ID)
		}
		b.onSellerCallback(cb, ack)
		return
	}
	delete(b.names, cb.From.ID) // another button means the seller moved on
	if data == "rcoff" || strings.HasPrefix(data, "rcset:") {
		b.onChannelCallback(cb, ack)
		return
	}
	arg := func() int64 {
		i := strings.LastIndex(data, ":")
		n, _ := strconv.ParseInt(data[i+1:], 10, 64)
		return n
	}
	switch {
	case data == "menu":
		ack("")
		b.menu(chat)
	case data == "buy":
		ack("")
		b.listPlans(chat, "plan:", nil)
	case data == "my":
		ack("")
		b.myServices(chat, cb.From.ID)
	case data == "sup":
		ack("")
		id, err := b.st.OpenSupport(cb.From.ID, cb.From.Username)
		if err != nil {
			b.send(chat, "ایجاد گفت‌وگو ممکن نشد؛ دوباره تلاش کنید.", nil)
			return
		}
		t := strings.TrimSpace(b.st.Setting("support_text"))
		if t == "" {
			t = "پیام خود را ارسال کنید تا اپراتور پاسخ دهد."
		}
		b.send(chat, html.EscapeString(t)+fmt.Sprintf("\n\nشماره پیگیری: #%d\nبرای پایان گفتگو /end را بفرستید.", id), kb(one("⬅️ بازگشت به منو", "menu")))
	case strings.HasPrefix(data, "plan:"):
		ack("")
		b.createOrder(chat, cb.From, arg(), 0)
	case strings.HasPrefix(data, "qr:"):
		c, err := b.st.Client(arg())
		if err != nil || c.TgUserID != cb.From.ID { // users may only see their own services
			ack("سرویس پیدا نشد")
			return
		}
		png, err := b.svc.SubQR(c.SubID)
		if err != nil {
			ack("QR در دسترس نیست")
			return
		}
		ack("")
		b.SendPhoto(chat, png, "QR کد اشتراک — با برنامه اسکن کنید")
	case strings.HasPrefix(data, "renew:"):
		cid := arg()
		c, err := b.st.Client(cid)
		if err != nil || c.TgUserID != cb.From.ID { // users may only renew their own services
			ack("سرویس پیدا نشد")
			return
		}
		ack("")
		b.listPlans(chat, "rplan:"+strconv.FormatInt(cid, 10)+":", &c)
	case strings.HasPrefix(data, "rplan:"):
		parts := strings.Split(data, ":")
		if len(parts) != 3 {
			return
		}
		cid, _ := strconv.ParseInt(parts[1], 10, 64)
		pid, _ := strconv.ParseInt(parts[2], 10, 64)
		c, err := b.st.Client(cid)
		if err != nil || c.TgUserID != cb.From.ID {
			ack("سرویس پیدا نشد")
			return
		}
		ack("")
		b.createOrder(chat, cb.From, pid, cid)
	case strings.HasPrefix(data, "cancel:"):
		o, err := b.st.Order(arg())
		if err == nil && o.TgUserID == cb.From.ID {
			_, _ = b.st.Transition(o.ID, []string{"pending"}, "cancelled")
		}
		ack("لغو شد")
	case strings.HasPrefix(data, "ap:"), strings.HasPrefix(data, "rj:"):
		actor, allowed := b.svc.ApproverFor(cb.From.ID)
		if !allowed {
			ack("دسترسی ندارید")
			return
		}
		id := arg()
		o, _ := b.st.Order(id)
		var err error
		verb, action := "تأیید", "order.approve"
		if strings.HasPrefix(data, "ap:") {
			_, err = b.svc.ApproveOrder(id)
		} else {
			verb, action = "رد", "order.reject"
			err = b.svc.RejectOrder(id)
		}
		switch {
		case errors.Is(err, service.ErrNotPending):
			ack("این سفارش قبلاً بررسی شده")
		case err != nil:
			log.Printf("order %d: %v", id, err)
			ack("خطا: " + err.Error())
		default:
			b.svc.Record(actor, action, fmt.Sprintf("#%d %s %d", id, o.PlanName, o.Amount))
			ack(verb + " شد")
			note := fmt.Sprintf("سفارش #%d %s شد ✔️ (توسط %d)", id, verb, cb.From.ID)
			if !b.markReviewed(cb.Message, note) {
				b.send(chat, note, nil)
			}
		}
	}
}
