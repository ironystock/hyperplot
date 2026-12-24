// categories.mjs: x.categories, the list of a chart's categories and their
// order, as Go's Axis.Categories (plot/categories.go), in place of those its
// marks have in the order in which they first appear:
//
//   x: { categories: ['Mon', 'Tue', 'Wed', 'Thu', 'Fri'] }
//
// A listed category without data keeps its place, and a value in one that is
// not listed is left out, of every sum too. A waterfall and a funnel need
// every step, in their order, since each follows from the one before. A
// chart whose marks have times or floats cannot have a list, and a pie, a
// treemap and a gauge read past it. mergeOrder makes one list of several
// charts', for align().
import { wireText } from './wire.mjs'

/** catList returns chart's x.categories as the client sees them, or null without any. */
export function catList(chart) {
  const list = (chart.x?.categories ?? []).map((c) => wireText(c ?? ''))
  if (!list.length) return null
  if (chart.x.log) throw new RangeError('render: x.categories cannot be combined with x.log')
  const seen = new Set()
  for (const c of list) {
    if (seen.has(c)) throw new RangeError(`render: x.categories lists ${JSON.stringify(c)} more than once`)
    seen.add(c)
  }
  return list
}

const indexOf = (list) => new Map(list.map((c, i) => [c, i]))

/**
 * stepsProblem says what is wrong with a list of categories for a mark over
 * cats whose values each follow from the one before, a waterfall or a funnel:
 * a step it leaves out, or two in another order. It is null for nothing.
 */
export function stepsProblem(cats, list) {
  const at = indexOf(list)
  for (const [i, c] of cats.entries()) {
    if (!at.has(c)) return `x.categories leaves out ${JSON.stringify(c)}; list every step, since each follows from the one before`
    if (i > 0 && at.get(c) < at.get(cats[i - 1])) {
      return `x.categories lists ${JSON.stringify(c)} before ${JSON.stringify(cats[i - 1])}; keep the order of the steps, since each follows from the one before`
    }
  }
  return null
}

/** spread returns the value of each category of list, null for one that cats, whose values ys are, does not have. */
export function spread(cats, ys, list) {
  const at = indexOf(cats)
  return list.map((c) => ys[at.get(c)] ?? null)
}

// The columns of a series with an entry per point.
const COLUMNS = ['ys', 'base', 'labels', 'totals', 'size', 'classes', 'keys', 'symbols', 'target', 'samples', 'stats', 'open', 'high', 'low']

/**
 * useCatList makes list the categories of a chart's series (render's): each
 * keeps its points in them, in their order, and nothing after it sees another
 * category. The marks' own columns are not changed.
 */
export function useCatList(series, list) {
  const at = indexOf(list)
  for (const s of series) {
    s.xs = s.xs.map(wireText)
    if (s.type === 'waterfall') {
      const problem = stepsProblem(s.xs, list)
      if (problem) throw new RangeError(`render: mark ${s.mark} (waterfall): ${problem}`)
    } else if (s.type === 'dumbbell' || s.type === 'diverging') {
      // Read side by side, by position: a value per category.
      ;[s.xs, s.ys] = [list, spread(s.xs, s.ys, list)]
    } else {
      const places = s.xs.map((c) => at.get(c))
      if (places.every((j, i) => j !== undefined && (i === 0 || j >= places[i - 1]))) continue
      const keep = places.map((_, i) => i).filter((i) => places[i] !== undefined).sort((a, b) => places[a] - places[b]) // stable
      for (const f of ['xs', ...COLUMNS]) if (Array.isArray(s[f])) s[f] = keep.map((i) => s[f][i])
    }
  }
}

/**
 * mergeOrder returns the distinct strings of lists in one order, in which
 * every list keeps its own, so that months stay in order when each list lacks
 * some of them. Where two lists contradict each other, the earlier one wins.
 */
export function mergeOrder(lists) {
  const all = insertOrder(lists)
  const at = indexOf(all)
  if (lists.every((list) => list.every((c, i) => i === 0 || at.get(list[i - 1]) <= at.get(c)))) return all

  // before[i] is the set of strings that come before all[i], as bits, by the
  // lists read so far and what follows from them.
  const words = Math.ceil(all.length / 32)
  const before = all.map(() => new Uint32Array(words))
  const has = (set, i) => ((set[i >>> 5] >>> (i & 31)) & 1) === 1
  for (const list of lists) {
    for (let k = 1; k < list.length; k++) {
      const [a, b] = [at.get(list[k - 1]), at.get(list[k])]
      if (a === b || has(before[a], b) || has(before[b], a)) continue // an earlier list has them so, or the other way round
      before.forEach((set, i) => {
        if (i !== b && !has(set, b)) return
        set[a >>> 5] |= 1 << (a & 31)
        for (let w = 0; w < words; w++) set[w] |= before[a][w]
      })
    }
  }
  // Each string in turn, after those that come before it.
  const placed = new Uint32Array(words)
  const lacking = (i) => {
    for (let w = 0; w < words; w++) {
      const rest = before[i][w] & ~placed[w]
      if (rest) return 32 * w + 31 - Math.clz32(rest & -rest)
    }
    return -1
  }
  const out = []
  all.forEach((_, i) => {
    const todo = has(placed, i) ? [] : [i]
    while (todo.length) {
      const last = todo.at(-1)
      const first = lacking(last)
      if (first >= 0) {
        todo.push(first)
        continue
      }
      placed[last >>> 5] |= 1 << (last & 31)
      out.push(all[todo.pop()])
    }
  })
  return out
}

// insertOrder returns the distinct strings of lists. The first list keeps its
// order; a string that is new in a later one goes straight after the one
// before it there, or, at the start of the list, before the next one known. A
// list may tell too late what comes first of two strings that the lists
// before it left open: mergeOrder puts that right.
function insertOrder(lists) {
  const ring = {} // the strings, as nodes from ring.next to ring.prev
  ring.next = ring.prev = ring
  const nodes = new Map()
  for (const list of lists) {
    const known = list.find((c) => nodes.has(c))
    let last = known === undefined ? ring.prev : nodes.get(known).prev
    for (const c of list) {
      if (!nodes.has(c)) {
        const node = { c, prev: last, next: last.next }
        last.next.prev = node
        last.next = node
        nodes.set(c, node)
      }
      last = nodes.get(c)
    }
  }
  const out = []
  for (let node = ring.next; node !== ring; node = node.next) out.push(node.c)
  return out
}
