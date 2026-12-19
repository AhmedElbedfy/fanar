// Things that run out: TLS certificates, FortiGate licenses and renewal
// dates typed in by hand. A list on the Alerts page, one in the device panel,
// and the dates in Edit.
import { S, h, $, btn, dot, dev, title, many, toast, api, change, when, now, uid, pickSel } from './util.js'

let data = { items: [], checked: 0 }, got = 0
const KIND = { cert: 'Certificate', license: 'License', date: 'Renewal', warranty: 'Warranty' }
const days = it => Math.floor((it.expires - now()) / 86400)
const dayText = t => new Date(t * 1000).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' })
export function leftText(it) {
  const n = days(it)
  if (it.expires <= now()) return `expired ${dayText(it.expires)}`
  return n === 0 ? 'expires today' : n === 1 ? 'expires tomorrow' : `in ${n} days, ${dayText(it.expires)}`
}
const level = it => it.error ? 'unknown' : it.expires <= now() || days(it) <= 7 ? 'down' : days(it) <= S.cfg.settings.warnDays ? 'warn' : 'up'

export async function loadExpiry(force) {
  if (!force && now() - got < 20) return data
  try { data = await api('GET', 'expiry'); got = now() } catch { /* keep the last */ }
  return data
}

function row(it, withDevice) {
  const d = dev(it.dev), lv = level(it)
  return h(withDevice && d ? 'button' : 'div', { class: 'li s-' + lv, type: withDevice ? 'button' : null, onclick: withDevice && d ? () => pickSel('dev', [d.id]) : null }, dot(lv),
    h('span', {}, h('b', { dir: 'auto' }, withDevice && d ? `${title(d)}: ${it.what}` : it.what), h('span', { class: 'r', dir: 'auto' }, it.error ? `Could not read it: ${it.error}` : [KIND[it.kind], it.detail].filter(Boolean).join(', '))),
    h('span', { class: 't' }, it.error ? '' : leftText(it)))
}

// For the Alerts page: what runs out soon, then the rest folded away.
let showLater = false
export async function expiryCard() {
  const box = h('div', { class: 'now renew' })
  const draw = () => {
    const items = data.items || [], warn = S.cfg.settings.warnDays
    const soon = items.filter(it => !it.error && days(it) <= warn), later = items.filter(it => !it.error && days(it) > warn), bad = items.filter(it => it.error)
    box.replaceChildren(h('div', { class: 'rh' }, h('h2', {}, soon.length ? `Renewals: ${many(soon.length, 'item')} within ${warn} days` : 'Renewals: nothing runs out soon'),
      h('span', { class: 'row' }, data.checked ? h('span', { class: 'dim small' }, `Certificates read ${when(data.checked)}`) : '', btn('Read certificates again', () => api('POST', 'expiry/check', {}).then(() => { toast('Reading the certificates again'); setTimeout(() => loadExpiry(true).then(draw), 8000) })))),
      h('p', { class: 'dim' }, `Fanar warns ${warn} days ahead, again 7 days ahead, and when something has expired. It reads TLS certificates from each device's web page and HTTPS ports once a day, FortiGate licenses over SNMP, and the renewal dates you type in Edit.`),
      soon.length ? h('div', { class: 'lis' }, soon.map(it => row(it, true))) : '',
      later.length ? h('button', { class: 'lk small', type: 'button', onclick: () => { showLater = !showLater; draw() } }, showLater ? 'Hide the later ones' : `Show ${many(later.length, 'later one')}`) : '',
      showLater ? h('div', { class: 'lis' }, later.map(it => row(it, true))) : '',
      bad.length ? h('details', { style: 'margin-top:8px' }, h('summary', { class: 'dim small' }, `${many(bad.length, 'certificate')} could not be read`), h('div', { class: 'lis' }, bad.map(it => row(it, true)))) : '',
      !items.length ? h('p', { class: 'dim small' }, 'Nothing to watch yet. Add an HTTPS port such as 443 or 10443 to a device, give a FortiGate an SNMP profile, or type a renewal date in Edit.') : '')
  }
  draw()
  loadExpiry(true).then(draw)
  return box
}

// For the device panel.
export async function expiryPanel(d) {
  const box = $('#p-exp')
  if (!box) return
  await loadExpiry()
  if (S.sel.kind !== 'dev' || [...S.sel.ids][0] !== d.id) return
  const mine = (data.items || []).filter(it => it.dev === d.id)
  box.hidden = !mine.length
  if (mine.length) box.replaceChildren(h('h3', {}, 'Renewals'), h('div', {}, mine.map(it => row(it, false))))
}

// For Edit: renewal dates typed in by hand.
export function datesForm(d, field, quiet) {
  d.dates ||= []
  const set = fn => change(fn, quiet), redo = fn => change(fn) // redo draws the form again
  return h('div', { class: 'sec' }, h('h3', {}, 'Renewal dates'),
    h('p', { class: 'help', style: 'margin-top:2px' }, 'For what Fanar can\'t read from the device, such as a support contract, a warranty or a domain. You get an alert before each one.'),
    d.dates.map(x => h('div', { class: 'two', style: 'align-items:end' },
      field('What', h('input', { type: 'text', value: x.what, dir: 'auto', placeholder: 'FortiCare support', onchange: e => set(() => { x.what = e.target.value.trim() }) })),
      h('div', { style: 'display:flex;gap:6px;align-items:end' }, field('Date', h('input', { type: 'date', value: x.on, required: true, onchange: e => { if (e.target.value) set(() => { x.on = e.target.value }) } })),
        h('button', { class: 'lk small', type: 'button', style: 'margin-bottom:10px', onclick: () => redo(() => { d.dates = d.dates.filter(y => y !== x) }) }, 'Remove')))),
    d.dates.length < 20 ? btn('Add a date', () => { const t = new Date(Date.now() + 365 * 86400e3); redo(() => d.dates.push({ id: uid(), what: 'Renewal', on: t.toISOString().slice(0, 10) })) }, '', 'plus') : '')
}
