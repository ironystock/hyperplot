// heatmap.test.mjs: heatmaps, grids of named rows and columns in mode "el"
// with cols (spec §3.5.1) and a matrix table (§3.8), against Go's fixture
// and rules (plot/heatmap_test.go).
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { niceThresholds } from './ramp.mjs'
import { render } from './render.mjs'
import { elProblems, fixture, fixtureProblems, parseChart, select, text } from './testing.mjs'

// grid makes a heatmap of rows by columns from its values, row by row.
const grid = (lines, extra = {}) => ({
  type: 'heatmap', name: 'Load', y: lines.flat(),
  x: { categories: lines.flatMap((l) => l.map((_, c) => `c${c}`)) },
  rows: { categories: lines.flatMap((l, r) => l.map(() => `r${r}`)) }, ...extra,
})
const chartOf = (marks, chart = {}) => ({ id: 'm', title: 'Load', width: 320, height: 200, ...chart, marks })
const draw = (mark, chart) => {
  const f = parseChart(render(chartOf([mark], chart)))
  assert.deepEqual(elProblems(f), [])
  return f
}
const desc = (f) => text(select(f.root, 'desc')[0])
const texts = (f, q) => select(f.root, q).map(text)

test('heatmap-el: the chart and the table equal the reference\'s, byte for byte', () => {
  const { svg, table } = render(JSON.parse(fixture('heatmap-el/input.json')).chart)
  assert.equal(svg, fixture('heatmap-el/chart.svg'))
  assert.equal(table, fixture('heatmap-el/table.html'))
  // Without cols a client has no rows and columns to step through.
  assert.match(fixtureProblems('heatmap-el', { chart: svg.replace('"cols":4,', ''), table }).join('\n'), /tips cols/)
})

test('the order of the cells: rows and columns as they first appear, and a cell that is not given', () => {
  const f = draw({
    type: 'heatmap', name: 'Load', x: { categories: ['Noon', 'Night', 'Noon'] }, rows: { categories: ['Tue', 'Mon', 'Mon'] }, y: [3, 1, 2],
  })
  assert.equal(f.tips.cols, 2)
  assert.deepEqual(f.tips.rows.map((r) => [r.ky, r.k, r.v[0][2]]), [['Tue', 'Noon', '3'], ['Tue', 'Night', '–'], ['Mon', 'Noon', '2'], ['Mon', 'Night', '1']])
  // The cell without data is the last target, so that no neighbour covers it.
  assert.deepEqual(select(f.root, 'path.hp-cell').map((el) => el.attrs['data-hp-i']), ['0', '2', '3', '1'])
  assert.equal(select(f.root, 'path.hp-cell').at(-1).attrs['pointer-events'], 'all')
})

test('the steps of the ramp: thresholds, else five over y.domain, else over the values', () => {
  const steps = (mark, chart) => texts(draw(mark, chart), 'text.hp-legend-label')
  const y = { unit: ' ms' }
  assert.deepEqual(steps(grid([[1, 5, 99]], { thresholds: [10, 20] }), { y }), ['Load', '< 10 ms', '10–20 ms', '≥ 20 ms'])
  assert.deepEqual(steps(grid([[1, 5]]), { y: { domain: [0, 100] } }), ['Load', '< 20', '20–40', '40–60', '60–80', '≥ 80'])
  assert.deepEqual(steps(grid([[1, 5]]), { y: { domain: [100, 0] } }), ['Load', '< 20', '20–40', '40–60', '60–80', '≥ 80'])
  for (const domain of [['0', '5'], [0, '5'], [NaN, 5], [0], [0, 1e301]]) {
    for (const extra of [{}, { thresholds: [2] }]) {
      assert.throws(() => render(chartOf([grid([[1, 5]], extra)], { y: { domain } })), /^RangeError: render: y\.domain \[.*\] must be two finite numbers within ±1e300/)
    }
  }
  assert.deepEqual(steps(grid([[0, 50]])), ['Load', '< 10', '10–20', '20–30', '30–40', '≥ 40'])
  assert.deepEqual(steps(grid([[1, null]], { name: '', thresholds: [2] })), ['< 2', '≥ 2', 'No data'])
  assert.deepEqual(steps(grid([[null, null]], { name: '' })), ['No data']) // one key is enough

  for (const [values, want] of [
    [[0, 100], [20, 40, 60, 80]],
    [[0, 0.5], [0.1, 0.2, 0.3, 0.4]], // not 0.30000000000000004
    [[-3, 61], [0, 20, 40, 60]],
    [[7], [8, 10, 12, 14]],
    [[0], [0.2, 0.4, 0.6, 0.8]],
    [[null, NaN], null],
    [[1e300, 1e300 * (1 - 1e-16)], null], // too close to split
  ]) {
    assert.deepEqual(niceThresholds(values, 5), want, JSON.stringify(values))
  }
})

test('showValues prints every value or none, in ink that stands off its cell', () => {
  const mark = grid([[1, 5, null], [9, 12, 30]], { thresholds: [5, 10, 20], showValues: true })
  const f = draw(mark, { y: { unit: ' ms' } })
  const labels = select(f.root, 'text.hp-cell-label')
  assert.deepEqual(labels.map((el) => [text(el), el.attrs.class.match(/hp-q(\d)/)[1], el.attrs.fill]),
    [['1', '1', 'currentColor'], ['5', '3', 'currentColor'], ['9', '3', 'currentColor'], ['12', '5', '#fff'], ['30', '7', '#fff']])
  assert.equal(select(draw(mark, { width: 60 }).root, 'text.hp-cell-label').length, 0) // "30" does not fit
  assert.equal(select(draw({ ...mark, showValues: false }).root, 'text.hp-cell-label').length, 0)
  // A formatter may return a number, as it may for every other chart.
  assert.deepEqual(texts(draw(mark, { y: { format: (v) => v } }), 'text.hp-cell-label'), ['1', '5', '9', '12', '30'])
})

test('the layout: a height of its own, names left and below, and x.label', () => {
  const f = draw(grid([[1, 2], [3, 4], [5, 6]], { thresholds: [3] }), { height: undefined, x: { label: 'Column' } })
  assert.equal(f.root.attrs.height, String(18 + 8 + 3 * 24 + 22 + 20))
  assert.deepEqual(texts(f, 'g.hp-axis-y text'), ['r0', 'r1', 'r2'])
  assert.deepEqual(texts(f, 'g.hp-axis-x text'), ['c0', 'c1', 'Column'])
  assert.equal(select(f.root, 'line').length, 0)
  // Cells that touch share their edges, so there is no gap between them.
  const [L, T, R, B] = f.root.attrs['data-hp-plot'].split(' ')
  const cells = select(f.root, 'path.hp-cell').map((el) => el.attrs.d)
  assert.ok(cells[0].startsWith(`M${L},${T}H`) && cells.at(-1).includes(`H${R}V${B}`))
  assert.equal(cells[0].match(/H([\d.]+)V/)[1], cells[1].match(/^M([\d.]+),/)[1])
})

test('the description of a heatmap, and one without data', () => {
  assert.equal(desc(draw(grid([[1, 5, null], [9, 5, 30]], { thresholds: [10] }), { y: { unit: ' ms' } })),
    'Heatmap of Load: 2 rows (r0 to r1) by 3 columns (c0 to c2). Values 1 ms to 30 ms in 2 steps. Highest: 30 ms at r1, c2; 9 ms at r1, c0; 5 ms at r0, c1. 1 cell has no data.')
  const cells = draw(grid([[null, null]]))
  assert.equal(desc(cells), 'Heatmap of Load: 1 row (r0) by 2 columns (c0 to c1). No data.')
  assert.equal(select(cells.root, 'text.hp-empty').length, 0) // the cells say so
  const { svg, table } = render(chartOf([grid([])]))
  assert.match(svg, /<desc[^>]*>Heatmap of Load\. No data\.<.*hp-empty/)
  assert.doesNotMatch(svg, /"cols"|data-hp-x/)
  assert.equal(table, '<table class="hp-table" id="m-table"><caption>Load</caption><thead><tr><th scope="col">Row</th><th scope="col">Load</th></tr></thead><tbody></tbody></table>')
})

test('a format whose text is a dash with spaces around it gives no value, in any chart: the table never writes a bare dash (spec §3.8)', () => { // as Go's TestFormatterDash
  const format = () => ' –\x01'
  const [y, x, floats] = [[1, 2], { categories: ['a', 'b'] }, { floats: [1, 2] }]
  const cells = { type: 'cells', name: 'n', x0: 0, y0: 0, cellSize: 1, cols: 2, values: y, thresholds: [1] }
  for (const [mark, chart] of [
    [grid([y], { showValues: true })], [{ type: 'pie', name: 'n', x, y }], [{ type: 'funnel', name: 'n', x, y }], [{ type: 'treemap', name: 'n', x, y }],
    [{ type: 'bar', name: 'n', x, y }], [{ type: 'line', name: 'n', x: floats, y }], [{ type: 'waterfall', name: 'n', x, y }],
    [{ ...cells, format }], [{ ...cells, texts: [' –', '– '] }], [{ type: 'dot', name: 'n', x: floats, y, size: y }, { bubble: { format } }],
  ]) {
    const { svg, table } = render(chartOf([mark], { y: { format }, ...chart }))
    const what = `${mark.type}${mark.texts ? ' texts' : ''}`
    assert.match(table, /<span class="hp-sr"> no data<\/span>/, what)
    assert.doesNotMatch(table, /<td>\s*–\s*<\/td>/, what)
    assert.doesNotMatch(svg.match(/<metadata[^>]*>(.*?)<\/metadata>/)[1], /" – "|" –"|"– "/, what)
  }
})

test('a heatmap that cannot be drawn is an error that names it', () => {
  const at = 'render: mark 0 (heatmap "Load"): '
  const cats = (...categories) => ({ categories })
  const many = Array.from({ length: 41 }, () => Array(50).fill(1))
  for (const [marks, want] of [
    [[grid([[1]]), { type: 'rule', y: 1 }], 'render: mark 1 (rule) cannot share a chart with mark 0 (heatmap "Load"): a heatmap is drawn alone'],
    [[grid([[1]], { rows: undefined })], `${at}a heatmap needs categories in x and in rows`],
    [[grid([[1]], { x: { floats: [1] } })], `${at}a heatmap needs categories in x and in rows`],
    [[grid([[1]], { x: cats('a', 'b') })], `${at}x has 2 values but y has 1`],
    [[grid([[1]], { rows: cats() })], `${at}rows has 0 values but y has 1`],
    [[grid([[1]], { x: cats('') })], `${at}x[0] is empty; each column needs a name`],
    [[grid([[1, 2]], { rows: cats('a', '') })], `${at}rows[1] is empty; each row needs a name`],
    [[grid([[1, 2]], { x: cats('a', 'a') })], `${at}the cell in row "r0" and column "a" appears more than once`],
    [[grid([[1]], { thresholds: [1, 2, 3, 4, 5, 6, 7] })], `${at}thresholds has 7 edges; give 1 to 6`],
    [[grid([[1]], { thresholds: [2, 2] })], `${at}thresholds [2,2] must be finite and strictly ascending`],
    [[grid(many)], `${at}41 rows by 50 columns are 2050 cells, more than 2000`],
  ]) {
    assert.throws(() => render(chartOf(marks)), (err) => err instanceof RangeError && err.message === want, want)
  }
  // The most cells a grid may hold, in a table of its shape.
  const { table } = render(chartOf([grid(many.slice(1))]))
  assert.equal(table.match(/<tr id/g).length, 40)
})
