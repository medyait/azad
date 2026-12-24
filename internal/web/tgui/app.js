// Azad Telegram mini app. No Telegram SDK is loaded: the launch data is read from the URL Telegram opens,
// and the few events we need (ready, expand, close) are posted the same way the SDK does it.
import {html,render,useState,useEffect,useRef} from '../vendor/preact-htm.js';

// ---------- Telegram bridge ----------
const hashParams=new URLSearchParams(location.hash.slice(1));
const store=(k,v)=>{try{return v===undefined?sessionStorage.getItem(k):sessionStorage.setItem(k,v)}catch{return null}};
const ls=(k,v)=>{try{return v===undefined?localStorage.getItem(k):localStorage.setItem(k,v)}catch{return null}};
const INIT=hashParams.get('tgWebAppData')||(window.Telegram&&window.Telegram.WebApp&&window.Telegram.WebApp.initData)||store('az_init')||'';
if(INIT)store('az_init',INIT);
function postEvent(name,data){
  try{
    if(window.TelegramWebviewProxy&&window.TelegramWebviewProxy.postEvent)window.TelegramWebviewProxy.postEvent(name,JSON.stringify(data||{}));
    else if(window.parent&&window.parent!==window)window.parent.postMessage(JSON.stringify({eventType:name,eventData:data||{}}),'*');
  }catch{}
}
try{
  const th=JSON.parse(hashParams.get('tgWebAppThemeParams')||'{}'),r=document.documentElement.style;
  const m={bg_color:'--tg-bg',secondary_bg_color:'--tg-card',text_color:'--tg-tx',hint_color:'--tg-hint',button_color:'--tg-btn',button_text_color:'--tg-btn-tx'};
  for(const k in m)if(/^#[0-9a-f]{3,8}$/i.test(th[k]||''))r.setProperty(m[k],th[k]);
}catch{}
postEvent('web_app_ready');postEvent('web_app_expand');

// ---------- i18n ----------
let lang=ls('az_tg_lang')||'fa';
const D={
 fa:{svc:'سرویس‌ها',buy:'خرید',help:'پشتیبانی',adm:'مدیریت',noSvc:'هنوز سرویسی نداری',noSvcD:'از تب «خرید» یک پلن انتخاب کن.',active:'فعال',off:'غیرفعال',
  used:'مصرف',of:'از',unl:'نامحدود',exp:'انقضا',never:'بدون انقضا',daysLeft:'روز مانده',expired:'منقضی',devices:'دستگاه هم‌زمان',link:'لینک اشتراک',copy:'کپی',copied:'کپی شد',qr:'QR',renew:'تمدید',
  plans:'پلن‌ها',noPlans:'فعلاً پلنی برای فروش نیست',gb:'گیگ',days:'روز',toman:'تومان',order:'ثبت سفارش',orderSent:'سفارش ثبت شد',orderNo:'شماره سفارش',amount:'مبلغ',
  payHow:'پرداخت را انجام بده و عکس رسید را در چت ربات بفرست. راهنما در چت هم فرستاده شد.',backChat:'برگشت به چت',myOrders:'سفارش‌های اخیر',
  st_pending:'در انتظار رسید',st_review:'در بررسی',st_processing:'در حال تحویل',st_delivered:'تحویل شد',st_rejected:'رد شد',st_cancelled:'لغو شد',
  supportT:'پشتیبانی',supportD:'برای صحبت با پشتیبان، برگرد به چت ربات و دکمه‌ی «پشتیبانی» را بزن.',
  notTg:'این صفحه فقط داخل تلگرام کار می‌کند. از دکمه‌ی مینی‌اپ ربات بازش کن.',expiredSess:'نشست تمام شد. مینی‌اپ را ببند و دوباره از ربات باز کن.',net:'ارتباط برقرار نشد',
  overview:'نمای کلی',orders:'سفارش‌ها',clients:'کاربران',online:'آنلاین‌ها',xray:'Xray',running:'روشن',stopped:'خاموش',total:'کل کاربران',activeC:'فعال',inReview:'سفارش در بررسی',onlineNow:'آنلاین الان',ips:'آی‌پی',blocked:'بلاک‌شده',
  approve:'تأیید',reject:'رد',sure:'مطمئنی؟',noOrders:'سفارشی در انتظار نیست',search:'جستجو',newSvc:'سرویس جدید',name:'نام (اختیاری)',gbf:'حجم (گیگ، ۰ = نامحدود)',daysf:'مدت (روز، ۰ = نامحدود)',limitf:'سقف دستگاه (۰ = نامحدود)',
  create:'ساخت',cancel:'انصراف',created:'ساخته شد',reset:'ریست مصرف',plus30:'+۳۰ روز',nobody:'الان کسی آنلاین نیست',saved:'ذخیره شد',noInbound:'اینباند فعالی وجود ندارد؛ از پنل بساز.',more:'نمایش بیشتر',
  renewFor:'تمدید سرویس',enableB:'فعال‌سازی',disableB:'غیرفعال‌سازی',limitShort:'سقف دستگاه',tgUser:'کاربر تلگرام'},
 en:{svc:'Services',buy:'Buy',help:'Support',adm:'Admin',noSvc:'You have no service yet',noSvcD:'Pick a plan in the Buy tab.',active:'Active',off:'Inactive',
  used:'Used',of:'of',unl:'Unlimited',exp:'Expires',never:'No expiry',daysLeft:'days left',expired:'Expired',devices:'devices at once',link:'Subscription link',copy:'Copy',copied:'Copied',qr:'QR',renew:'Renew',
  plans:'Plans',noPlans:'No plans for sale right now',gb:'GB',days:'days',toman:'Toman',order:'Place order',orderSent:'Order placed',orderNo:'Order number',amount:'Amount',
  payHow:'Pay, then send the receipt photo in the bot chat. The instructions were also sent to the chat.',backChat:'Back to chat',myOrders:'Recent orders',
  st_pending:'Waiting for receipt',st_review:'In review',st_processing:'Delivering',st_delivered:'Delivered',st_rejected:'Rejected',st_cancelled:'Cancelled',
  supportT:'Support',supportD:'To talk to support, go back to the bot chat and press Support.',
  notTg:'This page only works inside Telegram. Open it from the bot\'s mini app button.',expiredSess:'Session expired. Close the mini app and open it again from the bot.',net:'Could not reach the server',
  overview:'Overview',orders:'Orders',clients:'Users',online:'Online',xray:'Xray',running:'Running',stopped:'Stopped',total:'All users',activeC:'Active',inReview:'Orders in review',onlineNow:'Online now',ips:'IPs',blocked:'Blocked',
  approve:'Approve',reject:'Reject',sure:'Sure?',noOrders:'No orders waiting',search:'Search',newSvc:'New service',name:'Name (optional)',gbf:'Traffic (GB, 0 = unlimited)',daysf:'Duration (days, 0 = unlimited)',limitf:'Device limit (0 = unlimited)',
  create:'Create',cancel:'Cancel',created:'Created',reset:'Reset usage',plus30:'+30 days',nobody:'Nobody is online right now',saved:'Saved',noInbound:'No enabled inbound; create one in the panel.',more:'Show more',
  renewFor:'Renew service',enableB:'Enable',disableB:'Disable',limitShort:'Device limit',tgUser:'Telegram user'}
};
const t=k=>(D[lang]&&D[lang][k])||D.en[k]||k;
const setDir=()=>{document.documentElement.lang=lang;document.documentElement.dir=lang==='fa'?'rtl':'ltr'};setDir();

// ---------- helpers ----------
async function api(path,method='GET',body,raw){
  const r=await fetch('api/'+path,{method,headers:{'X-Tg-Init':INIT,'Content-Type':'application/json'},body:body?JSON.stringify(body):undefined});
  if(raw&&r.ok)return r.blob();
  const x=await r.text();let j={};try{j=JSON.parse(x)}catch{}
  if(!r.ok){const e=new Error(j.error||x||String(r.status));e.status=r.status;throw e}
  return j;
}
let toastSet=null;
const toast=m=>{if(toastSet){toastSet(m);setTimeout(()=>toastSet&&toastSet(''),2600)}};
const fail=e=>{if(e&&e.status===401)toast(t('expiredSess'));else toast(e&&e.message&&e.message!=='Failed to fetch'?e.message:t('net'))};
const GB=1073741824;
const gb=b=>(b/GB).toFixed(2);
const daysLeft=e=>Math.ceil((e-Date.now()/1000)/86400);
const money=n=>String(n).replace(/\B(?=(\d{3})+(?!\d))/g,',');
async function copy(text){
  try{await navigator.clipboard.writeText(text);toast(t('copied'));return}catch{}
  try{const a=document.createElement('textarea');a.value=text;document.body.appendChild(a);a.select();document.execCommand('copy');a.remove();toast(t('copied'))}catch{}
}
// two-tap confirmation: the first tap arms the button for 3 seconds
function Sure({label,onGo,cls='',sm}){
  const [armed,setArmed]=useState(false);const tm=useRef(0);
  useEffect(()=>()=>clearTimeout(tm.current),[]);
  return html`<button class=${cls+(sm?' sm':'')} onClick=${()=>{if(armed){clearTimeout(tm.current);setArmed(false);onGo()}else{setArmed(true);tm.current=setTimeout(()=>setArmed(false),3000)}}}>${armed?t('sure'):label}</button>`;
}
const Loading=()=>html`<div class="empty">…</div>`;
// fb is what a page gets when the first load fails, so it can still draw something (an empty list, an error card)
function useLoad(path,every,fb=[]){
  const [d,setD]=useState(null),[n,setN]=useState(0);
  useEffect(()=>{let live=true;const go=()=>api(path).then(x=>live&&setD(x)).catch(e=>{if(live){fail(e);setD(prev=>prev||fb)}});go();
    const id=every&&setInterval(go,every);return()=>{live=false;id&&clearInterval(id)}},[path,n]);
  return [d,()=>setN(x=>x+1),setD];
}

// ---------- customer pages ----------
function Service({s,onRenew}){
  const [qr,setQr]=useState('');
  const pct=s.totalBytes>0?Math.min(100,s.used*100/s.totalBytes):0;
  const left=s.expiry>0?daysLeft(s.expiry):null;
  const showQR=async()=>{if(qr){setQr('');return}try{setQr(URL.createObjectURL(await api('my/'+s.id+'/qr','GET',null,true)))}catch(e){fail(e)}};
  return html`<div class="card">
    <div class="row sp"><span class=${'tag '+(s.active?'ok':'bad')}>${s.active?t('active'):t('off')}</span>
      ${s.ipLimit>0&&html`<span class="sub">${s.ipLimit} ${t('devices')}</span>`}</div>
    <div class="row sp" style="margin-top:8px"><span>${t('used')}</span>
      <span><span class="ltr">${gb(s.used)}${s.totalBytes>0?' / '+gb(s.totalBytes):''} GB</span>${s.totalBytes>0?'':' · '+t('unl')}</span></div>
    ${s.totalBytes>0&&html`<div class=${'bar'+(pct>=100?' full':pct>=80?' hot':'')}><i style=${'width:'+pct+'%'}></i></div>`}
    <div class="row sp"><span>${t('exp')}</span><span>${left===null?t('never'):left>=0?html`<span class="ltr">${new Date(s.expiry*1000).toISOString().slice(0,10)}</span> · ${left} ${t('daysLeft')}`:t('expired')}</span></div>
    <label>${t('link')}</label>
    <div class="row"><input readonly class="ltr" value=${s.subUrl} onFocus=${e=>e.target.select()} style="flex:1"/><button onClick=${()=>copy(s.subUrl)}>${t('copy')}</button></div>
    <div class="row" style="margin-top:10px"><button onClick=${showQR}>${t('qr')}</button>${!s.trial&&html`<button class="pri" onClick=${()=>onRenew(s.id)}>${t('renew')}</button>`}</div>
    ${qr&&html`<img class="qr" src=${qr} alt="QR"/>`}
  </div>`;
}
function Services({go}){
  const [d]=useLoad('my');
  if(!d)return html`<${Loading}/>`;
  if(!d.length)return html`<div class="empty"><div style="font-size:16px;color:var(--tx)">${t('noSvc')}</div><div>${t('noSvcD')}</div></div>`;
  return d.map(s=>html`<${Service} key=${s.id} s=${s} onRenew=${id=>go('buy',id)}/>`);
}
function Shop({renewId}){
  const [plans]=useLoad('plans'+(renewId?'?renew='+renewId:'')),[orders,reload]=useLoad('my/orders'),[sel,setSel]=useState(null),[done,setDone]=useState(null),[busy,setBusy]=useState(false);
  const place=async()=>{setBusy(true);try{const r=await api('order','POST',{planId:sel.id,clientId:renewId||0});setDone(r);setSel(null);reload()}catch(e){fail(e)}setBusy(false)};
  if(done)return html`<div class="card"><div class="v" style="margin-bottom:6px">${t('orderSent')}</div>
    <div class="row sp"><span class="k">${t('orderNo')}</span><b>#${done.order.id}</b></div>
    <div class="row sp"><span class="k">${t('amount')}</span><b>${money(done.order.amount)} ${t('toman')}</b></div>
    ${done.pay&&html`<div class="card" style="margin:10px 0;white-space:pre-wrap">${done.pay}</div>`}
    <div class="sub" style="margin-bottom:10px">${t('payHow')}</div>
    <button class="pri" onClick=${()=>postEvent('web_app_close')}>${t('backChat')}</button></div>`;
  if(!plans)return html`<${Loading}/>`;
  return html`${renewId?html`<div class="card warn">${t('renewFor')}</div>`:null}
    ${!plans.length?html`<div class="empty">${t('noPlans')}</div>`:plans.map(p=>html`<div class=${'card'} key=${p.id}>
      <div class="row sp"><b>${p.name}</b><b>${money(p.price)} ${t('toman')}</b></div>
      <div class="sub">${p.totalGb>0?p.totalGb+' '+t('gb'):t('unl')} · ${p.days>0?p.days+' '+t('days'):t('never')}</div>
      ${sel&&sel.id===p.id?html`<div class="row" style="margin-top:10px"><button class="pri" disabled=${busy} onClick=${place}>${t('order')}</button><button onClick=${()=>setSel(null)}>${t('cancel')}</button></div>`
        :html`<div style="margin-top:10px"><button class="pri" onClick=${()=>setSel(p)}>${renewId?t('renew'):t('buy')}</button></div>`}
    </div>`)}
    ${orders&&orders.length>0&&html`<div class="k" style="margin:14px 0 6px">${t('myOrders')}</div>
      ${orders.map(o=>html`<div class="card" key=${o.id}><div class="row sp"><span>#${o.id} · ${o.planName}</span><span class=${'tag '+(o.status==='delivered'?'ok':o.status==='rejected'||o.status==='cancelled'?'bad':'warnt')}>${t('st_'+o.status)}</span></div></div>`)}`}`;
}
function Support({me}){
  return html`<div class="card"><div class="v" style="margin-bottom:6px">${t('supportT')}</div>
    ${me.support&&html`<div style="white-space:pre-wrap;margin-bottom:8px">${me.support}</div>`}
    <div class="sub" style="margin-bottom:10px">${t('supportD')}</div>
    <button class="pri" onClick=${()=>postEvent('web_app_close')}>${t('backChat')}</button></div>`;
}

// ---------- admin pages ----------
function AdminOverview(){
  const [st]=useLoad('admin/status',15000,{err:1}),[on]=useLoad('admin/online',5000,{users:[],totalIPs:0,blocked:0});
  if(!st)return html`<${Loading}/>`;
  if(st.err)return html`<div class="empty">${t('net')}</div>`;
  const S=(k,v,cls)=>html`<div class="card"><div class="k">${k}</div><div class=${'v '+(cls||'')}>${v}</div></div>`;
  return html`<div class="grid">
    ${S(t('xray'),st.xrayRunning?t('running'):t('stopped'),st.xrayRunning?'':'bad')}
    ${S(t('activeC'),st.activeClients+' / '+st.clients)}
    ${S(t('inReview'),st.ordersInReview)}
    ${S(t('onlineNow'),on&&on.users?on.users.filter(u=>u.online).length:'…')}
    ${S(t('ips'),on&&on.users?on.totalIPs:'…')}
    ${S(t('blocked'),on&&on.users?on.blocked:'…')}
  </div><div class="sub ltr">Azad ${st.version||''}</div>`;
}
function AdminOrders(){
  const [d,reload]=useLoad('admin/orders',10000);
  if(!d)return html`<${Loading}/>`;
  const rows=d.filter(o=>o.status==='review'||o.status==='pending');
  const act=async(o,verb)=>{try{await api('admin/orders/'+o.id+'/'+verb,'POST',{});toast(t('saved'));reload()}catch(e){fail(e);reload()}};
  if(!rows.length)return html`<div class="empty">${t('noOrders')}</div>`;
  return rows.map(o=>html`<div class="card" key=${o.id}>
    <div class="row sp"><b>#${o.id} · ${o.planName}</b><span class=${'tag '+(o.status==='review'?'warnt':'')}>${t('st_'+o.status)}</span></div>
    <div class="sub">${money(o.amount)} ${t('toman')} · ${o.tgUsername?html`<span class="ltr">@${o.tgUsername}</span>`:t('tgUser')+' '+o.tgUserId}${o.clientId?' · '+t('renew'):''}</div>
    ${o.status==='review'&&html`<div class="row" style="margin-top:10px"><${Sure} cls="pri" label=${t('approve')} onGo=${()=>act(o,'approve')}/><${Sure} cls="bad" label=${t('reject')} onGo=${()=>act(o,'reject')}/></div>`}
  </div>`);
}
function NewService({onDone}){
  const [inb]=useLoad('admin/inbounds');
  const [f,setF]=useState({name:'',gb:'30',days:'30',limit:''}),[busy,setBusy]=useState(false),[made,setMade]=useState(null);
  const ib=(inb||[]).filter(i=>i.enable);
  const set=k=>e=>setF({...f,[k]:e.target.value});
  const go=async()=>{
    if(!ib.length){toast(t('noInbound'));return}
    setBusy(true);
    try{
      const days=Math.max(0,parseInt(f.days)||0),body={inboundId:ib[0].id,enable:true,note:f.name.trim(),totalBytes:Math.round(Math.max(0,parseFloat(f.gb)||0)*GB),
        expiry:days>0?Math.floor(Date.now()/1000)+days*86400:0};
      if(f.name.trim())body.email=f.name.trim().replace(/[^A-Za-z0-9_.-]/g,'')||undefined;
      if(f.limit!=='')body.ipLimit=Math.max(0,parseInt(f.limit)||0);
      const c=await api('admin/clients','POST',body);
      const l=await api('admin/sub/'+c.id);
      setMade(l.url);onDone();
    }catch(e){fail(e)}
    setBusy(false);
  };
  if(made)return html`<div class="card"><div class="v">${t('created')}</div><label>${t('link')}</label>
    <div class="row"><input readonly class="ltr" value=${made} onFocus=${e=>e.target.select()} style="flex:1"/><button onClick=${()=>copy(made)}>${t('copy')}</button></div></div>`;
  return html`<div class="card"><div class="v" style="margin-bottom:4px">${t('newSvc')}</div>
    <label>${t('name')}</label><input id="nm" value=${f.name} onInput=${set('name')}/>
    <label>${t('gbf')}</label><input id="gb" type="number" inputmode="decimal" min="0" value=${f.gb} onInput=${set('gb')}/>
    <label>${t('daysf')}</label><input id="dy" type="number" inputmode="numeric" min="0" value=${f.days} onInput=${set('days')}/>
    <label>${t('limitf')}</label><input id="lm" type="number" inputmode="numeric" min="0" max="100" value=${f.limit} onInput=${set('limit')}/>
    <div style="margin-top:12px"><button class="pri" disabled=${busy} onClick=${go}>${t('create')}</button></div></div>`;
}
function AdminClients(){
  const [d,reload,setD]=useLoad('admin/clients'),[q,setQ]=useState(''),[show,setShow]=useState(30),[adding,setAdding]=useState(false);
  if(!d)return html`<${Loading}/>`;
  const put=async(c,patch)=>{try{const n=await api('admin/clients/'+c.id,'PUT',{...c,...patch});setD(d.map(x=>x.id===c.id?n:x));toast(t('saved'))}catch(e){fail(e);reload()}};
  const reset=async c=>{try{const n=await api('admin/clients/'+c.id+'/reset','POST',{});setD(d.map(x=>x.id===c.id?n:x));toast(t('saved'))}catch(e){fail(e)}};
  const f=q.trim().toLowerCase();
  const rows=d.filter(c=>!f||c.email.toLowerCase().includes(f)||(c.note||'').toLowerCase().includes(f)||String(c.tgUserId)===f).slice().sort((a,b)=>b.id-a.id);
  return html`<div class="row" style="margin-bottom:10px"><input id="q" placeholder=${t('search')} value=${q} onInput=${e=>{setQ(e.target.value);setShow(30)}} style="flex:1"/>
      <button class="pri" onClick=${()=>setAdding(!adding)}>+</button></div>
    ${adding&&html`<${NewService} onDone=${()=>{reload()}}/>`}
    ${rows.slice(0,show).map(c=>{
      const used=c.up+c.down,left=c.expiry>0?daysLeft(c.expiry):null;
      return html`<div class="card" key=${c.id}>
        <div class="row sp"><b class="ltr">${c.note||c.email}</b><span class=${'tag '+(c.enable?'ok':'bad')}>${c.enable?t('active'):t('off')}</span></div>
        <div class="sub ltr">${c.note?c.email+' · ':''}${gb(used)}${c.totalBytes>0?' / '+gb(c.totalBytes):''} GB · ${left===null?'∞':left>=0?left+' d':'expired'}</div>
        <div class="row" style="margin-top:8px">
          <button class="sm" onClick=${()=>put(c,{enable:!c.enable})}>${c.enable?t('disableB'):t('enableB')}</button>
          <button class="sm" onClick=${()=>put(c,{expiry:Math.max(c.expiry,Math.floor(Date.now()/1000))+30*86400,enable:true})}>${t('plus30')}</button>
          <${Sure} sm=${true} label=${t('reset')} onGo=${()=>reset(c)}/>
        </div>
        <div class="row sp" style="margin-top:8px"><span class="sub">${t('limitShort')}</span>
          <span class="row" style="gap:6px"><button class="sm" aria-label="-" disabled=${c.ipLimit<=0} onClick=${()=>put(c,{ipLimit:c.ipLimit-1})}>−</button>
            <b class="ltr" style="min-width:2.2em;text-align:center">${c.ipLimit>0?c.ipLimit:'∞'}</b>
            <button class="sm" aria-label="+" disabled=${c.ipLimit>=100} onClick=${()=>put(c,{ipLimit:c.ipLimit+1})}>+</button></span></div>
        </div>`})}
    ${rows.length>show&&html`<button onClick=${()=>setShow(show+30)}>${t('more')}</button>`}`;
}
function AdminOnline(){
  const [d]=useLoad('admin/online',4000,{users:[],totalIPs:0,blocked:0});
  if(!d)return html`<${Loading}/>`;
  if(!d.users.length)return html`<div class="empty">${t('nobody')}</div>`;
  return d.users.map(u=>html`<div class="card" key=${u.id}>
    <div class="row sp"><b class="ltr">${u.note||u.email}</b><span class=${'tag '+(u.blocked&&u.blocked.length?'bad':'ok')}>${u.devices}${u.ipLimit>0?' / '+u.ipLimit:''}</span></div>
    ${u.ips.map(ip=>html`<div class="row sp" key=${ip.ip}><span class="ltr sub">${ip.ip}</span><span class="sub">${ip.app?ip.app+(ip.os?' · '+ip.os:''):''} ${ip.blocked?html`<span class="tag bad">${t('blocked')}</span>`:''}</span></div>`)}
  </div>`);
}
function Admin(){
  const [sub,setSub]=useState(ls('az_tg_sub')||'overview');
  const pick=k=>{setSub(k);ls('az_tg_sub',k)};
  const P={overview:AdminOverview,orders:AdminOrders,clients:AdminClients,online:AdminOnline}[sub]||AdminOverview;
  return html`<div class="seg">${['overview','orders','clients','online'].map(k=>html`<button key=${k} class=${sub===k?'on':''} onClick=${()=>pick(k)}>${t(k)}</button>`)}</div><${P}/>`;
}

// ---------- shell ----------
const PAGES={svc:Services,buy:Shop,help:Support,adm:Admin};
function App(){
  const [me,setMe]=useState(null),[err,setErr]=useState(''),[tab,setTab]=useState('svc'),[renewId,setRenewId]=useState(0),[msg,setMsg]=useState(''),[,bump]=useState(0);
  toastSet=setMsg;
  useEffect(()=>{if(!INIT){setErr(t('notTg'));return}api('me').then(setMe).catch(e=>setErr(e.status===401?t('expiredSess'):e.message||t('net')))},[]);
  const go=(k,id)=>{setRenewId(id||0);setTab(k)};
  const flip=()=>{lang=lang==='fa'?'en':'fa';ls('az_tg_lang',lang);setDir();bump(x=>x+1)};
  if(err)return html`<div class="empty">${err}</div>`;
  if(!me)return html`<${Loading}/>`;
  const tabs=[['svc',t('svc')],['buy',t('buy')],['help',t('help')],...(me.admin?[['adm',t('adm')]]:[])];
  const Page=PAGES[tab];
  return html`<div class="top"><b>${me.brand}</b><button class="sm" onClick=${flip}>${lang==='fa'?'EN':'FA'}</button></div>
    <${Page} key=${tab+':'+renewId} go=${go} renewId=${renewId} me=${me}/>
    <div class="tabs">${tabs.map(([k,l])=>html`<button key=${k} class=${tab===k?'on':''} onClick=${()=>go(k,0)}>${l}</button>`)}</div>
    ${msg&&html`<div class="toast">${msg}</div>`}`;
}
render(html`<${App}/>`,document.getElementById('root'));
