// The Now page: only what is down, warning or going down and up, the longest
// first, with what you do about it on each line. It is the page to open when
// something breaks, and the one a phone opens on.
// Every button here calls what the panel and the right-click menus call, so
// the server checks the role and writes the audit log the same way.
import { S, h, btn, dot, stat, title, kindName, many, span, now, clock, STATUS, mapPath, maintActive, MAINT_FOR, untilText, monitored, pickSel } from './util.js'
import { explain, goTo, headline, endMapMaint } from './panel.js'
import { ackRow, ackAll } from './alerts.js'
import { canEdit, checkNow, maint } from './acts.js'
import { noteRow } from './incidents.js'
import { longest } from './pick.js'

const since = d => S.live.get(d.id)?.since || 0
const flapping = d => !!S.live.get(d.id)?.flap

// What the page lists: down, warning or flapping, paused devices left out.
export const problems = () => longest(S.cfg.devices.filter(d => !d.paused && (['down', 'warn'].includes(stat(d)) || flapping(d))), since)
const quiet = () => S.cfg.devices.filter(d => maintActive(d.maint))
const quietMaps = () => S.cfg.maps.filter(m => maintActive(m.maint))

// Where a device is: the maps it is on, as Top › Inside.
const where = d => Object.keys(d.pos).map(id => mapPath(id).map(m => m.name).join(' › ')).filter(Boolean)

export function nowView(el, render) {
  const list = problems(), t = { down: 0, warn: 0, unreach: 0, flap: 0 }
  for (const d of S.cfg.devices) { const s = stat(d); if (s in t) t[s]++; if (!d.paused && flapping(d)) t.flap++ }
  const qd = quiet(), qm = quietMaps(), keep = el.scrollTop
  const tile = (n, label, s, go) => h(go ? 'button' : 'div', { type: go ? 'button' : null, class: `tile nt s-${s}${n ? '' : ' zero'}`, onclick: go, title: go ? `List them in Devices` : null }, h('b', {}, n), h('span', { class: 'dim' }, label))
  const list2 = s => () => { S.filter = s; S.on.view('list') }
  const all = list.filter(d => monitored(d))
  el.replaceChildren(h('div', { class: 'nowpage' },
    h('div', { class: 'tb' }, h('h2', {}, list.length ? headline() : 'Nothing is down or warning'), h('span', { class: 'sp' }), ackAll(list), all.length > 1 ? btn(`Check all ${all.length} now`, () => checkNow(all), '', 'clock') : ''),
    h('div', { class: 'tiles five' }, tile(t.down, 'down', 'down', t.down ? list2('down') : null), tile(t.warn, t.warn === 1 ? 'warning' : 'warnings', 'warn', t.warn ? list2('warn') : null), tile(t.unreach, 'unreachable', 'unreach', t.unreach ? list2('unreach') : null), tile(t.flap, 'going down and up', 'flap'), tile(qd.length + qm.length, 'in maintenance', 'maint')),
    list.length ? h('div', { class: 'nlist', role: 'list' }, list.map(d => row(d, render))) : calm(),
    t.unreach ? h('p', { class: 'dim nmore' }, `${many(t.unreach, 'more device')} cannot be reached because something upstream of them is down. They get no alerts of their own. `, h('button', { class: 'lk', type: 'button', onclick: list2('unreach') }, 'List them')) : '',
    qd.length || qm.length ? h('div', { class: 'nquiet' }, h('h3', {}, 'In maintenance'), h('p', { class: 'dim' }, 'Checked, but no alerts, and the time does not count as downtime.'),
      qm.map(m => h('div', { class: 'qrow' }, h('span', {}, h('b', { dir: 'auto' }, m.name), h('span', { class: 'dim' }, ` · whole map, ${untilText(m.maint.until)}`)), canEdit() ? btn('End', () => endMapMaint(m.id)) : '')),
      qd.map(d => h('div', { class: 'qrow' }, h('span', {}, dot(stat(d)), ' ', h('button', { class: 'lk', type: 'button', dir: 'auto', onclick: () => show(d) }, title(d)), h('span', { class: 'dim' }, ` · ${untilText(d.maint.until)}`)), canEdit() ? btn('End', () => maint([d], null)) : ''))) : ''))
  el.scrollTop = keep
}

function calm() {
  const n = S.cfg.devices.filter(d => monitored(d) && !d.paused).length
  return h('div', { class: 'none calm' }, h('b', {}, headline() + '.'), h('span', { class: 'dim' }, n ? `${many(n, 'device')} checked. When something goes down it shows here first, the longest first.` : 'Add a device with an address to start checking it.'))
}

// Show a device: on its map when it is on one, else in the panel.
function show(d) { if (Object.keys(d.pos).length) { S.on.view('map'); goTo(d.id) } else pickSel('dev', [d.id]) }

function row(d, render) {
  const s = stat(d), l = S.live.get(d.id) || {}, at = l.since, path = where(d)
  const own = maintActive(d.maint)
  const how = h('select', { 'aria-label': `Maintenance for ${title(d)}`, onchange: e => { const v = e.target.value; e.target.value = ''; if (v !== '') maint([d], +v) } },
    h('option', { value: '' }, 'Maintenance'), MAINT_FOR.map(([sec, txt]) => h('option', { value: sec }, sec ? 'For ' + txt : txt)))
  return h('div', { class: `nrow s-${s}${l.flap ? ' flap' : ''}`, role: 'listitem', 'data-id': d.id },
    h('div', { class: 'nfor' }, h('b', {}, at ? span(now() - at) : ''), h('span', { class: 'dim' }, at ? `since ${clock(at)}` : ''), h('span', { class: 'nst' }, l.flap ? 'Down and up' : STATUS[s][0])),
    h('div', { class: 'nwhat' },
      h('div', { class: 'ct' }, dot(s), h('button', { class: 'lk nname', type: 'button', dir: 'auto', title: 'Show it', onclick: () => show(d) }, title(d))),
      h('p', { class: 'dim' }, [d.addr, kindName(d.type), ...path].filter(Boolean).join(' · ')),
      h('p', {}, explain(d)), ackRow(d), noteRow(d, render)),
    h('div', { class: 'nact' },
      monitored(d) ? btn('Check now', () => checkNow([d]), '', 'clock') : '',
      Object.keys(d.pos).length ? btn('Show on map', () => show(d), '', 'map') : '',
      canEdit() ? own ? btn('End maintenance', () => maint([d], null)) : how : ''))
}
