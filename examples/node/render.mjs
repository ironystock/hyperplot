// render.mjs: draws one frame of a chart as hx-plot SVG markup, and its table.
//
// A chart is described the way the conformance fixtures describe one
// (spec/conformance/*/input.json), with times as epoch ms:
//
//   { id, title, width, height, animate, stack,
//     x: { timeDomain: [t0, t1], domain: [x0, x1], label },  // optional: the exact x window
//     y: { unit: ' ms', domain: [lo, hi], zero: true, label },
//     marks: [{ type: 'line', name: 'p50', x: { times: [...] }, y: [42, null, ...] },
//             { type: 'bar', name: '2026', x: { categories: ['Q1', ...] }, y: [...], slot: 2 },
//             { type: 'dot', name: 'GET', x: { floats: [1, 2] }, y: [10, 30], labels: ['a', ''] },
//             { type: 'area', name: 'cpu', x: { times: [...] }, y: [...], base: [...] },
//             { type: 'rule', y: 50, label: 'target' },
//             { type: 'waterfall', name: 'Cash', x: { categories: ['Opening', 'Sales', ...] },
//               y: [100, 30, ...], totals: [true, false, ...] }] }
//
// slot optionally pins a series' colour (hp-s1 to hp-s8). An area fills
// down to zero, or to base when given; stack: true stacks bars (by
// category, positive and negative values apart) and areas (in mark order,
// matched by x) instead of grouping or overlapping them. A rule is a
// horizontal reference line, not a series. All marks of a chart share one
// kind of x (times, floats or categories); bars and waterfalls need
// categories. A waterfall draws a running total as floating bars, one
// step per category: y is each step's change, and totals optionally marks
// total steps, drawn from zero to the running total after adding a valid
// y there (an opening balance; a missing y is a pure subtotal). A missing
// change skips its step, and the total carries over. A waterfall is the
// chart's only data mark (rules may join it), and stack does not apply.
//
// Values never cause an error: null, NaN, the infinities and magnitudes
// beyond 1e300 are missing.
// Structure does (mixed x kinds, lengths that disagree, a category twice
// in one bar or waterfall series, a waterfall beside another data mark,
// more than 8 series), as in the Go renderer.
//
// The renderer is a pipeline with the stages of the Python example
// (examples/python/render.py), numbered and named as there, in camel case:
//
//   1. x mappers (xMappers): time, linear, band;
//   2. y mappers (yMappers): linear;
//   3. the mark list (3a, markList) with one drawer per kind (3b,
//      drawers): line, area, bar, dot, waterfall, rule;
//   4. the mode chooser (chooseMode, spec §3.5) and one tips writer per
//      mode (tipsWriters): x, band, xy; a waterfall step's value has parts
//      (pointValue, joined by joinParts in wire.mjs);
//   5. table writers (tableWriters): flat (modes x and band, with a
//      column per part for a series with parts) and point (charts of only
//      dots), spec §3.8;
//   6. the key-set helper of spec §4.1 (keys, in wire.mjs), which every id
//      and row id goes through;
//   7. stacking (stack), which also runs a waterfall's totals
//      (waterfallEdges).
//
// render() runs markList, stack, chooseMode, the y mapper, the x mapper
// (whose plot width depends on the y tick labels), the drawers, the tips
// writer and the table writer, in that order.
//
// Everything the extension reads is here: the root attributes and geometry
// (spec §3.2, §4.2), stable ids (§4.1), the hover JSON (§3.5) and the table
// equivalent (§3.8). The visual layout is this file's own choice; the spec
// only fixes what the client reads.
import { joinParts, keys, number, timeValue, tipsJson, xmlAttr, xmlText } from './wire.mjs'

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']
const DASH = '–' // U+2013: a missing value (spec §3.5)
const FONT = "system-ui, -apple-system, 'Segoe UI', sans-serif"
const MAX_SERIES = 8 // the stylesheet has eight colour slots (spec §3.3)
const DOT_R = 4
const STACK_GAP = 2 // the surface-coloured gap between stacked bar segments
const UP_STROKE = 1.5 // a hollow (increase) waterfall bar's stroke; the bar is inset by half of it
const MINUS = '−' // U+2212: a waterfall writes negative values with the minus sign, as Go does

const pad = (n) => String(n).padStart(2, '0')

/** clock formats epoch ms as UTC HH:MM:SS, or HH:MM without seconds. */
export function clock(ms, seconds = true) {
  const d = new Date(ms)
  const hm = `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}`
  return seconds ? `${hm}:${pad(d.getUTCSeconds())}` : hm
}

/** heading is the default row heading of a time: "Mar 3, 14:10:05". Headings are text the server formats. */
export function heading(ms) {
  const d = new Date(ms)
  return `${MONTHS[d.getUTCMonth()]} ${d.getUTCDate()}, ${clock(ms)}`
}

// num writes a coordinate: rounded to 2 decimals, in the number form (spec §3.5).
const num = (v) => number(Math.round(v * 100) / 100)
const round2 = (v) => Math.round(v * 100) / 100
// clean drops float noise such as 0.30000000000000004 from tick values.
const clean = (v) => Number(v.toPrecision(12))
// textWidth estimates a label's width at 12 px; good enough for margins.
const textWidth = (s) => [...s].length * 6.6
// finite reports whether v can be drawn: a number within ±1e300, as in the
// Go renderer, so that spans and stacked totals stay finite.
const finite = (v) => typeof v === 'number' && Number.isFinite(v) && Math.abs(v) <= 1e300

// nice returns a 1, 2 or 5 step that cuts span into about count intervals.
function nice(span, count) {
  const p = 10 ** Math.floor(Math.log10(span / count))
  return clean([1, 2, 5, 10].map((m) => m * p).find((s) => s >= span / count))
}

// widen opens a degenerate interval around its one value (spec §4.2).
function widen(lo, hi) {
  if (lo !== hi) return [lo, hi]
  const d = Math.abs(lo) * 0.1
  return d > 0 && lo - d !== lo ? [lo - d, hi + d] : [lo - 1, hi + 1]
}

// steps returns the multiples of step from lo to hi, cleaned of float noise.
function steps(lo, hi, step) {
  const out = []
  for (let v = clean(Math.ceil(lo / step - 1e-9) * step); v <= hi + step / 1e6 && out.length < 200; v = clean(v + step)) out.push(v)
  return out
}

const TIME_STEPS = [1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 10800, 21600, 43200, 86400].map((s) => s * 1000)

/**
 * render returns {svg, table} for one frame of chart. table is the
 * <table class="hp-table"> equivalent; show it next to the chart (spec §3.8).
 */
export function render(chart) {
  const { id, title = '', width = 640, height = 320, animate = false } = chart
  const unit = chart.y?.unit ?? ''
  const fmt = chart.y?.format ?? ((v) => number(Math.round(v * 10) / 10) + unit)

  const { series, rules, xKind } = markList(chart)
  stack(series, Boolean(chart.stack))
  const mode = chooseMode(series)

  // Layout: a legend row when there are several series, one row of x
  // ticks under the plot, and a left margin as wide as the y tick labels.
  const legend = series.length > 1
  const T = legend ? 26 : 8
  const B = height - 22
  const y = yMappers.linear(series, rules, chart.y ?? {}, T, B)
  // At most 40% of the width, so the plot stays a real rectangle (spec
  // §4.2: left < right) even at the smallest hp-w, 50 px (spec §4.6).
  const L = round2(Math.min(Math.max(24, Math.max(...y.ticks.map((v) => textWidth(number(v)))) + 14), width * 0.4))
  const R = width - 12
  const x = xMappers[xKind](series, chart, L, R)
  for (const s of series) project(s, x, y)

  const ctx = { id, chart, series, rules, mode, x, y, T, B, L, R, fmt, stacked: Boolean(chart.stack) }
  ctx.bars = series.filter((s) => s.type === 'bar')
  ctx.columns = mode === 'band' ? x.cats : mode === 'x' ? xColumns(ctx) : []
  const tips = tipsWriters[mode](ctx)

  const i = xmlAttr(id)
  const out = [
    `<svg xmlns="http://www.w3.org/2000/svg" id="${i}" class="hp${animate ? ' hp-anim' : ''}" viewBox="0 0 ${number(width)} ${number(height)}" ` +
      `width="${number(width)}" height="${number(height)}" role="img" aria-labelledby="${i}-title" aria-describedby="${i}-desc" tabindex="0" ` +
      `data-hp="1" data-hp-plot="${num(L)} ${num(T)} ${num(R)} ${num(B)}"${x.attr ? ` data-hp-x="${x.attr}"` : ''} ` +
      `data-hp-y="linear ${number(y.y0)} ${number(y.y1)}" font-family="${FONT}" font-size="12">`,
    `<title id="${i}-title">${xmlText(title)}</title>`,
    `<desc id="${i}-desc">${xmlText(describe(ctx, tips.rows, unit))}</desc>`,
    // The clip sits on g.hp-marks, not on a series: a slide moves series
    // groups, and their own clip would move with them (spec §3.3).
    `<defs><clipPath id="${i}-clip"><rect x="${num(L - 6)}" y="${num(T - 6)}" width="${num(R - L + 12)}" height="${num(B - T + 12)}"/></clipPath></defs>`,
  ]
  if (legend) out.push(legendSvg(series))
  out.push('<g class="hp-grid" aria-hidden="true" stroke="currentColor" stroke-opacity="0.12">' +
    y.ticks.map((v) => `<line x1="${num(L)}" x2="${num(R)}" y1="${num(y.map(v) + 0.5)}" y2="${num(y.map(v) + 0.5)}"/>`).join('') + '</g>')
  // Mode band paints its highlight under the bars, so it comes first.
  if (mode === 'band') out.push(`<rect class="hp-band-hl" visibility="hidden" x="${num(L)}" y="${num(T)}" width="${num(tips.bw)}" height="${num(B - T)}" fill="currentColor" fill-opacity="0.06"/>`)
  out.push(`<g class="hp-marks" clip-path="url(#${i}-clip)">${series.map((s) => seriesGroup(id, s, drawers[s.type](ctx, s))).join('')}</g>`)
  // No transform anywhere in the x axis: the client slides tick labels
  // with a CSS transform, which would replace one (spec §3.3).
  out.push('<g class="hp-axis hp-axis-x" aria-hidden="true">' +
    `<line class="hp-baseline" x1="${num(L)}" x2="${num(R)}" y1="${num(B + 0.5)}" y2="${num(B + 0.5)}" stroke="currentColor" stroke-opacity="0.3"/>` +
    x.ticks.map(([px, label]) => `<text class="hp-tick" x="${num(px)}" y="${num(B + 16)}" text-anchor="middle" fill="currentColor" fill-opacity="0.7">${xmlText(label)}</text>`).join('') +
    '</g>')
  out.push('<g class="hp-axis hp-axis-y" aria-hidden="true">' +
    y.ticks.map((v) => `<text class="hp-tick" x="${num(L - 8)}" y="${num(y.map(v))}" dy="0.32em" text-anchor="end" fill="currentColor" fill-opacity="0.7">${number(v)}</text>`).join('') +
    '</g>')
  const ruleSvg = rules.map((r) => drawers.rule(ctx, r)).join('')
  if (ruleSvg) out.push(`<g class="hp-rules" aria-hidden="true">${ruleSvg}</g>`)
  out.push(`<g class="hp-labels" aria-hidden="true">${labelsSvg(ctx)}</g>`)
  // The hover group: a hidden crosshair in mode x, and the JSON the client
  // hit-tests against (spec §3.5). tipsJson escapes <, > and &, so the text
  // can never close the element.
  out.push('<g class="hp-hover" aria-hidden="true">' +
    (mode === 'x' ? `<line class="hp-crosshair" visibility="hidden" x1="${num(L)}" x2="${num(L)}" y1="${num(T)}" y2="${num(B)}" stroke="currentColor" stroke-opacity="0.4"/>` : '') +
    `<metadata class="hp-tips">${tipsJson(tips)}</metadata></g></svg>`)

  return { svg: out.join(''), table: tableWriters[mode === 'xy' ? 'point' : 'flat'](ctx, tips.rows) }
}

// ---- Stage 3a: the mark list ---------------------------------------------------

const DATA_KINDS = new Set(['line', 'area', 'bar', 'dot', 'waterfall'])
// BAND_KINDS are the marks keyed by category bands (spec §3.5 mode band).
const BAND_KINDS = new Set(['bar', 'waterfall'])

// markList splits the chart's marks into data series and rules, and
// returns the x kind they share. A series is the renderer's view of a
// data mark: its x values (epoch ms, numbers or categories; null where
// unusable), y values, colour slot and id key. An unnamed series (no
// name, or ''), as in the Go renderer, is shown as "Series N" (N from 1)
// and hashes "#index", its position among data marks (from 0); two series
// of one name still get distinct keys (spec §4.1).
function markList(chart) {
  const series = []
  const rules = []
  let xKind = null
  let firstKind = null
  let firstAt = -1
  for (const [mi, m] of (chart.marks ?? []).entries()) {
    if (m.type === 'rule') {
      rules.push(m)
      continue
    }
    if (!DATA_KINDS.has(m.type)) throw new RangeError(`render: mark ${mi} has unknown type ${JSON.stringify(m.type)}`)
    const kind = m.x?.times ? 'time' : m.x?.floats ? 'linear' : m.x?.categories ? 'band' : null
    if (kind === null) throw new RangeError(`render: mark ${mi} (${m.type}) needs x times, floats or categories`)
    if (BAND_KINDS.has(m.type) && kind !== 'band') throw new RangeError(`render: mark ${mi} (${m.type}) needs x categories`)
    const raw = m.x.times ?? m.x.floats ?? m.x.categories
    const ys = m.y ?? []
    if (raw.length !== ys.length) throw new RangeError(`render: mark ${mi} (${m.type}) has ${raw.length} x values but ${ys.length} y values`)
    if (m.base && m.base.length !== ys.length) throw new RangeError(`render: mark ${mi} (area) has ${m.base.length} base values but ${ys.length} y values`)
    const totals = m.type === 'waterfall' ? m.totals : undefined
    if (totals && totals.length !== ys.length) throw new RangeError(`render: mark ${mi} (waterfall) has ${totals.length} totals but ${ys.length} y values`)
    firstKind ??= kind
    // A bar or a waterfall sets the kind even with no categories: mode
    // band needs a band axis.
    if (raw.length || BAND_KINDS.has(m.type)) {
      if (xKind === null) [xKind, firstAt] = [kind, mi]
      else if (kind !== xKind) throw new RangeError(`render: mark ${mi} has ${kind} x values but mark ${firstAt} has ${xKind}; a chart uses one kind`)
    }
    const xs = kind === 'band' ? raw.map((c) => (c == null ? '' : String(c))) : raw.map((v) => (finite(v) ? v : null))
    if (BAND_KINDS.has(m.type) && new Set(xs).size !== xs.length) throw new RangeError(`render: mark ${mi} (${m.type}) lists a category twice`)
    series.push({ type: m.type, mark: mi, index: series.length, name: m.name || `Series ${series.length + 1}`, keyInput: m.name || `#${series.length}`, pin: m.slot, xs, ys, base: m.base, labels: m.labels, totals })
  }
  // A waterfall is its chart's only data mark (rules may join it), as in Go.
  const wf = series.find((s) => s.type === 'waterfall')
  const other = wf && series.find((s) => s !== wf)
  if (other?.type === 'waterfall') throw new RangeError(`render: mark ${other.mark} (waterfall): a chart holds at most one waterfall`)
  if (other) {
    const [a, b] = other.mark > wf.mark ? [other, wf] : [wf, other]
    throw new RangeError(`render: mark ${a.mark} (${a.type}) cannot share a chart with mark ${b.mark} (${b.type}): a waterfall shares a chart only with rules`)
  }
  if (series.length > MAX_SERIES) throw new RangeError('render: at most 8 series per chart')
  const slots = assignSlots(series)
  const seriesKeys = keys(series.map((s) => s.keyInput))
  series.forEach((s, j) => Object.assign(s, { slot: slots[j], key: seriesKeys[j] }))
  return { series, rules, xKind: xKind ?? firstKind ?? 'time' }
}

// assignSlots gives each series its colour slot, 1 to 8: the one a mark
// pins (slot), else the next free one in series order (spec §3.3).
// Pinning keeps a series' colour when other series come and go.
function assignSlots(series) {
  const pinned = new Set(series.map((s) => s.pin).filter(Boolean))
  if (pinned.size !== series.filter((s) => s.pin).length || [...pinned].some((n) => !(n >= 1 && n <= 8))) {
    throw new RangeError('render: pinned slots must be distinct, from 1 to 8')
  }
  let next = 1
  return series.map((s) => {
    if (s.pin) return s.pin
    while (pinned.has(next)) next++
    return next++
  })
}

// ---- Stage 7: stacking --------------------------------------------------------

/**
 * stack fills each series' lo and hi edges in data units, NaN where a
 * point is missing. Lines and dots have only hi (their value). Unstacked
 * bars and areas start at zero (an area at its base when it has one).
 * Stacked bars stack by category, positive values upward from the
 * category's positive total and negative values downward from its negative
 * one, so the two never cancel. Stacked areas stack on the earlier areas
 * at the same x, in mark order, ignoring base; within one series a
 * repeated x does not stack on itself (the last value wins). Lines and
 * dots never stack. Values shown (tips, table, titles) stay the raw ones.
 * A waterfall's edges are its running total (waterfallEdges), stacked or
 * not.
 */
export function stack(series, stacked) {
  const areaTotal = new Map()
  const piles = { pos: new Map(), neg: new Map() }
  for (const s of series) {
    if (s.type === 'waterfall') {
      waterfallEdges(s)
      continue
    }
    const n = s.ys.length
    s.lo = new Array(n).fill(NaN)
    s.hi = new Array(n).fill(NaN)
    const own = new Map()
    for (let i = 0; i < n; i++) {
      const xv = s.xs[i]
      const v = s.ys[i]
      if (xv === null || !finite(v)) continue
      let lo = NaN
      let hi = NaN
      if (s.type === 'line' || s.type === 'dot') {
        hi = v
      } else if (s.type === 'area' && stacked) {
        lo = areaTotal.get(xv) ?? 0
        hi = lo + v
        if (finite(hi)) own.set(xv, hi)
      } else if (s.type === 'area' && s.base) {
        if (finite(s.base[i])) [lo, hi] = [s.base[i], v]
      } else if (s.type === 'bar' && stacked) {
        const pile = v >= 0 ? piles.pos : piles.neg
        lo = pile.get(xv) ?? 0
        hi = lo + v
        if (finite(hi)) pile.set(xv, hi)
      } else {
        [lo, hi] = [0, v]
      }
      if (!finite(hi) || (s.type !== 'line' && s.type !== 'dot' && !finite(lo))) continue
      s.lo[i] = lo
      s.hi[i] = hi
    }
    for (const [k, v] of own) areaTotal.set(k, v)
  }
}

/**
 * waterfallEdges fills a waterfall's lo and hi edges and its running
 * total after each step (total), NaN where a step is skipped, as Go's
 * waterfallEdges does. A change step spans from the total before it to
 * the total after it; a total step spans from zero to the running total,
 * after adding a valid y there (an opening balance; a missing y is a pure
 * subtotal). A step with a missing change, or whose total would pass
 * ±1e300, is skipped, and the running total carries over. When every y is
 * missing nothing is drawn, totals included: a subtotal of no data is not
 * data, so the chart says "No data".
 */
export function waterfallEdges(s) {
  const n = s.ys.length
  s.lo = new Array(n).fill(NaN)
  s.hi = new Array(n).fill(NaN)
  s.total = new Array(n).fill(NaN)
  if (!s.ys.some(finite)) return
  let run = 0
  for (let i = 0; i < n; i++) {
    const isTotal = Boolean(s.totals?.[i])
    let next = run
    if (finite(s.ys[i])) next = run + s.ys[i]
    else if (!isTotal) continue
    if (!finite(next)) continue
    const prev = run
    run = next
    s.total[i] = run
    s.lo[i] = isTotal ? 0 : prev
    s.hi[i] = run
  }
}

// ---- Stage 1: x mappers ---------------------------------------------------------
//
// Each returns the chart's x scale: attr (data-hp-x, or null with no x
// values), map (data value to viewBox x), inDomain, key (the row key of
// spec §1.1), text (a row heading), order (axis order) and ticks.

const xMappers = {
  time(series, chart, L, R) {
    let [d0, d1] = chart.x?.timeDomain ?? extent(series.flatMap((s) => s.xs))
    if (d0 !== null && d0 === d1) [d0, d1] = [d0 - 30_000, d1 + 30_000]
    const map = (t) => L + ((t - d0) / (d1 - d0)) * (R - L)
    const ticks = timeTicks(d0, d1, R - L)
    return {
      kind: 'time',
      attr: d0 === null ? null : `time ${number(d0)} ${number(d1)}`, // exact, never rounded (spec §4.2)
      map,
      inDomain: (t) => t >= d0 && t <= d1,
      key: timeValue,
      text: chart.heading ?? heading,
      order: (a, b) => a - b,
      ticks: ticks.map((t) => [map(t), tickLabel(t, ticks)]),
      describe: (rows) => `X axis time (UTC)${span(rows)}.`,
    }
  },

  linear(series, chart, L, R) {
    const count = Math.max(2, Math.floor((R - L) / 70))
    const fixed = chart.x?.domain
    let d0 = null
    let d1 = null
    let step = 1
    if (fixed && finite(fixed[0]) && finite(fixed[1]) && fixed[0] !== fixed[1]) {
      [d0, d1] = [Math.min(...fixed), Math.max(...fixed)]
      step = nice(d1 - d0, count)
    } else {
      const [lo, hi] = extent(series.flatMap((s) => s.xs))
      if (lo !== null) {
        const [a, b] = widen(lo, hi)
        step = nice(b - a, count)
        d0 = Math.min(clean(Math.floor(a / step) * step), a)
        d1 = Math.max(clean(Math.ceil(b / step) * step), b)
      }
    }
    const map = (v) => L + ((v - d0) / (d1 - d0)) * (R - L)
    const xUnit = chart.x?.unit ?? ''
    return {
      kind: 'linear',
      attr: d0 === null ? null : `linear ${number(d0)} ${number(d1)}`, // drawn through exactly these (spec §4.2)
      map,
      inDomain: (v) => v >= d0 && v <= d1,
      key: number, // the number form; -0 is "0"
      text: chart.x?.format ?? ((v) => number(Number(v.toPrecision(6))) + xUnit),
      order: (a, b) => a - b,
      ticks: d0 === null ? [] : steps(d0, d1, step).map((v) => [map(v), number(v)]),
      describe: () => (d0 === null ? 'No x values.' : `X axis ${number(d0)} to ${number(d1)}${xUnit}.`),
    }
  },

  band(series, chart, L, R) {
    // Categories in order of first appearance across series in mark
    // order; a band row and its bars share {catKey} (spec §4.1).
    const cats = []
    const index = new Map()
    for (const s of series) {
      for (const c of s.xs) {
        if (!index.has(c)) {
          index.set(c, cats.length)
          cats.push(c)
        }
      }
    }
    const bw = (R - L) / Math.max(cats.length, 1)
    const centre = (ci) => L + bw * (ci + 0.5)
    return {
      kind: 'band',
      attr: 'band',
      cats,
      catKeys: keys(cats),
      index,
      bw,
      centre,
      map: (c) => centre(index.get(c)),
      inDomain: () => true,
      key: (c) => c,
      text: (c) => c,
      order: (a, b) => index.get(a) - index.get(b),
      ticks: cats.map((c, ci) => [centre(ci), c]),
      describe: (rows) => `${cats.length} categories${span(rows)}.`,
    }
  },
}

// extent returns [min, max] of the non-null numbers in values, or [null, null].
function extent(values) {
  let lo = Infinity
  let hi = -Infinity
  for (const v of values) {
    if (v === null) continue
    if (v < lo) lo = v
    if (v > hi) hi = v
  }
  return lo <= hi ? [lo, hi] : [null, null]
}

const span = (rows) => (rows.length ? ` from ${rows[0].t} to ${rows.at(-1).t}` : '')

// timeTicks returns tick times on a whole step, about one per 70 px.
function timeTicks(d0, d1, plotWidth) {
  if (d0 === null) return []
  const step = TIME_STEPS.find((s) => (d1 - d0) / s <= plotWidth / 70) ?? TIME_STEPS.at(-1)
  const out = []
  for (let t = Math.ceil(d0 / step) * step; t <= d1; t += step) out.push(t)
  return out
}

function tickLabel(t, ticks) {
  const step = ticks.length > 1 ? ticks[1] - ticks[0] : 60_000
  if (step >= 86_400_000) return heading(t).split(',')[0]
  return clock(t, step < 60_000)
}

// ---- Stage 2: y mappers ---------------------------------------------------------

const yMappers = {
  // linear is the y scale: the given domain, or the extent of every
  // drawn edge and rule on nice ticks, with zero in it for bars, areas,
  // waterfalls and y.zero. A waterfall's edges are its running totals, so
  // every one is in the domain.
  linear(series, rules, axis, T, B) {
    let lo = Infinity
    let hi = -Infinity
    const take = (v) => {
      if (!finite(v)) return
      if (v < lo) lo = v
      if (v > hi) hi = v
    }
    for (const s of series) {
      s.lo.forEach(take)
      s.hi.forEach(take)
    }
    rules.forEach((r) => take(r.y))
    if (lo > hi) [lo, hi] = [0, 1]
    if (axis.zero || series.some((s) => s.type === 'bar' || s.type === 'area' || s.type === 'waterfall')) [lo, hi] = [Math.min(lo, 0), Math.max(hi, 0)]
    if (lo === hi) [lo, hi] = [lo - 1, hi + 1] // a degenerate domain is widened (spec §4.2)
    const count = Math.max(2, Math.floor((B - T) / 32))
    let y0, y1, step
    if (axis.domain) {
      [y0, y1] = axis.domain
      step = nice(y1 - y0, count)
    } else {
      step = nice(hi - lo, count)
      y0 = clean(Math.floor(lo / step) * step)
      y1 = clean(Math.ceil(hi / step) * step)
    }
    const ticks = []
    for (let v = y0; v <= y1 + step / 1e6; v = clean(v + step)) ticks.push(v)
    return { y0, y1, ticks, fixed: Boolean(axis.domain), map: (v) => B - ((v - y0) / (y1 - y0)) * (B - T) }
  },
}

// project maps a series' edges to viewBox units (NaN where missing) and
// indexes its plotted points by x value: at.get(x) lists them in data
// order.
function project(s, x, y) {
  s.px = s.xs.map((v) => (v === null ? NaN : x.map(v)))
  s.pyLo = s.lo.map((v) => (finite(v) ? y.map(v) : NaN))
  s.pyHi = s.hi.map((v) => (finite(v) ? y.map(v) : NaN))
  s.at = new Map()
  s.px.forEach((px, i) => {
    if (!finite(px) || !finite(s.pyHi[i])) return
    const list = s.at.get(s.xs[i])
    if (list) list.push(i)
    else s.at.set(s.xs[i], [i])
  })
}

const plotted = (s, i) => finite(s.px[i]) && finite(s.pyHi[i])

// ---- Stage 3b: drawers ----------------------------------------------------------

// seriesGroup is one g.hp-series: id {id}-s-{key}, colour slot hp-sN, and
// the full name in data-hp-series, which a select sends back as hp-series.
function seriesGroup(id, s, content) {
  return `<g id="${xmlAttr(id)}-s-${s.key}" class="hp-series hp-s${s.slot}" data-hp-series="${xmlAttr(s.name)}">${content}</g>`
}

// linePath joins (xs[i], ys[i]), broken at missing points. A point alone
// between gaps is a zero-length segment, which the round cap draws as a dot.
function linePath(xs, ys) {
  let d = ''
  let run = 0
  for (let i = 0; i <= xs.length; i++) {
    const ok = i < xs.length && finite(xs[i]) && finite(ys[i])
    if (!ok) {
      if (run === 1) d += `L${num(xs[i - 1])},${num(ys[i - 1])}`
      run = 0
      continue
    }
    d += `${run ? 'L' : 'M'}${num(xs[i])},${num(ys[i])}`
    run++
  }
  return d
}

const LINE_ATTRS = 'fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" stroke-linecap="round"'

// ---- Values with parts (spec §3.5) ----------------------------------------------
//
// A waterfall step's value holds two numbers, its change and its running
// total, written as parts: "Change +30; Total 130", "Total 110" for a
// total step, "–" for a skipped one. Tips, native titles and the table
// all read a point through parts and pointValue, so the table's part
// columns always join back to the value in the metadata.

// PART_LABELS are the labels of a mark's parts, in order ('' would be an
// unlabelled main value). Part labels are presentation; these are the
// reference's English words.
const PART_LABELS = { waterfall: ['Change', 'Total'] }

// partLabels returns the labels of s's parts, or undefined when its values
// are plain numbers.
const partLabels = (s) => PART_LABELS[s.type]

// waterfallValue formats a waterfall value as ctx.fmt does, with U+2212
// for the minus sign (a custom y.format is used as is, as in Go).
function waterfallValue(ctx, v) {
  const t = ctx.fmt(v)
  return !ctx.chart.y?.format && t.startsWith('-') ? MINUS + t.slice(1) : t
}

// signed writes a change with its sign: "+30" for an increase, as
// waterfallValue for a decrease ("−20") or no change ("0").
function signed(ctx, v) {
  const t = waterfallValue(ctx, v)
  return v > 0 && !t.startsWith('+') ? '+' + t : t
}

// parts returns point i of s as one value per part label, null for a part
// with no value; i undefined is a point with no data, and every part is
// missing. A total step has no change, and a skipped step neither.
function parts(ctx, s, i) {
  if (i === undefined || !finite(s.total?.[i])) return [null, null]
  const out = [s.totals?.[i] ? null : signed(ctx, s.ys[i]), waterfallValue(ctx, s.total[i])]
  return out.map((t) => (t === DASH ? null : t)) // a formatter's dash is no value
}

// pointValue is the value of point i of s as tips, native titles and the
// table read it: its parts joined (joinParts, Appendix B), or its y value.
function pointValue(ctx, s, i) {
  const labels = partLabels(s)
  if (!labels) return ctx.fmt(s.ys[i])
  const values = parts(ctx, s, i)
  return joinParts(labels.map((l, j) => [l, values[j]]))
}

// pointTitle is a dot's native tooltip, "{series} · {x}: {value}" (spec
// §3.7), with its label before the x value.
function pointTitle(ctx, s, i) {
  const label = s.labels?.[i]
  return `${s.name} · ${label ? `${label} · ` : ''}${ctx.x.text(s.xs[i])}: ${ctx.fmt(s.ys[i])}`
}

const drawers = {
  line(ctx, s) {
    const d = linePath(s.px, s.pyHi)
    return d && `<path class="hp-line" d="${d}" ${LINE_ATTRS}/>`
  },

  // area fills between its lower and upper edges, run by run (a run of
  // one point encloses nothing), and draws a line on the upper edge.
  area(ctx, s) {
    let d = ''
    const ok = (i) => i < s.px.length && finite(s.px[i]) && finite(s.pyHi[i]) && finite(s.pyLo[i])
    for (let i = 0; i < s.px.length; i++) {
      if (!ok(i)) continue
      let j = i
      while (ok(j + 1)) j++
      if (j > i) {
        for (let k = i; k <= j; k++) d += `${k === i ? 'M' : 'L'}${num(s.px[k])},${num(s.pyHi[k])}`
        for (let k = j; k >= i; k--) d += `L${num(s.px[k])},${num(s.pyLo[k])}`
        d += 'Z'
      }
      i = j
    }
    const fill = d && `<path class="hp-area" d="${d}" fill="currentColor" fill-opacity="0.1"/>`
    return fill + drawers.line(ctx, s)
  },

  // bar draws one column per category: side by side within the band when
  // grouped, one column when stacked. Bar ids are
  // {id}-b-{seriesKey}-{catKey} (spec §4.1); the <title> child is the
  // native tooltip without script (spec §3.7).
  bar(ctx, s) {
    const { x } = ctx
    const group = x.bw * 0.72
    const n = ctx.stacked ? 1 : ctx.bars.length
    const gi = ctx.stacked ? 0 : ctx.bars.indexOf(s)
    const barW = group / n
    return s.xs.map((c, i) => {
      if (!plotted(s, i)) return '' // a missing value has no bar
      const ci = x.index.get(c)
      const x0 = x.centre(ci) - group / 2 + gi * barW + 1
      let from = s.pyLo[i]
      const to = s.pyHi[i]
      // A stacked segment leaves a gap above (or below) the one it sits on.
      if (ctx.stacked && s.lo[i] !== 0) from = to <= from ? Math.max(from - STACK_GAP, to) : Math.min(from + STACK_GAP, to)
      const [top, base] = [Math.min(from, to), Math.max(from, to)]
      return `<path id="${xmlAttr(ctx.id)}-b-${s.key}-${x.catKeys[ci]}" class="hp-bar" ` +
        `d="M${num(x0)},${num(base)}V${num(top)}H${num(x0 + Math.max(barW - 2, 1))}V${num(base)}Z" fill="currentColor">` +
        `<title>${xmlText(`${s.name} · ${c}: ${pointValue(ctx, s, i)}`)}</title></path>`
    }).join('')
  },

  // waterfall draws one floating bar per drawn step, at the width of a
  // single bar, after a 1 px link between each two drawn neighbours at the
  // running total. A link leaves the left step's bar and reaches the right
  // one across any skipped steps, which carry the total over; its id is
  // {id}-l-{catKey} of the left step (spec §4.1). A bar's id is
  // {id}-b-{seriesKey}-{catKey} and its class says the direction without
  // hue: hp-total (from zero), hp-down (filled) or hp-up (hollow, also no
  // change), the hollow one inset by half its stroke so both kinds have one
  // outer size. Every bar is the same M V H V Z commands, so CSS can
  // interpolate d when a step changes direction.
  waterfall(ctx, s) {
    const { x } = ctx
    const i0 = xmlAttr(ctx.id)
    const group = x.bw * 0.72
    const thick = Math.max(group - 2, 1)
    const ci = (i) => x.index.get(s.xs[i])
    const left = (i) => x.centre(ci(i)) - group / 2 + 1
    const drawn = s.xs.map((c, i) => i).filter((i) => plotted(s, i))
    const links = drawn.slice(1).map((i, j) => {
      const p = drawn[j]
      return `<path id="${i0}-l-${x.catKeys[ci(p)]}" class="hp-link" d="M${num(left(p) + thick)},${num(s.pyHi[p])}H${num(left(i))}" ` +
        'fill="none" stroke="currentColor" stroke-width="1"/>'
    })
    const bars = drawn.map((i) => {
      const cls = s.totals?.[i] ? 'hp-total' : s.ys[i] < 0 ? 'hp-down' : 'hp-up'
      let [x0, x1] = [left(i), left(i) + thick]
      let [top, base] = [Math.min(s.pyLo[i], s.pyHi[i]), Math.max(s.pyLo[i], s.pyHi[i])]
      let paint = 'fill="currentColor"'
      if (cls === 'hp-up') {
        const dx = Math.min(UP_STROKE / 2, (x1 - x0) / 2)
        const dy = Math.min(UP_STROKE / 2, (base - top) / 2)
        x0 += dx
        x1 -= dx
        top += dy
        base -= dy
        paint = `fill="none" stroke="currentColor" stroke-width="${UP_STROKE}"`
      }
      return `<path id="${i0}-b-${s.key}-${x.catKeys[ci(i)]}" class="hp-bar ${cls}" ` +
        `d="M${num(x0)},${num(base)}V${num(top)}H${num(x1)}V${num(base)}Z" ${paint}>` +
        `<title>${xmlText(`${s.name} · ${s.xs[i]}: ${pointValue(ctx, s, i)}`)}</title></path>`
    })
    return links.join('') + bars.join('')
  },

  dot(ctx, s) {
    return s.xs.map((xv, i) => (plotted(s, i)
      ? `<circle class="hp-dot" cx="${num(s.px[i])}" cy="${num(s.pyHi[i])}" r="${DOT_R}" fill="currentColor" stroke="#fff" stroke-width="2">` +
        `<title>${xmlText(pointTitle(ctx, s, i))}</title></circle>`
      : '')).join('')
  },

  // rule is a horizontal reference line across the plot, labelled at its
  // right end. It is not a series: no slot, no legend, no tips. A rule
  // outside a fixed y domain is not drawn.
  rule(ctx, r) {
    const { y, L, R } = ctx
    if (!finite(r.y) || (y.fixed && (r.y < Math.min(y.y0, y.y1) || r.y > Math.max(y.y0, y.y1)))) return ''
    const py = Math.round(y.map(r.y)) + 0.5
    const line = `<line class="hp-rule" x1="${num(L)}" x2="${num(R)}" y1="${num(py)}" y2="${num(py)}" stroke="currentColor" stroke-opacity="0.5"/>`
    if (!r.label) return line
    const ly = py - 5 >= 12 ? py - 5 : py + 15 // above the line, or below it with no room
    return line + `<text class="hp-rule-label" x="${num(R)}" y="${num(ly)}" text-anchor="end" fill="currentColor" fill-opacity="0.7">${xmlText(r.label)}</text>`
  },
}

// labelsSvg is the content of g.hp-labels, which the slide does not move
// (spec §6.8.3): an end dot on each line's and area's newest visible
// point, dot labels, and "No data" on a chart with nothing plotted.
function labelsSvg(ctx) {
  const out = []
  for (const s of ctx.series) {
    if (s.type !== 'line' && s.type !== 'area') continue
    const j = s.xs.findLastIndex((xv, j) => plotted(s, j) && ctx.x.inDomain(xv))
    if (j >= 0) out.push(`<circle class="hp-end hp-s${s.slot}" cx="${num(s.px[j])}" cy="${num(s.pyHi[j])}" r="${DOT_R}" fill="currentColor" stroke="#fff" stroke-width="2"/>`)
  }
  for (const l of placeDotLabels(ctx)) {
    out.push(`<text class="hp-label hp-dot-label" x="${num(l.x)}" y="${num(l.y)}" dy="0.32em" text-anchor="${l.anchor}" fill="currentColor" fill-opacity="0.7">${xmlText(l.text)}</text>`)
  }
  if (!ctx.series.some((s) => s.at.size)) {
    out.push(`<text class="hp-label hp-empty" x="${num((ctx.L + ctx.R) / 2)}" y="${num((ctx.T + ctx.B) / 2)}" dy="0.32em" text-anchor="middle" fill="currentColor" fill-opacity="0.7">No data</text>`)
  }
  return out.join('')
}

// placeDotLabels puts each dot label beside its point: right, else left,
// above or below, skipping one that would leave the plot or cover a dot
// or a label already placed.
function placeDotLabels(ctx) {
  const { L, R, T, B } = ctx
  const dots = ctx.series.filter((s) => s.type === 'dot')
  if (!dots.some((s) => s.labels)) return []
  const r = DOT_R + 0.5
  const boxes = []
  for (const s of dots) {
    s.px.forEach((px, i) => {
      if (plotted(s, i)) boxes.push([px - r, s.pyHi[i] - r, px + r, s.pyHi[i] + r])
    })
  }
  const hits = (b) => boxes.some((o) => b[0] < o[2] && o[0] < b[2] && b[1] < o[3] && o[1] < b[3])
  const out = []
  for (const s of dots) {
    for (let i = 0; i < s.xs.length; i++) {
      const text = s.labels?.[i]
      if (!text || !plotted(s, i) || !ctx.x.inDomain(s.xs[i])) continue
      const [px, py] = [s.px[i], s.pyHi[i]]
      const w = textWidth(text)
      const gap = DOT_R + 4
      const tries = [
        [px + gap, py, 'start', px + gap, px + gap + w],
        [px - gap, py, 'end', px - gap - w, px - gap],
        [px, py - 14, 'middle', px - w / 2, px + w / 2],
        [px, py + 14, 'middle', px - w / 2, px + w / 2],
      ]
      for (const [lx, ly, anchor, x0, x1] of tries) {
        const b = [x0, ly - 6, x1, ly + 6]
        if (b[0] < L || b[2] > R || b[1] < T - 6 || b[3] > B + 6 || hits(b)) continue
        boxes.push(b)
        out.push({ text, x: lx, y: ly, anchor })
        break
      }
    }
  }
  return out
}

function legendSvg(series) {
  let x = 0
  const items = series.map((s) => {
    const item = `<g class="hp-legend-item"><rect class="hp-key hp-s${s.slot}" x="${num(x)}" y="4" width="10" height="10" rx="2" fill="currentColor"/>` +
      `<text class="hp-legend-label" x="${num(x + 16)}" y="9" dy="0.32em" fill="currentColor" fill-opacity="0.7">${xmlText(s.name)}</text></g>`
    x += 16 + textWidth(s.name) + 14
    return item
  })
  return `<g class="hp-legend" aria-hidden="true">${items.join('')}</g>`
}

// ---- Stage 4: the mode chooser and the tips writers -----------------------------

/**
 * chooseMode returns the hover mode of spec §3.5: "band" if any series is
 * a bar or a waterfall; otherwise "x" if any is a line or an area, or
 * there are none; otherwise (only dots) "xy". Rules are not series and do
 * not count.
 */
export function chooseMode(series) {
  if (series.some((s) => BAND_KINDS.has(s.type))) return 'band'
  if (!series.length || series.some((s) => s.type === 'line' || s.type === 'area')) return 'x'
  return 'xy'
}

// xColumns returns the distinct x values that some series has a plotted
// point at, in axis order. A point outside the domain (the overscan point
// of a sliding window) is drawn but has no column and no row (spec §3.5,
// §4.4).
function xColumns(ctx) {
  const seen = new Set()
  for (const s of ctx.series) {
    for (const xv of s.at.keys()) if (ctx.x.inDomain(xv)) seen.add(xv)
  }
  return [...seen].sort(ctx.x.order)
}

// entries is one [slot, name, value] per series at x value xv, "–" where
// a series has none. Several points of a series at one x list every
// value, joined by ", "; a dot's labels there follow the series name. A
// value with parts (a waterfall step) is its parts joined (pointValue).
function entries(ctx, xv) {
  return ctx.series.map((s) => {
    const at = s.at.get(xv)
    if (!at) return [s.slot, s.name, DASH]
    const labels = at.map((i) => s.labels?.[i]).filter(Boolean)
    return [s.slot, labels.length ? `${s.name} · ${labels.join(', ')}` : s.name, at.map((i) => pointValue(ctx, s, i)).join(', ')]
  })
}

const tipsWriters = {
  // x: the pointer snaps to the nearest x column; every row lists every series.
  x(ctx) {
    const { x } = ctx
    const xs = ctx.columns.map((xv) => round2(x.map(xv)))
    const rows = ctx.columns.map((xv) => ({ t: x.text(xv), k: x.key(xv), v: entries(ctx, xv) }))
    return { mode: 'x', xs, bw: 0, top: ctx.T, bottom: ctx.B, rows }
  },

  // band: the band under the pointer; one row per category.
  band(ctx) {
    const { x } = ctx
    const xs = x.cats.map((c, ci) => round2(x.centre(ci)))
    const rows = x.cats.map((c) => ({ t: c, k: c, v: entries(ctx, c) }))
    return { mode: 'band', xs, bw: round2(x.bw), top: ctx.T, bottom: ctx.B, rows }
  },

  // xy: the nearest point; one row per plotted point inside the x domain,
  // series by series in mark order, data order within a series. A label
  // heads the row, ahead of the x value.
  xy(ctx) {
    const pts = []
    const rows = []
    for (const { s, points } of pointList(ctx)) {
      for (const i of points) {
        const label = s.labels?.[i]
        const xText = ctx.x.text(s.xs[i])
        pts.push([round2(s.px[i]), round2(s.pyHi[i])])
        rows.push({ t: label ? `${label} · ${xText}` : xText, k: ctx.x.key(s.xs[i]), v: [[s.slot, s.name, ctx.fmt(s.ys[i])]] })
      }
    }
    return { mode: 'xy', pts, rows }
  },
}

// pointList returns each series with the indexes of its points in mode xy.
function pointList(ctx) {
  return ctx.series.map((s) => ({ s, points: s.xs.map((xv, i) => i).filter((i) => plotted(s, i) && ctx.x.inDomain(s.xs[i])) }))
}

function describe(ctx, rows, unit) {
  const { series, mode, x, y } = ctx
  if (!series.length) return 'Empty chart.'
  if (series[0].type === 'waterfall') return describeWaterfall(ctx, series[0], unit) // drawn alone
  const list = series.map((s) => s.name).join(', ')
  const types = new Set(series.map((s) => s.type))
  const kind = types.size > 1 ? 'Chart' : { line: 'Line chart', area: 'Area chart', bar: 'Bar chart', dot: 'Scatter plot' }[series[0].type]
  const axis = mode === 'xy' ? `${x.describe([])} ${rows.length} points.` : x.describe(rows)
  return `${kind} of ${list}. ${axis} Y axis ${number(y.y0)} to ${number(y.y1)}${unit}.`
}

// describeWaterfall describes a waterfall chart as Go does: the series,
// its steps, and, with data, the range of its running total and of its
// changes, then the y axis. Numbers have one decimal and the minus sign.
function describeWaterfall(ctx, s, unit) {
  const { x, y } = ctx
  const n = x.cats.length
  const fig = (v) => {
    const t = number(Math.round(v * 10) / 10)
    return t.startsWith('-') ? MINUS + t.slice(1) : t
  }
  const sign = (v) => (v > 0 ? '+' : '') + fig(v)
  const low = (vs) => vs.reduce((a, v) => Math.min(a, v))
  const high = (vs) => vs.reduce((a, v) => Math.max(a, v))
  let out = `Waterfall chart of ${s.name}`
  if (n === 1) out += ` over 1 step, ${x.cats[0]}`
  else if (n > 1) out += ` over ${n} steps, from ${x.cats[0]} to ${x.cats[n - 1]}`
  out += '.'
  if (!s.at.size) return out + ' No data.'
  const totals = s.total.filter(finite)
  const changes = s.ys.filter((v, i) => finite(s.total[i]) && !s.totals?.[i])
  const [tLo, tHi] = [low(totals), high(totals)]
  out += ` Running total ${tLo === tHi ? fig(tLo) + unit : `from ${fig(tLo)} to ${fig(tHi)}${unit}`}`
  if (changes.length) {
    const [cLo, cHi] = [low(changes), high(changes)]
    out += cLo === cHi ? `; change ${sign(cLo)}${unit}` : `; changes from ${sign(cLo)} to ${sign(cHi)}${unit}`
  }
  return `${out}. Y axis ${number(y.y0)} to ${number(y.y1)}${unit}.`
}

// ---- Stage 5: table writers -----------------------------------------------------

const cell = (v) => (v === DASH
  ? `<td><span aria-hidden="true">${DASH}</span><span class="hp-sr"> no data</span></td>` // screen readers skip a bare dash
  : `<td>${xmlText(v)}</td>`)

const th = (s) => `<th scope="col">${xmlText(s)}</th>`
const xHead = (ctx) => ctx.chart.x?.label ??
  (ctx.series.some((s) => s.type === 'waterfall') ? 'Step' : { time: 'Time', band: 'Category', linear: 'X' }[ctx.x.kind])
const tableStart = (ctx) => `<table class="hp-table" id="${xmlAttr(ctx.id)}-table"><caption>${xmlText(ctx.chart.title ?? '')}</caption>`

const tableWriters = {
  // flat is the table of modes x and band (spec §3.8): one row per hover
  // row, in the same order with the same values, and one column per
  // series. Row ids are {id}-r-{rowKey}, the rows' keys as one key set
  // (spec §4.1), so in mode band a row and its bars share {catKey}. A
  // series with parts (a waterfall) has one column per part instead,
  // th[data-hp-part] headed by its label, each cell one part's value or
  // the missing form, so the cells join back to the row's value (spec
  // §3.8). A waterfall is its chart's only series, so the header is
  // always one row (two rows, with a colgroup per series, are for charts
  // with several series with parts).
  flat(ctx, rows) {
    const i = xmlAttr(ctx.id)
    const labelled = ctx.series.some((s) => s.labels)
    const rowKeys = keys(rows.map((r) => r.k))
    const labels = (xv) => ctx.series.flatMap((s) => (s.at.get(xv) ?? []).map((n) => s.labels?.[n]).filter(Boolean)).join(', ')
    const heads = ctx.series.map((s) => partLabels(s)
      ?.map((l) => `<th scope="col" data-hp-part="${xmlAttr(l)}">${xmlText(l || s.name)}</th>`).join('') ?? th(s.name))
    const cells = (r, xv) => ctx.series.map((s, si) => (partLabels(s)
      ? parts(ctx, s, s.at.get(xv)?.[0]).map((v) => cell(v ?? DASH)).join('')
      : cell(r.v[si][2]))).join('')
    return tableStart(ctx) +
      `<thead><tr>${labelled ? th('Label') : ''}${th(xHead(ctx))}${heads.join('')}</tr></thead><tbody>` +
      rows.map((r, j) => `<tr id="${i}-r-${rowKeys[j]}">${labelled ? `<td>${xmlText(labels(ctx.columns[j]))}</td>` : ''}` +
        `<th scope="row">${xmlText(r.t)}</th>${cells(r, ctx.columns[j])}</tr>`).join('') +
      '</tbody></table>'
  },

  // point is the table of a chart of only dots: one row per point, in the
  // metadata's order. Row ids are {id}-r-{seriesKey}-{key}, with one key
  // set per series (spec §4.1).
  point(ctx) {
    const i = xmlAttr(ctx.id)
    const labelled = ctx.series.some((s) => s.labels)
    const multi = ctx.series.length > 1
    let body = ''
    for (const { s, points } of pointList(ctx)) {
      const rowKeys = keys(points.map((n) => ctx.x.key(s.xs[n])))
      points.forEach((n, j) => {
        body += `<tr id="${i}-r-${s.key}-${rowKeys[j]}">${labelled ? `<td>${xmlText(s.labels?.[n] ?? '')}</td>` : ''}` +
          `${multi ? `<td>${xmlText(s.name)}</td>` : ''}<th scope="row">${xmlText(ctx.x.text(s.xs[n]))}</th>${cell(ctx.fmt(s.ys[n]))}</tr>`
      })
    }
    return tableStart(ctx) +
      `<thead><tr>${labelled ? th('Label') : ''}${multi ? th('Series') : ''}${th(xHead(ctx))}${th(ctx.chart.y?.label ?? 'Y')}</tr></thead><tbody>` +
      body + '</tbody></table>'
  },
}
