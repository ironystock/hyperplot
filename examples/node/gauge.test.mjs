// gauge.test.mjs: gauges, one value on a scale over half a ring (spec
// §3.5.1), against Go's fixture and rules (plot/gauge_test.go).
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { render } from './render.mjs'
import { elProblems, fixture, parseChart, select, text } from './testing.mjs'

const ranges = [{ to: 50, label: 'Low' }, { to: 80, label: 'Good' }, { to: 100, label: 'High' }]
const gauge = (value, extra = {}) => ({ type: 'gauge', name: 'CPU', value, max: 100, ...extra })
const chartOf = (marks, chart = {}) => ({ id: 'g', title: 'Load', width: 240, height: 160, y: { unit: '%' }, ...chart, marks })
const draw = (mark, chart) => {
  const f = parseChart(render(chartOf([mark], chart)))
  assert.deepEqual(elProblems(f), [])
  return f
}
const value = (f) => f.tips.rows[0].v[0][2]
const desc = (f) => text(select(f.root, 'desc')[0])
const count = (f, q) => select(f.root, q).length

test('gauge-el: the chart and the table equal the reference\'s, byte for byte', () => {
  const { svg, table } = render(JSON.parse(fixture('gauge-el/input.json')).chart)
  assert.equal(svg, fixture('gauge-el/chart.svg'))
  assert.equal(table, fixture('gauge-el/table.html'))
})

test('what a gauge reads: its value, target, range and scale, or no data', () => {
  for (const [mark, want] of [
    [gauge(72), '72%; Scale 0% to 100%'],
    [gauge(72, { target: 80, ranges }), '72%; Target 80%; Range Good; Scale 0% to 100%'],
    [gauge(0, { target: 0 }), '0%; Target 0%; Scale 0% to 100%'], // 0 is a value
    [gauge(50, { ranges }), '50%; Range Low; Scale 0% to 100%'], // a range holds its end
    [gauge(90, { ranges: ranges.slice(0, 2) }), '90%; Range above Good; Scale 0% to 100%'],
    [gauge(60, { ranges: [{ to: 50 }, { to: 80 }] }), '60%; Range 50–80%; Scale 0% to 100%'],
    [gauge(-20, { min: -50, max: 0, ranges: [{ to: -10 }] }), '−20%; Range −50 to −10%; Scale −50% to 0%'],
    [gauge(-1, { ranges }), '−1%; Range below the scale; Scale 0% to 100%'],
    [gauge(140, { ranges, target: 120 }), '140%; Target 120%; Range above the scale; Scale 0% to 100%'],
    [gauge(null, { ranges, target: 80 }), '–'],
    [gauge(NaN), '–'],
    [gauge(undefined), '–'],
  ]) {
    assert.equal(value(draw(mark)), want)
  }
  assert.equal(value(draw(gauge(72), { y: { format: (v) => (v === 72 ? '–' : `${v} pt`) } })), 'Scale 0 pt to 100 pt') // a formatter's dash is no value
})

test('what of a gauge is drawn', () => {
  const full = draw(gauge(72, { target: 80, ranges }))
  assert.equal(count(full, 'path.hp-range'), 3)
  assert.equal(count(full, 'path.hp-range-edge'), 1)
  assert.equal(count(full, 'path.hp-target'), 1)
  assert.equal(count(full, 'path.hp-gauge-track'), 0) // the ranges cover the scale
  assert.equal(count(full, 'g.hp-legend-item'), 5)

  const bare = draw(gauge(72))
  assert.deepEqual(['path.hp-gauge-track', 'path.hp-gauge-value', 'path.hp-target', 'path.hp-range', 'g.hp-legend'].map((q) => count(bare, q)), [1, 1, 0, 0, 0])

  // Without a value there is a message, and the rest keeps its place; a
  // target off the scale is read, not drawn; a value off it fills the scale.
  const none = draw(gauge(null, { ranges, target: 80 }))
  assert.equal(count(none, 'text.hp-empty'), 1)
  assert.equal(count(none, 'path.hp-gauge-value'), 0)
  assert.equal(none.root.attrs['data-hp-plot'], full.root.attrs['data-hp-plot'])
  assert.equal(count(draw(gauge(10, { target: 120 })), 'path.hp-target'), 0)
  const arc = (v) => select(draw(gauge(v)).root, 'path.hp-gauge-value')[0]?.attrs.d
  assert.equal(arc(140), arc(100))
  assert.equal(arc(0), undefined)

  // Neither CSS nor the tween companion can interpolate an arc.
  assert.equal(draw(gauge(72), { animate: true }).root.attrs.class, 'hp')
})

test('the description of a gauge, and its name', () => {
  assert.equal(desc(draw(gauge(72, { target: 80, ranges }))), 'Gauge: CPU 72% on a scale of 0% to 100%. Target 80%. Range: Good (50–80%).')
  assert.equal(desc(draw(gauge(null, { target: 80, ranges }))), 'Gauge: CPU on a scale of 0% to 100%. No data. Target 80%.')
  const named = (name, label) => draw(gauge(1, { name }), { y: { label } }).tips.rows[0].t
  assert.equal(named('', 'Load'), 'Load')
  assert.equal(named(undefined, undefined), 'Series 1')
})

test('a gauge that cannot be drawn is an error that names it', () => {
  const at = 'render: mark 0 (gauge "CPU"): '
  for (const [marks, want] of [
    [[gauge(1), gauge(2)], 'render: mark 1 (gauge "CPU") cannot share a chart with mark 0 (gauge "CPU"): a gauge is drawn alone'],
    [[{ type: 'rule', y: 1 }, gauge(2)], 'render: mark 1 (gauge "CPU") cannot share a chart with mark 0 (rule): a gauge is drawn alone'],
    [[gauge(1, { max: undefined })], `${at}min 0 is not less than max 0`],
    [[gauge(1, { max: Infinity })], `${at}min and max must be finite`],
    [[gauge(1, { ranges: [{ to: 0 }] })], `${at}range 1 ends at 0, outside the scale from 0 to 100`],
    [[gauge(1, { ranges: [{ to: 101 }] })], `${at}range 1 ends at 101, outside the scale from 0 to 100`],
    [[gauge(1, { ranges: [{ to: 50 }, { to: 50 }] })], `${at}range 2 ends at 50, not above range 1's 50`],
    [[gauge(1, { ranges: [{ to: null }] })], `${at}range 1's to is not finite`],
    [[gauge(1, { ranges: [1, 2, 3, 4, 5, 6].map((to) => ({ to })) })], `${at}6 ranges; at most 5 can be told apart (3 is usual)`],
    [[gauge(1, { slot: 9 })], 'render: pinned slots must be distinct whole numbers from 1 to 8'],
  ]) {
    assert.throws(() => render(chartOf(marks)), (err) => err instanceof RangeError && err.message === want, want)
  }
})
