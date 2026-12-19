// Two admin cards in Settings: the helpdesk status page, and backup and
// restore of Fanar itself.
import { S, h, $, btn, toast, dialog } from './util.js'

// ---------- The status page ----------

export function statusCard(card, s, change) {
  const server = S.mode === 'server', url = location.origin + '/status.html'
  const box = card('Status page for the helpdesk', server
    ? 'A page anyone on the office network can open without signing in, at the address below. It shows each map and whether its devices are up. Never addresses, reasons, notes or settings.'
    : 'In server mode, a page the helpdesk can open without signing in, showing which maps are up. Here, on this PC, the window is already only yours, so there is nothing to turn on.')
  if (!server) return box
  const ck = (label, key, help) => h('label', { class: 'ck' }, h('input', { type: 'checkbox', checked: !!s[key], onchange: e => change(() => { s[key] = e.target.checked }) }), h('span', {}, label, help && h('span', { class: 'help', style: 'margin-top:0' }, help)))
  box.append(ck('Turn on the status page', 'statusOn'),
    s.statusOn ? [ck('List device names under each map', 'statusNames', 'Off: only each map, with how many are down.'),
      h('label', { class: 'f' }, h('span', {}, 'Title'), h('input', { type: 'text', value: s.statusTitle || '', dir: 'auto', maxlength: 60, placeholder: 'Network status', onchange: e => change(() => { s.statusTitle = e.target.value.trim() }) })),
      h('div', { class: 'row', style: 'margin-top:10px' }, h('a', { class: 'btn', href: '/status.html', target: '_blank', rel: 'noreferrer' }, 'Open the status page'), btn('Copy its address', () => navigator.clipboard.writeText(url).then(() => toast('Copied ' + url))))] : '')
  return box
}

// ---------- Backup and restore of Fanar ----------

const post = (path, body) => {
  const headers = { 'Content-Type': 'application/json' }
  if (S.csrf) headers['X-CSRF-Token'] = S.csrf
  return fetch('/api/' + path, { method: 'POST', headers, body: JSON.stringify(body) })
}
const failText = async r => (await r.json().catch(() => null))?.error || 'Fanar did not accept that.'

export function snapshotCard(card) {
  return card('Back up and restore Fanar', 'One file with everything Fanar keeps: maps, settings, accounts, keys, history, notes and configuration backups, encrypted with a passphrase you choose. Use it to move Fanar to another server, or to go back after a mistake.',
    h('div', { class: 'row', style: 'margin-top:10px' }, btn('Make a backup file', exportDialog, '', 'check'), btn('Restore from a file', restoreDialog, 'warnout')),
    h('p', { class: 'help' }, 'The passphrase is never kept. Without it the file can\'t be opened, by anyone, including you. Each backup and restore goes to the audit log.'))
}

function exportDialog() {
  const p1 = h('input', { type: 'password', autocomplete: 'new-password', minlength: 12 }), p2 = h('input', { type: 'password', autocomplete: 'new-password' })
  const go = btn('Make the file', async () => {
    if (p1.value.length < 12) return toast('Use a passphrase of at least 12 characters.')
    if (p1.value !== p2.value) return toast('The two passphrases are not the same.')
    go.disabled = true; go.textContent = 'Making the file…'
    try {
      const r = await post('snapshot/export', { passphrase: p1.value })
      if (!r.ok) throw new Error(await failText(r))
      const name = /filename="([^"]+)"/.exec(r.headers.get('Content-Disposition') || '')?.[1] || 'fanar-backup.fanarbak'
      const a = h('a', { href: URL.createObjectURL(await r.blob()), download: name })
      a.click(); setTimeout(() => URL.revokeObjectURL(a.href), 10000)
      $('#dlg').close(); toast('Backup file saved: ' + name)
    } catch (e) { toast(e.message); go.disabled = false; go.textContent = 'Make the file' }
  }, 'main')
  dialog('Make a backup file', [
    h('p', { style: 'margin-bottom:10px' }, 'The file holds every key Fanar keeps (Telegram, email, SNMP, backup logins), so they work again on another server. The passphrase is what protects them: use a long one, and keep it in your password manager.'),
    h('div', { class: 'two' }, h('label', { class: 'f' }, h('span', {}, 'Passphrase'), p1, h('span', { class: 'help' }, 'At least 12 characters. A few words work well.')), h('label', { class: 'f' }, h('span', {}, 'Again'), p2))],
  [btn('Cancel', () => $('#dlg').close()), go], 560)
  p1.focus?.()
}

function restoreDialog() {
  const file = h('input', { type: 'file', accept: '.fanarbak' }), pass = h('input', { type: 'password', autocomplete: 'off' })
  const sure = h('input', { type: 'checkbox' })
  const go = btn('Restore', async () => {
    const f = file.files[0]
    if (!f) return toast('Pick the backup file.')
    if (!sure.checked) return toast('Tick the box to say you want to replace everything.')
    if (f.size > 256 << 20) return toast('A backup can be up to 256 MB.')
    go.disabled = true; go.textContent = 'Checking the file…'
    try {
      const data = await new Promise((ok, no) => { const r = new FileReader(); r.onload = () => ok(r.result); r.onerror = no; r.readAsDataURL(f) })
      const r = await post('snapshot/restore', { passphrase: pass.value, data })
      if (!r.ok) throw new Error(await failText(r))
      const v = await r.json()
      dialog('Restore ready', [h('p', {}, `The backup of ${new Date(v.made * 1000).toLocaleString('en-GB')} from ${v.host || 'another PC'} (Fanar ${v.app}, ${v.files} files) was checked and is ready.`),
        h('p', { style: 'margin-top:8px' }, v.restart ? 'Fanar stops now and Windows starts it again in about 10 seconds, with the restored data. Reload this page then and sign in.'
          : S.mode === 'server' ? 'Restart Fanar on the server to finish: stop it and start it again. It finishes the restore as it starts.' : 'Quit Fanar from its tray icon and start it again to finish. It finishes the restore as it starts.'),
        h('p', { class: 'help' }, 'The data as it was is kept in a folder named before-restore and the date, in Fanar\'s data folder.'),
        v.unsealed ? h('p', { class: 'bad' }, `${v.unsealed} keys in the file stayed sealed for the PC that made it; enter them again in Settings.`) : ''],
      [btn('OK', () => $('#dlg').close(), 'main')], 520)
    } catch (e) { toast(e.message); go.disabled = false; go.textContent = 'Restore' }
  }, 'warnout')
  dialog('Restore from a backup file', [
    h('p', { style: 'margin-bottom:10px' }, 'Everything Fanar keeps now is replaced by what is in the file: maps, settings, accounts and keys. Fanar checks the file first and changes nothing if the passphrase is wrong or the file is damaged. The data as it is now is kept in a folder beside it.'),
    h('label', { class: 'f' }, h('span', {}, 'Backup file'), file), h('label', { class: 'f' }, h('span', {}, 'Passphrase'), pass),
    h('label', { class: 'ck' }, sure, 'Replace everything with this backup'),
    S.mode === 'server' ? h('p', { class: 'help' }, 'The accounts come from the backup too: sign in with an account from the backup afterwards.') : ''],
  [btn('Cancel', () => $('#dlg').close()), go], 560)
}
