// The helpdesk status page. It reads /api/status, which answers only when an
// admin turned the page on, and shows names and states: nothing else.
const $ = s => document.querySelector(s)
const h = (tag, cls, ...kids) => { const e = document.createElement(tag); if (cls) e.className = cls; e.append(...kids.filter(k => k !== '' && k != null)); return e }
const WORD = { up: 'Up', warn: 'Up, with warnings', down: 'Down', unreachable: 'Unreachable', maint: 'Maintenance', paused: 'Paused', unknown: 'Checking' }

async function load() {
  let v
  try {
    const r = await fetch('/api/status', { cache: 'no-store' })
    if (r.status === 404) return show(h('p', 'dim', 'The status page is turned off. An admin can turn it on in Fanar\'s settings.'))
    if (!r.ok) throw new Error()
    v = await r.json()
  } catch { $('#when').textContent = 'Could not update. Trying again…'; return }
  document.title = v.title
  $('#title').textContent = v.title
  $('#when').textContent = 'Updated ' + new Date(v.t * 1000).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
  const top = v.maps.filter(m => m.depth === 0), down = v.maps.filter(m => m.down > 0)
  const bad = top.reduce((n, m) => n + m.down, 0)
  const rows = [h('p', 'sum' + (bad ? ' bad' : ''), bad ? `${bad} device${bad === 1 ? ' is' : 's are'} down` : 'Everything is up')]
  if (v.blind) rows.push(h('p', 'blind', 'Fanar cannot see the network right now, so the states below may be out of date.'))
  for (const m of v.maps) {
    const n = m.total === 0 ? 'Nothing checked' : m.down ? `${m.down} of ${m.total} down` : m.warn ? `${m.warn} with warnings` : `All ${m.total} up`
    const row = h('div', 'map s-' + m.state, h('span', 'dot'), h('b', '', m.name), h('span', 'n', n))
    row.style.paddingLeft = 12 + m.depth * 22 + 'px'
    row.title = WORD[m.state] || ''
    rows.push(row)
    if (m.devices?.length) rows.push(h('div', 'devs', ...m.devices.map(d => { const s = h('span', 's-' + d.state, h('i', 'dot'), d.name); s.title = WORD[d.state] || ''; return s })))
  }
  if (!down.length && !v.maps.length) rows.push(h('p', 'dim', 'No maps yet.'))
  show(...rows)
}
const show = (...els) => $('#list').replaceChildren(...els)
load()
setInterval(load, 30000)
