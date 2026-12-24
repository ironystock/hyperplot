// ranges.mjs: the ranges that a bullet and a gauge set a value against
// ("Poor", "Satisfactory", "Good"), as Go's plot/ranges.go has them:
//
//   ranges: [{ to: 150, label: 'Poor' }, { to: 225 }]
//
// Each starts where the one before it ends. They are shades of the text's
// colour, never the series', and the darkest is the first. What a value's
// range is called is a part of its value, so the shades are never the only
// place that says it.
import { finite } from './common.mjs'
import { textPart } from './elements.mjs'
import { wireText } from './wire.mjs'

const MAX_RANGES = 5 // more shades cannot be told apart
const MAX_KEYED = 3 // nor more than this matched with a legend's by eye

/** RANGE_OPACITY[n][i] is the fallback fill-opacity of range i of n (spec §3.4). */
export const RANGE_OPACITY = [
  null, ['0.1'], ['0.14', '0.07'], ['0.14', '0.09', '0.05'], ['0.14', '0.11', '0.08', '0.05'], ['0.14', '0.115', '0.09', '0.065', '0.04'],
]

/** rangeClass is the class of the shade of a mark's range i. */
export const rangeClass = (i) => `hp-range hp-range${i + 1}`

/** checkRanges returns a mark's ranges, [{ to, label }], or null for none; fail(msg) makes the error that names the mark. */
export function checkRanges(ranges, fail) {
  if (!ranges?.length) return null
  if (ranges.length > MAX_RANGES) throw fail(`${ranges.length} ranges; at most ${MAX_RANGES} can be told apart (3 is usual)`)
  ranges.forEach(({ to }, i) => {
    if (!finite(to)) throw fail(`range ${i + 1}'s to is not finite`)
    if (i > 0 && to <= ranges[i - 1].to) throw fail(`range ${i + 1} ends at ${to}, not above range ${i}'s ${ranges[i - 1].to}`)
  })
  return ranges.map(({ to, label }) => ({ to, label: wireText(label ?? '') }))
}

/** rangeAt returns the index of the range that holds v, the first that does not end below it, or ranges.length past the last. */
export function rangeAt(ranges, v) {
  const i = ranges.findIndex((r) => v <= r.to)
  return i < 0 ? ranges.length : i
}

/**
 * rangeText returns what a value in range i reads, or null for a dash: the
 * range's label, or its bounds; "above" the last one, past it. from is where
 * the first range starts, or null for one that starts where the axis does
 * ("up to 150 K"). write is the chart's valueWriter.
 */
export function rangeText(ranges, i, from, write) {
  const last = ranges.at(-1)
  if (i >= ranges.length) return `above ${last.label || write.value(last.to)}`
  return textPart(ranges[i].label || boundsText(i > 0 ? ranges[i - 1].to : from, ranges[i].to, write))
}

/** boundsText writes the values between from and to, "150–225 K", or "−20 to −10 K" from a negative number, whose minus would run into the dash. */
export function boundsText(from, to, write) {
  if (from === null) return `up to ${write.value(to)}`
  return write.number(from) + (from < 0 ? ' to ' : '–') + write.value(to)
}

/** TARGET_KEY is the legend's key (wrapLegend) to the targets. */
export const TARGET_KEY = { name: 'Target', cls: 'hp-target', shape: 'target' }

/** rangeKeys returns the legend's keys to the ranges that have a label: the axis names the bounds of the others. */
export function rangeKeys(ranges) {
  if (!ranges || ranges.length > MAX_KEYED) return []
  return ranges.map((r, i) => ({ name: r.label, cls: rangeClass(i), shape: 'range', opacity: RANGE_OPACITY[ranges.length][i] })).filter((k) => k.name)
}
