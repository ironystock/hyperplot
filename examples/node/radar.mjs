// radar.mjs: draws a radar, one to five series as outlines over spokes, and
// its table: a chart in hover mode "el" (spec §3.5.1), as Go's plot/radar.go
// draws it. render() hands it every chart with one.
//
//   { type: 'radar', name: '2025', x: { categories: ['Speed', 'Power', 'Range'] },
//     y: [80, null, 72], fill: true, slot: 2, class: '' }
//
// The spokes are the categories, 3 to 12, clockwise from 12 o'clock in the
// order in which they first appear, on one scale for all of them: from 0 at
// the centre to a round number at the rim, or over y.domain, which a live
// chart needs so that its rim stays put. A value below the centre is
// missing, and the outline breaks there; one past the rim is drawn on it,
// and its text stays exact. fill washes the inside of an outline. Values
// take y.format, or y.unit.
//
// A row is a spoke, whose target is the wedge around it, under the outlines
// and their dots, so a row reads every series and a click on an outline
// names its own. A radar shares a chart with other radars alone.
import { catRows, catSeries, catTitle, describeValues, plural, seriesPhrase } from './catseries.mjs'
import { MINUS, num } from './common.mjs'
import { elementChart, noData, valueWriter, wrapLegend } from './elements.mjs'
import { holdRound, minMargins } from './margins.mjs'
import { at, sector, turn } from './ring.mjs'
import { thin } from './rows.mjs'
import { textWidth, truncate } from './textwidth.mjs'
import { fixedDomain, roundDomain, roundTicks } from './ticks.mjs'
import { number, xmlText } from './wire.mjs'

const F = 12 // the font size
const [MIN_SPOKES, MAX_SPOKES] = [3, 12]
const MAX_RADARS = 5 // the most outlines that can lie over each other
const TOP = 4 // px between the legend and the radar
const REACH = 8 // how far the wedges reach past the rim
const LABEL_GAP = 12 // from the rim to the spokes' names
const MIN_LABELED = 24 // the least radius of a radar with names
const RING_SPACING = 30 // px of the radius per ring
const DOT_R = 4
const SIDE = 1e-9 // a spoke less far off the middle than this stands in it
const PAINT = 'fill="currentColor" fill-opacity="0.7"'

/** planRadar lays a chart with a radar out: elementChart's plan, with its scale, { lo, hi, fixed (whether by y.domain), values (those drawn) }. */
export function planRadar(chart) {
  const { width = 640, height = 320 } = chart
  const data = check(chart)
  const { cats, series } = data
  const n = cats.length
  const write = valueWriter(chart)
  const legend = wrapLegend(series.map(({ name, cls }) => ({ name, cls, shape: 'line' })), width, height / 2)

  // The scale's values, but for the rim's rounding, whose steps depend on
  // the radius.
  const domain = fixedDomain(chart.y, 'y')
  const fixed = domain !== null
  let [lo, hi] = domain ?? [0, 0]
  const drawn = (v) => v !== null && v >= lo
  const values = series.flatMap((s) => s.ys.filter(drawn))
  if (!fixed) hi = values.reduce((a, v) => Math.max(a, v), 0)
  if (!(hi > lo) || (!fixed && hi < 1e-290)) hi = 1 // all zero, or nothing

  const turnOf = (i) => i / n
  const { rim, cx, cy, labeled, round } = place(cats, turnOf, width, legend.height + TOP, height, minMargins(chart))
  const ring = { cx, cy, ro: rim + REACH, ri: 0 }
  const count = Math.max(2, Math.round(rim / RING_SPACING))
  if (!fixed) hi = roundDomain(lo, hi, false, count)[1]
  const radius = (v) => rim * Math.max(0, Math.min(1, (v - lo) / (hi - lo)))
  const point = (i, r) => at(ring, turnOf(i), r)

  // The rings, thinned to values that do not touch. A 0 at the centre says
  // nothing.
  const text = (v) => (chart.y?.format ? String(chart.y.format(v)) : number(v).replace(/^-/, MINUS))
  const rings = thin(roundTicks(lo, hi, count).values.filter((v) => v !== 0 || lo !== 0)
    .map((v) => ({ r: radius(v), text: text(v), from: radius(v) - F / 2, to: radius(v) + F / 2 })), 2)

  const polygon = (r) => `<path d="${path(cats.map((_, i) => point(i, r)))}Z" fill="none"/>`
  const spoke = (_, i) => {
    const [x, y] = point(i, rim)
    return `<line class="hp-spoke" x1="${num(cx)}" y1="${num(cy)}" x2="${num(x)}" y2="${num(y)}"/>`
  }
  const half = 0.5 / n
  const box = [cx - ring.ro, cy - ring.ro, cx + ring.ro, cy + ring.ro]
  const plan = elementChart(chart, {
    cats,
    width,
    height,
    box,
    round,
    desc: describe(data, values, { lo, hi, drawn }, write),
    legend: legend.svg,
    groups: series.map((s, j) => ({
      name: s.name,
      keyInput: s.keyInput,
      cls: s.cls,
      draw: (key, rowKeys, rows) => outline(s, drawn, (i) => point(i, radius(s.ys[i])), [cx, cy]) + s.ys.map((v, i) => {
        if (!drawn(v)) return ''
        const [x, y] = point(i, radius(v))
        return `<circle class="hp-dot" cx="${num(x)}" cy="${num(y)}" r="${DOT_R}" fill="currentColor" stroke="#fff" stroke-width="2"><title>${xmlText(catTitle(rows[i], rows[i].v[j]))}</title></circle>`
      }).join(''),
    })),
    rows: catRows(data, drawn, write).map((row, i) => {
      const [x, y] = point(i, rim)
      return { ...row, x, y, d: sector(ring, turnOf(i) - half, turnOf(i) + half) }
    }),
    heads: series.map((s) => s.name),
    rowHeads: [chart.x?.label || 'Category'],
    grid: n ? [...rings.map((r) => r.r).filter((r) => r > 0 && r < rim), rim].map(polygon).join('') + cats.map(spoke).join('') : '',
    axes: axis('hp-axis-x', labeled ? names(cats, turnOf, { cx, cy, rim }, width) : '') +
      axis('hp-axis-y', labeled && n ? rings.filter((r) => r.text).map((r) => label('hp-tick hp-label', cx - 6, cy - r.r, 'end', r.text)).join('') : ''),
    labels: values.length ? '' : noData(box),
  })
  return { ...plan, scale: { lo, hi, fixed, values } }
}

// check checks the chart's marks, as Go's radar.build does, and returns
// catSeries'.
function check(chart) {
  const data = catSeries(chart, 'radar', 'a radar shares one only with other radars')
  if (data.series.length > MAX_RADARS) throw new RangeError(`render: ${data.series.length} radar series; at most ${MAX_RADARS} outlines can be told apart, so use small multiples`)
  if (chart.y?.log) throw new RangeError('render: a radar needs a linear y axis; a log axis has no zero for the centre')
  const n = data.cats.length
  if (n > 0 && (n < MIN_SPOKES || n > MAX_SPOKES)) throw new RangeError(`render: the chart has ${plural(n, 'spoke')}; a radar needs ${MIN_SPOKES} to ${MAX_SPOKES}`)
  return data
}

const sideOf = (dx) => (dx > SIDE ? 'start' : dx < -SIDE ? 'end' : 'middle')

/**
 * place returns the largest radar, on whole px, that fits under top with its
 * names, which ask for a quarter of the width each at most, and without them
 * where it would be too small, held to the least margins (holdRound):
 * { rim (its radius), cx, cy, labeled, round (holdRound's) }. None of it depends on the values, so that a live radar keeps its place.
 */
function place(cats, turnOf, width, top, height, margins) {
  const h = Math.max(height - top, 1)
  const widths = cats.map((c) => Math.min(textWidth(c, F), width / 4))
  // How far a radar of radius r reaches from its centre with its names, up,
  // down and to either side, and whether there is room for it.
  const reach = (r, labels) => {
    let [up, down, side] = [r + REACH, r + REACH, r + REACH]
    cats.forEach((c, i) => {
      if (!labels || c === '') return
      const [dx, dy] = turn(turnOf(i))
      const v = Math.abs(dy) * (r + LABEL_GAP + F / 2) + F / 2
      if (dy < 0) up = Math.max(up, v)
      else down = Math.max(down, v + F / 12) // a descender reaches lower
      if (sideOf(dx) !== 'middle') side = Math.max(side, Math.abs(dx) * (r + LABEL_GAP) + widths[i])
    })
    return { up, down, side, ok: side <= width / 2 && up + down <= h }
  }
  const fit = (labels) => {
    let [lo, hi] = [0, Math.trunc(Math.min(width, h) / 2) + 1] // lo fits, or is the least; hi does not
    while (hi - lo > 1) {
      const mid = Math.floor((lo + hi) / 2)
      if (reach(mid, labels).ok) lo = mid
      else hi = mid
    }
    return lo
  }
  let rim = fit(true)
  const labeled = rim >= MIN_LABELED
  if (!labeled) rim = Math.max(fit(false), 4)
  const { up, down } = reach(rim, labeled)
  const cy = Math.round(top + up + Math.max(h - up - down, 0) / 2)
  const room = (r) => {
    const { up, down, side } = reach(r - REACH, labeled && r - REACH >= MIN_LABELED)
    return [side - r, top + (up - r), width - (side - r), height - (down - r)]
  }
  const round = { r: rim + REACH, least: 4 + REACH, ratio: 1, room }
  const [cx, y0, ro] = holdRound(margins, width, height, round, Math.round(width / 2), cy - rim - REACH)
  rim = ro - REACH
  return { rim, labeled: labeled && rim >= MIN_LABELED, cx, cy: y0 + ro, round }
}

const path = (points) => points.map(([x, y], i) => `${i ? 'L' : 'M'}${num(x)},${num(y)}`).join('')
const axis = (cls, svg) => `<g class="hp-axis ${cls}" aria-hidden="true" pointer-events="none">${svg}</g>`
const label = (cls, x, y, anchor, s) => `<text class="${cls}" x="${num(x)}" y="${num(y)}" dy="0.32em" text-anchor="${anchor}" ${PAINT}>${xmlText(s)}</text>`

// names writes the spokes' names outside the rim, each on the side of its
// spoke and cut to the room between it and the chart's edge. One that meets
// another is left out.
function names(cats, turnOf, { cx, cy, rim }, width) {
  const placed = []
  return cats.map((c, i) => {
    if (c === '') return ''
    const [dx, dy] = turn(turnOf(i))
    const anchor = sideOf(dx)
    const x = anchor === 'middle' ? cx : cx + dx * (rim + LABEL_GAP)
    const y = cy + dy * (rim + LABEL_GAP + F / 2)
    const s = truncate(c, F, { start: width - x, end: x, middle: 2 * Math.min(cx, width - cx) }[anchor])
    const w = textWidth(s, F)
    const x0 = { start: x, end: x - w, middle: x - w / 2 }[anchor]
    const b = [x0 - 2, y - F / 2 - 1, x0 + w + 2, y + F / 2 + 1]
    if (placed.some((o) => b[0] < o[2] && o[0] < b[2] && b[1] < o[3] && o[1] < b[3])) return ''
    placed.push(b)
    return label('hp-tick', x, y, anchor, s)
  }).join('')
}

/**
 * outline draws a series' wash, when it has one, and its outline, both under
 * its dots. The outline is closed when no value is missing, by the same
 * commands for any values, so that CSS can move its corners along the
 * spokes; else it is an open line per run of neighbouring spokes with
 * values, and the wash goes from each to the centre. A value between two
 * missing ones is its dot alone. The wash lets the pointer through, or the
 * topmost would take every click inside it.
 */
function outline(s, drawn, point, centre) {
  const n = s.ys.length
  const start = s.ys.findIndex((_, i) => !drawn(s.ys[(i + n - 1) % n])) // the spoke after a missing value
  let [line, wash] = ['', '']
  if (start < 0) {
    line = wash = n ? `${path(s.ys.map((_, i) => point(i)))}Z` : ''
  } else {
    let run = []
    for (let k = 0; k <= n; k++) {
      const i = (start + k) % n
      if (k < n && drawn(s.ys[i])) {
        run.push(point(i))
        continue
      }
      if (run.length > 1) {
        line += path(run)
        wash += `${path([centre, ...run])}Z`
      }
      run = []
    }
  }
  return (wash && s.m.fill ? `<path class="hp-area" d="${wash}" fill="currentColor" fill-opacity="0.1" pointer-events="none"/>` : '') +
    (line && `<path class="hp-radar" d="${line}" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" stroke-linecap="round"/>`)
}

// describe writes "Radar chart with 2 series: 2025, 2026, over 5 spokes:
// Speed, …. Values 45 to 82, on one scale from 0 to 100 for every spoke. 1
// value missing."
function describe({ cats, series }, values, { lo, hi, drawn }, write) {
  const out = `Radar chart${seriesPhrase(series)}${cats.length ? `, over ${plural(cats.length, 'spoke')}: ${cats.join(', ')}` : ''}.`
  if (!values.length) return `${out} No data.`
  const past = values.filter((v) => v > hi).length
  const bad = series.reduce((a, s) => a + s.ys.filter((v) => !drawn(v)).length, 0)
  return `${out}${describeValues(values, write)}, on one scale from ${write.number(lo)} to ${write.value(hi)} for every spoke.` +
    (past ? ` ${plural(past, 'value')} past the rim.` : '') + (bad ? ` ${plural(bad, 'value')} missing.` : '')
}
