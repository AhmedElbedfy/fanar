// The add-device wizard, and the "How Fanar works" page.
import { S, h, svg, icon, ICON, KINDS, $, btn, dot, title, many, uid, toast, dialog, kindName, portName, STATUS, MEANS, doUndo } from './util.js'
import { placeOne } from './map.js'
import { goTo } from './panel.js'

// Each template fills in the type and the checks. Everything can be changed.
const TEMPLATES = [
  { id: 'fortigate', name: 'FortiGate firewall', type: 'firewall', what: 'Ping and the HTTPS admin port', tcp: [443], ph: 'FW-Branch-12',
    tip: 'A FortiGate answers ping only on an interface where ping is allowed (set allowaccess ping). If you moved the admin page off port 443, put your port here.' },
  { id: 'cisco', name: 'Cisco switch', type: 'switch', what: 'Ping and SSH', tcp: [22], ph: 'SW-Core-1',
    tip: 'Port 22 shows that SSH is open. Use 23 if the switch only has Telnet. Fanar only opens the connection and closes it again. It never signs in.' },
  { id: 'server', name: 'Server', type: 'server', what: 'Ping and the services you pick', tcp: [], ph: 'SRV-Files', chips: [3389, 22, 443, 80, 1433, 445],
    tip: 'Pick the services that must stay open. A server that blocks ping can be checked by its ports alone.' },
  { id: 'other', name: 'Other device', type: 'other', what: 'Router, Wi-Fi AP, printer, camera, PC and more', tcp: [], ph: 'Printer 2nd floor', pick: true, chips: [80, 443, 22],
    tip: 'Ping is enough for most devices. Add a port if the device blocks ping.' },
]

const okAddr = v => v === '' || /^[^\s/\\"'<>|&;]+$/.test(v)
const readPorts = v => v.split(/[\s,;]+/).filter(Boolean)
const okPorts = v => readPorts(v).every(p => /^\d+$/.test(p) && +p > 0 && +p < 65536)
const natural = (a, b) => title(a).localeCompare(title(b), 'en', { numeric: true })

// Says in plain words what Fanar will do with these checks.
export function plan(addr, ping, tcp, http, interval) {
  const st = S.cfg.settings, every = interval || st.interval
  const parts = [ping && addr && `ping ${addr}`, tcp.length && addr && `open TCP ${tcp.length > 1 ? 'ports' : 'port'} ${tcp.map(portName).join(', ')}`, http && `load ${http}`].filter(Boolean)
  if (!parts.length) return addr ? 'Nothing is checked yet. Turn on ping, a port or the web page.' : 'It will only be drawn on the map, because it has no address to check.'
  const list = parts.length > 1 ? parts.slice(0, -1).join(', ') + ' and ' + parts.at(-1) : parts[0]
  return `Fanar will ${list} every ${every} seconds. If ${many(st.fails, 'check')} in a row get no answer, it shows as down and you get an alert.`
}

export function addDevice(view) {
  const w = { step: 1, t: null, name: '', addr: '', type: '', ping: true, tcp: '', web: false, http: '', map: S.map, up: '', zone: '' }
  const dlg = $('#dlg')
  const steps = ['Choose a template', 'Address and checks', 'Place it']
  const head = () => h('ol', { class: 'steps' }, steps.map((t, i) => h('li', { 'aria-current': i + 1 === w.step ? 'step' : null, class: i + 1 < w.step ? 'done' : '' }, h('b', {}, i + 1), t)))

  function one() {
    dialog('Add a device', [head(),
      h('div', { class: 'tpls' }, TEMPLATES.map(t => h('button', { type: 'button', class: 'tpl', onclick: () => pick(t) },
        svg('svg', { class: 'ic', viewBox: '0 0 24 24' }, svg('path', { d: ICON[t.type] })), h('span', {}, h('b', {}, t.name), h('span', {}, t.what))))),
      h('p', { class: 'dim', style: 'margin-top:14px' }, 'Adding many devices? ', h('button', { class: 'lk', type: 'button', onclick: () => { dlg.close(); S.on.paste() } }, 'Paste a list'), ' or ', h('button', { class: 'lk', type: 'button', onclick: () => { dlg.close(); S.on.scan() } }, 'scan a subnet'), ', or let Fanar ', h('button', { class: 'lk', type: 'button', onclick: () => { dlg.close(); S.on.discover() } }, 'draw the map for you'), '.')],
    [h('span', { class: 'dim' }, 'You can change everything later.'), btn('Cancel', () => dlg.close())], 620)
  }
  function pick(t) {
    if (w.t !== t) Object.assign(w, { t, type: t.type, tcp: t.tcp.join(', '), web: false })
    w.step = 2; two()
  }

  function two() {
    const t = w.t, err = h('p', { class: 'err', role: 'alert', hidden: true }), sum = h('p', { class: 'plan' })
    const name = h('input', { type: 'text', value: w.name, dir: 'auto', placeholder: t.ph, autocomplete: 'off', oninput: e => { w.name = e.target.value } })
    const addr = h('input', { type: 'text', value: w.addr, placeholder: '10.20.30.1', spellcheck: 'false', autocomplete: 'off', oninput: e => { w.addr = e.target.value.trim(); if (!w.webSet) web.value = w.addr ? 'https://' + w.addr : ''; again() } })
    const ping = h('input', { type: 'checkbox', checked: w.ping, onchange: e => { w.ping = e.target.checked; again() } })
    const tcp = h('input', { type: 'text', value: w.tcp, placeholder: '443, 22', spellcheck: 'false', oninput: e => { w.tcp = e.target.value; chips(); again() } })
    const useWeb = h('input', { type: 'checkbox', checked: w.web, onchange: e => { w.web = e.target.checked; web.disabled = !w.web; again() } })
    const web = h('input', { type: 'text', value: w.http || (w.addr ? 'https://' + w.addr : ''), placeholder: 'https://10.20.30.1', spellcheck: 'false', disabled: !w.web, oninput: e => { w.http = e.target.value.trim(); w.webSet = true; again() } })
    const chipBox = h('div', { class: 'chips' })
    function chips() {
      const have = new Set(readPorts(w.tcp).map(Number))
      chipBox.replaceChildren(...(t.chips || []).map(p => h('button', { type: 'button', class: 'chip', 'aria-pressed': String(have.has(p)), onclick: () => {
        const list = readPorts(w.tcp).map(Number).filter(n => n !== p)
        if (!have.has(p)) list.push(p)
        w.tcp = list.join(', '); tcp.value = w.tcp; chips(); again()
      } }, portName(p))))
    }
    function again() {
      const ports = okPorts(w.tcp) ? readPorts(w.tcp).map(Number) : []
      sum.textContent = plan(w.addr, w.ping, ports, w.web ? (w.http || (w.addr ? 'https://' + w.addr : '')) : '')
      err.hidden = true
    }
    const type = t.pick ? h('label', { class: 'f' }, h('span', {}, 'Type'), h('select', { onchange: e => { w.type = e.target.value } }, KINDS.filter(k => k[0] !== 'firewall').map(([k, n]) => h('option', { value: k, selected: k === w.type }, n)))) : ''
    function next() {
      const http = w.web ? (w.http || (w.addr ? 'https://' + w.addr : '')) : ''
      const bad = !okAddr(w.addr) ? 'Use only an IP address or a host name, like 10.20.30.1.' : !okPorts(w.tcp) ? 'Write port numbers with commas between them, like 443, 22.' : http && !/^https?:\/\/[^\s/]+/i.test(http) ? 'Start the web page with http:// or https://.' : ''
      if (bad) { err.textContent = bad; err.hidden = false; return }
      const same = w.addr && S.cfg.devices.find(d => d.addr === w.addr)
      if (same && w.dupe !== w.addr) { w.dupe = w.addr; err.textContent = `${title(same)} already has ${w.addr}. Press Next again to add it anyway.`; err.hidden = false; return }
      w.http = http; w.step = 3; three()
    }
    dialog(`Add a ${t.name.replace(/^Other device$/, 'device')}`, [head(),
      h('div', { class: 'two' }, h('label', { class: 'f' }, h('span', {}, 'Name'), name), h('label', { class: 'f' }, h('span', {}, 'IP address or host name'), addr)),
      type,
      h('div', { class: 'f' }, h('span', {}, 'What to check'),
        h('label', { class: 'ck' }, ping, h('span', {}, 'Ping', h('span', { class: 'help', style: 'margin-top:0' }, 'Sends an echo request and waits for the answer.'))),
        h('label', { class: 'f', style: 'margin-top:6px' }, h('span', { class: 'help', style: 'margin:0 0 4px' }, 'TCP ports: Fanar opens a connection to each port, then closes it.'), tcp), chipBox,
        h('label', { class: 'ck', style: 'margin-top:8px' }, useWeb, h('span', {}, 'Web page', h('span', { class: 'help', style: 'margin-top:0' }, 'Any answer below HTTP 500 counts as working. Self-signed certificates are fine.'))), web),
      h('p', { class: 'note' }, icon('info'), h('span', {}, t.tip)),
      sum, err],
    [btn('Back', () => { w.step = 1; one() }, '', 'back'), h('span', { class: 'sp' }), btn('Cancel', () => dlg.close()), btn('Next', next, 'main')], 620)
    chips(); again()
    const go = e => { if (e.key === 'Enter' && e.target.matches('input[type=text]')) { e.preventDefault(); next() } }
    $('#dlg .db').addEventListener('keydown', go)
    name.focus()
  }

  function three() {
    const maps = S.cfg.maps, ups = () => S.cfg.devices.filter(d => d.pos[w.map] && ['firewall', 'router', 'switch', 'internet', 'ap', 'server', 'branch'].includes(d.type)).sort(natural)
    const zones = () => S.cfg.zones.filter(z => z.map === w.map && z.label).sort((a, b) => a.label.localeCompare(b.label, 'en', { numeric: true }))
    const up = h('select', { onchange: e => { w.up = e.target.value; say() } }), zone = h('select', { onchange: e => { w.zone = e.target.value; say() } }), where = h('p', { class: 'plan' })
    function fill() {
      up.replaceChildren(h('option', { value: '' }, 'Nothing'), ...ups().map(d => h('option', { value: d.id, selected: d.id === w.up }, title(d))))
      zone.replaceChildren(h('option', { value: '' }, 'No area'), ...zones().map(z => h('option', { value: z.id, selected: z.id === w.zone }, z.label)))
      if (!ups().some(d => d.id === w.up)) w.up = ''
      if (!zones().some(z => z.id === w.zone)) w.zone = ''
    }
    function say() {
      const u = S.byId.get(w.up), z = S.cfg.zones.find(x => x.id === w.zone)
      where.textContent = (u ? `It is drawn under ${title(u)}, with a cable from ${title(u)} to it. If ${title(u)} goes down, Fanar shows this device as unreachable instead of sending a second alert.` : 'It is drawn under what is already on the map, with no cable. You can connect it later in Edit map.') + (z ? ` It goes in the ${z.label} area.` : '')
    }
    fill(); say()
    const add = () => {
      const d = { id: uid(), name: w.name.trim().slice(0, 80) || w.addr || `${kindName(w.type)} ${S.cfg.devices.filter(x => x.type === w.type).length + 1}`, type: w.type, addr: w.addr, ping: w.ping, tcp: [...new Set(readPorts(w.tcp).map(Number))], http: w.http, interval: 0, slowMs: 0, paused: false, notes: '', pos: {} }
      dlg.close()
      if (S.edit) S.on.edit(false)
      S.map = placeOne(d, { up: w.up, zone: w.zone, map: w.map })
      view('map'); goTo(d.id)
      toast(d.addr ? `${title(d)} added. Fanar is checking it now.` : `${title(d)} added to the map.`, 'Undo', doUndo)
    }
    dialog('Place it', [head(),
      maps.length > 1 ? h('label', { class: 'f' }, h('span', {}, 'Map'), h('select', { onchange: e => { w.map = e.target.value; fill(); say() } }, maps.map(m => h('option', { value: m.id, selected: m.id === w.map }, m.name)))) : '',
      h('div', { class: 'two' }, h('label', { class: 'f' }, h('span', {}, 'Connect it behind'), up), h('label', { class: 'f' }, h('span', {}, 'Put it in an area'), zone)),
      where,
      h('div', { class: 'sumup' }, h('b', { dir: 'auto' }, w.name.trim() || w.addr || w.t.name), h('span', { class: 'dim' }, [w.addr, kindName(w.type)].filter(Boolean).join(' · ')), h('p', {}, plan(w.addr, w.ping, readPorts(w.tcp).map(Number), w.http)))],
    [btn('Back', () => { w.step = 2; two() }, '', 'back'), h('span', { class: 'sp' }), btn('Cancel', () => dlg.close()), btn('Add device', add, 'main', 'check')], 620)
  }

  one()
}

// ---------- How Fanar works ----------

export function howItWorks() {
  const st = S.cfg.settings, dlg = $('#dlg')
  const sec = (t, ...kids) => h('section', { class: 'how' }, h('h3', {}, t), ...kids)
  const order = ['up', 'warn', 'down', 'unreach', 'unseen', 'paused', 'none']
  const a = S.alerts || {}, tg = a.telegram?.on, dc = a.discord?.on, sp = S.snmp?.profiles?.length || 0
  const away = tg || dc ? `The only thing sent anywhere else is the alert text, to ${tg && dc ? 'Telegram and Discord' : tg ? 'Telegram' : 'Discord'}, because you turned that on.` : 'Nothing is sent anywhere else, unless you turn on Telegram or Discord alerts.'
  dialog('How Fanar works', [
    h('p', { class: 'dim' }, (S.mode === 'server' ? 'Fanar runs on a server in the office and checks your devices from there. ' : 'Fanar runs on this PC and checks your devices from here. ') + away),
    sec('1. You add devices',
      h('p', {}, 'Give each device an IP address or host name, and pick what to check. Connect each one behind the device it is reached through, for example a branch switch behind the branch firewall.')),
    sec('2. Fanar checks them',
      h('ul', {},
        h('li', {}, h('b', {}, 'Ping: '), 'sends an echo request and waits for the answer.'),
        h('li', {}, h('b', {}, 'TCP port: '), 'opens a connection to the port, for example 443 for HTTPS or 22 for SSH, then closes it.'),
        h('li', {}, h('b', {}, 'Web page: '), 'loads the page. Any answer below HTTP 500 counts as working.')),
      h('p', {}, `Each device is checked every ${st.interval} seconds. Fanar waits up to ${st.timeout} ms for an answer. After one miss it checks again every 3 seconds, and after ${many(st.fails, 'miss', 'misses')} in a row it calls the device down.`),
      h('p', {}, 'A device can have its own values for all of this, in Edit. You can also set it to count any failed check as down, for a server whose service matters more than its ping. Otherwise a failed port or web check only shows a warning.')),
    sec('3. The map shows what it found',
      h('div', { class: 'legendlist' }, order.map(s => h('div', { class: 's-' + s }, dot(s), h('b', {}, STATUS[s][0]), h('span', { class: 'dim' }, MEANS[s]))))),
    sec('4. You get an alert',
      h('p', {}, 'When a device goes down and when it comes back, Fanar shows a Windows notification and can play a sound. If everything behind a dead link stops answering, you get one alert for the link, not one for each device. A device that keeps going down and up alerts once, then waits until it is steady for 15 minutes.'),
      h('p', {}, 'You can also get the same alerts in Telegram or Discord. They follow the same rules: one message for a dead link, one for a device that keeps going down and up, and none during maintenance. They are sent even when Windows notifications are off.')),
    sec('5. Maintenance',
      h('p', {}, 'Before planned work, start maintenance for one device or for a whole map, for a few hours or until you end it. Fanar keeps checking and logging every change, so you can watch the work, but it sends no alerts, does not count a device that keeps going down and up, and does not count the time as downtime in uptime.'),
      h('p', {}, 'When maintenance ends, a device that is still down sends one alert, so a change that went wrong does not stay hidden. The map shows devices in maintenance with a blue dotted ring.')),
    sec('6. SNMP graphs',
      h('p', {}, `For a device with an SNMP profile, Fanar also asks the device itself, every ${st.snmpEvery} seconds, over UDP port 161. It only reads: GET, GETNEXT and GETBULK. It never sends SET, so it cannot change a setting.`),
      h('ul', {},
        h('li', {}, h('b', {}, 'What it reads: '), 'the device\'s name, model and uptime; each port\'s name, description, speed, whether it is up, and its byte counters; and CPU and memory where the device shares them (FortiGate, Cisco, and devices with the standard HOST-RESOURCES list).'),
        h('li', {}, h('b', {}, 'Traffic: '), 'the change in a port\'s byte counters between two polls, so the first number shows after the second poll. A counter that goes back, for example after a restart, gives no number rather than a wrong one.'),
        h('li', {}, h('b', {}, 'How long it is kept: '), 'every poll for the last 2 hours, and 5-minute averages for 24 hours, for up to 64 ports that are up on each device. It is in snmp-history.bin, on this PC only.'),
        h('li', {}, h('b', {}, 'On the map: '), 'a cable whose port is known shows ↓ traffic towards the lower device and ↑ traffic back. It turns amber above 70% of the port speed.'),
        h('li', {}, h('b', {}, 'Ports: '), 'the device panel draws the ports like the front of a switch. Fanar also reads each port\'s error and drop counters, and shows them per minute; it counts the times a port went up or down in 24 hours, from one poll to the next.'),
        h('li', {}, h('b', {}, 'FortiGate licenses: '), 'on a FortiGate it also reads the license list with each one\'s end date, for Renewals.'))),
    sec('ISP links',
      h('p', {}, `For each ISP link you add to a device in Edit, Fanar sends ${st.wanPings} pings, one after another, every ${st.wanEvery} seconds, to the address you give: the far side of the link, such as the provider's gateway. It keeps the share lost, the average time and the jitter (how much the time changes from one answer to the next): every round for 24 hours, and 15-minute totals for 31 days, in isp-history.bin.`),
      h('p', {}, 'A link is poor after three rounds in a row that lose more than its limit (5% unless you change it) or are slower than its limit (150 ms), and not answering after three rounds with no answer. You get one alert for each change, and one when it is good again. There is no alert while the device is in maintenance, or while the device itself is down, because that alert already tells you.')),
    sec('Renewals',
      h('p', {}, `Fanar warns ${st.warnDays} days ahead, 7 days ahead and when something has expired, with one alert each time. It knows three kinds of date:`),
      h('ul', {},
        h('li', {}, h('b', {}, 'Certificates: '), 'once a day it opens a TLS connection to each device\'s web page, if it starts with https://, and to its TCP checks on HTTPS ports such as 443, 8443 and 10443. It reads the certificate\'s end date and closes the connection. It sends nothing else and does not judge whether the certificate is trusted.'),
        h('li', {}, h('b', {}, 'FortiGate licenses: '), 'read over SNMP, with the profile you already gave the device.'),
        h('li', {}, h('b', {}, 'Dates you type: '), 'in Edit, under Renewal dates, for what a device can\'t say, such as a support contract or a domain.'))),
    sec('Quiet hours, escalation and areas',
      h('ul', {},
        h('li', {}, h('b', {}, 'Quiet hours: '), st.quietOn ? `from ${st.quietFrom} to ${st.quietTo}, by this PC's clock, ` : 'when you turn them on, ', 'Telegram, Discord and email alerts wait. When quiet hours end, one summary lists what happened and what is still down. This window and the Windows notification still show everything at once. You can let a big outage through: when that many devices go down at the same moment, the alert goes out anyway.'),
        h('li', {}, h('b', {}, 'Acknowledge: '), 'on the Alerts page and in the device panel, a down device has an Acknowledge button. It tells everyone, with your name in server mode, that someone is on it, and it stops the escalation for that outage. It changes nothing on the device.'),
        h('li', {}, h('b', {}, 'Escalation: '), st.escalateMin ? `a device still down after ${many(st.escalateMin, 'minute')} that nobody acknowledged alerts once more, marked as escalated. By email it also goes to the escalation list.` : 'off now. When it is on, a device still down after the minutes you set, that nobody acknowledged, alerts once more. ', ' It does not count time in maintenance or in quiet hours, and it alerts only once per outage.'),
        h('li', {}, h('b', {}, 'One alert for an area: '), 'when most devices in an area you drew on the map go down together, Telegram, Discord and email get one line, such as "Branch 7: 3 devices are down", instead of one line each.'))),
    sec('Weekly uptime report',
      h('p', {}, 'Once a week, on the day and hour you pick, Fanar adds up the last 7 full days from its own history: uptime for each area and device, each outage and how long it lasted, and the ISP links. Time in maintenance is not counted as down. It sends the text to Telegram and Discord, and a PDF to email and Telegram. Anyone can see the same report on the Alerts page and download the PDF. Nothing about it leaves this PC except to the alert services you turned on.')),
    sec('Email',
      h('ul', {},
        h('li', {}, h('b', {}, 'How it sends: '), 'over SMTP to the server you give, with TLS 1.2 or newer. Fanar checks the server\'s certificate. With a user name and password, it refuses to send them without TLS.'),
        h('li', {}, h('b', {}, 'Microsoft 365: '), 'three ways. A relay connector that accepts mail from this PC\'s address needs no password. Signing in with a password (basic auth) is turned off by default by Microsoft from the end of December 2026. Signing in as a Microsoft 365 app uses a client secret: Fanar asks Microsoft for a token that lasts about an hour, and keeps it only in memory.'),
        h('li', {}, h('b', {}, 'Where the password or secret is kept: '), 'in alerts.json, sealed with Windows DPAPI, like the Telegram token. This window never sees it, only that one is saved.'),
        h('li', {}, h('b', {}, 'What is sent: '), 'the alert text, and for the weekly report its PDF. Nothing else.'))),
    sec('Wazuh and syslog',
      h('p', {}, 'When you turn it on, Fanar sends one syslog line for each event, and in server mode for each audit log entry, to the server you give, over UDP or TCP port 514 unless you change it. Each line holds JSON with what happened, which device, when and why; the audit lines add who and from which address. Passwords, keys and codes are never in them. The docs/wazuh folder of Fanar\'s source has a decoder and rules for Wazuh.')),
    S.mode === 'server' ? sec('The status page',
      h('p', {}, 'When an admin turns it on, /status.html shows each map and whether its devices are up, to anyone on the office network, without signing in. It never shows addresses, reasons, notes or settings.')) : '',
    sec('Backing up Fanar itself',
      h('p', {}, 'An admin can save everything Fanar keeps to one file, encrypted with a passphrase (Argon2id and AES-256-GCM), and restore it here or on another server. The keys inside work again there. A restore is checked first and changes nothing if anything is wrong; it is finished at the next start, and the data as it was is kept in a folder beside it.')),
    sec('Notes on outages',
      h('p', {}, 'Anyone who deals with an outage can write what happened and pick a cause, from the Alerts page or the device\'s panel. Notes show in the uptime report and can be exported. ' + (S.mode === 'server' ? 'Operators and admins write them; the writer or an admin can delete one; both go to the audit log.' : 'They are kept in incidents.json for 400 days.'))),
    sec('Maps inside maps',
      h('p', {}, 'A map can sit inside another: a region inside the country, a branch inside the region, a rack inside the branch. On the bigger map it shows as one box with the state of every device inside it, at any depth, so one red box in Egypt leads you to the region, the branch and the rack. Click a box to open it, and the names at the top to go back. A map can have a picture under it, such as a country outline or a floor plan. Fanar draws the picture again from its pixels and keeps nothing else from the file.')),
    sec('Quicker ways to work',
      h('ul', {},
        h('li', {}, h('b', {}, 'Now: '), 'only what is down or warning, the longest first, with Acknowledge, Check now, maintenance and notes on each line. Open it first when something breaks. A phone opens on it.'),
        h('li', {}, h('b', {}, 'Ctrl K: '), 'search everything. Type part of a device\'s name or IP address, a map, or what you want to do, and press Enter.'),
        h('li', {}, h('b', {}, 'Hover cards: '), 'rest the mouse on a device for its last 24 hours, uptime, last change and quick actions, without opening the panel.'),
        h('li', {}, h('b', {}, 'Right-click '), 'a device, a cable, an area, a map box, a tab, the map or a row in Devices for what you can do there. On a phone, press and hold. Shift F10 opens it from the keyboard.'),
        h('li', {}, h('b', {}, 'Several at once: '), 'Ctrl or Shift click, Shift-drag a box, Ctrl A. In Devices, Shift-click for every row between, or tick the boxes. The panel then acts on all of them.'),
        h('li', {}, h('b', {}, 'Drag and drop: '), 'while editing, drag devices onto a map box or a tab to move them there (Ctrl keeps them here too). Drag tabs to reorder the maps. Drop a map file, a CSV list or a PNG or JPEG on the window.'),
        h('li', {}, h('b', {}, 'Copy: '), 'Ctrl C, Ctrl V and Ctrl D copy, paste and duplicate devices without their addresses, so nothing is checked twice by mistake.')),
      h('p', {}, 'These change only what the buttons change, with the same checks on the server and the same audit log, and Ctrl Z undoes them. A dropped file is read in this window and sent only to Fanar.')),
    sec('Asset details',
      h('p', {}, 'Each device can have a serial number, model, firmware, warranty date, asset tag and place. Fanar reads the serial, model and firmware over SNMP where the device shares them (the chassis entry of ENTITY-MIB, and the FortiGate system values), and shows them until you fill the device from them. You can also import a CSV file from Excel or another tool: Fanar finds the columns by their names and matches rows by IP address, or by name. The warranty date is warned about like a renewal.')),
    sec('Configuration backups',
      h('ul', {},
        h('li', {}, h('b', {}, 'Only when an admin turns it on: '), 'for each device, in Edit, with a login added in Settings. Fanar connects over SSH and types only "show" on a FortiGate, or "terminal length 0", "terminal width 0" and "show running-config" on a Cisco switch. Nothing that changes the device.'),
        h('li', {}, h('b', {}, 'The login: '), 'best is a key Fanar makes, whose public half you put on the device, so the device never learns a secret. A password works too. Use a read-only user allowed only from this computer. The password or key is sealed with Windows DPAPI in backup.json.'),
        h('li', {}, h('b', {}, 'The SSH key of the device: '), 'saved at the first backup, which only an admin\'s press of Back up now starts. If it changes, Fanar stops without signing in and tells you, because another machine may be answering at that address.'),
        h('li', {}, h('b', {}, 'On disk: '), 'each version is encrypted with AES-256-GCM, under a key sealed with DPAPI, and kept only when the configuration changed; the last 60 per device. The FortiGate\'s changing ENC values do not count as a change.'),
        h('li', {}, h('b', {}, 'Who sees them: '), 'admins only. Passwords, secrets, keys and SNMP communities are masked in the window. Download gives the file as the device printed it, and goes to the audit log.'))),
    sec('7. Drawing the map for you',
      h('p', {}, 'Draw the map for me runs only when you press Start, and only on the subnet you type, up to 4096 addresses.'),
      h('ul', {},
        h('li', {}, 'It pings each address once and looks up its name in DNS, like Scan a subnet.'),
        h('li', {}, 'If you pick an SNMP profile, it asks each device that answered for its name and model, and for its neighbour lists: LLDP, and CDP on Cisco. A neighbour list says which port connects to which port of which device. A neighbour outside your subnet is drawn with the address it shares, and nothing is sent to it during the search.'),
        h('li', {}, 'It shows you what it found. Nothing is added until you pick the devices and press Add, and Undo takes it all back.'),
        h('li', {}, 'Cables point away from the device you choose as the top, a firewall unless you pick another. Two devices at the same distance from the top are joined as equals.'))),
    sec('SNMP communities and passwords',
      h('ul', {},
        h('li', {}, h('b', {}, 'What they are: '), 'an SNMP v2c community, or an SNMPv3 user with its passwords. Whoever has one can read the same data from your devices, so treat them like passwords. Use read-only ones.'),
        h('li', {}, h('b', {}, 'Where they are kept: '), `in snmp.json in ${S.dir || "Fanar's folder"}, with the same file permissions as alerts.json. On Windows, Fanar also seals each secret with Windows DPAPI, so the file only opens for the same Windows account on the same PC. The map file, its daily copies and a map you download only hold a profile's id, never the secret.`),
        h('li', {}, h('b', {}, 'What this window sees: '), 'only that a secret is saved, and the last four characters of a long community. Fanar never sends a secret back to the window.'),
        h('li', {}, h('b', {}, 'On the network: '), 'SNMP v2c sends the community unencrypted with every question, so anyone who can watch the traffic between this PC and the device can read it. SNMPv3 with a password and encryption sends neither the password nor the answers in the clear. Allow only this PC to ask, on the device.'),
        h('li', {}, h('b', {}, 'To stop it: '), sp ? 'press Remove on the profile in Settings. Fanar deletes it from this PC. Also remove the community or user from your devices.' : 'there are no profiles now. If you add one, Remove in Settings deletes it.'))),
    sec('Telegram, Discord and email keys',
      h('ul', {},
        h('li', {}, h('b', {}, 'What they are: '), 'a Telegram bot token, a Discord webhook address, or an email password or app client secret. Whoever has one can post as your bot, into your channel, or send mail as that mailbox, so treat them like passwords.'),
        h('li', {}, h('b', {}, 'Where they are kept: '), `in alerts.json in ${S.dir || "Fanar's folder"}, sealed with Windows DPAPI on Windows. Never in the map file, its daily copies or a map you download, so you can share a map safely.`),
        h('li', {}, h('b', {}, 'Who can read the file: '), 'The file takes the permissions of Fanar\'s folder. In the usual place, inside your own Windows user folder, that is your account, the administrators of this PC and Windows itself. Other people who sign in to this PC with their own accounts cannot open it. If you run Fanar from a shared folder, for example on D:, anyone who can read that folder can read the file. Fanar does not encrypt it.'),
        h('li', {}, h('b', {}, 'What this window sees: '), 'only that a key is saved and its last four characters. Fanar never sends a key back to the window, even to you.'),
        h('li', {}, h('b', {}, 'What is sent: '), 'the alert text, for example "Shop 7 is down" with the time, straight to Telegram or Discord over HTTPS. Nothing else about your network.'),
        h('li', {}, h('b', {}, 'To stop it: '), 'press Remove in Settings. Fanar deletes the key from this PC. To stop the key working everywhere, also delete the bot in @BotFather or the webhook in Discord.'))),
    S.mode === 'server' ? sec('Server mode: who can open Fanar',
      h('ul', {},
        h('li', {}, h('b', {}, 'Only the office network: '), 'Fanar answers only the networks listed in server.json on the server, and the server\'s firewall (Windows Firewall, or ufw or firewalld on Linux) allows its port only from the local subnet, or the networks given to the Windows installer as SERVERREMOTE. The internet cannot reach it. With a hosts list in server.json, it also answers only those names and the server\'s own names and addresses.'),
        h('li', {}, h('b', {}, 'Over HTTPS: '), 'everything between your browser and the server is encrypted, with TLS 1.2 or newer. Fanar makes its own certificate unless an admin gives it one, so your browser warns you the first time.'),
        h('li', {}, h('b', {}, 'Everyone signs in: '), 'with their own account. A viewer can look and ask for a check now; an operator can also edit the map and start or end maintenance; an admin can change everything, including accounts, settings and keys. Fanar checks the role on the server for every request, not only in this window. Passwords are stored only as Argon2id hashes in users.json, never as text.'),
        h('li', {}, h('b', {}, 'Wrong tries: '), 'wrong passwords (Fanar or Active Directory), two-step codes and backup passphrases all count. By default 5 in a row lock the account for 15 minutes, and 20 from one computer for any names block that computer; an admin can change these in Settings > Security, unlock an account and unblock computers. Each computer also gets about 10 tries a minute. The server itself is never blocked, so the person at the server can always run fanar user unlock NAME. A session ends after 30 minutes without use and after 12 hours in any case.'),
        h('li', {}, h('b', {}, 'Active Directory: '), 'when an admin turns it on, people sign in with their Windows name and password, and their role comes from Active Directory groups. Fanar checks the password with the domain controller over LDAPS or StartTLS, checks its certificate, and only reads; the password is never stored in Fanar. Local accounts keep working, and Fanar always keeps one local admin.'),
        h('li', {}, h('b', {}, 'Two-step login: '), 'with an authenticator app, a code that changes every 30 seconds, which works once. An admin can require it for everyone, and can remove it for someone who lost their phone.'),
        h('li', {}, h('b', {}, 'Audit log: '), 'every sign-in, failed try, lock, account change and settings change is written to audit.jsonl on the server, with who, when and from which address, and can be sent to a syslog server. Passwords, codes and keys are never written to it.'),
        h('li', {}, h('b', {}, 'The service: '), 'on Windows it runs as the built-in LocalService account, which has no admin rights, and its data folder can be opened only by that account, the server\'s administrators and Windows itself. On Linux it runs as the system account fanar, which can\'t log in, with only the right to send pings, in a systemd sandbox where everything but its data folder is read-only; that folder can be opened only by fanar and root.'))) : '',
    sec('What Fanar never does',
      h('p', {}, 'It never changes a device\'s settings. It signs in to a device only for a configuration backup an admin turned on for that device, with a read-only login, and types only show commands. It never scans anything you did not ask it to. ' + (S.mode === 'server' ? 'It never answers anyone outside the office networks in server.json.' : 'The window is served on this PC only, so other PCs cannot open it.')))],
  [h('span', { class: 'dim' }, 'Keys: Ctrl K search everything, N add a device, / find a device, E edit the map, W wall screen'), btn('Got it', () => dlg.close(), 'main')], 640)
}
