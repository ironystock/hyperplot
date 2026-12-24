// align.mjs: small multiples, as Go's plot.Align (plot/align.go) makes them.
// align() returns copies of the charts of one figure set to be read side by
// side: one panel per region, host or customer, instead of the ninth series.
//
//   const panels = align([eu, us, apac]).map(render)
//
// Each stays a chart of its own, with its own id, name, table and gestures;
// the page lays them out. What the copies share:
//
//   - The scales of the axes that share names: 'xy' (the default), 'x', 'y'
//     or 'none'. A numeric or time axis gets as its domain or timeDomain the
//     least that holds every chart's own: its data, zero where a chart draws
//     bars, room for bubbles, and a domain that a chart fixes, rounded once.
//     Where the fixed ones hold all the rest, theirs is used as it is.
//     Categories get one x.categories, in which each chart keeps its order as
//     far as they agree. Horizontal charts share them as x, and their values
//     as y. Radars share the scale of their rings, heatmaps their thresholds
//     and rows, and units what an icon stands for, all three as y. Bubbles
//     have one size scale where either is shared. A chart without x values
//     yet is drawn on the axis of the others. The only chart on axes keeps
//     its own.
//   - The slot of each series name, or of each category of a pie, and the
//     shape of each dumbbell's name: a name has one colour in every chart,
//     and a series without one that of its place. At most 8 names in all.
//   - The margins around the plot (minMargins), those of the chart that needs
//     the most, so that plots of charts of one size stand at one place, and
//     those of others start and end as far from the charts' edges: among
//     charts on axes, funnels, heatmaps and units, and among treemaps. A pie,
//     a gauge or a radar has no edge to read along, so those of one kind line
//     up where the charts have one width and height: in one box, the largest
//     that every one of them has room for.
//
// The charts and their marks are not changed; the copies share the data
// columns with them. Align all charts of a figure on every render: when a
// shared domain moves, every panel has changed. Fixed domains, the same in
// every chart, let one panel change alone.
//
// It throws for no charts or more than 64, a chart that render() would throw
// for (naming it: "align: chart 2: …"), and charts that cannot share: x
// values of two kinds, a log and a linear axis, one name pinned to two slots
// or two to one, thresholds that differ, and categories out of the order of a
// waterfall's or a funnel's steps.
import { mergeOrder } from './categories.mjs'
import { aligned, finite, markName, MAX_SERIES, SHARED } from './common.mjs'
import { fillShapes } from './dumbbell.mjs'
import { MAX_CELLS, steps } from './heatmap.mjs'
import { fixedLogDomain } from './log.mjs'
import { commonRound, minMargins, sameMargins, widest } from './margins.mjs'
import { cutsBubble, fitBubbles, KIND_NAMES, layOut, prepare } from './render.mjs'
import { fixedDomain } from './ticks.mjs'
import { wireText } from './wire.mjs'

const MAX_PANELS = 64
// The searches for domains that hold every bubble and for margins that hold
// every label end after so many passes. Both only grow, and settle in two or
// three.
const MAX_PASSES = 8
const SHARES = { xy: ['x', 'y'], x: ['x'], y: ['y'], none: [] }

/** align returns copies of charts (render's input) that share the axes share names: 'xy', 'x', 'y' or 'none'. */
export function align(charts, share = 'xy') {
  if (!Array.isArray(charts) || charts.length < 1 || charts.length > MAX_PANELS) throw new RangeError(`align: takes 1 to ${MAX_PANELS} charts, not ${charts?.length ?? 'none'}`)
  if (!Object.hasOwn(SHARES, share)) throw new RangeError(`align: share ${JSON.stringify(share)} is unknown (${Object.keys(SHARES).join(', ')})`)
  const a = {
    out: charts.map((c) => ({ ...c, marks: [...(c.marks ?? [])] })),
    plans: charts.map((c, i) => within(i, () => prepare(c))), // as they were given
    x: SHARES[share].includes('x'),
    y: SHARES[share].includes('y'),
  }
  if (charts.length === 1) { // it has its own scales, colours and margins already
    if (!a.plans[0].el) within(0, () => layOut(a.plans[0]))
    return a.out
  }
  shareSlots(a)
  shareShapes(a)
  const kind = a.x ? shareKind(a) : null
  if (a.x) shareCategories(a)
  shareDomains(a, kind)
  if (a.y) {
    shareRadars(a)
    shareHeatmaps(a)
  }
  lineUp(a)
  return a.out
}

// problem is an error in chart i of those given to align().
const problem = (i, message) => new RangeError(`align: chart ${i}: ${message}`)

// within runs f, whose errors are chart i's.
function within(i, f) {
  try {
    return f()
  } catch (err) {
    throw new err.constructor(`align: chart ${i}: ${err.message.replace(/^render: /, '')}`, { cause: err })
  }
}

// onAxes returns the indices of the charts that are drawn on axes.
const onAxes = ({ plans }) => plans.map((_, i) => i).filter((i) => !plans[i].el)

const setMark = (chart, k, fields) => { chart.marks[k] = { ...chart.marks[k], ...fields } }

// ---- Names ---------------------------------------------------------------------

// numbered returns a function that gives the names of one chart, in order,
// the key of what a colour stands for: the name and how many before it are
// the same, or for a series without a name its place.
function numbered() {
  const seen = new Map()
  let all = 0
  return (name) => {
    const n = name ? seen.get(name) ?? 0 : all
    seen.set(name, n + 1)
    all++
    return { key: JSON.stringify([name, n]), said: name ? JSON.stringify(name) : `series ${n + 1}` }
  }
}

// colourUses returns the places where chart i uses a slot of the palette:
// { chart, key and said (numbered's), by (the mark, for errors), pin (the
// caller's slot, 0 for none), neutral (whether it is drawn in neutral ink,
// and so takes a slot after all others), set(slot) }. A heatmap has the
// ramp's colours.
function colourUses(i, { out, plans }) {
  const chart = out[i]
  const p = plans[i]
  if (p.type === 'heatmap') return []
  const next = numbered()
  if (p.type === 'pie') {
    const m = chart.marks[0]
    const slots = (m.x.categories ?? []).map((_, j) => m.slots?.[j] || 0)
    setMark(chart, 0, { slots })
    return slots.map((pin, j) => {
      const cat = wireText(m.x.categories[j] ?? '')
      return { chart: i, ...next(cat), by: `${markName(m, 0)}: category ${JSON.stringify(cat)}`, pin, neutral: cat !== '' && cat === wireText(m.other ?? ''), set: (slot) => { slots[j] = slot } }
    })
  }
  const places = p.el ? chart.marks.map((_, k) => ({ mark: k, neutral: false })) : p.series
  return places.map(({ mark: k, neutral }) => {
    const m = chart.marks[k]
    const name = m.name || (m.type === 'gauge' && chart.y?.label) || '' // which then names its series
    return { chart: i, ...next(wireText(name)), by: markName(m, k), pin: m.slot || 0, neutral: Boolean(neutral), set: (slot) => setMark(chart, k, { slot }) }
  })
}

// shareSlots pins every series name to one slot in all charts.
function shareSlots(a) {
  const uses = a.out.flatMap((_, i) => colourUses(i, a)).sort((u, v) => Number(u.neutral) - Number(v.neutral)) // stable
  const slots = new Map() // of each name, 0 for none yet
  const pinned = new Map() // the use that pinned a slot
  for (const u of uses) {
    const slot = slots.get(u.key) ?? 0
    slots.set(u.key, slot)
    if (!u.pin || u.pin === slot) continue
    const was = pinned.get(u.pin) ?? pinned.get(slot)
    if (was) throw problem(u.chart, `${u.by}: slot ${u.pin}, but chart ${was.chart} pins ${was.said} to slot ${was.pin}`)
    slots.set(u.key, u.pin)
    pinned.set(u.pin, u)
  }
  if (slots.size > MAX_SERIES) {
    throw new RangeError(`align: the charts have ${slots.size} series names; at most ${MAX_SERIES} can be told apart by colour, so name each series for what it measures and say in title what sets its chart apart`)
  }
  let free = 1
  for (const [key, slot] of slots) {
    if (slot) continue
    while (pinned.has(free)) free++
    slots.set(key, free++)
  }
  for (const u of uses) u.set(slots.get(u.key))
}

// shareShapes gives the dumbbells of one name one shape in all charts, as
// shareSlots gives them one colour: the symbol the first chart that sets one
// has, or the first that is free in order of appearance. A chart that sets
// another keeps it, and one that has the shape for another name already picks
// its own.
function shareShapes({ out, plans }) {
  const uses = []
  const shapes = new Map()
  const taken = out.map((chart, i) => {
    const seen = new Map()
    const set = new Set()
    for (const { type, mark } of plans[i].series ?? []) {
      if (type !== 'dumbbell') continue
      const { symbol, name } = chart.marks[mark]
      const said = wireText(name || '')
      const n = seen.get(said) ?? 0 // how many before it have the name, or none
      seen.set(said, n + 1)
      const key = JSON.stringify([said, n])
      shapes.set(key, shapes.get(key) || symbol || '')
      if (symbol) set.add(symbol)
      else uses.push({ i, mark, key })
    }
    return set
  })
  const filled = fillShapes([...shapes.values()])
  const shapeOf = new Map([...shapes.keys()].map((key, j) => [key, filled[j]]))
  for (const { i, mark, key } of uses) {
    const symbol = shapeOf.get(key)
    if (taken[i].has(symbol)) continue
    taken[i].add(symbol)
    setMark(out[i], mark, { symbol })
  }
}

// ---- The x axis ----------------------------------------------------------------

// kindOf returns the kind of a chart's x values and what has them, by the
// type of its columns: { kind, by }, or null for a chart that has none, or
// none yet.
function kindOf(p, chart) {
  if (!p.el) return p.declared
  return ['funnel', 'heatmap', 'radar', 'units'].includes(p.type) ? { kind: 'band', by: markName(chart.marks[0], 0) } : null
}

// shareKind checks that the charts have one kind of x values, and gives it to
// those without any, once there is a chart that draws some. It returns it,
// null for none.
function shareKind(a) {
  let first = null
  a.plans.forEach((p, i) => {
    const has = kindOf(p, a.out[i])
    if (!has) return
    first ??= { kind: has.kind, i }
    if (has.kind !== first.kind) throw problem(i, `${has.by} has ${KIND_NAMES[has.kind]} x values, but chart ${first.i} has ${KIND_NAMES[first.kind]}; charts that share x need one kind`)
  })
  if (!first || !a.plans.some((p) => (p.el ? p.type === 'heatmap' || p.cats.length : p.drawn))) return null
  for (const i of onAxes(a)) a.out[i].x = { ...a.out[i].x, [SHARED]: { ...a.out[i].x?.[SHARED], kind: first.kind } }
  return first.kind
}

// shareCategories gives the charts over categories one list of them.
function shareCategories(a) {
  const all = mergeOrder(a.plans.map((p) => (p.el ? p.cats : p.x.cats ?? [])))
  if (!all.length) return
  a.plans.forEach((p, i) => {
    const has = kindOf(p, a.out[i])
    if (has ? has.kind === 'band' : !p.el) a.out[i].x = { ...a.out[i].x, categories: [...all] }
  })
}

// ---- Domains -------------------------------------------------------------------

// union returns the least [lo, hi] that holds the domains, each [lo, hi] or
// null, or null for none.
function union(domains) {
  const some = domains.filter(Boolean)
  return some.length ? [Math.min(...some.map(([lo]) => lo)), Math.max(...some.map(([, hi]) => hi))] : null
}

const ascending = (d) => (d ? [Math.min(...d), Math.max(...d)] : null)
const equal = (a, b) => Boolean(a && b) && a[0] === b[0] && a[1] === b[1]

// fixedOf returns the domain that a chart fixes on an axis whose values are
// of kind, ascending, or null.
function fixedOf(axis, kind) {
  if (kind === 'time') return ascending(axis?.timeDomain)
  if (axis?.log) return fixedLogDomain(axis)
  const d = axis?.domain
  return d && finite(d[0]) && finite(d[1]) ? fixedDomain(axis, '') : null
}

/**
 * jointAsks returns what the charts at is, prepared as plans, ask of an axis
 * ('x' or 'y') whose values are of kind together: { ask (as prepare's, of
 * the extents before they are rounded), domain (the domain the charts that
 * fix one fix, where it holds all the rest, or null) }.
 */
export function jointAsks(plans, axis, kind) {
  const asks = plans.map((p) => ({ fixed: fixedOf(p.chart[axis], kind), ask: p[axis] }))
  const own = asks.filter(({ fixed }) => !fixed).map(({ ask }) => ask).filter((ask) => axis === 'y' || ask.kind === kind)
  const fixed = union(asks.map((a) => a.fixed))
  const all = union([fixed, ...own.map(({ lo, hi }) => (lo !== null && lo <= hi ? [lo, hi] : null))])
  const [lo, hi] = all ?? (axis === 'y' ? [Infinity, -Infinity] : [null, null])
  const some = (f) => own.some((ask) => ask[f])
  const ask = axis === 'y' ? { lo, hi, zero: some('zero'), centred: some('centred') } : { kind, lo, hi, pad: Math.max(0, ...own.map(({ pad }) => pad ?? 0)), whole: some('whole') }
  const holds = equal(all, fixed) && !ask.centred && (!ask.zero || (lo <= 0 && hi >= 0))
  return { ask, domain: holds ? fixed : null }
}

// withAxes returns a copy of the prepared chart p whose axes have other
// fields, where given: x and y, { ask, fields }.
const withAxes = (p, given) => {
  const q = { ...p, chart: { ...p.chart, equalScale: false } }
  for (const [axis, { ask, fields }] of Object.entries(given)) {
    if (ask) q[axis] = ask
    q.chart[axis] = { ...q.chart[axis], ...fields }
  }
  return q
}

// shareDomains gives the charts on axes one y domain, one x domain and one
// size scale of bubbles, each where it is shared. One alone keeps its own.
// kind is that of their x values.
function shareDomains(a, kind) {
  const is = onAxes(a)
  const plans = is.map((i) => a.plans[i])
  if (is.length < 2 || !(a.x || a.y)) return
  const most = Math.max(0, ...plans.map((p) => (p.sized ? p.bubble.top : 0)))
  plans.forEach((p, k) => {
    if (!p.sized || most === 0) return
    p.bubble.top = most
    a.out[is[k]].bubble = { ...a.out[is[k]].bubble, max: most }
  })

  // The axes that are shared, and the kind of their values. Categories have
  // their list already.
  const axes = [...(a.x && (kind === 'linear' || kind === 'time') ? [['x', kind]] : []), ...(a.y ? [['y', 'linear']] : [])]
  plans.forEach((p, k) => {
    for (const [axis, of] of axes) {
      const [log, first] = [p, plans[0]].map(({ chart }) => (chart[axis]?.log ? 'log' : 'linear'))
      if (of !== 'time' && log !== first) throw problem(is[k], `the ${axis} axis is ${log}, but chart ${is[0]}'s is ${first}; charts that share it need one scale`)
    }
  })
  if (!axes.length) return
  if (a.y) {
    const signless = drawsSignless(a, is)
    for (const i of is) a.out[i].y = { ...a.out[i].y, [SHARED]: { ...a.out[i].y?.[SHARED], signless } }
  }

  // Each chart is laid out as if the data of all were its own.
  const shared = axes.map(([axis, of]) => {
    const field = of === 'time' ? 'timeDomain' : 'domain'
    const { ask, domain } = jointAsks(plans, axis, of)
    return { axis, of, field, ask, fixed: domain }
  })
  const joint = plans.map((p) => withAxes(p, Object.fromEntries(shared.map(({ axis, field, ask, fixed }) => [axis, { ask, fields: { [field]: fixed ?? undefined, [SHARED]: undefined } }]))))
  const drawn = joint.map((q) => {
    const box = layOut(q)
    return Object.fromEntries(shared.map(({ axis }) => [axis, scaleOf(box, axis, q)]))
  })
  // The charts' own rounding differs where their plots do, and bubbles that
  // fit one domain may not fit another chart's. So the domain is the union of
  // what they draw, and again of what their bubbles need in that.
  for (let pass = 0; ; pass++) {
    for (const s of shared) unite(a, is, drawn, s)
    if (pass === MAX_PASSES || !refit(a, is, joint, drawn, shared)) return
  }
}

// drawsSignless reports whether the charts at is that draw series all draw
// diverging bars, whose ticks have no sign, or, aligned before, one without
// any draws an axis for them.
function drawsSignless({ plans }, is) {
  const drawn = is.filter((i) => plans[i].series.length)
  if (drawn.length) return drawn.every((i) => plans[i].series[0].type === 'diverging') // which are drawn alone
  return is.some((i) => plans[i].chart.y?.[SHARED]?.signless)
}

// scaleOf returns what a chart laid out draws on an axis: { domain (null for
// none), step (its ticks'), extended (whether its bubbles widened it) }.
function scaleOf(box, axis, { chart }) {
  if (axis === 'y') return { domain: [box.y.y0, box.y.y1], step: box.y.step, extended: box.y.extended }
  if (chart.horizontal) return { domain: null } // its x is its categories
  return { domain: box.x.d0 === null ? null : [box.x.d0, box.x.d1], step: box.x.step, extended: box.x.extended }
}

// unite gives the charts at is the union of the domains they drew on an
// axis. An automatic one ends on the step of the ticks it was rounded to,
// which upright charts keep (sharedStep): those of one size have one plot
// (lineUp), and so the largest step among them, though a legend or a label
// left one more room alone. A horizontal one picks its ticks from the domain,
// as Go does, but where bubbles widened it: then they share the largest.
function unite(a, is, drawn, { axis, field, fixed }) {
  const domain = union(drawn.map((d) => d[axis].domain))
  if (!domain) return
  const largest = new Map() // step of the charts of a size
  const own = drawn.map((d, k) => {
    const { horizontal, width = 640, height = 320, [axis]: given } = a.out[is[k]]
    const before = fixed && equal(aligned(given)?.of, domain) ? given[SHARED].step : 0 // aligned before
    const step = (fixed ? before : !horizontal || d[axis].extended ? d[axis].step : 0) ?? 0
    const size = horizontal ? 'horizontal' : axis === 'x' ? width : height
    largest.set(size, Math.max(largest.get(size) ?? 0, step))
    return size
  })
  drawn.forEach((d, k) => {
    d[axis].domain = domain
    const chart = a.out[is[k]]
    chart[axis] = { ...chart[axis], [field]: [...domain], [SHARED]: { ...chart[axis]?.[SHARED], of: domain, step: largest.get(own[k]) } }
  })
}

// refit widens the domains that the charts drew to hold their bubbles, and
// reports whether it had to. joint are the charts shareDomains laid out.
function refit(a, is, joint, drawn, shared) {
  let widened = false
  joint.forEach((q, k) => {
    if (!q.sized) return
    const out = a.out[is[k]]
    const box = layOut(withAxes(q, Object.fromEntries(shared.map(({ axis }) => [axis, { fields: out[axis] }]))))
    if (!(box.rMax > 0)) return
    for (const { axis, of, fixed } of shared) {
      if (fixed || of === 'time' || (axis === 'x' && out.horizontal)) continue
      const now = scaleOf(box, axis, q)
      const across = axis === 'x' || out.horizontal
      const at = [q.series, axis, ...now.domain, across ? box.R - box.L : box.B - box.T, out[axis]?.log]
      const domain = cutsBubble(...at) ? fitBubbles(...at) : null
      if (!domain) continue
      drawn[k][axis] = { domain, step: now.step, extended: true }
      widened = true
    }
  })
  return widened
}

// ---- Charts of elements --------------------------------------------------------

// shareRadars gives the charts of radars one scale for their rings.
function shareRadars({ out, plans }) {
  const is = plans.map((_, i) => i).filter((i) => plans[i].type === 'radar')
  const scales = is.map((i) => plans[i].scale)
  const fixed = union(scales.map(({ lo, hi, fixed }) => (fixed ? [lo, hi] : null)))
  const auto = scales.filter((s) => !s.fixed && s.values.length)
  const values = union(auto.map((s) => [0, Math.max(0, ...s.values)]))
  const holds = fixed && (!values || (fixed[0] <= values[0] && fixed[1] >= values[1]))
  const domain = holds ? fixed : union([fixed, ...auto.map(({ lo, hi }) => [lo, hi])])
  if (domain) for (const i of is) out[i].y = { ...out[i].y, domain: [...domain] }
}

// shareHeatmaps gives the charts of a heatmap one list of rows and one set of
// thresholds.
function shareHeatmaps({ out, plans }) {
  const is = plans.map((_, i) => i).filter((i) => plans[i].type === 'heatmap')
  if (!is.length) return
  let [edges, from] = [null, 0]
  const values = []
  for (const i of is) {
    const { m, values: own } = plans[i].grid
    if (!m.thresholds?.length) values.push(...(fixedDomain(out[i].y, 'y') ?? own))
    else if (!edges) [edges, from] = [m.thresholds, i]
    else if (edges.length !== m.thresholds.length || edges.some((v, k) => v !== m.thresholds[k])) {
      throw problem(i, `${markName(m, 0)}: thresholds differ from chart ${from}'s; charts that share y colour by one set`)
    }
  }
  edges ??= steps(null, values)
  const rows = mergeOrder(is.map((i) => plans[i].grid.rows))
  for (const i of is) {
    const { m, cols, rows: own, values: vals } = plans[i].grid
    if (edges) setMark(out[i], 0, { thresholds: [...edges] })
    if (own.length === rows.length && own.every((r, k) => r === rows[k])) continue
    // The whole grid, with null where the chart has no value: the cells that
    // a grid without them draws the same way.
    const all = out[i].x?.categories ?? []
    const n = Math.max(all.length, cols.length)
    if (n * rows.length > MAX_CELLS) throw problem(i, `${markName(m, 0)}: with the rows and columns of the other charts, ${rows.length} rows by ${n} columns are ${n * rows.length} cells, more than ${MAX_CELLS}`)
    const given = cols.length ? cols : all
    const at = new Map(own.map((name, r) => [name, r]))
    const cells = rows.flatMap((name) => given.map((col, c) => [col, name, at.has(name) ? vals[at.get(name) * cols.length + c] : null]))
    setMark(out[i], 0, { x: { categories: cells.map(([col]) => col) }, rows: { categories: cells.map(([, name]) => name) }, y: cells.map(([, , v]) => v) })
  }
}

// ---- Margins -------------------------------------------------------------------

// boxOf returns the kind of a chart's plot, which lines up with those of its
// kind: a treemap's, a round one's, which has nothing to line up with in a
// chart of another size, and all others', between rows or columns and their
// labels.
function boxOf({ el, type, round }, { width = 640, height = 320 }) {
  if (round) return `${type} ${width} ${height}`
  return el && type === 'treemap' ? type : 'axes'
}

// lineUp gives the charts whose plots are of one kind the widest margins any
// of them needs, and units one value per icon. Either may take room from a
// plot, and with it change the labels beside it, so it goes on until nothing
// grows. Round plots, which stand in the middle of the room they have, have
// more around them than they need: those get one box instead (lineUpRound).
function lineUp(a) {
  for (let pass = 0; ; pass++) {
    const plans = a.out.map((chart, i) => within(i, () => {
      const p = prepare(chart)
      return p.el ? p : { ...p, frame: layOut(p).frame }
    }))
    const kinds = plans.map((p, i) => boxOf(p, a.out[i]))
    const margins = {}
    plans.forEach((p, i) => {
      if (p.round || kinds.filter((k) => k === kinds[i]).length < 2) return // one alone keeps its own
      margins[kinds[i]] = widest(margins[kinds[i]] ?? { top: 0, right: 0, bottom: 0, left: 0 }, p.frame)
    })
    if (pass === 0) lineUpRound(a, kinds, plans)
    if (pass === MAX_PASSES) return
    const pers = a.y ? plans.flatMap((p) => p.per ?? []) : []
    const per = Math.max(0, ...pers)
    let done = true
    plans.forEach((p, i) => {
      const chart = a.out[i]
      const m = margins[kinds[i]]
      if (m && !sameMargins(chart.minMargins, m)) [chart.minMargins, done] = [{ ...m }, false]
      if (pers.length > 1 && p.type === 'units' && p.asked !== per) {
        chart.marks.forEach((_, k) => setMark(chart, k, { per })) // all of them units
        done = false
      }
    })
    if (done) return
  }
}

// lineUpRound gives the round plots of one kind in charts of one size one box.
function lineUpRound({ out }, kinds, plans) {
  for (const kind of new Set(kinds)) {
    const alike = kinds.flatMap((k, i) => (k === kind && plans[i].round ? [i] : []))
    if (alike.length < 2) continue
    const m = commonRound(alike.map((i) => {
      const { width = 640, height = 320 } = out[i]
      return { margins: minMargins(out[i]), width, height, round: plans[i].round, box: plans[i].box }
    }))
    for (const i of alike) out[i].minMargins = { ...m }
  }
}
