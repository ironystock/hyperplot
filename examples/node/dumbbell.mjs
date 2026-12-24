// dumbbell.mjs: draws dumbbells, a dot per category and series, and a line
// in each category from its lowest dot to its highest, as Go's
// plot/dumbbell.go does. Two to eight marks over the same categories make a
// chart:
//
//   { type: 'dumbbell', name: '2020', x: { categories: ['Ohio', 'Iowa'] }, y: [46, 58] },
//   { type: 'dumbbell', name: '2025', x: { categories: ['Ohio', 'Iowa'] }, y: [58, null] }
//
// A dumbbell is a data mark on category bands, and render.mjs runs its
// stages for it, upright or, with the chart's horizontal, in rows. Its
// values are places, not lengths, so the domain need not hold zero, and may
// be a log one. With exactly two marks the second's values carry the change
// from the first ("58%; Change +12%"). Each mark's dots have a shape of
// their own, so that which end is which never rests on colour: symbol, one
// of a dot's (symbols.mjs), or the first that no other mark has. This file
// holds what is a dumbbell's own; only its last steps know which way the
// chart runs.
import { acrossCats, checkGroup, countChanges } from './compare.mjs'
import { finite, num } from './common.mjs'
import { textPart } from './elements.mjs'
import { dotSvg } from './symbols.mjs'
import { xmlAttr, xmlText } from './wire.mjs'

/** DUMBBELL_R is the radius of a dot, larger than a scatter plot's: there are few, and their shapes must be told apart. */
export const DUMBBELL_R = 5

const RING = 2 // how far a dot's ring reaches
const SHAPES = ['circle', 'diamond', 'square', 'triangle', 'triangle-down', 'x']

/**
 * checkDumbbells checks the dumbbells of a chart (checkGroup), ties the
 * second of two to the first (from), and gives each without a symbol of its
 * own (own is what the mark asks for) its shape (fillShapes): symbol, null for
 * a circle.
 */
export function checkDumbbells(series) {
  const group = checkGroup(series, 'dumbbell')
  if (group.length === 2) group[1].from = group[0]
  const shapes = fillShapes(group.map((s) => s.own))
  group.forEach((s, i) => { if (!s.own) s.symbol = shapes[i] === 'circle' ? null : shapes[i] }) // else its symbol is set
}

/** fillShapes returns names, the shapes of dumbbells, with each '' the first that no other has. A seventh and an eighth start over. */
export function fillShapes(names) {
  let taken = new Set(names)
  let next = 0
  return names.map((name) => {
    if (name) return name
    while (taken.has(SHAPES[next])) next++
    if (next === SHAPES.length) [next, taken] = [0, new Set()] // more marks than shapes
    return SHAPES[next++]
  })
}

/** dumbbellLabels returns the labels of the parts of a dumbbell's values: the second of two has its change, any other a plain value. */
export const dumbbellLabels = (s) => (s.from ? ['', 'Change'] : undefined)

/** dumbbellParts returns the parts of point i of the second of two dumbbells, null where missing: no change without a first value. write is the chart's valueWriter. */
export function dumbbellParts(s, i, write) {
  if (i === undefined || !finite(s.hi[i])) return [null, null]
  const from = s.from.ys[i]
  if (!finite(from)) return [write.part(s.ys[i]), null]
  const change = s.ys[i] - from
  const t = write.part(change)
  return [write.part(s.ys[i]), t !== null && change > 0 && !t.startsWith('+') ? `+${t}` : t]
}

/** dumbbellKey is the shape of a dumbbell's legend key (wrapLegend): its dots'. */
export const dumbbellKey = (s) => s.symbol ?? 'dot'

// spreadDots returns how far along the categories each series' dot of
// category i stands from the middle of its band: 0, but for dots whose
// middles are within a radius of one another, which stand side by side in
// mark order, step px of room for all of them. Drawn on one another, only
// the last would show.
function spreadDots(series, i, step) {
  const out = series.map(() => 0)
  const at = (k) => series[k].pyHi[i]
  const drawn = series.map((_, k) => k).filter((k) => finite(at(k))).sort((a, b) => at(a) - at(b))
  while (drawn.length) {
    let n = 1
    while (n < drawn.length && at(drawn[n]) - at(drawn[n - 1]) < DUMBBELL_R) n++
    const run = drawn.splice(0, n).sort((a, b) => a - b)
    const apart = Math.min(2 * DUMBBELL_R + RING, step / n)
    if (n > 1) run.forEach((k, j) => { out[k] = (j - (n - 1) / 2) * apart })
  }
  return out
}

/**
 * dumbbellMarks returns what the dumbbells of a chart draw: { links, the
 * line of every category that joins its lowest dot to its highest, in a
 * group of its own under the series, since it is of no one series, which
 * lets the pointer through, and dots(s), the dots of one series }. Both
 * have ids, so that a swap moves them. ctx is { id, turned, step (px from
 * one category to the next), centre(i) (the middle of category i's band),
 * catKeys, title(s, i) (a dot's native title) }; a series' pyHi are its
 * places along the values.
 */
export function dumbbellMarks({ id, turned, step, centre, catKeys, title }, series) {
  const i0 = xmlAttr(id)
  const spread = catKeys.map((_, i) => spreadDots(series, i, step))
  const lines = catKeys.map((key, i) => {
    const places = series.map((s) => s.pyHi[i]).filter(finite)
    const [lo, hi] = [Math.min(...places), Math.max(...places)]
    if (!(lo < hi)) return '' // one dot, none, or all at one value
    const d = turned ? `M${num(lo)},${num(centre(i))}H${num(hi)}` : `M${num(centre(i))},${num(lo)}V${num(hi)}`
    return `<path id="${i0}-l-${key}" class="hp-link" d="${d}" fill="none" stroke="currentColor" stroke-width="1"/>`
  })
  return {
    links: `<g aria-hidden="true" pointer-events="none">${lines.join('')}</g>`,
    dots: (s) => catKeys.map((key, i) => {
      if (!finite(s.pyHi[i])) return ''
      const at = [centre(i) + spread[i][series.indexOf(s)], s.pyHi[i]]
      const [cx, cy] = turned ? at.reverse() : at
      return dotSvg({ id: `${i0}-d-${s.key}-${key}`, symbol: s.symbol, cx, cy, r: DUMBBELL_R, title: xmlText(title(s, i)) })
    }).join(''),
  }
}

/**
 * describeDumbbells says what a chart of dumbbells compares, over which
 * categories, and in how many the second of two marks stands higher, lower
 * and level: " comparing 2020 and 2025 across 4 categories from Ohio to
 * Texas: 2025 is higher in 1, lower in 1, equal in 1. 1 category lacks a
 * value." y is the sentence on the value axis, and none what is said instead
 * of a chart without data.
 */
export function describeDumbbells(series, cats, label, y, none) {
  const names = series.map((s) => s.name)
  let out = names.length === 2 ? ` comparing ${names[0]} and ${names[1]}` : ` comparing ${names.length} series (${names.join(', ')})`
  out += acrossCats('across', cats, label)
  const whole = cats.map((_, i) => series.map((s) => s.hi[i])).filter((vs) => vs.every(finite))
  const list = names.length === 2 && countChanges(whole, [(n) => `higher in ${n}`, (n) => `lower in ${n}`, (n) => `equal in ${n}`])
  if (list) out += `: ${names[1]} is ${list}`
  out += '.'
  if (!series.some((s) => s.at.size)) return `${out}${none}`
  const gaps = cats.length - whole.length
  return `${out}${gaps ? ` ${gaps === 1 ? '1 category lacks' : `${gaps} categories lack`} a value.` : ''} ${y}`
}
