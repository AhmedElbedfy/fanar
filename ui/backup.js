// Configuration backups, for admins only: the logins Fanar uses over SSH, the
// part of each device's panel and Edit form, and the versions with what
// changed between them. Secrets come masked from the server; only Download
// gives the file as the device printed it.
import { S, h, $, btn, many, toast, api, dialog, when, dayName, clock, title, dev } from './util.js'

export const isAdmin = () => S.mode !== 'server' || S.me?.role === 'admin'
let view = null, got = 0
export async function loadBackups(force) {
  if (!isAdmin()) return null
  if (force || Date.now() - got > 5000) { try { view = await api('GET', 'backup'); got = Date.now() } catch (e) { view = { error: e.message, logins: [], devices: [] } } }
  return view
}
const KINDS = [['fortigate', 'FortiGate: show'], ['cisco', 'Cisco IOS: show running-config']]
const devOf = id => view?.devices.find(x => x.id === id)

// ---------- Settings: the logins ----------

export function backupCard(card, s, change) {
  const box = card('Configuration backups', `Each night at ${String(s.backupHour).padStart(2, '0')}:00, Fanar signs in over SSH to the devices you choose, with a read-only login, and saves the configuration when it changed. Only admins can see them.`)
  const draw = async force => {
    const v = await loadBackups(force)
    if (!v) return
    const hour = h('select', { 'aria-label': 'Hour', onchange: e => change(() => { s.backupHour = +e.target.value }) }, [...Array(24).keys()].map(n => h('option', { value: n, selected: s.backupHour === n }, `${String(n).padStart(2, '0')}:00`)))
    const on = v.devices.filter(d => d.on).length
    box.replaceChildren(box.firstChild, box.children[1],
      v.error ? h('p', { class: 'bad' }, v.error) : '',
      h('div', { class: 'two', style: 'margin-top:8px' }, h('label', { class: 'f' }, h('span', {}, 'Every night at'), hour, h('span', { class: 'help' }, on ? `${many(on, 'device')} backed up.` : 'Turn it on for a device in its Edit form.'))),
      h('h4', { class: 'rh' }, 'Logins'),
      v.logins.length ? v.logins.map(l => h('div', { class: 'alertsvc' },
        h('h4', {}, l.name, h('span', { class: 'dim' }, `${l.user} · ${[l.key && 'Fanar\'s key', l.password && 'password'].filter(Boolean).join(' and ')} · ${l.used ? many(l.used, 'device') : 'not used yet'}`)),
        l.public ? [h('p', { class: 'help', style: 'margin-top:4px' }, 'Put this public key on the device for this user. It is not secret.'), h('pre', { class: 'pub' }, l.public), btn('Copy the key', () => navigator.clipboard.writeText(l.public).then(() => toast('Copied')))] : '',
        h('div', { class: 'row', style: 'margin-top:8px' }, btn('Change', () => loginDialog(l, draw)), btn('Remove', () => dialog(`Remove the login ${l.name}?`, [h('p', {}, 'Fanar deletes its password and key, and stops backing up the devices that use it. The saved versions stay.')],
          [btn('Cancel', () => $('#dlg').close()), btn('Remove', async () => { $('#dlg').close(); try { await api('PUT', 'backup/login', { id: l.id, forget: true }); toast('Login removed'); draw(true) } catch (e) { toast(e.message) } }, 'warnout')], 460), 'warnout')))) : h('p', { class: 'dim' }, 'No login yet.'),
      h('div', { class: 'row', style: 'margin-top:10px' }, btn('Add a login', () => loginDialog(null, draw), '', 'plus'), btn('How to make a read-only login', setupHelp, '', 'help')))
  }
  draw()
  return box
}

function loginDialog(l, done) {
  const name = h('input', { type: 'text', value: l?.name || 'Branch firewalls', dir: 'auto' }), user = h('input', { type: 'text', value: l?.user || 'fanar-backup', spellcheck: 'false', autocomplete: 'off' })
  const pw = h('input', { type: 'password', autocomplete: 'new-password', placeholder: l?.password ? 'Saved. Leave empty to keep it.' : 'Only if you do not use a key' })
  const key = h('input', { type: 'checkbox', checked: !l || !l.key ? !l : false })
  const nopw = h('input', { type: 'checkbox' })
  dialog(l ? `Change ${l.name}` : 'Add a login', [
    h('div', { class: 'two' }, h('label', { class: 'f' }, h('span', {}, 'Name'), name), h('label', { class: 'f' }, h('span', {}, 'User name on the devices'), user)),
    h('label', { class: 'ck' }, key, h('span', {}, l?.key ? 'Make a new key (the old one stops working)' : 'Let Fanar make its own key (best)', h('span', { class: 'help', style: 'margin-top:0' }, 'The device never learns a secret it could reuse. You put the public key on the device.'))),
    h('label', { class: 'f' }, h('span', {}, 'Password'), pw),
    l?.password ? h('label', { class: 'ck' }, nopw, 'Remove the saved password') : '',
    h('p', { class: 'help' }, 'The password and key are kept in backup.json, sealed with Windows DPAPI, and never shown again.')],
  [btn('Cancel', () => $('#dlg').close()), btn('Save', async () => {
    try { await api('PUT', 'backup/login', { id: l?.id || '', name: name.value, user: user.value.trim(), password: pw.value, newKey: key.checked, noPassword: nopw.checked }); $('#dlg').close(); toast('Login saved'); done(true) } catch (e) { toast(e.message) }
  }, 'main')], 520)
}

function setupHelp() {
  const code = t => h('pre', { class: 'pub' }, t)
  dialog('A read-only login for backups', [
    h('p', {}, 'Fanar only types show commands. Give it a login that can read the configuration and nothing else, allowed only from the server that runs Fanar.'),
    h('h4', { class: 'rh' }, 'FortiGate'),
    code('config system accprofile\n    edit "fanar-read"\n        set secfabgrp read\n        set ftviewgrp read\n        set authgrp read\n        set sysgrp read\n        set netgrp read\n        set loggrp read\n        set fwgrp read\n        set vpngrp read\n        set utmgrp read\n        set wifi read\n    next\nend\nconfig system admin\n    edit "fanar-backup"\n        set accprofile "fanar-read"\n        set trusthost1 <Fanar server IP> 255.255.255.255\n        set ssh-public-key1 "<the public key from Fanar>"\n        set password <a long random password>\n    next\nend'),
    h('p', { class: 'help' }, 'With a read-only profile, the device shows secrets as ENC values only. Fanar masks them again in the window.'),
    h('h4', { class: 'rh' }, 'Cisco IOS'),
    code('aaa new-model\naaa authorization exec default local\nparser view FANAR-READ\n secret <a long random secret>\n commands exec include terminal length\n commands exec include terminal width\n commands exec include show running-config\n!\nusername fanar-backup view FANAR-READ secret <a long random password>\nip ssh pubkey-chain\n username fanar-backup\n  key-string\n   <the public key from Fanar>\n  exit\n!\nip access-list standard FANAR-SSH\n permit <Fanar server IP>\n permit <your admin network> <wildcard>\nline vty 0 15\n access-class FANAR-SSH in\n transport input ssh'),
    h('p', { class: 'help' }, 'access-class applies to every SSH session on those lines, so keep your own admin network in FANAR-SSH, or add the Fanar server to the list your lines already use. Otherwise you lock yourself out of SSH. aaa new-model changes how every line signs in, so make this change in a maintenance window with a console session open. Creating a parser view needs the root view: enable view first.'),
    h('p', { class: 'help' }, 'Test it by signing in as that user and typing the commands. Then press Back up now in the device\'s panel. The first backup saves the device\'s SSH key; if it changes later, Fanar stops and tells you.')],
  [btn('Got it', () => $('#dlg').close(), 'main')], 640)
}

// ---------- Edit: turn it on for a device ----------

export function backupForm(d, field) {
  const box = h('div', { class: 'sec' }, h('h3', {}, 'Configuration backup'))
  if (!isAdmin()) return ''
  loadBackups().then(v => {
    if (!v || v.error) { box.append(h('p', { class: 'dim small' }, v?.error || '')); return }
    const c = devOf(d.id) || { on: false, kind: d.type === 'firewall' ? 'fortigate' : 'cisco', port: 22, login: v.logins[0]?.id || '' }
    if (!v.logins.length) { box.append(h('p', { class: 'dim small' }, 'Add a login in Settings, under Configuration backups, first.')); return }
    const on = h('input', { type: 'checkbox', checked: c.on }), kind = h('select', {}, KINDS.map(([k, t]) => h('option', { value: k, selected: c.kind === k }, t)))
    const login = h('select', {}, v.logins.map(l => h('option', { value: l.id, selected: c.login === l.id }, `${l.name} (${l.user})`)))
    const port = h('input', { type: 'number', min: 1, max: 65535, value: c.port || 22 })
    const save = async () => { try { view = await api('PUT', 'backup/device', { id: d.id, on: on.checked, kind: kind.value, login: login.value, port: +port.value || 22 }); toast(on.checked ? 'Backups on for ' + title(d) : 'Backups off for ' + title(d)) } catch (e) { toast(e.message) } }
    for (const el of [on, kind, login, port]) el.addEventListener('change', save)
    box.append(h('label', { class: 'ck' }, on, 'Back up its configuration every night'),
      h('div', { class: 'two' }, field('Device', kind), field('Login', login)), field('SSH port', port),
      h('span', { class: 'help' }, d.addr ? `Over SSH to ${d.addr}. Press Back up now in its panel once, to save its SSH key.` : 'It needs an address first.'))
  })
  return box
}

// ---------- The device panel ----------

export async function backupPanel(d) {
  const box = $('#p-bak')
  if (!box) return
  const v = await loadBackups(true)
  if (S.sel.kind !== 'dev' || [...S.sel.ids][0] !== d.id) return
  const c = v && devOf(d.id)
  box.hidden = !c
  if (!c) return
  const l = c.last || {}
  const state = c.busy ? h('p', { class: 'dim' }, 'Backing up now…') : !l.t ? h('p', { class: 'dim' }, c.on ? 'Not backed up yet.' : 'Backups are off.') : l.ok
    ? h('p', {}, `Last backup ${when(l.t)}: ${l.changed ? `changed, ${l.added} lines added and ${l.removed} removed` : 'no change'}.`)
    : h('p', { class: 'bad' }, `Last try ${when(l.t)} failed: ${l.error}.`)
  const keyChanged = !l.ok && /SSH key changed/.test(l.error || '')
  box.replaceChildren(h('h3', {}, 'Configuration backup'), state,
    h('p', { class: 'dim small' }, `${many(c.versions, 'version')} saved${c.newest ? `, newest ${when(c.newest)}` : ''}.${c.hostKey ? ` SSH key ${c.hostKey.slice(0, 22)}…` : ''}`),
    h('div', { class: 'row', style: 'margin-top:8px' }, btn('Back up now', () => run(d)), c.versions ? btn('Versions', () => versions(d)) : '',
      keyChanged ? btn('Trust its new key', () => dialog('Trust the new SSH key?', [h('p', {}, `Only if ${title(d)} was replaced or reinstalled. Otherwise another machine may be answering at its address, and Fanar would send it the login.`)],
        [btn('Cancel', () => $('#dlg').close()), btn('Trust and back up', async () => { $('#dlg').close(); try { await api('POST', 'backup/trust', { id: d.id }); run(d) } catch (e) { toast(e.message) } }, 'warnout')], 480), 'warnout') : ''))
}

async function run(d) {
  try { view = await api('POST', 'backup/run', { id: d.id }); got = Date.now(); toast('Backing up ' + title(d)) } catch (e) { return toast(e.message) }
  backupPanel(d)
  const poll = async n => { await new Promise(r => setTimeout(r, 2000)); const v = await loadBackups(true); if (devOf(d.id)?.busy && n < 90) return poll(n + 1); if (S.sel.ids.has(d.id)) backupPanel(d); const l = devOf(d.id)?.last; toast(l?.ok ? `${title(d)} backed up${l.changed ? ', with changes' : ', no change'}` : `Backup of ${title(d)} failed`) }
  poll(0)
}

// ---------- Versions and what changed ----------

async function versions(d, pick) {
  let list
  try { list = await api('GET', `backup/versions?id=${encodeURIComponent(d.id)}`) } catch (e) { return toast(e.message) }
  if (!list.length) return toast('No versions yet.')
  const cur = pick ?? list[0].t, i = list.findIndex(v => v.t === cur), before = list[i + 1]
  const out = h('div', { class: 'cfgview' }, h('p', { class: 'dim' }, 'Loading…'))
  const show = async mode => {
    try {
      if (mode === 'diff' && before) {
        const lines = await api('GET', `backup/diff?id=${encodeURIComponent(d.id)}&a=${before.t}&b=${cur}`)
        out.replaceChildren(lines.length ? h('pre', { class: 'diff' }, lines.map(l => l.op === '…' ? h('span', { class: 'gap' }, '⋯') : h('span', { class: l.op === '+' ? 'add' : l.op === '-' ? 'del' : '' }, `${l.op} ${l.text}`))) : h('p', { class: 'dim' }, 'Nothing changed.'))
      } else {
        const v = await api('GET', `backup/text?id=${encodeURIComponent(d.id)}&t=${cur}`)
        out.replaceChildren(h('pre', { class: 'cfg' }, v.text))
      }
    } catch (e) { out.replaceChildren(h('p', { class: 'bad' }, e.message)) }
  }
  const stamp = t => `${dayName(t)}, ${clock(t)}`
  dialog(`${title(d)}: configuration`, [
    h('div', { class: 'cfgsplit' },
      h('div', { class: 'vlist' }, list.map(v => h('button', { type: 'button', class: v.t === cur ? 'on' : '', onclick: () => versions(d, v.t) }, h('b', {}, stamp(v.t)), h('span', { class: 'dim' }, v === list[list.length - 1] ? `${v.lines} lines, the first` : `+${v.added} −${v.removed}`)))),
      h('div', {}, h('div', { class: 'seg', role: 'group', style: 'margin-bottom:8px' }, before ? h('button', { type: 'button', 'aria-pressed': 'true', onclick: e => { e.currentTarget.parentNode.querySelectorAll('button').forEach(b => b.setAttribute('aria-pressed', String(b === e.currentTarget))); show('diff') } }, 'What changed') : '',
        h('button', { type: 'button', 'aria-pressed': String(!before), onclick: e => { e.currentTarget.parentNode.querySelectorAll('button').forEach(b => b.setAttribute('aria-pressed', String(b === e.currentTarget))); show('text') } }, 'Whole configuration')), out))],
  [h('span', { class: 'dim' }, 'Passwords and keys are masked here.'), h('a', { class: 'btn', href: `/api/backup/raw?id=${encodeURIComponent(d.id)}&t=${cur}`, download: '' }, 'Download, with secrets'), btn('Close', () => $('#dlg').close(), 'main')], 1000)
  show(before ? 'diff' : 'text')
}
