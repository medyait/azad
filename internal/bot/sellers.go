package bot

// The seller's corner of the bot (their customers, their wallet) and the private channel receipts can go to.
// Everything here is decided by the Telegram id of the person who tapped or wrote, never by what a button says.

import (
	"errors"
	"fmt"
	"html"
	"log"
	"strconv"
	"strings"
	"time"

	"azad/internal/service"
	"azad/internal/store"
	"azad/internal/xray"
)

const (
	sellerPage  = 8
	nameTimeout = 10 * time.Minute
)

type naming struct {
	gb    int
	until time.Time
}

// seller is the enabled seller account of a Telegram user.
func (b *Bot) seller(tg int64) (store.Seller, bool) {
	v, err := b.st.SellerByTG(tg)
	return v, err == nil && v.Enable
}

func (b *Bot) sellerLink(v store.Seller) string {
	if b.svc.BotName == nil {
		return ""
	}
	name, err := b.svc.BotName()
	if err != nil || name == "" {
		return ""
	}
	return "https://t.me/" + name + "?start=s_" + v.Code
}

// startParam handles "/start s_<code>", a seller's customer link.
func (b *Bot) startParam(m *message) {
	f := strings.Fields(m.Text)
	if len(f) == 2 && f[0] == "/start" && strings.HasPrefix(f[1], "s_") {
		b.svc.BindByLink(strings.TrimPrefix(f[1], "s_"), m.From.ID, m.From.Username)
	}
}

func (b *Bot) sellerHome(chat int64, v store.Seller) {
	t, err := b.st.Totals(v.ID, service.MonthStart(time.Now()))
	if err != nil {
		b.send(chat, "خطایی رخ داد، دوباره تلاش کنید.", nil)
		return
	}
	text := fmt.Sprintf("👤 <b>%s</b>\n\n👛 موجودی کیف: <b>%s گیگ</b>\nسهم شما از هر فروش: %d%%\n\nاین ماه میلادی: %d فروش، %s گیگ، %s تومان\nکل پورسانت: %s گیگ · مصرف از کیف: %s گیگ · هدیه/اصلاح: %s گیگ\nمشتری‌های ثبت‌شده: %d",
		html.EscapeString(v.Name), service.GBText(t.Balance), v.Percent, t.MonthSales, service.GBText(t.MonthBytes), commas(t.MonthAmount),
		service.GBText(t.Earned), service.GBText(t.Spent), service.GBText(t.Adjusted), t.Customers)
	if l := b.sellerLink(v); l != "" {
		text += "\n\nلینک مشتری‌های شما:\n<code>" + html.EscapeString(l) + "</code>"
	}
	b.send(chat, text, kb(one("👥 مشتری‌های من", "selc:0"), one("➕ اکانت جدید از کیف", "seln"), one("⬅️ منو", "menu")))
}

func clientLabel(c store.Client) string {
	if c.Note != "" {
		return c.Note
	}
	return c.Email
}

func clientState(c store.Client, now int64) string {
	if xray.Eligible(c, now) {
		return "🟢"
	}
	return "🔴"
}

func (b *Bot) sellerCustomers(chat int64, v store.Seller, page int) {
	cs, err := b.st.SellerClients(v.ID)
	if err != nil || len(cs) == 0 {
		b.send(chat, "هنوز مشتری‌ای با سرویس ندارید.", kb(one("⬅️ بازگشت", "sel")))
		return
	}
	page = min(max(page, 0), (len(cs)-1)/sellerPage)
	now := time.Now().Unix()
	var rows [][]btn
	for _, c := range cs[page*sellerPage : min(len(cs), (page+1)*sellerPage)] {
		vol := "نامحدود"
		if c.TotalBytes > 0 {
			vol = service.GBText(min(c.Used(), c.TotalBytes)) + "/" + service.GBText(c.TotalBytes) + " GB"
		}
		rows = append(rows, one(clientState(c, now)+" "+clientLabel(c)+" · "+vol, "selv:"+strconv.FormatInt(c.ID, 10)))
	}
	var nav []btn
	if page > 0 {
		nav = append(nav, btn{Text: "‹ قبلی", Data: "selc:" + strconv.Itoa(page-1)})
	}
	if (page+1)*sellerPage < len(cs) {
		nav = append(nav, btn{Text: "بعدی ›", Data: "selc:" + strconv.Itoa(page+1)})
	}
	if len(nav) > 0 {
		rows = append(rows, nav)
	}
	rows = append(rows, one("⬅️ بازگشت", "sel"))
	b.send(chat, fmt.Sprintf("مشتری‌ها: %d", len(cs)), kb(rows...))
}

func (b *Bot) sellerCustomer(chat int64, v store.Seller, c store.Client) {
	now := time.Now().Unix()
	vol := "نامحدود"
	if c.TotalBytes > 0 {
		vol = service.GBText(c.Used()) + " از " + service.GBText(c.TotalBytes) + " گیگ مصرف شده"
	}
	exp := "بدون تاریخ"
	if c.Expiry > 0 {
		exp = time.Unix(c.Expiry, 0).Format("2006-01-02")
		if c.Expiry <= now {
			exp += " (منقضی)"
		}
	}
	id := strconv.FormatInt(c.ID, 10)
	var rows [][]btn
	if c.TotalBytes > 0 {
		rows = append(rows, one("➕ شارژ از کیف", "selt:"+id))
	}
	if b.st.MadeBySeller(v.ID, c.ID) {
		rows = append(rows, one("🔗 لینک اشتراک", "selq:"+id))
	}
	rows = append(rows, one("⬅️ لیست مشتری‌ها", "selc:0"))
	b.send(chat, fmt.Sprintf("%s <b>%s</b>\n%s\nانقضا: %s", clientState(c, now), html.EscapeString(clientLabel(c)), vol, exp), kb(rows...))
}

// volumes offers round amounts that the wallet covers, and all of it.
func volumes(balance int64, prefix string) [][]btn {
	all := int(min(balance>>30, service.MaxWalletGB))
	var row []btn
	var rows [][]btn
	for _, n := range []int{1, 5, 10, 20, 50, 100} {
		if n >= all {
			break
		}
		row = append(row, btn{Text: strconv.Itoa(n) + " گیگ", Data: prefix + strconv.Itoa(n)})
		if len(row) == 3 {
			rows, row = append(rows, row), nil
		}
	}
	if len(row) > 0 {
		rows = append(rows, row)
	}
	if all > 0 {
		rows = append(rows, one(fmt.Sprintf("همهٔ موجودی (%d گیگ)", all), prefix+strconv.Itoa(all)))
	}
	return rows
}

func (b *Bot) pickVolume(chat int64, v store.Seller, prefix, title, back string) {
	bal, err := b.st.Balance(v.ID)
	if err != nil || bal < 1<<30 {
		b.send(chat, fmt.Sprintf("موجودی کیف شما %s گیگ است و کمتر از ۱ گیگ نمی‌شود استفاده کرد.", service.GBText(bal)), kb(one("⬅️ بازگشت", back)))
		return
	}
	b.send(chat, title, kb(append(volumes(bal, prefix), one("⬅️ بازگشت", back))...))
}

// onSellerCallback handles the sel… buttons. Only a seller in their own private chat gets anywhere.
func (b *Bot) onSellerCallback(cb *callback, ack func(string)) {
	chat := cb.Message.Chat.ID
	v, ok := b.seller(cb.From.ID)
	if !ok || chat != cb.From.ID {
		ack("دسترسی ندارید")
		return
	}
	parts := strings.Split(cb.Data, ":")
	num := func(i int) int64 {
		if i >= len(parts) {
			return 0
		}
		n, _ := strconv.ParseInt(parts[i], 10, 64)
		return n
	}
	own := func() (store.Client, bool) {
		c, err := b.st.SellerClient(v.ID, num(1))
		if err != nil {
			ack("سرویس پیدا نشد")
			return c, false
		}
		return c, true
	}
	switch parts[0] {
	case "sel":
		ack("")
		b.sellerHome(chat, v)
	case "selc":
		ack("")
		b.sellerCustomers(chat, v, int(num(1)))
	case "selv":
		if c, ok := own(); ok {
			ack("")
			b.sellerCustomer(chat, v, c)
		}
	case "selq":
		c, ok := own()
		if !ok {
			return
		}
		if !b.st.MadeBySeller(v.ID, c.ID) { // a customer's own link belongs to the customer
			ack("لینک این مشتری دست خودش است")
			return
		}
		ack("")
		b.sendAccount(chat, c)
	case "seln":
		ack("")
		b.pickVolume(chat, v, "selm:", "چند گیگ؟ اعتبار اکانت "+strconv.Itoa(service.WalletDays)+" روز است.", "sel")
	case "selm":
		gb := int(num(1))
		ack("")
		b.names[cb.From.ID] = naming{gb: gb, until: time.Now().Add(nameTimeout)}
		b.send(chat, fmt.Sprintf("اسم مشتری برای اکانت %d گیگ را بفرستید.", gb), kb(one("لغو", "sel")))
	case "selt":
		if c, ok := own(); ok {
			ack("")
			id := strconv.FormatInt(c.ID, 10)
			title := "چند گیگ به این سرویس اضافه شود؟ تاریخ انقضا عوض نمی‌شود."
			if c.Expiry > 0 && c.Expiry <= time.Now().Unix() {
				title = fmt.Sprintf("این سرویس منقضی شده. با شارژ، %d روز دیگر فعال می‌شود و فقط حجم جدید را دارد.", service.WalletDays)
			}
			b.pickVolume(chat, v, "selg:"+id+":", title, "selv:"+id)
		}
	case "selg":
		key := [2]int64{chat, cb.Message.MessageID}
		if b.tapped[key] {
			ack("قبلاً انجام شد")
			return
		}
		if len(b.tapped) > 5000 {
			b.tapped = map[[2]int64]bool{}
		}
		b.tapped[key] = true // one keyboard charges once, however often it is tapped
		c, err := b.svc.SellerCharge(v.ID, num(1), int(num(2)))
		if err != nil {
			ack("")
			b.send(chat, sellerError(err), kb(one("⬅️ بازگشت", "sel")))
			return
		}
		ack("شارژ شد")
		b.sellerCustomer(chat, v, c)
	default:
		ack("")
	}
}

func sellerError(err error) string {
	switch {
	case errors.Is(err, store.ErrNotEnough):
		return "موجودی کیف کافی نیست."
	case errors.Is(err, service.ErrNotYours):
		return "این سرویس از مشتری‌های شما نیست."
	case errors.Is(err, service.ErrUnlimited):
		return "این سرویس محدودیت حجم ندارد."
	case errors.Is(err, service.ErrNoLocation):
		return "این سرویس فعلاً روی هیچ سروری نیست؛ به مدیر خبر بدهید."
	case errors.Is(err, service.ErrSwitchedOff):
		return "مدیر این سرویس را غیرفعال کرده است."
	case errors.Is(err, service.ErrChanged):
		return "این سرویس همین الان تغییر کرد (مثلاً تمدید شد). دوباره امتحان کنید."
	case errors.Is(err, service.ErrSellerOff):
		return "حساب فروشندگی شما غیرفعال است."
	}
	log.Printf("seller: %v", err)
	return "انجام نشد. به مدیر خبر بدهید."
}

func (b *Bot) sendAccount(chat int64, c store.Client) {
	b.send(chat, fmt.Sprintf("<b>%s</b>\nلینک اشتراک (برای مشتری بفرستید):\n<code>%s</code>", html.EscapeString(clientLabel(c)), html.EscapeString(b.svc.SubURL(c.SubID))), kb(one("⬅️ پنل فروشنده", "sel")))
	if png, err := b.svc.SubQR(c.SubID); err == nil {
		b.SendPhoto(chat, png, "QR کد اشتراک")
	}
}

// sellerName consumes the customer name a seller was asked for. It reports false when nothing was asked.
func (b *Bot) sellerName(m *message) bool {
	n, ok := b.names[m.From.ID]
	if !ok {
		return false
	}
	// a command, a photo or a file is something else (perhaps the seller's own receipt), not a name
	if strings.HasPrefix(m.Text, "/") || len(m.Photo) > 0 || m.Document != nil || time.Now().After(n.until) {
		delete(b.names, m.From.ID)
		return false
	}
	v, ok := b.seller(m.From.ID)
	if !ok {
		delete(b.names, m.From.ID)
		return false
	}
	name := service.CleanLabel(m.Text, 40)
	if name == "" {
		b.send(m.Chat.ID, "یک اسم متنی بفرستید.", kb(one("لغو", "sel")))
		return true
	}
	delete(b.names, m.From.ID)
	c, err := b.svc.SellerNewAccount(v.ID, n.gb, name)
	if err != nil {
		b.send(m.Chat.ID, sellerError(err), kb(one("⬅️ بازگشت", "sel")))
		return true
	}
	b.send(m.Chat.ID, fmt.Sprintf("✅ ساخته شد: %d گیگ، %d روز.", n.gb, service.WalletDays), nil)
	b.sendAccount(m.Chat.ID, c)
	return true
}

// ---------- receipts channel ----------

func (b *Bot) receiptChat() int64 {
	n, _ := strconv.ParseInt(b.st.Setting("receipt_chat_id"), 10, 64)
	return n
}

// stillPrivate is asked before every receipt: a channel can be made public after it was chosen.
func (b *Bot) stillPrivate(chat int64) bool {
	var info struct {
		Type     string `json:"type"`
		Username string `json:"username"`
	}
	err := b.call("getChat", map[string]any{"chat_id": chat}, &info)
	return err == nil && info.Type == "channel" && info.Username == ""
}

// offerChannel answers a manager who forwards a channel post to the bot.
func (b *Bot) offerChannel(m *message) bool {
	o := m.Forward
	if o == nil || o.Type != "channel" || o.Chat.ID == 0 || !b.isAdmin(m.From.ID) {
		return false
	}
	rows := [][]btn{one("🧾 رسیدها به این کانال بیایند", "rcset:"+strconv.FormatInt(o.Chat.ID, 10))}
	if b.receiptChat() != 0 {
		rows = append(rows, one("رسیدها به چت خودم برگردند", "rcoff"))
	}
	b.send(m.Chat.ID, "کانال: <b>"+html.EscapeString(o.Chat.Title)+"</b>\nربات باید ادمین این کانال باشد.", kb(rows...))
	return true
}

// onChannelCallback sets or clears the receipts channel. Managers only, in their own chat.
func (b *Bot) onChannelCallback(cb *callback, ack func(string)) {
	chat := cb.Message.Chat.ID
	if !b.isAdmin(cb.From.ID) || chat != cb.From.ID {
		ack("دسترسی ندارید")
		return
	}
	actor := fmt.Sprintf("owner:tg%d", cb.From.ID)
	if cb.Data == "rcoff" {
		ack("")
		if err := b.st.SetSetting("receipt_chat_id", ""); err == nil {
			b.svc.Record(actor, "settings.receipt_chat_id", "off")
			b.send(chat, "از این به بعد رسیدها در همین چت می‌آیند.", nil)
		}
		return
	}
	id, err := strconv.ParseInt(strings.TrimPrefix(cb.Data, "rcset:"), 10, 64)
	if err != nil || id >= 0 {
		ack("")
		return
	}
	ack("")
	var info struct {
		Type     string `json:"type"`
		Username string `json:"username"`
	}
	if err := b.call("getChat", map[string]any{"chat_id": id}, &info); err != nil {
		b.send(chat, "ربات به این کانال دسترسی ندارد. اول ربات را ادمین کانال کنید و دوباره امتحان کنید.", nil)
		return
	}
	if info.Type != "channel" || info.Username != "" {
		b.send(chat, "❌ رسیدها اطلاعات مشتری دارند؛ فقط کانال <b>خصوصی</b> قبول می‌شود.", nil)
		return
	}
	if err := b.call("sendMessage", map[string]any{"chat_id": id, "text": "✅ از این به بعد رسیدهای خرید اینجا می‌آیند."}, nil); err != nil {
		b.send(chat, "ربات نمی‌تواند در کانال پیام بگذارد. دسترسی «ارسال پیام» را به ربات بدهید.", nil)
		return
	}
	if err := b.st.SetSetting("receipt_chat_id", strconv.FormatInt(id, 10)); err != nil {
		b.send(chat, "ذخیره نشد؛ دوباره تلاش کنید.", nil)
		return
	}
	b.svc.Record(actor, "settings.receipt_chat_id", strconv.FormatInt(id, 10))
	b.send(chat, "ثبت شد. دکمه‌های تأیید و رد فقط برای مدیر کار می‌کنند.", nil)
}

// markReviewed writes the decision on the receipt itself and takes its buttons away.
func (b *Bot) markReviewed(m *message, note string) bool {
	if m.Caption == "" || m.MessageID == 0 {
		return false
	}
	return b.call("editMessageCaption", map[string]any{"chat_id": m.Chat.ID, "message_id": m.MessageID, "caption": m.Caption + "\n\n" + note}, nil) == nil
}
