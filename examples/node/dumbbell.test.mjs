// dumbbell.test.mjs: dumbbells, dots over the same categories joined by a
// line in each, against Go's rules (plot/dumbbell_test.go).
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { render } from './render.mjs'
import { elProblems, parseChart, select, text } from './testing.mjs'

const states = { categories: ['Ohio', 'Iowa', 'Utah', 'Texas'] }
const mark = (name, y, extra = {}) => ({ type: 'dumbbell', name, x: states, y, ...extra })
const pair = [mark('2020', [46, 58, 50, null]), mark('2025', [58, 47, 50, 55])]
const chartOf = (marks, chart = {}) => ({ id: 'd', title: 'Share', width: 320, height: 200, y: { unit: '%' }, ...chart, marks })
const draw = (marks, chart) => {
  const f = parseChart(render(chartOf(marks, chart)))
  if (chart?.horizontal) assert.deepEqual(elProblems(f), [])
  return f
}
const texts = (f, q) => select(f.root, q).map(text)
const desc = (f) => texts(f, 'desc')[0]
const at = (el) => (el.name === 'circle' ? [el.attrs.cx, el.attrs.cy] : /^M([^,]+),([^H]+)H/.exec(el.attrs.d).slice(1)).map(Number)

test('two dumbbells: a link per category, and the change from the first in the second\'s values', () => {
  const f = draw(pair)
  assert.equal(f.tips.mode, 'band')
  assert.deepEqual(f.tips.rows.map((r) => r.v.map((v) => v[2])), [['46%', '58%; Change +12%'], ['58%', '47%; Change −11%'], ['50%', '50%; Change 0%'], ['–', '55%']])
  // Utah's dots are level, and Texas has one: neither has a link.
  assert.deepEqual(select(f.root, 'path.hp-link').length, 2)
  assert.equal(f.root.children.find((el) => el.attrs?.class === 'hp-marks').children[0].attrs['pointer-events'], 'none') // the links, under every series
  assert.match(desc(f), /^Dumbbell chart comparing 2020 and 2025 across 4 categories from Ohio to Texas: 2025 is higher in 1, lower in 1, equal in 1\. 1 category lacks a value\. Y axis /)
  assert.deepEqual(select(f.table, 'thead th').map((el) => el.attrs['data-hp-part']), [undefined, undefined, '', 'Change'])
  // Three have plain values, and no change to tell.
  const three = draw([...pair, mark('2030', [1, 2, 3, 4])])
  assert.deepEqual(three.tips.rows[0].v.map((v) => v[2]), ['46%', '58%', '1%'])
  assert.match(desc(three), /^Dumbbell chart comparing 3 series \(2020, 2025, 2030\) across 4 categories from Ohio to Texas\. 1 category lacks a value\. /)
})

test('every series has a shape of its own', () => {
  const shapes = (...own) => {
    const f = draw(own.map((symbol, i) => mark(`s${i}`, [1, 2, 3, 4], { symbol })))
    const drawn = select(f.root, 'g.hp-series').map((el) => el.attrs['data-hp-symbol'] ?? 'circle')
    assert.deepEqual(select(f.root, '.hp-key').map((el) => el.attrs['data-hp-symbol'] ?? el.name), drawn)
    return drawn
  }
  assert.deepEqual(shapes('', ''), ['circle', 'diamond'])
  assert.deepEqual(shapes('', 'circle', 'square', ''), ['diamond', 'circle', 'square', 'triangle'])
  assert.deepEqual(shapes('circle', 'circle'), ['circle', 'circle'])
  assert.deepEqual(shapes(...Array(8).fill('')), ['circle', 'diamond', 'square', 'triangle', 'triangle-down', 'x', 'circle', 'diamond'])
})

test('dots at one value stand side by side, in either direction', () => {
  const marks = [mark('a', [5, 1, 1, 1]), mark('b', [5, 9, 1, 9]), mark('c', [5, 9, 9, 1])]
  for (const horizontal of [false, true]) {
    const f = draw(marks, { horizontal })
    const dots = select(f.root, 'g.hp-series').map((g) => select(g, '.hp-dot').map(at))
    const [across, along] = horizontal ? [1, 0] : [0, 1]
    assert.equal(new Set(dots.map((d) => d[0][along])).size, 1) // Ohio's are level
    assert.deepEqual([1, 2].map((s) => Math.round(dots[s][0][across] - dots[s - 1][0][across])), [12, 12])
    // In Iowa b and c meet, and a stands alone in the middle between them.
    assert.equal(Math.round(2 * dots[0][1][across]), Math.round(dots[1][1][across] + dots[2][1][across]))
  }
})

test('horizontal dumbbells: a row per category, the link along the values', () => {
  const f = draw(pair, { horizontal: true, height: undefined })
  assert.equal(select(f.root, 'path.hp-hit').length, 4)
  assert.match(select(f.root, 'path.hp-link')[0].attrs.d, /^M[\d.]+,[\d.]+H[\d.]+$/)
  assert.match(desc(f), /^Horizontal dumbbell chart comparing 2020 and 2025 .* 1 category lacks a value\. Values 45 to 60%\.$/)
})

test('a log axis is allowed, as the values are places', () => {
  const f = draw([mark('a', [1, 10, -1, 1000]), mark('b', [10, 10, 100, 1])], { y: { log: true } })
  assert.match(f.root.attrs['data-hp-y'], /^log /)
  assert.match(desc(f), /1 value at or below zero is not shown\.$/)
  assert.match(desc(draw([mark('a', [-1, -1, -1, -1]), mark('b', [0, 0, 0, 0])], { y: { log: true } })), / No data\. 8 values at or below zero are not shown\.$/)
})

test('what a dumbbell refuses', () => {
  const y = [1, 2, 3, 4]
  for (const [marks, want] of [
    [[mark('a', y)], 'render: mark 0 (dumbbell): a dumbbell chart needs 2 or more dumbbell marks'],
    [[mark('a', y), mark('b', y, { x: { categories: ['Iowa', 'Ohio', 'Utah', 'Texas'] } })], 'render: mark 1 (dumbbell): x differs from mark 0\'s; dumbbell marks share their categories'],
    [[mark('a', y), mark('b', y), { type: 'dot', x: states, y }], 'render: mark 2 (dot) cannot share a chart with mark 0 (dumbbell): a dumbbell shares a chart only with other dumbbells, rules and annotations'],
    [[mark('a', y), mark('b', y, { symbol: 'star' })], 'render: mark 1 (dumbbell): symbol "star" is not a symbol (circle, square, x, triangle, triangle-down, diamond)'],
    [[mark('a', y, { x: { floats: y } })], 'render: mark 0 (dumbbell) needs x categories'],
    [Array.from({ length: 9 }, () => mark('a', y)), 'render: at most 8 series per chart'],
  ]) {
    assert.throws(() => render(chartOf(marks)), { name: 'RangeError', message: want })
  }
})
