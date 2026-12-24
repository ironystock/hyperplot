// endlabels.mjs: the labels at the ends of a line over categories
// (endLabels), its name and its value beside its first point and its last,
// as Go's plot/endlabels.go places them. Lines over two categories, all
// with endLabels, are a slope chart:
//
//   { type: 'line', name: 'Ohio', x: { categories: ['2020', '2025'] }, y: [46, 58],
//     points: true, endLabels: true }
//
// The labels stand inside the plot: the categories give up the room they
// need. Those of a side move apart where they would meet, with a line back
// to their points, so that none is dropped.
import { countChanges } from './compare.mjs'
import { finite, num } from './common.mjs'
import { textWidth, truncate } from './textwidth.mjs'
import { xmlText } from './wire.mjs'

const F = 12 // the font size
const GAP = 8 // from a point to its label
const LEADER_ROOM = 14 // how much farther the labels of a side stand when one has moved
const LEADER_FROM = 2 // how far a label moves before it gets a line back

/** isSlope reports whether the series over cats are a slope chart. */
export const isSlope = (series, cats) => series.length > 0 && cats?.length === 2 && series.every((s) => s.type === 'line' && s.endLabels)

// endsOf returns the points of a line that are the leftmost and the
// rightmost on the axis, -1 without a value. index is a category's place.
function endsOf(s, index) {
  let [first, last] = [-1, -1]
  s.xs.forEach((c, i) => {
    if (!finite(s.hi[i])) return
    if (first < 0 || index.get(c) < index.get(s.xs[first])) first = i
    if (last < 0 || index.get(c) >= index.get(s.xs[last])) last = i
  })
  return [first, last]
}

/**
 * planEndLabels places the labels of the lines with endLabels on the plot
 * { L, R, T, B } with the y scale y. It returns { ends, [{ s, i (the point
 * it stands beside), left (of it), text, y (its middle), gap (from the point
 * to it), moved (with a line back) }], and l and r, the range left for the
 * categories }. index is each category's place, and fmt writes a value.
 */
export function planEndLabels(series, index, { L, R, T, B, y, fmt }) {
  const n = index.size
  const width = R - L
  const ends = []
  const need = [true, false].map((left) => {
    const labels = []
    for (const s of series) {
      if (!s.endLabels) continue
      const [first, last] = endsOf(s, index)
      if (first < 0) continue
      // One value has one label, on the side where it stands.
      if (first === last && left !== (n > 1 && index.get(s.xs[first]) === 0)) continue
      const i = left ? first : last
      const at = y.map(s.hi[i])
      if (at < T - 1 || at > B + 1) continue // outside a fixed domain
      labels.push({ s, i, left, y: at })
    }
    const gap = GAP + (spreadLabels(labels, T, B, F + 2) ? LEADER_ROOM : 0)
    let widest = 0
    for (const e of labels) {
      e.gap = gap
      e.text = endText(e.s.name, String(fmt(e.s.hi[e.i])), left, Math.max(width / 3 - gap, 0))
      widest = Math.max(widest, textWidth(e.text, F))
    }
    ends.push(...labels)
    return labels.length ? Math.min(widest + gap, width / 3) : 0
  })
  // The middle of the first band is half a step from the start of the range,
  // room that the labels use before the range gives way. With h that half
  // step, 2nh is what is left of the plot after each side gave up need - h,
  // or nothing.
  const give = (sum, sides) => (width - sum) / (2 * Math.max(n, 1) - sides)
  const [big, small] = [Math.max(...need), Math.min(...need)]
  let h = give(0, 0)
  if (big > h) {
    h = give(big, 1)
    if (small > h && n > 1) h = give(big + small, 2)
  }
  return { ends, l: L + Math.max(need[0] - h, 0), r: R - Math.max(need[1] - h, 0) }
}

/** endText is a label of at most max px: the value next to the point, and the name, cut first, on its far side. A cut name keeps three letters or is left out. */
export function endText(name, value, left, max) {
  const cut = truncate(name, F, Math.max(max - textWidth(` ${value}`, F), 0))
  const kept = cut !== name && [...cut].length < 4 ? '' : cut
  if (!kept || textWidth(`${kept} ${value}`, F) > max) return truncate(value, F, max)
  return left ? `${kept} ${value}` : `${value} ${kept}`
}

/**
 * spreadLabels moves the labels of one side, each { y }, apart, so that
 * their middles are gap px from one another and between top and bottom: once
 * down and once up, in the order of their points, and of the marks where two
 * are level. Without room for that they share what there is. It marks those
 * that moved and reports whether any did.
 */
export function spreadLabels(labels, top, bottom, gap) {
  const order = [...labels].sort((a, b) => a.y - b.y)
  const from = order.map((e) => e.y)
  const n = order.length
  if (n > 1) gap = Math.min(gap, (bottom - top) / (n - 1))
  let at = top
  for (const e of order) {
    e.y = Math.max(e.y, at)
    at = e.y + gap
  }
  at = bottom
  for (let i = n - 1; i >= 0; i--) {
    const e = order[i]
    e.y = Math.min(e.y, at)
    at = e.y - gap
    e.moved = Math.abs(e.y - from[i]) > LEADER_FROM
  }
  return order.some((e) => e.moved)
}

const startOf = (e) => e.s.px[e.i] + (e.left ? -e.gap : e.gap)

/** endLabelBox is the box [x0, y0, x1, y1] of a label, which dot labels keep clear of. */
export function endLabelBox(e) {
  const [x, w] = [startOf(e), textWidth(e.text, F)]
  const x0 = e.left ? x - w : x
  return [x0, e.y - F / 2, x0 + w, e.y + F / 2]
}

/** endLabelsSvg draws the labels, and after them the lines of those that moved, so that a morph, which matches both by position, keeps each label its own. */
export const endLabelsSvg = (ends) => ends.map((e) => `<text class="hp-label hp-end-label" x="${num(startOf(e))}" y="${num(e.y)}" dy="0.32em" text-anchor="${e.left ? 'end' : 'start'}" fill="currentColor" fill-opacity="0.7">${xmlText(e.text)}</text>`).join('') +
  ends.filter((e) => e.moved).map((e) => {
    const dir = e.left ? -1 : 1
    // From just outside the point to just short of the label.
    return `<path class="hp-leader" d="M${num(e.s.px[e.i] + dir * (GAP - 2))},${num(e.s.pyHi[e.i])}L${num(startOf(e) - dir * 3)},${num(e.y)}" fill="none" stroke="currentColor" stroke-opacity="0.4"/>`
  }).join('')

/** describeSlope says how many of a slope chart's lines rose and fell, and how many lack an end: " of 3 series from 2020 to 2025: 2 rose, 1 fell." y is the sentence on the y axis, and none what is said instead of a chart without data. */
export function describeSlope(series, { cats, index }, y, none) {
  const ends = series.map((s) => endsOf(s, index).map((i, k, e) => (e[0] === e[1] ? null : s.hi[i])))
  const whole = ends.filter(([a]) => a !== null)
  const list = countChanges(whole, [(n) => `${n} rose`, (n) => `${n} fell`, (n) => `${n} stayed the same`])
  const out = ` of ${series.length === 1 ? series[0].name : `${series.length} series`} from ${cats[0]} to ${cats[1]}${list && `: ${list}`}.`
  if (!series.some((s) => s.at.size)) return `${out}${none}`
  const gaps = series.length - whole.length
  return `${out}${gaps ? ` ${gaps} ${gaps === 1 ? 'lacks' : 'lack'} a value.` : ''} ${y}`
}
