// funnel.mjs: draws a funnel, the stages of a process as centred bars from
// top to bottom, and its table: a chart in hover mode "el" (spec §3.5.1),
// as Go's plot/funnel.go draws it. render() hands it every chart with one.
//
//   { type: 'funnel', name: 'Signups', x: { categories: ['Visit', 'Sign up', 'Pay'] },
//     y: [1200, 480, 31], slot: 2, class: '' }
//
// Each bar is as wide as its value. Beside it stand the value and its
// conversion, its share of the last drawn stage before it ("480 · 40%");
// hover, table and titles add the overall conversion, from the first drawn
// stage. A value that is missing or negative is no data: no bar, and the
// stage after it converts from the one before. A stage's target is its row
// band, under the bars.
//
// A funnel is drawn alone, always horizontal, on a linear y; its own
// height follows from the number of stages. Values take y.format, or
// y.unit in hover and table; y.label names them when name is empty.
import { assignSlots, authorClass, finite, markName, num, pow10, validSize, valueNumber } from './common.mjs'
import { elementChart, noData, sizeText } from './elements.mjs'
import { catList, spread, stepsProblem } from './categories.mjs'
import { holdBox, minMargins } from './margins.mjs'
import { autoHeight, BAND_PAINT, bands, BAR_WIDTH, MIN_ROW, rowAxis, rowBand, rowLabels, ROW_LABEL_GAP, ROW_PAD, ROW_TEXT, sideBySide, thin } from './rows.mjs'
import { textWidth } from './textwidth.mjs'
import { wireText, xmlAttr, xmlText } from './wire.mjs'

const F = 12 // the font size
const TOP = 8 // px above the plot
const RADIUS = 2 // of a bar's corners
const VALUE_GAP = 8 // between the plot and the values right of it
const PART_LABELS = ['', 'Conversion', 'Overall']

/** planFunnel lays a chart with a funnel out: elementChart's plan. */
export function planFunnel(chart) {
  const { id, width = 640 } = chart
  const { m, css, cats } = check(chart)
  const [slot] = assignSlots([{ pin: m.slot }])
  const groupName = wireText(m.name || '') || 'Series 1'
  const name = wireText(m.name || chart.y?.label || '')

  // Each stage's parts, and the label beside its bar, which leaves out the
  // unit so that the numbers read at a glance.
  const drawn = cats.map((_, i) => i).filter((i) => validSize(m.y[i]))
  const values = cats.map(() => '')
  const rows = cats.map((c, i) => {
    const row = { t: c, k: c, slot, name, parts: [null, null, null], group: -1, cls: 'hp-hit', paint: BAND_PAINT }
    const at = drawn.indexOf(i)
    if (at < 0) return row
    const v = m.y[i]
    row.parts[0] = sizeText(chart, v, valueNumber)
    values[i] = chart.y?.format ? chart.y.format(v) : valueNumber(v)
    if (at > 0) {
      row.parts[1] = conversion(v, m.y[drawn[at - 1]])
      row.parts[2] = conversion(v, m.y[drawn[0]])
      values[i] = [values[i], row.parts[1]].filter(Boolean).join(' · ')
    }
    return row
  })
  const top = Math.max(0, ...drawn.map((i) => m.y[i]))
  const empty = top === 0

  // The stages' names left of the plot, and their values in a margin right
  // of it that is as wide as the widest, so that none is cut or in the way
  // of a bar. A chart whose values would take half of it draws none.
  const margins = minMargins(chart, true)
  const height = chart.height ?? autoHeight(Math.max(TOP, margins?.top ?? 0) + Math.max(cats.length, 1) * Math.max(BAR_WIDTH + ROW_PAD, MIN_ROW, ROW_TEXT) + (margins?.bottom ?? 0))
  const hold = (...box) => holdBox(margins, width, height, box)
  const [, T, , B] = hold(0, TOP, width, Math.max(height, TOP + 1))
  const band = bands(cats.length, T, B)
  const names = rowLabels(cats, band, width)
  const room = Math.max(0, ...values.map((v) => textWidth(v, F))) + VALUE_GAP
  const shown = room <= width / 2
  const [L, , R] = hold(names.width, T, Math.max(width - (shown ? room : 0), names.width + 1), B)

  const { offset, thick } = sideBySide(band, 0, 1)
  const mid = (L + R) / 2
  const named = new Set(names.labels.map((l) => l.i))
  const labels = []
  rows.forEach((r, i) => {
    ;[r.x, r.y, r.d] = [mid, band.centre(i), rowBand(band, i, L, R)]
    // A row whose name was thinned draws no value: it would seem to belong
    // to the name above it or below.
    if (shown && values[i] && (named.has(i) || cats[i] === '')) labels.push({ text: values[i], y: r.y, from: r.y - F / 2, to: r.y + F / 2 })
    if (empty || !validSize(m.y[i])) return
    const half = ((m.y[i] / top) * (R - L)) / 2
    r.x = mid + half
    r.bar = roundedBar(mid - half, band.start(i) + offset, mid + half, thick)
  })

  const draw = (key, rowKeys, tips) => rows.map((r, i) => r.bar && `<path id="${xmlAttr(id)}-b-${key}-${rowKeys[i]}" class="hp-bar hp-funnel" d="${r.bar}" fill="currentColor">` +
    `<title>${xmlText(`${groupName} · ${r.t}: ${tips[i].v[0][2]}`)}</title></path>`).filter(Boolean).join('')
  return elementChart(chart, {
    cats,
    width,
    height,
    box: [L, T, R, B],
    desc: describe(rows, name, m.y, drawn, empty),
    groups: [{ name: groupName, keyInput: wireText(m.name || '') || '#0', cls: `hp-s${slot}${css && ` ${css}`}`, draw }],
    rows,
    partLabels: PART_LABELS,
    valueHead: name || 'Value',
    rowHeads: [chart.x?.label || 'Stage'],
    // No values run along the bottom: each stands beside its bar.
    axes: `<g class="hp-axis hp-axis-x" aria-hidden="true"></g>${rowAxis(names.labels, L)}`,
    labels: empty ? noData([L, T, R, B]) : thin(labels, ROW_LABEL_GAP)
      .map((l) => `<text class="hp-label" x="${num(R + VALUE_GAP)}" y="${num(l.y)}" dy="0.32em" fill="currentColor" fill-opacity="0.7">${xmlText(l.text)}</text>`).join(''),
  })
}

// check checks the chart's one mark, as Go's funnel.build does.
function check(chart) {
  const marks = chart.marks
  const mi = marks.findIndex((mark) => mark.type === 'funnel')
  const m = { ...marks[mi], y: marks[mi].y ?? [] }
  if (marks.length > 1) {
    const other = Math.max(mi, 1)
    throw new RangeError(`render: ${markName(marks[other], other)} cannot share a chart with ${markName(marks[0], 0)}: a funnel is drawn alone`)
  }
  const fail = (msg) => new RangeError(`render: ${markName(m, mi)}: ${msg}`)
  if (!m.x?.categories) throw fail('a funnel needs x categories')
  const css = authorClass(m, mi)
  const cats = m.x.categories.map((c) => wireText(c ?? ''))
  if (cats.length !== m.y.length) throw fail(`x has ${cats.length} values but y has ${m.y.length}`)
  const twice = cats.find((c, i) => cats.indexOf(c) !== i)
  if (twice !== undefined) throw fail(`category ${JSON.stringify(twice)} appears more than once`)
  if (chart.y?.log) throw fail('a funnel needs a linear y axis; a log axis has no zero')
  const list = catList(chart)
  if (!list) return { m, css, cats }
  const problem = stepsProblem(cats, list)
  if (problem) throw fail(problem)
  return { m: { ...m, y: spread(cats, m.y, list) }, css, cats: list }
}

/** conversion returns v as a percentage of from with three significant digits ("40%", "2.58%"), or null when from is 0 or it is no number that can be written. */
export function conversion(v, from) {
  let pct = (v / from) * 100
  if (!(from > 0) || !finite(pct)) return null
  if (pct > 0) {
    const e = 2 - Math.floor(Math.log10(pct))
    if (e >= 0 && e <= 300) pct = Math.round(pct * pow10(e)) / pow10(e)
    else if (e < 0) pct = Math.round(pct / pow10(-e)) * pow10(-e)
  }
  return `${valueNumber(pct)}%`
}

// describe names the number of stages, the first and the last with a value
// and how much of the first reached the last, and how many have no data.
function describe(rows, name, ys, drawn, empty) {
  const count = (n) => `${n} ${n === 1 ? 'stage' : 'stages'}`
  let out = `Funnel${name ? ` of ${name}` : ''}${rows.length ? ` over ${count(rows.length)}` : ''}`
  if (empty) return `${out}. No data.`
  const stage = (i) => rows[i].t + (rows[i].parts[0] === null ? '' : ` (${rows[i].parts[0]})`)
  const [first, last] = [drawn[0], drawn.at(-1)]
  if (first === last) {
    out += `, ${stage(first)}`
  } else {
    const share = conversion(ys[last], ys[first])
    out += `, from ${stage(first)} to ${stage(last)}${share === null ? '' : `: ${share} of the first stage`}`
  }
  const bad = rows.length - drawn.length
  return `${out}.${bad ? ` ${count(bad)} with no data.` : ''}`
}

// roundedBar returns a bar from x0 to x1 below y whose corners are all
// rounded, by the same commands for every bar, so that CSS can interpolate d.
function roundedBar(x0, y, x1, height) {
  const r = Math.max(0, Math.min(RADIUS, height / 2, (x1 - x0) / 2))
  const b = y + height
  const arc = (x, y1) => `A${num(r)},${num(r)},0,0,1,${num(x)},${num(y1)}`
  return `M${num(x0 + r)},${num(y)}H${num(x1 - r)}${arc(x1, y + r)}V${num(b - r)}${arc(x1 - r, b)}H${num(x0 + r)}${arc(x0, b - r)}V${num(y + r)}${arc(x0 + r, y)}Z`
}
