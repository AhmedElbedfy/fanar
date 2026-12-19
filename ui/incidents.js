// Notes on outages: what happened, what was done, and a cause, written by
// the people who dealt with it. An outage is known by its device and the
// second it went down.
import { S, h, $, btn, dev, title, many, toast, api, dialog, when, span, now, dayName, clock, kindName } from './util.js'

export const CAUSES = [['', 'Not known yet'], ['power', 'Power'], ['isp', 'ISP link'], ['hardware', 'Hardware'], ['config', 'Configuration change'], ['planned', 'Planned work'], ['other', 'Other']]
const causeName = c => CAUSES.find(x => x[0] === c)?.[1] || ''
export const canNote = () => S.mode !== 'server' || ['admin', 'operator'].includes(S.me?.role)
const isAdmin = () => S.mode !== 'server' || S.me?.role === 'admin'

let notes = [], got = 0
const keyOf = (dev, start) => dev + '@' + start
export async function loadNotes(force) {
  if (force || now() - got > 20) { try { notes = await api('GET', `incidents?from=${Math.round(now() - 400 * 86400)}`); got = now() } catch { /* keep */ } }
  return notes
}
export const notesFor = (devId, start) => notes.find(o => o.dev === devId && o.start === start)

// A device's outages from the log, newest first: start, end (0 = still down).
export function outagesOf(devId, events, limit = 10) {
  const out = []
  let open = null
  for (const e of events) {
    if (e.dev !== devId || e.kind !== 'dev' || e.maint) continue
    if (e.to === 'down') open = { start: e.t, end: 0 }
    else if (e.from === 'down' && open) { open.end = e.t; out.push(open); open = null }
  }
  if (open) out.push(open)
  return out.reverse().slice(0, limit)
}

// The dialog for one outage: its notes, and a box to add one.
export async function noteDialog(devId, start, after) {
  await loadNotes(true)
  const d = dev(devId), o = notesFor(devId, start), name = d ? title(d) : o?.name || 'Device'
  const text = h('textarea', { rows: 4, dir: 'auto', maxlength: 1000, placeholder: 'What happened, and what was done. For example: power cut at the mall, the UPS lasted 20 minutes, power back at 11:40.' })
  const cause = h('select', {}, CAUSES.map(([v, t]) => h('option', { value: v, selected: v === (o ? lastCause(o) : '') }, t)))
  const list = (o?.notes || []).map(n => h('div', { class: 'note' },
    h('div', { class: 'nh' }, h('b', {}, n.by), h('span', { class: 'dim' }, ` · ${when(n.t)}`), n.cause ? h('span', { class: 'chip' }, causeName(n.cause)) : '',
      canNote() && (isAdmin() || n.by === (S.me?.name || 'you')) ? h('button', { class: 'lk small', type: 'button', style: 'margin-left:auto', onclick: async () => { try { await api('POST', 'incidents/remove', { dev: devId, start, id: n.id }); toast('Note deleted'); noteDialog(devId, start, after); after?.() } catch (e) { toast(e.message) } } }, 'Delete') : ''),
    n.text ? h('p', { dir: 'auto' }, n.text) : ''))
  dialog(`${name}: outage of ${dayName(start)}, ${clock(start)}`, [
    list.length ? h('div', { class: 'notes' }, list) : h('p', { class: 'dim', style: 'margin-bottom:10px' }, 'No notes yet.'),
    canNote() ? [h('label', { class: 'f' }, h('span', {}, 'Add a note'), text), h('label', { class: 'f' }, h('span', {}, 'Cause'), cause)] : h('p', { class: 'dim small' }, 'Operators and admins can add notes.')],
  [btn('Close', () => $('#dlg').close()), canNote() ? btn('Save the note', async () => {
    try { await api('POST', 'incidents', { dev: devId, start, text: text.value, cause: cause.value }); toast('Note saved'); await loadNotes(true); noteDialog(devId, start, after); after?.() } catch (e) { toast(e.message) }
  }, 'main') : ''], 560)
  text.focus?.()
}
const lastCause = o => { for (let i = o.notes.length - 1; i >= 0; i--) if (o.notes[i].cause) return o.notes[i].cause; return '' }

// A line under a down device: its notes so far, and Add a note.
export function noteRow(d, after) {
  const l = S.live.get(d.id)
  if (!l || l.s !== 'down' || !l.since) return ''
  const o = notesFor(d.id, l.since), n = o?.notes.length || 0
  if (!n && !canNote()) return ''
  return h('p', { class: 'noteline' }, btn(n ? `Notes (${n})` : 'Add a note', () => noteDialog(d.id, l.since, after), '', 'pencil'),
    n ? h('span', { class: 'dim small', dir: 'auto' }, [lastCause(o) && causeName(lastCause(o)), o.notes[n - 1].text].filter(Boolean).join(': ').slice(0, 120)) : '')
}

// For the device panel: its recent outages with their notes.
export async function outagePanel(d) {
  const box = $('#p-out')
  if (!box) return
  let evs = S.events
  try { evs = await api('GET', 'events') } catch { /* the recent ones */ }
  await loadNotes()
  if (S.sel.kind !== 'dev' || [...S.sel.ids][0] !== d.id) return
  const list = outagesOf(d.id, evs, 8)
  box.hidden = !list.length
  if (!list.length) return
  box.replaceChildren(h('h3', {}, 'Outages and notes'), h('div', {}, list.map(o => {
    const n = notesFor(d.id, o.start)
    return h('button', { class: 'li' + (o.end ? '' : ' s-down'), type: 'button', onclick: () => noteDialog(d.id, o.start, () => outagePanel(d)) },
      h('span', {}, h('b', {}, `${dayName(o.start)}, ${clock(o.start)}`), h('span', { class: 'r', dir: 'auto' }, [o.end ? `down ${span(o.end - o.start)}` : 'still down', n && lastCause(n) && causeName(lastCause(n)), n ? many(n.notes.length, 'note') : canNote() ? 'add a note' : ''].filter(Boolean).join(' · '))))
  })))
}

// Every note of the last 30 days, with Export CSV.
export async function notesDialog() {
  const all = (await loadNotes(true)).filter(o => o.start > now() - 31 * 86400)
  const rows = all.map(o => ({ o, d: dev(o.dev) }))
  dialog('Outage notes, last 30 days', [
    rows.length ? h('div', { class: 'scroll', style: 'max-height:60vh' }, h('table', {}, h('thead', {}, h('tr', {}, h('th', {}, 'When'), h('th', {}, 'Device'), h('th', {}, 'Cause'), h('th', {}, 'Notes'))),
      h('tbody', {}, rows.map(({ o, d }) => h('tr', { class: 'go', onclick: () => noteDialog(o.dev, o.start) }, h('td', { class: 'dim' }, `${dayName(o.start)}, ${clock(o.start)}`), h('td', { dir: 'auto' }, d ? title(d) : o.name), h('td', {}, causeName(lastCause(o))), h('td', { class: 'w', dir: 'auto' }, o.notes.map(n => n.text).filter(Boolean).join(' / '))))))) : h('p', { class: 'dim' }, 'No notes in the last 30 days. Add one from a down device on the Alerts page, or from Outages and notes in a device\'s panel.')],
  [rows.length ? btn('Export CSV', () => S.on.download(`fanar-outage-notes-${new Date().toISOString().slice(0, 10)}.csv`, S.on.csv([['Went down', 'Device', 'Address', 'Type', 'Cause', 'Note', 'By', 'Written'], ...rows.flatMap(({ o, d }) => o.notes.map(n => [new Date(o.start * 1000).toISOString().slice(0, 16).replace('T', ' '), d ? title(d) : o.name, d?.addr || '', d ? kindName(d.type) : '', causeName(n.cause), n.text, n.by, new Date(n.t * 1000).toISOString().slice(0, 16).replace('T', ' ')]))]))) : '', btn('Close', () => $('#dlg').close(), 'main')], 860)
}
