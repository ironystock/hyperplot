// units.test.mjs: unit charts, values as rows of icons in mode "el" (spec
// §3.5.1), against Go's fixture and rules (plot/units_test.go).
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { iconPath, ICON_NAMES } from './icons.mjs'
import { render } from './render.mjs'
import { elProblems, fixture, parseChart, select, text } from './testing.mjs'
import { icons, nextStep } from './units.mjs'

const teams = { categories: ['Design', 'Sales'] }
const units = (y, extra = {}) => ({ type: 'units', name: 'Women', x: teams, y, ...extra })
const chartOf = (marks, chart = {}) => ({ id: 'u', title: 'Staff', width: 320, ...chart, marks })
const draw = (marks, chart) => {
  const f = parseChart(render(chartOf(marks, chart)))
  assert.deepEqual(elProblems(f), [])
  return f
}
const texts = (f, q) => select(f.root, q).map(text)
const desc = (f) => texts(f, 'desc')[0]
// drawn is the number of icons of each path.
const drawn = (f) => select(f.root, 'path.hp-units').map((el) => (el.attrs.d ?? '').split('Z').length - 1)

test('units-el: the chart and the table equal the reference\'s, byte for byte', () => {
  const { svg, table } = render(JSON.parse(fixture('units-el/input.json')).chart)
  assert.equal(svg, fixture('units-el/chart.svg'))
  assert.equal(table, fixture('units-el/table.html'))
})

test('a value is the nearest whole number of icons, and its text the value', () => {
  const f = draw([units([37, 4]), units([null, 15], { name: 'Men' })].map((m) => ({ ...m, per: 10 })), { y: { unit: ' people' } })
  assert.deepEqual(drawn(f), [4, 0, 0, 2]) // a path per category, also where it draws nothing
  assert.deepEqual(f.tips.rows.map((r) => r.v.map((v) => v[2])), [['37 people', '–'], ['4 people', '15 people']])
  assert.deepEqual(texts(f, 'text.hp-legend-label'), ['Women', 'Men', '= 10 people'])
  assert.equal(desc(f), 'Unit chart with 2 series: Women, Men, over 2 categories from Design to Sales. Each icon is 10 people; counts are rounded to the nearest icon. Values 4 to 37 people. 1 value too small for an icon. 1 value missing.')
  assert.deepEqual([[0.35, 0.1], [4.5, 1], [4.49, 1], [-3, 1], [NaN, 1]].map(([v, per]) => icons(v, per)), [4, 5, 4, 0, 0])
})

test('an icon stands for more when the icons do not fit, and the chart says so', () => {
  const f = draw([units([50000, 700])])
  assert.deepEqual(texts(f, 'text.hp-legend-label')[1], '= 500')
  assert.match(desc(f), /Each icon is 500, raised from 1 so that the icons fit;/)
  assert.deepEqual([[1, false], [2, false], [0.5, false], [0.3, true], [20, true], [21, true]].map((a) => nextStep(...a)), [2, 5, 1, 0.5, 20, 50])
})

test('the icons: one closed subpath each, the same commands at any size', () => {
  for (const name of ICON_NAMES) {
    const shape = (size) => iconPath(name, 3, 7, size).replace(/[-\d.,]+/g, '')
    assert.equal(shape(8), shape(31.5))
    assert.match(shape(8), /^M[^MZ]*Z$/)
  }
  // Horizontal changes nothing: the categories run down the page anyway.
  const marks = [units([3, 5], { icon: 'person' })]
  assert.deepEqual(render(chartOf(marks, { horizontal: true })), render(chartOf(marks)))
})

test('a unit chart without rows, and what one refuses', () => {
  const f = draw([units([], { x: { categories: [] } })])
  assert.deepEqual([texts(f, 'text.hp-empty'), desc(f)], [['No data'], 'Unit chart of Women. No data.'])
  for (const [marks, want] of [
    [[units([1, 2], { icon: 'star' })], 'render: mark 0 (units "Women"): icon "star" is unknown (dot, square, person)'],
    [[units([1, 2], { per: -1 })], 'render: mark 0 (units "Women"): per -1 is not a positive number (0 means 1)'],
    [[units([1, 2]), units([1, 2], { per: 5 })], 'render: mark 1 (units "Women"): per 5 differs from the 1 of mark 0; all icons of a chart stand for the same'],
    [[units([1, 2]), units([1, 2], { icon: 'person' })], 'render: mark 1 (units "Women"): icon differs from that of mark 0; colours tell the series apart'],
    [[units([1, 2]), { type: 'bar', x: teams, y: [1, 2] }], 'render: mark 1 (bar) cannot share a chart with mark 0 (units "Women"): units share one only with other units'],
  ]) {
    assert.throws(() => render(chartOf(marks)), { name: 'RangeError', message: want })
  }
})
