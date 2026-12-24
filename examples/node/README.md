# hx-plot on Node

A live dashboard served by Node's own `http` module, with no dependencies
and no framework, that speaks the [hx-plot wire spec](../../spec/spec.md) at
[Level 3](../../spec/spec.md#21-server-levels): polled and streamed charts,
brush to zoom and click to drill down, all drawn as SVG by a renderer
of about 7,000 lines of plain JavaScript, comments included.

## Run

Node 22 or later. There is nothing to install.

```sh
node examples/node/server.mjs
node examples/node/server.mjs --addr 127.0.0.1:9000 --speed 10
node examples/node/server.mjs --now 2026-03-03T14:00:00Z
```

Open http://localhost:8080/. `--speed` runs the simulated clock faster
(`10` shows a minute of data in six seconds). `--now` takes an RFC 3339
time with an offset, written with an uppercase `T` and `Z` as the Go
servers require, and starts the clock there; it anchors the clock
rather than freezing it, so the charts keep moving at `--speed`. Every
time is drawn in UTC, so with `--now` a recording looks the same on any
machine. The server logs one line per
request, so you can watch the `304`s go by. Ctrl-C stops it.

The page loads htmx 4.0.2 and its `hx-sse` and `hx-ptag` extensions from
the CDN (pinned, with Subresource Integrity), and the server reads
`hx-plot.js`, `hx-plot-brush.js` and `hx-plot.css` from this repository's
[`client/`](../../client/) directory. A real app installs `htmx-ext-plot`
from npm or loads it from a CDN.

## What to look at

1. **Polls that cost nothing.** Open the developer tools' Network tab. The
   latency chart polls `/charts/latency` every 2 s, but its data moves in
   5 s buckets, so two polls in three come back `304 Not Modified` with no
   body: htmx's `hx-ptag` extension sends the last response's `HX-PTag`,
   and the server answers an unchanged chart with a `304`.
2. **Charts sized by their container.** Every chart request carries
   `hp-w`, the width of its `hx-plot:autosize` container. Make the window
   narrower: the extension dispatches `htmx:plot:resize`, the triggers turn
   it into a request, and the server redraws the chart at the new width.
3. **A sliding window.** When the latency window moves one bucket, the
   line slides left instead of wobbling in place. The Animations panel
   shows the extension's Web Animations on the anchored elements.
4. **Brush to zoom.** Drag across the latency chart (or focus it, press
   Shift+Arrow keys, then Enter). The request carries `hp-chart=latency`,
   `hp-x0` and `hp-x1`; the response is the whole polling element, whose
   `hx-get` now carries `from` and `to`, an `<hx-partial>` for the status
   line, and an `HX-Push-Url` header. The address bar changes, Back undoes
   the zoom, and polls of the zoomed window are all `304`s. The From/To
   form under the chart sends the same request without a pointer.
5. **Server-sent events.** Click `/stream/throughput` in the Network tab
   and open its EventStream view: one message a second with an `id:` and
   the chart and its table split into `data:` lines. The first message
   also carries `retry:`, because hx-sse ignores a `retry:` that arrives
   in a message without data.
6. **Click to drill down.** Click a bar. The request is
   `/detail/requests?hp-chart=requests&hp-x=14:05&hp-series=eu-west&hp-w=…`, and
   the detail for that minute and region lands below. Focus the bar chart,
   use the arrow keys, then press Enter: the keyboard selects a minute, not
   a bar, so the request carries `hp-x` without `hp-series` and the detail
   shows every region for that minute. The minute links
   under the chart are the plain-HTML equivalent (spec §5.5): they send
   the same request without `hp-series`, so they show every region for
   that minute, and they work without JavaScript.
7. **The table equivalent.** Open "View as table" under any chart: it
   updates with the chart, stays open across polls, and keeps its rows,
   which have stable ids.
8. **A strict Content-Security-Policy.** Every response sends one that
   allows no inline script or style, and the Console stays empty. The
   theme links (`?theme=dark`) need no script either.

## Key code

| htmx attribute, header or parameter | Where |
|---|---|
| `hx-get`, `hx-trigger="load delay:1ms, every 2s, htmx:plot:resize"`, `hx-swap="innerMorph"`, `hx-ptag` | [page.mjs](page.mjs): `poller` |
| `HX-PTag` and the bodiless `304` | [server.mjs](server.mjs): `ptag`, `sendTagged`; [wire.mjs](wire.mjs): `bareTag` |
| `hx-plot:autosize` and `hp-w` | [page.mjs](page.mjs): `poller`, `page`; [server.mjs](server.mjs): `chartWidth`; [wire.mjs](wire.mjs): `readSize` |
| `hx-plot:brush`, `htmx:plot:brush`, `hx-sync` | [page.mjs](page.mjs): `page` (the `.zoom` element) |
| `hp-x0`, `hp-x1`, `HX-Push-Url`, `<hx-partial>` | [server.mjs](server.mjs): `latencyRoute`; [charts.mjs](charts.mjs): `zoomWindow`; [wire.mjs](wire.mjs): `brushTimes`, `parseTimeValue` |
| `hx-sse:connect` in a container that fetches it | [page.mjs](page.mjs): `page` (`#throughput-body`), `stream`; [server.mjs](server.mjs): `throughputCard` |
| `text/event-stream`, `retry:`, `id:`, `data:` | [server.mjs](server.mjs): `throughputStream`; [wire.mjs](wire.mjs): `sseMessage` |
| `htmx:plot:select`, `hp-chart`, `hp-x`, `hp-series` | [page.mjs](page.mjs): `page`; [server.mjs](server.mjs): `detailFor`; [charts.mjs](charts.mjs): `findMinute` |
| Links that select without a pointer | [page.mjs](page.mjs): `requestsBody` |
| The chart markup, ids and hover JSON | [render.mjs](render.mjs): `render`; [wire.mjs](wire.mjs): `keys`, `tipsJson` |
| Escaping | [wire.mjs](wire.mjs): `xmlText`, `xmlAttr`; [page.mjs](page.mjs): `html` |
| `Content-Security-Policy` | [server.mjs](server.mjs): `CSP`, `send` |

## How it works

| File | What it does |
|---|---|
| [server.mjs](server.mjs) | the `node:http` server: routes, polling tags, the stream, gesture parameters, flags |
| [page.mjs](page.mjs) | the page and its fragments, written with an `html` tagged template that escapes everything it interpolates |
| [charts.mjs](charts.mjs) | the four charts as data for a time window, and the bounds on zooms and selects |
| [render.mjs](render.mjs) | one frame of a chart as SVG, and its table: lines, areas, bars, dots and rules on a time, linear or band x axis, grouped or stacked, waterfalls (a running total as floating bars, whose values have parts: `Change +30; Total 130`), and box plots (from samples by R-7 quartiles and Tukey's 1.5 IQR fences, with outliers, or from precomputed stats; values in parts: `Low 1; Q1 3.25; Median 5.5; Q3 7.75; High 9; Outliers 1 (40); n 10`), and candlesticks on a time, linear or band x axis (hollow when the candle closes at or above its open, filled when below, OHLC bars when the bodies would be under 5 px; an automatic time or linear x domain widened by half the smallest gap between drawn candles, so that the first and last bodies are whole; in a legend, a hollow "Up" and a filled "Down" key in place of the name; values in parts: `Open 10; High 12; Low 9.5; Close 11.5; Change +1.5`), and annotations: vertical rules (`rulex`), shaded x ranges (`spanx`, at least 1 px wide) and a shaded y range (`spany`) in a clipped `g.hp-annot` with ids `{id}-a-{annKey}`, sliding with the data, joining the automatic domains, labelled where they fit and named in the description, and bubbles: dots with a `size` (`circle.hp-dot.hp-bubble`, the area following the size on one scale for the chart, `bubble: { max, radius, label, unit }`, at most a quarter of the plot's shorter side; a missing or negative size is a missing point; an automatic linear domain kept when every bubble fits inside its rounded ends, else widened just enough, not rounded again (its ticks keep the first layout's step, thinned to every k-th where they would crowd the plot, 0 among them where at least two such ticks keep it) and never across zero, and an automatic time domain padded, so the bubbles fit; values in parts, `42; Requests 200`, with a y and a size part column in the point table), and shapes: lines, circles, arcs and rounded rectangles in data units (`{ type: 'shape', figures: [{ rect: [x0, y0, x1, y1, r] }, { arc: [cx, cy, r, from, to] }, ...], fill, class, labels }`), one id-less `path.hp-shape` per shape under the rules and ranges in `g.hp-annot`, on a linear x, joining the automatic domains, with `equalScale: true` (one x unit as many px as one y unit, on fixed domains, so a circle stays round) and `x: { noLine: true }` (no axis line under a rink's boards), and a shape with `over: true` drawn over the data instead, in `g.hp-overlay` straight after the marks, and cells: a binned heatmap of positions (`{ type: 'cells', name, x0, y0, cellSize, cols, values, thresholds, headings, texts, format }`), one `path.hp-cell.hp-q{N}` per cell with a value, `{id}-c-{seriesKey}-{cellKey}` keyed by its centre, coloured in 2 to 7 steps of the ramp (`hp-q1` to `hp-q7`, with a fallback `fill-opacity`), read in mode `xy` at the cells' centres with slot 0, the legend's ramp keys in place of the series' entry, beside dots only, and dots drawn as symbols (`symbol`, `symbols`), with author classes and keys per point (`classes`, `keys`), and log axes (`x: { log: true }`, `y: { log: true }`), and bins, a histogram on a time or linear x (`{ type: 'bins', name, edges: { floats }, y }`, or `times`), one `path.hp-bar.hp-bin` per interval, keyed by the interval's centre and headed by its range, and bullets (`{ type: 'bullet', name, x: { categories }, y, target, ranges }`), a bar per category against a target and shaded ranges, in parts (`310 K; Target 250 K; Range above Good`), and dumbbells and diverging bars, and lines with `points` (a dot on each point) and `endLabels`. A chart with a pie, a funnel, a treemap, a gauge, a heatmap, a radar or units goes to its own module, and one with `horizontal: true` to [horizontal.mjs](horizontal.mjs) for its layout; any other runs through a pipeline of seven stages, numbered and named as in the [Python example's](../python/render.py) (in camel case): (1) x mappers (time, linear, log, band), (2) y mappers (linear, log), (3) the mark list with one drawer per kind of mark and the annotation layer, (4) the mode chooser and one tips writer per mode, (5) the table writers (flat, with a column per part for a waterfall, a box, a candle or a bubble series, under a colgroup per series when several series have parts, and point, with a y and a size part column when a series is a bubble series), (6) the key-set helper and (7) stacking |
| [pie.mjs](pie.mjs) | a pie or donut and its table, in hover mode `el` ([§3.5.1](../../spec/spec.md#351-targets-mode-el)): `{ type: 'pie', name, x: { categories }, y, hole, other, slots, noLabels }`, one series group with one target per slice, labels around the pie or in columns with leader lines, and a table with a total |
| [horizontal.mjs](horizontal.mjs) | what a chart with `horizontal: true` draws in its own way: bars, boxes, bullets, dumbbells, diverging bars, dots and bubbles on categories that run down the left, over one target per category ([row bands](../../spec/spec.md#351-targets-mode-el)), with upright rules and value ranges, and a clear error for every other mark. Without a `height` the chart is as tall as its rows need |
| [funnel.mjs](funnel.mjs) | a funnel and its table: `{ type: 'funnel', name, x: { categories }, y }`, centred bars with the conversion from the stage before and from the first |
| [treemap.mjs](treemap.mjs) | a treemap and its table: `{ type: 'treemap', name, x: { categories }, y }`, or several, one per group, whose rows have the group as their second key (`ky`, which a select sends as `hp-y`) |
| [bullet.mjs](bullet.mjs) | what a bullet has of its own, upright or horizontal: its checks, parts, legend, description and shapes (the ranges in `g.hp-ranges` under the marks, a bar a third as thick, and a target line that moves with a swap by its id) |
| [gauge.mjs](gauge.mjs) | a gauge and its table: `{ type: 'gauge', name, value, min, max, target, ranges }`, one value on a scale over half a ring, written in the middle over the name of its range |
| [heatmap.mjs](heatmap.mjs) | a heatmap and its matrix table: `{ type: 'heatmap', name, x: { categories }, rows: { categories }, y, thresholds, showValues }`, a cell per row and column coloured in steps of the ramp, whose hover data gives the number of columns (`cols`), so that the arrow keys move in four directions |
| [radar.mjs](radar.mjs) | a radar and its table: `{ type: 'radar', name, x: { categories }, y, fill }`, one to five outlines over 3 to 12 spokes on one scale, whose targets are the wedges around the spokes, so that a row reads every series |
| [units.mjs](units.mjs), [icons.mjs](icons.mjs) | a unit chart and its table: `{ type: 'units', name, x: { categories }, y, per, icon }`, a row of icons per category, each standing for `per` (more when they do not fit, which the legend says), and the outlines of the icons (`dot`, `square`, `person`) |
| [catseries.mjs](catseries.mjs) | what a radar and a unit chart share: several series over one list of categories, and their rows |
| [dumbbell.mjs](dumbbell.mjs) | what dumbbells have of their own, upright or horizontal: `{ type: 'dumbbell', name, x: { categories }, y, symbol }`, two to eight over the same categories, a dot each and a line between the lowest and the highest; with two the second's values carry the change (`58%; Change +12%`), and each has a shape of its own |
| [diverging.mjs](diverging.mjs) | what diverging bars have of their own, upright or horizontal: `{ type: 'diverging', name, x: { categories }, y, neutral }`, one mark per level, stacked away from a centre line, the `neutral` middle one across it, on an axis of magnitudes on both sides |
| [endlabels.mjs](endlabels.mjs) | the name and the value at both ends of a line over categories (`{ type: 'line', …, points: true, endLabels: true }`), moved apart where they would meet, with a line back to their points, under a legend that wraps; over two categories, a slope chart |
| [compare.mjs](compare.mjs) | what dumbbells, diverging bars and slope charts share: marks over the same categories, and the words of their descriptions |
| [ranges.mjs](ranges.mjs) | the ranges of a bullet and a gauge: their checks, shades and legend keys, and what a value in one reads |
| [ramp.mjs](ramp.mjs) | the steps of the ramp that colour cells and heatmaps, their legend keys, and round thresholds |
| [ring.mjs](ring.mjs) | arcs of a ring, for a pie and a gauge, and the places around a radar |
| [align.mjs](align.mjs) | small multiples, as `plot.Align` makes them: `align(charts, share)` returns copies of 1 to 64 charts on the same axes (`'xy'`, the default, `'x'`, `'y'` or `'none'`), with one colour (and one shape, for dumbbells) per series name and plots of one size at one place (in panels of different sizes, equal margins, but pies, gauges and radars line up with those of their size); `align([eu, us]).map(render)` draws them |
| [categories.mjs](categories.mjs) | `x: { categories }` on a chart, the list of its categories and their order: one without data keeps its place, and a value in another is left out; and the one list `align()` makes of several |
| [margins.mjs](margins.mjs) | `minMargins: { top, right, bottom, left }` on a chart: the least room around its plot |
| [elements.mjs](elements.mjs) | what the charts in mode `el` share: the root, the targets, the legend, the hover data and the table |
| [rows.mjs](rows.mjs) | the rows of a horizontal chart and a funnel: their bands, labels and automatic height |
| [ticks.mjs](ticks.mjs) | round steps, ticks and domains of a linear axis |
| [symbols.mjs](symbols.mjs) | the paths of the square, x, triangles and diamond a dot may be drawn as, each with the area of its circle |
| [log.mjs](log.mjs) | what the log mappers use: the mapping, the rounding to 1, 2 or 5 times a power of ten, the ticks, which marks may stand on a log axis, and the values at or below zero, which are missing and counted by the description |
| [bins.mjs](bins.mjs) | the checks on a bins' edges, which interval holds an x, and the words of an interval's range |
| [textwidth.mjs](textwidth.mjs) | text widths from Helvetica's and Arial's advance widths, for the labels of pies, funnels, treemaps, gauges, heatmaps, radars, unit charts and horizontal charts, the legend of a bullet, dumbbells, diverging bars and lines with end labels, end labels and a histogram's left margin; the other charts estimate 6.6 px a character |
| [common.mjs](common.mjs) | the number, text and class helpers that render.mjs and the chart modules share |
| [wire.mjs](wire.mjs) | a port of the spec's [Appendix B](../../spec/spec.md#appendix-b-an-exchange-and-helpers-in-python) helpers (`number`, `timeValue`, `parseTimeValue`, `xmlText`, `tipsJson`, `joinParts`, `sseMessage`, …), the [FNV-1a keys](../../spec/spec.md#appendix-a-fnv-1a-keys), and readers for the `hp-*` parameters |
| [data.mjs](data.mjs) | stand-in data: each value a pure function of its series and time bucket |

There is no JSON API: every response is HTML, and htmx swaps it in. The
server draws each chart, formats every value, and gives every chart, series,
bar and table row a stable id ([§4.1](../../spec/spec.md#41-identity)); the
extension reads the markup and the hover JSON
([§3.5](../../spec/spec.md#35-hover-metadata)) and handles the pointer, the
keyboard, the morph and the slide.

- Polling with tags: [spec §4.5](../../spec/spec.md#45-transports),
  [htmx guide, pattern 1](../../docs/htmx.md#pattern-1-polling-with-content-tags).
- Server-sent events and the stream container:
  [spec §4.5](../../spec/spec.md#45-transports),
  [pattern 2](../../docs/htmx.md#pattern-2-server-sent-events).
- Drill-down: [spec §5.2](../../spec/spec.md#52-select),
  [pattern 5](../../docs/htmx.md#pattern-5-drill-down-on-select).
- Brush to zoom: [spec §5.3](../../spec/spec.md#53-brush) and
  [§5.4](../../spec/spec.md#54-example-brush-to-zoom-a-live-chart),
  [pattern 6](../../docs/htmx.md#pattern-6-brush-to-zoom).
- Sliding windows and the overscan point:
  [spec §4.4](../../spec/spec.md#44-frame-stability),
  [pattern 7](../../docs/htmx.md#pattern-7-sliding-windows).
- Sizes: [spec §4.6](../../spec/spec.md#46-size-parameters),
  [autosize](../../docs/htmx.md#responsive-charts-with-autosize).
- Everything a server must get right, as a checklist:
  [implementing a server](../../docs/implementing-a-server.md#conformance-checklist).
  The [Python example](../python/README.md) is the same server in Python:
  the same routes, chart ids (`latency`, `throughput`, `requests`,
  `detail`) and gesture parameters, so its requests work against this
  server. Its stand-in data differs: Python's latency buckets are 10 s
  (here 5 s, so the `304` ratio differs) and its bars are five-minute
  windows (here one minute).

Times in this example are UTC: row keys and `hp-x0`/`hp-x1` are RFC 3339
times with `Z`, and the zoom form's `datetime-local` values are read as UTC.
`parseTimeValue` also reads them in any IANA time zone, as the spec asks of
a chart drawn in local time.

## Tests

```sh
cd examples/node && node --test
```

`wire.test.mjs` checks the helpers against the spec's examples and every
server case of [`params.json`](../../spec/conformance/params.json).
`render.test.mjs` renders every fixture but `markers-time`, `above-time`, `keyorder-xy` and `bar-keys-band` (`line-time`, `empty`,
`bars-band`, `escaping`, `collisions`, `scatter-xy`, `slide`,
`waterfall-band`, `box-band`, `candle-time`, `series-class`,
`annotations-time`, `annotations-linear`, `bubble-xy`,
`annotations-shape`, `cells-xy`, `dot-keys-xy`, `dot-keys-x`,
`dot-symbols-xy`, `log-y`, `log-x`, `bins-linear`, `bins-time`,
`pie-el`, `hbar-el`, `funnel-el`, `treemap-el`, `bullet-band`,
`bullet-el`, `gauge-el`, `heatmap-el`, `radar-el`, `units-el`,
`dumbbell-band`, `slope-band`, `diverging-band` and `multiples`; `markers-time`'s dot sets
`valueTexts` and `omitMissing`, which this renderer does not read: it
lists every series in every row and formats every value, as spec §3.5
allows; `above-time`'s dot sets `above`, which it does not read either:
it draws every series in `g.hp-marks`, as spec §3.3 allows;
`keyorder-xy`'s chart sets `keyOrder`, which it
does not read: it writes no `ko`, so the client steps left to right, as
spec §3.5 allows; and `bar-keys-band`'s bars set `keys`, which it reads on
dots only: it writes no `data-hp-key` on a bar and no entry keys for it,
as spec §3.3 and §3.5 allow) and runs
their `checks.json` assertions, `should` ones included (all hold but one:
`log-y`'s description is this example's own words), with a small XML
parser and selector matcher in `testing.mjs` (Node has no XML parser built
in). It also tests each stage of the pipeline: every drawer, the mode
chooser, and stacking (bars by category with positive and negative stacks
apart, areas on earlier areas by x), and a waterfall's edge cases: a
skipped step, an opening balance, a pure subtotal, part cells that join
back to each value, and "No data" when every value is missing; and a
box's: R-7 quartiles and Tukey's fences against a table of hand-checked
samples (outliers on both sides, a sample on a fence, a whisker clamped
to the box, n = 1, missing values), stats out of order or with a missing
number, the path's fixed commands, outliers with at most 50 titles, and
the two-row table head whose part cells join back to each value; and a
candle's: drawn, missing and out-of-order candles, ids over the x
values' row keys, the path's fixed commands (hollow up, filled down, a
doji), the width rule (0.6 of the smallest gap, at most 24 px, a single
candle, overscan included) and OHLC bars below 5 px, the automatic x
domain widened by half the smallest gap between drawn candles (time and
linear x; a fixed domain as given), linear x and categories (mode band),
a moving average beside it (the legend's Up and Down keys, part columns
and a plain column), the parts' formatting, and the structure errors; and
a mark's author `class`: on its series group, legend keys and end dot
after the `hp-*` classes, for every kind of mark, normalised, left out of
the ids, and validated as Go validates `Class`; and the annotations:
`g.hp-annot` after the grid, clipped and without `transform`, ids over
the key texts de-duplicated as a key set and without the class, rules on
a half pixel (one on the domain's end inside the clip, its label flipped
left), spans from x(from) at least 1 px wide and to the plot's edge,
overlapping ranges each drawn and reversed ones not, one outside a fixed
domain drawn and clipped with no label and no description, the labels'
greedy placement, the automatic domains they join, a y span on a bar
chart beside a RuleY (which keeps its id-less output), whole bands on
categories, ids stable while a window slides, and the structure errors;
and bubbles: the fixture's radii (r = radius·sqrt(size/max)), parts in
tips, titles and the point table's two part columns joined back to each
value, missing sizes and y values (no circle, no row), the scale's
defaults and validation, an automatic or fixed max, all sizes zero, the
clamp to a quarter of the plot and its description, the fit of
automatic linear x and y domains after rounding (kept when the bubbles
fit, else widened by the pinned r·S/(P − 2R) and not rounded again, the
jump at the threshold, never across zero), the pinned padding of an
automatic time domain (none on fixed domains or categories), plain dots beside bubbles (r 4, a missing size cell), a
bubble series beside a line in mode x (part columns, a repeated x
joined), labels clear of a big bubble, the compact size format, and
unsized output unchanged; and shapes: the fixture's path data, byte for
byte as Go writes it on the reference's plot, and each figure alone (a
line, a circle as two half arcs, arcs counter-clockwise with the large
flag past 180 degrees and a whole turn as the circle, a rectangle's
corners in either order and its radius held to half a side), figures
not drawn (a missing number, a radius not positive, an arc that does
not move forward), id-less paths first in `g.hp-annot` (filled or
stroked, author classes last), a label as a sentence of the description,
the rule's id unchanged beside them, the automatic domains they join
(an arc's quarter points included), a linear x on a chart with no x
values yet, and the structure errors; and `equalScale`: equal px per
unit read back from the root's attributes when the plot is too tall and
when it is too wide, shrinking only and centred, a round circle, a plot
already equal left alone, an empty shot map, the 1 px floor (a plot
that would be narrower or shorter stops at 1 px, centred), and its
errors; and
`x.noLine`, which drops only the axis line; and cells: the fixture's cell
ids, row ids, titles, legend keys, tooltip rows and description equal to
the reference's, each cell's rectangle and the over shape's line where
the frame's own plot box and domains put them, spec §3.3's step table
(a value on a threshold in the step above it), a missing value (no
path, no row) with every other cell keeping its id, a cell outside the
x domain drawn without a row, cells alone (the ramp legend, the `Cell`
column, the whole grid in the automatic domains, slot 0 in every row,
"No data"), the cells' own format, headings and texts (never `y.unit`),
the grid's structure errors and the sharing rules; and shapes with
`over` in `g.hp-overlay`, straight after `g.hp-marks` (an empty group
when they draw nothing, no `g.hp-annot` when every annotation is one).
`symbols.test.mjs`, `log.test.mjs` and `bins.test.mjs` cover what the
fixtures leave out of dot symbols and keys, log axes and bins, the
structure errors included; `pie.test.mjs`, `horizontal.test.mjs`,
`funnel.test.mjs`, `treemap.test.mjs`, `gauge.test.mjs`,
`heatmap.test.mjs`, `radar.test.mjs` and `units.test.mjs` do so for the
charts in mode `el`, and compare their fixtures with the reference byte for byte
(`treemap-el` but for one thousands separator), as `bullet.test.mjs` does
for `bullet-el`; `bullet-band` has the example's own left margin, and so
do the charts of `dumbbell.test.mjs`, `diverging.test.mjs` and
`endlabels.test.mjs`, which test dots at one value, shapes, stacking from
the centre line, and labels moved apart.
`align.test.mjs` holds panels of every kind of mark, frozen, to what they
share: domains, categories, colours, shapes, thresholds, icons and plots,
panels of several sizes, empty ones and pins that conflict included; `categories.test.mjs` covers
`x.categories` and `minMargins`.
`server.test.mjs` starts the server on a free port with a clock the tests
control, and checks the page's CSP, that every chart in every response
parses, the `304`s, zoom, drill-down, the stream, `hp-w`, and that no
parameter causes a `5xx`.

To check the output with the repository's language-neutral checker,
[`spec/hpcheck/`](../../spec/hpcheck/README.md), render the fixtures to
a scratch directory outside the repository and point it at them, or at
the server (`--spawn` starts it on a free port and stops it afterwards):

```sh
out=$(mktemp -d)
node examples/node/render-fixtures.mjs "$out"
python3 spec/hpcheck/hpcheck.py fixtures --out "$out" --require line-time,empty,bars-band,escaping,collisions,scatter-xy,waterfall-band,box-band,candle-time,series-class,annotations-time,annotations-linear,bubble-xy,annotations-shape,cells-xy,dot-keys-xy,dot-keys-x,dot-symbols-xy,log-y,log-x,bins-linear,bins-time,pie-el,hbar-el,funnel-el,treemap-el,bullet-band,bullet-el,gauge-el,heatmap-el,radar-el,units-el,dumbbell-band,slope-band,diverging-band,multiples
python3 spec/hpcheck/hpcheck.py server http://127.0.0.1:8080 --config examples/node/hpcheck.json \
    --spawn "node examples/node/server.mjs --addr 127.0.0.1:{port}"
```
