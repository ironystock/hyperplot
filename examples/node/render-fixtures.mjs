// render-fixtures.mjs renders the conformance fixtures this example's
// renderer supports, so a checker can test the output against each
// fixture's checks.json (spec/conformance/README.md).
//
//   node examples/node/render-fixtures.mjs OUT
//
// writes OUT/<fixture>/chart.svg and table.html (or frame-*.svg for the
// slide fixture, and panel-1.svg and panel-1-table.html on for multiples).
// Every fixture of spec 1 but markers-time, above-time,
// keyorder-xy and bar-keys-band is supported: line-time, empty, bars-band, escaping, collisions, scatter-xy, slide, waterfall-band (a
// waterfall's type "waterfall" and its "totals"), box-band (a box's
// type "box" with "samples" or "stats", and "minMax"), candle-time (a
// candle's type "candle" with "open", "high", "low" and "close") and
// series-class (a mark's author "class"), annotations-time and
// annotations-linear (the annotation marks "rulex", "spanx" and "spany",
// with "from", "to" and "labels"), bubble-xy (a dot's "size", null
// where missing, and the chart's "bubble" with "max", "radius", "label"
// and "unit"), annotations-shape (the annotation mark "shape", with
// "figures", "fill", "class" and at most one of "labels"),
// cells-xy (the data mark "cells", with "x0", "y0", "cellSize", "cols",
// "values", null where missing, "thresholds", "headings" and "texts", and
// a shape with "over" in g.hp-overlay), dot-keys-xy, dot-keys-x and
// dot-symbols-xy (a dot's "classes", "keys", "symbol" and "symbols"), log-y
// and log-x (an axis's "log"), bins-linear and bins-time (the data mark
// "bins", with "edges"), pie-el (the mark "pie", with "hole", "other",
// "slots" and "noLabels"), hbar-el (the chart's "horizontal"), funnel-el
// (the mark "funnel"), treemap-el (the mark "treemap", one per group),
// bullet-band and bullet-el (the data mark "bullet", with "target", null
// where missing, and "ranges"), gauge-el (the mark "gauge", with "value",
// "min", "max", "target" and "ranges"), heatmap-el (the mark "heatmap",
// with "rows", "thresholds" and "showValues"), radar-el (the mark "radar",
// with "fill"), units-el (the mark "units", with "per" and "icon"),
// dumbbell-band (the data mark "dumbbell", with "symbol"), slope-band (a
// line's "points" and "endLabels"), diverging-band (the data mark
// "diverging", with "neutral") and multiples (a figure's "panels", aligned
// on the axes that "share" names: align.mjs).
// A fixture that sets a field this renderer does
// not read is skipped: markers-time, whose dot
// sets "valueTexts" and "omitMissing": this renderer lists every series
// in every row and formats every value, as spec §3.5 allows. So is
// above-time, whose dot sets "above": this renderer draws every series
// in g.hp-marks, as spec §3.3 allows. So is bar-keys-band, whose bars set
// "keys": this renderer reads a dot's keys only, and spec §3.5 makes them
// optional.
// So is keyorder-xy, whose chart sets "keyOrder": this renderer writes no
// "ko", so the client steps left to right, which spec §3.5 allows.
import { mkdirSync, readFileSync, readdirSync, writeFileSync, existsSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { align } from './align.mjs'
import { render } from './render.mjs'
import { parseTimeValue } from './wire.mjs'

const fixtures = fileURLToPath(new URL('../../spec/conformance/', import.meta.url))

/**
 * chartFromInput turns a fixture's chart description into render()'s
 * input: RFC 3339 times become epoch ms, in a mark's x, in a bins' edges
 * and in a spanx's from and to. Everything else, a dot's size, the
 * chart's bubble, a cells mark and a shape's over included, is render()'s
 * input as it is.
 */
export function chartFromInput(c) {
  const ms = (list) => list.map((s) => parseTimeValue(s))
  return {
    ...c,
    x: c.x?.timeDomain ? { ...c.x, timeDomain: ms(c.x.timeDomain) } : c.x,
    marks: (c.marks ?? []).map((m) => {
      const out = { ...m }
      for (const f of ['x', 'edges', 'from', 'to']) if (m[f]?.times) out[f] = { ...m[f], times: ms(m[f].times) }
      return out
    }),
  }
}

/**
 * supported reports whether render() can draw a fixture's chart: lines,
 * areas, dots (with or without size: bubble-xy) and candles on times,
 * floats or categories, bars, waterfalls, boxes, bullets, dumbbells,
 * diverging bars, pies, funnels, treemaps, heatmaps, radars and units on
 * categories, gauges (which have no x),
 * bins (which have edges in place of x), cells
 * (which have no x: their grid's centres are linear), rules, and the
 * annotations rulex, spanx, spany and shape (under the data, or over it).
 * Any data mark or annotation may carry a class (series-class); render()
 * validates it, a shape's figures, a cells grid, and a dot's size and the
 * chart's bubble scale. A dot's valueTexts and omitMissing (markers-time)
 * and above (above-time), a bar's keys (bar-keys-band) and the chart's
 * keyOrder (keyorder-xy) are not read, so a chart with any of them is not
 * supported.
 */
export function supported(c) {
  return !('keyOrder' in c) && (c.marks ?? []).every((m) => !('valueTexts' in m || 'omitMissing' in m || 'above' in m || (m.type !== 'dot' && 'keys' in m))) &&
    (c.marks ?? []).every((m) => ['rule', 'rulex', 'spanx', 'spany', 'shape', 'cells', 'bins', 'gauge'].includes(m.type) ||
    (['line', 'area', 'dot', 'candle'].includes(m.type) && Boolean(m.x?.times ?? m.x?.floats ?? m.x?.categories)) ||
    (['bar', 'waterfall', 'box', 'bullet', 'dumbbell', 'diverging', 'pie', 'funnel', 'treemap', 'heatmap', 'radar', 'units'].includes(m.type) && Boolean(m.x?.categories)))
}

/**
 * chartsFromInput returns the charts of a fixture's input as [name, chart]:
 * its frames, its panels, aligned and named panel-1 on, or its one chart,
 * named chart.
 */
export function chartsFromInput({ chart, frames, panels, share }) {
  if (panels) return align(panels.map(chartFromInput), share).map((c, i) => [`panel-${i + 1}`, c])
  return Object.entries(frames ?? { chart }).map(([name, c]) => [name, chartFromInput(c)])
}

/** renderFixtures writes every supported fixture under out and returns their names. */
export function renderFixtures(out) {
  const done = []
  for (const name of readdirSync(fixtures).sort()) {
    const file = join(fixtures, name, 'input.json')
    if (!existsSync(file)) continue
    const input = JSON.parse(readFileSync(file, 'utf8'))
    if (![input.chart, ...Object.values(input.frames ?? {}), ...(input.panels ?? [])].every((c) => !c || supported(c))) continue
    mkdirSync(join(out, name), { recursive: true })
    for (const [doc, c] of chartsFromInput(input)) {
      const { svg, table } = render(c)
      writeFileSync(join(out, name, `${doc}.svg`), svg)
      if (input.table) writeFileSync(join(out, name, input.panels ? `${doc}-table.html` : 'table.html'), table)
    }
    done.push(name)
  }
  return done
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const out = process.argv[2]
  if (!out) {
    console.error('usage: node render-fixtures.mjs OUT')
    process.exit(2)
  }
  console.log(`rendered ${renderFixtures(resolve(out)).join(', ')} into ${resolve(out)}`)
}
