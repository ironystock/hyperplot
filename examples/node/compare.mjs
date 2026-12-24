// compare.mjs: what the charts that compare a few series over the same
// categories share: dumbbells (dumbbell.mjs), diverging bars (diverging.mjs)
// and, for its words, a slope chart (endlabels.mjs).

const GROUPS = {
  dumbbell: { one: 'a dumbbell', chart: 'a dumbbell chart', beside: 'other dumbbells' },
  diverging: { one: 'a diverging bar', chart: 'a diverging bar chart', beside: 'other diverging bars' },
}

/**
 * checkGroup returns the series of a chart that are of type, which share it
 * only with one another and with annotations, and have the same categories
 * in the same order, as Go's checkGroup asks: two of them at least, or none.
 * Of two marks that cannot share, the later is named first.
 */
export function checkGroup(series, type) {
  const group = series.filter((s) => s.type === type)
  if (!group.length) return group
  const say = GROUPS[type]
  const [first] = group
  const other = series.find((s) => s.type !== type)
  if (other) {
    const [a, b] = other.mark > first.mark ? [other, first] : [first, other]
    throw new RangeError(`render: mark ${a.mark} (${a.type}) cannot share a chart with mark ${b.mark} (${b.type}): ${say.one} shares a chart only with ${say.beside}, rules and annotations`)
  }
  for (const s of group) {
    if (s.xs.length !== first.xs.length || s.xs.some((c, i) => c !== first.xs[i])) {
      throw new RangeError(`render: mark ${s.mark} (${type}): x differs from mark ${first.mark}'s; ${type} marks share their categories`)
    }
  }
  if (group.length === 1) throw new RangeError(`render: mark ${first.mark} (${type}): ${say.chart} needs 2 or more ${type} marks`)
  return group
}

/** acrossCats says over which categories a chart runs, with word before them and the x label after their number: " across 12 categories (State) from Ohio to Utah". */
export function acrossCats(word, cats, label) {
  const n = cats.length
  if (!n) return ''
  return ` ${word} ${n === 1 ? '1 category' : `${n} categories`}${label ? ` (${label})` : ''}` +
    (n === 1 ? `, ${cats[0]}` : ` from ${cats[0]} to ${cats[n - 1]}`)
}

/** countChanges says how many of pairs, each [from, to], rise, fall and stay, in the words say gives a count of each: "higher in 8, lower in 3"; those of 0 are left out. */
export function countChanges(pairs, say) {
  const counts = [0, 0, 0]
  for (const [a, z] of pairs) counts[z > a ? 0 : z < a ? 1 : 2]++
  return counts.map((n, i) => n && say[i](n)).filter(Boolean).join(', ')
}
