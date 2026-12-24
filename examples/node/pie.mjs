// pie.mjs: draws a pie or a donut, and its table: a chart in hover mode
// "el" (spec §3.5.1), whose parts are elements rather than points on axes.
// render() hands it every chart that has a pie, as Go's planEl does.
//
//   { type: 'pie', name: 'Visits', x: { categories: ['Search', 'Direct', 'Other'] },
//     y: [50, 25, 25], other: 'Other', hole: 0.6, slots: [1, 2, 3], noLabels: false, class: '' }
//
// Slices run clockwise from 12 o'clock in the order of x, with other, the
// rest of the whole, last and in neutral ink. hole, 0 to 0.9 of the
// radius, makes a donut. Each slice is a series group with one target, a
// path.hp-slice with data-hp-i, the index of its row; one of 0%, which has
// no path, keeps its row, its anchor and its label. A slice whose size is
// missing or negative is counted by the description and has the missing
// form in the table. Values take y.format, or y.unit. Labels stand around
// the pie, or, when two would touch, in a column on each side with leader
// lines; none is dropped, so a chart too short for them is an error. The
// chart is never hp-anim, whatever animate says: neither CSS nor the tween
// companion can interpolate an arc (spec §6.8.4).
//
// A pie is drawn alone, at most six slices, three with noLabels; more, a
// category twice, an other that is not one, columns that disagree and a
// hole out of range throw, as in Go.
import { assignSlots, authorClass, cell, DASH, finite, FONT, markName, num, plainNumber, round2, th, validSize, valueNumber } from './common.mjs'
import { textWidth, truncate } from './textwidth.mjs'
import { joinParts, keys, number, tipsJson, wireText, xmlAttr, xmlText } from './wire.mjs'

const F = 12 // the font size
const MAX_SLICES = 6 // more cannot be told apart around a ring
const MAX_UNLABELLED = 3 // more would be told apart by colour alone
const MAX_HOLE = 0.9
const REACH = 8 // px from the rim to a label, and to a 0% slice's anchor
const COLUMN = 16 // px from the rim to a column of labels
const LEADER_GAP = 3 // between a leader and its label
const MAX_LABEL = 160 // the widest a label is drawn
const CLIP_PAD = 6
const ROW = F + 6 // the height of a legend row
const PART_LABELS = ['', 'Share'] // a value's parts: the size, then its share

/** renderPie returns {svg, table} for a chart with a pie, as render() does. */
export function renderPie(chart) {
  const { id, title = '', width = 640, height = 320 } = chart
  const { slices, name, foot, bad, m } = plan(chart, height)
  const i0 = xmlAttr(id)

  // The legend, one key per slice, wraps. Where its rows would take the
  // room the labels need, or half the chart, its names are cut short, and
  // where they still would it is left out.
  const labelled = !m.noLabels
  const minHeight = labelled ? slices.length * (F + 2) : 0
  const longest = Math.max(40, Math.min(200, width - 24))
  const legend = slices.length > 1 && [longest, Math.min(longest, 60)].map((max) => layoutLegend(slices, width, max))
    .find((l) => l.rows * ROW <= height - Math.max(height / 2, minHeight))
  const box = layout(slices, m, width, height, legend ? legend.rows * ROW : 0, labelled)
  const { cx, cy, ro, ri } = box
  const reach = ro + REACH
  const [L, T, R, B] = [cx - reach, cy - reach, cx + reach, cy + reach]
  const empty = foot === null

  const rows = slices.map((s) => ({ t: s.name, k: s.category, v: [[s.slot, name, joinParts(s.parts.map((v, j) => [PART_LABELS[j], v]))]] }))
  const ids = keys(slices.map((s) => s.category)) // a slice and its table row share {rowKey}
  const groups = keys(slices.map((s) => s.keyInput))
  const text = (cls, x, y, anchor, t) => `<text class="hp-label ${cls}" x="${num(x)}" y="${num(y)}" dy="0.32em" text-anchor="${anchor}" fill="currentColor" fill-opacity="0.7">${xmlText(t)}</text>`

  const out = [
    `<svg xmlns="http://www.w3.org/2000/svg" id="${i0}" class="hp" viewBox="0 0 ${number(width)} ${number(height)}" ` +
      `width="${number(width)}" height="${number(height)}" role="img" aria-labelledby="${i0}-title" aria-describedby="${i0}-desc" tabindex="0" ` +
      `data-hp="1" data-hp-plot="${num(L)} ${num(T)} ${num(R)} ${num(B)}" font-family="${FONT}" font-size="${F}">`,
    `<title id="${i0}-title">${xmlText(title)}</title>`,
    `<desc id="${i0}-desc">${xmlText(describe(slices, m, name, foot, bad))}</desc>`,
    `<defs><clipPath id="${i0}-clip"><rect x="${num(L - CLIP_PAD)}" y="${num(T - CLIP_PAD)}" width="${num(R - L + 2 * CLIP_PAD)}" height="${num(B - T + 2 * CLIP_PAD)}"/></clipPath></defs>`,
  ]
  if (legend) out.push(`<g class="hp-legend" aria-hidden="true">${legend.svg}</g>`)
  // Without data, the rims the slices would have.
  const rims = empty ? [ro, ri].filter((r) => r > 0).map((r) => `<circle cx="${num(cx)}" cy="${num(cy)}" r="${num(r)}" fill="none"/>`) : []
  out.push(`<g class="hp-grid" aria-hidden="true" stroke="currentColor" stroke-opacity="0.12">${rims.join('')}</g>`)
  out.push(`<g class="hp-marks" clip-path="url(#${i0}-clip)">` + slices.map((s, i) => {
    const target = s.d && `<path id="${i0}-e-${ids[i]}" class="hp-slice" data-hp-i="${i}" d="${s.d}" fill="currentColor" stroke="#fff" stroke-width="2">` +
      `<title>${xmlText(reading(rows[i]))}</title></path>`
    return `<g id="${i0}-s-${groups[i]}" class="hp-series hp-s${s.slot}${s.cls}" data-hp-series="${xmlAttr(s.name)}">${target}</g>`
  }).join('') + '</g>')
  // The labels let the pointer through to a slice under one.
  const labels = labelled ? placeLabels(slices, box, height) : []
  out.push('<g class="hp-labels" pointer-events="none" aria-hidden="true">' +
    labels.filter((l) => l.leader).map((l) => `<path class="hp-leader" d="${l.leader}" fill="none" stroke="currentColor" stroke-opacity="0.4"/>`).join('') +
    labels.map((l) => text('hp-slice-label', l.x, l.y, l.side > 0 ? 'start' : 'end', l.text)).join('') +
    (empty ? text('hp-empty', cx, cy, 'middle', 'No data') : '') + '</g>')
  const tips = { mode: 'el', pts: slices.map((s) => s.anchor), rows }
  out.push(`<g class="hp-hover" aria-hidden="true"><metadata class="hp-tips">${tipsJson(tips)}</metadata></g></svg>`)

  const partHeads = PART_LABELS.map((l) => `<th scope="col" data-hp-part="${l}">${xmlText(l || name || 'Value')}</th>`).join('')
  const table = `<table class="hp-table" id="${i0}-table"><caption>${xmlText(title)}</caption>` +
    `<thead><tr>${th(chart.x?.label || 'Category')}${partHeads}</tr></thead><tbody>` +
    slices.map((s, i) => `<tr id="${i0}-r-${ids[i]}"><th scope="row">${xmlText(s.name)}</th>${s.parts.map((v) => cell(v ?? DASH)).join('')}</tr>`).join('') +
    '</tbody>' + (foot ? `<tfoot><tr><th scope="row">Total</th>${foot.map((v) => cell(v ?? DASH)).join('')}</tr></tfoot>` : '') + '</table>'
  return { svg: out.join(''), table }
}

// plan checks the chart's one mark, as Go's pie.build does, and returns
// its slices in drawing order: { category, name, keyInput, slot, cls (its
// classes after hp-sN, with a leading space), from, to (in turns, clockwise
// from 12 o'clock), share (null when unknown), parts (the size and the
// share, null where missing) }; the total's parts (foot, null without
// data) and how many slices have no size (bad).
function plan(chart, height) {
  const marks = chart.marks
  const mi = marks.findIndex((mark) => mark.type === 'pie')
  const m = marks[mi]
  if (marks.length > 1) {
    const other = mi === 0 ? 1 : mi
    throw new RangeError(`render: ${markName(marks[other], other)} cannot share a chart with ${markName(marks[0], 0)}: a pie is drawn alone`)
  }
  const fail = (msg) => new RangeError(`render: ${markName(m, mi)}: ${msg}`)
  if (!m.x?.categories) throw fail('a pie needs x categories')
  const css = authorClass(m, mi)
  const cats = m.x.categories.map((c) => wireText(c ?? ''))
  const ys = m.y ?? []
  const n = cats.length
  const hole = m.hole ?? 0
  const other = wireText(m.other ?? '')
  if (ys.length !== n) throw fail(`x has ${n} values but y has ${ys.length}`)
  if (m.slots != null && m.slots.length !== n) throw fail(`slots has ${m.slots.length} values but x has ${n}`)
  if (!(finite(hole) && hole >= 0 && hole <= MAX_HOLE)) throw fail(`hole ${hole} is outside 0 to ${MAX_HOLE}`)
  const twice = cats.find((c, i) => cats.indexOf(c) !== i)
  if (twice !== undefined) throw fail(`category ${JSON.stringify(twice)} appears more than once`)
  if (other && n && !cats.includes(other)) throw fail(`other ${JSON.stringify(other)} is not a category`)
  if (n > MAX_SLICES) throw fail(`${n} slices; at most ${MAX_SLICES}, other included, can be told apart around a ring`)
  if (m.noLabels && n > MAX_UNLABELLED) throw fail(`noLabels needs at most ${MAX_UNLABELLED} slices, other included; ${n} would be told apart by colour alone`)
  const least = n * (F + 2)
  if (!m.noLabels && height < least) throw fail(`height ${height} is too small for ${n} slice labels; at least ${least}`)

  const order = cats.map((_, i) => i).filter((i) => !other || cats[i] !== other)
  if (order.length < n) order.push(cats.indexOf(other))
  const slots = assignSlots(order.map((i) => ({ pin: m.slots?.[i] })))
  const unit = chart.y?.unit ?? ''
  const size = (v) => {
    const t = chart.y?.format ? chart.y.format(v) : valueNumber(v) + unit
    return t === DASH ? null : t // a formatter's dash is no value
  }
  const total = order.reduce((a, i) => a + (validSize(ys[i]) ? ys[i] : 0), 0)
  let sum = 0
  let bad = 0
  const slices = order.map((i, g) => {
    const from = total > 0 ? sum / total : 0
    const s = {
      category: cats[i],
      name: cats[i] || `Series ${g + 1}`,
      keyInput: cats[i] || `#${g}`,
      slot: slots[g],
      cls: [other && cats[i] === other ? ' hp-neutral' : '', css && ` ${css}`].join(''),
      from,
      to: from,
      share: null,
      parts: [null, null],
    }
    if (!validSize(ys[i])) {
      bad++
      return s
    }
    s.parts[0] = size(ys[i])
    if (total > 0) {
      sum += ys[i]
      s.to = sum / total // exactly 1 after the last: the same sum
      s.share = s.parts[1] = shareText(ys[i] / total)
    }
    return s
  })
  return { slices, m: { ...m, hole }, name: wireText(m.name || chart.y?.label || ''), foot: total > 0 ? [size(total), '100%'] : null, bad }
}

/**
 * shareText writes a share from 0 to 1 as a percentage with at most one
 * decimal. One that is not quite nothing or everything never reads as if it
 * were: "<0.1%", ">99.9%".
 */
export function shareText(v) {
  const pct = Math.round(v * 1000) / 10
  if (v > 0 && pct === 0) return '<0.1%'
  if (v < 1 && pct === 100) return '>99.9%'
  return `${plainNumber(pct)}%`
}

// reading is what a row says, as the client announces it and a target's
// title must (spec §3.7): "Search: Visits 50; Share 50%".
function reading({ t, v: [[, name, value]] }) {
  const said = value === DASH ? 'no data' : value
  return `${t}: ${name ? `${name} ` : ''}${said}`
}

// describe names the slices with their shares and sizes, the total, and
// how many slices have no data, as Go's does.
function describe(slices, m, name, foot, bad) {
  const say = (s) => s.name + (s.share === null ? '' : ` ${s.share}${s.parts[0] ? ` (${s.parts[0]})` : ''}`)
  const count = (n) => `${n} ${n === 1 ? 'slice' : 'slices'}`
  let out = `${m.hole > 0 ? 'Donut' : 'Pie'} chart${name ? ` of ${name}` : ''}`
  if (slices.length) out += ` with ${count(slices.length)}: ${slices.map(say).join(', ')}`
  out += '.'
  if (!foot) return `${out} No data.`
  if (foot[0]) out += ` Total ${foot[0]}.`
  return bad ? `${out} ${count(bad)} with no data.` : out
}

// layoutLegend returns the legend's items and how many rows they take:
// they wrap to the chart's width, each name at most max px wide.
function layoutLegend(slices, width, max) {
  let [x, row] = [0, 0]
  const svg = slices.map((s) => {
    const label = truncate(s.name, F, max)
    const w = 16 + textWidth(label, F)
    if (x > 0 && x + w > width) [x, row] = [0, row + 1]
    const y = row * ROW + ROW / 2
    const item = '<g class="hp-legend-item">' + (label === s.name ? '' : `<title>${xmlText(s.name)}</title>`) +
      `<rect class="hp-key hp-s${s.slot}${s.cls}" x="${num(x)}" y="${num(y - 5)}" width="10" height="10" rx="2" fill="currentColor"/>` +
      `<text class="hp-legend-label" x="${num(x + 16)}" y="${num(y)}" dy="0.32em" fill="currentColor" fill-opacity="0.7">${xmlText(label)}</text></g>`
    x += w + 16
    return item
  }).join('')
  return { svg, rows: row + 1 }
}

// turn returns the unit vector at t turns clockwise from 12 o'clock, y
// down, exact at quarter turns so that a half or a quarter has clean edges.
function turn(t) {
  const q = t * 4
  if (Number.isInteger(q)) return [[0, -1], [1, 0], [0, 1], [-1, 0]][q % 4]
  return [Math.sin(2 * Math.PI * t), -Math.cos(2 * Math.PI * t)]
}

// at returns the point at t turns and radius r, as it is written.
const at = ({ cx, cy }, t, r) => {
  const [dx, dy] = turn(t)
  return [round2(cx + r * dx), round2(cy + r * dy)]
}

const roomFor = (label, shareW) => Math.max(label - shareW, 0)

// layout fits the pie between its labels below top, sets each slice's
// path (d, '' when too thin to draw) and anchor, and returns { cx, cy, ro,
// ri, top, width }. The radius depends on the chart's size and on the
// categories' names, never on the sizes, so a live pie keeps its place. An
// anchor is the middle of its slice, or, for one that is not drawn, past
// the rim, off every slice, so that the pointer can reach its row.
function layout(slices, m, width, height, top, labelled) {
  const h = height - top
  let r = h / 2 - REACH
  if (!labelled) {
    r = Math.min(r, width / 2 - REACH)
  } else if (slices.length) {
    r -= F // half a label above the rim, and room to breathe
    // Room for names only down to two fifths of the width.
    const labelW = Math.min(MAX_LABEL, Math.max(width / 2 - COLUMN - Math.min(r, width / 5), 40))
    const shareW = textWidth(' >99.9%', F) // the widest a share can be
    const widest = Math.max(...slices.map((s) => shareW + textWidth(truncate(s.name, F, roomFor(labelW, shareW)), F)))
    r = Math.min(r, width / 2 - COLUMN - widest)
  }
  const ro = Math.max(Math.floor(r), 4)
  const box = { cx: Math.round(width / 2), cy: Math.round((top + height) / 2), ro, ri: round2(ro * m.hole), top, width }
  for (const s of slices) {
    s.d = sector(box, s.from, s.to)
    s.anchor = at(box, (s.from + s.to) / 2, s.d ? (ro + box.ri) / 2 : ro + REACH)
  }
  return box
}

// sector returns the path of the slice from a to b turns, or '' when it is
// too thin to draw: its ends, as written, coincide. An arc that ends where
// it starts is not drawn, so a whole circle is two halves, and a donut's
// hole the same the other way round.
function sector(box, a, b) {
  const { cx, cy, ro, ri } = box
  const pt = ([x, y]) => `${num(x)},${num(y)}`
  const arc = (r, large, sweep, end) => `A${num(r)},${num(r)},0,${large ? 1 : 0},${sweep},${pt(end)}`
  const circle = (r, sweep) => `M${pt([cx, cy - r])}${arc(r, false, sweep, [cx, cy + r])}${arc(r, false, sweep, [cx, cy - r])}Z`
  const hole = ri > 0 ? circle(ri, 0) : ''
  const same = (p, q) => p[0] === q[0] && p[1] === q[1]
  const [p0, p1] = [at(box, a, ro), at(box, b, ro)]
  if (same(p0, p1)) return b - a < 0.5 ? '' : circle(ro, 1) + hole
  const large = b - a > 0.5
  if (ri === 0) return `M${pt([cx, cy])}L${pt(p0)}${arc(ro, large, 1, p1)}Z`
  const [p2, p3] = [at(box, b, ri), at(box, a, ri)]
  // All but a sliver, whose ends coincide on the hole's smaller circle
  // though not on the rim.
  if (large && same(p2, p3)) return `M${pt(p0)}${arc(ro, large, 1, p1)}Z${hole}`
  return `M${pt(p0)}${arc(ro, large, 1, p1)}L${pt(p2)}${arc(ri, large, 0, p3)}Z`
}

// placeLabels places the label of every slice that has a share, its name
// and share: around the pie, each at its slice's middle, or, when any two
// would touch, all in a column on each side, joined by leader lines.
function placeLabels(slices, box, height) {
  const { cx, ro, top, width } = box
  // A label's name is cut only where it would leave the chart or pass
  // MAX_LABEL (half a unit more: the centre is rounded to a whole one).
  const label = (s, x, side) => {
    const share = ` ${s.share}`
    const room = Math.min((side > 0 ? width - x : x) + 0.5, MAX_LABEL)
    return truncate(s.name, F, roomFor(room, textWidth(share, F))) + share
  }
  const labels = slices.filter((s) => s.share !== null).map((s) => {
    const mid = (s.from + s.to) / 2
    const [x, y] = at(box, mid, ro + REACH)
    const side = mid > 0.5 ? -1 : 1
    return { s, mid, x, y, side, text: label(s, x, side) }
  })
  const boxes = labels.map((l) => {
    const w = textWidth(l.text, F)
    return [labelLeft(l, w), l.y - F / 2 - 1, labelLeft(l, w) + w, l.y + F / 2 + 1]
  })
  const touch = boxes.some((a, i) => boxes.slice(0, i).some((b) => a[0] < b[2] && b[0] < a[2] && a[1] < b[3] && b[1] < a[3]))
  if (!touch) return labels
  const step = F + 2
  for (const side of [1, -1]) {
    const col = labels.filter((l) => l.side === side).sort((a, b) => a.y - b.y)
    // Down, each clear of the one above, then up from the bottom: the
    // column fits, as plan checked.
    let lo = top + step / 2
    for (const l of col) {
      l.y = Math.max(l.y, lo)
      lo = l.y + step
    }
    let hi = height - step / 2
    for (const l of col.toReversed()) {
      l.y = round2(Math.min(l.y, hi))
      hi = l.y - step
    }
    for (const l of col) {
      l.x = cx + side * (ro + COLUMN)
      l.text = label(l.s, l.x, side)
      l.leader = `M${at(box, l.mid, ro + 2).map(num).join(',')}L${num(l.x - side * LEADER_GAP)},${num(l.y)}`
    }
  }
  return labels
}

// labelLeft is the left edge of a label w px wide that runs from its x to its side.
const labelLeft = (l, w) => (l.side > 0 ? l.x : l.x - w)
