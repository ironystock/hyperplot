// treemap.mjs: draws a treemap, the parts of a whole as rectangles whose
// areas are their shares, and its table: a chart in hover mode "el" (spec
// §3.5.1), as Go's plot/treemap.go draws it. render() hands it every chart
// with one.
//
//   { type: 'treemap', name: 'Cloud', x: { categories: ['Compute', 'Storage'] },
//     y: [450, 200], slot: 1, class: '' }
//
// One mark is a flat treemap. Several are its groups, each with a name, a
// colour and a border, whose area is its leaves' sum: there are two levels
// and no deeper ones. Groups keep the order of the marks and leaves that of
// x, in rows that keep the tiles near square (squarify), so a live treemap
// whose order holds keeps its layout; sorted largest first, its tiles are
// squarest.
//
// Each leaf is a row, headed "Cloud, Compute" in a grouped treemap. There
// it is named by two keys: k, the leaf's name, and ky, its group's, which
// tell apart two leaves of one name. A select sends them as hp-x and hp-y
// (readSelect, wire.mjs), and both go into the row's key. A tile under 4 px
// wide or high is not drawn: the keyboard and the table still have it, and
// the description counts it. So are missing and negative sizes, which read
// as no data. Values take y.format, or y.unit, and y.label names them.
//
// Treemaps share a chart with nothing but treemaps: at most 8 of them and
// 500 leaves in all. They have no axes, so log, stack and the like do
// nothing.
import { assignSlots, authorClass, markName, MAX_SERIES, num, round2, validSize, valueNumber } from './common.mjs'
import { elementChart, noData, sizeText, wrapLegend } from './elements.mjs'
import { holdBox, minMargins } from './margins.mjs'
import { shareText } from './pie.mjs'
import { textWidth, truncate } from './textwidth.mjs'
import { wireText, xmlText } from './wire.mjs'

const F = 12 // the font size
const MAX_LEAVES = 500
const MIN_TILE = 4 // px: a smaller one could not be seen between its separators
const [PAD_X, PAD_Y] = [6, 5] // between a tile's corner and its label
const MIN_LETTERS = 3 // the fewest a cut label keeps before its ellipsis
const BOLD = 1.1 // how much wider a group's name, which is semibold, is
const TILE_PAINT = 'fill="currentColor" fill-opacity="0.3" stroke="#fff" stroke-width="1"'

const drawn = ([x0, y0, x1, y1]) => x1 - x0 >= MIN_TILE && y1 - y0 >= MIN_TILE
// boxPath outlines a box, by the same commands for every box, so that CSS
// can interpolate d.
const boxPath = ([x0, y0, x1, y1]) => `M${num(x0)},${num(y0)}H${num(x1)}V${num(y1)}H${num(x0)}Z`

/** planTreemap lays a chart with treemaps out: elementChart's plan. */
export function planTreemap(chart) {
  const { width = 640, height = 320 } = chart
  const groups = check(chart)
  const grouped = groups.length > 1
  const total = groups.reduce((a, g) => a + g.total, 0)
  const name = wireText(chart.y?.label || (grouped ? '' : groups[0].m.name) || '')

  const legend = wrapLegend(grouped ? groups.map((g) => ({ name: g.name, cls: g.cls })) : [], width, height / 2)
  const box = holdBox(minMargins(chart), width, height, [0, legend.height, width, height]).map(round2)
  const boxes = grouped ? squarify(groups.map((g) => (total > 0 ? g.total / total : 0)), box) : [box]
  let small = 0 // leaves too small to draw
  const rows = groups.flatMap((g, group) => {
    // Leaves divide the exact box of their group: rounding comes last, so
    // boxes that share an edge share it still.
    g.tiles = squarify(g.ys.map((v) => (g.total > 0 && validSize(v) ? v / g.total : 0)), boxes[group]).map((b) => b.map(round2))
    g.box = boxes[group].map(round2)
    return g.cats.map((c, j) => {
      const leaf = c || `Item ${j + 1}`
      const has = validSize(g.ys[j])
      const parts = [has ? sizeText(chart, g.ys[j], valueNumber) : null, has && total > 0 ? shareText(g.ys[j] / total) : null]
      if (grouped) parts.push(has && g.total > 0 ? shareText(g.ys[j] / g.total) : null)
      const b = g.tiles[j]
      if (has && total > 0 && !drawn(b)) small++
      return {
        t: grouped ? `${g.name}, ${leaf}` : leaf,
        k: c,
        ...(grouped ? { ky: g.name, heads: [g.name, leaf] } : {}),
        leaf,
        slot: g.slot,
        name,
        parts,
        x: round2((b[0] + b[2]) / 2),
        y: round2((b[1] + b[3]) / 2),
        group,
        cls: 'hp-tile',
        d: drawn(b) ? boxPath(b) : '',
        paint: TILE_PAINT,
      }
    })
  })
  const foot = total > 0 ? [sizeText(chart, total, valueNumber), '100%', ...(grouped ? [undefined] : [])] : null

  // A group's border lies over its tiles, a wider gap than between leaves,
  // in the surface colour; the next group's repaints the edge they share.
  const border = (g) => (grouped && drawn(g.box) ? `<path class="hp-group" d="${boxPath(g.box)}" fill="none" stroke="#fff" stroke-width="3" pointer-events="none"/>` : '')
  return elementChart(chart, {
    width,
    height,
    box,
    desc: describe(groups, rows, name, total, foot, small),
    legend: legend.svg,
    groups: groups.map((g) => ({ name: g.name, keyInput: g.keyInput, cls: g.cls, over: () => border(g) })),
    rows,
    partLabels: ['', 'Share', ...(grouped ? ['Of group'] : [])],
    valueHead: name || 'Value',
    rowHeads: [...(grouped ? ['Group'] : []), chart.x?.label || 'Item'],
    foot,
    // Without data, the outline the tiles would fill.
    grid: total > 0 ? '' : `<path d="${boxPath(box)}" fill="none"/>`,
    labels: total > 0 ? labels(groups, rows, grouped) : noData(box),
  })
}

// check checks the chart's marks, as Go's treemap.build does, and returns
// its groups: { m, cats, ys, total, name, keyInput, slot, cls }.
function check(chart) {
  const marks = chart.marks
  const mi = marks.findIndex((m) => m.type === 'treemap')
  const other = marks.findIndex((m) => m.type !== 'treemap')
  if (other >= 0) {
    const [a, b] = [Math.max(mi, other), Math.min(mi, other)]
    throw new RangeError(`render: ${markName(marks[a], a)} cannot share a chart with ${markName(marks[b], b)}: a treemap shares one only with other treemaps`)
  }
  if (marks.length > MAX_SERIES) throw new RangeError(`render: at most ${MAX_SERIES} series per chart`)
  const seen = new Map()
  const groups = marks.map((m, i) => {
    const fail = (msg) => new RangeError(`render: ${markName(m, i)}: ${msg}`)
    if (!m.x?.categories) throw fail('a treemap needs x categories')
    const css = authorClass(m, i)
    const name = wireText(m.name || '')
    if (marks.length > 1) {
      if (!name) throw fail('a chart with several treemaps needs a name on each')
      if (seen.has(name)) throw fail(`${markName(marks[seen.get(name)], seen.get(name))} has the same name; each group needs its own`)
      seen.set(name, i)
    }
    const cats = m.x.categories.map((c) => wireText(c ?? ''))
    const ys = m.y ?? []
    if (cats.length !== ys.length) throw fail(`x has ${cats.length} values but y has ${ys.length}`)
    const had = new Set()
    for (const c of cats) {
      if (had.has(c)) throw fail(`category ${JSON.stringify(c)} appears more than once`)
      had.add(c)
    }
    return { m, css, cats, ys, total: ys.reduce((a, v) => a + (validSize(v) ? v : 0), 0), name: name || 'Series 1', keyInput: name || '#0' }
  })
  const leaves = groups.reduce((a, g) => a + g.cats.length, 0)
  if (leaves > MAX_LEAVES) throw new RangeError(`render: a treemap of ${leaves} leaves; at most ${MAX_LEAVES} can be drawn, so sum the smallest into one`)
  assignSlots(marks.map((m) => ({ pin: m.slot }))).forEach((slot, i) => {
    const { css } = groups[i]
    Object.assign(groups[i], { slot, cls: `hp-s${slot}${css && ` ${css}`}` })
  })
  return groups
}

// How much worse, relatively, the worst aspect ratio of a row may get
// before the row closes: closer ratios are ties, which keep it open, so
// that a live value's rounding noise cannot flip the layout of equal sizes.
const TIE = 1e-9

/**
 * squarify divides the box [x0, y0, x1, y1] among sizes, 0 or more, in
 * their order, with the squarified layout of Bruls, Huizing and van Wijk:
 * rows run along the shorter side of what is left (down its left when it
 * is square), each taking sizes while its worst aspect ratio does not get
 * worse. A size of 0 joins the open row with an empty box and never closes
 * it. When every size is 0, every box is the box's centre. Boxes that touch
 * share an edge's exact value. Each expression is Go's, term by term, so
 * that the two choose the same rows.
 */
export function squarify(sizes, [x0, y0, x1, y1]) {
  const n = sizes.length
  const rest = new Array(n + 1).fill(0) // rest[i] is the sum of sizes from i on
  for (let i = n - 1; i >= 0; i--) rest[i] = rest[i + 1] + sizes[i]
  if (rest[0] === 0) return sizes.map(() => [(x0 + x1) / 2, (y0 + y1) / 2, (x0 + x1) / 2, (y0 + y1) / 2])
  const out = []
  for (let i = 0; i < n;) {
    const [w, h] = [x1 - x0, y1 - y0]
    const down = w >= h // the row is a column at the left
    const [short, long] = down ? [h, w] : [w, h]
    // The row takes sizes i to j, whose sum is sum and whose last above 0 is last.
    let [j, last, sum, least, most, worst] = [i, i, 0, Infinity, 0, Infinity]
    for (; j < n; j++) {
      const v = sizes[j]
      if (v === 0) continue
      const [s, lo, hi] = [sum + v, Math.min(least, v), Math.max(most, v)]
      const thick = (long * s) / rest[i]
      let ratio = Math.max((short * hi) / s / thick, thick / ((short * lo) / s))
      if (!(ratio < Infinity)) ratio = Infinity // NaN too, of a side of 0
      if (sum > 0 && ratio > worst && ratio > worst * (1 + TIE)) break
      ;[sum, least, most, worst, last] = [s, lo, hi, ratio, j]
    }
    // The row is far wide, or all that is left when it is the last.
    const [near, limit, start, end] = down ? [x0, x1, y0, y1] : [y0, y1, x0, x1]
    const far = rest[last + 1] > 0 ? Math.min(near + (long * sum) / rest[i], limit) : limit
    let [from, done] = [start, 0]
    for (let k = i; k < j; k++) {
      done += sizes[k]
      const to = k >= last ? end : Math.min(start + (short * done) / sum, end)
      out.push(down ? [x0, from, far, to] : [from, y0, to, far])
      from = to
    }
    if (down) x0 = far
    else y0 = far
    i = j
  }
  return out
}

// fitText returns s, cut to fit in room px where it must be, or '' when
// fewer than MIN_LETTERS would be left before the ellipsis.
function fitText(s, size, room) {
  const t = truncate(s, size, room)
  return t !== s && [...t].length <= MIN_LETTERS ? '' : t
}

// labels names the tiles, and the groups at their top left over their
// first tiles: a strip of its own would make a group's area more than its
// share. A tile whose name would meet its group's has it a line lower. The
// text is in full ink, since the usual secondary ink is too faint on a tile.
function labels(groups, rows, grouped) {
  const text = (cls, s, x, y, extra = '') => `<text class="hp-label ${cls}" x="${num(x)}" y="${num(y + F / 2)}" dy="0.32em"${extra} fill="currentColor">${xmlText(s)}</text>`
  const out = []
  groups.forEach((g, group) => {
    const [gx0, gy0, gx1, gy1] = g.box
    let head = null
    if (grouped && gy1 - gy0 >= F + 2 * PAD_Y) {
      const s = fitText(g.name, F * BOLD, gx1 - gx0 - 2 * PAD_X)
      if (s) {
        const [x, y] = [gx0 + PAD_X, gy0 + PAD_Y]
        head = [x, y, x + textWidth(s, F * BOLD) + PAD_X, y + F + 2]
        out.push(text('hp-group-label', s, x, y, ' font-weight="600"'))
      }
    }
    const names = rows.filter((r) => r.group === group).map((r) => r.leaf)
    g.tiles.forEach((b, j) => {
      const s = drawn(b) ? fitText(names[j], F, b[2] - b[0] - 2 * PAD_X) : ''
      if (!s) return
      const x = b[0] + PAD_X
      let y = b[1] + PAD_Y
      if (head && x < head[2] && head[0] < x + textWidth(s, F) && y < head[3] && head[1] < y + F) y = head[3]
      if (y + F + PAD_Y <= b[3]) out.push(text('hp-tile-label', s, x, y))
    })
  })
  return out.join('')
}

// describe says what the treemap has, its groups with their shares (or the
// largest leaf of a flat one), the total, and how many leaves are too small
// to draw and how many have no data.
function describe(groups, rows, name, total, foot, small) {
  const count = (n, one) => `${n} ${one}${n === 1 ? '' : 's'}`
  const ys = groups.flatMap((g) => g.ys)
  let out = `Treemap${name && rows.length ? ` of ${name}` : ''}${rows.length ? `: ${count(rows.length, 'item')}` : ''}`
  if (groups.length > 1) {
    out += ` in ${count(groups.length, 'group')}: ` + groups.map((g) => g.name + (total > 0 ? ` ${shareText(g.total / total)}` : '')).join(', ')
  } else if (total > 0) {
    const largest = ys.reduce((a, v, i) => (validSize(v) && (a < 0 || v > ys[a]) ? i : a), -1)
    out += `, the largest ${rows[largest].t} with ${shareText(ys[largest] / total)}`
  }
  out += '.'
  if (!foot) return `${out} No data.`
  if (foot[0] !== null) out += ` Total ${foot[0]}.`
  if (small) out += ` ${count(small, 'item')} ${small === 1 ? 'is' : 'are'} too small to draw; the table lists every item.`
  const bad = ys.filter((v) => !validSize(v)).length
  return `${out}${bad ? ` ${count(bad, 'item')} with no data.` : ''}`
}
