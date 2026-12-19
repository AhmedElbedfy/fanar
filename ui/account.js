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
  field('Name', { name: 'name', autocomplete: 'username' }),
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
  field('Setup code', { name: 'code', autocomplete: 'off' }, 'It is in setup-code.txt in Fanar\'s data folder on the server.'),
  field('Your name', { name: 'name', autocomplete: 'username' }, '2 to 40 letters, digits, dots or dashes.'),
  field('Password', { name: 'password', type: 'password', autocomplete: 'new-password' }, 'At least 12 characters. A few words with spaces is easy to remember.'),
  field('Password again', { name: 'again', type: 'password', autocomplete: 'new-password' }),
  note(), h('button', { class: 'btn main', type: 'submit' }, 'Create the admin account'))
  screen('Set up Fanar', 'This server has no accounts yet. The first one is the admin.', form)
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
        h('td', { dir: 'auto' }, u.name, u.locked ? h('b', { class: 'tag bad' }, ' locked') : '', u.mustChange ? h('span', { class: 'tag' }, ' temporary password') : ''),
        h('td', {}, h('select', { 'aria-label': `Role of ${u.name}`, onchange: e => change(u, { role: e.target.value }, `${u.name} is now ${ROLES[e.target.value].split(':')[0]}.`) }, roleOptions(u.role))),
        h('td', {}, u.twoStep ? 'On' : 'Off'),
        h('td', {}, u.lastLogin ? at(u.lastLogin) : 'Never'),
        h('td', { class: 'acts' },
          u.locked ? btn('Unlock', () => change(u, { unlock: true }, `${u.name} is unlocked.`)) : '',
          btn('Reset password', () => resetPassword(u, change)),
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
    h('div', { class: 'two' }, field('Name', { name: 'name' }), h('label', { class: 'f' }, h('span', {}, 'Role'), h('select', { name: 'role' }, h('option', { value: 'viewer' }, 'Viewer: looks, and asks for a check now'), h('option', { value: 'operator' }, 'Operator: also edits the map and maintenance'), h('option', { value: 'admin' }, 'Admin: changes everything')), h('span', { class: 'help' }, 'Start new people as Viewer, and change it here any time.'))),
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
  sec.querySelector('.secbox').replaceChildren(
    h('label', { class: 'ck' }, h('input', { type: 'checkbox', checked: v.require2FA, onchange: async e => {
      try { set(await api('PUT', 'security', { require2FA: e.target.checked })) } catch (err) { e.target.checked = !e.target.checked; toast(err.message) }
    } }), h('span', {}, 'Everyone must use two-step login', h('span', { class: 'help', style: 'margin-top:0' }, 'People without it set it up the next time they sign in.'))),
    h('label', { class: 'ck soon' }, h('input', { type: 'checkbox', disabled: true }), h('span', {}, 'Sign in with Active Directory (LDAP)', h('span', { class: 'help', style: 'margin-top:0' }, v.ldap?.note || 'Coming in a later version.'))),
    h('p', { class: 'help' }, `Fixed rules: passwords of 12 characters or more, hashed with Argon2id. ${many(5, 'wrong try', 'wrong tries')} lock an account for 15 minutes. A session ends after 30 minutes without use, and after 12 hours in any case.`))
}

async function loadAudit(log) {
  const box = log.querySelector('.auditbox')
  let all
  try { all = (await api('GET', 'audit')).reverse() } catch (err) { box.textContent = err.message; return }
  let n = 15
  const words = { login: 'Signed in', 'login-failed': 'Sign-in failed', 'login-slowed': 'Too many tries', locked: 'Account locked', logout: 'Signed out', setup: 'First admin created', 'setup-code': 'Setup code written', 'user-add': 'Account added', 'user-change': 'Account changed', 'user-delete': 'Account removed', 'require-two-step': 'Two-step rule', 'password-change': 'Changed own password', 'two-step-on': 'Turned on two-step', 'two-step-off': 'Turned off two-step', denied: 'Refused (not an admin)', change: 'Change', start: 'Fanar started', stop: 'Fanar stopped' }
  const draw = () => box.replaceChildren(all.length ? h('div', { class: 'scroll' }, h('table', { class: 'audit' }, h('tbody', {}, all.slice(0, n).map(e => h('tr', { class: e.ok ? '' : 'bad' },
    h('td', {}, at(e.t)), h('td', { dir: 'auto' }, e.user || ''), h('td', {}, words[e.action] || e.action), h('td', { class: 'dim', dir: 'auto' }, e.detail || ''), h('td', { class: 'dim' }, e.ip || '')))))) : h('p', { class: 'dim' }, 'Nothing yet.'),
  all.length > n ? btn('Show more', () => { n += 50; draw() }) : '')
  draw()
}
