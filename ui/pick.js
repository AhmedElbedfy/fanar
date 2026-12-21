// Pure helpers for selecting, copying and moving devices. Nothing here touches
// the page or the network, so `node --test ui/` can check all of it.

const snap = v => Math.round(v / 10) * 10

// The ids from the anchor to this one, both included, in the order shown.
// With no anchor (or one no longer shown) it is just this one.
export function range(order, anchor, id) {
  const a = order.indexOf(anchor), b = order.indexOf(id)
  if (b < 0) return []
  if (a < 0) return [id]
  return order.slice(Math.min(a, b), Math.max(a, b) + 1)
}

// Where a menu w by h goes for a click at x, y in a window vw by vh: at the
// pointer, flipped left or up when it would run off, and never off the edge.
export function place(x, y, w, h, vw, vh, pad = 6) {
  let left = x + w + pad > vw ? x - w : x
  let top = y + h + pad > vh ? y - h : y
  left = Math.max(pad, Math.min(left, vw - w - pad))
  top = Math.max(pad, Math.min(top, vh - h - pad))
  return [Math.round(left), Math.round(top)]
}

// What a file dropped on the window is: a map saved from Fanar, a list of
// devices, a picture for under the map, or nothing Fanar uses.
export function fileKind(name = '', type = '') {
  const n = name.toLowerCase()
  if (n.endsWith('.json') || type === 'application/json') return 'map'
  if (/\.(csv|tsv|txt)$/.test(n) || type === 'text/csv' || type === 'text/plain' || type === 'text/tab-separated-values') return 'list'
  if (/\.(png|jpe?g)$/.test(n) || type === 'image/png' || type === 'image/jpeg') return 'picture'
  return ''
}

// The middle and the size of the box around some points.
function box(points) {
  let a = Infinity, b = Infinity, c = -Infinity, d = -Infinity
  for (const [x, y] of points) { a = Math.min(a, x); b = Math.min(b, y); c = Math.max(c, x); d = Math.max(d, y) }
  return points.length ? { x: a, y: b, w: c - a, h: d - b, cx: (a + c) / 2, cy: (b + d) / 2 } : null
}

// The copy of some devices, for Ctrl C, Ctrl V and Duplicate. A copy keeps
// what to check and how, but not what belongs to the one device: its
// address and web page (so two never check the same thing by mistake), its
// ISP links, renewal dates, asset details, maintenance and pause. Cables
// between the copied devices come along. Positions are kept relative to the
// middle of the group, so a paste keeps its shape.
export function clipOf(cfg, ids, map) {
  const set = new Set(ids)
  const list = cfg.devices.filter(d => set.has(d.id) && d.pos[map])
  if (!list.length) return null
  const mid = box(list.map(d => d.pos[map]))
  const devices = list.map(d => ({
    id: d.id, name: d.name, type: d.type, ping: d.ping, tcp: [...(d.tcp || [])], interval: d.interval || 0, slowMs: d.slowMs || 0,
    fails: d.fails || 0, timeout: d.timeout || 0, strict: !!d.strict, notes: d.notes || '', snmp: d.snmp || '',
    at: [d.pos[map][0] - mid.cx, d.pos[map][1] - mid.cy],
  }))
  const links = cfg.links.filter(l => set.has(l.a) && set.has(l.b) && list.some(d => d.id === l.a) && list.some(d => d.id === l.b))
    .map(l => ({ a: l.a, b: l.b, dep: !!l.dep, label: l.label || '', portA: l.portA || '', portB: l.portB || '' }))
  return { devices, links, from: map, mid: [mid.cx, mid.cy] }
}

// New devices and cables from a copy, centred on `at` on map `map`. Names
// get " copy" so the two are easy to tell apart. `uid` makes new ids.
export function paste(clip, map, at, uid) {
  if (!clip?.devices?.length) return { devices: [], links: [] }
  const ids = new Map(clip.devices.map(d => [d.id, uid()]))
  const devices = clip.devices.map(d => ({
    id: ids.get(d.id), name: (d.name ? d.name + ' copy' : '').slice(0, 80), type: d.type, addr: '', ping: d.ping, tcp: [...d.tcp], http: '',
    interval: d.interval, slowMs: d.slowMs, fails: d.fails, timeout: d.timeout, strict: d.strict, paused: false, maint: { on: false, until: 0 },
    notes: d.notes, snmp: d.snmp, pos: { [map]: [snap(at[0] + d.at[0]), snap(at[1] + d.at[1])] }, wans: [], dates: [], asset: {},
  }))
  const links = clip.links.map(l => ({ id: uid(), a: ids.get(l.a), b: ids.get(l.b), dep: l.dep, label: l.label, portA: l.portA, portB: l.portB }))
  return { devices, links }
}

// Moves devices to another map, or also shows them there (keep). `from` is
// the map they are moved off; with no `from` they leave every map they are
// on. They keep their shape and go under what the target map already shows,
// or at 0,0 on an empty map. Devices already on the target stay where they
// are there. Returns how many were placed on the target.
export function moveTo(cfg, ids, to, { from = '', keep = false } = {}) {
  const set = new Set(ids)
  const list = cfg.devices.filter(d => set.has(d.id))
  const fresh = list.filter(d => !d.pos[to])
  const there = cfg.devices.filter(d => d.pos[to]).map(d => d.pos[to])
  for (const z of cfg.zones || []) if (z.map === to) there.push([z.x, z.y], [z.x + z.w, z.y + z.h])
  for (const m of cfg.maps || []) if (m.parent === to && m.at) there.push(m.at)
  const src = d => d.pos[from] || Object.values(d.pos)[0] || [0, 0]
  const shape = box(fresh.map(src))
  if (shape) {
    const room = box(there)
    const x0 = room ? room.x : 0, y0 = room ? room.y + room.h + 110 : 0
    for (const d of fresh) { const [x, y] = src(d); d.pos[to] = [snap(x0 + x - shape.x), snap(y0 + y - shape.y)] }
  }
  if (!keep) for (const d of list) for (const m of Object.keys(d.pos)) if (m !== to && (!from || m === from)) delete d.pos[m]
  return fresh.length
}

// Puts a top map before another one in the list of tabs, or last when
// `before` is empty. Maps inside maps keep their places.
export function reorder(maps, id, before) {
  const m = maps.find(x => x.id === id)
  if (!m || id === before) return maps
  const rest = maps.filter(x => x !== m)
  const i = before ? rest.findIndex(x => x.id === before) : -1
  if (i < 0) rest.push(m); else rest.splice(i, 0, m)
  return rest
}

// Lines of "name<TAB>address" for a spreadsheet, the way Paste a list reads them.
export const asText = list => list.map(d => [d.name, d.addr].filter(Boolean).join('\t')).filter(Boolean).join('\n')

// ---------- Search everything (Ctrl K) ----------

// Text as search compares it: lower case, without Arabic short vowels, and
// with the letters people type either way (أ إ آ as ا, ة as ه, ى as ي).
export const plain = s => String(s ?? '').toLowerCase().normalize('NFKD')
  .replace(/[\u0300-\u036f\u064b-\u065f\u0670\u0640]/g, '')
  .replace(/[\u0622\u0623\u0625]/g, '\u0627').replace(/\u0629/g, '\u0647').replace(/\u0649/g, '\u064a')

// How well one typed word matches one field: the whole field, the start of
// it, the start of a word in it, or anywhere in it. 0 when it doesn't.
function wordScore(w, f) {
  if (!f) return 0
  if (f === w) return 100
  if (f.startsWith(w)) return 80
  const i = f.indexOf(w)
  if (i < 0) return 0
  return /[\s._\-/:()[\],]/.test(f[i - 1]) ? 60 : 40
}

// How well what was typed matches a thing with these fields, the first being
// its name. Every word typed has to match some field. 0 means no match.
export function score(q, fields) {
  const words = plain(q).split(/\s+/).filter(Boolean), fs = fields.map(plain)
  if (!words.length) return 0
  let total = 0
  for (const w of words) {
    const best = Math.max(...fs.map((f, i) => wordScore(w, f) * (i ? 0.8 : 1)))
    if (!best) return 0
    total += best
  }
  return total / words.length + (fs[0] === plain(q).trim() ? 50 : 0)
}

// The best n things for what was typed, best first. Each item has fields and
// may have a boost (added to its score); ties keep the order given.
export function rank(q, items, n = 8) {
  return items.map((it, i) => ({ it, i, s: score(q, it.fields) }))
    .filter(x => x.s > 0).map(x => ({ ...x, s: x.s + (x.it.boost || 0) }))
    .sort((a, b) => b.s - a.s || a.i - b.i).slice(0, n).map(x => x.it)
}

// What needs attention, longest first: oldest since first, unknown last.
export const longest = (list, since) => list.slice().sort((a, b) => (since(a) || Infinity) - (since(b) || Infinity))
