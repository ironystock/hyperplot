// elements.mjs: what the charts in hover mode "el" (spec §3.5.1) share.
// Their targets are elements, path[data-hp-i], rather than places on an
// axis: a row's reading as its target's title, a legend that wraps, and
// the whole document of a funnel, a treemap, a gauge, a heatmap, a radar or
// a unit chart (elementChart). A pie writes its own (elementPlan), and a horizontal chart (horizontal.mjs) keeps its axes.
import { cell, DASH, dashText, FONT, num, round2, th, valueNumber } from './common.mjs'
import { iconPath } from './icons.mjs'
import { frameOf } from './margins.mjs'
import { symbolKeyPath } from './symbols.mjs'
import { textWidth, truncate } from './textwidth.mjs'
import { joinParts, keys, number, tipsJson, xmlAttr, xmlText } from './wire.mjs'

const F = 12 // the font size
const CLIP_PAD = 6
const DOT_R = 4
const LEGEND_ROW = F + 6 // the height of a legend row

/**
 * reading is what a row says, as the client announces it and a target's
 * title must (spec §3.7): "North: 2025 4, 2026 no data".
 */
export function reading({ t, v }) {
  const said = v.map(([, name, value]) => [name, value === DASH ? 'no data' : value].filter(Boolean).join(' ')).filter(Boolean).join(', ')
  return t && said ? `${t}: ${said}` : t + said
}

/** target writes the target of row i, whose key gives its id: the path d with classes cls and the attributes paint, titled with the row's reading. */
export function target(id, key, i, cls, d, paint, row) {
  return `<path id="${xmlAttr(id)}-e-${key}" class="${cls}" data-hp-i="${i}" d="${d}" ${paint}><title>${xmlText(reading(row))}</title></path>`
}

// The widths of the legend's keys that are not 10 px wide; a title of the
// keys after it (none) has none, so its name stands where a key would.
const KEY_GAP = 6 // between a key and its name
const KEY_WIDTHS = { target: 3, line: 16, dot: 2 * DOT_R, none: -KEY_GAP }

// keySvg draws the key of a legend's item at x, centred on y.
function keySvg({ cls, shape, opacity, icon }, x, y) {
  const c = `class="hp-key ${cls}"`
  if (!shape) return `<rect ${c} x="${num(x)}" y="${num(y - 5)}" width="10" height="10" rx="2" fill="currentColor"${opacity ? ` fill-opacity="${opacity}"` : ''}/>`
  switch (shape) {
    case 'none':
      return ''
    case 'target':
      return `<rect ${c} x="${num(x)}" y="${num(y - 6)}" width="3" height="12" fill="currentColor"/>`
    case 'range': // outlined, as the shade alone may be about as light as the page
      return `<rect ${c} x="${num(x + 0.5)}" y="${num(y - 4.5)}" width="9" height="9" fill="currentColor" fill-opacity="${opacity}" stroke="currentColor" stroke-opacity="0.7"/>`
    case 'nodata': {
      const [x0, x1, y0, y1] = [x + 0.5, x + 9.5, y - 4.5, y + 4.5].map(num)
      return `<path ${c} d="M${x0},${y0}H${x1}V${y1}H${x0}ZM${x0},${y1}L${x1},${y0}" fill="none" stroke="currentColor"/>`
    }
    case 'hollow': // a candle that rose, inset by half its stroke
      return `<rect ${c} x="${num(x + 0.75)}" y="${num(y - 4.25)}" width="8.5" height="8.5" rx="1.5" fill="none" stroke="currentColor" stroke-width="1.5"/>`
    case 'line':
      return `<line ${c} x1="${num(x + 1)}" y1="${num(y)}" x2="${num(x + 15)}" y2="${num(y)}" stroke="currentColor" stroke-width="2" stroke-linecap="round"/>`
    case 'icon':
      return `<path ${c} d="${iconPath(icon, x, y - 5, 10)}" fill="currentColor"/>`
    case 'dot': // as wide as it is, where a circle takes a symbol's room
      return `<circle ${c} cx="${num(x + DOT_R)}" cy="${num(y)}" r="${DOT_R}" fill="currentColor"/>`
    case 'circle':
      return `<circle ${c} cx="${num(x + 5)}" cy="${num(y)}" r="${DOT_R}" fill="currentColor"/>`
  }
  return `<path ${c} d="${symbolKeyPath(shape, x + 5, y, DOT_R)}" fill="currentColor" data-hp-symbol="${shape}"/>`
}

// legendRows lays the legend's items out in rows of the chart's width,
// each name at most max px wide.
function legendRows(items, width, max) {
  let [x, row] = [0, 0]
  const svg = items.map((it) => {
    const { name } = it
    const label = truncate(name, F, max)
    const text = (KEY_WIDTHS[it.shape] ?? 10) + KEY_GAP // where the name starts
    const w = text + textWidth(label, F)
    if (x > 0 && x + w > width) [x, row] = [0, row + 1]
    const y = row * LEGEND_ROW + LEGEND_ROW / 2
    const item = '<g class="hp-legend-item">' + (label === name ? '' : `<title>${xmlText(name)}</title>`) + keySvg(it, x, y) +
      `<text class="hp-legend-label" x="${num(x + text)}" y="${num(y)}" dy="0.32em" fill="currentColor" fill-opacity="0.7">${xmlText(label)}</text></g>`
    x += w + 16
    return item
  }).join('')
  return { svg: `<g class="hp-legend" aria-hidden="true">${svg}</g>`, height: (row + 1) * LEGEND_ROW }
}

/**
 * wrapLegend returns a chart's legend and its height: one { name, cls (the
 * key's classes after hp-key), shape (a dot's symbol, 'target', 'range',
 * 'nodata', 'hollow', 'line', 'dot', 'icon' for its icon, 'none' for a name without a
 * key, or nothing for a swatch), opacity (of a swatch or a range) } per item. Fewer than least need no
 * legend. Where its rows would take more than budget px, the names are cut
 * short, and where they still would it is left out.
 */
export function wrapLegend(items, width, budget, least = 2) {
  const longest = Math.max(40, Math.min(200, width - 24))
  if (items.length < least) return { svg: '', height: 0 }
  return [longest, Math.min(longest, 60)].map((max) => legendRows(items, width, max)).find((l) => l.height <= budget) ?? { svg: '', height: 0 }
}

/** svgHead opens a chart's root, up to and with its defs: a root of mode el has data-hp-plot, the box [L, T, R, B], and no data-hp-x or data-hp-y, but data-hp-x="band" for a grid. clip is how far the marks may pass the box. */
export function svgHead({ id, title = '', animate }, width, height, [L, T, R, B], desc, clip = CLIP_PAD, grid = false) {
  const i0 = xmlAttr(id)
  return `<svg xmlns="http://www.w3.org/2000/svg" id="${i0}" class="hp${animate ? ' hp-anim' : ''}" viewBox="0 0 ${number(width)} ${number(height)}" ` +
    `width="${number(width)}" height="${number(height)}" role="img" aria-labelledby="${i0}-title" aria-describedby="${i0}-desc" tabindex="0" ` +
    `data-hp="1" data-hp-plot="${[L, T, R, B].map(num).join(' ')}"${grid ? ' data-hp-x="band"' : ''} font-family="${FONT}" font-size="${F}">` +
    `<title id="${i0}-title">${xmlText(title)}</title><desc id="${i0}-desc">${xmlText(desc)}</desc>` +
    `<defs><clipPath id="${i0}-clip"><rect x="${num(L - clip)}" y="${num(T - clip)}" width="${num(R - L + 2 * clip)}" height="${num(B - T + 2 * clip)}"/></clipPath></defs>`
}

/** noData is the message of a chart with nothing to draw, in the middle of its box. */
export const noData = ([L, T, R, B]) => `<text class="hp-label hp-empty" x="${num((L + R) / 2)}" y="${num((T + B) / 2)}" dy="0.32em" text-anchor="middle" fill="currentColor" fill-opacity="0.7">No data</text>`

/**
 * elementPlan returns a chart of elements laid out, for render() to write and
 * align() to read: { el: true, type (its marks'), cats (the categories it
 * could share), box ([L, T, R, B], its plot), frame (the margins around it),
 * round (what a round plot asks of the chart: holdRound), draw() }. draw
 * returns { svg, table }.
 */
export const elementPlan = (type, { width, height, box, round, cats = [] }, draw) => ({ el: true, type, cats, box, frame: frameOf(box, width, height), round, draw })

/**
 * elementChart returns the plan (elementPlan) of a chart of elements, whose
 * draw writes it and its table, as Go's writeEl does, from
 *
 *   cats, width, height, box ([L, T, R, B]), round (elementPlan's), desc, legend (wrapLegend's svg);
 *   groups: [{ name, keyInput, cls (after hp-series), draw(key, rowKeys)
 *     and over(key, rowKeys), what it draws under and over its targets }];
 *   rows, in reading order: [{ t, k, ky and heads (the texts of the two row
 *     headers) for rows with two keys, slot, name, parts (null where
 *     missing), or in place of these three values, [[slot, name, value]],
 *     for rows that read several series, x, y (the anchor), group (the index
 *     of the group its target is in, -1 for outside and under them all), d
 *     ('' for no target), cls, paint, over (whether it is drawn after its
 *     group's other targets) }];
 *   partLabels and valueHead, or for rows with values their columns' heads
 *     (heads); rowHeads and foot (the parts of a total row,
 *     undefined for one that takes no total, or null for no row);
 *   cols, for a grid (spec §3.5.1), whose rows are its cells in row-major
 *     order: its number of columns. Its table is a matrix (§3.8);
 *   grid, axes, labels: their svg.
 */
export const elementChart = (chart, e) => elementPlan(chart.marks[0].type, e, () => writeElements(chart, e))

function writeElements(chart, e) {
  const { id, title = '' } = chart
  const i0 = xmlAttr(id)
  const rows = e.rows.map((r) => ({ t: r.t, k: r.k, ...(r.ky ? { ky: r.ky } : {}), v: r.values ?? [[r.slot, r.name, joinParts(r.parts.map((v, j) => [e.partLabels[j], v]))]] }))
  // A row's key is hashed from its k, and with a ky from k, U+001F and ky
  // (spec §4.1); its target and its table row share it.
  const rowKeys = keys(e.rows.map((r) => (r.ky ? `${r.k}\u001f${r.ky}` : r.k)))
  const groupKeys = keys(e.groups.map((g) => g.keyInput))
  const targets = (gi) => [false, true].flatMap((over) => e.rows.map((r, i) => (r.group === gi && r.d && Boolean(r.over) === over ? target(id, rowKeys[i], i, r.cls, r.d, r.paint, rows[i]) : ''))).join('')
  const tips = { mode: 'el', ...(e.cols ? { cols: e.cols } : {}), pts: e.rows.map((r) => [round2(r.x), round2(r.y)]), rows }
  const svg = svgHead(chart, e.width, e.height, e.box, e.desc, undefined, Boolean(e.cols)) + (e.legend ?? '') +
    `<g class="hp-grid" aria-hidden="true" stroke="currentColor" stroke-opacity="0.12">${e.grid ?? ''}</g>` +
    `<g class="hp-marks" clip-path="url(#${i0}-clip)">${targets(-1)}` +
    e.groups.map((g, gi) => `<g id="${i0}-s-${groupKeys[gi]}" class="hp-series ${g.cls}" data-hp-series="${xmlAttr(g.name)}">` +
      `${g.draw?.(groupKeys[gi], rowKeys, rows) ?? ''}${targets(gi)}${g.over?.(groupKeys[gi], rowKeys) ?? ''}</g>`).join('') + '</g>' +
    (e.axes ?? '') +
    // The labels let the pointer through to a target under one.
    `<g class="hp-labels" pointer-events="none" aria-hidden="true">${e.labels}</g>` +
    `<g class="hp-hover" aria-hidden="true"><metadata class="hp-tips">${tipsJson(tips)}</metadata></g></svg>`

  // A column of values without parts has no data-hp-part.
  const partHeads = e.heads ? e.heads.map(th).join('') : e.partLabels.length < 2 ? th(e.valueHead) : e.partLabels.map((l) => `<th scope="col" data-hp-part="${xmlAttr(l)}">${xmlText(l || e.valueHead)}</th>`).join('')
  const rowHead = (s) => `<th scope="row">${xmlText(s)}</th>`
  const span = e.rowHeads.length > 1 ? ` colspan="${e.rowHeads.length}"` : ''
  const start = `<table class="hp-table" id="${i0}-table"><caption>${xmlText(title)}</caption>`
  if (e.cols) return { svg, table: `${start}${matrix(i0, e, rows)}</table>` }
  const table = start +
    `<thead><tr>${e.rowHeads.map(th).join('')}${partHeads}</tr></thead><tbody>` +
    e.rows.map((r, i) => `<tr id="${i0}-r-${rowKeys[i]}">${(r.heads ?? [r.t]).map(rowHead).join('')}${(r.values?.map(([, , v]) => v) ?? r.parts).map((v) => cell(v ?? DASH)).join('')}</tr>`).join('') +
    '</tbody>' + (e.foot ? `<tfoot><tr><th scope="row"${span}>Total</th>${e.foot.map((v) => (v === undefined ? '<td></td>' : cell(v ?? DASH))).join('')}</tr></tfoot>` : '') + '</table>'
  return { svg, table }
}

// matrix writes the table of a grid: a head row of an empty corner and a
// heading per column, and a row per grid row, headed by its ky, whose key
// gives its id.
function matrix(i0, { cols }, rows) {
  const lines = Array.from({ length: rows.length / cols }, (_, r) => rows.slice(r * cols, (r + 1) * cols))
  const lineKeys = keys(lines.map(([first]) => first.ky))
  return `<thead><tr><td></td>${lines[0].map((c) => th(c.k)).join('')}</tr></thead><tbody>` +
    lines.map((line, r) => `<tr id="${i0}-r-${lineKeys[r]}"><th scope="row">${xmlText(line[0].ky)}</th>${line.map((c) => cell(c.v[0][2])).join('')}</tr>`).join('') + '</tbody>'
}

/** textPart is a value's part, or null, no value, for a text that a formatter has made a dash of: a table would read it as missing. */
export const textPart = (t) => ([DASH, ''].includes(dashText(t).trim()) ? null : t)

/**
 * valueWriter returns how the marks since the bullet write their values:
 * number(v), y.format's text or the number alone; value(v), with y.unit when
 * the chart has no format; and part(v), value's as a part (textPart).
 */
export function valueWriter(chart) {
  const { format, unit = '' } = chart.y ?? {}
  const number = (v) => (format ? String(format(v)) : valueNumber(v))
  const value = (v) => number(v) + (format ? '' : unit)
  return { number, value, part: (v) => textPart(value(v)) }
}

/** sizeText writes a funnel's or a treemap's value: y.format's text, or the number and y.unit; null, no value, for a formatter's dash. */
export function sizeText(chart, v, write) {
  const t = chart.y?.format ? chart.y.format(v) : write(v) + (chart.y?.unit ?? '')
  return textPart(String(t))
}
