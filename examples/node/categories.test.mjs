// categories.test.mjs: x.categories and mergeOrder (categories.mjs) and
// minMargins (margins.mjs), against Go's rules (plot/categories_test.go).
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mergeOrder } from './categories.mjs'
import { render } from './render.mjs'
import { elProblems, parseChart, select, text } from './testing.mjs'

const cats = (...categories) => ({ categories })
const x = cats('Q1', 'Q2', 'Q3')
const [a, b] = [[4, 7, 5], [2, 3, 6]]
const of = (...marks) => ({ id: 'c', title: 'C', marks })
const stats = [1, 2, 3].map((min) => ({ min, q1: min + 1, median: min + 2, q3: min + 3, max: min + 4 }))

// CHARTS are charts of every mark over categories, with Q1, Q2 and Q3 in
// that order.
const CHARTS = {
  line: of({ type: 'line', name: 'a', x, y: a, points: true, endLabels: true }),
  area: { ...of({ type: 'area', name: 'a', x, y: a }, { type: 'area', name: 'b', x, y: b }), stack: true },
  'band area': of({ type: 'area', name: 'a', x, y: a, base: b }),
  bars: of({ type: 'bar', name: 'a', x, y: a }, { type: 'bar', name: 'b', x, y: b }),
  'horizontal bars': { ...of({ type: 'bar', name: 'a', x, y: a }), horizontal: true },
  'horizontal dots': { ...of({ type: 'dot', name: 'a', x, y: a, size: b, labels: ['one', 'two', 'three'] }), horizontal: true },
  dots: of({ type: 'dot', name: 'a', x, y: a, size: b, labels: ['one', 'two', 'three'], classes: ['c1', 'c2', 'c3'] }),
  'box samples': of({ type: 'box', name: 'a', x, samples: [[1, 2], [3, 4], [5, 6]] }),
  'box stats': of({ type: 'box', name: 'a', x, stats }),
  candle: of({ type: 'candle', name: 'a', x, open: a, high: [9, 9, 9], low: [1, 1, 1], close: b }),
  bullet: of({ type: 'bullet', name: 'a', x, y: a, target: b, ranges: [{ to: 5 }, { to: 9 }] }),
  dumbbells: of({ type: 'dumbbell', name: 'a', x, y: a }, { type: 'dumbbell', name: 'b', x, y: b }),
  diverging: of({ type: 'diverging', name: 'a', x, y: a }, { type: 'diverging', name: 'b', x, y: b }),
  heatmap: of({ type: 'heatmap', name: 'a', x, rows: cats('r', 'r', 's'), y: a }),
  units: of({ type: 'units', name: 'a', x, y: a }),
  radar: of({ type: 'radar', name: 'a', x, y: a }),
  waterfall: of({ type: 'waterfall', name: 'a', x, y: a }),
  funnel: of({ type: 'funnel', name: 'a', x, y: [9, 7, 5] }),
}
const listed = (chart, ...categories) => ({ ...chart, x: { categories } })
const parse = (chart) => {
  const f = parseChart(render(chart))
  if (f.tips.mode === 'el') assert.deepEqual(elProblems(f), [])
  return f
}
const rowsOf = (f) => f.tips.rows.map((r) => [r.k, r.ky ?? '', r.t ?? '', JSON.stringify(r.v)])

test('naming the categories a chart has, in its order, changes no byte', () => {
  for (const [name, c] of Object.entries(CHARTS)) assert.deepEqual(render(listed(c, 'Q1', 'Q2', 'Q3')), render(c), name)
  assert.deepEqual(render(listed(CHARTS.bars)), render(CHARTS.bars)) // an empty list is none
})

test('every mark is drawn over the listed categories and no others, in their order', () => {
  for (const [name, c] of Object.entries(CHARTS)) {
    if (name === 'waterfall' || name === 'funnel') continue
    const before = new Map(rowsOf(parse(c)).map(([k, ky, ...says]) => [`${k}/${ky}`, says]))
    const kept = structuredClone(c)
    const f = parse(listed(c, 'Q3', 'Q4', 'Q1')) // no Q2, a new Q4, Q3 before Q1
    assert.deepEqual(c, kept, name)
    const rows = rowsOf(f)
    for (const [k, ky, ...says] of rows) {
      if (k === 'Q4') assert.match(says[1], /–/, name)
      else assert.deepEqual(says, before.get(`${k}/${ky}`), `${name}: ${k}`)
    }
    // In mode x there is a row where there is a value; the heatmap's grid has two.
    const want = ['x', 'xy'].includes(f.tips.mode) ? ['Q3', 'Q1'] : name === 'heatmap' ? ['Q3', 'Q4', 'Q1', 'Q3', 'Q4', 'Q1'] : ['Q3', 'Q4', 'Q1']
    assert.deepEqual(rows.map(([k]) => k), want, name)
    assert.doesNotMatch(text(f.table), /Q2/, name)
  }
})

test('the description names the ends of the list, with data there or without', () => {
  assert.match(parse(listed(CHARTS.bars, 'Q4', 'Q2', 'Q1')).desc, /3 categories from Q4 to Q1/)
  assert.match(parse(listed(CHARTS.line, 'Q0', 'Q1', 'Q2', 'Q3', 'Q4')).desc, /5 categories from Q0 to Q4/)
  assert.match(parse(listed(of({ type: 'line', name: 'a', x: cats(), y: [] }), 'Q1', 'Q2', 'Q3')).desc, /3 categories from Q1 to Q3/)
})

test('a value whose category is not listed does not count, and annotations follow the list', () => {
  const c = of({ type: 'bar', name: 'a', x: cats('Q1', 'Q2', 'Q3', 'Q4'), y: [1, 2, 900, 3] }, { type: 'rulex', x: cats('Q3') }, { type: 'rulex', x: cats('Q4') })
  const f = parse(listed(c, 'Q4', 'Q1', 'Q2'))
  assert.equal(f.root.attrs['data-hp-y'], 'linear 0 3')
  assert.equal(select(f.root, '.hp-rule-x').length, 1)
  // A chart that waits for its first point draws its axis.
  const empty = parse(listed(of({ type: 'line', name: 'a', x: cats(), y: [] }), 'Q1', 'Q2', 'Q3', 'Q4'))
  assert.equal(empty.root.attrs['data-hp-x'], 'band')
  assert.deepEqual(select(empty.root, '.hp-axis-x text.hp-tick').map(text), ['Q1', 'Q2', 'Q3', 'Q4'])
})

test('lists that a chart cannot have', () => {
  const line = of({ type: 'line', name: 'l', x: { floats: [1, 2] }, y: [1, 2] })
  for (const [name, c, list, want] of [
    ...['bars', 'units', 'funnel', 'heatmap', 'radar'].map((k) => [`twice, ${k}`, CHARTS[k], ['Q1', 'Q1'], 'x.categories lists "Q1" more than once']),
    ['twice as the client sees them', CHARTS.bars, ['\ud800', '\udfff'], 'x.categories lists "\ufffd" more than once'],
    ['numbers', line, ['a'], 'x.categories needs categories x values, but mark 0 (line) has floats'],
    ['no times yet', of({ type: 'line', x: { times: [] }, y: [] }), ['a'], 'x.categories needs categories x values, but mark 0 (line) has times'],
    ['a waterfall without a step', CHARTS.waterfall, ['Q1', 'Q3'], 'mark 0 (waterfall): x.categories leaves out "Q2"; list every step, since each follows from the one before'],
    ['a waterfall in another order', CHARTS.waterfall, ['Q1', 'Q3', 'Q2'], 'mark 0 (waterfall): x.categories lists "Q3" before "Q2"; keep the order of the steps, since each follows from the one before'],
    ['a funnel without a stage', CHARTS.funnel, ['Q1', 'Q3'], /leaves out "Q2"; list every step/],
    ['no name for a column', CHARTS.heatmap, ['Q1', ''], /empty name/],
    ['too few spokes', CHARTS.radar, ['Q1', 'Q2'], /2 spokes/],
  ]) {
    const check = (err) => (typeof want === 'string' ? assert.equal(err.message, `render: ${want}`, name) : assert.match(err.message, want, name), err instanceof RangeError)
    assert.throws(() => render(listed(c, ...list)), check, name)
  }
  assert.throws(() => render({ ...of(), x: { log: true, categories: ['a'] } }), { message: 'render: x.categories cannot be combined with x.log' })
  for (const [c, ...list] of [
    [CHARTS.waterfall, 'Q1', 'Q2', 'Q3', 'Q4'], [CHARTS.funnel, 'Q1', 'Q0', 'Q2', 'Q3'], [CHARTS.bars, 'none'], [of(), 'a', 'b'], [{ ...of(), horizontal: true }, 'a', 'b'],
    [of({ type: 'heatmap', x: cats(), rows: cats(), y: [] }), 'a', 'b'], [of({ type: 'units', x: cats(), y: [] }), 'a', 'b'], [of({ type: 'funnel', x: cats(), y: [] }), 'a', 'b'],
    [of({ type: 'pie', x, y: [1, 2, 3] }), 'a', 'a'], // which has slices, and no axis
  ]) parse(listed(c, ...list))
})

test('mergeOrder keeps the order of every list', () => {
  for (const [lists, want] of [
    ['', ''], ['abc', 'abc'], ['abc abc', 'abc'], ['ac abc', 'abc'], ['bc ab', 'abc'], ['ab bc', 'abc'], ['ab cd', 'abcd'], [' ab', 'ab'], ['abc xyb', 'axybc'], ['abd cd', 'abcd'],
    ['ab ba', 'ab'], // the first list's order stands
    ['abc cxa', 'abcx'], // x after c, as in its list
    ['d abcd ef', 'abcdef'],
    ['c bc ac abc', 'abc'], // the last list tells a from b
    ['ad de abcf af abef', 'abcdef'],
    ['c bc ac abc ba', 'abc'], // too late to tell otherwise
    ['cab bc ad da', 'cadb'],
  ]) assert.equal(mergeOrder(lists.split(' ').map((l) => [...l])).join(''), want, lists)

  // Lists that leave out some of one order keep it, all of them.
  let seed = 7
  const rnd = (n) => (seed = (seed * 48271) % 2147483647) % n
  for (let k = 0; k < 500; k++) {
    const lists = Array.from({ length: 2 + rnd(5) }, () => Array.from({ length: 70 }, (_, i) => String(i)).filter(() => rnd(9) === 0)) // more than a word of bits
    const at = new Map(mergeOrder(lists).map((c, i) => [c, i]))
    for (const l of lists) assert.ok(l.every((c, i) => i === 0 || at.get(l[i - 1]) < at.get(c)), JSON.stringify(lists))
  }
})

const box = ({ root }) => {
  const [L, T, R, B] = root.attrs['data-hp-plot'].split(' ').map(Number)
  const [width, height] = [root.attrs.width, root.attrs.height].map(Number)
  return { L, T, R, B, width, height, margins: [T, width - R, height - B, L] }
}
const margins = (top, right, bottom, left) => ({ top, right, bottom, left })

test('the plot of every kind of chart keeps the margins asked for', () => {
  const four = { x: cats('a', 'b', 'c', 'd'), y: [1, 2, 3, 4] }
  const charts = {
    ...CHARTS,
    pie: of({ type: 'pie', ...four }),
    ring: of({ type: 'pie', hole: 0.6, ...four }),
    gauge: of({ type: 'gauge', value: 3, max: 10 }),
    treemap: of({ type: 'treemap', ...four }),
    time: { ...of({ type: 'line', name: 'a', x: { times: [0, 60000, 120000] }, y: [1, 2, 3] }), y: { unit: ' ms' } },
    'log values': { ...of({ type: 'line', name: 'a', x: { floats: [1, 2, 3] }, y: [1, 20, 300] }), y: { log: true } },
    equal: { ...of(), equalScale: true, x: { domain: [0, 10] }, y: { domain: [0, 10] } },
  }
  for (const [name, c] of Object.entries(charts)) {
    for (const height of [undefined, 320]) {
      const plain = { ...c, height }
      const was = box(parse(plain))
      assert.deepEqual(render({ ...plain, minMargins: {} }), render(plain), name) // none change no byte
      assert.deepEqual(render({ ...plain, minMargins: margins(0, 0, 0, 0) }), render(plain), name)
      for (const m of [margins(40, 90, 70, 80), { left: 200 }, { top: 100 }, { right: 150 }, { bottom: 120 }, margins(500, 500, 500, 500), margins(16383, 0, 0, 16383)]) {
        const said = `${name}, height ${height}, ${JSON.stringify(m)}`
        const at = box(parse({ ...plain, minMargins: m }))
        assert.ok(at.L >= 0 && at.T >= 0 && at.R <= at.width && at.B <= at.height && at.R - at.L > 0.98 && at.B - at.T > 0.98, `${said}: ${JSON.stringify(at)}`)
        const { top = 0, right = 0, bottom = 0, left = 0 } = m
        const grows = at.height !== was.height // as high as its rows, which margins add to
        if (left + right > at.width - 20 || (!grows && top + bottom > at.height - 20)) continue // no room for them
        if (height) assert.equal(at.height, height, said)
        for (const [i, least] of [top, right, bottom, left].entries()) assert.ok(at.margins[i] >= least - 0.011, `${said}: ${at.margins}`)
      }
    }
  }
})

test('the labels beside the plot move with it', () => {
  const labels = (f, axis) => select(f.root, `.hp-axis-${axis} text.hp-tick`).map((el) => [Number(el.attrs.x), Number(el.attrs.y)])
  for (const horizontal of [false, true]) {
    const c = { ...CHARTS.bars, horizontal, height: 300 }
    const [was, plain] = [parse(c), box(parse(c))]
    const f = parse({ ...c, minMargins: { top: plain.T + 30, bottom: plain.height - plain.B + 20 } })
    const at = box(f)
    assert.deepEqual([at.T, at.B], [plain.T + 30, plain.B - 20])
    const under = 'x' // the values of a horizontal chart have the x axis's place under the plot
    const moved = horizontal ? select(f.root, 'text.hp-tick').filter((el) => el.attrs['text-anchor'] === 'middle').map((el) => Number(el.attrs.y)) : labels(f, under).map(([, y]) => y)
    const before = horizontal ? select(was.root, 'text.hp-tick').filter((el) => el.attrs['text-anchor'] === 'middle').map((el) => Number(el.attrs.y)) : labels(was, under).map(([, y]) => y)
    assert.equal(moved[0], before[0] - 20)
  }
})

test('margins that are none', () => {
  for (const [side, v] of [['top', -1], ['right', NaN], ['bottom', Infinity], ['left', 16384], ['left', '10']]) {
    assert.throws(() => render({ ...of(), minMargins: { [side]: v } }), { name: 'RangeError', message: `render: minMargins.${side} ${v} is not a number from 0 to 16383` })
  }
})
