// ring.mjs: arcs of a ring, or of a disc, for pie.mjs, gauge.mjs and radar.mjs, as Go's
// plot/annulus.go writes them. Places on it are in turns, clockwise from 12
// o'clock.
import { num, round2 } from './common.mjs'

/** turn returns the unit vector at t turns clockwise from 12 o'clock, y down, exact at quarter turns so that a half or a quarter has clean edges. */
export function turn(t) {
  const q = t * 4
  if (Number.isInteger(q)) return [[0, -1], [1, 0], [0, 1], [-1, 0]][q % 4]
  return [Math.sin(2 * Math.PI * t), -Math.cos(2 * Math.PI * t)]
}

/** at returns the point at t turns and radius r of the ring { cx, cy }, as it is written. */
export const at = ({ cx, cy }, t, r) => {
  const [dx, dy] = turn(t)
  return [round2(cx + r * dx), round2(cy + r * dy)]
}

/**
 * sector returns the path of the ring { cx, cy, ro, ri } from a to b turns,
 * or '' when it is too thin to draw: its ends, as written, coincide. With ri
 * 0 it is a slice from the centre. An arc that ends where it starts is not
 * drawn, so a whole circle is two halves, and a donut's hole the same the
 * other way round.
 */
export function sector(box, a, b) {
  const { cx, cy, ro, ri } = box
  const pt = ([x, y]) => `${num(x)},${num(y)}`
  const arc = (r, large, sweep, end) => `A${num(r)},${num(r)},0,${large ? 1 : 0},${sweep},${pt(end)}`
  const circle = (r, sweep) => `M${pt([cx, cy - r])}${arc(r, false, sweep, [cx, cy + r])}${arc(r, false, sweep, [cx, cy - r])}Z`
  const hole = ri > 0 ? circle(ri, 0) : ''
  const same = (p, q) => p[0] === q[0] && p[1] === q[1]
  const [p0, p1] = [at(box, a, ro), at(box, b, ro)]
  if (same(p0, p1)) return b - a < 0.5 ? '' : circle(ro, 1) + hole
  const large = b - a > 0.5
  if (ri === 0) return `M${pt([cx, cy])}L${pt(p0)}${arc(ro, large, 1, p1)}Z`
  const [p2, p3] = [at(box, b, ri), at(box, a, ri)]
  // All but a sliver, whose ends coincide on the hole's smaller circle
  // though not on the rim.
  if (large && same(p2, p3)) return `M${pt(p0)}${arc(ro, large, 1, p1)}Z${hole}`
  return `M${pt(p0)}${arc(ro, large, 1, p1)}L${pt(p2)}${arc(ri, large, 0, p3)}Z`
}
