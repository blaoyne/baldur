'use strict';
// Baldur 3.1 – stan przychodzi z Go (onBaldurState), akcje idą przez call().
// Rysowanie: cały widok jako HTML, ale wstawiany „morfem” – zmieniają się tylko różnice,
// więc kręciołek się nie restartuje, przewinięcie zostaje, a log tylko dopisuje linie.

const IMG = { wl: '__WORD_L__', wd: '__WORD_D__', bl: '__B_L__', bd: '__B_D__', ps: '__PENG_S__', logo: '__LOGO__' };
const ZMIANY = __ZMIANY__, CHANGELOG = __CHANGELOG__;

const call = (method, args) => rawCall(method, args).catch(e => { if (e.message !== 'potwierdź hasło') errAdd(method, e.message || e); throw e; });
// odmowy Proxmoxa z powodu blokady maszyny – po ludzku
const niceErr = t => { const m = /(?:VM|CT)[\s\d]*is locked \(([\w-]+)\)/i.exec(t || ''); return m ? (m[1] === 'backup' ? LOCKTXT.backup : LOCKTXT.x) : t; };
const rawCall = (method, args) => {
  if (typeof window.baldurCall === 'function') {
    return window.baldurCall(method, JSON.stringify(args || {})).catch(e => { throw new Error(niceErr(e && e.message || String(e))); });
  }
  return fetch('/api/' + method, { method: 'POST', headers: { 'X-Baldur': '1', 'Content-Type': 'application/json' }, body: JSON.stringify(args || {}), credentials: 'same-origin' })
    .then(r => r.json()).then(r => {
      if (r.login) { location.href = '/login'; throw new Error(r.error); }
      if (r.error) throw new Error(niceErr(r.error)); return r.result;
    });
};
// ostatnie błędy interfejsu (do raportu) – tylko w tej przeglądarce, najwyżej 50, powtórki zliczane
const ERRK = 'baldur-bledy';
const errList = () => { try { return JSON.parse(localStorage.getItem(ERRK) || '[]'); } catch (_) { return []; } };
function errAdd(where, msg) {
  try {
    const l = errList(), m = String(msg || '?').slice(0, 600), p = l[l.length - 1], t = Date.now();
    if (p && p.m === m && (p.w === where || t - p.t < 3000)) { p.n = (p.n || 1) + 1; p.t = t; } else l.push({ t, w: where, m, v: S ? S.version : '' });
    localStorage.setItem(ERRK, JSON.stringify(l.slice(-50)));
  } catch (_) {}
}
window.addEventListener('error', e => { if (e.message) errAdd('okno', e.error && e.error.stack ? e.error.stack : `${e.message} (${e.lineno}:${e.colno})`); });
window.addEventListener('unhandledrejection', e => { const r = e.reason; errAdd('okno', r && (r.message || r.stack) || r); });
const isWeb = () => S && S.mode === 'web';
const isWindow = () => S && S.mode === 'window';
// konto tylko do podglądu: serwer i tak odrzuci wszystko inne – tu chodzi o to, żeby nie pokazywać martwych przycisków
const isView = () => !!(S && S.role === 'podglad');
const VIEW_OK = new Set(('updTab dkFold dkF dkRow smRange abToggle chgAll chgOpen changePw close dense dockMin fold font grange hideJob histMore histOpen jobDock jobFull jobPick lang layout logout monLay monFold monRow monSort more noop chBig svcFold sysOpen smOpen cardTab storNo logTog netTog quaySize '
  + 'bkReload bkRow bkTab bkHide bkFull dockSwap openGuest openJob pal palSel pkgGo pkgGroup pkgHost pkgQ pkgSec pw repo revoke rowOpen shade sideTog spClose spPick tbl tfBegin tfCancel tfCopy tfDisable tfDone tfEnable tfOff keyNew keyNo keyGo keyRm keyRmNo keyRmOk theme themeTog tile view wanRange wxLoc wxTog').split(' '));
const VIEW_SCREENS = ['pulpit', 'monitoring', 'docker', 'maszyna', 'pakiety', 'siec', 'kopie', 'ustawienia', 'o'];
// z gotowego widoku znika każdy element z działaniem spoza listy; pigułka z informacją zostaje jako napis
function viewOnly(root) {
  for (const e of root.querySelectorAll('[data-act]')) {
    if (VIEW_OK.has(e.dataset.act)) continue;
    if (e.classList.contains('pill')) { const s = document.createElement('span'); s.className = e.className; s.title = e.title; s.innerHTML = e.innerHTML; e.replaceWith(s); } else if (/^(BUTTON|INPUT|SELECT|TEXTAREA|A)$/.test(e.tagName)) e.remove(); else e.removeAttribute('data-act');
  }
  for (const e of root.querySelectorAll('.vsep')) e.remove();
}
function logout() { fetch('/logout', { method: 'POST', headers: { 'X-Baldur': '1' }, credentials: 'same-origin' }).finally(() => { location.href = '/login'; }); }

let S = null;                       // stan z Go
const U = {                         // stan okna
  view: 'pulpit', sel: null, pkgQ: '', pkgHost: '', pkgSec: false, pkgGroup: false,
  modal: null, toast: null, hideJob: 0, logs: [], logName: '', logText: '', logM: '', logWarn: false, form: null, openJob: false,
  follow: true, onlyWarn: false, allLines: false, logJob: null, pick: new Map(), plan: null, more: false, drop: false,
};

// ---------------------------------------------------------------- motyw (per urządzenie; w oknie – w ustawieniach)
const store = {
  get(k) { try { return localStorage.getItem(k); } catch (_) { return null; } },
  set(k, v) { try { v ? localStorage.setItem(k, v) : localStorage.removeItem(k); } catch (_) {} },
};
// przełączniki przebiegu zadania są pamiętane w przeglądarce
// kolejka w jednym rzędzie: gdy się nie mieści, pastylki zachodzą na siebie; zostaje zapas na rozsunięcie jednej pod kursorem
// wysokość okienka z przebiegiem: uchwyt na górnej krawędzi, zapamiętana na urządzeniu
const DOCKH = 'baldur-okienko-h';
function dockSize(px, keep) {
  const el = document.querySelector('.jobdock:not(.full):not(.min)'), t = el && el.querySelector('.term'), rest = (el && t ? el.offsetHeight - t.offsetHeight : 120) + (isPhone() ? 100 : 0);
  if (px) px = Math.round(Math.max(60, Math.min(px, innerHeight - rest - 8)));
  document.documentElement.style.setProperty('--dockh', px ? px + 'px' : ''); if (!px) document.documentElement.style.removeProperty('--dockh');
  if (keep) store.set(DOCKH, px ? String(px) : '');
  dockRoom(document);
  if (t && t.classList.contains('clog')) clogMount(); else if (t && U.follow !== false) t.scrollTop = t.scrollHeight;
  termPlace();
}
addEventListener('pointerdown', e => {
  const g = e.target.closest && e.target.closest('.dockgrip'); if (!g || e.button) return;
  e.preventDefault(); g.focus();
  if (Date.now() - (U.gripAt || 0) < 450) { U.gripAt = 0; dockSize(0, true); return; } // dwuklik, także palcem
  U.gripAt = Date.now();
  const t = g.closest('.jobdock').querySelector('.term'), y0 = e.clientY, h0 = t.offsetHeight; let h = 0;
  const mv = ev => { if (!h && Math.abs(y0 - ev.clientY) < 4) return; U.gripAt = 0; h = h0 + y0 - ev.clientY; dockSize(h); }, up = () => { removeEventListener('pointermove', mv); removeEventListener('pointerup', up); removeEventListener('pointercancel', up); document.body.classList.remove('gripping'); if (h) dockSize(h, true); };
  document.body.classList.add('gripping'); addEventListener('pointermove', mv); addEventListener('pointerup', up); addEventListener('pointercancel', up);
});
addEventListener('keydown', e => { const g = e.target.closest && e.target.closest('.dockgrip'); if (!g || !['ArrowUp', 'ArrowDown'].includes(e.key)) return; e.preventDefault(); dockSize(g.closest('.jobdock').querySelector('.term').offsetHeight + (e.key === 'ArrowUp' ? 24 : -24), true); });
function queueFit(root) {
  const q = root.querySelector('.queue.dom'); if (!q || !q.clientWidth) return;
  const it = [...q.children], cs = getComputedStyle(q), W = q.clientWidth - parseFloat(cs.paddingLeft) - parseFloat(cs.paddingRight), gap = parseFloat(cs.columnGap) || 0;
  const w = it.map(e => e.offsetWidth), hid = i => i + 1 < it.length && it[i + 1].classList.contains('cov'); // i chowa się pod i+1
  const width = v => w.reduce((a, x, i) => a + (hid(i) ? Math.min(x + gap, v) : x + (i + 1 < w.length ? gap : 0)), 0), room = Math.max(0, ...w.filter((x, i) => hid(i)));
  let v = 1e4;
  if (width(v) + 6 > W) { for (v = 150; v > (isPhone() ? 84 : matchMedia('(pointer:coarse)').matches ? 46 : 24) && width(v) + room - v + 6 > W; v -= 2); }
  const m = {}; let diff = false;
  it.forEach((e, i) => { const ov = hid(i) ? Math.max(0, Math.round(w[i] + gap - v)) : 0; m[e.dataset.k] = ov; if (((U.qm || {})[e.dataset.k] || 0) !== ov) diff = true; });
  // wybrana pastylka ma być widoczna; pozycję mierzy się po rozsunięciu (margines ma animację 0,16 s)
  const pk = q.querySelector('.pick'), k1 = pk ? pk.dataset.k : '', k0 = q._pk, see = () => { q._pk = k1; clearTimeout(q._t); q._t = setTimeout(() => { const c = q.querySelector('.pick'); if (c && q.scrollWidth > q.clientWidth + 2) q.scrollLeft = c.offsetLeft + c.offsetWidth - q.clientWidth + 12; }, 200); };
  if (!diff) { if (k1 !== k0) see(); return; }
  U.qm = m; it.forEach((e, i) => { if (i) e.style.setProperty('--ov', m[it[i - 1].dataset.k] + 'px'); });
  see();
}
function logPrefs() { U.allLines = store.get('baldur-log-wszystko') === '1'; U.onlyWarn = store.get('baldur-log-bledy') === '1'; U.follow = store.get('baldur-log-stoi') !== '1'; }
function theme() {
  const t = isWindow() ? (S.cfg.Theme || '') : store.get('baldur-motyw');
  if (t === 'jasny' || t === 'ciemny') return t;
  return window.matchMedia && matchMedia('(prefers-color-scheme: light)').matches ? 'jasny' : 'ciemny';
}
function applyTheme() {
  const t = theme();
  if (t === 'jasny') document.documentElement.dataset.theme = 'jasny'; else delete document.documentElement.dataset.theme;
}
function setTheme(t) {
  if (isWindow()) { S.cfg.Theme = t; call('setTheme', { theme: t }).catch(() => {}); } else store.set('baldur-motyw', t);
  applyTheme(); applyPal(); render();
}
applyTheme();
if (+store.get('baldur-okienko-h')) document.documentElement.style.setProperty('--dockh', +store.get('baldur-okienko-h') + 'px');
// motywy kolorów: przebieg i logi („output”) oraz terminal – każde urządzenie swoje
// a: 16 kolorów ANSI (czarny, czerwony, zielony, żółty, niebieski, magenta, cyjan, biały, potem jasne)
const PALS = {
  baldur: { n: 'Baldur', bg: '#0A0D11', fg: '#A9B3BF', fg2: '#C9D1DC', step: '#EEF1F5', dim: '#6C7684', t: '#5E6876', line: '#1C222A', line2: '#29313C', btn: '#151A21', orange: '#F3B26B', sel: '#3A4555',
    a: ['#1B2028', '#E5737A', '#5FC48F', '#E2B85C', '#6FA8E8', '#C08CE0', '#5FC3C9', '#C9D1DC', '#5B6676', '#F08A90', '#7AD8A6', '#F0CB78', '#8DBDF2', '#D2A6EE', '#7DD6DB', '#EEF2F6'] },
  'baldur-light': { n: 'Baldur jasny', l: 1, bg: '#F7F8FA', fg: '#4A5563', fg2: '#2B3440', step: '#0F1720', dim: '#7C8794', t: '#98A2AE', line: '#E4E8ED', line2: '#D3D9E0', btn: '#ECEFF3', orange: '#B4610F', sel: '#CFD9E6',
    a: ['#1B2028', '#C4343C', '#1E7F4E', '#946200', '#2463B8', '#8440B5', '#0F7B83', '#5A6573', '#7C8794', '#C4343C', '#1E7F4E', '#946200', '#2463B8', '#8440B5', '#0F7B83', '#0F1720'] },
  'solarized-dark': { n: 'Solarized Dark', nb: 1, bg: '#002B36', fg: '#839496', fg2: '#93A1A1', step: '#EEE8D5', dim: '#586E75', t: '#586E75', line: '#073642', line2: '#0E4A5A', btn: '#073642', orange: '#CB4B16', sel: '#073642',
    a: ['#073642', '#DC322F', '#859900', '#B58900', '#268BD2', '#D33682', '#2AA198', '#EEE8D5', '#586E75', '#CB4B16', '#93A1A1', '#B58900', '#268BD2', '#6C71C4', '#2AA198', '#FDF6E3'] },
  'solarized-light': { n: 'Solarized Light', l: 1, nb: 1, bg: '#FDF6E3', fg: '#657B83', fg2: '#586E75', step: '#073642', dim: '#93A1A1', t: '#93A1A1', line: '#EEE8D5', line2: '#DDD6C1', btn: '#EEE8D5', orange: '#CB4B16', sel: '#EEE8D5',
    a: ['#073642', '#DC322F', '#859900', '#B58900', '#268BD2', '#D33682', '#2AA198', '#EEE8D5', '#657B83', '#CB4B16', '#586E75', '#B58900', '#268BD2', '#6C71C4', '#2AA198', '#002B36'] },
  'one-light': { n: 'One Light', l: 1, bg: '#FAFAFA', fg: '#383A42', fg2: '#2A2C33', step: '#1B1D23', dim: '#8E9099', t: '#A0A1A7', line: '#EAEAEB', line2: '#DBDBDC', btn: '#EAEAEB', orange: '#986801', sel: '#DCDCDD',
    a: ['#383A42', '#E45649', '#50A14F', '#C18401', '#4078F2', '#A626A4', '#0184BC', '#A0A1A7', '#696C77', '#CA1243', '#3F8F3E', '#986801', '#3568D8', '#A626A4', '#0184BC', '#1B1D23'] },
  latte: { n: 'Latte', l: 1, bg: '#EFF1F5', fg: '#5C5F77', fg2: '#4C4F69', step: '#2E3044', dim: '#8C8FA1', t: '#9CA0B0', line: '#E6E9EF', line2: '#CCD0DA', btn: '#E6E9EF', orange: '#C2570A', sel: '#CCD0DA',
    a: ['#5C5F77', '#D20F39', '#40A02B', '#DF8E1D', '#1E66F5', '#EA76CB', '#179299', '#ACB0BE', '#6C6F85', '#D20F39', '#40A02B', '#B5760F', '#1E66F5', '#8839EF', '#179299', '#4C4F69'] },
  'nord-light': { n: 'Nord Light', l: 1, bg: '#E5E9F0', fg: '#4C566A', fg2: '#3B4252', step: '#2E3440', dim: '#7B88A1', t: '#9AA5B8', line: '#D8DEE9', line2: '#C2CAD8', btn: '#D8DEE9', orange: '#B5654A', sel: '#C9D2E0',
    a: ['#3B4252', '#BF616A', '#6B9955', '#B58A2C', '#5E81AC', '#9C6F98', '#3F8FA3', '#8892A6', '#4C566A', '#B04E58', '#5F8C4B', '#A67C1F', '#5E81AC', '#B48EAD', '#2F8296', '#2E3440'] },
  forest: { n: 'Forest Light', l: 1, bg: '#E6EDE3', fg: '#4F5B52', fg2: '#3A463E', step: '#1F2A23', dim: '#7C8A80', t: '#94A297', line: '#D9E2D6', line2: '#C2CFBF', btn: '#D9E2D6', orange: '#A8581A', sel: '#C6D4C3',
    a: ['#2F3A33', '#C2413B', '#3B7F4F', '#8F6A12', '#2F6FA3', '#8A4F9E', '#1F7F78', '#7C8A80', '#66736A', '#B4352F', '#2F7245', '#80600F', '#2A6291', '#7C4490', '#197069', '#1F2A23'] },
  'tokyo-light': { n: 'Tokyo Light', l: 1, bg: '#D5D6DB', fg: '#4C505E', fg2: '#343B58', step: '#1A1B26', dim: '#6F7383', t: '#8D909C', line: '#C8C9CF', line2: '#B0B2BC', btn: '#C8C9CF', orange: '#965027', sel: '#B7B9C4',
    a: ['#0F0F14', '#8C4351', '#33635C', '#8F5E15', '#34548A', '#5A4A78', '#0F4B6E', '#828594', '#6B6F7E', '#8C4351', '#33635C', '#8F5E15', '#34548A', '#5A4A78', '#0F4B6E', '#1A1B26'] },
  gruvbox: { n: 'Gruvbox', bg: '#282828', fg: '#D5C4A1', fg2: '#EBDBB2', step: '#FBF1C7', dim: '#928374', t: '#7C6F64', line: '#3C3836', line2: '#504945', btn: '#3C3836', orange: '#FE8019', sel: '#504945',
    a: ['#282828', '#CC241D', '#98971A', '#D79921', '#458588', '#B16286', '#689D6A', '#A89984', '#928374', '#FB4934', '#B8BB26', '#FABD2F', '#83A598', '#D3869B', '#8EC07C', '#EBDBB2'] },
  nord: { n: 'Nord', bg: '#2E3440', fg: '#D8DEE9', fg2: '#E5E9F0', step: '#ECEFF4', dim: '#7B88A1', t: '#616E88', line: '#3B4252', line2: '#434C5E', btn: '#3B4252', orange: '#D08770', sel: '#434C5E',
    a: ['#3B4252', '#BF616A', '#A3BE8C', '#EBCB8B', '#81A1C1', '#B48EAD', '#88C0D0', '#E5E9F0', '#4C566A', '#BF616A', '#A3BE8C', '#EBCB8B', '#81A1C1', '#B48EAD', '#8FBCBB', '#ECEFF4'] },
  dracula: { n: 'Dracula', bg: '#282A36', fg: '#E2E2DC', fg2: '#F8F8F2', step: '#FFFFFF', dim: '#6272A4', t: '#6272A4', line: '#343746', line2: '#44475A', btn: '#343746', orange: '#FFB86C', sel: '#44475A',
    a: ['#21222C', '#FF5555', '#50FA7B', '#F1FA8C', '#BD93F9', '#FF79C6', '#8BE9FD', '#F8F8F2', '#6272A4', '#FF6E6E', '#69FF94', '#FFFFA5', '#D6ACFF', '#FF92DF', '#A4FFFF', '#FFFFFF'] },
  onedark: { n: 'One Dark', bg: '#282C34', fg: '#ABB2BF', fg2: '#C8CCD4', step: '#E6E6E6', dim: '#5C6370', t: '#5C6370', line: '#31353F', line2: '#3E4451', btn: '#31353F', orange: '#D19A66', sel: '#3E4451',
    a: ['#282C34', '#E06C75', '#98C379', '#E5C07B', '#61AFEF', '#C678DD', '#56B6C2', '#ABB2BF', '#5C6370', '#E06C75', '#98C379', '#E5C07B', '#61AFEF', '#C678DD', '#56B6C2', '#FFFFFF'] },
  monokai: { n: 'Monokai', bg: '#272822', fg: '#CFCFC2', fg2: '#F8F8F2', step: '#FFFFFF', dim: '#75715E', t: '#75715E', line: '#34352D', line2: '#49483E', btn: '#34352D', orange: '#FD971F', sel: '#49483E',
    a: ['#272822', '#F92672', '#A6E22E', '#F4BF75', '#66D9EF', '#AE81FF', '#A1EFE4', '#F8F8F2', '#75715E', '#F92672', '#A6E22E', '#F4BF75', '#66D9EF', '#AE81FF', '#A1EFE4', '#F9F8F5'] },
};
// Wybór jest osobny dla trybu jasnego i ciemnego: przełączenie motywu zmienia też kolory przebiegu, logów i terminala.
// nb: paleta, w której „jasne” kolory ANSI to szarości (Solarized) – znaczniki biorą wtedy kolory podstawowe.
const PALDEF = { ciemny: 'baldur', jasny: 'baldur-light' };
// motyw całej strony z tych samych palet; przebieg, logi i terminal biorą go, dopóki nie mają własnego wyboru
const uiPal = mode => { const k = store.get('baldur-ui-' + mode); return PALS[k] && !!PALS[k].l === (mode === 'jasny') ? k : PALDEF[mode]; };
const palOwn = (kind, mode) => { const k = store.get(`baldur-${kind === 'term' ? 'term' : 'output'}-${mode}`); return PALS[k] ? k : ''; };
const UIACC = { gruvbox: 11, latte: 13, 'nord-light': 12, forest: 10, nord: 14, dracula: 12, monokai: 13 }; // akcent: numer koloru ANSI (domyślnie niebieski)
const hx = c => [1, 3, 5].map(i => parseInt(c.slice(i, i + 2), 16));
const mix = (a, b, p) => { const x = hx(a), y = hx(b); return '#' + x.map((v, i) => Math.round(v + (y[i] - v) * p).toString(16).padStart(2, '0')).join(''); };
const lum = c => { const f = hx(c).map(v => (v /= 255) <= .03928 ? v / 12.92 : ((v + .055) / 1.055) ** 2.4); return .2126 * f[0] + .7152 * f[1] + .0722 * f[2]; };
const contrast = (a, b) => { const x = lum(a), y = lum(b); return (Math.max(x, y) + .05) / (Math.min(x, y) + .05); };
// kolor przesuwany do czerni albo bieli, aż da się go przeczytać na każdym z teł
function legible(c, bgs, min, l) { for (let i = 0; i < 20 && bgs.some(b => contrast(c, b) < min); i++) c = mix(c, l ? '#000000' : '#FFFFFF', .08); return c; }
function uiVars(k) {
  const p = PALS[k], l = !!p.l, a = p.a, o = p.nb ? 0 : 8, end = l ? '#000000' : '#FFFFFF';
  const bg = l ? mix(p.bg, p.line2, .45) : p.bg, card = l ? mix(p.bg, '#FFFFFF', .35) : mix(p.bg, p.fg2, .055), card2 = l ? mix(p.bg, p.line2, .4) : mix(p.bg, p.fg2, .11);
  const bgs = [bg, card, card2], t = (c, m) => legible(c, bgs, m, l), tint = c => mix(card, c, l ? .15 : .16);
  const acc = t(a[UIACC[k] || 4 + o], 4.5), go = acc, gotx = contrast('#FFFFFF', go) > contrast('#101418', go) ? '#FFFFFF' : '#101418';
  const c = { ok: a[2 + o], sec: p.orange, bad: a[1 + o], up: a[4 + o], vio: a[5 + o] }, v = {};
  for (const n in c) { const b = tint(c[n]); v[n] = legible(c[n], [...bgs, b], 4.5, l); v[n + 'bg'] = b; }
  return Object.assign(v, { bg, side: l ? card : mix(p.bg, '#000000', .16), card, card2, hover: mix(card, card2, .6), line: mix(card, p.fg2, .13), line2: mix(card, p.fg2, .22), sep: mix(card, p.fg2, .1),
    tx: t(p.step, 9), tx2: t(p.fg2, 7), mut: t(p.fg, 4.6), dim: t(p.dim, 4.5), acc, acc2: mix(acc, end, .25), accbg: tint(acc), accline: mix(acc, card, .35),
    go1: mix(go, '#FFFFFF', .06), go2: mix(go, '#000000', .06), gotx, danger: legible(a[1 + o], ['#FFFFFF'], 4.5, true), ctbg: card2, cttx: t(p.fg2, 7) });
}
let uiSet = [];
function applyUI() {
  const st = document.documentElement.style, m = theme(), k = uiPal(m);
  for (const n of uiSet) st.removeProperty('--' + n);
  uiSet = [];
  if (k !== PALDEF[m]) { const v = uiVars(k); for (const n in v) { st.setProperty('--' + n, v[n]); uiSet.push(n); } }
  const mt = document.querySelector('meta[name=theme-color]'); if (mt) mt.content = k !== PALDEF[m] ? uiVars(k).bg : m === 'jasny' ? '#F2F4F7' : '#0D1015';
}
function palGet(kind, mode) {
  mode = mode || theme();
  const k = store.get(`baldur-${kind === 'term' ? 'term' : 'output'}-${mode}`);
  if (PALS[k]) return k;
  const old = store.get(kind === 'term' ? 'baldur-term-motyw' : 'baldur-output'); // wybór sprzed 3.14 – jeden na oba tryby
  if (PALS[old] && !!PALS[old].l === (mode === 'jasny')) return old;
  return uiPal(mode);
}
const palOut = mode => palGet('out', mode), palTerm = mode => palGet('term', mode);
function applyPal() {
  applyUI();
  const p = PALS[palOut()], st = document.documentElement.style, a = p.a, o = p.nb ? 0 : 8;
  const v = { bg: p.bg, fg: p.fg, fg2: p.fg2, step: p.step, dim: legible(p.dim, [p.bg], 4.5, !!p.l), t: p.t, line: p.line, line2: p.line2, btn: p.btn, orange: p.orange,
    red: a[1 + o], bred: a[1 + o], green: a[2 + o], yellow: a[3 + o], blue: a[4 + o], magenta: a[5 + o], cyan: a[6 + o] };
  for (const k in v) st.setProperty('--o-' + k, v[k]);
  const pt = palTerm();
  st.setProperty('--x-bg', PALS[pt].bg);
  // otwarte terminale dostają nowe kolory od razu – sesja zostaje ta sama
  for (const s of Object.values(TM.s)) { try { s.term.options.theme = xtermTheme(pt); } catch (_) {} }
}
function xtermTheme(k) {
  const p = PALS[k] || PALS.baldur, a = p.a, n = ['black', 'red', 'green', 'yellow', 'blue', 'magenta', 'cyan', 'white'];
  const t = { background: p.bg, foreground: p.fg2, cursor: p.fg2, cursorAccent: p.bg, selectionBackground: p.sel };
  n.forEach((c, i) => { t[c] = a[i]; t['bright' + c[0].toUpperCase() + c.slice(1)] = a[i + 8]; });
  return t;
}
function setPal(kind, k, mode) {
  mode = mode || theme();
  if (kind === 'ui') store.set('baldur-ui-' + mode, k === PALDEF[mode] ? '' : k);
  else { store.set(`baldur-${kind === 'term' ? 'term' : 'output'}-${mode}`, k); if (!k) store.set(kind === 'term' ? 'baldur-term-motyw' : 'baldur-output', ''); }
  applyPal();
  render();
}
// próbka motywu: tło i kilka kolorów
const palOrder = mode => Object.keys(PALS).sort((x, y) => (!!PALS[x].l === (mode === 'jasny') ? 0 : 1) - (!!PALS[y].l === (mode === 'jasny') ? 0 : 1));
const palSwatch = (kind, k, cur, mode) => { const p = PALS[k], o = p.nb ? 0 : 8; return `<button class="palopt ${cur === k ? 'on' : ''}" data-act="pal" data-kind="${kind}" data-mode="${mode}" data-v="${k}" title="${esc(p.n)}"><span class="pv" style="background:${p.bg};color:${p.fg}"><i style="color:${p.a[2 + o]}">✓</i> <i style="color:${p.a[4 + o]}">apt</i> <i style="color:${p.a[3 + o]}">●</i><i style="color:${p.a[1 + o]}">●</i><i style="color:${p.a[5 + o]}">●</i></span><small>${esc(p.n)}</small></button>`; };
// „jak motyw” = bez własnego wyboru
const palPick = (kind, mode) => kind === 'ui' ? `<div class="pals">${palOrder(mode).filter(k => !!PALS[k].l === (mode === 'jasny')).map(k => palSwatch(kind, k, uiPal(mode), mode)).join('')}</div>`
  : `<div class="pals"><button class="palopt same ${palCur(kind, mode) ? '' : 'on'}" data-act="pal" data-kind="${kind}" data-mode="${mode}" data-v="">jak motyw</button>${palOrder(mode).map(k => palSwatch(kind, k, palCur(kind, mode), mode)).join('')}</div>`;
const palCur = (kind, mode) => palOwn(kind, mode) || (palGet(kind, mode) !== uiPal(mode) ? palGet(kind, mode) : '');
// lista w Logach i w terminalu: zmienia wybór tylko dla trybu, który jest teraz włączony
const palSelect = (kind) => { const m = theme(), cur = palGet(kind, m), grp = l => `<optgroup label="${l ? 'jasne' : 'ciemne'}">${Object.keys(PALS).filter(k => !!PALS[k].l === l).map(k => `<option value="${k}" ${cur === k ? 'selected' : ''}>${esc(PALS[k].n)}</option>`).join('')}</optgroup>`; return `<select class="inp palsel" data-act="palSel" data-kind="${kind}" title="Kolory w trybie ${m === 'jasny' ? 'jasnym' : 'ciemnym'} (drugi tryb ma własny wybór – w Ustawieniach)" aria-label="Kolory w trybie ${m === 'jasny' ? 'jasnym' : 'ciemnym'}">${m === 'jasny' ? grp(true) + grp(false) : grp(false) + grp(true)}</select>`; };
// czcionka – jak motyw: każde urządzenie swoja, w oknie w ustawieniach
const FONTS = [['', 'Obecna', 'systemowa (Segoe UI / Inter)'], ['atkinson', 'Atkinson Hyperlegible', 'najczytelniejsza, wyraźne cyfry i litery'], ['barlow', 'Barlow', 'techniczna, lekko zwężona'], ['dosis', 'Dosis', 'zaokrąglona, wąska']];
function font() { const f = isWindow() ? (S.cfg.Font || '') : (store.get('baldur-czcionka') || ''); return FONTS.some(x => x[0] === f) ? f : ''; }
function applyFont() { const f = font(); if (f) document.documentElement.dataset.font = f; else delete document.documentElement.dataset.font; }
function setFont(f) {
  if (isWindow()) { S.cfg.Font = f; if (U.form) U.form.Font = f; call('setFont', { font: f }).catch(e => toast(e.message)); } else store.set('baldur-czcionka', f);
  applyFont(); render();
}
applyFont();
// czcionka terminala i przebiegu – osobno od czcionki strony; każde urządzenie swoja
const MONOS = [['', 'Systemowa', 'Cascadia Mono, Consolas albo inna z tego urządzenia'], ['fira', 'Fira Code', 'szeroka, wyraźne zera'], ['hermit', 'Hermit', 'kanciasta, mocne kropki i przecinki'], ['meslo', 'Meslo', 'spokojna, znana z terminala na Macu']];
function mono() { const f = store.get('baldur-czcionka-mono') || ''; return MONOS.some(x => x[0] === f) ? f : ''; }
function applyMono() { const f = mono(); if (f) document.documentElement.dataset.mono = f; else delete document.documentElement.dataset.mono; }
const monoFam = () => getComputedStyle(document.documentElement).getPropertyValue('--omono').trim() || 'monospace';
// terminal mierzy znak przy starcie, więc czcionka musi być pobrana wcześniej
const monoReady = () => { const f = monoFam().split(',')[0]; return document.fonts ? Promise.race([Promise.all([document.fonts.load('13px ' + f), document.fonts.load('700 13px ' + f)]), new Promise(r => setTimeout(r, 3000))]).catch(() => {}) : Promise.resolve(); };
async function setMono(f) {
  store.set('baldur-czcionka-mono', f); applyMono(); render(); await monoReady();
  for (const s of Object.values(TM.s)) { s.term.options.fontFamily = monoFam() + ", 'Symbols Nerd Font Mono'"; if (s.fit && !s.el.hidden && s.el.offsetWidth) s.fit.fit(); }
}
applyMono();
// gęstość – zwarta (domyślnie) albo normalna; każde urządzenie swoja
function dense() { return store.get('baldur-gestosc') === 'normalna' ? 'normalna' : 'zwarta'; }
function applyDense() { if (dense() === 'zwarta') document.documentElement.dataset.dense = '1'; else delete document.documentElement.dataset.dense; }
applyDense();
// cieniowanie pod liniami wykresów – każde urządzenie swoje
function shade() { return store.get('baldur-cien') === '0' ? '0' : '1'; }
function applyShade() { if (shade() === '0') document.documentElement.dataset.noshade = '1'; else delete document.documentElement.dataset.noshade; }
applyShade();
// gradienty cieniowania wykresów: od osi (0) przezroczyste, ku górze skali (100) coraz mocniejsze – wspólne dla wszystkich wykresów
document.body.insertAdjacentHTML('beforeend', `<svg width="0" height="0" style="position:absolute" aria-hidden="true"><defs>${['cpu', 'mem', 'net', 'up', 'io'].map(c => `<linearGradient id="cg-${c}" gradientUnits="userSpaceOnUse" x1="0" y1="128" x2="0" y2="8"><stop offset="0" class="gs-${c}" stop-opacity=".02"/><stop offset="1" class="gs-${c}" stop-opacity=".42"/></linearGradient>`).join('')}</defs></svg>`);

let lastVersion = null;
// ekran przeżywa odświeżenie strony (F5) i przeładowanie po aktualizacji Baldura – pamiętany w tej karcie przeglądarki
const VIEWS_KEPT = ['pulpit', 'pakiety', 'monitoring', 'docker', 'siec', 'kopie', 'narzedzia', 'logi', 'ustawienia', 'o', 'maszyna'];
function viewSave() {
  try {
    const v = VIEWS_KEPT.includes(U.view) ? U.view : (U.back && VIEWS_KEPT.includes(U.back) ? U.back : 'monitoring');
    const g = U.guest ? { kind: U.guest.kind, id: U.guest.id, name: U.guest.name, t: U.guest.t || '', range: U.guest.range } : null;
    sessionStorage.setItem('baldur-widok', JSON.stringify({ v: v === 'maszyna' && !g ? 'monitoring' : v, g, tool: U.tool || '', spT: U.spT || '' }));
  } catch (_) {}
}
function viewRestore() {
  try {
    const o = JSON.parse(sessionStorage.getItem('baldur-widok') || 'null');
    if (!o || !VIEWS_KEPT.includes(o.v)) return;
    if (o.g && o.g.kind) U.guest = { kind: o.g.kind, id: o.g.id, name: o.g.name, t: o.g.t || '', range: o.g.range || 'hour' };
    if (o.tool) U.tool = o.tool;
    if (o.spT) U.spT = o.spT;
    U.view = o.v === 'maszyna' && !U.guest ? 'monitoring' : o.v;
  } catch (_) {}
}
window.onBaldurState = st => {
  const first = S === null;
  if (lastVersion && st.version && st.version !== lastVersion && st.mode === 'web') { location.reload(); return; } // nowa wersja serwera – nowa strona
  lastVersion = st.version;
  const wasSpeed = S && S.speed && S.speed.running;
  if (st.job && st.job.running && st.job.kind === 'check' && (!U.jobN || U.jobN.id !== st.job.id)) U.jobN = { id: st.job.id, n: ((S && S.last) || st.last || []).length };
  S = st;
  if (isView()) { const l = store.get('baldur-uklad'); S.cfg.Layout = LAYN[l] && l !== 'zadanie' ? l : S.cfg.Layout === 'zadanie' ? 'lista' : S.cfg.Layout; } // układ: każde urządzenie swój, bez zapisu na serwerze
  if (wasSpeed && !(S.speed && S.speed.running) && (U.view === 'siec' || U.spWin)) spLoad(); // pomiar się skończył
  if (first) { applyTheme(); applyFont(); viewRestore(); if (S.firstRun) U.view = 'ustawienia'; }
  if (U.modal && U.modal.type === 'update' && U.modal.phase === 'apply' && S.version === U.modal.info.version) { U.modal = null; toast('Baldur ' + S.version + ' działa ✓', true); }
  // świeży kontener chodzi zwykle w UTC: gdy strefy jeszcze nie ustawiono, Baldur dostaje ją z tej przeglądarki
  if (first && !isView() && !isWindow() && !S.cfg.TimeZone && S.tz === 'Local' || first && !isView() && !isWindow() && !S.cfg.TimeZone && S.tz === 'UTC') { const z = browserTZ(); if (z) call('setTimeZone', { data: z }).catch(() => {}); }
  if (first) { langCookie(); langReady = langApply().then(() => { if (!S.cfg.Lang && !isView()) call('setLang', { data: LANG }).catch(() => {}); }); langReady.finally(() => { langReady = null; render(); }); }
  else render();
};
let langReady = null;
function browserTZ() { try { return Intl.DateTimeFormat().resolvedOptions().timeZone || ''; } catch (_) { return ''; } }

// ---------------------------------------------------------------- język
// Źródłem jest polski; gotowy widok jest tłumaczony tuż przed wstawieniem (render → trDom), więc obejmuje też teksty z serwera.
// Słownik i zasady dopasowania: ui/i18n (Go robi to samo dla powiadomień i strony logowania).
const LANGK = 'baldur-jezyk', LANGS = [['pl', 'Polski', 'pl-PL'], ['en', 'English', 'en-GB'], ['de', 'Deutsch', 'de-DE'], ['es', 'Español', 'es-ES']];
const FL = {
  pl: '<path fill="#fff" d="M0 0h30v10H0z"/><path fill="#d4213d" d="M0 10h30v10H0z"/>',
  de: '<path fill="#1c1c1c" d="M0 0h30v7H0z"/><path fill="#d6202b" d="M0 6.7h30v7H0z"/><path fill="#f5c518" d="M0 13.3h30V20H0z"/>',
  es: '<path fill="#c0272d" d="M0 0h30v20H0z"/><path fill="#f4c21b" d="M0 5h30v10H0z"/>',
  en: '<path fill="#1f3c88" d="M0 0h30v20H0z"/><path stroke="#fff" stroke-width="4" d="m0 0 30 20M30 0 0 20"/><path stroke="#cf2234" stroke-width="1.6" d="m0 0 30 20M30 0 0 20"/><path stroke="#fff" stroke-width="6.6" d="M15 0v20M0 10h30"/><path stroke="#cf2234" stroke-width="4" d="M15 0v20M0 10h30"/>',
};
const flag = l => l ? `<svg class="flag" viewBox="0 0 30 20" fill="none" aria-hidden="true">${FL[l]}</svg>` : '<svg class="flag auto" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true"><circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c5 5 5 13 0 18M12 3c-5 5-5 13 0 18"/></svg>';
const flagSeg = (act, cur, list, label) => `<div class="seg flags" role="group" aria-label="${label}">${list.map(([v, t]) => `<button class="${cur === v ? 'on' : ''}" data-act="${act}" data-v="${v}" aria-pressed="${cur === v}" title="${t}" aria-label="${t}">${flag(v)}</button>`).join('')}</div>`;
const LOC = l => (LANGS.find(x => x[0] === l) || LANGS[1])[2];
let LANG = 'pl', TR = null;
const langPick = () => { const l = isWindow() ? S.cfg.Lang : store.get(LANGK); return LANGS.some(x => x[0] === l) ? l : ''; };
function langBrowser() { for (const l of navigator.languages || [navigator.language || '']) { const k = String(l).slice(0, 2).toLowerCase(); if (LANGS.some(x => x[0] === k)) return k; } return 'en'; }
function langCookie() { try { const l = store.get(LANGK); document.cookie = `baldur-jezyk=${l || ''}; path=/; SameSite=Lax; max-age=${l ? 31536000 : 0}`; } catch (_) {} } // dla strony logowania
async function langApply() {
  const l = langPick() || langBrowser(), k = 'baldur-slownik', v = (S ? S.version : '') + ':' + l;
  let d = [];
  if (l !== 'pl') {
    try { const c = JSON.parse(store.get(k) || 'null'); if (c && c.v === v) d = c.d; } catch (_) {}
    if (!d.length) { d = await call('i18n', { data: l }).catch(() => []); if (d.length) store.set(k, JSON.stringify({ v, d })); }
  }
  LANG = l; TR = d.length ? trTable(d) : null;
  document.documentElement.lang = l;
}
async function langSet(l) {
  if (isWindow()) { S.cfg.Lang = l; act('setLang', { data: l }).catch(() => {}); } else { store.set(LANGK, l); langCookie(); }
  await langApply(); render();
}
const HOLE = /\{#?(\d)\}/g, reEsc = s => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
function trTable(d) {
  const exact = new Map(), pats = [];
  for (const [a, b] of d) {
    if (!/\{#?\d\}/.test(a)) { exact.set(a, b); continue; }
    let re = '^', last = 0, lit = '', size = 0;
    const add = s => { re += reEsc(s); size += s.length; if (s.length > lit.length) lit = s; };
    for (const m of a.matchAll(HOLE)) { add(a.slice(last, m.index)); re += m[0][1] === '#' ? '([\\d.,]+)' : '(.+?)'; last = m.index + m[0].length; }
    add(a.slice(last));
    pats.push({ re: new RegExp(re + '$', 's'), lit, size, to: b, open: /^\{\d\}/.test(a) && !a.includes(' · ') });
  }
  pats.sort((x, y) => y.size - x.size);
  return { exact, pats, mem: new Map() };
}
let NTN = new Set(); // nazwy maszyn – „system” czy „logi” jako nazwa kontenera zostaje nazwą
function ntNames() {
  const n = new Set(machines().map(m => m.name));
  for (const s of (S && S.status) || []) for (const r of s.res || []) if (r.name) n.add(r.name);
  if (n.size !== NTN.size || [...n].some(x => !NTN.has(x))) { NTN = n; if (TR) TR.mem.clear(); }
}
function trDirect(s, d) {
  const e = TR.exact.get(s);
  if (e !== undefined) return NTN.has(s) ? null : e;
  for (const p of TR.pats) {
    if (!s.includes(p.lit)) continue;
    const m = p.re.exec(s);
    if (m && p.open && m[1].includes(' · ')) continue; // „a · b · 5 min temu” – najpierw podział na części
    if (m) return p.to.replace(HOLE, (_, n) => { const r = trTry(m[+n + 1], d + 1); return r === null ? m[+n + 1] : r; });
  }
  return null;
}
function trTry(s, d) {
  let c = s.trim();
  if (!c || d > 6) return null;
  const at = s.indexOf(c), pre = s.slice(0, at), post = s.slice(at + c.length);
  c = c.replace(/\s+/g, ' ');
  let r = trDirect(c, d);
  if (r !== null) return pre + r + post;
  for (const sp of [' · ', ', ', ' – ', ': ']) {
    const f = c.split(sp);
    if (f.length < 2) continue;
    let hit = false;
    for (let i = 0; i < f.length; i++) { const x = trTry(f[i], d + 1); if (x !== null) { f[i] = x; hit = true; } }
    if (hit) return pre + f.join(sp) + post;
  }
  let m = /^([\s·●✓✗▸•+!,;:–…-]+)(.+)$/s.exec(c); // sam znacznik na początku („▸ …”, „· …”)
  if (m && (r = trTry(m[2], d + 1)) !== null) return pre + m[1] + r + post;
  m = /^([\s·●✓✗▸•+!(,;:–…-]*)(.*?)([\s·✓)…:,.;?–-]*)$/s.exec(c);
  if (m && m[2] && m[2] !== c && (r = trTry(m[2], d + 1)) !== null) return pre + m[1] + r + m[3] + post;
  m = /^([\d.,]+)\s(.+)$/.exec(c);
  if (m && (r = trDirect(m[2], d + 1)) !== null) return pre + m[1] + ' ' + r + post;
  return null;
}
function T(s) {
  if (!TR || !s || !/\p{L}{2}|z/u.test(s)) return s;
  let r = TR.mem.get(s);
  if (r === undefined) {
    const x = trTry(s, 0);
    r = x === null ? s : x;
    if (TR.mem.size > 20000) TR.mem.clear();
    TR.mem.set(s, r);
    if (x === null && window.baldurMiss) window.baldurMiss.add(s.trim());
  }
  return r;
}
const Tlines = s => TR ? String(s).split('\n').map(T).join('\n') : s;
const TRATTR = ['title', 'placeholder', 'aria-label', 'alt', 'label'];
// podpowiedzi chowają się w (i): dymek po najechaniu, na telefonie po dotknięciu
const tipEl = html => { const s = document.createElement('span'); s.className = 'tip'; s.tabIndex = 0; s.setAttribute('role', 'note'); s.innerHTML = `${I('info', 's')}<span class="tipb">${html}</span>`; return s; };
function tipify(root) {
  for (const e of root.querySelectorAll('.field>small:not([data-keep])')) {
    const l = e.parentNode.querySelector(':scope>label'), tip = tipEl(e.innerHTML);
    if (!l) { e.replaceWith(tip); continue; }
    let w = l.parentNode.classList.contains('flab') ? l.parentNode : null;
    if (!w) { w = document.createElement('div'); w.className = 'flab'; l.replaceWith(w); w.append(l); }
    w.append(tip); e.remove();
  }
  for (const e of root.querySelectorAll('[data-hint]')) {
    const tip = tipEl(e.innerHTML), box = e.closest('.card,.modal,.optsbox');
    const head = e.dataset.hint === 'here' ? null : box ? box.querySelector('.lab,h2,.row>b') : root.querySelector('.top h1');
    if (!head || head.contains(e)) { e.replaceWith(tip); continue; }
    e.remove();
    if (head.tagName === 'H1' || head.tagName === 'B') head.after(tip); else head.append(tip);
  }
}
let tipOn = null, tipSrc = '';
const tipStale = t => { const b = t.querySelector('.tipb'); return t !== tipOn || !b || b.innerHTML !== tipSrc; }; // morph używa tych samych elementów na innym ekranie
function tipShow(el) {
  let b = document.getElementById('tipbox');
  if (!b) { b = document.createElement('div'); b.id = 'tipbox'; b.setAttribute('role', 'tooltip'); document.body.append(b); }
  const src = el.querySelector('.tipb'); if (!src) return tipHide();
  b.innerHTML = tipSrc = src.innerHTML; b.style.display = 'block'; tipOn = el;
  const r = el.getBoundingClientRect(), w = b.offsetWidth, h = b.offsetHeight, vw = document.documentElement.clientWidth;
  b.style.left = Math.max(8, Math.min(vw - w - 8, r.left + r.width / 2 - w / 2)) + 'px';
  b.style.top = (r.bottom + 8 + h > innerHeight - 8 && r.top - h - 8 > 8 ? r.top - h - 8 : r.bottom + 8) + 'px';
}
function tipHide() { const b = document.getElementById('tipbox'); if (b) b.style.display = 'none'; tipOn = null; }
document.addEventListener('mouseover', e => { const t = e.target.closest && e.target.closest('.tip'); if (t && tipStale(t)) tipShow(t); else if (!t && tipOn && !tipOn.matches(':focus')) tipHide(); });
document.addEventListener('focusin', e => { const t = e.target.closest && e.target.closest('.tip'); if (t) tipShow(t); else tipHide(); });
document.addEventListener('focusout', e => { if (e.target.closest && e.target.closest('.tip')) tipHide(); });
document.addEventListener('scroll', tipHide, true);
// (i) w nagłówku albo przycisku: kliknięcie pokazuje dymek i nic więcej
document.addEventListener('click', e => { const t = e.target.closest && e.target.closest('.tip'); if (!t) { if (tipOn) tipHide(); return; } e.stopPropagation(); e.preventDefault(); if (tipStale(t)) tipShow(t); }, true);

function trDom(root) {
  if (!TR) return;
  ntNames();
  const w = document.createTreeWalker(root, 5, { acceptNode: n => n.nodeType === 1 && (n.tagName === 'TEXTAREA' || n.tagName === 'STYLE' || n.hasAttribute('data-nt')) ? 2 : 1 });
  for (let n = w.nextNode(); n; n = w.nextNode()) {
    if (n.nodeType === 3) {
      const v = n.nodeValue, r = v.includes('\n') && v.trim().includes('\n') && n.parentNode.closest('pre,code') ? Tlines(v) : T(v);
      if (r !== v) n.nodeValue = r;
    } else for (const a of TRATTR) if (n.hasAttribute(a)) { const v = n.getAttribute(a), r = v.includes('\n') ? Tlines(v) : T(v); if (r !== v) n.setAttribute(a, r); }
  }
}

// ---------------------------------------------------------------- pomocnicze
const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
const gb = b => (b / 1073741824).toFixed(1);
// dyski liczone po 1000, jak w panelu Proxmoxa (RAM po 1024, też jak tam)
const gd = b => (b / 1e9).toFixed(1);
const tb = b => b >= 1e12 ? (b / 1e12).toFixed(2) + ' TB' : gd(b) + ' GB';
const szFmt = b => b >= 1e9 ? (b / 1e9).toFixed(b < 1e10 ? 1 : 0) + ' GB' : Math.round(b / 1e6) + ' MB';
const pct = f => Math.round(f * 100);
const barCls = f => f > 0.9 ? 'b' : f > 0.75 ? 'w' : '';
const bar = f => `<div class="bar"><i class="${barCls(f)}" style="width:${Math.max(0, Math.min(100, pct(f)))}%"></i></div>`;
const dur = s => { s = +s || 0; if (s < 60) return Math.max(0, Math.round(s)) + ' s'; const d = Math.floor(s / 86400), h = Math.floor(s % 86400 / 3600), m = Math.floor(s % 3600 / 60), ss = Math.floor(s % 60); return d ? `${d} d ${h} h` : h ? `${h} h ${m} min` : `${m} min ${ss} s`; };
// wszystkie godziny i daty w strefie Baldura (Ustawienia) – tak samo jak w logach z serwera, także gdy telefon jest w innej strefie
for (const f of ['toLocaleString', 'toLocaleTimeString', 'toLocaleDateString']) {
  const orig = Date.prototype[f];
  Date.prototype[f] = function (loc, opt) { return orig.call(this, loc === 'pl-PL' ? LOC(LANG) : loc, Object.assign(S && S.tz && S.tz !== 'Local' ? { timeZone: S.tz } : {}, opt || {})); };
}
const hhmm = t => t ? new Date(t * 1000).toLocaleTimeString('pl-PL', { hour: '2-digit', minute: '2-digit' }) : '';
const ago = t => {
  if (!t) return '–';
  const s = Date.now() / 1000 - t;
  if (s < 3600) return 'przed chwilą';
  if (s < 86400) return Math.floor(s / 3600) + ' h temu';
  const d = Math.floor(s / 86400);
  return d === 1 ? 'wczoraj' : d + ' dni temu';
};
const plural = (n, a, b, c) => n === 1 ? a : (n % 10 >= 2 && n % 10 <= 4 && (n % 100 < 10 || n % 100 >= 20)) ? b : c;
const pk = n => n + ' ' + plural(n, 'pakiet', 'pakiety', 'pakietów');
const machG = n => n + (n === 1 ? ' maszyny' : ' maszyn'); // z 5 maszyn
const machL = n => n + (n === 1 ? ' maszynie' : ' maszynach'); // na 5 maszynach
const mach = n => n + ' ' + plural(n, 'maszyna', 'maszyny', 'maszyn');
const isSecPkg = p => /security/i.test(p.src || '');
const isKernel = n => /^(linux-image|linux-headers|linux-modules|linux-generic|linux-signed|proxmox-kernel|pve-kernel|proxmox-default-kernel|linux-virtual|linux-kernel)/.test(n);
const label = m => m.kind === 'CT' ? `CT ${m.id}` : m.kind;
// pakiety, które aktualizacja usunie (apt-get dist-upgrade potrafi coś odinstalować) – pokazywane przed aktualizacją
const removesLine = m => (m.removes || []).length ? `<span class="pill bad">${I('x')}usunie ${pk(m.removes.length)}</span> <span class="mono" style="font-size:12.5px">${m.removes.slice(0, 8).map(r => esc(r.name) + (r.old ? ` <span class="mut">${esc(r.old)}</span>` : '')).join(', ')}${m.removes.length > 8 ? ` +${m.removes.length - 8}` : ''}</span>` : '';
// maszyna nazwana tak jak jej rodzaj („PBS pbs”) – w pastylce wystarczy sama nazwa
const sameName = m => m.kind !== 'CT' && String(m.kind).toLowerCase() === String(m.name).toLowerCase();
const kindPill = m => `<span class="kind k-${esc(m.kind)}">${esc(label(m))}</span>`;
const word = () => `<img class="word wl" src="${IMG.wl}" alt="Baldur"><img class="word wd" src="${IMG.wd}" alt="Baldur">`;

// ikony (kreska 1.9, styl lucide)
const P = {
  grid: '<rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/>',
  layers: '<path d="m12 3 9 5-9 5-9-5z"/><path d="m3 12.5 9 5 9-5"/><path d="m3 17 9 5 9-5"/>',
  box: '<path d="M21 8 12 3 3 8v8l9 5 9-5z"/><path d="m3 8 9 5 9-5M12 13v8"/>',
  rot: '<path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><path d="M3 3v5h5"/>',
  file: '<path d="M14 3H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9z"/><path d="M14 3v6h6M8 13h8M8 17h6"/>',
  cog: '<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z"/>',
  info: '<circle cx="12" cy="12" r="9"/><path d="M12 16v-4M12 8h.01"/>',
  out: '<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4M16 17l5-5-5-5M21 12H9"/>',
  moon: '<path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>',
  up: '<path d="M12 19V5M5 12l7-7 7 7"/>',
  down: '<path d="m6 9 6 6 6-6"/>',
  expand: '<path d="M15 3h6v6M9 21H3v-6M21 3l-7 7M3 21l7-7"/>',
  chevl: '<path d="m15 18-6-6 6-6"/><path d="m21 18-6-6 6-6" opacity=".45"/>',
  chevr: '<path d="m9 18 6-6-6-6"/><path d="m3 18 6-6-6-6" opacity=".45"/>',
  clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3.5 2"/>',
  gauge: '<path d="M4.2 18a9 9 0 1 1 15.6 0"/><path d="m12 13 4.5-4.5"/><circle cx="12" cy="13" r="1.4"/>',
  shield: '<path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/>',
  check: '<path d="M20 6 9 17l-5-5"/>',
  x: '<path d="M18 6 6 18M6 6l12 12"/>',
  search: '<circle cx="11" cy="11" r="7"/><path d="m21 21-4.3-4.3"/>',
  bug: '<path d="M8 9a4 4 0 0 1 8 0"/><rect x="7" y="9" width="10" height="11" rx="5"/><path d="M12 9v11M3 13h4M17 13h4M4 7l3 3M20 7l-3 3M4 20l3-3M20 20l-3-3"/>',
  stop: '<rect x="6" y="6" width="12" height="12" rx="2"/>',
  dl: '<path d="M12 3v12M7 10l5 5 5-5M5 21h14"/>',
  ul: '<path d="M12 21V9M7 14l5-5 5 5M5 3h14"/>',
  menu: '<path d="M4 6h16M4 12h16M4 18h16"/>',
  minus: '<path d="M5 12h14"/>',
  circle: '<circle cx="12" cy="12" r="8"/>',
  copy: '<rect x="9" y="9" width="12" height="12" rx="2"/><path d="M5 15H4a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1h10a1 1 0 0 1 1 1v1"/>',
  lock: '<rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>',
  key: '<circle cx="7.5" cy="15.5" r="4.5"/><path d="m21 2-9.6 9.6M15.5 7.5l3 3L22 7l-3-3"/>',
  back: '<path d="M19 12H5M12 19l-7-7 7-7"/>',
  temp: '<path d="M14 14.8V4a2 2 0 0 0-4 0v10.8a4 4 0 1 0 4 0z"/>',
  grid4: '<path d="M3 4h4v4H3zM10 4h4v4h-4zM17 4h4v4h-4zM3 10h4v4H3zM10 10h4v4h-4zM17 10h4v4h-4zM3 16h4v4H3zM10 16h4v4h-4zM17 16h4v4h-4z"/>',
  sync: '<path d="M21 12a9 9 0 0 1-15.4 6.4L3 16M3 12a9 9 0 0 1 15.4-6.4L21 8M21 3v5h-5M3 21v-5h5"/>',
  hash: '<path d="M5 9h15M4 15h15M10 4 8 20M16 4l-2 16"/>',
  cpu: '<rect x="6" y="6" width="12" height="12" rx="2"/><path d="M10 10h4v4h-4zM9 2v4M15 2v4M9 18v4M15 18v4M2 9h4M2 15h4M18 9h4M18 15h4"/>',
  ram: '<path d="M2 7h20v3a2 2 0 0 0 0 4v3H2v-3a2 2 0 0 0 0-4z"/><path d="M7 10v4M12 10v4M17 10v4"/>',
  updown: '<path d="M8 4v16M4 16l4 4 4-4M16 20V4M12 8l4-4 4 4"/>',
  col2: '<rect x="3" y="5" width="7.5" height="14" rx="1.5"/><rect x="13.5" y="5" width="7.5" height="14" rx="1.5"/>',
  col3: '<rect x="2" y="5" width="5" height="14" rx="1.2"/><rect x="9.5" y="5" width="5" height="14" rx="1.2"/><rect x="17" y="5" width="5" height="14" rx="1.2"/>',
  col4: '<path d="M3 5v14M9 5v14M15 5v14M21 5v14" stroke-width="3.2"/>',
  broom: '<path d="M20.5 3.5 13 11"/><path d="m10.2 8.6 5.2 5.2"/><path d="M10.2 8.6C8 10.8 5.6 11.6 3 11.6c.3 4.400 4.600 8.800 9.400 9.400 0-2.700.8-5 3-7.200z"/><path d="M6.600 16.200 9 13.800M9.400 18.800l1.900-2.300"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  pen: '<path d="M4 20h4L19 9l-4-4L4 16v4zM13.5 6.5l4 4"/>',
  trash: '<path d="M3 6h18M8 6V4h8v2M6 6l1 14h10l1-14M10 11v6M14 11v6"/>',
  archive: '<path d="M21 8v13H3V8M1 3h22v5H1zM10 12h4"/>',
  scroll: '<path d="M8 21h12a2 2 0 0 0 2-2v-2H10v2a2 2 0 1 1-4 0V5a2 2 0 1 0-4 0v3h4M19 17V5a2 2 0 0 0-2-2H4M10 8h6M10 12h6"/>',
  heal: '<path d="M10.5 20.5 3.5 13.5a4.95 4.95 0 1 1 7-7l7 7a4.95 4.95 0 1 1-7 7ZM8.5 8.5l7 7M12 10.5h.01M10.5 12h.01M13.5 12h.01M12 13.5h.01"/>',
  tool: '<path d="M14.7 6.3a4 4 0 0 0 5 5L22 9a6 6 0 0 1-8.5 6.3L7 21.8a2.1 2.1 0 0 1-3-3l6.5-6.5A6 6 0 0 1 16.8 3.8z"/>',
  chev: '<path d="m6 9 6 6 6-6"/>',
  pulse: '<path d="M3 12h4l3-8 4 16 3-8h4"/>',
  net: '<circle cx="6" cy="12" r="2.5"/><circle cx="18" cy="6" r="2.5"/><circle cx="18" cy="18" r="2.5"/><path d="m8.2 10.9 7.6-3.8M8.2 13.1l7.6 3.8"/>',
  term: '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="m7 9 3 3-3 3M13 15h4"/>',
  home: '<path d="M3 11 12 4l9 7"/><path d="M5 10v10h14V10"/><path d="M10 20v-6h4v6"/>',
  pie: '<path d="M21 12A9 9 0 1 1 12 3v9z"/><path d="M15 3.5A9 9 0 0 1 20.5 9H15z"/>',
  power: '<path d="M12 3v9"/><path d="M6.3 6.3a8 8 0 1 0 11.4 0"/>',
  play: '<path d="M7 4v16l13-8z"/>',
  cam: '<path d="M4 7h3l2-3h6l2 3h3v12H4z"/><circle cx="12" cy="13" r="3.5"/>',
  save: '<path d="M5 3h11l3 3v15H5z"/><path d="M8 3v6h8V3M8 21v-7h8v7"/>',
};
const I = (n, c = '') => `<svg class="i ${c}" viewBox="0 0 24 24" aria-hidden="true">${P[n] || ''}</svg>`;
const spin = '<span class="spin"></span>';

function toast(msg, ok) { U.toast = { msg, ok }; render(); clearTimeout(toast.t); toast.t = setTimeout(() => { U.toast = null; render(); }, ok ? Math.max(3500, String(msg).length * 70) : 7000); }
function act(method, args, okMsg) {
  return call(method, args).then(r => { if (okMsg) toast(okMsg, true); return r; }).catch(e => { toast(e.message || String(e)); throw e; });
}

// stan wyliczony
function machines() { return (S && S.last) || []; }
function statusOf(target) { return ((S && S.status) || []).find(s => s.target === target); }
// czas działania liczony od chwili odczytu, żeby nie stał w miejscu między odczytami
const upFor = s => dur(+s.kv.uptime + (s.at ? Math.max(0, Math.floor(Date.now() / 1000) - s.at) : 0));
function pveStatus() { return S && statusOf(S.cfg.Pve); }
function resOf(id) { const p = pveStatus(); return p && (p.res || []).find(r => String(r.vmid) === String(id)); }
function lastApt(m) {
  if (m.kind === 'CT') { const r = resOf(m.id); return r && r.updates && r.updates.lastApt; }
  const s = statusOf(m.target); return s && +s.kv.lastapt;
}
function upgradable() { return machines().filter(m => m.count > 0 && !m.failed && !m.skipped); }
function needReboot() { return machines().filter(m => m.reboot); }
function selection() {
  if (isView()) return new Set(); // podgląd niczego nie wybiera
  // po każdym nowym sprawdzeniu domyślnie zaznaczone wszystko, co ma aktualizacje
  // (pulpit bywa rysowany w trakcie sprawdzania – wtedy wynik jeszcze się zmieni)
  if (U.sel === null || U.selFor !== S.lastTime) { U.sel = new Set(upgradable().map(m => m.key)); U.selFor = S.lastTime; }
  for (const k of [...U.sel]) if (!upgradable().some(m => m.key === k)) U.sel.delete(k);
  return U.sel;
}
function totals() {
  const up = upgradable();
  return { n: up.length, all: machines().length, pk: up.reduce((a, m) => a + m.count, 0), sec: up.reduce((a, m) => a + m.security, 0), reboot: needReboot().length };
}
const busy = () => !!(S && S.job && S.job.running);
const hasAPI = () => !!(S && (S.cfg.PveToken || S.api)) || !!(S && S.demoAPI);
function jobVisible() { const j = S && S.job; return j && (j.running || j.id !== U.hideJob && (!j.old || U.openJob)) && j.kind !== 'key' && j.kind !== 'prepare' ? j : null; }
const isPhone = () => window.matchMedia && matchMedia('(max-width: 720px)').matches;

// pastylka stanu maszyny
// co aktualizacja uruchomi od nowa: lista z ostatniego sprawdzenia (usługi używające wymienianych plików)
function restartLine(m) {
  const l = m.restarts || [], many = l.length > 8;
  const boot = m.willBoot === 'jądro' ? 'nowe jądro – potem restart maszyny' : m.willBoot ? 'biblioteki systemowe – potem przyda się restart maszyny' : '';
  if (!l.length && !boot) return '';
  return `<div style="font-size:12.5px;white-space:normal">${boot ? `<div class="sec">${I('rot', 's')} <span>${boot}</span></div>` : ''}${l.length ? `<div class="mut" title="${esc(l.join(', '))}"><span>usługi do restartu:</span> <span class="mono" data-nt>${esc(l.slice(0, 8).join(', '))}${many ? ' +' + (l.length - 8) : ''}</span></div>` : ''}</div>`;
}
// migawki sprzed aktualizacji, które można jeszcze cofnąć
const upSnaps = id => { const st = statusOf(S.cfg.Pve); return (st && st.snaps && st.snaps[id]) || []; };
const snapWhen = n => { const d = /^baldur(\d{4})(\d\d)(\d\d)(\d\d)(\d\d)$/.exec(n); return d ? `${d[3]}.${d[2]}, ${d[4]}:${d[5]}` : n; };
const undoBtn = (id, name, s) => `<button class="btn sm" data-act="upUndo" data-id="${esc(id)}" data-name="${esc(name)}" data-s="${esc(s)}">Cofnij do…</button>`;
// maszyna wyłączona podczas sprawdzania mogła już wstać – liczy się stan z Proxmoxa
const isOff = m => { const x = m.kind === 'CT' && U.mon && U.mon.items.find(i => i.type === 'lxc' && String(i.id) === String(m.id)); return x ? x.status !== 'running' : m.skipped === 'zatrzymany'; };
const skipTxt = m => m.skipped !== 'zatrzymany' ? 'pominięty (' + esc(m.skipped) + ')' : isOff(m) ? 'wyłączona' : 'działa, jeszcze niesprawdzona';
// symbol systemu z czcionki Nerd Fonts; pełna nazwa w podpowiedzi
const OSICO = [['raspbian|raspberry', '\uf315'], ['ubuntu', '\uf31b'], ['debian', '\uf306'], ['alpine', '\uf300'], ['arch', '\uf303'], ['fedora', '\uf30a'], ['rocky', '\uf32b']];
function osTag(v, kind) {
  const s = osShort(v), x = OSICO.find(o => new RegExp(o[0], 'i').test(s));
  if (/^(PVE|PBS) /.test(s)) return `<span title="${esc(s)}" data-nt>${esc(s.slice(4))}</span>`; // rodzaj stoi obok, w pastylce
  return `<span class="osn" title="${esc(v)}" data-nt><i class="osi" aria-hidden="true">${x ? x[1] : '\uf31a'}</i><span>${esc(x ? s.replace(/^[A-Za-z ]+/, '').replace(/ LTS$/, '') || s : s)}</span></span>`;
}
// system, czas działania i obciążenie w stałych kolumnach: długość jednej wartości nie przesuwa reszty
const hostLine = (os, up, load, cpus) => `<div class="hsl mut">${osTag(os)}<span title="czas działania" aria-label="czas działania">${I('clock', 's')}<span>${up}</span></span><span title="obciążenie / liczba CPU" aria-label="obciążenie">${I('gauge', 's')}<span data-nt>${esc(String(load || '').split(' ')[0])} / ${esc(cpus)}</span></span></div>`;
const osShort = v => String(v || '').replace(/ GNU\/Linux/, '').replace(/\s*\(.*\)/, '');
function statePills(m) {
  if (m.failed) return `<span class="pill bad" title="${esc(m.errors.join(' | '))}">${I('x')}błąd</span> <span class="bad" style="font-size:12.5px;white-space:normal">${esc(m.errors[0] || '')}</span>`;
  if (m.skipped) return `<span class="mut" style="font-size:12.5px">${skipTxt(m)}</span>`;
  if (m.count < 0) return '<span class="mut">?</span>';
  if (m.count === 0) return `<span class="pill ok">${I('check')}aktualny</span>`;
  return `<span class="pill up">${I('up')}${pk(m.count)}</span>${m.security ? ` <span class="pill sec">${I('shield')}${m.security} bezp.</span>` : ''}`;
}

// stan aktualizacji w nagłówku karty; kliknięcie otwiera zakładkę „Aktualizacje”
function updPill(m, kind) {
  if (!m || m.skipped || !m.failed && m.count < 0) return '';
  const go = (cls, txt) => `<button class="pill ${cls}" data-act="updTab" data-kind="${kind}">${txt}</button>`;
  return (m.failed ? go('bad', `${I('x')}błąd sprawdzania`) : m.count ? go('up', `${I('up')}${pk(m.count)}`) : go('ok', `${I('check')}aktualny`)) + (m.reboot ? go('sec', `${I('rot')}czeka na restart`) : '');
}
// zakładka „Aktualizacje”, taka sama na karcie kontenera i każdego hosta
function updTab(m) {
  const p = m ? rowDetail(m, 'parts') : null;
  return { k: 'aktualizacje', t: 'Aktualizacje', n: p ? p.n : '', bad: !!(m && m.failed), body: () => (m && m.count > 0 && !m.failed && !m.skipped && !isView() ? `<div class="row" style="margin-bottom:12px"><button class="btn sm start" data-act="upgradeOne" data-k="${esc(m.key)}" ${busy() ? 'disabled' : ''}>${I('up', 's')}Aktualizuj ${esc(m.name)}</button></div>` : '') + (p ? p.upd() : '<div class="mut">Aktualizacje będzie widać po sprawdzeniu.</div>') };
}

// ---------------------------------------------------------------- morf DOM
function syncAttrs(x, y) {
  const same = x.id && x.id === y.id; // to samo pole co przed chwilą
  for (const at of [...x.attributes]) if (!y.hasAttribute(at.name)) x.removeAttribute(at.name);
  for (const at of [...y.attributes]) if (x.getAttribute(at.name) !== at.value) x.setAttribute(at.name, at.value);
  // pole bez „value” w widoku (hasła, kody) trzyma to, co wpisano – odświeżenie stanu go nie czyści
  if (x.tagName === 'INPUT') {
    if (x.type === 'checkbox' || x.type === 'radio') { const c = y.hasAttribute('checked'); if (x.checked !== c) x.checked = c; }
    else if (x !== document.activeElement && (y.hasAttribute('value') || !same)) { const v = y.getAttribute('value') || ''; if (x.value !== v) x.value = v; }
  }
  if (x.tagName === 'TEXTAREA' && x !== document.activeElement && x.value !== y.value) x.value = y.value;
}
function morph(from, to) {
  const a = [...from.childNodes], b = [...to.childNodes];
  for (let i = 0; i < b.length; i++) {
    const nb = b[i], na = a[i];
    if (!na) { from.appendChild(nb); continue; }
    if (na.nodeType !== nb.nodeType || na.nodeName !== nb.nodeName || (na.nodeType === 1 && (na.getAttribute('data-key') !== nb.getAttribute('data-key') || na.tagName === 'INPUT' && na.type !== nb.type))) { from.replaceChild(nb, na); continue; }
    if (na.nodeType !== 1) { if (na.nodeValue !== nb.nodeValue) na.nodeValue = nb.nodeValue; continue; }
    syncAttrs(na, nb);
    if (nb.hasAttribute('data-own')) continue; // treścią zarządza osobny kod
    morph(na, nb);
  }
  for (let i = b.length; i < a.length; i++) a[i].remove();
}

// ---------------------------------------------------------------- rysowanie
function render() {
  const root = document.getElementById('root');
  if (langReady) return; // słownik w drodze – bez mignięcia po polsku
  if (!S) { root.innerHTML = `<div class="empty">${spin}</div>`; return; }
  const phone = isPhone();
  U.jobShown = false;
  U.chartReg = []; // wykresy dopisują się podczas budowania widoku (dymek pod kursorem)
  if (isView() && !VIEW_SCREENS.includes(U.view)) U.view = 'pulpit';
  viewSave();
  ctRmDone();
  let body = mainView(phone);
  let dj = !U.jobShown && jobVisible();
  if (dj && !(dj.running || U.openJob || dj.kind !== 'check')) dj = null;
  if (dj && dj.id !== U.dockJobId) { U.dockJobId = dj.id; if (dj.running) U.dockSel = 'job'; U.dockMin = false; } // nowe zadanie Baldura wychodzi na wierzch
  // jedno miejsce na dole: przy kilku zadaniach naraz są zakładki, na wierzchu to, co wybrano albo co ruszyło ostatnie
  const dl = dockList(dj), dk = dl.find(x => x.k === U.dockSel) || dl.slice().sort((x, y) => (y.j.started || 0) - (x.j.started || 0))[0];
  if (dk || U.dockHad) { U.dockHad = !!dk; try { sessionStorage.setItem('baldur-dock', dk && !U.dockMin ? '1' : ''); } catch (_) {} }
  if (dk) body += dk.k === 'clog' ? viewClog(dl) : viewJob(dk.j, true, dl, dk.k);
  if (!['terminal', 'dysk'].includes(U.view)) body += '<footer class="copy" data-key="copy" data-nt>© Blaoyne 2026</footer>'; // terminal i mapa dysku biorą całą wysokość
  const lay = S.cfg.Layout || 'lista';
  mainSize(lay);
  let html = '';
  if (phone) html = `<div class="app">${phead()}<main class="main">${body}</main>${bnav()}</div>${U.more ? moreSheet() : ''}`;
  else if (lay === 'karty' && !U.jobShown) html = `<div class="app"><main class="main">${headerB()}${body}</main></div>`;
  else html = `<div class="app">${side()}<main class="main">${body}</main></div>`;
  html += optsWin() + speedWin() + bkWin() + pbsEdWin() + winWin();
  if (U.modal) html += modal();
  if (U.toast) html += `<div class="toast ${U.toast.ok ? 'ok' : ''}" role="status">${esc(U.toast.msg)}${U.toast.ok ? '' : ' <button class="linkbtn" data-act="repOpen">Zgłoś błąd</button>'}</div>`;
  const tpl = document.createElement('div');
  tpl.innerHTML = html;
  if (isView()) viewOnly(tpl);
  tipify(tpl);
  trDom(tpl);
  morph(root, tpl);
  if (tipOn && (!tipOn.isConnected || tipStale(tipOn))) tipHide();
  // kręciołki i kursor zgrane z zegarem strony – nowy element nie zaczyna obrotu od zera
  for (const el of root.querySelectorAll('.spin,.cursor')) { try { for (const an of el.getAnimations()) an.startTime = 0; } catch (_) {} }
  clogMount();
  termPlace();
  queueFit(root); dockRoom(root);
  if (!tip.line.hidden && tip.svg) { const q = tip.svg.isConnected && tip.svg.getBoundingClientRect(); if (!q || Math.abs(q.top - tip.top) > 1) chartHide(); }
  const dm = root.querySelector('.dmap'); if (dm && dm.clientWidth && Math.abs(dm.clientWidth - (U.dmapW || 0)) > 4) { U.dmapW = dm.clientWidth; setTimeout(render, 0); }
  const t = root.querySelector('.term.follow');
  if (t && U.follow && t.scrollTop < (t._top || 0) - 1 && t.scrollHeight - t.scrollTop - t.clientHeight > 2) { U.follow = false; setTimeout(render, 0); } // przewinięte w górę tuż przed odświeżeniem
  if (t) { if (U.follow && !U.logHold) t.scrollTop = t.scrollHeight; t._top = t.scrollTop; }
}

// telefon: okienko stoi nad dolnym menu, a strona dostaje pod sobą tyle miejsca, żeby dało się ją przewinąć do końca
function dockRoom(root) {
  const st = document.documentElement.style, b = isPhone() && root.querySelector('.bnav'), d = b && root.querySelector('.jobdock:not(.full)');
  st.setProperty('--bn', (b ? b.offsetHeight : 0) + 'px'); st.setProperty('--dk', (d ? d.offsetHeight : 0) + 'px');
}
const bkWarnN = () => { const w = S.bkWarn || {}; return (w.pve || 0) + (w.pbs || 0); };
// menu: na tablecie domyślnie zwinięte, dopóki ktoś go sam nie rozwinie
const menuMini = () => { const v = store.get('baldur-menu'); return v ? v === 'zwiniete' : innerWidth <= 1000; };
// szerokość samej treści (bez menu): „m” – tablet, „s” – tablet z rozwiniętym menu; telefon ma własne reguły
function mainSize(lay) { const w = innerWidth - (lay === 'karty' ? 0 : menuMini() ? 64 : 216), d = document.documentElement; if (isPhone() || w >= 860) delete d.dataset.mw; else d.dataset.mw = w < 660 ? 's' : 'm'; }
function side() {
  const t = totals(), j = busy();
  const mini = menuMini();
  const nav = (v, ic, txt, extra = '') => `<button class="nav ${U.view === v ? 'on' : ''}" data-act="view" data-v="${v}" title="${txt}">${I(ic)}<span class="txt">${txt}</span>${extra}</button>`;
  const th = theme();
  const tog = mini ? 'Rozwiń menu' : 'Zwiń menu';
  // klik w logo albo w puste miejsce paska zwija i rozwija menu
  return `<nav class="side ${mini ? 'mini' : ''}" data-act="sideTog" aria-label="Menu">
    <button class="brand" data-act="sideTog" title="${tog}" aria-label="${tog}" aria-expanded="${!mini}">${word()}<img class="bmark wl" src="${IMG.bl}" alt="Baldur"><img class="bmark wd" src="${IMG.bd}" alt="Baldur"></button>
    ${nav('pulpit', 'grid', 'Pulpit', j ? `<span class="badge">${spin}</span>` : t.n ? `<span class="badge ${t.sec ? 'sec' : ''}">${t.n}</span>` : '')}
    ${nav('monitoring', 'pulse', 'Monitoring', t.reboot ? `<span class="badge sec" title="czeka na restart">${t.reboot}</span>` : '')}
    ${nav('docker', 'layers', 'Docker')}
    ${nav('pakiety', 'box', 'Pakiety', t.pk ? `<span class="badge">${t.pk}</span>` : '')}
    ${nav('kopie', 'save', 'Kopie', bkWarnN() ? `<span class="badge sec" title="wymagają uwagi">${bkWarnN()}</span>` : '')}
    ${nav('siec', 'gauge', 'Sieć')}
    ${isView() ? '' : nav('narzedzia', 'tool', 'Narzędzia') + nav('logi', 'file', 'Logi')}
    <div class="grow"></div>
    <div class="seg" role="group" aria-label="Motyw"><button class="${th === 'jasny' ? 'on' : ''}" data-act="theme" data-v="jasny">${I('sun', 's')}Jasny</button><button class="${th === 'ciemny' ? 'on' : ''}" data-act="theme" data-v="ciemny">${I('moon', 's')}Ciemny</button></div><button class="nav minitheme" data-act="themeTog" title="${th === 'jasny' ? 'Przełącz na ciemny' : 'Przełącz na jasny'}" aria-label="Motyw">${I(th === 'jasny' ? 'moon' : 'sun')}</button>
    ${nav('ustawienia', 'cog', 'Ustawienia', cfgDiff() ? '<span class="badge sec" title="niezapisane zmiany">●</span>' : '')}
    ${nav('o', 'info', 'O programie')}
    ${isWeb() ? `<button class="nav" data-act="logout" title="Wyloguj">${I('out')}<span class="txt">Wyloguj</span></button>` : ''}
    <div class="foot"><img src="${IMG.ps}" alt=""><div><b>Baldur ${esc(S.version.replace(/\.0$/, ''))}</b>${isView() ? 'tylko podgląd' : isWeb() ? esc(S.selfHost) : 'zarządzanie serwerami'}</div></div>
  </nav>`;
}

function phead() {
  return `<header class="phead"><div class="grow">${word()}<small>${busy() ? esc(S.job.title.toLowerCase()) + '…' : S.lastTime ? 'sprawdzone ' + hhmm(S.lastTime) : 'jeszcze nie sprawdzano'}</small></div>
    ${logBtn('ico')}<button class="btn ico" data-act="check" ${busy() ? 'disabled' : ''} aria-label="Sprawdź">${busy() ? spin : I('sync')}</button></header>`;
}
function bnav() {
  const t = totals();
  const mon = ['maszyna', 'terminal', 'dysk', 'nowy'].includes(U.view) ? 'monitoring' : U.view === 'stack' ? 'docker' : U.view; // te ekrany otwiera się z Monitoringu
  const b = (v, ic, txt, extra = '') => `<button class="${mon === v && !U.more ? 'on' : ''}" data-act="view" data-v="${v}">${I(ic)}${txt}${extra}</button>`;
  return `<nav class="bnav" aria-label="Menu">${b('pulpit', 'grid', 'Pulpit', t.n ? `<span class="badge ${t.sec ? 'sec' : ''}">${t.n}</span>` : '')}${b('monitoring', 'pulse', 'Monitoring', t.reboot ? `<span class="badge sec" title="czeka na restart">${t.reboot}</span>` : '')}${b('docker', 'layers', 'Docker')}${b('pakiety', 'box', 'Pakiety')}
    <button class="${U.more || ['logi', 'ustawienia', 'o', 'narzedzia', 'siec', 'kopie'].includes(U.view) ? 'on' : ''}" data-act="more">${I('menu')}Więcej</button></nav>`;
}
function moreSheet() {
  const th = theme();
  const nav = (v, ic, txt) => `<button class="nav ${U.view === v ? 'on' : ''}" data-act="view" data-v="${v}">${I(ic)}<span class="txt">${txt}</span></button>`;
  return `<div class="more" data-act="more"><div>${nav('kopie', 'save', 'Kopie')}${nav('siec', 'gauge', 'Sieć')}${isView() ? '' : nav('narzedzia', 'tool', 'Narzędzia') + nav('logi', 'file', 'Logi')}${nav('ustawienia', 'cog', 'Ustawienia')}${nav('o', 'info', 'O programie')}
    <div class="seg"><button class="${th === 'jasny' ? 'on' : ''}" data-act="theme" data-v="jasny">${I('sun', 's')}Jasny</button><button class="${th === 'ciemny' ? 'on' : ''}" data-act="theme" data-v="ciemny">${I('moon', 's')}Ciemny</button></div><button class="nav minitheme" data-act="themeTog" title="${th === 'jasny' ? 'Przełącz na ciemny' : 'Przełącz na jasny'}" aria-label="Motyw">${I(th === 'jasny' ? 'moon' : 'sun')}</button>
    ${isWeb() ? `<button class="nav" data-act="logout">${I('out')}<span class="txt">Wyloguj</span></button>` : ''}
    <div class="foot"><img src="${IMG.ps}" alt=""><div><b>Baldur ${esc(S.version.replace(/\.0$/, ''))}</b>${isView() ? 'tylko podgląd' : isWeb() ? esc(S.selfHost) : 'zarządzanie serwerami'}</div></div></div></div>`;
}

function headerB() {
  const t = totals(), b = busy();
  const bt = (v, txt) => `<button class="btn ${U.view === v ? 'on' : ''}" data-act="view" data-v="${v}">${txt}</button>`;
  return `<header class="col" style="gap:6px"><div class="row"><div class="brand" style="padding:0 10px 0 0">${word()}</div><div class="grow"></div>
    ${logBtn()}${bt('pulpit', 'Pulpit')}<button class="btn" data-act="check" ${b ? 'disabled' : ''}>${I('sync')}Sprawdź</button>${bt('monitoring', 'Monitoring' + (t.reboot ? ` (${t.reboot})` : ''))}${bt('docker', 'Docker')}${bt('pakiety', 'Pakiety')}${bt('kopie', 'Kopie')}${bt('siec', 'Sieć')}${isView() ? '' : bt('narzedzia', 'Narzędzia') + bt('logi', 'Logi')}${bt('ustawienia', 'Ustawienia')}
    <button class="btn ico ${U.view === 'o' ? 'on' : ''}" data-act="view" data-v="o" aria-label="O programie" title="O programie">${I('info')}</button>
    <button class="btn ico" data-act="theme" data-v="${theme() === 'jasny' ? 'ciemny' : 'jasny'}" aria-label="Zmień motyw" title="Zmień motyw">${I(theme() === 'jasny' ? 'moon' : 'sun')}</button>
    ${isWeb() ? `<button class="btn ico" data-act="logout" aria-label="Wyloguj" title="Wyloguj">${I('out')}</button>` : ''}
    <button class="btn go" data-act="upgradeAll" ${b || !t.n ? 'disabled' : ''}>${I('up')}Aktualizuj wszystko</button></div>
    <div class="row" style="font-size:13px">${S.lastTime ? `<span class="pill ok">${I('check')}sprawdzone ${hhmm(S.lastTime)}</span><span class="mut">${mach(t.n)} do aktualizacji · ${pk(t.pk)} (${t.sec} bezp.)</span>` : '<span class="mut">jeszcze nie sprawdzano</span>'}${b ? ` <span class="pill acc">${spin}${esc(S.job.title.toLowerCase())}</span>` : ''}</div>
  </header>`;
}

function mainView(phone) {
  switch (U.view) {
    case 'pakiety': return viewPackages();
    case 'logi': return viewLogs();
    case 'narzedzia': return viewTools();
    case 'monitoring': return viewMonitor();
    case 'docker': return viewDocker();
    case 'stack': return viewStack();
    case 'maszyna': return viewGuest();
    case 'terminal': return viewTerminal();
    case 'dysk': return viewDisk();
    case 'nowy': return viewNowy();
    case 'siec': return viewSiec();
    case 'kopie': return viewKopie();
    case 'ustawienia': return viewSettings();
    case 'o': return viewAbout();
  }
  const lay = S.cfg.Layout || 'lista';
  const j = jobVisible();
  if (j && (U.jobFull || lay === 'zadanie') && (j.running || U.openJob || j.kind !== 'check' || lay === 'zadanie')) { U.jobShown = true; return viewJob(j); }
  if (phone) return noteBanner() + jobStrip() + viewPhone();
  if (lay === 'zadanie') return noteBanner() + viewC();
  if (lay === 'nabrzeze') return noteBanner() + jobStrip() + nabPulpit() + viewA();
  return noteBanner() + jobStrip() + (lay === 'karty' ? viewB() : viewA());
}

function noteBanner() {
  if (!S.self || !S.self.note || U.noteHidden) return certBanner();
  return certBanner() + `<div class="banner badb"><span>${esc(S.self.note)}</span><div class="grow"></div><button class="btn sm" data-act="hideNote">Zamknij</button></div>`;
}
// certyfikat kończy się niedługo – pasek na pulpicie
const certTxt = c => c.days < 0 ? `certyfikat ${c.name} wygasł · adresów: ${c.n}` : `certyfikat ${c.name} – zostało dni: ${c.days} · adresów: ${c.n}`;
function certBanner() {
  const cs = ((S.svc || {}).certs || []).filter(c => c.days <= S.svc.warnDays);
  return cs.length ? `<div class="banner ${cs.some(c => c.days < 0) ? 'badb' : 'warnb'}" data-key="certs"><div class="col" style="gap:2px">${cs.map(c => `<span>${esc(certTxt(c))}</span>`).join('')}</div><div class="grow"></div><button class="btn sm" data-act="view" data-v="monitoring">Szczegóły</button></div>` : '';
}
// sekcja Monitoringu: adresy usług; te, które nie odpowiadają – pierwsze
const svcOpen = () => store.get('baldur-adresy') === '1'; // domyślnie zwinięte
function svcCard() {
  const v = S.svc || {}, l = (v.list || []).slice().sort((a, b) => (a.at && !a.ok ? 0 : 1) - (b.at && !b.ok ? 0 : 1));
  if (!l.length) return '';
  const down = l.filter(s => s.at && !s.ok).length, op = svcOpen();
  return `<section class="card col" style="gap:10px" data-key="svc"><div class="row"><button class="linkbtn svcf" data-act="svcFold" aria-expanded="${op}">${I(op ? 'down' : 'chevr', 's')}<span class="lab">Adresy usług</span> <span class="mut" data-nt>${l.length}</span></button>
      ${v.at ? `<span class="pill ${down ? 'bad' : 'ok'}">${down ? `nie odpowiada: ${down}` : 'odpowiadają wszystkie'}</span><span class="mut" style="font-size:12.5px">sprawdzone ${hhmm(v.at)}</span>` : ''}${op ? `<div class="grow"></div>
      <button class="btn sm start" data-act="svcCheck" ${v.busy ? 'disabled' : ''}>${v.busy ? spin : I('play', 's')}Sprawdź adresy</button>` : ''}</div>
    ${!op ? '' : `<div class="chips">${l.map(s => { const hid = /^#/.test(s.url), tag = hid ? 'span' : 'a'; return `<${tag} class="svc ${!s.at ? '' : s.ok ? 'ok' : 'down'}" ${hid ? '' : `href="${esc(s.url)}" target="_blank" rel="noopener noreferrer"`} data-key="${esc(s.url)}" title="${esc(s.machine ? s.machine + (h => h ? ' · ' + h : '')(s.key ? appHit(((U.apps || {})[svcTarget(s.key)] || {}).info, s.port) : '') : 'bez przypisanej maszyny')}"><i></i>${hid ? `<b><span>usługa</span> <span data-nt>${esc(s.name)}</span></b>` : `<b data-nt>${esc(s.name)}</b>`}<span class="mut">${!s.at ? '' : s.ok ? s.ms + ' ms' : esc(s.err || '')}</span></${tag}>`; }).join('')}</div>`}
    ${op && (v.certs || []).length ? `<div class="mut" style="font-size:12.5px">${v.certs.map(c => `<div class="${c.days < 0 ? 'bad' : c.days <= v.warnDays ? 'sec' : ''}">${c.days <= v.warnDays ? esc(certTxt(c)) : `certyfikat ${esc(c.name)} ważny do ${new Date(c.end * 1000).toLocaleDateString('pl-PL')} · adresów: ${c.n}`}</div>`).join('')}</div>` : ''}</section>`;
}
function jobStrip() {
  return ''; // zakończone zadanie zostaje w okienku na dole, aż się je zamknie
  const j = S.job;
  if (!j || j.running || j.id === U.hideJob || j.kind === 'check' || j.kind === 'key' || j.kind === 'prepare') return '';
  return `<div class="banner ${j.ok ? 'okb' : 'badb'}"><span>${esc(j.title)}: ${esc(j.result)}</span><div class="grow"></div>
    <button class="btn sm" data-act="openJob">Szczegóły</button><button class="btn sm" data-act="hideJob">Zamknij</button></div>`;
}
function checkBanner() {
  if (S.lastTime) return '';
  return `<div class="banner info"><span>Jeszcze nie sprawdzano aktualizacji. Sprawdzenie niczego nie zmienia na serwerach.</span><div class="grow"></div>
    <button class="btn go" data-act="check" ${busy() ? 'disabled' : ''}>Sprawdź teraz</button></div>`;
}
function headPills() {
  const st = (S.status || []), bad = st.filter(s => s.err).length;
  return `${S.lastTime ? `<span class="pill ok">${I('check')}sprawdzone ${hhmm(S.lastTime)}</span>` : ''}
    ${S.cfg.SchedOn === '1' ? `<span class="pill ghost" title="codzienne sprawdzenie (czas serwera ${esc(S.serverTZ || '')})">${I('rot')}codziennie ${esc(S.cfg.SchedAt)}</span>` : ''}
    ${S.win && S.win.running ? `<span class="pill acc">${spin}okno serwisowe trwa</span>` : S.win && S.win.cfg.on ? `<button class="pill ghost" data-act="winOpen" title="Ustawienia i ostatni raport okna serwisowego">${I('tool')}<span>okno serwisowe:</span> ${(x => x.length ? whenHTML(x[0] / 1000) : schedHTML(S.win.cfg.schedule))(schedNext(schedParse(S.win.cfg.schedule), 1))}</button>` : ''}
    ${S.refreshing ? `<span class="pill ghost">${spin}odświeżam stan</span>` : st.length ? (bad ? `<span class="pill bad">${I('x')}${bad} bez połączenia</span>` : `<span class="pill acc">● wszystkie maszyny odpowiadają</span>`) : ''}`;
}
// kafelek podsumowania; niezerowy prowadzi tam, gdzie widać szczegóły
const TILETIP = { pakiety: 'Pokaż pakiety', bezp: 'Pokaż poprawki bezpieczeństwa', restarty: 'Przejdź do restartów' };
const tileTag = (to, n, cls, body) => n > 0 ? `<button class="card tile ${cls}" data-act="tile" data-v="${to}" title="${TILETIP[to]}">${body}</button>` : `<div class="card tile ${cls}">${body}</div>`;
function tiles(t) {
  return `<section class="tiles" aria-label="Podsumowanie">
    <div class="card tile"><div class="ti">${I('up')}</div><div><div class="lab">Do aktualizacji</div><div class="v">${t.n} <small>z ${t.all}</small></div></div></div>
    ${tileTag('pakiety', t.pk, 'plain', `<div class="ti">${I('box')}</div><div><div class="lab">Pakiety</div><div class="v">${t.pk}</div></div>`)}
    ${tileTag('bezp', t.sec, t.sec ? 'warn' : 'plain', `<div class="ti">${I('shield')}</div><div><div class="lab ${t.sec ? 'sec' : ''}">Bezpieczeństwa</div><div class="v ${t.sec ? 'sec' : ''}">${t.sec}</div></div>`)}
    ${tileTag('restarty', t.reboot, t.reboot ? 'rb' : 'plain', `<div class="ti">${I('rot')}</div><div><div class="lab">Restart</div><div class="v ${t.reboot ? 'sec' : ''}">${t.reboot}</div></div>`)}
  </section>`;
}

// ---------------------------------------------------------------- A · lista maszyn
// szczegóły maszyny po kliknięciu wiersza na Pulpicie
const imgNew = m => (((S.imgs || {}).by || {})[m.key] || []).filter(x => x.state === 'new');
function imgLines(m) {
  const l = ((S.imgs || {}).by || {})[m.key] || [], n = imgNew(m), er = l.filter(x => x.state === 'err');
  if (!l.length) return '';
  return `<div class="lab" style="margin-top:6px"><span>Obrazy Dockera</span></div>${n.length ? n.map(x => `<div style="font-size:12.5px" data-nt><b>${esc(x.name)}</b> <span class="mono mut">${esc(x.image)}</span></div>`).join('') + dockBtn(m.key) : er.length < l.length ? `<span class="pill ok" style="align-self:flex-start">${I('check')}<span>aktualne</span></span>` : ''}${er.length ? `<div class="mut" style="font-size:12.5px;white-space:normal" title="${esc(er.map(x => x.image + ': ' + x.err).join('\n'))}"><span>nie udało się sprawdzić:</span> <span data-nt>${esc(er.map(x => x.name).join(', '))}</span></div>` : ''}`;
}
// kontenery Dockera i usługi systemd: czytane dopiero po rozwinięciu maszyny, potem najwyżej co minutę
function appsLoad(t) {
  const all = U.apps = U.apps || {}, a = all[t] = all[t] || {};
  if (a.busy || a.at && Date.now() - a.at < 60000) return;
  a.busy = true; if (!a.info) setTimeout(render, 0);
  call('apps', { target: t }).then(r => { a.info = r; a.err = ''; }).catch(e => { a.err = e.message || String(e); }).finally(() => { a.busy = false; a.at = Date.now(); if (!a.err) dkSeen(t, a.info); render(); });
}
function dockCtl(t, name, act) {
  const k = t + '|' + name, b = U.dkBusy = U.dkBusy || {}; if (b[k]) return;
  b[k] = act; render();
  rawCall('dockCtl', { target: t, name, act }).then(r => { const a = (U.apps = U.apps || {})[t] = U.apps[t] || {}; a.info = r; a.err = ''; a.at = Date.now(); toast(`${name}: ${T(act === 'rm' ? 'usunięty' : act === 'stop' ? 'zatrzymany' : 'działa')} ✓`, true); })
    .catch(e => { toast(`${name}: ${T(e.message || String(e))}`); const a = (U.apps || {})[t]; if (a) { a.at = 0; appsLoad(t); } }).finally(() => { delete b[k]; render(); });
}
const svcOf = key => ((S.svc || {}).list || []).filter(s => s.key && s.key === key && !/^#/.test(s.url));
const appHit = (info, port) => { if (!info || !port) return ''; const x = info.cts.find(c => (c.ports || []).includes(port)) || info.units.find(u => (u.ports || []).includes(port)); return x ? x.name : ''; };
const svcTarget = key => { const [k, t, id] = String(key).split('|'); return k === 'CT' ? 'ct:' + id : 'host:' + t; };
const svcLink = s => `<a class="aplink ${!s.at ? '' : s.ok ? 'ok' : 'down'}" href="${esc(s.url)}" target="_blank" rel="noopener noreferrer" title="${esc(s.url)}"><span data-nt>${esc(s.name)}</span>${s.at ? `<span class="mut">${s.ok ? s.ms + ' ms' : 'nie odpowiada'}</span>` : ''}</a>`;
// stan kontenera; działający bez uwag nie ma opisu
const dkState = c => c.state === 'running' ? (c.health === 'unhealthy' ? '<span class="bad">działa, ale zgłasza błąd</span>' : c.health === 'starting' ? '<span class="mut">startuje</span>' : '') : `<span class="bad">${c.state === 'paused' ? 'wstrzymany' : c.state === 'restarting' ? 'restartuje się w kółko' : c.state === 'created' ? 'nieuruchomiony' : `stoi ${c.since ? dur(Math.max(0, Math.floor(Date.now() / 1000) - c.since)) : ''}`}</span>${c.code ? `<span class="mut">kod ${c.code}</span>` : ''}`;
function appCols(t, key) {
  setTimeout(() => appsLoad(t), 0);
  const a = (U.apps || {})[t] || {}, i = a.info, wait = a.err ? `<span class="mut" style="font-size:12.5px;white-space:normal">${esc(a.err)}</span>` : `<span class="mut">${spin}</span>`;
  if (!i) return { dock: '', svc: `<div class="lab">Usługi</div>${wait}`, sb: wait, sn: '' };
  const sv = svcOf(key), used = new Set(), links = x => { const p = x.ports || [], l = sv.filter(s => s.port && p.includes(s.port) && !used.has(s.url)); l.forEach(s => used.add(s.url)); return l.map(svcLink).join(''); };
  const ports = x => (x.ports || []).length ? `<span class="mono mut" data-nt>${x.ports.map(p => ':' + p).join(' ')}</span>` : '';
  const nw = new Set(imgUp(key).map(x => x.name));
  // kontener Dockera: stojący ma „Uruchom”, działający restart i stop
  const ctl = c => { if (isView()) return ''; const at = `data-t="${esc(t)}" data-n="${esc(c.name)}"`, bz = (U.dkBusy || {})[t + '|' + c.name], on = c.state === 'running' || c.state === 'restarting', ib = (a, cls, ic, l) => `<button class="btn sm ico ${cls}" data-act="dockCtl" data-v="${a}" ${at} title="${l}" aria-label="${l}">${I(ic, 's')}</button>`;
    return `<span class="apc apb"><button class="btn sm clb" data-act="clogOpen" ${at} title="Logi" aria-label="Logi">${I('file', 's')}<span class="dlab">Logi</span></button>${bz ? `<span class="btn sm ico" aria-label="trwa">${spin}</span>` : on ? ib('restart', 'bviol', 'rot', 'Restart') + ib('stop', 'bpurp', 'stop', 'Zatrzymaj') : `<button class="btn sm start" data-act="dockCtl" data-v="start" ${at}>${I('play', 's')}Uruchom</button>${ib('rm', 'danger', 'trash', 'Usuń')}`}</span>`; };
  const line = (k, ok, name, tip, st, x) => `<div class="aprow" data-key="${k}${esc(name)}"><span class="apc apn"><i class="${ok ? 'ok' : 'bad'}"></i><b data-nt ${tip ? `title="${esc(tip)}"` : ''}>${esc(name)}</b></span><span class="apc">${st}</span><span class="apc">${ports(x)}</span><span class="apc">${links(x)}</span>${k === 'c' ? ctl(x) : ''}</div>`;
  const db = i.docker === 'err' ? '<span class="mut" style="font-size:12.5px;white-space:normal">Docker nie odpowiada temu użytkownikowi.</span>' : i.cts.length ? i.cts.map(c => line('c', c.state === 'running' && c.health !== 'unhealthy', c.name, '', dkState(c) + (nw.has(c.name) ? '<span class="pill sec">nowszy obraz</span>' : ''), c)).join('') + dockBtn(key) : '<span class="mut" style="font-size:12.5px">brak kontenerów</span>';
  const unit = u => line('u', !u.failed, u.name, u.desc, u.failed ? '<span class="bad">nie działa</span>' : '', u);
  const own = i.units.filter(u => !u.sys), sys = i.units.filter(u => u.sys), op = (U.sysOpen || {})[t], sf = sys.filter(u => u.failed).length;
  const two = l => { const h = l.map(unit).join(''); return l.length > 9 ? `<div class="ap2">${h}</div>` : h; }, ownH = two(own), sysH = two(sys), rest = sv.filter(s => !used.has(s.url));
  const sb = `${ownH || '<span class="mut" style="font-size:12.5px">żadnych poza systemowymi</span>'}
    ${sys.length ? `<button class="linkbtn apsys" data-act="sysOpen" data-t="${esc(t)}" aria-expanded="${!!op}">${I(op ? 'down' : 'chevr', 's')}<span>Systemowe (${sys.length})</span>${sf ? ` <span class="pill bad" title="nie działa" data-nt>${sf}</span>` : ''}</button>${op ? sysH : ''}` : ''}
    ${rest.length ? `<div class="aprow aprest" data-key="rest"><span class="mut">inne adresy</span>${rest.map(svcLink).join('')}</div>` : ''}`;
  return { dock: i.docker ? `<div class="lab"><span>Docker</span>${i.cts.length ? ` · ${i.cts.length}` : ''}</div>${db}` : '', svc: `<div class="lab"><span>Usługi</span>${own.length ? ` · ${own.length}` : ''}</div>${sb}`,
    db: i.docker ? db : '', dn: i.cts.length, dbad: i.cts.some(c => c.state !== 'running' || c.health === 'unhealthy'), sb, sn: own.length, sbad: own.some(u => u.failed) };
}
// ---------------------------------------------------------------- Docker: kontenery ze wszystkich maszyn, w stackach
const dkS = () => U.dk = U.dk || { q: '', f: 'all', open: '' };
const dkMachines = () => machines().filter(m => (m.kind === 'CT' || m.kind === 'HOST') && !isOff(m)).map(m => ({ m, t: svcTarget(m.key) }));
// Po trzy maszyny naraz. Na ekranie Docker co minutę, poza nim w tle: po otwarciu strony i co 5 minut, żeby lista czekała gotowa.
// Maszyny bez Dockera tło pomija przez dobę; sam ekran pyta je raz na otwarcie strony.
const dkNone = () => { try { return JSON.parse(store.get('baldur-dk-brak') || '{}'); } catch { return {}; } };
function dkLoad() {
  const here = U.view === 'docker', none = here ? {} : dkNone(), now = Date.now();
  if (document.hidden || !here && busy()) return;
  const l = dkMachines(), st = t => (U.apps || {})[t] || {};
  let n = l.filter(x => st(x.t).busy).length;
  for (const x of l) { const a = st(x.t); if (n < 3 && !a.busy && (!a.at ? !(now - none[x.t] < 864e5) : (a.err || a.info && a.info.docker) && now - a.at > (here ? 60000 : 300000))) { n++; appsLoad(x.t); } }
}
function dkSeen(t, r) { const o = dkNone(); if (!r.docker || o[t]) { if (r.docker) delete o[t]; else o[t] = Date.now(); store.set('baldur-dk-brak', JSON.stringify(o)); } setTimeout(dkLoad, 50); }
setInterval(dkLoad, 15000); setTimeout(dkLoad, 4000);
const DKWHY = { portainer: 'z Portainera', missing: 'pliku compose nie ma na maszynie', many: 'kilka plików compose: bez edycji', include: 'plik dołącza inne pliki: bez edycji' };
function dkData() {
  return dkMachines().map(({ m, t }) => {
    const a = (U.apps || {})[t] || {}, i = a.info, nw = new Set(imgUp(m.key).map(x => x.name)), by = new Map();
    for (const c of (i && i.cts) || []) { const k = c.proj || ''; if (!by.has(k)) by.set(k, []); by.get(k).push(Object.assign({ nw: nw.has(c.name), bad: c.state !== 'running' || c.health === 'unhealthy' }, c)); }
    const stacks = [...by].map(([name, cts]) => ({ name, cts: cts.sort((x, y) => byName(x.name, y.name)), s: ((i && i.stacks) || []).find(s => s.name === name) || {} })).sort((x, y) => !x.name - !y.name || byName(x.name, y.name));
    return { m, t, a, i, stacks, n: ((i && i.cts) || []).length };
  });
}
function stackCtl(t, name, act) {
  const k = t + '|@' + name, b = U.dkBusy = U.dkBusy || {}; if (b[k]) return;
  b[k] = act; render();
  rawCall('stackCtl', { target: t, name, act }).then(r => { const a = (U.apps = U.apps || {})[t] = U.apps[t] || {}; a.info = r; a.err = ''; a.at = Date.now(); toast(`${name}: ${T(act === 'rm' ? 'usunięty' : act === 'stop' ? 'zatrzymany' : 'działa')} ✓`, true); })
    .catch(e => { toast(`${name}: ${T(e.message || String(e))}`); const a = (U.apps || {})[t]; if (a) { a.at = 0; appsLoad(t); } }).finally(() => { delete b[k]; render(); });
}
function viewDocker() {
  setTimeout(dkLoad, 0);
  const d = dkS(), all = dkData(), q = d.q.trim().toLowerCase(), cts = all.flatMap(x => x.stacks.flatMap(s => s.cts)), bad = cts.filter(c => c.bad).length, nw = cts.filter(c => c.nw).length;
  const wait = all.filter(x => !x.a.at).length, has = all.filter(x => x.i && x.i.docker || x.a.err), up = isView() ? 0 : dkMachines().reduce((n, x) => n + imgUp(x.m.key).filter(y => y.up).length, 0);
  if (d.f === 'bad' && !bad || d.f === 'new' && !nw) d.f = 'all';
  const hit = (x, s, c) => (!q || [x.m.name, s.name, c.name, c.image || ''].join(' ').toLowerCase().includes(q)) && (d.f === 'all' || (d.f === 'bad' ? c.bad : c.nw));
  const row = (x, c) => {
    const at = `data-t="${esc(x.t)}" data-n="${esc(c.name)}"`, k = x.t + '|' + c.name, bz = (U.dkBusy || {})[k], on = c.state === 'running' || c.state === 'restarting', links = svcOf(x.m.key).filter(s => s.port && (c.ports || []).includes(s.port));
    const b = (a, cls, ic, l) => `<button class="btn sm ico ${cls}" data-act="dockCtl" data-v="${a}" ${at} title="${l}" aria-label="${l}">${I(ic, 's')}<span class="dkl">${l}</span></button>`;
    return `<div class="dkc ${d.open === k ? 'open' : ''}" data-key="c${esc(c.name)}" data-act="dkRow" data-k="${esc(k)}"><span class="dkcn"><i class="${c.bad ? 'bad' : ''}"></i><b data-nt>${esc(c.name)}</b></span><span class="dkst">${dkState(c) || '<span class="mut">działa</span>'}</span><span class="dkim">${c.image ? `<span class="mono mut" data-nt title="${esc(c.image)}">${esc(c.image.replace(/^(docker\.io|ghcr\.io|lscr\.io|quay\.io)\//, ''))}</span>` : ''}${c.nw ? '<span class="pill sec">nowszy obraz</span>' : ''}</span><span class="dkpo"><span class="mono" data-nt>${(c.ports || []).map(p => ':' + p).join(' ')}</span>${links.map(svcLink).join('')}</span>
      ${isView() ? '<span></span>' : `<span class="dkb2">${c.proj || /-stary$/.test(c.name) ? '' : `<button class="btn sm" data-act="stOpen" ${at} data-m="${esc(x.m.name)}" data-k="${esc(x.m.key)}" data-v="ct">Przejmij…</button>`}<button class="btn sm" data-act="clogOpen" ${at}>Logi</button>${bz ? `<span class="btn sm ico" aria-label="trwa">${spin}</span>` : on ? b('restart', 'viol', 'rot', 'Restart') + b('stop', 'purp', 'stop', 'Zatrzymaj') : `<button class="btn sm start" data-act="dockCtl" data-v="start" ${at}>Uruchom</button>${b('rm', 'danger', 'trash', 'Usuń')}`}</span>`}</div>`; };
  const stack = (x, s) => {
    const at = `data-t="${esc(x.t)}" data-n="${esc(s.name)}"`, bz = (U.dkBusy || {})[x.t + '|@' + s.name], on = s.cts.some(c => c.state === 'running' || c.state === 'restarting');
    return `<div class="dks1" data-key="s${esc(s.name)}"><div class="dkh2"><b ${s.name ? 'data-nt' : ''}>${esc(s.name || 'bez pliku compose')}</b>${s.s.dir && !s.s.why ? `<span class="mono mut" data-nt>${esc(s.s.dir)}</span>` : s.s.why ? `<span class="mut">${DKWHY[s.s.why] || ''}</span>` : ''}<div class="grow"></div>
      ${isView() || !s.name ? '' : `<span class="dkb1">${s.s.why && s.s.why !== 'portainer' ? '' : `<button class="btn sm" data-act="stOpen" ${at} data-m="${esc(x.m.name)}" data-k="${esc(x.m.key)}" ${s.s.why ? 'data-v="stack"' : ''}>${s.s.why ? 'Przejmij…' : 'Edytuj'}</button>`}${bz ? `<span class="btn sm">${spin}</span>` : on ? `<button class="btn sm viol" data-act="stackCtl" data-v="restart" ${at}>Restart</button><button class="btn sm purp" data-act="stackCtl" data-v="stop" ${at}>Zatrzymaj</button>` : `<button class="btn sm start" data-act="stackCtl" data-v="start" ${at}>Uruchom</button><button class="btn sm danger" data-act="stackCtl" data-v="rm" data-dir="${esc(s.s.why ? '' : s.s.dir || '')}" ${at}>Usuń…</button>`}</span>`}</div>
      ${s.vis.map(c => row(x, c)).join('')}</div>`; };
  const body = has.map(x => {
    const st = x.stacks.map(s => Object.assign(s, { vis: s.cts.filter(c => hit(x, s, c)) })).filter(s => s.vis.length);
    if (!st.length && (q || d.f !== 'all')) return '';
    const op = !!q || d.f !== 'all' || store.get('baldur-dk-' + x.m.key) !== '0', cb = x.stacks.flatMap(s => s.cts), nb = cb.filter(c => c.bad).length, nn = cb.filter(c => c.nw).length;
    return `<section class="card dkm1 ${op ? '' : 'min'}" data-key="m${esc(x.m.key)}"><button class="dkfold" data-act="dkFold" data-k="${esc(x.m.key)}" aria-expanded="${op}">${I(op ? 'down' : 'chevr', 's')}${kindPill(x.m)}<b style="font-size:15px" data-nt>${esc(x.m.name)}</b><span class="mut" style="font-size:13px">${x.a.err && !x.i ? esc(x.a.err) : x.i.docker === 'err' ? 'Docker nie odpowiada temu użytkownikowi.' : x.n ? `${x.n} ${plural(x.n, 'kontener', 'kontenery', 'kontenerów')}` : 'Docker działa, nie ma jeszcze kontenerów'}</span>${op ? '' : (nb ? `<span class="pill bad">nie działa: ${nb}</span>` : '') + (nn ? `<span class="pill sec">nowszy obraz: ${nn}</span>` : '')}</button>${op ? st.map(s => stack(x, s)).join('') : ''}</section>`;
  }).join('');
  const fb = (v, t) => `<button class="${d.f === v ? 'on' : ''}" data-act="dkF" data-v="${v}">${t}</button>`;
  return `<div class="top"><h1>Docker</h1><span class="mut" style="font-size:13px">${wait ? spin + ' ' : ''}${cts.length ? `${mach(has.filter(x => x.n).length)}, ${cts.length} ${plural(cts.length, 'kontener', 'kontenery', 'kontenerów')}` : ''}</span><div class="grow"></div>
      <input class="inp dkq" type="search" data-act="dkQ" value="${esc(d.q)}" placeholder="Szukaj" aria-label="Szukaj kontenera, stacka albo obrazu">
      ${bad || nw ? `<div class="seg" style="margin:0" role="group" aria-label="Filtr">${fb('all', 'Wszystkie')}${bad ? fb('bad', `Nie działa (${bad})`) : ''}${nw ? fb('new', `Nowszy obraz (${nw})`) : ''}</div>` : ''}
      ${up ? `<button class="btn start" data-act="dkAll" ${busy() ? 'disabled' : ''}>Zaktualizuj obrazy (${up})…</button>` : ''}</div>
    ${body || (wait ? `<div class="card empty">${spin} szukam Dockera na maszynach…</div>` : `<div class="card empty">${q || d.f !== 'all' ? 'Nic nie pasuje do szukania.' : machines().length ? 'Na żadnej działającej maszynie nie ma Dockera.' : 'Najpierw sprawdź aktualizacje, żeby Baldur poznał maszyny.'}</div>`)}`;
}
// obrazy ze wszystkich maszyn w jednym oknie; bazy, Immich i Valhalla jak zwykle odznaczone
function dkAllOpen() {
  const sel = {}; for (const { m } of dkMachines()) { const l = imgUp(m.key).filter(x => x.up); if (l.length) sel[m.key] = new Set(l.filter(x => !x.keep).map(x => x.name)); }
  U.modal = { type: 'dkall', sel, safe: true }; render();
}
function dkAllModal(m) {
  const l = dkMachines().map(x => ({ m: x.m, c: imgUp(x.m.key).filter(y => y.up) })).filter(x => x.c.length), n = Object.values(m.sel).reduce((a, s) => a + s.size, 0);
  return `<div class="modal-bg" data-key="dkall"><section class="modal optwin" role="dialog" aria-modal="true" aria-label="Aktualizacja obrazów" style="width:min(660px,100%)"><div class="row owhead"><h2>Aktualizacja obrazów</h2><span data-hint="here">Baldur pobiera nowe obrazy, podmienia kontenery i sprawdza, czy wstały. Reszta usług z tego samego pliku compose działa dalej. Udaną aktualizację kończy usunięcie starego obrazu.</span><div class="grow"></div><button class="btn sm ico" data-act="close" aria-label="Zamknij" title="Zamknij">${I('x', 's')}</button></div>
    <div class="owbody col" style="gap:0">${l.map(x => `<div class="row" style="padding:8px 0 2px" data-key="${esc(x.m.key)}">${kindPill(x.m)}<b data-nt>${esc(x.m.name)}</b></div>${x.c.map(c => `<label class="dkrow" data-key="${esc(x.m.key + c.name)}"><input type="checkbox" data-act="dkAllSel" data-k="${esc(x.m.key)}" data-v="${esc(c.name)}" ${(m.sel[x.m.key] || new Set()).has(c.name) ? 'checked' : ''}><b data-nt>${esc(c.name)}</b><span class="mono mut" data-nt>${esc(c.image)}</span></label>`).join('')}`).join('')}
      ${l.some(x => x.c.some(c => c.keep)) ? '<div class="mut" style="font-size:12.5px;padding-top:8px;white-space:normal">Bazy danych, Immich i Valhalla nie są zaznaczone: nowa wersja może wymagać ręcznych kroków. Zajrzyj najpierw do opisu wydania.</div>' : ''}</div>
    <div class="row owfoot">${l.some(x => x.m.kind === 'CT') ? `<label class="switch"><input type="checkbox" data-act="dkSafe" ${m.safe ? 'checked' : ''}> <span>najpierw migawka</span></label><span data-hint="here">Gdy magazyn nie umie migawek, Baldur zrobi zamiast niej kopię zapasową.</span>` : ''}<div class="grow"></div><button class="btn" data-act="close">Anuluj</button><button class="btn start" data-act="dkAllGo" ${n ? '' : 'disabled'}>${I('up')}<span>Zaktualizuj (${n})</span></button></div></section></div>`;
}
// ---------------------------------------------------------------- edycja stacka: pliki, podgląd zmian, wynik
const stNl = s => s.replace(/\r\n/g, '\n');
const stDirty = () => { const s = U.st; return !!(s && s.f && s.step !== 'run' && (s.text !== stNl(s.f.text) || s.hasEnv !== s.f.hasEnv || s.env !== stNl(s.f.env))); };
const stSend = (s, x) => ({ stack: Object.assign({ target: s.t, proj: s.proj, adopt: s.adopt, old: s.adopt === 'ct' ? s.old : '', text: /\r\n/.test(s.f.text) ? s.text.replace(/\n/g, '\r\n') : s.text, sum: s.f.sum, hasEnv: s.hasEnv, env: /\r\n/.test(s.f.env) ? s.env.replace(/\n/g, '\r\n') : s.env, envSum: s.f.envSum || '' }, x) });
// wspólna obsługa: świeże hasło, a po nim to samo jeszcze raz
function stCall(method, args, again) {
  return rawCall(method, args).catch(e => { if (e.message === 'potwierdź hasło') { askPw(U.st.t, again, true); return null; } throw e; });
}
function stOpen(t, proj, name, key, adopt) { // adopt: 'stack' (z Portainera) albo 'ct' (kontener bez compose); old to jego dzisiejsza nazwa
  setBack(); const s = U.st = { t, proj, name, key, adopt: adopt || '', old: proj, step: 'edit', tab: adopt && isPhone() ? 'v' : 'c', show: false, text: '', env: '', hasEnv: false, safe: true, rm: false };
  U.view = 'stack'; render(); stRead(s);
}
function stRead(s, keep) {
  s.busy = 'read'; s.err = ''; render();
  return stCall('stackRead', { target: s.t, name: s.adopt ? s.old : s.proj, adopt: s.adopt }, () => stRead(s, keep)).then(f => { if (!f) return; s.f = f; if (s.adopt && !keep) s.proj = f.name; if (!keep) { s.text = stNl(f.text); s.env = stNl(f.env); s.hasEnv = f.hasEnv; } s.rev = (s.rev || 0) + 1; }).catch(e => { s.err = e.message || String(e); }).finally(() => { s.busy = ''; render(); });
}
function stCheck(go) {
  const s = U.st; if (!s || s.busy) return;
  s.busy = go ? 'diff' : 'check'; s.err = ''; s.plan = null; render();
  stCall('stackCheck', stSend(s), () => stCheck(go)).then(p => { if (!p) return; s.plan = p; if (p.err) s.err = p.err; else if (go) { s.step = 'diff'; s.show = false; s.safe = p.snap === 'yes'; s.rm = false; const m = document.querySelector('.main'); if (m) m.scrollTop = 0; } })
    .catch(e => { s.err = e.message || String(e); }).finally(() => { s.busy = ''; render(); });
}
// brak docker compose: instalacja z tego miejsca, a po niej od razu ponowne sprawdzenie
function stCompose() {
  const s = U.st, from = S.job ? S.job.id : 0; if (!s || s.inst) return;
  s.inst = true; render();
  call('composeInstall', { target: s.t }).then(() => {
    U.dockMin = false; const till = Date.now() + 900000;
    const tick = () => { if (Date.now() > till) { s.inst = false; return render(); } const j = S.job; if (!j || j.id === from || j.running) return setTimeout(tick, 700); s.inst = false; if (j.queue && j.queue.some(q => q.state === 'err')) return render(); s.err = ''; if (U.st === s && U.view === 'stack') stCheck(false); };
    tick();
  }).catch(e => { s.inst = false; toast(e.message || String(e)); render(); });
}
function stRun(s, method, args, again) {
  s.busy = 'go'; s.err = ''; s.prev = S.job ? S.job.id : 0; render();
  stCall(method, args, again).then(r => { if (r === null && U.modal && U.modal.type === 'elevate') return; U.modal = null; s.step = 'run'; s.tail = null; s.back = method === 'stackRestore'; if (method !== 'stackRename') s.ren = ''; U.dockMin = true; }).catch(e => { s.err = e.message || String(e); U.modal = null; }).finally(() => { s.busy = ''; render(); });
}
function stRename(name) {
  const s = U.st; if (!s || s.busy) return;
  if (name === s.proj) { U.modal = null; return render(); }
  if (!/^[a-z0-9][a-z0-9_-]*$/.test(name)) { U.modal.err = 'nazwa stacka: małe litery, cyfry, myślnik i podkreślenie'; return render(); }
  s.ren = name; stRun(s, 'stackRename', { stack: { target: s.t, proj: s.proj, new: name } }, () => stRename(name));
}
function stApply() { const s = U.st; if (!s || s.busy) return; stRun(s, 'stackApply', stSend(s, { safe: s.safe, rm: s.rm ? s.plan.cts.filter(c => c.what === 'gone').map(c => c.svc) : [] }), stApply); }
// bez numeru: wersja sprzed ostatniej zmiany
async function stRestore(id) {
  const s = U.st; if (!s || s.busy) return;
  if (!id) { try { s.busy = 'go'; render(); const f = await stCall('stackRead', { target: s.t, name: s.proj }, () => stRestore('')); s.busy = ''; if (!f) return render(); if (!f.vers.length) { s.err = T('nie ma poprzedniej wersji'); return render(); } id = f.vers[0].id; } catch (e) { s.busy = ''; s.err = e.message || String(e); return render(); } }
  stRun(s, 'stackRestore', { stack: { target: s.t, proj: s.proj, ver: id } }, () => stRestore(id));
}
function stFix() { const s = U.st, j = stJob(s), q = j && j.queue[0], moved = s.adopt && q && q.failed; s.step = 'edit'; s.plan = null; if (moved) s.adopt = ''; stRead(s, !moved); } // moja treść zostaje, sumy plików są świeże
const stJob = s => { const j = S.job; return j && j.kind === 'stack' && j.id !== s.prev ? j : null; };
const verTxt = id => { const m = /^(\d{4})(\d\d)(\d\d)(\d\d)(\d\d)/.exec(id); return m ? `${m[3]}.${m[2]}.${m[1]}, ${m[4]}:${m[5]}` : id; };
function stVerModal(m) {
  return `<div class="modal-bg"><section class="modal" role="dialog" aria-modal="true" aria-label="Przywróć wersję" style="max-width:480px"><h2><span>Przywrócić wersję</span> <span data-nt>${verTxt(m.id)}</span>?</h2>
    <div style="font-size:13.5px">${stDirty() ? 'Niezapisane zmiany w edytorze przepadną. ' : ''}Wrócą pliki i obrazy tego stacka. Danych w wolumenach to nie cofa. Obecna wersja zostanie na liście.</div>${m.kept ? '' : '<div class="mut" style="font-size:12.5px">Obrazów z tej wersji nie ma już na dysku, więc Baldur pobierze je ponownie.</div>'}
    <div class="row" style="justify-content:flex-end"><button class="btn" data-act="close">Anuluj</button><button class="btn viol" data-act="stVerOk" ${busy() || U.st.busy ? 'disabled' : ''}>${I('rot')}Przywróć</button></div></section></div>`;
}
// różnice linia po linii (najdłuższy wspólny podciąg); przy bardzo długich plikach tylko środek, który się różni
function stLines(a, b) {
  const A = a.replace(/\n$/, '').split('\n'), B = b.replace(/\n$/, '').split('\n'), out = [];
  let p = 0, q = 0; while (p < A.length && p < B.length && A[p] === B[p]) p++;
  while (q < A.length - p && q < B.length - p && A[A.length - 1 - q] === B[B.length - 1 - q]) q++;
  for (let i = 0; i < p; i++) out.push([' ', A[i], i, i]);
  const x = A.slice(p, A.length - q), y = B.slice(p, B.length - q), n = x.length, m = y.length;
  if (n * m > 4e6) { x.forEach((l, i) => out.push(['-', l, p + i, -1])); y.forEach((l, i) => out.push(['+', l, -1, p + i])); }
  else {
    const L = Array.from({ length: n + 1 }, () => new Uint16Array(m + 1));
    for (let i = n - 1; i >= 0; i--) for (let k = m - 1; k >= 0; k--) L[i][k] = x[i] === y[k] ? L[i + 1][k + 1] + 1 : Math.max(L[i + 1][k], L[i][k + 1]);
    let i = 0, k = 0;
    while (i < n || k < m) if (i < n && k < m && x[i] === y[k]) out.push([' ', x[i], p + i++, p + k++]); else if (i < n && (k >= m || L[i + 1][k] >= L[i][k + 1])) out.push(['-', x[i], p + i++, -1]); else out.push(['+', y[k], -1, p + k++]);
  }
  for (let i = q; i > 0; i--) out.push([' ', A[A.length - i], A.length - i, B.length - i]);
  return out;
}
const DOTS = '••••••';
const maskEnv = s => s.split('\n').map(l => /^\s*(#|$)/.test(l) ? l : l.replace(/^([^=]*=).+$/, '$1' + DOTS)).join('\n');
// w compose zakryte są wartości z „environment” i wszystko, co z nazwy wygląda na hasło
function maskYml(s) {
  let env = -1;
  return s.split('\n').map(l => {
    const ind = l.search(/\S/), t = l.trim();
    if (ind < 0 || t[0] === '#') return l;
    if (env >= 0 && (ind > env || ind === env && t[0] === '-')) return l.replace(/^(\s*(?:-\s*)?["']?[^=:"']+["']?\s*[:=]\s*).+$/, '$1' + DOTS);
    env = /^["']?environment["']?\s*:/.test(t) ? ind : -1;
    return env < 0 && /^[-\s"']*[\w.-]*(pass|secret|token|api_?key|private)[\w.-]*["']?\s*[:=]\s*\S/i.test(t) ? l.replace(/([:=]\s*).+$/, '$1' + DOTS) : l;
  }).join('\n');
}
function stDiffHTML(name, a, b, mask, show) {
  if (a === b) return '';
  const l = stLines(a, b), ma = show ? a.split('\n') : mask(a).split('\n'), mb = show ? b.split('\n') : mask(b).split('\n'), near = l.map((x, i) => l.slice(Math.max(0, i - 2), i + 3).some(y => y[0] !== ' '));
  let gap = false;
  const rows = l.map((x, i) => { if (!near[i]) { const g = gap ? '' : '<div class="dfl gap"><i></i><b></b><span>…</span></div>'; gap = true; return g; } gap = false; const t = x[0] === '+' ? mb[x[3]] : ma[x[2]]; return `<div class="dfl ${x[0] === '+' ? 'add' : x[0] === '-' ? 'del' : ''}"><i>${(x[0] === '-' ? x[2] : x[3]) + 1}</i><b>${x[0]}</b><span>${esc(t)}</span></div>`; }).join('');
  return `<section class="card stf" data-key="df${name}"><h2 data-nt>${name}</h2><div class="dfw" data-nt>${rows}</div></section>`;
}
function viewStack() {
  const s = U.st; if (!s) { U.view = 'docker'; return viewDocker(); }
  const f = s.f, fn = f ? f.file.replace(/^.*\//, '') : '', who = `<span class="mut" style="font-size:13px"><span data-nt>${esc((/^CT\|/.test(s.key) ? 'CT ' + s.t.slice(3) + ' ' : '') + s.name)}</span>${f && s.step === 'edit' ? ` <span class="mono" data-nt>${esc(f.dir)}</span>` : ''}</span>`;
  const noDc = s.err === 'na tej maszynie nie ma docker compose';
  const err = noDc ? `<div class="banner badb"><span>${s.inst ? 'instaluję docker compose…' : 'Na tej maszynie brakuje polecenia docker compose.'}</span><div class="grow"></div>${s.inst ? spin : '<button class="btn sm start" data-act="stDc">Zainstaluj</button>'}</div>` : s.err ? `<div class="banner badb"><span style="white-space:pre-wrap" data-nt>${esc(T(s.err))}</span></div>` : '';
  if (s.step === 'run') return viewStRun(s, who);
  if (!f || f.why) return `<div class="top">${backTo('data-act="view" data-v="docker"', 'Docker')}<h1 data-nt>${esc(s.proj)}</h1>${who}</div>${err}${f ? `<div class="card empty">${DKWHY[f.why] || ''}</div>` : s.busy ? `<div class="card empty">${spin} czytam pliki…</div>` : ''}`;
  if (s.step === 'diff') return viewStDiff(s, f, fn, who, err);
  const ad = s.adopt;
  const env = s.tab === 'e', hid = env && s.hasEnv && !s.show, txt = env ? (hid ? maskEnv(s.env) : s.env) : s.text, dirty = stDirty();
  const tab = (k, t) => `<button role="tab" class="${s.tab === k ? 'on' : ''}" aria-selected="${s.tab === k}" data-act="stTab" data-v="${k}"><span ${k === 'v' ? '' : 'data-nt'}>${esc(t)}</span></button>`;
  const vers = `${f.vers.length ? f.vers.map(v => `<div class="stv" data-key="${v.id}"><div><b data-nt>${verTxt(v.id)}</b><small class="mut">${v.kept ? 'obrazy zachowane na dysku' : 'obrazy do ponownego pobrania'}</small></div><button class="btn sm" data-act="stVer" data-v="${v.id}" data-kept="${v.kept ? 1 : 0}" ${busy() ? 'disabled' : ''}>Przywróć…</button></div>`).join('') : '<div class="mut" style="font-size:13px">Pierwsza pojawi się po zmianie zrobionej tutaj.</div>'}
      <p class="mut">„Przywróć” cofa pliki i obrazy tylko tego stacka. Danych w wolumenach nie rusza. Całą maszynę cofa migawka.</p>`;
  return `<div class="top">${backTo('data-act="view" data-v="docker"', 'Docker')}<h1>${ad ? '<span>Przejmij</span>: ' : ''}<span data-nt>${esc(ad ? s.old : s.proj)}</span></h1>${ad ? '' : `<button class="btn sm ico hnm" data-act="stNm" title="Zmień nazwę" aria-label="Zmień nazwę" ${dirty || s.busy || busy() ? 'disabled' : ''}>${I('pen', 's')}</button>`}${who}<div class="grow"></div>${ad ? '' : `<button class="btn" data-act="stDiff" ${dirty || s.busy || busy() ? 'disabled' : ''} title="Uruchamia stack z plików, które są teraz na maszynie">Zastosuj ponownie</button>`}</div>
    <div class="sted ${s.tab === 'v' ? 'vv' : ''}"><section class="card stt"><div class="ctabs sttabs" role="tablist">${tab('c', fn)}${tab('e', f.envFile.replace(/^.*\//, ''))}<span class="stvt">${tab('v', ad ? 'Opis' : 'Wersje')}</span><div class="grow"></div>${env && s.hasEnv ? `<button class="btn sm" data-act="stShow">${s.show ? 'Ukryj wartości' : 'Pokaż wartości'}</button>` : ''}${dirty ? '<span class="sec stns">niezapisane zmiany</span>' : ''}</div>
      ${env && !s.hasEnv ? `<div class="stno"><span class="mut">Ten stack nie ma pliku .env.</span><button class="btn sm" data-act="stEnv">${I('plus', 's')}Utwórz .env</button></div>` : `<textarea class="sta" data-own data-nt data-key="ta${s.tab}${hid ? 1 : 0}${s.rev}" data-act="stText" ${hid ? 'readonly' : ''} spellcheck="false" autocapitalize="off" autocomplete="off" autocorrect="off" wrap="off" aria-label="Treść pliku">${'\n' + esc(txt)}</textarea>`}</section>
      <section class="card stvs">${ad ? stAdoptInfo(s, f) : `<h2>Poprzednie wersje</h2>${vers}`}</section></div>
    ${err}<section class="card row stbar"><span class="${s.plan && !s.plan.err ? 'ok' : 'mut'}" style="font-size:13.5px">${s.plan && !s.plan.err ? 'Pliki są poprawne. Nic jeszcze nie zostało zmienione.' : '„Sprawdź” niczego nie zmienia na maszynie.'}</span><div class="grow"></div><button class="btn" data-act="stCheck" ${s.busy ? 'disabled' : ''}>${s.busy === 'check' ? spin : ''}Sprawdź</button><button class="btn start" data-act="stDiff" ${s.busy || !ad && !dirty ? 'disabled' : ''}>${s.busy === 'diff' ? spin : ''}${ad ? 'Dalej' : 'Pokaż zmiany'}</button></section>`;
}
function stAdoptInfo(s, f) {
  const ct = s.adopt === 'ct';
  return `<h2>Co się stanie</h2>${ct ? `<label class="field"><span>Nazwa stacka</span><input class="inp mono" data-act="stProj" value="${esc(s.proj)}" spellcheck="false" autocapitalize="off" data-nt></label>` : ''}
    <p><span>Pliki trafią do katalogu</span> <span class="mono" data-nt>${esc(ct ? f.dir + '/' + s.proj : f.dir)}</span></p>
    <p>${ct ? 'Compose jest ułożony z ustawień działającego kontenera. Nowy kontener powstaje obok starego, a stary zatrzyma się dopiero wtedy, gdy oba mają te same ustawienia. Jeśli nowy nie wstanie, wróci stary.' : 'Stack zachowuje nazwę, wolumeny i dane. Kontenery powstaną od nowa, więc będzie krótka przerwa.'}</p>
    ${(f.notes || []).map(n => `<p class="sec">${esc(T(n))}</p>`).join('')}`;
}
function viewStDiff(s, f, fn, who, err) {
  const p = s.plan, W = { same: ['mut', 'bez zmian'], recreate: ['sec', 'powstanie od nowa'], new: ['ok', 'nowy'], gone: ['mut', 'zostanie, choć nie ma go w pliku'] }, gone = p.cts.filter(c => c.what === 'gone');
  const ad = s.adopt, d = ad ? '' : stDiffHTML(fn, stNl(f.text), s.text, maskYml, s.show) + stDiffHTML('.env', f.hasEnv ? stNl(f.env) : '', s.hasEnv ? s.env : '', maskEnv, s.show);
  const mem = U.mon && U.mon.items.find(i => i.type === 'lxc' && 'ct:' + i.id === s.t);
  return `<div class="top">${backTo('data-act="stBack"', 'Edycja')}<h1>${ad ? `<span>Przejmij</span>: <span data-nt>${esc(s.old)}</span>` : `<span data-nt>${esc(s.proj)}</span>: <span>co się zmieni</span>`}</h1>${who}<div class="grow"></div>${d ? `<button class="btn" data-act="stShow">${s.show ? 'Ukryj wartości' : 'Pokaż wartości'}</button>` : ''}</div>
    ${ad ? ((p.diff || []).length ? `<section class="card stad"><h2>Będzie inaczej niż teraz</h2>${p.diff.map(x => `<div class="sec" data-key="${esc(x)}">${esc(T(x))}</div>`).join('')}</section>` : '<div class="banner okb"><span>Obrazy, zmienne, podpięcia i porty będą takie same jak teraz.</span></div>') : d || '<div class="card" style="font-size:13.5px">Pliki są takie same jak na maszynie. Baldur uruchomi stack jeszcze raz z tych plików.</div>'}
    ${ad === 'stack' ? '<div class="banner"><span>Po przejęciu nie używaj „Delete” przy tym stacku w Portainerze: usunąłby działające kontenery.</span></div>' : ''}
    ${(p.warn || []).map(w => `<div class="banner"><span data-nt>${esc(w)}</span></div>`).join('')}
    ${f.proxy && p.cts.some(c => c.what !== 'same') ? '<div class="banner"><span>Przez ten stack może iść Twoje połączenie z Baldurem. Strona może na chwilę zniknąć; zadanie dokończy się samo, a wynik zobaczysz po powrocie.</span></div>' : ''}
    <section class="card stc"><div><h2>Kontenery</h2>${p.cts.map(c => { const [cl, t] = c.what === 'gone' && s.rm ? ['bad', 'zostanie usunięty'] : W[c.what]; return `<div class="stcr" data-key="${esc(c.name)}"><b data-nt>${esc(c.name)}</b><span class="${cl}">${c.img ? 'powstanie od nowa, z innym obrazem' : t}</span></div>`; }).join('')}
        ${gone.length ? `<label class="switch"><input type="checkbox" data-act="stRm" ${s.rm ? 'checked' : ''}> <span>usuń kontenery, których nie ma już w pliku</span></label>` : ''}</div>
      <div><h2>Przed zmianą</h2>${p.snap === 'yes' ? `<label class="switch"><input type="checkbox" data-act="stSafe" ${s.safe ? 'checked' : ''}> najpierw migawka całego kontenera LXC</label>` : p.snap === 'no' ? `<div>Dysk tej maszyny leży na magazynie, który nie robi migawek. Zamiast niej Baldur może zrobić pełną kopię${mem ? `<span data-nt> (~${gd(mem.disk)} GB)</span>` : ''}.</div><label class="switch"><input type="checkbox" data-act="stSafe" ${s.safe ? 'checked' : ''}> najpierw pełna kopia</label>` : '<div>Na tej maszynie nie ma migawek.</div>'}${ad ? '' : '<div class="mut" style="font-size:12.5px">Poprzednia wersja plików i obrazów zostaje zawsze.</div>'}</div></section>
    ${err}<section class="card row stbar"><div class="grow"></div><button class="btn" data-act="stBack">Popraw</button><button class="btn start" data-act="stGo" ${s.busy || busy() ? 'disabled' : ''}>${s.busy ? spin : ''}${ad ? 'Przejmij' : 'Zastosuj'}</button></section>`;
}
function viewStRun(s, who) {
  U.jobShown = true; // ta strona sama pokazuje przebieg; okienko na dole tylko by go powtarzało
  const j = stJob(s), q = j && j.queue[0], run = !j || j.running, bad = q && (q.bad || [])[0];
  if (j && !j.running && s.done !== j.id) { s.done = j.id; const a = (U.apps || {})[s.t]; if (a) a.at = 0; if (bad) rawCall('dockTail', { target: s.t, name: bad }).then(l => { s.tail = l; render(); }).catch(() => {}); }
  const st = q ? q.steps : [], el = q ? dur(Math.max(0, (q.finished || Date.now() / 1000) - q.started)) : '';
  const head = `<div class="top">${backTo('data-act="view" data-v="docker"', 'Docker')}<h1><span>${s.ren ? 'Zmiana nazwy stacka' : s.back ? 'Przywracanie stacka' : s.adopt ? 'Przejmowanie' : 'Zmiana stacka'}</span> <span data-nt>${esc(s.proj)}</span></h1><span class="pill ${run ? 'acc' : j.ok ? 'ok' : 'bad'}">${run ? spin + 'trwa' : j.ok ? I('check') + 'gotowe' : I('x') + (q && q.failed ? 'nie wstało' : 'nieudane')}${el ? ` · ${el}` : ''}</span>${who}</div>`;
  const msg = run ? '' : j.ok ? `<div class="banner okb"><span>Usługi działają.</span><div class="grow"></div><button class="btn sm" data-act="view" data-v="docker">Wróć do Dockera</button></div>`
    : `<div class="banner badb stfail"><div><b>${bad ? `<span data-nt>${esc(q.bad.join(', '))}</span>: <span>nie działa</span>` : esc(String(j.result).replace(s.proj + ': ', ''))}</b>${q && q.failed && s.adopt ? '<div>Pliki są już w nowym katalogu. „Popraw” otwiera je do edycji.</div>' : q && q.failed ? '<div>Zmiana jest zapisana. „Przywróć” wraca do plików i obrazów sprzed niej. Danych w bazie i wolumenach nie cofa.</div>' : ''}</div><div class="grow"></div>${s.back || s.ren ? '' : `<button class="btn" data-act="stFix" ${s.busy ? 'disabled' : ''}>Popraw</button>`}${q && q.failed && !s.adopt ? `<button class="btn viol" data-act="stUndo" ${s.busy ? 'disabled' : ''}>${s.busy ? spin : I('rot')}Przywróć poprzednią wersję</button>` : ''}</div>`;
  const log = bad && s.tail ? `<section class="termcard" aria-label="Log kontenera"><div class="termbar"><b data-nt>${esc(bad)}</b><span class="mut">ostatnie linie logu</span><div class="grow"></div><button class="btn sm" data-act="clogOpen" data-t="${esc(s.t)}" data-n="${esc(bad)}">Cały log na żywo</button></div><div class="term" data-nt data-key="tail">${s.tail.map((l, i) => `<div class="ln" data-key="${i}">${esc(l)}</div>`).join('') || 'pusto'}</div></section>`
    : q && q.log.length ? `<section class="termcard" aria-label="Przebieg"><div class="term follow" data-key="stlog">${q.log.map(lineHTML).join('')}</div></section>` : '';
  return head + msg + (s.err ? `<div class="banner badb">${esc(T(s.err))}</div>` : '') + `<div class="steps keep dom">${st.map(x => `<span class="pill ${x.state === 'ok' ? 'ok' : x.state === 'err' ? 'bad' : 'acc'}">${x.state === 'ok' ? I('check') : x.state === 'err' ? I('x') : spin}${esc(x.text)}</span>`).join('')}</div>` + log;
}
addEventListener('beforeunload', e => { if (U.view === 'stack' && stDirty()) { e.preventDefault(); e.returnValue = ''; } });
// ---------------------------------------------------------------- dyski (S.M.A.R.T.)
const smTarget = (t, force) => {
  const all = U.smart = U.smart || {}, a = all[t] = all[t] || {};
  if (a.busy || !force && a.at && Date.now() - a.at < (a.info ? 3600000 : 300000)) return a;
  a.busy = true;
  setTimeout(() => { if (force) render(); call('smart', { target: t, start: !!force }).then(r => { a.info = r; a.err = ''; }).catch(e => { a.err = e.message || String(e); }).finally(() => { a.busy = false; a.at = Date.now(); render(); }); }, 0);
  return a;
};
// po instalacji albo przygotowaniu hosta: gdy zadanie się skończy, odczyt sam się powtarza
function smAfter(t) {
  const from = S.job ? S.job.id : 0, till = Date.now() + 600000;
  const tick = () => { if (Date.now() > till) return; const j = S.job; if (!j || j.id === from && !j.running && Date.now() < till - 590000 || j.running) return setTimeout(tick, 700); smTarget(t, true); render(); };
  setTimeout(tick, 1500);
}
const SM_ST = { ok: ['ok', 'dobry'], warn: ['sec', 'uwaga'], bad: ['bad', 'awaria'], sleep: ['ghost', 'uśpiony'], none: ['ghost', 'brak odczytu'] };
// historia temperatur: jeden okres dla wszystkich dysków maszyny
function smTemps(t) {
  const r = U.smR || 'day', all = U.smT = U.smT || {}, a = all[t + r] = all[t + r] || {};
  if (a.busy || a.at && Date.now() - a.at < 300000) return a;
  a.busy = true;
  setTimeout(() => call('diskTemps', { target: t, range: r }).then(d => { a.d = d || {}; a.err = ''; }).catch(e => { a.err = e.message || String(e); }).finally(() => { a.busy = false; a.at = Date.now(); render(); }), 0);
  return a;
}
function smChart(t, d) {
  if (d.kind === 'USB' || d.kind === 'eMMC') return '';
  const r = U.smR || 'day', a = smTemps(t), h = a.d && a.d[d.dev], c = v => Math.round(v) + '°C', vals = h ? h.vals : [];
  return `<div class="smch"><div class="row"><span class="mut">Temperatura</span>${vals.length > 1 ? `<b class="mono" data-nt>${h.min}–${h.max}°C</b>` : ''}<div class="grow"></div><div class="seg" style="margin:0">${RANGES.slice(1, 4).map(([v, n]) => `<button class="${r === v ? 'on' : ''}" data-act="smRange" data-v="${v}">${n}</button>`).join('')}</div></div>
    ${a.err ? `<div class="bad" style="font-size:12.5px">${esc(a.err)}</div>` : !a.d ? `<div class="mut" style="padding:24px 0;text-align:center">${spin}</div>` : vals.length < 2 ? '<div class="mut" style="font-size:12.5px;padding:24px 0;text-align:center">Zbieram pierwsze pomiary.</div>' : lineChart([{ name: 'Temperatura', cls: 'io', vals }], c, Math.ceil((h.max + 3) / 5) * 5, r, { min: Math.max(0, Math.floor((h.min - 3) / 5) * 5) })}</div>`;
}
function smTab(t) {
  const a = smTarget(t), i = a.info;
  if (!i || i.need === 'virt' || !i.disks.length) return null;
  const bad = i.disks.some(d => d.state === 'warn' || d.state === 'bad');
  return { k: 'dyski', t: 'Dyski', n: i.disks.length, bad, body: () => {
    const cell = (l, v) => `<span class="smc"><i>${l}</i>${v || '<span class="dim">–</span>'}</span>`;
    const need = i.need === 'smartctl' ? 'Stan dysków odczyta program smartctl, którego tu nie ma.' : i.need === 'sudo' ? 'Brak zgody na odczyt stanu dysków.' : '';
    return `${need && !isView() ? `<div class="banner row"><span>${need}</span><div class="grow"></div>${i.need === 'smartctl' ? `<button class="btn sm start" data-act="smInst" data-t="${esc(t)}" ${busy() ? 'disabled' : ''}>${I('down', 's')}Zainstaluj</button>` : `<button class="btn sm start" data-act="smPrep" data-t="${esc(t)}" ${busy() ? 'disabled' : ''}>Przygotuj host…</button>`}</div>` : ''}<div class="smt"><div class="smr smh"><span>Dysk</span><span>Stan</span><span>Rozmiar</span><span>Temperatura</span><span>Zużycie</span><span>Czas pracy</span><span>Zapisane</span></div>
      ${i.disks.map(d => { const [c, st] = SM_ST[d.state] || SM_ST.none, op = (U.smOpen || {})[t + d.dev], hot = d.temp >= (d.kind === 'NVMe' ? 75 : d.kind === 'HDD' ? 55 : 65);
        const det = [['Oznaczenie', `<span class="mono" data-nt>/dev/${esc(d.dev)}</span>`], d.serial && ['Numer seryjny', `<span class="mono" data-nt>${esc(d.serial)}</span>`], d.realloc >= 0 && ['Sektory zastąpione', d.realloc], d.realloc >= 0 && ['Sektory do sprawdzenia', d.pending], d.state !== 'none' && d.kind !== 'eMMC' && ['Błędy odczytu', d.uncorr], d.cycles && ['Uruchomienia', d.cycles]].filter(Boolean);
        return `<div class="smw" data-key="sm${esc(d.dev)}"><button class="smr" data-act="smOpen" data-v="${esc(t + d.dev)}" aria-expanded="${!!op}"><span class="smn">${I(op ? 'down' : 'chevr', 's')}<b data-nt>${esc(d.model || d.dev)}</b> <span class="mut" data-nt>${esc(d.kind)}</span></span><span><span class="pill ${c}">${st}</span></span>${cell('Rozmiar', `<span class="mono" data-nt>${tb(d.size)}</span>`)}${cell('Temperatura', d.temp ? `<span class="mono ${hot ? 'sec' : ''}" data-nt>${d.temp}°C</span>` : '')}${cell('Zużycie', d.wear >= 0 ? `<span class="mono ${d.wear >= 90 ? 'sec' : ''}" data-nt>${d.wear}%</span>` : '')}${cell('Czas pracy', d.hours ? `<span class="mono" data-nt>${d.hours < 48 ? d.hours + ' h' : Math.round(d.hours / 24) + ' d'}</span>` : '')}${cell('Zapisane', d.written ? `<span class="mono" data-nt>${tb(d.written)}</span>` : '')}</button>
          ${(d.why || []).length ? `<div class="smwhy ${d.state === 'bad' ? 'bad' : 'sec'}">${d.why.map(w => `<span>${esc(w)}</span>`).join(', ')}</div>` : ''}${op ? `<div class="smx"><div class="smd">${det.map(([k, v]) => `<div class="stat"><span class="mut">${k}</span><span>${v}</span></div>`).join('')}</div>${smChart(t, d)}</div>` : ''}</div>`; }).join('')}</div>
      <div class="row"><span class="mut" style="font-size:12px"><span>odczyt</span> ${whenHTML(i.at)}</span>${isView() ? '' : `<button class="btn sm ico" data-act="smAgain" data-t="${esc(t)}" title="Odczytaj ponownie" aria-label="Odczytaj ponownie" ${a.busy ? 'disabled' : ''}>${a.busy ? spin : I('rot', 's')}</button><span data-hint="here">Odczyt raz na dobę i po otwarciu karty, sama temperatura co 5 minut (dyski talerzowe co pół godziny); uśpionych dysków nie budzi. Powiadomienie przychodzi, gdy stan dysku się pogorszy.</span>`}</div>`;
  } };
}
// ---------------------------------------------------------------- znaczniki: nazwa i kolor
const TAGPAL = ['c0392b', 'd35400', 'c99a1e', '4f9d45', '1e8f6e', '17808f', '2f6fc4', '5b57c9', '8a4bbf', 'b8438f', '7a6250', '6b7683'];
const tagHex = t => { const c = ((U.mon && U.mon.tagc) || {})[t]; return c ? c.split(':')[0] : tagRGB(t).map(v => v.toString(16).padStart(2, '0')).join(''); };
const inkOn = hex => { const v = [0, 2, 4].map(i => parseInt(hex.slice(i, i + 2), 16)); return v[0] * .299 + v[1] * .587 + v[2] * .114 > 140 ? '#14181d' : '#fff'; };
const tagStyle = t => { const c = ((U.mon && U.mon.tagc) || {})[t], hex = tagHex(t); return `background:#${hex};color:${c && c.split(':')[1] ? '#' + c.split(':')[1] : inkOn(hex)}`; };
const hostTags = t => (S.hostTags || {})[t] || ''; // hosty spoza PVE: znaczniki trzyma Baldur
const tagList = s => String(s || '').split(/[;, ]+/).filter(Boolean);
function tagEdit(it) {
  if (isView() || !['lxc', 'qemu', 'host'].includes(it.type)) return tagPills(it.tags);
  return `<div class="tags" aria-label="Znaczniki">${tagList(it.tags).map(t => `<button class="tag" data-nt data-act="tagOpen" data-v="${esc(t)}" data-key="t${esc(t)}" style="${tagStyle(t)}">${esc(t)}</button>`).join('')}<button class="tag tagadd" data-act="tagOpen" data-v="" title="Dodaj znacznik" aria-label="Dodaj znacznik">${I('plus', 's')}</button></div>`;
}
const LOCKTXT = { backup: 'Trwa kopia tej maszyny. Do jej końca Proxmox nie pozwala nic w niej zmieniać.', x: 'Proxmox wykonuje właśnie inne zadanie na tej maszynie. Spróbuj, gdy się skończy.' };
function tagModal(m) {
  const all = m.list || [], me = m.kind + ':' + m.id, own = all.filter(x => x.on.includes(me)).map(x => x.name), cur = all.find(x => x.name === m.old), sug = m.old ? [] : all.filter(x => !own.includes(x.name));
  const nm = id => { if (id.startsWith('host:')) return hostName(id.slice(5)); const [k, n] = id.split(':'), x = U.mon && U.mon.items.find(i => i.type === k && String(i.id) === n); return x ? x.name : n; };
  const lock = (!m.old || m.name !== m.old) && pendingFor({ kind: m.kind, id: m.id }), ok = /^[A-Za-z0-9_][A-Za-z0-9_.+-]*$/.test(m.name), same = m.old && m.name === m.old && m.bg === m.bg0, ex = m.name !== m.old && all.some(x => x.name === m.name);
  return `<div class="modal-bg" data-key="tag"><section class="modal" role="dialog" aria-modal="true" aria-label="Znacznik" style="width:min(460px,100%)"><div class="row"><h2 style="margin:0">${m.old ? 'Znacznik' : 'Dodaj znacznik'}</h2><span class="tag big" data-nt style="background:#${m.bg};color:${inkOn(m.bg)}">${esc(m.name || '…')}</span><div class="grow"></div><button class="btn sm ico" data-act="close" aria-label="Zamknij" title="Zamknij">${I('x', 's')}</button></div>
    ${sug.length ? `<div class="tags">${sug.map(x => `<button class="tag" data-nt data-act="tagSug" data-v="${esc(x.name)}" style="${tagStyle(x.name)}">${esc(x.name)}</button>`).join('')}</div>` : ''}
    <div class="field"><label for="tagname">Nazwa</label><input id="tagname" class="inp mono" data-act="tagName" value="${esc(m.name)}" maxlength="64" autocomplete="off" spellcheck="false" autocapitalize="off"></div>
    ${m.name && !ok ? '<div class="sec" style="font-size:12.5px">Litery bez polskich znaków, cyfry oraz _ - . + (bez spacji).</div>' : ''}
    <div class="field"><label>Kolor</label><div class="tagpal">${TAGPAL.map(c => `<button data-act="tagCol" data-v="${c}" class="${c === m.bg ? 'on' : ''}" style="background:#${c}" aria-label="#${c}"></button>`).join('')}<label class="tagcust" title="Własny kolor"><input type="color" data-act="tagColIn" value="#${m.bg}" aria-label="Własny kolor">${I('plus', 's')}</label></div></div>
    ${m.old && cur ? `<div class="mut" style="font-size:12.5px;white-space:normal"><span>Zmiana obejmie wszystkie maszyny z tym znacznikiem:</span> <span data-nt>${esc(cur.on.map(nm).join(', '))}</span></div>` : ''}
    ${m.old && ex ? '<div class="sec" style="font-size:12.5px">Taki znacznik już jest; oba się połączą.</div>' : ''}
    ${lock ? `<div class="banner info"><span>${lock.label === ACT_LABEL.backup ? LOCKTXT.backup : LOCKTXT.x}</span></div>` : m.err ? `<div class="banner badb">${esc(m.err)}</div>` : ''}
    <div class="row">${m.old ? `<button class="btn danger" data-act="tagDel" ${m.busy || pendingFor({ kind: m.kind, id: m.id }) ? 'disabled' : ''}>${I('trash')}Usuń z tej maszyny</button>` : ''}<div class="grow"></div><button class="btn go" data-act="tagSave" ${m.busy || !ok || same || !m.list || lock ? 'disabled' : ''}>${m.busy || !m.list ? spin : I('check')}${m.old ? 'Zapisz' : 'Dodaj'}</button></div></section></div>`;
}
function tagOpen(old) {
  const g = U.guest, host = g.kind === 'host', bg = old ? tagHex(old) : TAGPAL[6], m = U.modal = { type: 'tag', kind: g.kind, id: host ? g.t : +g.id, old, name: old, bg, bg0: bg, err: '' };
  render();
  call('tags').then(l => { m.list = l; }).catch(e => { m.err = e.message || String(e); }).finally(() => { if (U.modal === m) render(); });
}
async function tagDo(f) {
  const m = U.modal; m.busy = true; m.err = ''; render();
  try { await f(m); if (U.modal === m) U.modal = null; U.monAt = 0; monPoll(true); } catch (e) { m.err = e.message || String(e); } finally { m.busy = false; render(); }
}
// ---------------------------------------------------------------- nowsze obrazy Dockera
const imgUp = key => (((S.imgs || {}).by || {})[key] || []).filter(x => x.state === 'new');
const dockBtn = key => { const l = isView() ? [] : imgUp(key); return l.length ? `<div class="row" data-key="dkup" style="margin-top:10px"><button class="btn sm start" data-act="dkOpen" data-k="${esc(key)}" ${busy() ? 'disabled' : ''}>${I('up', 's')}<span>Zaktualizuj obrazy (${l.length})</span></button></div>` : ''; };
function dkModal(m) {
  const l = imgUp(m.key), can = l.filter(x => x.up), no = l.filter(x => !x.up), ct = /^CT\|/.test(m.key), n = can.filter(x => m.sel.has(x.name)).length;
  return `<div class="modal-bg" data-key="dkm"><section class="modal optwin" role="dialog" aria-modal="true" aria-label="Aktualizacja obrazów" style="width:min(620px,100%)"><div class="row owhead"><h2>Aktualizacja obrazów</h2><span data-hint="here">Baldur pobiera nowe obrazy, podmienia kontenery i sprawdza, czy wstały. Reszta usług z tego samego pliku compose działa dalej. Udaną aktualizację kończy usunięcie starego obrazu.</span><div class="grow"></div><button class="btn sm ico" data-act="close" aria-label="Zamknij" title="Zamknij">${I('x', 's')}</button></div>
    <div class="owbody col" style="gap:0">${can.map(x => `<label class="dkrow" data-key="${esc(x.name)}"><input type="checkbox" data-act="dkSel" data-v="${esc(x.name)}" ${m.sel.has(x.name) ? 'checked' : ''}><b data-nt>${esc(x.name)}</b><span class="mono mut" data-nt>${esc(x.image)}</span></label>`).join('')}
      ${can.some(x => x.keep) ? '<div class="mut" style="font-size:12.5px;padding-top:8px;white-space:normal">Bazy danych, Immich i Valhalla nie są zaznaczone: nowa wersja może wymagać ręcznych kroków. Zajrzyj najpierw do opisu wydania.</div>' : ''}
      ${no.map(x => `<div class="dkrow no" data-key="n${esc(x.name)}"><span></span><b data-nt>${esc(x.name)}</b><span class="mut">${/^\/data\/compose\//.test(x.dir || '') ? 'z Portainera, zaktualizuj go tam' : 'bez pliku compose, tylko ręcznie'}</span></div>`).join('')}</div>
    <div class="row owfoot">${ct ? `<label class="switch"><input type="checkbox" data-act="dkSafe" ${m.safe ? 'checked' : ''}> <span>najpierw migawka</span></label><span data-hint="here">Gdy magazyn nie umie migawek, Baldur zrobi zamiast niej kopię zapasową.</span>` : ''}<div class="grow"></div><button class="btn" data-act="close">Anuluj</button><button class="btn start" data-act="dkGo" ${n ? '' : 'disabled'}>${I('up')}<span>Zaktualizuj (${n})</span></button></div></section></div>`;
}
// ---------------------------------------------------------------- wgrywanie plików na maszynę
const BALPKG = /^baldur-server-.*\.(tar\.gz|tgz)$/i, PUTDIR = 'baldur-katalog-';
const putRun = () => (U.tl || []).find(l => l.src === 'up' && !l.done);
function putTargetOf(el) {
  const x = el && el.closest && el.closest('[data-act="openGuest"]'), g = x ? { kind: x.dataset.kind, id: x.dataset.id, t: x.dataset.t, name: x.dataset.name } : U.view === 'maszyna' ? U.guest : null;
  if (g) {
    const vm = g.kind === 'qemu' ? S.targets.find(t => t !== S.cfg.Pve && hostReal(t) === g.name) : '', live = U.mon && U.mon.items.find(i => i.type === g.kind && String(i.id) === String(g.id));
    const t = g.kind === 'lxc' ? 'ct:' + g.id : g.kind === 'node' ? 'host:' + S.cfg.Pve : g.kind === 'host' ? 'host:' + g.t : vm ? 'host:' + vm : '';
    return { t, name: (g.kind === 'lxc' ? 'CT ' + g.id + ' ' : '') + g.name, el: x, off: !!(live && live.status !== 'running' && live.status !== 'online'), vm: !t };
  }
  const s = U.view === 'terminal' && TM.s[TM.act];
  return s ? { t: s.target, name: s.title } : null;
}
function putOpen(d, files) {
  if (d.vm) return toast('Do tej maszyny wirtualnej Baldur nie ma dostępu przez SSH.');
  if (d.off) return toast('Ta maszyna jest wyłączona.');
  if (putRun()) return toast('Trwa już wgrywanie plików.');
  const home = d.t.startsWith('host:') && !/^host:root@/.test(d.t) ? '~' : '/root';
  U.modal = { type: 'put', t: d.t, name: d.name, files, dir: store.get(PUTDIR + d.t) || home, owner: '', mode: '', err: '' };
  render();
}
function putPick() {
  const d = putTargetOf(null); if (!d) return;
  const i = document.createElement('input'); i.type = 'file'; i.multiple = true;
  i.onchange = () => { if (i.files.length) putOpen(d, [...i.files]); }; i.click();
}
function putModal(m) {
  const sz = m.files.reduce((a, f) => a + f.size, 0), kb = b => b < 1e6 ? Math.ceil(b / 1000) + ' KB' : szFmt(b);
  return `<div class="modal-bg" data-key="put"><section class="modal optwin" role="dialog" aria-modal="true" aria-label="Wgraj pliki" style="width:min(560px,100%)"><div class="row owhead"><h2><span>Wgraj na</span> <span data-nt>${esc(m.name)}</span></h2><div class="grow"></div><button class="btn sm ico" data-act="close" aria-label="Zamknij" title="Zamknij">${I('x', 's')}</button></div>
    <div class="owbody col" style="gap:12px"><div class="putl">${m.files.map((f, i) => `<div class="putf" data-key="f${i}">${I('file', 's')}<span data-nt>${esc(f.name)}</span>${(m.dup || []).includes(f.name) ? '<span class="pill sec">już tam jest</span>' : '<span></span>'}<span class="mono mut" data-nt>${kb(f.size)}</span>${m.files.length > 1 ? `<button class="btn sm ico" data-act="putRm" data-v="${i}" aria-label="Pomiń" title="Pomiń">${I('x', 's')}</button>` : '<span></span>'}</div>`).join('')}</div>
      <div class="field"><label for="putdir">Katalog</label><input id="putdir" class="inp mono" data-act="putf" data-k="dir" value="${esc(m.dir)}" autocomplete="off" spellcheck="false" autocapitalize="off"></div>
      <div class="form putown"><div class="field"><label for="putown">Właściciel</label><input id="putown" class="inp mono" data-act="putf" data-k="owner" value="${esc(m.owner)}" placeholder="${/^host:(?!root@)/.test(m.t) ? 'bez zmian' : 'root'}" autocomplete="off" spellcheck="false" autocapitalize="off"></div>
        <div class="field"><label for="putmode">Prawa</label><select id="putmode" class="inp" data-act="putf" data-k="mode">${[['', 'domyślne'], ['644', 'zwykły plik (644)'], ['755', 'wykonywalny (755)'], ['600', 'tylko właściciel (600)']].map(([v, t]) => `<option value="${v}" ${m.mode === v ? 'selected' : ''}>${t}</option>`).join('')}</select></div></div>
      ${m.err ? `<div class="banner badb">${esc(m.err)}</div>` : ''}</div>
    <div class="row owfoot"><span class="mut" style="font-size:13px"><span>razem:</span> <span data-nt>${kb(sz)}</span></span><div class="grow"></div>${(m.dup || []).length ? `${m.dup.length < m.files.length ? `<button class="btn" data-act="putGo" data-v="skip" ${m.busy ? 'disabled' : ''}>Pomiń istniejące</button>` : '<button class="btn" data-act="close">Anuluj</button>'}<button class="btn danger" data-act="putGo" data-v="over" ${m.busy ? 'disabled' : ''}>Nadpisz</button>` : `<button class="btn" data-act="close">Anuluj</button><button class="btn start" data-act="putGo" ${m.busy || !m.files.length ? 'disabled' : ''}>${m.busy ? spin : I('ul')}Wgraj</button>`}</div></section></div>`;
}
// najpierw sprawdzenie wszystkich plików (katalog, miejsce, istniejące), dopiero potem wysyłanie
async function putGo(how) {
  const m = U.modal; if (!m || m.type !== 'put' || m.busy) return;
  if (how === 'skip') { m.files = m.files.filter(f => !m.dup.includes(f.name)); }
  m.busy = true; m.err = ''; render();
  const plan = [], dup = [];
  try {
    for (const f of m.files) {
      const r = await rawCall('putStart', { target: m.t, path: m.dir, name: f.name, from: f.size, start: how === 'over', range: m.mode, snap: m.owner.trim() });
      if (r.exists) dup.push(f.name); else plan.push({ f, id: r.id, chunk: r.chunk, dir: r.dir });
    }
  } catch (e) {
    m.busy = false; plan.forEach(p => rawCall('putEnd', { tid: p.id, act: 'abort' }).catch(() => {}));
    if (e.message === 'potwierdź hasło') return askPw(m.t, () => { U.modal = m; putGo(how); });
    m.err = e.message || String(e); return render();
  }
  m.busy = false;
  if (dup.length) { plan.forEach(p => rawCall('putEnd', { tid: p.id, act: 'abort' }).catch(() => {})); m.dup = dup; return render(); }
  store.set(PUTDIR + m.t, m.dir); U.modal = null;
  const l = tlAdd({ upid: 'pliki-' + Date.now(), src: 'up', title: 'Wgrywanie plików', name: m.name, lines: [], started: Date.now(), up: plan.map(p => ({ name: p.f.name, size: p.f.size, sent: 0, state: 'wait' })) });
  const say = s => l.lines.push(new Date().toLocaleTimeString('pl-PL', { hour: '2-digit', minute: '2-digit', second: '2-digit' }) + '  ' + s);
  l.abort = () => { l.stop = true; if (l.xhr) l.xhr.abort(); render(); };
  let bad = 0; render();
  for (let i = 0; i < plan.length; i++) {
    const p = plan[i], q = l.up[i];
    if (l.stop) { q.state = 'skip'; rawCall('putEnd', { tid: p.id, act: 'abort' }).catch(() => {}); continue; }
    q.state = 'run'; const t0 = Date.now(); say(`── ${p.f.name} → ${m.name}:${p.dir}`); render();
    try {
      for (let at = 0; at < p.f.size;) { const end = Math.min(p.f.size, at + (typeof window.baldurCall === 'function' ? 2097152 : p.chunk)); await putChunk(l, p.id, at, p.f.slice(at, end), n => { q.sent = at + n; const now = Date.now(); if (now - (l.draw || 0) > 400) { l.draw = now; render(); } }); at = q.sent = end; }
      await rawCall('putEnd', { tid: p.id }); q.state = 'ok';
      const s = Math.max(1, (Date.now() - t0) / 1000); say(p.f.size < 1e6 ? '✓ gotowe' : `✓ ${szFmt(p.f.size)}, ${Math.max(1, Math.round(p.f.size / 1e6 / s))} MB/s`);
    } catch (e) { bad++; q.state = 'err'; say('✗ ' + (l.stop ? 'przerwane' : e.message || e)); rawCall('putEnd', { tid: p.id, act: 'abort' }).catch(() => {}); }
    render();
  }
  l.done = Date.now(); l.ok = !bad && !l.stop; l.exit = l.ok ? 'OK' : l.stop ? 'przerwane' : 'są błędy'; render();
}
function putChunk(l, id, from, blob, prog) {
  if (typeof window.baldurCall === 'function') return blob.arrayBuffer().then(b => { const u = new Uint8Array(b); let s = ''; for (let i = 0; i < u.length; i += 32768) s += String.fromCharCode.apply(null, u.subarray(i, i + 32768)); return rawCall('putChunk', { tid: id, from, data: btoa(s) }); }).then(() => prog(blob.size));
  return new Promise((ok, no) => {
    const x = l.xhr = new XMLHttpRequest(); x.open('POST', '/put');
    for (const [k, v] of [['X-Baldur', '1'], ['X-Id', id], ['X-From', String(from)], ['Content-Type', 'application/octet-stream']]) x.setRequestHeader(k, v);
    x.upload.onprogress = e => prog(e.loaded);
    x.onload = () => { let r = {}; try { r = JSON.parse(x.responseText); } catch (_) { r.error = x.status === 413 ? 'serwer pośredni nie przepuszcza tak dużych kawałków (limit rozmiaru zapytania)' : 'HTTP ' + x.status; } r.error ? no(new Error(r.error)) : ok(); };
    x.onerror = () => no(new Error('brak połączenia')); x.onabort = () => no(new Error('przerwane')); x.send(blob);
  });
}
// okienko na dole: pastylka = plik, postęp w procentach
function putJobOf(l) {
  const q = l.up.map(f => ({ key: f.name, kind: '', id: '', name: f.name, state: f.state, note: '', steps: f.state === 'run' && f.size ? [{ text: Math.floor(f.sent / f.size * 100) + '%', state: 'run' }] : [], log: [] })), sz = l.up.reduce((a, f) => a + f.size, 0), sent = l.up.reduce((a, f) => a + (f.state === 'ok' ? f.size : f.state === 'run' ? f.sent : 0), 0);
  return { id: l.upid, kind: 'task', queue: q, lines: l.lines, full: l.lines, timed: true, running: !l.done, started: Math.floor(l.started / 1000), finished: Math.floor((l.done || l.started) / 1000), ok: !!l.ok, result: l.ok ? 'gotowe' : l.exit || 'błąd', stop: !!l.stop && !l.done, closable: !!l.done, canStop: true, pct: sz ? sent / sz : 1, title: l.title + ' · ' + l.name, titleHTML: `<span>${esc(l.title)}</span> · <span data-nt>${esc(l.name)}</span>` };
}
async function askPw(target, then, stack) {
  if (!U.tfInfo) { try { U.tfInfo = await call('totpInfo'); } catch (_) {} }
  if (isWeb() && !U.keys) await keyLoad();
  U.modal = { type: 'elevate', target, title: termName(target, ''), then, stack }; render();
  setTimeout(() => { const i = document.getElementById('elevpw'); if (i) i.focus(); }, 30);
}
// pasek mówiący, gdzie trafi upuszczany plik; rysowany poza widokiem, żeby przeciąganie nie przerysowywało strony
function dropBar(e) {
  let b = document.getElementById('dropbar');
  if (!b) { b = document.createElement('div'); b.id = 'dropbar'; b.setAttribute('role', 'status'); document.body.appendChild(b); }
  const d = putTargetOf(e.target), ok = d && !d.vm && !d.off;
  b.textContent = ok ? T('Upuść, żeby wgrać na') + ' ' + d.name : isWeb() && S.self && S.self.can ? T('Upuść plik na maszynę albo paczkę Baldura, żeby go zaktualizować') : T('Upuść plik na maszynę, na którą ma trafić');
  b.className = ok ? 'on' : '';
  document.querySelectorAll('.dropon').forEach(x => x !== (d && d.el) && x.classList.remove('dropon'));
  if (ok && d.el) d.el.classList.add('dropon');
}
function dropEnd() { const b = document.getElementById('dropbar'); if (b) b.remove(); document.querySelectorAll('.dropon').forEach(x => x.classList.remove('dropon')); }
// ---- panel z zakładkami na karcie maszyny: jedna treść na całą szerokość; wybrana zakładka zapamiętana na urządzeniu
const TABK = 'baldur-zakladka-';
function tabPanel(kind, tabs) {
  tabs = tabs.filter(Boolean);
  const want = store.get(TABK + kind), cur = tabs.find(t => t.k === want) || tabs[0];
  if (!cur) return '';
  return `<section class="card tabcard" data-key="tabs"><div class="ctabs" role="tablist">${tabs.map(t => `<button role="tab" class="${t === cur ? 'on' : ''}" aria-selected="${t === cur}" data-act="cardTab" data-kind="${kind}" data-v="${t.k}" data-key="${t.k}"><span>${t.t}</span>${t.n !== '' && t.n != null ? ` <span class="mut" data-nt>${t.n}</span>` : ''}${t.bad ? '<i class="tdot" title="wymaga uwagi"></i>' : ''}</button>`).join('')}</div><div class="ctbody" role="tabpanel" data-key="b${cur.k}">${cur.body()}</div></section>`;
}
function rowDetail(m, onCard) {
  histLoad();
  const facts = [];
  if (m.kind === 'CT') {
    const x = U.mon && U.mon.items.find(i => i.type === 'lxc' && String(i.id) === String(m.id)), r = resOf(m.id);
    if (x && isOff(m)) facts.push(['stan', 'wyłączona'], ['dysk', `${gd(x.maxDisk)} GB`]);
    else if (x) facts.push(['CPU', `${(x.now.cpu * 100).toFixed(1)}% z ${x.maxCpu}`], ['RAM', `${gb(x.now.mem)} / ${gb(x.maxMem)} GB`], ['dysk', `${gd(x.disk)} / ${gd(x.maxDisk)} GB`], ['działa', dur(x.uptime)]);
    else if (r) facts.push(['stan', r.status || '?']);
  } else {
    const st = statusOf(m.target);
    if (st && st.kv) {
      const kv = st.kv, mem = (kv.mem || '').split(' ').map(Number), disk = (kv.disk || '').split(' ').map(Number);
      facts.push(['działa', upFor(st)], ['obciążenie', `${(kv.load || '').split(' ')[0]} (${kv.cpus} CPU)`], ['RAM', `${gb(mem[0] - mem[1])} / ${gb(mem[0])} GB`]);
      if (disk[1]) facts.push(['dysk /', `${gd(disk[0])} / ${gd(disk[1])} GB`]);
      if (kv.kernel) facts.push(['jądro', kv.kernel]);
    }
  }
  if (m.product || m.os || !m.skipped) facts.unshift(['system', m.product || m.os || '?']);
  const offC = m.kind === 'CT' && isOff(m);
  if (m.reboot) facts.push(['restart', m.reboot]);
  const pk2 = m.packages || [];
  const hist = (U.hist || []).filter(e => e.name === m.name && e.mkind === m.kind).slice(0, 4);
  const t = m.kind === 'CT' ? 'ct:' + m.id : 'host:' + m.target;
  const mi = m.kind === 'CT' && U.mon && U.mon.items.find(i => i.type === 'lxc' && String(i.id) === String(m.id));
  const live = m.kind !== 'CT' && (statusOf(m.target) || {}).kv; // sprawdzenie mogło się nie udać, zanim maszyna zaczęła odpowiadać
  const ac = offC || m.failed && !live ? { dock: '', svc: '' } : appCols(t, m.key);
  const updCol = () => `<div class="col" style="gap:4px"><div class="lab">Do aktualizacji${pk2.length ? ' · ' + pk2.length : ''}</div>${pk2.length ? `<div class="col" style="gap:2px;font-size:12.5px">${pk2.slice(0, 10).map(p => `<div><span class="mono">${esc(p.name)}</span> <span class="mut mono">${esc(p.old || '(nowy)')} →</span> <span class="mono nv">${esc(p.new)}</span>${/security/i.test(p.src || '') ? ` <span class="pill sec">${I('shield')}</span>` : ''}</div>`).join('')}${pk2.length > 10 ? `<button class="linkbtn" data-act="pkgGo" data-k="${esc(m.key)}">i ${pk2.length - 10} więcej – w Pakietach</button>` : ''}</div>` : m.skipped ? '<span class="mut" style="font-size:12.5px">nie sprawdzano</span>' : m.failed ? `<span class="mut" style="font-size:12.5px">ostatnie sprawdzenie się nie udało</span>` : `<span class="pill ok" style="align-self:flex-start">${I('check')}aktualna</span>`}
      ${(m.removes || []).length ? `<div style="white-space:normal">${removesLine(m)}</div>` : ''}
      ${pk2.length ? restartLine(m) : ''}
      ${imgLines(m)}
      ${(m.errors || []).map(e => `<div class="bad" style="font-size:12.5px;white-space:normal">✗ ${esc(e)}</div>`).join('')}${m.failed && !isView() ? `<button class="btn sm" style="align-self:flex-start" data-act="check" ${busy() ? 'disabled' : ''}>${I('sync', 's')}Sprawdź teraz</button>` : ''}</div>`;
  const histCol = () => `<div class="col" style="gap:4px"><div class="lab">Ostatnie aktualizacje</div>${hist.length ? hist.map(e => `<div style="font-size:12.5px"><span class="mut">${new Date(e.at * 1000).toLocaleString('pl-PL', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' })}</span> · ${e.ok ? pk(e.pkgs.length) : '<span class="bad">błąd</span>'} <span class="mut">${esc(e.pkgs.slice(0, 3).map(p => p.name).join(', '))}${e.pkgs.length > 3 ? '…' : ''}</span></div>`).join('') : `<span class="mut" style="font-size:12.5px">${U.hist ? 'brak w historii Baldura' : spin}</span>`}
      ${m.kind === 'CT' && hasAPI() ? upSnaps(m.id).map(s => `<div class="row" style="gap:8px;font-size:12.5px" data-key="${esc(s)}"><span class="mut">migawka sprzed aktualizacji</span><span data-nt>${snapWhen(s)}</span>${undoBtn(m.id, m.name, s)}</div>`).join('') : ''}</div>`;
  if (onCard === 'parts') return { facts, upd: () => `<div class="col" style="gap:14px">${updCol()}${histCol()}</div>`, ac, n: m.count > 0 ? m.count : '' };
  return `<div class="rdet${ac.dock ? ' d4' : ''}">
    <div class="col" style="gap:4px"><div class="lab">Stan</div><div class="facts">${facts.map(([k, v]) => `<span class="mut">${esc(k)}</span><span>${esc(String(v))}</span>`).join('')}</div>${onCard ? '' : tagPills(m.kind === 'CT' ? mi && mi.tags : hostTags(m.target))}</div>
    ${ac.dock ? `<div class="col apcol">${ac.dock}</div>` : ''}<div class="col apcol">${ac.svc}</div>
    <div class="col" style="gap:14px">${updCol()}${histCol()}</div>
    <div class="rbtns">${offC ? (hasAPI() ? `<button class="btn sm start" data-act="offStart" data-kind="lxc" data-id="${esc(m.id)}" data-name="${esc(m.name)}" ${pendingFor({ kind: 'lxc', id: m.id }) ? 'disabled' : ''}>${I('play', 's')}Uruchom</button>` : '') : onCard ? '' : `${S.shell ? `<button class="btn sm" data-act="termOpen" data-t="${esc(t)}">${I('term', 's')}Terminal</button>` : ''}<button class="btn sm" data-act="diskOpen" data-t="${esc(t)}" data-n="${esc(m.name)}">${I('pie', 's')}Mapa dysku</button>`}${offC ? '' : `<button class="btn sm" data-act="spGo" data-t="${esc(t)}" title="Otwiera Sieć i od razu mierzy łącze tej maszyny do Internetu (ok. pół minuty)" ${S.speed && S.speed.running ? 'disabled' : ''}>${I('gauge', 's')}Test prędkości</button>`}${onCard ? '' : hasAPI() && (m.kind === 'CT' || m.kind === 'PVE') ? `<button class="btn sm" data-act="openGuest" data-kind="${m.kind === 'CT' ? 'lxc' : 'node'}" data-id="${esc(m.kind === 'CT' ? m.id : 0)}" data-name="${esc(m.name)}">${I('pulse', 's')}Karta maszyny</button>` : m.kind === 'PBS' || m.kind === 'HOST' ? `<button class="btn sm" data-act="openGuest" data-kind="host" data-id="0" data-t="${esc(m.target)}" data-name="${esc(m.name)}">${I('pulse', 's')}Karta maszyny</button>` : ''}${m.count > 0 && !m.failed && !m.skipped ? `<button class="btn sm go" data-act="upgradeOne" data-k="${esc(m.key)}" ${busy() ? 'disabled' : ''}>${I('up', 's')}Aktualizuj ${esc(m.name)}</button>` : ''}</div>
  </div>`;
}
function viewA() {
  const t = totals(), b = busy(), sel = selection();
  const open = store.get('baldur-tabela') !== '0';
  const needs = m => m.count > 0 || m.failed || m.reboot || (m.warn || []).length || (m.removes || []).length;
  const shown = open ? machines() : machines().filter(needs);
  const quiet = machines().length - shown.length;
  const rows = shown.map(m => {
    const can = m.count > 0 && !m.failed && !m.skipped;
    const ro = U.rowOpen && U.rowOpen[m.key];
    return `<tr class="${can ? '' : 'off'} ${sel.has(m.key) && can ? 'picked' : ''} rowclick ${ro ? 'ropen' : ''}" data-key="${esc(m.key)}" data-act="rowOpen" data-k="${esc(m.key)}" tabindex="0" aria-expanded="${ro ? 'true' : 'false'}" title="Kliknij, żeby zobaczyć szczegóły">
      <td><input type="checkbox" data-act="sel" data-k="${esc(m.key)}" ${sel.has(m.key) && can ? 'checked' : ''} ${can && !b ? '' : 'disabled'} aria-label="Zaznacz ${esc(m.name)}"></td>
      <td>${kindPill(m)}</td><td>${hasAPI() && (m.kind === 'CT' || m.kind === 'PVE') ? `<button class="linkbtn" data-act="openGuest" data-kind="${m.kind === 'CT' ? 'lxc' : 'node'}" data-id="${esc(m.kind === 'CT' ? m.id : 0)}" data-name="${esc(m.name)}" title="Historia, zasilanie, migawki, backupy"><b>${esc(m.name)}</b></button>` : `<b>${esc(m.name)}</b>`}</td>
      <td class="mut" title="${esc(m.product || m.os)}">${esc(m.product || osShort(m.os))}</td>
      <td style="white-space:normal"><span class="stp">${statePills(m)}${(n => n ? ` <span class="pill vio" title="nowsze obrazy Dockera – szczegóły po kliknięciu wiersza">${I('box')}<span>obrazy:</span> ${n}</span>` : '')(imgNew(m).length)}</span></td>
      <td>${m.reboot ? `<button class="pill sec" data-act="reboot" data-k="${esc(m.key)}" title="${esc(m.reboot)}">${I('rot')}restart · ${esc(m.reboot.startsWith('kernel') ? 'jądro' : 'pakiety')}</button>` : '<span class="dim">–</span>'}</td>
      <td class="mut">${ago(lastApt(m))} <span class="rchev">${I(ro ? 'chevl' : 'chevr', 's')}</span></td></tr>`
      + (ro ? `<tr class="rowdet" data-key="${esc(m.key)}-det"><td></td><td colspan="6">${rowDetail(m)}</td></tr>` : '')
      + ((m.removes || []).length ? `<tr data-key="${esc(m.key)}-rm"><td></td><td colspan="6" style="white-space:normal">${removesLine(m)}</td></tr>` : '')
      + m.warn.map(w => `<tr><td></td><td colspan="6" class="sec" style="white-space:normal">! ${esc(w)}</td></tr>`).join('');
  }).join('') + (quiet ? `<tr class="off" data-key="quiet"><td></td><td colspan="6"><button class="pill ok big" data-act="tbl" data-v="1">${I('check')}${mach(quiet)} ${plural(quiet, 'aktualna', 'aktualne', 'aktualnych')} – pokaż</button></td></tr>` : '');
  const vms = (S.vms || []).map(v => esc(v.name)).join(', ');
  const n = sel.size;
  const picked = upgradable().filter(m => sel.has(m.key)).map(m => m.name);
  return `<div class="top"><h1>Aktualizacje</h1>${headPills()}<div class="grow"></div>
      ${logBtn()}<button class="btn" data-act="refresh" ${S.refreshing ? 'disabled' : ''} title="Stan maszyn: RAM, dysk, temperatury, opóźnienia – bez sprawdzania aktualizacji">${S.refreshing ? spin : I('pulse')}Odśwież stan</button>
      <button class="btn" data-act="check" ${b ? 'disabled' : ''} title="Sprawdź, co jest do aktualizacji (apt update na wszystkich maszynach)">${I('sync')}${S.lastTime ? 'Sprawdź aktualizacje' : 'Sprawdź'}</button></div>
    ${checkBanner()}${tiles(t)}
    ${machines().length ? `<section class="card" style="padding:6px 8px 14px" aria-label="Maszyny">
      <div class="scroll"><table class="mtbl"><thead><tr><th style="width:34px"><input type="checkbox" data-act="selAll" ${n && n === upgradable().length ? 'checked' : ''} ${b || !upgradable().length ? 'disabled' : ''} aria-label="Zaznacz wszystkie"></th>
        <th style="width:70px"></th><th>Maszyna</th><th>System</th><th>Aktualizacje</th><th>Restart</th><th><span style="display:flex;align-items:center;gap:10px">Ostatnio apt<span class="grow"></span><button class="btn sm" data-act="tbl" data-v="${open ? '0' : '1'}" title="${open ? 'Zwiń: zostają tylko maszyny, które czegoś wymagają' : 'Pokaż wszystkie maszyny'}">${I('chev', 's').replace('class="i s"', `class="i s" style="transform:rotate(${open ? 180 : 0}deg)"`)}${open ? 'Zwiń' : 'Rozwiń'}</button></span></th></tr></thead><tbody>${rows}</tbody></table></div>
      <div class="row" style="padding:14px 10px 0"><span class="mut" style="font-size:12.5px">${picked.length ? 'Zaznaczone: ' + esc(picked.join(', ')) + ' · ' : ''}${isView() ? '' : 'kolejność: kontenery → inne hosty → PBS → host PVE' + (S.cfg.Snapshot === '1' ? ' · snapshot przed każdym kontenerem' : '')}${vms ? (isView() ? '' : ' · ') + 'maszyny wirtualne pomijane: ' + vms : ''}</span><div class="grow"></div>
        <button class="btn" data-act="view" data-v="pakiety" ${t.pk ? '' : 'disabled'}>Pokaż pakiety</button>
        <button class="btn go" data-act="upgradeSel" ${b || !n ? 'disabled' : ''}>${I('up')}Aktualizuj zaznaczone (${n})</button></div>
    </section>` : ''}
    <section aria-label="Stan maszyn"><div class="row" style="margin-bottom:10px"><span class="lab">Stan maszyn</span><span class="mut" style="font-size:13px">${S.refreshing ? spin + ' odświeżam…' : S.statusTime ? 'z ' + hhmm(S.statusTime) : ''}</span></div>
      <div class="hosts">${S.targets.map(hostMini).join('')}${selfCard()}</div></section>`;
}

// telefon – pulpit jako lista kart
function viewPhone() {
  const t = totals(), b = busy(), sel = selection(), anyUp = machines().some(m => m.count > 0 && !m.failed && !m.skipped);
  const cards = machines().map(m => {
    const can = m.count > 0 && !m.failed && !m.skipped;
    const right = m.failed ? `<span class="pill bad">${I('x')}błąd</span>` : m.skipped ? `<span class="mut" style="font-size:12px">${m.skipped !== 'zatrzymany' ? 'pominięty' : isOff(m) ? 'wyłączona' : 'niesprawdzona'}</span>`
      : m.reboot && !(m.count > 0) ? `<button class="pill sec" data-act="reboot" data-k="${esc(m.key)}">${I('rot')}restart</button>`
      : m.count > 0 ? `<span class="pill up">${I('up')}${m.count}${m.security ? ' · ' + I('shield') + m.security : ''}</span>` : `<span class="pill ok">${I('check')}</span>`;
    const op = m.kind === 'CT' ? `data-kind="lxc" data-id="${esc(m.id)}"` : m.kind === 'PVE' ? 'data-kind="node" data-id="0"' : `data-kind="host" data-id="0" data-t="${esc(m.target)}"`;
    // zaznacza się tylko to, co ma aktualizacje; reszta wierszy otwiera kartę maszyny
    if (!can) return `<div class="mcard" data-key="${esc(m.key)}" data-act="openGuest" ${op} data-name="${esc(m.name)}" role="button" tabindex="0">${anyUp ? '<i class="mcb"></i>' : ''}${kindPill(m)}<b class="grow">${esc(m.name)}</b>${right}</div>`;
    return `<label class="mcard ${sel.has(m.key) ? 'picked' : ''}" data-key="${esc(m.key)}"><input type="checkbox" data-act="sel" data-k="${esc(m.key)}" ${sel.has(m.key) ? 'checked' : ''} ${b ? 'disabled' : ''}>${kindPill(m)}<b class="grow">${esc(m.name)}</b>${right}</label>`;
  }).join('');
  return `${checkBanner()}<section class="tiles" aria-label="Podsumowanie">
      <div class="card tile"><div class="lab">Do akt.</div><div class="v">${t.n}</div></div>
      ${tileTag('bezp', t.sec, t.sec ? 'warn' : '', `<div class="lab ${t.sec ? 'sec' : ''}">Bezp.</div><div class="v ${t.sec ? 'sec' : ''}">${t.sec}</div>`)}
      ${tileTag('restarty', t.reboot, '', `<div class="lab">Restart</div><div class="v ${t.reboot ? 'sec' : ''}">${t.reboot}</div>`)}</section>
    <div class="mcards">${cards || '<div class="card empty">Brak wyników – sprawdź aktualizacje (przycisk na górze).</div>'}</div>
    ${t.n ? `<div class="pbtn"><button class="btn go" data-act="upgradeSel" ${b || !sel.size ? 'disabled' : ''}>${I('up')}Aktualizuj zaznaczone (${sel.size})</button></div>` : ''}`;
}

// temperatury: grupy (procesor, dyski, reszta) – najwyższa w grupie; szczegóły w podpowiedzi
function tempGroups(ts) {
  const g = { cpu: [], nvme: [], disk: [], other: [] };
  for (const t of ts || []) {
    const c = (t.chip || '').toLowerCase();
    if (/coretemp|k10temp|zenpower|cpu_thermal|x86_pkg_temp|soc_thermal|cpu/.test(c)) g.cpu.push(t);
    else if (/nvme/.test(c)) g.nvme.push(t);
    else if (/drivetemp|sata|hdd|ssd/.test(c)) g.disk.push(t);
    else g.other.push(t);
  }
  return [['CPU', g.cpu], ['NVMe', g.nvme], ['dysk', g.disk], ['płyta', g.other]].filter(x => x[1].length)
    .map(([name, list]) => { const top = list.reduce((a, b) => b.c > a.c ? b : a); return { name, top, list }; });
}
function tempLevel(t) {
  const warn = t.crit ? Math.min(t.crit - 15, 80) : 70, bad = t.crit ? t.crit - 5 : 85;
  return t.c >= bad ? 'bad' : t.c >= warn ? 'sec' : 'ok';
}
function tempPills(ts) {
  const gs = tempGroups(ts);
  if (!gs.length) return '';
  return `<div class="row" style="gap:6px">${gs.map(g => `<span class="pill ${tempLevel(g.top)}" title="${esc(g.list.map(t => `${t.chip} ${t.label}: ${t.c.toFixed(1)} °C${t.crit ? ' (próg ' + Math.round(t.crit) + ')' : ''}`).join('\n'))}">${I('temp')}${g.name} ${Math.round(g.top.c)}°</span>`).join('')}</div>`;
}
// karta samego Baldura – czytana lokalnie, bez SSH
function selfCard() {
  const x = S.selfStat;
  if (!x || !isWeb()) return '';
  const mf = x.memTotal ? (x.memTotal - x.memAvail) / x.memTotal : 0, df = x.diskTotal ? x.diskUsed / x.diskTotal : 0;
  return `<div class="card col" data-key="self"><div class="row"><span class="kind">LXC</span><b>${esc(x.host)}</b><span class="pill acc">tu działa Baldur</span><div class="grow"></div></div>
    ${hostLine(x.os, dur(x.uptime), x.load, x.cpus)}
    <div class="col" style="gap:9px">
      <div><div class="stat"><span>RAM</span><span class="mono">${gb(x.memTotal - x.memAvail)} / ${gb(x.memTotal)} GB</span></div>${bar(mf)}</div>
      <div><div class="stat"><span>dysk /</span><span class="mono">${gd(x.diskUsed)} / ${gd(x.diskTotal)} GB</span></div>${bar(df)}</div>
    </div>
    <div class="mut" style="font-size:12.5px">Baldur ${esc(S.version)} · uruchomiony ${dur(x.procUp)} temu · pamięć programu ${Math.round(x.procRss / 1048576)} MB</div></div>`;
}

function rtt(s) {
  if (s.err) return '<span class="pill bad">brak połączenia</span>';
  if (s.stale) return `<span class="pill ghost" title="stan zapamiętany przed restartem Baldura – świeży w drodze">${(S.busyT || {})[s.target] ? spin : ''}stan z ${hhmm(s.at)}</span>`;
  const ms = s.rttMs || 0;
  return `<span class="pill ${ms > 100 ? 'sec' : 'ok'}">● ${ms ? (ms < 10 ? ms.toFixed(1) : Math.round(ms)) + ' ms' : 'połączony'}</span>`;
}

// ---------------------------------------------------------------- B · host i kontenery
function viewB() {
  const pve = pveStatus(), pveM = machines().find(m => m.kind === 'PVE');
  const ups = m => m ? (m.failed ? `<span class="pill bad">błąd</span>` : m.count >= 0 ? statePills(m) : '') : '';
  let html = checkBanner() + `<div class="grid2"><section class="card col" style="gap:16px" aria-label="Host Proxmox VE">`;
  if (pve && !pve.err) {
    const kv = pve.kv, mem = (kv.mem || '').split(' ').map(Number), mf = mem[0] ? (mem[0] - mem[1]) / mem[0] : 0;
    const ld = parseFloat(kv.load) / (+kv.cpus || 1);
    html += `<div class="row"><span class="kind k-PVE">PVE</span><b style="font-size:18px">${esc(kv.hostname)}</b><span class="mut" style="font-size:13px">${esc(kv.product)} · działa ${upFor(pve)}</span><div class="grow"></div>${ups(pveM)} ${rtt(pve)}</div>
      ${pveM && pveM.reboot ? `<div class="row"><span class="pill sec">${I('rot')}restart: ${esc(pveM.reboot)}</span><button class="btn sm" data-act="reboot" data-k="${esc(pveM.key)}">Restart…</button></div>` : ''}
      <div class="grid3"><div><div class="stat"><span>RAM</span><span class="mono">${gb(mem[0] - mem[1])} / ${gb(mem[0])} GB</span></div>${bar(mf)}</div>
      ${(pve.stor || []).slice(0, 1).map(x => `<div><div class="stat"><span>${esc(x.name)}</span><span class="mono">${pct(x.used / x.total)}%</span></div>${bar(x.used / x.total)}</div>`).join('')}
      <div><div class="stat"><span>obciążenie</span><span class="mono">${esc(kv.load.split(' ')[0])} (${esc(kv.cpus)} CPU)</span></div>${bar(ld)}</div></div>
      ${(pve.stor || []).length > 1 ? `<div class="row mut" style="font-size:13px">storage ${pve.stor.slice(1).map(x => `${esc(x.name)} <span class="mono ${barCls(x.used / x.total) === 'b' ? 'bad' : ''}">${pct(x.used / x.total)}%</span>`).join(' · ')}</div>` : ''}
      ${tempPills(pve.temps)}
      <div class="lab">Kontenery na ${esc(kv.hostname)}</div><div class="grid3">`;
    const res = (pve.res || []).filter(r => r.type === 'lxc').sort((a, b) => a.vmid - b.vmid);
    for (const r of res) {
      const m = machines().find(x => x.kind === 'CT' && String(x.id) === String(r.vmid));
      const run = r.status === 'running', u = r.updates;
      const n = m ? m.count : u ? u.n : -1, sec = m ? m.security : u ? u.sec : 0;
      html += `<div class="ct ${sec > 0 ? 'hot' : ''} ${run ? '' : 'off'}" data-key="ct${esc(r.vmid)}">
        <div class="row" style="gap:8px"><span class="dot ${run ? '' : 'off'}"></span><span class="mono mut" style="font-size:13px">${esc(r.vmid)}</span><b>${esc(r.name)}</b></div>
        <div class="mut" style="font-size:13px">${m ? esc(m.os.replace(/ GNU\/Linux/, '').replace(/\s*\(.*\)/, '')) : run ? 'CPU ' + pct(r.cpu) + '% · RAM ' + gb(r.mem) + ' GB' : ''}</div>
        <div class="row" style="gap:6px;font-size:13px">${!run ? '<span class="mut">zatrzymany</span>' : m && m.failed ? `<span class="pill bad" title="${esc(m.errors.join(' | '))}">błąd</span>` : n > 0 ? `<span class="pill up">${I('up')}${n}</span>${sec ? `<span class="pill sec">${I('shield')}${sec}</span>` : ''}` : n === 0 ? `<span class="pill ok">${I('check')}aktualny</span>` : '<span class="mut">–</span>'}
          ${(m && m.reboot) || (u && u.reboot) ? `<button class="pill sec" data-act="reboot" data-k="${esc(m ? m.key : '')}" ${m ? '' : 'disabled'}>${I('rot')}restart</button>` : ''}</div>
        <div class="mut" style="font-size:12px">${m && m.snapshot ? 'snapshot ' + esc(m.snapshot) : u && u.lastApt ? 'apt ' + ago(u.lastApt) : ''}</div></div>`;
    }
    html += `</div>`;
    for (const v of (pve.res || []).filter(r => r.type === 'qemu')) {
      html += `<div class="row mut" style="font-size:13px;padding:10px 12px;border-radius:10px;background:var(--side)"><span class="kind k-VM">VM ${esc(v.vmid)}</span><b style="color:var(--tx2)">${esc(v.name)}</b><span>· maszyna wirtualna – Baldur jej nie aktualizuje</span></div>`;
    }
  } else {
    html += `<div class="row"><span class="kind k-PVE">PVE</span><b>${esc(S.cfg.Pve)}</b><div class="grow"></div>${pve ? rtt(pve) : S.refreshing ? spin : ''}</div>${pve ? `<div class="bad">${esc(pve.err)}</div>` : ''}`;
  }
  html += `</section><div class="col" style="gap:18px">`;
  for (const t of S.targets.filter(t => t !== S.cfg.Pve)) {
    const s = statusOf(t), kind = t === S.cfg.Pbs ? 'PBS' : 'HOST', m = machines().find(x => x.target === t && x.kind === kind);
    const name = (s && s.kv.hostname) || t.replace(/^.*@/, '').replace(/\..*$/, '');
    html += `<section class="card col" data-key="b${esc(t)}"><div class="row"><span class="kind k-${kind}">${kind}</span><b style="font-size:18px">${esc(name)}</b><div class="grow"></div>${s ? rtt(s) : ''}</div>
      ${s && s.err ? `<div class="bad">${esc(s.err)}</div>` : s ? `<div class="mut" style="font-size:13px">${esc(s.kv.product || s.kv.os)}${kind === 'HOST' && !/^root@/.test(t) ? ' · ' + esc(t.split('@')[0]) + ' + sudo dla apt-get' : ''}</div>` : ''}
      <div class="row">${ups(m)}</div>
      ${s && !s.err ? (s.ds || []).map(d => `<div><div class="stat"><span>datastore ${esc(d.name)}</span><span class="mono">${tb(d.used)} / ${tb(d.total)}</span></div>${bar(d.used / d.total)}</div>`).join('') : ''}
      ${s && !s.err ? tempPills(s.temps) : ''}
      ${s && +s.kv.pbstasks ? `<div><span class="pill sec">trwa zadań PBS: ${esc(s.kv.pbstasks)}</span></div>` : ''}
      ${m && m.reboot ? `<div class="row"><span class="pill sec">${I('rot')}restart: ${esc(m.reboot)}</span><button class="btn sm" data-act="reboot" data-k="${esc(m.key)}">Restart…</button></div>` : ''}
      ${m && m.warn.length ? m.warn.map(w => `<div class="sec" style="font-size:13px">! ${esc(w)}</div>`).join('') : ''}
    </section>`;
  }
  html += selfCard() + `<section class="card col" style="font-size:13px;color:var(--tx2);gap:6px"><div class="lab">Kolejność aktualizacji</div><div>1 · kontenery${S.cfg.Snapshot === '1' ? ' (snapshot przed każdym)' : ''}</div><div>2 · inne hosty</div><div>3 · PBS</div><div>4 · host PVE – na końcu</div>
    <div class="row" style="margin-top:6px"><button class="btn sm" data-act="refresh" ${S.refreshing ? 'disabled' : ''}>${S.refreshing ? spin + ' odświeżam' : I('rot', 's') + 'Odśwież stan'}</button><span class="mut">${S.statusTime ? 'stan z ' + hhmm(S.statusTime) : ''}</span></div></section></div></div>`;
  return html;
}

// ---------------------------------------------------------------- C · pulpit kompaktowy
function viewC() {
  const t = totals(), b = busy();
  const items = machines().map(m => `<div class="qitem" data-key="${esc(m.key)}">${kindPill(m)}<b class="grow">${esc(m.name)}</b>${statePills(m)}</div>`).join('');
  return `<div class="top"><h1>Pulpit</h1>${headPills()}<div class="grow"></div>
      ${logBtn()}<button class="btn" data-act="check" ${b ? 'disabled' : ''}>${I('sync')}Sprawdź</button>
      <button class="btn go" data-act="upgradeAll" ${b || !t.n ? 'disabled' : ''}>${I('up')}Aktualizuj wszystko (${t.n})</button></div>
    ${checkBanner()}
    <div class="grid2" style="grid-template-columns:minmax(300px,1fr) minmax(0,2fr)">
      <section class="card col" style="padding:10px;gap:2px" aria-label="Maszyny">${items || '<div class="empty">Brak wyników – Sprawdź</div>'}</section>
      <section class="col" style="gap:14px"><div class="hosts" style="grid-template-columns:1fr">${S.targets.map(hostMini).join('')}${selfCard()}</div></section>
    </div>`;
}

// ---------------------------------------------------------------- linie logu w kolorze
function lineClass(t) {
  const s = t.trim();
  if (/^──|^INFO: starting new backup job/.test(s)) return 'c-head';
  if (/^INFO: Starting Backup of/.test(s)) return 'c-step';
  if (/^INFO: Finished Backup of|^INFO: Backup job finished successfully|^TASK OK/.test(s)) return 'c-ok';
  if (/^WARN/.test(s)) return 'c-warn';
  if (/^▸|^•/.test(s)) return 'c-step';
  if (/✗|^E: |^E:|\berror\b|failed|nie powiódł|nie udało/i.test(s)) return 'c-bad';
  if (/^!|^W: |warning|ostrzeż|Possible missing firmware/i.test(s)) return 'c-warn';
  if (/^(Unpacking|Preparing to unpack|Rozpakowywanie|Przygotowywanie do rozpakowania)/.test(s)) return 'c-unp';
  if (/^(Setting up|Konfigurowanie)/.test(s)) return 'c-set';
  if (/^(Selecting previously unselected|Wybieranie wcześniej niewybranego)|^pakiet .*\(nowy\)/.test(s)) return 'c-new';
  if (/^(Removing|Purging|Usuwanie|Czyszczenie)/.test(s)) return 'c-rm';
  if (/^(Processing triggers|update-initramfs|Running |Przetwarzanie|Generating|run-parts|Created symlink|update-grub|Found)/.test(s)) return 'c-trig';
  if (/^\(Reading database|^\(Odczytywanie|^Reading (package lists|state)|^Building dependency|^(Hit|Get|Ign):|^Fetched|^Pobrano|^Stan:|^Need to get|^After this/.test(s)) return 'c-dim';
  if (/✓|^koniec|zaktualizowano|^zainstalowano/i.test(s)) return 'c-ok';
  if (/^pakiet /.test(s)) return 'c-pkg';
  return '';
}
function splitTime(l) { const m = /^(\d\d:\d\d:\d\d)\s+(.*)$/.exec(l); return m ? [m[1], m[2]] : ['', l]; }
function lineHTML(l, i) {
  const [t, txt] = splitTime(l);
  let body = esc(txt.replace(/^\s{4,}/, '  '));
  const c = lineClass(txt);
  if (c === 'c-pkg' || c === 'c-new') body = body.replace(/→ (\S+)/, '→ <span class="nv">$1</span>');
  return `<div class="ln ${c}" data-key="${i}"><span class="t">${t}</span>${body}</div>`;
}
const legend = `<div class="legend">${[['unp', 'rozpakowanie'], ['set', 'instalacja'], ['new', 'nowy pakiet'], ['rm', 'usuwanie / błąd'], ['warn', 'ostrzeżenie'], ['trig', 'skrypty i triggery']].map(([c, t]) => `<span><i class="c-${c}"></i>${t}</span>`).join('')}</div>`;

// ---------------------------------------------------------------- logi kontenera Dockera na żywo
// Linie trzyma i rysuje ten kod, a nie render(): log bywa długi i szybki, a treść jest obca, więc trafia tylko do textContent.
const CLOG_KEEP = 10000;
const clogFmt = (() => { let k = '', f = null; return t => { const n = LANG + '|' + (S && S.tz || ''); if (n !== k) { k = n; f = new Intl.DateTimeFormat(LOC(LANG), Object.assign({ day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23' }, S && S.tz && S.tz !== 'Local' ? { timeZone: S.tz } : {})); } return t ? f.format(t) : ''; }; })();
const CLOG_COL = ['dim', 'red', 'green', 'yellow', 'blue', 'magenta', 'cyan', 'fg'];
// kolory ANSI: sam kolor tekstu i pogrubienie; pozostałe sekwencje znikają
function clogAnsi(s) {
  const out = []; let cls = '', col = '', bold = false, i = 0, m;
  const re = /\x1b\[([0-9;:?]*)([@-~])|\x1b\][^\x1b]*(?:\x1b\\)?|\x1b./g, add = x => { x = x.replace(/\x1b/g, ''); if (x) out.push([x, cls]); };
  while ((m = re.exec(s))) {
    add(s.slice(i, m.index)); i = re.lastIndex;
    if (m[2] !== 'm') continue;
    const p = (m[1] || '0').split(/[;:]/).map(Number);
    for (let k = 0; k < p.length; k++) {
      const c = p[k];
      if (!c) { col = ''; bold = false; } else if (c === 1) bold = true; else if (c === 22) bold = false; else if (c === 39) col = '';
      else if (c >= 30 && c <= 37) col = CLOG_COL[c - 30]; else if (c >= 90 && c <= 97) col = CLOG_COL[c - 90];
      else if (c === 38 || c === 48) k += p[k + 1] === 5 ? 2 : p[k + 1] === 2 ? 4 : 0;
    }
    cls = (col ? 'a-' + col : '') + (bold ? ' a-b' : '');
  }
  add(s.slice(i));
  return out;
}
const clogText = x => x.a ? '' : x.p.map(p => p[0]).join('');
const clogHit = (c, x) => !c.q || x.a || clogText(x).toLowerCase().includes(c.q);
function clogNode(c, x) {
  const d = document.createElement('div');
  d.className = 'ln' + (x.a ? ' clmark' : '') + (clogHit(c, x) ? '' : ' cloff');
  if (x.a) { d.textContent = x.a > 1 ? T('pominięto linii:') + ' ' + x.a : T('kontener uruchomił się ponownie'); return d; }
  const t = document.createElement('span'); t.className = 't'; t.textContent = clogFmt(x.t); d.append(t);
  for (const [s, cls] of x.p) if (cls) { const e = document.createElement('span'); e.className = cls; e.textContent = s; d.append(e); } else d.append(s);
  return d;
}
const clogEl = () => document.querySelector('.clog');
function clogDown(c, el) { if (c.follow && !c.hold) el.scrollTop = el.scrollHeight; el._top = el.scrollTop; }
function clogAdd(c, l) {
  if (!l.length) return;
  c.buf.push(...l);
  const over = c.buf.length - CLOG_KEEP; if (over > 0) c.buf.splice(0, over);
  const el = clogEl(); if (!el || el._c !== c) return;
  const f = document.createDocumentFragment(); for (const x of l.slice(-CLOG_KEEP)) f.append(clogNode(c, x));
  const h = el.scrollHeight; el.append(f);
  if (over > 0) { const h1 = el.scrollHeight; for (let i = el.childNodes.length - CLOG_KEEP; i > 0; i--) el.firstChild.remove(); if (!c.follow) el.scrollTop -= h1 - el.scrollHeight; }
  clogDown(c, el);
}
// po każdym render(): nowe pole (otwarte, rozwinięte, inna zakładka) dostaje całą treść
function clogMount() {
  const c = U.cl, el = clogEl(); if (!c || !el) return;
  if (el._c !== c) { el._c = c; const f = document.createDocumentFragment(); for (const x of c.buf) f.append(clogNode(c, x)); el.replaceChildren(f); }
  clogDown(c, el);
}
function clogFind(q) {
  const c = U.cl; if (!c) return;
  c.q = q.trim().toLowerCase();
  const el = clogEl(); if (el && el._c === c) { [...el.childNodes].forEach((n, i) => { const x = c.buf[i]; if (x) n.classList.toggle('cloff', !clogHit(c, x)); }); clogDown(c, el); }
  render();
}
const clogStop = c => { if (c && c.id && !c.gone) rawCall('dlogClose', { tid: c.id }).catch(() => {}); };
async function clogOpen(t, name, tail) {
  const old = U.cl; clogStop(old);
  const keep = old && old.t === t && old.name === name ? old : {};
  const c = U.cl = { t, name, tail: tail || +store.get('baldur-clog-ile') || 200, title: '', buf: [], follow: true, q: keep.q || '', started: Date.now() / 1000 };
  U.dockSel = 'clog'; U.dockMin = false; render();
  try {
    const r = await rawCall('dlogOpen', { target: t, name, tail: c.tail });
    if (U.cl !== c) { rawCall('dlogClose', { tid: r.id }).catch(() => {}); return; }
    c.id = r.id; c.title = r.title;
  } catch (e) { c.end = true; c.why = e.message || String(e); if (U.cl === c) render(); return; }
  let from = 0, bad = 0;
  render();
  while (U.cl === c) {
    let r;
    try { r = await rawCall('dlogRead', { tid: c.id, from }); bad = 0; } catch (e) {
      if (++bad > 6) { c.end = c.gone = true; c.why = e.message || String(e); break; }
      await new Promise(ok => setTimeout(ok, 1000 * bad)); continue;
    }
    if (U.cl !== c) return;
    if (r.gone) { c.end = c.gone = true; break; }
    from = r.next;
    const l = (r.lines || []).map(x => x[2] ? { a: 1 } : { t: x[0], p: clogAnsi(x[1]) });
    if (r.lost) l.unshift({ a: r.lost });
    const first = !c.buf.length && l.length; clogAdd(c, l);
    if (r.end) { c.end = true; c.why = r.why; c.state = r.state; c.code = r.code; break; }
    if (first) render();
    if (l.length) await new Promise(ok => setTimeout(ok, 120));
  }
  if (U.cl === c) { if (c.gone && !document.hidden && !c.why) return clogOpen(c.t, c.name, c.tail); render(); }
}
function clogClose() { clogStop(U.cl); U.cl = null; U.clFull = false; if (U.dockSel === 'clog') U.dockSel = ''; render(); }
const clogAll = c => c.buf.filter(x => !x.a && clogHit(c, x)).map(x => (store.get('baldur-clog-czas') ? clogFmt(x.t) + ' ' : '') + clogText(x)).join('\n');
function viewClog(tabs) {
  const c = U.cl, full = U.clFull, min = U.dockMin && !full, ts = !!store.get('baldur-clog-czas');
  const st = !c.end ? (c.id ? '<span class="pill ok">na żywo</span>' : `<span class="pill acc">${spin}łączę…</span>`)
    : c.why ? `<span class="pill bad long">${I('x')}${esc(T(c.why))}</span>` : c.gone ? '<span class="pill ghost">przerwane</span>'
    : c.state === 'removed' ? '<span class="pill bad">kontenera już nie ma</span>' : `<span class="pill ${c.code ? 'bad' : 'ghost'}">${c.code ? `kontener stoi · kod ${c.code}` : 'kontener stoi'}</span>`;
  const n = c.q ? c.buf.filter(x => !x.a && clogHit(c, x)).length : 0;
  return `<section class="jobdock ${min ? 'min' : ''} ${full ? 'full' : ''}" data-key="dockclog" aria-label="Logi kontenera">
    ${full || min ? '' : `<div class="dockgrip" role="separator" aria-orientation="horizontal" tabindex="0" aria-label="Wysokość okienka" title="Przeciągnij, żeby zmienić wysokość. Dwuklik przywraca domyślną."><i></i></div>`}
    ${dockTabs(tabs, 'clog')}
    <div class="dockhead"><b><span>Logi:</span> <span data-nt>${esc(c.name)}</span></b>${st}<span class="mut" style="font-size:12.5px" data-nt>${esc(c.title)}</span><div class="grow"></div>
      ${c.end ? `<button class="btn sm" data-act="clogAgain">${I('rot', 's')}Wznów</button>` : ''}
      <button class="btn sm" data-act="dockMin" title="${min ? 'Rozwiń' : 'Zwiń'}">${I(min ? 'up' : 'down', 's')}<span class="dlab">${min ? 'Rozwiń' : 'Zwiń'}</span></button>
      <button class="btn sm" data-act="bkFull" data-v="clog" title="${full ? 'Do okienka' : 'Pełny ekran'}">${I(full ? 'down' : 'expand', 's')}<span class="dlab">${full ? 'Do okienka' : 'Pełny ekran'}</span></button>
      <button class="btn sm" data-act="bkHide" data-v="clog" title="Zamknij" aria-label="Zamknij">${I('x', 's')}</button></div>
    ${min ? '' : `<div class="termbar dockbar clbar"><input id="clog-q" class="inp" type="search" placeholder="Szukaj w logu" aria-label="Szukaj w logu" value="${esc(c.q)}" autocomplete="off" spellcheck="false" autocapitalize="off">${c.q ? `<span class="pill ghost" data-nt>${n}</span>` : ''}
      <span class="clnum" role="group" aria-label="Ile ostatnich linii" title="Ile ostatnich linii">${[200, 1000, 5000].map(x => `<button class="btn sm ${c.tail === x ? 'on' : ''}" data-act="clogTail" data-v="${x}" aria-pressed="${c.tail === x}" data-nt>${x}</button>`).join('')}</span>
      <div class="grow"></div>${c.follow ? '' : `<button class="btn sm on" data-act="clogDown">${I('down', 's')}Na dół</button>`}
      <button class="btn sm ${ts ? 'on' : ''}" data-act="clogTime" aria-pressed="${ts}">Czas</button>
      <button class="btn sm" data-act="clogCopy" title="Kopiuj">${I('copy', 's')}<span class="dlab">Kopiuj</span></button><button class="btn sm" data-act="clogSave" title="Pobierz">${I('dl', 's')}<span class="dlab">Pobierz</span></button></div>
    ${c.end && !c.buf.length ? '<div class="clnone">log jest pusty</div>' : ''}<div class="term clog ${ts ? '' : 'notime'}" data-own data-nt data-key="clog" tabindex="0"></div>`}
  </section>`;
}
document.addEventListener('input', e => { if (e.target.id === 'clog-q') clogFind(e.target.value); });
document.addEventListener('scroll', e => {
  const el = e.target, c = U.cl; if (!c || !el.classList || !el.classList.contains('clog')) return;
  const top = el.scrollTop, was = el._top || 0, left = el.scrollHeight - top - el.clientHeight; el._top = top;
  if (top < was && left > 2 && c.follow) { c.follow = false; render(); } else if (top > was && left < 30 && !c.follow) { c.follow = true; render(); }
}, true);
for (const [ev, v] of [['mousedown', true], ['touchstart', true], ['mouseup', false], ['touchend', false], ['touchcancel', false]]) addEventListener(ev, e => { if (U.cl && (!v || e.target.closest && e.target.closest('.clog'))) U.cl.hold = v; }, { capture: true, passive: true });
// zamknięta karta: maszyna ma przestać czytać log od razu, a nie dopiero po minucie
addEventListener('pagehide', () => { const c = U.cl; if (c && c.id && !c.gone && isWeb()) { c.gone = c.end = true; try { fetch('/api/dlogClose', { method: 'POST', keepalive: true, headers: { 'X-Baldur': '1', 'Content-Type': 'application/json' }, body: JSON.stringify({ tid: c.id }), credentials: 'same-origin' }); } catch (_) {} } });
for (const ev of ['visibilitychange', 'pageshow']) addEventListener(ev, () => { const c = U.cl; if (c && c.gone && !c.why && !document.hidden) clogOpen(c.t, c.name, c.tail); }, true);

// ---------------------------------------------------------------- usuwanie kontenera
function ctRmOpen() {
  const g = U.guest, m = U.modal = { type: 'ctrm', id: +g.id, name: g.name, backup: true, confirm: '' };
  render();
  call('destroyInfo', { id: m.id }).then(i => { m.info = i; }).catch(e => { m.err = e.message || String(e); }).finally(() => { if (U.modal === m) render(); });
}
function ctRmModal(m) {
  const i = m.info, nm = i && (i.name || String(m.id)), ok = i && !i.deny && !m.busy && !busy() && m.confirm.trim().toLowerCase() === nm.toLowerCase();
  const body = m.err && !i ? '' : !i ? `<div class="mut">${spin} czytam ustawienia…</div>` : i.deny ? `<div class="banner badb">${esc(i.deny)}</div>` : `
      <div><span>Zniknie razem z dyskami:</span> <b class="mono" data-nt>${esc(i.disks.join(', '))}</b></div>
      ${i.snaps ? '<div class="banner">Migawki tego kontenera zostaną usunięte.</div>' : ''}
      ${i.binds.length ? `<div class="mut" style="font-size:12.5px"><span>Katalogi z hosta zostają, jak były:</span> <span class="mono" data-nt>${esc(i.binds.join(', '))}</span></div>` : ''}
      <div class="mut" style="font-size:12.5px">${i.jobs ? 'Kopie zapasowe zostają. Kontener zniknie z zadań kopii.' : 'Kopie zapasowe zostają.'}</div>
      <label class="switch"><input type="checkbox" data-act="ctRmBk" ${m.backup ? 'checked' : ''} ${m.busy ? 'disabled' : ''}> <span>Najpierw ostatnia kopia</span> <span class="mut">·</span> <span class="mut mono" data-nt>${esc(i.store)}</span></label>
      <div class="field"><label for="rm-c"><span>Wpisz nazwę, żeby potwierdzić:</span> <b class="mono" data-nt>${esc(nm)}</b></label><input id="rm-c" class="inp mono" data-act="mval" data-k="confirm" value="${esc(m.confirm)}" autocomplete="off" spellcheck="false" autocapitalize="off"></div>`;
  return `<div class="modal-bg" data-key="ctrm"><section class="modal" role="dialog" aria-modal="true" aria-label="Usuń kontener" style="max-width:520px"><h2><span>Usunąć</span> <span data-nt>CT ${m.id} ${esc(m.name || '')}</span>?</h2>
    <div class="col" style="gap:12px;font-size:13.5px">${body}${m.err ? `<div class="banner badb">${esc(m.err)}</div>` : ''}</div>
    <div class="row" style="justify-content:flex-end"><button class="btn" data-act="close">Anuluj</button><button class="btn danger" data-act="ctRmGo" ${ok ? '' : 'disabled'}>${m.busy ? spin : I('trash')}Usuń kontener</button></div></section></div>`;
}
function ctRmGo() {
  const m = U.modal; if (!m || m.type !== 'ctrm' || m.busy) return;
  m.busy = true; m.err = ''; render();
  rawCall('destroy', { id: m.id, confirm: m.confirm, start: m.backup }).then(() => { if (U.modal === m) U.modal = null; U.dockMin = false; render(); }).catch(e => { m.busy = false; m.err = e.message || String(e); render(); });
}
// karta usuniętego kontenera nie ma już czego pokazać
function ctRmDone() {
  const j = S.job; if (!j || j.kind !== 'destroy' || j.running || !j.ok || U.rmSeen === j.id) return;
  U.rmSeen = j.id;
  if (U.view === 'maszyna' && U.guest && j.queue[0] && String(U.guest.id) === String(j.queue[0].id)) { U.view = 'monitoring'; U.mon = null; }
}

// zakładki okienka na dole, gdy jest więcej niż jedna rzecz
const dockTabs = (tabs, tab) => tabs.length > 1 ? `<div class="docktabs" role="tablist">${tabs.map(x => `<button role="tab" class="${x.k === tab ? 'on' : ''}" aria-selected="${x.k === tab}" data-act="dockSwap" data-v="${esc(x.k)}" data-key="${esc(x.k)}">${x.k === 'clog' ? I('file', 's') : x.j.running ? spin : I(x.j.ok ? 'check' : 'x', 's')}<span>${x.j.titleHTML || esc(x.j.title)}</span></button>`).join('')}</div>` : '';
// ---------------------------------------------------------------- zadanie na żywo
// Przy wielu kopiach jedna pastylka na maszynę zamiast jednej na kopię.
const GRP_MIN = 12;
function taskGroup(j) {
  const tot = j.tot || {}, by = new Map();
  for (const q of j.queue) {
    const k = q.kind + ' ' + q.id; let g = by.get(k);
    if (!g) by.set(k, g = { key: 'g' + k, kind: q.kind, id: q.id, name: q.name, steps: [], log: [], c: { ok: 0, skip: 0, err: 0, run: 0, wait: 0 }, n: 0 });
    const x = q.cnt || 1; g.c[q.state === 'bad' ? 'err' : q.state] += x; g.n += x; for (const l of q.log) g.log.push(l);
  }
  const l = [...by.values()]; for (const g of l) g.n = Math.max(g.n, tot[g.kind + ' ' + g.id] || 0);
  const all = l.reduce((a, g) => a + g.n, 0); if (all <= GRP_MIN) return j;
  const act = j.running ? [...l].reverse().find(g => g.c.wait < g.n) : null, sum = { ok: 0, skip: 0, err: 0 };
  for (const g of l) {
    const c = g.c, d = c.ok + c.skip + c.err; for (const k in sum) sum[k] += c[k];
    g.state = c.err ? 'err' : g === act && d < g.n || c.run ? 'run' : !d ? 'wait' : c.ok ? 'ok' : 'skip';
    g.qn = c.err ? `uszkodzone: ${c.err}` : g.state === 'run' ? `${d} z ${g.n}` : g.n > 1 ? '×' + g.n : '';
    g.note = j.ver && d ? [c.ok && `sprawdzone: ${c.ok}`, c.skip && `pominięte: ${c.skip}`, c.err && `uszkodzone: ${c.err}`].filter(Boolean).map(x => T(x)).join(' · ') : '';
  }
  const p = j.running && j.ppct != null ? j.ppct / 100 : null; // procent podany przez serwer kopii
  return Object.assign({}, j, p != null ? { pct: p } : {}, { queue: l, grp: true, cnt: [sum.ok + sum.skip + sum.err, all], sum });
}
function viewJob(j, dock, tabs, tab) {
  if (j.kind === 'task') j = taskGroup(j);
  if (j.kind === 'restore' && j.running && j.queue[0]) { // Proxmox podaje postęp w logu: „progress 40% (…)”
    const p = /\bprogress (\d+)%/.exec([...j.queue[0].log].reverse().find(l => /\bprogress \d+%/.test(l)) || '');
    if (p) { j.now = +p[1]; j.pct = p[1] / 100; }
  }
  const tk = j.kind === 'task', bk = j.kind === 'backup' || tk; // zadania Proxmoxa i serwera kopii; reszta to zadania Baldura
  if (U.logJob !== j.id) { U.logJob = j.id; U.jobPick = null; U.tkFull = false; logPrefs(); } // nowe zadanie zaczyna od zapamiętanych ustawień
  // sprawdzanie poznaje maszyny po kolei – żeby pasek nie skakał do 100% i z powrotem, liczy się do liczby maszyn z poprzedniego razu
  const done = j.queue.filter(q => q.state !== 'wait' && q.state !== 'run').length;
  const n = j.kind === 'check' && j.running ? Math.max(j.queue.length + (done === j.queue.length ? 1 : 0), U.jobN && U.jobN.id === j.id ? U.jobN.n : 0) : j.queue.length;
  const cur = j.queue.find(q => q.state === 'run') || [...j.queue].reverse().find(q => q.state !== 'wait') || j.queue[0];
  const el = j.running ? Math.floor(Date.now() / 1000 - j.started) : (j.finished - j.started), vo = isView(); // podgląd widzi kolejkę, nie przebieg
  const pick = (U.jobPick && j.queue.find(x => x.key === U.jobPick)) || cur;
  const qic = { ok: I('check'), err: I('x'), run: spin, wait: I('circle'), skip: I('minus') };
  const quiet = x => x && x !== pick && ['ok', 'skip', 'wait'].includes(x.state); // te mogą się chować pod następną, jak klocki domina
  const queue = j.queue.map((x, i) => `<button class="qpill ${x.state} ${x === pick && n > 1 && !(j.grp && !U.tkFull) ? 'pick' : ''} ${!j.grp && quiet(j.queue[i - 1]) ? 'cov' : ''}" style="--ov:${(U.qm || {})[(j.queue[i - 1] || {}).key] || 0}px" data-act="jobPick" data-k="${esc(x.key)}" data-key="${esc(x.key)}" title="${esc(x.note || '')}">${qic[x.state] || ''}${sameName(x) || !x.kind ? '' : `<span class="k">${x.kind === 'CT' ? 'CT ' + esc(x.id) : esc(x.kind)}</span>`}${esc(x.name)}<span class="qn">${j.grp ? (x.qn ? `<span>${esc(x.qn)}</span>` : '') : x.state === 'run' ? '' : x.state === 'wait' ? (x.count > 0 ? '· ' + x.count : '') : x.note ? '· ' + esc(x.note.replace(/\s*✓\s*/g, ' ').trim()) : ''}</span></button>`).join('');
  const stIc = { ok: ['ok', I('check')], run: ['acc', spin], err: ['bad', I('x')] };
  const steps = pick ? pick.steps.map((s, i) => { const [c, ic] = stIc[s.state] || ['ghost', '']; const sec = Math.max(0, ((pick.steps[i + 1] ? 0 : 0))); return `<span class="pill ${c}" data-key="s${i}">${ic}${esc(s.text.replace(/\s*\((apt-get|autoremove)[^)]*\)$/, ''))}</span>`; }).join('') : '';
  const rb = pick && /restart/.test(pick.note || '') ? `<span class="pill sec">${I('rot')}będzie potrzebny restart</span>` : '';
  const all = tk ? !U.tkFull || !pick : U.allLines || !pick;
  const src = tk && (U.tkFull || !j.lines.length) ? (pick && U.tkFull && pick.log.length ? pick.log : j.full) : all ? j.lines : pick.log;
  let lines = src;
  if (U.onlyWarn) lines = lines.filter(l => /c-bad|c-warn|c-step|c-head/.test(lineClass(splitTime(l)[1])));
  U.copyLines = lines;
  const cpBtn = `<button class="btn sm ico" data-act="outCopy" title="Kopiuj" aria-label="Kopiuj" ${lines.length ? '' : 'disabled'}>${I('copy', 's')}</button>`;
  const termTitle = tk && all ? `<b>${j.lines.length && !U.tkFull ? 'Skrót zadania' : 'Pełny log'}</b>` : all ? `<b>Skrót zadania</b>` : `${kindPillQ(pick)}<b>${esc(pick.name)}</b><span class="mut">${pick.state === 'run' ? (tk || j.kind === 'restore' || j.kind === 'destroy' ? 'na żywo' : bk ? 'vzdump · na żywo' : j.kind === 'docker' || j.kind === 'stack' ? 'docker compose · na żywo' : 'apt-get · na żywo') : pick.state === 'wait' ? 'czeka w kolejce' : pick.state === 'skip' ? 'pominięta' : 'zakończone'}</span>`;
  const empty = !lines.length && U.onlyWarn && src.length ? '<div class="ln c-dim"><span class="t"></span>bez błędów i ostrzeżeń</div>' : !lines.length ? `<div class="ln c-dim"><span class="t"></span>${pick && pick.state === 'wait' ? 'czeka w kolejce…' : pick && pick.state === 'skip' ? 'pominięta – ' + esc(pick.note || 'nic do zrobienia') : pick && pick.state !== 'run' ? esc(pick.note || 'bez przebiegu') : 'łączę…'}</div>` : '';
  if (dock) {
    const min = U.dockMin;
    const now = pick && j.running ? `<span class="mut" style="font-size:12.5px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">${esc(pick.name)}${pick.steps.length && j.now == null ? ' · ' + esc(pick.steps[pick.steps.length - 1].text) : ''}</span>` : '';
    const full = bk && U.bkFull;
    return `<section class="jobdock ${j.running ? '' : 'fin'} ${min && !full ? 'min' : ''} ${full ? 'full' : ''} ${tk ? 'tk' : ''}" data-key="dock${esc(tab)}" aria-label="Przebieg zadania">
      ${full || min ? '' : `<div class="dockgrip" role="separator" aria-orientation="horizontal" tabindex="0" aria-label="Wysokość okienka" title="Przeciągnij, żeby zmienić wysokość. Dwuklik przywraca domyślną."><i></i></div>`}
      ${dockTabs(tabs, tab)}
      <div class="dockhead"><b>${bk ? j.titleHTML : esc(j.title)}</b>
        ${j.running ? `<span class="pill acc">${spin}${j.now != null ? j.now + '% · ' : ''}${dur(el)}</span>` : `<span class="pill ${j.ok ? 'ok' : 'bad'}${(j.result || '').length > 70 ? ' long' : ''}">${I(j.ok ? 'check' : 'x')}${esc(T(j.result || '').replace(/\s*✓$/, ''))}</span>`}
        ${j.grp ? (j.running || !j.ver ? `<span class="pill ghost"><span>${j.pct != null ? Math.floor(j.pct * 100) + '%' : `${j.cnt[0]} z ${j.cnt[1]}`}</span></span>` : [['ok', 'ok', 'sprawdzone'], ['skip', 'ghost', 'pominięte'], ['err', 'bad', 'uszkodzone']].filter(x => j.sum[x[0]]).map(x => `<span class="pill ${x[1]}"><span>${x[2]}: ${j.sum[x[0]]}</span></span>`).join('')) : n > 1 ? `<span class="pill ghost">${tk ? `<span>${done} z ${n}</span>` : `${done} z ${machG(n)}`}</span>` : ''}${min && !full ? now : ''}
        <div class="grow"></div>
        ${n ? `<div class="progress" style="width:140px" aria-hidden="true"><i style="width:${Math.round((j.pct != null ? j.pct : j.grp ? j.cnt[0] / j.cnt[1] : done / n) * 100)}%"></i></div>` : ''}
        ${j.running && n > 1 && (j.kind === 'upgrade' || j.kind === 'install' || j.kind === 'tool' || j.kind === 'docker') ? `<button class="btn sm" data-act="stop" ${j.stop ? 'disabled' : ''}>${I('stop', 's')}${j.stop ? 'zatrzymam…' : 'Zatrzymaj po tej'}</button>` : ''}
        ${bk && j.running && !vo && (!tk || j.canStop) ? `<button class="btn sm danger" data-act="bkStop" data-v="${esc(tab)}" ${j.stop ? 'disabled' : ''}>${I('stop', 's')}${j.stop ? 'zatrzymuję…' : 'Zatrzymaj'}</button>` : ''}
        ${!bk && !j.running && needReboot().length ? '<button class="btn sm" data-act="view" data-v="monitoring">Restarty</button>' : ''}
        ${!bk && !vo && !j.running && j.recipe && !(U.view === 'nowy' && U.nc && U.nc.run) ? `<button class="btn sm" data-act="ncResult">Pokaż wynik</button>` : ''}
        ${!bk && !vo && !j.running && ['upgrade', 'install'].includes(j.kind) && hasAPI() && pick && pick.kind === 'CT' && upSnaps(pick.id)[0] ? undoBtn(pick.id, pick.name, upSnaps(pick.id)[0]) : ''}
        ${!bk && !j.running && !j.ok ? `<button class="btn sm" data-act="repOpen">${I('bug', 's')}Zgłoś błąd</button>` : ''}
        ${full ? '' : `<button class="btn sm" data-act="dockMin" title="${min ? 'Rozwiń' : 'Zwiń'}">${I(min ? 'up' : 'down', 's')}<span class="dlab">${min ? 'Rozwiń' : 'Zwiń'}</span></button>`}
        ${bk ? `<button class="btn sm" data-act="bkFull" title="${full ? 'Do okienka' : 'Pełny ekran'}">${I(full ? 'down' : 'expand', 's')}<span class="dlab">${full ? 'Do okienka' : 'Pełny ekran'}</span></button>` : vo ? '' : `<button class="btn sm" data-act="jobFull" title="Pełny ekran">${I('expand', 's')}<span class="dlab">Pełny ekran</span></button>`}
        ${!j.running || j.closable ? `<button class="btn sm" data-act="${bk ? 'bkHide' : 'hideJob'}" data-v="${esc(tab)}" title="Zamknij" aria-label="Zamknij">${I('x', 's')}</button>` : ''}</div>
      ${min && !full ? '' : vo ? (n ? `<div class="queue ${j.grp ? 'grp' : 'dom'}">${queue}</div>` : '') : `${n > 1 || j.grp ? `<div class="queue ${j.grp ? 'grp' : 'dom'}">${queue}</div>` : ''}
      <div class="termbar dockbar">${termTitle}<div class="grow"></div>
        ${tk ? (j.lines.length ? `<button class="btn sm ${U.tkFull ? '' : 'on'}" data-act="tkFull" title="Czytelny opis kroków. Wyłączone: pełny log w oryginale">Skrót</button>` : '') : n ? `<button class="btn sm ${U.allLines ? 'on' : ''}" data-act="allLines" title="Kroki, ostrzeżenia i sprawdzenie adresów całego zadania, bez linii apt. Wyłączone: pełny przebieg wybranej maszyny">Skrót</button>` : ''}
        <button class="btn sm ${U.onlyWarn ? 'on' : ''}" data-act="onlyWarn" title="Ukrywa zwykłe linie; zostają kroki, błędy i ostrzeżenia">Tylko błędy</button>
        ${j.running ? `<button class="btn sm ${U.follow ? 'on' : ''}" data-act="follow" title="Trzyma widok na ostatniej linii; przewinięcie w górę to wstrzymuje, zjazd na dół wznawia">Na bieżąco</button>` : ''}${cpBtn}</div>
      <div class="term follow ${bk && !j.timed ? 'notime' : ''}" data-key="${all ? 'all' + (tk && U.tkFull ? 'f' : '') : esc(pick.key)}">${empty}${lines.map(lineHTML).join('')}${j.running && pick && pick.state === 'run' && !all ? '<div class="ln" data-key="cur"><span class="t"></span><span class="cursor"></span></div>' : ''}</div>`}
    </section>`;
  }
  return `<div class="job">
    <div class="jobhead">${j.running ? '' : backTo('data-act="hideJob"', 'Pulpit')}<h1>${esc(j.title)}</h1>
      ${j.running ? `<span class="pill acc">${spin}trwa · ${dur(el)}</span>` : `<span class="pill ${j.ok ? 'ok' : 'bad'}">${I(j.ok ? 'check' : 'x')}zakończone ${hhmm(j.finished)} · ${dur(el)}</span>`}
      ${n ? `<span class="pill ghost">${done} z ${machG(n)}</span>` : ''}
      <div class="grow"></div>
      ${n ? `<div class="progress hideph" style="width:220px" aria-hidden="true"><i style="width:${Math.round(done / n * 100)}%"></i></div>` : ''}
      ${j.running && n > 1 && (j.kind === 'upgrade' || j.kind === 'install' || j.kind === 'tool' || j.kind === 'docker') ? `<button class="btn" data-act="stop" ${j.stop ? 'disabled' : ''}>${I('stop')}${j.stop ? 'Zatrzymam po tej maszynie…' : 'Zatrzymaj po tej maszynie'}</button>` : ''}
      <button class="btn" data-act="jobDock">${I('down')}Do okienka</button>
      </div>
    ${!j.running ? `<div class="banner ${j.ok ? 'okb' : 'badb'}"><span>${esc(j.result)}</span>${j.ok ? '' : `<div class="grow"></div><button class="btn sm" data-act="repOpen">${I('bug', 's')}Zgłoś błąd</button>`}${needReboot().length ? '<div class="grow"></div><button class="btn sm" data-act="view" data-v="monitoring">Restarty</button>' : ''}</div>` : ''}
    ${steps || rb || (j.running && n) ? `<div class="steps keep dom">${steps}${rb}</div>` : ''}
    ${n ? `<div class="queue dom" aria-label="Kolejka">${queue}</div>` : ''}
    ${vo ? '' : `<section class="termcard" aria-label="Przebieg">
      <div class="termbar">${termTitle}<div class="grow"></div>
        ${n ? `<button class="btn sm ${U.allLines ? 'on' : ''}" data-act="allLines" title="Kroki, ostrzeżenia i sprawdzenie adresów całego zadania, bez linii apt. Wyłączone: pełny przebieg wybranej maszyny">Skrót</button>` : ''}
        <button class="btn sm ${U.onlyWarn ? 'on' : ''}" data-act="onlyWarn" title="Ukrywa zwykłe linie; zostają kroki, błędy i ostrzeżenia">Tylko błędy i ostrzeżenia</button>
        ${j.running ? `<button class="btn sm ${U.follow ? 'on' : ''}" data-act="follow" title="Trzyma widok na ostatniej linii; przewinięcie w górę to wstrzymuje, zjazd na dół wznawia">Przewijaj na bieżąco</button>` : ''}${cpBtn}</div>
      <div class="term follow" data-key="${all ? 'all' : esc(pick.key)}">${empty}${lines.map(lineHTML).join('')}${j.running && pick && pick.state === 'run' && !all ? '<div class="ln" data-key="cur"><span class="t"></span><span class="cursor"></span></div>' : ''}</div>
      ${legend}
    </section>`}</div>`;
}
function kindPillQ(x) { return `<span class="kind k-${esc(x.kind)}">${/^(CT|VM)$/.test(x.kind) && x.id ? x.kind + ' ' + esc(x.id) : esc(x.kind)}</span>`; }

// ---------------------------------------------------------------- pakiety (z wyborem i planem)
const pickKey = (k, n) => k + '\u0001' + n;
function picked(k, n) { return U.pick.has(k) && U.pick.get(k).has(n); }
function setPick(k, n, on) {
  if (!U.pick.has(k)) U.pick.set(k, new Set());
  on ? U.pick.get(k).add(n) : U.pick.get(k).delete(n);
  if (!U.pick.get(k).size) U.pick.delete(k);
  schedulePlan();
}
function pickCount() { let c = 0; for (const s of U.pick.values()) c += s.size; return c; }
function selObj() { const o = {}; for (const [k, s] of U.pick) o[k] = [...s]; return o; }
function schedulePlan() {
  clearTimeout(schedulePlan.t);
  if (!pickCount()) { U.plan = null; return; }
  const key = JSON.stringify(selObj());
  U.plan = { loading: true, key, items: U.plan && U.plan.items };
  schedulePlan.t = setTimeout(() => {
    call('planInstall', { sel: selObj() }).then(items => { if (U.plan && U.plan.key === key) { U.plan = { key, items }; render(); } })
      .catch(e => { if (U.plan && U.plan.key === key) { U.plan = { key, err: e.message || String(e) }; render(); } });
  }, 400);
}

function viewPackages() {
  const ms = machines().filter(m => m.count > 0 && m.packages.length);
  if (!ms.length) return `<div class="top"><h1>Pakiety</h1>${S.lastTime ? `<span class="pill ok">${I('check')}wszystko aktualne</span>` : ''}</div>${S.lastTime ? '' : '<div class="card empty">Najpierw sprawdź aktualizacje.</div>'}${histCard()}`;
  const q = U.pkgQ.toLowerCase(), b = busy();
  const rows = [];
  for (const m of ms) {
    if (U.pkgHost && U.pkgHost !== m.key && !(U.pkgHost === 'CT' && m.kind === 'CT')) continue;
    for (const p of m.packages) {
      if (q && !p.name.toLowerCase().includes(q)) continue;
      if (U.pkgSec && !isSecPkg(p)) continue;
      rows.push({ p, m });
    }
  }
  const src = p => `<span class="pill ${isSecPkg(p) ? 'sec' : 'ghost'}">${isSecPkg(p) ? I('shield') : ''}${esc((p.src || '').replace(/^.*\//, '').replace(/^Debian-Security:.*/, 'security') || '?')}</span>`;
  const ver = p => `<span class="mono mut" style="font-size:12.5px">${esc(p.old || '(nowy)')}</span> <span class="dim">→</span> <span class="mono acc" style="font-size:12.5px">${esc(p.new)}</span>`;
  let body;
  if (U.pkgGroup) {
    const g = new Map();
    for (const r of rows) { const k = r.p.name + '|' + r.p.new; if (!g.has(k)) g.set(k, { p: r.p, on: [] }); g.get(k).on.push(r.m); }
    body = [...g.values()].sort((a, b) => b.on.length - a.on.length || a.p.name.localeCompare(b.p.name)).map(x => {
      const kern = isKernel(x.p.name), all = x.on.every(m => picked(m.key, x.p.name));
      return `<tr class="${kern ? 'kern' : ''} ${all ? 'picked' : ''}" data-key="${esc(x.p.name + '|' + x.p.new)}"><td><input type="checkbox" data-act="pickG" data-n="${esc(x.p.name)}" data-ks="${esc(x.on.map(m => m.key).join('\u0002'))}" ${all ? 'checked' : ''} ${kern || b ? 'disabled' : ''} title="${kern ? 'jądro – tylko z całą aktualizacją' : ''}" aria-label="Wybierz ${esc(x.p.name)}"></td>
        <td class="mono"><b>${esc(x.p.name)}</b></td><td>${ver(x.p)}</td><td>${src(x.p)}</td><td style="white-space:normal;font-size:13px">${x.on.length} · ${esc(x.on.map(m => m.name).join(', '))}</td></tr>`;
    }).join('');
  } else {
    body = rows.map(r => {
      const kern = isKernel(r.p.name), on = picked(r.m.key, r.p.name);
      return `<tr class="${kern ? 'kern' : ''} ${on ? 'picked' : ''}" data-key="${esc(pickKey(r.m.key, r.p.name))}"><td><input type="checkbox" data-act="pick" data-k="${esc(r.m.key)}" data-n="${esc(r.p.name)}" ${on ? 'checked' : ''} ${kern || b ? 'disabled' : ''} title="${kern ? 'jądro – tylko z całą aktualizacją' : ''}" aria-label="Wybierz ${esc(r.p.name)}"></td>
        <td class="mono"><b>${esc(r.p.name)}</b></td><td>${ver(r.p)}</td><td>${src(r.p)}</td><td>${kindPill(r.m)} <span style="font-size:13px">${esc(r.m.name)}</span></td></tr>`;
    }).join('');
  }
  const chip = (v, txt) => `<button class="pill ${U.pkgHost === v ? 'acc' : 'ghost'} big" data-act="pkgHost" data-v="${esc(v)}">${esc(txt)}</button>`;
  const total = ms.reduce((a, m) => a + m.packages.length, 0), secN = ms.reduce((a, m) => a + m.security, 0);
  return `<div class="top"><h1>Pakiety</h1><span class="pill up">${pk(total)} na ${ms.length} ${plural(ms.length, 'maszynie', 'maszynach', 'maszynach')}</span>${secN ? `<span class="pill sec">${I('shield')}${secN} bezpieczeństwa</span>` : ''}<div class="grow"></div>
      <input id="pkgq" class="inp" type="search" placeholder="Szukaj pakietu" value="${esc(U.pkgQ)}" data-act="pkgQ" style="width:220px" aria-label="Szukaj pakietu"></div>
    <div class="row"><div class="chips">${chip('', 'Wszystkie maszyny')}${ms.filter(m => m.kind !== 'CT').map(m => chip(m.key, m.name)).join('')}${ms.some(m => m.kind === 'CT') ? chip('CT', 'kontenery') : ''}</div><div class="grow"></div>
      <button class="pill ${U.pkgSec ? 'sec' : 'ghost'} big" data-act="pkgSec">${I('shield')}Tylko bezpieczeństwa</button><button class="pill ${U.pkgGroup ? 'acc' : 'ghost'} big" data-act="pkgGroup">Grupuj po pakiecie</button></div>
    <div class="${isView() ? '' : 'pkgwrap'}"><section class="card scroll" style="padding:6px 8px"><table class="phc pktbl"><thead><tr><th style="width:34px"></th><th>Pakiet</th><th>Teraz → nowa</th><th>Źródło</th><th>${U.pkgGroup ? 'Maszyny' : 'Maszyna'}</th></tr></thead><tbody>${body || '<tr><td colspan="5" class="mut">nic nie pasuje</td></tr>'}</tbody></table></section>
    ${isView() ? '' : planPanel(ms)}</div>${histCard()}`;
}
// ---------------------------------------------------------------- historia aktualizacji
function histLoad(force) {
  // klucz świeżości: ostatnie sprawdzenie + ostatnie zakończone zadanie (po aktualizacji historia rośnie)
  const key = (S.lastTime || 0) + ':' + (S.job && !S.job.running ? S.job.id : 0);
  if (U.histBusy || (!force && U.hist && U.histAt === key)) return;
  U.histBusy = true;
  call('history').then(h => { U.hist = h || []; }).catch(() => { U.hist = U.hist || []; }).finally(() => { U.histAt = key; U.histBusy = false; render(); });
}
const histSec = e => e.pkgs.filter(p => /security/i.test(p.src || '')).length;
const mKey = e => e.mkind === 'CT' ? 'CT ' + e.id : e.mkind;
function histRows(list) {
  return `${list.map((e, i) => {
    const k = 'h' + e.at + e.name, sec = histSec(e), open = U.histOpen && U.histOpen[k];
    return `<div class="lrow" data-key="${esc(k)}"><span class="mut">${new Date(e.at * 1000).toLocaleTimeString('pl-PL', { hour: '2-digit', minute: '2-digit' })}</span><span>${kindPillQ({ kind: e.mkind, id: e.id })}</span><b>${esc(e.name)}</b>
      <span class="hc">${e.ok ? `<span class="pill ok">${I('up')}${pk(e.pkgs.length)}</span>` : `<span class="pill bad">${I('x')}błąd</span>`}</span><span class="hc">${sec ? `<span class="pill sec">${I('shield')}${sec}</span>` : ''}</span><span class="hc htag">${e.kind === 'install' ? '<span class="pill ghost">wybrane</span>' : ''}${e.sched ? '<span class="pill ghost">z harmonogramu</span>' : ''}</span>
      <span class="mut hpk">${esc(e.pkgs.slice(0, 6).map(p => p.name).join(', '))}${e.pkgs.length > 6 ? ' …' : ''}</span>
      <button class="btn sm" data-act="histOpen" data-k="${esc(k)}">${open ? 'Zwiń' : 'Pakiety'}</button></div>
      ${open ? `<div class="hdet" data-key="${esc(k)}d">${e.pkgs.map(p => `<div><span class="mono">${esc(p.name)}</span> <span class="mut mono">${esc(p.old || '(nowy)')} → </span><span class="mono nv">${esc(p.new)}</span>${/security/i.test(p.src || '') ? ` <span class="pill sec">${I('shield')}</span>` : ''}</div>`).join('')}</div>` : ''}`;
  }).join('')}`;
}
function histCard() {
  histLoad();
  const h = U.hist;
  if (!h) return `<section class="card col"><div class="lab">Historia aktualizacji</div><div class="mut">${spin} wczytuję…</div></section>`;
  if (!h.length) return `<section class="card col"><div class="lab">Historia aktualizacji</div><div class="mut" style="font-size:13px">jeszcze nic nie aktualizowano przez Baldura</div></section>`;
  const days = [];
  for (const e of h.slice(0, U.histN || 60)) {
    const d = new Date(e.at * 1000).toLocaleDateString('pl-PL', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' });
    if (!days.length || days[days.length - 1].d !== d) days.push({ d, l: [] });
    days[days.length - 1].l.push(e);
  }
  const tot = h.reduce((a, e) => a + (e.ok ? e.pkgs.length : 0), 0);
  return `<section class="card col" style="gap:10px"><div class="row"><div class="lab">Historia aktualizacji</div><span class="mut" style="font-size:12.5px">${pk(tot)} w ${h.length} ${plural(h.length, 'aktualizacji', 'aktualizacjach', 'aktualizacjach')}</span></div>
    <div class="lgrid hist" style="grid-template-columns:auto auto auto auto auto auto minmax(0,1fr) auto">${days.map(g => `<div class="hday" data-key="d${esc(g.d)}">${esc(g.d)}</div>${histRows(g.l)}`).join('')}</div>
    ${h.length > (U.histN || 60) ? `<button class="btn sm" data-act="histMore" style="align-self:flex-start">Starsze (${h.length - (U.histN || 60)})</button>` : ''}</section>`;
}


function planPanel(ms) {
  const n = pickCount();
  const kernels = ms.filter(m => m.packages.some(p => isKernel(p.name))).map(m => m.name);
  const kernNote = kernels.length ? `<div class="banner" style="font-size:12.5px">Jądro (${esc(kernels.join(', '))}) zostaje na później – nowe jądro zawsze z całą aktualizacją, nie pojedynczo.</div>` : '';
  if (!n) return `<aside class="card plan"><div class="row"><b>Zainstaluj wybrane</b></div><div class="mut" style="font-size:13px" data-hint>Zaznacz pakiety po lewej. Baldur najpierw sprawdzi na sucho (<span class="mono">apt-get -s install --only-upgrade</span>), co jeszcze trzeba dociągnąć jako zależności – i dopiero wtedy zapyta.</div>${kernNote}</aside>`;
  const p = U.plan || {};
  let inner = '';
  if (p.err) inner = `<div class="bad" style="font-size:13px">${esc(p.err)}</div>`;
  else if (p.items) {
    inner = p.items.map(it => {
      const sel = new Set(it.selected), deps = it.pkgs.filter(x => !sel.has(x.name));
      return `<div class="pm" data-key="${esc(it.key)}"><div class="row" style="gap:7px">${kindPillQ(it)}<b>${esc(it.name)}</b><span class="mut" style="font-size:12.5px">· ${it.selected.length} ${plural(it.selected.length, 'wybrany', 'wybrane', 'wybranych')}</span></div>
        <div class="mono" style="font-size:12px">${esc(it.selected.join(', '))}</div>
        ${deps.map(d => `<div class="mono dep" style="font-size:12px">+ zależność: ${esc(d.name)} <span class="mut">${esc(d.new)}</span></div>`).join('')}
        ${it.pkgs.length < it.selected.length && !it.error ? `<div class="sec" style="font-size:12px">apt nie zaktualizuje części wybranych (już aktualne albo zablokowane)</div>` : ''}
        ${it.warn.map(w => `<div class="sec" style="font-size:12px">! ${esc(w)}</div>`).join('')}
        ${it.error ? `<div class="bad" style="font-size:12px">${esc(it.error)}</div>` : ''}</div>`;
    }).join('');
  }
  const totalInst = p.items ? p.items.reduce((a, it) => a + it.pkgs.length, 0) : 0;
  const bad = p.err || (p.items && p.items.some(it => it.error));
  const machinesN = p.items ? p.items.length : U.pick.size;
  return `<aside class="card plan"><div class="row"><b>Zainstaluj wybrane</b><span class="pill acc">${n} ${plural(n, 'zaznaczony', 'zaznaczone', 'zaznaczonych')}</span><div class="grow"></div>${p.loading ? `<span class="mut" style="font-size:12.5px">${spin} sprawdzam zależności…</span>` : ''}</div>
    <div class="mut" style="font-size:12.5px" data-hint>Plan na sucho z list z ostatniego sprawdzenia – nic jeszcze nie zmienia.</div>
    <div>${inner}</div>${kernNote}
    ${p.items ? `<div class="mut" style="font-size:12px">Razem: ${pk(totalInst)} na ${machL(machinesN)}${S.cfg.Snapshot === '1' && p.items.some(it => it.kind === 'CT') ? ' · snapshot przed kontenerem' : ''}</div>` : ''}
    <div class="row" style="justify-content:flex-end"><button class="btn" data-act="pickClear">Wyczyść</button><button class="btn go" data-act="install" ${p.loading || bad || !p.items || !totalInst || busy() ? 'disabled' : ''}>${I('dl')}Zainstaluj ${p.items ? pk(totalInst) : ''}</button></div></aside>`;
}

// ---------------------------------------------------------------- monitoring (karta; odpytuje co 10 s, tylko gdy otwarta)
function monPoll(force) {
  if (!['monitoring', 'maszyna', 'siec', 'pulpit'].includes(U.view) || document.visibilityState === 'hidden') return;
  if (U.monBusy) { if (force) U.monAgain = true; return; }
  if (!force && U.mon && Date.now() - U.monAt < 9500) return;
  U.monBusy = true;
  const wan = U.view === 'pulpit' && S.cfg.Layout === 'nabrzeze' && !isPhone(); // ping tylko tam, gdzie widać LCD
  call('monitor', { kind: wan ? 'wan' : '' }).then(r => { U.mon = r; U.monErr = ''; if (r && r.items.some(x => x.backup)) bkProbe(); }).catch(e => { U.monErr = e.message || String(e); })
    .finally(() => { U.monBusy = false; U.monAt = Date.now(); if (force || ['monitoring', 'siec', 'pulpit'].includes(U.view)) render(); if (U.toReb) toReboots(true); if (U.monAgain) { U.monAgain = false; monPoll(true); } });
}
const rateFmt = b => b >= 1048576 ? (b / 1048576).toFixed(1) + ' MB/s' : b >= 1024 ? Math.round(b / 1024) + ' KB/s' : Math.round(b) + ' B/s';
// para szybkości jedną jednostką: „18 / 6 KB/s”
// przeglądarka i system z nagłówka User-Agent, po ludzku
function uaShort(ua) {
  ua = ua || '';
  const br = /Edg\//.test(ua) ? 'Edge' : /OPR\//.test(ua) ? 'Opera' : /Firefox\//.test(ua) ? 'Firefox' : /Chrome\//.test(ua) ? 'Chrome / Brave' : /Safari\//.test(ua) ? 'Safari' : '';
  const os = /Android/.test(ua) ? 'Android' : /iPhone|iPad/.test(ua) ? 'iOS' : /Windows/.test(ua) ? 'Windows' : /Mac OS X/.test(ua) ? 'macOS' : /Linux/.test(ua) ? 'Linux' : '';
  return br || os ? [br, os].filter(Boolean).join(' · ') : ua.slice(0, 60);
}
const rateTxt = (a, b) => rate2(a, b).replace(/<[^>]+>/g, '');
function rate2(a, b) {
  const m = Math.max(a, b), [d, u] = m >= 1048576 ? [1048576, 'MB/s'] : m >= 1024 ? [1024, 'KB/s'] : [1, 'B/s'];
  const f = v => d === 1048576 ? (v / d).toFixed(1) : Math.round(v / d);
  return `${f(a)} <span class="dim">/</span> ${f(b)} <span class="dim">${u}</span>`;
}
// wykresik: linia + wypełnienie; max – górna granica skali (np. 1 dla CPU)
function spark(vals, max, cls) {
  const w = 120, h = 30, n = vals.length;
  if (n < 2) return `<svg class="spark" viewBox="0 0 ${w} ${h}" aria-hidden="true"></svg>`;
  const top = Math.max(max || 0, ...vals, 1e-9);
  const pts = vals.map((v, i) => [(i / (n - 1)) * w, h - 2 - (v / top) * (h - 4)]);
  const line = pts.map((p, i) => (i ? 'L' : 'M') + p[0].toFixed(1) + ' ' + p[1].toFixed(1)).join('');
  return `<svg class="spark ${cls}" viewBox="0 0 ${w} ${h}" preserveAspectRatio="none" aria-hidden="true"><path class="a" d="${line}L${w} ${h}L0 ${h}Z"/><path class="l" d="${line}"/></svg>`;
}
// układ Monitoringu – każde urządzenie swój (kafle: do 6 w rzędzie; wiersze: maszyna w jednej linii)
function monLay() { const v = store.get('baldur-mon-uklad'); return ['wiersze', 'siatka', 'siatka2', 'siatka3'].includes(v) && innerWidth > 720 ? v : 'kafle'; } // na telefonie wiersze się nie mieszczą
// pulpit D: domki na górze (stan z Monitoringu, odświeżany co 10 s, gdy pulpit jest otwarty)
function nabPulpit() {
  if (!U.mon && !U.monBusy && !U.monErr) setTimeout(() => monPoll(true), 0);
  if (!U.mon) return `<section class="quay"><div class="qkey" style="background:none;padding:22px">${U.monErr ? esc(U.monErr) : spin + ' wczytuję stan maszyn…'}</div></section>`;
  const items = U.mon.items;
  return quay(items.filter(x => x.type === 'node'), items.filter(x => x.type !== 'node'));
}
// ---------------------------------------------------------------- Nabrzeże: tło z pogody i pory dnia, ruch sieciowy
// Pogoda: Open-Meteo (bez klucza), pytane z przeglądarki co 15 min; położenie z przeglądarki, zaokrąglone do ~1 km.
// Bez zgody na położenie albo bez sieci zostaje sama pora dnia z zegara.
const WXK = { on: 'baldur-tlo', loc: 'baldur-polozenie', data: 'baldur-pogoda', net: 'baldur-ruch' };
const QUAYK = 'baldur-nabrzeze', quaySmall = () => store.get(QUAYK) === 'pasek';
const wxOn = () => store.get(WXK.on) !== '0', netOn = () => store.get(WXK.net) !== '0';
const wxJSON = k => { try { return JSON.parse(store.get(k) || 'null'); } catch (_) { return null; } };
function wxLocate(manual) {
  if (!navigator.geolocation) { if (manual) toast('Ta przeglądarka nie podaje położenia'); store.set(WXK.loc, JSON.stringify({ no: 1 })); return; }
  U.wxAsking = true;
  navigator.geolocation.getCurrentPosition(p => {
    U.wxAsking = false;
    store.set(WXK.loc, JSON.stringify({ lat: +p.coords.latitude.toFixed(2), lon: +p.coords.longitude.toFixed(2) }));
    store.set(WXK.data, ''); wxFetch(); render();
  }, e => { U.wxAsking = false; store.set(WXK.loc, JSON.stringify({ no: 1 })); if (manual) toast('Przeglądarka nie podała położenia' + (e && e.code === 1 ? ' – brak zgody (zmień w ustawieniach strony)' : '')); render(); },
  { maximumAge: 3600000, timeout: 15000 });
}
function wxFetch() {
  const loc = wxJSON(WXK.loc);
  if (!loc || loc.no || U.wxBusy) return;
  U.wxBusy = true;
  fetch(`https://api.open-meteo.com/v1/forecast?latitude=${loc.lat}&longitude=${loc.lon}&current=weather_code,temperature_2m&daily=sunrise,sunset&timeformat=unixtime&timezone=auto&forecast_days=1`)
    .then(r => { if (!r.ok) throw new Error('HTTP ' + r.status); return r.json(); })
    .then(j => { store.set(WXK.data, JSON.stringify({ at: Date.now(), code: j.current.weather_code, temp: j.current.temperature_2m, rise: j.daily.sunrise[0], set: j.daily.sunset[0] })); })
    .catch(() => { const d = wxJSON(WXK.data) || {}; d.at = Date.now() - 10 * 60000; store.set(WXK.data, JSON.stringify(d)); }) // ponów za 5 min
    .finally(() => { U.wxBusy = false; render(); });
}
const WXNAME = { pogodnie: 'pogodnie', troche: 'trochę chmur', chmury: 'pochmurno', mgla: 'mgła', deszcz: 'deszcz', snieg: 'śnieg', burza: 'burza' };
const wxKind = c => c == null ? 'pogodnie' : c <= 1 ? 'pogodnie' : c === 2 ? 'troche' : c === 3 ? 'chmury' : c <= 48 ? 'mgla' : (c >= 71 && c <= 77) || c === 85 || c === 86 ? 'snieg' : c >= 95 ? 'burza' : 'deszcz';
// wxNow – { t: swit|dzien|zmierzch|noc, w: rodzaj pogody, temp, known }
function wxNow() {
  if (U.wxForce) return U.wxForce;
  if (!wxOn()) return null;
  const loc = wxJSON(WXK.loc), d = wxJSON(WXK.data);
  if (!loc && !U.wxAsking && !U.wxAsked) { U.wxAsked = true; setTimeout(() => wxLocate(false), 0); }
  if (loc && !loc.no && (!d || Date.now() - (d.at || 0) > 15 * 60000)) setTimeout(wxFetch, 0);
  const now = new Date(), s = now.getTime() / 1000, day0 = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime() / 1000;
  // wschód i zachód z Open-Meteo, jeśli dzisiejsze; inaczej z grubsza z zegara
  const fresh = d && d.rise && d.rise >= day0 && d.rise < day0 + 86400;
  const rise = fresh ? d.rise : day0 + 7 * 3600, set = fresh ? d.set : day0 + 17 * 3600, m = 40 * 60;
  const t = Math.abs(s - rise) <= m ? 'swit' : Math.abs(s - set) <= m ? 'zmierzch' : s > rise && s < set ? 'dzien' : 'noc';
  const known = d && d.code != null && Date.now() - (d.at || 0) < 3 * 3600000;
  return { t, w: known ? wxKind(d.code) : 'pogodnie', temp: known ? d.temp : null, known, moon: moonPhase(now.getTime()), south: !!(loc && loc.lat < 0) };
}
// faza księżyca z daty (miesiąc synodyczny od nowiu 6.01.2000 18:14 UTC): 0 = nów, 0,5 = pełnia
const moonPhase = (ms) => { const p = ((ms / 86400000 - 10962.7597) / 29.530588853) % 1; return p < 0 ? p + 1 : p; };
const MOONNAME = ['nów', 'przybywający sierp', 'pierwsza kwadra', 'przybywający garb', 'pełnia', 'ubywający garb', 'ostatnia kwadra', 'ubywający sierp'];
const moonName = p => MOONNAME[Math.round(p * 8) % 8];
// tarcza: oświetlona część to półkole plus elipsa terminatora; na półkuli północnej przybywa od prawej, na południowej odwrotnie
function moonSvg(p, south) {
  const r = 17, k = Math.cos(2 * Math.PI * p), rx = Math.abs(k) * r, wax = p < 0.5, flip = wax === !!south;
  const lit = `M20 ${20 - r}A${r} ${r} 0 0 1 20 ${20 + r}A${rx.toFixed(2)} ${r} 0 0 ${k > 0 ? 0 : 1} 20 ${20 - r}Z`;
  return `<svg class="wmoon" viewBox="0 0 40 40"><circle cx="20" cy="20" r="${r}" fill="#f1efe4" opacity=".13"/><path d="${lit}" fill="#f1efe4"${flip ? ' transform="translate(40,0) scale(-1,1)"' : ''}/></svg>`;
}
// warstwa nieba nad domkami (same CSS-y; kolejność: gwiazdy, słońce/księżyc, chmury, opad, mgła, błysk)
function wxLayer(x) {
  if (!x) return '';
  const clearish = x.w === 'pogodnie' || x.w === 'troche' || x.w === 'snieg', n = { pogodnie: 0, troche: 2, mgla: 2, snieg: 3, chmury: 5, deszcz: 5, burza: 6 }[x.w];
  let h = '';
  if (x.t === 'noc' && clearish) h += '<i class="wstars"></i>';
  if (x.w === 'pogodnie' || x.w === 'troche') h += x.t === 'noc' ? moonSvg(x.moon, x.south) : '<i class="wsun"></i>';
  else if (x.t === 'noc' && (x.w === 'chmury' || x.w === 'snieg')) h += moonSvg(x.moon, x.south).replace('wmoon', 'wmoon dim'); // prześwituje zza chmur
  for (let k = 0; k < n; k++) h += `<i class="wcloud" style="top:${58 + k * 19 % 58}px;animation-duration:${70 + k * 23}s;animation-delay:${-k * 31}s;scale:${(0.8 + k % 3 * 0.25).toFixed(2)}"></i>`;
  if (x.w === 'deszcz' || x.w === 'burza') h += '<i class="wrain"></i>';
  if (x.w === 'snieg') h += '<i class="wsnow"></i><i class="wsnow b"></i>';
  if (x.w === 'mgla') h += '<i class="wfog"></i>';
  if (x.w === 'burza') h += '<i class="wflash"></i>';
  return `<div class="qwx" aria-hidden="true">${h}</div>`;
}
// ruch sieciowy: kropki pod chodnikiem od szafy ze switchem do drzwi domku i z powrotem; liczba w skali logarytmicznej.
// sc = podział sceny: tot – szerokość w kolumnach, at(i) – środek domku i, sw i pve – środki szafy i domu hosta (wszystko w kolumnach)
const netDots = r => r < 2048 ? 0 : Math.min(5, 1 + Math.floor(Math.log10(r / 2048)));
function netLane(n, all, sc, any) {
  let h = '';
  const pc = v => (v / sc.tot * 100).toFixed(2) + '%';
  const mk = (c, cls, x, to) => {
    const dur = (2 + 8 * Math.abs(x - to) / sc.tot) / (1 + c * 0.22);
    for (let k = 0; k < c; k++) h += `<i class="${cls}" style="--x:${pc(x)};--o:${pc(to)};animation-duration:${dur.toFixed(2)}s;animation-delay:${(-k * dur / c).toFixed(2)}s"></i>`;
  };
  all.forEach((m, i) => {
    if (m.status !== 'running' || !m.now) return;
    if (netOn()) { mk(netDots(m.now.netIn || 0), 'pin', sc.at(i), sc.sw); mk(netDots(m.now.netOut || 0), 'pout', sc.at(i), sc.sw); }
    if (any && (m.backup || (pendingFor({ kind: m.type, id: m.id }) || {}).label === ACT_LABEL.backup)) mk(3, 'pbak', sc.at(i), sc.pve);
  });
  if (n && netOn()) { mk(netDots(n.now.netIn || 0), 'pin', sc.pve, sc.sw); mk(netDots(n.now.netOut || 0), 'pout', sc.pve, sc.sw); }
  return h || netOn() ? `<div class="qlane" aria-hidden="true">${h}</div>` : '';
}
// retro LCD z opóźnieniem WAN: zielony – dobrze, bursztynowy – od 50 ms, czerwony z kreskami – brak Internetu, zgaszony – nie zmierzono
const SEG = { 0: 'abcdef', 1: 'bc', 2: 'abged', 3: 'abgcd', 4: 'fgbc', 5: 'afgcd', 6: 'afgedc', 7: 'abc', 8: 'abcdefg', 9: 'abcdfg', '-': 'g' };
function lcd(ms) {
  const none = ms == null, down = !none && ms < 0, x0 = 36.5, y0 = 117, ink = '#1c2a12';
  const bg = none ? '#59664a' : down ? '#d9694f' : ms >= 50 ? '#e0b04a' : '#a9c46c';
  const txt = none ? '   ' : down ? '---' : String(Math.max(1, Math.min(999, Math.round(ms)))).padStart(3);
  const at = (x, y) => ({ a: `M${x + 1} ${y}h5`, b: `M${x + 7} ${y + 1}v4.2`, c: `M${x + 7} ${y + 7.2}v4.2`, d: `M${x + 1} ${y + 12.4}h5`, e: `M${x} ${y + 7.2}v4.2`, f: `M${x} ${y + 1}v4.2`, g: `M${x + 1} ${y + 6.2}h5` });
  let on = '', off = '';
  [...txt].forEach((ch, i) => { const p = at(x0 + 5 + i * 10.5, y0 + 3.3); for (const k of 'abcdefg') if ((SEG[ch] || '').includes(k)) on += p[k]; else off += p[k]; });
  return `<rect x="${x0}" y="${y0}" width="52" height="19" rx="1.5" fill="#0c1418"/><rect x="${x0 + 1.5}" y="${y0 + 1.5}" width="49" height="16" rx=".8" fill="${bg}"/><path d="M${x0 + 1.5} ${y0 + 3}h49" stroke="#000" stroke-width="3" opacity=".12"/>
    <g fill="none" stroke="${ink}" stroke-width="1.7" stroke-linecap="round"><path d="${off}" opacity=".13"/><path d="${on || 'M0 0'}"${down ? ' class="led"' : ''}/></g><text x="${x0 + 48.5}" y="${y0 + 15.5}" text-anchor="end" class="qms" fill="${ink}">ms</text>`;
}
// słup z linią WAN i szafa ze switchem: dioda = maszyna (zielona działa, miga przy ruchu, ciemna wyłączona)
function cabinet(n, all) {
  const PX = [-632, -502, -372, -242, -112], span = (y, sag) => `M${PX[0]} ${y}` + [...PX.slice(1), 18].map((x, i) => `Q${x - 65} ${y + sag} ${x} ${y + (i === PX.length - 1 ? 3 : 0)}`).join('');
  const W1 = span(34, 13) + 'Q34 62 52 76', W2 = span(41, 13) + 'Q32 69 52 81', busyNet = m => m.now && (m.now.netIn || 0) + (m.now.netOut || 0) > 2048;
  const wan = (c, cls, p, rev) => { let h = ''; const d = 19 / (1 + c * .15); c *= 7; for (let k = 0; k < c; k++) h += `<circle r="2.6" class="${cls}"><animateMotion dur="${d.toFixed(2)}s" begin="-${(k * d / c).toFixed(2)}s" repeatCount="indefinite" path="${p}"${rev ? ' keyPoints="1;0" keyTimes="0;1" calcMode="linear"' : ''}/></circle>`; return h; };
  const led = all.slice(0, 16), per = led.length > 8 ? 8 : Math.max(led.length, 6), two = led.length > 8;
  let l = '';
  for (let k = 0; k < (two ? 16 : per); k++) {
    const m = led[k], on = m && m.status === 'running', x = 39 + k % per * (48 / per), y = two ? 92.500 + Math.floor(k / 8) * 11 : 98, w = 48 / per - 1.4;
    l += `<rect x="${x.toFixed(1)}" y="${y + 4.2}" width="${w.toFixed(1)}" height="5" rx=".8" fill="#26343d"/><rect x="${x.toFixed(1)}" y="${y}" width="${w.toFixed(1)}" height="3" rx=".8" fill="${on && netOn() ? '#5fe39a' : '#33424c'}"${on && netOn() && busyNet(m) ? ` class="led" style="animation-duration:${(.6 + k * 37 % 11 / 10).toFixed(1)}s;animation-delay:-${(k * 53 % 17 / 10).toFixed(1)}s"` : ''}/>`;
  }
  const flow = netOn();
  return `<svg viewBox="0 0 100 150" style="overflow:visible"><path d="${PX.map(x => `M${x} 150V28M${x - 9} 35h18M${x - 9} 42h18`).join('')}M18 150V28M9 35h18M9 42h18" stroke="#5a4030" stroke-width="3.2" fill="none"/><path d="${W1}${W2}" stroke="#93a8b4" stroke-width="1" fill="none"/>
    <path d="M52 74v13" stroke="#93a8b4" stroke-width="2.6"/><rect x="32" y="84" width="61" height="5" rx="1.5" fill="#12343a"/><rect x="34" y="88" width="57" height="58" rx="1.5" fill="#5b707d"/><g class="qsw" data-act="netTog" role="button" tabindex="0" aria-pressed="${flow}" aria-label="${flow ? 'Zatrzymaj kulki ruchu' : 'Pokaż kulki ruchu'}"><title>${flow ? 'Zatrzymaj kulki ruchu' : 'Pokaż kulki ruchu'}</title><rect x="32" y="84" width="61" height="32" fill="transparent"/><rect x="36.500" y="91" width="52" height="23.500" rx="1.5" fill="#0c1418"/>${l}</g>
    ${lcd(U.mon && U.mon.wan)}<path d="M40 139.500h45M40 142.500h45" stroke="#3b4d58" stroke-width="1.4"/><rect x="31" y="146" width="63" height="4" fill="#8b959b"/>${netOn() && n ? wan(netDots(n.now.netIn || 0), 'win', W1) + wan(netDots(n.now.netOut || 0), 'wout', W2, true) : ''}</svg>`;
}
// chorągiewka: zielona – w porządku, żółta – są aktualizacje albo czeka restart, czerwona – host nie odpowiada albo ostatnie sprawdzenie się nie udało
function pveFlag(n) {
  const st = pveStatus(), m = machines().find(x => x.kind === 'PVE');
  if (U.monErr || (st && st.err) || (m && m.failed) || n.status !== 'online') return ['#e2483d', 'wymaga uwagi'];
  if (m && (m.count > 0 || m.reboot)) return ['#f2c230', m.count > 0 ? 'są aktualizacje' : 'czeka na restart'];
  return ['#3fb765', 'w porządku'];
}
// dom hosta PVE: największy; okna = RAM, dym z dwóch kominów = CPU
function pveHouse(n, snow, hol, base) {
  const cx = 155, dark = '#12343a', roof = snow ? '#f2f6f8' : dark, lit = Math.max(1, Math.min(18, Math.round(n.now.mem / Math.max(n.maxMem, 1) * 18))), p = Math.min(5, Math.ceil(n.now.cpu * 20));
  let smoke = '', w = '';
  for (let k = 0; k < p; k++) smoke += `<circle cx="${k % 2 ? 266 : 44}" cy="110" r="${(5 + p * .6).toFixed(1)}" style="animation-delay:${(-k * 5 / p).toFixed(2)}s"/>`;
  const pos = [];
  for (const y of [252, 220, 186]) for (const x of [22, 54, 235, 267]) pos.push([x, y]);
  for (const y of [186, 154]) for (const x of [113, 144.5, 176]) pos.push([x, y]);
  pos.sort((a, b) => b[1] - a[1] || a[0] - b[0]).forEach(([x, y], k) => { w += `<rect x="${x}" y="${y}" width="21" height="17" fill="${k < lit ? '#ffe39c' : '#0f3b43'}" stroke="#fff" stroke-width="2"/><path d="M${x + 10.5} ${y}v17" stroke="#fff" stroke-width="1.6"/>`; });
  return `<svg viewBox="0 0 310 ${base ? 316 : 290}" aria-hidden="true"><g class="smoke">${smoke}</g><path d="M36 112h17v40H36zM257 112h17v40h-17z" fill="#6b3a2c"/><path d="M10 166h290v124H10z" fill="#b4742f"/><path d="M1 168L32 136H278L309 168z" fill="${roof}"/>
    <path d="M93 290V106L155 66L217 106V290z" fill="#c98436"/><path d="M83 108L155 65L227 108" fill="none" stroke="${roof}" stroke-width="9"/>
    <path d="M${cx} 62V8" stroke="#d9e2e6" stroke-width="3"/><path d="M156 10h44l-10 11 10 11h-44z" fill="${pveFlag(n)[0]}"/>
    <circle cx="${cx}" cy="124" r="15" fill="#f6efdc" stroke="${dark}" stroke-width="4"/><path d="M155 124v-9M155 124l7 3.500" stroke="${dark}" stroke-width="2.4" stroke-linecap="round"/>${w}
    <path d="M136 290V244a19 19 0 0 1 38 0V290z" fill="#3b2415" stroke="#fff" stroke-width="2.4"/><path d="M155 226V290" stroke="#fff" stroke-width="1.4"/><circle cx="150" cy="260" r="2" fill="#ffe39c"/><circle cx="160" cy="260" r="2" fill="#ffe39c"/><path d="M123 284h64v6h-64z" fill="#cfd8d6"/>${hol && hol !== 'maj3' ? `<g transform="translate(82.500 -37) scale(1.45)">${holHouse(hol, 99, 0)}</g>` : ''}${base || ''}</svg>`;
}
// piwnica = PBS: podmurówka domu hosta; świecące okienka = zajęte miejsce magazynu kopii (dziesiąte części)
function cellar(v, attrs, title) {
  const full = v && v.used > 0 ? Math.max(1, Math.round(v.used / v.size * 10)) : 0;
  let s = '';
  for (let k = 0; k < 10; k++) {
    const x = (k < 5 ? 10 : 84) + k * 22;
    s += `<path d="M${x} 312v-8.500a8.500 8.500 0 0 1 17 0v8.500z" fill="${k < full ? '#a98cf0' : '#1b252c'}" stroke="#aeb9c0" stroke-width="1.6"/><path d="M${x + 5.7} 297v15M${x + 11.3} 297v15" stroke="#3a454d" stroke-width="1.5"/>`;
  }
  return `<g class="qcel"${attrs}><title>${title}</title><path class="qst" d="M4 288h302v28H4z" fill="#59646c"/><path d="M2 286h306v5H2z" fill="#79858d"/>${s}</g><path d="M132 290h46v9h5v9h5v8h-66v-8h5v-9h5z" fill="#cfd8d6"/><path d="M127 299h56M122 308h66" stroke="#98a4a8" stroke-width="1.4"/>`;
}
// ---------------------------------------------------------------- Nabrzeże: drobne akcenty okolicznościowe
// święta 24–30.12, sylwester 31.12–1.01, Wielkanoc (niedziela i poniedziałek), 3 maja i 11 listopada
const HOLK = 'baldur-okazje', holOn = () => store.get(HOLK) !== '0';
function easter(y) { // algorytm Meeusa (kalendarz gregoriański)
  const a = y % 19, b = Math.floor(y / 100), c = y % 100, d = Math.floor(b / 4), e = b % 4, f = Math.floor((b + 8) / 25), g = Math.floor((b - f + 1) / 3);
  const h = (19 * a + b - d - g + 15) % 30, i = Math.floor(c / 4), k = c % 4, l = (32 + 2 * e + 2 * i - h - k) % 7, m = Math.floor((a + 11 * h + 22 * l) / 451);
  return new Date(y, Math.floor((h + l - 7 * m + 114) / 31) - 1, (h + l - 7 * m + 114) % 31 + 1);
}
// Boże Narodzenie, Nowy Rok i Wielkanoc wszędzie; święta państwowe i Trzech Króli według języka
function holidayOf(now) {
  const m = now.getMonth() + 1, d = now.getDate();
  if (m === 12 && d >= 24 && d <= 30) return 'swieta';
  if ((m === 12 && d === 31) || (m === 1 && d === 1)) return 'sylwester';
  if (LANG === 'pl' && m === 5 && d === 3) return 'maj3';
  if (LANG === 'pl' && m === 11 && d === 11) return 'lis11';
  if (LANG === 'de' && m === 10 && d === 3) return 'paz3';
  if (LANG === 'es' && m === 10 && d === 12) return 'paz12';
  if (LANG === 'es' && m === 1 && d === 6) return 'krole';
  const e = easter(now.getFullYear()), day = Math.round((new Date(now.getFullYear(), m - 1, d) - e) / 86400000);
  return day === 0 || day === 1 ? 'wielkanoc' : '';
}
const holiday = () => U.holForce != null ? U.holForce : holOn() ? holidayOf(new Date()) : '';
const HOLC = ['#e24b4a', '#fac775', '#5dcaa5', '#85b7eb'];
const PLFLAG = (x, y, w, h) => `<rect x="${x}" y="${y}" width="${w}" height="${h}" fill="#fff"/><rect x="${x}" y="${y + h}" width="${w}" height="${h}" fill="#d4213d"/>`;
const FLAG = (x, y, w, st) => st.map(([h, c]) => { const r = `<rect x="${x}" y="${y}" width="${w}" height="${h}" fill="${c}"/>`; y += h; return r; }).join('');
const FLAGS = { lis11: [[9, '#fff'], [9, '#d4213d']], paz3: [[6, '#1c1c1c'], [6, '#d6202b'], [6, '#f5c518']], paz12: [[4.5, '#c0272d'], [9, '#f4c21b'], [4.5, '#c0272d']] };
// ozdoby jednego domku (w układzie jego SVG; y = linia okapu)
function holHouse(hol, y, i) {
  let h = '';
  const slope = f => { for (let k = 0; k < 10; k++) { const t = (k % 5 + 0.5) / 5, left = k < 5, x = left ? 3 + t * 47 : 97 - t * 47, cy = y + 2 - t * 28 + 6; h += f(x, cy, k); } };
  if (hol === 'swieta') {
    slope((x, cy, k) => `<circle class="xl" cx="${x.toFixed(1)}" cy="${cy.toFixed(1)}" r="2.3" fill="${HOLC[(k + i) % 4]}" style="animation-delay:${(-(k * 0.7 + i * 0.4) % 3).toFixed(1)}s"/>`);
    h += `<circle cx="50" cy="${y - 9}" r="5" fill="none" stroke="#2f8a57" stroke-width="2.6"/><circle cx="50" cy="${y - 4.2}" r="1.7" fill="#e24b4a"/>`;
  } else if (hol === 'maj3') {
    h += `<path d="M50 ${y - 26}v-19" stroke="#2c2c2c" stroke-width="1.6"/>${PLFLAG(51, y - 45, 15, 5)}`;
  }
  return h;
}
// to, co stoi na pomoście (między domkami) – k/n to granice domków
function holQuay(hol, n, sc) {
  if (!hol) return '';
  const at = (k, svg) => `<span style="left:${((sc.off + k) / sc.tot * 100).toFixed(2)}%">${svg}</span>`;
  let h = '';
  if (hol === 'swieta') h = at(1, `<svg viewBox="0 0 40 62" width="38"><rect x="18" y="52" width="4" height="10" fill="#5a3b28"/><path d="M20 8 8 28h7L5 42h8L3 54h34L27 42h8L25 28h7Z" fill="#1f6b4a"/><path d="M20 1l2 4.4 4.6.4-3.5 3 1.1 4.6-4.2-2.5-4.2 2.5 1.1-4.6-3.5-3 4.6-.4z" fill="#fac775"/>${[[17, 24, 0], [24, 33, 1], [13, 38, 2], [27, 47, 3], [16, 49, 1], [21, 42, 0]].map(([x, y, c], k) => `<circle class="xl" cx="${x}" cy="${y}" r="2" fill="${HOLC[c]}" style="animation-delay:${-k * 0.5}s"/>`).join('')}</svg>`);
  if (hol === 'wielkanoc') {
    const egg = c => `<svg viewBox="0 0 12 15" width="13"><ellipse cx="6" cy="8" rx="5" ry="6.5" fill="${c}"/><path d="M1.4 7h9.2M2 10.5h8" stroke="#fff" stroke-width="1.3" opacity=".85"/></svg>`;
    const cs = ['#ed93b1', '#afa9ec', '#fac775', '#9fe1cb'];
    for (let k = 1; k < n; k++) h += at(k, egg(cs[k % 4]));
    h += `<span style="left:16px"><svg viewBox="0 0 30 30" width="30"><ellipse cx="12" cy="22" rx="10" ry="7.5" fill="#efefef"/><circle cx="22" cy="15" r="5.5" fill="#efefef"/><ellipse cx="20" cy="5.5" rx="2" ry="6" fill="#efefef"/><ellipse cx="25" cy="6.5" rx="2" ry="6" fill="#efefef"/><circle cx="24" cy="14.5" r="1" fill="#2c2c2c"/><circle cx="2.5" cy="22" r="2.5" fill="#fff"/></svg></span>`;
  }
  if (hol === 'krole') h = [1, 2, 3].filter(k => k < n).map(k => at(k, `<svg viewBox="0 0 24 18" width="24"><path d="M2 16V4l5.5 5L12 1l4.5 8L22 4v12z" fill="#f0b93a" stroke="#a87413" stroke-width="1" stroke-linejoin="round"/><circle cx="12" cy="12" r="1.8" fill="${['', '#d4537e', '#5dcaa5', '#85b7eb'][k]}"/></svg>`)).join('');
  if (FLAGS[hol]) h = `<span style="left:auto;right:22px;transform:none"><svg viewBox="0 0 40 120" width="40"><path d="M36 120V4" stroke="#2c2c2c" stroke-width="2.6"/><circle cx="36" cy="3.5" r="2.5" fill="#caa57a"/>${FLAG(4, 8, 31, FLAGS[hol])}</svg></span>`;
  return h ? `<div class="qhol" aria-hidden="true">${h}</div>` : '';
}
// znaczek przy nazwie hosta
function holTag(hol) {
  if (hol === 'sylwester') { const d = new Date(); return ` <span class="qyear">${d.getFullYear() + (d.getMonth() === 11 ? 1 : 0)}</span>`; }
  if (hol === 'lis11') return ` <svg class="qtag" viewBox="0 0 22 28" aria-hidden="true"><path d="M7 15 4 27l4.5-3zM15 15l3 12-4.5-3z" fill="#d4213d"/><circle cx="11" cy="10" r="9" fill="#d4213d"/><circle cx="11" cy="10" r="4.8" fill="#fff"/></svg>`;
  if (hol === 'krole') return ` <svg class="qtag" viewBox="0 0 40 24" style="width:36px" aria-hidden="true"><path d="M2 21 26 9M6 23 27 13" stroke="#fac775" stroke-width="1.6" stroke-linecap="round" opacity=".7"/><path d="m30 2 2.3 5 5.4.6-4 3.7 1.1 5.4-4.8-2.8-4.8 2.8 1.1-5.4-4-3.7 5.4-.6z" fill="#fac775"/></svg>`;
  return '';
}
// fajerwerki: tylko po zmroku, trzy rzadkie rozbłyski
function holSky(hol, night) {
  if (hol !== 'sylwester' || !night) return '';
  const burst = c => { let p = ''; for (let k = 0; k < 12; k++) { const a = k * Math.PI / 6, r1 = k % 2 ? 16 : 12, r2 = k % 2 ? 30 : 40; p += `M${(50 + Math.cos(a) * r1).toFixed(1)} ${(50 + Math.sin(a) * r1).toFixed(1)}L${(50 + Math.cos(a) * r2).toFixed(1)} ${(50 + Math.sin(a) * r2).toFixed(1)}`; } return `<path d="${p}" stroke="${c}" stroke-width="2.6" stroke-linecap="round" fill="none"/>`; };
  return `<div class="qwx" aria-hidden="true">${[['34%', 22, '#fac775', 0, 84], ['62%', 8, '#ed93b1', -4, 104], ['84%', 40, '#9fe1cb', -8, 70]].map(([l, t, c, d, w]) => `<svg class="wfw" viewBox="0 0 100 100" style="left:${l};top:${t}px;width:${w}px;height:${w}px;animation-delay:${d}s">${burst(c)}</svg>`).join('')}</div>`;
}
// Nabrzeże – maszyny jako domki na nabrzeżu: wysokość = przydzielony RAM, świecące okna = zajęty RAM,
// dym z komina = CPU, zamknięte okiennice = wyłączona
const HCOL = ['#a63a2a', '#d9982f', '#5b7f95', '#e9e2d3', '#4c8577', '#c4623a', '#efc869', '#7d2b28', '#dfe9e6', '#3f6f8f', '#b98a5e', '#8fa66b', '#d7b8a0'];
function house(m, c, snow, hol, i) {
  const G = 1073741824, on = m.status === 'running', mem = m.now ? m.now.mem : 0, cpu = m.now ? m.now.cpu : 0;
  const rows = Math.max(1, Math.min(5, Math.round(2 + Math.log2(Math.max(m.maxMem, 1) / G)))), y = 132 - rows * 17, tot = rows * 3;
  const lit = on ? Math.max(1, Math.min(tot, Math.round(mem / Math.max(m.maxMem, 1) * tot))) : 0;
  let w = '', s = '';
  for (let k = 0; k < tot; k++) {
    const x = 17 + k % 3 * 25, wy = 117 - Math.floor(k / 3) * 17;
    if (!on) { w += `<rect x="${x}" y="${wy}" width="16" height="12" fill="#9a7650" stroke="#4a3422" stroke-width="1.4"/><path d="M${x + 1.5} ${wy + 3}h5.5m2 0h5.5M${x + 1.5} ${wy + 6}h5.5m2 0h5.5M${x + 1.5} ${wy + 9}h5.5m2 0h5.5" stroke="#64472e" stroke-width="1"/><path d="M${x + 8} ${wy}v12" stroke="#4a3422" stroke-width="1.4"/>`; continue; }
    w += `<rect x="${x}" y="${wy}" width="16" height="12" fill="${k < lit ? '#ffe39c' : '#0f3b43'}" stroke="#fff" stroke-width="1.6"/><path d="M${x + 8} ${wy}v12" stroke="#fff" stroke-width="1.2"/>`;
  }
  const p = on ? Math.min(5, Math.ceil(cpu * 20)) : 0;
  for (let k = 0; k < p; k++) s += `<circle cx="75" cy="${y - 24}" r="${(3 + p * .7).toFixed(1)}" style="animation-delay:${(-k * 5 / p).toFixed(2)}s"/>`;
  return `<svg viewBox="0 0 100 150" aria-hidden="true"><g class="smoke">${s}</g><rect x="70" y="${y - 22}" width="10" height="20" fill="#6b3a2c"/><g><path d="M4 150V${y}L50 ${y - 26}L96 ${y}V150z" fill="${c}"/><path d="M0 ${y + 2}L50 ${y - 27}L100 ${y + 2}" fill="none" stroke="${snow ? '#f2f6f8' : '#12343a'}" stroke-width="${snow ? 6 : 5}"/>${w}<path d="M4 145h92" stroke="#12343a" stroke-width="4" opacity=".5"/></g>${hol ? holHouse(hol, y, i || 0) : ''}</svg>`;
}
// adresy do dymków na Nabrzeżu: ten sam odczyt co karta „Sieć”, najwyżej raz na pół godziny; konto do podglądu adresów nie widzi
const bareIP = l => [...new Set((l || []).map(x => String(x || '').split('/')[0]).filter(Boolean))].join(', ');
function quayIP(kind, id) {
  if (isView() || !S.cfg.Pve) return '';
  const a = U.hnet || {};
  if (!a.busy && !(Date.now() - (a.at || 0) < 18e5)) hostNetLoad();
  if (!a.info) return '';
  if (kind === 'node') return bareIP(a.info.ifs.filter(x => x.gw).flatMap(x => x.ips || []));
  const g = a.info.guests.find(x => String(x.id) === String(id)); return g ? bareIP(g.nets.map(x => x.ip)) : '';
}
function quay(node, guests) {
  const n = node[0], api = U.mon && U.mon.api, wx = wxNow();
  const hol = holiday(), hr = new Date().getHours(), night = wx ? wx.t === 'noc' : hr >= 17 || hr < 7;
  const all = guests.slice().sort((a, b) => +a.id - +b.id);
  const stat = (v, l) => `<div><b>${v}</b>${l}</div>`;
  const host = n ? [stat((n.now.cpu * 100).toFixed(1) + '%', `CPU z ${n.maxCpu} wątków`), stat(gb(n.now.mem) + ' z ' + gb(n.maxMem) + ' GB', 'RAM'), stat(gd(n.disk) + ' z ' + gd(n.maxDisk) + ' GB', 'dysk systemowy'), wx && wx.temp != null ? stat(Math.round(wx.temp) + ' °C', WXNAME[wx.w] + (wx.t === 'noc' ? ' · ' + moonName(wx.moon) : '')) : ''].join('') : '';
  // podział sceny w kolumnach (szafa 1, dom hosta PW, domek 1). Przy wielu maszynach domki przechodzą do następnego rzędu, zamiast się ściskać
  const fr = x => `minmax(0,${x}fr)`;
  const PW = 1.4, off = 1 + (n ? PW : 0), cw = innerWidth - (S.cfg.Layout === 'karty' ? 0 : menuMini() ? 64 : 216) - (document.documentElement.dataset.mw ? 40 : 60);
  // jak najmniej rzędów: domek może się zwęzić do 68 px, żeby nie zaczynać nowego; gdy rzędów musi być więcej, są równo wypełnione
  const fits = c => { const k = Math.floor(c - off); return k > 0 ? 1 + Math.ceil(Math.max(0, all.length - k) / c) : 99; }, most = Math.max(7, Math.floor(cw / 68)), one = off + all.length <= cw / 68, need = one ? 1 : fits(most);
  let per = one ? Math.ceil(off + all.length) : 7; while (!one && per < most && fits(per) > need) per++;
  const cap = one ? Math.max(all.length, 1) : Math.floor(per - off), rows = [all.slice(0, cap)];
  for (let k = cap; k < all.length; k += per) rows.push(all.slice(k, k + per));
  const tot = rows.length > 1 ? Math.ceil(off) + cap : off + (all.length || 1), nar = cw / tot < 100;
  const snow = wx && wx.w === 'snieg', mOf = k => machines().find(x => x.kind === k), up = m => m && m.count > 0 ? ` <b class="hupd${m.security ? ' sec' : ''}" title="do aktualizacji">↑${m.count}</b>` : m && m.reboot ? ' <b class="hupd">restart</b>' : '';
  const vault = U.mon && U.mon.vault, pbs = S.cfg.Pbs, pbsN = pbs ? hostName(pbs) : vault ? vault.name : '', pc = vault ? Math.round(vault.used / vault.size * 100) + '%' : '';
  const net = n && n.hist && n.hist.some(p => p.netIn || p.netOut) ? rate2(n.now.netIn, n.now.netOut) : '';
  const cab = `<button data-key="switch" data-act="view" data-v="siec" title="${U.mon && U.mon.wan != null ? (U.mon.wan < 0 ? 'Internet nie odpowiada na ping z hosta' : `Ping z hosta do Internetu: ${U.mon.wan.toFixed(1)} ms`) + ' · ' : ''}Ruch na karcie sieciowej hosta: Internet i sieć domowa razem. Dioda = maszyna.">${cabinet(n, all)}<span class="hlab"><span class="hname">switch</span>${net ? (nar ? '' : '↓↑ ') + net : ''}</span></button>`;
  const host1 = n ? `<div class="qpve" data-key="pve"><button${api ? ` data-act="openGuest" data-kind="node" data-id="0" data-name="${esc(n.name)}"` : ''} title="${esc(n.name)}: ${pveFlag(n)[1]}${quayIP('node') ? ' · ' + esc(quayIP('node')) : ''} · CPU ${(n.now.cpu * 100).toFixed(0)}% · RAM ${gb(n.now.mem)} z ${gb(n.maxMem)} GB">${pveHouse(n, snow, hol, pbsN ? cellar(vault, pbs ? ` data-act="openGuest" data-kind="host" data-id="0" data-t="${esc(pbs)}" data-name="${esc(hostName(pbs))}"` : '', `Piwnica: Proxmox Backup Server${!isView() && /@[\d.]+$/.test(pbs || '') ? ' · ' + esc(pbs.split('@')[1]) : ''}${pc ? ` · zajęte ${pc}` : ''}`) : '')}<span class="hlab"><span class="hname">${esc(n.name)}</span>${[up(mOf('PVE')), pbsN ? `<b class="qp">${esc(pbsN)}</b>${up(mOf('PBS'))}${pc && tot <= 13 ? ' ' + pc : ''}` : ''].filter(Boolean).join(' · ')}</span></button></div>` : '';
  const leg = '<span data-hint="here">' + [netOn() ? '<div><i class="kdot in"></i><span>do maszyny</span></div><div><i class="kdot out"></i><span>z maszyny</span></div>' : '', '<div><i class="kdot bak"></i><span>trwa backup</span></div><div>okna: zajęty RAM</div><div>dym: CPU</div>', vault ? '<div>fioletowe okienka: zajęte miejsce na kopie</div>' : '', '<div>klik w switch: włącza i wyłącza kulki</div>'].join('') + '</span>';
  const small = quaySmall(), sizeBtn = `<button class="qsize${small ? '' : ' sm'}" data-act="quaySize" title="${small ? 'Pełne Nabrzeże' : 'Zwiń do paska'}" aria-label="${small ? 'Pełne Nabrzeże' : 'Zwiń do paska'}">${I('down', 's')}</button>`;
  if (small) {
    const p = x => Math.round(x * 100) + '%', mini = all.map((m, i) => { const on = m.status === 'running', c = HCOL[i % HCOL.length];
      return `<button data-key="q${esc(m.id)}"${api ? ` data-act="openGuest" data-kind="${m.type}" data-id="${esc(m.id)}" data-name="${esc(m.name)}"` : ''} class="${on ? '' : 'off'}" title="${esc(m.name)}${on ? '' : ' · wyłączona'}" aria-label="${esc(m.name)}"><svg viewBox="0 0 22 24" aria-hidden="true"><path d="M3 24V10L11 3l8 7v14z" fill="${on ? c : '#3a4750'}"/><path d="M1 11 11 2l10 9" fill="none" stroke="#12343a" stroke-width="2"/><path d="M6 13h4v4H6zM12 13h4v4h-4z" fill="${on ? '#ffe39c' : '#1b252c'}"/></svg></button>`; }).join('');
    const nm = `<b class="qname">${esc(n ? n.name : (S.cfg.Pve || '').split('@')[1] || 'pve1')}${holTag(hol)}</b>`;
    return `<section class="quay strip${wx ? ' sky t-' + wx.t + ' w-' + wx.w : ''}"><div class="qtop">${api && n ? `<button class="qhostbtn" data-act="openGuest" data-kind="node" data-id="0" data-name="${esc(n.name)}" title="Stan hosta: wykresy, sieć, magazyny, zadania, opcje">${nm}</button>` : `<div>${nm}</div>`}<div class="qmini">${mini}</div><div class="qhost">${n ? stat(p(n.now.cpu), 'CPU') + stat(p(n.now.mem / Math.max(n.maxMem, 1)), 'RAM') + stat(p(n.disk / Math.max(n.maxDisk, 1)), 'dysk') + (wx && wx.temp != null ? stat(Math.round(wx.temp) + ' °C', WXNAME[wx.w]) : '') : ''}</div></div>${sizeBtn}</section>`;
  }
  return `<section class="quay${nar ? ' nar' : ''}${cw / tot < 82 ? ' nar2' : ''}${wx ? ' sky t-' + wx.t + ' w-' + wx.w : ''}">${wxLayer(wx)}${holSky(hol, night)}<div class="qtop">${api && n ? `<button class="qhostbtn" data-act="openGuest" data-kind="node" data-id="0" data-name="${esc(n.name)}" title="Stan hosta: wykresy, sieć, magazyny, zadania, opcje"><b class="qname">${esc(n.name)}${holTag(hol)}</b><span>Proxmox VE · działa ${dur(n.uptime)} · ${isView() ? 'stan' : 'stan i opcje'} ${I('chevr', 's')}</span></button>` : `<div><b class="qname">${esc(n ? n.name : (S.cfg.Pve || '').split('@')[1] || 'pve1')}${holTag(hol)}</b><span>${n ? 'Proxmox VE · działa ' + dur(n.uptime) : ''}</span></div>`}<div class="qhost">${host}</div></div>
    <div class="qrow">${rows.map((row, ri) => {
      const sc = { off: ri ? 0 : off, tot, sw: ri ? 0 : 0.62, pve: ri ? 0 : 1 + PW / 2, at: i => (ri ? 0 : off) + i + 0.5 };
      return `<div class="houses" data-key="rz${ri}" style="grid-template-columns:${ri ? '' : `${fr(1)} ${n ? fr(PW) : ''}`} repeat(${ri ? tot : row.length || 1},${fr(1)})${ri || tot - off - row.length < .01 || rows.length === 1 ? '' : ' ' + fr((tot - off - row.length).toFixed(2))};min-width:${Math.round(Math.min(cw, tot * 68))}px"><i class="qtrees b"></i><i class="qtrees"></i>${ri ? '' : cab + host1}${row.map((m, i) => {
      const on = m.status === 'running', pend = pendingFor({ kind: m.type, id: m.id });
      const mm = m.type === 'lxc' && machines().find(x => x.kind === 'CT' && String(x.id) === String(m.id)), upd = mm && mm.count > 0 ? mm.count : 0;
      const click = api ? ` data-act="openGuest" data-kind="${m.type}" data-id="${esc(m.id)}" data-name="${esc(m.name)}"` : '';
      return `<button data-key="h${esc(m.id)}"${click} aria-label="${esc(m.name)}, ${on ? 'działa' : 'wyłączona'}" title="${esc(m.type === 'qemu' ? 'VM' : 'CT')} ${esc(m.id)}${on && quayIP('', m.id) ? ' · ' + esc(quayIP('', m.id)) : ''} · CPU ${(m.now.cpu * 100).toFixed(0)}% · RAM ${gb(m.now.mem)} z ${gb(m.maxMem)} GB${on ? ' · sieć ↓↑ ' + rateTxt(m.now.netIn || 0, m.now.netOut || 0) : ''}">${house(m, HCOL[all.indexOf(m) % HCOL.length], snow, hol, i)}<span class="hlab"><span class="hname">${esc(m.name)}</span>${pend ? esc(pend.label) + '…' : on ? esc(m.id) + (upd ? ` · <b class="hupd${mm.security ? ' sec' : ''}">${nar ? '↑' + upd : upd + ' do akt.'}</b>` : mm && mm.reboot ? ' · <b class="hupd">restart</b>' : '') : 'wyłączona'}</span></button>`;
    }).join('')}${netLane(ri ? null : n, row, sc, n)}${ri ? '' : holQuay(hol, row.length || 1, sc)}</div>`;
    }).join('')}</div>
    <div class="qcorner">${leg}${sizeBtn}</div></section>`;
}
// znaczniki w tych samych kolorach co w Proxmoxie (jego domyślny wzór: skrót nazwy rozjaśniony do 70%)
function tagRGB(t) {
  let h = 0;
  for (const ch of [...(t + 'prox')]) h = (ch.charCodeAt(0) + ((h << 5) - h)) | 0;
  return [0, 8, 16].map(k => Math.round((h >> k & 255) * .7 + 76.5));
}
function tagPills(s) {
  const l = tagList(s);
  return l.length ? `<div class="tags" aria-label="Znaczniki" data-nt>${l.map(t => `<span class="tag" style="${tagStyle(t)}">${esc(t)}</span>`).join('')}</div>` : '';
}
function monCard(it, strip) { // strip – niski pasek na całą szerokość; klik otwiera kartę
  const run = it.status === 'running' || it.status === 'online';
  const kind = it.type === 'node' ? 'PVE' : it.type === 'lxc' ? 'CT ' + it.id : 'VM ' + it.id;
  const h = it.hist || [], n = it.now;
  const cpu = n.cpu, mem = it.maxMem ? n.mem / it.maxMem : 0, dsk = it.maxDisk ? it.disk / it.maxDisk : 0;
  const lvl = f => f > 0.9 ? 'bad' : f > 0.75 ? 'sec' : '';
  const rows = monLay() === 'wiersze', wide = rows || !!strip;
  const row = wide ? (lab, val, sp) => `<div class="mcell"><span class="mut">${lab}</span><span class="mono">${val}</span>${sp}</div>`
    : (lab, val, sp) => `<div class="mrow"><span class="mut">${lab}</span><span class="mono">${val}</span>${sp}</div>`;
  const none = '';
  // w wierszach kliknięcie rozwija szczegóły na miejscu (stamtąd przycisk do karty maszyny); w kaflach otwiera kartę
  const open = rows && U.monOpen && U.monOpen[it.type + it.id];
  const cardBtn = U.mon && U.mon.api ? `<button class="btn sm" data-act="openGuest" data-kind="${it.type}" data-id="${esc(it.type === 'node' ? 0 : it.id)}" data-name="${esc(it.name)}">${I('pulse', 's')}Karta maszyny</button>` : '';
  const click = rows ? ` data-act="monRow" data-k="${esc(it.type + it.id)}" role="button" tabindex="0" aria-expanded="${open ? 'true' : 'false'}" title="${open ? 'Zwiń' : 'Rozwiń szczegóły'}"`
    : U.mon && U.mon.api ? ` data-act="openGuest" data-kind="${it.type}" data-id="${esc(it.type === 'node' ? 0 : it.id)}" data-name="${esc(it.name)}" role="button" tabindex="0" title="Szczegóły, historia, zasilanie, migawki"` : '';
  let det = '';
  if (open) {
    const m = machines().find(x => it.type === 'node' ? x.kind === 'PVE' : it.type === 'lxc' && x.kind === 'CT' && String(x.id) === String(it.id));
    det = `<div class="mdet" data-act="noop">${m ? rowDetail(m, true) : `<div class="row" style="gap:10px"><span class="mut" style="font-size:12.5px">${it.type === 'qemu' ? 'Maszyna wirtualna – Baldur jej nie aktualizuje.' : 'Stan pakietów będzie widać po sprawdzeniu aktualizacji.'}</span><div class="grow"></div>${cardBtn}</div>`}</div>`;
  }
  const head = wide ? `<div class="mhead"><span class="kind ${it.type === 'node' ? 'k-PVE' : it.type === 'qemu' ? 'k-VM' : ''}">${esc(kind)}</span><div class="col" style="gap:1px;min-width:0"><b>${esc(it.name)}</b><span class="mut" style="font-size:11.5px">${run ? 'działa ' + dur(it.uptime) : esc(it.status)}</span></div><div class="grow"></div>${rows ? `<span class="mchev">${I(open ? 'up' : 'down', 's')}</span>` : ''}</div>`
    : `<div class="row" style="gap:8px"><span class="kind ${it.type === 'node' ? 'k-PVE' : it.type === 'qemu' ? 'k-VM' : ''}">${esc(kind)}</span><b>${esc(it.name)}</b><div class="grow"></div><span class="mut" style="font-size:12px">${run ? 'działa ' + dur(it.uptime) : esc(it.status)}</span></div>`;
  // w wierszach brakujący wykres (np. dysk maszyny wirtualnej) nie zostawia pustego miejsca – pozostałe dzielą szerokość
  const hasDisk = it.type !== 'qemu' && it.maxDisk, hasNet = it.type !== 'node' || h.some(p => p.netIn || p.netOut), hasIO = it.type !== 'node', mc = 2 + !!hasDisk + !!hasNet + !!hasIO;
  return `<div class="card mcardm ${wide ? 'wide' : ''} ${click ? 'click' : ''}" data-key="m${esc(it.id)}"${wide && mc < 5 ? ` style="--mc:${mc}"` : ''}${click}>
    ${head}${wide ? '' : tagPills(it.tags)}
    ${row('CPU', `<span class="${lvl(cpu)}">${(cpu * 100).toFixed(cpu < 0.1 ? 1 : 0)}%</span> <span class="dim">z ${it.maxCpu}${wide ? ' ' + plural(it.maxCpu, 'rdzenia', 'rdzeni', 'rdzeni') : ''}</span>`, spark(h.map(p => p.cpu), 0.05, 'cpu'))}
    ${row('RAM', `<span class="${lvl(mem)}">${gb(n.mem)}</span> <span class="dim">/ ${gb(it.maxMem)} GB</span>`, spark(h.map(p => p.mem), it.maxMem * 0.25, 'mem'))}
    ${it.type !== 'qemu' && it.maxDisk ? row('dysk', `<span class="${lvl(dsk)}">${gd(it.disk)}</span> <span class="dim">/ ${gd(it.maxDisk)} GB</span>`, bar(dsk)) : none}
    ${it.type !== 'node' || h.some(p => p.netIn || p.netOut) ? row('<span title="pobieranie / wysyłanie">sieć ↓↑</span>', rate2(n.netIn, n.netOut), spark(h.slice(1).map(p => p.netIn + p.netOut), 2048, 'net')) : none}
    ${it.type !== 'node' ? row('<span title="odczyt / zapis">dysk o/z</span>', rate2(n.diskR, n.diskW), spark(h.slice(1).map(p => p.diskR + p.diskW), 4096, 'io')) : none}
    ${wide ? tagPills(it.tags) : ''}${det}
  </div>`;
}
// host spoza Proxmoxa w Monitoringu: ten sam kafel co maszyny, dane z ostatniego odczytu przez SSH
function monHost(t) {
  const s = statusOf(t), ok = s && !s.err, kind = t === S.cfg.Pbs ? 'PBS' : 'HOST', name = hostName(t), wide = monLay() === 'wiersze', kv = ok ? s.kv : {};
  const mem = (kv.mem || '').split(' ').map(Number), disk = (kv.disk || '').split(' ').map(Number), load = parseFloat(kv.load) || 0, lf = load / (+kv.cpus || 1), mf = mem[0] ? (mem[0] - mem[1]) / mem[0] : 0, df = disk[1] ? disk[0] / disk[1] : 0;
  const lvl = f => f > 0.9 ? 'bad' : f > 0.75 ? 'sec' : '', up = ok ? 'działa ' + upFor(s) : s ? '<span class="bad">brak połączenia</span>' : '–';
  const row = (l, v, x) => `<div class="${wide ? 'mcell' : 'mrow'}"><span class="mut">${l}</span><span class="mono">${v}</span>${x}</div>`;
  const body = ok ? row('obciążenie', `<span class="${lvl(lf)}">${load.toFixed(2)}</span> <span class="dim">/ ${esc(kv.cpus)}</span>`, bar(Math.min(1, lf))) + row('RAM', `<span class="${lvl(mf)}">${gb(mem[0] - mem[1])}</span> <span class="dim">/ ${gb(mem[0])} GB</span>`, bar(mf)) + (disk[1] ? row('dysk', `<span class="${lvl(df)}">${gd(disk[0])}</span> <span class="dim">/ ${gd(disk[1])} GB</span>`, bar(df)) : '')
    : s ? `<div class="mut" style="font-size:12.5px;white-space:normal">${esc(s.err)}</div>` : '';
  const k = `<span class="kind k-${kind}">${kind}</span>`;
  return `<div class="card mcardm hostm click ${wide ? 'wide' : ''}"${wide ? ' style="--mc:3"' : ''} data-key="mh${esc(t)}" data-act="openGuest" data-kind="host" data-id="0" data-t="${esc(t)}" data-name="${esc(name)}" role="button" tabindex="0" title="Karta hosta: stan, terminal, dysk, restart">
    ${wide ? `<div class="mhead">${k}<div class="col" style="gap:1px;min-width:0"><b>${esc(name)}</b><span class="mut" style="font-size:11.5px">${up}</span></div></div>` : `<div class="row" style="gap:8px">${k}<b>${esc(name)}</b><div class="grow"></div><span class="mut" style="font-size:12px">${up}</span></div>`}
    ${wide ? '' : tagPills(hostTags(t))}${body}${wide ? tagPills(hostTags(t)) : ''}</div>`;
}
// grupa w Monitoringu; zwinięcie zapamiętane na urządzeniu
function monGroup(k, title, n, body, style) {
  const op = store.get('baldur-mon-' + k) !== '0';
  return `<section class="mong" data-key="g${k}"${style ? ` style="${style}"` : ''}><button class="linkbtn svcf" data-act="monFold" data-v="${k}" aria-expanded="${op}">${I(op ? 'down' : 'chevr', 's')}<span class="lab">${title}</span>${n > 1 || !op ? ` <span class="mut" data-nt>${n}</span>` : ''}</button>${op ? body() : ''}</section>`;
}
function monGroups(node, run) {
  const lay = monLay(), hosts = monHostOrder(S.targets.filter(t => t !== S.cfg.Pve)), vm = run.filter(x => x.type === 'qemu'), ct = run.filter(x => x.type === 'lxc');
  const W = (document.querySelector('.mongs') || {}).clientWidth || innerWidth - 120, wideW = innerWidth > 1100;
  const C = lay === 'wiersze' ? 1 : lay === 'siatka2' ? 2 : lay === 'siatka3' ? (wideW ? 3 : 2) : lay === 'siatka' ? (wideW ? 4 : 2) : Math.max(1, Math.floor((W + 14) / (Math.max(250, (W - 70) / 6) + 14)));
  const grid = (l, f) => () => `<div class="mgrid ${lay}">${l.map(x => f(x)).join('')}</div>`;
  const gP = st => node.length ? monGroup('pve', 'Proxmox', node.length, st ? () => `<div class="mgrid" style="grid-template-columns:minmax(0,1fr)">${node.map(x => monCard(x)).join('')}</div>` : grid(node, x => monCard(x)), st) : '';
  const side = C > 2 && node.length === 1 && hosts.length > 0, H = C - 1;
  const gH = side ? monGroup('hosty', 'Hosty poza Proxmoxem', hosts.length, () => `<div class="mgrid" style="grid-template-columns:repeat(${H},minmax(0,1fr))">${hosts.map(monHost).join('')}</div>`, `grid-column:span ${H}`) : hosts.length ? monGroup('hosty', 'Hosty poza Proxmoxem', hosts.length, grid(hosts, monHost)) : '';
  // mało maszyn wirtualnych: niskie paski zamiast kafli z pustym miejscem obok
  const strip = C > 2 && vm.length < C - 1;
  return `<div class="mongs">${side ? `<div class="montop" style="grid-template-columns:repeat(${C},minmax(0,1fr))">${gP('grid-column:span 1')}${gH}</div>` : gP() + gH}
    ${vm.length ? monGroup('vm', 'Maszyny wirtualne', vm.length, strip ? () => `<div class="mgrid" style="grid-template-columns:minmax(0,1fr)">${vm.map(x => monCard(x, true)).join('')}</div>` : grid(vm, x => monCard(x))) : ''}
    ${ct.length ? monGroup('lxc', 'Kontenery LXC', ct.length, grid(ct, x => monCard(x))) : ''}</div>`;
}
function hostMini(target) {
  const s = statusOf(target), kind = target === S.cfg.Pve ? 'PVE' : target === S.cfg.Pbs ? 'PBS' : 'HOST';
  const name = (s && s.kv.hostname) || target.replace(/^.*@/, '').replace(/\..*$/, '');
  const go = kind === 'PVE' ? (hasAPI() ? `data-act="openGuest" data-kind="node" data-id="0" data-name="${esc(name)}" role="button" tabindex="0"` : '') : `data-act="openGuest" data-kind="host" data-id="0" data-t="${esc(target)}" data-name="${esc(name)}" role="button" tabindex="0"`;
  const head = `<div class="row">${name.toUpperCase() === kind ? '' : `<span class="kind k-${kind}">${kind}</span>`}<b ${name.toUpperCase() === kind ? `class="kname k-${kind}"` : ''}>${esc(name)}</b><div class="grow"></div>`;
  if (!s) return `<div class="card col click" data-key="h${esc(target)}" ${go}>${head}<span class="mut">${S.refreshing ? spin : '–'}</span></div></div>`;
  if (s.err && (S.busyT || {})[target]) return `<div class="card col click" data-key="h${esc(target)}" ${go}>${head}<span class="pill acc">${spin}łączę ponownie…</span></div><div class="mut" style="font-size:12.5px">poprzednio: ${esc(s.err)}</div></div>`;
  if (s.err) return `<div class="card col click" data-key="h${esc(target)}" ${go}>${head}<span class="pill bad">brak połączenia</span></div><div class="bad" style="font-size:13px">${esc(s.err)}</div><div class="mut" style="font-size:12px">Baldur ponawia sam (co 15 s, potem rzadziej)${/network is unreachable|no such host|lookup/.test(s.err) ? ' – wygląda na brak sieci albo DNS po stronie Baldura' : ''}.</div></div>`;
  const kv = s.kv, mem = (kv.mem || '').split(' ').map(Number), disk = (kv.disk || '').split(' ').map(Number);
  const mf = mem[0] ? (mem[0] - mem[1]) / mem[0] : 0, df = disk[1] ? disk[0] / disk[1] : 0;
  return `<div class="card col click" data-key="h${esc(target)}" ${go}>${head}${rtt(s)}</div>
    ${hostLine(kv.product || kv.os, upFor(s), kv.load, kv.cpus)}
    <div class="col" style="gap:9px">
      <div><div class="stat"><span>RAM</span><span class="mono">${gb(mem[0] - mem[1])} / ${gb(mem[0])} GB</span></div>${bar(mf)}</div>
      <div><div class="stat"><span>dysk /</span><span class="mono">${disk[1] ? gd(disk[0]) + ' / ' + gd(disk[1]) + ' GB' : pct(df) + '%'}</span></div>${bar(df)}</div>
    </div>
    ${(s.ds || []).map(d => `<div><div class="stat"><span>datastore ${esc(d.name)}${dsOnRoot(d, disk) ? ' <span class="mut">· na dysku systemowym</span>' : ''}</span><span class="mono">${tb(d.used)} / ${tb(d.total)}</span></div>${bar(d.used / d.total)}</div>`).join('')}
    ${tempPills(s.temps)}
    ${kv.reboot ? `<div class="row" style="font-size:13px"><span class="pill sec">${I('rot')}restart: ${esc(kv.reboot)}</span><div class="grow"></div><button class="btn sm" data-act="rebootHost" data-t="${esc(target)}" ${busy() ? 'disabled' : ''}>Restart…</button></div>` : ''}
  </div>`;
}
// kolejność w Monitoringu, zapamiętana na urządzeniu: „cpu-” = malejąco; numer i nazwa zaczynają od rosnącej
const MONSORT = { id: 1, name: 1, cpu: -1, mem: -1, net: -1 };
const monSortGet = () => { const v = store.get('baldur-mon-kolejnosc') || 'id+', k = v.slice(0, -1); return MONSORT[k] ? { k, d: v.endsWith('-') ? -1 : 1 } : { k: 'id', d: 1 }; };
const byName = (a, b) => String(a).localeCompare(String(b), 'pl', { numeric: true, sensitivity: 'base' });
function monOrder(l) {
  const { k, d } = monSortGet(), val = { cpu: x => x.now.cpu, mem: x => x.maxMem ? x.now.mem / x.maxMem : 0, net: x => x.now.netIn + x.now.netOut }[k];
  return l.sort((a, b) => d * (k === 'name' ? byName(a.name, b.name) : val ? val(a) - val(b) : a.id - b.id) || a.id - b.id);
}
function monHostOrder(l) { // hosty nie mają numeru ani pomiaru sieci: wtedy kolejność z ustawień
  const { k, d } = monSortGet(), kv = t => { const s = statusOf(t); return s && !s.err ? s.kv : {}; }, mem = t => { const m = (kv(t).mem || '').split(' ').map(Number); return m[0] ? (m[0] - m[1]) / m[0] : -1; };
  const val = { cpu: t => kv(t).load ? parseFloat(kv(t).load) / (+kv(t).cpus || 1) : -1, mem }[k];
  return k === 'name' ? l.sort((a, b) => d * byName(hostName(a), hostName(b))) : val ? l.sort((a, b) => d * (val(a) - val(b))) : l;
}
function viewMonitor() {
  if (!U.mon && !U.monBusy && !U.monErr) setTimeout(() => monPoll(true), 0);
  const m = U.mon, sort = monSortGet();
  const items = m ? m.items : [];
  const node = items.filter(x => x.type === 'node'), guests = items.filter(x => x.type !== 'node');
  const run = guests.filter(x => x.status === 'running'), off = guests.filter(x => x.status !== 'running');
  monOrder(run); monOrder(off);
  const sb = (v, t) => { const on = sort.k === v, d = on ? sort.d : MONSORT[v], az = v === 'name'; return `<button class="${on ? 'on' : ''}" data-act="monSort" data-v="${v}" aria-label="${t}, ${d > 0 ? 'rosnąco' : 'malejąco'}" title="${on ? 'Kliknij, żeby odwrócić kolejność' : t}">${az ? '' : I({ id: 'hash', cpu: 'cpu', mem: 'ram', net: 'updown' }[v], 's')}${az ? `<span data-nt>${d > 0 ? 'A–Z' : 'Z–A'}</span>` : t}${on && !az ? `<span class="sdir${d > 0 ? '' : ' dn'}">${I('up', 's')}</span>` : ''}</button>`; };
  const rbTop = isPhone() && needReboot().length > 0;
  const pts = node.length && node[0].hist ? node[0].hist.length : 0;
  return `<div class="top"><h1>Monitoring</h1>${m ? `<span class="pill ${U.monErr ? 'bad' : 'ok'}">${U.monBusy ? spin : '●'} ${U.monErr ? 'brak danych' : 'na żywo · co 10 s'}</span><span class="mut" style="font-size:12.5px">${hhmm(m.at)}${pts > 1 ? ' · wykresy z ostatnich ' + Math.max(1, Math.round(pts * 10 / 60)) + ' min' : ' · wykresy zbierają się od otwarcia karty'}</span>` : ''}<div class="grow"></div>
      <button class="btn go" data-act="ncOpen" ${busy() ? 'disabled' : ''} title="Kreator nowego kontenera LXC">${I('box')}Nowy kontener</button>
      <div class="seg" style="margin:0">${sb('id', 'numer')}${sb('name', 'nazwa')}${sb('cpu', 'CPU')}${sb('mem', 'RAM')}${sb('net', 'sieć')}</div>
      <div class="seg hideph" style="margin:0" role="group" aria-label="Układ">${[['kafle', 'grid', 'Kafle'], ['siatka', 'col4', '4×'], ['siatka3', 'col3', '3×'], ['siatka2', 'col2', '2×'], ['wiersze', 'menu', 'Wiersze']].map(([v, ic, t]) => `<button class="${monLay() === v ? 'on' : ''}" data-act="monLay" data-v="${v}" title="${v === 'siatka2' ? 'Dwie maszyny w wierszu' : v === 'siatka3' ? 'Trzy maszyny w wierszu' : v === 'siatka' ? 'Cztery maszyny w wierszu' : t}">${I(ic, 's')}${t}</button>`).join('')}</div></div>
    ${rbTop ? rebootsCard() : ''}
    ${U.monErr ? `<div class="banner badb">${esc(U.monErr)}</div>` : ''}
    ${!m ? `<div class="card empty">${spin} pobieram stan z ${esc(S.cfg.Pve)}…</div>` : ''}
    ${(S.terms || []).length ? `<section class="card col" style="gap:8px" data-key="oterms"><div class="lab">Otwarte terminale</div><div class="chips">${S.terms.map(t => `<span class="kopen" data-key="o${esc(t.id)}"><button class="btn sm go" data-act="termResume" data-id="${esc(t.id)}">${I('term', 's')}${esc(termName(t.target, t.title))}</button><button class="btn sm ico" data-act="termClose" data-id="${esc(t.id)}" title="Zamknij terminal" aria-label="Zamknij ${esc(termName(t.target, t.title))}">${I('x', 's')}</button></span>`).join('')}</div></section>` : ''}
    ${m || S.targets.length > 1 ? monGroups(node, run) : ''}
    ${off.length ? `<section class="card col" style="gap:8px" data-key="offs"><div class="lab">Zatrzymane</div><div class="rbrow">${off.map(x => { const at = `data-kind="${x.type}" data-id="${esc(x.id)}" data-name="${esc(x.name)}"`, pn = pendingFor({ kind: x.type, id: x.id }); return `<div class="rbchip" data-key="o${esc(x.id)}"><span class="kind ${x.type === 'qemu' ? 'k-VM' : ''}">${x.type === 'lxc' ? 'CT' : 'VM'} ${esc(x.id)}</span>${m.api ? `<button class="linkbtn offn" data-act="openGuest" ${at} data-nt>${esc(x.name)}</button>` : `<b data-nt>${esc(x.name)}</b>`}${m.api ? `<button class="btn sm start" data-act="offStart" ${at} ${pn ? 'disabled' : ''}>${pn ? spin : I('play', 's')}Uruchom</button>` : ''}</div>`; }).join('')}</div></section>` : ''}
    ${m && !m.api && !isView() ? `<div class="banner info"><span>Wpisz token API Proxmoxa w Ustawieniach, a kliknięcie w maszynę pokaże historię z Proxmoxa (doba, tydzień, rok), zasilanie, migawki i backupy.</span><div class="grow"></div><button class="btn sm" data-act="view" data-v="ustawienia">Ustawienia</button></div>` : ''}
    <div class="mut" style="font-size:12px" data-hint>CPU – część przydzielonych rdzeni (jak w Proxmoxie). Sieć i dysk – średnio z ostatnich 10 s. Dane zbierane tylko przy otwartej karcie – jedno zapytanie do Proxmoxa na odczyt, przez to samo połączenie SSH.</div>
    ${rbTop ? '' : rebootsCard()}
    ${svcCard()}`;
}

// ---------------------------------------------------------------- karta maszyny (API Proxmoxa)
const RANGES = [['hour', 'godzina'], ['day', 'doba'], ['week', 'tydzień'], ['month', 'miesiąc'], ['year', 'rok']];
// Karta maszyny ładuje się częściami, każda pokazuje się, gdy tylko przyjdzie. Wykresy pamiętane są dla każdego okresu:
// powrót do obejrzanego jest natychmiastowy, a świeże dane dochodzą w tle. force – po zadaniu, nie czekaj na trwające pytanie.
const GPARTS = ['net', 'rrd', 'info', 'backups'];
const guestBusy = g => Object.keys(g.busy || {}).some(k => g.busy[k] > 0);
// adresy maszyny pod nagłówkiem karty: jedna linia na kartę sieciową, klik w adres kopiuje
function netLine(l) {
  if (isView() || !l || !l.length) return '';
  return `<div class="netl">${l.map(x => { const ip = (x.ip || '').split('/')[0]; return `<div data-key="n${esc(x.name)}">${I('net', 's')}${ip ? `<button class="netip mono" data-act="ipCopy" data-v="${esc(ip)}" title="Kopiuj adres" data-nt>${esc(x.ip)}</button>` : x.dhcp ? '' : '<span class="mut">bez adresu</span>'}${x.dhcp ? '<span class="pill ghost">DHCP</span>' : ''}${x.off ? `<span class="pill sec">odłączona</span>${U.guest && U.guest.kind === 'lxc' ? `<button class="btn sm start" data-act="netLink" data-v="${x.n}" ${U.guest.link ? 'disabled' : ''}>${U.guest.link ? spin : I('net', 's')}Podłącz</button>` : ''}` : ''}${x.vlan ? `<span class="pill acc" data-nt>VLAN ${x.vlan}</span>` : ''}${x.gw ? `<span class="mut"><span>brama</span> <span class="mono" data-nt>${esc(x.gw)}</span></span>` : ''}<span class="mut mono" data-nt>${esc([x.name, x.br, (x.mac || '').toUpperCase()].filter(Boolean).join(' · '))}</span></div>`; }).join('')}</div>`;
}
function guestLoad(parts, force) {
  const g = U.guest;
  if (!g) return;
  if (g.kind === 'host') { if (g.t === S.cfg.Pbs) hostHist(g); return; }
  g.data = g.data || {}; g.rrdC = g.rrdC || {}; g.busy = g.busy || {}; g.seq = g.seq || {}; g.errs = g.errs || {};
  g.at = g.at || Date.now();
  for (const p of parts || GPARTS) {
    if (p === 'net' && (g.kind === 'node' || isView())) continue;
    const range = g.range, k = p === 'rrd' ? 'rrd:' + range : p;
    if (g.busy[k] > 0 && !force) continue;
    g.busy[k] = (g.busy[k] || 0) + 1;
    const n = g.seq[k] = (g.seq[k] || 0) + 1;
    call('guest', { kind: g.kind, id: +g.id, range, act: p }).then(r => {
      if (g.seq[k] !== n) return; // przyszła nowsza odpowiedź
      if (p === 'rrd') { g.rrdC[range] = { rrd: r.rrd, peak: r.peak }; g.at = Date.now(); if (g.range === range) { g.shown = range; g.err = ''; } }
      else { delete r.rrd; g.errs[p] = r.errors || {}; delete r.errors; Object.assign(g.data, r); if (p === 'backups') g.bakAt = Date.now(); if (p === 'info') taskAttach(g, r.tasks); }
    }).catch(e => { const m = e.message || String(e); if (p === 'rrd') { if (g.range === range) g.err = m; } else g.errs[p] = p === 'info' ? { snapshots: m, tasks: m } : { backups: m }; })
      .finally(() => { g.busy[k]--; if (U.guest === g && U.view === 'maszyna') render(); });
  }
}
// co 30 s wykresy, migawki i zadania; backupy rzadziej – ich lista z PBS potrafi iść kilka sekund
function guestTick() {
  const g = U.guest;
  if (U.view !== 'maszyna' || !g || !g.at || Date.now() - g.at < 30000) return;
  g.at = Date.now();
  guestLoad(Date.now() - (g.bakAt || 0) > 300000 ? GPARTS : ['rrd', 'info']);
}
const rrd = d => ((d && d.rrd) || []).filter(p => p && p.time);
function fmtT(t, range) {
  const d = new Date(t * 1000);
  return range === 'hour' || range === 'day' ? d.toLocaleTimeString('pl-PL', { hour: '2-digit', minute: '2-digit' })
    : d.toLocaleDateString('pl-PL', { day: 'numeric', month: range === 'year' ? 'short' : 'numeric' });
}
// wykres liniowy: serie [{name, cls, vals:[t,v][]}], fmt – etykiety osi Y, max – stała góra skali
// mały wykres bez osi: same linie, a wartość jest w nagłówku kafelka
function miniChart(series, fmt, max, range, o) {
  const W = 260, H = 64, L = 1, R = 1, pts = series.flatMap(s => s.vals).filter(p => p[1] != null && isFinite(p[1]));
  if (pts.length < 2) return '<div class="mut" style="font-size:12px;padding:16px 0">brak danych w tym zakresie</div>';
  const t0 = Math.min(...pts.map(p => p[0])), t1 = Math.max(...pts.map(p => p[0])), top = max || Math.max(...pts.map(p => p[1]), 1e-9) * 1.1;
  const x = t => L + (t - t0) / Math.max(1, t1 - t0) * (W - L - R), y = v => 3 + (1 - Math.max(0, Math.min(v, top)) / top) * (H - 5);
  let fills = '', paths = '';
  for (const s of series) {
    let d = '', f = '', seg = [];
    const close = () => { if (seg.length > 1) f += `M${seg[0][0]} ${H - 2}L${seg.map(p => p.join(' ')).join('L')}L${seg[seg.length - 1][0]} ${H - 2}Z`; seg = []; };
    for (const [t, v] of s.vals) { if (v == null || isNaN(v)) { close(); continue; } const p = [x(t).toFixed(1), y(v).toFixed(1)]; d += (seg.length ? 'L' : 'M') + p[0] + ' ' + p[1]; seg.push(p); }
    close(); fills += `<path class="f ${s.cls}" d="${f}"/>`; paths += `<path class="s ${s.cls}" d="${d}"/>`;
  }
  const ci = (U.chartReg = U.chartReg || []).push({ series, fmt, t0, t1, W, L, R, range }) - 1;
  return `<svg class="chart" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" role="img" data-ci="${ci}"><line x1="0" x2="${W}" y1="${H - 2}" y2="${H - 2}" class="g"/>${fills}${paths}</svg>`;
}
function lineChart(series, fmt, max, range, o = {}) { // o.wide – karta na całą szerokość; o.bad – odcinki [od, do] na czerwono
  // wymiary ~ rzeczywista szerokość karty (dwa wykresy w wierszu, na wąskim ekranie jeden) – podpisy osi zostają wtedy ~11 px
  if (o.mini) return miniChart(series, fmt, max, range, o);
  const big = o.wide && innerWidth > 900, W = big ? Math.max(700, innerWidth - 150 - (document.querySelector('.side') || { offsetWidth: 0 }).offsetWidth) : innerWidth <= 900 ? 480 : Math.round(Math.max(480, Math.min(1100, (innerWidth - 300) / 2 - 30))), H = big ? 210 : Math.round(W * 0.28), B = 22, T = 8, R = 8;
  // przerwy (maszyna zatrzymana) – Proxmox nie podaje wtedy wartości; skala tylko z tego, co jest
  const pts = series.flatMap(s => s.vals).filter(p => p[1] != null && isFinite(p[1]));
  if (pts.length < 2) return `<div class="mut" style="font-size:12.5px;padding:30px 0;text-align:center">brak danych w tym zakresie</div>`;
  const t0 = Math.min(...pts.map(p => p[0])), t1 = Math.max(...pts.map(p => p[0]));
  const lo = o.min || 0, top = max || Math.max(...pts.map(p => p[1]), 1e-9) * 1.1, fr = f => lo + (top - lo) * f; // o.min – skala nie od zera (zajętość dysku)
  // lewy margines z najdłuższego podpisu osi Y („12,50 Mbit/s” nie mieściło się w stałych 58 px i było ucinane z lewej)
  const L = Math.min(110, Math.max(46, Math.max(...[0, 0.5, 1].map(f => String(fmt(fr(f))).length)) * 6.7 + 12));
  const x = t => L + (t - t0) / Math.max(1, t1 - t0) * (W - L - R), y = v => T + (1 - (Math.max(lo, Math.min(v, top)) - lo) / (top - lo)) * (H - T - B);
  const grid = [0, 0.5, 1].map(f => `<line x1="${L}" x2="${W - R}" y1="${y(fr(f))}" y2="${y(fr(f))}" class="g"/><text x="${L - 6}" y="${y(fr(f)) + 4}" text-anchor="end">${fmt(fr(f))}</text>`).join('');
  const xl = [t0, (t0 + t1) / 2, t1].map((t, i) => `<text x="${x(t)}" y="${H - 5}" text-anchor="${['start', 'middle', 'end'][i]}">${fmtT(t, range)}</text>`).join('');
  // cieniowanie: pole pod każdą linią (osobno dla każdego ciągłego odcinka, przerwy w danych zostają puste)
  const base = y(lo).toFixed(1);
  const fills = [], paths = series.map(s => {
    let d = '', f = '', seg = [];
    const close = () => { if (seg.length > 1) f += `M${seg[0][0]} ${base}L${seg.map(p => p.join(' ')).join('L')}L${seg[seg.length - 1][0]} ${base}Z`; seg = []; };
    for (const [t, v] of s.vals) {
      if (v == null || isNaN(v)) { close(); continue; }
      const p = [x(t).toFixed(1), y(v).toFixed(1)];
      d += (seg.length ? 'L' : 'M') + p[0] + ' ' + p[1]; seg.push(p);
    }
    close();
    if (f) fills.push(`<path class="f ${s.cls}" d="${f}"/>`);
    return `<path class="s ${s.cls}" d="${d}"/>`;
  }).join('');
  const legend = series.length > 1 ? `<div class="legend2">${series.map(s => `<span><i class="${s.cls}"></i>${esc(s.name)}</span>`).join('')}</div>` : '';
  // dane do dymka pod kursorem (rejestr odbudowywany przy każdym rysowaniu)
  const ci = (U.chartReg = U.chartReg || []).push({ series, fmt, t0, t1, W, L, R, range }) - 1;
  return `<svg class="chart" viewBox="0 0 ${W} ${H}" role="img" data-ci="${ci}">${grid}${(o.bad || []).map(([p, q]) => `<rect class="bad" x="${x(Math.max(p, t0)).toFixed(1)}" y="${T}" width="${Math.max(2, x(Math.min(q, t1)) - x(Math.max(p, t0))).toFixed(1)}" height="${H - T - B}"/>`).join('')}${xl}${fills.join('')}${paths}</svg>${legend}`;
}
const pctFmt = v => Math.round(v * 100) + '%', gbFmt = v => (v / 1073741824).toFixed(v < 10737418240 ? 1 : 0) + ' GB', bpsFmt = v => v >= 1048576 ? (v / 1048576).toFixed(1) + ' MB/s' : v >= 10240 ? Math.round(v / 1024) + ' KB/s' : v >= 1024 ? (v / 1024).toFixed(1) + ' KB/s' : Math.round(v) + ' B/s';
function guestCharts(d, kind, range) {
  const r = rrd(d), s = k => r.map(p => [p.time, p[k]]);
  // mały kafelek z bieżącą wartością; kliknięcie powiększa go na całą szerokość, drugie zmniejsza
  const last = v => { for (let i = v.length - 1; i >= 0; i--) if (v[i][1] != null && isFinite(v[i][1])) return v[i][1]; return null; };
  const cs = [];
  const card = (title, series, fmt, max, range) => { cs.push({ title, series, fmt, max, now: title === 'RAM' && max > 1 ? (v => v == null ? '' : `${gb(v)} / ${gb(max)} GB`)(last(series[0].vals)) : series.map(x => last(x.vals)).filter(v => v != null).map(fmt).slice(0, 2).join(' / ') }); return ''; };
  // pasek: wszystkie wykresy obok siebie, oddzielone cienką linią; kliknięty rozwija się pod nimi na całą szerokość
  const wrap = () => { const big = cs.find(c => c.title === U.chBig), n = cs.length;
    return `<section class="card chstrip"><div class="chs" style="--cn:${n};--cm:${n > 4 ? 3 : n}">${cs.map(c => `<button class="chc ${c === big ? 'on' : ''}" data-key="ch${esc(c.title)}" data-act="chBig" data-k="${esc(c.title)}" aria-expanded="${c === big}" title="${c === big ? 'Zmniejsz' : 'Powiększ'}"><span class="lab">${c.title}</span><b class="mono" data-nt>${esc(c.now)}</b>${lineChart(c.series, c.fmt, c.max, range, { mini: true })}</button>`).join('')}</div>${big ? `<div class="chbig" data-key="big">${lineChart(big.series, big.fmt, big.max, range, { wide: true })}</div>` : ''}</section>`; };
  if (kind === 'node') {
    const mt = Math.max(...r.map(p => p.memtotal || 0), 1);
    `${card('CPU', [{ name: 'CPU', cls: 'cpu', vals: s('cpu') }, { name: 'czekanie na dysk', cls: 'io', vals: s('iowait') }], pctFmt, 1, range)}
      ${card('RAM', [{ name: 'RAM', cls: 'mem', vals: s('memused') }], gbFmt, mt, range)}
      ${card('Sieć', [{ name: 'pobieranie', cls: 'net', vals: s('netin') }, { name: 'wysyłanie', cls: 'up', vals: s('netout') }], bpsFmt, 0, range)}
      ${r.some(p => p.diskread != null) ? card('Dysk', [{ name: 'odczyt', cls: 'net', vals: s('diskread') }, { name: 'zapis', cls: 'io', vals: s('diskwrite') }], bpsFmt, 0, range) : ''}
      ${card('Obciążenie', [{ name: 'load', cls: 'cpu', vals: s('loadavg') }], v => v.toFixed(1), 0, range)}
      ${r.some(p => p.swaptotal) ? card('Swap', [{ name: 'swap', cls: 'io', vals: s('swapused') }].concat(r.some(p => p.arcsize) ? [{ name: 'ZFS ARC', cls: 'net', vals: s('arcsize') }] : []), gbFmt, Math.max(...r.map(p => p.swaptotal || 0), 1), range) : ''}
      ${r.some(p => p.pressurecpusome != null) ? card('Przestoje', [{ name: 'CPU', cls: 'cpu', vals: s('pressurecpusome') }, { name: 'dysk', cls: 'io', vals: s('pressureiosome') }, { name: 'RAM', cls: 'mem', vals: s('pressurememorysome') }], v => v.toFixed(1) + '%', 0, range) : ''}`;
    return wrap();
  }
  const mm = Math.max(...r.map(p => p.maxmem || 0), 1);
  `${card('CPU', [{ name: 'CPU', cls: 'cpu', vals: s('cpu') }], pctFmt, 0, range)}
    ${card('RAM', [{ name: 'RAM', cls: 'mem', vals: s('mem') }], gbFmt, mm, range)}
    ${card('Sieć', [{ name: 'pobieranie', cls: 'net', vals: s('netin') }, { name: 'wysyłanie', cls: 'up', vals: s('netout') }], bpsFmt, 0, range)}
    ${card('Dysk', [{ name: 'odczyt', cls: 'net', vals: s('diskread') }, { name: 'zapis', cls: 'io', vals: s('diskwrite') }], bpsFmt, 0, range)}`;
  return wrap();
}
const taskName = t => ({ vzstart: 'uruchomienie', vzshutdown: 'wyłączenie', vzreboot: 'restart', vzstop: 'zatrzymanie', qmstart: 'uruchomienie', qmshutdown: 'wyłączenie', qmreboot: 'restart', qmstop: 'zatrzymanie', vzdump: 'backup', vzsnapshot: 'migawka', qmsnapshot: 'migawka', vzrollback: 'cofnięcie migawki', qmrollback: 'cofnięcie migawki', vzdelsnapshot: 'usunięcie migawki', qmdelsnapshot: 'usunięcie migawki', aptupdate: 'lista pakietów', vncproxy: 'konsola', vncshell: 'konsola', termproxy: 'konsola', push_file: 'wgranie pliku', pull_file: 'pobranie pliku', vzcreate: 'utworzenie', qmcreate: 'utworzenie', vzdestroy: 'usunięcie', qmdestroy: 'usunięcie', vzrestore: 'odtworzenie', qmrestore: 'odtworzenie', vzmigrate: 'przeniesienie', qmigrate: 'przeniesienie', imgdel: 'usunięcie kopii', download: 'pobranie pliku', resize: 'powiększenie dysku', startall: 'start wszystkich', stopall: 'zatrzymanie wszystkich', srvreload: 'usługa', imgcopy: 'kopia obrazu' }[t.type] || t.type);
const taskErr = s => /^job errors$/.test(s) ? 'zakończone z błędami' : /interrupted by signal|^received interrupt/.test(s) ? 'przerwane' : s;
function tasksList(list, name) {
  if (!list || !list.length) return '<div class="mut" style="font-size:13px">brak</div>';
  return `<div class="lgrid tgrid">${list.slice(0, 12).map(t => {
    const ok = t.status === 'OK', run = !t.endtime;
    const go = t.upid && !isView();
    return `<div class="lrow ${go ? 'go' : ''}" data-key="${esc(t.upid || t.starttime + t.type + t.id)}" ${go ? `data-act="bkLog" data-upid="${esc(t.upid)}" data-t="${esc(t.type === 'vzdump' ? name || '' : taskName(t))}" role="button" title="Pokaż przebieg"` : ''}><span>${run ? `<span class="pill acc">${spin}trwa</span>` : ok ? `<span class="pill ok">${I('check')}OK</span>` : `<span class="pill bad" title="${esc(taskErr(t.status || ''))}">${I('x')}błąd</span>`}</span><b>${esc(taskName(t))}</b><span class="mono mut tid">${esc(t.id || '')}</span><span class="mut">${new Date(t.starttime * 1000).toLocaleString('pl-PL', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' })}</span><span class="bad terr" style="font-size:12px;white-space:normal">${!ok && !run ? esc(taskErr(t.status || '')) : ''}</span><span class="mut mono luser" style="font-size:11px;text-align:right">${esc((t.user || '').replace(/!.*/, ''))}</span></div>`;
  }).join('')}</div>`;
}
// karta hosta: to, co Proxmox pokazuje w Summary, Network i Datacenter → Backup (tylko odczyt)
function nodeInfo(d) {
  const st = d.node;
  if (!st) return '';
    const kv = (k, v) => v ? `<div class="stat"><span class="mut">${k}</span><span>${v}</span></div>` : '';
    const ci = st.cpuinfo || {}, sw = st.swap || {}, bi = st['boot-info'] || {};
    return `<div class="col ninfo" style="gap:7px">
      ${kv('Procesor', esc(`${ci.cpus || '?'} × ${ci.model || '?'} (${ci.sockets || 1} ${plural(ci.sockets || 1, 'gniazdo', 'gniazda', 'gniazd')})`))}
      ${kv('Jądro', esc((st.kversion || '').replace(/ #.*?(\(|$)/, ' $1').trim()))}
      ${kv('Uruchamianie', esc((bi.mode || '').toUpperCase() + (bi.secureboot ? ' · Secure Boot' : '')))}
      ${kv('Wersja', esc(st.pveversion || ''))}
      ${kv('Obciążenie', esc((st.loadavg || []).join(' · ')))}
      ${st.wait != null ? kv('Czekanie na dysk (IO delay)', (st.wait * 100).toFixed(2) + '%') : ''}
      ${sw.total ? `<div><div class="stat"><span class="mut">Swap</span><span class="mono">${gb(sw.used)} / ${gb(sw.total)} GB</span></div>${bar(sw.used / sw.total)}</div>` : ''}
      ${st.ksm ? kv('KSM (współdzielona pamięć)', gbFmt(st.ksm.shared || 0)) : ''}</div>`;
}
// magazyny: kafelek z zajętością, a po kliknięciu wykres z historii Proxmoxa (ten sam okres co wykresy wyżej)
// i kontenery, które w tym czasie urosły
function storLoad(g, s, act) {
  const r = g.range, k = s + '|' + r + '|' + act, c = (g.stC = g.stC || {})[k];
  if (!s || (c && (c.busy || Date.now() - c.at < 120000))) return;
  const n = g.stC[k] = { busy: true, at: Date.now(), d: c && c.d };
  call('storageHist', { name: s, range: r, act }).then(d => { n.d = d; n.err = ''; }).catch(e => { n.err = e.message || String(e); }).finally(() => { n.busy = false; n.at = Date.now(); if (U.guest === g && U.view === 'maszyna') render(); });
}
const dltFmt = b => Math.abs(b) < 5e7 ? T('bez zmian') : (b > 0 ? '+' : '−') + B0(Math.abs(b));
// skala wokół danych, ale nie ciaśniej niż 1% nośnika – inaczej zwykłe drgania wyglądałyby jak skok
function storScale(v) {
  const a = v[0], z = v[v.length - 1], u = v.map(p => p.used), hi = Math.max(...u), lo = Math.min(...u), span = Math.max(hi - lo, z.total * .01, 1e8), mid = (hi + lo) / 2;
  return { a, z, dl: z.used - a.used, hi, span, min: Math.max(0, mid - span * .6), max: mid + span * .6 };
}
// mały wykres w kafelku magazynu
function storMini(g, s) {
  storLoad(g, s, '');
  const c = g.stC[s + '|' + g.range + '|'], v = c && c.d ? c.d.points.filter(p => p.used != null) : [];
  if (v.length < 2) return `<div class="stmini"></div><small class="mut">${c && c.busy ? spin : 'brak danych w tym zakresie'}</small>`;
  const { a, z, dl, min, max } = storScale(v), x = p => ((p.t - a.t) / Math.max(1, z.t - a.t) * 200).toFixed(1), y = p => (38 - (p.used - min) / (max - min) * 36).toFixed(1), d = v.map(p => x(p) + ' ' + y(p)).join('L');
  return `<svg class="stmini chart" viewBox="0 0 200 40" preserveAspectRatio="none" aria-hidden="true"><path class="f mem" d="M0 40L${d}L200 40Z"/><path class="s mem" vector-effect="non-scaling-stroke" d="M${d}"/></svg><small class="mut"><span>w tym okresie:</span> <b class="${dl > z.total * .02 ? 'sec' : ''}" data-nt>${dltFmt(dl)}</b></small>`;
}
function storHistHTML(g) {
  storLoad(g, g.stor, 'ct');
  const c = g.stC[g.stor + '|' + g.range + '|ct'], d = c && c.d;
  if (!d) return c && c.err ? `<div class="bad" style="font-size:13px">${esc(c.err)}</div>` : `<div class="mut">${spin} pobieram…</div>`;
  const v = d.points.filter(p => p.used != null);
  if (v.length < 2) return '<div class="mut" style="font-size:13px">brak danych w tym zakresie</div>';
  const { a, z, dl, hi, span, min, max } = storScale(v);
  const fmt = b => hi >= 1e12 ? (b / 1e12).toFixed(span < 5e10 ? 3 : 2) + ' TB' : (b / 1e9).toFixed(span < 5e9 ? 2 : span < 5e10 ? 1 : 0) + ' GB';
  const days = dl > z.total * .005 && ['week', 'month', 'year'].includes(g.range) ? (z.total - z.used) / (dl / ((z.t - a.t) / 86400)) : 0;
  const gs = (d.guests || []).filter(x => Math.abs(x.delta) >= 5e7).slice(0, 8), mx = Math.max(...gs.map(x => Math.abs(x.delta)), 1);
  return `<div class="row" style="gap:6px 14px;font-size:13px"><b data-nt>${esc(g.stor)}</b><span><span class="mut">w tym okresie:</span> <b class="${dl > z.total * .02 ? 'sec' : ''}" data-nt>${dltFmt(dl)}</b></span>${days > 0 && days < 730 ? `<span><span class="mut">w tym tempie zapełni się za ok.</span> <b class="${days < 60 ? 'sec' : ''}"><span data-nt>${days > 60 ? Math.round(days / 30) : Math.max(1, Math.round(days))}</span> <span>${days > 60 ? 'mies.' : 'dni'}</span></b></span>` : ''}${c.busy ? spin : ''}</div>
    ${lineChart([{ name: T('zajęte'), cls: 'mem', vals: d.points.map(p => [p.t, p.used]) }], fmt, max, g.range, { wide: true, min })}
    ${(d.guests || []).length ? `<div class="row"><div class="lab">Kontenery w tym okresie</div><span data-hint="here">Zmiana zajętości głównego dysku od początku do końca wybranego okresu. Miejsce po skasowanych plikach wraca na magazyn dopiero po odzyskaniu (Narzędzia → Odzyskaj miejsce).</span></div>
      ${gs.length ? `<div class="lgrid stgr">${gs.map(x => `<div class="lrow" data-key="g${x.id}"><span class="kind" data-nt>CT ${x.id}</span><button class="linkbtn" data-act="openGuest" data-kind="lxc" data-id="${x.id}" data-name="${esc(x.name)}" data-nt>${esc(x.name)}</button><div class="bar"><i style="width:${Math.max(2, Math.abs(x.delta) / mx * 100)}%;background:var(--${x.delta > 0 ? 'sec' : 'ok'})"></i></div><b class="mono" style="text-align:right" data-nt>${dltFmt(x.delta)}</b><span class="mono mut" style="text-align:right" data-nt>${B0(x.used)}</span></div>`).join('')}</div>` : '<div class="mut" style="font-size:13px">żaden kontener nie zmienił zajętości</div>'}` : ''}`;
}
function storCard(g, d) {
  const l = (d.storage || []).filter(x => x.active);
  if (!l.length) return d.storage || (g.errs && g.errs.backups && g.errs.backups.storage) ? '<div class="mut" style="font-size:13px">brak</div>' : `<div class="mut">${spin}</div>`;
  const can = !isView();
  return `<div class="dks">${l.map(x => { const on = can && g.stor === x.storage; return `<div class="dkw" data-key="st${esc(x.storage)}"><button class="dk ${on ? 'on' : ''}" ${can ? `data-act="storOpen" data-v="${esc(x.storage)}" aria-expanded="${on}"` : 'disabled'}><span class="dkn"><b data-nt>${esc(x.storage)}</b> <span class="dim" data-nt>${esc(x.type)}</span></span><span class="dkb">${bar((x.used || 0) / (x.total || 1))}</span><span class="mono dku" data-nt>${tb(x.used || 0)} / ${tb(x.total || 0)}</span>${can ? storMini(g, x.storage) : ''}</button>${on ? `<div class="dkd col">${storHistHTML(g)}</div>` : ''}</div>`; }).join('')}</div>`;
}
// sieć hosta: karta fizyczna i most, a pod nimi maszyny z VLAN-em, adresem i MAC-iem
function hostNetLoad(force) {
  const a = U.hnet = U.hnet || {};
  if (a.busy || !force && a.at && Date.now() - a.at < 60000) return a;
  a.busy = true;
  setTimeout(() => { if (force) render(); call('hostNet', { start: !!force }).then(r => { a.info = r; a.err = ''; }).catch(e => { a.err = e.message || String(e); }).finally(() => { a.busy = false; a.at = Date.now(); render(); }); }, 0);
  return a;
}
const spdTxt = n => !n ? '' : n >= 1000 ? (n / 1000).toLocaleString('pl-PL') + ' Gb/s' : n + ' Mb/s';
function hostNetBody(d) {
  const a = hostNetLoad(), i = a.info;
  if (!i) return a.err ? `<div class="bad" style="font-size:13px">${esc(a.err)}</div>` : `<div class="mut">${spin}</div>`;
  const note = Object.fromEntries((d.network || []).map(x => [x.iface, (x.comments || '').trim()])), nat = (x, y) => x.localeCompare(y, 'pl', { numeric: true });
  const at = n => i.guests.flatMap(g => g.nets.filter(x => x.br === n).map(x => ({ g, x }))), kids = n => i.ifs.filter(x => x.in === n);
  // grupa = most albo karta z własnym adresem; karty i bondy należące do mostu stoją w jego nagłówku
  const grp = i.ifs.filter(x => !x.in && (x.kind === 'bridge' || (x.ips || []).length || kids(x.name).length)).sort((x, y) => (at(y.name).length > 0) - (at(x.name).length > 0) || nat(x.name, y.name));
  const free = i.ifs.filter(x => x.kind === 'eth' && !x.in && !grp.includes(x)), known = new Set(grp.map(x => x.name)), lost = i.guests.flatMap(g => g.nets.filter(x => !known.has(x.br)).map(x => ({ g, x })));
  const ip = v => `<button class="netip mono" data-act="ipCopy" data-v="${esc(v.split('/')[0])}" title="Kopiuj adres" data-nt>${esc(v)}</button>`;
  const port = p => { const u = kids(p.name); return `<span class="nmp"><i class="dot ${p.up ? 'ok' : 'off'}"></i><b class="mono" data-nt>${esc(p.name)}</b> <span class="mut">${p.up ? `<span data-nt>${spdTxt(p.speed)}</span>` : 'brak łącza'}</span></span>` + (u.length ? u.map(port).join('') : ''); };
  const row = ({ g, x }) => `<div class="nmr ${g.run ? '' : 'off'}" data-key="${g.kind}${g.id}${esc(x.name)}"><span class="nmn"><span class="kind ${g.kind === 'qemu' ? 'k-VM' : ''}" data-nt>${g.kind === 'qemu' ? 'VM' : 'CT'} ${g.id}</span><button class="linkbtn" data-act="openGuest" data-kind="${g.kind}" data-id="${g.id}" data-name="${esc(g.name)}" data-nt>${esc(g.name)}</button></span><span class="nmv">${x.vlan ? `<span class="pill acc" data-nt>VLAN ${x.vlan}</span>` : '<span class="dim">–</span>'}</span><span class="nmi">${x.ip ? ip(x.ip) : `<span class="mut">${g.run ? 'bez adresu' : 'wyłączona'}</span>`}${x.dhcp ? ' <span class="pill ghost">DHCP</span>' : ''}</span><span class="mono mut nmm" data-nt>${esc((x.mac || '').toUpperCase())}</span><span class="mono mut nme" data-nt>${esc(x.name)}</span></div>`;
  return `<div class="nmt">${grp.map(b => { const l = at(b.name), k = kids(b.name); return `<div class="nmg" data-key="b${esc(b.name)}"><div class="nmh">${b.kind === 'bridge' ? (k.length ? k.map(port).join('') : '<span class="mut">bez karty</span>') + `<span class="dim">→</span><b class="mono" data-nt>${esc(b.name)}</b>` : port(b)}${(b.ips || []).map(v => `<span class="nmh2"><span class="mut">host</span> ${ip(v)}</span>`).join('')}${b.gw ? `<span class="mut"><span>brama</span> <span class="mono" data-nt>${esc(b.gw)}</span></span>` : ''}${note[b.name] ? `<span class="mut" data-nt>${esc(note[b.name])}</span>` : ''}</div>${l.length ? `<div class="nmr nmhd"><span>Maszyna</span><span>VLAN</span><span>Adres</span><span>MAC</span><span>Karta</span></div>${l.map(row).join('')}` : '<div class="dim nm0">bez maszyn</div>'}</div>`; }).join('')}
    ${lost.length ? `<div class="nmg" data-key="lost"><div class="nmh"><b>Bez mostu na tym hoście</b></div>${lost.map(row).join('')}</div>` : ''}
    ${free.length ? `<div class="nmg" data-key="free"><div class="nmh"><b>Wolne karty</b>${free.map(port).join('')}</div></div>` : ''}</div>
    <div class="row"><span class="mut" style="font-size:12px"><span>odczyt</span> ${whenHTML(i.at)}</span><button class="btn sm ico" data-act="hnAgain" title="Odczytaj ponownie" aria-label="Odczytaj ponownie" ${a.busy ? 'disabled' : ''}>${a.busy ? spin : I('rot', 's')}</button>${a.err ? `<span class="bad" style="font-size:12.5px">${esc(a.err)}</span>` : ''}</div>`;
}
function nodeExtras(d) {
  const out = { jobs: '', nj: '', nb: 0 };
  if (d.jobs) {
    const nb = d.notbacked || [];
    out.nj = d.jobs.length; out.nb = nb.length; out.jobs = `
      ${d.jobs.length ? `<div class="tblw"><table class="tbl phc wide"><thead><tr><th></th><th>Harmonogram</th><th>Następny</th><th>Magazyn</th><th>Maszyny</th><th>Przechowywanie</th></tr></thead><tbody>
      ${d.jobs.map(j => `<tr data-key="j${esc(j.id)}"><td>${j.enabled === 0 || j.enabled === '0' ? '<span class="pill ghost">wył.</span>' : `<span class="ok">${I('check', 's')}</span>`}</td><td><b>${j.schedule ? schedHTML(j.schedule) : ''}</b></td><td>${+j['next-run'] ? whenHTML(+j['next-run']) : '<span class="dim">–</span>'}</td><td><span class="pill ghost" data-nt>${esc(j.storage || '')}</span></td><td style="white-space:normal">${j.all == 1 ? '<span>wszystkie</span>' + (j.exclude ? ` <span class="mut">· <span>poza</span> <span data-nt>${esc(vmNames(j.exclude))}</span></span>` : '') : `<span data-nt>${esc(j.vmid ? vmNames(j.vmid) : j.pool || '')}</span>`}</td><td class="mut" style="font-size:12.5px">${bkKeepHTML(j['prune-backups'])}</td></tr>`).join('')}</tbody></table></div>` : '<div class="mut">brak zadań backupu</div>'}
      ${nb.length ? `<div class="banner warnb" style="margin:4px 0 0">Bez żadnego zadania backupu: ${nb.map(x => `<b>${x.type === 'qemu' ? 'VM' : 'CT'} ${esc(x.vmid)}</b> ${esc(x.name || '')}`).join(', ')}</div>` : d.jobs.length ? `<div class="ok" style="font-size:12.5px">${I('check', 's')} każda maszyna ma zadanie backupu</div>` : ''}`;
  }
  return out;
}
// „root@nas.example.com” → „nas”; adres IP zostaje cały
const shortHost = t => { const h = String(t).replace(/^.*@/, ''); return /^\d+(\.\d+){3}(:\d+)?$/.test(h) ? h.replace(/:\d+$/, '') : h.replace(/\..*$/, ''); };
// nazwa, którą maszyna ma sama, bez własnej nazwy z Baldura
const hostReal = t => { const s = statusOf(t); return (s && s.kv && s.kv.host) || hostName(t); };
const hostName = t => { const s = statusOf(t); return (s && s.kv && s.kv.hostname) || shortHost(t); };
const termBtn = (tgt, cls = '') => { if (!S.shell) return ''; const o = (S.terms || []).find(x => x.target === tgt); return `<button class="btn ${cls} ${o ? 'on' : ''}" data-act="termOpen" data-t="${esc(tgt)}" title="${o ? 'wróć do otwartego terminala' : 'otwórz terminal'}">${I('term', cls ? 's' : '')}Terminal${o ? ' ●' : ''}</button>`; };
// karta hosta spoza Proxmoxa (PBS, nas1): stan z SSH, terminal, dysk, restart
function viewHost(g) {
  const t = g.t, s = statusOf(t), kind = t === S.cfg.Pbs ? 'PBS' : t === S.cfg.Pve ? 'PVE' : 'HOST', ok = s && !s.err, pbs = kind === 'PBS';
  const m = machines().find(x => x.target === t && x.kind === kind), ac = ok ? appCols('host:' + t, m ? m.key : '') : null;
  if (pbs) hostHist(g);
  const h = g.rrdC && (g.rrdC[g.range] || g.rrdC[g.shown]), ds = (s && s.ds) || [];
  const kv = (s && s.kv) || {}, mem = (kv.mem || '').split(' ').map(Number), disk = (kv.disk || '').split(' ').map(Number), row = (k, v) => v ? `<div class="stat"><span class="mut">${k}</span><span>${v}</span></div>` : '';
  const stan = () => !s ? `<div class="mut">${spin}</div>` : s.err ? `<div class="bad" style="font-size:13px">${esc(s.err)}</div>` : `<div class="col ninfo" style="gap:7px">${row('System', esc(kv.product || kv.os || ''))}${row('Jądro', esc(kv.kernel || ''))}${row('Obciążenie', kv.load ? `<span data-nt>${esc(kv.load.split(' ')[0])}</span> <span class="mut">(${esc(kv.cpus)} CPU)</span>` : '')}
      ${mem[0] ? `<div><div class="stat"><span class="mut">RAM</span><span class="mono">${gb(mem[0] - mem[1])} / ${gb(mem[0])} GB</span></div>${bar((mem[0] - mem[1]) / mem[0])}</div>` : ''}${disk[1] ? `<div><div class="stat"><span class="mut">dysk /</span><span class="mono">${gd(disk[0])} / ${gd(disk[1])} GB</span></div>${bar(disk[0] / disk[1])}</div>` : ''}${row('Odpowiedź', rtt(s))}${(s.temps || []).length ? row('Temperatury', tempPills(s.temps)) : ''}${kv.reboot ? row('Restart', `<span class="pill sec">${I('rot')}${kv.reboot === 'pakiety' ? 'potrzebny po aktualizacji' : esc(kv.reboot)}</span>`) : ''}</div>`;
  const stores = () => `<div class="dks">${ds.map(x => { const s3 = h && (h.s3 || []).includes(x.name) || !h && dsOnRoot(x, disk), v = ((h && h.stores || {})[x.name] || []).filter(q => q.used != null), dl = v.length > 1 ? v[v.length - 1].used - v[0].used : 0;
      return `<div class="dkw" data-key="ds${esc(x.name)}"><div class="dk still"><span class="dkn"><b data-nt>${esc(x.name)}</b>${s3 ? ' <span class="dim">S3</span>' : ''}</span>${s3 ? '<span class="mut dks3">Kopie leżą w chmurze. Tu widać tylko lokalną pamięć podręczną, na dysku systemowym.</span>' : `<span class="dkb">${bar(x.used / x.total)}</span><span class="mono dku" data-nt>${tb(x.used)} / ${tb(x.total)}</span>${v.length > 1 ? `<div class="stmini">${miniChart([{ name: T('zajęte'), cls: 'mem', vals: v.map(q => [q.time, q.used]) }], gbFmt, x.total, g.range, {})}</div><small class="mut"><span>w tym okresie:</span> <b data-nt>${dltFmt(dl)}</b></small>` : ''}`}</div></div>`; }).join('')}</div>`;
  return `<div class="top">${backTo('data-act="view" data-v="monitoring"', 'Monitoring')}<span class="kind k-${kind}">${kind}</span><h1>${esc(hostName(t))}</h1>${kind === 'HOST' ? `<button class="btn sm ico hnm" data-act="hostNm" title="Zmień nazwę" aria-label="Zmień nazwę">${I('pen', 's')}</button>` : ''}
      <span class="pill ${ok ? 'ok' : s ? 'bad' : 'ghost'}">${ok ? '● działa ' + upFor(s) : s ? 'brak połączenia' : '–'}</span>${updPill(m, 'host')}${kind === 'PVE' ? '' : tagEdit({ type: 'host', tags: hostTags(t) })}${pbs || isView() ? '' : `<span data-hint="here">Baldur łączy się z tą maszyną po SSH. Nie ma jej w Proxmoxie, więc nie ma też wykresów, migawek ani kopii.</span>`}<div class="grow"></div>
      <span class="ttools">${termBtn('host:' + t)}<button class="btn" data-act="diskOpen" data-t="host:${esc(t)}" data-n="${esc(g.name)}">${I('pie')}Dysk</button><button class="btn" data-act="spOpen" data-t="host:${esc(t)}" data-n="${esc(g.name)}" title="Mierzy łącze tej maszyny do Internetu (ok. pół minuty)">${I('gauge')}Prędkość</button>${ok ? `<button class="btn" data-act="putPick" title="Wgraj pliki na tę maszynę; można je też upuścić na stronę">${I('ul')}Wgraj plik</button>` : ''}</span><span class="pwr"><button class="btn viol" data-act="rebootHost" data-t="${esc(t)}" ${busy() || !ok ? 'disabled' : ''}>${I('rot')}Restart…</button></span></div>
    ${netLine(((U.apps || {})['host:' + t] || {}).info && U.apps['host:' + t].info.nets)}
    ${pbs ? `<div class="row"><div class="seg" style="margin:0">${RANGES.map(([v, x]) => `<button class="${g.range === v ? 'on' : ''}" data-act="grange" data-v="${v}">${x}</button>`).join('')}</div>${g.hb ? spin : ''}<span class="mut" style="font-size:12px"><span>historia z serwera kopii</span>${g.at ? ' · ' + new Date(g.at).toLocaleTimeString('pl-PL', { hour: '2-digit', minute: '2-digit', second: '2-digit' }) : ''}</span></div>
    ${h ? `<div class="gch${g.rrdC[g.range] ? '' : ' old'}">${guestCharts(h, 'node', g.rrdC[g.range] ? g.range : g.shown)}</div>` : g.err ? `<div class="banner badb">${esc(g.err)}</div>` : `<div class="card empty">${spin} pobieram…</div>`}` : ''}
    ${tabPanel('host', [{ k: 'stan', t: 'Stan', n: '', bad: !!(s && (s.err || kv.reboot)), body: stan }, pbs && ds.length && { k: 'magazyny', t: 'Magazyny', n: ds.length, bad: ds.some(x => x.total && x.used / x.total > .9), body: stores },
      ac && ac.db && { k: 'docker', t: 'Docker', n: ac.dn, bad: ac.dbad, body: () => `<div class="aptab">${ac.db}</div>` }, ac && { k: 'uslugi', t: 'Usługi', n: ac.sn, bad: ac.sbad, body: () => `<div class="aptab">${ac.sb}</div>` },
      ok && smTab('host:' + t),
      updTab(m)])}`;
}
// magazyn o tym samym rozmiarze i zajętości co dysk systemowy to jego kawałek (np. pamięć podręczna S3), a nie osobne miejsce
const dsOnRoot = (x, disk) => { const t = disk[1]; return !!t && Math.abs(x.total - t * (x.total / t > 512 ? 1024 : 1)) / x.total < .01 && Math.abs(x.used - disk[0] * (x.total / t > 512 ? 1024 : 1)) / x.total < .02; };
// historia serwera kopii: zapisuje ją sam PBS; odświeżana co minutę, gdy karta jest otwarta
function hostHist(g, force) {
  g.rrdC = g.rrdC || {}; const r = g.range, c = g.rrdC[r];
  if (g.hb || !force && (c && Date.now() - c.at < 60000 || g.errAt && Date.now() - g.errAt < 60000)) return;
  g.hb = true;
  call('pbsHist', { range: r }).then(d => { g.rrdC[r] = Object.assign(d, { at: Date.now() }); g.at = Date.now(); g.err = ''; if (g.range === r) g.shown = r; }).catch(e => { g.err = e.message || String(e); g.errAt = Date.now(); })
    .finally(() => { g.hb = false; if (U.guest === g && U.view === 'maszyna') render(); });
}
const cardDay = t => t ? new Date(t * 1000).toLocaleString('pl-PL', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' }) : '';
// kopie robione regularnie: spóźniona, gdy od ostatniej minęło ponad dwa i pół zwykłego odstępu (co najmniej 3 dni)
function bkLate(l) {
  if (!l.length) return false;
  const t = l.map(x => x.ctime).slice(0, 8), gaps = t.slice(1).map((x, i) => t[i] - x).sort((a, b) => a - b), g = gaps.length ? gaps[gaps.length >> 1] : 7 * 86400;
  return Date.now() / 1000 - t[0] > Math.max(3 * 86400, g * 2.5);
}
function viewGuest() {
  const g = U.guest;
  if (!g) { U.view = 'monitoring'; return viewMonitor(); }
  if (g.kind === 'host') return viewHost(g);
  if (!g.data) guestLoad();
  const live = U.mon && U.mon.items.find(x => (g.kind === 'node' ? x.type === 'node' : String(x.id) === String(g.id)));
  const shown = g.rrdC[g.range] ? g.range : g.shown, d = Object.assign({}, g.data, g.rrdC[shown], { errors: Object.assign({}, g.errs.info, g.errs.backups) });
  const st = live ? live.status : (d.status && d.status.status) || '?';
  const run = st === 'running' || st === 'online', top = live || (d.status && d.status.status && g.kind !== 'node' ? { type: g.kind, id: g.id, tags: d.status.tags || '', uptime: +d.status.uptime || 0 } : null);
  const kind = g.kind === 'node' ? 'PVE' : g.kind === 'lxc' ? 'CT ' + g.id : 'VM ' + g.id;
  const b = (act, ic, txt, cls = '') => `<button class="btn ${cls}" data-act="gact" data-a="${act}" ${pendingFor(g) ? 'disabled' : ''}>${I(ic)}${txt}</button>`;
  // maszyna wirtualna, do której Baldur łączy się też po SSH (np. PBS) – terminal i dysk przez to połączenie
  const sshT = g.kind === 'qemu' ? S.targets.find(t => t !== S.cfg.Pve && hostReal(t) === g.name) : '';
  const tgt = g.kind === 'node' ? 'host:' + S.cfg.Pve : g.kind === 'lxc' ? 'ct:' + g.id : sshT ? 'host:' + sshT : '';
  const tools = tgt ? `${run ? termBtn(tgt) : ''}${run ? `<button class="btn" data-act="diskOpen" data-t="${esc(tgt)}" data-n="${esc(g.name)}">${I('pie')}Dysk</button><button class="btn" data-act="spOpen" data-t="${esc(tgt)}" data-n="${esc(g.name)}" title="Mierzy łącze tej maszyny do Internetu (ok. pół minuty)">${I('gauge')}Prędkość</button><button class="btn" data-act="putPick" title="Wgraj pliki na tę maszynę; można je też upuścić na stronę">${I('ul')}Wgraj plik</button>` : ''}${g.kind === 'lxc' ? `<button class="btn" data-act="ctOpen">${I('cog')}Opcje</button>` : ''}${g.kind === 'node' ? `<button class="btn" data-act="noOpen">${I('cog')}Opcje</button>` : ''}${g.kind === 'node' ? '' : '<span class="vsep"></span>'}` : '<span class="phbr"></span>';
  const actions = (tgt && tools.includes('<button') ? `<span class="ttools">${tools.replace('<span class="vsep"></span>', '')}</span>` : tools) + (g.kind === 'node' ? (isView() ? '' : `<span class="pwr"><button class="btn viol" data-act="rebootHost" data-t="${esc(S.cfg.Pve)}" ${busy() ? 'disabled' : ''}>${I('rot')}Restart…</button></span>`) : run ? `<span class="pwr">${b('shutdown', 'power', 'Wyłącz', 'danger')}${b('reboot', 'rot', 'Restart', 'viol')}${b('stop', 'stop', 'Zatrzymaj', 'purp')}</span>` : (g.kind === 'lxc' && st && !isView() ? `<span class="pwr"><button class="btn danger" data-act="ctRmOpen" ${pendingFor(g) || busy() ? 'disabled' : ''}>${I('trash')}Usuń…</button>${b('start', 'play', 'Uruchom', 'go')}</span>` : b('start', 'play', 'Uruchom', 'go')));
  const snaps = ((d.snapshots) || []).filter(s => s.name !== 'current').sort((a, b) => (b.snaptime || 0) - (a.snaptime || 0));
  const backups = ((d.backups) || []).sort((a, b) => b.ctime - a.ctime);
  const soft = d.errors || {};
  const now = new Date(), pad = n => String(n).padStart(2, '0');
  const sf = d.snapFeature, noSnap = !!sf && 'hasFeature' in sf && !(sf.hasFeature === true || +sf.hasFeature > 0);
  const defSnap = `reczna${now.getFullYear()}${pad(now.getMonth() + 1)}${pad(now.getDate())}${pad(now.getHours())}${pad(now.getMinutes())}`;
  const pend = pendingFor(g);
  const tk0 = (d.tasks || [])[0], late = bkLate(backups.filter(x => !bkPart(x))), tbad = !!(tk0 && tk0.endtime && tk0.status !== 'OK' && !/^WARN/.test(tk0.status || ''));
  const mk = machines().find(x => g.kind === 'node' ? x.kind === 'PVE' : g.kind === 'lxc' ? x.kind === 'CT' && String(x.id) === String(g.id) : sshT && x.kind !== 'CT' && x.target === sshT);
  const ac = run && (tgt || g.kind === 'node') ? appCols(tgt, mk ? mk.key : g.kind === 'lxc' ? 'CT|' + S.cfg.Pve + '|' + g.id : '') : null;
  const snapBody = () => `<div class="row">${noSnap ? '<span data-hint="here">Tak zgłasza Proxmox. Zwykle dysk albo punkt montowania leży na magazynie, który nie robi migawek.</span>' : ''}<div class="grow"></div>${noSnap ? '' : `<input class="inp mono snapn" data-act="snapName" value="${esc(U.snapName || defSnap)}" style="width:190px;min-height:32px" aria-label="Nazwa migawki"><button class="btn sm" data-act="gact" data-a="snapshot" ${pend ? 'disabled' : ''}>${I('cam', 's')}Zrób migawkę</button>`}</div>
        ${noSnap ? '<div class="mut" style="font-size:13px">Ta maszyna nie obsługuje migawek.</div>' : ''}
        ${soft.snapshots ? `<div class="sec" style="font-size:12.5px">${esc(soft.snapshots)}</div>` : snaps.length ? snaps.map(s => `<div class="snrow" data-key="s${esc(s.name)}"><div class="snt"><b class="mono">${esc(s.name)}</b><span class="mut">${s.snaptime ? new Date(s.snaptime * 1000).toLocaleString('pl-PL', { day: '2-digit', month: '2-digit', year: '2-digit', hour: '2-digit', minute: '2-digit' }) : ''}</span><span class="mut" style="white-space:normal">${esc((s.description || '').trim())}</span></div><button class="btn sm" data-act="gact" data-a="rollback" data-s="${esc(s.name)}" ${pend ? 'disabled' : ''}>Cofnij do…</button><button class="btn sm ico danger" title="Usuń" aria-label="Usuń" data-act="gact" data-a="delsnapshot" data-s="${esc(s.name)}" ${pend ? 'disabled' : ''}>${I('trash', 's')}</button></div>`).join('') : d.snapshots ? (noSnap ? '' : '<div class="mut" style="font-size:13px">brak migawek</div>') : `<div class="mut">${spin}</div>`}`;
  const bkBody = () => `<div class="row"><span class="mut" style="font-size:12.5px"><span>magazyn</span> <span data-nt>${esc(S.cfg.BackupSto || 'pbs')}</span></span><div class="grow"></div><button class="btn sm" data-act="gact" data-a="backup" ${pend ? 'disabled' : ''}>${I('save', 's')}Zrób backup</button></div>
        ${soft.backups ? `<div class="sec" style="font-size:12.5px">${esc(soft.backups)}</div>` : backups.length ? bkCopyRows(backups.slice(0, 10).map(x => Object.assign({ verified: (x.verification || {}).state }, x)), g.id, g.name) + (backups.length > 10 ? `<div class="mut" style="font-size:12px">i ${backups.length - 10} starszych</div>` : '') + (v => v ? `<div class="row" style="justify-content:flex-end">${v}</div>` : '')(bkVerAll(backups, g.id)) : d.backups ? '<div class="mut" style="font-size:13px">brak backupów</div>' : `<div class="mut">${spin}</div>`}`;
  const nx = g.kind === 'node' && g.data ? nodeExtras(d) : {}, nodeTabs = g.kind !== 'node' ? [] : [
    { k: 'magazyny', t: 'Magazyny', n: (d.storage || []).filter(x => x.active).length || '', bad: (d.storage || []).some(x => x.active && x.total && x.used / x.total > .9), body: () => storCard(g, d) },
    ac && ac.db && { k: 'docker', t: 'Docker', n: ac.dn, bad: ac.dbad, body: () => `<div class="aptab">${ac.db}</div>` },
    ac && { k: 'uslugi', t: 'Usługi', n: ac.sn, bad: ac.sbad, body: () => `<div class="aptab">${ac.sb}</div>` },
    mk && updTab(mk),
    smTab('host:' + S.cfg.Pve),
    { k: 'zadania', t: 'Zadania', n: '', bad: tbad, body: () => d.tasks ? tasksList(d.tasks) : `<div class="mut">${spin}</div>` },
    nx.jobs && { k: 'harmonogram', t: 'Harmonogram kopii', n: nx.nj, bad: !!nx.nb, body: () => nx.jobs },
    !isView() && { k: 'siec', t: 'Sieć', n: '', body: () => hostNetBody(d) },
    d.node && { k: 'info', t: 'Informacje', n: '', body: () => nodeInfo(d) }];
  return `<div class="top">${backTo('data-act="view" data-v="monitoring"', 'Monitoring')}<span class="kind ${g.kind === 'node' ? 'k-PVE' : g.kind === 'qemu' ? 'k-VM' : ''}">${esc(kind)}</span><h1>${esc(g.name)}</h1>
      <span class="pill ${run ? 'ok' : 'ghost'}">${run ? '● działa' + (top && top.uptime ? ' ' + dur(top.uptime) : '') : esc(st)}</span>${pend ? `<span class="pill acc">${spin}${esc(pend.label)}…</span>` : ''}${updPill(mk, g.kind === 'node' ? 'node' : 'guest')}${top ? tagEdit(top) : ''}<div class="grow"></div>${actions}</div>
    ${netLine(g.kind === 'node' ? (d.network || []).filter(x => x.address || x.cidr).map(x => ({ name: x.iface, ip: x.cidr || x.address, gw: x.gateway, vlan: +x['vlan-id'] || +(/\.(\d+)$/.exec(x.iface) || [])[1] || 0 })) : d.nets)}
    ${g.err ? `<div class="banner badb">${esc(g.err)}</div>` : ''}
    <div class="row"><div class="seg" style="margin:0">${RANGES.map(([v, t]) => `<button class="${g.range === v ? 'on' : ''}" data-act="grange" data-v="${v}">${t}</button>`).join('')}</div>${guestBusy(g) ? spin : ''}<span class="mut" style="font-size:12px">historia z Proxmoxa (RRD)${g.at ? ' · ' + new Date(g.at).toLocaleTimeString('pl-PL', { hour: '2-digit', minute: '2-digit', second: '2-digit' }) : ''}</span></div>
    ${shown ? `<div class="gch${shown !== g.range ? ' old' : ''}">${guestCharts(d, g.kind, shown)}</div>` : g.err ? '' : `<div class="card empty">${spin} pobieram…</div>`}
    ${g.kind === 'node' ? tabPanel('node', nodeTabs) : tabPanel('guest', [
      ac && ac.db && { k: 'docker', t: 'Docker', n: ac.dn, bad: ac.dbad, body: () => `<div class="aptab">${ac.db}</div>` },
      ac && { k: 'uslugi', t: 'Usługi', n: ac.sn, bad: ac.sbad, body: () => `<div class="aptab">${ac.sb}</div>` },
      mk && updTab(mk),
      { k: 'kopie', t: 'Kopie', n: d.backups ? backups.filter(x => !bkPart(x)).length : '', bad: late || !!(d.backups && !backups.length), body: () => (late ? '<div class="sec" style="font-size:13px">Dawno nie było nowej kopii.</div>' : '') + bkBody() },
      !noSnap && { k: 'migawki', t: 'Migawki', n: d.snapshots ? snaps.length : '', body: snapBody },
      { k: 'zadania', t: 'Zadania', n: '', bad: tbad, body: () => d.tasks || d.errors.tasks ? tasksList(d.tasks, g.name) : `<div class="mut">${spin}</div>` }])}`;
}
// śledzenie zadań Proxmoxa (UPID): co 2 s, do końca; potem komunikat i odświeżenie karty
// Zadanie uruchomione gdzie indziej (albo przed odświeżeniem strony) widać po blokadzie maszyny w Proxmoxie.
function pendingFor(g) {
  const id = String(g.id), t = Object.values(U.ptasks || {}).find(t => !t.done && t.kind === g.kind && String(t.id) === id);
  if (t || !['lxc', 'qemu'].includes(g.kind)) return t;
  if ((U.tl || []).some(l => l.src === 'bk' && (l.j ? l.j.running && l.j.queue.some(q => String(q.id) === id && q.state === 'run') : l.gid === id))) return { label: ACT_LABEL.backup };
  const m = U.mon && U.mon.items.find(x => x.type === g.kind && String(x.id) === id), c = U.guest, st = c && c.kind === g.kind && String(c.id) === id && c.data && c.data.status;
  return (m ? m.backup : st && st.lock === 'backup') ? { label: ACT_LABEL.backup } : undefined;
}
// Po odświeżeniu strony podpina z powrotem to, co wciąż trwa w Proxmoxie
const TASKACT = { start: 'start', shutdown: 'shutdown', reboot: 'reboot', stop: 'stop', snapshot: 'snapshot', rollback: 'rollback', delsnapshot: 'delsnapshot' };
const taskKnown = u => !!((U.ptasks || {})[u] || tlOf(u) || (U.gone || {})[u]);
function bkProbe() {
  if (!hasAPI() || U.probing || Date.now() - (U.probeAt || 0) < 8000 || (U.tl || []).some(l => l.src === 'bk' && (!l.j || l.j.running))) return;
  U.probing = true; U.probeAt = Date.now();
  call('backupLive', { upid: '' }).then(j => { if (j && j.running && !taskKnown(j.id) && !(U.tl || []).some(l => l.src === 'bk')) bkLive(isView() ? '' : j.id, '', true); }).catch(() => {}).finally(() => { U.probing = false; });
}
function taskAttach(g, tasks) {
  for (const t of isView() ? [] : tasks || []) {
    if (t.endtime || !t.upid || taskKnown(t.upid)) continue;
    const a = TASKACT[String(t.type).replace(/^(vz|qm)/, '')];
    if (t.type === 'vzdump') bkLive(t.upid, `<span data-nt>${esc(g.name)}</span>`, true).gid = String(g.id);
    else if (a && ['lxc', 'qemu'].includes(g.kind)) trackTask(t.upid, { kind: g.kind, id: g.id, name: g.name, label: ACT_LABEL[a], found: true });
  }
}
// Zadania Proxmoxa (backup, migawka, start…) – okienko w rogu z przebiegiem na żywo: co 2 s stan i log zadania.
// Zostaje po zakończeniu: udane znika samo po 20 s, nieudane czeka na zamknięcie.
function trackTask(upid, info) {
  U.ptasks = U.ptasks || {};
  const t = U.ptasks[upid] = Object.assign({ upid, started: Date.now(), lines: [] }, info);
  if (info.found) dockQuiet(); else { U.dockSel = upid; U.dockMin = false; }
  render();
  const finish = () => { (U.gone = U.gone || {})[upid] = 1; U.monAt = 0; monPoll(true); guestLoad(null, true); render(); };
  const poll = () => call('task', { upid }).then(r => {
    const s = r.status || {};
    t.lines = logLines(r.log);
    if (s.starttime) t.started = s.starttime * 1000;
    if (s.status === 'stopped') {
      t.done = Date.now(); t.ok = s.exitstatus === 'OK'; t.exit = s.exitstatus || '?';
      if (t.ok) { toast(`${info.name}: ${info.label} – gotowe ✓`, true); setTimeout(() => { if (U.ptasks[upid] && !U.ptasks[upid].keep) dockDrop(upid); }, 20000); }
      else toast(`${info.name}: ${info.label} – błąd: ${t.exit}`);
      finish();
    } else { render(); setTimeout(poll, 2000); }
  }).catch(e => { t.done = Date.now(); t.ok = false; t.exit = e.message || String(e); finish(); });
  setTimeout(poll, 1200);
}
// ---------------------------------------------------------------- opcje kontenera LXC (pct set przez hosta PVE)
const CTK = ['hostname', 'cores', 'memory', 'swap', 'onboot', 'order', 'up', 'protection', 'description', 'tags', 'diskGB', 'ip', 'gw', 'bridge', 'vlan', 'nameserver', 'searchdomain', 'nesting', 'keyctl', 'fuse'];
// karty net1 i dalsze leżą w polach ip1, gw1, bridge1…, żeby podświetlanie zmian i „Cofnij” działały jak dla reszty
const ctNetK = o => (o.nets || []).flatMap(n => ['ip' + n.n, 'gw' + n.n, 'bridge' + n.n, 'vlan' + n.n]);
const ctFlat = o => { o.vlan = o.vlan || ''; (o.nets || []).forEach(n => { o['vlan' + n.n] = n.vlan || ''; o['ip' + n.n] = n.ip || ''; o['gw' + n.n] = n.gw || ''; o['bridge' + n.n] = n.bridge; }); return o; };
const vlanN = v => v === '' || v == null ? 0 : parseInt(v, 10) || 0;
const ctSend = f => Object.assign({}, f, { vlan: vlanN(f.vlan), nets: (f.nets || []).map(n => ({ n: n.n, ip: f['ip' + n.n], gw: f['gw' + n.n], bridge: f['bridge' + n.n], vlan: vlanN(f['vlan' + n.n]) })) });
const ctDirty = () => !!(U.ct && U.ct.cur && U.ct.f && CTK.concat(ctNetK(U.ct.cur)).some(k => String(U.ct.f[k]) !== String(U.ct.cur[k])));
function ctOpen() {
  const g = U.guest; if (!g || g.kind !== 'lxc') return;
  const c = U.ct = { id: +g.id, busy: true }; render();
  call('ctOptions', { id: +g.id }).then(o => { if (U.ct === c) { c.cur = ctFlat(o); c.f = Object.assign({}, o); } }).catch(e => { if (U.ct === c) c.err0 = e.message || String(e); }).finally(() => { c.busy = false; render(); });
}
function ctPlan() {
  const c = U.ct; if (!c || !c.f || c.busy) return;
  c.busy = true; c.err = ''; render();
  call('ctPlan', { opts: ctSend(c.f) }).then(ch => { U.modal = { type: 'ctopts', changes: ch || [], name: c.cur.hostname, id: c.id }; }).catch(e => { c.err = e.message || String(e); }).finally(() => { c.busy = false; render(); });
}
function ctApply() {
  const c = U.ct, m = U.modal; if (!c || !m || m.busy) return;
  m.busy = true; render();
  call('ctApply', { opts: ctSend(c.f) }).then(r => {
    U.modal = null; toast(`CT ${c.id}: zapisano ${r.changes.length} ${plural(r.changes.length, 'zmianę', 'zmiany', 'zmian')}${r.changes.some(x => x.restart) ? ' – część zadziała po restarcie kontenera' : ''} ✓`, true);
    U.ct = null; U.monAt = 0; monPoll(true); guestLoad(null, true);
  }).catch(e => { U.modal = null; c.err = e.message || String(e); render(); });
}
// okno opcji nad kartą maszyny: nagłówek i przyciski stoją, przewija się środek
function optsWin() {
  if (U.view !== 'maszyna' || !U.guest) return '';
  const b = U.guest.kind === 'lxc' ? ctCard() : U.guest.kind === 'node' ? noCard() : '';
  return b ? `<div class="modal-bg" data-key="opts">${b}</div>` : '';
}
const optsBox = (title, note, close, body, foot = '') => `<section class="modal optwin ctopts" role="dialog" aria-modal="true" aria-label="${esc(title)}"><div class="row owhead"><h2>${esc(title)}</h2><span class="mut" style="font-size:12.5px">${note}</span><div class="grow"></div>${pveLink(close === 'ctClose' ? 'lxc/' + U.guest.id : 'node/' + U.guest.name)}<button class="btn sm ico" data-act="${close}" aria-label="Zamknij opcje" title="Zamknij">${I('x', 's')}</button></div>
    <div class="owbody">${body}</div>${foot}</section>`;
// panel Proxmoxa w nowej karcie, od razu na tej maszynie (osadzić się go nie da – Proxmox tego zabrania)
const pveLink = id => { const u = /^https:\/\/[^/]+/.exec(S.cfg.PveAPI || S.apiURL || ''); return u ? `<a class="btn sm pvelink" href="${esc(u[0])}/#v1:0:=${encodeURIComponent(id)}" target="_blank" rel="noopener">Otwórz w Proxmoxie</a>` : ''; };
function ctCard() {
  const c = U.ct, g = U.guest;
  if (!c || !g || c.id !== +g.id) return '';
  const ttl = 'Opcje CT ' + c.id + ' ' + g.name;
  if (c.busy && !c.f) return optsBox(ttl, '', 'ctClose', `<div class="mut">${spin} czytam konfigurację z Proxmoxa…</div>`);
  if (c.err0) return optsBox(ttl, '', 'ctClose', `<div class="banner badb">${esc(c.err0)}</div>`);
  const f = c.f, cur = c.cur, ch = k => String(f[k]) !== String(cur[k]) ? ' chg' : '';
  const inp = (k, lab, hint, o = {}) => `<div class="field${ch(k)}"><label for="ct-${k}">${lab}</label><input id="ct-${k}" class="inp ${o.mono ? 'mono' : ''}" ${o.num ? 'type="number" min="' + (o.min || 0) + '"' : 'type="text"'} data-act="ctf" data-k="${k}" value="${esc(String(f[k] == null ? '' : f[k]))}" placeholder="${esc(o.ph || '')}" ${o.dis ? 'disabled' : ''} autocomplete="off" spellcheck="false">${hint ? `<small>${hint}</small>` : ''}</div>`;
  const chk = (k, lab, hint) => `<label class="switch${ch(k)}" title="${esc(hint || '')}"><input type="checkbox" data-act="ctc" data-k="${k}" ${f[k] ? 'checked' : ''}> ${lab}</label>`;
  const grp = (ic, col, title, note, body) => `<div class="ctgrp"><div class="row" style="gap:8px"><span class="tico sm" style="--tc:${col}">${I(ic, 's')}</span><b>${title}</b>${note ? `<span data-hint="here">${note}</span>` : ''}</div>${body}</div>`;
  const dhcp = f.ip === 'dhcp', nets = cur.nets || [];
  const gwN = (f.gw && !dhcp ? 1 : 0) + nets.filter(n => f['gw' + n.n] && /\//.test(f['ip' + n.n] || '')).length;
  const netLab = (id, name) => `<div class="mono mut" style="font-size:12px" data-nt>${esc(id)}${name ? ' · ' + esc(name) : ''}</div>`;
  const brSel = k => `<div class="field${ch(k)}"><label for="ct-${k}">Bridge</label><select id="ct-${k}" class="inp" data-act="ctf" data-k="${k}">${(cur.bridges || []).map(b => `<option ${b === f[k] ? 'selected' : ''}>${esc(b)}</option>`).join('')}</select></div>`;
  return optsBox(ttl, `${cur.unprivileged ? 'nieuprzywilejowany' : 'uprzywilejowany'} · ${cur.running ? 'działa' : 'zatrzymany'} · zmiany przez pct set na ${esc((S.cfg.Pve || '').split('@')[1] || 'hoście')}`, 'ctClose', `
    <div class="ctgrid">
      ${grp('pulse', '#6FA8E8', 'Zasoby', 'od razu, bez restartu', `<div class="form" style="grid-template-columns:repeat(3,minmax(0,1fr))">${inp('cores', 'Rdzenie', `0 = bez limitu · host ma ${cur.hostCpus}`, { num: 1 })}${inp('memory', 'RAM (MB)', (f.memory / 1024).toFixed(1) + ' GB', { num: 1, min: 16 })}${inp('swap', 'Swap (MB)', '', { num: 1 })}</div>`)}
      ${grp('pie', '#D4A54A', 'Dysk', 'tylko powiększanie', cur.diskGB ? `<div class="form" style="grid-template-columns:minmax(0,1fr) minmax(0,2fr)">${inp('diskGB', 'rootfs (GB)', `teraz ${cur.diskGB} GB`, { num: 1, min: cur.diskGB })}<div class="mut" style="font-size:12.5px;align-self:center">Powiększenia nie da się cofnąć – mniejszy dysk to tylko backup i odtworzenie.</div></div>` : `<div class="mut" style="font-size:12.5px">Rozmiar ${esc(cur.diskOther || '?')} nie jest w pełnych GB – zmień w Proxmoxie.</div>`)}
      ${grp('play', '#5FB98A', 'Start', '', `<div class="row" style="gap:8px 18px">${chk('onboot', 'Uruchamiaj razem z hostem')}${chk('protection', 'Ochrona przed usunięciem', 'Proxmox odmówi usunięcia kontenera i jego dysku')}</div><div class="form" style="grid-template-columns:repeat(2,minmax(0,1fr))">${inp('order', 'Kolejność startu', 'niższa = wcześniej; puste = dowolnie', { ph: 'np. 2' })}${inp('up', 'Przerwa po starcie (s)', 'ile czekać przed następną maszyną', { ph: 'np. 30' })}</div>`)}
      ${grp('file', '#B58CE0', 'Opis', '', `<div class="form" style="grid-template-columns:repeat(2,minmax(0,1fr))">${inp('hostname', 'Nazwa hosta', cur.running ? 'zadziała po restarcie kontenera' : '', { mono: 1 })}${inp('tags', 'Tagi', 'rozdzielone spacją', { ph: 'np. prod web' })}</div><div class="field${ch('description')}"><label for="ct-description">Notatka</label><textarea id="ct-description" class="inp" rows="2" data-act="ctf" data-k="description">${esc(f.description || '')}</textarea></div>`)}
      ${grp('net', '#E08B5E', nets.length ? 'Sieć' : 'Sieć (net0)', 'działa od razu – pomyłka odcina kontener', cur.bridge ? `${nets.length ? netLab('net0', 'eth0') : ''}<div class="form ctnet">${inp('ip', 'Adres IP', 'z maską, np. 192.168.50.50/24, albo dhcp', { mono: 1 })}${inp('gw', 'Brama', dhcp ? 'z DHCP' : '', { mono: 1, dis: dhcp })}${brSel('bridge')}${inp('vlan', 'VLAN ID', '', { num: 1, ph: 'brak' })}</div>${nets.map(n => { const nd = !/\//.test(f['ip' + n.n] || ''); return `${netLab('net' + n.n, n.name)}<div class="form ctnet">${inp('ip' + n.n, 'Adres IP', '', { mono: 1 })}${inp('gw' + n.n, 'Brama', '', { mono: 1, dis: nd })}${brSel('bridge' + n.n)}${inp('vlan' + n.n, 'VLAN ID', '', { num: 1, ph: 'brak' })}</div>`; }).join('')}${gwN > 1 ? '<div class="banner">Bramę ma więcej niż jedna karta. System ma jedną trasę domyślną, więc start kontenera może czekać na sieć – zostaw bramę tylko na jednej.</div>' : ''}<div class="form" style="grid-template-columns:repeat(3,minmax(0,1fr))">${inp('nameserver', 'Serwery DNS', 'puste = jak host', { mono: 1, ph: 'np. 192.168.50.1' })}${inp('searchdomain', 'Domena wyszukiwania', 'puste = jak host', { mono: 1 })}</div>${cur.hostname === S.selfHost ? '<div class="banner">To kontener, w którym działa Baldur – po zmianie adresu strona będzie pod nowym, a NPM trzeba przestawić ręcznie.</div>' : ''}` : '<div class="mut" style="font-size:12.5px">Kontener nie ma karty net0 – sieć ustaw w Proxmoxie.</div>')}
      ${grp('cog', '#8D97A4', 'Funkcje', cur.running ? 'po restarcie kontenera' : '', `<div class="row" style="gap:8px 18px">${chk('nesting', 'nesting', 'Docker i systemd w nowszych systemach')}${chk('keyctl', 'keyctl', 'potrzebne Dockerowi w nieuprzywilejowanym kontenerze')}${chk('fuse', 'FUSE', 'systemy plików w przestrzeni użytkownika')}</div><div class="mut" style="font-size:12px" data-hint>Typ kontenera, punkty montowania i wpisy lxc.* – w Proxmoxie.</div>`)}
    </div>
`, `${c.err ? `<div class="banner badb">${esc(c.err)}</div>` : ''}
    <div class="row owfoot"><span class="mut" style="font-size:12.5px">${ctDirty() ? 'Zmienione pola są podświetlone. Przed zapisem zobaczysz, co dokładnie się zmieni.' : 'Bez zmian.'}</span><div class="grow"></div><button class="btn" data-act="ctReset" ${ctDirty() ? '' : 'disabled'}>Cofnij zmiany</button><button class="btn go" data-act="ctPlan" ${ctDirty() && !c.busy ? '' : 'disabled'}>${c.busy ? spin : I('check')}Zapisz zmiany…</button></div>`);
}
// ---------------------------------------------------------------- opcje hosta PVE (DNS, czas, opcje węzła)
const NOK = ['dns1', 'dns2', 'dns3', 'search', 'timezone', 'description', 'bootDelay', 'wakeonlan'];
const noDirty = () => !!(U.no && U.no.cur && NOK.some(k => String(U.no.f[k] || '') !== String(U.no.cur[k] || '')));
function noOpen() {
  const c = U.no = { busy: true }; render();
  call('nodeOptions').then(o => { if (U.no === c) { c.cur = o; c.f = Object.assign({}, o); } }).catch(e => { if (U.no === c) c.err0 = e.message || String(e); }).finally(() => { c.busy = false; render(); });
}
function noPlan() {
  const c = U.no; if (!c || !c.f || c.busy) return;
  c.busy = true; c.err = ''; render();
  call('nodePlan', { node: c.f }).then(ch => { U.modal = { type: 'ctopts', node: true, changes: ch || [], name: c.cur.name }; }).catch(e => { c.err = e.message || String(e); }).finally(() => { c.busy = false; render(); });
}
function noApply() {
  const c = U.no, m = U.modal; if (!c || !m || m.busy) return;
  m.busy = true; render();
  call('nodeApply', { node: c.f }).then(r => { U.modal = null; toast(`${c.cur.name}: zapisano ${r.changes.length} ${plural(r.changes.length, 'zmianę', 'zmiany', 'zmian')} ✓`, true); U.no = null; render(); })
    .catch(e => { U.modal = null; c.err = e.message || String(e); render(); });
}
function noCard() {
  const c = U.no;
  if (!c) return '';
  const ttl = 'Opcje hosta ' + U.guest.name;
  if (c.busy && !c.f) return optsBox(ttl, '', 'noClose', `<div class="mut">${spin} czytam ustawienia z Proxmoxa…</div>`);
  if (c.err0) return optsBox(ttl, '', 'noClose', `<div class="banner badb">${esc(c.err0)}</div>`);
  const f = c.f, cur = c.cur, ch = k => String(f[k] || '') !== String(cur[k] || '') ? ' chg' : '';
  const inp = (k, lab, hint, ph) => `<div class="field${ch(k)}"><label for="no-${k}">${lab}</label><input id="no-${k}" class="inp mono" type="text" data-act="nof" data-k="${k}" value="${esc(f[k] || '')}" placeholder="${esc(ph || '')}" autocomplete="off" spellcheck="false">${hint ? `<small>${hint}</small>` : ''}</div>`;
  const grp = (ic, col, title, note, body) => `<div class="ctgrp"><div class="row" style="gap:8px"><span class="tico sm" style="--tc:${col}">${I(ic, 's')}</span><b>${title}</b>${note ? `<span data-hint="here">${note}</span>` : ''}</div>${body}</div>`;
  return optsBox(ttl, 'to, co w Proxmoxie: Węzeł → System → DNS, Czas, Opcje', 'noClose', `
    <div class="ctgrid">
      ${grp('net', '#E08B5E', 'DNS', 'z tego korzysta host i kontenery bez własnego DNS', `<div class="form" style="grid-template-columns:repeat(2,minmax(0,1fr))">${inp('dns1', 'Serwer 1', '', 'np. 192.168.50.1')}${inp('dns2', 'Serwer 2', 'opcjonalny')}${inp('dns3', 'Serwer 3', 'opcjonalny')}${inp('search', 'Domena wyszukiwania', '', 'np. example.com')}</div>`)}
      ${grp('rot', '#6FA8E8', 'Czas i start', '', `<div class="form" style="grid-template-columns:repeat(2,minmax(0,1fr))">${inp('timezone', 'Strefa czasowa', 'jak w /usr/share/zoneinfo', 'Europe/Berlin')}${inp('bootDelay', 'Opóźnienie startu maszyn (s)', 'po uruchomieniu hosta, 0–300; puste = od razu', '0')}${inp('wakeonlan', 'MAC do Wake-on-LAN', 'do budzenia tego hosta z innego węzła; puste = brak', 'AA:BB:CC:DD:EE:FF')}</div>`)}
      ${grp('file', '#B58CE0', 'Notatka', 'widać ją w Proxmoxie w podsumowaniu węzła', `<div class="field${ch('description')}"><textarea id="no-description" class="inp" rows="3" data-act="nof" data-k="description" aria-label="Notatka">${esc(f.description || '')}</textarea></div><div class="mut" style="font-size:12px" data-hint>Sieć hosta (bridge, adresy), repozytoria i certyfikaty – w Proxmoxie; pomyłka tam odcina wszystko naraz.</div>`)}
    </div>
`, `${c.err ? `<div class="banner badb">${esc(c.err)}</div>` : ''}
    <div class="row owfoot"><span class="mut" style="font-size:12.5px">${noDirty() ? 'Zmienione pola są podświetlone. Przed zapisem zobaczysz, co dokładnie się zmieni.' : 'Bez zmian.'}</span><div class="grow"></div><button class="btn go" data-act="noPlan" ${noDirty() && !c.busy ? '' : 'disabled'}>${c.busy ? spin : I('check')}Zapisz zmiany…</button></div>`);
}
const ACT_LABEL = { start: 'uruchamianie', shutdown: 'wyłączanie', reboot: 'restart', stop: 'zatrzymywanie', backup: 'backup', snapshot: 'migawka', rollback: 'cofanie migawki', delsnapshot: 'usuwanie migawki' };
function doGuestAct(g, act, snap, start) {
  return act === 'x' ? null : call('guestAction', { kind: g.kind, id: +g.id, act, snap: snap || '', start: !!start })
    .then(r => act === 'backup' ? (bkLive(r.upid, `<span data-nt>${esc(g.name)}</span>`).gid = String(g.id), render()) : trackTask(r.upid, { kind: g.kind, id: g.id, name: g.name, label: ACT_LABEL[act] }))
    .catch(e => toast(e.message || String(e)));
}
function gactModal(m) {
  const g = m.g, self = isWeb() && S.selfHost && g.name.toLowerCase() === S.selfHost;
  const need = m.act === 'stop' ? g.name : (m.act === 'rollback' || m.act === 'delsnapshot') ? m.snap : '';
  const txt = {
    shutdown: ['Wyłączyć ' + g.name + '?', 'Proxmox poprosi system w środku o zamknięcie (jak przycisk zasilania). Usługi kontenera przestaną działać, aż go uruchomisz.'],
    reboot: ['Zrestartować ' + g.name + '?', 'Krótka przerwa usług – system zamknie się i wstanie od nowa.'],
    stop: ['Zatrzymać ' + g.name + ' natychmiast?', 'To jak wyjęcie wtyczki: bez zamykania systemu, niezapisane dane mogą przepaść. Używaj, gdy „Wyłącz” nie działa.'],
    rollback: ['Cofnąć ' + g.name + ' do migawki ' + m.snap + '?', 'Wszystko, co zmieniło się od tej migawki, zniknie bezpowrotnie – pliki, bazy, konfiguracja. Kontener zostanie przy tym zatrzymany.'],
    delsnapshot: ['Usunąć migawkę ' + m.snap + '?', 'Nie będzie już można wrócić do tego stanu.'],
  }[m.act];
  const ok = !need || (m.typed || '').trim() === need;
  return `<div class="modal-bg"><section class="modal ${m.act === 'stop' || m.act === 'rollback' ? 'dangerous' : ''}" role="dialog" aria-label="${esc(txt[0])}"><h2>${esc(txt[0])}</h2>
    <div style="color:var(--tx2)">${esc(txt[1])}</div>
    ${self ? `<div class="banner">W tym kontenerze działa Baldur – strona zniknie${m.act === 'shutdown' || m.act === 'stop' ? ' i nie wróci, dopóki nie uruchomisz kontenera w Proxmoxie' : ' na czas restartu i wróci sama'}.</div>` : ''}
    ${m.act === 'rollback' ? `<label class="switch"><input type="checkbox" data-act="gstart" ${m.start ? 'checked' : ''}> uruchom kontener po cofnięciu</label>` : ''}
    ${need ? `<div class="field"><label for="gconf">Wpisz <b class="mono">${esc(need)}</b>, żeby potwierdzić</label><input id="gconf" class="inp mono" data-act="mval" data-k="typed" value="${esc(m.typed || '')}" autocomplete="off"></div>` : ''}
    <div class="row" style="justify-content:flex-end"><button class="btn" data-act="close">Anuluj</button><button class="btn ${({ stop: 'purp', shutdown: 'danger', reboot: 'viol', rollback: 'danger', delsnapshot: 'danger' })[m.act] || 'go'}" data-act="gdo" ${ok ? '' : 'disabled'}>${esc({ shutdown: 'Wyłącz', reboot: 'Zrestartuj', stop: 'Zatrzymaj', rollback: 'Cofnij', delsnapshot: 'Usuń migawkę' }[m.act])}</button></div></section></div>`;
}

// ---------------------------------------------------------------- narzędzia serwisowe
const TOOLS = [
  { id: 'autoremove', name: 'Sprzątanie', ico: 'broom', col: '#E08B5E', short: 'stare jądra i zbędne pakiety', cmd: 'apt-get autoremove --purge', desc: 'Usuwa stare jądra i pakiety, których nic już nie potrzebuje. Na PVE zostaje działające jądro i najnowsze.' },
  { id: 'clean', name: 'Cache apt', ico: 'archive', col: '#D4A54A', short: 'pobrane paczki .deb', cmd: 'apt-get clean', desc: 'Kasuje pobrane paczki .deb z /var/cache/apt/archives – zainstalowane programy zostają.' },
  { id: 'fix', name: 'Naprawa', ico: 'heal', col: '#5FB98A', short: 'po przerwanej aktualizacji', cmd: 'dpkg --configure -a · apt-get -f install', desc: 'Po przerwanej aktualizacji: dokończa konfigurację pakietów i naprawia zależności.' },
  { id: 'journal', name: 'Dziennik', ico: 'scroll', col: '#6FA8E8', short: 'logi systemd do 200 MB', cmd: 'journalctl --vacuum-size=200M', desc: 'Przycina logi systemd do 200 MB. Tylko root (na hostach bez roota – pominięte).' },
  { id: 'trim', name: 'Odzyskaj miejsce', ico: 'pie', col: '#7FC7C2', short: 'puste miejsce w kontenerach', cmd: 'pct fstrim', desc: 'Oddaje hostowi miejsce po plikach skasowanych w kontenerach. Niczego nie usuwa, kontenery działają dalej. Tylko kontenery z dyskiem na LVM-thin albo w pliku .raw.' },
  { id: 'ohmyzsh', name: 'Oh My Zsh', ico: 'term', col: '#B58CE0', short: 'zsh + powerlevel10k', cmd: 'zsh · oh-my-zsh · powerlevel10k · chsh', desc: 'zsh z Oh My Zsh, motywem powerlevel10k i wtyczkami (podpowiedzi, kolorowanie). Ustawienia promptu kopiuje z kontenera, który już je ma; stary .zshrc zostaje jako .zshrc.przed-baldurem. Potrzebny dostęp do github.com.' },
];
// odzyskiwanie miejsca robi host i tylko dla kontenerów
const toolMs = () => machines().filter(m => !m.failed && !m.skipped && (U.tool !== 'trim' || m.kind === 'CT'));
function toolSel() {
  const ok = toolMs().map(m => m.key);
  if (U.toolSel == null) U.toolSel = new Set(ok);
  for (const k of [...U.toolSel]) if (!ok.includes(k)) U.toolSel.delete(k);
  return U.toolSel;
}
const fmtBytes = b => b >= 1073741824 ? (b / 1073741824).toFixed(1) + ' GB' : Math.round(b / 1048576) + ' MB';
function toolNeeds(m, tool) {
  if (m.pending || m.failed || m.skipped) return false;
  if (tool === 'autoremove') return m.packages.length > 0;
  if (tool === 'clean') return (m.free || 0) > 1048576;
  if (tool === 'trim') return (m.free || 0) > 0;
  if (tool === 'fix') return m.packages.length > 0 || m.warn.length > 0;
  if (tool === 'ohmyzsh') return m.count !== 0;
  return true;
}
function toolResult(m, tool) {
  if (m.pending) return m.run ? `<span class="pill acc">${spin}sprawdzam…</span>` : '<span class="mut" style="font-size:12.5px">czeka w kolejce</span>';
  if (m.failed) return `<span class="pill bad">${I('x')}błąd</span> <span class="bad" style="font-size:12.5px">${esc(m.errors[0] || '')}</span>`;
  if (m.skipped) return `<span class="pill ghost">pominięta – ${esc(m.skipped)}</span>`;
  const need = toolNeeds(m, tool);
  if (tool === 'clean') return need ? `<span class="pill sec">zwolni ${fmtBytes(m.free)}</span>` : `<span class="pill ok">${I('check')}pusto</span>`;
  if (tool === 'trim') return need ? `<span class="pill sec">do odzyskania ok. ${B0(m.free)}</span>` : `<span class="pill ok">${I('check')}nic do odzyskania</span>`;
  if (tool === 'journal') return `<span class="pill acc">${esc((m.note || '?').replace(/\s*✓\s*/g, ' ').trim())}</span>`;
  const note = (m.note || '').replace(/\s*✓\s*/g, ' ').trim(), lg = note.length > 34 ? ' long' : '';
  if (!need) return `<span class="pill ok${lg}">${I('check')}${esc(note || 'nic do zrobienia')}</span>`;
  const rm = m.packages.filter(p => p.src === 'usunięcie'), add = m.packages.filter(p => p.src !== 'usunięcie');
  const list = ps => ps.slice(0, 6).map(p => esc(p.name)).join(', ') + (ps.length > 6 ? ` +${ps.length - 6}` : '');
  return `${rm.length ? `<span class="pill bad">usunie ${pk(rm.length)}</span> ` : ''}${add.length ? `<span class="pill up">doinstaluje ${pk(add.length)}</span> ` : ''}${note ? `<span class="pill sec${lg}">${esc(note)}</span>` : ''}
    <div class="mono mut" style="font-size:12px;margin-top:5px;white-space:normal">${list(rm.concat(add))}</div>${m.warn.map(w => `<div class="sec" style="font-size:12px;white-space:normal">! ${esc(w)}</div>`).join('')}`;
}
function viewTools() {
  if (!U.tool) U.tool = 'autoremove';
  const ms = toolMs(), sel = toolSel(), b = busy(), tl = TOOLS.find(t => t.id === U.tool);
  if (!ms.length) return `<div class="top"><h1>Narzędzia</h1></div><div class="card empty">Najpierw sprawdź aktualizacje – narzędzia działają na maszynach z ostatniego sprawdzenia.</div>`;
  const p = U.toolPlan && U.toolPlan.tool === U.tool ? U.toolPlan : null;
  const todo = p && p.items ? p.items.filter(m => toolNeeds(m, U.tool)) : [];
  return `<div class="top"><h1>Narzędzia</h1></div>
    <section class="tools" aria-label="Narzędzie">${TOOLS.map(t => `<button class="toolc ${U.tool === t.id ? 'on' : ''}" data-act="toolPick" data-v="${t.id}" title="${esc(t.desc)}" style="--tc:${t.col}"><span class="tico">${I(t.ico)}</span><span class="col" style="gap:1px;min-width:0"><b>${esc(t.name)}</b><small>${esc(t.short)}</small></span></button>`).join('')}</section>
    <div class="tooldesc"><span class="tico sm" style="--tc:${tl.col}">${I(tl.ico, 's')}</span><span>${esc(tl.desc)}</span><span class="mono">${esc(tl.cmd)}</span></div>
    <section class="card col"><div class="row"><span class="lab">Maszyny</span><button class="btn sm" data-act="toolAll" data-v="1">Wszystkie</button><button class="btn sm" data-act="toolAll" data-v="0">Żadna</button><div class="grow"></div>
        ${p ? '' : '<span data-hint="here">Wykonanie odblokuje się po sprawdzeniu na sucho.</span>'}<button class="btn" data-act="toolPlan" ${!sel.size || (p && p.loading) ? 'disabled' : ''}>${p && p.loading ? spin + `Sprawdzam ${p.done} z ${p.items.length}…` : I('search') + `Sprawdź na sucho (${sel.size})`}</button>
        <button class="btn go" data-act="toolRun" ${!todo.length || b || (p && p.loading) ? 'disabled' : ''} title="${p ? '' : 'Wykonanie odblokuje się po sprawdzeniu na sucho.'}">${I('tool')}${esc(tl.name)}: wykonaj${todo.length ? ' na ' + mach(todo.length) : ''}</button></div>
      <div class="chips">${ms.map(m => `<button class="pill ${sel.has(m.key) ? 'acc' : 'ghost'} big" data-act="toolM" data-k="${esc(m.key)}">${sel.has(m.key) ? I('check') : ''}${sameName(m) ? '' : `<span class="mono" style="font-size:10.5px;opacity:.8">${esc(label(m))}</span>`}${esc(m.name)}</button>`).join('')}</div></section>
    ${p && p.err ? `<div class="banner badb">${esc(p.err)}</div>` : ''}
    ${p && p.items ? `<section class="card" style="padding:6px 8px" aria-label="Plan"><table><thead><tr><th style="width:70px"></th><th>Maszyna</th><th>Plan: ${esc(tl.name.toLowerCase())}</th></tr></thead><tbody>
      ${p.items.map(m => `<tr class="${toolNeeds(m, U.tool) ? '' : 'off'}" data-key="${esc(m.key)}"><td>${kindPillQ(m)}</td><td><b>${esc(m.name)}</b></td><td style="white-space:normal">${toolResult(m, U.tool)}</td></tr>`).join('')}</tbody></table>
      <div class="mut" style="font-size:12.5px;padding:10px">${p.loading ? `${spin} sprawdzam na sucho – nic się nie zmienia na maszynach (${p.done} z ${p.items.length})` : todo.length ? `Wykonanie obejmie tylko maszyny, na których jest coś do zrobienia: ${todo.length}.` : 'Nigdzie nie ma nic do zrobienia ✓'}</div></section>` : ''}`;
}

// ---------------------------------------------------------------- restarty
// sekcja Monitoringu; na telefonie, gdy coś czeka na restart – na samej górze, żeby nie przewijać kart
// przejście z kafelka: sekcja jest na dole Monitoringu, więc po dociągnięciu stanu maszyn przewija się jeszcze raz
function toReboots(done) { const e = document.querySelector('[data-key="reboots"]'); if (e && U.view === 'monitoring') e.scrollIntoView({ block: 'center' }); if (done) U.toReb = false; }
function rebootsCard() {
  const need = needReboot(), b = busy();
  // restart bez zgłoszonej potrzeby jest na karcie hosta; tu host zostaje tylko wtedy, gdy jego karty nie da się otworzyć (brak API)
  const hosts = isView() || hasAPI() ? [] : S.targets.filter(t => t === S.cfg.Pve).filter(t => !need.some(m => m.kind !== 'CT' && m.target === t)).map(t => ({ t, kind: t === S.cfg.Pve ? 'PVE' : t === S.cfg.Pbs ? 'PBS' : 'HOST', s: statusOf(t) }));
  if (!need.length && !hosts.length) return '';
  return `<section class="card col" style="gap:8px" data-key="reboots"><div class="row"><div class="lab">Restarty</div><span class="mut" style="font-size:12.5px"></span></div>
    ${need.length ? `<div class="rbrow">${need.map(m => `<div class="rbchip need" data-key="${esc(m.key)}">${kindPill(m)}<b>${esc(m.name)}</b><span class="sec" style="font-size:12px">${esc(m.reboot)}</span><button class="btn sm" data-act="reboot" data-k="${esc(m.key)}" ${b ? 'disabled' : ''}>${I('rot', 's')}Restart…</button></div>`).join('')}</div>` : ''}
    ${hosts.length ? `<div class="rbrow">${hosts.map(h => `<div class="rbchip" data-key="h${esc(h.t)}"><span class="kind k-${h.kind}">${h.kind}</span><b>${esc((h.s && h.s.kv.hostname) || h.t)}</b><span class="mut" style="font-size:12px">${h.s && !h.s.err ? 'działa ' + upFor(h.s) : ''}</span><button class="btn sm" data-act="rebootHost" data-t="${esc(h.t)}" ${b || !h.s || h.s.err ? 'disabled' : ''}>Restart…</button></div>`).join('')}</div>
    <div class="mut" style="font-size:12px" data-hint>Restart hosta bez zgłoszonej potrzeby – zawsze z potwierdzeniem.</div>` : ''}</section>`;
}

// ---------------------------------------------------------------- logi
const logKinds = { check: ['sprawdzenie', 'ghost'], upgrade: ['aktualizacja', 'up'], install: ['instalacja', 'vio'], reboot: ['restart', 'sec'], key: ['klucz', 'sec'], prepare: ['przygotuj', 'vio'], tool: ['narzędzie', 'acc'], create: ['nowy kontener', 'ok'], restore: ['przywracanie', 'vio'], destroy: ['usuwanie', 'bad'], docker: ['obrazy', 'up'] };
function logKind(name) { const k = (/-([a-z]+)\.log$/.exec(name) || [])[1] || ''; return logKinds[k] || [k || 'log', 'ghost']; }
function parseLog(text) {
  // linie z przypisaną maszyną: „▸ CT 101 media” zaczyna sekcję maszyny, „── cel (…)” – sekcję hosta
  // host wpisany adresem przedstawia się nazwą dopiero w następnej linii (▸), więc jego nagłówek dostaje ją wstecz
  let m = '', head = null;
  return text.replace(/\r/g, '').split('\n').filter(l => l.length).map(l => {
    const txt = splitTime(l)[1].trim(), x = { l, m };
    let mm = /^▸\s+(CT\s+\d+\s+)?(.+)$/.exec(txt);
    if (mm) { m = mm[2].trim(); if (head && !mm[1]) head.m = m; head = null; }
    else if ((mm = /^──\s+(\S+)/.exec(txt))) { m = shortHost(mm[1]); head = x; }
    x.m = m;
    return x;
  });
}
function viewLogs() {
  if (U.logTab === 'sys' && !isWindow()) return viewSyslog();
  if (!U.logsLoaded) { U.logsLoaded = true; call('logs').then(l => { U.logs = l || []; if (!U.logName && U.logs.length) openLog(U.logs[0].name); render(); }).catch(e => toast(e.message)); }
  // lista z nagłówkami dni: w wierszu zostaje sama godzina
  const dayOf = d => { const n = new Date(), y = new Date(n - 864e5), same = (p, q) => p.toDateString() === q.toDateString(); return same(d, n) ? 'dziś' : same(d, y) ? 'wczoraj' : d.toLocaleDateString('pl-PL', { weekday: 'short', day: '2-digit', month: '2-digit' }); };
  let day = '', nth = 0;
  const items = U.logs.map(l => {
    const [k, c] = logKind(l.name), d = new Date(l.mod * 1000), dn = dayOf(d), head = dn !== day ? `<div class="logday" data-key="d${esc(dn)}">${esc(dn)}</div>` : '';
    if (head) { day = dn; nth = 0; }
    return `${head}<button class="${l.name === U.logName ? 'on' : ''}${nth++ % 2 ? ' alt' : ''}" data-act="log" data-v="${esc(l.name)}" data-key="${esc(l.name)}"><span class="mono">${d.toLocaleTimeString('pl-PL', { hour: '2-digit', minute: '2-digit' })}</span><span class="pill ${c}">${esc(k)}</span><span class="grow"></span><small class="mut">${Math.max(1, Math.round(l.size / 1024))} KB</small></button>`;
  }).join('');
  const lines = parseLog(U.logText || '');
  const names = [...new Set(lines.map(x => x.m).filter(Boolean))];
  let shown = lines;
  if (U.logM) shown = shown.filter(x => x.m === U.logM);
  if (U.logWarn) shown = shown.filter(x => /c-bad|c-warn|c-head|c-step/.test(lineClass(splitTime(x.l)[1])));
  U.logCopy = shown.map(x => x.l);
  const chip = (v, txt) => `<button class="btn sm ${U.logM === v ? 'on' : ''}" data-act="logM" data-v="${esc(v)}">${esc(txt)}</button>`;
  const [kn] = U.logName ? logKind(U.logName) : [''];
  return `<div class="top"><h1>Logi</h1>${logTabs()}<span class="mut" style="font-size:12.5px">${esc(S.logDir)}</span><div class="grow"></div><button class="btn" data-act="reloadLogs">${I('rot')}Odśwież</button>${isWindow() ? '<button class="btn" data-act="openLogDir">Otwórz folder</button>' : ''}</div>
    <div class="logs"><section class="card loglist" aria-label="Pliki logów">${items || '<div class="mut" style="padding:10px">brak logów</div>'}</section>
    <section class="termcard logview" aria-label="Treść logu">
      <div class="termbar"><b style="text-transform:capitalize">${esc(kn)}</b><span class="mut">${esc(U.logName)}</span><div class="grow"></div>${palSelect('out')}
        ${names.length > 1 ? chip('', 'Wszystko') + names.map(n => chip(n, n)).join('') : ''}
        <button class="btn sm ${U.logWarn ? 'on' : ''}" data-act="logWarn">Tylko ostrzeżenia i błędy</button>
        ${!isWindow() && U.logName ? `<a class="btn sm" href="/log/${encodeURIComponent(U.logName)}" download>${I('dl', 's')}Pobierz</a>` : ''}
        ${shown.length ? `<button class="btn sm ico" data-act="logCopy" title="Kopiuj" aria-label="Kopiuj">${I('copy', 's')}</button>` : ''}</div>
      <div class="term" data-key="${esc(U.logName)}">${shown.map((x, i) => lineHTML(x.l, i)).join('') || '<div class="ln c-dim">pusto</div>'}</div></section></div>`;
}
const logTabs = () => isWindow() ? '' : `<div class="seg" role="group" aria-label="Rodzaj logów">${[['', 'Baldur'], ['sys', 'Syslog']].map(([v, t]) => `<button class="${(U.logTab || '') === v ? 'on' : ''}" data-act="logTab" data-v="${v}" aria-pressed="${(U.logTab || '') === v}" data-nt>${t}</button>`).join('')}</div>`;
// ---------------------------------------------------------------- syslog: wpisy z routera i innych urządzeń
const syS = () => U.sy = U.sy || { q: '', host: '', sev: 7, list: [], fresh: [] };
const syArg = (s, o) => Object.assign({ q: s.q, host: s.host, sev: s.sev }, o);
function syLoad(older) {
  const s = syS(), k = s.key = (s.key || 0) + 1; s.busy = older ? 'old' : 'all'; s.err = '';
  rawCall('syslog', syArg(s, older ? { before: s.list[s.list.length - 1].id } : {})).then(r => {
    if (k !== s.key) return;
    s.info = r; s.more = r.more; if (older) s.list = s.list.concat(r.list); else { s.list = r.list; s.fresh = []; }
  }).catch(e => { if (k === s.key) s.err = e.message || String(e); }).finally(() => { if (k === s.key) { s.busy = ''; s.at = Date.now(); render(); } });
}
// na żywo co 3 s; gdy lista jest przewinięta albo wpis rozwinięty, nowe czekają pod przyciskiem
setInterval(() => {
  const s = U.sy; if (!s || U.view !== 'logi' || U.logTab !== 'sys' || document.hidden || s.busy || s.poll || !s.info || !s.info.on) return;
  const top = s.fresh[0] || s.list[0], k = s.key; s.poll = true;
  rawCall('syslog', syArg(s, top ? { since: top.id } : {})).then(r => {
    if (k !== s.key) return;
    const b = document.querySelector('.sylist'), hold = s.open || b && b.scrollTop > 30; s.err = ''; s.info = r;
    s.fresh = r.list.concat(s.fresh).slice(0, 1000);
    if (!hold && s.fresh.length) syFlush();
    render();
  }).catch(e => { if (k === s.key) { s.err = e.message || String(e); render(); } }).finally(() => { s.poll = false; });
}, 3000);
function syFlush() { const s = syS(), n = s.list.length + s.fresh.length; s.list = s.fresh.concat(s.list).slice(0, 1500); if (n > 1500) s.more = true; s.fresh = []; }
const sySev = n => n <= 3 ? ['bad', n <= 2 ? 'awaria' : 'błąd'] : n === 4 ? ['sec', 'ostrzeżenie'] : ['', n === 5 ? 'uwaga' : n === 6 ? 'informacja' : 'szczegóły'];
const syWhen = id => { const d = new Date(id / 1000), t = d.toLocaleTimeString('pl-PL', { hour: '2-digit', minute: '2-digit', second: '2-digit' }); return d.toDateString() === new Date().toDateString() ? t : d.toLocaleDateString('pl-PL', { day: '2-digit', month: '2-digit' }) + ' ' + t; };
const syAddr = i => `<button class="ipb mono" data-act="ipCopy" data-v="${esc(i.addr)}" title="Kopiuj" data-nt>${esc(i.addr || '?')}</button> <span>port</span> <b class="mono" data-nt>${i.port}</b> <span class="mut">UDP i TCP</span>`;
const syHow = i => `<div class="syhow"><div>${syAddr(i)}</div>
  <div><b>UniFi, zdarzenia:</b> <span data-nt>Integrations → System Logging / SIEM → SIEM Server</span> <span class="mut">(starsze wersje:</span> <span class="mut" data-nt>Settings → Control Plane → Integrations)</span></div>
  <div><b>UniFi, zapora:</b> <span data-nt>Settings → CyberSecure → Traffic Logging → SIEM Server</span></div>
  <div class="mut">Inne urządzenia: ten sam adres i port w ustawieniach „remote syslog”.</div></div>`;
function viewSyslog() {
  const s = syS(), i = s.info;
  if (!s.at && !s.busy) setTimeout(() => { if (!s.busy) { syLoad(); render(); } }, 0);
  const off = i && !i.on, none = !s.list.length, filt = s.q || s.host || s.sev !== 7;
  const head = `<div class="top"><h1>Logi</h1>${logTabs()}${i && i.on ? `<span class="pill ${i.err || s.err ? 'bad' : 'ok'}">${i.err || s.err ? I('x') + '<span>nie działa</span>' : '<i class="dot"></i><span>na żywo</span>'}</span>` : ''}<div class="grow"></div>${i ? off ? `<button class="btn start" data-act="syOpts">Włącz…</button>` : `<button class="btn" data-act="syOpts">${I('cog')}Opcje…</button>` : ''}</div>`;
  const warn = (s.err || i && i.err ? `<div class="banner badb">${esc(T(s.err || i.err))}</div>` : '') + (i && i.full ? '<div class="banner">Dzisiejszy plik osiągnął 100 MB. Nowe wpisy widać na żywo, ale do jutra nie są zapisywane.</div>' : '');
  if (!i) return head + warn + (s.err ? '' : `<section class="card">${spin} czytam wpisy…</section>`);
  if (none && !filt && !s.busy) return head + warn + `<section class="card syempty">${off ? '<h2>Logi z urządzeń w sieci</h2><div class="mut">Baldur może zbierać wpisy z routera, przełączników, access pointów i innych urządzeń, które wysyłają syslog.</div>' : `<h2>Czekam na pierwszy wpis</h2><div class="mut">W urządzeniu wpisz ten adres i port:</div>${syHow(i)}`}</section>`;
  const hosts = [...new Set([...i.hosts.map(h => h.name), ...s.list.map(x => x.host), s.host].filter(Boolean))].sort((a, b) => a.localeCompare(b));
  const row = x => { const [c, n] = sySev(x.sev), on = s.open === x.id; return `<div class="syr ${c} ${on ? 'on' : ''}" data-key="s${x.id}"><button data-act="syRow" data-v="${x.id}" aria-expanded="${on}"><span class="syt" data-nt>${syWhen(x.id)}</span><span class="syh" data-nt>${esc(x.host)}</span><span class="sya" data-nt>${esc(x.app || '')}</span><span class="sym" data-nt>${c ? `<b class="sysv">${esc(T(n))}</b> ` : ''}${esc(x.msg)}</span></button>
    ${on ? `<div class="syd"><div><span class="mut">adres</span> <span class="mono" data-nt>${esc(x.src)}</span> · <span>${n}</span></div>${x.raw ? `<pre data-nt>${esc(x.raw)}</pre>` : ''}<button class="btn sm" data-act="ipCopy" data-v="${esc(x.raw || x.msg)}">${I('copy', 's')}Kopiuj</button></div>` : ''}</div>`; };
  return head + warn + `<section class="card sycard" aria-label="Wpisy syslog"><div class="sybar"><input class="inp" type="search" data-act="syQ" value="${esc(s.q)}" placeholder="Szukaj" aria-label="Szukaj we wpisach">
      <select class="inp" data-act="syHost" aria-label="Urządzenie"><option value="">Wszystkie urządzenia</option>${hosts.map(h => `<option value="${esc(h)}" ${h === s.host ? 'selected' : ''} data-nt>${esc(h)}</option>`).join('')}</select>
      <div class="seg" role="group" aria-label="Waga">${[[7, 'Wszystkie'], [4, 'Ostrzeżenia i błędy'], [3, 'Błędy']].map(([v, t]) => `<button class="${s.sev === v ? 'on' : ''}" data-act="sySev" data-v="${v}" aria-pressed="${s.sev === v}">${t}</button>`).join('')}</div>
      <div class="grow"></div>${s.fresh.length ? `<button class="synew" data-act="syNew">${I('up', 's')}<span>Nowe wpisy (${s.fresh.length})</span></button>` : ''}<span class="mut">${i.size > 1048576 ? `${Math.round(i.size / 1048576)} MB` : `${Math.ceil(i.size / 1024)} KB`}${i.drop ? ` · <span title="Za dużo wpisów naraz albo pełny plik dnia">pominięte: ${i.drop}</span>` : ''}</span></div>
    <div class="sylist" data-key="sylist">${s.list.map(row).join('') || `<div class="mut" style="padding:16px">${s.busy ? spin : 'Nic nie pasuje do szukania.'}</div>`}${s.more ? `<div style="padding:12px 16px"><button class="btn sm" data-act="syOld" ${s.busy ? 'disabled' : ''}>${s.busy === 'old' ? spin : ''}Starsze wpisy</button></div>` : ''}</div></section>`;
}
function syModal(m) {
  const i = syS().info || {};
  return `<div class="modal-bg"><section class="modal" role="dialog" aria-modal="true" aria-label="Serwer syslog" style="max-width:560px"><h2>Serwer syslog</h2>
    <div class="row" style="gap:14px;align-items:flex-end"><label class="field" style="flex:1"><span>Port</span><input class="inp mono" inputmode="numeric" data-act="syPort" value="${esc(m.port)}"></label><label class="field" style="flex:1"><span>Ile dni trzymać</span><input class="inp mono" inputmode="numeric" data-act="syDays" value="${esc(m.days)}"></label></div>
    ${syHow(Object.assign({}, i, { port: esc(m.port) }))}
    <div class="mut" style="font-size:12.5px">Baldur przyjmuje wpisy tylko z sieci domowej i trzyma najwyżej 200 MB.</div>
    ${m.err ? `<div class="banner badb">${esc(T(m.err))}</div>` : ''}
    <div class="row" style="justify-content:flex-end">${i.on ? `<button class="btn danger" data-act="syOff" ${m.busy ? 'disabled' : ''}>Wyłącz</button><div class="grow"></div>` : ''}<button class="btn" data-act="close">Anuluj</button><button class="btn ${i.on ? 'go' : 'start'}" data-act="sySave" ${m.busy ? 'disabled' : ''}>${m.busy ? spin : ''}${i.on ? 'Zapisz' : 'Włącz'}</button></div></section></div>`;
}
function sySave(on) {
  const m = U.modal; if (!m || m.busy) return; m.busy = true; m.err = ''; render();
  rawCall('syslogSet', { start: on, port: +m.port || 0, days: +m.days || 0 }).then(() => { if (U.modal === m) U.modal = null; syLoad(); }).catch(e => { m.err = e.message || String(e); syLoad(); }).finally(() => { m.busy = false; render(); });
}
function openLog(name) { U.logName = name; U.logM = ''; call('readLog', { name }).then(t => { U.logText = t; render(); }).catch(e => toast(e.message)); }

// ---------------------------------------------------------------- ustawienia
// formularz ustawień: kopia powstaje dopiero przy pierwszej zmianie (wcześniej pokazujemy aktualne S.cfg),
// więc po zapisie nie zostaje stara kopia, która udaje niezapisane zmiany
const MASK = '••••••••', SECRETS = ['PveToken', 'NtfyToken', 'PushToken', 'PushUser'];
const GROUPS = { s: ['Services', 'ProxyOn'], m: ['Pve', 'Pbs', 'Extra', 'Exclude', 'Snapshot', 'Autoremove'], api: ['PveAPI', 'PveToken', 'PveNode', 'PvePin', 'BackupSto'] };
function F() { return U.form || (U.form = Object.assign({}, S.cfg)); }
function cfgDiff(keys) { const f = U.form; if (!f) return false; return (keys || Object.keys(f)).some(k => (f[k] ?? '') !== (S.cfg[k] ?? '')); }
const notifyKeys = () => Object.keys(Object.assign({}, S.cfg, U.form)).filter(k => /^(Sched|Notify|Ntfy|Push|PublicURL|TimeZone|ImgCheck)/.test(k)); // puste pola nie przychodzą z serwera, więc też z formularza
function saveBtns(g) {
  const d = cfgDiff(g === 'n' ? notifyKeys() : GROUPS[g]);
  return `${d ? `<button class="btn" data-act="formReset" data-g="${g}">Cofnij zmiany</button>` : ''}<button class="btn go" data-act="saveCfg" ${d || (g === 'm' && S.firstRun) ? '' : 'disabled'}>Zapisz</button>`;
}
// zwijanie działów – każde urządzenie pamięta swoje; k = nazwa działu, def = zwinięty na starcie
const foldOn = (k, def) => { const v = store.get('baldur-dzial-' + k); return v ? v === 'zwiniety' : !!def; };
const foldBtn = (k, def, now = '') => `<button class="lab fold" data-act="fold" data-k="${k}" data-def="${def ? 1 : ''}" aria-expanded="${!foldOn(k, def)}">${I('chev', 's')}<span>${k}</span>${now ? `<span class="now">${now}</span>` : ''}</button>`;
const LAYN = { lista: 'A', karty: 'B', zadanie: 'C', nabrzeze: 'D' };
const palNow = kind => { const m = theme(), k = kind === 'ui' ? uiPal(m) : palCur(kind, m); return k ? esc(PALS[k].n) : 'jak motyw'; };
const foldSub = (k, def, now, body) => `<div class="foldsub">${foldBtn(k, def, now)}${foldOn(k, def) ? '' : body}</div>`;
// karta: pierwszy nagłówek staje się przyciskiem, reszta karty chowa się w CSS
const foldCards = h => h.replace(/<section class="card col"([^>]*)>(<div class="row"[^>]*>)?<div class="lab">([^<]+)<\/div>/g, (_, at, row, k) => `<section class="card col${foldOn(k) ? ' folded' : ''}"${at}>${row || ''}${foldBtn(k)}`);
function viewSettings() {
  if (U.form && !cfgDiff()) U.form = null;
  const f = U.form || S.cfg, b = busy(), kj = S.job && (S.job.kind === 'key' || S.job.kind === 'prepare') ? S.job : null;
  const inp = (k, lbl, hint, ph) => `<div class="field"><label for="f-${k}">${lbl}</label><input id="f-${k}" class="inp" data-act="form" data-k="${k}" value="${esc(f[k])}" placeholder="${esc(ph || '')}">${hint ? `<small>${hint}</small>` : ''}</div>`;
  const lay = (v, t, d) => `<button class="lay ${(S.cfg.Layout || 'lista') === v ? 'on' : ''}" data-act="layout" data-v="${v}"><b>${t}</b><small>${d}</small></button>`;
  const looks = `<section class="card col" style="gap:12px"><div class="lab">Język</div>
    ${flagSeg('lang', isWindow() ? LANG : langPick(), (isWindow() ? [] : [['', 'jak w przeglądarce']]).concat(LANGS), 'Język')}</section>
    <section class="card col" style="gap:14px"><div class="lab">Wygląd</div>
    ${foldSub('Układ pulpitu', 0, LAYN[S.cfg.Layout || 'lista'], `<div class="layouts">${lay('lista', 'A · Lista maszyn', 'tabela z zaznaczaniem, podsumowanie na górze')}${lay('karty', 'B · Host i kontenery', 'karta PVE z kontenerami, PBS i hosty obok')}${isView() ? '' : lay('zadanie', 'C · Zadanie na żywo', 'kolejka i przebieg aktualizacji na pierwszym planie')}${lay('nabrzeze', 'D · Nabrzeże', 'domki z maszynami na górze, pod spodem lista jak w A')}</div>`)}
    ${foldSub('Nabrzeże (układ D)', 0, '', `<div class="row" style="gap:10px 18px">
      <label class="switch"><input type="checkbox" data-act="wxTog" data-k="${WXK.on}" ${wxOn() ? 'checked' : ''}> Tło z pogody i pory dnia</label>
      <label class="switch"><input type="checkbox" data-act="wxTog" data-k="${WXK.net}" ${netOn() ? 'checked' : ''}> Ruch sieciowy (kropki)</label>
      <label class="switch"><input type="checkbox" data-act="wxTog" data-k="${HOLK}" ${holOn() ? 'checked' : ''}> Akcenty okolicznościowe (święta, Nowy Rok, Wielkanoc, 3 maja, 11 listopada)</label>
      ${wxOn() ? (() => { const l = wxJSON(WXK.loc), d = wxJSON(WXK.data); return `<button class="btn sm" data-act="wxLoc" ${U.wxAsking ? 'disabled' : ''}>${U.wxAsking ? spin : I('home', 's')}Położenie z tej przeglądarki</button><span class="mut" style="font-size:12.5px">${l && !l.no ? `${l.lat}, ${l.lon}${d && d.code != null ? ' · ' + WXNAME[wxKind(d.code)] + ', ' + Math.round(d.temp) + ' °C' : ''} · pogoda z Open-Meteo` : l ? 'brak zgody na położenie – tło tylko z pory dnia' : 'jeszcze nie pobrane'}</span>`; })() : ''}
    </div>`)}
    ${[['ui', 'Motyw', 0], ['out', 'Kolory przebiegu i logów', 1], ['term', 'Kolory terminala', 1]].slice(0, isView() ? 1 : 3).map(([kind, lab, def]) => foldSub(lab, def, palNow(kind), ['ciemny', 'jasny'].map(m => `<div class="mut">${m === 'jasny' ? 'tryb jasny' : 'tryb ciemny'}</div>${palPick(kind, m)}`).join(''))).join('')}
    ${foldSub('Czcionka', 1, FONTS.find(x => x[0] === font())[1], `<div class="fonts">${FONTS.map(([k, n, d]) => `<button class="lay fontopt ${font() === k ? 'on' : ''}" data-act="font" data-v="${k}" data-font="${k}"><b>${n}</b><span class="sample">Aktualizacja · zażółć gęślą jaźń · 0123456789</span><small>${d}</small></button>`).join('')}</div>`)}
    ${isView() ? '' : foldSub('Czcionka terminala i przebiegu', 1, MONOS.find(x => x[0] === mono())[1], `<div class="fonts">${MONOS.map(([k, n, d]) => `<button class="lay monoopt ${mono() === k ? 'on' : ''}" data-act="monoFont" data-v="${k}" data-m="${k}"><b>${n}</b><span class="sample" data-nt>root@pve:~# apt update ✓
0O 1lI |  ┌─┐ █▓░</span><small>${d}</small></button>`).join('')}</div>`)}
    ${foldSub('Wykresy i gęstość', 0, '', `<div class="row"><div class="seg" style="margin:0;align-self:flex-start">${[['1', 'z cieniowaniem'], ['0', 'same linie']].map(([v, t]) => `<button class="${shade() === v ? 'on' : ''}" data-act="shade" data-v="${v}">${t}</button>`).join('')}</div><div class="seg" style="margin:0;align-self:flex-start">${[['zwarta', 'Zwarta – więcej na ekranie'], ['normalna', 'Normalna – większe odstępy']].map(([v, t]) => `<button class="${dense() === v ? 'on' : ''}" data-act="dense" data-v="${v}">${t}</button>`).join('')}</div></div>`)}
    <div class="mut" style="font-size:12.5px" data-hint>Wszystko tutaj zmienia się od razu, bez zapisywania. ${isWindow() ? 'Zapamiętane w tym oknie.' : 'Każde urządzenie pamięta swoje.'}</div></section>`;
  if (isView()) return `<div class="top"><h1>Ustawienia</h1></div><div class="setgrid"><div class="setcol">${foldCards(looks)}</div><div class="setcol">${foldCards(viewAccess())}</div></div>`;
  const dirty = cfgDiff();
  return `<div class="top"><h1>Ustawienia</h1><span class="mut" style="font-size:12.5px">${esc(S.cfgFile)}</span></div>
    ${S.firstRun ? '<div class="banner info">Pierwsze uruchomienie – wpisz adres hosta Proxmox VE i zapisz. Potem w „Logowanie kluczem” dopisz klucz Baldura na każdej maszynie.</div>' : ''}
    <div class="setgrid"><div class="setcol">${foldCards(`
    <section class="card col" style="gap:14px"><div class="lab">Maszyny</div><div class="form">
      ${inp('Pve', 'Host Proxmox VE (ssh)', 'kontenery LXC aktualizowane są przez ten host – nie potrzebują własnych kluczy', 'np. root@pve1.example.com')}
      ${inp('Pbs', 'Proxmox Backup Server', 'puste = bez PBS', 'np. root@pbs.example.com')}
      ${inp('Extra', 'Inne hosty (Debian/Ubuntu)', 'po przecinku, np. admin@nas1.example.com', '')}
      ${inp('Exclude', 'Pomijane kontenery', 'numery, np. 105,120', '')}
    </div>
    <div class="row" style="gap:28px">
      <label class="switch"><input type="checkbox" data-act="formChk" data-k="Snapshot" ${f.Snapshot === '1' ? 'checked' : ''}> Snapshot kontenera przed aktualizacją</label>
      <label class="switch"><input type="checkbox" data-act="formChk" data-k="Autoremove" ${f.Autoremove === '1' ? 'checked' : ''}> Sprzątanie (autoremove + autoclean)</label>
    </div>
    <div class="row"><div class="grow"></div>${saveBtns('m')}</div></section>
    ${looks}
    ${viewAPI(f)}`)}</div><div class="setcol">${foldCards(`
    ${viewSvcSet(f)}
    ${viewNotify(f)}
    <section class="card col"><div class="row"><div class="lab">Logowanie kluczem</div><div class="grow"></div><button class="btn sm" data-act="testKeys" ${b ? 'disabled' : ''}>${I('key', 's')}Sprawdź wszystkie</button></div>
      ${S.targets.map(t => { const k = S.keyOk[t], fp = (S.hostKeys || {})[t]; return `<div class="row" data-key="${esc(t)}"><span class="mono">${esc(t)}</span>${fp ? `<span class="mut mono" style="font-size:11.5px" title="odcisk klucza serwera – porównaj na serwerze: ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub">${esc(fp)}</span>` : ''}<div class="grow"></div>${k === 'ok' ? `<span class="pill ok">${I('check')}klucz działa</span>` : k ? `<span class="pill sec" style="white-space:normal;height:auto;padding:4px 9px">${esc(k)}</span>` : '<span class="pill ghost">nie sprawdzano</span>'}
        ${k !== 'ok' ? `<button class="btn sm" data-act="keyDlg" data-t="${esc(t)}" ${b ? 'disabled' : ''}>Skonfiguruj…</button>` : ''}
        ${!/^root@/.test(t) ? `<button class="btn sm" data-act="prepDlg" data-t="${esc(t)}" ${b ? 'disabled' : ''}>Przygotuj host…</button>` : ''}</div>`; }).join('')}
      <div class="mut" style="font-size:13px" data-hint>Klucz bierze z ${esc(S.sshDir)} (id_ed25519, id_ecdsa, id_rsa)${isWindow() ? ' albo z usługi ssh-agent' : ''}. „Skonfiguruj” loguje się raz hasłem i dopisuje klucz na hoście. „Przygotuj host” – dla zwykłego użytkownika dopisuje regułę sudo bez hasła tylko dla apt-get.</div>
      ${S.pubKey ? `<div class="field"><label for="pubkey">Klucz publiczny Baldura${isWeb() ? ' (na ' + esc(S.selfHost) + ')' : ''} – do ręcznego dopisania w ~/.ssh/authorized_keys</label><div class="row"><input id="pubkey" class="inp mono grow" readonly value="${esc(S.pubKey)}" style="font-size:12px"><button class="btn sm" data-act="copyKey">${I('copy', 's')}Kopiuj</button></div></div>` : ''}
      ${kj ? `<div class="banner ${kj.running ? 'info' : kj.ok ? 'okb' : 'badb'}"><span>${kj.running ? spin + ' ' : ''}${esc(kj.title)}${kj.result ? ': ' + esc(kj.result) : ''}</span></div>${kj.lines.length ? `<div class="term box">${kj.lines.map(lineHTML).join('')}</div>` : ''}` : ''}
    </section>
    ${isWeb() ? viewAccess() : ''}`)}</div></div>
    ${dirty ? `<div class="savebar"><span>${I('save', 's')}Niezapisane zmiany w ustawieniach</span><div class="grow"></div><button class="btn" data-act="formReset">Cofnij</button><button class="btn go" data-act="saveCfg">Zapisz</button></div>` : ''}`;
}

// ---------------------------------------------------------------- ustawienia: adresy usług
function viewSvcSet(f) {
  const l = (S.svc || {}).list || [], free = l.filter(s => !s.machine), ms = machines().filter(m => m.name);
  const dirty = cfgDiff(GROUPS.s);
  return `<section class="card col" style="gap:14px"><div class="lab">Adresy usług</div>
    <div class="mut" style="font-size:13px" data-hint>Baldur otwiera adresy przed aktualizacją maszyny i po niej, i mówi, co przestało odpowiadać. Codzienne sprawdzenie pilnuje też końca certyfikatów (ostrzega od 21 dni).</div>
    <div class="field"><label for="f-Services">Adresy, po jednym w linii: adres i maszyna</label><textarea id="f-Services" class="inp mono" rows="8" data-act="form" data-k="Services" spellcheck="false" autocapitalize="off" style="padding:10px;font-size:12.5px;line-height:1.55;resize:vertical" placeholder="films.example.com media&#10;git.example.com http://git.example.com:3000">${esc(f.Services || '')}</textarea>
      <small>maszyna: nazwa, IP albo cały cel z reverse proxy – Baldur dopasuje ją sam</small></div>
    <div class="field" style="max-width:420px"><label for="f-ProxyOn">Reverse proxy działa na</label><select id="f-ProxyOn" class="inp" data-act="form" data-k="ProxyOn"><option value="">– nie podano –</option>${ms.map(m => `<option value="${esc(m.name)}" data-nt ${f.ProxyOn === m.name ? 'selected' : ''}>${esc(m.name)}</option>`).join('')}${f.ProxyOn && !ms.some(m => m.name === f.ProxyOn) ? `<option value="${esc(f.ProxyOn)}" data-nt selected>${esc(f.ProxyOn)}</option>` : ''}</select>
      <small>po aktualizacji tej maszyny i hosta PVE Baldur sprawdzi wszystkie adresy</small></div>
    ${l.length && !dirty ? `<div class="mut" style="font-size:12.5px">dopasowane do maszyn: ${l.length - free.length} z ${l.length}${free.length ? `<br><span>bez maszyny (tylko podgląd):</span> <span data-nt>${free.map(s => esc(s.name)).join(', ')}</span>` : ''}</div>` : ''}
    <div class="row"><div class="grow"></div>${saveBtns('s')}</div></section>`;
}

// ---------------------------------------------------------------- ustawienia: API Proxmoxa
function viewAPI(f) {
  // token widać podczas wpisywania; zapisany wraca z serwera jako kropki
  const inp = (k, lbl, hint, ph) => `<div class="field"><label for="f-${k}">${lbl}</label><input id="f-${k}" class="inp mono" type="text" data-act="form" data-k="${k}" value="${esc(f[k] || '')}" placeholder="${esc(ph || '')}" autocomplete="off" autocapitalize="off" spellcheck="false" data-lpignore="true">${hint ? `<small>${hint}</small>` : ''}</div>`;
  const t = U.apiTest;
  return `<section class="card col" style="gap:16px"><div class="row"><div class="lab">Proxmox API</div><span class="mut" style="font-size:12.5px" data-hint="here">historia z Proxmoxa, zasilanie, migawki i backupy maszyn – aktualizacje dalej przez SSH</span></div>
    <div class="form">
      ${inp('PveAPI', 'Adres API', 'puste = ' + esc(S.apiURL || 'host PVE z pola wyżej, port 8006'), 'puste = ' + (S.apiURL || 'https://…:8006'))}
      ${inp('PveToken', 'Token API', 'Centrum danych → Uprawnienia → Tokeny API; format uzytkownik@pve!nazwa=sekret. Zapisany pokazuje się jako kropki.', 'np. baldur@pve!baldur=sekret')}
      ${inp('PveNode', 'Węzeł', 'puste = nazwa hosta PVE', 'puste = nazwa hosta PVE')}
      ${inp('BackupSto', 'Magazyn na ręczne backupy', 'puste = pbs', 'puste = pbs')}
    </div>
    ${f.PvePin ? `<div class="row" style="font-size:12.5px"><span class="pill ok">${I('check')}certyfikat przypięty</span><span class="mono mut" style="font-size:11px;word-break:break-all">${esc(f.PvePin)}</span><button class="btn sm" data-act="formSet" data-k="PvePin" data-v="">Zapomnij</button></div>` : ''}
    ${t && t.cert ? `<div class="banner"><div class="col" style="gap:6px"><b>Certyfikat Proxmoxa nie jest zaufany (${esc(t.why)}).</b><span style="font-size:12.5px">Porównaj odcisk z tym w Proxmoxie (Węzeł → System → Certyfikaty, kolumna odcisk) i zatwierdź, jeśli się zgadza:</span><span class="mono" style="font-size:11.5px;word-break:break-all">${esc(t.cert)}</span></div><div class="grow"></div><button class="btn" data-act="trustCert" data-v="${esc(t.cert)}">Zaufaj temu certyfikatowi</button></div>` : ''}
    ${t && t.version ? `<div class="banner okb"><span>Połączono: Proxmox VE ${esc(t.version)}${t.perms && t.perms.length ? ' · uprawnienia do maszyn: ' + esc(t.perms.sort().join(', ')) : ' · token nie widzi uprawnień do /vms – nada się tylko do odczytu albo wcale'}</span></div>` : ''}
    ${t && t.err ? `<div class="banner badb">${esc(t.err)}</div>` : ''}
    ${U.apiHelp ? `<div class="term box" style="max-height:none;font-size:12px">${esc(`# na hoście Proxmox VE (raz) – użytkownik i token tylko z potrzebnymi uprawnieniami
pveum user add baldur@pve --comment "Baldur"
pveum role add Baldur --privs "VM.Audit,VM.PowerMgmt,VM.Snapshot,VM.Snapshot.Rollback,VM.Backup,Datastore.Audit,Datastore.AllocateSpace,Sys.Audit,SDN.Audit"
pveum acl modify / --users baldur@pve --roles Baldur
pveum user token add baldur@pve baldur --privsep 0
# skopiuj „value” – to sekret; w Baldurze: baldur@pve!baldur=SEKRET`).split('\n').map(l => `<div class="ln">${l || ' '}</div>`).join('')}</div>` : ''}
    <div class="row"><button class="btn sm" data-act="apiHelp">${U.apiHelp ? 'Schowaj' : 'Jak założyć token'}</button><div class="grow"></div>
      <button class="btn" data-act="testAPI" ${f.PveToken && !U.apiTesting ? '' : 'disabled'}>${U.apiTesting ? spin : I('search')}Sprawdź połączenie</button>
      ${saveBtns('api')}</div>
  </section>`;
}

let tzCache = '';
function tzNames() { if (!tzCache) { try { tzCache = Intl.supportedValuesOf('timeZone').map(z => `<option value="${z}">`).join(''); } catch (_) { tzCache = ' '; } } return tzCache; }
// harmonogram i powiadomienia – pola należą do tego samego formularza co adresy (jeden przycisk Zapisz)
function viewNotify(f) {
  const inp = (k, lbl, hint, ph, type = 'text') => `<div class="field"><label for="f-${k}">${lbl}</label><input id="f-${k}" class="inp ${type === 'url' ? 'mono' : ''}" type="${type === 'url' ? 'text' : type}" data-act="form" data-k="${k}" value="${esc(f[k] || '')}" placeholder="${esc(ph || '')}" autocomplete="off" spellcheck="false">${hint ? `<small>${hint}</small>` : ''}</div>`;
  const seg = (k, v, t) => `<button class="${(f[k] || '') === v ? 'on' : ''}" data-act="formSet" data-k="${k}" data-v="${v}">${t}</button>`;
  const anyN = f.NotifyHA || f.NotifyNtfy || f.PushUser || f.PushToken;
  return `<section class="card col" style="gap:16px"><div class="lab">Harmonogram i powiadomienia</div>
    <div class="row" style="gap:18px;align-items:flex-end">
      <label class="switch"><input type="checkbox" data-act="formChk" data-k="SchedOn" ${f.SchedOn === '1' ? 'checked' : ''}> Sprawdzaj codziennie o</label>
      <input class="inp mono" type="text" inputmode="numeric" maxlength="5" placeholder="04:00" data-act="form" data-k="SchedAt" value="${esc(f.SchedAt || '04:00')}" style="width:84px;text-align:center" aria-label="Godzina sprawdzania (GG:MM)">
      <span class="mut" style="font-size:12.5px">czas serwera: ${esc(S.serverTime || '')} (${esc(S.serverTZ || '')})</span><span data-hint="here">Samo sprawdzenie, niczego nie aktualizuje. Po restarcie Baldura nadrabia dzisiejsze, jeśli przegapił.</span>
    </div>
    <div class="row" style="gap:12px"><button class="btn" data-act="winOpen">${I('tool')}Okno serwisowe…</button><span class="pill ${S.win.cfg.on ? 'ok' : 'ghost'}">${S.win.cfg.on ? `${I('check')}${schedHTML(S.win.cfg.schedule)}` : 'wyłączone'}</span><span data-hint="here">Nocne aktualizacje wybranych kontenerów i hostów, z raportem rano.</span></div>
    <label class="switch"><input type="checkbox" data-act="imgChk" ${f.ImgCheck !== '0' ? 'checked' : ''}> szukaj nowszych obrazów Dockera <span data-hint="here">Przy każdym sprawdzaniu aktualizacji Baldur pyta rejestry (Docker Hub, ghcr.io i inne), czy pod tym samym znacznikiem jest nowszy obraz. Sam ich nie pobiera; zaktualizujesz je na karcie maszyny albo w oknie serwisowym.</span></label>
    <div class="form"><div class="field"><label for="f-TimeZone">Strefa czasowa Baldura</label><input id="f-TimeZone" class="inp" list="tzlist" data-act="form" data-k="TimeZone" value="${esc(f.TimeZone || '')}" placeholder="${isWindow() ? 'jak w systemie' : 'np. Europe/Berlin'}" autocomplete="off" spellcheck="false"><datalist id="tzlist">${tzNames()}</datalist><small>godziny w logach, historii i harmonogramie</small></div>${isWindow() ? '' : `<div class="field"><label>Język powiadomień</label>${flagSeg('nlang', S.cfg.Lang || LANG, LANGS, 'Język powiadomień')}<small>ntfy, Pushover i Home Assistant</small></div>`}</div>
    <div class="form">
      ${inp('NotifyHA', 'Home Assistant – webhook', 'http://ADRES_HA:8123/api/webhook/baldur – w HA automatyzacja z wyzwalaczem „Webhook”', 'np. http://homeassistant.local:8123/api/webhook/baldur', 'url')}
      ${inp('NotifyNtfy', 'ntfy – temat', 'https://ntfy.sh/twoj-tajny-temat albo własny serwer ntfy', 'np. https://ntfy.sh/baldur-…', 'url')}
      ${inp('NtfyToken', 'ntfy – token (opcjonalnie)', 'tylko dla tematów z dostępem na token', 'tk_…', 'password')}
      ${inp('PushUser', 'Pushover – klucz użytkownika', 'pushover.net po zalogowaniu: „Your User Key”', 'u…', 'password')}
      ${inp('PushToken', 'Pushover – token aplikacji', 'pushover.net → Create an Application/API Token (np. „Baldur”)', 'a…', 'password')}
      ${inp('PublicURL', 'Adres Baldura', 'kliknięcie w powiadomienie otwiera tę stronę', 'np. https://baldur.example.com', 'url')}
    </div>
    <div class="row" style="gap:18px">
      <span class="mut" style="font-size:13px">Po sprawdzeniu z harmonogramu:</span>
      <div class="seg" style="margin:0">${seg('NotifyMode', 'zmiany', 'gdy jest coś do zrobienia')}${seg('NotifyMode', 'zawsze', 'zawsze')}</div>
      <label class="switch"><input type="checkbox" data-act="formChk" data-k="NotifyJobs" ${f.NotifyJobs === '1' ? 'checked' : ''}> też po aktualizacji, instalacji, narzędziu i restarcie</label>
      ${isWeb() ? `<label class="switch"><input type="checkbox" data-act="termNote" ${f.NotifyTerm !== '0' ? 'checked' : ''}> przy otwarciu terminala (z adresem IP)</label>` : ''}
      <label class="switch"><input type="checkbox" data-act="bkNote" ${f.NotifyBk !== '0' ? 'checked' : ''}> gdy kopia albo zadanie serwera kopii się nie uda</label>
    </div>
    ${U.haHelp ? `<div class="term box" style="max-height:none;font-size:12px">${esc(`# Home Assistant → Ustawienia → Automatyzacje → Nowa → Edytuj w YAML
alias: Baldur – powiadomienie
triggers:
  - trigger: webhook
    webhook_id: baldur
    allowed_methods: [POST]
    local_only: true
actions:
  - action: notify.mobile_app_TWOJ_TELEFON
    data:
      title: "{{ trigger.json.title }}"
      message: "{{ trigger.json.message }}"
      data:
        clickAction: "{{ trigger.json.url }}"
        url: "{{ trigger.json.url }}"`).split('\n').map(l => `<div class="ln">${l || ' '}</div>`).join('')}</div>` : ''}
    <div class="row"><button class="btn sm" data-act="haHelp">${U.haHelp ? 'Schowaj' : 'Pokaż'} automatyzację dla Home Assistant</button><div class="grow"></div>
      <button class="btn" data-act="testNotify" ${anyN && !U.testing ? '' : 'disabled'}>${U.testing ? spin : I('ul')}Wyślij próbę</button>
      ${saveBtns('n')}</div>
  </section>`;
}

function viewAccess() {
  if (!U.sessLoaded) { U.sessLoaded = true; call('sessions').then(l => { U.sessions = l || []; render(); }).catch(() => {}); }
  const p = U.pw || (U.pw = { old: '', nw: '', nw2: '' });
  const okPw = p.old && p.nw.length >= 8 && p.nw === p.nw2;
  return `<section class="card col"><div class="lab">Dostęp</div>
    <div class="form" style="grid-template-columns:repeat(3,minmax(0,1fr))">
      <div class="field"><label for="pw-old">Obecne hasło</label><input id="pw-old" class="inp" type="password" data-act="pw" data-k="old" autocomplete="current-password"></div>
      <div class="field"><label for="pw-new">Nowe hasło</label><input id="pw-new" class="inp" type="password" data-act="pw" data-k="nw" autocomplete="new-password"><small>co najmniej 8 znaków</small></div>
      <div class="field"><label for="pw-new2">Powtórz nowe</label><input id="pw-new2" class="inp" type="password" data-act="pw" data-k="nw2" autocomplete="new-password"></div>
    </div>
    <div class="row"><span class="mut" style="font-size:13px" data-hint>Po zmianie hasła inne urządzenia zostaną wylogowane.</span><div class="grow"></div><button class="btn" data-act="changePw" ${okPw ? '' : 'disabled'}>Zmień hasło</button></div>
    <div class="lab" style="margin-top:6px">Zalogowane urządzenia</div>
    ${(U.sessions || []).map(x => `<div class="row" style="font-size:13px" data-key="${esc(x.id)}">${x.host ? `<b>${esc(x.host.split('.')[0])}</b>` : ''}<span class="mono${x.host ? ' mut' : ''}" title="${esc(x.host || '')}">${esc(x.ip)}</span><span class="mut" title="${esc(x.agent)}">${esc(uaShort(x.agent))}</span>${x.user && !isView() ? `<span class="pill ghost" data-nt>${esc(x.user)}</span>` : ''}<div class="grow"></div>${x.current ? '<span class="pill ok">to urządzenie</span>' : `<span class="mut">ostatnio ${ago(x.lastSeen)}</span><button class="btn sm" data-act="revoke" data-v="${esc(x.id)}">Wyloguj</button>`}</div>`).join('') || '<div class="mut">–</div>'}
    ${(U.sessions || []).length > 1 ? '<div class="row"><div class="grow"></div><button class="btn sm" data-act="revoke" data-v="*">Wyloguj wszystkie inne</button></div>' : ''}
  </section>${viewKeys()}${viewTOTP()}${isView() ? '' : viewAccounts()}`;
}
// konta tylko do podglądu – zakłada je administrator
function acLoad() { call('viewers').then(l => { U.ac = l || []; render(); }).catch(() => {}); }
function viewAccounts() {
  if (!U.ac) { if (!U.acAsked) { U.acAsked = true; acLoad(); } return ''; }
  const e = U.acEd;
  return `<section class="card col"><div class="lab">Konta tylko do podglądu</div>
    ${U.ac.map(x => `<div class="row" style="font-size:13px" data-key="ac${esc(x.user)}"><b data-nt>${esc(x.user)}</b>${x.totp ? `<span class="pill ok">${I('shield', 's')}kod z aplikacji</span>` : ''}<span class="mut">${x.devices ? `ostatnio ${ago(x.lastSeen)}` : 'niezalogowane'}</span><div class="grow"></div>
      ${x.totp ? `<button class="btn sm" data-act="acTotp" data-v="${esc(x.user)}">Wyłącz kod</button>` : ''}<button class="btn sm" data-act="acPass" data-v="${esc(x.user)}">Nowe hasło</button><button class="btn sm danger" data-act="acDel" data-v="${esc(x.user)}">Usuń</button></div>`).join('')}
    ${e ? `<div class="form" data-key="ace${esc(e.user || '')}" style="grid-template-columns:repeat(auto-fill,minmax(180px,1fr))">
      ${e.user ? '' : '<div class="field"><label for="ac-user">Login</label><input id="ac-user" class="inp" autocomplete="off" autocapitalize="none" spellcheck="false" maxlength="40"></div>'}
      <div class="field"><label for="ac-pass">${e.user ? `Nowe hasło dla ${esc(e.user)}` : 'Hasło'}</label><input id="ac-pass" class="inp" type="password" autocomplete="new-password"><small>co najmniej 8 znaków</small></div>
      <div class="field"><label for="ac-pass2">Powtórz hasło</label><input id="ac-pass2" class="inp" type="password" autocomplete="new-password"></div></div>
      ${e.err ? `<div class="bad" style="font-size:13px">${esc(e.err)}</div>` : ''}
      <div class="row"><div class="grow"></div><button class="btn" data-act="acCancel">Anuluj</button><button class="btn go" data-act="acSave" ${e.busy ? 'disabled' : ''}>${e.busy ? spin : ''}${e.user ? 'Zmień hasło' : 'Dodaj konto'}</button></div>`
    : `<div class="row"><span class="mut" style="font-size:13px" data-hint>Widzą stan, wykresy, pakiety i historię. Niczego nie uruchomią ani nie zmienią.</span><div class="grow"></div><button class="btn" data-act="acNew">Dodaj konto…</button></div>`}</section>`;
}
function acSave() {
  const e = U.acEd, v = id => (document.getElementById(id) || {}).value || '';
  const user = e.user || v('ac-user').trim(), password = v('ac-pass');
  if (password !== v('ac-pass2')) { e.err = 'hasła się różnią'; render(); return; }
  e.busy = true; e.err = ''; render();
  rawCall(e.user ? 'viewerPassword' : 'viewerAdd', { user, password })
    .then(l => { U.ac = l; U.acEd = null; U.sessLoaded = false; toast(e.user ? 'Hasło zmienione ✓' : 'Konto dodane ✓', true); })
    .catch(x => { e.err = x.message || String(x); e.busy = false; }).finally(render);
}
const acDo = (method, user, msg) => act(method, { user }, msg).then(l => { if (l) U.ac = l; U.sessLoaded = false; render(); }).catch(() => {});
// kod z aplikacji (Google Authenticator itp.) jako drugi składnik logowania
function tfLoad() { call('totpInfo').then(r => { U.tfInfo = r; render(); }).catch(() => {}); }
// klucze dostępu: logowanie odciskiem, twarzą albo PIN-em urządzenia
const unb = s => Uint8Array.from(atob(s.replace(/-/g, '+').replace(/_/g, '/')), c => c.charCodeAt(0));
const enb = x => btoa(String.fromCharCode(...new Uint8Array(x))).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
const keyErr = e => e.name === 'NotAllowedError' || e.name === 'AbortError' ? 'anulowane albo minął czas' : e.name === 'InvalidStateError' ? 'to urządzenie jest już na liście' : e.message || String(e);
const devName = () => { const u = navigator.userAgent, os = /iPhone/.test(u) ? 'iPhone' : /iPad/.test(u) || /Macintosh/.test(u) && navigator.maxTouchPoints > 1 ? 'iPad' : /Android/.test(u) ? 'Android' : /Windows/.test(u) ? 'Windows' : /Mac/.test(u) ? 'Mac' : /Linux/.test(u) ? 'Linux' : ''; const b = /Edg\//.test(u) ? 'Edge' : /Firefox\//.test(u) ? 'Firefox' : /Chrome\//.test(u) ? 'Chrome' : /Safari\//.test(u) ? 'Safari' : ''; return [os, b].filter(Boolean).join(' · '); };
function keyLoad() { return call('keyList').then(r => { U.keys = r; render(); }).catch(() => {}); }
function viewKeys() {
  if (!isWeb()) return '';
  if (!U.keys) { if (!U.keysAsked) { U.keysAsked = true; keyLoad(); } return ''; }
  const k = U.keys, e = U.keyEd, can = !k.why && window.PublicKeyCredential;
  const list = k.keys.map(x => `<div class="keyrow" data-key="${esc(x.id.slice(0, 16))}">${I('shield', 's')}<span><b data-nt>${esc(x.name)}</b><small class="mut"><span>dodane</span> ${whenHTML(x.created)}${x.used ? ` · <span>ostatnio</span> ${whenHTML(x.used)}` : ''}${x.here ? '' : ` · <span>pod adresem</span> <span class="mono" data-nt>${esc(x.rp)}</span>`}</small></span>${U.keyRm === x.id ? `<span class="row" style="gap:6px"><button class="btn sm" data-act="keyRmNo">Anuluj</button><button class="btn sm danger" data-act="keyRmOk" data-id="${esc(x.id)}">Na pewno usuń</button></span>` : `<button class="btn sm danger" data-act="keyRm" data-id="${esc(x.id)}">Usuń</button>`}</div>`).join('');
  const form = e ? `<div class="form" style="grid-template-columns:repeat(auto-fill,minmax(200px,1fr))">
      <div class="field"><label for="key-name">Nazwa urządzenia</label><input id="key-name" class="inp" maxlength="60" autocomplete="off" value="${esc(devName())}"></div>
      <div class="field"><label for="key-pass">Hasło do Baldura</label><input id="key-pass" class="inp" type="password" autocomplete="current-password"></div>
      ${U.tfInfo && U.tfInfo.on ? '<div class="field"><label for="key-code">Kod z aplikacji</label><input id="key-code" class="inp mono" inputmode="numeric" autocomplete="one-time-code" placeholder="123456"></div>' : ''}</div>
    ${e.err ? `<div class="bad" style="font-size:13px">${esc(e.err)}</div>` : ''}
    <div class="row"><div class="grow"></div><button class="btn" data-act="keyNo" ${e.busy ? 'disabled' : ''}>Anuluj</button><button class="btn start" data-act="keyGo" ${e.busy ? 'disabled' : ''}>${e.busy ? spin : I('check')}Dodaj</button></div>` : '';
  return `<section class="card col"><div class="lab">Logowanie odciskiem lub twarzą</div><span data-hint>Windows Hello, Face ID, odcisk na telefonie albo PIN urządzenia, zamiast hasła i kodu z aplikacji. Odcisk nie opuszcza urządzenia, Baldur dostaje tylko klucz publiczny. Hasło działa dalej.</span>
    ${list ? `<div>${list}</div>` : ''}${form}
    ${e ? '' : `<div class="row">${can ? '' : `<span class="mut" style="font-size:13px">${k.why ? esc(k.why) : 'Ta przeglądarka tego nie obsługuje.'}</span>`}<div class="grow"></div>${can ? `<button class="btn start" data-act="keyNew">${I('plus')}Dodaj to urządzenie</button>` : ''}</div>`}</section>`;
}
async function keyGo() {
  const e = U.keyEd; if (!e || e.busy) return;
  const v = id => { const x = document.getElementById(id); return x ? x.value : ''; }, name = v('key-name').trim();
  e.busy = true; e.err = ''; render();
  try {
    const o = await rawCall('keyBegin', { password: v('key-pass'), code: v('key-code') });
    const c = await navigator.credentials.create({ publicKey: { challenge: unb(o.challenge), rp: { id: o.rp, name: 'Baldur' }, user: { id: unb(o.handle), name: o.user, displayName: o.user },
      pubKeyCredParams: [-7, -257, -8].map(alg => ({ type: 'public-key', alg })), excludeCredentials: o.skip.map(id => ({ type: 'public-key', id: unb(id) })),
      authenticatorSelection: { residentKey: 'required', requireResidentKey: true, userVerification: 'required' }, attestation: 'none', timeout: 120000 } });
    const a = c.response, pub = a.getPublicKey && a.getPublicKey();
    if (!pub) throw new Error('Ta przeglądarka tego nie obsługuje.');
    await rawCall('keyAdd', { id: enb(c.rawId), client: enb(a.clientDataJSON), auth: enb(a.getAuthenticatorData()), pub: enb(pub), name });
    U.keyEd = null; toast('Urządzenie dodane ✓', true); await keyLoad();
  } catch (x) { e.err = keyErr(x); e.busy = false; }
  render();
}
async function keyElevate() {
  const m = U.modal; if (!m || m.type !== 'elevate' || m.busy) return;
  m.busy = true; m.err = ''; render();
  try {
    const o = await rawCall('keyElevate', {});
    const c = await navigator.credentials.get({ publicKey: { challenge: unb(o.challenge), rpId: o.rp, userVerification: 'required', timeout: 120000, allowCredentials: o.ids.map(id => ({ type: 'public-key', id: unb(id) })) } }), a = c.response;
    await rawCall('keyElevate', { id: enb(c.rawId), client: enb(a.clientDataJSON), auth: enb(a.authenticatorData), sig: enb(a.signature) });
    if (U.modal === m) U.modal = null; render(); m.then ? m.then() : termOpen(m.target);
  } catch (e) { m.busy = false; m.err = keyErr(e); render(); }
}
function viewTOTP() {
  if (!U.tfInfo) { if (!U.tfAsked) { U.tfAsked = true; tfLoad(); } return ''; }
  const i = U.tfInfo, t = U.tf || {};
  const pwc = (btn, act) => `<div class="form" style="grid-template-columns:repeat(auto-fill,minmax(200px,1fr))">
      <div class="field"><label for="tf-pass">Hasło do Baldura</label><input id="tf-pass" class="inp" type="password" autocomplete="current-password"></div>
      <div class="field"><label for="tf-code">Kod z aplikacji</label><input id="tf-code" class="inp mono" inputmode="numeric" autocomplete="one-time-code" placeholder="123456"></div></div>
    ${t.err ? `<div class="bad" style="font-size:13px">${esc(t.err)}</div>` : ''}
    <div class="row"><div class="grow"></div><button class="btn ${act === 'tfEnable' ? 'go' : 'danger'}" data-act="${act}" ${t.busy ? 'disabled' : ''}>${t.busy ? spin : ''}${btn}</button></div>`;
  let body;
  if (t.rec) body = `<div class="banner okb">Włączone ✓ – inne urządzenia zostały wylogowane i przy następnym logowaniu poproszą o kod.</div>
    <div class="col" style="gap:6px"><b>Kody zapasowe – zapisz je teraz, drugi raz się nie pokażą</b><div class="mut" style="font-size:12.5px">Każdy działa raz, zamiast kodu z aplikacji (np. gdy zgubisz telefon).</div>
    <div class="reccodes mono">${t.rec.map(esc).join('<br>')}</div><div class="row"><button class="btn sm" data-act="tfCopy">${I('copy', 's')}Kopiuj</button><button class="btn sm" data-act="tfDone">Zapisałem</button></div></div>`;
  else if (t.qr) body = `<div class="row" style="align-items:flex-start;gap:18px;flex-wrap:wrap"><img class="tfqr" src="${t.qr}" alt="kod QR do aplikacji uwierzytelniającej">
    <div class="col" style="gap:8px;flex:1;min-width:260px"><div style="font-size:13px">1. W Google Authenticator (albo Aegis, 1Password, Bitwarden) dodaj konto skanując kod QR.</div>
      <div style="font-size:13px">Nie możesz zeskanować? Wpisz ręcznie klucz:</div><div class="mono" style="font-size:13px;word-break:break-all;user-select:all">${esc(t.secret.replace(/(.{4})/g, '$1 ').trim())}</div>
      <div style="font-size:13px">2. Wpisz hasło i 6 cyfr, które pokazuje aplikacja.</div>${pwc('Włącz kod z aplikacji', 'tfEnable')}
      <button class="btn sm" style="align-self:flex-start" data-act="tfCancel">Anuluj</button></div></div>`;
  else if (i.on) body = `<div class="row"><span class="pill ok">${I('check')}włączone</span><span class="mut" style="font-size:13px">${isView() ? 'logowanie wymaga' : 'logowanie i otwieranie terminala wymagają'} kodu z aplikacji · kodów zapasowych zostało: ${i.recovery}</span></div>
    ${t.off ? pwc('Wyłącz kod z aplikacji', 'tfDisable') : '<div class="row"><div class="grow"></div><button class="btn sm" data-act="tfOff">Wyłącz…</button></div>'}`;
  else body = `<div class="row"><span class="mut" style="font-size:13px">Poza hasłem logowanie będzie wymagało 6 cyfr z aplikacji w telefonie (zmieniają się co 30 s).${isView() ? '' : ' Dotyczy też otwierania terminala.'}</span><div class="grow"></div><button class="btn go" data-act="tfBegin" ${t.busy ? 'disabled' : ''}>${I('shield')}Włącz…</button></div>`;
  return `<section class="card col"><div class="lab">Kod z aplikacji (Google Authenticator)</div>${body}
    <div class="mut" style="font-size:12px">${isView() ? 'Zgubiony telefon i kody zapasowe? Administrator może wyłączyć kod.' : `Zgubiony telefon i kody zapasowe? Na serwerze: <span class="mono">runuser -u baldur -- env HOME=/var/lib/baldur BALDUR_HOME=/var/lib/baldur baldur 2fa-off</span>`}</div></section>`;
}
async function tfAct(kind) {
  const t = U.tf || (U.tf = {});
  const v = id => { const x = document.getElementById(id); return x ? x.value : ''; };
  const pass = v('tf-pass'), code = v('tf-code');
  t.busy = true; t.err = ''; render();
  try {
    if (kind === 'begin') { const r = await call('totpBegin'); Object.assign(t, { qr: r.qr, secret: r.secret }); }
    if (kind === 'enable') { const rec = await call('totpEnable', { password: pass, code }); U.tf = { rec }; U.sessLoaded = false; tfLoad(); }
    if (kind === 'disable') { await call('totpDisable', { password: pass, code }); U.tf = {}; tfLoad(); toast('Kod z aplikacji wyłączony', true); }
  } catch (e) { t.err = e.message; }
  if (U.tf) U.tf.busy = false;
  render();
}

// ---------------------------------------------------------------- o programie
// nowe wydanie na GitHubie – pytamy tylko po kliknięciu
function relRow() {
  const r = U.rel, can = isWeb() && S.self && S.self.can;
  return `<div class="col" style="gap:8px"><div class="row"><button class="btn" data-act="relCheck" ${U.relBusy ? 'disabled' : ''}>${U.relBusy ? spin : I('sync')}Sprawdź, czy jest nowa wersja</button>
      ${r && r.err ? `<span class="pill bad">${esc(r.err)}</span>` : r && !r.newer ? `<span class="pill ok">${I('check')}masz najnowszą wersję</span>` : !r ? '<span class="mut" style="font-size:12.5px" data-hint="here">pyta GitHuba tylko po kliknięciu</span>' : ''}</div>
    ${r && r.newer ? `<div class="banner okb" style="align-items:flex-start"><div class="col" style="gap:4px;flex:1 1 320px"><b>Jest nowa wersja ${esc(r.version)}</b><span class="mut" style="font-size:12.5px">${esc(r.date)}</span>${r.items.length ? `<ul style="margin:4px 0 0;padding-left:18px;color:var(--tx2);font-size:13px" data-nt>${chgItems(r.items, 5)}</ul>` : ''}</div>
      ${can ? `<button class="btn go" data-act="relGet" ${busy() ? 'disabled' : ''}>${I('dl')}Pobierz i zainstaluj…</button>` : `<button class="btn" data-act="relPage">Otwórz stronę wydania</button>`}</div>` : ''}</div>`;
}
function relGet() {
  const name = `Baldur ${U.rel.version}`;
  U.modal = { type: 'update', phase: 'fetch', name }; render();
  rawCall('fetchUpdate').then(i => { if (U.modal && U.modal.type === 'update') U.modal = { type: 'update', phase: 'ready', name, info: i }; })
    .catch(e => { U.modal = { type: 'update', phase: 'error', name, err: e.message || String(e) }; }).finally(render);
}
function viewAbout() {
  const self = S.self || {};
  if (!document.querySelector('.chbox')) U.abMini = U.abKeep = false; // świeżo otwarta strona zaczyna od góry
  const mini = U.abMini && !isPhone(); // przewijany dziennik zwija kartę do logotypu i wersji
  return `<section class="card abcard abtop ${mini ? 'mini' : ''}"><div class="about"><img src="${IMG.logo}" alt="Baldur">
    <div class="abr"><div class="abh"><div class="brand" style="padding:0">${word().replace(/class="word/g, 'style="height:44px" class="word')}</div>
      <div class="row"><span class="pill acc big">wersja ${esc(S.version)}</span>${isView() ? '<span class="pill ghost big">tylko podgląd</span>' : isWeb() ? `<span class="pill ghost big">${esc(S.selfHost)} · Linux</span>` : isWindow() ? '<span class="pill ghost big">Windows · okno</span>' : '<span class="pill ghost big">podgląd</span>'}</div><button class="btn sm ico abtg" data-act="abToggle" aria-expanded="${!mini}" title="${mini ? 'Rozwiń' : 'Zwiń'}" aria-label="${mini ? 'Rozwiń' : 'Zwiń'}">${I('down', 's')}</button></div>
      <div class="abx" ${mini ? 'inert' : ''}><div>
      <div style="color:var(--tx2);max-width:600px;line-height:1.6">Aktualizacje po SSH: host Proxmox VE, Proxmox Backup Server, kontenery LXC i inne maszyny z Debianem lub Ubuntu. Najjaśniejszy z bogów, którego nic nie mogło zranić – pilnuje, żeby serwery były zdrowe.</div>
      <div class="abb">${isWeb() && !isView() ? `<div class="col" style="gap:8px"><div class="row"><button class="btn" data-act="pickFile" ${self.can ? '' : 'disabled'}>${I('ul')}Wgraj nową wersję…</button><span class="mut" style="font-size:12.5px" ${self.can ? 'data-hint="here"' : ''}>${self.can ? 'albo upuść paczkę baldur-server-*.tar.gz w dowolnym miejscu okna' : esc(self.why || '')}</span></div>
        <input id="upfile" type="file" accept=".gz,.tgz,application/gzip" hidden data-act="upfile"></div>` : ''}
      ${isView() ? '' : `${relRow()}
      <div class="row"><button class="btn" data-act="repOpen">${I('bug')}Zgłoś błąd…</button><span class="mut" style="font-size:12.5px" data-hint="here">przygotuje raport z ukrytymi nazwami, adresami i hasłami; Baldur sam niczego nie wysyła</span></div>`}</div>
      <div class="col mut" style="font-size:12.5px;gap:3px"><span>Ultima Tytus Łukaszewicz (Blåøyne) · licencja MIT</span><span><a href="${esc(S.repo)}" target="_blank" rel="noopener" data-act="repo">${esc(S.repo.replace('https://', ''))}</a></span>${isView() ? '' : `<span>ustawienia: ${esc(S.cfgFile)}</span><span>logi: ${esc(S.logDir)}</span>`}</div>
    </div></div></div></div></section>
    <section class="card abcard chcard" aria-label="Dziennik zmian"><h2>Dziennik zmian</h2><div class="chbox" data-key="chbox" tabindex="0">${changelog()}</div></section>`;
}

// dziennik zmian (CHANGELOG.pl.md po polsku, CHANGELOG.md w pozostałych językach): „## wersja · data” i „- punkt”
const chgOf = i => (LANG === 'pl' ? i.changesPl : i.changes) || i.changes || i.changesPl || [];
// punkty wersji; „### Poprawki” to nagłówek grupy, max = ile punktów z każdej grupy
const chgItems = (l, max = 1e9) => { let k = 0; return l.map(x => /^###\s/.test(x) ? (k = 0, `<li class="chh">${esc(x.replace(/^###\s+/, ''))}</li>`) : k++ < max ? `<li>${esc(x)}</li>` : '').join(''); };
// harmonijka: otwarta jest jedna wersja, z każdej grupy widać najpierw to, co najważniejsze (początek listy)
const CHG_TOP = 5;
let chgSrc = '', chgList = [];
function chgParse() {
  const src = LANG === 'pl' ? ZMIANY : CHANGELOG;
  if (src === chgSrc) return chgList;
  chgSrc = src; chgList = [];
  for (const l of src.split('\n')) {
    const h = /^##\s+(\S+)\s*(?:·\s*(.*))?$/.exec(l), v = chgList[chgList.length - 1];
    if (h) chgList.push({ v: h[1], date: h[2] || '', groups: [] });
    else if (v && /^###\s/.test(l)) v.groups.push({ name: l.replace(/^###\s+/, ''), items: [] });
    else if (v && /^-\s+/.test(l)) { if (!v.groups.length) v.groups.push({ name: '', items: [] }); v.groups[v.groups.length - 1].items.push(l.replace(/^-\s+/, '')); }
  }
  return chgList;
}
function changelog() {
  const l = chgParse(), open = U.chgOpen === undefined ? (l[0] || {}).v : U.chgOpen, all = U.chgAll || {};
  const li = x => `<li data-nt>${esc(x)}</li>`;
  return l.map(x => {
    const cur = x.v === S.version || x.v + '.0' === S.version, on = open === x.v, first = (x.groups[0] || { items: [''] }).items[0] || '';
    return `<div class="chv ${on ? 'on' : ''}" data-key="v${esc(x.v)}"><button class="chvh" data-act="chgOpen" data-v="${esc(x.v)}" aria-expanded="${on}"><span class="pill ${cur ? 'acc' : 'ghost'} big mono" data-nt>${esc(x.v)}</span><span class="mut" data-nt>${esc(x.date)}</span>${cur ? '<span class="pill ok">ta wersja</span>' : ''}<span class="chvs mut" data-nt>${on ? '' : esc(first)}</span>${I('down', 's')}</button>
      <div class="chvb" ${on ? '' : 'inert'}><div>${x.groups.map((g, k) => {
      const id = x.v + '/' + k, rest = g.items.length - CHG_TOP, full = !!all[id];
      return `${g.name ? `<div class="chh" data-nt>${esc(g.name)}</div>` : ''}<ul>${g.items.slice(0, rest > 1 ? CHG_TOP : undefined).map(li).join('')}</ul>${rest > 1 ? `<div class="chvm ${full ? 'on' : ''}" ${full ? '' : 'inert'}><div><ul>${g.items.slice(CHG_TOP).map(li).join('')}</ul></div></div><button class="btn sm chmore ${full ? 'on' : ''}" data-act="chgAll" data-k="${esc(id)}" aria-expanded="${full}">${I('down', 's')}<span>${full ? 'Pokaż mniej' : `Pokaż jeszcze ${rest}`}</span></button>` : ''}`;
    }).join('')}</div></div></div>`;
  }).join('');
}
// Karta zwija się raz, gdy zaczyna się czytanie dziennika. Przewijanie nigdy jej nie rozwija: tekst nie może uciekać spod oczu.
// Rozwinięta przyciskiem zostaje rozwinięta do ponownego otwarcia strony.
function abScroll(e) {
  const b = e.target; if (U.view !== 'o' || U.abMini || U.abKeep || !b.classList || !b.classList.contains('chbox') || isPhone()) return;
  const x = document.querySelector('.abx');
  if (b.scrollTop > 16 && b.scrollHeight - b.clientHeight > (x ? x.offsetHeight : 0) + 60) { U.abMini = true; render(); }
}
document.addEventListener('scroll', abScroll, true);
// po rozłożeniu nagłówek wersji staje u góry pola
function chgToggle(v) {
  const l = chgParse(), was = U.chgOpen === undefined ? (l[0] || {}).v : U.chgOpen;
  U.chgOpen = was === v ? '' : v; render();
  if (U.chgOpen) setTimeout(() => { const b = document.querySelector('.chbox'), e = b && b.querySelector('.chv.on'); if (e && b.scrollHeight > b.clientHeight) b.scrollTo({ top: e.offsetTop - b.offsetTop, behavior: 'smooth' }); }, 260);
}

// ---------------------------------------------------------------- aktualizacja Baldura (upuszczenie paczki)
function uploadFile(f) {
  if (!f) return;
  if (!isWeb()) { toast('Samoaktualizacja działa w wersji na serwerze.'); return; }
  if (!(S.self && S.self.can)) { toast((S.self && S.self.why) || 'Ta instalacja nie aktualizuje się sama.'); return; }
  if (!/\.(tar\.gz|tgz)$/i.test(f.name)) { toast('To nie paczka baldur-server-…-linux-amd64.tar.gz'); return; }
  if (busy()) { toast('Trwa zadanie – wgraj nową wersję, gdy się skończy.'); return; }
  U.modal = { type: 'update', phase: 'upload', name: f.name, size: f.size };
  render();
  fetch('/upload', { method: 'POST', headers: { 'X-Baldur': '1', 'X-Name': /^[\x20-\x7e]+$/.test(f.name) ? f.name : 'paczka.tar.gz', 'Content-Type': 'application/gzip' }, body: f, credentials: 'same-origin' })
    .then(r => r.json()).then(r => {
      if (r.login) { location.href = '/login'; return; }
      if (!U.modal || U.modal.type !== 'update') return;
      if (r.error) U.modal = { type: 'update', phase: 'error', name: f.name, err: r.error };
      else U.modal = { type: 'update', phase: 'ready', name: f.name, info: r.result };
      render();
    }).catch(e => { U.modal = { type: 'update', phase: 'error', name: f.name, err: e.message || String(e) }; render(); });
}
function updateModal(m) {
  const head = `<h2>${m.phase === 'apply' ? 'Aktualizuję Baldura…' : 'Zaktualizować Baldura?'}</h2>`;
  if (m.phase === 'fetch') return `${head}<div class="row">${spin}<span>Pobieram z GitHuba i sprawdzam ${esc(m.name)}…</span></div>`;
  if (m.phase === 'upload') return `${head}<div class="row">${spin}<span>Wysyłam i sprawdzam ${esc(m.name)} (${(m.size / 1e6).toFixed(1)} MB)…</span></div>`;
  if (m.phase === 'error') return `${head}<div class="banner badb">${esc(m.err)}</div><div class="row" style="justify-content:flex-end"><button class="btn" data-act="close">Zamknij</button></div>`;
  const i = m.info;
  if (m.phase === 'apply') return `${head}<div class="row">${spin}<span>Baldur ${esc(i.version)} uruchamia się – strona wróci sama za kilka sekund.</span></div>${m.slow ? '<div class="banner">Trwa to dłużej niż zwykle. Jeśli nowa wersja nie wstanie, Baldur sam wróci do poprzedniej (po 3 próbach). Na serwerze: <span class="mono">journalctl -u baldur -n 50</span></div>' : ''}`;
  return `${head}<div class="row"><span class="pill ghost big mono">${esc(i.current)}</span>${I('back', 's').replace('class="i s"', 'class="i s" style="transform:scaleX(-1)"')}<span class="pill ${i.newer ? 'ok' : 'sec'} big mono">${esc(i.version)}</span></div>
    ${(chgOf(i)).length ? `<div class="col wnwrap" style="gap:6px"><div class="lab">Co nowego</div><div class="whatsnew">${chgOf(i).map(c => `<div class="chg"><div class="row" style="gap:8px"><span class="pill acc mono">${esc(c.version)}</span><span class="mut" style="font-size:12px">${esc(c.date)}</span></div><ul data-nt>${chgItems(c.items)}</ul></div>`).join('')}</div></div>` : ''}
    <div class="checks">${i.checks.map(c => `<div class="${/STARSZA|ta sama/.test(c) ? 'sec' : 'ok'}">${/STARSZA|ta sama/.test(c) ? '!' : '✓'} ${esc(c)}</div>`).join('')}<div class="ok">✓ nic teraz nie trwa (sprawdzanie, aktualizacja, restart)</div></div>
    <div class="banner info" style="font-size:13px">Baldur podmieni program i uruchomi się od nowa – strona zniknie na kilka sekund i wróci sama. Poprzednia wersja zostaje obok jako zapas; gdyby nowa nie wstała, wraca stara.</div>
    <div class="mut" style="font-size:12.5px">Konto, klucz SSH, ustawienia i logi zostają.</div>
    <div class="row" style="justify-content:flex-end"><button class="btn" data-act="discardUpdate">Anuluj</button><button class="btn go" data-act="applyUpdate" ${busy() ? 'disabled' : ''}>${i.newer ? 'Zaktualizuj do ' + esc(i.version) : 'Podmień mimo to'}</button></div>`;
}

// ---------------------------------------------------------------- okna dialogowe
// ---------------------------------------------------------------- raport błędu
const REPHEAD = () => T('### Co się stało') + '\n', REPHINT = () => T('(opisz: co robiłeś, co miało być, co wyszło)');
function repOpen() {
  const j = S.job;
  U.toast = null; U.more = false;
  U.modal = { type: 'report', log: !!(j && !j.running && !j.ok), text: '', busy: true };
  repLoad();
}
function repLoad() {
  const m = U.modal, t = repText(); // przed rysowaniem: opis wpisany przez użytkownika
  m.busy = true; m.err = ''; render();
  const errs = errList().map(e => `${new Date(e.t).toLocaleString('pl-PL')} ${e.v} ${e.w}: ${e.m}${e.n > 1 ? ` (×${e.n})` : ''}`);
  // opis zostaje przy zmianie „dołącz log”
  const i = t.indexOf('\n### ', 1), own = t.startsWith(REPHEAD()) ? t.slice(REPHEAD().length, i < 0 ? undefined : i).trim() : '';
  rawCall('report', { report: { browser: navigator.userAgent, screen: `${U.view} · ${innerWidth}×${innerHeight} · ${theme()}`, errors: errs, log: m.log } })
    .then(r => { if (U.modal === m) m.text = REPHEAD() + '\n' + (own || REPHINT()) + '\n\n' + Tlines(r); }).catch(e => { m.err = e.message || String(e); })
    .finally(() => { m.busy = false; render(); const x = document.getElementById('reptext'); if (x && U.modal === m) { x.value = m.text; const a = m.text.indexOf(REPHINT()); if (a >= 0) { x.focus(); x.setSelectionRange(a, a + REPHINT().length); } x.scrollTop = 0; } });
}
const repText = () => (document.getElementById('reptext') || {}).value || '';
function openRepo(path) { if (isWindow()) call('openRepo', { name: path }).catch(e => toast(e.message)); else window.open(S.repo + path, '_blank', 'noopener'); }
function repCopy() {
  const x = document.getElementById('reptext');
  const old = () => { x.select(); document.execCommand('copy'); };
  (navigator.clipboard ? navigator.clipboard.writeText(x.value) : Promise.reject()).catch(old).then(() => toast('Raport skopiowany ✓', true));
}
function repSave() {
  const u = URL.createObjectURL(new Blob([repText()], { type: 'text/plain;charset=utf-8' })), a = document.createElement('a');
  a.href = u; a.download = `baldur-raport-${S.version}.txt`; document.body.appendChild(a); a.click(); a.remove(); setTimeout(() => URL.revokeObjectURL(u), 5000);
}
function reportModal(m) {
  return `<div class="modal-bg"><section class="modal rep" role="dialog" aria-label="Zgłoś błąd"><h2>Zgłoś błąd</h2>
    <div class="mut" style="font-size:13px">Nazwy maszyn, domeny, adresy i użytkownicy są zamienieni na znaczniki (host-1, ip-1…), a hasła, tokeny i klucze usunięte. <b>Przeczytaj raport, zanim go komuś przekażesz</b> – automat może czegoś nie rozpoznać. Możesz go tu poprawić. Zgłoszenia na GitHubie są publiczne; Baldur otworzy formularz, a raport wkleisz sam.</div>
    ${m.err ? `<div class="banner badb">${esc(m.err)}</div>` : ''}
    <textarea id="reptext" class="inp mono" data-act="repText" spellcheck="false" aria-label="Treść raportu" ${m.busy ? 'readonly' : ''}></textarea>
    <div class="row">${S.job ? `<label class="switch"><input type="checkbox" data-act="repLog" ${m.log ? 'checked' : ''} ${m.busy ? 'disabled' : ''}> Dołącz log ostatniego zadania</label>` : ''}${m.busy ? spin : ''}<div class="grow"></div>
      <button class="btn" data-act="close">Zamknij</button><button class="btn" data-act="repSave" ${m.text ? '' : 'disabled'}>${I('save')}Zapisz do pliku</button><button class="btn" data-act="repCopy" ${m.text ? '' : 'disabled'}>${I('copy')}Kopiuj raport</button><button class="btn go" data-act="repGit" ${m.text ? '' : 'disabled'}>Kopiuj i otwórz GitHub</button></div></section></div>`;
}
const keyCmd = () => `umask 077; mkdir -p ~/.ssh; printf '\\n%s\\n' '${S.pubKey.replace(/'/g, '')}' >> ~/.ssh/authorized_keys; chmod 700 ~/.ssh; chmod 600 ~/.ssh/authorized_keys`;
function modal() {
  const m = U.modal;
  if (m.type === 'report') return reportModal(m);
  if (m.type === 'gact') return gactModal(m);
  if (m.type === 'ncsteps') return `<div class="modal-bg"><section class="modal optwin" role="dialog" aria-modal="true" aria-label="Polecenia przepisu" style="width:min(900px,100%)"><div class="row owhead"><h2><span>Polecenia przepisu</span> <span class="mut" style="font-weight:400;font-size:14px" data-nt>· ${esc(m.r.name)}</span></h2><div class="grow"></div><button class="btn sm ico" data-act="close" aria-label="Zamknij" title="Zamknij">${I('x', 's')}</button></div>
    <div class="owbody"><div class="mut" style="font-size:12.5px">Te polecenia wykonają się w nowym kontenerze, jako root.</div>${m.r.steps.map((s, i) => `<b style="font-size:13.5px">${i + 1}. <span>${esc(s.name)}</span></b><pre class="rcpsh" data-nt>${esc(s.script.trim())}</pre>`).join('')}</div></section></div>`;
  if (m.type === 'restore') return rsModal(m);
  if (m.type === 'ctrm') return ctRmModal(m);
  if (m.type === 'hostnm') return `<div class="modal-bg"><section class="modal" role="dialog" aria-modal="true" aria-label="Zmień nazwę" style="max-width:440px"><h2>Zmień nazwę</h2>
      <div class="field"><label for="hn-n">Nazwa w Baldurze</label><input id="hn-n" class="inp" data-act="mval" data-k="name" value="${esc(m.name)}" placeholder="${esc(m.real)}" maxlength="32" autocomplete="off" spellcheck="false"></div>
      <div class="mut" style="font-size:12.5px">Na samej maszynie nic się nie zmieni. Puste pole przywraca jej własną nazwę.</div>${m.err ? `<div class="banner badb">${esc(m.err)}</div>` : ''}
      <div class="row" style="justify-content:flex-end"><button class="btn" data-act="close">Anuluj</button><button class="btn go" data-act="hostNmOk">${I('check')}Zapisz</button></div></section></div>`;
  if (m.type === 'stnm') return `<div class="modal-bg"><section class="modal" role="dialog" aria-modal="true" aria-label="Zmień nazwę" style="max-width:440px"><h2>Zmień nazwę</h2>
      <div class="field"><label for="sn-n">Nazwa stacka</label><input id="sn-n" class="inp mono" data-act="mval" data-k="name" value="${esc(m.name)}" maxlength="60" autocomplete="off" autocapitalize="off" spellcheck="false" data-nt></div>
      <div class="mut" style="font-size:12.5px">Dane i wolumeny zostają. Będzie krótka przerwa, a gdy usługi nie wstaną, wróci dawna nazwa. Lista poprzednich wersji zacznie się od nowa.</div>${m.err ? `<div class="banner badb">${esc(m.err)}</div>` : ''}
      <div class="row" style="justify-content:flex-end"><button class="btn" data-act="close">Anuluj</button><button class="btn start" data-act="stNmOk" ${busy() ? 'disabled' : ''}>Zmień nazwę</button></div></section></div>`;
  if (m.type === 'bkpurge') return bkPurgeModal(m);
  if (m.type === 'bkrm') return `<div class="modal-bg"><section class="modal" role="dialog" aria-label="Usunąć tę kopię?" style="max-width:520px"><h2>Usunąć tę kopię?</h2>
      <div style="font-size:13.5px"><b data-nt>${esc(m.name || '')}</b> · <span data-nt>${new Date(m.t * 1000).toLocaleString('pl-PL', { day: '2-digit', month: '2-digit', year: '2-digit', hour: '2-digit', minute: '2-digit' })} · ${szFmt(m.size)}</span></div>
      <div class="mut" style="font-size:12.5px">Tego nie da się cofnąć. Miejsce w magazynie zwolni się po najbliższym zwalnianiu miejsca na serwerze kopii.</div>
      <div class="row" style="justify-content:flex-end"><button class="btn" data-act="close">Anuluj</button><button class="btn danger" data-act="bkRmOk">${I('trash')}Usuń kopię</button></div></section></div>`;
  if (m.type === 'pbsreload') return `<div class="modal-bg"><section class="modal" role="dialog" aria-label="Przeładować usługę kopii?" style="max-width:540px"><h2>Przeładować usługę kopii?</h2>
      <div style="font-size:13.5px">Serwer kopii uruchomi nowy proces usługi i otworzy magazyny od zera. Zadania, które właśnie trwają, dokończą się w starym.</div>
      <div class="row" style="justify-content:flex-end"><button class="btn" data-act="close">Anuluj</button><button class="btn go" data-act="pbsReloadOk">${I('rot')}Przeładuj</button></div></section></div>`;
  if (m.type === 'progs') return progModal(m);
  if (m.type === 'ver') return verModal(m);
  if (m.type === 'put') return putModal(m);
  if (m.type === 'tag') return tagModal(m);
  if (m.type === 'dk') return dkModal(m);
  if (m.type === 'dkall') return dkAllModal(m);
  if (m.type === 'stver') return stVerModal(m);
  if (m.type === 'syslog') return syModal(m);
  if (m.type === 'stleave') return `<div class="modal-bg"><section class="modal" role="dialog" aria-label="Porzucić zmiany?" style="max-width:440px"><h2>Porzucić zmiany?</h2><div style="font-size:13.5px">Zmiany w plikach nie są zapisane i przepadną.</div><div class="row" style="justify-content:flex-end"><button class="btn" data-act="close">Zostań</button><button class="btn danger" data-act="stLeave">Porzuć zmiany</button></div></section></div>`;
  if (m.type === 'dockctl' && m.act === 'rm') return `<div class="modal-bg"><section class="modal" role="dialog" aria-label="${m.stack ? 'Usunąć stack?' : 'Usunąć kontener?'}" style="max-width:480px"><h2><span>${m.stack ? 'Usunąć stack' : 'Usunąć kontener'}</span> <span data-nt>${esc(m.name)}</span>?</h2>
      <div class="col" style="gap:8px;font-size:13.5px"><div>${m.stack ? 'Znikną wszystkie jego kontenery i sieć. Wolumeny i katalogi z danymi zostają.' : 'Wolumeny i katalogi z danymi zostają. Znikną pliki zapisane w samym kontenerze i jego log.'}</div>
        ${m.stack && m.dir ? `<div><span>Pliki stacka też zostają:</span> <span class="mono" data-nt>${esc(m.dir)}</span></div>` : m.ct && m.ct.proj ? `<div><span>Kontener należy do stacka</span> <b data-nt>${esc(m.ct.proj)}</b><span>, więc wróci, gdy ten stack zostanie znowu zastosowany.</span></div>` : !m.stack ? '<div class="sec">Ten kontener nie ma pliku compose, więc po usunięciu trzeba by go ułożyć od nowa.</div>' : ''}</div>
      <div class="row" style="justify-content:flex-end"><button class="btn" data-act="close">Anuluj</button><button class="btn danger" data-act="dockCtlOk">${I('trash')}Usuń</button></div></section></div>`;
  if (m.type === 'dockctl') { const st = m.act === 'stop', ttl = (st ? 'Zatrzymać ' : 'Zrestartować ') + m.name + '?'; return `<div class="modal-bg"><section class="modal" role="dialog" aria-label="${esc(ttl)}" style="max-width:460px"><h2>${esc(ttl)}</h2>
      <div style="font-size:13.5px">${m.stack ? (st ? 'Wszystkie kontenery stacka będą stały, dopóki ich nie uruchomisz.' : 'Krótka przerwa w działaniu całego stacka.') : st ? 'Kontener będzie stał, dopóki go nie uruchomisz.' : 'Krótka przerwa w działaniu tego kontenera.'}</div>
      <div class="row" style="justify-content:flex-end"><button class="btn" data-act="close">Anuluj</button><button class="btn ${st ? 'purp' : 'viol'}" data-act="dockCtlOk">${I(st ? 'stop' : 'rot')}${st ? 'Zatrzymaj' : 'Restart'}</button></div></section></div>`; }
  if (m.type === 'bkstop' && m.pbs) return `<div class="modal-bg"><section class="modal" role="dialog" aria-label="Przerwać zadanie?" style="max-width:520px"><h2>Przerwać zadanie?</h2>
      <div style="font-size:13.5px">Serwer kopii przerwie je od razu. To, co już zrobił, zostaje; resztę dokończy przy następnym uruchomieniu.</div>
      <div class="row" style="justify-content:flex-end"><button class="btn" data-act="close">Anuluj</button><button class="btn danger" data-act="bkStopOk">${I('stop')}Zatrzymaj</button></div></section></div>`;
  if (m.type === 'bkstop') return `<div class="modal-bg"><section class="modal" role="dialog" aria-label="Przerwać kopię?" style="max-width:520px"><h2>Przerwać kopię?</h2>
      <div style="font-size:13.5px">Proxmox przerwie ją od razu, w połowie maszyny. Kopie maszyn, które już się skończyły, zostają.</div>
      <div class="row" style="justify-content:flex-end"><button class="btn" data-act="close">Anuluj</button><button class="btn danger" data-act="bkStopOk">${I('stop')}Zatrzymaj</button></div></section></div>`;
  if (m.type === 'bkdel') return `<div class="modal-bg"><section class="modal" role="dialog" aria-label="Usunąć zadanie kopii?" style="max-width:520px"><h2>Usunąć zadanie kopii?</h2>
      <div style="font-size:13.5px">Kopie, które to zadanie już zrobiło, zostają w magazynie. Nowych nie będzie.</div>
      <div class="row" style="justify-content:flex-end"><button class="btn" data-act="close">Anuluj</button><button class="btn danger" data-act="bkDelOk">${I('trash')}Usuń zadanie</button></div></section></div>`;
  if (m.type === 'bksave') return `<div class="modal-bg"><section class="modal" role="dialog" aria-label="${m.isNew ? 'Utworzyć zadanie kopii?' : 'Zapisać zmiany w zadaniu kopii?'}" style="max-width:560px"><h2>${m.isNew ? 'Utworzyć zadanie kopii?' : 'Zapisać zmiany w zadaniu kopii?'}</h2>
      <div class="col" style="gap:6px;font-size:13.5px">${m.lines.map(l => `<div>${l}</div>`).join('')}</div>${m.isNew ? '' : '<div class="mut" style="font-size:12.5px">Proxmox zastosuje je od najbliższego przebiegu.</div>'}
      <div class="row" style="justify-content:flex-end"><button class="btn" data-act="close">Anuluj</button><button class="btn go" data-act="bkSaveOk">${I('check')}${m.isNew ? 'Utwórz' : 'Zapisz'}</button></div></section></div>`;
  if (m.type === 'acdel') return `<div class="modal-bg"><section class="modal" role="dialog" aria-label="Usuń konto" style="max-width:440px"><h2>Usunąć konto ${esc(m.user)}?</h2><div class="mut" style="font-size:13px">Jego urządzenia zostaną od razu wylogowane.</div>
      <div class="row" style="justify-content:flex-end"><button class="btn" data-act="close">Anuluj</button><button class="btn danger" data-act="acDelOk">Usuń</button></div></section></div>`;
  if (m.type === 'elevate') return `<div class="modal-bg"><section class="modal" role="dialog" aria-label="Potwierdź hasło" style="max-width:440px"><h2>${m.stack ? I('layers') + ' Pliki stacka – potwierdź hasło' : m.then ? I('ul') + ' Wgrywanie – potwierdź hasło' : I('term') + ' Terminal – potwierdź hasło'}</h2>
      <div class="mut" style="font-size:13px">${m.stack ? 'W plikach stacka bywają hasła, dlatego wpisz hasło do Baldura. Przez 15 minut na tym urządzeniu nie zapyta ponownie.' : m.then ? 'Pliki zapisuje root, dlatego wpisz hasło do Baldura. Przez 15 minut na tym urządzeniu nie zapyta ponownie.' : ''}</div><div class="mut" style="font-size:13px" ${m.then ? 'hidden' : ''}>Terminal daje roota na ${esc(m.title || 'maszynie')}. Wpisz hasło do Baldura – przez 15 minut kolejne terminale z tego urządzenia otworzą się bez pytania.</div>
      ${isWeb() && U.keys && U.keys.keys.some(x => x.here) && window.PublicKeyCredential ? `<button class="btn start" data-act="keyElev" ${m.busy ? 'disabled' : ''}>${I('shield')}Odcisk lub twarz</button>` : ''}
      <input id="elevpw" class="inp" type="password" autocomplete="current-password" aria-label="Hasło do Baldura" placeholder="hasło" autofocus>
      ${U.tfInfo && U.tfInfo.on ? '<input id="elevcode" class="inp mono" inputmode="numeric" autocomplete="one-time-code" aria-label="Kod z aplikacji" placeholder="kod z aplikacji (6 cyfr)">' : ''}
      ${m.err ? `<div class="bad" style="font-size:13px">${esc(m.err)}</div>` : ''}
      <div class="row" style="justify-content:flex-end"><button class="btn" data-act="close">Anuluj</button><button class="btn go" data-act="elevate" ${m.busy ? 'disabled' : ''}>${m.busy ? spin : I('check')}${m.then ? 'Dalej' : 'Otwórz terminal'}</button></div></section></div>`;
  if (m.type === 'update') return `<div class="modal-bg"><section class="modal" role="dialog" aria-label="Aktualizacja Baldura">${updateModal(m)}</section></div>`;
  if (m.type === 'ctopts') {
    const risks = m.changes.filter(c => c.risk), rs = m.changes.some(c => c.restart);
    return `<div class="modal-bg"><section class="modal" role="dialog" aria-label="Opcje"><h2>${m.node ? `Zapisać opcje hosta ${esc(m.name)}?` : `Zapisać opcje CT ${esc(m.id)} ${esc(m.name)}?`}</h2>
      ${m.changes.length ? `<div class="lgrid" style="grid-template-columns:auto minmax(0,1fr) auto minmax(0,1fr)">${m.changes.map(c => `<div class="lrow" data-key="${esc(c.name)}"><b>${esc(c.name)}</b><span class="mut" style="white-space:normal">${esc(c.old)}</span><span class="mut">→</span><span style="white-space:normal">${esc(c.new)}${c.restart ? ' <span class="pill sec">po restarcie</span>' : ''}</span></div>`).join('')}</div>` : '<div class="mut">Nic się nie zmienia.</div>'}
      ${risks.map(c => `<div class="banner"><span><b>${esc(c.name)}</b> – <span>${esc(c.risk)}</span></span></div>`).join('')}
      ${rs ? '<div class="mut" style="font-size:12.5px">Pozycje „po restarcie” Proxmox zapisze od razu, ale kontener zobaczy je dopiero po restarcie – Baldur sam go nie restartuje.</div>' : ''}
      <div class="row" style="justify-content:flex-end"><button class="btn" data-act="close" ${m.busy ? 'disabled' : ''}>Anuluj</button><button class="btn go" data-act="${m.node ? 'noApply' : 'ctApply'}" ${m.busy || !m.changes.length ? 'disabled' : ''}>${m.busy ? spin : I('check')}Zapisz</button></div></section></div>`;
  }
  if (m.type === 'upgrade') {
    const list = upgradable().filter(x => m.keys.includes(x.key));
    const order = { CT: 0, HOST: 1, PBS: 2, PVE: 3 };
    list.sort((a, b) => order[a.kind] - order[b.kind]);
    return `<div class="modal-bg"><section class="modal" role="dialog" aria-label="Aktualizacja"><h2>Zaktualizować ${list.length === 1 ? esc(list[0].name) : mach(list.length)}?</h2>
      <div class="col" style="gap:7px">${list.map((x, i) => `<div class="row" data-key="${esc(x.key)}">${list.length > 1 ? `<span class="mut mono">${i + 1}</span>` : ''}${kindPill(x)}<b class="grow">${esc(x.name)}</b>${isPhone() && x.count > 0 ? `<span class="pill up">${I('up')}${x.count}${x.security ? ' · ' + I('shield') + x.security : ''}</span>` : statePills(x)}</div>${restartLine(x) ? `<div style="padding-left:22px" data-key="r${esc(x.key)}">${restartLine(x)}</div>` : ''}`).join('')}</div>
      <div class="mut" style="font-size:13px">${list.length > 1 ? `Kolejność: kontenery → inne hosty → PBS → host PVE.${S.cfg.Snapshot === '1' ? ' Przed każdym kontenerem snapshot (jeśli storage pozwala; zostają 3 ostatnie, najwyżej 5 dni).' : ''} Aktualizacja działa na serwerze niezależnie od połączenia.` : `${list.length && list[0].kind === 'CT' && S.cfg.Snapshot === '1' ? '<span>Najpierw snapshot, jeśli storage pozwala (zostają 3 ostatnie, najwyżej 5 dni).</span> ' : ''}<span>Aktualizacja działa na serwerze niezależnie od połączenia.</span>`}</div>
      <div class="row" style="justify-content:flex-end"><button class="btn" data-act="close">Anuluj</button><button class="btn go" data-act="doUpgrade">${I('up')}Aktualizuj</button></div></section></div>`;
  }
  if (m.type === 'reboot') {
    const x = m.m, isPve = x.kind === 'PVE', user = (x.target.split('@')[0] || 'root');
    const s = statusOf(x.target);
    let body = '';
    if (isPve) {
      const res = ((pveStatus() || {}).res || []).filter(r => r.status === 'running').sort((a, b) => a.vmid - b.vmid);
      body = `<div style="color:var(--tx2)">${x.reboot ? esc(x.reboot.replace(/^kernel /, 'Nowe jądro: ')) + '. ' : ''}Restart zatrzyma wszystkie kontenery i maszyny wirtualne na kilka minut.</div>
        <div class="grid3" style="grid-template-columns:1fr 1fr;gap:6px 18px;font-size:14px">${res.map(r => `<div><span class="${r.onboot === false ? 'sec' : 'ok'}">●</span> ${r.type === 'lxc' ? 'CT' : 'VM'} ${esc(r.vmid)} ${esc(r.name)} <span class="${r.onboot === false ? 'sec' : 'mut'}">· ${r.onboot === false ? 'bez startu przy rozruchu' : r.onboot ? 'wstanie sam' : '?'}</span></div>`).join('')}</div>`;
    } else if (x.kind === 'CT') {
      body = `<div style="color:var(--tx2)">Krótka przerwa usług kontenera.${x.reboot ? ' Powód: ' + esc(x.reboot) + '.' : ''}</div>`;
    } else {
      body = `<div style="color:var(--tx2)">${x.reboot ? 'Powód: ' + esc(x.reboot) + '. ' : ''}Host będzie niedostępny przez chwilę.</div>`;
    }
    const selfCt = x.kind === 'CT' && S.selfHost && x.name.toLowerCase() === S.selfHost;
    const selfOnPve = isPve && S.selfHost && ((pveStatus() || {}).res || []).some(r => (r.name || '').toLowerCase() === S.selfHost);
    const selfWarn = isWeb() && (selfCt || selfOnPve) ? `<div class="banner">Baldur działa ${selfCt ? 'w tym kontenerze' : 'na tym hoście (' + esc(S.selfHost) + ')'} – strona zniknie na czas restartu i wróci sama${selfOnPve ? ', jeśli ' + esc(S.selfHost) + ' ma „start at boot”' : ''}.</div>` : '';
    const pbsWarn = x.kind === 'PBS' ? (s && +s.kv.pbstasks ? `Na PBS trwa ${esc(s.kv.pbstasks)} ${plural(+s.kv.pbstasks, 'zadanie', 'zadania', 'zadań')} (kopia albo synchronizacja z B2) – restart je przerwie.` : 'Jeśli trwa kopia zapasowa albo synchronizacja z B2 – zostanie przerwana.') : '';
    const want = x.hostname || x.name;
    const okBtn = !isPve || (m.confirm || '').trim().toLowerCase() === want.toLowerCase();
    return `<div class="modal-bg"><section class="modal ${isPve ? 'dangerous' : ''}" role="dialog" aria-label="Restart"><h2>Zrestartować ${esc(x.kind === 'CT' ? 'kontener ' + x.id + ' ' + x.name : x.name)}?</h2>
      ${body}${pbsWarn ? `<div class="banner">${pbsWarn}</div>` : ''}${selfWarn}
      ${isPve ? `<div class="field"><label for="rb-confirm">Wpisz <b class="mono">${esc(want)}</b>, żeby potwierdzić</label><input id="rb-confirm" class="inp mono" data-act="mval" data-k="confirm" value="${esc(m.confirm || '')}" autocomplete="off"></div>` : ''}
      ${x.kind !== 'CT' && user !== 'root' ? `<div class="field"><label for="rb-pass">Hasło sudo użytkownika ${esc(user)}</label><input id="rb-pass" class="inp" type="password" data-act="mval" data-k="password" autocomplete="off"><small>tylko do tego restartu, nigdzie nie zapisywane</small></div>` : ''}
      <div class="row" style="justify-content:flex-end"><button class="btn" data-act="close">Anuluj</button><button class="btn danger" data-act="doReboot" ${okBtn ? '' : 'disabled'}>Zrestartuj ${esc(x.kind === 'CT' ? 'CT ' + x.id : x.name)}</button></div></section></div>`;
  }
  if (m.type === 'key' || m.type === 'prep') {
    const key = m.type === 'key';
    return `<div class="modal-bg"><section class="modal" role="dialog" aria-label="${key ? 'Logowanie kluczem' : 'Przygotuj host'}"><h2>${key ? 'Logowanie kluczem' : 'Przygotuj host'} – ${esc(m.t)}</h2>
      <div style="color:var(--tx2)">${key ? 'Baldur zaloguje się raz hasłem i dopisze Twój klucz publiczny do ~/.ssh/authorized_keys. Gdy nie masz klucza – utworzy ~/.ssh/id_ed25519.' : 'Dopisze /etc/sudoers.d/baldur: ten użytkownik może bez hasła uruchamiać tylko apt-get i odczyt stanu dysków (smartctl). Potrzebne raz, dla zwykłego użytkownika (np. admin na nas1).'}</div>
      <div class="field"><label for="k-pass">${key ? 'Hasło do ' + esc(m.t) : 'Hasło sudo użytkownika ' + esc(m.t.split('@')[0])}</label><input id="k-pass" class="inp" type="password" data-act="mval" data-k="password" autocomplete="off"><small>używane tylko teraz, nigdzie nie zapisywane</small></div>
      ${key && S.pubKey ? `<div class="col" style="gap:8px;border-top:1px solid var(--line);padding-top:12px"><b style="font-size:13.5px">Serwer nie przyjmuje haseł?</b><div class="mut" style="font-size:13px">Zaloguj się tam po swojemu na to samo konto, wklej to polecenie, a potem sprawdź. Twoje klucze zostają.</div><pre class="rcpsh" style="white-space:pre-wrap;word-break:break-all;max-height:140px;overflow:auto" data-nt>${esc(keyCmd())}</pre><div class="row"><button class="btn sm" data-act="ipCopy" data-v="${esc(keyCmd())}">${I('copy', 's')}Kopiuj</button><button class="btn sm start" data-act="keyCheck">${I('key', 's')}Sprawdź</button></div></div>` : ''}
      <div class="row" style="justify-content:flex-end"><button class="btn" data-act="close">Anuluj</button><button class="btn go" data-act="${key ? 'doKey' : 'doPrep'}" ${m.password ? '' : 'disabled'}>${key ? 'Wgraj klucz' : 'Przygotuj'}</button></div></section></div>`;
  }
  return '';
}

// ---------------------------------------------------------------- zdarzenia
// stan rozwinięcia „Poprzednie” – inaczej odświeżenie widoku je zwija
document.addEventListener('toggle', e => { const d = e.target; if (d && d.dataset && d.dataset.spk) { U.spOpen = U.spOpen || {}; U.spOpen[d.dataset.spk] = d.open; } }, true);
document.addEventListener('click', e => {
  const el = e.target.closest('[data-act]');
  if (!el || el.disabled) return;
  const a = el.dataset.act;
  if (el.tagName === 'INPUT' && el.type !== 'checkbox' && a !== 'rsHow') return;
  if (U.view === 'stack' && stDirty() && ['view', 'openGuest', 'stOpen', 'logout', 'jobFull', 'spGo'].includes(a) && !U.modal) { U.modal = { type: 'stleave', go: () => el.isConnected ? el.click() : (U.view = 'docker', render()) }; U.more = false; return render(); }
  if (a === 'more' && e.target !== el && el.classList.contains('more')) { /* klik w środku arkusza – obsłuży przycisk */ }
  switch (a) {
    case 'tile': {
      const v = el.dataset.v;
      U.jobBack = '';
      if (v === 'restarty') { U.view = 'monitoring'; U.toReb = true; } else { U.view = 'pakiety'; U.pkgSec = v === 'bezp'; U.pkgQ = ''; U.pkgHost = ''; } // bez starych filtrów, żeby lista zgadzała się z liczbą
      render(); const mn = document.querySelector('.main'); if (mn) mn.scrollTop = 0;
      if (U.toReb) toReboots(!!U.mon);
      break;
    }
    case 'view': U.jobBack = ''; U.view = el.dataset.v; U.more = false; if (U.view !== 'ustawienia') { if (U.form && !cfgDiff()) U.form = null; U.sessLoaded = false; U.pw = null; U.ac = U.acEd = null; U.acAsked = false; } if (U.view === 'logi') U.logsLoaded = false; if (U.view === 'pulpit' && S.job && !S.job.running) U.hideJob = S.job.id; render(); document.querySelector('.main') && (document.querySelector('.main').scrollTop = 0); break;
    case 'more': if (e.target === el || el.tagName === 'BUTTON') { U.more = !U.more; render(); } break;
    case 'fold': { const k = el.dataset.k; store.set('baldur-dzial-' + k, foldOn(k, el.dataset.def) ? 'rozwiniety' : 'zwiniety'); render(); break; }
    case 'theme': setTheme(el.dataset.v); break;
    case 'themeTog': setTheme(theme() === 'jasny' ? 'ciemny' : 'jasny'); break;
    case 'pal': setPal(el.dataset.kind, el.dataset.v, el.dataset.mode); break;
    case 'ctOpen': ctOpen(); break;
    case 'noOpen': noOpen(); break;
    case 'noPlan': noPlan(); break;
    case 'noApply': noApply(); break;
    case 'ctClose': U.ct = null; render(); break;
    case 'noClose': U.no = null; render(); break;
    case 'ctReset': if (U.ct && U.ct.cur) { U.ct.f = Object.assign({}, U.ct.cur); U.ct.err = ''; render(); const e = document.getElementById('ct-description'); if (e) e.value = U.ct.f.description || ''; } break;
    case 'ctPlan': ctPlan(); break;
    case 'ctApply': ctApply(); break;
    case 'ctc': if (U.ct && U.ct.f) { U.ct.f[el.dataset.k] = el.checked; render(); } break;
    case 'wxLoc': wxLocate(true); render(); break;
    case 'histOpen': U.histOpen = U.histOpen || {}; U.histOpen[el.dataset.k] = !U.histOpen[el.dataset.k]; render(); break;
    case 'histMore': U.histN = (U.histN || 60) + 100; render(); break;
    case 'dkFold': { const k = 'baldur-dk-' + el.dataset.k; store.set(k, store.get(k) === '0' ? '1' : '0'); render(); break; }
    case 'monFold': { const k = 'baldur-mon-' + el.dataset.v; store.set(k, store.get(k) === '0' ? '1' : '0'); render(); break; }
    case 'monRow': U.monOpen = U.monOpen || {}; U.monOpen[el.dataset.k] = !U.monOpen[el.dataset.k]; render(); break;
    case 'rowOpen': U.rowOpen = U.rowOpen || {}; U.rowOpen[el.dataset.k] = !U.rowOpen[el.dataset.k]; render(); break;
    case 'font': setFont(el.dataset.v || ''); break;
    case 'monoFont': setMono(el.dataset.v || ''); break;
    case 'shade': store.set('baldur-cien', el.dataset.v); applyShade(); render(); break;
    case 'nlang': S.cfg.Lang = el.dataset.v; render(); act('setLang', { data: el.dataset.v }, 'Zapisane ✓').catch(() => {}); break;
    case 'lang': langSet(el.dataset.v || ''); break;
    case 'dense': store.set('baldur-gestosc', el.dataset.v); applyDense(); U.dmapW = 0; render(); break;
    case 'termOpen': termOpen(el.dataset.t); break;
    case 'termResume': termResume(el.dataset.id); break;
    case 'termTab': TM.act = el.dataset.id; TM.s[TM.act].focused = false; render(); break;
    case 'termClose': termClose(el.dataset.id); break;
    case 'termCopy': if (TM.s[TM.act]) termCopy(TM.s[TM.act]); break;
    case 'diskOpen': diskOpen(el.dataset.t, el.dataset.n); break;
    case 'diskBack': U.disk = U.disk.from || U.disk; render(); diskLoad(); break;
    case 'diskPool': U.disk.pool = el.dataset.v; U.disk.err = ''; poolsLoad(U.disk); render(); break;
    case 'poolTrim': U.view = 'narzedzia'; U.tool = 'trim'; U.toolPlan = null; U.toolSel = null; render(); break;
    case 'diskPath': U.disk.pool = ''; U.disk.path = el.dataset.p; U.disk.err = ''; render(); diskLoad(); break;
    case 'diskScan': diskScan(); break;
    case 'monLay': store.set('baldur-mon-uklad', el.dataset.v); render(); break;
    case 'check': act('check').then(() => { U.sel = null; U.view = 'pulpit'; U.openJob = false; U.more = false; render(); }); break;
    case 'refresh': act('refresh'); break;
    case 'sel': { const s = selection(); el.checked ? s.add(el.dataset.k) : s.delete(el.dataset.k); render(); break; }
    case 'selAll': { const s = selection(); if (el.checked) upgradable().forEach(m => s.add(m.key)); else s.clear(); render(); break; }
    case 'upgradeSel': U.modal = { type: 'upgrade', keys: [...selection()] }; render(); break;
    case 'upgradeOne': U.modal = { type: 'upgrade', keys: [el.dataset.k] }; render(); break;
    case 'pkgGo': U.pkgHost = el.dataset.k; U.view = 'pakiety'; render(); break;
    case 'upgradeAll': U.modal = { type: 'upgrade', keys: upgradable().map(m => m.key) }; render(); break;
    case 'doUpgrade': { const keys = U.modal.keys; U.modal = null; act('upgrade', { keys }).then(() => { render(); }); render(); break; }
    case 'stop': act('stop'); break;
    case 'hideJob': U.hideJob = S.job ? S.job.id : 0; U.openJob = false; U.lastTask = null; if (U.jobFull && U.jobBack) U.view = U.jobBack; U.jobFull = false; U.jobBack = ''; U.jobPick = null; render(); break;
    case 'sideTog': store.set('baldur-menu', menuMini() ? 'rozwiniete' : 'zwiniete'); render(); break;
    case 'dockMin': U.dockMin = !U.dockMin; render(); break;
    case 'jobFull': U.jobBack = U.view; U.jobFull = true; U.view = 'pulpit'; render(); break; // pełny ekran przebiegu jest na Pulpicie; „Do okienka” wraca tam, skąd go otwarto
    case 'jobDock': U.jobFull = false; if (U.jobBack) U.view = U.jobBack; U.jobBack = ''; render(); break;
    case 'hideNote': U.noteHidden = true; render(); break;
    case 'openJob': U.openJob = true; U.view = 'pulpit'; render(); break;
    case 'jobPick': U.jobPick = el.dataset.k; U.allLines = false; U.tkFull = true; keepTask(); render(); break;
    case 'allLines': U.allLines = !U.allLines; store.set('baldur-log-wszystko', U.allLines ? '1' : ''); render(); break;
    case 'onlyWarn': U.onlyWarn = !U.onlyWarn; store.set('baldur-log-bledy', U.onlyWarn ? '1' : ''); render(); break;
    case 'follow': U.follow = !U.follow; store.set('baldur-log-stoi', U.follow ? '' : '1'); render(); break;
    case 'reboot': { const x = machines().find(m => m.key === el.dataset.k); if (x) { U.modal = { type: 'reboot', m: x }; render(); } break; }
    case 'rebootHost': {
      const t = el.dataset.t, kind = t === S.cfg.Pve ? 'PVE' : t === S.cfg.Pbs ? 'PBS' : 'HOST', s = statusOf(t);
      const x = machines().find(m => m.target === t && m.kind === kind) || { key: kind + '|' + t + '|', kind, target: t, id: '', name: (s && s.kv.hostname) || t, hostname: s && s.kv.hostname, reboot: (s && s.kv.reboot) || '' };
      U.modal = { type: 'reboot', m: x }; render(); break;
    }
    case 'doReboot': { const m = U.modal; U.modal = null; act('reboot', { key: m.m.key, confirm: m.confirm || '', password: m.password || '' }).then(() => { U.view = 'pulpit'; render(); }); render(); break; }
    case 'close': U.modal = null; render(); break;
    case 'elevate': elevate(); break;
    case 'tfBegin': tfAct('begin'); break;
    case 'keyNew': U.keyEd = {}; if (!U.tfInfo) tfLoad(); render(); setTimeout(() => { const i = document.getElementById('key-pass'); if (i) i.focus(); }, 30); break;
    case 'keyNo': U.keyEd = null; render(); break;
    case 'keyGo': keyGo(); break;
    case 'keyRm': U.keyRm = el.dataset.id; render(); break;
    case 'keyRmNo': U.keyRm = ''; render(); break;
    case 'keyRmOk': U.keyRm = ''; rawCall('keyDelete', { id: el.dataset.id }).then(() => toast('Urządzenie usunięte ✓', true)).catch(e => toast(e.message || String(e))).finally(keyLoad); break;
    case 'keyElev': keyElevate(); break;
    case 'tfEnable': tfAct('enable'); break;
    case 'tfDisable': tfAct('disable'); break;
    case 'tfOff': U.tf = { off: true }; render(); break;
    case 'tfCancel': case 'tfDone': U.tf = {}; render(); break;
    case 'tfCopy': navigator.clipboard && navigator.clipboard.writeText(U.tf.rec.join('\n')).then(() => toast('Skopiowane', true)).catch(() => toast('Zaznacz i skopiuj ręcznie')); break;
    case 'ncOpen': ncOpen(); break;
    case 'diskStop': call('diskStop').then(() => diskLoad()).catch(e => toast(e.message)); break;
    case 'spStop': call('speedStop').catch(e => toast(e.message)); break;
    case 'lanStop': if (U.lanW && U.lanW.ctl) { U.lanW.stopped = true; U.lanW.ctl.abort(); } break;
    case 'spGo': U.spT = el.dataset.t; U.spH = null; U.jobBack = ''; U.view = 'siec'; render(); call('speedRun', { target: U.spT }).catch(e => toast(e.message)); break;
    case 'spOpen':
      U.spT = el.dataset.t; U.spH = null; U.spWin = { n: el.dataset.n }; spLoad(); render();
      if (!(S.speed && S.speed.running)) call('speedRun', { target: U.spT }).catch(e => toast(e.message));
      break;
    case 'spClose': U.spWin = null; render(); break;
    case 'spRun': call('speedRun', { target: U.spT }).catch(e => toast(e.message)); break;
    case 'lanRun': lanRun(); break;
    case 'ncc': U.nc.f[el.dataset.k] = el.checked; if (el.dataset.k === 'two') ncNet(); render(); ncAuto(0); break;
    case 'ncRcp': ncPick(el.dataset.v); break;
    case 'ncSteps': U.modal = { type: 'ncsteps', r: ncRcp() }; render(); break;
    case 'ncShow': U.nc.show = !U.nc.show; render(); break;
    case 'ncCopy': clipWrite(U.nc.res.pass).then(() => toast('Skopiowane ✓', true)).catch(() => { U.nc.show = true; toast('Nie udało się skopiować – zaznacz hasło i skopiuj ręcznie'); }); break;
    case 'ncAgain': call('recipeForget').catch(() => {}); U.openJob = false; ncOpen(); break;
    case 'ncResult': if (U.view !== 'nowy') setBack(); U.view = 'nowy'; U.nc = { run: true }; render(); break;
    case 'ncStatic': U.nc.f.static = el.dataset.v === '1'; render(); ncAuto(0); break;
    case 'ncIP': ncNextIP(); break;
    case 'ncID': U.nc.f.id = +el.dataset.v; render(); break;
    case 'ncCreate': ncCreate(); break;
    case 'ncBaldurKey': { const f = U.nc.f; if (!f.keys.includes(S.pubKey.trim())) f.keys = (f.keys.trim() + '\n' + S.pubKey.trim()).trim(); render(); break; }
    case 'termNote': F().NotifyTerm = el.checked ? '' : '0'; render(); break;
    case 'imgChk': F().ImgCheck = el.checked ? '' : '0'; render(); break;
    case 'bkNote': F().NotifyBk = el.checked ? '' : '0'; render(); break;
    case 'pkgHost': U.pkgHost = el.dataset.v; render(); break;
    case 'pkgSec': U.pkgSec = !U.pkgSec; render(); break;
    case 'pkgGroup': U.pkgGroup = !U.pkgGroup; render(); break;
    case 'pick': setPick(el.dataset.k, el.dataset.n, el.checked); render(); break;
    case 'pickG': for (const k of el.dataset.ks.split('\u0002')) setPick(k, el.dataset.n, el.checked); render(); break;
    case 'pickClear': U.pick.clear(); U.plan = null; render(); break;
    case 'install': act('install', { sel: selObj() }).then(() => { U.pick.clear(); U.plan = null; render(); }); break;
    case 'log': openLog(el.dataset.v); break;
    case 'logTab': U.logTab = el.dataset.v; render(); break;
    case 'sySev': { const s = syS(); s.sev = +el.dataset.v; s.open = 0; syLoad(); render(); break; }
    case 'syRow': { const s = syS(), v = +el.dataset.v; s.open = s.open === v ? 0 : v; render(); break; }
    case 'syNew': { syS().open = 0; syFlush(); render(); const b = document.querySelector('.sylist'); if (b) b.scrollTop = 0; break; }
    case 'syOld': syLoad(true); render(); break;
    case 'syOpts': { const i = syS().info || {}; U.modal = { type: 'syslog', port: String(i.port || 5514), days: String(i.days || 14) }; render(); break; }
    case 'sySave': sySave(true); break;
    case 'syOff': sySave(false); break;
    case 'logM': U.logM = el.dataset.v; render(); break;
    case 'logWarn': U.logWarn = !U.logWarn; render(); break;
    case 'reloadLogs': U.logsLoaded = false; render(); break;
    case 'openLogDir': act('openLogDir'); break;
    case 'formChk': F()[el.dataset.k] = el.checked ? '1' : '0'; render(); break;
    case 'layout': { // wygląd pulpitu zapisuje się od razu, bez ruszania innych niezapisanych pól
      const v = el.dataset.v; if (U.form) U.form.Layout = v;
      S.cfg = Object.assign({}, S.cfg, { Layout: v }); if (isView()) store.set('baldur-uklad', v); render();
      if (isView()) break;
      act('saveConfig', { cfg: Object.assign({}, S.cfg, { Layout: v }) }, 'Wygląd pulpitu zapisany ✓');
      break;
    }
    case 'formReset': {
      const g = el.dataset.g, keys = g === 'n' ? notifyKeys() : GROUPS[g];
      if (U.form && keys) for (const k of keys) U.form[k] = S.cfg[k]; else U.form = null;
      render(); break;
    }
    case 'saveCfg': {
      const f = F();
      const tokenChanged = f.PveToken && f.PveToken !== S.cfg.PveToken || f.PveAPI !== S.cfg.PveAPI || f.PvePin !== S.cfg.PvePin;
      act('saveConfig', { cfg: f }, 'Zapisano ✓').then(() => {
        // od razu pokaż zapisane (stan z serwera dojdzie za chwilę); sekrety jak z serwera – kropki
        const c = Object.assign({}, S.cfg, f); for (const k of SECRETS) if (c[k]) c[k] = MASK; S.cfg = c;
        U.form = null; U.sel = null; U.monAt = 0; U.mon = null; render();
        // nowy token – od razu sprawdź, czy działa
        if (tokenChanged && f.PveToken) { U.apiTesting = true; U.apiTest = null; render(); call('testAPI', { cfg: f }).then(r => { U.apiTest = r; }).catch(e => { U.apiTest = { err: e.message || String(e) }; }).finally(() => { U.apiTesting = false; render(); }); }
      }).catch(() => {}); // błąd pokazał już act()
      break;
    }
    case 'testKeys': act('testKeys'); break;
    case 'keyDlg': U.modal = { type: 'key', t: el.dataset.t }; render(); break;
    case 'smInst': { const t = el.dataset.t; call('progsInstall', { target: t, keys: ['smartmontools'] }).then(() => { U.dockMin = false; smAfter(t); render(); }).catch(e => toast(e.message || String(e))); break; }
    case 'smPrep': U.modal = { type: 'prep', t: el.dataset.t.replace(/^host:/, ''), sm: el.dataset.t }; render(); break;
    case 'keyCheck': U.modal = null; act('testKeys'); render(); break;
    case 'prepDlg': U.modal = { type: 'prep', t: el.dataset.t }; render(); break;
    case 'doKey': { const m = U.modal; U.modal = null; act('setupKey', { target: m.t, password: m.password }); render(); break; }
    case 'doPrep': { const m = U.modal; U.modal = null; act('prepareHost', { target: m.t, password: m.password }).then(() => { if (m.sm) smAfter(m.sm); }).catch(() => {}); render(); break; }
    case 'logout': logout(); break;
    case 'repOpen': repOpen(); break;
    case 'repCopy': repCopy(); break;
    case 'repGit': repCopy(); openRepo('/issues/new?template=bug_report.yml&version=' + encodeURIComponent(S.version)); break; // w adresie tylko wersja – raport idzie przez schowek
    case 'repo': e.preventDefault(); openRepo(''); break;
    case 'repSave': repSave(); break;
    case 'copyKey': { const i = document.getElementById('pubkey'); i.select(); (navigator.clipboard ? navigator.clipboard.writeText(i.value) : Promise.reject()).then(() => toast('Skopiowane ✓', true)).catch(() => { document.execCommand('copy'); toast('Skopiowane ✓', true); }); break; }
    case 'changePw': act('changePassword', { old: U.pw.old, new: U.pw.nw }, 'Hasło zmienione ✓').then(() => { U.pw = null; for (const id of ['pw-old', 'pw-new', 'pw-new2']) { const x = document.getElementById(id); if (x) x.value = ''; } U.sessLoaded = false; render(); }); break;
    case 'bkReload': if (U.bkTab === 'pbs') pbsLoad(); else bkLoad(); break;
    case 'bkTab': U.bkTab = el.dataset.v; render(); break;
    case 'bkHide': if (el.dataset.v === 'clog') { clogClose(); break; } U.bkFull = false; dockDrop(el.dataset.v); break;
    case 'tkFull': U.tkFull = !U.tkFull; keepTask(); render(); break;
    case 'logTog': logTog(); break;
    case 'verOpen': { const cp = U.bk.copies.copies || {}, rows = bkMach().map(m => { const w = verWait(cp[m.vmid]); return { id: +m.vmid, kind: m.type === 'qemu' ? 'VM' : 'CT', name: m.name || '', n: w.length, size: w.reduce((a, x) => a + (x.size || 0), 0), volid: w.length ? w[0].volid : '' }; }).filter(x => x.n); U.modal = { type: 'ver', rows, sel: new Set(rows.filter(x => x.kind === 'CT').map(x => x.id)) }; render(); break; }
    case 'verSel': el.checked ? U.modal.sel.add(+el.dataset.id) : U.modal.sel.delete(+el.dataset.id); render(); break;
    case 'verGo': { const m = U.modal, ver = m.rows.filter(x => m.sel.has(x.id)).map(x => ({ id: x.id, volid: x.volid, n: x.n })); U.modal = null; render(); rawCall('verifyAll', { ver }).then(() => verAttach()).catch(e => toast(e.message || String(e))); break; }
    case 'chBig': U.chBig = U.chBig === el.dataset.k ? '' : el.dataset.k; render(); break;
    case 'sysOpen': U.sysOpen = U.sysOpen || {}; U.sysOpen[el.dataset.t] = !U.sysOpen[el.dataset.t]; render(); break;
    case 'ipCopy': (navigator.clipboard ? navigator.clipboard.writeText(el.dataset.v) : Promise.reject()).then(() => toast('Skopiowane ✓', true)).catch(() => toast('Zaznacz i skopiuj ręcznie')); break;
    case 'hnAgain': hostNetLoad(true); break;
    case 'svcFold': store.set('baldur-adresy', svcOpen() ? '0' : '1'); render(); break;
    case 'smOpen': { const o = U.smOpen = U.smOpen || {}, v = el.dataset.v; o[v] = !o[v]; render(); break; }
    case 'smAgain': smTarget(el.dataset.t, true); break;
    case 'tagOpen': tagOpen(el.dataset.v); break;
    case 'tagCol': U.modal.bg = el.dataset.v; render(); break;
    case 'tagSug': U.modal.name = el.dataset.v; U.modal.bg = U.modal.bg0 = tagHex(el.dataset.v); tagDo(m => rawCall('tagPut', { kind: m.kind, id: +m.id || 0, target: m.kind === 'host' ? m.id : '', name: m.name, start: true })); break;
    case 'tagSave': tagDo(async m => { if (!m.old) await rawCall('tagPut', { kind: m.kind, id: +m.id || 0, target: m.kind === 'host' ? m.id : '', name: m.name, start: true }); if (m.old || m.bg !== tagHex(m.name)) await rawCall('tagSave', { key: m.old || m.name, name: m.name, data: m.bg, act: '' }); }); break;
    case 'tagDel': tagDo(m => rawCall('tagPut', { kind: m.kind, id: +m.id || 0, target: m.kind === 'host' ? m.id : '', name: m.old, start: false })); break;
    case 'dkOpen': U.modal = { type: 'dk', key: el.dataset.k, sel: new Set(imgUp(el.dataset.k).filter(x => x.up && !x.keep).map(x => x.name)), safe: true }; render(); break;
    case 'dkSel': el.checked ? U.modal.sel.add(el.dataset.v) : U.modal.sel.delete(el.dataset.v); render(); break;
    case 'dkSafe': U.modal.safe = el.checked; render(); break;
    case 'dkGo': { const m = U.modal; U.modal = null; render(); rawCall('dockUp', { sel: { [m.key]: [...m.sel] }, start: m.safe }).catch(e => toast(e.message || String(e))); break; }
    case 'putPick': putPick(); break;
    case 'putRm': U.modal.files.splice(+el.dataset.v, 1); U.modal.dup = null; render(); break;
    case 'putGo': putGo(el.dataset.v); break;
    case 'winDk': U.winEd.f.docker = el.checked; render(); break;
    case 'winDkS': { const d = U.winEd.f.dockSet, k = el.dataset.k, keep = el.dataset.v === '1'; if (el.checked === !keep) delete d[k]; else d[k] = el.checked; render(); break; }
    case 'smRange': U.smR = el.dataset.v; render(); break;
    case 'updTab': store.set(TABK + el.dataset.kind, 'aktualizacje'); render(); setTimeout(() => { const t = document.querySelector('.tabcard'); if (t) t.scrollIntoView({ block: 'nearest', behavior: 'smooth' }); const o = document.querySelector('.ctabs .on'); if (o && o.getBoundingClientRect().bottom > innerHeight - 160) t.scrollIntoView({ block: 'start', behavior: 'smooth' }); }, 60); break;
    case 'cardTab': store.set(TABK + el.dataset.kind, el.dataset.v); render(); break;
    case 'progOpen': U.modal = { type: 'progs', target: el.dataset.t }; progLoad(el.dataset.t, true); render(); break;
    case 'progSel': { const p = U.progs[U.modal.target]; el.checked ? p.sel.add(el.dataset.k) : p.sel.delete(el.dataset.k); render(); break; }
    case 'progGo': { const t = el.dataset.t, keys = [...U.progs[t].sel]; U.modal = null; render(); call('progsInstall', { target: t, keys }).then(() => { U.dockMin = false; render(); }).catch(e => toast(e.message || String(e))); break; }
    case 'netTog': store.set(WXK.net, netOn() ? '0' : '1'); render(); break;
    case 'quaySize': store.set(QUAYK, quaySmall() ? '' : 'pasek'); render(); break;
    case 'bkFull': if (el.dataset.v === 'clog') { U.clFull = !U.clFull; render(); break; } U.bkFull = !U.bkFull; keepTask(); render(); break;
    case 'dockSwap': U.dockSel = el.dataset.v; U.dockMin = false; render(); break;
    case 'bkRow': U.bkRow = U.bkRow || {}; U.bkRow[el.dataset.id] = !U.bkRow[el.dataset.id]; render(); break;
    case 'bkVer': U.bkRmBusy = true; render();
      rawCall('backupVerify', { id: +el.dataset.id, key: el.dataset.v, kind: el.dataset.kind || '' }).then(r => { if (r && r.upid) bkLogOpen(r.upid, 'Weryfikacja', true); })
        .catch(e => toast(e.message || String(e))).finally(() => { U.bkRmBusy = false; render(); }); break;
    case 'bkSeen': rawCall('backupSeen', { key: el.dataset.k }).catch(e => toast(e.message || String(e))); break;
    case 'rsOpen': rsOpen(el.dataset); break;
    case 'rsHow': U.modal.how = el.dataset.v; render(); break;
    case 'rsBk': U.modal.backup = el.checked; render(); break;
    case 'rsGo': rsGo(); break;
    case 'netLink': { const g = U.guest; g.link = true; render(); rawCall('netLink', { id: +g.id, from: +el.dataset.v }).then(() => { toast('Karta podłączona ✓', true); guestLoad(['info', 'nets'], true); }).catch(e => toast(e.message || String(e))).finally(() => { g.link = false; render(); }); break; }
    case 'bkRm': U.modal = { type: 'bkrm', id: +el.dataset.id, name: el.dataset.name, volid: el.dataset.v, t: +el.dataset.t, size: +el.dataset.s }; render(); break;
    case 'bkPurge': U.modal = { type: 'bkpurge', id: +el.dataset.id, confirm: '' }; render(); break;
    case 'bkPurgeOk': bkPurgeGo(); break;
    case 'bkProt': { const id = +el.dataset.id, v = el.dataset.v, on = !!el.dataset.on; U.bkRmBusy = true; render();
      rawCall('backupProtect', { id, key: v, start: on }).then(() => { toast(on ? 'Kopia chroniona ✓' : 'Ochrona zdjęta ✓', true);
        const g = U.guest, c = ((U.bk && U.bk.copies && U.bk.copies.copies) || {})[id], set = l => (l || []).forEach(x => { if (x.volid === v) x.protected = on ? 1 : 0; });
        set(c && c.list); if (g && +g.id === id && g.data) set(g.data.backups); })
        .catch(e => toast(e.message || String(e))).finally(() => { U.bkRmBusy = false; render(); }); break; }
    case 'bkRmOk': { const m = U.modal; U.modal = null; U.bkRmBusy = true; render();
      rawCall('backupRemove', { id: m.id, key: m.volid }).then(() => { toast('Kopia usunięta ✓', true);
        const g = U.guest, c = ((U.bk && U.bk.copies && U.bk.copies.copies) || {})[m.id], keep = x => x.volid !== m.volid; // od razu znika z obu list, pełny odczyt chwilę później
        if (g && +g.id === m.id && g.data) g.data.backups = (g.data.backups || []).filter(keep);
        if (c && c.list) { c.list = c.list.filter(keep); c.count = c.list.length; } })
        .catch(e => toast(e.message || String(e))).finally(() => { U.bkRmBusy = false; render(); setTimeout(() => { if (U.view === 'kopie') bkLoad(true); else if (U.guest && +U.guest.id === m.id) guestLoad(['backups'], true); }, 1500); }); break; }
    case 'bkStop': { const u = tlOf(el.dataset.v); if (u && u.src === 'up') { u.abort(); break; } } U.modal = { type: 'bkstop', k: el.dataset.v, pbs: /^(pbs|va)$/.test((tlOf(el.dataset.v) || {}).src) }; render(); break;
    case 'bkStopOk': { const l = tlOf(U.modal.k), pbs = U.modal.pbs; U.modal = null; if (l && (l.j || !l.done)) { l.stop = true; render(); rawCall(l.src === 'va' ? 'verifyAllStop' : pbs ? 'pbsStop' : 'backupStop', { upid: l.upid }).then(() => toast(pbs ? 'Zadanie przerwane' : 'Kopia przerwana', true)).catch(e => { l.stop = false; toast(e.message || String(e)); render(); }); } else render(); break; }
    case 'bkNames': { const b = U.bk; b.names = true; render(); rawCall('backupNames', {}).then(() => toast('Następne kopie będą miały nazwę maszyny ✓', true)).catch(e => toast(e.message || String(e))).finally(() => { b.names = false; bkLoad(true); render(); }); break; }
    case 'bkNew': bkOpen(''); break;
    case 'bkDel': U.modal = { type: 'bkdel' }; render(); break;
    case 'bkDelOk': { const e = U.bkEd; U.modal = null; if (!e) break; e.busy = true; render(); rawCall('backupDelete', { key: e.id }).then(() => { U.bkEd = null; toast('Zadanie usunięte ✓', true); bkLoad(true); }).catch(x => { e.busy = false; e.err = x.message || String(x); render(); }); break; }
    case 'pbsLog': bkLogOpen(el.dataset.upid, el.dataset.t, true); break;
    case 'pbsReload': U.modal = { type: 'pbsreload' }; render(); break;
    case 'pbsReloadOk': { const b = U.pbs = U.pbs || {}; U.modal = null; b.busy = true; render();
      rawCall('pbsReload', {}).then(() => toast('Usługa kopii przeładowana ✓', true)).catch(e => toast(e.message || String(e))).finally(() => { b.busy = false; pbsLoad(true); }); break; }
    case 'pbsEd': pbsEdOpen(el.dataset.kind, el.dataset.k); break;
    case 'pbsEdOn': U.pbsEd.f.on = el.checked; render(); break;
    case 'winOpen': winOpen(); break;
    case 'winClose': U.winEd = null; render(); break;
    case 'winOn': U.winEd.f.on = el.checked; render(); break;
    case 'winM': { const f = U.winEd.f, k = el.dataset.k; f.keys = f.keys.includes(k) ? f.keys.filter(x => x !== k) : f.keys.concat(k); render(); break; }
    case 'winGone': { const f = U.winEd.f, ok = machines().map(m => m.key); f.keys = f.keys.filter(k => ok.includes(k)); render(); break; }
    case 'winSave': { const e = U.winEd; e.busy = true; e.err = ''; render(); call('winSave', { win: winArg(e.f) }).then(() => { toast(e.f.on ? 'Okno serwisowe zapisane ✓' : 'Okno serwisowe wyłączone ✓', true); if (U.winEd === e) U.winEd = null; }).catch(x => { e.err = x.message || String(x); }).finally(() => { e.busy = false; render(); }); break; }
    case 'winRun': { const e = U.winEd; e.err = ''; call('winRun').then(() => { if (U.winEd === e) U.winEd = null; U.openJob = true; U.dockMin = false; render(); }).catch(x => { e.err = x.message || String(x); render(); }); break; }
    case 'pbsEdClose': U.pbsEd = null; render(); break;
    case 'pbsEdSave': { const e = U.pbsEd; e.busy = true; e.err = ''; render();
      rawCall('pbsSchedule', { kind: e.kind, key: e.key, data: pbsEdSch(e) }).then(() => { U.pbsEd = null; toast('Harmonogram zapisany ✓', true); pbsLoad(true); }).catch(x => { e.err = x.message || String(x); }).finally(() => { e.busy = false; render(); }); break; }
    case 'pbsRun': { const b = U.pbs = U.pbs || {}, t = el.dataset.t; if (b.busy) break; b.busy = true; render();
      rawCall('pbsRun', { kind: el.dataset.kind, key: el.dataset.k }).then(r => { toast('Zadanie uruchomione ✓', true); if (r && r.upid) bkLogOpen(r.upid, t, true); })
        .catch(e => toast(e.message || String(e))).finally(() => { b.busy = false; pbsLoad(true); }); break; }
    case 'bkLog': if (/:vzdump:/.test(el.dataset.upid)) bkLive(el.dataset.upid, esc(el.dataset.t || '')); else bkLogOpen(el.dataset.upid, el.dataset.t); break;
    case 'bkEdit': bkOpen(el.dataset.k); break;
    case 'bkAdd': { const id = +el.dataset.id, js = U.bk.plan.jobs, j = js.find(x => +x.enabled && bkSel(x) === 'pick') || js.find(x => bkSel(x) !== 'pool') || js[0]; if (j) bkOpen(j.id, id); break; }
    case 'bkClose': U.bkEd = null; render(); break;
    case 'bkReset': U.bkEd.f = JSON.parse(JSON.stringify(U.bkEd.orig)); U.bkEd.err = ''; render(); break;
    case 'bkSeg': { const f = edNow().f; if (el.dataset.k === 'mode') { f.p.mode = el.dataset.v; if (f.p.mode === 'raw') f.p.raw = schedBuild(Object.assign({}, f.p, { mode: edNow().lastMode || 'daily' })); else edNow().lastMode = f.p.mode; } else { if (f.sel !== el.dataset.v && (f.sel === 'except' || el.dataset.v === 'except')) f.ids = []; f.sel = el.dataset.v; } render(); break; }
    case 'bkWeek': { const p = edNow().f.p, i = +el.dataset.v; p.weeks = p.weeks.includes(i) ? p.weeks.filter(x => x !== i) : p.weeks.concat(i).sort(); render(); break; }
    case 'bkDay': { const d = edNow().f.p.days, i = +el.dataset.v; edNow().f.p.days = d.includes(i) ? d.filter(x => x !== i) : d.concat(i).sort(); render(); break; }
    case 'bkM': { const f = U.bkEd.f, i = +el.dataset.id; f.ids = f.ids.includes(i) ? f.ids.filter(x => x !== i) : f.ids.concat(i); render(); break; }
    case 'bkOn': U.bkEd.f.on = el.checked; render(); break;
    case 'bkSave': { const d = bkDiff(); if (d.lines.length && !d.bad) { U.modal = { type: 'bksave', lines: d.lines, isNew: !U.bkEd.id }; render(); } break; }
    case 'bkSaveOk': bkSaveNow(); break;
    case 'bkToggle': bkQuick('backupSave', { job: { id: el.dataset.k, enabled: el.checked } }, el.checked ? 'Zadanie włączone ✓' : 'Zadanie wyłączone ✓'); break;
    case 'bkRun': bkQuick('backupRun', { key: el.dataset.k }, 'Kopia uruchomiona ✓').then(r => { const j = U.bk.plan.jobs.find(x => x.id === el.dataset.k); if (r && r.upid) bkLive(r.upid, j ? (j.comment ? esc(j.comment) : schedHTML(j.schedule)) : ''); }); break;
    case 'bkOne': bkQuick('guestAction', { kind: el.dataset.kind, id: +el.dataset.id, act: 'backup', snap: '', start: false }, 'Kopia uruchomiona ✓').then(r => { if (r && r.upid) bkLive(r.upid, `<span data-nt>${esc(el.dataset.name || el.dataset.id)}</span>`); }); break;
    case 'acNew': U.acEd = {}; render(); break;
    case 'acPass': U.acEd = { user: el.dataset.v }; render(); break;
    case 'acCancel': U.acEd = null; render(); break;
    case 'acSave': acSave(); break;
    case 'acTotp': acDo('viewerTotpOff', el.dataset.v, 'Kod wyłączony ✓'); break;
    case 'acDel': U.modal = { type: 'acdel', user: el.dataset.v }; render(); break;
    case 'acDelOk': { const u = U.modal.user; U.modal = null; U.acEd = null; acDo('viewerDelete', u, 'Konto usunięte ✓'); break; }
    case 'revoke': act('revoke', { id: el.dataset.v }).then(() => { U.sessLoaded = false; render(); }); break;
    case 'tbl': store.set('baldur-tabela', el.dataset.v === '1' ? '' : '0'); render(); break;
    case 'toolPick': U.tool = el.dataset.v; U.toolPlan = null; U.toolSel = null; render(); break;
    case 'toolM': { const s = toolSel(); s.has(el.dataset.k) ? s.delete(el.dataset.k) : s.add(el.dataset.k); U.toolPlan = null; render(); break; }
    case 'toolAll': U.toolSel = el.dataset.v === '1' ? null : new Set(); U.toolPlan = null; render(); break;
    case 'toolPlan': {
      // na sucho po jednej maszynie (4 naraz): wiersze wypełniają się na bieżąco, widać, która jest sprawdzana
      const keys = [...toolSel()], tool = U.tool, ms = machines();
      const items = ms.filter(m => keys.includes(m.key)).map(m => ({ key: m.key, kind: m.kind, id: m.id, name: m.name, pending: true, packages: [], warn: [], errors: [] }));
      const p = U.toolPlan = { tool, items, loading: true, done: 0 };
      render();
      let i = 0;
      const next = () => {
        if (U.toolPlan !== p || i >= items.length) return;
        const idx = i++, it = items[idx];
        it.run = true; render();
        call('planTool', { tool, keys: [it.key] }).then(r => { items[idx] = r && r[0] ? r[0] : Object.assign(it, { pending: false, run: false, failed: true, errors: ['brak odpowiedzi'] }); })
          .catch(e => { items[idx] = Object.assign(it, { pending: false, run: false, failed: true, errors: [e.message || String(e)] }); })
          .finally(() => { if (U.toolPlan !== p) return; p.done++; if (p.done === items.length) p.loading = false; render(); next(); });
      };
      for (let k = 0; k < 4; k++) next();
      if (!items.length) { p.loading = false; render(); }
      break;
    }
    case 'toolRun': {
      const tool = U.toolPlan.tool, keys = U.toolPlan.items.filter(m => toolNeeds(m, tool)).map(m => m.key), skip = {};
      // zaznaczone, ale bez pracy do wykonania: idą do kolejki jako pominięte, z powodem
      for (const m of U.toolPlan.items) if (!toolNeeds(m, tool)) skip[m.key] = m.failed ? 'błąd przy sprawdzeniu: ' + (m.errors[0] || '?') : m.skipped ? m.skipped : (m.note || (tool === 'clean' ? 'pusto' : tool === 'trim' ? 'nic do odzyskania' : 'nic do zrobienia')).replace(/\s*✓\s*/g, ' ').trim();
      act('tool', { tool, keys, skip }).then(() => { U.toolPlan = null; render(); });
      break;
    }
    case 'monSort': { const c = monSortGet(), v = el.dataset.v, d = c.k === v ? -c.d : MONSORT[v]; store.set('baldur-mon-kolejnosc', v + (d > 0 ? '+' : '-')); render(); break; }
    case 'openGuest': U.guest = { kind: el.dataset.kind, id: el.dataset.id, name: el.dataset.name, t: el.dataset.t || '', range: (U.guest && U.guest.range) || 'hour' }; U.view = 'maszyna'; U.snapName = ''; U.chBig = ''; render(); document.querySelector('.main') && (document.querySelector('.main').scrollTop = 0); break;
    case 'wanRange': U.wan.r = el.dataset.v; wanLoad(true); render(); break;
    case 'storOpen': U.guest.stor = U.guest.stor === el.dataset.v ? '' : el.dataset.v; render(); break;
    case 'grange': U.guest.range = el.dataset.v; U.guest.err = ''; guestLoad(['rrd']); render(); break;
    case 'gact': {
      const g = U.guest, a = el.dataset.a;
      if (a === 'start' || a === 'backup') { doGuestAct(g, a); break; }
      if (a === 'snapshot') { const n = (document.querySelector('[data-act=snapName]') || {}).value || ''; doGuestAct(g, a, n.trim()); U.snapName = ''; break; }
      U.modal = { type: 'gact', g, act: a, snap: el.dataset.s || '', start: true }; render(); break;
    }
    case 'upUndo': U.modal = { type: 'gact', g: { kind: 'lxc', id: +el.dataset.id, name: el.dataset.name }, act: 'rollback', snap: el.dataset.s, start: true }; render(); break;
    case 'dockCtl': { const d = el.dataset; if (d.v === 'start') dockCtl(d.t, d.n, 'start'); else { U.modal = { type: 'dockctl', t: d.t, name: d.n, act: d.v, ct: (((U.apps || {})[d.t] || {}).info || { cts: [] }).cts.find(c => c.name === d.n) }; render(); } break; }
    case 'outCopy': case 'logCopy': clipWrite(((a === 'logCopy' ? U.logCopy : U.copyLines) || []).join('\n')).then(() => toast('Skopiowane ✓', true)).catch(() => toast('Zaznacz i skopiuj ręcznie')); break;
    case 'clogOpen': clogOpen(el.dataset.t, el.dataset.n); break;
    case 'clogAgain': clogOpen(U.cl.t, U.cl.name, U.cl.tail); break;
    case 'clogTail': store.set('baldur-clog-ile', el.dataset.v); clogOpen(U.cl.t, U.cl.name, +el.dataset.v); break;
    case 'clogDown': U.cl.follow = true; render(); break;
    case 'clogTime': store.set('baldur-clog-czas', store.get('baldur-clog-czas') ? '' : '1'); render(); break;
    case 'clogCopy': clipWrite(clogAll(U.cl)).then(() => toast('Skopiowane ✓', true)).catch(() => toast('Zaznacz i skopiuj ręcznie')); break;
    case 'clogSave': { const a = document.createElement('a'), d = new Date(), z = n => String(n).padStart(2, '0'); a.href = URL.createObjectURL(new Blob([clogAll(U.cl) + '\n'], { type: 'text/plain' })); a.download = `${U.cl.name}-${d.getFullYear()}${z(d.getMonth() + 1)}${z(d.getDate())}-${z(d.getHours())}${z(d.getMinutes())}.log`; document.body.append(a); a.click(); a.remove(); setTimeout(() => URL.revokeObjectURL(a.href), 5000); break; }
    case 'ctRmOpen': ctRmOpen(); break;
    case 'hostNm': { const t = U.guest.t, n = hostName(t), r = hostReal(t); U.modal = { type: 'hostnm', t, name: n, real: r }; render(); setTimeout(() => { const i = document.getElementById('hn-n'); if (i) { i.focus(); i.select(); } }, 0); break; }
    case 'hostNmOk': { const m = U.modal; if (!m || m.busy) break; const n = m.name.trim(); m.busy = true; rawCall('setHostName', { target: m.t, name: n === m.real ? '' : n }).then(() => { if (U.modal === m) U.modal = null; render(); }).catch(e => { m.busy = false; m.err = e.message || String(e); render(); }); break; }
    case 'ctRmBk': U.modal.backup = el.checked; render(); break;
    case 'ctRmGo': ctRmGo(); break;
    case 'dockCtlOk': { const m = U.modal; U.modal = null; m.stack ? stackCtl(m.t, m.name, m.act) : dockCtl(m.t, m.name, m.act); break; }
    case 'dkF': dkS().f = el.dataset.v; render(); break;
    case 'dkRow': { const s = dkS(); if (isPhone() && e.target.closest('a,.btn') === null) { s.open = s.open === el.dataset.k ? '' : el.dataset.k; render(); } break; }
    case 'dkAll': dkAllOpen(); break;
    case 'dkAllSel': { const m = U.modal, k = el.dataset.k, s = m.sel[k] = m.sel[k] || new Set(); el.checked ? s.add(el.dataset.v) : s.delete(el.dataset.v); render(); break; }
    case 'dkAllGo': { const m = U.modal; U.modal = null; render(); rawCall('dockUp', { sel: Object.fromEntries(Object.entries(m.sel).filter(x => x[1].size).map(([k, s]) => [k, [...s]])), start: m.safe }).catch(e => toast(e.message || String(e))); break; }
    case 'stackCtl': { const d = el.dataset; if (d.v === 'start') stackCtl(d.t, d.n, 'start'); else { U.modal = { type: 'dockctl', stack: true, t: d.t, name: d.n, act: d.v, dir: d.dir }; render(); } break; }
    case 'stOpen': stOpen(el.dataset.t, el.dataset.n, el.dataset.m, el.dataset.k, el.dataset.v); break;
    case 'stTab': U.st.tab = el.dataset.v; render(); break;
    case 'stShow': U.st.show = !U.st.show; render(); break;
    case 'stEnv': U.st.hasEnv = true; U.st.show = true; render(); break;
    case 'stCheck': stCheck(false); break;
    case 'stDiff': stCheck(true); break;
    case 'stDc': stCompose(); break;
    case 'stBack': U.st.step = 'edit'; render(); break;
    case 'stSafe': U.st.safe = el.checked; render(); break;
    case 'stRm': U.st.rm = el.checked; render(); break;
    case 'stGo': stApply(); break;
    case 'stFix': stFix(); break;
    case 'stNm': U.modal = { type: 'stnm', name: U.st.proj }; render(); setTimeout(() => { const i = document.getElementById('sn-n'); if (i) { i.focus(); i.select(); } }, 0); break;
    case 'stNmOk': stRename(U.modal.name.trim()); break;
    case 'stVer': U.modal = { type: 'stver', id: el.dataset.v, kept: el.dataset.kept === '1' }; render(); break;
    case 'stVerOk': stRestore(U.modal.id); break;
    case 'stUndo': stRestore(''); break;
    case 'stLeave': { const go = U.modal.go; U.modal = null; U.st = null; go(); break; }
    case 'offStart': doGuestAct({ kind: el.dataset.kind, id: el.dataset.id, name: el.dataset.name }, 'start'); break;
    case 'gstart': U.modal.start = el.checked; break;
    case 'gdo': { const m = U.modal; U.modal = null; render(); doGuestAct(m.g, m.act, m.snap, m.start); break; }
    case 'apiHelp': U.apiHelp = !U.apiHelp; render(); break;
    case 'testAPI': U.apiTesting = true; U.apiTest = null; render(); call('testAPI', { cfg: F() }).then(r => { U.apiTest = r; }).catch(e => { U.apiTest = { err: e.message || String(e) }; }).finally(() => { U.apiTesting = false; render(); }); break;
    case 'trustCert': F().PvePin = el.dataset.v; U.apiTest = null; render(); document.querySelector('[data-act=testAPI]') && document.querySelector('[data-act=testAPI]').click(); break;
    case 'formSet': F()[el.dataset.k] = el.dataset.v; render(); break;
    case 'haHelp': U.haHelp = !U.haHelp; render(); break;
    case 'svcCheck': act('checkServices').catch(() => {}); break;
    case 'relCheck': U.relBusy = true; U.rel = null; render(); rawCall('latestRelease').then(r => { U.rel = r; }).catch(e => { U.rel = { err: e.message || String(e) }; }).finally(() => { U.relBusy = false; render(); }); break;
    case 'relGet': relGet(); break;
    case 'relPage': openRepo('/releases/latest'); break;
    case 'testNotify': U.testing = true; render(); act('testNotify', { cfg: F() }, 'Powiadomienie wysłane ✓').finally(() => { U.testing = false; render(); }); break;
    case 'abToggle': U.abMini = !U.abMini; U.abKeep = !U.abMini; render(); break;
    case 'chgOpen': chgToggle(el.dataset.v); break;
    case 'chgAll': { const a = U.chgAll = U.chgAll || {}; a[el.dataset.k] = !a[el.dataset.k]; render(); break; }
    case 'pickFile': document.getElementById('upfile').click(); break;
    case 'discardUpdate': U.modal = null; call('discardUpdate').catch(() => {}); render(); break;
    case 'applyUpdate': { const m = U.modal; act('applyUpdate').then(() => { U.modal = { type: 'update', phase: 'apply', info: m.info, at: Date.now() }; render(); }); break; }
  }
});
document.addEventListener('change', e => { if (e.target.id === 'upfile') { uploadFile(e.target.files[0]); e.target.value = ''; } });
document.addEventListener('input', e => {
  const el = e.target, a = el.dataset && el.dataset.act;
  if (a === 'pkgQ') { U.pkgQ = el.value; render(); }
  if (a === 'dkQ') { dkS().q = el.value; render(); }
  if (a === 'syQ') { const s = syS(); s.q = el.value; s.open = 0; clearTimeout(s.tq); s.tq = setTimeout(() => { syLoad(); render(); }, 300); }
  if (a === 'syHost') { const s = syS(); s.host = el.value; s.open = 0; syLoad(); render(); }
  if (a === 'syPort') { U.modal.port = el.value; render(); }
  if (a === 'syDays') U.modal.days = el.value;
  if (a === 'stProj' && U.st) { U.st.proj = el.value.trim(); U.st.plan = null; render(); }
  if (a === 'stText' && U.st) { const s = U.st, d = stDirty(); s[s.tab === 'e' ? 'env' : 'text'] = el.value; if (s.plan || s.err || stDirty() !== d) { s.plan = null; s.err = ''; render(); } }
  if (a === 'snapName') U.snapName = el.value;
  if (a === 'tagName' && U.modal) { U.modal.name = el.value.trim(); render(); }
  if (a === 'tagColIn' && U.modal) { U.modal.bg = el.value.slice(1).toLowerCase(); render(); }
  if (a === 'putf' && U.modal) { U.modal[el.dataset.k] = el.value; if (el.dataset.k === 'dir' && U.modal.dup) { U.modal.dup = null; render(); } }
  if (a === 'winf' && U.winEd) { U.winEd.f[el.dataset.k] = el.value; render(); }
  if (a === 'bkf' && edNow()) { const f = edNow().f, k = el.dataset.k; if (k === 'time' || k === 'raw') f.p[k] = el.value; else if (k === 'dom') { f.p.domTxt = el.value; f.p.doms = [...new Set((el.value.match(/\d+/g) || []).map(Number).filter(n => n >= 1 && n <= 31))].sort((x, y) => x - y); } else if (k.startsWith('keep-')) f.prune[k] = el.value.replace(/\D/g, '').slice(0, 4); else f[k] = el.value; edNow().err = ''; render(); }
  if (a === 'form') { F()[el.dataset.k] = el.value; render(); }
  if (a === 'spPick') { U.spT = el.value; U.spH = null; render(); }
  if (a === 'palSel') setPal(el.dataset.kind, el.value);
  if (a === 'nof' && U.no && U.no.f) { U.no.f[el.dataset.k] = el.value; U.no.err = ''; render(); }
  if (a === 'ctf' && U.ct && U.ct.f) { const k = el.dataset.k, num = ['cores', 'memory', 'swap', 'diskGB'].includes(k); U.ct.f[k] = num ? (parseInt(el.value, 10) || 0) : el.value; U.ct.err = ''; render(); }
  if (a === 'repLog') { U.modal.log = el.checked; repLoad(); }
  if (a === 'wxTog') { store.set(el.dataset.k, el.checked ? '1' : '0'); render(); }
  if (a === 'ncf' && U.nc && U.nc.f) { U.nc.f[el.dataset.k] = el.value; if (el.dataset.k === 'ip') U.nc.ipState = null; if (['bridge', 'vlan', 'bridge2', 'vlan2'].includes(el.dataset.k)) ncNet(); render(); if (['ip', 'bridge', 'vlan', 'bridge2', 'vlan2'].includes(el.dataset.k)) ncAuto(); }
  if (a === 'pw') { U.pw[el.dataset.k] = el.value; const b = document.querySelector('[data-act=changePw]'); if (b) b.disabled = !(U.pw.old && U.pw.nw.length >= 8 && U.pw.nw === U.pw.nw2); }
  if (a === 'mval' && U.modal) {
    U.modal[el.dataset.k] = el.value;
    if (U.modal.type === 'restore' || U.modal.type === 'ctrm') render();
    const b = document.querySelector('[data-act=doReboot],[data-act=doKey],[data-act=doPrep]');
    if (b) {
      if (U.modal.type === 'gact') {
        const m = U.modal, need = m.act === 'stop' ? m.g.name : m.snap;
        const b2 = document.querySelector('[data-act=gdo]'); if (b2) b2.disabled = (m.typed || '').trim() !== need;
      } else if (U.modal.type === 'reboot') {
        const x = U.modal.m; const want = (x.hostname || x.name).toLowerCase();
        b.disabled = x.kind === 'PVE' && (U.modal.confirm || '').trim().toLowerCase() !== want;
      } else b.disabled = !U.modal.password;
    }
  }
});
// przewinięcie w górę wyłącza „przewijaj na bieżąco”, przewinięcie na dół – włącza
// przy szybkim logu odświeżenie zjadałoby początek ruchu, więc kółko w górę wstrzymuje od razu, a przytrzymany pasek albo palec blokuje zjazd na dół
const inLog = e => e.target.closest && e.target.closest('.term.follow');
document.addEventListener('wheel', e => { const t = inLog(e); if (t && e.deltaY < 0 && U.follow && t.scrollTop > 0) { U.follow = false; render(); } }, { capture: true, passive: true });
for (const ev of ['mousedown', 'touchstart']) document.addEventListener(ev, e => { if (inLog(e)) U.logHold = true; }, { capture: true, passive: true });
for (const ev of ['mouseup', 'touchend', 'touchcancel', 'blur']) window.addEventListener(ev, () => { U.logHold = false; }, true);
document.addEventListener('scroll', e => {
  const t = e.target;
  if (!t.classList || !t.classList.contains('follow')) return;
  const top = t.scrollTop, was = t._top || 0, left = t.scrollHeight - top - t.clientHeight;
  t._top = top;
  // liczy się tylko ruch użytkownika: przewinięcie przez Baldura ma top === was, a nowe linie dochodzą bez ruchu w górę
  if (top < was && left > 2 && U.follow) { U.follow = false; render(); } else if (top > was && left < 30 && !U.follow) { U.follow = true; render(); }
}, true);
document.addEventListener('keydown', e => {
  if (e.key === 'Escape') { if (!U.modal && !ctDirty() && !noDirty()) U.ct = U.no = null; // niezapisanych zmian Esc nie wyrzuca
    if (!U.modal) U.spWin = null;
    if (U.modal && U.modal.phase !== 'apply' && U.modal.phase !== 'upload') { if (U.modal.type === 'update') call('discardUpdate').catch(() => {}); U.modal = null; } U.more = false; render(); }
  if (e.key === 'Tab' && !e.shiftKey && e.target && e.target.dataset && e.target.dataset.act === 'stText' && !e.target.readOnly) { e.preventDefault(); e.target.setRangeText('  ', e.target.selectionStart, e.target.selectionEnd, 'end'); e.target.dispatchEvent(new Event('input', { bubbles: true })); }
  if (e.key === 'F5' && !isWeb()) { e.preventDefault(); act('refresh'); }
  // wiersze i kafle klikalne myszą działają też z klawiatury (Enter / spacja)
  if ((e.key === 'Enter' || e.key === ' ') && e.target && e.target.matches && e.target.matches('[data-act][tabindex]:not(button):not(input):not(select)')) { e.preventDefault(); e.target.click(); }
  if (e.key === 'Enter' && e.target && /^key-(name|pass|code)$/.test(e.target.id)) keyGo();
  if (e.key === 'Enter' && e.target && e.target.id === 'sn-n') document.querySelector('[data-act=stNmOk]').click();
  if (e.key === 'Enter' && e.target && e.target.id === 'hn-n') document.querySelector('[data-act=hostNmOk]').click();
  if (e.key === 'Enter' && e.target && (e.target.id === 'elevpw' || e.target.id === 'elevcode')) elevate();
});
// wartości pod kursorem na wykresach
const tip = (() => {
  const box = document.createElement('div'); box.className = 'ctip'; box.hidden = true;
  const line = document.createElement('div'); line.className = 'cline'; line.hidden = true;
  document.body.append(box, line);
  return { box, line };
})();
function chartHover(svg, clientX) {
  const c = (U.chartReg || [])[+svg.dataset.ci];
  if (!c) return;
  const r = svg.getBoundingClientRect(), k = r.width / c.W;
  const xv = (clientX - r.left) / k;
  if (xv < c.L - 4 || xv > c.W - c.R + 4) { chartHide(); return; }
  const t = c.t0 + (Math.min(Math.max(xv, c.L), c.W - c.R) - c.L) / (c.W - c.L - c.R) * (c.t1 - c.t0);
  // najbliższy punkt pierwszej serii wyznacza czas; pozostałe – ich punkt najbliżej tego czasu
  const near = vals => vals.reduce((best, p) => p[1] != null && !isNaN(p[1]) && (!best || Math.abs(p[0] - t) < Math.abs(best[0] - t)) ? p : best, null);
  const p0 = near(c.series[0].vals);
  if (!p0) { chartHide(); return; }
  const rows = c.series.map(s => { const p = near(s.vals); return `<div><i class="${s.cls}"></i>${esc(s.name)}<b>${p ? esc(c.fmt(p[1])) : '–'}</b></div>`; }).join('');
  const d = new Date(p0[0] * 1000);
  const when = c.range === 'hour' || c.range === 'day' ? d.toLocaleTimeString('pl-PL', { hour: '2-digit', minute: '2-digit' }) + (c.range === 'day' ? ', ' + d.toLocaleDateString('pl-PL', { day: 'numeric', month: 'numeric' }) : '')
    : d.toLocaleString('pl-PL', { day: 'numeric', month: 'numeric', hour: '2-digit', minute: '2-digit' });
  tip.box.innerHTML = `<div class="when">${when}</div>${rows}`; trDom(tip.box);
  const x = r.left + (c.L + (p0[0] - c.t0) / Math.max(1, c.t1 - c.t0) * (c.W - c.L - c.R)) * k;
  tip.line.style.cssText = `left:${x}px;top:${r.top}px;height:${r.height * (148 / 170)}px`;
  tip.line.hidden = false; tip.box.hidden = false; tip.svg = svg; tip.top = r.top;
  const bw = tip.box.offsetWidth, bh = tip.box.offsetHeight;
  let bx = x + 12; if (bx + bw > window.innerWidth - 8) bx = x - 12 - bw;
  tip.box.style.left = Math.max(8, bx) + 'px';
  tip.box.style.top = Math.max(8, r.top + 6) + 'px';
}
function chartHide() { tip.box.hidden = true; tip.line.hidden = true; }
document.addEventListener('mousemove', e => { const s = e.target.closest && e.target.closest('svg.chart[data-ci]'); s ? chartHover(s, e.clientX) : (tip.box.hidden || chartHide()); });
document.addEventListener('touchstart', e => { const s = e.target.closest && e.target.closest('svg.chart[data-ci]'); if (s) chartHover(s, e.touches[0].clientX); else chartHide(); }, { passive: true });
document.addEventListener('touchmove', e => { const s = e.target.closest && e.target.closest('svg.chart[data-ci]'); if (s) chartHover(s, e.touches[0].clientX); }, { passive: true });
document.addEventListener('scroll', chartHide, true);

// wysokość widocznej części okna: na iPadzie 100vh liczy też miejsce pod paskiem przeglądarki, a Brave potrafi przewinąć całą stronę
let fitW = 0;
function fitH() {
  if (innerWidth !== fitW) { fitW = innerWidth; if (S) render(); } // obrót tabletu
  const v = window.visualViewport, a = document.activeElement, kb = a && /^(INPUT|TEXTAREA|SELECT)$/.test(a.tagName);
  if (!v || !kb) document.documentElement.style.setProperty('--fh', Math.round(v && v.scale === 1 ? Math.min(innerHeight, v.height) : innerHeight) + 'px');
  if (!kb && !isPhone() && (window.scrollY || document.documentElement.scrollTop)) window.scrollTo(0, 0);
}
fitH(); window.addEventListener('resize', fitH); window.addEventListener('orientationchange', () => setTimeout(fitH, 300)); document.addEventListener('focusout', () => setTimeout(fitH, 250));
if (window.visualViewport) { visualViewport.addEventListener('resize', fitH); visualViewport.addEventListener('scroll', fitH); }

// upuszczanie paczki z nową wersją
let dragN = 0;
const hasFiles = e => e.dataTransfer && [...(e.dataTransfer.types || [])].includes('Files');
document.addEventListener('keydown', e => { if (e.key === 'Tab') document.documentElement.dataset.kbd = '1'; }, true);
document.addEventListener('pointerdown', () => { delete document.documentElement.dataset.kbd; }, true);
document.addEventListener('dragenter', e => { if (!hasFiles(e) || isView()) return; e.preventDefault(); dragN++; dropBar(e); });
document.addEventListener('dragover', e => { if (!hasFiles(e)) return; e.preventDefault(); if (isView()) { e.dataTransfer.dropEffect = 'none'; return; } const d = putTargetOf(e.target); e.dataTransfer.dropEffect = d && !d.vm && !d.off || isWeb() && S.self && S.self.can ? 'copy' : 'none'; dropBar(e); });
document.addEventListener('dragleave', e => { if (!hasFiles(e)) return; dragN = Math.max(0, dragN - 1); if (!dragN) dropEnd(); });
document.addEventListener('drop', e => {
  if (!hasFiles(e)) return; e.preventDefault(); dragN = 0; dropEnd(); if (isView()) return;
  const it = [...(e.dataTransfer.items || [])].map(x => x.webkitGetAsEntry && x.webkitGetAsEntry()), files = [...e.dataTransfer.files].filter((f, i) => !(it[i] && it[i].isDirectory));
  if (files.length === 1 && BALPKG.test(files[0].name) && isWeb() && S.self && S.self.can) return uploadFile(files[0]);
  if (!files.length) return toast('Folder najpierw spakuj, np. do pliku zip.');
  const d = putTargetOf(e.target);
  if (!d) return toast('Upuść plik na maszynę, na którą ma trafić.');
  putOpen(d, files);
});
window.addEventListener('beforeunload', e => { if (putRun()) e.preventDefault(); });
if (window.matchMedia) { matchMedia('(max-width: 720px)').addEventListener('change', () => render()); matchMedia('(prefers-color-scheme: light)').addEventListener('change', () => { applyTheme(); applyPal(); render(); }); }

setInterval(() => {
  if (S && S.job && S.job.running) render();
  if (U.view === 'monitoring' || U.view === 'maszyna' || (U.view === 'pulpit' && S && S.cfg.Layout === 'nabrzeze')) monPoll(false);
  if ((U.view === 'siec' || U.spWin) && S && S.speed && S.speed.running && S.speed.running === U.spT && !U.spLoading) spLoad(); // pomiar na żywo
  if (U.view === 'kopie' && U.bk && U.bk.plan && !U.bkEd && document.visibilityState !== 'hidden' && Date.now() - (U.bk.at || 0) > (bkRunning() ? 5000 : 120000)) bkLoad(true); // trwająca kopia: stan co 5 s
  guestTick();
  if (U.view === 'dysk' && U.disk && U.disk.d && U.disk.d.running && Date.now() - (U.disk.at || 0) > 2500) { U.disk.at = Date.now(); diskLoad(); }
  if (U.modal && U.modal.type === 'update' && U.modal.phase === 'apply' && !U.modal.slow && Date.now() - U.modal.at > 60000) { U.modal.slow = true; render(); }
}, 1000);

// ---------------------------------------------------------------- konsola: terminal (xterm.js) i mapa dysku
var TM = { lib: null, s: {}, act: '' };
applyPal(); // s[id] = { id, title, target, term, fit, el, from, alive, q, cols, rows }
async function xtermLoad() {
  if (TM.lib) { await monoReady(); return TM.lib; }
  const r = await call('xterm');
  const st = document.createElement('style'); st.textContent = r.css; document.head.appendChild(st);
  const sc = document.createElement('script'); sc.textContent = r.js; document.head.appendChild(sc);
  if (!window.Terminal) throw new Error('nie udało się wczytać terminala');
  // xterm mierzy znaki przy otwarciu – czcionka z symbolami musi być już wczytana
  try { await document.fonts.load("13px 'Symbols Nerd Font Mono'", '\ue0b0'); } catch (_) {}
  await monoReady();
  TM.lib = { Terminal: window.Terminal, Fit: window.FitAddon && window.FitAddon.FitAddon };
  return TM.lib;
}
function termHost() {
  let h = document.getElementById('termhost');
  if (!h) { h = document.createElement('div'); h.id = 'termhost'; h.hidden = true; document.body.appendChild(h); }
  return h;
}
const b64bytes = s => { const b = atob(s), u = new Uint8Array(b.length); for (let i = 0; i < b.length; i++) u[i] = b.charCodeAt(i); return u; };
async function elevate() {
  const m = U.modal, i = document.getElementById('elevpw');
  if (!m || m.type !== 'elevate' || m.busy) return;
  const pw = i ? i.value : '', ce = document.getElementById('elevcode'), code = ce ? ce.value : '';
  m.busy = true; m.err = ''; render();
  try { await call('elevate', { password: pw, code }); U.modal = null; render(); m.then ? m.then() : termOpen(m.target); }
  catch (e) { m.busy = false; m.err = e.message; render(); const j = document.getElementById('elevpw'); if (j) { j.value = ''; j.focus(); } }
}
function termName(target, title) {
  const x = konsolaTargets().find(x => x.t === target);
  return x ? (x.kind.startsWith('CT') ? x.kind + ' ' : '') + x.name : title;
}
// powrót z terminala, mapy dysku i kreatora kontenera – tam, skąd się przyszło (karta maszyny, Monitoring, Pulpit)
function setBack() { if (!['terminal', 'dysk', 'nowy'].includes(U.view)) U.back = U.view; }
function backView() { const v = U.back || 'monitoring'; return v === 'maszyna' && !U.guest ? 'monitoring' : v; }
const backTo = (attrs, txt) => `<button class="btn sm ico back" ${attrs} title="${esc(txt)}" aria-label="${esc(T('Wstecz') + ': ' + T(txt))}">${I('back', 's')}</button>`;
function backBtn() {
  const v = backView(), txt = v === 'maszyna' ? U.guest.name : v === 'pulpit' ? 'Pulpit' : v === 'pakiety' ? 'Pakiety' : 'Monitoring';
  return backTo(`data-act="view" data-v="${v}"`, txt);
}
async function termOpen(target) {
  if (U.termBusy) return;
  const have = (S.terms || []).find(t => t.target === target);
  if (have && (!TM.s[have.id] || TM.s[have.id].alive)) return termResume(have.id); // już otwarty – wracamy do niego
  setBack();
  U.termBusy = true; render();
  try {
    await xtermLoad();
    let r;
    try { r = await call('termOpen', { target, cols: 120, rows: 32 }); } catch (e) {
      if (e.message !== 'potwierdź hasło') throw e;
      if (!U.tfInfo) { try { U.tfInfo = await call('totpInfo'); } catch (_) {} }
      if (isWeb() && !U.keys) await keyLoad();
      U.modal = { type: 'elevate', target, title: termName(target, '') }; render();
      setTimeout(() => { const i = document.getElementById('elevpw'); if (i) i.focus(); }, 30);
      return;
    }
    termAttach(r.id, termName(target, r.title), target);
    TM.act = r.id; U.view = 'terminal'; render();
  } catch (e) { toast(e.message); } finally { U.termBusy = false; render(); }
}
async function termResume(id) {
  try { await xtermLoad(); } catch (e) { toast(e.message); return; }
  const t = (S.terms || []).find(x => x.id === id);
  if (!TM.s[id]) { if (!t) return; termAttach(id, termName(t.target, t.title), t.target); }
  setBack(); TM.act = id; U.view = 'terminal'; render();
}
function termAttach(id, title, target) {
  const L = TM.lib, el = document.createElement('div');
  el.className = 'xtw'; el.hidden = true; termHost().appendChild(el);
  const term = new L.Terminal({ fontFamily: monoFam() + ", 'Symbols Nerd Font Mono'", fontSize: 13, lineHeight: 1.15, cursorBlink: true, scrollback: 5000, allowProposedApi: false, theme: xtermTheme(palTerm()) });
  const fit = L.Fit ? new L.Fit() : null;
  if (fit) term.loadAddon(fit);
  term.open(el);
  const s = TM.s[id] = { id, title, target, term, fit, el, from: 0, alive: true, q: '', cols: 0, rows: 0 };
  term.onData(d => { if (!s.alive) return; s.q += d; if (!s.qt) s.qt = setTimeout(() => termFlush(s), 8); });
  // zaznaczenie od razu trafia do schowka; prawy przycisk na zaznaczeniu kopiuje je i odznacza, a bez zaznaczenia wkleja (jak Windows Terminal)
  term.onSelectionChange(() => { clearTimeout(s.ct); s.ct = setTimeout(() => { const t = term.getSelection(); if (t) clipWrite(t).catch(() => {}); }, 200); });
  // capture: przed xterm, który przy prawym przycisku sam zaznacza słowo pod kursorem
  el.addEventListener('contextmenu', e => {
    e.preventDefault(); e.stopPropagation();
    const t = term.getSelection();
    if (t) { clearTimeout(s.ct); clipWrite(t).catch(() => {}); term.clearSelection(); term.focus(); return; }
    termPaste(s);
  }, true);
  term.onResize(({ cols, rows }) => { clearTimeout(s.rt); s.rt = setTimeout(() => { if (s.alive) call('termResize', { tid: id, cols, rows }).catch(() => {}); }, 150); });
  termLoop(s);
}
// schowek: nowe API w bezpiecznym kontekście, starsze execCommand poza nim
function clipWrite(t) {
  if (navigator.clipboard && window.isSecureContext) return navigator.clipboard.writeText(t);
  return new Promise((ok, no) => { const a = document.createElement('textarea'); a.value = t; a.style.cssText = 'position:fixed;left:-9999px;top:0'; document.body.appendChild(a); const f = document.activeElement; a.select(); let r = false; try { r = document.execCommand('copy'); } catch (_) {} a.remove(); if (f && f.focus) f.focus(); r ? ok() : no(new Error('copy')); });
}
function termPaste(s) {
  if (!s.alive) return;
  if (!(navigator.clipboard && navigator.clipboard.readText)) { toast('Ta przeglądarka nie pozwala stronie czytać schowka – wklej przez Ctrl+Shift+V'); return; }
  navigator.clipboard.readText().then(t => { if (t) s.term.paste(t); s.term.focus(); }).catch(() => toast('Przeglądarka nie dała dostępu do schowka – wklej przez Ctrl+Shift+V'));
}
// przycisk w nagłówku: zaznaczenie, a gdy nic nie jest zaznaczone – wszystko, co jest w terminalu
function termCopy(s) {
  let t = s.term.getSelection(), all = false;
  if (!t) { s.term.selectAll(); t = s.term.getSelection().replace(/\s+$/, ''); s.term.clearSelection(); all = true; }
  if (!t) return;
  clipWrite(t).then(() => toast(all ? 'Skopiowano cały terminal ✓' : 'Skopiowano zaznaczenie ✓', true)).catch(() => toast('Zaznacz i skopiuj ręcznie'));
  s.term.focus();
}
function termFlush(s) {
  s.qt = 0; const d = s.q; s.q = '';
  if (d) call('termWrite', { tid: s.id, data: d }).catch(e => { s.term.write('\r\n\x1b[31m[' + e.message + ']\x1b[0m\r\n'); });
}
async function termLoop(s) {
  let fails = 0;
  while (s.alive) {
    let r;
    try { r = await call('termRead', { tid: s.id, from: s.from }); fails = 0; } catch (e) {
      if (++fails > 20) { s.alive = false; s.term.write(`\r\n\x1b[2m${T('[brak połączenia z Baldurem]')}\x1b[0m\r\n`); break; }
      await new Promise(f => setTimeout(f, 1500)); continue;
    }
    if (!TM.s[s.id]) return;
    if (r.data) s.term.write(b64bytes(r.data));
    s.from = r.next;
    if (r.end) { s.alive = false; s.term.write('\r\n\x1b[2m[' + (r.why || 'sesja zakończona') + ']\x1b[0m\r\n'); render(); }
  }
}
function termClose(id) {
  const s = TM.s[id];
  if (s) { s.alive = false; call('termClose', { tid: id }).catch(() => {}); s.term.dispose(); s.el.remove(); delete TM.s[id]; }
  else call('termClose', { tid: id }).catch(() => {});
  if (TM.act === id) { TM.act = Object.keys(TM.s)[0] || ''; if (!TM.act) U.view = backView(); }
  render();
}
// po każdym rysowaniu: terminal leży nad miejscem .termslot (xterm nie może być przerysowywany morfem)
function termPlace() {
  const h = document.getElementById('termhost');
  if (!h) return;
  const slot = U.view === 'terminal' && document.querySelector('.termslot');
  const s = TM.s[TM.act];
  if (!slot || !s) { h.hidden = true; TM.shown = ''; return; }
  const r = slot.getBoundingClientRect(), dk = document.querySelector('.jobdock');
  if (dk) r.height = Math.max(120, Math.min(r.height, dk.getBoundingClientRect().top - r.top - 6)); // okienko na dole nie chowa się pod terminalem
  if (h.hidden || TM.shown !== TM.act) s.focused = false;
  TM.shown = TM.act;
  h.hidden = false;
  Object.assign(h.style, { left: r.left + 'px', top: r.top + 'px', width: r.width + 'px', height: r.height + 'px' });
  for (const k in TM.s) TM.s[k].el.hidden = k !== TM.act;
  if (s.fit && (s.w !== r.width || s.h !== r.height)) { s.w = r.width; s.h = r.height; try { s.fit.fit(); } catch (_) {} }
  if (!s.focused) { s.focused = true; s.term.focus(); }
}
window.addEventListener('resize', () => termPlace());
document.addEventListener('scroll', () => termPlace(), true);

function konsolaTargets() {
  const hosts = S.targets.map(t => ({ t: 'host:' + t, kind: t === S.cfg.Pve ? 'PVE' : t === S.cfg.Pbs ? 'PBS' : 'HOST', name: hostName(t), sub: t }));
  // kontenery: z Monitoringu (wszystkie, ze stanem) i z ostatniego sprawdzenia
  const byId = {};
  for (const m of machines().filter(m => m.kind === 'CT')) byId[m.id] = { t: 'ct:' + m.id, kind: 'CT ' + m.id, name: m.name, sub: '' };
  for (const x of (U.mon ? U.mon.items : []).filter(x => x.type === 'lxc')) byId[x.id] = { t: 'ct:' + x.id, kind: 'CT ' + x.id, name: x.name, sub: x.status === 'running' ? '' : 'zatrzymany', off: x.status !== 'running' };
  return hosts.concat(Object.values(byId).sort((a, b) => +a.t.slice(3) - +b.t.slice(3)));
}
// programy przydatne w terminalu: czego nie ma na tej maszynie i doinstalowanie zaznaczonych
const PROGD = { btop: 'procesor, pamięć i procesy na żywo', ncdu: 'co zajmuje miejsce', mc: 'menedżer plików', tmux: 'sesje, które zostają po rozłączeniu', lsof: 'kto trzyma otwarty plik albo port', curl: 'pobieranie i sprawdzanie adresów', jq: 'czytanie JSON', 'mtr-tiny': 'trasa i straty pakietów', 'bind9-dnsutils': 'dig, pytania do DNS', ripgrep: 'szybkie szukanie w plikach',
  inxi: 'jaki sprzęt siedzi w środku', smartmontools: 'stan dysków (SMART)', 'nvme-cli': 'stan dysków NVMe', 'lm-sensors': 'temperatury i wentylatory', 's-tui': 'temperatura i zegary pod obciążeniem', 'iotop-c': 'kto obciąża dysk', 'iptraf-ng': 'ruch na kartach sieciowych', nethogs: 'ruch według programu', ethtool: 'ustawienia karty sieciowej', iperf3: 'pomiar łącza między maszynami' };
function progLoad(target, force) {
  const all = U.progs = U.progs || {}, p = all[target];
  if (isView() || p && (p.busy || !force)) return;
  all[target] = Object.assign(p || {}, { busy: true, err: '' });
  call('progs', { target }).then(r => { const x = all[target]; x.info = r; if (!x.sel || force) x.sel = new Set((r.list || []).filter(i => !i.have && !i.none && !r.pve).map(i => i.pkg)); })
    .catch(e => { all[target].err = e.message || String(e); }).finally(() => { all[target].busy = false; render(); });
}
function progBtn(target) {
  const p = (U.progs || {})[target];
  if (!p) setTimeout(() => progLoad(target), 0);
  return p && p.info && p.info.apt ? `<button class="btn sm" data-act="progOpen" data-t="${esc(target)}" title="Sprawdza, których programów nie ma, i doinstalowuje zaznaczone">${I('tool', 's')}Narzędzia</button>` : ''; // bez apt (np. Home Assistant) nie ma przycisku
}
function progModal(m) {
  const p = (U.progs || {})[m.target] || {}, r = p.info || { list: [] }, sel = p.sel || new Set(), n = sel.size, s = TM.s[TM.act];
  const grp = (t, l) => l.length ? `<div class="col" style="gap:0"><div class="lab" style="margin-bottom:4px">${t}</div>${l.map(x => `<label class="prow ${x.have || x.none ? 'off' : ''}" data-key="${esc(x.pkg)}"><input type="checkbox" data-act="progSel" data-k="${esc(x.pkg)}" ${sel.has(x.pkg) ? 'checked' : ''} ${x.have || x.none ? 'disabled' : ''}><b class="mono" data-nt>${esc(x.pkg)}</b><span class="mut">${PROGD[x.pkg] || ''}</span>${x.have ? `<span class="pill ok">${I('check')}jest</span>` : x.none ? '<span class="pill ghost">brak w repozytorium</span>' : '<span class="pill sec">brak</span>'}</label>`).join('')}</div>` : '';
  return `<div class="modal-bg" data-key="progs"><section class="modal optwin" role="dialog" aria-modal="true" aria-label="Narzędzia" style="width:min(720px,100%)"><div class="row owhead"><h2><span>Narzędzia</span>${s ? ` <span class="mut" style="font-weight:400;font-size:14px" data-nt>· ${esc(s.title)}</span>` : ''}</h2><div class="grow"></div><button class="btn sm ico" data-act="close" aria-label="Zamknij" title="Zamknij">${I('x', 's')}</button></div>
    <div class="owbody col" style="gap:16px">${p.err ? `<div class="banner badb">${esc(p.err)}</div>` : ''}${r.sudo === false ? '<div class="banner warnb"><span>Ten użytkownik nie może uruchomić apt-get bez hasła. W Ustawieniach jest „Przygotuj host”.</span></div>' : ''}${grp('Podstawowe', r.list.filter(x => !x.hw))}${grp('Sprzęt', r.list.filter(x => x.hw))}</div>
    <div class="row owfoot">${p.busy ? `<span class="mut">${spin} sprawdzam…</span>` : ''}<div class="grow"></div><button class="btn" data-act="close">Anuluj</button><button class="btn start" data-act="progGo" data-t="${esc(m.target)}" ${n && !busy() && !p.busy && r.sudo !== false ? '' : 'disabled'}>${I('plus')}Zainstaluj (${n})</button></div></section></div>`;
}
function viewTerminal() {
  const s = TM.s[TM.act];
  if (!s) { U.view = 'monitoring'; return viewMonitor(); }
  const tabs = Object.values(TM.s).map(x => `<button class="${x.id === TM.act ? 'on' : ''}" data-act="termTab" data-id="${esc(x.id)}">${x.alive ? '' : '✕ '}${esc(x.title)}</button>`).join('');
  return `<div class="top">${backBtn()}<div class="seg" style="margin:0">${tabs}</div><div class="grow"></div>${progBtn(s.target)}<button class="btn sm" data-act="termCopy" title="Kopiuj zaznaczenie, a gdy nic nie jest zaznaczone – cały terminal. Zaznaczenie myszą kopiuje się samo; prawy przycisk kopiuje zaznaczenie, a bez zaznaczenia wkleja.">${I('copy', 's')}Kopiuj</button>${palSelect('term')}
      ${s.alive ? '' : `<button class="btn sm" data-act="termOpen" data-t="${esc(s.target)}">${I('rot', 's')}Połącz ponownie</button>`}
      <button class="btn sm" data-act="termClose" data-id="${esc(s.id)}">${I('x', 's')}Zamknij</button></div>
    <div class="termslot"></div>`;
}

// mapa dysku: kafelki o polu równym rozmiarowi, kolor = rodzaj danych 
const DC = [['kopie zapasowe', '#e9b45c', p => /backup|\/dump\/|\.bak$|\/\.chunks(\/|$)|\/var\/cache\/pbs/.test(p)], ['bazy danych', '#e58aa8', p => /postgres|mysql|mariadb|pgdata|sqlite|\.db$|victoria|influx/.test(p)], ['zdjęcia i filmy', '#c79be8', p => /immich|photo|zdj|library|media|movie|film|serial|\.(jpe?g|png|heic|mp4|mkv|mov|avi)$/.test(p)], ['obrazy Dockera', '#7db4ef', (p, t) => t === 'docker' || /\/(docker|containerd)(\/|$)/.test(p)], ['logi', '#ef9a6b', p => /\/log(s)?(\/|$)|\.log|journal/.test(p)], ['pamięć podręczna', '#c9b18c', p => /cache/.test(p)], ['system', '#93a9ad', p => /^\/(usr|lib|lib64|bin|sbin|etc|boot|var\/lib\/(apt|dpkg))(\/|$)/.test(p)], ['programy i pobrane', '#8bc48a', p => /^\/(opt|srv|root|home|mnt|data)(\/|$)|download|torrent/.test(p)], ['inne', '#7fc7c2', () => true],
  // pule LVM-thin: rodzaj maszyny zamiast rodzaju plików
  ['kontenery', '#7db4ef', () => false], ['maszyny wirtualne', '#c79be8', () => false], ['dyski bez maszyny', '#ef9a6b', () => false], ['migawki i dane wspólne', '#c9b18c', () => false]];
const dcat = (p, t) => DC.findIndex(c => c[2](p.toLowerCase(), t));
const B0 = b => b >= 1e12 ? (b / 1e12).toFixed(2) + ' TB' : b >= 1e9 ? (b / 1e9).toFixed(b >= 1e10 ? 0 : 1) + ' GB' : b >= 1e6 ? Math.round(b / 1e6) + ' MB' : Math.round(b / 1e3) + ' KB';
function dprep(n, par) {
  n._p = n.p || (n.t === 'docker' ? n.n : (par === '/' ? '' : par) + '/' + n.n);
  const cs = {}; let s = 0;
  for (const k of n.k || []) { s += k.b; const c = dprep(k, n._p); for (const x in c) cs[x] = (cs[x] || 0) + c[x]; }
  if (n.b > s) { const c = dcat(n._p, n.t); cs[c] = (cs[c] || 0) + n.b - s; }
  n._cs = cs; n._c = +(Object.keys(cs).sort((a, b) => cs[b] - cs[a])[0] ?? 8);
  return cs;
}
const dfind = (n, p) => { if (!n || n.p === p) return n; for (const k of n.k || []) if (k.p && (p === k.p || p.startsWith(k.p + '/'))) { const r = dfind(k, p); if (r) return r; } return null; };
function diskOpen(target, name, path = '/') {
  const same = U.disk && U.disk.target === target, from = U.view === 'dysk' && !same && U.disk && U.disk.pool ? U.disk : null;
  U.disk = { from, target, name: same ? U.disk.name : name, path, d: same ? U.disk.d : null, err: '' };
  setBack(); U.view = 'dysk'; render(); diskLoad();
}
// pule LVM-thin hosta (local-lvm): bez plików, więc osobny odczyt zamiast mapy katalogów
function poolsLoad(k) {
  if (k.target !== 'host:' + S.cfg.Pve) return;
  k.plT = k.target; k.plAt = Date.now(); k.plBusy = true;
  rawCall('diskPools', { target: k.target }).then(l => { k.pools = l || []; }).catch(e => { if (k.pool) k.err = e.message || String(e); }).finally(() => { k.plBusy = false; if (U.disk === k) render(); });
}
function viewPool(k, p) {
  const kids = p.vms.map(v => ({ n: (v.kind ? v.kind + ' ' + v.id + ' ' : '') + v.name, b: v.used, _p: (v.kind ? v.kind + ' ' + v.id + ' ' : '') + v.name, _c: v.kind === 'CT' ? 9 : v.kind === 'VM' ? 10 : 11, ct: v.kind === 'CT' && v.id }));
  if (p.snaps > p.used * .005) kids.push({ n: T('migawki'), b: p.snaps, _p: T('migawki i dane wspólne'), _c: 12 });
  const sum = c => kids.filter(x => x._c === c).reduce((a, x) => a + x.b, 0), tot = p.vms.reduce((a, v) => a + v.size, 0), over = tot > p.size;
  const leg = [9, 10, 11, 12].filter(c => sum(c) > 0).map(c => `<span><i style="background:${DC[c][1]}"></i>${DC[c][0]} <b>${B0(sum(c))}</b></span>`).join('');
  const row = v => { const c = v.kind === 'CT' ? 9 : v.kind === 'VM' ? 10 : 11, f = v.used / (v.size || 1);
    return `<div class="lrow" data-key="p${esc(v.id + v.name)}"><span class="kind ${v.kind === 'VM' ? 'k-VM' : ''}" data-nt>${v.kind ? `${v.kind} ${esc(v.id)}` : '–'}</span>${v.kind === 'CT' ? `<button class="linkbtn" data-act="diskOpen" data-t="ct:${esc(v.id)}" data-n="${esc(v.name)}" title="Mapa dysku tego kontenera" data-nt>${esc(v.name)}</button>` : `<span style="min-width:0;overflow-wrap:anywhere"><span data-nt>${esc(v.name)}</span>${v.kind ? '' : ' <span class="pill sec" title="Na hoście nie ma maszyny z tym numerem.">bez maszyny</span>'}</span>`}
      <div class="bar"><i style="width:${Math.max(1, Math.min(100, f * 100))}%;background:${DC[c][1]}"></i></div><span class="mono" style="text-align:right" data-nt><b>${B0(v.used)}</b> <span class="mut">/ ${B0(v.size)}</span></span></div>`; };
  return `<section class="card col"><div class="row"><div class="dleg">${leg}</div><div class="grow"></div>${isView() ? '' : `<button class="btn sm" data-act="poolTrim">${I('pie', 's')}Odzyskaj miejsce…</button>`}</div>${kids.length ? dmap({ n: p.name, p: '', b: kids.reduce((a, x) => a + x.b, 0), k: kids.filter(x => x.b > 0), _p: p.name, _c: 9 }, '') : '<div class="mut">Pula jest pusta.</div>'}</section>
    ${p.meta > 80 ? `<div class="banner warnb"><span>Metadane puli są zajęte w ${Math.round(p.meta)}%. Gdy się skończą, maszyny przestaną zapisywać dane.</span></div>` : ''}
    <section class="card col"><div class="row"><div class="lab">Dyski maszyn</div><span data-hint="here">Pierwsza liczba to miejsce zajęte w puli, druga to rozmiar przydzielony maszynie. Przydzielić można więcej, niż pula ma, ale gdy pula się zapełni, maszyny przestaną zapisywać dane.</span><div class="grow"></div><span class="${over ? 'sec' : 'mut'}" style="font-size:12.5px"><span>przydzielone razem</span> <span data-nt>${tb(tot)} / ${tb(p.size)}</span></span></div>
      <div class="lgrid pooltbl">${p.vms.map(row).join('')}</div></section>`;
}
async function diskLoad() {
  const k = U.disk; if (!k) return;
  const { target, path } = k;
  let d;
  try { d = await call('diskGet', { target, path }); } catch (e) { if (U.disk === k) { k.err = e.message; render(); } return; }
  if (U.disk !== k || k.path !== path) return;
  if (d.report && !d.report._prep) { dprep(d.report.tree, ''); d.report._prep = true; }
  if (k.plT !== target || Date.now() - (k.plAt || 0) > 60000) poolsLoad(k);
  k.d = d; k.err = d.error || ''; k.at = Date.now(); render();
  if (k.dfT !== target || Date.now() - (k.dfAt || 0) > 60000) { k.dfT = target; k.dfAt = Date.now(); rawCall('diskDf', { target }).then(l => { if (U.disk === k && k.target === target) { k.df = l; render(); } }).catch(() => {}); }
}
async function diskScan() {
  const k = U.disk; k.err = '';
  try { await call('diskScan', { target: k.target, path: k.path }); } catch (e) { k.err = e.message; }
  diskLoad();
}
function squarify(items, x, y, w, h) {
  const out = [], tot = items.reduce((s, d) => s + d.b, 0);
  if (!(tot > 0 && w > 0 && h > 0)) return out;
  const sc = w * h / tot; let row = [], sum = 0;
  const worst = (r, s, side) => { let mx = 0, mn = 1 / 0; for (const a of r) { mx = Math.max(mx, a.a); mn = Math.min(mn, a.a); } return Math.max(side * side * mx / (s * s), s * s / (side * side * mn)); };
  const lay = () => { if (w >= h) { const c = sum / h; let q = y; for (const d of row) { out.push([x, q, c, d.a / c, d.d]); q += d.a / c; } x += c; w -= c; } else { const c = sum / w; let q = x; for (const d of row) { out.push([q, y, d.a / c, c, d.d]); q += d.a / c; } y += c; h -= c; } row = []; sum = 0; };
  for (const d of items.map(d => ({ a: d.b * sc, d })).sort((a, b) => b.a - a.a)) { const side = Math.min(w, h); if (row.length && worst([...row, d], sum + d.a, side) > worst(row, sum, side)) lay(); row.push(d); sum += d.a; }
  if (row.length) lay();
  return out;
}
function dmap(root, cur) {
  const W = U.dmapW || 1000, H = 420, h = [];
  const can = n => n.ct || n.p && n.p !== cur && n.t !== 'file' && n.t !== 'docker';
  const add = (cls, x, y, w, hh, n, inner) => h.push(`<div class="${cls}${inner ? '' : ' s'}${can(n) ? ' go' : ''}" ${n.ct ? `data-act="diskOpen" data-t="ct:${esc(n.ct)}" data-n="${esc(n.n.replace(/^CT \d+ /, ''))}"` : can(n) ? `data-act="diskPath" data-p="${esc(n.p)}"` : ''} data-tip="${esc(n._p + (n.n === 'drobne pliki' ? ' – ' + T('drobne pliki') : ''))}" data-sz="${B0(n.b)}" data-ct="${DC[n._c][0]}" style="left:${(x / W * 100).toFixed(3)}%;top:${y.toFixed(1)}px;width:calc(${(w / W * 100).toFixed(3)}% - 1px);height:${Math.max(0, hh - 1).toFixed(1)}px;--c:${DC[n._c][1]}">${inner}</div>`);
  const rec = (n, x, y, w, hh, dep) => {
    const k = (n.k || []).slice(), s = k.reduce((a, q) => a + q.b, 0);
    if (k.length && n.b - s > n.b * .004) k.push({ n: 'drobne pliki', b: n.b - s, _p: n._p, _c: dcat(n._p, n.t) });
    if (dep && (!k.length || w < 60 || hh < 44 || dep > 5)) { add('t', x, y, w, hh, n, w > 54 && hh > 22 ? `<b>${esc(n.n.slice(n.n.lastIndexOf('/') + 1))}</b>${hh > 40 ? `<span>${B0(n.b)}</span>` : ''}` : ''); return; }
    if (dep) { add('f', x, y, w, hh, n, `<b>${esc(n.n)}</b> ${B0(n.b)}`); x += 2; y += 20; w -= 5; hh -= 23; }
    for (const [a, b, c, e, q] of squarify(k.filter(q => q.b > 0), x, y, w, hh)) rec(q, a, b, c, e, dep + 1);
  };
  rec(root, 0, 0, W, H, 0);
  return `<div class="dmap" style="height:${H}px">${h.join('')}</div>`;
}
// dymek mapy: od razu, przy kursorze (systemowy „title” każe czekać)
let dTip = null;
function dTipMove(e) {
  const t = e.target.closest && e.target.closest('.dmap>div[data-tip]');
  if (!t) { if (dTip) dTip.style.display = 'none'; return; }
  if (!dTip) { dTip = document.createElement('div'); dTip.className = 'dtip'; dTip.setAttribute('role', 'status'); document.body.append(dTip); }
  if (dTip._t !== t || dTip._k !== t.dataset.tip) { dTip._t = t; dTip._k = t.dataset.tip; dTip.textContent = ''; const b = document.createElement('b'), s = document.createElement('span'); b.textContent = t.dataset.tip; s.textContent = `${t.dataset.sz} · ${T(t.dataset.ct)}`; dTip.append(b, s); }
  dTip.style.display = 'block';
  const w = dTip.offsetWidth, h = dTip.offsetHeight, x = e.clientX + 14, y = e.clientY + 16;
  dTip.style.left = Math.max(6, x + w > innerWidth - 6 ? e.clientX - w - 12 : x) + 'px';
  dTip.style.top = (y + h > innerHeight - 6 ? e.clientY - h - 12 : y) + 'px';
}
document.addEventListener('click', () => { if (dTip) dTip.style.display = 'none'; }, true);
for (const ev of ['pointermove', 'scroll']) document.addEventListener(ev, dTipMove, { capture: true, passive: true });
function viewDisk() {
  const k = U.disk;
  if (!k) { U.view = 'monitoring'; return viewMonitor(); }
  const d = k.d, r = d && d.report, n = r && dfind(r.tree, k.path);
  let acc = '';
  const crumbs = `<button class="linkbtn" data-act="diskPath" data-p="/">/</button>` + k.path.split('/').filter(Boolean).map(s => { acc += '/' + s; return `<button class="linkbtn" data-act="diskPath" data-p="${esc(acc)}">${esc(s)}</button>`; }).join('<span class="dim">/</span>');
  const other = d && d.running && !d.mine ? d.running.split('|') : null;
  let st = k.err ? `<div class="banner badb">${esc(k.err[0].toUpperCase() + k.err.slice(1))}</div>` : '';
  if (d && d.mine) st += `<div class="banner info">${spin} Liczę zajęte miejsce – zwykle do paru minut. Możesz przejść gdzie indziej, wynik się zapamięta.</div>`;
  else if (other) st += `<div class="banner info">Trwa liczenie na innej maszynie (${esc(other[0])} ${esc(other[1])}) – jedno naraz.</div>`;
  if (!d && !k.err) st += `<div class="card empty">${spin} wczytuję…</div>`;
  if (d && !r && !d.running) st += '<div class="card empty">Tego jeszcze nie liczono. Skan tylko czyta i działa z najniższym priorytetem; pomija dyski sieciowe i warstwy Dockera.</div>';
  const dl = (k.df && k.dfT === k.target ? k.df : r ? r.disks : []).filter(x => x.mount !== '/etc/pve');
  if (r && k.df && k.dfT === k.target && !(d && d.mine)) { // mapa pokazuje chwilę liczenia, kafelki – teraz
    const on = l => l.filter(x => k.path === x.mount || k.path.startsWith(x.mount.replace(/\/$/, '') + '/') || x.mount === '/').sort((a, b) => b.mount.length - a.mount.length)[0], o = on(r.disks), c = on(k.df);
    if (o && c && o.mount === c.mount && Math.abs(o.used - c.used) > Math.max(5e8, o.used * .03)) st += `<div class="banner info"><span>Mapa jest nieaktualna: od liczenia zajęte miejsce na ${esc(c.mount)} zmieniło się z ${tb(o.used)} na ${tb(c.used)}.</span></div>`;
  }
  const pl = k.plT === k.target && k.pools || [], pool = k.pool && pl.find(p => p.name === k.pool);
  const ptiles = pl.map(p => `<button class="dk ${pool === p ? 'on' : ''}" data-act="diskPool" data-v="${esc(p.name)}"><div class="stat"><b class="mono">${esc(p.name)}</b><span class="mono">${tb(p.used)} / ${tb(p.size)}</span></div>${bar(p.used / (p.size || 1))}<small class="mut">wolne ${tb(Math.max(0, p.size - p.used))} · LVM-thin ${esc(p.dev)}</small></button>`).join('');
  const disks = dl.length || ptiles ? `<div class="dks">${dl.map(x => `<button class="dk" data-act="diskPath" data-p="${esc(x.mount)}"><div class="stat"><b class="mono">${esc(x.mount)}</b><span class="mono">${tb(x.used)} / ${tb(x.size)}</span></div>${bar(x.used / (x.size || 1))}<small class="mut">wolne ${tb(x.free)} · ${esc(x.dev)}</small></button>`).join('')}${ptiles}</div>` : '';
  if (pool) return `<div class="top">${backBtn()}<h1>Dysk: ${esc(k.name)}</h1><div class="grow"></div><button class="btn" data-act="diskPool" data-v="${esc(pool.name)}" ${k.plBusy ? 'disabled' : ''}>${k.plBusy ? spin : I('rot', 's')}Odśwież</button></div>
    <div class="row crumbs"><button class="linkbtn" data-act="diskPath" data-p="/">/</button><span class="mono">${esc(pool.name)}</span></div>
    ${k.err ? `<div class="banner badb">${esc(k.err)}</div>` : ''}${disks}${viewPool(k, pool)}`;
  let body = '';
  if (n) {
    const leg = Object.keys(n._cs).filter(c => n._cs[c] > n.b * .002).sort((a, b) => n._cs[b] - n._cs[a]).map(c => `<span><i style="background:${DC[c][1]}"></i>${DC[c][0]} <b>${B0(n._cs[c])}</b></span>`).join('');
    const row = (l, b, mx, c, go, x = '') => `<div class="drow">${`<i style="background:${DC[c][1]}"></i>`}${go ? `<button class="linkbtn" data-act="diskPath" data-p="${esc(go)}">${esc(l)}</button>` : `<span>${esc(l)}${x}</span>`}<div class="grow"><div class="bar"><i style="width:${Math.max(1, Math.min(100, b / (mx || 1) * 100))}%;background:${DC[c][1]}"></i></div></div><b class="mono">${B0(b)}</b></div>`;
    const big = r.big.filter(f => k.path === '/' || f.path.startsWith(k.path + '/')).slice(0, 25);
    const im = k.path === '/' ? r.images : [], un = im.filter(i => i.unused).reduce((a, i) => a + i.bytes, 0);
    body = `<section class="card col"><div class="dleg">${leg}</div>${(n.k || []).length ? dmap(n, k.path) : ''}</section>
      <div class="grid2" style="grid-template-columns:1fr 1fr">
        <section class="card col"><div class="lab">Katalogi</div>${(n.k || []).slice(0, 25).map(c => row(c.n, c.b, n.b, c._c, c.t === 'file' || c.t === 'docker' ? '' : c.p)).join('') || '<div class="mut">nic większego tu nie ma</div>'}</section>
        <section class="card col"><div class="lab">Największe pliki</div>${big.map(f => row(f.path, f.bytes, big[0].bytes, dcat(f.path))).join('') || '<div class="mut">brak plików powyżej 50 MB</div>'}</section></div>
      ${im.length ? `<section class="card col"><div class="lab">Obrazy Dockera${un ? ` · nieużywane ${B0(un)}` : ''}</div>${im.slice(0, 20).map(i => row(i.name, i.bytes, im[0].bytes, 3, '', i.unused ? ' <span class="pill ghost">nieużywany</span>' : '')).join('')}</section>` : ''}`;
  }
  return `<div class="top">${k.from ? backTo('data-act="diskBack"', k.from.pool) : backBtn()}<h1>Dysk: ${esc(k.name)}</h1><div class="grow"></div>
      ${d && d.mine ? `<span class="pill acc">${spin}liczę…</span><button class="btn danger" data-act="diskStop" title="Przerwij liczenie – poprzedni wynik zostaje">${I('stop')}Zatrzymaj</button>` : `<button class="btn start" data-act="diskScan" ${d && d.running ? 'disabled' : ''}>${I(r ? 'rot' : 'play', 's')}${r && r.path === k.path ? 'Policz od nowa' : 'Policz'}</button>`}</div>
    <div class="row crumbs">${crumbs}${r ? `<span class="mut" style="font-size:12.5px;margin-left:10px">policzone ${new Date(r.at).toLocaleString('pl-PL', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' })}${r.path !== k.path ? ' dla ' + esc(r.path) : ''} w ${r.secs} s · tutaj ${n ? B0(n.b) : 'brak danych – policz ten katalog'}${r.partial ? ' · <b class="sec">przerwane limitem czasu – wynik niepełny</b>' : ''}</span>` : ''}</div>
    ${st}${disks}${body}`;
}

// ---------------------------------------------------------------- kreator nowego kontenera
function ncOpen() {
  setBack(); U.view = 'nowy'; U.nc = { f: null, info: null, err: '', loading: true }; render();
  call('createInfo').then(info => {
    const nc = U.nc; if (!nc) return;
    nc.info = info; nc.loading = false;
    const deb = info.templates.find(t => /debian-13/.test(t.volid)) || info.templates.find(t => /debian/.test(t.volid)) || info.templates[0];
    const st = info.storages.find(s => s.storage === 'local-lvm') || info.storages[0];
    const br = info.bridges.find(b => b.iface === 'vmbr0') || info.bridges.find(b => b.gateway) || info.bridges[0];
    const jobs = info.jobs.filter(j => j.vmid && j.enabled !== 0);
    const job = jobs.find(j => /^\d+:\d+$|daily|\*-\*-\*/.test(j.schedule || '')) || jobs.sort((a, b) => b.vmid.split(',').length - a.vmid.split(',').length)[0];
    nc.f = { id: info.nextid || 100, hostname: '', template: deb ? deb.volid : '', storage: st ? st.storage : '', disk: 8, cores: 2, memory: 1024, swap: 512,
      bridge: br ? br.iface : 'vmbr0', vlan: '', fw: true, two: false, bridge2: (info.bridges.find(b => !br || b.iface !== br.iface) || br || {}).iface || '', vlan2: '', ip2: '', dns: '', search: '', tags: '', order: '', static: true, ip: info.suggestIP ? info.suggestIP + '/' + (info.prefix || 24) : '', gateway: info.gateway || '',
      unpriv: true, nesting: true, onboot: true, start: true, update: true, ohmyzsh: true, job: job ? job.id : '', keys: info.keys || '' };
    nc.auto = { ip: nc.f.ip, gw: nc.f.gateway, ip2: '' };
    render(); ncAuto(0);
  }).catch(e => { if (U.nc) { U.nc.loading = false; U.nc.err = e.message; render(); } });
}
// adres i brama podstawiają się z sieci, w której stoją już inne kontenery (VLAN, a bez niego most). Wpisanych ręcznie nie zmienia.
const ncHint = (vlan, bridge) => (U.nc.info.nets || []).find(n => +n.vlan === vlanN(vlan) && (n.vlan || n.bridge === bridge));
function ncNet() {
  const nc = U.nc, f = nc.f, i = nc.info, au = nc.auto = nc.auto || { ip: f.ip, gw: f.gateway, ip2: '' };
  const h = ncHint(f.vlan, f.bridge), br = i.bridges.find(x => x.iface === f.bridge), own = !f.vlan && br && br.gateway;
  const ip = own && i.suggestIP ? i.suggestIP + '/' + (i.prefix || 24) : h && h.next ? h.next + '/' + h.prefix : '', gw = own ? br.gateway : h ? h.gw || '' : '';
  if (!f.ip || f.ip === au.ip) { if (f.ip !== ip) nc.ipState = null; f.ip = au.ip = ip; }
  if (!f.gateway || f.gateway === au.gw) f.gateway = au.gw = gw;
  const h2 = f.two ? ncHint(f.vlan2, f.bridge2) : null, ip2 = h2 && h2.next ? h2.next + '/' + h2.prefix : '';
  if (!f.ip2 || f.ip2 === au.ip2) f.ip2 = au.ip2 = ip2;
}
const ip4 = s => s.split('.').reduce((a, x) => a * 256 + +x, 0);
const inNet = (ip, net) => { const [n, p] = net.split('/'), k = 2 ** (32 - +p); return Math.floor(ip4(ip) / k) === Math.floor(ip4(n) / k); };
function ncNote(vlan, bridge, ip) { // skąd adres albo dlaczego go nie ma
  const h = ncHint(vlan, bridge), a = String(ip).split('/')[0];
  if (!h) return vlan ? (a ? '' : `<span class="sec">W VLAN ${esc(String(vlan))} nie ma jeszcze kontenera ze stałym adresem. Wpisz adres albo wybierz DHCP.</span>`) : '';
  return /^\d+\.\d+\.\d+\.\d+$/.test(a) && !inNet(a, h.net) ? `<span class="sec">Inne kontenery w tej sieci mają adresy z ${esc(h.net)}.</span>` : '';
}
// adres sprawdza się sam: podpowiedziany zamienia się na pierwszy naprawdę wolny, wpisany ręcznie jest tylko sprawdzany
const reV4 = /^(\d{1,3}\.){3}\d{1,3}$/;
function ncAuto(ms = 700) {
  clearTimeout(U.ncT);
  U.ncT = setTimeout(() => {
    const nc = U.nc, f = nc && nc.f; if (!f || nc.run) return;
    const a = f.ip.split('/')[0], s = nc.ipState;
    if (f.static && reV4.test(a) && !(s && s.ip === a)) f.ip === nc.auto.ip && f.ip.includes('/') ? ncFindIP(f.ip) : ncCheckIP();
    if (f.two && f.ip2 && f.ip2 === nc.auto.ip2 && nc.ip2ok !== f.ip2 && nc.ip2q !== f.ip2) {
      const from = nc.ip2q = f.ip2;
      call('ipFree', { ip: from }).then(r => { if (U.nc === nc && f.ip2 === from) { f.ip2 = nc.auto.ip2 = nc.ip2ok = r.ip + '/' + from.split('/')[1]; render(); } }).catch(() => {});
    }
  }, ms);
}
function ncFindIP(from) {
  const nc = U.nc, f = nc.f, was = f.ip;
  nc.ipState = { ip: was.split('/')[0], busy: true, find: true }; render();
  call('ipFree', { ip: from }).then(r => { if (U.nc !== nc || f.ip !== was) return; f.ip = nc.auto.ip = r.ip + '/' + from.split('/')[1]; nc.ipState = { ip: r.ip, taken: false }; render(); })
    .catch(e => { if (U.nc === nc && f.ip === was) { nc.ipState = { ip: was.split('/')[0], err: e.message || String(e) }; render(); } });
}
// „Znajdź wolny”: od wpisanego adresu w górę, a gdy ten jest już sprawdzony, od następnego
function ncNextIP() {
  const nc = U.nc, i = nc.info, f = nc.f, [a, p] = (reV4.test(f.ip.split('/')[0]) ? f.ip : nc.auto.ip || '').split('/');
  if (!a) return toast('Wpisz dowolny adres z tej sieci');
  const o = a.split('.'), s = nc.ipState;
  if (s && s.ip === a && !s.busy) o[3] = +o[3] >= 254 ? 2 : +o[3] + 1;
  ncFindIP(o.join('.') + '/' + (p || i.prefix || 24));
}
function ncCheckIP() {
  const nc = U.nc, ip = (nc.f.ip || '').split('/')[0];
  if (nc.info.usedIPs.includes(ip)) { nc.ipState = { ip, own: true }; return render(); }
  nc.ipState = { ip, busy: true }; render();
  call('ipCheck', { ip }).then(r => { if (U.nc === nc) { nc.ipState = { ip, taken: r.busy }; render(); } }).catch(e => { if (U.nc === nc) { nc.ipState = { ip, err: e.message }; render(); } });
}
// przepisy: kafel wypełnia nazwę i zasoby, reszta formularza zostaje
const ncRcp = () => { const nc = U.nc; return nc && nc.info && nc.f && nc.f.recipe ? (nc.info.recipes || []).find(r => r.id === nc.f.recipe) : null; };
function ncPick(id) {
  const nc = U.nc, f = nc.f, old = ncRcp(), r = (nc.info.recipes || []).find(x => x.id === id);
  f.recipe = r ? r.id : '';
  if (!f.hostname || (old && f.hostname === old.id)) f.hostname = r ? r.id : '';
  Object.assign(f, r ? { cores: r.cores, memory: r.memory, swap: r.swap, disk: r.disk, port: r.port, admin: r.admin, pub: '', start: true, notify: !nc.info.hasNtfy, addSvc: true } : { cores: 2, memory: 1024, swap: 512, disk: 8 });
  if (r && r.docker) f.nesting = true;
  if (r && r.priv) f.unpriv = false; else if (old && old.priv) f.unpriv = true;
  if (r && !/debian-1[23]-/.test(f.template)) { const t = nc.info.templates.find(x => /debian-13-/.test(x.volid)) || nc.info.templates.find(x => /debian-12-/.test(x.volid)); if (t) f.template = t.volid; }
  render();
}
// po „Utwórz”: ekran zostaje, przebieg leci w okienku na dole, a na końcu pojawia się wynik
function ncRunView() {
  const nc = U.nc, j = S.job && S.job.kind === 'create' ? S.job : null;
  const head = `<div class="top">${backBtn()}<h1>Nowy kontener</h1><div class="grow"></div>${j && j.running ? '' : `<button class="btn" data-act="ncAgain">${I('plus', 's')}Następny kontener</button>`}</div>`;
  if (j && !j.running && j.recipe && !nc.res && !nc.resBusy) { nc.resBusy = true; call('recipeResult').then(r => { if (U.nc === nc) { nc.res = r || { none: 1 }; render(); } }).catch(e => { if (U.nc === nc) { nc.res = { err: e.message }; render(); } }); }
  const r = nc.res && nc.res.url ? nc.res : null;
  if (!j || j.running || !r) return head + `<section class="card row" style="gap:12px">${!j || j.running ? spin : `<span class="pill ${j.ok ? 'ok' : 'bad'}">${I(j.ok ? 'check' : 'x')}</span>`}<b>${esc(j ? (j.running ? j.title : j.result) : 'Nowy kontener')}</b></section>`;
  const line = (l, v) => `<div class="lrow"><b>${l}</b><span class="row" style="gap:8px">${v}</span></div>`;
  return head + `<section class="card col" style="gap:14px"><div class="row" style="gap:12px"><span class="tico" style="--tc:var(--${j.ok ? 'ok' : 'bad'})">${I(j.ok ? 'check' : 'info')}</span><div class="col" style="gap:2px"><b style="font-size:16px" data-nt>${esc(r.name)} · CT ${r.ct} ${esc(r.host)}</b><span class="mut" style="font-size:13px">${j.ok ? 'gotowe' : esc(j.result)}</span></div><div class="grow"></div>
      <a class="btn go" href="${esc(r.url)}" target="_blank" rel="noopener">${I('out')}Otwórz</a><button class="btn" data-act="openGuest" data-kind="lxc" data-id="${r.ct}" data-name="${esc(r.host)}">${I('box')}Karta maszyny</button></div>
    <div class="lgrid" style="grid-template-columns:auto minmax(0,1fr)">${line('Adres', `<span class="mono" data-nt>${esc(r.url)}</span>`)}
      ${r.public ? line('Adres publiczny', `<span class="mono" data-nt>${esc(r.public)}</span><span class="mut" style="font-size:12.5px">reverse proxy kieruj na adres powyżej</span>`) : ''}
      ${r.admin ? line('Konto administratora', `<span class="mono" data-nt>${esc(r.admin)}</span>`) : ''}
      ${r.first ? line('Pierwsze konto', `<a class="linkbtn" href="${esc(r.first)}" target="_blank" rel="noopener" data-nt>${esc(r.first)}</a><span class="sec" style="font-size:12.5px;white-space:normal">Załóż je od razu – kto wejdzie tu pierwszy, zostaje administratorem.</span>`) : ''}
      ${r.pass ? line('Hasło', `<span class="mono" data-nt>${nc.show ? esc(r.pass) : '••••••••••••'}</span><button class="btn sm" data-act="ncShow">${nc.show ? 'Ukryj' : 'Pokaż'}</button><button class="btn sm" data-act="ncCopy">${I('copy', 's')}Kopiuj</button><span class="sec" style="font-size:12.5px">Zapisz je teraz – Baldur go nie przechowuje.</span>`) : ''}
      ${r.notify ? line('Powiadomienia Baldura', r.notify === 'ok' ? '<span class="pill ok">wysłano próbne</span>' : `<span class="bad">${esc(r.notify)}</span>`) : ''}
      ${r.service ? line('Adresy usług', '<span>dodano</span>') : ''}
      ${r.docs ? line('Dokumentacja', `<a class="linkbtn" href="${esc(r.docs)}" target="_blank" rel="noopener" data-nt>${esc(r.docs)}</a>`) : ''}</div></section>`;
}
// najbliższy numer bez maszyny i bez starych kopii
function ncNextID(n) {
  const i = U.nc.info, bad = x => (i.ids || {})[x] != null || (i.bakIDs || []).includes(x);
  n = Math.max(100, n); while (bad(n)) n++;
  return n;
}
function ncProblems(f, info) {
  const p = [];
  if ((info.ids || {})[f.id] != null) p.push('ten numer ma już inna maszyna');
  if (!(+f.id >= 100)) p.push('numer: od 100 w górę');
  if (!/^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/.test(f.hostname)) p.push('nazwa: małe litery, cyfry, myślniki');
  else if (info.names.includes(f.hostname)) p.push('taka nazwa już jest');
  if (f.static && !/^(\d{1,3}\.){3}\d{1,3}\/\d{1,2}$/.test(f.ip)) p.push('adres w postaci 192.168.50.180/24');
  if (f.static && info.usedIPs.includes(f.ip.split('/')[0])) p.push('ten adres ma już inny kontener');
  if (f.vlan && !(+f.vlan >= 1 && +f.vlan <= 4094 && +f.vlan % 1 === 0)) p.push('VLAN ID: 1–4094 albo puste');
  if (f.two && f.vlan2 && !(+f.vlan2 >= 1 && +f.vlan2 <= 4094)) p.push('VLAN ID: 1–4094 albo puste');
  if (f.two && !/^(dhcp|\d{1,3}(\.\d{1,3}){3}\/\d{1,2})$/i.test(f.ip2.trim())) p.push('druga karta: adres a.b.c.d/24 albo dhcp');
  if (f.two && info.usedIPs.includes(f.ip2.split('/')[0])) p.push('ten adres ma już inny kontener');
  if (!f.template) p.push('brak szablonu – pobierz go w Proxmoxie (local → CT Templates)');
  const r = ncRcp();
  if (r) {
    if (f.template && !/debian-1[23]-/.test(f.template)) p.push('przepis wymaga szablonu Debian 12 albo 13');
    if (r.port && !(+f.port > 0 && +f.port < 65536 && ![22, 2222].includes(+f.port))) p.push('port usługi: 1–65535, poza 22 i 2222');
    if (r.public && !/^https:/.test((f.pub || '').trim())) p.push('ta usługa działa tylko pod adresem https – podaj adres publiczny');
    if (f.pub && !/^https?:\/\/[A-Za-z0-9.-]+(:\d+)?\/?$/.test(f.pub.trim())) p.push('adres publiczny ma wyglądać tak: https://app.example.com');
    if (r.admin && r.mail && !/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(f.admin)) p.push('konto administratora: adres e-mail');
    if (r.admin && !r.mail && !/^[a-z][a-z0-9_-]{1,31}$/.test(f.admin)) p.push('konto administratora: małe litery, cyfry, myślniki');
    if (r.bad && f.admin === r.bad) p.push('tej nazwy konta usługa nie przyjmie – wybierz inną niż ' + r.bad);
  }
  return p;
}
function viewNowy() {
  const nc = U.nc;
  if (!nc) { ncOpen(); return ''; }
  if (nc.run) return ncRunView();
  const head = `<div class="top">${backBtn()}<h1>Nowy kontener</h1><span class="mut" style="font-size:12.5px" data-hint="here">przez SSH na ${esc((S.cfg.Pve || '').split('@')[1] || 'hoście PVE')} (pct create) – token API nie jest potrzebny</span></div>`;
  if (nc.loading) return head + `<div class="card empty">${spin} pobieram szablony, magazyny i mosty…</div>`;
  if (!nc.f) return head + `<div class="banner badb">${esc(nc.err || 'nie udało się')}</div>`;
  const f = nc.f, info = nc.info, b = busy();
  const num = (k, lbl, unit, min, max, ph) => `<div class="field"><label for="nc-${k}">${lbl}</label><div class="row" style="gap:6px;flex-wrap:nowrap"><input id="nc-${k}" class="inp mono" type="number" min="${min}" max="${max}" data-act="ncf" data-k="${k}" value="${esc(f[k])}" placeholder="${esc(ph || '')}" style="width:100%">${unit ? `<span class="mut">${unit}</span>` : ''}</div></div>`;
  const txt = (k, lbl, ph, hint) => `<div class="field"><label for="nc-${k}">${lbl}</label><input id="nc-${k}" class="inp mono" data-act="ncf" data-k="${k}" value="${esc(f[k])}" placeholder="${esc(ph || '')}">${hint ? `<small>${hint}</small>` : ''}</div>`;
  const sel = (k, lbl, opts, hint) => `<div class="field"><label for="nc-${k}">${lbl}</label><select id="nc-${k}" class="inp" data-act="ncf" data-k="${k}">${opts.map(([v, t]) => `<option value="${esc(v)}" ${String(f[k]) === String(v) ? 'selected' : ''}>${esc(t)}</option>`).join('')}</select>${hint ? `<small>${hint}</small>` : ''}</div>`;
  const chk = (k, t) => `<label class="switch"><input type="checkbox" data-act="ncc" data-k="${k}" ${f[k] ? 'checked' : ''}> ${t}</label>`;
  const gib = n => (n / 1e9).toFixed(0) + ' GB';
  const ips = nc.ipState;
  const ipNote = !f.static ? '' : ips && ips.ip === f.ip.split('/')[0] ? (ips.busy ? spin + (ips.find ? ' szukam wolnego…' : ' sprawdzam…') : ips.own ? '<span class="bad">zajęty przez inny kontener</span>' : ips.err ? `<span class="bad">${esc(ips.err)}</span>` : ips.taken ? '<span class="bad">zajęty – coś w sieci odpowiada na ten adres</span>' : f.vlan ? `<span class="sec">nic nie odpowiada, ale z hosta VLAN ${esc(f.vlan)} może nie być widoczny</span>` : '<span class="ok">wolny (nic nie odpowiada na ping ani ARP)</span>') : 'zajęte przez kontenery: ' + esc(info.usedIPs.join(', ') || 'brak');
  const idOwn = (info.ids || {})[f.id], idNx = ncNextID(+f.id || 100), idGo = `<button class="linkbtn" data-act="ncID" data-v="${idNx}"><span>weź</span> <b class="mono" data-nt>${idNx}</b></button>`, idNote = !f.id ? '' : idOwn != null ? `<span class="bad"><span>zajęty:</span> <span data-nt>${esc(idOwn || '?')}</span></span> · ${idGo}` : (info.bakIDs || []).includes(+f.id) ? '<span class="sec">są stare kopie z tym numerem; nowe trafią do tej samej listy i z czasem je wyprą</span> · ' + idGo : +f.id >= 100 ? '<span class="ok">wolny</span>' : '';
  const prob = ncProblems(f, info);
  const job = info.jobs.find(j => j.id === f.job);
  const rcp = ncRcp(), tile = (id, ic, col, name, desc) => `<button class="rcp ${(f.recipe || '') === id ? 'on' : ''}" data-act="ncRcp" data-v="${id}" data-key="r${id}" aria-pressed="${(f.recipe || '') === id}"><span class="tico sm" style="--tc:${col}">${I(ic, 's')}</span><span><b ${id ? 'data-nt' : ''}>${esc(name)}</b><small>${esc(desc)}</small></span></button>`;
  return head + `
    ${nc.err ? `<div class="banner badb">${esc(nc.err)}</div>` : ''}
    <section class="card col"><div class="lab">Przepis</div><div class="rcps">${tile('', 'box', '#8D97A4', 'Pusty kontener', 'sam system')}${(info.recipes || []).map(r => tile(r.id, r.icon, r.color, r.name, r.desc)).join('')}</div></section>
    <div class="ncgrid"><div>
    <section class="card col nc1"><div class="lab">Kontener</div><div class="form">
      ${num('id', 'Numer (VMID)', '', 100, 999999999, info.nextid).replace(/<\/div>$/, `<small data-keep>${idNote}</small></div>`)}
      ${txt('hostname', 'Nazwa (hostname)', 'np. media', 'małe litery, cyfry, myślniki')}
      ${sel('template', 'Szablon', info.templates.map(t => [t.volid, t.volid.replace(/^.*vztmpl\//, '').replace(/\.tar\.\w+$/, '')]), info.templates.length ? 'pobrane w Proxmoxie' : 'brak pobranych szablonów')}
      ${txt('tags', 'Tagi', 'np. prod web', 'rozdzielone spacją')}
    </div></section>
    <section class="card col nc4"><div class="lab">Opcje</div>
      <div class="row" style="gap:6px 22px">${chk('unpriv', 'nieuprzywilejowany')}${chk('nesting', 'nesting (Docker w środku)')}${chk('onboot', 'start z hostem')}${chk('start', 'uruchom po utworzeniu')}</div>
      <div class="row" style="gap:6px 22px">${chk('update', 'od razu aktualizacja pakietów')}${chk('ohmyzsh', 'Oh My Zsh dla roota')}</div>
      ${sel('job', 'Zadanie backupu', [['', 'nie dopisuj']].concat(info.jobs.filter(j => j.vmid).map(j => [j.id, `${j.schedule} → ${j.storage} · teraz: ${j.vmid}`])), job ? 'numer kontenera zostanie dopisany do listy maszyn tego zadania' : '')}
      ${f.onboot ? num('order', 'Kolejność startu', '', 0, 86400, 'dowolnie') : ''}
      ${!f.start && (f.update || f.ohmyzsh) ? '<div class="sec" style="font-size:12.5px">aktualizacja i Oh My Zsh wymagają uruchomienia</div>' : ''}
    </section>
    </div><div>
    <section class="card col nc2"><div class="lab">Zasoby</div><div class="form">
      ${num('cores', 'Rdzenie', '', 1, 128)}${num('memory', 'RAM', 'MB', 64, 1048576)}${num('swap', 'Swap', 'MB', 0, 1048576)}${num('disk', 'Dysk', 'GiB', 1, 8192)}
      ${sel('storage', 'Magazyn dysku', info.storages.map(s => [s.storage, `${s.storage} (${s.type}) · wolne ${gib(s.avail || 0)}`]))}
    </div></section>
    <section class="card col nc5"><div class="lab">Klucze SSH roota</div>
      <textarea class="inp mono" rows="4" data-act="ncf" data-k="keys" style="padding:8px 10px;font-size:11.5px;resize:vertical" placeholder="ssh-ed25519 AAAA… admin@laptop">${esc(f.keys)}</textarea>
      <div class="mut" style="font-size:12px" data-hint>Jeden klucz w linii (np. z ~/.ssh/id_ed25519.pub na Twoim komputerze); zapamiętane na następny kontener. Logowanie hasłem zostaje wyłączone – bez hasła roota; terminal w Baldurze działa przez pct enter.</div>
      ${S.pubKey ? `<button class="btn sm" style="align-self:flex-start" data-act="ncBaldurKey">${I('key', 's')}Dopisz też klucz Baldura</button>` : ''}
    </section>
    </div><div>
    <section class="card col nc3"><div class="lab">Sieć</div><div class="form">
      ${sel('bridge', 'Most', info.bridges.map(x => [x.iface, x.iface + (x.cidr ? ' · ' + x.cidr : '') + (x.comments ? ' · ' + x.comments.trim() : '')]))}
      ${num('vlan', 'VLAN ID', '', 1, 4094, 'brak')}
      <div class="field"><label>Adres</label><div class="seg" style="margin:0;align-self:flex-start"><button class="${f.static ? 'on' : ''}" data-act="ncStatic" data-v="1">statyczny</button><button class="${f.static ? '' : 'on'}" data-act="ncStatic" data-v="0">DHCP</button></div></div>
      ${f.static ? `<div class="field"><label for="nc-ip">IP / maska</label><div class="row" style="gap:6px;flex-wrap:nowrap"><input id="nc-ip" class="inp mono" data-act="ncf" data-k="ip" value="${esc(f.ip)}" placeholder="192.168.50.180/24" style="width:100%"><button class="btn sm ico" data-act="ncIP" title="Znajdź wolny" aria-label="Znajdź wolny" ${ips && ips.busy ? 'disabled' : ''}>${I('search', 's')}</button></div><small data-keep>${ncNote(f.vlan, f.bridge, f.ip) || ipNote}</small></div>
      ${txt('gateway', 'Brama', 'np. 192.168.50.100', !f.vlan && info.gateway && f.gateway === info.gateway ? 'z mostu ' + esc(f.bridge) : '')}` : ''}
      ${txt('dns', 'Serwery DNS', 'jak host', 'adresy IP rozdzielone spacją')}
      ${txt('search', 'Domena wyszukiwania', 'jak host')}
    </div>
      <div class="row" style="gap:6px 22px">${chk('fw', 'zapora Proxmoxa')}${chk('two', 'druga karta sieciowa')}</div>
      ${f.two ? `<div class="form">${sel('bridge2', 'Most', info.bridges.map(x => [x.iface, x.iface + (x.comments ? ' · ' + x.comments.trim() : '')]))}${num('vlan2', 'VLAN ID', '', 1, 4094, 'brak')}${txt('ip2', 'IP / maska', 'dhcp', 'bez bramy – ma ją tylko pierwsza karta')}</div>` : ''}
    </section>
    ${rcp ? `<section class="card col nc6"><div class="row"><div class="lab">Usługa</div><b data-nt>${esc(rcp.name)}</b><div class="grow"></div><button class="btn sm" data-act="ncSteps">${I('scroll', 's')}Pokaż polecenia</button></div>
      ${rcp.warn ? `<div class="banner"><span>${esc(rcp.warn)}</span></div>` : ''}
      ${rcp.port ? `<div class="form">${rcp.fixed ? `<div class="field"><label>Port</label><span class="mono" style="padding:8px 0" data-nt>${rcp.port}</span></div>` : num('port', 'Port', '', 1, 65535)}${txt('pub', 'Adres publiczny', 'np. https://app.example.com', 'tylko gdy usługa stanie za reverse proxy')}${rcp.admin ? txt('admin', 'Konto administratora', '', 'hasło wylosuje Baldur i pokaże na końcu') : ''}</div>
      <div class="row" style="gap:6px 22px">${rcp.id === 'ntfy' ? chk('notify', 'ustaw jako kanał powiadomień Baldura') : ''}${chk('addSvc', 'dodaj do adresów usług')}</div>` : ''}
    </section>` : ''}
    </div>
    </div>
    <section class="card row" style="gap:10px">${prob.length ? `<span class="sec" style="font-size:13px">${prob.map(esc).join(' · ')}</span>` : `<span class="mut" style="font-size:13px">CT ${esc(f.id)} <b>${esc(f.hostname)}</b> · ${f.cores} rdz. · ${f.memory} MB · ${f.disk} GiB na ${esc(f.storage)} · ${f.static ? esc(f.ip) : 'DHCP'} na ${esc(f.bridge)}${f.vlan ? ` · VLAN ${esc(f.vlan)}` : ''}${f.two ? ` · ${esc(f.ip2 || '?')} na ${esc(f.bridge2)}${f.vlan2 ? ` · VLAN ${esc(f.vlan2)}` : ''}` : ''}</span>`}<div class="grow"></div>
      <button class="btn go" data-act="ncCreate" ${prob.length || b ? 'disabled' : ''}>${I('box')}${rcp ? 'Utwórz i zainstaluj' : 'Utwórz kontener'}</button></section>`;
}
function ncCreate() {
  const f = U.nc.f;
  const ct = { id: +f.id, hostname: f.hostname, template: f.template, storage: f.storage, disk: +f.disk, cores: +f.cores, memory: +f.memory, swap: +f.swap,
    vlan: vlanN(f.vlan), noFw: !f.fw, net2: f.two ? { bridge: f.bridge2, vlan: vlanN(f.vlan2), ip: f.ip2 } : null, nameserver: f.dns, searchdomain: f.search, tags: f.tags, order: String(f.order), bridge: f.bridge, ip: f.static ? f.ip : 'dhcp', gateway: f.static ? f.gateway : '', unpriv: f.unpriv, nesting: f.nesting, onboot: f.onboot, start: f.start,
    update: f.start && f.update, ohmyzsh: f.start && f.ohmyzsh, job: f.job, keys: f.keys };
  const r = ncRcp();
  if (r) { ct.start = true; ct.update = f.update; ct.ohmyzsh = f.ohmyzsh; ct.recipe = { id: r.id, port: +f.port || 0, public: f.pub || '', admin: f.admin || '', notify: r.id === 'ntfy' && !!f.notify, addSvc: !!(r.port && f.addSvc) }; }
  call('createCT', { ct }).then(() => { U.nc = { run: true }; U.openJob = true; U.dockMin = false; render(); }).catch(e => { U.nc.err = e.message; render(); });
}

// ---------------------------------------------------------------- sieć: testy przepustowości
const mbit = v => v >= 100 ? Math.round(v) : v >= 10 ? v.toFixed(1) : v.toFixed(2);
function speedChart(ds, us) { // ds – lewa strona (złota), us – prawa (niebieska)
  const W = 600, H = 110, n = Math.max(ds.length, us.length, 2), top = Math.max(1, ...ds, ...us) * 1.08;
  const pts = s => s.map((v, i) => `${(i / (n - 1) * W).toFixed(1)},${(H - v / top * H).toFixed(1)}`).join(' ');
  const area = s => s.length > 1 ? `<polygon class="a" points="0,${H} ${pts(s)} ${((s.length - 1) / (n - 1) * W).toFixed(1)},${H}"/>` : '';
  return `<svg class="spchart" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none"><g class="dn">${area(ds)}<polyline points="${pts(ds)}"/></g><g class="upl">${area(us)}<polyline points="${pts(us)}"/></g></svg>
    <div class="row mut" style="font-size:11.5px;justify-content:space-between"><span>0 s</span><span>max ${mbit(Math.max(0, ...ds, ...us))} Mbit/s</span><span>${(n / 2).toFixed(0)} s</span></div>`;
}
function speedCard(o) {
  const r = o.r, sc = Math.max(1000, r ? r.l / 1e6 : 0, r ? r.rr / 1e6 : 0);
  const big = (lbl, v, cls) => `<div class="col" style="gap:4px;min-width:0"><span class="mut" style="font-size:12.5px">${lbl}</span><b class="spnum">${r && !r.err ? mbit(v / 1e6) + ' <small>Mbit/s</small>' : '–'}</b><div class="spbar ${cls}"><i style="width:${r && !r.err ? Math.min(100, v / 1e6 / sc * 100) : 0}%"></i></div></div>`;
  const ago = t => { const s = Math.round(Date.now() / 1000 - t); return s < 90 ? 'przed chwilą' : s < 5400 ? Math.round(s / 60) + ' min temu' : s < 129600 ? Math.round(s / 3600) + ' h temu' : Math.round(s / 86400) + ' d temu'; };
  return `<section class="card col spcard" data-key="${esc(o.key)}"><div class="row" style="flex-wrap:nowrap"><span class="spico">${I('gauge')}</span><b class="grow" style="font-size:15px;min-width:0">${esc(o.title)}</b>${o.pick || ''}${o.busy && o.stop ? `<button class="btn danger" data-act="${o.stop}" title="Przerwij pomiar – wynik nie zostanie zapisany">${I('stop')}Zatrzymaj</button>` : `<button class="btn start" data-act="${o.act}" ${o.busy || o.dis ? 'disabled' : ''}>${o.busy ? spin + (o.phase || 'mierzę…') : I('play') + 'Zmierz'}</button>`}</div>
    <div class="mut splive" style="font-size:12.5px">${o.busy ? `${spin} ${esc(o.phase || 'mierzę…')}${o.live ? ' · ' + esc(o.live) : ''}` : ''}</div>
    ${r && r.err ? `<div class="banner badb">${esc(r.err)}</div>` : ''}
    <div class="grid2 keep2" style="grid-template-columns:1fr 1fr;gap:16px">${big(o.dl, r ? r.l : 0, 'u')}${big(o.ul, r ? r.rr : 0, 'd')}</div>
    ${r && !r.err ? `<div class="mut spnote" style="font-size:12.5px"><span title="${esc(o.how || '')}">RTT ${r.rtt ? r.rtt.toFixed(1) + ' ms' : '?'}</span> · <span>${ago(r.at)}</span>${o.note ? ` · ${o.note}` : ''}</div>${speedChart(r.ls || [], r.rs || [])}` : !r && !o.busy ? `<div class="mut" style="font-size:13px">jeszcze nie mierzono${o.empty ? ` · ${o.empty}` : ''}</div>` : ''}
    ${o.hist && o.hist.length > 1 ? `<details data-spk="${esc(o.key)}" ${U.spOpen && U.spOpen[o.key] ? 'open' : ''}><summary class="mut" style="font-size:12.5px;cursor:pointer">Poprzednie (${o.hist.length - 1})</summary><table class="tbl" style="margin-top:6px"><thead><tr><th>kiedy</th><th>${esc(o.dl)}</th><th>${esc(o.ul)}</th><th>RTT</th></tr></thead><tbody>${o.hist.slice(1).map(h => `<tr><td>${new Date(h.at * 1000).toLocaleString('pl-PL', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' })}</td>${h.err ? `<td colspan="3" class="bad">${esc(h.err)}</td>` : `<td class="mono">${mbit(h.l / 1e6)} Mbit/s</td><td class="mono">${mbit(h.rr / 1e6)} Mbit/s</td><td class="mono">${h.rtt ? h.rtt.toFixed(1) + ' ms' : ''}</td>`}</tr>`).join('')}</tbody></table></details>` : ''}
  </section>`;
}
// ---------------------------------------------------------------- kopie zapasowe
// zadania kopii z Proxmoxa (Centrum danych → Kopia zapasowa): podgląd, edycja istniejących i uruchomienie od ręki
const BK_STALE = 36 * 3600;
const DOW = ['mon', 'tue', 'wed', 'thu', 'fri', 'sat', 'sun'], DOWPL = ['pn', 'wt', 'śr', 'cz', 'pt', 'so', 'nd'], DOWFULL = ['poniedziałek', 'wtorek', 'środa', 'czwartek', 'piątek', 'sobota', 'niedziela'];
const hm = s => { const m = /^(\d{1,2}):(\d{2})$/.exec(s || ''); return m && +m[1] < 24 && +m[2] < 60 ? m[1].padStart(2, '0') + ':' + m[2] : ''; };
// Zapis Proxmoxa (jak w systemd) → coś, co da się przeczytać: codziennie, wybrane dni tygodnia, dni miesiąca
// albo „1. i 3. wtorek miesiąca” (dzień tygodnia w wybranych tygodniach). Czego nie rozumie, zostaje jako własny zapis.
const WEEKS = ['1..7', '8..14', '15..21', '22..28', '29..31'];
function schedParse(s) {
  s = (s || '').trim().toLowerCase().replace(/\s+/g, ' ');
  const raw = { mode: 'raw', time: '01:00', days: [], doms: [1], weeks: [0], raw: s }, tok = s.split(' ');
  const tm = /^(\d{1,2}):(\d{2})(?::(\d{2}))?$/.exec(tok.pop() || '');
  if (!tm || +tm[1] > 23 || +tm[2] > 59 || (tm[3] && tm[3] !== '00') || tok.length > 2) return raw;
  const out = Object.assign({}, raw, { time: tm[1].padStart(2, '0') + ':' + tm[2] });
  let wd = '', dt = '';
  for (const x of tok) { if (/^[a-z.,]+$/.test(x) && !wd) wd = x; else if (/^\*(-\*)?-[\d.,]+$/.test(x) && !dt) dt = x; else return raw; }
  const list = (spec, idx, max) => { // „a,b..c” → posortowane numery
    const o = [];
    for (const p of spec.split(',')) {
      const q = p.split('..'), x = idx(q[0]), y = idx(q[q.length - 1]);
      if (q.length > 2 || x < 0 || y < x || y > max) return null;
      for (let i = x; i <= y; i++) if (!o.includes(i)) o.push(i);
    }
    return o.sort((p, q) => p - q);
  };
  const days = wd ? list(wd, n => DOW.indexOf(n.slice(0, 3)), 6) : [];
  const doms = dt ? list(dt.replace(/^\*(-\*)?-/, ''), n => /^\d{1,2}$/.test(n) && +n >= 1 ? +n : -1, 31) : [];
  if (!days || !doms) return raw;
  if (!wd && !dt) return Object.assign(out, { mode: 'daily' });
  if (wd && !dt) return Object.assign(out, { mode: 'days', days });
  if (!wd) return doms.length <= 8 ? Object.assign(out, { mode: 'month', doms }) : raw;
  // dzień tygodnia + dni miesiąca: tylko całe tygodnie (1–7, 8–14…) dają „n-ty wtorek”
  const weeks = [];
  for (let w = 0; w < 5; w++) {
    const [x, y] = WEEKS[w].split('..').map(Number);
    let n = 0;
    for (let d = x; d <= y; d++) if (doms.includes(d)) n++;
    if (n === y - x + 1) weeks.push(w); else if (n) return raw;
  }
  return Object.assign(out, { mode: 'nth', days, weeks });
}
const schedBuild = p => p.mode === 'daily' ? p.time : p.mode === 'days' ? p.days.map(i => DOW[i]).join(',') + ' ' + p.time
  : p.mode === 'month' ? `*-*-${p.doms.join(',')} ${p.time}` : p.mode === 'nth' ? `${p.days.map(i => DOW[i]).join(',')} *-*-${p.weeks.map(w => WEEKS[w]).join(',')} ${p.time}` : p.raw.trim();
// opis harmonogramu słowami; godziny i zapis własny nie idą do tłumaczenia
function schedHTML(s) {
  const p = schedParse(s), tm = `<span data-nt>${p.time}</span>`;
  const wds = () => p.days.length === 1 ? `<span>${DOWFULL[p.days[0]]}</span>` : p.days.map(i => `<span>${DOWPL[i]}</span>`).join(', ');
  if (p.mode === 'daily' || (p.mode === 'days' && p.days.length === 7)) return `<span>codziennie</span> ${tm}`;
  if (p.mode === 'month') return `<span data-nt>${p.doms.map(d => d + '.').join(', ')}</span> <span>dnia miesiąca</span> ${tm}`;
  if (p.mode === 'days' || (p.mode === 'nth' && p.weeks.length === 5)) return wds() + ' ' + tm;
  if (p.mode === 'nth') return `<span data-nt>${p.weeks.map(w => (w + 1) + '.').join(', ')}</span> ${wds()} <span>miesiąca</span> ${tm}`;
  const kw = { hourly: '<span>co godzinę</span>', daily: '<span>codziennie</span> <span data-nt>00:00</span>', weekly: `<span>${DOWFULL[0]}</span> <span data-nt>00:00</span>`, monthly: '<span data-nt>1.</span> <span>dnia miesiąca</span> <span data-nt>00:00</span>' }[p.raw];
  if (kw) return kw;
  const r = /^([a-z]{3}) \*(?:-\*)?-(\d+)\.\.(\d+) (\d{1,2}:\d{2})$/.exec(p.raw), di = r ? DOW.indexOf(r[1]) : -1; // „sobota, ale tylko 1.–20. dnia miesiąca”
  if (di >= 0) return `<span>${DOWFULL[di]}</span> <span data-nt>${r[4]}</span> <span class="mut">(<span data-nt>${r[2]}.–${r[3]}.</span> <span>dnia miesiąca</span>)</span>`;
  return `<span class="mono" data-nt>${esc(s)}</span>`;
}
function schedNext(p, n) {
  if (p.mode === 'raw' || !hm(p.time) || ((p.mode === 'days' || p.mode === 'nth') && !p.days.length) || (p.mode === 'month' && !p.doms.length) || (p.mode === 'nth' && !p.weeks.length)) return [];
  const [h, mi] = p.time.split(':').map(Number), out = [], now = new Date();
  for (let d = 0; d < 800 && out.length < n; d++) {
    const x = new Date(now.getFullYear(), now.getMonth(), now.getDate() + d, h, mi), wd = (x.getDay() + 6) % 7;
    if (x <= now || ((p.mode === 'days' || p.mode === 'nth') && !p.days.includes(wd)) || (p.mode === 'month' && !p.doms.includes(x.getDate())) || (p.mode === 'nth' && !p.weeks.includes(Math.floor((x.getDate() - 1) / 7)))) continue;
    out.push(x);
  }
  return out;
}
const dayWord = x => { const a = new Date(); a.setHours(0, 0, 0, 0); const d = Math.round((new Date(x.getFullYear(), x.getMonth(), x.getDate()) - a) / 864e5); return d === 0 ? '<span>dziś</span>' : d === 1 ? '<span>jutro</span>' : d === -1 ? '<span>wczoraj</span>' : `<span data-nt>${x.toLocaleDateString('pl-PL', { day: '2-digit', month: '2-digit' })}</span>`; };
const whenHTML = ts => { const x = new Date(ts * 1000); return `${dayWord(x)} <span data-nt>${x.toLocaleTimeString('pl-PL', { hour: '2-digit', minute: '2-digit' })}</span>`; };
const bkIds = s => String(s || '').split(/[,; ]+/).filter(Boolean).map(Number).filter(n => n >= 100);
const bkSel = j => j.pool ? 'pool' : +j.all ? (bkIds(j.exclude).length ? 'except' : 'all') : 'pick';
// numery maszyn z zadania kopii jako nazwy (gdy Baldur je zna)
const vmNames = ids => String(ids || '').split(',').map(x => x.trim()).filter(Boolean).map(id => { const m = ((U.mon && U.mon.items) || []).find(i => i.type !== 'node' && String(i.id) === id); return m ? m.name : id; }).join(', ');
const bkPrune = s => { const o = {}; if (s && typeof s === 'object') { for (const k in s) o[k] = String(s[k]); return o; } for (const p of String(s || '').split(',')) { const [k, v] = p.split('='); if (k && v) o[k.trim()] = v.trim(); } return o; };
const BK_KEEP = [['keep-last', 'ostatnie'], ['keep-hourly', 'godzinowe'], ['keep-daily', 'dzienne'], ['keep-weekly', 'tygodniowe'], ['keep-monthly', 'miesięczne'], ['keep-yearly', 'roczne']];
const bkKeepHTML = s => { const p = bkPrune(s); if (p['keep-all']) return '<span>trzyma wszystkie</span>'; const l = BK_KEEP.filter(([k]) => p[k]).map(([k, n]) => `<span>${n}:</span> <span data-nt>${esc(p[k])}</span>`); return l.length ? l.join(' · ') : '<span>bez limitu</span>'; };
const bkCovers = (j, id) => { const s = bkSel(j), ids = bkIds(s === 'pick' ? j.vmid : j.exclude); return s === 'pick' ? ids.includes(id) : s === 'pool' ? false : !ids.includes(id); };
// po jakim czasie kopia jest spóźniona: doba z zapasem dla zadania codziennego, dłużej dla rzadszych
function bkLimit(jobs) {
  let best = 0;
  for (const j of jobs) {
    const p = schedParse(j.schedule);
    let d = 32;
    if (p.mode === 'daily') d = 1;
    else if (p.mode === 'month') { d = 1; const s = p.doms; for (let i = 0; i < s.length; i++) d = Math.max(d, ((s[(i + 1) % s.length] - s[i] + 31) % 31) || 31); }
    else if (p.mode === 'nth') d = p.weeks.length > 1 ? 22 : 36;
    else if (p.mode === 'days') { d = 1; const s = p.days; for (let i = 0; i < s.length; i++) d = Math.max(d, ((s[(i + 1) % s.length] - s[i] + 7) % 7) || 7); }
    const lim = d * 86400 + 12 * 3600;
    if (!best || lim < best) best = lim;
  }
  return best || BK_STALE;
}
// kopie jednej maszyny (karta maszyny i rozwinięty wiersz na ekranie Kopie)
// kopie, które serwer kopii umie sprawdzić; sprawdzona nie ma przycisku, nieudana ma, żeby dało się powtórzyć
const bkPart = x => !+x.size; // kopia bez rozmiaru: jeszcze powstaje albo została przerwana
const bkCanVer = x => !bkPart(x) && !!S.cfg.Pbs && !isView() && /T[\d:]+Z$/.test(x.volid);
function bkVerAll(list, id) { // „Zweryfikuj pozostałe” – wszystkie jeszcze nie sprawdzone kopie maszyny w jednym zadaniu
  const l = list.filter(x => bkCanVer(x) && !(x.verified || (x.verification || {}).state)), v = l.length ? l[0].volid : '', st = x => x.volid.split(':')[0];
  return l.length > 1 ? `<button class="btn sm" data-act="bkVer" data-kind="all" data-id="${esc(id)}" data-v="${esc(v)}" ${U.bkRmBusy ? 'disabled' : ''}>${I('shield', 's')}<span>Zweryfikuj niesprawdzone (${l.filter(x => st(x) === st(l[0])).length})</span></button>` : '';
}
// zbiorcza weryfikacja: po maszynie naraz, kolejkę prowadzi serwer Baldura
const verWait = c => (c && c.list || []).filter(x => bkCanVer(x) && !x.verified);
const verLive = () => (U.tl || []).filter(l => (l.src === 'pbs' || l.src === 'va') && !l.done && /verif/.test(l.src === 'va' ? 'verif' : l.upid));
const verNow = volid => verLive().some(l => l.cj && l.cj.queue.some(q => q.state === 'run' && volid.endsWith('/' + q.key)));
function verBtn(ms, cp) {
  if (isView() || !cp || !S.cfg.Pbs) return '';
  const n = ms.reduce((a, m) => a + verWait(cp[m.vmid]).length, 0);
  return `<button class="btn sm" data-act="verOpen" ${n && !verLive().length ? '' : 'disabled'}>${I('shield', 's')}<span>Zweryfikuj niesprawdzone (${n})</span></button>`;
}
function verModal(m) {
  const n = m.rows.filter(r => m.sel.has(r.id)), sz = n.reduce((a, r) => a + r.size, 0), cnt = n.reduce((a, r) => a + r.n, 0);
  return `<div class="modal-bg" data-key="ver"><section class="modal optwin" role="dialog" aria-modal="true" aria-label="Weryfikacja kopii" style="width:min(560px,100%)"><div class="row owhead"><h2>Weryfikacja kopii</h2><span data-hint="here">Serwer kopii czyta każdą kopię od początku do końca i porównuje sumy kontrolne. Duża maszyna to nawet kilka godzin. Rozmiary są sprzed kompresji.</span><div class="grow"></div><button class="btn sm ico" data-act="close" aria-label="Zamknij" title="Zamknij">${I('x', 's')}</button></div>
    <div class="owbody col" style="gap:0">${m.rows.map(r => `<label class="verrow" data-key="${r.id}"><input type="checkbox" data-act="verSel" data-id="${r.id}" ${m.sel.has(r.id) ? 'checked' : ''}><span class="kind k-${r.kind}" data-nt>${r.kind} ${r.id}</span><b data-nt>${esc(r.name)}</b><span class="mut">${r.n} ${plural(r.n, 'kopia', 'kopie', 'kopii')}</span><span class="mono mut" data-nt>${szFmt(r.size)}</span></label>`).join('')}</div>
    <div class="row owfoot"><span class="mut" style="font-size:13px"><span>razem:</span> <span>${cnt} ${plural(cnt, 'kopia', 'kopie', 'kopii')}</span> · <span data-nt>${szFmt(sz)}</span></span><div class="grow"></div><button class="btn" data-act="close">Anuluj</button><button class="btn start" data-act="verGo" ${n.length ? '' : 'disabled'}>${I('play')}Zweryfikuj</button></div></section></div>`;
}
// okienko zbiorczej weryfikacji: logi kolejnych zadań złożone w jeden, a maszyny czekające jako pastylki
function verAttach(quiet) {
  if (isView() || !S.cfg.Pbs || (U.tl || []).some(l => l.src === 'va' && !l.done)) return;
  call('verifyAllGet').then(v => {
    if (!v || quiet && !v.running) return;
    const l = tlAdd({ upid: 'weryfikacja-' + v.started, src: 'va', title: 'Weryfikacja', lines: [], started: v.started * 1000, logs: {}, va: v }, quiet);
    const poll = () => { if (!U.tl.includes(l)) return; call('verifyAllGet').then(async w => {
      if (!w || w.started !== v.started) { l.done = Date.now(); l.ok = false; l.exit = 'przerwane'; return; }
      l.va = w; l.stop = !!w.stop;
      for (const it of w.items) if (it.upid && !(l.logs[it.upid] || {}).end) { const r = await call('pbsTask', { upid: it.upid }).catch(() => null); if (r) l.logs[it.upid] = { t: logLines(r.log), end: it.state !== 'run' }; }
      l.lines = w.items.flatMap((it, i) => { const t = (l.logs[it.upid] || { t: [] }).t; return (it.err ? t.concat('TASK ERROR: ' + it.err) : t).filter(x => i === w.items.length - 1 || !/: TASK OK$/.test(x)); });
      l.fail = 0;
      if (!w.running) { const bad = w.items.filter(x => x.state === 'err').length; l.done = (w.finished || Date.now() / 1000) * 1000; l.ok = !bad && !w.stop; l.exit = w.stop ? 'przerwane' : bad ? 'są błędy' : 'OK'; if (U.view === 'kopie') { bkLoad(true); if (U.pbs) pbsLoad(true); } }
    }).catch(() => { if (++l.fail > 20) { l.done = Date.now(); l.ok = false; l.exit = 'brak połączenia'; } }).finally(() => { if (U.tl.includes(l)) { render(); if (!l.done) setTimeout(poll, 2500); } }); };
    render(); poll();
  }).catch(() => {});
}
const rsCan = x => !isView() && !!S.cfg.Pve && !bkPart(x) && /backup\/ct\/|vzdump-lxc-/.test(x.volid);
function rsOpen(d) {
  const m = U.modal = { type: 'restore', id: +d.id, name: d.name, volid: d.v, t: +d.t, size: +d.s, ver: d.ver, how: 'new', backup: true, confirm: '' };
  render();
  call('restoreInfo', { id: m.id, key: m.volid }).then(i => {
    m.info = i; m.newId = i.exists ? i.nextid || '' : m.id; m.newName = ((i.name || m.name || 'ct').toLowerCase().replace(/[^a-z0-9-]/g, '-').slice(0, 56) + (i.exists ? '-kopia' : '')).replace(/^-+/, '');
    m.storage = (i.storages.find(s => s.storage === i.storage) || i.storages[0] || {}).storage || '';
  }).catch(e => { m.err = e.message || String(e); }).finally(() => { if (U.modal === m) render(); });
}
function rsModal(m) {
  const i = m.info, over = m.how === 'over', nm = i && i.curName || m.name, when = new Date(m.t * 1000).toLocaleString('pl-PL', { day: '2-digit', month: '2-digit', year: '2-digit', hour: '2-digit', minute: '2-digit' });
  const opt = (v, t, sub, dis) => `<label class="rsopt ${m.how === v ? 'on' : ''} ${dis ? 'dis' : ''}"><input type="radio" name="rshow" data-act="rsHow" data-v="${v}" ${m.how === v ? 'checked' : ''} ${dis || m.busy ? 'disabled' : ''}><span><b>${t}</b><small>${sub}</small></span></label>`;
  const st = i && i.storages.find(s => s.storage === m.storage), ok = i && !m.busy && !busy() && (over ? !i.deny && (!i.curName || (m.confirm || '').trim().toLowerCase() === i.curName.toLowerCase()) : +m.newId >= 100 && (+m.newId !== m.id || !i.exists) && /^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/.test(m.newName || '') && !!m.storage);
  const body = m.err && !i ? '' : !i ? `<div class="mut">${spin} czytam kopię…</div>` : `${!i.exists ? '<div class="mut" style="font-size:13px">Tej maszyny już nie ma. Wróci wyłączona i odłączona od sieci; „Podłącz” jest na jej karcie.</div>' : `<div class="col" style="gap:8px" role="radiogroup">
        ${opt('new', 'Jako nowy kontener', 'Obecny działa dalej. Nowy będzie wyłączony i odłączony od sieci, więc nic się nie zderzy.')}
        ${opt('over', `W miejsce <span data-nt>CT ${m.id} ${esc(nm)}</span>`, i.deny ? esc(i.deny) : 'Wszystko, co zmieniło się po tej kopii, zniknie.', !!i.deny)}</div>`}
      ${over ? `<label class="switch"><input type="checkbox" data-act="rsBk" ${m.backup ? 'checked' : ''} ${m.busy ? 'disabled' : ''}> Najpierw kopia obecnego stanu</label>
        ${m.backup ? '' : '<div class="banner badb">Bez niej nie będzie do czego wrócić, gdyby przywracanie się nie udało.</div>'}
        ${i.snaps ? '<div class="banner">Migawki tego kontenera zostaną usunięte.</div>' : ''}
        ${i.curName ? `<div class="field"><label for="rs-c"><span>Wpisz nazwę, żeby potwierdzić:</span> <b class="mono" data-nt>${esc(i.curName)}</b></label><input id="rs-c" class="inp mono" data-act="mval" data-k="confirm" value="${esc(m.confirm)}" autocomplete="off" spellcheck="false" autocapitalize="off"></div>` : ''}`
      : `<div class="rsform"><div class="field"><label for="rs-id">Numer</label><input id="rs-id" class="inp mono" inputmode="numeric" data-act="mval" data-k="newId" value="${esc(m.newId)}" autocomplete="off"></div>
        <div class="field"><label for="rs-n">Nazwa</label><input id="rs-n" class="inp mono" data-act="mval" data-k="newName" value="${esc(m.newName)}" maxlength="63" autocomplete="off" spellcheck="false" autocapitalize="off"></div>
        <div class="field"><label for="rs-s">Magazyn</label><select id="rs-s" class="inp" data-act="mval" data-k="storage">${i.storages.map(s => `<option value="${esc(s.storage)}" ${s.storage === m.storage ? 'selected' : ''} data-nt>${esc(s.storage)}${s.avail ? ' · ' + tb(s.avail) : ''}</option>`).join('')}</select>${st && st.avail ? '<small>obok nazwy wolne miejsce</small>' : ''}</div></div>`}
      ${i.skipped.length ? `<div class="banner warnb"><span><span>W kopii nie ma danych z:</span> <b class="mono" data-nt>${esc(i.skipped.join(', '))}</b></span></div>` : ''}
      ${i.binds.length ? `<div class="mut" style="font-size:12.5px"><span>${over ? 'Katalogi z hosta zostają, jak były:' : 'Bez katalogów z hosta, żeby nie zmieniać tych samych plików:'}</span> <span class="mono" data-nt>${esc(i.binds.join(', '))}</span></div>` : ''}`;
  return `<div class="modal-bg" data-key="rs"><section class="modal optwin" role="dialog" aria-modal="true" aria-label="Przywróć kopię" style="width:min(600px,100%)"><div class="row owhead"><h2>Przywróć kopię</h2><div class="grow"></div><button class="btn sm ico" data-act="close" aria-label="Zamknij" title="Zamknij">${I('x', 's')}</button></div>
    <div class="owbody col" style="gap:14px"><div class="row" style="gap:8px"><b data-nt>${esc(m.name || '')}</b><span class="mut" data-nt>${when} · ${szFmt(m.size)}</span>${m.ver === 'ok' ? `<span class="pill ok">${I('check')}zweryfikowany</span>` : m.ver ? `<span class="pill bad">${I('x')}błąd weryfikacji</span>` : ''}</div>${body}${m.err ? `<div class="banner badb">${esc(m.err)}</div>` : ''}</div>
    <div class="row owfoot"><div class="grow"></div><button class="btn" data-act="close">Anuluj</button><button class="btn ${over ? 'danger' : 'start'}" data-act="rsGo" ${ok ? '' : 'disabled'}>${m.busy ? spin : I('rot')}${over ? 'Nadpisz i przywróć' : 'Przywróć'}</button></div></section></div>`;
}
function rsGo() {
  const m = U.modal; if (!m || m.type !== 'restore' || m.busy) return;
  m.busy = true; m.err = ''; render();
  rawCall('restore', { restore: { id: m.id, volid: m.volid, replace: m.how === 'over', newId: +m.newId || 0, name: m.newName || '', storage: m.storage || '', backup: m.backup, confirm: m.confirm || '' } })
    .then(() => { if (U.modal === m) U.modal = null; U.dockMin = false; render(); }).catch(e => { m.busy = false; m.err = e.message || String(e); render(); });
}
// kopie maszyn, których już nie ma: nazwa z notatki kopii
function bkGone() {
  const b = U.bk || {}, res = (b.plan && b.plan.res) || [], cp = b.copies && b.copies.copies;
  if (!cp || !res.length || (b.plan.errors || {}).res) return []; // bez pełnej listy maszyn każda wyglądałaby na usuniętą
  const have = new Set(res.map(x => +x.vmid));
  return Object.entries(cp).filter(([id, c]) => !have.has(+id) && (c.list || []).length).map(([id, c]) => {
    const note = (c.list.find(x => (x.notes || '').trim()) || {}).notes || '';
    return { id: +id, c, kind: /backup\/vm\/|vzdump-qemu-/.test(c.list[0].volid) ? 'VM' : 'CT', name: note.split('\n')[0].replace(new RegExp('[\\s,(]*\\b' + id + '\\b.*$'), '').trim().slice(0, 60), sum: c.list.reduce((a, x) => a + (x.size || 0), 0) };
  }).sort((a, b) => a.id - b.id);
}
function bkGoneCard() {
  const l = bkGone(); if (!l.length) return '';
  return `<section class="card col bkgone" data-key="gone"><div class="row"><div class="lab">Kopie po usuniętych maszynach</div><span data-hint="here">Tych maszyn nie ma już w Proxmoxie, zostały po nich same kopie. Zadania kopii już ich nie sprzątają, więc leżą, dopóki ich nie usuniesz albo nie zrobi tego serwer kopii.</span></div>
      <table class="tbl phc"><thead><tr><th style="width:80px"></th><th>Maszyna</th><th>Ostatnia kopia</th><th>Rozmiar</th><th>Kopii</th><th></th></tr></thead><tbody>${l.map(g => { const { id, c } = g, op = !!(U.bkRow || {})[id], free = c.list.filter(x => !x.protected).length;
      return `<tr data-key="g${id}" class="rowclick ${op ? 'ropen' : ''}" data-act="bkRow" data-id="${id}" tabindex="0" aria-expanded="${op}" title="Kliknij, żeby zobaczyć kopie"><td><span class="kind k-${g.kind}">${g.kind} ${id}</span></td><td><b data-nt>${esc(g.name || '–')}</b> <span class="rchev">${I(op ? 'chevl' : 'chevr', 's')}</span></td><td>${whenHTML(c.last)}</td><td class="mono" data-nt>${szFmt(c.size)}</td><td class="mono"><span class="phx">${c.count}</span><span class="phl">${c.count} ${plural(c.count, 'kopia', 'kopie', 'kopii')}</span></td>
        <td style="text-align:right">${isView() ? '' : `<button class="btn sm danger" data-act="bkPurge" data-id="${id}" ${free && !U.bkRmBusy ? '' : 'disabled'}>${I('trash', 's')}Usuń wszystkie…</button>`}</td></tr>${op ? `<tr class="rowdet bkdet" data-key="gd${id}"><td colspan="6">${(v => v ? `<div class="row" style="justify-content:flex-end;margin-bottom:8px">${v}</div>` : '')(bkVerAll(c.list, id))}${bkCopyRows(c.list, id, g.name)}</td></tr>` : ''}`; }).join('')}</tbody></table></section>`;
}
function bkPurgeModal(m) {
  const g = bkGone().find(x => x.id === m.id), l = g ? g.c.list.filter(x => !x.protected) : [], key = g && g.name || String(m.id), prot = g ? g.c.list.length - l.length : 0;
  const day = t => new Date(t * 1000).toLocaleDateString('pl-PL', { day: '2-digit', month: '2-digit', year: 'numeric' });
  return `<div class="modal-bg" data-key="bkpurge"><section class="modal" role="dialog" aria-modal="true" aria-label="Usuń kopie" style="max-width:520px"><h2><span>Usunąć kopie</span> <span data-nt>${esc((g ? g.kind + ' ' : '') + m.id + ' ' + (g && g.name || ''))}</span>?</h2>
    <div class="col" style="gap:12px;font-size:13.5px">${m.busy ? `<div>${spin} <span>usuwam:</span> <span class="mono" data-nt>${m.done} / ${m.all}</span></div>` : l.length ? `<div><b>${l.length} ${plural(l.length, 'kopia', 'kopie', 'kopii')}</b> <span class="mut" data-nt>· ${l.length > 1 ? day(l[l.length - 1].ctime) + ' – ' : ''}${day(l[0].ctime)}</span></div>
      <div class="banner badb">Tej maszyny już nie ma, więc bez kopii nie da się jej odtworzyć.</div>
      ${prot ? `<div class="mut" style="font-size:12.5px">Chronione kopie zostaną: ${prot}</div>` : ''}
      <div class="mut" style="font-size:12.5px">Miejsce w magazynie zwolni się po najbliższym zwalnianiu miejsca na serwerze kopii.</div>
      <div class="field"><label for="bp-c"><span>${g && g.name ? 'Wpisz nazwę, żeby potwierdzić:' : 'Wpisz numer, żeby potwierdzić:'}</span> <b class="mono" data-nt>${esc(key)}</b></label><input id="bp-c" class="inp mono" data-act="mval" data-k="confirm" value="${esc(m.confirm)}" autocomplete="off" spellcheck="false" autocapitalize="off"></div>` : '<div class="mut">Nie ma tu kopii do usunięcia.</div>'}${m.err ? `<div class="banner badb">${esc(m.err)}</div>` : ''}</div>
    <div class="row" style="justify-content:flex-end"><button class="btn" data-act="close">${m.busy ? 'Zamknij' : 'Anuluj'}</button><button class="btn danger" data-act="bkPurgeOk" ${l.length && !m.busy && m.confirm.trim().toLowerCase() === key.toLowerCase() ? '' : 'disabled'}>${m.busy ? spin : I('trash')}Usuń kopie</button></div></section></div>`;
}
// po cztery naraz: widać postęp, a długie usuwanie nie wpada w limit czasu reverse proxy
async function bkPurgeGo() {
  const m = U.modal, g = m && bkGone().find(x => x.id === m.id); if (!g || m.busy) return;
  const l = g.c.list.filter(x => !x.protected).map(x => x.volid);
  Object.assign(m, { busy: true, err: '', done: 0, all: l.length }); U.bkRmBusy = true; render();
  try {
    for (let i = 0; i < l.length; i += 4) {
      const r = await rawCall('backupPurge', { id: m.id, keys: l.slice(i, i + 4) });
      const gone = l.slice(i, i + r.n); m.done += r.n;
      g.c.list = g.c.list.filter(x => !gone.includes(x.volid)); g.c.count = g.c.list.length;
      if (r.err) throw new Error(r.err);
      render();
    }
    if (U.modal === m) U.modal = null;
    toast('Kopie usunięte ✓', true);
  } catch (e) { if (U.modal === m) m.err = e.message || String(e); else toast(e.message || String(e)); }
  m.busy = false; U.bkRmBusy = false; render(); setTimeout(() => { if (U.view === 'kopie') bkLoad(true); }, 1500);
}
function bkCopyRows(list, id, name) {
  const at = `data-id="${esc(id)}" data-name="${esc(name || '')}"`, dis = U.bkRmBusy ? 'disabled' : '', busyBk = ['lxc', 'qemu'].some(k => (pendingFor({ kind: k, id }) || {}).label === ACT_LABEL.backup);
  const now = x => bkPart(x) && busyBk;
  return `<div class="lgrid bkcopies">${list.map(x => `<div class="lrow" data-key="b${esc(x.volid)}"><span>${new Date(x.ctime * 1000).toLocaleString('pl-PL', { day: '2-digit', month: '2-digit', year: '2-digit', hour: '2-digit', minute: '2-digit' })}</span><span class="mono mut" style="text-align:right">${bkPart(x) ? '–' : szFmt(x.size)}</span><span class="row" style="gap:6px;flex-wrap:nowrap">${now(x) ? `<span class="pill acc">${spin}trwa</span>` : bkPart(x) ? '<span class="pill bad">niedokończona</span>' : ''}${x.verified === 'ok' ? `<span class="pill ok" title="zweryfikowany" aria-label="zweryfikowany">${I('check')}</span>` : x.verified ? `<span class="pill bad" title="błąd weryfikacji" aria-label="błąd weryfikacji">${I('x')}</span>` : ''}${x.protected && isView() ? `<span class="pill acc" title="chroniony" aria-label="chroniony">${I('lock')}</span>` : ''}</span><span class="mut" style="white-space:nowrap;overflow:hidden;text-overflow:ellipsis" title="${esc(x.notes || '')}">${esc(x.notes || '')}</span><span class="row" style="gap:6px;flex-wrap:nowrap;justify-content:flex-end">${verNow(x.volid) ? `<span class="btn sm ico verspin" title="sprawdza się">${spin}</span>` : bkCanVer(x) && x.verified !== 'ok' ? `<button class="btn sm ico" data-act="bkVer" ${at} data-v="${esc(x.volid)}" title="Zweryfikuj" aria-label="Zweryfikuj" ${dis}>${I('shield', 's')}</button>` : ''}${rsCan(x) ? `<button class="btn sm rsbtn" data-act="rsOpen" ${at} data-v="${esc(x.volid)}" data-t="${x.ctime}" data-s="${x.size || 0}" data-ver="${esc(x.verified || '')}" title="Przywróć…" aria-label="Przywróć…">${I('rot', 's')}<span>Przywróć…</span></button>` : ''}${bkPart(x) || isView() ? '' : `<button class="btn sm ico ${x.protected ? 'on' : ''}" data-act="bkProt" ${at} data-v="${esc(x.volid)}" data-on="${x.protected ? '' : 1}" title="${x.protected ? 'Zdejmij ochronę' : 'Chroń przed usunięciem'}" aria-label="${x.protected ? 'Zdejmij ochronę' : 'Chroń przed usunięciem'}" ${dis}>${I('lock', 's')}</button>`}${x.protected || now(x) ? `<span class="btn sm ico" style="visibility:hidden" aria-hidden="true">${I('trash', 's')}</span>` : `<button class="btn sm ico danger" title="Usuń" aria-label="Usuń" data-act="bkRm" ${at} data-v="${esc(x.volid)}" data-t="${x.ctime}" data-s="${x.size || 0}" ${dis}>${I('trash', 's')}</button>`}</span></div>`).join('')}</div>`;
}
const bkMach = () => ((U.bk && U.bk.plan && U.bk.plan.res) || []).filter(x => !+x.template && +x.vmid).sort((a, b) => a.vmid - b.vmid);
function bkLoad(quiet) {
  const b = U.bk = U.bk || {};
  if (b.loading) return;
  b.loading = true; b.at = Date.now();
  if (!quiet) render();
  call('backupInfo', { act: 'plan' }).then(p => { b.plan = p; b.err = ''; const run = (p.tasks || []).find(t => !t.endtime); if (run && !(U.tl || []).some(l => l.src === 'bk' && (l.upid === (run.upid || '') || !l.j || l.j.running))) bkLive(run.upid || '', '', true); }).catch(e => { b.err = e.message || String(e); }).finally(() => { b.loading = false; render(); });
  if (!b.cLoading) { b.cLoading = true; call('backupInfo', { act: 'copies' }).then(c => { b.copies = c; }).catch(() => { b.copies = b.copies || { copies: {}, failed: ['?'] }; }).finally(() => { b.cLoading = false; render(); }); }
}
// sprawy, z których bierze się licznik przy „Kopie”
const bkWarnBox = src => { const l = ((S.bkWarn || {}).list || []).filter(x => x.src === src); return l.length ? `<section class="card col bkwarn"><div class="lab">Wymagają uwagi</div>${l.map((x, i) => `<div class="row" style="gap:10px" data-key="w${esc(x.key || i)}"><span style="white-space:normal">${esc(x.text)}</span>${x.at ? `<span class="mut" style="font-size:12.5px">${whenHTML(x.at)}</span>` : ''}<div class="grow"></div><button class="btn sm" data-act="bkSeen" data-k="${esc(x.key || '')}" title="Zdejmij z licznika; następne niepowodzenie pokaże się jako nowe">Widziałem</button></div>`).join('')}</section>` : ''; };
const bkRunning = () => ((U.bk && U.bk.plan && U.bk.plan.tasks) || []).some(x => !x.endtime);
function viewKopie() {
  const b = U.bk || {}, hasPbs = !!S.cfg.Pbs, w = S.bkWarn || {};
  const tabs = hasPbs && hasAPI() ? `<div class="seg bktabs"><button class="${U.bkTab === 'pbs' ? '' : 'on'}" data-act="bkTab" data-v="m">Maszyny</button><button class="${U.bkTab === 'pbs' ? 'on' : ''}" data-act="bkTab" data-v="pbs">Serwer kopii${w.pbs ? ` <span class="badge sec" data-nt>${w.pbs}</span>` : ''}</button></div>` : '';
  if (hasPbs && (U.bkTab === 'pbs' || !hasAPI())) return viewPbs(tabs);
  if (!hasAPI()) return `<div class="top"><h1>Kopie zapasowe</h1></div><div class="card empty">${isView() ? 'Ten ekran potrzebuje API Proxmoxa.' : 'Ten ekran potrzebuje API Proxmoxa – wpisz adres i token w Ustawieniach.'}</div>`;
  if (!b.plan && !b.loading && !b.err) { setTimeout(bkLoad, 0); setTimeout(() => verAttach(true), 0); }
  const top = more => `<div class="top"><h1>Kopie zapasowe</h1>${tabs}${more || ''}<div class="grow"></div><button class="btn" data-act="bkReload" ${b.loading ? 'disabled' : ''}>${b.loading ? spin : I('rot')}Odśwież</button></div>`;
  if (!b.plan) return top() + (b.err ? `<div class="banner badb">${esc(b.err)}</div>` : `<div class="card empty">${spin} czytam zadania kopii z Proxmoxa…</div>`);
  const p = b.plan, jobs = p.jobs || [], ms = bkMach(), cp = b.copies ? b.copies.copies || {} : null, now = Date.now() / 1000;
  const nb = new Set((p.notbacked || []).map(x => +x.vmid));
  const cover = id => jobs.filter(j => +j.enabled && bkCovers(j, id));
  const state = m => { const c = cp && cp[m.vmid]; return !cp ? '' : !c ? 'none' : now - c.last > bkLimit(cover(+m.vmid)) ? 'stale' : 'ok'; };
  const att = cp ? ms.filter(m => state(m) !== 'ok' || nb.has(+m.vmid)).length : 0;
  const last = cp ? Math.max(0, ...Object.values(cp).map(c => c.last)) : 0;
  const nx = jobs.filter(j => +j.enabled && +j['next-run']).map(j => +j['next-run']).sort((x, y) => x - y)[0];
  const sto = (p.storage || []).find(s => s.storage === (S.cfg.BackupSto || 'pbs')) || (p.storage || [])[0];
  const none = cp ? ms.filter(m => state(m) === 'none' || nb.has(+m.vmid)).length : 0;
  const wait = `<span class="mut">${spin}</span>`;
  const running = (U.tl || []).some(l => l.src === 'bk' && l.j && l.j.running) || (p.tasks || []).some(t => !t.endtime); // jedna kopia naraz: przyciski czekają
  const jobName = j => `${schedHTML(j.schedule)}${j.comment ? ` <span class="mut" style="font-weight:400" data-nt>· ${esc(j.comment)}</span>` : ''}`;
  const names = ids => ids.map(id => { const m = ms.find(x => +x.vmid === id); return m ? esc(m.name) : id; }).join(', ');
  const what = j => { const s = bkSel(j), ids = bkIds(s === 'pick' ? j.vmid : j.exclude); return s === 'pool' ? `<span>pula</span> <span data-nt>${esc(j.pool)}</span>` : s === 'all' ? '<span>wszystkie maszyny</span>' : s === 'except' ? `<span>wszystkie maszyny</span> <span class="mut">· <span>poza</span> <span data-nt>${names(ids)}</span></span>` : `<span data-nt>${names(ids)}</span>`; };
  const jobRow = j => { const on = !!+j.enabled; return `<div class="lrow bkjob${on ? '' : ' off'}" data-key="j${esc(j.id)}">
      <span>${isView() ? '' : `<label class="switch" title="${on ? 'Wyłącz zadanie' : 'Włącz zadanie'}"><input type="checkbox" data-act="bkToggle" data-k="${esc(j.id)}" ${on ? 'checked' : ''} ${b.busy ? 'disabled' : ''}></label>`}</span>
      <b>${jobName(j)}</b><span style="white-space:normal">${what(j)}</span><span class="pill ghost" data-nt>${esc(j.storage || '?')}</span><span class="mut" style="white-space:normal">${bkKeepHTML(j['prune-backups'])}</span>
      <span class="mut">${on ? (+j['next-run'] ? whenHTML(+j['next-run']) : '') : '<span>wyłączone</span>'}</span>
      <span class="row" style="gap:6px;flex-wrap:nowrap;justify-content:flex-end"><button class="btn sm" data-act="bkEdit" data-k="${esc(j.id)}">Edytuj…</button><button class="btn sm start" data-act="bkRun" data-k="${esc(j.id)}" ${on && !b.busy && !running ? '' : 'disabled'} ${running ? 'title="Trwa kopia – poczekaj, aż się skończy."' : ''}>${I('play', 's')}Uruchom teraz</button></span></div>`; };
  const mrow = m => {
    const id = +m.vmid, c = cp && cp[id], st = state(m), mine = cover(id), kind = m.type === 'qemu' ? 'VM' : 'CT';
    const ver = !c ? '' : c.verified === 'ok' ? '<span class="pill ok">zweryfikowana</span>' : c.verified === 'failed' ? '<span class="pill bad">błąd weryfikacji</span>' : '';
    const op = !!(c && c.list && (U.bkRow || {})[id]);
    return `<tr data-key="m${id}" class="${c ? 'rowclick' : ''} ${op ? 'ropen' : ''}" ${c ? `data-act="bkRow" data-id="${id}" tabindex="0" aria-expanded="${op}" title="Kliknij, żeby zobaczyć kopie"` : ''}><td><span class="kind k-${kind}">${kind} ${id}</span></td><td><b data-nt>${esc(m.name || '')}</b>${c ? ` <span class="rchev">${I(op ? 'chevl' : 'chevr', 's')}</span>` : ''}</td>
      <td style="white-space:normal">${!cp ? wait : !c ? '<span class="bad">brak kopii</span>' : `<span class="${st === 'stale' ? 'sec' : ''}" title="${esc(new Date(c.last * 1000).toLocaleString('pl-PL'))}">${whenHTML(c.last)}</span> ${st === 'stale' ? '<span class="pill sec" title="Od ostatniej kopii minęło więcej, niż wynika z harmonogramu tej maszyny.">spóźniona</span>' : ver}`}</td>
      <td class="mono">${c ? szFmt(c.size) : '–'}</td><td class="mono"><span class="phx">${c ? c.count : cp ? 0 : ''}</span>${c ? `<span class="phl">${c.count} ${plural(c.count, 'kopia', 'kopie', 'kopii')}</span>` : ''}</td>
      <td style="white-space:normal">${nb.has(id) || !mine.length ? '<span class="pill bad">w żadnym zadaniu</span>' : schedHTML(mine[0].schedule) + (mine.length > 1 ? ` <span class="mut" data-nt>+${mine.length - 1}</span>` : '')}</td>
      <td style="text-align:right">${nb.has(id) && jobs.length ? `<button class="btn sm" data-act="bkAdd" data-id="${id}">Dodaj do zadania…</button>` : `<button class="btn sm" data-act="bkOne" data-id="${id}" data-kind="${esc(m.type)}" data-name="${esc(m.name || '')}" ${b.busy || running ? 'disabled' : ''} ${running ? 'title="Trwa kopia – poczekaj, aż się skończy."' : ''}>Zrób kopię</button>`}</td></tr>${op ? `<tr class="rowdet bkdet" data-key="md${id}"><td colspan="7">${(v => v ? `<div class="row" style="justify-content:flex-end;margin-bottom:8px">${v}</div>` : '')(bkVerAll(c.list, id))}${bkCopyRows(c.list, id, m.name)}</td></tr>` : ''}`; };
  const trow = x => { const run = !x.endtime, ok = /^OK/.test(x.status || ''), m = ms.find(y => String(y.vmid) === String(x.id)), s = x.endtime - x.starttime;
    return `<tr data-key="t${x.starttime}${esc(x.id || '')}"><td>${run ? `<span class="pill acc">${spin}trwa</span>` : ok ? `<span class="pill ok">${I('check')}OK</span>` : /interrupted/.test(x.status || '') ? '<span class="pill ghost">przerwana</span>' : '<span class="pill bad">błąd</span>'}</td><td><b>${x.id && !/,/.test(x.id) ? `<span data-nt>${esc(m ? m.name : x.id)}</span>${m ? '' : ' <span class="mut" style="font-weight:400">(usunięta)</span>'}` : '<span>zadanie kopii</span>'}</b></td><td>${whenHTML(+x.starttime)}</td><td class="mono" data-nt>${run ? '' : s < 90 ? Math.max(1, s) + ' s' : Math.round(s / 60) + ' min'}</td><td style="text-align:right">${x.upid ? `<button class="btn sm" data-act="bkLog" data-upid="${esc(x.upid)}" data-t="${esc(x.id && !/,/.test(x.id) ? (m ? m.name : x.id) : '')}">Log</button>` : ''}</td></tr>`; };
  const attn = Math.max(att, w.pve || 0);
  return top(cp ? (attn ? `<span class="pill sec"><span>wymagają uwagi:</span> <span data-nt>${attn}</span></span>` : `<span class="pill ok">${I('check')}wszystkie maszyny mają świeżą kopię</span>`) : '') + `
    ${bkWarnBox('pve')}${b.err ? `<div class="banner badb">${esc(b.err)}</div>` : ''}${b.copies && (b.copies.failed || []).length ? `<div class="banner"><span><span>Nie udało się odczytać kopii z magazynu:</span> <span data-nt>${esc(b.copies.failed.join(', '))}</span></span></div>` : ''}
    <section class="tiles bktiles" aria-label="Podsumowanie">
      <div class="card tile"><div class="ti">${I('save')}</div><div><div class="lab">Ostatnia kopia</div><div class="v sm">${!cp ? wait : last ? whenHTML(last) : '–'}</div></div></div>
      <div class="card tile"><div class="ti">${I('play')}</div><div><div class="lab">Następna</div><div class="v sm">${nx ? whenHTML(nx) : '–'}</div></div></div>
      <div class="card tile ${none ? 'warn' : ''}"><div class="ti">${I('shield')}</div><div><div class="lab ${none ? 'sec' : ''}">Bez kopii</div><div class="v ${none ? 'sec' : cp ? 'ok' : ''}">${cp ? none : wait}</div></div></div>
      <div class="card tile"><div class="ti">${I('archive')}</div><div><div class="lab"><span>Miejsce na</span> <span data-nt>${esc(sto ? sto.storage : '?')}</span></div><div class="v" data-nt>${sto && +sto.total ? `${Math.round(sto.used / sto.total * 100)}% <small>${((a, b) => a.split(' ')[1] === b.split(' ')[1] ? a.split(' ')[0] + ' / ' + b : a + ' / ' + b)(tb(sto.used), tb(sto.total))}</small>` : '–'}</div></div></div>
    </section>
    <section class="card col"><div class="row"><div class="lab">Harmonogram</div>${isView() ? '' : '<span data-hint="here">Te same zadania co w Proxmoxie: Centrum danych → Kopia zapasowa.</span>'}<div class="grow"></div><button class="btn sm" data-act="bkNew" ${b.busy ? 'disabled' : ''}>${I('plus', 's')}Nowe zadanie…</button></div>
      ${(n => n && !isView() ? `<div class="banner info"><span>Kopie z niektórych zadań nie mają nazwy maszyny.</span><span data-hint="here">Baldur dopisze do tych zadań szablon notatki z nazwą i numerem maszyny, taki sam, jaki można ustawić w Proxmoxie. Dotyczy następnych kopii.</span><div class="grow"></div><button class="btn sm go" data-act="bkNames" ${b.names ? 'disabled' : ''}>${b.names ? spin : I('check', 's')}Dodaj nazwy (${n})</button></div>` : '')(jobs.filter(j => !j['notes-template']).length)}
      ${jobs.length ? `<div class="lgrid bkjobs">${jobs.map(jobRow).join('')}</div>` : '<div class="mut" style="font-size:13px">W Proxmoxie nie ma jeszcze żadnego zadania kopii.</div>'}</section>
    <div class="grid2 bkgrid"><section class="card col"><div class="row"><div class="lab">Maszyny</div><div class="grow"></div>${verBtn(ms, cp)}</div>
      <table class="tbl phc"><thead><tr><th style="width:80px"></th><th>Maszyna</th><th>Ostatnia kopia</th><th>Rozmiar</th><th>Kopii</th><th>Zadanie</th><th></th></tr></thead><tbody>${ms.map(mrow).join('')}</tbody></table></section>
      <section class="card col"><div class="lab">Ostatnie przebiegi</div>
        ${(p.tasks || []).length ? `<table class="tbl phc"><thead><tr><th style="width:80px">Wynik</th><th>Co</th><th>Kiedy</th><th>Trwało</th><th></th></tr></thead><tbody>${p.tasks.slice(0, 12).map(trow).join('')}</tbody></table>` : '<div class="mut" style="font-size:13px">brak przebiegów</div>'}</section></div>${bkGoneCard()}`;
}
// kopia na żywo w okienku na dole (to samo co przy aktualizacji); found = wykryta na liście zadań, a nie uruchomiona stąd
function bkLive(upid, titleHTML, found) {
  const l = tlAdd({ upid, src: 'bk', titleHTML: titleHTML || '' }, found);
  render();
  const poll = () => { if (!U.tl.includes(l)) return; call('backupLive', { upid }).then(j => {
    if (!j) { if (l.j) l.j.running = false; else dockDrop(l.k, true); return; }
    l.j = j; l.fail = 0; if (!j.running) l.stop = false;
  }).catch(() => { l.fail++; }).finally(() => { if (!U.tl.includes(l)) return; render(); if (!l.j || l.j.running) { l.seen = !!l.j; if (l.fail < 15) setTimeout(poll, 2000); } else if (l.seen) { if (U.view === 'kopie') bkLoad(true); (U.gone = U.gone || {})[upid] = 1; U.monAt = 0; monPoll(true); if (U.view === 'maszyna' && U.guest) guestLoad(['info', 'backups'], true); if (!l.j.ok && S.cfg.Pbs && !isView()) pbsLoad(true); } }); };
  poll();
  return l;
}
// log zadania Proxmoxa albo serwera kopii (UPID) w tym samym okienku – na żywo, dopóki trwa
function bkLogOpen(upid, title, pbs) {
  const l = tlAdd({ upid, src: pbs ? 'pbs' : 'pve', title, lines: [], started: upidTime(upid, pbs) * 1000 });
  const poll = () => { if (!U.tl.includes(l)) return; call(pbs ? 'pbsTask' : 'task', { upid }).then(r => {
    const s = r.status || {};
    l.lines = logLines(r.log); l.fail = 0;
    if (s.starttime) l.started = s.starttime * 1000;
    if (s.status === 'stopped') {
      l.exit = s.exitstatus || ''; l.ok = /^(OK|WARNINGS)/.test(l.exit); l.done = (s.endtime || logEnd(l.lines, l.started / 1000) || Date.now() / 1000) * 1000; l.stop = false;
      if (l.seen) { if (pbs && (U.pbs || U.view === 'kopie')) pbsLoad(true); if (U.view === 'maszyna' && U.guest) guestLoad(['backups'], true); else if (U.view === 'kopie') bkLoad(true); }
    } else l.seen = true;
  }).catch(e => { if (++l.fail >= 5 || !l.seen) { l.done = Date.now(); l.ok = false; l.exit = e.message || String(e); } }).finally(() => { if (U.tl.includes(l)) { render(); if (!l.done) setTimeout(poll, 2000); } }); };
  render(); poll();
}
const logLines = l => (l || []).map(x => x.t).filter(x => x != null && x !== 'no content');
// czas startu jest szesnastkowo w numerze zadania: w Proxmoxie w piątym polu, w serwerze kopii w szóstym
function upidTime(u, pbs) { const t = parseInt(String(u).split(':')[pbs ? 5 : 4], 16), now = Date.now() / 1000; return t > 1e9 && t < now + 86400 ? t : now; }
const PLT = /^(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:Z|[+-]\d\d:\d\d)): ?/;
function logEnd(lines, from) { for (let i = lines.length - 1; i >= 0; i--) { const m = PLT.exec(lines[i]); if (m) return Math.max(from, Date.parse(m[1]) / 1000); } return 0; }
// ---- wspólne okienko: zadanie Baldura, kopie na żywo i zadania Proxmoxa
const tlOf = k => (U.tl || []).find(l => l.k === k);
function tlAdd(l, quiet) {
  l.k = l.upid || 'bk'; l.fail = 0; l.j = null;
  U.tl = (U.tl || []).filter(x => x.k !== l.k && (x.src === 'bk' ? !x.j || x.j.running : !x.done)); // obejrzany log ustępuje następnemu
  U.tl.push(l);
  if (quiet) dockQuiet(); else { U.dockSel = l.k; U.dockMin = false; }
  return l;
}
// zadanie znalezione, a nie uruchomione tutaj: na telefonie okienko zostaje zwinięte, chyba że przed odświeżeniem było rozwinięte
function dockQuiet() { let o = ''; try { o = sessionStorage.getItem('baldur-dock'); } catch (_) {} if (isPhone() && !U.dockHad) U.dockMin = o !== '1'; }
function dockDrop(k, gone) { // zamknięte okienko można przywrócić przyciskiem „Log”
  const t = tlOf(k) || (U.ptasks || {})[k];
  if (t && !gone && (t.done || t.j && !t.j.running)) U.lastTask = t;
  U.tl = (U.tl || []).filter(x => x.k !== k);
  if (U.ptasks) delete U.ptasks[k];
  if (U.dockSel === k) U.dockSel = '';
  render();
}
function keepTask() { const t = (U.ptasks || {})[U.dockSel]; if (t) t.keep = true; }
function dockList(dj) {
  const out = dj ? [{ k: 'job', j: dj }] : [];
  for (const l of U.tl || []) { const j = l.src === 'bk' ? bkJobOf(l) : l.src === 'up' ? putJobOf(l) : taskJob(l); if (j) out.push({ k: l.k, j }); }
  for (const t of Object.values(U.ptasks || {})) out.push({ k: t.upid, j: taskJob(t) });
  if (U.cl) out.push({ k: 'clog', j: { title: T('Logi:') + ' ' + U.cl.name, started: U.cl.started } });
  return out;
}
const lastJob = () => S.job && S.job.kind !== 'key' && S.job.kind !== 'prepare' ? S.job : null;
const dockOn = () => { const j = !U.jobShown && jobVisible(); return !!(j && (j.running || U.openJob || j.kind !== 'check') || (U.tl || []).length || Object.keys(U.ptasks || {}).length || U.cl); };
// „Log”: chowa okienko, a schowane przywraca z ostatnim zadaniem
function logTog() {
  if (dockOn()) {
    const j = jobVisible(), run = !!U.cl || j && j.running || (U.tl || []).some(l => l.src === 'bk' ? l.j && l.j.running : !l.done) || Object.values(U.ptasks || {}).some(t => !t.done);
    if (run) U.dockMin = !U.dockMin; // trwające tylko się zwija
    else { const t = (U.tl || []).find(l => l.k === U.dockSel) || (U.ptasks || {})[U.dockSel]; U.lastTask = t || null; U.tl = []; U.ptasks = {}; U.openJob = false; if (S.job) U.hideJob = S.job.id; }
    return render();
  }
  const t = U.lastTask, j = lastJob(), end = t ? (t.done || (t.j && t.j.finished || 0) * 1000) : 0;
  U.dockMin = false;
  if (t && !(j && j.finished * 1000 > end)) { t.keep = true; if (t.src) U.tl = [t]; else (U.ptasks = U.ptasks || {})[t.upid] = t; U.dockSel = t.k || t.upid; }
  else if (j) { U.openJob = true; U.hideJob = 0; U.dockSel = 'job'; }
  render();
}
const logBtn = cls => U.lastTask || lastJob() || dockOn() ? `<button class="btn ${cls || ''} ${dockOn() && !U.dockMin ? 'on' : ''}" data-act="logTog" title="Przebieg ostatniego zadania" aria-label="Log" aria-pressed="${dockOn() && !U.dockMin}">${I('file')}${cls ? '' : 'Log'}</button>` : '';
function bkJobOf(l) {
  if (!l.j) return null;
  const j = l.j, ms = bkMach();
  j.title = 'Kopia zapasowa'; j.titleHTML = `<span>Kopia</span>${l.titleHTML ? ': ' + l.titleHTML : ''}`; j.stop = !!l.stop && j.running;
  const rq = j.running && j.queue.find(q => q.state === 'run'), pm = rq && /(\d{1,3})% \(/.exec((rq.log || []).slice(-4).reverse().find(x => /\d% \(/.test(x)) || '');
  if (pm) { j.now = Math.min(100, +pm[1]); j.pct = (j.queue.filter(q => q.state !== 'wait' && q.state !== 'run').length + j.now / 100) / j.queue.length; }
  for (const q of j.queue) { const m = ms.find(x => String(x.vmid) === q.id); const mi = !m && U.mon && U.mon.items.find(x => x.type !== 'node' && String(x.id) === q.id); q.name = m && m.name || mi && mi.name || (l.gid === q.id && U.guest && String(U.guest.id) === q.id ? U.guest.name : q.id); if (!q.kind) q.kind = m && m.type === 'qemu' ? 'VM' : 'CT'; }
  return j;
}
// log zadania w tym samym kształcie co zadanie Baldura: pastylki = kopie (albo maszyny), lines = skrót po polsku, full = oryginał
function taskJob(l) {
  const f = l.lines, sig = f.length + '|' + (l.va ? l.va.items.map(x => x.state).join() : '') + '|' + (l.done || 0) + '|' + LANG + '|' + (f[f.length - 1] || '');
  if (!l.cj || l.sig !== sig) { l.sig = sig; l.cj = taskParse(l); }
  const j = l.cj;
  j.running = !l.done; j.started = Math.floor(l.started / 1000); j.finished = Math.floor((l.done || l.started) / 1000);
  j.ok = !!l.ok; j.result = l.ok ? (/^WARN/.test(l.exit || '') ? 'gotowe, z ostrzeżeniami' : 'gotowe') : l.exit || 'błąd'; j.stop = !!l.stop;
  j.closable = !!l.src; j.canStop = l.src === 'va' || l.src === 'pbs' && /^(verif|sync|prune|garbage)/.test(String(l.upid).split(':')[6] || '');
  j.title = l.src ? (l.title || 'Log zadania') : l.name + ' · ' + l.label;
  j.titleHTML = l.src ? `<span>${esc(l.title || 'Log zadania')}</span>` : `<span data-nt>${esc(l.name)}</span> · <span>${esc(l.label)}</span>`;
  return j;
}
const BKID = /(ct|vm|host)\/([^\s\/"]+)(?:\/(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ))?/;
const bkDay = t => new Date(t).toLocaleString('pl-PL', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' });
function bkWho(m) {
  const kind = m[1] === 'ct' ? 'CT' : m[1] === 'vm' ? 'VM' : 'HOST';
  const x = m[1] === 'host' ? null : (U.mon ? U.mon.items : []).find(i => String(i.id) === m[2]) || bkMach().find(i => String(i.vmid) === m[2]) || machines().find(i => i.kind === 'CT' && String(i.id) === m[2]);
  return { kind, id: m[2], name: x && x.name || (m[1] === 'host' ? m[2] : ''), at: m[3] || '' };
}
const whoTxt = w => (w.kind === 'HOST' ? w.name : w.kind + ' ' + w.id + (w.name ? ' ' + w.name : ''));
const mib = v => v >= 1024 ? (v / 1024).toFixed(1) + ' GB' : Math.round(v) + ' MB';
function taskParse(l) {
  const queue = [], lines = [], full = [], tot = {}; let cur = null, timed = false, ver = false, pct = null, sk = null; // sk: ciąg pominiętych kopii jednej maszyny, w skrócie jedna linia
  const say = (t, s) => { sk = null; lines.push((t ? t + '  ' : '') + s); }, end = st => { if (cur && cur.state === 'run') { cur.state = st || 'ok'; cur = null; } };
  const open = (w, key, st) => { end(); cur = { key, kind: w.kind, id: w.id, name: w.name || (w.kind === 'CT' ? ' ' : w.id), state: st || 'run', note: w.at ? bkDay(w.at) : '', steps: [], log: [] }; queue.push(cur); return cur; };
  for (const raw of l.lines) {
    const m = PLT.exec(raw), t = m ? new Date(m[1]).toLocaleTimeString('pl-PL', { hour: '2-digit', minute: '2-digit', second: '2-digit' }) : '', x = m ? raw.slice(m[0].length) : raw, ln = (t ? t + '  ' : '') + x;
    if (t) timed = true;
    full.push(ln);
    if (l.src !== 'pbs' && l.src !== 'va') continue;
    let r, b;
    if (/^\s*SKIPPED: verify /.test(x) && (b = BKID.exec(x))) { const w = bkWho(b); open(w, b[0], 'skip').log.push(ln); cur = null; ver = true;
      if (sk && sk.who === whoTxt(w)) { sk.n++; lines[sk.i] = (sk.t ? sk.t + '  ' : '') + `• pominięte: ${sk.who}, kopie sprawdzone niedawno: ${sk.n}`; }
      else { say(t, `• pominięta: ${whoTxt(w)}, kopia z ${bkDay(w.at)} – sprawdzona niedawno`); sk = { who: whoTxt(w), n: 1, i: lines.length - 1, t }; }
      continue; }
    if (/^\s*verify group /.test(x) && (b = BKID.exec(x))) { end(); r = /\((\d+) snapshots?\)/.exec(x); const w = bkWho(b); if (r) tot[w.kind + ' ' + w.id] = +r[1]; if (r) say(t, `▸ ${whoTxt(w)}: kopii do sprawdzenia ${r[1]}`); continue; }
    if (/^\s*verify \S/.test(x) && (b = BKID.exec(x)) && b[3]) { const w = bkWho(b); ver = true; open(w, b[0]).log.push(ln); say(t, `── ${whoTxt(w)}, kopia z ${bkDay(w.at)}`); continue; }
    if (/^\s*sync group /.test(x) && (b = BKID.exec(x))) { const w = bkWho(b); open(w, b[0]).log.push(ln); say(t, `── ${whoTxt(w)}`); continue; }
    if (cur && !/^(TASK|percentage|Failed to verify)/.test(x)) cur.log.push(ln);
    if ((r = /^\s*verified ([\d.]+)\/([\d.]+) MiB in ([\d.]+) seconds, speed ([\d.]+)\/[\d.]+ MiB\/s \((\d+) errors\)/.exec(x))) {
      if (+r[5] && cur) cur.state = 'bad';
      say(t, +r[5] ? `✗ odczytane ${mib(+r[1])}, uszkodzone części: ${r[5]}` : `odczytane ${mib(+r[1])} w ${dur(Math.round(+r[3]))}, ${Math.round(+r[4])} MB/s, bez błędów`);
    } else if ((r = /^\s*check (\S+)/.exec(x))) say(t, `sprawdzam ${r[1].replace(/\.(d|f)idx$|\.blob$/, '')}`);
    else if ((r = /^percentage done: ([\d.]+)%(?: \((\d+)\/(\d+))?/.exec(x))) { pct = +r[1]; if (cur && cur.state === 'bad') cur.state = 'err'; end(); if (!sk && (!r[2] || !/in group/.test(x))) say(t, r[2] ? `postęp ${Math.round(+r[1])}% (${r[2]} z ${r[3]})` : `postęp ${Math.round(+r[1])}%`); }
    else if ((r = /^\s*sync snapshot .*?(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ)/.exec(x))) say(t, `kopia z ${bkDay(r[1])}`);
    else if ((r = /^\s*sync archive (\S+)/.exec(x))) say(t, `przesyłam ${r[1].replace(/\.(d|f)idx$|\.blob$/, '')}`);
    else if ((r = /^(would )?(keep|remove) /.exec(x) || /\s(keep|remove)$/.exec(x)) && (b = BKID.exec(x)) && b[3]) { const w = bkWho(b), rm = /remove/.test(r[0]); say(t, rm ? `usunięta: ${whoTxt(w)}, kopia z ${bkDay(w.at)}` : `zostaje: ${whoTxt(w)}, kopia z ${bkDay(w.at)}`); }
    else if (/^Start GC phase1/.test(x)) say(t, '── krok 1: zaznaczam części używane przez kopie');
    else if (/^Start GC phase2/.test(x)) say(t, '── krok 2: usuwam części, których nikt nie używa');
    else if ((r = /^marked (\d+)% \((\d+) of (\d+)/.exec(x))) say(t, `zaznaczone ${r[1]}% (${r[2]} z ${r[3]})`);
    else if ((r = /^processed (\d+)% /.exec(x))) say(t, `przejrzane ${r[1]}%`);
    else if ((r = /^Removed garbage: (.+)/.exec(x))) say(t, `▸ zwolnione: ${r[1]}`);
    else if ((r = /^Pending removals: (.+?)(?: \(in.*)?$/.exec(x))) say(t, `czeka na usunięcie: ${r[1]}`);
    else if ((r = /^On-Disk usage: (.+?)(?: \(.*)?$/.exec(x))) say(t, `zajęte na dysku: ${r[1]}`);
    else if ((r = /^Deduplication factor: (.+)/.exec(x))) say(t, `deduplikacja: ${r[1]}×`);
    else if (/^TASK OK/.test(x)) { if (cur && cur.state === 'bad') cur.state = 'err'; end(); say(t, '✓ koniec, bez błędów'); }
    else if ((r = /^TASK (?:ERROR: (.+)|WARNINGS: (\d+))/.exec(x))) { if (cur && cur.state !== 'ok') cur.state = 'err'; cur = null; say(t, r[1] ? `✗ ${/^verification failed/.test(r[1]) ? 'sprawdzanie wykryło uszkodzone kopie' : /abort/.test(r[1]) ? 'przerwane' : r[1]}` : `! koniec, ostrzeżeń: ${r[2]}`); }
    else if (/c-bad|c-warn/.test(lineClass(x))) say(t, x.trim());
  }
  if (l.done) for (const q of queue) if (q.state === 'run' || q.state === 'bad') q.state = l.ok ? 'ok' : 'err';
  for (const q of queue) if (q.state === 'bad') q.state = 'err';
  if (l.va) for (const it of l.va.items) if (it.state === 'wait' || it.state === 'skip') { const m = /backup\/(ct|vm)\/(\d+)/.exec(it.volid), w = m ? bkWho(m) : { kind: 'CT', id: String(it.id), name: '' }; queue.push({ key: 'w' + it.id, kind: w.kind, id: w.id, name: w.name || ' ', state: it.state, cnt: it.n || 1, note: it.n > 1 ? '×' + it.n : '', steps: [], log: [] }); }
  return { id: l.upid, kind: 'task', queue, lines, full, timed, tot, ver, ppct: l.src === 'pbs' ? pct : null };
}
// serwer kopii (PBS) – sam odczyt
function pbsLoad(quiet) {
  const b = U.pbs = U.pbs || {};
  if (b.loading) return;
  b.loading = true; if (!quiet) render();
  call('pbsInfo', {}).then(r => { b.info = r; b.err = ''; }).catch(e => { b.err = e.message || String(e); }).finally(() => { b.loading = false; render(); });
}
const PBS_KIND = { sync: 'Synchronizacja', verify: 'Weryfikacja', prune: 'Usuwanie starych kopii', gc: 'Zwalnianie miejsca' };
const PBS_TASK = { backup: 'Kopia', syncjob: 'Synchronizacja', sync: 'Synchronizacja', verificationjob: 'Weryfikacja', verify: 'Weryfikacja', verify_group: 'Weryfikacja', verify_snapshot: 'Weryfikacja', prunejob: 'Usuwanie starych kopii', prune: 'Usuwanie starych kopii',
  garbage_collection: 'Zwalnianie miejsca', logrotate: 'Rotacja logów', aptupdate: 'Lista pakietów', reader: 'Odczyt kopii', termproxy: 'Konsola' };
const pbsOK = s => /^(OK|WARN)/.test(s || '');
// przyczyna błędu po ludzku; czego nie rozpozna, pokazuje w oryginale
function pbsErr(s) {
  if (s === 'error') return '<span>błąd</span>';
  if (/ESTALE|stale file handle/i.test(s)) return '<span>magazyn stracił plik blokady</span>';
  if (/certificate|fingerprint/i.test(s)) return '<span>certyfikat nie został przyjęty</span>';
  if (/connect|timed out|unreachable|refused/i.test(s)) return '<span>brak połączenia</span>';
  if (/permission|denied|forbidden/i.test(s)) return '<span>brak uprawnień</span>';
  return `<span data-nt>${esc(s.length > 70 ? s.slice(0, 68) + '…' : s)}</span>`;
}
function viewPbs(tabs) {
  const b = U.pbs || {};
  if (!b.info && !b.loading && !b.err) setTimeout(pbsLoad, 0);
  const top = more => `<div class="top"><h1>Kopie zapasowe</h1>${tabs}${more || ''}<div class="grow"></div><button class="btn" data-act="bkReload" ${b.loading ? 'disabled' : ''}>${b.loading ? spin : I('rot')}Odśwież</button></div>`;
  if (!b.info) return top() + (b.err ? `<div class="banner badb">${esc(b.err)}</div>` : `<div class="card empty">${spin} pytam serwer kopii o stan…</div>`);
  const p = b.info, jobs = p.jobs || [], now = Date.now() / 1000, bad = jobs.filter(j => j['last-run-state'] && !pbsOK(j['last-run-state']));
  const lastOf = k => { const l = jobs.filter(j => j.kind === k && +j['last-run-endtime']); return l.length ? l.sort((x, y) => y['last-run-endtime'] - x['last-run-endtime'])[0] : null; };
  const tile = (ic, lab, j, none) => { const ok = j && pbsOK(j['last-run-state']), any = jobs.some(x => x.kind === (j || {}).kind && x['last-run-state'] && !pbsOK(x['last-run-state']));
    return `<div class="card tile ${any ? 'warn' : ''}"><div class="ti">${I(ic)}</div><div><div class="lab ${any ? 'sec' : ''}">${lab}</div><div class="v sm ${any ? 'sec' : ''}">${!j ? `<span class="mut" style="font-weight:400;font-size:14px">${none}</span>` : ok && !any ? whenHTML(+j['last-run-endtime']) : '<span>nieudana</span>'}</div></div></div>`; };
  // synchronizacja: gdy ostatnia się nie udała, kafel pokazuje ostatnią udaną z listy zadań (jeśli jeszcze na niej jest)
  const sync = lastOf('sync'), syncBad = jobs.some(j => j.kind === 'sync' && j['last-run-state'] && !pbsOK(j['last-run-state']));
  const syncOk = (p.tasks || []).filter(t => /^sync/.test(t.worker_type || '') && +t.endtime && pbsOK(t.status)).sort((x, y) => y.endtime - x.endtime)[0];
  const c = p.cert, days = c && +c.notafter ? Math.floor((c.notafter - now) / 86400) : null, cw = days != null && days <= ((S.svc || {}).warnDays || 21);
  const jname = j => j.kind === 'sync' ? `<span>${PBS_KIND.sync}</span> <span data-nt>${j['sync-direction'] === 'push' ? '→' : '←'} ${esc(j['remote-store'] || j.remote || '')}</span>` : `<span>${PBS_KIND[j.kind] || esc(j.kind)}</span>`;
  const jrun = j => (p.tasks || []).some(t => !t.endtime && (j.kind === 'gc' ? t.worker_type === 'garbage_collection' && t.worker_id === j.store : !!j.id && String(t.worker_id || '').includes(j.id)));
  const jrow = j => { const st = j['last-run-state'] || '', ok = pbsOK(st), end = +j['last-run-endtime'];
    return `<tr data-key="${esc(j.kind + (j.id || j.store))}"><td>${!st ? '<span class="pill ghost">–</span>' : ok ? `<span class="pill ok">${I('check')}OK</span>` : '<span class="pill bad">błąd</span>'}</td><td><b>${jname(j)}</b></td><td><span class="pill ghost" data-nt>${esc(j.store || '')}</span></td>
      <td>${j.schedule ? schedHTML(j.schedule) : '<span class="mut">ręcznie</span>'}</td><td style="white-space:normal">${end ? `<span class="phl mut">ostatnio:</span> ${whenHTML(end)}` : '<span class="mut">jeszcze nie było</span>'}${st && !ok ? ` <span class="bad" title="${esc(st)}">· ${pbsErr(st)}</span>` : ''}</td>
      <td class="mut">${+j['next-run'] ? `<span class="phl">następny:</span> ${whenHTML(+j['next-run'])}` : ''}</td><td style="text-align:right;white-space:nowrap">${j['last-run-upid'] ? `<button class="btn sm" data-act="pbsLog" data-upid="${esc(j['last-run-upid'])}" data-t="${esc(PBS_KIND[j.kind] || '')}">Log</button>` : ''}
        <button class="btn sm" data-act="pbsEd" data-kind="${esc(j.kind)}" data-k="${esc(j.kind === 'gc' ? j.store : j.id || '')}">Edytuj…</button>
        <button class="btn sm start" data-act="pbsRun" data-kind="${esc(j.kind)}" data-k="${esc(j.kind === 'gc' ? j.store : j.id || '')}" data-t="${esc(PBS_KIND[j.kind] || '')}" ${b.busy || jrun(j) ? 'disabled' : ''} title="${jrun(j) ? 'To zadanie właśnie trwa.' : 'Uruchom teraz'}">${I('play', 's')}Uruchom</button></td></tr>`; };
  const left = s => { const d = +s['estimated-full-date'] ? Math.floor((s['estimated-full-date'] - now) / 86400) : null;
    return d == null || d < 0 ? '<span class="mut">–</span>' : d > 730 ? '<span>ponad 2 lata</span>' : d > 60 ? `<span data-nt>${Math.round(d / 30)}</span> <span>mies.</span>` : `<span class="${d < 30 ? 'sec' : ''}"><span data-nt>${d}</span> <span>dni</span></span>`; };
  const srow = s => `<tr data-key="s${esc(s.store)}"><td><b data-nt>${esc(s.store)}</b></td>${s.error ? `<td colspan="3" class="bad" data-nt>${esc(s.error)}</td>` : `<td>${+s.total ? bar(s.used / s.total) : ''}</td><td class="mono" data-nt>${+s.total ? `${tb(s.used)} / ${tb(s.total)}` : tb(+s.used || 0)}</td><td>${+s.total ? left(s) : '<span class="mut">bez limitu</span>'}</td>`}</tr>`;
  const tname = t => { const id = String(t.worker_id || ''), g = id.match(/(?:^|[:/])((?:ct|vm|host)\/[^/:]+)(?:\/([0-9A-Fa-f]{8})$)?/); // sprawdzenie jednej kopii ma na końcu jej czas szesnastkowo
    const x = g && g[2] ? new Date(parseInt(g[2], 16) * 1000) : null, two = n => String(n).padStart(2, '0');
    const what = g ? g[1] + (x ? ` · ${two(x.getDate())}.${two(x.getMonth() + 1)} ${two(x.getHours())}:${two(x.getMinutes())}` : '') : id.split(':')[0];
    return `<span>${PBS_TASK[t.worker_type] || `<span data-nt>${esc(t.worker_type || '?')}</span>`}</span>${what ? ` <span class="mut" style="font-weight:400" data-nt>· ${esc(what)}</span>` : ''}`; };
  const trow = (t, i) => { const run = !t.endtime, ok = pbsOK(t.status), d = t.endtime - t.starttime;
    return `<tr data-key="t${i}"><td>${run ? `<span class="pill acc">${spin}trwa</span>` : ok ? `<span class="pill ok">${I('check')}OK</span>` : `<span class="pill bad" title="${esc(t.status || '')}">błąd</span>`}</td><td><b>${tname(t)}</b></td><td>${whenHTML(+t.starttime)}</td><td class="mono" data-nt>${run ? '' : d < 90 ? Math.max(1, d) + ' s' : Math.round(d / 60) + ' min'}</td>
      <td style="text-align:right">${t.upid ? `<button class="btn sm" data-act="pbsLog" data-upid="${esc(t.upid)}" data-t="${esc(PBS_TASK[t.worker_type] || '')}">Log</button>` : ''}</td></tr>`; };
  return top(bad.length || cw || p.stale ? `<span class="pill sec"><span>wymagają uwagi:</span> <span data-nt>${bad.length + (cw ? 1 : 0) + (p.stale ? 1 : 0)}</span></span>` : `<span class="pill ok">${I('check')}serwer kopii w porządku</span>`) + `
    ${bkWarnBox('pbs')}${b.err ? `<div class="banner badb">${esc(b.err)}</div>` : ''}${p.stale ? `<div class="banner badb" style="display:flex;align-items:center;gap:12px"><span style="flex:1;white-space:normal">Magazyn stracił połączenie z plikiem blokady (ESTALE), więc każda kopia kończy się błędem „connection reset”. Pomaga przeładowanie usługi kopii.</span><button class="btn sm" data-act="pbsReload" ${b.busy ? 'disabled' : ''}>${b.busy ? spin : I('rot', 's')}Przeładuj usługę kopii…</button></div>` : ''}${(p.missing || []).length ? '<div class="banner info">Ta wersja serwera kopii nie podała części danych – pokazuję to, co jest.</div>' : ''}
    <section class="tiles pbstiles" aria-label="Podsumowanie">
      <div class="card tile ${syncBad ? 'warn' : ''}"><div class="ti">${I('archive')}</div><div><div class="lab ${syncBad ? 'sec' : ''}">Synchronizacja</div><div class="v sm ${syncBad ? 'sec' : ''}">${!sync ? '<span class="mut" style="font-weight:400;font-size:14px">brak synchronizacji</span>' : !syncBad ? whenHTML(+sync['last-run-endtime']) : syncOk ? whenHTML(+syncOk.endtime) : '<span>nieudana</span>'}</div></div></div>
      ${tile('shield', 'Weryfikacja', lastOf('verify'), 'brak zadania')}
      ${tile('save', 'Zwalnianie miejsca', lastOf('gc'), 'brak zadania')}
      <div class="card tile ${cw ? 'warn' : ''}"><div class="ti">${I('shield')}</div><div><div class="lab ${cw ? 'sec' : ''}">Certyfikat serwera</div><div class="v ${cw ? 'sec' : ''}">${days == null ? '–' : days < 0 ? '<span>wygasł</span>' : `<span data-nt>${days}</span> <small><span>dni</span> <span data-nt>· ${new Date(c.notafter * 1000).toLocaleDateString('pl-PL')}</span></small>`}</div></div></div>
    </section>
    <section class="card col pbscard"><div class="row"><div class="lab">Zadania serwera kopii</div>${isView() ? '' : '<span data-hint="here">Te same zadania co w panelu Proxmox Backup Server. Tam je zmienisz.</span>'}</div>
      ${jobs.length ? `<table class="tbl pbsjobs phc"><thead><tr><th style="width:80px">Wynik</th><th>Zadanie</th><th>Magazyn</th><th>Harmonogram</th><th>Ostatnio</th><th>Następny</th><th></th></tr></thead><tbody>${jobs.map(jrow).join('')}</tbody></table>` : '<div class="mut" style="font-size:13px">Serwer kopii nie ma jeszcze żadnego zadania.</div>'}</section>
    <div class="grid2 bkgrid pbsgrid"><section class="card col"><div class="lab">Magazyny</div>
      <table class="tbl"><thead><tr><th>Magazyn</th><th style="width:26%">Zajęte</th><th></th><th>Wystarczy na</th></tr></thead><tbody>${(p.stores || []).map(srow).join('')}</tbody></table></section>
      <section class="card col"><div class="lab">Ostatnie zadania</div>
        ${(p.tasks || []).length ? `<table class="tbl phc"><thead><tr><th style="width:80px">Wynik</th><th>Co</th><th>Kiedy</th><th>Trwało</th><th></th></tr></thead><tbody>${p.tasks.slice(0, 14).map(trow).join('')}</tbody></table>` : '<div class="mut" style="font-size:13px">brak zadań</div>'}</section></div>`;
}
// okno edycji zadania
function bkOpen(id, addId) {
  if (!id) { // nowe zadanie
    const st = (U.bk.plan.storage || []), sto = (st.find(x => x.storage === (S.cfg.BackupSto || 'pbs')) || st[0] || {}).storage || '';
    const f = { on: true, p: schedParse('02:00'), sel: 'pick', ids: [], storage: sto, mode: 'snapshot', compress: 'zstd', prune: { 'keep-daily': '7', 'keep-weekly': '4' } };
    U.bkEd = { id: '', job: {}, f, orig: JSON.parse(JSON.stringify(f)), err: '' };
    render(); return;
  }
  const j = ((U.bk && U.bk.plan && U.bk.plan.jobs) || []).find(x => x.id === id);
  if (!j) return;
  const sel = bkSel(j), f = { on: !!+j.enabled, p: schedParse(j.schedule), sel, ids: bkIds(sel === 'pick' ? j.vmid : j.exclude), storage: j.storage || '', mode: j.mode || 'snapshot', compress: j.compress || '0', prune: bkPrune(j['prune-backups']) };
  U.bkEd = { id, job: j, f, orig: JSON.parse(JSON.stringify(f)), err: '' };
  if (addId && sel === 'pick' && !f.ids.includes(addId)) f.ids.push(addId);
  if (addId && sel === 'except') f.ids = f.ids.filter(x => x !== addId);
  render();
}
// zmiany względem stanu z Proxmoxa: to, co pójdzie do zapisu, i opis dla człowieka
function bkDiff() {
  const e = U.bkEd, f = e.f, o = e.orig, job = { id: e.id }, lines = [];
  const sch = schedBuild(f.p), osch = schedBuild(o.p);
  if (!e.id) { // nowe zadanie: idzie komplet ustawień
    const nm = f.ids.map(id => { const m = bkMach().find(x => +x.vmid === id); return esc(m ? m.name : id); }).join(', ');
    Object.assign(job, { id: '', enabled: f.on, schedule: sch, sel: f.sel, vmids: f.sel === 'all' ? [] : f.ids, storage: f.storage, mode: f.mode, compress: f.compress, prune: Object.assign({}, f.prune) });
    lines.push(`<span>kiedy:</span> ${schedHTML(sch)}`, `<span>maszyny:</span> <span>${{ pick: 'wybrane', all: 'wszystkie', except: 'wszystkie poza wskazanymi' }[f.sel]}</span>${f.sel !== 'all' ? ` <span data-nt>(${nm})</span>` : ''}`,
      `<span>magazyn:</span> <span data-nt>${esc(f.storage)}</span>`, `<span>ile trzymać:</span> ${bkKeepHTML(Object.entries(f.prune).filter(([, v]) => v && v !== '0').map(([k, v]) => k + '=' + v).join(','))}`);
    let bad = '';
    if (f.p.mode === 'raw' ? !f.p.raw.trim() : !hm(f.p.time) || ((f.p.mode === 'days' || f.p.mode === 'nth') && !f.p.days.length) || (f.p.mode === 'month' && !f.p.doms.length) || (f.p.mode === 'nth' && !f.p.weeks.length)) bad = 'Podaj godzinę i dni.';
    else if (f.sel !== 'all' && !f.ids.length) bad = f.sel === 'pick' ? 'Wybierz co najmniej jedną maszynę.' : 'Wybierz maszyny do pominięcia albo „Wszystkie”.';
    else if (!f.storage) bad = 'Wybierz magazyn.';
    return { job, lines, bad };
  }
  if (f.on !== o.on) { job.enabled = f.on; lines.push(f.on ? '<span>zadanie włączone</span>' : '<span>zadanie wyłączone</span>'); }
  if (sch !== osch) { job.schedule = sch; lines.push(`<span>kiedy:</span> ${schedHTML(osch)} → ${schedHTML(sch)}`); }
  const ids = a => a.slice().sort((x, y) => x - y).join(',');
  if (f.sel !== 'pool' && (f.sel !== o.sel || (f.sel !== 'all' && ids(f.ids) !== ids(o.ids)))) {
    job.sel = f.sel; job.vmids = f.sel === 'all' ? [] : f.ids;
    const add = f.ids.filter(x => !o.ids.includes(x)), del = o.ids.filter(x => !f.ids.includes(x)), nm = l => l.map(id => { const m = bkMach().find(x => +x.vmid === id); return esc(m ? m.name : id); }).join(', ');
    if (f.sel !== o.sel) lines.push(`<span>maszyny:</span> <span>${{ pick: 'wybrane', all: 'wszystkie', except: 'wszystkie poza wskazanymi' }[f.sel]}</span>${f.sel !== 'all' ? ` <span data-nt>(${nm(f.ids)})</span>` : ''}`);
    else { if (add.length) lines.push(`<span>${f.sel === 'pick' ? 'dochodzi:' : 'pomijane dodatkowo:'}</span> <span data-nt>${nm(add)}</span>`); if (del.length) lines.push(`<span>${f.sel === 'pick' ? 'odchodzi:' : 'znów w kopii:'}</span> <span data-nt>${nm(del)}</span>`); }
  }
  for (const [k, lab] of [['storage', 'magazyn:'], ['mode', 'tryb:'], ['compress', 'kompresja:']]) if (f[k] !== o[k]) { job[k] = f[k]; lines.push(`<span>${lab}</span> <span data-nt>${esc(o[k])} → ${esc(f[k])}</span>`); }
  const pr = x => BK_KEEP.map(([k]) => (x[k] || '').trim().replace(/^0+$/, '')).join('|') + '|' + (x['keep-all'] || '');
  if (pr(f.prune) !== pr(o.prune)) { job.prune = Object.assign({}, f.prune); lines.push(`<span>ile trzymać:</span> ${bkKeepHTML(Object.entries(o.prune).map(([k, v]) => k + '=' + v).join(','))} → ${bkKeepHTML(Object.entries(f.prune).filter(([, v]) => v && v !== '0').map(([k, v]) => k + '=' + v).join(','))}`); }
  let bad = '';
  if (job.schedule !== undefined && (f.p.mode === 'raw' ? !f.p.raw.trim() : !hm(f.p.time) || ((f.p.mode === 'days' || f.p.mode === 'nth') && !f.p.days.length) || (f.p.mode === 'month' && !f.p.doms.length) || (f.p.mode === 'nth' && !f.p.weeks.length))) bad = 'Podaj godzinę i dni.';
  if (job.sel && job.sel !== 'all' && !f.ids.length) bad = f.sel === 'pick' ? 'Wybierz co najmniej jedną maszynę.' : 'Wybierz maszyny do pominięcia albo „Wszystkie”.';
  return { job, lines, bad };
}
const edNow = () => U.winEd || U.pbsEd || U.bkEd; // otwarte okno z harmonogramem
// wybór godzin i dni (zadanie kopii w Proxmoxie i zadania serwera kopii)
function schedEditor(p) {
  const seg = (v, t) => `<button class="${p.mode === v ? 'on' : ''}" data-act="bkSeg" data-k="mode" data-v="${v}">${t}</button>`, nxt = schedNext(p, 2);
  return `<div class="seg wrap" style="align-self:flex-start;flex-wrap:wrap">${seg('daily', 'Codziennie')}${seg('days', 'Wybrane dni')}${seg('month', 'Dni miesiąca')}${seg('nth', 'Tygodnie miesiąca')}${seg('raw', 'Własny zapis')}</div>
      ${p.mode === 'raw' ? `<div class="field"><label for="bk-raw">Zapis jak w Proxmoxie</label><input id="bk-raw" class="inp mono" data-act="bkf" data-k="raw" value="${esc(p.raw)}" placeholder="mon..fri 02:30" autocomplete="off" spellcheck="false"><small>np. 01:30 · sun 03:30 · mon..fri 02:00 · *-*-01 04:00</small></div>`
      : `${p.mode === 'nth' ? `<div class="row" style="gap:8px"><span style="font-size:13.5px">który</span><div class="chips">${[0, 1, 2, 3, 4].map(w => `<button class="pill ${p.weeks.includes(w) ? 'acc' : 'ghost'} big" data-act="bkWeek" data-v="${w}" data-nt>${w + 1}.</button>`).join('')}</div><span data-hint="here">1. to dni 1–7 miesiąca, 2. to 8–14 i tak dalej. Piąty zdarza się tylko w niektórych miesiącach.</span></div>` : ''}
      ${p.mode === 'days' || p.mode === 'nth' ? `<div class="chips">${DOWPL.map((n, i) => `<button class="pill ${p.days.includes(i) ? 'acc' : 'ghost'} big" data-act="bkDay" data-v="${i}">${n}</button>`).join('')}</div>` : ''}
      <div class="row" style="gap:10px">${p.mode === 'month' ? `<label for="bk-dom" style="font-size:13.5px">dnia</label><input id="bk-dom" class="inp mono" data-act="bkf" data-k="dom" value="${esc(p.domTxt != null ? p.domTxt : p.doms.join(', '))}" placeholder="1, 15" autocomplete="off" style="width:120px">` : ''}<label for="bk-time" style="font-size:13.5px">o godzinie</label><input id="bk-time" class="inp mono" data-act="bkf" data-k="time" value="${esc(p.time)}" placeholder="GG:MM" inputmode="numeric" maxlength="5" autocomplete="off" style="width:84px;text-align:center" aria-label="Godzina (GG:MM)">
        ${nxt.length ? `<span class="mut" style="font-size:12.5px"><span>następne:</span> ${nxt.map(x => whenHTML(x / 1000)).join(', ')}</span>` : ''}</div>
      `}`;
}
const schedBad = p => p.mode === 'raw' ? !p.raw.trim() : !hm(p.time) || ((p.mode === 'days' || p.mode === 'nth') && !p.days.length) || (p.mode === 'month' && !p.doms.length) || (p.mode === 'nth' && !p.weeks.length);
// harmonogram zadania na serwerze kopii
const pbsEdSch = e => e.f.on ? schedBuild(e.f.p) : '';
function pbsEdOpen(kind, key) {
  const j = ((U.pbs && U.pbs.info && U.pbs.info.jobs) || []).find(x => x.kind === kind && (kind === 'gc' ? x.store : x.id) === key);
  if (j) { U.pbsEd = { kind, key, store: j.store, old: j.schedule || '', f: { on: !!j.schedule, p: schedParse(j.schedule || '03:00') }, err: '' }; render(); }
}
function pbsEdWin() {
  const e = U.pbsEd;
  if (!e || U.view !== 'kopie') return '';
  const now = pbsEdSch(e), bad = e.f.on && schedBad(e.f.p), same = now === e.old || (e.f.on && e.old && now === schedBuild(schedParse(e.old)));
  const txt = x => x ? schedHTML(x) : '<span>tylko ręcznie</span>';
  return `<div class="modal-bg" data-key="pbsed"><section class="modal" role="dialog" aria-modal="true" aria-label="Harmonogram" style="max-width:640px;width:100%"><div class="row"><h2 style="margin:0"><span>${PBS_KIND[e.kind]}</span> <span class="mut" style="font-weight:400;font-size:14px" data-nt>· ${esc(e.store || '')}</span></h2><div class="grow"></div><button class="btn sm ico" data-act="pbsEdClose" aria-label="Zamknij" title="Zamknij">${I('x', 's')}</button></div>
    <label class="switch"><input type="checkbox" data-act="pbsEdOn" ${e.f.on ? 'checked' : ''}> uruchamiaj według harmonogramu</label>
    ${e.f.on ? `<div class="col" style="gap:10px">${schedEditor(e.f.p)}</div>` : ''}
    ${e.err ? `<div class="banner badb">${esc(e.err)}</div>` : ''}
    <div class="row"><span class="${bad ? 'sec' : 'mut'}" style="font-size:12.5px;white-space:normal">${bad ? 'Podaj godzinę i dni.' : same ? 'Bez zmian.' : `${txt(e.old)} → ${txt(now)}`}</span><div class="grow"></div><button class="btn" data-act="pbsEdClose">Anuluj</button><button class="btn go" data-act="pbsEdSave" ${bad || same || e.busy ? 'disabled' : ''}>${e.busy ? spin : I('check')}Zapisz</button></div></section></div>`;
}
// okno serwisowe: nocne aktualizacje kontenerów i innych hostów, z porannym raportem
function winOpen() {
  const c = S.win.cfg, ms = machines().filter(m => ['CT', 'HOST'].includes(m.kind));
  U.winEd = { f: { on: c.on, p: schedParse(c.schedule), until: c.until, report: c.report, keys: c.keys.length || c.on ? c.keys.slice() : ms.filter(m => !m.skipped).map(m => m.key), docker: !!c.docker, dockSet: Object.assign({}, c.dockSet) }, err: '' }; render();
}
const winArg = f => ({ on: f.on, schedule: schedBuild(f.p), until: f.until, report: f.report, keys: f.keys, docker: !!f.docker, dockSet: Object.fromEntries(Object.entries(f.dockSet || {}).sort()) });
function winWin() {
  const e = U.winEd;
  if (!e || !S.win) return '';
  const f = e.f, ms = machines().filter(m => ['CT', 'HOST'].includes(m.kind)), rep = S.win.report, run = S.win.running;
  const gone = f.keys.filter(k => !ms.some(m => m.key === k));
  const bad = schedBad(f.p) || !hm(f.until) || !hm(f.report) ? 'Podaj godzinę i dni.' : f.on && !f.keys.length ? 'Wybierz przynajmniej jedną maszynę.' : '';
  const same = !bad && JSON.stringify(winArg(f)) === JSON.stringify(winArg({ on: S.win.cfg.on, p: schedParse(S.win.cfg.schedule), until: S.win.cfg.until, report: S.win.cfg.report, keys: S.win.cfg.keys, docker: S.win.cfg.docker, dockSet: S.win.cfg.dockSet }));
  const grp = (ic, col, title, body, hint) => `<div class="ctgrp"><div class="row" style="gap:8px"><span class="tico sm" style="--tc:${col}">${I(ic, 's')}</span><b>${title}</b>${hint ? `<span data-hint="here">${hint}</span>` : ''}</div>${body}</div>`;
  const tm = (k, l) => `<div class="field"><label for="win-${k}">${l}</label><input id="win-${k}" class="inp mono" data-act="winf" data-k="${k}" value="${esc(f[k])}" placeholder="GG:MM" inputmode="numeric" maxlength="5" autocomplete="off"></div>`;
  const body = `<div class="ctgrid bked">
    ${grp('play', '#6FA8E8', 'Kiedy', schedEditor(f.p))}
    ${grp('gauge', '#D4A54A', 'Granice', `<div class="form" style="grid-template-columns:repeat(2,minmax(0,1fr))">${tm('until', 'Nie zaczynaj po')}${tm('report', 'Raport o')}</div>`, 'Po tej godzinie nie zacznie się kolejna maszyna; ta w toku zostanie dokończona. Gdy trwa kopia zapasowa, Baldur czeka na jej koniec.')}
    ${grp('box', '#7AD8A6', 'Maszyny', `<div class="chips">${ms.map(m => { const on = f.keys.includes(m.key); return `<button class="pill ${on ? 'acc' : 'ghost'} big" data-act="winM" data-k="${esc(m.key)}">${on ? I('check') : ''}${m.kind === 'CT' ? `<span class="mono" style="font-size:10.5px;opacity:.8">CT ${esc(m.id)}</span>` : ''}<span data-nt>${esc(m.name)}</span></button>`; }).join('') || '<span class="mut" style="font-size:13px">Najpierw sprawdź aktualizacje.</span>'}${gone.length ? `<button class="pill ghost big" data-act="winGone" title="Usuń z listy maszyny, których już nie ma">${I('x')}<span>nieobecne:</span> ${gone.length}</button>` : ''}</div>`, 'Hosta Proxmox VE i serwera kopii Baldur nie aktualizuje sam i niczego nie restartuje. Pomija maszyny, na których aktualizacja usunęłaby pakiety. Nowe kontenery trzeba tu dodać.')}
    ${grp('up', '#4C8BD9', 'Obrazy Dockera', `<label class="switch"><input type="checkbox" data-act="winDk" ${f.docker ? 'checked' : ''}> <span>aktualizuj też obrazy Dockera</span></label>${f.docker ? ms.filter(m => f.keys.includes(m.key)).map(m => { const l = (((S.imgs || {}).by || {})[m.key] || []).filter(x => x.up); return l.length ? `<div class="windk" data-key="${esc(m.key)}"><b data-nt>${esc(m.name)}</b>${l.map(x => { const k = m.key + ' ' + x.name, on = k in f.dockSet ? f.dockSet[k] : !x.keep; return `<label class="switch" data-key="${esc(x.name)}"><input type="checkbox" data-act="winDkS" data-k="${esc(k)}" data-v="${x.keep ? 1 : 0}" ${on ? 'checked' : ''}> <span data-nt>${esc(x.name)}</span></label>`; }).join('')}</div>` : ''; }).join('') || '<span class="mut" style="font-size:12.5px">Na wybranych maszynach nie ma kontenerów z plikiem compose.</span>' : ''}`, 'Po pakietach Baldur pobierze nowe obrazy, podmieni kontenery i sprawdzi, czy wstały. Wcześniej robi migawkę albo kopię. Bazy danych, Immich i Valhalla są domyślnie pominięte.')}
    ${rep ? grp('scroll', '#B58CE0', 'Ostatni raport', `<div class="col" style="gap:4px"><b class="${rep.bad ? 'bad' : ''}" style="white-space:normal">${esc(rep.title.replace(/^Baldur: /, ''))}</b><span class="mut" style="font-size:12.5px">${whenHTML(rep.start)}</span><div style="font-size:13px">${rep.body.split('\n').map(l => `<div style="white-space:normal">${esc(l)}</div>`).join('')}</div></div>`) : ''}
  </div>`;
  const foot = `${e.err ? `<div class="banner badb">${esc(e.err)}</div>` : ''}<div class="row owfoot"><label class="switch"><input type="checkbox" data-act="winOn" ${f.on ? 'checked' : ''}> włączone</label>
    <span class="${bad ? 'sec' : 'mut'}" style="font-size:12.5px;white-space:normal">${bad || (same ? 'Bez zmian.' : '')}</span><div class="grow"></div>
    <button class="btn start" data-act="winRun" ${same && f.keys.length && !run && !busy() ? '' : 'disabled'} title="Sprawdza i aktualizuje wybrane maszyny teraz; raport przyjdzie zaraz po zakończeniu">${run ? spin : I('play')}Uruchom teraz</button>
    <button class="btn go" data-act="winSave" ${bad || same || e.busy ? 'disabled' : ''}>${e.busy ? spin : I('check')}Zapisz</button></div>`;
  return `<div class="modal-bg" data-key="winopts"><section class="modal optwin ctopts" role="dialog" aria-modal="true" aria-label="Okno serwisowe" style="width:min(900px,100%)"><div class="row owhead"><h2>Okno serwisowe</h2><div class="grow"></div><button class="btn sm ico" data-act="winClose" aria-label="Zamknij" title="Zamknij">${I('x', 's')}</button></div>
    <div class="owbody">${body}</div>${foot}</section></div>`;
}
function bkWin() {
  const e = U.bkEd;
  if (!e || U.view !== 'kopie') return '';
  const f = e.f, d = bkDiff(), p = f.p, ms = bkMach(), stos = (U.bk.plan.storage || []);
  const seg = (k, v, t) => `<button class="${(k === 'mode' ? p.mode : f.sel) === v ? 'on' : ''}" data-act="bkSeg" data-k="${k}" data-v="${v}">${t}</button>`;
  const nxt = schedNext(p, 2), grp = (ic, col, title, body, hint) => `<div class="ctgrp"><div class="row" style="gap:8px"><span class="tico sm" style="--tc:${col}">${I(ic, 's')}</span><b>${title}</b>${hint ? `<span data-hint="here">${hint}</span>` : ''}</div>${body}</div>`;
  const opt = (cur, l) => l.map(([v, t]) => `<option value="${esc(v)}" ${cur === v ? 'selected' : ''}>${t}</option>`).join('');
  const body = `<div class="ctgrid bked">
    ${grp('play', '#6FA8E8', 'Kiedy', schedEditor(p))}
    ${grp('box', '#7AD8A6', 'Co', f.sel === 'pool' ? `<div class="mut" style="font-size:13px"><span>Zadanie obejmuje pulę</span> <b data-nt>${esc(e.job.pool)}</b> – <span>skład puli zmienisz w Proxmoxie.</span></div>`
      : `<div class="seg wrap" style="align-self:flex-start;flex-wrap:wrap">${seg('sel', 'pick', 'Wybrane maszyny')}${seg('sel', 'all', 'Wszystkie')}${seg('sel', 'except', 'Wszystkie poza…')}</div>
      ${f.sel === 'all' ? '' : `<div class="chips">${ms.map(m => { const on = f.ids.includes(+m.vmid); return `<button class="pill ${on ? (f.sel === 'except' ? 'bad' : 'acc') : 'ghost'} big" data-act="bkM" data-id="${m.vmid}">${on ? I(f.sel === 'except' ? 'x' : 'check') : ''}<span class="mono" style="font-size:10.5px;opacity:.8">${m.type === 'qemu' ? 'VM' : 'CT'} ${m.vmid}</span><span data-nt>${esc(m.name || '')}</span></button>`; }).join('')}</div>`}`)}
    ${grp('archive', '#E08B5E', 'Dokąd i jak', `<div class="form" style="grid-template-columns:repeat(3,minmax(0,1fr))">
      <div class="field"><label for="bk-storage">Magazyn</label><select id="bk-storage" class="inp" data-act="bkf" data-k="storage" data-nt>${opt(f.storage, (stos.some(s => s.storage === f.storage) ? stos : stos.concat([{ storage: f.storage }])).map(s => [s.storage, esc(s.storage) + (+s.total ? ` · ${tb(s.total - s.used)}` : '')]))}</select></div>
      <div class="field"><label for="bk-mode">Tryb</label><select id="bk-mode" class="inp" data-act="bkf" data-k="mode">${opt(f.mode, [['snapshot', 'migawka (bez przerwy)'], ['suspend', 'wstrzymanie'], ['stop', 'zatrzymanie maszyny']])}</select></div>
      <div class="field"><label for="bk-compress">Kompresja</label><select id="bk-compress" class="inp" data-act="bkf" data-k="compress">${opt(f.compress, [['zstd', 'zstd'], ['lzo', 'lzo'], ['gzip', 'gzip'], ['0', 'brak']])}</select><small>Proxmox Backup Server kompresuje sam – tam to ustawienie nic nie zmienia.</small></div></div>`)}
    ${grp('save', '#B58CE0', 'Ile trzymać', f.prune['keep-all'] ? '<div class="mut" style="font-size:13px">Zadanie trzyma wszystkie kopie (keep-all) – zmienisz to w Proxmoxie.</div>'
      : `<div class="form" style="grid-template-columns:repeat(4,minmax(0,1fr))">${[['keep-last', 'Ostatnich'], ['keep-daily', 'Dziennych'], ['keep-weekly', 'Tygodniowych'], ['keep-monthly', 'Miesięcznych']].map(([k, l]) => `<div class="field"><label for="bk-${k}">${l}</label><input id="bk-${k}" class="inp mono" data-act="bkf" data-k="${k}" value="${esc(f.prune[k] || '')}" placeholder="–" inputmode="numeric" autocomplete="off"></div>`).join('')}</div>`, 'Puste pole = ta reguła nie działa. Starsze kopie Proxmox usuwa po udanym przebiegu zadania.')}
  </div>`;
  const foot = `${e.err ? `<div class="banner badb">${esc(e.err)}</div>` : ''}<div class="row owfoot"><label class="switch"><input type="checkbox" data-act="bkOn" ${f.on ? 'checked' : ''}> włączone</label>
    <span class="${d.bad ? 'sec' : 'mut'}" style="font-size:12.5px;white-space:normal">${d.bad || (!e.id ? '' : d.lines.length ? '<span>Zmienionych ustawień:</span> <span data-nt>' + d.lines.length + '</span>' : 'Bez zmian.')}</span><div class="grow"></div>
    ${e.id ? `<button class="btn danger" data-act="bkDel" ${e.busy ? 'disabled' : ''}>${I('trash')}Usuń zadanie…</button><button class="btn" data-act="bkReset" ${d.lines.length ? '' : 'disabled'}>Cofnij zmiany</button>` : ''}<button class="btn go" data-act="bkSave" ${d.lines.length && !d.bad && !e.busy ? '' : 'disabled'}>${e.busy ? spin : I('check')}${e.id ? 'Zapisz zmiany…' : 'Utwórz zadanie…'}</button></div>`;
  return `<div class="modal-bg" data-key="bkopts"><section class="modal optwin ctopts" role="dialog" aria-modal="true" aria-label="Zadanie kopii" style="width:min(900px,100%)"><div class="row owhead"><h2>${e.id ? `<span>Zadanie kopii</span> <span class="mut" style="font-weight:400;font-size:14px">· ${schedHTML(schedBuild(e.orig.p))}</span>` : '<span>Nowe zadanie kopii</span>'}</h2><div class="grow"></div>${(() => { const u = /^https:\/\/[^/]+/.exec(S.cfg.PveAPI || S.apiURL || ''); return u && !isView() ? `<a class="btn sm pvelink" href="${esc(u[0])}/" target="_blank" rel="noopener">Otwórz w Proxmoxie</a>` : ''; })()}<button class="btn sm ico" data-act="bkClose" aria-label="Zamknij" title="Zamknij">${I('x', 's')}</button></div>
    <div class="owbody">${body}</div>${foot}</section></div>`;
}
function bkSaveNow() {
  const e = U.bkEd, d = bkDiff();
  U.modal = null; e.busy = true; e.err = ''; render();
  rawCall(e.id ? 'backupSave' : 'backupCreate', { job: d.job }).then(() => { U.bkEd = null; toast(e.id ? 'Zadanie zapisane ✓' : 'Zadanie utworzone ✓', true); bkLoad(true); }).catch(x => { e.busy = false; e.err = x.message || String(x); render(); });
}
function bkQuick(method, args, msg) {
  const b = U.bk; b.busy = true; render();
  return rawCall(method, args).then(r => { toast((r && r.note) || msg, true); return r; }).catch(e => { toast(e.message || String(e)); }).finally(() => { b.busy = false; bkLoad(true); });
}

// maszyna U.spT ↔ Internet: w Sieci i w oknie na karcie maszyny
function inetCard(name, pick) {
  const run = S.speed && S.speed.running, mine = run === U.spT;
  const h = U.spH && U.spH.t === U.spT ? U.spH.hist : [];
  // maszyna → Internet = wysyłanie (lewa), Internet → maszyna = pobieranie (prawa)
  const lr = x => Object.assign({}, x, { l: x.up, rr: x.down, ls: x.us, rs: x.ds });
  // w trakcie: wynik na żywo (próbki co 0,5 s) – widać, która faza trwa i ile teraz idzie
  const lv = mine && U.spH && U.spH.t === U.spT && U.spH.live ? U.spH.live : null;
  const lvTxt = mine ? (() => {
    const ph = (U.spH && U.spH.phase) || 'łączę';
    if (!lv) return ph === 'opóźnienie' ? 'mierzę opóźnienie…' : 'łączę…';
    const s = ph === 'wysyłanie' ? lv.us : lv.ds, cur = s && s.length ? s[s.length - 1] : 0;
    if (lv.ookla) return `Ookla · ${ph}${lv.server ? ' · ' + lv.server : ''} · ${Math.round((lv.prog || 0) * 100)}%${ph !== 'opóźnienie' ? ` · teraz ${mbit(ph === 'wysyłanie' ? lv.up / 1e6 : lv.down / 1e6)} Mbit/s` : ''}`;
    return `${ph} · ${((s || []).length / 2).toFixed(0)} z 11 s · teraz ${mbit(cur)} Mbit/s`;
  })() : '';
  return speedCard({ key: 'inet', title: `${name} ↔ Internet`, r: lv ? lr(lv) : mine ? null : h[0] ? lr(h[0]) : null, hist: mine ? [] : h.map(lr), live: lvTxt,
    busy: mine, stop: 'spStop', dis: !!run && !mine, phase: (lv && U.spH && U.spH.phase) || 'mierzę…', act: 'spRun', dl: `${name} → Internet`, ul: `Internet → ${name}`,
    // szczegóły pomiaru pod kursorem; na wierzchu tylko link do wyniku i to, na co curl się skarżył
    how: (() => { const x = lv || h[0] || {}; return x.ookla ? `Ookla · serwer ${x.server || '?'}${x.isp ? ' · ' + x.isp : ''}` : 'Hetzner + Cloudflare · 4 strumienie'; })(),
    note: (() => { const x = lv || h[0] || {}; return x.ookla ? (x.url ? `<a href="${esc(x.url)}" target="_blank" rel="noopener">wynik na speedtest.net</a>` : '') : [x.curld && !(x.up && x.down) ? `<span class="sec">curl pobieranie: ${esc(x.curld)}${x.curlu ? ` · wysyłanie: ${esc(x.curlu)}` : ''}</span>` : '', x.probe && !(x.up && x.down) ? `<span class="sec">próby źródeł: ${esc(x.probe)}</span>` : ''].filter(Boolean).join(' · '); })(),
    pick });
}
// opóźnienie łącza: ping z hosta co minutę, zbiera serwer
function wanLoad(force) {
  const w = U.wan = U.wan || { r: 'day', d: {} }, r = w.r;
  if (w.busy === r || (!force && w.at && w.atR === r && Date.now() - w.at < 60000)) return;
  w.busy = r;
  call('wanGet', { range: r }).then(d => { w.d[r] = d; w.err = ''; }).catch(e => { w.err = e.message || String(e); }).finally(() => { if (w.busy === r) w.busy = ''; w.at = Date.now(); w.atR = r; if (U.view === 'siec') render(); });
}
function wanCard() {
  if (!S.cfg.Pve) return '';
  const w = U.wan = U.wan || { r: 'day', d: {} }, d = w.d[w.r];
  setTimeout(wanLoad, 0);
  const ms = v => (v && v < 10 ? v.toFixed(1) : Math.round(v)) + ' ms', out = (d && d.out) || [], lo = out[out.length - 1];
  const val = (l, v, c = '') => `<span class="mut">${l} <b class="mono ${c}" data-nt>${v}</b></span>`;
  const sum = out.reduce((a, x) => a + x.to - x.from, 0);
  return `<section class="card col wancard"><div class="row"><b style="font-size:15px">Opóźnienie łącza</b><span data-hint="here">Ping z hosta Proxmox do Internetu, co minutę. Historia obejmuje tydzień.</span><div class="grow"></div><div class="seg" style="margin:0">${RANGES.slice(0, 3).map(([v, t]) => `<button class="${w.r === v ? 'on' : ''}" data-act="wanRange" data-v="${v}">${t}</button>`).join('')}</div></div>
    ${w.err ? `<div class="banner badb">${esc(w.err)}</div>` : ''}
    ${!d ? `<div class="mut" style="padding:30px 0;text-align:center">${spin}</div>` : d.avg.length < 2 ? '<div class="mut" style="font-size:13px;padding:30px 0;text-align:center">Zbieram pierwsze pomiary – wykres pojawi się za kilka minut.</div>' : `<div class="row" style="gap:6px 20px;font-size:13px">${d.now != null ? (d.now < 0 ? '<span class="bad"><b>Internet nie odpowiada</b></span>' : val('teraz', ms(d.now), d.now >= 50 ? 'sec' : '')) : ''}${d.mean != null ? val('średnio', ms(d.mean)) + val('najwięcej', ms(d.peak)) : ''}${lo ? `<span class="bad"><span>bez Internetu:</span> <b class="mono" data-nt>${out.length}×, ${dur(sum).replace(/ 0 s$/, '')}</b></span><span class="mut"><span>ostatnio</span> ${whenHTML(lo.from)}</span>` : '<span class="ok">bez przerw</span>'}</div>
    ${lineChart((d.max ? [{ name: 'najwięcej', cls: 'io', vals: d.max }] : []).concat([{ name: 'średnio', cls: 'net', vals: d.avg }]), ms, 0, w.r, { wide: true, bad: out.map(x => [x.from, x.to]) })}`}</section>`;
}
function viewSiec() {
  const ts = konsolaTargets().filter(x => !x.off);
  if (!U.spT || !ts.some(x => x.t === U.spT)) U.spT = ts.length ? ts[0].t : '';
  if (U.spT && (!U.spH || U.spH.t !== U.spT) && !U.spLoading) spLoad();
  if (!U.mon && !U.monBusy && !U.monErr) setTimeout(() => monPoll(true), 0);
  const tgt = ts.find(x => x.t === U.spT), name = tgt ? tgt.name : '?';
  const inet = inetCard(name, `<select class="inp" data-act="spPick" style="max-width:230px;min-height:30px">${ts.map(x => `<option value="${esc(x.t)}" ${x.t === U.spT ? 'selected' : ''}>${esc(x.kind + ' ' + x.name)}</option>`).join('')}</select>`);
  if (!isWindow() && !U.lanH && !U.lanLoading) { U.lanLoading = true; lanLoad(); }
  const lh = U.lanH || [], lw = U.lanW || {};
  const lan = !isWindow() ? speedCard({ key: 'lan', title: 'Ten komputer ↔ Baldur', r: lw.busy ? lw.live || null : lh[0], hist: lw.busy ? [] : lh,
    busy: lw.busy, stop: 'lanStop', phase: lw.phase, live: lw.cur != null ? `teraz ${mbit(lw.cur)} Mbit/s` : '', act: 'lanRun', dl: 'komputer → Baldur', ul: 'Baldur → komputer',
    how: 'prosto do Baldura, z pominięciem reverse proxy', empty: 'przeglądarka może zapytać o dostęp do sieci lokalnej' }).replace('</section>', U.lanErr ? `<div class="banner badb">${esc(U.lanErr)}</div></section>` : '</section>') : '';
  return `<div class="top"><h1>Sieć</h1></div>
    ${wanCard()}<div class="spgrid">${lan}${inet}</div>`;
}
// okno pomiaru na karcie maszyny: otwiera się i od razu mierzy; zamknięcie nie przerywa pomiaru
function speedWin() {
  if (!U.spWin || U.view !== 'maszyna' || !U.guest) return '';
  return `<div class="modal-bg" data-key="spw"><div class="modal spwin" role="dialog" aria-modal="true" aria-label="Prędkość ${esc(U.spWin.n)}">${inetCard(U.spWin.n, '')}<button class="btn sm ico spx" data-act="spClose" aria-label="Zamknij" title="Zamknij">${I('x', 's')}</button></div></div>`;
}
function spLoad() {
  const t = U.spT; U.spLoading = true;
  call('speedGet', { target: t }).then(r => { U.spH = { t, hist: r.hist, live: r.live, phase: r.phase }; }).catch(e => { U.spH = { t, hist: [] }; toast(e.message); }).finally(() => { U.spLoading = false; render(); });
}
// spMeasure – pomiar przeglądarka ↔ Baldur prosto po HTTP w sieci domowej (bez NPM): n strumieni, 10 s w każdą stronę, liczone od 2,5 s.
// Wszystko przez fetch z targetAddressSpace – tylko tak strona na HTTPS może zapytać adres w sieci lokalnej (Chrome/Brave pytają o zgodę).
async function spMeasure(o) {
  const n = o.streams || 4, hdr = o.headers || {}, r = { at: Date.now() / 1000, l: 0, rr: 0, ls: [], rs: [], n };
  if (o.start) o.start(r);
  const tas = /^http:\/\/(127\.|localhost[:/])/.test(o.base) ? 'loopback' : 'local';
  const opt = x => Object.assign({ cache: 'no-store', headers: hdr }, o.base ? { targetAddressSpace: tas } : {}, x || {});
  let rtt = 1e9;
  for (let i = 0; i < 5; i++) { const t = performance.now(); await fetch(o.base + '/healthz', opt({ headers: {} })); rtt = Math.min(rtt, performance.now() - t); }
  r.rtt = rtt;
  const sampler = (series, total) => { const t0 = performance.now(); let last = 0, lt = t0, sb = 0, st = 0;
    const id = setInterval(() => { const now = performance.now(), dt = (now - lt) / 1000, tot = total(), v = (tot - last) * 8 / dt / 1e6; series.push(v); if ((lt - t0) / 1000 >= 2.5) { sb += (tot - last) * 8; st += dt; } last = tot; lt = now; o.tick(v); }, 500);
    return () => { clearInterval(id); return st ? sb / st : 0; }; };
  o.phase('pobieranie'); let got = 0;
  const ctl = new AbortController(), stopD = sampler(r.rs, () => got), kill = setTimeout(() => ctl.abort(), 10000);
  const ext = o.signal, halt = () => { if (ext && ext.aborted) throw new Error('zatrzymany'); };
  if (ext) ext.addEventListener('abort', () => ctl.abort());
  await Promise.all(Array.from({ length: n }, async () => {
    try { const res = await fetch(o.base + '/speed/down', opt({ signal: ctl.signal })); if (!res.ok) throw new Error('HTTP ' + res.status);
      const rd = res.body.getReader(); for (;;) { const { done, value } = await rd.read(); if (done) break; got += value.length; } } catch (e) { if (!ctl.signal.aborted) throw e; }
  }));
  clearTimeout(kill); r.rr = stopD(); halt();
  // wysyłanie: kawałki po 2 MB losowych danych jeden za drugim w każdym strumieniu
  o.phase('wysyłanie');
  const blob = (() => { const parts = [], c = new Uint8Array(65536); for (let i = 0; i < 32; i++) { crypto.getRandomValues(c); parts.push(c.slice()); } return new Blob(parts); })();
  const u0 = performance.now(); let sent = 0;
  const stopU = sampler(r.ls, () => sent);
  await Promise.all(Array.from({ length: n }, async () => {
    while (performance.now() - u0 < 10000) {
      if (ext && ext.aborted) break;
      let res;
      try { res = await fetch(o.base + '/speed/up', opt({ method: 'POST', body: blob, signal: ext, headers: Object.assign({ 'Content-Type': 'application/octet-stream' }, hdr) })); } catch (e) { if (ext && ext.aborted) break; throw e; }
      if (!res.ok) throw new Error('HTTP ' + res.status);
      sent += blob.size;
    }
  })).finally(() => { if (ext && ext.aborted) stopU(); });
  halt();
  r.l = stopU(); r.at = Date.now() / 1000;
  return r;
}
function lanLoad() { call('speedLAN').then(r => { U.lanH = r || []; render(); }).catch(() => {}); }
async function lanRun() {
  const w = U.lanW = { busy: true, phase: 'łączę…', ctl: new AbortController() }; U.lanErr = ''; render();
  let base = '';
  try {
    const t = await call('speedToken');
    base = location.origin === t.base ? '' : t.base;
    const r = await spMeasure({ base, streams: 4, signal: w.ctl.signal, headers: { 'X-Speed-Token': t.token }, start: x => { w.live = x; },
      phase: p => { w.phase = p + '…'; w.cur = null; render(); }, tick: v => { w.cur = v; if (w.live) { if (w.phase.startsWith('pobieranie')) w.live.rr = v * 1e6; else w.live.l = v * 1e6; } render(); } });
    await call('speedLANSave', r);
    lanLoad();
  } catch (e) {
    U.lanErr = w.stopped ? ''
      : e instanceof TypeError && base
      ? `Przeglądarka nie puściła połączenia do ${base} (strona jest na HTTPS, a to zwykłe HTTP w sieci domowej). Chrome i Brave pytają o zgodę na dostęp do urządzeń w sieci lokalnej – zezwól i zmierz jeszcze raz. W Firefoksie otwórz Baldura przez ${base} i zmierz stamtąd.`
      : 'Pomiar przerwany: ' + e.message;
  }
  U.lanW = null; render();
}

// start
call('getState').then(st => { window.onBaldurState(st); setTimeout(bkProbe, 0); }).catch(e => { document.getElementById('root').innerHTML = `<div class="empty bad">${esc(T(e.message))}</div>`; });
if (typeof window.baldurCall !== 'function' && window.EventSource) {
  // strumień stanu; po zerwaniu (restart usługi, uśpiony telefon) – nowy i świeży stan
  let es = null, lastMsg = Date.now();
  const open = () => {
    if (es) es.close();
    es = new EventSource('/events');
    es.onmessage = ev => { lastMsg = Date.now(); window.onBaldurState(JSON.parse(ev.data)); };
    es.onerror = () => { if (es.readyState === 2) setTimeout(() => { call('getState').then(window.onBaldurState).catch(() => {}); open(); }, 3000); };
  };
  open();
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible' && Date.now() - lastMsg > 60000) { call('getState').then(window.onBaldurState).catch(() => {}); open(); }
  });
  if ('serviceWorker' in navigator && location.protocol === 'https:') navigator.serviceWorker.register('/sw.js').catch(() => {});
}
