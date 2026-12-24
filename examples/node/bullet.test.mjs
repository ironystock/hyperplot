// bullet.test.mjs: bullets, a bar per category against a target and ranges
// (spec §3.3), upright in mode band and in rows in mode el, against Go's
// fixtures and rules (plot/bullet_test.go).
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { render } from './render.mjs'
import { elProblems, fixture, parseChart, select, text } from './testing.mjs'

const regions = { categories: ['North', 'South', 'West'] }
const ranges = [{ to: 150, label: 'Poor' }, { to: 225, label: 'Satisfactory' }, { to: 300, label: 'Good' }]
const bullet = (extra = {}) => ({ type: 'bullet', name: 'Revenue', x: regions, y: [310, null, 140], target: [250, 200, null], ranges, ...extra })
const chartOf = (marks, chart = {}) => ({ id: 'b', title: 'Revenue', width: 480, height: 240, ...chart, marks })
const draw = (marks, chart) => {
  const f = parseChart(render(chartOf([marks].flat(), chart)))
  if (chart?.horizontal) assert.deepEqual(elProblems(f), [])
  return f
}
const both = [{}, { horizontal: true }]
const values = (f) => f.tips.rows.map((r) => r.v[0][2])
const desc = (f) => text(select(f.root, 'desc')[0])
const count = (f, q) => select(f.root, q).length

test('bullet-el equals the reference byte for byte; bullet-band but for the left margin', () => {
  const inputs = ['bullet-el', 'bullet-band'].map((n) => render(JSON.parse(fixture(`${n}/input.json`)).chart))
  assert.equal(inputs[0].svg, fixture('bullet-el/chart.svg'))
  assert.equal(inputs[0].table, fixture('bullet-el/table.html'))
  // The example's own margin moves every x; the legend, the ids, the titles
  // and every y are the reference's.
  const plain = (svg) => {
    const { root } = parseChart({ svg, table: '<table></table>' })
    const ys = (d) => [...d.matchAll(/(?:,|V)([\d.]+)/g)].map((m) => m[1]).join(' ')
    return ['g.hp-ranges path', 'g.hp-marks path'].flatMap((q) => select(root, q))
      .map((el) => [el.attrs.id, el.attrs.class, ys(el.attrs.d), el.attrs['fill-opacity'], text(el)]).concat([svg.match(/<g class="hp-legend".*?<g class="hp-grid"/)[0]])
  }
  assert.deepEqual(plain(inputs[1].svg), plain(fixture('bullet-band/chart.svg')))
  assert.equal(inputs[1].table, fixture('bullet-band/table.html').replace('>X<', '>Category<'))
})

test('what a bullet reads: parts for a target and a range only when it has them', () => {
  for (const chart of both) {
    assert.deepEqual(values(draw(bullet(), chart)), ['310; Target 250; Range above Good', 'Target 200', '140; Range Poor'])
    assert.deepEqual(values(draw(bullet({ ranges: undefined }), chart)), ['310; Target 250', 'Target 200', '140'])
    assert.deepEqual(values(draw(bullet({ target: undefined }), chart)), ['310; Range above Good', '–', '140; Range Poor'])
    assert.deepEqual(values(draw(bullet({ target: undefined, ranges: undefined, y: [310.25, null, 0] }), chart)), ['310.3', '–', '0'])
    assert.deepEqual(values(draw(bullet({ y: [150, 151, 400], ranges: [{ to: 150 }, { to: 300 }], target: undefined }), { ...chart, y: { unit: ' K' } })),
      ['150 K; Range up to 150 K', '151 K; Range 150–300 K', '400 K; Range above 300 K'])
    // The table's cells join back to the value, so a target has a column.
    const heads = select(draw(bullet(), chart).table, 'th[data-hp-part]').map((el) => [el.attrs['data-hp-part'], text(el)])
    assert.deepEqual(heads, [['', 'Revenue'], ['Target', 'Target'], ['Range', 'Range']])
  }
})

test('what of a bullet is drawn, and where', () => {
  for (const chart of both) {
    const f = draw(bullet(), chart)
    assert.deepEqual(['path.hp-bullet', 'path.hp-target', 'g.hp-ranges', 'path.hp-range', 'path.hp-range-edge', 'text.hp-empty'].map((q) => count(f, q)), [2, 2, 1, 3, 1, 0])
    // The ranges lie under the marks and, upright, under the band highlight.
    const order = f.root.children.map((n) => n.attrs?.class).filter((c) => ['hp-grid', 'hp-ranges', 'hp-band-hl', 'hp-marks'].includes(c))
    assert.deepEqual(order, ['hp-grid', 'hp-ranges', ...(chart.horizontal ? [] : ['hp-band-hl']), 'hp-marks'])
    // Targets and ranges are something to show without a value; else there is none.
    const none = { y: [null, null, null] }
    assert.equal(count(draw(bullet(none), chart), 'text.hp-empty'), 0)
    assert.equal(count(draw(bullet({ ...none, ranges: undefined }), chart), 'text.hp-empty'), 0)
    assert.equal(count(draw(bullet({ ...none, ranges: undefined, target: [null, null, null] }), chart), 'text.hp-empty'), 1)
    assert.equal(count(draw(bullet({ x: { categories: [] }, y: [], target: [] }), chart), 'text.hp-empty'), 1)
    // A range outside a fixed domain keeps its place, empty.
    const cut = select(draw(bullet(), { ...chart, y: { domain: [0, 200] } }).root, 'path.hp-range')
    assert.deepEqual(cut.map((el) => 'd' in el.attrs), [true, true, false])
  }
  // The bar is a third and the target two thirds as thick as the ranges, which
  // are 24 px at most, and all three are centred on the category.
  const f = draw(bullet({ y: [310, 200, 140], target: [250, 200, 1] }))
  const across = (q) => select(f.root, q).map((el) => el.attrs.d.match(/^M([\d.]+),.*?H([\d.]+)/).slice(1).map(Number))
  const [[r0, r1]] = across('path.hp-range1')
  const [[b0, b1]] = across('path.hp-bullet')
  const [[t0, t1]] = across('path.hp-target')
  assert.deepEqual([r1 - r0, b1 - b0, t1 - t0].map(Math.round), [24, 8, 16])
  for (const [a, b] of [[r0, r1], [b0, b1], [t0, t1]]) assert.ok(Math.abs((a + b) / 2 - f.tips.xs[0]) < 0.02)
})

test('the value domain holds zero, every target and the end of every range', () => {
  const domain = (mark) => draw(mark).root.attrs['data-hp-y'].split(' ').slice(1).map(Number)
  const [lo, hi] = domain(bullet({ y: [5, 6, 7], target: [900, 1, 1] }))
  assert.ok(lo === 0 && hi >= 900)
  assert.ok(domain(bullet({ y: [5, 6, 7], target: undefined, ranges: [{ to: -40 }, { to: 20 }] }))[0] <= -40)
})

test('the legend of a bullet: the measure, and what else has no other key', () => {
  for (const chart of both) {
    const legend = (extra) => select(draw(bullet(extra), chart).root, 'text.hp-legend-label').map(text)
    assert.deepEqual(legend(), ['Revenue', 'Target', 'Poor', 'Satisfactory', 'Good'])
    assert.deepEqual(legend({ ranges: [{ to: 1 }, { to: 2, label: 'Good' }] }), ['Revenue', 'Target', 'Good']) // the axis names bounds
    assert.deepEqual(legend({ ranges: [1, 2, 3, 4].map((to) => ({ to, label: `r${to}` })) }), ['Revenue', 'Target']) // too close to match
    assert.deepEqual(legend({ ranges: undefined, target: undefined }), [])
  }
})

test('the description of a bullet', () => {
  const y = { unit: ' K' }
  assert.equal(desc(draw(bullet(), { y, horizontal: true })), 'Horizontal bullet chart of Revenue with targets and 3 ranges (Poor up to 150 K, Satisfactory up to 225 K, Good up to 300 K). 1 value missing. Categories: 3, from North to West. Values 0 to 350 K.')
  assert.equal(desc(draw(bullet({ ranges: [{ to: 150 }], target: undefined }), { y })), 'Bullet chart of Revenue with 1 range (up to 150 K). 1 value missing. 3 categories from North to West. Y axis 0 to 400 K.')
  assert.equal(desc(draw(bullet({ y: [null, null, null], ranges: undefined, target: undefined }))), 'Bullet chart of Revenue. No data. 3 categories from North to West.')
})

test('a bullet joins rules and annotations, and any other mark is an error', () => {
  for (const chart of both) assert.equal(count(draw([bullet(), { type: 'rule', y: 120.25, label: 'Last year' }], chart), 'line.hp-rule'), 1)
  const alone = 'a bullet shares a chart only with rules and annotations'
  for (const [marks, want] of [
    [[bullet(), bullet()], 'render: mark 1 (bullet): a chart holds at most one bullet; use small multiples'],
    [[{ type: 'bar', x: regions, y: [1, 2, 3] }, bullet()], `render: mark 1 (bullet) cannot share a chart with mark 0 (bar): ${alone}`],
    [[bullet({ target: [1] })], 'render: mark 0 (bullet): target has 1 values but x has 3'],
    [[bullet({ x: { floats: [1, 2, 3] } })], 'render: mark 0 (bullet) needs x categories'],
    [[bullet({ x: { categories: ['a', 'a', 'b'] } })], 'render: mark 0 (bullet) lists a category twice'],
    [[bullet({ ranges: [{ to: 2 }, { to: 1 }] })], "render: mark 0 (bullet): range 2 ends at 1, not above range 1's 2"],
  ]) {
    assert.throws(() => render(chartOf(marks)), (err) => err instanceof RangeError && err.message === want, want)
  }
  assert.throws(() => draw(bullet(), { y: { log: true } }), /mark 0 \(bullet\) needs a linear y axis; a log axis has no zero/)
})
