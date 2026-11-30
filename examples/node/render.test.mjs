// render.test.mjs: the renderer against the conformance fixtures
// (spec/conformance), and the properties the wire spec asks of every
// frame. Run with `node --test` in examples/node.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { chartFromInput, supported } from './render-fixtures.mjs'
import { chooseMode, render, stack, waterfallEdges } from './render.mjs'
import { elements, fixture, fixtureProblems, parseXml, select, text } from './testing.mjs'

const NUMBER = /^-?(0|[1-9][0-9]*)(\.[0-9]*[1-9])?(e[+-][1-9][0-9]*)?$/

// Every fixture of spec 1: the seven this example must pass, and slide.
for (const name of ['line-time', 'empty', 'bars-band', 'escaping', 'collisions', 'scatter-xy', 'slide', 'waterfall-band']) {
  test(`fixture ${name}: every server assertion passes, should included`, () => {
    const input = JSON.parse(fixture(`${name}/input.json`))
    const docs = {}
    for (const [frame, c] of input.frames ? Object.entries(input.frames) : [['chart', input.chart]]) {
      assert.ok(supported(c))
      const { svg, table } = render(chartFromInput(c))
      docs[frame] = svg
      if (input.table) docs.table = table
    }
    assert.deepEqual(fixtureProblems(name, docs), [])
  })
}

test('the checks catch a broken chart', () => {
  // A check that cannot fail proves nothing: break a good chart three ways.
  const input = JSON.parse(fixture('line-time/input.json'))
  const { svg, table } = render(chartFromInput(input.chart))
  assert.deepEqual(fixtureProblems('line-time', { chart: svg, table }), [])
  for (const bad of [
    svg.replace('data-hp="1"', 'data-hp="1" style="color:red"'),
    svg.replace(/data-hp-y="linear (\d+)/, 'data-hp-y="linear $1.0'),
    svg.replace('</title>', '</titl>'),
  ]) {
    assert.notDeepEqual(fixtureProblems('line-time', { chart: bad, table }), [], bad.slice(0, 80))
  }
})

test('the escaping fixture: names reach every channel as text', () => {
  const input = JSON.parse(fixture('escaping/input.json'))
  const { svg } = render(chartFromInput(input.chart))
  const ref = fixture('escaping/chart.svg')
  // The attribute bytes equal the reference server's (spec §3.6).
  const attr = (s) => /data-hp-series="[^"]*"/.exec(s)[0]
  assert.equal(attr(svg), attr(ref))
  assert.ok(!svg.includes('\r'))
  const tips = text(select(parseXml(svg), 'metadata.hp-tips')[0])
  assert.equal(JSON.parse(tips).rows[1].k, input.chart.marks[0].x.categories[1]) // keys round-trip exactly
})

const live = {
  id: 'latency',
  title: 'Latency',
  width: 640,
  height: 260,
  animate: true,
  x: { timeDomain: [Date.UTC(2026, 2, 3, 14, 0, 0), Date.UTC(2026, 2, 3, 14, 5, 0)] },
  y: { unit: ' ms', zero: true },
  marks: ['p50', 'p95'].map((name, s) => ({
    type: 'line',
    name,
    // 14:00 minus 5 s is overscan: drawn, but outside the domain.
    x: { times: Array.from({ length: 62 }, (_, k) => Date.UTC(2026, 2, 3, 13, 59, 55) + k * 5000) },
    y: Array.from({ length: 62 }, (_, k) => (k === 10 && s === 0 ? null : 100 + s * 50 + (k % 7))),
  })),
}

test('a live frame: geometry, overscan, rows and ids', () => {
  const { svg, table } = render(live)
  const root = parseXml(svg)
  const [, , , , plot] = /data-hp-plot="(\S+) (\S+) (\S+) (\S+)"/.exec(svg) ?? []
  assert.ok(plot)
  for (const n of /data-hp-plot="([^"]+)"/.exec(svg)[1].split(' ')) assert.match(n, NUMBER)
  assert.equal(root.attrs['data-hp-x'], `time ${live.x.timeDomain[0]} ${live.x.timeDomain[1]}`) // exact, not rounded
  const tips = JSON.parse(text(select(root, 'metadata.hp-tips')[0]))
  assert.equal(tips.mode, 'x')
  assert.equal(tips.rows.length, 61) // 14:00:00 to 14:05:00; the overscan point has no row
  assert.equal(tips.rows[0].k, '2026-03-03T14:00:00Z')
  assert.deepEqual(tips.rows[9].v.map((e) => e[2]), ['–', '153 ms']) // row 9 is 14:00:45
  assert.ok(tips.xs.every((x, j) => j === 0 || x >= tips.xs[j - 1]), 'xs non-decreasing')
  const t = parseXml(table)
  assert.equal(select(t, 'tbody > tr').length, 61)
  assert.equal(select(t, 'td > span.hp-sr').length, 1)
  const ids = elements(root).map((el) => el.attrs.id).filter(Boolean)
  assert.equal(new Set(ids).size, ids.length)
})

test('same input, same bytes; a moved window keeps the ids and the plot', () => {
  assert.equal(render(live).svg, render(structuredClone(live)).svg)
  const later = { ...live, x: { timeDomain: live.x.timeDomain.map((t) => t + 5000) } }
  const a = parseXml(render(live).svg)
  const b = parseXml(render(later).svg)
  assert.deepEqual(select(a, 'g.hp-series').map((g) => g.attrs.id), select(b, 'g.hp-series').map((g) => g.attrs.id))
  assert.equal(a.attrs['data-hp-plot'], b.attrs['data-hp-plot'])
})

test('lone surrogates never break a frame', () => {
  const name = 'p' + String.fromCharCode(0xd800) + '50'
  const { svg, table } = render({ ...live, marks: [{ ...live.marks[0], name }] })
  parseXml(svg)
  parseXml(table)
  assert.ok(Buffer.from(svg).toString() === svg, 'valid UTF-8')
})

test('bars: ids, native titles and mode band', () => {
  const chart = {
    id: 'requests', title: 'Requests', width: 400, height: 200,
    marks: ['a', 'b'].map((name, s) => ({ type: 'bar', name, x: { categories: ['14:01', '14:02'] }, y: [10 + s, s ? null : 3] })),
  }
  const root = parseXml(render(chart).svg)
  assert.equal(root.attrs['data-hp-x'], 'band')
  assert.equal(select(root, 'path.hp-bar').length, 3)
  assert.equal(select(root, 'path.hp-bar > title').length, 3)
  assert.equal(select(root, 'rect.hp-band-hl[visibility="hidden"]').length, 1)
  assert.equal(JSON.parse(text(select(root, 'metadata.hp-tips')[0])).mode, 'band')
})

test('the narrowest chart (hp-w=50) still has a plot rectangle', () => {
  // Spec §4.6 clamps hp-w to 50 px; §4.2 wants left < right, and every
  // hover x inside the plot, at any width.
  const bars = {
    id: 'requests', title: 'Requests', width: 50, height: 200,
    marks: ['a', 'b'].map((name, s) => ({ type: 'bar', name, x: { categories: ['14:01', '14:02'] }, y: [1000 + s, 2500] })),
  }
  for (const chart of [bars, { ...live, width: 50 }]) {
    const root = parseXml(render(chart).svg)
    const [L, , R] = root.attrs['data-hp-plot'].split(' ').map(Number)
    assert.ok(L < R, `plot ${root.attrs['data-hp-plot']}`)
    for (const x of JSON.parse(text(select(root, 'metadata.hp-tips')[0])).xs) {
      if (chart === bars) assert.ok(x >= L && x <= R, `x ${x} outside ${L}..${R}`)
    }
  }
})

test('reference files parse with this test parser', () => {
  // The parser itself is checked against bytes the Go reference wrote.
  for (const f of ['line-time/chart.svg', 'line-time/table.html', 'bars-band/chart.svg', 'escaping/chart.svg', 'slide/frame-b.svg']) {
    parseXml(readFileSync(new URL(`../../spec/conformance/${f}`, import.meta.url), 'utf8'))
  }
  assert.throws(() => parseXml('<svg><g></svg>'))
  assert.throws(() => parseXml('<svg a="1" a="2"/>'))
  assert.throws(() => parseXml('<svg>a & b</svg>'))
  assert.throws(() => parseXml('<svg>' + String.fromCharCode(1) + '</svg>'))
})

// ---- The pipeline's stages: drawers, the mode chooser and stacking ----------

// frame renders chart and parses what the client and a reader see.
function frame(chart) {
  const { svg, table } = render(chart)
  const root = parseXml(svg)
  const [L, T, R, B] = root.attrs['data-hp-plot'].split(' ').map(Number)
  const [, y0, y1] = root.attrs['data-hp-y'].split(' ').map(Number)
  return {
    svg, root, table: parseXml(table), plot: { L, T, R, B },
    tips: JSON.parse(text(select(root, 'metadata.hp-tips')[0])),
    yOf: (v) => B - ((v - y0) / (y1 - y0)) * (B - T),
    y0, y1,
  }
}

// specProblems checks a frame against the rules of the wire spec that hold
// for every chart (a small part of what spec/hpcheck checks): unique ids,
// a mode's own elements, one table row per metadata row with unique ids,
// every hover position inside the plot, and linear row keys that map
// through data-hp-x to where their row is drawn (spec §3.3, §3.5, §3.8, §4.1, §4.2).
function specProblems(f) {
  const out = []
  const { root, tips, table, plot } = f
  const ids = elements(root).map((el) => el.attrs.id).filter(Boolean)
  if (new Set(ids).size !== ids.length) out.push('ids repeat')
  if (elements(root).some((el) => 'style' in el.attrs || 'transform' in el.attrs)) out.push('style or transform')
  const crosshairs = select(root, 'g.hp-hover > line.hp-crosshair').length
  const bands = select(root, 'rect.hp-band-hl').length
  if (crosshairs !== (tips.mode === 'x' ? 1 : 0)) out.push(`${crosshairs} crosshairs in mode ${tips.mode}`)
  if (bands !== (tips.mode === 'band' ? 1 : 0)) out.push(`${bands} band highlights in mode ${tips.mode}`)
  const rows = select(table, 'tbody > tr')
  if (rows.length !== tips.rows.length) out.push(`${rows.length} table rows for ${tips.rows.length} metadata rows`)
  const rowIds = rows.map((tr) => tr.attrs.id)
  if (new Set(rowIds).size !== rowIds.length || rowIds.some((r) => !r.startsWith(`${root.attrs.id}-r-`))) out.push('table row ids')
  const xs = tips.mode === 'xy' ? tips.pts.map((p) => p[0]) : tips.xs
  if (xs.length !== tips.rows.length) out.push('positions and rows differ in number')
  if (tips.mode !== 'xy' && xs.some((x, j) => j && x < xs[j - 1])) out.push('xs decrease')
  if (xs.some((x) => x < plot.L - 0.01 || x > plot.R + 0.01)) out.push('a position outside the plot')
  const [kind, d0, d1] = (root.attrs['data-hp-x'] ?? '').split(' ')
  if (kind === 'linear') {
    tips.rows.forEach((r, j) => {
      assert.match(r.k, NUMBER)
      const px = plot.L + ((Number(r.k) - Number(d0)) / (Number(d1) - Number(d0))) * (plot.R - plot.L)
      if (Math.abs(px - xs[j]) > 0.01) out.push(`row ${j} key ${r.k} maps to ${px}, drawn at ${xs[j]}`)
    })
  }
  return out
}

const fnv = (s) => {
  let h = 0x811c9dc5
  for (const c of new TextEncoder().encode(s)) h = Math.imul(h ^ c, 0x01000193) >>> 0
  return h.toString(16).padStart(8, '0')
}

test('chooseMode: band with any bar, x with any line or area or nothing, else xy', () => {
  const s = (...types) => types.map((type) => ({ type }))
  assert.equal(chooseMode(s()), 'x')
  assert.equal(chooseMode(s('bar')), 'band')
  assert.equal(chooseMode(s('line', 'bar', 'dot')), 'band')
  assert.equal(chooseMode(s('line')), 'x')
  assert.equal(chooseMode(s('area')), 'x')
  assert.equal(chooseMode(s('dot', 'line')), 'x')
  assert.equal(chooseMode(s('dot', 'area')), 'x')
  assert.equal(chooseMode(s('dot', 'dot')), 'xy')
  // A rule is not a series: a chart of only rules is mode x.
  const f = frame({ id: 'r', title: 'Rules', width: 300, height: 160, marks: [{ type: 'rule', y: 5 }] })
  assert.equal(f.tips.mode, 'x')
  assert.equal(select(f.root, 'g.hp-series').length, 0)
})

test('dot drawer: points on linear x, mode xy, per-series row ids', () => {
  const chart = {
    id: 'sc', title: 'Scatter', width: 320, height: 180,
    x: { domain: [0, 10] },
    marks: [
      // null, NaN and the infinities are missing values, not errors; 12 is
      // outside the x domain, so it is drawn (clipped) but not hovered.
      { type: 'dot', name: 'a', x: { floats: [1, 1, 4, 5, null, 12, 6] }, y: [2, 2.2, null, NaN, 4, 5, Infinity], labels: ['p<1>', 'p2', '', '', '', '', ''] },
      { type: 'dot', name: 'b', x: { floats: [-0, 9] }, y: [1, 8] },
    ],
  }
  const f = frame(chart)
  assert.deepEqual(specProblems(f), [])
  assert.equal(f.root.attrs['data-hp-x'], 'linear 0 10')
  assert.equal(f.tips.mode, 'xy')
  assert.deepEqual(f.tips.rows.map((r) => r.k), ['1', '1', '0', '9'])
  assert.deepEqual(f.tips.rows.map((r) => r.v[0][1]), ['a', 'a', 'b', 'b'])
  assert.equal(f.tips.rows[0].t, 'p<1> · 1')
  assert.equal(select(f.root, 'g.hp-series > circle.hp-dot').length, 5) // the one outside the domain is drawn
  assert.equal(select(f.root, 'circle.hp-dot > title').length, 5)
  // The point table: one row per hovered point; a repeated x within a
  // series takes the next key of that series' key set (spec §4.1).
  assert.deepEqual(select(f.table, 'tbody > tr').map((tr) => tr.attrs.id), [
    `sc-r-${fnv('a')}-${fnv('1')}`, `sc-r-${fnv('a')}-${fnv('1#1')}`, `sc-r-${fnv('b')}-${fnv('0')}`, `sc-r-${fnv('b')}-${fnv('9')}`,
  ])
  // Two labels at one spot: the second one moves to the left of its dot.
  const labels = select(f.root, 'g.hp-labels > text.hp-dot-label')
  assert.deepEqual(labels.map((l) => [text(l), l.attrs['text-anchor']]), [['p<1>', 'start'], ['p2', 'end']])
  assert.ok(f.svg.includes('p&lt;1&gt;') && !f.svg.includes('p<1>'))
})

test('line drawer on linear x: mode x, number keys, one column per x', () => {
  const f = frame({
    id: 'lin', title: 'Linear', width: 320, height: 180,
    marks: [
      { type: 'line', name: 'a', x: { floats: [0, 0.5, 2, 2] }, y: [1, 2, 3, 4] },
      { type: 'line', name: 'b', x: { floats: [0.5, 3] }, y: [5, 6] },
    ],
  })
  assert.deepEqual(specProblems(f), [])
  assert.equal(f.tips.mode, 'x')
  assert.match(f.root.attrs['data-hp-x'], /^linear /)
  assert.deepEqual(f.tips.rows.map((r) => r.k), ['0', '0.5', '2', '3'])
  assert.deepEqual(f.tips.rows.map((r) => r.v.map((e) => e[2])), [['1', '–'], ['2', '5'], ['3, 4', '–'], ['–', '6']])
  assert.equal(select(f.root, 'path.hp-line').length, 2)
  // A point alone between gaps is still drawn, as a zero-length segment.
  const lone = frame({ id: 'l', title: 'L', width: 320, height: 180, marks: [{ type: 'line', name: 'a', x: { floats: [1, 2, 3] }, y: [null, 2, null] }] })
  assert.match(select(lone.root, 'path.hp-line')[0].attrs.d, /^M([\d.]+),([\d.]+)L\1,\2$/)
})

test('area drawer: a closed fill to zero or to a base, a line on top, an end dot', () => {
  const f = frame({
    id: 'ar', title: 'Area', width: 320, height: 180,
    marks: [{ type: 'area', name: 'cpu', x: { floats: [1, 2, 3, 4, 5, 6] }, y: [2, 4, null, 3, 5, 6] }],
  })
  assert.deepEqual(specProblems(f), [])
  assert.equal(f.tips.mode, 'x')
  assert.equal(f.y0, 0) // areas include zero
  const area = select(f.root, 'g.hp-series > path.hp-area')
  assert.equal(area.length, 1)
  assert.equal(area[0].attrs.d.split('Z').length - 1, 2) // two runs, around the gap
  assert.equal(area[0].attrs['fill-opacity'], '0.1')
  assert.equal(select(f.root, 'g.hp-series > path.hp-line').length, 1)
  assert.equal(select(f.root, 'g.hp-labels > circle.hp-end').length, 1)
  assert.deepEqual(f.tips.rows.map((r) => r.v[0][2]), ['2', '4', '3', '5', '6'])
  // With a base, the fill's lower edge follows it.
  const b = frame({
    id: 'band', title: 'Range', width: 320, height: 180,
    marks: [{ type: 'area', name: 'range', x: { floats: [1, 2] }, y: [8, 9], base: [4, 5] }],
  })
  const ys = select(b.root, 'path.hp-area')[0].attrs.d.match(/,[-\d.]+/g).map((s) => Number(s.slice(1)))
  assert.deepEqual(ys, [8, 9, 5, 4].map((v) => Math.round(b.yOf(v) * 100) / 100))
})

test('rule drawer: reference lines that are not series', () => {
  const marks = [
    { type: 'rule', y: 100, label: 'SLO <100>' },
    { type: 'line', x: { floats: [1, 2] }, y: [20, 50] }, // unnamed: keyed "#0", its index among data marks
    { type: 'rule', y: 10 },
  ]
  const f = frame({ id: 'ru', title: 'Rules', width: 320, height: 180, marks })
  assert.deepEqual(specProblems(f), [])
  assert.ok(f.y1 >= 100, 'a rule widens the automatic y domain')
  assert.equal(select(f.root, 'g.hp-rules > line.hp-rule').length, 2)
  assert.equal(text(select(f.root, 'g.hp-rules > text.hp-rule-label')[0]), 'SLO <100>')
  assert.equal(select(f.root, 'g.hp-series').length, 1)
  assert.equal(select(f.root, 'g.hp-series')[0].attrs.id, `ru-s-${fnv('#0')}`)
  assert.equal(select(f.root, 'g.hp-legend').length, 0)
  assert.equal(f.tips.rows[0].v.length, 1)
  // Spec §3.3 order: the rules come after the y axis, before the labels.
  const order = f.root.children.map((el) => el.attrs.class)
  assert.ok(order.indexOf('hp-axis hp-axis-y') < order.indexOf('hp-rules') && order.indexOf('hp-rules') < order.indexOf('hp-labels'))
  // Outside a fixed domain a rule is not drawn; with none, no group.
  const fixed = frame({ id: 'ru', title: 'Rules', width: 320, height: 180, y: { domain: [0, 60] }, marks })
  assert.equal(select(fixed.root, 'line.hp-rule').length, 1)
  const none = frame({ id: 'ru', title: 'Rules', width: 320, height: 180, marks: [marks[1]] })
  assert.equal(select(none.root, 'g.hp-rules').length, 0)
})

test('mark list: an unnamed series (no name, or "") is "Series N", as in Go', () => {
  for (const name of [undefined, '']) {
    const marks = [{ type: 'line', name: 'a', x: { floats: [1, 2] }, y: [1, 2] }, { type: 'line', name, x: { floats: [1, 2] }, y: [2, 3] }]
    const f = frame({ id: 'un', title: 'Unnamed', width: 320, height: 180, marks })
    const g = select(f.root, 'g.hp-series')[1]
    assert.deepEqual([g.attrs.id, g.attrs['data-hp-series']], [`un-s-${fnv('#1')}`, 'Series 2'])
    assert.deepEqual(f.tips.rows[0].v[1], [2, 'Series 2', '2'])
    assert.deepEqual(select(f.table, 'thead th').map(text), ['X', 'a', 'Series 2'])
  }
})

test('stack: bars by category, positive and negative stacks apart', () => {
  const bars = () => [[3, -2], [-1, 4], [2, -3], [null, 1]].map((ys) => ({ type: 'bar', xs: ['p', 'q'], ys }))
  const s = bars()
  stack(s, true)
  assert.deepEqual(s.map((b) => b.lo), [[0, 0], [0, 0], [3, -2], [NaN, 4]])
  assert.deepEqual(s.map((b) => b.hi), [[3, -2], [-1, 4], [5, -5], [NaN, 5]])
  const flat = bars()
  stack(flat, false)
  assert.deepEqual(flat.map((b) => b.lo), [[0, 0], [0, 0], [0, 0], [NaN, 0]])
  assert.deepEqual(flat.map((b) => b.hi), [[3, -2], [-1, 4], [2, -3], [NaN, 1]])
})

test('stack: areas on earlier areas by x; lines, dots and a repeated x do not stack', () => {
  const series = () => [
    { type: 'area', xs: [1, 2, 3], ys: [1, 2, 3], base: [9, 9, 9] }, // base is ignored when stacking
    { type: 'line', xs: [1, 2], ys: [10, 10] },
    { type: 'dot', xs: [2], ys: [7] },
    { type: 'area', xs: [2, 3, 3, 4], ys: [5, 1, 2, 7] },
  ]
  const s = series()
  stack(s, true)
  assert.deepEqual(s[0].lo, [0, 0, 0])
  assert.deepEqual(s[0].hi, [1, 2, 3])
  assert.deepEqual(s[1].hi, [10, 10])
  assert.deepEqual(s[1].lo, [NaN, NaN])
  assert.deepEqual(s[2].hi, [7])
  assert.deepEqual(s[3].lo, [2, 3, 3, 0])
  assert.deepEqual(s[3].hi, [7, 4, 5, 7])
  const flat = series()
  stack(flat, false)
  assert.deepEqual(flat[0].lo, [9, 9, 9])
  assert.deepEqual(flat[3].lo, [0, 0, 0, 0])
})

test('stacked bars: one column per category, raw values shown, totals set the domain', () => {
  const f = frame({
    id: 'st', title: 'Stacked', width: 360, height: 200, stack: true,
    marks: [[3, -2], [-1, 4], [2, -3]].map((y, j) => ({ type: 'bar', name: `s${j}`, x: { categories: ['p', 'q'] }, y })),
  })
  assert.deepEqual(specProblems(f), [])
  assert.equal(f.tips.mode, 'band')
  assert.deepEqual(f.tips.rows.map((r) => r.v.map((e) => e[2])), [['3', '-1', '2'], ['-2', '4', '-3']])
  assert.ok(f.y0 <= -5 && f.y1 >= 5, `domain ${f.y0} to ${f.y1}`)
  assert.match(select(f.root, 'path.hp-bar > title')[0].children[0].text, /: 3$/)
  const zero = f.yOf(0)
  for (const cat of ['p', 'q']) {
    const segs = select(f.root, 'path.hp-bar')
      .filter((p) => p.attrs.id.endsWith(`-${fnv(cat)}`))
      .map((p) => /^M([-\d.]+),([-\d.]+)V([-\d.]+)H/.exec(p.attrs.d).slice(1).map(Number))
    assert.equal(segs.length, 3)
    assert.equal(new Set(segs.map(([x0]) => x0)).size, 1, 'stacked segments share one column')
    // [top, base] intervals never overlap, and each lies on one side of zero.
    const spans = segs.map(([, base, top]) => [top, base]).sort((a, b) => a[0] - b[0])
    spans.forEach(([top, base], j) => {
      assert.ok(base <= zero + 0.01 || top >= zero - 0.01, `segment ${top}..${base} crosses zero at ${zero}`)
      if (j) assert.ok(top >= spans[j - 1][1] - 0.01, 'segments overlap')
    })
  }
})

test('stacked areas render cumulative edges but raw values', () => {
  const f = frame({
    id: 'sa', title: 'Stacked areas', width: 360, height: 200, stack: true,
    marks: [{ type: 'area', name: 'a', x: { floats: [1, 2] }, y: [2, 2] }, { type: 'area', name: 'b', x: { floats: [1, 2] }, y: [3, 3] }],
  })
  assert.deepEqual(specProblems(f), [])
  assert.ok(f.y1 >= 5)
  assert.deepEqual(f.tips.rows.map((r) => r.v.map((e) => e[2])), [['2', '3'], ['2', '3']])
  const top = select(f.root, 'path.hp-area')[1].attrs.d.match(/,[-\d.]+/g).map((s) => Number(s.slice(1)))
  assert.deepEqual(top, [5, 5, 2, 2].map((v) => Math.round(f.yOf(v) * 100) / 100))
})

test('mixed marks: a line over bars is mode band; a line over categories is mode x', () => {
  const cats = { categories: ['A', 'B', 'C'] }
  const mixed = frame({
    id: 'mx', title: 'Mixed', width: 360, height: 200,
    marks: [{ type: 'bar', name: 'n', x: cats, y: [1, 2, 3] }, { type: 'line', name: 'avg', x: cats, y: [2, 2, 2] }],
  })
  assert.deepEqual(specProblems(mixed), [])
  assert.equal(mixed.tips.mode, 'band')
  assert.equal(mixed.root.attrs['data-hp-x'], 'band')
  const line = /^M([-\d.]+),/.exec(select(mixed.root, 'path.hp-line')[0].attrs.d)[1]
  assert.equal(Number(line), mixed.tips.xs[0]) // drawn at the band centre
  const lines = frame({ id: 'lc', title: 'Lines', width: 360, height: 200, marks: [{ type: 'line', name: 'a', x: cats, y: [1, null, 3] }] })
  assert.deepEqual(specProblems(lines), [])
  assert.equal(lines.tips.mode, 'x')
  assert.equal(lines.root.attrs['data-hp-x'], 'band')
  assert.deepEqual(lines.tips.rows.map((r) => r.k), ['A', 'C']) // rows only where a value exists
  assert.deepEqual(select(lines.table, 'tbody > tr').map((tr) => tr.attrs.id), [`lc-r-${fnv('A')}`, `lc-r-${fnv('C')}`])
})

test('values never cause an error; structure does', () => {
  const f = frame({
    id: 'v', title: 'Values', width: 320, height: 180,
    marks: [{ type: 'line', name: 'a', x: { floats: [1, NaN, 3, Infinity] }, y: [NaN, 2, -Infinity, 4] }],
  })
  assert.equal(f.tips.rows.length, 0)
  assert.equal(select(f.root, 'text.hp-empty').length, 1) // nothing is plotted: "No data"
  // Beyond 1e300 is missing too, so spans and stacked totals stay finite.
  const huge = frame({
    id: 'h', title: 'Huge', width: 320, height: 180, stack: true,
    marks: [{ type: 'bar', name: 'a', x: { categories: ['p', 'q'] }, y: [1e308, 2] }, { type: 'bar', name: 'b', x: { categories: ['p', 'q'] }, y: [-1e308, 3] }],
  })
  assert.deepEqual(specProblems(huge), [])
  assert.equal(select(huge.root, 'path.hp-bar').length, 2)
  assert.deepEqual(huge.tips.rows.map((r) => r.v.map((e) => e[2])), [['–', '–'], ['2', '3']])
  const bad = (marks) => () => render({ id: 'x', title: '', marks })
  // A bar with no categories still needs a band axis.
  assert.throws(bad([{ type: 'bar', x: { categories: [] }, y: [] }, { type: 'line', x: { times: [1, 2] }, y: [1, 2] }]), /one kind/)
  assert.throws(bad([{ type: 'line', x: { times: [1, 2] }, y: [1, 2] }, { type: 'bar', x: { categories: [] }, y: [] }]), /one kind/)
  assert.throws(bad([{ type: 'line', x: { floats: [1] }, y: [1] }, { type: 'line', x: { times: [1] }, y: [1] }]), /one kind/)
  assert.throws(bad([{ type: 'bar', x: { times: [1] }, y: [1] }]), /categories/)
  assert.throws(bad([{ type: 'bar', x: { categories: ['a', 'a'] }, y: [1, 2] }]), /twice/)
  assert.throws(bad([{ type: 'dot', x: { floats: [1, 2] }, y: [1] }]), /2 x values but 1/)
  assert.throws(bad([{ type: 'pie', x: { floats: [1] }, y: [1] }]), /unknown type/)
  assert.throws(bad(Array.from({ length: 9 }, (_, j) => ({ type: 'dot', name: `${j}`, x: { floats: [1] }, y: [1] }))), /at most 8/)
})

// ---- Waterfalls: running totals, step classes, links and parts ----------------

// joinedCells joins each table row's part cells under their data-hp-part
// labels, as spec/hpcheck does (§3.8): missing parts left out, all missing
// giving "–". It never splits a value.
function joinedCells(table) {
  const labels = select(table, 'thead th[data-hp-part]').map((th) => th.attrs['data-hp-part'])
  return select(table, 'tbody > tr').map((tr) => {
    const cells = select(tr, 'td')
    assert.equal(cells.length, labels.length)
    const parts = cells.map((td, j) => (select(td, 'span.hp-sr').length ? null : `${labels[j]} ${text(td)}`)).filter(Boolean)
    return parts.length ? parts.join('; ') : '–'
  })
}

test('waterfallEdges: running totals, an opening balance, a pure subtotal and skipped steps', () => {
  const s = { ys: [100, 30, null, -20, null, 1e301, 5], totals: [true, false, false, false, true, false, false] }
  waterfallEdges(s)
  const show = (a) => a.map((v) => (Number.isNaN(v) ? null : v))
  // Opening: a total with a valid y is an opening balance, from zero.
  // The null change (step 2) and the change beyond 1e300 (step 5) are
  // skipped, and the total carries over; step 4 is a pure subtotal.
  assert.deepEqual(show(s.total), [100, 130, null, 110, 110, null, 115])
  assert.deepEqual(show(s.lo), [0, 100, null, 130, 0, null, 110])
  assert.deepEqual(show(s.hi), [100, 130, null, 110, 110, null, 115])
  // An opening balance after earlier steps adds to the running total.
  const t = { ys: [10, 5], totals: [false, true] }
  waterfallEdges(t)
  assert.deepEqual([t.lo, t.hi, t.total], [[0, 0], [10, 15], [10, 15]])
  // Without totals every step is a change; stack() runs the same edges.
  const u = { type: 'waterfall', xs: ['a', 'b'], ys: [3, -4] }
  stack([u], true)
  assert.deepEqual([u.lo, u.hi, u.total], [[0, 3], [3, -1], [3, -1]])
})

test('waterfall drawer: classes, links across a skipped step, parts in tips, titles and table', () => {
  const chart = {
    id: 'cash', title: 'Cash flow', width: 480, height: 240, y: { unit: ' k' },
    marks: [
      { type: 'waterfall', name: 'Cash', x: { categories: ['Open', 'Sales', 'Fees', 'Costs', 'Flat', 'Sub', 'Refund', 'Close'] },
        y: [100, 30, null, -150, 0, null, 5.5, null], totals: [true, false, false, false, false, true, false, true] },
      { type: 'rule', y: 50, label: 'floor' },
    ],
  }
  const f = frame(chart)
  assert.deepEqual(specProblems(f), [])
  assert.equal(chooseMode([{ type: 'waterfall' }]), 'band')
  assert.equal(f.tips.mode, 'band')
  assert.equal(f.root.attrs['data-hp-x'], 'band')
  assert.equal(select(f.root, 'g.hp-series').length, 1)
  assert.equal(select(f.root, 'g.hp-legend').length, 0) // one series: no legend
  const k = fnv('Cash')
  const bar = (c) => select(f.root, `path.hp-bar#cash-b-${k}-${fnv(c)}`)[0]
  assert.equal(select(f.root, 'path.hp-bar').length, 7) // Fees is skipped
  assert.equal(bar('Fees'), undefined)
  const cls = (c) => bar(c).attrs.class
  assert.deepEqual(['Open', 'Sales', 'Costs', 'Flat', 'Sub', 'Refund', 'Close'].map(cls),
    ['hp-bar hp-total', 'hp-bar hp-up', 'hp-bar hp-down', 'hp-bar hp-up', 'hp-bar hp-total', 'hp-bar hp-up', 'hp-bar hp-total'])
  // An increase is hollow and inset by half its stroke; the others are filled.
  assert.deepEqual([bar('Sales').attrs.fill, bar('Sales').attrs.stroke, bar('Sales').attrs['stroke-width']], ['none', 'currentColor', '1.5'])
  assert.equal(bar('Costs').attrs.fill, 'currentColor')
  const box = (c) => /^M([-\d.]+),([-\d.]+)V([-\d.]+)H([-\d.]+)V([-\d.]+)Z$/.exec(bar(c).attrs.d).slice(1).map(Number)
  const [ox0, , , ox1] = box('Open')
  const [ux0, , , ux1] = box('Sales')
  assert.ok(Math.abs(ox1 - ox0 - (ux1 - ux0) - 1.5) < 0.021, 'hollow inset')
  // A total spans zero to the running total; a change the totals around it.
  assert.deepEqual([box('Sub')[1], box('Sub')[2]], [-20, 0].map((v) => Math.round(f.yOf(v) * 100) / 100)) // below zero
  assert.deepEqual([box('Costs')[2], box('Costs')[1]], [130, -20].map((v) => Math.round(f.yOf(v) * 100) / 100))
  // One link between each two drawn neighbours, keyed by the left one, at
  // its running total; Sales' link spans the skipped Fees to Costs.
  const links = select(f.root, 'g.hp-series > path.hp-link')
  assert.deepEqual(links.map((l) => l.attrs.id), ['Open', 'Sales', 'Costs', 'Flat', 'Sub', 'Refund'].map((c) => `cash-l-${fnv(c)}`))
  const sales = /^M([-\d.]+),([-\d.]+)H([-\d.]+)$/.exec(links[1].attrs.d).slice(1).map(Number)
  assert.ok(Math.abs(sales[0] - (ux1 + 0.75)) < 0.011)
  assert.equal(sales[1], Math.round(f.yOf(130) * 100) / 100)
  assert.equal(sales[2], box('Costs')[0])
  // Values with parts: the change signed, U+2212 for the minus, the unit
  // on each part; a total step has no change, a skipped step is "–".
  const values = f.tips.rows.map((r) => r.v[0][2])
  assert.deepEqual(values, ['Total 100 k', 'Change +30 k; Total 130 k', '–', 'Change −150 k; Total −20 k',
    'Change 0 k; Total −20 k', 'Total −20 k', 'Change +5.5 k; Total −14.5 k', 'Total −14.5 k'])
  assert.equal(text(select(bar('Costs'), 'title')[0]), 'Cash · Costs: Change −150 k; Total −20 k')
  // The table: Step | Change | Total, whose cells join back to each value.
  assert.deepEqual(select(f.table, 'thead th').map((th) => [text(th), th.attrs['data-hp-part'] ?? null]),
    [['Step', null], ['Change', 'Change'], ['Total', 'Total']])
  assert.deepEqual(joinedCells(f.table), values)
  assert.equal(select(f.table, `tr#cash-r-${fnv('Fees')} > td > span.hp-sr`).length, 2)
  assert.equal(text(select(f.root, 'desc')[0]),
    'Waterfall chart of Cash over 8 steps, from Open to Close. Running total from −20 to 130 k; changes from −150 to +30 k. ' +
    `Y axis ${f.y0} to ${f.y1} k.`)
  assert.equal(select(f.root, 'line.hp-rule').length, 1) // a rule may join a waterfall
})

test('waterfall: one step, only totals, a custom format and x.label', () => {
  const one = frame({ id: 'w1', title: 'One', width: 240, height: 160, marks: [{ type: 'waterfall', name: 'A', x: { categories: ['Q1'] }, y: [-5] }] })
  assert.deepEqual(specProblems(one), [])
  assert.equal(select(one.root, 'path.hp-link').length, 0)
  assert.equal(select(one.root, 'path.hp-bar.hp-down').length, 1)
  assert.equal(text(select(one.root, 'desc')[0]), `Waterfall chart of A over 1 step, Q1. Running total −5; change −5. Y axis ${one.y0} to ${one.y1}.`)
  const totals = frame({
    id: 'w2', title: 'Totals', width: 240, height: 160, x: { label: 'Quarter' }, y: { format: (v) => `${v}!` },
    marks: [{ type: 'waterfall', name: 'B', x: { categories: ['a', 'b'] }, y: [-3, 7], totals: [true, true] }],
  })
  assert.deepEqual(specProblems(totals), [])
  assert.deepEqual(totals.tips.rows.map((r) => r.v[0][2]), ['Total -3!', 'Total 4!']) // a custom format is used as is
  assert.deepEqual(joinedCells(totals.table), ['Total -3!', 'Total 4!'])
  assert.equal(text(select(totals.table, 'thead th')[0]), 'Quarter')
  assert.match(text(select(totals.root, 'desc')[0]), /^Waterfall chart of B over 2 steps, from a to b\. Running total from −3 to 4\. Y axis/)
})

test('waterfall: all missing gives "No data"', () => {
  const f = frame({ id: 'w0', title: 'None', width: 240, height: 160,
    marks: [{ type: 'waterfall', name: 'C', x: { categories: ['a', 'b', 'c'] }, y: [null, NaN, 1e301], totals: [true, false, true] }] }) // a subtotal of no data is not data
  assert.deepEqual(specProblems(f), [])
  assert.equal(select(f.root, 'path.hp-bar').length + select(f.root, 'path.hp-link').length, 0)
  assert.equal(select(f.root, 'text.hp-empty').length, 1)
  assert.deepEqual(f.tips.rows.map((r) => [r.k, r.v[0][2]]), [['a', '–'], ['b', '–'], ['c', '–']])
  assert.deepEqual(joinedCells(f.table), ['–', '–', '–'])
  assert.equal(select(f.table, 'td > span.hp-sr').length, 6)
  assert.equal(text(select(f.root, 'desc')[0]), 'Waterfall chart of C over 3 steps, from a to c. No data.')
  // No steps at all is a band chart with no rows.
  const empty = frame({ id: 'w-', title: 'Empty', width: 240, height: 160, marks: [{ type: 'waterfall', name: 'D', x: { categories: [] }, y: [] }] })
  assert.deepEqual([empty.tips.mode, empty.tips.rows.length, empty.root.attrs['data-hp-x']], ['band', 0, 'band'])
  assert.equal(text(select(empty.root, 'desc')[0]), 'Waterfall chart of D. No data.')
})

test('waterfall: structure errors, as in Go', () => {
  const bad = (marks) => () => render({ id: 'x', title: '', marks })
  const wf = (over) => ({ type: 'waterfall', name: 'W', x: { categories: ['a', 'b'] }, y: [1, 2], ...over })
  assert.throws(bad([wf({ x: { times: [1, 2] } })]), /\(waterfall\) needs x categories/)
  assert.throws(bad([wf({ x: { categories: ['a', 'a'] } })]), /\(waterfall\) lists a category twice/)
  assert.throws(bad([wf({ totals: [true] })]), /has 1 totals but 2 y values/)
  assert.throws(bad([wf(), wf({ name: 'V' })]), /mark 1 \(waterfall\): a chart holds at most one waterfall/)
  assert.throws(bad([{ type: 'bar', name: 'b', x: { categories: ['a'] }, y: [1] }, wf()]), /mark 1 \(waterfall\) cannot share a chart with mark 0 \(bar\)/)
  assert.throws(bad([wf(), { type: 'line', name: 'l', x: { categories: ['a'] }, y: [1] }]), /mark 1 \(line\) cannot share a chart with mark 0 \(waterfall\)/)
  assert.doesNotThrow(bad([{ type: 'rule', y: 1 }, wf(), { type: 'rule', y: 2 }]))
})
