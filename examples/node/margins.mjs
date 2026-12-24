// margins.mjs: chart.minMargins, the least margins around a chart's plot,
// as Go's Chart.MinMargins (plot/margins.go) has them: { top, right, bottom,
// left }, in px, 0 for a side left out. Charts of one size with the same
// ones line up, whatever their labels need; align() (align.mjs) sets them.
// Two that leave no room for a plot between them shrink in proportion, so
// that it keeps 1 px each way.
const MAX_MARGIN = 16383 // two of them and a plot fit in the largest chart
const SIDES = ['top', 'right', 'bottom', 'left']

// holdPair shrinks a and b in proportion until they take at most room.
function holdPair(a, b, room) {
  if (a + b <= room) return [a, b]
  const k = Math.max(room, 0) / (a + b)
  return [a * k, b * k]
}

/** minMargins returns a chart's least margins, or null without any. grows says whether the chart, without a height, is as high as its rows need: it grows with those above and below. */
export function minMargins({ minMargins: m, width = 640, height }, grows = false) {
  if (m == null) return null
  const [top, right, bottom, left] = SIDES.map((side) => {
    const v = m[side] ?? 0
    if (!(typeof v === 'number' && v >= 0 && v <= MAX_MARGIN)) throw new RangeError(`render: minMargins.${side} ${v} is not a number from 0 to ${MAX_MARGIN}`)
    return v
  })
  if (!(top || right || bottom || left)) return null
  const [l, r] = holdPair(left, right, width - 1)
  const [t, b] = grows && height == null ? [top, bottom] : holdPair(top, bottom, (height ?? 320) - 1)
  return { top: t, right: r, bottom: b, left: l }
}

/** holdBox moves the edges of a plot, [L, T, R, B], in to the least margins m, where they lie outside them. The plot keeps 1 px each way. */
export function holdBox(m, width, height, [L, T, R, B]) {
  if (!m) return [L, T, R, B]
  const [l, t] = [Math.max(L, m.left), Math.max(T, m.top)]
  return [l, t, Math.max(Math.min(R, width - m.right), l + 1), Math.max(Math.min(B, height - m.bottom), t + 1)]
}

/**
 * holdRound holds a round plot about cx with its top at t to the least
 * margins m: [cx, t, r]. Where it lies outside them it is the largest that
 * fits, no larger than it was, in the middle of the room they leave. round is
 * what the plot of a pie, a gauge or a radar asks of its chart: { r (the
 * radius of its box, the largest the chart has room for), least (the smallest
 * there is, whatever the room), ratio (the height of the box over its width:
 * 1 for a circle, half for the upper half of one), room(r) (where in the
 * chart, [x0, y0, x1, y1], the box may stand when it has radius r, what is
 * written around it having its own room: a smaller radar's names do not come
 * in as far as its rim does) }.
 */
export function holdRound(m, width, height, { r, least, ratio }, cx, t) {
  if (!m) return [cx, t, r]
  const [x0, x1, y0, y1] = [m.left, width - m.right, m.top, height - m.bottom]
  if (cx - r >= x0 && cx + r <= x1 && t >= y0 && t + 2 * r * ratio <= y1) return [cx, t, r]
  const held = Math.max(Math.min(r, (x1 - x0) / 2, (y1 - y0) / (2 * ratio)), least)
  const high = 2 * held * ratio
  return [
    Math.max(held, Math.min(width - held, (x0 + x1) / 2)),
    Math.max(0, Math.min(height - high, (y0 + y1 - high) / 2)),
    held,
  ]
}

// roomOf returns where the box of a chart's round plot may stand when it has
// radius r: its room between the least margins, or, along an axis on which
// that does not hold the least box there is, where it is, box.
function roomOf({ margins: m, width, height, round, box }, r) {
  let [x0, y0, x1, y1] = round.room(r)
  if (m) [x0, y0, x1, y1] = [Math.max(x0, m.left), Math.max(y0, m.top), Math.min(x1, width - m.right), Math.min(y1, height - m.bottom)]
  if (x1 - x0 < 2 * round.least) [x0, x1] = [box[0], box[2]]
  if (y1 - y0 < 2 * round.least * round.ratio) [y0, y1] = [box[1], box[3]]
  return [x0, y0, x1, y1]
}

// up and down round to the two decimals that data-hp-plot is written with.
const up = (v) => Math.ceil(v * 100 - 1e-6) / 100
const down = (v) => Math.floor(v * 100 + 1e-6) / 100

/**
 * commonRound returns the least margins that give round plots, of one kind in
 * charts of one size, one box: the largest that every chart has room for, as
 * near the middle of that as whole pixels go. Its radius and place are
 * rounded to two decimals, so that charts that have it already keep it. plots
 * are the charts' { margins (minMargins'), width, height, round (holdRound's),
 * box ([L, T, R, B], where the plot is) }.
 */
export function commonRound(plots) {
  const { width, height, round: { least, ratio } } = plots[0]
  let r = Math.max(down(Math.min(...plots.map(({ box: [L, , R] }) => (R - L) / 2))), least)
  let x0, y0, x1, y1
  for (;;) { // r only falls, by a hundredth or more
    const rooms = plots.map((p) => roomOf(p, r))
    ;[x0, y0] = [0, 1].map((k) => up(Math.max(...rooms.map((b) => b[k]))))
    ;[x1, y1] = [2, 3].map((k) => down(Math.min(...rooms.map((b) => b[k]))))
    const fits = Math.max(down(Math.min(r, (x1 - x0) / 2, (y1 - y0) / (2 * ratio))), least)
    if (fits >= r) break
    r = fits
  }
  // within returns the start of the box, size long, in lo to hi and in a chart full px long, no farther from an edge than a margin may be.
  const within = (lo, hi, size, full) => {
    const v = Math.max(lo, Math.min(hi - size, Math.round((lo + hi - size) / 2)))
    return Math.max(0, Math.min(full - size, Math.max(full - size - MAX_MARGIN, Math.min(MAX_MARGIN, v))))
  }
  const [wide, high] = [2 * r, 2 * r * ratio]
  const [x, y] = [within(x0, x1, wide, width), within(y0, y1, high, height)]
  return { top: y, right: Math.max(width - (x + wide), 0), bottom: Math.max(height - (y + high), 0), left: x }
}

/** frameOf returns the margins around a plot, [L, T, R, B]. */
export const frameOf = ([L, T, R, B], width, height) => ({ top: T, right: width - R, bottom: height - B, left: L })

/**
 * widest returns the larger of each side of a and b, b's rounded up to the
 * two decimals that data-hp-plot is written with: a chart that is given it
 * then has it exactly, whatever it needs itself.
 */
export function widest(a, b) {
  return Object.fromEntries(SIDES.map((side) => [side, Math.min(Math.max(a[side], up(b[side])), MAX_MARGIN)]))
}

/** sameMargins reports whether m, a chart's minMargins or none, are the margins want. */
export const sameMargins = (m, want) => SIDES.every((side) => (m?.[side] ?? 0) === want[side])
