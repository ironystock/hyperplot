// radar.test.mjs: radars, series as outlines over spokes in mode "el"
// (spec §3.5.1), against Go's fixture and rules (plot/radar_test.go).
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { render } from './render.mjs'
import { elProblems, fixture, parseChart, select, text } from './testing.mjs'

const spokes = { categories: ['Speed', 'Power', 'Range', 'Cost'] }
const radar = (y, extra = {}) => ({ type: 'radar', name: '2025', x: spokes, y, ...extra })
const chartOf = (marks, chart = {}) => ({ id: 'r', title: 'Cars', width: 320, height: 240, ...chart, marks })
const draw = (marks, chart) => {
  const f = parseChart(render(chartOf(marks, chart)))
  assert.deepEqual(elProblems(f), [])
  return f
}
const texts = (f, q) => select(f.root, q).map(text)
const desc = (f) => texts(f, 'desc')[0]
const shape = (d) => d.replace(/[-\d.,]+/g, '')

test('radar-el: the chart and the table equal the reference\'s, byte for byte', () => {
  const { svg, table } = render(JSON.parse(fixture('radar-el/input.json')).chart)
  assert.equal(svg, fixture('radar-el/chart.svg'))
  assert.equal(table, fixture('radar-el/table.html'))
})

test('an outline is closed over whole data, and open where a value is missing', () => {
  const outline = (y, extra) => {
    const f = draw([radar(y, extra)])
    return { line: select(f.root, 'path.hp-radar').map((el) => shape(el.attrs.d)), wash: select(f.root, 'path.hp-area').map((el) => shape(el.attrs.d)), dots: select(f.root, 'circle.hp-dot').length }
  }
  assert.deepEqual(outline([1, 2, 3, 4], { fill: true }), { line: ['MLLLZ'], wash: ['MLLLZ'], dots: 4 })
  assert.deepEqual(outline([1, null, 3, 4], { fill: true }), { line: ['MLL'], wash: ['MLLLZ'], dots: 3 }) // over 12 o'clock
  assert.deepEqual(outline([1, null, 3, null], { fill: true }), { line: [], wash: [], dots: 2 })
  assert.deepEqual(outline([null, null, null, null]), { line: [], wash: [], dots: 0 })
  // Below the centre is missing too; past a fixed rim is on it, with its own text.
  const f = draw([radar([-1, 2, 30, 4])], { y: { domain: [0, 10] } })
  assert.deepEqual(f.tips.rows.map((r) => r.v[0][2]), ['–', '2', '30', '4'])
  assert.equal(desc(f), 'Radar chart of 2025, over 4 spokes: Speed, Power, Range, Cost. Values 2 to 30, on one scale from 0 to 10 for every spoke. 1 value past the rim. 1 value missing.')
})

test('a scale fixed by y.domain has two numbers', () => {
  const marks = [radar([1, 2, 3, 4])]
  assert.equal(render(chartOf(marks, { y: { domain: [5, 0] } })).svg, render(chartOf(marks, { y: { domain: [0, 5] } })).svg)
  for (const domain of [['0', '5'], [0, '5'], [NaN, 5], [0, Infinity], [0]]) {
    assert.throws(() => render(chartOf(marks, { y: { domain } })), /^RangeError: render: y\.domain \[.*\] must be two finite numbers within ±1e300/)
  }
  assert.throws(() => render(chartOf(marks, { y: { domain: ['0', 5] } })), /y\.domain \["0", 5\]/) // it shows which is text
})

test('the spokes are the categories of every series, in their first order', () => {
  const f = draw([radar([1, 2, 3], { x: { categories: ['a', 'b', 'c'] } }), radar([4, 5, 6], { name: '', x: { categories: ['d', 'c', 'a'] } })])
  assert.deepEqual(f.tips.rows.map((r) => [r.t, ...r.v.map((v) => v[2])]), [['a', '1', '6'], ['b', '2', '–'], ['c', '3', '5'], ['d', '–', '4']])
  assert.deepEqual(texts(f, 'text.hp-legend-label'), ['2025', 'Series 2'])
  assert.equal(select(f.root, 'path.hp-hit').length, 4)
})

test('a radar without spokes, and one too small for names', () => {
  const f = draw([radar([], { x: { categories: [] } })])
  assert.deepEqual([texts(f, 'text.hp-empty'), desc(f)], [['No data'], 'Radar chart of 2025. No data.'])
  assert.equal(select(f.root, 'path.hp-radar').length, 0)
  assert.equal(select(draw([radar([1, 2, 3, 4])], { width: 60, height: 50 }).root, 'text.hp-tick').length, 0)
})

test('what a radar refuses', () => {
  const y = [1, 2, 3, 4]
  for (const [marks, chart, want] of [
    [[radar([1, 2], { x: { categories: ['a', 'b'] } })], {}, 'render: the chart has 2 spokes; a radar needs 3 to 12'],
    [[radar([1, 2])], {}, 'render: mark 0 (radar "2025"): x has 4 values but y has 2'],
    [[radar(y, { x: { floats: y } })], {}, 'render: mark 0 (radar "2025"): needs x categories'],
    [[radar(y, { x: { categories: ['a', 'b', 'c', 'a'] } })], {}, 'render: mark 0 (radar "2025"): lists a category twice'],
    [Array.from({ length: 6 }, () => radar(y)), {}, 'render: 6 radar series; at most 5 outlines can be told apart, so use small multiples'],
    [[radar(y)], { y: { log: true } }, 'render: a radar needs a linear y axis; a log axis has no zero for the centre'],
    [[radar(y), { type: 'rule', y: 1 }], {}, 'render: mark 1 (rule) cannot share a chart with mark 0 (radar "2025"): a radar shares one only with other radars'],
  ]) {
    assert.throws(() => render(chartOf(marks, chart)), { name: 'RangeError', message: want })
  }
})
