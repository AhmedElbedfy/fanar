// Shared state, icons, formatting and saving.

export const S = {
  cfg: null, live: new Map(), events: [], stats: {}, nets: [], blind: 0, version: '', build: '', dir: '',
  snmp: { profiles: [] }, snmpLive: {}, // SNMP profiles (masked) and the latest traffic
  now: 'M3 12.500h4l2.500-6.500 4.500 13 2.500-6.500H21',
  map: '', view: 'map', edit: false, tool: '', wall: false, filter: '',
  sel: { kind: '', ids: new Set() }, // kind: dev, link, zone
  on: { cfg() {}, sel() {}, live() {} }, // filled in by app.js
  mode: 'pc', me: null, csrf: '', // server mode: who is signed in, and the CSRF token for changes
}

export const ICON = {
  internet: 'M7 18.5h10a4 4 0 0 0 .7-7.94A6 6 0 0 0 6.2 10 4.3 4.3 0 0 0 7 18.5z',
  firewall: 'M3.500 5h17v14h-17zM3.500 9.700h17M3.500 14.300h17M9 5v4.700M15 5v4.700M6.300 9.700v4.600M12 9.700v4.600M17.700 9.700v4.600M9 14.300V19M15 14.300V19',
  router: 'M12 9.500v-6M9.800 5.700 12 3.500l2.200 2.200M12 14.500v6M9.800 18.300l2.200 2.200 2.200-2.200M3.500 12h6M7.300 9.800 9.500 12l-2.200 2.200M20.500 12h-6M16.700 9.800 14.500 12l2.200 2.200',
  switch: 'M4 8.500h15M16 5.300l3.200 3.200L16 11.700M20 15.500H5M8 12.300l-3.200 3.200L8 18.700',
  ap: 'M4.500 10.500a11 11 0 0 1 15 0M7.700 13.900a6.300 6.300 0 0 1 8.600 0M12 17.800h.01',
  server: 'M5 4.500h14v6.300H5zM5 13.200h14v6.300H5zM8 7.650h.01M8 16.350h.01M12.500 7.650H16M12.500 16.350H16',
  storage: 'M5 7c0-1.700 3.100-3 7-3s7 1.300 7 3-3.100 3-7 3-7-1.300-7-3zM5 7v10c0 1.700 3.100 3 7 3s7-1.300 7-3V7M5 12c0 1.700 3.100 3 7 3s7-1.300 7-3',
  pc: 'M4 5h16v11H4zM8.500 20h7M12 16v4',
  pos: 'M5.500 11h13l1.500 8.500H4zM8 11V4.500h8V11M10.500 7.500h3M9 15h.01M12 15h.01M15 15h.01',
  printer: 'M7.500 9V4h9v5M7 17H4V9h16v8h-3M7.500 13.500h9V20h-9z',
  camera: 'M3.500 8.300 15.800 5l1.900 6.800-12.300 3.300zM17.100 7.400l2.900-.8.800 2.900-2.900.8M10 14v4.500H4M4 16v5',
  phone: 'M6.500 4h3L11 8 9 9.500a11 11 0 0 0 5.500 5.500l1.500-2 4 1.500v3a2 2 0 0 1-2 2A13.500 13.500 0 0 1 4.500 6a2 2 0 0 1 2-2z',
  branch: 'M5 12v8h14v-8M3.500 9.500 5.500 4h13l2 5.500a2.830 2.830 0 0 1-5.660 0 2.830 2.830 0 0 1-5.670 0 2.830 2.830 0 0 1-5.670 0zM10 20v-4.500h4V20',
  other: 'M12 3.500l7.400 4.250v8.500L12 20.500l-7.400-4.250v-8.500zM4.800 7.900 12 12l7.200-4.100M12 12v8.300',

  plus: 'M12 5v14M5 12h14', minus: 'M5 12h14', fit: 'M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5',
  undo: 'M8.500 5 4.500 9l4 4M5 9h9a5.500 5.500 0 0 1 0 11h-4', redo: 'M15.500 5l4 4-4 4M19 9h-9a5.500 5.500 0 0 0 0 11h4',
  sun: 'M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM12 2.500v2M12 19.500v2M2.500 12h2M19.500 12h2M5.300 5.300l1.400 1.400M17.300 17.300l1.400 1.400M5.300 18.700l1.400-1.400M17.300 6.700l1.400-1.400',
  moon: 'M19.500 14A8 8 0 0 1 10 4.500a8 8 0 1 0 9.500 9.500z',
  user: 'M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM4.500 20a7.500 7.500 0 0 1 15 0',
  gear: 'M4 7h9M17 7h3M4 17h3M11 17h9M15 4.800v4.400M9 14.800v4.400',
  search: 'M10.500 4.500a6 6 0 1 0 0 12 6 6 0 0 0 0-12zM15 15l5 5', screen: 'M3.500 5h17v12h-17zM9 20.500h6',
  pencil: 'M4.500 19.500l1-4.200L16 4.800l3.200 3.200L8.700 18.500z', link: 'M7 14.500a2.500 2.500 0 1 0 0 5 2.500 2.500 0 0 0 0-5zM17 4.500a2.500 2.500 0 1 0 0 5 2.500 2.500 0 0 0 0-5zM9 15.500l6-7',
  zone: 'M4 8V5h3M11 5h2M17 5h3v3M20 11v2M20 16v3h-3M13 19h-2M7 19H4v-3M4 13v-2', arrow: 'M6 4l12 7.200-5.200 1.500L10 18z',
  x: 'M6 6l12 12M18 6 6 18', paste: 'M8.500 5H6v15h12V5h-2.500M8.500 3.500h7v3h-7zM9 11h6M9 15h4', scan: 'M12 12l6-6M12 4a8 8 0 1 0 8 8M12 8a4 4 0 1 0 4 4',
  tidy: 'M9.500 4h5v4h-5zM4 16h5v4H4zM15 16h5v4h-5zM12 8v4M6.500 16v-4h11v4',
  list: 'M9 6.500h11M9 12h11M9 17.500h11M4.500 6.500h.01M4.500 12h.01M4.500 17.500h.01',
  bell: 'M6 16.500V11a6 6 0 0 1 12 0v5.500l1.500 2h-15zM10 20.500a2.200 2.200 0 0 0 4 0',
  help: 'M12 3.500a8.500 8.500 0 1 0 0 17 8.500 8.500 0 0 0 0-17zM9.600 9.500a2.500 2.500 0 1 1 3.600 2.200c-.8.400-1.200 1-1.200 1.800v.500M12 16.800h.01',
  check: 'M5 12.500l4.500 4.500L19 7.500', back: 'M14.500 5.500 8 12l6.500 6.500', info: 'M12 3.500a8.500 8.500 0 1 0 0 17 8.500 8.500 0 0 0 0-17zM12 11v5.500M12 7.700h.01',
  auto: 'M4.500 19.500 14 10M12.500 8.500l3 3M17 3.500v3M15.500 5h3M19.500 9.500v2.500M18.250 10.750h2.500M9.500 4v2.500M8.250 5.250h2.500',
  graph: 'M4 19.500h16M5.500 15.500l4-5 3.500 3 6-7',
  wan: 'M12 3.500a8.500 8.500 0 1 0 0 17 8.500 8.500 0 0 0 0-17zM3.500 12h17M12 3.500c2.300 2.400 3.500 5.200 3.500 8.500s-1.200 6.100-3.500 8.500M12 3.500C9.700 5.900 8.500 8.700 8.500 12s1.200 6.100 3.500 8.500',
  clock: 'M12 3.500a8.500 8.500 0 1 0 0 17 8.500 8.500 0 0 0 0-17zM12 7.500V12l3 2',
  map: 'M3.500 6.500l5.500-2 6 2 5.500-2v13l-5.500 2-6-2-5.500 2zM9 4.500v13M15 6.500v13', sample: 'M3.500 6.500l5.500-2 6 2 5.500-2v13l-5.500 2-6-2-5.500 2zM9 4.500v13M15 6.500v13',
}

export const KINDS = [
  ['internet', 'Internet'], ['firewall', 'Firewall'], ['router', 'Router'], ['switch', 'Switch'], ['ap', 'Wi-Fi AP'], ['server', 'Server'], ['storage', 'Storage'],
  ['pc', 'PC'], ['pos', 'POS'], ['printer', 'Printer'], ['camera', 'Camera'], ['phone', 'Phone'], ['branch', 'Branch'], ['other', 'Other'],
]
export const kindName = t => (KINDS.find(k => k[0] === t) || ['', 'Other'])[1]

// What each state means, in the words the window uses to explain it.
export const MEANS = {
  up: 'It answers its checks.',
  warn: 'It answers, but it is slow or one of its port or web checks fails.',
  down: 'It missed several checks in a row, and the path to it works.',
  unreach: 'No answer, because everything upstream of it is down. It gets no alert of its own.',
  unseen: 'No device answers at all, so this PC is probably off the network.',
  unknown: 'Fanar has not finished its first check yet.',
  paused: 'You paused it for planned work, so it is not checked.',
  none: 'It has no IP address or checks, so it is only drawn.',
}

// Common ports, so a number can be shown with what it is for.
export const PORTS = { 21: 'FTP', 22: 'SSH', 23: 'Telnet', 25: 'SMTP', 53: 'DNS', 80: 'HTTP', 443: 'HTTPS', 445: 'file sharing', 541: 'FortiManager', 636: 'LDAPS', 389: 'LDAP', 1433: 'SQL Server', 3306: 'MySQL', 3389: 'Remote Desktop', 5432: 'PostgreSQL', 8080: 'HTTP', 8443: 'HTTPS', 10443: 'SSL VPN' }
export const portName = p => PORTS[p] ? `${p} (${PORTS[p]})` : String(p)

export const STATUS = {
  down: ['Down', 0], unreach: ['Unreachable', 1], warn: ['Warning', 2], unseen: ['Not visible', 3], unknown: ['Checking', 4],
  up: ['Up', 5], paused: ['Paused', 6], none: ['Not monitored', 7],
}

// ---------- DOM helpers. Text always goes in as text, never as HTML. ----------

function fill(el, props, kids) {
  for (const [k, v] of Object.entries(props || {})) {
    if (v == null || v === false) continue
    if (k.startsWith('on')) el.addEventListener(k.slice(2), v)
    else if (k === 'class') el.setAttribute('class', v)
    else if (k === 'value' || k === 'checked' || k === 'disabled' || k === 'selected') el[k] = v
    else if (k === 'style') el.style.cssText = v
    else el.setAttribute(k, v === true ? '' : v)
  }
  for (const c of kids.flat(Infinity)) if (c != null && c !== false) el.append(c.nodeType ? c : String(c))
  return el
}
export const h = (tag, props, ...kids) => fill(document.createElement(tag), props, kids)
export const svg = (tag, props, ...kids) => fill(document.createElementNS('http://www.w3.org/2000/svg', tag), props, kids)
export const icon = n => h('span', { class: 'i', 'aria-hidden': 'true' }, svg('svg', { viewBox: '0 0 24 24' }, svg('path', { d: ICON[n] || ICON.other })))
export const $ = s => document.querySelector(s)
export const dot = s => h('span', { class: 'dot s-' + s })
export const ib = (name, label, on, extra) => h('button', { class: 'ib', type: 'button', title: label, 'aria-label': label, onclick: on, ...extra }, icon(name))
export const btn = (text, on, cls = '', ic) => h('button', { class: 'btn ' + cls, type: 'button', onclick: on }, ic && icon(ic), text)

// One dialog at a time. body and foot are lists of elements.
export function dialog(name, body, foot, width) {
  const dlg = $('#dlg')
  dlg.style.setProperty('--w', (width || 640) + 'px')
  dlg.replaceChildren(h('div', { class: 'dh' }, h('h2', {}, name), ib('x', 'Close', () => dlg.close())), h('div', { class: 'db' }, body), h('div', { class: 'df' }, foot))
  if (!dlg.open) dlg.showModal()
}

// Saved in this browser only: theme, last map, tips already seen.
export const pref = (k, v) => { try { if (v === undefined) return localStorage.getItem('fanar.' + k); localStorage.setItem('fanar.' + k, v) } catch { return null } }

// ---------- Formatting ----------

export const ms = v => v == null || v < 0 ? '' : v < 1 ? '<1 ms' : v < 10 ? v.toFixed(1) + ' ms' : Math.round(v) + ' ms'
export const pct = v => v == null || v < 0 ? '' : v === 100 ? '100%' : (v > 99.99 ? 99.99 : v).toFixed(v >= 10 ? 2 : 1) + '%'
export const now = () => Date.now() / 1000
export function span(s) {
  s = Math.max(0, Math.round(s))
  if (s < 60) return s + ' s'
  if (s < 3600) return Math.floor(s / 60) + ' min'
  if (s < 86400) return Math.floor(s / 3600) + ' h ' + Math.floor(s % 3600 / 60) + ' min'
  return Math.floor(s / 86400) + ' d ' + Math.floor(s % 86400 / 3600) + ' h'
}
const p2 = n => String(n).padStart(2, '0')
export function clock(t, sec) { const d = new Date(t * 1000); return p2(d.getHours()) + ':' + p2(d.getMinutes()) + (sec ? ':' + p2(d.getSeconds()) : '') }
export const dayName = t => new Date(t * 1000).toLocaleDateString('en-GB', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' })
export function when(t) {
  const d = new Date(t * 1000), n = new Date()
  return d.toDateString() === n.toDateString() ? clock(t) : d.toLocaleDateString('en-GB', { day: 'numeric', month: 'short' }) + ' ' + clock(t)
}
export const many = (n, one, more) => n + ' ' + (n === 1 ? one : more || one + 's')
export const uid = () => { const a = crypto.getRandomValues(new Uint32Array(2)); return (a[0].toString(36) + a[1].toString(36)).slice(0, 10) }

// ---------- Looking things up ----------

export const dev = id => S.byId?.get(id)
export const index = () => { S.byId = new Map(S.cfg.devices.map(d => [d.id, d])) }
export const onMap = (d, m = S.map) => !!d.pos[m]
export const mapDevs = (m = S.map) => S.cfg.devices.filter(d => d.pos[m])
// Maps inside maps: Egypt > Cairo > Branch 7 > Rack.
export const mapOf = id => S.cfg.maps.find(m => m.id === id)
export const kidsOf = id => S.cfg.maps.filter(m => m.parent === id)
export function within(id) { // the map and every map inside it
  const out = [], todo = [id], seen = new Set()
  while (todo.length) { const x = todo.shift(); if (seen.has(x)) continue; seen.add(x); out.push(x); todo.push(...kidsOf(x).map(m => m.id)) }
  return out
}
export const devsWithin = id => { const ids = within(id); return S.cfg.devices.filter(d => ids.some(m => d.pos[m])) }
export function mapPath(id) { // from the top map down to this one
  const out = [], seen = new Set()
  for (let m = mapOf(id); m && !seen.has(m.id); m = mapOf(m.parent)) { seen.add(m.id); out.unshift(m) }
  return out
}
export const rootOf = id => mapPath(id)[0]?.id || id
export const monitored = d => (d.addr && (d.ping || d.tcp.length > 0)) || !!d.http
export function stat(d) {
  if (d.paused) return 'paused'
  if (!monitored(d)) return 'none'
  const l = S.live.get(d.id)
  if (!l) return 'unknown'
  if (S.blind && l.sus) return 'unseen'
  return l.s
}
export const worst = list => list.reduce((w, d) => { const s = stat(d); return STATUS[s][1] < STATUS[w][1] ? s : w }, 'none')
// Planned maintenance: Fanar keeps checking but sends no alerts.
// until is unix seconds, 0 means until someone ends it.
export const maintActive = m => !!m?.on && (!m.until || m.until > now())
export const mapInMaint = (id = S.map) => maintActive(S.cfg.maps.find(m => m.id === id)?.maint)
// The device's own switch, or any map it is drawn on.
export function inMaint(d) {
  if (maintActive(d.maint)) return true
  return S.cfg.maps.some(m => d.pos[m.id] && maintActive(m.maint))
}
export function maintEnd(list) { // the latest end, 0 if any has none
  let end = -1
  for (const m of list) if (maintActive(m)) end = !m.until || end === 0 ? 0 : Math.max(end, m.until)
  return end
}
export const untilText = t => t ? `until ${when(t)}` : 'until you end it'
export const MAINT_FOR = [[3600, '1 hour'], [7200, '2 hours'], [14400, '4 hours'], [28800, '8 hours'], [0, 'Until I end it']]
export const startMaint = secs => ({ on: true, until: secs ? Math.round(now()) + secs : 0 })
export const title = d => d.name || d.addr || kindName(d.type)
export function tally(list = S.cfg.devices) {
  const t = { down: 0, unreach: 0, warn: 0, unseen: 0, unknown: 0, up: 0, paused: 0, none: 0 }
  for (const d of list) t[stat(d)]++
  return t
}
export const ups = id => S.cfg.links.filter(l => l.dep && l.b === id).map(l => dev(l.a)).filter(Boolean)
// would a→b as upstream→downstream close a loop?
export function loops(a, b) {
  const seen = new Set(), todo = [a]
  while (todo.length) {
    const x = todo.pop()
    if (x === b) return true
    if (!seen.has(x)) { seen.add(x); for (const l of S.cfg.links) if (l.dep && l.b === x) todo.push(l.a) }
  }
  return false
}

// ---------- Talking to the program ----------

// In server mode every change carries the session's CSRF token. A session
// that ended (401) sends the window back to the sign-in screen.
export async function api(method, path, body) {
  const headers = method === 'GET' ? {} : { 'Content-Type': 'application/json' }
  if (S.csrf && method !== 'GET') headers['X-CSRF-Token'] = S.csrf
  const r = await fetch('/api/' + path, { method, headers, body: method === 'GET' ? undefined : JSON.stringify(body ?? {}) })
  const v = await r.json().catch(() => null)
  if (r.status === 401 && S.mode === 'server' && S.me && !['login', 'setup'].includes(path)) { location.reload(); return new Promise(() => {}) }
  if (!r.ok) throw Object.assign(new Error(v?.error || 'Fanar did not accept that.'), { code: r.status, body: v })
  return v
}

let toastTimer
export function toast(text, action, fn) {
  const t = $('#toast')
  t.replaceChildren(h('span', {}, text), action ? h('button', { type: 'button', onclick: () => { t.classList.remove('on'); fn() } }, action) : '')
  t.classList.add('on')
  clearTimeout(toastTimer)
  toastTimer = setTimeout(() => t.classList.remove('on'), action ? 7000 : 3500)
}

// ---------- Changing the drawing: undo, then save ----------

const undo = [], redo = []
const snap = () => JSON.stringify({ maps: S.cfg.maps, devices: S.cfg.devices, links: S.cfg.links, zones: S.cfg.zones })
export const canUndo = () => undo.length > 0, canRedo = () => redo.length > 0

// begin() before a drag, commit() after it; change() does both around fn.
let held
export const begin = () => { held = snap() }
export function commit(opt = {}) {
  if (held && held !== snap()) {
    undo.push(held)
    if (undo.length > 40) undo.shift()
    redo.length = 0
  }
  held = null
  index()
  S.on.cfg(opt)
  save()
}
export function change(fn, opt) { begin(); fn(S.cfg); commit(opt) }

function travel(from, to) {
  if (!from.length) return
  to.push(snap())
  Object.assign(S.cfg, JSON.parse(from.pop()))
  if (!S.cfg.maps.some(m => m.id === S.map)) S.map = S.cfg.maps[0].id
  index()
  S.sel = { kind: '', ids: new Set() }
  S.on.cfg({})
  save()
}
export const doUndo = () => travel(undo, redo)
export const doRedo = () => travel(redo, undo)

let timer, busy = false, again = false
export const saving = () => busy || !!timer
export function save() { clearTimeout(timer); timer = setTimeout(push, 350) }
async function push() {
  timer = null
  if (busy) { again = true; return }
  busy = true
  try {
    const r = await api('PUT', 'config', S.cfg)
    S.cfg.rev = r.rev
  } catch (e) {
    if (e.code === 409) { await S.on.reload(); toast('The map was changed in another window. Showing the latest version.') }
    else if (e.code === 400 || e.code === 403) { await S.on.reload(); toast(e.message + (/[.!]$/.test(e.message) ? '' : '.')) }
    else if (e.code) toast(e.message)
    else toast('Not saved. Fanar is not running.')
  }
  busy = false
  if (again) { again = false; push() }
}
addEventListener('beforeunload', () => { if (timer) { clearTimeout(timer); fetch('/api/config', { method: 'PUT', keepalive: true, headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': S.csrf || '' }, body: JSON.stringify(S.cfg) }) } })

export function pickSel(kind, ids, add) {
  if (add && S.sel.kind === kind) {
    const s = new Set(S.sel.ids)
    for (const i of ids) s.has(i) && ids.length === 1 ? s.delete(i) : s.add(i)
    S.sel = { kind: s.size ? kind : '', ids: s }
  } else S.sel = { kind: ids.length ? kind : '', ids: new Set(ids) }
  S.on.sel()
}
export const one = () => S.sel.ids.size === 1 ? [...S.sel.ids][0] : null
