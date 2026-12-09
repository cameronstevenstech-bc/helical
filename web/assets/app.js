'use strict';
(() => {
  // ---------- helpers ----------
  const $ = id => document.getElementById(id);
  const meta = n => { const m = document.querySelector('meta[name="' + n + '"]'); return m ? m.getAttribute('content') : ''; };
  const TOKEN = meta('helical-token');
  const START = meta('helical-start');
  const FOCUS = meta('helical-focus');
  const clamp = (v, a, b) => Math.min(b, Math.max(a, v));
  // Elements are built with h(); text always goes through textContent / text nodes, never innerHTML.
  function h(tag, props, ...kids) {
    const e = document.createElement(tag);
    for (const k in props || {}) {
      const v = props[k];
      if (v == null || v === false) continue;
      if (k === 'class') e.className = v;
      else if (k === 'text') e.textContent = v;
      else if (k.startsWith('on')) e.addEventListener(k.slice(2), v);
      else if (v === true) e.setAttribute(k, '');
      else e.setAttribute(k, v);
    }
    for (const c of kids.flat()) {
      if (c == null || c === false) continue;
      e.append(c.nodeType ? c : document.createTextNode(String(c)));
    }
    return e;
  }

  // ---------- colours ----------
  const NEUTRAL = '#5E7F9E';
  const CATS = [
    ['folder', 'Folders', '#3D8BFD', ''],
    ['doc', 'Documents', '#4FC3F7', 'doc docx docm odt rtf txt md wpd pages dot dotx'],
    ['pdf', 'PDF', '#EF6F6C', 'pdf xps oxps'],
    ['sheet', 'Spreadsheets', '#C5E86C', 'xls xlsx xlsm xlsb ods csv tsv numbers'],
    ['slide', 'Presentations', '#FFB74D', 'ppt pptx pptm pps ppsx odp key'],
    ['email', 'Email', '#4DD0E1', 'msg eml pst ost mbox'],
    ['image', 'Images', '#CE93D8', 'png jpg jpeg gif bmp tif tiff webp svg heic ico raw'],
    ['media', 'Audio / video', '#F06292', 'mp3 wav m4a flac ogg aac wma mp4 mov avi mkv wmv webm m4v'],
    ['archive', 'Archives', '#BCAAA4', 'zip 7z rar tar gz tgz bz2 xz cab iso'],
    ['code', 'Code / data', '#FFD54F', 'js ts go py ps1 psm1 cs java c cpp h json xml yaml yml html css sql sh bat cmd ipynb'],
    ['other', 'Other', '#B0BEC5', ''],
  ];
  const CAT = {}, EXT = new Map();
  for (const [key, label, color, exts] of CATS) {
    CAT[key] = { key, label, color };
    for (const x of exts.split(' ')) if (x) EXT.set(x, key);
  }
  const catOf = e => e.dir ? 'folder' : (EXT.get(e.ext) || 'other');
  const KB = 1024, MB = KB * 1024;
  const SIZE_BANDS = [
    { key: 's0', label: '< 100 KB', color: '#3B6FA0', max: 100 * KB },
    { key: 's1', label: '100 KB – 1 MB', color: '#4FA3D9', max: MB },
    { key: 's2', label: '1 – 10 MB', color: '#8FD3F0', max: 10 * MB },
    { key: 's3', label: '10 – 100 MB', color: '#F2C14E', max: 100 * MB },
    { key: 's4', label: '100 MB +', color: '#F07C4A', max: Infinity },
  ];
  const AGE_BANDS = [
    { key: 'a0', label: '≤ 30 days', color: '#3FA9F5', max: 30 },
    { key: 'a1', label: '1 – 12 months', color: '#8CC8F0', max: 365 },
    { key: 'a2', label: '1 – 3 years', color: '#F2C14E', max: 3 * 365 },
    { key: 'a3', label: '3 – 7 years', color: '#F08A4B', max: 7 * 365 },
    { key: 'a4', label: '7+ years', color: '#D2564B', max: Infinity },
  ];
  const bandOf = (bands, v) => bands.find(b => v <= b.max) || bands[bands.length - 1];
  const ageDays = ms => (Date.now() - ms) / 86400000;
  const iconScale = b => b > 0 ? clamp(0.75 + Math.log10(b) / 9 * 0.95, 0.75, 1.7) : 0.75;

  // ---------- formatting ----------
  const fmtN = n => Number(n).toLocaleString();
  function fmtBytes(b) {
    if (!(b > 0)) return '0 B';
    if (b < 1024) return b + ' B';
    const u = ['KB', 'MB', 'GB', 'TB', 'PB'];
    let v = b / 1024, i = 0;
    while (v >= 1024 && i < u.length - 1) { v /= 1024; i++; }
    return (v >= 10 ? Math.round(v) : Math.round(v * 10) / 10) + ' ' + u[i];
  }
  const plural = (n, u) => n + ' ' + u + (n === 1 ? '' : 's') + ' ago';
  function rel(ms) {
    const s = (Date.now() - ms) / 1000;
    if (s < 0) return 'in the future';
    if (s < 60) return 'just now';
    const m = s / 60; if (m < 60) return plural(Math.floor(m), 'minute');
    const hr = m / 60; if (hr < 24) return plural(Math.floor(hr), 'hour');
    const d = hr / 24; if (d < 30) return plural(Math.floor(d), 'day');
    if (d < 365) return plural(Math.floor(d / 30), 'month');
    return plural(Math.floor(d / 365), 'year');
  }
  const fmtDate = ms => ms ? new Date(ms).toLocaleString() + ' · ' + rel(ms) : '';

  // ---------- state ----------
  let savedMode = 'type';
  try { savedMode = localStorage.getItem('helical-mode') || 'type'; } catch (e) { /* storage unavailable */ }
  const S = {
    list: null, entries: [], view: [], filter: '',
    scroll: 0, target: 0, spin: 0, fade: 1, entering: false, enterT0: 0,
    mode: ['type', 'size', 'age'].includes(savedMode) ? savedMode : 'type',
    showHidden: false, hover: -1, boxes: [], mem: new Map(),
    loads: 0, navAC: null,
    flat: false, stats: new Map(), own: null, statsDone: true, statsAC: null, rev: 0,
    nav: 0, raf: 0, last: 0, dragging: false, snapT: 0, toastT: 0,
  };
  const cv = $('cv'), ctx = cv.getContext('2d');
  // Reduced motion: the operating system setting, or the app's own switch (set by the Settings dialog when it exists).
  const reduceMq = window.matchMedia ? window.matchMedia('(prefers-reduced-motion: reduce)') : { matches: false };
  S.reduceApp = false;
  const reduced = () => reduceMq.matches || S.reduceApp;
  const rootEl = document.documentElement;
  // The Settings dialog's saved choices. They only add to what the operating system already asks for.
  let prefs = { reduceMotion: null, highContrast: false, limit: 0, themeMatch: false, limitInForce: 20000, limitFixed: false, limits: [5000, 20000, 50000, 100000] };
  function applyPrefs(p) {
    prefs = p;
    S.reduceApp = p.reduceMotion === true;
    rootEl.classList.toggle('rm', S.reduceApp);
    rootEl.classList.toggle('hc', !!p.highContrast);
    themeApply();
  }

  // ---- Match my desktop theme: only the soft gradient behind the helix. Buttons, focus rings, selection and the
  // helix stay blue. The three stops keep the hue of the system accent colour but are never lighter than today's
  // blue ones, so every text colour keeps at least the contrast it has now. Off, unsupported, High contrast and
  // forced colours all mean today's blue.
  const BG_STOPS = ['#0d3a73', '#07254d', '#040f1f'];
  const forcedMq = window.matchMedia ? window.matchMedia('(forced-colors: active)') : { matches: false, addEventListener() {} };
  const schemeMq = window.matchMedia ? window.matchMedia('(prefers-color-scheme: dark)') : { matches: true, addEventListener() {} };
  let themeTimer = 0;
  const themeCanDo = () => !!(window.CSS && CSS.supports && CSS.supports('color', 'AccentColor'));
  function parseRGB(s) { const m = /rgba?\(\s*([\d.]+)[ ,]+([\d.]+)[ ,]+([\d.]+)/.exec(s || ''); return m ? [+m[1], +m[2], +m[3]] : null; }
  function hexRGB(h) { return [1, 3, 5].map(i => parseInt(h.slice(i, i + 2), 16)); }
  function relLum(c) { const f = v => { v /= 255; return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); }; return 0.2126 * f(c[0]) + 0.7152 * f(c[1]) + 0.0722 * f(c[2]); }
  function toHSL(c) {
    const r = c[0] / 255, g = c[1] / 255, b = c[2] / 255, mx = Math.max(r, g, b), mn = Math.min(r, g, b), l = (mx + mn) / 2, d = mx - mn;
    if (!d) return [0, 0, l];
    const s = d / (1 - Math.abs(2 * l - 1));
    const h = mx === r ? ((g - b) / d) % 6 : mx === g ? (b - r) / d + 2 : (r - g) / d + 4;
    return [(h * 60 + 360) % 360, s, l];
  }
  function fromHSL(h, s, l) {
    const k = n => (n + h / 30) % 12, a = s * Math.min(l, 1 - l), f = n => l - a * Math.max(-1, Math.min(k(n) - 3, Math.min(9 - k(n), 1)));
    return [Math.round(f(0) * 255), Math.round(f(8) * 255), Math.round(f(4) * 255)];
  }
  // themeStops turns an accent colour [r,g,b] into the three gradient colours (pure, so it can be checked on its own)
  function themeStops(accent) {
    const [h, sa] = toHSL(accent);
    return BG_STOPS.map(hex => {
      const base = hexRGB(hex), [, bs, bl] = toHSL(base), cap = relLum(base);
      const s = sa < 0.08 ? 0 : Math.min(Math.max(sa, 0.25), bs);   // a grey accent (no hue) gives a neutral grey, not a red
      let l = bl, c = fromHSL(h, s, l);
      while (relLum(c) > cap && l > 0.01) { l -= 0.005; c = fromHSL(h, s, l); }
      return 'rgb(' + c.join(',') + ')';
    });
  }
  function accentRGB() {
    if (window.__helicalTestAccent) return parseRGB('rgb(' + window.__helicalTestAccent + ')'); // test hook only
    if (!themeCanDo()) return null;
    const p = document.createElement('i');
    p.style.cssText = 'position:absolute;width:0;height:0;color:AccentColor';
    document.body.append(p);
    const c = parseRGB(getComputedStyle(p).color);
    p.remove();
    return c;
  }
  function themeApply() {
    const on = prefs.themeMatch && !prefs.highContrast && !forcedMq.matches;
    const acc = on ? accentRGB() : null;
    // a grey or white accent has no hue to follow, so it keeps today's blue
    const st = acc && toHSL(acc)[1] >= 0.12 ? themeStops(acc) : null;
    ['--bga', '--bgb', '--bgc'].forEach((k, i) => st ? rootEl.style.setProperty(k, st[i]) : rootEl.style.removeProperty(k));
    // the system gives no change event for the accent colour, so look again now and then while it matters
    if (on && !themeTimer) themeTimer = setInterval(() => { if (!document.hidden) themeApply(); }, 2000);
    if (!on && themeTimer) { clearInterval(themeTimer); themeTimer = 0; }
  }
  for (const mq of [forcedMq, schemeMq]) if (mq.addEventListener) mq.addEventListener('change', themeApply);
  window.addEventListener('focus', themeApply);
  document.addEventListener('visibilitychange', () => { if (!document.hidden) themeApply(); });
  // Spoken (screen reader) messages: a polite live region; clearing first makes a repeated message speak again.
  const announceEl = $('announce');
  let announceT = 0;
  function announce(msg) {
    clearTimeout(announceT); announceEl.textContent = '';
    announceT = setTimeout(() => { announceEl.textContent = msg; }, 60);
  }
  const filterEl = $('filter'), panel = $('panel'), fbar = $('fbar'), fbtn = $('fbtn');
  function openFilter() { fbar.classList.add('open'); fbtn.setAttribute('aria-expanded', 'true'); filterEl.focus(); filterEl.select(); }
  function closeFilter() { filterEl.value = ''; setFilter(''); filterEl.blur(); fbar.classList.remove('open'); fbtn.setAttribute('aria-expanded', 'false'); }
  fbtn.addEventListener('click', () => { if (fbar.classList.contains('open')) closeFilter(); else openFilter(); });
  $('fclose').addEventListener('click', closeFilter);

  const statOf = e => (e.dir && !e.link) ? S.stats.get(e.path) : null;
  const statBytes = st => st.partial ? st.apparent : st.bytes;
  function colorOf(e) {
    if (S.mode === 'size') {
      if (!e.dir) return bandOf(SIZE_BANDS, e.size).color;
      const st = statOf(e);
      if (!st || st.files === 0) return NEUTRAL;
      return bandOf(SIZE_BANDS, statBytes(st)).color;
    }
    if (S.mode === 'age') {
      if (!e.dir) return bandOf(AGE_BANDS, ageDays(e.mod)).color;
      const st = statOf(e);
      if (!st || !st.newest) return NEUTRAL;
      return bandOf(AGE_BANDS, ageDays(st.newest)).color;
    }
    return CAT[catOf(e)].color;
  }
  function sizeScale(e) {
    if (S.mode !== 'size') return 1;
    if (!e.dir) return iconScale(e.size);
    const st = statOf(e);
    return st ? iconScale(statBytes(st)) : 0.75;
  }
  function subLabel(e) {
    if (!e.dir) return (S.flat && e.rel ? e.rel + ' · ' : '') + fmtBytes(e.size) + (e.mod ? ' · ' + rel(e.mod) : '');
    if (e.link) return 'Folder (link, not counted)';
    const st = statOf(e);
    if (!st) return S.statsDone ? '' : 'counting…';
    if (st.partial) return '~' + fmtBytes(st.apparent) + ' · counting…';
    if (S.mode === 'age') return st.newest ? 'Newest file ' + rel(st.newest) : 'No files';
    return fmtBytes(st.bytes) + ' · ' + fmtN(st.files) + ' files';
  }

  // ---------- api ----------
  async function api(path, opts, again) {
    opts = opts || {};
    const r = await fetch(path, Object.assign({}, opts, { headers: Object.assign({ 'X-HELICAL-Token': TOKEN }, opts.headers || {}) }));
    let j = null;
    try { j = await r.json(); } catch (e) { /* not JSON */ }
    if (!r.ok) {
      // a folder on a server that needs a password (or a first fingerprint check): ask, then try once more
      if (!again && j && (j.error === 'need_login' || j.error === 'host_unknown') && await serverLogin(j)) return api(path, opts, true);
      if (j && j.error === 'host_changed') showHostChanged(j);
      const err = new Error((j && j.message) || r.statusText || 'request failed');
      err.status = r.status; err.code = j && j.error; err.data = j;
      if (j && (j.error === 'need_login' || j.error === 'host_unknown')) err.message = 'Not connected to ' + (j.host || 'the server');
      throw err;
    }
    return j;
  }
  function toast(msg, ms) {
    const t = $('toast');
    t.textContent = msg;
    t.classList.add('show');
    clearTimeout(S.toastT);
    S.toastT = setTimeout(() => t.classList.remove('show'), ms || 3500);
  }

  // ---------- welcome card and About ----------
  // The same card is the welcome shown once a day (it closes itself after 7 seconds; hovering it or tabbing into it
  // pauses that) and the About opened from the ? button or the ? key (it stays until closed).
  const aboutEl = $('about'), aboutBtn = $('aboutbtn'), aboutBar = $('about-bar').firstElementChild, ABOUT_MS = 7000;
  let aboutTimer = 0, aboutLeft = 0, aboutLast = 0, aboutBack = null;
  const aboutOpen = () => aboutEl.classList.contains('show');
  function showAbout(auto) {
    clearInterval(aboutTimer);
    $('about-v').textContent = caps.version || '';
    aboutEl.classList.toggle('auto', !!auto);
    aboutEl.classList.add('show');
    aboutBtn.setAttribute('aria-expanded', 'true');
    aboutBar.style.width = '100%';
    if (auto) {
      aboutLeft = ABOUT_MS; aboutLast = performance.now();
      aboutTimer = setInterval(() => {
        const now = performance.now(), dt = now - aboutLast; aboutLast = now;
        if (aboutEl.matches(':hover, :focus-within')) return; // reading it: wait
        aboutLeft -= dt;
        aboutBar.style.width = Math.max(0, aboutLeft / ABOUT_MS * 100) + '%';
        if (aboutLeft <= 0) hideAbout();
      }, 100);
    } else {
      aboutBack = document.activeElement;
      $('about-x').focus();
    }
  }
  function hideAbout() {
    clearInterval(aboutTimer);
    const hadFocus = aboutEl.contains(document.activeElement);
    aboutEl.classList.remove('show');
    aboutBtn.setAttribute('aria-expanded', 'false');
    if (hadFocus) (aboutBack && document.contains(aboutBack) ? aboutBack : aboutBtn).focus();
    aboutBack = null;
  }
  $('setbtn').addEventListener('click', openSettings);
  aboutBtn.addEventListener('click', () => { if (aboutOpen()) hideAbout(); else showAbout(false); });
  $('about-x').addEventListener('click', hideAbout);
  document.addEventListener('mousedown', ev => { if (aboutOpen() && !aboutEl.contains(ev.target) && ev.target !== aboutBtn) hideAbout(); });

  // ---------- limit notice and scan progress ----------
  // One fixed place says when what you see is not everything (list cut at the limit, unreadable items), and shows
  // the progress of a long Flatten with a Cancel button. It is a live region, so it is also read out.
  const limEl = $('limitbar');
  function limHide() { limEl.classList.remove('show'); limEl.textContent = ''; }
  function renderLimit(d) {
    const n = fmtN(d.entries.length), msgs = [];
    if (d.truncated && d.flat) msgs.push('Showing the first ' + n + ' files. Flatten stopped here because the list is too long to show. Use the filter to narrow it, or unflatten and open a smaller folder.');
    else if (d.truncated) msgs.push('Showing the first ' + n + ' entries. This folder has more. Use the filter to find what you need.');
    if (d.skipped) msgs.push(fmtN(d.skipped) + (d.skipped === 1 ? ' item' : ' items') + ' could not be read (permissions?), so ' + (d.skipped === 1 ? 'it is' : 'they are') + ' not listed.');
    if (!msgs.length) { limHide(); return; }
    limEl.textContent = msgs.join(' ');
    limEl.classList.add('show');
  }
  function scanStart(pid) {
    S.scanPid = pid;
    const num = h('b', { text: '0', 'aria-hidden': 'true' });
    limEl.textContent = '';
    limEl.append(h('span', { text: 'Scanning subfolders… ' }), num, h('span', { text: ' files so far' }), h('button', { type: 'button', text: 'Cancel', onclick: scanCancel }));
    limEl.classList.add('show');
    S.scanI = setInterval(async () => {
      try { const r = await api('/api/progress?pid=' + pid); if (r.running) num.textContent = fmtN(r.n); } catch (e) { /* the scan may just have ended */ }
    }, 250);
  }
  function scanStop(pid) {
    if (S.scanPid === pid) { clearInterval(S.scanI); S.scanPid = null; }
  }
  function scanCancel() {
    if (S.navAC) S.navAC.abort();
    clearInterval(S.scanI); S.scanPid = null;
    if (S.list) renderLimit(S.list); else limHide();
    toast('Cancelled. The folder is unchanged.');
  }

  // ---------- navigation ----------
  const selIndex = () => clamp(Math.round(S.target), 0, Math.max(0, S.view.length - 1));
  const curEntry = () => S.view[selIndex()] || null;

  async function go(path, opt) {
    opt = opt || {};
    const seq = ++S.nav;
    // Moving on is immediate: stop counting the old folder, drop any earlier listing request, and let go of a
    // checksum that is being calculated, so none of them keep the machine busy for a folder we are leaving.
    abortStats(); S.statsDone = true;
    if (S.navAC) S.navAC.abort();
    const nac = S.navAC = new AbortController();
    S.loads++;
    let data;
    // a long Flatten shows how far it has got, with Cancel; a quick one never flashes it
    const pid = opt.flat ? Math.random().toString(36).slice(2, 12) + Date.now().toString(36) : '';
    const scanT = pid ? setTimeout(() => scanStart(pid), 500) : 0;
    try {
      data = await api('/api/list?path=' + encodeURIComponent(path) + '&hidden=' + (S.showHidden ? 1 : 0) + (opt.flat ? '&flatten=1&pid=' + pid : ''), { signal: nac.signal });
    } catch (err) {
      if (err.name !== 'AbortError' && seq === S.nav) toast(err.message);
      return;
    } finally { S.loads--; if (S.navAC === nac) S.navAC = null; clearTimeout(scanT); if (pid) scanStop(pid); }
    if (seq !== S.nav) return;
    if (S.list) S.mem.set(S.list.path, selIndex());
    abortStats();
    S.flat = !!data.flat;
    S.list = data; S.entries = data.entries; S.view = data.entries;
    S.filter = ''; filterEl.value = ''; fbar.classList.remove('open'); fbtn.setAttribute('aria-expanded', 'false');
    let idx = S.mem.get(data.path) || 0;
    if (opt.focus) {
      const i = data.entries.findIndex(e => e.path === opt.focus);
      if (i >= 0) idx = i;
    }
    S.target = S.scroll = clamp(idx, 0, Math.max(0, data.entries.length - 1));
    S.stats = new Map(); S.own = null; S.statsDone = true; S.hover = -1; S.rev++;
    S.anchor = null; updateOps();
    if (!opt.noAnim && !reduced()) { S.entering = true; S.enterT0 = performance.now(); S.fade = 0; S.spin = -2.4; }
    renderCrumbs();
    renderLimit(data);
    announceFolder();
    streamStats(data.path);
    kick();
  }
  const goHome = () => go('~');
  $('home').addEventListener('click', goHome);
  const goUp = () => { if (S.list && S.list.hasParent) go(S.list.parent, { focus: S.list.path }); };

  function renderCrumbs() {
    const box = $('crumbs');
    box.replaceChildren();
    const cs = S.list.crumbs;
    cs.forEach((c, i) => {
      if (i) box.append(h('span', { class: 'sep', text: '›' }));
      const last = i === cs.length - 1;
      box.append(h('button', { type: 'button', class: last ? 'cur' : '', 'aria-current': last ? 'page' : null, title: c.path || 'This PC', text: c.name, onclick: () => go(c.path) }));
    });
    box.scrollLeft = box.scrollWidth;
    $('up').disabled = !S.list.hasParent;
  }

  // ---------- folder stats stream ----------
  function abortStats() { if (S.statsAC) { S.statsAC.abort(); S.statsAC = null; } }
  async function streamStats(path) {
    if (!path || S.flat || !S.entries.some(e => e.dir && !e.link)) { S.statsDone = true; return; }
    const ac = new AbortController();
    S.statsAC = ac; S.statsDone = false;
    try {
      const res = await fetch('/api/stats?path=' + encodeURIComponent(path), { headers: { 'X-HELICAL-Token': TOKEN }, signal: ac.signal });
      if (!res.ok || !res.body) throw new Error('stats unavailable');
      const rd = res.body.getReader(), dec = new TextDecoder();
      let buf = '';
      for (;;) {
        const { done, value } = await rd.read();
        if (done) break;
        buf += dec.decode(value, { stream: true });
        let i;
        while ((i = buf.indexOf('\n')) >= 0) {
          const line = buf.slice(0, i).trim();
          buf = buf.slice(i + 1);
          if (!line || S.statsAC !== ac) continue;
          const rec = JSON.parse(line);
          if (rec.done) S.statsDone = true;
          else { S.stats.set(rec.path, rec); if (rec.path === path) S.own = rec; }
        }
        if (S.statsAC === ac) { S.rev++; kick(); }
      }
      if (S.statsAC === ac) { S.statsDone = true; S.rev++; kick(); }
    } catch (err) {
      if (err.name !== 'AbortError' && S.statsAC === ac) { S.statsDone = true; S.rev++; toast('Folder stats unavailable'); kick(); }
    }
  }

  function statsLine() {
    let t = baseStatsLine();
    if (S.sel.size) t += ' · ' + fmtN(S.sel.size) + ' selected';
    if (S.clip.length) t += ' · ' + fmtN(S.clip.length) + (S.cut ? ' cut' : ' copied');
    return t;
  }
  function baseStatsLine() {
    if (!S.list) return '';
    const dirs = S.entries.filter(e => e.dir), files = S.entries.filter(e => !e.dir);
    const here = files.reduce((a, e) => a + e.size, 0);
    if (S.flat) return 'Flattened · ' + fmtN(files.length) + ' files from all subfolders · ' + fmtBytes(here) + ' in total';
    let t = fmtN(dirs.length) + ' folders · ' + fmtN(files.length) + ' files · ' + fmtBytes(here) + ' here';
    if (!dirs.some(e => !e.link)) return t;
    if (!S.statsDone) {
      const real = dirs.filter(e => !e.link);
      const fin = real.filter(e => { const st = S.stats.get(e.path); return st && !st.partial; }).length;
      return t + ' · counting subfolders ' + fin + '/' + real.length + '…';
    }
    if (S.own) {
      t += ' · ' + fmtBytes(S.own.bytes) + ' with subfolders';
      if (S.own.apparent !== S.own.bytes) t += ' (' + fmtBytes(S.own.apparent) + ' counting each hard link)';
    }
    return t;
  }

  // ---------- open / reveal ----------
  async function openEntry(e) {
    if ((e.dir || e.arc) && S.flat) { toast('Unflatten to open folders'); return; }
    if (e.dir || e.arc) { go(e.path); return; }
    try {
      await api('/api/open', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ path: e.path, reveal: false }) });
    } catch (err) {
      if (err.status === 409 || err.code === 'blocked') {
        if (confirm('“' + e.name + '” is a file type that can run code, so it will not be opened from here.\n\nShow it in its folder instead?')) reveal(e);
      } else toast(err.message);
    }
  }
  async function reveal(e) {
    if (isSrv(e.path)) { toast('Show in folder works for files on this computer only'); return; }
    try {
      await api('/api/open', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ path: e.path, reveal: true }) });
    } catch (err) { toast(err.message); }
  }

  // ---------- accessible list ----------
  // The helix is a picture, so a screen reader gets the same folder as a list: one option per file, only the ones near
  // the front exist at any moment (a folder can hold 20,000), and aria-activedescendant names the one at the front.
  // Keys are handled on the window, so the list needs no key handling of its own.
  const alist = $('alist'), AL_SPAN = 20;
  let alNodes = new Map(), alRev = -1, alKey = '';
  const kindText = e => e.arc ? 'archive' : e.dir ? (e.link ? 'folder link' : 'folder') : CAT[catOf(e)].label;
  function optionText(e) {
    let t = e.name + ', ' + kindText(e);
    if (!e.dir) t += ', ' + fmtBytes(e.size);
    if (e.mod) t += ', modified ' + rel(e.mod);
    return t;
  }
  function syncList() {
    const n = S.view.length, i = selIndex();
    const key = S.rev + '|' + S.selRev + '|' + i + '|' + n + '|' + S.filter + '|' + (S.flat ? 1 : 0);
    if (key === alKey) return;
    alKey = key;
    if (alRev !== S.rev) { alRev = S.rev; alNodes = new Map(); alist.replaceChildren(); }
    const where = S.list && S.list.crumbs && S.list.crumbs.length ? S.list.crumbs[S.list.crumbs.length - 1].name : 'this folder';
    alist.setAttribute('aria-label', 'Files in ' + where + (S.flat ? ', flattened' : '') + (S.filter ? ', filtered' : ''));
    if (!n) { alNodes = new Map(); alist.replaceChildren(); alist.removeAttribute('aria-activedescendant'); return; }
    const lo = Math.max(0, i - AL_SPAN), hi = Math.min(n - 1, i + AL_SPAN);
    for (const [q, li] of alNodes) if (q < lo || q > hi || !S.view[q] || li.dataset.p !== S.view[q].path) { li.remove(); alNodes.delete(q); }
    for (let q = lo; q <= hi; q++) {
      const e = S.view[q];
      let li = alNodes.get(q);
      if (!li) {
        li = h('li', { id: 'ao' + q, role: 'option', text: optionText(e) });
        li.dataset.p = e.path;
        alNodes.set(q, li);
      }
      li.setAttribute('aria-posinset', q + 1); li.setAttribute('aria-setsize', n);
      li.setAttribute('aria-selected', S.sel.has(e.path) ? 'true' : 'false');
      const at = alist.children[q - lo];
      if (at !== li) alist.insertBefore(li, at || null);
    }
    alist.setAttribute('aria-activedescendant', 'ao' + i);
  }
  alist.setAttribute('aria-multiselectable', 'true');
  alist.addEventListener('focus', () => cv.classList.toggle('kfocus', alist.matches(':focus-visible')));
  alist.addEventListener('blur', () => cv.classList.remove('kfocus'));
  function announceFolder() {
    const l = S.list; if (!l) return;
    const name = l.crumbs && l.crumbs.length ? l.crumbs[l.crumbs.length - 1].name : 'folder';
    const n = S.view.length;
    announce('Opened ' + name + (S.flat ? ', flattened' : '') + ', ' + fmtN(n) + (n === 1 ? ' item' : ' items') + (l.truncated ? ', list limited' : ''));
  }

  // ---------- animation loop ----------
  function kick() {
    if (S.raf) return;
    S.last = performance.now();
    S.raf = requestAnimationFrame(frame);
  }
  function frame(now) {
    S.raf = 0;
    const dt = Math.min(0.1, Math.max(0.001, (now - S.last) / 1000 || 0.016));
    S.last = now;
    let anim = false;
    if (!S.dragging) {
      const d = S.target - S.scroll;
      if (reduced()) S.scroll = S.target;
      else if (Math.abs(d) > 0.0005) { S.scroll += d * (1 - Math.exp(-dt * 14)); anim = true; } else S.scroll = S.target;
    }
    if (S.entering) {
      const p = clamp((now - S.enterT0) / 450, 0, 1), e = 1 - Math.pow(1 - p, 3);
      S.fade = e; S.spin = (1 - e) * -2.4;
      if (p >= 1) { S.entering = false; S.fade = 1; S.spin = 0; } else anim = true;
    }
    draw();
    syncPanel();
    syncList();
    const sl = statsLine();
    if (sl !== $('stats').textContent) $('stats').textContent = sl;
    if (anim) kick();
  }

  // ---------- drawing ----------
  function geom() {
    const W = cv.clientWidth, H = cv.clientHeight;
    const panelW = W >= 900 ? 324 : 0;
    const usable = W - panelW;
    const R = clamp(usable * 0.22, 100, 300);
    const g = { W, H, R, F: 3.2 * R, pitch: clamp(H / 17, 22, 42), cx: usable / 2, cy: H / 2, panelW, step: 0.5, fill: false };
    // A short list in a tall window (a monitor turned on its side) would leave most of the height empty. Then the
    // helix gets more room per item and winds more times: the items are spread from top to bottom, the coil's
    // tightness stays the same (the angle step grows with the spacing). The front item stays at the centre.
    const n = S.view.length;
    if (n >= 3) {
      const margin = 52, avail = H - 2 * margin;
      if ((n - 1) * g.pitch < avail) {
        const p = Math.min(avail / (n - 1), 5 * g.pitch);
        g.step = Math.min(0.5 * p / g.pitch, 1.3);
        g.pitch = p; g.fill = true;
      }
    }
    return g;
  }
  function proj(t, g) {
    const th = t * g.step + S.spin;
    const x = g.R * Math.sin(th), z = g.R * Math.cos(th);
    const s = g.F / (g.F + g.R - z);
    // in fill mode the spacing down the page is exact (so the list always fits); only the sideways swing gets perspective
    const y = g.fill ? g.cy + t * g.pitch + (z - g.R) * 0.24 * s : g.cy + (t * g.pitch + (z - g.R) * 0.24) * s;
    return { x: g.cx + x * s, y, z, s, side: x, t };
  }
  function rrect(x, y, w, hgt, r) {
    ctx.beginPath();
    ctx.moveTo(x + r, y); ctx.lineTo(x + w - r, y); ctx.quadraticCurveTo(x + w, y, x + w, y + r);
    ctx.lineTo(x + w, y + hgt - r); ctx.quadraticCurveTo(x + w, y + hgt, x + w - r, y + hgt);
    ctx.lineTo(x + r, y + hgt); ctx.quadraticCurveTo(x, y + hgt, x, y + hgt - r);
    ctx.lineTo(x, y + r); ctx.quadraticCurveTo(x, y, x + r, y); ctx.closePath();
  }
  // Draws the icon centred at (x, y); returns its half width and half height.
  // Erase whatever is already drawn (trunk, spoke, coil) under the icon so the helix line passes behind it.
  function knock(l, t, w, hgt, r) {
    ctx.save(); ctx.globalCompositeOperation = 'destination-out'; ctx.globalAlpha = 1; ctx.fillStyle = '#000';
    rrect(l - 1, t - 1, w + 2, hgt + 2, r); ctx.fill(); ctx.restore();
  }
  function drawIcon(e, x, y, sc, color, glow) {
    ctx.save();
    if (glow) { ctx.shadowColor = color; ctx.shadowBlur = 20; }
    ctx.fillStyle = color;
    ctx.strokeStyle = 'rgba(0,0,0,.35)';
    ctx.lineWidth = 1;
    let hw, hh;
    if (e.dir) {
      const w = 36 * sc, hgt = 26 * sc, tab = 13 * sc;
      hw = w / 2; hh = hgt / 2 + 2 * sc;
      const l = x - w / 2, top = y - hgt / 2;
      knock(l, top - 3 * sc, w, hgt + 3 * sc, 4 * sc);
      ctx.globalAlpha *= 0.65;
      rrect(l, top - 3 * sc, tab, 7 * sc, 2 * sc); ctx.fill();
      ctx.globalAlpha /= 0.65;
      rrect(l, top + 1 * sc, w, hgt - 1 * sc, 4 * sc); ctx.fill(); ctx.stroke();
    } else {
      const w = 26 * sc, hgt = 32 * sc, f = 8 * sc;
      hw = w / 2; hh = hgt / 2;
      const l = x - w / 2, top = y - hgt / 2;
      knock(l, top, w, hgt, 2 * sc);
      ctx.beginPath();
      ctx.moveTo(l, top); ctx.lineTo(l + w - f, top); ctx.lineTo(l + w, top + f); ctx.lineTo(l + w, top + hgt);
      ctx.lineTo(l, top + hgt); ctx.closePath(); ctx.fill(); ctx.stroke();
      ctx.shadowBlur = 0;
      ctx.fillStyle = 'rgba(255,255,255,.55)';
      ctx.beginPath(); ctx.moveTo(l + w - f, top); ctx.lineTo(l + w - f, top + f); ctx.lineTo(l + w, top + f); ctx.closePath(); ctx.fill();
      const txt = (e.ext || '').slice(0, 4).toUpperCase();
      const fs = Math.min(9 * sc, (w - 4) / Math.max(2, txt.length) * 1.6);
      if (txt && fs >= 5) {
        ctx.fillStyle = 'rgba(3,12,26,.85)';
        ctx.font = '700 ' + fs + 'px "Segoe UI", system-ui, sans-serif';
        ctx.textAlign = 'center'; ctx.textBaseline = 'middle';
        ctx.fillText(txt, x, y + hgt * 0.22);
      }
    }
    ctx.restore();
    return [hw, hh];
  }

  function draw() {
    const g = geom(), dpr = window.devicePixelRatio || 1;
    const bw = Math.round(g.W * dpr), bh = Math.round(g.H * dpr);
    if (cv.width !== bw || cv.height !== bh) { cv.width = bw; cv.height = bh; }
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, g.W, g.H);
    S.boxes = [];
    const n = S.view.length;
    // trunk
    const tg = ctx.createLinearGradient(0, 0, 0, g.H);
    tg.addColorStop(0, 'rgba(61,155,255,0)'); tg.addColorStop(0.5, 'rgba(61,155,255,.55)'); tg.addColorStop(1, 'rgba(61,155,255,0)');
    ctx.strokeStyle = tg; ctx.lineWidth = 3; ctx.beginPath(); ctx.moveTo(g.cx, 0); ctx.lineTo(g.cx, g.H); ctx.stroke();
    if (!n) {
      ctx.fillStyle = 'rgba(227,238,252,.6)'; ctx.font = '16px "Segoe UI", system-ui, sans-serif';
      ctx.textAlign = 'center'; ctx.textBaseline = 'middle';
      ctx.fillText(S.filter ? 'No matches' : 'Empty folder', g.cx, g.cy);
      return;
    }
    ctx.globalAlpha = S.fade;
    const K = (g.H / 2 + 40) / (g.pitch * 0.6) + 1;
    let lo = Math.max(0, Math.floor(S.scroll - K)), hi = Math.min(n - 1, Math.ceil(S.scroll + K));
    if (g.fill) { lo = 0; hi = n - 1; }
    // coil ribbon samples (the coil is a shelf just under the icons)
    const pts = [];
    for (let t = lo - S.scroll; t <= hi - S.scroll + 1e-6; t += 0.2) {
      const p = proj(t, g); p.y += 16 * p.s; pts.push(p);
    }
    // The coil is drawn segment by segment in depth order together with the icons, so nearer icons sit on top of it.
    // It is softer (75% opacity), thicker and glows: three strokes of growing width and falling opacity.
    // Everything fades out before it reaches the banner above or the footer bar below.
    const edgeFade = y => clamp((Math.min(y, g.H - y) - 6) / 46, 0, 1);
    ctx.save(); ctx.beginPath(); ctx.rect(0, 0, g.W, g.H); ctx.clip();
    const strokeSeg = (a, b, fade, capA, capB) => {
      const z = (a.z + b.z) / 2, front = z >= 0, d = (z + g.R) / (2 * g.R);
      const al = (front ? 0.25 + 0.5 * d : 0.12 + 0.35 * d) * 0.75;
      const rgb = front ? '61,155,255' : '35,105,200';
      const w = Math.max(2.4, 7.2 * (a.s + b.s) / 2);
      ctx.globalAlpha = fade * edgeFade((a.y + b.y) / 2) * endFade(S.scroll + (a.t + b.t) / 2, (a.t + b.t) / 2, n); ctx.lineCap = 'butt';
      for (const [k, f] of [[3.6, 0.09], [2.2, 0.2], [1, 1]]) {
        ctx.strokeStyle = 'rgba(' + rgb + ',' + (al * f) + ')'; ctx.lineWidth = w * k;
        ctx.beginPath(); ctx.moveTo(a.x, a.y); ctx.lineTo(b.x, b.y); ctx.stroke();
        if (capA || capB) {   // the two true ends of the strand are rounded: a half disc past the end point, so nothing is drawn twice
          const th = Math.atan2(b.y - a.y, b.x - a.x), r = w * k / 2;
          ctx.fillStyle = ctx.strokeStyle;
          if (capA) { ctx.beginPath(); ctx.arc(a.x, a.y, r, th + Math.PI / 2, th + 1.5 * Math.PI); ctx.fill(); }
          if (capB) { ctx.beginPath(); ctx.arc(b.x, b.y, r, th - Math.PI / 2, th + Math.PI / 2); ctx.fill(); }
        }
      }
    };
    // nodes, depth sorted
    const items = [];
    for (let i = lo; i <= hi; i++) {
      const p = proj(i - S.scroll, g);
      if (p.y < -40 || p.y > g.H + 40) continue;
      p.i = i; p.t = i - S.scroll; items.push(p);
    }
    items.sort((a, b) => a.z - b.z);
    const baseFade = S.fade;
    const drawNode = p => {
      const e = S.view[p.i], d = (p.z + g.R) / (2 * g.R);
      const foc = Math.max(0, 1 - Math.abs(p.t));
      const hov = S.hover === p.i;
      const sc = p.s * (1 + 0.45 * foc) * (hov ? 1.2 : 1) * sizeScale(e);
      const a = (0.35 + 0.65 * d) * baseFade * edgeFade(p.y) * endFade(p.i, p.t, n);
      const color = colorOf(e);
      ctx.globalAlpha = a * 0.5;
      ctx.strokeStyle = 'rgba(61,155,255,.7)'; ctx.lineWidth = 1;
      ctx.beginPath(); ctx.moveTo(g.cx, p.y); ctx.lineTo(p.x, p.y); ctx.stroke();
      ctx.globalAlpha = a;
      const [hw, hh] = drawIcon(e, p.x, p.y, sc, color, foc > 0.6);
      const picked = S.sel.has(e.path);
      if (picked) {
        ctx.save(); ctx.strokeStyle = '#ffd166'; ctx.fillStyle = 'rgba(255,209,102,.16)'; ctx.lineWidth = 2;
        rrect(p.x - hw - 5, p.y - hh - 5, hw * 2 + 10, hh * 2 + 10, 7); ctx.fill(); ctx.stroke(); ctx.restore();
      }
      let x0 = p.x - hw, x1 = p.x + hw, y0 = p.y - hh, y1 = p.y + hh;
      if (p.z > -0.4 * g.R) {
        const right = p.side >= 0;
        const fs = clamp(12.5 * p.s * (1 + 0.2 * foc), 9, 20);
        const lx = right ? p.x + hw + 8 : p.x - hw - 8;
        const avail = (right ? g.W - g.panelW - lx : lx) - 8;
        const maxCh = Math.max(6, Math.floor(Math.min(avail, 280) / (fs * 0.55)));
        let name = e.name;
        if (name.length > maxCh) name = name.slice(0, maxCh - 1) + '…';
        ctx.globalAlpha = a * clamp((d - 0.3) / 0.4, 0.3, 1);
        ctx.font = (foc > 0.5 || hov ? '600 ' : '') + fs + 'px "Segoe UI", system-ui, sans-serif';
        ctx.fillStyle = picked ? '#ffe3a3' : '#e3eefc'; ctx.textBaseline = 'middle'; ctx.textAlign = right ? 'left' : 'right';
        const two = foc > 0.5;
        ctx.fillText(name, lx, p.y - (two ? fs * 0.6 : 0));
        let tw = ctx.measureText(name).width;
        if (two) {
          const sub = subLabel(e);
          ctx.font = (fs * 0.85) + 'px "Segoe UI", system-ui, sans-serif'; ctx.fillStyle = '#93aecf';
          ctx.fillText(sub, lx, p.y + fs * 0.75);
          tw = Math.max(tw, ctx.measureText(sub).width);
          y1 = Math.max(y1, p.y + fs * 1.4); y0 = Math.min(y0, p.y - fs * 1.3);
        }
        if (right) x1 = Math.max(x1, lx + tw); else x0 = Math.min(x0, lx - tw);
      }
      S.boxes.push({ i: p.i, z: p.z, x0: x0 - 3, x1: x1 + 3, y0: y0 - 3, y1: y1 + 3 });
    };
    const layers = items.map(p => ({ z: p.z, p }));
    for (let i = 1; i < pts.length; i++) layers.push({ z: (pts[i - 1].z + pts[i].z) / 2, a: pts[i - 1], b: pts[i], capA: i === 1 && lo === 0, capB: i === pts.length - 1 && hi === n - 1 });
    layers.sort((x, y) => x.z - y.z);
    for (const L of layers) { if (L.p) drawNode(L.p); else strokeSeg(L.a, L.b, baseFade, L.capA, L.capB); }
    ctx.restore(); ctx.globalAlpha = 1;
  }

  // Dims the last few items at each end of the list (and the coil between them), so the helix dissolves instead of
  // stopping short. Items near the focus are never dimmed, so the front item stays fully visible even when it is the
  // first or the last one.
  function endFade(idx, t, n) {
    const de = Math.max(0, Math.min(idx, n - 1 - idx));
    const w = clamp(1 - de / 7, 0, 1);
    const near = clamp((Math.abs(t) - 2) / 4, 0, 1);
    return 1 - 0.88 * w * near;
  }

  function hit(px, py) {
    let best = -1, bz = -Infinity;
    for (const b of S.boxes) if (px >= b.x0 && px <= b.x1 && py >= b.y0 && py <= b.y1 && b.z > bz) { bz = b.z; best = b.i; }
    return best;
  }


  // ---------- previews: audio player, image, document drawer ----------
  const AUDIO_EXT = new Set('mp3 wav ogg oga opus flac m4a aac weba'.split(' '));
  const LIST_EXT = /^m3u8?$/; // a playlist plays like a song: its tracks one after the other
  const extOfPath = q => { const b = q.slice(Math.max(q.lastIndexOf('/'), q.lastIndexOf('\\')) + 1), i = b.lastIndexOf('.'); return i > 0 ? b.slice(i + 1).toLowerCase() : ''; };
  const IMAGE_EXT = new Set('png jpg jpeg gif webp bmp svg avif ico'.split(' '));
  const DOC_EXT = new Set('docx odt rtf md markdown txt log xlsx xlsm ods csv tsv pptx odp'.split(' '));
  function previewKind(e) {
    if (e.dir) return '';
    if (AUDIO_EXT.has(e.ext) || LIST_EXT.test(e.ext || '')) return 'audio';
    if (IMAGE_EXT.has(e.ext)) return 'image';
    if (e.ext === 'pdf') return 'pdf';
    if (DOC_EXT.has(e.ext)) return 'doc';
    return '';
  }
  // The token travels in the query string for media elements only (they cannot send headers).
  const fileURL = p => '/api/file?path=' + encodeURIComponent(p) + '&t=' + encodeURIComponent(TOKEN);
  const ICONS = {
    play: 'M8 5v14l11-7z', pause: 'M6 5h4v14H6zM14 5h4v14h-4z', stop: 'M6 6h12v12H6z',
    start: 'M6 5h2v14H6zM20 5v14L9 12z', next: 'M16 5h2v14h-2zM4 5v14l11-7z',
  };
  function icon(name) {
    const ns = 'http://www.w3.org/2000/svg';
    const svg = document.createElementNS(ns, 'svg'), path = document.createElementNS(ns, 'path');
    svg.setAttribute('viewBox', '0 0 24 24'); svg.setAttribute('width', '18'); svg.setAttribute('height', '18');
    path.setAttribute('d', ICONS[name]); path.setAttribute('fill', 'currentColor');
    svg.append(path);
    return svg;
  }
  const fmtClock = t => { if (!isFinite(t)) return '0:00'; t = Math.floor(t); return Math.floor(t / 60) + ':' + String(t % 60).padStart(2, '0'); };

  // One "now playing" track for the whole session. It keeps playing while you scroll to other kinds of files or move
  // to another folder, and the player stays in the panel for as long as it is playing (or paused part-way). With the
  // play-persist LED lit, scrolling to another song in the same folder switches to it after a moment.
  let now = null;      // the track that has been started: { path, name, audio, root, label, toggle, ... }
  let fresh = null;    // a player prepared for the focused audio file that has not been started yet
  let shown = null;    // whichever of those is in the panel right now (Space controls it)
  let followOn = true; // the play-persist LED
  try { followOn = localStorage.getItem('helical.playpersist') !== '0'; } catch (err) { /* storage unavailable */ }
  const leds = new Set();
  function paintLeds() { leds.forEach(l => { l.classList.toggle('on', followOn); l.setAttribute('aria-checked', followOn ? 'true' : 'false'); }); }
  function setFollow(v) { followOn = v; try { localStorage.setItem('helical.playpersist', v ? '1' : '0'); } catch (err) { /* ignore */ } paintLeds(); }
  function disposePlayer(p) {
    if (!p) return;
    p.dead = true;
    try { p.audio.pause(); p.audio.removeAttribute('src'); p.audio.load(); } catch (err) { /* ignore */ }
    if (p.led) leds.delete(p.led);
  }
  const isPlaying = p => !!p && !p.audio.paused && !p.audio.ended;
  const isActive = p => !!p && (isPlaying(p) || (p.audio.currentTime > 0 && !p.audio.ended));
  function adopt(p) { // a player was started: it becomes the one that persists
    if (now === p) return;
    if (now) disposePlayer(now);
    now = p; if (fresh === p) fresh = null;
  }
  function makePlayer(e) {
    const audio = new Audio();
    audio.preload = 'metadata';
    const msg = h('div', { class: 'pvmsg' });
    const time = h('span', { class: 'time', text: '0:00 / 0:00' });
    const fill = h('div', { class: 'fill' }), bar = h('div', { class: 'seek', role: 'slider', 'aria-label': 'Seek', tabindex: '0' }, fill);
    const bPlay = h('button', { type: 'button', class: 'ic primary', title: 'Play / Pause (Space)', 'aria-label': 'Play' }, icon('play'));
    const bStop = h('button', { type: 'button', class: 'ic', title: 'Stop', 'aria-label': 'Stop' }, icon('stop'));
    const bStart = h('button', { type: 'button', class: 'ic', title: 'Back to start', 'aria-label': 'Back to start' }, icon('start'));
    const led = h('button', { type: 'button', class: 'led', role: 'switch', title: 'play-persist', 'aria-label': 'play-persist' });
    led.addEventListener('click', () => setFollow(!followOn));
    leds.add(led);
    const label = h('div', { class: 'nowname', hidden: true });
    const isList = LIST_EXT.test(e.ext || '');
    const p = { path: e.path, name: e.name, audio, led, label, queue: null, qi: 0, bad: 0 };
    const trk = h('div', { class: 'trk', 'aria-live': 'polite' });
    const setPlayIcon = playing => { bPlay.replaceChildren(icon(playing ? 'pause' : 'play')); bPlay.setAttribute('aria-label', playing ? 'Pause' : 'Play'); };
    p.toggle = () => { if (isList && !p.queue) return; if (audio.paused) { const pr = audio.play(); if (pr && pr.catch) pr.catch(() => {}); } else audio.pause(); };
    const paint = () => {
      const d = audio.duration, t = audio.currentTime;
      fill.style.width = (isFinite(d) && d > 0 ? Math.min(100, t / d * 100) : 0) + '%';
      time.textContent = fmtClock(t) + ' / ' + fmtClock(d);
      bar.setAttribute('aria-valuemin', '0'); bar.setAttribute('aria-valuemax', '100');
      bar.setAttribute('aria-valuenow', String(isFinite(d) && d > 0 ? Math.round(Math.min(100, t / d * 100)) : 0));
      bar.setAttribute('aria-valuetext', fmtClock(t) + ' of ' + fmtClock(d));
    };
    bPlay.addEventListener('click', p.toggle);
    const setTrack = (i, play) => {
      p.qi = i; const t = p.queue[i];
      trk.textContent = 'Track ' + (i + 1) + ' of ' + p.queue.length + ' · ' + t.title;
      audio.src = fileURL(t.path);
      if (play) { const pr = audio.play(); if (pr && pr.catch) pr.catch(() => {}); }
      paint();
    };
    const bNext = h('button', { type: 'button', class: 'ic', title: 'Next track', 'aria-label': 'Next track' }, icon('next'));
    bNext.addEventListener('click', () => { if (p.queue && p.qi + 1 < p.queue.length) setTrack(p.qi + 1, !audio.paused); });
    bStop.addEventListener('click', () => { audio.pause(); if (p.queue && p.qi !== 0) setTrack(0, false); else audio.currentTime = 0; paint(); });
    bStart.addEventListener('click', () => {
      if (p.queue && p.qi > 0 && audio.currentTime < 3) setTrack(p.qi - 1, !audio.paused); else audio.currentTime = 0;
      paint();
    });
    if (isList) { bStart.title = 'Previous track (or back to start)'; bStart.setAttribute('aria-label', 'Previous track or back to start'); }
    const seekTo = f => { if (isFinite(audio.duration)) { audio.currentTime = clamp(f, 0, 1) * audio.duration; paint(); } };
    bar.addEventListener('click', ev => { const r = bar.getBoundingClientRect(); seekTo((ev.clientX - r.left) / r.width); });
    bar.addEventListener('keydown', ev => {
      if (ev.key === 'ArrowRight') { audio.currentTime = Math.min(audio.duration || 0, audio.currentTime + 5); ev.preventDefault(); ev.stopPropagation(); }
      else if (ev.key === 'ArrowLeft') { audio.currentTime = Math.max(0, audio.currentTime - 5); ev.preventDefault(); ev.stopPropagation(); }
    });
    audio.addEventListener('play', () => { setPlayIcon(true); adopt(p); });
    audio.addEventListener('pause', () => setPlayIcon(false));
    audio.addEventListener('ended', () => {
      if (p.queue && p.qi + 1 < p.queue.length) { p.bad = 0; setTrack(p.qi + 1, true); return; }
      setPlayIcon(false);
      if (p.queue && p.qi !== 0) setTrack(0, false); else audio.currentTime = 0;
      paint();
    });
    audio.addEventListener('timeupdate', paint);
    audio.addEventListener('loadedmetadata', paint);
    audio.addEventListener('error', () => {
      if (!p.queue) { msg.textContent = 'This audio format cannot be played here. Use Open to play it in your default player.'; return; }
      // a track that will not play is skipped; if every one fails the playlist stops
      if (++p.bad < p.queue.length && p.qi + 1 < p.queue.length) { setTrack(p.qi + 1, true); return; }
      msg.textContent = 'Track ' + (p.qi + 1) + ' could not be played here, so the playlist stopped. Use Open to play it in your default player.';
      p.bad = 0;
    });
    if (isList) {
      msg.textContent = 'Reading playlist…';
      api('/api/m3u?path=' + encodeURIComponent(e.path)).then(info => {
        if (p.dead) return;
        p.queue = info.tracks.filter(t => t.path && AUDIO_EXT.has(extOfPath(t.path)));
        const skipped = info.tracks.length - p.queue.length;
        if (!p.queue.length) { msg.textContent = 'Nothing in this playlist can be played here' + (info.missing ? ': ' + fmtN(info.missing) + ' of its files are missing. Check the playlist below.' : '.'); return; }
        msg.textContent = skipped ? fmtN(skipped) + ' of ' + fmtN(info.tracks.length) + ' entries are skipped (missing, a web address, or a format this browser cannot play).' : '';
        setTrack(0, false);
      }).catch(err => { if (!p.dead) msg.textContent = err.message; });
    } else audio.src = fileURL(e.path);
    p.root = h('div', { class: 'player' }, label, h('div', { class: 'ctl' }, bStart, bPlay, ...(isList ? [bNext] : []), bStop, time, led), ...(isList ? [trk] : []), bar, msg);
    paintLeds();
    return p;
  }
  // Decide what the player area shows for the focused entry (e may be null).
  let followT = 0, lastDir = null, noFollowPath = null;
  function syncPlayer(e) {
    clearTimeout(followT);
    const dir = S.list ? S.list.path : null;
    const moved = dir === lastDir; lastDir = dir;       // false right after changing folder
    if (!moved) noFollowPath = e ? e.path : null;       // arriving on a song by navigating does not switch to it
    else if (!e || e.path !== noFollowPath) noFollowPath = null;
    const audioFocus = !!e && previewKind(e) === 'audio';
    if (fresh && (!audioFocus || fresh.path !== e.path)) { disposePlayer(fresh); fresh = null; }
    if (now && !isActive(now) && !(audioFocus && now.path === e.path)) { disposePlayer(now); now = null; }
    let p = null;
    if (isPlaying(now)) p = now;
    else if (audioFocus) {
      if (now && now.path === e.path) p = now;
      else { if (!fresh) fresh = makePlayer(e); p = fresh; }
    } else if (isActive(now)) p = now;
    shown = p;
    paudio.replaceChildren();
    if (p) {
      p.label.hidden = !!e && p.path === e.path; p.label.textContent = '♪ ' + p.name;
      paudio.append(p.root);
    }
    // a song is playing and the focus came to rest on a different song in this folder: switch to it
    if (isPlaying(now) && followOn && audioFocus && e.path !== now.path && e.path !== noFollowPath && AUDIO_PLAYABLE(e)) {
      const want = e.path;
      followT = setTimeout(() => {
        const c = curEntry();
        if (!c || c.path !== want || !followOn || !isPlaying(now)) return;
        const np = fresh && fresh.path === want ? fresh : makePlayer(c);
        fresh = np; shown = np;
        paudio.replaceChildren(); np.label.hidden = true; paudio.append(np.root);
        np.toggle(); // adopt() on 'play' retires the old track
      }, 300);
    }
  }
  const AUDIO_PLAYABLE = e => !!e && (AUDIO_EXT.has(e.ext) || LIST_EXT.test(e.ext || ''));
  function buildImage(e) {
    const msg = h('div', { class: 'pvmsg' });
    const img = h('img', { class: 'thumb', alt: 'Preview of ' + e.name });
    img.addEventListener('error', () => { img.hidden = true; msg.textContent = 'This image cannot be previewed.'; noPreview(e.path); });
    img.addEventListener('click', () => { if (!pvFailed.has(e.path)) { savePref(true); openDrawer(e, 'image'); } });
    img.title = 'Click to open a larger preview';
    img.src = fileURL(e.path);
    return h('div', { class: 'imgwrap' }, img, msg);
  }

  // Document drawer: slides out from behind the details panel.
  const dTitle = h('div', { class: 'dt' }), dBody = h('div', { class: 'db' });
  const dClose = h('button', { type: 'button', class: 'ic', title: 'Close (Esc)', 'aria-label': 'Close preview', onclick: () => closeDrawer(true) }, '✕');
  // Page | Text switch and a copy button (text mode only). Hidden for images.
  let mode = 'page';
  try { mode = localStorage.getItem('helical.pvmode') === 'text' ? 'text' : 'page'; } catch (err) { /* storage unavailable */ }
  const bPage = h('button', { type: 'button', onclick: () => setPvMode('page') }, 'Page'), bText = h('button', { type: 'button', onclick: () => setPvMode('text') }, 'Text');
  const dMode = h('div', { class: 'dmode', role: 'group', 'aria-label': 'Preview mode' }, bPage, bText);
  const dCopy = h('button', { type: 'button', class: 'dcopy', title: 'Copy the text to the clipboard', onclick: () => copyText() }, 'Copy text');
  dMode.hidden = dCopy.hidden = true;
  const drawer = h('aside', { id: 'drawer', 'aria-label': 'Document preview' }, h('div', { class: 'dh' }, dTitle, dMode, dCopy, dClose), dBody);
  document.body.append(drawer);
  let drawerSeq = 0, drawerOpen = false, drawerTimer = 0;
  // Whether the person wants the preview open; remembered between files and runs.
  let wantOpen = false;
  try { wantOpen = localStorage.getItem('helical.preview') === '1'; } catch (err) { /* storage unavailable */ }
  const savePref = v => { wantOpen = v; try { localStorage.setItem('helical.preview', v ? '1' : '0'); } catch (err) { /* ignore */ } };
  // The tab on the details panel's edge: appears for previewable documents and slides the preview out / in.
  const ptab = h('button', { type: 'button', id: 'ptab', title: 'Preview (P)', 'aria-label': 'Show preview', onclick: () => toggleDrawer() }, '\u25C2');
  document.body.append(ptab);
  // Files whose preview failed to load this run: the tab is hidden for them.
  const pvFailed = new Set();
  function noPreview(path) { pvFailed.add(path); const e = curEntry(); if (e && e.path === path) { ptab.classList.remove('show'); closeDrawer(false); } }
  const canPreview = (e, pk) => (pk === 'pdf' || (pk === 'doc' && e.size <= 20 << 20) || (pk === 'image' && e.size <= 64 << 20)) && !pvFailed.has(e.path);
  let caps = { pdftext: false };
  fetch('/api/caps', { headers: { 'X-HELICAL-Token': TOKEN } }).then(r => r.ok ? r.json() : null).then(c => { if (c) { caps = c; if (c.splash) showAbout(true); } }).catch(() => {});
  // What is currently loaded in the drawer, so the mode can change without reloading.
  let loaded = null; // { e, kind, node (page or iframe), text (string or null), notes }
  function blocksText(blocks, out, ind) {
    const plain = runs => (runs || []).map(r => r.t).join('');
    const counters = [];
    for (const b of blocks) {
      if (b.k !== 'li') counters.length = 0;
      if (b.k === 'table') {
        for (const row of b.rows || []) out.push(row.map(c => { const t = []; blocksText(c, t, ''); return t.join(' ').replace(/\s+/g, ' ').trim(); }).join('\t'));
        out.push('');
      } else if (b.k === 'li') {
        const l = b.l || 0; counters.length = l + 1;
        let mark = '\u2022'; if (b.ord) { counters[l] = (counters[l] || 0) + 1; mark = counters[l] + '.'; } else counters[l] = 0;
        out.push('  '.repeat(l) + mark + ' ' + plain(b.runs));
      } else if (b.k === 'code') { out.push(b.text || '', ''); }
      else { out.push(plain(b.runs), ''); }
    }
  }
  function setPvMode(m) { mode = m; try { localStorage.setItem('helical.pvmode', m); } catch (err) { /* ignore */ } showLoaded(); }
  async function showLoaded() {
    if (!loaded) return;
    const L = loaded, seq = drawerSeq;
    const textable = L.kind === 'doc' || (L.kind === 'pdf' && caps.pdftext);
    dMode.hidden = !textable;
    const asText = textable && mode === 'text';
    bPage.classList.toggle('on', !asText); bText.classList.toggle('on', asText);
    dCopy.hidden = !asText;
    dBody.querySelector('.dnotes')?.remove();
    if (!asText) {
      dBody.replaceChildren(L.node);
      if (L.notes && L.notes.length) dBody.append(h('div', { class: 'dnotes' }, L.notes.map(n => h('div', { text: n }))));
      dBody.scrollTop = 0; return;
    }
    if (L.text == null) {
      dBody.replaceChildren(h('div', { class: 'pvmsg', text: 'Reading text…' }));
      try {
        const d = await api('/api/pdftext?path=' + encodeURIComponent(L.e.path));
        L.text = d.text; if (d.truncated) L.notes = (L.notes || []).concat(['Text truncated: the document is very large.']);
      } catch (err) {
        if (seq !== drawerSeq) return;
        toast(err.message || 'The text could not be read.'); mode = 'page'; showLoaded(); return;
      }
    }
    if (seq !== drawerSeq) return;
    dBody.replaceChildren(h('pre', { class: 'txt', text: L.text, tabindex: '0' }));
    if (L.notes && L.notes.length) dBody.append(h('div', { class: 'dnotes' }, L.notes.map(n => h('div', { text: n }))));
    dBody.scrollTop = 0;
  }
  async function copyText() {
    const t = loaded && loaded.text;
    if (!t) return;
    let ok = false;
    try { await navigator.clipboard.writeText(t); ok = true; } catch (err) { /* fall back below */ }
    if (!ok) {
      const ta = h('textarea', { 'aria-hidden': 'true' }); ta.value = t; ta.style.cssText = 'position:fixed;left:-9999px;top:0';
      document.body.append(ta); ta.select();
      try { ok = document.execCommand('copy'); } catch (err) { ok = false; }
      ta.remove();
    }
    toast(ok ? 'Text copied' : 'Copy failed: select the text and press Ctrl+C');
  }
  function closeDrawer(byUser) {
    if (byUser) savePref(false);
    clearTimeout(drawerTimer);
    ptab.textContent = '\u25C2'; ptab.classList.remove('open'); ptab.setAttribute('aria-label', 'Show preview');
    if (!drawerOpen) return;
    drawerOpen = false; drawerSeq++;
    drawer.classList.remove('open');
    dBody.classList.remove('swap');
    dBody.replaceChildren(); // also unloads any PDF frame
    loaded = null; dMode.hidden = dCopy.hidden = true;
  }
  function toggleDrawer() {
    const e = curEntry(), pk = e && previewKind(e);
    if (!e || !canPreview(e, pk)) return false;
    if (drawerOpen) closeDrawer(true); else { savePref(true); openDrawer(e, pk); }
    return true;
  }
  // Called when the selection changes: the tab follows the file, and an open preview follows it too.
  function syncDrawer(e) {
    const pk = e ? previewKind(e) : '';
    const doc = !!e && canPreview(e, pk);
    ptab.classList.toggle('show', doc);
    if (!doc || !wantOpen) { closeDrawer(false); return; }
    clearTimeout(drawerTimer);
    drawerTimer = setTimeout(() => openDrawer(e, pk), drawerOpen ? 140 : 0); // brief debounce while flicking through files
  }
  function runsNode(runs) {
    const f = document.createDocumentFragment();
    for (const r of runs || []) {
      const cls = [r.b && 'b', r.i && 'i', r.u && 'u', r.s && 's', r.c && 'c', r.href && 'lnk'].filter(Boolean).join(' ');
      const sp = h('span', { class: cls || null, text: r.t });
      if (r.href) sp.title = r.href; // links are shown, never followed
      f.append(sp);
    }
    return f;
  }
  function renderBlocks(blocks, host) {
    const counters = [];
    for (const b of blocks) {
      if (b.k !== 'li') counters.length = 0;
      switch (b.k) {
        case 'h': host.append(h('div', { class: 'dh' + clamp(b.l || 1, 1, 6), role: 'heading', 'aria-level': String(clamp(b.l || 1, 1, 6)) }, runsNode(b.runs))); break;
        case 'quote': host.append(h('blockquote', {}, runsNode(b.runs))); break;
        case 'code': host.append(h('pre', {}, h('code', { text: b.text }))); break;
        case 'li': {
          const l = b.l || 0;
          counters.length = l + 1;
          let mark = '•';
          if (b.ord) { counters[l] = (counters[l] || 0) + 1; mark = counters[l] + '.'; } else counters[l] = 0;
          const row = h('div', { class: 'li' }, h('span', { class: 'mk', text: mark }), h('div', { class: 'lt' }, runsNode(b.runs)));
          row.style.marginLeft = (l * 18) + 'px';
          host.append(row);
          break;
        }
        case 'table': {
          const tb = h('tbody');
          for (const row of b.rows || []) {
            const tr = h('tr');
            for (const cell of row) { const td = h('td'); renderBlocks(cell, td); tr.append(td); }
            tb.append(tr);
          }
          host.append(h('div', { class: 'tw' }, h('table', {}, tb)));
          break;
        }
        default: host.append(h('p', {}, runsNode(b.runs)));
      }
    }
  }
  async function openDrawer(e, kind) {
    const seq = ++drawerSeq;
    const wasOpen = drawerOpen;
    drawerOpen = true;
    dTitle.textContent = e.name;
    ptab.textContent = '\u25B8'; ptab.classList.add('open'); ptab.setAttribute('aria-label', 'Hide preview');
    if (wasOpen) dBody.classList.add('swap'); // fade the old page while the new one loads
    else dBody.replaceChildren(h('div', { class: 'pvmsg', text: 'Loading…' }));
    drawer.classList.add('open');
    dMode.hidden = dCopy.hidden = true;
    if (kind === 'pdf') {
      const fr = h('iframe', { class: 'pdf', title: 'PDF preview of ' + e.name });
      fr.src = fileURL(e.path);
      loaded = { e, kind, node: fr, text: null, notes: [] };
      dBody.classList.remove('swap'); showLoaded();
      return;
    }
    if (kind === 'image') {
      const img = h('img', { class: 'big', alt: 'Preview of ' + e.name });
      img.addEventListener('load', () => { if (seq === drawerSeq) { dBody.replaceChildren(h('div', { class: 'imgpage' }, img)); dBody.classList.remove('swap'); } });
      img.addEventListener('error', () => { if (seq !== drawerSeq) return; toast('This image cannot be previewed.'); noPreview(e.path); });
      img.src = fileURL(e.path);
      return;
    }
    try {
      const d = await api('/api/doc?path=' + encodeURIComponent(e.path));
      if (seq !== drawerSeq) return;
      const page = h('div', { class: 'page' });
      renderBlocks(d.blocks || [], page);
      if (!page.childNodes.length) page.append(h('div', { class: 'pvmsg', text: 'This document has no text to show.' }));
      const lines = []; blocksText(d.blocks || [], lines);
      const notes = [].concat(d.truncated ? ['Preview truncated: the document is very large.'] : [], d.notes || []);
      loaded = { e, kind, node: page, text: lines.join('\n').replace(/\n{3,}/g, '\n\n').trim() + '\n', notes };
      dBody.classList.remove('swap'); showLoaded();
    } catch (err) {
      if (seq !== drawerSeq) return;
      toast(err.message || 'This file could not be previewed.'); noPreview(e.path);
    }
  }

  // ---------- detail panel ----------
  // Heading, rows and buttons are rebuilt only when the selection changes. Everything else
  // (rows, breakdowns) is updated in place, because stats arrive several times a second.
  const ph = { key: null, sw: null, nameEl: null, count: null, rows: {} };
  const headHost = h('div'), btnHost = h('div', { class: 'btns' }), pvHost = h('div', { class: 'pv' }), rowsHost = h('div', { class: 'rows' }), hashHost = h('div', { class: 'hashbox' }), m3uHost = h('div', { class: 'm3u' }), selHost = h('div', { class: 'sellist' });
  function mkRow(label) {
    const k = h('div', { class: 'k', text: label }), v = h('div', { class: 'v' });
    rowsHost.append(k, v);
    return { k, v, set(txt) { const hide = txt == null || txt === ''; k.hidden = v.hidden = hide; if (!hide && v.textContent !== txt) v.textContent = txt; } };
  }
  function mkBreakdown(rank) {
    const title = h('div', { class: 't' }), bar = h('div', { class: 'bar' }), leg = h('ul', { class: 'leg' });
    const root = h('div', { class: 'bd' }, title, bar, leg);
    let parts = null;
    return {
      root,
      update(titleText, bands, vals, fmt) {
        if (!parts || parts.bands !== bands) {
          bar.replaceChildren(); leg.replaceChildren();
          parts = { bands, items: bands.map(b => {
            const seg = h('span'), sw = h('span', { class: 'sw' }), n = h('span', { class: 'n', text: b.label }), v = h('span', { class: 'val' });
            seg.style.background = b.color; sw.style.background = b.color;
            bar.append(seg);
            const li = h('li', {}, sw, n, v); leg.append(li);
            return { b, seg, li, v };
          }) };
        }
        if (title.textContent !== titleText) title.textContent = titleText;
        const total = parts.items.reduce((a, it) => a + (vals[it.b.key] || 0), 0);
        for (const it of parts.items) {
          const w = vals[it.b.key] || 0;
          it.seg.style.width = (total ? w / total * 100 : 0) + '%';
          it.li.classList.toggle('dim', w === 0);
          const txt = w ? fmt(w) + ' · ' + Math.round(w / total * 100) + '%' : '–';
          if (it.v.textContent !== txt) it.v.textContent = txt;
        }
        if (rank) [...parts.items].sort((a, b) => (vals[b.b.key] || 0) - (vals[a.b.key] || 0)).forEach(it => leg.append(it.li));
      },
    };
  }
  const TYPE_BANDS = CATS.filter(c => c[0] !== 'folder').map(c => ({ key: c[0], label: c[1], color: c[2] }));
  const bdType = mkBreakdown(true), bdSize = mkBreakdown(false), bdAge = mkBreakdown(false), bdSub = mkBreakdown(false);
  // The panel is a column: scrolling details, a dim "more below" handle, and the audio player pinned to the bottom.
  const pscroll = h('div', { class: 'pscroll' }), paudio = h('div', { class: 'paudio' });
  const pmore = h('button', { type: 'button', id: 'pmore', title: 'More details below', 'aria-label': 'Scroll to more details', onclick: () => pscroll.scrollBy({ top: Math.max(120, pscroll.clientHeight * 0.8), behavior: 'smooth' }) }, '\u25BE');
  const pless = h('button', { type: 'button', id: 'pless', title: 'More details above', 'aria-label': 'Scroll to details above', onclick: () => pscroll.scrollBy({ top: -Math.max(120, pscroll.clientHeight * 0.8), behavior: 'smooth' }) }, '\u25B4');
  pscroll.append(headHost, btnHost, pvHost, rowsHost, hashHost, m3uHost, selHost, bdType.root, bdSize.root, bdAge.root, bdSub.root);
  panel.append(h('div', { class: 'pwrap' }, pscroll, pless, pmore), paudio);
  const updateMore = () => { pmore.classList.toggle('show', pscroll.scrollHeight - pscroll.scrollTop - pscroll.clientHeight > 12); pless.classList.toggle('show', pscroll.scrollTop > 12); };
  pscroll.addEventListener('scroll', updateMore, { passive: true });
  window.addEventListener('resize', updateMore);

  // ---------- checksums (only computed when a button is clicked) ----------
  // Click shows the checksum; Shift-click copies it (computing it first if needed). Results are remembered per file
  // (path, size and modified time) so asking again is instant, but nothing is ever read in advance.
  const HASHES = [['md5', 'MD5'], ['sha1', 'SHA-1'], ['sha256', 'SHA-256'], ['sha512', 'SHA-512']];
  const hashCache = new Map();
  let hashAbort = null;
  async function copyText(text) {
    try { await navigator.clipboard.writeText(text); return true; } catch (e) { /* fall back below */ }
    const ta = h('textarea', { 'aria-hidden': 'true' });
    ta.value = text; ta.style.cssText = 'position:fixed;left:-9999px;top:0;opacity:0';
    document.body.append(ta); ta.select();
    let ok = false; try { ok = document.execCommand('copy'); } catch (e) { /* ignore */ }
    ta.remove(); return ok;
  }
  function buildHash(e) {
    if (hashAbort) { hashAbort.abort(); hashAbort = null; }
    hashHost.replaceChildren();
    if (!e || e.dir) return;
    const out = h('div', { class: 'hv', hidden: true, 'aria-live': 'polite' });
    const btns = h('div', { class: 'hbtns' });
    const buttons = {};
    const keyOf = a => e.path + '|' + a + '|' + e.size + '|' + e.mod;
    const show = (a, label, txt, err) => {
      out.hidden = false; out.classList.toggle('err', !!err);
      out.replaceChildren(h('span', { class: 'hl', text: label }), document.createTextNode(txt));
      for (const k in buttons) buttons[k].classList.toggle('on', k === a && !err);
    };
    async function run(a, label, copy) {
      let sum = hashCache.get(keyOf(a));
      if (!sum) {
        if (hashAbort) hashAbort.abort();
        const ac = hashAbort = new AbortController();
        buttons[a].disabled = true; show(a, label, ' calculating…');
        try {
          const r = await api('/api/hash?algo=' + a + '&path=' + encodeURIComponent(e.path), { signal: ac.signal });
          sum = r.hash; hashCache.set(keyOf(a), sum);
        } catch (err) {
          if (err.name === 'AbortError') return;
          buttons[a].disabled = false; show(a, label, ' ' + err.message, true); return;
        } finally { if (hashAbort === ac) hashAbort = null; }
        buttons[a].disabled = false;
      }
      show(a, label, ' ' + sum);
      out.append(h('button', { type: 'button', class: 'hcopy', text: 'Copy', 'aria-label': 'Copy the ' + label + ' checksum',
        onclick: async () => toast((await copyText(sum)) ? 'Copied ' + label + ' checksum' : 'Could not copy – select the text instead') }));
      if (copy) toast((await copyText(sum)) ? 'Copied ' + label + ' checksum' : 'Could not copy – select the text instead');
    }
    for (const [a, label] of HASHES) {
      buttons[a] = h('button', { type: 'button', text: label, title: 'Click: show the ' + label + ' checksum, with a Copy button next to it (Shift-click or right-click copies at once)',
        onclick: ev => { run(a, label, ev.shiftKey); },
        oncontextmenu: ev => { ev.preventDefault(); run(a, label, true); } });
      btns.append(buttons[a]);
    }
    hashHost.append(h('div', { class: 'k', text: 'Checksum' }), btns, out);
  }
  // A playlist (.m3u / .m3u8) lists its tracks in File Details: number, title and the file as written; missing ones flagged.
  let m3uSeq = 0;
  async function buildM3U(e) {
    const seq = ++m3uSeq;
    m3uHost.replaceChildren();
    if (!e || e.dir || !/^m3u8?$/.test(e.ext || '')) return;
    let info;
    try { info = await api('/api/m3u?path=' + encodeURIComponent(e.path)); }
    catch (err) { if (seq === m3uSeq) m3uHost.append(h('div', { class: 'k', text: 'Playlist' }), h('div', { class: 'err', text: err.message })); return; }
    if (seq !== m3uSeq) return;
    const n = info.tracks.length;
    m3uHost.append(h('div', { class: 'k', text: 'Playlist' }),
      h('div', { class: 'm3us', text: fmtN(n) + (n === 1 ? ' track' : ' tracks') + (info.truncated ? ' (first ' + fmtN(n) + ' shown)' : '') + (info.missing ? ' · ' + fmtN(info.missing) + ' missing' : '') }));
    const list = h('ol', { class: 'm3ul' });
    info.tracks.slice(0, 1000).forEach((t, i) => {
      list.append(h('li', { class: t.missing ? 'gone' : '' },
        h('span', { class: 'tn', text: String(i + 1) }),
        h('span', { class: 'tt' }, h('span', { class: 'tl', text: t.title }), h('span', { class: 'tf', text: t.file + (t.missing ? ' · missing' : '') }))));
    });
    m3uHost.append(m3uChecker(e, info), list);
    if (n > 1000) m3uHost.append(h('div', { class: 'm3us', text: '+ ' + fmtN(n - 1000) + ' more not shown' }));
  }
  // Check playlist: reads the playlist and lists what is wrong; Fix saves a corrected copy next to it (never the original).
  function m3uChecker(e, info) {
    const out = h('div', { class: 'm3chk' });
    const bCheck = h('button', { type: 'button', class: 'm3btn', text: 'Check playlist', title: 'Look for problems: missing files, moved files, odd encoding, repeats' });
    async function run() {
      bCheck.disabled = true; out.replaceChildren(h('div', { class: 'm3us', role: 'status', text: 'Checking…' }));
      let rep;
      try { rep = await api('/api/m3u/check?path=' + encodeURIComponent(e.path)); }
      catch (err) { out.replaceChildren(h('div', { class: 'err', role: 'alert', text: err.message })); bCheck.disabled = false; return; }
      bCheck.disabled = false;
      const bad = rep.issues.filter(i => i.level === 'problem').length;
      const head = rep.clean ? 'No problems found. ' + fmtN(rep.tracks) + (rep.tracks === 1 ? ' track.' : ' tracks.')
        : (bad ? fmtN(bad) + (bad === 1 ? ' problem' : ' problems') : 'No problems') + (rep.issues.length - bad ? (bad ? ' and ' : ' · ') + fmtN(rep.issues.length - bad) + (rep.issues.length - bad === 1 ? ' note' : ' notes') : '') + ':';
      const ul = h('ul', { class: 'm3iss' });
      for (const i of rep.issues) {
        ul.append(h('li', { class: i.level }, h('span', { text: (i.count > 1 || i.kind === 'missing' || i.kind === 'duplicate' ? fmtN(i.count) + ' · ' : '') + i.text }),
          ...(i.example || []).map(x => h('span', { class: 'ex', text: x }))));
      }
      const optMiss = rep.missing ? h('input', { type: 'checkbox' }) : null, optDup = rep.dups ? h('input', { type: 'checkbox' }) : null;
      const can = !rep.inArchive && (rep.canFix || rep.missing || rep.dups);
      const bFix = h('button', { type: 'button', class: 'm3btn primary', text: 'Fix: save a corrected copy' });
      bFix.addEventListener('click', async () => {
        bFix.disabled = true;
        try {
          const res = await api('/api/m3u/fix', { method: 'POST', headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ path: e.path, removeMissing: !!(optMiss && optMiss.checked), removeDuplicates: !!(optDup && optDup.checked) }) });
          const made = res.created, dir = made.slice(0, Math.max(made.lastIndexOf('/'), made.lastIndexOf('\\')));
          toast('Saved “' + baseOf(made) + '” next to the original (' + fmtN(res.tracks) + ' tracks): ' + res.changes.join(', ') + '. The original was not changed.', 12000);
          if (S.list && S.list.path === dir) await reloadHere(made);
          kick();
        } catch (err) { toast(err.message, 6000); bFix.disabled = false; }
      });
      out.replaceChildren(h('div', { class: 'm3us', role: 'status', text: head }), ul,
        ...(optMiss ? [h('label', { class: 'chk' }, optMiss, h('span', { text: ' Also remove the ' + fmtN(rep.missing) + ' missing file' + (rep.missing === 1 ? '' : 's') }))] : []),
        ...(optDup ? [h('label', { class: 'chk' }, optDup, h('span', { text: ' Also remove ' + fmtN(rep.dups) + ' repeated track' + (rep.dups === 1 ? '' : 's') }))] : []),
        ...(can ? [bFix, h('div', { class: 'm3us', text: 'The original is never changed: the repaired playlist is saved beside it as “… (fixed)”.' })] : []),
        ...(rep.inArchive ? [h('div', { class: 'm3us', text: 'This playlist is inside an archive. Copy it out to repair it.' })] : []));
    }
    bCheck.addEventListener('click', run);
    // Select tracks: the playlist's files go on the Select list, a head start on a new playlist (or to Copy them with the playlist)
    const have = info.tracks.filter(t => t.path);
    const bAdd = h('button', { type: 'button', class: 'm3btn', text: 'Select tracks', title: 'Add this playlist\u2019s files to the Select list', disabled: have.length ? null : '' });
    bAdd.addEventListener('click', () => {
      let n = 0;
      for (const t of have) {
        if (S.sel.has(t.path)) continue;
        S.sel.set(t.path, { name: baseOf(t.path), path: t.path, dir: false, size: t.size || 0, mod: t.mod || 0, ext: extOfPath(t.path), hidden: false, link: false, arc: false });
        n++;
      }
      selChanged(); updateOps();
      const skipped = info.tracks.length - have.length;
      toast(fmtN(n) + (n === 1 ? ' track' : ' tracks') + ' added to the Select list' + (have.length - n ? ' (' + fmtN(have.length - n) + ' already there)' : '') + (skipped ? ' · ' + fmtN(skipped) + ' missing or web ' + (skipped === 1 ? 'entry' : 'entries') + ' left out' : ''), 6000);
    });
    return h('div', { class: 'm3wrap' }, h('div', { class: 'm3row' }, bCheck, bAdd), out);
  }
  const R = {};
  function buildHead(e) {
    syncDrawer(e);
    headHost.replaceChildren(); btnHost.replaceChildren(); pvHost.replaceChildren(); rowsHost.replaceChildren(); buildHash(e); buildM3U(e);
    ph.sw = h('span', { class: 'sw' });
    ph.nameEl = h('span', { text: e ? e.name : (S.list && S.list.crumbs.length ? S.list.crumbs[S.list.crumbs.length - 1].name : '') });
    ph.count = h('div', { class: 'pn' });
    headHost.append(h('div', { class: 'ph' }, ph.sw, ph.nameEl), ph.count);
    for (const k of ['type', 'size', 'mod', 'loc', 'hl', 'contents', 'newest', 'denied']) {
      R[k] = mkRow({ type: 'Type', size: 'Size', mod: 'Modified', loc: 'Location', hl: 'Hard links', contents: 'Contents', newest: 'Newest file', denied: 'Unreadable' }[k]);
    }
    if (e) {
      btnHost.append(...[
        h('button', { type: 'button', class: 'primary', text: e.arc ? 'Browse' : 'Open', onclick: () => openEntry(e) }),
        isSrv(e.path) ? null : h('button', { type: 'button', text: 'Show in folder', onclick: () => reveal(e) }),
        ph.selBtn = h('button', { type: 'button', class: 'selbtn', title: 'Add to the Select list (Shift-click does the same)', text: S.sel.has(e.path) ? 'Unselect' : 'Select',
          onclick: () => { if (S.sel.has(e.path)) S.sel.delete(e.path); else S.sel.set(e.path, e); S.anchor = e.path; selChanged(); } })].filter(Boolean));
      const pk = previewKind(e);
      if (pk === 'image') pvHost.append(buildImage(e));
    }
    syncPlayer(e);
  }
  function updateRows(e) {
    if (!e) { ph.count.textContent = 'Empty'; for (const k in R) R[k].set(null); ph.sw.style.background = NEUTRAL; return; }
    ph.sw.style.background = colorOf(e);
    ph.count.textContent = (selIndex() + 1) + ' of ' + S.view.length;
    const cat = CAT[catOf(e)];
    R.type.set(e.dir ? (e.link ? 'Folder (link, not counted)' : 'Folder') : cat.label + (e.ext ? ' (.' + e.ext + ')' : ''));
    R.mod.set(fmtDate(e.mod));
    R.loc.set(S.flat && e.rel ? S.list.path + sepOf(S.list.path) + e.rel : (S.list.path || 'This PC'));
    if (!e.dir) {
      R.size.set(fmtBytes(e.size) + ' (' + fmtN(e.size) + ' bytes)');
      R.hl.set(null); R.contents.set(null); R.newest.set(null); R.denied.set(null);
      return;
    }
    const st = statOf(e);
    if (e.link) { R.size.set('—'); R.hl.set(null); R.contents.set(null); R.newest.set(null); R.denied.set(null); return; }
    if (!st) { R.size.set(S.statsDone ? '—' : 'counting…'); R.hl.set(null); R.contents.set(null); R.newest.set(null); R.denied.set(null); return; }
    R.size.set(st.partial ? '~' + fmtBytes(st.apparent) + ' · counting…' : fmtBytes(st.bytes));
    R.hl.set(st.partial ? null : (st.apparent > st.bytes ? '+' + fmtBytes(st.apparent - st.bytes) + ' if counted per link' : 'None'));
    R.contents.set(fmtN(st.files) + ' files · ' + fmtN(st.dirs) + ' folders' + (st.partial ? ' so far' : ''));
    R.newest.set(st.newest ? fmtDate(st.newest) : (st.partial ? null : 'No files'));
    R.denied.set(st.denied ? fmtN(st.denied) + ' folder' + (st.denied === 1 ? '' : 's') : null);
  }
  function updateBreakdowns() {
    const files = S.entries.filter(e => !e.dir);
    const t = {}, sz = {}, ag = {};
    for (const e of files) {
      const c = catOf(e); t[c] = (t[c] || 0) + e.size;
      const sb = bandOf(SIZE_BANDS, e.size).key; sz[sb] = (sz[sb] || 0) + e.size;
      const ab = bandOf(AGE_BANDS, ageDays(e.mod)).key; ag[ab] = (ag[ab] || 0) + 1;
    }
    bdType.update('Files by type (ranked by bytes)', TYPE_BANDS, t, fmtBytes);
    bdSize.update('Files by size (weighted by bytes)', SIZE_BANDS, sz, fmtBytes);
    bdAge.update('Files by age (weighted by count)', AGE_BANDS, ag, fmtN);
    const byAge = S.mode === 'age', sub = {};
    for (const e of S.entries) {
      const st = statOf(e);
      if (!st) continue;
      const b = statBytes(st);
      if (byAge) { if (!st.newest) continue; const k = bandOf(AGE_BANDS, ageDays(st.newest)).key; sub[k] = (sub[k] || 0) + b; }
      else { const k = bandOf(SIZE_BANDS, b).key; sub[k] = (sub[k] || 0) + b; }
    }
    bdSub.update(byAge ? 'Subfolders by newest file (weighted by bytes)' : 'Subfolders by total size (weighted by bytes)', byAge ? AGE_BANDS : SIZE_BANDS, sub, fmtBytes);
  }
  function syncPanel() {
    if (!S.list) return;
    const e = curEntry();
    const key = e ? e.path : '#none:' + S.list.path;
    if (key !== ph.key) { ph.key = key; buildHead(e); }
    updateRows(e);
    updateBreakdowns();
    updateMore();
  }

  // ---------- busy indicator ----------
  // A small ring after the folder summary while anything is in progress: loading a folder, counting subfolders,
  // copying, or calculating a checksum. It appears only after a moment, so quick work does not make it flicker.
  let busySince = 0;
  function isBusy() { return S.loads > 0 || !S.statsDone || !!S.pasting || !!hashAbort; }
  setInterval(() => {
    const now = performance.now();
    if (!isBusy()) busySince = 0; else if (!busySince) busySince = now;
    $('stats').classList.toggle('busy', busySince > 0 && now - busySince > 200);
  }, 120);

  // ---------- the Select list (replaces the breakdowns in the details panel) ----------
  function applySelView() {
    const on = S.sel.size > 0;
    selHost.hidden = !on;
    for (const b of [bdType, bdSize, bdAge, bdSub]) b.root.hidden = on;
    if (ph.selBtn) ph.selBtn.textContent = (() => { const e = curEntry(); return e && S.sel.has(e.path) ? 'Unselect' : 'Select'; })();
    selHost.replaceChildren();
    if (!on) { updateMore(); return; }
    const items = [...S.sel.values()];
    let bytes = 0, dirs = 0;
    for (const e of items) { if (e.dir) dirs++; else bytes += e.size || 0; }
    const sum = fmtN(items.length) + (items.length === 1 ? ' item' : ' items') + (dirs ? ' · ' + fmtN(dirs) + (dirs === 1 ? ' folder' : ' folders') : '') + ' · ' + fmtBytes(bytes) + ' in files';
    selHost.append(h('div', { class: 't', text: 'Selected' }), h('div', { class: 'ssum', text: sum }));
    const ul = h('ul', { class: 'slist' });
    const SHOW = 400;
    items.slice(0, SHOW).forEach(e => {
      const sw = h('span', { class: 'sw' }); sw.style.background = colorOf(e);
      const name = h('button', { type: 'button', class: 'sname', title: e.path + '\nClick to go to it', text: e.name,
        onclick: () => go(parentOf(e.path), { focus: e.path }) });
      const where = h('div', { class: 'swhere', text: parentOf(e.path) });
      const sz = h('span', { class: 'ssz', text: e.dir ? 'folder' : fmtBytes(e.size) });
      const rm = h('button', { type: 'button', class: 'srm', title: 'Remove from the list', 'aria-label': 'Remove ' + e.name, text: '×',
        onclick: () => { S.sel.delete(e.path); selChanged(); } });
      ul.append(h('li', {}, sw, h('div', { class: 'smain' }, name, where), sz, rm));
    });
    selHost.append(ul);
    if (items.length > SHOW) selHost.append(h('div', { class: 'ssum', text: '+ ' + fmtN(items.length - SHOW) + ' more not shown' }));
    selHost.append(h('div', { class: 'sclear' }, h('button', { type: 'button', text: 'Clear', title: 'Empty the Select list (Esc)', onclick: clearSel })));
    updateMore();
  }

  // ---------- selection, copy, paste, new folder ----------
  // Plain click still opens. Shift-click does not open: it adds the item to the Select list shown in the details panel
  // (the same as the Select button). Ctrl-click (Cmd on a Mac) adds or removes one item; Shift+arrows add the items
  // they pass over; Ctrl+A adds everything shown; Esc or Clear empties the list. The list is cumulative: it stays
  // while you move between folders, so Copy can gather things from several places and Paste can drop them elsewhere.
  S.selRev = 0; S.moveLatch = false;
  S.sel = new Map(); S.anchor = null; S.clip = []; S.cut = false; S.pasting = null; S.shift = false;
  const baseOf = p => p.split(/[\\/]/).pop();
  const parentOf = p => { const q = p.replace(/[\\/][^\\/]*$/, ''); return /^[A-Za-z]:$/.test(q) ? q + '\\' : (q || '/'); };
  function selChanged() { S.selRev++; applySelView(); updateOps(); kick(); }
  function addAt(i) {
    const e = S.view[i]; if (!e) return;
    S.sel.set(e.path, e); S.anchor = e.path; selChanged();
  }
  function toggleAt(i) {
    const e = S.view[i]; if (!e) return;
    if (S.sel.has(e.path)) S.sel.delete(e.path); else S.sel.set(e.path, e);
    S.anchor = e.path; selChanged();
  }
  function selectAll() { S.view.forEach(e => S.sel.set(e.path, e)); selChanged(); announce(fmtN(S.sel.size) + ' selected'); }
  function clearSel() { if (!S.sel.size) return false; S.sel.clear(); selChanged(); announce('Selection cleared'); return true; }
  const hasTextSelection = () => { const t = window.getSelection && window.getSelection(); return !!(t && String(t).length); };
  // what Copy acts on: the selection, or the item at the front of the helix when nothing is selected
  function itemsForAction() {
    if (S.sel.size) return [...S.sel.values()];
    const e = curEntry(); return e ? [e] : [];
  }
  function copySel(cut) {
    const it = itemsForAction();
    if (!it.length) { toast(cut ? 'Nothing to cut' : 'Nothing to copy'); return; }
    S.clip = it.map(e => e.path); S.cut = !!cut;
    const what = it.length === 1 ? '“' + it[0].name + '”' : fmtN(it.length) + ' items';
    toast(cut ? 'Cut ' + what + ': Paste moves ' + (it.length === 1 ? 'it' : 'them') + ' (nothing moves until then)' : 'Copied ' + what);
    updateOps(); kick();
  }
  const cutSel = () => copySel(true);
  async function reloadHere(focusPath) {
    if (S.list) await go(S.list.path, { focus: focusPath, noAnim: true, flat: S.flat });
  }
  // the originals of moved items are gone: forget them in the Select list
  function forgetMoved(paths) {
    let n = 0;
    for (const p of paths) if (S.sel.delete(p)) n++;
    if (n) applySelView();
  }
  // Big moves ask twice: the first press arms the button (red outline) and says how many items; a second press within
  // six seconds goes ahead. Small ones just go. Moving removes originals, so only moves are gated.
  const BIG = 1000;
  function gate(key, n, text) {
    if (n < BIG) return true;
    key += ':' + n;
    if (S.armed && S.armed.key === key && Date.now() - S.armed.t < 6000) { S.armed = null; clearTimeout(S.armT); updateOps(); return true; }
    S.armed = { key, t: Date.now() };
    toast(text + ' Press again within 6 seconds to confirm.', 6000);
    clearTimeout(S.armT); S.armT = setTimeout(() => { S.armed = null; updateOps(); }, 6000);
    updateOps();
    return false;
  }
  async function zipSel(move) {
    if (S.pasting) return;
    if (!S.list || !S.list.path) { toast('Open a folder to make the zip in'); return; }
    const it = itemsForAction();
    if (!it.length) { toast('Nothing to zip'); return; }
    if (move && !gate('mzip', it.length, 'Move to Zip will remove ' + fmtN(it.length) + ' original items once the zip is verified.')) return;
    const dest = S.list.path, ac = new AbortController(), paths = it.map(e => e.path);
    S.pasting = ac; updateOps();
    toast((move ? 'Moving to a zip' : 'Zipping') + '… (Esc cancels)', 600000);
    let res = null, msg = '';
    try {
      res = await api('/api/zip', { method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ dest, sources: paths, move: !!move }), signal: ac.signal });
    } catch (err) {
      msg = err.name === 'AbortError' ? 'Zip cancelled. Nothing was removed.' : err.message;
    }
    S.pasting = null;
    if (res) {
      const made = res.created || [];
      msg = (move ? 'Moved ' + fmtN(res.moved || 0) + ' into “' : 'Zipped into “') + baseOf(made[0]) + '”';
      if (res.renamed) msg += ' (renamed so nothing was overwritten)';
      if (res.skipped && res.skipped.length) msg += ' · ' + (res.skipped.length + (res.more || 0)) + ' note' + (res.skipped.length + (res.more || 0) === 1 ? '' : 's') + ': ' + res.skipped[0];
      if (move) forgetMoved(res.removed || []);
      if (S.list && S.list.path === dest) await reloadHere(made[0]);
    } else if (S.list && S.list.path === dest) await reloadHere(null);
    toast(msg, res && res.skipped && res.skipped.length ? 9000 : 5000);
    updateOps(); kick();
  }
  async function paste() {
    if (!S.clip.length || S.pasting) return;
    if (!S.list || !S.list.path) { toast('Open a folder to paste into'); return; }
    if (S.cut && (onSrv() || S.clip.some(isSrv))) { toast('Moving to or from a server is not available yet: Copy, Paste, then delete the originals', 8000); return; }
    if (S.cut && !gate('paste', S.clip.length, 'Paste will move ' + fmtN(S.clip.length) + ' items (the originals are removed once copied).')) return;
    const dest = S.list.path, ac = new AbortController();
    S.pasting = ac; updateOps();
    const mv = S.cut;
    toast((mv ? 'Moving' : 'Copying') + '… (Esc cancels)', 600000);
    let res = null, msg = '';
    try {
      res = await api('/api/paste', { method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ dest, sources: S.clip, move: mv }), signal: ac.signal });
    } catch (err) {
      msg = err.name === 'AbortError' ? (mv ? 'Move cancelled. Anything already moved stays moved.' : 'Paste cancelled. Anything already copied was kept.') : err.message;
    }
    S.pasting = null;
    if (res) {
      const made = res.created || [];
      const verb = mv ? 'Moved' : 'Pasted';
      msg = !made.length ? 'Nothing was ' + verb.toLowerCase() : made.length === 1 ? verb + ' “' + baseOf(made[0]) + '”' : verb + ' ' + fmtN(made.length) + ' items';
      if (mv) { forgetMoved(res.removed || []); const gone = new Set(res.removed || []); S.clip = S.clip.filter(p => !gone.has(p)); if (!S.clip.length) S.cut = false; }
      if (res.renamed) msg += ' (' + res.renamed + ' renamed so nothing was overwritten)';
      if (res.skipped && res.skipped.length) msg += ' · ' + (res.skipped.length + (res.more || 0)) + ' skipped: ' + res.skipped[0];
      if (S.list && S.list.path === dest) {
        await reloadHere(made[0]);
      }
    } else if (S.list && S.list.path === dest) await reloadHere(null);
    toast(msg, res && res.skipped && res.skipped.length ? 9000 : 5000);
    updateOps(); kick();
  }

  // ---------- name dialog: New folder, New file, Rename and Playlist share one ----------
  // A modal dialog: the name, (for a new file) the file type, a checkbox that adds today's date as _yyyy-MM-dd, and a
  // line that shows exactly what the result will be called. OK and Cancel; Esc cancels; Tab stays inside.
  const EXT_CHOICES = [['txt', 'Plain text'], ['md', 'Markdown (formatted notes)'], ['csv', 'Comma-separated values (spreadsheet data)'],
    ['json', 'JSON data'], ['html', 'Web page'], ['xml', 'XML data'], ['yaml', 'YAML settings'], ['ini', 'Settings file'], ['log', 'Log file'], ['m3u', 'Music playlist']];
  const localDate = () => { const d = new Date(), z = n => String(n).padStart(2, '0'); return d.getFullYear() + '-' + z(d.getMonth() + 1) + '-' + z(d.getDate()); };
  let dlg = null, dlgN = 0;
  function closeDlg() {
    if (!dlg) return;
    const { back, restore, onClose } = dlg; dlg = null; back.remove();
    if (onClose) onClose();
    for (const el of document.querySelectorAll('#hdr, #main, #ops, #panel, #foot, #help, #htab, #htab2')) el.inert = false;
    if (restore && document.contains(restore) && !restore.disabled) restore.focus();
  }
  function askName(o) {
    closeDlg();
    const id = 'dlg' + (++dlgN), restore = document.activeElement;
    const inp = h('input', { type: 'text', id: id + 'n', value: o.value || '', spellcheck: 'false', autocomplete: 'off', 'aria-describedby': id + 'p' });
    const err = h('div', { class: 'derr', role: 'alert' });
    const prev = h('p', { class: 'dprev', id: id + 'p', 'aria-live': 'polite' });
    const chk = h('input', { type: 'checkbox', id: id + 'd' });
    let sel = null, other = null, fixed = null;
    const nameRow = h('div', { class: 'drow' }, inp);
    if (o.ext === 'fixed') { fixed = h('span', { class: 'dext', text: '.' + o.fixedExt }); nameRow.append(fixed); }
    let typeRow = null;
    if (o.ext === 'choose') {
      sel = h('select', { id: id + 't' }, ...EXT_CHOICES.map(([e, m]) => h('option', { value: e, text: '.' + e + '  ' + m })), h('option', { value: '*', text: 'Other: type your own extension…' }));
      other = h('input', { type: 'text', id: id + 'x', placeholder: 'e.g. rtf', spellcheck: 'false', autocomplete: 'off', 'aria-label': 'Your own extension', hidden: true });
      typeRow = h('div', { class: 'dfield' }, h('label', { for: id + 't', text: 'File type' }), h('div', { class: 'drow' }, sel, other));
    }
    const extNow = () => fixed ? o.fixedExt : sel ? (sel.value === '*' ? other.value.trim().replace(/^\./, '') : sel.value) : '';
    const finalName = () => {
      let stem = inp.value.trim(), e = extNow();
      if (o.renameFile) { const m = /^(.*[^.])\.([^.]+)$/.exec(stem); if (m) { stem = m[1]; e = m[2]; } else e = ''; }
      return stem + (chk.checked ? '_' + localDate() : '') + (e ? '.' + e : '');
    };
    const refresh = () => { prev.textContent = inp.value.trim() ? o.previewLead + ': ' + finalName() : ''; err.textContent = ''; };
    const ok = h('button', { type: 'button', class: 'primary', text: o.okText });
    const no = h('button', { type: 'button', text: 'Cancel', onclick: closeDlg });
    const box = h('div', { id: 'dlg', role: 'dialog', 'aria-modal': 'true', 'aria-labelledby': id + 't0' },
      h('h2', { id: id + 't0', text: o.title }),
      o.where ? h('p', { class: 'dwhere' }, o.whereLead || 'In', ': ', h('b', { text: o.where })) : null,
      h('div', { class: 'dfield' }, h('label', { for: id + 'n', text: o.label }), nameRow),
      typeRow,
      h('label', { class: 'dchk', for: id + 'd' }, chk, ' Add today’s date to the name (_yyyy-MM-dd)'),
      prev, err, h('div', { class: 'prow' }, ok, no));
    const back = h('div', { id: 'dlgback' }, box);
    const submit = async () => {
      if (!inp.value.trim()) { err.textContent = 'Type a name first.'; inp.focus(); return; }
      if (sel && sel.value === '*' && !other.value.trim()) { err.textContent = 'Type the extension you want, or pick one from the list.'; other.focus(); return; }
      ok.disabled = true;
      try { await o.run({ name: inp.value, ext: extNow(), date: chk.checked }); closeDlg(); }
      catch (e) { ok.disabled = false; err.textContent = e.message; inp.focus(); }
    };
    ok.addEventListener('click', submit);
    inp.addEventListener('input', refresh); chk.addEventListener('change', refresh);
    if (sel) { sel.addEventListener('change', () => { other.hidden = sel.value !== '*'; refresh(); if (sel.value === '*') other.focus(); }); other.addEventListener('input', refresh); }
    box.addEventListener('keydown', ev => {
      ev.stopPropagation(); // nothing behind the dialog sees these keys
      if (ev.key === 'Escape') { ev.preventDefault(); closeDlg(); return; }
      if (ev.key === 'Enter' && ev.target.tagName !== 'BUTTON' && !(ev.target.tagName === 'SELECT')) { ev.preventDefault(); submit(); return; }
      if (ev.key === 'Tab') {
        const f = [...box.querySelectorAll('input:not([hidden]), select, button')].filter(x => !x.disabled);
        const i = f.indexOf(document.activeElement);
        if (ev.shiftKey && i <= 0) { ev.preventDefault(); f[f.length - 1].focus(); }
        else if (!ev.shiftKey && i === f.length - 1) { ev.preventDefault(); f[0].focus(); }
      }
    });
    for (const el of document.querySelectorAll('#hdr, #main, #ops, #panel, #foot, #help, #htab, #htab2')) el.inert = true;
    document.body.append(back);
    dlg = { back, restore };
    refresh();
    inp.focus();
    if (o.selectStem) { const m = /^(.*[^.])\.[^.]+$/.exec(inp.value); inp.setSelectionRange(0, m ? m[1].length : inp.value.length); } else inp.select();
  }
  const dlgBase = () => ({ where: S.list.path, date: true });
  // Delete (Shift + Cut, or the Delete key): permanent, so it asks first, says exactly what goes, and Cancel is the default.
  function confirmDelete(o) {
    closeDlg();
    const id = 'dlg' + (++dlgN), restore = document.activeElement, it = o.items, pv = o.pv;
    const err = h('div', { class: 'derr', role: 'alert' });
    const nf = it.filter(e => !e.dir).length, nd = it.length - nf;
    const what = it.length === 1 ? '“' + it[0].name + '”' : fmtN(it.length) + ' items';
    const parts = [];
    if (pv.dirs) parts.push(fmtN(pv.dirs) + (pv.dirs === 1 ? ' folder' : ' folders'));
    if (pv.files) parts.push(fmtN(pv.files) + (pv.files === 1 ? ' file' : ' files'));
    const sum = (pv.capped ? 'more than ' : '') + parts.join(' and ') + (pv.bytes ? ' · ' + fmtBytes(pv.bytes) : '');
    const list = h('ul', { class: 'dlist' });
    it.slice(0, 6).forEach(e => list.append(h('li', { text: (e.dir ? '▸ ' : '') + e.path })));
    if (it.length > 6) list.append(h('li', { class: 'more', text: '…and ' + fmtN(it.length - 6) + ' more' }));
    const no = h('button', { type: 'button', class: 'primary', text: 'Cancel', onclick: closeDlg });
    const ok = h('button', { type: 'button', class: 'danger', text: 'Delete' });
    const box = h('div', { id: 'dlg', class: 'ddel', role: 'alertdialog', 'aria-modal': 'true', 'aria-labelledby': id + 't0', 'aria-describedby': id + 'd' },
      h('h2', { id: id + 't0', text: 'Delete ' + what + '?' }),
      h('p', { id: id + 'd', text: 'Are you sure you want to delete ' + (it.length === 1 ? 'this ' + (nd ? 'folder' : 'file') : 'these ' + (nd && !nf ? 'folders' : nf && !nd ? 'files' : 'items')) + '? ' + (sum ? 'That is ' + sum + '. ' : '') + 'They are deleted for good: there is no Trash or Recycle Bin, and this cannot be undone.' }),
      list, pv.refused && pv.refused.length ? h('p', { class: 'derr', text: 'Will be left alone: ' + pv.refused.join('; ') }) : null,
      err, h('div', { class: 'prow' }, no, ok));
    const back = h('div', { id: 'dlgback' }, box);
    ok.addEventListener('click', async () => {
      ok.disabled = no.disabled = true;
      try { await o.run(); closeDlg(); } catch (e) { ok.disabled = no.disabled = false; err.textContent = e.message; no.focus(); }
    });
    box.addEventListener('keydown', ev => {
      ev.stopPropagation();
      if (ev.key === 'Escape') { ev.preventDefault(); closeDlg(); return; }
      if (ev.key === 'Tab') {
        const f = [...box.querySelectorAll('button')].filter(x => !x.disabled);
        const i = f.indexOf(document.activeElement);
        if (ev.shiftKey && i <= 0) { ev.preventDefault(); f[f.length - 1].focus(); }
        else if (!ev.shiftKey && i === f.length - 1) { ev.preventDefault(); f[0].focus(); }
      }
    });
    for (const el of document.querySelectorAll('#hdr, #main, #ops, #panel, #foot, #help, #htab, #htab2')) el.inert = true;
    document.body.append(back);
    dlg = { back, restore };
    no.focus();
  }
  async function deleteSel() {
    const it = itemsForAction();
    if (!it.length) { toast('Nothing to delete'); return; }
    if (S.pasting) return;
    const paths = it.map(e => e.path), json = { 'Content-Type': 'application/json' };
    let pv;
    try { pv = await api('/api/deletepreview', { method: 'POST', headers: json, body: JSON.stringify({ paths }) }); }
    catch (err) { toast(err.message); return; }
    confirmDelete({ items: it, pv, run: async () => {
      const res = await api('/api/delete', { method: 'POST', headers: json, body: JSON.stringify({ paths, confirm: true }) });
      const gone = new Set(res.removed || []);
      for (const p of gone) S.sel.delete(p);
      S.clip = S.clip.filter(p => !gone.has(p)); if (!S.clip.length) S.cut = false;
      selChanged();
      if (S.list) await reloadHere();
      const n = gone.size;
      toast('Deleted ' + (n === 1 ? '“' + baseOf([...gone][0]) + '”' : fmtN(n) + ' items') + (res.skipped && res.skipped.length ? ' · ' + res.skipped[0] : ''), 8000);
      announce('Deleted ' + fmtN(n) + (n === 1 ? ' item' : ' items')); updateOps(); kick();
    } });
  }
  // ---------- servers (SFTP) ----------
  // A server folder's path is sftp://name/path. The program asks for a password only when a server needs one, and
  // keeps it in memory until Quit or Disconnect. A new server's fingerprint is shown once and must be accepted; a
  // changed one is refused.
  const isSrv = p => typeof p === 'string' && p.startsWith('sftp://');
  const onSrv = () => !!(S.list && isSrv(S.list.path));
  // modal shows a small dialog the same way the others do (focus kept inside, Esc closes) and returns its parts.
  function modal(title, parts, buttons, opt) {
    closeDlg();
    const id = 'dlg' + (++dlgN), restore = document.activeElement;
    const err = h('div', { class: 'derr', role: 'alert' });
    const box = h('div', { id: 'dlg', class: (opt && opt.cls) || '', role: opt && opt.alert ? 'alertdialog' : 'dialog', 'aria-modal': 'true', 'aria-labelledby': id + 't0' },
      h('h2', { id: id + 't0', text: title }), ...parts, err, h('div', { class: 'prow' }, ...buttons));
    box.addEventListener('keydown', ev => {
      ev.stopPropagation();
      if (ev.key === 'Escape') { ev.preventDefault(); closeDlg(); return; }
      if (ev.key === 'Enter' && opt && opt.onEnter && ev.target.tagName === 'INPUT') { ev.preventDefault(); opt.onEnter(); return; }
      if (ev.key === 'Tab') {
        const f = [...box.querySelectorAll('input:not([hidden]), select, button')].filter(x => !x.disabled);
        const i = f.indexOf(document.activeElement);
        if (ev.shiftKey && i <= 0) { ev.preventDefault(); f[f.length - 1].focus(); }
        else if (!ev.shiftKey && i === f.length - 1) { ev.preventDefault(); f[0].focus(); }
      }
    });
    for (const el of document.querySelectorAll('#hdr, #main, #ops, #panel, #foot, #help, #htab, #htab2')) el.inert = true;
    const back = h('div', { id: 'dlgback' }, box);
    document.body.append(back);
    dlg = { back, restore, onClose: opt && opt.onClose };
    return { box, err, id };
  }
  // askPassword resolves to the password, or null when cancelled.
  function askPassword(info) {
    return new Promise(done => {
      let answered = false;
      const finish = v => { if (!answered) { answered = true; done(v); } };
      const pw = h('input', { type: 'password', autocomplete: 'off', spellcheck: 'false' });
      const ok = h('button', { type: 'button', class: 'primary', text: 'Log in' });
      const no = h('button', { type: 'button', text: 'Cancel', onclick: () => closeDlg() });
      const go = () => { if (!pw.value) { m.err.textContent = 'Type the password first.'; pw.focus(); return; } const v = pw.value; finish(v); closeDlg(); };
      ok.addEventListener('click', go);
      const who = (info.user ? info.user + '@' : '') + info.host + (info.port && info.port !== 22 ? ':' + info.port : '');
      const m = modal('Log in to ' + info.host, [
        h('p', { class: 'dwhere' }, 'As: ', h('b', { text: who })),
        h('div', { class: 'dfield' }, h('label', { text: 'Password' }), h('div', { class: 'drow' }, pw)),
        h('p', { class: 'dtext', text: 'Kept in memory until you quit or disconnect. Never saved.' })
      ], [ok, no], { onEnter: go, onClose: () => finish(null) });
      pw.id = m.id + 'pw'; m.box.querySelector('label').setAttribute('for', pw.id);
      if (info.reason === 'wrong') m.err.textContent = 'That password was not accepted. Try again.';
      pw.focus();
    });
  }
  // askTrust shows a new server's fingerprint; resolves true when the person accepts it.
  function askTrust(info) {
    return new Promise(done => {
      let answered = false;
      const finish = v => { if (!answered) { answered = true; done(v); } };
      const t = info.keyType || '', kt = t === 'ssh-ed25519' ? 'ed25519' : t.startsWith('ecdsa') ? 'ecdsa' : t === 'ssh-rsa' ? 'rsa' : t.replace(/^ssh-/, '');
      const ok = h('button', { type: 'button', class: 'primary', text: 'Trust and connect', onclick: () => { finish(true); closeDlg(); } });
      const no = h('button', { type: 'button', text: 'Cancel', onclick: () => closeDlg() });
      modal('New server: ' + info.host, [
        h('p', { class: 'dtext', text: 'This is the first time this computer connects to ' + info.host + '. Its fingerprint is:' }),
        h('p', { class: 'dfp' }, h('span', { text: kt.toUpperCase() + ' ' }), h('code', { text: info.fingerprint })),
        h('p', { class: 'dtext', text: 'To be sure it is really that computer, compare it with what the server shows for: ssh-keygen -lf /etc/ssh/ssh_host_' + kt + '_key.pub. Once trusted it is remembered, and a server that later shows a different fingerprint is refused.' })
      ], [ok, no], { onClose: () => finish(false) });
      no.focus();
    });
  }
  function showHostChanged(info) {
    const ok = h('button', { type: 'button', class: 'primary', text: 'OK', onclick: () => closeDlg() });
    modal('Not connected: ' + (info.host || 'server') + ' has changed', [
      h('p', { class: 'dtext', text: 'The server’s identity is not the one this computer remembers. Someone may be pretending to be it, or it was reinstalled.' }),
      h('p', { class: 'dfp' }, 'It now shows ', h('code', { text: info.fingerprint || '' })),
      h('p', { class: 'dtext', text: 'If you know it was reinstalled, remove its old line from ' + (info.file || 'your known_hosts file') + ', then connect again.' })
    ], [ok], { alert: true });
    ok.focus();
  }
  // serverLogin walks through password and fingerprint until connected. Resolves to the server's home folder, or
  // null when cancelled. Two requests that need the same server share one log-in.
  const logins = new Map();
  function serverLogin(info) {
    if (logins.has(info.conn)) return logins.get(info.conn);
    const p = (async () => {
      let pw = '', trust = '', cur = info;
      for (let i = 0; i < 8; i++) {
        if (cur.error === 'need_login') { pw = await askPassword(cur); if (pw === null) return null; }
        else if (cur.error === 'host_unknown') { if (!await askTrust(cur)) return null; trust = cur.fingerprint; }
        else { if (cur.error === 'host_changed') showHostChanged(cur); return null; }
        toast('Connecting to ' + cur.host + '…', 20000);
        try {
          const r = await api('/api/servers/connect', { method: 'POST', headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ conn: info.conn, password: pw, trust }) }, true);
          toast('Connected to ' + cur.host); announce('Connected to ' + cur.host);
          return r.path;
        } catch (e) {
          const d = e.data;
          if (!d || !['need_login', 'host_unknown', 'host_changed'].includes(d.error)) { toast(e.message, 9000); return null; }
          cur = d;
        }
      }
      return null;
    })();
    logins.set(info.conn, p);
    p.finally(() => logins.delete(info.conn));
    return p;
  }
  // connectTo opens a server: connects (asking what is needed) and goes to its home folder.
  async function connectTo(conn) {
    closeDlg();
    toast('Connecting to ' + conn + '…', 20000);
    let path = null;
    try {
      const r = await api('/api/servers/connect', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ conn }) }, true);
      path = r.path;
    } catch (e) {
      if (e.data && ['need_login', 'host_unknown', 'host_changed'].includes(e.data.error)) path = await serverLogin(e.data);
      else { toast(e.message, 9000); return; }
    }
    if (path) go(path);
  }
  async function openServers() {
    let list = [];
    try { list = (await api('/api/servers')).servers || []; } catch (e) { toast(e.message); return; }
    const inp = h('input', { type: 'text', placeholder: 'name, user@name or user@name:port', spellcheck: 'false', autocomplete: 'off' });
    const conBtn = h('button', { type: 'button', class: 'primary', text: 'Connect' });
    const close = h('button', { type: 'button', text: 'Close', onclick: () => closeDlg() });
    const ul = h('ul', { class: 'srvlist', 'aria-label': 'Servers' });
    const fill = l => {
      ul.replaceChildren();
      if (!l.length) ul.append(h('li', { class: 'dtext', text: 'No servers yet. Type one below, for example pi@raspberrypi.local' }));
      for (const s of l) {
        const who = s.user + '@' + s.host + (s.port !== 22 ? ':' + s.port : '');
        const main = h('button', { type: 'button', class: 'srvgo', title: s.connected ? 'Open ' + s.conn : 'Connect to ' + s.conn,
          onclick: () => s.connected ? (closeDlg(), go(s.path)) : connectTo(s.conn) },
          h('b', { text: s.conn }), h('span', { text: (who !== s.conn ? who + ' · ' : '') + (s.connected ? 'connected' : s.config ? 'from ~/.ssh/config' : 'used before') }));
        const li = h('li', { class: s.connected ? 'on' : '' }, main);
        if (s.connected) li.append(h('button', { type: 'button', text: 'Disconnect', 'aria-label': 'Disconnect ' + s.conn, onclick: () => drop(s.conn, false) }));
        else if (!s.config) li.append(h('button', { type: 'button', text: 'Forget', 'aria-label': 'Forget ' + s.conn, onclick: () => drop(s.conn, true) }));
        ul.append(li);
      }
    };
    const drop = async (conn, forget) => {
      try {
        const r = await api('/api/servers/disconnect', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ conn, forget }) });
        fill(r.servers || []);
        if (!forget) toast('Disconnected from ' + conn + '. Its password is forgotten.');
        if (S.list && S.list.path.startsWith('sftp://' + conn + '/')) goHome();
      } catch (e) { m.err.textContent = e.message; }
    };
    const connect = () => {
      const v = inp.value.trim().replace(/^sftp:\/\//, '').replace(/\/.*$/, '');
      if (!v || /\s/.test(v)) { m.err.textContent = 'Type a server as name, user@name or user@name:port.'; inp.focus(); return; }
      connectTo(v);
    };
    conBtn.addEventListener('click', connect);
    const m = modal('Servers', [
      ul,
      h('div', { class: 'dfield' }, h('label', { text: 'Connect to' }), h('div', { class: 'drow' }, inp, conBtn)),
      h('p', { class: 'dtext', text: 'SFTP, the file part of SSH: it works with a Raspberry Pi, a Linux machine and most web hosts. Hosts in ~/.ssh/config are listed. A password is kept only until you quit or disconnect, never saved.' })
    ], [close], { cls: 'dsrv', onEnter: connect });
    inp.id = m.id + 'c'; m.box.querySelectorAll('label')[0].setAttribute('for', inp.id);
    fill(list);
    (ul.querySelector('button') || inp).focus();
  }
  $('srvbtn').addEventListener('click', openServers);

  async function settingsCall(body) {
    const r = await api('/api/settings', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
    applyPrefs(r); return r;
  }
  function openSettings() {
    closeDlg();
    const id = 'dlg' + (++dlgN), restore = document.activeElement, err = h('div', { class: 'derr', role: 'alert' });
    const startLimit = prefs.limitInForce;
    const osRm = reduceMq.matches;
    const rm = h('input', { type: 'checkbox', id: id + 'rm' });
    const hc = h('input', { type: 'checkbox', id: id + 'hc' });
    const tm = h('input', { type: 'checkbox', id: id + 'tm', 'aria-describedby': id + 'tn' });
    const tmNote = h('span', { class: 'dnote', id: id + 'tn' });
    const lim = h('select', { id: id + 'lim', 'aria-describedby': id + 'ln' });
    const rmNote = h('span', { class: 'dnote', id: id + 'rn', text: osRm ? 'Your system already asks for reduced motion, so this stays on.' : 'Stops the spinning and gliding. If your system asks for reduced motion, that is followed anyway.' });
    rm.setAttribute('aria-describedby', id + 'rn');
    const limNote = h('span', { class: 'dnote', id: id + 'ln' });
    const fill = () => {
      rm.checked = osRm || prefs.reduceMotion === true; rm.disabled = osRm;
      hc.checked = !!prefs.highContrast;
      tm.checked = !!prefs.themeMatch; tm.disabled = !themeCanDo();
      tmNote.textContent = !themeCanDo() ? 'Your browser does not share the system accent colour, so the background stays blue (Firefox and Safari share it).' : 'The soft background behind the helix takes its colour from your desktop theme and follows it when it changes. Buttons and the helix stay blue. Not used with High contrast.';
      lim.textContent = '';
      for (const n of prefs.limits) {
        const o = h('option', { value: String(n), text: fmtN(n) + (n === 20000 ? ' (default)' : '') });
        if (n === prefs.limitInForce) o.selected = true;
        lim.append(o);
      }
      if (!prefs.limits.includes(prefs.limitInForce)) { const o = h('option', { value: String(prefs.limitInForce), text: fmtN(prefs.limitInForce) + ' (from the command line)' }); o.selected = true; lim.append(o); }
      lim.disabled = prefs.limitFixed;
      limNote.textContent = prefs.limitFixed ? 'Set with -max when the program was started, so it is fixed for this run.' : 'The most items one folder listing or Flatten shows. Bigger is slower and uses more memory; the banner tells you when a list was cut short.';
    };
    const send = async body => { err.textContent = ''; try { await settingsCall(body); fill(); } catch (e) { err.textContent = e.message; fill(); } };
    const cur = o => ({ set: Object.assign({ reduceMotion: prefs.reduceMotion, highContrast: prefs.highContrast, limit: prefs.limit, scale: prefs.scale || 0, themeMatch: !!prefs.themeMatch }, o) });
    rm.addEventListener('change', () => send(cur({ reduceMotion: rm.checked ? true : null })));
    hc.addEventListener('change', () => send(cur({ highContrast: hc.checked })));
    tm.addEventListener('change', () => send(cur({ themeMatch: tm.checked })));
    lim.addEventListener('change', () => send(cur({ limit: Number(lim.value) === 20000 ? 0 : Number(lim.value) })));
    const reset = h('button', { type: 'button', text: 'Reset to defaults', onclick: () => send({ reset: true }) });
    const done = h('button', { type: 'button', class: 'primary', text: 'Done', onclick: closeDlg });
    const box = h('div', { id: 'dlg', class: 'dset', role: 'dialog', 'aria-modal': 'true', 'aria-labelledby': id + 't0' },
      h('h2', { id: id + 't0', text: 'Settings' }),
      h('p', { class: 'dnote', text: 'Changes apply straight away and are remembered.' }),
      h('fieldset', { class: 'dgrp' }, h('legend', { text: 'Accessibility' }),
        h('label', { class: 'dchk', for: id + 'rm' }, rm, 'Reduce motion'), rmNote,
        h('label', { class: 'dchk', for: id + 'hc' }, hc, 'High contrast'),
        h('span', { class: 'dnote', text: 'Brighter text and stronger outlines. If your system asks for more contrast, that is followed anyway.' }),
        h('p', { class: 'dnote', style: 'margin-left:0', text: 'Size: use your browser’s zoom (Ctrl and + or −). The native build has its own size setting.' })),
      h('fieldset', { class: 'dgrp' }, h('legend', { text: 'Appearance' }),
        h('label', { class: 'dchk', for: id + 'tm' }, tm, 'Match my desktop theme'), tmNote),
      h('label', { class: 'dlab', for: id + 'lim', text: 'Largest folder listing' }), lim, limNote,
      err, h('div', { class: 'prow' }, reset, done));
    box.addEventListener('keydown', ev => {
      ev.stopPropagation();
      if (ev.key === 'Escape') { ev.preventDefault(); closeDlg(); return; }
      if (ev.key === 'Tab') {
        const f = [...box.querySelectorAll('button, input, select')].filter(x => !x.disabled);
        const i = f.indexOf(document.activeElement);
        if (ev.shiftKey && i <= 0) { ev.preventDefault(); f[f.length - 1].focus(); }
        else if (!ev.shiftKey && i === f.length - 1) { ev.preventDefault(); f[0].focus(); }
      }
    });
    fill();
    for (const el of document.querySelectorAll('#hdr, #main, #ops, #panel, #foot, #help, #htab, #htab2')) el.inert = true;
    const back = h('div', { id: 'dlgback' }, box);
    document.body.append(back);
    dlg = { back, restore, onClose: () => { if (prefs.limitInForce !== startLimit && S.list) reloadHere(); } };
    (rm.disabled ? hc : rm).focus();
  }
  // ---- the right-click menu: what can be done here, with its keys. Arrow keys, Home/End, Enter or Space to choose,
  // Esc to close; the same menu opens from the keyboard's Menu key or Shift+F10.
  let cmenu = null;
  const isMac = /Mac|iPhone|iPad/.test(navigator.platform || '');
  const MOD = isMac ? '\u2318' : 'Ctrl+';
  function closeCtx(refocus) {
    if (!cmenu) return;
    const { el, restore, off } = cmenu; cmenu = null; off(); el.remove();
    if (refocus && restore && restore.focus && document.contains(restore)) restore.focus();
  }
  function ctxItems(e) {
    const many = S.sel.size > 1, one = !!e;
    const rows = [];
    if (e) {
      rows.push({ label: e.dir || e.arc ? 'Open folder' : 'Open', key: 'Enter', act: () => openEntry(e) });
      rows.push({ label: 'Show in folder', key: '', act: () => reveal(e), off: isSrv(e.path) });
      if (!e.dir && !e.arc) rows.push({ label: 'Preview', key: 'P', act: () => { toggleDrawer(); } });
      rows.push('-');
      rows.push({ label: S.sel.has(e.path) ? 'Remove from Select list' : 'Add to Select list', key: MOD + 'Space', act: () => toggleAt(selIndex()) });
    }
    if (e) {
      rows.push({ label: 'Select all', key: MOD + 'A', act: selectAll });
      rows.push('-');
      rows.push({ label: 'Copy', key: MOD + 'C', act: () => copySel(false) });
      rows.push({ label: 'Cut', key: MOD + 'X', act: () => copySel(true) });
    }
    rows.push({ label: 'Paste', key: MOD + 'V', act: paste, off: !S.clip.length || !S.list || !S.list.path });
    if (e) {
      rows.push({ label: 'Rename', key: 'F2', act: renameSel, off: S.flat || many });
      rows.push({ label: 'Delete', key: 'Delete', act: deleteSel });
    }
    rows.push('-');
    rows.push({ label: 'New folder', key: 'F10', act: newFolder });
    rows.push({ label: 'New file', key: '', act: newFile });
    return rows;
  }
  function openCtx(x, y, e, viaKey) {
    closeCtx(false); closeDlg();
    const restore = document.activeElement;
    const many = S.sel.size > 1;
    const head = e ? (S.sel.size && !(S.sel.size === 1 && S.sel.has(e.path)) ? fmtN(S.sel.size) + ' selected' : e.name) : (S.list && S.list.path ? baseOf(S.list.path) || S.list.path : 'This folder');
    const el = h('div', { id: 'ctx', role: 'menu', 'aria-label': 'Actions for ' + head });
    el.append(h('div', { class: 'cxh', role: 'presentation', text: head }));
    const btns = [];
    for (const r of ctxItems(e)) {
      if (r === '-') { el.append(h('div', { class: 'cxs', role: 'separator' })); continue; }
      const b = h('button', { type: 'button', role: 'menuitem', tabindex: '-1', class: 'cxi' },
        h('span', { class: 'cxl', text: r.label }), h('span', { class: 'cxk', 'aria-hidden': 'true', text: r.key }));
      if (r.key) b.setAttribute('aria-keyshortcuts', r.key.replace('\u2318', 'Meta+').replace('Ctrl+', 'Control+'));
      if (r.off) b.setAttribute('aria-disabled', 'true');
      b.addEventListener('click', ev => { ev.stopPropagation(); if (r.off) return; closeCtx(false); if (restore && restore.focus && restore !== document.body) restore.focus(); r.act(); });
      b.addEventListener('mousemove', () => { if (document.activeElement !== b) b.focus(); });
      el.append(b); btns.push(b);
    }
    document.body.append(el);
    const w = el.offsetWidth, hgt = el.offsetHeight;
    el.style.left = Math.max(4, Math.min(x, innerWidth - w - 4)) + 'px';
    el.style.top = Math.max(4, Math.min(y, innerHeight - hgt - 4)) + 'px';
    const onDown = ev => { if (!el.contains(ev.target)) closeCtx(false); };
    const onOut = () => closeCtx(false);
    const onWheel = ev => { if (!el.contains(ev.target)) closeCtx(false); };
    document.addEventListener('mousedown', onDown, true);
    window.addEventListener('blur', onOut); window.addEventListener('resize', onOut);
    window.addEventListener('wheel', onWheel, { passive: true, capture: true });
    const off = () => { document.removeEventListener('mousedown', onDown, true); window.removeEventListener('blur', onOut); window.removeEventListener('resize', onOut); window.removeEventListener('wheel', onWheel, { passive: true, capture: true }); };
    cmenu = { el, restore, off };
    el.addEventListener('keydown', ev => {
      ev.stopPropagation();
      const i = btns.indexOf(document.activeElement), k = ev.key;
      if (k === 'Escape') { ev.preventDefault(); closeCtx(true); }
      else if (k === 'Tab') { ev.preventDefault(); closeCtx(true); }
      else if (k === 'ArrowDown') { ev.preventDefault(); btns[(i + 1) % btns.length].focus(); }
      else if (k === 'ArrowUp') { ev.preventDefault(); btns[i < 0 ? btns.length - 1 : (i - 1 + btns.length) % btns.length].focus(); }
      else if (k === 'Home') { ev.preventDefault(); btns[0].focus(); }
      else if (k === 'End') { ev.preventDefault(); btns[btns.length - 1].focus(); }
      else if (k === 'ContextMenu' || (k === 'F10' && ev.shiftKey)) { ev.preventDefault(); closeCtx(true); }
      else if (k.length === 1 && /\S/.test(k) && !ev.ctrlKey && !ev.metaKey && !ev.altKey) { // type the first letter of an item
        const c = k.toLowerCase(), n = btns.length;
        for (let o = 1; o <= n; o++) { const b = btns[(i + o + n) % n]; if (b.textContent.toLowerCase().startsWith(c)) { b.focus(); break; } }
      }
    });
    if (viaKey) btns[0].focus(); else { el.tabIndex = -1; el.focus(); } // with the mouse, nothing is lit until you move; the arrow keys then start at the top
  }
  function newFolder() {
    if (!S.list || !S.list.path) { toast('Open a folder first'); return; }
    const parent = S.list.path;
    askName({ ...dlgBase(), title: 'Create new folder', label: 'Folder name', value: 'New folder', okText: 'Create', previewLead: 'Will be created as', whereLead: 'In',
      run: async v => {
        const r = await api('/api/mkdir', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ parent, name: v.name, date: v.date }) });
        if (S.list && S.list.path === parent) await reloadHere(r.path);
        toast('Created “' + baseOf(r.path) + '”'); announce('Created folder ' + baseOf(r.path)); updateOps(); kick();
      } });
  }
  function newFile() {
    if (!S.list || !S.list.path) { toast('Open a folder first'); return; }
    const parent = S.list.path;
    askName({ ...dlgBase(), title: 'Create new file', label: 'File name', value: 'New file', ext: 'choose', okText: 'Create', previewLead: 'Will be created as', whereLead: 'In',
      run: async v => {
        const r = await api('/api/newfile', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ parent, name: v.name, ext: v.ext, date: v.date }) });
        if (S.list && S.list.path === parent) await reloadHere(r.path);
        toast('Created “' + baseOf(r.path) + '”'); announce('Created file ' + baseOf(r.path)); updateOps(); kick();
      } });
  }
  // Rename acts on the Select list's one item, or on the item at the front when nothing is selected.
  const renameTarget = () => S.sel.size === 1 ? [...S.sel.values()][0] : S.sel.size ? null : curEntry();
  function renameSel() {
    if (S.flat) { toast('Unflatten first: Rename works in the folder itself'); return; }
    if (S.sel.size > 1) { toast('Rename works on one item: clear the Select list, or leave one selected'); return; }
    const e = renameTarget();
    if (!e) { toast('Nothing to rename'); return; }
    const oldPath = e.path;
    askName({ ...dlgBase(), where: parentOf(oldPath), title: 'Rename', label: 'New name', value: e.name, okText: 'Rename', previewLead: 'Will be renamed to', whereLead: 'In',
      renameFile: !e.dir, selectStem: !e.dir,
      run: async v => {
        const r = await api('/api/rename', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ path: oldPath, name: v.name, date: v.date }) });
        if (r.path !== oldPath) {
          if (S.sel.has(oldPath)) S.sel.delete(oldPath);       // the Select list and the copied list follow the new name
          S.clip = S.clip.map(p => p === oldPath ? r.path : p);
        }
        await reloadHere(r.path);
        if (S.sel.size === 0 && r.path !== oldPath) { /* it was not selected; nothing to restore */ }
        toast('Renamed “' + e.name + '” to “' + baseOf(r.path) + '”'); announce('Renamed to ' + baseOf(r.path)); selChanged(); updateOps();
      } });
  }

  const SVGNS = 'http://www.w3.org/2000/svg';
  function svgIcon(paths) {
    const s = document.createElementNS(SVGNS, 'svg');
    for (const [k, v] of [['viewBox', '0 0 20 20'], ['width', '16'], ['height', '16'], ['fill', 'none'], ['stroke', 'currentColor'], ['stroke-width', '1.6'], ['stroke-linecap', 'round'], ['stroke-linejoin', 'round'], ['aria-hidden', 'true']]) s.setAttribute(k, v);
    for (const d of paths) { const p = document.createElementNS(SVGNS, 'path'); p.setAttribute('d', d); s.append(p); }
    return s;
  }
  const lab = t => h('span', { text: t });
  const sepOf = p => (p.indexOf('\\') >= 0 && p.indexOf('/') < 0) ? '\\' : '/';
  const bNew = h('button', { type: 'button', id: 'opnew', title: 'Create new folder', 'aria-label': 'Create new folder', onclick: () => newFolder() },
    svgIcon(['M2.5 5.5A1.5 1.5 0 0 1 4 4h4l1.8 2H16a1.5 1.5 0 0 1 1.5 1.5v7A1.5 1.5 0 0 1 16 16H4a1.5 1.5 0 0 1-1.5-1.5z', 'M10 9v4', 'M8 11h4']));
  const bNewFile = h('button', { type: 'button', id: 'opnewfile', title: 'Create new file', 'aria-label': 'Create new file', onclick: () => newFile() },
    svgIcon(['M5 2.5h6l4 4v11H5z', 'M11 2.5v4h4', 'M10 9.5v5', 'M7.5 12h5']));
  const bRename = h('button', { type: 'button', id: 'oprename', title: 'Rename (F2)', 'aria-label': 'Rename', onclick: () => renameSel() },
    svgIcon(['M3.5 16.5l1-4 9-9 3 3-9 9z', 'M11.5 5.5l3 3', 'M3 18h14']));
  const cutLab = lab('Cut');
  const bCut = h('button', { type: 'button', id: 'opcut', 'aria-label': 'Cut', onclick: ev => (ev.shiftKey ? deleteSel() : cutSel()) },
    svgIcon(['M6.8 7.2L16 15.25', 'M6.8 12.8L16 4.75', 'M2.6 5.5a2.4 2.4 0 1 0 4.8 0a2.4 2.4 0 1 0-4.8 0', 'M2.6 14.5a2.4 2.4 0 1 0 4.8 0a2.4 2.4 0 1 0-4.8 0']), cutLab);
  const copyLab = lab('Copy');
  const bCopy = h('button', { type: 'button', id: 'opcopy', title: 'Copy (Ctrl+C)', 'aria-label': 'Copy', onclick: ev => (ev.shiftKey ? renameSel() : copySel(false)) },
    svgIcon(['M7.5 7.5h9v9h-9z', 'M4.5 12.5v-9h9']), copyLab);
  const bPaste = h('button', { type: 'button', id: 'oppaste', title: 'Paste (Ctrl+V)', 'aria-label': 'Paste', onclick: () => paste() },
    svgIcon(['M5.5 5.5h9v11h-9z', 'M8 3.5h4v3H8z']), lab('Paste'));
  // The three buttons live in a bar that hides at the left edge (just under the folder summary line) and slides out
  // when you hover its tab, or when you click the tab to keep it open.
  // Send to Zip: puts the Select list (or the front item) in a new zip. Hold Shift and it becomes Move to Zip (yellow):
  // the originals are removed once the zip has been read back and checked.
  const zipLab = lab('to Zip');
  const bZip = h('button', { type: 'button', id: 'opzip', 'aria-label': 'Send to Zip', onclick: ev => zipSel(ev.shiftKey || moving()) },
    svgIcon(['M4 3.5h12v13H4z', 'M10 3.5v2', 'M10 7v1.6', 'M10 10.4v1.6', 'M8.4 13.4h3.2v3.1H8.4z']), zipLab);
  // Holding Shift is not possible for everyone (one hand, sticky keys, a switch), so Move mode does the same thing as a toggle.
  const moving = () => S.shift || S.moveLatch;
  const bMove = h('button', { type: 'button', id: 'opmove', 'aria-pressed': 'false', 'aria-label': 'Move mode for Send to Zip', onclick: () => {
      S.moveLatch = !S.moveLatch; updateOps();
      announce(S.moveLatch ? 'Move mode on: Send to Zip will remove the originals once the zip is verified' : 'Move mode off: Send to Zip keeps the originals'); } },
    svgIcon(['M3 10h11', 'M10.5 6.5 14 10l-3.5 3.5', 'M17 4v12']), lab('Move'));
  window.addEventListener('keydown', ev => { if (ev.key === 'Shift' && !S.shift) { S.shift = true; updateOps(); } });
  window.addEventListener('keyup', ev => { if (ev.key === 'Shift' && S.shift) { S.shift = false; updateOps(); } });
  window.addEventListener('blur', () => { if (S.shift) { S.shift = false; updateOps(); } });
  // Playlist: an M3U of the music among the Select list (or the front item), made in this folder with bare file names
  // so it works when copied to a player together with the music. It is added to the Select list, ready to Copy.
  const MUSIC = new Set('mp3 m4a m4b aac ogg oga opus flac wav wma aif aiff mp2 mpc ape wv'.split(' '));
  const isMusic = e => e && !e.dir && MUSIC.has(e.ext);
  const bList = h('button', { type: 'button', id: 'opplaylist', 'aria-label': 'Make playlist', onclick: () => makePlaylist() },
    svgIcon(['M3 5h9', 'M3 9h9', 'M3 13h5', 'M15 13.5V5l3-1', 'M12.6 13.5a2.4 2 0 1 0 4.8 0a2.4 2 0 1 0-4.8 0']), lab('Playlist'));
  function makePlaylist() {
    if (S.pasting) return;
    if (!S.list || !S.list.path) { toast('Open a folder to make the playlist in'); return; }
    const it = itemsForAction(), music = it.filter(isMusic);
    if (!music.length) { toast('Select some music files first'); return; }
    const dest = S.list.path;
    const crumb = S.list.crumbs && S.list.crumbs.length ? S.list.crumbs[S.list.crumbs.length - 1].name : '';
    askName({ ...dlgBase(), where: dest, whereLead: 'The playlist will be saved in', title: 'Name the playlist', label: 'Playlist name',
      value: crumb && crumb !== 'This PC' ? crumb : 'Playlist', ext: 'fixed', fixedExt: 'm3u', okText: 'Make playlist', previewLead: 'Will be saved as',
      run: v => finishPlaylist(dest, it, v) });
  }
  async function finishPlaylist(dest, it, v) {
    let res = null;
    res = await api('/api/playlist', { method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ dest, sources: it.map(e => e.path), name: v.name, date: v.date }) });
    const made = res.created[0];
    for (const e of it) S.sel.delete(e.path); // only the playlist stays selected, so a Copy does not drag the music along by accident
    let msg = 'Playlist “' + baseOf(made) + '” saved in ' + dest + ' (' + fmtN(res.items) + ' track' + (res.items === 1 ? '' : 's') + ') and selected. To copy it with its music, open its details and press Select tracks';
    if (res.skipped && res.skipped.length) msg += ' · ' + res.skipped[0];
    if (S.list && S.list.path === dest) {
      await reloadHere(made);
      const e = S.entries.find(x => x.path === made);
      if (e) { S.sel.set(e.path, e); applySelView(); }
    }
    toast(msg, 9000); updateOps(); kick();
  }
  // Flatten: every file from every subfolder as one list. The icon is a stack of folders' contents pouring into one row.
  const bFlat = h('button', { type: 'button', id: 'opflat', 'aria-label': 'Flatten', 'aria-pressed': 'false', onclick: () => toggleFlat() },
    svgIcon(['M3 4.5h14', 'M5.5 8l4.5 3.5L14.5 8', 'M3 14.5h14', 'M3 17h14']), lab('Flatten'));
  function toggleFlat() {
    if (!S.list || !S.list.path) return;
    const e = curEntry();
    if (S.flat) go(S.list.path, { focus: e && e.path, noAnim: true });
    else go(S.list.path, { flat: true });
  }
  // ---- help slide-out: tab at the left edge under the File actions tab; F1 toggles; Esc closes
  const helpEl = $('help');
  const HMOD = /Mac|iPhone|iPad/.test(navigator.platform || '') ? 'Cmd+' : 'Ctrl+';
  const HELP = [
    ['Move', [['Scroll or arrow keys', 'Up / down'], ['Jump to a name', 'type a letter'], ['Up a folder', 'Backspace, Alt+Up'], ['Home folder', '~'], ['Filter', '/']]],
    ['Open and select', [['Bring forward, then open', 'Click'], ['Add to Select list', 'Shift-click, ' + HMOD + 'Space'], ['Select all', HMOD + 'A'], ['Preview', 'P']]],
    ['Act', [['Copy, Cut, Paste', HMOD + 'C / X / V'], ['Rename, Delete', 'F2, Delete'], ['New folder', 'F10'], ['Actions menu', 'Right-click, Menu key'], ['File actions bar', 'F9']]],
    ['Other', [['Servers (SFTP)', 'Servers button'], ['Settings', ','], ['About', '?'], ['This help', 'F1']]],
  ];
  helpEl.append(h('h2', { text: 'Help and shortcuts' }));
  for (const [title, rows] of HELP) {
    helpEl.append(h('h3', { text: title }));
    const dl = h('dl');
    for (const [a, k] of rows) dl.append(h('div', { class: 'hr' }, h('dt', { text: a }), h('dd', { text: k })));
    helpEl.append(dl);
  }
  helpEl.append(h('div', { class: 'hfoot' }, h('span', { class: 'hver', id: 'hver' }), h('span', { class: 'hsite' }, h('a', { href: 'https://cstevens.ca', target: '_blank', rel: 'noopener noreferrer', text: 'https://cstevens.ca' }))));
  const chev = () => svgIcon(['M7.5 4.5 12.5 10l-5 5.5']);
  const htab = h('button', { type: 'button', id: 'htab', class: 'htab', title: 'Help and shortcuts (F1)', 'aria-label': 'Help and shortcuts', 'aria-controls': 'help', 'aria-expanded': 'false' }, chev());
  const htab2 = h('button', { type: 'button', id: 'htab2', class: 'htab', title: 'Close help (F1)', 'aria-label': 'Close help', 'aria-controls': 'help', hidden: '' }, chev());
  document.body.append(htab, htab2);
  function setHelp(on) {
    helpEl.hidden = !on; htab2.hidden = !on;
    if (on) $('hver').textContent = caps.version ? 'Version ' + caps.version : '';
    htab.classList.toggle('ghost', on);
    htab.setAttribute('aria-expanded', on ? 'true' : 'false');
    htab.title = on ? 'Close help (F1)' : 'Help and shortcuts (F1)';
    htab.setAttribute('aria-label', on ? 'Close help' : 'Help and shortcuts');
  }
  const helpOpen = () => !helpEl.hidden;
  const toggleHelp = () => { setHelp(!helpOpen()); return helpOpen(); };
  htab.addEventListener('click', toggleHelp); htab2.addEventListener('click', () => { setHelp(false); htab.focus(); });
  let opsTabToggle = null;
  const opsTab = h('button', { type: 'button', class: 'tab', title: 'Show or hide (F9): New folder, New file, Rename, Cut, Copy, Paste, to Zip, Playlist, Flatten', 'aria-label': 'File actions', 'aria-expanded': 'false' }, svgIcon(['M7.5 4.5 12.5 10l-5 5.5']));
  const toggleOps = () => { const on = $('ops').classList.toggle('pin'); opsTab.setAttribute('aria-expanded', on ? 'true' : 'false'); return on; };
  opsTab.addEventListener('click', toggleOps);
  opsTabToggle = toggleOps;
  $('ops').append(bNew, bNewFile, bRename, bCut, bCopy, bPaste, bZip, bMove, bList, bFlat, opsTab);
  // A button's description shows in the strip under the buttons, not as a floating tooltip over them.
  const opHint = h('div', { class: 'ophint', 'aria-hidden': 'true' });
  $('ops').append(opHint);
  const stripTitle = el => { const t = el.getAttribute && el.getAttribute('title'); if (t) { el.dataset.t = t; el.removeAttribute('title'); if (el === opHot) opHint.textContent = t; } };
  let opHot = null;
  const showHint = el => { opHot = el; opHint.textContent = el ? (el.dataset.t || '') : ''; };
  for (const el of $('ops').querySelectorAll('button')) stripTitle(el);
  new MutationObserver(ms => { for (const m of ms) stripTitle(m.target); }).observe($('ops'), { attributes: true, attributeFilter: ['title'], subtree: true });
  $('ops').addEventListener('mouseover', ev => { const b = ev.target.closest && ev.target.closest('button'); showHint(b); });
  $('ops').addEventListener('mouseout', ev => { if (!ev.relatedTarget || !$('ops').contains(ev.relatedTarget)) showHint(null); });
  $('ops').addEventListener('focusin', ev => showHint(ev.target.closest && ev.target.closest('button')));
  $('ops').addEventListener('focusout', () => showHint(null));
  function updateOps() {
    const here = !!(S.list && S.list.path);
    bNew.disabled = !here || S.flat;
    bNewFile.disabled = !here || S.flat;
    { const rt = renameTarget();
      bRename.disabled = !here || S.flat || !rt || !!S.pasting;
      bRename.title = S.flat ? 'Rename: unflatten first' : S.sel.size > 1 ? 'Rename works on one item: leave just one selected' : rt ? 'Rename “' + rt.name + '” (F2)' : 'Rename (F2)'; }
    const srv = onSrv(), NOT = ' is not available on a server yet';
    bFlat.disabled = !here || srv;
    bFlat.classList.toggle('on', S.flat);
    bFlat.setAttribute('aria-pressed', S.flat ? 'true' : 'false');
    bFlat.title = S.flat ? 'Unflatten: back to the folder as it was (moving down is off until then)' : 'Flatten: list every file from all subfolders as one helix (temporary; going up undoes it)';
    bFlat.querySelector('span').textContent = S.flat ? 'Unflatten' : 'Flatten';
    if (srv) bFlat.title = 'Flatten' + NOT;
    bCopy.disabled = bCut.disabled = !S.entries || !S.entries.length;
    { const del = S.shift && !bCut.disabled, tgt = S.sel.size ? fmtN(S.sel.size) + ' selected' : 'the item at the front';
      cutLab.textContent = del ? 'Delete' : 'Cut'; bCut.classList.toggle('danger', del);
      bCut.setAttribute('aria-label', del ? 'Delete' : 'Cut');
      bCut.title = del ? 'Delete ' + tgt + ' for good (asks first; also the Delete key)'
        : S.sel.size ? 'Cut ' + fmtN(S.sel.size) + ' selected (Ctrl+X): Paste then moves them (hold Shift to Delete)' : 'Cut the item at the front (Ctrl+X): Paste then moves it (hold Shift to Delete)'; }
    { const mu = itemsForAction().filter(isMusic).length;
      bList.disabled = !here || !mu || !!S.pasting || srv;
      bList.title = srv ? 'Playlist' + NOT : mu ? 'Playlist: make an M3U of ' + fmtN(mu) + ' music file' + (mu === 1 ? '' : 's') + ' here, then Copy it together with the music (for an MP3 player, say)' : 'Playlist: select some music files first'; }
    bZip.disabled = !here || !S.entries || !S.entries.length || !!S.pasting || srv;
    bZip.classList.toggle('warn', moving());
    bMove.setAttribute('aria-pressed', S.moveLatch ? 'true' : 'false');
    bMove.disabled = bZip.disabled;
    bMove.title = S.moveLatch ? 'Move mode is on: Send to Zip removes the originals once the zip is verified. Click to turn off.' : 'Move mode: turn on so Send to Zip removes the originals once the zip is verified (the same as holding Shift)';
    bZip.classList.toggle('armed', !!(S.armed && S.armed.key.startsWith('mzip')));
    bPaste.classList.toggle('armed', !!(S.armed && S.armed.key.startsWith('paste')));
    zipLab.textContent = moving() ? 'Move to Zip' : 'to Zip';
    const zn = S.sel.size ? fmtN(S.sel.size) + ' selected' : 'the item at the front';
    bZip.setAttribute('aria-label', moving() ? 'Move to Zip' : 'Send to Zip');
    bZip.title = moving() ? 'Move to Zip: zips ' + zn + ' into a new zip here, then removes the originals once the zip is verified'
      : 'Send to Zip: zips ' + zn + ' into a new zip here (hold Shift, or turn on Move mode, to Move to Zip and remove the originals)';
    if (srv) bZip.title = 'Send to Zip' + NOT;
    bPaste.disabled = !here || S.flat || !S.clip.length || !!S.pasting;
    { const ren = S.shift && !bCopy.disabled && !S.flat;
      copyLab.textContent = ren ? 'Rename' : 'Copy'; bCopy.classList.toggle('alt', ren);
      bCopy.setAttribute('aria-label', ren ? 'Rename' : 'Copy');
      bCopy.title = ren ? 'Rename the selected item (F2)'
        : (S.sel.size ? 'Copy ' + fmtN(S.sel.size) + ' selected (Ctrl+C)' : 'Copy the item at the front (Ctrl+C)') + ' (hold Shift to Rename)'; }
    bPaste.title = S.clip.length ? (S.cut ? 'Move ' : 'Paste ') + fmtN(S.clip.length) + (S.clip.length === 1 ? ' item' : ' items') + ' here (Ctrl+V)' : 'Paste (Ctrl+V): copy or cut something first';
  }

  // ---------- input ----------
  function setTarget(v) {
    S.target = clamp(v, 0, Math.max(0, S.view.length - 1));
    clearTimeout(S.snapT);
    kick();
  }
  const move = d => setTarget(Math.round(S.target) + d);
  // The filter's rule (same as the native build). Terms are separated by ";" and a name matching any term is kept.
  // A term without wildcards matches anywhere in the name; a term with * (any run), ? (one character) or
  // [abc] / [a-z] / [!a] (one of a set) is a pattern for the whole name, like a file manager's: "*.mp3", "IMG_20??.jpg".
  function nameMatcher(v) {
    const terms = v.toLowerCase().split(';').map(t => t.trim()).filter(Boolean);
    if (!terms.length) return null;
    const tests = terms.map(t => {
      if (/[*?[]/.test(t)) {
        let re = '', ok = true;
        for (let i = 0; i < t.length; i++) {
          const c = t[i];
          if (c === '*') re += '.*';
          else if (c === '?') re += '.';
          else if (c === '[') {
            const j = t.indexOf(']', i + 2);
            if (j < 0) { ok = false; break; }
            let set = t.slice(i + 1, j);
            if (set[0] === '!' || set[0] === '^') set = '^' + set.slice(1);
            re += '[' + set.replace(/\\/g, '\\\\') + ']'; i = j;
          } else re += '.+^${}()|\\'.includes(c) ? '\\' + c : c;
        }
        if (ok) { try { const r = new RegExp('^' + re + '$', 's'); return n => r.test(n); } catch (e) { /* plain text below */ } }
      }
      return n => n.includes(t);
    });
    return name => { const n = name.toLowerCase(); return tests.some(f => f(n)); };
  }
  function setFilter(v) {
    S.filter = v;
    const m = nameMatcher(v);
    S.view = m ? S.entries.filter(e => m(e.name)) : S.entries;
    S.target = S.scroll = 0; S.hover = -1;
    kick();
    clearTimeout(S.filtT); S.filtT = setTimeout(() => announce(v ? fmtN(S.view.length) + ' of ' + fmtN(S.entries.length) + ' match' : 'Filter cleared'), 600);
  }
  filterEl.addEventListener('input', () => setFilter(filterEl.value));

  // Speed-sensitive wheel: slow scrolling is gentle (one notch moves one item), fast scrolling speeds up.
  // The same curve is in the native build (native/wheel.go); keep the two identical.
  const WHEEL = { t: 0, v: 0 };
  function wheelGain(px, now) {
    const dt = clamp(now - WHEEL.t, 8, 250); WHEEL.t = now;      // ms since the last event; idle counts as slow
    WHEEL.v = WHEEL.v * 0.6 + (Math.abs(px) / dt * 1000) * 0.4;  // smoothed speed in px per second
    const k = clamp(WHEEL.v / 2400, 0, 1);
    return 0.6 + 0.9 * k * k * (3 - 2 * k);                      // 0.6 when slow, 1.5 when fast, smooth between
  }
  cv.addEventListener('wheel', ev => {
    ev.preventDefault();
    const dy = ev.deltaMode === 1 ? ev.deltaY * 16 : ev.deltaMode === 2 ? ev.deltaY * 200 : ev.deltaY;
    const from = selIndex();
    S.target = clamp(S.target + clamp(dy / 80 * wheelGain(dy, ev.timeStamp), -4, 4), 0, Math.max(0, S.view.length - 1));
    if (ev.ctrlKey || ev.metaKey) { // Ctrl + scroll: every item the helix passes over joins the Select list
      const to = selIndex();
      for (let q = Math.min(from, to); q <= Math.max(from, to); q++) if (S.view[q]) S.sel.set(S.view[q].path, S.view[q]);
      selChanged();
    }
    clearTimeout(S.snapT);
    S.snapT = setTimeout(() => setTarget(Math.round(S.target)), 160);
    kick();
  }, { passive: false });

  let drag = null;
  cv.addEventListener('pointerdown', ev => {
    if (ev.button !== 0) return;
    drag = { id: ev.pointerId, x0: ev.clientX, y0: ev.clientY, ly: ev.clientY, moved: false };
    cv.setPointerCapture(ev.pointerId);
  });
  cv.addEventListener('pointermove', ev => {
    const r = cv.getBoundingClientRect(), px = ev.clientX - r.left, py = ev.clientY - r.top;
    if (drag && drag.id === ev.pointerId) {
      if (!drag.moved && Math.hypot(ev.clientX - drag.x0, ev.clientY - drag.y0) >= 4) { drag.moved = true; drag.ly = ev.clientY; S.dragging = true; clearTimeout(S.snapT); }
      if (drag.moved) {
        const dy = ev.clientY - drag.ly; drag.ly = ev.clientY;
        S.scroll = S.target = clamp(S.scroll - dy / geom().pitch, 0, Math.max(0, S.view.length - 1));
        kick();
      }
      return;
    }
    const i = hit(px, py);
    if (i !== S.hover) { S.hover = i; cv.dataset.hover = i; cv.classList.toggle('hot', i >= 0); kick(); }   // data-hover lets the automated tests find items
  });
  cv.addEventListener('pointerup', ev => {
    if (!drag || drag.id !== ev.pointerId) return;
    const d = drag; drag = null; S.dragging = false;
    if (d.moved) { setTarget(Math.round(S.target)); return; }
    const r = cv.getBoundingClientRect(), i = hit(ev.clientX - r.left, ev.clientY - r.top);
    if (i < 0) return;
    if (ev.ctrlKey || ev.metaKey) toggleAt(i);        // pick and choose
    else if (ev.shiftKey) addAt(i);                    // add to the Select list (does not open)
    else if (i === selIndex()) openEntry(S.view[i]);    // a click on the item at the front opens it
    else setTarget(i);                                  // a click on any other item brings it to the front first
  });
  cv.addEventListener('pointercancel', () => { drag = null; S.dragging = false; });
  cv.addEventListener('pointerleave', () => { if (S.hover !== -1) { S.hover = -1; cv.classList.remove('hot'); kick(); } });
  cv.addEventListener('contextmenu', ev => {
    ev.preventDefault();
    const r = cv.getBoundingClientRect(), i = hit(ev.clientX - r.left, ev.clientY - r.top);
    if (i >= 0 && i !== selIndex()) setTarget(i);   // the menu is always about the item at the front, wherever you right-click
    openCtx(ev.clientX, ev.clientY, i >= 0 ? S.view[i] : curEntry());
  });
  window.addEventListener('mouseup', ev => { if (ev.button === 3) { ev.preventDefault(); goUp(); } });
  window.addEventListener('mousedown', ev => { if (ev.button === 3 || ev.button === 4) ev.preventDefault(); });

  window.addEventListener('keydown', ev => {
    const k = ev.key;
    if (ev.target && ev.target.closest && ev.target.closest('#about')) { if (k === 'Escape') { hideAbout(); ev.preventDefault(); } return; } // keys inside the card stay in the card
    if (ev.target && ev.target.id === 'aboutbtn' && (k === 'Enter' || k === ' ')) return; // the ? button handles its own activation
    if (ev.target && ev.target.tagName === 'INPUT' && ev.target.type === 'text') return; // typing in the folder-name box
    if (document.activeElement === filterEl) {
      if (k === 'Escape') { closeFilter(); ev.preventDefault(); }
      else if (k === 'Enter') { filterEl.blur(); if (!filterEl.value) closeFilter(); const e = curEntry(); if (e) openEntry(e); ev.preventDefault(); }
      else if (k === 'ArrowDown') { move(1); ev.preventDefault(); }
      else if (k === 'ArrowUp') { move(-1); ev.preventDefault(); }
      return;
    }
    { // Enter and Space belong to a focused button, link or control, not to the helix
      const t = ev.target;
      if (t && t.closest && (k === 'Enter' || (k === ' ' && t.id !== 'alist')) && t.closest('button, a, input, select, textarea, summary, [role="slider"]')) return;
    }
    if (ev.ctrlKey || ev.metaKey) {
      const lk = k.toLowerCase();
      if (lk === 'c' && !ev.shiftKey && !hasTextSelection()) { copySel(); ev.preventDefault(); }
      else if (lk === 'x' && !ev.shiftKey && !hasTextSelection()) { cutSel(); ev.preventDefault(); }
      else if (lk === 'v' && !ev.shiftKey) { paste(); ev.preventDefault(); }
      else if (lk === 'a' && !ev.shiftKey) { selectAll(); ev.preventDefault(); }
      else if (lk === 'n' && ev.shiftKey) { newFolder(); ev.preventDefault(); }
      else if (k === ',') { openSettings(); ev.preventDefault(); }
      else if (k === 'Home') { goHome(); ev.preventDefault(); }   // Ctrl+Home: the home folder (Shift+Home keeps extending the selection)
      else if (k === ' ') { toggleAt(selIndex()); ev.preventDefault(); }
      else if (k === 'ArrowDown') { move(1); ev.preventDefault(); }  // Ctrl+arrows move without selecting; Ctrl+Space picks
      else if (k === 'ArrowUp') { move(-1); ev.preventDefault(); }
      return;
    }
    if (ev.altKey) { if (k === 'ArrowLeft' || k === 'ArrowUp') { goUp(); ev.preventDefault(); } return; }   // Alt+Left or Alt+Up: up a folder
    const n = S.view.length;
    if (k === 'ContextMenu' || (k === 'F10' && ev.shiftKey)) { const r = cv.getBoundingClientRect(); openCtx(r.left + r.width * 0.4, r.top + r.height * 0.45, curEntry(), true); ev.preventDefault(); return; } // the keyboard's right-click
    if (ev.shiftKey && ['ArrowDown', 'ArrowUp', 'PageDown', 'PageUp', 'Home', 'End'].includes(k)) {
      const d = { ArrowDown: 1, ArrowUp: -1, PageDown: 10, PageUp: -10 }[k], from = selIndex();
      if (d) move(d); else setTarget(k === 'Home' ? 0 : n - 1);
      const to = selIndex(), lo = Math.min(from, to), hi = Math.max(from, to);
      for (let q = lo; q <= hi; q++) if (S.view[q]) S.sel.set(S.view[q].path, S.view[q]);
      selChanged(); ev.preventDefault(); return;
    }
    if (ev.code === 'NumpadAdd' || ev.code === 'NumpadSubtract') { // keypad + selects, keypad - unselects (the Select button, one way each)
      const e = S.view[selIndex()];
      if (e) {
        const has = S.sel.has(e.path), want = ev.code === 'NumpadAdd';
        if (want !== has) toggleAt(selIndex());
        announce(want ? 'Selected' : 'Unselected');
      }
      ev.preventDefault(); return;
    }
    switch (k) {
      case 'F10': newFolder(); break;
      case 'F1': { const inHelp = helpEl.contains(document.activeElement); if (!toggleHelp() && inHelp) htab.focus(); } break;
      case 'F9': if (opsTabToggle) {
        const inOps = $('ops').contains(document.activeElement);
        if (opsTabToggle()) { const f = $('ops').querySelector('button:not(.tab)'); if (f) f.focus(); }
        else if (inOps) $('alist').focus();   // the buttons are about to be hidden: put focus back on the list rather than losing it
      } break;   // show or hide the File actions slide-out
      case 'F2': renameSel(); break;
      case 'ArrowDown': case 'j': move(1); break;
      case 'ArrowUp': case 'k': move(-1); break;
      case 'PageDown': move(10); break;
      case 'PageUp': move(-10); break;
      case 'Home': setTarget(0); break;
      case 'End': setTarget(n - 1); break;
      case 'Enter': { const e = curEntry(); if (e) openEntry(e); break; } // acts on the target, not the animating position
      case 'Backspace': goUp(); break;
      case '~': goHome(); break;
      case '/': openFilter(); break;
      case ',': openSettings(); break;
      case '?': if (aboutOpen()) hideAbout(); else showAbout(false); break;
      case 'Escape': if (helpOpen()) { setHelp(false); htab.focus(); } else if (panel.classList.contains('over')) { setOver(false); pbtn.focus(); } else if (aboutOpen()) hideAbout(); else if (S.pasting) S.pasting.abort(); else if (clearSel()) break; else if (drawerOpen) closeDrawer(true); else if (S.filter || fbar.classList.contains('open')) closeFilter(); break;
      case ' ':
        if (ev.target && ev.target.id === 'alist') toggleAt(selIndex());   // in the list, Space selects
        else if (shown) shown.toggle(); else return;
        break;
      case 'Insert': toggleAt(selIndex()); move(1); break;
      case 'Delete': deleteSel(); break;
      case 'p': case 'P': if (!toggleDrawer()) return; break;
      default: {
        if (k.length !== 1 || !/\S/.test(k)) return;
        const ch = k.toLowerCase(), cur = selIndex();
        for (let o = 1; o <= n; o++) {
          const i = (cur + o) % n;
          if (S.view[i].name.toLowerCase().startsWith(ch)) { setTarget(i); break; }
        }
        return;
      }
    }
    ev.preventDefault();
  });

  function setMode(m) {
    S.mode = m;
    try { localStorage.setItem('helical-mode', m); } catch (e) { /* storage unavailable */ }
    document.querySelectorAll('#seg button').forEach(b => b.classList.toggle('on', b.dataset.m === m));
    kick();
  }
  document.querySelectorAll('#seg button').forEach(b => b.addEventListener('click', () => setMode(b.dataset.m)));
  $('up').addEventListener('click', goUp);
  // Narrow windows (and 200-400% zoom) have no room beside the helix for the details panel, so Details opens it over the helix.
  const pbtn = $('pbtn');
  const setOver = on => { panel.classList.toggle('over', on); pbtn.setAttribute('aria-expanded', on ? 'true' : 'false'); if (on) panel.querySelector('button, [tabindex]') && panel.querySelector('button').focus(); };
  pbtn.addEventListener('click', () => setOver(!panel.classList.contains('over')));
  window.addEventListener('resize', () => { if (window.innerWidth >= 900 && panel.classList.contains('over')) setOver(false); });
  $('hidden').addEventListener('change', ev => {
    S.showHidden = ev.target.checked;
    const e = curEntry();
    if (S.list) go(S.list.path, { focus: e && e.path, noAnim: true, flat: S.flat });
  });
  $('quit').addEventListener('click', async () => {
    if (!confirm('Quit Helical Browser Desktop?')) return;
    try { await api('/api/quit', { method: 'POST' }); } catch (e) { toast(e.message); return; }
    abortStats();
    document.body.replaceChildren(h('p', { class: 'bye', text: 'Helical Browser Desktop has stopped. You can close this window.' }));
  });
  window.addEventListener('resize', kick);

  // ---------- remember where we were ----------
  // The last folder + focused item are reported to the server, which keeps them in the user's config
  // directory. In the standalone app window (?app=1) the window bounds are reported as well. Polling
  // covers window moves, which have no event; the final report goes out on pagehide.
  const isApp = new URLSearchParams(location.search).get('app') === '1';
  const sent = { last: '', win: '' };
  function post(path, body, keepalive) {
    fetch(path, { method: 'POST', keepalive: !!keepalive, headers: { 'Content-Type': 'application/json', 'X-HELICAL-Token': TOKEN }, body })
      .catch(() => { /* best effort */ });
  }
  function report(keepalive) {
    if (S.list && S.list.path) {
      const e = curEntry();
      const j = JSON.stringify({ path: S.list.path, focus: e ? e.path : '' });
      if (j !== sent.last) { sent.last = j; post('/api/last', j, keepalive); }
    }
    if (isApp && window.outerWidth >= 320 && window.outerHeight >= 240 && window.screenX > -20000) {
      const sc = window.screen, tol = 8;
      const max = window.outerWidth >= sc.availWidth - tol && window.outerHeight >= sc.availHeight - tol;
      const j = JSON.stringify({ x: Math.round(window.screenX), y: Math.round(window.screenY), w: Math.round(window.outerWidth), h: Math.round(window.outerHeight), max });
      if (j !== sent.win) { sent.win = j; post('/api/window', j, keepalive); }
    }
  }
  setInterval(() => report(false), 500);
  window.addEventListener('pagehide', () => report(true));

  setMode(S.mode);
  api('/api/settings', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' }).then(applyPrefs).catch(() => {});
  go(START, FOCUS ? { focus: FOCUS } : undefined);
})();
