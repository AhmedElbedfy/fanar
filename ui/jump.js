// Search everything (Ctrl K): type part of a device's name or address, a
// map's name or what you want to do, and Enter goes there or does it.
// Nothing here talks to Fanar by itself: a device or map only opens, and an
// action is the same button the window already has, with the same checks.
import { S, h, $, dot, stat, title, kindName, STATUS, mapPath, icon, devsWithin, worst } from './util.js'
import { rank, longest } from './pick.js'

const box = h('div', { id: 'jump', hidden: true, role: 'dialog', 'aria-modal': 'true', 'aria-label': 'Search everything' })
const input = h('input', { type: 'text', placeholder: 'A device, an IP address, a map or an action', 'aria-label': 'Search everything', autocomplete: 'off', spellcheck: 'false', role: 'combobox', 'aria-expanded': 'true', 'aria-controls': 'jumplist', 'aria-autocomplete': 'list' })
const out = h('div', { id: 'jumplist', role: 'listbox', 'aria-label': 'Results' })
const foot = h('div', { class: 'jfoot' }, h('span', {}, h('kbd', {}, '↑'), h('kbd', {}, '↓'), ' choose'), h('span', {}, h('kbd', {}, 'Enter'), ' go'), h('span', {}, h('kbd', {}, 'Esc'), ' close'))
box.append(h('div', { class: 'jpanel' }, h('label', { class: 'jin' }, icon('search'), input), out, foot))
document.body.append(box)

let hits = [], at = 0, acts = () => [], back = null
export const jumpOpen = () => !box.hidden

// actions is a function that gives the actions this person may do now, as
// { label, words, icon, run }. text starts the search with some text.
export function jump(actions, text = '') {
  if (!S.cfg) return
  acts = actions
  back = document.activeElement
  box.hidden = false
  input.value = text; at = 0
  find()
  input.focus(); input.select()
}

export function closeJump() {
  if (box.hidden) return
  box.hidden = true
  if (back?.isConnected && back !== document.body) back.focus?.({ preventScroll: true })
}

const ofMap = id => mapPath(id).map(m => m.name).join(' › ')
const where = d => Object.keys(d.pos).map(ofMap).filter(Boolean)

function find() {
  const q = input.value.trim(), a = acts()
  let list
  if (!q) {
    // Before you type: what is wrong, longest first, then the places to go.
    const bad = longest(S.cfg.devices.filter(d => ['down', 'warn'].includes(stat(d))), d => S.live.get(d.id)?.since || 0).slice(0, 5)
    list = [...bad.map(d => ({ kind: 'dev', d })), ...a.filter(x => x.go).map(x => ({ kind: 'act', x }))]
  } else {
    const devs = S.cfg.devices.map(d => ({ kind: 'dev', d, fields: [title(d), d.addr, kindName(d.type), d.http, d.notes, ...where(d)], boost: stat(d) === 'down' ? 6 : 0 }))
    const maps = S.cfg.maps.map(m => ({ kind: 'map', m, fields: [m.name, ofMap(m.id)], boost: 4 }))
    const doing = a.map(x => ({ kind: 'act', x, fields: [x.label, x.words || ''], boost: 2 }))
    list = rank(q, [...devs, ...maps, ...doing], 12)
  }
  hits = list; at = Math.min(at, Math.max(0, hits.length - 1))
  paint()
}

function line(r, i) {
  const sel = i === at, base = { type: 'button', role: 'option', id: 'j' + i, class: 'jhit', 'aria-selected': String(sel), onpointerdown: e => e.preventDefault(), onpointermove: () => { if (at !== i) { at = i; mark() } }, onclick: () => go(i) }
  if (r.kind === 'dev') {
    const d = r.d, s = stat(d)
    return h('button', { ...base, class: 'jhit s-' + s }, dot(s), h('span', { class: 'jm' }, h('b', { dir: 'auto' }, title(d)), h('span', { class: 'r', dir: 'auto' }, [d.addr, kindName(d.type), where(d)[0]].filter(Boolean).join(' · '))), h('span', { class: 'jk' }, STATUS[s][0]))
  }
  if (r.kind === 'map') {
    const m = r.m, n = devsWithin(m.id).filter(d => !d.paused)
    return h('button', base, dot(worst(n)), h('span', { class: 'jm' }, h('b', { dir: 'auto' }, m.name), h('span', { class: 'r', dir: 'auto' }, [m.parent ? ofMap(m.parent) : '', `${n.length} ${n.length === 1 ? 'device' : 'devices'}`].filter(Boolean).join(' · '))), h('span', { class: 'jk' }, 'Map'))
  }
  const x = r.x
  return h('button', base, h('span', { class: 'jic' }, icon(x.icon || 'auto')), h('span', { class: 'jm' }, h('b', {}, x.label), x.hint ? h('span', { class: 'r' }, x.hint) : ''), h('span', { class: 'jk' }, x.go ? 'Go to' : 'Action'))
}

function paint() {
  const q = input.value.trim()
  const head = t => h('div', { class: 'jh', role: 'presentation' }, t)
  const kids = []
  hits.forEach((r, i) => {
    if (!q && (i === 0 || r.kind !== hits[i - 1].kind)) kids.push(head(r.kind === 'dev' ? 'Needs attention' : 'Go to'))
    kids.push(line(r, i))
  })
  if (!hits.length) kids.push(h('div', { class: 'jnone' }, q ? 'Nothing matches. Search looks at device names, addresses, types, notes, maps and actions.' : 'Type to search.'))
  out.replaceChildren(...kids)
  mark()
}

function mark() {
  for (const b of out.querySelectorAll('.jhit')) b.setAttribute('aria-selected', String(b.id === 'j' + at))
  input.setAttribute('aria-activedescendant', hits.length ? 'j' + at : '')
  $('#j' + at)?.scrollIntoView({ block: 'nearest' })
}

function go(i) {
  const r = hits[i]
  if (!r) return
  closeJump()
  if (r.kind === 'dev') return S.on.showDev(r.d)
  if (r.kind === 'map') return S.on.openMap(r.m.id)
  r.x.run()
}

input.addEventListener('input', () => { at = 0; find() })
input.addEventListener('keydown', e => {
  const n = hits.length
  if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); return closeJump() }
  if (e.key === 'Enter') { e.preventDefault(); return go(at) }
  if (!n) return
  const step = { ArrowDown: 1, ArrowUp: -1, PageDown: 5, PageUp: -5 }[e.key]
  if (step) { e.preventDefault(); at = (at + step + n * 5) % n; return mark() }
  if (e.key === 'Home' && e.ctrlKey) { e.preventDefault(); at = 0; return mark() }
  if (e.key === 'End' && e.ctrlKey) { e.preventDefault(); at = n - 1; return mark() }
  if (e.key === 'Tab') { e.preventDefault(); at = (at + (e.shiftKey ? n - 1 : 1)) % n; mark() }
})
box.addEventListener('pointerdown', e => { if (e.target === box) closeJump() })
