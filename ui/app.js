// Start-up, top bar, device list, log, dialogs and live updates.
import { S, h, svg, icon, $, ib, btn, dot, stat, dev, title, tally, worst, mapPath, devsWithin, ms, pct, span, now, when, clock, dayName, many, uid, change, commit, pickSel, one, kindName, KINDS, toast, api, STATUS, MEANS, index, doUndo, doRedo, saving, mapDevs, dialog, pref, maintActive, untilText, inMaint } from './util.js'
import { draw, paint, camera, fit, zoom, tools, setTool, stop, zoomBar, addBlock, newDevice, reveal, addAt, startJoin, lastAt, selPoint, centre } from './map.js'
import { menu, menuOpen } from './menu.js'
import { menuFor, copy, pasteAt, duplicate, canEdit, clipSize, clipText, checkNow, unacked } from './acts.js'
import { range, fileKind, reorder } from './pick.js'
import { panel, panelLive, fold, say, remove, headline, goTo, endMapMaint, setBackdrop } from './panel.js'
import { addDevice, howItWorks } from './add.js'
import { snmpSettings, snmpLive, snmpPanel, discover } from './snmp.js'
import { rates } from './map.js'
import { session, signIn, firstSteps, accountCards, signOut } from './account.js'
import { ispView } from './isp.js'
import { expiryCard } from './expiry.js'
import { policyCards, reportDialog, emailBox, wazuhCard, ack, canAck } from './alerts.js'
import { assetsDialog } from './assets.js'
import { backupCard } from './backup.js'
import { statusCard, snapshotCard } from './keep.js'
import { loadNotes, notesFor, notesDialog } from './incidents.js'
import { nowView, problems } from './now.js'
import { jump, jumpOpen, closeJump } from './jump.js'
import { hover, leave, unpeek, peekOpen } from './peek.js'
import { isAdmin } from './backup.js'

// ---------- Theme, sound, window title ----------

// The theme is day, night, or auto (follow Windows).
const sys = matchMedia('(prefers-color-scheme: light)')
const themeOf = t => t === 'day' || t === 'night' ? t : sys.matches ? 'day' : 'night'
function setTheme(t) { pref('theme', t); document.documentElement.dataset.theme = themeOf(t) }
setTheme(pref('theme') || 'auto')
sys.addEventListener('change', () => { if (!['day', 'night'].includes(pref('theme'))) { setTheme('auto'); if (S.cfg) bar() } })

let ac
addEventListener('pointerdown', () => { ac ||= new AudioContext() }, { once: true })
function chime(bad) {
  if (!ac || !S.cfg.settings.sound) return
  ac.resume()
  ;(bad ? [660, 440] : [523, 784]).forEach((f, i) => {
    const o = ac.createOscillator(), g = ac.createGain(), t = ac.currentTime + i * .19
    o.frequency.value = f; o.type = 'triangle'; o.connect(g).connect(ac.destination)
    g.gain.setValueAtTime(0, t); g.gain.linearRampToValueAtTime(.2, t + .02); g.gain.exponentialRampToValueAtTime(.001, t + .34)
    o.start(t); o.stop(t + .36)
  })
}

let iconText = '', shown = ''
fetch('icon.svg').then(r => r.text()).then(t => { iconText = t; shown = ''; if (S.cfg) badge() })
function badge() {
  const t = tally(), c = S.blind || !(t.up + t.warn + t.down + t.unreach) ? '#b8c7d0' : t.down ? '#ff4b3e' : t.warn ? '#ffc233' : '#3fd07c'
  document.title = (t.down ? `${t.down} down, ` : '') + 'Fanar'
  if (c === shown || !iconText) return
  shown = c
  const url = 'data:image/svg+xml,' + encodeURIComponent(iconText.replaceAll('#3fd07c', c))
  $('#favicon').href = url; $('.brand img').src = url
}

// ---------- Top bar ----------

// Down and up are always shown, even at 0, so the count is never a guess.
const ORDER = ['down', 'unreach', 'warn', 'unseen', 'unknown', 'up', 'paused']
function lamps(click = true) {
  const t = tally()
  return ORDER.filter(s => t[s] || s === 'up' || s === 'down').map(s => h(click ? 'button' : 'span', { class: `lamp s-${s}${t[s] ? '' : ' zero'}`, type: click ? 'button' : null, title: click ? `${STATUS[s][0]}: ${MEANS[s]}\nClick to list them.` : null, onclick: click ? () => { S.filter = S.filter === s && S.view === 'list' ? '' : s; view('list') } : null }, h('span', { class: 'dot' }), h('b', {}, t[s]), h('span', { class: 'w' }, STATUS[s][0].toLowerCase())))
}

const NAV = [['map', 'Map', 'map', 'The network as you drew it'], ['now', 'Now', 'now', 'Only what is down or warning, the longest first'], ['list', 'Devices', 'list', 'Every device, with latency and uptime'], ['isp', 'ISP links', 'wan', 'Loss, latency and jitter of every WAN link'], ['log', 'Alerts', 'bell', 'Renewals, outage notes and everything that changed'], ['settings', 'Settings', 'gear', 'Checks, alerts, colours and backups']]
function nav() {
  const t = tally(), n = t.down + t.warn
  $('#nav').replaceChildren(...NAV.map(([v, name, ic, tip]) => h('button', { type: 'button', title: tip, 'aria-current': S.view === v ? 'page' : null, onclick: () => { if (v !== 'list') S.filter = ''; view(v) } },
    icon(ic), h('span', {}, name), v === 'now' && n ? h('b', { class: 'count' + (t.down ? ' bad' : ''), 'aria-label': many(n, 'problem') }, n) : '')),
  S.build ? h('span', { class: 'ver', title: `Fanar ${S.build}` }, S.build.startsWith('v') ? S.build : S.build.split(' (')[0]) : '')
}

function bar() {
  const onMap = S.view === 'map'
  $('#tabs').hidden = !onMap
  $('#where').hidden = onMap
  $('#where').textContent = NAV.find(n => n[0] === S.view)?.[1] || ''
  if (onMap) {
    const path = mapPath(S.map), top = path[0]?.id || S.map
    const tab = (m, cur, crumb) => h('button', { type: 'button', class: crumb ? 'crumb' : '', 'aria-current': String(cur), dir: 'auto', 'data-map': m.id, onclick: e => { if (!tabMoved) S.on.openMap(m.id) }, oncontextmenu: e => { e.preventDefault(); menu(e.clientX, e.clientY, menuFor({ kind: 'tab', id: m.id }), e.currentTarget) }, onpointerdown: crumb ? null : e => tabDrag(e, m.id) }, crumb ? '' : dot(S.blind ? 'unseen' : worst(devsWithin(m.id).filter(d => !d.paused))), m.name)
    const tabs = []
    for (const m of S.cfg.maps.filter(m => !m.parent)) {
      tabs.push(tab(m, m.id === top && path.length === 1))
      if (m.id === top && path.length > 1) for (const p of path.slice(1)) tabs.push(h('span', { class: 'sepr', 'aria-hidden': 'true' }, '›'), tab(p, p.id === S.map, true))
    }
    // On a phone the tabs don't fit: one list of every map, inside maps indented.
    const tree = [], walk = (id, depth) => { for (const m of S.cfg.maps.filter(m => (m.parent || '') === id)) { tree.push([m, depth]); if (depth < 6) walk(m.id, depth + 1) } }
    walk('', 0)
    $('#mappick').replaceChildren(...tree.map(([m, depth]) => h('option', { value: m.id, selected: m.id === S.map }, '\u2003'.repeat(depth) + m.name + (devsWithin(m.id).some(d => stat(d) === 'down') ? '  (down)' : ''))))
    $('#mappick').onchange = e => S.on.openMap(e.target.value)
    $('#tabs').replaceChildren(...tabs,
      S.edit || S.cfg.maps.length > 1 ? ib('plus', 'Add another map', () => { const m = { id: uid(), name: 'New map' }; S.sel = { kind: '', ids: new Set() }; change(c => { c.maps.push(m); S.map = m.id }); S.on.edit(true); view('map') }) : '')
  }
  $('#lamps').replaceChildren(...lamps())
  nav()
  const night = document.documentElement.dataset.theme === 'night'
  const looker = S.mode === 'server' && S.me?.role === 'viewer' // a viewer looks; operators and admins change the map
  $('#acts').replaceChildren(
    onMap && !looker ? btn(S.edit ? 'Done' : 'Edit map', () => S.on.edit(!S.edit), S.edit ? 'draw' : '', S.edit ? '' : 'pencil') : '',
    looker ? '' : h('button', { class: 'btn main add', type: 'button', title: 'Add a device (N)', onclick: () => S.on.add() }, icon('plus'), h('span', { class: 'w' }, 'Add device')),
    ib('help', 'How Fanar works (?)', howItWorks),
    ib('screen', 'Wall screen (W)', () => wall(true)),
    ib(night ? 'sun' : 'moon', night ? 'Light mode' : 'Dark mode', () => { setTheme(night ? 'day' : 'night'); bar(); if (S.view === 'settings') table() }),
    S.me ? ib('user', `Signed in as ${S.me.name}. Click to sign out.`, () => { if (confirm(`Sign out ${S.me.name}?`)) signOut() }) : '')
  badge()
}

// Drag a top map's tab sideways to put the maps in another order.
let tabMoved = false
function tabDrag(e, id) {
  tabMoved = false
  if (e.button !== 0 || !canEdit() || e.pointerType === 'touch') return
  const x0 = e.clientX, el = e.currentTarget
  let to = null
  const move = m => {
    if (!tabMoved && Math.abs(m.clientX - x0) < 8) return
    tabMoved = true; el.classList.add('moving')
    const t = document.elementFromPoint(m.clientX, m.clientY)?.closest?.('#tabs [data-map]:not(.crumb)')
    for (const b of $('#tabs').querySelectorAll('.dropl,.dropr')) b.classList.remove('dropl', 'dropr')
    to = null
    if (t && t !== el) { const r = t.getBoundingClientRect(), after = m.clientX > r.left + r.width / 2; t.classList.add(after ? 'dropr' : 'dropl'); to = { id: t.dataset.map, after } }
  }
  const up = () => {
    removeEventListener('pointermove', move); removeEventListener('pointerup', up)
    el.classList.remove('moving')
    for (const b of $('#tabs').querySelectorAll('.dropl,.dropr')) b.classList.remove('dropl', 'dropr')
    if (!to) return setTimeout(() => { tabMoved = false })
    const tops = S.cfg.maps.filter(m => !m.parent), i = tops.findIndex(m => m.id === to.id)
    const before = to.after ? tops[i + 1]?.id || '' : to.id
    change(c => { const t = reorder(c.maps.filter(m => !m.parent), id, before); let k = 0; c.maps = c.maps.map(m => m.parent ? m : t[k++]) })
    setTimeout(() => { tabMoved = false })
  }
  addEventListener('pointermove', move); addEventListener('pointerup', up)
}

function banner() {
  const b = $('#banner'), m = S.cfg?.maps.find(m => m.id === S.map)
  const maint = !S.blind && !S.lost && maintActive(m?.maint)
  b.classList.toggle('maint', maint)
  b.hidden = !S.blind && !S.lost && !maint
  if (maint) return b.replaceChildren(h('span', {}, h('b', {}, 'Maintenance. '), `No alerts for this map ${untilText(m.maint.until)}. Fanar still checks every device.`), btn('End now', () => endMapMaint(m.id)))
  if (S.lost) b.replaceChildren(h('b', {}, 'Fanar is not running. '), S.mode === 'server' ? 'What you see is from the last update. Fanar on the server does not answer; this window reconnects when it does.' : 'What you see is from the last update. Start fanar.exe again and this window will reconnect.')
  else if (S.blind) b.replaceChildren(h('b', {}, 'No device answers. '), `This PC may be off the work network, so check its cable, Wi-Fi or VPN. Outages have not been recorded since ${clock(S.blind)}.`)
}

function view(v) {
  if (S.edit && v !== 'map') S.edit = false
  S.view = v
  $('#stage').hidden = v !== 'map'; $('#table').hidden = v === 'map'
  $('#panel').hidden = v === 'settings'
  document.body.dataset.view = v
  hideHits(); unpeek()
  all()
}

function all() { bar(); tools(); banner(); if (S.view === 'map') draw(); else table(); panel(); wallBar() }

// ---------- List and log ----------

let sort = ['status', 1], outages = false, allEvents = null, renew = null, renewAt = 0
const natural = (a, b) => String(a).localeCompare(String(b), 'en', { numeric: true })

const matches = q => d => !q || [d.name, d.addr, kindName(d.type), d.notes].some(t => t.toLowerCase().includes(q))
function found() {
  const q = $('#q').value.trim().toLowerCase()
  return S.cfg.devices.filter(d => (!S.filter || stat(d) === S.filter) && matches(q)(d))
}

function table() { S.view === 'list' ? listView() : S.view === 'settings' ? settingsPage() : S.view === 'isp' ? ispView($('#table')) : S.view === 'now' ? nowView($('#table'), table) : logView() }

// The rows in the order shown, and the row a Shift-click counts from.
let listOrder = [], anchor = ''
const picked = () => S.sel.kind === 'dev' ? S.sel.ids : new Set()
// Click picks one row, Ctrl-click adds or removes a row, Shift-click picks
// every row from the last one clicked.
function rowPick(e, id) {
  const add = e.ctrlKey || e.metaKey
  if (e.shiftKey && anchor) { const ids = range(listOrder, anchor, id); return pickSel('dev', add ? [...new Set([...picked(), ...ids])] : ids) }
  anchor = id
  pickSel('dev', [id], add)
}
function rowKey(e, id) {
  const tr = e.currentTarget
  if (e.key === 'Enter') return rowPick(e, id)
  if (e.key === ' ') { e.preventDefault(); anchor = id; return pickSel('dev', [id], true) }
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    const next = listOrder[listOrder.indexOf(id) + (e.key === 'ArrowDown' ? 1 : -1)]
    if (!next) return
    if (e.shiftKey) { anchor ||= id; pickSel('dev', range(listOrder, anchor, next)) } else { anchor = next; pickSel('dev', [next]) }
    tr.parentElement.querySelector(`tr[data-id="${CSS.escape(next)}"]`)?.focus()
  }
}
function rowMenu(e, id) {
  e.preventDefault()
  if (!picked().has(id)) { anchor = id; pickSel('dev', [id]) }
  menu(e.clientX, e.clientY, menuFor({ kind: 'dev', ids: [...S.sel.ids] }), $('#table'))
}

function listView() {
  const el = $('#table'), keep = el.scrollTop, st = id => S.stats[id] || {}, focus = document.activeElement?.closest?.('#table tr[data-id]')?.dataset.id
  const cols = [
    ['status', 'Status', d => STATUS[stat(d)][1], d => h('span', { class: 'st' }, dot(stat(d)), STATUS[stat(d)][0])],
    ['name', 'Name', d => title(d), d => h('b', { dir: 'auto', style: 'font-weight:600' }, title(d))],
    ['addr', 'Address', d => d.addr, d => d.addr],
    ['type', 'Type', d => kindName(d.type), d => kindName(d.type)],
    ['ms', 'Latency', d => S.live.get(d.id)?.ms ?? -1, d => ms(S.live.get(d.id)?.ms), 'n'],
    ['avg', '24 h average', d => st(d.id).avg24 ?? -1, d => ms(st(d.id).avg24), 'n'],
    ['loss', 'Missed, 24 h', d => st(d.id).loss24 ?? -1, d => pct(st(d.id).loss24), 'n'],
    ['up24', 'Uptime, 24 h', d => st(d.id).up24 ?? -1, d => pct(st(d.id).up24), 'n'],
    ['up7', '7 days', d => st(d.id).up7 ?? -1, d => pct(st(d.id).up7), 'n'],
    ['up30', '30 days', d => st(d.id).up30 ?? -1, d => pct(st(d.id).up30), 'n'],
    ['since', 'Same state for', d => -(S.live.get(d.id)?.since || 0), d => ['none', 'unknown'].includes(stat(d)) ? '' : span(now() - (S.live.get(d.id)?.since || now())), 'n'],
  ]
  const key = cols.find(c => c[0] === sort[0])[2]
  const rows = found().sort((a, b) => { const x = key(a), y = key(b); return ((typeof x === 'number' ? x - y : natural(x, y)) * sort[1]) || natural(title(a), title(b)) })
  listOrder = rows.map(d => d.id)
  const sel = picked(), nSel = rows.filter(d => sel.has(d.id)).length
  const every = h('input', { type: 'checkbox', 'aria-label': 'Select every device shown', checked: nSel > 0 && nSel === rows.length, onclick: e => e.stopPropagation(), onchange: e => pickSel('dev', e.target.checked ? listOrder : []) })
  every.indeterminate = nSel > 0 && nSel < rows.length
  el.replaceChildren(
    h('div', { class: 'tb' }, h('h2', {}, S.filter ? `${STATUS[S.filter][0]}: ${many(rows.length, 'device')}` : many(rows.length, 'device')), sel.size > 1 ? h('span', { class: 'picked' }, `${sel.size} selected`, btn('Clear', () => pickSel('', []))) : '', S.filter ? btn('Show all', () => { S.filter = ''; all() }) : '', S.filter ? h('span', { class: 'dim' }, MEANS[S.filter]) : '', h('span', { class: 'sp' }), btn('Asset details', () => assetsDialog()), btn('Add device', () => S.on.add(), '', 'plus'), rows.length ? btn('Export CSV', () => download(`fanar-devices-${stamp()}.csv`, csv([['Status', 'Name', 'Address', 'Type', 'Latency ms', 'Average ms 24h', 'Missed % 24h', 'Uptime % 24h', 'Uptime % 7d', 'Uptime % 30d', 'In this state since'], ...rows.map(d => { const l = S.live.get(d.id) || {}, s = st(d.id), n = v => v == null || v < 0 ? '' : +v.toFixed(3); return [STATUS[stat(d)][0], title(d), d.addr, kindName(d.type), n(l.ms), n(s.avg24), n(s.loss24), n(s.up24), n(s.up7), n(s.up30), l.since ? iso(l.since) : ''] })]))) : ''),
    rows.length ? h('table', { class: 'devs' }, h('thead', {}, h('tr', {}, h('th', { class: 'pk' }, every), cols.map(([k, t, , , c]) => h('th', { class: c, 'aria-sort': sort[0] === k ? (sort[1] > 0 ? 'ascending' : 'descending') : null }, h('button', { type: 'button', onclick: () => { sort = [k, sort[0] === k ? -sort[1] : c === 'n' ? -1 : 1]; listView() } }, t, sort[0] === k ? (sort[1] > 0 ? ' ↑' : ' ↓') : ''))))),
      h('tbody', {}, rows.map(d => h('tr', { class: `go s-${stat(d)}${sel.has(d.id) ? ' sel' : ''}`, tabindex: '0', 'data-id': d.id, 'aria-selected': String(sel.has(d.id)), onclick: e => rowPick(e, d.id), onkeydown: e => rowKey(e, d.id), oncontextmenu: e => rowMenu(e, d.id), ondblclick: () => { if (Object.keys(d.pos).length) { view('map'); goTo(d.id) } } },
        h('td', { class: 'pk' }, h('input', { type: 'checkbox', checked: sel.has(d.id), 'aria-label': 'Select ' + title(d), tabindex: '-1', onclick: e => { e.stopPropagation(); anchor = d.id; pickSel('dev', [d.id], true) } })), cols.map(c => h('td', { class: c[4], ...(c[0] === 'name' ? { onpointerenter: e => { if (e.pointerType === 'mouse' && !e.buttons) hover(d.id, e.currentTarget) }, onpointerleave: leave } : {}) }, c[3](d)))))))
      : h('div', { class: 'none' }, S.cfg.devices.length ? 'No device matches.' : ['No devices yet. ', h('button', { class: 'lk', type: 'button', onclick: () => S.on.add() }, 'Add the first one'), '.']))
  el.scrollTop = keep
  if (focus) el.querySelector(`tr[data-id="${CSS.escape(focus)}"]`)?.focus({ preventScroll: true })
}

async function logView() {
  const el = $('#table'), keep = el.scrollTop
  if (!allEvents) { try { allEvents = await api('GET', 'events') } catch { allEvents = S.events.slice() } if (S.view !== 'log') return }
  const q = $('#q').value.trim().toLowerCase()
  const list = fold(allEvents.filter(e => (!outages || e.to === 'down' || e.from === 'down') && (!q || (e.name || '').toLowerCase().includes(q) || (dev(e.dev)?.addr || '').includes(q)))).reverse()
  const rows = []
  let day = ''
  for (const e of list.slice(0, 1500)) {
    const d = dayName(e.t)
    if (d !== day) rows.push(h('tr', { class: 'day' }, h('td', { colspan: 4 }, day = d)))
    const [s, what, said] = say(e), x = !e.n && dev(e.dev), nn = e.kind === 'dev' && e.to === 'down' && notesFor(e.dev, e.t), why = nn ? `${said} · ${many(nn.notes.length, 'note')}` : said
    rows.push(h('tr', { class: x ? 'go' : '', onclick: x ? () => pickSel('dev', [x.id]) : null }, h('td', { class: 'dim' }, clock(e.t, true)), h('td', {}, h('span', { class: 'st' }, dot(s), h('span', { dir: 'auto' }, what))), h('td', { class: 'dim' }, x ? x.addr : ''), h('td', { class: 'w' }, why)))
  }
  if (!renew || renewAt < now() - 60) { renew = await expiryCard(); renewAt = now() }
  await loadNotes()
  if (S.view !== 'log') return
  el.replaceChildren(attention(), renew, h('div', { class: 'tb' }, h('h2', {}, 'Everything that changed'), h('div', { class: 'seg' }, [[false, 'Everything'], [true, 'Outages only']].map(([v, t]) => h('button', { type: 'button', 'aria-pressed': String(outages === v), onclick: () => { outages = v; logView() } }, t))), h('span', { class: 'sp' }),
    btn('Uptime report', () => reportDialog(), '', 'graph'), btn('Outage notes', notesDialog, '', 'pencil'), allEvents.length ? btn('Export CSV', () => download(`fanar-log-${stamp()}.csv`, csv([['Time', 'Device', 'Address', 'From', 'To', 'Reason', 'Seconds in previous state'], ...allEvents.filter(e => !outages || e.to === 'down' || e.from === 'down').map(e => { const d = dev(e.dev); return e.kind === 'dev' ? [iso(e.t), d ? title(d) : e.name, d?.addr || '', STATUS[e.from]?.[0] || '', STATUS[e.to]?.[0] || '', e.reason || '', e.dur || ''] : [iso(e.t), say(e)[1], '', '', '', say(e)[2], e.dur || ''] })]))) : ''),
    rows.length ? h('table', {}, h('tbody', {}, rows)) : h('div', { class: 'none' }, q || outages ? 'Nothing matches.' : 'Nothing has happened yet. Every change of state is listed here.'))
  el.scrollTop = keep
}

// The top of the Alerts page: one line on what is wrong now, with the way to
// the Now page, where each problem has its buttons, and how alerts reach you.
function attention() {
  const list = problems(), cut = S.cfg.devices.filter(d => stat(d) === 'unreach').length, st = S.cfg.settings
  const how = h('p', { class: 'dim' }, 'Fanar alerts you when a device goes down and when it comes back',
    st.popups || st.sound || S.alerts?.telegram?.on || S.alerts?.discord?.on || S.alerts?.email?.on ? ` (${[st.popups && 'a Windows notification', st.sound && 'a sound', S.alerts?.telegram?.on && 'Telegram', S.alerts?.discord?.on && 'Discord', S.alerts?.email?.on && 'email'].filter(Boolean).join(', ').replace(/, ([^,]*)$/, ' and $1')}). ` : '. Notifications and sound are off. ',
    h('button', { class: 'lk', type: 'button', onclick: () => view('settings') }, 'Change this in Settings'), '.')
  if (!list.length && !cut && !S.blind) return h('div', { class: 'now ok' }, h('h2', {}, 'Nothing needs attention'), h('p', {}, headline() + '.'), how)
  return h('div', { class: 'now' }, h('div', { class: 'tb' }, h('h2', {}, `Needs attention: ${headline()}`), h('span', { class: 'sp' }), btn('Open Now', () => view('now'), 'main', 'now')),
    h('p', {}, 'The Now page lists each one, the longest first, with Acknowledge, Check now, maintenance and notes.'), how)
}

const p2 = n => String(n).padStart(2, '0')
const iso = t => { const d = new Date(t * 1000); return `${d.getFullYear()}-${p2(d.getMonth() + 1)}-${p2(d.getDate())} ${clock(t, true)}` }
const stamp = () => iso(now()).slice(0, 10)
// A leading = + - @ would run as a formula in Excel, so it is quoted away.
const csv = rows => '﻿' + rows.map(r => r.map(v => { let s = String(v ?? ''); if (typeof v !== 'number' && /^[=+\-@\t]/.test(s)) s = "'" + s; return /[",\n]/.test(s) ? `"${s.replaceAll('"', '""')}"` : s }).join(',')).join('\r\n')
function download(name, text, type = 'text/csv') {
  const a = h('a', { href: URL.createObjectURL(new Blob([text], { type })), download: name })
  a.click(); setTimeout(() => URL.revokeObjectURL(a.href), 5000)
}

// ---------- Dialogs ----------

const dlg = $('#dlg')
dlg.addEventListener('pointerdown', e => { if (e.target === dlg) dlg.close() })

const upstreams = () => S.cfg.devices.filter(d => ['firewall', 'router', 'switch', 'internet', 'ap', 'server'].includes(d.type)).sort((a, b) => natural(title(a), title(b)))
const options = () => {
  const type = h('select', {}, KINDS.map(([k, n]) => h('option', { value: k, selected: k === 'branch' }, n)))
  const up = h('select', {}, h('option', { value: '' }, 'Nothing'), upstreams().map(d => h('option', { value: d.id }, title(d))))
  const zone = h('input', { type: 'text', dir: 'auto', placeholder: 'No area' })
  return { type, up, zone, row: h('div', { style: 'display:grid;grid-template-columns:1fr 1fr 1fr;gap:12px' }, h('label', { class: 'f' }, h('span', {}, 'Type'), type), h('label', { class: 'f' }, h('span', {}, 'Connect them behind'), up), h('label', { class: 'f' }, h('span', {}, 'Put them in an area'), zone)) }
}

const IP = /^(?:\d{1,3}\.){3}\d{1,3}$/, HOST = /^(?=.*[a-z])[a-z0-9_-]+(?:\.[a-z0-9_-]+)+$/i
const isIP = s => IP.test(s) && s.split('.').every(n => +n < 256)
function readList(text) {
  const rows = text.split(/\r?\n/).filter(l => l.trim()).map(l => (l.includes('\t') ? l.split('\t') : /[,;]/.test(l) ? l.split(/[,;]/) : l.trim().split(/\s{2,}|\s+(?=\d{1,3}(?:\.\d{1,3}){3})|(?<=\d{1,3}(?:\.\d{1,3}){3}(?:\/\d+)?)\s+/)).map(c => c.trim().replace(/^"|"$/g, '')))
  const bare = c => c.replace(/\/\d{1,2}$/, '')
  return rows.map(cells => {
    let i = cells.findIndex(c => isIP(bare(c)))
    if (i < 0) i = cells.findIndex(c => HOST.test(c))
    if (i < 0) return { cells }
    const name = cells.filter((c, j) => j !== i && c && !isIP(bare(c))).slice(0, 2).join(' ')
    return { cells, addr: bare(cells[i]), name: name || bare(cells[i]) }
  })
}

S.on.paste = (text = '') => {
  const o = options(), area = h('textarea', { rows: 7, dir: 'auto', spellcheck: 'false', placeholder: 'Branch 1\t10.1.0.1\nBranch 2\t10.2.0.1', 'aria-label': 'Devices to add', value: text }), out = h('div'), note = h('span', { class: 'dim' }), add = btn('Add devices', go, 'main')
  let list = []
  function read() {
    const have = new Set(S.cfg.devices.map(d => d.addr).filter(Boolean)), seen = new Set(), rows = readList(area.value)
    const skip = { none: 0, dupe: 0 }
    list = rows.filter(r => { if (!r.addr) return skip.none++, false; if (have.has(r.addr) || seen.has(r.addr)) return skip.dupe++, false; return seen.add(r.addr) })
    out.replaceChildren(list.length ? h('div', { class: 'scroll' }, h('table', {}, h('thead', {}, h('tr', {}, h('th', {}, 'Name'), h('th', {}, 'Address'))), h('tbody', {}, list.map(r => h('tr', {}, h('td', { dir: 'auto' }, r.name), h('td', {}, r.addr)))))) : '')
    note.textContent = [skip.none && many(skip.none, 'line') + ' without an address', skip.dupe && many(skip.dupe, 'address', 'addresses') + ' already added'].filter(Boolean).join(', ')
    add.disabled = !list.length; add.textContent = list.length ? `Add ${many(list.length, 'device')}` : 'Add devices'
  }
  function go() {
    dlg.close(); ready()
    addBlock(list.map(r => newDevice(o.type.value, 0, 0, { name: r.name.slice(0, 80), addr: r.addr })), { up: o.up.value, zone: o.zone.value.trim() })
    toast(`${many(list.length, 'device')} added`, 'Undo', doUndo)
  }
  area.addEventListener('input', read)
  dialog('Paste a list of devices', [h('p', { class: 'dim', style: 'margin-bottom:12px' }, 'Copy rows from Excel, Google Sheets or a CSV file. Fanar finds the IP address in each row and uses the text beside it as the name.'), area, o.row, out], [note, btn('Cancel', () => dlg.close()), add])
  read(); area.focus()
}

S.on.scan = () => {
  const o = options(), net = h('input', { type: 'text', value: S.nets[0] || '', placeholder: '10.20.30.0/24 or 192.168.x.200-210', spellcheck: 'false', 'aria-label': 'Subnet or pattern', list: 'nets', onkeydown: e => { if (e.key === 'Enter') start() }, oninput: () => { plan = null; clearTimeout(ahead); ahead = setTimeout(preview, 300) } }), out = h('div'), note = h('span', { class: 'dim' }), add = btn('Add devices', go, 'main'), run = btn('Scan', start)
  let found = [], picked = new Set(), timer, ahead, plan = null
  const secs = n => n < 90 ? `${n} seconds` : `${Math.round(n / 60)} minutes`
  // preview shows how many addresses the text covers before anything is sent.
  async function preview() {
    plan = null
    if (!net.value.trim()) { note.textContent = ''; return }
    try {
      plan = await api('POST', 'scan/preview', { net: net.value })
      note.textContent = `${plan.count.toLocaleString()} ${plan.count === 1 ? 'address' : 'addresses'}${plan.subnets > 1 ? ` in ${plan.subnets} subnets` : ''}, ${plan.first}${plan.count > 1 ? ` to ${plan.last}` : ''}. At most about ${secs(plan.seconds)}.`
    } catch (e) { note.textContent = e.message }
  }
  o.type.value = 'pc'
  add.disabled = true
  function count() { add.disabled = !picked.size; add.textContent = picked.size ? `Add ${many(picked.size, 'device')}` : 'Add devices' }
  async function start() {
    clearTimeout(timer); clearTimeout(ahead)
    if (!plan) await preview()
    if (!plan) return
    if (plan.confirm && !confirm(`Ping ${plan.count.toLocaleString()} addresses in ${many(plan.subnets, 'subnet')}, from ${plan.first} to ${plan.last}? It sends one ping to each, at most 200 a second, and takes up to about ${secs(plan.seconds)}.`)) return
    try { await api('POST', 'scan', { net: net.value, confirm: plan.confirm }) } catch (e) { note.textContent = e.message; return }
    picked = new Set(); run.disabled = true; note.textContent = ''; poll(true)
  }
  async function poll(fresh) {
    if (!dlg.open) return
    const v = await api('GET', 'scan').catch(() => null)
    if (!v) return
    const have = new Map(S.cfg.devices.filter(d => d.addr).map(d => [d.addr, d]))
    if (!v.busy) {
      found = [...v.found.filter(f => !have.has(f.ip)), ...v.found.filter(f => have.has(f.ip))]; picked = new Set(found.filter(f => !have.has(f.ip)).map(f => f.ip)); run.disabled = false
      out.replaceChildren(found.length ? h('div', { class: 'scroll' }, h('table', {}, h('thead', {}, h('tr', {}, h('th', {}, h('input', { type: 'checkbox', checked: picked.size > 0, 'aria-label': 'Select all', onchange: e => { out.querySelectorAll('tbody input:not(:disabled)').forEach(i => { i.checked = e.target.checked; i.checked ? picked.add(i.value) : picked.delete(i.value) }); count() } })), h('th', {}, 'Address'), h('th', {}, 'Name in DNS'), h('th', { class: 'n' }, 'Latency'))),
        h('tbody', {}, found.map(f => h('tr', {}, h('td', {}, h('input', { type: 'checkbox', value: f.ip, checked: picked.has(f.ip), disabled: have.has(f.ip), 'aria-label': f.ip, onchange: e => { e.target.checked ? picked.add(f.ip) : picked.delete(f.ip); count() } })), h('td', {}, f.ip), h('td', { class: 'w' }, have.has(f.ip) ? h('span', { class: 'dim' }, `Already added: ${title(have.get(f.ip))}`) : f.name), h('td', { class: 'n' }, ms(f.ms))))))) : h('p', { class: 'dim', style: 'margin-top:14px' }, `Nothing on ${v.net} answered a ping.`))
      note.textContent = `${found.length} of ${v.total} addresses answered`; count(); return
    }
    if (fresh) out.replaceChildren(h('div', { class: 'bar' }, h('i', { style: 'width:0' })))
    const b = out.querySelector('.bar i'); if (b) b.style.width = 100 * v.done / v.total + '%'
    note.textContent = `${v.done} of ${v.total} checked, ${v.found.length} answered`
    timer = setTimeout(poll, 350)
  }
  function go() {
    dlg.close(); ready()
    const list = found.filter(f => picked.has(f.ip))
    addBlock(list.map(f => newDevice(o.type.value, 0, 0, { name: f.name ? f.name.split('.')[0] : f.ip, addr: f.ip })), { up: o.up.value, zone: o.zone.value.trim() })
    toast(`${many(list.length, 'device')} added`, 'Undo', doUndo)
  }
  dialog('Scan a subnet or a pattern', [h('p', { class: 'dim', style: 'margin-bottom:8px' }, 'Fanar pings each address once and looks up its name. Type a subnet up to a /20, or a pattern for the same addresses in many subnets.'),
    h('ul', { class: 'dim small', style: 'margin:0 0 12px 18px' },
      h('li', {}, h('code', {}, '192.168.x.200-210'), ': .200 to .210 in every subnet from 192.168.0 to 192.168.255'),
      h('li', {}, h('code', {}, '10.1-40.0.254'), ': the .254 of 10.1.0 to 10.40.0'),
      h('li', {}, h('code', {}, '10.20.1,5,9.1'), ': a list. Put several subnets or patterns apart with spaces. Up to 16,384 addresses; more than 1,024 asks first.')), h('div', { style: 'display:flex;gap:8px' }, net, run, h('datalist', { id: 'nets' }, S.nets.map(n => h('option', { value: n })))), o.row, out], [note, btn('Cancel', () => dlg.close()), add])
  preview()
}
const ready = () => { if (S.view !== 'map') view('map') }

// A map saved from Fanar, from Settings or dropped on the window. It takes
// the place of the whole map, so a dropped file asks first. Ctrl Z undoes it.
function openMapFile(text, ask) {
  let v
  try { v = JSON.parse(text) } catch { v = null }
  if (!Array.isArray(v?.devices) || !Array.isArray(v?.maps) || !v.maps.length) return toast('That is not a Fanar map file.')
  if (ask && !confirm(`Replace the whole map with the ${many(v.devices.length, 'device')} in this file? Ctrl Z puts it back.`)) return
  const d = { devices: [], links: [], zones: [], maps: [], ...v }
  for (const x of d.devices) { x.tcp ||= []; x.pos ||= {} }
  change(c => { Object.assign(c, { maps: d.maps, devices: d.devices, links: d.links, zones: d.zones }); S.map = d.maps[0].id })
  S.sel = { kind: '', ids: new Set() }; view('map'); fit(); toast(`${many(d.devices.length, 'device')} loaded`, 'Undo', doUndo)
}

function settingsPage() {
  const el = $('#table'), keep = el.scrollTop, s = S.cfg.settings
  const num = (label, key, lo, hi, help) => h('label', { class: 'f' }, h('span', {}, label), h('input', { type: 'number', min: lo, max: hi, value: s[key], onchange: e => { const v = Math.round(+e.target.value); if (v >= lo && v <= hi) change(() => { s[key] = v }); else { e.target.value = s[key]; toast(`Use a number from ${lo} to ${hi}.`) } } }), h('span', { class: 'help' }, help))
  const ck = (label, key, help) => h('label', { class: 'ck' }, h('input', { type: 'checkbox', checked: s[key], onchange: e => { change(() => { s[key] = e.target.checked }); if (key === 'sound' && e.target.checked) chime(false) } }), h('span', {}, label, help && h('span', { class: 'help', style: 'margin-top:0' }, help)))
  const file = h('input', { type: 'file', accept: '.json,application/json', hidden: true, onchange: async () => { openMapFile(await file.files[0].text()); file.value = '' } })
  const theme = pref('theme') === 'day' || pref('theme') === 'night' ? pref('theme') : 'auto'
  const card = (name, lead, ...kids) => h('section', { class: 'card' }, h('h3', {}, name), lead && h('p', { class: 'dim' }, lead), ...kids)
  const server = S.mode === 'server', admin = !server || S.me?.role === 'admin'
  const about = server
    ? `Fanar ${S.build || S.version}, server mode. It is served over HTTPS to the office network only, and everyone signs in. Passwords are hashed with Argon2id, and the keys it keeps (SNMP profiles, the Telegram bot token, the Discord webhook, the email password or client secret, backup logins) are sealed with Windows DPAPI. Fanar never changes a device. It signs in only for a configuration backup an admin turned on, and only reads.`
    : `Fanar ${S.build || S.version}. The window is served on this PC only, so other PCs cannot open it. Fanar never changes a device. It signs in only for a configuration backup you turned on, and only reads. The keys it keeps (SNMP profiles, a Telegram bot token, a Discord webhook, an email password or client secret, backup logins) are sealed with Windows DPAPI.`
  const appearance = card('Appearance', 'Auto follows the Windows setting for light or dark apps.',
    h('div', { class: 'seg', role: 'group', 'aria-label': 'Colours', style: 'margin-top:10px' }, [['auto', 'Auto'], ['day', 'Light'], ['night', 'Dark']].map(([v, t]) => h('button', { type: 'button', 'aria-pressed': String(theme === v), onclick: () => { setTheme(v); bar(); settingsPage() } }, t))))
  const how = card('How Fanar works', 'What it checks, how often, what the colours mean, and what it never does.',
    h('div', { class: 'row', style: 'margin-top:10px' }, btn('Read how it works', howItWorks, '', 'help')))
  const aboutCard = card('About', about, server ? '' : h('div', { class: 'row', style: 'margin-top:10px' }, btn('Quit and stop monitoring', async () => { if (saving()) await new Promise(r => setTimeout(r, 800)); await api('POST', 'quit').catch(() => {}) }, 'warnout')))
  const wz = h('div')
  if (admin) wazuhCard(card).then(b => wz.replaceWith(b))
  if (!admin) {
    el.replaceChildren(h('div', { class: 'page' }, ...accountCards(card), appearance, how, aboutCard))
    el.scrollTop = keep
    return
  }
  el.replaceChildren(h('div', { class: 'page' },
    ...accountCards(card),
    card('Checks', `Right now Fanar checks each device every ${s.interval} seconds and calls it down after ${many(s.fails, 'missed check')} in a row.`,
      h('div', { class: 'two' }, num('Check every (seconds)', 'interval', 5, 3600, 'A device can have its own value.'), num('Down after (missed checks)', 'fails', 1, 10, 'After one miss, Fanar checks again every 3 seconds to be sure.'),
        num('Wait for an answer (ms)', 'timeout', 200, 10000, 'Raise it for satellite or 4G links.'), num('Slow above (ms)', 'slowMs', 1, 10000, 'Three slow checks in a row show a warning.'))),
    card('Alerts', 'When a device goes down or comes back. A device that keeps going down and up alerts once, then waits until it is steady. Devices in maintenance send no alerts. Quiet hours and escalation are in the next card.',
      server ? '' : ck('Show a Windows notification', 'popups'), ck('Play a sound in this window', 'sound'),
      h('div', { class: 'two', style: 'margin-top:8px' }, num('Warn before renewals (days)', 'warnDays', 1, 180, 'Certificates, licenses and dates. Again 7 days ahead, and when expired.')), ...remoteAlerts()),
    ...policyCards(card, num, ck),
    wz,
    backupCard(card, s, change),
    statusCard(card, s, change),
    snapshotCard(card),
    card('ISP links', `Each round, Fanar sends ${s.wanPings} pings, one after another, to the far side of every ISP link, and keeps loss, latency and jitter. A link is poor after three poor rounds in a row.`,
      h('div', { class: 'two' }, num('Round every (seconds)', 'wanEvery', 30, 600, 'Each link can have its own limits, in Edit.'), num('Pings each round', 'wanPings', 3, 20, 'More pings show loss more precisely.'))),
    card('SNMP graphs', `Fanar asks each device that has an SNMP profile for its port traffic, uptime, CPU and memory, every ${s.snmpEvery} seconds. It only reads, and never changes anything on a device.`,
      ...snmpSettings(num)),
    appearance,
    card('Your map', `Fanar keeps everything in ${S.dir}, and keeps a copy of the map for each of the last 14 days it changed.`,
      h('div', { class: 'row', style: 'margin-top:10px' }, btn('Download the map', () => download(`fanar-map-${stamp()}.json`, JSON.stringify(S.cfg, null, 1), 'application/json')), btn('Load a map file', () => file.click()), file)),
    how, aboutCard))
  el.scrollTop = keep
}

// ---------- Telegram and Discord ----------

// The keys never come back from Fanar: only whether one is saved and its
// last four characters. A key box left empty keeps the saved key.
function remoteAlerts() {
  const a = S.alerts || { telegram: {}, discord: {} }
  const redraw = v => { if (v) S.alerts = v; if (S.view === 'settings') settingsPage() }
  const save = async (to, body, done) => {
    try { redraw(await api('PUT', 'alerts', { [to]: body })); if (done) toast(done) } catch (e) { toast(e.message) }
  }
  const test = async (to, name) => {
    toast(`Sending a test to ${name}…`)
    try { redraw(await api('POST', 'alerts/test', { to })); toast(`Sent. Look in ${name} for "Test alert from Fanar".`) } catch (e) { toast(e.message); redraw(await api('GET', 'alerts').catch(() => null)) }
  }
  const forget = (to, name, what) => dialog(`Remove the ${name} ${what}?`, [h('p', {}, `Fanar deletes the ${what} from this PC and stops sending alerts to ${name}. To use ${name} again you paste it in again.`)],
    [btn('Cancel', () => $('#dlg').close()), btn('Remove', () => { $('#dlg').close(); save(to, { forget: true }, `${name} removed`) }, 'warnout')], 460)
  const last = s => !s ? '' : h('p', { class: 'last' + (s.ok ? ' dim' : ' bad') }, s.ok ? `Last ${s.test ? 'test' : 'alert'} sent ${when(s.t)}.` : `Last ${s.test ? 'test' : 'alert'} at ${when(s.t)} did not arrive. ${s.error}`)
  const secret = (name, set, end, ph) => h('input', { type: 'password', name, autocomplete: 'off', spellcheck: 'false', placeholder: set ? `Saved${end ? `, ends in ${end}` : ''}. Leave empty to keep it.` : ph })

  const t = a.telegram || {}, tok = secret('tgtoken', t.tokenSet, t.tokenEnd, '123456789:AAx…'), chat = h('input', { type: 'text', name: 'tgchat', value: t.chat || '', placeholder: '-1001234567890 or @yourchannel', autocomplete: 'off', spellcheck: 'false' })
  const tOn = h('input', { type: 'checkbox', checked: !!t.on, onchange: e => save('telegram', { on: e.target.checked, token: tok.value, chat: chat.value }, e.target.checked ? 'Telegram alerts on' : 'Telegram alerts off') })
  const tg = h('div', { class: 'alertsvc' },
    h('h4', {}, 'Telegram', t.tokenSet ? h('span', { class: 'saved' }, t.on ? 'on' : 'saved, off') : h('span', { class: 'dim' }, 'not set up')),
    h('ol', {}, h('li', {}, 'In Telegram, open @BotFather, send /newbot and follow its steps. It gives you a bot token.'),
      h('li', {}, 'Open your new bot and press Start, or add it to a group or make it an admin of a channel.'),
      h('li', {}, 'For the chat id, send the bot a message, then open api.telegram.org/bot<token>/getUpdates in a browser and copy the number after "chat":{"id":. Group ids start with a minus. For a channel you can use @name.')),
    h('div', { class: 'two' }, h('label', { class: 'f' }, h('span', {}, 'Bot token'), tok), h('label', { class: 'f' }, h('span', {}, 'Chat id'), chat)),
    h('label', { class: 'ck' }, tOn, 'Send alerts to Telegram'),
    h('div', { class: 'row', style: 'margin-top:8px' }, btn('Save', () => save('telegram', { on: tOn.checked || !t.tokenSet, token: tok.value, chat: chat.value }, 'Telegram saved'), 'main'),
      t.tokenSet && t.chat ? btn('Send test alert', () => test('telegram', 'Telegram')) : '', t.tokenSet ? btn('Remove', () => forget('telegram', 'Telegram', 'bot token'), 'warnout') : ''),
    last(t.last))

  const d = a.discord || {}, hook = secret('dchook', d.hookSet, d.hookEnd, 'https://discord.com/api/webhooks/…')
  const dOn = h('input', { type: 'checkbox', checked: !!d.on, onchange: e => save('discord', { on: e.target.checked, webhook: hook.value }, e.target.checked ? 'Discord alerts on' : 'Discord alerts off') })
  const dc = h('div', { class: 'alertsvc' },
    h('h4', {}, 'Discord', d.hookSet ? h('span', { class: 'saved' }, d.on ? 'on' : 'saved, off') : h('span', { class: 'dim' }, 'not set up')),
    h('ol', {}, h('li', {}, 'In Discord, open Server Settings, then Integrations, then Webhooks, and press New Webhook.'),
      h('li', {}, 'Pick the channel for alerts, then press Copy Webhook URL and paste it below.')),
    h('label', { class: 'f' }, h('span', {}, 'Webhook address'), hook),
    h('label', { class: 'ck' }, dOn, 'Send alerts to Discord'),
    h('div', { class: 'row', style: 'margin-top:8px' }, btn('Save', () => save('discord', { on: dOn.checked || !d.hookSet, webhook: hook.value }, 'Discord saved'), 'main'),
      d.hookSet ? btn('Send test alert', () => test('discord', 'Discord')) : '', d.hookSet ? btn('Remove', () => forget('discord', 'Discord', 'webhook'), 'warnout') : ''),
    last(d.last))

  return [tg, dc, emailBox(a, { save, test, forget, last, secret }), h('p', { class: 'dim small', style: 'margin-top:12px' }, 'These get the same alerts as the Windows notification, even when notifications are off. The token, the webhook and the email password or secret are kept in alerts.json in Fanar\'s folder, sealed, never in the map file or its backups, and this window only shows the last four characters of the token and the webhook, and never the password. ',
    h('button', { class: 'lk', type: 'button', onclick: howItWorks }, 'How this works'), '.')]
}

// ---------- Wall screen ----------

function wall(on) {
  S.wall = on
  if (on) { S.edit = false; S.sel = { kind: '', ids: new Set() }; view('map'); document.documentElement.requestFullscreen?.().catch(() => {}) } else if (document.fullscreenElement) document.exitFullscreen()
  document.body.classList.toggle('wall', on)
  $('#wall').hidden = !on
  wallBar(); requestAnimationFrame(fit)
}
document.addEventListener('fullscreenchange', () => { if (!document.fullscreenElement && S.wall) wall(false); else requestAnimationFrame(fit) })
function wallBar() {
  if (!S.wall) return
  const bad = S.cfg.devices.filter(d => stat(d) === 'down').map(title)
  $('#wall').replaceChildren(...lamps(false), h('span', { class: 'say', dir: 'auto' }, bad.length ? bad.join(', ') : headline()), h('span', { class: 'clk' }, clock(now())))
}

// ---------- Live updates ----------

async function load() {
  const v = await api('GET', 'state')
  Object.assign(S, { cfg: v.config, events: v.events || [], blind: v.blind, nets: v.nets || [], version: v.version, build: v.build || v.version, dir: v.dir, alerts: v.alerts, snmp: v.snmp || { profiles: [] } })
  S.live = new Map(v.live.map(l => [l.id, l]))
  allEvents = null
  index()
  const want = S.map || pref('map')
  S.map = S.cfg.maps.some(m => m.id === want) ? want : S.cfg.maps[0].id
  stats()
}
async function stats() { S.stats = await api('GET', 'stats').catch(() => S.stats); if (S.view === 'list') listView(); snmpLive() }
// New traffic numbers: redraw the cables, and the open device's SNMP part.
S.on.snmp = () => { if (S.view === 'map') rates(); if (!S.edit && S.sel.kind === 'dev' && one() && dev(one())?.snmp) snmpPanel(dev(one()), true) }
S.on.discover = discover
S.on.reload = async () => { await load(); all() }

let es
function listen() {
  es = new EventSource('/api/stream')
  es.onopen = async () => { if (S.lost) { S.lost = false; await S.on.reload() } }
  es.onerror = () => { setTimeout(() => { if (es.readyState !== 1 && !S.lost) { S.lost = true; banner() } }, 4000); if (es.readyState === 2) setTimeout(listen, 3000) }
  es.onmessage = m => {
    const p = JSON.parse(m.data), was = S.blind
    if (p.rev > S.cfg.rev && !saving()) return S.on.reload()
    const ids = (p.live || []).map(l => { const o = S.live.get(l.id); S.live.set(l.id, l); return { id: l.id, moved: !o || o.s !== l.s || !!o.sus !== !!l.sus || !!o.flap !== !!l.flap } })
    S.blind = p.blind
    if (p.events) {
      S.events.push(...p.events); if (S.events.length > 3000) S.events.splice(0, 1000)
      allEvents?.push(...p.events)
      // A device that keeps going down and up chimes once, when it starts.
      const quiet = e => e.maint || (e.kind === 'dev' && S.live.get(e.dev)?.flap)
      if (p.events.some(e => (e.to === 'down' && !quiet(e)) || e.kind === 'stilldown' || e.kind === 'escalate' || e.kind === 'blind' || e.kind === 'flap' || (e.kind === 'steady' && e.to === 'down') || (e.kind === 'wan' && e.to === 'poor' && !e.maint))) chime(true)
      else if (p.events.some(e => (e.from === 'down' && !quiet(e)) || e.kind === 'sight' || (e.kind === 'steady' && e.to !== 'down'))) chime(false)
    }
    const moved = was !== S.blind || ids.some(i => i.moved) || !!p.events
    if (was !== S.blind) banner()
    if (S.view === 'map') moved ? paint() : paint(ids.map(i => i.id))
    if (moved) { bar(); wallBar(); banner() }
    if (S.view === 'list' && !$('#table').matches(':focus-within')) listSoon()
    if (S.view === 'log' && p.events) logView()
    if (S.view === 'now' && moved) nowSoon()
    if (S.view === 'isp' && p.events?.some(e => e.kind === 'wan')) table()
    if (moved) panelLive(); else if (S.sel.kind === 'dev') panelLive(ids.map(i => i.id))
  }
}
// The Now page waits while you use a list on it, so a choice is never lost.
let nowTimer
const nowSoon = () => { nowTimer ||= setTimeout(() => { nowTimer = null; if (S.view !== 'now') return; if ($('#table').matches(':focus-within') && document.activeElement?.matches('select')) return nowSoon(); table() }, 700) }
let listTimer
const listSoon = () => { listTimer ||= setTimeout(() => { listTimer = null; if (S.view === 'list') listView() }, 1500) }

// Opens a map: from a tab, a crumb, or a map box drawn on its parent.
S.on.openMap = id => {
  if (!S.cfg.maps.some(m => m.id === id)) return
  S.map = id; pref('map', id)
  if (S.sel.kind !== 'dev' || ![...S.sel.ids].every(i => dev(i)?.pos[id])) S.sel = { kind: '', ids: new Set() }
  view('map')
}
S.on.cfg = (o = {}) => { bar(); tools(); banner(); if (S.view === 'map') draw(); else table(); if (!o.keepPanel) panel() }
S.on.sel = () => { if (S.view === 'map') paint(); else if (S.view === 'list') listView(); panel() }
S.on.undo = doUndo
S.on.download = download; S.on.csv = csv
const looking = () => S.mode === 'server' && S.me?.role === 'viewer' && (toast('Only an operator or an admin can change the map.'), true)
S.on.add = () => { if (looking()) return; if (S.wall) wall(false); addDevice(view) }
S.on.view = v => view(v)
S.on.help = howItWorks
S.on.edit = on => { if (on && looking()) return; S.edit = on; S.tool = ''; if (S.view !== 'map' || S.wall) { S.wall && wall(false); S.view = 'map'; $('#stage').hidden = false; $('#table').hidden = true } if (!on && S.sel.kind !== 'dev') S.sel = { kind: '', ids: new Set() }; all() }
S.on.menu = (what, x, y) => menu(x, y, menuFor(what), $('#svg'))
S.on.join = id => startJoin(id)
S.on.addAt = (type, p) => addAt(type, ...p)
S.on.wall = on => wall(on)
S.on.newMapAt = p => {
  const k = { id: uid(), name: `New map ${S.cfg.maps.length + 1}`, parent: S.map, at: p.map(v => Math.round(v / 10) * 10) }
  change(c => c.maps.push(k)); toast(`${k.name} added. Click its box to open it and rename it.`, 'Undo', doUndo)
}

// ---------- Search and keys ----------

// Shows a device: on its map when it is on one, else in the panel.
S.on.showDev = d => { hideHits(); if (Object.keys(d.pos).length) { view('map'); goTo(d.id) } else pickSel('dev', [d.id]) }

// What Search everything (Ctrl K) offers to do: only what this person may do
// now, the same buttons as elsewhere in the window.
function actions() {
  const ed = canEdit(), night = document.documentElement.dataset.theme === 'night', down = unacked(S.cfg.devices)
  return [
    ...NAV.map(([v, name, ic, tip]) => ({ label: name, words: tip + ' page section open show', icon: ic, hint: tip, go: true, run: () => { S.filter = ''; view(v) } })),
    ed && !S.wall && { label: 'Add a device', words: 'new create', icon: 'plus', hint: 'N', run: () => S.on.add() },
    ed && { label: 'Paste a list of devices', words: 'import excel spreadsheet csv bulk many', icon: 'paste', run: () => S.on.paste() },
    isAdmin() && { label: 'Scan a subnet', words: 'discover find network ping sweep range pattern', icon: 'scan', run: () => S.on.scan() },
    ed && { label: S.edit ? 'Stop editing the map' : 'Edit the map', words: 'draw change arrange done', icon: 'pencil', hint: 'E', run: () => S.on.edit(!S.edit) },
    { label: 'Fit the map to the window', words: 'zoom all whole', icon: 'fit', hint: 'F', run: () => { view('map'); fit() } },
    { label: S.wall ? 'Leave the wall screen' : 'Wall screen', words: 'tv display kiosk big full screen noc', icon: 'screen', hint: 'W', run: () => wall(!S.wall) },
    { label: night ? 'Light mode' : 'Dark mode', words: 'theme colour color night day', icon: night ? 'sun' : 'moon', run: () => { setTheme(night ? 'day' : 'night'); bar(); if (S.view === 'settings') table() } },
    { label: 'Check every device now', words: 'refresh ping all again', icon: 'clock', run: () => checkNow(S.cfg.devices) },
    canAck() && down.length && { label: `Acknowledge all ${down.length} down`, words: 'ack acknowledge everything outage', icon: 'check', run: () => ack(down.map(d => d.id)) },
    { label: 'Uptime report', words: 'sla availability pdf weekly report', icon: 'graph', run: () => reportDialog() },
    { label: 'Outage notes', words: 'incident cause notes', icon: 'pencil', run: () => notesDialog() },
    { label: 'How Fanar works', words: 'help keys shortcuts keyboard', icon: 'help', hint: '?', run: () => howItWorks() },
    S.me && { label: 'Sign out', words: 'log out logout leave', icon: 'user', run: () => { if (confirm(`Sign out ${S.me.name}?`)) signOut() } },
  ].filter(Boolean)
}
const openJump = text => { hideHits(); unpeek(); jump(actions, text) }


// On the map and in Settings, matches show in a list under the box.
// In Devices and Alerts the table itself is filtered as you type.
const hits = $('#hits'), q = $('#q')
let hitList = [], hitAt = 0
function hideHits() { hits.hidden = true; q.setAttribute('aria-expanded', 'false') }
function showHits() {
  const text = q.value.trim().toLowerCase()
  if (!text || S.view === 'list' || S.view === 'log' || S.view === 'isp' || !S.cfg) return hideHits()
  const all = S.cfg.devices.filter(matches(text)).sort((a, b) => STATUS[stat(a)][1] - STATUS[stat(b)][1] || natural(title(a), title(b)))
  hitList = all.slice(0, 8); hitAt = Math.max(0, Math.min(hitAt, hitList.length - 1))
  hits.replaceChildren(...(hitList.length ? hitList.map((d, i) => h('button', { type: 'button', role: 'option', class: 'hit s-' + stat(d), 'aria-selected': String(i === hitAt), onpointerdown: e => e.preventDefault(), onclick: () => openHit(d) },
    dot(stat(d)), h('span', {}, h('b', { dir: 'auto' }, title(d)), h('span', { class: 'r' }, [d.addr, kindName(d.type)].filter(Boolean).join(' · '))), h('span', { class: 't' }, STATUS[stat(d)][0]))) : [h('div', { class: 'nohit' }, 'No device matches. Search looks at names, addresses, types and notes.')]),
    all.length > hitList.length ? h('button', { type: 'button', class: 'more', onpointerdown: e => e.preventDefault(), onclick: () => { S.filter = ''; view('list') } }, `Show all ${all.length} in Devices`) : '',
    h('button', { type: 'button', class: 'more', onpointerdown: e => e.preventDefault(), onclick: () => { const t = q.value; q.value = ''; q.blur(); openJump(t) } }, 'Search maps and actions too', h('kbd', {}, 'Ctrl K')))
  hits.hidden = false; q.setAttribute('aria-expanded', 'true')
}
function openHit(d) {
  hideHits(); q.value = ''; q.blur()
  if (Object.keys(d.pos).length) { view('map'); goTo(d.id) } else pickSel('dev', [d.id])
}
q.addEventListener('input', () => { hitAt = 0; if (S.view === 'list' || S.view === 'log' || S.view === 'isp') table(); else showHits() })
q.addEventListener('focus', showHits)
q.addEventListener('blur', () => setTimeout(hideHits, 120))
q.addEventListener('keydown', e => {
  if (e.key === 'Escape') { e.target.value = ''; hideHits(); e.target.blur(); if (S.view === 'list' || S.view === 'log') table() }
  if (!hits.hidden && hitList.length && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) { e.preventDefault(); hitAt = (hitAt + (e.key === 'ArrowDown' ? 1 : hitList.length - 1)) % hitList.length; showHits() }
  if (e.key === 'Enter' && e.target.value.trim()) {
    if (!hits.hidden && hitList.length) return openHit(hitList[hitAt])
    const l = found(); if (l.length === 1) openHit(l[0]); else { S.filter = ''; view('list') }
  }
})
addEventListener('keydown', e => {
  // Ctrl K (or Cmd K): search everything, from anywhere, even while typing.
  if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && e.code === 'KeyK' && S.cfg && !dlg.open) { e.preventDefault(); return jumpOpen() ? closeJump() : openJump() }
  if (dlg.open || menuOpen() || jumpOpen()) return
  if (e.key === 'Escape' && peekOpen()) return unpeek()
  const typing = e.target.matches?.('input,textarea,select')
  // Shift F10 or the menu key: the right-click menu for what is selected.
  if ((e.key === 'F10' && e.shiftKey) || e.key === 'ContextMenu') {
    if (typing || !S.cfg) return
    e.preventDefault()
    if (S.view === 'list') { const r = (document.activeElement?.closest?.('#table tr[data-id]') || $('#table')).getBoundingClientRect(); if (S.sel.kind === 'dev' && S.sel.ids.size) menu(r.left + 40, r.bottom, menuFor({ kind: 'dev', ids: [...S.sel.ids] }), $('#table')); return }
    if (S.view !== 'map') return
    const [x, y] = selPoint()
    return S.on.menu(S.sel.kind === 'dev' && S.sel.ids.size ? { kind: 'dev', ids: [...S.sel.ids] } : { kind: 'map', p: centre() }, x, y)
  }
  if (e.key === 'Escape') {
    if (S.wall) return wall(false)
    if (typing) return e.target.blur()
    if (stop()) return
    if (S.tool) return setTool('')
    if (S.sel.kind) return pickSel('', [])
    if (S.edit) return S.on.edit(false)
  }
  if (typing) return
  const ctrl = e.ctrlKey || e.metaKey, k = e.key.toLowerCase(), code = e.code // code works with an Arabic layout too
  if (ctrl && S.edit && code === 'KeyZ') { e.preventDefault(); return e.shiftKey ? doRedo() : doUndo() }
  if (ctrl && S.edit && code === 'KeyY') { e.preventDefault(); return doRedo() }
  if (ctrl && code === 'KeyA' && (S.view === 'map' || S.view === 'list')) { e.preventDefault(); return pickSel('dev', S.view === 'list' ? listOrder : mapDevs().map(d => d.id)) }
  if (ctrl && S.edit && code === 'KeyD') { e.preventDefault(); if (S.sel.kind === 'dev' && S.sel.ids.size) duplicate(S.sel.ids); return }
  if (ctrl || e.altKey) return
  if (k === '?') return howItWorks()
  if (k === '/' || (code === 'Slash' && !e.shiftKey)) { e.preventDefault(); return $('#q').focus() }
  if (code === 'KeyN' && !S.wall) return S.on.add()
  if (code === 'KeyE') return S.on.edit(!S.edit)
  if (code === 'KeyF') return S.view === 'map' && fit()
  if (code === 'KeyW') return wall(!S.wall)
  if (k === '+' || k === '=') return zoom(1.25)
  if (k === '-') return zoom(1 / 1.25)
  // Delete in the Devices list, for what is ticked there.
  if (S.view === 'list' && (k === 'delete' || k === 'backspace') && S.sel.kind === 'dev' && S.sel.ids.size && canEdit()) return remove()
  if (!S.edit) return
  if (code === 'KeyV') return setTool('')
  if (code === 'KeyC') return setTool('link')
  if (code === 'KeyA') return setTool('zone')
  if (k === 'delete' || k === 'backspace') return remove()
  // Arrows nudge by 10, with Shift by 50.
  const n = e.shiftKey ? 50 : 10, step = { arrowleft: [-n, 0], arrowright: [n, 0], arrowup: [0, -n], arrowdown: [0, n] }[k]
  if (step && S.sel.kind === 'dev') { e.preventDefault(); change(() => { for (const id of S.sel.ids) { const p = dev(id)?.pos[S.map]; if (p) { p[0] += step[0]; p[1] += step[1] } } }, { keepPanel: true }) }
})

// Ctrl C copies the selected devices: their names and addresses as text for a
// spreadsheet, and the devices themselves for Ctrl V on a map.
const textPicked = () => !!getSelection()?.toString()
document.addEventListener('copy', e => {
  if (!S.cfg || dlg.open || e.target.matches?.('input,textarea') || textPicked()) return
  if ((S.view === 'map' || S.view === 'list') && S.sel.kind === 'dev' && S.sel.ids.size) copy(S.sel.ids, e)
})
// Ctrl V while editing a map pastes copied devices where the pointer is. Text
// with IP addresses in it, such as rows from a spreadsheet, opens Paste a
// list with the rows in it.
document.addEventListener('paste', e => {
  if (!S.cfg || dlg.open || e.target.matches?.('input,textarea,select') || !canEdit()) return
  const text = e.clipboardData?.getData('text/plain') || '', ips = /\d{1,3}(?:\.\d{1,3}){3}/.test(text)
  if (S.view === 'map' && S.edit && clipSize() && (text === clipText() || !ips)) { e.preventDefault(); return pasteAt(lastAt) }
  if (ips && (S.view === 'map' || S.view === 'list')) { e.preventDefault(); S.on.paste(text.slice(0, 200000)) }
})

// ---------- Files dropped on the window ----------

// A map file replaces the map (after asking), a CSV or text list opens Paste
// a list, and a PNG or JPEG goes under the map you are looking at. Nothing is
// sent anywhere but to Fanar, and Fanar checks each one as when you pick it.
const veil = h('div', { id: 'drop', hidden: true }, h('div', {}, h('b', {}, 'Drop the file'), h('span', {}, 'A Fanar map file, a CSV or text list of devices, or a PNG or JPEG to put under this map')))
document.body.append(veil)
let veilTimer
const files = e => [...(e.dataTransfer?.types || [])].includes('Files')
addEventListener('dragover', e => {
  if (!files(e) || !S.cfg || dlg.open) return
  e.preventDefault()
  e.dataTransfer.dropEffect = canEdit() ? 'copy' : 'none'
  if (canEdit()) { veil.hidden = false; clearTimeout(veilTimer); veilTimer = setTimeout(() => { veil.hidden = true }, 300) }
})
addEventListener('drop', async e => {
  if (!files(e)) return
  e.preventDefault(); veil.hidden = true
  if (!S.cfg || dlg.open) return
  if (!canEdit()) return toast('Only an operator or an admin can change the map.')
  const f = e.dataTransfer.files[0], kind = f && fileKind(f.name, f.type)
  if (!kind) return toast('Fanar takes a map file (.json), a list of devices (.csv or .txt), or a picture (.png or .jpg).')
  if (kind === 'picture') {
    if (S.view !== 'map') view('map')
    const m = S.cfg.maps.find(m => m.id === S.map)
    if (m.bg && !confirm(`Change the picture under ${m.name}?`)) return
    return setBackdrop(m, f)
  }
  if (f.size > 5 << 20) return toast('That file is too big. Up to 5 MB.')
  const text = await f.text()
  if (kind === 'map') return openMapFile(text, true)
  S.on.paste(text.slice(0, 200000))
})

// ---------- Go ----------

document.querySelectorAll('[data-i]').forEach(e => e.replaceWith(icon(e.dataset.i)))
document.body.dataset.view = 'map'
try {
  const ses = await session()
  if (ses.mode === 'server' && (!ses.me || ses.me.mustChange || ses.me.mustEnroll)) {
    ses.me ? firstSteps(ses.me) : signIn(ses)
  } else {
    await load()
    zoomBar(); all(); listen()
    // A phone opens on what needs attention; the map is one tap away.
    if (matchMedia('(max-width:760px)').matches && !location.hash) view('now')
  }
} catch (e) {
  console.error(e)
  S.lost = true
  $('#banner').hidden = false
  $('#banner').textContent = S.mode === 'server' ? 'Fanar on the server did not answer. Reload this page in a minute.' : 'Fanar did not answer. Close this window and start fanar.exe again.'
}
new ResizeObserver(() => { if (S.view === 'map' && S.cfg) camera() }).observe($('#stage'))
setInterval(() => { if (!S.cfg) return; if (S.view === 'map') paint(); if (S.view === 'isp' && !$('#table').matches(':focus-within')) table(); if (S.view === 'now') nowSoon(); wallBar(); if (!S.edit && !$('#panel').matches(':hover')) panelLive() }, 15000)
setInterval(stats, 60000)
