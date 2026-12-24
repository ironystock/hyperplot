// endlabels.test.mjs: a line's points and the labels at its ends, and slope
// charts, against Go's rules (plot/endlabels_test.go).
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { endText, spreadLabels } from './endlabels.mjs'
import { render } from './render.mjs'
import { parseChart, select, text } from './testing.mjs'

const years = { categories: ['2020', '2025'] }
const line = (name, y, extra = {}) => ({ type: 'line', name, x: years, y, points: true, endLabels: true, ...extra })
const chartOf = (marks, chart = {}) => ({ id: 's', title: 'Share', width: 320, height: 200, y: { domain: [40, 60], unit: '%' }, ...chart, marks })
const draw = (marks, chart) => parseChart(render(chartOf(marks, chart)))
const texts = (f, q) => select(f.root, q).map(text)
const desc = (f) => texts(f, 'desc')[0]
const labels = (f) => select(f.root, 'text.hp-end-label').map((el) => [text(el), el.attrs['text-anchor']])

test('a slope chart: a label at each end of every line, and none dropped', () => {
  const f = draw([line('Ohio', [46, 58]), line('Iowa', [58, 47]), line('Utah', [52, 57])])
  assert.equal(f.tips.mode, 'x')
  assert.deepEqual(labels(f), [['Ohio 46%', 'end'], ['Iowa 58%', 'end'], ['Utah 52%', 'end'], ['58% Ohio', 'start'], ['47% Iowa', 'start'], ['57% Utah', 'start']])
  assert.equal(select(f.root, 'path.hp-leader').length, 1) // Utah's right one moved aside
  assert.equal(select(f.root, 'circle.hp-dot').length, 6)
  assert.equal(select(f.root, 'circle.hp-end').length, 0) // the points are the ends
  assert.equal(desc(f), 'Slope chart of 3 series from 2020 to 2025: 2 rose, 1 fell. Y axis 40 to 60%.')
  // The labels stay inside the plot, and the categories make room for them.
  const [L, , R] = f.root.attrs['data-hp-plot'].split(' ').map(Number)
  assert.ok(f.tips.xs[0] - L > 60 && R - f.tips.xs[1] > 60, String(f.tips.xs))
})

test('the legend of end labels wraps, and gives the names they lose', () => {
  const names = Array.from({ length: 8 }, (_, i) => `Series number ${i}`)
  const f = draw(names.map((n, i) => line(n, [41 + 2 * i, 59 - 2 * i])), { width: 300, height: 260 })
  const items = select(f.root, 'text.hp-legend-label')
  assert.deepEqual(items.map(text), names)
  assert.ok(items.every((el) => Number(el.attrs.x) < 200), String(items.map((el) => el.attrs.x)))
  assert.deepEqual([...new Set(select(f.root, '.hp-key').map((el) => el.name))], ['line'])
  assert.ok(Number(f.root.attrs['data-hp-plot'].split(' ')[1]) > 26 + 18) // the plot starts under its rows
  // A candle beside them keeps the keys of its encoding.
  const days = { categories: ['Mon', 'Tue'] }
  const candle = { type: 'candle', name: 'ACME', x: days, open: [50, 52], high: [55, 56], low: [48, 49], close: [54, 50] }
  const keys = (extra) => select(draw([candle, line('MA', [51, 52], { x: days, ...extra })]).root, 'g.hp-legend-item').map((el) => [text(select(el, 'text')[0]), select(el, '.hp-key')[0].attrs])
  const [up, down, ma] = keys()
  assert.deepEqual([up, down], keys({ endLabels: false }).slice(0, 2).map(([name, attrs], i) => [name, { ...attrs, x: [up, down][i][1].x }]))
  assert.deepEqual([up[0], down[0], ma[0]], ['Up', 'Down', 'MA'])
  // A line without end labels keeps the example's one row of swatches.
  const plain = draw(names.map((n) => line(n, [50, 55], { endLabels: false })), { width: 300, height: 260 })
  assert.deepEqual([...new Set(select(plain.root, '.hp-key').map((el) => el.name))], ['rect'])
  assert.equal(plain.root.attrs['data-hp-plot'].split(' ')[1], '26')
})

test('one value has one label, on the side where it stands', () => {
  assert.deepEqual(labels(draw([line('a', [50, null])])), [['a 50%', 'end']])
  assert.deepEqual(labels(draw([line('a', [null, 50])])), [['50% a', 'start']])
  assert.deepEqual(labels(draw([line('a', [50], { x: { categories: ['2020'] } })])), [['50% a', 'start']])
  assert.deepEqual(labels(draw([line('a', [50, 90])])), [['a 50%', 'end']]) // the last is outside a fixed domain
  assert.equal(desc(draw([line('a', [50, null]), line('b', [50, 50])])), 'Slope chart of 2 series from 2020 to 2025: 1 stayed the same. 1 lacks a value. Y axis 40 to 60%.')
  assert.equal(desc(draw([line('a', [null, null])])), 'Slope chart of a from 2020 to 2025. No data.')
})

test('points and end labels each stand alone', () => {
  const bare = draw([line('a', [50, 55], { points: false })])
  assert.deepEqual([labels(bare).length, select(bare.root, '.hp-dot').length, select(bare.root, 'circle.hp-end').length], [2, 0, 1])
  const points = draw([line('a', [50, 55], { endLabels: false })])
  assert.deepEqual([labels(points).length, select(points.root, '.hp-dot').length, select(points.root, 'circle.hp-end').length], [0, 2, 0])
  assert.match(desc(points), /^Line chart of a\./)
  // Points mark a line on any x.
  assert.equal(select(draw([{ type: 'line', x: { floats: [1, 2, 3] }, y: [50, null, 55], points: true }]).root, '.hp-dot').length, 2)
  // The labels are judged on the column's kind, so that a chart without data yet does not fail.
  assert.throws(() => draw([line('a', [], { x: { times: [] } })]), { name: 'RangeError', message: 'render: mark 0 (line): endLabels needs x categories' })
  assert.deepEqual(labels(draw([line('a', [], { x: { categories: [] } }), { type: 'line', x: { times: [0, 1000] }, y: [50, 55] }])), [])
})

test('labels move apart, in the order of their points', () => {
  const spread = (ys, top = 0, bottom = 100, gap = 14) => {
    const list = ys.map((y) => ({ y }))
    return [spreadLabels(list, top, bottom, gap), ...list.map((e) => (e.moved ? [e.y] : e.y))]
  }
  assert.deepEqual(spread([]), [false])
  assert.deepEqual(spread([80, 20, 50]), [false, 80, 20, 50])
  assert.deepEqual(spread([20, 20, 21]), [true, 20, [34], [48]]) // level ones in mark order
  assert.deepEqual(spread([98, 99]), [true, [86], 100]) // up from the bottom
  assert.deepEqual(spread([50, 50, 50], 40, 60), [true, [40], 50, [60]]) // no room: they share what there is
})

test('a label that is too long loses its name first', () => {
  assert.equal(endText('Ohio', '46%', true, 100), 'Ohio 46%')
  assert.equal(endText('Ohio', '46%', false, 100), '46% Ohio')
  assert.match(endText('Massachusetts', '46%', true, 80), /^Mas.*… 46%$/)
  assert.equal(endText('Massachusetts', '46%', true, 40), '46%') // three letters or none
})
