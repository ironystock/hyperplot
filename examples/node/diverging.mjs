// diverging.mjs: draws diverging bars, the levels of a scale such as a
// survey's answers, stacked away from a centre line, as Go's
// plot/diverging.go does. Two to eight marks over the same categories, from
// the most negative level to the most positive, make a chart:
//
//   { type: 'diverging', name: 'Disagree', x: { categories: ['Service', 'Prices'] }, y: [12, 28] },
//   { type: 'diverging', name: 'Neutral', x: …, y: [15, null], neutral: true },
//   { type: 'diverging', name: 'Agree', x: …, y: [40, 22] }
//
// The first half stacks below (left of) the centre line and the second half
// above (right of) it. With an odd count the middle mark sets neutral: it
// stands centred on the line, in neutral ink, and takes the colour slot
// after all others. Values are magnitudes, drawn as given, and one below
// zero is missing. The axis is labelled with magnitudes on both sides and
// reaches as far on one side as on the other, unless y.domain is set, in
// whose signed scale the lower (left) side is negative, as in a rule's.
//
// A diverging bar is a data mark on category bands, and render.mjs runs its
// stages for it, upright or, with the chart's horizontal, in rows.
import { acrossCats, checkGroup } from './compare.mjs'
import { finite, num, SHARED } from './common.mjs'
import { BAR_GAP, sideBySide } from './rows.mjs'
import { xmlAttr, xmlText } from './wire.mjs'

const BAR_RADIUS = 4 // of a bar's two corners at its data end

/** checkDivergings checks the diverging bars of a chart (checkGroup), and which of them is neutral. */
export function checkDivergings(series) {
  const group = checkGroup(series, 'diverging')
  const n = group.length
  if (!n) return
  const fail = (s, msg) => new RangeError(`render: mark ${s.mark} (diverging): ${msg}`)
  const middle = n % 2 ? group[(n - 1) / 2] : null
  for (const s of group) {
    if (s.neutral && s !== middle) throw fail(s, middle ? 'neutral is set on a mark that is not the middle one' : `neutral is set, but ${n} diverging marks have no middle one`)
  }
  if (middle && !middle.neutral) throw fail(middle, `${n} diverging marks without a neutral middle; an odd count needs one`)
}

/** signless reports whether the ticks of a chart's values are magnitudes, on both sides of zero: those of diverging bars, and of a chart without series that align() (align.mjs) gave the axis of some. */
export const signless = (series, axis) => (series.length ? series.some((s) => s.type === 'diverging') : Boolean(axis?.[SHARED]?.signless))

/**
 * divergingEdges fills the edges of a chart's levels, which share their
 * categories, NaN where a value is missing: the neutral one from -n/2 to
 * n/2 and the others outward from there, lo a segment's inner end and hi its
 * outer one, below 0 on the negative side. round[i] marks the outermost
 * segment on each side, whose end is rounded.
 */
export function divergingEdges(series) {
  const n = series.length
  const middle = series[Math.floor(n / 2)]
  const count = series[0].xs.length
  for (const s of series) {
    s.lo = new Array(count).fill(NaN)
    s.hi = new Array(count).fill(NaN)
    s.round = new Array(count).fill(false)
  }
  const shown = (v) => finite(v) && v >= 0
  for (let i = 0; i < count; i++) {
    let start = 0
    if (middle.neutral && shown(middle.ys[i])) {
      start = middle.ys[i] / 2
      ;[middle.lo[i], middle.hi[i]] = [0 - start, start] // 0 - 0 is 0, where -0 has a sign
    }
    // side stacks levels from the one next to the centre outward.
    const side = (levels, sign) => {
      let [at, outer] = [start, null]
      for (const s of levels) {
        const v = s.ys[i]
        if (!shown(v) || !finite(at + v)) continue
        ;[s.lo[i], s.hi[i]] = [0 + sign * at, 0 + sign * (at + v)]
        at += v
        if (v > 0) outer = s
      }
      if (outer) outer.round[i] = true
    }
    side(series.slice(0, Math.floor(n / 2)).reverse(), -1)
    side(series.slice(Math.ceil(n / 2)), 1)
  }
}

/** divergingDomain makes the extent [lo, hi] reach as far on one side of zero as on the other: -1 to 1 without data. */
export function divergingDomain([lo, hi]) {
  const m = lo > hi ? 0 : Math.max(Math.abs(lo), Math.abs(hi))
  return m === 0 ? [-1, 1] : [-m, m]
}

/**
 * barPath is a bar at k across its band, thick px thick, from the baseline
 * v0 to the data end v1 along the values, whose corners there have the given
 * radius. Every bar has the same commands (a radius of 0 draws square
 * corners), so that CSS can interpolate d. turned bars run across the chart.
 */
export function barPath(turned, k, thick, v0, v1, radius) {
  const out = turned ? v1 >= v0 : v1 > v0 // to the right, or down
  const r = Math.max(0, Math.min(radius, thick / 2, Math.abs(v1 - v0)))
  const inner = out ? v1 - r : v1 + r // where the corners start
  const point = (v, at) => (turned ? `${num(v)},${num(at)}` : `${num(at)},${num(v)}`)
  const [along, across] = turned ? ['H', 'V'] : ['V', 'H']
  const arc = (v, at) => `A${num(r)},${num(r)},0,0,${out === turned ? 1 : 0},${point(v, at)}`
  return `M${point(v0, k)}${along}${num(inner)}${arc(v1, k + r)}${across}${num(k + thick - r)}${arc(inner, k + thick)}${along}${num(v0)}Z`
}

/**
 * divergingBars draws the segments of the level s: { id, turned, band (bands,
 * whose place i is category i's), catKeys, title(s, i) }. A segment leaves a
 * gap beside the one it follows.
 */
export function divergingBars({ id, turned, band, catKeys, title }, s) {
  const { offset, thick } = sideBySide(band, 0, 1)
  return s.xs.map((_, i) => {
    let from = s.pyLo[i]
    const to = s.pyHi[i]
    if (!finite(to)) return ''
    if (s.lo[i] !== 0 && !s.neutral) from = to <= from ? Math.max(from - BAR_GAP, to) : Math.min(from + BAR_GAP, to)
    const d = barPath(turned, band.start(i) + offset, thick, from, to, s.round[i] ? BAR_RADIUS : 0)
    return `<path id="${xmlAttr(id)}-b-${s.key}-${catKeys[i]}" class="hp-bar" d="${d}" fill="currentColor"><title>${xmlText(title(s, i))}</title></path>`
  }).join('')
}

/** fromCentre says where v lies on the axis, whose labels give no sign: "20% below the center line". fmt is the chart's format, in the words of Go's description. */
export function fromCentre(v, turned, fmt) {
  if (v === 0) return 'the center line'
  const side = turned ? (v < 0 ? 'left of' : 'right of') : v < 0 ? 'below' : 'above'
  return `${fmt(Math.abs(v))} ${side} the center line`
}

/**
 * describeDivergings names a chart's levels, its categories and how far its
 * axis reaches: " of 5 levels from Strongly disagree to Strongly agree,
 * Neutral centered, for 2 categories from Service to Prices. 1 value
 * missing. Values up to 80% on either side of the center line." values is
 * what the axis shows ("Values (Share)").
 */
export function describeDivergings(series, cats, { label, values, y, turned, fmt }) {
  const n = series.length
  const middle = series[Math.floor(n / 2)]
  const out = ` of ${n} levels from ${series[0].name} to ${series[n - 1].name}` +
    (middle.neutral ? `, ${middle.name} centered${cats.length ? ',' : ''}` : '') + `${acrossCats('for', cats, label)}.`
  if (!series.some((s) => s.at.size)) return `${out} No data.`
  const bad = series.reduce((a, s) => a + s.hi.filter((v) => !finite(v)).length, 0)
  const [lo, hi] = [Math.min(y.y0, y.y1), Math.max(y.y0, y.y1)]
  return `${out}${bad ? ` ${bad} value${bad === 1 ? '' : 's'} missing.` : ''} ${values}` +
    (lo === -hi ? ` up to ${fmt(hi)} on either side of the center line.` : ` from ${fromCentre(lo, turned, fmt)} to ${fromCentre(hi, turned, fmt)}.`)
}
