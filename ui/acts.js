// What you can do to devices, cables, areas and maps, shared by the
// right-click menus, the panel for several devices and the keyboard.
// Every change goes through change() in util.js, so Ctrl Z undoes it and the
// server checks the role and writes the audit log as for any other edit.
import { S, dev, title, many, change, pickSel, toast, api, monitored, maintActive, startMaint, MAINT_FOR, mapOf, mapDevs, devsWithin, uid, doUndo, doRedo, canUndo, canRedo, KINDS, loops, kidsOf } from './util.js'
import { clipOf, paste, moveTo, asText } from './pick.js'
import { ack, canAck } from './alerts.js'
import { tidy, fit, setTool, centre } from './map.js'
import { remove, splitAreas, endMapMaint, goTo } from './panel.js'

// A viewer only looks and asks for a check now. Hiding the buttons is only
// for comfort: the server refuses a viewer's change anyway.
export const canEdit = () => !(S.mode === 'server' && S.me?.role === 'viewer')
const devs = ids => [...ids].map(dev).filter(Boolean)
const inside = z => S.cfg.devices.filter(d => { const p = d.pos[z.map]; return p && p[0] >= z.x && p[0] <= z.x + z.w && p[1] >= z.y && p[1] <= z.y + z.h })
// Only http and https pages open, so a typed javascript: address never runs.
export const webOf = d => { const u = d.http || (d.addr ? 'https://' + d.addr : ''); return /^https?:\/\/[^\s]+$/i.test(u) ? u : '' }

// ---------- Watching ----------

export function checkNow(list) {
  const ids = list.filter(d => monitored(d) && !d.paused).map(d => d.id)
  if (!ids.length) return toast(list.length === 1 ? 'It has nothing to check: give it an address first.' : 'None of them has anything to check.')
  api('POST', 'check', { ids }).then(() => toast(ids.length === 1 ? 'Checking ' + title(dev(ids[0])) : `Checking ${many(ids.length, 'device')}`)).catch(e => toast(e.message))
}

// Starts maintenance for secs seconds (0 until someone ends it), or ends it
// when secs is null.
export function maint(list, secs) {
  if (!list.length) return
  change(() => { for (const d of list) d.maint = secs == null ? { on: false, until: 0 } : startMaint(secs) })
  const who = list.length === 1 ? title(list[0]) : many(list.length, 'device')
  toast(secs == null ? `Maintenance ended for ${who}` : `${who}: maintenance started. Checked, but no alerts.`, 'Undo', doUndo)
}

export function pause(list, on) {
  change(() => { for (const d of list) d.paused = on })
  toast(`${list.length === 1 ? title(list[0]) : many(list.length, 'device')} ${on ? 'paused' : 'checked again'}`, 'Undo', doUndo)
}

export const unacked = list => list.filter(d => { const l = S.live.get(d.id); return l?.s === 'down' && !l.ack })

// ---------- Moving between maps ----------

// Moves the devices to another map, or also shows them there (keep). On the
// map view they leave this map; from the Devices list they leave every map.
export function moveDevs(ids, to, keep) {
  const m = mapOf(to)
  if (!m || !ids.length) return
  const from = S.view === 'map' ? S.map : ''
  change(c => { moveTo(c, ids, to, { from, keep }) })
  if (!keep && from) pickSel('', [])
  toast(`${ids.length === 1 ? title(dev(ids[0])) : many(ids.length, 'device')} ${keep ? 'also shown on' : 'moved to'} ${m.name}`, 'Undo', doUndo)
}

// Every map as [map, depth], inside maps under their parent.
export function mapTree(skip = '') {
  const out = [], walk = (id, depth) => { for (const m of S.cfg.maps.filter(m => (m.parent || '') === id)) { if (m.id !== skip) out.push([m, depth]); if (depth < 6) walk(m.id, depth + 1) } }
  walk('', 0)
  return out
}

// ---------- Copy, paste, duplicate ----------

let clip = null, copied = ''
export const clipSize = () => clip?.devices.length || 0
export const clipText = () => copied

// Copies the devices for Ctrl V on a map, and their names and addresses as
// text for a spreadsheet. e is the copy event when there is one.
export function copy(ids, e) {
  const list = devs(ids)
  if (!list.length) return
  clip = clipOf(S.cfg, list.map(d => d.id), S.view === 'map' ? S.map : Object.keys(list[0].pos)[0]) || clip
  const text = copied = asText(list)
  if (e?.clipboardData) { e.clipboardData.setData('text/plain', text); e.preventDefault() } else navigator.clipboard?.writeText(text).catch(() => {})
  toast(`${list.length === 1 ? title(list[0]) : many(list.length, 'device')} copied. ${canEdit() ? 'Paste with Ctrl V while editing a map, or into a spreadsheet.' : 'Paste the names and addresses into a spreadsheet.'}`)
}

function put(c, at) {
  const { devices, links } = paste(c, S.map, at, uid)
  if (!devices.length) return
  if (S.cfg.devices.length + devices.length > 5000) return toast('Fanar keeps at most 5,000 devices.')
  change(cfg => { cfg.devices.push(...devices); cfg.links.push(...links) })
  pickSel('dev', devices.map(d => d.id))
  toast(`${many(devices.length, 'device')} added without addresses. Give each its own.`, 'Undo', doUndo)
}
export const pasteAt = at => clip && put(clip, at || centre())
export function duplicate(ids) {
  const c = clipOf(S.cfg, [...ids], S.map)
  if (c) put(c, [c.mid[0] + 40, c.mid[1] + 40])
}

// ---------- Cables ----------

// Makes up the upstream end of a cable, or neither (up empty).
export function upstream(l, up) {
  const down = up === l.a ? l.b : l.a, was = l.dep
  l.dep = false // the cable itself must not count as a path
  const bad = up && loops(up, down)
  l.dep = was
  if (bad) return toast('That would make the devices depend on each other in a circle.')
  change(() => {
    if (!up) { l.dep = false; return }
    if (l.a !== up) [l.portA, l.portB] = [l.portB || '', l.portA || '']
    l.a = up; l.b = down; l.dep = true
  }, { keepPanel: S.sel.kind !== 'link' })
}

// ---------- Menus ----------

const maintFor = fn => MAINT_FOR.map(([s, t]) => ({ label: s ? 'For ' + t : t, on: () => fn(s) }))
const mapsMenu = (skip, fn) => mapTree(skip).map(([m, depth]) => ({ label: '\u2003'.repeat(depth) + m.name, on: () => fn(m.id) }))

// The menu for one device, or for every selected device.
export function devMenu(ids) {
  const list = devs(ids), one = list.length === 1 ? list[0] : null, edit = canEdit(), onMap = S.view === 'map'
  const shape = edit && (S.edit || S.view === 'list') // drawing changes: while editing the map, or from the Devices list
  const down = unacked(list), checkable = list.some(d => monitored(d) && !d.paused), paused = list.every(d => d.paused)
  const others = S.cfg.maps.length > 1 || !onMap, web = one && webOf(one)
  const sel = () => pickSel('dev', list.map(d => d.id))
  return [
    { head: one ? title(one) : many(list.length, 'device') },
    { label: 'Check now', icon: 'clock', off: !checkable, on: () => checkNow(list) },
    down.length && canAck() && { label: down.length > 1 ? `Acknowledge ${down.length} outages` : 'Acknowledge', icon: 'check', on: () => ack(down.map(d => d.id)) },
    edit && { label: 'Start maintenance', icon: 'bell', sub: maintFor(s => maint(list, s)) },
    edit && list.some(d => maintActive(d.maint)) && { label: 'End maintenance', on: () => maint(list.filter(d => maintActive(d.maint)), null) },
    edit && { label: paused ? 'Resume checks' : 'Pause checks', on: () => pause(list, !paused) },
    '-',
    one && edit && onMap && !S.edit && { label: 'Edit', icon: 'pencil', key: 'E', on: () => { sel(); S.on.edit(true) } },
    one && S.edit && { label: 'Connect to another device', icon: 'link', on: () => S.on.join(one.id) },
    shape && others && { label: 'Move to map', icon: 'map', sub: mapsMenu(onMap ? S.map : '', id => moveDevs(list.map(d => d.id), id, false)) },
    shape && others && { label: 'Also show on', sub: mapsMenu(onMap ? S.map : '', id => moveDevs(list.map(d => d.id), id, true)) },
    shape && onMap && list.every(d => Object.keys(d.pos).length > 1) && { label: 'Take off this map', tip: 'They stay on the other maps they are shown on', on: () => { change(() => { for (const d of list) delete d.pos[S.map] }); pickSel('', []) } },
    '-',
    { label: 'Copy', icon: 'paste', key: 'Ctrl C', on: () => copy(list.map(d => d.id)) },
    edit && S.edit && onMap && { label: 'Duplicate', key: 'Ctrl D', on: () => duplicate(list.map(d => d.id)) },
    onMap ? { label: 'Show in Devices', icon: 'list', on: () => { sel(); S.filter = ''; S.on.view('list') } }
      : one && Object.keys(one.pos).length && { label: 'Show on the map', icon: 'map', on: () => { S.on.view('map'); goTo(one.id) } },
    web && { label: 'Open its web page', icon: 'screen', on: () => open(web, '_blank', 'noopener,noreferrer') },
    '-',
    shape && { label: one ? 'Delete' : `Delete ${many(list.length, 'device')}`, icon: 'x', key: 'Del', danger: true, on: () => { sel(); remove() } },
  ]
}

export function linkMenu(id) {
  const l = S.cfg.links.find(x => x.id === id)
  if (!l) return []
  const a = dev(l.a), b = dev(l.b), edit = canEdit()
  return [
    { head: `${title(a)} and ${title(b)}` },
    edit && !S.edit && { label: 'Edit connection', icon: 'pencil', on: () => { S.on.edit(true); pickSel('link', [id]) } },
    edit && S.edit && { label: `${title(a)} is upstream`, off: l.dep && l.a === a.id, on: () => upstream(l, a.id) },
    edit && S.edit && { label: `${title(b)} is upstream`, on: () => upstream(l, b.id) },
    edit && S.edit && { label: 'Neither: same level', off: !l.dep, on: () => upstream(l, '') },
    '-',
    { label: `Show ${title(a)}`, on: () => goTo(a.id) },
    { label: `Show ${title(b)}`, on: () => goTo(b.id) },
    '-',
    edit && S.edit && { label: 'Delete connection', icon: 'x', key: 'Del', danger: true, on: () => { pickSel('link', [id]); remove() } },
  ]
}

export function zoneMenu(id) {
  const z = S.cfg.zones.find(x => x.id === id)
  if (!z) return []
  const list = inside(z), edit = canEdit()
  return [
    { head: z.label || 'Area' },
    list.length && { label: `Select its ${many(list.length, 'device')}`, icon: 'arrow', on: () => pickSel('dev', list.map(d => d.id)) },
    list.length && { label: 'Check them now', icon: 'clock', on: () => checkNow(list) },
    edit && list.length && { label: 'Start maintenance for them', icon: 'bell', sub: maintFor(s => maint(list, s)) },
    '-',
    edit && !S.edit && { label: 'Edit area', icon: 'pencil', on: () => { S.on.edit(true); pickSel('zone', [id]) } },
    edit && S.edit && { label: 'Rename', icon: 'pencil', on: () => { pickSel('zone', [id]); const f = document.querySelector('#panel input[name=label]'); f?.focus(); f?.select() } },
    edit && S.edit && { label: 'Make it its own map', icon: 'map', on: () => splitAreas([z]) },
    '-',
    edit && S.edit && { label: 'Delete area', icon: 'x', danger: true, tip: 'The devices inside stay on the map', on: () => { pickSel('zone', [id]); remove() } },
  ]
}

// A map: a box for a map inside this one, a tab, or this map's background.
function mapItems(m, here) {
  const edit = canEdit(), list = devsWithin(m.id), on = maintActive(m.maint)
  return [
    list.length && { label: 'Check every device now', icon: 'clock', on: () => checkNow(list) },
    edit && !on && { label: here ? 'Maintenance for this map' : 'Maintenance for this whole map', icon: 'bell', sub: maintFor(s => { change(() => { m.maint = startMaint(s) }); toast(`${m.name}: maintenance started. Checked, but no alerts.`, 'Undo', doUndo) }) },
    edit && on && { label: 'End maintenance for this map', on: () => endMapMaint(m.id) },
  ]
}

export function regionMenu(id) {
  const m = mapOf(id)
  if (!m) return []
  return [
    { head: m.name },
    { label: 'Open', icon: 'map', on: () => S.on.openMap(id) },
    canEdit() && { label: 'Open and edit', icon: 'pencil', on: () => { S.on.openMap(id); S.on.edit(true) } },
    '-', ...mapItems(m),
  ]
}

export function tabMenu(id) {
  const m = mapOf(id), tops = S.cfg.maps.filter(x => !x.parent), i = tops.indexOf(m)
  if (!m) return []
  const shift = d => change(c => { const t = c.maps.filter(x => !x.parent), j = i + d; [t[i], t[j]] = [t[j], t[i]]; let k = 0; c.maps = c.maps.map(x => x.parent ? x : t[k++]) })
  return [
    { head: m.name },
    id !== S.map && { label: 'Open', icon: 'map', on: () => S.on.openMap(id) },
    canEdit() && { label: id === S.map && S.edit ? 'Done editing' : 'Edit', icon: 'pencil', on: () => { S.on.openMap(id); S.on.edit(!(id === S.map && S.edit)) } },
    '-', ...mapItems(m),
    '-',
    canEdit() && !m.parent && i > 0 && { label: 'Move left', on: () => shift(-1) },
    canEdit() && !m.parent && i >= 0 && i < tops.length - 1 && { label: 'Move right', on: () => shift(1) },
  ]
}

// The background of the map, at map point p.
export function mapMenu(p) {
  const m = mapOf(S.map), edit = canEdit(), n = mapDevs().length, c = clipSize()
  const draw = fn => () => { if (!S.edit) S.on.edit(true); fn() }
  return [
    { head: m.name },
    edit && { label: 'Add a device here', icon: 'plus', sub: KINDS.map(([k, name]) => ({ label: name, on: draw(() => S.on.addAt(k, p)) })) },
    edit && c && { label: `Paste ${many(c, 'device')} here`, icon: 'paste', key: 'Ctrl V', on: draw(() => pasteAt(p)) },
    edit && S.edit && { label: 'Draw an area', icon: 'zone', key: 'A', on: () => setTool('zone') },
    edit && S.edit && { label: 'Connect devices', icon: 'link', key: 'C', on: () => setTool('link') },
    edit && S.edit && kidsOf(S.map).length < 400 && { label: 'Add a map inside this one', icon: 'map', on: () => S.on.newMapAt?.(p) },
    '-',
    n && { label: 'Select all', icon: 'arrow', key: 'Ctrl A', on: () => pickSel('dev', mapDevs().map(d => d.id)) },
    ...mapItems(m, true),
    '-',
    S.edit && n && { label: 'Tidy up the layout', icon: 'tidy', on: tidy },
    { label: 'Show the whole map', icon: 'fit', key: 'F', on: fit },
    S.edit && { label: 'Undo', icon: 'undo', key: 'Ctrl Z', off: !canUndo(), on: doUndo },
    S.edit && { label: 'Redo', icon: 'redo', key: 'Ctrl Y', off: !canRedo(), on: doRedo },
    edit && { label: S.edit ? 'Done editing' : 'Edit map', icon: 'pencil', key: 'E', on: () => S.on.edit(!S.edit) },
    { label: 'Wall screen', icon: 'screen', key: 'W', on: () => S.on.wall?.(true) },
  ]
}

// The menu for what was right-clicked.
export function menuFor(t) {
  if (t.kind === 'dev') return devMenu(t.ids)
  if (t.kind === 'link') return linkMenu(t.id)
  if (t.kind === 'zone') return zoneMenu(t.id)
  if (t.kind === 'region') return regionMenu(t.id)
  if (t.kind === 'tab') return tabMenu(t.id)
  return mapMenu(t.p)
}
