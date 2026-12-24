// log.test.mjs: log axes (spec §4.2) and the values they leave out.
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { log10, logDomain, logMap, logTicks, niceLog, spacedTicks } from './log.mjs'
import { render } from './render.mjs'
import { parseChart, select, text } from './testing.mjs'

const chart = (marks, axes = {}) => ({ id: 'l', title: 'L', width: 400, height: 240, y: { log: true }, ...axes, marks })
const line = (y, x = y.map((_, i) => i + 1)) => ({ type: 'line', name: 'a', x: { floats: x }, y })
const draw = (...a) => parseChart(render(chart(...a)))
const attr = (f, name) => f.root.attrs[`data-hp-${name}`]
const ticks = (f, axis) => select(f.root, `g.hp-axis-${axis} > text.hp-tick`).map(text)

test('log10 is exact at powers of ten; logMap is spec §4.2\'s form', () => {
  for (let e = -307; e <= 308; e++) assert.equal(log10(Number(`1e${e}`)), e)
  assert.ok(Math.abs(log10(5e-324) + 323.306) < 0.001)
  const map = logMap(1, 1000, 100, 400)
  assert.deepEqual([1, 10, 100, 1000].map(map), [100, 200, 300, 400])
  assert.equal(map(0), -Infinity) // only a range's start: off the plot
  assert.equal(map(-5), -Infinity)
})

test('niceLog and logTicks: 1, 2 and 5 times powers of ten, or the powers', () => {
  assert.deepEqual(niceLog(120, 480), [100, 500])
  assert.deepEqual(niceLog(100, 500), [100, 500])
  assert.deepEqual(niceLog(0.003, 0.0999), [0.002, 0.1])
  assert.deepEqual(niceLog(1, 9e299), [1, 1e300])
  assert.deepEqual(logTicks(1, 100, 5), [1, 2, 5, 10, 20, 50, 100])
  assert.deepEqual(logTicks(1, 1000, 4), [1, 10, 100, 1000])
  assert.deepEqual(logTicks(20, 500, 2), [20, 100, 500]) // one power of ten: the multiples, thinned
  assert.deepEqual(logTicks(1e-3, 1e9, 4), [1e-2, 1, 1e2, 1e4, 1e6, 1e8]) // exponents that are multiples of k
  assert.deepEqual(logDomain(Infinity, -Infinity), [1, 10])
  const [lo, hi] = logDomain(100, 100)
  assert.ok(Math.abs(hi / lo - 10) < 1e-9)
  assert.deepEqual(spacedTicks((n) => logTicks(1, 1000, n), 9, (a, b) => b / a >= 10), [1, 10, 100, 1000])
})

test('a log y axis: attributes, compact tick labels, values with four digits', () => {
  const f = draw([line([0.0123, 45000, 7])])
  assert.equal(attr(f, 'y'), 'log 0.01 50000')
  assert.ok(ticks(f, 'y').includes('10K') && ticks(f, 'y').includes('0.01'), ticks(f, 'y'))
  assert.deepEqual(f.tips.rows.map((r) => r.v[0][2]), ['0.0123', '45000', '7'])
  // Every point is where the domain in the markup puts it.
  const [, y0, y1] = attr(f, 'y').split(' ').map(Number)
  const [, T, , B] = attr(f, 'plot').split(' ').map(Number)
  const at = select(f.root, 'path.hp-line')[0].attrs.d.match(/,[\d.]+/g).map((s) => Number(s.slice(1)))
  ;[0.0123, 45000, 7].forEach((v, i) => assert.ok(Math.abs(at[i] - (B - (Math.log10(v / y0) / Math.log10(y1 / y0)) * (B - T))) < 0.01))
})

test('a small value on a log axis keeps its digits: it never reads as 0', () => {
  assert.deepEqual(draw([line([1e-9, 2.5e-7, 0.0001, 0.02])]).tips.rows.map((r) => r.v[0][2]), ['1×10⁻⁹', '2.5×10⁻⁷', '0.0001', '0.02'])
  const c = draw([{ type: 'candle', name: 'c', x: { floats: [1] }, open: [2e-9], high: [4e-9], low: [1e-9], close: [1.5e-9] }])
  assert.equal(c.tips.rows[0].v[0][2], 'Open 2×10⁻⁹; High 4×10⁻⁹; Low 1×10⁻⁹; Close 1.5×10⁻⁹; Change −5×10⁻¹⁰')
})

test('ticks never crowd, however short or narrow the plot', () => {
  for (const [width, height] of [[80, 60], [120, 90], [400, 240], [900, 600]]) {
    for (const top of [30, 700, 1e5, 1e12]) {
      const f = draw([{ type: 'dot', name: 'a', x: { floats: [1, top] }, y: [2, top] }], { x: { log: true }, width, height })
      const [xs, ys] = ['x', 'y'].map((a) => select(f.root, `g.hp-axis-${a} > text.hp-tick`))
      assert.ok(ys.every((t, i) => i === 0 || Number(ys[i - 1].attrs.y) - Number(t.attrs.y) >= 11.99), `${height} ${top}`)
      assert.ok(xs.every((t, i) => i === 0 || t.attrs.x - xs[i - 1].attrs.x > 6.6 * (text(t).length + text(xs[i - 1]).length) / 2), `${width} ${top}`)
    }
  }
})

test('values at or below zero are missing, counted, and never written to', () => {
  const m = { ...line([0, -3, 10, null, 500]), base: undefined }
  const before = structuredClone(m)
  const f = draw([m, line([1, 2, 3, 4, 5])])
  assert.deepEqual(m, before)
  assert.equal(f.tips.rows[0].v[0][2], '–')
  assert.match(f.desc, /Y axis 1 to 500, log scale\. 2 values at or below zero are not shown\.$/)
  const x = draw([{ type: 'dot', name: 'a', x: { floats: [0, 1, 100] }, y: [5, 6, null] }], { x: { log: true }, y: {} })
  assert.equal(x.tips.rows.length, 1)
  assert.match(x.desc, /X axis 1 to 100, log scale\./)
  assert.match(x.desc, / 1 value at or below zero is not shown\.$/)
  assert.match(draw([line([-1, 0])]).desc, /Y axis 1 to 10, log scale\. 2 values/)
})

test('boxes and candles: samples and summaries that reach zero are left out', () => {
  const cats = { categories: ['p', 'q'] }
  const s = draw([{ type: 'box', name: 'b', x: cats, samples: [[0, 1, 2, 3], [-1, -2]] }])
  assert.match(s.desc, / 3 samples at or below zero are left out\./)
  assert.match(s.tips.rows[0].v[0][2], /^Low 1; .*n 3$/)
  assert.equal(s.tips.rows[1].v[0][2], '–')
  const st = draw([{ type: 'box', name: 'b', x: cats, stats: [[0, 1, 2, 3, 4], [5, 4, 3, 2, 1]] }])
  assert.match(st.desc, / 1 summary with a value at or below zero is not shown\..* 1 summary is out of order/)
  const c = draw([{ type: 'candle', name: 'c', x: { floats: [1, 2] }, open: [2, 2], high: [4, 4], low: [0, 1], close: [3, 3] }])
  assert.equal(select(c.root, 'path.hp-candle').length, 1)
  assert.match(c.desc, / 1 candle with a price at or below zero is not shown\./)
})

test('annotations: a range from zero starts at the plot\'s edge; rules at zero are not drawn', () => {
  const f = draw([
    line([1, 100], [1, 100]),
    { type: 'spanx', from: { floats: [0, -5] }, to: { floats: [10, 0] } },
    { type: 'spany', from: 0, to: 10 },
    { type: 'rulex', x: { floats: [0, 10] } },
    { type: 'rule', y: 0 },
  ], { x: { log: true } })
  assert.equal(attr(f, 'x'), 'log 1 100') // a start at zero does not join the domain
  assert.equal(select(f.root, 'path.hp-span').length, 2)
  assert.equal(select(f.root, 'line.hp-rule').length, 1)
  assert.match(select(f.root, 'path.hp-span')[0].attrs.d, /^M-1000000,/) // left of everything: the clip cuts it
})

test('bubbles widen a log axis in decades', () => {
  const f = draw([{ type: 'dot', name: 'a', x: { floats: [1, 1000] }, y: [1, 1000], size: [9, 9] }], { x: { log: true } })
  const [, x0, x1] = attr(f, 'x').split(' ').map(Number)
  assert.ok(x0 < 1 && x0 > 0.1 && x1 > 1000 && x1 < 10000, attr(f, 'x'))
  const [L, , R] = attr(f, 'plot').split(' ').map(Number)
  for (const c of select(f.root, 'circle.hp-bubble')) assert.ok(c.attrs.cx - c.attrs.r > L - 2 && Number(c.attrs.cx) + Number(c.attrs.r) < R + 2)
})

test('structure errors, as in Go', () => {
  const bad = (marks, axes) => () => render(chart(marks, axes))
  const cats = { categories: ['a'] }
  for (const m of [{ type: 'bar', x: cats, y: [1] }, { type: 'area', x: { floats: [1] }, y: [1] }, { type: 'waterfall', x: cats, y: [1] }, { type: 'bins', edges: { floats: [1, 2] }, y: [1] }]) {
    assert.throws(bad([m]), /needs a linear y axis; a log axis has no zero/, m.type)
  }
  const x = { x: { log: true }, y: {} }
  assert.throws(bad([line([1])], { y: { log: true, zero: true } }), /log and zero/)
  assert.throws(bad([line([1])], { y: { log: true, domain: [0, 10] } }), /positive domain/)
  assert.throws(bad([line([1])], { y: { log: true, domain: [5, 5.000001] } }), /too narrow/)
  assert.throws(bad([{ type: 'line', x: { times: [] }, y: [] }], x), /log needs floats x values; mark 0 \(line\) has times/)
  assert.throws(bad([{ type: 'bins', edges: { floats: [1, 2] }, y: [1] }], x), /needs a linear x axis/)
  assert.throws(bad([{ type: 'shape', figures: [] }], x), /a shape needs linear axes/)
  assert.throws(bad([line([1])], { x: { domain: [0, 1] }, y: { log: true, domain: [1, 10] }, equalScale: true }), /equalScale needs linear axes/)
})
