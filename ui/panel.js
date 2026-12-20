// The right-hand panel: what is happening now, one device, or an edit form.
import { S, h, svg, icon, ICON, KINDS, $, ib, btn, dot, stat, dev, title, tally, ms, pct, span, now, when, clock, many, uid, change, pickSel, one, ups, loops, kindName, monitored, toast, api, STATUS, MEANS, portName, pref, mapDevs, maintActive, mapInMaint, maintEnd, untilText, MAINT_FOR, startMaint, mapOf, kidsOf, within, mapPath } from './util.js'
import { reveal, flash, tidy, join, draw, centre } from './map.js'
import { snmpPanel, snmpPick, discover, profName } from './snmp.js'
import { ispPanel, ispForm } from './isp.js'
import { expiryPanel, datesForm } from './expiry.js'
import { assetPanel, assetForm } from './assets.js'
import { backupPanel, backupForm } from './backup.js'
import { noteRow, outagePanel } from './incidents.js'
import { canEdit, checkNow, maint, pause, unacked, moveDevs, mapTree, copy, duplicate } from './acts.js'
import { ack, canAck, ackRow } from './alerts.js'

const el = $('#panel')
let range = '24h', hist = null, histFor = ''

export function panel() {
  const { kind } = S.sel, id = one()
  el.scrollTop = 0
  el.classList.toggle('has', !!(S.edit || S.sel.ids.size)) // on a phone the panel shows only for a selection
  if (kind === 'dev' && S.sel.ids.size > 1) return el.replaceChildren(...bulk())
  if (S.edit && kind === 'dev' && dev(id)) return el.replaceChildren(...form(dev(id)))
  if (S.edit && kind === 'link') { const l = S.cfg.links.find(l => l.id === id); if (l) return el.replaceChildren(...linkForm(l)) }
  if (S.edit && kind === 'zone') { const z = S.cfg.zones.find(z => z.id === id); if (z) return el.replaceChildren(...zoneForm(z)) }
  if (kind === 'dev' && dev(id)) { histFor = ''; hist = null; recentFor = ''; el.replaceChildren(h('div', { id: 'p-live' }), h('div', { id: 'p-how', class: 'sec' }), h('div', { id: 'p-recent', class: 'sec' }), h('div', { id: 'p-chart', class: 'sec' }), h('div', { id: 'p-isp', class: 'sec', hidden: true }), h('div', { id: 'p-snmp', class: 'sec', hidden: true }), h('div', { id: 'p-exp', class: 'sec', hidden: true }), h('div', { id: 'p-asset', class: 'sec', hidden: true }), h('div', { id: 'p-bak', class: 'sec', hidden: true }), h('div', { id: 'p-out', class: 'sec', hidden: true }), h('div', { id: 'p-rest' })); details(); chart(); ispPanel(dev(id)); snmpPanel(dev(id)); expiryPanel(dev(id)); assetPanel(dev(id)); backupPanel(dev(id)); outagePanel(dev(id)); return }
  if (S.edit) return el.replaceChildren(...mapForm())
  el.replaceChildren(...overview())
}

// Called when states change. Forms are left alone so typing is never lost.
export function panelLive(ids) {
  if (S.edit) { const s = $('#p-state'); if (s && one()) s.replaceChildren(stateLine(dev(one()))); return }
  if (S.sel.kind === 'dev' && one() && dev(one())) { if (!ids || ids.includes(one())) { details(); chart(true); ispPanel(dev(one()), true); snmpPanel(dev(one()), true) } return }
  el.replaceChildren(...overview())
}

const open = id => { pickSel('dev', [id]) }
const go = id => { const d = dev(id); if (!d) return; if (S.view === 'map') { const m = S.map; reveal(id); if (m !== S.map) S.on.cfg({}); else draw() } pickSel('dev', [id]); if (S.view === 'map') flash(id) }
export const goTo = go

// ---------- Now ----------

export function headline() {
  const t = tally(), n = S.cfg.devices.filter(d => monitored(d) && !d.paused).length
  if (!n) return S.cfg.devices.length ? 'Nothing is being checked yet' : 'No devices yet'
  if (S.blind) return 'No device answers'
  if (t.down) return `${t.down} down` + (t.unreach ? `, ${t.unreach} unreachable` : '')
  if (t.warn) return `All up, ${many(t.warn, 'warning')}`
  if (t.unknown === n) return 'Checking'
  return 'Everything is up'
}

function overview() {
  const list = S.cfg.devices, n = list.filter(d => monitored(d) && !d.paused).length
  const bad = list.filter(d => ['down', 'warn'].includes(stat(d)) || S.live.get(d.id)?.flap).sort((a, b) => STATUS[stat(a)][1] - STATUS[stat(b)][1] || S.live.get(b.id).since - S.live.get(a.id).since)
  const cut = new Map()
  for (const d of list) if (stat(d) === 'unreach') { const w = S.live.get(d.id).why || ''; cut.set(w, (cut.get(w) || 0) + 1) }
  const out = [h('div', { class: 'sec' }, h('h2', {}, headline()), h('p', { class: 'dim', style: 'margin-top:3px' }, n ? `${many(n, 'device')} checked every ${S.cfg.settings.interval} seconds` : 'Add an IP address to a device to start checking it.'), activity(n))]
  if (list.length && !pref('tipSeen')) out.push(h('div', { class: 'sec' }, h('div', { class: 'tipcard' }, icon('info'), h('span', {}, h('b', {}, 'New to Fanar?'), ' Click a device to see what is checked, when, and why it has its colour.', h('span', { class: 'row', style: 'margin-top:8px' }, btn('How Fanar works', () => S.on.help()), btn('Hide this', () => { pref('tipSeen', '1'); panel() }))))))
  if (bad.length) out.push(h('div', { class: 'sec' }, h('h3', {}, 'Needs attention'), h('div', {}, bad.slice(0, 60).map(d => {
    const l = S.live.get(d.id), s = stat(d)
    return h('button', { class: 'li s-' + s, type: 'button', onclick: () => go(d.id) }, dot(s), h('span', {}, h('b', { dir: 'auto' }, title(d)), h('span', { class: 'r' }, l.flap ? 'Keeps going down and up' : l.why === 'slow' ? `Slow: ${ms(l.ms)}` : l.why)), h('span', { class: 't' }, span(now() - l.since)))
  }), [...cut].map(([w, n]) => h('div', { class: 'li' }, dot('unreach'), h('span', {}, h('b', {}, many(n, 'device') + ' unreachable'), h('span', { class: 'r' }, w.replace(/^b/, 'B'))))))))
  const mm = S.cfg.maps.find(m => m.id === S.map)
  if (mm && list.length) out.push(h('div', { class: 'sec' }, h('h3', {}, 'Maintenance'), mapMaintRow(mm)))
  const ev = fold(S.events.slice(-250)).reverse().slice(0, 25)
  if (ev.length) out.push(h('div', { class: 'sec' }, h('h3', {}, 'Recent changes'), h('div', {}, ev.map(e => {
    const [s, b, r] = say(e)
    return h(e.dev && dev(e.dev) && !e.n ? 'button' : 'div', { class: 'li', type: 'button', onclick: e.dev && !e.n && dev(e.dev) ? () => go(e.dev) : null }, dot(s), h('span', {}, h('b', { dir: 'auto' }, b), h('span', { class: 'r' }, r)), h('span', { class: 't', title: when(e.t) }, when(e.t)))
  }))))
  return out
}

// A live line that shows Fanar is working: when it last heard back.
function activity(n) {
  if (!n) return ''
  let last = 0
  for (const l of S.live.values()) if (l.last > last) last = l.last
  if (S.lost) return h('p', { class: 'pulse off' }, h('i'), 'Not running. What you see is from the last update.')
  if (!last) return h('p', { class: 'pulse' }, h('i'), 'Running the first checks')
  return h('p', { class: 'pulse', title: 'Fanar checks each device on its own timer, so checks come in all the time.' }, h('i'), `Monitoring. Last check ${ago(last)}`)
}
const ago = t => { const s = Math.max(0, Math.round(now() - t)); return s < 5 ? 'just now' : s < 60 ? s + ' s ago' : span(s) + ' ago' }

// Why a device has its colour, in one or two sentences.
export function explain(d) {
  const m = maintLine(d), w = colour(d)
  return m ? m + ' ' + w : w
}

// Why it is quiet: its own maintenance, or a map it is on.
export function maintLine(d) {
  const own = maintActive(d.maint), maps = S.cfg.maps.filter(m => d.pos[m.id] && maintActive(m.maint))
  if (!own && !maps.length) return ''
  const end = maintEnd([own && d.maint, ...maps.map(m => m.maint)].filter(Boolean))
  return `${own ? 'It is in maintenance' : `The ${maps[0].name} map is in maintenance`} ${untilText(end)}. Fanar still checks it and logs every change, but sends no alerts and does not count the time as downtime.`
}

function colour(d) {
  const s = stat(d), l = S.live.get(d.id) || {}, st = S.cfg.settings, fails = d.fails || st.fails, slow = d.slowMs || st.slowMs
  if (l.flap) return 'It keeps going down and coming back. Every change is still logged, but alerts for it are on hold until it stays up or down for 15 minutes.'
  if (s === 'up') return l.sus ? 'It missed its last check, so Fanar is checking again every 3 seconds to be sure.' : `It answered its last check${l.ms >= 0 ? ` in ${ms(l.ms)}` : ''}.`
  if (s === 'warn') return l.why === 'slow' ? `It answers, but three checks in a row took longer than ${slow} ms.` : `It answers, but a check fails. ${(l.why || '').replace(/\.?$/, '.')}`
  if (s === 'down' && d.strict && l.parts?.some(p => p.ok)) return `It answers, but a check fails, and it is set to count any failed check as down. ${(l.why || '').replace(/\.?$/, '.')}`
  if (s === 'down') return `${many(fails, 'check')} in a row got no answer, and the path to it works, so Fanar counts it as down.${l.why ? ' ' + l.why.replace(/\.?$/, '.') : ''}`
  if (s === 'unreach') return `Fanar does not count it as down, because the device it is reached through is down${l.why ? ` (${l.why.replace(/^behind /i, 'behind ')})` : ''}. It gets no alert of its own.`
  return MEANS[s]
}

// Forty branches behind one dead link are one line, not forty.
export function fold(list) {
  const out = []
  for (const e of list) {
    const key = e.kind === 'dev' && (e.to === 'unreach' ? 'cut' + e.reason : e.from === 'unreach' && e.to === 'up' ? 'back' : '')
    if (key) {
      let hit
      for (let i = out.length - 1; i >= Math.max(0, out.length - 12); i--) if (out[i].key === key && e.t - out[i].t < 240) { hit = out[i]; break }
      if (hit) { hit.n = (hit.n || 1) + 1; continue }
    }
    out.push({ ...e, key })
  }
  return out
}

// One event as [status, what, detail]
export function say(e) {
  if (e.kind === 'start') return ['none', 'Fanar started', '']
  if (e.kind === 'stop') return ['none', 'Fanar stopped', '']
  if (e.kind === 'sleep') return ['none', 'This PC was asleep', 'for ' + span(e.dur)]
  if (e.kind === 'blind') return ['unseen', 'No device answered', 'This PC may have been off the work network']
  if (e.kind === 'sight') return ['up', 'Devices answered again', 'after ' + span(e.dur)]
  if (e.kind === 'maint') {
    const map = e.map && (S.cfg.maps.find(m => m.id === e.map)?.name || e.name), who = map ? `${map} map` : (dev(e.dev) && title(dev(e.dev))) || e.name || 'Deleted device'
    return e.to === 'off' ? ['maint', who, 'Maintenance ended'] : ['maint', who, 'Maintenance started, ' + untilText(e.until) + '. No alerts meanwhile']
  }
  const name = e.n ? many(e.n, 'device') : (dev(e.dev) && title(dev(e.dev))) || e.name || 'Deleted device'
  if (e.kind === 'stilldown') return ['down', name, 'Still down after maintenance ended']
  if (e.kind === 'backup') return e.to === 'failed' ? ['warn', name, 'Configuration backup failed: ' + e.reason] : e.to === 'changed' ? ['none', name, 'Configuration changed: ' + e.reason] : ['up', name, 'Configuration backed up again']
  if (e.kind === 'ack') return ['down', name, `Acknowledged by ${e.by || 'someone'}`]
  if (e.kind === 'escalate') return ['down', name, `Escalated: still down after ${span(e.dur)} and nobody acknowledged it`]
  if (e.kind === 'wan') {
    const r = e.to === 'ok' ? ['up', `${name} ${e.what}`, 'ISP link good again'] : [e.to === 'down' ? 'down' : 'warn', `${name} ${e.what}`, (e.to === 'down' ? 'ISP link not answering' : 'ISP link poor') + (e.reason ? ': ' + e.reason : '')]
    if (e.maint) r[2] += ' (maintenance, no alert)'
    return r
  }
  if (e.kind === 'expiry') return [e.until && e.until <= e.t ? 'down' : 'warn', `${name}: ${e.what}`, e.reason[0].toUpperCase() + e.reason.slice(1) + (e.maint ? ' (maintenance, no alert)' : '')]
  const r = said(e, name)
  if (e.maint) r[2] += ' (maintenance, no alert)'
  return r
}

function said(e, name) {
  if (e.kind === 'flap') return ['warn', name, `Went down ${e.reason}. Alerts on hold`]
  if (e.kind === 'steady') return e.to === 'down' ? ['down', name, 'Stopped going up and down, and stays down'] : ['up', name, 'Steady again']
  if (e.to === 'down') return ['down', name, 'Down. ' + e.reason]
  if (e.to === 'unreach') return ['unreach', name, 'Unreachable, ' + e.reason]
  if (e.to === 'warn') return ['warn', name, e.reason === 'slow' ? 'Slow' : e.reason]
  if (e.to === 'paused') return ['paused', name, 'Paused']
  if (e.from === 'down') return ['up', name, 'Back up after ' + span(e.dur)]
  if (e.from === 'unreach') return ['up', name, 'Reachable again']
  return ['up', name, 'Back to normal']
}

// ---------- One device ----------

function stateLine(d) {
  const s = stat(d), l = S.live.get(d.id)
  return h('div', { class: 'state s-' + s }, dot(s), STATUS[s][0], s !== 'none' && s !== 'unknown' && l ? h('span', { class: 't' }, `for ${span(now() - l.since)}`) : '')
}

function details() {
  const d = dev(one()), l = S.live.get(d.id) || {}, s = stat(d), box = $('#p-live')
  if (!box) return
  const web = d.http || (d.addr ? 'https://' + d.addr : '')
  box.replaceChildren(h('div', { class: 'sec' },
    h('div', { class: 'head' }, h('div', {}, h('h2', { dir: 'auto' }, title(d)), h('p', { class: 'dim' }, kindName(d.type), d.addr ? [', ', h('button', { class: 'lk', type: 'button', title: 'Copy', onclick: () => navigator.clipboard.writeText(d.addr).then(() => toast('Copied ' + d.addr)) }, d.addr)] : '')), h('span', { class: 'x' }, ib('x', 'Close', () => pickSel('', [])))),
    stateLine(d),
    h('p', { class: 'why' }, explain(d)), ackRow(d), noteRow(d, () => details()),
    h('div', { class: 'row', style: 'margin-top:13px' }, btn('Edit', () => S.on.edit(true), '', 'pencil'),
      monitored(d) && !d.paused && btn('Check now', () => api('POST', 'check', { ids: [d.id] }).then(() => toast('Checking ' + title(d)))),
      web && h('a', { class: 'btn', href: web, target: '_blank', rel: 'noreferrer' }, 'Open page')),
    maintRow(d)))
  $('#p-chart').hidden = s === 'none'
  const how = $('#p-how')
  if (how) how.replaceChildren(...checking(d, l))
  recent(true)
  const up = ups(d.id), dn = S.cfg.links.filter(x => x.dep && x.a === d.id).map(x => dev(x.b)), peer = S.cfg.links.filter(x => !x.dep && (x.a === d.id || x.b === d.id)).map(x => dev(x.a === d.id ? x.b : x.a))
  const rows = [...up.map(x => [x, 'upstream']), ...peer.map(x => [x, 'same level']), ...dn.map(x => [x, 'behind it'])]
  const ev = S.events.filter(e => e.dev === d.id).slice(-12).reverse()
  $('#p-rest').replaceChildren(
    ...(rows.length ? [h('div', { class: 'sec' }, h('h3', {}, 'Connected to'), h('div', {}, rows.slice(0, 40).map(([x, r]) => h('div', { class: 'conn' }, dot(stat(x)), h('button', { class: 'lk', type: 'button', dir: 'auto', onclick: () => go(x.id) }, title(x)), h('span', { class: 'r' }, r))), rows.length > 40 ? h('p', { class: 'dim' }, `and ${rows.length - 40} more`) : ''))] : []),
    ...(d.notes ? [h('div', { class: 'sec' }, h('h3', {}, 'Notes'), h('p', { dir: 'auto', style: 'white-space:pre-wrap' }, d.notes))] : []),
    ...(ev.length ? [h('div', { class: 'sec' }, h('h3', {}, 'History'), h('div', {}, ev.map(e => { const [s, , r] = say(e); return h('div', { class: 'li' }, dot(s), h('span', {}, r), h('span', { class: 't' }, when(e.t))) })))] : []))
}

// ---------- Maintenance ----------

const OFF = () => ({ on: false, until: 0 })
const pickFor = (label, fn) => h('select', { 'aria-label': label, onchange: e => { if (e.target.value !== '') fn(startMaint(+e.target.value)) } },
  h('option', { value: '' }, label), MAINT_FOR.map(([s, t]) => h('option', { value: s }, s ? 'For ' + t : t)))

// Start or end maintenance for one device.
function maintRow(d, help) {
  const set = m => change(() => { d.maint = m })
  if (maintActive(d.maint)) return h('div', { class: 'row', style: 'margin-top:10px' }, h('span', { class: 'mtag' }, dot('maint'), 'In maintenance ' + untilText(d.maint.until)), btn('End maintenance', () => set(OFF())))
  return h('div', { style: 'margin-top:10px' }, pickFor('Start maintenance', set),
    help && h('span', { class: 'help' }, 'For planned work. Fanar keeps checking it and logs every change, but sends no alerts and does not count downtime. If it is still down when maintenance ends, you get one alert.'))
}

// The same for every device on a map.
function mapMaintRow(m) {
  const set = x => change(() => { m.maint = x })
  if (maintActive(m.maint)) return [h('p', { class: 'mtag', style: 'margin-top:6px' }, dot('maint'), `The whole map is in maintenance ${untilText(m.maint.until)}`), h('p', { class: 'dim small' }, 'Its devices are still checked, but send no alerts.'), h('div', { class: 'row', style: 'margin-top:8px' }, btn('End maintenance', () => set(OFF())))]
  return [h('p', { class: 'dim small', style: 'margin-top:3px' }, `Silence alerts for every device on ${m.name} during planned work.`), h('div', { style: 'margin-top:8px' }, pickFor('Start maintenance for this map', set))]
}
export const endMapMaint = id => { const m = S.cfg.maps.find(m => m.id === id); if (m) change(() => { m.maint = OFF() }) }

// What is checked, how often, and when it last happened.
function checking(d, l) {
  const st = S.cfg.settings, every = d.interval || st.interval, slow = d.slowMs || st.slowMs, wait = d.timeout || st.timeout, fails = d.fails || st.fails
  if (d.paused) return [h('h3', {}, 'How it is checked'), h('p', { class: 'dim' }, 'Not checked while paused. Untick Pause in Edit to start again.')]
  if (!monitored(d)) return [h('h3', {}, 'How it is checked'), h('p', { class: 'dim' }, 'Nothing is checked. Give it an IP address in Edit, and Fanar starts with a ping.')]
  const part = n => (l.parts || []).find(p => p.n === n)
  const row = (n, what) => { const p = part(n); return h('div', { class: 'chk' + (p && !p.ok ? ' bad' : '') }, dot(!p ? 'unknown' : p.ok ? 'up' : 'down'), h('span', {}, h('b', {}, n), h('span', { class: 'r' }, what)), h('span', { class: 't', title: p?.note || '' }, !p ? 'waiting' : p.ok ? [ms(p.ms) || 'ok', p.note ? ', ' + p.note : ''] : p.note || 'failed')) }
  const rows = [
    d.ping && d.addr && row('Ping', `Echo request to ${d.addr}`),
    ...(d.addr ? d.tcp : []).map(p => row('TCP ' + p, `Opens port ${portName(p)} and closes it`)),
    d.http && row('Web page', `Loads ${d.http}. Below HTTP 500 counts as working`)].filter(Boolean)
  const next = l.last ? Math.max(0, Math.round(l.last + every - now())) : null
  return [h('h3', {}, 'How it is checked'), h('div', {}, rows),
    h('p', { class: 'dim small' }, `Every ${every} seconds${d.interval ? ' (its own value)' : ''}. Waits up to ${wait} ms${d.timeout ? ' (its own value)' : ''}. Down after ${many(fails, 'miss', 'misses')} in a row${d.fails ? ' (its own value)' : ''}, slow above ${slow} ms.${d.strict ? ' Any failed check counts as down, not only a missed ping.' : ''}`),
    l.last ? h('p', { class: 'dim small' }, `Last checked ${clock(l.last, true)}`, l.sus ? ', checking again in a few seconds' : next != null ? `, next in about ${next} s` : '', '.') : h('p', { class: 'dim small' }, 'The first check runs in a moment.')]
}

// The last checks one by one, from the 2-hour history.
let recentFor = '', recentAt = 0
async function recent(soft) {
  const box = $('#p-recent'), id = one(), d = dev(id)
  if (!box || !d) return
  if (!monitored(d) || d.paused) { box.hidden = true; return }
  box.hidden = false
  if (soft && recentFor === id && now() - recentAt < 4) return
  recentFor = id; recentAt = now()
  let v
  try { v = await api('GET', `history?id=${id}&range=2h`) } catch { return }
  if (one() !== id || S.edit) return
  const pts = v.points.slice(-30)
  if (!pts.length) return box.replaceChildren(h('h3', {}, 'Recent checks'), h('p', { class: 'dim' }, 'The first results appear here after a few seconds.'))
  const top = Math.max(...pts.map(p => p[1]), 1), miss = pts.filter(p => p[1] < 0).length, last = pts.at(-1)
  box.replaceChildren(h('div', { class: 'rh' }, h('h3', {}, 'Recent checks'), h('span', { class: 'dim small' }, miss ? `${miss} of ${pts.length} missed` : `all ${pts.length} answered`)),
    h('div', { class: 'strip', role: 'img', 'aria-label': `Last ${pts.length} checks, ${miss} missed` }, pts.map(p => h('i', { class: p[1] < 0 ? 'x' : '', style: p[1] < 0 ? '' : `height:${Math.max(12, 100 * p[1] / top)}%`, title: `${clock(p[0], true)}: ${p[1] < 0 ? 'no answer' : ms(p[1])}` }))),
    h('div', { class: 'legend' }, h('span', {}, 'oldest'), h('span', { style: 'margin-left:auto' }, `latest ${clock(last[0], true)}: ${last[1] < 0 ? 'no answer' : ms(last[1])}`)))
}

async function chart(soft) {
  const box = $('#p-chart'), id = one()
  if (!box || box.hidden) return
  if (soft && hist && histFor === id + range && now() - hist.got < (range === '2h' ? 5 : 60)) return
  const key = id + range
  if (soft && histFor === 'wait' + key) return
  histFor = 'wait' + key
  let v
  try { v = await api('GET', `history?id=${id}&range=${range}`) } catch { return }
  if (one() !== id || S.edit || histFor !== 'wait' + key) return
  histFor = key; hist = v; v.got = now()
  const st = v.stats, hover = box.querySelector('.plot:hover')
  if (soft && hover) return
  box.replaceChildren(
    h('h3', {}, 'Uptime'), h('div', { class: 'trio' }, [['Last 24 hours', st.up24], ['Last 7 days', st.up7], ['Last 30 days', st.up30]].map(([t, n]) => h('div', {}, h('b', {}, pct(n) || 'No data'), h('span', {}, t)))),
    st.loss24 > 0 ? h('p', { class: 'dim', style: 'font-size:12.5px;margin-top:5px' }, `${pct(st.loss24)} of checks missed in 24 hours`) : '',
    h('div', { style: 'display:flex;justify-content:space-between;align-items:center;margin-top:15px' }, h('h3', {}, 'Latency'), h('div', { class: 'seg' }, [['2h', '2 h'], ['24h', '24 h'], ['7d', '7 d']].map(([r, t]) => h('button', { type: 'button', 'aria-pressed': String(r === range), onclick: () => { range = r; chart() } }, t)))),
    plot(v))
}

function plot(v) {
  const W = 286, H = 118, L = 34, B = 16, T = 8, len = { '2h': 7200, '24h': 86400, '7d': 604800 }[range], t1 = v.now, t0 = t1 - len
  const pts = v.points.filter(p => p[0] + v.step >= t0)
  if (pts.length < 2) return h('p', { class: 'dim', style: 'margin-top:10px' }, 'The graph appears after a few checks.')
  const top = Math.max(...pts.map(p => p[1]), 1), nice = [1, 2, 4, 5, 10, 20, 40, 50, 100, 200, 400, 500, 1000, 2000, 4000, 5000, 10000].find(n => n >= top) || top
  const x = t => L + (W - L) * Math.max(0, (t - t0) / len), y = m => T + (H - T - B) * (1 - m / nice), base = H - B
  const s = svg('svg', { viewBox: `0 0 ${W} ${H}`, role: 'img', 'aria-label': 'Latency over time' })
  for (const m of [0, nice / 2, nice]) s.append(svg('path', { class: 'ax', d: `M${L} ${y(m)}H${W}` }), svg('text', { x: L - 6, y: y(m) + 3.5, 'text-anchor': 'end' }, m < 1 && m > 0 ? m.toFixed(1) : m))
  const day = t => new Date(t * 1000).toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })
  const lab = range === '7d' ? day : clock
  s.append(svg('text', { x: L, y: H - 2 }, lab(t0)), svg('text', { x: (L + W) / 2, y: H - 2, 'text-anchor': 'middle' }, lab((t0 + t1) / 2)), svg('text', { x: W, y: H - 2, 'text-anchor': 'end' }, 'now'))
  let path = '', last = null, missed = false
  const wide = Math.max(1.5, (W - L) * v.step / len)
  for (const p of pts) {
    if (p[3] >= .5) { s.append(svg('rect', { class: 'gone', x: x(p[0]), y: T, width: Math.min(wide, W - x(p[0])), height: base - T })); missed = true }
    else if (p[3] > 0) { s.append(svg('rect', { class: 'miss', x: x(p[0]), y: base - 5, width: Math.max(1.5, Math.min(wide, 3)), height: 5 })); missed = true }
    if (p[1] < 0) { last = null; continue }
    path += (last && p[0] - last < v.step * 3.5 ? 'L' : 'M') + x(p[0]).toFixed(1) + ' ' + y(p[1]).toFixed(1)
    last = p[0]
  }
  s.append(svg('path', { class: 'ln', d: path }))
  const cur = svg('path', { class: 'cur', visibility: 'hidden' }), cd = svg('circle', { class: 'cd', r: 4, visibility: 'hidden' }), tip = h('div', { class: 'tip', hidden: true })
  s.append(cur, cd)
  const wrap = h('div', { class: 'plot' }, s, tip)
  const hide = () => { cur.setAttribute('visibility', 'hidden'); cd.setAttribute('visibility', 'hidden'); tip.hidden = true }
  wrap.addEventListener('pointerleave', hide)
  wrap.addEventListener('pointermove', e => {
    const b = s.getBoundingClientRect(), t = t0 + len * ((e.clientX - b.left) / b.width * W - L) / (W - L)
    const p = pts.reduce((m, q) => Math.abs(q[0] - t) < Math.abs(m[0] - t) ? q : m), px = x(p[0])
    cur.setAttribute('d', `M${px} ${T}V${base}`); cur.setAttribute('visibility', 'visible')
    if (p[1] >= 0) { cd.setAttribute('cx', px); cd.setAttribute('cy', y(p[1])); cd.setAttribute('visibility', 'visible') } else cd.setAttribute('visibility', 'hidden')
    tip.hidden = false
    tip.replaceChildren(h('b', {}, p[1] >= 0 ? ms(p[1]) : 'No answer'), range === '2h' || p[1] < 0 ? '' : ` avg, ${ms(p[2])} max`, p[3] > 0 && p[1] >= 0 ? h('div', {}, pct(p[3] * 100) + ' of checks missed') : '', h('div', {}, range === '2h' ? clock(p[0], true) : when(p[0])))
    const f = (px / W) * b.width, w = tip.offsetWidth
    tip.style.left = Math.max(0, Math.min(b.width - w, f + (f > b.width / 2 ? -w - 10 : 10))) + 'px'
  })
  return h('div', {}, wrap, h('div', { class: 'legend' }, h('span', {}, h('i'), 'ms'), missed ? h('span', {}, h('i', { class: 'g' }), 'no answer') : ''))
}

// ---------- Forms ----------

const quiet = { keepPanel: true }
function field(label, input, help) { return h('label', { class: 'f' }, h('span', {}, label), input, help && h('span', { class: 'help' }, help)) }
const top = (t, sub) => h('div', { class: 'head' }, h('div', {}, h('h2', {}, t), sub && h('p', { class: 'dim' }, sub)), h('span', { class: 'x' }, ib('x', 'Close', () => pickSel('', []))))
const enter = e => { if (e.key === 'Enter') e.target.blur() }

const okAddr = v => v === '' || /^[^\s/\\"'<>|&;]+$/.test(v)
const okNum = (v, lo, hi) => v === '' || (/^\d+$/.test(v) && +v >= lo && +v <= hi)

function form(d) {
  const set = (k, v) => change(() => { d[k] = v }, quiet)
  // say: the message when the value cannot be used; null when it is fine
  const text = (name, value, put, o = {}) => {
    const msg = h('span', { class: 'help', role: 'alert', style: 'color:var(--down)', hidden: true })
    const i = h('input', { type: 'text', name, value, dir: o.dir, placeholder: o.ph, spellcheck: 'false', autocomplete: 'off', onkeydown: enter, onchange: () => {
      const v = i.value.trim(), bad = o.check?.(v)
      i.classList.toggle('bad', !!bad); msg.hidden = !bad; msg.textContent = bad || ''
      if (!bad) put(v)
    } })
    return [i, msg]
  }
  const S2 = S.cfg.settings
  const dupe = v => { const o = v && S.cfg.devices.find(x => x !== d && x.addr === v); if (o) toast(`${title(o)} has the same address.`) }
  const links = S.cfg.links.filter(l => l.a === d.id || l.b === d.id)
  const rest = S.cfg.devices.filter(o => o !== d && !links.some(l => l.a === o.id || l.b === o.id)).sort((a, b) => title(a).localeCompare(title(b), 'en', { numeric: true }))
  const others = S.cfg.maps.filter(m => m.id !== S.map)
  return [h('div', { class: 'sec' },
    top('Edit device'), h('div', { id: 'p-state' }, stateLine(d)),
    field('Name', text('name', d.name, v => set('name', v), { dir: 'auto' })),
    field('IP address or host name', text('addr', d.addr, v => { dupe(v); set('addr', v) }, { ph: '10.20.30.1', check: v => okAddr(v) ? '' : 'Use only an IP or a host name, like 10.20.30.1' })),
    field('Type', h('select', { name: 'type', onchange: e => set('type', e.target.value) }, KINDS.map(([k, n]) => h('option', { value: k, selected: k === d.type }, n))))),
  h('div', { class: 'sec' }, h('h3', {}, 'What to check'),
    h('label', { class: 'ck' }, h('input', { type: 'checkbox', checked: d.ping, onchange: e => set('ping', e.target.checked) }), 'Ping'),
    field('TCP ports', text('tcp', d.tcp.join(', '), v => set('tcp', [...new Set(v.split(/[\s,;]+/).filter(Boolean).map(Number))]), { ph: '443, 22', check: v => v.split(/[\s,;]+/).filter(Boolean).every(p => /^\d+$/.test(p) && +p > 0 && +p < 65536) ? '' : 'Write port numbers with commas between them, like 443, 22' }), 'For a device that blocks ping, or a service that must stay open.'),
    field('Web page', text('http', d.http, v => set('http', v), { ph: 'https://10.20.30.1', check: v => !v || /^https?:\/\/[^\s/]+/i.test(v) ? '' : 'Start it with http:// or https://' })),
    h('div', { class: 'two' },
      field('Check every (s)', text('interval', d.interval || '', v => set('interval', +v), { ph: String(S2.interval), check: v => okNum(v, 5, 3600) ? '' : 'From 5 to 3600' })),
      field('Slow above (ms)', text('slowMs', d.slowMs || '', v => set('slowMs', +v), { ph: String(S2.slowMs), check: v => okNum(v, 1, 10000) ? '' : 'From 1 to 10000' }))),
    h('div', { class: 'two' },
      field('Down after (misses)', text('fails', d.fails || '', v => set('fails', +v), { ph: String(S2.fails), check: v => okNum(v, 1, 10) ? '' : 'From 1 to 10' })),
      field('Wait for an answer (ms)', text('timeout', d.timeout || '', v => set('timeout', +v), { ph: String(S2.timeout), check: v => okNum(v, 200, 10000) ? '' : 'From 200 to 10000' }))),
    h('span', { class: 'help' }, 'Leave a box empty to use the value in Settings. Raise the misses for a link that drops a ping now and then, or the wait for a 4G or satellite link.'),
    h('label', { class: 'ck', style: 'margin-top:10px;align-items:flex-start' }, h('input', { type: 'checkbox', checked: d.strict, style: 'margin-top:2px', onchange: e => set('strict', e.target.checked) }), h('span', {}, 'Count it as down when any check fails', h('span', { class: 'help', style: 'margin-top:1px' }, 'For a server whose service matters more than its ping. Normally a failed port or web check only shows a warning.'))),
    h('label', { class: 'ck', style: 'margin-top:6px' }, h('input', { type: 'checkbox', checked: d.paused, onchange: e => set('paused', e.target.checked) }), 'Pause, and stop checking it')),
  h('div', { class: 'sec' }, h('h3', {}, 'SNMP graphs'), snmpPick(d.snmp, v => set('snmp', v), 'Ask it over SNMP with')),
  ispForm(d, field, quiet),
  datesForm(d, field, quiet),
  assetForm(d, field, quiet),
  backupForm(d, field),
  h('div', { class: 'sec' }, h('h3', {}, 'Maintenance'), maintRow(d, true)),
  h('div', { class: 'sec' }, h('h3', {}, 'Connected to'),
    h('div', { class: links.length > 7 ? 'many' : '' }, links.length ? links.map(l => { const o = dev(l.a === d.id ? l.b : l.a); return h('div', { class: 'conn' }, h('button', { class: 'lk', type: 'button', dir: 'auto', title: 'Edit this connection', onclick: () => pickSel('link', [l.id]) }, title(o)), h('span', { class: 'r' }, !l.dep ? 'same level' : l.b === d.id ? 'upstream' : 'behind it'), ib('x', 'Remove this connection', () => change(c => { c.links = c.links.filter(x => x !== l) }))) }) : h('p', { class: 'dim' }, 'Nothing yet. If its upstream device goes down, this one shows as unreachable instead of raising its own alert.')),
    rest.length ? h('select', { style: 'margin-top:8px', 'aria-label': 'Connect to an upstream device', onchange: e => e.target.value && join(e.target.value, d.id) }, h('option', { value: '' }, 'Connect to an upstream device'), rest.map(o => h('option', { value: o.id }, title(o)))) : ''),
  h('div', { class: 'sec' },
    field('Notes', h('textarea', { rows: 3, dir: 'auto', value: d.notes, onchange: e => set('notes', e.target.value) })),
    others.length ? h('div', { class: 'f' }, h('span', {}, 'Also show on'), others.map(m => h('label', { class: 'ck' }, h('input', { type: 'checkbox', checked: !!d.pos[m.id], onchange: e => change(() => { if (e.target.checked) d.pos[m.id] = [...d.pos[S.map]]; else if (Object.keys(d.pos).length > 1) delete d.pos[m.id] }, quiet) }), m.name))) : '',
    h('div', { class: 'row', style: 'margin-top:16px' }, Object.keys(d.pos).length > 1 ? btn('Take off this map', () => { change(() => { delete d.pos[S.map] }); pickSel('', []) }) : '', btn('Delete device', () => remove(), 'warnout')))]
}

export function remove() {
  const { kind, ids } = S.sel
  if (!kind) return
  const n = ids.size
  change(c => {
    if (kind === 'dev') { c.devices = c.devices.filter(d => !ids.has(d.id)); c.links = c.links.filter(l => !ids.has(l.a) && !ids.has(l.b)) }
    if (kind === 'link') c.links = c.links.filter(l => !ids.has(l.id))
    if (kind === 'zone') c.zones = c.zones.filter(z => !ids.has(z.id))
  })
  pickSel('', [])
  toast(kind === 'dev' ? many(n, 'device') + ' deleted' : kind === 'link' ? 'Connection deleted' : 'Area deleted', 'Undo', S.on.undo)
}

// Several devices at once: from Shift or Ctrl clicks, a Shift-drag box on
// the map, or ticks in the Devices list. What is for watching (check now,
// acknowledge) is there for everyone; changes are for operators and admins,
// and the layout tools only while editing the map.
function bulk() {
  const list = [...S.sel.ids].map(dev).filter(Boolean), paused = list.every(d => d.paused), edit = canEdit(), shape = edit && (S.edit || S.view === 'list')
  const t = tally(list), down = unacked(list), inM = list.filter(d => maintActive(d.maint))
  const rest = S.cfg.devices.filter(o => !S.sel.ids.has(o.id)).sort((a, b) => title(a).localeCompare(title(b), 'en', { numeric: true }))
  const line = (axis) => change(() => { const ps = list.map(d => d.pos[S.map]).filter(Boolean), v = Math.round(ps.reduce((s, p) => s + p[axis], 0) / ps.length / 10) * 10; for (const p of ps) p[axis] = v })
  const counts = Object.entries(t).filter(([, n]) => n).sort((a, b) => STATUS[a[0]][1] - STATUS[b[0]][1]).map(([s, n]) => h('span', { class: 'st' }, dot(s), `${n} ${STATUS[s][0].toLowerCase()}`))
  const onMap = S.view === 'map', maps = mapTree(onMap ? S.map : '')
  const toMap = (label, keep) => field(label, h('select', { onchange: e => { const v = e.target.value; e.target.value = ''; if (v) moveDevs(list.map(d => d.id), v, keep) } }, h('option', { value: '' }, 'Choose a map'), maps.map(([m, depth]) => h('option', { value: m.id }, '\u2003'.repeat(depth) + m.name))))
  return [h('div', { class: 'sec' }, top(many(list.length, 'device'), 'selected'),
    h('div', { class: 'counts' }, counts),
    h('div', { class: 'row', style: 'margin-top:12px' },
      btn('Check now', () => checkNow(list), '', 'clock'),
      down.length && canAck() ? btn(down.length > 1 ? `Acknowledge ${down.length}` : 'Acknowledge', () => ack(down.map(d => d.id)), '', 'check') : '',
      btn('Copy', () => copy(list.map(d => d.id)), '', 'paste'),
      edit && S.edit && onMap ? btn('Duplicate', () => duplicate(list.map(d => d.id))) : ''),
    edit ? h('div', { class: 'row', style: 'margin-top:8px' },
      inM.length ? btn(`End maintenance${inM.length < list.length ? ` for ${inM.length}` : ''}`, () => maint(inM, null)) : '',
      h('select', { 'aria-label': 'Start maintenance for them', onchange: e => { const v = e.target.value; e.target.value = ''; if (v !== '') maint(list, +v) } }, h('option', { value: '' }, 'Start maintenance'), MAINT_FOR.map(([sec, txt]) => h('option', { value: sec }, sec ? 'For ' + txt : txt))),
      btn(paused ? 'Resume checks' : 'Pause checks', () => pause(list, !paused))) : '',
    S.view === 'list' && !S.edit ? h('p', { class: 'dim small', style: 'margin-top:10px' }, 'Shift-click picks a run of rows, Ctrl-click one more. Right-click for the same actions.') : ''),
  shape ? h('div', { class: 'sec' }, h('h3', {}, 'Change them'),
    S.edit && onMap ? h('div', { class: 'row' }, btn('Line up in a row', () => line(1)), btn('Line up in a column', () => line(0))) : '',
    field('Connect all to an upstream device', h('select', { onchange: e => { const a = e.target.value; if (a) change(c => { for (const d of list) if (!c.links.some(l => (l.a === a && l.b === d.id) || (l.b === a && l.a === d.id))) c.links.push({ id: uid(), a, b: d.id, dep: !loops(a, d.id), label: '' }) }) } }, h('option', { value: '' }, 'Choose a device'), rest.map(o => h('option', { value: o.id }, title(o))))),
    field('Change type to', h('select', { onchange: e => { const t = e.target.value; if (t) change(() => list.forEach(d => { d.type = t })) } }, h('option', { value: '' }, 'Keep as they are'), KINDS.map(([k, n]) => h('option', { value: k }, n)))),
    S.snmp?.profiles?.length ? field('Ask them over SNMP with', h('select', { onchange: e => { const v = e.target.value; if (v !== '-') { change(() => list.forEach(d => { d.snmp = v })); toast(v ? `${many(list.length, 'device')} now asked with ${profName(v)}` : 'SNMP turned off for them') } } },
      h('option', { value: '-' }, 'Keep as they are'), h('option', { value: '' }, 'No SNMP'), S.snmp.profiles.map(p => h('option', { value: p.id }, p.name))), 'For example, every branch FortiGate with the same community.') : '',
    maps.length ? toMap(onMap ? 'Move them to another map' : 'Move them to one map', false) : '',
    maps.length ? toMap('Also show them on', true) : '',
    h('div', { style: 'margin-top:18px' }, btn(`Delete ${many(list.length, 'device')}`, () => remove(), 'warnout'))) : '',
  h('div', { class: 'sec' }, h('h3', {}, 'Selected'), h('div', { class: list.length > 7 ? 'many' : '' }, list.slice(0, 200).map(d => h('div', { class: 'conn' }, dot(stat(d)), h('button', { class: 'lk', type: 'button', dir: 'auto', title: 'Show only this one', onclick: () => go(d.id) }, title(d)), h('span', { class: 'r' }, d.addr || kindName(d.type)), ib('x', 'Leave it out', () => pickSel('dev', [d.id], true))))), list.length > 200 ? h('p', { class: 'dim' }, `and ${list.length - 200} more`) : '')]
}

function linkForm(l) {
  const a = dev(l.a), b = dev(l.b)
  const pick = (label, help, on, fn) => h('label', { class: 'ck', style: 'align-items:flex-start;padding:5px 0' }, h('input', { type: 'radio', name: 'dep', checked: on, style: 'margin-top:2px', onchange: () => change(fn, quiet) }), h('span', {}, label, h('span', { class: 'help', style: 'margin-top:1px' }, help)))
  const turn = (x, y) => () => { l.dep = false; if (loops(x.id, y.id)) return toast('That would make the devices depend on each other in a circle.'); if (l.a !== x.id) [l.portA, l.portB] = [l.portB || '', l.portA || '']; l.a = x.id; l.b = y.id; l.dep = true }
  return [h('div', { class: 'sec' }, top('Connection', `${title(a)} and ${title(b)}`),
    h('div', { class: 'f' }, h('span', {}, 'Which one is upstream?'),
      pick(title(a), `${title(b)} is reached through it`, l.dep, turn(a, b)),
      pick(title(b), `${title(a)} is reached through it`, false, turn(b, a)),
      pick('Neither', 'An HA pair or a link between equals', !l.dep, () => { l.dep = false })),
    field('Label', h('input', { type: 'text', value: l.label, placeholder: 'WAN1, VLAN 20, 1 Gbps', dir: 'auto', onkeydown: enter, onchange: e => change(() => { l.label = e.target.value.trim() }, quiet) })),
    h('div', { class: 'two' },
      field(`Port on ${title(a)}`, h('input', { type: 'text', value: l.portA || '', placeholder: 'port1', spellcheck: 'false', onkeydown: enter, onchange: e => change(() => { l.portA = e.target.value.trim() }, quiet) })),
      field(`Port on ${title(b)}`, h('input', { type: 'text', value: l.portB || '', placeholder: 'Gi1/0/48', spellcheck: 'false', onkeydown: enter, onchange: e => change(() => { l.portB = e.target.value.trim() }, quiet) }))),
    h('span', { class: 'help' }, a.snmp || b.snmp ? 'With the port name as SNMP gives it, the cable shows its traffic. Draw the map for me fills these in.' : 'Give one of the two devices an SNMP profile, and the cable can show its traffic on the port you name here.'),
    h('div', { style: 'margin-top:18px' }, btn('Delete connection', () => remove(), 'warnout')))]
}

function zoneForm(z) {
  return [h('div', { class: 'sec' }, top('Area', 'Drag it to move everything inside'),
    field('Name', h('input', { type: 'text', name: 'label', value: z.label, dir: 'auto', onkeydown: enter, onchange: e => change(() => { z.label = e.target.value.trim() }, quiet) })),
    h('div', { style: 'margin-top:18px' }, btn('Delete area', () => remove(), 'warnout'), h('span', { class: 'help' }, 'The devices inside stay on the map.'))),
  h('div', { class: 'sec' }, h('h3', {}, 'A map of its own'),
    h('p', { class: 'dim small' }, 'Move this area and everything in it to a new map inside this one. Here it becomes one box with the state of everything inside, and the area keeps grouping its alerts.'),
    h('div', { class: 'row', style: 'margin-top:10px' }, btn('Make it its own map', () => splitAreas([z]), '', 'plus')))]
}

// areaToMap moves an area (a zone) and everything inside it to a new map
// inside the area's map: its devices, smaller areas and map boxes, at the
// same places relative to the area. Devices outside that are connected to
// one inside also show on the new map, above it, so the uplinks stay in
// view. The area moves too, so it still groups its alerts.
export function areaToMap(c, z) {
  const id = uid(), from = z.map
  const inside = p => !!p && p[0] >= z.x && p[0] <= z.x + z.w && p[1] >= z.y && p[1] <= z.y + z.h
  const shift = p => [Math.round(p[0] - z.x), Math.round(p[1] - z.y)]
  const moved = new Set()
  for (const d of c.devices) if (inside(d.pos[from])) { d.pos[id] = shift(d.pos[from]); delete d.pos[from]; moved.add(d.id) }
  for (const y of c.zones) if (y !== z && y.map === from && y.x >= z.x && y.y >= z.y && y.x + y.w <= z.x + z.w && y.y + y.h <= z.y + z.h) { y.map = id; y.x -= z.x; y.y -= z.y }
  for (const m of c.maps) if (m.parent === from && inside(m.at)) { m.parent = id; m.at = shift(m.at) }
  const outside = []
  for (const l of c.links) {
    const a = moved.has(l.a), b = moved.has(l.b)
    if (a !== b) { const o = a ? l.b : l.a; if (!outside.includes(o)) outside.push(o) }
  }
  outside.forEach((o, i) => { const d = c.devices.find(x => x.id === o); if (d && !d.pos[id]) d.pos[id] = [Math.round(z.w / 2 + (i - (outside.length - 1) / 2) * 130), -120] })
  c.maps.push({ id, name: (z.label || 'Area').slice(0, 60), parent: from, at: [Math.round(z.x + z.w / 2), Math.round(z.y + z.h / 2)] })
  z.map = id; z.x = 0; z.y = 0
  return { id, devices: moved.size, outside: outside.length }
}

// splitAreas makes each of these areas its own map, in one step to undo.
export function splitAreas(zones) {
  if (mapPath(S.map).length >= 6) return toast('Maps go at most six deep, so this map can\'t hold another one.')
  if (S.cfg.maps.length + zones.length > 400) return toast('Fanar keeps at most 400 maps.')
  let n = 0, devs = 0
  change(c => { for (const z of zones) { const r = areaToMap(c, z); n++; devs += r.devices } })
  draw()
  toast(n === 1 ? `${zones[0].label || 'The area'} is now its own map with ${many(devs, 'device')}. Click its box to open it.` : `${many(n, 'area')} are now maps of their own. Click a box to open one.`, 'Undo', S.on.undo)
}

function mapForm() {
  const m = S.cfg.maps.find(m => m.id === S.map), n = mapDevs().length
  const key = (k, t) => h('div', { class: 'conn' }, t, h('span', { class: 'r' }, k.split(' ').map(x => h('kbd', { style: 'margin-left:4px' }, x))))
  return [h('div', { class: 'sec' }, h('h2', {}, 'Edit map'), h('p', { class: 'dim', style: 'margin-top:3px' }, 'Changes save by themselves.'),
    field('Map name', h('input', { type: 'text', value: m.name, dir: 'auto', onkeydown: enter, onchange: e => change(() => { m.name = e.target.value.trim() || m.name }, quiet) })),
    h('div', { style: 'display:grid;gap:7px;margin-top:16px' }, btn('Add a device', () => S.on.add(), '', 'plus'), btn('Paste a list of devices', () => S.on.paste(), '', 'paste'), btn('Scan a subnet', () => S.on.scan(), '', 'scan'), btn('Draw the map for me', discover, '', 'auto'), btn('Tidy up the layout', tidy, '', 'tidy'))),
  h('div', { class: 'sec' }, h('h3', {}, 'Good to know'), h('div', {},
    key('Right-click', 'Actions for what is under it'), key('Drag +', 'Connect two devices'), key('Shift Drag', 'Select several'), key('Ctrl Click', 'Add one to the selection'), key('Drag', 'Onto a map box or tab: move there'),
    key('Ctrl C', 'Copy'), key('Ctrl V', 'Paste'), key('Ctrl D', 'Duplicate'), key('Arrows', 'Nudge; Shift for more'), key('Del', 'Delete'), key('Ctrl Z', 'Undo'), key('Ctrl Y', 'Redo'), key('F', 'Show the whole map'), key('E', 'Finish editing')),
    h('p', { class: 'help' }, 'Drop a map file, a CSV list or a PNG or JPEG anywhere on the window to load it, add the devices, or put the picture under this map.')),
  mapPlace(m), areasForm(m), backdropForm(m),
  S.cfg.maps.length > 1 ? h('div', { class: 'sec' }, btn('Delete this map', () => {
    const kids = kidsOf(m.id).length
    change(c => { for (const d of c.devices) delete d.pos[m.id]; c.devices = c.devices.filter(d => Object.keys(d.pos).length); const ids = new Set(c.devices.map(d => d.id)); c.links = c.links.filter(l => ids.has(l.a) && ids.has(l.b)); c.zones = c.zones.filter(z => z.map !== m.id)
      for (const k of c.maps) if (k.parent === m.id) { k.parent = m.parent || ''; k.at = m.parent ? m.at || [0, 0] : undefined } // the maps inside move up one level
      c.maps = c.maps.filter(x => x.id !== m.id); S.map = m.parent && c.maps.some(x => x.id === m.parent) ? m.parent : c.maps.find(x => !x.parent)?.id || c.maps[0].id })
    if (m.bg) api('POST', 'backdrop', { map: m.id, remove: true }).catch(() => {})
    toast(`${m.name} deleted${kids ? `. The ${many(kids, 'map')} inside moved up` : ''}`, 'Undo', S.on.undo)
  }, 'warnout'), h('span', { class: 'help' }, n ? `${many(n, 'device')} on it. The ones shown on other maps stay there.` : 'It is empty.')) : '']
}

// The areas drawn on this map that no other area holds, each of which can
// become a map of its own.
function areasForm(m) {
  const zs = S.cfg.zones.filter(z => z.map === m.id)
  const outer = zs.filter(z => !zs.some(o => o !== z && o.x <= z.x && o.y <= z.y && o.x + o.w >= z.x + z.w && o.y + o.h >= z.y + z.h))
  if (!outer.length) return ''
  return h('div', { class: 'sec' }, h('h3', {}, 'A map for each area'),
    h('p', { class: 'dim small' }, `This map has ${many(outer.length, 'area')}: ${outer.map(z => z.label || 'no name').join(', ')}. Each can become its own map inside this one, with its devices, shown here as one box. Ctrl Z puts them back.`),
    h('div', { class: 'row', style: 'margin-top:10px' }, btn(outer.length === 1 ? 'Make it its own map' : `Make ${outer.length} maps`, () => splitAreas(outer), '', 'plus')))
}

// Where a map sits: inside another map, drawn there as one box that opens it.
// Egypt > Cairo > Branch 7 > Rack.
function mapPlace(m) {
  const mine = new Set(within(m.id)) // a map can't go inside itself or its own maps
  const opts = S.cfg.maps.filter(x => !mine.has(x.id))
  const sel = h('select', { onchange: e => {
    const p = e.target.value
    change(() => { m.parent = p; m.at = p ? freeSpot(p) : undefined }, quiet)
    toast(p ? `${m.name} is now inside ${mapOf(p).name}` : `${m.name} is now a top map`)
    S.on.cfg({ keepPanel: true })
  } }, h('option', { value: '' }, 'Nothing: a top map'), opts.map(x => h('option', { value: x.id, selected: x.id === m.parent }, x.name)))
  const kids = kidsOf(m.id)
  return h('div', { class: 'sec' }, h('h3', {}, 'Maps inside maps'),
    h('p', { class: 'dim small' }, 'Put a region inside the country, a branch inside the region, a rack inside the branch. A map inside this one shows here as one box with the state of everything in it, and opens when you click it.'),
    field('This map is inside', sel),
    h('div', { class: 'row', style: 'margin-top:10px' }, btn('Add a map inside this one', () => {
      const k = { id: uid(), name: `New map ${S.cfg.maps.length + 1}`, parent: m.id, at: freeSpot(m.id) }
      change(c => c.maps.push(k)); draw(); toast(`${k.name} added. Click its box to open it and rename it.`)
    }, '', 'plus')),
    kids.length ? h('p', { class: 'help' }, `Inside: ${kids.map(k => k.name).join(', ')}. Drag their boxes to place them.`) : '')
}

// A place for a new map box: the middle of the view if it is free, or beside
// the other boxes.
function freeSpot(id) {
  const busy = kidsOf(id).filter(k => k.at).map(k => k.at)
  let [x, y] = id === S.map ? centre() : [0, 0]
  x = Math.round(x / 10) * 10; y = Math.round(y / 10) * 10
  while (busy.some(([a, b]) => Math.abs(a - x) < 210 && Math.abs(b - y) < 90)) x += 220
  return [x, y]
}

// A picture under the map: a country outline, a floor plan, a rack photo.
// Puts a PNG or JPEG under map m: picked in Edit map, or dropped on the
// window. Fanar decodes and draws it again, so only the picture is kept.
export async function setBackdrop(m, f) {
  if (!f) return
  if (!/^image\/(png|jpeg)$/.test(f.type) && !/\.(png|jpe?g)$/i.test(f.name)) return toast('Use a PNG or JPEG picture.')
  if (f.size > 6 << 20) return toast('The picture can be up to 6 MB.')
  const data = await new Promise((ok, no) => { const r = new FileReader(); r.onload = () => ok(r.result); r.onerror = no; r.readAsDataURL(f) })
  toast('Uploading the picture…')
  try {
    const v = await api('POST', 'backdrop', { map: m.id, data })
    const k = 1600 / Math.max(v.w, v.h) // the long side 1600 wide, about two screens
    change(() => { m.bg = { ext: v.ext, w: Math.round(v.w * k), h: Math.round(v.h * k), x: m.bg?.x || 0, y: m.bg?.y || 0, fade: m.bg?.fade ?? 30, v: v.v } }, quiet)
    toast('Picture added under the map', 'Undo', S.on.undo); draw()
  } catch (e) { toast(e.message) }
}

function backdropForm(m) {
  const file = h('input', { type: 'file', accept: 'image/png,image/jpeg', hidden: true, onchange: () => { const f = file.files[0]; file.value = ''; setBackdrop(m, f) } })
  const b = m.bg
  const num = (label, key, lo, hi, help) => field(label, h('input', { type: 'number', min: lo, max: hi, value: key === 'size' ? Math.round(b.w) : b[key], onchange: e => {
    const v = +e.target.value
    if (!(v >= lo && v <= hi)) { toast(`Use a number from ${lo} to ${hi}.`); return }
    change(() => { if (key === 'size') { const r = b.h / b.w; b.w = v; b.h = Math.round(v * r) } else b[key] = v }, quiet); draw()
  } }), help)
  return h('div', { class: 'sec' }, h('h3', {}, 'Picture under the map'),
    b ? [h('div', { class: 'two' }, num('Width on the map', 'size', 20, 20000, 'The height follows.'), num('Lighter by (%)', 'fade', 0, 90)),
      h('div', { class: 'two' }, num('Left edge', 'x', -20000, 20000), num('Top edge', 'y', -20000, 20000))]
      : h('p', { class: 'dim small' }, 'A PNG or JPEG of up to 6 MB, such as a map of the country or a floor plan. Fanar keeps only the picture itself, drawn again, without any data hidden in the file.'),
    h('div', { class: 'row', style: 'margin-top:10px' }, btn(b ? 'Change the picture' : 'Add a picture', () => file.click()), file,
      b ? btn('Remove the picture', () => { change(() => { delete m.bg }, quiet); api('POST', 'backdrop', { map: m.id, remove: true }).catch(() => {}); draw() }, 'warnout') : ''))
}
