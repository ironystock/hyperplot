// bins.mjs: the intervals of a bins mark (a histogram; spec §3.3), as
// Go's plot/bins.go checks and words them. A bins has the edges of its
// intervals in place of x values, one more than y; the centres of the
// intervals are its x values, by which rows, ids and matching across
// series go. render.mjs draws the bars.
import { finite } from './common.mjs'
import { number, timeValue } from './wire.mjs'

const DAY = 86_400_000

/**
 * checkBins checks the edges of the bins mark m, { floats: [...] } or
 * { times: [...] }, and returns { kind, edges, xs }: 'linear' or 'time',
 * the edges, and the centres. Edges must be finite, strictly increasing
 * and evenly spaced (times exactly, floats to one part in 1e9 and the
 * rounding of the edges themselves). Without y values there may be no
 * edges, or one: edges is then null, and so is kind without a column.
 * fail makes the error.
 */
export function checkBins(m, fail) {
  const kind = m.edges?.times ? 'time' : m.edges?.floats ? 'linear' : null
  const e = m.edges?.times ?? m.edges?.floats ?? []
  const n = (m.y ?? []).length
  if (m.edges != null && kind === null) throw fail('edges must be floats or times')
  if (n === 0 && e.length <= 1) return { kind, edges: null, xs: [] }
  if (e.length !== n + 1) throw fail(`edges has ${e.length} values; want ${n + 1} (one more than y)`)
  const text = kind === 'time' ? timeValue : number
  e.forEach((v, i) => {
    if (!finite(v)) throw fail(`edges[${i}] ${v} must be finite and within ±1e300`)
    text(v) // a time outside years 1 to 9999 throws
    if (i > 0 && !(v > e[i - 1])) throw fail(`edges must increase (edge ${i}, ${text(v)}, is not above edge ${i - 1}, ${text(e[i - 1])})`)
  })
  const w = e[1] - e[0]
  const tol = kind === 'time' ? 0 : 1e-9 * w + 2 ** -50 * Math.max(Math.abs(e[0]), Math.abs(e[n]))
  const xs = e.slice(1).map((b, i) => {
    if (Math.abs(b - e[i] - w) > tol) throw fail(`edges must be evenly spaced (interval ${i} is ${number(b - e[i])} wide, interval 0 is ${number(w)})`)
    const mid = (e[i] + b) / 2
    if (!(mid > e[i] && mid < b)) throw fail(`interval ${i}, from ${text(e[i])} to ${text(b)}, is too narrow to have a centre`)
    return mid
  })
  return { kind, edges: e, xs }
}

/** sameEdges reports whether two edge columns hold the same values. */
export const sameEdges = (a, b) => a.length === b.length && a.every((v, i) => v === b[i])

/** binAt returns the interval of edges that holds v, from its first edge up to its second (the last one closed), or -1. */
export function binAt(edges, v) {
  const last = edges.length - 1
  if (v === edges[last]) return last - 1
  const i = edges.findIndex((e) => e > v)
  return i > 0 ? i - 1 : -1
}

// dashed joins the ends of a range with an en dash, spaced when either end
// holds a space, and writes ends that read alike once.
const dashed = (a, b) => (a === b ? a : /\s/.test(a + b) ? `${a} – ${b}` : `${a}–${b}`)

/**
 * numberRange heads an interval of a linear axis, with the unit once:
 * "10–20 ms", or "-20 to -10 ms" from a negative number, whose sign would
 * run into the dash. format, when given, writes each end.
 */
export function numberRange(a, b, unit, format) {
  const f = format ?? ((v) => number(Number(v.toPrecision(12))))
  return `${f(a)}${a < 0 ? ' to ' : '–'}${f(b)}${format ? '' : unit}`
}

/**
 * timeRange heads the interval from a to b (epoch ms, UTC) of edges as
 * heading writes a time ("Mar 3, 14:05:00"), without the seconds when
 * every edge is on a minute and with the date once when both ends share it:
 * "Mar 3, 14:05–14:10". Edges between seconds keep their fraction, so that
 * neighbours never read alike. Intervals of whole days read as days, "Mar 3"
 * or "Mar 1 – Mar 7". A format of the page's own writes both ends whole.
 */
export function timeRange(a, b, edges, heading, format) {
  if (format) return dashed(format(a), format(b))
  if ((edges[1] - edges[0]) % DAY === 0 && edges[0] % DAY === 0) return dashed(heading(a).split(', ')[0], heading(b - DAY).split(', ')[0])
  const f = (t) => (edges[0] % 60_000 === 0 && edges[1] % 60_000 === 0 ? heading(t).slice(0, -3) : heading(t) + timeValue(t).slice(19, -1))
  const [from, to] = [f(a), f(b)]
  const [day, clock] = to.split(', ')
  return from.startsWith(`${day}, `) ? `${from}–${clock}` : dashed(from, to)
}

const plural = (n, thing) => `${number(n)} ${thing}${n === 1 ? '' : 's'}`

/** spanWords writes a width of ms in its largest whole unit: "5 minutes", "1 day", "90 seconds". */
export function spanWords(ms) {
  for (const [unit, name] of [[DAY, 'day'], [3_600_000, 'hour'], [60_000, 'minute'], [1000, 'second']]) {
    if (ms % unit === 0) return plural(ms / unit, name)
  }
  return plural(ms, 'millisecond')
}

/** intervals writes a count of intervals. */
export const intervals = (n) => plural(n, 'interval')
