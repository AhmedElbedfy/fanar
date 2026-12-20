// The right-click menu: one menu at a time, with submenus, the keyboard
// (arrows, Enter, Escape) and touch (a long press opens it).
//
// An item is '-' for a line, { head } for a title, or
// { label, icon, key, on, sub, danger, off } where key is the shortcut shown
// at the right, sub a list of items, and off greys it out.
import { h, icon } from './util.js'
import { place } from './pick.js'

let cur = null // { root, back }

export const menuOpen = () => !!cur

export function closeMenu() {
  if (!cur) return false
  const { root, back } = cur
  cur = null
  root.remove()
  removeEventListener('pointerdown', outside, true)
  removeEventListener('resize', closeMenu)
  removeEventListener('blur', closeMenu)
  removeEventListener('wheel', closeMenu, true)
  back?.focus?.({ preventScroll: true })
  return true
}

const outside = e => { if (cur && !cur.root.contains(e.target)) closeMenu() }

// Opens a menu at x, y (window pixels). back gets the focus when it closes.
export function menu(x, y, items, back) {
  closeMenu()
  items = tidy(items)
  if (!items.some(i => i.label)) return
  const root = h('div', { class: 'menus' })
  cur = { root, back: back || document.activeElement }
  document.body.append(root)
  const top = panel(root, items, 0)
  const [left, t] = place(x, y, top.offsetWidth, top.offsetHeight, innerWidth, innerHeight)
  top.style.left = left + 'px'; top.style.top = t + 'px'
  root.addEventListener('keydown', keys)
  addEventListener('pointerdown', outside, true)
  addEventListener('resize', closeMenu)
  addEventListener('blur', closeMenu)
  addEventListener('wheel', closeMenu, true)
  items.find(i => i.label && !i.off) && focusIn(top, 0)
}

// Drops empty entries, and lines at the start, the end, or twice in a row.
function tidy(items) {
  const out = []
  for (const i of items.filter(Boolean)) {
    if (i === '-' && (!out.length || out.at(-1) === '-')) continue
    if (Array.isArray(i.sub)) { i.sub = tidy(i.sub); if (!i.sub.some(s => s.label)) continue } // not i.sub alone: strings have a .sub method
    out.push(i)
  }
  while (out.at(-1) === '-') out.pop()
  return out
}

function panel(root, items, depth, from) {
  const el = h('div', { class: 'menu', role: 'menu', 'data-depth': depth, 'aria-label': from?.label || 'Actions' })
  for (const i of items) {
    if (i === '-') { el.append(h('div', { class: 'msep', role: 'separator' })); continue }
    if (i.head) { el.append(h('div', { class: 'mhead', dir: 'auto' }, i.head)); continue }
    const b = h('button', { type: 'button', class: 'mi' + (i.danger ? ' danger' : ''), role: 'menuitem', tabindex: '-1', 'aria-disabled': i.off ? 'true' : null, 'aria-haspopup': i.sub ? 'menu' : null, 'aria-expanded': i.sub ? 'false' : null, title: i.tip || null },
      i.icon ? icon(i.icon) : h('span', { class: 'i' }), h('span', { class: 'ml', dir: 'auto' }, i.label), i.key ? h('kbd', {}, i.key) : i.sub ? h('span', { class: 'mmore', 'aria-hidden': 'true' }, '›') : '')
    b._item = i
    b.addEventListener('pointerenter', () => { if (b.matches(':focus') && b.getAttribute('aria-expanded') === 'true') return; b.focus({ preventScroll: true }); i.sub && !i.off ? openSub(b) : closeSubs(depth + 1) })
    b.addEventListener('click', e => { e.stopPropagation(); run(b) })
    el.append(b)
  }
  root.append(el)
  return el
}

function run(b) {
  const i = b._item
  if (i.off) return
  if (i.sub) return openSub(b, true)
  closeMenu()
  i.on?.()
}

function closeSubs(depth) {
  if (!cur) return
  for (const p of [...cur.root.children]) if (+p.dataset.depth >= depth) p.remove()
  for (const b of cur.root.querySelectorAll(`[data-depth="${depth - 1}"] [aria-expanded=true]`)) b.setAttribute('aria-expanded', 'false')
}

function openSub(b, focus) {
  const depth = +b.parentElement.dataset.depth
  if (b.getAttribute('aria-expanded') === 'true') { if (focus) focusIn(cur.root.querySelector(`[data-depth="${depth + 1}"]`), 0); return }
  closeSubs(depth + 1)
  const sub = panel(cur.root, b._item.sub, depth + 1, b._item)
  b.setAttribute('aria-expanded', 'true')
  const r = b.getBoundingClientRect(), w = sub.offsetWidth, hh = sub.offsetHeight
  let left = r.right - 2
  if (left + w + 6 > innerWidth) left = r.left - w + 2
  const [x, y] = place(left, r.top - 5, w, hh, innerWidth, innerHeight)
  sub.style.left = x + 'px'; sub.style.top = y + 'px'
  if (focus) focusIn(sub, 0)
}

const live = p => [...p.querySelectorAll('.mi:not([aria-disabled=true])')]
function focusIn(p, n) { const l = live(p); if (l.length) l[(n + l.length) % l.length].focus({ preventScroll: true }) }

function keys(e) {
  const b = document.activeElement?.closest?.('.mi'), p = b?.parentElement || cur.root.firstChild, depth = +p.dataset.depth
  const l = live(p), at = l.indexOf(b)
  const go = n => { e.preventDefault(); focusIn(p, n) }
  switch (e.key) {
    case 'ArrowDown': return go(at + 1)
    case 'ArrowUp': return go(at < 0 ? -1 : at - 1)
    case 'Home': return go(0)
    case 'End': return go(-1)
    case 'ArrowRight': if (b?._item.sub) { e.preventDefault(); openSub(b, true) } return
    case 'ArrowLeft': case 'Escape':
      e.preventDefault(); e.stopPropagation()
      if (depth > 0) { const up = cur.root.querySelector(`[data-depth="${depth - 1}"] [aria-expanded=true]`); closeSubs(depth); up?.focus() } else if (e.key === 'Escape') closeMenu()
      return
    case 'Enter': case ' ': if (b) { e.preventDefault(); run(b) } return
    case 'Tab': e.preventDefault(); closeMenu(); return
  }
}
