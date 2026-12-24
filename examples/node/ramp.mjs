// ramp.mjs: the steps of the sequential ramp, which colour the cells of a
// grid (render.mjs) and of a heatmap (heatmap.mjs) by value.
import { finite, pow10 } from './common.mjs'

/**
 * RAMP_CLASSES maps step j (from 1) of n steps, n from 2 to 7, to its ramp
 * class hp-q{N}, N = RAMP_CLASSES[n][j − 1] (spec §3.3's table): the steps
 * spread over the ramp's seven colours, so their lightness stays apart.
 */
export const RAMP_CLASSES = { 2: [2, 6], 3: [1, 4, 7], 4: [1, 3, 5, 7], 5: [1, 2, 4, 6, 7], 6: [1, 2, 3, 5, 6, 7], 7: [1, 2, 3, 4, 5, 6, 7] }

// RAMP_OPACITY is each ramp class's fallback fill-opacity (spec §3.4),
// which keeps the steps in order without the stylesheet.
export const RAMP_OPACITY = { 1: '0.15', 2: '0.3', 3: '0.42', 4: '0.55', 5: '0.7', 6: '0.85', 7: '1' }

/**
 * rampClass returns the ramp class N (1 to 7) of value v among the
 * thresholds (1 to 6, ascending): v's step is 1 below the first, and one
 * more for each threshold at or under it, so a value on a threshold is in
 * the step above it.
 */
export function rampClass(v, thresholds) {
  const step = 1 + thresholds.filter((t) => v >= t).length
  return RAMP_CLASSES[thresholds.length + 1][step - 1]
}

/** rampKeys returns the legend's keys to the steps between the thresholds, each with its range ("< 10 ms", "10–20 ms", "≥ 40 ms"): [class, label, opacity]. number writes a threshold, and unit follows once. */
export function rampKeys(thresholds, number, unit = '') {
  const t = thresholds.map(number)
  return RAMP_CLASSES[t.length + 1].map((q, j) => {
    const label = j === 0 ? `< ${t[0]}` : j === t.length ? `≥ ${t.at(-1)}` : `${t[j - 1]}–${t[j]}`
    return [`hp-q${q}`, label + unit, RAMP_OPACITY[q]]
  })
}

const NICE_MANTISSAS = [10, 20, 25, 50, 100]

// decimal is n × 10^e for a whole n, correctly rounded, so that an edge such
// as 0.3 is written as 0.3.
const decimal = (n, e) => (e >= 0 ? n * pow10(e) : n / pow10(-e))

/**
 * niceThresholds returns the n − 1 thresholds of n even steps over values
 * (null where missing), on a round step (1, 2, 2.5 or 5 times a power of
 * ten), as Go's NiceThresholds does, or null when there are none.
 */
export function niceThresholds(values, n) {
  let [lo, hi] = [Infinity, -Infinity]
  for (const v of values) if (finite(v)) [lo, hi] = [Math.min(lo, v), Math.max(hi, v)]
  if (lo > hi) return null
  if (lo === hi) [lo, hi] = lo === 0 ? [0, 1] : [Math.min(lo, 2 * lo), Math.max(lo, 2 * lo)]
  const raw = (hi - lo) / n
  if (!finite(raw) || raw === 0) return null
  // The smallest round step that is at least raw, and whose n steps from the
  // multiple of it at or under lo reach hi.
  const e0 = Math.floor(Math.log10(raw)) - 1
  for (let e = e0; e < e0 + 4; e++) {
    for (const m of NICE_MANTISSAS) {
      const step = m * pow10(e)
      const k = Math.floor(lo / step)
      if (step < raw || (k + n) * step < hi) continue
      const edges = Array.from({ length: n - 1 }, (_, i) => decimal((k + i + 1) * m, e))
      return edges.every((t, i) => finite(t) && (i === 0 || t > edges[i - 1])) ? edges : null
    }
  }
  return null
}
