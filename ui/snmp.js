// SNMP: profiles in Settings, graphs in the device panel, traffic on cables,
// and drawing the map from what Fanar finds.
import { S, h, svg, icon, $, btn, ib, dot, dev, title, many, toast, api, dialog, change, when, clock, span, now, kindName, doUndo, pct } from './util.js'
import { addFound } from './map.js'
import { faceplate, portSummary, portsDialog } from './ports.js'

// ---------- Numbers ----------

export function bps(v) {
  if (v == null || v < 0) return ''
  if (v < 1e3) return Math.round(v) + ' b/s'
  const [d, u] = v < 1e6 ? [1e3, 'kb/s'] : v < 1e9 ? [1e6, 'Mb/s'] : [1e9, 'Gb/s']
  const x = v / d
  return (x < 10 ? x.toFixed(1) : Math.round(x)) + ' ' + u
}
const tiny = v => bps(v).replace(/ ?([kMG]?)b\/s$/, '$1').replace(/^0(\.0)?$/, '0')
const speed = s => !s ? '' : s >= 1e9 ? s / 1e9 + ' Gb/s' : s >= 1e6 ? s / 1e6 + ' Mb/s' : bps(s)
export const profName = id => S.snmp?.profiles?.find(p => p.id === id)?.name
const profiles = () => S.snmp?.profiles || []
const users = id => S.cfg.devices.filter(d => d.snmp === id)

// ---------- Traffic on the map ----------

// Refreshes the summary the map draws on its cables, while any device is asked.
let liveTimer
export async function snmpLive() {
  clearTimeout(liveTimer)
  liveTimer = setTimeout(snmpLive, 15000)
  if (!S.cfg?.devices.some(d => d.snmp)) { S.snmpLive = {}; return }
  try { S.snmpLive = await api('GET', 'snmp/live') } catch { return }
  S.on.snmp?.()
}

// What a cable carries, from whichever end has SNMP. Down means towards B.
export function linkRate(l) {
  const ends = [[l.a, l.portA, false], [l.b, l.portB, true]]
  for (const [id, port, far] of ends) {
    const p = port && S.snmpLive?.[id]?.ports?.[port]
    if (!p) continue
    const [i, o, sp] = p, down = far ? i : o, up = far ? o : i
    return { down, up, speed: sp, load: sp ? Math.max(i, o) / sp : 0, from: `${title(dev(id))} ${port}` }
  }
  return null
}
export const rateText = r => `↓${tiny(r.down)} ↑${tiny(r.up)}`
export const rateTip = r => `${r.from}: ${bps(r.down)} down, ${bps(r.up)} up${r.speed ? `, ${Math.round(r.load * 100)}% of ${speed(r.speed)}` : ''}`

// ---------- The device panel ----------

let gRange = '1h', gWhat = 'cpu', gFor = '', last = null, showAll = false, port = ''

export async function snmpPanel(d, soft) {
  const box = $('#p-snmp')
  if (!box) return
  if (!d.snmp) { box.hidden = true; return }
  box.hidden = false
  if (gFor !== d.id) { gFor = d.id; gWhat = 'cpu'; showAll = false; last = null; port = '' }
  if (soft && last && last.id === d.id && now() - last.got < 10) return
  let v
  try { v = await api('GET', `snmp/dev?id=${d.id}`) } catch (e) {
    return box.replaceChildren(h('h3', {}, 'SNMP'), h('p', { class: 'dim' }, d.paused ? 'Not asked while the device is paused.' : !d.addr ? 'It needs an IP address first.' : 'Fanar starts asking in a moment.'))
  }
  if (gFor !== d.id) return
  last = { id: d.id, got: now(), v }
  const x = v.health, hover = box.querySelector('.plot:hover')
  if (soft && hover) return
  const head = h('div', { class: 'rh' }, h('h3', {}, 'SNMP'), h('span', { class: 'dim small' }, v.profile || 'profile removed', ` · every ${v.every} s`))
  if (!x.t) return box.replaceChildren(head, h('p', { class: 'dim' }, 'Fanar is asking it for the first time.'))
  const asked = h('p', { class: 'dim small' }, `Last asked ${clock(x.t, true)}`, v.busy ? ', asking now.' : `, next in about ${Math.max(0, Math.round(v.next - v.now))} s.`)
  const err = x.error ? h('p', { class: 'snmperr' }, x.error) : ''
  const ifs = x.ifs || [], live = ifs.filter(f => f.up)
  const trio = x.ok ? h('div', { class: 'trio' }, [['Up for', x.uptime ? span(x.uptime) : ''], ['CPU', x.cpu >= 0 ? Math.round(x.cpu) + '%' : ''], ['Memory', x.mem >= 0 ? Math.round(x.mem) + '%' : '']].map(([t, val]) => h('div', {}, h('b', {}, val || '—'), h('span', {}, t, val ? '' : ': not shared')))) : ''
  const pick = name => { port = port === name ? '' : name; const f = ifs.find(f => f.name === name); if (f?.hist && port) gWhat = name; snmpPanel(d) }
  const graph = h('div', { id: 'p-sgraph' })
  box.replaceChildren(head, err, trio, asked, graph,
    ifs.length ? h('div', { class: 'rh', style: 'margin-top:14px' }, h('h3', {}, `Ports (${live.length} up)`), h('span', { class: 'row' }, h('button', { class: 'lk small', type: 'button', onclick: () => { showAll = !showAll; snmpPanel(d) } }, showAll ? 'Hide virtual ports' : 'Show virtual ports'), btn('All ports', () => portsDialog(d, ifs)))) : '',
    ifs.length ? faceplate(ifs, port, pick, showAll) : '', ifs.length ? portSummary(ifs, port) : '',
    x.ok && !live.some(f => f.in >= 0) && live.length ? h('p', { class: 'dim small' }, 'Traffic and errors show after the second poll, because they are the change between two readings.') : '')
  drawGraph(d, x)
}

async function drawGraph(d, x) {
  const box = $('#p-sgraph')
  if (!box) return
  const f = (x.ifs || []).find(f => f.name === gWhat)
  if (gWhat !== 'cpu' && !f?.hist) gWhat = 'cpu'
  if (gWhat === 'cpu' && x.cpu < 0 && x.mem < 0) return box.replaceChildren()
  let v
  try { v = await api('GET', `snmp/points?id=${d.id}&what=${encodeURIComponent(gWhat)}&range=${gRange}`) } catch { return box.replaceChildren() }
  if (gFor !== d.id) return
  const cpu = gWhat === 'cpu'
  const seg = h('div', { class: 'seg' }, [['1h', '1 h'], ['24h', '24 h']].map(([r, t]) => h('button', { type: 'button', 'aria-pressed': String(r === gRange), onclick: () => { gRange = r; drawGraph(d, x) } }, t)))
  box.replaceChildren(h('div', { style: 'display:flex;justify-content:space-between;align-items:center;margin-top:15px' },
    h('h3', { dir: 'auto' }, cpu ? 'CPU and memory' : `${gWhat} traffic`), h('div', { style: 'display:flex;gap:6px;align-items:center' }, cpu ? '' : h('button', { class: 'lk small', type: 'button', onclick: () => { gWhat = 'cpu'; drawGraph(d, x) } }, 'CPU'), seg)),
  lines(v.points, cpu ? [['CPU', p => p[1], 'a', v => v.toFixed(0) + '%'], ['Memory', p => p[2], 'b', v => v.toFixed(0) + '%']] : [['In', p => p[1], 'a', bps], ['Out', p => p[2], 'b', bps]], { pct: cpu, len: gRange === '1h' ? 3600 : 86400, step: gRange === '1h' ? 60 : 300, max: cpu ? 100 : f?.speed }))
}

// A small line graph of two series. Series: [name, value of a point, class, format].
// o: len and step in seconds, pct for a 0-100 scale, max for a port speed,
// fmt for the axis numbers, bars for a strip of shares (0-1) under the graph.
export function lines(pts, series, o) {
  const W = 286, H = 118, L = 44, B = 16, T = 8, t1 = now(), t0 = t1 - o.len
  pts = pts.filter(p => p[0] >= t0 - o.step)
  series = series.filter(s => pts.some(p => s[1](p) >= 0))
  if (pts.length < 2 || !series.length) return h('p', { class: 'dim', style: 'margin-top:10px' }, 'The graph appears after a few polls.')
  const top = Math.max(...pts.flatMap(p => series.map(s => s[1](p))), o.pct ? 1 : 1000)
  const nice = o.pct ? (top > 50 ? 100 : top > 20 ? 50 : 20) : niceTop(top)
  const x = t => L + (W - L) * Math.max(0, (t - t0) / o.len), y = v => T + (H - T - B) * (1 - Math.min(v, nice) / nice), base = H - B
  const s = svg('svg', { viewBox: `0 0 ${W} ${H}`, role: 'img', 'aria-label': series.map(s => s[0]).join(' and ') + ' over time' })
  const fmt = series[0][3]
  const axis = o.fmt || (v => o.pct ? v + '%' : tiny(v)), at = t => o.len > 86400 ? new Date(t * 1000).toLocaleDateString('en-GB', { day: 'numeric', month: 'short' }) : clock(t)
  for (const v of [0, nice / 2, nice]) s.append(svg('path', { class: 'ax', d: `M${L} ${y(v)}H${W}` }), svg('text', { x: L - 6, y: y(v) + 3.5, 'text-anchor': 'end' }, axis(v)))
  s.append(svg('text', { x: L, y: H - 2 }, at(t0)), svg('text', { x: (L + W) / 2, y: H - 2, 'text-anchor': 'middle' }, at((t0 + t1) / 2)), svg('text', { x: W, y: H - 2, 'text-anchor': 'end' }, 'now'))
  for (const [, val, cls] of series) {
    let d = '', prev = null
    for (const p of pts) {
      const v = val(p)
      if (v < 0) { prev = null; continue }
      d += (prev && p[0] - prev < o.step * 3.5 ? 'L' : 'M') + x(p[0]).toFixed(1) + ' ' + y(v).toFixed(1)
      prev = p[0]
    }
    s.append(svg('path', { class: 'ln ' + cls, d }))
  }
  const cur = svg('path', { class: 'cur', visibility: 'hidden' }), tip = h('div', { class: 'tip', hidden: true })
  s.append(cur)
  const wrap = h('div', { class: 'plot' }, s, tip)
  wrap.addEventListener('pointerleave', () => { cur.setAttribute('visibility', 'hidden'); tip.hidden = true })
  wrap.addEventListener('pointermove', e => {
    const b = s.getBoundingClientRect(), t = t0 + o.len * ((e.clientX - b.left) / b.width * W - L) / (W - L)
    const p = pts.reduce((m, q) => Math.abs(q[0] - t) < Math.abs(m[0] - t) ? q : m), px = x(p[0])
    cur.setAttribute('d', `M${px} ${T}V${base}`); cur.setAttribute('visibility', 'visible')
    tip.hidden = false
    tip.replaceChildren(...series.map(([n, val, , f]) => h('div', {}, h('b', {}, val(p) >= 0 ? f(val(p)) : '—'), ' ', n.toLowerCase())), ...(o.extra ? [o.extra(p)] : []), h('div', {}, o.len > 3600 ? `${when(p[0])}, ${o.avgWord || '5-minute average'}` : clock(p[0], true)))
    const fx = (px / W) * b.width, w = tip.offsetWidth
    tip.style.left = Math.max(0, Math.min(b.width - w, fx + (fx > b.width / 2 ? -w - 10 : 10))) + 'px'
  })
  if (o.bars) {
    for (const p of pts) {
      const v = o.bars(p)
      if (v > 0) s.append(svg('rect', { class: 'lossbar', x: (x(p[0]) - 1).toFixed(1), y: (base - Math.max(2, 14 * Math.min(1, v))).toFixed(1), width: 2.4, height: Math.max(2, 14 * Math.min(1, v)).toFixed(1) }))
    }
  }
  return h('div', {}, wrap, h('div', { class: 'legend' }, series.map(([n, , cls]) => h('span', {}, h('i', { class: cls }), n)), o.bars ? h('span', {}, h('i', { class: 'loss' }), o.barName || 'Lost') : '',
    o.max && !o.pct ? h('span', { style: 'margin-left:auto' }, `port speed ${speed(o.max)}`) : ''))
}
function niceTop(v) { let m = 1; while (m * 10 < v) m *= 10; return [1, 2, 5, 10].map(k => k * m).find(k => k >= v) }

// ---------- Choosing a profile for a device ----------

export function snmpPick(value, onPick, label = 'Ask it over SNMP') {
  const list = profiles()
  return h('label', { class: 'f' }, h('span', {}, label),
    h('select', { name: 'snmp', onchange: e => onPick(e.target.value) }, h('option', { value: '' }, list.length ? 'No' : 'No, add a profile in Settings first'), list.map(p => h('option', { value: p.id, selected: p.id === value }, p.name))),
    h('span', { class: 'help' }, list.length ? `Every ${S.cfg.settings.snmpEvery} seconds Fanar reads its port traffic, uptime, CPU and memory. It only reads.` : h('span', {}, 'An SNMP profile holds the community or SNMPv3 user. ', h('button', { class: 'lk', type: 'button', onclick: () => S.on.view('settings') }, 'Add one in Settings'), '.')))
}

// ---------- Settings ----------

export function snmpSettings(num) {
  const s = S.cfg.settings, list = profiles()
  const describe = p => p.version === '2c' ? `SNMP v2c, community saved${p.communityEnd ? `, ends in ${p.communityEnd}` : ''}` : `SNMPv3 user ${p.user}, ${p.level === 'authPriv' ? `${p.authProto} and ${p.privProto}` : p.level === 'authNoPriv' ? `${p.authProto}, not encrypted` : 'no password, not encrypted'}`
  return [
    h('div', { class: 'two' }, num('Ask every (seconds)', 'snmpEvery', 30, 600, 'Traffic is the average between two polls.')),
    list.length ? h('div', { class: 'profiles' }, list.map(p => h('div', { class: 'prof' },
      h('div', {}, h('b', { dir: 'auto' }, p.name), h('span', { class: 'dim small' }, describe(p), p.port !== 161 ? `, port ${p.port}` : '', ' · ', users(p.id).length ? `used by ${many(users(p.id).length, 'device')}` : 'not used yet')),
      h('div', { class: 'row' }, btn('Test', () => testProfile(p)), btn('Edit', () => editProfile(p)), btn('Remove', () => removeProfile(p), 'warnout'))))) : h('p', { class: 'dim', style: 'margin-top:10px' }, 'No profiles yet. A profile is the community, or the SNMPv3 user and passwords, that your devices accept.'),
    h('div', { class: 'row', style: 'margin-top:10px' }, btn('Add a profile', () => editProfile(null), list.length ? '' : 'main', 'plus'), btn('Draw the map for me', discover, '', 'auto')),
    h('p', { class: 'dim small', style: 'margin-top:12px' }, 'Communities and SNMPv3 passwords are kept in snmp.json in Fanar\'s folder, never in the map file or its backups. This window only sees their last four characters. ',
      h('button', { class: 'lk', type: 'button', onclick: () => S.on.help() }, 'How this works'), '.')]
}

const redraw = v => { if (v) S.snmp = v; S.on.cfg({ keepPanel: true }) }

function editProfile(p) {
  const dlg = $('#dlg'), w = p ? { ...p } : { version: '2c', level: 'authPriv', authProto: 'SHA256', privProto: 'AES', port: 161 }
  const err = h('p', { class: 'err', role: 'alert', hidden: true })
  const secret = (name, set, end, ph) => h('input', { type: 'password', name, autocomplete: 'off', spellcheck: 'false', placeholder: set ? `Saved${end ? `, ends in ${end}` : ''}. Leave empty to keep it.` : ph })
  const name = h('input', { type: 'text', dir: 'auto', value: p?.name || '', placeholder: 'Branch FortiGates', autocomplete: 'off' })
  const comm = secret('community', p?.version === '2c' && p.communitySet, p?.communityEnd, 'The read-only community')
  const user = h('input', { type: 'text', value: p?.user || '', placeholder: 'fanar', autocomplete: 'off', spellcheck: 'false' })
  const sel = (opts, v) => h('select', {}, opts.map(([k, t]) => h('option', { value: k, selected: k === v }, t)))
  const level = sel([['authPriv', 'Password and encryption (best)'], ['authNoPriv', 'Password, no encryption'], ['noAuthNoPriv', 'No password']], w.level)
  const auth = sel([['SHA', 'SHA'], ['SHA256', 'SHA-256'], ['SHA384', 'SHA-384'], ['SHA512', 'SHA-512'], ['SHA224', 'SHA-224'], ['MD5', 'MD5 (old)']], w.authProto || 'SHA256')
  const priv = sel([['AES', 'AES-128'], ['AES256', 'AES-256'], ['AES192', 'AES-192'], ['AES256C', 'AES-256 (Cisco)'], ['AES192C', 'AES-192 (Cisco)'], ['DES', 'DES (old)']], w.privProto || 'AES')
  const authPass = secret('authpass', p?.authSet, '', '8 characters or more'), privPass = secret('privpass', p?.privSet, '', '8 characters or more')
  const port = h('input', { type: 'number', min: 1, max: 65535, value: w.port || 161 })
  const v2 = h('div', {}, h('label', { class: 'f' }, h('span', {}, 'Community'), comm, h('span', { class: 'help' }, 'Use a read-only community. SNMP v2c sends it across the network unencrypted with every question, so allow only this PC to use it.')))
  const v3 = h('div', {}, h('div', { class: 'two' }, h('label', { class: 'f' }, h('span', {}, 'User'), user), h('label', { class: 'f' }, h('span', {}, 'Security'), level)),
    h('div', { class: 'two' }, h('label', { class: 'f', id: 'v3a' }, h('span', {}, 'Password check'), auth), h('label', { class: 'f', id: 'v3ap' }, h('span', {}, 'Authentication password'), authPass)),
    h('div', { class: 'two' }, h('label', { class: 'f', id: 'v3p' }, h('span', {}, 'Encryption'), priv), h('label', { class: 'f', id: 'v3pp' }, h('span', {}, 'Encryption password'), privPass)))
  const ver = h('div', { class: 'seg', role: 'group', 'aria-label': 'SNMP version' })
  const how = h('div', { class: 'note' })
  function show() {
    ver.replaceChildren(...[['2c', 'SNMP v2c'], ['3', 'SNMPv3']].map(([k, t]) => h('button', { type: 'button', 'aria-pressed': String(w.version === k), onclick: () => { w.version = k; show() } }, t)))
    v2.hidden = w.version !== '2c'; v3.hidden = w.version !== '3'
    const lv = level.value
    for (const id of ['v3a', 'v3ap']) v3.querySelector('#' + id).hidden = lv === 'noAuthNoPriv'
    for (const id of ['v3p', 'v3pp']) v3.querySelector('#' + id).hidden = lv !== 'authPriv'
    how.replaceChildren(icon('info'), h('span', {}, w.version === '2c'
      ? 'FortiGate: System > SNMP, add a community with this PC as a host, and allow SNMP on the interface Fanar reaches (set allowaccess snmp). Cisco: snmp-server community NAME RO, with an access list for this PC.'
      : 'FortiGate: System > SNMP, add an SNMPv3 user with this PC as a notification host, and allow SNMP on the interface. Cisco: snmp-server group, then snmp-server user with auth and priv. The names and passwords here must match the device.'))
  }
  level.addEventListener('change', show)
  async function save() {
    const body = { id: p?.id || '', name: name.value, version: w.version, community: comm.value, user: user.value, level: level.value, authProto: auth.value, authPass: authPass.value, privProto: priv.value, privPass: privPass.value, port: +port.value || 161 }
    try { const r = await api('PUT', 'snmp', body); dlg.close(); redraw(r.snmp); toast(p ? 'Profile saved' : 'Profile added. Pick it for a device in Edit, or test it.') } catch (e) { err.textContent = e.message; err.hidden = false }
  }
  dialog(p ? 'Edit SNMP profile' : 'Add an SNMP profile', [
    h('div', { class: 'two' }, h('label', { class: 'f' }, h('span', {}, 'Name'), name), h('div', { class: 'f' }, h('span', {}, 'Version'), ver)),
    v2, v3, h('div', { class: 'two' }, h('label', { class: 'f' }, h('span', {}, 'UDP port'), port, h('span', { class: 'help' }, 'Almost always 161.'))), how, err],
  [h('span', { class: 'dim' }, 'Kept in snmp.json, never in the map.'), btn('Cancel', () => dlg.close()), btn('Save', save, 'main')], 600)
  show(); name.focus()
}

function removeProfile(p) {
  const n = users(p.id).length
  dialog(`Remove ${p.name}?`, [h('p', {}, `Fanar deletes this profile and its ${p.version === '2c' ? 'community' : 'passwords'} from this PC.${n ? ` The ${many(n, 'device')} that use${n === 1 ? 's' : ''} it stop${n === 1 ? 's' : ''} being asked, and ${n === 1 ? 'its' : 'their'} graphs are no longer kept.` : ''} To stop the ${p.version === '2c' ? 'community' : 'user'} working everywhere, also remove it from your devices.`)],
    [btn('Cancel', () => $('#dlg').close()), btn('Remove', async () => {
      $('#dlg').close()
      try {
        const r = await api('PUT', 'snmp', { id: p.id, forget: true })
        S.snmp = r.snmp
        if (n) change(c => { for (const d of c.devices) if (d.snmp === p.id) d.snmp = '' })
        else redraw()
        toast(`${p.name} removed`)
      } catch (e) { toast(e.message) }
    }, 'warnout')], 480)
}

function testProfile(p) {
  const first = users(p.id).find(d => d.addr)
  const addr = h('input', { type: 'text', value: first?.addr || '', placeholder: '192.0.2.1', spellcheck: 'false', onkeydown: e => { if (e.key === 'Enter') go() } })
  const out = h('div', { role: 'status' }), run = btn('Ask it', go, 'main')
  async function go() {
    run.disabled = true
    out.replaceChildren(h('p', { class: 'dim', style: 'margin-top:12px' }, `Asking ${addr.value.trim()}…`))
    try {
      const v = await api('POST', 'snmp/test', { profile: p.id, addr: addr.value })
      out.replaceChildren(h('div', { class: 'sumup', style: 'margin-top:12px' }, h('b', { dir: 'auto' }, v.name || addr.value), h('span', { class: 'dim' }, `It answered. Up for ${span(v.uptime)}.`),
        h('p', {}, [v.cpu >= 0 && `CPU ${Math.round(v.cpu)}%`, v.mem >= 0 && `memory ${Math.round(v.mem)}%`, `${many(v.ifs, 'port')}, ${v.up} up`].filter(Boolean).join(', ') + '.'),
        v.descr ? h('p', { class: 'dim small', dir: 'auto' }, v.descr) : ''))
    } catch (e) { out.replaceChildren(h('p', { class: 'err', style: 'margin-top:12px' }, e.message)) }
    run.disabled = false
  }
  dialog(`Test ${p.name}`, [h('p', { class: 'dim', style: 'margin-bottom:10px' }, 'Fanar asks the device once for its name, uptime, ports, CPU and memory. Nothing is saved.'), h('label', { class: 'f' }, h('span', {}, 'Device IP address'), addr), out],
    [btn('Close', () => $('#dlg').close()), run], 520)
  addr.focus()
}

// ---------- Drawing the map from what Fanar finds ----------

export function discover() {
  const dlg = $('#dlg'), list = profiles()
  const net = h('input', { type: 'text', value: S.nets[0] || '', placeholder: '192.0.2.0/24', spellcheck: 'false', 'aria-label': 'Subnet', list: 'dnets', onkeydown: e => { if (e.key === 'Enter') start() } })
  const prof = h('select', { 'aria-label': 'SNMP profile' }, h('option', { value: '' }, 'Ping only, no SNMP'), list.map(p => h('option', { value: p.id, selected: p === list[0] }, p.name)))
  const out = h('div'), note = h('span', { class: 'dim' }), add = btn('Add to the map', go, 'main'), run = btn('Start', start)
  let res = null, picked = new Set(), timer
  add.disabled = true
  const have = () => new Map(S.cfg.devices.filter(d => d.addr).map(d => [d.addr, d]))

  async function start() {
    clearTimeout(timer)
    try { await api('POST', 'discover', { net: net.value, profile: prof.value }) } catch (e) { note.textContent = e.message; return }
    res = null; run.disabled = true; add.disabled = true; note.textContent = ''; poll(true)
  }
  async function poll(fresh, root) {
    if (!dlg.open) return
    const v = await api('GET', 'discover' + (root ? '?root=' + encodeURIComponent(root) : '')).catch(() => null)
    if (!v) return
    if (v.busy) {
      if (fresh) out.replaceChildren(h('div', { class: 'bar' }, h('i', { style: 'width:0' })), h('p', { class: 'dim small', style: 'margin-top:8px' }))
      const b = out.querySelector('.bar i'), p = out.querySelector('p')
      if (v.stage === 'ping') { if (b) b.style.width = 50 * v.done / v.total + '%'; if (p) p.textContent = `Pinging ${v.net}: ${v.done} of ${v.total} addresses` }
      else { if (b) b.style.width = '75%'; if (p) p.textContent = `Asking ${many(v.asked, 'device')} for their names and neighbours over SNMP` }
      timer = setTimeout(() => poll(false), 400)
      return
    }
    run.disabled = false
    if (!v.nodes.length && v.stage !== 'done') return out.replaceChildren()
    const keep = res && res.net === v.net
    res = v
    if (!keep) picked = new Set(v.nodes.filter(n => !(n.ip && have().has(n.ip))).map(n => n.key))
    show()
  }
  function show() {
    const v = res, hv = have(), byKey = new Map(v.nodes.map(n => [n.key, n]))
    const top = v.nodes.filter(n => n.deg > 0)
    const cnt = { snmp: v.nodes.filter(n => n.snmp).length, nb: v.nodes.filter(n => n.seen === 'neighbour').length }
    const sum = h('p', {}, `Found ${many(v.nodes.length, 'device')} and ${many(v.links.length, 'cable')} in ${Math.max(1, Math.round(v.took))} s. `,
      v.profile ? `${cnt.snmp} of ${v.asked} answered SNMP${cnt.nb ? `, and ${many(cnt.nb, 'more device')} ${cnt.nb === 1 ? 'was' : 'were'} found as their neighbours` : ''}.` : 'Without SNMP, Fanar cannot see the cables, so the devices are added in a block.')
    const rootSel = top.length ? h('label', { class: 'f', style: 'margin-top:10px' }, h('span', {}, 'Top of the drawing'),
      h('select', { onchange: e => poll(false, e.target.value) }, top.sort((a, b) => b.deg - a.deg).map(n => h('option', { value: n.key, selected: n.key === v.root }, `${n.name} (${kindName(n.type)}, ${many(n.deg, 'cable')})`))),
      h('span', { class: 'help' }, 'Cables point away from it, so a device behind a dead link shows as unreachable instead of sending its own alert. You can turn any cable around later.')) : ''
    const via = n => n.seen === 'neighbour' ? `neighbour of ${byKey.get(n.up)?.name || 'another device'}` : n.snmp ? 'ping and SNMP' : 'ping'
    const rows = [...v.nodes].sort((a, b) => a.level - b.level || a.name.localeCompare(b.name, 'en', { numeric: true }))
    out.replaceChildren(sum, rootSel, h('div', { class: 'scroll' }, h('table', {}, h('thead', {}, h('tr', {}, h('th', {}, h('input', { type: 'checkbox', checked: picked.size > 0, 'aria-label': 'Select all', onchange: e => { for (const n of v.nodes) if (!(n.ip && hv.has(n.ip))) e.target.checked ? picked.add(n.key) : picked.delete(n.key); show() } })), h('th', {}, 'Name'), h('th', {}, 'Address'), h('th', {}, 'Found by'), h('th', { class: 'n' }, 'Cables'))),
      h('tbody', {}, rows.map(n => {
        const old = n.ip && hv.get(n.ip)
        return h('tr', { title: n.note || n.descr || '' }, h('td', {}, h('input', { type: 'checkbox', value: n.key, checked: picked.has(n.key) || !!old, disabled: !!old, 'aria-label': n.name, onchange: e => { e.target.checked ? picked.add(n.key) : picked.delete(n.key); count() } })),
          h('td', {}, h('span', { class: 'st' }, icon(n.type), h('span', { dir: 'auto' }, n.name)), old ? h('div', { class: 'dim small' }, `Already on the map as ${title(old)}`) : n.note ? h('div', { class: 'dim small' }, 'No SNMP answer') : ''),
          h('td', {}, n.ip || h('span', { class: 'dim' }, 'none shared')), h('td', { class: 'dim' }, via(n)), h('td', { class: 'n' }, n.deg || ''))
      })))),
    v.nodes.some(n => !n.ip) ? h('p', { class: 'dim small', style: 'margin-top:8px' }, 'A device whose neighbour shared no IP address is drawn but not checked, until you give it one.') : '')
    count()
  }
  function count() {
    const n = picked.size
    add.disabled = !n
    add.textContent = n ? `Add ${many(n, 'device')} to the map` : 'Add to the map'
    note.textContent = res ? (res.nodes.length ? 'Nothing is added until you press Add.' : `Nothing on ${res.net} answered a ping.`) : ''
  }
  function go() {
    const v = res, hv = have()
    const nodes = v.nodes.filter(n => picked.has(n.key) || (n.ip && hv.has(n.ip)))
    dlg.close()
    if (S.view !== 'map') S.on.view('map')
    const n = addFound(nodes, v.links, { snmp: v.profile })
    const cables = v.links.filter(l => nodes.some(x => x.key === l.a) && nodes.some(x => x.key === l.b)).length
    toast(`${many(n, 'device')} and ${many(cables, 'cable')} added. Drag them where you like.`, 'Undo', doUndo)
  }
  dialog('Draw the map for me', [
    h('p', { class: 'dim', style: 'margin-bottom:12px' }, 'Fanar pings each address in the subnet once. With an SNMP profile it then asks each device that answered for its name, its model and its neighbours (LLDP, and CDP on Cisco), and draws the cables between them. Nothing runs until you press Start.'),
    h('div', { class: 'two' }, h('label', { class: 'f' }, h('span', {}, 'Subnet, up to a /20'), h('div', { style: 'display:flex;gap:8px' }, net, run), h('datalist', { id: 'dnets' }, S.nets.map(n => h('option', { value: n })))),
      h('label', { class: 'f' }, h('span', {}, 'Ask over SNMP with'), prof)),
    list.length ? '' : h('p', { class: 'note' }, icon('info'), h('span', {}, 'To draw the cables, Fanar needs an SNMP profile. ', h('button', { class: 'lk', type: 'button', onclick: () => { dlg.close(); S.on.view('settings') } }, 'Add one in Settings'), ' first, or start with ping only.')),
    out],
  [note, btn('Cancel', () => dlg.close()), add], 720)
  // Show the last result again, if there is one and it is still fresh.
  api('GET', 'discover').then(v => { if (v.busy || v.nodes.length) { net.value = v.net; if (v.profile) prof.value = v.profile; poll(true) } }).catch(() => {})
  net.focus()
}
