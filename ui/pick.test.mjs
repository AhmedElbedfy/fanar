// Tests for pick.js: run with `node --test ui/`. pick.js is loaded as a
// module from its text, so this works with any recent Node and no package.json.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const src = readFileSync(new URL('./pick.js', import.meta.url), 'utf8')
const P = await import('data:text/javascript,' + encodeURIComponent(src))

const dev = (id, pos, more = {}) => ({ id, name: 'Dev ' + id, type: 'switch', addr: '192.0.2.' + id.length, ping: true, tcp: [443], http: 'https://192.0.2.1', interval: 0, slowMs: 0, fails: 0, timeout: 0, strict: false, paused: false, maint: { on: true, until: 0 }, notes: 'n', snmp: 'p1', pos, wans: [{ id: 'w', addr: '198.51.100.1' }], dates: [{ what: 'x' }], asset: { serial: 'S1' }, ...more })
let n = 0
const uid = () => 'new' + ++n

test('range picks from the anchor to the row, either way', () => {
  const order = ['a', 'b', 'c', 'd', 'e']
  assert.deepEqual(P.range(order, 'b', 'd'), ['b', 'c', 'd'])
  assert.deepEqual(P.range(order, 'd', 'b'), ['b', 'c', 'd'])
  assert.deepEqual(P.range(order, 'c', 'c'), ['c'])
  assert.deepEqual(P.range(order, 'gone', 'c'), ['c'])
  assert.deepEqual(P.range(order, 'a', 'gone'), [])
})

test('place keeps a menu inside the window', () => {
  assert.deepEqual(P.place(100, 100, 200, 300, 1000, 800), [100, 100])
  assert.deepEqual(P.place(950, 100, 200, 300, 1000, 800), [750, 100]) // flips left
  assert.deepEqual(P.place(100, 700, 200, 300, 1000, 800), [100, 400]) // flips up
  assert.deepEqual(P.place(100, 100, 200, 900, 1000, 800), [100, 6]) // taller than the window: from the top
  assert.deepEqual(P.place(50, 50, 200, 300, 150, 800), [6, 50]) // wider than the window: from the left
})

test('fileKind knows the files Fanar takes and nothing else', () => {
  assert.equal(P.fileKind('fanar.json'), 'map')
  assert.equal(P.fileKind('Branches.CSV'), 'list')
  assert.equal(P.fileKind('list.txt'), 'list')
  assert.equal(P.fileKind('x', 'text/tab-separated-values'), 'list')
  assert.equal(P.fileKind('Floor.JPG'), 'picture')
  assert.equal(P.fileKind('plan.png', 'image/png'), 'picture')
  assert.equal(P.fileKind('evil.svg', 'image/svg+xml'), '')
  assert.equal(P.fileKind('setup.exe'), '')
  assert.equal(P.fileKind('page.html', 'text/html'), '')
})

test('a copy keeps the checks and drops what belongs to one device', () => {
  const cfg = {
    devices: [dev('a', { m1: [100, 100] }), dev('b', { m1: [300, 100] }), dev('c', { m1: [500, 500] }), dev('d', { m2: [0, 0] })],
    links: [{ id: 'l1', a: 'a', b: 'b', dep: true, label: 'uplink', portA: 'port1', portB: 'Gi1/0/1' }, { id: 'l2', a: 'b', b: 'c', dep: true, label: '' }],
  }
  const clip = P.clipOf(cfg, ['a', 'b', 'd'], 'm1') // d is not on m1
  assert.equal(clip.devices.length, 2)
  assert.deepEqual(clip.mid, [200, 100])
  assert.deepEqual(clip.devices.map(d => d.at), [[-100, 0], [100, 0]])
  assert.equal(clip.links.length, 1, 'only the cable between two copied devices')
  for (const d of clip.devices) for (const k of ['addr', 'http', 'wans', 'dates', 'asset', 'maint', 'paused', 'pos']) assert.ok(!(k in d), k + ' is not copied')

  const { devices, links } = P.paste(clip, 'm3', [1000, 1000], uid)
  assert.equal(devices.length, 2)
  assert.ok(devices.every(d => d.id.startsWith('new')), 'new ids')
  assert.deepEqual(devices.map(d => d.pos), [{ m3: [900, 1000] }, { m3: [1100, 1000] }])
  assert.deepEqual(devices.map(d => d.name), ['Dev a copy', 'Dev b copy'])
  for (const d of devices) {
    assert.equal(d.addr, ''); assert.equal(d.http, ''); assert.deepEqual(d.wans, []); assert.deepEqual(d.dates, []); assert.deepEqual(d.asset, {})
    assert.deepEqual(d.maint, { on: false, until: 0 }); assert.equal(d.paused, false)
    assert.deepEqual(d.tcp, [443]); assert.equal(d.snmp, 'p1'); assert.equal(d.notes, 'n')
  }
  assert.deepEqual(links.map(l => [l.a, l.b, l.label, l.portA, l.portB, l.dep]), [[devices[0].id, devices[1].id, 'uplink', 'port1', 'Gi1/0/1', true]])
  devices[0].tcp.push(22)
  assert.deepEqual(cfg.devices[0].tcp, [443], 'the copy does not share arrays with the original')
  assert.equal(P.clipOf(cfg, ['zz'], 'm1'), null)
  assert.deepEqual(P.paste(null, 'm1', [0, 0], uid), { devices: [], links: [] })
})

test('moveTo moves devices off this map, keeping their shape, under what is there', () => {
  const cfg = {
    devices: [dev('a', { m1: [100, 100] }), dev('b', { m1: [230, 210] }), dev('x', { m2: [0, 0] }), dev('y', { m2: [400, 200] })],
    zones: [{ id: 'z', map: 'm2', x: -100, y: -100, w: 50, h: 50 }], maps: [{ id: 'm1' }, { id: 'm2' }, { id: 'm3', parent: 'm2', at: [0, 600] }],
  }
  const placed = P.moveTo(cfg, ['a', 'b'], 'm2', { from: 'm1' })
  assert.equal(placed, 2)
  const [a, b] = cfg.devices
  assert.deepEqual(Object.keys(a.pos), ['m2'])
  assert.deepEqual(a.pos.m2, [-100, 710]) // left edge of what is there, 110 under the lowest thing (the map box at 600)
  assert.deepEqual([b.pos.m2[0] - a.pos.m2[0], b.pos.m2[1] - a.pos.m2[1]], [130, 110], 'same shape')
})

test('moveTo with keep also shows them there and leaves them here', () => {
  const cfg = { devices: [dev('a', { m1: [100, 100] }), dev('b', { m1: [200, 100], m2: [50, 50] })], zones: [], maps: [] }
  assert.equal(P.moveTo(cfg, ['a', 'b'], 'm2', { from: 'm1', keep: true }), 1)
  assert.deepEqual(cfg.devices[0].pos, { m1: [100, 100], m2: [50, 160] })
  assert.deepEqual(cfg.devices[1].pos, { m1: [200, 100], m2: [50, 50] }, 'a device already there stays where it is')
})

test('moveTo with no map to leave takes them off every other map', () => {
  const cfg = { devices: [dev('a', { m1: [0, 0], m2: [5, 5], m3: [9, 9] })], zones: [], maps: [] }
  P.moveTo(cfg, ['a'], 'm4')
  assert.deepEqual(cfg.devices[0].pos, { m4: [0, 0] })
})

test('reorder moves a top map before another, or to the end', () => {
  const maps = [{ id: 'a' }, { id: 'b' }, { id: 'c' }]
  assert.deepEqual(P.reorder(maps, 'c', 'a').map(m => m.id), ['c', 'a', 'b'])
  assert.deepEqual(P.reorder(maps, 'a', '').map(m => m.id), ['b', 'c', 'a'])
  assert.deepEqual(P.reorder(maps, 'a', 'a').map(m => m.id), ['a', 'b', 'c'])
  assert.deepEqual(P.reorder(maps, 'zz', 'a').map(m => m.id), ['a', 'b', 'c'])
})

test('asText gives rows that Paste a list reads back', () => {
  assert.equal(P.asText([{ name: 'Branch 1', addr: '192.0.2.1' }, { name: 'Printer', addr: '' }, { name: '', addr: '' }]), 'Branch 1\t192.0.2.1\nPrinter')
})

test('score: whole name beats start, start beats a word, a word beats inside', () => {
  const s = f => P.score('core', [f])
  assert.ok(s('core') > s('core switch'))
  assert.ok(s('core switch') > s('hq core'))
  assert.ok(s('hq core') > s('hqcore'))
  assert.ok(s('hqcore') > 0)
  assert.equal(s('branch'), 0)
})

test('score: every word typed must match some field', () => {
  assert.ok(P.score('branch 7', ['Branch 7 FW', '10.7.0.1']) > 0)
  assert.equal(P.score('branch 9', ['Branch 7 FW', '10.7.0.1']), 0)
  assert.ok(P.score('fw 10.7', ['Branch 7 FW', '10.7.0.1']) > 0, 'name and address together')
  assert.equal(P.score('', ['anything']), 0)
})

test('score: an address typed from its start ranks above one that only contains it', () => {
  const a = P.score('10.1', ['x', '10.1.0.1']), b = P.score('10.1', ['x', '110.1.2.3'])
  assert.ok(a > b && b > 0)
})

test('score: Arabic matches whichever alef or final letter was typed', () => {
  assert.ok(P.score('احمد', ['أحمد']) > 0)
  assert.ok(P.score('مدينه', ['مدينة نصر']) > 0)
  assert.ok(P.score('BRANCH', ['branch 1']) > 0, 'case does not matter')
})

test('rank keeps the best first, adds boosts, and keeps ties in order', () => {
  const items = [{ fields: ['Printer 2'], id: 'p2' }, { fields: ['Printer'], id: 'p' }, { fields: ['Laser printer'], id: 'l' }, { fields: ['Switch'], id: 's' }, { fields: ['Printer 3'], id: 'p3' }]
  assert.deepEqual(P.rank('printer', items).map(i => i.id), ['p', 'p2', 'p3', 'l'])
  assert.deepEqual(P.rank('printer', items, 2).map(i => i.id), ['p', 'p2'])
  items[2].boost = 100
  assert.equal(P.rank('printer', items)[0].id, 'l')
})

test('longest puts the oldest first and unknown times last', () => {
  const list = [{ id: 'a', t: 300 }, { id: 'b', t: 0 }, { id: 'c', t: 100 }, { id: 'd', t: 200 }]
  assert.deepEqual(P.longest(list, d => d.t).map(d => d.id), ['c', 'd', 'a', 'b'])
  assert.deepEqual(list.map(d => d.id), ['a', 'b', 'c', 'd'], 'the list given is not changed')
})
