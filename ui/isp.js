// ISP links: a burst of pings to the far side of each WAN link, every round.
// The device panel shows each link of a device, Edit lists them, and the ISP
// links page lists every link of every device.
import { S, h, $, btn, ib, dot, dev, title, many, toast, api, change, when, span, now, uid, pickSel, ms } from './util.js'
import { lines } from './snmp.js'

export const STATE = { ok: ['Good', 'up'], poor: ['Poor', 'warn'], down: ['No answer', 'down'], unknown: ['Checking', 'unknown'] }
const lossText = v => v == null || v < 0 ? '' : (v < 10 ? v.toFixed(1).replace(/\.0$/, '') : Math.round(v)) + '%'
let links = [], got = 0
export const ispLinks = () => links

// load gets every link's state, at most every 5 seconds unless forced.
export async function loadISP(force) {
  if (!S.cfg?.devices.some(d => d.wans?.length)) { links = []; return links }
  if (!force && now() - got < 5) return links
  try { links = await api('GET', 'isp'); got = now() } catch { /* keep the last */ }
  return links
}

// ---------- The device panel ----------

const ranges = [['24h', '24 h'], ['7d', '7 d'], ['30d', '30 d']]
let range = '24h', open = ''

export async function ispPanel(d, soft) {
  const box = $('#p-isp')
  if (!box) return
  if (!d.wans?.length) { box.hidden = true; return }
  box.hidden = false
  if (soft && box.querySelector('.plot:hover')) return
  await loadISP(!soft)
  if (S.sel.kind !== 'dev' || [...S.sel.ids][0] !== d.id) return
  const mine = d.wans.map(w => links.find(l => l.dev === d.id && l.wan === w.id) || { wan: w.id, name: w.name, addr: w.addr, state: 'unknown', avg: -1, loss24: -1, avg24: -1, limits: [w.loss || 5, w.ms || 150] })
  if (!mine.some(l => l.wan === open)) open = mine[0].wan
  const row = l => {
    const [word, st] = STATE[l.state] || STATE.unknown
    return h('button', { class: 'li wan s-' + st + (open === l.wan ? ' sel' : ''), type: 'button', onclick: () => { open = l.wan; ispPanel(d) } }, dot(st),
      h('span', {}, h('b', { dir: 'auto' }, l.name), h('span', { class: 'r' }, l.addr, ' · ', word, l.why ? `: ${l.why}` : '')),
      h('span', { class: 't' }, l.t ? (l.avg >= 0 ? `${ms(l.avg)}, ${lossText(l.loss)} lost` : 'no answer') : 'waiting'))
  }
  const l = mine.find(l => l.wan === open)
  const graph = h('div', { id: 'p-ispgraph' })
  box.replaceChildren(h('div', { class: 'rh' }, h('h3', {}, 'ISP links'), h('button', { class: 'lk small', type: 'button', onclick: () => api('POST', 'isp/check', { dev: d.id }).then(() => { toast('Checking the ISP links of ' + title(d)); setTimeout(() => ispPanel(d), 6000) }) }, 'Check now')),
    h('div', {}, mine.map(row)),
    l.t ? h('div', { class: 'trio', style: 'margin-top:8px' }, [['Lost, 24 h', lossText(l.loss24)], ['Average, 24 h', ms(l.avg24)], ['Jitter now', l.jitter > 0 ? ms(l.jitter) : '']].map(([t, v]) => h('div', {}, h('b', {}, v || '—'), h('span', {}, t)))) : '',
    h('p', { class: 'dim small' }, `Poor when more than ${l.limits[0]}% of pings are lost or the average is above ${l.limits[1]} ms, three rounds in a row.`),
    graph)
  drawGraph(d, l)
}

async function drawGraph(d, l) {
  const box = $('#p-ispgraph')
  if (!box) return
  let v
  try { v = await api('GET', `isp/points?dev=${encodeURIComponent(d.id)}&wan=${encodeURIComponent(l.wan)}&range=${range}`) } catch { return box.replaceChildren() }
  const len = { '24h': 86400, '7d': 7 * 86400, '30d': 30 * 86400 }[range]
  box.replaceChildren(h('div', { style: 'display:flex;justify-content:space-between;align-items:center;margin-top:12px' }, h('h3', { dir: 'auto' }, `${l.name} latency and loss`),
    h('div', { class: 'seg' }, ranges.map(([r, t]) => h('button', { type: 'button', 'aria-pressed': String(r === range), onclick: () => { range = r; drawGraph(d, l) } }, t)))),
  lines(v.points, [['Average', p => p[1], 'a', ms], ['Jitter', p => p[4], 'b', ms]], { len, step: v.step, fmt: v => Math.round(v) + ' ms', bars: p => p[3] / 100, barName: 'Lost', avgWord: range === '30d' ? 'hourly average' : '15-minute average',
    extra: p => h('div', {}, h('b', {}, lossText(p[3])), ' lost') }))
}

// ---------- Edit ----------

export function ispForm(d, field, quiet) {
  d.wans ||= []
  const set = fn => change(fn, quiet), redo = fn => change(fn) // redo draws the form again
  const input = (w, k, attrs, conv = v => v) => h('input', { type: 'text', value: w[k] || '', spellcheck: 'false', autocomplete: 'off', onkeydown: e => { if (e.key === 'Enter') e.target.blur() }, onchange: e => set(() => { w[k] = conv(e.target.value.trim()) }), ...attrs })
  const num = (lo, hi) => v => { const n = Math.round(+v); return v === '' || !(n >= lo && n <= hi) ? 0 : n }
  return h('div', { class: 'sec' }, h('h3', {}, 'ISP links'),
    h('p', { class: 'help', style: 'margin-top:2px' }, `Fanar sends ${S.cfg.settings.wanPings} pings every ${S.cfg.settings.wanEvery} seconds to the far side of each link, such as the provider's gateway or the link's public IP, and keeps loss, latency and jitter for 31 days.`),
    d.wans.map(w => h('div', { class: 'wanrow' },
      h('div', { class: 'two' }, field('Name', input(w, 'name', { placeholder: 'WAN1', dir: 'auto' })), field('Address to ping', input(w, 'addr', { placeholder: '198.51.100.1' }))),
      h('div', { class: 'two' }, field('Poor above (% lost)', input(w, 'loss', { placeholder: '5', inputmode: 'numeric' }, num(1, 100))), field('Poor above (ms)', input(w, 'ms', { placeholder: '150', inputmode: 'numeric' }, num(1, 10000)))),
      h('div', { style: 'text-align:right' }, h('button', { class: 'lk small', type: 'button', onclick: () => redo(() => { d.wans = d.wans.filter(x => x !== w) }) }, 'Remove this link')))),
    d.wans.length < 8 ? btn('Add an ISP link', () => redo(() => d.wans.push({ id: uid(), name: 'WAN' + (d.wans.length + 1), addr: '', loss: 0, ms: 0 })), '', 'plus') : '',
    d.wans.some(w => !w.addr) ? h('p', { class: 'help', style: 'color:var(--warn)' }, 'A link is saved once it has an address to ping.') : '')
}

// ---------- The ISP links page ----------

let sort = ['state', 1]
const rank = { down: 0, poor: 1, unknown: 2, ok: 3 }
export async function ispView(el) {
  const keep = el.scrollTop
  await loadISP(true)
  if (S.view !== 'isp') return
  const devs = S.cfg.devices.filter(d => d.wans?.length)
  const all = devs.flatMap(d => d.wans.map(w => ({ d, w, l: links.find(l => l.dev === d.id && l.wan === w.id) || { state: 'unknown', avg: -1, loss24: -1, avg24: -1, loss: 0 } })))
  const q = $('#q').value.trim().toLowerCase()
  const rows = all.filter(r => !q || [title(r.d), r.w.name, r.w.addr].some(t => t.toLowerCase().includes(q)))
  const cols = [
    ['state', 'Status', r => rank[r.l.state] ?? 2, r => { const [t, st] = STATE[r.l.state] || STATE.unknown; return h('span', { class: 'st' }, dot(st), t) }],
    ['dev', 'Device', r => title(r.d), r => h('b', { dir: 'auto', style: 'font-weight:600' }, title(r.d))],
    ['name', 'Link', r => r.w.name, r => h('span', { dir: 'auto' }, r.w.name)],
    ['addr', 'Address', r => r.w.addr, r => r.w.addr],
    ['avg', 'Latency now', r => r.l.t ? r.l.avg : -1, r => r.l.t ? (r.l.avg >= 0 ? ms(r.l.avg) : 'no answer') : '', 'n'],
    ['loss', 'Lost now', r => r.l.t ? r.l.loss : -1, r => r.l.t ? lossText(r.l.loss) : '', 'n'],
    ['jit', 'Jitter', r => r.l.jitter ?? -1, r => r.l.jitter > 0 ? ms(r.l.jitter) : '', 'n'],
    ['loss24', 'Lost, 24 h', r => r.l.loss24, r => lossText(r.l.loss24), 'n'],
    ['avg24', 'Average, 24 h', r => r.l.avg24, r => ms(r.l.avg24), 'n'],
    ['since', 'Same state for', r => -(r.l.since || 0), r => r.l.t ? span(now() - r.l.since) : '', 'n'],
  ]
  const c = cols.find(c => c[0] === sort[0])
  rows.sort((a, b) => { const x = c[2](a), y = c[2](b); return (typeof x === 'number' ? x - y : String(x).localeCompare(String(y), 'en', { numeric: true })) * sort[1] || title(a.d).localeCompare(title(b.d), 'en', { numeric: true }) })
  const count = s => all.filter(r => r.l.state === s).length
  el.replaceChildren(
    h('div', { class: 'tb' }, h('h2', {}, many(all.length, 'ISP link')), all.length ? h('span', { class: 'dim' }, [count('down') && `${count('down')} not answering`, count('poor') && `${count('poor')} poor`, `${count('ok')} good`].filter(Boolean).join(', ')) : '', h('span', { class: 'sp' }), all.length ? btn('Check all now', () => api('POST', 'isp/check', {}).then(() => toast('Checking every ISP link'))) : ''),
    all.length ? h('table', {}, h('thead', {}, h('tr', {}, cols.map(([k, t, , , n]) => h('th', { class: n, 'aria-sort': sort[0] === k ? (sort[1] > 0 ? 'ascending' : 'descending') : null }, h('button', { type: 'button', onclick: () => { sort = [k, sort[0] === k ? -sort[1] : n ? -1 : 1]; ispView(el) } }, t, sort[0] === k ? (sort[1] > 0 ? ' ↑' : ' ↓') : ''))))),
      h('tbody', {}, rows.map(r => h('tr', { class: `go s-${(STATE[r.l.state] || STATE.unknown)[1]}`, tabindex: '0', title: r.l.why || '', onclick: () => { open = r.w.id; pickSel('dev', [r.d.id]) }, onkeydown: e => { if (e.key === 'Enter') { open = r.w.id; pickSel('dev', [r.d.id]) } } }, cols.map(c => h('td', { class: c[4] }, c[3](r)))))))
      : h('div', { class: 'none' }, 'No ISP links yet. Open a branch firewall, press Edit, and add its links under ISP links. Fanar then pings the far side of each link and keeps loss, latency and jitter.'))
  el.scrollTop = keep
}

export const ispStateOf = (devID, wanID) => links.find(l => l.dev === devID && l.wan === wanID)?.state
export const whenText = when
