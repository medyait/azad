// Azad — MedyaIT · designed by Saeed
// The page a person inside Iran opens from a test link. It tests the listed sites from this browser and
// sends the numbers back. It holds no secret: the link in the address bar is the only key, and it can only
// send results for the sites it lists.
(function () {
  'use strict';
  var TRIES = 3, PAR = 4, TIMEOUT = 6000;
  var $ = function (id) { return document.getElementById(id); };
  var base = location.pathname.replace(/\/+$/, '');
  var info = null, busy = false;
  var fa = function (n) { try { return Number(n).toLocaleString('fa-IR'); } catch (e) { return String(n); } };

  var MSG = {
    unknown: 'این لینک درست نیست. از کسی که برایت فرستاده بخواه دوباره بفرستد.',
    expired: 'مدت این لینک تمام شده. از کسی که برایت فرستاده بخواه لینک تازه بدهد.',
    revoked: 'این لینک لغو شده. از کسی که برایت فرستاده بخواه لینک تازه بدهد.',
    full: 'این لینک بیش از حد استفاده شده. لینک تازه بخواه.',
    slow: 'چند تست پشت‌سرهم فرستادی. کمی بعد دوباره امتحان کن.'
  };

  function show(id) {
    ['s-load', 's-err', 's-ready', 's-run', 's-done'].forEach(function (x) { $(x).hidden = x !== id; });
  }
  function fatal(text) { $('err-text').textContent = text; show('s-err'); }

  function api(path, method, body) {
    return fetch(base + path, {
      method: method || 'GET',
      headers: { 'Content-Type': 'application/json', 'X-Requested-With': 'azad' },
      body: body ? JSON.stringify(body) : undefined,
      cache: 'no-store', credentials: 'omit', referrerPolicy: 'no-referrer'
    }).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (j) {
        if (!r.ok) { var e = new Error(j.error || 'error'); e.code = j.code || ''; e.status = r.status; throw e; }
        return j;
      });
    });
  }

  // One site from this browser: time until the first response arrives, or 0 when it failed. no-cors gives an
  // opaque answer, which is all that is needed to know that TCP, TLS and HTTP worked.
  function probe(d) {
    var t0 = performance.now(), ac = new AbortController(), tm = setTimeout(function () { ac.abort(); }, TIMEOUT);
    return fetch('https://' + d + '/', { mode: 'no-cors', cache: 'no-store', credentials: 'omit', referrerPolicy: 'no-referrer', signal: ac.signal })
      .then(function () { return Math.max(1, Math.round(performance.now() - t0)); }, function () { return 0; })
      .then(function (v) { clearTimeout(tm); return v; });
  }

  function load() {
    show('s-load');
    api('/info').then(function (j) {
      info = j;
      $('who').textContent = j.label || 'مدیر';
      var sel = $('isp');
      sel.textContent = '';
      var blank = document.createElement('option');
      blank.value = ''; blank.textContent = '— انتخاب کن —';
      sel.appendChild(blank);
      (j.operators || []).forEach(function (o) {
        var op = document.createElement('option');
        op.value = o; op.textContent = o;
        sel.appendChild(op);
      });
      var n = j.net || {};
      sel.value = n.operator || '';
      $('net-name').textContent = n.operator ? n.operator : (n.foreign ? 'خارج از ایران؟' : 'نامشخص');
      $('warn-foreign').hidden = !n.foreign;
      $('warn-unknown').hidden = !(n.unknown || (!n.operator && !n.foreign));
      show('s-ready');
    }, function (e) {
      fatal(MSG[e.code] || 'ارتباط با سرور برقرار نشد. اینترنتت را چک کن و صفحه را دوباره باز کن.');
    });
  }

  function run() {
    if (busy || !info) return;
    busy = true;
    var list = info.domains || [], total = list.length, done = 0, results = [], next = 0;
    show('s-run');
    function tick() {
      $('bar').style.width = Math.round(done * 100 / Math.max(1, total)) + '%';
      $('prog').textContent = fa(done) + ' از ' + fa(total) + ' سایت';
    }
    tick();
    function site(d) {
      var ok = 0, bad = 0, rtts = [], k = 0;
      function once() {
        if (k++ >= TRIES) { results.push({ domain: d, ok: ok, fail: bad, rtts: rtts }); done++; tick(); return Promise.resolve(); }
        return probe(d).then(function (v) { if (v) { ok++; rtts.push(v); } else bad++; return once(); });
      }
      return once();
    }
    function worker() {
      if (next >= total) return Promise.resolve();
      var d = list[next++];
      return site(d).then(worker);
    }
    var ws = [];
    for (var i = 0; i < Math.min(PAR, total); i++) ws.push(worker());
    Promise.all(ws).then(function () {
      $('prog').textContent = 'در حال فرستادن نتیجه… (تا ۳۰ ثانیه)';
      return api('/report', 'POST', { isp: $('isp').value, results: results });
    }).then(function (r) {
      busy = false;
      var opened = results.filter(function (x) { return x.ok > 0; }).length;
      var foreign = !!(r.net && r.net.foreign);
      $('done-text').textContent = 'نتیجه برای مدیر فرستاده شد. ممنون! از ' + fa(total) + ' سایت، ' + fa(opened) + ' تا از شبکه‌ی تو باز شد.';
      $('done-foreign').hidden = !foreign;
      $('done-extra').textContent = r.net && r.net.operator && !foreign ? 'شبکه‌ی ثبت‌شده: ' + r.net.operator : '';
      show('s-done');
    }, function (e) {
      busy = false;
      fatal(MSG[e.code] || 'فرستادن نتیجه نشد: ' + (e.message || '') + '. صفحه را دوباره باز کن و تست را تکرار کن.');
    });
  }

  $('go').addEventListener('click', run);
  $('again').addEventListener('click', load);
  load();
})();
