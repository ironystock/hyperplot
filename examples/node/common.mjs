// common.mjs: the small helpers that render.mjs and pie.mjs share: the
// number and text forms, class names, colour slots and table cells.
import { number, xmlChars, xmlText } from './wire.mjs'

export const DASH = '–' // U+2013: a missing value (spec §3.5)
export const FONT = "system-ui, -apple-system, 'Segoe UI', sans-serif"
export const MAX_SERIES = 8 // the stylesheet has eight colour slots (spec §3.3)
// The key under which align() (align.mjs) notes on a chart's axis what no
// field says: { kind (of the x values of the charts it is shared with),
// signless (whether they draw diverging bars on y, whose ticks are
// magnitudes), of (the domain it gave the axis), step (that domain's ticks'
// where they are kept, else 0) }.
export const SHARED = Symbol('shared')

/** aligned returns what align() noted of the domain an axis has, or null when the domain is another or none: a caller may set one. */
export function aligned(axis) {
  const [s, d] = [axis?.[SHARED], axis?.domain]
  return s?.of && d && s.of[0] === d[0] && s.of[1] === d[1] ? s : null
}
export const MINUS = '−' // U+2212: a waterfall writes negative values with the minus sign, as Go does

// num writes a coordinate: rounded to 2 decimals, in the number form (spec §3.5).
export const num = (v) => number(Math.round(v * 100) / 100)
export const round2 = (v) => Math.round(v * 100) / 100
// finite reports whether v can be drawn: a number within ±1e300, as in the
// Go renderer, so that spans and stacked totals stay finite.
export const finite = (v) => typeof v === 'number' && Number.isFinite(v) && Math.abs(v) <= 1e300
// validSize reports whether a bubble's size can be drawn: a number from 0
// to 1e300. Any other size (null, NaN, the infinities, a negative one)
// makes its point missing.
export const validSize = (v) => finite(v) && v >= 0

// plainNumber writes a number with about four significant digits (3 −
// ⌊log10 |v|⌋ decimals, from 0 to 8; whole numbers from 1000) and the
// minus sign U+2212, as Go's formatValue does below 100,000.
export function plainNumber(v) {
  const a = Math.abs(v)
  const d = a === 0 ? 0 : Math.max(0, Math.min(3 - Math.floor(Math.log10(a)), 8))
  const t = number(Math.round(a * 10 ** d) / 10 ** d)
  return (v < 0 && t !== '0' ? MINUS : '') + t
}

// pow10 is 10**n as Go's math.Pow10 computes it (a product or quotient of
// two correctly rounded powers), so mantissas divide out as in Go.
export const pow10 = (n) => (n >= 0
  ? Number(`1e${Math.floor(n / 32) * 32}`) * Number(`1e${n % 32}`)
  : Number(`1e-${Math.floor(-n / 32) * 32}`) / Number(`1e${-n % 32}`))

const SUPERSCRIPTS = { '-': '⁻', 0: '⁰', 1: '¹', 2: '²', 3: '³', 4: '⁴', 5: '⁵', 6: '⁶', 7: '⁷', 8: '⁸', 9: '⁹' }
const superscript = (e) => [...String(e)].map((c) => SUPERSCRIPTS[c]).join('')
const trim = (s) => (s.includes('.') ? s.replace(/0+$/, '').replace(/\.$/, '') : s)

// fixedEven is m.toFixed(d) for 0 < m < 1e21, but rounding an exact tie
// (1.0625 to "1.062") half to even, as Go's strconv does; toFixed rounds
// it up. toFixed(60) writes m's binary value exactly here (m < 16).
function fixedEven(m, d) {
  const exact = m.toFixed(60)
  const at = exact.indexOf('.') + d + 1
  if (/^50*$/.test(exact.slice(at))) {
    const down = exact.slice(0, d ? at : at - 1)
    if (Number(down.at(-1)) % 2 === 0) return down
  }
  return m.toFixed(d)
}

// exponent writes a > 0 in Go's scientific notation, trailing zeros
// dropped: a mantissa of d decimals and a superscript power of ten
// ("1.5×10⁻⁹", "1.234×10¹⁵"). The mantissa is a divided by the power, as
// Go divides it. A subnormal a (under 2.2e-308) takes its mantissa from
// toExponential, where Go misreads its power of ten.
export function exponent(a, d) {
  if (a < 2.2250738585072014e-308) {
    const [m, e] = a.toExponential(d).split('e')
    return `${trim(m)}×10${superscript(Number(e))}`
  }
  let e = Math.floor(Math.log10(a))
  if (fixedEven(a / pow10(e), d).startsWith('10')) e++ // 9.9996 rounds to "10.000"
  return `${trim(fixedEven(a / pow10(e), d))}×10${superscript(e)}`
}

// clean drops float noise such as 0.30000000000000004 from tick values.
export const clean = (v) => Number(v.toPrecision(12))

const COMPACT = [[1e12, 'T'], [1e9, 'B'], [1e6, 'M'], [1e3, 'K']]

/**
 * compact formats a size without a unit as Go's formatSize does: under
 * 1,000 (after rounding to four significant digits) the value form ("12",
 * "0.25", "200", "999.9"; under 1e-4 scientific with three significant
 * digits, "1.5×10⁻⁹"), from 1,000 four significant digits with a K, M, B
 * or T suffix chosen after the rounding ("1.25K", "5K", "12.35K", "4.8M";
 * 999.96 is "1K"), and from 1e15 scientific with four ("1.234×10¹⁵";
 * 9.9996e14 is "1×10¹⁵"). Sizes are never negative.
 */
export function compact(v) {
  const a = Math.abs(v)
  if (a === 0) return '0'
  if (a >= 1e15) return exponent(a, 3)
  if (a < 1e-4) return exponent(a, 2) // Go's value form, as it rounds below 1,000
  const p = pow10(Math.floor(Math.log10(a)) - 3)
  const r = Math.round(a / p) * p // 999,960 is "1M", not "1000K"
  if (r >= 1e15) return exponent(r, 3)
  if (r < 1000) {
    const d = Math.max(0, Math.min(3 - Math.floor(Math.log10(a)), 8))
    const t = Math.round(a * 10 ** d) / 10 ** d
    return t < 1000 ? number(t) : '1,000' // 999.9499999999999 rounds up here only, as in Go
  }
  const [div, suffix] = COMPACT.find(([d]) => r >= d) ?? [1, '']
  return number(clean(r / div)) + suffix
}

// valueNumber is plainNumber, but writes a value under 1e-4 as Go does, in
// scientific notation ("1.5×10⁻⁹"): on a log axis, or as a pie's share of a
// whole, a value that small is drawn, and must not read as "0".
export const valueNumber = (v) => (v !== 0 && Math.abs(v) < 1e-4 ? (v < 0 ? MINUS : '') + exponent(Math.abs(v), 2) : plainNumber(v))

const CLASS_NAME = /^[A-Za-z][A-Za-z0-9_-]*$/
const MAX_CLASS_NAME = 64 // bytes; a valid name is ASCII, so its length is its bytes

// authorClass returns a data mark's class, normalised as Go's Class is:
// split on spaces, empty names dropped, rejoined with single spaces ('' for
// none). Each name must be an ASCII letter followed by letters, digits, '-'
// and '_', at most 64 bytes, and neither hp nor hp-* in any letter case:
// those are hyperplot's (spec §9.1), and a second hp-sN would give the
// group two slots. A bad name throws, naming the mark as Go does.
export const authorClass = (m, mi) => classNames(m.class, markName(m, mi), 'class')

export const markName = (m, mi) => (m.name ? `mark ${mi} (${m.type} ${JSON.stringify(m.name)})` : `mark ${mi} (${m.type})`)

// classNames checks and normalises the class names in value, the mark
// desc's field (class, or a point's classes[i]).
export function classNames(value, desc, field) {
  if (value == null) return ''
  if (typeof value !== 'string') throw new RangeError(`render: ${desc}: ${field} must be a string`)
  const names = value.split(' ').filter(Boolean)
  for (const n of names) {
    if (!CLASS_NAME.test(n)) {
      throw new RangeError(`render: ${desc}: ${field} ${JSON.stringify(value)} has an invalid name ${JSON.stringify(n)}: use ASCII letters, digits, '-' and '_', starting with a letter`)
    }
    if (n.length > MAX_CLASS_NAME) throw new RangeError(`render: ${desc}: ${field} name ${JSON.stringify(n)} is longer than ${MAX_CLASS_NAME} bytes`)
    if (/^hp(-|$)/i.test(n)) throw new RangeError(`render: ${desc}: ${field} name ${JSON.stringify(n)} is reserved (hp and hp-* are hyperplot's)`)
  }
  return names.join(' ')
}

// assignSlots gives each series its colour slot, 1 to 8: the one a mark
// pins (slot), else the next free one in series order (spec §3.3).
// Pinning keeps a series' colour when other series come and go.
export function assignSlots(series) {
  const pinned = new Set(series.map((s) => s.pin).filter(Boolean))
  if (pinned.size !== series.filter((s) => s.pin).length || [...pinned].some((n) => !(Number.isInteger(n) && n >= 1 && n <= 8))) {
    throw new RangeError('render: pinned slots must be distinct whole numbers from 1 to 8')
  }
  let next = 1
  return series.map((s) => {
    if (s.pin) return s.pin
    while (pinned.has(next)) next++
    return next++
  })
}

/** dashText is a value's text, or the missing form for a dash with spaces or characters XML drops around it, which a table must not write bare (spec §3.8). */
export const dashText = (t) => (xmlChars(String(t)).replace(/^[\s\x85]+|[\s\x85]+$/g, '') === DASH ? DASH : t) // \s lacks U+0085, a space to Go, Python and hpcheck

export const cell = (v) => (v === DASH
  ? `<td><span aria-hidden="true">${DASH}</span><span class="hp-sr"> no data</span></td>` // screen readers skip a bare dash
  : `<td>${xmlText(v)}</td>`)

export const th = (s) => `<th scope="col">${xmlText(s)}</th>`
