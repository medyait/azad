package bot

import (
	"errors"
	"fmt"
	"html"
	"log"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"azad/internal/brand"
	"azad/internal/service"
	"azad/internal/store"
	"azad/internal/xray"
)

func id64(n int64) string { return strconv.FormatInt(n, 10) }

// menu is the customer's home screen. In a private chat the chat id is the person's id.
func (b *Bot) menu(chat int64) {
	rows := [][]btn{
		{{Text: "🚀 خرید سرویس جدید", Data: "buy", Style: "success"}},
		{{Text: "📲 سرویس‌های من", Data: "my"}, {Text: "♻️ تمدید سرویس", Data: "renews"}},
	}
	if b.svc.TrialRefusal(chat) == nil {
		rows = append(rows, one("🧪 اکانت تست رایگان", "trial"))
	}
	rows = append(rows,
		[]btn{{Text: "💡 آموزش استفاده", Data: "help"}, {Text: "💰 تعرفهٔ سرویس‌ها", Data: "price"}},
		one("👨🏻‍💻 تماس با پشتیبانی", "sup"))
	if _, ok := b.seller(chat); ok {
		rows = append(rows, one("👤 پنل فروشنده", "sel"))
	}
	markup := kb(rows...)
	if u := b.svc.AppURL(); u != "" {
		markup = kbApp(u, "📱 مینی‌اپ", rows...)
	}
	b.send(chat, "به <b>"+brand.Name+"</b> خوش آمدید 👋\n"+brand.SloganFA+"\n"+brand.SloganCKB+"\n"+brand.SloganEN+"\n<i>"+brand.Company+" · "+brand.Website+"</i>\n\nیکی از گزینه‌ها را انتخاب کنید:", markup)
}

func planLine(p store.Plan) string {
	vol := "حجم نامحدود"
	if p.TotalGB > 0 {
		vol = fmt.Sprintf("%d گیگابایت", p.TotalGB)
	}
	days := "بدون انقضا"
	if p.Days > 0 {
		days = fmt.Sprintf("%d روز", p.Days)
	}
	return vol + " · " + days
}

// tariffs lists what is for sale, to read before deciding.
func (b *Bot) tariffs(chat int64) {
	plans, err := b.st.Plans(true)
	if err == nil {
		plans = b.svc.ForSale(plans)
	}
	if err != nil || len(plans) == 0 {
		b.send(chat, "در حال حاضر پلنی برای فروش موجود نیست.", kb(one("⬅️ بازگشت", "menu")))
		return
	}
	var t strings.Builder
	t.WriteString("💰 <b>تعرفهٔ سرویس‌ها</b>\n")
	for _, p := range plans {
		line := fmt.Sprintf("\n▫️ <b>%s</b>\n%s · %s تومان\n", html.EscapeString(p.Name), planLine(p), commas(p.Price))
		if utf8.RuneCountInString(t.String())+utf8.RuneCountInString(line) > 3800 { // one Telegram message
			break
		}
		t.WriteString(line)
	}
	b.send(chat, t.String(), kb([]btn{{Text: "🚀 خرید سرویس", Data: "buy", Style: "success"}, {Text: "⬅️ بازگشت", Data: "menu"}}))
}

// services returns the customer's services, one per subscription.
func (b *Bot) services(tg int64) ([]store.Client, error) {
	all, err := b.st.Clients("tg_user_id=?", tg)
	if err != nil {
		return nil, err
	}
	out := all[:0]
	for _, c := range all {
		if c.Shared && !c.Lead {
			continue // the other locations of this customer share this service's link and quota
		}
		out = append(out, c)
	}
	return out, nil
}

func gbText(n int64) string {
	return strings.TrimSuffix(strings.TrimSuffix(fmt.Sprintf("%.2f", float64(n)/(1<<30)), "0"), ".0")
}

func volumeText(c store.Client) string {
	if c.TotalBytes <= 0 {
		return "نامحدود (" + gbText(c.Used()) + " مصرف)"
	}
	left := c.TotalBytes - c.Used()
	if left <= 0 {
		return "تمام شده"
	}
	if c.TotalBytes < 1<<30 { // test accounts: "500 MB" reads better than "0.49 GB"
		return fmt.Sprintf("%d از %d مگ", left>>20, c.TotalBytes>>20)
	}
	return gbText(left) + " از " + gbText(c.TotalBytes) + " گیگ"
}

func timeText(exp, now int64) string {
	switch left := exp - now; {
	case exp <= 0:
		return "نامحدود"
	case left <= 0:
		return "منقضی"
	case left < 3600:
		return "کمتر از ۱ ساعت"
	case left < 48*3600:
		return fmt.Sprintf("%d ساعت", left/3600)
	default:
		return fmt.Sprintf("%d روز", left/86400)
	}
}

func (b *Bot) renewList(chat, tg int64) {
	cs, err := b.services(tg)
	if err != nil {
		b.send(chat, "خطایی رخ داد، دوباره تلاش کنید.", nil)
		return
	}
	now := time.Now().Unix()
	var rows [][]btn
	for i, c := range cs {
		if c.Trial || len(rows) == 40 {
			continue
		}
		rows = append(rows, one(fmt.Sprintf("♻️ سرویس %d · %s · %s", i+1, timeText(c.Expiry, now), volumeText(c)), "renew:"+id64(c.ID)))
	}
	if len(rows) == 0 {
		b.send(chat, "سرویسی برای تمدید ندارید.", kb([]btn{{Text: "🚀 خرید سرویس", Data: "buy", Style: "success"}, {Text: "⬅️ بازگشت", Data: "menu"}}))
		return
	}
	rows = append(rows, one("⬅️ بازگشت", "menu"))
	b.send(chat, "کدام سرویس را تمدید کنم؟", kb(rows...))
}

func (b *Bot) myServices(chat int64, tg int64) {
	cs, err := b.services(tg)
	if err != nil || len(cs) == 0 {
		b.send(chat, "هنوز سرویسی ندارید.", kb(one("🚀 خرید سرویس", "buy"), one("⬅️ بازگشت", "menu")))
		return
	}
	for i, c := range cs {
		b.serviceCard(chat, i+1, c)
	}
}

// serviceCard shows one service: the link to copy, and a two-column table of buttons under it. In a row the
// value is on the left and its name on the right, which reads in order for a right-to-left reader.
func (b *Bot) serviceCard(chat int64, n int, c store.Client) {
	now := time.Now().Unix()
	state := "🟢 فعال"
	if !xray.Eligible(c, now) {
		state = "🔴 غیرفعال"
	} else if c.InboundID == 0 {
		state = "🟠 فعلاً سروری ندارد"
	}
	id := id64(c.ID)
	cell := func(value, name string) []btn { return []btn{{Text: value, Data: "noop"}, {Text: name, Data: "noop"}} }
	title := fmt.Sprintf("📲 <b>سرویس %d</b>", n)
	if c.Trial {
		title = "🧪 <b>اکانت تست</b>"
	}
	if c.GroupSize > 1 {
		title += fmt.Sprintf(" (%d لوکیشن)", c.GroupSize)
	}
	rows := [][]btn{
		cell(timeText(c.Expiry, now), "⏳ زمان مانده"),
		cell(volumeText(c), "📦 حجم مانده"),
		cell(state, "📶 وضعیت"),
		{{Text: "📷 QR کد", Data: "qr:" + id}, {Text: "📄 دریافت کانفیگ‌ها", Data: "cfg:" + id}},
	}
	if c.Trial {
		rows = append(rows, []btn{{Text: "🚀 خرید سرویس", Data: "buy", Style: "success"}})
	} else {
		rows = append(rows, one("♻️ تمدید سرویس", "renew:"+id))
	}
	rows = append(rows, one("💡 آموزش نصب", "help"))
	text := title
	if c.Expiry > 0 {
		text += "\nپایان: " + time.Unix(c.Expiry, 0).Format("2006-01-02")
	}
	if v := b.st.Setting("sub_announce"); v != "" {
		text += "\n\n📢 " + html.EscapeString(v)
	}
	text += "\n\nلینک اشتراک (برای کپی روی آن بزنید):\n<code>" + html.EscapeString(b.svc.SubURL(c.SubID)) + "</code>"
	b.send(chat, text, kb(rows...))
}

// configs sends the direct links, for apps that cannot use a subscription.
func (b *Bot) configs(chat int64, c store.Client) {
	links, err := b.svc.DirectLinks(c.SubID)
	if err != nil {
		log.Printf("configs of client %d: %v", c.ID, err)
	}
	if len(links) == 0 {
		b.send(chat, "کانفیگی برای این سرویس در دسترس نیست. اگر سرویس شما تمام شده، تمدیدش کنید؛ وگرنه به پشتیبانی پیام بدهید.", nil)
		return
	}
	const limit = 3800 // Telegram takes 4096 characters; the rest is room for the tags
	text := "📄 کانفیگ‌ها (برای کپی روی هر کدام بزنید):"
	for _, l := range links {
		if utf8.RuneCountInString(text)+utf8.RuneCountInString(l) > limit {
			b.send(chat, text, nil)
			text = ""
		}
		text += "\n\n<code>" + html.EscapeString(l) + "</code>"
	}
	b.send(chat, text, nil)
}

func (b *Bot) help(chat int64) {
	var rows [][]btn
	for i, t := range service.Tutorials {
		if i%2 == 0 {
			rows = append(rows, nil)
		}
		rows[len(rows)-1] = append(rows[len(rows)-1], btn{Text: t.Title, Data: "tut:" + t.Key})
	}
	rows = append(rows, one("⬅️ بازگشت", "menu"))
	b.send(chat, "💡 دستگاه شما چیست؟", kb(rows...))
}

func (b *Bot) tutorial(chat int64, key string) {
	text, ok := b.svc.TutorialText(key)
	if !ok {
		return
	}
	b.send(chat, html.EscapeString(text), kb([]btn{{Text: "📲 سرویس‌های من", Data: "my"}, {Text: "⬅️ دستگاه دیگر", Data: "help"}}))
}

// trial makes the one free test account of a Telegram user and shows it.
func (b *Bot) trial(chat int64, from user) {
	c, err := b.svc.StartTrial(from.ID, from.Username)
	if err != nil {
		msg := "خطایی رخ داد، دوباره تلاش کنید."
		switch {
		case errors.Is(err, service.ErrTrialOff):
			msg = "اکانت تست فعلاً فعال نیست."
		case errors.Is(err, service.ErrTrialUsed):
			msg = "هر حساب تلگرام فقط یک بار می‌تواند اکانت تست بگیرد."
		case errors.Is(err, service.ErrTrialCustomer):
			msg = "اکانت تست برای مشتری‌های جدید است."
		case errors.Is(err, service.ErrTrialFull):
			msg = "اکانت‌های تست امروز تمام شده است؛ فردا دوباره امتحان کنید."
		default:
			log.Printf("trial: %v", err)
		}
		b.send(chat, msg, kb(one("⬅️ منو", "menu")))
		return
	}
	b.send(chat, "✅ اکانت تست شما آماده شد. برای وصل شدن «آموزش نصب» را بزنید.", nil)
	b.serviceCard(chat, 1, c)
}
