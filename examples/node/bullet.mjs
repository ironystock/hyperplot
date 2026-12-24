// bullet.mjs: draws bullets, one bar per category against a target and a
// row of ranges, as Go's plot/bullet.go does:
//
//   { type: 'bullet', name: 'Revenue', x: { categories: ['North', 'South'] },
//     y: [310, null], target: [250, 200],
//     ranges: [{ to: 150, label: 'Poor' }, { to: 225, label: 'Satisfactory' }] }
//
// A bullet is a data mark on category bands, and render.mjs runs its stages
// for it as for a bar, upright or, with the chart's horizontal, in rows. This
// file holds what is its own: its checks, what its values read, its legend,
// its description, and its shapes, in which only the last step (box) knows
// which way the chart runs.
import { finite, num } from './common.mjs'
import { boundsText, checkRanges, rangeAt, rangeClass, rangeKeys, rangeText, RANGE_OPACITY, TARGET_KEY } from './ranges.mjs'
import { sideBySide } from './rows.mjs'
import { xmlAttr, xmlText } from './wire.mjs'

const TARGET_THICK = 3 // px along the value axis
const crisp = (v) => Math.round(v) + 0.5 // a 1 px line on a half pixel covers one row of them

/** checkBullet checks what a bullet mark m of n categories has beside a bar's fields, and returns { target (undefined for a mark without), ranges (null for none) }. */
export function checkBullet(m, n, fail) {
  if (m.target != null && (!Array.isArray(m.target) || m.target.length !== n)) {
    throw fail(`target has ${Array.isArray(m.target) ? m.target.length : 0} values but x has ${n}`)
  }
  return { target: m.target ?? undefined, ranges: checkRanges(m.ranges, fail) }
}

/** hasTarget reports whether point i of any series is one with a target: it reads, and is drawn, without a value. */
export const hasTarget = (s, i) => finite(s.target?.[i])

/** bulletShown reports whether a bullet has something to show without a value: its ranges, on a category. */
export const bulletShown = (s) => Boolean(s.ranges && s.xs.length)

/** bulletExtent returns the values a bullet joins to the automatic value domain: its targets and every end of its ranges, which may all lie below zero. */
export const bulletExtent = (s) => [...(s.target ?? []), ...(s.ranges ?? []).map((r) => r.to)]

/** bulletLabels returns the labels of a bullet's parts, a column for targets and one for ranges only when the mark has them, or undefined for plain values. */
export function bulletLabels(s) {
  const labels = ['', ...(s.target ? ['Target'] : []), ...(s.ranges ? ['Range'] : [])]
  return labels.length > 1 ? labels : undefined
}

/** bulletParts returns the parts of point i of a bullet, null where missing: a point without a value has its target alone. write is the chart's valueWriter. */
export function bulletParts(s, i, write) {
  const v = finite(s.ys[i]) ? s.ys[i] : null
  return [
    v === null ? null : write.part(v),
    ...(s.target ? [hasTarget(s, i) ? write.part(s.target[i]) : null] : []),
    ...(s.ranges ? [v === null ? null : rangeText(s.ranges, rangeAt(s.ranges, v), null, write)] : []),
  ]
}

/** bulletLegend returns the legend's items (wrapLegend): the measure, whose key has classes cls, the targets and the ranges. */
export const bulletLegend = (s, cls) => [{ name: s.name, cls }, ...(s.target ? [TARGET_KEY] : []), ...rangeKeys(s.ranges)]

// widths returns where a bullet's ranges start in a band and how thick they
// are, and the thickness of its bar and its target, a third and two thirds
// of that.
function widths(band) {
  const { offset, thick } = sideBySide(band, 0, 1)
  return { offset, thick, bar: Math.max(Math.round(thick / 3), Math.min(2, thick)), target: Math.max(Math.round((thick * 2) / 3), Math.min(4, thick)) }
}

// box is a rectangle from k0 to k1 across the bands and from v0 to v1 along
// the values, drawn from its corner (k0, v0) along the values first.
const box = (turned, k0, k1, v0, v1) => {
  const [a, b, from, to] = [k0, k1, v0, v1].map(num)
  return turned ? `M${from},${a}H${to}V${b}H${from}Z` : `M${a},${from}V${to}H${b}V${from}Z`
}

/**
 * bulletRanges writes g.hp-ranges, under the marks and the band highlight: a
 * path per range, whose shade every category shares, and one of the lines
 * that end them, which keep neighbours apart where the shades alone would
 * not. '' for a bullet without ranges. ctx is { id, turned, band (bands), n
 * (the number of categories), place(v) (the px of a value), y0, y1 (the
 * value domain), end (the plot's far edge, B or, turned, R) }.
 */
export function bulletRanges({ turned, band, n, place, y0, y1, end }, { ranges }) {
  if (!ranges) return ''
  const { offset, thick } = widths(band)
  const starts = Array.from({ length: n }, (_, c) => band.start(c) + offset)
  const path = (d) => (d ? ` d="${d}"` : '')
  let lines = ''
  const shades = ranges.map(({ to }, i) => {
    const [a, b] = [i > 0 ? Math.max(y0, ranges[i - 1].to) : y0, Math.min(to, y1)]
    if (a < b && to >= y0 && to <= y1) {
      let v = crisp(place(b))
      if (v > end) v-- // inside the plot
      lines += starts.map((k) => (turned ? `M${num(v)},${num(k)}V${num(k + thick)}` : `M${num(k)},${num(v)}H${num(k + thick)}`)).join('')
    }
    // A range outside a fixed domain keeps its path, empty, so that a morph,
    // which matches these by position, keeps every range's.
    const d = a < b ? starts.map((k) => box(turned, k, k + thick, place(a), place(b))).join('') : ''
    return `<path class="${rangeClass(i)}"${path(d)} fill="currentColor" fill-opacity="${RANGE_OPACITY[ranges.length][i]}"/>`
  })
  return `<g class="hp-ranges" aria-hidden="true">${shades.join('')}<path class="hp-range-edge"${path(lines)} fill="none" stroke="currentColor" stroke-opacity="0.7"/></g>`
}

/**
 * bulletMarks draws the bars of s and, over each, its target, both with an
 * id, so that a swap moves them. A bar's ends are square: its end is the
 * value, and a rounded one would blur it at this size. from[i] and to[i] are
 * the ends of a bar in px (NaN for none), catKeys[i] the key of its
 * category, whose place in band is at[i], and title(s, i) the native title
 * of both.
 */
export function bulletMarks({ id, turned, band, place }, s, { from, to, at, catKeys, title }) {
  const { offset, thick, bar, target } = widths(band)
  return s.xs.map((_, i) => {
    const mid = band.start(at[i]) + offset + thick / 2
    const path = (kind, cls, across, v0, v1) => `<path id="${xmlAttr(id)}-${kind}-${s.key}-${catKeys[i]}" class="${cls}" d="${box(turned, mid - across / 2, mid + across / 2, v0, v1)}" fill="currentColor"><title>${xmlText(title(s, i))}</title></path>`
    const v = hasTarget(s, i) ? place(s.target[i]) : NaN
    return (finite(to[i]) ? path('b', 'hp-bar hp-bullet', bar, from[i], to[i]) : '') +
      (finite(v) ? path('t', 'hp-target', target, v - TARGET_THICK / 2, v + TARGET_THICK / 2) : '')
  }).join('')
}

/** describeBullet names the series, its targets and its ranges with their ends, and how many categories have no value: " of Revenue with targets and 3 ranges (Poor up to 150 K, …). 1 value missing." */
export function describeBullet(s, write) {
  const range = ({ to, label }) => `${label} ${boundsText(null, to, write)}`.replace(/^ +/, '')
  const n = s.ranges?.length
  const having = [
    ...(s.ys.some((_, i) => hasTarget(s, i)) ? ['targets'] : []),
    ...(n ? [`${n} range${n === 1 ? '' : 's'} (${s.ranges.map(range).join(', ')})`] : []),
  ]
  const bad = s.ys.filter((v) => !finite(v)).length
  return ` of ${s.name}${having.length ? ` with ${having.join(' and ')}` : ''}.` +
    (bad === s.ys.length ? ' No data.' : bad ? ` ${bad} value${bad === 1 ? '' : 's'} missing.` : '')
}
