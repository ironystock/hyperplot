// catseries.mjs: what a radar (radar.mjs) and a unit chart (units.mjs)
// share, as Go's plot/catseries.go does: several series over one list of
// categories, whose rows, one per category, read every series.
import { catList } from './categories.mjs'
import { assignSlots, authorClass, DASH, finite, markName } from './common.mjs'
import { BAND_PAINT } from './rows.mjs'
import { wireText } from './wire.mjs'

/**
 * catSeries checks the marks of a chart, which must all be of one type
 * (alone says why), and returns them as series over the categories cats,
 * x.categories or those of the marks in the order in which they first appear:
 *
 *   { cats, series: [{ m, own (its name, '' for none), name, keyInput,
 *     slot, cls (its key's classes), ys (a value per category, null where
 *     there is none) }] }
 */
export function catSeries(chart, type, alone) {
  const { marks } = chart
  const first = marks.findIndex((m) => m.type === type)
  const other = marks.findIndex((m) => m.type !== type)
  if (other >= 0) {
    const [a, b] = [Math.max(first, other), Math.min(first, other)]
    throw new RangeError(`render: ${markName(marks[a], a)} cannot share a chart with ${markName(marks[b], b)}: ${alone}`)
  }
  const list = catList(chart)
  const cats = list ?? []
  const index = new Map(cats.map((c, i) => [c, i]))
  const lists = marks.map((m, mi) => {
    const fail = (msg) => new RangeError(`render: ${markName(m, mi)}: ${msg}`)
    if (!m.x?.categories) throw fail('needs x categories')
    const xs = m.x.categories.map((c) => wireText(c ?? ''))
    const ys = m.y ?? []
    if (xs.length !== ys.length) throw fail(`x has ${xs.length} values but y has ${ys.length}`)
    if (new Set(xs).size !== xs.length) throw fail('lists a category twice')
    for (const c of list ? [] : xs) if (!index.has(c)) index.set(c, cats.push(c) - 1)
    return { xs, ys, css: authorClass(m, mi) }
  })
  const slots = assignSlots(marks.map((m) => ({ pin: m.slot })))
  const series = marks.map((m, j) => {
    const own = wireText(m.name || '')
    const { xs, ys, css } = lists[j]
    const values = new Array(cats.length).fill(null)
    xs.forEach((c, i) => { if (index.has(c)) values[index.get(c)] = finite(ys[i]) ? ys[i] : null })
    return { m, own, name: own || `Series ${j + 1}`, keyInput: own || `#${j}`, slot: slots[j], cls: `hp-s${slots[j]}${css && ` ${css}`}`, ys: values }
  })
  return { cats, series }
}

/**
 * catRows returns a row (elementChart's) per category, without its place and
 * its target's path: a target outside every group, which so reads every
 * series. drawn says which values are not missing.
 */
export const catRows = ({ cats, series }, drawn, write) => cats.map((c, i) => ({
  t: c,
  k: c,
  values: series.map((s) => [s.slot, s.name, drawn(s.ys[i]) ? write.part(s.ys[i]) ?? DASH : DASH]),
  group: -1,
  cls: 'hp-hit',
  paint: BAND_PAINT,
}))

/** catTitle is the native title of what a series draws for a row, whose value it is given with ([slot, name, value]). */
export const catTitle = (row, [, name, value]) => `${name} · ${row.t}: ${value === DASH ? 'no data' : value}`

/** seriesPhrase names the series of a description: " of Women", " with 2 series: Women, Men", or "" for one without a name. */
export const seriesPhrase = (series) => (series.length === 1 ? series[0].own && ` of ${series[0].own}`
  : ` with ${series.length} series: ${series.map((s) => s.name).join(', ')}`)

/** describeValues is what a description says of values, of which there is one at least. */
export function describeValues(values, write) {
  const [lo, hi] = values.reduce(([a, b], v) => [Math.min(a, v), Math.max(b, v)], [Infinity, -Infinity])
  return lo === hi ? ` Every value is ${write.value(lo)}` : ` Values ${write.number(lo)} to ${write.value(hi)}`
}

/** plural writes a count of things: "1 value", "2 values". */
export const plural = (n, thing) => `${n} ${thing}${n === 1 ? '' : 's'}`
