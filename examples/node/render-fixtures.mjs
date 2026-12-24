// render-fixtures.mjs renders the conformance fixtures this example's
// renderer supports, so a checker can test the output against each
// fixture's checks.json (spec/conformance/README.md).
//
//   node examples/node/render-fixtures.mjs OUT
//
// writes OUT/<fixture>/chart.svg and table.html (or frame-*.svg for the
// slide fixture). Every fixture of spec 1 but markers-time, above-time, dot-keys-xy, dot-symbols-xy, keyorder-xy, bar-keys-band, dot-keys-x, log-y, log-x, bins-linear, bins-time, pie-el, hbar-el and funnel-el is supported: line-time, empty,
// bars-band, escaping, collisions, scatter-xy, slide, waterfall-band (a
// waterfall's type "waterfall" and its "totals"), box-band (a box's
// type "box" with "samples" or "stats", and "minMax"), candle-time (a
// candle's type "candle" with "open", "high", "low" and "close") and
// series-class (a mark's author "class"), annotations-time and
// annotations-linear (the annotation marks "rulex", "spanx" and "spany",
// with "from", "to" and "labels"), bubble-xy (a dot's "size", null
// where missing, and the chart's "bubble" with "max", "radius", "label"
// and "unit"), annotations-shape (the annotation mark "shape", with
// "figures", "fill", "class" and at most one of "labels") and
// cells-xy (the data mark "cells", with "x0", "y0", "cellSize", "cols",
// "values", null where missing, "thresholds", "headings" and "texts", and
// a shape with "over" in g.hp-overlay). A fixture with a mark this
// renderer does not draw is skipped (bins-linear and bins-time, whose
// mark is "bins"), and so is markers-time, whose dot
// sets "valueTexts" and "omitMissing": this renderer lists every series
// in every row and formats every value, as spec §3.5 allows. So is
// above-time, whose dot sets "above": this renderer draws every series
// in g.hp-marks, as spec §3.3 allows. So is dot-keys-xy, whose dots set
// "classes" and "keys": this renderer writes no point classes, no
// data-hp-key and no row "p", which spec §3.3 and §3.5 make optional,
// and so are bar-keys-band and dot-keys-x, whose bars and dots set
// "keys": this renderer writes no entry point keys either (§3.5).
// So is dot-symbols-xy, whose dots set "symbol" and "symbols": this
// renderer draws every dot as a circle, as spec §3.3 allows.
// So is keyorder-xy, whose chart sets "keyOrder": this renderer writes no
// "ko", so the client steps left to right, which spec §3.5 allows. So are
// log-y and log-x, whose axes set "log": this renderer draws linear, time
// and band axes only.
// And so are pie-el, hbar-el (whose chart sets "horizontal") and
// funnel-el: this renderer draws no pie, horizontal chart or funnel yet.
import { mkdirSync, readFileSync, readdirSync, writeFileSync, existsSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { render } from './render.mjs'
import { parseTimeValue } from './wire.mjs'

const fixtures = fileURLToPath(new URL('../../spec/conformance/', import.meta.url))

/**
 * chartFromInput turns a fixture's chart description into render()'s
 * input: RFC 3339 times become epoch ms, in a mark's x and in a spanx's
 * from and to. Everything else, a dot's size, the chart's bubble, a cells
 * mark and a shape's over included, is render()'s input as it is.
 */
export function chartFromInput(c) {
  const ms = (list) => list.map((s) => parseTimeValue(s))
  return {
    ...c,
    x: c.x?.timeDomain ? { ...c.x, timeDomain: ms(c.x.timeDomain) } : c.x,
    marks: (c.marks ?? []).map((m) => {
      const out = { ...m }
      for (const f of ['x', 'from', 'to']) if (m[f]?.times) out[f] = { ...m[f], times: ms(m[f].times) }
      return out
    }),
  }
}

/**
 * supported reports whether render() can draw a fixture's chart: lines,
 * areas, dots (with or without size: bubble-xy) and candles on times,
 * floats or categories, bars, waterfalls and boxes on categories, cells
 * (which have no x: their grid's centres are linear), rules, and the
 * annotations rulex, spanx, spany and shape (under the data, or over it).
 * Any data mark or annotation may carry a class (series-class); render()
 * validates it, a shape's figures, a cells grid, and a dot's size and the
 * chart's bubble scale. Bins (bins-linear, bins-time) are not drawn. A
 * dot's valueTexts and omitMissing (markers-time),
 * above (above-time), and a mark's classes and keys (dot-keys-xy,
 * bar-keys-band, dot-keys-x) and a dot's symbol and symbols
 * (dot-symbols-xy) are not read, nor is an axis's log (log-y, log-x) or a
 * chart's horizontal (hbar-el), so a chart with any of them is not
 * supported.
 */
export function supported(c) {
  return !('keyOrder' in c || c.horizontal || c.x?.log || c.y?.log) && (c.marks ?? []).every((m) => !('valueTexts' in m || 'omitMissing' in m || 'above' in m || 'classes' in m || 'keys' in m || 'symbol' in m || 'symbols' in m)) &&
    (c.marks ?? []).every((m) => ['rule', 'rulex', 'spanx', 'spany', 'shape', 'cells'].includes(m.type) ||
    (['line', 'area', 'dot', 'candle'].includes(m.type) && Boolean(m.x?.times ?? m.x?.floats ?? m.x?.categories)) ||
    (['bar', 'waterfall', 'box'].includes(m.type) && Boolean(m.x?.categories)))
}

/** renderFixtures writes every supported fixture under out and returns their names. */
export function renderFixtures(out) {
  const done = []
  for (const name of readdirSync(fixtures).sort()) {
    const file = join(fixtures, name, 'input.json')
    if (!existsSync(file)) continue
    const input = JSON.parse(readFileSync(file, 'utf8'))
    const charts = input.frames ? Object.entries(input.frames) : [['chart', input.chart]]
    if (!charts.every(([, c]) => supported(c))) continue
    mkdirSync(join(out, name), { recursive: true })
    for (const [frame, c] of charts) {
      const { svg, table } = render(chartFromInput(c))
      writeFileSync(join(out, name, `${frame}.svg`), svg)
      if (input.table) writeFileSync(join(out, name, 'table.html'), table)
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
