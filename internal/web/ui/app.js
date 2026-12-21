import {html,render,useState,useEffect,useRef} from './vendor/preact-htm.js';

// ---------- prefs & i18n ----------
const ls=(k,v)=>{try{return v===undefined?localStorage.getItem(k):localStorage.setItem(k,v)}catch{return null}};
let lang=ls('az_lang')||'fa', theme=ls('az_theme')||'dark';
const D={
 fa:{dash:'داشبورد',inb:'اینباندها',plan:'پلن‌ها',ord:'سفارش‌ها',warp:'WARP',set:'تنظیمات',logout:'خروج',login:'ورود',user:'نام کاربری',pass:'رمز عبور',
  net:'ارتباط با سرور برقرار نشد',cancel:'انصراف',ok:'تأیید',xray:'Xray',running:'در حال اجرا',stopped:'متوقف',inbounds:'اینباندها',clients:'کاربران',
  active:'فعال',review:'سفارش در انتظار بررسی',up:'آپلود',down:'دانلود',restart:'ری‌استارت Xray',restartQ:'Xray ری‌استارت شود؟ اتصال کاربران چند ثانیه قطع میشود.',
  restarted:'Xray ری‌استارت شد',cpu:'CPU',ram:'RAM',disk:'فضای دیسک',load:'بار سیستم',cores:'هسته',free:'آزاد',speed:'سرعت شبکه',online:'کاربر آنلاین',uptime:'آپتایم سرور',xrayMem:'رم Xray',traffic:'ترافیک کل کاربران',soon:'این بخش هنوز به UI جدید منتقل نشده.',legacy:'باز کردن پنل قدیمی',theme:'تم',lang:'English',ads:'بلاک تبلیغات',adsHint:'دامنه‌های تبلیغاتی و ردیاب در سرور مسدود میشن و حجم کاربر مصرف نمیشه.',adOn:'بلاک تبلیغات روشن شد',adOff:'بلاک تبلیغات خاموش شد',sent:'ارسال / دریافت',usage:'مصرف کل',totInb:'تعداد اینباند',addInb:'افزودن اینباند',addCl:'افزودن کاربر',search:'جستجو',remark:'نام',port:'پورت',clientsC:'کاربران',expiry:'انقضا',edit:'ویرایش',del:'حذف',delInbQ:'این اینباند و همه‌ی کاربرانش حذف شود؟',delClQ:'این کاربر حذف شود؟',save:'ذخیره',email:'ایمیل / نام',gb:'حجم (GB، ۰ = نامحدود)',days:'روز (۰ = بدون انقضا)',expDate:'تاریخ انقضا (خالی = نامحدود)',inbound:'اینباند',link:'لینک اتصال',sub:'لینک ساب‌اسکریپشن',copy:'کپی',copied:'کپی شد',noClients:'کاربری وجود ندارد',nextPhase:'ساخت و ویرایش اینباند (با پریست) در مرحله‌ی بعد اضافه میشود؛ فعلاً از پنل قدیمی استفاده کن.',saved:'ذخیره شد',enabled:'فعال'},
 en:{dash:'Dashboard',inb:'Inbounds',plan:'Plans',ord:'Orders',warp:'WARP',set:'Settings',logout:'Log out',login:'Log in',user:'Username',pass:'Password',
  net:'Could not reach the server',cancel:'Cancel',ok:'OK',xray:'Xray',running:'Running',stopped:'Stopped',inbounds:'Inbounds',clients:'Clients',
  active:'active',review:'Orders awaiting review',up:'Upload',down:'Download',restart:'Restart Xray',restartQ:'Restart Xray? Clients disconnect for a few seconds.',
  restarted:'Xray restarted',cpu:'CPU',ram:'RAM',disk:'Storage',load:'Load average',cores:'cores',free:'free',speed:'Network speed',online:'Users online',uptime:'Server uptime',xrayMem:'Xray memory',traffic:'Total user traffic',soon:'This page has not been moved to the new UI yet.',legacy:'Open the old panel',theme:'Theme',lang:'فارسی',ads:'Ad blocker',adsHint:'Ad and tracker domains are blocked on the server, so they never use client traffic.',adOn:'Ad blocker enabled',adOff:'Ad blocker disabled',sent:'Sent / Received',usage:'Total usage',totInb:'Total inbounds',addInb:'Add inbound',addCl:'Add client',search:'Search',remark:'Remark',port:'Port',clientsC:'Clients',expiry:'Expiry',edit:'Edit',del:'Delete',delInbQ:'Delete this inbound and all of its clients?',delClQ:'Delete this client?',save:'Save',email:'Email / name',gb:'Quota (GB, 0 = unlimited)',days:'Days (0 = no expiry)',expDate:'Expiry date (empty = never)',inbound:'Inbound',link:'Connection link',sub:'Subscription link',copy:'Copy',copied:'Copied',noClients:'No clients',nextPhase:'Creating and editing inbounds (with presets) arrives in the next step; use the old panel for now.',saved:'Saved',enabled:'Enabled'}};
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
const t=k=>(D[lang]&&D[lang][k])||D.en[k]||k;
const applyPrefs=()=>{const r=document.documentElement;r.lang=lang;r.dir=lang==='fa'?'rtl':'ltr';r.dataset.theme=theme};
const fmtB=n=>{n=+n||0;const u=['B','KB','MB','GB','TB'];let i=0;while(n>=1024&&i<4){n/=1024;i++}return n.toFixed(i?2:0)+' '+u[i]};

// ---------- toast / confirm (module-level hooks set by <Root>) ----------
let pushToast=()=>{}, askConfirm=()=>Promise.resolve(false), setAuthed=()=>{};
const toast=(m,kind='bad')=>pushToast(m,kind);
const confirmBox=m=>askConfirm(m);

// ---------- API: errors are shown as toasts, never swallowed ----------
async function api(path,method='GET',body,quiet){
  let r;
  try{r=await fetch('api/'+path,{method,credentials:'same-origin',headers:{'Content-Type':'application/json','X-Requested-With':'azad'},body:body?JSON.stringify(body):undefined})}
  catch(e){if(!quiet)toast(t('net'));throw e}
  const x=await r.text();let j={};try{j=JSON.parse(x)}catch{}
  if(r.status===401&&path!=='login'){setAuthed(false);throw new Error('unauthorized')}
  if(!r.ok){const m=j.error||x||String(r.status);if(!quiet)toast(m);throw new Error(m)}
  return j;
}

// ---------- components ----------
const Modal=({title,onClose,children,footer,wide})=>html`<div class="back" onClick=${e=>e.target===e.currentTarget&&onClose()}>
  <div class=${'modal'+(wide?' wide':'')} role="dialog" aria-modal="true"><div class="mh"><span>${title}</span><button class="btn" onClick=${onClose} aria-label="close">✕</button></div>
  <div class="mb">${children}</div>${footer&&html`<div class="mf">${footer}</div>`}</div></div>`;

function Login({onDone}){
  const [u,setU]=useState(''),[p,setP]=useState(''),[busy,setBusy]=useState(false);
  const go=async()=>{setBusy(true);try{await api('login','POST',{username:u,password:p});onDone()}catch{}setBusy(false)};
  return html`<div class="login"><div class="card"><div class="brand"><img src="logo.svg" alt=""/>Azad</div>
    <label>${t('user')}</label><input value=${u} onInput=${e=>setU(e.target.value)} autocomplete="username"/>
    <label>${t('pass')}</label><input type="password" value=${p} onInput=${e=>setP(e.target.value)} onKeyDown=${e=>e.key==='Enter'&&go()} autocomplete="current-password"/>
    <div style="margin-top:16px"><button class="btn pri" style="width:100%" disabled=${busy} onClick=${go}>${t('login')}</button></div></div></div>`;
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
  return html`<div class="grid">
    <${Meter} k=${t('cpu')} v=${y.cpu.toFixed(1)+'%'} sub=${y.cores+' '+t('cores')} d=${b.cpu} id="gc"/>
    <${Meter} k=${t('ram')} v=${pc(y.memUsed,y.memTotal).toFixed(1)+'%'} sub=${fmtB(y.memUsed)+' / '+fmtB(y.memTotal)} d=${b.mem} id="gr"/>
    <div class="card"><div class="k">${t('disk')}</div><div class="v">${pc(y.diskUsed,y.diskTotal).toFixed(1)+'%'}</div>
      <div class="sub">${fmtB(y.diskUsed)+' / '+fmtB(y.diskTotal)}</div><div class="bar"><i style=${'width:'+pc(y.diskUsed,y.diskTotal)+'%'}></i></div></div>
    <${Stat} k=${t('load')} v=${y.load1.toFixed(2)} sub=${y.load5.toFixed(2)+' · '+y.load15.toFixed(2)}/>
  </div>
  <div class="g2"><div class="card"><div class="row" style="justify-content:space-between"><span class="k">${t('speed')}</span>
      <span class="sub">↓ ${fmtB(y.nicRx)}/s · ↑ ${fmtB(y.nicTx)}/s</span></div><${Area} series=${[{d:(l.history||[]).map(p=>p.nicRx),c:'var(--pri2)'},{d:(l.history||[]).map(p=>p.nicTx),c:'var(--mut)'}]} id="gs" cls="chart"/></div>
    <div class="card"><div class="k">${t('online')}</div><div class="v">${l.onlineCount}</div>
      <div class="sub">↓ ${fmtB(l.userDownBps)}/s · ↑ ${fmtB(l.userUpBps)}/s</div>
      <div class="k" style="margin-top:14px">${t('uptime')}</div><div class="v">${fmtUp(y.uptime)}</div></div></div>
  <div class="grid" style="margin-top:12px">
    <${Stat} k=${t('xray')} v=${html`<span class=${'tag '+(s.xrayRunning?'ok':'bad')}>${s.xrayRunning?t('running'):t('stopped')}</span>`} sub=${s.xrayError||('v'+s.version+' · '+fmtB(y.xrayRss))}/>
    <${Stat} k=${t('inbounds')} v=${s.inbounds}/>
    <${Stat} k=${t('clients')} v=${s.clients} sub=${s.activeClients+' '+t('active')}/>
    <${Stat} k=${t('review')} v=${s.ordersInReview}/>
    <${Stat} k=${t('traffic')} v=${fmtB(s.up+s.down)} sub=${'↑ '+fmtB(s.up)+' · ↓ '+fmtB(s.down)}/>
  </div><${AdBlock}/><div class="row" style="margin-top:14px"><button class="btn" onClick=${restart}>${t('restart')}</button></div>`;
}

// ---------- Inbounds ----------
const GB=1073741824,nowS=()=>Date.now()/1000;
const fmtExp=e=>e?new Date(e*1000).toISOString().slice(0,10):'∞';
const lim=n=>n?fmtB(n):'∞';
const used=c=>c.up+c.down;
const alive=c=>c.enable&&(!c.expiry||c.expiry>nowS())&&(!c.totalBytes||used(c)<c.totalBytes);
const copy=async x=>{try{await navigator.clipboard.writeText(x)}catch{const a=document.createElement('textarea');a.value=x;document.body.appendChild(a);a.select();try{document.execCommand('copy')}catch{}a.remove()}toast(t('copied'),'ok')};
async function blobUrl(path){const r=await fetch('api/'+path,{credentials:'same-origin',headers:{'X-Requested-With':'azad'}});if(!r.ok)throw new Error(r.status);return URL.createObjectURL(await r.blob())}
const Bar=({c})=>html`<div class="bar sm"><i style=${'width:'+(c.totalBytes?Math.min(100,used(c)/c.totalBytes*100):0)+'%'}></i></div>`;

function ClientModal({c,inbs,defInb,onClose,onSaved}){
  const isNew=!c.id;
  const [email,setEmail]=useState(c.email||''),[inb,setInb]=useState(c.inboundId||defInb),[gb,setGb]=useState(c.totalBytes?+(c.totalBytes/GB).toFixed(2):0),
        [days,setDays]=useState(30),[date,setDate]=useState(c.expiry?fmtExp(c.expiry):'');
  const save=async()=>{
    const totalBytes=Math.round((+gb||0)*GB);
    try{
      if(isNew)await api('clients','POST',{inboundId:+inb,email:email.trim(),totalBytes,expiry:(+days>0)?Math.floor(nowS()+days*86400):0,enable:true});
      else await api('clients/'+c.id,'PUT',{...c,totalBytes,expiry:date?Math.floor(new Date(date+'T23:59:59Z')/1000):0});
      toast(t('saved'),'ok');onSaved();
    }catch{}
  };
  return html`<${Modal} title=${isNew?t('addCl'):t('edit')+' · '+c.email} onClose=${onClose} footer=${html`<button class="btn" onClick=${onClose}>${t('cancel')}</button><button class="btn pri" onClick=${save}>${t('save')}</button>`}>
    ${isNew&&html`<label>${t('email')}</label><input value=${email} onInput=${e=>setEmail(e.target.value)}/><label>${t('inbound')}</label>
      <select value=${inb} onChange=${e=>setInb(e.target.value)}>${inbs.map(i=>html`<option value=${i.id}>${i.remark} · ${i.port}</option>`)}</select>`}
    <label>${t('gb')}</label><input type="number" min="0" step="any" value=${gb} onInput=${e=>setGb(e.target.value)}/>
    ${isNew?html`<label>${t('days')}</label><input type="number" min="0" value=${days} onInput=${e=>setDays(e.target.value)}/>`
           :html`<label>${t('expDate')}</label><input type="date" value=${date} onInput=${e=>setDate(e.target.value)}/>`}<//>`;
}

function InfoModal({x,onClose}){
  const [qr,setQr]=useState('');
  useEffect(()=>{let u='';blobUrl('clients/'+x.c.id+'/qr').then(v=>{u=v;setQr(v)}).catch(()=>{});return()=>u&&URL.revokeObjectURL(u)},[]);
  const Row=({k,v})=>html`<label>${k}</label><div class="row" style="flex-wrap:nowrap"><input readonly value=${v}/><button class="btn" onClick=${()=>copy(v)}>${t('copy')}</button></div>`;
  return html`<${Modal} title=${x.c.email} onClose=${onClose}>${qr&&html`<img class="qr" src=${qr} alt="QR"/>`}<${Row} k=${t('link')} v=${x.link}/><${Row} k=${t('sub')} v=${x.sub}/><//>`;
}

// ---------- Inbound create/edit: preset step, simple form, Reality target scan ----------
const hostOf=d=>String(d||'').trim().replace(/^https?:\/\//,'').replace(/[\/?#].*$/,'').replace(/:\d+$/,'');
const PRESETS=[{id:'reality',v:{protocol:'vless',network:'tcp',security:'reality'}},{id:'ws',tls:1,v:{protocol:'vless',network:'ws',security:'tls'}},
  {id:'grpc',tls:1,v:{protocol:'vless',network:'grpc',security:'tls'}},{id:'adv',v:{protocol:'vless',network:'tcp',security:'none'}}];
const FPS=['chrome','firefox','safari','edge','random','ios','android','360','qq'];
const rsn=r=>/^no TLS 1\.3/.test(r)?t('rTls'):/^no h2/.test(r)?t('rH2')+r.slice(5):r;
const KV=(k,v,c)=>html`<dt>${k}</dt><dd class=${c||''}><bdi>${v}</bdi></dd>`;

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
    ${(r.warnings||[]).map(x=>html`<div class="pad warn ltr" key=${x}>! ${x}</div>`)}</div>`;
}

function InboundModal({i,onClose,onSaved}){
  const isNew=!i.id;
  const [h,setH]=useState(null),[step,setStep]=useState(isNew?1:2),[pre,setPre]=useState(isNew?'':(i.security==='reality'?'reality':'adv')),
    [f,setF]=useState(isNew?{}:{...i}),[adv,setAdv]=useState(!isNew&&i.security!=='reality'),[busy,setBusy]=useState(''),
    [res,setRes]=useState(null),[found,setFound]=useState(null),[saving,setSaving]=useState(false),
    [sniMan,setSniMan]=useState(!isNew&&!!i.realitySni&&i.realitySni!==hostOf(i.realityDest));
  useEffect(()=>{api('inbounds/hints','GET',null,true).then(setH).catch(()=>setH({tls:false,domain:'',dest:'www.microsoft.com:443',ports:{reality:443,tls:443}}))},[]);
  const set=(k,v)=>setF(x=>({...x,[k]:v}));
  const kind=x=>x.security==='reality'?'reality':'tls';
  const pickPreset=p=>{setPre(p.id);setF({...p.v,port:h.ports[p.id==='ws'||p.id==='grpc'?'tls':'reality'],realityDest:p.id==='reality'?h.dest:'',realitySni:p.id==='reality'?hostOf(h.dest):'',fingerprint:'chrome'});
    setSniMan(false);setAdv(p.id==='adv');setRes(null);setFound(null);setStep(2)};
  const freePort=async()=>{try{const x=await api('inbounds/hints');set('port',x.ports[kind(f)])}catch{}};
  const setSec=s=>setF(x=>{const n={...x,security:s};if(s==='reality'){n.protocol='vless';if(n.network==='ws')n.network='tcp';if(!n.realityDest){n.realityDest=h.dest;n.realitySni=hostOf(h.dest)}}return n});
  const setProto=p=>setF(x=>({...x,protocol:p,...(p!=='vless'&&x.security==='reality'?{security:'none'}:{})}));
  const setNet=n=>setF(x=>({...x,network:n,...(n==='ws'&&x.security==='reality'?{security:'none'}:{})}));
  const onDest=v=>setF(x=>({...x,realityDest:v,...(sniMan?{}:{realitySni:hostOf(v)})}));
  const doScan=async()=>{if(busy)return;setBusy('scan');setRes(null);try{const r=await api('reality/scan','POST',{targets:[f.realityDest||''],sni:f.realitySni||''});setRes(r.results[0])}catch{}setBusy('')};
  const doFind=async()=>{if(busy)return;setBusy('find');setFound(null);try{const r=await api('reality/scan','POST',{find:true});setFound({list:r.results||[],scanned:r.scanned})}catch{}setBusy('')};
  const pick=r=>{setF(x=>({...x,realityDest:r.host+':'+r.port,realitySni:r.host}));setSniMan(false);setRes(r);setFound(null)};
  const save=async()=>{
    const port=+f.port;if(!(port>0&&port<65536)){toast(t('badPort'));return}
    const body={...f,port,enable:isNew?true:i.enable};
    if(body.security==='reality'&&body.realityDest&&!/:\d+$/.test(body.realityDest.trim()))body.realityDest=body.realityDest.trim()+':443';
    setSaving(true);
    try{const r=await api('inbounds'+(isNew?'':'/'+i.id),isNew?'POST':'PUT',body);onSaved(r,isNew)}catch{}
    setSaving(false)};
  const title=isNew?t('newInb'):t('editInb')+' · '+i.remark;
  if(!h)return html`<${Modal} title=${title} onClose=${onClose} wide=${true}><div class="sub">…</div><//>`;
  if(step===1)return html`<${Modal} title=${title} onClose=${onClose} wide=${true} footer=${html`<button class="btn" onClick=${onClose}>${t('cancel')}</button>`}>
    <div class="sub" style="margin-bottom:10px">${t('pickPreset')}</div>
    <div class="presets">${PRESETS.map(p=>{const off=p.tls&&!h.tls;return html`<button key=${p.id} class="preset" disabled=${off} onClick=${()=>pickPreset(p)}>
      <b>${t('p_'+p.id)} ${p.id==='reality'&&html`<span class="tag ok">${t('recommended')}</span>`}</b><span class="d">${t('p_'+p.id+'d')}</span>
      ${off&&html`<span class="d warn">${t('needSsl')}</span>`}</button>`})}</div><//>`;
  const reality=f.security==='reality',tlsSec=f.security==='tls',ws=f.network==='ws',grpc=f.network==='grpc';
  return html`<${Modal} title=${title} onClose=${onClose} wide=${true} footer=${html`${isNew&&html`<button class="btn" onClick=${()=>setStep(1)}>${t('back')}</button>`}
      <button class="btn" onClick=${onClose}>${t('cancel')}</button><button class="btn pri" disabled=${saving} onClick=${save}>${isNew?t('create'):t('save')}</button>`}>
    ${isNew&&html`<div class="row" style="margin-bottom:6px"><span class="sub">${t('preset')}:</span><span class="tag ok">${t('p_'+pre)}</span><button class="btn ghost" onClick=${()=>setStep(1)}>${t('change')}</button></div>`}
    <div class="fgrid"><div><label>${t('remark')}</label><input value=${f.remark||''} placeholder=${t('remarkPh')} onInput=${e=>set('remark',e.target.value)}/></div>
      <div><label>${t('port')}</label><div class="row" style="flex-wrap:nowrap"><input class="ltr" type="number" min="1" max="65535" value=${f.port||''} onInput=${e=>set('port',e.target.value)}/>
        <button class="btn" onClick=${freePort}>${t('freePort')}</button></div></div></div>
    ${reality&&html`<label>${t('dest')}</label>
      <div class="row" style="flex-wrap:nowrap"><input class="ltr" value=${f.realityDest||''} placeholder="www.microsoft.com:443" onInput=${e=>onDest(e.target.value)} onKeyDown=${e=>e.key==='Enter'&&doScan()}/>
        <button class="btn" disabled=${!!busy} onClick=${doScan}>${busy==='scan'?t('scanning'):t('scan')}</button></div>
      <div class="row" style="margin-top:6px"><button class="btn" disabled=${!!busy} onClick=${doFind}>${busy==='find'?t('scanning'):t('findTargets')}</button></div>
      <div class="sub" style="margin-top:4px">${t('scanHint')}</div>
      ${res&&html`<${ScanCard} r=${res}/>`}
      ${found&&html`<div class="res"><div class="hd"><span>${t('found')} · ${found.list.length}/${found.scanned}</span><button class="btn ghost" onClick=${()=>setFound(null)}>✕</button></div>
        ${found.list.length?html`<table class="tbl"><tbody>${found.list.map(r=>html`<tr key=${r.host+r.port}><td class="ltr">${r.host}</td><td class="ltr">${r.latencyMs} ms</td>
          <td><span class="tag ok">TLS 1.3 · h2</span></td><td><button class="btn" onClick=${()=>pick(r)}>${t('useIt')}</button></td></tr>`)}</tbody></table>`:html`<div class="pad sub">${t('noneFound')}</div>`}</div>`}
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
    </div>`}<//>`;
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
  const [inb,setInb]=useState(null),[cl,setCl]=useState([]),[open,setOpen]=useState({}),[q,setQ]=useState(''),[edit,setEdit]=useState(null),[info,setInfo]=useState(null),[ie,setIe]=useState(null);
  const load=()=>Promise.all([api('inbounds'),api('clients')]).then(([a,b])=>{setInb(a||[]);setCl(b||[])}).catch(()=>{});
  useEffect(()=>{load()},[]);
  if(!inb)return html`<div class="sub">…</div>`;
  const of=id=>cl.filter(c=>c.inboundId===id),tot=cl.reduce((a,c)=>({u:a.u+c.up,d:a.d+c.down}),{u:0,d:0}),ql=q.trim().toLowerCase();
  const rows=inb.filter(i=>!ql||(i.remark+' '+i.port).toLowerCase().includes(ql)||of(i.id).some(c=>c.email.toLowerCase().includes(ql)));
  const run=async f=>{try{await f();load()}catch{}};
  const delInb=async i=>{if(await confirmBox(t('delInbQ')))run(()=>api('inbounds/'+i.id,'DELETE'))};
  const delCl=async c=>{if(await confirmBox(t('delClQ')))run(()=>api('clients/'+c.id,'DELETE'))};
  const show=c=>run(async()=>{const x=await api('clients/'+c.id+'/links');setInfo({c,...x})});
  const savedInb=async(r,isNew)=>{setIe(null);await load();if(isNew&&r&&r.id){toast(t('created'),'ok');setEdit({inboundId:r.id})}else toast(t('saved'),'ok')};
  return html`<div class="grid" style="margin-bottom:12px">
    <${Stat} k=${t('sent')} v=${html`<span class="ltr">${'↑ '+fmtB(tot.u)+' / ↓ '+fmtB(tot.d)}</span>`}/><${Stat} k=${t('usage')} v=${fmtB(tot.u+tot.d)}/><${Stat} k=${t('totInb')} v=${inb.length}/></div>
  <div class="card"><div class="row" style="margin-bottom:12px"><button class="btn pri" onClick=${()=>setIe({})}>+ ${t('addInb')}</button>
    <button class="btn" disabled=${!inb.length} onClick=${()=>setEdit({})}>+ ${t('addCl')}</button>
    <input style="max-width:220px" placeholder=${t('search')} value=${q} onInput=${e=>setQ(e.target.value)}/></div>
  <div class="scroll"><table class="tbl"><thead><tr><th></th><th>ID</th><th>${t('enabled')}</th><th>${t('remark')}</th><th>${t('port')}</th><th>Protocol</th><th>${t('clientsC')}</th><th>${t('usage')}</th><th></th></tr></thead><tbody>
  ${rows.map(i=>{const cs=of(i.id),on=open[i.id];return html`<tr key=${'a'+i.id}>
    <td><button class="btn ghost" onClick=${()=>setOpen({...open,[i.id]:!on})}>${on?'▾':'▸'}</button></td><td>${i.id}</td>
    <td><${Switch} on=${i.enable} onClick=${()=>run(()=>api('inbounds/'+i.id,'PUT',{...i,enable:!i.enable}))}/></td><td>${i.remark}</td><td>${i.port}</td>
    <td><span class="tag">${i.protocol}</span> <span class="tag ok">${i.network}</span> <span class="tag">${i.security}</span></td>
    <td>${cs.length} <span class="sub">(${cs.filter(alive).length} ${t('active')})</span></td><td>${fmtB(cs.reduce((a,c)=>a+used(c),0))}</td>
    <td class="row" style="flex-wrap:nowrap"><button class="btn" onClick=${()=>setEdit({inboundId:i.id})} title=${t('addClHere')}>+</button><button class="btn" onClick=${()=>setIe(i)}>${t('edit')}</button><button class="btn bad ghost" onClick=${()=>delInb(i)}>${t('del')}</button></td></tr>
    ${on&&html`<tr key=${'b'+i.id}><td></td><td colspan="8" class="sub-row">${cs.length?html`<table class="tbl in"><tbody>${cs.map(c=>html`<tr key=${c.id}>
      <td><${Switch} on=${c.enable} onClick=${()=>run(()=>api('clients/'+c.id,'PUT',{...c,enable:!c.enable}))}/></td>
      <td>${c.email}${!alive(c)&&c.enable&&html` <span class="tag bad">!</span>`}</td><td style="min-width:150px">${fmtB(used(c))} / ${lim(c.totalBytes)}<${Bar} c=${c}/></td>
      <td>${fmtExp(c.expiry)}</td><td class="row" style="flex-wrap:nowrap"><button class="btn" onClick=${()=>show(c)}>QR</button><button class="btn" onClick=${()=>setEdit(c)}>${t('edit')}</button><button class="btn bad ghost" onClick=${()=>delCl(c)}>${t('del')}</button></td></tr>`)}</tbody></table>`:html`<span class="sub">${t('noClients')}</span>`}</td></tr>`}`})}
  </tbody></table></div></div>
  ${!inb.length&&html`<div class="card" style="text-align:center;margin-top:12px;padding:28px"><div style="font-size:16px;font-weight:600">${t('noInb')}</div><div class="sub" style="margin:6px 0 14px">${t('noInbD')}</div><button class="btn pri" onClick=${()=>setIe({})}>+ ${t('addInb')}</button></div>`}
  ${ie&&html`<${InboundModal} i=${ie} onClose=${()=>setIe(null)} onSaved=${savedInb}/>`}
  ${edit&&html`<${ClientModal} c=${edit} inbs=${inb} defInb=${inb[0]&&inb[0].id} onClose=${()=>setEdit(null)} onSaved=${()=>{setEdit(null);load()}}/>`}
  ${info&&html`<${InfoModal} x=${info} onClose=${()=>setInfo(null)}/>`}`;
}

const Soon=()=>html`<div class="card"><p>${t('soon')}</p><a class="btn" href="legacy.html">${t('legacy')}</a></div>`;
const PAGES={dash:Dashboard,inb:Inbounds,adb:AdPage,plan:Soon,ord:Soon,warp:Soon,set:Soon};
const useHash=()=>{const g=()=>(location.hash.slice(2)||'dash');const [h,setH]=useState(g());useEffect(()=>{const f=()=>setH(g());addEventListener('hashchange',f);return()=>removeEventListener('hashchange',f)},[]);return PAGES[h]?h:'dash'};

function Shell({rerender}){
  const page=useHash(),[open,setOpen]=useState(false),Page=PAGES[page];
  const logout=async()=>{try{await api('logout','POST',null,true)}catch{}setAuthed(false)};
  const pref=(k,v)=>{if(k==='lang'){lang=v;ls('az_lang',v)}else{theme=v;ls('az_theme',v)}applyPrefs();rerender()};
  return html`<div class="app"><aside class=${'side'+(open?' open':'')}>
    <div class="brand"><img src="logo.svg" alt=""/>Azad</div>
    <nav class="nav">${Object.keys(PAGES).map(k=>html`<a key=${k} class=${k===page?'on':''} href=${'#/'+k} onClick=${()=>setOpen(false)}>${t(k)}</a>`)}</nav>
    <div class="grow"></div>
    <div class="row"><button class="btn" onClick=${()=>pref('theme',theme==='dark'?'light':'dark')}>${theme==='dark'?'☀':'☾'}</button>
      <button class="btn" onClick=${()=>pref('lang',lang==='fa'?'en':'fa')}>${t('lang')}</button></div>
    <button class="btn" style="margin-top:6px" onClick=${logout}>${t('logout')}</button></aside>
    <main class="main"><div class="top"><button class="btn" onClick=${()=>setOpen(!open)}>☰</button><b>${t(page)}</b></div>
      <h2 style="margin:0 0 14px">${t(page)}</h2><${Page}/></main></div>`;
}

function Root(){
  const [authed,setA]=useState(null),[toasts,setT]=useState([]),[dlg,setDlg]=useState(null),[,tick]=useState(0);
  setAuthed=setA;
  pushToast=(m,kind)=>{const id=Math.random();setT(x=>[...x,{id,m,kind}]);setTimeout(()=>setT(x=>x.filter(i=>i.id!==id)),5000)};
  askConfirm=m=>new Promise(res=>setDlg({m,res}));
  useEffect(()=>{api('status','GET',null,true).then(()=>setA(true)).catch(()=>setA(false))},[]);
  const close=v=>{dlg.res(v);setDlg(null)};
  return html`${authed===null?null:authed?html`<${Shell} rerender=${()=>tick(n=>n+1)}/>`:html`<${Login} onDone=${()=>setA(true)}/>`}
    ${dlg&&html`<${Modal} title=${t('ok')} onClose=${()=>close(false)} footer=${html`<button class="btn" onClick=${()=>close(false)}>${t('cancel')}</button><button class="btn pri" onClick=${()=>close(true)}>${t('ok')}</button>`}>${dlg.m}<//>`}
    <div class="toasts">${toasts.map(x=>html`<div key=${x.id} class=${'toast '+(x.kind==='ok'?'ok':'')}>${x.m}</div>`)}</div>`;
}
applyPrefs();
render(html`<${Root}/>`,document.getElementById('root'));
