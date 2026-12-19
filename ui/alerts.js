// Smarter alerts in the window: quiet hours, escalation, grouping by area,
// the weekly uptime report, email over SMTP, the Wazuh link, and the
// Acknowledge button for an outage.
import { S, h, $, btn, dev, many, toast, api, change, when, span, dialog, pct, pickSel } from './util.js'

const CAUSE = { power: 'Power', isp: 'ISP link', hardware: 'Hardware', config: 'Configuration change', planned: 'Planned work', other: 'Other' }
const DAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']
const p2 = n => String(n).padStart(2, '0')
const hour = n => `${p2(n)}:00`

// Who can acknowledge: everyone in PC mode, operators and admins in server mode.
export const canAck = () => S.mode !== 'server' || ['admin', 'operator'].includes(S.me?.role)

// ---------- Settings: quiet hours, escalation, grouping, the weekly report ----------

export function policyCards(card, num, ck) {
  const s = S.cfg.settings
  const time = (label, key, help) => h('label', { class: 'f' }, h('span', {}, label),
    h('input', { type: 'time', value: s[key], step: 60, onchange: e => { const v = e.target.value; if (/^([01]\d|2[0-3]):[0-5]\d$/.test(v)) change(() => { s[key] = v }); else { e.target.value = s[key]; toast('Use a time like 22:00.') } } }),
    help && h('span', { class: 'help' }, help))
  const pick = (label, key, list, help) => h('label', { class: 'f' }, h('span', {}, label),
    h('select', { onchange: e => change(() => { s[key] = +e.target.value }) }, list.map(([v, t]) => h('option', { value: v, selected: s[key] === v }, t))),
    help && h('span', { class: 'help' }, help))
  const esc = s.escalateMin
  const quiet = card('Quiet hours and escalation',
    s.quietOn ? `From ${s.quietFrom} to ${s.quietTo}, Telegram, Discord and email alerts wait, and one summary goes out when quiet hours end. This window and the Windows notification still show everything.` : 'Hold Telegram, Discord and email alerts at night, and send one summary in the morning. This window and the Windows notification still show everything.',
    ck('Quiet hours', 'quietOn', 'Uses the clock of the PC that runs Fanar.'),
    s.quietOn ? h('div', { class: 'two', style: 'margin-top:8px' }, time('From', 'quietFrom'), time('To', 'quietTo'),
      num('Send anyway when this many go down at once', 'quietBreak', 0, 1000, '0 means hold everything. 5 means a big outage still wakes someone up.')) : '',
    h('div', { class: 'two', style: 'margin-top:8px' }, num('Escalate after (minutes)', 'escalateMin', 0, 1440,
      esc ? `A device still down after ${many(esc, 'minute')} that nobody acknowledged alerts again, marked as escalated, once per outage. Email also goes to the escalation list.` : '0 means off. From 5 minutes: an outage nobody acknowledged alerts again, once.')),
    ck('One alert for a whole area', 'groupAreas', 'When most of an area goes down together, one line like "Branch 7: 3 devices are down" instead of one line each. Areas are the boxes you draw on the map.'))
  const rep = card('Weekly uptime report',
    s.reportOn ? `Every ${DAYS[s.reportDay]} at ${hour(s.reportHour)}, Fanar sends the uptime of the last 7 days to every alert service that is on: text to Telegram and Discord, and a PDF to email and Telegram.` : 'Uptime of the last 7 days, by area, with the devices that were down longest and the ISP links. Sent as text and a PDF.',
    ck('Send a report every week', 'reportOn'),
    s.reportOn ? h('div', { class: 'two', style: 'margin-top:8px' }, pick('Day', 'reportDay', DAYS.map((d, i) => [i, d])), pick('Time', 'reportHour', [...Array(24).keys()].map(n => [n, hour(n)]))) : '',
    h('div', { class: 'row', style: 'margin-top:10px' }, btn('See a report now', () => reportDialog(), '', 'graph')))
  return [quiet, rep]
}

// ---------- The uptime report ----------

let repDays = 7
export async function reportDialog(days = repDays) {
  repDays = days
  let v
  try { v = await api('GET', `report?days=${days}`) } catch (e) { return toast(e.message) }
  const r = v.report, admin = S.mode !== 'server' || S.me?.role === 'admin'
  const tile = (n, t) => h('div', { class: 'tile' }, h('b', {}, n), h('span', { class: 'dim' }, t))
  const bar = up => h('span', { class: 'ubar' }, h('i', { style: `width:${up < 0 ? 0 : Math.max(2, up)}%` }))
  const upText = up => up < 0 ? 'not checked' : pct(up)
  const body = [
    h('div', { class: 'seg', role: 'group', 'aria-label': 'Period', style: 'margin-bottom:12px' }, [[1, 'Yesterday'], [7, 'Last 7 days'], [30, 'Last 30 days']].map(([n, t]) => h('button', { type: 'button', 'aria-pressed': String(days === n), onclick: () => reportDialog(n) }, t))),
    h('p', { class: 'dim', style: 'margin-bottom:12px' }, v.title),
    h('div', { class: 'tiles' }, tile(upText(r.up), 'uptime'), tile(String(r.outages), r.outages === 1 ? 'outage' : 'outages'), tile(r.downSec ? span(r.downSec) : 'none', 'time down'), tile(String(r.devices), 'devices checked')),
    r.areas?.length ? [h('h4', { class: 'rh' }, 'By area'), h('table', { class: 'rt' }, h('tbody', {}, r.areas.map(a => h('tr', {}, h('td', { dir: 'auto' }, a.name, h('span', { class: 'dim' }, ` · ${many(a.devices, 'device')}`)), h('td', { class: 'w' }, bar(a.up)), h('td', { class: 'n' }, upText(a.up)), h('td', { class: 'n dim' }, a.outages ? many(a.outages, 'outage') : '')))))] : '',
    r.worst?.length ? [h('h4', { class: 'rh' }, 'Down the longest'), h('table', { class: 'rt' }, h('tbody', {}, r.worst.map(w => h('tr', { class: dev(w.id) ? 'go' : '', onclick: dev(w.id) ? () => { $('#dlg').close(); pickSel('dev', [w.id]) } : null }, h('td', { dir: 'auto' }, w.name, w.stillOut ? h('span', { class: 'bad' }, ' · still down') : ''), h('td', { class: 'n' }, span(w.downSec)), h('td', { class: 'n dim' }, many(w.outages, 'outage')), h('td', { class: 'n' }, upText(w.up))))))] : h('p', { class: 'dim', style: 'margin-top:12px' }, 'No device was down in this period.'),
    r.notes?.length ? [h('h4', { class: 'rh' }, 'Notes on outages'), h('table', { class: 'rt' }, h('tbody', {}, r.notes.map(n => h('tr', {}, h('td', { class: 'dim' }, new Date(n.start * 1000).toLocaleString('en-GB', { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })), h('td', { dir: 'auto' }, n.device), h('td', {}, CAUSE[n.cause] || ''), h('td', { class: 'w', dir: 'auto' }, n.text)))))] : '',
    r.links?.length ? [h('h4', { class: 'rh' }, 'ISP links'), h('table', { class: 'rt' }, h('tbody', {}, r.links.map(l => h('tr', {}, h('td', { dir: 'auto' }, `${l.device} ${l.name}`), h('td', { class: 'n' }, upText(l.up)), h('td', { class: 'n dim' }, l.loss >= 0 ? `${l.loss.toFixed(1)}% loss` : '')))))] : '',
  ]
  const send = admin ? btn('Send it now', async () => {
    try { await api('POST', 'report/send'); toast('Sending the 7-day report to the services that are on.') } catch (e) { toast(e.message) }
  }) : ''
  dialog('Uptime report', body, [h('span', { class: 'dim' }, 'Full days, from midnight.'), send, h('a', { class: 'btn main', href: `/api/report.pdf?days=${days}`, download: '' }, 'Download PDF')], 720)
}

// ---------- Acknowledge ----------

export async function ack(ids) {
  try {
    const v = await api('POST', 'ack', { ids })
    toast(v.acked ? `Acknowledged. ${v.acked === 1 ? 'It' : 'They'} will not escalate.` : 'Nothing to acknowledge: it is not down, or someone already did.')
  } catch (e) { toast(e.message) }
}

// A line for a down device: who acknowledged it, or that it escalated, with
// the button when nobody has yet.
export function ackRow(d) {
  const l = S.live.get(d.id) || {}
  if (l.s !== 'down') return ''
  if (l.ack) return h('p', { class: 'ackd' }, `Acknowledged by ${l.ack} ${when(l.ackAt)}.`)
  const esc = l.esc ? h('span', { class: 'bad' }, 'Escalated: nobody acknowledged it in time. ') : ''
  if (!canAck()) return esc ? h('p', {}, esc) : ''
  return h('p', { class: 'ackline' }, esc, btn('Acknowledge', () => ack([d.id]), l.esc ? 'warnout' : '', 'check'),
    h('span', { class: 'dim small' }, S.cfg.settings.escalateMin ? ' Stops the escalation for this outage.' : ' Tells the others someone is on it.'))
}

// Acknowledge every down device that nobody has.
export function ackAll(list) {
  const open = list.filter(d => { const l = S.live.get(d.id); return l?.s === 'down' && !l.ack })
  return open.length > 1 && canAck() ? btn(`Acknowledge all ${open.length}`, () => ack(open.map(d => d.id)), '', 'check') : ''
}

// ---------- Email ----------

// The password and the client secret never come back from Fanar, only
// whether one is saved. An empty box keeps the saved one.
export function emailBox(a, { save, test, forget, last, secret }) {
  const m = a.email || { to: [], escalate: [], reports: [] }
  const field = (label, name, value, extra = {}) => h('label', { class: 'f' }, h('span', {}, label), h('input', { type: 'text', name, value: value ?? '', autocomplete: 'off', spellcheck: 'false', ...extra }))
  const box = h('div', { class: 'alertsvc' })
  const host = field('SMTP server', 'mhost', m.host, { placeholder: 'smtp.office365.com' })
  const port = field('Port', 'mport', m.port || '', { type: 'number', min: 1, max: 65535, placeholder: '587' })
  const sec = h('select', { name: 'msec' }, [['starttls', 'STARTTLS (port 587)'], ['tls', 'TLS from the start (port 465)'], ['none', 'None (relay inside the office only)']].map(([v, t]) => h('option', { value: v, selected: (m.security || 'starttls') === v }, t)))
  const auth = h('select', { name: 'mauth', onchange: () => show() }, [['none', 'No sign-in (relay connector)'], ['password', 'User name and password'], ['oauth', 'Microsoft 365 app (OAuth)']].map(([v, t]) => h('option', { value: v, selected: (m.auth || 'none') === v }, t)))
  const user = field('User name', 'muser', m.user, { placeholder: 'alerts@example.com' })
  const pass = secret('mpass', m.passwordSet, '', 'Password or app password')
  const tenant = field('Tenant id or domain', 'mtenant', m.tenant, { placeholder: 'example.onmicrosoft.com' })
  const client = field('Application (client) id', 'mclient', m.clientId, { placeholder: '00000000-0000-0000-0000-000000000000' })
  const csec = secret('msecret', m.secretSet, '', 'Client secret value')
  const from = field('From', 'mfrom', m.from, { placeholder: 'fanar@example.com' })
  const list = (label, name, v, help) => h('label', { class: 'f' }, h('span', {}, label), h('input', { type: 'text', name, value: (v || []).join(', '), autocomplete: 'off', spellcheck: 'false', placeholder: 'noc@example.com, team@example.com' }), help && h('span', { class: 'help' }, help))
  const to = list('Send alerts to', 'mto', m.to), escl = list('Also send escalations to', 'mesc', m.escalate, 'Only when an outage escalates.'), reps = list('Send the weekly report to', 'mrep', m.reports, 'Empty: the same people as alerts.')
  const split = el => el.querySelector('input').value.split(/[,;\s]+/).filter(Boolean)
  const body = on => ({ on, host: host.querySelector('input').value.trim(), port: +port.querySelector('input').value || 0, security: sec.value, auth: auth.value,
    user: user.querySelector('input').value.trim(), password: pass.value, tenant: tenant.querySelector('input').value.trim(), clientId: client.querySelector('input').value.trim(), secret: csec.value,
    from: from.querySelector('input').value.trim(), to: split(to), escalate: split(escl), reports: split(reps) })
  const on = h('input', { type: 'checkbox', checked: !!m.on, onchange: e => save('email', body(e.target.checked), e.target.checked ? 'Email alerts on' : 'Email alerts off') })
  const pw = h('div', { class: 'two' }, user, h('label', { class: 'f' }, h('span', {}, 'Password'), pass))
  const oa = h('div', {}, h('div', { class: 'two' }, tenant, client), h('label', { class: 'f' }, h('span', {}, 'Client secret'), csec),
    h('p', { class: 'help' }, 'In Entra ID, register an app, add the Office 365 Exchange Online permission SMTP.SendAsApp, grant admin consent, and allow the app to send as the From mailbox in Exchange. Fanar asks Microsoft for a token and signs in with it.'))
  function show() { pw.hidden = auth.value !== 'password'; oa.hidden = auth.value !== 'oauth' }
  show()
  box.append(
    h('h4', {}, 'Email', m.on ? h('span', { class: 'saved' }, 'on') : m.host ? h('span', { class: 'saved' }, 'saved, off') : h('span', { class: 'dim' }, 'not set up')),
    h('p', { class: 'help', style: 'margin-top:0' }, 'For Microsoft 365, the simplest way is a relay connector that accepts mail from this server\'s address: no password. Microsoft turns off password sign-in to SMTP (basic auth) by default from the end of December 2026, so use the relay or the Microsoft 365 app sign-in rather than a password.'),
    h('div', { class: 'two' }, host, h('div', { class: 'two' }, port, h('label', { class: 'f' }, h('span', {}, 'Security'), sec))),
    h('label', { class: 'f' }, h('span', {}, 'Sign-in'), auth), pw, oa,
    h('div', { class: 'two' }, from, to), h('div', { class: 'two' }, escl, reps),
    h('label', { class: 'ck' }, on, 'Send alerts by email'),
    h('div', { class: 'row', style: 'margin-top:8px' }, btn('Save', () => save('email', body(on.checked || !m.host), 'Email saved'), 'main'),
      m.host && m.to?.length ? btn('Send test email', () => test('email', 'the mailbox')) : '', m.host ? btn('Remove', () => forget('email', 'email', 'settings'), 'warnout') : ''),
    last(m.last))
  return box
}

// ---------- Wazuh ----------

export async function wazuhCard(card) {
  const box = card('Wazuh and syslog', 'Fanar can send its events and its audit log as syslog lines, each holding JSON, to a Wazuh manager or any syslog server. Nothing secret is ever in them.')
  let v
  try { v = await api('GET', 'forward') } catch { box.append(h('p', { class: 'dim' }, 'Could not read the settings.')); return box }
  const host = h('input', { type: 'text', name: 'fhost', value: v.host || '', placeholder: '198.51.100.20', spellcheck: 'false', autocomplete: 'off' })
  const port = h('input', { type: 'number', name: 'fport', min: 1, max: 65535, value: v.port || 514 })
  const proto = h('select', { name: 'fproto' }, [['udp', 'UDP'], ['tcp', 'TCP']].map(([p, t]) => h('option', { value: p, selected: (v.proto || 'udp') === p }, t)))
  const evs = h('input', { type: 'checkbox', checked: !v.host || !!v.events }), aud = h('input', { type: 'checkbox', checked: !!v.audit })
  const on = h('input', { type: 'checkbox', checked: !!v.on })
  const redraw = async () => { const n = await wazuhCard(card); box.replaceWith(n) }
  const save = async (msg) => {
    try { await api('PUT', 'forward', { on: on.checked, host: host.value.trim(), port: +port.value || 514, proto: proto.value, events: evs.checked, audit: aud.checked }); toast(msg); redraw() } catch (e) { toast(e.message) }
  }
  const last = v.last?.t ? h('p', { class: 'last' + (v.last.ok ? ' dim' : ' bad') }, v.last.ok ? `Last line sent ${when(v.last.t)}. ${many(v.last.n, 'line')} since Fanar started.` : `Last try at ${when(v.last.t)} failed. ${v.last.error}`) : ''
  box.append(
    h('div', { class: 'two' }, h('label', { class: 'f' }, h('span', {}, 'Server'), host), h('div', { class: 'two' }, h('label', { class: 'f' }, h('span', {}, 'Port'), port), h('label', { class: 'f' }, h('span', {}, 'Protocol'), proto))),
    h('label', { class: 'ck' }, evs, h('span', {}, 'Events', h('span', { class: 'help', style: 'margin-top:0' }, 'Devices down and up, ISP links, renewals, maintenance, acknowledgements and escalations.'))),
    S.mode === 'server' ? h('label', { class: 'ck' }, aud, h('span', {}, 'Audit log', h('span', { class: 'help', style: 'margin-top:0' }, 'Sign-ins, failed sign-ins, lockouts and every change, with who and from where.'))) : '',
    h('label', { class: 'ck' }, on, 'Send to this server'),
    h('div', { class: 'row', style: 'margin-top:8px' }, btn('Save', () => save(on.checked ? 'Sending to syslog' : 'Syslog saved'), 'main'),
      v.host ? btn('Send a test line', async () => { try { await api('POST', 'forward/test'); toast('Sent. In Wazuh, look for "Test line from Fanar" in the archives or with wazuh-logtest.'); redraw() } catch (e) { toast(e.message); redraw() } }) : ''),
    last,
    h('p', { class: 'dim small', style: 'margin-top:12px' }, 'On the Wazuh manager, add a syslog listener for this server\'s address in ossec.conf, then copy fanar_decoders.xml and fanar_rules.xml from the docs/wazuh folder of Fanar\'s source to its decoders and rules folders. The README has the steps.'))
  return box
}
