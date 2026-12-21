// The map: drawing, moving, joining.
import { S, h, svg, icon, ICON, KINDS, $, ib, btn, stat, dev, title, mapDevs, worst, tally, kidsOf, devsWithin, mapOf, many, ms, span, now, uid, change, begin, commit, pickSel, one, loops, kindName, monitored, toast, doUndo, doRedo, canUndo, canRedo, inMaint } from './util.js'
import { linkRate, rateText, rateTip, discover } from './snmp.js'
import { moveTo } from './pick.js'
import { hover, leave, unpeek } from './peek.js'

const root = $('#svg'), world = $('#world'), gb = $('#gb'), gr = $('#gr'), gz = $('#gz'), gl = $('#gl'), gn = $('#gn'), go = $('#go'), stage = $('#stage')
const R = 20
let cams = {}
try { cams = JSON.parse(localStorage.getItem('fanar.cams') || '{}') } catch { /* private window */ }
const cam = () => cams[S.map] ||= { x: 0, y: 0, k: 1, fresh: true }
const keepCams = () => { try { localStorage.setItem('fanar.cams', JSON.stringify(cams)) } catch { /* fine */ } }

export function camera() {
  const c = cam()
  world.setAttribute('transform', `translate(${c.x} ${c.y}) scale(${c.k})`)
  world.style.setProperty('--k', c.k)
  $('#grid').setAttribute('patternTransform', `translate(${c.x} ${c.y}) scale(${c.k < .4 ? c.k * 4 : c.k})`)
  let u = 50 * c.k
  while (u < 30) u *= 2
  stage.style.setProperty('--u', u + 'px')
  stage.style.setProperty('--ox', c.x % (u * 2) + 'px')
  stage.style.setProperty('--oy', c.y % (u * 2) + 'px')
  const far = c.k < .62
  if (far !== world.classList.contains('far')) { world.classList.toggle('far', far); for (const [id, g] of nodes) g.querySelector('.name').textContent = label(dev(id)) }
  world.classList.toggle('farther', c.k < .38)
  const pc = $('#zoom .pc')
  if (pc) pc.textContent = Math.round(c.k * 100) + '%'
}
const at = e => { const b = root.getBoundingClientRect(), c = cam(); return [(e.clientX - b.left - c.x) / c.k, (e.clientY - b.top - c.y) / c.k] }
export const centre = () => { const b = root.getBoundingClientRect(), c = cam(); return [(b.width / 2 - c.x) / c.k, (b.height / 2 - c.y) / c.k] }

export function zoom(f, px, py) {
  const b = root.getBoundingClientRect(), c = cam()
  px ??= b.width / 2; py ??= b.height / 2
  const k = Math.min(3, Math.max(.12, c.k * f))
  c.x = px - (px - c.x) * k / c.k; c.y = py - (py - c.y) * k / c.k; c.k = k; delete c.fresh
  camera(); keepCams()
}

export function bounds(list = mapDevs(), zones = S.cfg.zones.filter(z => z.map === S.map)) {
  let a = 1e9, b = 1e9, c = -1e9, d = -1e9
  for (const v of list) { const [x, y] = v.pos[S.map]; a = Math.min(a, x - 55); b = Math.min(b, y - 30); c = Math.max(c, x + 55); d = Math.max(d, y + 62) }
  for (const z of zones) { a = Math.min(a, z.x); b = Math.min(b, z.y); c = Math.max(c, z.x + z.w); d = Math.max(d, z.y + z.h) }
  for (const m of kidsOf(S.map)) if (m.at) { a = Math.min(a, m.at[0] - RW / 2); b = Math.min(b, m.at[1] - RH / 2); c = Math.max(c, m.at[0] + RW / 2); d = Math.max(d, m.at[1] + RH / 2) }
  const bg = mapOf(S.map)?.bg
  if (bg) { a = Math.min(a, bg.x); b = Math.min(b, bg.y); c = Math.max(c, bg.x + bg.w); d = Math.max(d, bg.y + bg.h) }
  return a > c ? null : [a, b, c, d]
}
export function fit() {
  const b = bounds(), r = root.getBoundingClientRect(), c = cam()
  delete c.fresh
  if (!b || !r.width) { Object.assign(c, { x: r.width / 2, y: r.height / 2, k: 1 }); return camera() }
  const left = S.edit ? 190 : 28, w = r.width - left - 28, hh = r.height - 100
  c.k = Math.min(1.25, Math.max(.12, Math.min(w / (b[2] - b[0]), hh / (b[3] - b[1]))))
  c.x = left + (w - (b[0] + b[2]) * c.k) / 2; c.y = 28 + (hh - (b[1] + b[3]) * c.k) / 2
  camera(); keepCams()
}
export function reveal(id) {
  const d = dev(id)
  if (!d) return
  if (!d.pos[S.map]) S.map = Object.keys(d.pos)[0]
  const r = root.getBoundingClientRect(), c = cam(), [x, y] = d.pos[S.map]
  c.k = Math.max(c.k, .9); c.x = r.width / 2 - x * c.k; c.y = r.height / 2 - y * c.k; delete c.fresh
  keepCams()
}
export function flash(id) {
  const g = nodes.get(id)
  if (g) { g.classList.add('found'); setTimeout(() => g.classList.remove('found'), 1700) }
}

// ---------- Drawing ----------

const nodes = new Map(), wires = new Map(), areas = new Map(), regions = new Map()
const RW = 200, RH = 78 // a map inside this one, drawn as one box
const short = (s, n) => [...s].length > n ? [...s].slice(0, n - 1).join('') + '…' : s

// Seen from far away names are larger, so there is room for less of them.
const label = d => short(title(d), world.classList.contains('far') ? 15 : 21)

function subline(d, s, l) {
  if (l.flap && (s === 'up' || s === 'warn' || s === 'down')) return 'flapping'
  if (l.maint && s === 'down') return 'down, maintenance'
  if (l.maint && s !== 'paused' && s !== 'none') return 'maintenance'
  if (s === 'down') return 'down ' + span(now() - l.since)
  if (s === 'unreach') return 'unreachable'
  if (s === 'unseen') return 'not visible'
  if (s === 'paused') return 'paused'
  if (s === 'none') return d.addr || ''
  if (s === 'unknown') return 'checking'
  return ms(l.ms)
}

const zoneAt = (x, y) => S.cfg.zones.filter(z => z.map === S.map && x >= z.x && x <= z.x + z.w && y >= z.y && y <= z.y + z.h).sort((a, b) => a.w * a.h - b.w * b.h)[0]
const inZone = z => mapDevs().filter(d => { const [x, y] = d.pos[S.map]; return x >= z.x && x <= z.x + z.w && y >= z.y && y <= z.y + z.h })

export function draw() {
  unpeek() // the devices are drawn again, so a card would point at nothing
  for (const [m, g] of [[nodes, gn], [wires, gl], [areas, gz], [regions, gr]]) { m.clear(); g.replaceChildren() }
  const here = mapOf(S.map), bg = here?.bg
  gb.replaceChildren(bg ? svg('image', { href: `/api/backdrop?map=${encodeURIComponent(here.id)}&v=${bg.v}`, x: bg.x, y: bg.y, width: bg.w, height: bg.h, preserveAspectRatio: 'none', opacity: 1 - bg.fade / 100, class: 'backdrop' }) : '')
  for (const m of kidsOf(S.map).filter(m => m.at)) {
    const g = svg('g', { 'data-region': m.id, tabindex: '0', role: 'button', 'aria-label': `Open ${m.name}` }, svg('title'),
      svg('rect', { class: 'rbox', x: -RW / 2, y: -RH / 2, width: RW, height: RH, rx: 12 }), svg('rect', { class: 'rbar', x: -RW / 2, y: -RH / 2, width: 7, height: RH, rx: 3 }),
      svg('path', { class: 'ico', d: ICON.map, transform: `translate(${-RW / 2 + 16} -24) scale(.85)` }),
      svg('text', { class: 'rname', x: -RW / 2 + 42, y: -6 }, short(m.name, 18)), svg('text', { class: 'rsub', x: -RW / 2 + 42, y: 14 }), svg('text', { class: 'rgo', x: RW / 2 - 14, y: 5 }, '›'))
    g.addEventListener('keydown', e => { if (e.key === 'Enter') S.on.openMap?.(m.id) })
    regions.set(m.id, g); gr.append(g); placeRegion(m)
  }
  for (const z of S.cfg.zones.filter(z => z.map === S.map).sort((a, b) => b.w * b.h - a.w * a.h)) {
    const g = svg('g', { 'data-zone': z.id }, svg('rect', { class: 'area', rx: 6 }), svg('text', { class: 'lbl' }, z.label), svg('text', { class: 'cnt' }), svg('rect', { class: 'knob', width: 13, height: 13, rx: 3 }))
    areas.set(z.id, g); gz.append(g); placeZone(z)
  }
  for (const l of S.cfg.links) {
    const a = dev(l.a), b = dev(l.b)
    if (!a?.pos[S.map] || !b?.pos[S.map]) continue
    const g = svg('g', { 'data-link': l.id }, svg('path', { class: 'line' }), svg('path', { class: 'tail' }), svg('path', { class: 'hit' }), l.dep && svg('path', { class: 'arrow', d: 'M-5 -5 L6 0 L-5 5z' }), l.label && svg('text', { class: 'lb' }, l.label),
      (l.portA || l.portB) && svg('text', { class: 'rate' }, svg('title')))
    wires.set(l.id, g); gl.append(g); placeLink(l)
  }
  for (const d of mapDevs()) {
    const g = svg('g', { 'data-id': d.id },
      svg('title'), svg('circle', { class: 'flare', r: R }), svg('circle', { class: 'ring', r: R + 5 }), svg('circle', { class: 'disc', r: R }),
      svg('path', { class: 'ico', d: ICON[d.type] || ICON.other, transform: 'translate(-12.6 -12.6) scale(1.05)' }),
      svg('g', { class: 'badge w', transform: 'translate(15 -14)' }, svg('path', { d: 'M0 -9 L9.500 7.500 H-9.500z' }), svg('text', { y: 5.5 }, '!')),
      svg('g', { class: 'badge p', transform: 'translate(15 -14)' }, svg('circle', { r: 8 }), svg('path', { d: 'M-2.500 -3.500v7M2.500 -3.500v7' })),
      svg('text', { class: 'name', y: R + 17 }, label(d)), svg('text', { class: 'sub', y: R + 31 }),
      svg('circle', { class: 'grab', cx: R + 11, r: 8 }), svg('path', { class: 'plus', d: `M${R + 7.5} 0h7M${R + 11} -3.500v7` }))
    nodes.set(d.id, g); gn.append(g); placeNode(d)
  }
  paint()
  if (cam().fresh && stage.clientWidth) fit(); else camera()
  emptyState()
}

function placeRegion(m) { regions.get(m.id)?.setAttribute('transform', `translate(${m.at[0]} ${m.at[1]})`) }
function placeNode(d) { const [x, y] = d.pos[S.map]; nodes.get(d.id)?.setAttribute('transform', `translate(${x} ${y})`) }
function placeZone(z) {
  const g = areas.get(z.id), [r, t, c, k] = g.children
  for (const [a, v] of [['x', z.x], ['y', z.y], ['width', z.w], ['height', z.h]]) r.setAttribute(a, v)
  t.setAttribute('x', z.x + 12); t.setAttribute('y', z.y + 22)
  c.setAttribute('x', z.x + z.w - 12); c.setAttribute('y', z.y + 21)
  k.setAttribute('x', z.x + z.w - 8); k.setAttribute('y', z.y + z.h - 8)
}

// A cable leaves the upper device, runs along a shared level just above the
// lower one, then drops into it, so many branches share one trunk line. It
// starts under the upper device's label so the name stays readable.
const FOOT = 56
function route([x1, y1], [x2, y2]) {
  const dx = x2 - x1, dy = y2 - y1
  if (dy >= 100 && Math.abs(dx) < 6) {
    const r = R + 1.5, s = y1 + FOOT, m = Math.min(y2 - 42, y2 - r)
    return { full: `M${x1} ${s}L${x2} ${y2 - r}`, tail: `M${x2} ${Math.max(s, m)}V${y2 - r}`, mid: [x2, (Math.max(s, m) + y2 - r) / 2 + 2], ang: 90 }
  }
  if (Math.abs(dy) < 100 || (dy > 0 && Math.abs(dx) < 6)) {
    const L = Math.hypot(dx, dy) || 1, ux = dx / L, uy = dy / L, r = R + 1.5
    const s = [x1 + ux * r, y1 + uy * r], e = [x2 - ux * r, y2 - uy * r], m = Math.min(46, L / 2 - r)
    const q = [e[0] - ux * m, e[1] - uy * m]
    return { full: `M${s}L${e}`, tail: `M${q}L${e}`, mid: [(s[0] + e[0]) / 2, (s[1] + e[1]) / 2], ang: Math.atan2(dy, dx) * 180 / Math.PI }
  }
  if (dy < 0) { // the far end is above: same shape, seen from the other side
    const p = route([x2, y2], [x1, y1])
    return { ...p, tail: `M${x2} ${y2 + FOOT}V${y2 + FOOT + 10}`, ang: p.ang + 180 }
  }
  const bus = y2 - 42, c = Math.min(8, Math.abs(dx) / 2), hx = dx > 0 ? 1 : -1, r = R + 1.5
  return {
    full: `M${x1} ${Math.min(y1 + FOOT, bus - c)}V${bus - c}Q${x1} ${bus} ${x1 + hx * c} ${bus}H${x2 - hx * c}Q${x2} ${bus} ${x2} ${bus + c}V${y2 - r}`,
    tail: `M${x2} ${bus + c}V${y2 - r}`, mid: [x2, (bus + y2 - r) / 2 + 2], ang: 90,
  }
}
function placeLink(l) {
  const g = wires.get(l.id)
  if (!g) return
  const p = route(dev(l.a).pos[S.map], dev(l.b).pos[S.map])
  g.querySelector('.line').setAttribute('d', p.full); g.querySelector('.hit').setAttribute('d', p.full); g.querySelector('.tail').setAttribute('d', p.tail)
  g.querySelector('.arrow')?.setAttribute('transform', `translate(${p.mid}) rotate(${p.ang})`)
  const t = g.querySelector('.lb'), r = g.querySelector('.rate')
  const ty = p.mid[1] + (p.ang === 90 ? 0 : -7)
  if (t) { t.setAttribute('x', p.mid[0]); t.setAttribute('y', ty) }
  // Traffic sits under the label, or where the label would be.
  if (r) { r.setAttribute('x', p.mid[0]); r.setAttribute('y', t ? ty + 13 : ty) }
}

// What each cable carries, from SNMP. Called when new numbers arrive.
export function rates() {
  for (const l of S.cfg.links) {
    const el = wires.get(l.id)?.querySelector('.rate')
    if (!el) continue
    const r = linkRate(l)
    el.replaceChildren(svg('title', {}, r ? rateTip(r) : `No traffic numbers for ${[l.portA, l.portB].filter(Boolean).join(' or ')} yet`), r ? rateText(r) : '')
    el.setAttribute('class', 'rate' + (r && r.load >= .9 ? ' hot' : r && r.load >= .7 ? ' warm' : ''))
  }
}

export function paint(ids) {
  const selD = S.sel.kind === 'dev' ? S.sel.ids : new Set()
  for (const d of ids ? ids.map(dev).filter(Boolean) : mapDevs()) {
    const g = nodes.get(d.id)
    if (!g) continue
    const s = stat(d), l = S.live.get(d.id) || {}, [x, y] = d.pos[S.map]
    g.setAttribute('class', `node s-${s}${l.flap ? ' flap' : ''}${l.maint || inMaint(d) ? ' maint' : ''}${l.sus && s !== 'unseen' ? ' sus' : ''}${selD.has(d.id) ? ' sel' : ''}${selD.has(d.id) && selD.size === 1 ? ' one' : ''}${zoneAt(x, y) ? ' land' : ''}`)
    g.querySelector('.sub').textContent = subline(d, s, l)
    g.querySelector('title').textContent = [title(d), d.addr, s === 'none' ? 'Not monitored: it has no address' : '', l.flap ? 'Keeps going down and up' : '', l.maint || inMaint(d) ? 'In maintenance: checked, but no alerts' : '', l.why].filter(Boolean).join('\n')
  }
  for (const l of S.cfg.links) {
    const g = wires.get(l.id)
    if (!g) continue
    const a = stat(dev(l.a)), b = stat(dev(l.b)), s = l.dep ? b : (a === 'down' && b === 'down' ? 'down' : 'up')
    const flap = l.dep ? S.live.get(l.b)?.flap : S.live.get(l.a)?.flap || S.live.get(l.b)?.flap
    g.setAttribute('class', `link s-${s}${flap ? ' flap' : ''}${S.sel.kind === 'link' && S.sel.ids.has(l.id) ? ' sel' : ''}`)
  }
  rates()
  for (const m of kidsOf(S.map)) {
    const g = regions.get(m.id)
    if (!g) continue
    const list = devsWithin(m.id).filter(d => monitored(d) && !d.paused), t = tally(list), s = S.blind && list.length ? 'unseen' : worst(list)
    g.setAttribute('class', `region s-${s}${S.sel.kind === 'region' && S.sel.ids.has(m.id) ? ' sel' : ''}`)
    const sub = !list.length ? (kidsOf(m.id).length ? many(kidsOf(m.id).length, 'map') + ' inside' : 'Empty') : t.down ? `${t.down} down of ${list.length}` : t.unreach ? `${t.unreach} unreachable` : t.warn ? `${t.warn} with warnings` : `All ${list.length} up`
    g.querySelector('.rsub').textContent = sub
    g.querySelector('title').textContent = `${m.name}: ${sub}. Click to open.`
  }
  for (const z of S.cfg.zones) {
    const g = areas.get(z.id)
    if (!g) continue
    const list = inZone(z).filter(d => monitored(d) && !d.paused), t = tally(list)
    g.setAttribute('class', `zone s-${worst(list)}${S.sel.kind === 'zone' && S.sel.ids.has(z.id) ? ' sel' : ''}`)
    g.querySelector('.cnt').textContent = !list.length ? '' : t.down ? `${t.down} down` : t.unreach ? `${t.unreach} unreachable` : t.up + t.warn === list.length ? `${list.length} up` : `${t.up + t.warn} of ${list.length} up`
  }
}

// ---------- Adding things ----------

export function newDevice(type, x, y, extra = {}) {
  const n = S.cfg.devices.filter(d => d.type === type).length + 1
  return { id: uid(), name: `${kindName(type)} ${n}`, type, addr: '', ping: true, tcp: [], http: '', interval: 0, slowMs: 0, paused: false, notes: '', snmp: '', pos: { [S.map]: [snap(x), snap(y)] }, ...extra }
}
const snap = v => Math.round(v / 10) * 10

export function join(a, b) {
  if (a === b) return
  if (S.cfg.links.some(l => (l.a === a && l.b === b) || (l.a === b && l.b === a))) return toast('Those two are already connected.')
  change(c => c.links.push({ id: uid(), a, b, dep: !loops(a, b), label: '' }))
}

export function addAt(type, x, y, from) {
  const d = newDevice(type, x, y)
  change(c => { c.devices.push(d); if (from) c.links.push({ id: uid(), a: from, b: d.id, dep: true, label: '' }) })
  pickSel('dev', [d.id])
  const f = $('#panel input[name=name]')
  f?.focus(); f?.select()
}

// Places a block of new devices under what is already drawn.
export function addBlock(list, { up, zone, map = S.map }) {
  const n = list.length, cols = Math.min(n, n <= 8 ? n : Math.min(16, 2 * Math.ceil(Math.sqrt(n * 2) / 2)))
  const w = cols * 130, parent = up && dev(up)?.pos[map], b = bounds()
  const cx = parent ? parent[0] : b ? (b[0] + b[2]) / 2 : 0
  let x0 = snap(cx - w / 2 + 65), y0 = snap((b ? b[3] + (zone ? 110 : 80) : 0))
  change(c => {
    list.forEach((d, i) => { d.pos = { [map]: [x0 + (i % cols) * 130, y0 + Math.floor(i / cols) * 110] }; c.devices.push(d); if (up) c.links.push({ id: uid(), a: up, b: d.id, dep: true, label: '' }) })
    if (zone) c.zones.push({ id: uid(), map, label: zone, x: x0 - 75, y: y0 - 75, w: w + 20, h: Math.ceil(n / cols) * 110 + 50 })
  })
  fit()
}

// Adds what Draw the map for me found: new devices in a tree beside the map,
// cables with their ports, and ports on cables that were already drawn.
// Devices already on the map, by address, stay where they are.
export function addFound(nodes, links, { snmp }) {
  const have = new Map(S.cfg.devices.filter(d => d.addr).map(d => [d.addr, d])), byKey = new Map(), fresh = []
  for (const n of nodes) {
    const old = n.ip && have.get(n.ip)
    if (old) { byKey.set(n.key, old); continue }
    const notes = (n.descr || '').split(/\r?\n/)[0].slice(0, 200)
    const d = newDevice(n.type, 0, 0, { name: n.name.slice(0, 80), addr: n.ip || '', snmp: n.snmp && snmp ? snmp : '', notes: notes ? `Found by Fanar: ${notes}` : '' })
    byKey.set(n.key, d); fresh.push(d)
  }
  const b = bounds()
  change(c => {
    c.devices.push(...fresh)
    for (const l of links) {
      const a = byKey.get(l.a), z = byKey.get(l.b)
      if (!a || !z || a === z) continue
      const ex = c.links.find(x => (x.a === a.id && x.b === z.id) || (x.a === z.id && x.b === a.id))
      if (ex) {
        if (!ex.portA && !ex.portB) [ex.portA, ex.portB] = ex.a === a.id ? [l.portA || '', l.portB || ''] : [l.portB || '', l.portA || '']
        continue
      }
      c.links.push({ id: uid(), a: a.id, b: z.id, dep: !!l.dep && !loops(a.id, z.id), label: '', portA: l.portA || '', portB: l.portB || '' })
    }
    const pos = new Map(), lay = arrange(fresh, [], pos), x0 = b ? b[2] + 160 : 0, y0 = b ? b[1] + 60 : 0
    lay.put(x0, y0)
    for (const d of fresh) d.pos = { [S.map]: (pos.get(d.id) || [x0, y0]).map(v => Math.round(v / 5) * 5) }
  })
  fit()
  return fresh.length
}

// Places one new device: inside an area if one is named, else under its
// upstream device, else under what is already drawn. Returns its map id.
export function placeOne(d, { up, zone, map = S.map }) {
  const z = zone && S.cfg.zones.find(x => x.id === zone)
  if (z) map = z.map
  const others = S.cfg.devices.filter(o => o.pos[map]).map(o => o.pos[map])
  const free = (x, y) => others.every(([a, b]) => Math.abs(a - x) > 100 || Math.abs(b - y) > 80)
  let spot = null
  if (z) {
    for (let y = z.y + 75; !spot && y < z.y + z.h - 30; y += 110) for (let x = z.x + 65; x < z.x + z.w - 50; x += 130) if (free(x, y)) { spot = [x, y]; break }
    if (!spot) spot = [z.x + 65, z.y + z.h + 35]
  } else if (up && dev(up)?.pos[map]) {
    const [px, py] = dev(up).pos[map]
    for (let y = py + 110; !spot && y < py + 2000; y += 110) for (const dx of [0, 130, -130, 260, -260, 390, -390]) if (free(px + dx, y)) { spot = [px + dx, y]; break }
  } else {
    const zs = S.cfg.zones.filter(x => x.map === map)
    if (!others.length && !zs.length) spot = [0, 0]
    else {
      const xs = [...others.map(p => p[0]), ...zs.flatMap(x => [x.x, x.x + x.w])], bottom = Math.max(...others.map(p => p[1] + 62), ...zs.map(x => x.y + x.h))
      spot = [(Math.min(...xs) + Math.max(...xs)) / 2, bottom + 80]
      while (!free(...spot)) spot[0] += 130
    }
  }
  d.pos = { [map]: [snap(spot[0]), snap(spot[1])] }
  change(c => {
    c.devices.push(d)
    if (up) c.links.push({ id: uid(), a: up, b: d.id, dep: !loops(up, d.id), label: '' })
    if (z && spot[1] > z.y + z.h - 30) z.h = snap(spot[1] - z.y + 75)
  })
  return map
}

// ---------- Tidy: a tree that follows the upstream links ----------

const CW = 130, CH = 110
const byName = (a, b) => title(a).localeCompare(title(b), 'en', { numeric: true })
// An even number of columns leaves a gap in the middle for the trunk line.
const block = n => { const cols = n <= 8 ? n : Math.min(16, 2 * Math.ceil(Math.sqrt(n * 2) / 2)); return { cols, rows: Math.ceil(n / cols) } }

// Arranges one set of devices, plus finished boxes (areas) that hang from some
// of them. Returns its size and a function that puts everything in place.
function arrange(list, boxes, pos) {
  const set = new Set(list.map(d => d.id)), parent = new Map(), kids = new Map(list.map(d => [d.id, []])), hung = new Map(list.map(d => [d.id, []]))
  for (const d of list) { const u = S.cfg.links.find(l => l.dep && l.b === d.id && set.has(l.a)); if (u) parent.set(d.id, u.a) }
  for (const d of list) { // a loop would never end, so cut it
    const seen = new Set([d.id]); let p = parent.get(d.id)
    while (p) { if (seen.has(p)) { parent.delete(d.id); break } seen.add(p); p = parent.get(p) }
  }
  for (const d of [...list].sort(byName)) if (parent.has(d.id)) kids.get(parent.get(d.id)).push(d)
  for (const b of boxes) if (hung.has(b.up)) hung.get(b.up).push(b)
  const simple = d => !kids.get(d.id).length && !hung.get(d.id).length, sum = a => a.reduce((s, m) => s + m.w, 0)

  function measure(d) {
    const leaves = kids.get(d.id).filter(simple), big = [...kids.get(d.id).filter(k => !simple(k)).map(measure), ...hung.get(d.id)]
    const b = leaves.length ? block(leaves.length) : { cols: 0, rows: 0 }, half = Math.ceil(big.length / 2)
    const left = big.slice(0, half), right = big.slice(half), used = sum(big) + b.cols * CW
    return { d, leaves, b, left, right, used, w: Math.max(CW, used), h: CH + Math.max(b.rows * CH, ...big.map(m => m.h), 0) }
  }
  function put(m, x, y) {
    if (m.box) return m.box(x, y)
    let cx = x + (m.w - m.used) / 2
    const mid = x + m.w / 2, deep = []
    for (const k of m.left) { put(k, cx, y + CH); if (k.deep) deep.push(cx + k.w / 2); cx += k.w }
    m.leaves.forEach((k, i) => pos.set(k.id, [cx + CW / 2 + (i % m.b.cols) * CW, y + CH * (1 + Math.floor(i / m.b.cols))]))
    if (m.b.rows > 1) deep.push(cx + m.b.cols * CW / 2)
    cx += m.b.cols * CW
    for (const k of m.right) { put(k, cx, y + CH); if (k.deep) deep.push(cx + k.w / 2); cx += k.w }
    // Stand over the middle of a block that has several rows, so the trunk
    // runs between its columns and not through a device.
    pos.set(m.d.id, [deep.length ? deep.reduce((a, b) => Math.abs(b - mid) < Math.abs(a - mid) ? b : a) : mid, y])
  }
  const roots = list.filter(d => !parent.has(d.id)).sort(byName), lone = roots.filter(simple), trees = roots.filter(d => !simple(d)).map(measure)
  const lb = lone.length ? block(lone.length) : { cols: 0, rows: 0 }
  return {
    w: sum(trees) + lb.cols * CW, h: Math.max(lb.rows * CH, ...trees.map(t => t.h), 0), deep: lb.rows > 1 || trees.length > 0,
    put(x, y) {
      for (const t of trees) { put(t, x, y); x += t.w }
      lone.forEach((d, i) => pos.set(d.id, [x + CW / 2 + (i % lb.cols) * CW, y + Math.floor(i / lb.cols) * CH]))
    },
  }
}

export function tidy() {
  const pos = new Map(), rects = new Map(), free = [], inside = new Map()
  const zones = S.cfg.zones.filter(z => z.map === S.map).sort((a, b) => a.y - b.y || a.x - b.x)
  for (const z of zones) inside.set(z.id, [])
  for (const d of mapDevs()) { const z = zoneAt(...d.pos[S.map]); z ? inside.get(z.id).push(d) : free.push(d) }
  const isFree = new Set(free.map(d => d.id)), GAP = 20, HEAD = 75
  const boxes = zones.map(z => {
    const ds = inside.get(z.id), a = arrange(ds, [], pos), votes = {}
    for (const d of ds) for (const l of S.cfg.links) if (l.dep && l.b === d.id && isFree.has(l.a)) votes[l.a] = (votes[l.a] || 0) + 1
    const w = Math.max(a.w, 2 * CW) + 20, hh = HEAD + Math.max(a.h, CH) - 30
    return {
      up: Object.keys(votes).sort((p, q) => votes[q] - votes[p])[0], w: w + GAP * 2, h: hh + 40, deep: a.deep,
      box(x, y) { rects.set(z.id, { x: x + GAP, y: y - 15, w, h: hh }); a.put(x + GAP + (w - a.w) / 2, y - 15 + HEAD) },
    }
  })
  const main = arrange(free, boxes, pos), wide = Math.max(main.w, 1500)
  main.put(0, 0)
  let x = 0, y = main.h + (free.length ? 20 : 0), row = 0
  for (const b of boxes.filter(b => !b.up)) { if (x && x + b.w > wide) { x = 0; y += row; row = 0 } b.box(x, y); x += b.w; row = Math.max(row, b.h) }
  change(c => {
    for (const d of c.devices) if (pos.has(d.id)) d.pos[S.map] = pos.get(d.id).map(v => Math.round(v / 5) * 5)
    for (const z of c.zones) if (rects.has(z.id)) Object.assign(z, rects.get(z.id))
  })
  fit()
}

// ---------- Pointer ----------

let act = null, space = false, press = 0, pressAt = -1e9
// Where the pointer last was on the map, for Ctrl V.
export let lastAt = null
const nodeOf = e => e.target.closest?.('[data-id]')?.dataset.id
const under = e => document.elementFromPoint(e.clientX, e.clientY)?.closest?.('#gn [data-id]')?.dataset.id

// Two fingers on a phone or tablet: pinch to zoom, move to pan.
const fingers = new Map()
const spread = () => { const [a, b] = [...fingers.values()]; return { d: Math.hypot(a[0] - b[0], a[1] - b[1]) || 1, m: [(a[0] + b[0]) / 2, (a[1] + b[1]) / 2] } }
root.addEventListener('pointerdown', e => {
  clearTimeout(press); unpeek()
  if (e.pointerType === 'touch') {
    fingers.set(e.pointerId, [e.clientX, e.clientY])
    // A long press opens the menu, as a right-click does with a mouse.
    if (fingers.size === 1) { const t = { target: e.target, clientX: e.clientX, clientY: e.clientY }; press = setTimeout(() => { if (fingers.size === 1 && !act?.moved) menuAt(t, true) }, 550) }
    if (fingers.size === 2) {
      if (act?.moved && (act.kind === 'node' || act.kind === 'zmove' || act.kind === 'size' || act.kind === 'region')) commit({ keepPanel: true })
      act = { kind: 'pinch', ...spread() }; root.classList.remove('pan'); go.replaceChildren()
      return
    }
    if (fingers.size > 2) return
  }
  if (e.button > 1) return
  document.activeElement?.blur?.()
  root.setPointerCapture(e.pointerId)
  const p = at(e), id = nodeOf(e), link = e.target.closest?.('[data-link]')?.dataset.link, zone = e.target.closest?.('[data-zone]')?.dataset.zone, region = e.target.closest?.('[data-region]')?.dataset.region
  const c = cam(), base = { sx: e.clientX, sy: e.clientY, p, moved: false }
  const pan = { ...base, kind: 'pan', cx: c.x, cy: c.y }
  if (e.button === 1 || space) { act = pan; e.preventDefault(); return }
  if (S.edit && S.tool.startsWith('add:')) { act = { ...base, kind: 'place' }; return }
  if (S.edit && S.tool === 'zone') { act = { ...base, kind: 'zone' }; return }
  if (act?.kind === 'join') { const from = act.from; stop(); if (id && id !== from) join(from, id); return }
  if (S.edit && (e.target.classList.contains('grab') || (S.tool === 'link' && id))) {
    act = { ...base, kind: 'join', from: id, sticky: false }; return
  }
  if (region && !S.edit) { act = { ...pan, region }; return }
  if (region && !S.tool) { act = { ...base, kind: 'region', id: region }; return }
  if (id) {
    act = { ...base, kind: 'node', id, was: S.sel.kind === 'dev' && S.sel.ids.has(id), add: e.shiftKey || e.ctrlKey }
    if (!act.was || act.add) pickSel('dev', [id], act.add)
    return
  }
  if (S.edit && link) { pickSel('link', [link]); act = null; return }
  if (S.edit && zone && S.sel.kind === 'zone' && S.sel.ids.has(zone)) {
    act = { ...base, kind: e.target.classList.contains('knob') ? 'size' : 'zmove', id: zone }; return
  }
  // Shift-drag draws a box to select devices, while editing or not. With
  // Ctrl too it adds them to what is already selected.
  if (e.shiftKey) { act = { ...base, kind: 'box', add: e.ctrlKey || e.metaKey }; return }
  act = { ...pan, zone: S.edit && zone }
})

// Resting the mouse on a device shows its hover card, when not editing and
// not dragging. Touch never does: a tap opens the panel.
root.addEventListener('pointerover', e => {
  const g = e.target.closest?.('#gn [data-id]')
  if (!g || e.pointerType !== 'mouse' || e.buttons || act || S.edit || S.wall) return
  hover(g.dataset.id, g.querySelector('.disc') || g)
})
root.addEventListener('pointerout', e => { const g = e.target.closest?.('#gn [data-id]'); if (g && !g.contains(e.relatedTarget)) leave() })

root.addEventListener('pointermove', e => {
  if (e.pointerType !== 'touch' || !act) lastAt = at(e)
  if (fingers.has(e.pointerId)) fingers.set(e.pointerId, [e.clientX, e.clientY])
  if (act?.kind === 'pinch') {
    if (fingers.size < 2) return
    const s = spread(), b = root.getBoundingClientRect(), c = cam()
    c.x += s.m[0] - act.m[0]; c.y += s.m[1] - act.m[1]
    zoom(s.d / act.d, s.m[0] - b.left, s.m[1] - b.top)
    act.d = s.d; act.m = s.m
    return
  }
  if (!act) return
  const dx = e.clientX - act.sx, dy = e.clientY - act.sy, p = at(e)
  if (!act.moved && Math.hypot(dx, dy) < 4 && act.kind !== 'join') return
  const first = !act.moved
  act.moved = true
  clearTimeout(press)
  const ox = p[0] - act.p[0], oy = p[1] - act.p[1]
  switch (act.kind) {
    case 'pan': { const c = cam(); c.x = act.cx + dx; c.y = act.cy + dy; delete c.fresh; root.classList.add('pan'); camera(); break }
    case 'node':
      if (!S.edit) break
      if (first) { begin(); act.list = [...S.sel.ids].map(dev).filter(d => d?.pos[S.map]).map(d => [d, ...d.pos[S.map]]); for (const [d] of act.list) nodes.get(d.id)?.classList.add('drag'); root.classList.add('dragging') }
      for (const [d, x, y] of act.list) { d.pos[S.map] = [snap(x + ox), snap(y + oy)]; placeNode(d) }
      rewire(act.list.map(v => v[0].id))
      aim(dropAt(e)); break
    case 'region': {
      const m = mapOf(act.id)
      if (first) { begin(); act.at = [...m.at] }
      m.at = [snap(act.at[0] + ox), snap(act.at[1] + oy)]; placeRegion(m); break
    }
    case 'zmove': {
      const z = S.cfg.zones.find(z => z.id === act.id)
      if (first) { begin(); act.z = { ...z }; act.list = inZone(z).map(d => [d, ...d.pos[S.map]]) }
      const mx = snap(ox), my = snap(oy)
      z.x = act.z.x + mx; z.y = act.z.y + my; placeZone(z)
      for (const [d, x, y] of act.list) { d.pos[S.map] = [x + mx, y + my]; placeNode(d) }
      rewire(act.list.map(v => v[0].id)); break
    }
    case 'size': {
      const z = S.cfg.zones.find(z => z.id === act.id)
      if (first) { begin(); act.z = { ...z } }
      z.w = Math.max(90, snap(act.z.w + ox)); z.h = Math.max(70, snap(act.z.h + oy)); placeZone(z); break
    }
    case 'zone': case 'box': act.q = p; box(act.p, p); break
    case 'join': {
      const a = dev(act.from).pos[S.map], to = under(e)
      go.replaceChildren(svg('path', { class: 'rubber', d: `M${a}L${p}` }))
      for (const [i, g] of nodes) g.classList.toggle('aim', i === to && i !== act.from)
      break
    }
  }
})

root.addEventListener('pointerup', e => {
  clearTimeout(press)
  fingers.delete(e.pointerId)
  if (act?.kind === 'pinch') { if (fingers.size < 2) { act = null; keepCams() } return }
  if (!act) return
  const a = act, p = at(e)
  if (a.kind === 'join') {
    const to = under(e)
    if (to === a.from && !a.sticky) { act.sticky = true; hint(); return } // clicked: now click the other end
    stop()
    if (to && to !== a.from) join(a.from, to)
    else if (!to && Math.hypot(p[0] - a.p[0], p[1] - a.p[1]) > 40) addAt(dev(a.from).type === 'internet' ? 'firewall' : 'switch', ...p, a.from)
    return
  }
  act = null
  root.classList.remove('pan', 'dragging'); go.replaceChildren()
  switch (a.kind) {
    case 'pan': if (a.moved) keepCams(); else if (a.region) S.on.openMap?.(a.region); else if (a.zone) pickSel('zone', [a.zone]); else pickSel('', []); break
    case 'place': { const t = S.tool.slice(4); if (!e.shiftKey) setTool(''); addAt(t, ...p); break }
    case 'node':
      if (a.drop) { dropOn(a, a.drop, e.ctrlKey || e.metaKey || e.altKey); break }
      if (a.moved && S.edit) commit({ keepPanel: true }); else if (a.was && !a.add && S.sel.ids.size > 1) pickSel('dev', [a.id]); break
    case 'zmove': case 'size': if (a.moved) commit({ keepPanel: true }); break
    case 'region': if (a.moved) commit({ keepPanel: true }); else S.on.openMap?.(a.id); break
    case 'zone': {
      setTool('')
      if (!a.q) break
      const z = { id: uid(), map: S.map, label: 'New area', ...rect(a.p, a.q) }
      if (z.w < 60 || z.h < 50) break
      change(c => c.zones.push(z)); pickSel('zone', [z.id])
      const f = $('#panel input[name=label]'); f?.focus(); f?.select(); break
    }
    case 'box': if (a.q) {
      const r = rect(a.p, a.q), ids = mapDevs().filter(d => { const [x, y] = d.pos[S.map]; return x >= r.x && x <= r.x + r.w && y >= r.y && y <= r.y + r.h }).map(d => d.id)
      pickSel('dev', a.add && S.sel.kind === 'dev' ? [...new Set([...S.sel.ids, ...ids])] : ids)
    }
  }
})
root.addEventListener('pointercancel', e => { clearTimeout(press); fingers.delete(e.pointerId); if (act?.kind === 'pinch') { act = null; return } stop() })

// Right-click, or a long press on a touch screen: the menu for what is under
// the pointer. A device that is not selected becomes the selection first, so
// the menu always acts on what is highlighted.
root.addEventListener('contextmenu', e => { e.preventDefault(); clearTimeout(press); menuAt(e) })
function menuAt(e, long) {
  if (!long && performance.now() - pressAt < 800) return // a long press can also fire contextmenu
  if (long) pressAt = performance.now()
  if (act?.moved && act.kind !== 'join') return
  if (act?.kind === 'join') stop()
  if (act?.kind === 'node' && act.moved) return
  act = null; root.classList.remove('pan')
  const t = e.target, p = at(e), id = t.closest?.('[data-id]')?.dataset.id, link = t.closest?.('[data-link]')?.dataset.link, zone = t.closest?.('[data-zone]')?.dataset.zone, region = t.closest?.('[data-region]')?.dataset.region
  let what
  if (id) { if (!(S.sel.kind === 'dev' && S.sel.ids.has(id))) pickSel('dev', [id]); what = { kind: 'dev', ids: [...S.sel.ids] } }
  else if (region) what = { kind: 'region', id: region }
  else if (link) { if (S.edit) pickSel('link', [link]); what = { kind: 'link', id: link } }
  else if (zone) what = { kind: 'zone', id: zone, p }
  else what = { kind: 'map', p }
  S.on.menu?.(what, e.clientX, e.clientY)
}

// Where the menu for the selection opens from the keyboard (Shift F10).
export function selPoint() {
  const id = S.sel.kind === 'dev' && [...S.sel.ids].find(i => nodes.has(i))
  const r = (id ? nodes.get(id) : root).getBoundingClientRect()
  return id ? [r.right - 6, r.top + r.height / 2] : [r.left + r.width / 2, r.top + r.height / 2]
}

// ---------- Dropping devices on another map ----------

// While devices are dragged, a map box on this map or a map tab at the top
// takes them: they move to that map, or with Ctrl also show there.
function dropAt(e) {
  const el = document.elementFromPoint(e.clientX, e.clientY)
  const r = el?.closest?.('#gr [data-region]')
  if (r) return { map: r.dataset.region, el: r }
  const t = el?.closest?.('#tabs [data-map]')
  if (t && t.dataset.map !== S.map) return { map: t.dataset.map, el: t }
  return null
}
function aim(to) {
  if (act.drop?.el !== to?.el) { act.drop?.el.classList.remove('drop'); to?.el.classList.add('drop') }
  act.drop = to
  hint()
}
function dropOn(a, to, keep) {
  to.el.classList.remove('drop')
  const ids = a.list.map(v => v[0].id), m = mapOf(to.map)
  for (const [d, x, y] of a.list) d.pos[S.map] = [x, y] // back where they were on this map
  moveTo(S.cfg, ids, to.map, { from: S.map, keep })
  if (!keep) S.sel = { kind: '', ids: new Set() }
  commit()
  hint()
  toast(`${ids.length === 1 ? title(dev(ids[0])) : many(ids.length, 'device')} ${keep ? 'also shown on' : 'moved to'} ${m?.name || 'the map'}`, 'Undo', doUndo)
}

// Starts a cable from this device; the next click picks the other end.
export function startJoin(id) {
  if (!dev(id)?.pos[S.map]) return
  act = { kind: 'join', from: id, sticky: true, sx: 0, sy: 0, p: dev(id).pos[S.map], moved: true }
  hint()
}
root.addEventListener('dblclick', e => { if (under(e) && !S.edit) S.on.edit(true) })
root.addEventListener('wheel', e => { e.preventDefault(); unpeek(); const b = root.getBoundingClientRect(); zoom(Math.exp(-e.deltaY * (e.ctrlKey ? .01 : e.deltaMode ? .05 : .0016)), e.clientX - b.left, e.clientY - b.top) }, { passive: false })

const rect = (a, b) => ({ x: snap(Math.min(a[0], b[0])), y: snap(Math.min(a[1], b[1])), w: snap(Math.abs(a[0] - b[0])), h: snap(Math.abs(a[1] - b[1])) })
const box = (a, b) => { const r = rect(a, b); go.replaceChildren(svg('rect', { class: 'box', x: r.x, y: r.y, width: r.w, height: r.h, rx: 6 })) }
function rewire(ids) { const s = new Set(ids); for (const l of S.cfg.links) if (s.has(l.a) || s.has(l.b)) placeLink(l) }
export function stop() {
  const had = !!act
  act?.drop?.el.classList.remove('drop')
  act = null; go.replaceChildren(); root.classList.remove('pan', 'dragging')
  for (const g of nodes.values()) g.classList.remove('aim', 'drag')
  hint()
  return had
}

// ---------- Tools ----------

export function setTool(t) { S.tool = t; stop(); tools(); hint() }
function hint() {
  const t = S.tool, el = $('#hint')
  const to = act?.kind === 'node' && act.drop && mapOf(act.drop.map)
  const text = !S.edit ? '' : to ? `Let go to move ${act.list.length === 1 ? 'it' : 'them'} to ${to.name}. Hold Ctrl to also keep ${act.list.length === 1 ? 'it' : 'them'} here.` : act?.kind === 'join' && act.sticky ? 'Now click the device to connect it to' : t === 'link' ? 'Click the upstream device first, then the one behind it' : t === 'zone' ? 'Drag a box around an area' : t.startsWith('add:') ? `Click the map to place the ${kindName(t.slice(4)).replace(/^[A-Z](?=[a-z])/, c => c.toLowerCase())}` : ''
  el.hidden = !text; el.textContent = text
  root.classList.toggle('cross', !!t)
}

export function tools() {
  const el = $('#tools')
  el.hidden = !S.edit
  root.classList.toggle('edit', S.edit)
  if (!S.edit) return hint()
  const tool = (ic, t, label) => ib(ic, label, () => setTool(S.tool === t ? '' : t), { 'aria-pressed': String(S.tool === t) })
  el.replaceChildren(
    h('div', { class: 'row' }, tool('arrow', '', 'Select and move (V)'), tool('link', 'link', 'Connect devices (C)'), tool('zone', 'zone', 'Draw an area (A)'),
      ib('undo', 'Undo (Ctrl+Z)', doUndo, { disabled: !canUndo() }), ib('redo', 'Redo (Ctrl+Y)', doRedo, { disabled: !canRedo() })),
    h('hr'),
    h('div', { class: 'kinds' }, KINDS.map(([k, n]) => {
      const t = 'add:' + k
      return h('button', { class: 'kind', type: 'button', title: 'Drag onto the map, or click and then click the map', 'aria-pressed': String(S.tool === t), onpointerdown: e => dragKind(e, k), onclick: e => { if (e.detail === 0) setTool(t) } }, svg('svg', { class: 'ic', viewBox: '0 0 24 24' }, svg('path', { d: ICON[k] })), n)
    })))
}

function dragKind(e, k) {
  e.preventDefault()
  const ghost = h('div', { class: 'ghost' }, svg('svg', { class: 'ic', viewBox: '0 0 24 24' }, svg('path', { d: ICON[k] })))
  let out = false
  const move = m => {
    if (!out && Math.hypot(m.clientX - e.clientX, m.clientY - e.clientY) > 6) { out = true; document.body.append(ghost) }
    ghost.style.left = m.clientX + 'px'; ghost.style.top = m.clientY + 'px'
  }
  const up = u => {
    removeEventListener('pointermove', move); removeEventListener('pointerup', up); ghost.remove()
    if (!out) return setTool(S.tool === 'add:' + k ? '' : 'add:' + k)
    const el = document.elementFromPoint(u.clientX, u.clientY)
    if (el && root.contains(el)) { setTool(''); addAt(k, ...at(u)) }
  }
  addEventListener('pointermove', move); addEventListener('pointerup', up)
}

export function zoomBar() {
  $('#zoom').replaceChildren(ib('minus', 'Zoom out', () => zoom(1 / 1.25)), h('button', { class: 'pc', type: 'button', title: 'Back to 100%', onclick: () => zoom(1 / cam().k) }, '100%'), ib('plus', 'Zoom in', () => zoom(1.25)), ib('fit', 'Show the whole map (F)', fit))
}

// ---------- Nothing drawn yet ----------

function emptyState() {
  const el = $('#empty')
  el.hidden = S.cfg.devices.length > 0 || S.edit || S.view !== 'map'
  if (el.hidden) return
  const way = (ic, b, t, fn) => h('button', { class: 'way', type: 'button', onclick: fn }, icon(ic), h('span', {}, h('b', {}, b), h('span', {}, t)))
  el.replaceChildren(h('div', {}, h('h2', {}, 'Draw your network'), h('p', { class: 'dim' }, 'Put your devices on the map and give each one an IP address. Fanar checks them every 30 seconds and shows what is up and what is down.'),
    h('div', { class: 'ways' },
      way('plus', 'Add a device', 'Pick FortiGate, Cisco switch, server or other, then give it an IP', () => S.on.add()),
      way('paste', 'Paste a list', 'Names and IPs copied from a sheet or a CSV file', () => S.on.paste()),
      way('auto', 'Draw it for me', 'Find devices on a subnet and draw their cables from LLDP and CDP', discover),
      way('scan', 'Scan a subnet', 'Find what answers on a subnet or a pattern, then pick what to add', () => S.on.scan()),
      way('sample', 'Open a sample', 'Six devices, so you can see how it behaves', sample)),
    h('p', { class: 'dim', style: 'margin-top:14px' }, 'Or ', h('button', { class: 'lk', type: 'button', onclick: () => S.on.edit(true) }, 'draw it yourself'), ' by dragging devices onto the map. ', h('button', { class: 'lk', type: 'button', onclick: () => S.on.help() }, 'How Fanar works'))))
}

function sample() {
  const D = (type, name, addr, x, y, extra) => newDevice(type, x, y, { name, addr, ...extra })
  const net = D('internet', 'Cloudflare DNS', '1.1.1.1', 0, 0), g = D('internet', 'Google DNS', '8.8.8.8', 260, 0), pc = D('pc', 'This PC', '127.0.0.1', 130, 160)
  const br = D('router', 'Branch router', '192.0.2.1', -60, 370), sw = D('switch', 'Branch switch', '192.0.2.2', 70, 370), po = D('pos', 'Branch POS', '192.0.2.3', 200, 370)
  change(c => {
    c.devices.push(net, g, pc, br, sw, po)
    c.links.push({ id: uid(), a: pc.id, b: br.id, dep: true, label: '' }, { id: uid(), a: br.id, b: sw.id, dep: true, label: '' }, { id: uid(), a: sw.id, b: po.id, dep: true, label: '' }, { id: uid(), a: net.id, b: pc.id, dep: false, label: '' }, { id: uid(), a: g.id, b: pc.id, dep: false, label: '' })
    c.zones.push({ id: uid(), map: S.map, label: 'Sample branch (never answers)', x: -150, y: 290, w: 440, h: 160 })
  })
  fit()
}
