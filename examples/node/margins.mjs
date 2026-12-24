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
 * holdRound holds a round plot, of radius r about cx with its top at t, to
 * the least margins m: [cx, t, r]. Where it lies outside them it is the
 * largest that fits, no larger than it was and no smaller than least, in the
 * middle of the room they leave. ratio is its height over its width: 1 for a
 * circle, half for the upper half of one.
 */
export function holdRound(m, width, height, [cx, t, r], ratio, least) {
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

/** frameOf returns the margins around a plot, [L, T, R, B]. */
export const frameOf = ([L, T, R, B], width, height) => ({ top: T, right: width - R, bottom: height - B, left: L })

/**
 * widest returns the larger of each side of a and b, b's rounded up to the
 * two decimals that data-hp-plot is written with: a chart that is given it
 * then has it exactly, whatever it needs itself.
 */
export function widest(a, b) {
  const up = (side) => Math.min(Math.max(a[side], Math.ceil(b[side] * 100 - 1e-6) / 100), MAX_MARGIN)
  return Object.fromEntries(SIDES.map((side) => [side, up(side)]))
}

/** sameMargins reports whether m, a chart's minMargins or none, are the margins want. */
export const sameMargins = (m, want) => SIDES.every((side) => (m?.[side] ?? 0) === want[side])
