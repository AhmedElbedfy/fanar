// Asset details: serial number, model, firmware, warranty, asset tag and
// place, for each device. Typed in, filled from what the device says over
// SNMP, or imported from a CSV file (from Excel or another tool). Warranty
// dates are warned about like renewals.
import { S, h, $, btn, dev, title, many, toast, change, api, dialog, kindName, now } from './util.js'

export const FIELDS = [['serial', 'Serial number'], ['model', 'Model'], ['firmware', 'Firmware'], ['warranty', 'Warranty until'], ['tag', 'Asset tag'], ['place', 'Place']]
const LIMIT = { serial: 64, model: 64, firmware: 64, tag: 64, place: 120 }
let hw = {}, hwAt = 0
export async function hardware(force) {
  if (force || now() - hwAt > 30) { try { hw = await api('GET', 'snmp/hardware') || {}; hwAt = now() } catch { /* keep */ } }
  return hw
}
const dateText = s => s ? new Date(s + 'T00:00:00').toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' }) : ''
const isDate = s => /^\d{4}-\d{2}-\d{2}$/.test(s) && !isNaN(new Date(s + 'T00:00:00'))

// For the device panel: what is known, and what the device itself says.
export async function assetPanel(d) {
  const box = $('#p-asset')
  if (!box) return
  const said = (await hardware())[d.id] || {}
  if (S.sel.kind !== 'dev' || [...S.sel.ids][0] !== d.id) return
  const a = d.asset || {}
  const rows = FIELDS.map(([k, t]) => {
    const mine = a[k], theirs = said[k]
    if (!mine && !theirs) return null
    const differs = mine && theirs && k !== 'warranty' && mine.toLowerCase() !== theirs.toLowerCase()
    return h('div', { class: 'kv' }, h('span', { class: 'dim' }, t), h('span', { dir: 'auto' }, mine ? (k === 'warranty' ? dateText(mine) : mine) : h('span', { class: 'dim' }, theirs, ' (the device says)'),
      differs ? h('span', { class: 'warnt' }, ` The device says ${theirs}.`) : ''))
  }).filter(Boolean)
  box.hidden = !rows.length
  if (rows.length) box.replaceChildren(h('h3', {}, 'Asset details'), ...rows)
}

// For Edit.
export function assetForm(d, field, quiet) {
  d.asset ||= {}
  const a = d.asset, set = (k, v) => change(() => { if (v) a[k] = v; else delete a[k] }, quiet)
  const box = h('div', { class: 'sec' }, h('h3', {}, 'Asset details'))
  const input = (k, t) => field(t, h('input', { type: k === 'warranty' ? 'date' : 'text', name: 'asset-' + k, value: a[k] || '', dir: 'auto', maxlength: LIMIT[k] || 10, spellcheck: 'false',
    onchange: e => { const v = e.target.value.trim(); if (k === 'warranty' && v && !isDate(v)) { toast('Use a date like 2027-03-31.'); return } set(k, v) } }))
  box.append(h('div', { class: 'two' }, input('serial', 'Serial number'), input('model', 'Model')), h('div', { class: 'two' }, input('firmware', 'Firmware'), input('warranty', 'Warranty until')),
    h('div', { class: 'two' }, input('tag', 'Asset tag'), input('place', 'Place')),
    h('span', { class: 'help' }, 'Fanar warns before the warranty ends, like a renewal.'))
  hardware().then(all => {
    const said = all[d.id]
    if (!said || !Object.keys(said).length) return
    box.append(h('div', { class: 'row', style: 'margin-top:8px' }, btn('Fill from the device', () => {
      change(() => { for (const k of ['serial', 'model', 'firmware']) if (said[k]) a[k] = said[k] })
      toast('Filled with what the device says over SNMP')
    }), h('span', { class: 'help', style: 'margin:0' }, `It says ${[said.model, said.serial, said.firmware].filter(Boolean).join(', ')}.`)))
  })
  return box
}

// ---------- The Devices page: every device's details, export and import ----------

export async function assetsDialog() {
  const all = await hardware(true)
  const list = [...S.cfg.devices].sort((a, b) => title(a).localeCompare(title(b), 'en', { numeric: true }))
  const val = (d, k) => d.asset?.[k] || ''
  const missing = list.filter(d => all[d.id] && ['serial', 'model', 'firmware'].some(k => !val(d, k) && all[d.id][k])).length
  const soon = list.filter(d => d.asset?.warranty && new Date(d.asset.warranty) - Date.now() < S.cfg.settings.warnDays * 864e5).length
  const file = h('input', { type: 'file', accept: '.csv,text/csv', hidden: true, onchange: async () => { const f = file.files[0]; file.value = ''; if (f) importDialog(await f.text()) } })
  dialog('Asset details', [
    h('p', { class: 'dim', style: 'margin-bottom:10px' }, `${many(list.filter(d => d.asset?.serial || d.asset?.model).length, 'device')} of ${list.length} have details.`, soon ? ` ${many(soon, 'warranty', 'warranties')} end within ${S.cfg.settings.warnDays} days.` : ''),
    h('div', { class: 'scroll', style: 'max-height:55vh' }, h('table', {}, h('thead', {}, h('tr', {}, h('th', {}, 'Device'), h('th', {}, 'Address'), FIELDS.map(([, t]) => h('th', {}, t)))),
      h('tbody', {}, list.map(d => h('tr', {}, h('td', { dir: 'auto' }, title(d)), h('td', {}, d.addr), FIELDS.map(([k]) => h('td', { dir: 'auto', class: !val(d, k) && all[d.id]?.[k] ? 'dim' : '' }, val(d, k) ? (k === 'warranty' ? dateText(val(d, k)) : val(d, k)) : all[d.id]?.[k] || ''))))))),
    missing ? h('p', { class: 'help' }, `Grey values come from the devices over SNMP and are not saved yet. ${many(missing, 'device')} can be filled from them.`) : ''],
  [missing ? btn('Fill empty fields from the devices', () => {
    change(c => { for (const d of c.devices) { const said = all[d.id]; if (!said) continue; d.asset ||= {}; for (const k of ['serial', 'model', 'firmware']) if (!d.asset[k] && said[k]) d.asset[k] = said[k] } })
    toast(`Filled ${many(missing, 'device')}`, 'Undo', S.on.undo); assetsDialog()
  }) : '', btn('Import a CSV file', () => file.click()), file, btn('Export CSV', () => S.on.download(`fanar-assets-${new Date().toISOString().slice(0, 10)}.csv`, S.on.csv([['Name', 'Address', 'Type', ...FIELDS.map(f => f[1])], ...list.map(d => [title(d), d.addr, kindName(d.type), ...FIELDS.map(([k]) => val(d, k) || all[d.id]?.[k] || '')])]))), btn('Close', () => $('#dlg').close(), 'main')], 1000)
}

// CSV: the first line names the columns. Fanar finds the columns by their
// names, in English or Arabic, and matches each row to a device by its IP
// address, or by its name when there is no address.
const NAMES = {
  addr: ['ip', 'ip address', 'address', 'mgmt ip', 'management ip', 'host', 'العنوان'],
  name: ['name', 'hostname', 'device', 'device name', 'branch', 'الاسم', 'الجهاز'],
  serial: ['serial', 'serial number', 'serial no', 'sn', 's/n', 'الرقم التسلسلي'],
  model: ['model', 'platform', 'hardware', 'الموديل'],
  firmware: ['firmware', 'version', 'os version', 'fortios', 'fos', 'software', 'ios version'],
  warranty: ['warranty', 'warranty until', 'warranty end', 'support until', 'support end', 'forticare', 'contract end', 'الضمان'],
  tag: ['asset tag', 'tag', 'asset', 'asset no', 'asset number'],
  place: ['place', 'location', 'site', 'rack', 'الموقع'],
}
export function readCSV(text) {
  const rows = [], s = text.replace(/^\uFEFF/, '')
  const sep = (s.split(/\r?\n/)[0].match(/;/g) || []).length > (s.split(/\r?\n/)[0].match(/,/g) || []).length ? ';' : s.split(/\r?\n/)[0].includes('\t') ? '\t' : ','
  let row = [], cell = '', q = false
  for (let i = 0; i < s.length; i++) {
    const c = s[i]
    if (q) { if (c === '"' && s[i + 1] === '"') { cell += '"'; i++ } else if (c === '"') q = false; else cell += c; continue }
    if (c === '"') q = true
    else if (c === sep) { row.push(cell); cell = '' }
    else if (c === '\n' || c === '\r') { if (c === '\r' && s[i + 1] === '\n') i++; row.push(cell); rows.push(row); row = []; cell = '' }
    else cell += c
  }
  if (cell || row.length) { row.push(cell); rows.push(row) }
  return rows.filter(r => r.some(c => c.trim())).map(r => r.map(c => c.trim().replace(/^'(?=[=+\-@])/, '')))
}
export function columns(head) {
  const norm = t => t.toLowerCase().replace(/[_.]+/g, ' ').replace(/\s+/g, ' ').trim()
  const out = {}
  for (const [k, names] of Object.entries(NAMES)) {
    const i = head.findIndex(t => names.includes(norm(t)))
    if (i >= 0 && !Object.values(out).includes(i)) out[k] = i
  }
  return out
}
// A date as 2027-03-31, 31/03/2027 or 31-03-2027. Anything else is skipped.
export function readDate(s) {
  s = (s || '').trim()
  let m = s.match(/^(\d{4})-(\d{1,2})-(\d{1,2})/)
  if (m) return `${m[1]}-${m[2].padStart(2, '0')}-${m[3].padStart(2, '0')}`
  m = s.match(/^(\d{1,2})[/.-](\d{1,2})[/.-](\d{4})$/)
  if (m) return `${m[3]}-${m[2].padStart(2, '0')}-${m[1].padStart(2, '0')}`
  return ''
}
export function matchRows(rows, cols, devices) {
  const byAddr = new Map(devices.filter(d => d.addr).map(d => [d.addr, d])), byName = new Map(devices.map(d => [title(d).toLowerCase(), d]))
  const out = [], seen = new Set()
  let skipped = 0
  for (const r of rows) {
    const addr = cols.addr != null ? (r[cols.addr] || '').replace(/\/\d+$/, '') : '', name = cols.name != null ? (r[cols.name] || '').toLowerCase() : ''
    const d = (addr && byAddr.get(addr)) || (name && byName.get(name))
    if (!d || seen.has(d.id)) { skipped++; continue }
    seen.add(d.id)
    const set = {}
    for (const [k] of FIELDS) {
      if (cols[k] == null) continue
      let v = (r[cols[k]] || '').trim().replace(/[\u0000-\u001f]/g, ' ')
      if (k === 'warranty') v = readDate(v)
      else v = [...v].slice(0, LIMIT[k]).join('')
      if (v && v !== (d.asset?.[k] || '')) set[k] = v
    }
    if (Object.keys(set).length) out.push({ d, set })
  }
  return { out, skipped }
}
function importDialog(text) {
  const rows = readCSV(text)
  if (rows.length < 2) return toast('That file has no rows under its first line.')
  const cols = columns(rows[0])
  if (cols.addr == null && cols.name == null) return toast('Fanar needs a column named IP or Name to know which device each row is.')
  const found = FIELDS.filter(([k]) => cols[k] != null)
  if (!found.length) return toast('No column for serial, model, firmware, warranty, tag or place was found. Name the first line\'s columns like those.')
  const { out, skipped } = matchRows(rows.slice(1), cols, S.cfg.devices)
  dialog('Import asset details', [
    h('p', { class: 'dim', style: 'margin-bottom:10px' }, `Columns found: ${[cols.addr != null && 'IP', cols.name != null && 'Name', ...found.map(f => f[1])].filter(Boolean).join(', ')}. ${many(out.length, 'device')} to update${skipped ? `, ${many(skipped, 'row')} matched no device or changed nothing` : ''}.`),
    out.length ? h('div', { class: 'scroll', style: 'max-height:50vh' }, h('table', {}, h('thead', {}, h('tr', {}, h('th', {}, 'Device'), h('th', {}, 'What changes'))),
      h('tbody', {}, out.map(({ d, set }) => h('tr', {}, h('td', { dir: 'auto' }, title(d), h('span', { class: 'dim' }, d.addr ? ' · ' + d.addr : '')), h('td', { class: 'w', dir: 'auto' }, Object.entries(set).map(([k, v]) => `${FIELDS.find(f => f[0] === k)[1]}: ${v}`).join(' · '))))))) : h('p', {}, 'Nothing to change.')],
  [btn('Cancel', () => $('#dlg').close()), out.length ? btn(`Update ${many(out.length, 'device')}`, () => {
    change(c => { for (const { d, set } of out) { const x = c.devices.find(y => y.id === d.id); if (x) x.asset = { ...(x.asset || {}), ...set } } })
    $('#dlg').close(); toast(`${many(out.length, 'device')} updated`, 'Undo', S.on.undo)
  }, 'main') : ''], 760)
}
