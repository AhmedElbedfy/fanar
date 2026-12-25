// Server mode: signing in, your own account, and (for admins) people,
// security and the audit log. In PC mode none of this shows.
import { S, h, icon, btn, api, toast, many } from './util.js'

// What each role can do, in the words the window uses.
const ROLES = {
  admin: 'an admin: you can change everything, including accounts, settings and keys',
  operator: 'an operator: you can edit the map, start and end maintenance, and ask for a check now',
  viewer: 'a viewer: you can look at everything and ask for a check now',
}
const roleOptions = sel => [['admin', 'Admin'], ['operator', 'Operator'], ['viewer', 'Viewer']].map(([v, t]) => h('option', { value: v, selected: v === sel }, t))

const at = t => new Date(t * 1000).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })

const field = (label, attrs, help) => h('label', { class: 'f' }, h('span', {}, label), h('input', { type: 'text', autocomplete: 'off', spellcheck: 'false', ...attrs }), help ? h('span', { class: 'help' }, help) : '')
const val = (form, name) => form.querySelector(`[name="${name}"]`)?.value ?? ''
const note = () => h('p', { class: 'err', role: 'alert', 'aria-live': 'polite' })
const say = (form, text) => { form.querySelector('.err').textContent = text || '' }

// session asks which mode Fanar is in and who is signed in.
export async function session() {
  const v = await api('GET', 'session')
  S.mode = v.mode
  S.me = v.me
  S.csrf = v.me?.csrf || ''
  return v
}

// The screen shown instead of the map until someone signs in.
function screen(titleText, lead, form) {
  document.querySelector('#login')?.remove()
  const el = h('main', { id: 'login', 'aria-label': titleText },
    h('div', { class: 'loginbox' }, h('div', { class: 'brand' }, h('img', { src: 'icon.svg', alt: '', width: 40, height: 40 }), h('b', {}, 'Fanar')),
      h('h1', {}, titleText), lead && h('p', { class: 'dim' }, lead), form))
  document.body.append(el)
  document.body.dataset.signin = '1'
  el.querySelector('input')?.focus()
}

export function signIn(ses) {
  if (ses.needsSetup) return setup()
  const code = field('Code from your authenticator app', { name: 'code', inputmode: 'numeric', autocomplete: 'one-time-code', maxlength: 7, pattern: '[0-9 ]*' })
  code.hidden = true
  const form = h('form', { onsubmit: async e => {
    e.preventDefault()
    say(form, '')
    try {
      await api('POST', 'login', { name: val(form, 'name'), password: val(form, 'password'), code: val(form, 'code') })
      location.reload()
    } catch (err) {
      if (err.body?.needCode) { code.hidden = false; code.querySelector('input').focus(); say(form, err.message) }
      else say(form, err.message)
    }
  } },
  field('Name', { name: 'name', autocomplete: 'username' }, 'Your Fanar name, or your Windows name if your admin turned on Active Directory sign-in.'),
  field('Password', { name: 'password', type: 'password', autocomplete: 'current-password' }),
  code, note(), h('button', { class: 'btn main', type: 'submit' }, 'Sign in'))
  screen('Sign in to Fanar', 'Fanar on this server watches the office network. Ask an admin for an account.', form)
}

function setup() {
  const form = h('form', { onsubmit: async e => {
    e.preventDefault()
    if (val(form, 'password') !== val(form, 'again')) return say(form, 'The two passwords are not the same.')
    try {
      await api('POST', 'setup', { code: val(form, 'code'), name: val(form, 'name'), password: val(form, 'password') })
      location.reload()
    } catch (err) { say(form, err.message) }
  } },
  field('Setup code', { name: 'code', autocomplete: 'off' }, 'On the server, an administrator sees it in Start > Fanar server setup (or with fanar setup-info), with the certificate fingerprint to check. It is also in setup-code.txt in Fanar\'s data folder.'),
  field('Admin name', { name: 'name', autocomplete: 'username' }, 'Any name you like, such as your own or netadmin: 2 to 40 letters, digits, dots or dashes. You can rename it later.'),
  field('Password', { name: 'password', type: 'password', autocomplete: 'new-password' }, 'At least 12 characters. A few words with spaces is easy to remember.'),
  field('Password again', { name: 'again', type: 'password', autocomplete: 'new-password' }),
  note(), h('button', { class: 'btn main', type: 'submit' }, 'Create the admin account'))
  screen('Set up Fanar', 'This server has no accounts yet. The first one is an admin. You can add more admins later in Settings.', form)
}

// firstSteps is shown when an account must change its password or set up
// two-step login before anything else.
export function firstSteps(me) {
  if (me.mustChange) {
    const form = passwordForm(() => location.reload())
    return screen('Choose your own password', 'An admin gave you a temporary password. Choose your own to go on.', form)
  }
  screen('Set up two-step login', 'An admin asks everyone to use an authenticator app, such as Microsoft Authenticator or Google Authenticator.', twoStepForm(() => location.reload()))
}

function passwordForm(done) {
  const form = h('form', { onsubmit: async e => {
    e.preventDefault()
    if (val(form, 'new') !== val(form, 'again')) return say(form, 'The two new passwords are not the same.')
    try {
      const v = await api('POST', 'me/password', { old: val(form, 'old'), new: val(form, 'new') })
      S.csrf = v.me?.csrf || S.csrf
      done()
    } catch (err) { say(form, err.message) }
  } },
  field('Current password', { name: 'old', type: 'password', autocomplete: 'current-password' }),
  field('New password', { name: 'new', type: 'password', autocomplete: 'new-password' }, 'At least 12 characters. Your other sessions are signed out.'),
  field('New password again', { name: 'again', type: 'password', autocomplete: 'new-password' }),
  note(), h('button', { class: 'btn main', type: 'submit' }, 'Change password'))
  return form
}

function twoStepForm(done) {
  const box = h('div', {}, btn('Show the key for my app', async () => {
    try {
      const v = await api('POST', 'me/totp/start')
      const form = h('form', { onsubmit: async e => {
        e.preventDefault()
        try { await api('POST', 'me/totp/confirm', { code: val(form, 'code') }); done() } catch (err) { say(form, err.message) }
      } },
      h('ol', { class: 'steps' },
        h('li', {}, 'In your authenticator app, add an account and choose to enter a key.'),
        h('li', {}, 'Name it Fanar and type this key: ', h('code', { class: 'key' }, v.secret.match(/.{1,4}/g).join(' '))),
        h('li', {}, 'On a phone, you can tap ', h('a', { href: v.uri }, 'this link'), ' instead.')),
      field('The 6-digit code your app shows now', { name: 'code', inputmode: 'numeric', autocomplete: 'one-time-code', maxlength: 7 }),
      note(), h('button', { class: 'btn main', type: 'submit' }, 'Turn on two-step login'))
      box.replaceChildren(form)
      form.querySelector('input').focus()
    } catch (err) { toast(err.message) }
  }, 'main'))
  return box
}

// ---------- Settings cards ----------

export async function signOut() {
  await api('POST', 'logout').catch(() => {})
  location.reload()
}

// accountCards returns the settings cards for server mode.
export function accountCards(card) {
  if (S.mode !== 'server' || !S.me) return []
  const me = S.me
  const mine = card('Your account', `You are signed in as ${me.name}, ${ROLES[me.role] || me.role}.`,
    h('div', { class: 'row', style: 'margin-top:10px' },
      btn('Change password', () => openIn(mine, passwordForm(() => { toast('Password changed. Your other sessions are signed out.'); S.on.reload() }))),
      me.twoStep ? btn('Turn off two-step login', () => openIn(mine, offForm())) : btn('Set up two-step login', () => openIn(mine, twoStepForm(async () => { toast('Two-step login is on.'); await session(); S.on.reload() }))),
      btn('Sign out', signOut, '', 'x')),
    h('p', { class: 'help' }, me.twoStep ? 'Two-step login is on: you sign in with your password and a code from your app.' : 'Two-step login is off. With it on, a stolen password alone is not enough.'))
  if (me.role !== 'admin') return [mine]
  const people = card('People', 'Accounts that can open Fanar on this server.', h('div', { class: 'people' }, h('p', { class: 'dim' }, 'Loading…')))
  const sec = card('Security', 'Rules for every account.', h('div', { class: 'secbox' }))
  const log = card('Audit log', 'Sign-ins, failures, locks, and every change, newest first. It is also in audit.jsonl in the data folder, and can go to a syslog server (see server.json).', h('div', { class: 'auditbox' }))
  loadPeople(people, sec)
  loadAudit(log)
  return [mine, people, sec, log]
}

function openIn(cardEl, form) {
  cardEl.querySelector('.inline')?.remove()
  cardEl.append(h('div', { class: 'inline' }, form))
  cardEl.querySelector('.inline input')?.focus()
}

function offForm() {
  const form = h('form', { onsubmit: async e => {
    e.preventDefault()
    try { await api('POST', 'me/totp/off', { password: val(form, 'password') }); toast('Two-step login is off.'); await session(); S.on.reload() } catch (err) { say(form, err.message) }
  } }, field('Your password', { name: 'password', type: 'password', autocomplete: 'current-password' }), note(), h('button', { class: 'btn warnout', type: 'submit' }, 'Turn off two-step login'))
  return form
}

async function loadPeople(people, sec) {
  let v
  try { v = await api('GET', 'users') } catch (err) { people.querySelector('.people').textContent = err.message; return }
  const box = people.querySelector('.people')
  const change = async (u, body, done) => { try { v = await api('PUT', 'users/' + u.id, body); toast(done); draw() } catch (err) { toast(err.message) } }
  const draw = () => {
    box.replaceChildren(h('div', { class: 'scroll' }, h('table', { class: 'ppl' },
      h('thead', {}, h('tr', {}, h('th', {}, 'Name'), h('th', {}, 'Role'), h('th', {}, 'Two-step'), h('th', {}, 'Last sign-in'), h('th', {}, ''))),
      h('tbody', {}, v.users.map(u => h('tr', {},
        h('td', { dir: 'auto' }, u.name, u.id === S.me.id ? h('span', { class: 'tag' }, ' you') : '', u.source === 'ldap' ? h('span', { class: 'tag' }, ' directory') : '', u.disabled ? h('b', { class: 'tag bad' }, ' turned off') : '', u.locked ? h('b', { class: 'tag bad' }, ' locked') : '', u.mustChange ? h('span', { class: 'tag' }, ' temporary password') : ''),
        h('td', {}, u.source === 'ldap' ? h('span', { title: 'Set by the directory groups' }, ROLES[u.role]?.split(':')[0].replace(/^an? /, '') || u.role) : h('select', { 'aria-label': `Role of ${u.name}`, onchange: e => change(u, { role: e.target.value }, `${u.name} is now ${ROLES[e.target.value].split(':')[0]}.`) }, roleOptions(u.role))),
        h('td', {}, u.twoStep ? 'On' : 'Off'),
        h('td', {}, u.lastLogin ? at(u.lastLogin) : 'Never'),
        h('td', { class: 'acts' },
          u.locked ? btn('Unlock', () => change(u, { unlock: true }, `${u.name} is unlocked.`)) : '',
          u.source !== 'ldap' ? btn('Rename', () => { const n = prompt(`New name for ${u.name}. They sign in with it from now on; the audit log keeps who they were.`, u.name); if (n && n.trim() !== u.name) change(u, { name: n.trim() }, `${u.name} is now ${n.trim()}.`) }) : '',
          u.source !== 'ldap' ? btn('Reset password', () => resetPassword(u, change)) : '',
          u.id !== S.me.id ? (u.disabled ? btn('Turn on', () => change(u, { disabled: false }, `${u.name} can sign in again.`)) : btn('Turn off', () => { if (confirm(`Turn off ${u.name}? They are signed out at once and can't sign in until you turn them on again.`)) change(u, { disabled: true }, `${u.name} is turned off.`) })) : '',
          u.twoStep ? btn('Reset two-step', () => { if (confirm(`Remove two-step login for ${u.name}? Use this when they lost their phone.`)) change(u, { resetTotp: true }, `Two-step login removed for ${u.name}.`) }) : '',
          u.id !== S.me.id ? btn('Remove', async () => { if (!confirm(`Remove ${u.name}? They are signed out at once.`)) return; try { v = await api('DELETE', 'users/' + u.id); draw() } catch (err) { toast(err.message) } }, 'warnout') : '')))))),
    addForm())
    drawSecurity(sec, v, x => { v = x; draw() })
  }
  const addForm = () => {
    const form = h('form', { class: 'addppl', onsubmit: async e => {
      e.preventDefault()
      try { v = await api('POST', 'users', { name: val(form, 'name'), role: val(form, 'role'), password: val(form, 'password') }); toast('Account added. Give them the password; they can change it in Settings.'); draw() } catch (err) { say(form, err.message) }
    } }, h('h4', {}, 'Add a person'),
    h('div', { class: 'two' }, field('Name', { name: 'name' }), h('label', { class: 'f' }, h('span', {}, 'Role'), h('select', { name: 'role' }, h('option', { value: 'viewer' }, 'Viewer: looks, and asks for a check now'), h('option', { value: 'operator' }, 'Operator: also edits the map and maintenance'), h('option', { value: 'admin' }, 'Admin: changes everything')), h('span', { class: 'help' }, 'Start new people as Viewer, and change it here any time. You can have as many admins as you need.'))),
    field('First password', { name: 'password', type: 'password', autocomplete: 'new-password' }, 'At least 12 characters. Tell it to them in person, not by email.'),
    note(), h('button', { class: 'btn', type: 'submit' }, icon('plus'), 'Add'))
    return form
  }
  draw()
}

function resetPassword(u, change) {
  const pw = prompt(`A new temporary password for ${u.name} (at least 12 characters). They must choose their own when they sign in, and they are signed out now.`)
  if (pw) change(u, { password: pw }, `Password reset for ${u.name}.`)
}

function drawSecurity(sec, v, set) {
  const lk = v.lock || {}
  const lockForm = h('form', { class: 'lockrules', onsubmit: async e => {
    e.preventDefault()
    const n = name => Number(val(lockForm, name))
    try { set(await api('PUT', 'security', { lock: { maxFails: n('maxFails'), lockMinutes: n('lockMinutes'), ipMaxFails: n('ipMaxFails') } })); toast('Lock rules saved.') } catch (err) { say(lockForm, err.message) }
  } },
  h('h4', {}, 'Wrong tries'),
  h('div', { class: 'three' },
    field('Lock an account after', { name: 'maxFails', type: 'number', min: 3, max: 10, value: lk.maxFails }, 'Wrong passwords or codes in a row, 3 to 10.'),
    field('Block an address after', { name: 'ipMaxFails', type: 'number', min: 10, max: 200, value: lk.ipMaxFails }, 'Wrong tries from one computer for any names, 10 to 200.'),
    field('For this many minutes', { name: 'lockMinutes', type: 'number', min: 5, max: 240, value: lk.lockMinutes }, '5 to 240.')),
  h('p', { class: 'help' }, 'This covers local passwords, Active Directory passwords, two-step codes and backup passphrases. The server itself (127.0.0.1) is never blocked, and fanar user unlock NAME on the server ends a lock at once.'),
  note(), h('button', { class: 'btn', type: 'submit' }, 'Save lock rules'))
  const blocks = v.blocks || []
  sec.querySelector('.secbox').replaceChildren(
    h('label', { class: 'ck' }, h('input', { type: 'checkbox', checked: v.require2FA, onchange: async e => {
      try { set(await api('PUT', 'security', { require2FA: e.target.checked })) } catch (err) { e.target.checked = !e.target.checked; toast(err.message) }
    } }), h('span', {}, 'Everyone must use two-step login', h('span', { class: 'help', style: 'margin-top:0' }, 'People without it set it up the next time they sign in. It applies to Active Directory accounts too.'))),
    lockForm,
    blocks.length ? h('div', { class: 'blocks' }, h('p', {}, h('b', {}, many(blocks.length, 'address is', 'addresses are') + ' blocked now: '), blocks.map(b => `${b.ip} until ${at(b.until)}`).join(', ')),
      btn('Unblock all', async () => { try { set(await api('POST', 'security/unblock')); toast('Unblocked.') } catch (err) { toast(err.message) } })) : h('p', { class: 'help' }, 'No address is blocked now.'),
    directoryForm(v.ldap || {}, set),
    h('p', { class: 'help' }, 'Fixed rules: passwords of 12 characters or more, hashed with Argon2id. A session ends after 30 minutes without use, and after 12 hours in any case.'))
}

// directoryForm is the Active Directory (LDAP) sign-in settings. The
// read-only account's password is never sent back to the window.
function directoryForm(d, set) {
  const ck = (name, on, label, help) => h('label', { class: 'ck' }, h('input', { type: 'checkbox', name, checked: !!on }), h('span', {}, label, help ? h('span', { class: 'help', style: 'margin-top:0' }, help) : ''))
  const result = h('p', { class: 'dim', role: 'status', 'aria-live': 'polite' })
  const form = h('form', { class: 'dirform', onsubmit: async e => {
    e.preventDefault()
    say(form, '')
    const body = {
      on: form.querySelector('[name=on]').checked, nested: form.querySelector('[name=nested]').checked,
      host: val(form, 'host'), port: Number(val(form, 'port')) || 0, mode: val(form, 'mode'), ca: val(form, 'ca'),
      baseDN: val(form, 'baseDN'), bindDN: val(form, 'bindDN'), bindPassword: val(form, 'bindPassword'), userAttr: val(form, 'userAttr'),
      adminGroup: val(form, 'adminGroup'), operatorGroup: val(form, 'operatorGroup'), viewerGroup: val(form, 'viewerGroup'),
    }
    try { set(await api('PUT', 'ldap', body)); toast(body.on ? 'Active Directory sign-in is on.' : 'Directory settings saved.') } catch (err) { say(form, err.message) }
  } },
  h('h4', {}, 'Active Directory sign-in'),
  h('p', { class: 'help' }, 'People sign in with their Windows name and password. Their role comes from the groups below; someone in none of them can\'t sign in. Fanar talks to the directory only over LDAPS or StartTLS, checks its certificate, and only reads. Local accounts keep working, and Fanar always keeps one local admin, so a directory that is down never locks you out.'),
  ck('on', d.on, 'Let people sign in with Active Directory'),
  h('div', { class: 'two' },
    field('Domain controller', { name: 'host', value: d.host || '', placeholder: 'dc1.corp.example.com' }, 'Its name as on its certificate, with no ldaps:// in front.'),
    h('label', { class: 'f' }, h('span', {}, 'Connection'), h('select', { name: 'mode' }, h('option', { value: 'ldaps', selected: d.mode !== 'starttls' }, 'LDAPS (port 636)'), h('option', { value: 'starttls', selected: d.mode === 'starttls' }, 'StartTLS (port 389)')), h('span', { class: 'help' }, 'Plain LDAP is not offered: passwords would cross the network readable.'))),
  h('div', { class: 'two' },
    field('Port', { name: 'port', type: 'number', min: 1, max: 65535, value: d.port || '' }, 'Leave empty for 636 or 389.'),
    field('Name attribute', { name: 'userAttr', value: d.userAttr || 'sAMAccountName' }, 'sAMAccountName for Active Directory.')),
  field('Search base', { name: 'baseDN', value: d.baseDN || '', placeholder: 'DC=corp,DC=example,DC=com' }),
  h('div', { class: 'two' },
    field('Read-only account', { name: 'bindDN', value: d.bindDN || '', placeholder: 'CN=fanar-read,OU=Service Accounts,DC=corp,DC=example,DC=com' }, 'A normal domain user with no extra rights is enough.'),
    field('Its password', { name: 'bindPassword', type: 'password', autocomplete: 'new-password', placeholder: d.passwordSet ? 'Saved. Type to change it.' : '' }, 'Sealed with Windows DPAPI on this server, never shown again.')),
  field('Fanar admins group', { name: 'adminGroup', value: d.adminGroup || '', placeholder: 'CN=Fanar Admins,OU=Groups,DC=corp,DC=example,DC=com' }),
  h('div', { class: 'two' },
    field('Fanar operators group', { name: 'operatorGroup', value: d.operatorGroup || '' }),
    field('Fanar viewers group', { name: 'viewerGroup', value: d.viewerGroup || '' })),
  ck('nested', d.nested, 'Count groups inside these groups', 'Active Directory only. Someone in Helpdesk, when Helpdesk is inside Fanar Viewers, signs in as a viewer.'),
  h('label', { class: 'f' }, h('span', {}, 'Certificate authority (optional)'), h('textarea', { name: 'ca', rows: 3, spellcheck: 'false', placeholder: '-----BEGIN CERTIFICATE-----' }, d.ca || ''), h('span', { class: 'help' }, 'Only if Windows on this server doesn\'t already trust your domain controllers\' certificates. Paste your company CA in PEM form.')),
  note(),
  h('div', { class: 'row' }, h('button', { class: 'btn', type: 'submit' }, 'Save'),
    field('Test with a name (optional)', { name: 'testName', placeholder: 'a Windows name' }),
    btn('Test', async () => {
      result.textContent = 'Testing…'
      try { const r = await api('POST', 'ldap/test', { name: val(form, 'testName') }); result.textContent = r.message; result.className = r.ok ? 'dim' : 'err' } catch (err) { result.textContent = err.message; result.className = 'err' }
    })),
  h('p', { class: 'help' }, 'Save first, then test: the test uses the saved settings and needs no one\'s password.'),
  result)
  return form
}

async function loadAudit(log) {
  const box = log.querySelector('.auditbox')
  let all
  try { all = (await api('GET', 'audit')).reverse() } catch (err) { box.textContent = err.message; return }
  let n = 15
  const words = { login: 'Signed in', 'login-failed': 'Sign-in failed', 'login-slowed': 'Too many tries', locked: 'Account locked', logout: 'Signed out', setup: 'First admin created', 'setup-code': 'Setup code written', 'user-add': 'Account added', 'user-change': 'Account changed', 'user-delete': 'Account removed', 'require-two-step': 'Two-step rule', 'password-change': 'Changed own password', 'two-step-on': 'Turned on two-step', 'two-step-off': 'Turned off two-step', denied: 'Refused (not an admin)', change: 'Change', start: 'Fanar started', stop: 'Fanar stopped', 'login-blocked': 'Blocked address tried', 'ip-blocked': 'Address blocked', unblock: 'Addresses unblocked', 'lock-policy': 'Lock rules', 'directory-change': 'Directory settings', 'directory-test': 'Directory test', 'fanar-export': 'Fanar backup made', 'fanar-restore': 'Fanar restore', 'fanar-restore-applied': 'Restore applied' }
  const draw = () => box.replaceChildren(all.length ? h('div', { class: 'scroll' }, h('table', { class: 'audit' }, h('tbody', {}, all.slice(0, n).map(e => h('tr', { class: e.ok ? '' : 'bad' },
    h('td', {}, at(e.t)), h('td', { dir: 'auto' }, e.user || ''), h('td', {}, words[e.action] || e.action), h('td', { class: 'dim', dir: 'auto' }, e.detail || ''), h('td', { class: 'dim' }, e.ip || '')))))) : h('p', { class: 'dim' }, 'Nothing yet.'),
  all.length > n ? btn('Show more', () => { n += 50; draw() }) : '')
  draw()
}
