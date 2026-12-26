// Azad — MedyaIT · designed by Saeed

package web

import (
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"

	"azad/internal/brand"
	"azad/internal/store"
	"azad/internal/xray"
)

// wantsLanding is true for a person opening the subscription URL in a web browser.
// VPN apps never send "text/html" in Accept; ?raw=1 forces the plain subscription.
func wantsLanding(r *http.Request) bool {
	if r.URL.Query().Get("raw") == "1" {
		return false
	}
	return strings.Contains(r.Header.Get("Accept"), "text/html") && strings.Contains(r.Header.Get("User-Agent"), "Mozilla/")
}

func humanBytes(n int64) string {
	const gb = 1 << 30
	if n >= gb {
		return fmt.Sprintf("%.2f GB", float64(n)/gb)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
}

type landingData struct {
	Name, Status, StatusClass, Used, Total, Expiry, SubURL, QRPath string
	Percent                                                        int
	Hiddify, V2rayNG, Streisand, Routing                           template.URL
	Logo                                                           template.HTML
	Brand, FA, CKB, EN                                             string
	Announce, Support                                              string
}

var landingTpl = template.Must(template.New("l").Parse(`<!doctype html>
<html lang="fa" dir="rtl"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex">
<title>{{.Brand}}</title><link rel="icon" href="data:,">
<style>
:root{--bg:#f5f6f8;--card:#fff;--tx:#1d2330;--mut:#6b7385;--pri:#2563eb;--bd:#dfe3ea;--ok:#16a34a;--bad:#dc2626}
@media(prefers-color-scheme:dark){:root{--bg:#10141c;--card:#181e2a;--tx:#e6e9ef;--mut:#8b94a7;--bd:#2a3244;--pri:#4f8bff}}
*{box-sizing:border-box}body{margin:0;font:15px/1.7 Tahoma,Vazirmatn,system-ui,sans-serif;background:var(--bg);color:var(--tx);display:flex;justify-content:center;padding:18px}
.logo svg{width:60px;height:60px;display:block;margin:0 auto 4px}.brand{font-weight:700;font-size:20px;letter-spacing:.5px}
.slg{margin-top:16px;padding-top:12px;border-top:1px solid var(--bd);font-size:13px;color:var(--mut);line-height:1.9}.slg b{color:var(--tx)}
.c{background:var(--card);border:1px solid var(--bd);border-radius:14px;padding:20px;max-width:420px;width:100%;text-align:center}
h1{font-size:18px;margin:0 0 4px}.tag{display:inline-block;padding:1px 12px;border-radius:99px;border:1px solid var(--bd);font-size:13px}
.ok{color:var(--ok)}.bad{color:var(--bad)}.bar{height:9px;background:var(--bd);border-radius:9px;overflow:hidden;margin:12px 0 4px}
.bar i{display:block;height:100%;background:var(--pri)}.m{color:var(--mut);font-size:13px}
img{width:240px;height:240px;max-width:100%;background:#fff;padding:8px;border-radius:10px;margin:14px 0 4px}
.u{direction:ltr;word-break:break-all;font:12px ui-monospace,monospace;background:var(--bg);border:1px solid var(--bd);border-radius:8px;padding:8px;margin:8px 0}
a.b,button{display:block;width:100%;margin-top:8px;padding:10px;border-radius:9px;border:1px solid var(--bd);background:var(--card);color:var(--tx);font:inherit;text-decoration:none;cursor:pointer}
a.p,button.p{background:var(--pri);border-color:var(--pri);color:#fff}.h{text-align:start;font-size:13px;color:var(--mut);margin-top:14px}
.an{white-space:pre-line;text-align:start;border:1px solid var(--bd);border-radius:9px;padding:8px 10px;margin-top:12px;font-size:14px}
</style></head><body><div class="c">
<div class="logo">{{.Logo}}</div><div class="brand">{{.Brand}}</div>
<h1 style="margin-top:10px">{{.Name}}</h1><span class="tag {{.StatusClass}}">{{.Status}}</span>
{{if .Announce}}<div class="an">📢 {{.Announce}}</div>{{end}}
<div class="bar"><i style="width:{{.Percent}}%"></i></div>
<div class="m">مصرف: {{.Used}} از {{.Total}} · انقضا: {{.Expiry}}</div>
<img src="{{.QRPath}}" alt="QR">
<div class="m">QR را با برنامه اسکن کنید یا لینک را کپی کنید</div>
<div class="u" id="u">{{.SubURL}}</div>
<button class="p" onclick="cp()" id="cb">کپی لینک اشتراک</button>
<a class="b" href="{{.Hiddify}}">باز کردن در Hiddify</a>
<a class="b" href="{{.V2rayNG}}">باز کردن در v2rayNG</a>
<a class="b" href="{{.Streisand}}">باز کردن در Streisand</a>
{{if .Routing}}<a class="b" href="{{.Routing}}">اعمال مسیریابی (ایران مستقیم، تبلیغات بلاک) — فقط Happ</a>{{end}}
{{if .Support}}<a class="b" href="{{.Support}}" rel="noreferrer">پشتیبانی</a>{{end}}
<div class="h">راهنما: برنامه را نصب کنید، گزینهٔ «افزودن اشتراک / Subscription» را بزنید و QR یا لینک بالا را وارد کنید.</div>
<div class="slg"><b>{{.FA}}</b><br><b>{{.CKB}}</b><br><span dir="ltr">{{.EN}}</span></div>
</div>
<script>
function cp(){var t=document.getElementById('u').textContent,b=document.getElementById('cb');
function ok(){b.textContent='کپی شد ✓'}
if(navigator.clipboard&&window.isSecureContext){navigator.clipboard.writeText(t).then(ok)}
else{var a=document.createElement('textarea');a.value=t;document.body.appendChild(a);a.select();try{document.execCommand('copy');ok()}catch(e){}a.remove()}}
</script></body></html>`))

func (s *Server) landing(w http.ResponseWriter, r *http.Request, cs []store.Client) {
	now := time.Now().Unix()
	var used, total, expire int64
	active := false
	for _, c := range cs {
		used += c.Up + c.Down
		if !c.Shared || c.Lead {
			total += c.TotalBytes // a shared quota is one number, not one per location
		}
		if c.Expiry > 0 && (expire == 0 || c.Expiry < expire) {
			expire = c.Expiry
		}
		if xray.Eligible(c, now) && c.InboundID != 0 {
			active = true
		}
	}
	d := landingData{Brand: brand.Name, FA: brand.SloganFA, CKB: brand.SloganCKB, EN: brand.SloganEN, Logo: template.HTML(brand.LogoSVG),
		Name: "سرویس شما", Status: "فعال", StatusClass: "ok", Used: humanBytes(used), Total: "نامحدود", Expiry: "نامحدود"}
	// Not the note or the account name: for a buyer that is their Telegram username, and this page is shown around.
	if t := s.St.Setting("sub_title"); t != "" {
		d.Name = t
	}
	d.Announce, d.Support = s.St.Setting("sub_announce"), s.St.Setting("sub_support_url")
	if !active {
		d.Status, d.StatusClass = "غیرفعال یا تمام‌شده", "bad"
		if cs[0].InboundID == 0 && xray.Eligible(cs[0], now) { // only a user with no location has a row without one
			d.Status = "فعلاً سروری ندارد"
		}
	}
	if total > 0 {
		d.Total = humanBytes(total)
		d.Percent = int(float64(used) / float64(total) * 100)
		if d.Percent > 100 {
			d.Percent = 100
		}
	}
	if expire > 0 {
		days := (expire - now) / 86400
		d.Expiry = time.Unix(expire, 0).Format("2006-01-02")
		if days >= 0 {
			d.Expiry += fmt.Sprintf(" (%d روز مانده)", days)
		} else {
			d.Expiry += " (منقضی)"
		}
	}
	id := cs[0].SubID
	d.SubURL = s.absSub(r, id)
	d.QRPath = s.subPath() + "/" + url.PathEscape(id) + "/qr.png"
	esc := url.QueryEscape(d.SubURL)
	d.Hiddify = template.URL("hiddify://import/" + d.SubURL)
	d.V2rayNG = template.URL("v2rayng://install-sub?url=" + esc)
	d.Streisand = template.URL("streisand://import/" + d.SubURL)
	if l := s.routingLink(); l != "" {
		d.Routing = template.URL(l)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; frame-ancestors 'none'")
	_ = landingTpl.Execute(w, d)
}
