// align.test.mjs: small multiples, against Go's rules (plot/align_test.go).
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { align } from './align.mjs'
import { chartsFromInput, supported } from './render-fixtures.mjs'
import { render } from './render.mjs'
import { elProblems, fixture, fixtureProblems, parseChart, select, text } from './testing.mjs'

const T0 = Date.UTC(2026, 2, 3, 14, 0)
const minutes = (n, step) => ({ times: Array.from({ length: n }, (_, i) => T0 + i * step * 60000) })
const cats = (...categories) => ({ categories })
const xs = (...floats) => ({ floats })
const of = (...marks) => ({ marks })
const line = (name, x, y, extra = {}) => ({ type: 'line', name, x, y, ...extra })

const frozen = (v) => {
  if (v && typeof v === 'object' && !Object.isFrozen(v)) Object.values(Object.freeze(v)).forEach(frozen)
  return v
}

/** aligned aligns charts, frozen, draws every copy and returns them with the drawn ones parsed. */
function aligned(share, ...charts) {
  const out = align(frozen(charts.map((c, i) => ({ id: `p${i}`, title: `Panel ${i}`, ...c }))), share)
  assert.equal(out.length, charts.length)
  return { out, docs: out.map((c) => parseChart(render(c))) }
}

const attrs = (docs, name) => docs.map((d) => d.root.attrs[name])
/** same checks that every chart has one value of each attribute of the root, and returns the values. */
const same = (docs, ...names) => names.map((name) => {
  const all = attrs(docs, name)
  assert.equal(new Set(all).size, 1, `${name}: ${all.join(' | ')}`)
  return all[0]
})
const [PLOT, X, Y] = ['data-hp-plot', 'data-hp-x', 'data-hp-y']
const ticks = (doc, axis) => select(doc.root, `.hp-axis-${axis} text.hp-tick`).map(text)
/** drawn lists a chart's series, "name=slot", in drawing order. */
const drawn = (doc) => select(doc.root, 'g.hp-series').map((g) => `${g.attrs['data-hp-series']}=${/ hp-s(\d)/.exec(g.attrs.class)[1]}`).join(' ')

test('one chart is what it was, whatever it is', () => {
  for (const name of ['line-time', 'bars-band', 'bubble-xy', 'cells-xy', 'log-y', 'bins-time', 'pie-el', 'hbar-el', 'funnel-el', 'treemap-el', 'gauge-el', 'heatmap-el', 'radar-el', 'units-el', 'dumbbell-band', 'diverging-band', 'annotations-shape']) {
    const [[, chart]] = chartsFromInput(JSON.parse(fixture(`${name}/input.json`)))
    for (const share of ['xy', 'x', 'y', 'none']) assert.deepEqual(render(align([chart], share)[0]), render(chart), `${name}, ${share}`)
  }
})

test('lines over time that differ in all that can differ share both axes, their ticks and one plot', () => {
  const a = { y: { unit: ' ms' }, ...of(line('p50', minutes(5, 5), [1, 2, 3, 2, 1])) }
  const b = of(line('p95', minutes(9, 5), [1e6, 2e6, 3e6, 1, 1, 1, 1, 1, 12345678]), line('p50', minutes(9, 5), [1, 2, 3, 4, 5, 6, 7, 8, 9]))
  const c = of(line('p95', minutes(2, 90), [5, -400]))
  let { docs } = aligned('xy', a, b, c)
  assert.deepEqual(same(docs, PLOT, X, Y).slice(1), [`time ${T0} ${T0 + 90 * 60000}`, 'linear -2000000 14000000'])
  assert.deepEqual(ticks(docs[0], 'x'), ticks(docs[2], 'x'))
  assert.ok(ticks(docs[0], 'x').length > 1)
  // p50 comes first, so it has slot 1 in every chart, second in b.
  assert.deepEqual(docs.map(drawn), ['p50=1', 'p95=2 p50=1', 'p95=2'])
  docs = aligned(undefined, a, b, c).docs
  same(docs, PLOT, X, Y) // 'xy' is the default

  docs = aligned('x', a, b, c).docs
  same(docs, PLOT, X)
  assert.deepEqual(attrs(docs, Y), ['linear 1 3', 'linear 0 14000000', 'linear -400 100'])
  docs = aligned('y', a, b, c).docs
  same(docs, PLOT, Y)
  assert.equal(new Set(attrs(docs, X)).size, 3)
  docs = aligned('none', a, b, c).docs
  same(docs, PLOT)
  assert.equal(new Set(attrs(docs, Y)).size, 3)
  assert.deepEqual(docs.map(drawn), ['p50=1', 'p95=2 p50=1', 'p95=2'])
})

test('a shared domain holds what each chart asks of its own, rounded once', () => {
  const l = (...y) => of(line('l', xs(0, 1, 2), y))
  const fixed = (domain, ...y) => ({ y: { domain }, ...l(...y) })
  const area = (...y) => of({ type: 'area', name: 'l', x: xs(0, 1, 2), y })
  const log = (...y) => ({ y: { log: true }, ...l(...y) })
  const stacked = { stack: true, marks: [area(20, 30, 40).marks[0], { ...area(20, 30, 60).marks[0], name: 'm' }] }
  for (const [name, charts, y, x = 'linear 0 2'] of [
    ['union, rounded once', [l(12, 13, 14), l(97, 55, 41)], 'linear 10 100'],
    ['an area brings zero', [l(52, 53, 54), area(20, 30, 40)], 'linear 0 60'],
    ['after stacking', [l(1, 2, 3), stacked], 'linear 0 100'],
    ['y.zero of one', [l(52, 53, 54), { y: { zero: true }, ...l(51, 52, 53) }], 'linear 0 60'],
    ['a fixed domain that holds all', [l(12, 13, 14), fixed([3, 97], 1, 2, 3)], 'linear 3 97'],
    ['two fixed domains', [fixed([3, 50], 4, 5, 6), fixed([40, 97], 1, 2, 3)], 'linear 3 97'],
    ['a fixed domain that does not', [l(12, 13, 114), fixed([3, 97], 1, 2, 3)], 'linear 0 120'],
    ['a fixed domain, reversed', [l(12, 13, 14), fixed([97, 3], 1, 2, 3)], 'linear 3 97'],
    ['a fixed domain with equal ends is none', [l(12, 13, 14), fixed([50, 50], 97, 55, 41)], 'linear 10 100'],
    ['data outside a fixed domain', [l(12, 13, 14), fixed([3, 97], 1, 2, 3000)], 'linear 3 97'],
    ['all zeros', [area(0, 0, 0), area(20, 30, 40)], 'linear 0 40'],
    ['nothing but zeros', [area(0, 0, 0), l(0, 0, 0)], 'linear -1 1'],
    ['a rule counts', [l(1, 2, 3), { marks: [...l(1, 2, 3).marks, { type: 'rule', y: 38 }] }], 'linear 0 40'],
    ['log', [log(3, 40, 400), log(0, 4000, 80000)], 'log 2 100000'],
    ['bins are not rounded', [of({ type: 'bins', name: 'l', edges: xs(0.5, 1.5, 2.5), y: [3, 4] }), l(1, 2, 3)], 'linear 0 4', 'linear 0 2.5'],
    ['missing values', [l(null, 13, 14), l(Infinity, 55, 1e301)], 'linear 10 55'],
  ]) {
    assert.deepEqual(same(aligned('xy', ...charts).docs, PLOT, X, Y).slice(1), [x, y], name)
  }
})

test('charts of one size have the same ticks on a shared axis, though a legend left one less room alone', () => {
  const l = (name, k) => line(name, xs(0, 7 * k), [0, 159 * k])
  for (const [width, height] of [[240, 160], [320, 200], [640, 320], [undefined, undefined]]) {
    const small = of(l('p', 1))
    const large = { y: { unit: ' MB' }, ...of(l('p', 0.4), l('q', 0.7)) }
    const { out, docs } = aligned('xy', { width, height, ...small }, { width, height, ...large }, { width, height, ...of() })
    const [first, ...others] = docs.map((d) => [ticks(d, 'x'), ticks(d, 'y')])
    assert.ok(first.every((t) => t.length > 1))
    for (const t of others) assert.deepEqual(t, first, `${width} by ${height}`)
    // One more chart, aligned with the copies, has theirs.
    const more = aligned('xy', ...out, { width, height, title: 'More', ...small }).docs
    for (const d of more) assert.deepEqual([ticks(d, 'x'), ticks(d, 'y')], first, `${width} by ${height}, and one more`)
  }
  // Another size has another plot, and as many ticks as fit it.
  const { docs } = aligned('xy', { height: 120, ...of(l('p', 1)) }, { height: 600, ...of(l('p', 1)) })
  assert.ok(ticks(docs[0], 'y').length < ticks(docs[1], 'y').length)
})

test('every bubble of every chart is whole in the shared domains, on one size scale', () => {
  const bubbles = (x, y, size) => of({ type: 'dot', name: 'l', x: xs(...x), y, size })
  for (const log of [false, true]) {
    const y = { log }
    const { out, docs } = aligned('xy', { y, ...bubbles([5, 6, 7], [10, 14, 19.9], [1, 4, 9]) }, { y, ...bubbles([5, 90], [30, 400], [100, 3]) })
    same(docs, PLOT, X, Y)
    assert.deepEqual(out.map((c) => c.bubble.max), [100, 100])
    for (const { root } of docs) {
      const [L, T, R, B] = root.attrs[PLOT].split(' ').map(Number)
      for (const { attrs: { cx, cy, r } } of select(root, 'circle.hp-dot')) {
        assert.ok(cx - r >= L - 0.1 && +cx + +r <= R + 0.1 && cy - r >= T - 0.1 && +cy + +r <= B + 0.1, `log ${log}: ${cx} ${cy} ${r} in ${L} ${T} ${R} ${B}`)
      }
      assert.ok(ticks({ root }, 'y').length > 1)
    }
  }
})

test('a chart from align() takes another domain as any chart does', () => {
  const bubbles = (y) => of({ type: 'dot', name: 'l', x: xs(0, 1, 2), y, size: [1, 4, 9] })
  for (const horizontal of [false, true]) {
    const chart = (y) => (horizontal ? { horizontal, marks: [{ ...bubbles(y).marks[0], x: cats('a', 'b', 'c') }] } : bubbles(y))
    const [first] = aligned('xy', chart([100, 140, 199]), chart([300, 140, 990])).out
    for (const domain of [[0, 1e6], [150, 260], [0.5, 0.9]]) {
      const axes = (keep) => ({ ...first, y: { ...(keep ? first.y : {}), domain }, ...(horizontal ? {} : { x: { ...(keep ? first.x : {}), domain } }) })
      assert.deepEqual(render(axes(true)), render(axes(false)), `${domain}`)
    }
  }
})

test('one list of categories, in which a chart keeps the places of those it lacks', () => {
  const bars = (...c) => of({ type: 'bar', name: 'Spend', x: cats(...c), y: c.map((_, i) => 10 * i + 10) })
  const charts = [bars('Jan', 'Mar'), bars('Jan', 'Feb', 'Mar'), bars('Dec', 'Jan'), bars('x')]
  let { out, docs } = aligned('xy', ...charts)
  for (const c of out) assert.deepEqual(c.x.categories, ['Dec', 'Jan', 'Feb', 'Mar', 'x'])
  for (const of of [(c) => c.x.categories, (c) => c.y.domain, (c) => c.minMargins]) assert.equal(new Set(out.map(of)).size, 4) // no two share one
  same(docs, PLOT, X, Y)
  assert.deepEqual(docs[0].tips.rows.map((r) => [r.k, r.v[0][2]]), [['Dec', '–'], ['Jan', '10'], ['Feb', '–'], ['Mar', '20'], ['x', '–']])
  assert.equal(select(docs[0].table, 'tbody > tr').length, 5)
  assert.match(docs[0].desc, /5 categories from Dec to x/)
  out = aligned('y', bars('Jan', 'Mar'), bars('Feb')).out
  assert.equal(out[0].x?.categories, undefined)

  // Horizontal charts share them as x and their values as y.
  docs = aligned('xy', ...charts.map((c) => ({ ...c, horizontal: true }))).docs
  same(docs, PLOT)
  for (const d of docs) assert.deepEqual(d.tips.rows.map((r) => r.k), ['Dec', 'Jan', 'Feb', 'Mar', 'x'])
  for (const axis of ['x', 'y']) assert.deepEqual(ticks(docs[0], axis), ticks(docs[3], axis))

  // A category without a value in any chart of a figure is listed too.
  const line2 = (y) => ({ ...of(line('a', cats('a', 'b', 'c'), y)) })
  docs = aligned('xy', line2([1, null, 2]), line2([null, null, 3])).docs
  assert.deepEqual(docs.map((d) => ticks(d, 'x')), [['a', 'b', 'c'], ['a', 'b', 'c']])
})

test('waterfalls that each leave out some steps are aligned, though only the last has them all', () => {
  const steps = (...c) => of({ type: 'waterfall', name: 'Cash', x: cats(...c), y: c.map(() => 1) })
  const { out } = aligned('xy', steps('Refunds', 'Tax'), steps('Sales', 'Tax'), steps('Sales', 'Refunds', 'Tax'))
  assert.deepEqual(out[0].x.categories, ['Sales', 'Refunds', 'Tax'])
})

test('a chart that waits for data is drawn on the axes of the others, and has no say in them', () => {
  for (const [kind, x, none] of [['linear', xs(3, 9), xs()], ['time', minutes(2, 5), { times: [] }], ['band', cats('a', 'b'), cats()]]) {
    const full = of(line('a', x, [100, 200]))
    for (const [name, empty] of Object.entries({
      'no points': of(line('a', none, [])),
      'no marks': of(),
      'no values': of(line('a', x, [null, null])),
      'only rules': of({ type: 'rulex', x: Object.fromEntries(Object.entries(x).map(([k, v]) => [k, [v[0]]])) }),
    })) {
      const { docs } = aligned('xy', full, empty, empty)
      const [, onX, onY] = same(docs, PLOT, X, Y)
      assert.ok(onX.startsWith(kind) && onY === 'linear 100 200', `${kind}, ${name}: ${onX}, ${onY}`)
      assert.deepEqual(ticks(docs[1], 'x'), ticks(docs[0], 'x'))
      assert.equal(select(docs[1].root, '.hp-empty').length, 1, `${kind}, ${name}`)
      assert.equal(select(docs[1].table, 'tbody > tr').length, 0)
    }
  }
  // Charts that all wait are left as they are, whatever they wait for.
  for (const none of [cats(), xs(), { times: [] }, undefined]) {
    const wait = none ? of(line('a', none, [])) : of()
    const alone = parseChart(render({ id: 'w', title: 'W', ...wait })).root.attrs
    const { out, docs } = aligned('xy', wait, wait, wait)
    for (const c of out) assert.deepEqual([c.x?.categories, c.x?.domain, c.x?.timeDomain], [undefined, undefined, undefined])
    same(docs, PLOT)
    assert.deepEqual(attrs(docs, X), Array(3).fill(alone[X]))
    for (const d of docs) assert.equal(select(d.root, '.hp-empty').length, 1)
  }
})

test('a name keeps one colour, whatever its place and its mark', () => {
  const l = (name, slot) => line(name, xs(1), [1], { slot })
  const ab = cats('a', 'b', 'rest')
  const pie = (extra) => of({ type: 'pie', x: ab, y: [3, 2, 1], ...extra })
  const div = (name, neutral) => ({ type: 'diverging', name, x: ab, y: [3, 2, 1], neutral })
  const tree = (name) => ({ type: 'treemap', name, x: ab, y: [3, 2, 1] })
  for (const [name, charts, want] of [
    ['by appearance', [of(l('a')), of(l('b'), l('a'))], ['a=1', 'b=2 a=1']],
    ['a pin in a later chart', [of(l('a'), l('b')), of(l('a', 2))], ['a=2 b=1', 'a=2']],
    ['one pin twice', [of(l('a', 3)), of(l('a', 3))], ['a=3', 'a=3']],
    ['markup', [of(l('"><script>')), of(l('</g>'), l('"><script>'))], ['"><script>=1', '</g>=2 "><script>=1']],
    ['no names', [of(l('')), of(l(''), l(''))], ['Series 1=1', 'Series 1=1 Series 2=2']],
    ['one name twice', [of(l('a'), l('a')), of(l('b'), l('a'))], ['a=1 a=2', 'b=3 a=1']],
    ['other marks', [of(l('a')), of({ type: 'funnel', name: 'b', x: ab, y: [3, 2, 1] }), of({ type: 'gauge', name: 'a', value: 0, max: 1 })], ['a=1', 'b=2', 'a=1']],
    ['a gauge named by its axis', [of(l('a'), l('b')), { y: { label: 'b' }, ...of({ type: 'gauge', value: 0, max: 1 }) }], ['a=1 b=2', 'b=2']],
    ['slices, and the rest last', [pie({ other: 'rest' }), of(l('c'), l('b'))], ['a=1 b=2 rest=4', 'c=3 b=2']],
    ['a pinned slice', [pie({ slots: [0, 0, 1] }), of(l('rest'))], ['a=2 b=3 rest=1', 'rest=1']],
    ['groups of leaves', [of(tree('b'), tree('a')), of(l('a'))], ['b=1 a=2', 'a=2']],
    ['the neutral level last', [of(div('no'), div('so so', true), div('yes')), of(l('d'))], ['no=1 so so=4 yes=2', 'd=3']],
  ]) {
    assert.deepEqual(aligned('none', ...charts).docs.map(drawn), want, name)
  }
  // Two names that the client sees as one, U+FFFD, are one.
  const { out } = aligned('none', of(l('\ud800')), of(l('x'), l('\udfff')))
  assert.deepEqual(out.map((c) => c.marks.map((m) => m.slot)), [[1], [2, 1]])
})

test('a dumbbell\'s name has one shape in all charts', () => {
  const d = (name, symbol) => ({ type: 'dumbbell', name, x: cats('x'), y: [1], ...(symbol && { symbol }) })
  for (const [name, charts, want] of [
    ['a chart lacks one', [of(d('a'), d('b'), d('c')), of(d('a'), d('c'))], ['a=circle b=diamond c=square', 'a=circle c=square']],
    ['another order', [of(d('a'), d('b')), of(d('b'), d('a'))], ['a=circle b=diamond', 'b=diamond a=circle']],
    ['set in a later chart', [of(d('a'), d('b')), of(d('b', 'circle'), d('a'))], ['a=diamond b=circle', 'b=circle a=diamond']],
    ['set in both', [of(d('a', 'x'), d('b')), of(d('a', 'square'), d('b'))], ['a=x b=circle', 'a=square b=circle']],
    ['two names that ask for one', [of(d('a', 'x'), d('b')), of(d('b', 'x'), d('a'))], ['a=x b=', 'b=x a=']],
    ['more names than shapes', [of(d('a'), d('b'), d('c')), of(d('d'), d('e'), d('f')), of(d('a'), d('g'))], ['a=circle b=diamond c=square', 'd=triangle e=triangle-down f=x', 'a=circle g=']],
    ['no names', [of(d(''), d('')), of(d(''), d(''))], ['=circle =diamond', '=circle =diamond']],
    ['no name after one with a name', [of(d('a'), d('')), of(d(''), d('a'))], ['a=circle =diamond', '=diamond a=circle']],
  ]) {
    const { out, docs } = aligned('none', ...charts)
    assert.deepEqual(out.map((c) => c.marks.map((m) => `${m.name}=${m.symbol ?? ''}`).join(' ')), want, name)
    for (const { root } of docs) { // two series of a chart never have one shape
      const shapes = select(root, 'g.hp-series').map((g) => g.attrs['data-hp-symbol'] ?? 'circle')
      assert.equal(new Set(shapes).size, shapes.length, name)
    }
  }
})

test('charts that cannot share say which and why', () => {
  const l = (name, slot, extra) => ({ ...extra, ...of(line(name, xs(1, 2), [1, 2], { slot })) })
  const ab = cats('a', 'b')
  const bar = of({ type: 'bar', name: 'a', x: ab, y: [1, 2] })
  const heat = (thresholds, ...rows) => of({ type: 'heatmap', name: 'h', x: { categories: rows.map(() => 'c') }, rows: cats(...rows), y: rows.map(() => 0), thresholds })
  const names = (n, of) => Array.from({ length: n }, (_, i) => of(String(i)))
  const wf = (...c) => of({ type: 'waterfall', x: cats(...c), y: [1, 2] })
  const radar = (...c) => of({ type: 'radar', x: cats(...c), y: c.map(() => 1) })
  for (const [name, charts, share, want] of [
    ['none', [], 'xy', 'align: takes 1 to 64 charts, not 0'],
    ['65', names(65, () => of()), 'xy', 'align: takes 1 to 64 charts, not 65'],
    ['no array', undefined, 'xy', 'align: takes 1 to 64 charts, not none'],
    ['share', [of()], 'both', 'align: share "both" is unknown (xy, x, y, none)'],
    ['a chart\'s own error', [of(), of(), of(line('p', xs(1, 2), []))], 'xy', 'align: chart 2: mark 0 (line) has 2 x values but 0 y values'],
    ['one chart\'s own error', [of(line('p', xs(1, 2), []))], 'xy', 'align: chart 0: mark 0 (line) has 2 x values but 0 y values'],
    ['one name, two pins', [l('p95', 1), of(), l('p95', 3)], 'xy', 'align: chart 2: mark 0 (line "p95"): slot 3, but chart 0 pins "p95" to slot 1'],
    ['two names, one pin', [l('a', 1), l('b', 1)], 'none', 'align: chart 1: mark 0 (line "b"): slot 1, but chart 0 pins "a" to slot 1'],
    ['two unnamed, two pins', [l('', 1), l('', 2)], 'none', 'align: chart 1: mark 0 (line): slot 2, but chart 0 pins series 1 to slot 1'],
    ['a slice\'s pin', [l('b', 1), of({ type: 'pie', x: ab, y: [1, 2], slots: [0, 2] })], 'none', 'align: chart 1: mark 0 (pie): category "b": slot 2, but chart 0 pins "b" to slot 1'],
    ['nine names', names(9, (n) => l(n)), 'xy', 'align: the charts have 9 series names; at most 8 can be told apart by colour, so name each series for what it measures and say in title what sets its chart apart'],
    ['kinds', [of(), l('a'), bar], 'xy', 'align: chart 2: mark 0 (bar "a") has categories x values, but chart 1 has floats; charts that share x need one kind'],
    ['kinds without data', [of(line('', { times: [] }, [])), l('a')], 'x', 'align: chart 1: mark 0 (line "a") has floats x values, but chart 0 has times; charts that share x need one kind'],
    ['kinds, a radar', [l('a'), radar('a', 'b', 'c')], 'x', 'align: chart 1: mark 0 (radar) has categories x values, but chart 0 has floats; charts that share x need one kind'],
    ['kinds, a rule', [l('a'), of({ type: 'rulex', x: minutes(1, 1) })], 'x', 'align: chart 1: mark 0 (rulex) has times x values, but chart 0 has floats; charts that share x need one kind'],
    ['kinds, a list', [l('a'), { x: ab, ...of() }], 'x', 'align: chart 1: x.categories has categories x values, but chart 0 has floats; charts that share x need one kind'],
    ['log and linear y', [l('a'), l('a', 0, { y: { log: true } })], 'y', 'align: chart 1: the y axis is log, but chart 0\'s is linear; charts that share it need one scale'],
    ['log and linear x', [l('a', 0, { x: { log: true } }), l('a')], 'xy', 'align: chart 1: the x axis is linear, but chart 0\'s is log; charts that share it need one scale'],
    ['the first chart that differs', [l('a'), l('a', 0, { y: { log: true } }), l('a', 0, { x: { log: true } })], 'xy', 'align: chart 1: the y axis is log, but chart 0\'s is linear; charts that share it need one scale'],
    ['a waterfall in another order', [wf('a', 'b'), wf('b', 'a')], 'xy', 'align: chart 1: mark 0 (waterfall): x.categories lists "a" before "b"; keep the order of the steps, since each follows from the one before'],
    ['thresholds', [heat([1, 2], 'r'), heat(undefined, 'r'), heat([1, 3], 'r')], 'xy', 'align: chart 2: mark 0 (heatmap "h"): thresholds differ from chart 0\'s; charts that share y colour by one set'],
    ['too many cells together', [heat(undefined, ...names(1500, (n) => `r${n}`)), heat(undefined, ...names(1500, (n) => `s${n}`))], 'xy', 'align: chart 0: mark 0 (heatmap "h"): with the rows and columns of the other charts, 3000 rows by 1 columns are 3000 cells, more than 2000'],
  ]) {
    assert.throws(() => align(charts, share), (err) => (assert.equal(err.message, want, name), true))
  }
  assert.throws(() => align([radar(...'1234567'), radar(...'abcdef')], 'x'), /^RangeError: align: chart 0: .*13 spokes/)
  for (const [charts, share] of [
    [names(64, () => of()), 'xy'], [names(8, (n) => l(n)), 'xy'], [[l('a'), bar], 'y'], [[l('a'), l('a', 0, { y: { log: true } })], 'x'],
    [[of({ type: 'pie', x: ab, y: [1, 2] }), l('c'), of({ type: 'gauge', name: 'g', value: 0, max: 1 })], 'xy'], [[heat([1, 2], 'r'), heat([1, 3], 'r')], 'x'],
  ]) assert.equal(aligned(share, ...charts).out.length, charts.length)
})

// pairs are charts of every kind of mark, in pairs that differ in their
// data, their labels and their header rows.
function pairs() {
  const [x, more] = [cats('Q1', 'Q2', 'Q3'), cats('Q2', 'Q3', 'A quarter with a long name')]
  const [a, b] = [[4, 7, 5], [2000, 3000, 6000]]
  const two = (type, first, second = {}, chart = {}) => [
    { ...chart, ...of({ type, name: 'a', x, y: a, ...first }) },
    { y: { unit: ' USD' }, legend: 'show', ...chart, ...of({ type, name: 'a', x: more, y: b, ...first, ...second }) },
  ]
  const both = (type, chart = {}) => [
    { ...chart, ...of({ type, name: 'a', x, y: a }, { type, name: 'b', x, y: b }) },
    { ...chart, ...of({ type, name: 'b', x: more, y: a }, { type, name: 'a', x: more, y: a }) },
  ]
  const horizontal = { horizontal: true }
  return {
    line: two('line'),
    bar: two('bar'),
    'horizontal bar': two('bar', {}, {}, horizontal),
    'horizontal dot': two('dot', { size: [1, 5, 9] }, {}, horizontal),
    dot: two('dot', { x: xs(...a) }, { x: xs(...b) }),
    bubble: two('dot', { x: xs(...a), size: [1, 2, 3] }, { x: xs(...b), size: [90, 5, 9] }),
    waterfall: two('waterfall', {}, { x }),
    box: two('box', { x: cats('Q1'), y: undefined, samples: [a] }, { x: cats('Q2'), samples: [b] }),
    candle: two('candle', { x: minutes(3, 5), y: undefined, open: a, high: [9, 9, 9], low: [1, 1, 1], close: a }, { x: minutes(3, 90), high: [99, 99, 99] }),
    bins: two('bins', { x: undefined, edges: xs(0, 1, 2, 3) }, { edges: xs(2, 4, 6, 8) }),
    cells: two('cells', { x: undefined, y: undefined, x0: 0, y0: 0, cellSize: 1, cols: 3, values: a, thresholds: [5] }, { x0: 5, y0: 5, cellSize: 2, cols: 1, values: b }),
    bullet: two('bullet', { target: a }, { ranges: [{ to: 9000, label: 'ok' }] }),
    dumbbell: both('dumbbell'),
    diverging: both('diverging'),
    'horizontal dumbbell': both('dumbbell', horizontal),
    'horizontal diverging': both('diverging', horizontal),
    pie: two('pie', {}, { hole: 0.6 }),
    gauge: two('gauge', { x: undefined, y: undefined, value: 3, max: 10 }, { value: 3000, max: 10000, ranges: [{ to: 10, label: 'ok' }] }),
    treemap: two('treemap'),
    funnel: two('funnel', { y: [9, 5, 1] }, { y: [90000, 5, 1] }),
    heatmap: two('heatmap', { rows: cats('r', 'r', 's') }, { rows: cats('s', 'a long row name', 's'), showValues: true }),
    radar: two('radar'),
    units: two('units'),
  }
}

test('charts of every kind of mark share what share names, and stay as they are when aligned again', () => {
  for (const [name, pair] of Object.entries(pairs())) {
    for (const share of ['xy', 'x', 'y', 'none']) {
      for (const height of [undefined, 260]) {
        const { out, docs } = aligned(share, ...pair.map((c) => ({ ...c, height })))
        const said = `${name}, ${share}, height ${height}`
        // A chart that is as high as it has rows has its own plot with them.
        const rows = height === undefined && ['y', 'none'].includes(share) && /horizontal|funnel|heatmap|units/.test(name)
        if (!rows) same(docs, PLOT, ...(share === 'xy' ? [X, Y] : []))
        for (const d of docs) if (d.tips.mode === 'el') assert.deepEqual(elProblems(d), [], said)
        const again = align(out, share)
        assert.deepEqual(again.map(render), out.map(render), said)
      }
    }
  }
})

test('radars share the scale of their rings, heatmaps their rows and colours, units their icons', () => {
  const { radar, heatmap, units } = pairs()
  let { out } = aligned('xy', ...radar, of({ type: 'radar', name: 'a', x: cats(), y: [] }))
  for (const c of out) assert.deepEqual([c.y.domain, c.x.categories.length], [[0, 6000], 4])
  out = aligned('xy', { ...radar[0], y: { domain: [0, 7000] } }, radar[1]).out
  assert.deepEqual(out[1].y.domain, [0, 7000]) // it holds the rest
  assert.equal(aligned('x', ...radar).out[0].y?.domain, undefined)

  let docs
  ;({ out, docs } = aligned('xy', ...heatmap, of({ type: 'heatmap', name: 'a', x: cats(), rows: cats(), y: [] })))
  assert.ok(out[0].marks[0].thresholds.length)
  for (const [i, d] of docs.entries()) {
    assert.deepEqual(out[i].marks[0].thresholds, out[0].marks[0].thresholds)
    assert.deepEqual(ticks(d, 'y'), ['r', 's', 'a long row name'])
    assert.deepEqual([d.tips.rows.length, d.tips.cols], [12, 4])
  }
  assert.deepEqual(docs[2].tips.rows.map((r) => r.v[0][2]), Array(12).fill('–'))
  out = aligned('y', heatmap[0], { ...heatmap[1], y: { domain: [0, 10000] } }).out
  assert.deepEqual(out[0].marks[0].thresholds, [2000, 4000, 6000, 8000])

  ;({ out, docs } = aligned('xy', ...units))
  assert.equal(out[0].marks[0].per, out[1].marks[0].per)
  assert.ok(out[0].marks[0].per >= 10)
  assert.ok(select(docs[0].root, '.hp-legend-item').length) // it says what an icon stands for
  assert.equal(aligned('x', ...units).out[0].marks[0].per, undefined)
})

test('64 charts, each empty, sparse or full, from full size to a thumbnail', () => {
  for (const [width, height] of [[640, 320], [320, 160], [120, 80], [60, 60]]) {
    const { docs } = aligned('xy', ...Array.from({ length: 64 }, (_, i) => {
      const x = minutes(i % 7, 5)
      const y = x.times.map((_, k) => k * i * i)
      return { width, height, ...of(line('Requests', x, y), line('Errors', x, y)) }
    }))
    const [L, T, R, B] = same(docs, PLOT, X, Y)[0].split(' ').map(Number)
    assert.ok(R - L >= width / 5 && B - T >= height / 6, `${width} by ${height}: ${L} ${T} ${R} ${B}`)
  }
})

test('charts of two sizes keep them, and line up by their margins', () => {
  const [a, b] = pairs().line
  const { docs } = aligned('xy', { ...a, width: 300 }, { ...b, height: 500 })
  assert.deepEqual(docs.map(({ root }) => [root.attrs.width, root.attrs.height]), [['300', '320'], ['640', '500']])
  const margins = docs.map(({ root }) => {
    const [L, T, R, B] = root.attrs[PLOT].split(' ').map(Number)
    return [L, T, root.attrs.width - R, root.attrs.height - B].map((v) => v.toFixed(2))
  })
  assert.deepEqual(margins[0], margins[1])
})

/** settled aligns charts as aligned does, and again, which changes nothing. */
function settled(share, ...charts) {
  const { out, docs } = aligned(share, ...charts)
  assert.deepEqual(align(out, share).map(render), out.map(render))
  return { out, docs }
}
const alone = (chart) => parseChart(render({ id: 'w', title: 'Alone', ...chart }))
const plotOf = (doc) => doc.root.attrs[PLOT].split(' ').map(Number)

test('panels of every kind in four sizes settle', () => {
  for (const [name, pair] of Object.entries(pairs())) {
    for (const share of ['xy', 'x', 'y', 'none']) {
      const sizes = [[640, 320], [320, 200], [240, 140], [200, 300]]
      const { docs } = settled(share, ...sizes.flatMap(([width, height], i) => [0, 1].map((k) => ({ ...pair[(i + k) % 2], width, height }))))
      for (let i = 0; i < docs.length; i += 2) assert.equal(...attrs(docs.slice(i, i + 2), PLOT), `${name}, ${share}, ${sizes[i / 2]}`)
    }
  }
})

test('pies, gauges and radars line up with those of their size, and are no smaller than that takes', () => {
  const marks = [
    { type: 'gauge', name: 'a', value: 3, max: 10 },
    { type: 'pie', x: cats('Search', 'Direct', 'A category with a long name'), y: [5, 3, 2] },
    { type: 'radar', name: 'a', x: cats('Speed', 'Power', 'Range', 'Cost', 'Comfort'), y: [5, 3, 2, 4, 1] },
  ]
  const [gauge] = marks
  const wide = (doc) => plotOf(doc)[2] - plotOf(doc)[0]
  const large = { width: 320, height: 200 }
  for (const [mark, charts, want] of [ // want: how wide each plot is, null for as wide as alone
    ...marks.map((m) => [m, [large, { width: 240, height: 140 }, { width: 240, height: 140 }], null]),
    [gauge, [large, { width: 320, height: 400 }], null],
    [gauge, [{ ...large, minMargins: { left: 100 } }, { ...large, minMargins: { right: 100 } }], 120],
    [gauge, [{ ...large, minMargins: { left: 100 } }, large], 217],
    // The middle of the room is farther from the edge than a margin may be.
    [gauge, [{ width: 32768, height: 200, minMargins: { left: 16000 } }, { width: 32768, height: 200 }], null],
  ]) {
    const given = charts.map((c) => ({ ...c, ...of(mark) }))
    const { docs } = settled('xy', ...given)
    const at = {}
    docs.forEach((d, i) => {
      const said = `${mark.type} ${i} of ${JSON.stringify(charts)}`
      const least = want ?? wide(alone(given[i]))
      assert.ok(Math.abs(wide(d) - least) < 0.02, `${said}: ${wide(d)} px wide, not ${least}`)
      assert.equal(d.root.attrs[PLOT], at[d.root.attrs.viewBox] ??= d.root.attrs[PLOT], said)
    })
  }
})

test('the ticks beside diverging bars have no sign, in a chart that has no marks too', () => {
  const ab = cats('a', 'b')
  const full = of(...['no', 'yes'].map((name) => ({ type: 'diverging', name, x: ab, y: [80, 60] })))
  const empty = { type: 'bar', name: 'no', x: ab, y: [null, null] }
  const sizes = ticks(alone(full), 'y')
  assert.deepEqual([sizes.length, sizes[0], sizes.at(-1)], [9, '80', '80'])
  const values = sizes.map((t, i) => (i < 4 ? `-${t}` : t))
  for (const [share, charts, want] of [
    ['xy', [full, of()], sizes],
    ['y', [of(), full, of()], sizes],
    ['xy', [full, of({ type: 'rule', y: -40 })], sizes],
    ['xy', [full, of(empty)], values],
    ['xy', [full, of(line('no', ab, [-80, 80])), of()], values],
    ['x', [full, { y: { domain: [-80, 80] }, ...of() }], values],
  ]) {
    const { docs } = settled(share, ...charts)
    assert.deepEqual(ticks(docs.at(-1), 'y'), want)
    // Without bars that part from it the axis line is not the zero line.
    assert.equal(Number(select(docs.at(-1).root, '.hp-baseline')[0].attrs.y1), plotOf(docs.at(-1))[3] + 0.5)
  }
  // In other company a chart takes the ticks of that.
  const { out } = aligned('xy', full, of())
  assert.deepEqual(ticks(settled('xy', of(line('no', ab, [-80, 80])), out[1]).docs[1], 'y'), values)
  const { docs } = settled('xy', { ...full, horizontal: true }, { ...of(), horizontal: true })
  assert.deepEqual(ticks(docs[1], 'x'), ticks(docs[0], 'x'))
  assert.ok(!ticks(docs[1], 'x').some((t) => t.startsWith('-')))
})

test('the only chart on axes, or the only one of its kind, is drawn beside others as it was', () => {
  const x = cats('a', 'b', 'c')
  const y = [1, 2, 3]
  const pie = of({ type: 'pie', x, y })
  const units = of({ type: 'units', name: 'u', x, y: [4000, 2000, 9000], per: 10 }) // which it raises, and says so
  const [said, want] = [settled('y', pie, units).docs[1], alone(units)].map((d) => text(select(d.root, 'desc')[0]))
  assert.match(want, /raised from 10/)
  assert.equal(said, want)
  for (const mark of [
    line('l', xs(0, 1, 2), y),
    { type: 'dot', name: 'z', x: xs(0, 90), y: [0.1, 400], size: [100, 3] },
    { type: 'gauge', name: 'g', value: 3, max: 10 },
    { type: 'treemap', name: 't', x, y },
    { type: 'radar', name: 'r', x, y },
  ]) {
    const { docs } = settled('y', pie, of(mark))
    for (const name of [PLOT, X, Y]) assert.equal(docs[1].root.attrs[name], alone(of(mark)).root.attrs[name], `${mark.type}: ${name}`)
  }
})

test('a grid that waits for its values asks for no room, so the domain of the others may cut through it', () => {
  const grid = { type: 'cells', name: 'g', x0: -5, y0: 5, cellSize: 5, cols: 5, values: [], thresholds: [1] }
  const chart = { width: 240, height: 140, ...of(grid, { type: 'dot', name: 's', x: xs(18, 18), y: [3, 20] }) }
  for (const other of [of(grid), { x: { domain: [0, 32] }, ...of(line('s', xs(1, 2), [1, 2])) }]) {
    const { out, docs } = settled('xy', chart, other)
    same(docs, X, Y)
    // A caller's domain may not.
    assert.throws(() => render({ ...out[0], x: { ...out[0].x, domain: [12, 32] } }), /edge 12 cuts through a column of cells/)
  }
  // Nor may align()'s own once the grid has values.
  const { out: [waiting] } = settled('xy', chart, { x: { domain: [0, 32] }, ...of(line('s', xs(1, 2), [1, 2])) })
  const filled = (x0) => ({ ...waiting, ...of({ ...grid, x0, values: [1, 2, 3, 4, 5] }) })
  render(filled(0))
  assert.throws(() => render(filled(-2)), /edge 0 cuts through a column of cells/)
})

test('a bubble that zero cuts asks for no more room, however often its chart is aligned', () => {
  const chart = { id: 'z', ...of({ type: 'dot', name: 'l', x: xs(0, 90), y: [0.1, 400], size: [100, 3], slot: 1 }) }
  for (const share of ['xy', 'x', 'y']) {
    const pair = align([chart, chart], share)
    assert.deepEqual(pair.map(render), [chart, chart].map(render))
    assert.deepEqual(align(pair, share).map(render), pair.map(render))
  }
})

test('rinks aligned with one another keep equal units and one plot', () => {
  const rink = (unit, n) => ({ equalScale: true, width: 400, height: 400, x: { domain: [0, 100] }, y: { domain: [-42.5, 42.5], unit }, ...of({ type: 'dot', name: 'Shots', x: { floats: Array(n).fill(0) }, y: Array(n).fill(0) }) })
  const { docs } = aligned('xy', rink('', 0), rink(' feet', 3), rink('', 1))
  const [L, T, R, B] = same(docs, PLOT, X, Y)[0].split(' ').map(Number)
  assert.ok(Math.abs((R - L) / 100 - (B - T) / 85) < 0.01, `${L} ${T} ${R} ${B}`)
})

test('the multiples fixture: panels that differ, or are missing, are a problem', () => {
  const input = JSON.parse(fixture('multiples/input.json'))
  assert.ok(input.panels.every(supported))
  const docs = {}
  for (const [name, chart] of chartsFromInput(input)) {
    const { svg, table } = render(chart)
    docs[name] = svg
    docs[`${name}-table`] = table
  }
  assert.deepEqual(fixtureProblems('multiples', docs), [])
  const moved = { ...docs, 'panel-2': docs['panel-2'].replace(/data-hp-y="linear [^"]*"/, 'data-hp-y="linear 0 1"') }
  assert.ok(fixtureProblems('multiples', moved).length)
  const { 'panel-3': _, ...fewer } = docs
  assert.ok(fixtureProblems('multiples', fewer).some((p) => p.startsWith('panel-3')))
})
