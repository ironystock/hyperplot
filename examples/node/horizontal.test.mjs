// horizontal.test.mjs: charts with "horizontal", whose categories run down
// the left (spec §3.5.1), against Go's fixture and rules
// (plot/horizontal_test.go).
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { render } from './render.mjs'
import { elProblems, fixture, parseChart, select, text } from './testing.mjs'

const regions = { categories: ['North', 'South', 'West'] }
const bar = (name, ...y) => ({ type: 'bar', name, x: regions, y })
const dot = (name, ...y) => ({ type: 'dot', name, x: regions, y })
const chartOf = (marks, chart = {}) => ({ id: 'h', title: 'Revenue', width: 480, horizontal: true, ...chart, marks })
const draw = (marks, chart) => {
  const f = parseChart(render(chartOf(marks, chart)))
  assert.deepEqual(elProblems(f), [])
  return f
}
const plotOf = (f) => f.root.attrs['data-hp-plot'].split(' ').map(Number)
// extent returns the box [x0, y0, x1, y1] of a path of M, H, V, A and Z.
const extent = (d) => {
  let [x, y, x0, y0, x1, y1] = [0, 0, Infinity, Infinity, -Infinity, -Infinity]
  for (const [, cmd, args] of d.matchAll(/([MHVAZ])([^MHVAZ]*)/g)) {
    const a = args.split(',').map(Number)
    if (cmd === 'M') [x, y] = a
    else if (cmd === 'H') [x] = a
    else if (cmd === 'V') [y] = a
    else if (cmd === 'A') [x, y] = a.slice(5)
    ;[x0, y0, x1, y1] = [Math.min(x0, x), Math.min(y0, y), Math.max(x1, x), Math.max(y1, y)]
  }
  return [x0, y0, x1, y1]
}
const near = (a, b) => Math.abs(a - b) < 0.03

test('hbar-el: the chart and the table equal the reference\'s, byte for byte', () => {
  const { svg, table } = render(JSON.parse(fixture('hbar-el/input.json')).chart)
  assert.equal(svg, fixture('hbar-el/chart.svg'))
  assert.equal(table, fixture('hbar-el/table.html'))
})

// Each mark is drawn, or refused by an error that names it, in Go's words
// but for the names of the marks.
test('which marks a horizontal chart draws', () => {
  const y = [3, -1, null]
  const stats = [[1, 2, 3, 4, 9], [1, 2, 3, 4, 9], null]
  const cannot = (at, what) => `render: ${at}: a horizontal chart cannot draw ${what}; it draws bar, box, bullet, diverging, dot, dumbbell, funnel and units`
  const cats = (at) => `render: ${at}: a horizontal chart needs categories x values`
  const b = bar('b', 1, 2, 3)
  for (const [marks, want] of [
    [[{ type: 'line', name: 'l', x: regions, y }], cannot('mark 0 (line "l")', 'a line')],
    [[b, { type: 'line', x: regions, y }], cannot('mark 1 (line)', 'a line')],
    [[{ type: 'area', name: 'a', x: { floats: [1, 2, 3] }, y }], cannot('mark 0 (area "a")', 'an area')],
    [[{ type: 'bins', name: 'n', edges: { floats: [0, 1] }, y: [1] }], cannot('mark 0 (bins "n")', 'bins')],
    [[{ type: 'waterfall', name: 'w', x: regions, y }], cannot('mark 0 (waterfall "w")', 'a waterfall')],
    [[{ type: 'candle', name: 'c', x: regions, open: y, high: y, low: y, close: y }], cannot('mark 0 (candle "c")', 'a candle')],
    [[{ type: 'cells', name: 'h', cellSize: 1, cols: 1 }], cannot('mark 0 (cells "h")', 'cells')],
    [[{ type: 'pie', name: 'p', x: regions, y }], cannot('mark 0 (pie "p")', 'a pie')],
    [[{ type: 'treemap', name: 't', x: regions, y }], cannot('mark 0 (treemap "t")', 'a treemap')],
    [[{ type: 'gauge', name: 'g', value: 1, max: 2 }], cannot('mark 0 (gauge "g")', 'a gauge')],
    [[{ type: 'heatmap', name: 'm', x: regions, rows: regions, y }], cannot('mark 0 (heatmap "m")', 'a heatmap')],
    [[b, { type: 'shape', figures: [{ circle: [0, 0, 1] }] }], cannot('mark 1 (shape)', 'a shape')],
    [[{ type: 'dot', name: 'd', x: { floats: [1, 2, 3] }, y }], cats('mark 0 (dot "d")')],
    [[{ type: 'dot', name: 'd', x: { times: [] }, y: [] }], cats('mark 0 (dot "d")')], // before its first point too
    [[b, { type: 'rulex', x: { floats: [1] } }], cats('mark 1 (rulex)')],
    [[b, { type: 'spanx', from: { times: [1] }, to: { times: [2] } }], cats('mark 1 (spanx)')],
  ]) {
    assert.throws(() => render(chartOf(marks)), (err) => err instanceof RangeError && err.message === want, want)
  }
  // An upright chart's rules still hold.
  assert.throws(() => draw([b, { type: 'box', name: 'x', x: regions, stats }]), /box/)
  assert.throws(() => draw([b], { y: { log: true } }), /linear y axis/)
  assert.throws(() => draw([dot('a', 1, 2, 3)], { x: { log: true } }), /log/)

  for (const [marks, chart] of [
    [[]], [[{ type: 'dot', name: 'd', x: { categories: [] }, y: [] }]],
    [[bar('b', ...y)]], [[b, bar('c', ...y)]], [[b, bar('c', ...y), bar('d', ...y)], { stack: true }],
    [[b, { type: 'bar', name: 'c', x: { categories: ['East', 'North'] }, y: [1, 2] }]],
    [[{ type: 'box', name: 'x', x: regions, samples: [[1, 2, 3, 4, 90], [1], []] }]],
    [[{ type: 'box', name: 'x', x: regions, stats, minMax: true }, { type: 'box', name: 'y', x: regions, stats }]],
    [[{ ...dot('d', ...y), labels: ['p', '', 'r'] }]], [[{ ...dot('d', 1, 2, 3), size: [1, 20, 300] }]],
    [[{ ...dot('d', 1, 2, 3), symbol: 'x', symbols: ['', 'circle', 'triangle'], keys: ['k', '', ''] }]],
    [[{ type: 'dot', name: 'd', x: { categories: ['North', 'South', 'North'] }, y: [1, 2, 3] }]],
    [[b, dot('target', 2, 2, 2)]], [[dot('a', 1, 20, 300)], { y: { log: true } }],
    [[b, { type: 'rule', y: 2, label: 'SLO' }, { type: 'rulex', x: { categories: ['South'] }, labels: ['HQ'] },
      { type: 'spanx', from: { categories: ['South'] }, to: { categories: ['West'] }, labels: ['new'] }, { type: 'spany', from: 1, to: 2, labels: ['ok'] }]],
    [[{ type: 'funnel', name: 'f', x: regions, y: [3, 2, 1] }]],
    [[b], { width: 50, height: 50 }],
  ]) {
    const f = draw(marks, chart)
    assert.equal(f.tips.mode, 'el')
    const funnel = marks[0]?.type === 'funnel' // the table is the upright chart's
    if (marks.some((m) => ['bar', 'box'].includes(m.type)) || funnel) {
      const up = render({ ...chartOf(marks, chart), horizontal: false }).table
      assert.equal(render(chartOf(marks, chart)).table, funnel ? up : up.replace(/(<th scope="col"[^>]*>)X</, '$1Category<'))
    }
  }
})

test('horizontal bars: from zero toward the value, side by side or stacked, over their row bands', () => {
  const marks = [bar('a', 10, -10, null), bar('b', 20, -20, 5)]
  const boxes = (f, slot) => select(f.root, `g.hp-s${slot} > path.hp-bar`).map((p) => extent(p.attrs.d))
  let f = draw(marks)
  const [L, T, R, B] = plotOf(f)
  let y = null
  select(f.root, 'path.hp-hit').forEach((p, i) => { // they tile the plot, but for its padding
    const e = extent(p.attrs.d)
    assert.ok(near(e[0], L) && near(e[2], R) && e[1] >= T && e[3] <= B && (y === null || near(e[1], y)), `${e}`)
    y = e[3]
    assert.ok(f.tips.pts[i][1] > e[1] && f.tips.pts[i][1] < e[3])
  })
  let [a, b] = [boxes(f, 1), boxes(f, 2)]
  assert.deepEqual([a.length, b.length], [2, 3])
  const zero = a[0][0]
  assert.ok(near(a[1][2], zero) && near(b[0][0], zero) && near(b[1][2], zero))
  assert.ok(near(b[0][2] - zero, 2 * (a[0][2] - zero)) && near(zero - a[1][0], a[0][2] - zero))
  assert.ok(a[0][3] < b[0][1])
  assert.ok(near(f.tips.pts[0][0], b[0][2]) && near(f.tips.pts[1][0], b[1][0])) // the longer bar's end

  f = draw(marks, { stack: true })
  ;[a, b] = [boxes(f, 1), boxes(f, 2)]
  assert.ok(a[0][1] === b[0][1] && b[0][0] >= a[0][2] && b[1][2] <= a[1][0])
})

test('a domain that leaves out zero: a row is anchored at the bar\'s visible end', () => { // as Go's TestHorizontalAnchorOutsideZero
  const x = { categories: ['in', 'past', 'short', 'none'] }
  for (const [domain, ys, want] of [
    [[50, 100], [[80, 130, 30, null]], [0.6, 1, 0, 0]],
    [[-100, -50], [[-80, -130, -30, null]], [0.4, 0, 1, 1]],
    [[50, 100], [[60, 130, 30, null], [90, 70, 55, null]], [0.8, 1, 0.1, 0]],
    [[-100, 100], [[80, 130, -30, null]], [0.9, 1, 0.35, 0.5]],
  ]) {
    const f = draw(ys.map((y, i) => ({ type: 'bar', name: `s${i}`, x, y })), { y: { domain } })
    const [L, , R] = plotOf(f)
    f.tips.pts.forEach(([px], i) => assert.ok(Math.abs((px - L) / (R - L) - want[i]) < 1e-3, `${domain}: ${x.categories[i]} at ${(px - L) / (R - L)}, want ${want[i]}`))
  }
})

test('a horizontal chart without a height has the rows\' height', () => {
  const heightOf = (n, marks, chart) => {
    const x = { categories: Array.from({ length: n }, (_, i) => `c${i}`) }
    return Number(draw(Array.from({ length: marks }, (_, i) => ({ type: 'bar', name: `s${i}`, x, y: Array(n).fill(i + 1) })), chart).root.attrs.height)
  }
  const [h1, h2] = [heightOf(5, 1), heightOf(10, 1)]
  assert.equal(h2 - h1, 5 * 32) // a bar of 24 and 8 between rows
  assert.ok(heightOf(5, 2) > h1)
  assert.equal(heightOf(5, 2, { stack: true }), heightOf(5, 2) - 5 * 24)
  assert.equal(heightOf(1100, 1), 32768) // the most Go gives a chart
  assert.equal(heightOf(5, 1, { height: 200 }), 200)
})

test('horizontal rules and ranges: across the values, and across the categories', () => {
  const f = draw([bar('b', 10, 20, 30),
    { type: 'rule', y: 15, label: 'Goal' }, { type: 'rule', y: 99, label: 'Beyond' },
    { type: 'spany', from: 1, to: 5, labels: ['Usual'] },
    { type: 'rulex', x: { categories: ['North', 'Nowhere'] }, labels: ['HQ', ''] },
    { type: 'spanx', from: { categories: ['South'] }, to: { categories: ['West'] }, labels: ['New'] }], { y: { domain: [0, 30] } })
  const [L, T, R, B] = plotOf(f)
  const rules = select(f.root, 'g.hp-rules > line.hp-rule')
  assert.equal(rules.length, 1) // 99 is past the end of the axis
  assert.deepEqual([rules[0].attrs.y1, rules[0].attrs.y2].map(Number), [T, B])
  assert.equal(rules[0].attrs.x1, rules[0].attrs.x2)
  const [across] = select(f.root, 'g.hp-annot > line.hp-rule-x')
  assert.deepEqual([across.attrs.x1, across.attrs.x2].map(Number), [L, R])
  assert.equal(across.attrs.y1, across.attrs.y2)
  const [value, rows] = select(f.root, 'g.hp-annot > path.hp-span').map((p) => extent(p.attrs.d))
  assert.ok(near(value[1], T) && near(value[3], B) && near(rows[0], L) && near(rows[2], R))
  assert.deepEqual(select(f.root, 'text.hp-rule-label').map(text).sort(), ['Goal', 'HQ', 'New', 'Usual'])
  assert.equal(select(f.root, '.hp-xa').length, 0) // nothing slides
  assert.equal(f.desc, 'Horizontal bar chart of b. Categories: 3, from North to West. Values 0 to 30. Reference line Goal at 15. ' +
    'Marked: HQ at North. Shaded: New from South to West. Shaded on the value axis: Usual from 1 to 5.')
})

test('horizontal descriptions name the roles of the axes', () => {
  const at = (marks, chart) => draw(marks, chart).desc
  const labels = { x: { label: 'Region' }, y: { label: 'Revenue', unit: ' USD' } }
  assert.equal(at([]), 'Empty chart.')
  assert.equal(at([bar('b', 1, 2, 3)], labels), 'Horizontal bar chart of b. Categories (Region): 3, from North to West. Values (Revenue) 0 to 3 USD.')
  assert.equal(at([bar('b', null, null, null)]), 'Horizontal bar chart of b. No data. Categories: 3, from North to West.')
  assert.match(at([bar('b', 1, 2, 3), bar('c', 1, 2, 3)], { stack: true }), /^Horizontal stacked bar chart with 2 series: b, c\./)
  assert.match(at([bar('b', 1, 2, 3), dot('d', 1, 2, 3)]), /^Horizontal bar and dot chart/)
  assert.match(at([{ ...dot('d', 1, 2, 3), size: [1, 2, 3] }]), /^Horizontal bubble chart of d\..* Size, 1 to 3 \(shown as area\)/)
  assert.match(at([{ type: 'box', name: 'x', x: regions, samples: [[1, 2, 3], [2], []] }]), /^Horizontal box plot of x/)
  assert.match(at([dot('d', 1, 0, 300)], { y: { log: true } }), /Values 1 to 500, log scale\. 1 value at or below zero is not shown\./)
  const f = draw([bar('b', 1, 2, 3)], labels)
  assert.equal(text(select(f.table, 'thead th')[0]), 'Region')
})

test('bubbles on a log value axis: the ticks are not thinned as evenly spaced ones', () => {
  const f = draw([{ type: 'dot', name: 'd', x: { categories: ['a', 'b'] }, y: [6000, 9000], size: [1, 300] }], { width: 100, y: { log: true } })
  assert.deepEqual(select(f.root, 'g.hp-axis-x > text.hp-tick').map(text), ['5000', '10000']) // Go's 5K and 10K
})

test('a category without a name is read by its values alone', () => {
  // As the client announces the row (spec §3.7): no colon before the entries.
  const f = draw([{ type: 'bar', name: 'b', x: { categories: ['', 'South'] }, y: [4, null] }])
  assert.deepEqual(select(f.root, 'path.hp-hit > title').map(text), ['b 4', 'South: b no data'])
})

test('a horizontal chart leaves its input alone', () => {
  const c = chartOf([{ ...dot('d', 1, 2, 3), size: [1, 2, 3] }, { type: 'rule', y: 2 }])
  const before = structuredClone(c)
  render(c)
  assert.deepEqual(c, before)
})
