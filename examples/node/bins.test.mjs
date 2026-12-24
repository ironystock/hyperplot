// bins.test.mjs: histograms (spec §3.3, §3.5): bars over the intervals of
// a time or linear axis.
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { binAt, numberRange, spanWords, timeRange } from './bins.mjs'
import { heading, render } from './render.mjs'
import { fixture, fixtureProblems, parseChart, select, text } from './testing.mjs'
import { fnv1a } from './wire.mjs'

const T0 = Date.UTC(2026, 2, 3, 14)
const MIN = 60_000
const bins = (floats, y, extra) => ({ type: 'bins', name: 'n', edges: { floats }, y, ...extra })
const draw = (marks, chart = {}) => parseChart(render({ id: 'b', title: 'B', width: 400, height: 200, ...chart, marks }))
const span = (el) => /^M([-\d.]+),([-\d.]+)V([-\d.]+)H([-\d.]+)V/.exec(el.attrs.d).slice(1).map(Number)

test('the checker fails rows keyed by the intervals\' starts', () => {
  const frames = { 'frame-a': fixture('bins-time/frame-a.svg'), 'frame-b': fixture('bins-time/frame-b.svg') }
  assert.deepEqual(fixtureProblems('bins-time', frames), [])
  const starts = frames['frame-b'].replace('"k":"2026-03-03T14:07:30Z"', '"k":"2026-03-03T14:05:00Z"')
  assert.notEqual(starts, frames['frame-b'])
  assert.ok(fixtureProblems('bins-time', { ...frames, 'frame-b': starts }).some((p) => /tips k/.test(p)))
})

test('bars meet the plot\'s edges and share a gap; an id is its centre\'s', () => {
  const f = draw([bins([0, 1, 2, 3], [4, null, 2])])
  assert.equal(f.root.attrs['data-hp-x'], 'linear 0 3') // not rounded
  const [L, , R, B] = f.root.attrs['data-hp-plot'].split(' ').map(Number)
  const bars = select(f.root, 'path.hp-bar.hp-bin')
  assert.deepEqual(bars.map((b) => b.attrs.id), ['0.5', '2.5'].map((k) => `b-b-${fnv1a('n')}-${fnv1a(k)}`))
  assert.deepEqual([span(bars[0])[0], span(bars[0])[1], span(bars[1])[3]], [L + 0.5, B, R - 0.5])
  assert.deepEqual(f.tips.rows.map((r) => [r.t, r.k, r.v[0][2]]), [['0–1', '0.5', '4'], ['1–2', '1.5', '–'], ['2–3', '2.5', '2']])
  assert.equal(text(select(bars[0], 'title')[0]), 'n · 0–1: 4')
  // Narrow intervals keep no gap.
  const edges = Array.from({ length: 201 }, (_, i) => i)
  const [a, b] = select(draw([bins(edges, edges.slice(1).map(() => 1))]).root, 'path.hp-bin').map(span)
  assert.equal(a[3], b[0])
})

test('several bins stand side by side, or stack by interval', () => {
  const marks = [bins([0, 1, 2], [3, -1]), bins([0, 1, 2], [2, -4], { name: 'm' })]
  const g = select(draw(marks).root, 'path.hp-bin').map(span)
  assert.ok(g[0][3] < g[2][0] && g[2][3] < g[1][0])
  assert.ok(Math.abs((g[0][3] - g[0][0]) - (g[2][3] - g[2][0])) < 0.02)
  const f = draw(marks, { stack: true })
  const s = select(f.root, 'path.hp-bin').map(span)
  assert.deepEqual([s[0][0], s[0][3]], [s[2][0], s[2][3]])
  assert.ok(Math.abs(s[0][2] - s[2][1] - 2) < 0.02) // the gap between segments
  assert.equal(f.root.attrs['data-hp-y'], 'linear -5 5')
  assert.deepEqual(f.tips.rows.map((r) => r.v.map((e) => e[2])), [['3', '2'], ['-1', '-4']]) // raw values
})

test('a row at another mark\'s x reads the interval it falls in', () => {
  const f = draw([bins([0, 10, 20], [3, null]), { type: 'dot', name: 'd', x: { floats: [5, 7, 10, 20] }, y: [1, 1, 1, 1] }])
  assert.deepEqual(f.tips.rows.map((r) => [r.t, r.v[0][2]]), [['0–10', '3'], ['7', '3'], ['10', '–'], ['10–20', '–'], ['20', '–']])
  assert.deepEqual([0, 9.9, 10, 20, 21, -1].map((v) => binAt([0, 10, 20], v)), [0, 0, 1, 1, -1, -1])
})

test('headings: a unit once, a date once, whole days as days', () => {
  assert.equal(numberRange(10, 20, ' ms'), '10–20 ms')
  assert.equal(numberRange(-20, -10, ' ms'), '-20 to -10 ms')
  assert.equal(numberRange(0.1 + 0.2, 0.4, ''), '0.3–0.4')
  assert.equal(numberRange(1, 2, ' ms', (v) => `${v}s`), '1s–2s')
  const range = (a, w, format) => timeRange(a, a + w, [a, a + w], heading, format)
  assert.equal(range(T0, 5 * MIN), 'Mar 3, 14:00–14:05')
  assert.equal(range(T0, 1500), 'Mar 3, 14:00:00–14:00:01.5')
  assert.equal(range(T0 + 500, 500), 'Mar 3, 14:00:00.5–14:00:01')
  assert.equal(range(T0 + 595 * MIN, 5 * MIN), 'Mar 3, 23:55 – Mar 4, 00:00')
  assert.equal(range(T0 - 840 * MIN, 1440 * MIN), 'Mar 3')
  assert.equal(range(T0 - 840 * MIN, 7 * 1440 * MIN), 'Mar 3 – Mar 9')
  assert.equal(range(T0, MIN, (t) => String((t - T0) / MIN)), '0–1')
  assert.deepEqual([MIN * 5, 86_400_000, 90_000, 250].map(spanWords), ['5 minutes', '1 day', '90 seconds', '250 milliseconds'])
})

test('the description: intervals in the domain, and the axis when they do not span it', () => {
  assert.equal(draw([bins([0, 10, 20], [3, 4])]).desc, 'Histogram of n: 2 intervals from 0 to 20. Y axis 0 to 4.')
  assert.equal(draw([bins([0, 10, 20], [3, 4]), bins([0, 10, 20], [3, 4], { name: 'm' })], { x: { domain: [-10, 30], unit: ' s' } }).desc,
    'Histogram of n, m. 2 intervals from 0 to 20 s. X axis -10 to 30 s. Y axis 0 to 4.')
})

test('the description keeps the fraction of edges between seconds', () => {
  const f = draw([{ type: 'bins', name: 'n', edges: { times: [T0, T0 + 500, T0 + 1000, T0 + 1500] }, y: [1, 2, 3] }])
  assert.match(f.desc, /^Histogram of n: 3 intervals of 500 milliseconds from Mar 3, 14:00:00 to Mar 3, 14:00:01\.5\./)
})

test('no data yet: a bins without edges is an empty chart, on the other marks\' x', () => {
  const f = draw([{ type: 'bins', name: 'n', y: [] }])
  assert.equal(f.tips.mode, 'x')
  assert.equal(select(f.root, 'text.hp-empty').length, 1)
  assert.match(draw([{ type: 'bins', name: 'n' }, { type: 'line', name: 'l', x: { times: [T0, T0 + MIN] }, y: [1, 2] }]).root.attrs['data-hp-x'], /^time /)
})

test('structure errors, as in Go', () => {
  const bad = (...marks) => () => draw(marks)
  assert.throws(bad(bins([0, 1], [1, 2])), /edges has 2 values; want 3/)
  assert.throws(bad(bins([0, 1, 1], [1, 2])), /edges must increase \(edge 2, 1, is not above edge 1, 1\)/)
  assert.throws(bad(bins([0, 1, 3], [1, 2])), /evenly spaced \(interval 1 is 2 wide, interval 0 is 1\)/)
  assert.throws(bad(bins([0, null, 3], [1, 2])), /edges\[1\]/)
  assert.throws(bad({ type: 'bins', edges: { categories: ['a', 'b'] }, y: [1] }), /floats or times/)
  assert.throws(bad({ type: 'bins', edges: { times: [T0, T0 + MIN, T0 + 2 * MIN + 1] }, y: [1, 2] }), /evenly spaced/)
  assert.throws(bad(bins([0, 1, 2], [1, 2]), bins([0, 2, 4], [1, 2])), /edges differ from mark 0's/)
  assert.throws(bad(bins([0, 1], [1]), { type: 'bar', x: { categories: [] }, y: [] }), /one kind|cannot share/)
  assert.throws(bad(bins([0, 1], [1]), { type: 'candle', x: { floats: [1] }, open: [1], high: [1], low: [1], close: [1] }), /cannot share a chart/)
  bad(bins([0, 0.1, 0.2, 0.3, 0.4].map((v) => v + 1.7e9), [1, 1, 1, 1]))() // the edges' own rounding is not uneven
})
