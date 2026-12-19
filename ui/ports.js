// Switch ports: a front-panel view of a device's ports from SNMP, and a full
// table of every port with traffic, errors and changes.
import { h, btn, dot, dialog, $, many, when, span, now, title } from './util.js'
import { bps } from './snmp.js'

const speedText = s => !s ? '' : s >= 1e9 ? s / 1e9 + ' Gb/s' : s >= 1e6 ? s / 1e6 + ' Mb/s' : bps(s)
const natural = (a, b) => String(a).localeCompare(String(b), 'en', { numeric: true })

// Ports that only exist in software, hidden from the front panel unless asked.
const VIRTUAL = /^(vlan|vl\d|lo\d|loopback|null|tunnel|tu\d|port-channel|po\d|bvi|nve|ssl\.|npu|mesh|fortilink|stack|cpu|sup-|ha$|ha\d|vsys|any$)/i
export const isVirtual = f => VIRTUAL.test(f.name) || f.name.includes('.')

// The short label on a port: the number at its end, or the start of its name.
export function short(name) {
  const m = name.match(/(\d+)$/)
  if (!m) return name.slice(0, 4)
  const pre = name.slice(0, m.index).replace(/[\/\-_.]+$/, '')
  if (/^(wan|internal|dmz|lan|mgmt|x|sfp)/i.test(pre) && !/\//.test(name)) return pre[0].toUpperCase() + m[1]
  return m[1]
}

// What a port's colour means.
export function portState(f) {
  if (f.off) return ['off', 'Turned off']
  if (!f.up) return ['down', 'Down']
  if (f.err > 0) return ['err', 'Up, with errors']
  if (f.flaps >= 3) return ['flap', 'Up, but it went down and up today']
  return ['up', 'Up']
}

function tip(f) {
  const [, st] = portState(f), use = f.speed && f.in >= 0 ? Math.round(100 * Math.max(f.in, f.out) / f.speed) : -1
  return [f.name + (f.alias ? ` (${f.alias})` : ''), st + (f.speed ? `, ${speedText(f.speed)}` : ''),
    f.up && f.in >= 0 ? `In ${bps(f.in)}, out ${bps(f.out)}${use >= 0 ? `, ${use}% used` : ''}` : '',
    f.err > 0 ? `${f.err} errors a minute` : '', f.disc > 0 ? `${f.disc} dropped packets a minute` : '',
    f.flaps ? `Went up or down ${many(f.flaps, 'time')} in 24 hours` : '', f.changed ? `Last change ${when(f.changed)}` : ''].filter(Boolean).join('\n')
}

// faceplate draws the ports like the front of a switch, two rows, odd ports
// on top. sel is the chosen port's name; pick(name) chooses one.
export function faceplate(ifs, sel, pick, showVirtual) {
  const list = ifs.filter(f => showVirtual || !isVirtual(f)).sort((a, b) => natural(a.name, b.name))
  if (!list.length) return ''
  const rows = list.length >= 10 ? 2 : 1, cols = Math.ceil(list.length / rows)
  const order = rows === 1 ? list : [...list.filter((_, i) => i % 2 === 0), ...list.filter((_, i) => i % 2 === 1)]
  return h('div', { class: 'face', style: `--cols:${cols}`, role: 'group', 'aria-label': 'Ports' }, order.map(f => {
    const [st] = portState(f)
    return h('button', { type: 'button', class: 'port p-' + st + (sel === f.name ? ' sel' : ''), title: tip(f), 'aria-label': `${f.name}: ${portState(f)[1]}`, onclick: () => pick(f.name) },
      h('span', { class: 'jack' }), h('span', { class: 'pn' }, short(f.name)))
  }))
}

// A line under the faceplate: the counts, and the chosen port's details.
export function portSummary(ifs, sel) {
  const real = ifs.filter(f => !isVirtual(f)), up = real.filter(f => f.up).length, off = real.filter(f => f.off).length, err = real.filter(f => f.err > 0).length
  const f = ifs.find(x => x.name === sel)
  return h('div', {},
    h('p', { class: 'dim small', style: 'margin-top:6px' }, `${up} up, ${real.length - up - off} down`, off ? `, ${off} turned off` : '', err ? h('span', { style: 'color:var(--warn);font-weight:600' }, `, ${many(err, 'port')} with errors`) : ''),
    f ? h('div', { class: 'portinfo' }, h('b', { dir: 'auto' }, f.name), f.alias ? h('span', { class: 'dim', dir: 'auto' }, ' ' + f.alias) : '', h('div', { class: 'dim small', style: 'white-space:pre-line' }, tip(f).split('\n').slice(1).join('\n'))) : '')
}

// portsDialog lists every port of one device in a table that sorts.
export function portsDialog(d, ifs) {
  let key = 'name', dir = 1
  const cols = [
    ['state', 'Status', f => ['err', 'flap', 'up', 'down', 'off'].indexOf(portState(f)[0]), f => h('span', { class: 'st' }, dot(f.off ? 'paused' : f.up ? (f.err > 0 || f.flaps >= 3 ? 'warn' : 'up') : 'down'), portState(f)[1])],
    ['name', 'Port', f => f.name, f => h('b', { dir: 'auto', style: 'font-weight:600' }, f.name)],
    ['alias', 'Description', f => f.alias || '', f => h('span', { dir: 'auto' }, f.alias || '')],
    ['speed', 'Speed', f => f.speed || 0, f => speedText(f.speed), 'n'],
    ['in', 'In', f => f.up ? f.in : -1, f => f.up ? bps(f.in) : '', 'n'],
    ['out', 'Out', f => f.up ? f.out : -1, f => f.up ? bps(f.out) : '', 'n'],
    ['use', 'Used', f => f.speed && f.in >= 0 ? Math.max(f.in, f.out) / f.speed : -1, f => f.speed && f.in >= 0 && f.up ? Math.round(100 * Math.max(f.in, f.out) / f.speed) + '%' : '', 'n'],
    ['err', 'Errors/min', f => f.err, f => f.err < 0 ? '' : h('span', { style: f.err > 0 ? 'color:var(--warn);font-weight:600' : '' }, f.err), 'n'],
    ['disc', 'Drops/min', f => f.disc, f => f.disc < 0 ? '' : f.disc, 'n'],
    ['flaps', 'Up/down, 24 h', f => f.flaps || 0, f => f.flaps || '', 'n'],
    ['changed', 'Last change', f => f.changed || 0, f => f.changed ? span(now() - f.changed) + ' ago' : '', 'n'],
  ]
  const body = h('div', { class: 'scroll wide' })
  const draw = () => {
    const c = cols.find(c => c[0] === key)
    const rows = [...ifs].sort((a, b) => { const x = c[2](a), y = c[2](b); return (typeof x === 'number' ? x - y : natural(x, y)) * dir || natural(a.name, b.name) })
    body.replaceChildren(h('table', {}, h('thead', {}, h('tr', {}, cols.map(([k, t, , , n]) => h('th', { class: n, 'aria-sort': key === k ? (dir > 0 ? 'ascending' : 'descending') : null }, h('button', { type: 'button', onclick: () => { dir = key === k ? -dir : n ? -1 : 1; key = k; draw() } }, t, key === k ? (dir > 0 ? ' ↑' : ' ↓') : ''))))),
      h('tbody', {}, rows.map(f => h('tr', {}, cols.map(c => h('td', { class: c[4] }, c[3](f))))))))
  }
  draw()
  dialog(`Ports of ${title(d)}`, [h('p', { class: 'dim', style: 'margin-bottom:10px' }, 'Errors and drops are counted per minute between the last two polls. Up/down counts the changes Fanar saw in the last 24 hours.'), body], [btn('Close', () => $('#dlg').close(), 'main')], 980)
}
