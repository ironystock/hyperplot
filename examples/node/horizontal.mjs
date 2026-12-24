// horizontal.mjs: a chart with horizontal set, whose categories run down
// the left and whose values run along the bottom, as Go's
// plot/horizontal.go draws it. It is read in hover mode "el" (spec
// §3.5.1): a category's target is its row band (rows.mjs), under the marks,
// and the chart has no x or y scale that the client could read, so it is
// neither brushed nor slid.
//
// render.mjs runs its own stages for such a chart (layOutTurned and
// drawTurned): the mark list, the edges, the rows and the table are those of
// an upright one. This file holds what the exchange changes: which marks may be drawn, the
// layout, the value scale, the shapes of bars and boxes, and the places of
// rules, ranges and their labels. A series' px is its place down the plot,
// and its pyLo and pyHi are places across it.
import { hasTarget } from './bullet.mjs'
import { barPath, divergingDomain } from './diverging.mjs'
import { DUMBBELL_R } from './dumbbell.mjs'
import { compact, finite, markName, num, SHARED } from './common.mjs'
import { wrapLegend } from './elements.mjs'
import { fixedLogDomain, logDomain, logMap, logTicks, niceLog, withinDecade } from './log.mjs'
import { autoHeight, bands, BAR_GAP, BAR_WIDTH, MIN_ROW, rowLabels, ROW_PAD, ROW_TEXT, sideBySide, thin } from './rows.mjs'
import { symbolReach } from './symbols.mjs'
import { textWidth, truncate } from './textwidth.mjs'
import { fixedDomain, roundDomain, roundTicks, thinSteps } from './ticks.mjs'
import { keys, number, xmlAttr, xmlText } from './wire.mjs'

const F = 12 // the font size
const TOP = 8 // px between the header and the plot
const VALUE_AXIS = F + 10 // the height of the value ticks under the plot
const VALUE_SPACING = 90 // px of the plot per value tick
const TICK_GAP = 12 // the least room between two tick labels
const MIN_RIGHT = 12
const DOT_R = 4
const BAR_RADIUS = 4 // of a bar's two corners at its data end
const TOP_LABEL_GAP = 5 // between the plot and the labels above it
const LABEL_GAP = 4 // on each side of such a label
const BOX_STROKE = 1.5
const OUTLIER_R = 3
const MAX_OUTLIER_TITLES = 50 // per box, so that a huge sample cannot write a title each
const MAX_PX = 1e6

const levels = (series) => series.some((s) => s.type === 'diverging') // whose values are magnitudes on both sides of a line
const clampPx = (v) => Math.min(Math.max(v, -MAX_PX), MAX_PX)
const crisp = (v) => Math.round(v) + 0.5 // a 1 px line on a half pixel covers one row of them

const DRAWN = ['bar', 'box', 'bullet', 'diverging', 'dot', 'dumbbell', 'funnel', 'units', 'rule', 'rulex', 'spanx', 'spany']

/**
 * checkHorizontal checks that every mark of a chart with horizontal can be
 * drawn with the axes exchanged, as Go's checkHorizontal does. It names the
 * marks that can, so that a new mark is refused until someone has worked
 * out what the exchange means for it, and judges a column by its kind, not
 * by its values, so that a live chart does not fail on its first point.
 */
export function checkHorizontal(chart) {
  for (const [mi, m] of (chart.marks ?? []).entries()) {
    const fail = (msg) => new RangeError(`render: ${markName(m, mi)}: a horizontal chart ${msg}`)
    if (!DRAWN.includes(m.type)) {
      const what = ['bins', 'cells'].includes(m.type) ? m.type : `${m.type === 'area' ? 'an' : 'a'} ${m.type}`
      throw fail(`cannot draw ${what}; it draws bar, box, bullet, diverging, dot, dumbbell, funnel and units`)
    }
    // A spany's from and to are numbers.
    for (const v of [m.x, m.type === 'spanx' && m.from, m.type === 'spanx' && m.to]) if (v?.times || v?.floats) throw fail('needs categories x values')
  }
}

// rowHeight is the height of one category's row in a chart without a
// height: what its widest marks take side by side, and never less than its
// label or a pointer's target. A symbol or a bubble counts whether its
// point is drawn or not.
function rowHeight(series, stacked, bubble) {
  const bars = levels(series) ? 1 : series.filter((s) => s.type === 'bar' || s.type === 'bullet').length
  const boxes = series.filter((s) => s.type === 'box').length
  const reach = Math.max(0, ...series.filter((s) => s.type === 'dot' || s.type === 'dumbbell').map((s) => (s.size ? bubble.radius
    : s.type === 'dumbbell' ? symbolReach(s.symbol, DUMBBELL_R) : Math.max(DOT_R, symbolReach(s.symbol, DOT_R), ...(s.symbols ?? []).map((y) => symbolReach(y, DOT_R))))))
  return Math.max(Math.max(Math.max(stacked ? Math.min(bars, 1) : bars, boxes) * BAR_WIDTH, 2 * reach) + ROW_PAD, ROW_TEXT, MIN_ROW)
}

/**
 * layoutTurned lays a horizontal chart out: { height, T, B, L, R, legend
 * (its svg), topRow (whether labels stand above the plot), names (the
 * rows' labels), band (bands), y (the value scale) }.
 *
 * p is a chart render() has prepared, items its legend's (wrapLegend's), and
 * fit the domain the bubbles need, [lo, hi, step], or null.
 */
export function layoutTurned({ chart, margins, series, rules, annots, bubble, x: { cats }, y: ask }, items, fit) {
  const { width = 640 } = chart
  // The labels of vertical lines and ranges are too close to the first bar
  // to stand inside the plot: they have a row above it, which stays while
  // the data changes.
  let row = rules.some((r) => r.label) || annots.some((a) => a.type === 'spany' && a.label) ? F : 0
  let budget = Infinity
  if (chart.height !== undefined) {
    budget = (chart.height - VALUE_AXIS) / 2 - TOP
    if (row > budget) row = 0
    budget -= row
  }
  const legend = wrapLegend(items, width, budget)
  const T = Math.max(legend.height + row + TOP, margins?.top ?? 0)
  const below = Math.max(VALUE_AXIS, margins?.bottom ?? 0)
  const height = chart.height ?? autoHeight(T + Math.max(cats.length, 1) * rowHeight(series, chart.stack, bubble) + below)
  const B = Math.max(height - below, T + 1)
  const band = bands(cats.length, T, B)
  const names = rowLabels(cats, band, width)
  const L = Math.max(names.width, margins?.left ?? 0)

  // The width of the plot sets the value ticks, and a last tick whose label
  // would pass its right end widens the margin there, once.
  const values = ask.centred ? divergingDomain([ask.lo, ask.hi]) : [ask.lo, ask.hi]
  const scale = (right) => {
    const R = Math.max(width - right, L + 1)
    return { R, y: valueScale(chart.y ?? {}, values, ask.zero, L, R, width, fit, levels(series)) }
  }
  const right = Math.max(MIN_RIGHT, margins?.right ?? 0)
  let { R, y } = scale(right)
  const last = y.ticks.at(-1)
  const need = last ? Math.min(last.px + last.w / 2 - R, width / 4) : 0
  if (need > right) ({ R, y } = scale(need))
  return { height, T, B, L, R, legend: legend.svg, topRow: row > 0, names, band, y }
}

// valueScale maps values to L to R: { y0, y1, map, step (its ticks'), ticks:
// [{ px, text, w, anchor }], ... }. An automatic domain is rounded outward
// to whole ticks, about one per VALUE_SPACING px, and holds zero for bars,
// or for y.zero; one the bubbles set (fit) is used as it is. Where values are
// magnitudes on both sides of zero, so are the labels.
function valueScale(axis, [lo, hi], zero, L, R, width, fit, magnitudes) {
  const shared = axis[SHARED]?.of?.every((v, i) => v === axis.domain?.[i]) ? axis[SHARED].step : null // of a domain that align() widened for bubbles
  const log = Boolean(axis.log)
  const count = Math.max(2, Math.round((R - L) / VALUE_SPACING))
  const given = log ? fixedLogDomain(axis) : fixedDomain(axis, 'y')
  const [y0, y1] = given ?? fit ?? (log ? niceLog(...logDomain(lo, hi)) : roundDomain(lo, hi, zero, count))
  const map = log ? logMap(y0, y1, L, R) : (v) => L + ((v - y0) / (y1 - y0)) * (R - L)
  // Over a decade or more a log axis's ticks each have their own form.
  const decades = log && !withinDecade(y0, y1)
  const write = decades ? compact : number
  const place = (values) => values.map((v) => {
    const [px, text] = [map(v), write(magnitudes ? Math.abs(v) : v)]
    const w = textWidth(text, F)
    // A label that would leave the chart stands beside its tick instead.
    const anchor = px - w / 2 < 0 ? 'start' : px + w / 2 > width ? 'end' : 'middle'
    const from = { start: px, middle: px - w / 2, end: px - w }[anchor]
    return { px, text, w, anchor, from, to: from + w }
  })
  let { values, step } = decades ? { values: logTicks(y0, y1, count), step: 0 } : roundTicks(y0, y1, count)
  let ticks = place(values)
  const kept = given ? shared : fit?.[2]
  if (kept && !log) {
    // A linear domain widened for the bubbles keeps the step it had, so that
    // every tick stays one unless the labels are too close (thinSteps, which
    // counts on even spacing). A log axis takes the ticks of its new domain.
    step = kept
    const widest = Math.max(0, ...place(thinSteps(y0, y1, step, R - L, 0)).map((t) => t.w))
    for (const room of [widest, 1.5 * widest]) {
      ticks = place(thinSteps(y0, y1, step, R - L, room + TICK_GAP))
      if (thin(ticks, TICK_GAP).length === ticks.length) break
    }
  }
  return { y0, y1, map: (v) => clampPx(map(v)), fixed: Boolean(given), extended: Boolean(kept), log, step, ticks: thin(ticks, TICK_GAP) }
}

// valueLine is a line down the plot at v.
const valueLine = (v, { T, B }) => `x1="${num(v)}" x2="${num(v)}" y1="${num(T)}" y2="${num(B)}"`
// zeroLine reports whether the baseline is the zero line: with bars, bullets or diverging bars, when zero is in the domain.
const fromZero = (s) => ['bar', 'bullet', 'diverging'].includes(s.type)
const zeroLine = ({ series, y }) => series.some(fromZero) && y.y0 <= 0 && y.y1 >= 0
const baseline = (ctx) => crisp(zeroLine(ctx) ? ctx.y.map(0) : ctx.L)

/** valueGrid is the content of g.hp-grid: a line per value tick but at the baseline, which is drawn on top. */
export function valueGrid(ctx) {
  const base = baseline(ctx)
  return ctx.y.ticks.map((t) => crisp(t.px)).filter((v) => v !== base).map((v) => `<line ${valueLine(v, ctx)}/>`).join('')
}

/** valueAxis writes g.hp-axis-x: the baseline, down the left of the bars, and the values under the plot. */
export const valueAxis = (ctx) => '<g class="hp-axis hp-axis-x" aria-hidden="true">' +
  (ctx.chart.x?.noLine ? '' : `<line class="hp-baseline" ${valueLine(baseline(ctx), ctx)} stroke="currentColor" stroke-opacity="0.3"/>`) +
  ctx.y.ticks.map((t) => `<text class="hp-tick" x="${num(t.px)}" y="${num(ctx.B + 16)}" text-anchor="${t.anchor}" fill="currentColor" fill-opacity="0.7">${xmlText(t.text)}</text>`).join('') + '</g>'

/**
 * rowAnchors returns the anchor of each category's row: the middle of its
 * band, at the visible end of the mark, or the target, that reaches farthest
 * from the baseline: the plot's edge nearest zero when the domain leaves zero out.
 */
export function rowAnchors(ctx) {
  const { x, y, band, L, R } = ctx
  const inside = (v) => Math.max(L, Math.min(R, v)) // NaN stays NaN
  const base = ctx.series.some(fromZero) ? inside(y.map(0)) : L
  const ends = x.cats.map(() => base)
  for (const s of ctx.series) {
    s.xs.forEach((c, i) => {
      const at = x.index.get(c)
      for (const v of [s.pyLo[i], s.pyHi[i], hasTarget(s, i) ? y.map(s.target[i]) : NaN].map(inside)) if (Math.abs(v - base) > Math.abs(ends[at] - base)) ends[at] = v // never for NaN
    })
  }
  return ends.map((v, i) => [v, band.centre(i)])
}

/**
 * bars draws a horizontal bar per category, from the baseline to a rounded
 * data end: side by side when grouped, one row when stacked, where only the
 * outermost segment each way is rounded. Every bar has the same commands,
 * so that CSS can interpolate d. title(s, i) is a bar's native title.
 */
export function bars(ctx, s, title) {
  const { x, band } = ctx
  const all = ctx.series.filter((o) => o.type === 'bar')
  const { offset, thick } = ctx.stacked ? sideBySide(band, 0, 1) : sideBySide(band, all.indexOf(s), all.length)
  const outer = (c, v) => v !== 0 && !all.slice(all.indexOf(s) + 1).some((o) => {
    const w = o.ys[o.xs.indexOf(c)]
    return o.at.has(c) && (v > 0 ? w > 0 : w < 0)
  })
  return s.xs.map((c, i) => {
    if (!finite(s.pyHi[i])) return ''
    const y = band.start(x.index.get(c)) + offset
    let from = s.pyLo[i]
    const to = s.pyHi[i]
    // A stacked segment leaves a gap beside the one it follows.
    if (ctx.stacked && s.lo[i] !== 0) from = to <= from ? Math.max(from - BAR_GAP, to) : Math.min(from + BAR_GAP, to)
    const d = barPath(true, y, thick, from, to, !ctx.stacked || outer(c, s.ys[i]) ? BAR_RADIUS : 0)
    return `<path id="${xmlAttr(ctx.id)}-b-${s.key}-${x.catKeys[x.index.get(c)]}" class="hp-bar" d="${d}" fill="currentColor"><title>${xmlText(title(s, i))}</title></path>`
  }).join('')
}

/**
 * boxes draws the boxes of s, each with its whiskers and caps as one path,
 * its median and its outliers: the commands of an upright box with x and y
 * exchanged. title(s, i) is a box's native title, outlier(v) an outlier's
 * value.
 */
export function boxes(ctx, s, title, outlier) {
  const { x, y, band } = ctx
  const all = ctx.series.filter((o) => o.type === 'box')
  const { offset, thick } = sideBySide(band, all.indexOf(s), all.length)
  const inset = Math.min(BOX_STROKE / 2, thick / 2)
  const cap = thick / 4
  return s.xs.map((c, i) => {
    const b = s.box[i]
    if (!b.ok || !finite(s.pyHi[i])) return ''
    const top = band.start(x.index.get(c)) + offset
    const [y0, y1, cy] = [top + inset, top + thick - inset, top + thick / 2].map(num)
    const [c0, c1] = [num(top + thick / 2 - cap), num(top + thick / 2 + cap)]
    const [low, q1, med, q3, high] = [b.low, b.q1, b.med, b.q3, b.high].map((v) => num(y.map(v)))
    const key = `${s.key}-${x.catKeys[x.index.get(c)]}`
    const d = `M${q3},${y0}H${q1}V${y1}H${q3}ZM${q1},${cy}H${low}M${low},${c0}V${c1}M${q3},${cy}H${high}M${high},${c0}V${c1}`
    const outliers = b.out.map((v, k) => {
      const circle = `<circle class="hp-outlier" cx="${num(y.map(v))}" cy="${cy}" r="${OUTLIER_R}" fill="none" stroke="currentColor" stroke-width="${BOX_STROKE}"`
      return k < MAX_OUTLIER_TITLES ? `${circle}><title>${xmlText(`${s.name} · ${c}: outlier ${outlier(v)}`)}</title></circle>` : `${circle}/>`
    })
    return `<path id="${xmlAttr(ctx.id)}-b-${key}" class="hp-box" d="${d}" fill="currentColor" fill-opacity="0.12" stroke="currentColor" stroke-width="${BOX_STROKE}"><title>${xmlText(title(s, i))}</title></path>` +
      `<path id="${xmlAttr(ctx.id)}-m-${key}" class="hp-median" d="M${med},${y0}V${y1}" fill="none" stroke="currentColor" stroke-width="2"/>` + outliers.join('')
  }).join('')
}

const SPAN_PAINT = 'fill="currentColor" fill-opacity="0.06"'

/**
 * annotations draws the rules and ranges of a horizontal chart: those of
 * values (rule, spany) stand upright, and those of categories (rulex,
 * spanx) lie across the plot. It returns what render.mjs's annotations
 * does, { svg, labels, inside }, and rules (g.hp-rules' content) and
 * visible (the rules inside the domain, which the description names).
 *
 * The labels of the upright ones share the row above the plot, each
 * centred over its line or range, or beside the line where that would
 * leave the chart or meet a label already placed. The others' stand at the
 * right end of the plot: a rule's above its line, or below it, and a
 * range's inside its top edge. A label without such a place is not drawn;
 * the description names it.
 */
export function annotations(ctx) {
  const { x, y, band, L, R, T, B } = ctx
  const longest = Math.max(40, (R - L) / 2)
  const placed = []
  const free = ([x0, y0, x1, y1]) => placed.every((p) => x1 <= p[0] || p[2] <= x0 || y1 <= p[1] || p[3] <= y0)
  const boxOf = (text, lx, ly, anchor) => {
    const w = textWidth(text, F)
    const x0 = lx - { start: 0, middle: w / 2, end: w }[anchor]
    return [x0, ly - F, x0 + w, ly + 0.2 * F]
  }
  const above = (label, at) => {
    if (!label || !ctx.topRow) return null
    const text = truncate(label, F, longest)
    const w = textWidth(text, F)
    const ly = T - TOP_LABEL_GAP
    for (const [lx, anchor] of [[Math.max(w / 2, Math.min(ctx.width - w / 2, at)), 'middle'], [at, 'start'], [at, 'end']]) {
      const b = boxOf(text, lx, ly, anchor)
      if (b[0] < -0.01 || b[2] > ctx.width + 0.01 || !free([b[0] - LABEL_GAP, b[1], b[2] + LABEL_GAP, b[3]])) continue
      placed.push(b)
      return { text, lx, ly, anchor }
    }
    return null
  }
  const beside = (label, ys, bottom) => {
    const text = truncate(label, F, longest)
    for (const ly of ys) {
      const b = boxOf(text, R, ly, 'end')
      if (b[1] < T || b[3] > bottom || !free(b)) continue
      placed.push(b)
      return { text, lx: R, ly, anchor: 'end' }
    }
    return null
  }
  const label = (l, cls, id = '') => (l ? `<text${id} class="${cls}" x="${num(l.lx)}" y="${num(l.ly)}" text-anchor="${l.anchor}" fill="currentColor" fill-opacity="0.7">${xmlText(l.text)}</text>` : '')

  const visible = ctx.rules.filter((r) => finite(r.y) && r.y >= y.y0 && r.y <= y.y1)
  const rules = visible.map((r) => {
    let at = crisp(y.map(r.y))
    if (at > R) at-- // on the plot's right edge: the half pixel inside it
    return `<line class="hp-rule" ${valueLine(at, ctx)} stroke="currentColor" stroke-opacity="0.5"/>${label(above(r.label, at), 'hp-rule-label')}`
  }).join('')

  const drawn = []
  for (const a of ctx.annots) {
    if (a.keyText === null) continue // a missing end
    if (a.type === 'rulex') {
      if (!x.index.has(a.x)) continue
      const at = crisp(band.centre(x.index.get(a.x)))
      drawn.push({ a, inside: true, cls: 'hp-rule hp-rule-x', el: (attrs) => `<line ${attrs} x1="${num(L)}" x2="${num(R)}" y1="${num(at)}" y2="${num(at)}" stroke="currentColor" stroke-opacity="0.5"/>`, place: () => beside(a.label, [at - TOP_LABEL_GAP, at + F + 3], B) })
    } else if (a.type === 'spanx') {
      const [c0, c1] = [x.index.get(a.from), x.index.get(a.to)]
      if (c0 === undefined || c1 === undefined || c1 < c0) continue
      const top = band.start(c0)
      const bottom = top + Math.max(band.start(c1) + band.bw - top, 1)
      drawn.push({ a, inside: true, cls: 'hp-span', el: (attrs) => `<path ${attrs} d="M${num(L)},${num(top)}H${num(R)}V${num(bottom)}H${num(L)}Z" ${SPAN_PAINT}/>`, place: () => beside(a.label, [top + F + 2], Math.min(B, bottom)) })
    } else {
      if (a.to < a.from) continue
      const x0 = y.map(a.from)
      const x1 = Math.max(y.map(a.to), x0 + 1) // at least 1 px wide
      drawn.push({ a, inside: a.from <= y.y1 && a.to >= y.y0, cls: 'hp-span', el: (attrs) => `<path ${attrs} d="M${num(x0)},${num(T)}H${num(x1)}V${num(B)}H${num(x0)}Z" ${SPAN_PAINT}/>`, place: () => above(a.label, (Math.max(L, x0) + Math.min(R, x1)) / 2) })
    }
  }
  const ids = keys(drawn.map((d) => d.a.keyText)).map((k) => `${xmlAttr(ctx.id)}-a-${k}`)
  const css = (d) => (d.a.css ? ` ${d.a.css}` : '')
  return {
    // No hp-xa: a category has no place along x, and the plot never slides.
    svg: drawn.map((d, i) => d.el(`id="${ids[i]}" class="${d.cls}${css(d)}"`)).join(''),
    labels: drawn.map((d, i) => (d.inside && d.a.label ? label(d.place(), 'hp-label hp-rule-label', ` id="${ids[i]}-l"`) : '')).join(''),
    inside: drawn.filter((d) => d.inside).map((d) => d.a),
    shapes: [],
    rules,
    visible,
  }
}
