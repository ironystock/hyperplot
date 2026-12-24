// pie.test.mjs: pies in hover mode "el" (spec §3.5.1), and the text
// widths their labels are placed by.
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { shareText } from './pie.mjs'
import { render } from './render.mjs'
import { fixture, parseChart, select, text } from './testing.mjs'
import { textWidth, truncate } from './textwidth.mjs'

const pie = (y, extra = {}) => ({ type: 'pie', name: 'V', x: { categories: y.map((_, i) => 'ABCDEFGH'[i]) }, y, ...extra })
const chartOf = (mark, chart = {}) => ({ id: 'p', title: 'P', width: 400, height: 260, animate: true, ...chart, marks: [mark] })
const draw = (...a) => parseChart(render(chartOf(...a)))
const box = ({ attrs: { x, y, 'text-anchor': a } }, t) => {
  const w = textWidth(t, 12)
  return [a === 'start' ? Number(x) : x - w, y - 7, a === 'start' ? Number(x) + w : Number(x), Number(y) + 7]
}

test('pie-el: the chart equals the reference\'s, byte for byte', () => {
  const { svg } = render(JSON.parse(fixture('pie-el/input.json')).chart)
  assert.equal(svg, fixture('pie-el/chart.svg'))
})

test('textWidth and truncate, as Go\'s internal/textwidth', () => {
  const w = (em) => em * 10 * 1.04
  for (const [s, em] of [['', 0], ['0', 0.556], [' ', 0.278], ['−', 0.584], ['…', 1], ['中', 1], ['\u{1F600}', 1], ['e\u0301', 0.556], ['\u00e9', 0.6]]) {
    assert.ok(Math.abs(textWidth(s, 10) - w(em)) < 1e-9, JSON.stringify(s))
  }
  assert.equal(truncate('short', 12, 100), 'short')
  assert.equal(truncate('a very long series name', 12, 60), 'a very lo…')
  assert.equal(truncate('hello', 12, 1), '…')
  assert.equal(truncate('日本語のシリーズ名', 12, 40), '日本…')
  assert.equal(truncate('6:06 AM', 12, textWidth('6:06 …', 12) * 1.04), '6:06…')
})

test('slices: order, slots, classes, targets and missing sizes', () => {
  const f = draw(pie([1, 2, null, 0], { other: 'A', slots: [0, 3, 0, 0], class: 'mix' }))
  const groups = select(f.root, 'g.hp-series')
  assert.deepEqual(groups.map((g) => [g.attrs['data-hp-series'], g.attrs.class]), [
    ['B', 'hp-series hp-s3 mix'], ['C', 'hp-series hp-s1 mix'], ['D', 'hp-series hp-s2 mix'], ['A', 'hp-series hp-s4 hp-neutral mix'],
  ])
  // data-hp-i is the row's index: B and A are drawn, C has no size, D is 0.
  assert.deepEqual(select(f.root, '[data-hp-i]').map((p) => p.attrs['data-hp-i']), ['0', '3'])
  assert.deepEqual(f.tips.rows.map((r) => r.v[0][2]), ['2; Share 66.7%', '–', '0; Share 0%', '1; Share 33.3%'])
  assert.equal(f.tips.pts.length, 4)
  assert.equal(f.desc, 'Pie chart of V with 4 slices: B 66.7% (2), C, D 0% (0), A 33.3% (1). Total 3. 1 slice with no data.')
  assert.equal(select(f.table, 'tbody td > span.hp-sr').length, 2)
  assert.ok(!('data-hp-y' in f.root.attrs) && !('data-hp-x' in f.root.attrs) && f.root.attrs.class === 'hp')
})

test('a whole circle, a quarter and a sliver', () => {
  const ds = (y, extra) => select(draw(pie(y, extra)).root, 'path.hp-slice').map((p) => p.attrs.d)
  const [whole] = ds([5])
  assert.equal(whole.match(/A/g).length, 2) // two halves: an arc that ends where it starts draws nothing
  assert.equal(ds([5], { hole: 0.5 })[0].match(/A/g).length, 4)
  assert.match(ds([1, 3])[0], /^M200,(\d+)L200,\d+A(\d+),\2,0,0,1,\d+,\1Z$/) // a quarter's ends are exact
  assert.equal(ds([1e9, 1e-3]).length, 1) // too thin to draw: a row, no target
})

test('labels never overlap, stay in the chart, and take leaders when they would touch', () => {
  let columns = 0
  for (const y of [[1, 1], [50, 25, 12.5, 12.5], [90, 1, 1, 1, 1, 1], [1, 1, 1, 1, 1, 95], [0, 0, 1, 0, 0, 0]]) {
    for (const [width, height] of [[180, 100], [240, 160], [640, 320]]) {
      const f = draw(pie(y), { width, height })
      const labels = select(f.root, 'text.hp-slice-label')
      assert.equal(labels.length, y.length) // none is dropped
      if (select(f.root, 'path.hp-leader').length) columns++
      const boxes = labels.map((l) => box(l, text(l)))
      boxes.forEach((a, i) => {
        assert.ok(a[0] >= -1 && a[2] <= width + 1 && a[1] >= -0.01 && a[3] <= height + 0.01, `${a} in ${width}×${height}`)
        for (const b of boxes.slice(0, i)) assert.ok(a[2] <= b[0] || b[2] <= a[0] || a[3] <= b[1] + 0.02 || b[3] <= a[1] + 0.02, `${a} over ${b}`)
      })
    }
  }
  assert.ok(columns > 0)
})

test('the radius does not depend on the sizes', () => {
  const plot = (y) => draw(pie(y)).root.attrs['data-hp-plot']
  assert.equal(plot([1, 2, 3]), plot([100, 0, 1e6]))
})

test('no data: the rims, "No data" and no total', () => {
  for (const y of [[], [0, 0], [null, -1]]) {
    const f = draw(pie(y, { hole: 0.5 }))
    assert.equal(select(f.root, 'g.hp-grid > circle').length, 2)
    assert.equal(select(f.root, 'text.hp-empty').length, 1)
    assert.equal(select(f.root, '[data-hp-i]').length, 0)
    assert.equal(select(f.table, 'tfoot').length, 0)
    assert.match(f.desc, / No data\.$/)
  }
})

test('shareText never says nothing or everything of a part', () => {
  assert.deepEqual([0, 1e-6, 0.125, 0.5, 0.9999, 1].map(shareText), ['0%', '<0.1%', '12.5%', '50%', '>99.9%', '100%'])
})

test('a small size never reads as 0', () => {
  const f = draw(pie([1e-9, 3e-9]))
  assert.deepEqual(f.tips.rows.map((r) => r.v[0][2]), ['1×10⁻⁹; Share 25%', '3×10⁻⁹; Share 75%'])
  assert.match(f.desc, / Total 4×10⁻⁹\.$/)
})

test('names: an unnamed pie, an unnamed category, y.format', () => {
  const f = draw({ type: 'pie', x: { categories: ['', 'B'] }, y: [1, 1] }, { y: { format: (v) => `$${v}` } })
  assert.equal(text(select(f.root, '[data-hp-i="0"] > title')[0]), 'Series 1: $1; Share 50%')
  assert.equal(f.tips.rows[0].k, '')
  assert.equal(text(select(f.table, 'th[data-hp-part=""]')[0]), 'Value')
})

test('structure errors, as in Go', () => {
  const bad = (m, chart) => () => draw(m, chart)
  assert.throws(() => render({ ...chartOf(pie([1])), marks: [pie([1]), { type: 'rule', y: 1 }] }), /mark 1 \(rule\) cannot share a chart with mark 0 \(pie "V"\)/)
  assert.throws(bad({ ...pie([1, 2]), y: [1] }), /x has 2 values but y has 1/)
  assert.throws(bad(pie([1, 2], { x: { categories: ['A', 'A'] } })), /"A" appears more than once/)
  assert.throws(bad(pie([1], { other: 'Z' })), /other "Z" is not a category/)
  assert.throws(bad(pie([1], { hole: 0.95 })), /hole 0.95/)
  assert.throws(bad(pie([1, 1, 1, 1, 1, 1, 1])), /7 slices; at most 6/)
  assert.throws(bad(pie([1, 1, 1, 1], { noLabels: true })), /noLabels needs at most 3/)
  assert.throws(bad(pie([1, 2], { slots: [2, 2] })), /pinned slots/)
  assert.throws(bad(pie([1, 2], { slots: [1.5, 0] })), /pinned slots/)
  assert.throws(bad(pie([1, 2], { slots: [1] })), /slots has 1 values/)
  assert.throws(bad(pie([1, 1, 1]), { height: 40 }), /too small for 3 slice labels/)
  assert.throws(bad({ type: 'pie', x: { floats: [1] }, y: [1] }), /needs x categories/)
})

test('a pie without slices keeps its rim inside a chart taller than wide', () => {
  const f = draw({ type: 'pie', x: { categories: [] }, y: [] }, { width: 100, height: 300 })
  assert.equal(f.root.attrs['data-hp-plot'], '0 100 100 200')
})
