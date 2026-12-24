// gauge.mjs: draws a gauge, one value on a scale over the top half of a
// ring, and its table: a chart in hover mode "el" (spec §3.5.1), as Go's
// plot/gauge.go draws it. render() hands it every chart with one.
//
//   { type: 'gauge', name: 'CPU', value: 72, min: 0, max: 100, target: 80,
//     ranges: [{ to: 50, label: 'OK' }, { to: 80, label: 'Busy' }, { to: 100, label: 'Hot' }],
//     slot: 2, class: '' }
//
// value and target are null where there is none; a target outside the scale
// is read, but not drawn. The value stands in the middle in large type, over
// the name of the range it falls in, between the ends of the scale, so the
// arc is never the only place that says it. min is 0 unless set, max has to
// be set, and every range (ranges.mjs) ends above min and at most at max.
// Values take y.format, or y.unit; y.label names the gauge when name is
// empty.
//
// A gauge is one series with one row, whose target is the whole arc. It is
// drawn alone, and the chart is never hp-anim: neither CSS nor the tween
// companion can interpolate an arc (spec §6.8.4).
import { assignSlots, authorClass, finite, markName, num, round2 } from './common.mjs'
import { elementChart, noData, valueWriter, wrapLegend } from './elements.mjs'
import { holdRound, minMargins } from './margins.mjs'
import { boundsText, checkRanges, rangeAt, rangeClass, rangeKeys, rangeText, RANGE_OPACITY, TARGET_KEY } from './ranges.mjs'
import { at, sector } from './ring.mjs'
import { BAND_PAINT } from './rows.mjs'
import { textWidth, truncate } from './textwidth.mjs'
import { wireText, xmlAttr, xmlText } from './wire.mjs'

const F = 12 // the font size
const FROM = 0.75 // where the scale starts, in turns; it runs over half a turn
const REACH = 3 // px around the arc, for the target's line
const BOLD = 1.1 // the width of bold text, of the plain text's
const TEXT = 'dy="0.32em" text-anchor="middle"'

/** planGauge lays a chart with a gauge out: elementChart's plan. */
export function planGauge(chart) {
  const { id, width = 640, height = 320 } = chart
  const { m, css, ranges } = check(chart)
  const [slot] = assignSlots([{ pin: m.slot }])
  const write = valueWriter(chart)
  const own = wireText(m.name || chart.y?.label || '')
  const name = own || 'Series 1'
  const { value, target, min, max } = m
  const [known, targeted] = [finite(value), finite(target)]
  const targetDrawn = targeted && target >= min && target <= max
  const scale = `${write.value(min)} to ${write.value(max)}`

  // The name of the value's range. A column, and a part, for the target and
  // the range only when the gauge has any.
  const range = !known || !ranges ? null : value < min ? 'below the scale' : value > max ? 'above the scale' : rangeText(ranges, rangeAt(ranges, value), min, write)
  const text = known ? write.part(value) : null
  const columns = [['', text], ['Target', targeted ? write.part(target) : null], ['Range', range], ['Scale', scale]]
    .filter(([l]) => (l !== 'Target' || targeted) && (l !== 'Range' || ranges))
    .map(([l, part]) => [l, known ? part : null])

  // The arc over a row of text. Its size depends on the chart's alone, so a
  // live gauge keeps its place.
  const keys = [{ name, cls: `hp-s${slot}${css && ` ${css}`}` }, ...(targetDrawn ? [TARGET_KEY] : []), ...rangeKeys(ranges)]
  const legend = wrapLegend(keys, width, height / 2)
  const h = height - legend.height
  const most = Math.max(Math.floor(Math.min(h - (F + 8), width / 2) - REACH), 4)
  const middle = Math.round(legend.height + (h - (F + 8) - most + REACH) / 2 + most)
  const round = { r: most, least: 4, ratio: 0.5, room: () => [REACH, legend.height + REACH, width - REACH, height - (F + 8)] }
  const [cx, top, ro] = holdRound(minMargins(chart), width, height, round, Math.round(width / 2), middle - most)
  const ring = { cx, cy: top + ro, ro, ri: ro - Math.max(Math.round(ro / 4), 3) }
  const turnOf = (v) => FROM + Math.max(0, Math.min(1, (v - min) / (max - min))) / 2
  const [x, y] = at(ring, turnOf(known ? value : min), (ro + ring.ri) / 2)
  const box = [ring.cx - ro, ring.cy - ro, ring.cx + ro, ring.cy]

  return elementChart({ ...chart, animate: false }, {
    width,
    height,
    box,
    round,
    desc: describe({ m, name, text, known, targeted, range, ranges, scale, write }),
    legend: legend.svg,
    groups: [{ name, keyInput: own || '#0', cls: keys[0].cls, over: (key, rowKeys) => draw(ring, turnOf, m, ranges, { known, targetDrawn }, `${xmlAttr(id)}-t-${key}-${rowKeys[0]}`) }],
    rows: [{ t: name, k: name, slot, name: '', parts: columns.map(([, v]) => v), x, y, group: 0, d: sector(ring, FROM, FROM + 0.5), cls: 'hp-hit', paint: BAND_PAINT }],
    partLabels: columns.map(([l]) => l),
    valueHead: 'Value',
    rowHeads: ['Name'],
    labels: labels(ring, m, width, write, text, range) + (known ? '' : noData(box)),
  })
}

// check checks the chart's one mark, as Go's gauge.build does.
function check(chart) {
  const marks = chart.marks
  const mi = marks.findIndex((mark) => mark.type === 'gauge')
  const m = { ...marks[mi], min: marks[mi].min ?? 0, max: marks[mi].max ?? 0 }
  if (marks.length > 1) {
    const other = Math.max(mi, 1)
    throw new RangeError(`render: ${markName(marks[other], other)} cannot share a chart with ${markName(marks[0], 0)}: a gauge is drawn alone`)
  }
  const fail = (msg) => new RangeError(`render: ${markName(m, mi)}: ${msg}`)
  const css = authorClass(m, mi)
  if (!finite(m.min) || !finite(m.max)) throw fail('min and max must be finite')
  if (m.min >= m.max) throw fail(`min ${m.min} is not less than max ${m.max}`)
  const ranges = checkRanges(m.ranges, fail)
  ranges?.forEach(({ to }, i) => {
    if (to <= m.min || to > m.max) throw fail(`range ${i + 1} ends at ${to}, outside the scale from ${m.min} to ${m.max}`)
  })
  return { m, css, ranges }
}

// draw writes what is seen of the arc over its target, which stays the one
// under the pointer: the scale, its ranges and the lines that end them, the
// value and the target.
function draw(ring, turnOf, { value, target, min }, ranges, { known, targetDrawn }, targetId) {
  const path = (cls, d, paint, id = '') => (d ? `<path${id} class="${cls}" d="${d}" pointer-events="none" ${paint}/>` : '')
  const shade = (o) => `fill="currentColor" fill-opacity="${o}"`
  const line = (v, reach) => `M${at(ring, turnOf(v), ring.ri - reach).map(num).join(',')}L${at(ring, turnOf(v), ring.ro + reach).map(num).join(',')}`
  // The track is what no range covers: under one it would darken the shade.
  const start = ranges ? ranges.at(-1).to : min
  let out = path('hp-gauge-track', sector(ring, turnOf(start), FROM + 0.5), shade(ranges ? '0.04' : '0.1'))
  ranges?.forEach((r, i) => {
    out += path(rangeClass(i), sector(ring, turnOf(i > 0 ? ranges[i - 1].to : min), turnOf(r.to)), shade(RANGE_OPACITY[ranges.length][i]))
  })
  out += path('hp-range-edge', (ranges ?? []).map((r) => line(r.to, 0)).join(''), 'fill="none" stroke="currentColor" stroke-opacity="0.7"')
  if (known) {
    const [mid, half] = [(ring.ro + ring.ri) / 2, (ring.ro - ring.ri) / 4]
    out += path('hp-gauge-value', sector({ ...ring, ro: round2(mid + half), ri: round2(mid - half) }, FROM, turnOf(value)), 'fill="currentColor"')
  }
  if (targetDrawn) out += path('hp-target', line(target, 2), 'fill="none" stroke="currentColor" stroke-width="3"', ` id="${targetId}"`)
  return out
}

// labels writes the value inside the arc, and under it the ends of the
// scale with the name of the value's range between them.
function labels({ cx, cy, ro, ri }, { min, max }, width, write, text, range) {
  const textY = cy + 4 + F / 2
  const ink = (s, y, more = '') => `<text class="hp-label hp-gauge-label" x="${num(cx)}" y="${num(y)}" fill="currentColor" ${TEXT}${more}>${xmlText(s)}</text>`
  let out = ''
  let free = Infinity // from the centre to the nearer end's label
  for (const [v, side] of [[min, -1], [max, 1]]) {
    const end = write.part(v)
    if (end === null) continue
    const s = truncate(end, F, width / 2 - 2)
    const half = textWidth(s, F) / 2
    const x = Math.max(half, Math.min(width - half, cx + side * Math.max((ro + ri) / 2, half + 1)))
    out += `<text class="hp-label" x="${num(x)}" y="${num(textY)}" ${TEXT} fill="currentColor" fill-opacity="0.7">${xmlText(s)}</text>`
    free = Math.min(free, Math.abs(x - cx) - half)
  }
  const room = 2 * (Math.min(free, width / 2) - 6)
  if (range !== null && room >= 2 * F) out += ink(truncate(range, F, room), textY)
  if (text === null) return out
  // Twice the text size, or what fits in the hole, but never less than the
  // text size, and cut only where the chart ends.
  let size = 2 * F
  const hole = 2 * Math.sqrt(Math.max(ri * ri - size * size, 0)) - 8
  const w = textWidth(text, size * BOLD)
  if (w > hole) size = Math.max(Math.floor((size * hole) / w), F)
  return out + ink(truncate(text, size * BOLD, width), cy - Math.round(size * 0.6), ` font-weight="600"${size === F ? '' : ` font-size="${size}"`}`)
}

// describe writes "Gauge: CPU 72% on a scale of 0% to 100%. Target 80%.
// Range: Good (50–80%)."
function describe({ m, name, text, known, targeted, range, ranges, scale, write }) {
  let out = `Gauge: ${name}${text === null ? '' : ` ${text}`} on a scale of ${scale}.${known ? '' : ' No data.'}`
  if (targeted) out += ` Target ${write.value(m.target)}.`
  if (range === null) return out
  const i = rangeAt(ranges, m.value)
  const bounds = m.value >= m.min && ranges[i]?.label ? ` (${boundsText(i > 0 ? ranges[i - 1].to : m.min, ranges[i].to, write)})` : ''
  return `${out} Range: ${range}${bounds}.`
}
