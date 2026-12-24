package service

import "strings"

// Tutorial is the installation guide for one kind of device. The owner can replace each text in the panel
// (setting "tut_<key>"); an empty setting means the built-in text below.
type Tutorial struct{ Key, Title, Text string }

// MaxTutorial keeps a guide inside one Telegram message.
const MaxTutorial = 3500

var Tutorials = []Tutorial{
	{"android", "📱 اندروید", `📱 نصب روی اندروید (v2rayNG)

۱. برنامهٔ v2rayNG را از صفحهٔ رسمی آن نصب کنید:
github.com/2dust/v2rayNG/releases
۲. در ربات «سرویس‌های من» را بزنید و روی لینک اشتراک بزنید تا کپی شود.
۳. در برنامه: منوی ☰ ← Subscription group setting ← دکمهٔ ➕
۴. در Remarks یک اسم بنویسید، لینک را در URL بچسبانید و ذخیره کنید.
۵. به صفحهٔ اصلی برگردید: منوی ⋮ ← Update subscription
۶. یک سرور را انتخاب کنید و دکمهٔ اتصال پایین صفحه را بزنید. بار اول اجازهٔ VPN را قبول کنید.

اگر وصل نشد، دوباره Update subscription را بزنید.`},
	{"ios", "🍏 آیفون", `🍏 نصب روی آیفون و آیپد

۱. از App Store یکی از این برنامه‌ها را نصب کنید: Streisand، V2Box یا Happ. اگر پیدا نشد، فروشگاه کشور Apple ID شما آن را ندارد.
۲. در ربات «سرویس‌های من» را بزنید و لینک اشتراک را کپی کنید.
۳. در برنامه دکمهٔ ➕ را بزنید و افزودن از کلیپ‌بورد (Clipboard) را انتخاب کنید.
۴. یک سرور را انتخاب کنید و Connect را بزنید. بار اول اجازهٔ VPN را قبول کنید.`},
	{"windows", "🖥 ویندوز", `🖥 نصب روی ویندوز (v2rayN)

۱. برنامهٔ v2rayN را از صفحهٔ رسمی آن دانلود و باز کنید:
github.com/2dust/v2rayN/releases
۲. لینک اشتراک را از «سرویس‌های من» کپی کنید.
۳. در برنامه: Subscription group ← Subscription group settings ← Add
۴. لینک را در URL بچسبانید و تأیید کنید.
۵. Subscription group ← Update subscription without proxy
۶. یک سرور را انتخاب کنید، Enter بزنید و System proxy را روشن کنید.`},
	{"other", "🧩 برنامه‌های دیگر", `🧩 برنامه‌های دیگر

هر برنامه‌ای که لینک اشتراک (Subscription) و VLESS / Reality را پشتیبانی کند کار می‌کند.
۱. لینک اشتراک را از «سرویس‌های من» کپی کنید یا QR آن را اسکن کنید.
۲. آن را به عنوان Subscription اضافه کنید و یک بار به‌روزرسانی کنید.
۳. اگر برنامه اشتراک ندارد، از دکمهٔ «دریافت کانفیگ‌ها» لینک تکی را بردارید.`},
}

// TutorialText is what customers get for a device kind: the owner's own text, or the built-in one.
func (s *Service) TutorialText(key string) (string, bool) {
	for _, t := range Tutorials {
		if t.Key != key {
			continue
		}
		if own := strings.TrimSpace(s.St.Setting("tut_" + key)); own != "" {
			return own, true
		}
		return t.Text, true
	}
	return "", false
}
