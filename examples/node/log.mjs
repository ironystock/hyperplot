// log.mjs: what an axis with log set needs (spec §4.2), as Go's
// scale/log.go and plot/logaxis.go do it: the scale, its rounding and
// ticks, which marks may be drawn on it, and the values at or below zero,
// which have no place on it. render.mjs's log mappers use it.
import { finite } from './common.mjs'

const positive = (v) => finite(v) && v > 0

/** decimal is the number nearest m·10^e, 0 or Infinity out of range; multiplying by a power of ten would round twice. */
const decimal = (m, e) => Number(`${m}e${e}`)

/** log10 is Math.log10, exact at powers of ten and right for subnormal numbers. */
export function log10(v) {
  const l = v < 1e-290 ? Math.log10(v * 1e100) - 100 : Math.log10(v)
  const r = Math.round(l)
  return l !== r && Math.abs(l - r) < 1e-9 && v === decimal(1, r) ? r : l
}

/**
 * logMap returns the map of the domain [d0, d1] onto [r0, r1]:
 * r0 + (log10 v − log10 d0) / (log10 d1 − log10 d0)·(r1 − r0), the form
 * the client computes positions with. A value at or below zero, which only
 * a range's start may be, maps to infinity, before r0.
 */
export function logMap(d0, d1, r0, r1) {
  const l0 = log10(d0)
  const span = log10(d1) - l0
  return (v) => r0 + (v > 0 ? (log10(v) - l0) / span : -Infinity) * (r1 - r0)
}

// floor125 and ceil125 return the nearest of 1, 2 and 5 times a power of
// ten at or below, and at or above, a positive v, or v where there is none.
function floor125(v) {
  for (let e = Math.floor(log10(v)) + 1; ; e--) {
    for (const m of [5, 2, 1]) {
      const d = decimal(m, e)
      if (d === 0) return v
      if (d <= v) return d
    }
  }
}
function ceil125(v) {
  for (let e = Math.floor(log10(v)) - 1; ; e++) {
    for (const m of [1, 2, 5]) {
      const d = decimal(m, e)
      if (d === Infinity) return v
      if (d >= v) return d
    }
  }
}

/** niceLog rounds a domain outward to 1, 2 or 5 times a power of ten: 120 to 480 is 100 to 500. An end that would pass 1e300 stays. */
export function niceLog(lo, hi) {
  const c = ceil125(hi)
  return [floor125(lo), finite(c) ? c : hi]
}

// A domain must be wider than this, as a ratio of its ends less one: below
// it the difference of two logarithms keeps too few digits for a client to
// compute the same positions (spec §4.2).
const MIN_LOG_RATIO = 1e-6
const wide = (lo, hi) => hi - lo > MIN_LOG_RATIO * lo

/** logDomain is the automatic domain, before niceLog, of values from lo to hi (lo > hi for none): 1 to 10 without values, a decade around values too close together. */
export function logDomain(lo, hi) {
  if (lo > hi) return [1, 10]
  if (wide(lo, hi)) return [lo, hi]
  const half = Math.sqrt(10)
  return [Math.max(lo / half, Number.MIN_VALUE), Math.min(hi * half, 1e300)]
}

/** fixedLogDomain returns a log axis's fixed domain, ascending, or null for an automatic one (unset, or its ends equal). */
export function fixedLogDomain(axis) {
  const d = axis?.domain
  return Array.isArray(d) && d[0] !== d[1] ? [Math.min(...d), Math.max(...d)] : null
}

const TOLERANCE = 1e-9 // how far short of whole decades a domain still counts as that many
const decades = (lo, hi) => log10(hi) - log10(lo)

/** withinDecade reports whether a domain spans less than a decade, over which the ticks are a linear axis's. */
export const withinDecade = (lo, hi) => decades(lo, hi) < 1 - TOLERANCE

function multiples125(lo, hi) {
  const out = []
  for (let e = Math.floor(log10(lo)) - 1; e <= Math.floor(log10(hi)) + 1; e++) {
    for (const m of [1, 2, 5]) {
      const d = decimal(m, e)
      if (d >= lo && d <= hi) out.push(d)
    }
  }
  return out
}

// powersOfTen returns the powers of ten in [lo, hi], thinned to exponents
// that are multiples of k, the smallest that leaves at most 1.5·count steps
// (every k-th from the lowest when only one is), so that they stay the same
// while the domain moves.
function powersOfTen(lo, hi, count) {
  let first = Math.floor(log10(lo)) - 1
  let last = Math.floor(log10(hi)) + 1
  while (first <= last && decimal(1, first) < lo) first++
  while (last >= first && decimal(1, last) > hi) last--
  const m = last - first + 1
  if (m <= 0) return []
  const k = Math.max(1, Math.min(Math.ceil((2 * (m - 1)) / (3 * count)), m - 1))
  let start = Math.ceil(first / k) * k
  if (start + k > last) start = first
  const out = []
  for (let e = start; e <= last; e += k) out.push(decimal(1, e))
  return out
}

/**
 * logTicks returns about count ticks on a domain of a decade or more: 1, 2
 * and 5 times each power of ten over one to three decades when they are at
 * most twice count, otherwise powers of ten, thinned (powersOfTen); where
 * those would be fewer than two, the 1, 2 and 5 multiples thinned.
 */
export function logTicks(lo, hi, count) {
  if (decades(lo, hi) > 3 + TOLERANCE) return powersOfTen(lo, hi, count)
  const all = multiples125(lo, hi)
  if (all.length <= 2 * count) return all
  const powers = powersOfTen(lo, hi, count)
  if (powers.length >= 2) return powers
  const k = Math.min(Math.ceil(all.length / (2 * count)), all.length - 1)
  return all.filter((_, i) => i % k === 0)
}

/**
 * spacedTicks returns ticksFor(count), or for the largest smaller count
 * that leaves neighbours clear of each other, as Go's logYTicks does: a log
 * axis's ticks crowd toward the top of a decade, so the average spacing
 * count stands for does not keep them apart. When no count with two ticks
 * or more does, it keeps every k-th of the last that has them.
 */
export function spacedTicks(ticksFor, count, clear) {
  const apart = (ts) => ts.every((t, i) => i === 0 || clear(ts[i - 1], t))
  let ticks = ticksFor(count)
  for (let n = count - 1; !apart(ticks) && n > 0; n--) {
    const fewer = ticksFor(n)
    if (fewer.length < 2) break
    ticks = fewer
  }
  const all = ticks
  for (let k = 2; !apart(ticks) && k < all.length; k++) ticks = all.filter((_, i) => i % k === 0)
  return ticks
}

const NOT_FLOATS = ['times', 'categories']

/**
 * checkLog checks the axes that have log, as Go's checkLogDomain and
 * checkLog do: log with zero, a fixed domain that is not positive or too
 * narrow, equalScale, and every mark that cannot be drawn on a log axis are
 * errors. A log y takes lines, dots, boxes and candles, which are
 * positions; bars, bins, areas and waterfalls are lengths from zero. A log
 * x takes lines, areas and dots over floats. A pie has no axes and never
 * gets here.
 */
export function checkLog(chart) {
  const [xLog, yLog] = [Boolean(chart.x?.log), Boolean(chart.y?.log)]
  if (!xLog && !yLog) return
  const fail = (msg) => new RangeError(`render: ${msg}`)
  for (const axis of ['x', 'y']) {
    const a = chart[axis]
    if (!a?.log) continue
    if (a.zero) throw fail(`${axis}: log and zero cannot both be set`)
    const d = fixedLogDomain(a)
    if (!d) continue
    if (!d.every(positive)) throw fail(`${axis}: a log scale needs a positive domain, got ${JSON.stringify(a.domain)}`)
    if (!wide(...d)) throw fail(`${axis}: the domain ${JSON.stringify(a.domain)} is too narrow for a log scale`)
  }
  const which = xLog ? 'x' : 'y'
  if (chart.equalScale) throw fail(`equalScale needs linear axes, but ${which} has log`)
  for (const [mi, m] of (chart.marks ?? []).entries()) {
    const desc = `mark ${mi} (${m.type})`
    if (m.type === 'shape') throw fail(`${desc}: a shape needs linear axes, but ${which} has log`)
    if (['rule', 'rulex', 'spanx', 'spany'].includes(m.type)) continue
    // Judged on the column's kind, not on its values, so that a live chart
    // does not fail on its first point.
    const kind = NOT_FLOATS.find((k) => m.x?.[k] || m.edges?.[k])
    if (xLog && kind) throw fail(`x: log needs floats x values; ${desc} has ${kind}`)
    if (yLog && !['line', 'dot', 'box', 'candle', 'dumbbell'].includes(m.type)) throw fail(`${desc} needs a linear y axis; ${m.type === 'cells' ? 'a log axis would not draw it evenly' : 'a log axis has no zero'}`)
    if (xLog && !['line', 'area', 'dot'].includes(m.type)) throw fail(`${desc} needs a linear x axis; a log axis would not draw it evenly`)
  }
}

/**
 * dropNonPositive makes every value at or below zero on a log axis a
 * missing one, before the edges, the domains and the layout look at it, as
 * Go's dropNonPositive does. series, rules and annots are the renderer's
 * own (markList); columns that belong to the caller are copied. A range
 * that only starts at or below zero keeps its start and is drawn from the
 * plot's edge; one that ends there is dropped. Each series' dropped counts
 * what it left out, for the description: only points that a linear axis
 * would have drawn. missing(s, i) reports a point missing for another reason,
 * and drawn(s, i) whether a candle is drawn.
 */
export function dropNonPositive(chart, series, rules, annots, { missing, drawn }) {
  const none = (v) => finite(v) && v <= 0
  for (const s of series) s.dropped = { x: 0, y: [], samples: 0, stats: 0 }
  if (chart.x?.log) {
    for (const s of series) {
      s.xs = s.xs.map((v, i) => {
        if (!none(v)) return v
        if (finite(s.ys[i]) && !missing(s, i)) s.dropped.x++
        return null
      })
    }
    for (const a of annots) {
      const end = a.type === 'rulex' ? 'x' : a.type === 'spanx' ? 'to' : null
      if (end && none(a[end])) [a[end], a.keyText] = [null, null]
    }
  }
  if (!chart.y?.log) return
  for (const s of series) {
    if (s.type === 'box') {
      dropBox(s, none)
      continue
    }
    s.ys = s.ys.map((v, i) => {
      if (!(s.type === 'candle' ? drawn(s, i) && none(s.low[i]) : none(v))) return v // a candle's low is its lowest price
      if (s.xs[i] !== null && !missing(s, i)) s.dropped.y.push(i)
      return null
    })
  }
  rules.forEach((r, i) => { if (none(r.y)) rules[i] = { ...r, y: null } })
  for (const a of annots) if (a.type === 'spany' && none(a.to)) a.keyText = a.from = a.to = null
}

// dropBox leaves samples at or below zero out of a box, so that its
// quartiles, whiskers and count are those of the rest, and summaries that
// reach there out altogether; one out of order stays that.
function dropBox(s, none) {
  if (s.stats) {
    s.stats = s.stats.map((st) => {
      const v = Array.isArray(st) ? st.slice(0, 5) : []
      if (v.length < 5 || !v.every(finite) || v.some((x, k) => k > 0 && x < v[k - 1]) || !none(v[0])) return st
      s.dropped.stats++
      return null
    })
    return
  }
  s.samples = s.samples?.map((vs) => {
    if (!Array.isArray(vs)) return vs
    const kept = vs.filter((v) => !none(v))
    s.dropped.samples += vs.length - kept.length
    return kept
  })
}

/**
 * describeDropped is what the description says of the values a log axis
 * left out ('' for none). A point left out for its y counts only when
 * inDomain(s, i), as it would have had no row otherwise.
 */
export function describeDropped(series, inDomain) {
  let [points, candles, samples, stats] = [0, 0, 0, 0]
  for (const s of series) {
    if (!s.dropped) continue
    const n = s.dropped.x + s.dropped.y.filter((i) => inDomain(s, i)).length
    if (s.type === 'candle') candles += n
    else points += n
    samples += s.dropped.samples
    stats += s.dropped.stats
  }
  const say = (n, one, many) => (n === 0 ? '' : ` ${n} ${n === 1 ? one : many}`)
  return say(points, 'value at or below zero is not shown.', 'values at or below zero are not shown.') +
    say(candles, 'candle with a price at or below zero is not shown.', 'candles with a price at or below zero are not shown.') +
    say(samples, 'sample at or below zero is left out.', 'samples at or below zero are left out.') +
    say(stats, 'summary with a value at or below zero is not shown.', 'summaries with a value at or below zero are not shown.')
}

/**
 * logFit turns the domain [l0, l1] of logarithms that the bubbles need
 * back into values, for a log axis drawn from n0 to n1: an end they moved
 * is rounded outward to three significant digits. null keeps [n0, n1].
 */
export function logFit(fit, n0, n1) {
  if (!fit) return null
  const lo = fit[0] < Math.log10(n0) ? Math.min(n0, roundOut(10 ** fit[0], false)) : n0
  const hi = fit[1] > Math.log10(n1) ? Math.max(n1, roundOut(10 ** fit[1], true)) : n1
  if (!positive(lo) || !positive(hi) || (lo === n0 && hi === n1)) return null
  return [lo, hi]
}

function roundOut(v, up) {
  if (!(v > 1e-300 && v <= 1e300)) return v
  const e = Math.floor(Math.log10(v)) - 2
  let m = Math.floor(v / 10 ** e)
  // The division may be off by its last bit: start one below or above.
  if (up) for (m--; decimal(m, e) < v; m++);
  else for (m++; decimal(m, e) > v; m--);
  return decimal(m, e)
}
