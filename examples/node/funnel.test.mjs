// funnel.test.mjs: funnels, rows of bars from a middle line with the
// conversions between them (spec §3.5.1, plot/funnel_test.go).
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { conversion } from './funnel.mjs'
import { render } from './render.mjs'
import { elProblems, fixture, parseChart, select, text } from './testing.mjs'

const funnel = (y, extra = {}) => ({ type: 'funnel', name: 'People', x: { categories: y.map((_, i) => ['Visit', 'Sign up', 'Trial', 'Pay', 'Stay'][i]) }, y, ...extra })
const chartOf = (marks, chart = {}) => ({ id: 'f', title: 'Steps', width: 400, ...chart, marks })
const draw = (mark, chart) => {
  const f = parseChart(render(chartOf([mark], chart)))
  assert.deepEqual(elProblems(f), [])
  return f
}

test('funnel-el: the chart and the table equal the reference\'s, byte for byte', () => {
  const { svg, table } = render(JSON.parse(fixture('funnel-el/input.json')).chart)
  assert.equal(svg, fixture('funnel-el/chart.svg'))
  assert.equal(table, fixture('funnel-el/table.html'))
})

test('a funnel\'s errors name the mark', () => {
  const bar = { type: 'bar', name: 'b', x: { categories: ['a'] }, y: [1] }
  for (const [marks, want, chart] of [
    [[funnel([1]), bar], 'mark 1 (bar "b") cannot share a chart with mark 0 (funnel "People"): a funnel is drawn alone'],
    [[bar, funnel([1])], 'mark 1 (funnel "People") cannot share a chart with mark 0 (bar "b"): a funnel is drawn alone'],
    [[funnel([1]), funnel([1])], 'mark 1 (funnel "People") cannot share a chart with mark 0 (funnel "People"): a funnel is drawn alone'],
    [[funnel([1]), { type: 'rule', y: 1 }], 'mark 1 (rule) cannot share a chart with mark 0 (funnel "People"): a funnel is drawn alone'],
    [[{ type: 'funnel', x: { floats: [1] }, y: [1] }], 'mark 0 (funnel): a funnel needs x categories'],
    [[{ type: 'funnel', x: { categories: ['a', 'b'] }, y: [1] }], 'mark 0 (funnel): x has 2 values but y has 1'],
    [[{ type: 'funnel', x: { categories: ['a', 'a'] }, y: [1, 2] }], 'mark 0 (funnel): category "a" appears more than once'],
    [[funnel([1])], 'mark 0 (funnel "People"): a funnel needs a linear y axis; a log axis has no zero', { y: { log: true } }],
  ]) {
    assert.throws(() => render(chartOf(marks, chart)), (err) => err instanceof RangeError && err.message === `render: ${want}`, want)
  }
})

test('a funnel\'s readings: the value, then its conversion from the stage before that has one, and from the first', () => {
  const f = draw(funnel([1200, 480, null, 31, 0]))
  assert.deepEqual(f.tips.rows.map((r) => r.v[0][2]), ['1200', '480; Conversion 40%; Overall 40%', '–', '31; Conversion 6.46%; Overall 2.58%', '0; Conversion 0%; Overall 0%'])
  assert.deepEqual(select(f.root, 'path.hp-hit').length, 5) // a missing stage keeps its row
  const none = draw(funnel([null, null]))
  assert.equal(select(none.root, 'text.hp-empty').length, 1)
})

test('conversion: three significant digits, and none without a base', () => {
  for (const [v, from, want] of [[1, 3, '33.3%'], [2, 3, '66.7%'], [1, 1, '100%'], [999.6, 1000, '100%'], [31, 1200, '2.58%'], [1, 30000, '0.00333%'],
    [12345, 1000, '1230%'], [0, 5, '0%'], [5, 0, null], [0, 0, null], [1e300, 5e-324, null], [5e-324, 1e300, '0%']]) {
    assert.equal(conversion(v, from), want, `${v} of ${from}`)
  }
})

test('a funnel\'s bars are centred, as wide as their share of the largest', () => {
  const f = draw(funnel([100, 50, 0]))
  const [L, , R] = f.root.attrs['data-hp-plot'].split(' ').map(Number)
  const bars = select(f.root, 'path.hp-bar').map((p) => {
    const xs = [...p.attrs.d.matchAll(/[MHA]([^MHVAZ]*)/g)].map(([m, a]) => { const n = a.split(',').map(Number); return m[0] === 'A' ? n[5] : n[0] })
    return [Math.min(...xs), Math.max(...xs)]
  })
  assert.equal(bars.length, 3)
  for (const [x0, x1] of bars) assert.ok(Math.abs((x0 + x1) / 2 - (L + R) / 2) < 0.02, `${x0} ${x1}`)
  assert.ok(Math.abs((bars[0][1] - bars[0][0]) - 2 * (bars[1][1] - bars[1][0])) < 0.05)
  assert.ok(bars[2][1] - bars[2][0] < 0.01)
})

test('a funnel ignores stack and horizontal: it always runs down', () => {
  const marks = [funnel([3, 2, 1])]
  const plain = render(chartOf(marks))
  assert.deepEqual(render(chartOf(marks, { horizontal: true, stack: true })), plain)
  assert.equal(text(select(parseChart(plain).table, 'thead th')[0]), 'Stage')
})
