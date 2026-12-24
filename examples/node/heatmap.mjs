// heatmap.mjs: draws a heatmap, a grid of named rows and columns whose cells
// are coloured by value, and its table, a matrix: a chart in hover mode "el"
// (spec §3.5.1) with cols, as Go's plot/heatmap.go draws it. render() hands
// it every chart with one.
//
//   { type: 'heatmap', name: 'Latency', x: { categories: ['Night', 'Noon', 'Night', 'Noon'] },
//     rows: { categories: ['Mon', 'Mon', 'Tue', 'Tue'] }, y: [12, 31, null, 44],
//     thresholds: [10, 20, 40], showValues: true }
//
// Each value has its column in x and its row in rows, in any order; columns
// and rows stand in the order in which they first appear, or columns in that of
// x.categories, and a cell that is
// not given, or whose value is null, has no data: an outline with a slash.
// thresholds, the 1 to 6 edges between the steps of the ramp (ramp.mjs), are
// by default those of five round steps over y.domain, or over the values: set
// one of the two on a live chart, so that a colour keeps its meaning.
// showValues prints the values, without their unit, when every one fits its
// cell. Values take y.format, or y.unit; y.label names them when name is
// empty, and x.label is written under the columns.
//
// A cell's colour is a class of the ramp, never a slot of the palette, so
// the legend is the ramp's keys. A heatmap is drawn alone, at most 2,000
// cells.
import { catList } from './categories.mjs'
import { finite, markName, num, round2 } from './common.mjs'
import { elementChart, noData, textPart, valueWriter, wrapLegend } from './elements.mjs'
import { holdBox, minMargins } from './margins.mjs'
import { niceThresholds, rampClass, rampKeys, RAMP_OPACITY } from './ramp.mjs'
import { autoHeight, bands, MIN_ROW, rowAxis, rowLabels, thin } from './rows.mjs'
import { fixedDomain } from './ticks.mjs'
import { textWidth, truncate } from './textwidth.mjs'
import { wireText, xmlText } from './wire.mjs'

const F = 12 // the font size
const TOP = 8 // px between the legend and the grid
const TICKS = F + 10 // the height of the columns' labels
const TITLE = F + 8 // the height of x.label under them
const TICK_GAP = 12 // the least room between two columns' labels
const MAX_TICK = 160 // the widest a column's label is drawn
const MIN_TICK = 40 // the narrowest it is cut to
export const MAX_CELLS = 2000
const MAX_THRESHOLDS = 6
const STEPS = 5 // of a heatmap without thresholds
const MAX_NAMED = 3 // the highest cells the description names
const CELL_PAD = 1.5 // the least room on each side of a value in a cell
const DARK_FROM = 4 // the first class of the ramp that takes white text
const NO_DATA_PAINT = 'fill="none" stroke="currentColor" pointer-events="all"'

/** planHeatmap lays a chart with a heatmap out: elementChart's plan, with its grid (check's). */
export function planHeatmap(chart) {
  const { width = 640 } = chart
  const { m, cols, rows, values, edges } = check(chart)
  const [nc, nr] = [cols.length, rows.length]
  const write = valueWriter(chart)
  const own = wireText(m.name || '')
  const name = own || wireText(chart.y?.label || '')
  const missing = values.some((v) => v === null)

  // The legend: what the values measure, a key per step, and one for a cell
  // without data when there is one.
  const unit = chart.y?.format ? '' : chart.y?.unit ?? ''
  const keys = [
    ...(name ? [{ name, cls: '', shape: 'none' }] : []),
    ...(edges ? rampKeys(edges, write.number, unit).map(([cls, label, opacity]) => ({ name: label, cls, opacity })) : []),
    ...(missing ? [{ name: 'No data', cls: 'hp-nodata', shape: 'nodata' }] : []),
  ]
  const legend = wrapLegend(keys, width, chart.height === undefined ? Infinity : chart.height / 2, 1)
  const title = wireText(chart.x?.label || '')
  const under = TICKS + (title ? TITLE : 0)
  const margins = minMargins(chart, true)
  const top = legend.height + TOP
  const height = chart.height ?? autoHeight(Math.max(top, margins?.top ?? 0) + Math.max(under, margins?.bottom ?? 0) + Math.max(nr, 1) * MIN_ROW)
  const hold = (...box) => holdBox(margins, width, height, box)
  const [T, B] = [hold(0, top, width, height - under)[1], hold(0, top, width, Math.max(height - under, top + 1))[3]].map(round2)
  const names = rowLabels(rows, bands(nr, T, B), width)
  const held = hold(names.width, T, width, B)
  const [L, R] = [round2(held[0]), round2(held[2])]

  // Cells that touch share their edge as it is written.
  const edge = (from, to, i, n) => round2(from + ((to - from) * i) / n)
  const cells = values.map((v, i) => {
    const [c, r] = [i % nc, Math.floor(i / nc)]
    const [x0, x1] = [edge(L, R, c, nc), edge(L, R, c + 1, nc)]
    const [y0, y1] = [edge(T, B, r, nr), edge(T, B, r + 1, nr)]
    const q = v === null ? 0 : rampClass(v, edges)
    const outline = `M${num(x0)},${num(y0)}H${num(x1)}V${num(y1)}H${num(x0)}Z`
    return {
      t: `${rows[r]}, ${cols[c]}`, k: cols[c], ky: rows[r], slot: 0, name, parts: [q ? write.part(v) : null], q,
      x: round2((x0 + x1) / 2), y: round2((y0 + y1) / 2), group: 0,
      // A cell without data is written after the others, whose neighbours
      // would paint over its outline, and takes the pointer all over.
      ...(q ? { d: outline, cls: `hp-cell hp-q${q}`, paint: `fill="currentColor" fill-opacity="${RAMP_OPACITY[q]}"` }
        : { d: `${outline}M${num(x0)},${num(y1)}L${num(x1)},${num(y0)}`, cls: 'hp-cell hp-nodata', paint: NO_DATA_PAINT, over: true }),
    }
  })

  const plan = elementChart(chart, {
    cats: cols,
    width,
    height,
    box: [L, T, R, B],
    desc: describe(name, cols, rows, values, edges, write),
    legend: legend.svg,
    groups: [{ name: own || 'Series 1', keyInput: own || '#0', cls: 'hp-s1' }],
    rows: cells,
    cols: nc,
    partLabels: [''],
    valueHead: name || 'Value',
    rowHeads: ['Row'],
    axes: columnAxis(cols, title, L, R, B, width) + rowAxis(names.labels, L),
    labels: (m.showValues ? valueLabels(cells, values, write, (R - L) / nc, (B - T) / nr) : '') + (values.length ? '' : noData([L, T, R, B])),
  })
  return { ...plan, grid: { m, cols, rows, values } }
}

// check checks the chart's one mark, as Go's heatmap.build does, and returns
// its grid: the columns, the rows, and a value per cell in row-major order,
// null where missing, with the thresholds, null for a grid without a value.
function check(chart) {
  const marks = chart.marks
  const mi = marks.findIndex((mark) => mark.type === 'heatmap')
  const m = { ...marks[mi], y: marks[mi].y ?? [] }
  if (marks.length > 1) {
    const other = Math.max(mi, 1)
    throw new RangeError(`render: ${markName(marks[other], other)} cannot share a chart with ${markName(marks[0], 0)}: a heatmap is drawn alone`)
  }
  const fail = (msg) => new RangeError(`render: ${markName(m, mi)}: ${msg}`)
  if (!m.x?.categories || !m.rows?.categories) throw fail('a heatmap needs categories in x and in rows')
  const [xs, ys] = [m.x, m.rows].map(({ categories }) => categories.map((c) => wireText(c ?? '')))
  if (xs.length !== m.y.length) throw fail(`x has ${xs.length} values but y has ${m.y.length}`)
  if (ys.length !== m.y.length) throw fail(`rows has ${ys.length} values but y has ${m.y.length}`)
  const domain = fixedDomain(chart.y, 'y')
  const thresholds = m.thresholds ?? []
  if (thresholds.length > MAX_THRESHOLDS) throw fail(`thresholds has ${thresholds.length} edges; give 1 to ${MAX_THRESHOLDS}`)
  if (!thresholds.every((t, i) => finite(t) && (i === 0 || t > thresholds[i - 1]))) throw fail(`thresholds ${JSON.stringify(thresholds)} must be finite and strictly ascending`)
  if (xs.includes('')) throw fail(`x[${xs.indexOf('')}] is empty; each column needs a name`)
  if (ys.includes('')) throw fail(`rows[${ys.indexOf('')}] is empty; each row needs a name`)

  const listed = catList(chart)
  const list = ys.length ? listed : null // without a row there is no cell
  if (list?.includes('')) throw fail('x.categories holds an empty name; each column needs one')
  const [cols, rows] = [list ?? xs, ys].map((names) => new Map([...new Set(names)].map((c, i) => [c, i])))
  const n = rows.size * cols.size
  if (n > MAX_CELLS) throw fail(`${rows.size} rows by ${cols.size} columns are ${n} cells, more than ${MAX_CELLS}`)
  const values = Array(n).fill(null)
  const given = new Set()
  m.y.forEach((v, i) => {
    if (!cols.has(xs[i])) return // not in x.categories
    const at = rows.get(ys[i]) * cols.size + cols.get(xs[i])
    if (given.has(at)) throw fail(`the cell in row ${JSON.stringify(ys[i])} and column ${JSON.stringify(xs[i])} appears more than once`)
    given.add(at)
    if (finite(v)) values[at] = v
  })
  return { m, cols: [...cols.keys()], rows: [...rows.keys()], values, edges: thresholds.length ? thresholds : steps(domain, values) }
}

/**
 * steps returns the thresholds of a heatmap that sets none: five round steps
 * over its domain (fixedDomain's), or without one the values, or, where they cannot be split so (they are
 * too large for how close they are), one step for the largest.
 */
export function steps(domain, values) {
  const over = domain ?? values
  const drawn = over.filter(finite)
  return niceThresholds(over, STEPS) ?? (drawn.length ? [Math.max(...drawn)] : null)
}

// columnAxis writes g.hp-axis-x: the columns' names, whole where they all
// fit, else cut to their columns where those are wide enough, else thinned;
// and x.label under them. Cells need no line under them.
function columnAxis(cols, title, L, R, B, width) {
  const band = bands(cols.length, L, R)
  const labels = (max) => cols.map((c, i) => {
    const text = truncate(c, F, max)
    const [x, w] = [band.centre(i), textWidth(text, F)]
    // A label that would leave the chart stands beside its centre instead.
    const anchor = x - w / 2 < 0 ? 'start' : x + w / 2 > width ? 'end' : 'middle'
    const from = { start: x, middle: x - w / 2, end: x - w }[anchor]
    return { text, x, anchor, from, to: from + w }
  })
  const whole = labels(MAX_TICK)
  const fits = (ls) => thin(ls, TICK_GAP).length === ls.length
  const cut = band.step - TICK_GAP
  const short = !fits(whole) && cut >= MIN_TICK ? labels(cut) : []
  const shown = short.length && fits(short) ? short : thin(whole, TICK_GAP)
  const text = (cls, x, y, anchor, s) => `<text class="${cls}" x="${num(x)}" y="${num(y)}" text-anchor="${anchor}" fill="currentColor" fill-opacity="0.7">${xmlText(s)}</text>`
  return '<g class="hp-axis hp-axis-x" aria-hidden="true">' + shown.map((l) => text('hp-tick', l.x, B + F + 4, l.anchor, l.text)).join('') +
    (title ? text('hp-axis-label hp-xlabel', R, B + TICKS + F + 2, 'end', truncate(title, F, R)) : '') + '</g>'
}

// valueLabels prints each cell's value in its middle when every one fits a
// cell of w by h px; otherwise it prints none, so that no cell looks as if it
// had no value. The stylesheet gives each class of the ramp its ink; the
// fill is what a page without it shows.
function valueLabels(cells, values, write, w, h) {
  const texts = values.map((v) => (v === null ? null : textPart(write.number(v))))
  if (F + 2 > h || texts.some((s) => textWidth(s ?? '', F) + 2 * CELL_PAD > w)) return ''
  return cells.map(({ x, y, q }, i) => (texts[i] === null ? ''
    : `<text class="hp-label hp-cell-label hp-q${q}" x="${num(x)}" y="${num(y)}" dy="0.32em" text-anchor="middle" fill="${q >= DARK_FROM ? '#fff' : 'currentColor'}">${xmlText(texts[i])}</text>`)).join('')
}

// describe names the grid, the range of the values and the number of steps,
// the highest cells, so that a screen reader hears them without reading
// every one, and how many cells have no data.
function describe(name, cols, rows, values, edges, write) {
  const side = (names, one) => `${names.length} ${one}${names.length === 1 ? '' : 's'} (${names[0]}${names.length === 1 ? '' : ` to ${names.at(-1)}`})`
  let out = `Heatmap${name ? ` of ${name}` : ''}${values.length ? `: ${side(rows, 'row')} by ${side(cols, 'column')}` : ''}.`
  const drawn = values.map((_, i) => i).filter((i) => values[i] !== null).sort((a, b) => values[b] - values[a]) // stable: ties in reading order
  if (!drawn.length) return `${out} No data.`
  const at = (i) => `${write.value(values[i])} at ${rows[Math.floor(i / cols.length)]}, ${cols[i % cols.length]}`
  out += ` Values ${write.value(values[drawn.at(-1)])} to ${write.value(values[drawn[0]])} in ${edges.length + 1} steps. Highest: ${drawn.slice(0, MAX_NAMED).map(at).join('; ')}.`
  const bad = values.length - drawn.length
  return bad ? `${out} ${bad === 1 ? '1 cell has' : `${bad} cells have`} no data.` : out
}
