// render.mjs: draws one frame of a chart as hx-plot SVG markup, and its table.
//
// A chart is described the way the conformance fixtures describe one
// (spec/conformance/*/input.json), with times as epoch ms:
//
//   { id, title, width, height, animate, stack, equalScale, horizontal,
//     x: { timeDomain: [t0, t1], domain: [x0, x1], label, noLine, log,   // optional: the exact x window
//          categories: ['Mon', 'Tue'] },   // or every category, in order (categories.mjs)
//     minMargins: { top, right, bottom, left },  // optional: the least room around the plot (margins.mjs)
//     y: { unit: ' ms', domain: [lo, hi], zero: true, label, log },
//     bubble: { max: 5000, radius: 16, label: 'Requests', unit: '' },  // optional: the bubbles' scale
//     marks: [{ type: 'line', name: 'p50', x: { times: [...] }, y: [42, null, ...] },   // points, endLabels
//             { type: 'bar', name: '2026', x: { categories: ['Q1', ...] }, y: [...], slot: 2 },
//             { type: 'dot', name: 'GET', x: { floats: [1, 2] }, y: [10, 30], labels: ['a', ''] },
//             { type: 'dot', name: 'eu', x: { floats: [1, 2] }, y: [40, 60], size: [5000, null] },
//             { type: 'area', name: 'cpu', x: { times: [...] }, y: [...], base: [...] },
//             { type: 'rule', y: 50, label: 'target' },
//             { type: 'waterfall', name: 'Cash', x: { categories: ['Opening', 'Sales', ...] },
//               y: [100, 30, ...], totals: [true, false, ...] },
//             { type: 'box', name: 'A', x: { categories: ['eu', 'us'] },
//               samples: [[1, 2, ...], [...]] },   // or stats: [[low, q1, median, q3, high], ...]
//             { type: 'box', name: 'B', x: { categories: ['eu', 'us'] }, samples: [...], minMax: true },
//             { type: 'candle', name: 'ACME', x: { times: [...] },   // or floats, or categories
//               open: [...], high: [...], low: [...], close: [...] },
//             { type: 'bullet', name: 'Revenue', x: { categories: ['North', 'South'] },
//               y: [310, null], target: [250, 200], ranges: [{ to: 150, label: 'Poor' }, ...] },
//             { type: 'dumbbell', name: '2020', x: { categories: ['Ohio', 'Iowa'] }, y: [46, 58] },
//             { type: 'diverging', name: 'Agree', x: { categories: ['Service', 'Prices'] }, y: [40, null] },
//             { type: 'bins', name: 'Requests', edges: { floats: [0, 10, 20] },   // or times
//               y: [3, 8] }] }
//
// A pie (type 'pie') is drawn alone, by pie.mjs, which describes it, as is a
// funnel (type 'funnel') by funnel.mjs, a gauge (type 'gauge') by gauge.mjs,
// a heatmap (type 'heatmap') by heatmap.mjs, one or more treemaps (type
// 'treemap', a group each) by treemap.mjs, radars (type 'radar') by
// radar.mjs, and units (type 'units') by units.mjs.
//
// horizontal: true exchanges the axes of a chart of bars, boxes, bullets,
// dumbbells, diverging bars or dots on categories: the categories run down the left, the values along the
// bottom, a rule or a spany stands upright, a rulex or a spanx lies across,
// and without a height the chart is as high as its rows need. x still means
// the categories and y the values. Any other mark, and any other kind of x,
// is an error (horizontal.mjs). A funnel and units always run down, so they
// ignore it.
//
// slot optionally pins a series' colour (hp-s1 to hp-s8). class optionally
// gives a data mark author classes (spec §3.3), space-separated names a
// page's own stylesheet styles that series by: written, after the hp-*
// classes, on its series group, its legend keys and its end dot, as Go's
// Class is (authorClass). An area fills
// down to zero, or to base when given; stack: true stacks bars (by
// category, positive and negative values apart) and areas (in mark order,
// matched by x) instead of grouping or overlapping them. A rule is a
// horizontal reference line, not a series. All marks of a chart share one
// kind of x (times, floats or categories); bars, waterfalls and bullets
// need categories. A waterfall draws a running total as floating bars, one
// step per category: y is each step's change, and totals optionally marks
// total steps, drawn from zero to the running total after adding a valid
// y there (an opening balance; a missing y is a pure subtotal). A missing
// change skips its step, and the total carries over. A waterfall is the
// chart's only data mark (rules may join it), and stack does not apply.
// A bullet sets one bar per category, y, against a target and a row of up to
// 5 ranges (bullet.mjs). Its category reads even without a value, and it is
// its chart's only data mark too. The y domain holds zero, every target and
// the end of every range.
// Two to eight dumbbells over the same categories are a dot each per category
// and a line from the lowest to the highest (dumbbell.mjs); two to eight
// diverging bars are the levels of a scale, stacked away from a centre line
// (diverging.mjs). Each shares its chart only with its own kind, rules and
// annotations.
// A line's points draws a dot on each of its points, on any x, and its
// endLabels writes its name and value beside its first point and its last,
// on categories (endlabels.mjs): lines over two, all with both, are a slope
// chart.
// A box summarizes each category: from samples (one array per category)
// by R-7 quartiles and Tukey's 1.5 IQR fences, with the samples beyond
// them drawn as outliers (minMax: whiskers to the extremes instead, no
// outliers), or from stats, precomputed [low, q1, median, q3, high]. Boxes
// stand side by side at grouped-bar width, share a chart only with other
// boxes and rules, need categories, and ignore stack; the y domain covers
// whiskers and outliers and does not force zero. A stats entry with a
// missing number is no data; one out of order is not drawn, and the
// description counts it.
// A candle draws one candlestick per x value (times, floats or
// categories, each at most once): a wick from low to high and a body from
// open to close, hollow when it closes at or above its open (hp-up) and
// filled when below (hp-down), so direction never depends on hue. On times
// or floats a body is 0.6 of the smallest gap between drawn candles, at
// most the 24 px bar width; on categories a single bar's width, also at
// most 24 px. Bodies under 5 px make every candle an OHLC bar. A candle is
// drawn only when its x and all four prices are present and in order (low
// ≤ min(open, close), high ≥ max(open, close)); the description counts
// those out of order. A chart holds one candle, which lines and rules may
// join; the y domain is the lows' and highs' extent, without zero, and
// stack does not apply. On times or floats an automatic x domain is
// widened by half the smallest gap between drawn candles on each side, so
// the first and last bodies are whole (candlePad); a fixed x.timeDomain or
// x.domain is used as given. In a legend a candle shows its encoding, a
// hollow "Up" key and a filled "Down" key, in place of its name. It hovers
// in mode x on times or floats and band on categories.
// A dot with size is a bubble series: each point a circle.hp-dot.hp-bubble
// whose area follows its size (r = radius·sqrt(size/max)), on one scale
// shared by every bubble of the chart, bubble: max (0 or absent: the
// largest drawn size), radius (px at max, 20 by default, 1 to 1000), label
// (the size's name, "Size" by default), unit and format (a function; the
// compact format "1.25K" by default). A radius is at most a quarter of the
// plot's shorter side. A point whose size is missing or negative is not
// drawn and has no row. Its value has parts, the y then the size ("41 ms;
// Requests 1.2K"), and the point table gives them two part columns. Bubbles
// fit the automatic x and y domains (bubbleFit, bubblePad), R being the
// largest radius and P the plot's length in a first layout drawn without
// them: a linear x or y domain, rounded to whole steps first, is kept when
// every bubble fits inside it, and is otherwise extended by r·S/(P − 2R)
// past each bubble that does not (S its span), never across zero and not
// rounded again, its ticks on the first layout's step, thinned to every
// k-th where they would crowd the plot (thinSteps); a time x is padded on
// each end by span·R/(P − 2R), floored to whole ms. A fixed domain is kept
// and the clip cuts.
//
// A dot's symbol draws its points as a "square", "x", "triangle",
// "triangle-down" or "diamond" of the area of its circle (symbols.mjs), a
// path.hp-dot with data-hp-symbol; symbols does for single points ('' takes
// the series', "circle" a circle). The series' own is its legend key too,
// and goes on its group for the tooltip. Bubbles stay circles. classes
// gives single points, and their labels, author classes, and keys gives
// them keys: data-hp-key on the point and p (mode xy) or an entry's fourth
// element (modes x and band) in the hover data, which a select sends back.
//
// x.log and y.log draw an axis on a log scale (log.mjs): equal ratios,
// equal distances. An automatic domain is rounded outward to 1, 2 or 5
// times a power of ten. A value at or below zero has no place there and is
// missing, and the description counts them; a range that starts there runs
// from the plot's edge. A log y takes lines, dots, boxes, candles and dumbbells, a
// log x lines, areas and dots over floats; another mark, a shape,
// equalScale, zero and a domain that is not positive throw.
//
// Bins are a histogram on a time or linear x: y holds one value per
// interval between the edges, which increase evenly and are one more than
// y (bins.mjs). A bar fills its interval, less a small gap; several bins
// must share their edges and stand side by side, or stack. An interval is
// keyed by its centre and headed by its range ("10–20 ms", "Mar 3,
// 14:05–14:10"), and has a row even when its value is missing. An
// automatic linear x runs from the first edge to the last, not rounded.
// Bins share a chart with lines, areas, dots, rules and annotations.
//
// Three marks annotate the plot without being data (no slot, legend, tips
// or table), as Go's RuleX, SpanX and SpanY do:
//
//   { type: 'rulex', x: { times: [...] }, labels: ['deploy', ...], class: 'ops' }
//   { type: 'spanx', from: { floats: [4.2, 31] }, to: { floats: [6.2, 33] }, labels: ['PP', ''] }
//   { type: 'spany', from: 0, to: 34, labels: ['Wild card'] }
//
// A rulex is a vertical line at each x value (a category's band centre),
// on a half pixel; a spanx shades each x range from[i] to to[i] (on
// categories whole bands, from's through to's), at least 1 px wide, and
// is not drawn when it ends before it starts; a spany shades the y range
// from to to across the plot. x, from and to are x values of the chart's
// kind (they never set it: when the data marks have no x values, no rulex
// or spanx is drawn); labels (optional, at most one for a spany) and
// class are as for data marks, the class on the line or path only. They
// are drawn in g.hp-annot, after the grid, clipped to the plot (the group
// is written whenever the chart has an annotation mark): a rulex and a
// spanx are hp-xa, so they slide with the data, and they and a spany
// carry ids {id}-a-{annKey} (spec §4.1). They join the automatic x and y
// domains (categories add no band); a fixed domain is kept, and an
// annotation outside it is still drawn (clipped) but has no label and is
// not described. Labels of rules and x spans sit at the top of the plot,
// placed greedily in mark order; a spany's sits at its right end.
//
// A fourth, as Go's Shape, draws lines, arcs, circles and rounded
// rectangles in data units under the data: a rink, a court, a floor plan.
//
//   { type: 'shape', class: 'boards', fill: false, labels: ['Drawn over a rink'],
//     figures: [{ line: [x0, y0, x1, y1] }, { circle: [cx, cy, r] },
//               { arc: [cx, cy, r, from, to] }, { rect: [x0, y0, x1, y1, r] }] }
//
// Each shape that draws a figure is one path.hp-shape.hp-xa in g.hp-annot,
// before every rule and range, one subpath per figure (shapePath),
// stroked in the axis ink, or filled with a faint wash (hp-shape-fill)
// when fill is set; it has no id, key, title, tips or table row, and its
// figures' bounding boxes join both automatic domains. A figure with a
// missing number or a radius that is not positive (not negative, for a
// rectangle's corners), or an arc whose to is not after its from, is not
// drawn; a shape with no figure drawn writes nothing. Its label (at most
// one) is a sentence of the description, before the other annotations'.
// A shape needs a linear x: floats, or no x values yet, which then gives
// the chart a linear x. equalScale makes one x unit as many px as one y
// unit, so that a circle stays round: it needs a fixed x.domain and
// y.domain and a linear x, and shrinks the plot along one axis after the
// layout, centred (render). x.noLine drops the x axis line
// (line.hp-baseline), for a plot whose edge the shapes draw. A shape with
// over: true, as Go's Shape.Over, is drawn over the data instead: in
// g.hp-overlay, a group of its own straight after g.hp-marks, clipped
// and aria-hidden as g.hp-annot is (a rink's lines over opaque cells).
// g.hp-overlay is written whenever a shape has over, even one that draws
// nothing, and g.hp-annot only when some annotation is not such a shape.
//
// Cells, as Go's Cells, are a binned heatmap of positions (a shot map's
// counts or rates): an even grid of square cells in data units on a
// linear x, each coloured by the step its value falls in.
//
//   { type: 'cells', name: 'Rate', x0: 0, y0: 0, cellSize: 10, cols: 4,
//     values: [0.05, 0.2, null, ...], thresholds: [0.1, 0.2, 0.4],
//     headings: ['', 'Slot', ...], texts: ['', '41%; Goals 7', ...],
//     format: (v) => `${Math.round(v * 100)}%` }
//
// Cell i covers [x0 + c·cellSize, x0 + (c+1)·cellSize) × [y0 + r·cellSize,
// …) with c = i mod cols and r = ⌊i / cols⌋: values is row-major, its
// bottom row first, its length a multiple of cols and at most 2,000. A
// missing value draws nothing and has no tooltip or table row. thresholds
// (1 to 6, finite, strictly ascending) split the values into 2 to 7
// steps, a value on a threshold in the step above it, and step j of n
// takes the ramp class hp-q{N} of spec §3.3's table (RAMP_CLASSES), with
// its fallback fill-opacity. Each drawn cell is a path.hp-cell.hp-q{N}
// rectangle {id}-c-{seriesKey}-{cellKey} in row-major order, with a
// native title, the cell key the key set of spec §4.1 over the drawn
// cells' centres "{cx}/{cy}" in the number form, so a cell keeps its id
// while others empty or fill; its table row is
// {id}-r-{seriesKey}-{cellKey}. Cells are read in mode xy at their
// centres, slot 0 in their rows; a cell reads as its heading (headings[i],
// or its x and y ranges, "10–20, 0–10") and its value (texts[i], or
// format, or a plain number of about four significant digits; never
// y.format or y.unit, whose units are the grid's). A cell whose centre is
// outside the x domain is drawn, clipped, without a tooltip or table row.
// The legend (shown for any chart with cells) gives one rect.hp-key.hp-q{N}
// per step with its range ("< 0.1", "0.1–0.2", "≥ 0.4") in place of the
// series' entry. The whole grid, empty cells included, joins the
// automatic x and y domains. A chart holds at most one cells mark, which
// shares it only with dots, rules and annotations; list it before the
// dots so they paint over it. With a fixed x.domain, each domain edge
// inside the grid must lie on a grid line.
//
// Values never cause an error: null, NaN, the infinities and magnitudes
// beyond 1e300 are missing.
// Structure does (mixed x kinds, lengths that disagree, a category twice
// in one bar, bullet or waterfall series, a bullet or a waterfall beside
// another data mark, a target or ranges that break their rules,
// more than 8 series, a dot's size whose length is not its x's, a
// bubble.max that is not 0 or positive and finite, a bubble.radius that is
// not 0 or from 1 to 1000, a class name that is not a letter followed by
// letters, digits, '-' and '_', is longer than 64 bytes, or is hp or
// hp-* in any case, a box without exactly one of samples and stats or
// with one entry too many or too few, a candle's x value twice, a second
// candle or a mark other than a line beside one, an annotation whose x
// values are another kind than the chart's, a spanx whose from and to
// differ in length or kind, labels that do not match their values, a
// shape with more than one label or a figure not in one of the four
// forms, a shape or equalScale on times or categories, equalScale without
// both x.domain and y.domain, a cells grid whose x0, y0, cellSize, cols,
// values, thresholds, headings or texts break the rules above, a second
// cells mark or a mark other than a dot beside one, a fixed x.domain edge
// that cuts through a column of cells), as in the Go renderer.
//
// The renderer is a pipeline with the stages of the Python example
// (examples/python/render.py), numbered and named as there, in camel case:
//
//   1. x mappers (xMappers): time, linear, log, band;
//   2. y mappers (yMappers): linear, log;
//   3. the mark list (3a, markList, with annotMarks) with one drawer per
//      kind (3b, drawers): line, area, bar, dot, waterfall, box, candle,
//      cells, bins, bullet, dumbbell, diverging, rule, and the annotation layer (3c, annotations), which
//      also draws the shapes over the data;
//   4. the mode chooser (chooseMode, spec §3.5) and one tips writer per
//      mode (tipsWriters): x, band, xy; a waterfall step's, a box's, a
//      candle's, a bullet's, a second dumbbell's and a bubble's value has parts (pointValue, joined by
//      joinParts in wire.mjs);
//   5. table writers (tableWriters): flat (modes x and band, with a
//      column per part for a series with parts, under a colgroup per
//      series when several have parts) and point (charts of only dots,
//      with a y and a size part column when one is a bubble series),
//      spec §3.8;
//   6. the key-set helper of spec §4.1 (keys, in wire.mjs), which every id
//      and row id goes through;
//   7. stacking (stack), which also runs a waterfall's totals
//      (waterfallEdges), a box's summaries (boxEdges), a candle's
//      extents (candleEdges), the edges of drawn cells (cellEdges) and
//      the levels of diverging bars (divergingEdges).
//
// render() prepares a chart, lays it out and draws it (prepare, layOut,
// drawUpright or drawTurned); align.mjs runs the first two on the charts of
// a figure to find what they share. It hands a pie, a funnel, a treemap, a
// gauge, a heatmap, a radar and units to their own modules. Otherwise it runs
// markList, on a log
// axis dropNonPositive (log.mjs), stack, chooseMode, the y mapper, the x mapper
// (whose plot width depends on the y tick labels, and whose bands make room
// for end labels), the bubbles' radii
// (bubbleRadii; with bubbles, the two mappers again on the domains
// bubbleFit widens and a time x bubblePad pads, then the radii again), the
// drawers, the tips writer and the table writer, in that order. A
// horizontal chart goes to layOutTurned after stack: the band x mapper gives
// its categories, horizontal.mjs its layout, scale and shapes, and it is
// read in mode "el", with a target per category (spec §3.5.1).
//
// Everything the extension reads is here: the root attributes and geometry
// (spec §3.2, §4.2), stable ids (§4.1), the hover JSON (§3.5) and the table
// equivalent (§3.8). The visual layout is this file's own choice; the spec
// only fixes what the client reads.
import { binAt, checkBins, intervals, numberRange, sameEdges, spanWords, timeRange } from './bins.mjs'
import { bulletExtent, bulletLabels, bulletLegend, bulletMarks, bulletParts, bulletRanges, bulletShown, checkBullet, describeBullet, hasTarget } from './bullet.mjs'
import { catList, useCatList } from './categories.mjs'
import { aligned, authorClass, assignSlots, cell, classNames, clean, compact, DASH, dashText, finite, FONT, markName, MAX_SERIES, MINUS, num, plainNumber, round2, SHARED, th, validSize, valueNumber } from './common.mjs'
import { svgHead, target, valueWriter, wrapLegend } from './elements.mjs'
import { describeSlope, endLabelBox, endLabelsSvg, isSlope, planEndLabels } from './endlabels.mjs'
import { checkDivergings, describeDivergings, divergingBars, divergingDomain, divergingEdges, fromCentre, signless } from './diverging.mjs'
import { checkDumbbells, describeDumbbells, dumbbellKey, dumbbellLabels, dumbbellMarks, dumbbellParts, DUMBBELL_R } from './dumbbell.mjs'
import { planFunnel } from './funnel.mjs'
import { planGauge } from './gauge.mjs'
import { planHeatmap } from './heatmap.mjs'
import * as turned from './horizontal.mjs'
import { checkLog, describeDropped, dropNonPositive, fixedLogDomain, logDomain, logFit, logMap, logTicks, niceLog, spacedTicks, withinDecade } from './log.mjs'
import { frameOf, minMargins } from './margins.mjs'
import { planPie } from './pie.mjs'
import { planRadar } from './radar.mjs'
import { rampClass, rampKeys, RAMP_OPACITY } from './ramp.mjs'
import { BAND_PAINT, bands, rowAxis, rowBand } from './rows.mjs'
import { checkSymbols, dotSvg, symbolKeyPath, symbolReach } from './symbols.mjs'
import { textWidth as fontWidth } from './textwidth.mjs'
import { cuts, fixedDomain, nice, steps, thinSteps } from './ticks.mjs'
import { planTreemap } from './treemap.mjs'
import { planUnits } from './units.mjs'
import { joinParts, keys, number, timeValue, tipsJson, wireText, xmlAttr, xmlChars, xmlText } from './wire.mjs'

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']
const DOT_R = 4
const CLIP_PAD = 6 // px the clip reaches past the plot, so that marks at its edge are whole
const MAX_CLIP_PAD = 12
const BIN_CLIP_PAD = 1 // bars that meet the plot's edges need no more
const BIN_GAP = 1 // px between intervals, half of it on each side
const BIN_GROUP_GAP = 0.2 // between intervals with several bars side by side: a share of the interval
const MAX_BIN_GROUP_GAP = 8
const MIN_GAP_BIN = 3 // the narrowest interval, in px, that keeps its gap
const STACK_GAP = 2 // the surface-coloured gap between stacked bar segments
const UP_STROKE = 1.5 // a hollow (increase) waterfall bar's stroke; the bar is inset by half of it
const BOX_STROKE = 1.5 // a box's outline and whiskers; the box is inset by half of it
const OUTLIER_R = 3
const MAX_OUTLIER_TITLES = 50 // outliers per box with a native title, so a huge sample cannot write a title each
const MAX_OUTLIER_VALUES = 10 // outlier values a box's reading lists before "…"
const TUKEY_K = 1.5 // the reach of Tukey's fences, in interquartile ranges
const BAR_WIDTH = 24 // the widest candle body, as Go's default Chart.BarWidth
const CANDLE_SHARE = 0.6 // a candle body's share of the smallest gap between candles on time or linear x
const MIN_CANDLE_BODY = 5 // narrower bodies have no readable hollow, so every candle becomes an OHLC bar
const OHLC_TICK = 3 // an OHLC bar's open and close ticks
const OHLC_STROKE = 1.5
const BUBBLE_RADIUS = 20 // px of a bubble of size bubble.max, by default
const BUBBLE_OPACITY = '0.55'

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

// textWidth estimates a label's width at 12 px; good enough for margins.
const textWidth = (s) => [...s].length * 6.6

// widen opens a degenerate interval around its one value (spec §4.2).
function widen(lo, hi) {
  if (lo !== hi) return [lo, hi]
  const d = Math.abs(lo) * 0.1
  return d > 0 && lo - d !== lo ? [lo - d, hi + d] : [lo - 1, hi + 1]
}

// An extended axis's ticks keep the first layout's step, so a wider
// domain fits up to about twice as many into the same plot: they are
// thinned when neighbours would sit closer than the tick font size on y
// (as Go's) or, on x, than the widest label and the font size.
const TICK_GAP_Y = 12
const TICK_GAP_X = 12

// linearTicks returns a linear x axis's tick values: the multiples of
// step from d0 to d1, thinned on a domain the bubbles extended (thinSteps)
// so that every label, at textWidth, clears the next by TICK_GAP_X.
function linearTicks(d0, d1, step, len, extended) {
  const all = steps(d0, d1, step)
  if (!extended) return all
  return thinSteps(d0, d1, step, len, Math.max(...all.map((v) => textWidth(number(v)))) + TICK_GAP_X)
}

// The marks drawn as elements, and what draws a chart that has one.
const ELEMENT_CHARTS = { pie: planPie, funnel: planFunnel, treemap: planTreemap, gauge: planGauge, heatmap: planHeatmap, radar: planRadar, units: planUnits }

const TIME_STEPS = [1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 10800, 21600, 43200, 86400].map((s) => s * 1000)

/**
 * render returns {svg, table} for one frame of chart. table is the
 * <table class="hp-table"> equivalent; show it next to the chart (spec §3.8).
 */
export function render(chart) {
  const p = prepare(chart)
  if (p.el) return p.draw()
  return (chart.horizontal ? drawTurned : drawUpright)(p, layOut(p))
}

/**
 * prepare checks chart and returns what render() lays out and draws, and
 * align() (align.mjs) reads. A chart of elements is laid out already
 * (elementPlan). One on axes has, beside its series, rules and annotations
 * with their values in place, what these ask of the axes:
 *
 *   x: { kind, and for times and floats lo and hi, the extent of the data
 *     (null for none), as far out as a candle's bodies reach for times, and
 *     for floats pad (as far as they reach) and whole (whether bins end at
 *     the plot's edges); for categories cats };
 *   y: { lo, hi (Infinity and -Infinity for none), zero (whether zero is
 *     in the domain) and centred (whether it reaches as far below it as
 *     above) };
 *   declared: the kind of x values by the type of the marks' columns, which
 *     may be empty, and what has them: { kind, by }, null for none yet;
 *   drawn: whether its x values, or x.categories, set that kind;
 *   sized: whether it has bubbles.
 */
export function prepare(chart) {
  if (chart.horizontal) turned.checkHorizontal(chart)
  // A pie, a funnel, a treemap, a gauge, a heatmap, a radar and units have no
  // axis that the client could read as a scale: their parts are elements
  // (mode el), drawn by modules of their own, and none of the pipeline
  // below applies.
  const elements = chart.marks?.find((m) => Object.hasOwn(ELEMENT_CHARTS, m.type))
  if (elements) return ELEMENT_CHARTS[elements.type](chart)
  const margins = minMargins(chart, chart.horizontal)
  const unit = chart.y?.unit ?? ''
  // On a log axis values lie decades apart, so they keep about four
  // significant digits, however small, as Go's do, and not one decimal; so
  // do a bullet's, whose ranges may end between them, and those of a
  // dumbbell and a diverging bar, which are read against each other.
  const fine = chart.y?.log || chart.marks?.some((m) => ['bullet', 'dumbbell', 'diverging'].includes(m.type))
  const fmt = chart.y?.format ? (v) => dashText(chart.y.format(v)) : (fine ? (v) => valueNumber(v) + unit : (v) => number(Math.round(v * 10) / 10) + unit)

  const bubble = bubbleScale(chart)
  const { xKind, valueKind, cats, ...marks } = markList(chart)
  const { series, rules, annots } = marks
  checkLog(chart)
  if (!chart.y?.log) fixedDomain(chart.y, 'y') // an error before anything is laid out
  checkEqualScale(chart, valueKind)
  dropNonPositive(chart, series, rules, annots, {
    missing: (s, i) => (s.size && !validSize(s.size[i])) || Boolean(s.base && !finite(s.base[i])),
    drawn: (s, i) => candleState(s, i) === 'drawn',
  })
  stack(series, Boolean(chart.stack))
  bubble.top = bubbleTop(series, bubble)
  for (const s of series) if (s.size) s.parts = ['', bubble.label]

  // The values that join the automatic domains beside the series' own:
  // the annotations' (annotExtent) and a cells grid's outer edges
  // (cellExtent), empty cells included, so the axes stay put as cells fill;
  // on x, the ends of a bins' intervals.
  const extra = (axis) => [...annotExtent(annots, axis, Boolean(chart[axis]?.log)), ...cellExtent(series, axis), ...(axis === 'x' ? series.flatMap((s) => s.edges ?? []) : [])]
  return { chart, margins, unit, fmt, bubble, ...marks, x: xAsk(chart.horizontal ? 'band' : xKind, series, extra, cats), y: yAsk(chart.y ?? {}, series, rules, extra('y')), sized: series.some((s) => s.size) }
}

/**
 * layOut returns where a chart that prepare() returned stands: the edges of
 * its plot, L, T, R and B, its scales x (of an upright chart) and y, rMax,
 * the radius of its largest bubble, and frame, the margins around the plot
 * before equalScale makes it smaller.
 */
export const layOut = (p) => (p.chart.horizontal ? layOutTurned : layOutUpright)(p)

function layOutUpright(p) {
  const { chart, margins, fmt, bubble, series } = p
  const { width = 640, height = 320 } = chart
  // Layout: a legend row when there are several series or cells (whose
  // ramp keys are the legend), one row of x ticks under the plot, and a
  // left margin as wide as the y tick labels.
  const legend = series.length > 1 || series.some((s) => s.type === 'cells')
  // A bullet's wraps, since it has a key per target and range too, and so
  // do those of dumbbells, diverging bars and lines with end labels, which
  // may be eight. An end label may lose its name, which only the legend
  // then gives.
  const keyed = (series.some((s) => s.type === 'bullet') || compares(series) || series.some((s) => s.endLabels)) && wrapLegend(seriesLegend(series), width, (height - 22) / 2 - 8)
  let T = keyed ? keyed.height + 8 : legend ? 26 : 8
  let B = height - 22
  let R = width - 12
  if (margins) {
    T = Math.max(T, margins.top)
    B = Math.max(Math.min(B, height - margins.bottom), T + 1)
  }
  // A bins' bars meet the plot's edges, so its left margin is as tight as
  // its labels allow, from the font's own widths (textwidth.mjs).
  const labelRoom = series.some((s) => s.type === 'bins') ? (t) => fontWidth(t, 12) + 10 : (t) => textWidth(t) + 14
  let minL = margins?.left ?? 0 // the narrowest left margin: equalScale's y passes never narrow it
  const xMapper = xMappers[p.x.kind === 'linear' && chart.x?.log ? 'log' : p.x.kind]
  const layout = (fit) => {
    const y = yMappers[chart.y?.log ? 'log' : 'linear'](p, T, B, fit?.y)
    // At most 40% of the width, so the plot stays a real rectangle (spec
    // §4.2: left < right) even at the smallest hp-w, 50 px (spec §4.6).
    const L = Math.max(round2(Math.min(Math.max(24, ...y.ticks.map((v) => labelRoom(y.label(v)))), width * 0.4)), minL)
    if (margins) R = Math.max(width - Math.max(12, margins.right), L + 1)
    const x = xMapper(p, L, R, fit?.x)
    if (x.kind !== 'band' || !series.some((s) => s.endLabels)) return { y, L, x, ends: [] }
    // The categories give up the room that end labels need.
    const { ends, l, r } = planEndLabels(series, x.index, { L, R, T, B, y, fmt })
    return { y, L, x: xMapper(p, l, r), ends }
  }
  let { y, L, x, ends } = layout(null)
  // Bubbles: the radii on the first layout's plot. An automatic linear
  // domain, as that layout rounded it, is kept when every bubble fits in
  // it, else widened, not rounded again, so that they fit (bubbleFit); an
  // automatic time x is padded (bubblePad). Then a second layout on those
  // domains (a kept linear x as the first drew it, since its tick count
  // follows the plot width), and the radii on its plot. A widened axis
  // keeps the first layout's tick step: its ticks are the multiples of
  // that step inside [lo, hi], every first-layout tick among them (a nice
  // step for the wider span could have no multiple inside it), thinned
  // to every k-th when they would crowd the plot (thinSteps). A log axis is
  // fitted in decades (logFit), without a zero to stop at.
  const first = bubbleRadii(series, bubble, L, R, T, B)
  if (first.rMax > 0) {
    const held = (fit, step) => (fit ? [...fit, step, true] : null)
    const fy = y.fixed ? null : held(fitBubbles(series, 'y', y.y0, y.y1, B - T, y.log), y.step)
    const fx = x.kind === 'linear' && x.auto ? held(fitBubbles(series, 'x', x.d0, x.d1, R - L, x.log), x.step) : null
    if (x.kind === 'time') ({ y, L, x, ends } = layout({ y: fy, x: { r: first.rMax, len: R - L } }))
    else if (fy || fx) ({ y, L, x, ends } = layout({ y: fy, x: fx ?? (x.kind === 'linear' && x.auto ? [x.d0, x.d1, x.step] : null) }))
  }
  const frame = frameOf([L, T, R, B], width, height)
  // Equal scale (chart.equalScale), last, as Go's equalScale: one x unit
  // as many px as one y unit, by shrinking the plot along one axis, never
  // growing it, centred in the space it leaves. Both domains are fixed
  // (checkEqualScale), so the bubbles above fitted neither. A plot too
  // tall (more px per unit on y) is inset equally at its top and bottom
  // and laid out again, which recomputes the y ticks and so the left
  // margin; should wider tick labels move the left edge right, x has
  // fewer px per unit than y again and the pass repeats (at most
  // MAX_EQUAL_PASSES times), the left margin never narrowing. A plot too
  // wide (also after a y pass whose labels came out narrower) narrows
  // about its centre, and the x mapper is drawn again for it. Neither
  // takes the plot under 1 px, wide or high: where the equal size would
  // be smaller, the plot stops at 1 px about the same centre and its
  // scales stay unequal, so the plot box is never empty (spec §4.2).
  if (chart.equalScale) {
    const [T0, B0] = [T, B]
    const xSpan = x.d1 - x.d0
    const ySpan = Math.abs(y.y1 - y.y0)
    const scales = () => [(R - L) / xSpan, (B - T) / ySpan]
    let [kx, ky] = scales()
    let inset = 0
    if (kx > 0 && ky > 0 && finite(kx) && finite(ky)) {
      for (let pass = 0; ky > kx * (1 + EQUAL_TOL) && pass < MAX_EQUAL_PASSES; pass++) {
        inset += (B - T - kx * ySpan) / 2
        minL = L
        const cut = Math.max(Math.min(inset, (B0 - T0 - 1) / 2), 0)
        T = T0 + cut
        B = B0 - cut
        ;({ y, L, x } = layout(null))
        ;[kx, ky] = scales()
      }
      if (kx > ky * (1 + EQUAL_TOL)) {
        const [w, mid] = [Math.min(Math.max(ky * xSpan, 1), R - L), (L + R) / 2]
        ;[L, R] = [mid - w / 2, mid + w / 2]
        x = xMapper(p, L, R)
      }
    }
  }
  const { rMax } = bubbleRadii(series, bubble, L, R, T, B)
  return { L, T, R, B, x, y, ends, rMax, frame, legend: keyed ? keyed.svg : legend ? legendSvg(series) : null }
}

// drawUpright writes a chart on axes that layOut() has laid out.
function drawUpright(p, { L, T, R, B, x, y, ends, legend }) {
  const { chart, unit, fmt, bubble, series, rules, annots, hasUnder, hasOver } = p
  const { id, title = '', width = 640, height = 320, animate = false } = chart
  const mode = chooseMode(series)
  for (const s of series) project(s, x, y)

  const bullet = series.find((s) => s.type === 'bullet') // alone in its chart
  const clip = clipPad(series)
  const ctx = { id, chart, series, rules, annots, mode, x, y, T, B, L, R, fmt, bubble, ends, stacked: Boolean(chart.stack), write: valueWriter(chart) }
  ctx.step = x.bw
  compareCtx(ctx, () => bands(x.cats.length, L, R))
  if (bullet) ctx.bullet = bulletCtx(ctx, bands(x.cats.length, L, R), B)
  ctx.bars = series.filter((s) => s.type === 'bar')
  ctx.boxes = series.filter((s) => s.type === 'box')
  ctx.bins = series.filter((s) => s.type === 'bins')
  ctx.binHeads = binHeads(ctx)
  ctx.columns = mode === 'band' ? x.cats : mode === 'x' ? xColumns(ctx) : []
  ctx.annot = annotations(ctx)
  const tips = tipsWriters[mode](ctx)

  // The axis line is at the bottom of the plot, but the centre line of
  // diverging bars, which are measured from it.
  const centred = series.some((s) => s.type === 'diverging') && Math.min(y.y0, y.y1) <= 0 && Math.max(y.y0, y.y1) >= 0
  const base = centred ? Math.round(y.map(0)) + 0.5 : B + 0.5

  const i = xmlAttr(id)
  const out = [
    `<svg xmlns="http://www.w3.org/2000/svg" id="${i}" class="hp${animate ? ' hp-anim' : ''}" viewBox="0 0 ${number(width)} ${number(height)}" ` +
      `width="${number(width)}" height="${number(height)}" role="img" aria-labelledby="${i}-title" aria-describedby="${i}-desc" tabindex="0" ` +
      `data-hp="1" data-hp-plot="${num(L)} ${num(T)} ${num(R)} ${num(B)}"${x.attr ? ` data-hp-x="${x.attr}"` : ''} ` +
      `data-hp-y="${y.log ? 'log' : 'linear'} ${number(y.y0)} ${number(y.y1)}" font-family="${FONT}" font-size="12">`,
    `<title id="${i}-title">${xmlText(title)}</title>`,
    `<desc id="${i}-desc">${xmlText(describe(ctx, tips.rows, unit))}</desc>`,
    // The clip sits on g.hp-marks, not on a series: a slide moves series
    // groups, and their own clip would move with them (spec §3.3).
    `<defs><clipPath id="${i}-clip"><rect x="${num(L - clip)}" y="${num(T - clip)}" width="${num(R - L + 2 * clip)}" height="${num(B - T + 2 * clip)}"/></clipPath></defs>`,
  ]
  if (legend !== null) out.push(legend)
  out.push('<g class="hp-grid" aria-hidden="true" stroke="currentColor" stroke-opacity="0.12">' +
    y.ticks.filter((v) => !(centred && v === 0)).map((v) => `<line x1="${num(L)}" x2="${num(R)}" y1="${num(y.map(v) + 0.5)}" y2="${num(y.map(v) + 0.5)}"/>`).join('') + '</g>')
  // Annotations lie under the data, clipped to the plot as the marks are.
  // The group and everything in it carry no transform: the slide moves
  // each hp-xa element by its own x, in root units (spec §3.3). It is
  // written whenever the chart has annotation marks other than shapes
  // over the data, so it does not come and go between frames.
  if (hasUnder) out.push(`<g class="hp-annot" clip-path="url(#${i}-clip)" aria-hidden="true">${ctx.annot.svg}</g>`)
  if (bullet) out.push(bulletRanges(ctx.bullet, bullet))
  // Mode band paints its highlight under the bars, so it comes first.
  if (mode === 'band') out.push(`<rect class="hp-band-hl" visibility="hidden" x="${num(L)}" y="${num(T)}" width="${num(tips.bw)}" height="${num(B - T)}" fill="currentColor" fill-opacity="0.06"/>`)
  out.push(`<g class="hp-marks" clip-path="url(#${i}-clip)">${ctx.dumbbells?.links ?? ''}${series.map((s) => seriesGroup(id, s, drawers[s.type](ctx, s))).join('')}</g>`)
  // Shapes over the data (over: true) straight after the marks, clipped
  // and without a transform as g.hp-annot is (spec §3.3): over the cells
  // and dots, under the axes, labels and hover machinery. Written
  // whenever a shape has over, even one that draws nothing.
  if (hasOver) out.push(`<g class="hp-overlay" clip-path="url(#${i}-clip)" aria-hidden="true">${ctx.annot.overlay}</g>`)
  // No transform anywhere in the x axis: the client slides tick labels
  // with a CSS transform, which would replace one (spec §3.3).
  // x.noLine drops the axis line, for a plot whose edge the data draws
  // (a rink's boards), as Go's X.NoLine does.
  out.push('<g class="hp-axis hp-axis-x" aria-hidden="true">' +
    (chart.x?.noLine ? '' : `<line class="hp-baseline" x1="${num(L)}" x2="${num(R)}" y1="${num(base)}" y2="${num(base)}" stroke="currentColor" stroke-opacity="0.3"/>`) +
    x.ticks.map(([px, label]) => `<text class="hp-tick" x="${num(px)}" y="${num(B + 16)}" text-anchor="middle" fill="currentColor" fill-opacity="0.7">${xmlText(label)}</text>`).join('') +
    '</g>')
  out.push('<g class="hp-axis hp-axis-y" aria-hidden="true">' +
    y.ticks.map((v) => `<text class="hp-tick" x="${num(L - 8)}" y="${num(y.map(v))}" dy="0.32em" text-anchor="end" fill="currentColor" fill-opacity="0.7">${y.label(v)}</text>`).join('') +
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

// layOutTurned lays a horizontal chart (chart.horizontal) out from the same
// series, rules and annotations as an upright one: horizontal.mjs's
// layoutTurned, and again where bubbles need more of the values.
function layOutTurned(p) {
  const { chart, bubble, series } = p
  const layout = (fit) => turned.layoutTurned(p, seriesLegend(series), fit)
  const radii = ({ L, R, T, B }) => bubbleRadii(series, bubble, L, R, T, B).rMax
  let box = layout(null)
  let rMax = radii(box)
  if (rMax > 0 && !box.y.fixed) { // as layOutUpright widens a y domain for its bubbles
    const fit = fitBubbles(series, 'y', box.y.y0, box.y.y1, box.R - box.L, box.y.log)
    if (fit) rMax = radii(box = layout([...fit, box.y.step]))
  }
  return { ...box, rMax, frame: frameOf([box.L, box.T, box.R, box.B], chart.width ?? 640, box.height) }
}

// drawTurned draws a horizontal chart that layOut() has laid out: the rows
// and table of the upright one in hover mode el, drawn by horizontal.mjs.
// There a series' px is its place down the plot and its pyLo and pyHi are
// places across it, and what this file draws by x and y on the screen, a dot
// and its label, takes the series with the two exchanged (screen).
function drawTurned(p, box) {
  const { chart, unit, fmt, bubble, series, rules, annots, hasUnder } = p
  const { id, width = 640 } = chart
  const x = xMappers.band(p, 0, 1) // the categories; their places are the rows' (band)
  const { height, L, T, R, B, band, y } = box
  x.centre = band.centre
  x.map = (c) => band.centre(x.index.get(c))
  for (const s of series) project(s, x, y)

  const ctx = { ...box, id, chart, width, series, rules, annots, mode: 'el', turned: true, x, fmt, bubble, stacked: Boolean(chart.stack), columns: x.cats, binHeads: new Map(), ends: [], write: valueWriter(chart) }
  ctx.step = band.step
  compareCtx(ctx, () => band)
  const bullet = series.find((s) => s.type === 'bullet')
  if (bullet) ctx.bullet = bulletCtx(ctx, band, R)
  ctx.annot = turned.annotations(ctx)
  const rows = x.cats.map((c) => ({ t: c, k: c, v: entries(ctx, c) }))
  const tips = { mode: 'el', pts: turned.rowAnchors(ctx).map((p) => p.map(round2)), rows }

  const screen = (s) => ({ ...s, px: s.pyHi, pyHi: s.px })
  const title = (s, i) => `${s.name} · ${s.xs[i]}: ${pointValue(ctx, s, i)}`
  const draw = {
    bar: (s) => turned.bars(ctx, s, title),
    box: (s) => turned.boxes(ctx, s, title, (v) => fineValue(ctx, v)),
    dot: (s) => drawers.dot(ctx, screen(s)),
    bullet: (s) => drawers.bullet(ctx, s),
    diverging: (s) => drawers.diverging(ctx, s),
    dumbbell: (s) => drawers.dumbbell(ctx, s),
  }
  const clip = `clip-path="url(#${xmlAttr(id)}-clip)"`
  const targets = rows.map((r, i) => target(id, x.catKeys[i], i, 'hp-hit', rowBand(band, i, L, R), BAND_PAINT, r)).join('')
  const svg = svgHead(chart, width, height, [L, T, R, B], describe(ctx, rows, unit), clipPad(series)) + box.legend +
    `<g class="hp-grid" aria-hidden="true" stroke="currentColor" stroke-opacity="0.12">${turned.valueGrid(ctx)}</g>` +
    (hasUnder ? `<g class="hp-annot" ${clip} aria-hidden="true">${ctx.annot.svg}</g>` : '') +
    (bullet ? bulletRanges(ctx.bullet, bullet) : '') +
    // The row bands come first, under the marks, which so keep their own
    // titles and name their series in a click.
    `<g class="hp-marks" ${clip}>${targets}${ctx.dumbbells?.links ?? ''}${series.map((s) => seriesGroup(id, s, draw[s.type](s))).join('')}</g>` +
    turned.valueAxis(ctx) + rowAxis(box.names.labels, L) +
    (ctx.annot.rules && `<g class="hp-rules" aria-hidden="true">${ctx.annot.rules}</g>`) +
    // The labels let the pointer through to the row band under them.
    `<g class="hp-labels" aria-hidden="true" pointer-events="none">${labelsSvg({ ...ctx, series: series.map(screen) })}</g>` +
    `<g class="hp-hover" aria-hidden="true"><metadata class="hp-tips">${tipsJson(tips)}</metadata></g></svg>`
  return { svg, table: tableWriters.flat(ctx, rows) }
}

// bulletCtx is what bullet.mjs draws a chart's bullet on: its bands, their
// number, and the value axis, whose far end is at end px.
const bulletCtx = ({ id, turned: on, x, y }, band, end) => ({
  id, turned: on, band, n: x.cats.length, end, place: (v) => clampPx(y.map(v)), y0: Math.min(y.y0, y.y1), y1: Math.max(y.y0, y.y1),
})

// compares reports whether the chart is one of dumbbells or diverging bars.
const compares = (series) => ['dumbbell', 'diverging'].includes(series[0]?.type)

// seriesLegend returns the items of a legend that wraps (wrapLegend).
function seriesLegend(series) {
  if (series[0]?.type === 'bullet') return bulletLegend(series[0], slotClass(series[0]))
  const shaped = series.some((s) => s.symbol)
  const shape = (s) => {
    if (s.type === 'dumbbell') return dumbbellKey(s)
    if (s.type === 'line') return 'line' // beside end labels: a horizontal chart has no lines
    return shaped && s.type === 'dot' ? s.symbol ?? 'circle' : null
  }
  return series.flatMap((s) => (s.type !== 'candle' ? [{ name: s.name, cls: slotClass(s), shape: shape(s) }] // as legendSvg's keys of a candle
    : [{ name: 'Up', cls: slotClass(s, 'hp-up'), shape: 'hollow' }, { name: 'Down', cls: slotClass(s, 'hp-down') }]))
}

// compareCtx adds to ctx what dumbbell.mjs or diverging.mjs draws the chart's
// marks on, whose places along the values are kept where a browser can draw
// them. bandsOf makes the bands of bars.
function compareCtx(ctx, bandsOf) {
  const { id, turned: on = false, x, step, series } = ctx
  if (!compares(series)) return
  for (const s of series) [s.pyLo, s.pyHi] = [s.pyLo.map(clampPx), s.pyHi.map(clampPx)]
  const title = (s, i) => `${s.name} · ${s.xs[i]}: ${pointValue(ctx, s, i)}`
  if (series[0].type === 'dumbbell') ctx.dumbbells = dumbbellMarks({ id, turned: on, step, centre: x.centre, catKeys: x.catKeys, title }, series)
  else ctx.levels = { id, turned: on, band: bandsOf(), catKeys: x.catKeys, title }
}

// clipPad returns how far the clip reaches past the plot: CLIP_PAD, or as
// far as the widest symbol and its 1 px of ring and air need, at most
// MAX_CLIP_PAD, as Go's setClip does. A symbol counts whether its point is
// drawn or not, so the clip holds still while points come and go, and a
// dumbbell's dots are larger. Bars of a bins meet the plot's edges and need
// only BIN_CLIP_PAD, without dots.
function clipPad(series) {
  if (series.some((s) => s.type === 'bins') && !series.some((s) => (s.type === 'dot' && !s.size) || s.points)) return BIN_CLIP_PAD
  const reach = Math.max(0, ...series.flatMap((s) => (s.type === 'dumbbell' ? [symbolReach(s.symbol, DUMBBELL_R)] : (s.symbols ?? []).map((y) => symbolReach(y, DOT_R)))))
  return Math.max(CLIP_PAD, Math.min(reach + 2, MAX_CLIP_PAD))
}

// ---- Stage 3a: the mark list ---------------------------------------------------

const DATA_KINDS = new Set(['line', 'area', 'bar', 'dot', 'waterfall', 'box', 'candle', 'cells', 'bins', 'bullet', 'dumbbell', 'diverging'])
// BAND_KINDS are the marks keyed by category bands (spec §3.5 mode band).
// A candle is too on categories, but it may use times or floats instead.
const BAND_KINDS = new Set(['bar', 'waterfall', 'box', 'bullet', 'dumbbell', 'diverging'])

// columnKind returns the kind of a column of x values, null for none.
const columnKind = (c) => (c?.times ? 'time' : c?.floats ? 'linear' : c?.categories ? 'band' : null)

// markList splits the chart's marks into data series and rules, and
// returns the x kind they share. A series is the renderer's view of a
// data mark: its x values (epoch ms, numbers or categories; null where
// unusable), y values, colour slot and id key. An unnamed series (no
// name, or ''), as in the Go renderer, is shown as "Series N" (N from 1)
// and hashes "#index", its position among data marks (from 0); two series
// of one name still get distinct keys (spec §4.1). cats is x.categories, null
// without it, and declared is prepare()'s.
function markList(chart) {
  const series = []
  const rules = []
  let xKind = null
  let firstKind = null
  let declared = null
  let firstAt = -1
  const annotations = []
  // declare notes the kind of a data mark's column, which may be empty.
  const declare = (kind, mi, m) => {
    firstKind ??= kind
    declared ??= { kind, by: markName(m, mi) }
  }
  for (const [mi, m] of (chart.marks ?? []).entries()) {
    if (m.type === 'rule') {
      rules.push(m)
      continue
    }
    if (ANNOT_KINDS.has(m.type)) {
      annotations.push([mi, m])
      continue
    }
    if (!DATA_KINDS.has(m.type)) throw new RangeError(`render: mark ${mi} has unknown type ${JSON.stringify(m.type)}`)
    if (m.type === 'cells') {
      // Cells have no x: their grid's cell centres are their x and y
      // values, on a linear x, which a grid with cells sets.
      const s = cellsSeries(chart, m, mi, series.length)
      s.kind = 'linear'
      declare(s.kind, mi, m)
      if (s.xs.length) {
        if (xKind === null) [xKind, firstAt] = ['linear', mi]
        else if (xKind !== 'linear') throw new RangeError(`render: mark ${mi} has linear x values but mark ${firstAt} has ${xKind}; a chart uses one kind`)
      }
      series.push(s)
      continue
    }
    // Bins have edges, whose intervals' centres are their x values. Without
    // any column (a live chart with no data yet) they are on the chart's x.
    const bins = m.type === 'bins' ? checkBins(m, (msg) => new RangeError(`render: mark ${mi} (bins): ${msg}`)) : null
    const kind = bins ? bins.kind ?? firstKind ?? 'linear' : columnKind(m.x)
    if (kind === null) throw new RangeError(`render: mark ${mi} (${m.type}) needs x times, floats or categories`)
    if (BAND_KINDS.has(m.type) && kind !== 'band') throw new RangeError(`render: mark ${mi} (${m.type}) needs x categories`)
    const raw = bins ? bins.xs : m.x.times ?? m.x.floats ?? m.x.categories
    // A box has no y: its values are its summaries (boxEdges sets ys to
    // the medians). A candle's ys are its closes, beside open, high and low.
    const ys = m.type === 'box' ? checkBox(m, mi, raw.length) : m.type === 'candle' ? checkCandle(m, mi, raw.length) : m.y ?? []
    if (raw.length !== ys.length) throw new RangeError(`render: mark ${mi} (${m.type}) has ${raw.length} x values but ${ys.length} y values`)
    if (m.base && m.base.length !== ys.length) throw new RangeError(`render: mark ${mi} (area) has ${m.base.length} base values but ${ys.length} y values`)
    const totals = m.type === 'waterfall' ? m.totals : undefined
    if (totals && totals.length !== ys.length) throw new RangeError(`render: mark ${mi} (waterfall) has ${totals.length} totals but ${ys.length} y values`)
    if (!bins || bins.kind) declare(kind, mi, m)
    // A bar, a waterfall, a box, a bullet or a candle on categories sets the kind
    // even with no categories: mode band needs a band axis.
    const banded = BAND_KINDS.has(m.type) || (m.type === 'candle' && kind === 'band')
    if (raw.length || banded) {
      if (xKind === null) [xKind, firstAt] = [kind, mi]
      else if (kind !== xKind) throw new RangeError(`render: mark ${mi} has ${kind} x values but mark ${firstAt} has ${xKind}; a chart uses one kind`)
    }
    const xs = kind === 'band' ? raw.map((c) => (c == null ? '' : String(c))) : raw.map((v) => (finite(v) ? v : null))
    if (banded && new Set(xs).size !== xs.length) throw new RangeError(`render: mark ${mi} (${m.type}) lists a category twice`)
    const s = { type: m.type, mark: mi, kind: bins ? bins.kind ?? 'linear' : kind, index: series.length, name: m.name || `Series ${series.length + 1}`, keyInput: m.name || `#${series.length}`, pin: m.slot, css: authorClass(m, mi), xs, ys, base: m.base, labels: m.labels, totals }
    // A dot with size (even an empty one) is a bubble series.
    if (m.type === 'dot' && m.size != null) {
      if (!Array.isArray(m.size) || m.size.length !== raw.length) {
        throw new RangeError(`render: mark ${mi} (dot): size has ${Array.isArray(m.size) ? m.size.length : 0} values but x has ${raw.length}`)
      }
      s.size = m.size
    }
    if (m.type === 'bullet') Object.assign(s, checkBullet(m, raw.length, (msg) => new RangeError(`render: mark ${mi} (bullet): ${msg}`)))
    if (m.type === 'dot') Object.assign(s, pointFields(m, mi, ys.length))
    if (m.type === 'dumbbell') Object.assign(s, { own: m.symbol || '', symbol: checkSymbols({ symbol: m.symbol }, 0, (msg) => new RangeError(`render: mark ${mi} (dumbbell): ${msg}`)).symbol })
    if (m.type === 'diverging') s.neutral = Boolean(m.neutral)
    if (m.type === 'line') {
      // Judged on the column's kind, so that a live chart does not fail on
      // its first point.
      if (m.endLabels && kind !== 'band') throw new RangeError(`render: mark ${mi} (line): endLabels needs x categories`)
      Object.assign(s, { points: Boolean(m.points), endLabels: Boolean(m.endLabels) })
    }
    // A bin's id is keyed by its centre, over every interval, so that it
    // does not depend on which others are drawn (spec §4.1).
    if (bins) Object.assign(s, { edges: bins.edges, idKeys: keys(xs.map(ROW_KEY[kind])) })
    if (m.type === 'box') Object.assign(s, { samples: m.samples ?? undefined, stats: m.stats ?? undefined, minMax: Boolean(m.minMax) })
    if (m.type === 'candle') {
      Object.assign(s, { xKind: kind, open: m.open ?? [], high: m.high ?? [], low: m.low ?? [] })
      if (kind !== 'band') candleRowKeys(s, kind, mi)
    }
    series.push(s)
  }
  // A waterfall is its chart's only data mark (rules may join it), as in Go.
  const wf = series.find((s) => s.type === 'waterfall')
  const other = wf && series.find((s) => s !== wf)
  if (other?.type === 'waterfall') throw new RangeError(`render: mark ${other.mark} (waterfall): a chart holds at most one waterfall`)
  if (other) {
    const [a, b] = other.mark > wf.mark ? [other, wf] : [wf, other]
    throw new RangeError(`render: mark ${a.mark} (${a.type}) cannot share a chart with mark ${b.mark} (${b.type}): a waterfall shares a chart only with rules`)
  }
  // So is a bullet.
  const bl = series.find((s) => s.type === 'bullet')
  const beside = bl && series.find((s) => s !== bl)
  if (beside?.type === 'bullet') throw new RangeError(`render: mark ${beside.mark} (bullet): a chart holds at most one bullet; use small multiples`)
  if (beside) {
    const [a, b] = beside.mark > bl.mark ? [beside, bl] : [bl, beside]
    throw new RangeError(`render: mark ${a.mark} (${a.type}) cannot share a chart with mark ${b.mark} (${b.type}): a bullet shares a chart only with rules and annotations`)
  }
  // Boxes share a chart only with other boxes and rules, as in Go; the
  // later of the two marks is named first.
  const bx = series.find((s) => s.type === 'box')
  const notBox = bx && series.find((s) => s.type !== 'box')
  if (notBox) {
    const [a, b] = notBox.mark > bx.mark ? [notBox, bx] : [bx, notBox]
    throw new RangeError(`render: mark ${a.mark} (${a.type}) cannot share a chart with mark ${b.mark} (${b.type}): a box shares a chart only with other boxes and rules`)
  }
  // A chart holds at most one candle, which shares it only with lines and
  // rules, as in Go.
  const cd = series.find((s) => s.type === 'candle')
  for (const s of cd ? series : []) {
    if (s === cd || s.type === 'line') continue
    if (s.type === 'candle') throw new RangeError(`render: mark ${s.mark} (candle): a chart holds at most one candle`)
    const [a, b] = s.mark > cd.mark ? [s, cd] : [cd, s]
    throw new RangeError(`render: mark ${a.mark} (${a.type}) cannot share a chart with mark ${b.mark} (${b.type}): a candle shares a chart only with lines and rules`)
  }
  // A chart holds at most one cells mark, which shares it only with dots,
  // rules and annotations, as in Go (ADR 0008).
  const cl = series.find((s) => s.type === 'cells')
  for (const s of cl ? series : []) {
    if (s === cl || s.type === 'dot') continue
    if (s.type === 'cells') throw new RangeError(`render: mark ${s.mark} (cells): a chart holds at most one cells mark; use small multiples`)
    const [a, b] = s.mark > cl.mark ? [s, cl] : [cl, s]
    throw new RangeError(`render: mark ${a.mark} (${a.type}) cannot share a chart with mark ${b.mark} (${b.type}): cells share a chart only with dots, rules and annotations`)
  }
  // Bins share a chart with other bins on the same edges, lines, areas,
  // dots, rules and annotations, as in Go.
  const bn = series.find((s) => s.type === 'bins')
  const drawnBins = series.find((s) => s.edges)
  for (const s of bn ? series : []) {
    if (s.edges && !sameEdges(s.edges, drawnBins.edges)) throw new RangeError(`render: mark ${s.mark} (bins): edges differ from mark ${drawnBins.mark}'s; bins in one chart share their edges`)
    if (['bins', 'line', 'area', 'dot'].includes(s.type)) continue
    const [a, b] = s.mark > bn.mark ? [s, bn] : [bn, s]
    throw new RangeError(`render: mark ${a.mark} (${a.type}) cannot share a chart with mark ${b.mark} (${b.type}): bins share a chart only with other bins, lines, areas, dots, rules and annotations`)
  }
  if (series.length > MAX_SERIES) throw new RangeError('render: at most 8 series per chart')
  checkDumbbells(series)
  checkDivergings(series)
  // The neutral level of diverging bars takes its slot, which is not seen,
  // after the others, so that the levels beside it have neighbouring ones.
  const order = [...series].sort((a, b) => Number(a.neutral ?? 0) - Number(b.neutral ?? 0))
  const slots = assignSlots(order)
  order.forEach((s, j) => { s.slot = slots[j] })
  const seriesKeys = keys(series.map((s) => s.keyInput))
  series.forEach((s, j) => { s.key = seriesKeys[j] })
  // Annotations are checked after the data marks, so their x kind is
  // compared with the chart's whatever the mark order. They never set it,
  // but a chart with shapes or equalScale and no x values yet (a shot map
  // before the first shot) has a linear x, as Go's does: shapes are drawn
  // on it. valueKind is the kind the data marks' values set, null for
  // none.
  // hasUnder and hasOver say which annotation groups the chart writes:
  // g.hp-annot for any annotation but a shape with over, g.hp-overlay for
  // any shape with over, whatever they draw, so neither comes and goes
  // between frames.
  //
  // x.categories sets it, and a chart without x values that align() has given
  // the axis of others has theirs.
  const list = catList(chart)
  if (list) {
    const s = series.find((s) => s.kind !== 'band')
    if (s) throw new RangeError(`render: x.categories needs categories x values, but mark ${s.mark} (${s.type}) has ${KIND_NAMES[s.kind]}`)
    xKind = 'band'
    declared = { kind: 'band', by: 'x.categories' }
  }
  xKind ??= chart.x?.[SHARED]?.kind ?? null
  const annots = annotMarks(annotations, xKind)
  if (list) useCatList(series, list)
  if (!declared && (xKind || chart.horizontal)) declared = { kind: chart.horizontal ? 'band' : xKind, by: 'the chart' }
  if (!declared) {
    const first = annotations.map(([mi, m]) => ({ by: markName(m, mi), column: m.x ?? m.from })).find(({ column: c }) => (c?.times ?? c?.floats ?? c?.categories)?.length)
    if (first) declared = { kind: columnKind(first.column), by: first.by }
  }
  const linear = chart.equalScale || annots.some((a) => a.type === 'shape')
  const over = ([, m]) => m.type === 'shape' && Boolean(m.over)
  return {
    series,
    rules,
    annots,
    hasUnder: annotations.some((a) => !over(a)),
    hasOver: annotations.some(over),
    xKind: xKind ?? (linear ? 'linear' : firstKind ?? 'time'),
    valueKind: xKind,
    declared,
    drawn: Boolean(xKind || chart.horizontal),
    cats: list,
  }
}

// pointFields checks a dot's fields that hold one entry per point, as Go
// checks Dot.Classes, Dot.Keys and Dot.Symbols, and returns those set:
// classes (each point's author classes, normalised as class is), keys (as
// strings, which the hover data must hold: a record's id may be a number)
// and symbols, with symbol, the series' own.
function pointFields(m, mi, n) {
  const fail = (msg) => new RangeError(`render: mark ${mi} (dot): ${msg}`)
  const out = checkSymbols(m, n, fail)
  for (const f of ['classes', 'keys']) {
    if (m[f] == null) continue
    if (!Array.isArray(m[f]) || m[f].length !== n) throw fail(`${f} has ${Array.isArray(m[f]) ? m[f].length : 0} values but y has ${n}`)
    out[f] = f === 'keys' ? m.keys.map((k) => String(k ?? '')) : m.classes.map((c, i) => classNames(c, markName(m, mi), `classes[${i}]`))
  }
  return out
}

// checkEqualScale validates chart.equalScale as Go's checkEqualScale
// does: both domains fixed (finite and not empty), since rounding would
// set them apart, and a linear x (floats, or no x values yet).
function checkEqualScale(chart, kind) {
  if (!chart.equalScale) return
  const fixed = (d) => Array.isArray(d) && finite(d[0]) && finite(d[1]) && d[0] !== d[1]
  if (!fixed(chart.x?.domain) || !fixed(chart.y?.domain)) throw new RangeError('render: equalScale needs x.domain and y.domain')
  if (kind === 'time' || kind === 'band') throw new RangeError(`render: equalScale needs floats x values, but the chart's x values are ${KIND_NAMES[kind]}`)
}

// EqualScale's bounds (Go's maxEqualPasses and equalTol): at most this
// many y passes, and a relative difference between the axes' px per unit
// left alone, float noise far below the output's two decimals.
const MAX_EQUAL_PASSES = 8
const EQUAL_TOL = 1e-9

// ---- Stage 3a: annotations ---------------------------------------------------------

const ANNOT_KINDS = new Set(['rulex', 'spanx', 'spany', 'shape'])
export const KIND_NAMES = { time: 'times', linear: 'floats', band: 'categories' }
// ROW_KEY writes an x value of each kind as its row key (spec §1.1), the
// form an annotation's id key uses (spec §4.1).
const ROW_KEY = { time: timeValue, linear: number, band: (c) => c }

// annotMarks checks the annotation marks ([mark index, mark] in mark
// order) as Go checks RuleX, SpanX and SpanY, and returns one item per
// rule or range, in mark order: { type, mark, css, label, keyText } and
// x (a rulex), or from and to, each null where missing. A value is missing
// when it is null, not finite (times and floats), or a time no row key can
// write. keyText is the id key's input (spec §4.1),
// "{type}:{from}[/{to}]:{label}", null when an end is missing. kind is
// the chart's x kind, null when its data marks have no x values: then,
// as in Go, no rulex or spanx is drawn. A shape is one item, { type,
// mark, css, label, fill, over, figs } with keyText null: it takes no
// key, and it needs a linear x (floats, or no x values yet).
function annotMarks(list, kind) {
  const out = []
  for (const [mi, m] of list) {
    const css = authorClass(m, mi)
    const labels = m.labels ?? []
    const desc = `mark ${mi} (${m.type})`
    if (m.type === 'shape') {
      if (labels.length > 1) throw new RangeError(`render: ${desc}: labels has ${labels.length} values; a shape takes at most one`)
      if (kind === 'time' || kind === 'band') throw new RangeError(`render: ${desc}: a shape needs floats x values, but the chart's x values are ${KIND_NAMES[kind]}`)
      const figs = (m.figures ?? []).map((f, j) => figure(f, j, desc))
      out.push({ type: 'shape', mark: mi, css, label: labels[0] ?? '', fill: Boolean(m.fill), over: Boolean(m.over), figs, keyText: null })
      continue
    }
    if (m.type === 'spany') {
      if (labels.length > 1) throw new RangeError(`render: ${desc}: labels has ${labels.length} values; a spany takes at most one`)
      const [from, to] = [m.from, m.to].map((v) => (finite(v) ? v : null))
      const label = labels[0] ?? ''
      const keyText = from === null || to === null ? null : `spany:${number(from)}/${number(to)}:${label}`
      out.push({ type: 'spany', mark: mi, css, label, from, to, keyText })
      continue
    }
    const fields = m.type === 'rulex' ? ['x'] : ['from', 'to']
    const vals = fields.map((f) => {
      const v = m[f]
      return { f, kind: columnKind(v), raw: v?.times ?? v?.floats ?? v?.categories ?? [] }
    })
    const n = vals[0].raw.length
    if (vals[1] && vals[1].raw.length !== n) throw new RangeError(`render: ${desc}: to has ${vals[1].raw.length} values but from has ${n}`)
    if (vals[1] && n && vals[1].kind !== vals[0].kind) {
      throw new RangeError(`render: ${desc}: to holds ${KIND_NAMES[vals[1].kind]}, but from holds ${KIND_NAMES[vals[0].kind]}`)
    }
    if (n && kind !== null && vals[0].kind !== kind) {
      throw new RangeError(`render: ${desc}: ${vals[0].f} holds ${KIND_NAMES[vals[0].kind]}, but the chart's x values are ${KIND_NAMES[kind]}`)
    }
    if (m.labels != null && labels.length !== n) throw new RangeError(`render: ${desc}: labels has ${labels.length} values but ${vals[0].f} has ${n}`)
    if (kind === null) continue
    const k = vals[0].kind
    const value = (v) => {
      if (k === 'band') return v == null ? null : String(v)
      if (!finite(v)) return null
      try {
        ROW_KEY[k](v) // a time outside years 1 to 9999 has no row key
        return v
      } catch {
        return null
      }
    }
    for (let i = 0; i < n; i++) {
      const label = labels[i] ?? ''
      const ends = vals.map((x) => value(x.raw[i]))
      const keyText = ends.includes(null) ? null : `${m.type}:${ends.map((v) => ROW_KEY[k](v)).join('/')}:${label}`
      const item = { type: m.type, mark: mi, css, label, keyText }
      if (m.type === 'rulex') item.x = ends[0]
      else [item.from, item.to] = ends
      out.push(item)
    }
  }
  return out
}

// annotExtent returns the values the annotations add to the automatic x
// domain (axis 'x': each rulex's x and both ends of each spanx not
// reversed, on times or floats; categories add no band) or y domain
// (axis 'y': both ends of each spany not reversed), as RuleY joins it,
// and both: the bounding box of every figure a shape draws. On a log axis
// a range's start at or below zero does not join.
function annotExtent(annots, axis, log) {
  const out = []
  for (const a of annots) {
    if (axis === 'x' && a.type === 'rulex' && typeof a.x === 'number') out.push(a.x)
    if (axis === 'x' && a.type === 'spanx' && typeof a.from === 'number' && a.to !== null && a.to >= a.from) out.push(a.from, a.to)
    if (axis === 'y' && a.type === 'spany' && a.from !== null && a.to !== null && a.to >= a.from) out.push(a.from, a.to)
    if (a.type !== 'shape') continue
    for (const f of a.figs.filter(figureDrawn)) {
      const [x0, y0, x1, y1] = figureExtent(f)
      out.push(...(axis === 'x' ? [x0, x1] : [y0, y1]))
    }
  }
  return log ? out.filter((v) => v > 0) : out
}

// ---- Stage 3a: a shape's figures --------------------------------------------------

// A figure is one piece of a shape, in data units, given as an object
// with one key, the figure's kind, holding its numbers (null where
// missing), as the conformance fixtures write it and Go's ShapeLine,
// ShapeCircle, ShapeArc and ShapeRect take them:
//
//   { line: [x0, y0, x1, y1] }      a straight line
//   { circle: [cx, cy, r] }         r > 0
//   { arc: [cx, cy, r, from, to] }  counter-clockwise (y up) from the
//                                   angle from to the angle to, in
//                                   degrees, 0 along +x and 90 along +y;
//                                   to > from, 360 or more a whole circle
//   { rect: [x0, y0, x1, y1, r] }   opposite corners in either order,
//                                   corners rounded with r ≥ 0, held to
//                                   half a side
const FIGURE_ARITY = { line: 4, circle: 3, arc: 5, rect: 5 }

// figure checks a figure's structure (a wrong key or count of numbers is
// an error) and returns { kind, v }, v its numbers with every one that is
// missing (null, not finite or beyond ±1e300) as NaN: values never cause
// an error, a figure with a missing one is not drawn.
function figure(f, j, desc) {
  const ks = f !== null && typeof f === 'object' && !Array.isArray(f) ? Object.keys(f) : []
  const kind = ks[0]
  if (ks.length !== 1 || !Object.hasOwn(FIGURE_ARITY, kind) || !Array.isArray(f[kind]) || f[kind].length !== FIGURE_ARITY[kind]) {
    throw new RangeError(`render: ${desc}: figures[${j}] is not {line: [4 numbers]}, {circle: [3]}, {arc: [5]} or {rect: [5]}`)
  }
  return { kind, v: f[kind].map((n) => (finite(n) ? n : NaN)) }
}

// figureDrawn reports whether a figure is drawn, as Go's Figure.drawn
// does: every number present, and a radius that is positive (a circle,
// an arc) or not negative (a rectangle's corners); an arc's to after its
// from.
function figureDrawn({ kind, v }) {
  if (!v.every(finite)) return false
  if (kind === 'circle') return v[2] > 0
  if (kind === 'arc') return v[2] > 0 && v[4] > v[3]
  if (kind === 'rect') return v[4] >= 0
  return true
}

const fullTurn = (v) => v[4] - v[3] >= 360

// cosSinDeg returns the cosine and sine of a degrees, exact at multiples
// of 90 (as Go's cosSinDeg), so that the points a rink's arcs end on do
// not depend on how π/2 rounds.
function cosSinDeg(a) {
  a %= 360
  if (a < 0) a += 360
  const exact = { 0: [1, 0], 90: [0, 1], 180: [-1, 0], 270: [0, -1] }[a]
  return exact ?? [Math.cos((a * Math.PI) / 180), Math.sin((a * Math.PI) / 180)]
}

// figureExtent returns a drawn figure's bounding box [x0, y0, x1, y1] in
// data units, held to ±1e300: an arc's covers its two ends and every
// quarter point (0, 90, 180 or 270 degrees) it passes.
function figureExtent({ kind, v }) {
  const hold = (n) => Math.max(-1e300, Math.min(1e300, n))
  let box
  if (kind === 'circle' || (kind === 'arc' && fullTurn(v))) {
    box = [v[0] - v[2], v[1] - v[2], v[0] + v[2], v[1] + v[2]]
  } else if (kind === 'arc') {
    const [cx, cy, r, from, to] = v
    box = [Infinity, Infinity, -Infinity, -Infinity]
    const join = (a) => {
      const [c, s] = cosSinDeg(a)
      const [x, y] = [cx + r * c, cy + r * s]
      box = [Math.min(box[0], x), Math.min(box[1], y), Math.max(box[2], x), Math.max(box[3], y)]
    }
    join(from)
    join(to)
    // At most four, by count as in Go: on angles past 2^53 adding 90 may
    // not move a float.
    const first = Math.ceil(from / 90) * 90
    for (let i = 0; i < 4 && first + i * 90 < to; i++) join(first + i * 90)
  } else {
    box = [Math.min(v[0], v[2]), Math.min(v[1], v[3]), Math.max(v[0], v[2]), Math.max(v[1], v[3])]
  }
  return box.map(hold)
}

/**
 * shapePath returns the path data of a shape's drawn figures, one subpath
 * each, in root viewBox units, or '' when none is drawn, as Go's
 * shapePath writes it: a line "M x0,y0 L x1,y1"; a circle two half arcs
 * from its right end, "M cx+rx,cy A … cx-rx,cy A … cx+rx,cy Z"; an arc
 * "M start A rx,ry,0,large,0,end" (sweep 0: counter-clockwise with y up is
 * counter-clockwise on screen too); a rectangle clockwise from its top
 * edge's left end, "M H A V A H A V A Z", the arcs kept at r = 0. Radii
 * scale by each axis's px per unit (rx = r·kx, ry = r·ky, each at most
 * 1e6 px), so a circle is round only on an equal scale (chart.equalScale).
 * Positions are clamped at ±1e6 px. plot is { x, y, L, R, T, B }, the
 * mappers and the plot box.
 */
export function shapePath(figs, { x, y, L, R, T, B }) {
  if (x.d0 === null || x.d0 === undefined) return ''
  const kx = Math.abs((R - L) / (x.d1 - x.d0))
  const ky = Math.abs((B - T) / (y.y1 - y.y0))
  if (!finite(kx) || !finite(ky)) return ''
  const px = (v) => clampPx(x.map(v))
  const py = (v) => clampPx(y.map(v))
  const radius = (r, k) => Math.min(r * k, MAX_PX)
  const pt = (a, b) => `${num(a)},${num(b)}`
  const arc = (rx, ry, large, sweep, ex, ey) => `A${num(rx)},${num(ry)},0,${large ? 1 : 0},${sweep ? 1 : 0},${pt(ex, ey)}`
  const circle = (cx, cy, rx, ry) => `M${pt(cx + rx, cy)}${arc(rx, ry, false, false, cx - rx, cy)}${arc(rx, ry, false, false, cx + rx, cy)}Z`
  let d = ''
  for (const f of figs) {
    if (!figureDrawn(f)) continue
    const { kind, v } = f
    if (kind === 'line') {
      d += `M${pt(px(v[0]), py(v[1]))}L${pt(px(v[2]), py(v[3]))}`
    } else if (kind === 'circle' || (kind === 'arc' && fullTurn(v))) {
      d += circle(px(v[0]), py(v[1]), radius(v[2], kx), radius(v[2], ky))
    } else if (kind === 'arc') {
      const [cx, cy, rx, ry] = [px(v[0]), py(v[1]), radius(v[2], kx), radius(v[2], ky)]
      const [c0, s0] = cosSinDeg(v[3])
      const [c1, s1] = cosSinDeg(v[4])
      d += `M${pt(clampPx(cx + rx * c0), clampPx(cy - ry * s0))}` +
        arc(rx, ry, v[4] - v[3] > 180, false, clampPx(cx + rx * c1), clampPx(cy - ry * s1))
    } else {
      const [l, r] = [px(v[0]), px(v[2])].sort((a, b) => a - b)
      const [t, b] = [py(v[1]), py(v[3])].sort((a, b) => a - b)
      const rx = Math.min(radius(v[4], kx), (r - l) / 2)
      const ry = Math.min(radius(v[4], ky), (b - t) / 2)
      d += `M${pt(l + rx, t)}H${num(r - rx)}${arc(rx, ry, false, true, r, t + ry)}` +
        `V${num(b - ry)}${arc(rx, ry, false, true, r - rx, b)}` +
        `H${num(l + rx)}${arc(rx, ry, false, true, l, b - ry)}` +
        `V${num(t + ry)}${arc(rx, ry, false, true, l + rx, t)}Z`
    }
  }
  return d
}

// checkBox checks a box's structure, as Go's checkBox does: exactly one of
// samples and stats (an empty box, with no categories, may set neither),
// one entry per category. It returns the box's y placeholders, one per
// category, which boxEdges replaces with the medians.
function checkBox(m, mi, n) {
  const hasSamples = m.samples != null
  const hasStats = m.stats != null
  if (hasSamples === hasStats && (hasSamples || n > 0)) throw new RangeError(`render: mark ${mi} (box): set one of samples and stats`)
  for (const [field, list] of [['samples', m.samples], ['stats', m.stats]]) {
    if (list != null && list.length !== n) throw new RangeError(`render: mark ${mi} (box): ${field} has ${list.length} values but x has ${n}`)
  }
  return new Array(n).fill(null)
}

// checkCandle checks a candle's structure, as Go's checkCandle does: one
// open, high, low and close per x value. It returns the closes, the
// candle's ys (the caller's array, never written to).
function checkCandle(m, mi, n) {
  for (const field of ['open', 'high', 'low', 'close']) {
    const list = m[field] ?? []
    if (list.length !== n) throw new RangeError(`render: mark ${mi} (candle): ${field} has ${list.length} values but x has ${n}`)
  }
  return m.close ?? []
}

// candleRowKeys sets a candle's row keys on time or linear x (s.rowKeys,
// null where the x value is missing) and its id keys (s.idKeys): the key
// set of spec §4.1 over the row keys of every present x value, in data
// order, drawn or not, so a candle's id does not depend on which others
// are drawn. A time no row key can write (outside years 1 to 9999) is a
// missing x value. An x value twice is an error, compared by row key, so
// -0 and 0 are one value.
function candleRowKeys(s, kind, mi) {
  const key = kind === 'time' ? timeValue : number
  s.rowKeys = s.xs.map((v, i) => {
    if (v === null) return null
    try {
      return key(v)
    } catch {
      s.xs[i] = null
      return null
    }
  })
  const present = s.rowKeys.filter((k) => k !== null)
  const seen = new Set()
  for (const k of present) {
    if (seen.has(k)) throw new RangeError(`render: mark ${mi} (candle): x value ${k} appears more than once`)
    seen.add(k)
  }
  const ids = keys(present)
  let j = 0
  s.idKeys = s.rowKeys.map((k) => (k === null ? null : ids[j++]))
}

// slotClass is the classes of every element a series' hp-sN marks (its
// group, legend keys and end dot): hp-sN, any further hp-* classes (more),
// then its author classes.
// The neutral level of diverging bars is told from the others by class, not by slot.
const slotClass = (s, more = '') => [`hp-s${s.slot}`, s.neutral && 'hp-neutral', more, s.css].filter(Boolean).join(' ')

// ---- Stage 7: stacking --------------------------------------------------------

/**
 * stack fills each series' lo and hi edges in data units, NaN where a
 * point is missing. Lines and dots have only hi (their value). Unstacked
 * bars, bins and areas start at zero (an area at its base when it has one).
 * Stacked bars stack by category (bins by interval), positive values upward from the
 * category's positive total and negative values downward from its negative
 * one, so the two never cancel. Stacked areas stack on the earlier areas
 * at the same x, in mark order, ignoring base; within one series a
 * repeated x does not stack on itself (the last value wins). Lines and
 * dots never stack. Values shown (tips, table, titles) stay the raw ones.
 * A bubble (a dot of a series with size) whose size is missing (validSize)
 * is missing, as a missing y is.
 * A waterfall's edges are its running total (waterfallEdges), stacked or
 * not, a box's its whiskers and outliers (boxEdges) and a candle's its low
 * and high (candleEdges), never stacked. The levels of diverging bars stack
 * away from the centre line whatever stacked says (divergingEdges), and a
 * dumbbell is as a dot.
 */
export function stack(series, stacked) {
  if (series[0]?.type === 'diverging') return divergingEdges(series) // drawn only with other levels
  const areaTotal = new Map()
  const piles = { pos: new Map(), neg: new Map() }
  for (const s of series) {
    if (s.type === 'waterfall') {
      waterfallEdges(s)
      continue
    }
    if (s.type === 'box') {
      boxEdges(s)
      continue
    }
    if (s.type === 'candle') {
      candleEdges(s)
      continue
    }
    if (s.type === 'cells') {
      cellEdges(s)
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
      if (s.type === 'dot' && s.size && !validSize(s.size[i])) continue // a bubble with no size is missing
      if (pointLike(s)) {
        hi = v
      } else if (s.type === 'area' && stacked) {
        lo = areaTotal.get(xv) ?? 0
        hi = lo + v
        if (finite(hi)) own.set(xv, hi)
      } else if (s.type === 'area' && s.base) {
        if (finite(s.base[i])) [lo, hi] = [s.base[i], v]
      } else if ((s.type === 'bar' || s.type === 'bins') && stacked) {
        const pile = v >= 0 ? piles.pos : piles.neg
        lo = pile.get(xv) ?? 0
        hi = lo + v
        if (finite(hi)) pile.set(xv, hi)
      } else {
        [lo, hi] = [0, v]
      }
      if (!finite(hi) || (!pointLike(s) && !finite(lo))) continue
      s.lo[i] = lo
      s.hi[i] = hi
    }
    for (const [k, v] of own) areaTotal.set(k, v)
  }
}

// pointLike reports whether a series is drawn at its values, not from a baseline to them.
const pointLike = (s) => ['line', 'dot', 'dumbbell'].includes(s.type)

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

/**
 * quantile7 returns the p-quantile of sorted (ascending, not empty) by R's
 * type 7, the default of NumPy and d3: at index h = (n − 1)·p,
 * interpolated between the values at ⌊h⌋ and ⌊h⌋ + 1 as
 * v0 + (v1 − v0)·(h − ⌊h⌋), d3.quantile's arithmetic (and Go's).
 */
export function quantile7(sorted, p) {
  const n = sorted.length
  const h = (n - 1) * p
  const i = Math.floor(h)
  if (i >= n - 1) return sorted[n - 1]
  const [v0, v1] = [sorted[i], sorted[i + 1]]
  return v0 + (v1 - v0) * (h - i)
}

/**
 * boxSummary returns the box of one category's samples, as Go's summarize
 * does: { ok, low, q1, med, q3, high, out, n }, ok false when no sample is
 * valid. Quartiles are R-7 (quantile7). Unless minMax, the whiskers follow
 * Tukey's rule: the fences Q1 − 1.5·IQR and Q3 + 1.5·IQR are inclusive,
 * each whisker ends at the most extreme sample on or inside its fence but
 * never inside the box (at Q1 or Q3 when no sample lies between), and the
 * samples strictly beyond a fence are the outliers, ascending. minMax
 * draws the whiskers to the extremes, with no outliers. Missing values
 * (null, NaN, the infinities, beyond ±1e300) are ignored; samples is not
 * modified.
 */
export function boxSummary(samples, minMax = false) {
  const v = Float64Array.from((Array.isArray(samples) ? samples : []).filter(finite)).sort() // one numeric sort
  const n = v.length
  if (!n) return { ok: false, out: [], n: 0 }
  const b = { ok: true, low: v[0], q1: quantile7(v, 0.25), med: quantile7(v, 0.5), q3: quantile7(v, 0.75), high: v[n - 1], out: [], n }
  if (minMax) return b
  const iqr = b.q3 - b.q1
  const [loFence, hiFence] = [b.q1 - TUKEY_K * iqr, b.q3 + TUKEY_K * iqr]
  let lo = 0
  while (lo < n && v[lo] < loFence) lo++
  let hi = n
  while (hi > lo && v[hi - 1] > hiFence) hi--
  if (lo < n) b.low = Math.min(v[lo], b.q1)
  if (hi > 0) b.high = Math.max(v[hi - 1], b.q3)
  b.out = [...v.subarray(0, lo), ...v.subarray(hi)]
  return b
}

/**
 * statsSummary returns the box of a precomputed [low, q1, median, q3, high]
 * and whether it is out of order. One that is null, or has a missing
 * number, is no data (not out of order); one not in order
 * (low ≤ q1 ≤ median ≤ q3 ≤ high) is not drawn.
 */
export function statsSummary(st) {
  const v = Array.isArray(st) ? st.slice(0, 5) : []
  if (v.length < 5 || !v.every(finite)) return { box: { ok: false, out: [], n: 0 }, disorder: false }
  if (v.some((x, k) => k > 0 && x < v[k - 1])) return { box: { ok: false, out: [], n: 0 }, disorder: true }
  const [low, q1, med, q3, high] = v
  return { box: { ok: true, low, q1, med, q3, high, out: [], n: 0 }, disorder: false }
}

/**
 * boxEdges fills a box series' summaries (box), its ys (the medians, null
 * where no box is drawn), the count of stats entries out of order
 * (disorder) and its edges: from the lowest to the highest whisker end or
 * outlier, NaN where no box is drawn, so the y domain covers both.
 */
export function boxEdges(s) {
  const n = s.xs.length
  s.box = []
  s.disorder = 0
  s.ys = new Array(n).fill(null)
  s.lo = new Array(n).fill(NaN)
  s.hi = new Array(n).fill(NaN)
  for (let i = 0; i < n; i++) {
    let b
    if (s.stats) {
      const r = statsSummary(s.stats[i])
      if (r.disorder) s.disorder++
      b = r.box
    } else {
      b = boxSummary(s.samples?.[i], s.minMax)
    }
    s.box.push(b)
    if (!b.ok) continue
    s.ys[i] = b.med
    s.lo[i] = b.out.length ? Math.min(b.low, b.out[0]) : b.low
    s.hi[i] = b.out.length ? Math.max(b.high, b.out.at(-1)) : b.high
  }
}

/**
 * candleState says whether candle i of s can be drawn, as Go's candleState
 * does: 'drawn' when its x value and all four prices are present and in
 * order (low ≤ min(open, close), high ≥ max(open, close)); 'disorder' when
 * they are present but not in order, which the description counts;
 * 'none' when one is missing (no data).
 */
export function candleState(s, i) {
  const [o, h, l, c] = [s.open[i], s.high[i], s.low[i], s.ys[i]]
  if (s.xs[i] === null || ![o, h, l, c].every(finite)) return 'none'
  return h < Math.max(o, c) || l > Math.min(o, c) ? 'disorder' : 'drawn'
}

/**
 * candleEdges fills a candle's edges, from its low to its high where the
 * candle is drawn and NaN elsewhere, so the y domain is the extent of the
 * lows and highs (zero is not forced).
 */
export function candleEdges(s) {
  const n = s.ys.length
  s.lo = new Array(n).fill(NaN)
  s.hi = new Array(n).fill(NaN)
  for (let i = 0; i < n; i++) {
    if (candleState(s, i) === 'drawn') [s.lo[i], s.hi[i]] = [s.low[i], s.high[i]]
  }
}

// ---- Cells: a binned heatmap (ADR 0008) -----------------------------------------
//
// A cells mark is one series whose points are the centres of its grid's
// cells, read in mode xy. Its values colour the cells in steps of the
// ramp, never its slot.

const MAX_CELLS = 2000 // the most cells a grid may hold, as Go's maxCells

// gridLine and gridCentre return the data value of grid line k and of the
// centre of the cells in column (or row) k, computed as Go's edgeX and
// centerX are (spec §3.3), so every port keys a cell alike.
const gridLine = (o, size, k) => o + k * size
const gridCentre = (o, size, k) => o + (k + 0.5) * size

/**
 * cellsSeries checks a cells mark, as Go's checkCells does, and returns
 * its series: xs and ys the centres of its cells, and cells, its grid
 * { x0, y0, size, cols, rows, vals, edges, format, headings, texts, q,
 * key }, q each cell's ramp class (0 for a missing value: not drawn) and
 * key each drawn cell's id key (spec §4.1: one key set over the drawn
 * cells' centres "{cx}/{cy}" in the number form, row-major), '' for the
 * others. Values never throw; the grid's shape does.
 */
function cellsSeries(chart, m, mi, index) {
  const desc = m.name ? `mark ${mi} (cells ${JSON.stringify(m.name)})` : `mark ${mi} (cells)`
  const fail = (msg) => new RangeError(`render: ${desc}: ${msg}`)
  const { x0, y0, cellSize: size, cols } = m
  const vals = m.values ?? []
  const edges = m.thresholds ?? []
  if (!finite(x0) || !finite(y0)) throw fail(`x0 ${x0} and y0 ${y0} must be finite and within ±1e300`)
  if (!finite(size) || !(size > 0)) throw fail(`cellSize ${size} must be finite and positive`)
  if (!Number.isInteger(cols) || cols < 1) throw fail(`cols ${cols} must be a whole number, at least 1`)
  if (!Array.isArray(vals)) throw fail('values must be an array')
  const n = vals.length
  if (n % cols !== 0) throw fail(`values has ${n} values, not a whole number of rows of cols ${cols}`)
  if (n > MAX_CELLS) throw fail(`the grid has ${n} cells, more than ${MAX_CELLS}`)
  const rows = n / cols
  const [xEnd, yEnd] = [gridLine(x0, size, cols), gridLine(y0, size, rows)]
  if (!finite(xEnd) || !finite(yEnd)) throw fail(`the grid's far edges (${xEnd}, ${yEnd}) are beyond ±1e300`)
  if (!Array.isArray(edges) || edges.length < 1 || edges.length > 6) throw fail(`thresholds has ${Array.isArray(edges) ? edges.length : 0} edges; give 1 to 6`)
  if (edges.some((t, i) => !finite(t) || (i > 0 && !(t > edges[i - 1])))) throw fail(`thresholds ${JSON.stringify(edges)} must be finite and strictly ascending`)
  for (const f of ['headings', 'texts']) {
    if (m[f] != null && (!Array.isArray(m[f]) || m[f].length !== n)) throw fail(`${f} has ${Array.isArray(m[f]) ? m[f].length : 0} values but values has ${n}`)
  }
  // A fixed x domain's edge inside the grid lies on a grid line, so that
  // no cell straddles it (half in its tooltip rows, half not). One that
  // align() gave may end anywhere in a grid that waits for its values, since
  // that asks for no room.
  const d = n === 0 && aligned(chart.x) ? null : chart.x?.domain
  if (Array.isArray(d) && finite(d[0]) && finite(d[1]) && d[0] !== d[1]) {
    for (const e of [Math.min(d[0], d[1]), Math.max(d[0], d[1])]) {
      if (e <= x0 || e >= xEnd) continue
      const c = Math.round((e - x0) / size)
      if (Math.abs(gridLine(x0, size, c) - e) > 1e-9 * size) throw fail(`x.domain edge ${e} cuts through a column of cells; start the grid or the domain on a grid line`)
    }
  }
  const xs = vals.map((_, i) => gridCentre(x0, size, i % cols))
  const ys = vals.map((_, i) => gridCentre(y0, size, Math.floor(i / cols)))
  const q = vals.map((v) => (finite(v) ? rampClass(v, edges) : 0))
  const drawn = q.flatMap((c, i) => (c ? [i] : []))
  const ids = keys(drawn.map((i) => `${number(xs[i])}/${number(ys[i])}`))
  const key = vals.map(() => '')
  drawn.forEach((i, j) => { key[i] = ids[j] })
  return {
    type: 'cells',
    mark: mi,
    index,
    name: m.name || `Series ${index + 1}`,
    keyInput: m.name || `#${index}`,
    pin: m.slot,
    css: authorClass(m, mi),
    xs,
    ys,
    cells: { x0, y0, size, cols, rows, vals, edges, format: m.format, headings: m.headings ?? null, texts: m.texts ?? null, q, key },
  }
}

/** cellEdges fills a cells series' edges: each drawn cell's centre y as its hi, NaN elsewhere; lo is NaN throughout. */
export function cellEdges(s) {
  s.lo = s.ys.map(() => NaN)
  s.hi = s.ys.map((v, i) => (s.cells.q[i] ? v : NaN))
}

// cellExtent returns what a cells grid adds to the automatic domain of
// axis ('x' or 'y'): its outer edges, empty cells included, so that the
// axes do not move as cells fill. Nothing for a grid with no cells.
function cellExtent(series, axis) {
  const out = []
  for (const s of series) {
    const g = s.cells
    if (!g || !g.vals.length) continue
    out.push(...(axis === 'x' ? [g.x0, gridLine(g.x0, g.size, g.cols)] : [g.y0, gridLine(g.y0, g.size, g.rows)]))
  }
  return out
}

// cellNumber formats a cell's value, or a threshold, with the mark's
// format, or as a plain number: never through y.format or y.unit, whose
// units are the grid's (feet on a rink).
const cellNumber = (g, v) => (g.format ? dashText(g.format(v)) || DASH : plainNumber(v))

// cellValue is cell i's value as tooltips, titles and the table read it:
// its texts entry, or its formatted value.
function cellValue(s, i) {
  const g = s.cells
  if (g.texts?.[i]) return dashText(g.texts[i])
  return finite(g.vals[i]) ? cellNumber(g, g.vals[i]) : DASH
}

// axisText writes an x or y value of the grid, or a range of two, through
// x.format or y.format when set, else six significant digits and the
// axis's unit once.
const plain6 = (v) => number(Number(v.toPrecision(6)))
function axisText(chart, axis, a, b) {
  const { format, unit = '' } = chart[axis] ?? {}
  if (format) return b === undefined ? format(a) : `${format(a)}–${format(b)}`
  return (b === undefined ? plain6(a) : `${plain6(a)}–${plain6(b)}`) + unit
}

// cellHeading is cell i's heading: its headings entry, or its x and y
// ranges, "10–20, 0–10".
function cellHeading(ctx, s, i) {
  const g = s.cells
  if (g.headings?.[i]) return g.headings[i]
  const [c, r] = [i % g.cols, Math.floor(i / g.cols)]
  return `${axisText(ctx.chart, 'x', gridLine(g.x0, g.size, c), gridLine(g.x0, g.size, c + 1))}, ` +
    axisText(ctx.chart, 'y', gridLine(g.y0, g.size, r), gridLine(g.y0, g.size, r + 1))
}

// cellLegend returns a cells series' legend keys. They depend on the
// thresholds only, so the legend stays put as values change.
const cellLegend = (s) => rampKeys(s.cells.edges, (v) => cellNumber(s.cells, v))

const MAX_CELLS_NAMED = 3 // the highest cells the description names

// describeCells says, as Go's describeCells does, what a cells series
// shows inside the x domain: how many cells, the grid, the range of their
// values and the number of steps, and the highest three (ties in
// row-major order), so a screen reader hears the hot spots without
// reading every row.
function describeCells(ctx, s) {
  const g = s.cells
  const inside = g.q.flatMap((q, i) => (q && ctx.x.inDomain(s.xs[i]) ? [i] : []))
  let out = ` Cells of ${s.name}: `
  if (!inside.length) return `${out}none with a value.`
  const size = plainNumber(g.size)
  out += `${inside.length === 1 ? '1 cell' : `${inside.length} cells`} of ${size} by ${size} over x ` +
    `${axisText(ctx.chart, 'x', g.x0)} to ${axisText(ctx.chart, 'x', gridLine(g.x0, g.size, g.cols))} and y ` +
    `${axisText(ctx.chart, 'y', g.y0)} to ${axisText(ctx.chart, 'y', gridLine(g.y0, g.size, g.rows))}`
  const vs = inside.map((i) => g.vals[i])
  out += `; values ${cellNumber(g, Math.min(...vs))} to ${cellNumber(g, Math.max(...vs))} in ${g.edges.length + 1} steps.`
  const top = [...inside].sort((a, b) => g.vals[b] - g.vals[a]).slice(0, MAX_CELLS_NAMED) // stable: ties in row-major order
  return `${out} Highest: ${top.map((i) => `${cellNumber(g, g.vals[i])} at ${cellHeading(ctx, s, i)}`).join('; ')}.`
}

// ---- Stage 1: x mappers ---------------------------------------------------------
//
// Each returns the chart's x scale: attr (data-hp-x, or null with no x
// values), map (data value to viewBox x), inDomain, key (the row key of
// spec §1.1), text (a row heading), order (axis order) and ticks.

// candlePad returns how far an automatic x domain is widened on each side
// so that a candle's first and last bodies are whole, as Go's candlePad
// does: half the smallest gap between the x values of its drawn candles
// (bodies are 0.6 of that gap, so half of it holds half a body and some
// air). It is 0 without a candle, on categories, or with fewer than two
// drawn candles (a single value is widened as any is). A candle that is
// not drawn does not count toward the gap, but its x still counts toward
// the extent. A fixed x.timeDomain or x.domain is used as given, so a
// live window that slides keeps exactly the span it asks for.
function candlePad(series) {
  const s = series.find((m) => m.type === 'candle') // a chart holds one candle
  if (!s || s.xKind === 'band') return 0
  const xs = s.xs.filter((v, i) => candleState(s, i) === 'drawn').sort((a, b) => a - b)
  let gap = Infinity
  for (let k = 1; k < xs.length; k++) gap = Math.min(gap, xs[k] - xs[k - 1]) // > 0: an x value appears once
  return xs.length > 1 ? gap / 2 : 0
}

// The time domain stays within years 1 to 9999 UTC, as Go's does.
const MIN_DOMAIN_MS = -62_135_596_800_000 // 0001-01-01T00:00:00Z
const MAX_DOMAIN_MS = 253_402_300_800_000 // 9999-12-31T23:59:59.999999999Z as a float64 of ms

// xAsk and yAsk return what the data of a chart ask of its axes (prepare):
// extra(axis) holds the values that join them beside the series' own, the
// annotations' among them (annotExtent).
function xAsk(kind, series, extra, list) {
  if (kind === 'band') return { kind, cats: list ?? [...new Set(series.flatMap((s) => s.xs))] }
  let [lo, hi] = extent([...series.flatMap((s) => s.xs), ...extra('x')])
  const pad = lo === null ? 0 : candlePad(series)
  if (kind === 'linear') return { kind, lo, hi, pad, whole: series.some((s) => s.edges) }
  // An automatic time domain with a candle is the extent of every x value,
  // widened by candlePad on each side (exactly: never rounded).
  if (pad > 0) [lo, hi] = [Math.max(lo - pad, MIN_DOMAIN_MS), Math.min(hi + pad, MAX_DOMAIN_MS)]
  return { kind, lo, hi }
}

function yAsk(axis, series, rules, extra) {
  const [lo, hi] = yExtent(series, rules, extra)
  return {
    lo,
    hi,
    zero: Boolean(axis.zero) || series.some((s) => ['bar', 'bins', 'area', 'waterfall', 'bullet'].includes(s.type)),
    centred: series.some((s) => s.type === 'diverging'),
  }
}

// sharedStep returns the step of the ticks of an axis whose fixed domain
// align() (align.mjs) gave it, or 0. They are the multiples of step, the
// largest that the charts of one size rounded the domain to, thinned where
// they would crowd (thinSteps).
const sharedStep = (axis) => aligned(axis)?.step ?? 0

const xMappers = {
  // time's fit ({ r, len }, or none) is the largest bubble radius and the
  // plot width of the first layout: each end of an automatic time domain
  // moves out by bubblePad of its span, after a one-point widening; a
  // fixed domain is kept.
  time({ chart, x: ask }, L, R, fit = null) {
    let [d0, d1] = chart.x?.timeDomain ?? [ask.lo, ask.hi]
    if (d0 !== null && d0 === d1) [d0, d1] = [d0 - 30_000, d1 + 30_000]
    if (fit && d0 !== null && !chart.x?.timeDomain) {
      const p = Math.floor(bubblePad(d1 - d0, fit.r, fit.len)) // whole ms, as candlePad's domain is
      ;[d0, d1] = [Math.max(d0 - p, MIN_DOMAIN_MS), Math.min(d1 + p, MAX_DOMAIN_MS)]
    }
    const map = (t) => L + ((t - d0) / (d1 - d0)) * (R - L)
    const ticks = timeTicks(d0, d1, R - L)
    return {
      kind: 'time',
      attr: d0 === null ? null : `time ${number(d0)} ${number(d1)}`, // exact, never rounded (spec §4.2)
      d0,
      d1,
      map,
      inDomain: (t) => t >= d0 && t <= d1,
      key: timeValue,
      text: chart.heading ?? heading,
      order: (a, b) => a - b,
      ticks: ticks.map((t) => [map(t), tickLabel(t, ticks)]),
      describe: (rows) => `X axis time (UTC)${span(rows)}.`,
    }
  },

  // linear's over ([d0, d1, step, extended], or none) is an automatic
  // domain the bubbles set (bubbleFit) or kept, used as given: not
  // rounded, not widened for candles again, its ticks the multiples of
  // step (the first layout's) inside it, thinned on one they extended
  // (thinSteps) so that every label clears the next by TICK_GAP_X, with
  // room for the widest. auto is false on a fixed domain. With bins an
  // automatic domain is not rounded, so that their bars meet the plot's
  // edges.
  linear({ chart, x: ask }, L, R, over = null) {
    const count = Math.max(2, Math.floor((R - L) / 70))
    const fixed = chart.x?.domain
    const auto = !(fixed && finite(fixed[0]) && finite(fixed[1]) && fixed[0] !== fixed[1])
    const shared = auto ? 0 : sharedStep(chart.x)
    const extended = Boolean(auto ? over?.[3] : shared)
    let d0 = null
    let d1 = null
    let step = 1
    if (!auto) {
      [d0, d1] = [Math.min(...fixed), Math.max(...fixed)]
      step = shared || nice(d1 - d0, count)
    } else if (over) {
      [d0, d1] = over
      step = over[2] ?? nice(d1 - d0, count)
    } else {
      const { lo, hi, pad } = ask
      if (lo !== null) {
        let [a, b] = widen(lo, hi)
        if (!cuts(b - a, count)) [a, b] = [lo - 1, hi + 1]
        step = nice(b - a, count)
        d0 = ask.whole ? a : Math.min(clean(Math.floor(a / step) * step), a)
        d1 = ask.whole ? b : Math.max(clean(Math.ceil(b / step) * step), b)
        // A candle's padding widens the nice domain only where it falls
        // short of candlePad past the extent, and is not rounded again:
        // rounding the padded extent would often add a whole step a side.
        if (pad > 0) [d0, d1] = [Math.min(d0, lo - pad), Math.max(d1, hi + pad)]
      }
    }
    const map = (v) => L + ((v - d0) / (d1 - d0)) * (R - L)
    const xUnit = chart.x?.unit ?? ''
    return {
      kind: 'linear',
      attr: d0 === null ? null : `linear ${number(d0)} ${number(d1)}`, // drawn through exactly these (spec §4.2)
      d0,
      d1,
      step,
      auto,
      extended,
      map,
      inDomain: (v) => v >= d0 && v <= d1,
      key: number, // the number form; -0 is "0"
      text: chart.x?.format ?? ((v) => number(Number(v.toPrecision(6))) + xUnit),
      order: (a, b) => a - b,
      ticks: d0 === null ? [] : linearTicks(d0, d1, step, R - L, extended).map((v) => [map(v), number(v)]),
      describe: () => (d0 === null ? 'No x values.' : `X axis ${number(d0)} to ${number(d1)}${xUnit}.`),
    }
  },

  // log is linear's over floats on a log axis (x.log), of kind linear too:
  // an automatic domain is rounded outward to 1, 2 or 5 times a power of
  // ten (niceLog), its ticks are 1, 2 and 5 times powers of ten or those
  // powers (logTicks), as many as clear each other. over ([d0, d1]) is
  // linear's: used as given.
  log({ chart, x: { lo, hi } }, L, R, over = null) {
    const fixed = fixedLogDomain(chart.x)
    const [d0, d1] = fixed ?? over ?? (lo === null ? [null, null] : niceLog(...logDomain(lo, hi)))
    const map = d0 === null ? () => NaN : logMap(d0, d1, L, R)
    const label = logLabel(d0, d1)
    const clear = (a, b) => map(b) - map(a) >= (textWidth(label(a)) + textWidth(label(b))) / 2 + TICK_GAP_X
    const ticks = d0 === null ? [] : logAxisTicks(d0, d1, Math.max(2, Math.floor((R - L) / 70)), clear)
    const xUnit = chart.x.unit ?? ''
    return {
      kind: 'linear',
      log: true,
      attr: d0 === null ? null : `log ${number(d0)} ${number(d1)}`,
      d0,
      d1,
      auto: !fixed,
      map,
      inDomain: (v) => v >= d0 && v <= d1,
      key: number,
      text: chart.x.format ?? ((v) => number(Number(v.toPrecision(6))) + xUnit),
      order: (a, b) => a - b,
      ticks: ticks.map((v) => [map(v), label(v)]),
      describe: () => (d0 === null ? 'No x values.' : `X axis ${number(d0)} to ${number(d1)}${xUnit}, log scale.`),
    }
  },

  // The categories are x.categories, or those of the series in order of
  // first appearance in mark order; a band row and its bars share {catKey}
  // (spec §4.1).
  band({ chart, x: { cats } }, L, R) {
    const listed = chart.x?.categories?.length ? cats.map((t) => ({ t })) : null // x.categories is told from end to end, data there or not
    const index = new Map(cats.map((c, i) => [c, i]))
    const bw = (R - L) / Math.max(cats.length, 1)
    const centre = (ci) => L + bw * (ci + 0.5)
    return {
      kind: 'band',
      attr: 'band',
      cats,
      catKeys: keys(cats),
      index,
      from: L,
      bw,
      centre,
      map: (c) => centre(index.get(c)),
      inDomain: () => true,
      key: (c) => c,
      text: (c) => c,
      order: (a, b) => index.get(a) - index.get(b),
      ticks: cats.map((c, ci) => [centre(ci), c]),
      describe: (rows) => `${cats.length} categories${span(rows && (listed ?? rows))}.`,
    }
  },
}

// logAxisTicks are a log axis's ticks for about count of them, thinned
// until neighbours are clear (spacedTicks): over less than a decade a
// linear axis's, on its nice step.
const logAxisTicks = (d0, d1, count, clear) => spacedTicks(
  (n) => (withinDecade(d0, d1) ? steps(d0, d1, nice(d1 - d0, n)) : logTicks(d0, d1, n)), count, clear)

// logLabel labels a log axis's ticks: over a decade or more each in its own
// compact form (1, 10, 1K), since no one suffix suits them all.
const logLabel = (d0, d1) => (d0 === null || withinDecade(d0, d1) ? number : compact)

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

// span names the ends of the rows a description covers; null, in mode xy, for none.
const span = (rows) => (rows?.length ? ` from ${rows[0].t} to ${rows.at(-1).t}` : '')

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
  // linear is the y scale: the given domain, its ends in either order
  // (equal ends are an automatic one's: fixedDomain), or the extent of every
  // drawn edge and rule on nice ticks, with zero in it for bars, bins,
  // areas, waterfalls, bullets and y.zero, and as far on both sides of it for
  // diverging bars, whose labels are magnitudes. A waterfall's edges are its running totals, so
  // every one is in the domain.
  // over ([y0, y1, step, extended], or none) is an automatic domain the
  // bubbles set (bubbleFit), used as given: not rounded, its ticks the
  // multiples of step (the first layout's) inside it, thinned (thinSteps)
  // so that they sit TICK_GAP_Y apart or more.
  linear({ chart, series, y: { lo, hi, zero, centred } }, T, B, over = null) {
    const axis = chart.y ?? {}
    if (centred) [lo, hi] = divergingDomain([lo, hi])
    if (lo > hi) [lo, hi] = [0, 1]
    if (zero) [lo, hi] = [Math.min(lo, 0), Math.max(hi, 0)]
    const count = Math.max(2, Math.floor((B - T) / 32))
    if (!cuts(hi - lo, count)) [lo, hi] = lo - 1 === lo ? widen(lo, hi) : [lo - 1, hi + 1] // a degenerate domain is widened (spec §4.2)
    let y0, y1, step
    const fixed = fixedDomain(axis, 'y')
    const shared = fixed ? sharedStep(axis) : 0
    if (fixed) {
      [y0, y1] = fixed
      step = shared || nice(y1 - y0, count)
    } else if (over) {
      [y0, y1] = over
      step = over[2] ?? nice(y1 - y0, count)
    } else {
      step = nice(hi - lo, count)
      y0 = clean(Math.floor(lo / step) * step)
      y1 = clean(Math.ceil(hi / step) * step)
      if (y0 === y1) [y0, y1] = [lo, hi] // values too close together for clean
    }
    const extended = Boolean(fixed ? shared : over?.[3])
    let ticks = []
    if (shared || (over && !fixed)) ticks = (extended ? thinSteps(y0, y1, step, B - T, TICK_GAP_Y) : steps(y0, y1, step)).filter((v, i, all) => i === 0 || v > all[i - 1])
    else for (let v = y0; v <= y1 + step / 1e6 && !(v <= ticks.at(-1)); v = clean(v + step)) ticks.push(v)
    return { y0, y1, step, extended, ticks, label: signless(series, axis) ? (v) => number(Math.abs(v)) : number, fixed: Boolean(fixed), map: (v) => B - ((v - y0) / (y1 - y0)) * (B - T) }
  },

  // log is the y scale of an axis with log, as xMappers.log is x's. Its
  // ticks sit TICK_GAP_Y apart or more. Zero is not on it.
  log({ chart, y: { lo, hi } }, T, B, over = null) {
    const fixed = fixedLogDomain(chart.y)
    const [y0, y1] = fixed ?? over ?? niceLog(...logDomain(lo, hi))
    const map = logMap(y0, y1, B, T)
    const ticks = logAxisTicks(y0, y1, Math.max(2, Math.floor((B - T) / 32)), (a, b) => Math.abs(map(a) - map(b)) >= TICK_GAP_Y)
    return { y0, y1, ticks, label: logLabel(y0, y1), log: true, fixed: Boolean(fixed), map }
  },
}

// yExtent returns the least and the greatest of every drawn edge, rule and
// extra value (annotExtent), or [Infinity, -Infinity] for none.
function yExtent(series, rules, extra) {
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
    if (s.type === 'bullet') bulletExtent(s).forEach(take)
  }
  rules.forEach((r) => take(r.y))
  extra.forEach(take)
  return [lo, hi]
}

// project maps a series' edges to viewBox units (NaN where missing) and
// indexes its plotted points by x value: at.get(x) lists them in data
// order. A bullet's target counts without a value: it has a reading.
function project(s, x, y) {
  s.px = s.xs.map((v) => (v === null ? NaN : x.map(v)))
  s.pyLo = s.lo.map((v) => (finite(v) ? y.map(v) : NaN))
  s.pyHi = s.hi.map((v) => (finite(v) ? y.map(v) : NaN))
  s.at = new Map()
  s.px.forEach((px, i) => {
    if (!finite(px) || !(finite(s.pyHi[i]) || hasTarget(s, i))) return
    const list = s.at.get(s.xs[i])
    if (list) list.push(i)
    else s.at.set(s.xs[i], [i])
  })
}

const plotted = (s, i) => finite(s.px[i]) && finite(s.pyHi[i])

// ---- Bubbles: the size channel on dots --------------------------------------------
//
// A dot with size is a bubble series: one size per point, drawn as the
// circle's area on one scale shared by every bubble in the chart
// (chart.bubble), so bubbles of different series compare. A point whose
// size is missing (validSize) is not drawn and has no row.

/**
 * bubbleScale checks chart.bubble, as Go checks Chart.Bubble, and returns
 * it with its defaults: { label (without the characters XML cannot carry;
 * 'Size' when empty), named (label is not 'Size'), unit (''), format
 * (a function, or undefined for the compact format), max (0: the largest
 * drawn size), radius (px of a bubble of size max, 20 when 0) }. max must
 * be 0 or positive and finite, radius 0 or from 1 to 1000. A chart.bubble
 * with no bubble series is ignored, not an error.
 */
export function bubbleScale(chart) {
  const b = chart.bubble ?? {}
  const max = b.max ?? 0
  if (max !== 0 && !(typeof max === 'number' && Number.isFinite(max) && max > 0)) {
    throw new RangeError(`render: bubble.max ${max} is not a positive finite number`)
  }
  const radius = b.radius ?? 0
  if (radius !== 0 && !(typeof radius === 'number' && radius >= 1 && radius <= 1000)) {
    throw new RangeError(`render: bubble.radius ${radius} is out of range (1 to 1000)`)
  }
  // As Go's sizeLabel: lone surrogates replaced and what XML cannot carry
  // dropped (as the markup drops it), so the table's data-hp-part reads
  // the label the payload holds; 'Size' when nothing is left.
  const label = xmlChars(wireText(b.label ?? '')) || 'Size'
  return { label, named: label !== 'Size', unit: b.unit ?? '', format: b.format, max, radius: radius || BUBBLE_RADIUS }
}

// drawnBubble reports whether point i of the bubble series s is drawn:
// its x is present and stack() gave it a value (its y and size are valid).
const drawnBubble = (s, i) => s.xs[i] !== null && finite(s.hi[i])

// bubbleTop returns the size drawn at the scale's radius: bubble.max, or
// when 0 the largest drawn size of every bubble series (0 when every size
// is 0, or none is drawn).
function bubbleTop(series, b) {
  if (b.max > 0) return b.max
  let top = 0
  for (const s of series) {
    if (s.size) s.size.forEach((v, i) => { if (drawnBubble(s, i) && v > top) top = v })
  }
  return top
}

/**
 * bubbleRadii sets each bubble series' radii (s.r, NaN where a point is not
 * drawn) for the plot L, R, T, B: radius·sqrt(size/top), the area growing
 * with the size, 0 for every bubble when top is 0, and at most a quarter
 * of the plot's shorter side (s.clamped[i] true where it holds one). It
 * returns the largest radius drawn (rMax) and how many bubbles the quarter
 * clamped.
 */
export function bubbleRadii(series, b, L, R, T, B) {
  const limit = Math.max(0, Math.min(R - L, B - T) / 4)
  let rMax = 0
  let clamped = 0
  for (const s of series) {
    if (!s.size) continue
    s.clamped = s.size.map(() => false)
    s.r = s.size.map((v, i) => {
      if (!drawnBubble(s, i)) return NaN
      const r = b.top > 0 ? b.radius * Math.sqrt(v / b.top) : 0
      if (r > limit) [clamped, s.clamped[i]] = [clamped + 1, true]
      const c = Math.min(r, limit)
      if (c > rMax) rMax = c
      return c
    })
  }
  return { rMax, clamped }
}

/**
 * bubblePad returns how far each end of an automatic time domain of width
 * span moves out, in data units, so a bubble of radius r px at its end
 * fits in a plot length px long: span·r / (length − 2r), evaluated left to
 * right as in Go and Python; 0 when that is not a finite positive number.
 * r and length are the first layout's, with unpadded domains; the padded
 * layout is not iterated, so a bubble may sit a pixel past the plot's
 * edge, inside the clip's 6 px. r is at most a quarter of the shorter
 * side, so length − 2r ≥ length/2. A linear domain is fitted by bubbleFit.
 */
export function bubblePad(span, r, length) {
  const pad = (span * r) / (length - 2 * r)
  return Number.isFinite(pad) && pad > 0 ? pad : 0
}

// bubblePoints returns each drawn bubble of radius above 0 as [v, r]: its
// value on axis ('x' or 'y') and its radius in px (the last bubbleRadii's).
function bubblePoints(series, axis) {
  const out = []
  for (const s of series) {
    if (!s.size) continue
    s.r.forEach((r, i) => { if (r > 0) out.push([axis === 'x' ? s.xs[i] : s.hi[i], r]) })
  }
  return out
}

/**
 * bubbleFit returns the domain an automatic linear axis draws so that its
 * bubbles fit, or null to keep [n0, n1], the domain the first layout drew
 * (rounded to whole steps, zero and a one-point widening in it). points
 * are the drawn bubbles as [v, r] (bubblePoints), length the plot's
 * length along the axis in px (P), and S = n1 − n0. When every bubble
 * fits, v − r·S/P ≥ n0 and v + r·S/P ≤ n1, the domain is kept. Otherwise,
 * with R the largest r, it is [lo, hi]: lo the least of n0 and every
 * v − r·S/(P − 2R), hi the greatest of n1 and every v + r·S/(P − 2R),
 * each evaluated left to right (r·S first) as in Go and Python. It never
 * crosses zero: lo is at least 0 when n0 ≥ 0, hi at most 0 when n1 ≤ 0
 * (a bubble at zero is then cut by the plot's edge). [lo, hi] is not
 * rounded again; with the second layout's margins a bubble may sit a pixel
 * or two past the plot's edge, inside the clip's 6 px. null too when
 * [lo, hi] is [n0, n1] or its span is not finite. r is at most a quarter
 * of the shorter side, so P − 2R ≥ P/2. zero is false on a log axis,
 * whose values and domain come as logarithms: they have no zero to stop at.
 */
export function bubbleFit(points, n0, n1, length, zero = true) {
  const S = n1 - n0
  if (points.every(([v, r]) => v - (r * S) / length >= n0 && v + (r * S) / length <= n1)) return null
  const R = Math.max(...points.map(([, r]) => r))
  let lo = n0
  let hi = n1
  for (const [v, r] of points) {
    lo = Math.min(lo, v - (r * S) / (length - 2 * R))
    hi = Math.max(hi, v + (r * S) / (length - 2 * R))
  }
  if (zero && n0 >= 0) lo = Math.max(lo, 0)
  if (zero && n1 <= 0) hi = Math.min(hi, 0)
  if ((lo === n0 && hi === n1) || !Number.isFinite(hi - lo)) return null
  return [lo, hi]
}

/** fitBubbles is bubbleFit for one axis of the chart ('x' or 'y'), drawn from d0 to d1 over len px; a log axis is fitted in decades (logFit). */
export function fitBubbles(series, axis, d0, d1, len, log) {
  const points = bubblePoints(series, axis)
  if (!log) return bubbleFit(points, d0, d1, len)
  return logFit(bubbleFit(points.map(([v, r]) => [Math.log10(v), r]), Math.log10(d0), Math.log10(d1), len, false), d0, d1)
}

/** cutsBubble reports whether a bubble reaches past an end of an axis, drawn from d0 to d1 over len px, that fitBubbles could move: past one at zero it stays cut in any domain. */
export function cutsBubble(series, axis, d0, d1, len, log) {
  if (log) return true // fitBubbles tells
  const S = d1 - d0
  return bubblePoints(series, axis).some(([v, r]) => (d0 !== 0 && v - (r * S) / len < d0) || (d1 !== 0 && v + (r * S) / len > d1))
}

// sizeValue formats a bubble's size as its part reads it: bubble.format,
// or the compact format, then bubble.unit, as a y value takes its unit.
function sizeValue(ctx, v) {
  const b = ctx.bubble
  const t = b.format ? b.format(v) : compact(v)
  return dashText(t) === DASH ? DASH : t + b.unit
}

// ---- Stage 3b: drawers ----------------------------------------------------------

// seriesGroup is one g.hp-series: id {id}-s-{key}, colour slot hp-sN, and
// the full name in data-hp-series, which a select sends back as hp-series.
// Author classes follow hp-sN; the id key leaves them out, so restyling a
// series does not change its id. A dot's own symbol goes on the group too,
// for the tooltip's key; single points' symbols do not (spec §3.3).
function seriesGroup(id, s, content) {
  return `<g id="${xmlAttr(id)}-s-${s.key}" class="hp-series ${slotClass(s)}" data-hp-series="${xmlAttr(s.name)}"${s.symbol ? ` data-hp-symbol="${s.symbol}"` : ''}>${content}</g>`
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
// reference's English words. A box's depend on what the series computes:
// stats give the five numbers, samples add the count, and Tukey's rule the
// outliers.
const PART_LABELS = {
  waterfall: ['Change', 'Total'],
  boxStats: ['Low', 'Q1', 'Median', 'Q3', 'High'],
  boxMinMax: ['Low', 'Q1', 'Median', 'Q3', 'High', 'n'],
  boxTukey: ['Low', 'Q1', 'Median', 'Q3', 'High', 'Outliers', 'n'],
  candle: ['Open', 'High', 'Low', 'Close', 'Change'],
}

// partLabels returns the labels of s's parts, or undefined when its values
// are plain numbers. A bubble series' are the y value, unlabelled, and
// the size under bubble.label (s.parts, set by render).
function partLabels(s) {
  if (s.type === 'dot') return s.parts // undefined for a dot without size
  if (s.type === 'bullet') return bulletLabels(s) // undefined without targets and ranges
  if (s.type === 'dumbbell') return dumbbellLabels(s) // undefined but for the second of two
  if (s.type !== 'box') return PART_LABELS[s.type] // undefined for a line, area or bar
  return PART_LABELS[s.stats ? 'boxStats' : s.minMax ? 'boxMinMax' : 'boxTukey']
}

// fineValue formats a box's or a candle's number. A custom y.format is
// used as is; otherwise, because quartiles fall between samples and prices
// often have cents, it keeps about four significant digits as Go's
// formatValue does (3 − ⌊log10 |v|⌋ decimals, from 0 to 8; whole numbers
// from 1000), where ctx.fmt keeps one decimal, and writes the minus sign
// (U+2212) as Go does. On a log axis a small one keeps its digits too
// (valueNumber).
function fineValue(ctx, v) {
  if (ctx.chart.y?.format) return ctx.fmt(v)
  return (ctx.y.log ? valueNumber : plainNumber)(v) + (ctx.chart.y?.unit ?? '')
}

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
  if (s.type === 'dot') return bubbleParts(ctx, s, i)
  if (s.type === 'box') return boxParts(ctx, s, i)
  if (s.type === 'candle') return candleParts(ctx, s, i)
  if (s.type === 'bullet') return i === undefined ? bulletLabels(s).map(() => null) : bulletParts(s, i, ctx.write)
  if (s.type === 'dumbbell') return dumbbellParts(s, i, ctx.write)
  if (i === undefined || !finite(s.total?.[i])) return [null, null]
  const out = [s.totals?.[i] ? null : signed(ctx, s.ys[i]), waterfallValue(ctx, s.total[i])]
  return out.map((t) => (t === DASH ? null : t)) // a formatter's dash is no value
}

// bubbleParts returns bubble i of s as its parts (partLabels): its y value
// as a dot's reads, then its size (sizeValue). A bubble not drawn has
// every part missing.
function bubbleParts(ctx, s, i) {
  if (i === undefined || !plotted(s, i)) return [null, null]
  return [ctx.fmt(s.ys[i]), sizeValue(ctx, s.size[i])].map((t) => (t === DASH ? null : t)) // a formatter's dash is no value
}

// partsAt returns the parts of s at one x value, from the indexes of its
// points there (at, undefined when it has none): one point's parts, or
// with several each part's values joined by ", " (a bubble series may
// repeat an x). The table's part cells and the entry's value both come
// from here, so the cells join back to the value.
function partsAt(ctx, s, at) {
  const each = (at ?? [undefined]).map((i) => parts(ctx, s, i))
  return each[0].map((_, j) => {
    const vs = each.map((p) => p[j]).filter((v) => v !== null)
    return vs.length ? vs.join(', ') : null
  })
}

// candleParts returns candle i of s as its parts (partLabels): open, high,
// low and close (fineValue), then the change from open to close with its
// sign ("+1.5", "−1"; "0" for a doji, unsigned; missing when it passes
// ±1e300). A candle not drawn has every part missing.
function candleParts(ctx, s, i) {
  if (i === undefined || candleState(s, i) !== 'drawn') return PART_LABELS.candle.map(() => null)
  const out = [s.open[i], s.high[i], s.low[i], s.ys[i]].map((v) => fineValue(ctx, v))
  const change = s.ys[i] - s.open[i]
  let t = finite(change) ? fineValue(ctx, change) : null
  if (t !== null && change > 0 && !/^0(?![.\d])/.test(t) && !t.startsWith('+')) t = '+' + t // a change too small to show stays "0"
  out.push(t)
  return out.map((v) => (v === DASH ? null : v)) // a formatter's dash is no value
}

// boxParts returns box i of s as its parts (partLabels): the five numbers
// (fineValue), then from samples the outliers as their count and up to ten
// values in parentheses ("2 (21, 40)", "0" for none) unless minMax, and
// the count of samples as a plain integer. A box not drawn has every part
// missing.
function boxParts(ctx, s, i) {
  const labels = partLabels(s)
  const b = i === undefined ? undefined : s.box[i]
  if (!b?.ok) return labels.map(() => null)
  const out = [b.low, b.q1, b.med, b.q3, b.high].map((v) => fineValue(ctx, v))
  if (!s.stats) {
    if (!s.minMax) {
      const list = b.out.slice(0, MAX_OUTLIER_VALUES).map((v) => fineValue(ctx, v))
      if (b.out.length > MAX_OUTLIER_VALUES) list.push('…')
      out.push(list.length ? `${b.out.length} (${list.join(', ')})` : '0')
    }
    out.push(String(b.n))
  }
  return out.map((t) => (t === DASH ? null : t)) // a formatter's dash is no value
}

// pointValue is the value of point i of s as tips, native titles and the
// table read it: its parts joined (joinParts, Appendix B), or its y value;
// a cell's is its text or its value (cellValue).
function pointValue(ctx, s, i) {
  if (s.type === 'cells') return cellValue(s, i)
  const labels = partLabels(s)
  if (!labels) return ctx.fmt(s.ys[i])
  const values = parts(ctx, s, i)
  return joinParts(labels.map((l, j) => [l, values[j]]))
}

// pointTitle is a dot's or a cell's native tooltip, "{series} · {x}:
// {value}" (spec §3.7), with its label before the x value; a bubble's
// value has parts, and a cell's x is its heading (pointHeading).
function pointTitle(ctx, s, i) {
  const label = s.labels?.[i]
  return `${s.name} · ${label ? `${label} · ` : ''}${pointHeading(ctx, s, i)}: ${pointValue(ctx, s, i)}`
}

// pointHeading is the x label of point i of s in mode xy: a cell's
// heading (cellHeading), or the x value as a row heading.
const pointHeading = (ctx, s, i) => (s.type === 'cells' ? cellHeading(ctx, s, i) : ctx.x.text(s.xs[i]))

/**
 * candleWidth returns the width of a candle's bodies and whether the chart
 * draws its candles as OHLC bars instead ({ w, ohlc }), as Go's
 * candleWidth does: on categories a single bar's width (0.72 of the band,
 * less 2 px), at most BAR_WIDTH; on time or linear x 0.6 of the smallest
 * gap between drawn candles (overscan included, so the width holds as a
 * window slides), at most BAR_WIDTH, and a single candle min(BAR_WIDTH,
 * 0.6 × the plot width). Bodies under 5 px make every candle an OHLC bar.
 * The x mappers never clamp, so the gap is taken from the mapped x.
 */
function candleWidth(ctx, s) {
  const { x, L, R } = ctx
  let w
  if (x.kind === 'band') {
    w = Math.min(BAR_WIDTH, Math.max(x.bw * 0.72 - 2, 1))
  } else {
    w = Math.min(BAR_WIDTH, CANDLE_SHARE * (R - L))
    const px = s.xs.map((v, i) => i).filter((i) => plotted(s, i)).map((i) => s.px[i]).sort((a, b) => a - b)
    for (let k = 1; k < px.length; k++) w = Math.min(w, CANDLE_SHARE * (px[k] - px[k - 1]))
  }
  return { w, ohlc: w < MIN_CANDLE_BODY }
}

const drawers = {
  // line draws the line and, with points, a dot on each of its points.
  line(ctx, s) {
    const d = linePath(s.px, s.pyHi)
    return (d && `<path class="hp-line" d="${d}" ${LINE_ATTRS}/>`) + (s.points ? drawers.dot(ctx, s) : '')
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

  // bins draws one bar per interval with a value (path.hp-bar.hp-bin, a
  // count of zero with no height), as wide as its interval less a gap, or
  // its equal share of that when several bins stand side by side; stacked
  // ones share it. Each edge is mapped once for both of its intervals, so
  // bars meet exactly. Ids are {id}-b-{seriesKey}-{xKey} of the centre.
  bins(ctx, s) {
    if (!s.edges) return ''
    const n = ctx.stacked ? 1 : ctx.bins.length
    const gi = ctx.stacked ? 0 : ctx.bins.indexOf(s)
    const px = s.edges.map((e) => clampPx(ctx.x.map(e)))
    const wide = ctx.x.map(s.edges[1]) - ctx.x.map(s.edges[0]) // one gap for the whole chart: the intervals are equally wide
    let [gap, inner] = [0, 0]
    if (wide >= MIN_GAP_BIN) {
      gap = n > 1 ? Math.max(BIN_GAP, Math.min(wide * BIN_GROUP_GAP, MAX_BIN_GROUP_GAP)) : BIN_GAP
      if (n > 1 && (wide - gap) / n >= MIN_GAP_BIN) inner = BIN_GAP
    }
    return s.ys.map((_, i) => {
      if (!plotted(s, i)) return ''
      const left = px[i] + gap / 2
      const each = (Math.max(px[i + 1] - gap / 2, left) - left + inner) / n
      const x0 = left + each * gi
      let base = s.pyLo[i]
      const end = s.pyHi[i]
      if (ctx.stacked && s.lo[i] !== 0) base = end <= base ? Math.max(base - STACK_GAP, end) : Math.min(base + STACK_GAP, end)
      return `<path id="${xmlAttr(ctx.id)}-b-${s.key}-${s.idKeys[i]}" class="hp-bar hp-bin" ` +
        `d="M${num(x0)},${num(base)}V${num(end)}H${num(x0 + each - inner)}V${num(base)}Z" fill="currentColor">` +
        `<title>${xmlText(`${s.name} · ${ctx.binHeads.get(s.xs[i])}: ${pointValue(ctx, s, i)}`)}</title></path>`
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

  // box draws, per drawn category at grouped-bar width (as the bar drawer
  // groups, whatever stack says), the box with its whiskers and caps as
  // one path, {id}-b-{seriesKey}-{catKey}.hp-box, always the same
  // M V H V Z M V M H M V M H commands (a flat box keeps them, at zero
  // length), so CSS can interpolate d; the median,
  // {id}-m-{seriesKey}-{catKey}.hp-median; and a circle.hp-outlier per
  // outlier, ascending, the first fifty with a native title. The box is
  // inset by half its stroke, so its outer width is a grouped bar's.
  box(ctx, s) {
    const { x } = ctx
    const i0 = xmlAttr(ctx.id)
    const group = x.bw * 0.72
    const barW = group / ctx.boxes.length
    const thick = Math.max(barW - 2, 1)
    const dx = Math.min(BOX_STROKE / 2, thick / 2)
    const cap = thick / 4
    const y = (v) => ctx.y.map(v)
    return s.xs.map((c, i) => {
      const b = s.box[i]
      if (!b.ok || !plotted(s, i)) return ''
      const ci = x.index.get(c)
      const x0 = x.centre(ci) - group / 2 + ctx.boxes.indexOf(s) * barW + 1
      const [x1, cx] = [x0 + thick, x0 + thick / 2]
      const [yLow, yQ1, yMed, yQ3, yHigh] = [b.low, b.q1, b.med, b.q3, b.high].map(y)
      const key = `${s.key}-${x.catKeys[ci]}`
      const d = `M${num(x0 + dx)},${num(yQ3)}V${num(yQ1)}H${num(x1 - dx)}V${num(yQ3)}Z` +
        `M${num(cx)},${num(yQ1)}V${num(yLow)}M${num(cx - cap)},${num(yLow)}H${num(cx + cap)}` +
        `M${num(cx)},${num(yQ3)}V${num(yHigh)}M${num(cx - cap)},${num(yHigh)}H${num(cx + cap)}`
      const outliers = b.out.map((v, k) => {
        const circle = `<circle class="hp-outlier" cx="${num(cx)}" cy="${num(y(v))}" r="${OUTLIER_R}" fill="none" stroke="currentColor" stroke-width="${BOX_STROKE}"`
        return k < MAX_OUTLIER_TITLES ? `${circle}><title>${xmlText(`${s.name} · ${c}: outlier ${fineValue(ctx, v)}`)}</title></circle>` : `${circle}/>`
      })
      return `<path id="${i0}-b-${key}" class="hp-box" d="${d}" fill="currentColor" fill-opacity="0.12" stroke="currentColor" stroke-width="${BOX_STROKE}">` +
        `<title>${xmlText(`${s.name} · ${c}: ${pointValue(ctx, s, i)}`)}</title></path>` +
        `<path id="${i0}-m-${key}" class="hp-median" d="M${num(x0 + dx)},${num(yMed)}H${num(x1 - dx)}" fill="none" stroke="currentColor" stroke-width="2"/>` +
        outliers.join('')
    }).join('')
  },

  // bullet draws a bar per category and its target (bullet.mjs), whose
  // ranges render() draws under the marks. A bar runs from pyLo to pyHi
  // whichever way the chart does.
  bullet(ctx, s) {
    const { x } = ctx
    const at = s.xs.map((c) => x.index.get(c))
    const title = (_, i) => `${s.name} · ${s.xs[i]}: ${pointValue(ctx, s, i)}`
    return bulletMarks(ctx.bullet, s, { from: s.pyLo.map(clampPx), to: s.pyHi.map(clampPx), at, catKeys: at.map((ci) => x.catKeys[ci]), title })
  },

  // dumbbell draws the dots of one series (dumbbell.mjs); the lines between
  // them lie under every series.
  dumbbell: (ctx, s) => ctx.dumbbells.dots(s),

  // diverging draws the segments of one level (diverging.mjs).
  diverging: (ctx, s) => divergingBars(ctx.levels, s),

  // candle draws one path per drawn candle, {id}-b-{seriesKey}-{xKey}
  // (the category's key on categories, else the id key of the x value's
  // row key, candleRowKeys), with a native title. A candlestick is the
  // upper wick, the closed body, then the lower wick, so the wick never
  // crosses a hollow body: always M V M H V H Z M V (a doji keeps them,
  // with a body of zero height), so CSS can interpolate d. It is hollow
  // (hp-up, fill none) when it closes at or above its open, filled
  // (hp-down) when below. When the bodies would be under 5 px every candle
  // is an OHLC bar, hp-candle hp-ohlc hp-up|hp-down: the wick, a 3 px tick
  // left at the open and one right at the close (M V M H M H), stroked.
  candle(ctx, s) {
    const { x } = ctx
    const i0 = xmlAttr(ctx.id)
    const { w, ohlc } = candleWidth(ctx, s)
    return s.xs.map((xv, i) => {
      if (!plotted(s, i)) return ''
      const xk = x.kind === 'band' ? x.catKeys[x.index.get(xv)] : s.idKeys[i]
      const cx = s.px[i]
      const [yHigh, yLow, yOpen, yClose] = [s.pyHi[i], s.pyLo[i], ctx.y.map(s.open[i]), ctx.y.map(s.ys[i])]
      const dir = s.ys[i] < s.open[i] ? 'hp-down' : 'hp-up'
      let cls, d, paint
      if (ohlc) {
        cls = `hp-candle hp-ohlc ${dir}`
        d = `M${num(cx)},${num(yHigh)}V${num(yLow)}M${num(cx - OHLC_TICK)},${num(yOpen)}H${num(cx)}M${num(cx)},${num(yClose)}H${num(cx + OHLC_TICK)}`
        paint = `fill="none" stroke="currentColor" stroke-width="${OHLC_STROKE}"`
      } else {
        const [top, bot] = [Math.min(yOpen, yClose), Math.max(yOpen, yClose)]
        const [x0, x1] = [cx - w / 2, cx + w / 2]
        cls = `hp-candle ${dir}`
        d = `M${num(cx)},${num(yHigh)}V${num(top)}M${num(x0)},${num(top)}H${num(x1)}V${num(bot)}H${num(x0)}ZM${num(cx)},${num(bot)}V${num(yLow)}`
        paint = `fill="${dir === 'hp-up' ? 'none' : 'currentColor'}" stroke="currentColor" stroke-width="1"`
      }
      return `<path id="${i0}-b-${s.key}-${xk}" class="${cls}" d="${d}" ${paint}>` +
        `<title>${xmlText(`${s.name} · ${x.text(xv)}: ${pointValue(ctx, s, i)}`)}</title></path>`
    }).join('')
  },

  // dot draws a circle per plotted point, in data order, with a native
  // title. A bubble (a series with size) is circle.hp-dot.hp-bubble, its
  // radius from bubbleRadii, translucent so overlaps show, and outlined
  // thinner than a dot. A point drawn as a symbol is a path.hp-dot with
  // data-hp-symbol. A point's classes (classes) follow hp-dot, and its key
  // (keys), which a select sends back, is data-hp-key.
  dot(ctx, s) {
    return s.xs.map((xv, i) => {
      if (!plotted(s, i)) return ''
      const more = s.classes?.[i] ?? ''
      const key = s.keys?.[i] ? xmlAttr(s.keys[i]) : ''
      const title = xmlText(pointTitle(ctx, s, i))
      if (!s.size) return dotSvg({ more, symbol: s.symbols?.[i], cx: s.px[i], cy: s.pyHi[i], r: DOT_R, key, title })
      return `<circle class="hp-dot hp-bubble${more && ` ${more}`}" cx="${num(s.px[i])}" cy="${num(s.pyHi[i])}" r="${num(s.r[i])}" fill="currentColor" fill-opacity="${BUBBLE_OPACITY}" stroke="#fff" stroke-width="1"${key && ` data-hp-key="${key}"`}><title>${title}</title></circle>`
    }).join('')
  },

  // cells draws each drawn cell, in row-major order (bottom row first), as
  // a rectangle path.hp-cell.hp-q{N}, M{left},{bottom}H{right}V{top}H{left}Z
  // (spec §3.3), {id}-c-{seriesKey}-{cellKey}, filled in currentColor at
  // its class's fallback opacity, with a native title. Positions are
  // clamped at ±1e6 px; a cell outside the x domain is drawn and clipped.
  cells(ctx, s) {
    const { x, y } = ctx
    const g = s.cells
    const i0 = xmlAttr(ctx.id)
    return g.q.map((q, i) => {
      if (!q) return ''
      const [c, r] = [i % g.cols, Math.floor(i / g.cols)]
      const [l, rt] = [c, c + 1].map((k) => clampPx(x.map(gridLine(g.x0, g.size, k))))
      const [bot, top] = [r, r + 1].map((k) => clampPx(y.map(gridLine(g.y0, g.size, k))))
      return `<path id="${i0}-c-${s.key}-${g.key[i]}" class="hp-cell hp-q${q}" d="M${num(l)},${num(bot)}H${num(rt)}V${num(top)}H${num(l)}Z" ` +
        `fill="currentColor" fill-opacity="${RAMP_OPACITY[q]}"><title>${xmlText(pointTitle(ctx, s, i))}</title></path>`
    }).join('')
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

// ---- Stage 3c: the annotation layer -----------------------------------------------

const MAX_PX = 1e6 // annotations outside the plot are clamped here; the clip cuts them
const LABEL_GAP = 4 // between a label and its rule, or a span's left edge
const MAX_DESCRIBED = 5 // annotations of each kind the description names
const SPAN_PAINT = 'fill="currentColor" fill-opacity="0.06"'

const clampPx = (v) => Math.min(Math.max(v, -MAX_PX), MAX_PX)
const annotClass = (base, a) => (a.css ? `${base} ${a.css}` : base)

/**
 * annotations draws the rules and ranges of ctx.annots in mark order, as
 * Go's annotLayout does (plot/annot.go), and returns { svg (g.hp-annot's
 * content), overlay (g.hp-overlay's: the shapes with over), labels (for
 * g.hp-labels), inside (the drawn annotations inside the domain, which
 * the description names), shapes (every drawn shape) }. Ids are
 * {id}-a-{annKey}, the drawn annotations' key texts as one key set (spec
 * §4.1), so two with the same text are de-duplicated as any key set is;
 * author classes follow the hp-* classes and stay out of the key.
 *
 * A rulex is a line on the half pixel round(x) + 0.5, as Go's crisp puts
 * it (x a category's band centre on categories), and one on the plot's
 * right edge on the half pixel inside it. A spanx is a path from x(from),
 * max(x(to) − x(from), 1) px wide (on categories, from's band start to
 * to's band end), not drawn when it ends before it starts or a category
 * is not on the axis. A spany is a path across the plot from y(to) to
 * y(from), at least 1 px tall. Positions are clamped only at ±1e6 px, so
 * an annotation outside a fixed domain is drawn and the clip cuts it; it
 * has no label and is not described.
 */
export function annotations(ctx) {
  const { x, y, L, R, T, B } = ctx
  const i0 = xmlAttr(ctx.id)
  // Shapes first, in mark order, so that they paint under the rules and
  // ranges and keep their positions (a morph matches these id-less
  // paths by position) while rules and ranges come and go: one path per
  // shape that draws a figure, hp-xa, stroked in the axis ink or filled
  // with a faint wash (hp-shape-fill), with no id, title or tabindex.
  // Shapes with over go to g.hp-overlay instead (overlay), in mark order
  // among themselves.
  const shapes = []
  for (const a of ctx.annots) {
    if (a.type !== 'shape') continue
    const d = shapePath(a.figs, ctx)
    if (!d) continue
    shapes.push({
      a,
      svg: a.fill
        ? `<path class="${annotClass('hp-shape hp-shape-fill hp-xa', a)}" d="${d}" fill="currentColor" fill-opacity="0.04"/>`
        : `<path class="${annotClass('hp-shape hp-xa', a)}" d="${d}" fill="none" stroke="currentColor" stroke-opacity="0.3"/>`,
    })
  }
  const drawn = []
  for (const a of ctx.annots) {
    if (a.keyText === null) continue // a missing end, or a shape: no key
    if (a.type === 'rulex') {
      let px
      let inDomain = true
      if (x.kind === 'band') {
        if (!x.index.has(a.x)) continue
        px = x.centre(x.index.get(a.x))
      } else {
        px = clampPx(x.map(a.x))
        inDomain = x.inDomain(a.x)
      }
      let hx = Math.round(px) + 0.5
      if (hx > R && px <= R) hx -= 1 // on the plot's right edge: the half pixel inside it
      drawn.push({ a, inDomain, x0: hx, el: (id) => `<line id="${id}" class="${annotClass('hp-rule hp-rule-x hp-xa', a)}" x1="${num(hx)}" x2="${num(hx)}" y1="${num(T)}" y2="${num(B)}" stroke="currentColor" stroke-opacity="0.5"/>` })
    } else if (a.type === 'spanx') {
      let px0, px1
      let inDomain = true
      if (x.kind === 'band') {
        const [c0, c1] = [x.index.get(a.from), x.index.get(a.to)]
        if (c0 === undefined || c1 === undefined || c1 < c0) continue
        ;[px0, px1] = [x.from + x.bw * c0, x.from + x.bw * (c1 + 1)]
      } else {
        if (a.to < a.from) continue // reversed: not drawn, not an error
        ;[px0, px1] = [clampPx(x.map(a.from)), clampPx(x.map(a.to))]
        inDomain = !(a.to < x.d0 || a.from > x.d1)
      }
      const [x0, x1] = [px0, px0 + Math.max(px1 - px0, 1)]
      drawn.push({ a, inDomain, x0, x1, el: (id) => `<path id="${id}" class="${annotClass('hp-span hp-xa', a)}" d="M${num(x0)},${num(T)}H${num(x1)}V${num(B)}H${num(x0)}Z" ${SPAN_PAINT}/>` })
    } else {
      if (a.to < a.from) continue
      const [lo, hi] = [Math.min(y.y0, y.y1), Math.max(y.y0, y.y1)]
      const inDomain = !(a.to < lo || a.from > hi)
      const bot = clampPx(y.map(a.from))
      const top = Math.min(clampPx(y.map(a.to)), bot - 1) // at least 1 px high
      drawn.push({ a, inDomain, top, el: (id) => `<path id="${id}" class="${annotClass('hp-span', a)}" d="M${num(L)},${num(top)}H${num(R)}V${num(bot)}H${num(L)}Z" ${SPAN_PAINT}/>` })
    }
  }
  const ids = keys(drawn.map((d) => d.a.keyText))
  const svg = shapes.filter((s) => !s.a.over).map((s) => s.svg).join('') + drawn.map((d, j) => d.el(`${i0}-a-${ids[j]}`)).join('')
  const overlay = shapes.filter((s) => s.a.over).map((s) => s.svg).join('')

  // Labels, for the annotations inside the domain, in mark order (Go's
  // placeAnnotLabels): those of rules and x spans in one row at the top of
  // the plot; a rule's right of it, or flipped left when that leaves the
  // plot or overlaps a label already placed; a span's inside its range,
  // from its left edge, never flipped. One that does not fit is dropped. A
  // spany's sits above the right end of its top edge (kept inside the
  // plot), as a RuleY's does, or below it with no room above.
  const labels = []
  const placed = []
  const fits = (x0, x1) => x0 >= L && x1 <= R && placed.every(([p0, p1]) => x1 <= p0 || p1 <= x0)
  drawn.forEach((d, j) => {
    const { a } = d
    if (!a.label || !d.inDomain) return
    const text = (lx, ly, anchor, cls) => labels.push(`<text id="${i0}-a-${ids[j]}-l" class="${cls}" x="${num(lx)}" y="${num(ly)}" text-anchor="${anchor}" fill="currentColor" fill-opacity="0.7">${xmlText(a.label)}</text>`)
    if (a.type === 'spany') {
      const top = Math.max(d.top, T)
      text(R, top - 5 >= 12 ? top - 5 : top + 15, 'end', 'hp-label hp-rule-label')
      return
    }
    const w = textWidth(a.label)
    const tries = [[d.x0 + LABEL_GAP, 'start', d.x0 + LABEL_GAP, d.x0 + LABEL_GAP + w]]
    if (a.type === 'rulex') tries.push([d.x0 - LABEL_GAP, 'end', d.x0 - LABEL_GAP - w, d.x0 - LABEL_GAP])
    const at = tries.find(([, , x0, x1]) => fits(x0, x1))
    if (!at || (a.type === 'spanx' && at[3] > d.x1)) return // a span's label fits inside its range, or is dropped
    placed.push([at[2], at[3]])
    text(at[0], T + 12, at[1], 'hp-label hp-rule-label hp-xa')
  })
  return { svg, overlay, labels: labels.join(''), inside: drawn.filter((d) => d.inDomain).map((d) => d.a), shapes: shapes.map((s) => s.a) }
}

// describeAnnotations is what the description adds for the annotations
// inside the domain, as Go's describeAnnots writes it: one sentence per
// kind, naming the first five, then how many more there are:
// " Marked: Deploy at Mar 3, 14:10:00; at Mar 3, 14:40:00; 2 more marks.
// Shaded: Maintenance from 30 to 45. Shaded on the y axis: Target from 40
// to 60." x values are written as row headings (x.text), y values as the
// chart's values (fmt).
function describeAnnotations(ctx) {
  const { x } = ctx
  const say = (a) => (a.label ? `${a.label} ` : '') + (a.type === 'rulex' ? `at ${x.text(a.x)}`
    : a.type === 'spanx' ? `from ${x.text(a.from)} to ${x.text(a.to)}` : `from ${valueAt(ctx, a.from)} to ${valueAt(ctx, a.to)}`)
  let out = ''
  // First the labels of the drawn shapes, in mark order, each a sentence
  // of its own ("Drawn over an NHL rink."), with a full stop added when
  // it ends without one.
  for (const a of ctx.annot.shapes) {
    const s = a.label.trim()
    if (s) out += ` ${s}${/[.!?]$/.test(s) ? '' : '.'}`
  }
  for (const [type, lead, noun] of [['rulex', 'Marked', 'mark'], ['spanx', 'Shaded', 'range'], ['spany', `Shaded on the ${ctx.turned ? 'value' : 'y'} axis`, 'range']]) {
    const items = ctx.annot.inside.filter((a) => a.type === type).map(say)
    if (!items.length) continue
    const more = items.length - MAX_DESCRIBED
    const shown = items.slice(0, MAX_DESCRIBED)
    if (more > 0) shown.push(`${more} more ${noun}${more === 1 ? '' : 's'}`)
    out += ` ${lead}: ${shown.join('; ')}.`
  }
  return out
}

// valueAt names a place on the value axis, that of a rule or an end of a
// range: beside diverging bars, how far it is from their centre line.
const valueAt = (ctx, v) => (ctx.levels ? fromCentre(v, ctx.turned, ctx.fmt) : ctx.fmt(v))

// hasData reports whether the chart shows anything: a plotted point, or a
// bullet's targets or ranges.
const hasData = (ctx) => ctx.series.some((s) => s.at.size || bulletShown(s))

// labelsSvg is the content of g.hp-labels, which the slide does not move
// (spec §6.8.3): an end dot on each area's and line's (but one with points)
// newest visible point, end labels, dot labels, the annotations' labels (hp-xa: those the slide
// does move), and "No data" on a chart with nothing plotted.
function labelsSvg(ctx) {
  const out = []
  for (const s of ctx.series) {
    if ((s.type !== 'line' && s.type !== 'area') || s.points) continue
    const j = s.xs.findLastIndex((xv, j) => plotted(s, j) && ctx.x.inDomain(xv))
    if (j >= 0) out.push(`<circle class="hp-end ${slotClass(s)}" cx="${num(s.px[j])}" cy="${num(s.pyHi[j])}" r="${DOT_R}" fill="currentColor" stroke="#fff" stroke-width="2"/>`)
  }
  out.push(endLabelsSvg(ctx.ends))
  for (const l of placeDotLabels(ctx)) {
    out.push(`<text class="hp-label hp-dot-label${l.cls}" x="${num(l.x)}" y="${num(l.y)}" dy="0.32em" text-anchor="${l.anchor}" fill="currentColor" fill-opacity="0.7">${xmlText(l.text)}</text>`)
  }
  out.push(ctx.annot.labels)
  if (!hasData(ctx)) {
    out.push(`<text class="hp-label hp-empty" x="${num((ctx.L + ctx.R) / 2)}" y="${num((ctx.T + ctx.B) / 2)}" dy="0.32em" text-anchor="middle" fill="currentColor" fill-opacity="0.7">No data</text>`)
  }
  return out.join('')
}

// placeDotLabels puts each dot label beside its point: right, else left,
// above or below, skipping one that would leave the plot or cover a dot
// or a label already placed, an end label included. A bubble's own radius takes the dot's in
// both the obstacle and the label's offsets, and so does a symbol's reach.
// A label takes its point's classes, so a page can hide both with one rule.
function placeDotLabels(ctx) {
  const { L, R, T, B } = ctx
  const dots = ctx.series.filter((s) => s.type === 'dot')
  if (!dots.some((s) => s.labels)) return []
  const radius = (s, i) => (s.size ? s.r[i] : symbolReach(s.symbols?.[i], DOT_R))
  const boxes = []
  for (const s of [...dots, ...ctx.series.filter((l) => l.points)]) {
    s.px.forEach((px, i) => {
      const r = radius(s, i) + 0.5
      if (plotted(s, i)) boxes.push([px - r, s.pyHi[i] - r, px + r, s.pyHi[i] + r])
    })
  }
  boxes.push(...ctx.ends.map(endLabelBox))
  const hits = (b) => boxes.some((o) => b[0] < o[2] && o[0] < b[2] && b[1] < o[3] && o[1] < b[3])
  const out = []
  for (const s of dots) {
    for (let i = 0; i < s.xs.length; i++) {
      const text = s.labels?.[i]
      if (!text || !plotted(s, i) || !ctx.x.inDomain(s.xs[i])) continue
      const [px, py] = [s.px[i], s.pyHi[i]]
      const w = textWidth(text)
      const gap = radius(s, i) + 4
      const vgap = radius(s, i) + 10
      const tries = [
        [px + gap, py, 'start', px + gap, px + gap + w],
        [px - gap, py, 'end', px - gap - w, px - gap],
        [px, py - vgap, 'middle', px - w / 2, px + w / 2],
        [px, py + vgap, 'middle', px - w / 2, px + w / 2],
      ]
      for (const [lx, ly, anchor, x0, x1] of tries) {
        const b = [x0, ly - 6, x1, ly + 6]
        if (b[0] < L || b[2] > R || b[1] < T - 6 || b[3] > B + 6 || hits(b)) continue
        boxes.push(b)
        out.push({ text, x: lx, y: ly, anchor, cls: s.classes?.[i] ? ` ${s.classes[i]}` : '' })
        break
      }
    }
  }
  return out
}

// legendSvg writes one key and label per series, in series order. A
// candle's entry is its encoding, as Go's is, not its name (the title and
// tooltips carry that): a hollow "Up" key and a filled "Down" key in the
// series' colour, classed hp-up and hp-down as its candles are. A cells
// series' entry is its ramp keys, one rect.hp-key.hp-q{N} per step with
// its range and fallback fill-opacity (cellLegend), without the slot. A
// key carries its series' author classes last. A waterfall, the only
// series of its chart, has no legend, so no Total key to leave them off.
// A dot series with a symbol of its own has it as its key, and beside one
// the other dots' keys are circles: a square would read as a symbol.
function legendSvg(series) {
  let x = 0
  const items = []
  const shaped = series.some((s) => s.symbol)
  const add = (cls, label, hollow, opacity, shape) => {
    // A hollow key is inset by half its stroke, so its outer size is the swatch's.
    const key = shape === 'circle' ? `<circle class="hp-key ${cls}" cx="${num(x + 5)}" cy="9" r="${DOT_R}" fill="currentColor"/>`
      : shape ? `<path class="hp-key ${cls}" d="${symbolKeyPath(shape, x + 5, 9, DOT_R)}" fill="currentColor" data-hp-symbol="${shape}"/>`
      : hollow
      ? `<rect class="hp-key ${cls}" x="${num(x + UP_STROKE / 2)}" y="${num(4 + UP_STROKE / 2)}" width="${num(10 - UP_STROKE)}" height="${num(10 - UP_STROKE)}" rx="1.5" fill="none" stroke="currentColor" stroke-width="${num(UP_STROKE)}"/>`
      : `<rect class="hp-key ${cls}" x="${num(x)}" y="4" width="10" height="10" rx="2" fill="currentColor"${opacity ? ` fill-opacity="${opacity}"` : ''}/>`
    items.push(`<g class="hp-legend-item">${key}` +
      `<text class="hp-legend-label" x="${num(x + 16)}" y="9" dy="0.32em" fill="currentColor" fill-opacity="0.7">${xmlText(label)}</text></g>`)
    x += 16 + textWidth(label) + 14
  }
  for (const s of series) {
    if (s.type === 'candle') {
      add(slotClass(s, 'hp-up'), 'Up', true)
      add(slotClass(s, 'hp-down'), 'Down', false)
    } else if (s.type === 'cells') {
      for (const [cls, label, opacity] of cellLegend(s)) add(cls, label, false, opacity)
    } else {
      add(slotClass(s), s.name, false, '', shaped && s.type === 'dot' ? s.symbol ?? 'circle' : null)
    }
  }
  return `<g class="hp-legend" aria-hidden="true">${items.join('')}</g>`
}

// ---- Stage 4: the mode chooser and the tips writers -----------------------------

/**
 * chooseMode returns the hover mode of spec §3.5: "band" if any series is
 * a bar, a waterfall, a box, a bullet, a dumbbell, a diverging bar or a candle on categories; otherwise "x" if any
 * is a line, an area, bins or a candle (on times or floats), or there are none;
 * otherwise (only dots and cells) "xy". Rules are not series and do not
 * count.
 */
export function chooseMode(series) {
  if (series.some((s) => BAND_KINDS.has(s.type) || (s.type === 'candle' && s.xKind === 'band'))) return 'band'
  if (!series.length || series.some((s) => ['line', 'area', 'candle', 'bins'].includes(s.type))) return 'x'
  return 'xy'
}

// xColumns returns the distinct x values that some series has a plotted
// point at, in axis order. A point outside the domain (the overscan point
// of a sliding window) is drawn but has no column and no row (spec §3.5,
// §4.4). An interval of a bins has a column even where every value is
// missing, so that the pointer over it does not read its neighbour's.
function xColumns(ctx) {
  const seen = new Set([...ctx.binHeads.keys()].filter(ctx.x.inDomain))
  for (const s of ctx.series) {
    for (const xv of s.at.keys()) if (ctx.x.inDomain(xv)) seen.add(xv)
  }
  return [...seen].sort(ctx.x.order)
}

// binHeads maps the centre of each interval of the chart's bins to its
// heading, its range ("10–20 ms", "Mar 3, 14:05–14:10"); empty without bins.
function binHeads(ctx) {
  const e = ctx.series.find((s) => s.edges)
  const { x, chart } = ctx
  return new Map((e?.xs ?? []).map((xv, i) => [xv, x.kind === 'time'
    ? timeRange(e.edges[i], e.edges[i + 1], e.edges, heading, chart.heading)
    : numberRange(e.edges[i], e.edges[i + 1], chart.x?.unit ?? '', chart.x?.format)]))
}

// columnHeading heads the row of an x value: an interval's range at its
// centre, whatever other mark has a point there, or the x value.
const columnHeading = (ctx, xv) => ctx.binHeads.get(xv) ?? ctx.x.text(xv)

// binPoint is the plotted interval of the bins s that holds xv, as the one
// index a row lists, or undefined: a row at another mark's x value reads
// the interval it falls in.
function binPoint(s, xv) {
  const i = s.edges ? binAt(s.edges, xv) : -1
  return i >= 0 && plotted(s, i) ? [i] : undefined
}

// pointKey is the one key (keys) of the points at of s, each point's own,
// empty ones left out: '' when they have none, or differ.
function pointKey(s, at) {
  const own = new Set(at.map((i) => s.keys?.[i]).filter(Boolean))
  return own.size === 1 ? [...own][0] : ''
}

// entries is one [slot, name, value] per series at x value xv, "–" where
// a series has none. Several points of a series at one x list every
// value, joined by ", "; a dot's labels there follow the series name. A
// value with parts (a waterfall step, a bubble) is its parts joined, each
// part listing every point's (partsAt), so the table's cells join back.
// The points' key, when they share one (pointKey), is a fourth element.
function entries(ctx, xv) {
  return ctx.series.map((s) => {
    const at = s.at.get(xv) ?? binPoint(s, xv)
    if (!at) return [s.slot, s.name, DASH]
    const labels = at.map((i) => s.labels?.[i]).filter(Boolean)
    const pl = partLabels(s)
    const value = pl ? joinParts(partsAt(ctx, s, at).map((v, j) => [pl[j], v])) : at.map((i) => pointValue(ctx, s, i)).join(', ')
    const key = pointKey(s, at)
    return [s.slot, labels.length ? `${s.name} · ${labels.join(', ')}` : s.name, value, ...(key ? [key] : [])]
  })
}

const tipsWriters = {
  // x: the pointer snaps to the nearest x column; every row lists every series.
  x(ctx) {
    const { x } = ctx
    const xs = ctx.columns.map((xv) => round2(x.map(xv)))
    const rows = ctx.columns.map((xv) => ({ t: columnHeading(ctx, xv), k: x.key(xv), v: entries(ctx, xv) }))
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
  // heads the row, ahead of the x value. A cell is a point at its centre,
  // headed by its heading, keyed by its centre's x, with slot 0: the
  // ramp, not the slot, colours it (spec §3.5). p is the point's key.
  xy(ctx) {
    const pts = []
    const rows = []
    for (const { s, points } of pointList(ctx)) {
      for (const i of points) {
        const label = s.labels?.[i]
        const xText = pointHeading(ctx, s, i)
        pts.push([round2(s.px[i]), round2(s.pyHi[i])])
        rows.push({ t: label ? `${label} · ${xText}` : xText, k: ctx.x.key(s.xs[i]), ...(s.keys?.[i] ? { p: s.keys[i] } : {}), v: [[s.type === 'cells' ? 0 : s.slot, s.name, pointValue(ctx, s, i)]] })
      }
    }
    return { mode: 'xy', pts, rows }
  },
}

// pointList returns each series with the indexes of its points in mode xy.
function pointList(ctx) {
  return ctx.series.map((s) => ({ s, points: s.xs.map((xv, i) => i).filter((i) => plotted(s, i) && ctx.x.inDomain(s.xs[i])) }))
}

// describe is the chart's description: its data (describeData), then the
// annotations inside the domain (describeAnnotations). An empty chart is
// "Empty chart." alone, as in Go.
function describe(ctx, rows, unit) {
  if (!ctx.series.length) return 'Empty chart.'
  return describeData(ctx, rows, unit) + describeRules(ctx) + describeAnnotations(ctx)
}

// describeRules names the rules of a horizontal chart, whose labels are not
// all drawn (horizontal.mjs), as Go names every chart's.
const describeRules = (ctx) => (ctx.turned ? ctx.annot.visible : [])
  .map((r) => ` Reference line ${r.label ? `${r.label} ` : ''}at ${valueAt(ctx, r.y)}.`).join('')

// role names what an axis of a horizontal chart shows, which a reader would
// not call x or y, and its label: "Values (Revenue)".
const role = (name, axis) => (axis?.label ? `${name} (${axis.label})` : name)

// describeRows names the categories of a horizontal chart.
function describeRows({ chart, x: { cats } }) {
  return `${role('Categories', chart.x)}: ${cats.length}, ${cats.length === 1 ? cats[0] : `from ${cats[0]} to ${cats.at(-1)}`}.`
}

// describeTurned describes a horizontal chart of bars and dots.
function describeTurned(ctx, unit) {
  const { series, x } = ctx
  const has = (type) => series.some((s) => s.type === type)
  const kind = series.every((s) => s.size) ? 'bubble'
    : [has('bar') && (ctx.stacked ? 'stacked bar' : 'bar'), has('dot') && 'dot'].filter(Boolean).join(' and ')
  const names = series.map((s) => s.name).join(', ')
  const out = `Horizontal ${kind} chart ${series.length === 1 ? 'of' : `with ${series.length} series:`} ${names}.`
  const cats = x.cats.length && ` ${describeRows(ctx)}`
  if (!series.some((s) => s.at.size)) return `${out} No data.${cats || ''}${describeDropped(series, () => true)}`
  return `${out}${cats} ${describeY(ctx, unit)}${describeBubbles(ctx)}`
}

// describeY is the description's sentence on the y axis, then the values a
// log axis left out (describeDropped).
function describeY(ctx, unit) {
  const { y } = ctx
  return `${ctx.turned ? role('Values', ctx.chart.y) : 'Y axis'} ${number(y.y0)} to ${number(y.y1)}${unit}${y.log ? ', log scale' : ''}.` +
    describeDropped(ctx.series, (s, i) => ctx.x.inDomain(s.xs[i]))
}

// describeData is the description of a chart with data marks, without its
// annotations.
function describeData(ctx, rows, unit) {
  const { series, mode, x } = ctx
  if (series[0].type === 'waterfall') return describeWaterfall(ctx, series[0], unit) // drawn alone
  if (series[0].type === 'box') return describeBoxes(ctx, unit) // drawn only with boxes
  if (series[0].type === 'bullet') { // drawn alone
    const cats = x.cats.length ? ` ${ctx.turned ? describeRows(ctx) : x.describe(rows)}` : ''
    return `${ctx.turned ? 'Horizontal bullet' : 'Bullet'} chart${describeBullet(series[0], ctx.write)}${cats}${hasData(ctx) ? ` ${describeY(ctx, unit)}` : ''}`
  }
  const none = ` No data.${describeDropped(series, () => true)}`
  if (ctx.dumbbells) return `${ctx.turned ? 'Horizontal dumbbell' : 'Dumbbell'} chart${describeDumbbells(series, x.cats, ctx.chart.x?.label, describeY(ctx, unit), none)}`
  if (ctx.levels) {
    const { chart, turned: on, y, fmt } = ctx
    return `${on ? 'Horizontal diverging' : 'Diverging'} bar chart${describeDivergings(series, x.cats, { label: chart.x?.label, values: role('Values', chart.y), y, turned: on, fmt })}`
  }
  if (ctx.turned) return describeTurned(ctx, unit)
  if (isSlope(series, x.cats)) return `Slope chart${describeSlope(series, x, describeY(ctx, unit), none)}`
  const list = series.map((s) => s.name).join(', ')
  const candle = series.find((s) => s.type === 'candle') // drawn only with lines, which may come first
  if (candle) return `Candlestick chart of ${list}. ${x.describe(rows)} ${describeY(ctx, unit)}${describeCandles(ctx, candle)}`
  const types = new Set(series.map((s) => s.type))
  // Cells share a chart only with dots.
  const kind = types.has('cells') ? (types.size > 1 ? 'Heatmap and scatter plot' : 'Heatmap')
    : types.size > 1 ? 'Chart' : { bins: 'Histogram', line: 'Line chart', area: 'Area chart', bar: 'Bar chart', dot: 'Scatter plot' }[series[0].type]
  // A chart of only bubbles is a bubble chart; one where bubbles join other
  // marks keeps its opening, and both say what the sizes are.
  const opening = !series.every((s) => s.size) ? `${kind} of ${list}.`
    : series.length === 1 ? `Bubble chart of ${list}.` : `Bubble chart with ${series.length} series: ${list}.`
  const bins = describeBins(ctx)
  if (bins) {
    const lead = series.length > 1 ? opening : `${opening.slice(0, -1)}:` // a histogram alone: its intervals follow at once
    return `${lead} ${bins} ${describeY(ctx, unit)}${describeBubbles(ctx)}`
  }
  const axis = x.describe(mode === 'xy' ? null : rows)
  const cells = series.filter((s) => s.type === 'cells').map((s) => describeCells(ctx, s)).join('')
  return `${opening} ${axis} ${describeY(ctx, unit)}${describeBubbles(ctx)}${cells}`
}

// describeBins says how many intervals of the chart's bins lie in the x
// domain, and from where to where, as Go's describeBins does, then the x
// axis when they do not span the whole of it. '' without bins, or data.
function describeBins(ctx) {
  const { x, chart } = ctx
  const s = ctx.bins.find((b) => b.edges)
  if (!s || !ctx.series.some((m) => m.at.size)) return ''
  const inside = s.xs.flatMap((xv, i) => (x.inDomain(xv) ? [i] : []))
  if (!inside.length) return ''
  const [a, b] = [s.edges[inside[0]], s.edges[inside.at(-1) + 1]]
  const time = x.kind === 'time'
  // Edges between seconds keep their fraction, as the headings do.
  const at = (t) => (chart.heading ? x.text(t) : heading(t) + timeValue(t).slice(19, -1))
  const range = (from, to) => (time ? `${at(from)} to ${at(to)}`
    : `${number(clean(from))} to ${number(clean(to))}${chart.x?.unit ?? ''}`)
  const out = `${intervals(inside.length)}${time ? ` of ${spanWords(s.edges[1] - s.edges[0])}` : ''} from ${range(a, b)}.`
  if (x.d0 === a && x.d1 === b) return out
  return `${out} X axis ${time ? 'time (UTC) from ' : ''}${range(x.d0, x.d1)}.`
}

// describeBubbles says, as Go's describeBubbles does, what the sizes of
// the bubbles with rows (drawn, in the x domain) are: "Size", the size's
// label when one is set, their range and that they are shown as area
// (" Size, Requests, 12 to 4.8K (shown as area)."); then whether every
// size is zero (nothing shows) and how many of them were clamped to a
// quarter of the plot. Nothing without such a bubble.
function describeBubbles(ctx) {
  const b = ctx.bubble
  let [lo, hi, clamped] = [Infinity, -Infinity, 0]
  for (const s of ctx.series) {
    if (!s.size) continue
    s.size.forEach((v, i) => {
      if (!plotted(s, i) || !ctx.x.inDomain(s.xs[i])) return
      ;[lo, hi] = [Math.min(lo, v), Math.max(hi, v)]
      if (s.clamped[i]) clamped++
    })
  }
  if (lo > hi) return ''
  const f = (v) => (b.format ? b.format(v) : compact(v))
  let out = ` Size, ${b.named ? `${b.label}, ` : ''}${lo === hi ? f(lo) : `${f(lo)} to ${f(hi)}`}${b.unit} (shown as area).`
  if (b.top === 0) out += ' Every size is zero, so no bubble shows.'
  if (clamped === 1) out += ' 1 bubble is drawn smaller than its size, to fit the plot.'
  else if (clamped > 1) out += ` ${clamped} bubbles are drawn smaller than their sizes, to fit the plot.`
  return out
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

// describeBoxes describes a box plot as Go does: the series, the
// categories, then with data the y axis, how far the whiskers reach and
// how many outliers Tukey's rule found (nothing when every series gives
// stats), and how many stats entries are out of order and not shown.
function describeBoxes(ctx, unit) {
  const { series, x } = ctx
  const n = x.cats.length
  let out = ctx.turned ? 'Horizontal box plot' : 'Box plot'
  out += series.length === 1 ? ` of ${series[0].name}` : ` with ${series.length} series: ${series.map((s) => s.name).join(', ')}${n ? ',' : ''}`
  if (n === 1) out += ` over 1 category, ${x.cats[0]}`
  else if (n > 1) out += ` over ${n} categories, from ${x.cats[0]} to ${x.cats[n - 1]}`
  out += '.'
  if (!series.some((s) => s.at.size)) out += ` No data.${describeDropped(series, () => true)}`
  else out += ` ${describeY(ctx, unit)}${describeWhiskers(series)}`
  const disorder = series.reduce((a, s) => a + s.disorder, 0)
  if (disorder === 1) out += ' 1 summary is out of order and not shown.'
  else if (disorder > 1) out += ` ${disorder} summaries are out of order and not shown.`
  return out
}

// describeWhiskers says how far the whiskers of the series drawn from
// samples reach, and how many outliers there are.
function describeWhiskers(series) {
  const tukey = series.filter((s) => !s.stats && !s.minMax)
  const extremes = series.filter((s) => !s.stats && s.minMax).map((s) => s.name)
  if (!tukey.length) return extremes.length ? ' Whiskers reach the extremes.' : ''
  const outliers = tukey.reduce((a, s) => a + s.box.reduce((k, b) => k + b.out.length, 0), 0)
  return ' Whiskers reach 1.5 interquartile ranges' + (extremes.length ? ` (the extremes for ${extremes.join(', ')})` : '') +
    (outliers === 0 ? '; no outliers.' : outliers === 1 ? '; 1 outlier.' : `; ${outliers} outliers.`)
}

// describeCandles says, as Go's describeCandles does, how many candles in
// the x domain closed up and down, and how they are drawn, then how many
// are out of order and not shown.
function describeCandles(ctx, s) {
  let [up, down, disorder] = [0, 0, 0]
  s.xs.forEach((xv, i) => {
    if (xv === null || !ctx.x.inDomain(xv)) return
    const state = candleState(s, i)
    if (state === 'disorder') disorder++
    else if (state === 'drawn' && s.ys[i] < s.open[i]) down++
    else if (state === 'drawn') up++
  })
  let out = ''
  if (up + down > 0) {
    out += ` ${up} ${up === 1 ? 'candle' : 'candles'}`
    out += candleWidth(ctx, s).ohlc ? ` closed up and ${down} down, drawn as OHLC bars.` : ` closed up (hollow) and ${down} down (filled).`
  }
  if (disorder === 1) out += ' 1 candle is out of order and not shown.'
  else if (disorder > 1) out += ` ${disorder} candles are out of order and not shown.`
  return out
}

// ---- Stage 5: table writers -----------------------------------------------------

const xHead = (ctx) => ctx.chart.x?.label ??
  (ctx.series.some((s) => s.type === 'waterfall') ? 'Step' : { time: 'Time', band: 'Category', linear: 'X' }[ctx.x.kind])
const tableStart = (ctx) => `<table class="hp-table" id="${xmlAttr(ctx.id)}-table"><caption>${xmlText(ctx.chart.title ?? '')}</caption>`

const tableWriters = {
  // flat is the table of modes x and band (spec §3.8): one row per hover
  // row, in the same order with the same values, and one column per
  // series. Row ids are {id}-r-{rowKey}, the rows' keys as one key set
  // (spec §4.1), so in mode band a row and its bars share {catKey}. A
  // series with parts (a waterfall, a box, a candle) has one column per
  // part instead (a line beside a candle keeps its one plain column),
  // th[data-hp-part] headed by its label, each cell one part's value or
  // the missing form, so the cells join back to the row's value (spec
  // §3.8). With one series with parts (a waterfall, one box series) the
  // header is one row. With several (box series side by side) it is two:
  // row 1 holds the row heading and each series without parts
  // (rowspan="2") and a th[scope="colgroup"] per series with parts, row 2
  // the part headers.
  flat(ctx, rows) {
    const i = xmlAttr(ctx.id)
    const labelled = ctx.series.some((s) => s.labels)
    const rowKeys = keys(rows.map((r) => r.k))
    const labels = (xv) => ctx.series.flatMap((s) => (s.at.get(xv) ?? []).map((n) => s.labels?.[n]).filter(Boolean)).join(', ')
    const partHeads = (s) => partLabels(s).map((l) => `<th scope="col" data-hp-part="${xmlAttr(l)}">${xmlText(l || s.name)}</th>`).join('')
    const cells = (r, xv) => ctx.series.map((s, si) => (partLabels(s)
      ? partsAt(ctx, s, s.at.get(xv)).map((v) => cell(v ?? DASH)).join('')
      : cell(r.v[si][2]))).join('')
    let head
    if (ctx.series.filter(partLabels).length > 1) {
      const th2 = (t) => `<th scope="col" rowspan="2">${xmlText(t)}</th>`
      head = `<tr>${labelled ? th2('Label') : ''}${th2(xHead(ctx))}` +
        ctx.series.map((s) => (partLabels(s) ? `<th scope="colgroup" colspan="${partLabels(s).length}">${xmlText(s.name)}</th>` : th2(s.name))).join('') +
        `</tr><tr>${ctx.series.filter(partLabels).map(partHeads).join('')}</tr>`
    } else {
      head = `<tr>${labelled ? th('Label') : ''}${th(xHead(ctx))}${ctx.series.map((s) => (partLabels(s) ? partHeads(s) : th(s.name))).join('')}</tr>`
    }
    return tableStart(ctx) +
      `<thead>${head}</thead><tbody>` +
      rows.map((r, j) => `<tr id="${i}-r-${rowKeys[j]}">${labelled ? cell(dashText(labels(ctx.columns[j]))) : ''}` +
        `<th scope="row">${xmlText(r.t)}</th>${cells(r, ctx.columns[j])}</tr>`).join('') +
      '</tbody></table>'
  },

  // point is the table of a chart of only dots: one row per point, in the
  // metadata's order. Row ids are {id}-r-{seriesKey}-{key}, with one key
  // set per series (spec §4.1); a cell's row shares its cell's key and is
  // headed by its heading. With cells, the value column is "Value" beside
  // dots, and alone the columns are "Cell" and the series' name, as in
  // Go. With a bubble series the head stays one
  // row and the y column becomes two part columns shared by every series,
  // the y value (data-hp-part="") and the size (data-hp-part="{label}"); a
  // dot without size has the missing form in the size column, so every
  // row's cells join back to its value.
  point(ctx) {
    const i = xmlAttr(ctx.id)
    const labelled = ctx.series.some((s) => s.labels)
    const multi = ctx.series.length > 1
    const sized = ctx.series.some((s) => s.size)
    const value = (s, n) => (s.type === 'cells' ? cellValue(s, n) : ctx.fmt(s.ys[n]))
    const values = (s, n) => (s.size ? bubbleParts(ctx, s, n) : sized ? [value(s, n), null] : [value(s, n)])
    let body = ''
    for (const { s, points } of pointList(ctx)) {
      const rowKeys = s.type === 'cells' ? points.map((n) => s.cells.key[n]) : keys(points.map((n) => ctx.x.key(s.xs[n])))
      points.forEach((n, j) => {
        body += `<tr id="${i}-r-${s.key}-${rowKeys[j]}">${labelled ? cell(dashText(s.labels?.[n] ?? '')) : ''}` +
          `${multi ? cell(dashText(s.name)) : ''}<th scope="row">${xmlText(pointHeading(ctx, s, n))}</th>${values(s, n).map((v) => cell(v ?? DASH)).join('')}</tr>`
      })
    }
    const cells = ctx.series.some((s) => s.type === 'cells')
    const xHeadText = cells && !multi ? 'Cell' : xHead(ctx)
    const yHead = cells ? (multi ? 'Value' : ctx.series[0].name) : ctx.chart.y?.label ?? 'Y'
    const size = ctx.bubble.label
    const valueHeads = sized
      ? `<th scope="col" data-hp-part="">${xmlText(yHead)}</th><th scope="col" data-hp-part="${xmlAttr(size)}">${xmlText(size)}</th>`
      : th(yHead)
    return tableStart(ctx) +
      `<thead><tr>${labelled ? th('Label') : ''}${multi ? th('Series') : ''}${th(xHeadText)}${valueHeads}</tr></thead><tbody>` +
      body + '</tbody></table>'
  },
}
