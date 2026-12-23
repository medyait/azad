<p align="center"><img src="assets/banner.svg" alt="Azad — Internet is everyone's right" width="100%"></p>

# Azad — آزاد

> **اینترنت حق همگان است**
> **ئینتەرنێت، مافی هەمووانە**
> *Internet is everyone's right*

**MedyaIT** · [www.medyait.com](https://www.medyait.com) · طراحی و ساخت: **سعید**

🌐 <a id="fa"></a>**فارسی** · [English ⬇](#en)

**نسخه فعلی: `v2.8.0`** · تاریخ انتشار: 2026-12-23 · [یادداشت تغییرات](CHANGELOG.md)

پنل مدیریت Xray شبیه x-ui با **بات فروش تلگرام یکپارچه**، بدون هیچ تبلیغ، با نصاب تک‌خطی، SSL خودکار و بکاپ/انتقال ساده.
ساخته‌شده با Go؛ خروجی یک باینری + Xray-core. دیتابیس: SQLite (یک فایل).

## نصب (روی هر سرور، از جمله EC2/Lightsail)
ریپو: `github.com/medyait/azad`

**نصب روی سرور** (اوبونتو/دبیان، با دسترسی root):
```bash
bash <(curl -Ls https://raw.githubusercontent.com/medyait/azad/main/install.sh) \
  --domain panel.example.com --email you@example.com --port 2053 \
  --bot-token "123:ABC" --admin-ids 111111111
```
برای دامنهٔ اشتراکِ جدا (پیشنهادی، بخش «بستهٔ امنیت») `--sub-domain sub.example.com` را هم بده؛ گواهی جدا برایش گرفته می‌شود.
بدون `--domain` پنل روی HTTP بالا می‌آید (رمز بدون رمزنگاری می‌رود!) و بعداً با `azad ssl --domain ...` گواهی بگیرید.
**پنل یا نود؟** اگر نصاب را بدون هیچ گزینه‌ای پشت کیبورد اجرا کنی (`bash <(curl -Ls …/install.sh)`)، اول می‌پرسد روی این سرور «۱) پنل» می‌خواهی یا «۲) نود». با نود، آدرس پنل و توکن را از صفحهٔ نودها می‌پرسد (توکن موقع تایپ دیده نمی‌شود) و نسخه را (Enter یعنی آخرین؛ بهتر است همان نسخهٔ پنل باشد). روی سروری که از قبل نود است، Enter آدرس و توکن ذخیره‌شده را نگه می‌دارد. اگر هر گزینه‌ای بدهی (`--domain`، `--node-panel` و …)، یا سرور از قبل پنل داشته باشد، یا نصب با pipe باشد (`curl … | bash`)، سؤالی نمی‌پرسد و مثل قبل رفتار می‌کند.
**AWS:** همان دستور را در User Data بگذارید (`deploy/aws-user-data.sh`) و در Security Group پورت‌های ۸۰، ۴۴۳، پورت پنل و پورت inboundها را باز کنید. نصاب هرجا اجرا شود همان نتیجه را می‌دهد، پس برای N سرور همان خط را تکرار کنید.

اگر از قبل Azad نصب است و دوباره نصاب را بزنید، رمز و تنظیمات شما بازنویسی نمی‌شود.

## مدیریت: دستور `azad`
`azad version` (نمایش نسخه نصب‌شده) · `azad` (منو) · `status|restart|log` · `setting -show|-username|-password|-port|-base random|-domain` ·
`backup [فایل]` · `restore [--check] فایل` · `migrate user@server [--domain D]` · `ssl --domain D [--sub]` · `update` · `uninstall`

- **دامنه و SSL از منوی `azad`:** در بخش «NETWORK / SECURITY» برای هر دو بخش جدا آیتم هست: «Panel domain + SSL» (آدرسی که پنل با آن باز می‌شود) و «Subscription domain + SSL» (آدرس مشتری‌ها)، هرکدام با ایمیل و توکن اختیاری Cloudflare. «Remove subscription domain» دامنهٔ اشتراک و تنظیم گواهی‌اش را برمی‌دارد. «Show domains and security» دامنه‌ها، لیست مجاز، bind و وضعیت 2FA را نشان می‌دهد. اگر خودت را قفل کردی: «Turn off 2FA» و «Open panel port to all IPs».

- **بکاپ رمزدار:** `AZAD_BACKUP_PASS=رمز azad backup` (حداقل ۱۰ کاراکتر، AES-256-GCM، فایل `.azb`). بکاپ خودکار روزانه روی سرور (۷ نسخهٔ آخر) و، اگر رمز بکاپ تلگرام را گذاشته باشی، ارسال نسخهٔ قفل‌شده به ادمین‌ها. فایل‌های قدیمی `.enc` و `.db.gz` هم هنوز بازیابی می‌شوند.
- **چک بکاپ:** `azad restore --check فایل` فایل را در یک نسخهٔ موقت باز می‌کند (integrity_check، سازگاری با اسکیمای فعلی، شمارش ردیف‌ها، وجود لاگین ادمین) و به سرویس کاری ندارد. `azad restore فایل` هم همین چک را قبل از متوقف کردن سرویس انجام می‌دهد؛ اگر فایل خراب باشد سرویس خاموش نمی‌شود. بکاپ روزانه هم بلافاصله بعد از ساخت چک می‌شود و اگر قابل استفاده نباشد ادمین‌ها خبردار می‌شوند.
- **لینک اشتراک جدید:** در صفحهٔ اینباندها، دکمهٔ 🔗 ردیف کاربر. لینک قبلی همان لحظه از کار می‌افتد، اتصال‌های فعلی قطع نمی‌شوند، و اگر مشتری تلگرام داشته باشد لینک جدید برایش فرستاده می‌شود.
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
`go test ./...` با Xray واقعی (`XRAY_TEST_BIN=/path/to/xray`) این‌ها را اجرا می‌کند: ورود و CSRF و rate-limit، ساخت اینباند Reality، کاربر، QR، اشتراک و صفحهٔ مرورگر، سفارش/تأیید/تمدید/رد، بکاپ و ریستور، **جریان کامل بات فروش با تلگرام شبیه‌سازی‌شده**، و ردیاب زنده با ترافیک واقعی (آنلاین، IP، سرعت)، دسترسی مدیرها، تست SNI و لینک‌های تست (جریان کامل از کاربر تا مدیر با HTTP واقعی)، و یک پنل با یک نود که Xray واقعی خودش را دارد. جدول رنج‌های IP ایران و تبدیل تاریخ شمسی هم تست واحد دارند. رابط کاربری با jsdom تست می‌شود (نه مرورگر واقعی). این‌ها در GitHub Actions (workflow به نام `test`) هم اجرا می‌شوند.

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
- هویت کاربر در هر درخواست از `initData` تلگرام (امضای HMAC با توکن بات؛ برای مدیر، امضای Ed25519 خود تلگرام هم) تأیید می‌شود؛ نشست/کوکی ندارد. مدیر باید تلگرامِ به‌روز داشته باشد. تلگرام برای مینی‌اپ HTTPS می‌خواهد؛ اگر روی پورت ۲۰۸۳ باز نشد، پشت پراکسی روی ۴۴۳ یا پورت‌های ۸۴۴۳ بگذارید (`sub_port`).
- رسید پرداخت هنوز به‌صورت عکس در چت بات فرستاده می‌شود.

## چند مدیر و تست SNI
- **مدیران (پنل ← مدیران):** مدیر اصلی (نام کاربری در تنظیمات) همه‌چیز را دارد. برای هر نفر دیگر یک حساب بساز و فقط همان دسترسی لازم را بده: **تست SNI**، **دیدن وضعیت** (داشبورد، اینباندها، آنلاین‌ها؛ بدون UUID، لینک اشتراک و کلید خصوصی) و **مدیریت کاربران** (شامل دیدن وضعیت؛ بدون اینباند و تنظیمات). **خریدها، رسیدها و پلن‌ها فقط دست مدیر اصلی است** و هیچ دسترسی‌ای به آن‌ها نمی‌دهد؛ رسید در تلگرام هم فقط برای مدیر اصلی می‌آید.
- هر تغییر مدیرها و هر ورود در **لاگ فعالیت** ثبت می‌شود. حساب‌های قدیمی که دسترسی «تأیید خریدها» داشتند، با اولین اجرای نسخهٔ جدید آن را از دست می‌دهند.
- مینی‌اپ فقط برای مدیر اصلی است. رمز مدیر اصلی که عوض شود، همه از جمله مدیرها خارج می‌شوند.
- **تست SNI (پنل ← تست SNI):** سرور روی AWS است و شبکهٔ ایران را نمی‌بیند؛ پس هر مدیری که داخل ایران است سایت‌ها را از مرورگر خودش تست می‌کند (هر سایت ۳ بار، زمان تا اولین پاسخ). سرور فقط TLS 1.3 و h2 را بررسی می‌کند. مدیر اصلی نتیجه‌ها را کنار هم می‌بیند و بهترین را با یک دکمه در اینباند Reality می‌گذارد. بازشدن سایت در مرورگر یعنی روی آن شبکه بلاک نیست؛ ثابت نمی‌کند Reality از این سرور با آن سایت وصل می‌شود. تست آخر همیشه وصل‌شدن واقعی با یک کلاینت است.
- برای اجرای تست، CSP پنل `connect-src https:` را هم دارد (اسکریپت‌ها هنوز فقط `'self'`).
- **لینک تست برای کاربر داخل ایران (پنل ← تست SNI ← «لینک تست»):** یک اسم و مدت اعتبار می‌دهی و لینک می‌سازی. «کپی پیام برای ارسال» یک پیام آماده با لینک می‌دهد. کسی که داخل ایران است لینک را باز می‌کند و فقط دکمهٔ «شروع تست» را می‌زند؛ حساب و رمز نمی‌خواهد. نتیجه با **تاریخ و ساعت و اپراتور** در جدول «آخرین تست‌ها» می‌آید و یک پیام تلگرام هم برای مدیر اصلی می‌رود (تاریخ شمسی، وقت تهران، سه سایت برتر). هیچ‌چیز خودکار روی اینباند اعمال نمی‌شود؛ انتخاب و اعمال با خودت است.
- **اپراتور از روی IP حدس زده می‌شود** (جدول رنج‌های IP ایران داخل خود برنامه است و آدرس کسی به سرویس دیگری نمی‌رود). تستر می‌تواند حدس را از یک فهرست اصلاح کند. حدس فقط حدس است: اپراتور مجازی یا اینترنت خانگی مشترک ممکن است فرق کند. اگر پنل پشت Cloudflare یا پروکسی است، آدرس آن را در تنظیمات «پروکسی‌های مورد اعتماد» بنویس؛ وگرنه IP همه یکی دیده می‌شود.
- **تست با VPN یا از خارج ایران** ثبت می‌شود و با برچسب «خارج از ایران» دیده می‌شود، ولی در رتبه‌بندی حساب نمی‌شود. لینک فقط سایت‌هایی را می‌پذیرد که موقع ساخت تعیین شده، منقضی و لغو می‌شود و محدودیت تعداد دارد. لینک روی پورت اشتراک (عمومی) است و مسیر مخفی پنل را لو نمی‌دهد.
- جدول رنج‌های IP یک عکس از زمان ساخت نسخه است. برای به‌روزرسانی: `scripts/update-iran-asn.sh`.

## مسیریابی در اشتراک (ایران مستقیم، تبلیغات بلاک)
- **تنظیمات ← مسیریابی در اشتراک.** با روشن کردنش، پنل همراه هر اشتراک یک پروفایل مسیریابی هم می‌فرستد: سایت‌ها و IPهای ایران مستقیم (بدون پراکسی)، تبلیغات و بدافزار/فیشینگ بلاک. سه لیست دلخواه هم دارد (مستقیم، همیشه از پراکسی، بلاک) و آدرس فایل‌های geo و DNS داخلی قابل‌تغییر است.
- **فقط Happ و INCY** این پروفایل را از هدر `routing` اشتراک می‌خوانند (طبق مستندات خودشان). Hiddify، v2rayNG، Streisand و بقیه هدر را نادیده می‌گیرند؛ برای آن‌ها کاربر باید مسیریابی را در خود برنامه تنظیم کند. بدنهٔ اشتراک هیچ تغییری نمی‌کند، پس برای برنامه‌های دیگر هیچ چیز خراب نمی‌شود.
- در صفحهٔ اشتراکِ مرورگر هم دکمهٔ «اعمال مسیریابی» برای Happ هست.
- فایل‌های geo (`geoip.dat`، `geosite.dat`) را خود برنامه دانلود می‌کند. آدرس پیش‌فرض از پروژهٔ Chocolate4U/Iran-v2ray-rules است؛ باید از داخل ایران باز شود. اگر باز نشد، آدرس دیگری بگذار.
- پیش‌فرض خاموش است. **روی برنامهٔ واقعی امتحان نشده**: قالب پروفایل از مستندات Happ گرفته شده. اول با یک حساب آزمایشی در Happ تست کن که سایت ایرانی مستقیم باز می‌شود و تبلیغ بلاک است.

## پلن با چند لوکیشن و حجم مشترک
- **پلن‌ها ← ویرایش پلن ← لوکیشن‌ها.** هر اینباند (روی این سرور یا یک نود) را که تیک بزنی یک لوکیشن پلن است. با تأیید خرید، برای مشتری روی هر لوکیشن یک کلاینت ساخته می‌شود؛ همه با **یک لینک اشتراک** و **یک حجم و یک انقضای مشترک**. مصرف همهٔ لوکیشن‌ها جمع می‌شود: ۶ گیگ روی یک نود و ۵ گیگ روی نود دیگر، روی پلن ۱۰ گیگ یعنی تمام شد، هرچند هیچ‌کدام تنها از ۱۰ نگذشته.
- اگر هیچ لوکیشنی تیک نخورد، مثل قبل یک کلاینت روی اینباند پیش‌فرض ساخته می‌شود.
- **همه یا هیچ:** اگر یکی از لوکیشن‌های پلن خاموش شده یا پاک شده باشد، خرید تأیید نمی‌شود و به حالت بررسی برمی‌گردد (چیزی نصفه تحویل نمی‌شود). بعد از درست کردنش دوباره تأیید کن.
- ویرایش یک ردیف (حجم، انقضا، روشن/خاموش، ریست مصرف) روی همهٔ لوکیشن‌های آن مشتری اعمال می‌شود؛ کنارش برچسب «مشترک ×N» هست. هشدارهای تلگرام (انقضا، ۸۰٪ حجم) فقط یک بار می‌آید و در ربات و مینی‌اپ هر مشتری یک سرویس دیده می‌شود.
- **تمدید** همهٔ لوکیشن‌هایی را که مشتری از قبل دارد تمدید می‌کند، نه لوکیشن‌های فعلی پلن. اگر بعد از فروش به یک پلن لوکیشن اضافه کنی، به مشتری‌های قبلی نمی‌رسد.
- **قطع حجم دقیق نیست:** مصرف نودها هر ۱۰ ثانیه می‌رسد و قطع شدن در نمونه‌برداری بعدی انجام می‌شود، پس مشتری می‌تواند کمی بیشتر از حجم مصرف کند (سرعت روی همهٔ لوکیشن‌ها × چند ثانیه).
- کلاینت‌هایی که قبلاً دستی با یک شناسهٔ اشتراک روی چند اینباند ساخته‌ای حجم جدا دارند و تغییری نمی‌کنند.
- **روی سرور واقعی با نود واقعی امتحان نشده.** تست‌ها روی loopback و با Xray واقعی بودند.

## چند سرور (نود)
- **پنل ← نودها:** یک نود اضافه کن (نام، کشور دو حرفی، دامنه یا IP سرور). پنل یک توکن (فقط یک بار) و یک دستور نصب نشان می‌دهد؛ روی سرور دوم با root اجرا کن:
  `bash <(curl -Ls https://raw.githubusercontent.com/medyait/azad/main/install.sh) --node-panel https://panel.example.com:2053/مسیر --node-token توکن`
  روی نود فقط Xray و یک عامل کوچک نصب می‌شود (بدون پنل، بات یا دیتابیس مشتری‌ها). چند ثانیه بعد وضعیت «آنلاین» می‌شود.
  همان `install.sh` و همان باینری پنل است؛ اسکریپت جدا لازم نیست. دستوری که پنل می‌دهد با `--version vX.Y.Z` نسخهٔ خودِ پنل را قفل می‌کند، پس نود همان نسخه را می‌گیرد (نه آخرین نسخهٔ GitHub). برای آپدیت نود همان دستور را دوباره اجرا کن.
- **سلامت نودها (از ۲٫۵٫۰):** در صفحهٔ نودها برای هر نود «سالم / هشدار / مشکل» با دلیلش دیده می‌شود: قطع‌بودن (۴۵ ثانیه بی‌خبری)، بالا‌نبودن هستهٔ Xray، خطای گزارش‌شده، دیسک بالای ۹۰٪ (۹۷٪ و بیشتر «مشکل»)، رم بالای ۹۰٪، لود بیشتر از دو برابر تعداد هسته‌ها، و نسخهٔ عامل که با پنل فرق دارد. عامل هر ۱۰ ثانیه CPU، رم، دیسک، لود، آپ‌تایم سرور و تعداد ری‌استارت‌های هسته را می‌فرستد. این اعداد فقط برای مدیر اصلی است؛ اعضای تیم با دسترسی مشاهده فقط سطح سلامت را در لیست اینباندها می‌بینند.
- **آپدیت نود از پنل (از ۲٫۵٫۰):** دکمهٔ «آپدیت» کنار نودِ آنلاینِ قدیمی (و «آپدیت نودهای قدیمی» برای همه). پنل فقط شمارهٔ نسخهٔ خودش را به عامل می‌دهد. عامل همان ریلیز رسمی را از GitHub می‌گیرد، SHA-256 آرشیو را با `checksums.txt` همان ریلیز می‌سنجد، اجرا می‌کند و می‌بیند باینری جدید واقعاً همان نسخه را گزارش می‌دهد، بعد جایگزین می‌کند (نسخهٔ قبلی کنار آن با نام `azad.old` می‌ماند) و سرویس ری‌استارت می‌شود. اگر هر چک رد شود، باینری دست‌نخورده می‌ماند و دلیل در صفحهٔ نودها نشان داده می‌شود. عامل هرگز به نسخهٔ پایین‌تر برنمی‌گردد.
- **یک بار دستی لازم است:** عامل‌های قبل از ۲٫۵٫۰ خودشان را آپدیت نمی‌کنند و سرویسشان `/usr` را فقط‌خواندنی می‌بیند. برای هر نودِ قدیمی دستور نصب صفحهٔ نودها را یک بار دوباره اجرا کن (توکن جدید از «توکن جدید»)؛ از آن به بعد آپدیت از پنل کار می‌کند. صفحه هم همین را کنار نود می‌نویسد. آپدیت فقط خودِ عامل را عوض می‌کند، نه Xray را.
- موقع ساختن اینباند، **سرور** را انتخاب کن (همین سرور یا یکی از نودها). اینباند را بعداً نمی‌شود به سرور دیگر برد. روی نود: Reality یا بدون امنیت (گواهی TLS ندارد). پورت اینباند را در فایروال همان سرور باز کن.
- کاربر روی نود با اضافه‌شدن، حذف، انقضا یا تمام‌شدن حجم، حدود یک ثانیه بعد روی نود اعمال می‌شود (بدون ری‌استارت Xray نود). ترافیک هر نود دقیقاً یک بار شمرده می‌شود. لینک اشتراک آدرس نود و نام «پرچم + نام نود» را دارد.
- **پنل باید SSL داشته باشد** (`azad ssl`): توکن و کلیدهای Reality از همین مسیر می‌روند. عامل نود بدون `https://` کار نمی‌کند، مگر با `--node-insecure` روی شبکه‌ای که به آن اعتماد داری.
- **آنلاین و محدودیت دستگاه روی نود (از ۲٫۷٫۰):** کاربرِ نود در صفحهٔ «آنلاین‌ها» و در عددهای زندهٔ داشبورد دیده می‌شود، با اسم نود، IPهایی که نود دیده و سرعتش. محدودیت دستگاه را خودِ نود اجرا می‌کند، چون فقط همان هسته می‌بیند چه IPهایی وصل‌اند: پنل حد هر کاربر را در state می‌فرستد، عامل با همان limiter پنل کار می‌کند و دستگاه‌های نگه‌داشته و مسدودشده را گزارش می‌دهد. وقتی صفحهٔ آنلاین باز نیست، نود هیچ IPای نمی‌فرستد و هزینهٔ اضافه ندارد؛ وقتی باز است، هر ۳ ثانیه گزارش می‌دهد. پیام تلگرام «دستگاه اضافه مسدود شد» برای کاربر نود هم می‌رود. حد برای هر ایمیل است، پس کاربری که روی دو سرور حساب دارد روی هر سرور حد جدا دارد. عامل‌های قبل از ۲٫۷٫۰ این را نمی‌فهمند و باید آپدیت شوند (دکمهٔ «آپدیت» در صفحهٔ نودها).
- **هنوز نیست:** ادبلاک و WARP روی نود، آپدیت Xray نود از پنل، هشدار تلگرام وقتی نودی قطع می‌شود. روی سرور واقعی دوم امتحان نشده؛ جزئیات و محدودیت‌ها: `docs/MULTINODE.md`. (پلن با چند لوکیشن و حجم مشترک ساخته شده؛ بخش بالا را ببین.)

## امنیت
مسیر تصادفی پنل، رمز PBKDF2، نشست روی سرور + کوکی Strict، محافظت CSRF، rate-limit لاگین، تأیید checksum پنل و Xray در نصاب،
بلاک IP‌های خصوصی روی هستهٔ Xray (جلوگیری از دسترسی کاربران به متادیتای AWS و شبکهٔ داخلی)، و بلاک BitTorrent.
تأیید سفارش idempotent است (یک سفارش دو بار تحویل نمی‌شود).

### بستهٔ امنیت (از ۲٫۶٫۰)
صفحهٔ تنظیمات چهار تب دارد: **پنل و اشتراک** (بخش «پنل مدیریت» و زیرش، با یک خط جداکننده، بخش «اشتراک (مشتری‌ها)»)، **امنیت**، **محدودیت و مسیریابی** و **ربات و اعلان**. هر تب فقط بخش خودش را نشان می‌دهد ولی دکمهٔ «ذخیره» یکی است و همهٔ تب‌ها را با هم ذخیره می‌کند (کارت امنیت دکمهٔ «اعمال» خودش را دارد). بنر امنیتی داشبورد مستقیم تب امنیت را باز می‌کند.
همه‌اش در **تنظیمات ← امنیت** است و هیچ‌کدام اجباری نیست. بالای داشبورد (فقط برای مدیر اصلی) هم یک هشدار نشان داده می‌شود اگر چیزی نیاز به رسیدگی داشته باشد.

- **دامنهٔ پنل جدا از دامنهٔ اشتراک.** در «دامنهٔ اشتراک» یک دامنهٔ دیگر بگذار (مثلاً `sub.example.com`). لینک اشتراک، لینک مستقیم، QR، مینی‌اپ تلگرام و راهنمای اینباند با همین دامنه ساخته می‌شوند و دامنه یا IP پنل در هیچ چیزِ دیدنیِ مشتری نمی‌آید. گواهی: `azad ssl --domain sub.example.com --sub` (یا موقع نصب `--sub-domain`). این گواهی برای پورت اشتراک و اینباندهای TLS استفاده می‌شود و گواهی پنل فقط برای پورت پنل می‌ماند. نودها و دستور نصب نود از دامنهٔ پنل استفاده می‌کنند. پیشنهاد: دامنهٔ اشتراک را پشت Cloudflare (ابر نارنجی) بگذار و دامنهٔ پنل را بدون پروکسی نگه دار، یا اصلاً دامنه نده و پنل را فقط با IP مجاز باز کن.
- **ورود دومرحله‌ای (TOTP) برای مدیر اصلی.** کد ۶ رقمی از Google Authenticator، Aegis، 2FAS و مشابه. هر کد فقط یک بار پذیرفته می‌شود. ۸ کد بازیابی فقط یک بار نشان داده می‌شود. حدس‌زدن کد هم از هر IP و هم کلی محدود است. خاموش‌کردن از پنل رمز و یک کد می‌خواهد. اگر گوشی و کدهای بازیابی را گم کردی: `azad setting -no-2fa` روی سرور. اعضای تیم کد نمی‌خواهند.
- **لیست IP مجاز برای پورت پنل.** هر خط یک IP یا بازه. بقیه حتی گواهی پنل را نمی‌بینند، چون اتصالشان قبل از TLS بسته می‌شود. خود سرور همیشه مجاز است و نودهای ثبت‌شده فقط به API نودها می‌رسند. اگر nginx یا پراکسی دیگری روی همین سرور جلوی پنل است، آدرسش را در «پراکسی‌های مورد اعتماد» بگذار، وگرنه با روشن‌بودن لیست، درخواست‌هایش رد می‌شوند. پنل جلوی قفل‌کردن خودت را می‌گیرد: ذخیره فقط از IPی ممکن است که توی لیست باشد. از CLI: `azad setting -panel-allow "1.2.3.4,5.6.7.0/24"` و برای برداشتن `-panel-allow off`.
- **آدرس شنود (bind).** `-panel-bind 127.0.0.1` پنل را فقط از خود سرور باز می‌کند (تونل SSH یا ریورس‌پروکسی). پورت اشتراک و مینی‌اپ دست نمی‌خورند. نودها هم دیگر به پنل نمی‌رسند، پس با نود ترکیبش نکن. تغییرش ری‌استارت می‌خواهد. برداشتن: `-panel-bind all`.
- **بلاک ایران روی سرور (اختیاری، پیش‌فرض خاموش).** دو قانون روی Xray: `geoip:ir` و `domain:ir` به بلک‌هول. روی نودها هم اعمال می‌شود. برنامه‌هایی که خودشان مسیر ایران را مستقیم می‌فرستند (Happ و INCY با پروفایل مسیریابی) اصلاً چیزی به اینجا نمی‌فرستند. بقیه سایت‌های ایرانی را باز نمی‌کنند. سایت‌های غیر `.ir` که روی سرور ایران هستند بلاک نمی‌شوند.
- **هشدار پورت باز.** پنل ۲۴ ساعت اخیر را به یاد دارد: اگر IPهای عمومیِ ناشناس به پورت پنل وصل شده باشند هشدار قرمز می‌دهد (گواهی دامنهٔ پنل را دیده‌اند). اگر لیست مجاز کار کرده باشد، تعداد ردشده‌ها را نشان می‌دهد. هشدارهای دیگر: 2FA خاموش، پنل بدون HTTPS، دامنهٔ مشترک پنل و اشتراک، دامنهٔ اشتراک بدون گواهی جدا.

### تغییرهای امنیتی ۲٫۸٫۰
- **نشست روی سرور است.** مرورگر فقط یک توکن تصادفی دارد و دیتابیس فقط هش آن را نگه می‌دارد. خروج، تغییر رمز و روشن‌کردن 2FA نشست را همان لحظه می‌بندد. در **تنظیمات ← امنیت ← نشست‌های باز** می‌شود بقیهٔ دستگاه‌ها را خارج کرد.
- **تأیید دوبارهٔ رمز.** تغییر رمز، نام کاربری، توکن بات، ادمین‌های تلگرام، اطلاعات کارت و رمز بکاپ، گرفتن بکاپ، ساخت حساب تیم و توکن نود، رمز (و کد 2FA اگر روشن باشد) را دوباره می‌خواهند. تا ۱۰ دقیقه دیگر پرسیده نمی‌شود.
- **بکاپ همیشه بدون نشست، و بیرون از سرور همیشه قفل.** فایل دانلودی از پنل و فایل تلگرام با رمز خودت قفل می‌شوند (AES-256-GCM، پسوند `.azb`). تا رمز بکاپ تلگرام را نگذاری چیزی به تلگرام فرستاده نمی‌شود.
- **مینی‌اپ مدیر** علاوه بر توکن بات، امضای خود تلگرام را هم می‌خواهد؛ پس توکن لو رفته به‌تنهایی دسترسی مدیر نمی‌دهد. کلید خصوصی Reality به مینی‌اپ نمی‌رود. کل بخش مدیریت مینی‌اپ را می‌شود خاموش کرد.
- **هستهٔ Xray دیگر نمی‌نویسد چه کسی از کجا به کدام سایت وصل شد.** لاگ قدیمی که این‌ها را داشت با اولین اجرا خالی می‌شود.
- **نود** فقط به API نودها می‌رسد، نه به صفحهٔ ورود؛ و عددهای ترافیکش سقف دارد.
- **پورت اشتراک** به هر آدرس ناشناخته یک جواب یکسان ۴۰۴ می‌دهد.

**بعد از آپدیت از نسخه‌های قبل از ۲٫۸٫۰:** همه یک بار باید دوباره وارد شوند. اگر قبلاً بکاپ بدون رمز به تلگرام یا جای دیگری رفته، آن فایل‌ها را پاک کن، توکن بات را در BotFather عوض کن، رمز پنل را عوض کن و 2FA را یک بار خاموش و دوباره روشن کن.

**محدودیت‌ها (صادقانه):**
- فایروال Security Group در AWS لایهٔ اولِ واقعی است: پورت پنل را برای همه به‌جز IP خودت ببند. لیست مجاز لایهٔ دوم است و جایگزینش نمی‌شود.
- هشدار «پورت باز» شاهدِ دیدن است، نه اسکن از بیرون. با ری‌استارت پنل صفر می‌شود و چیزی را که هنوز کسی نزده نمی‌بیند.
- IP خروجی یک نود ممکن است با آدرسی که ثبت کرده‌ای فرق کند. آن‌وقت دستی به لیست اضافه‌اش کن.
- 2FA فقط مدیر اصلی را می‌گیرد، نه اعضای تیم. پیام «کد لازم است» در لاگین نشان می‌دهد رمز درست بوده.
- مینی‌اپ مدیر: کسی که توکن بات را دارد می‌تواند مدیر را به صفحهٔ جعلی بکشاند و دادهٔ امضاشده‌اش را تا ۲ ساعت استفاده کند. اگر توکن لو رفت همان لحظه عوضش کن.
- راز TOTP در همان دیتابیسی است که هش رمز هست؛ کسی که دیتابیس را بردارد هر دو را دارد.
- این بسته را در مرورگر واقعی، تلگرام واقعی و روی AWS واقعی نیازموده‌ام (بخش «وضعیت تست»).

## وضعیت تست
- **اجرا شد و پاس شد (با Xray 26.11.9 واقعی):** کانفیگ Reality/TLS/WS/gRPC/Trojan/VMess پذیرفته می‌شود؛ add/remove زندهٔ کاربر؛ شمارش ترافیک (شمارنده‌های مطلق، بدون ریست هسته) با ترافیک واقعی، و عدم از دست رفتن ترافیک هنگام توقف هسته؛ بلاک IP خصوصی.
  `XRAY_TEST_BIN=/path/to/xray go test ./internal/xray -v`
- **در CI اجرا می‌شود (workflow `test`):** تست‌های `store` و `web` با SQLite واقعی (`modernc.org/sqlite`). در محیط ساخت این نسخه همین تست‌ها با یک درایور جایگزین روی libsqlite3 سیستم و Xray واقعی اجرا و پاس شدند؛ درایور اصلی پروژه در آن محیط قابل دانلود نبود.
- **بستهٔ امنیت ۲٫۶٫۰ (اجرا شد):** TOTP با بردارهای RFC 6238، ورود با و بدون کد، ضدتکرار، کد بازیابی، محدودیت حدس، لیست مجاز روی اتصال خام TCP و روی HTTP، bind، دامنهٔ اشتراک و گواهی جدا، بلاک ایران با Xray واقعی (ترافیک `.ir` و IP ایرانی بلاک می‌شود، `example.com` نه) و رسیدن آن به عامل نود. هر تست را با خراب‌کردن عمدی کد امتحان کردم که واقعاً می‌شکند.
- **روی هیچ سرور یا تلگرام واقعی اجرا نشده:** بستهٔ امنیت (مرورگر واقعی، AWS و Cloudflare واقعی، گرفتن گواهی واقعی برای دامنهٔ اشتراک)، نود روی سرور دوم واقعی، لینک تست از گوشی یک کاربر واقعی در ایران (و اینکه اپراتور درست حدس زده شود)، مرورگر واقعی، مینی‌اپ داخل تلگرام، `setChatMenuButton`، دریافت `client_id` از API کلودفلر، محدودیت دستگاه با چند IP واقعی و اسکریپت‌های نصب (`shellcheck` تمیز است).
  قبل از فروش واقعی، یک بار روی یک VPS آزمایشی کل جریان را (نصب → ساخت inbound/کاربر → خرید با بات و مینی‌اپ → بکاپ/ریستور) تست کنید.

## محدودیت‌های فعلی
پرداخت فقط کارت‌به‌کارت با تأیید دستی (درگاه آنلاین اضافه نشده)؛ چندنود در نسخهٔ ۲٫۱ ساخته شده ولی ناقص است (بخش «چند سرور»)؛
برای WS پشت CDN از پورت‌های HTTPS قابل‌پروکسی کلادفلر (۴۴۳، ۲۰۵۳، ۲۰۸۳، ۲۰۸۷، ۲۰۹۶، ۸۴۴۳) استفاده کنید؛ SNI/dest ریلیتی را با دقت انتخاب کنید.

## توسعه
`go mod tidy && go build ./cmd/azad` · ساختار: `internal/{store,xray,service,web,bot,job,node,geo}` — وب و بات هر دو فقط از `service` استفاده می‌کنند. `node` پروتکل و عامل چندنود است و `geo` جدول رنج‌های IP ایران برای حدس اپراتور (به‌روزرسانی: `scripts/update-iran-asn.sh`). طراحی و محدودیت‌ها: `docs/MULTINODE.md` و `docs/ROADMAP.md`.

## هویت بصری
- **نام:** Azad (آزاد) · **شعارها:** «اینترنت حق همگان است» · «ئینتەرنێت، مافی هەمووانە» · "Internet is everyone's right"
- **نشان:** مربع گرد با گرادیان آبی → سبز‌آبی (`#2563eb` → `#14b8a6`) و حرف A با تیرک بال‌مانند و یک خورشید/پرنده. فایل‌ها: `assets/logo.svg`، `assets/logo-512.png` (آواتار GitHub و عکس پروفایل بات)، `assets/banner.svg` و `assets/banner.png` (بنر / Social preview).
- نشان و شعارها در پنل (ورود، هدر، فاوآیکون، فوتر)، صفحهٔ اشتراک کاربر، پیام خوش‌آمد بات و نصاب دیده می‌شوند. نام سازنده (**MedyaIT** و `www.medyait.com`) و «طراحی: سعید» در صفحهٔ ورود و پایین منوی پنل، پیام خوش‌آمد بات، نصاب و بنر هستند.

---
© **MedyaIT** — [www.medyait.com](https://www.medyait.com) · Azad · طراح: سعید

## Cloudflare WARP

پنل صفحهٔ **Cloudflare WARP** دارد. ابزار `wgcf` پروژهٔ غیررسمی شخص ثالث است و به Cloudflare ربطی ندارد. روی لینوکس‌های پشتیبانی‌شده، نصاب بعد از چک SHA-256 از متادیتای ریلیز GitHub سعی می‌کند باینری `wgcf` نسخهٔ ۲٫۳٫۱ را نصب کند. اگر این مرحلهٔ اختیاری رد شد، `azad warp install` را بزنید و پنل را دوباره باز کنید.

1. صفحهٔ **Cloudflare WARP** را باز کنید و یک حساب/پروفایل WARP بسازید.
2. اینباندهایی را که باید از WARP عبور کنند انتخاب و ذخیره کنید، بعد خروجی WireGuard در Xray را روشن کنید.
3. کنترل مستقل WireGuard سیستم از همان پروفایل یک رابط `azad-warp` می‌سازد و بالا می‌آورد. تنظیم `Table=off` عمداً مسیر پیش‌فرض سرور را عوض نمی‌کند. در پنل می‌توانید مسیرهای CIDR مشخص (غیر پیش‌فرض) اضافه کنید؛ مسیرهای `/0` و loopback/link-local/multicast رد می‌شوند تا دسترسی به سرور از دست نرود.

`wgcf` مقدار `client_id` حساب را ذخیره نمی‌کند. پنل آن را از API کلودفلر می‌گیرد (نیاز به HTTPS خروجی به `api.cloudflareclient.com`) و در `wgcf-account.toml` نگه می‌دارد. اگر یک پروفایل نیمه‌کاره روی سرور مانده، در صفحهٔ WARP دکمهٔ «تعمیر حساب» را بزنید؛ «حذف حساب» فایل‌ها را پاک می‌کند تا از اول شروع کنید.

فایل‌های حساب و پروفایل WARP با دسترسی محدود در `/etc/azad/warp` ذخیره می‌شوند. برای خروجی WireGuard در Xray، AZAD سه بایت reserved را از `client_id` ثبت‌شدهٔ حساب می‌سازد؛ رابط مستقل سیستم از پروفایل استاندارد wgcf و wg-quick استفاده می‌کند. مسیر WARP در Xray قوانین بلاک شبکهٔ خصوصی و BitTorrent را نگه می‌دارد. تونل سیستم جدا از Xray است و خودکار برای همهٔ پروسه‌های سرور استفاده نمی‌شود.

### تست WARP
در صفحهٔ WARP دکمهٔ «تست WARP» با یک Xray موقت از مسیر حساب WARP به صفحهٔ trace کلودفلر وصل می‌شود و IP خروجی و `warp=on` را نشان می‌دهد؛ اگر نشد، همان‌جا می‌گوید کجا شکست خورد (DNS، کانفیگ، شروع هسته یا خود تونل). «روشن کردن WARP» هم اول این تست را اجرا می‌کند و تونل مرده را روشن نمی‌کند، چون اینترنت کاربرهای مسیر WARP را قطع می‌کند. اگر تونل برنمی‌گردد، اول UDP خروجی به پورت `2408` کلودفلر را در فایروال سرور و Security Group/ACL بررسی کنید.

<br>

---

# Azad (آزاد)

> **اینترنت حق همگان است**
> **ئینتەرنێت، مافی هەمووانە**
> *Internet is everyone's right*

**MedyaIT** · [www.medyait.com](https://www.medyait.com) · designed and built by **Saeed**

🌐 <a id="en"></a>[⬆ فارسی](#fa) · **English**

**Current version: `v2.8.0`** · released 2026-12-23 · [Changelog](CHANGELOG.md)

An x-ui-style Xray panel with an **integrated Telegram sales bot**, no ads, a one-line installer, automatic SSL, and simple backup and migration.
Written in Go; the output is one binary plus Xray-core. Database: SQLite (a single file).

## Install (on any server, including EC2/Lightsail)
Repository: `github.com/medyait/azad`

**Install on the server** (Ubuntu/Debian, as root):
```bash
bash <(curl -Ls https://raw.githubusercontent.com/medyait/azad/main/install.sh) \
  --domain panel.example.com --email you@example.com --port 2053 \
  --bot-token "123:ABC" --admin-ids 111111111
```
For a separate subscription domain (recommended, see "The security package") add `--sub-domain sub.example.com`; it gets its own certificate.
Without `--domain` the panel comes up over HTTP (passwords travel unencrypted!); get a certificate later with `azad ssl --domain ...`.
**Panel or node?** Run the installer with no options at a keyboard (`bash <(curl -Ls …/install.sh)`) and it first asks whether this server should be "1) Panel" or "2) Node". For a node it asks for the panel address and the token from the Nodes page (the token is not shown as you type) and for the release (Enter means the latest; better the same version as the panel). On a server that is already a node, Enter keeps the saved address and token. With any option (`--domain`, `--node-panel`, …), on a server that already runs a panel, or in a piped install (`curl … | bash`) it asks nothing and behaves as before.
**AWS:** put the same command in User Data (`deploy/aws-user-data.sh`) and open ports 80, 443, the panel port and the inbound ports in the Security Group. The installer gives the same result wherever it runs, so for N servers repeat the same line.

If Azad is already installed and you run the installer again, your password and settings are not overwritten.

## Management: the `azad` command
`azad version` (show the installed version) · `azad` (menu) · `status|restart|log` · `setting -show|-username|-password|-port|-base random|-domain` ·
`backup [file]` · `restore [--check] file` · `migrate user@server [--domain D]` · `ssl --domain D [--sub]` · `update` · `uninstall`

- **Domains and SSL from the `azad` menu:** under "NETWORK / SECURITY" each part has its own item: "Panel domain + SSL" (the address the panel opens on) and "Subscription domain + SSL" (the address customers meet), each with an email and an optional Cloudflare token. "Remove subscription domain" clears the subscription domain and its certificate setting. "Show domains and security" prints the domains, the allowlist, the bind address and whether 2FA is on. If you locked yourself out: "Turn off 2FA" and "Open panel port to all IPs".

- **Encrypted backup:** `AZAD_BACKUP_PASS=xxx azad backup` (at least 10 characters, AES-256-GCM, an `.azb` file). A daily automatic backup on the server (last 7 kept) and, once you set a Telegram backup password, a locked copy to the admins. Older `.enc` and `.db.gz` files can still be restored.
- **Backup check:** `azad restore --check file` opens the file in a temporary copy (integrity_check, compatibility with the current schema, row counts, an admin login exists) and does not touch the service. `azad restore file` runs the same check before stopping the service; if the file is damaged the service is not stopped. The daily backup is checked right after it is made, and the admins are told if it is unusable.
- **New subscription link:** the 🔗 button on a client row on the Inbounds page. The old link stops working at once, current connections are not cut, and if the customer has Telegram the new link is sent to them.
- **Migration:** `azad migrate root@NEW_IP` installs the new server and restores the database there. Then change DNS; users' subscription links stay the same because the domain is the same.
- **Update:** `azad update` takes an automatic backup and rolls back by itself if the new version does not come up.

## Domain behind the Cloudflare proxy (orange cloud)
- **Works for:** **WS** and **gRPC** inbounds with **TLS** security (and the panel itself). **Does not work for:** Reality, raw TCP and any non-HTTP port.
- The inbound port must be one of Cloudflare's proxyable HTTPS ports: `443, 2053, 2083, 2087, 2096, 8443`. Cloudflare connects to the same port the client used, so links are correct without changes.
- In the Cloudflare dashboard: set SSL/TLS to **Full (strict)**; for gRPC turn on **gRPC** under Network; WebSockets is on by default.
- **Getting a certificate when the domain is proxied:** HTTP-01 does not work because DNS points at a Cloudflare IP. Use DNS validation: create an API token with `Zone:DNS:Edit` and `Zone:Zone:Read`, then
  `CF_TOKEN=xxxx bash install.sh --domain panel.example.com --email you@example.com`
  or on an installed server: `CF_TOKEN=xxxx azad ssl --domain panel.example.com`. Automatic renewal uses the same token.
- To create the inbound: security `tls`, network `ws`, Host field = your own domain, port = one of the ports above.
- **The visitor's real IP:** in Settings, fill "trusted proxies" with Cloudflare's IP list (https://www.cloudflare.com/ips). The `CF-Connecting-IP` / `X-Forwarded-For` headers are read only when the request arrives from one of these addresses. Without this setting the login rate limit sees all visitors as one address (Cloudflare's edge), and five wrong passwords from anyone lock everybody out. If the panel is opened directly, leave it empty.
- Limit: Cloudflare's terms of use restrict heavy proxy traffic, and the account may be limited.

## Live dashboard, online users and QR
- **Dashboard:** live download/upload speed (all users' traffic and the server's network card) with a chart, and server health: CPU, RAM, disk, load, uptime and Xray's memory (green/yellow/red). Updated every 2 seconds.
- **"Online" page:** every connected user with their IPs, last seen time, ⬇/⬆ speed, usage and device count. (Behind a CDN such as Cloudflare the IP shown is the CDN edge's, and the device limit is meaningless.)
- **Device type:** Xray protocols do not send the phone model or device type. Only when the same IP has downloaded the subscription link, the app and operating system are guessed from the User-Agent and shown next to the IP.
- **Device limit:** a maximum of simultaneous IPs per user (and a default in Settings). A "device" means one source IP (an IPv6 address is folded to its /64). The first IPs keep the slots, and an extra IP is blocked with a routing rule on the running core; a connection that was already open continues until it closes. Two devices behind one modem count as one, and switching between Wi-Fi and mobile data shows one extra device for a few minutes.
- **QR:** the "Link" button in the user list shows the QR of the subscription link (and of a single config), with copy and download buttons.
- **Subscription page for ordinary users:** when a user opens the subscription link in a browser, instead of encoded text they see a page with status, used traffic, days left, a QR, a copy button and buttons to open directly in Hiddify / v2rayNG / Streisand. Apps fetch the same link and get the normal content (for the raw text: `?raw=1`).
- **Bot:** after a payment is approved, a **QR image** is sent to the buyer along with the link; "My services" has a "📷 QR code" button.
- The `AZAD_TG_API` variable changes the Telegram API address (mirror / reverse proxy).

## Tests
`go test ./...` with a real Xray (`XRAY_TEST_BIN=/path/to/xray`) covers: login, CSRF and rate limit, creating a Reality inbound, a user, a QR, the subscription and its browser page, order/approve/renew/reject, backup and restore, **the whole sales bot flow with a simulated Telegram**, the live tracker with real traffic (online, IP, speed), team access rights, the SNI test and test links (the whole path from visitor to owner over real HTTP), and a panel with one node that runs its own real Xray. The table of Iranian IP ranges and the Persian-calendar conversion have unit tests too. The UI is tested with jsdom (not a real browser). These also run in GitHub Actions (the workflow named `test`).

## Sales flow (bot)
`/start` → buy → choose a plan → card number / payment note (panel settings) → the user sends a photo of the receipt → an admin presses "approve/reject" on Telegram →
the user and the service are created automatically (the same path as the manual create in the panel). "My services" shows remaining traffic/days and **renew**. Notices for running out of traffic/time are automatic.
After installing, go to the panel → Settings: bot token, admin IDs, card details, and create plans under Plans. (Get your numeric ID by sending `/id` to the bot.)

## Notifications and the Telegram mini app
- **Customer notices** (only for services bought through the bot that have a Telegram ID): warnings 3 days and 1 day before the end (with a renew button), a warning at 80% of the traffic, and a message when an extra device was blocked (at most once an hour). Each notice is sent once and re-armed by a renewal or a usage reset.
- **Admin notices:** Xray stopped, a failed restart, a backup failure (at most once an hour for each).
- **Change reports:** when an admin changes a service's traffic, expiry, enable/disable, device limit or usage (or deletes it), the customer gets a Telegram message. If "report to admins" is on, the same list also goes to the admins.
- **Admin connection:** in Settings enter the numeric ID or `@username` (get the number with `/id` in the bot). Every admin must press Start in the bot once. The "Test admin connection" button shows the real reason for a failure. An `@username` becomes a numeric ID with that account's first message to the bot.
- Each group can be turned off under Panel → Settings.
- **Mini app:** served on the subscription port (`sub_port`) under the random path `tg_app_path`; the full address is in Panel → Settings and appears as the menu button in the bot. It needs: a bot token, `server_domain` and a certificate (HTTPS). Customer: services, QR, renew and buying a plan. Admin (ID in `bot_admin_ids`): overview, approving/rejecting orders, users, online users. Settings, WARP, backup and inbound editing are deliberately not in the mini app.
- The user's identity is verified on every request from Telegram's `initData` (an HMAC signature with the bot token and, for an admin, Telegram's own Ed25519 signature); there is no session or cookie. An admin needs an up-to-date Telegram app. Telegram requires HTTPS for a mini app; if it does not open on port 2083, put it behind a proxy on 443 or use port 8443 (`sub_port`).
- The payment receipt is still sent as a photo in the bot chat.

## Team accounts and the SNI test
- **Team (Panel → Team):** the owner (the username in Settings) has everything. Make an account for each other person and give only the right they need: **SNI test**, **view status** (dashboard, inbounds, online users; no UUID, subscription link or private key) and **manage clients** (includes view status; no inbounds or settings). **Purchases, receipts and plans are the owner's alone** and no right gives access to them; the receipt on Telegram also reaches only the owner.
- Every team change and every login goes to the **activity log**. Old accounts that had the "approve purchases" right lose it the first time the new version starts.
- The mini app is for the owner only. When the owner's password changes, everyone including team members is logged out.
- **SNI test (Panel → SNI test):** the server is on AWS and cannot see the network inside Iran, so a team member who is in Iran tests the sites from their own browser (each site 3 times, the time to the first response). The server only checks TLS 1.3 and h2. The owner sees the results side by side and puts the best one into the Reality inbound with one button. A site that opens in the browser means it is not blocked on that network; it does not prove that Reality from this server works with that site. The last test is always a real connection with a client.
- For the test to run, the panel's CSP also has `connect-src https:` (scripts are still `'self'` only).
- **Test link for someone in Iran (Panel → SNI test → "Test link"):** give a name and a lifetime and make a link. "Copy message to send" gives a ready message with the link. A person in Iran opens the link and only presses "Start test"; no account or password is needed. The result arrives with the **date, time and operator** in the "Latest tests" table, and a Telegram message goes to the owner (Persian date, Tehran time, the best three sites). Nothing is applied to an inbound automatically; choosing and applying is up to you.
- **The operator is guessed from the IP** (the table of Iranian IP ranges is inside the program, and nobody's address is sent to another service). The tester can correct the guess from a list. It is only a guess: a virtual operator or a shared home connection may differ. If the panel is behind Cloudflare or a proxy, write its address under "trusted proxies" in Settings; otherwise every visitor looks like the same IP.
- **A test through a VPN or from outside Iran** is stored and shown with an "Outside Iran" label, but is not counted in the ranking. The link accepts only the sites fixed when it was made, it expires and can be cancelled, and it has limits on how often it is used. The link is on the (public) subscription port and does not reveal the panel's secret path.
- The table of IP ranges is a snapshot from when the version was built. To refresh it: `scripts/update-iran-asn.sh`.

## Routing in the subscription (Iran direct, ads blocked)
- **Settings → Routing in the subscription.** When on, the panel sends a routing profile with every subscription: Iranian sites and IPs go direct (no proxy), and advertising and malware/phishing are blocked. There are three custom lists (direct, always through the proxy, blocked), and the geo file addresses and the domestic DNS can be changed.
- **Only Happ and INCY** read this profile from the subscription's `routing` header (per their own documentation). Hiddify, v2rayNG, Streisand and the rest ignore the header, so for them the user still sets routing inside the app. The subscription body is not changed, so nothing breaks for other apps.
- The browser page of a subscription also has an "Apply routing" button for Happ.
- The geo files (`geoip.dat`, `geosite.dat`) are downloaded by the app itself. The default address is from the Chocolate4U/Iran-v2ray-rules project and must open from inside Iran; if it does not, set another address.
- It is off by default and **not tried in a real app**: the profile format comes from Happ's documentation. First test with a trial account in Happ that an Iranian site opens directly and ads are blocked.

## Plans with several locations and one shared quota
- **Plans → edit plan → Locations.** Every inbound you tick (on this server or on a node) is a location of the plan. When a purchase is approved, the customer gets a client on each location, all with **one subscription link** and **one shared quota and expiry**. The traffic of all locations is added up: 6 GB on one node and 5 GB on another is over a 10 GB plan, although neither is over 10 on its own.
- With no location ticked, a purchase makes one client on the default inbound, as before.
- **All or nothing:** if a location of the plan is switched off or deleted, the purchase is not approved and goes back to review (nothing is delivered halfway). Fix it and approve again.
- Editing one row (quota, expiry, on/off, usage reset) applies to every location of that customer; the row shows a "shared ×N" tag. Telegram warnings (expiry, 80% quota) are sent once, and the bot and mini app show one service per customer.
- A **renewal** renews the locations the customer already has, not the plan's current ones. A location added to a plan after the sale does not reach earlier customers.
- **The cut-off is not exact:** node traffic arrives every 10 seconds and the switch-off happens at the next sample, so a customer can use a little more than the quota (speed on all locations × a few seconds).
- Clients you made by hand on several inbounds with one subscription id keep separate quotas and are not changed.
- **Not tried on a real server with a real node.** Tests ran on loopback with a real Xray.

## More servers (nodes)
- **Panel → Nodes:** add a node (name, two-letter country, the server's domain or IP). The panel shows a token (once) and an install command; run it on the second server as root:
  `bash <(curl -Ls https://raw.githubusercontent.com/medyait/azad/main/install.sh) --node-panel https://panel.example.com:2053/path --node-token TOKEN`
  Only Xray and a small agent are installed on the node (no panel, no bot, no customer database). A few seconds later its state becomes "online".
  It is the same `install.sh` and the same binary as the panel; no separate script is needed. The command the panel gives pins the panel's own release with `--version vX.Y.Z`, so the node gets that version and not whatever GitHub calls latest. To update a node, run the same command again.
- **Node health (since 2.5.0):** the Nodes page shows "healthy / warning / problem" for each node with the reasons: offline (45 seconds of silence), Xray core down, a reported error, disk over 90% (97% and more is "problem"), memory over 90%, load above twice the core count, and an agent version that differs from the panel's. The agent sends CPU, memory, disk, load, server uptime and the number of core restarts every 10 seconds. The numbers are for the owner; team members with the view right see only the level, in the inbound list.
- **Updating a node from the panel (since 2.5.0):** an "Update" button on an outdated node that is online (and "Update outdated nodes" for all of them). The panel only sends its own version number. The agent downloads that official release from GitHub, checks the archive's SHA-256 against the release's `checksums.txt`, runs the new binary and checks that it really reports that version, then replaces itself (the previous binary stays beside it as `azad.old`) and the service restarts. If any check fails the binary is left alone and the reason is shown on the Nodes page. The agent never goes back to an older version.
- **One manual step:** agents from before 2.5.0 cannot update themselves and their service sees `/usr` as read-only. Run the install command from the Nodes page once more on each old node (new token from "New token"); after that, updates work from the panel. The page says so next to the node. An update replaces the agent only, not Xray.
- When creating an inbound, choose the **server** (this server or one of the nodes). An inbound cannot be moved to another server later. On a node: Reality or no security (it has no TLS certificate). Open the inbound's port in that server's firewall.
- A user on a node is applied about a second after it is added, deleted, expires or runs out of traffic (without restarting the node's Xray). Each node's traffic is counted exactly once. The subscription link carries the node's address and a "flag + node name" remark.
- **The panel must have SSL** (`azad ssl`): the token and the Reality keys travel this way. The node agent refuses to run without `https://`, unless you pass `--node-insecure` on a network you trust.
- **Online and device limit on nodes (since 2.7.0):** a node's customers appear on the Online page and in the dashboard's live numbers, with the node's name, the addresses the node saw and their speed. The node enforces the device limit itself, because only that core can see which addresses are connected: the panel sends each customer's limit in the state, the agent runs the same limiter as the panel and reports the devices it holds and the ones it refused. While no Online page is open the node sends no addresses and costs nothing extra; while one is open it reports every 3 seconds. The "extra device blocked" Telegram message reaches node customers too. The limit is per email, so a customer with an account on two servers has a separate limit on each. Agents from before 2.7.0 do not understand this and must be updated (the "Update" button on the Nodes page).
- **Not there yet:** ad blocking and WARP on a node, updating a node's Xray from the panel, a Telegram alert when a node goes down, a customer choosing one location. (Plans with several locations and a shared quota are built: see the section above.) Not tried on a real second server; details and limits: `docs/MULTINODE.md`.

## Security
A random panel path, PBKDF2 passwords, server-side sessions + a Strict cookie, CSRF protection, a login rate limit, checksum verification of the panel and Xray in the installer,
blocking private IPs on the Xray core (so users cannot reach AWS metadata or the internal network), and a BitTorrent block.
Order approval is idempotent (an order is never delivered twice).

### The security package (since 2.6.0)
The settings page has four tabs: **Panel and subscription** (an "Admin panel" part and, below a thin line, a "Subscription (customers)" part), **Security**, **Limits and routing** and **Bot and notifications**. Each tab shows only its own part, but there is one Save button for all of them (the security card has its own Apply button). The dashboard's security banner opens the Security tab directly.
All of it is under **Settings → Security**, and none of it is forced on you. The owner also gets a banner at the top of the dashboard when something needs attention.

- **Panel domain apart from the subscription domain.** Set a different domain as the "subscription domain" (say `sub.example.com`). Subscription links, direct links, QR codes, the Telegram mini app and the inbound form hints are built with it, so the panel's domain or IP appears in nothing a customer can see. Certificate: `azad ssl --domain sub.example.com --sub` (or `--sub-domain` at install time). It serves the subscription port and TLS inbounds; the panel certificate stays on the panel port only. Nodes and the node install command use the panel domain. Suggestion: put the subscription domain behind Cloudflare (orange cloud) and keep the panel domain unproxied, or give the panel no domain at all and open it only from allowed IPs.
- **Two-factor login (TOTP) for the owner.** A 6-digit code from Google Authenticator, Aegis, 2FAS and the like. Each code is accepted once. 8 recovery codes are shown a single time. Guessing is limited per IP and overall. Turning it off from the panel needs the password and a code. If you lose the phone and the recovery codes: `azad setting -no-2fa` on the server. Team members are not asked for a code.
- **Allowed IPs for the panel port.** One IP or range per line. Anyone else does not even see the panel certificate: their connection is closed before TLS. The server itself is always allowed; registered nodes reach only the agents' API. If nginx or another proxy on this server stands in front of the panel, list its address under "trusted proxies", or its requests are refused while the list is on. The panel refuses a list that would lock you out: it can only be saved from an address inside it. From the CLI: `azad setting -panel-allow "1.2.3.4,5.6.7.0/24"`, and `-panel-allow off` to clear it.
- **Listen address (bind).** `-panel-bind 127.0.0.1` opens the panel to this machine only (SSH tunnel or a reverse proxy). The subscription port and the mini app are not affected. Nodes cannot reach the panel either, so do not combine it with nodes. Changing it needs a restart. Clear it with `-panel-bind all`.
- **Refuse Iran on the server (optional, off by default).** Two Xray rules, `geoip:ir` and `domain:ir`, to the blackhole. It reaches nodes too. Apps that route Iranian traffic direct by themselves (Happ and INCY with the routing profile) never send it here. Everyone else cannot open Iranian sites. Sites outside `.ir` that are hosted in Iran are not blocked.
- **Open-port warning.** The panel remembers the last 24 hours: if unknown public IPs connected to the panel port it warns in red (they saw the panel domain's certificate). If the allowlist is working it shows how many strangers were turned away. Other warnings: 2FA off, panel without HTTPS, panel and subscription on one domain, a separate subscription domain without its own certificate.

### Security changes in 2.8.0
- **Sessions live on the server.** The browser holds a random token and the database only its hash. Signing out, a new password and switching 2FA on end sessions at once. **Settings → Security → Open sessions** signs other devices out.
- **The password is asked again** for a new password, username, bot token, Telegram admins, card details or backup password, for downloading a backup, and for creating team accounts and node tokens (plus the 2FA code when it is on). It is not asked again for 10 minutes.
- **A backup never holds a login, and is always locked once it leaves the server.** The file downloaded from the panel and the one sent to Telegram are locked with your password (AES-256-GCM, `.azb`). Nothing is sent to Telegram until you set a backup password.
- **The mini app's admin section** needs Telegram's own signature as well as the bot token, so a leaked token alone does not make anyone an admin. The Reality private key is not sent to the mini app. The whole admin section can be switched off.
- **The Xray core no longer records who connected from where to which site.** An old log that held this is emptied at the first start.
- **A node** reaches only the agents' API, not the login page, and the traffic numbers it sends have a ceiling.
- **The subscription port** gives the same 404 to every unknown address.

**After updating from a version before 2.8.0:** everyone signs in again once. If an unlocked backup ever went to Telegram or elsewhere, delete those files, replace the bot token in BotFather, change the panel password, and switch 2FA off and on again.

**Limits (honestly):**
- The cloud Security Group is the real first layer: close the panel port to everyone except your own IP. The allowlist is the second layer and does not replace it.
- The open-port warning is evidence of what connected, not a scan from outside. It resets when the panel restarts and cannot see what nobody has tried yet.
- A node's outgoing IP can differ from the address you registered. Then add it to the list by hand.
- 2FA covers the owner, not team members. The "code needed" answer at login shows that the password was right.
- Mini app admin: whoever holds the bot token can lure an admin to a fake page and use the signed data for up to 2 hours. If the token leaks, replace it at once.
- The TOTP secret sits in the same database as the password hash; whoever takes the database has both.
- This package has not been tried in a real browser, a real Telegram or on a real AWS server (see "Test status").

## Test status
- **Run and passed (with a real Xray 26.11.9):** Reality/TLS/WS/gRPC/Trojan/VMess configs are accepted; live add/remove of a user; traffic counting (absolute counters, no core reset) with real traffic, and no traffic lost when the core stops; the private-IP block.
  `XRAY_TEST_BIN=/path/to/xray go test ./internal/xray -v`
- **Runs in CI (workflow `test`):** the `store` and `web` tests with the real SQLite (`modernc.org/sqlite`). In this version's build environment the same tests were run and passed with a replacement driver over the system libsqlite3 and a real Xray; the project's own driver could not be downloaded there.
- **The 2.6.0 security package (run):** TOTP against the RFC 6238 vectors, login with and without a code, replay refusal, recovery codes, the guess limit, the allowlist on the raw TCP connection and on HTTP, bind, the separate subscription domain and certificate, the Iran block with a real Xray (`.ir` and Iranian IP traffic is blocked, `example.com` is not) and its arrival at a node agent. Each test was checked by breaking the code on purpose and seeing it fail.
- **Not run on any real server or Telegram:** the security package (real browser, real AWS and Cloudflare, issuing a real certificate for the subscription domain), a node on a real second server, a test link from the phone of a real user in Iran (and whether the operator is guessed correctly), a real browser, the mini app inside Telegram, `setChatMenuButton`, fetching `client_id` from Cloudflare's API, the device limit with several real IPs, and the install scripts (`shellcheck` is clean).
  Before real sales, test the whole flow once on a trial VPS (install → create an inbound/user → buy with the bot and the mini app → backup/restore).

## Current limits
Payment is card-to-card with manual approval only (no online gateway); nodes are built in version 2.1 but incomplete (see "More servers");
for WS behind a CDN use Cloudflare's proxyable HTTPS ports (443, 2053, 2083, 2087, 2096, 8443); choose the Reality SNI/dest carefully.

## Development
`go mod tidy && go build ./cmd/azad` · layout: `internal/{store,xray,service,web,bot,job,node,geo}`: the web UI and the bot both use only `service`. `node` is the multi-node protocol and agent, and `geo` is the table of Iranian IP ranges used to guess the operator (refresh with `scripts/update-iran-asn.sh`). Design and limits: `docs/MULTINODE.md` and `docs/ROADMAP.md` (English).

## Visual identity
- **Name:** Azad (آزاد) · **Slogans:** "اینترنت حق همگان است" · "ئینتەرنێت، مافی هەمووانە" · "Internet is everyone's right"
- **Mark:** a rounded square with a blue → teal gradient (`#2563eb` → `#14b8a6`) and an "A" whose crossbar is a wing, with a sun/bird. Files: `assets/logo.svg`, `assets/logo-512.png` (GitHub avatar and the bot's profile picture), `assets/banner.svg` and `assets/banner.png` (banner / social preview).
- The mark and slogans appear in the panel (login, header, favicon, footer), the customer subscription page, the bot's welcome message and the installer. The maker's name (**MedyaIT**, `www.medyait.com`) and "Designed by Saeed" appear on the login page and at the bottom of the panel menu, in the bot's welcome message, the installer and the banner.

## Cloudflare WARP

The admin panel includes a **Cloudflare WARP** page. The `wgcf` utility is an unofficial third-party project and is not affiliated with Cloudflare. On supported Linux servers the installer attempts to install the pinned `wgcf` 2.3.1 binary after verifying its SHA-256 digest from GitHub release metadata. If that optional step is skipped, run `azad warp install` and reload the panel.

1. Open **Cloudflare WARP** in the admin panel and create a WARP account/profile.
2. Select the inbounds that should use WARP, save the route selection, then enable the Xray WireGuard outbound.
3. The independent system WireGuard control creates/starts an `azad-warp` interface from the same profile. Its `Table=off` setting intentionally avoids replacing the server's default route. You can add explicit non-default CIDR routes in the panel; `/0` routes and loopback/link-local/multicast routes are rejected to protect server access.

`wgcf` does not save the account `client_id`, so the panel asks the Cloudflare API for it (needs outbound HTTPS to `api.cloudflareclient.com`) and stores it in `wgcf-account.toml`. If a half-made profile is left on the server, use **Repair account** on the WARP page; **Delete account** removes the files so you can start over.

WARP account and profile files are stored under `/etc/azad/warp` with restrictive permissions. For the Xray WireGuard outbound, AZAD derives the three WARP reserved bytes from the registered account `client_id`; the standalone system interface uses the standard wgcf profile and wg-quick. The Xray WARP route preserves the existing private-network and BitTorrent block rules. The system tunnel is separate from Xray and is not automatically used by every process on the host.

### WARP test
On the WARP page, the "Test WARP" button connects through the WARP account to Cloudflare's trace page using a temporary Xray, and shows the exit IP and `warp=on`; if it fails, it says where (DNS, config, core start or the tunnel itself). "Turn on WARP" also runs this test first and does not turn on a dead tunnel, because that would cut the internet for users on the WARP route. If the tunnel does not come back, first check outbound UDP to Cloudflare's port `2408` in the server firewall and the Security Group/ACL.

---
© **MedyaIT** — [www.medyait.com](https://www.medyait.com) · Azad · designed by Saeed
