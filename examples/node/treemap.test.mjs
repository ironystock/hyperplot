// treemap.test.mjs: treemaps in one and two levels, whose rows a second
// key, the group's name, keeps apart (spec §3.5.1 and §4.1,
// plot/treemap_test.go).
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { render } from './render.mjs'
import { elProblems, fixture, fixtureProblems, parseChart, select } from './testing.mjs'
import { squarify } from './treemap.mjs'

const leaves = (name, y, extra = {}) => ({ type: 'treemap', name, x: { categories: y.map((_, i) => ['Compute', 'Storage', 'Other', 'DNS', 'Mail'][i]) }, y, ...extra })
const chartOf = (marks, chart = {}) => ({ id: 'tm', title: 'Spend', width: 400, height: 240, ...chart, marks })
const draw = (marks, chart) => {
  const f = parseChart(render(chartOf(marks, chart)))
  assert.deepEqual(elProblems(f), [])
  return f
}

test('treemap-el: the chart and the table equal the reference\'s but for a separator', () => {
  const { svg, table } = render(JSON.parse(fixture('treemap-el/input.json')).chart)
  // Go writes a total of 1000 as "1,000"; this example separates no thousands.
  for (const [got, file] of [[svg, 'chart.svg'], [table, 'table.html']]) {
    const want = fixture(`treemap-el/${file}`)
    assert.equal(want.split('1,000K').length, 2)
    assert.equal(got, want.replace('1,000K', '1000K'))
  }
  // Without the second keys, two rows called Other are one to a client.
  const plain = svg.replace(/,"ky":"[^"]*"/g, '')
  assert.notEqual(plain, svg)
  assert.match(fixtureProblems('treemap-el', { chart: plain, table }).join('\n'), /tips ky/)
})

test('a treemap\'s errors name the mark', () => {
  const many = (n) => ({ type: 'treemap', name: `g${n}`, x: { categories: Array.from({ length: n }, (_, i) => `${i}`) }, y: Array(n).fill(1) })
  for (const [marks, want] of [
    [[leaves('a', [1]), { type: 'rule', y: 1 }], 'mark 1 (rule) cannot share a chart with mark 0 (treemap "a"): a treemap shares one only with other treemaps'],
    [[{ type: 'bar', name: 'b', x: { categories: ['a'] }, y: [1] }, leaves('a', [1])], 'mark 1 (treemap "a") cannot share a chart with mark 0 (bar "b"): a treemap shares one only with other treemaps'],
    [[{ type: 'treemap', x: { floats: [1] }, y: [1] }], 'mark 0 (treemap): a treemap needs x categories'],
    [[leaves('a', [1]), leaves('', [1])], 'mark 1 (treemap): a chart with several treemaps needs a name on each'],
    [[leaves('a', [1]), leaves('a', [1])], 'mark 1 (treemap "a"): mark 0 (treemap "a") has the same name; each group needs its own'],
    [[{ type: 'treemap', x: { categories: ['a'] }, y: [1, 2] }], 'mark 0 (treemap): x has 1 values but y has 2'],
    [[{ type: 'treemap', x: { categories: ['a', 'a'] }, y: [1, 2] }], 'mark 0 (treemap): category "a" appears more than once'],
    [Array.from({ length: 9 }, (_, i) => leaves(`g${i}`, [1])), 'at most 8 series per chart'],
  ]) {
    assert.throws(() => render(chartOf(marks)), (err) => err instanceof RangeError && err.message === `render: ${want}`, want)
  }
  assert.throws(() => render(chartOf([many(5000)])), /a treemap of 5000 leaves; at most \d+ can be drawn/)
})

test('rows of a grouped treemap: in the order given, each named by its leaf and its group', () => {
  const f = draw([leaves('People', [240, null]), leaves('Cloud', [200, 450, 50, 0.01], { class: 'cloud' })], { y: { label: 'Spend', unit: 'K' } })
  assert.deepEqual(f.tips.rows.map((r) => [r.ky, r.k, r.v[0][0]]), [
    ['People', 'Compute', 1], ['People', 'Storage', 1], ['Cloud', 'Compute', 2], ['Cloud', 'Storage', 2], ['Cloud', 'Other', 2], ['Cloud', 'DNS', 2],
  ])
  // DNS is too small to draw and Storage has no size: rows without a target.
  assert.deepEqual(select(f.root, '[data-hp-i]').map((el) => el.attrs['data-hp-i']), ['0', '2', '3', '4'])
  assert.deepEqual(select(f.root, 'g.hp-series').map((g) => [g.attrs['data-hp-series'], g.attrs.class]), [['People', 'hp-series hp-s1'], ['Cloud', 'hp-series hp-s2 cloud']])
  const flat = draw([leaves('', [3, 2, 1])])
  assert.ok(flat.tips.rows.every((r) => !('ky' in r)))
  assert.equal(select(draw([leaves('a', [null, 0])]).root, 'text.hp-empty').length, 1)
})

const near = (a, b) => a.length === b.length && a.every((r, i) => r.every((v, j) => Math.abs(v - b[i][j]) < 1e-9))

test('squarify: the layout of the paper, zeros and ties', () => {
  const third = 7 / 3
  for (const [sizes, r, want] of [
    [[6, 6, 4, 3, 2, 2, 1], [0, 0, 6, 4], [[0, 0, 3, 2], [0, 2, 3, 4], [3, 0, 3 + 12 / 7, third], [3 + 12 / 7, 0, 6, third], [3, third, 4.2, 4], [4.2, third, 5.4, 4], [5.4, third, 6, 4]]],
    [[], [0, 0, 6, 4], []],
    [[3], [1, 2, 6, 4], [[1, 2, 6, 4]]],
    [[0, 0], [1, 2, 7, 4], [[4, 3, 4, 3], [4, 3, 4, 3]]],
    [[0, 3, 0, 1, 0], [0, 0, 10, 4], [[0, 0, 7.5, 0], [0, 0, 7.5, 4], [0, 4, 7.5, 4], [7.5, 0, 10, 4], [10, 0, 10, 4]]],
    [[1, 1], [3, 0, 3, 4], [[3, 0, 3, 4], [3, 0, 3, 4]]],
  ]) {
    const got = squarify(sizes, r)
    assert.ok(near(got, want), `${JSON.stringify(sizes)}: ${JSON.stringify(got)}`)
  }
  // A tie keeps the row open, noise in the last digits or not.
  for (const y of [[1, 1], [1, 1 + 1e-12], [1 + 1e-12, 1], [0.1 + 0.2, 0.3]]) {
    assert.ok(Math.abs(squarify(y, [0, 0, 100, 100])[0][3] - 50) < 1e-6, String(y))
  }
  assert.equal(squarify([1.1, 1], [0, 0, 100, 100])[0][3], 100)
})

test('squarify: every tile has its share, inside, without overlaps or gaps', () => {
  let seed = 9
  const rnd = () => (seed = (seed * 48271) % 2147483647) / 2147483647
  for (let run = 0; run < 100; run++) {
    const [x0, y0, x1, y1] = [8, 30.5, 48 + rnd() * 900, 70.5 + rnd() * 500]
    const sizes = Array.from({ length: 1 + Math.floor(rnd() * 40) }, () => (rnd() < 0.2 ? 0 : rnd() < 0.2 ? Math.exp(-20 * rnd()) : rnd()))
    const total = sizes.reduce((a, b) => a + b, 0)
    if (!total) continue
    const whole = (x1 - x0) * (y1 - y0)
    const boxes = squarify(sizes, [x0, y0, x1, y1])
    boxes.forEach((b, i) => {
      assert.ok(b[0] >= x0 && b[1] >= y0 && b[2] <= x1 && b[3] <= y1 && b[0] <= b[2] && b[1] <= b[3], `${b}`)
      assert.ok(Math.abs((b[2] - b[0]) * (b[3] - b[1]) - (whole * sizes[i]) / total) <= 1e-6 * whole)
      for (const a of boxes.slice(0, i)) assert.ok(Math.min(a[2], b[2]) - Math.max(a[0], b[0]) <= 1e-9 || Math.min(a[3], b[3]) - Math.max(a[1], b[1]) <= 1e-9)
    })
  }
})
