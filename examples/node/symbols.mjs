// symbols.mjs: the outlines a dot may be drawn as in place of a circle
// (spec §3.3), as Go's plot/symbol.go has them. Each has the area of a
// circle of radius 1 and its centroid at the centre, so symbols compare
// with circles of the same r.
import { num } from './common.mjs'

// The offsets, from the area: a square's half side √π/2, a diamond's half
// diagonal √(π/2), an x's arm width √(π/5), a triangle's half side, and
// its centroid to its apex and to its base. Decimals, not computed, so
// that every server writes the same coordinates.
const SQUARE = 0.886227
const DIAMOND = 1.253314
const X = 0.560499
const TRI_HALF = 1.346774
const TRI_APEX = 1.55512
const TRI_BASE = 0.77756
const TRI_SHIFT = (TRI_APEX - TRI_BASE) / 2

// Each symbol: pts, its corners in drawing order for a dot of radius 1;
// reach, from the centre to the farthest corner; mid, the y offset of the
// middle of its height, which centres a legend key. No two have as many
// corners, so the stylesheet's transition of d never turns one symbol into
// another when a morph gives an element another point: the diamond and
// triangle-down list middles of edges too.
const SYMBOLS = {
  square: { reach: DIAMOND, mid: 0, pts: [[-SQUARE, -SQUARE], [SQUARE, -SQUARE], [SQUARE, SQUARE], [-SQUARE, SQUARE]] },
  x: {
    reach: DIAMOND,
    mid: 0,
    // Its arms are thin, so its ring is painted under its fill, outside.
    ringOutside: true,
    pts: [[-X, -2 * X], [0, -X], [X, -2 * X], [2 * X, -X], [X, 0], [2 * X, X], [X, 2 * X], [0, X], [-X, 2 * X], [-2 * X, X], [-X, 0], [-2 * X, -X]],
  },
  triangle: { reach: TRI_APEX, mid: -TRI_SHIFT, pts: [[0, -TRI_APEX], [TRI_HALF, TRI_BASE], [-TRI_HALF, TRI_BASE]] },
  'triangle-down': {
    reach: TRI_APEX,
    mid: TRI_SHIFT,
    pts: [[0, TRI_APEX], [-TRI_HALF / 2, TRI_BASE / 2], [-TRI_HALF, -TRI_BASE], [0, -TRI_BASE], [TRI_HALF, -TRI_BASE], [TRI_HALF / 2, TRI_BASE / 2]],
  },
  diamond: { reach: DIAMOND, mid: 0, pts: [[0, -DIAMOND], [DIAMOND, 0], [0, DIAMOND], [-DIAMOND, 0], [-DIAMOND / 2, -DIAMOND / 2]] },
}

/** SYMBOL_NAMES are the names a dot's symbol takes; "circle" stays a circle.hp-dot. */
export const SYMBOL_NAMES = ['circle', ...Object.keys(SYMBOLS)]

/** symbolReach is how far a dot of radius r drawn as the symbol name (null: a circle) reaches from its centre. */
export const symbolReach = (name, r) => (name ? r * SYMBOLS[name].reach : r)

/** ringOutside reports whether the symbol's ring is painted under its fill (paint-order). */
export const ringOutside = (name) => Boolean(SYMBOLS[name].ringOutside)

const outline = (name, cx, cy, r) => SYMBOLS[name].pts.map(([dx, dy], i) => `${i ? 'L' : 'M'}${num(cx + r * dx)},${num(cy + r * dy)}`).join('') + 'Z'

/**
 * symbolPath is the d of a dot of radius r drawn as the symbol name at
 * (cx, cy): M{cx},{cy}H{cx}V{cy}, which draws nothing and by which the
 * client finds the dot's centre (spec §3.3), then the outline.
 */
export const symbolPath = (name, cx, cy, r) => `M${num(cx)},${num(cy)}H${num(cx)}V${num(cy)}${outline(name, cx, cy, r)}`

/**
 * dotSvg writes a dot of radius r at (cx, cy) with a native title (escaped),
 * a circle or, for a symbol, its outline. more is the classes after hp-dot
 * and key the point's data-hp-key, escaped.
 */
export function dotSvg({ id = '', more = '', symbol, cx, cy, r, key = '', title }) {
  const start = `${id && ` id="${id}"`} class="hp-dot${more && ` ${more}`}"`
  const end = `${key && ` data-hp-key="${key}"`}><title>${title}</title>`
  if (!symbol) return `<circle${start} cx="${num(cx)}" cy="${num(cy)}" r="${num(r)}" fill="currentColor" stroke="#fff" stroke-width="2"${end}</circle>`
  return `<path${start} d="${symbolPath(symbol, cx, cy, r)}" fill="currentColor" stroke="#fff" stroke-width="2" stroke-linejoin="round"` +
    `${ringOutside(symbol) ? ' paint-order="stroke"' : ''} data-hp-symbol="${symbol}"${end}</path>`
}

/** symbolKeyPath is the d of a legend key: the outline alone, the middle of its height at cy. */
export const symbolKeyPath = (name, cx, cy, r) => outline(name, cx, cy - r * SYMBOLS[name].mid, r)

/**
 * checkSymbols resolves the symbol and symbols of a dot with n points, as
 * Go's checkSymbols does, into { symbol, symbols }: the series' own symbol
 * and one per point (null for a circle), symbols null when neither is set.
 * '' (or null) in symbols takes the series', "circle" a circle. An unknown
 * name throws, also for a point that is not drawn, and so do symbols on
 * bubbles, whose radius shows their size. fail makes the error.
 */
export function checkSymbols(m, n, fail) {
  if (!m.symbol && m.symbols == null) return { symbol: null, symbols: null }
  if (m.size != null) throw fail('symbol and symbols cannot be combined with size (a bubble is a circle)')
  if (m.symbols != null && (!Array.isArray(m.symbols) || m.symbols.length !== n)) {
    throw fail(`symbols has ${Array.isArray(m.symbols) ? m.symbols.length : 0} values but y has ${n}`)
  }
  const resolve = (name, field) => {
    if (!SYMBOL_NAMES.includes(name)) throw fail(`${field} ${JSON.stringify(name)} is not a symbol (${SYMBOL_NAMES.join(', ')})`)
    return name === 'circle' ? null : name
  }
  const symbol = m.symbol ? resolve(m.symbol, 'symbol') : null
  return { symbol, symbols: Array.from({ length: n }, (_, i) => (m.symbols?.[i] ? resolve(m.symbols[i], `symbols[${i}]`) : symbol)) }
}
