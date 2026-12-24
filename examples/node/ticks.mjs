// ticks.mjs: the round numbers of a linear axis: its steps, its ticks and
// the domain rounded out to them. A log axis's are log.mjs's.
import { clean, finite, pow10 } from './common.mjs'

// nice returns a 1, 2 or 5 step that cuts span into about count intervals,
// or NaN where there is none: for a span of 0, and for one so small, such as
// 5e-324, that no number is a step of it.
export function nice(span, count) {
  const p = 10 ** Math.floor(Math.log10(span / count))
  return clean([1, 2, 5, 10].map((m) => m * p).find((s) => s >= span / count) ?? NaN)
}

// cuts reports whether nice can cut span into about count intervals.
export const cuts = (span, count) => nice(span, count) > 0

/**
 * fixedDomain returns an axis's fixed linear domain, ascending, or null for an
 * automatic one (unset, or its ends equal), as Go does. name is the axis in the error.
 */
export function fixedDomain(axis, name) {
  const d = axis?.domain
  if (!Array.isArray(d) || d[0] === d[1]) return null
  if (!finite(d[0]) || !finite(d[1])) throw new RangeError(`render: ${name}.domain [${d.map((v) => (typeof v === 'string' ? JSON.stringify(v) : String(v))).join(', ')}] must be two finite numbers within ±1e300`)
  return [Math.min(d[0], d[1]), Math.max(d[0], d[1])]
}

// steps returns the multiples of step from lo to hi, cleaned of float noise.
export function steps(lo, hi, step) {
  const out = []
  for (let v = clean(Math.ceil(lo / step - 1e-9) * step); v <= hi + step / 1e6 && out.length < 200; v = clean(v + step)) out.push(v)
  return out
}

// thinSteps returns steps(lo, hi, step) on an axis len px long, thinned
// when neighbouring multiples would sit less than room px apart, as Go
// thins an extended y: with m multiples, k is the smallest whole number
// that puts every k-th one room px apart or more, but at most m − 1, and
// the ticks are the multiples of k·step (every k-th in the phase of
// zero's index) when they are as many as every k-th from the lowest,
// ⌈m/k⌉, or when zero is one of the m multiples and they are at least two
// (so zero stays one); otherwise every k-th multiple from the lowest. The
// ticks kept are steps' own.
export function thinSteps(lo, hi, step, len, room) {
  const all = steps(lo, hi, step)
  if (all.length <= 2) return all
  const n0 = Math.ceil(lo / step - 1e-9) // the index of all[0]: all[j] is (n0 + j)·step
  const gap = (len * step) / (hi - lo)
  let k = 1
  while (k * gap < room && k < all.length - 1) k++
  const kept = all.filter((_, j) => (n0 + j) % k === 0)
  const zero = n0 <= 0 && n0 + all.length - 1 >= 0 // 0·step is one of all
  if (kept.length === Math.floor((all.length - 1) / k) + 1 || (zero && kept.length >= 2)) return kept
  return all.filter((_, j) => j % k === 0)
}

// The rest is a horizontal chart's value scale, which takes Go's steps and
// ticks (scale/linear.go, after d3): the step nearest to span/count of 1, 2
// or 5 times a power of ten, where nice takes the next one up.

// tickSpec returns the first and last index of the ticks in [lo, hi] and
// their step, as inc: the step, or -1/step for a step under 1, so that
// decimal ticks are divided out and stay exact.
function tickSpec(lo, hi, count) {
  const rough = (hi - lo) / count
  const power = Math.floor(Math.log10(rough))
  const err = rough / pow10(power)
  const factor = err >= Math.sqrt(50) ? 10 : err >= Math.sqrt(10) ? 5 : err >= Math.SQRT2 ? 2 : 1
  const small = power < 0
  const k = small ? pow10(-power) / factor : pow10(power) * factor
  const index = (v) => Math.round(small ? v * k : v / k)
  const value = (i) => (small ? i / k : i * k)
  let [i1, i2] = [index(lo), index(hi)]
  if (value(i1) < lo) i1++
  if (value(i2) > hi) i2--
  return { i1, i2, value, inc: small ? -k : k }
}

/** roundTicks returns about count ticks in [lo, hi], lo < hi, and their step. */
export function roundTicks(lo, hi, count) {
  const { i1, i2, value, inc } = tickSpec(lo, hi, count)
  const n = Number.isFinite(i2 - i1) && Number.isFinite(1 / inc) ? Math.max(0, Math.min(i2 - i1 + 1, 200)) : 0
  return { values: Array.from({ length: n }, (_, i) => value(i1 + i)), step: inc < 0 ? 1 / -inc : inc }
}

/**
 * roundDomain returns the domain of an axis whose values run from lo to hi
 * (lo > hi for none), rounded outward to whole steps of about count: 0 to 1
 * without values, with zero in it when zero is set, and widened around a
 * single value.
 */
export function roundDomain(lo, hi, zero, count) {
  if (lo > hi) [lo, hi] = [0, 1]
  if (zero) [lo, hi] = [Math.min(lo, 0), Math.max(hi, 0)]
  if (zero && lo === 0 && hi === 0) hi = 1
  // A span of float noise is no span.
  if (!(hi - lo > 1e-290 && hi - lo > 1e-12 * Math.max(Math.abs(lo), Math.abs(hi)))) {
    const pad = Math.abs(lo) * 0.1
    ;[lo, hi] = pad > 0 && lo - pad !== lo ? [lo - pad, hi + pad] : [lo - 1, hi + 1]
  }
  let [a, b] = [lo, hi]
  // Rounding out may change the step, so it repeats until it does not.
  for (let i = 0, last = 0; i < 10; i++) {
    const { inc } = tickSpec(a, b, count)
    if (inc === last || !Number.isFinite(1 / inc)) break
    ;[a, b] = inc > 0 ? [Math.floor(a / inc) * inc, Math.ceil(b / inc) * inc] : [Math.ceil(a * inc) / inc, Math.floor(b * inc) / inc]
    last = inc
  }
  return finite(a) && finite(b) && a !== b ? [Math.min(a, lo), Math.max(b, hi)] : [lo, hi]
}
