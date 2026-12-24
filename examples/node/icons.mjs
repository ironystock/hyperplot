// icons.mjs: the outlines of a unit chart's icons (units.mjs), as Go's
// Icon.outline draws them, here for its legend's keys too (elements.mjs).
import { num } from './common.mjs'

const dot = (x, y, size) => {
  const [r, mid] = [num(size / 2), num(y + size / 2)]
  return `M${num(x)},${mid}A${r},${r},0,1,1,${num(x + size)},${mid}A${r},${r},0,1,1,${num(x)},${mid}Z`
}

const square = (x, y, size) => {
  const r = 0.15 * size
  const corner = (cx, cy) => `A${num(r)},${num(r)},0,0,1,${num(cx)},${num(cy)}`
  return `M${num(x + r)},${num(y)}H${num(x + size - r)}${corner(x + size, y + r)}V${num(y + size - r)}${corner(x + size - r, y + size)}` +
    `H${num(x + r)}${corner(x, y + size - r)}V${num(y + r)}${corner(x + r, y)}Z`
}

// person's head is a circle of radius 0.22 about (0.5, 0.22), open where it
// meets a neck 0.2 wide; the shoulders' corners have radius 0.24.
const person = (x, y, size) => {
  const at = (u) => u * size
  const [head, r, top] = [at(0.22), at(0.24), y + at(0.48)]
  const shoulder = (cx, cy) => `A${num(r)},${num(r)},0,0,1,${num(cx)},${num(cy)}`
  return `M${num(x + at(0.4))},${num(y + at(0.416))}A${num(head)},${num(head)},0,1,1,${num(x + at(0.6))},${num(y + at(0.416))}` +
    `V${num(top)}H${num(x + at(0.88) - r)}${shoulder(x + at(0.88), top + r)}V${num(y + size)}H${num(x + at(0.12))}` +
    `V${num(top + r)}${shoulder(x + at(0.12) + r, top)}H${num(x + at(0.4))}Z`
}

const ICONS = { dot, square, person }

/** ICON_NAMES are the icons of a unit chart. */
export const ICON_NAMES = Object.keys(ICONS)

/** iconPath is the icon name in the box of size px at (x, y): one closed subpath, by the same commands at any size. */
export const iconPath = (name, x, y, size) => ICONS[name](x, y, size)
