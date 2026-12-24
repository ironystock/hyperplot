// diverging.test.mjs: diverging bars, levels stacked away from a centre
// line, against Go's rules (plot/diverging_test.go).
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { barPath, divergingDomain, divergingEdges } from './diverging.mjs'
import { render } from './render.mjs'
import { elProblems, parseChart, select, text } from './testing.mjs'

const asked = { categories: ['Service', 'Prices'] }
const level = (name, y, extra = {}) => ({ type: 'diverging', name, x: asked, y, ...extra })
const five = [level('Never', [5, 20]), level('Rarely', [12, 28]), level('Neutral', [15, 0], { neutral: true }), level('Often', [40, null]), level('Always', [28, 22])]
const chartOf = (marks, chart = {}) => ({ id: 'v', title: 'Survey', width: 400, height: 200, y: { unit: '%' }, ...chart, marks })
const draw = (marks, chart) => {
  const f = parseChart(render(chartOf(marks, chart)))
  if (chart?.horizontal) assert.deepEqual(elProblems(f), [])
  return f
}
const texts = (f, q) => select(f.root, q).map(text)
const desc = (f) => texts(f, 'desc')[0]

test('levels stack outward from the centre, the neutral one across it', () => {
  const edges = (...ys) => {
    const series = ys.map((y, i) => ({ ys: [y], xs: ['a'], neutral: ys.length % 2 === 1 && i === (ys.length - 1) / 2 }))
    divergingEdges(series)
    return series.map((s) => [s.lo[0], s.hi[0], s.round[0]])
  }
  assert.deepEqual(edges(5, 12, 10, 40, 28), [[-17, -22, true], [-5, -17, false], [-5, 5, false], [5, 45, false], [45, 73, true]])
  assert.deepEqual(edges(3, 4), [[0, -3, true], [0, 4, true]])
  // A level without a segment leaves the round end to the one inside it, and no zero is -0.
  const [far, near] = edges(0, 4, 1, 1)
  assert.deepEqual([far, near], [[-4, -4, false], [0, -4, true]])
  assert.deepEqual(edges(null, -1, 0, 2, 0).flat().map((v) => Object.is(v, -0)).includes(true), false)
  assert.deepEqual(edges(null, -1, 0, 2, 0), [[NaN, NaN, false], [NaN, NaN, false], [0, 0, false], [0, 2, true], [2, 2, false]])
})

test('the axis reaches as far on both sides, labelled with magnitudes', () => {
  assert.deepEqual([[-3, 50], [Infinity, -Infinity], [0, 0]].map(divergingDomain), [[-50, 50], [-1, 1], [-1, 1]])
  for (const horizontal of [false, true]) {
    const f = draw(five, { horizontal })
    const ticks = texts(f, horizontal ? 'g.hp-axis-x > text.hp-tick' : 'g.hp-axis-y > text.hp-tick')
    assert.deepEqual([ticks[0], ticks.at(-1), ticks.includes('0')], ['100', '100', true])
    assert.doesNotMatch(ticks.join(), /[-−]/)
    assert.equal(select(f.root, 'path.hp-bar').length, 9) // Prices has no Often
  }
  // The baseline is the centre line, which no grid line repeats.
  const f = draw(five)
  const { y1 } = select(f.root, 'line.hp-baseline')[0].attrs
  assert.equal(y1, '102.5') // the middle of 26 to 178, on a half pixel
  assert.equal(select(f.root, 'g.hp-grid > line').some((el) => el.attrs.y1 === y1), false)
  // Where a fixed domain leaves zero out it is at the bottom, as ever.
  assert.equal(select(draw(five, { y: { domain: [10, 50] } }).root, 'line.hp-baseline')[0].attrs.y1, '178.5')
})

test('the neutral level is told by its class, and takes the last slot', () => {
  const f = draw(five)
  assert.deepEqual(select(f.root, 'g.hp-series').map((el) => el.attrs.class), ['hp-series hp-s1', 'hp-series hp-s2', 'hp-series hp-s5 hp-neutral', 'hp-series hp-s3', 'hp-series hp-s4'])
  assert.deepEqual(select(f.root, '.hp-key').map((el) => el.attrs.class), ['hp-key hp-s1', 'hp-key hp-s2', 'hp-key hp-s5 hp-neutral', 'hp-key hp-s3', 'hp-key hp-s4'])
  assert.deepEqual(f.tips.rows[1].v, [[1, 'Never', '20%'], [2, 'Rarely', '28%'], [5, 'Neutral', '0%'], [3, 'Often', '–'], [4, 'Always', '22%']])
})

test('a bar has the same commands whichever way it runs, and a round end where it is the last', () => {
  for (const turned of [false, true]) {
    const shapes = [[10, 50], [50, 10], [10, 10]].flatMap(([a, b]) => [0, 4].map((r) => barPath(turned, 0, 20, a, b, r).replace(/[-\d.,]+/g, '')))
    assert.deepEqual([...new Set(shapes)], [turned ? 'MHAVAHZ' : 'MVAHAVZ'])
  }
  assert.equal(barPath(false, 0, 20, 50, 10, 4), 'M0,50V14A4,4,0,0,1,4,10H16A4,4,0,0,1,20,14V50Z')
  assert.equal(barPath(false, 0, 20, 10, 50, 4), 'M0,10V46A4,4,0,0,0,4,50H16A4,4,0,0,0,20,46V10Z')
})

test('the description says where things lie from the centre line', () => {
  const rule = { type: 'rule', y: -20, label: 'Floor' }
  assert.equal(desc(draw(five, { x: { label: 'Topic' } })), 'Diverging bar chart of 5 levels from Never to Always, Neutral centered, for 2 categories (Topic) from Service to Prices. 1 value missing. Values up to 100% on either side of the center line.')
  assert.equal(desc(draw([five[0], five[4], rule], { horizontal: true, y: { unit: '%', domain: [-40, 60] } })), 'Horizontal diverging bar chart of 2 levels from Never to Always for 2 categories from Service to Prices. Values from 40% left of the center line to 60% right of the center line. Reference line Floor at 20% left of the center line.')
  assert.match(desc(draw([five[0], five[4], { type: 'spany', from: 0, to: 10 }])), / Shaded on the y axis: from the center line to 10% above the center line\.$/)
  assert.match(desc(draw([level('a', [null, null]), level('b', [-1, null])])), /for 2 categories from Service to Prices\. No data\.$/)
})

test('what a diverging bar refuses', () => {
  const y = [1, 2]
  const plain = (n, at = -1) => Array.from({ length: n }, (_, i) => level(`l${i}`, y, { neutral: i === at }))
  for (const [marks, chart, want] of [
    [plain(1), {}, 'render: mark 0 (diverging): a diverging bar chart needs 2 or more diverging marks'],
    [plain(3), {}, 'render: mark 1 (diverging): 3 diverging marks without a neutral middle; an odd count needs one'],
    [plain(4, 1), {}, 'render: mark 1 (diverging): neutral is set, but 4 diverging marks have no middle one'],
    [plain(3, 0), {}, 'render: mark 0 (diverging): neutral is set on a mark that is not the middle one'],
    [[...plain(2), { type: 'bar', x: asked, y }], {}, 'render: mark 2 (bar) cannot share a chart with mark 0 (diverging): a diverging bar shares a chart only with other diverging bars, rules and annotations'],
    [plain(2), { y: { log: true } }, 'render: mark 0 (diverging) needs a linear y axis; a log axis has no zero'],
  ]) {
    assert.throws(() => render(chartOf(marks, chart)), { name: 'RangeError', message: want })
  }
})
