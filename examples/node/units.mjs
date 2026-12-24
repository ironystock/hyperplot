// units.mjs: draws a unit chart, values as rows of icons that each stand for
// the same number, and its table: a chart in hover mode "el" (spec §3.5.1),
// as Go's plot/units.go draws it. render() hands it every chart with one.
//
//   { type: 'units', name: 'Women', x: { categories: ['Engineering', 'Design'] },
//     y: [37, null], per: 10, icon: 'person', slot: 2, class: '' }
//
// A category is a row, and several series stand one after another in it. A
// value is drawn as the nearest whole number of icons, halves up, and every
// text keeps the value itself. per is what an icon stands for, 1 unless set;
// it is raised, to 1, 2 or 5 times a power of ten, while the icons do not
// fit, and the legend says so. icon (icons.mjs) is a dot unless set. All
// series of a chart have one per and one icon. Without a height the chart is
// as high as its rows need. Values take y.format, or y.unit.
//
// A row's target is its band across the plot, under the icons, so that it
// reads every series and a click on an icon names its own. Units share a
// chart with other units alone, and run across the chart with or without
// horizontal.
import { catRows, catSeries, catTitle, describeValues, plural, seriesPhrase } from './catseries.mjs'
import { finite, markName, MAX_SERIES, validSize, valueNumber } from './common.mjs'
import { elementChart, noData, valueWriter, wrapLegend } from './elements.mjs'
import { ICON_NAMES, iconPath } from './icons.mjs'
import { holdBox, minMargins } from './margins.mjs'
import { autoHeight, bands, MIN_ROW, rowAxis, rowBand, rowLabels, ROW_PAD, ROW_TEXT } from './rows.mjs'
import { xmlText } from './wire.mjs'

const F = 12 // the font size
const TOP = 8 // px between the legend and the rows
const FULL_PITCH = Math.round(1.25 * F) + 3 // from one icon to the next, at their full size
const MIN_PITCH = 6 // the least
const MAX_ICONS = 1000
const LINES = 2 // the lines of icons a row of automatic height has room for

/** planUnits lays a chart with units out: elementChart's plan, with what an icon stands for (per) and what it was asked to (asked). */
export function planUnits(chart) {
  const { width = 640 } = chart
  const data = check(chart)
  const { cats, series, asked, icon } = data
  const n = cats.length
  const write = valueWriter(chart)
  const values = series.flatMap((s) => s.ys.filter(validSize))
  const { per, legend, height, box, band, names, grid } = layout(chart, data, values, write)
  const [L, , R] = box

  // counts[i][j] is the icons of row i's series j.
  const counts = cats.map((_, i) => series.map((s) => icons(s.ys[i], per)))
  const totals = counts.map((c) => c.reduce((a, b) => a + b, 0))
  const gap = Math.min(Math.max(1, Math.round(grid.pitch / 6)), grid.pitch / 3)
  // The left top corner of icon k in row i, whose lines stand together in
  // the middle of the row.
  const corner = (i, k) => {
    const col = k % grid.line
    return [
      L + col * grid.pitch + (Math.floor(col / 10) * grid.pitch) / 2,
      band.centre(i) + gap / 2 + (Math.floor(k / grid.line) - Math.ceil(totals[i] / grid.line) / 2) * grid.pitch,
    ]
  }

  const plan = elementChart(chart, {
    cats,
    width,
    height,
    box,
    desc: describe(data, values, per, write, chart),
    legend,
    groups: series.map((s, j) => ({
      name: s.name,
      keyInput: s.keyInput,
      cls: s.cls,
      // A path per category, also where it draws nothing, so that a morph
      // finds each in its place.
      draw: (key, rowKeys, rows) => cats.map((_, i) => {
        const before = counts[i].slice(0, j).reduce((a, b) => a + b, 0)
        const d = Array.from({ length: counts[i][j] }, (_, k) => iconPath(icon, ...corner(i, before + k), grid.pitch - gap)).join('')
        return `<path class="hp-units"${d && ` d="${d}"`} fill="currentColor"><title>${xmlText(catTitle(rows[i], rows[i].v[j]))}</title></path>`
      }).join(''),
    })),
    rows: catRows(data, validSize, write).map((row, i) => ({
      ...row,
      x: totals[i] ? Math.min(R, corner(i, Math.min(totals[i], grid.line) - 1)[0] + grid.pitch - gap) : L,
      y: band.centre(i),
      d: rowBand(band, i, L, R),
    })),
    heads: series.map((s) => s.name),
    rowHeads: [chart.x?.label || 'Category'],
    axes: '<g class="hp-axis hp-axis-x" aria-hidden="true"></g>' + rowAxis(names, L),
    labels: values.length ? '' : noData(box),
  })
  return { ...plan, per, asked }
}

// check checks the chart's marks, as Go's units.build does, and returns
// catSeries' with the per and the icon of all of them.
function check(chart) {
  const data = catSeries(chart, 'units', 'units share one only with other units')
  const { series } = data
  const of = (m) => ({ asked: m.per == null || m.per === 0 ? 1 : m.per, icon: m.icon || ICON_NAMES[0] })
  const first = of(series[0].m)
  series.forEach(({ m }, j) => {
    const fail = (msg) => new RangeError(`render: ${markName(m, j)}: ${msg}`)
    const { asked, icon } = of(m)
    if (!ICON_NAMES.includes(icon)) throw fail(`icon ${JSON.stringify(icon)} is unknown (${ICON_NAMES.join(', ')})`)
    if (!finite(asked) || asked < 0) throw fail(`per ${m.per} is not a positive number (0 means 1)`)
    if (asked !== first.asked) throw fail(`per ${asked} differs from the ${first.asked} of mark 0; all icons of a chart stand for the same`)
    if (icon !== first.icon) throw fail('icon differs from that of mark 0; colours tell the series apart')
  })
  if (series.length > MAX_SERIES) throw new RangeError('render: at most 8 series per chart')
  return { ...data, ...first }
}

/**
 * layout places the rows as those of any chart that runs down the page, then
 * finds the icons' size, and while no size will do makes each stand for more
 * (per). That changes the legend, which may take a row more from the plot,
 * so it lays the chart out again; an icon only ever comes to stand for more,
 * so this ends.
 */
function layout(chart, { cats, series, asked, icon }, values, write) {
  const { width = 640 } = chart
  const n = cats.length
  const margins = minMargins(chart, true)
  const row = Math.max(LINES * FULL_PITCH + ROW_PAD, MIN_ROW, ROW_TEXT)
  const items = series.map(({ name, cls }) => ({ name, cls, shape: 'icon', icon }))
  // need is the icons of the chart, and of its longest row.
  const need = (per) => {
    const rows = cats.map((_, i) => series.reduce((a, s) => a + icons(s.ys[i], per), 0))
    return { total: rows.reduce((a, b) => a + b, 0), longest: Math.max(0, ...rows) }
  }
  for (let per = asked; ;) {
    const key = per === 1 ? [] : [{ name: `= ${perText(per, chart, write)}`, cls: 'hp-neutral', shape: 'icon', icon }]
    const legend = wrapLegend([...items, ...key], width, chart.height === undefined ? Infinity : chart.height / 2, 2 - key.length)
    const top = legend.height + TOP
    const height = chart.height ?? autoHeight(Math.max(top, margins?.top ?? 0) + Math.max(n, 1) * row + (margins?.bottom ?? 0))
    const hold = (...box) => holdBox(margins, width, height, box)
    const [, T, , B] = hold(0, top, width, Math.max(height, top + 1))
    const band = bands(n, T, B)
    const names = rowLabels(cats, band, width)
    const [L, , R] = hold(names.width, T, Math.max(width, names.width + 1), B)
    const out = { per, legend: legend.svg, height, box: [L, T, R, B], band, names: names.labels, grid: { pitch: 0, line: 0 } }
    if (!n) return out
    const h = band.step - Math.min(ROW_PAD, band.step / 4)
    let next = per
    if (need(next).total > MAX_ICONS) {
      // Straight to about the right step, however far it is.
      next = Math.max(next, nextStep(values.reduce((a, b) => a + b, 0) / (100 * MAX_ICONS), true))
    }
    for (;;) {
      const { total, longest } = need(next)
      const { grid, fits } = gridFor(longest, R - L, h)
      out.grid = grid
      // One icon a row fits any row, however many rows there are.
      if (longest <= 1 || (fits && total <= MAX_ICONS)) break
      next = nextStep(next, false)
    }
    if (next === per) return out
    per = next
  }
}

/**
 * gridFor returns how the icons of a row stand: { grid: { pitch, line (icons
 * per line) }, fits }, for the largest icons of which the longest row fits a
 * box of w by h px; fits is false when none is at least MIN_PITCH apart. A
 * row lower than that has one line of icons as large as it is high.
 */
function gridFor(longest, w, h) {
  const least = Math.max(1, Math.min(MIN_PITCH, Math.floor(h)))
  let grid = { pitch: 0, line: 0 }
  for (let pitch = Math.max(Math.min(FULL_PITCH, Math.floor(h)), least); pitch >= least; pitch--) {
    // Lines are tens long, the same for every row, so that columns compare;
    // only a plot too narrow for ten has shorter ones.
    const tens = Math.floor((w + pitch / 2) / (10.5 * pitch))
    if (tens < 1 && pitch > least) continue
    const line = tens < 1 ? Math.max(1, Math.floor(w / pitch)) : 10 * tens
    grid = { pitch, line }
    if (Math.max(1, Math.floor(h / pitch)) * line >= longest) return { grid, fits: true }
  }
  return { grid, fits: false }
}

/**
 * icons returns how many icons v is drawn as: v/per rounded to the nearest
 * whole number, halves up, where a quotient that is a half but for the last
 * bits of a float is one (0.35/0.1).
 */
export const icons = (v, per) => (validSize(v) ? Math.floor((v / per) * (1 + 1e-12) + 0.5) : 0)

/** nextStep returns the least 1, 2 or 5 times a power of ten above v, or not below it with orEqual. */
export function nextStep(v, orEqual) {
  for (let k = Math.floor(Math.log10(v)) - 1; ; k++) {
    for (const digit of [1, 2, 5]) {
      const s = Number(`${digit}e${k}`) // read, not multiplied, so that it is the float of its decimal
      if (s > v || (orEqual && s === v)) return s
    }
  }
}

/** perText is what one icon stands for, in y.format unless that is too coarse to say it. */
export function perText(per, chart, write) {
  const s = write.value(per)
  // The numbers on either side with a digit fewer: 2 and 3 for 2.5, 0 and 10
  // for 2.
  const [digits, exp] = per.toExponential().split('e')
  const [d, e] = digits.length === 1 ? [0, Number(exp) + 1] : [Number(digits[0]), Number(exp)]
  const coarse = [d, d + 1].some((x) => write.value(Number(`${x}e${e}`)) === s)
  return coarse ? valueNumber(per) + (chart.y?.format ? '' : chart.y?.unit ?? '') : s
}

// describe says what an icon stands for and that values are rounded to
// icons, where any is: "Unit chart with 2 series: Women, Men, over 3
// categories from Engineering to Support. Each icon is 10 people; counts are
// rounded to the nearest icon. Values 3 to 52 people. 1 value too small for
// an icon. 1 value missing."
function describe({ cats, series, asked }, values, per, write, chart) {
  const n = cats.length
  let out = `Unit chart${seriesPhrase(series)}`
  if (n) out += n === 1 ? `, over 1 category: ${cats[0]}` : `, over ${n} categories from ${cats[0]} to ${cats[n - 1]}`
  out += '.'
  if (!values.length) return `${out} No data.`
  out += ` Each icon is ${perText(per, chart, write)}`
  if (per !== asked) {
    const unit = chart.y?.format ? '' : chart.y?.unit ?? ''
    const from = perText(asked, chart, write)
    out += `, raised from ${unit && from.endsWith(unit) ? from.slice(0, -unit.length) : from} so that the icons fit`
  }
  if (values.some((v) => Math.abs(icons(v, per) * per - v) > 1e-9 * v)) out += '; counts are rounded to the nearest icon'
  const small = values.filter((v) => v > 0 && icons(v, per) === 0).length
  const bad = n * series.length - values.length
  return `${out}.${describeValues(values, write)}.${small ? ` ${plural(small, 'value')} too small for an icon.` : ''}${bad ? ` ${plural(bad, 'value')} missing.` : ''}`
}
