<p align="center"><img src="assets/banner.svg" alt="Azad — Internet is everyone's right" width="100%"></p>

# Azad — آزاد

> **اینترنت حق همگان است**
> **ئینتەرنێت، مافی هەمووانە**
> *Internet is everyone's right*

**medyait** · طراحی و ساخت: **Saeed**

**نسخه فعلی: `v1.1.1`** · تاریخ انتشار: 2026-12-19 · [یادداشت تغییرات](CHANGELOG.md)

پنل مدیریت Xray شبیه x-ui با **بات فروش تلگرام یکپارچه**، بدون هیچ تبلیغ، با نصاب تک‌خطی، SSL خودکار و بکاپ/انتقال ساده.
ساخته‌شده با Go؛ خروجی یک باینری + Xray-core. دیتابیس: SQLite (یک فایل).

## نصب (روی هر سرور، از جمله EC2/Lightsail)
ریپو: `github.com/medyait/azad`

۱. **انتشار نسخه:** پروژه از Semantic Versioning استفاده می‌کند:
- اصلاح کوچک و رفع اشکال: افزایش PATCH، مانند `v1.1.1` به `v1.1.1`.
- قابلیت جدید یا تغییر عمده اما سازگار: افزایش MINOR، مانند `v1.1.1` به `v1.2.0`.
- تغییر ناسازگار در رابط/API/داده: افزایش MAJOR، مانند `v1.1.1` به `v2.0.0`.

شماره نسخه باید هم‌زمان در `VERSION`، بخش نسخه در `README.md` و ابتدای `CHANGELOG.md` به‌روزرسانی شود. مقدار نسخه باینری در زمان انتشار از تگ Git توسط GoReleaser تزریق می‌شود. برای انتشار، پس از ثبت تغییرات و اجرای تست‌ها، تگ را بسازید و Push کنید:
```bash
git tag -a v1.1.1 -m "AZAD v1.1.1"
git push origin v1.1.1
```
GitHub Actions باینری‌های amd64/arm64 و `checksums.txt` را در Releases می‌سازد. در انتشار بعدی، شماره نمونه بالا را با نسخه جدید جایگزین کنید.

۲. **نصب روی سرور** (اوبونتو/دبیان، با دسترسی root):
```bash
bash <(curl -Ls https://raw.githubusercontent.com/medyait/azad/main/install.sh) \
  --domain panel.example.com --email you@example.com --port 2053 \
  --bot-token "123:ABC" --admin-ids 111111111
```
بدون `--domain` پنل روی HTTP بالا می‌آید (رمز بدون رمزنگاری می‌رود!) و بعداً با `azad ssl --domain ...` گواهی بگیرید.
**AWS:** همان دستور را در User Data بگذارید (`deploy/aws-user-data.sh`) و در Security Group پورت‌های ۸۰، ۴۴۳، پورت پنل و پورت inboundها را باز کنید. نصاب هرجا اجرا شود همان نتیجه را می‌دهد، پس برای N سرور همان خط را تکرار کنید.

**اگر نسخهٔ قدیمی (با نام opsdesk) نصب است:** همان دستور بالا را بزنید. نصاب خودکار آن را به Azad منتقل می‌کند و **کاربران، پلن‌ها، سفارش‌ها، رمز ورود، کلیدها و تنظیمات حفظ می‌شوند** (داده‌های قدیمی در `/etc/opsdesk.migrated` نگه داشته می‌شود). دستور مدیریتی از `opsdesk` به `azad` تغییر می‌کند.
اگر از قبل Azad نصب است و دوباره نصاب را بزنید، رمز و تنظیمات شما بازنویسی نمی‌شود.

## مدیریت: دستور `azad`
`azad version` (نمایش نسخه نصب‌شده) · `azad` (منو) · `status|restart|log` · `setting -show|-username|-password|-port|-base random|-domain` ·
`backup [فایل]` · `restore فایل` · `migrate user@server [--domain D]` · `ssl --domain D` · `update` · `uninstall`

- **بکاپ رمزدار:** `AZAD_BACKUP_PASS=xxx azad backup` (AES-256). بکاپ خودکار روزانه (۷ نسخهٔ آخر) و اختیاری ارسال به ادمین‌ها در تلگرام.
- **انتقال:** `azad migrate root@NEW_IP` → سرور جدید را نصب می‌کند و دیتابیس را بازیابی می‌کند. بعد DNS را عوض کنید؛ لینک اشتراک کاربران با همان دامنه ثابت می‌ماند.
- **آپدیت:** `azad update` → بکاپ خودکار، و در صورت بالا نیامدن نسخهٔ جدید، بازگشت خودکار.

## دامنه پشت پراکسی کلادفلر (ابر نارنجی)
- **می‌شود برای:** اینباندهای **WS** و **gRPC** با امنیت **TLS** (و خود پنل). **نمی‌شود برای:** Reality و TCP خام و هر پورت غیر HTTP.
- پورت اینباند باید یکی از پورت‌های قابل‌پروکسی HTTPS کلادفلر باشد: `443, 2053, 2083, 2087, 2096, 8443`. کلادفلر به همان پورتی که کلاینت زده وصل می‌شود، پس لینک‌ها بدون تغییر درست‌اند.
- در داشبورد کلادفلر: SSL/TLS را روی **Full (strict)** بگذارید؛ برای gRPC گزینهٔ **gRPC** را در Network روشن کنید؛ WebSockets به‌صورت پیش‌فرض روشن است.
- **گرفتن گواهی وقتی دامنه پروکسی است:** HTTP-01 کار نمی‌کند چون DNS به IP کلادفلر اشاره دارد. از اعتبارسنجی DNS استفاده کنید:
  ایجاد API Token با دسترسی `Zone:DNS:Edit` و `Zone:Zone:Read`، سپس
  `CF_TOKEN=xxxx bash install.sh --domain panel.example.com --email you@example.com`
  یا روی سرور نصب‌شده: `CF_TOKEN=xxxx azad ssl --domain panel.example.com`. تمدید خودکار هم با همین توکن انجام می‌شود.
- برای ساخت inbound: امنیت `tls`، شبکه `ws`، فیلد Host = دامنهٔ خودتان، پورت = یکی از پورت‌های بالا.
- **IP واقعی بازدیدکننده:** در تنظیمات، «پراکسی‌های مورد اعتماد» را با لیست IPهای کلادفلر (https://www.cloudflare.com/ips) پر کنید. فقط وقتی درخواست از یکی از این آدرس‌ها برسد هدر `CF-Connecting-IP` / `X-Forwarded-For` خوانده می‌شود؛ بدون این تنظیم، rate-limit لاگین همهٔ بازدیدکننده‌ها را یک نفر (IP لبهٔ کلادفلر) می‌بیند و پنج رمز غلط از هر کسی همه را قفل می‌کند. اگر پنل مستقیم باز می‌شود خالی بگذارید.
- محدودیت:  شرایط استفادهٔ کلادفلر برای ترافیک پروکسی حجیم محدودیت دارد و ممکن است اکانت محدود شود.

## داشبورد زنده، کاربران آنلاین و QR
- **داشبورد:** سرعت لحظه‌ای دانلود/آپلود (کل ترافیک کاربران و کارت شبکهٔ سرور) با نمودار، و سلامت سرور: CPU، RAM، دیسک، Load، آپتایم و مصرف رم Xray (رنگ سبز/زرد/قرمز). هر ۲ ثانیه به‌روز می‌شود.
- **صفحهٔ «آنلاین‌ها»:** همهٔ کاربرهای متصل با آی‌پی‌هایشان، زمان آخرین دیده‌شدن، سرعت ⬇/⬆، مصرف و تعداد دستگاه. (پشت CDN مثل کلادفلر، IP نمایش‌داده‌شده IP لبهٔ CDN است و محدودیت دستگاه معنی‌دار نیست.)
- **نوع دستگاه:** پروتکل‌های Xray مدل گوشی یا نوع دستگاه را نمی‌فرستند. فقط وقتی همان آی‌پی لینک اشتراک را دانلود کرده باشد، اسم برنامه و سیستم‌عامل از User-Agent حدس زده و کنار آی‌پی نشان داده می‌شود.
- **محدودیت دستگاه:** برای هر کاربر (و یک پیش‌فرض در تنظیمات) حداکثر آی‌پی هم‌زمان تعیین می‌شود. «دستگاه» یعنی یک آی‌پی مبدأ (آی‌پی v6 به /64 تبدیل می‌شود). آی‌پی‌های اول جا را نگه می‌دارند و آی‌پی اضافه با یک قانون routing روی هستهٔ در حال اجرا مسدود می‌شود؛ اتصالی که از قبل باز بوده تا بسته شدنش ادامه دارد. دو دستگاه پشت یک مودم یکی حساب می‌شوند و سوییچ وای‌فای/دیتا چند دقیقه یک دستگاه اضافه نشان می‌دهد.
- **QR:** دکمهٔ «لینک» در لیست کاربران QR لینک اشتراک (و QR کانفیگ تکی) را نشان می‌دهد، با دکمهٔ کپی و دانلود.
- **صفحهٔ اشتراک برای کاربر عادی:** وقتی کاربر لینک اشتراک را در مرورگر باز کند، به‌جای متن کدشده یک صفحهٔ فارسی می‌بیند: وضعیت، حجم مصرف‌شده، روز باقی‌مانده، QR، دکمهٔ کپی و دکمهٔ باز کردن مستقیم در Hiddify / v2rayNG / Streisand. برنامه‌ها همان لینک را می‌گیرند و محتوای معمولی دریافت می‌کنند (برای دیدن متن خام: `?raw=1`).
- **بات:** بعد از تأیید پرداخت، علاوه بر لینک، **عکس QR** هم برای خریدار ارسال می‌شود؛ در «سرویس‌های من» دکمهٔ «📷 QR کد» هست.
- متغیر `AZAD_TG_API` آدرس API تلگرام را عوض می‌کند (میرور / reverse proxy).

## تست‌ها
`go test ./...` با Xray واقعی (`XRAY_TEST_BIN=/path/to/xray`) این‌ها را اجرا می‌کند: ورود و CSRF و rate-limit، ساخت اینباند Reality، کاربر، QR، اشتراک و صفحهٔ مرورگر، سفارش/تأیید/تمدید/رد، بکاپ و ریستور، **جریان کامل بات فروش با تلگرام شبیه‌سازی‌شده**، و ردیاب زنده با ترافیک واقعی (آنلاین، IP، سرعت). این‌ها در GitHub Actions (workflow به نام `test`) هم اجرا می‌شوند.

## جریان فروش (بات)
`/start` → خرید → انتخاب پلن → شماره کارت/توضیح پرداخت (تنظیمات پنل) → کاربر عکس رسید می‌فرستد → ادمین در تلگرام «تأیید/رد» می‌زند →
کاربر و ساخت سرویس خودکار (همان مسیر کد ساخت دستی در پنل). «سرویس‌های من» شامل حجم/روز باقی‌مانده و **تمدید**. اعلان پایان حجم/زمان خودکار.
بعد از نصب در پنل → تنظیمات: توکن بات، ID ادمین‌ها، اطلاعات کارت، و در بخش پلن‌ها پلن بسازید. (ID عددی خود را با ارسال `/id` به بات بگیرید.)

## اعلان‌ها و مینی‌اپ تلگرام
- **اعلان به مشتری** (فقط سرویس‌هایی که از راه بات خریده شده‌اند و ID تلگرام دارند): هشدار ۳ روز و ۱ روز مانده به پایان (با دکمهٔ تمدید)، هشدار ۸۰٪ حجم، و پیام وقتی دستگاه اضافه بلاک شد (حداکثر ساعتی یکبار). هر اعلان یک‌بار ارسال می‌شود و با تمدید یا ریست مصرف دوباره فعال می‌شود.
- **اعلان به ادمین:** از کار افتادن Xray، ری‌استارت ناموفق، شکست بکاپ (حداکثر ساعتی یکبار برای هر مورد).
- **گزارش تغییرها:** وقتی مدیر حجم، انقضا، فعال/غیرفعال، محدودیت دستگاه یا مصرف سرویس را تغییر می‌دهد (یا سرویس را حذف می‌کند)، مشتری پیام تلگرام می‌گیرد. اگر «گزارش برای ادمین‌ها» روشن باشد، همین فهرست برای ادمین‌ها هم می‌رود.
- **اتصال ادمین:** در تنظیمات آیدی عددی یا `@username` بگذارید (عدد را با `/id` در بات بگیرید). هر ادمین باید یک بار در بات Start بزند. دکمهٔ «تست اتصال ادمین‌ها» دلیل واقعی خطا را نشان می‌دهد. `@username` با اولین پیام آن اکانت به بات به آیدی عددی تبدیل می‌شود.
- هر دسته در پنل → تنظیمات قابل خاموش‌کردن است.
- **مینی‌اپ:** روی پورت اشتراک (`sub_port`) و مسیر تصادفی `tg_app_path` سرو می‌شود؛ آدرس کامل در پنل → تنظیمات است و به‌صورت دکمهٔ منو در بات ظاهر می‌شود. نیاز دارد: توکن بات، `server_domain` و گواهی (HTTPS). مشتری: سرویس‌ها، QR، تمدید و خرید پلن. ادمین (ID در `bot_admin_ids`): نمای کلی، تأیید/رد سفارش، کاربران، آنلاین‌ها. تنظیمات، WARP، بکاپ و ویرایش اینباند عمداً در مینی‌اپ نیست.
- هویت کاربر در هر درخواست از `initData` تلگرام (امضای HMAC با توکن بات) تأیید می‌شود؛ نشست/کوکی ندارد. تلگرام برای مینی‌اپ HTTPS می‌خواهد؛ اگر روی پورت ۲۰۸۳ باز نشد، پشت پراکسی روی ۴۴۳ یا پورت‌های ۸۴۴۳ بگذارید (`sub_port`).
- رسید پرداخت هنوز به‌صورت عکس در چت بات فرستاده می‌شود.

## امنیت
مسیر تصادفی پنل، رمز PBKDF2، سشن امضاشده + کوکی Strict، محافظت CSRF، rate-limit لاگین، تأیید checksum پنل و Xray در نصاب،
بلاک IP‌های خصوصی روی هستهٔ Xray (جلوگیری از دسترسی کاربران به متادیتای AWS و شبکهٔ داخلی)، و بلاک BitTorrent.
تأیید سفارش idempotent است (یک سفارش دو بار تحویل نمی‌شود).

## وضعیت تست
- **اجرا شد و پاس شد (با Xray 26.11.9 واقعی):** کانفیگ Reality/TLS/WS/gRPC/Trojan/VMess پذیرفته می‌شود؛ add/remove زندهٔ کاربر؛ شمارش ترافیک (شمارنده‌های مطلق، بدون ریست هسته) با ترافیک واقعی، و عدم از دست رفتن ترافیک هنگام توقف هسته؛ بلاک IP خصوصی.
  `XRAY_TEST_BIN=/path/to/xray go test ./internal/xray -v`
- **در CI اجرا می‌شود (workflow `test`):** تست‌های `store` و `web` با SQLite واقعی (`modernc.org/sqlite`). در محیط ساخت این نسخه همین تست‌ها با یک درایور جایگزین روی libsqlite3 سیستم و Xray واقعی اجرا و پاس شدند؛ درایور اصلی پروژه در آن محیط قابل دانلود نبود.
- **روی هیچ سرور یا تلگرام واقعی اجرا نشده:** مینی‌اپ داخل تلگرام، `setChatMenuButton`، دریافت `client_id` از API کلودفلر، محدودیت دستگاه با چند IP واقعی و اسکریپت‌های نصب (`shellcheck` تمیز است).
  قبل از فروش واقعی، یک بار روی یک VPS آزمایشی کل جریان را (نصب → ساخت inbound/کاربر → خرید با بات و مینی‌اپ → بکاپ/ریستور) تست کنید.

## محدودیت‌های فعلی
پرداخت فقط کارت‌به‌کارت با تأیید دستی (درگاه آنلاین اضافه نشده)؛ حالت چندنود (Node) پیاده نشده و انتقال/نصب روی چند سرور مستقل است؛
برای WS پشت CDN از پورت‌های HTTPS قابل‌پروکسی کلادفلر (۴۴۳، ۲۰۵۳، ۲۰۸۳، ۲۰۸۷، ۲۰۹۶، ۸۴۴۳) استفاده کنید؛ SNI/dest ریلیتی را با دقت انتخاب کنید.

## توسعه
`go mod tidy && go build ./cmd/azad` · ساختار: `internal/{store,xray,service,web,bot,job}` — وب و بات هر دو فقط از `service` استفاده می‌کنند.

## هویت بصری
- **نام:** Azad (آزاد) · **شعارها:** «اینترنت حق همگان است» · «ئینتەرنێت، مافی هەمووانە» · "Internet is everyone's right"
- **نشان:** مربع گرد با گرادیان آبی → سبز‌آبی (`#2563eb` → `#14b8a6`) و حرف A با تیرک بال‌مانند و یک خورشید/پرنده. فایل‌ها: `assets/logo.svg`، `assets/logo-512.png` (آواتار GitHub و عکس پروفایل بات)، `assets/banner.svg` و `assets/banner.png` (بنر / Social preview).
- نشان و شعارها در پنل (ورود، هدر، فاوآیکون، فوتر)، صفحهٔ اشتراک کاربر، پیام خوش‌آمد بات و نصاب دیده می‌شوند.

---
© medyait — Azad · طراح: Saeed

## Cloudflare WARP

The admin panel includes a **Cloudflare WARP** page. The `wgcf` utility is an unofficial third-party project and is not affiliated with Cloudflare. On supported Linux servers the installer attempts to install the pinned `wgcf` 2.3.1 binary after verifying its SHA-256 digest from GitHub release metadata. If that optional step is skipped, run `azad warp install` and reload the panel.

1. Open **Cloudflare WARP** in the admin panel and create a WARP account/profile.
2. Select the inbounds that should use WARP, save the route selection, then enable the Xray WireGuard outbound.
3. The independent system WireGuard control creates/starts an `azad-warp` interface from the same profile. Its `Table=off` setting intentionally avoids replacing the server's default route. You can add explicit non-default CIDR routes in the panel; `/0` routes and loopback/link-local/multicast routes are rejected to protect server access.

`wgcf` does not save the account `client_id`, so the panel asks the Cloudflare API for it (needs outbound HTTPS to `api.cloudflareclient.com`) and stores it in `wgcf-account.toml`. If a half-made profile is left on the server, use **Repair account** on the WARP page; **Delete account** removes the files so you can start over.

WARP account and profile files are stored under `/etc/azad/warp` with restrictive permissions. For the Xray WireGuard outbound, AZAD derives the three WARP reserved bytes from the registered account `client_id`; the standalone system interface uses the standard wgcf profile and wg-quick. The Xray WARP route preserves the existing private-network and BitTorrent block rules. The system tunnel is separate from Xray and is not automatically used by every process on the host.

### تست WARP
در صفحهٔ WARP دکمهٔ «تست WARP» با یک Xray موقت از مسیر حساب WARP به صفحهٔ trace کلودفلر وصل می‌شود و IP خروجی و `warp=on` را نشان می‌دهد؛ اگر نشد، همان‌جا می‌گوید کجا شکست خورد (DNS، کانفیگ، شروع هسته یا خود تونل). «روشن کردن WARP» هم اول این تست را اجرا می‌کند و تونل مرده را روشن نمی‌کند، چون اینترنت کاربرهای مسیر WARP را قطع می‌کند. اگر تونل برنمی‌گردد، اول UDP خروجی به پورت `2408` کلودفلر را در فایروال سرور و Security Group/ACL بررسی کنید.
