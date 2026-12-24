// render.test.mjs: the renderer against the conformance fixtures
// (spec/conformance), and the properties the wire spec asks of every
// frame. Run with `node --test` in examples/node.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { chartFromInput, supported } from './render-fixtures.mjs'
import { boxEdges, boxSummary, bubbleFit, bubblePad, bubbleRadii, bubbleScale, candleEdges, candleState, chooseMode, compact, quantile7, RAMP_CLASSES, rampClass, render, shapePath, stack, statsSummary, thinSteps, waterfallEdges } from './render.mjs'
import { elements, fixture, fixtureProblems, parseXml, select, text } from './testing.mjs'

const NUMBER = /^-?(0|[1-9][0-9]*)(\.[0-9]*[1-9])?(e[+-][1-9][0-9]*)?$/

// Every fixture of spec 1 but markers-time, above-time, dot-keys-xy,
// dot-symbols-xy, keyorder-xy, bar-keys-band, dot-keys-x, log-y, log-x,
// bins-linear, bins-time, pie-el and treemap-el: the fifteen this example
// must pass (the Makefile's HPREQUIRE), and slide.
test('fixture markers-time is skipped: a dot\'s valueTexts and omitMissing are not read', () => {
  assert.equal(supported(JSON.parse(fixture('markers-time/input.json')).chart), false)
  // The checker still reads its assertions, tips entries included: the
  // reference output passes, and a row that lists the markers with "–"
  // fails the entries (a should) and nothing else.
  const docs = { chart: fixture('markers-time/chart.svg'), table: fixture('markers-time/table.html') }
  assert.deepEqual(fixtureProblems('markers-time', docs), [])
  const full = docs.chart.replace('"v":[[1,"Shots","3"]]', '"v":[[1,"Shots","3"],[2,"Goals","–"]]')
  assert.notEqual(full, docs.chart)
  const problems = fixtureProblems('markers-time', { ...docs, chart: full })
  assert.equal(problems.length, 1)
  assert.match(problems[0], /tips entries/)
  // An entry that is not [slot, name, value] fails the entries too, even
  // where any value would match, as in Go's and hpcheck's engines.
  const short = docs.chart.replace('"v":[[1,"Shots","3"]]', '"v":[[1,"Shots"]]')
  assert.notEqual(short, docs.chart)
  const shortProblems = fixtureProblems('markers-time', { ...docs, chart: short })
  assert.ok(shortProblems.some((p) => /tips entries/.test(p)), shortProblems)
})

test('fixture above-time is skipped: a dot\'s above is not read', () => {
  const input = JSON.parse(fixture('above-time/input.json'))
  for (const c of Object.values(input.frames)) assert.equal(supported(c), false)
  // The checker still reads its assertions: the reference frames pass,
  // and frames that draw the dots in the first g.hp-marks, as this
  // renderer would, fail only the shoulds of g.hp-marks.hp-above.
  const docs = { 'frame-a': fixture('above-time/frame-a.svg'), 'frame-b': fixture('above-time/frame-b.svg') }
  assert.deepEqual(fixtureProblems('above-time', docs), [])
  const inMarks = (svg) => {
    const group = svg.match(/<g class="hp-marks hp-above"[^>]*>(.*?<\/g>)<\/g>/)
    assert.ok(group, 'no g.hp-marks.hp-above')
    const out = svg.replace(group[0], '').replace('</g></g><g class="hp-axis hp-axis-x"', `</g>${group[1]}</g><g class="hp-axis hp-axis-x"`)
    assert.notEqual(out, svg)
    return out
  }
  const flat = { 'frame-a': inMarks(docs['frame-a']), 'frame-b': inMarks(docs['frame-b']) }
  const problems = fixtureProblems('above-time', flat)
  assert.equal(problems.length, 6, problems.join('\n'))
  for (const p of problems) assert.match(p, /hp-above/)
})

test('fixture dot-keys-xy is skipped: a dot\'s classes and keys are not read', () => {
  assert.equal(supported(JSON.parse(fixture('dot-keys-xy/input.json')).chart), false)
  // The checker still reads its assertions, tips p included: the
  // reference passes, and a chart without the points' classes and keys,
  // as this renderer would draw it, fails only shoulds about them.
  const docs = { chart: fixture('dot-keys-xy/chart.svg'), table: fixture('dot-keys-xy/table.html') }
  assert.deepEqual(fixtureProblems('dot-keys-xy', docs), [])
  const plain = docs.chart.replace(/ data-hp-key="[^"]*"/g, '').replace(/"p":"[^"]*",/g, '')
    .replace(/class="(hp-dot|hp-label hp-dot-label)[^"]*"/g, 'class="$1"')
  assert.notEqual(plain, docs.chart)
  const problems = fixtureProblems('dot-keys-xy', { ...docs, chart: plain })
  assert.ok(problems.length > 0)
  for (const p of problems) assert.match(p, /on-goal|missed|data-hp-key|tips p/)
})

test('fixture dot-symbols-xy is skipped: a dot\'s symbol and symbols are not read', () => {
  const chart = JSON.parse(fixture('dot-symbols-xy/input.json')).chart
  assert.equal(supported(chart), false)
  // Either field alone is enough, whatever else the mark sets.
  for (const { classes, keys, ...m } of chart.marks) assert.equal(supported({ ...chart, marks: [m] }), false)
  // The checker still reads its assertions: the reference passes, and a
  // chart that draws every dot as a circle, as this renderer would, fails
  // only shoulds about the symbols.
  const docs = { chart: fixture('dot-symbols-xy/chart.svg'), table: fixture('dot-symbols-xy/table.html') }
  assert.deepEqual(fixtureProblems('dot-symbols-xy', docs), [])
  const plain = docs.chart
    .replace(/<path (class="hp-dot[^"]*") d="M([^,]*),([^H]*)H[^"]*"([^>]*)>(.*?)<\/path>/g, '<circle $1 cx="$2" cy="$3" r="4"$4>$5</circle>')
    .replace(/<path (class="hp-key[^"]*") d="[^"]*"/, '<circle $1 cx="66.91" cy="9" r="4"')
    .replace(/ (data-hp-symbol|paint-order|stroke-linejoin)="[^"]*"/g, '')
  assert.doesNotMatch(plain, /<path class="hp-(dot|key)|symbol/)
  const problems = fixtureProblems('dot-symbols-xy', { ...docs, chart: plain })
  assert.ok(problems.length > 0)
  for (const p of problems) assert.match(p, /data-hp-symbol|(path|circle)\.hp-dot/)
})

for (const [name, keyed] of [
  ['bar-keys-band', /data-hp-key|tips entryKeys/],
  ['dot-keys-x', /data-hp-key|tips entryKeys/],
]) {
  test(`fixture ${name} is skipped: a mark's keys are not read`, () => {
    assert.equal(supported(JSON.parse(fixture(`${name}/input.json`)).chart), false)
    // The checker still reads its assertions, tips entryKeys included:
    // the reference passes, and a chart without the keys, as this
    // renderer would draw it, fails only shoulds about them.
    const docs = { chart: fixture(`${name}/chart.svg`), table: fixture(`${name}/table.html`) }
    assert.deepEqual(fixtureProblems(name, docs), [])
    const plain = docs.chart.replace(/ data-hp-key="[^"]*"/g, '').replace(/(\[[1-8],"[^"]*","[^"]*"),"[^"]*"\]/g, '$1]')
    assert.notEqual(plain, docs.chart)
    const problems = fixtureProblems(name, { ...docs, chart: plain })
    assert.ok(problems.length > 0)
    for (const p of problems) assert.match(p, keyed)
  })
}

test('fixture pie-el is skipped: this renderer draws no pie yet', () => {
  assert.equal(supported(JSON.parse(fixture('pie-el/input.json')).chart), false)
  // The checker still reads its assertions: the reference passes.
  assert.deepEqual(fixtureProblems('pie-el', { chart: fixture('pie-el/chart.svg'), table: fixture('pie-el/table.html') }), [])
})

test('fixture treemap-el is skipped: this renderer draws no treemap yet', () => {
  assert.equal(supported(JSON.parse(fixture('treemap-el/input.json')).chart), false)
  // The checker still reads its assertions, tips ky included: the
  // reference passes, and a chart without the second keys does not.
  const docs = { chart: fixture('treemap-el/chart.svg'), table: fixture('treemap-el/table.html') }
  assert.deepEqual(fixtureProblems('treemap-el', docs), [])
  const plain = docs.chart.replace(/,"ky":"[^"]*"/g, '')
  assert.notEqual(plain, docs.chart)
  assert.match(fixtureProblems('treemap-el', { ...docs, chart: plain }).join('\n'), /tips ky/)
})

test('fixture keyorder-xy is skipped: the chart\'s keyOrder is not read', () => {
  assert.equal(supported(JSON.parse(fixture('keyorder-xy/input.json')).chart), false)
  // The checker still reads its assertions, tips ko included: the
  // reference passes, and a chart without ko, as this renderer would
  // draw it, fails only the should about it.
  const docs = { chart: fixture('keyorder-xy/chart.svg'), table: fixture('keyorder-xy/table.html') }
  assert.deepEqual(fixtureProblems('keyorder-xy', docs), [])
  const plain = docs.chart.replace(/,"ko":"[^"]*"/, '')
  assert.notEqual(plain, docs.chart)
  const problems = fixtureProblems('keyorder-xy', { ...docs, chart: plain })
  assert.equal(problems.length, 1, problems.join('\n'))
  assert.match(problems[0], /tips ko/)
})

for (const name of ['log-y', 'log-x']) {
  test(`fixture ${name} is skipped: an axis's log is not read`, () => {
    assert.equal(supported(JSON.parse(fixture(`${name}/input.json`)).chart), false)
    // The checker still reads its assertions: the reference passes.
    const docs = { chart: fixture(`${name}/chart.svg`), table: fixture(`${name}/table.html`) }
    assert.deepEqual(fixtureProblems(name, docs), [])
  })
}

test('fixtures bins-linear and bins-time are skipped: bins are not drawn', () => {
  const linear = JSON.parse(fixture('bins-linear/input.json'))
  const time = JSON.parse(fixture('bins-time/input.json'))
  for (const c of [linear.chart, ...Object.values(time.frames)]) assert.equal(supported(c), false)
  // The checker still reads their assertions: the reference passes, and
  // rows keyed by the intervals' starts fail them.
  const docs = { chart: fixture('bins-linear/chart.svg'), table: fixture('bins-linear/table.html') }
  assert.deepEqual(fixtureProblems('bins-linear', docs), [])
  const frames = { 'frame-a': fixture('bins-time/frame-a.svg'), 'frame-b': fixture('bins-time/frame-b.svg') }
  assert.deepEqual(fixtureProblems('bins-time', frames), [])
  const starts = frames['frame-b'].replace('"k":"2026-03-03T14:07:30Z"', '"k":"2026-03-03T14:05:00Z"')
  assert.notEqual(starts, frames['frame-b'])
  assert.ok(fixtureProblems('bins-time', { ...frames, 'frame-b': starts }).some((p) => /tips k/.test(p)))
})

for (const name of ['line-time', 'empty', 'bars-band', 'escaping', 'collisions', 'scatter-xy', 'slide', 'waterfall-band', 'box-band', 'candle-time', 'series-class', 'annotations-time', 'annotations-linear', 'bubble-xy', 'annotations-shape', 'cells-xy']) {
  test(`fixture ${name}: every server assertion passes, should included`, () => {
    const input = JSON.parse(fixture(`${name}/input.json`))
    const docs = {}
    for (const [frame, c] of input.frames ? Object.entries(input.frames) : [['chart', input.chart]]) {
      assert.ok(supported(c))
      const { svg, table } = render(chartFromInput(c))
      docs[frame] = svg
      if (input.table) docs.table = table
    }
    const problems = fixtureProblems(name, docs)
    assert.deepEqual(problems, [])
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

// ---- Boxes: R-7 quartiles, Tukey's fences, the path, outliers and colgroups ----

test('quantile7: R type 7, interpolated between the order statistics', () => {
  const v = [1, 2, 3, 4, 5, 6, 7, 8, 9, 40]
  assert.deepEqual([0, 0.25, 0.5, 0.75, 1].map((p) => quantile7(v, p)), [1, 3.25, 5.5, 7.75, 40])
  assert.deepEqual([0.25, 0.5, 0.75].map((p) => quantile7([7], p)), [7, 7, 7])
  assert.deepEqual([0.25, 0.5, 0.75].map((p) => quantile7([1, 3], p)), [1.5, 2, 2.5])
})

test('boxSummary: R-7 quartiles and Tukey fences, hand-checked', () => {
  // Each case was worked by hand: h = (n − 1)·p, fences Q1 − 1.5·IQR and
  // Q3 + 1.5·IQR (inclusive), a whisker never inside the box.
  const cases = [
    // The box-band fixture: IQR 4.5, the upper fence 14.5 leaves 40 out.
    { name: 'fixture', in: [1, 2, 3, 4, 5, 6, 7, 8, 9, 40], want: [1, 3.25, 5.5, 7.75, 9, [40], 10] },
    { name: 'fixture, minMax', in: [1, 2, 3, 4, 5, 6, 7, 8, 9, 40], minMax: true, want: [1, 3.25, 5.5, 7.75, 40, [], 10] },
    { name: 'unsorted, with missing values', in: [5, NaN, 1, Infinity, 3, -Infinity, 2e300, 2, 4, null], want: [1, 2, 3, 4, 5, [], 5] },
    { name: 'n = 9: quartiles on samples', in: [9, 8, 7, 6, 5, 4, 3, 2, 1], want: [1, 3, 5, 7, 9, [], 9] },
    { name: 'outliers on both sides', in: [60, 1, 2, 3, 4, 5, 6, 7, -50], want: [1, 2, 4, 6, 7, [-50, 60], 9] },
    // Q1 2, Q3 6, fences −4 and 12: 12 is on the fence (a whisker end),
    // 12.5 and −5 are beyond.
    { name: 'on the fence and past it', in: [-5, 0, 2, 3, 4, 5, 6, 12, 12.5], want: [0, 2, 4, 6, 12, [-5, 12.5], 9] },
    // Q1 75 and no sample between the lower fence (37.5) and Q1: the
    // whisker ends at Q1, not inside the box.
    { name: 'whisker clamped to Q1', in: [0, 100, 100, 100], want: [75, 75, 100, 100, 100, [0], 4] },
    { name: 'n = 2', in: [3, 1], want: [1, 1.5, 2, 2.5, 3, [], 2] },
    { name: 'n = 1: flat', in: [7], want: [7, 7, 7, 7, 7, [], 1] },
    { name: 'all equal', in: [4, 4, 4, 4], want: [4, 4, 4, 4, 4, [], 4] },
    { name: 'negative', in: [-1, -3, -5, -7, -9], want: [-9, -7, -5, -3, -1, [], 5] },
  ]
  for (const c of cases) {
    const before = c.in.slice()
    const b = boxSummary(c.in, c.minMax)
    assert.ok(b.ok, c.name)
    assert.deepEqual([b.low, b.q1, b.med, b.q3, b.high, b.out, b.n], c.want, c.name)
    assert.deepEqual(c.in, before, `${c.name}: samples not modified`)
  }
  for (const none of [[], [null, NaN, Infinity, 1e301], null, undefined]) assert.equal(boxSummary(none).ok, false)
})

test('statsSummary: in order is drawn, out of order is counted, a missing number is no data', () => {
  assert.deepEqual(statsSummary([2, 4, 5, 7, 9]), { box: { ok: true, low: 2, q1: 4, med: 5, q3: 7, high: 9, out: [], n: 0 }, disorder: false })
  assert.deepEqual(statsSummary([3, 3, 3, 3, 3]).box.ok, true) // equal fields are in order
  assert.deepEqual(statsSummary([2, 5, 4, 7, 9]), { box: { ok: false, out: [], n: 0 }, disorder: true })
  for (const missing of [null, [2, null, 5, 7, 9], [2, 4, 5, 7], [2, 4, NaN, 7, 9], [2, 4, 5, 7, 1e301]]) {
    assert.deepEqual(statsSummary(missing), { box: { ok: false, out: [], n: 0 }, disorder: false })
  }
  const s = { type: 'box', xs: ['a', 'b', 'c'], stats: [[1, 2, 3, 4, 5], [5, 4, 3, 2, 1], null] }
  stack([s], true) // stack does not apply to boxes
  assert.deepEqual([s.ys, s.lo, s.hi, s.disorder], [[3, null, null], [1, NaN, NaN], [5, NaN, NaN], 1])
  // The edges cover the outliers, so the y domain does.
  const t = { type: 'box', xs: ['a'], samples: [[1, 2, 3, 4, 5, 6, 7, 8, 9, 40]] }
  boxEdges(t)
  assert.deepEqual([t.lo, t.hi, t.ys], [[1], [40], [5.5]])
})

// partColumns joins each table row's part cells series by series, under
// the colgroups of a two-row head (spec §3.8), as joinedCells does for one.
function partColumns(table) {
  const spans = select(table, 'thead th[scope="colgroup"]').map((th) => Number(th.attrs.colspan))
  const labels = select(table, 'thead th[data-hp-part]').map((th) => th.attrs['data-hp-part'])
  assert.equal(labels.length, spans.reduce((a, n) => a + n, 0))
  return select(table, 'tbody > tr').map((tr) => {
    const cells = select(tr, 'td')
    let at = 0
    return spans.map((n) => {
      const parts = cells.slice(at, at + n).map((td, j) => (select(td, 'span.hp-sr').length ? null : `${labels[at + j]} ${text(td)}`)).filter(Boolean)
      at += n
      return parts.length ? parts.join('; ') : '–'
    })
  })
}

// boxPath reads a box's path: the commands, always M V H V Z M V M H M V M
// H, and their numbers.
function boxPath(el) {
  const d = el.attrs.d
  assert.equal(d.replace(/[-\d.,]+/g, ''), 'MVHVZMVMHMVMH')
  return d.match(/-?[\d.]+/g).map(Number)
}

test('box drawer: ids, the path, outliers, parts in tips, titles, a two-row table and the description', () => {
  const big = [...Array(200).fill(10), ...Array.from({ length: 60 }, (_, k) => 500 + k)] // IQR 0: 60 outliers
  const chart = {
    id: 'lat', title: 'Latency', width: 480, height: 240, y: { unit: ' ms' },
    marks: [
      { type: 'box', name: 'A', x: { categories: ['eu', 'us', 'ap'] }, samples: [[1, 2, 3, 4, 5, 6, 7, 8, 9, 40], big, [null, NaN]] },
      { type: 'box', name: 'B', x: { categories: ['eu', 'us', 'ap'] }, samples: [[1, 2, 3, 4, 5, 6, 7, 8, 9, 40], [5], []], minMax: true },
      { type: 'box', name: 'C', x: { categories: ['eu', 'us', 'ap'] }, stats: [[2, 4, 5, 7, 9], [2, 5, 4, 7, 9], [1, null, 3, 4, 5]] },
      { type: 'rule', y: 100, label: 'budget' },
    ],
  }
  const f = frame(chart)
  assert.deepEqual(specProblems(f), [])
  assert.equal(chooseMode([{ type: 'box' }]), 'band')
  assert.deepEqual([f.tips.mode, f.root.attrs['data-hp-x']], ['band', 'band'])
  assert.equal(render({ ...chart, stack: true }).svg, f.svg) // stack is ignored
  const box = (s, c) => select(f.root, `g.hp-series > path.hp-box#lat-b-${fnv(s)}-${fnv(c)}`)[0]
  const median = (s, c) => select(f.root, `g.hp-series > path.hp-median#lat-m-${fnv(s)}-${fnv(c)}`)[0]
  assert.equal(select(f.root, 'path.hp-box').length, 5) // A ap, B ap, C us and C ap are not drawn
  assert.equal(select(f.root, 'path.hp-median').length, 5)
  for (const [s, c] of [['A', 'ap'], ['B', 'ap'], ['C', 'us'], ['C', 'ap']]) assert.equal(box(s, c), undefined)
  // The path: the box from Q3 to Q1, then each whisker and its cap.
  const px = (v) => Math.round(f.yOf(v) * 100) / 100
  const [bx0, q3, q1, bx1, , cx, , low, capL, , capR, , , high] = boxPath(box('A', 'eu'))
  assert.deepEqual([q3, q1, low, high], [7.75, 3.25, 1, 9].map(px))
  assert.ok(Math.abs(cx - (bx0 + bx1) / 2) < 0.011 && capL < cx && capR > cx)
  assert.equal(median('A', 'eu').attrs.d, `M${bx0},${px(5.5)}H${bx1}`)
  // n = 1 is a flat box with zero-length whiskers, the same commands.
  const flat = boxPath(box('B', 'us'))
  for (const j of [1, 2, 4, 6, 7, 9, 12, 13, 15]) assert.equal(flat[j], px(5))
  // Side by side within a band, one box width each.
  const span = (s) => { const p = boxPath(box(s, 'eu')); return [p[0], p[3]] }
  const [a, b, c] = ['A', 'B', 'C'].map(span)
  assert.ok(a[1] < b[0] && b[1] < c[0])
  assert.ok(Math.abs((a[1] - a[0]) - (c[1] - c[0])) < 0.011)
  // Outliers: ascending, the first 50 per box with a native title.
  const outA = select(f.root, `g.hp-series[data-hp-series="A"] > circle.hp-outlier`)
  assert.equal(outA.length, 61)
  assert.equal(select(f.root, 'circle.hp-outlier').length, 61) // minMax and stats have none
  assert.equal(select(f.root, 'circle.hp-outlier > title').length, 51)
  assert.equal(text(select(outA[0], 'title')[0]), 'A · eu: outlier 40 ms')
  const us = outA.slice(1).map((o) => Number(o.attrs.cy))
  assert.ok(us.every((y, j) => !j || y < us[j - 1]))
  // Values with parts, the unit on every number, 10 outlier values then "…".
  const values = f.tips.rows.map((r) => r.v.map((e) => e[2]))
  assert.deepEqual(f.tips.rows.map((r) => r.k), ['eu', 'us', 'ap'])
  assert.deepEqual(values, [
    ['Low 1 ms; Q1 3.25 ms; Median 5.5 ms; Q3 7.75 ms; High 9 ms; Outliers 1 (40 ms); n 10',
      'Low 1 ms; Q1 3.25 ms; Median 5.5 ms; Q3 7.75 ms; High 40 ms; n 10',
      'Low 2 ms; Q1 4 ms; Median 5 ms; Q3 7 ms; High 9 ms'],
    [`Low 10 ms; Q1 10 ms; Median 10 ms; Q3 10 ms; High 10 ms; Outliers 60 (${Array.from({ length: 10 }, (_, k) => `${500 + k} ms`).join(', ')}, …); n 260`,
      'Low 5 ms; Q1 5 ms; Median 5 ms; Q3 5 ms; High 5 ms; n 1', '–'],
    ['–', '–', '–'],
  ])
  assert.equal(text(select(box('A', 'eu'), 'title')[0]), `A · eu: ${values[0][0]}`)
  assert.equal(select(median('A', 'eu'), 'title').length, 0)
  // The table: a colgroup per series (7, 6 and 5 parts), whose cells join
  // back to each value.
  assert.equal(select(f.table, 'thead > tr').length, 2)
  assert.deepEqual(select(f.table, 'thead > tr > th[rowspan="2"]').map(text), ['Category'])
  assert.deepEqual(select(f.table, 'thead th[scope="colgroup"]').map((th) => [text(th), th.attrs.colspan]), [['A', '7'], ['B', '6'], ['C', '5']])
  assert.deepEqual(partColumns(f.table), values)
  assert.equal(select(f.table, `tr#lat-r-${fnv('ap')} > td > span.hp-sr`).length, 18)
  assert.equal(text(select(f.root, 'desc')[0]),
    `Box plot with 3 series: A, B, C, over 3 categories, from eu to ap. Y axis ${f.y0} to ${f.y1} ms. ` +
    'Whiskers reach 1.5 interquartile ranges (the extremes for B); 61 outliers. 1 summary is out of order and not shown.')
  assert.equal(select(f.root, 'line.hp-rule').length, 1) // a rule may join boxes
})

test('box: one series, no zero forced, stats only, a custom format, the extremes', () => {
  const one = frame({ id: 'b1', title: 'One', width: 240, height: 160, marks: [{ type: 'box', name: 'A', x: { categories: ['q'] }, samples: [[100, 104, 101, 103, 102]] }] })
  assert.deepEqual(specProblems(one), [])
  assert.ok(one.y0 > 0, `y domain ${one.y0} to ${one.y1}: zero is not forced`)
  assert.equal(select(one.table, 'thead > tr').length, 1) // one series with parts: one head row
  assert.deepEqual(select(one.table, 'thead th').map(text), ['Category', 'Low', 'Q1', 'Median', 'Q3', 'High', 'Outliers', 'n'])
  assert.equal(text(select(one.root, 'desc')[0]), `Box plot of A over 1 category, q. Y axis ${one.y0} to ${one.y1}. Whiskers reach 1.5 interquartile ranges; no outliers.`)
  const st = frame({ id: 'b2', title: 'Stats', width: 240, height: 160, y: { format: (v) => `${v}!` },
    marks: [{ type: 'box', name: 'S', x: { categories: ['a', 'b'] }, stats: [[-2.5, -1, 0, 1, 2.5], [5, 4, 3, 2, 1]] }] })
  assert.deepEqual(st.tips.rows.map((r) => r.v[0][2]), ['Low -2.5!; Q1 -1!; Median 0!; Q3 1!; High 2.5!', '–']) // a custom format is used as is
  assert.equal(text(select(st.root, 'desc')[0]), `Box plot of S over 2 categories, from a to b. Y axis ${st.y0} to ${st.y1}. 1 summary is out of order and not shown.`)
  // Without a custom format, negatives take the minus sign, as in Go.
  const neg = frame({ id: 'b3', title: 'Neg', width: 240, height: 160, marks: [{ type: 'box', name: 'N', x: { categories: ['a'] }, samples: [[-1, -3, -5, -7, -9]], minMax: true }] })
  assert.equal(neg.tips.rows[0].v[0][2], 'Low −9; Q1 −7; Median −5; Q3 −3; High −1; n 5')
  assert.match(text(select(neg.root, 'desc')[0]), /Whiskers reach the extremes\.$/)
})

test('box: no data, and no categories', () => {
  const f = frame({ id: 'b0', title: 'None', width: 240, height: 160,
    marks: [{ type: 'box', name: 'C', x: { categories: ['a', 'b'] }, samples: [[NaN, null], []] }, { type: 'box', name: 'D', x: { categories: ['a', 'b'] }, stats: [null, [1, null, 2, 3, 4]] }] })
  assert.deepEqual(specProblems(f), [])
  assert.equal(select(f.root, 'path.hp-box').length + select(f.root, 'circle.hp-outlier').length, 0)
  assert.equal(select(f.root, 'text.hp-empty').length, 1)
  assert.deepEqual(f.tips.rows.map((r) => r.v.map((e) => e[2])), [['–', '–'], ['–', '–']])
  assert.deepEqual(partColumns(f.table), [['–', '–'], ['–', '–']])
  assert.equal(text(select(f.root, 'desc')[0]), 'Box plot with 2 series: C, D, over 2 categories, from a to b. No data.') // a missing field is not out of order
  const empty = frame({ id: 'b-', title: 'Empty', width: 240, height: 160, marks: [{ type: 'box', name: 'E', x: { categories: [] } }] })
  assert.deepEqual([empty.tips.mode, empty.tips.rows.length, empty.root.attrs['data-hp-x']], ['band', 0, 'band'])
  assert.equal(text(select(empty.root, 'desc')[0]), 'Box plot of E. No data.')
})

test('box: structure errors, as in Go', () => {
  const bad = (marks) => () => render({ id: 'x', title: '', marks })
  const bx = (over) => ({ type: 'box', name: 'B', x: { categories: ['a', 'b'] }, samples: [[1], [2]], ...over })
  assert.throws(bad([bx({ samples: undefined })]), /mark 0 \(box\): set one of samples and stats/)
  assert.throws(bad([bx({ stats: [[1, 2, 3, 4, 5], null] })]), /mark 0 \(box\): set one of samples and stats/)
  assert.throws(bad([bx({ samples: [[1]] })]), /mark 0 \(box\): samples has 1 values but x has 2/)
  assert.throws(bad([bx({ samples: undefined, stats: [null, null, null] })]), /mark 0 \(box\): stats has 3 values but x has 2/)
  assert.throws(bad([bx({ x: { categories: ['a', 'a'] } })]), /\(box\) lists a category twice/)
  assert.throws(bad([bx({ x: { times: [1, 2] } })]), /\(box\) needs x categories/)
  assert.throws(bad([bx(), { type: 'line', name: 'l', x: { categories: ['a'] }, y: [1] }]), /mark 1 \(line\) cannot share a chart with mark 0 \(box\): a box shares a chart only with other boxes and rules/)
  assert.throws(bad([{ type: 'bar', name: 'r', x: { categories: ['a'] }, y: [1] }, bx()]), /mark 1 \(box\) cannot share a chart with mark 0 \(bar\)/)
  assert.throws(bad([bx(), { type: 'dot', name: 'd', x: { categories: ['a'] }, y: [1] }, bx({ name: 'C' })]), /mark 1 \(dot\) cannot share a chart with mark 0 \(box\)/)
  assert.throws(bad([{ type: 'waterfall', name: 'w', x: { categories: ['a'] }, y: [1] }, bx()]), /mark 1 \(box\) cannot share a chart with mark 0 \(waterfall\): a waterfall shares a chart only with rules/)
  assert.throws(bad(Array.from({ length: 9 }, (_, j) => bx({ name: `${j}` }))), /at most 8/)
  assert.doesNotThrow(bad([{ type: 'rule', y: 1 }, bx(), bx({ name: 'C', stats: [null, null], samples: undefined })]))
  assert.doesNotThrow(bad([{ type: 'box', name: 'E', x: { categories: [] } }])) // no categories: neither is needed
})

// ---- Candles -------------------------------------------------------------------

const MIN = 60_000
const T0 = Date.UTC(2026, 2, 3, 14, 0)

// candle builds a candle mark from [open, high, low, close] rows, one per x value.
function candle(x, rows, over = {}) {
  const col = (k) => rows.map((r) => (r ? r[k] : null))
  return { type: 'candle', name: 'ACME', x, open: col(0), high: col(1), low: col(2), close: col(3), ...over }
}

// candleGeom reads a candlestick path back: its x centre, body edges and
// wick ends, checking the fixed commands M V M H V H Z M V on the way.
function candleGeom(el) {
  const m = /^M([^,]+),([^V]+)V([^M]+)M([^,]+),([^H]+)H([^V]+)V([^H]+)H([^Z]+)ZM([^,]+),([^V]+)V(.+)$/.exec(el.attrs.d)
  assert.ok(m, `candle path ${el.attrs.d}`)
  const [cx, yHigh, top, x0, top2, x1, bot, x0b, cx2, bot2, yLow] = m.slice(1).map(Number)
  assert.deepEqual([cx2, top2, x0b, bot2], [cx, top, x0, bot])
  return { cx, yHigh, top, x0, x1, bot, yLow, w: x1 - x0 }
}

test('candleState and candleEdges: drawn, missing, out of order; low to high, never stacked', () => {
  const s = {
    xs: [1, 2, 3, 4, 5, 6, null, 8, 9, 10],
    open: [10, 11.5, 10.5, null, 10, 10, 10, NaN, 1e301, 5],
    high: [12, 12.5, 11, 11, 9, 12, 12, 12, 12, 5],
    low: [9.5, 10, 10, 10, 8, 10.5, 9, 9, 9, 5],
    ys: [11.5, 10.5, 10.5, 10.5, 9.5, 11, 11, 11, 11, 5],
  }
  assert.deepEqual(s.xs.map((x, i) => candleState(s, i)), ['drawn', 'drawn', 'drawn', 'none', 'disorder', 'disorder', 'none', 'none', 'none', 'drawn'])
  candleEdges(s)
  assert.deepEqual(s.lo, [9.5, 10, 10, NaN, NaN, NaN, NaN, NaN, NaN, 5])
  assert.deepEqual(s.hi, [12, 12.5, 11, NaN, NaN, NaN, NaN, NaN, NaN, 5])
  const t = { type: 'candle', ...structuredClone(s) }
  stack([t], true) // stack does not apply
  assert.deepEqual([t.lo, t.hi], [s.lo, s.hi])
  assert.equal(chooseMode([{ type: 'candle', xKind: 'time' }]), 'x')
  assert.equal(chooseMode([{ type: 'candle', xKind: 'linear' }, { type: 'line' }]), 'x')
  assert.equal(chooseMode([{ type: 'line' }, { type: 'candle', xKind: 'band' }]), 'band')
})

test('candle drawer on time x: ids, the path, hollow and filled, the width, titles, parts and table', () => {
  // 14:00 up, 14:01 down, 14:02 a doji, 14:03 a missing open, 14:05 out
  // of order: the smallest gap is one minute.
  const times = [0, 1, 2, 3, 5].map((m) => T0 + m * MIN)
  const rows = [[10, 12, 9.5, 11.5], [11.5, 12.5, 10, 10.5], [10.5, 11, 10, 10.5], [null, 11, 10, 10.5], [10, 9, 8, 9.5]]
  const marks = [candle({ times }, rows)]
  const before = structuredClone(marks)
  const f = frame({ id: 'c', title: 'ACME', width: 400, height: 200, marks })
  assert.deepEqual(marks, before) // nothing is written to the input
  assert.deepEqual(specProblems(f), [])
  // The automatic domain: every x value's extent (the out-of-order 14:05
  // counts), widened by half the smallest gap between drawn candles.
  assert.equal(f.root.attrs['data-hp-x'], `time ${times[0] - MIN / 2} ${times[4] + MIN / 2}`)
  assert.ok(f.y0 > 0, `y domain ${f.y0} to ${f.y1}: zero is not forced`)
  const paths = select(f.root, 'g.hp-series > path.hp-candle')
  const key = fnv('ACME')
  // Ids: the key set over every present x value in data order, drawn or not.
  assert.deepEqual(paths.map((p) => p.attrs.id), ['2026-03-03T14:00:00Z', '2026-03-03T14:01:00Z', '2026-03-03T14:02:00Z'].map((k) => `c-b-${key}-${fnv(k)}`))
  assert.deepEqual(paths.map((p) => p.attrs.class), ['hp-candle hp-up', 'hp-candle hp-down', 'hp-candle hp-up'])
  assert.deepEqual(paths.map((p) => p.attrs.fill), ['none', 'currentColor', 'none'])
  assert.ok(paths.every((p) => p.attrs.stroke === 'currentColor' && p.attrs['stroke-width'] === '1'))
  const g = paths.map(candleGeom)
  const gap = f.tips.xs[1] - f.tips.xs[0]
  for (const [j, c] of g.entries()) {
    assert.ok(Math.abs(c.cx - f.tips.xs[j]) < 0.01)
    assert.ok(Math.abs(c.w - Math.min(24, 0.6 * gap)) < 0.02, `body ${c.w} for a ${gap} px gap`)
    const [o, h, l, cl] = rows[j]
    assert.deepEqual([c.yHigh, c.yLow, c.top, c.bot].map((v) => Math.round(v * 10) / 10),
      [h, l, Math.max(o, cl), Math.min(o, cl)].map((v) => Math.round(f.yOf(v) * 10) / 10))
  }
  assert.equal(g[2].top, g[2].bot) // a doji: a body of zero height
  assert.equal(select(f.root, 'path.hp-ohlc').length, 0)
  const values = ['Open 10; High 12; Low 9.5; Close 11.5; Change +1.5', 'Open 11.5; High 12.5; Low 10; Close 10.5; Change −1', 'Open 10.5; High 11; Low 10; Close 10.5; Change 0']
  assert.deepEqual(paths.map((p) => text(select(p, 'title')[0])), values.map((v, j) => `ACME · ${f.tips.rows[j].t}: ${v}`))
  assert.deepEqual([f.tips.mode, f.tips.bw], ['x', 0])
  assert.deepEqual(f.tips.rows.map((r) => [r.k, r.v]), values.map((v, j) => [`2026-03-03T14:0${j}:00Z`, [[1, 'ACME', v]]]))
  assert.deepEqual(select(f.table, 'thead th').map(text), ['Time', 'Open', 'High', 'Low', 'Close', 'Change'])
  assert.deepEqual(joinedCells(f.table), values)
  assert.equal(text(select(f.root, 'desc')[0]),
    `Candlestick chart of ACME. X axis time (UTC) from ${f.tips.rows[0].t} to ${f.tips.rows[2].t}. Y axis ${f.y0} to ${f.y1}. 2 candles closed up (hollow) and 1 down (filled). 1 candle is out of order and not shown.`)
})

test('candle width: at most 24 px, a single candle, OHLC bars below 5 px, overscan included', () => {
  const up = [10, 12, 9, 11]
  const down = [11, 12, 9, 10]
  // Two candles far apart: the 24 px cap.
  const wide = frame({ id: 'w', title: '', width: 400, height: 160, marks: [candle({ times: [T0, T0 + MIN] }, [up, down])] })
  assert.deepEqual(select(wide.root, 'path.hp-candle').map((p) => Math.round(candleGeom(p).w * 100) / 100), [24, 24])
  // One candle: min(24, 0.6 × the plot width).
  for (const width of [400, 60]) {
    const one = frame({ id: 'o', title: '', width, height: 160, marks: [candle({ times: [T0] }, [up])] })
    assert.ok(Math.abs(candleGeom(select(one.root, 'path.hp-candle')[0]).w - Math.min(24, 0.6 * (one.plot.R - one.plot.L))) < 0.02)
  }
  // Sixty one-minute candles in 320 px: under 5 px, so every candle is an
  // OHLC bar, which keeps its direction class.
  const times = Array.from({ length: 60 }, (_, k) => T0 + k * MIN)
  const narrow = frame({ id: 'n', title: '', width: 320, height: 160, marks: [candle({ times }, times.map((t, k) => (k % 3 ? up : down)))] })
  assert.deepEqual(specProblems(narrow), [])
  const bars = select(narrow.root, 'path.hp-candle')
  assert.equal(bars.length, 60)
  assert.ok(bars.every((p) => /^hp-candle hp-ohlc hp-(up|down)$/.test(p.attrs.class) && p.attrs.fill === 'none' && p.attrs['stroke-width'] === '1.5'))
  assert.equal(select(narrow.root, 'path.hp-ohlc.hp-down').length, 20)
  const m = /^M([^,]+),([^V]+)V([^M]+)M([^,]+),([^H]+)H([^M]+)M([^,]+),([^H]+)H(.+)$/.exec(bars[0].attrs.d) // M V M H M H
  assert.ok(m, bars[0].attrs.d)
  const [cx, yHigh, yLow, xo, yOpen, xo2, cx3, yClose, xc] = m.slice(1).map(Number)
  assert.deepEqual([xo, xo2, cx3, xc].map((v) => Math.round((v - cx) * 100) / 100), [-3, 0, 0, 3]) // ticks 3 px left at the open, right at the close
  assert.deepEqual([yHigh, yLow, yOpen, yClose].map((v) => Math.round(v * 10) / 10), down.slice(1, 3).concat([down[0], down[3]]).map((v) => Math.round(narrow.yOf(v) * 10) / 10))
  assert.match(text(select(narrow.root, 'desc')[0]), / 40 candles closed up and 20 down, drawn as OHLC bars\.$/)
  // Overscan: a candle before the window is drawn (clipped) with no row,
  // and its gap still sets the width; the description counts the window.
  const over = frame({ id: 'v', title: '', width: 400, height: 160, x: { timeDomain: [T0 + 10 * MIN, T0 + 20 * MIN] },
    marks: [candle({ times: [T0 + 9 * MIN, T0 + 10 * MIN, T0 + 20 * MIN] }, [down, up, up])] })
  assert.deepEqual(specProblems(over), [])
  assert.equal(select(over.root, 'path.hp-candle').length, 3)
  assert.deepEqual(over.tips.rows.map((r) => r.k), ['2026-03-03T14:10:00Z', '2026-03-03T14:20:00Z'])
  const ow = select(over.root, 'path.hp-candle').map((p) => candleGeom(p).w)
  assert.ok(Math.abs(ow[0] - 0.6 * (over.plot.R - over.plot.L) / 10) < 0.02, `${ow[0]}`)
  assert.match(text(select(over.root, 'desc')[0]), / 2 candles closed up \(hollow\) and 0 down \(filled\)\.$/)
})

test('candles on linear x and on categories: number keys in mode x, mode band', () => {
  const lin = frame({ id: 'l', title: '', width: 320, height: 160, marks: [candle({ floats: [1, 2, 4] }, [[1, 2, 0.5, 1.5], [2, 3, 1, 1], null])] })
  assert.deepEqual(specProblems(lin), []) // includes the linear keys mapping through data-hp-x
  assert.deepEqual([lin.tips.mode, lin.tips.rows.map((r) => r.k)], ['x', ['1', '2']])
  assert.deepEqual(select(lin.root, 'path.hp-candle').map((p) => p.attrs.id), ['1', '2'].map((k) => `l-b-${fnv('ACME')}-${fnv(k)}`))
  assert.deepEqual(lin.tips.rows.map((r) => r.v[0][2]), ['Open 1; High 2; Low 0.5; Close 1.5; Change +0.5', 'Open 2; High 3; Low 1; Close 1; Change −1'])
  const cats = ['Mon', 'Tue', 'Wed']
  for (const width of [400, 100]) {
    const band = frame({ id: 'b', title: '', width, height: 160, marks: [candle({ categories: cats }, [[1, 2, 0.5, 1.5], null, [2, 3, 1, 1]])] })
    assert.deepEqual(specProblems(band), [])
    assert.deepEqual([band.tips.mode, band.root.attrs['data-hp-x'], select(band.root, 'rect.hp-band-hl').length], ['band', 'band', 1])
    assert.deepEqual(band.tips.rows.map((r) => [r.k, r.v[0][2]]), [['Mon', 'Open 1; High 2; Low 0.5; Close 1.5; Change +0.5'], ['Tue', '–'], ['Wed', 'Open 2; High 3; Low 1; Close 1; Change −1']])
    const paths = select(band.root, 'path.hp-candle')
    assert.deepEqual(paths.map((p) => p.attrs.id), ['Mon', 'Wed'].map((c) => `b-b-${fnv('ACME')}-${fnv(c)}`))
    assert.deepEqual(paths.map((p) => Math.round(candleGeom(p).cx * 100) / 100), [band.tips.xs[0], band.tips.xs[2]])
    for (const p of paths) assert.ok(Math.abs(candleGeom(p).w - Math.min(24, band.tips.bw * 0.72 - 2)) < 0.02) // one bar's width, at most 24 px
    assert.deepEqual(joinedCells(band.table), ['Open 1; High 2; Low 0.5; Close 1.5; Change +0.5', '–', 'Open 2; High 3; Low 1; Close 1; Change −1'])
    assert.equal(select(band.table, 'td > span.hp-sr').length, 5) // the missing candle's five part cells
  }
})

test('a candle with a moving average: a legend, part columns beside a plain column', () => {
  const times = [0, 1, 2].map((m) => T0 + m * MIN)
  const f = frame({ id: 'm', title: 'ACME', width: 400, height: 200, marks: [
    { type: 'line', name: 'MA', x: { times }, y: [10.5, 11, 11.25] },
    candle({ times }, [[10, 12, 9.5, 11.5], null, [10.5, 11, 10, 10.5]]),
    { type: 'rule', y: 12.25, label: 'target' },
  ] })
  assert.deepEqual(specProblems(f), [])
  // The legend: the line's swatch, then the candle's encoding in place of
  // its name, a hollow Up key and a filled Down key in its colour.
  const items = select(f.root, 'g.hp-legend > g.hp-legend-item')
  assert.deepEqual(items.map((g) => text(select(g, 'text.hp-legend-label')[0])), ['MA', 'Up', 'Down'])
  const legendKeys = items.map((g) => select(g, 'rect.hp-key')[0].attrs)
  assert.deepEqual(legendKeys.map((a) => a.class), ['hp-key hp-s1', 'hp-key hp-s2 hp-up', 'hp-key hp-s2 hp-down'])
  assert.deepEqual(legendKeys.map((a) => [a.width, a.height, a.rx, a.fill, a.stroke, a['stroke-width']]), [
    ['10', '10', '2', 'currentColor', undefined, undefined],
    ['8.5', '8.5', '1.5', 'none', 'currentColor', '1.5'],
    ['10', '10', '2', 'currentColor', undefined, undefined],
  ])
  assert.deepEqual([Number(legendKeys[1].x) - Number(legendKeys[2].x) < 0, legendKeys[1].y], [true, '4.75']) // inset by half the stroke
  // A lone candle has no legend, as one series never has.
  const lone = frame({ id: 'n', title: 'ACME', width: 400, height: 200, marks: [candle({ times }, [[10, 12, 9.5, 11.5], null, [10.5, 11, 10, 10.5]])] })
  assert.equal(select(lone.root, 'g.hp-legend').length, 0)
  assert.equal(f.tips.mode, 'x')
  assert.deepEqual(f.tips.rows.map((r) => r.v.map((e) => e[2])), [
    ['10.5', 'Open 10; High 12; Low 9.5; Close 11.5; Change +1.5'], ['11', '–'], ['11.3', 'Open 10.5; High 11; Low 10; Close 10.5; Change 0'],
  ])
  assert.equal(select(f.table, 'thead > tr').length, 1)
  assert.deepEqual(select(f.table, 'thead th').map(text), ['Time', 'MA', 'Open', 'High', 'Low', 'Close', 'Change'])
  const labels = select(f.table, 'thead th[data-hp-part]').map((th) => th.attrs['data-hp-part'])
  select(f.table, 'tbody > tr').forEach((tr, j) => {
    const [plain, ...partCells] = select(tr, 'td')
    assert.equal(text(plain), f.tips.rows[j].v[0][2])
    const parts = partCells.map((td, k) => (select(td, 'span.hp-sr').length ? null : `${labels[k]} ${text(td)}`)).filter(Boolean)
    assert.equal(parts.length ? parts.join('; ') : '–', f.tips.rows[j].v[1][2])
  })
  assert.match(text(select(f.root, 'desc')[0]), /^Candlestick chart of MA, ACME\. X axis time \(UTC\) from .* 2 candles closed up \(hollow\) and 0 down \(filled\)\.$/)
  assert.equal(select(f.root, 'line.hp-rule').length, 1)
})

test('candle x edges: an automatic domain widened by half the smallest gap between drawn candles, a fixed one as given', () => {
  const up = [10, 12, 9, 11]
  const H = 60 * MIN
  const DAY = 24 * H
  const chart = (x, marks, axis) => frame({ id: 'p', title: '', width: 320, height: 160, ...(axis ? { x: axis } : {}), marks })
  const domain = (f) => f.root.attrs['data-hp-x'].split(' ').slice(1).map(Number)
  // whole says every body lies inside the plot.
  const whole = (f) => select(f.root, 'path.hp-candle').every((p) => {
    const g = candleGeom(p)
    return g.x0 >= f.plot.L - 0.01 && g.x1 <= f.plot.R + 0.01
  })
  const at = (mins, rows = mins.map(() => up)) => candle({ times: mins.map((m) => T0 + m * MIN) }, rows)
  const cases = [
    // [name, marks, x axis, want domain in minutes from T0 (or ms when abs), whole bodies]
    ['even gaps', [at([0, 10, 20])], null, [-5, 25], true],
    ['irregular, unsorted', [at([20, 0, 5])], null, [-2.5, 22.5], true],
    ['a gap beside a candle not drawn: its x counts toward the extent, not the gap', [at([0, 10, 20, 21], [up, up, up, null])], null, [-5, 26], true],
    ['out of order counts as not drawn', [at([0, 1, 10], [up, [10, 9, 9, 11], up])], null, [-5, 15], true],
    ['a line past the candles: the whole extent is widened', [{ type: 'line', name: 'MA', x: { times: [0, 40].map((m) => T0 + m * MIN) }, y: [10, 11] }, at([10, 20])], null, [-5, 45], true],
    ['one candle: widened as any single value', [at([0])], null, [-0.5, 0.5], true],
    ['one drawn candle: no gap, no padding', [at([0, 10], [up, null])], null, [0, 10], false],
    ['a fixed time domain is used as given', [at([0, 10, 20])], { timeDomain: [T0, T0 + 20 * MIN] }, [0, 20], false],
  ]
  for (const [name, marks, axis, want, bodies] of cases) {
    const f = chart(null, marks, axis)
    assert.deepEqual(specProblems(f), [], name)
    assert.deepEqual(domain(f).map((t) => (t - T0) / MIN), want, name)
    assert.equal(whole(f), bodies, name)
  }
  // Exact, never rounded: a 3 ms gap pads by 1.5 ms.
  assert.deepEqual(domain(chart(null, [candle({ times: [T0, T0 + 3] }, [up, up])])), [T0 - 1.5, T0 + 4.5])
  // Within years 1 to 9999 UTC.
  const Y1 = -62_135_596_800_000
  const END = 253_402_300_800_000 // 10000-01-01T00:00:00Z, the float64 ms of 9999-12-31T23:59:59.999999999Z
  assert.deepEqual(domain(chart(null, [candle({ times: [Y1 + DAY, Y1 + 5 * DAY] }, [up, up])])), [Y1, Y1 + 7 * DAY])
  assert.deepEqual(domain(chart(null, [candle({ times: [END - 5 * DAY, END - DAY] }, [up, up])])), [END - 7 * DAY, END])

  // Linear: the nice domain (a line's, at the same x and over the same y
  // range, so the plot is as wide), extended only where it falls short of
  // half the smallest gap past the extent.
  const lineAt = (xs) => ({ type: 'line', name: 'l', x: { floats: [...xs, xs[0]] }, y: [...xs.map(() => 9), 12] })
  for (const xs of [[0, 1, 10], [1, 2, 3], [0, 10, 20], [-0.4, 0.4, 7], [-1e300, 0, 1e300], [2.5, 7.5]]) {
    const rows = xs.map(() => up)
    const nice = domain(chart(null, [lineAt(xs)]))
    const sorted = [...xs].sort((a, b) => a - b)
    const pad = Math.min(...sorted.slice(1).map((v, k) => v - sorted[k])) / 2
    const f = chart(null, [candle({ floats: xs }, rows)])
    assert.deepEqual(specProblems(f), [], `${xs}`)
    assert.deepEqual(domain(f), [Math.min(nice[0], sorted[0] - pad), Math.max(nice[1], sorted.at(-1) + pad)], `${xs}`)
    assert.ok(whole(f), `${xs}`)
  }
  // A fixed linear domain is used as given; one candle is widened as any value.
  assert.deepEqual(domain(chart(null, [candle({ floats: [0, 1, 2] }, [up, up, up])], { domain: [0, 2] })), [0, 2])
  assert.deepEqual(domain(chart(null, [candle({ floats: [5] }, [up])])), domain(chart(null, [lineAt([5])])))
  // Categories are unaffected.
  const band = chart(null, [candle({ categories: ['a', 'b'] }, [up, up])])
  assert.equal(band.root.attrs['data-hp-x'], 'band')
  assert.ok(whole(band))
})

test('candle values: cents, negatives, a unit, a custom format, a change beyond 1e300 or too small to show', () => {
  const value = (row, y = {}) => frame({ id: 'v', title: '', width: 320, height: 160, y, marks: [candle({ times: [T0] }, [row])] }).tips.rows[0].v[0][2]
  assert.equal(value([10.1, 10.5, 10, 10.25]), 'Open 10.1; High 10.5; Low 10; Close 10.25; Change +0.15')
  assert.equal(value([-2, -1, -3, -1.5]), 'Open −2; High −1; Low −3; Close −1.5; Change +0.5')
  assert.equal(value([10, 12, 9, 11], { unit: ' USD' }), 'Open 10 USD; High 12 USD; Low 9 USD; Close 11 USD; Change +1 USD')
  assert.equal(value([10, 12, 9, 9.5], { format: (v) => `$${v}` }), 'Open $10; High $12; Low $9; Close $9.5; Change $-0.5') // a custom format is used as is
  assert.equal(value([10, 12, 9, 11], { format: (v) => `$${v}` }).split('; ').at(-1), 'Change +$1')
  assert.equal(value([-1e300, 1e300, -1e300, 1e300]), 'Open −1e+300; High 1e+300; Low −1e+300; Close 1e+300') // the change is missing
  assert.equal(value([1, 2, 0, 1 + 1e-10], { unit: ' USD' }).split('; ').at(-1), 'Change 0 USD')
  assert.equal(value([5, 5, 5, 5]), 'Open 5; High 5; Low 5; Close 5; Change 0') // flat: drawn
})

test('candle: no data, and no x values', () => {
  const f = frame({ id: 'e', title: '', width: 320, height: 160, marks: [candle({ times: [T0, T0 + MIN] }, [null, [10, 9, 8, 9.5]])] })
  assert.deepEqual(specProblems(f), [])
  assert.equal(select(f.root, 'path.hp-candle').length, 0)
  assert.equal(select(f.root, 'text.hp-empty').length, 1)
  assert.equal(f.tips.rows.length, 0)
  assert.match(text(select(f.root, 'desc')[0]), /^Candlestick chart of ACME\. .* 1 candle is out of order and not shown\.$/)
  const empty = frame({ id: 'e0', title: '', width: 320, height: 160, marks: [{ type: 'candle', name: 'E', x: { times: [] } }] })
  assert.deepEqual([empty.tips.mode, empty.tips.rows.length, select(empty.root, 'text.hp-empty').length], ['x', 0, 1])
  // A time no row key can write is a missing x value, not an error.
  const far = frame({ id: 'e1', title: '', width: 320, height: 160, marks: [candle({ times: [T0, 1e300] }, [[1, 2, 0, 1], [1, 2, 0, 1]])] })
  assert.equal(select(far.root, 'path.hp-candle').length, 1)
})

test('candle: structure errors, as in Go', () => {
  const bad = (marks) => () => render({ id: 'x', title: '', marks })
  const times = [T0, T0 + MIN]
  const cd = (over) => candle({ times }, [[1, 2, 0, 1], [1, 2, 0, 1]], over)
  assert.throws(bad([cd({ open: [1] })]), /mark 0 \(candle\): open has 1 values but x has 2/)
  assert.throws(bad([cd({ low: [1, 2, 3] })]), /mark 0 \(candle\): low has 3 values but x has 2/)
  assert.throws(bad([cd({ close: undefined })]), /mark 0 \(candle\): close has 0 values but x has 2/)
  assert.throws(bad([cd({ x: { times: [T0, T0] } })]), /mark 0 \(candle\): x value 2026-03-03T14:00:00Z appears more than once/)
  assert.throws(bad([cd({ x: { floats: [0, -0] } })]), /mark 0 \(candle\): x value 0 appears more than once/)
  assert.throws(bad([cd({ x: { categories: ['a', 'a'] } })]), /mark 0 \(candle\) lists a category twice/)
  assert.doesNotThrow(bad([cd({ x: { times: [null, NaN] } })])) // missing x values do not repeat
  assert.throws(bad([cd(), cd({ name: 'B' })]), /mark 1 \(candle\): a chart holds at most one candle/)
  assert.throws(bad([cd(), { type: 'dot', name: 'd', x: { times }, y: [1, 2] }]), /mark 1 \(dot\) cannot share a chart with mark 0 \(candle\): a candle shares a chart only with lines and rules/)
  assert.throws(bad([{ type: 'area', name: 'a', x: { times }, y: [1, 2] }, cd()]), /mark 1 \(candle\) cannot share a chart with mark 0 \(area\)/)
  assert.throws(bad([{ type: 'bar', name: 'b', x: { categories: ['a', 'b'] }, y: [1, 2] }, cd({ x: { categories: ['a', 'b'] } })]), /mark 1 \(candle\) cannot share a chart with mark 0 \(bar\)/)
  assert.throws(bad([cd(), { type: 'line', name: 'l', x: { floats: [1] }, y: [1] }]), /mark 1 has linear x values but mark 0 has time/)
  // A candle on categories sets the chart's x kind even with none, as a bar does.
  assert.throws(bad([{ type: 'candle', name: 'c', x: { categories: [] } }, { type: 'line', name: 'l', x: { times }, y: [1, 2] }]), /mark 1 has time x values but mark 0 has band/)
  assert.throws(bad([{ type: 'candle', x: { times: [] }, open: [1] }]), /mark 0 \(candle\): open has 1 values but x has 0/)
  assert.doesNotThrow(bad([{ type: 'rule', y: 1 }, { type: 'line', name: 'l', x: { times }, y: [1, 2] }, cd()]))
  // Frozen input renders: nothing is written to it.
  const frozen = cd()
  for (const k of ['open', 'high', 'low', 'close']) Object.freeze(frozen[k])
  Object.freeze(frozen.x.times)
  assert.doesNotThrow(bad([Object.freeze(frozen)]))
})

// ---- Author classes (spec §3.3) ------------------------------------------------

test('class: on series groups, legend keys and end dots, after the hp-* classes', () => {
  const times = [0, 1, 2].map((m) => T0 + m * MIN)
  const chart = (a, b) => ({ id: 'c', title: '', width: 400, height: 200, marks: [
    { type: 'line', name: 'Toronto', x: { times }, y: [1, 2, 3], ...a },
    { type: 'area', name: 'Boston', x: { times }, y: [2, 1, 2], ...b },
    { type: 'rule', y: 2.5, label: 'target', class: 'ignored' },
  ] })
  const f = frame(chart({ class: 'team-tor' }, { class: '  team-bos   rival ' }))
  assert.deepEqual(specProblems(f), [])
  assert.deepEqual(select(f.root, 'g.hp-series').map((g) => g.attrs.class), ['hp-series hp-s1 team-tor', 'hp-series hp-s2 team-bos rival'])
  assert.deepEqual(select(f.root, 'rect.hp-key').map((k) => k.attrs.class), ['hp-key hp-s1 team-tor', 'hp-key hp-s2 team-bos rival'])
  assert.deepEqual(select(f.root, 'circle.hp-end').map((c) => c.attrs.class), ['hp-end hp-s1 team-tor', 'hp-end hp-s2 team-bos rival'])
  // Labels are muted text, not the series' colour: no author class.
  assert.ok(elements(f.root).every((el) => !/team|rival|ignored/.test(el.attrs?.class ?? '') ||
    /^hp-(series|key|end) hp-s\d /.test(el.attrs.class)))
  // The hover JSON and the table carry slots, not classes.
  assert.ok(!f.tips.rows.some((r) => JSON.stringify(r).includes('team')))
  assert.ok(!elements(f.table).some((el) => /team/.test(el.attrs?.class ?? '')))
  // The id key leaves the class out; none, '' and spaces only are no class, byte for byte.
  const plain = render(chart({}, {})).svg
  assert.deepEqual(select(parseXml(plain), 'g.hp-series').map((g) => g.attrs.id), select(f.root, 'g.hp-series').map((g) => g.attrs.id))
  for (const [a, b] of [[{ class: '' }, { class: '   ' }], [{ class: null }, {}]]) assert.equal(render(chart(a, b)).svg, plain)
})

test('class: every data mark kind; a candle\'s Up and Down keys; a lone waterfall has no keys', () => {
  const cats = ['a', 'b']
  const times = [T0, T0 + MIN]
  const cases = [
    [{ type: 'bar', name: 'B', x: { categories: cats }, y: [1, 2] }, { type: 'bar', name: 'C', x: { categories: cats }, y: [2, 1] }],
    [{ type: 'dot', name: 'D', x: { floats: [1, 2] }, y: [1, 2], labels: ['p', 'q'] }, { type: 'dot', name: 'E', x: { floats: [1, 3] }, y: [2, 1] }],
    [{ type: 'box', name: 'X', x: { categories: cats }, stats: [[1, 2, 3, 4, 5], [2, 3, 4, 5, 6]] }, { type: 'box', name: 'Y', x: { categories: cats }, stats: [[1, 2, 3, 4, 5], null] }],
    [{ type: 'waterfall', name: 'W', x: { categories: cats }, y: [5, -2], totals: [true, false] }],
    [{ type: 'line', name: 'MA', x: { times }, y: [1.5, 1] }, candle({ times }, [[1, 2, 0.5, 1.5], [1.5, 2, 0.5, 1]])],
  ]
  for (const marks of cases) {
    const f = frame({ id: 'k', title: '', width: 400, height: 200, marks: marks.map((m, j) => ({ ...m, class: `css-${j}` })) })
    assert.deepEqual(specProblems(f), [], marks[0].type)
    assert.deepEqual(select(f.root, 'g.hp-series').map((g) => g.attrs.class), marks.map((m, j) => `hp-series hp-s${j + 1} css-${j}`))
    const keys = select(f.root, 'rect.hp-key').map((k) => k.attrs.class)
    const want = marks.length < 2 ? [] : marks.flatMap((m, j) => (m.type === 'candle'
      ? [`hp-key hp-s${j + 1} hp-up css-${j}`, `hp-key hp-s${j + 1} hp-down css-${j}`]
      : [`hp-key hp-s${j + 1} css-${j}`]))
    assert.deepEqual(keys, want, marks[0].type)
    // Marks inside a group inherit; dot labels stay muted.
    assert.ok(select(f.root, '.hp-label').every((el) => !/css-/.test(el.attrs.class)))
    assert.ok(select(f.root, 'g.hp-series *').every((el) => !/css-/.test(el.attrs.class ?? '')))
  }
})

test('class: names are validated as in Go', () => {
  const bad = (cls, name = 'Toronto') => () => render({ id: 'x', title: '', marks: [
    { type: 'line', name: 'Boston', x: { times: [T0] }, y: [1] },
    { type: 'line', name, x: { times: [T0] }, y: [1], class: cls },
  ] })
  assert.throws(bad('pd-team tor!'), /^RangeError: render: mark 1 \(line "Toronto"\): class "pd-team tor!" has an invalid name "tor!": use ASCII letters, digits, '-' and '_', starting with a letter$/)
  for (const n of ['1st', '-a', '_a', 'a.b', 'café', 'a\tb', 'a\nb']) assert.throws(bad(n), /has an invalid name/, n)
  for (const n of ['hp', 'HP', 'hp-s3', 'HP-x', 'Hp-']) {
    assert.throws(bad(`ok ${n}`), new RegExp(`^RangeError: render: mark 1 \\(line "Toronto"\\): class name "${n}" is reserved \\(hp and hp-\\* are hyperplot's\\)$`), n)
  }
  assert.throws(bad('a'.repeat(65)), /^RangeError: render: mark 1 \(line "Toronto"\): class name "a{65}" is longer than 64 bytes$/)
  assert.throws(bad('hp!', ''), /^RangeError: render: mark 1 \(line\): class "hp!" has an invalid name "hp!"/)
  assert.throws(bad(['a']), /mark 1 \(line "Toronto"\): class must be a string/)
  for (const n of ['a'.repeat(64), 'A_b-9', 'hpx', 'hp_s1', 'x-hp-s1']) assert.doesNotThrow(bad(n), n)
})

// ---- Annotations: rulex, spanx, spany -----------------------------------------

// game is Puckdelta's chart: a 65-minute game on floats with a fixed
// domain, period rules, power plays and overtime shaded, and a rule past
// the end of the domain.
function game(over = {}) {
  return {
    id: 'g', title: 'Game', width: 240, height: 120, x: { domain: [0, 65] },
    marks: [
      { type: 'line', name: 'Shots', x: { floats: [0, 10, 20, 31, 40, 47, 60, 65] }, y: [0, 6, 10, 15, 20, 24, 30, 33] },
      { type: 'rulex', x: { floats: [20, 40, 60, 70] }, labels: ['2nd', '3rd', 'OT', 'far'], class: 'period' },
      { type: 'spanx', from: { floats: [4.2, 31, 46] }, to: { floats: [6.2, 33, 47.3] }, class: 'pp-edm' },
      { type: 'spanx', from: { floats: [32.1] }, to: { floats: [34.1] }, class: 'pp-tor' },
      { type: 'spanx', from: { floats: [60] }, to: { floats: [65] } },
      ...(over.marks ?? []),
    ],
  }
}

// spanGeom reads a span path back as [x0, y0, x1, y1], checking its fixed
// commands M H V H Z on the way.
function spanGeom(el) {
  const m = /^M([-\d.e]+),([-\d.e]+)H([-\d.e]+)V([-\d.e]+)H([-\d.e]+)Z$/.exec(el.attrs.d)
  assert.ok(m, el.attrs.d)
  assert.equal(m[5], m[1])
  return [m[1], m[2], m[3], m[4]].map(Number)
}

test('annotations: g.hp-annot after the grid and before the marks, clipped, with no transform', () => {
  const f = frame(game())
  assert.deepEqual(specProblems(f), [])
  const order = f.root.children.map((el) => el.attrs.class ?? el.name)
  assert.deepEqual(order.slice(order.indexOf('hp-grid'), order.indexOf('hp-grid') + 3), ['hp-grid', 'hp-annot', 'hp-marks'])
  const [g] = select(f.root, 'g.hp-annot')
  assert.equal(g.attrs['clip-path'], 'url(#g-clip)')
  assert.equal(g.attrs['aria-hidden'], 'true')
  assert.ok(select(f.root, 'g.hp-annot *').every((el) => !('transform' in el.attrs)))
  // Annotations are not data: no rows, no columns, no series.
  assert.deepEqual(f.tips.rows.map((r) => r.k), ['0', '10', '20', '31', '40', '47', '60', '65'])
  assert.equal(select(f.root, 'g.hp-series').length, 1)
  // Rules, spans, labels; the author class on the drawn elements only.
  assert.deepEqual(select(f.root, 'line.hp-rule-x').map((el) => el.attrs.class), new Array(4).fill('hp-rule hp-rule-x hp-xa period'))
  assert.deepEqual(select(f.root, 'path.hp-span').map((el) => el.attrs.class),
    ['hp-span hp-xa pp-edm', 'hp-span hp-xa pp-edm', 'hp-span hp-xa pp-edm', 'hp-span hp-xa pp-tor', 'hp-span hp-xa'])
  assert.deepEqual(select(f.root, 'g.hp-labels > text.hp-rule-label').map((el) => [el.attrs.class, text(el)]),
    [['hp-label hp-rule-label hp-xa', '2nd'], ['hp-label hp-rule-label hp-xa', '3rd'], ['hp-label hp-rule-label hp-xa', 'OT']])
})

test('annotations: ids over the key texts, de-duplicated as a key set, without the class', () => {
  const f = frame(game())
  const want = ['rulex:20:2nd', 'rulex:40:3rd', 'rulex:60:OT', 'rulex:70:far', 'spanx:4.2/6.2:', 'spanx:31/33:', 'spanx:46/47.3:', 'spanx:32.1/34.1:', 'spanx:60/65:']
  assert.deepEqual(select(f.root, 'g.hp-annot > *').map((el) => el.attrs.id), want.map((t) => `g-a-${fnv(t)}`))
  assert.deepEqual(select(f.root, 'text.hp-rule-label').map((el) => el.attrs.id), want.slice(0, 3).map((t) => `g-a-${fnv(t)}-l`))
  // The same rule twice: the second key is the text's with #1 (spec §4.1).
  const twice = frame({ id: 'd', title: '', marks: [
    { type: 'line', name: 'a', x: { floats: [0, 10] }, y: [1, 2] },
    { type: 'rulex', x: { floats: [5, 5] } },
    { type: 'spany', from: 1, to: 1.5 },
    { type: 'spany', from: 1, to: 1.5, class: 'other' },
  ] })
  assert.deepEqual(specProblems(twice), [])
  assert.deepEqual(select(twice.root, 'g.hp-annot > *').map((el) => el.attrs.id),
    ['rulex:5:', 'rulex:5:#1', 'spany:1/1.5:', 'spany:1/1.5:#1'].map((t) => `d-a-${fnv(t)}`))
  // No class, '' and spaces only are byte-identical; a class leaves the ids alone.
  const strip = (c) => ({ ...c, marks: c.marks.map(({ class: _, ...m }) => m) })
  const plain = render(strip(game())).svg
  for (const cls of ['', '   ', null]) assert.equal(render({ ...game(), marks: strip(game()).marks.map((m) => ({ ...m, class: cls })) }).svg, plain)
  const ids = (svg) => select(parseXml(svg), 'g.hp-annot > *').map((el) => el.attrs.id)
  assert.deepEqual(ids(plain), ids(f.svg))
})

test('annotations: rules on a half pixel, an edge rule inside the clip with its label flipped, one outside a fixed domain clipped and unlabelled', () => {
  const f = frame(game())
  const { L, R } = f.plot
  const at = (v) => L + (v / 65) * (R - L)
  const rules = select(f.root, 'line.hp-rule-x')
  rules.forEach((el) => {
    assert.equal(el.attrs.x1, el.attrs.x2)
    assert.equal(Number(el.attrs.x1) % 1, 0.5)
    assert.deepEqual([el.attrs.y1, el.attrs.y2].map(Number), [f.plot.T, f.plot.B])
  })
  const xs = rules.map((el) => Number(el.attrs.x1))
  for (const [j, v] of [20, 40, 60].entries()) assert.ok(Math.abs(xs[j] - at(v)) <= 1, `${v}: ${xs[j]}`)
  assert.ok(xs[3] > R + 6, 'the rule at 70 is emitted beyond the clip') // the clip cuts it
  // On the domain's end: drawn inside the plot, the label to its left.
  const edge = frame({ id: 'e', title: '', width: 240, height: 120, x: { domain: [0, 60] }, marks: [
    { type: 'line', name: 'a', x: { floats: [0, 60] }, y: [0, 1] },
    { type: 'rulex', x: { floats: [0, 60] }, labels: ['start', 'end'] },
  ] })
  // On the half pixel nearest the edge, inside the clip.
  const [r0, r1] = select(edge.root, 'line.hp-rule-x').map((el) => Number(el.attrs.x1))
  assert.ok(Math.abs(r0 - edge.plot.L) <= 1, `${r0}`)
  assert.ok(Math.abs(r1 - edge.plot.R) <= 1, `${r1}`)
  const labels = select(edge.root, 'text.hp-rule-label')
  assert.deepEqual(labels.map((el) => [text(el), el.attrs['text-anchor']]), [['start', 'start'], ['end', 'end']])
  assert.ok(Number(labels[1].attrs.x) < r1)
  // The description names only what is inside the domain.
  const desc = text(select(f.root, 'desc')[0])
  assert.match(desc, / Marked: 2nd at 20; 3rd at 40; OT at 60\. Shaded: from 4\.2 to 6\.2; from 31 to 33; from 46 to 47\.3; from 32\.1 to 34\.1; from 60 to 65\.$/)
  assert.ok(!desc.includes('far'))
})

test('annotations: spans at least 1 px wide from x(from), to the plot edge, overlapping ones each drawn, reversed ones not', () => {
  const f = frame(game({ marks: [{ type: 'spanx', from: { floats: [10, 50, 30, null, 1] }, to: { floats: [10, 50.01, 20, 3, Infinity] } }] }))
  const { L, R, T, B } = f.plot
  const at = (v) => L + (v / 65) * (R - L)
  const spans = select(f.root, 'path.hp-span').map(spanGeom)
  assert.equal(spans.length, 7) // the reversed 30–20 and the two with a missing end are not drawn
  for (const [x0, y0, x1, y1] of spans) {
    assert.ok(x1 - x0 >= 0.99, `${x0} ${x1}`)
    assert.deepEqual([y0, y1], [T, B])
  }
  const short = spans[2] // 46 to 47.3: about 4 px
  assert.ok(Math.abs(short[0] - at(46)) < 0.01 && Math.abs(short[2] - at(47.3)) < 0.01)
  assert.ok(Math.abs(spans[4][2] - R) < 0.01, 'the span to the domain end reaches the plot edge')
  // The overlapping pp-edm and pp-tor ranges are both there.
  assert.ok(spans[1][2] > spans[3][0] && spans[3][0] > spans[1][0])
  // Equal ends and a sliver are 1 px wide, from x(from).
  for (const [s, v] of [[spans[5], 10], [spans[6], 50]]) {
    assert.ok(Math.abs(s[0] - at(v)) < 0.01)
    assert.ok(Math.abs(s[2] - s[0] - 1) < 0.02, `${s}`)
  }
  assert.deepEqual(specProblems(f), [])
})

test('annotations: span labels inside their left edge, greedy in mark order, dropped when they do not fit', () => {
  const f = frame({ id: 'l', title: '', width: 400, height: 160, x: { domain: [0, 100] }, marks: [
    { type: 'line', name: 'a', x: { floats: [0, 100] }, y: [0, 1] },
    { type: 'rulex', x: { floats: [50, 52, 62] }, labels: ['first', 'second', 'third'] },
    { type: 'spanx', from: { floats: [-20, 70, 82, 99, 90] }, to: { floats: [10, 80, 95, 100, 91] }, labels: ['early', '', 'mid', 'late', 'narrow'] },
  ] })
  const { L, R, T } = f.plot
  const at = (v) => L + (v / 100) * (R - L)
  const labels = select(f.root, 'text.hp-rule-label')
  // second meets first on the right and flips left; third goes right of
  // its rule; early would start before the plot, late would leave it,
  // narrow does not fit inside its range, and the empty label is none.
  assert.deepEqual(labels.map(text), ['first', 'second', 'third', 'mid'])
  assert.deepEqual(labels.map((el) => el.attrs['text-anchor']), ['start', 'end', 'start', 'start'])
  for (const el of labels) assert.equal(Number(el.attrs.y), T + 12)
  const mid = labels[3]
  assert.equal(mid.attrs['text-anchor'], 'start')
  assert.ok(Math.abs(Number(mid.attrs.x) - (at(82) + 4)) < 0.01, 'inside the span, from its left edge')
  assert.ok(labels.every((el) => Number(el.attrs.x) <= R))
  // A span whose from is just before the domain is labelled when its label
  // still starts inside the plot, as in Go: the test is the label's box,
  // not whether from is in the domain.
  const pre = frame({ id: 'p', title: '', x: { domain: [0, 10] }, marks: [
    { type: 'line', name: 'a', x: { floats: [0, 10] }, y: [0, 1] },
    { type: 'spanx', from: { floats: [-0.05, 3] }, to: { floats: [2, 6] }, labels: ['Pre', 'Mid'] },
  ] })
  assert.deepEqual(select(pre.root, 'text.hp-rule-label').map(text), ['Pre', 'Mid'])
})

test('annotations: they join an automatic domain; a fixed one is kept', () => {
  const auto = frame({ id: 'a', title: '', marks: [
    { type: 'line', name: 'a', x: { floats: [10, 20] }, y: [5, 6] },
    { type: 'rulex', x: { floats: [0] } },
    { type: 'spanx', from: { floats: [15, 40] }, to: { floats: [30, 35] } }, // 40–35 is reversed: no extent
    { type: 'spany', from: 7, to: 9 },
    { type: 'spany', from: 100, to: -100 }, // reversed: no extent
  ] })
  assert.equal(auto.root.attrs['data-hp-x'], 'linear 0 30')
  assert.deepEqual([auto.y0, auto.y1], [5, 9])
  const times = frame({ id: 't', title: '', marks: [
    { type: 'line', name: 'a', x: { times: [T0, T0 + MIN] }, y: [1, 2] },
    { type: 'rulex', x: { times: [T0 + 3 * MIN] } },
  ] })
  assert.equal(times.root.attrs['data-hp-x'], `time ${T0} ${T0 + 3 * MIN}`)
  const fixed = frame({ id: 'f', title: '', x: { domain: [10, 20] }, y: { domain: [0, 10] }, marks: [
    { type: 'line', name: 'a', x: { floats: [10, 20] }, y: [5, 6] },
    { type: 'rulex', x: { floats: [0, 30] }, labels: ['a', 'b'] },
    { type: 'spany', from: 20, to: 30, labels: ['high'] },
  ] })
  assert.equal(fixed.root.attrs['data-hp-x'], 'linear 10 20')
  assert.equal(fixed.root.attrs['data-hp-y'], 'linear 0 10')
  // Emitted and clipped, with no label and no description.
  assert.equal(select(fixed.root, 'g.hp-annot > *').length, 3)
  assert.equal(select(fixed.root, 'text.hp-rule-label').length, 0)
  assert.ok(!/Marked|Shaded/.test(text(select(fixed.root, 'desc')[0])))
  // A y span outside a fixed y domain is drawn there too; the clip cuts it.
  const [, y0, , y1] = spanGeom(select(fixed.root, 'path.hp-span')[0])
  assert.ok(y0 < y1 && y1 < fixed.plot.T, `${y0} ${y1}`)
})

test('annotations: a y span across the plot at its values, labelled at its right end, not hp-xa', () => {
  const f = frame({ id: 'y', title: '', width: 300, height: 160, marks: [
    { type: 'bar', name: 'Wins', x: { categories: ['a', 'b', 'c'] }, y: [20, 30, 40] },
    { type: 'rule', y: 25, label: 'avg' },
    { type: 'spany', from: 0, to: 34, labels: ['Wild card'], class: 'wc' },
  ] })
  assert.deepEqual(specProblems(f), [])
  const [span] = select(f.root, 'path.hp-span')
  assert.equal(span.attrs.class, 'hp-span wc')
  const [x0, y0, x1, y1] = spanGeom(span)
  assert.deepEqual([x0, x1], [f.plot.L, f.plot.R])
  assert.ok(Math.abs(y0 - f.yOf(34)) < 0.01 && Math.abs(y1 - f.yOf(0)) < 0.01)
  const [label] = select(f.root, 'g.hp-labels > text.hp-rule-label')
  assert.equal(label.attrs.class, 'hp-label hp-rule-label')
  assert.deepEqual([text(label), Number(label.attrs.x), label.attrs['text-anchor']], ['Wild card', f.plot.R, 'end'])
  assert.equal(label.attrs.id, `${span.attrs.id}-l`)
  // RuleY keeps its own id-less output in g.hp-rules.
  assert.deepEqual(select(f.root, 'g.hp-rules > line.hp-rule').map((el) => [el.attrs.id, el.attrs.class]), [[undefined, 'hp-rule']])
  assert.match(text(select(f.root, 'desc')[0]), / Shaded on the y axis: Wild card from 0 to 34\.$/)
})

test('annotations on categories: rules at band centres, spans over whole bands', () => {
  const cats = ['Q1', 'Q2', 'Q3', 'Q4']
  const f = frame({ id: 'c', title: '', width: 400, height: 160, marks: [
    { type: 'bar', name: 'Sales', x: { categories: cats }, y: [1, 2, 3, 4] },
    { type: 'rulex', x: { categories: ['Q2', 'Q9'] }, labels: ['launch', 'never'] },
    { type: 'spanx', from: { categories: ['Q3', 'Q2', 'Q1'] }, to: { categories: ['Q4', 'Q1', 'Q5'] } },
  ] })
  assert.deepEqual(specProblems(f), [])
  assert.equal(f.tips.mode, 'band')
  const bw = f.tips.bw
  const { L } = f.plot
  // Q9 is not on the axis and adds no band; Q2 to Q1 is reversed; Q5 is not on the axis.
  assert.equal(f.tips.rows.length, 4)
  const [rule] = select(f.root, 'line.hp-rule-x')
  assert.ok(Math.abs(Number(rule.attrs.x1) - (L + bw * 1.5)) <= 1)
  const spans = select(f.root, 'path.hp-span').map(spanGeom)
  assert.equal(spans.length, 1)
  assert.ok(Math.abs(spans[0][0] - (L + 2 * bw)) < 0.02 && Math.abs(spans[0][2] - (L + 4 * bw)) < 0.02)
  assert.deepEqual(select(f.root, 'g.hp-annot > *').map((el) => el.attrs.id), [`c-a-${fnv('rulex:Q2:launch')}`, `c-a-${fnv('spanx:Q3/Q4:')}`])
  assert.match(text(select(f.root, 'desc')[0]), / Marked: launch at Q2\. Shaded: from Q3 to Q4\.$/)
})

test('annotations slide: hp-xa positions in root units, ids stable across frames', () => {
  const win = (t0) => ({
    id: 'w', title: '', width: 320, height: 140, animate: true,
    x: { timeDomain: [t0, t0 + 30 * MIN] }, y: { domain: [0, 100] },
    marks: [
      { type: 'line', name: 'p99', x: { times: [0, 5, 10, 15, 20, 25, 30, 35].map((m) => T0 + m * MIN) }, y: [10, 40, 30, 60, 50, 20, 30, 70] },
      { type: 'rulex', x: { times: [T0 - 10 * MIN, T0 + 2 * MIN, T0 + 20 * MIN] }, labels: ['old', 'leaving', 'deploy'] },
      { type: 'spanx', from: { times: [T0 - 4 * MIN] }, to: { times: [T0 + 8 * MIN] }, labels: ['maint'] },
      { type: 'spany', from: 60, to: 80 },
    ],
  })
  const [a, b] = [frame(win(T0)), frame(win(T0 + 5 * MIN))]
  for (const f of [a, b]) {
    assert.deepEqual(specProblems(f), [])
    const { L, R } = f.plot
    const [, d0, d1] = f.root.attrs['data-hp-x'].split(' ').map(Number)
    const at = (t) => L + ((t - d0) / (d1 - d0)) * (R - L)
    const xs = select(f.root, 'line.hp-rule-x').map((el) => Number(el.attrs.x1))
    ;[-10, 2, 20].forEach((m, j) => assert.ok(Math.abs(xs[j] - at(T0 + m * MIN)) <= 1, `${m}: ${xs[j]}`))
    const [span] = select(f.root, 'path.hp-span.hp-xa').map(spanGeom)
    assert.ok(Math.abs(span[0] - at(T0 - 4 * MIN)) < 0.01 && Math.abs(span[2] - at(T0 + 8 * MIN)) < 0.01)
    // The y span is not x-anchored: it spans the plot in every frame.
    assert.deepEqual(select(f.root, 'path.hp-span').map((el) => el.attrs.class), ['hp-span hp-xa', 'hp-span'])
  }
  const ids = (f) => select(f.root, 'g.hp-annot > *').map((el) => el.attrs.id)
  assert.deepEqual(ids(a), ids(b))
  // The rule before the window has no label in either frame; the leaving
  // one has its label only while inside; the span, which starts before the
  // window, has none but is described while it reaches into it.
  assert.deepEqual(select(a.root, 'text.hp-rule-label').map(text), ['leaving', 'deploy'])
  assert.deepEqual(select(b.root, 'text.hp-rule-label').map(text), ['deploy'])
  assert.match(text(select(b.root, 'desc')[0]), / Marked: deploy at Mar 3, 14:20:00\. Shaded: maint from Mar 3, 13:56:00 to Mar 3, 14:08:00\. Shaded on the y axis: from 60 to 80\.$/)
})

test('annotations: structure errors and class names, as in Go', () => {
  const chart = (...marks) => () => render({ id: 'x', title: '', marks: [{ type: 'line', name: 'a', x: { times: [T0] }, y: [1] }, ...marks] })
  assert.throws(chart({ type: 'rulex', x: { categories: ['a'] } }), /^RangeError: render: mark 1 \(rulex\): x holds categories, but the chart's x values are times$/)
  assert.throws(chart({ type: 'spanx', from: { floats: [1, 2] }, to: { floats: [3, 4] } }), /^RangeError: render: mark 1 \(spanx\): from holds floats, but the chart's x values are times$/)
  assert.throws(chart({ type: 'spanx', from: { times: [T0, T0] }, to: { times: [T0] } }), /^RangeError: render: mark 1 \(spanx\): to has 1 values but from has 2$/)
  assert.throws(chart({ type: 'spanx', from: { times: [T0] }, to: { floats: [1] } }), /^RangeError: render: mark 1 \(spanx\): to holds floats, but from holds times$/)
  assert.throws(chart({ type: 'spanx', from: { times: [T0, T0] }, to: { times: [T0, T0] }, labels: ['a', 'b', 'c'] }), /^RangeError: render: mark 1 \(spanx\): labels has 3 values but from has 2$/)
  assert.throws(chart({ type: 'rulex', x: { times: [T0] }, labels: ['a', 'b'] }), /^RangeError: render: mark 1 \(rulex\): labels has 2 values but x has 1$/)
  // An empty labels list is a list of 0 labels, as Go's non-nil Labels:
  // only an absent one means no labels.
  assert.throws(chart({ type: 'rulex', x: { times: [T0] }, labels: [] }), /^RangeError: render: mark 1 \(rulex\): labels has 0 values but x has 1$/)
  assert.throws(chart({ type: 'spanx', from: { times: [T0] }, to: { times: [T0] }, labels: [] }), /^RangeError: render: mark 1 \(spanx\): labels has 0 values but from has 1$/)
  assert.throws(chart({ type: 'spany', from: 1, to: 2, labels: ['a', 'b'] }), /^RangeError: render: mark 1 \(spany\): labels has 2 values; a spany takes at most one$/)
  assert.throws(chart({ type: 'rulex', x: { times: [T0] }, class: 'ok hp-s1' }), /^RangeError: render: mark 1 \(rulex\): class name "hp-s1" is reserved \(hp and hp-\* are hyperplot's\)$/)
  assert.throws(chart({ type: 'spany', from: 1, to: 2, class: 'a.b' }), /^RangeError: render: mark 1 \(spany\): class "a.b" has an invalid name "a.b"/)
  assert.throws(chart({ type: 'spanx', from: { times: [] }, to: { times: [] }, class: 'a'.repeat(65) }), /^RangeError: render: mark 1 \(spanx\): class name "a{65}" is longer than 64 bytes$/)
  // An annotation before the data is checked against the data's kind.
  assert.throws(() => render({ id: 'x', title: '', marks: [{ type: 'rulex', x: { floats: [1] } }, { type: 'line', name: 'a', x: { times: [T0] }, y: [1] }] }),
    /^RangeError: render: mark 0 \(rulex\): x holds floats, but the chart's x values are times$/)
  // Values never error: missing, non-finite, reversed, empty lists and no labels.
  for (const m of [
    { type: 'rulex', x: { times: [null, NaN, Infinity, 1e301] } },
    { type: 'spanx', from: { times: [T0, null] }, to: { times: [T0 - MIN, T0] } },
    { type: 'spanx', from: { times: [] }, to: { times: [] }, labels: [] },
    { type: 'spany', from: null, to: 2 },
    { type: 'spany', from: 3, to: 2 },
    { type: 'rulex', x: { categories: [] } },
    { type: 'spanx' },
  ]) {
    const f = frame({ id: 'v', title: '', marks: [{ type: 'line', name: 'a', x: { times: [T0, T0 + MIN] }, y: [1, 2] }, m] })
    assert.deepEqual(specProblems(f), [], JSON.stringify(m))
    // The group is there whenever the chart has annotation marks, so it
    // does not come and go between frames; nothing is drawn in it.
    assert.equal(select(f.root, 'g.hp-annot').length, 1, JSON.stringify(m))
    assert.equal(select(f.root, 'g.hp-annot > *').length, 0, JSON.stringify(m))
  }
  // As in Go, a chart whose data marks have no x values draws no x
  // annotations (they never set the x kind); a spany is drawn.
  const alone = frame({ id: 'n', title: '', marks: [
    { type: 'rulex', x: { floats: [2, 8] } },
    { type: 'spanx', from: { times: [T0] }, to: { times: [T0 + MIN] } },
    { type: 'spany', from: 1, to: 2 },
  ] })
  assert.deepEqual(specProblems(alone), [])
  assert.equal(alone.root.attrs['data-hp-x'], undefined)
  assert.deepEqual(select(alone.root, 'g.hp-annot > *').map((el) => el.attrs.class), ['hp-span'])
  // An empty chart's description is "Empty chart." alone, as Go's: the
  // drawn spany is not described.
  assert.equal(text(select(alone.root, 'desc')[0]), 'Empty chart.')
  // No annotation marks, no group.
  assert.equal(select(frame({ id: 'p', title: '', marks: [{ type: 'line', name: 'a', x: { times: [T0] }, y: [1] }] }).root, 'g.hp-annot').length, 0)
})

// ---- Shapes, equal scale and x.noLine -------------------------------------------

// fig turns a fixture's figure into shapePath's form, null as NaN.
const fig = (f) => {
  const [[kind, v]] = Object.entries(f)
  return { kind, v: v.map((n) => n ?? NaN) }
}

// scales reads a frame's px per unit along x and y back from its root
// attributes, as a client would: the plot box over the two domains.
function scales(f) {
  const [, x0, x1] = f.root.attrs['data-hp-x'].split(' ').map(Number)
  const { L, T, R, B } = f.plot
  return [(R - L) / (x1 - x0), (B - T) / Math.abs(f.y1 - f.y0)]
}

test('shapes: the fixture\'s paths, byte for byte as Go writes them on its plot', () => {
  // The reference's plot box is 24 8 228 98 (its Y labels are narrower
  // than this example's estimate), so draw the figures on that box: the
  // path data must equal the reference's, which pins every command, the
  // arcs' flags and the radii (rx = r·kx, ry = r·ky).
  const input = JSON.parse(fixture('annotations-shape/input.json'))
  const plot = {
    x: { d0: 0, d1: 40, map: (v) => 24 + (v / 40) * 204 },
    y: { y0: 0, y1: 20, map: (v) => 98 - (v / 20) * 90 },
    L: 24, R: 228, T: 8, B: 98,
  }
  const got = input.chart.marks.filter((m) => m.type === 'shape').map((m) => shapePath(m.figures.map(fig), plot)).filter(Boolean)
  const want = select(parseXml(fixture('annotations-shape/chart.svg')), 'path.hp-shape').map((el) => el.attrs.d)
  assert.equal(want.length, 4)
  assert.deepEqual(got, want)
  // Each figure kind alone, on a 1 px per unit plot from 0 to 100 (y up).
  const unit = { x: { d0: 0, d1: 100, map: (v) => v }, y: { y0: 0, y1: 100, map: (v) => 100 - v }, L: 0, R: 100, T: 0, B: 100 }
  const one = (f) => shapePath([fig(f)], unit)
  assert.equal(one({ line: [10, 20, 30, 40] }), 'M10,80L30,60')
  assert.equal(one({ circle: [50, 50, 10] }), 'M60,50A10,10,0,0,0,40,50A10,10,0,0,0,60,50Z')
  // Counter-clockwise from 0 to 90 degrees: from (60, 50) up to (50, 60).
  assert.equal(one({ arc: [50, 50, 10, 0, 90] }), 'M60,50A10,10,0,0,0,50,40')
  assert.equal(one({ arc: [50, 50, 10, 0, 270] }), 'M60,50A10,10,0,1,0,50,60') // more than 180: the large arc
  assert.equal(one({ arc: [50, 50, 10, -90, 270] }), one({ circle: [50, 50, 10] })) // a whole turn is the circle
  // Corners in either order; a radius held to half a side; r = 0 keeps the arcs.
  assert.equal(one({ rect: [80, 90, 20, 10, 5] }), 'M25,10H75A5,5,0,0,1,80,15V85A5,5,0,0,1,75,90H25A5,5,0,0,1,20,85V15A5,5,0,0,1,25,10Z')
  assert.equal(one({ rect: [0, 0, 10, 100, 50] }), 'M5,0H5A5,50,0,0,1,10,50V50A5,50,0,0,1,5,100H5A5,50,0,0,1,0,50V50A5,50,0,0,1,5,0Z')
  assert.equal(one({ rect: [0, 0, 10, 10, 0] }), 'M0,90H10A0,0,0,0,1,10,90V100A0,0,0,0,1,10,100H0A0,0,0,0,1,0,100V90A0,0,0,0,1,0,90Z')
  // Not drawn: a missing number, a radius not positive, an arc not after its from.
  for (const f of [{ line: [null, 0, 1, 1] }, { line: [0, 1e301, 1, 1] }, { circle: [5, 5, 0] }, { circle: [5, 5, -1] },
    { arc: [5, 5, 1, 90, 90] }, { arc: [5, 5, 1, 90, 0] }, { rect: [0, 0, 1, 1, -1] }, { rect: [0, 0, 1, Infinity, 0] }]) {
    assert.equal(one(f), '', JSON.stringify(f))
  }
  // A plot with no x domain yet draws nothing.
  assert.equal(shapePath([fig({ line: [0, 0, 1, 1] })], { ...unit, x: { d0: null } }), '')
})

test('shapes: id-less paths first in g.hp-annot, a label in the description, decoration only', () => {
  const chart = (shapes, over = {}) => frame({ id: 'r', title: 'Rink', width: 400, height: 220, x: { domain: [0, 100] }, y: { domain: [0, 50] }, ...over,
    marks: [{ type: 'dot', name: 'Shots', x: { floats: [20, 70] }, y: [10, 40] }, { type: 'rulex', x: { floats: [50] }, labels: ['Red line'] }, ...shapes] })
  const f = chart([
    { type: 'shape', fill: true, class: 'ice', figures: [{ rect: [0, 0, 100, 50, 10] }] },
    { type: 'shape', class: 'boards', labels: ['  Drawn over a rink  '], figures: [{ rect: [0, 0, 100, 50, 10] }] },
    { type: 'shape', labels: ['Never said'], figures: [{ circle: [50, 25, 0] }] }, // draws nothing: no path, no sentence
    { type: 'shape', labels: ['Faceoff spots!'], figures: [{ circle: [25, 25, 1] }, { circle: [75, 25, 1] }] },
  ])
  assert.deepEqual(specProblems(f), [])
  assert.deepEqual(select(f.root, 'g.hp-annot > *').map((el) => `${el.name}.${el.attrs.class}`),
    ['path.hp-shape hp-shape-fill hp-xa ice', 'path.hp-shape hp-xa boards', 'path.hp-shape hp-xa', 'line.hp-rule hp-rule-x hp-xa'])
  for (const el of select(f.root, 'path.hp-shape')) {
    assert.deepEqual(Object.keys(el.attrs).filter((a) => ['id', 'tabindex', 'role'].includes(a)), [])
    assert.equal(el.children.length, 0) // no <title>
  }
  assert.deepEqual(Object.fromEntries(Object.entries(select(f.root, 'path.hp-shape-fill')[0].attrs).filter(([a]) => a !== 'd' && a !== 'class')),
    { fill: 'currentColor', 'fill-opacity': '0.04' })
  assert.deepEqual(Object.fromEntries(Object.entries(select(f.root, 'path.boards')[0].attrs).filter(([a]) => a !== 'd' && a !== 'class')),
    { fill: 'none', stroke: 'currentColor', 'stroke-opacity': '0.3' })
  // Trimmed, a full stop added unless the label ends a sentence, before
  // the other annotations' sentences; the rule's id is the one it has
  // without the shapes, which take no key.
  assert.equal(text(select(f.root, 'desc')[0]), 'Scatter plot of Shots. X axis 0 to 100. Y axis 0 to 50. Drawn over a rink. Faceoff spots! Marked: Red line at 50.')
  const bare = chart([])
  assert.equal(select(f.root, 'line.hp-rule-x')[0].attrs.id, select(bare.root, 'line.hp-rule-x')[0].attrs.id)
  // Decoration: no tips, rows or legend entries; the data's output is unchanged.
  assert.deepEqual(f.tips, bare.tips)
  assert.equal(select(f.table, 'tbody > tr').length, 2)
  assert.equal(select(f.root, 'g.hp-marks')[0].children.length, 1)
  // A shape that draws nothing still keeps g.hp-annot.
  const none = frame({ id: 'n', title: '', marks: [{ type: 'dot', name: 'a', x: { floats: [1] }, y: [1] }, { type: 'shape', figures: [] }] })
  assert.equal(select(none.root, 'g.hp-annot').length, 1)
  assert.equal(select(none.root, 'g.hp-annot > *').length, 0)
})

test('shapes join the automatic domains; they make an x without values linear', () => {
  // A chart of shapes alone (a shot map before the first shot): the x is
  // linear, its domain the figures' bounding boxes, rounded.
  const alone = (figures, more = []) => frame({ id: 'a', title: '', marks: [...more, { type: 'shape', figures }] })
  const f = alone([{ circle: [0, 0, 10] }])
  assert.equal(f.root.attrs['data-hp-x'], 'linear -10 10')
  assert.deepEqual([f.y0, f.y1], [-10, 10])
  assert.equal(text(select(f.root, 'desc')[0]), 'Empty chart.')
  assert.deepEqual(specProblems(f), [])
  // An arc's box covers its ends and the quarter points it passes: from
  // -45 to 45 degrees it reaches x = 10 at 0 degrees, and y ±7.07.
  const arc = alone([{ arc: [0, 0, 10, -45, 45] }, { line: [0, 0, 0, 0] }])
  assert.equal(arc.root.attrs['data-hp-x'], 'linear 0 10')
  assert.deepEqual([arc.y0, arc.y1], [-8, 8])
  const half = alone([{ arc: [0, 0, 10, 90, 270] }])
  assert.equal(half.root.attrs['data-hp-x'], 'linear -10 0')
  // Figures not drawn add nothing; a data mark without values keeps the x linear.
  const empty = alone([{ circle: [0, 0, 1] }, { circle: [100, 100, 0] }, { line: [null, 50, 60, 70] }], [{ type: 'line', name: 'a', x: { times: [] }, y: [] }])
  assert.equal(empty.root.attrs['data-hp-x'], 'linear -1 1')
  // Beside data: the union, on floats.
  const both = frame({ id: 'b', title: '', marks: [{ type: 'dot', name: 'a', x: { floats: [10, 20] }, y: [5, 6] }, { type: 'shape', figures: [{ rect: [0, 0, 40, 30, 0] }] }] })
  assert.equal(both.root.attrs['data-hp-x'], 'linear 0 40')
  assert.deepEqual([both.y0, both.y1], [0, 30])
})

test('shapes and equalScale: structure errors, as in Go; values never error', () => {
  const chart = (x, ...marks) => () => render({ id: 'x', title: '', marks: [{ type: 'line', name: 'a', x, y: x.times?.length || x.floats?.length || x.categories?.length ? [1] : [] }, ...marks] })
  const shape = { type: 'shape', figures: [{ line: [0, 0, 1, 1] }] }
  assert.throws(chart({ times: [T0] }, shape), /^RangeError: render: mark 1 \(shape\): a shape needs floats x values, but the chart's x values are times$/)
  assert.throws(chart({ categories: ['a'] }, shape), /^RangeError: render: mark 1 \(shape\): a shape needs floats x values, but the chart's x values are categories$/)
  assert.throws(chart({ floats: [1] }, { ...shape, labels: ['a', 'b'] }), /^RangeError: render: mark 1 \(shape\): labels has 2 values; a shape takes at most one$/)
  assert.throws(chart({ floats: [1] }, { ...shape, class: 'hp-shape' }), /^RangeError: render: mark 1 \(shape\): class name "hp-shape" is reserved/)
  for (const bad of [{ line: [0, 0, 1] }, { circle: [0, 0, 1], line: [0, 0, 1, 1] }, { square: [0, 0, 1] }, {}, null, [0, 0, 1, 1], { toString: [1, 2, 3, 4] }]) {
    assert.throws(chart({ floats: [1] }, { type: 'shape', figures: [{ line: [0, 0, 1, 1] }, bad] }),
      /^RangeError: render: mark 1 \(shape\): figures\[1\] is not \{line: \[4 numbers\]\}, \{circle: \[3\]\}, \{arc: \[5\]\} or \{rect: \[5\]\}$/, JSON.stringify(bad))
  }
  // A shape before the data is checked against the data's kind.
  assert.throws(() => render({ id: 'x', title: '', marks: [shape, { type: 'line', name: 'a', x: { times: [T0] }, y: [1] }] }),
    /^RangeError: render: mark 0 \(shape\): a shape needs floats x values, but the chart's x values are times$/)
  const eq = (over) => () => render({ id: 'e', title: '', equalScale: true, x: { domain: [0, 10] }, y: { domain: [0, 5] }, ...over, marks: [] })
  for (const over of [{ x: undefined }, { y: { domain: [1, 1] } }, { x: { domain: [0, NaN] } }, { y: {} }]) {
    assert.throws(eq(over), /^RangeError: render: equalScale needs x\.domain and y\.domain$/, JSON.stringify(over))
  }
  assert.throws(() => render({ id: 'e', title: '', equalScale: true, x: { domain: [0, 10] }, y: { domain: [0, 5] }, marks: [{ type: 'line', name: 'a', x: { times: [T0] }, y: [1] }] }),
    /^RangeError: render: equalScale needs floats x values, but the chart's x values are times$/)
  // No x values yet, and no marks at all, are accepted.
  assert.doesNotThrow(eq({}))
  assert.doesNotThrow(chart({ times: [] }, shape))
  // Values never error.
  const f = frame({ id: 'v', title: '', marks: [{ type: 'dot', name: 'a', x: { floats: [1, 2] }, y: [1, 2] },
    { type: 'shape', figures: [{ line: [null, NaN, Infinity, -1e301] }, { arc: [0, 0, 1, 10, -10] }, { rect: [0, 0, 1, 1, null] }] }, { type: 'shape' }] })
  assert.deepEqual(specProblems(f), [])
  assert.equal(select(f.root, 'path.hp-shape').length, 0)
  // Angles where adding 90 does not move a float: the arc's quarter
  // points are counted, as Go's, so its extent ends.
  const far = frame({ id: 'w', title: '', marks: [{ type: 'shape', figures: [{ arc: [0, 0, 1, 2e18 + 256, 2e18 + 512] }] }] })
  assert.deepEqual(specProblems(far), [])
  assert.equal(select(far.root, 'path.hp-shape').length, 1)
})

test('equalScale: one x unit as many px as one y unit, shrink-only, centred', () => {
  // A rink, 200 by 85 ft, on a wide chart and on a tall one, beside the
  // same chart without equalScale: the plot shrinks along y (too tall)
  // or x (too wide), never grows, and is centred in the plot it had.
  const rink = (width, height, more = {}) => ({
    id: 'rk', title: 'Shots', width, height, x: { domain: [-100, 100], noLine: true }, y: { domain: [-42.5, 42.5] }, ...more,
    marks: [
      { type: 'dot', name: 'Shots', x: { floats: [-60, 30, 89] }, y: [10, -20, 0] },
      { type: 'shape', class: 'boards', figures: [{ rect: [-100, -42.5, 100, 42.5, 28] }] },
      { type: 'shape', figures: [{ circle: [0, 0, 15] }, { line: [0, -42.5, 0, 42.5] }] },
    ],
  })
  for (const [width, height, branch] of [[640, 400, 'y'], [640, 200, 'x'], [1000, 300, 'x'], [300, 300, 'y']]) {
    const free = frame(rink(width, height))
    const f = frame(rink(width, height, { equalScale: true }))
    const what = `${width}x${height}`
    assert.deepEqual(specProblems(f), [], what)
    const [kx, ky] = scales(f)
    assert.ok(Math.abs(kx - ky) <= 0.001, `${what}: ${kx} ${ky}`)
    const [fx, fy] = scales(free)
    assert.ok(branch === 'y' ? fy > fx : fx > fy, `${what}: the ${branch} branch`)
    // Shrink-only: inside the free plot, which it touches on the other axis.
    const [p, q] = [f.plot, free.plot]
    assert.ok(p.L >= q.L && p.R <= q.R && p.T >= q.T && p.B <= q.B, `${what}: ${JSON.stringify(p)} in ${JSON.stringify(q)}`)
    if (branch === 'x') {
      assert.deepEqual([p.T, p.B], [q.T, q.B], what)
      assert.ok(Math.abs((p.L - q.L) - (q.R - p.R)) <= 0.02, `${what}: centred across`)
    } else {
      assert.equal(p.R, q.R, what)
      assert.ok(Math.abs((p.T - q.T) - (q.B - p.B)) <= 0.02, `${what}: centred down`)
    }
    // The centre circle is round: rx = ry.
    const d = select(f.root, 'path.hp-shape')[1].attrs.d
    const [, rx, ry] = /A([^,]+),([^,]+),/.exec(d)
    assert.ok(Math.abs(Number(rx) - Number(ry)) <= 0.02, `${what}: ${rx} ${ry}`)
    // The dots sit on the shrunken plot; the domains are kept exactly.
    assert.equal(f.root.attrs['data-hp-x'], 'linear -100 100')
    assert.equal(f.root.attrs['data-hp-y'], 'linear -42.5 42.5')
    const [cx] = f.tips.pts[0]
    assert.ok(Math.abs(cx - (p.L + (40 / 200) * (p.R - p.L))) <= 0.02, `${what}: dot at ${cx}`)
  }
  // A plot that is already equal does not move: the width that makes the
  // free plot square, on square domains.
  const sq = (more) => frame({ id: 's', title: '', width: 300, height: 300, x: { domain: [0, 10] }, y: { domain: [0, 10] },
    marks: [{ type: 'dot', name: 'a', x: { floats: [5] }, y: [5] }], ...more })
  const plain = sq({})
  const width = 300 - ((plain.plot.R - plain.plot.L) - (plain.plot.B - plain.plot.T))
  assert.notEqual(width, 300)
  assert.equal(sq({ width, equalScale: true }).root.attrs['data-hp-plot'], sq({ width }).root.attrs['data-hp-plot'])
  // An empty shot map: no data marks yet, a linear x on the fixed domain.
  const empty = frame({ ...rink(640, 400, { equalScale: true }), marks: rink(640, 400).marks.slice(1) })
  assert.equal(empty.root.attrs['data-hp-x'], 'linear -100 100')
  assert.equal(scales(empty)[0].toFixed(2), scales(empty)[1].toFixed(2))
  assert.deepEqual(specProblems(empty), [])
  // Domains whose equal plot would be under 1 px along one axis, as Go's
  // TestEqualScaleFloor: the plot stops at 1 px about the same centre,
  // its scales unequal, and the plot box is never empty (spec §4.2).
  const odd = (x, y, more = {}) => frame({ id: 'o', title: '', width: 640, height: 320, x: { domain: x }, y: { domain: y },
    marks: [{ type: 'dot', name: 'a', x: { floats: [x[1] / 2] }, y: [y[1] / 2] }], ...more })
  for (const [x, y, axis] of [[[0, 1], [0, 1e5], 'x'], [[0, 1], [0, 1e3], 'x'], [[0, 1000], [0, 1], 'y'], [[0, 1e9], [0, 1], 'y']]) {
    const [f, free] = [odd(x, y, { equalScale: true }), odd(x, y)]
    const what = `${x} ${y}`
    assert.deepEqual(specProblems(f), [], what)
    const [p, q] = [f.plot, free.plot]
    if (axis === 'x') {
      assert.ok(Math.abs(p.R - p.L - 1) <= 0.011, `${what}: width ${p.R - p.L}`)
      assert.ok(Math.abs((p.L + p.R) / 2 - (q.L + q.R) / 2) <= 0.011, `${what}: centred across`)
    } else {
      assert.ok(Math.abs(p.B - p.T - 1) <= 0.011, `${what}: height ${p.B - p.T}`)
      assert.ok(Math.abs((p.T + p.B) / 2 - (q.T + q.B) / 2) <= 0.011, `${what}: centred down`)
    }
  }
})

test('x.noLine drops the x axis line only', () => {
  const chart = (x) => frame({ id: 'n', title: '', x, marks: [{ type: 'dot', name: 'a', x: { floats: [1, 2] }, y: [1, 2] }] })
  const [on, off] = [chart({}), chart({ noLine: true })]
  assert.equal(select(on.root, 'g.hp-axis-x > line.hp-baseline').length, 1)
  assert.equal(select(off.root, 'g.hp-axis-x > line.hp-baseline').length, 0)
  assert.deepEqual(select(off.root, 'g.hp-axis-x > text.hp-tick').map(text), select(on.root, 'g.hp-axis-x > text.hp-tick').map(text))
  assert.equal(off.root.attrs['data-hp-plot'], on.root.attrs['data-hp-plot'])
})

// ---- Bubbles: the size channel on dots ------------------------------------------

// The bubble-xy fixture's chart (spec/conformance/bubble-xy/input.json).
const BUBBLES = {
  id: 'bx',
  title: 'Latency and load',
  width: 240,
  height: 120,
  x: { domain: [0, 10] },
  y: { domain: [0, 100] },
  bubble: { max: 5000, radius: 16, label: 'Requests' },
  marks: [
    { type: 'dot', name: 'eu-west', x: { floats: [2, 5, 8] }, y: [40, 60, 30], size: [5000, 1250, null] },
    { type: 'dot', name: 'us-east', x: { floats: [2.3, 7] }, y: [42, 70], size: [200, 0] },
  ],
}

// bubble returns a one-series bubble chart on floats, with over merged in.
const bubble = (xs, ys, size, over = {}) => ({ id: 'b', title: '', width: 640, height: 320, ...over, marks: [{ type: 'dot', name: 'a', x: { floats: xs }, y: ys, size }] })

// pointJoin joins each point-table row's part cells under their
// data-hp-part labels, as spec/hpcheck does (§3.8): an unlabelled part is
// its value alone, a missing one is left out, all missing give "–".
function pointJoin(table) {
  const labels = select(table, 'thead th[data-hp-part]').map((th) => th.attrs['data-hp-part'])
  return select(table, 'tbody > tr').map((tr) => {
    const cells = select(tr, 'td').slice(-labels.length)
    const parts = cells.map((td, j) => (select(td, 'span.hp-sr').length ? null : labels[j] ? `${labels[j]} ${text(td)}` : text(td))).filter((p) => p !== null)
    return parts.length ? parts.join('; ') : '–'
  })
}

const values = (tips) => tips.rows.map((r) => r.v[0][2])
const radii = (f) => select(f.root, 'circle.hp-bubble').map((el) => el.attrs.r)

test('bubble drawer: the fixture\'s radii, parts in tips, titles and the table', () => {
  const f = frame(BUBBLES)
  assert.deepEqual(specProblems(f), [])
  // r = 16·sqrt(size/5000), in data order, series in mark order: the small
  // us-east bubble is drawn after, so over, the big eu-west one. The null
  // size has no circle.
  const circles = select(f.root, 'g.hp-series > circle.hp-bubble')
  assert.deepEqual(circles.map((el) => el.attrs.r), ['16', '8', '3.2', '0'])
  for (const el of circles) {
    assert.equal(el.attrs.class, 'hp-dot hp-bubble')
    assert.equal(el.attrs['fill-opacity'], '0.55')
  }
  assert.equal(f.root.attrs['data-hp-x'], 'linear 0 10') // fixed domains are kept
  assert.equal(f.root.attrs['data-hp-y'], 'linear 0 100')
  // Mode xy, pts at the centres, no row for the missing size.
  assert.equal(f.tips.mode, 'xy')
  assert.deepEqual(f.tips.pts, circles.map((el) => [Number(el.attrs.cx), Number(el.attrs.cy)]))
  assert.deepEqual(f.tips.rows.map((r) => r.k), ['2', '5', '2.3', '7'])
  assert.deepEqual(values(f.tips), ['40; Requests 5K', '60; Requests 1.25K', '42; Requests 200', '70; Requests 0'])
  assert.equal(text(select(circles[2], 'title')[0]), 'us-east · 2.3: 42; Requests 200')
  // The point table: one head row, the y column as two part columns.
  assert.deepEqual(select(f.table, 'thead th').map((th) => [text(th), th.attrs['data-hp-part'] ?? null]),
    [['Series', null], ['X', null], ['Y', ''], ['Requests', 'Requests']])
  assert.equal(select(f.table, 'thead tr').length, 1)
  assert.deepEqual(pointJoin(f.table), values(f.tips))
  assert.equal(text(select(f.root, 'desc')[0]),
    'Bubble chart with 2 series: eu-west, us-east. X axis 0 to 10. Y axis 0 to 100. Size, Requests, 0 to 5K (shown as area).')
})

test('bubbles: a label is cleaned as Go cleans it, "Size" when nothing is left', () => {
  for (const [label, part, desc] of [['\x10', 'Size', ' Size, 1 to 2 (shown as area).'], ['Lo\x10ad', 'Load', ' Size, Load, 1 to 2 (shown as area).'],
    ['Size', 'Size', ' Size, 1 to 2 (shown as area).'], ['\ud800', '\ufffd', ' Size, \ufffd, 1 to 2 (shown as area).']]) {
    const f = frame(bubble([1, 2], [3, 4], [1, 2], { bubble: { label } }))
    assert.deepEqual(specProblems(f), [])
    assert.deepEqual(values(f.tips), [`3; ${part} 1`, `4; ${part} 2`])
    assert.deepEqual(select(f.table, 'thead th[data-hp-part]').map((th) => th.attrs['data-hp-part']), ['', part])
    assert.deepEqual(pointJoin(f.table), values(f.tips))
    assert.ok(text(select(f.root, 'desc')[0]).endsWith(desc), label)
  }
})

test('bubbles: a missing size or y is a missing point: no circle, no row', () => {
  const sizes = [1, null, NaN, -1, Infinity, 1e301, 4, 9]
  const f = frame(bubble([1, 2, 3, 4, 5, 6, 7, 8], [1, 2, 3, 4, 5, 6, null, 8], sizes))
  assert.deepEqual(specProblems(f), [])
  assert.equal(select(f.root, 'circle.hp-bubble').length, 2)
  assert.deepEqual(f.tips.rows.map((r) => r.k), ['1', '8'])
  assert.equal(select(f.table, 'tbody > tr').length, 2)
  // The automatic max is the largest drawn size (9), not the missing
  // point's (4) or the one beyond 1e300.
  assert.deepEqual(radii(f), ['6.67', '20'])
  // A missing size keeps its x in the x extent, as a missing y does.
  assert.equal(f.root.attrs['data-hp-x'].split(' ')[0], 'linear')
})

test('bubbleScale: defaults and validation, as Go validates Chart.Bubble', () => {
  const defaults = { label: 'Size', named: false, unit: '', format: undefined, max: 0, radius: 20 }
  assert.deepEqual(bubbleScale({}), defaults)
  assert.deepEqual(bubbleScale({ bubble: { max: 0, radius: 0, label: '' } }), defaults)
  assert.deepEqual(bubbleScale({ bubble: { max: 5, radius: 3, label: 'Load', unit: ' rps' } }), { ...defaults, label: 'Load', named: true, unit: ' rps', max: 5, radius: 3 })
  assert.equal(bubbleScale({ bubble: { radius: 1 } }).radius, 1)
  assert.equal(bubbleScale({ bubble: { radius: 1000 } }).radius, 1000)
  for (const max of [-3, NaN, Infinity, -Infinity, '5']) {
    assert.throws(() => render({ ...BUBBLES, bubble: { max } }), new RegExp(`^RangeError: render: bubble.max ${max} is not a positive finite number$`))
  }
  for (const radius of [1000.5, 0.5, -1, NaN, Infinity]) {
    assert.throws(() => render({ ...BUBBLES, bubble: { radius } }), (e) => e.message === `render: bubble.radius ${radius} is out of range (1 to 1000)`)
  }
  assert.throws(() => render(bubble([1, 2], [1, 2], [1])), /^RangeError: render: mark 0 \(dot\): size has 1 values but x has 2$/)
  // A scale without a bubble series is ignored, not an error, so a live
  // chart keeps it while its data is empty.
  const plain = { id: 'p', title: '', marks: [{ type: 'dot', name: 'a', x: { floats: [1, 2] }, y: [1, 2] }] }
  assert.deepEqual(render({ ...plain, bubble: { max: 5, radius: 30, label: 'Load' } }), render(plain))
  assert.deepEqual(specProblems(frame({ ...BUBBLES, marks: [{ type: 'dot', name: 'a', x: { floats: [] }, y: [], size: [] }] })), [])
})

test('bubbles: the scale: an automatic or fixed max, all sizes zero, the clamp', () => {
  // The largest drawn size draws at the radius (20 by default); the area
  // grows with the size.
  assert.deepEqual(radii(frame(bubble([1, 2], [1, 2], [100, 25]))), ['20', '10'])
  // A fixed max: a size above it is larger than the radius.
  assert.deepEqual(radii(frame(bubble([1, 2], [1, 2], [400, 100], { bubble: { max: 100, radius: 10 } }))), ['20', '10'])
  // All zero: every radius 0, and the description says why nothing shows.
  const zero = frame(bubble([1, 2], [1, 2], [0, 0]))
  assert.deepEqual(radii(zero), ['0', '0'])
  assert.match(text(select(zero.root, 'desc')[0]), /^Bubble chart of a\. .* Size, 0 \(shown as area\)\. Every size is zero, so no bubble shows\.$/)
  // The clamp: a quarter of the plot's shorter side, 90 px high here.
  const big = frame(bubble([1, 2, 3], [1, 2, 3], [1, 1, 0.0001], { width: 240, height: 120, bubble: { radius: 1000 } }))
  assert.deepEqual(radii(big), ['22.5', '22.5', '10'])
  assert.equal(big.plot.B - big.plot.T, 90)
  assert.match(text(select(big.root, 'desc')[0]), / 2 bubbles are drawn smaller than their sizes, to fit the plot\.$/)
  const one = frame(bubble([1, 2], [1, 2], [1, 0.0001], { width: 240, height: 120, bubble: { radius: 1000 } }))
  assert.match(text(select(one.root, 'desc')[0]), / 1 bubble is drawn smaller than its size, to fit the plot\.$/)
})

// plainOf frames c without its sizes: the plain dots' layout, which is a
// bubble chart's first layout (its rounded domains and plot).
const plainOf = (c) => frame({ ...c, marks: c.marks.map(({ size, ...m }) => m) })
// ticks returns the tick labels of an axis ('x' or 'y') as numbers.
const ticksOf = (f, axis) => select(f.root, `g.hp-axis-${axis} > text.hp-tick`).map((el) => Number(text(el)))

test('bubbles: a rounded domain is kept when every bubble fits in it', () => {
  // The charttypes tile's data: the first layout rounds y to 100..400 and
  // x to 20..80 (whole steps); every bubble (R 13.3) fits inside both, so
  // nothing changes: the chart lays out as its plain dots do.
  const tile = { id: 't', title: '', width: 320, height: 160, x: { unit: '%' }, y: { unit: ' ms' }, bubble: { max: 50000, radius: 14, label: 'Requests', unit: '/min' }, marks: [
    { type: 'dot', name: 'web', x: { floats: [58, 34, 46, 24] }, y: [180, 130, 270, 220], size: [46000, 21000, 9000, 3500] },
    { type: 'dot', name: 'batch', x: { floats: [72, 40, 64] }, y: [300, 330, 230], size: [28000, 12000, 5000] },
  ] }
  // With y.zero, at 320×160, an 80 px high plot (320×128) and 640×320.
  for (const [over, ys] of [[{}, [100, 400]], [{ y: { zero: true } }, [0, 400]], [{ height: 128, y: { zero: true } }, [0, 400]],
    [{ width: 640, height: 320, y: { zero: true } }, [0, 350]]]) {
    const c = { ...tile, ...over }
    const f = frame(c)
    assert.deepEqual(specProblems(f), [])
    assert.equal(f.root.attrs['data-hp-x'], 'linear 20 80')
    assert.deepEqual([f.y0, f.y1], ys, JSON.stringify(over))
    const p = plainOf(c)
    for (const a of ['data-hp-x', 'data-hp-y', 'data-hp-plot']) assert.equal(f.root.attrs[a], p.root.attrs[a], a)
    assert.deepEqual(ticksOf(f, 'y'), ticksOf(p, 'y'))
  }
  // Bars 30..50 beside bubbles (R 18) on categories: zero from the bars,
  // 0..60 on whole steps of 20, and the bubbles fit.
  const bars = { id: 'b', title: '', width: 320, height: 160, bubble: { radius: 18 }, marks: [
    { type: 'bar', name: 'reqs', x: { categories: ['a', 'b', 'c', 'd'] }, y: [30, 45, 38, 50] },
    { type: 'dot', name: 'lat', x: { categories: ['a', 'b', 'c', 'd'] }, y: [32, 41, 47, 35], size: [10, 40, 20, 30] },
  ] }
  const fb = frame(bars)
  assert.deepEqual(specProblems(fb), [])
  assert.deepEqual([fb.y0, fb.y1], [0, 60])
  assert.equal(fb.root.attrs['data-hp-plot'], plainOf(bars).root.attrs['data-hp-plot'])
  // One point: the one-point widening (x 4.4..5.6, y 49..51 on whole
  // steps) leaves room for its bubble, so it is kept.
  const one = frame(bubble([5], [50], [3]))
  assert.equal(one.root.attrs['data-hp-x'], 'linear 4.4 5.6')
  assert.deepEqual([one.y0, one.y1], [49, 51])
  // No bubble drawn, or all of radius 0: nothing changes.
  const zero = bubble([0, 10], [0, 100], [0, 0])
  assert.deepEqual(frame(zero).root.attrs, plainOf(zero).root.attrs)
})

test('bubbles widen a domain they do not fit, by r·S/(P − 2R), unrounded', () => {
  // R is 20. The first layout draws x -10..10 and y -100..100 on whole
  // steps (S 20 and 200) in a plot 587.6 by 290 px; the bubbles at the
  // ends do not fit, so each end moves out by r·S/(P − 2R):
  // y ±(100 + 20·200/250) = ±116, x ±(10 + 20·20/547.6).
  const c = bubble([-10, 10], [-100, 100], [1, 1])
  const p = plainOf(c)
  assert.equal(p.root.attrs['data-hp-x'], 'linear -10 10')
  assert.deepEqual([p.y0, p.y1, p.plot.R - p.plot.L, p.plot.B - p.plot.T], [-100, 100, 587.6, 290])
  const f = frame(c)
  assert.deepEqual(specProblems(f), [])
  assert.equal(f.root.attrs['data-hp-x'], 'linear -10.730460189919649 10.730460189919649')
  assert.equal(-10 - (20 * 20) / (587.6 - 40), -10.730460189919649) // r·S first, as Go and Python evaluate it
  assert.deepEqual([f.y0, f.y1], [-116, 116])
  // Not rounded again: the ticks are the multiples inside of the first
  // layout's step (200 in 9: 50; 20 in 8: 5).
  assert.deepEqual(ticksOf(f, 'y'), [-100, -50, 0, 50, 100])
  assert.deepEqual(ticksOf(f, 'x'), [-10, -5, 0, 5, 10])
  // Every bubble is inside the plot, each at a corner.
  for (const el of select(f.root, 'circle.hp-bubble')) {
    const [cx, cy, r] = ['cx', 'cy', 'r'].map((a) => Number(el.attrs[a]))
    assert.ok(cx - r >= f.plot.L - 2 && cx + r <= f.plot.R + 2 && cy - r >= f.plot.T - 2 && cy + r <= f.plot.B + 2, `${cx} ${cy} ${r}`)
  }
  // A fixed domain is kept as given; the other, automatic one is widened.
  const fy = frame(bubble([-10, 10], [-100, 100], [1, 1], { y: { domain: [-100, 100] } }))
  assert.deepEqual([fy.root.attrs['data-hp-x'], fy.y0, fy.y1], ['linear -10.730460189919649 10.730460189919649', -100, 100])
  const fx = frame(bubble([-10, 10], [-100, 100], [1, 1], { x: { domain: [-10, 10] } }))
  assert.deepEqual([fx.root.attrs['data-hp-x'], fx.y0, fx.y1], ['linear -10 10', -116, 116])
  // Time x is padded as before, not fitted: exact, in whole ms (floored).
  const time = { id: 't', title: '', width: 640, height: 320, marks: [{ type: 'dot', name: 'a', x: { times: [T0, T0 + 10 * MIN] }, y: [1, 2], size: [1, 1] }] }
  const tp = plainOf(time)
  const pad = Math.floor(bubblePad(10 * MIN, 20, tp.plot.R - tp.plot.L))
  assert.ok(pad > 0)
  assert.equal(frame(time).root.attrs['data-hp-x'], `time ${T0 - pad} ${T0 + 10 * MIN + pad}`)
})

test('bubbles: a widened domain never crosses zero', () => {
  // The first layout draws 0..10 and 0..100: the bubbles at 0 are cut by
  // the plot's edge, the far ends move out (100 + 20·100/250 = 108).
  const f = frame(bubble([0, 10], [0, 100], [1, 1]))
  assert.deepEqual(specProblems(f), [])
  assert.equal(f.root.attrs['data-hp-x'], 'linear 0 10.360880548538434')
  assert.deepEqual([f.y0, f.y1], [0, 108])
  const [first] = select(f.root, 'circle.hp-bubble')
  assert.deepEqual(['cx', 'cy', 'r'].map((a) => Number(first.attrs[a])), [f.plot.L, f.plot.B, 20])
  // All below zero: the high ends stay at 0.
  const n = frame(bubble([-10, 0], [-100, 0], [1, 1]))
  assert.equal(n.root.attrs['data-hp-x'], 'linear -10.365230094959825 0')
  assert.deepEqual([n.y0, n.y1], [-108, 0])
  // Near zero (y 0.4..6, x 2..97, the largest bubble at the low end): y
  // keeps 0 and its top end moves out to 6 + r·6/(290 − 40) for the
  // bubble at 6 (r 6.67). x misfits only at 0, and the bubble at 97 fits
  // under 100: kept. The big bubble (r 20) at (2, 0.4) is cut by the
  // plot's left and bottom edges.
  const near = frame({ id: 'n', title: '', width: 640, height: 320, x: { unit: '%' }, y: { unit: '%' }, bubble: { radius: 20 }, marks: [
    { type: 'dot', name: 'a', x: { floats: [2, 30, 55, 97] }, y: [0.4, 2.5, 4, 6], size: [900, 300, 200, 100] },
  ] })
  assert.deepEqual(specProblems(near), [])
  assert.equal(near.root.attrs['data-hp-x'], 'linear 0 100')
  assert.deepEqual([near.y0, near.y1], [0, 6.16])
  const [big] = select(near.root, 'circle.hp-bubble')
  const [cx, cy, r] = ['cx', 'cy', 'r'].map((a) => Number(big.attrs[a]))
  assert.ok(r === 20 && cx - r < near.plot.L - 6 && cy + r > near.plot.B, `${cx} ${cy} ${r}`)
  // A domain whose only misfit is at zero is kept: 0..5 on categories,
  // the one drawn bubble (r 20) at 0, the other of radius 0.
  const cats = frame({ id: 'c', title: '', marks: [{ type: 'dot', name: 'a', x: { categories: ['a', 'b'] }, y: [0, 5], size: [1, 0] }] })
  assert.equal(cats.root.attrs['data-hp-x'], 'band')
  assert.deepEqual([cats.y0, cats.y1], [0, 5])
})

test('bubbles: at the fit threshold the domain jumps from round ends', () => {
  // Plain dots hold the domain at 0..100 (S 100) in a 272 px high plot; a
  // bubble of r 20 at y fits while y + 20·100/272 ≤ 100, y ≤ 92.647…
  const at = (y) => frame({ id: 't', title: '', width: 640, height: 320, marks: [
    { type: 'dot', name: 'edge', x: { floats: [0, 100] }, y: [0, 100] },
    { type: 'dot', name: 'b', x: { floats: [50] }, y: [y], size: [1] },
  ] })
  const keep = at(92.64)
  assert.deepEqual([keep.plot.B - keep.plot.T, keep.y0, keep.y1], [272, 0, 100])
  // Just past it: 92.65 + 20·100/(272 − 40), not rounded to 120.
  const jump = at(92.65)
  assert.deepEqual([jump.y0, jump.y1], [0, 101.27068965517242])
  assert.equal(jump.root.attrs['data-hp-x'], 'linear 0 100') // x fits: kept
  assert.deepEqual(specProblems(jump), [])
})

// The tick sweep's failing inputs (a nice step for the widened span had
// no multiple inside it): a widened axis keeps the first layout's step.
const TICK_CASES = {
  // y 1454.4..1499.7 from 1460..1490: no multiple of 50 inside, 0 labels.
  m1: bubble([0, 100], [1469.4, 1484.7], [1, 1], { width: 320, height: 104, bubble: { radius: 24, max: 0 } }),
  // x 50.5..96.4 from 60..90 on a 200 px wide chart: 0 labels.
  c1856: bubble([65.517472092, 81.449176828, 69.6906767, 80.474657042, 74.582836601], [43.235, 70.927, 54.328, 14.026, 98.307],
    [100, 100, 66.544, 48.048, 15.257], { width: 200, height: 194, bubble: { radius: 60, max: 0 } }),
  c1812: bubble([0.318164526, 0.336834775], [96.258, 92.027], [100, 100], { title: 'Title', width: 220, height: 177, bubble: { radius: 40, max: 0 } }),
  m3: bubble([0, 100], [-55.9, 34.2], [1, 1], { width: 320, height: 120, bubble: { radius: 40, max: 0 } }),
  // x keeps its step of 1,000, but on the widened domain -34000 and its
  // neighbours ran into each other: every other one is drawn.
  c2172: bubble([-33230.152169196, -31418.784159919, -31602.607185189], [84.388, 71.026, 99.9], [100, 100, 68.824],
    { title: 'Title', width: 200, height: 163, bubble: { radius: 40, max: 0 } }),
}

// keepsFirstTicks checks every linear axis the bubbles widened in chart:
// it keeps the first layout's step, so its ticks are every k-th multiple
// of it inside the domain, k 1 unless they would crowd the plot
// (thinSteps): every first-layout tick k steps from them is still drawn
// (each one, with k 1), at least two are, and with more than two and k
// over 1 they sit the room apart that k is for (12 px on y, the tick font
// size; on x the widest label at 6.6 px a character and 12).
function keepsFirstTicks(chart, name) {
  const f = frame(chart)
  const p = plainOf(chart)
  assert.deepEqual(specProblems(f), [], name)
  let widened = 0
  for (const axis of ['x', 'y']) {
    const d = f.root.attrs[`data-hp-${axis}`]
    if (!d.startsWith('linear') || d === p.root.attrs[`data-hp-${axis}`]) continue
    widened++
    const [want, got] = [ticksOf(p, axis), ticksOf(f, axis)]
    assert.ok(want.length >= 2 && got.length >= 2, `${name} ${axis}: ${want} to ${got}`)
    const step = Number((want[1] - want[0]).toPrecision(6)) // a 1, 2 or 5 step, without the labels' float noise
    const k = Math.round((got[1] - got[0]) / step)
    const i0 = Math.round(got[0] / step)
    const on = (v) => Math.abs(v / step - Math.round(v / step)) < 1e-3 && (Math.round(v / step) - i0) % k === 0
    assert.ok(k >= 1 && got.every(on), `${name} ${axis}: ${got} off ${k}·${step}`)
    assert.ok(got.slice(1).every((v, j) => Math.abs(v - got[j] - k * step) < 1e-3 * step), `${name} ${axis}: ${got} not ${k}·${step} apart`)
    assert.ok(want.filter(on).every((v) => got.includes(v)), `${name} ${axis}: ${want} in ${got}`)
    if (k > 1 && got.length > 2) {
      const [, d0, d1] = d.split(' ').map(Number)
      const len = axis === 'y' ? f.plot.B - f.plot.T : f.plot.R - f.plot.L
      const room = axis === 'y' ? 12 : Math.max(...got.map((v) => String(v).length * 6.6)) + 12
      assert.ok((k * step * len) / (d1 - d0) >= room - 1e-6, `${name} ${axis}: ${got} closer than ${room} px`)
    }
  }
  return widened
}

test('bubbles: a widened axis keeps the first layout\'s ticks and step', () => {
  for (const [name, c] of Object.entries(TICK_CASES)) assert.equal(keepsFirstTicks(c, name) > 0, true, name)
  // The exact ticks: each first-layout tick, plus whole steps the
  // widening brought in, or every other one where they would crowd.
  const m1 = frame(TICK_CASES.m1)
  assert.deepEqual([m1.y0, m1.y1], [1454.4, 1499.7])
  assert.deepEqual(ticksOf(m1, 'y'), [1460, 1470, 1480, 1490])
  const c1856 = frame(TICK_CASES.c1856)
  assert.equal(c1856.root.attrs['data-hp-x'], 'linear 50.517472092000006 96.449176828')
  assert.deepEqual(ticksOf(c1856, 'x'), [60, 70, 80, 90])
  assert.deepEqual(ticksOf(frame(TICK_CASES.c1812), 'x'), [0.31, 0.32, 0.33, 0.34])
  const m3 = frame(TICK_CASES.m3)
  assert.deepEqual(ticksOf(plainOf(TICK_CASES.m3), 'y'), [-100, -50, 0, 50])
  assert.deepEqual(ticksOf(m3, 'y'), [-100, -50, 0, 50, 100])
  assert.deepEqual(ticksOf(plainOf(TICK_CASES.c2172), 'x'), [-34000, -33000, -32000, -31000])
  assert.deepEqual(ticksOf(frame(TICK_CASES.c2172), 'x'), [-34000, -32000])
  // A seeded sweep of small charts with big bubbles: every widened axis
  // keeps the first layout's step and ticks (keepsFirstTicks).
  let seed = 1
  const rand = () => ((seed = (seed * 1103515245 + 12345) % 2147483648) / 2147483648)
  const pick = (list) => list[Math.floor(rand() * list.length)]
  let widened = 0
  for (let k = 0; k < 300; k++) {
    const n = 2 + Math.floor(rand() * 5)
    const [xc, xw, yc, yw] = [pick([0, 1, -50, 1000, 0.3, -12]), pick([0.02, 1, 30, 400]), pick([0, 5, -100, 1470, 0.05, 14000]), pick([0.01, 2, 60, 500])]
    const xs = Array.from({ length: n }, () => Number((xc + (rand() - 0.5) * xw).toFixed(6)))
    const ys = Array.from({ length: n }, () => Number((yc + (rand() - 0.5) * yw).toFixed(6)))
    const size = Array.from({ length: n }, () => pick([100, 100, 60, 20]))
    const c = bubble(xs, ys, size, { width: 200 + Math.floor(rand() * 440), height: 104 + Math.floor(rand() * 100), title: pick(['', 'Title']),
      bubble: { radius: pick([14, 18, 24, 30, 40, 60]), max: 0 } })
    widened += keepsFirstTicks(c, `case ${k}: ${JSON.stringify(c)}`)
  }
  assert.ok(widened > 100, `${widened} widened axes`)
})

test('bubbles: thinning keeps zero where it can', () => {
  // thinSteps, on the table Go's TestLinearTicksThin and Python's
  // test_thin_steps share: the multiples of k·step when they are as many
  // as every k-th from the lowest, or when 0 is among the multiples and
  // they are at least two; otherwise every k-th from the lowest.
  const table = [
    [[20, 120, 20, 36, 12], [40, 80, 120]], // 7.2 px apart: every other one, as many as from 20
    [[20, 120, 20, 100, 12], [20, 40, 60, 80, 100, 120]], // 20 px: all
    [[-0.35, 0.95, 0.1, 50, 12], [0, 0.4, 0.8]], // 3.85 px: every 4th, one fewer than from -0.3, but 0 among them
    [[25, 55, 10, 20, 12], [30, 50]], // 6.7 px: the multiples of 20 leave one, no 0: from the lowest
    [[0, 10, 5, 4, 12], [0, 10]], // 2 px: at most every 2nd of three
    [[-55.9, 34.2, 20, 50, 12], [-40, 0]], // 11.1 px: every 2nd, as many as from -40
    [[-0.085169, 0.07259, 0.05, 30, 12], [-0.05, 0.05]], // the multiples of 0.1 leave only 0: from the lowest
    [[-6.456905, 3.141578, 2, 30, 12], [-4, 0]], // -6, -2, 2 from the lowest would drop 0
    [[-3, 5, 1, 24, 12], [0, 4]], // every 4th: -3, 1, 5 from the lowest would drop 0
  ]
  for (const [args, want] of table) {
    const got = thinSteps(...args)
    assert.deepEqual(got, want, String(args))
    assert.ok(got.every((v) => !Object.is(v, -0)), String(args))
  }
  // A 52 px high plot: y −50 to 100 by 50 is extended to −82 to 163,
  // whose five multiples of 50 sit 10.6 px apart; every other one from
  // the lowest (−50, 50, 150) would drop the first layout's 0, so 0 and
  // 100 are drawn.
  const c = bubble([-68, -24], [88, -7], [1, 1], { width: 200, height: 82, bubble: { radius: 20, max: 0 } })
  assert.deepEqual(ticksOf(plainOf(c), 'y'), [-50, 0, 50, 100])
  assert.deepEqual(ticksOf(frame(c), 'y'), [0, 100])
  assert.equal(keepsFirstTicks(c, 'zero'), 1)
})

test('bubbles: fixed domains and categories are not fitted', () => {
  const fixed = frame(bubble([0, 10], [0, 100], [1, 1], { x: { domain: [0, 10] }, y: { domain: [0, 100] } }))
  assert.equal(fixed.root.attrs['data-hp-x'], 'linear 0 10')
  assert.deepEqual([fixed.y0, fixed.y1], [0, 100])
  const tf = frame({ id: 't', title: '', x: { timeDomain: [T0, T0 + 10 * MIN] }, marks: [{ type: 'dot', name: 'a', x: { times: [T0, T0 + 10 * MIN] }, y: [1, 2], size: [1, 1] }] })
  assert.equal(tf.root.attrs['data-hp-x'], `time ${T0} ${T0 + 10 * MIN}`)
  // Categories keep their bands; the automatic y is still fitted (2 to
  // 10 on whole steps of 1, then 10 + 20·8/(290 − 40) = 10.64).
  const cats = frame({ id: 'c', title: '', marks: [{ type: 'dot', name: 'a', x: { categories: ['a', 'b'] }, y: [2, 10], size: [1, 1] }] })
  assert.equal(cats.root.attrs['data-hp-x'], 'band')
  const bw = (cats.plot.R - cats.plot.L) / 2
  assert.deepEqual(select(cats.root, 'circle.hp-bubble').map((el) => Number(el.attrs.cx)), [cats.plot.L + bw / 2, cats.plot.L + 1.5 * bw].map((v) => Math.round(v * 100) / 100))
  assert.deepEqual([cats.y0, cats.y1], [2 - (20 * 8) / 250, 10 + (20 * 8) / 250])
})

test('bubbles beside plain dots: a dot keeps r 4, its size cell is missing', () => {
  const f = frame({ id: 'm', title: '', bubble: { label: 'Load', unit: ' rps' }, marks: [
    { type: 'dot', name: 'sized', x: { floats: [1, 2] }, y: [10, 20], size: [4, 1] },
    { type: 'dot', name: 'plain', x: { floats: [3] }, y: [7] },
  ] })
  assert.deepEqual(specProblems(f), [])
  const plain = select(f.root, 'g.hp-series.hp-s2 > circle')[0]
  assert.deepEqual([plain.attrs.class, plain.attrs.r, plain.attrs['stroke-width']], ['hp-dot', '4', '2'])
  assert.deepEqual(values(f.tips), ['10; Load 4 rps', '20; Load 1 rps', '7'])
  const last = select(f.table, 'tbody > tr').at(-1)
  assert.equal(select(select(last, 'td').at(-1), 'span.hp-sr').length, 1)
  assert.deepEqual(pointJoin(f.table), values(f.tips))
  // Not every series is sized: a scatter plot that says what the sizes are.
  assert.match(text(select(f.root, 'desc')[0]), /^Scatter plot of sized, plain\. .* Size, Load, 1 to 4 rps \(shown as area\)\.$/)
})

test('bubbles beside a line: mode x, part columns for the bubble series, a repeated x joined', () => {
  const f = frame({ id: 'l', title: '', bubble: { format: (v) => v.toFixed(1) }, marks: [
    { type: 'line', name: 'p50', x: { floats: [1, 2, 3] }, y: [5, 6, 7] },
    { type: 'dot', name: 'load', x: { floats: [1, 1, 3] }, y: [10, 20, 30], size: [1, 4, 9] },
  ] })
  assert.deepEqual(specProblems(f), [])
  assert.equal(f.tips.mode, 'x')
  assert.deepEqual(f.tips.rows.map((r) => r.v[1][2]), ['10, 20; Size 1.0, 4.0', '–', '30; Size 9.0'])
  assert.deepEqual(select(f.table, 'thead th').map((th) => [text(th), th.attrs['data-hp-part'] ?? null]),
    [['X', null], ['p50', null], ['load', ''], ['Size', 'Size']])
  assert.deepEqual(pointJoin(f.table), f.tips.rows.map((r) => r.v[1][2]))
  assert.match(text(select(f.root, 'desc')[0]), /^Chart of p50, load\. .* Size, 1\.0 to 9\.0 \(shown as area\)\.$/)
})

test('bubbles: a label keeps clear of its bubble', () => {
  const c = bubble([0, 10], [0, 10], [1, 0.01], { width: 400, height: 200, x: { domain: [-2, 12] } })
  c.marks[0].labels = ['big', 'small']
  const f = frame(c)
  const circles = select(f.root, 'circle.hp-bubble')
  const labels = select(f.root, 'text.hp-dot-label')
  assert.equal(labels.length, 2)
  // Each label right of its bubble, its radius plus 4 px from the centre
  // (the fixed x domain leaves room at the right edge: a fitted one would
  // only make room for the bubble, so the label would go left).
  const [cx, r] = ['cx', 'r'].map((a) => circles.map((el) => Number(el.attrs[a])))
  assert.deepEqual(r, [20, 2])
  assert.deepEqual(labels.map((l) => l.attrs['text-anchor']), ['start', 'start'])
  labels.forEach((l, j) => assert.ok(Math.abs(Number(l.attrs.x) - (cx[j] + r[j] + 4)) <= 0.02))
  // A big bubble is an obstacle of its own radius: a tiny bubble's label
  // beside it fits next to a small one (r 2), and nowhere next to a big
  // one (r 20), whose every try it would cover.
  const near = (size) => {
    const c = bubble([0, 0.2], [0, 0], [size, 0.01], { width: 400, height: 200, x: { domain: [-5, 5] }, y: { domain: [-5, 5] }, bubble: { max: 100 } })
    c.marks[0].labels = ['', 'n']
    return select(frame(c).root, 'text.hp-dot-label').length
  }
  assert.equal(near(1), 1)
  assert.equal(near(100), 0)
})

test('bubbles: compact sizes, a unit and a custom format', () => {
  // Go's formatSize, as test_render.py's table: never "0" for a positive
  // size, the suffix chosen after rounding, scientific from 1e15 and under 1e-4.
  const cases = [[0, '0'], [12, '12'], [0.25, '0.25'], [200, '200'], [12.345, '12.35'], [999.9, '999.9'], [999.96, '1K'], [1234, '1.234K'], [12345, '12.35K'],
    [1250, '1.25K'], [5000, '5K'], [4.8e6, '4.8M'], [999_960, '1M'], [999_940, '999.9K'], [2.5e9, '2.5B'], [7e12, '7T'],
    [9.9994e14, '999.9T'], [9.9995e14, '1×10¹⁵'], [9.9996e14, '1×10¹⁵'], [1.234e15, '1.234×10¹⁵'], [1.0625e15, '1.062×10¹⁵'],
    [5e21, '5×10²¹'], [3.14159e18, '3.142×10¹⁸'], [1e-4, '0.0001'], [9.9996e-5, '1×10⁻⁴'], [1.5e-5, '1.5×10⁻⁵'], [1.125e-5, '1.12×10⁻⁵'],
    [1.234e-7, '1.23×10⁻⁷'], [1.5e-9, '1.5×10⁻⁹'], [999.9499999999999, '1,000'],
    [5e-324, '4.94×10⁻³²⁴']] // subnormal: a correct form (Go writes "0×10⁻³⁰⁸")
  for (const [v, want] of cases) assert.equal(compact(v), want, String(v))
  const f = frame(bubble([1], [42], [1200], { y: { unit: ' ms' }, bubble: { label: 'Requests', unit: ' req' } }))
  assert.deepEqual(values(f.tips), ['42 ms; Requests 1.2K req'])
  const g = frame(bubble([1], [42], [1200], { bubble: { format: (v) => `${v / 1000}k` } }))
  assert.deepEqual(values(g.tips), ['42; Size 1.2k'])
})

test('bubbles: unsized output is unchanged; render does not mutate its input', () => {
  const input = JSON.parse(fixture('scatter-xy/input.json'))
  const plain = chartFromInput(input.chart)
  assert.deepEqual(render({ ...plain, bubble: { max: 9, radius: 7 } }), render(plain))
  const before = JSON.stringify(BUBBLES)
  render(BUBBLES)
  assert.equal(JSON.stringify(BUBBLES), before)
  assert.equal(render(BUBBLES).svg, render(BUBBLES).svg)
})

test('bubbleFit, bubblePad and bubbleRadii: the pinned formulas and the clamp', () => {
  // Fits (v ± r·S/P inside [n0, n1]): kept, null.
  assert.equal(bubbleFit([[5, 20]], 0, 10, 240), null)
  assert.equal(bubbleFit([[9, 20]], 0, 10, 240), null) // 9 + 20·10/240 = 9.83
  // Does not fit: both ends by r·S/(P − 2R), R the largest r, r·S first.
  assert.deepEqual(bubbleFit([[-10, 20], [10, 10]], -10, 10, 240), [-12, 11]) // 20·20/200, 10·20/200
  assert.deepEqual(bubbleFit([[0.1, 7]], 0.1, 0.4, 100), [0.1 - (7 * 0.30000000000000004) / 86, 0.4])
  assert.deepEqual(bubbleFit([[0.1, 7]], -0.2, 0.1, 100), [-0.2, 0.1 + (7 * 0.30000000000000004) / 86])
  // Never across zero: an end at or past 0 stays there; [n0, n1] again is null.
  assert.deepEqual(bubbleFit([[0, 20], [10, 20]], 0, 10, 240), [0, 11])
  assert.deepEqual(bubbleFit([[-10, 20], [0, 20]], -10, 0, 240), [-11, 0])
  assert.equal(bubbleFit([[0, 20]], 0, 10, 240), null)
  assert.equal(bubbleFit([], 0, 10, 240), null)
  // The time pad: span·r/(length − 2r).
  assert.equal(bubblePad(10, 20, 240), 1) // 10·20 / (240 − 40)
  assert.equal(bubblePad(10, 20, 140), 2)
  assert.equal(bubblePad(0.3, 7, 100), (0.3 * 7) / 86) // span·r first, as Go and Python evaluate it
  assert.equal(bubblePad(0, 20, 240), 0)
  const s = { size: [4, 1, null], xs: [1, 2, 3], hi: [1, 2, NaN] }
  assert.deepEqual(bubbleRadii([s], { top: 4, radius: 10 }, 0, 400, 0, 200), { rMax: 10, clamped: 0 })
  assert.deepEqual(s.r.slice(0, 2), [10, 5])
  assert.ok(Number.isNaN(s.r[2]))
  assert.deepEqual(bubbleRadii([s], { top: 4, radius: 100 }, 0, 400, 0, 160), { rMax: 40, clamped: 2 })
})

// ---- Cells: a binned heatmap, and shapes over the data --------------------------

// The cells-xy fixture's chart, and a chart of cells alone.
const CELLS = () => chartFromInput(JSON.parse(fixture('cells-xy/input.json')).chart)
const GRID = (extra = {}, chart = {}) => ({
  id: 'g', title: 'Grid', width: 320, height: 200,
  marks: [{ type: 'cells', name: 'Shots', x0: 0, y0: 0, cellSize: 5, cols: 4, values: [1, null, 3, 4, 5, 6, 7, 8], thresholds: [2, 5], ...extra }],
  ...chart,
})

// cellsOf returns the cell paths of a frame by id.
const cellsOf = (f) => Object.fromEntries(select(f.root, 'path.hp-cell').map((el) => [el.attrs.id, el]))

test('cells-xy: ids, row ids, titles, legend keys and tips equal the reference\'s', () => {
  // Everything but the geometry is independent of the layout, so it is
  // the reference's to the byte.
  const f = frame(CELLS())
  const ref = parseXml(fixture('cells-xy/chart.svg'))
  const refTable = parseXml(fixture('cells-xy/table.html'))
  const attrs = (root, sel, a) => select(root, sel).map((el) => el.attrs[a])
  assert.deepEqual(attrs(f.root, 'path.hp-cell', 'id'), attrs(ref, 'path.hp-cell', 'id'))
  assert.deepEqual(attrs(f.root, 'path.hp-cell', 'class'), attrs(ref, 'path.hp-cell', 'class'))
  assert.deepEqual(attrs(f.root, 'path.hp-cell', 'fill-opacity'), attrs(ref, 'path.hp-cell', 'fill-opacity'))
  assert.deepEqual(select(f.root, 'path.hp-cell > title').map(text), select(ref, 'path.hp-cell > title').map(text))
  assert.deepEqual(attrs(f.table, 'tbody > tr', 'id'), attrs(refTable, 'tbody > tr', 'id'))
  assert.deepEqual(select(f.table, 'tr').map(text), select(refTable, 'tr').map(text))
  assert.deepEqual(f.tips.rows, JSON.parse(text(select(ref, 'metadata.hp-tips')[0])).rows)
  assert.deepEqual(attrs(f.root, 'g.hp-legend rect.hp-key', 'class').filter((c) => c.includes('hp-q')), attrs(ref, 'g.hp-legend rect.hp-key', 'class'))
  assert.deepEqual(attrs(f.root, 'g.hp-legend rect.hp-key', 'fill-opacity').filter(Boolean), attrs(ref, 'g.hp-legend rect.hp-key', 'fill-opacity'))
  assert.deepEqual(select(f.root, 'g.hp-legend text').map(text), ['< 0.1', '0.1–0.2', '0.2–0.4', '≥ 0.4', 'Shots'])
  assert.deepEqual(specProblems(f), [])
  // The description's cells sentence is the reference's.
  const sentence = (root) => / Cells of .*$/.exec(text(select(root, 'desc')[0]))[0]
  assert.equal(sentence(f.root), sentence(ref))
  assert.match(text(select(f.root, 'desc')[0]), /^Heatmap and scatter plot of Rate, Shots\./)
})

test('cells-xy: each cell and the overlay\'s line sit where the frame\'s own geometry puts them', () => {
  // The reference pins its paths on its own plot box; on this example's,
  // read back from data-hp-plot and the domains as a client reads them,
  // each cell must be the rectangle of its edges and the over shape the
  // line x = 15.
  const f = frame(CELLS())
  const { L, T, R, B } = f.plot
  const [, x0, x1] = f.root.attrs['data-hp-x'].split(' ').map(Number)
  const px = (v) => L + ((v - x0) / (x1 - x0)) * (R - L)
  const r2 = (v) => Math.round(v * 100) / 100
  const cells = cellsOf(f)
  const want = { 'cx-c-2eafe887-c0e56d88': [0, 0], 'cx-c-2eafe887-d8aa7a5b': [10, 0], 'cx-c-2eafe887-552d1de1': [30, 0], 'cx-c-2eafe887-8a7714e3': [20, 10] }
  for (const [id, [cx, cy]] of Object.entries(want)) {
    const [l, b, r, t] = [px(cx), f.yOf(cy), px(cx + 10), f.yOf(cy + 10)].map(r2)
    assert.equal(cells[id].attrs.d, `M${l},${b}H${r}V${t}H${l}Z`, id)
  }
  const [line] = select(f.root, 'g.hp-overlay > path.hp-shape')
  assert.equal(line.attrs.d, `M${r2(px(15))},${r2(B)}L${r2(px(15))},${r2(T)}`)
  // Hover points are the centres of the cells inside the x domain.
  assert.deepEqual(f.tips.pts.slice(0, 2), [[r2(px(5)), r2(f.yOf(5))], [r2(px(15)), r2(f.yOf(5))]])
})

test('rampClass: spec §3.3\'s step table, and a value on a threshold in the step above it', () => {
  assert.deepEqual(RAMP_CLASSES, {
    2: [2, 6], 3: [1, 4, 7], 4: [1, 3, 5, 7], 5: [1, 2, 4, 6, 7], 6: [1, 2, 3, 5, 6, 7], 7: [1, 2, 3, 4, 5, 6, 7],
  })
  for (let n = 2; n <= 7; n++) {
    const edges = Array.from({ length: n - 1 }, (_, k) => k + 1) // 1, 2, …, n − 1
    // Below the first edge, then on each edge: step 1, 2, …, n.
    const got = [0.5, ...edges].map((v) => rampClass(v, edges))
    assert.deepEqual(got, RAMP_CLASSES[n], `n = ${n}`)
    assert.deepEqual(edges.map((e) => rampClass(e - 1e-9, edges)), RAMP_CLASSES[n].slice(0, -1), `n = ${n}, just under`)
  }
  assert.equal(rampClass(-1e300, [0]), 2)
  assert.equal(rampClass(1e300, [0]), 6)
})

test('cells: a missing value draws nothing, and the other cells keep their ids', () => {
  const full = cellsOf(frame(CELLS()))
  const chart = CELLS()
  chart.marks[1] = { ...chart.marks[1], values: [null, 0.2, 0.7, 0.5, 0.12, null, 0.41, 0.6] }
  const f = frame(chart)
  const cells = cellsOf(f)
  // Cell 0 and cell 5 emptied, cell 2 filled: every other cell's id and
  // table row id stay put (keys are the centres, spec §4.1).
  assert.equal(cells['cx-c-2eafe887-c0e56d88'], undefined)
  for (const id of ['cx-c-2eafe887-d8aa7a5b', 'cx-c-2eafe887-552d1de1', 'cx-c-2eafe887-d6356b33', 'cx-c-2eafe887-8a7714e3', 'cx-c-2eafe887-7a0fd1c8']) {
    assert.ok(cells[id], id)
    assert.equal(cells[id].attrs.d, full[id].attrs.d, id)
  }
  assert.equal(Object.keys(cells).length, 6)
  assert.equal(select(f.root, 'path.hp-cell.hp-q7').length, 4) // 0.7 joins 0.41, 0.5 and 0.6
  // Rows: the drawn cells inside the x domain (columns 0 to 2), then the dots.
  assert.deepEqual(f.tips.rows.map((r) => r.v[0][2]), ['0.2', '0.7', '0.12', '41%; Goals 7; Shots 17', '3', '16'])
  assert.deepEqual(select(f.table, 'tbody > tr').map((tr) => tr.attrs.id).slice(0, 1), ['cx-r-2eafe887-d8aa7a5b'])
  assert.deepEqual(specProblems(f), [])
})

test('cells alone: ramp legend, Cell column, whole-grid domains, slot 0, no data', () => {
  const f = frame(GRID())
  // The legend shows for one series of cells: its two thresholds' three steps.
  assert.deepEqual(select(f.root, 'g.hp-legend rect.hp-key').map((el) => el.attrs.class), ['hp-key hp-q1', 'hp-key hp-q4', 'hp-key hp-q7'])
  assert.deepEqual(select(f.root, 'g.hp-legend text').map(text), ['< 2', '2–5', '≥ 5'])
  assert.equal(select(f.root, 'g.hp-legend .hp-s1').length, 0)
  // The whole grid, its empty cell included, is in the automatic domains.
  const [, x0, x1] = f.root.attrs['data-hp-x'].split(' ').map(Number)
  assert.ok(x0 <= 0 && x1 >= 20, f.root.attrs['data-hp-x'])
  assert.ok(f.y0 <= 0 && f.y1 >= 10, `${f.y0} ${f.y1}`)
  assert.equal(f.tips.mode, 'xy')
  assert.equal(f.tips.rows.length, 7)
  assert.ok(f.tips.rows.every((r) => r.v[0][0] === 0))
  assert.deepEqual(f.tips.rows[0], { t: '0–5, 0–5', k: '2.5', v: [[0, 'Shots', '1']] })
  assert.deepEqual(select(f.table, 'thead th').map(text), ['Cell', 'Shots'])
  assert.match(text(select(f.root, 'desc')[0]), /^Heatmap of Shots\. X axis .* Cells of Shots: 7 cells of 5 by 5 over x 0 to 20 and y 0 to 10; values 1 to 8 in 3 steps\. Highest: 8 at 15–20, 5–10; 7 at 10–15, 5–10; 6 at 5–10, 5–10\.$/)
  assert.deepEqual(specProblems(f), [])
  // Every value missing: no cell, no row, "No data", and a legend still.
  const empty = frame(GRID({ values: [null, null, NaN, Infinity, 1e301, null, null, null] }))
  assert.equal(select(empty.root, 'path.hp-cell').length, 0)
  assert.equal(empty.tips.rows.length, 0)
  assert.equal(select(empty.root, 'text.hp-empty').length, 1)
  assert.equal(select(empty.root, 'g.hp-legend rect.hp-key').length, 3)
  assert.match(text(select(empty.root, 'desc')[0]), /Cells of Shots: none with a value\.$/)
  // No values at all: a chart with no x values yet.
  assert.equal(select(frame(GRID({ values: [] })).root, 'path.hp-cell').length, 0)
})

test('cells: format, headings and texts; the y unit and format never reach a cell', () => {
  const pct = (v) => `${Math.round(v * 100)}%`
  const f = frame(GRID({
    values: [0.01, 0.03, 0.06, null, 0.2, 0.5, 0.9, 0.04], thresholds: [0.02, 0.05], format: pct,
    headings: ['Crease', '', '', '', '', '', '', ''], texts: ['', '', '', '', '', 'Goals 3', '', ''],
  }, { y: { unit: ' ft' } }))
  assert.deepEqual(select(f.root, 'g.hp-legend text').map(text), ['< 2%', '2%–5%', '≥ 5%'])
  assert.deepEqual(f.tips.rows.slice(0, 2).map((r) => [r.t, r.v[0][2]]), [['Crease', '1%'], ['5–10, 0–5 ft', '3%']])
  assert.equal(f.tips.rows[4].v[0][2], 'Goals 3')
  assert.equal(text(select(f.root, 'path.hp-cell > title')[0]), 'Shots · Crease: 1%')
  // A plain number has about four significant digits and the minus sign.
  const g = frame(GRID({ values: [-0.123456, 1234.5, 0.5, 2, 3, 4, 5, 6], thresholds: [0] }))
  assert.deepEqual(g.tips.rows.slice(0, 2).map((r) => r.v[0][2]), ['−0.1235', '1235'])
})

test('cells: the grid\'s shape is checked, its values never', () => {
  const bad = [
    [{ cols: 0 }, /cols 0 must be a whole number/],
    [{ cols: 2.5 }, /cols 2.5 must be a whole number/],
    [{ cellSize: 0 }, /cellSize 0 must be finite and positive/],
    [{ cellSize: NaN }, /cellSize NaN/],
    [{ x0: Infinity }, /x0 Infinity and y0 0 must be finite/],
    [{ values: [1, 2, 3] }, /values has 3 values, not a whole number of rows of cols 4/],
    [{ cols: 1, values: new Array(2001).fill(1) }, /the grid has 2001 cells, more than 2000/],
    [{ x0: 1e300, cellSize: 1e300 }, /far edges/],
    [{ thresholds: [] }, /thresholds has 0 edges; give 1 to 6/],
    [{ thresholds: [1, 2, 3, 4, 5, 6, 7] }, /thresholds has 7 edges/],
    [{ thresholds: [2, 2] }, /strictly ascending/],
    [{ thresholds: [1, NaN] }, /strictly ascending/],
    [{ headings: ['a'] }, /headings has 1 values but values has 8/],
    [{ texts: [] }, /texts has 0 values but values has 8/],
  ]
  for (const [extra, re] of bad) assert.throws(() => render(GRID(extra)), re, JSON.stringify(extra))
  assert.ok(render(GRID({ cols: 1, values: new Array(2000).fill(1) })).svg)
  // A fixed x domain's edge inside the grid lies on a grid line.
  assert.throws(() => render(GRID({}, { x: { domain: [0, 12] } })), /x.domain edge 12 cuts through a column of cells/)
  assert.ok(render(GRID({}, { x: { domain: [5, 15] } })).svg)
  assert.ok(render(GRID({}, { x: { domain: [-10, 30] } })).svg) // edges outside the grid
  // Sharing: one cells mark, with dots, rules and annotations only.
  const cells = GRID().marks[0]
  const dot = { type: 'dot', name: 'd', x: { floats: [1] }, y: [1] }
  assert.ok(render(GRID({}, { marks: [cells, dot, { type: 'rule', y: 3 }, { type: 'spany', from: 1, to: 2 }] })).svg)
  assert.throws(() => render(GRID({}, { marks: [cells, { ...cells, name: 'b' }] })), /mark 1 \(cells\): a chart holds at most one cells mark/)
  assert.throws(() => render(GRID({}, { marks: [{ type: 'line', name: 'l', x: { floats: [1] }, y: [1] }, cells] })),
    /mark 1 \(cells\) cannot share a chart with mark 0 \(line\): cells share a chart only with dots, rules and annotations/)
  assert.throws(() => render(GRID({}, { marks: [cells, { type: 'dot', name: 't', x: { times: [0] }, y: [1] }] })), /mark 1 has time x values but mark 0 has linear/)
  assert.throws(() => render(GRID({ class: 'hp-x' })), /mark 0 \(cells "Shots"\): class name "hp-x" is reserved/)
  // A pinned slot, author classes on the series group.
  const f = frame(GRID({ slot: 3, class: 'heat' }))
  assert.equal(select(f.root, 'g.hp-series')[0].attrs.class, 'hp-series hp-s3 heat')
})

test('shapes over the data: g.hp-overlay straight after g.hp-marks, g.hp-annot only when needed', () => {
  const kids = (f) => f.root.children.filter((c) => c.name).map((c) => c.attrs.class ?? c.name)
  const shape = (over, figures = [{ line: [0, 0, 10, 10] }], cls) => ({ type: 'shape', over, class: cls, figures })
  const chart = (marks) => GRID({}, { marks: [GRID().marks[0], ...marks] })
  // Only shapes with over: no g.hp-annot.
  const a = frame(chart([shape(true, undefined, 'lines')]))
  const order = kids(a)
  assert.equal(order.includes('hp-annot'), false)
  assert.equal(order[order.indexOf('hp-marks') + 1], 'hp-overlay')
  const [g] = select(a.root, 'g.hp-overlay')
  assert.deepEqual(g.attrs, { class: 'hp-overlay', 'clip-path': 'url(#g-clip)', 'aria-hidden': 'true' })
  assert.deepEqual(select(g, 'path').map((p) => p.attrs.class), ['hp-shape hp-xa lines'])
  // A shape with over that draws nothing still writes the group, empty.
  const b = frame(chart([shape(true, [{ line: [null, 0, 1, 1] }])]))
  assert.equal(select(b.root, 'g.hp-overlay').length, 1)
  assert.equal(select(b.root, 'g.hp-overlay > *').length, 0)
  // Shapes under and over: each in its group, in mark order among themselves.
  const c = frame(chart([shape(true, undefined, 'o1'), shape(false, undefined, 'u1'), shape(true, undefined, 'o2')]))
  assert.deepEqual(select(c.root, 'g.hp-annot > path').map((p) => p.attrs.class), ['hp-shape hp-xa u1'])
  assert.deepEqual(select(c.root, 'g.hp-overlay > path').map((p) => p.attrs.class), ['hp-shape hp-xa o1', 'hp-shape hp-xa o2'])
  // No shape with over: no overlay; over on another annotation means nothing.
  const d = frame(chart([shape(false), { type: 'spany', from: 1, to: 2, over: true }]))
  assert.equal(select(d.root, 'g.hp-overlay').length, 0)
  assert.equal(select(d.root, 'g.hp-annot').length, 1)
  for (const f of [a, b, c, d]) assert.deepEqual(specProblems(f), [])
})
