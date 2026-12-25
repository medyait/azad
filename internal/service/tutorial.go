package service

import "strings"

// Tutorial is the installation guide for one kind of device. The owner can replace each text in the panel
// (setting "tut_<key>"); an empty setting means the built-in text below.
type Tutorial struct{ Key, Title, Text string }

// MaxTutorial keeps a guide inside one Telegram message.
const MaxTutorial = 3500

var Tutorials = []Tutorial{
	{"android", "📱 اندروید · v2rayNG", `📱 نصب روی اندروید (v2rayNG)

۱. برنامهٔ v2rayNG را از صفحهٔ رسمی آن نصب کنید:
github.com/2dust/v2rayNG/releases
۲. در ربات «سرویس‌های من» را بزنید و روی لینک اشتراک بزنید تا کپی شود.
۳. در برنامه: منوی ☰ ← Subscription group setting ← دکمهٔ ➕
۴. در Remarks یک اسم بنویسید، لینک را در URL بچسبانید و ذخیره کنید.
۵. به صفحهٔ اصلی برگردید: منوی ⋮ ← Update subscription
۶. یک سرور را انتخاب کنید و دکمهٔ اتصال پایین صفحه را بزنید. بار اول اجازهٔ VPN را قبول کنید.

اگر وصل نشد، دوباره Update subscription را بزنید.`},
	{"hiddify_android", "📱 اندروید · Hiddify", `📱 نصب Hiddify روی اندروید

۱. برنامه را از Google Play نصب کنید (اسم: Hiddify). اگر فروشگاه در دسترس نیست، فایل APK را از صفحهٔ رسمی بگیرید:
github.com/hiddify/hiddify-app/releases/latest
(فایل Hiddify-Android-universal.apk)
۲. در ربات «سرویس‌های من» را بزنید و روی لینک اشتراک بزنید تا کپی شود.
۳. در Hiddify دکمهٔ + بالای صفحه را بزنید و Clipboard (کلیپ‌بورد) را انتخاب کنید.
۴. دکمهٔ بزرگ وسط صفحه را بزنید. بار اول اجازهٔ VPN را قبول کنید (OK).
۵. وقتی دکمه سبز شد، وصل هستید.

برای عوض کردن سرور: بعد از اتصال روی کارت زیر دکمه بزنید.
برای به‌روزرسانی: روی کارت اشتراک، دکمهٔ دو فلش را بزنید.`},
	{"ios", "🍏 آیفون · Streisand", `🍏 نصب روی آیفون و آیپد

۱. از App Store یکی از این برنامه‌ها را نصب کنید: Streisand، V2Box یا Happ. اگر پیدا نشد، فروشگاه کشور Apple ID شما آن را ندارد.
۲. در ربات «سرویس‌های من» را بزنید و لینک اشتراک را کپی کنید.
۳. در برنامه دکمهٔ ➕ را بزنید و افزودن از کلیپ‌بورد (Clipboard) را انتخاب کنید.
۴. یک سرور را انتخاب کنید و Connect را بزنید. بار اول اجازهٔ VPN را قبول کنید.`},
	{"hiddify_ios", "🍏 آیفون · Hiddify", `🍏 نصب Hiddify روی آیفون و آیپد

۱. از App Store برنامهٔ Hiddify Proxy & VPN را نصب کنید. اگر پیدا نشد، فروشگاه کشور Apple ID شما آن را ندارد.
۲. در ربات «سرویس‌های من» را بزنید و لینک اشتراک را کپی کنید.
۳. در Hiddify دکمهٔ + بالای صفحه را بزنید و Clipboard (کلیپ‌بورد) را انتخاب کنید. اگر آیفون اجازهٔ Paste خواست، قبول کنید.
۴. دکمهٔ بزرگ وسط صفحه را بزنید. بار اول Allow را بزنید و رمز گوشی را وارد کنید.
۵. وقتی دکمه سبز شد، وصل هستید.

برای به‌روزرسانی: روی کارت اشتراک، دکمهٔ دو فلش را بزنید.`},
	{"windows", "🖥 ویندوز · v2rayN", `🖥 نصب روی ویندوز (v2rayN)

۱. برنامهٔ v2rayN را از صفحهٔ رسمی آن دانلود و باز کنید:
github.com/2dust/v2rayN/releases
۲. لینک اشتراک را از «سرویس‌های من» کپی کنید.
۳. در برنامه: Subscription group ← Subscription group settings ← Add
۴. لینک را در URL بچسبانید و تأیید کنید.
۵. Subscription group ← Update subscription without proxy
۶. یک سرور را انتخاب کنید، Enter بزنید و System proxy را روشن کنید.`},
	{"hiddify_windows", "🖥 ویندوز · Hiddify", `🖥 نصب Hiddify روی ویندوز

۱. برنامه را از Microsoft Store (اسم: Hiddify) یا از صفحهٔ رسمی بگیرید و نصب کنید:
github.com/hiddify/hiddify-app/releases/latest
(فایل Hiddify-Windows-Setup-x64.Msix)
۲. لینک اشتراک را از «سرویس‌های من» کپی کنید.
۳. در Hiddify دکمهٔ + بالای صفحه را بزنید و Clipboard (کلیپ‌بورد) را انتخاب کنید.
۴. دکمهٔ بزرگ وسط صفحه را بزنید. اگر پرسید «Use VPN mode» را انتخاب کنید و اجازهٔ ویندوز را قبول کنید (Yes).
۵. وقتی دکمه سبز شد، وصل هستید.

اگر پیغام Missing privilege دیدید: برنامه را کامل ببندید (راست‌کلیک روی آیکن کنار ساعت ← Exit)، بعد راست‌کلیک روی Hiddify ← Run as administrator.`},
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
