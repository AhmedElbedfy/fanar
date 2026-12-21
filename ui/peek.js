// Hover cards: rest the mouse on a device, on the map or in Devices, to see
// its last 24 hours, its uptime, its last change and a few quick actions,
// without opening the panel. Mouse only: a touch opens the panel as before.
// The graph uses the same /api/history every role may read; the buttons call
// what the panel calls, so the server checks the role the same way.
import { S, h, svg, dot, stat, dev, title, kindName, STATUS, ms, pct, span, now, clock, when, api, monitored, maintActive, pickSel } from './util.js'
import { place } from './pick.js'
import { canEdit, checkNow, maint, webOf } from './acts.js'
import { ack, canAck } from './alerts.js'
import { say } from './panel.js'

const card = h('div', { id: 'peek', hidden: true, role: 'group' })
document.body.append(card)

const SHOW = 450, HIDE = 220 // ms: wait before showing, and before hiding when the pointer leaves
let cur = '', showT, hideT, anchor = null
const cache = new Map() // id -> { got, v }: the 24-hour history, kept a minute

export const peekOpen = () => !card.hidden
card.addEventListener('pointerenter', () => clearTimeout(hideT))
card.addEventListener('pointerleave', () => leave())

// The pointer is on device id; anchor is the element to put the card beside.
export function hover(id, el) {
  clearTimeout(hideT)
  if (id === cur && !card.hidden) return
  clearTimeout(showT)
  showT = setTimeout(() => { if (el.isConnected && dev(id)) show(id, el) }, SHOW)
}

// The pointer left the device: hide soon, unless it moves onto the card.
export function leave() {
  clearTimeout(showT)
  clearTimeout(hideT)
  hideT = setTimeout(unpeek, HIDE)
}

export function unpeek() {
  clearTimeout(showT); clearTimeout(hideT)
  card.hidden = true; cur = ''; anchor = null
}

function show(id, el) {
  cur = id; anchor = el
  fill(dev(id))
  card.hidden = false
  put()
  history(id)
}

function put() {
  if (!anchor?.isConnected) return unpeek()
  const r = anchor.getBoundingClientRect(), w = card.offsetWidth, ht = card.offsetHeight
  // Beside the device, to the right; flipped left or up when it would not fit.
  const [x, y] = place(r.right + 8, r.top - 6, w, ht, innerWidth, innerHeight, 8)
  card.style.left = (x < r.right && x + w > r.left ? Math.max(8, r.left - w - 8) : x) + 'px'
  card.style.top = y + 'px'
}

// The last change: the newest event for this device, or how long it has had
// the state it has now.
function lastChange(d) {
  const e = [...S.events].reverse().find(e => e.dev === d.id && e.kind === 'dev')
  if (e) { const [s, , r] = say(e); return h('span', {}, dot(s), ' ', r, h('span', { class: 'dim' }, ` · ${when(e.t)}`)) }
  const l = S.live.get(d.id)
  return l?.since ? `${STATUS[stat(d)][0]} since ${clock(l.since)}` : 'No change seen yet'
}

function fill(d) {
  const s = stat(d), l = S.live.get(d.id) || {}, st = S.stats[d.id] || {}, web = webOf(d)
  const tile = (v, t) => h('div', {}, h('b', {}, v || '–'), h('span', {}, t))
  const acts = [
    monitored(d) && !d.paused ? h('button', { class: 'btn', type: 'button', onclick: () => checkNow([d]) }, 'Check now') : '',
    l.s === 'down' && !l.ack && canAck() ? h('button', { class: 'btn', type: 'button', onclick: () => { ack([d.id]); unpeek() } }, 'Acknowledge') : '',
    canEdit() ? maintActive(d.maint) ? h('button', { class: 'btn', type: 'button', onclick: () => { maint([d], null); unpeek() } }, 'End maintenance') : h('button', { class: 'btn', type: 'button', title: 'Checked, but no alerts, for one hour', onclick: () => { maint([d], 3600); unpeek() } }, 'Maintenance 1 h') : '',
    d.http && web ? h('a', { class: 'btn', href: web, target: '_blank', rel: 'noopener noreferrer' }, 'Open page') : '',
    h('button', { class: 'btn main', type: 'button', onclick: () => { unpeek(); pickSel('dev', [d.id]) } }, 'Details'),
  ]
  card.setAttribute('aria-label', title(d))
  card.className = 's-' + s
  card.replaceChildren(
    h('div', { class: 'ph' }, dot(s), h('b', { dir: 'auto' }, title(d)), h('span', { class: 't' }, l.flap ? 'Down and up' : STATUS[s][0] + (l.since && !['none', 'unknown', 'paused'].includes(s) ? ` for ${span(now() - l.since)}` : ''))),
    h('p', { class: 'dim' }, [d.addr, kindName(d.type)].filter(Boolean).join(' · ')),
    h('div', { class: 'ptiles' }, tile(ms(l.ms), 'now'), tile(ms(st.avg24), '24 h average'), tile(pct(st.up24), 'uptime, 24 h')),
    h('div', { class: 'pgraph' }, monitored(d) ? h('span', { class: 'dim' }, 'Loading the last 24 hours') : h('span', { class: 'dim' }, 'Not checked: it has no address.')),
    h('p', { class: 'plast' }, h('span', { class: 'dim' }, 'Last change: '), lastChange(d)),
    h('div', { class: 'row' }, acts))
}

async function history(id) {
  const d = dev(id)
  if (!d || !monitored(d)) return
  let c = cache.get(id)
  if (!c || now() - c.got > 60) {
    try { c = { got: now(), v: await api('GET', `history?id=${encodeURIComponent(id)}&range=24h`) } } catch { return }
    cache.set(id, c)
    if (cache.size > 200) cache.delete(cache.keys().next().value)
  }
  if (cur !== id || card.hidden) return
  card.querySelector('.pgraph')?.replaceChildren(spark(c.v))
  put()
}

// A small graph of the last 24 hours: the latency line, and red where most
// checks in that stretch got no answer.
export function spark(v) {
  const W = 260, H = 46, T = 3, len = 86400, t1 = v.now, t0 = t1 - len
  const pts = (v.points || []).filter(p => p[0] + v.step >= t0)
  if (pts.length < 2) return h('span', { class: 'dim' }, 'The graph appears after a few checks.')
  const top = Math.max(1, ...pts.map(p => p[1])), x = t => (W * Math.max(0, (t - t0) / len)).toFixed(1), y = m => (T + (H - T - 2) * (1 - m / top)).toFixed(1)
  const g = svg('svg', { viewBox: `0 0 ${W} ${H}`, role: 'img', 'aria-label': `Latency over the last 24 hours, up to ${ms(top)}` })
  const wide = Math.max(1.5, W * v.step / len)
  let path = '', last = null, gone = 0
  for (const p of pts) {
    if (p[3] >= 0.5) { g.append(svg('rect', { class: 'gone', x: x(p[0]), y: 0, width: wide.toFixed(1), height: H })); gone++ }
    if (p[1] < 0) { last = null; continue }
    path += (last && p[0] - last < v.step * 3.5 ? 'L' : 'M') + x(p[0]) + ' ' + y(p[1])
    last = p[0]
  }
  g.append(svg('path', { class: 'ln', d: path }))
  return h('div', {}, g, h('div', { class: 'paxis' }, h('span', {}, '24 h ago'), h('span', {}, `peak ${ms(top)}${gone ? ' · red: no answer' : ''}`), h('span', {}, 'now')))
}

addEventListener('scroll', unpeek, true)
addEventListener('blur', unpeek)
