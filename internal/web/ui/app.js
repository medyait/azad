import {html,render,useState,useEffect,useRef,useErrorBoundary} from './vendor/preact-htm.js';

// ---------- prefs & i18n ----------
const ls=(k,v)=>{try{return v===undefined?localStorage.getItem(k):localStorage.setItem(k,v)}catch{return null}};
// colour themes; each is a block of variables in app.css
const THEMES=['dark','black','navy','forest','plum','dim','light','sepia'];
let lang=ls('az_lang')||'fa', theme=ls('az_theme')||'dark';
if(!THEMES.includes(theme))theme='dark';
const D={
 fa:{madeBy:'طراحی: سعید',ndHealth:'سلامت',ndRes:'منابع',ndVer:'نسخه',ndDisk:'دیسک',ndLoad:'لود',hOk:'سالم',hWarn:'هشدار',hBad:'مشکل',r_offline:'قطع است',r_core:'هستهٔ Xray بالا نیست',r_error:'خطا گزارش شده',r_disk:'دیسک پر است',r_mem:'رم پر است',r_load:'بار سیستم زیاد است',r_version:'نسخه با پنل فرق دارد',ndAgentUp:'آپ‌تایم عامل',ndRestarts:'ری‌استارت هسته',ndUpdate:'آپدیت',ndUpdateAll:'آپدیت نودهای قدیمی ({n})',ndOutdated:'قدیمی',ndUpPending:'در صف آپدیت…',ndUpDownloading:'در حال دانلود…',ndUpInstalling:'در حال نصب…',ndUpRestarting:'در حال ری‌استارت…',ndUpDone:'آپدیت شد',ndUpFailed:'آپدیت ناموفق:',ndUpAsked:'درخواست آپدیت فرستاده شد',ndUpConfirm:'نود {name} به نسخهٔ {v} آپدیت شود؟ عامل از ریلیز رسمی دانلود می‌کند، چک‌سام را می‌سنجد و سرویس نود چند ثانیه ری‌استارت می‌شود؛ کاربرهای همان نود لحظه‌ای قطع و وصل می‌شوند.',ndUpAllConfirm:'{n} نود به نسخهٔ {v} آپدیت شوند؟ هر نود چند ثانیه ری‌استارت می‌شود.',ndWhy_dev:'این پنل شمارهٔ نسخه ندارد (ساخت محلی)، پس نسخه‌ای برای نصب نیست.',ndWhy_offline:'نود آنلاین نیست.',ndWhy_same:'نود همین نسخه را دارد.',ndWhy_newer:'نسخهٔ نود از پنل جدیدتر است؛ اول پنل را آپدیت کن.',ndWhy_oldAgent:'عامل این نود قدیمی است (قبل از 2.5.0) و خودش را آپدیت نمی‌کند. دستور نصب همین صفحه را یک بار روی آن سرور اجرا کن.',ndWhy_readonly:'سرویس نود اجازهٔ نوشتن روی باینری را ندارد. دستور نصب همین صفحه را یک بار روی آن سرور اجرا کن.',ndWhy_busy:'آپدیت در جریان است.',loginBad:'نام کاربری یا رمز عبور اشتباه است',loginMany:'تلاش ناموفق زیاد بود؛ چند دقیقه بعد دوباره تلاش کنید',shared:'مشترک',sharedTip:'حجم و انقضا بین همهٔ لوکیشن‌های این مشتری مشترک است؛ ویرایش یکی روی همه اعمال می‌شود.',pLocs:'لوکیشن‌ها (هر خرید روی همه‌ی آن‌ها کلاینت می‌سازد)',pLocsHint:'اگر هیچ‌کدام انتخاب نشود، خرید روی اینباند پیش‌فرض یک کلاینت می‌سازد.',pLocsMany:'مشتری روی {n} لوکیشن کلاینت می‌گیرد، با یک لینک اشتراک و یک حجم مشترک. تمدید فقط همین لوکیشن‌ها را تمدید می‌کند.',pLocsOne:'مشتری فقط روی همین یک لوکیشن کلاینت می‌گیرد.',pLocsCol:'لوکیشن',pLocsDefault:'پیش‌فرض',thisServer:'همین سرور',offTag:'خاموش',sRoute:'مسیریابی در اشتراک',routeOn:'ارسال پروفایل مسیریابی همراه اشتراک',routeIr:'سایت‌ها و IPهای ایران مستقیم (بدون پراکسی)',routeAds:'بلاک تبلیغات',routeMal:'بلاک بدافزار، فیشینگ و استخراج‌گر ارز',routeDirect:'دامنه‌های اضافهٔ مستقیم',routeProxy:'دامنه‌های اضافهٔ همیشه از پراکسی',routeBlock:'دامنه‌های اضافهٔ بلاک',routeListHint:'هر خط یک دامنه (مثل shaparak.ir) یا geosite:نام. حداکثر ۱۰۰ مورد در هر لیست.',routeGeoIP:'آدرس geoip.dat',routeGeoSite:'آدرس geosite.dat',routeDns:'DNS داخلی برای نام‌های مستقیم',routeApps:'فقط Happ و INCY این پروفایل را از اشتراک می‌خوانند (طبق مستندات خودشان؛ روی برنامهٔ واقعی امتحان نشده). Hiddify، v2rayNG، Streisand و بقیه آن را نادیده می‌گیرند و مسیریابی را باید کاربر در خود برنامه تنظیم کند. فایل‌های geo را خود برنامه دانلود می‌کند، پس آدرسشان باید از داخل ایران باز شود.',dash:'داشبورد',inb:'اینباندها',plan:'پلن‌ها',ord:'سفارش‌ها',warp:'WARP',set:'تنظیمات',logout:'خروج',login:'ورود',user:'نام کاربری',pass:'رمز عبور',
  net:'ارتباط با سرور برقرار نشد',cancel:'انصراف',ok:'تأیید',xray:'Xray',running:'در حال اجرا',stopped:'متوقف',inbounds:'اینباندها',clients:'کاربران',
  active:'فعال',review:'سفارش در انتظار بررسی',up:'آپلود',down:'دانلود',restart:'ری‌استارت Xray',restartQ:'Xray ری‌استارت شود؟ اتصال کاربران چند ثانیه قطع میشود.',
  restarted:'Xray ری‌استارت شد',cpu:'CPU',ram:'RAM',disk:'فضای دیسک',load:'بار سیستم',cores:'هسته',free:'آزاد',speed:'سرعت شبکه',online:'کاربر آنلاین',uptime:'آپتایم سرور',xrayMem:'رم Xray',traffic:'ترافیک کل کاربران',theme:'تم',lang:'English',ads:'بلاک تبلیغات',adsHint:'دامنه‌های تبلیغاتی و ردیاب در سرور مسدود میشن و حجم کاربر مصرف نمیشه.',adOn:'بلاک تبلیغات روشن شد',adOff:'بلاک تبلیغات خاموش شد',sent:'ارسال / دریافت',usage:'مصرف کل',totInb:'تعداد اینباند',addInb:'افزودن اینباند',addCl:'افزودن کاربر',search:'جستجو',remark:'نام',port:'پورت',clientsC:'کاربران',expiry:'انقضا',edit:'ویرایش',del:'حذف',delClQ:'این کاربر حذف شود؟',save:'ذخیره',email:'ایمیل / نام',gb:'حجم (GB، ۰ = نامحدود)',days:'روز (۰ = بدون انقضا)',expDate:'تاریخ انقضا (خالی = نامحدود)',inbound:'اینباند',link:'لینک اتصال',sub:'لینک ساب‌اسکریپشن',copy:'کپی',copied:'کپی شد',noClients:'کاربری وجود ندارد',saved:'ذخیره شد',enabled:'فعال'},
 en:{madeBy:'Designed by Saeed',ndHealth:'Health',ndRes:'Resources',ndVer:'Version',ndDisk:'Disk',ndLoad:'Load',hOk:'Healthy',hWarn:'Warning',hBad:'Problem',r_offline:'offline',r_core:'Xray core is down',r_error:'an error was reported',r_disk:'disk is nearly full',r_mem:'memory is nearly full',r_load:'high system load',r_version:'version differs from the panel',ndAgentUp:'Agent uptime',ndRestarts:'Core restarts',ndUpdate:'Update',ndUpdateAll:'Update outdated nodes ({n})',ndOutdated:'outdated',ndUpPending:'Update queued…',ndUpDownloading:'Downloading…',ndUpInstalling:'Installing…',ndUpRestarting:'Restarting…',ndUpDone:'Updated',ndUpFailed:'Update failed:',ndUpAsked:'Update requested',ndUpConfirm:'Update node {name} to version {v}? The agent downloads the official release, checks its checksum, and the node service restarts for a few seconds; users on that node are cut off for a moment.',ndUpAllConfirm:'Update {n} nodes to version {v}? Each node restarts for a few seconds.',ndWhy_dev:'This panel has no release number (local build), so there is no version to install.',ndWhy_offline:'The node is not online.',ndWhy_same:'The node already runs this version.',ndWhy_newer:'The node is newer than the panel; update the panel first.',ndWhy_oldAgent:'This node\'s agent is from before 2.5.0 and cannot update itself. Run the install command from this page once on that server.',ndWhy_readonly:'The node\'s service may not write its own binary. Run the install command from this page once on that server.',ndWhy_busy:'An update is in progress.',loginBad:'Wrong username or password',loginMany:'Too many failed attempts; try again in a few minutes',shared:'shared',sharedTip:'One quota and expiry for all of this customer\'s locations; editing one applies to all.',pLocs:'Locations (a purchase makes a client on each)',pLocsHint:'With none ticked, a purchase makes one client on the default inbound.',pLocsMany:'The customer gets a client on {n} locations, one subscription link and one shared quota. A renewal covers only the locations they already have.',pLocsOne:'The customer gets a client on this one location only.',pLocsCol:'Locations',pLocsDefault:'default',thisServer:'this server',offTag:'off',sRoute:'Routing in the subscription',routeOn:'Send a routing profile with the subscription',routeIr:'Iranian sites and IPs go direct (no proxy)',routeAds:'Block advertising',routeMal:'Block malware, phishing and crypto-miners',routeDirect:'Extra domains: direct',routeProxy:'Extra domains: always through the proxy',routeBlock:'Extra domains: blocked',routeListHint:'One domain per line (like shaparak.ir) or geosite:name. At most 100 per list.',routeGeoIP:'geoip.dat address',routeGeoSite:'geosite.dat address',routeDns:'Domestic DNS for direct names',routeApps:'Only Happ and INCY read this profile from the subscription (per their own documentation; not tried in a real app). Hiddify, v2rayNG, Streisand and the rest ignore it, and the user has to set routing in the app. The app downloads the geo files itself, so those addresses must open from inside Iran.',dash:'Dashboard',inb:'Inbounds',plan:'Plans',ord:'Orders',warp:'WARP',set:'Settings',logout:'Log out',login:'Log in',user:'Username',pass:'Password',
  net:'Could not reach the server',cancel:'Cancel',ok:'OK',xray:'Xray',running:'Running',stopped:'Stopped',inbounds:'Inbounds',clients:'Clients',
  active:'active',review:'Orders awaiting review',up:'Upload',down:'Download',restart:'Restart Xray',restartQ:'Restart Xray? Clients disconnect for a few seconds.',
  restarted:'Xray restarted',cpu:'CPU',ram:'RAM',disk:'Storage',load:'Load average',cores:'cores',free:'free',speed:'Network speed',online:'Users online',uptime:'Server uptime',xrayMem:'Xray memory',traffic:'Total user traffic',theme:'Theme',lang:'فارسی',ads:'Ad blocker',adsHint:'Ad and tracker domains are blocked on the server, so they never use client traffic.',adOn:'Ad blocker enabled',adOff:'Ad blocker disabled',sent:'Sent / Received',usage:'Total usage',totInb:'Total inbounds',addInb:'Add inbound',addCl:'Add client',search:'Search',remark:'Remark',port:'Port',clientsC:'Clients',expiry:'Expiry',edit:'Edit',del:'Delete',delClQ:'Delete this client?',save:'Save',email:'Email / name',gb:'Quota (GB, 0 = unlimited)',days:'Days (0 = no expiry)',expDate:'Expiry date (empty = never)',inbound:'Inbound',link:'Connection link',sub:'Subscription link',copy:'Copy',copied:'Copied',noClients:'No clients',saved:'Saved',enabled:'Enabled'}};
Object.assign(D.fa,{adb:'بلاک تبلیغات',manage:'مدیریت',newInb:'اینباند جدید',editInb:'ویرایش اینباند',pickPreset:'نوع اتصال رو انتخاب کن. بقیه‌ی چیزها خودکار پر میشه.',recommended:'پیشنهادی',
 p_reality:'Reality',p_realityd:'سریع و بدون نیاز به دامنه یا گواهی SSL. برای بیشتر کاربرها همین بهترینه.',
 p_ws:'WebSocket + TLS',p_wsd:'پشت CDN (مثل Cloudflare) هم کار میکنه. دامنه و گواهی SSL لازم داره.',
 p_grpc:'gRPC + TLS',p_grpcd:'شبیه WebSocket ولی با gRPC. دامنه و گواهی SSL لازم داره.',
 p_adv:'پیشرفته',p_advd:'پروتکل، شبکه و امنیت رو خودت انتخاب کن (VLESS، VMess، Trojan).',needSsl:'اول دامنه و گواهی SSL رو تنظیم کن (دستور azad ssl).',
 preset:'نوع',change:'تغییر',back:'برگشت',create:'ساخت اینباند',remarkPh:'خالی = خودکار',freePort:'پورت آزاد',badPort:'پورت باید بین ۱ تا ۶۵۵۳۵ باشه',created:'اینباند ساخته شد. حالا اولین کاربر رو اضافه کن.',
 dest:'سایت مقصد (Dest)',sni:'SNI',scan:'اسکن',findTargets:'پیدا کردن مقصد مناسب',scanning:'در حال اسکن…',
 scanHint:'اسکن از روی همین سرور انجام میشه. نشون میده سایت از اینجا قابل استفاده هست یا نه؛ اینکه از کشور کاربرهات باز میشه یا نه رو نشون نمیده.',
 feasible:'قابل استفاده',notFeasible:'مناسب نیست',sniUsed:'SNI',tlsVer:'نسخه TLS',cert:'گواهی',expires:'انقضا',daysLeft:'روز مانده',chain:'اندازه‌ی زنجیره‌ی گواهی',latency:'تأخیر',
 rTls:'TLS 1.3 پشتیبانی نمیشه',rH2:'h2 پشتیبانی نمیشه',found:'مقصدهای قابل استفاده (سریع‌ترین اول)',useIt:'استفاده',noneFound:'هیچ مقصد مناسبی پیدا نشد؛ شبکه‌ی سرور رو چک کن یا یک سایت دلخواه رو اسکن کن.',
 advanced:'تنظیمات پیشرفته',protocol:'پروتکل',network:'شبکه',security:'امنیت',fingerprint:'Fingerprint',path:'مسیر (ws) / serviceName (grpc)',host:'Host / SNI (خالی = دامنه‌ی سرور)',pubKey:'کلید عمومی',shortId:'Short ID',
 domainIs:'دامنه‌ی سرور: ',noDomain:'دامنه‌ی سرور تنظیم نشده؛ لینک‌ها با آی‌پی ساخته میشن و TLS درست کار نمیکنه.',
 noInb:'هنوز اینباندی نداری',noInbD:'اولین اینباند رو بساز؛ چند ثانیه بیشتر وقت نمیگیره.',addClHere:'افزودن کاربر',
 adsOnHint:'بلاکر خاموشه. لیست‌ها فقط وقتی روشن باشه اعمال میشن.',adData:'داده‌ی تبلیغات',adSource:'منبع',
 srcLoyal:'کامل (Loyalsoldier)',srcLoyalD:'حدود ۲۰۰ هزار دامنه، جامع‌ترین گزینه. مخزن شخص ثالثه و گاهی ممکنه سایت سالمی هم ببنده.',
 srcV2:'سبک (v2fly رسمی)',srcV2D:'حدود ۹۰۰ دامنه. کم‌خطاست ولی خیلی از تبلیغ‌ها رو رد میکنه.',
 adBuiltin:'داده‌ی همراه نصب Xray',adUpdatedOn:'آپدیت‌شده در',adEntries:'دامنه‌ی تبلیغاتی',adNever:'هنوز آپدیت نشده؛ تا آپدیت نکنی همین داده‌ی همراه نصب استفاده میشه.',
 adUpdate:'آپدیت لیست',adUpdating:'در حال دانلود و تست…',adDone:'لیست آپدیت شد',adReset:'برگشت به داده‌ی نصب',adResetQ:'به داده‌ی همراه نصب برگردیم؟',adResetDone:'به داده‌ی نصب برگشت',
 adAuto:'آپدیت خودکار هفتگی',adAutoHint:'هر آپدیت Xray رو چند ثانیه ری‌استارت میکنه و اتصال کاربرها قطع میشه. اگه آپدیت خراب باشه، قبل از اعمال رد میشه و داده‌ی قبلی میمونه.',adNext:'نوبت بعدی',
 adLastErr:'آخرین خطا',adSrcNote:'منبع انتخابی با زدن «آپدیت لیست» اعمال میشه. الان داده‌ی منبع دیگه‌ای نصبه.',
 adCustom:'سایت‌های دلخواه برای بلاک',adCustomHint:'هر خط یک سایت. example.com خودش و همه‌ی زیردامنه‌هاش رو میبنده. full:ads.example.com فقط همون یک آدرس. keyword:tracker هر آدرسی که این کلمه توش باشه. خط‌هایی که با # شروع بشن توضیح حساب میشن.',
 adCustomSave:'ذخیره‌ی لیست',adCustomSaved:'لیست ذخیره شد',adRules:'قانون',adLimits:'این روش فقط دامنه‌ها رو میبنده. تبلیغی که از همون دامنه‌ی محتوا میاد (مثل بخشی از تبلیغ‌های یوتیوب) بسته نمیشه. روی همه‌ی کاربرها اعمال میشه.'});
Object.assign(D.en,{adb:'Ad blocker',manage:'Manage',newInb:'New inbound',editInb:'Edit inbound',pickPreset:'Pick a connection type. Everything else is filled in for you.',recommended:'Recommended',
 p_reality:'Reality',p_realityd:'Fast, and needs no domain or SSL certificate. The best choice for most people.',
 p_ws:'WebSocket + TLS',p_wsd:'Also works behind a CDN such as Cloudflare. Needs a domain and an SSL certificate.',
 p_grpc:'gRPC + TLS',p_grpcd:'Like WebSocket but over gRPC. Needs a domain and an SSL certificate.',
 p_adv:'Advanced',p_advd:'Choose protocol, network and security yourself (VLESS, VMess, Trojan).',needSsl:'Set up a domain and SSL certificate first (command: azad ssl).',
 preset:'Type',change:'Change',back:'Back',create:'Create inbound',remarkPh:'empty = automatic',freePort:'Free port',badPort:'Port must be between 1 and 65535',created:'Inbound created. Now add the first client.',
 dest:'Target site (Dest)',sni:'SNI',scan:'Scan',findTargets:'Find a good target',scanning:'Scanning…',
 scanHint:'The scan runs from this server. It shows whether the site is usable from here; it does not show whether it opens from your clients\' country.',
 feasible:'Feasible',notFeasible:'Not suitable',sniUsed:'SNI used',tlsVer:'TLS version',cert:'Certificate',expires:'Expires',daysLeft:'days left',chain:'Certificate chain size',latency:'Latency',
 rTls:'TLS 1.3 is not supported',rH2:'h2 is not supported',found:'Usable targets (fastest first)',useIt:'Use',noneFound:'No suitable target found; check the server network or scan a site of your own.',
 advanced:'Advanced settings',protocol:'Protocol',network:'Network',security:'Security',fingerprint:'Fingerprint',path:'Path (ws) / serviceName (grpc)',host:'Host / SNI (empty = server domain)',pubKey:'Public key',shortId:'Short ID',
 domainIs:'Server domain: ',noDomain:'No server domain is set; links use the IP address and TLS will not validate.',
 noInb:'No inbounds yet',noInbD:'Create the first one; it takes a few seconds.',addClHere:'Add client',
 adsOnHint:'The blocker is off. Lists only apply while it is on.',adData:'Ad data',adSource:'Source',
 srcLoyal:'Full (Loyalsoldier)',srcLoyalD:'About 200k domains, the most thorough option. A third-party repository; it can occasionally block a harmless site.',
 srcV2:'Light (official v2fly)',srcV2D:'About 900 domains. Few false positives, but it misses many ads.',
 adBuiltin:'Data shipped with the Xray install',adUpdatedOn:'Updated on',adEntries:'ad domains',adNever:'Not updated yet; the data shipped with the install is used until you update.',
 adUpdate:'Update list',adUpdating:'Downloading and testing…',adDone:'List updated',adReset:'Back to installed data',adResetQ:'Go back to the data shipped with the install?',adResetDone:'Back to the installed data',
 adAuto:'Weekly automatic update',adAutoHint:'Each update restarts Xray for a few seconds and clients reconnect. A bad update is rejected before it is applied and the previous data stays.',adNext:'Next run',
 adLastErr:'Last error',adSrcNote:'The chosen source applies when you press "Update list". Data from the other source is installed now.',
 adCustom:'Your own sites to block',adCustomHint:'One site per line. example.com blocks it and all its subdomains. full:ads.example.com blocks only that host. keyword:tracker blocks any host containing the word. Lines starting with # are comments.',
 adCustomSave:'Save list',adCustomSaved:'List saved',adRules:'rules',adLimits:'This only blocks domains. Ads served from the same domain as the content (such as some YouTube ads) are not blocked. It applies to all clients.'});
Object.assign(D.fa,{rotLink:'لینک اشتراک جدید',rotQ:'یک لینک اشتراک جدید ساخته بشه؟ لینک قبلی همین لحظه از کار می‌افته (اگه مشتری چند اینباند داره، همه‌ی لینک‌هاش با هم عوض میشن). اتصال‌های فعلی قطع نمیشن.',rotDone:'لینک جدید ساخته شد. لینک قبلی دیگه کار نمی‌کنه.',rotTold:'لینک جدید ساخته شد و برای مشتری تو تلگرام فرستاده شد.',resetUse:'ریست مصرف',resetQ:'مصرف این کاربر صفر بشه؟',onl:'کاربران',onlUsers:'کاربر آنلاین',limitProblem:'محدودیت دستگاه کامل اعمال نمی‌شود:',onlAddrs:'آی‌پی متصل',onlBlocked:'آی‌پی مسدودشده',onlNone:'الان کسی آنلاین نیست',onlNoneD:'هر کاربر که وصل بشه همین‌جا نشون داده میشه. صفحه خودش هر ۳ ثانیه تازه میشه.',
 colUser:'کاربر',colAddr:'آدرس‌های متصل',colDev:'دستگاه',colSpeed:'سرعت',colUsage:'مصرف',now:'الان',agoS:'ثانیه پیش',agoM:'دقیقه پیش',blockedTag:'مسدود',onlyBlocked:'فقط مسدودها',
 onlNote:'«دستگاه» یعنی یک آی‌پی مبدأ. Xray مدل گوشی یا نوع دستگاه رو نمیبینه و بین پروتکل‌ها هم چنین چیزی رد و بدل نمیشه. اسم برنامه و سیستم‌عامل فقط وقتی کنار آی‌پی میاد که همون آی‌پی اشتراک رو دانلود کرده باشه، و حدسیه. دو دستگاه پشت یک مودم یک آی‌پی دارن و یکی حساب میشن؛ عوض کردن وای‌فای و دیتا یک آی‌پی تازه میسازه که برای چند دقیقه دستگاه دوم حساب میشه. دستگاه اضافه تا حدود ۱۰ ثانیه بعد قطع میشه. محدودیت روی هر سرور جدا حساب میشه: سرور اصلی و هر نود.',
 devLimit:'محدودیت دستگاه',devLimitHint:'حداکثر آی‌پی هم‌زمان. ۰ یعنی نامحدود. آی‌پی اضافه که وصل بشه مسدود میشه؛ اتصالی که از قبل باز بوده تا بسته شدنش ادامه پیدا میکنه.',devDefault:'پیش‌فرض تنظیمات',
 defLimit:'محدودیت دستگاه پیش‌فرض',defLimitHint:'برای کاربرهای جدید (پنل و ربات). ۰ یعنی نامحدود.',
 planNew:'پلن جدید',planEdit:'ویرایش پلن',pName:'نام',pGb:'حجم (گیگ، ۰ = نامحدود)',pDays:'مدت (روز، ۰ = نامحدود)',pPrice:'قیمت (تومان)',nameReq:'نام لازم است',noPlans:'هنوز پلنی نداری',noPlansD:'ربات فقط پلن‌های فعال رو نشون میده.',delPlanQ:'پلن حذف بشه؟',colName:'نام',colGb:'حجم',colDays:'روز',colPrice:'قیمت',
 oUser:'کاربر',oPlan:'پلن',oAmount:'مبلغ',oKind:'نوع',oNew:'جدید',oRenew:'تمدید',oStatus:'وضعیت',oTime:'زمان',approve:'تأیید',reject:'رد',approveQ:'پرداخت تأیید بشه و سرویس تحویل داده بشه؟',rejectQ:'سفارش رد بشه؟',noOrders:'هنوز سفارشی نیست',
 st_pending:'منتظر رسید',st_review:'در انتظار تأیید',st_processing:'در حال پردازش',st_delivered:'تحویل شد',st_rejected:'رد شد',st_cancelled:'لغو',
 sPanel:'پنل',sBot:'ربات تلگرام و فروش',sLimits:'محدودیت‌ها',sBackup:'بکاپ',username:'نام کاربری',newPass:'رمز جدید (حداقل ۸ کاراکتر، خالی = بدون تغییر)',webPort:'پورت پنل',subPort:'پورت اشتراک',subPortAlso:'پورت دوم اشتراک (اختیاری)',subPortAlsoHint:'برای عوض کردن پورت: عدد قبلی رو اینجا بذار تا لینک‌هایی که دست مشتری‌هاست کار کنن. خالی = فقط یک پورت.',subPath:'مسیر اشتراک',webBase:'مسیر مخفی پنل',domain:'دامنه‌ی سرور',certFile:'فایل گواهی (cert)',keyFile:'فایل کلید (key)',
 botOn:'ربات روشن',sNotify:'اعلان‌های تلگرام',nExpiry:'هشدار نزدیک شدن انقضا (۳ روز و ۱ روز مانده)',nQuota:'هشدار مصرف ۸۰٪ حجم',nBlocked:'اطلاع به کاربر وقتی دستگاه اضافه بلاک شد',nAdmin:'اعلان خطا به ادمین‌ها (خاموش شدن Xray، شکست بک‌آپ)',sApp:'مینی‌اپ تلگرام',appOn:'مینی‌اپ روشن',appUrl:'آدرس مینی‌اپ (به‌صورت خودکار روی دکمه‌ی منوی ربات گذاشته میشه)',appNeeds:'مینی‌اپ فقط با HTTPS کار می‌کنه. دامنه‌ی سرور و گواهی SSL رو تنظیم کن.',botToken:'توکن ربات',botAdmins:'ادمین‌ها: آیدی عددی یا @username (با کاما)',adminHint:'آیدی عددی رو با فرستادن /id به ربات می‌گیری. اگه @username بذاری، همین که اون اکانت یک پیام به ربات بده، آیدی عددی‌اش خودکار جایگزین میشه. هر ادمین باید یک بار در ربات Start بزنه، وگرنه تلگرام اجازه‌ی پیام دادن به ربات نمیده.',adminTest:'تست اتصال ادمین‌ها',adminTestSave:'اول تنظیمات رو ذخیره کن',tNoTok:'توکن ربات خالیه.',tBadTok:'تلگرام توکن رو رد کرد؛ توکن رو دوباره از BotFather بگیر.',tNet:'سرور به تلگرام وصل نمیشه.',tBot:'ربات',tNoAdm:'هیچ آیدی ادمینی ثبت نشده.',tOk:'پیام ارسال شد ✓',tNotStarted:'تلگرام می‌گه «chat not found»: این اکانت هنوز در ربات Start نزده یا آیدی اشتباهه. ربات رو باز کن، Start بزن و دوباره تست کن.',tBlocked:'این اکانت ربات رو بلاک کرده.',tDead:'این اکانت در تلگرام حذف شده.',tPending:'منتظر اولین پیام: از همین اکانت یک پیام به ربات بفرست تا آیدی عددی ذخیره بشه.',tOther:'خطا:',nChanges:'به مشتری خبر بده وقتی حجم، انقضا، فعال/غیرفعال، محدودیت دستگاه یا ریست مصرف سرویسش رو عوض می‌کنم',nAudit:'برای ادمین‌ها هم گزارش هر تغییر رو بفرست',wDead:'WARP روشنه ولی Xray بالا نیست:',wTest:'تست WARP',wOnAnyway:'با این حال روشن کن',wRepOk:'WARP از این سرور کار می‌کنه ✓',wRepBad:'WARP از این سرور کار نمی‌کنه',wIp:'IP خروجی',wLoc:'کشور',wStat:'وضعیت',wDns:'DNS از تونل',wMs:'مدت تست (ms)',wEp:'endpoint',wSt_endpoint:'سرور آدرس endpoint کلودفلر رو پیدا نمی‌کنه (DNS سرور).',wSt_config:'Xray کانفیگ WARP رو قبول نکرد.',wSt_start:'هسته‌ی تست بالا نیومد.',wSt_tunnel:'هیچ داده‌ای از تونل WARP برنگشت. اگه تو لاگ «network is unreachable» با آدرس IPv6 دیدی، سرور IPv6 نداره. معمولاً یکی از این‌هاست: UDP به پورت 2408 کلودفلر از این سرور بسته‌ست (فایروال سرور، Security Group یا Network ACL تو AWS)، کلودفلر این حساب یا IP سرور رو قبول نمی‌کنه، یا بایت‌های reserved حساب درست نیست. ساخت دوباره‌ی حساب فقط وقتی کمک می‌کنه که مشکل خود حساب باشه، نه شبکه. تا این تست موفق نشده WARP روشن نکن، وگرنه اینترنت کاربرهای مسیر WARP قطع میشه.',wRepWhy:'دلیل',trusted:'پراکسی‌های مورد اعتماد (IP یا CIDR، با کاما)',trustedHint:'فقط وقتی پنل رو پشت Cloudflare یا یک reverse proxy گذاشتی پر کن؛ مثلاً لیست https://www.cloudflare.com/ips رو اینجا بذار. وقتی درخواست از یکی از این آدرس‌ها بیاد، IP واقعی بازدیدکننده از هدر خونده میشه و محدودیت تلاش ناموفق لاگین برای هر نفر جدا حساب میشه. خالی بذاری، IP اتصال مستقیم استفاده میشه. اگه پنل مستقیم باز میشه، خالی بذار.',defInbound:'اینباند پیش‌فرض فروش',defInbAuto:'خودکار (اولین اینباند روشن)',defInbHint:'اکانت تست و پلنی که لوکیشن ندارد روی این ساخته می‌شود. اگر خاموش باشد، اولین اینباند روشن استفاده می‌شود.',backupBot:'بکاپ روزانه برای ادمین‌ها',cardInfo:'اطلاعات پرداخت (شماره کارت و ...)',support:'متن پشتیبانی',
 restartNeed:'برای اعمال این تغییرها پنل باید ری‌استارت بشه. الان انجام بشه؟',restarting:'پنل داره ری‌استارت میشه…',backupDl:'دانلود بکاپ دیتابیس',restartHint:'پورت، مسیر و گواهی بعد از ری‌استارت پنل اعمال میشن.',noChange:'تغییری نبود',
 wAcct:'حساب',wReady:'آماده',wNone:'ساخته نشده',wXray:'خروجی Xray',wSys:'WireGuard سیستم',wOn:'روشن',wOff:'خاموش',wUp:'متصل',wDown:'قطع',
 wExp:'WARP فقط بعد از موفق شدن تست روشن میشه. هر سرور (اصلی و هر نود) اکانت خودش رو داره. روی بعضی سرورها ممکنه کلادفلر جواب نده.',
 wMk:'ساخت حساب WARP',wFix:'تعمیر حساب',wFixQ:'کلید client_id از کلادفلر گرفته بشه و حساب فعلی تعمیر بشه؟',wFixed:'حساب WARP تعمیر شد',wBroken:'یک پروفایل WARP روی سرور هست ولی ناقصه و قابل استفاده نیست.',wDel:'حذف حساب',wDelQ:'حساب WARP از سرور پاک بشه؟ اگه WARP روشن باشه خاموش میشه و Xray ری‌استارت میشه.',wDeleted:'حساب WARP حذف شد',wMkQ:'یک حساب WARP تازه روی سرور ساخته بشه؟',wMade:'حساب WARP ساخته شد',wRoutes:'اینباندهایی که از WARP رد میشن',wSaveRoutes:'ذخیره‌ی مسیرها',wSaved:'مسیرها ذخیره شد',
 wSysRoutes:'مسیرهای سیستمی (هر خط یک CIDR، مثل 1.1.1.1/32)',wSysNote:'مسیر پیش‌فرض سرور عوض نمیشه تا SSH و پنل قطع نشن؛ فقط CIDRهای همین لیست از تونل رد میشن.',wSysUp:'اتصال تونل و اعمال مسیرها',wSysDown:'قطع تونل',wNeedWg:'اول بسته‌ی wireguard-tools رو نصب کن.',
 wOnQ:'ترافیک اینباندهای انتخاب‌شده از WARP رد بشه؟ Xray ری‌استارت میشه.',wOffQ:'WARP در Xray خاموش بشه؟ Xray ری‌استارت میشه.',wDone:'انجام شد',wXrayOn:'روشن کردن WARP در Xray',wXrayOff:'خاموش کردن WARP در Xray',wSysQ:'تونل سیستمی تغییر کنه؟',wRefresh:'تازه‌سازی'});
Object.assign(D.en,{rotLink:'New subscription link',rotQ:'Create a new subscription link? The old link stops working immediately (if the customer has several inbounds, all their links change together). Current connections stay up.',rotDone:'New link created. The old link no longer works.',rotTold:'New link created and sent to the customer on Telegram.',resetUse:'Reset usage',resetQ:'Reset this client\'s usage to zero?',onl:'Users',onlUsers:'Users online',limitProblem:'The device limit is not fully enforced:',onlAddrs:'Connected IPs',onlBlocked:'Blocked IPs',onlNone:'Nobody is online',onlNoneD:'Each user shows up here as soon as they connect. The page refreshes every 3 seconds.',
 colUser:'User',colAddr:'Connected addresses',colDev:'Devices',colSpeed:'Speed',colUsage:'Usage',now:'now',agoS:'s ago',agoM:'min ago',blockedTag:'blocked',onlyBlocked:'Blocked only',
 onlNote:'A "device" is one source IP. Xray cannot see the phone model or device type and the proxy protocols do not carry it. An app name and OS appear next to an IP only if that same IP downloaded the subscription, and it is a guess. Two devices behind one router share an IP and count as one; switching between Wi-Fi and mobile data makes a new IP that counts as a second device for a few minutes. An extra device is cut off within about 10 seconds. The limit is counted per server: the main server and each node on its own.',
 devLimit:'Device limit',devLimitHint:'Maximum simultaneous IPs. 0 means unlimited. An extra IP that connects is blocked; a connection that is already open keeps running until it closes.',devDefault:'Settings default',
 defLimit:'Default device limit',defLimitHint:'For new clients (panel and bot). 0 means unlimited.',
 planNew:'New plan',planEdit:'Edit plan',pName:'Name',pGb:'Volume (GB, 0 = unlimited)',pDays:'Duration (days, 0 = unlimited)',pPrice:'Price (Toman)',nameReq:'A name is required',noPlans:'No plans yet',noPlansD:'The bot only shows active plans.',delPlanQ:'Delete this plan?',colName:'Name',colGb:'Volume',colDays:'Days',colPrice:'Price',
 oUser:'User',oPlan:'Plan',oAmount:'Amount',oKind:'Type',oNew:'New',oRenew:'Renewal',oStatus:'Status',oTime:'Time',approve:'Approve',reject:'Reject',approveQ:'Confirm the payment and deliver the service?',rejectQ:'Reject this order?',noOrders:'No orders yet',
 st_pending:'Waiting for receipt',st_review:'Awaiting approval',st_processing:'Processing',st_delivered:'Delivered',st_rejected:'Rejected',st_cancelled:'Cancelled',
 sPanel:'Panel',sBot:'Telegram bot and sales',sLimits:'Limits',sBackup:'Backup',username:'Username',newPass:'New password (min 8 characters, empty = keep)',webPort:'Panel port',subPort:'Subscription port',subPortAlso:'Second subscription port (optional)',subPortAlsoHint:'When you change the port, keep the old number here so links customers already have keep working. Empty = one port only.',subPath:'Subscription path',webBase:'Secret panel path',domain:'Server domain',certFile:'Certificate file (cert)',keyFile:'Key file (key)',
 botOn:'Bot enabled',sNotify:'Telegram notifications',nExpiry:'Warn before a service expires (3 days and 1 day left)',nQuota:'Warn at 80% of the traffic quota',nBlocked:'Tell a customer when an extra device is blocked',nAdmin:'Alert admins about problems (Xray down, backup failed)',sApp:'Telegram mini app',appOn:'Mini app enabled',appUrl:'Mini app address (set on the bot menu button automatically)',appNeeds:'The mini app only works over HTTPS. Set the server domain and an SSL certificate.',botToken:'Bot token',botAdmins:'Admins: numeric ID or @username (comma separated)',adminHint:'Get a numeric ID by sending /id to the bot. A @username is replaced by its numeric ID the first time that account messages the bot. Every admin must press Start in the bot once, otherwise Telegram does not let the bot write to them.',adminTest:'Test admin connection',adminTestSave:'Save the settings first',tNoTok:'The bot token is empty.',tBadTok:'Telegram rejected the token; get it again from BotFather.',tNet:'This server cannot reach Telegram.',tBot:'Bot',tNoAdm:'No admin IDs are set.',tOk:'message sent ✓',tNotStarted:'Telegram says "chat not found": this account has not pressed Start in the bot yet, or the ID is wrong. Open the bot, press Start and test again.',tBlocked:'This account blocked the bot.',tDead:'This account was deleted on Telegram.',tPending:'Waiting for the first message: send any message to the bot from this account and its numeric ID is saved.',tOther:'Error:',nChanges:'Tell the customer when I change their service (volume, expiry, on/off, device limit, usage reset)',nAudit:'Also send every change to the admins as a log',wDead:'WARP is on but Xray is not running:',wTest:'Test WARP',wOnAnyway:'Turn on anyway',wRepOk:'WARP works from this server ✓',wRepBad:'WARP does not work from this server',wIp:'Exit IP',wLoc:'Country',wStat:'Status',wDns:'DNS through the tunnel',wMs:'Test time (ms)',wEp:'Endpoint',wSt_endpoint:'This server cannot resolve the Cloudflare endpoint (server DNS).',wSt_config:'Xray rejected the WARP configuration.',wSt_start:'The test core did not start.',wSt_tunnel:'Nothing came back through the WARP tunnel. If the log says \"network is unreachable\" for an IPv6 address, the server has no IPv6. Usually one of: UDP to Cloudflare port 2408 is blocked from this server (server firewall, AWS Security Group or Network ACL), Cloudflare rejects this account or the server IP, or the reserved bytes of the account are wrong. Creating the account again only helps if the account is the problem, not the network. Do not turn WARP on until this test passes, or users routed through WARP lose their internet.',wRepWhy:'Reason',trusted:'Trusted proxies (IP or CIDR, comma separated)',trustedHint:'Fill this only when the panel sits behind Cloudflare or a reverse proxy, for example with the list from https://www.cloudflare.com/ips. For a request coming from one of these addresses the visitor\'s real IP is read from the headers, so failed logins are counted per person. Empty means the direct connection address is used. Leave it empty if the panel is opened directly.',defInbound:'Default sales inbound',defInbAuto:'Automatic (first enabled inbound)',defInbHint:'Test accounts and plans without locations are created here. If it is off, the first enabled inbound is used.',backupBot:'Daily backup to admins',cardInfo:'Payment details (card number etc.)',support:'Support text',
 restartNeed:'The panel must restart to apply these changes. Restart now?',restarting:'The panel is restarting…',backupDl:'Download database backup',restartHint:'Port, path and certificate changes apply after the panel restarts.',noChange:'Nothing changed',
 wAcct:'Account',wReady:'Ready',wNone:'Not created',wXray:'Xray outbound',wSys:'System WireGuard',wOn:'On',wOff:'Off',wUp:'Connected',wDown:'Down',
 wExp:'WARP is only switched on after a test passes. Each server (the panel and every node) has its own account. On some servers Cloudflare may not answer.',
 wMk:'Create WARP account',wFix:'Repair account',wFixQ:'Fetch the client_id from Cloudflare and repair the current account?',wFixed:'WARP account repaired',wBroken:'A WARP profile exists on the server but it is incomplete and cannot be used.',wDel:'Delete account',wDelQ:'Delete the WARP account from the server? If WARP is on it will be switched off and Xray restarts.',wDeleted:'WARP account deleted',wMkQ:'Create a new WARP account on this server?',wMade:'WARP account created',wRoutes:'Inbounds routed through WARP',wSaveRoutes:'Save routes',wSaved:'Routes saved',
 wSysRoutes:'System routes (one CIDR per line, e.g. 1.1.1.1/32)',wSysNote:'The server default route is not changed so SSH and the panel stay reachable; only the CIDRs in this list go through the tunnel.',wSysUp:'Connect tunnel and apply routes',wSysDown:'Disconnect tunnel',wNeedWg:'Install the wireguard-tools package first.',
 wOnQ:'Route the selected inbounds through WARP? Xray restarts.',wOffQ:'Turn WARP off in Xray? Xray restarts.',wDone:'Done',wXrayOn:'Turn on WARP in Xray',wXrayOff:'Turn off WARP in Xray',wSysQ:'Change the system tunnel?',wRefresh:'Refresh'});
// users page
Object.assign(D.fa,{tabOnline:'آنلاین‌ها',tabAll:'همه‌ی کاربران',actions:'عملیات',actInfo:'اطلاعات',actCopy:'کپی لینک اشتراک',colStatus:'وضعیت',upDown:'آپلود و دانلود',created_at:'ساخته‌شده',note:'یادداشت',cfgLinks:'لینک‌های کانفیگ',delEverywhere:'از هر {n} اینباندش حذف میشه.',allServers:'همه‌ی سرورها',allInbounds:'همه‌ی اینباندها',allStates:'همه‌ی وضعیت‌ها',stOnline:'آنلاین',stOffline:'آفلاین',stActive:'فعال',stOff:'خاموش',stExpired:'منقضی',stFull:'حجم تمام',sortBy:'ترتیب',sortDir:'برعکس کردن ترتیب',sort_name:'نام',sort_status:'وضعیت',sort_speed:'سرعت',sort_usage:'مصرف',sort_left:'حجم باقی‌مانده',sort_expiry:'انقضا',sort_created:'تاریخ ساخت',noMatch:'کاربری با این فیلتر نیست',prevPage:'قبلی',nextPage:'بعدی',crashT:'این صفحه خطا داد. بقیه‌ی پنل کار می‌کنه.',crashRetry:'دوباره'});
Object.assign(D.en,{tabOnline:'Online',tabAll:'All users',actions:'Actions',actInfo:'Details',actCopy:'Copy subscription link',colStatus:'Status',upDown:'Upload and download',created_at:'Created',note:'Note',cfgLinks:'Config links',delEverywhere:'They are removed from all {n} inbounds.',allServers:'All servers',allInbounds:'All inbounds',allStates:'All states',stOnline:'Online',stOffline:'Offline',stActive:'Active',stOff:'Off',stExpired:'Expired',stFull:'Out of traffic',sortBy:'Sort',sortDir:'Reverse the order',sort_name:'Name',sort_status:'Status',sort_speed:'Speed',sort_usage:'Usage',sort_left:'Traffic left',sort_expiry:'Expiry',sort_created:'Created',noMatch:'No user matches these filters',prevPage:'Previous',nextPage:'Next',crashT:'This page failed. The rest of the panel still works.',crashRetry:'Try again'});
Object.assign(D.fa,{portKept:'پورت {p} آزاده و عوض نشد.',portHeld:'پورت {p} مال اینباند «{n}» هست؛ {q} رو گذاشتم.',portTaken:'پورت {p} آزاد نیست؛ {q} رو گذاشتم.',portChangeWarn:'با عوض شدن پورت، کاربرها تا اشتراکشون رو آپدیت نکنن وصل نمی‌شن و لینک مستقیم قبلی از کار می‌افته. پورت جدید رو توی Security Group هم باز کن.'});
Object.assign(D.en,{portKept:'Port {p} is free; left as it is.',portHeld:'Port {p} belongs to inbound "{n}"; {q} put in instead.',portTaken:'Port {p} is not free; {q} put in instead.',portChangeWarn:'After a port change, users cannot connect until their app updates the subscription, and old direct links stop working. Open the new port in the Security Group too.'});
Object.assign(D.fa,{rotId:'UUID جدید',rotIdQ:'برای این کاربر UUID جدید ساخته بشه؟ کانفیگ قبلی همین لحظه از کار می‌افته و مشتری باید اشتراک رو به‌روزرسانی کنه. لینک اشتراک عوض نمیشه. Xray ری‌استارت میشه و اتصال‌ها چند ثانیه قطع میشن.',rotIdDone:'UUID عوض شد. به مشتری بگو اشتراک رو به‌روزرسانی کنه.',rotIdTold:'UUID عوض شد و توی بات به مشتری خبر دادیم.',rotIdNode:'UUID عوض شد. روی نود تا چند ثانیه دیگه اعمال میشه؛ اگه نود قطع باشه، تا وصل شدنش کلید قبلی اونجا کار می‌کنه.',rotKeys:'کلید Reality جدید',rotKeysHint:'وقتی کلیدها لو رفته. تغییرهای دیگه‌ی این فرم ذخیره نمیشن.',rotKeysQ:'کلید Reality جدید ساخته بشه؟ همه‌ی کاربرهای این اینباند قطع میشن تا اشتراک رو به‌روزرسانی کنن. کانفیگ‌هایی که تکی وارد شدن دیگه کار نمی‌کنن.',rotKeysDone:'کلید عوض شد. کاربرها باید اشتراک رو به‌روزرسانی کنن.',rotKeysNode:'کلید عوض شد. نود تا چند ثانیه دیگه اعمالش می‌کنه؛ اگه قطع باشه، تا وصل شدنش کلید قبلی اونجا کار می‌کنه.',unsaved:'تغییرها هنوز ذخیره نشدن'});
Object.assign(D.en,{rotId:'New UUID',rotIdQ:'Give this user a new UUID? The old config stops working at once and the customer has to update the subscription. The subscription link stays the same. Xray restarts, so connections drop for a few seconds.',rotIdDone:'UUID replaced. Ask the customer to update the subscription.',rotIdTold:'UUID replaced and the customer was told in the bot.',rotIdNode:'UUID replaced. A node applies it in a few seconds; while it is offline, the old one still works there.',rotKeys:'New Reality keys',rotKeysHint:'For leaked keys. Other changes in this form are not saved.',rotKeysQ:'Create new Reality keys? Everyone on this inbound is cut off until they update the subscription. Configs imported one by one stop working.',rotKeysDone:'Keys replaced. Users have to update the subscription.',rotKeysNode:'Keys replaced. The node applies them in a few seconds; while it is offline, the old ones still work there.',unsaved:'Changes are not saved yet'});
const t=k=>(D[lang]&&D[lang][k])||D.en[k]||k;
Object.assign(D.fa,{th_dark:'تاریک',th_black:'خیلی تاریک',th_navy:'سرمه‌ای',th_forest:'سبز تیره',th_plum:'بنفش',th_dim:'نیمه‌روشن',th_light:'روشن',th_sepia:'کرم'});
Object.assign(D.en,{th_dark:'Dark',th_black:'Black',th_navy:'Navy',th_forest:'Forest',th_plum:'Plum',th_dim:'Dim',th_light:'Light',th_sepia:'Sepia'});
const applyPrefs=()=>{const r=document.documentElement;r.lang=lang;r.dir=lang==='fa'?'rtl':'ltr';r.dataset.theme=theme};
const setPref=(k,v)=>{if(k==='lang'){lang=v;ls('az_lang',v)}else{theme=v;ls('az_theme',v)}applyPrefs()};
const ThemePick=({id,pref})=>html`<select id=${id} class="theme-pick" aria-label=${t('theme')} value=${theme} onChange=${e=>pref('theme',e.target.value)}>${THEMES.map(n=>html`<option key=${n} value=${n}>${t('th_'+n)}</option>`)}</select>`;
const fmtB=n=>{n=+n||0;const u=['B','KB','MB','GB','TB'];let i=0;while(n>=1024&&i<4){n/=1024;i++}return n.toFixed(i?2:0)+' '+u[i]};

// ---------- toast / confirm (module-level hooks set by <Root>) ----------
let ME={name:'',owner:true,perms:[]};
const can=p=>ME.owner||ME.perms.includes(p);
let pushToast=()=>{}, askConfirm=()=>Promise.resolve(false), askSudo=()=>Promise.resolve(false), setAuthed=()=>{};
const toast=(m,kind='bad')=>pushToast(m,kind);
const confirmBox=m=>askConfirm(m);

// ---------- API: errors are shown as toasts, never swallowed ----------
// Sensitive changes answer "needSudo": ask for the password (and the two-factor code), then send the same request again.
async function api(path,method='GET',body,quiet){
  try{return await call(path,method,body,quiet)}
  catch(e){if(!(e.data&&e.data.needSudo))throw e;
    if(!await askSudo(!!e.data.need2fa)){toast(t('sudoNo'));throw e}
    return call(path,method,body,quiet)}
}
async function call(path,method,body,quiet){
  let r;
  try{r=await fetch('api/'+path,{method,credentials:'same-origin',headers:{'Content-Type':'application/json','X-Requested-With':'azad'},body:body?JSON.stringify(body):undefined})}
  catch(e){if(!quiet)toast(t('net'));throw e}
  const x=await r.text();let j={};try{j=JSON.parse(x)}catch{}
  if(r.status===401&&path!=='login'){setAuthed(false);throw new Error('unauthorized')}
  if(!r.ok){const m=j.error||x||String(r.status);if(!quiet&&!j.needSudo)toast(m);const e=new Error(m);e.status=r.status;e.data=j;throw e}
  return j;
}

// ---------- components ----------
const Credit=()=>html`<a class="credit" href="https://www.medyait.com" target="_blank" rel="noopener noreferrer"><b>MedyaIT</b> · www.medyait.com<br/>${t('madeBy')}</a>`;
const Modal=({title,onClose,children,footer,wide})=>html`<div class="back" onClick=${e=>e.target===e.currentTarget&&onClose()}>
  <div class=${'modal'+(wide?' wide':'')} role="dialog" aria-modal="true"><div class="mh"><span>${title}</span><button class="btn" onClick=${onClose} aria-label="close">✕</button></div>
  <div class="mb">${children}</div>${footer&&html`<div class="mf">${footer}</div>`}</div></div>`;

function SudoBox({need2fa,done}){
  const [p,setP]=useState(''),[c,setC]=useState(''),[busy,setBusy]=useState(false);
  const go=async()=>{if(busy||!p||(need2fa&&!c.trim()))return;setBusy(true);
    try{await call('sudo','POST',{password:p,code:c.trim()},true);done(true);return}
    catch(e){const d=e.data||{};toast(e.status===429?t('loginMany'):d.need2fa?t('login2faBad'):e.status===403?t('secBadPass'):(e.message||t('net')));if(d.need2fa)setC('')}
    setBusy(false)};
  const key=e=>e.key==='Enter'&&go();
  return html`<${Modal} title=${t('sudoT')} onClose=${()=>done(false)} footer=${html`<button class="btn" onClick=${()=>done(false)}>${t('cancel')}</button><button class="btn pri" id="sudo-go" disabled=${busy||!p||(need2fa&&!c.trim())} onClick=${go}>${t('ok')}</button>`}>
    <div class="sub" style="margin-bottom:8px">${t('sudoD')}</div>
    <label>${t('pass')}</label><input type="password" id="sudo-pass" value=${p} autocomplete="current-password" onInput=${e=>setP(e.target.value)} onKeyDown=${key}/>
    ${need2fa&&html`<label style="margin-top:8px">${t('login2fa')}</label><input class="ltr" id="sudo-code" value=${c} autocomplete="one-time-code" inputmode="numeric" onInput=${e=>setC(e.target.value)} onKeyDown=${key}/>`}<//>`;
}
function Login({onDone,rerender}){
  const [u,setU]=useState(''),[p,setP]=useState(''),[c,setC]=useState(''),[need,setNeed]=useState(false),[busy,setBusy]=useState(false);
  const go=async()=>{if(need&&!c.trim()){toast(t('login2fa'));return}setBusy(true);try{const b={username:u,password:p};if(need&&c.trim())b.code=c.trim();await api('login','POST',b,true);onDone()}
    catch(e){const d=e.data||{};
      if(e.status===401&&d.need2fa){setNeed(true);if(d.bad2fa){setC('');toast(t('login2faBad'))}}
      else toast(e.status===401?t('loginBad'):e.status===429?t('loginMany'):e.status?(e.message||t('net')):t('net'))}setBusy(false)};
  const pref=(k,v)=>{setPref(k,v);rerender()};
  return html`<div class="login"><div class="card"><div class="brand"><img src="logo.svg" alt=""/>Azad</div>
    <div class="slogans"><div>اینترنت حق همگان است</div><div>ئینتەرنێت، مافی هەمووانە</div><div dir="ltr">Internet is everyone's right</div></div>
    <label>${t('user')}</label><input value=${u} onInput=${e=>setU(e.target.value)} autocomplete="username"/>
    <label>${t('pass')}</label><input type="password" value=${p} onInput=${e=>setP(e.target.value)} onKeyDown=${e=>e.key==='Enter'&&go()} autocomplete="current-password"/>
    ${need&&html`<div id="login-2fa"><label>${t('login2fa')}</label><input class="ltr" id="login-code" value=${c} onInput=${e=>setC(e.target.value)} onKeyDown=${e=>e.key==='Enter'&&go()} autocomplete="one-time-code" autofocus placeholder="123456"/>
      <div class="sub" style="margin-top:3px">${t('login2faHint')}</div></div>`}
    <div style="margin-top:16px"><button class="btn pri" style="width:100%" disabled=${busy} onClick=${go}>${t('login')}</button></div>
    <div class="row" id="login-prefs" style="margin-top:10px;justify-content:center"><${ThemePick} id="login-theme" pref=${pref}/>
      <button class="btn" onClick=${()=>pref('lang',lang==='fa'?'en':'fa')}>${t('lang')}</button></div><${Credit}/></div></div>`;
}

const Stat=({k,v,sub})=>html`<div class="card"><div class="k">${k}</div><div class="v">${v}</div>${sub&&html`<div class="sub">${sub}</div>`}</div>`;

const fmtUp=n=>{const d=Math.floor(n/86400),h=Math.floor(n%86400/3600),m=Math.floor(n%3600/60);return d?d+'d '+h+'h':h?h+'h '+m+'m':m+'m'};
const pc=(a,b)=>b?Math.min(100,a/b*100):0;
// Smoothed curves (quadratic through midpoints, 3-point average) with a soft area fill: no sharp corners.
const avg=d=>d.map((_,i)=>{const a=d.slice(Math.max(0,i-1),i+2);return a.reduce((x,y)=>x+y,0)/a.length});
const curve=p=>{if(p.length<3)return 'M'+p.map(q=>q.join(',')).join('L');let d='M'+p[0].join(',');for(let i=1;i<p.length-1;i++)d+='Q'+p[i].join(',')+' '+(p[i][0]+p[i+1][0])/2+','+(p[i][1]+p[i+1][1])/2;return d+'L'+p[p.length-1].join(',')};
const Area=({series,max,id,cls})=>{const H=60,mx=max||Math.max(1,...series.flatMap(x=>x.d));
  return html`<svg class=${cls} viewBox="0 0 100 60" preserveAspectRatio="none"><defs><linearGradient id=${id} x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="var(--pri2)" stop-opacity=".35"/><stop offset="1" stop-color="var(--pri2)" stop-opacity="0"/></linearGradient></defs>
  ${series.map((x,k)=>{if(x.d.length<2)return null;const d=avg(x.d),p=d.map((v,i)=>[+(i/(d.length-1)*100).toFixed(2),+(H-3-Math.min(v,mx)/mx*(H-8)).toFixed(2)]),c=curve(p);
    return html`<g key=${k}>${k===0&&html`<path d=${c+'L100,'+H+'L0,'+H+'Z'} fill=${'url(#'+id+')'} stroke="none"/>`}<path d=${c} fill="none" stroke=${x.c} stroke-width="1.8" stroke-linejoin="round" stroke-linecap="round" vector-effect="non-scaling-stroke"/></g>`})}</svg>`};
const Meter=({k,v,sub,d,id})=>html`<div class="card"><div class="k">${k}</div><div class="v">${v}</div><div class="sub">${sub}</div><${Area} series=${[{d,c:'var(--pri2)'}]} max=${100} id=${id} cls="spark"/></div>`;
const Switch=({on,onClick})=>html`<button class=${'sw'+(on?' on':'')} role="switch" aria-checked=${on} onClick=${onClick}><i></i></button>`;

function AdBlock(){
  const [on,setOn]=useState(null);
  useEffect(()=>{api('settings','GET',null,true).then(x=>setOn(x.adblock==='1')).catch(()=>{})},[]);
  if(on===null)return null;
  const flip=async()=>{try{await api('settings','POST',{adblock:on?'0':'1'});setOn(!on);toast(t(on?'adOff':'adOn'),'ok')}catch{}};
  return html`<div class="card" style="margin-top:12px"><div class="row" style="justify-content:space-between;flex-wrap:nowrap"><div><div class="k">${t('ads')}</div><div class="sub">${t('adsHint')}</div></div><div class="row" style="flex-wrap:nowrap"><a class="btn" href="#/adb">${t('manage')}</a><${Switch} on=${on} onClick=${flip}/></div></div></div>`;
}

function Dashboard(){
  const [s,setS]=useState(null),[l,setL]=useState(null),buf=useRef({cpu:[],mem:[]});
  const load=()=>Promise.all([api('status','GET',null,true).then(setS),api('live','GET',null,true).then(x=>{const b=buf.current,y=x.sys;
    b.cpu=[...b.cpu,y.cpu].slice(-40);b.mem=[...b.mem,pc(y.memUsed,y.memTotal)].slice(-40);setL(x)})]).catch(()=>{});
  useEffect(()=>{load();const i=setInterval(load,3000);return()=>clearInterval(i)},[]);
  if(!s||!l)return html`<div class="sub">…</div>`;
  const y=l.sys,b=buf.current;
  const restart=async()=>{if(!await confirmBox(t('restartQ')))return;try{await api('xray/restart','POST');toast(t('restarted'),'ok');load()}catch{}};
  return html`${ME.owner&&html`<${SecBanner}/>`}<div class="grid">
    <${Meter} k=${t('cpu')} v=${y.cpu.toFixed(1)+'%'} sub=${y.cores+' '+t('cores')} d=${b.cpu} id="gc"/>
    <${Meter} k=${t('ram')} v=${pc(y.memUsed,y.memTotal).toFixed(1)+'%'} sub=${fmtB(y.memUsed)+' / '+fmtB(y.memTotal)} d=${b.mem} id="gr"/>
    <div class="card"><div class="k">${t('disk')}</div><div class="v">${pc(y.diskUsed,y.diskTotal).toFixed(1)+'%'}</div>
      <div class="sub">${fmtB(y.diskUsed)+' / '+fmtB(y.diskTotal)}</div><div class="bar"><i style=${'width:'+pc(y.diskUsed,y.diskTotal)+'%'}></i></div></div>
    <${Stat} k=${t('load')} v=${y.load1.toFixed(2)} sub=${y.load5.toFixed(2)+' · '+y.load15.toFixed(2)}/>
  </div>
  <div class="g2"><div class="card"><div class="row" style="justify-content:space-between"><span class="k">${t('speed')}</span>
      <span class="sub">↓ ${fmtB(y.nicRx)}/s · ↑ ${fmtB(y.nicTx)}/s</span></div><${Area} series=${[{d:(l.history||[]).map(p=>p.nicRx),c:'var(--pri2)'},{d:(l.history||[]).map(p=>p.nicTx),c:'var(--mut)'}]} id="gs" cls="chart"/></div>
    <div class="card"><div class="k">${t('online')}</div><div class="v">${l.onlineCount}</div>
      <div class="sub"><${Spd} u=${{upBps:l.userUpBps,downBps:l.userDownBps}}/></div>
      <div class="k" style="margin-top:14px">${t('uptime')}</div><div class="v">${fmtUp(y.uptime)}</div></div></div>
  <div class="grid" style="margin-top:12px">
    <${Stat} k=${t('xray')} v=${html`<span class=${'tag '+(s.xrayRunning?'ok':'bad')}>${s.xrayRunning?t('running'):t('stopped')}</span>`} sub=${s.xrayError||('v'+s.version+' · '+fmtB(y.xrayRss))}/>
    <${Stat} k=${t('inbounds')} v=${s.inbounds}/>
    <${Stat} k=${t('clients')} v=${s.clients} sub=${s.activeClients+' '+t('active')}/>
    <${Stat} k=${t('review')} v=${s.ordersInReview}/>
    <${Stat} k=${t('traffic')} v=${fmtB(s.up+s.down)} sub=${'↑ '+fmtB(s.up)+' · ↓ '+fmtB(s.down)}/>
  </div>${ME.owner&&html`<${AdBlock}/><div class="row" style="margin-top:14px"><button class="btn" onClick=${restart}>${t('restart')}</button></div>`}`;
}

// ---------- Inbounds ----------
const GB=1073741824,nowS=()=>Date.now()/1000;
const fmtExp=e=>e?new Date(e*1000).toISOString().slice(0,10):'∞';
const lim=n=>n?fmtB(n):'∞';
const used=c=>c.shared?Math.max(c.groupUsed||0,c.up+c.down):c.up+c.down;
const alive=c=>c.enable&&(!c.expiry||c.expiry>nowS())&&(!c.totalBytes||used(c)<c.totalBytes);
const copy=async x=>{try{await navigator.clipboard.writeText(x)}catch{const a=document.createElement('textarea');a.value=x;document.body.appendChild(a);a.select();try{document.execCommand('copy')}catch{}a.remove()}toast(t('copied'),'ok')};
async function blobUrl(path){const r=await fetch('api/'+path,{credentials:'same-origin',headers:{'X-Requested-With':'azad'}});if(!r.ok)throw new Error(r.status);return URL.createObjectURL(await r.blob())}
const Bar=({c})=>html`<div class="bar sm"><i style=${'width:'+(c.totalBytes?Math.min(100,used(c)/c.totalBytes*100):0)+'%'}></i></div>`;

const flag=cc=>/^[A-Za-z]{2}$/.test(cc||'')?String.fromCodePoint(...[...cc.toUpperCase()].map(c=>0x1F1E6+c.charCodeAt(0)-65)):'';
const nodeName=n=>(flag(n.country)+' '+n.name).trim();
// ISO 3166-1 alpha-2. The browser names the countries, in the panel's language; nothing is fetched.
const CC_TOP='DE NL FI FR GB SE PL AT CH TR AE AM AZ US CA SG JP HK IN RU'.split(' ');
const CC_ALL=('AD AE AF AG AI AL AM AO AQ AR AS AT AU AW AX AZ BA BB BD BE BF BG BH BI BJ BL BM BN BO BQ BR BS BT BV BW BY BZ CA CC CD CF CG CH CI CK CL CM CN CO CR CU CV CW CX CY CZ DE DJ DK DM DO DZ '+
  'EC EE EG EH ER ES ET FI FJ FK FM FO FR GA GB GD GE GF GG GH GI GL GM GN GP GQ GR GS GT GU GW GY HK HM HN HR HT HU ID IE IL IM IN IO IQ IR IS IT JE JM JO JP KE KG KH KI KM KN KP KR KW KY KZ LA LB LC LI LK LR LS LT LU LV LY '+
  'MA MC MD ME MF MG MH MK ML MM MN MO MP MQ MR MS MT MU MV MW MX MY MZ NA NC NE NF NG NI NL NO NP NR NU NZ OM PA PE PF PG PH PK PL PM PN PR PS PT PW PY QA RE RO RS RU RW SA SB SC SD SE SG SH SI SJ SK SL SM SN SO SR SS ST SV SX SY SZ '+
  'TC TD TF TG TH TJ TK TL TM TN TO TR TT TV TW TZ UA UG UM US UY UZ VA VC VE VG VI VN VU WF WS YE YT ZA ZM ZW').split(' ');
const regionName=cc=>{try{return new Intl.DisplayNames([lang],{type:'region'}).of(cc)||cc}catch{return cc}};
function CountrySelect({id,value,onChange,none}){
  const opt=c=>html`<option key=${c} value=${c}>${flag(c)} ${regionName(c)} (${c})</option>`;
  const rest=CC_ALL.filter(c=>!CC_TOP.includes(c)).map(c=>[c,regionName(c)]).sort((a,b)=>a[1].localeCompare(b[1],lang)).map(x=>x[0]);
  return html`<select id=${id} value=${value||''} onChange=${e=>onChange(e.target.value)}><option value="">${none}</option>
    ${value&&!CC_ALL.includes(value)&&opt(value)}<optgroup label=${t('ccTop')}>${CC_TOP.map(opt)}</optgroup><optgroup label=${t('ccAll')}>${rest.map(opt)}</optgroup></select>`;
}
// the flag an inbound carries in the customer's app: its own country, or else its node's
const inbFlag=(i,nodes)=>flag(i.country||((nodes||[]).find(n=>n.id===i.nodeId)||{}).country);
const inbTitle=(i,nodes)=>(inbFlag(i,nodes)+' '+(i.remark||i.id)).trim();
// the colour of a node's tag in a list: its health level when the server sent one, otherwise just online or not
const nodeTone=n=>!n?'bad':n.health==='ok'?'ok':n.health==='warn'?'warnt':n.health==='bad'||n.health==='off'?'bad':n.online?'ok':'bad';
const nodeLabel=(ns,id)=>{const n=(ns||[]).find(x=>x.id===id);return n?nodeName(n):'#'+id};
const inbName=(i,nodes)=>inbTitle(i,nodes)+' · '+i.port+(i.nodeId?' · '+nodeLabel(nodes,i.nodeId):'');
// one box per inbound; `one` allows a single choice (test accounts)
function PlaceBoxes({inbs,nodes,ids,set,one}){
  const flip=id=>set(ids.includes(id)?ids.filter(x=>x!==id):one?[id]:[...ids,id]);
  return html`<div class="places" style="display:grid;gap:6px;margin:4px 0;max-height:34vh;overflow:auto">${inbs.map(i=>html`<label class="row" key=${i.id} style="gap:8px;flex-wrap:nowrap;font-weight:400;margin:0;color:var(--tx)"><input type="checkbox" style="width:auto" data-inb=${i.id} checked=${ids.includes(i.id)} onChange=${()=>flip(i.id)}/><span>${inbName(i,nodes)}${!i.enable?' ('+t('offTag')+')':''}</span></label>`)}</div>`;
}
// all rows of the user that row c belongs to
const rowsOf=(c,all)=>{const r=c.shared&&c.subId?all.filter(x=>x.shared&&x.subId===c.subId):[];return r.length?r:[c]};
// one entry per user (the first row), for lists of people rather than of rows
const userList=all=>{const seen=new Map();for(const c of all){const k=c.shared&&c.subId?'s'+c.subId:'i'+c.id;
  if(!seen.has(k))seen.set(k,{...c,places:[]});if(c.inboundId)seen.get(k).places.push(c.inboundId)}return [...seen.values()]};
const sameSet=(a,b)=>a.length===b.length&&a.every(x=>b.includes(x));
function ClientModal({c,inbs,defInb,nodes=[],all=[],onClose,onSaved}){
  const isNew=!c.id;
  const had=isNew?[]:[...new Set(rowsOf(c,all).map(x=>x.inboundId).filter(Boolean))];
  // what the two fields show: an untouched field must save the exact stored value, not its rounded display
  const gb0=c.totalBytes?+(c.totalBytes/GB).toFixed(2):0,date0=c.expiry?fmtExp(c.expiry):'';
  const [email,setEmail]=useState(c.email||''),[ids,setIds]=useState(isNew?[c.inboundId||defInb].filter(Boolean):had),[gb,setGb]=useState(gb0),
        [days,setDays]=useState(30),[date,setDate]=useState(date0),
        [ipl,setIpl]=useState(isNew?'':String(c.ipLimit||0)),[def,setDef]=useState('0');
  useEffect(()=>{if(isNew&&ME.owner)api('settings','GET',null,true).then(s=>setDef(s.default_ip_limit||'0')).catch(()=>{})},[]);
  const save=async()=>{
    const totalBytes=!isNew&&String(gb)===String(gb0)?c.totalBytes:Math.round((+gb||0)*GB),ipLimit=Math.max(0,Math.floor(+ipl)||0);
    try{
      if(isNew&&!ids.length){toast(t('locsPick'));return}
      if(isNew)await api('clients','POST',{inboundId:ids[0],inboundIds:ids,email:email.trim(),totalBytes,expiry:(+days>0)?Math.floor(nowS()+days*86400):0,enable:true,...(ipl!==''?{ipLimit}:{})});
      else{await api('clients/'+c.id,'PUT',{...c,totalBytes,ipLimit,expiry:date===date0?c.expiry:date?Math.floor(new Date(date+'T23:59:59Z')/1000):0});
        if(!sameSet(ids,had))await api('clients/'+c.id+'/locations','POST',{inboundIds:ids})}
      toast(t('saved'),'ok');onSaved();
    }catch{}
  };
  return html`<${Modal} title=${isNew?t('addCl'):t('edit')+' · '+c.email} onClose=${onClose} footer=${html`<button class="btn" onClick=${onClose}>${t('cancel')}</button><button class="btn pri" onClick=${save}>${t('save')}</button>`}>
    ${isNew&&html`<label>${t('email')}</label><input value=${email} onInput=${e=>setEmail(e.target.value)}/>`}
    <label>${t('locs')}</label><${PlaceBoxes} inbs=${inbs} nodes=${nodes} ids=${ids} set=${setIds} one=${!!c.trial}/>
    <div class=${'sub'+(!ids.length?' warn':'')} style="margin-bottom:6px">${c.trial?t('locsTrial'):!ids.length&&!isNew?t('locsNone'):t('locsHint')}</div>
    <label>${t('gb')}</label><input type="number" min="0" step="any" value=${gb} onInput=${e=>setGb(e.target.value)}/>
    ${isNew?html`<label>${t('days')}</label><input type="number" min="0" value=${days} onInput=${e=>setDays(e.target.value)}/>`
           :html`<label>${t('expDate')}</label><input type="date" value=${date} onInput=${e=>setDate(e.target.value)}/>`}
    <label>${t('devLimit')}</label><input type="number" min="0" max="100" step="1" value=${ipl} placeholder=${isNew?t('devDefault')+': '+def:''} onInput=${e=>setIpl(e.target.value)}/>
    <div class="sub" style="margin-top:4px">${t('devLimitHint')}</div>
    ${inbs.some(i=>i.nodeId>0&&ids.includes(i.id))&&html`<div class="sub warn" style="margin-top:4px">${t('devNodeNote')}</div>`}<//>`;
}

// ---------- one user's actions: the same row of buttons wherever a user is listed ----------
const ICONS={
  qr:'M4 4h6v6H4zM14 4h6v6h-6zM4 14h6v6H4zM14 14h2v2h-2zM18 14h2M14 18v2M18 18h2v2h-2z',
  info:'M12 3a9 9 0 1 0 0 18a9 9 0 1 0 0-18M12 11v5M12 8h.01',
  copy:'M9 9h11v11H9zM5 15H4V4h11v1',
  reset:'M4 8h13l-3-3M20 16H7l3 3',
  edit:'M4 20h4L19 9l-4-4L4 16zM13 7l4 4',
  del:'M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v5M14 11v5'};
const IconBtn=({n,label,onClick,cls=''})=>html`<button type="button" class=${'ib '+n+' '+cls} title=${label} aria-label=${label} onClick=${onClick}><svg viewBox="0 0 24 24" aria-hidden="true"><path d=${ICONS[n]}/></svg></button>`;
const userState=u=>!u.enable?'off':u.expiry&&u.expiry<=nowS()?'expired':u.totalBytes&&used(u)>=u.totalBytes?'full':'active';
const stateTag=s=>html`<span class=${'tag '+(s==='active'?'ok':s==='off'?'':'bad')}>${t({active:'stActive',off:'stOff',expired:'stExpired',full:'stFull'}[s])}</span>`;

function QrModal({c,onClose}){
  const [qr,setQr]=useState('');
  useEffect(()=>{let u='',gone=false;blobUrl('clients/'+c.id+'/qr').then(v=>{if(gone){URL.revokeObjectURL(v);return}u=v;setQr(v)}).catch(()=>toast(t('net')));return()=>{gone=true;if(u)URL.revokeObjectURL(u)}},[]);
  return html`<${Modal} title=${'QR · '+c.email} onClose=${onClose}>${qr?html`<img class="qr" src=${qr} alt="QR"/>`:html`<div class="sub">…</div>`}
    <label>${t('sub')}</label><div class="row" style="flex-wrap:nowrap"><input class="ltr" readonly value=${c.subUrl||''} onFocus=${e=>e.target.select()}/><button class="btn" onClick=${()=>copy(c.subUrl||'')}>${t('copy')}</button></div><//>`;
}

// everything about one user; the connection links stay folded until someone asks for them
function InfoModal({c,all,inbs,nodes,onRotate,onRotateId,onClose}){
  const rows=rowsOf(c,all),[links,setLinks]=useState([]);
  useEffect(()=>{let gone=false;Promise.all(rows.filter(r=>r.inboundId).map(r=>api('clients/'+r.id+'/links','GET',null,true).then(x=>({id:r.id,inb:r.inboundId,link:x.link})).catch(()=>null)))
    .then(v=>{if(!gone)setLinks(v.filter(x=>x&&x.link))});return()=>{gone=true}},[c.subId,rows.map(r=>r.id+':'+r.inboundId+':'+r.uuid).join()]);
  const byId=id=>inbs.find(i=>i.id===id),places=rows.map(r=>byId(r.inboundId)).filter(Boolean);
  const Fact=(k,v)=>html`<tr><th>${k}</th><td>${v}</td></tr>`;
  const Copy=(v,cls)=>html`<div class="row" style="flex-wrap:nowrap"><input class=${'ltr '+(cls||'')} readonly value=${v} onFocus=${e=>e.target.select()}/><button class="btn" onClick=${()=>copy(v)}>${t('copy')}</button></div>`;
  return html`<${Modal} title=${c.email} onClose=${onClose}>
    <table class="tbl facts"><tbody>
      ${Fact(t('colStatus'),stateTag(userState(c)))}
      ${Fact(t('usage'),html`<span class="ltr">${fmtB(used(c))} / ${lim(c.totalBytes)}</span>`)}
      ${Fact(t('upDown'),html`<span class="ltr">↑ ${fmtB(rows.reduce((a,r)=>a+r.up,0))} · ↓ ${fmtB(rows.reduce((a,r)=>a+r.down,0))}</span>`)}
      ${Fact(t('expiry'),html`<span class="ltr">${fmtExp(c.expiry)}</span>`)}
      ${Fact(t('devLimit'),c.ipLimit||'∞')}
      ${Fact(t('inbounds'),places.length?places.map(i=>html`<div key=${i.id}><bdi>${inbName(i,nodes)}</bdi></div>`):t('noPlaceTag'))}
      ${c.createdAt?Fact(t('created_at'),html`<bdi>${fmtDT(c.createdAt)}</bdi>`):null}
      ${c.note?Fact(t('note'),html`<bdi>${c.note}</bdi>`):null}
    </tbody></table>
    <label>${t('sub')}</label>${Copy(c.subUrl||'','sub-url')}
    ${links.length>0&&html`<details class="cfg"><summary>${t('cfgLinks')} (${links.length})</summary>
      ${links.map(l=>html`<label key=${'l'+l.id}><bdi>${byId(l.inb)?inbName(byId(l.inb),nodes):''}</bdi></label>${Copy(l.link)}`)}</details>`}
    <div class="row" style="margin-top:10px"><button class="btn ghost rot" onClick=${onRotate}>${t('rotLink')}</button><button class="btn ghost rot-id" onClick=${onRotateId}>${t('rotId')}</button></div><//>`;
}

// useUserActions gives a list the buttons and the windows they open. all = every client row, reload = read again.
function useUserActions(all,inbs,nodes,reload){
  const [win,setWin]=useState(null),[delU,setDelU]=useState(null),busy=useRef(false);
  const run=async f=>{if(busy.current)return;busy.current=true;try{await f();await reload()}catch{}busy.current=false};
  const fresh=id=>all.find(x=>x.id===id);
  const toggle=c=>run(()=>api('clients/'+c.id+'/enable','POST',{enable:!c.enable}));
  const reset=async c=>{if(await confirmBox(t('resetQ')+'\n'+c.email))run(()=>api('clients/'+c.id+'/reset','POST'))};
  // place: the list is one inbound, so deleting may mean "only from here"
  const remove=async(c,place)=>{const n=c.shared?c.groupSize:1;
    if(place&&n>1){setDelU(c);return}
    if(await confirmBox(t('delClQ')+'\n'+c.email+(n>1?'\n'+t('delEverywhere').replace('{n}',n):'')))run(()=>api('clients/'+c.id+(n>1?'?all=1':''),'DELETE'))};
  // the edit form saves quota and expiry, so it opens on what the server holds now, not on what the list last read
  const edit=async c=>{try{const cs=await api('clients')||[],x=cs.find(y=>y.id===c.id);if(x)setWin({k:'edit',id:x.id,c:x,all:cs});else await reload()}catch{}};
  const rotate=async c=>{if(!await confirmBox(t('rotQ')))return;try{const r=await api('clients/'+c.id+'/rotate-sub','POST');toast(r.told?t('rotTold'):t('rotDone'),'ok');await reload()}catch{}};
  const rotateId=async c=>{if(!await confirmBox(t('rotIdQ')+'\n'+c.email))return;try{const r=await api('clients/'+c.id+'/rotate-id','POST');toast(r.node?t('rotIdNode'):r.told?t('rotIdTold'):t('rotIdDone'),'ok');await reload()}catch{}};
  const buttons=(c,place)=>!can('clients')?html`<span class=${'tag'+(c.enable?' ok':'')}>${c.enable?'●':'○'}</span>`:html`<span class="acts" data-user=${c.id}>
    <${IconBtn} n="qr" label="QR" onClick=${()=>setWin({k:'qr',id:c.id})}/>
    <${IconBtn} n="info" label=${t('actInfo')} onClick=${()=>setWin({k:'info',id:c.id})}/>
    <${IconBtn} n="copy" label=${t('actCopy')} onClick=${()=>copy(c.subUrl||'')}/>
    <${IconBtn} n="reset" label=${t('resetUse')} onClick=${()=>reset(c)}/>
    <${IconBtn} n="edit" label=${t('edit')} onClick=${()=>edit(c)}/>
    <${IconBtn} n="del" cls="bad" label=${t('del')} onClick=${()=>remove(c,place)}/>
    <${Switch} on=${c.enable} onClick=${()=>toggle(c)}/></span>`;
  const c=win&&(win.k==='edit'?win.c:fresh(win.id)),close=()=>setWin(null);
  const windows=html`${c&&win.k==='qr'&&html`<${QrModal} c=${c} onClose=${close}/>`}
    ${c&&win.k==='info'&&html`<${InfoModal} c=${c} all=${all} inbs=${inbs} nodes=${nodes} onRotate=${()=>rotate(c)} onRotateId=${()=>rotateId(c)} onClose=${close}/>`}
    ${c&&win.k==='edit'&&html`<${ClientModal} c=${c} all=${win.all} inbs=${inbs} nodes=${nodes} defInb=${c.inboundId} onClose=${close} onSaved=${()=>{close();reload()}}/>`}
    ${delU&&html`<${Modal} title=${t('del')+' · '+delU.email} onClose=${()=>setDelU(null)} footer=${html`<button class="btn" onClick=${()=>setDelU(null)}>${t('cancel')}</button>
      <button class="btn" id="del-here" onClick=${()=>{const d=delU;setDelU(null);run(()=>api('clients/'+d.id,'DELETE'))}}>${t('delHere')}</button>
      <button class="btn bad" id="del-all" onClick=${()=>{const d=delU;setDelU(null);run(()=>api('clients/'+d.id+'?all=1','DELETE'))}}>${t('delAll')}</button>`}><div>${t('delWhich').replace('{n}',delU.groupSize)}</div><//>`}`;
  return {buttons,windows};
}

function UsersModal({inb,cl,nodes,onClose,onSaved}){
  const list=userList(cl),was=list.filter(u=>u.places.includes(inb.id)).map(u=>u.id);
  const [on,setOn]=useState(was),[q,setQ]=useState(''),[busy,setBusy]=useState(false);
  const fixed=u=>u.trial&&u.places.length>0&&!u.places.includes(inb.id);
  const shown=list.filter(u=>!q.trim()||(u.email+' '+u.note).toLowerCase().includes(q.trim().toLowerCase()));
  const add=on.filter(x=>!was.includes(x)),rem=was.filter(x=>!on.includes(x));
  const save=async()=>{if(rem.length&&!await confirmBox(t('pickRemQ').replace('{n}',rem.length)))return;setBusy(true);
    try{await api('inbounds/'+inb.id+'/users','POST',{add,remove:rem});toast(t('saved'),'ok');onSaved()}catch{}setBusy(false)};
  return html`<${Modal} title=${t('pickT')+' · '+inbName(inb,nodes)} onClose=${onClose} footer=${html`<span class="sub ltr">+${add.length} / −${rem.length}</span><button class="btn" onClick=${onClose}>${t('cancel')}</button><button class="btn pri" id="pick-save" disabled=${busy||!(add.length||rem.length)} onClick=${save}>${t('save')}</button>`}>
    <div class="row" style="margin-bottom:8px"><input style="max-width:200px" placeholder=${t('search')} value=${q} onInput=${e=>setQ(e.target.value)}/>
      <button class="btn" id="pick-all" onClick=${()=>setOn([...new Set([...on,...shown.filter(u=>!fixed(u)).map(u=>u.id)])])}>${t('pickAll')}</button>
      <button class="btn" id="pick-none" onClick=${()=>setOn(on.filter(x=>!shown.some(u=>u.id===x)))}>${t('pickNone')}</button></div>
    <div id="pick-list" style="display:grid;gap:6px;max-height:48vh;overflow:auto">${shown.map(u=>html`<label class="row" key=${u.id} style="gap:8px;flex-wrap:nowrap;font-weight:400;margin:0;color:var(--tx)"><input type="checkbox" style="width:auto" data-user=${u.id} disabled=${fixed(u)} checked=${on.includes(u.id)} onChange=${()=>setOn(on.includes(u.id)?on.filter(x=>x!==u.id):[...on,u.id])}/>
      <span>${u.email}${u.note&&html` <span class="sub">${u.note}</span>`}${!u.places.length&&html` <span class="tag warnt">${t('noPlaceTag')}</span>`}${u.trial&&html` <span class="tag">${t('trialTag')}</span>`}</span></label>`)}
      ${!shown.length&&html`<div class="sub">—</div>`}</div>
    <div class="sub" style="margin-top:8px">${t('pickHint')}</div><//>`;
}

// ---------- delete an inbound or a node without deleting anyone ----------
const removeNodeCmd='bash <(curl -Ls https://raw.githubusercontent.com/medyait/azad/main/install.sh) --remove-node';
function RemoveModal({title,path,gone,nodes,node,onClose,onDone}){
  const [imp,setImp]=useState(null),[inbs,setInbs]=useState([]),[how,setHow]=useState('keep'),[to,setTo]=useState(''),[busy,setBusy]=useState(false);
  useEffect(()=>{Promise.all([api(path+'/impact'),api('inbounds')]).then(([a,b])=>{setImp(a);setInbs(b||[])}).catch(()=>onClose())},[]);
  const targets=inbs.filter(i=>!gone(i));
  const go=async()=>{const q=imp.users?'?users='+how+(how==='move'?'&to='+to:''):'';setBusy(true);
    try{await api(path+q,'DELETE');toast(t('saved'),'ok');onDone()}catch{}setBusy(false)};
  const radio=(v,label,off)=>html`<label class="row" style="gap:8px;flex-wrap:nowrap;font-weight:400;color:var(--tx)"><input type="radio" style="width:auto" name="rm-how" data-how=${v} disabled=${off} checked=${how===v} onChange=${()=>setHow(v)}/><span>${label}</span></label>`;
  return html`<${Modal} title=${title} onClose=${onClose} footer=${html`<button class="btn" onClick=${onClose}>${t('cancel')}</button><button class="btn bad" id="rm-go" disabled=${busy||!imp||(imp.users>0&&how==='move'&&!to)} onClick=${go}>${t('del')}</button>`}>
    ${!imp?html`<div class="sub">…</div>`:html`
    ${node&&html`<div style="margin-bottom:8px">${t('rmNodeInb').replace('{n}',imp.inbounds||0)}</div>`}
    ${imp.users?html`<div class="warn" style="margin-bottom:8px">${t('rmHas').replace('{n}',imp.users).replace('{a}',imp.alone)}</div>
      ${radio('keep',t('rmKeep'))}${radio('move',t('rmMove'),!targets.length)}
      ${how==='move'&&html`<select id="rm-to" value=${to} onChange=${e=>setTo(e.target.value)}><option value="">—</option>${targets.map(i=>html`<option value=${i.id}>${inbName(i,nodes)}</option>`)}</select>`}`
      :html`<div>${t('rmNone')}</div>`}
    ${imp.plans.length>0&&html`<div class="sub warn" style="margin-top:8px">${t('rmPlans').replace('{p}',imp.plans.join('، '))}</div>`}
    ${node&&html`<label style="margin-top:12px">${t('rmUninstall')}</label><textarea class="ltr" rows="3" readonly value=${removeNodeCmd} onFocus=${e=>e.target.select()}></textarea>
      <div class="row" style="margin-top:6px"><button class="btn" onClick=${()=>copy(removeNodeCmd)}>${t('copy')}</button></div>`}`}<//>`;
}

// ---------- Inbound create/edit: preset step, simple form, Reality target scan ----------
const hostOf=d=>String(d||'').trim().replace(/^https?:\/\//,'').replace(/[\/?#].*$/,'').replace(/:\d+$/,'');
const PRESETS=[{id:'reality',v:{protocol:'vless',network:'tcp',security:'reality'}},{id:'ws',tls:1,v:{protocol:'vless',network:'ws',security:'tls'}},
  {id:'grpc',tls:1,v:{protocol:'vless',network:'grpc',security:'tls'}},{id:'adv',v:{protocol:'vless',network:'tcp',security:'none'}}];
const FPS=['chrome','firefox','safari','edge','random','ios','android','360','qq'];
const rsn=r=>/^no TLS 1\.3/.test(r)?t('rTls'):/^no h2/.test(r)?t('rH2')+r.slice(5):r;
const KV=(k,v,c)=>html`<dt>${k}</dt><dd class=${c||''}><bdi>${v}</bdi></dd>`;

const IRAN_WARN='iranian site: this name does not fit a server outside Iran';
const RISKY_WARN='xray warns against this name as a reality target: it raises the chance of the server address being blocked';
const isIran=(d,list)=>{const h=String(d||'').toLowerCase().replace(/^www\./,'');return h.endsWith('.ir')||(list||[]).some(x=>x.replace(/^www\./,'')===h)};
function ScanCard({r}){
  const dead=r.error&&!r.tls;
  return html`<div class="res"><div class="hd"><span class="ltr">${r.host}${r.port!==443?':'+r.port:''}</span>
    <span class=${'tag '+(r.feasible?'ok':'bad')}>${r.feasible?t('feasible'):t('notFeasible')}</span></div>
    ${dead?html`<div class="pad badc">${r.error}</div>`:html`<dl>
      ${KV(t('sniUsed'),r.sni||'—')}${r.ip&&KV('IP',r.ip)}
      ${KV(t('tlsVer'),r.tls||'—',r.tls==='TLS 1.3'?'okc':'badc')}${KV('ALPN',r.alpn||'—',r.alpn==='h2'?'okc':'badc')}
      ${r.subject&&KV(t('cert'),r.subject+' · '+(r.issuer||'?'),r.certOk?'okc':'warn')}
      ${r.notAfter&&KV(t('expires'),html`<bdi>${new Date(r.notAfter*1000).toISOString().slice(0,10)}</bdi> · ${r.daysLeft} ${t('daysLeft')}`)}
      ${r.chainLen>0&&KV(t('chain'),fmtB(r.chainBytes)+' · '+r.chainLen)}
      ${r.latencyMs>0&&KV(t('latency'),r.latencyMs+' ms')}</dl>`}
    ${(r.reasons||[]).map(x=>html`<div class="pad badc" key=${x}>✕ ${rsn(x)}</div>`)}
    ${(r.warnings||[]).map(x=>x===IRAN_WARN?html`<div class="pad warn scan-ir" key=${x}>! ${t('rIran')}</div>`:x===RISKY_WARN?html`<div class="pad warn scan-risky" key=${x}>! ${t('rRisky')}</div>`:html`<div class="pad warn ltr" key=${x}>! ${x}</div>`)}</div>`;
}

function InboundModal({i,onClose,onSaved,onRotated}){
  const isNew=!i.id;
  const [h,setH]=useState(null),[step,setStep]=useState(isNew?1:2),[pre,setPre]=useState(isNew?'':(i.security==='reality'?'reality':'adv')),
    [f,setF]=useState(isNew?{}:{...i}),[adv,setAdv]=useState(!isNew&&i.security!=='reality'),[busy,setBusy]=useState(''),
    [res,setRes]=useState(null),[found,setFound]=useState(null),[saving,setSaving]=useState(false),
    [sniMan,setSniMan]=useState(!isNew&&!!i.realitySni&&i.realitySni!==hostOf(i.realityDest)),
    [nodes,setNodes]=useState([]),[nodeId,setNodeId]=useState(i.nodeId||0);
  const hq=()=>'inbounds/hints'+(nodeId?'?node='+nodeId:'');
  useEffect(()=>{api('nodes/brief','GET',null,true).then(x=>setNodes(x||[])).catch(()=>{})},[]);
  useEffect(()=>{api(hq(),'GET',null,true).then(setH).catch(()=>setH({tls:false,domain:'',dest:'www.nvidia.com:443',ports:{reality:443,tls:443}}))},[nodeId]);
  const set=(k,v)=>setF(x=>({...x,[k]:v}));
  const kind=x=>x.security==='reality'?'reality':'tls';
  const pickPreset=p=>{setPre(p.id);setF({...p.v,port:h.ports[p.id==='ws'||p.id==='grpc'?'tls':'reality'],realityDest:p.id==='reality'?h.dest:'',realitySni:p.id==='reality'?hostOf(h.dest):'',fingerprint:'chrome'});
    setSniMan(false);setAdv(p.id==='adv');setRes(null);setFound(null);setStep(2)};
  // Sends what is in the box: the server moves it only when this inbound could not use that port.
  const freePort=async()=>{const cur=+f.port||0,q=new URLSearchParams();if(nodeId)q.set('node',nodeId);if(!isNew)q.set('inbound',i.id);if(cur>0&&cur<65536)q.set('port',cur);
    try{const x=await api('inbounds/hints?'+q),p=x.ports[kind(f)];if(!p)return;
      if(p===cur){toast(t('portKept').replace('{p}',cur),'ok');return}
      set('port',p);if(cur)toast((x.holder?t('portHeld').replace('{n}',()=>x.holder):t('portTaken')).replace('{p}',cur).replace('{q}',p))}catch{}};
  const setSec=s=>setF(x=>{const n={...x,security:s};if(s==='reality'){n.protocol='vless';if(n.network==='ws')n.network='tcp';if(!n.realityDest){n.realityDest=h.dest;n.realitySni=hostOf(h.dest)}}return n});
  const setProto=p=>setF(x=>({...x,protocol:p,...(p!=='vless'&&x.security==='reality'?{security:'none'}:{})}));
  const setNet=n=>setF(x=>({...x,network:n,...(n==='ws'&&x.security==='reality'?{security:'none'}:{})}));
  const onDest=v=>setF(x=>({...x,realityDest:v,...(sniMan?{}:{realitySni:hostOf(v)})}));
  const doScan=async()=>{if(busy)return;setBusy('scan');setRes(null);try{const r=await api('reality/scan','POST',{targets:[f.realityDest||''],sni:f.realitySni||''});setRes(r.results[0])}catch{}setBusy('')};
  const doFind=async()=>{if(busy)return;setBusy('find');setFound(null);try{const r=await api('reality/scan','POST',{find:true});setFound({list:r.results||[],scanned:r.scanned})}catch{}setBusy('')};
  const pick=r=>{setF(x=>({...x,realityDest:r.host+':'+r.port,realitySni:r.host}));setSniMan(false);setRes(r);setFound(null)};
  const rotateKeys=async()=>{if(!await confirmBox(t('rotKeysQ')))return;setSaving(true);try{const r=await api('inbounds/'+i.id+'/rotate-keys','POST');toast(r.node?t('rotKeysNode'):t('rotKeysDone'),'ok');onRotated()}catch{}setSaving(false)};
  const save=async()=>{
    const port=+f.port;if(!(port>0&&port<65536)){toast(t('badPort'));return}
    const body={...f,port,nodeId,enable:isNew?true:i.enable};
    if(body.security==='reality'&&body.realityDest&&!/:\d+$/.test(body.realityDest.trim()))body.realityDest=body.realityDest.trim()+':443';
    setSaving(true);
    try{const r=await api('inbounds'+(isNew?'':'/'+i.id),isNew?'POST':'PUT',body);onSaved(r,isNew)}catch{}
    setSaving(false)};
  const title=isNew?t('newInb'):t('editInb')+' · '+i.remark;
  const nodeFlag=nodeId>0?flag((nodes.find(n=>n.id===nodeId)||{}).country):'';
  if(!h)return html`<${Modal} title=${title} onClose=${onClose} wide=${true}><div class="sub">…</div><//>`;
  if(step===1)return html`<${Modal} title=${title} onClose=${onClose} wide=${true} footer=${html`<button class="btn" onClick=${onClose}>${t('cancel')}</button>`}>
    ${isNew&&nodes.some(n=>n.enable)&&html`<div class="fgrid" style="margin-bottom:12px"><div><label>${t('server')}</label>
      <select value=${nodeId} onChange=${e=>setNodeId(+e.target.value)}><option value="0">${t('thisServer')}</option>${nodes.filter(n=>n.enable).map(n=>html`<option key=${n.id} value=${n.id}>${nodeName(n)}</option>`)}</select></div></div>`}
    <div class="sub" style="margin-bottom:10px">${t('pickPreset')}</div>
    <div class="presets">${PRESETS.map(p=>{const off=p.tls&&!h.tls;return html`<button key=${p.id} class="preset" disabled=${off} onClick=${()=>pickPreset(p)}>
      <b>${t('p_'+p.id)} ${p.id==='reality'&&html`<span class="tag ok">${t('recommended')}</span>`}</b><span class="d">${t('p_'+p.id+'d')}</span>
      ${off&&html`<span class="d warn">${t(nodeId?'nodeNoTls':'needSsl')}</span>`}</button>`})}</div><//>`;
  const reality=f.security==='reality',tlsSec=f.security==='tls',ws=f.network==='ws',grpc=f.network==='grpc';
  return html`<${Modal} title=${title} onClose=${onClose} wide=${true} footer=${html`${isNew&&html`<button class="btn" onClick=${()=>setStep(1)}>${t('back')}</button>`}
      <button class="btn" onClick=${onClose}>${t('cancel')}</button><button class="btn pri" disabled=${saving} onClick=${save}>${isNew?t('create'):t('save')}</button>`}>
    ${isNew&&html`<div class="row" style="margin-bottom:6px"><span class="sub">${t('preset')}:</span><span class="tag ok">${t('p_'+pre)}</span><button class="btn ghost" onClick=${()=>setStep(1)}>${t('change')}</button></div>`}
    ${nodeId>0&&html`<div class="row" style="margin-bottom:6px"><span class="sub">${t('server')}:</span><span class="tag">${(nodes.find(n=>n.id===nodeId)&&nodeName(nodes.find(n=>n.id===nodeId)))||'#'+nodeId}</span></div>`}
    <div class="fgrid"><div><label>${t('remark')}</label><input value=${f.remark||''} placeholder=${t('remarkPh')} onInput=${e=>set('remark',e.target.value)}/></div>
      <div><label>${t('port')}</label><div class="row" style="flex-wrap:nowrap"><input class="ltr" type="number" min="1" max="65535" value=${f.port||''} onInput=${e=>set('port',e.target.value)}/>
        <button class="btn" onClick=${freePort}>${t('freePort')}</button></div>
        ${!isNew&&+f.port!==i.port&&html`<div class="sub warn" style="margin-top:4px">${t('portChangeWarn')}</div>`}</div>
      <div><label>${t('ccLabel')}</label><${CountrySelect} id="inb-country" value=${f.country} onChange=${v=>set('country',v)} none=${nodeFlag?t('ccFromNode')+' '+nodeFlag:t('ccNone')}/>
        <div class="sub" style="margin-top:4px">${t('ccHint')}</div></div></div>
    ${reality&&html`<label>${t('dest')}</label>
      <div class="row" style="flex-wrap:nowrap"><input class="ltr" value=${f.realityDest||''} placeholder="www.nvidia.com:443" onInput=${e=>onDest(e.target.value)} onKeyDown=${e=>e.key==='Enter'&&doScan()}/>
        <button class="btn" disabled=${!!busy} onClick=${doScan}>${busy==='scan'?t('scanning'):t('scan')}</button></div>
      <div class="row" style="margin-top:6px"><button class="btn" disabled=${!!busy} onClick=${doFind}>${busy==='find'?t('scanning'):t('findTargets')}</button></div>
      <div class="sub" style="margin-top:4px">${t('scanHint')}</div>${nodeId>0&&html`<div class="sub warn">${t('nodeScanNote')}</div>`}
      ${res&&html`<${ScanCard} r=${res}/>`}
      ${found&&html`<div class="res"><div class="hd"><span>${t('found')} · ${found.list.length}/${found.scanned}</span><button class="btn ghost" onClick=${()=>setFound(null)}>✕</button></div>
        ${found.list.length?html`<div class="found-list"><table class="tbl"><tbody>${found.list.map(r=>html`<tr key=${r.host+r.port}><td class="ltr">${r.host}</td><td class="ltr">${r.latencyMs} ms</td>
          <td><span class="tag ok">TLS 1.3 · h2</span></td><td><button class="btn" onClick=${()=>pick(r)}>${t('useIt')}</button></td></tr>`)}</tbody></table></div>`:html`<div class="pad sub">${t('noneFound')}</div>`}</div>`}
      <label>${t('sni')}</label><input class="ltr" value=${f.realitySni||''} onInput=${e=>{setSniMan(true);set('realitySni',e.target.value)}}/>`}
    ${tlsSec&&html`<div class=${'sub '+(h.domain?'':'warn')} style="margin-top:10px">${h.domain?t('domainIs')+h.domain:t('noDomain')}</div>`}
    <div style="margin-top:14px"><button class="btn ghost" onClick=${()=>setAdv(!adv)}>${adv?'▾':'▸'} ${t('advanced')}</button></div>
    ${adv&&html`<div class="fgrid">
      <div><label>${t('protocol')}</label><select value=${f.protocol} onChange=${e=>setProto(e.target.value)}><option value="vless">VLESS</option><option value="vmess">VMess</option><option value="trojan">Trojan</option></select></div>
      <div><label>${t('network')}</label><select value=${f.network} onChange=${e=>setNet(e.target.value)}><option value="tcp">TCP</option><option value="ws">WebSocket</option><option value="grpc">gRPC</option></select></div>
      <div><label>${t('security')}</label><select value=${f.security} onChange=${e=>setSec(e.target.value)}><option value="none">None</option><option value="tls" disabled=${!h.tls&&f.security!=='tls'}>TLS</option><option value="reality">Reality</option></select></div>
      <div><label>${t('fingerprint')}</label><select value=${f.fingerprint||'chrome'} onChange=${e=>set('fingerprint',e.target.value)}>${FPS.map(x=>html`<option value=${x}>${x}</option>`)}</select></div>
      ${(ws||grpc)&&html`<div><label>${t('path')}</label><input class="ltr" value=${f.path||''} onInput=${e=>set('path',e.target.value)}/></div>`}
      ${(ws||tlsSec)&&!reality&&html`<div><label>${t('host')}</label><input class="ltr" value=${f.host||''} onInput=${e=>set('host',e.target.value)}/></div>`}
      ${!isNew&&reality&&html`<div><label>${t('shortId')}</label><input class="ltr" readonly value=${f.realityShortId||''}/></div>
        <div><label>${t('pubKey')}</label><div class="row" style="flex-wrap:nowrap"><input class="ltr" readonly value=${f.realityPublicKey||''}/><button class="btn" onClick=${()=>copy(f.realityPublicKey||'')}>${t('copy')}</button></div></div>`}
    </div>`}
    ${!isNew&&i.security==='reality'&&ME.owner&&html`<div style="margin-top:12px"><button class="btn bad" id="rot-keys" disabled=${saving} onClick=${rotateKeys}>${t('rotKeys')}</button><div class="sub" style="margin-top:4px">${t('rotKeysHint')}</div></div>`}<//>`;
}

// ---------- Ad blocker page ----------
const fmtDate=s=>s?new Date(s*1000).toISOString().slice(0,16).replace('T',' '):'';
function AdPage(){
  const [s,setS]=useState(null),[txt,setTxt]=useState(''),[busy,setBusy]=useState(false);
  const load=()=>api('adblock').then(x=>{setS(x);return x}).catch(()=>null);
  useEffect(()=>{load().then(x=>x&&setTxt(x.custom||''))},[]);
  if(!s)return html`<div class="sub">…</div>`;
  const post=async(b,msg)=>{try{const x=await api('adblock','POST',b);setS(x);if(msg)toast(msg,'ok');return x}catch{return null}};
  const update=async()=>{if(busy)return;setBusy(true);try{const x=await api('adblock/update','POST',{source:s.source});setS(x);toast(t('adDone')+' · '+x.result.ads+' '+t('adEntries'),'ok')}catch{await load()}setBusy(false)};
  const reset=async()=>{if(!await confirmBox(t('adResetQ')))return;try{setS(await api('adblock/reset','POST'));toast(t('adResetDone'),'ok')}catch{}};
  const d=s.data||{},dirty=txt.trim()!==(s.custom||'').trim();
  const SRC={loyalsoldier:['srcLoyal','srcLoyalD'],v2fly:['srcV2','srcV2D']};
  return html`<div class="card"><div class="row" style="justify-content:space-between;flex-wrap:nowrap"><div><div class="k">${t('ads')}</div><div class="sub">${t('adsHint')}</div></div>
      <${Switch} on=${s.enabled} onClick=${()=>post({enabled:!s.enabled},t(s.enabled?'adOff':'adOn'))}/></div>
    ${!s.enabled&&html`<div class="sub warn" style="margin-top:8px">${t('adsOnHint')}</div>`}</div>
  <div class="card" style="margin-top:12px"><div class="k">${t('adData')}</div>
    <div style="margin-top:10px">${t('adSource')}</div>
    <div class="presets" style="margin-top:6px">${s.sources.map(x=>html`<button key=${x.id} class=${'preset opt'+(s.source===x.id?' on':'')} onClick=${()=>s.source!==x.id&&post({source:x.id})}>
      <b>${t(SRC[x.id][0])}</b><span class="d">${t(SRC[x.id][1])}</span></button>`)}</div>
    <div style="margin-top:12px">${d.updated?html`<span class="tag ok">${t('adUpdatedOn')} <bdi>${fmtDate(s.updatedAt||d.mtime)}</bdi></span>`:html`<span class="tag">${t('adBuiltin')}</span>`}
      <span class="sub"> ${d.ads?html`<bdi>${d.ads.toLocaleString()}</bdi> ${t('adEntries')}`:''} ${d.size?html`· <bdi>${fmtB(d.size)}</bdi>`:''}</span></div>
    ${!d.updated&&html`<div class="sub" style="margin-top:4px">${t('adNever')}</div>`}
    ${d.updated&&s.used&&s.used!==s.source&&html`<div class="sub warn" style="margin-top:4px">${t('adSrcNote')}</div>`}
    ${d.error&&html`<div class="sub badc" style="margin-top:4px">${d.error}</div>`}
    ${s.error&&html`<div class="sub badc ltr" style="margin-top:4px">${t('adLastErr')}: ${s.error}</div>`}
    <div class="row" style="margin-top:12px"><button class="btn pri" disabled=${busy} onClick=${update}>${busy?t('adUpdating'):t('adUpdate')}</button>
      ${d.updated&&html`<button class="btn" disabled=${busy} onClick=${reset}>${t('adReset')}</button>`}</div>
    <div class="row" style="margin-top:14px;flex-wrap:nowrap;justify-content:space-between"><div><div>${t('adAuto')}</div><div class="sub">${t('adAutoHint')}</div>
      ${s.auto&&s.enabled&&s.nextAuto>0&&html`<div class="sub">${t('adNext')}: <bdi>${fmtDate(s.nextAuto)}</bdi></div>`}</div>
      <${Switch} on=${s.auto} onClick=${()=>post({auto:!s.auto})}/></div></div>
  <div class="card" style="margin-top:12px"><div class="k">${t('adCustom')}</div><div class="sub" style="margin-bottom:8px">${t('adCustomHint')}</div>
    <textarea class="ltr" rows="8" spellcheck="false" placeholder="ads.example.com&#10;full:track.example.net&#10;keyword:telemetry" value=${txt} onInput=${e=>setTxt(e.target.value)}></textarea>
    <div class="row" style="margin-top:8px"><button class="btn pri" disabled=${!dirty} onClick=${async()=>{const x=await post({custom:txt},t('adCustomSaved'));if(x)setTxt(x.custom||'')}}>${t('adCustomSave')}</button>
      <span class="sub">${s.customCount} ${t('adRules')}</span></div></div>
  <div class="sub" style="margin-top:12px">${t('adLimits')}</div>`;
}

function Inbounds(){
  const [rm,setRm]=useState(null),[pick,setPick]=useState(null),[assign,setAssign]=useState('');
  const [inb,setInb]=useState(null),[cl,setCl]=useState([]),[open,setOpen]=useState({}),[q,setQ]=useState(''),[edit,setEdit]=useState(null),[ie,setIe]=useState(null),[nodes,setNodes]=useState([]);
  const load=()=>Promise.all([api('inbounds'),api('clients'),api('nodes/brief','GET',null,true).catch(()=>[])]).then(([a,b,n])=>{setInb(a||[]);setCl(b||[]);setNodes(n||[])}).catch(()=>{});
  useEffect(()=>{load()},[]);
  const act=useUserActions(cl,inb||[],nodes,load);
  if(!inb)return html`<div class="sub">…</div>`;
  const of=id=>cl.filter(c=>c.inboundId===id),tot=cl.reduce((a,c)=>({u:a.u+c.up,d:a.d+c.down}),{u:0,d:0}),ql=q.trim().toLowerCase();
  const rows=inb.filter(i=>!ql||(i.remark+' '+i.port).toLowerCase().includes(ql)||of(i.id).some(c=>c.email.toLowerCase().includes(ql)));
  const run=async f=>{try{await f();load()}catch{}};
  const lost=cl.filter(c=>!c.inboundId&&(!ql||c.email.toLowerCase().includes(ql)));
  const savedInb=async(r,isNew)=>{setIe(null);await load();if(isNew&&r&&r.id){toast(t('created'),'ok');setEdit({inboundId:r.id})}else toast(t('saved'),'ok')};
  return html`<div class="grid" style="margin-bottom:12px">
    <${Stat} k=${t('sent')} v=${html`<span class="ltr">${'↑ '+fmtB(tot.u)+' / ↓ '+fmtB(tot.d)}</span>`}/><${Stat} k=${t('usage')} v=${fmtB(tot.u+tot.d)}/><${Stat} k=${t('totInb')} v=${inb.length}/></div>
  ${lost.length>0&&html`<div class="card warn" id="no-place" style="margin-bottom:12px"><div class="row" style="margin-bottom:8px"><b>${t('noPlace')} (${lost.length})</b>
    ${can('clients')&&inb.length>0&&html`<select style="max-width:240px" id="assign-to" value=${assign} onChange=${e=>setAssign(e.target.value)}><option value="">${t('assignTo')}</option>${inb.map(i=>html`<option value=${i.id}>${inbName(i,nodes)}</option>`)}</select>
      <button class="btn pri" id="assign-all" disabled=${!assign} onClick=${()=>run(async()=>{await api('inbounds/'+assign+'/users','POST',{add:lost.map(c=>c.id),remove:[]});setAssign('');toast(t('saved'),'ok')})}>${t('assignAll')}</button>`}</div>
    <div class="sub" style="margin-bottom:8px">${t('noPlaceD')}</div>
    <div class="scroll" style="max-height:40vh"><table class="tbl in"><tbody>${lost.map(c=>html`<tr key=${c.id}><td>${act.buttons(c)}</td><td>${c.email}${c.note&&html` <span class="sub">${c.note}</span>`}</td><td class="ltr">${fmtB(c.shared?c.groupUsed:c.up+c.down)} / ${lim(c.totalBytes)}</td><td>${fmtExp(c.expiry)}</td></tr>`)}</tbody></table></div></div>`}
  <div class="card"><div class="row" style="margin-bottom:12px">${ME.owner&&html`<button class="btn pri" onClick=${()=>setIe({})}>+ ${t('addInb')}</button>`}
    ${can('clients')&&html`<button class="btn" disabled=${!inb.length} onClick=${()=>setEdit({})}>+ ${t('addCl')}</button>`}
    <input style="max-width:220px" placeholder=${t('search')} value=${q} onInput=${e=>setQ(e.target.value)}/></div>
  <div class="scroll"><table class="tbl"><thead><tr><th></th><th>ID</th><th>${t('enabled')}</th><th>${t('remark')}</th><th>${t('port')}</th>${nodes.length>0&&html`<th>${t('server')}</th>`}<th>Protocol</th><th>${t('clientsC')}</th><th>${t('usage')}</th><th></th></tr></thead><tbody>
  ${rows.map(i=>{const cs=of(i.id),on=open[i.id];return html`<tr key=${'a'+i.id}>
    <td><button class="btn ghost" onClick=${()=>setOpen({...open,[i.id]:!on})}>${on?'▾':'▸'}</button></td><td>${i.id}</td>
    <td>${ME.owner?html`<${Switch} on=${i.enable} onClick=${()=>run(()=>api('inbounds/'+i.id,'PUT',{...i,enable:!i.enable}))}/>`:html`<span class=${'tag'+(i.enable?' ok':'')}>${i.enable?'●':'○'}</span>`}</td><td class="inb-title"><bdi>${inbTitle(i,nodes)}</bdi></td><td>${i.port}</td>
    ${nodes.length>0&&html`<td>${i.nodeId?html`<span class=${'tag '+nodeTone(nodes.find(n=>n.id===i.nodeId))} title=${(nodes.find(n=>n.id===i.nodeId)||{}).health||''}>${nodeLabel(nodes,i.nodeId)}</span>`:html`<span class="sub">${t('thisServer')}</span>`}</td>`}
    <td><span class="tag">${i.protocol}</span> <span class="tag ok">${i.network}</span> <span class="tag">${i.security}</span></td>
    <td>${cs.length} <span class="sub">(${cs.filter(alive).length} ${t('active')})</span></td><td>${fmtB(cs.reduce((a,c)=>a+c.up+c.down,0))}</td>
    <td class="row" style="flex-wrap:nowrap">${can('clients')&&html`<button class="btn" onClick=${()=>setEdit({inboundId:i.id})} title=${t('addClHere')}>+</button><button class="btn inb-users" onClick=${()=>setPick(i)}>${t('pickBtn')}</button>`}${ME.owner&&html`<button class="btn" onClick=${()=>setIe(i)}>${t('edit')}</button><button class="btn bad ghost inb-del" onClick=${()=>setRm(i)}>${t('del')}</button>`}</td></tr>
    ${on&&html`<tr key=${'b'+i.id}><td></td><td colspan=${nodes.length>0?9:8} class="sub-row">${cs.length?html`<table class="tbl in"><tbody>${cs.map(c=>html`<tr key=${c.id}>
      <td>${act.buttons(c,true)}</td>
      <td>${c.email}${c.trial&&html` <span class="tag">${t('trialTag')}</span>`}${c.shared&&c.groupSize>1&&html` <span class="tag" title=${t('sharedTip')}>${t('shared')} ×${c.groupSize}</span>`}${!alive(c)&&c.enable&&html` <span class="tag bad">!</span>`}${c.ipLimit>0&&html` <span class="tag" title=${t('devLimit')}>${c.ipLimit}×</span>`}</td><td style="min-width:150px"><span class="ltr">${fmtB(used(c))} / ${lim(c.totalBytes)}</span><${Bar} c=${c}/></td>
      <td>${fmtExp(c.expiry)}</td></tr>`)}</tbody></table>`:html`<span class="sub">${t('noClients')}</span>`}</td></tr>`}`})}
  </tbody></table></div></div>
  ${!inb.length&&html`<div class="card" style="text-align:center;margin-top:12px;padding:28px"><div style="font-size:16px;font-weight:600">${t('noInb')}</div><div class="sub" style="margin:6px 0 14px">${t('noInbD')}</div>${ME.owner&&html`<button class="btn pri" onClick=${()=>setIe({})}>+ ${t('addInb')}</button>`}</div>`}
  ${ie&&html`<${InboundModal} i=${ie} onClose=${()=>setIe(null)} onSaved=${savedInb} onRotated=${()=>{setIe(null);load()}}/>`}
  ${pick&&html`<${UsersModal} inb=${pick} cl=${cl} nodes=${nodes} onClose=${()=>setPick(null)} onSaved=${()=>{setPick(null);load()}}/>`}
  ${rm&&html`<${RemoveModal} title=${t('del')+' · '+inbName(rm,nodes)} path=${'inbounds/'+rm.id} gone=${i=>i.id===rm.id} nodes=${nodes} onClose=${()=>setRm(null)} onDone=${()=>{setRm(null);load()}}/>`}
  ${edit&&html`<${ClientModal} c=${edit} all=${cl} inbs=${inb} nodes=${nodes} defInb=${inb[0]&&inb[0].id} onClose=${()=>setEdit(null)} onSaved=${()=>{setEdit(null);load()}}/>`}
  ${act.windows}`;
}


// ---------- Online users ----------
const ago=ts=>{const s=Math.max(0,Math.floor(nowS()-ts));return s<5?t('now'):s<60?s+' '+t('agoS'):Math.floor(s/60)+' '+t('agoM')};
// speed is always drawn the same way: upload on top, download under it
const Spd=({u})=>html`<span class="ltr spd"><span class="up">↑ ${fmtB(u.upBps)}/s</span><span class="down">↓ ${fmtB(u.downBps)}/s</span></span>`;

// read now and then every ms, never two reads at once, and rest while the tab is hidden
function usePoll(read,ms){
  const fn=useRef(read);fn.current=read;
  useEffect(()=>{let busy=false;const tick=async()=>{if(busy)return;busy=true;try{await fn.current()}catch{}busy=false};tick();
    const i=setInterval(()=>{if(!document.hidden)tick()},ms);return()=>clearInterval(i)},[]);
}

function OnlineTab({d,cl,act}){
  const [q,setQ]=useState(''),[bl,setBl]=useState(false);
  const ql=q.trim().toLowerCase();
  const rows=d.users.filter(u=>(!ql||(u.email+' '+u.note+' '+u.ips.map(i=>i.ip).join(' ')).toLowerCase().includes(ql))&&(!bl||u.blocked.length>0));
  const row=id=>cl.find(c=>c.id===id);
  return html`<div class="grid s2" style="margin-bottom:12px">
    <${Stat} k=${t('onlUsers')} v=${d.users.filter(u=>u.online).length}/>
    <${Stat} k=${t('onlAddrs')} v=${d.totalIPs}/>
    <${Stat} k=${t('onlBlocked')} v=${html`<span class=${d.blocked?'warn':''}>${d.blocked}</span>`}/>
    <${Stat} k=${t('xray')} v=${html`<span class=${'tag '+(d.xrayRunning?'ok':'bad')}>${d.xrayRunning?t('running'):t('stopped')}</span>`}/></div>
  ${d.limitProblem&&html`<div class="card warn" id="limit-problem" style="margin-bottom:12px">${t('limitProblem')} <bdi class="ltr">${d.limitProblem}</bdi></div>`}
  <div class="card"><div class="row" style="margin-bottom:12px"><input style="max-width:240px" placeholder=${t('search')} value=${q} onInput=${e=>setQ(e.target.value)}/>
    <label class="row" style="margin:0;gap:6px"><input type="checkbox" style="width:auto" checked=${bl} onChange=${e=>setBl(e.target.checked)}/>${t('onlyBlocked')}</label></div>
  ${rows.length?html`<div class="scroll"><table class="tbl cards" id="online-table"><thead><tr><th>${t('actions')}</th><th>${t('colUser')}</th><th>${t('colSpeed')}</th><th>${t('colAddr')}</th><th>${t('colDev')}</th><th>${t('colUsage')}</th></tr></thead><tbody>
    ${rows.map(u=>html`<tr key=${u.id}>
      <td class="c-acts">${row(u.id)?act.buttons(row(u.id)):null}</td>
      <td class="c-user" style="min-width:96px"><b>${u.email}</b>${u.node&&html` <span class="tag" title=${t('server')}>${u.node}</span>`}${u.note&&html`<div class="sub">${u.note}</div>`}</td>
      <td data-l=${t('colSpeed')}><${Spd} u=${u}/></td>
      <td data-l=${t('colAddr')} style="white-space:nowrap">${u.ips.length?u.ips.map(i=>html`<div key=${i.ip} class="row" style="gap:6px;flex-wrap:nowrap"><bdi class="ltr">${i.ip}</bdi>
        ${(i.app||i.os)&&html`<span class="tag" title=${i.ua}>${[i.app,i.os].filter(Boolean).join(' · ')}</span>`}
        ${i.blocked&&html`<span class="tag bad">${t('blockedTag')}</span>`}<span class="sub">${ago(i.lastSeen)}</span></div>`):html`<span class="sub">…</span>`}</td>
      <td data-l=${t('colDev')}><span class=${'tag'+(u.ipLimit&&u.blocked.length?' warnt':'')}>${u.ipLimit?u.devices+' / '+u.ipLimit:u.ips.length+' / ∞'}</span></td>
      <td data-l=${t('colUsage')} style="min-width:140px"><span class="ltr">${fmtB(u.up+u.down)} / ${lim(u.totalBytes)}</span><${Bar} c=${u}/></td></tr>`)}</tbody></table></div>`
    :html`<div style="text-align:center;padding:26px"><div style="font-size:16px;font-weight:600">${t('onlNone')}</div><div class="sub" style="margin-top:6px">${t('onlNoneD')}</div></div>`}
  </div>
  <div class="card sub" style="margin-top:12px;line-height:1.9">${t('onlNote')}</div>`;
}

const PER_PAGE=50;
const SORTS=['name','status','speed','usage','left','expiry','created'];
const sortName=k=>({name:t('sort_name'),status:t('sort_status'),speed:t('sort_speed'),usage:t('sort_usage'),left:t('sort_left'),expiry:t('sort_expiry'),created:t('sort_created')})[k];
// which way a column starts when it is chosen: names and dates upwards, amounts from the biggest
const SORT_DIR={name:1,status:-1,speed:-1,usage:-1,left:1,expiry:1,created:-1};
function AllTab({cl,inbs,nodes,speed,act}){
  const saved=(ls('az_usort')||'').split(':');
  const [q,setQ]=useState(''),[fi,setFi]=useState(''),[fn,setFn]=useState(''),[fs,setFs]=useState(''),[page,setPage]=useState(0),
        [sort,setSort]=useState(SORTS.includes(saved[0])?saved[0]:'name'),[dir,setDir]=useState(saved[1]==='-1'?-1:1);
  const byId=new Map(inbs.map(i=>[i.id,i]));
  // one entry per person: a user on several inbounds is one line, with the speeds of all their rows added up
  const users=userList(cl).map(u=>{const rows=rowsOf(u,cl),v={...u,upBps:0,downBps:0,online:false};
    for(const r of rows){const s=speed.get(r.id);if(s){v.upBps+=s.upBps;v.downBps+=s.downBps;v.online=v.online||s.online}}
    v.inbs=u.places.map(id=>byId.get(id)).filter(Boolean);return v});
  const ql=q.trim().toLowerCase();
  // inbound and node must be true of the same place
  const atPlace=u=>{if(fi==='0')return !u.inbs.length&&fn==='';if(fi===''&&fn==='')return true;
    return u.inbs.some(i=>(fi===''||i.id===+fi)&&(fn===''||(i.nodeId||0)===+fn))};
  const list=users.filter(u=>(!ql||(u.email+' '+(u.note||'')).toLowerCase().includes(ql))&&atPlace(u)&&(!fs||(fs==='online'?u.online:userState(u)===fs)));
  const key={status:u=>(u.online?4:0)+({active:3,full:2,expired:1,off:0})[userState(u)],speed:u=>u.upBps+u.downBps,usage:u=>used(u),
    left:u=>u.totalBytes?Math.max(0,u.totalBytes-used(u)):Infinity,expiry:u=>u.expiry||Infinity,created:u=>u.createdAt||0}[sort];
  const byName=(a,b)=>a.email.localeCompare(b.email,undefined,{numeric:true,sensitivity:'base'}); // user2 before user10
  list.sort((a,b)=>{if(sort==='name')return byName(a,b)*dir;const x=key(a),y=key(b);return x<y?-dir:x>y?dir:byName(a,b)});
  const pages=Math.max(1,Math.ceil(list.length/PER_PAGE)),pg=Math.min(page,pages-1),shown=list.slice(pg*PER_PAGE,(pg+1)*PER_PAGE);
  const order=(k,d)=>{setSort(k);setDir(d);setPage(0);ls('az_usort',k+':'+d)};
  const pick=k=>order(k,k===sort?-dir:SORT_DIR[k]);
  const filter=set=>e=>{set(e.target.value);setPage(0)};
  const Th=(k,label)=>html`<th aria-sort=${sort===k?(dir>0?'ascending':'descending'):'none'}><button type="button" class="th" data-sort=${k} onClick=${()=>pick(k)}>${label}${sort===k?(dir>0?' ▲':' ▼'):''}</button></th>`;
  const left=u=>{if(!u.expiry)return null;const d=Math.ceil((u.expiry-nowS())/86400);return d>0?html`<div class="sub">${d} ${t('daysLeft')}</div>`:null};
  const nodesOf=u=>[...new Set(u.inbs.map(i=>i.nodeId||0))];
  return html`<div class="card"><div class="filters">
      <input id="u-search" placeholder=${t('search')} value=${q} onInput=${e=>{setQ(e.target.value);setPage(0)}}/>
      ${nodes.length>0&&html`<select id="u-node" value=${fn} onChange=${e=>{setFn(e.target.value);setFi('');setPage(0)}}><option value="">${t('allServers')}</option><option value="0">${t('thisServer')}</option>${nodes.map(n=>html`<option key=${n.id} value=${n.id}>${nodeName(n)}</option>`)}</select>`}
      <select id="u-inb" value=${fi} onChange=${filter(setFi)}><option value="">${t('allInbounds')}</option>${inbs.filter(i=>fn===''||(i.nodeId||0)===+fn).map(i=>html`<option key=${i.id} value=${i.id}>${inbName(i,nodes)}</option>`)}<option value="0">${t('noPlaceTag')}</option></select>
      <select id="u-state" value=${fs} onChange=${filter(setFs)}><option value="">${t('allStates')}</option>${[['online','stOnline'],['active','stActive'],['off','stOff'],['expired','stExpired'],['full','stFull']].map(([v,k])=>html`<option key=${v} value=${v}>${t(k)}</option>`)}</select>
      <span class="row" style="flex-wrap:nowrap;gap:4px"><select id="u-sort" aria-label=${t('sortBy')} value=${sort} onChange=${e=>order(e.target.value,SORT_DIR[e.target.value])}>${SORTS.map(k=>html`<option key=${k} value=${k}>${t('sortBy')}: ${sortName(k)}</option>`)}</select>
        <button type="button" class="btn" id="u-dir" title=${t('sortDir')} aria-label=${t('sortDir')} onClick=${()=>order(sort,-dir)}>${dir>0?'▲':'▼'}</button></span></div>
    <div class="sub" id="u-count" style="margin:8px 0">${list.length} / ${users.length}</div>
    ${shown.length?html`<div class="scroll"><table class="tbl cards" id="all-table"><thead><tr><th>${t('actions')}</th>${Th('name',t('colUser'))}${Th('speed',t('colSpeed'))}<th>${t('inbounds')}</th>${nodes.length>0&&html`<th>${t('server')}</th>`}${Th('usage',t('colUsage'))}${Th('expiry',t('expiry'))}</tr></thead><tbody>
      ${shown.map(u=>html`<tr key=${u.id} data-row=${u.email}>
        <td class="c-acts">${act.buttons(u)}</td>
        <td class="c-user" style="min-width:110px"><span class=${'dot'+(u.online?' on':'')} title=${u.online?t('stOnline'):t('stOffline')}></span><b>${u.email}</b>${u.trial&&html` <span class="tag">${t('trialTag')}</span>`}${userState(u)!=='active'&&html` ${stateTag(userState(u))}`}${u.note&&html`<div class="sub"><bdi>${u.note}</bdi></div>`}</td>
        <td data-l=${t('colSpeed')}><${Spd} u=${u}/></td>
        <td data-l=${t('inbounds')}>${u.inbs.length?u.inbs.map(i=>html`<div key=${i.id}><span class="tag"><bdi>${inbTitle(i,nodes)}</bdi></span></div>`):html`<span class="tag warnt">${t('noPlaceTag')}</span>`}</td>
        ${nodes.length>0&&html`<td data-l=${t('server')}>${nodesOf(u).map(id=>html`<div key=${id}><span class="sub">${id?nodeLabel(nodes,id):t('thisServer')}</span></div>`)}</td>`}
        <td data-l=${t('colUsage')} style="min-width:140px"><span class="ltr">${fmtB(used(u))} / ${lim(u.totalBytes)}</span><${Bar} c=${u}/></td>
        <td data-l=${t('expiry')} style="white-space:nowrap"><span class="ltr">${fmtExp(u.expiry)}</span>${left(u)}</td></tr>`)}</tbody></table></div>`
      :html`<div class="sub" style="padding:18px 0;text-align:center">${t(users.length?'noMatch':'noClients')}</div>`}
    ${pages>1&&html`<div class="row" style="margin-top:10px;justify-content:center"><button class="btn" id="u-prev" disabled=${pg===0} onClick=${()=>setPage(pg-1)}>${t('prevPage')}</button><span class="sub ltr">${pg+1} / ${pages}</span><button class="btn" id="u-next" disabled=${pg>=pages-1} onClick=${()=>setPage(pg+1)}>${t('nextPage')}</button></div>`}</div>`;
}

function OnlinePage(){
  const [tab,setTab]=useState(ls('az_utab')==='all'?'all':'on');
  const [d,setD]=useState(null),[cl,setCl]=useState(null),[inbs,setInbs]=useState([]),[nodes,setNodes]=useState([]);
  const loadLive=()=>api('online','GET',null,true).then(setD);
  const loadUsers=()=>Promise.all([api('clients','GET',null,true),api('inbounds','GET',null,true),api('nodes/brief','GET',null,true).catch(()=>[])])
    .then(([c,i,n])=>{setCl(c||[]);setInbs(i||[]);setNodes(n||[])});
  usePoll(loadLive,3000);usePoll(loadUsers,15000);
  const act=useUserActions(cl||[],inbs,nodes,()=>Promise.all([loadUsers(),loadLive()]));
  const go=k=>{setTab(k);ls('az_utab',k)};
  if(!d||!cl)return html`<div class="sub">…</div>`;
  const speed=new Map(d.users.map(u=>[u.id,u]));
  return html`<div class="tabs" role="tablist">${[['on','tabOnline',d.users.filter(u=>u.online).length],['all','tabAll',userList(cl).length]].map(([k,label,n])=>html`<button type="button" key=${k} role="tab" data-tab=${k} aria-selected=${tab===k} class=${tab===k?'on':''} onClick=${()=>go(k)}>${t(label)} <span class="sub">${n}</span></button>`)}</div>
    ${tab==='all'?html`<${AllTab} cl=${cl} inbs=${inbs} nodes=${nodes} speed=${speed} act=${act}/>`:html`<${OnlineTab} d=${d} cl=${cl} act=${act}/>`}
    ${act.windows}`;
}

// ---------- Plans ----------
const fmtDT=ts=>{const d=new Date(ts*1000),l=lang==='fa'?'fa-IR':'en-GB';return d.toLocaleDateString(l)+' '+d.toLocaleTimeString(l,{hour:'2-digit',minute:'2-digit'})};
const money=n=>(+n||0).toLocaleString(lang==='fa'?'fa-IR':'en-US');
function PlanModal({p,onClose,onSaved}){
  const [n,setN]=useState(p.name||''),[g,setG]=useState(p.id?p.totalGb:30),[d,setD]=useState(p.id?p.days:30),[pr,setPr]=useState(p.price||0);
  const [locs,setLocs]=useState(p.inboundIds||[]),[inbs,setInbs]=useState([]),[nodes,setNodes]=useState([]),[gone,setGone]=useState(false);
  useEffect(()=>{api('inbounds').then(x=>{x=x||[];setInbs(x);const have=(p.inboundIds||[]).filter(id=>x.some(i=>i.id===id));
      if(have.length!==(p.inboundIds||[]).length){setLocs(have);setGone(true)}}).catch(()=>{});api('nodes/brief','GET',null,true).then(x=>setNodes(x||[])).catch(()=>{})},[]);
  const flip=id=>setLocs(l=>l.includes(id)?l.filter(x=>x!==id):[...l,id]);
  const save=async()=>{
    if(!n.trim()){toast(t('nameReq'));return}
    const b={name:n.trim(),totalGb:Math.max(0,+g||0),days:Math.max(0,+d||0),price:Math.max(0,+pr||0),inboundIds:locs};
    try{if(p.id)await api('plans/'+p.id,'PUT',{...p,...b});else await api('plans','POST',{...b,active:true});toast(t('saved'),'ok');onSaved()}catch{}
  };
  return html`<${Modal} title=${p.id?t('planEdit'):t('planNew')} onClose=${onClose} footer=${html`<button class="btn" onClick=${onClose}>${t('cancel')}</button><button class="btn pri" onClick=${save}>${t('save')}</button>`}>
    <label>${t('pName')}</label><input value=${n} onInput=${e=>setN(e.target.value)}/>
    <label>${t('pGb')}</label><input type="number" min="0" step="any" value=${g} onInput=${e=>setG(e.target.value)}/>
    <label>${t('pDays')}</label><input type="number" min="0" value=${d} onInput=${e=>setD(e.target.value)}/>
    <label>${t('pPrice')}</label><input type="number" min="0" value=${pr} onInput=${e=>setPr(e.target.value)}/>
    <label style="margin-top:10px">${t('pLocs')}</label>
    ${gone&&html`<div class="sub warn" id="plan-gone">${t('planGone')}</div>`}
    <div id="plan-locs" style="display:grid;gap:6px;margin-top:4px">${inbs.map(i=>html`<label class="row" style="gap:8px;flex-wrap:nowrap;font-weight:400"><input type="checkbox" checked=${locs.includes(i.id)} disabled=${!i.enable&&!locs.includes(i.id)} onChange=${()=>flip(i.id)}/>
      <span>${inbTitle(i,nodes)} · ${i.port}${i.nodeId?' · '+nodeLabel(nodes,i.nodeId):' · '+t('thisServer')}${!i.enable?' ('+t('offTag')+')':''}</span></label>`)}</div>
    <div class="sub" style="margin-top:6px">${locs.length>1?t('pLocsMany').replace('{n}',locs.length):locs.length?t('pLocsOne'):t('pLocsHint')}</div><//>`;
}
function PlansPage(){
  const [L,setL]=useState(null),[edit,setEdit]=useState(null);
  const load=()=>api('plans').then(x=>setL(x||[])).catch(()=>{});
  useEffect(()=>{load()},[]);
  if(!L)return html`<div class="sub">…</div>`;
  const run=async f=>{try{await f();load()}catch{}};
  const del=async p=>{if(await confirmBox(t('delPlanQ')))run(()=>api('plans/'+p.id,'DELETE'))};
  return html`<div class="card"><div class="row" style="margin-bottom:12px"><button class="btn pri" onClick=${()=>setEdit({})}>+ ${t('planNew')}</button></div>
  ${L.length?html`<div class="scroll"><table class="tbl"><thead><tr><th>${t('enabled')}</th><th>${t('colName')}</th><th>${t('colGb')}</th><th>${t('colDays')}</th><th>${t('colPrice')}</th><th>${t('pLocsCol')}</th><th></th></tr></thead><tbody>
    ${L.map(p=>html`<tr key=${p.id}><td><${Switch} on=${p.active} onClick=${()=>run(()=>api('plans/'+p.id,'PUT',{...p,active:!p.active}))}/></td>
      <td>${p.name}</td><td>${p.totalGb||'∞'}</td><td>${p.days||'∞'}</td><td>${money(p.price)}</td><td>${(p.inboundIds||[]).length||t('pLocsDefault')}</td>
      <td><div class="row" style="flex-wrap:nowrap"><button class="btn" onClick=${()=>setEdit(p)}>${t('edit')}</button><button class="btn bad ghost" onClick=${()=>del(p)}>${t('del')}</button></div></td></tr>`)}</tbody></table></div>`
   :html`<div style="text-align:center;padding:26px"><div style="font-size:16px;font-weight:600">${t('noPlans')}</div><div class="sub" style="margin-top:6px">${t('noPlansD')}</div></div>`}</div>
  ${edit&&html`<${PlanModal} p=${edit} onClose=${()=>setEdit(null)} onSaved=${()=>{setEdit(null);load()}}/>`}`;
}

// ---------- Orders ----------
function OrdersPage(){
  const [L,setL]=useState(null);
  const load=()=>api('orders','GET',null,true).then(x=>setL(x||[])).catch(()=>{});
  useEffect(()=>{load();const i=setInterval(load,10000);return()=>clearInterval(i)},[]);
  if(!L)return html`<div class="sub">…</div>`;
  const act=async(o,a)=>{if(!await confirmBox(t(a==='approve'?'approveQ':'rejectQ')))return;try{await api('orders/'+o.id+'/'+a,'POST');toast(t('saved'),'ok');load()}catch{}};
  return html`<div class="card">${L.length?html`<div class="scroll"><table class="tbl"><thead><tr><th>#</th><th>${t('oUser')}</th><th>${t('oPlan')}</th><th>${t('oAmount')}</th><th>${t('oKind')}</th><th>${t('oStatus')}</th><th>${t('oTime')}</th><th></th></tr></thead><tbody>
    ${L.map(o=>html`<tr key=${o.id}><td>${o.id}</td><td><bdi class="ltr">${o.tgUsername?'@'+o.tgUsername+' ':''}${o.tgUserId}</bdi></td><td>${o.planName}</td><td>${money(o.amount)}</td>
      <td>${o.clientId&&o.status!=='delivered'?t('oRenew'):t('oNew')}</td>
      <td><span class=${'tag'+(o.status==='delivered'?' ok':o.status==='review'?' warnt':o.status==='rejected'?' bad':'')}>${t('st_'+o.status)===('st_'+o.status)?o.status:t('st_'+o.status)}</span></td>
      <td style="white-space:nowrap"><bdi>${fmtDT(o.createdAt)}</bdi></td>
      <td>${(o.status==='review'||o.status==='pending')&&html`<div class="row" style="flex-wrap:nowrap"><button class="btn pri" onClick=${()=>act(o,'approve')}>${t('approve')}</button><button class="btn bad" onClick=${()=>act(o,'reject')}>${t('reject')}</button></div>`}</td></tr>`)}</tbody></table></div>`
    :html`<div style="text-align:center;padding:26px;font-weight:600">${t('noOrders')}</div>`}</div>`;
}

Object.assign(D.fa,{login2fa:'کد ورود دومرحله‌ای',login2faHint:'کد ۶ رقمی اپ احراز هویت، یا یکی از کدهای بازیابی.',login2faBad:'کد اشتباه است یا قبلاً استفاده شده',secTitle:'امنیت',secIntro:'جلوی لو رفتن سرور و ورود غیرمجاز رو میگیره. هر بخش جدا ذخیره میشه و همون لحظه اثر می‌کنه (به‌جز آدرس شنود).',secOk:'همه‌چیز سر جاشه',secFix:'مورد برای رسیدگی',sec2fa:'ورود دومرحله‌ای (2FA)',sec2faHint:'بعد از رمز، یک کد ۶ رقمی از اپ احراز هویت (Google Authenticator، Aegis، 2FAS و مشابه) لازمه. فقط برای مدیر اصلیه؛ اعضای تیم با رمز خودشون وارد میشن.',secOn:'روشن',secOff:'خاموش',sec2faStart:'روشن کردن',sec2faScan:'این QR رو با اپ احراز هویت اسکن کن. اگه نمیشه، این کلید رو دستی وارد کن:',sec2faCode:'کد ۶ رقمیِ اپ',sec2faConfirm:'تأیید و روشن کردن',sec2faCancel:'انصراف',secBadCode:'کد اشتباه است. ساعت گوشی رو چک کن و کد بعدی رو بزن.',secBadPass:'رمز عبور اشتباه است',secRecTitle:'کدهای بازیابی',secRecHint:'این ۸ کد فقط همین یک بار نشون داده میشن. هرکدوم یک بار جای کد اپ کار می‌کنه. جای امنی ذخیره‌شون کن. اگه گوشی رو گم کنی و اینا رو نداشته باشی، فقط از SSH می‌تونی 2FA رو خاموش کنی.',secRecCopy:'کپی همه',secRecCopied:'کپی شد',secRecDone:'ذخیره‌شون کردم',secRecLeft:'کد بازیابی باقی‌مانده',sec2faOffTitle:'خاموش کردن 2FA',sec2faOffHint:'رمز عبور و یک کد (اپ یا بازیابی) لازمه؛ فقط با نشست باز، 2FA خاموش نمیشه.',sec2faOffBtn:'خاموش کن',secAccess:'دسترسی به پورت پنل',secAllow:'IPهای مجاز',secAllowHint:'هر خط یک IP یا بازه (مثل 203.0.113.5 یا 203.0.113.0/24). خالی یعنی همه. بقیه حتی گواهی پنل رو هم نمی‌بینن: اتصالشون قبل از TLS بسته میشه. خود سرور (127.0.0.1) و نودهای ثبت‌شده همیشه مجازن.',secMyIP:'IP تو',secAddMine:'اضافه‌کردن IP من',secMineOut:'IP تو توی لیست نیست؛ بدون اون ذخیره نمیشه.',secNodesAuto:'نودهایی که خودکار مجازن',secNodeNote:'اگه IP خروجی یک نود با آدرس ثبت‌شده‌اش فرق داره، اون رو دستی اضافه کن.',secBind:'آدرس شنود پنل',secBindHint:'خالی یعنی همه‌ی آدرس‌ها. 127.0.0.1 یعنی فقط از خود سرور (تونل SSH یا ریورس‌پروکسی). اشتراک و مینی‌اپ دست نمی‌خورن. تغییرش ری‌استارت پنل می‌خواد و با 127.0.0.1 نودها هم به پنل نمی‌رسن.',secBindLoop:'می‌دونم با 127.0.0.1 فقط از تونل SSH به پنل می‌رسم',secApply:'اعمال',secSaved:'ذخیره شد',secFirewall:'مطمئن‌ترین راه، بستن پورت پنل در فایروال سرور ابری (Security Group) برای همه به‌جز IP خودته. این بخش لایه‌ی دومه، نه جایگزین اون.',secSeen:'در ۲۴ ساعت گذشته به پورت پنل رسیدن',secStrangers:'IP ناشناس',secBlocked:'IP ردشده',secDomains:'دامنه‌ها',secDomainTip:'پیشنهاد: دامنه‌ی اشتراک رو جدا بگیر و پشت Cloudflare (ابر نارنجی) بذار؛ پورت‌های ۲۰۸۳ و ۲۰۵۳ و ۸۴۴۳ رو پروکسی می‌کنه. دامنه‌ی پنل رو بدون پروکسی نگه دار یا اصلاً دامنه نده و پنل رو فقط با IP مجاز باز کن. اون‌وقت هیچ چیزِ دیدنیِ مشتری به دامنه یا IP پنل وصل نیست.',subDomain:'دامنه‌ی اشتراک (برای مشتری‌ها)',subDomainHint:'لینک اشتراک، لینک مستقیم، QR و مینی‌اپ با این دامنه ساخته میشن. خالی یعنی همون دامنه‌ی پنل.',subCert:'گواهی دامنه‌ی اشتراک (cert)',subKey:'کلید دامنه‌ی اشتراک (key)',subCertHint:'گواهی بگیر: azad ssl --domain دامنه --sub . اینباندهای TLS هم از همین گواهی استفاده می‌کنن.',secBlockIr:'بلاک مقصد ایران روی سرور',secBlockIrHint:'اتصال به آدرس‌های ایران، دامنه‌های .ir و سایت‌های ایرانی معروف (مثل digikala.com و aparat.com) از این سرور خارجی خارج نمیشه و روی نودها هم اعمال میشه. اپی که خودش مسیر ایران رو مستقیم می‌فرسته (Happ و INCY با پروفایل مسیریابی) اصلاً اینجا نمیاره. بقیه‌ی کاربرها سایت‌های ایرانی رو باز نمی‌کنن. فهرست سایت‌ها کامل نیست. با ذخیره، Xray ری‌استارت میشه.',ck_panel_exposed:'پورت پنل از اینترنت باز دیده شده: {n} IP ناشناس بهش وصل شدن و گواهی دامنه‌ی پنل رو دیدن. IP سرور به دامنه‌ی پنل گره می‌خوره.',ck_panel_open:'پورت پنل برای همه بازه. هنوز IP ناشناسی ندیده، ولی مسئله‌ی زمانه. IP مجاز یا آدرس شنود بذار.',ck_allow_works:'لیست IP مجاز کار می‌کنه: {n} IP غریبه در ۲۴ ساعت گذشته ردشد.',ck_no_2fa:'ورود دومرحله‌ای خاموشه.',ck_panel_http:'پنل بدون HTTPS بالا اومده و رمزت بدون رمزنگاری رد میشه.',ck_shared_domain:'دامنه‌ی پنل همون دامنه‌ی اشتراکه و هر مشتری اون رو می‌بینه. دامنه‌ی اشتراک جدا بذار.',ck_sub_cert:'دامنه‌ی اشتراک جدا هست ولی گواهی جدا نداره؛ با گواهی پنل بالا میاد و اپ‌ها خطای گواهی میدن.'});
Object.assign(D.en,{login2fa:'Two-factor code',login2faHint:'The 6-digit code from your authenticator app, or one of your recovery codes.',login2faBad:'Wrong code, or it was already used',secTitle:'Security',secIntro:'Keeps the server from being found and strangers from logging in. Each part saves on its own and takes effect at once (except the listen address).',secOk:'Everything is in place',secFix:'item(s) to look at',sec2fa:'Two-factor login (2FA)',sec2faHint:'After the password, a 6-digit code from an authenticator app (Google Authenticator, Aegis, 2FAS and the like) is needed. It is for the owner only; team members sign in with their own password.',secOn:'On',secOff:'Off',sec2faStart:'Turn on',sec2faScan:'Scan this QR code with your authenticator app. If you cannot, type this key in by hand:',sec2faCode:'6-digit code from the app',sec2faConfirm:'Confirm and turn on',sec2faCancel:'Cancel',secBadCode:'Wrong code. Check your phone clock and try the next code.',secBadPass:'Wrong password',secRecTitle:'Recovery codes',secRecHint:'These 8 codes are shown only this once. Each works once in place of the app code. Keep them somewhere safe. If you lose your phone and do not have them, 2FA can only be turned off over SSH.',secRecCopy:'Copy all',secRecCopied:'Copied',secRecDone:'I saved them',secRecLeft:'recovery codes left',sec2faOffTitle:'Turn 2FA off',sec2faOffHint:'Needs the password and one code (app or recovery); an open session alone cannot turn it off.',sec2faOffBtn:'Turn off',secAccess:'Access to the panel port',secAllow:'Allowed IPs',secAllowHint:'One IP or range per line (like 203.0.113.5 or 203.0.113.0/24). Empty means everyone. Anyone else does not even see the panel certificate: their connection is closed before TLS. The server itself (127.0.0.1) and registered nodes are always allowed.',secMyIP:'Your IP',secAddMine:'Add my IP',secMineOut:'Your IP is not in the list; it cannot be saved without it.',secNodesAuto:'Nodes allowed automatically',secNodeNote:'If a node connects from a different address than the one registered, add that one by hand.',secBind:'Panel listen address',secBindHint:'Empty means all addresses. 127.0.0.1 means this machine only (SSH tunnel or a reverse proxy). Subscriptions and the mini app are not affected. Changing it needs a panel restart, and with 127.0.0.1 nodes cannot reach the panel either.',secBindLoop:'I know that with 127.0.0.1 I can reach the panel only through an SSH tunnel',secApply:'Apply',secSaved:'Saved',secFirewall:'The surest way is to close the panel port in the cloud firewall (Security Group) for everyone except your own IP. This part is the second layer, not a replacement.',secSeen:'reached the panel port in the last 24 hours',secStrangers:'unknown IPs',secBlocked:'IPs turned away',secDomains:'Domains',secDomainTip:'Suggestion: get a separate domain for subscriptions and put it behind Cloudflare (orange cloud); it proxies ports 2083, 2053 and 8443. Keep the panel domain unproxied, or give the panel no domain at all and open it only from allowed IPs. Then nothing a customer can see leads to the panel domain or its IP.',subDomain:'Subscription domain (for customers)',subDomainHint:'Subscription links, direct links, QR codes and the mini app are built with this domain. Empty means the panel domain.',subCert:'Subscription certificate (cert)',subKey:'Subscription key (key)',subCertHint:'Get one with: azad ssl --domain your.domain --sub . TLS inbounds use this certificate too.',secBlockIr:'Refuse Iranian destinations on the server',secBlockIrHint:'Connections to Iranian addresses, .ir names and well-known Iranian sites (digikala.com, aparat.com and the like) do not leave this foreign server, on nodes too. An app that sends Iranian traffic direct itself (Happ, INCY with the routing profile) never brings it here. Other users cannot open Iranian sites. The list of sites is not complete. Saving restarts Xray.',ck_panel_exposed:'The panel port is open to the Internet: {n} unknown IPs connected and saw the panel certificate. The IP of this server can be tied to the panel domain.',ck_panel_open:'The panel port is open to everyone. No unknown IP has been seen yet, but it is a matter of time. Set allowed IPs or a listen address.',ck_allow_works:'The allowlist works: {n} stranger IPs were turned away in the last 24 hours.',ck_no_2fa:'Two-factor login is off.',ck_panel_http:'The panel runs without HTTPS, so your password travels unencrypted.',ck_shared_domain:'The panel domain is the subscription domain, and every customer sees it. Set a separate subscription domain.',ck_sub_cert:'The subscription domain is separate but has no certificate of its own; it starts with the panel certificate and apps will show a certificate error.'});

// ---------- Security (owner) ----------
const secTone=l=>l==='bad'?'bad':l==='ok'?'ok':'warnt';
const secText=c=>t('ck_'+c.id).replace('{n}',c.n||0);
const splitIPs=v=>(v||'').split(/[\s,;]+/).filter(Boolean);
function SecBanner(){
  const [S,setS]=useState(null);
  useEffect(()=>{api('security','GET',null,true).then(setS).catch(()=>{})},[]);
  if(!S||S.level==='ok')return null;
  const L=S.checks.filter(c=>c.level!=='ok');
  return html`<a href="#/set" onClick=${()=>{SETTAB.v='sec'}} class="card" id="sec-banner" style=${'display:block;margin-bottom:12px;text-decoration:none;color:inherit;border-color:var(--'+(S.level==='bad'?'bad':'warn')+')'}>
    <div class="row" style="justify-content:space-between"><b>${t('secTitle')}</b><span class=${'tag '+secTone(S.level)}>${L.length} ${t('secFix')}</span></div>
    ${L.map(c=>html`<div key=${c.id} class="sub" style="margin-top:4px">${secText(c)}</div>`)}</a>`;
}
function SecurityCard(){
  const [S,setS]=useState(null),[busy,setBusy]=useState(false),[su,setSu]=useState(null),[code,setCode]=useState(''),[rec,setRec]=useState(null),
    [dpw,setDpw]=useState(''),[dcode,setDcode]=useState(''),[allow,setAllow]=useState(''),[bind,setBind]=useState(''),[loopOk,setLoopOk]=useState(false);
  const load=()=>api('security','GET',null,true).then(x=>{setS(x);setAllow(splitIPs(x.access.allow).join('\n'));setBind(x.access.bind||'')}).catch(()=>{});
  useEffect(()=>{load()},[]);
  if(!S)return null;
  const A=S.access,loop=bind.trim()==='127.0.0.1'||bind.trim()==='::1';
  const start=async()=>{setBusy(true);try{setSu(await api('security/2fa/setup','POST',{}));setCode('')}catch{}setBusy(false)};
  const confirm=async()=>{setBusy(true);try{const r=await api('security/2fa/enable','POST',{code},true);setRec(r.recovery);setSu(null);setCode('');load()}
    catch(e){toast(e.status===429?t('loginMany'):e.status===400?t('secBadCode'):(e.message||t('net')))}setBusy(false)};
  const disable=async()=>{setBusy(true);try{await api('security/2fa/disable','POST',{password:dpw,code:dcode},true);setDpw('');setDcode('');toast(t('secSaved'),'ok');load()}
    catch(e){const d=e.data||{};toast(e.status===429?t('loginMany'):d.need2fa?t('secBadCode'):e.status===403?t('secBadPass'):(e.message||t('net')))}setBusy(false)};
  const copyRec=async()=>{try{await navigator.clipboard.writeText(rec.join('\n'));toast(t('secRecCopied'),'ok')}catch{}};
  const endOthers=async()=>{setBusy(true);try{await api('sessions/end-others','POST',{});toast(t('secSessDone'),'ok');load()}catch{}setBusy(false)};
  const addMine=()=>{const l=splitIPs(allow);if(!l.includes(A.myIP))l.push(A.myIP);setAllow(l.join('\n'))};
  const saveAccess=async()=>{
    const b={allow:splitIPs(allow).join(', ')};
    if(bind.trim()!==(A.bind||'')){b.bind=bind.trim();if(loop)b.confirmLoopback=loopOk}
    setBusy(true);
    try{const r=await api('security/access','POST',b,true);toast(t('secSaved'),'ok');load();
      if(r.restartRequired&&await confirmBox(t('restartNeed'))){try{await api('panel/restart','POST',null,true)}catch{}toast(t('restarting'),'ok');setTimeout(()=>location.reload(),3500)}}
    catch(e){toast(e.status===400&&/own address/.test(e.message||'')?t('secMineOut'):(e.message||t('net')))}
    setBusy(false)};
  const sec=(id,children)=>html`<div id=${id} style="border-top:1px solid var(--bd);margin-top:12px;padding-top:12px">${children}</div>`;
  return html`<div class="card" id="security-card" style="margin-bottom:12px">
    <div class="row" style="justify-content:space-between"><div class="k">${t('secTitle')}</div>
      <span class=${'tag '+secTone(S.level)}>${S.level==='ok'?t('secOk'):S.checks.filter(c=>c.level!=='ok').length+' '+t('secFix')}</span></div>
    <div class="sub" style="margin:4px 0 8px">${t('secIntro')}</div>
    ${S.checks.map(c=>html`<div key=${c.id} class="row" style="flex-wrap:nowrap;align-items:flex-start;margin:4px 0"><span class=${'tag '+secTone(c.level)}>●</span><span class="sub">${secText(c)}</span></div>`)}
    ${sec('sec-2fa',html`<div class="row" style="justify-content:space-between"><b>${t('sec2fa')}</b><span class=${'tag '+(S.twoFA.on?'ok':'warnt')}>${S.twoFA.on?t('secOn'):t('secOff')}</span></div>
      <div class="sub" style="margin:4px 0 8px">${t('sec2faHint')}</div>
      ${rec&&html`<div class="card warn" id="sec-rec" style="margin-bottom:8px"><b>${t('secRecTitle')}</b><div class="sub" style="margin:4px 0">${t('secRecHint')}</div>
        <div class="ltr" style="display:grid;grid-template-columns:1fr 1fr;gap:4px 16px;font-family:ui-monospace,Menlo,Consolas,monospace;margin:8px 0">${rec.map(c=>html`<span key=${c}>${c}</span>`)}</div>
        <div class="row"><button class="btn" onClick=${copyRec}>${t('secRecCopy')}</button><button class="btn pri" id="sec-rec-done" onClick=${()=>setRec(null)}>${t('secRecDone')}</button></div></div>`}
      ${!S.twoFA.on&&!su&&html`<button class="btn pri" id="sec-2fa-start" disabled=${busy} onClick=${start}>${t('sec2faStart')}</button>`}
      ${su&&html`<div id="sec-setup"><div class="sub">${t('sec2faScan')}</div>
        <div class="row" style="align-items:center;margin:8px 0"><img src=${su.qr} alt="" width="168" height="168" style="background:#fff;border-radius:8px;padding:6px"/>
          <bdi class="ltr" id="sec-secret" style="font-family:ui-monospace,Menlo,Consolas,monospace;word-break:break-all">${su.secret}</bdi></div>
        <label>${t('sec2faCode')}</label><input class="ltr" id="sec-code" value=${code} autocomplete="off" inputmode="numeric" onInput=${e=>setCode(e.target.value)} onKeyDown=${e=>e.key==='Enter'&&confirm()}/>
        <div class="row" style="margin-top:8px"><button class="btn pri" id="sec-2fa-confirm" disabled=${busy||!code.trim()} onClick=${confirm}>${t('sec2faConfirm')}</button><button class="btn" onClick=${()=>setSu(null)}>${t('sec2faCancel')}</button></div></div>`}
      ${S.twoFA.on&&html`<div><div class="sub">${S.twoFA.recoveryLeft} ${t('secRecLeft')}</div>
        <div style="margin-top:10px"><b>${t('sec2faOffTitle')}</b><div class="sub" style="margin:2px 0 6px">${t('sec2faOffHint')}</div>
        <div class="fgrid"><div><label>${t('pass')}</label><input type="password" id="sec-dpw" value=${dpw} autocomplete="current-password" onInput=${e=>setDpw(e.target.value)}/></div>
          <div><label>${t('login2fa')}</label><input class="ltr" id="sec-dcode" value=${dcode} autocomplete="off" onInput=${e=>setDcode(e.target.value)}/></div></div>
        <button class="btn" id="sec-2fa-off" style="margin-top:8px" disabled=${busy||!dpw||!dcode.trim()} onClick=${disable}>${t('sec2faOffBtn')}</button></div></div>`}`)}
    ${sec('sec-sess',html`<div class="row" style="justify-content:space-between"><b>${t('secSess')}</b><span class="tag">${S.sessions||1}</span></div>
      <div class="sub" style="margin:4px 0 8px">${t('secSessD')}</div>
      <button class="btn" id="sec-sess-end" disabled=${busy||(S.sessions||1)<2} onClick=${endOthers}>${t('secSessEnd')}</button>`)}
    ${sec('sec-access',html`<b>${t('secAccess')}</b>
      <div class="row" style="margin:6px 0"><span class="tag ok">${S.exposure.strangers} ${t('secStrangers')}</span><span class="tag">${S.exposure.blocked} ${t('secBlocked')}</span><span class="sub">${t('secSeen')}</span></div>
      <label>${t('secAllow')}</label><textarea class="ltr" id="sec-allow" dir="ltr" rows="4" value=${allow} onInput=${e=>setAllow(e.target.value)}></textarea>
      <div class="sub" style="margin:3px 0">${t('secAllowHint')}</div>
      <div class="row" style="margin:6px 0"><span class="sub">${t('secMyIP')}: <bdi class="ltr" id="sec-myip">${A.myIP}</bdi></span><button class="btn" id="sec-addmine" onClick=${addMine}>${t('secAddMine')}</button></div>
      ${A.nodeIPs&&A.nodeIPs.length>0&&html`<div class="sub">${t('secNodesAuto')}: <bdi class="ltr">${A.nodeIPs.join(', ')}</bdi><br/>${t('secNodeNote')}</div>`}
      <div style="margin-top:10px"><label>${t('secBind')}</label><input class="ltr" id="sec-bind" value=${bind} autocomplete="off" placeholder="127.0.0.1" onInput=${e=>{setBind(e.target.value);setLoopOk(false)}}/></div>
      <div class="sub" style="margin:3px 0">${t('secBindHint')}</div>
      ${loop&&html`<div class="row" style="margin:6px 0"><${Switch} on=${loopOk} onClick=${()=>setLoopOk(!loopOk)}/><span class="warn" id="sec-loopok">${t('secBindLoop')}</span></div>`}
      <button class="btn pri" id="sec-access-save" style="margin-top:6px" disabled=${busy||(loop&&bind.trim()!==(A.bind||'')&&!loopOk)} onClick=${saveAccess}>${t('secApply')}</button>
      <div class="sub warn" style="margin-top:8px">${t('secFirewall')}</div>`)}
  </div>`;
}

Object.assign(D.fa,{setTabGen:'پنل و اشتراک',setTabSec:'امنیت',setTabLim:'محدودیت و مسیریابی',setTabBot:'ربات و اعلان',setAdminT:'پنل مدیریت',setAdminD:'ورود و آدرس خود پنل؛ فقط خودت و تیمت استفاده می‌کنید. مشتری‌ها این آدرس رو نمی‌بینن.',setSubT:'اشتراک (مشتری‌ها)',setSubD:'هر چیزی که مشتری می‌بینه: لینک اشتراک، QR، مینی‌اپ و اینباندهای TLS.',setNeedSave:'بعد از تغییر، پایین صفحه «ذخیره» رو بزن.'});
Object.assign(D.en,{setTabGen:'Panel and subscription',setTabSec:'Security',setTabLim:'Limits and routing',setTabBot:'Bot and notifications',setAdminT:'Admin panel',setAdminD:'Sign-in and address of the panel itself; only you and your team use it. Customers never see this address.',setSubT:'Subscription (customers)',setSubD:'Everything a customer sees: subscription links, QR codes, the mini app and TLS inbounds.',setNeedSave:'After changing it, press Save at the bottom of the page.'});
Object.assign(D.fa,{sudoT:'تأیید هویت',sudoD:'این کار حساسه. رمز ورودت رو دوباره بزن؛ تا ۱۰ دقیقه دیگه پرسیده نمیشه.',sudoNo:'انجام نشد: هویت تأیید نشد',
 secretSet:'ذخیره شده. برای عوض کردن، مقدار جدید رو بنویس.',secretDel:'حذف',secretDelOn:'با ذخیره حذف میشه',secretUndo:'منصرف شدم',
 bkT:'بکاپ',bkD:'فایل بکاپ همه‌ی مشتری‌ها و کلیدها رو داره، پس همیشه با رمز قفل میشه. رمز رو جایی نگه دار؛ بدون اون فایل باز نمیشه.',bkPass:'رمز این فایل (حداقل ۱۰ کاراکتر)',bkBad:'رمز بکاپ باید حداقل ۱۰ کاراکتر باشه',bkDone:'بکاپ دانلود شد',
 bkBotPass:'رمز بکاپ تلگرام (حداقل ۱۰ کاراکتر)',bkBotNeed:'تا رمز نذاری، بکاپی به تلگرام فرستاده نمیشه.',
 appAdmin:'بخش مدیریت داخل مینی‌اپ',appAdminD:'ورود مدیر با امضای خود تلگرام چک میشه. اگه از گوشی مدیریت نمی‌کنی، خاموشش کن.',
 secSess:'نشست‌های باز',secSessD:'مرورگرهایی که الان با حساب مدیر اصلی وارد هستن.',secSessEnd:'خروج از بقیه‌ی دستگاه‌ها',secSessDone:'بقیه‌ی دستگاه‌ها خارج شدن',ck_backup_pass:'بکاپ تلگرام روشنه ولی رمز نداره، پس چیزی فرستاده نمیشه. از تب «ربات و اعلان» یک رمز بذار.'});
Object.assign(D.en,{sudoT:'Confirm it is you',sudoD:'This is a sensitive change. Type your password again; you will not be asked for the next 10 minutes.',sudoNo:'Not done: identity was not confirmed',
 secretSet:'Saved. Type a new value to replace it.',secretDel:'Remove',secretDelOn:'Will be removed when you save',secretUndo:'Undo',
 bkT:'Backup',bkD:'A backup holds every customer and key, so it is always locked with a password. Keep the password somewhere safe; the file cannot be opened without it.',bkPass:'Password for this file (at least 10 characters)',bkBad:'The backup password needs at least 10 characters',bkDone:'Backup downloaded',
 bkBotPass:'Password for the Telegram backup (at least 10 characters)',bkBotNeed:'No backup is sent to Telegram until a password is set.',
 appAdmin:'Admin section inside the mini app',appAdminD:'An admin is recognised by Telegram\'s own signature. Switch it off if you do not manage from your phone.',
 secSess:'Open sessions',secSessD:'Browsers signed in to the owner account right now.',secSessEnd:'Sign out other devices',secSessDone:'Other devices were signed out',ck_backup_pass:'The Telegram backup is on but has no password, so nothing is sent. Set one in the "Bot and notifications" tab.'});
// A saved secret is never sent to the page: the field only says that there is one.
function Secret({s,set,k,label}){
  const has=s[k+'_set']==='1',del=s[k+'_clear']==='1';
  return html`<div><label>${label}</label><input class="ltr" type="password" id=${'f-'+k} value=${s[k]||''} disabled=${del} autocomplete="new-password" onInput=${e=>set(k,e.target.value)}/>
    ${has&&html`<div class="row" style="margin-top:3px"><span class=${'sub'+(del?' warn':'')}>${t(del?'secretDelOn':'secretSet')}</span><button class="btn" id=${'del-'+k} onClick=${()=>set(k+'_clear',del?'':'1')}>${t(del?'secretUndo':'secretDel')}</button></div>`}</div>`;
}
function BackupCard(){
  const [p,setP]=useState(''),[busy,setBusy]=useState(false);
  const go=async()=>{if(p.length<10){toast(t('bkBad'));return}setBusy(true);
    const ask=()=>fetch('api/backup',{method:'POST',credentials:'same-origin',headers:{'Content-Type':'application/json','X-Requested-With':'azad'},body:JSON.stringify({pass:p})});
    try{let r=await ask();
      if(r.status===403){const j=await r.json().catch(()=>({}));if(j.needSudo){if(!await askSudo(!!j.need2fa)){toast(t('sudoNo'));setBusy(false);return}r=await ask()}}
      if(!r.ok){const j=await r.json().catch(()=>({}));toast(j.error||String(r.status));setBusy(false);return}
      const u=URL.createObjectURL(await r.blob()),a=document.createElement('a');
      a.href=u;a.download=((r.headers.get('Content-Disposition')||'').match(/filename="([^"]+)"/)||[])[1]||'azad-backup.azb';
      document.body.appendChild(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(u),60000);setP('');toast(t('bkDone'),'ok')}
    catch{toast(t('net'))}setBusy(false)};
  return html`<div class="card" id="backup-card" style="margin-top:12px"><div class="k" style="margin-bottom:6px">${t('bkT')}</div><div class="sub" style="margin-bottom:8px">${t('bkD')}</div>
    <label>${t('bkPass')}</label><input type="password" class="ltr" id="bk-pass" value=${p} autocomplete="new-password" onInput=${e=>setP(e.target.value)}/>
    <button class="btn" id="bk-go" style="margin-top:8px" disabled=${busy} onClick=${go}>⬇ ${t('backupDl')}</button></div>`;
}
Object.assign(D.fa,{sTrial:'اکانت تست رایگان',trialOn:'دکمهٔ «اکانت تست» در ربات',trialMB:'حجم (مگابایت)',trialHours:'مدت (ساعت)',trialDaily:'حداکثر در ۲۴ ساعت',trialHint:'هر حساب تلگرام فقط یک بار، روی اینباند پیش‌فرض و برای یک دستگاه. کسی که قبلاً خرید کرده تست نمی‌گیرد. تستِ تمام‌شده بعد از ۳ روز خودکار پاک می‌شود. اگر حجم یا تاریخش را عوض کنی، سرویس معمولی می‌شود.',sTut:'آموزش نصب (در ربات)',tutHint:'خالی = متن پیش‌فرض. متن ساده، بدون HTML.',tutAndroid:'اندروید',tutIos:'آیفون',tutWindows:'ویندوز',tutOther:'برنامه‌های دیگر',tutOwn:'متن خودت',tutEdit:'ویرایش متن پیش‌فرض',tutReset:'برگشت به پیش‌فرض',trialTag:'تست'});
Object.assign(D.en,{sTrial:'Free test account',trialOn:'Show the “test account” button in the bot',trialMB:'Traffic (MB)',trialHours:'Duration (hours)',trialDaily:'At most per 24 hours',trialHint:'Once per Telegram account, on the default inbound, for one device. Existing customers cannot take one. An ended test account is removed after 3 days. Changing its volume or end date makes it an ordinary service.',sTut:'Installation guides (in the bot)',tutHint:'Empty = built-in text. Plain text, no HTML.',tutAndroid:'Android',tutIos:'iPhone',tutWindows:'Windows',tutOther:'Other apps',tutOwn:'your text',tutEdit:'Edit the built-in text',tutReset:'Back to built-in',trialTag:'test'});
// ---------- Settings ----------
const SKEYS=['username','web_port','sub_port','sub_port_also','sub_path','web_base','server_domain','sub_domain','sub_cert_file','sub_key_file','block_ir','cert_file','key_file','bot_enabled','bot_token','bot_admin_ids','default_inbound_id','backup_to_bot','bot_card_info','support_text','default_ip_limit','notify_expiry','notify_quota','notify_blocked','notify_admin','notify_changes','notify_audit','tg_app_enabled','tg_app_admin','backup_pass','bot_token_clear','backup_pass_clear','trusted_proxies','routing_on','routing_ir','routing_ads','routing_malware','routing_direct','routing_proxy','routing_block','routing_geoip','routing_geosite','routing_dns','trial_enabled','trial_mb','trial_hours','trial_daily','tut_android','tut_ios','tut_windows','tut_other','tut_hiddify_android','tut_hiddify_ios','tut_hiddify_windows'];
function BotTest({r}){
  const why={notStarted:'tNotStarted',blocked:'tBlocked',deactivated:'tDead',token:'tBadTok',network:'tNet'};
  const top=r.tokenCode==='noToken'?t('tNoTok'):r.tokenCode?t(why[r.tokenCode]||'tOther')+(why[r.tokenCode]?'':' '+(r.tokenError||'')):null;
  if(top)return html`<div class="card warn" style="margin-bottom:8px">${top}</div>`;
  const none=!(r.admins||[]).length&&!(r.pending||[]).length;
  return html`<div class="card" style="margin-bottom:8px;display:grid;gap:6px">
    <div>${t('tBot')}: <b class="ltr">@${r.bot}</b></div>
    ${none&&html`<div class="warn">${t('tNoAdm')}</div>`}
    ${(r.admins||[]).map(a=>html`<div key=${a.id}><span class=${'tag '+(a.ok?'ok':'bad')}>${a.id}</span> ${a.ok?t('tOk'):html`${t(why[a.code]||'tOther')}${why[a.code]?'':html` <span class="ltr">${a.error}</span>`}`}</div>`)}
    ${(r.pending||[]).map(n=>html`<div key=${n}><span class="tag bad ltr">@${n}</span> ${t('tPending')}</div>`)}</div>`;
}
// which inbound test accounts and plans without locations are made on, picked by name
function DefInbound({value,onChange}){
  const [l,setL]=useState(null),[nodes,setNodes]=useState([]);
  useEffect(()=>{api('inbounds').then(x=>setL(x||[])).catch(()=>{});api('nodes/brief','GET',null,true).then(x=>setNodes(x||[])).catch(()=>{})},[]);
  const cur=+value>0&&l&&l.some(i=>String(i.id)===String(value))?String(value):'';
  return html`<div><label>${t('defInbound')}</label><select id="def-inbound" disabled=${!l} value=${cur} onChange=${e=>onChange(e.target.value)}>
    <option value="">${t('defInbAuto')}</option>${(l||[]).map(i=>html`<option key=${i.id} value=${String(i.id)}>${inbName(i,nodes)}${i.enable?'':' ('+t('ndOff')+')'}</option>`)}</select>
    <div class="sub" style="margin-top:3px">${t('defInbHint')}</div></div>`;
}
Object.assign(D.fa,{setTabSub:'اشتراک',setTabLim:'محدودیت‌ها',subInfoT:'اسم کانفیگ‌ها و وضعیت',subInfoD:'چیزی که مشتری توی لیست سرورهای برنامه‌ش می‌بینه. بعد از ذخیره، با آپدیت بعدی اشتراک عوض میشه.',subRemark:'قالب اسم کانفیگ',subRemarkHint:'روی هر مورد بزن تا اضافه بشه. بخش‌ها رو با | جدا کن. اگه خالی باشه، اسم اینباند میاد. حجم و روزِ مانده فقط روی کانفیگ اول میاد.',subPrev:'نمونه',tkINBOUND:'اسم اینباند',tkNODE:'اسم نود',tkFLAG:'پرچم',tkEMAIL:'اسم اکانت',tkTRAFFIC_LEFT:'حجم مانده',tkTRAFFIC_USED:'مصرف‌شده',tkTRAFFIC_TOTAL:'کل حجم',tkDAYS_LEFT:'روز مانده',tkEXPIRE_DATE:'تاریخ پایان',subShowId:'اسم اکانت توی اسم کانفیگ بیاد',subShowIdHint:'پیشنهاد: خاموش. برای خریدارهای بات، اسم اکانت همون یوزرنیم تلگرامه و با هر اسکرین‌شات لو میره.',subInfo:'خط وضعیت بالای لیست',subInfoHint:'اولین مورد لیست، حجم و روزِ مانده رو نشون میده و قابل اتصال نیست. وقتی سرویس تمام بشه، به‌جای لیست خالی، دلیلش دیده میشه.',subTplExp:'متن وقتی زمان تمام شده',subTplDep:'متن وقتی حجم تمام شده',subEncode:'کدگذاری Base64',subEncodeHint:'بیشتر برنامه‌ها همین رو انتظار دارن. فقط اگه برنامه‌ای مشکل داشت خاموشش کن.',subInterval:'فاصله‌ی آپدیت خودکار (ساعت)',subIntervalHint:'۱ تا ۱۶۸. اگه مشتری توی برنامه خودش عدد دیگه‌ای گذاشته باشه، همون مهمه.',subLimOn:'محدود کردن تعداد دریافت اشتراک',subLimHint:'برای هر آی‌پی. اینترنت همراه یک آی‌پی رو بین چند نفر پخش می‌کنه، پس عدد رو خیلی کم نذار.',subRpm:'درخواست در دقیقه',subProfT:'پروفایل',subProfD:'برنامه‌هایی مثل Happ، Hiddify و INCY این‌ها رو کنار اشتراک نشون میدن. بقیه نادیده می‌گیرن.',subTitle:'اسم سرویس',subTitleHint:'حداکثر ۲۵ حرف. تیتر صفحه‌ی اشتراک هم هست.',subSupport:'لینک پشتیبانی',subUrlHint:'https یا یوزرنیم تلگرام، مثل @zagrosnet_support',subPage:'لینک صفحه‌ی سرویس',subPageNone:'هیچ‌کدام',subPageSub:'صفحه‌ی اشتراک خود مشتری',subPageCustom:'آدرس دلخواه',subPageUrl:'آدرس دلخواه',subAnn:'پیام به مشتری',subAnnHint:'حداکثر ۲۰۰ حرف. توی برنامه (اگه پشتیبانی کنه)، صفحه‌ی اشتراک و کارت سرویس بات دیده میشه.',subAnnIran:'متن آماده: سایت‌های ایرانی',subAnnIranText:'سایت‌های ایرانی با این سرویس باز نمیشن و این خطا نیست. برای باز کردنشون VPN رو خاموش کن.',happT:'Happ',happD:'این سه مورد فقط روی برنامه‌ی Happ اثر دارن و Happ بدون Provider ID قبولشون نمی‌کنه. شناسه رو باید از happ-proxy.com بگیری.',happHide:'مخفی کردن تنظیمات سرور از مشتری',happNoLim:'حالت No-Limit (آزمایشی)',tgNameT:'اسم اکانت خریدارهای بات',tgNameOn:'اسم اکانت از یوزرنیم تلگرام ساخته بشه',tgNameSuf:'متن بعد از +',tgNameHint:'خالی یعنی یوزرنیم خود بات. نمونه: ',tgNameNote:'فقط توی پنل دیده میشه. خرید دوم همون نفر عدد می‌گیره و کسی که یوزرنیم نداره اسم تصادفی. اسم اکانت‌های قبلی عوض نمیشه.',evT:'گزارش و هشدار به مدیر',evD:'به تلگرام مدیرهایی میره که بالا وارد کردی.',repEvery:'گزارش دوره‌ای',repOff:'خاموش',repHourly:'هر ساعت',rep12:'هر ۱۲ ساعت',repDaily:'هر روز',repWeekly:'هر هفته (شنبه)',repHour:'ساعت ارسال',repClock:'ساعت الان سرور',repNow:'ارسال گزارش همین الان',repSent:'گزارش فرستاده شد',repNote:'گزارش فقط عدد داره و اسم هیچ مشتری‌ای توش نیست.',evOut:'خروجی WARP',evDown:'قطع شد',evUp:'دوباره وصل شد',evXray:'هسته‌ی Xray',evCrash:'خاموش شد یا بالا نیامد',evNodes:'نودها',evAfter:'بعد از چند دقیقه قطعی',evClients:'کاربرها',evTraffic:'مصرف زیاد در یک روز',evGb:'گیگابایت',evSys:'سرور',evCpu:'پردازنده بالای',evMem:'حافظه بالای',evSec:'امنیت',evLogin:'ورود به پنل (موفق و ناموفق)',evPanel:'پنل',evFault:'خطای بکاپ یا اعمال تنظیمات',sNotify:'پیام به مشتری‌ها'});
Object.assign(D.en,{setTabSub:'Subscription',setTabLim:'Limits',subInfoT:'Config names and status',subInfoD:'What customers see in their app\'s server list. It changes with their next subscription update.',subRemark:'Config name template',subRemarkHint:'Click an item to add it. Separate parts with |. Empty means the inbound name. Traffic and days left appear on the first config only.',subPrev:'Preview',tkINBOUND:'Inbound name',tkNODE:'Node name',tkFLAG:'Flag',tkEMAIL:'Account name',tkTRAFFIC_LEFT:'Traffic left',tkTRAFFIC_USED:'Traffic used',tkTRAFFIC_TOTAL:'Total traffic',tkDAYS_LEFT:'Days left',tkEXPIRE_DATE:'End date',subShowId:'Show the account name in config names',subShowIdHint:'Better left off. For people who bought in the bot the account name is their Telegram username, and every screenshot would show it.',subInfo:'Status line at the top of the list',subInfoHint:'The first entry shows traffic and days left and cannot be connected to. When the service ends, customers see why instead of an empty list.',subTplExp:'Text when the time has run out',subTplDep:'Text when the traffic has run out',subEncode:'Base64 encoding',subEncodeHint:'Most apps expect it. Switch it off only if an app has trouble.',subInterval:'Automatic update every (hours)',subIntervalHint:'1 to 168. A number the customer set in the app wins.',subLimOn:'Limit subscription downloads',subLimHint:'Per IP address. Mobile networks share one address between many people, so do not set it too low.',subRpm:'Requests per minute',subProfT:'Profile',subProfD:'Apps such as Happ, Hiddify and INCY show these next to the subscription. Others ignore them.',subTitle:'Service name',subTitleHint:'At most 25 characters. Also the title of the subscription page.',subSupport:'Support link',subUrlHint:'https, or a Telegram name such as @zagrosnet_support',subPage:'Service page link',subPageNone:'None',subPageSub:'The customer\'s own subscription page',subPageCustom:'Custom address',subPageUrl:'Custom address',subAnn:'Message to customers',subAnnHint:'At most 200 characters. Shown in the app (if it supports it), on the subscription page and in the bot\'s service card.',subAnnIran:'Ready text: Iranian sites',subAnnIranText:'Iranian sites do not open with this service. That is not a fault. Turn the VPN off to open them.',happT:'Happ',happD:'These work in the Happ app only, and Happ refuses them without a Provider ID, which you get from happ-proxy.com.',happHide:'Hide server settings from the customer',happNoLim:'No-Limit mode (beta)',tgNameT:'Account names of bot buyers',tgNameOn:'Name accounts after the Telegram username',tgNameSuf:'Text after +',tgNameHint:'Empty means the bot\'s own username. Example: ',tgNameNote:'Shown in the panel only. A second purchase gets a number, and someone without a username gets a random name. Existing accounts keep their names.',evT:'Reports and alerts to managers',evD:'Sent to the Telegram accounts entered above.',repEvery:'Periodic report',repOff:'Off',repHourly:'Every hour',rep12:'Every 12 hours',repDaily:'Every day',repWeekly:'Every week (Saturday)',repHour:'Send at',repClock:'Server time now',repNow:'Send a report now',repSent:'Report sent',repNote:'The report has numbers only, no customer names.',evOut:'WARP outbound',evDown:'Down',evUp:'Up again',evXray:'Xray core',evCrash:'Stopped or did not start',evNodes:'Nodes',evAfter:'After this many minutes down',evClients:'Users',evTraffic:'High use in one day',evGb:'GB',evSys:'Server',evCpu:'CPU above',evMem:'Memory above',evSec:'Security',evLogin:'Panel logins (successful and failed)',evPanel:'Panel',evFault:'Backup or settings failed',sNotify:'Messages to customers'});
SKEYS.push('sub_encode','sub_remark','sub_show_id','sub_info','sub_tpl_expired','sub_tpl_depleted','sub_interval','sub_limit_on','sub_limit_rpm','sub_title','sub_support_url','sub_page','sub_page_url','sub_announce','happ_provider','happ_hide','happ_nolimit','tg_name_on','tg_name_suffix',
  'report_every','report_hour','ev_xray','ev_node_down','ev_node_up','node_down_min','ev_out_down','ev_out_up','ev_traffic','traffic_gb','ev_cpu','cpu_pct','ev_mem','mem_pct','ev_login');
const TOKENS=['INBOUND','NODE','FLAG','TRAFFIC_LEFT','TRAFFIC_USED','TRAFFIC_TOTAL','DAYS_LEFT','EXPIRE_DATE','EMAIL'];
// the same rule as the server: a part with a token that has nothing to say is left out
function tplPreview(tpl,showId,flag){
  const v={INBOUND:'Germany',NODE:'',FLAG:'🇩🇪',TRAFFIC_LEFT:'41.60GB',TRAFFIC_USED:'8.40GB',TRAFFIC_TOTAL:'50.00GB',DAYS_LEFT:'12',EXPIRE_DATE:'2026-09-01',EMAIL:showId?'reza':''};
  const out=tpl.split('|').map(p=>{let drop=false;const x=p.replace(/\{\{([^{}]*)\}\}/g,(_,k)=>{if(!v[k])drop=true;return v[k]||''});return drop||!x.trim()?null:x}).filter(x=>x!==null).join('|').trim()||'Germany';
  return (!flag||tpl.includes('{{FLAG}}')?'':'🇩🇪 ')+out;
}
const SwRow=({s,set,k,label,hint})=>html`<div style="margin:10px 0"><div class="row"><${Switch} on=${s[k]==='1'} onClick=${()=>set(k,s[k]==='1'?'0':'1')}/><span id=${'l-'+k}>${label}</span></div>${hint&&html`<div class="sub" style="margin-top:3px">${hint}</div>`}</div>`;
function SubStyle({s,set,F}){
  const add=(k,tk)=>set(k,(s[k]||'')+'{{'+tk+'}}');
  const showId=s.sub_show_id==='1';
  const Tpl=(k,label,hint,def,tokens)=>html`<div style="margin:10px 0"><label for=${'tpl-'+k}>${label}</label><input id=${'tpl-'+k} dir="auto" maxlength="200" value=${s[k]||''} placeholder=${def||''} autocomplete="off" onInput=${e=>set(k,e.target.value)}/>
    <div class="row toks">${tokens.map(x=>html`<button type="button" class="btn ghost" key=${x} data-tok=${x} onClick=${()=>add(k,x)}>${t('tk'+x)}</button>`)}</div>
    <div class="sub">${t('subPrev')}: <bdi class="prev">${tplPreview(s[k]||def||'{{INBOUND}}',showId,k==='sub_remark')}</bdi></div>${hint&&html`<div class="sub" style="margin-top:3px">${hint}</div>`}</div>`;
  return html`<div class="card" id="subname-card"><div class="sech">${t('subInfoT')}</div><div class="sub" style="margin-bottom:10px">${t('subInfoD')}</div>
    ${Tpl('sub_remark',t('subRemark'),t('subRemarkHint'),'',TOKENS)}
    <${SwRow} s=${s} set=${set} k="sub_show_id" label=${t('subShowId')} hint=${t('subShowIdHint')}/>
    <${SwRow} s=${s} set=${set} k="sub_info" label=${t('subInfo')} hint=${t('subInfoHint')}/>
    ${s.sub_info==='1'&&html`<div>${Tpl('sub_tpl_expired',t('subTplExp'),'',s.sub_tpl_expired_default,['EXPIRE_DATE'])}${Tpl('sub_tpl_depleted',t('subTplDep'),'',s.sub_tpl_depleted_default,['TRAFFIC_USED','TRAFFIC_TOTAL'])}</div>`}
    <hr class="hr"/>
    <div class="fgrid">${F('sub_interval',t('subInterval'),{type:'number',ltr:1,hint:t('subIntervalHint')})}</div>
    <${SwRow} s=${s} set=${set} k="sub_encode" label=${t('subEncode')} hint=${t('subEncodeHint')}/>
    <${SwRow} s=${s} set=${set} k="sub_limit_on" label=${t('subLimOn')} hint=${t('subLimHint')}/>
    ${s.sub_limit_on==='1'&&html`<div class="fgrid">${F('sub_limit_rpm',t('subRpm'),{type:'number',ltr:1})}</div>`}</div>
  <div class="card" id="subprof-card"><div class="sech">${t('subProfT')}</div><div class="sub" style="margin-bottom:10px">${t('subProfD')}</div>
    <div class="fgrid">${F('sub_title',t('subTitle'),{hint:t('subTitleHint')})}${F('sub_support_url',t('subSupport'),{ltr:1,hint:t('subUrlHint')})}
      <div><label for="sub-page">${t('subPage')}</label><select id="sub-page" value=${s.sub_page||''} onChange=${e=>set('sub_page',e.target.value)}><option value="">${t('subPageNone')}</option><option value="sub">${t('subPageSub')}</option><option value="custom">${t('subPageCustom')}</option></select></div>
      ${s.sub_page==='custom'?F('sub_page_url',t('subPageUrl'),{ltr:1,hint:t('subUrlHint')}):html`<span></span>`}</div>
    <div style="margin-top:8px"><label for="sub-ann">${t('subAnn')}</label><textarea id="sub-ann" dir="auto" rows="3" maxlength="200" value=${s.sub_announce||''} onInput=${e=>set('sub_announce',e.target.value)}></textarea>
      <div class="row" style="margin-top:4px"><button type="button" class="btn" id="ann-iran" onClick=${()=>set('sub_announce',D.fa.subAnnIranText)}>${t('subAnnIran')}</button><span class="sub">${[...(s.sub_announce||'')].length}/200</span></div>
      <div class="sub" style="margin-top:3px">${t('subAnnHint')}</div></div></div>
  <div class="card" id="happ-card"><div class="sech">${t('happT')}</div><div class="sub" style="margin-bottom:10px">${t('happD')}</div>
    <div class="fgrid">${F('happ_provider','Provider ID',{ltr:1})}</div>
    ${s.happ_provider&&html`<div><${SwRow} s=${s} set=${set} k="happ_hide" label=${t('happHide')}/><${SwRow} s=${s} set=${set} k="happ_nolimit" label=${t('happNoLim')}/></div>`}</div>`;
}
function EventCard({s,set,F}){
  const [busy,setBusy]=useState(false);
  const now=async()=>{setBusy(true);try{await api('report/send','POST',{});toast(t('repSent'),'ok')}catch{}setBusy(false)};
  const Box=(title,rows)=>html`<div class="evbox"><div class="evh">${title}</div>${rows}</div>`;
  const Ev=(k,label,num,unit)=>html`<div class="evr"><label class="row"><input type="checkbox" id=${'c-'+k} checked=${s[k]==='1'} onChange=${()=>set(k,s[k]==='1'?'0':'1')}/><span>${label}</span></label>
    ${num&&s[k]==='1'&&html`<div class="row evn"><input type="number" class="ltr" aria-label=${label} id=${'n-'+num} value=${s[num]||''} onInput=${e=>set(num,e.target.value)}/><span class="sub">${unit}</span></div>`}</div>`;
  return html`<div class="card" style="margin-top:12px" id="event-card"><div class="k" style="margin-bottom:6px">${t('evT')}</div><div class="sub" style="margin-bottom:10px">${t('evD')}</div>
    <div class="fgrid"><div><label for="rep-every">${t('repEvery')}</label><select id="rep-every" value=${s.report_every} onChange=${e=>set('report_every',e.target.value)}>${[['off','repOff'],['hourly','repHourly'],['12h','rep12'],['daily','repDaily'],['weekly','repWeekly']].map(([v,l])=>html`<option key=${v} value=${v}>${t(l)}</option>`)}</select></div>
      ${['12h','daily','weekly'].includes(s.report_every)?html`<div><label for="rep-hour">${t('repHour')}</label><select id="rep-hour" value=${String(s.report_hour)} onChange=${e=>set('report_hour',e.target.value)}>${Array.from({length:24},(_,h)=>html`<option key=${h} value=${String(h)}>${String(h).padStart(2,'0')}:00</option>`)}</select>
        <div class="sub" style="margin-top:3px">${t('repClock')}: <bdi class="ltr">${s.server_time||''}</bdi></div></div>`:html`<span></span>`}</div>
    <div class="row" style="margin:6px 0"><button type="button" class="btn" id="rep-now" disabled=${busy} onClick=${now}>${t('repNow')}</button><span class="sub">${t('repNote')}</span></div>
    <div class="evgrid">
      ${Box(t('evOut'),[Ev('ev_out_down',t('evDown')),Ev('ev_out_up',t('evUp'))])}
      ${Box(t('evXray'),Ev('ev_xray',t('evCrash')))}
      ${Box(t('evNodes'),[Ev('ev_node_down',t('evDown'),'node_down_min',t('evAfter')),Ev('ev_node_up',t('evUp'))])}
      ${Box(t('evClients'),Ev('ev_traffic',t('evTraffic'),'traffic_gb',t('evGb')))}
      ${Box(t('evSys'),[Ev('ev_cpu',t('evCpu'),'cpu_pct','%'),Ev('ev_mem',t('evMem'),'mem_pct','%')])}
      ${Box(t('evSec'),Ev('ev_login',t('evLogin')))}
      ${Box(t('evPanel'),Ev('notify_admin',t('evFault')))}</div></div>`;
}
const SETTAB={v:'gen'};
function SettingsPage(){
  const [tab,setTabS]=useState(SETTAB.v),[s,setS]=useState(null),[orig,setOrig]=useState(null),[pw,setPw]=useState(''),[busy,setBusy]=useState(false),[tr,setTr]=useState(null);
  useEffect(()=>{api('settings').then(x=>{setS(x);setOrig(x)}).catch(()=>{})},[]);
  if(!s)return html`<div class="sub">…</div>`;
  const setTab=v=>{SETTAB.v=v;setTabS(v)};
  const pane=id=>({style:tab===id?'':'display:none','data-pane':id});
  const set=(k,v)=>setS({...s,[k]:v});
  const F=(k,label,o={})=>html`<div><label>${label}</label><input type=${o.type||'text'} class=${o.ltr?'ltr':''} value=${s[k]||''} autocomplete="off" onInput=${e=>set(k,e.target.value)}/>${o.hint&&html`<div class="sub" style="margin-top:3px">${o.hint}</div>`}</div>`;
  const T=(k,label,rows)=>html`<div><label>${label}</label><textarea dir="auto" rows=${rows} value=${s[k]||''} onInput=${e=>set(k,e.target.value)}></textarea></div>`;
  const dirtyBot=['bot_token','bot_token_clear','bot_admin_ids'].some(k=>(s[k]||'')!==(orig[k]||''));
  const testBot=async()=>{setBusy(true);try{setTr(await api('bot/test','POST',{}))}catch{}setBusy(false)};
  // a switch that was never saved reads as '' and writes '0' or '1': compare what it shows, so switching it back is no change
  const shown=(o,k)=>['block_ir','routing_on','backup_to_bot','trial_enabled','notify_audit'].includes(k)?(o[k]==='1'?'1':''):k==='bot_enabled'?(o[k]==='0'?'0':''):o[k]||'';
  const changed=SKEYS.filter(k=>shown(s,k)!==shown(orig,k)),dirty=!!pw||changed.length>0;
  const save=async()=>{
    const b={};changed.forEach(k=>{b[k]=s[k]||''});
    if(pw)b.password=pw;
    if(!Object.keys(b).length){toast(t('noChange'),'ok');return}
    setBusy(true);
    try{
      const r=await api('settings','POST',b);toast(t('saved'),'ok');setPw('');
      const n={...s};['bot_token','backup_pass'].forEach(k=>{if(n[k+'_clear']==='1')n[k+'_set']='0';else if(n[k])n[k+'_set']='1';n[k]='';n[k+'_clear']=''});setS(n);setOrig(n);
      if(r.restartRequired&&await confirmBox(t('restartNeed'))){
        try{await api('panel/restart','POST',null,true)}catch{}
        toast(t('restarting'),'ok');
        const moved=['web_port','web_base','cert_file','key_file'].some(k=>k in b);
        setTimeout(()=>{
          if(moved){const p=s.web_port||location.port,base=(s.web_base||'').replace(/^\/+|\/+$/g,'');
            location.href=(s.cert_file&&s.key_file?'https:':'http:')+'//'+location.hostname+(p?':'+p:'')+'/'+(base?base+'/':'')}
          else location.reload()},3500);
      }
    }catch{}
    setBusy(false);
  };
  const TABS=[['gen','setTabGen'],['sec','setTabSec'],['sub','setTabSub'],['lim','setTabLim'],['bot','setTabBot']];
  return html`<div class="tabs" role="tablist">${TABS.map(([id,l])=>html`<button key=${id} id=${'settab-'+id} role="tab" aria-selected=${tab===id} class=${tab===id?'on':''} onClick=${()=>setTab(id)}>${t(l)}</button>`)}</div>
  <div ...${pane('gen')}>
  <div class="card" id="admin-card"><div class="sech">${t('setAdminT')}</div><div class="sub" style="margin-bottom:10px">${t('setAdminD')}</div><div class="fgrid">
      ${F('username',t('username'))}<div><label>${t('newPass')}</label><input type="password" value=${pw} autocomplete="new-password" onInput=${e=>setPw(e.target.value)}/></div>
      ${F('web_port',t('webPort'),{type:'number',ltr:1})}${F('web_base',t('webBase'),{ltr:1})}
      ${F('server_domain',t('domain'),{ltr:1})}<span></span>
      ${F('cert_file',t('certFile'),{ltr:1})}${F('key_file',t('keyFile'),{ltr:1})}</div>
    <div class="sub" style="margin-top:8px">${t('restartHint')}</div>
    <hr class="hr" id="admin-sub-line"/>
    <div class="sech">${t('setSubT')}</div><div class="sub" style="margin-bottom:10px">${t('setSubD')}</div><div class="fgrid">
      ${F('sub_domain',t('subDomain'),{ltr:1,hint:t('subDomainHint')})}${F('sub_port',t('subPort'),{type:'number',ltr:1})}
      ${F('sub_path',t('subPath'),{ltr:1})}${F('sub_port_also',t('subPortAlso'),{type:'number',ltr:1,hint:t('subPortAlsoHint')})}
      ${F('sub_cert_file',t('subCert'),{ltr:1})}${F('sub_key_file',t('subKey'),{ltr:1,hint:t('subCertHint')})}</div>
    <div class="sub" id="domain-tip" style="margin-top:8px">${t('secDomainTip')}</div></div></div>
  <div ...${pane('sec')}><${SecurityCard}/>
  <${BackupCard}/>
  <div class="card" style="margin-top:12px" id="blockir-card"><div class="row" style="margin:8px 0"><${Switch} on=${s.block_ir==='1'} onClick=${()=>set('block_ir',s.block_ir==='1'?'0':'1')}/>${t('secBlockIr')}</div>
    <div class="sub">${t('secBlockIrHint')}</div><div class="sub" style="margin-top:6px">${t('setNeedSave')}</div></div></div>
  <div ...${pane('lim')}>
  <div class="card" style="margin-top:12px"><div class="k" style="margin-bottom:6px">${t('sLimits')}</div>
    <div class="fgrid">${F('default_ip_limit',t('defLimit'),{type:'number',ltr:1,hint:t('defLimitHint')})}</div>
    <div style="margin-top:10px">${T('trusted_proxies',t('trusted'),2)}<div class="sub" style="margin-top:3px">${t('trustedHint')}</div></div></div>
  </div>
  <div ...${pane('sub')}><${SubStyle} s=${s} set=${set} F=${F}/>
  <div class="card" style="margin-top:12px" id="routing-card"><div class="k" style="margin-bottom:6px">${t('sRoute')}</div>
    <div class="row" style="margin:8px 0"><${Switch} on=${s.routing_on==='1'} onClick=${()=>set('routing_on',s.routing_on==='1'?'0':'1')}/>${t('routeOn')}</div>
    ${s.routing_on==='1'&&html`<div>
      ${[['routing_ir','routeIr'],['routing_ads','routeAds'],['routing_malware','routeMal']].map(([k,l])=>html`<div class="row" style="margin:8px 0"><${Switch} on=${s[k]!=='0'} onClick=${()=>set(k,s[k]==='0'?'1':'0')}/>${t(l)}</div>`)}
      <div class="fgrid">${T('routing_direct',t('routeDirect'),3)}${T('routing_proxy',t('routeProxy'),3)}${T('routing_block',t('routeBlock'),3)}</div>
      <div class="sub" style="margin:4px 0 8px">${t('routeListHint')}</div>
      <div class="fgrid">${F('routing_geoip',t('routeGeoIP'),{ltr:1})}${F('routing_geosite',t('routeGeoSite'),{ltr:1})}${F('routing_dns',t('routeDns'),{ltr:1})}</div></div>`}
    <div class="sub warn" style="margin-top:8px">${t('routeApps')}</div></div>
  </div>
  <div ...${pane('bot')}>
  <div class="card" style="margin-top:12px"><div class="k" style="margin-bottom:6px">${t('sBot')}</div>
    <div class="row" style="margin:8px 0"><${Switch} on=${s.bot_enabled!=='0'} onClick=${()=>set('bot_enabled',s.bot_enabled==='0'?'1':'0')}/>${t('botOn')}</div>
    <div class="row" style="margin:8px 0"><${Switch} on=${s.backup_to_bot==='1'} onClick=${()=>set('backup_to_bot',s.backup_to_bot==='1'?'0':'1')}/>${t('backupBot')}</div>
    ${s.backup_to_bot==='1'&&html`<div style="margin-bottom:10px"><${Secret} s=${s} set=${set} k="backup_pass" label=${t('bkBotPass')}/>
      ${s.backup_pass_set!=='1'&&!s.backup_pass&&html`<div class="sub warn" id="bk-bot-need">${t('bkBotNeed')}</div>`}</div>`}
    <div class="fgrid"><${Secret} s=${s} set=${set} k="bot_token" label=${t('botToken')}/>${F('bot_admin_ids',t('botAdmins'),{ltr:1})}<${DefInbound} value=${s.default_inbound_id} onChange=${v=>set('default_inbound_id',v)}/></div>
    <div class="sub" style="margin:6px 0 8px">${t('adminHint')}</div>
    <div class="row" style="margin-bottom:8px"><button class="btn" disabled=${busy||dirtyBot} onClick=${testBot}>${t('adminTest')}</button>${dirtyBot&&html`<span class="sub">${t('adminTestSave')}</span>`}</div>
    ${tr&&html`<${BotTest} r=${tr}/>`}
    ${T('bot_card_info',t('cardInfo'),3)}${T('support_text',t('support'),2)}</div>
  <div class="card" style="margin-top:12px" id="tgname-card"><div class="k" style="margin-bottom:6px">${t('tgNameT')}</div>
    <${SwRow} s=${s} set=${set} k="tg_name_on" label=${t('tgNameOn')}/>
    ${s.tg_name_on==='1'&&html`<div class="fgrid">${F('tg_name_suffix',t('tgNameSuf'),{ltr:1,hint:html`${t('tgNameHint')}<bdi class="ltr" id="tgname-ex">reza+${(s.tg_name_suffix||'').replace(/^[@+]+/,'')||s.bot_name||'ZagrosNet_bot'}</bdi>`})}</div>`}
    <div class="sub" style="margin-top:6px">${t('tgNameNote')}</div></div>
  <${EventCard} s=${s} set=${set} F=${F}/>
  <div class="card" style="margin-top:12px" id="trial-card"><div class="k" style="margin-bottom:6px">${t('sTrial')}</div>
    <div class="row" style="margin:8px 0"><${Switch} on=${s.trial_enabled==='1'} onClick=${()=>set('trial_enabled',s.trial_enabled==='1'?'0':'1')}/>${t('trialOn')}</div>
    ${s.trial_enabled==='1'&&html`<div class="fgrid">${F('trial_mb',t('trialMB'),{type:'number',ltr:1})}${F('trial_hours',t('trialHours'),{type:'number',ltr:1})}${F('trial_daily',t('trialDaily'),{type:'number',ltr:1})}</div>`}
    <div class="sub" style="margin-top:8px">${t('trialHint')}</div></div>
  <div class="card" style="margin-top:12px" id="tutorial-card"><div class="k" style="margin-bottom:6px">${t('sTut')}</div>
    <div class="sub" style="margin-bottom:8px">${t('tutHint')}</div>
    ${[['android','tutAndroid','v2rayNG'],['hiddify_android','tutAndroid','Hiddify'],['ios','tutIos','Streisand'],['hiddify_ios','tutIos','Hiddify'],['windows','tutWindows','v2rayN'],['hiddify_windows','tutWindows','Hiddify'],['other','tutOther','']].map(([k,l,app])=>html`<details key=${k} style="margin:6px 0"><summary>${t(l)}${app&&html` · <bdi class="ltr">${app}</bdi>`}${s['tut_'+k]?html` <span class="tag">${t('tutOwn')}</span>`:null}</summary>
      <textarea dir="auto" rows="8" maxlength="3500" id=${'tut-'+k} value=${s['tut_'+k]||''} placeholder=${s['tut_'+k+'_default']||''} onInput=${e=>set('tut_'+k,e.target.value)}></textarea>
      <div class="row" style="margin-top:4px"><button class="btn" onClick=${()=>set('tut_'+k,s['tut_'+k+'_default']||'')}>${t('tutEdit')}</button>${s['tut_'+k]?html`<button class="btn" onClick=${()=>set('tut_'+k,'')}>${t('tutReset')}</button>`:null}</div></details>`)}</div>
  <div class="card" style="margin-top:12px"><div class="k" style="margin-bottom:6px">${t('sNotify')}</div>
    ${[['notify_expiry','nExpiry'],['notify_quota','nQuota'],['notify_blocked','nBlocked'],['notify_changes','nChanges']].map(([k,l])=>html`<div class="row" style="margin:8px 0"><${Switch} on=${s[k]!=='0'} onClick=${()=>set(k,s[k]==='0'?'1':'0')}/>${t(l)}</div>`)}
    <div class="row" style="margin:8px 0"><${Switch} on=${s.notify_audit==='1'} onClick=${()=>set('notify_audit',s.notify_audit==='1'?'0':'1')}/>${t('nAudit')}</div></div>
  <div class="card" style="margin-top:12px"><div class="k" style="margin-bottom:6px">${t('sApp')}</div>
    <div class="row" style="margin:8px 0"><${Switch} on=${s.tg_app_enabled!=='0'} onClick=${()=>set('tg_app_enabled',s.tg_app_enabled==='0'?'1':'0')}/>${t('appOn')}</div>
    ${s.tg_app_enabled!=='0'&&html`<div><div class="row" style="margin:8px 0"><${Switch} on=${s.tg_app_admin!=='0'} onClick=${()=>set('tg_app_admin',s.tg_app_admin==='0'?'1':'0')}/>${t('appAdmin')}</div><div class="sub" style="margin-bottom:8px">${t('appAdminD')}</div></div>`}
    ${s.appUrl?html`<label>${t('appUrl')}</label><div class="ltr sub" style="user-select:all">${s.appUrl}</div>`:html`<div class="sub warn">${t('appNeeds')}</div>`}</div>
  </div>
  <div class=${'row savebar'+(dirty?' dirty':'')}><button class="btn pri" id="set-save" disabled=${busy} onClick=${save}>${t('save')}</button>${dirty&&html`<span class="warn" id="unsaved">${t('unsaved')}</span>`}</div>`;
}

// ---------- WARP ----------
function WarpRep({r,onForce}){
  if(r.ok)return html`<div class="card" style="margin-bottom:12px;display:grid;gap:4px"><b>${t('wRepOk')}</b>
    <div class="sub ltr">${t('wIp')}: ${r.ip} · ${t('wLoc')}: ${r.loc||'-'} · warp=${r.warp} · ${r.colo||''}</div>
    <div class="sub">${t('wDns')}: ${r.dns==='ok'?'✓':r.dns||'-'} · ${t('wMs')}: ${r.ms}${r.port?html` · <bdi class="ltr">UDP ${r.port}</bdi>`:''}</div></div>`;
  return html`<div class="card warn" style="margin-bottom:12px;display:grid;gap:6px"><b>${t('wRepBad')}</b>
    <div>${t('wSt_'+r.step)||''}</div>
    ${r.error&&html`<div class="sub ltr">${t('wRepWhy')}: ${r.error}</div>`}
    ${r.endpoint&&html`<div class="sub ltr">${t('wEp')}: ${r.endpoint}${(r.endpointIps||[]).length?' → '+r.endpointIps.join(', '):''}${r.via?' · IPv4: '+r.via:''}</div>`}
    ${(r.tried||[]).length>0&&html`<div class="sub ltr">${t('wTried')}: ${r.tried.join(', ')}</div>`}
    ${r.log&&html`<div class="sub ltr" style="word-break:break-word">${r.log}</div>`}
    ${onForce&&html`<div><button class="btn bad" onClick=${onForce}>${t('wOnAnyway')}</button></div>`}</div>`;
}
function WarpPage(){
  const [w,setW]=useState(null),[ids,setIds]=useState([]),[rt,setRt]=useState(''),[busy,setBusy]=useState(false),[rep,setRep]=useState(null);
  const load=()=>api('warp').then(x=>{setW(x);setIds(Object.keys(x.routes||{}).filter(k=>x.routes[k]).map(Number).filter(n=>(x.inbounds||[]).some(i=>i.id===n&&i.enable)));setRt((x.systemRoutes||'').split(',').filter(Boolean).join('\n'))}).catch(()=>{});
  useEffect(()=>{load()},[]);
  if(!w)return html`<div class="sub">…</div>`;
  const run=async(q,f,ok)=>{if(q&&!await confirmBox(q))return;setBusy(true);try{await f();toast(ok||t('wDone'),'ok');await load()}catch{}setBusy(false)};
  const St=({k,on,a,b})=>html`<span class="row" style="gap:6px"><span class="sub">${k}</span><span class=${'tag '+(on?'ok':'bad')}>${on?a:b}</span></span>`;
  const probe=async()=>{setBusy(true);try{setRep(await api('warp/test','POST',{}))}catch{}setBusy(false)};
  const sel=(w.inbounds||[]).filter(i=>i.enable&&ids.includes(i.id)),here=sel.some(i=>!i.nodeId),onNode=sel.some(i=>i.nodeId);
  const tell=r=>(r&&r.nodeErrors||[]).forEach(e=>toast(e));
  const saveRoutes=async()=>tell(await api('warp/routes','POST',{ids}));
  const switchOn=async()=>{tell(await api('warp/xray','POST',{enabled:true}))};
  // turning on saves the ticks first; this server is only tested when one of its own inbounds is ticked
  const enable=async()=>{if(!sel.length){toast(t('wPick'));return}if(!await confirmBox(t('wOnQ')))return;setBusy(true);
    try{await saveRoutes();if(here){const r=await api('warp/test','POST',{});setRep(r);if(!r.ok){await load();setBusy(false);return}}
      await switchOn();toast(t('wDone'),'ok');await load()}catch{}setBusy(false)};
  const force=()=>run(t('wOnQ'),async()=>{await saveRoutes();await switchOn()});
  const canOn=w.configured||(sel.length>0&&!here); // with nothing ticked the button says what to tick
  const flip=i=>setIds(ids.includes(i)?ids.filter(x=>x!==i):[...ids,i]);
  const sys=en=>run(t('wSysQ'),()=>api('warp/system','POST',{enabled:en,routes:rt.split(/[\n,]+/).map(x=>x.trim()).filter(Boolean)}));
  return html`<div class="card warn" style="margin-bottom:12px">${t('wExp')}</div>
  <div class="card"><div class="row" style="gap:18px;margin-bottom:12px"><${St} k=${t('wAcct')} on=${w.configured} a=${t('wReady')} b=${t('wNone')}/>
    <${St} k=${t('wXray')} on=${w.xrayEnabled} a=${t('wOn')} b=${t('wOff')}/><${St} k=${t('wSys')} on=${w.systemUp} a=${t('wUp')} b=${t('wDown')}/>
    <button class="btn ghost" onClick=${load}>${t('wRefresh')}</button></div>
    ${w.xrayEnabled&&!w.xrayUp&&html`<div class="card warn" style="margin-bottom:12px">${t('wDead')} <span class="ltr">${w.xrayError}</span></div>`}
    ${w.profileExists&&!w.configured&&html`<div class="card warn" style="margin-bottom:12px"><div style="margin-bottom:6px">${t('wBroken')}</div><div class="sub ltr">${w.problem}</div></div>`}
    <div class="row">
      ${!w.configured&&html`<button class="btn pri" disabled=${busy} onClick=${()=>run(t(w.profileExists?'wFixQ':'wMkQ'),()=>api('warp/provision','POST',{}),t(w.profileExists?'wFixed':'wMade'))}>${t(w.profileExists?'wFix':'wMk')}</button>`}
      ${w.profileExists&&html`<button class="btn bad" disabled=${busy} onClick=${()=>run(t('wDelQ'),()=>api('warp','DELETE'),t('wDeleted'))}>${t('wDel')}</button>`}
    </div></div>
  <div class="card" style="margin-top:12px"><div class="k" style="margin-bottom:8px">${t('wRoutes')}</div>
    <div class="row" style="gap:16px;margin-bottom:12px">${(w.inbounds||[]).map(i=>html`<label class="row" style="margin:0;gap:6px;color:var(--tx)"><input type="checkbox" style="width:auto" disabled=${!i.enable} checked=${ids.includes(i.id)} onChange=${()=>flip(i.id)}/>${inbTitle(i,w.nodes)} · ${i.port}${i.nodeId?html` <span class="tag">${(((w.nodes||[]).find(n=>n.id===i.nodeId))||{}).name||t('server')+' #'+i.nodeId}</span>`:''}</label>`)}</div>
    <div class="row"><button class="btn" id="warp-save" disabled=${busy} onClick=${()=>run('',saveRoutes,t('wSaved'))}>${t('wSaveRoutes')}</button>
      <button class="btn" disabled=${busy||!w.configured} onClick=${probe}>${t('wTest')}</button>
      <button class=${'btn '+(w.xrayEnabled?'bad':'pri')} id="warp-onoff" disabled=${busy||!(w.xrayEnabled||canOn)} onClick=${w.xrayEnabled?()=>run(t('wOffQ'),()=>api('warp/xray','POST',{enabled:false})):enable}>${t(w.xrayEnabled?'wXrayOff':'wXrayOn')}</button></div>
    ${busy&&html`<div class="sub" style="margin-top:8px">…</div>`}
    ${(w.nodes||[]).length>0&&html`<div id="warp-nodes" style="margin-top:14px"><div class="k" style="margin-bottom:6px">${t('wNodes')}</div>
      ${w.nodes.map(n=>{const st=n.state||'',on=st==='on';return html`<div class="row" key=${n.id} style="gap:8px;margin-bottom:4px"><b><bdi>${n.name}</bdi></b>
        <span class=${'tag '+(on?'ok':st.startsWith('failed')||st==='old'?'bad':'warnt')}>${!w.xrayEnabled?t('wOff'):st==='old'?t('wN_old'):!n.account?t('wN_noacct'):on?t('wOn'):st==='testing'?t('wN_testing'):st.startsWith('failed')?t('wN_failed'):t('wN_wait')}</span>
        ${w.xrayEnabled&&st.startsWith('failed')&&html`<span class="sub ltr" style="word-break:break-word">${st.slice(8)}</span>`}</div>`})}
      <div class="sub">${t('wN_hint')}</div></div>`}</div>
  ${rep&&html`<div style="margin-top:12px"><${WarpRep} r=${rep} onForce=${!rep.ok&&!w.xrayEnabled?force:null}/></div>`}
  <div class="card" style="margin-top:12px"><div class="k" style="margin-bottom:6px">${t('wSys')}</div><div class="sub" style="margin-bottom:8px">${t('wSysNote')}</div>
    <label>${t('wSysRoutes')}</label><textarea class="ltr" rows="3" value=${rt} onInput=${e=>setRt(e.target.value)}></textarea>
    <div class="row" style="margin-top:10px"><button class="btn pri" disabled=${busy||!w.configured||!w.systemAvailable} onClick=${()=>sys(true)}>${t('wSysUp')}</button>
      <button class="btn bad" disabled=${busy||!w.systemUp} onClick=${()=>sys(false)}>${t('wSysDown')}</button></div>
    ${!w.systemAvailable&&html`<div class="sub warn" style="margin-top:8px">${t('wNeedWg')}</div>`}</div>`;
}

// ---------- Team (owner) and SNI test (owner + testers) ----------
Object.assign(D.fa,{staff:'مدیران',sni:'تست SNI',
 stNew:'مدیر جدید',stEdit:'ویرایش مدیر',stUser:'نام کاربری (حرف انگلیسی، عدد، نقطه، خط)',stPass:'رمز عبور (حداقل ۸ حرف)',stPassKeep:'خالی = بدون تغییر',stTg:'آیدی عددی تلگرام (اختیاری)',
 stTgHint:'فقط برای شناختن این آدم توی ربات (دستور /id). رسیدها و تأیید خرید فقط برای مدیر اصلی میره. @userinfobot رو بزن تا آیدی رو بگیره.',
 stRights:'دسترسی‌ها',stNone:'هنوز مدیر دیگه‌ای نداری',stNoneD:'بساز و فقط همون چیزی رو بده که لازمه.',stLast:'آخرین ورود',stNever:'هنوز وارد نشده',
 stDelQ:'این مدیر حذف شود؟ نشست‌های بازش همین الان بسته میشه.',stDisableHint:'غیرفعال‌کردن، نشست‌های باز رو هم میبنده.',
 stNoMoney:'خریدها، رسیدها و پلن‌ها فقط دست مدیر اصلیه. هیچ دسترسی‌ای به اونها نمیده. هر تغییر مدیرها تو لاگ پایین ثبت میشه.',
 nodes:'نودها',server:'سرور',thisServer:'همین سرور',
 ndNew:'نود جدید',ndEdit:'ویرایش نود',ndName:'نام (مثلاً Berlin)',ndCountry:'کشور (دو حرف، مثل DE یا NL)',ndHost:'دامنه یا IP سرور نود',
 ndHostHint:'همون آدرسی که کاربرها بهش وصل میشن. بدون http و بدون پورت. IPv6 فعلاً نه.',
 ndOnline:'آنلاین',ndOffline:'قطع',ndOff:'غیرفعال',ndCoreDown:'هسته بالا نیست',ndSeen:'آخرین تماس',ndNever:'هنوز وصل نشده',ndCore:'Xray',ndInbs:'اینباند',ndClients:'کاربر',
 ndInstall:'نصب نود',ndTokenOnce:'این توکن فقط همین یک بار نشون داده میشه. اگه گمش کردی «توکن جدید» بزن؛ توکن قبلی همون لحظه از کار میفته.',
 ndNeedSsl:'پنل هنوز SSL نداره. توکن و کلیدهای Reality روی http بدون رمز میرن. اول برای پنل دامنه و SSL بگیر (azad ssl) و بعد نود رو نصب کن.',
 ndCmd:'دستور نصب روی سرور نود (با root)',ndInstallHint:'رو یه سرور تازه اجرا کن. چند ثانیه بعد همین صفحه «آنلاین» نشونش میده. پورت هر اینباندی که برای این نود میسازی رو تو فایروال همون سرور باز کن.',
 ndDrain:'خروج از فروش',ndSell:'برگشت به فروش',ndDrained:'خارج از فروش',ndDrainQ:'نود {name} از فروش خارج شود؟ مشتری‌های فعلی وصل می‌مانند و می‌توانند تمدید کنند. خرید جدید روی آن نمی‌رود و پلنی که این لوکیشن را دارد تا برگرداندن یا ویرایش پلن فروخته نمی‌شود.',ndDrainLeft:'{n} کاربر فعال مانده',ndDrainLast:'آخرین انقضا:',ndDrainEmpty:'کاربر فعالی ندارد؛ می‌شود جمعش کرد.',ndXrayDiff:'با پنل فرق دارد',ndXrayUp:'آپدیت Xray',ndXrayOld:'برای آپدیت Xray اول خود عامل نود را آپدیت کن.',ndXrayQ:'Xray نود {name} به نسخهٔ {v} (همان نسخهٔ پنل) برود؟ هسته چند ثانیه ری‌استارت می‌شود. اگر نسخهٔ جدید بالا نیاید، قبلی برمی‌گردد.', ndRot:'توکن جدید',ndRotQ:'توکن فعلی همین الان باطل میشه و نود تا نصب با توکن جدید قطع میمونه. ادامه؟',
 ndNone:'هنوز نودی نداری',ndNoneD:'یه سرور دیگه (با کشور یا آی‌پی دیگه) اضافه کن و اینباند روش بساز.',
 ndLimits:'نود فعلاً اینها رو نداره: اینباند TLS و ادبلاک. حجم و انقضای کاربری که روی چند لوکیشن هست بین همه‌شون مشترکه. اسکن Reality از خود پنل انجام میشه، نه از نود.',
 nodeNoTls:'روی نود گواهی TLS نیست. Reality یا بدون امنیت بزن.',nodeScanNote:'اسکن از شبکه‌ی خود پنل انجام میشه، نه از نود. آدرس رو یه بار هم از خود نود امتحان کن.',
 devNodeNote:'روی نود، تعداد دستگاه از همون نود شمرده میشه. کاربری که روی چند سرور داره روی هر سرور حد جدا داره.',
 pm_sni:'تست SNI',pm_sni_d:'دامنه‌ها رو از شبکه‌ی خودش تست میکنه و نتیجه رو برات میفرسته. به اینباندها دست نمیزنه.',
 pm_view:'دیدن وضعیت',pm_view_d:'داشبورد، اینباندها و کاربران آنلاین. UUID، لینک اشتراک و کلید خصوصی رو نمیبینه.',
 pm_clients:'مدیریت کاربران',pm_clients_d:'ساخت، ویرایش، ریست و حذف کاربر، لینک و QR. شامل «دیدن وضعیت» هم هست. اینباند و تنظیمات رو نمیبینه.',
 auditT:'لاگ فعالیت',auditAll:'همه',auditEmpty:'هنوز چیزی ثبت نشده',auditWhen:'زمان',auditWho:'کی',auditWhat:'چی',auditDetail:'جزئیات',
 myPass:'رمز من',oldPass:'رمز فعلی',newPass:'رمز جدید (حداقل ۸ حرف)',passChanged:'رمز عوض شد',
 sniIntro:'سرور روی AWS ـه و شبکه‌ی ایران رو نمیبینه. پس تست از مرورگر خودت و از همین شبکه‌ای که داخل ایران وصلی انجام میشه. سرور فقط چک میکنه که سایت TLS 1.3 و h2 داره یا نه.',
 sniCaveat:'سایتی که توی مرورگر تو باز شد یعنی روی شبکه‌ی تو بلاک نیست. ثابت نمیکنه Reality از این سرور با اون سایت وصل میشه. تست آخر همیشه وصل‌شدن واقعی با یک کلاینته.',
 sniNet:'شبکه یا اپراتور تو',sniNetPh:'مثلاً همراه اول، ایرانسل، مخابرات',sniList:'سایت‌ها (هر خط یکی، حداکثر ۴۰)',sniLoad:'گذاشتن لیست پیشنهادی',irTag:'ایرانی',
  sniIranUse:'هشدار: این سایت ایرانیه. اگه سرور این اینباند خارج از ایرانه، اسم سایت با IP سرور نمی‌خونه و فیلترینگ راحت می‌فهمه.',
  rRisky:'Xray درباره‌ی این اسم هشدار میده: احتمال مسدود شدن IP سرور رو بالا می‌بره. یه سایت دیگه انتخاب کن.',rIran:'سایت ایرانی: برای سرور خارج از ایران مناسب نیست، اسم با IP سرور نمی‌خونه',
  ccLabel:'کشور (پرچم)',ccNone:'بدون پرچم',ccFromNode:'همون کشور نود',ccHint:'فقط پرچم کنار اسم سرور تو اپ مشتریه.',ccTop:'پرکاربرد',ccAll:'همه‌ی کشورها',
 sniRun:'شروع تست',sniStop:'توقف',sniProg:'تست‌شده',sniNoSites:'حداقل یک سایت وارد کن',sniSent:'نتیجه ثبت شد',sniMore:'بیشتر از ۴۰ سایت بود؛ ۴۰ تای اول تست میشه',
 sniMine:'نتیجه‌های خودت',sniTeam:'نتیجه‌ی کل تیم',sniNoRes:'هنوز تستی نفرستادی',sniNoTeam:'هنوز کسی تست نفرستاده',
 sniOk:'موفق',sniRtt:'زمان میانه',sniTesters:'تست‌کننده',sniNets:'شبکه',sniVerdict:'سرور',sniUsable:'قابل استفاده',sniBad:'نامناسب',sniUnknown:'نامشخص',
 sniUse:'گذاشتن در اینباند',sniPick:'اینباند Reality',sniNoReality:'اینباند Reality نداری',sniApplied:'روی اینباند اعمال شد و Xray ری‌استارت شد',
 sniUseQ:'مقصد و SNI اینباند عوض میشه و Xray چند ثانیه ری‌استارت میشه. ادامه بدم؟',sniDismiss:'کنار گذاشتن',sniUndismiss:'برگردوندن',sniShowDis:'نشون‌دادن کنارگذاشته‌ها',
 sniLast:'آخرین تست',sniReal:'قبل از اینکه همه رو روی این بذاری، با یک کلاینت واقعی وصل شو و ببین کار میکنه.'});
Object.assign(D.fa,{
 sniLinks:'لینک تست برای کاربر داخل ایران',sniLinkIntro:'یک لینک بساز و برای کسی که داخل ایران است بفرست. فقط لینک رو باز میکنه و یک دکمه میزنه. تست خودکار انجام میشه و نتیجه با زمان و اپراتور (از روی IP حدس زده میشه) برات میاد. هیچ چیزی خودکار روی اینباند اعمال نمیشه.',
 sniLinkName:'اسم لینک (برای کی؟)',sniLinkNamePh:'مثلاً علی، تهران، همراه اول',sniLinkDays:'اعتبار',sniLinkDaysN:'روز',sniLinkSites:'سایت‌ها (اختیاری، هر خط یکی)',sniLinkSitesPh:'خالی = لیست پیشنهادی',
 sniLinkMake:'ساخت لینک',sniLinkNeedName:'یک اسم برای لینک بنویس',sniLinkCreated:'لینک ساخته شد',sniLinkCopy:'کپی لینک',sniLinkCopyMsg:'کپی پیام برای ارسال',
 sniLinkMsg:'سلام. این لینک رو باز کن، VPN رو خاموش کن و فقط دکمه‌ی «شروع تست» رو بزن. حدود دو دقیقه طول میکشه. ممنون!',
 sniLinkRevoke:'لغو',sniLinkUnrevoke:'فعال‌کردن',sniLinkDel:'حذف',sniLinkDelQ:'لینک حذف میشه ولی نتیجه‌هایی که فرستاده میمونه. ادامه بدم؟',
 sniLinkLive:'فعال',sniLinkExpired:'منقضی',sniLinkRevoked:'لغوشده',sniLinkFull:'پر',sniLinkUntil:'تا',sniLinkRuns:'تست',sniLinkLast:'آخرین',sniLinkNone:'هنوز لینکی نساختی',
 sniLinkProxy:'اگر پنل پشت Cloudflare یا پروکسی دیگه‌ست، آدرس اون رو توی تنظیمات «پروکسی‌های مورد اعتماد» بنویس. وگرنه IP همه یکی دیده میشه و اپراتور درست تشخیص داده نمیشه.',
 sniRuns:'آخرین تست‌ها',sniRunWhen:'زمان',sniRunWho:'فرستنده',sniRunNet:'شبکه',sniRunSites:'سایت',sniRunOk:'باز شد',sniRunNone:'هنوز تستی نیومده',sniForeign:'خارج از ایران',sniForeignTip:'از خارج ایران یا با VPN فرستاده شده. نگه داشته میشه ولی در رتبه‌بندی حساب نمیشه.',
 sniDetected:'اپراتور حدس‌زده‌شده از IP',sniNotIran:'IP تو ایرانی نیست. اگه VPN روشنه خاموشش کن.',sniRefresh:'تازه‌سازی'});

Object.assign(D.en,{staff:'Team',sni:'SNI test',
 nodes:'Nodes',server:'Server',thisServer:'This server',
 ndNew:'New node',ndEdit:'Edit node',ndName:'Name (e.g. Berlin)',ndCountry:'Country (two letters, like DE or NL)',ndHost:'Node domain or IP',
 ndHostHint:'The address customers connect to. No http, no port. No IPv6 yet.',
 ndOnline:'Online',ndOffline:'Offline',ndOff:'Disabled',ndCoreDown:'Core is down',ndSeen:'Last contact',ndNever:'Never connected',ndCore:'Xray',ndInbs:'Inbounds',ndClients:'Clients',
 ndInstall:'Install node',ndTokenOnce:'This token is shown only once. If you lose it, make a new one; the old one stops working at that moment.',
 ndNeedSsl:'The panel has no SSL yet. The token and the Reality keys would travel over plain http. Give the panel a domain and SSL first (azad ssl), then install the node.',
 ndCmd:'Install command for the node server (as root)',ndInstallHint:'Run it on a fresh server. A few seconds later this page shows it as online. Open the port of every inbound you make for this node in that server\'s firewall.',
 ndDrain:'Stop selling',ndSell:'Sell again',ndDrained:'not on sale',ndDrainQ:'Take node {name} out of sales? Current customers stay connected and can renew. New purchases do not go to it, and a plan that includes this location is not sold until you bring the node back or edit the plan.',ndDrainLeft:'{n} active users left',ndDrainLast:'last one ends:',ndDrainEmpty:'No active users; it can be removed.',ndXrayDiff:'differs from the panel',ndXrayUp:'Update Xray',ndXrayOld:'Update the node agent first, then Xray.',ndXrayQ:'Move Xray on node {name} to version {v} (the one this server runs)? The core restarts for a few seconds. If the new one does not start, the old one comes back.', ndRot:'New token',ndRotQ:'The current token stops working now and the node stays cut off until it is installed with the new one. Continue?',
 ndNone:'No nodes yet',ndNoneD:'Add another server (other country or IP) and create an inbound on it.',
 ndLimits:'Nodes do not have these yet: TLS inbounds and the ad blocker. A user on several locations has one quota and one expiry for all of them. The Reality scan runs from the panel, not from the node.',
 nodeNoTls:'A node has no TLS certificate. Use Reality or no security.',nodeScanNote:'The scan runs from the panel\'s network, not from the node. Try the address from the node itself once, too.',
 devNodeNote:'On a node the limit counts the devices connected to that node. A customer on several servers has a separate limit on each.',
 stNew:'New team member',stEdit:'Edit team member',stUser:'Username (letters, digits, dot, dash)',stPass:'Password (8+ characters)',stPassKeep:'Empty = unchanged',stTg:'Telegram numeric ID (optional)',
 stTgHint:'Only lets the bot recognise this person (the /id command). Receipts and purchase approval stay with the owner. Ask @userinfobot for the number.',
 stRights:'Access',stNone:'No other team members yet',stNoneD:'Create one and give only what is needed.',stLast:'Last login',stNever:'Never signed in',
 stDelQ:'Delete this member? Their open sessions end right now.',stDisableHint:'Disabling also ends open sessions.',
 stNoMoney:'Purchases, receipts and plans are for the owner only; no right gives access to them. Every change a member makes is written to the log below.',
 pm_sni:'SNI test',pm_sni_d:'Tests domains from their own network and sends you the results. Does not touch inbounds.',
 pm_view:'View status',pm_view_d:'Dashboard, inbounds and online users. Cannot see UUIDs, subscription links or the private key.',
 pm_clients:'Manage clients',pm_clients_d:'Create, edit, reset and delete clients, links and QR. Includes "View status". Cannot see inbound settings or the panel settings.',
 auditT:'Activity log',auditAll:'Everyone',auditEmpty:'Nothing recorded yet',auditWhen:'When',auditWho:'Who',auditWhat:'What',auditDetail:'Details',
 myPass:'My password',oldPass:'Current password',newPass:'New password (8+ characters)',passChanged:'Password changed',
 sniIntro:'The server is on AWS and cannot see the network inside Iran. So the test runs in your own browser, from the network you are connected to in Iran. The server only checks that the site has TLS 1.3 and h2.',
 sniCaveat:'A site that opens in your browser is not blocked on your network. It does not prove that Reality from this server works with that site. The last test is always a real connection from a client app.',
 sniNet:'Your network or operator',sniNetPh:'e.g. MCI, Irancell, TCI',sniList:'Sites (one per line, max 40)',sniLoad:'Load the suggested list',irTag:'Iranian',
  sniIranUse:'Warning: this is an Iranian site. If this inbound runs outside Iran, the name does not match the server address and a censor can see that.',
  rRisky:'Xray warns against this name: it raises the chance of the server address being blocked. Pick another site.',rIran:'Iranian site: not suited to a server outside Iran, the name does not match the server address',
  ccLabel:'Country (flag)',ccNone:'No flag',ccFromNode:'Same as the node',ccHint:'Only the flag next to the server name in the customer’s app.',ccTop:'Common',ccAll:'All countries',
 sniRun:'Start test',sniStop:'Stop',sniProg:'tested',sniNoSites:'Enter at least one site',sniSent:'Results saved',sniMore:'More than 40 sites: only the first 40 are tested',
 sniMine:'Your results',sniTeam:'Whole team',sniNoRes:'You have not sent a test yet',sniNoTeam:'Nobody has sent a test yet',
 sniOk:'Success',sniRtt:'Median time',sniTesters:'Testers',sniNets:'Networks',sniVerdict:'Server',sniUsable:'Usable',sniBad:'Not suitable',sniUnknown:'Unknown',
 sniUse:'Put in inbound',sniPick:'Reality inbound',sniNoReality:'You have no Reality inbound',sniApplied:'Applied to the inbound and Xray restarted',
 sniUseQ:'The inbound target and SNI change and Xray restarts for a few seconds. Continue?',sniDismiss:'Set aside',sniUndismiss:'Bring back',sniShowDis:'Show set-aside sites',
 sniLast:'Last test',sniReal:'Before moving everyone to this, connect with a real client and check that it works.'});
Object.assign(D.en,{
 sniLinks:'Test link for someone in Iran',sniLinkIntro:'Make a link and send it to someone inside Iran. They open it and press one button. The test runs by itself and the result reaches you with the time and the operator (guessed from the IP). Nothing is applied to an inbound automatically.',
 sniLinkName:'Link name (for whom?)',sniLinkNamePh:'e.g. Ali, Tehran, MCI',sniLinkDays:'Valid for',sniLinkDaysN:'days',sniLinkSites:'Sites (optional, one per line)',sniLinkSitesPh:'Empty = the suggested list',
 sniLinkMake:'Make link',sniLinkNeedName:'Give the link a name',sniLinkCreated:'Link created',sniLinkCopy:'Copy link',sniLinkCopyMsg:'Copy message to send',
 sniLinkMsg:'Hi. Open this link, turn your VPN off and press the "Start test" button. It takes about two minutes. Thanks!',
 sniLinkRevoke:'Cancel',sniLinkUnrevoke:'Re-enable',sniLinkDel:'Delete',sniLinkDelQ:'The link is deleted; the results it already sent stay. Continue?',
 sniLinkLive:'Active',sniLinkExpired:'Expired',sniLinkRevoked:'Cancelled',sniLinkFull:'Full',sniLinkUntil:'until',sniLinkRuns:'tests',sniLinkLast:'last',sniLinkNone:'No links yet',
 sniLinkProxy:'If the panel sits behind Cloudflare or another proxy, list its address under "trusted proxies" in Settings. Otherwise every visitor looks like the same address and the operator cannot be guessed.',
 sniRuns:'Latest tests',sniRunWhen:'When',sniRunWho:'From',sniRunNet:'Network',sniRunSites:'Sites',sniRunOk:'Opened',sniRunNone:'No test yet',sniForeign:'Outside Iran',sniForeignTip:'Sent from outside Iran or through a VPN. Kept, but not counted in the ranking.',
 sniDetected:'Operator guessed from your IP',sniNotIran:'Your IP is not Iranian. If a VPN is on, turn it off.',sniRefresh:'Refresh'});


Object.assign(D.fa,{locs:'لوکیشن‌ها (اینباند)',locsPick:'حداقل یک لوکیشن انتخاب کن',locsNone:'بدون لوکیشن: کاربر، لینک و حجمش می‌مونه ولی تا لوکیشن ندی وصل نمیشه.',locsHint:'حجم و تاریخ بین همه‌ی لوکیشن‌ها مشترکه. تمدید هم همه رو تمدید می‌کنه.',locsTrial:'اکانت تست فقط یک لوکیشن داره.',
  pickBtn:'کاربران',pickT:'کاربران این لوکیشن',pickAll:'همه',pickNone:'هیچ‌کدوم',pickRemQ:'{n} کاربر از این لوکیشن برداشته میشن. خودشون حذف نمیشن. ادامه بدم؟',pickHint:'تیک = روی این لوکیشن هست. برداشتن تیک کاربر رو حذف نمی‌کنه.',noPlaceTag:'بدون لوکیشن',
  noPlace:'کاربران بدون لوکیشن',noPlaceD:'اینها الان وصل نمیشن. لینک، حجم و تاریخشون سر جاشه. انتخاب کن روی کدوم اینباند برن.',assignTo:'بذار روی…',assignAll:'همه رو بذار',
  delHere:'فقط از این لوکیشن',delAll:'حذف کامل کاربر',delWhich:'این کاربر روی {n} لوکیشنه. چی حذف بشه؟',
  rmHas:'{n} کاربر اینجاست و {a} تاشون لوکیشن دیگه‌ای ندارن. هیچ کاربری حذف نمیشه.',rmKeep:'بمونن، بدون این لوکیشن (بعداً خودم انتخاب می‌کنم)',rmMove:'منتقل بشن به:',rmNone:'کاربری اینجا نیست.',rmPlans:'این پلن‌ها تا ویرایششون نکنی فروخته نمیشن: {p}',rmNodeInb:'نود و {n} اینباندش حذف میشن.',rmUninstall:'برای پاک کردن اسکریپت، این رو روی سرور نود (نه پنل) بزن:',
  planGone:'یک لوکیشن این پلن حذف شده. با ذخیره، از پلن برداشته میشه.',
  wPick:'اول تیک یک اینباند فعال رو بزن',wNodes:'WARP روی نودها',wTried:'امتحان‌شده',wN_old:'نود رو آپدیت کن',wN_noacct:'اکانت ساخته نشده',wN_testing:'در حال تست',wN_failed:'کار نکرد',wN_wait:'منتظر نود',wN_hint:'«ذخیره مسیرها» اکانت‌های ساخته‌نشده رو می‌سازه. هر نود خودش تست می‌کنه و فقط اگه موفق شد روشن می‌کنه.'});
Object.assign(D.en,{locs:'Locations (inbounds)',locsPick:'Tick at least one location',locsNone:'No location: the user, link and quota stay, but they cannot connect until you give them one.',locsHint:'One quota and one expiry for all locations. A renewal renews them all.',locsTrial:'A test account has one location.',
  pickBtn:'Users',pickT:'Users of this location',pickAll:'All',pickNone:'None',pickRemQ:'{n} users are taken off this location. They are not deleted. Continue?',pickHint:'Ticked = on this location. Unticking does not delete the user.',noPlaceTag:'no location',
  noPlace:'Users without a location',noPlaceD:'They cannot connect right now. Link, quota and expiry are kept. Choose which inbound they go to.',assignTo:'Put on…',assignAll:'Put all',
  delHere:'This location only',delAll:'Delete the user',delWhich:'This user is on {n} locations. What should be deleted?',
  rmHas:'{n} users are here and {a} of them have no other location. No user is deleted.',rmKeep:'Keep them without this location (I will choose later)',rmMove:'Move them to:',rmNone:'No users here.',rmPlans:'These plans are not sold until you edit them: {p}',rmNodeInb:'The node and its {n} inbounds are deleted.',rmUninstall:'To remove the software, run this on the node server (not the panel):',
  planGone:'A location of this plan was deleted. Saving removes it from the plan.',
  wPick:'Tick an enabled inbound first',wNodes:'WARP on nodes',wTried:'Tried',wN_old:'Update the node',wN_noacct:'No account yet',wN_testing:'Testing',wN_failed:'Did not work',wN_wait:'Waiting for the node',wN_hint:'"Save routes" makes the accounts that are missing. Each node tests its own and switches WARP on only if it works.'});

const PERMS=['sni','view','clients'];
const permTag=p=>html`<span class="tag" key=${p}>${t('pm_'+p)}</span>`;

function StaffModal({m,onClose,onSaved}){
  const isNew=!m.id;
  const [u,setU]=useState(m.username||''),[pw,setPw]=useState(''),[tg,setTg]=useState(m.tgUserId?String(m.tgUserId):''),
        [ps,setPs]=useState(m.perms||['view']),[busy,setBusy]=useState(false);
  const flip=p=>setPs(ps.includes(p)?ps.filter(x=>x!==p):[...ps,p]);
  const save=async()=>{
    setBusy(true);
    try{
      const body={perms:ps,tgUserId:+tg||0};
      if(pw)body.password=pw;
      if(isNew)await api('staff','POST',{...body,username:u.trim()});else await api('staff/'+m.id,'PUT',body);
      toast(t('saved'),'ok');onSaved();
    }catch{}
    setBusy(false);
  };
  return html`<${Modal} title=${t(isNew?'stNew':'stEdit')} onClose=${onClose} footer=${html`<button class="btn" onClick=${onClose}>${t('cancel')}</button><button class="btn pri" disabled=${busy} onClick=${save}>${t('save')}</button>`}>
    ${isNew?html`<label>${t('stUser')}</label><input class="ltr" value=${u} onInput=${e=>setU(e.target.value)} autocomplete="off"/>`:html`<div class="k">${m.username}</div>`}
    <label>${t('stPass')}</label><input class="ltr" type="password" placeholder=${isNew?'':t('stPassKeep')} value=${pw} onInput=${e=>setPw(e.target.value)} autocomplete="new-password"/>
    <label>${t('stTg')}</label><input class="ltr" inputmode="numeric" value=${tg} onInput=${e=>setTg(e.target.value.replace(/\D/g,''))}/><div class="sub">${t('stTgHint')}</div>
    <label>${t('stRights')}</label>
    ${PERMS.map(p=>html`<label class="perm" key=${p}><input type="checkbox" checked=${ps.includes(p)} onChange=${()=>flip(p)}/><span><b>${t('pm_'+p)}</b><span class="sub">${t('pm_'+p+'_d')}</span></span></label>`)}
    <div class="sub" style="margin-top:8px">${t('stNoMoney')}</div><//>`;
}

function AuditCard({names}){
  const [a,setA]=useState(''),[L,setL]=useState(null);
  useEffect(()=>{const f=()=>api('audit?limit=200'+(a?'&actor='+encodeURIComponent(a):''),'GET',null,true).then(x=>setL(x||[])).catch(()=>{});f();const i=setInterval(f,15000);return()=>clearInterval(i)},[a]);
  return html`<div class="card" style="margin-top:12px"><div class="row" style="justify-content:space-between;margin-bottom:10px"><b>${t('auditT')}</b>
    <select style="max-width:200px" value=${a} onChange=${e=>setA(e.target.value)}><option value="">${t('auditAll')}</option>${names.map(n=>html`<option key=${n} value=${n}>${n}</option>`)}</select></div>
    ${!L?html`<div class="sub">…</div>`:L.length?html`<div class="scroll"><table class="tbl"><thead><tr><th>${t('auditWhen')}</th><th>${t('auditWho')}</th><th>${t('auditWhat')}</th><th>${t('auditDetail')}</th></tr></thead><tbody>
      ${L.map(x=>html`<tr key=${x.id}><td style="white-space:nowrap"><bdi>${fmtDT(x.at)}</bdi></td><td><bdi class="ltr">${x.actor}</bdi></td><td><bdi class="ltr">${x.action}</bdi></td><td class="sub"><bdi>${x.detail}</bdi></td></tr>`)}</tbody></table></div>`
    :html`<div class="sub" style="padding:10px 0">${t('auditEmpty')}</div>`}</div>`;
}

function StaffPage(){
  const [L,setL]=useState(null),[m,setM]=useState(null);
  const load=()=>api('staff','GET',null,true).then(x=>setL(x||[])).catch(()=>{});
  useEffect(()=>{load()},[]);
  if(!L)return html`<div class="sub">…</div>`;
  const toggle=async s=>{try{await api('staff/'+s.id,'PUT',{enable:!s.enable});load()}catch{}};
  const del=async s=>{if(await confirmBox(t('stDelQ')))try{await api('staff/'+s.id,'DELETE');load()}catch{}};
  const names=['owner',...L.map(s=>'staff:'+s.username)];
  return html`<div class="card"><div class="row" style="margin-bottom:12px"><button class="btn pri" onClick=${()=>setM({})}>+ ${t('stNew')}</button></div>
    ${L.length?html`<div class="scroll"><table class="tbl"><thead><tr><th>${t('enabled')}</th><th>${t('user')}</th><th>${t('stRights')}</th><th>Telegram</th><th>${t('stLast')}</th><th></th></tr></thead><tbody>
      ${L.map(s=>html`<tr key=${s.id}><td><${Switch} on=${s.enable} onClick=${()=>toggle(s)}/></td><td><bdi class="ltr">${s.username}</bdi></td>
        <td><div class="row" style="gap:4px">${s.perms.map(permTag)}</div></td><td><bdi class="ltr">${s.tgUserId||'—'}</bdi></td>
        <td style="white-space:nowrap">${s.lastLogin?html`<bdi>${fmtDT(s.lastLogin)}</bdi>`:html`<span class="sub">${t('stNever')}</span>`}</td>
        <td class="row" style="flex-wrap:nowrap"><button class="btn" onClick=${()=>setM(s)}>${t('edit')}</button><button class="btn bad ghost" onClick=${()=>del(s)}>${t('del')}</button></td></tr>`)}</tbody></table></div><div class="sub" style="margin-top:8px">${t('stDisableHint')}</div>`
    :html`<div style="text-align:center;padding:26px"><div style="font-weight:600">${t('stNone')}</div><div class="sub">${t('stNoneD')}</div></div>`}</div>
    <div class="sub" style="margin:10px 2px">${t('stNoMoney')}</div>
    <${AuditCard} names=${names}/>
    ${m&&html`<${StaffModal} m=${m} onClose=${()=>setM(null)} onSaved=${()=>{setM(null);load()}}/>`}`;
}

function PassModal({onClose}){
  const [o,setO]=useState(''),[n,setN]=useState(''),[busy,setBusy]=useState(false);
  const go=async()=>{setBusy(true);try{await api('me/password','POST',{old:o,new:n});toast(t('passChanged'),'ok');onClose()}catch{}setBusy(false)};
  return html`<${Modal} title=${t('myPass')} onClose=${onClose} footer=${html`<button class="btn" onClick=${onClose}>${t('cancel')}</button><button class="btn pri" disabled=${busy||n.length<8} onClick=${go}>${t('save')}</button>`}>
    <label>${t('oldPass')}</label><input class="ltr" type="password" value=${o} onInput=${e=>setO(e.target.value)} autocomplete="current-password"/>
    <label>${t('newPass')}</label><input class="ltr" type="password" value=${n} onInput=${e=>setN(e.target.value)} autocomplete="new-password"/><//>`;
}

// One site from this browser: the time until the first response headers arrive, or 0 when it failed.
// no-cors gives an opaque answer, which is all that is needed to know that TCP, TLS and HTTP worked.
async function probe(d,ms=6000){
  const t0=performance.now(),ac=new AbortController(),tm=setTimeout(()=>ac.abort(),ms);
  try{await fetch('https://'+d+'/',{mode:'no-cors',cache:'no-store',credentials:'omit',referrerPolicy:'no-referrer',signal:ac.signal});return Math.max(1,Math.round(performance.now()-t0))}
  catch{return 0}finally{clearTimeout(tm)}
}
const SNI_TRIES=3,SNI_PAR=4,SNI_MAX=40;

const verdictTag=u=>u===1?html`<span class="tag ok">${t('sniUsable')}</span>`:u===0?html`<span class="tag bad">${t('sniBad')}</span>`:html`<span class="tag">${t('sniUnknown')}</span>`;
const okPct=c=>Math.round(c.okRate*100)+'%';

function SniTable({rows,owner,reals,onUse,onDismiss,iran}){
  const [pick,setPick]=useState('');
  useEffect(()=>{if(!pick&&reals.length)setPick(String(reals[0].id))},[reals.length]);
  return html`<div class="scroll"><table class="tbl"><thead><tr><th>#</th><th></th><th>${t('sniOk')}</th><th>${t('sniRtt')}</th><th>${t('sniVerdict')}</th>${owner&&html`<th>${t('sniTesters')}</th><th>${t('sniNets')}</th>`}<th>${t('sniLast')}</th>${owner&&html`<th></th>`}</tr></thead><tbody>
    ${rows.map((c,i)=>html`<tr key=${c.domain} style=${c.dismissed?'opacity:.5':''}><td>${i+1}</td><td><bdi class="ltr">${c.domain}</bdi>${isIran(c.domain,iran)&&html` <span class="tag warnt ir-tag" title=${t('rIran')}>${t('irTag')}</span>`}</td>
      <td><span class=${'tag '+(c.okRate>=.99?'ok':c.okRate<.5?'bad':'warnt')}>${okPct(c)}</span> <span class="sub">${c.tests}×</span></td>
      <td><bdi class="ltr">${c.medianRtt?c.medianRtt+' ms':'—'}</bdi></td><td>${verdictTag(c.usable)}${c.note&&html` <span class="sub"><bdi>${c.note}</bdi></span>`}</td>
      ${owner&&html`<td><bdi class="ltr">${(c.testers||[]).join(', ')}</bdi></td><td><bdi>${(c.networks||[]).join(', ')||'—'}</bdi></td>`}
      <td style="white-space:nowrap"><bdi>${fmtDT(c.last)}</bdi></td>
      ${owner&&html`<td class="row" style="flex-wrap:nowrap">${!c.dismissed&&reals.length>0&&html`<select style="max-width:150px" value=${pick} onChange=${e=>setPick(e.target.value)}>${reals.map(r=>html`<option key=${r.id} value=${r.id}>${inbTitle(r)} :${r.port}</option>`)}</select><button class="btn pri" onClick=${()=>onUse(c,+pick)}>${t('sniUse')}</button>`}
        <button class="btn ghost" onClick=${()=>onDismiss(c)}>${t(c.dismissed?'sniUndismiss':'sniDismiss')}</button></td>`}</tr>`)}</tbody></table></div>`;
}

function SniLinks(){
  const [L,setL]=useState(null),[name,setName]=useState(''),[days,setDays]=useState('7'),[sites,setSites]=useState(''),[busy,setBusy]=useState(false);
  const load=()=>api('sni/links','GET',null,true).then(setL).catch(()=>{});
  useEffect(()=>{load()},[]);
  if(!L)return null;
  const make=async()=>{
    if(!name.trim()){toast(t('sniLinkNeedName'));return}
    setBusy(true);
    try{await api('sni/links','POST',{label:name,days:+days,domains:sites.split(/[\s,;]+/).map(x=>x.trim()).filter(Boolean)});setName('');setSites('');toast(t('sniLinkCreated'),'ok');await load()}catch{}
    setBusy(false);
  };
  const revoke=async l=>{try{await api('sni/links/'+l.id+'/revoke','POST',{revoked:!l.revoked});load()}catch{}};
  const del=async l=>{if(!await confirmBox(t('sniLinkDelQ')+'\n'+l.label))return;try{await api('sni/links/'+l.id,'DELETE');load()}catch{}};
  const stTag=l=>html`<span class=${'tag '+(l.status==='live'?'ok':'bad')}>${t({live:'sniLinkLive',expired:'sniLinkExpired',revoked:'sniLinkRevoked',full:'sniLinkFull'}[l.status])}</span>`;
  const links=L.links||[];
  return html`<div class="card" style="margin-top:12px"><b>${t('sniLinks')}</b>
    <div class="sub" style="margin:6px 0">${t('sniLinkIntro')}</div>
    <div class="fgrid">
      <div><label>${t('sniLinkName')}</label><input id="snilink-name" value=${name} maxlength="40" placeholder=${t('sniLinkNamePh')} onInput=${e=>setName(e.target.value)}/></div>
      <div><label>${t('sniLinkDays')}</label><select id="snilink-days" value=${days} onChange=${e=>setDays(e.target.value)}>${['1','3','7','14','30'].map(d=>html`<option key=${d} value=${d}>${d} ${t('sniLinkDaysN')}</option>`)}</select></div>
    </div>
    <label>${t('sniLinkSites')}</label><textarea id="snilink-sites" class="ltr" rows="3" value=${sites} placeholder=${t('sniLinkSitesPh')} onInput=${e=>setSites(e.target.value)}></textarea>
    <div class="row" style="margin-top:8px"><button class="btn pri" id="snilink-make" disabled=${busy} onClick=${make}>${t('sniLinkMake')}</button></div>
    <div class="sub" style="margin-top:8px">${t('sniLinkProxy')}</div>
    ${links.length?html`<div style="margin-top:10px;display:grid;gap:8px">${links.map(l=>html`<div class="card" key=${l.id} style="padding:10px;display:grid;gap:6px">
      <div class="row" style="justify-content:space-between"><b><bdi>${l.label}</bdi></b>${stTag(l)}</div>
      <div class="sub"><bdi>${t('sniLinkUntil')} ${fmtDT(l.expiresAt)}</bdi> · <bdi>${l.runs} ${t('sniLinkRuns')}</bdi>${l.lastAt?html` · <bdi>${t('sniLinkLast')} ${fmtDT(l.lastAt)}</bdi>`:''} · <bdi>${(l.domains||[]).length} ${t('sniRunSites')}</bdi></div>
      <input class="ltr" readonly value=${l.url} onFocus=${e=>e.target.select()}/>
      <div class="row"><button class="btn" onClick=${()=>copy(l.url)}>${t('sniLinkCopy')}</button>
        <button class="btn" onClick=${()=>copy(t('sniLinkMsg')+'\n'+l.url)}>${t('sniLinkCopyMsg')}</button>
        <button class="btn ghost" onClick=${()=>revoke(l)}>${t(l.revoked?'sniLinkUnrevoke':'sniLinkRevoke')}</button>
        <button class="btn bad" onClick=${()=>del(l)}>${t('sniLinkDel')}</button></div></div>`)}</div>`:html`<div class="sub" style="padding:10px 0">${t('sniLinkNone')}</div>`}</div>`;
}

function SniRuns(){
  const [R,setR]=useState(null);
  const load=()=>api('sni/runs','GET',null,true).then(x=>setR(x.runs||[])).catch(()=>{});
  useEffect(()=>{load();const i=setInterval(load,20000);return()=>clearInterval(i)},[]);
  if(!R)return null;
  return html`<div class="card" style="margin-top:12px"><div class="row" style="justify-content:space-between"><b>${t('sniRuns')}</b><button class="btn ghost" onClick=${load}>${t('sniRefresh')}</button></div>
    ${R.length?html`<div class="scroll" style="margin-top:8px"><table class="tbl"><thead><tr><th>${t('sniRunWhen')}</th><th>${t('sniRunWho')}</th><th>${t('sniRunNet')}</th><th>${t('sniRunSites')}</th><th>${t('sniRunOk')}</th></tr></thead><tbody>
      ${R.map((r,i)=>html`<tr key=${i} style=${r.foreign?'opacity:.6':''}><td style="white-space:nowrap"><bdi>${fmtDT(r.at)}</bdi></td><td><bdi>${r.staff}</bdi></td>
        <td><bdi>${r.isp||'—'}</bdi>${r.asn?html` <span class="sub ltr">AS${r.asn}</span>`:''}${r.foreign&&html` <span class="tag bad" title=${t('sniForeignTip')}>${t('sniForeign')}</span>`}</td>
        <td>${r.sites}</td><td><span class=${'tag '+(r.ok+r.fail&&r.ok/(r.ok+r.fail)>=.99?'ok':r.ok/Math.max(1,r.ok+r.fail)<.5?'bad':'warnt')}>${Math.round(r.ok*100/Math.max(1,r.ok+r.fail))}%</span></td></tr>`)}</tbody></table></div>`:html`<div class="sub" style="padding:10px 0">${t('sniRunNone')}</div>`}</div>`;
}

function SniPage(){
  const [S,setS]=useState(null),[isp,setIsp]=useState(ls('az_isp')||''),[txt,setTxt]=useState(''),[run,setRun]=useState(false),[prog,setProg]=useState([0,0]),[reals,setReals]=useState([]),[showDis,setShowDis]=useState(false);
  const stop=useRef(false),owner=ME.owner;
  const load=()=>api('sni','GET',null,true).then(setS).catch(()=>{});
  useEffect(()=>{if(S&&!isp&&S.detected&&S.detected.operator)setIsp(S.detected.operator)},[S&&S.detected&&S.detected.operator]);
  useEffect(()=>{load();if(owner)api('inbounds','GET',null,true).then(x=>setReals((x||[]).filter(i=>i.security==='reality'))).catch(()=>{})},[]);
  if(!S)return html`<div class="sub">…</div>`;
  const sites=()=>{const seen=new Set(),out=[];for(const l of txt.split(/[\s,;]+/)){const d=l.trim().replace(/^https?:\/\//i,'').replace(/[\/?#].*$/,'').toLowerCase();if(d&&!seen.has(d)){seen.add(d);out.push(d)}}return out};
  const start=async()=>{
    let L=sites();if(!L.length){toast(t('sniNoSites'));return}
    if(L.length>SNI_MAX){toast(t('sniMore'));L=L.slice(0,SNI_MAX)}
    ls('az_isp',isp);stop.current=false;setRun(true);setProg([0,L.length]);
    const res=[];let next=0,done=0;
    const worker=async()=>{while(!stop.current&&next<L.length){const d=L[next++];let ok=0,bad=0;const rtts=[];
      for(let k=0;k<SNI_TRIES&&!stop.current;k++){const r=await probe(d);if(r){ok++;rtts.push(r)}else bad++}
      if(ok+bad>0)res.push({domain:d,ok,fail:bad,rtts});setProg([++done,L.length])}};
    await Promise.all(Array.from({length:SNI_PAR},worker));
    if(res.length){try{await api('sni/report','POST',{isp,results:res});toast(t('sniSent'),'ok');await load()}catch{}}
    setRun(false);
  };
  const use=async(c,id)=>{if(!await confirmBox(t('sniUseQ')+'\n'+c.domain+(isIran(c.domain,S.iranSites)?'\n\n'+t('sniIranUse'):'')))return;try{await api('sni/use','POST',{domain:c.domain,inboundId:id});toast(t('sniApplied'),'ok')}catch{}};
  const dismiss=async c=>{try{await api('sni/dismiss','POST',{domain:c.domain,dismissed:!c.dismissed});load()}catch{}};
  const team=(S.team||[]).filter(c=>showDis||!c.dismissed);
  return html`<div class="card"><div class="sub" style="margin-bottom:6px">${t('sniIntro')}</div><div class="sub warn">${t('sniCaveat')}</div>
    <label>${t('sniNet')}</label><input id="sni-isp" list="sni-ops" value=${isp} placeholder=${t('sniNetPh')} maxlength="40" onInput=${e=>setIsp(e.target.value)}/>
    <datalist id="sni-ops">${(S.operators||[]).map(o=>html`<option key=${o} value=${o}/>`)}</datalist>
    ${S.detected&&S.detected.operator&&html`<div class="sub" id="sni-detected">${t('sniDetected')}: <b><bdi>${S.detected.operator}</bdi></b> <span class="ltr">AS${S.detected.asn}</span></div>`}
    ${S.detected&&S.detected.foreign&&!owner&&html`<div class="sub warn" id="sni-notiran">${t('sniNotIran')}</div>`}
    <label>${t('sniList')}</label><textarea class="ltr" rows="7" value=${txt} onInput=${e=>setTxt(e.target.value)} placeholder="www.example.com"></textarea>
    <div class="row" style="margin-top:10px"><button class="btn pri" disabled=${run} onClick=${start}>${t('sniRun')}</button>
      ${run&&html`<button class="btn bad" onClick=${()=>{stop.current=true}}>${t('sniStop')}</button>`}
      <button class="btn" disabled=${run} onClick=${()=>setTxt(S.candidates.slice(0,SNI_MAX).join('\n'))}>${t('sniLoad')}</button>
      ${prog[1]>0&&html`<span class="sub">${prog[0]} / ${prog[1]} ${t('sniProg')}</span>`}</div>
    ${prog[1]>0&&html`<div class="bar"><i style=${'width:'+(prog[1]?prog[0]/prog[1]*100:0)+'%'}></i></div>`}</div>
  <div class="card" style="margin-top:12px"><b>${t('sniMine')}</b>
    ${S.mine&&S.mine.length?html`<div style="margin-top:8px"><${SniTable} rows=${S.mine} owner=${false} reals=${[]} iran=${S.iranSites}/></div>`:html`<div class="sub" style="padding:10px 0">${t('sniNoRes')}</div>`}</div>
  ${owner&&html`<${SniLinks}/><${SniRuns}/>`}
  ${owner&&html`<div class="card" style="margin-top:12px"><div class="row" style="justify-content:space-between"><b>${t('sniTeam')}</b>
      <label class="row" style="margin:0;gap:6px"><input type="checkbox" checked=${showDis} onChange=${e=>setShowDis(e.target.checked)}/>${t('sniShowDis')}</label></div>
    <div class="sub" style="margin:6px 0 8px">${t('sniReal')}${!reals.length?' · '+t('sniNoReality'):''}</div>
    ${team.length?html`<${SniTable} rows=${team} owner=${true} reals=${reals} onUse=${use} onDismiss=${dismiss} iran=${S.iranSites}/>`:html`<div class="sub" style="padding:10px 0">${t('sniNoTeam')}</div>`}</div>`}`;
}


// ---------- Nodes (owner): other servers that run Xray for this panel ----------
const installCmd=(r)=>'bash <(curl -Ls https://raw.githubusercontent.com/medyait/azad/main/install.sh)'+(/^\d+\.\d+\.\d+$/.test(r.version||'')?' --version v'+r.version:'')+' --node-panel '+r.panel+' --node-token '+r.token+(r.secure?'':' --node-insecure');
function TokenModal({r,onClose}){
  const cmd=installCmd(r);
  return html`<${Modal} title=${t('ndInstall')+' · '+r.node.name} onClose=${onClose} wide=${true} footer=${html`<button class="btn pri" onClick=${onClose}>${t('ok')}</button>`}>
    <div class="sub warn">${t('ndTokenOnce')}</div>
    ${!r.secure&&html`<div class="sub badc" style="margin-top:6px">${t('ndNeedSsl')}</div>`}
    <label>${t('ndCmd')}</label><textarea class="ltr" rows="4" readonly value=${cmd} onFocus=${e=>e.target.select()}></textarea>
    <div class="row" style="margin-top:8px"><button class="btn" onClick=${()=>copy(cmd)}>${t('copy')}</button></div>
    <div class="sub" style="margin-top:8px">${t('ndInstallHint')}</div><//>`;
}
function NodeModal({n,onClose,onSaved,onMade}){
  const isNew=!n.id;
  const [f,setF]=useState({name:n.name||'',country:n.country||'',host:n.host||''}),[busy,setBusy]=useState(false);
  const set=(k,v)=>setF(x=>({...x,[k]:v}));
  const save=async()=>{setBusy(true);try{
    if(isNew){onMade(await api('nodes','POST',f))}else{await api('nodes/'+n.id,'PUT',{...f,enable:n.enable});toast(t('saved'),'ok');onSaved()}
  }catch{}setBusy(false)};
  return html`<${Modal} title=${t(isNew?'ndNew':'ndEdit')} onClose=${onClose} footer=${html`<button class="btn" onClick=${onClose}>${t('cancel')}</button><button class="btn pri" disabled=${busy} onClick=${save}>${t(isNew?'create':'save')}</button>`}>
    <label>${t('ndName')}</label><input value=${f.name} maxlength="40" onInput=${e=>set('name',e.target.value)}/>
    <label>${t('ndCountry')}</label><${CountrySelect} id="nd-country" value=${f.country} onChange=${v=>set('country',v)} none=${t('ccNone')}/>
    <label>${t('ndHost')}</label><input class="ltr" value=${f.host} onInput=${e=>set('host',e.target.value.trim())}/><div class="sub">${t('ndHostHint')}</div><//>`;
}
const HL={ok:'tag ok',warn:'tag warnt',bad:'tag bad',off:'tag'},HN={ok:'hOk',warn:'hWarn',bad:'hBad',off:'ndOff'};
const pctOf=(u,tt)=>tt?Math.round(100*u/tt):0;
function NodesPage(){
  const [D0,setD]=useState(null),[m,setM]=useState(null),[tok,setTok]=useState(null),[rm,setRm]=useState(null);
  const load=()=>api('nodes','GET',null,true).then(setD).catch(()=>{});
  useEffect(()=>{load();const i=setInterval(load,5000);return()=>clearInterval(i)},[]);
  if(!D0)return html`<div class="sub">…</div>`;
  const L=D0.nodes||[],ver=D0.version||'';
  const toggle=async n=>{try{await api('nodes/'+n.id,'PUT',{name:n.name,country:n.country,host:n.host,enable:!n.enable});load()}catch{}};
  const del=n=>setRm(n);
  const rot=async n=>{if(!await confirmBox(t('ndRotQ')))return;try{setTok(await api('nodes/'+n.id+'/token','POST'))}catch{}};
  const upd=async n=>{if(!await confirmBox(t('ndUpConfirm').replace('{name}',nodeName(n)).replace('{v}',ver)))return;try{await api('nodes/'+n.id+'/update','POST');toast(t('ndUpAsked'),'ok');load()}catch{}};
  const askable=L.filter(n=>n.update&&n.update.outdated&&n.update.canAsk);
  const updAll=async()=>{if(!await confirmBox(t('ndUpAllConfirm').replace('{n}',askable.length).replace('{v}',ver)))return;
    for(const n of askable){try{await api('nodes/'+n.id+'/update','POST')}catch{}}toast(t('ndUpAsked'),'ok');load()};
  const health=n=>{const h=n.health||{level:'ok',reasons:[]};
    return html`<span class=${HL[h.level]||'tag'} data-level=${h.level}>${t(HN[h.level]||'hBad')}</span>
      ${(h.reasons||[]).map(r=>html`<div class="sub" key=${r}>${t('r_'+r)}</div>`)}
      ${n.lastError&&n.enable&&html`<div class="sub badc ltr" style="max-width:260px;word-break:break-word">${n.lastError}</div>`}`};
  const res=n=>{const s=n.health&&n.health.sys;if(!s)return html`<span class="sub">—</span>`;
    return html`<div class="sub" style="line-height:1.7;white-space:nowrap"><bdi class="ltr">CPU ${Math.round(s.cpu)}% · RAM ${pctOf(s.memUsed,s.memTotal)}% · ${t('ndDisk')} ${pctOf(s.diskUsed,s.diskTotal)}%</bdi><br/><bdi class="ltr">${t('ndLoad')} ${(+s.load1||0).toFixed(2)} / ${s.cores||'?'} · ${fmtUp(s.uptime||0)}</bdi>${n.health.coreRestarts>0&&html`<br/>${t('ndRestarts')}: <bdi>${n.health.coreRestarts}</bdi>`}</div>`};
  const drain=async n=>{if(!n.drain&&!await confirmBox(t('ndDrainQ').replace('{name}',nodeName(n))))return;try{await api('nodes/'+n.id,'PUT',{name:n.name,country:n.country,host:n.host,drain:!n.drain});load()}catch{}};
  const updX=async n=>{if(!await confirmBox(t('ndXrayQ').replace('{name}',nodeName(n)).replace('{v}',n.xray.target)))return;try{await api('nodes/'+n.id+'/xray','POST');toast(t('ndUpAsked'),'ok');load()}catch{}};
  const UP={pending:'ndUpPending',downloading:'ndUpDownloading',installing:'ndUpInstalling',restarting:'ndUpRestarting'};
  const version=n=>{const u=n.update||{};
    return html`<div><bdi class="ltr">${n.agentVersion||'—'}</bdi>${u.outdated&&html` <span class="tag warnt">${t('ndOutdated')}</span>`}</div>
      <div class="sub"><bdi class="ltr">Xray ${n.xrayVersion?n.xrayVersion.replace(/ \(.*$/,'').replace(/^Xray /,''):'—'}</bdi>${n.xray&&n.xray.outdated&&html` <span class="tag warnt">${t('ndXrayDiff')}</span>`}</div>
      ${n.xray&&n.xray.outdated&&n.xray.why==='oldAgent'&&html`<div class="sub" style="max-width:240px">${t('ndXrayOld')}</div>`}
      ${n.updateTo&&UP[n.updateState]&&html`<div class="sub warn">${t(UP[n.updateState])}</div>`}
      ${!n.updateTo&&n.updateState==='failed'&&html`<div class="sub badc" style="max-width:240px;word-break:break-word">${t('ndUpFailed')} <bdi class="ltr">${n.updateError}</bdi></div>`}
      ${!n.updateTo&&n.updateState==='done'&&(n.updateKind==='xray'?!(n.xray&&n.xray.outdated):!u.outdated)&&html`<div class="sub okc">${t('ndUpDone')}</div>`}
      ${u.outdated&&!u.canAsk&&u.why&&u.why!=='busy'&&html`<div class="sub" style="max-width:240px">${t('ndWhy_'+u.why)}${u.why==='readonly'&&u.whyText?html` <bdi class="ltr">(${u.whyText})</bdi>`:''}</div>`}`};
  return html`<div class="card"><div class="row" style="margin-bottom:12px"><button class="btn pri" onClick=${()=>setM({})}>+ ${t('ndNew')}</button>
      ${askable.length>0&&html`<button class="btn" id="nodes-update-all" onClick=${updAll}>${t('ndUpdateAll').replace('{n}',askable.length)}</button>`}</div>
    ${L.length?html`<div class="scroll"><table class="tbl"><thead><tr><th>${t('enabled')}</th><th>${t('ndName')}</th><th>${t('server')}</th><th>${t('ndHealth')}</th><th>${t('ndRes')}</th><th>${t('ndVer')}</th><th>${t('ndSeen')}</th><th>${t('ndInbs')}</th><th>${t('ndClients')}</th><th></th></tr></thead><tbody>
      ${L.map(n=>html`<tr key=${n.id}><td><${Switch} on=${n.enable} onClick=${()=>toggle(n)}/></td><td><bdi>${nodeName(n)}</bdi>${n.drain&&html`<div><span class="tag warnt">${t('ndDrained')}</span></div><div class="sub" style="max-width:200px">${n.active?t('ndDrainLeft').replace('{n}',n.active)+(n.lastExpiry?' · '+t('ndDrainLast')+' '+fmtDT(n.lastExpiry):''):t('ndDrainEmpty')}</div>`}</td><td><bdi class="ltr">${n.host}</bdi></td>
        <td>${health(n)}</td><td>${res(n)}</td><td>${version(n)}</td>
        <td style="white-space:nowrap">${n.lastSeen?html`<bdi>${fmtDT(n.lastSeen)}</bdi>`:html`<span class="sub">${t('ndNever')}</span>`}</td><td>${n.inbounds}</td><td>${n.clients}</td>
        <td class="row" style="flex-wrap:wrap;min-width:220px">${n.update&&n.update.outdated&&n.update.canAsk&&html`<button class="btn pri node-update" onClick=${()=>upd(n)}>${t('ndUpdate')}</button>`}${n.xray&&n.xray.canAsk&&html`<button class="btn node-xray" onClick=${()=>updX(n)}>${t('ndXrayUp')}</button>`}<button class="btn node-drain" onClick=${()=>drain(n)}>${t(n.drain?'ndSell':'ndDrain')}</button><button class="btn" onClick=${()=>setM(n)}>${t('edit')}</button><button class="btn" onClick=${()=>rot(n)}>${t('ndRot')}</button><button class="btn bad ghost" onClick=${()=>del(n)}>${t('del')}</button></td></tr>`)}</tbody></table></div>`
    :html`<div style="text-align:center;padding:26px"><div style="font-weight:600">${t('ndNone')}</div><div class="sub">${t('ndNoneD')}</div></div>`}</div>
    <div class="sub" style="margin:10px 2px">${t('ndLimits')}</div>
    ${m&&html`<${NodeModal} n=${m} onClose=${()=>setM(null)} onSaved=${()=>{setM(null);load()}} onMade=${r=>{setM(null);setTok(r);load()}}/>`}
    ${tok&&html`<${TokenModal} r=${tok} onClose=${()=>setTok(null)}/>`}
    ${rm&&html`<${RemoveModal} title=${t('del')+' · '+nodeName(rm)} path=${'nodes/'+rm.id} gone=${i=>i.nodeId===rm.id} nodes=${L} node=${true} onClose=${()=>setRm(null)} onDone=${()=>{setRm(null);load()}}/>`}`;
}

// ---------- sellers ----------
Object.assign(D.fa,{sell:'فروشنده‌ها',slNew:'فروشندهٔ جدید',slEdit:'ویرایش فروشنده',slName:'اسم',slTg:'آیدی عددی تلگرام',slTgH:'فروشنده /id را به ربات بفرستد و عددش را بده. بدون آن پنل فروشنده ندارد، ولی لینک مشتری کار می‌کند.',slPct:'درصد از حجم فروش',slPctH:'۱۰ یعنی از هر پلن ۵۰ گیگی، ۵ گیگ به کیفش می‌رود. تغییرش روی فروش‌های قبلی اثر ندارد.',
 slBal:'موجودی کیف',slMonth:'فروش این ماه',slAll:'کل فروش',slCust:'مشتری',slLink:'کپی لینک مشتری',slDetail:'جزئیات',slGift:'کیف',slGiftT:'کیف ',slGB:'گیگابایت (برای کم کردن، عدد منفی)',slNote:'توضیح',slAlert:'وقتی فروش ماهانهٔ کسی از این مقدار (گیگ) رد شد خبرم کن؛ ۰ یعنی خاموش. ماه میلادی حساب می‌شود.',
 slNone:'هنوز فروشنده‌ای نداری',slNoneD:'برای هر نفر یک فروشنده بساز و لینک مشتری‌اش را به او بده.',slChOn:'رسیدها به کانال خصوصی می‌روند.',slChOff:'رسیدها به چت خودت می‌آیند. برای کانال: کانال خصوصی بساز، ربات را ادمین کن و یک پیام کانال را برای ربات فوروارد کن.',slChDrop:'برگرداندن به چت خودم',
 slServices:'سرویس‌ها',slCustomers:'مشتری‌های ثبت‌شده (Telegram)',slAdd:'اضافه کردن مشتری',slAddH:'برای کسی که بدون لینک آمده. فقط سفارش‌های بعدی‌اش به این فروشنده می‌رسد.',slLedger:'دفتر حساب',slK_sale:'فروش',slK_adjust:'هدیه/اصلاح',slK_spend:'مصرف از کیف',slGiftNote:'هدیه به خود مشتری را از صفحهٔ اینباندها بده (حجم یا تاریخ).',slAmount:'مبلغ (تومان)',slSold:'حجم فروخته',slChange:'تغییر کیف',slDrop:'حذف',slDropQ:'این مشتری از این فروشنده جدا شود؟ سرویس‌هایش دست نمی‌خورد.',slNoBot:'توکن بات تنظیم نشده؛ لینک مشتری ساخته نمی‌شود.'});
Object.assign(D.en,{sell:'Sellers',slNew:'New seller',slEdit:'Edit seller',slName:'Name',slTg:'Telegram numeric id',slTgH:'The seller sends /id to the bot and gives you the number. Without it there is no seller panel, but the customer link works.',slPct:'Percent of the sold volume',slPctH:'10 means every 50 GB plan puts 5 GB in the wallet. Changing it does not touch earlier sales.',
 slBal:'Wallet',slMonth:'This month',slAll:'All sales',slCust:'Customers',slLink:'Copy customer link',slDetail:'Details',slGift:'Wallet',slGiftT:'Wallet of ',slGB:'Gigabytes (negative to take away)',slNote:'Note',slAlert:'Tell me when a seller\'s sales in a month pass this many GB; 0 is off. Calendar month.',
 slNone:'No sellers yet',slNoneD:'Make one for each person and give them their customer link.',slChOn:'Receipts go to the private channel.',slChOff:'Receipts come to your own chat. For a channel: make a private channel, add the bot as admin and forward one channel post to the bot.',slChDrop:'Back to my own chat',
 slServices:'Services',slCustomers:'Bound customers (Telegram)',slAdd:'Add customer',slAddH:'For someone who came without the link. Only their later orders count for this seller.',slLedger:'Ledger',slK_sale:'Sale',slK_adjust:'Gift / correction',slK_spend:'Used from wallet',slGiftNote:'Give a gift to a customer from the Inbounds page (volume or date).',slAmount:'Amount (toman)',slSold:'Volume sold',slChange:'Wallet change',slDrop:'Remove',slDropQ:'Separate this customer from the seller? Their services are not touched.',slNoBot:'The bot token is not set, so there is no customer link.'});
const gbText=n=>money(Math.round((+n||0)/(1<<30)*100)/100)+' GB';
function SellerModal({m,onClose,onSaved}){
  const [n,setN]=useState(m.name||''),[tg,setTg]=useState(m.tgUserId?String(m.tgUserId):''),[p,setP]=useState(String(m.percent??10)),[busy,setBusy]=useState(false);
  const save=async()=>{setBusy(true);try{const body={name:n,tgUserId:+tg||0,percent:+p||0};
    await api(m.id?'sellers/'+m.id:'sellers',m.id?'PUT':'POST',body);toast(t('saved'),'ok');onSaved()}catch{}setBusy(false)};
  return html`<${Modal} title=${t(m.id?'slEdit':'slNew')} onClose=${onClose} footer=${html`<button class="btn" onClick=${onClose}>${t('cancel')}</button><button class="btn pri" id="sl-save" disabled=${busy||!n.trim()||+p>100} onClick=${save}>${t('save')}</button>`}>
    <label>${t('slName')}</label><input id="sl-name" maxlength="40" value=${n} onInput=${e=>setN(e.target.value)}/>
    <label>${t('slTg')}</label><input class="ltr" id="sl-tg" inputmode="numeric" value=${tg} onInput=${e=>setTg(e.target.value.replace(/\D/g,''))}/><div class="sub">${t('slTgH')}</div>
    <label>${t('slPct')}</label><input class="ltr" id="sl-pct" inputmode="numeric" value=${p} onInput=${e=>setP(e.target.value.replace(/\D/g,''))}/><div class="sub">${t('slPctH')}</div><//>`;
}
function WalletModal({m,onClose,onSaved}){
  const [g,setG]=useState(''),[note,setNote]=useState(''),[busy,setBusy]=useState(false);
  const save=async()=>{setBusy(true);try{await api('sellers/'+m.id+'/wallet','POST',{gb:parseInt(g,10),note});toast(t('saved'),'ok');onSaved()}catch{}setBusy(false)};
  return html`<${Modal} title=${t('slGiftT')+m.name} onClose=${onClose} footer=${html`<button class="btn" onClick=${onClose}>${t('cancel')}</button><button class="btn pri" id="sl-wsave" disabled=${busy||!parseInt(g,10)} onClick=${save}>${t('save')}</button>`}>
    <div class="k">${t('slBal')}: <bdi>${gbText(m.balance)}</bdi></div>
    <label>${t('slGB')}</label><input class="ltr" id="sl-gb" value=${g} onInput=${e=>setG(e.target.value.replace(/[^\d-]/g,''))}/>
    <label>${t('slNote')}</label><input maxlength="120" value=${note} onInput=${e=>setNote(e.target.value)}/>
    <div class="sub" style="margin-top:8px">${t('slGiftNote')}</div><//>`;
}
function SellerDetail({m,onClose,onChanged}){
  const [d,setD]=useState(null),[tg,setTg]=useState('');
  const load=()=>api('sellers/'+m.id,'GET',null,true).then(setD).catch(()=>{});
  useEffect(()=>{load()},[]);
  const add=async()=>{try{await api('sellers/'+m.id+'/customers','POST',{tgUserId:+tg});setTg('');load();onChanged()}catch{}};
  const drop=async id=>{if(await confirmBox(t('slDropQ')))try{await api('sellers/'+m.id+'/customers/'+id,'DELETE');load();onChanged()}catch{}};
  return html`<${Modal} title=${m.name} wide onClose=${onClose} footer=${html`<button class="btn" onClick=${onClose}>${t('cancel')}</button>`}>
    ${!d?html`<div class="sub">…</div>`:html`
    <b>${t('slServices')}</b>
    <div class="scroll"><table class="tbl"><tbody>${d.services.map(c=>html`<tr key=${c.id}><td><bdi>${c.note||c.email}</bdi></td><td><bdi class="ltr">${fmtB(c.used)} / ${c.totalBytes?fmtB(c.totalBytes):'∞'}</bdi></td><td><bdi class="ltr">${fmtExp(c.expiry)}</bdi></td></tr>`)}</tbody></table></div>
    <b>${t('slCustomers')}</b>
    <div class="scroll"><table class="tbl"><tbody>${d.customers.map(c=>html`<tr key=${c.tgUserId}><td><bdi class="ltr">${c.username?'@'+c.username:c.tgUserId}</bdi></td><td><button class="btn bad ghost" onClick=${()=>drop(c.tgUserId)}>${t('slDrop')}</button></td></tr>`)}</tbody></table></div>
    <div class="row"><input class="ltr" id="sl-cust" style="max-width:220px" inputmode="numeric" placeholder=${t('slTg')} value=${tg} onInput=${e=>setTg(e.target.value.replace(/\D/g,''))}/><button class="btn" id="sl-cadd" disabled=${!+tg} onClick=${add}>${t('slAdd')}</button></div>
    <div class="sub">${t('slAddH')}</div>
    <b>${t('slLedger')}</b>
    <div class="scroll"><table class="tbl"><thead><tr><th>${t('auditWhen')}</th><th>${t('auditWhat')}</th><th>${t('slSold')}</th><th>${t('slAmount')}</th><th>${t('slChange')}</th><th>${t('slNote')}</th></tr></thead><tbody>
      ${d.ledger.map(e=>html`<tr key=${e.id}><td style="white-space:nowrap"><bdi>${fmtDT(e.at)}</bdi></td><td>${t('slK_'+e.kind)}${e.kind==='sale'?' · '+e.percent+'%':''}</td><td>${e.kind==='sale'?gbText(e.soldBytes):''}</td><td>${e.kind==='sale'?money(e.amount):''}</td><td><bdi class="ltr">${(e.bytes>0?'+':'')+gbText(e.bytes)}</bdi></td><td class="sub"><bdi>${e.note}</bdi></td></tr>`)}</tbody></table></div>`}<//>`;
}
function SellersPage(){
  const [d,setD]=useState(null),[m,setM]=useState(null),[w,setW]=useState(null),[o,setO]=useState(null),[al,setAl]=useState('');
  const load=()=>api('sellers','GET',null,true).then(x=>{setD(x);setAl(String(x.alertGb))}).catch(()=>{});
  useEffect(()=>{load()},[]);
  if(!d)return html`<div class="sub">…</div>`;
  const run=async f=>{try{await f();load()}catch{}};
  const L=d.sellers;
  return html`<div class="card"><div class="row" style="margin-bottom:12px"><button class="btn pri" id="sl-new" onClick=${()=>setM({})}>+ ${t('slNew')}</button></div>
    ${L.length?html`<div class="scroll"><table class="tbl"><thead><tr><th>${t('enabled')}</th><th>${t('slName')}</th><th>%</th><th>${t('slBal')}</th><th>${t('slMonth')}</th><th>${t('slAll')}</th><th>${t('slCust')}</th><th></th></tr></thead><tbody>
      ${L.map(s=>html`<tr key=${s.id}><td><${Switch} on=${s.enable} onClick=${()=>run(()=>api('sellers/'+s.id,'PUT',{enable:!s.enable}))}/></td><td><bdi>${s.name}</bdi></td><td>${s.percent}</td><td><bdi>${gbText(s.balance)}</bdi></td>
        <td style="white-space:nowrap">${s.monthSales} · <bdi>${gbText(s.monthBytes)}</bdi> · ${money(s.monthAmount)}</td><td style="white-space:nowrap">${s.sales} · <bdi>${gbText(s.soldBytes)}</bdi> · ${money(s.amount)}</td><td>${s.customers}</td>
        <td><div class="row" style="flex-wrap:nowrap"><button class="btn sl-detail" onClick=${()=>setO(s)}>${t('slDetail')}</button><button class="btn sl-wallet" onClick=${()=>setW(s)}>${t('slGift')}</button>${s.link&&html`<button class="btn sl-link" onClick=${()=>copy(s.link)}>${t('slLink')}</button>`}<button class="btn" onClick=${()=>setM(s)}>${t('edit')}</button></div></td></tr>`)}</tbody></table></div>
      ${!L[0].link&&html`<div class="sub">${t('slNoBot')}</div>`}`
    :html`<div style="text-align:center;padding:26px"><div style="font-weight:600">${t('slNone')}</div><div class="sub">${t('slNoneD')}</div></div>`}</div>
    <div class="card" style="margin-top:12px"><label>${t('slAlert')}</label><div class="row"><input class="ltr" id="sl-alert" style="max-width:140px" inputmode="numeric" value=${al} onInput=${e=>setAl(e.target.value.replace(/\D/g,''))}/><button class="btn" id="sl-asave" onClick=${()=>run(async()=>{await api('seller-alert','POST',{gb:+al||0});toast(t('saved'),'ok')})}>${t('save')}</button></div></div>
    <div class="card" style="margin-top:12px"><div>${t(d.receiptChannel?'slChOn':'slChOff')}</div>${d.receiptChannel&&html`<button class="btn" id="sl-chdrop" style="margin-top:8px" onClick=${()=>run(()=>api('receipt-channel','DELETE'))}>${t('slChDrop')}</button>`}</div>
    ${m&&html`<${SellerModal} m=${m} onClose=${()=>setM(null)} onSaved=${()=>{setM(null);load()}}/>`}
    ${w&&html`<${WalletModal} m=${w} onClose=${()=>setW(null)} onSaved=${()=>{setW(null);load()}}/>`}
    ${o&&html`<${SellerDetail} m=${o} onClose=${()=>setO(null)} onChanged=${load}/>`}`;
}

const PAGES={dash:Dashboard,inb:Inbounds,nodes:NodesPage,onl:OnlinePage,ord:OrdersPage,sell:SellersPage,sni:SniPage,adb:AdPage,plan:PlansPage,staff:StaffPage,warp:WarpPage,set:SettingsPage};
// what a team member may open; every page not listed here is for the owner only
const NEED={dash:'view',inb:'view',onl:'view',sni:'sni'};
const allowed=k=>ME.owner||(NEED[k]!==undefined&&can(NEED[k]));
const firstPage=()=>Object.keys(PAGES).find(allowed)||'dash';
const useHash=()=>{const g=()=>(location.hash.slice(2)||'dash');const [h,setH]=useState(g());useEffect(()=>{const f=()=>setH(g());addEventListener('hashchange',f);return()=>removeEventListener('hashchange',f)},[]);return PAGES[h]&&allowed(h)?h:firstPage()};

// one broken page must not take the whole panel with it: without this, an error while drawing stops every later redraw
function Safe({page:Page}){
  const [err,reset]=useErrorBoundary();
  if(err)return html`<div class="card warn" id="page-crash"><b>${t('crashT')}</b><div class="sub ltr" style="margin:6px 0 10px">${String(err&&err.message||err)}</div><button class="btn" onClick=${reset}>${t('crashRetry')}</button></div>`;
  return html`<${Page}/>`;
}

function Shell({rerender}){
  const page=useHash(),[open,setOpen]=useState(false),[pw,setPw]=useState(false),Page=PAGES[page];
  const logout=async()=>{try{await api('logout','POST',null,true)}catch{}setAuthed(false)};
  const pref=(k,v)=>{setPref(k,v);rerender()};
  return html`<div class="app"><aside class=${'side'+(open?' open':'')}>
    <div class="brand"><img src="logo.svg" alt=""/>Azad</div>
    ${!ME.owner&&html`<div class="sub" style="margin:-6px 4px 8px"><bdi class="ltr">${ME.name}</bdi></div>`}
    <nav class="nav">${Object.keys(PAGES).filter(allowed).map(k=>html`<a key=${k} class=${k===page?'on':''} href=${'#/'+k} onClick=${()=>setOpen(false)}>${t(k)}</a>`)}</nav>
    <div class="grow"></div>
    <div class="row"><${ThemePick} id="theme-pick" pref=${pref}/>
      <button class="btn" onClick=${()=>pref('lang',lang==='fa'?'en':'fa')}>${t('lang')}</button></div>
    ${!ME.owner&&html`<button class="btn" style="margin-top:6px" onClick=${()=>setPw(true)}>${t('myPass')}</button>`}
    <button class="btn" style="margin-top:6px" onClick=${logout}>${t('logout')}</button><${Credit}/></aside>
    <main class="main"><div class="top"><button class="btn" onClick=${()=>setOpen(!open)}>☰</button><b>${t(page)}</b></div>
      <h2 style="margin:0 0 14px">${t(page)}</h2><${Safe} key=${page} page=${Page}/></main>${pw&&html`<${PassModal} onClose=${()=>setPw(false)}/>`}</div>`;
}

function Root(){
  const [authed,setA]=useState(null),[toasts,setT]=useState([]),[dlg,setDlg]=useState(null),[su,setSu]=useState(null),[,tick]=useState(0);
  setAuthed=setA;
  pushToast=(m,kind)=>{const id=Math.random();setT(x=>[...x,{id,m,kind}]);setTimeout(()=>setT(x=>x.filter(i=>i.id!==id)),5000)};
  askConfirm=m=>new Promise(res=>setDlg({m,res}));
  askSudo=need2fa=>new Promise(res=>setSu({need2fa,res}));
  const enter=()=>api('me','GET',null,true).then(m=>{ME={name:m.name,owner:!!m.owner,perms:m.perms||[]};if(!allowed((location.hash.slice(2)||'dash')))location.hash='#/'+firstPage();setA(true)}).catch(()=>setA(false));
  useEffect(()=>{enter()},[]);
  const close=v=>{dlg.res(v);setDlg(null)};
  return html`${authed===null?null:authed?html`<${Shell} rerender=${()=>tick(n=>n+1)}/>`:html`<${Login} onDone=${enter} rerender=${()=>tick(n=>n+1)}/>`}
    ${dlg&&html`<${Modal} title=${t('ok')} onClose=${()=>close(false)} footer=${html`<button class="btn" onClick=${()=>close(false)}>${t('cancel')}</button><button class="btn pri" onClick=${()=>close(true)}>${t('ok')}</button>`}>${dlg.m}<//>`}
    ${su&&html`<${SudoBox} need2fa=${su.need2fa} done=${v=>{su.res(v);setSu(null)}}/>`}
    <div class="toasts">${toasts.map(x=>html`<div key=${x.id} class=${'toast '+(x.kind==='ok'?'ok':'')}>${x.m}</div>`)}</div>`;
}
applyPrefs();
render(html`<${Root}/>`,document.getElementById('root'));
