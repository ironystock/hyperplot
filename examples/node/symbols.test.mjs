// symbols.test.mjs: dots drawn as symbols, and the classes and keys of
// single points (spec §3.3, §3.5).
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { render } from './render.mjs'
import { SYMBOL_NAMES, symbolKeyPath, symbolPath, symbolReach } from './symbols.mjs'
import { fixture, parseChart, parseXml, select } from './testing.mjs'

const dots = (extra, chart = {}) => ({
  id: 's', title: 'S', width: 300, height: 200, x: { domain: [0, 10] }, y: { domain: [0, 10] }, ...chart,
  marks: [{ type: 'dot', name: 'a', x: { floats: [1, 5, 9] }, y: [1, 5, 9], ...extra }],
})
const draw = (chart) => parseChart(render(chart))
const names = SYMBOL_NAMES.filter((n) => n !== 'circle')

test('symbol paths equal the reference\'s, whatever their centre', () => {
  const paths = select(parseXml(fixture('dot-symbols-xy/chart.svg')), 'path.hp-dot')
  assert.equal(new Set(paths.map((p) => p.attrs['data-hp-symbol'])).size, names.length)
  for (const { attrs } of paths) {
    const [, cx, cy] = /^M([^,]+),([^H]+)H/.exec(attrs.d).map(Number)
    assert.equal(symbolPath(attrs['data-hp-symbol'], cx, cy, 4), attrs.d)
  }
})

test('every symbol has the area of its circle, and its own number of corners', () => {
  const counts = names.map((n) => {
    const p = symbolPath(n, 0, 0, 100).split('V0')[1].slice(1, -1).split('L').map((c) => c.split(',').map(Number))
    const area = p.reduce((a, [x, y], i) => a + (x * p[(i + 1) % p.length][1] - p[(i + 1) % p.length][0] * y) / 2, 0)
    assert.ok(Math.abs(Math.abs(area) - Math.PI * 1e4) < 5, `${n}: area ${area}`)
    return p.length
  })
  assert.equal(new Set(counts).size, counts.length)
})

test('a point\'s symbol goes before its series\'; "" takes the series\' and "circle" a circle', () => {
  const f = draw(dots({ symbol: 'triangle', symbols: ['', 'circle', 'x'] }))
  const [t, c, x] = select(f.root, 'g.hp-series > .hp-dot')
  assert.deepEqual([t.attrs['data-hp-symbol'], c.name, x.attrs['data-hp-symbol']], ['triangle', 'circle', 'x'])
  assert.deepEqual([t.attrs['paint-order'], x.attrs['paint-order']], [undefined, 'stroke']) // an x's ring is outside its thin arms
  assert.equal(select(f.root, 'g.hp-series[data-hp-symbol="triangle"]').length, 1)
  assert.equal(select(f.root, '.hp-dot > title').length, 3)
  // Single points' symbols do not mark the series.
  assert.equal(select(draw(dots({ symbols: ['x', '', ''] })).root, 'g.hp-series[data-hp-symbol]').length, 0)
})

test('legend: a series\' symbol is its key, and circles stand beside it', () => {
  const chart = dots({ symbol: 'diamond' })
  chart.marks.push({ type: 'dot', name: 'b', x: { floats: [2] }, y: [2], symbols: ['x'] })
  const f = draw(chart)
  assert.equal(select(f.root, 'g.hp-legend path.hp-key.hp-s1')[0].attrs.d, symbolKeyPath('diamond', 5, 9, 4))
  assert.equal(select(f.root, 'g.hp-legend circle.hp-key.hp-s2').length, 1)
  // Without a series symbol the keys stay swatches.
  delete chart.marks[0].symbol
  assert.equal(select(draw(chart).root, 'g.hp-legend rect.hp-key').length, 2)
})

test('the clip makes room for a symbol\'s reach, and labels clear it', () => {
  const pad = (f) => Number(f.root.attrs['data-hp-plot'].split(' ')[0]) - Number(select(f.root, 'clipPath > rect')[0].attrs.x)
  assert.equal(pad(draw(dots({}))), 6)
  assert.ok(Math.abs(pad(draw(dots({ symbols: ['', '', 'triangle'] }))) - (symbolReach('triangle', 4) + 2)) < 0.011)
  const x = (m) => Number(select(draw(dots({ labels: ['p', '', ''], ...m })).root, 'text.hp-dot-label')[0].attrs.x)
  assert.ok(x({ symbol: 'triangle' }) > x({}))
})

test('classes and keys: on points and labels, in p and as entry keys', () => {
  const m = { classes: ['late  gone', '', ''], keys: ['k"1', '', 'k3'], labels: ['p', '', ''] }
  const f = draw(dots(m))
  assert.equal(select(f.root, 'circle.hp-dot.late.gone[data-hp-key]')[0].attrs['data-hp-key'], 'k"1')
  assert.equal(select(f.root, 'text.hp-dot-label.late.gone').length, 1)
  assert.deepEqual(f.tips.rows.map((r) => r.p), ['k"1', undefined, 'k3'])
  // In mode x a row's entry carries the key its points share, or none.
  const chart = dots({ x: { floats: [1, 1, 2] }, y: [1, 2, 3], keys: ['k', 'k', ''] })
  chart.marks.push({ type: 'dot', name: 'b', x: { floats: [1, 1] }, y: [3, 4], keys: ['a', 'b'] }, { type: 'line', name: 'l', x: { floats: [1, 2] }, y: [1, 2] })
  assert.deepEqual(draw(chart).tips.rows.map((r) => r.v.map((e) => e[3])), [['k', undefined, undefined], [undefined, undefined, undefined]])
})

test('keys that are numbers are written as strings, 0 included; null is no key', () => {
  const m = { keys: [0, 7, null] }
  const xy = draw(dots(m))
  assert.deepEqual(xy.tips.rows.map((r) => r.p), ['0', '7', undefined])
  assert.deepEqual(select(xy.root, '.hp-dot').map((d) => d.attrs['data-hp-key']), ['0', '7', undefined])
  const chart = dots(m)
  chart.marks.push({ type: 'line', name: 'l', x: { floats: [1, 5, 9] }, y: [1, 2, 3] })
  assert.deepEqual(draw(chart).tips.rows.map((r) => r.v[0][3]), ['0', '7', undefined])
})

test('structure errors, as in Go', () => {
  const bad = (m) => () => render(dots(m))
  assert.throws(bad({ symbol: 'star' }), /symbol "star" is not a symbol \(circle, square, x, triangle, triangle-down, diamond\)/)
  assert.throws(bad({ y: [1, null, 3], symbols: ['', 'star', ''] }), /symbols\[1\] "star"/) // also for a point that is not drawn
  assert.throws(bad({ symbols: ['x'] }), /symbols has 1 values but y has 3/)
  assert.throws(bad({ symbol: 'x', size: [1, 2, 3] }), /cannot be combined with size/)
  assert.throws(bad({ keys: ['a'] }), /keys has 1 values/)
  assert.throws(bad({ classes: ['', 'hp-x', ''] }), /classes\[1\].*reserved/)
})
