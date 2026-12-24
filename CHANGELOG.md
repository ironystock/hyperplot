# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
Before v1.0.0, minor releases may include breaking changes; they are listed
under **Changed** and marked **Breaking**.

## [Unreleased]

## [0.21.0] - 2026-12-24

A minor release, additive within spec version 1. New chart types: pies and
donuts, histograms, horizontal bars, funnels, treemaps, bullets, gauges,
heatmaps, radars, unit charts, dumbbells, slope charts and diverging bars;
with log axes, small multiples and a showcase of two whole pages. The
Python and Node examples draw them all.

### Added

- `examples/showcase`: two whole pages drawn by hyperplot. Launch night
  tells a simulated rocket flight live, seven charts, a clock and a log
  over one SSE stream, with zoom by dragging and events to read. A year of
  light is an almanac of the sun and the moon for 20 cities or any
  latitude, any date from 1970 to 2100, computed with the standard library
  and tested against the US Naval Observatory's tables; every choice has
  an address and works without JavaScript. `go run ./examples/showcase`.
- Small multiples (Go): `plot.Align` takes up to 64 charts and returns copies
  with the same axes (`plot.Share` says which), one color (and one shape,
  for dumbbells) per series name and plots of one size at one place, for a
  page to lay out side by side. It works for every chart type, as far as each
  has axes to share, and for panels of different sizes: those on axes get
  equal margins, and pies, gauges and radars line up with those of their
  size. Aligning an aligned figure again changes nothing. The new
  [small-multiples recipe](examples/recipes/small-multiples/) shows four live
  panels with one legend, zoomed together by a brush of any of them.
- `Axis.Categories` (Go) fixes the categories of a chart and their order: a
  weekday without data keeps its place, and values in other categories are
  left out.
- `Chart.MinMargins` (Go) sets the least margins around the plot, so that
  charts of one size line up.
- Conformance: the `multiples` fixture, whose `input.json` has `panels`, and
  the `same` assertion, an attribute with one value in every panel, in both
  validators. The spec and the client are unchanged.
- The Python example draws small multiples: `align` (`render_align.py`)
  puts up to 64 charts of any type on shared axes, as `plot.Align` does,
  and must pass `multiples`. A chart takes `categories` and `min_margins`,
  and every mark a `slot`.
- Small multiples in the Node example: `align()` returns the panels of a
  figure on shared axes, with one color and one shape per name and plots at
  one place, and its charts take `x.categories` and `minMargins`. It must
  pass `multiples` too.
- Radars (Go): `plot.Radar` draws a series as a closed outline over 3 to 12
  spokes, up to five on the same spokes and one scale. The pointer reads
  every series on the nearest spoke (`"Speed: 2025 80, 2026 65"`), and a
  click on an outline or a dot names its series. A missing value breaks the
  outline; one past a fixed `Domain` is drawn on the rim and read as it is.
  `Fill` washes the inside. Outlines change shape in place with
  `Chart.Animate`.
- Unit charts (Go): `plot.Units` draws small counts as rows of icons (dots,
  squares or people, `plot.Icon`), one for each `Per`, in lines of tens,
  one series after another. Icons are the count rounded to the nearest
  whole icon; the legend and the description say what one stands for, and
  the tooltip, the titles and the table give the count itself. Past 1,000
  icons, or where they would get too small, each stands for more, and the
  chart says so.
- Wire, additive within spec version 1: radars and unit charts in mode `el`
  (spec.md §3.5.1) and the class names `hp-radar`, `hp-spoke` and
  `hp-units`; `checkSpec` and hpcheck check that a radar's outline has no
  fill. The client's scripts and the stylesheet are unchanged, and other
  charts' markup is byte-identical.
- Conformance: the `radar-el` and `units-el` fixtures.
- Radar and Units pages in the variants, cards in the gallery and
  thumbnails in the README.
- The Python example draws bullets, upright and horizontal (`Bullet`),
  gauges (`Gauge`) and heatmaps over two sets of categories (`Heatmap`),
  and must pass `bullet-band`, `bullet-el`, `gauge-el` and `heatmap-el`.
  Its gauges and heatmaps are the Go server's bytes. What it drew before is
  byte-identical.
- The Node example draws bullets, upright and horizontal (`bullet`), gauges
  (`gauge`) and heatmaps over two sets of categories (`heatmap`), and must
  pass `bullet-band`, `bullet-el`, `gauge-el` and `heatmap-el`. The markup
  of its other charts is byte-identical.
- The Node example draws radars (`radar`), unit charts (`units`), dumbbells
  and diverging bars, upright and horizontal (`dumbbell`, `diverging`),
  and slope charts (a line's `points` and `endLabels`), and must pass
  `radar-el`, `units-el`, `dumbbell-band`, `slope-band` and
  `diverging-band`. The markup of its other charts is byte-identical.
- Dumbbell charts (Go): two or more `plot.Dumbbell` marks over the same
  categories draw a dot each, joined by a line in every category, upright
  or with `Chart.Horizontal`. With two, the second's tooltips, native
  titles, table and keyboard reading name the change (`"58%; Change
  +12%"`), and the description counts the rises, the falls and the ties.
  Each series has a shape of its own, by itself or by `Symbol`, so the
  direction of a change never rests on color. Dots at one value stand side
  by side. Log axes work; the axis need not include zero.
- Slope charts (Go): `Line.EndLabels` writes a series' name and value at
  both ends of its line over categories. Labels that would collide are
  moved apart, with a thin line back to their point, and never dropped; a
  long name is cut before its value is.
- Diverging stacked bars (Go): one `plot.Diverging` per level of a scale,
  such as "Strongly disagree" to "Strongly agree", stacked on both sides of
  a center line, with the `Neutral` middle one centered on it. Values, tick
  labels and tooltips are magnitudes on both sides, and shares are not
  scaled to add up to 100. Upright or with `Chart.Horizontal`.
- Wire, additive within spec version 1: comparisons of categories (spec.md
  §3.3), the ids `{id}-d-{seriesKey}-{xKey}` of a dumbbell's dots (§4.1),
  and the classes `hp-end-label` and, on more elements, `hp-link`,
  `hp-leader` and `hp-neutral`. `checkSpec` and hpcheck check the ids. The
  client and the stylesheet are unchanged, and so is every other chart's
  markup.
- Conformance: the `dumbbell-band`, `slope-band` and `diverging-band`
  fixtures.
- The Python example draws radars (`Radar`), unit charts with their icons
  (`Units`), dumbbells and diverging bars, upright and horizontal (the mark
  kinds `dumbbell` and `diverging`), and slope charts (a line's `points` and
  `end_labels`), and must pass `radar-el`, `units-el`, `dumbbell-band`,
  `slope-band` and `diverging-band`. Its radars and unit charts are the Go
  server's bytes. What it drew before is byte-identical.
- Dumbbell, Slope and Diverging bars pages in the variants, cards in the
  gallery and thumbnails in the README.
- Heatmaps (Go): `plot.Heatmap` colours a grid of cells over two sets of
  categories, load by weekday and hour, say. Values take 2 to 7 steps of
  the ramp that `Cells` uses, by `Thresholds` or, without them, five round
  ones. No value is left to its colour: the tooltip, the native title and
  the table give each (`"Mon, 2 PM: Latency 45 ms"`), the legend each
  step's range, and `ShowValues` prints them in the cells. A cell without
  data is drawn hollow with a slash and reads "no data".
  `Chart.Table()` writes a matrix of the same rows and columns. At most
  2,000 cells, alone in the chart; without a `Height`, rows of at least
  24 px. Other charts' markup is byte-identical; the stylesheet gains the
  tokens `--hp-on-seq-1` to `--hp-on-seq-7`, black or white, the ink of
  text on each step, and the rules for `hp-nodata` and `hp-cell-label`.
  CSS that overrides `--hp-seq-*` should set `--hp-on-seq-*` as well.
- Grid keys, additive within spec version 1: in hover mode `el` the
  metadata may give the number of columns, `cols` (spec.md §3.5), and the
  client then steps in four directions: ArrowUp and ArrowDown within the
  column, ArrowLeft, ArrowRight, Home and End within the row, Ctrl+Home
  and Ctrl+End to the first and last cell (§6.5). A key stopped at an edge
  announces its cell again. A client that knows `el` but not `cols` steps
  through the cells in row order; v0.20.0 and older read the native titles
  and the table.
- Conformance: the `heatmap-el` fixture, and checks of `cols` and of a
  grid's table (§3.8) in `checkSpec` and hpcheck, with the assertion
  `tips.cols`.
- A Heatmap page in the variants, two heatmap cards in the gallery and a
  Heatmap thumbnail in the README.
- Bullet charts (Go): `plot.Bullet` draws one thin bar per category over
  the qualitative ranges of the scale (`plot.Range`: poor, satisfactory,
  good) with a target line across each, upright or with
  `Chart.Horizontal`. Tooltips, native titles, the table and the keyboard
  reading say the value, its target and the range it is in (`"Revenue 310
  K; Target 250 K; Range above Good"`), as the ranges are tints of the text
  color and never carry a state by hue. The bar has a 1 px outline in the
  surface color, so that pale colors stand out from the ranges. A category with a target and no
  value keeps both its ranges and its target. Bars, targets and ranges
  glide with `Chart.Animate`.
- Gauges (Go): `plot.Gauge` draws one value on a scale over half a circle,
  with ranges and a target, and writes the value, the name of its range and
  the ends of the scale in the chart. Alone in its chart, in hover mode
  `el`; it does not animate. For none, set `Gauge.Target` to `math.NaN()`:
  its zero value is a target of 0.
- Wire, additive within spec version 1: `g.hp-ranges` (spec.md §3.3), the
  ids `{id}-t-{seriesKey}-{xKey}` of targets (§4.1), and the gauge (§3.5.1);
  `checkSpec` and hpcheck check them. The client's scripts are unchanged.
  Other charts' markup is byte-identical; the stylesheet gains the rules
  for ranges, targets and a gauge.
- Conformance: the `bullet-band`, `bullet-el` and `gauge-el` fixtures.
- Bullet and Gauge pages in the variants, cards in the gallery and
  thumbnails in the README.
- Treemaps (Go): `plot.Treemap` draws the parts of a whole as tiles whose
  areas are their shares. One is a flat treemap; several make a grouped
  one, each mark a group with a name, a color and a heavier border. Two
  levels, no deeper. Tiles are laid out in the order given ("squarified"),
  so a live chart keeps its layout, and glide with `Chart.Animate`. Names
  are drawn where they fit; tooltips, native titles and the table give
  each leaf's size, its share and its share of its group
  (`"Cloud, Compute: Spend $450K; Share 36%; Of group 65%"`), leaves too
  small to draw included. At most 500 leaves in 8 groups, alone in the
  chart. Other charts' markup is byte-identical; the stylesheet gains the
  rules for tiles, groups and their names, and sets a table's second
  column of row headers at the left.
- A second row key, additive within spec version 1: in hover mode `el` a
  metadata row may have a `ky` beside its `k` (spec.md §3.5, §4.3), a
  treemap leaf's group. Rows are unique by the two, ids hash both (§4.1),
  a table row may have two row headers (§3.8), and a select has it as `y`
  in its detail and sends it as **`hp-y`** (§5.1, §6.6), which `hx.Selected` reads
  into `Selection.Y` (`hx.ParamY`). `checkSpec` and hpcheck check them.
- Conformance: the `treemap-el` fixture, the `ky` check on the metadata,
  and `hp-y` cases in `params.json`.
- A Treemap page in the variants, two treemap cards in the gallery and a
  Treemap thumbnail in the README.
- `Chart.Horizontal` (Go): `Bar`, `Box` and `Dot` over `Categories` with
  the categories down the left and the values along the bottom, for long
  names and many categories. The axes change places and keep their roles:
  `X` is still the categories, a `RuleY` a line at a value. Grouping,
  `Stack`, `Y.Log` for dots and boxes, bubbles, symbols, keys and the
  annotations but `Shape` all turn with it; any other mark is an error.
  Without a `Height` the chart is as tall as its rows need, at least 24 px
  each. The pointer, the arrow keys, touch and a select read a row at a
  time, and a click on a bar still names its series; such a chart does not
  slide or brush. With `Horizontal` unset output is byte-identical.
- `plot.Funnel` (Go): the stages of a process as centred bars, top to
  bottom, each with its value and its conversion from the stage before
  ("4,800 · 40%"); tooltips, titles and the table add the share of the
  first stage. A stage without data keeps its row.
- Wire spec, additive within version 1: row bands (spec.md §3.5.1), targets
  of mode `el` that stand for one category of every series, with the rows,
  point keys and table of mode `band`; horizontal charts and funnels, with
  the classes `hp-hit` and `hp-funnel`. The client reads them as it does a
  pie; new is that in mode `el` a key step scrolls the row it lands on into
  view, since a chart of rows can be taller than the screen. The
  fixtures `hbar-el` and `funnel-el` pin them.
- Horizontal bar and Funnel pages in the variants, four cards in the
  gallery and two thumbnails in the README.
- Pie and donut charts (Go): `plot.Pie` draws the parts of a whole as
  slices clockwise from 12 o'clock, with `Hole` a donut. Every slice is
  labelled with its category and share, beside the pie or in columns with
  leader lines; tooltips, native titles and the table give its size and
  share (`"Compute: Spend $450K; Share 45%"`), and the table the total. At
  most six slices, `Other` included, since more colours around a ring
  cannot be told apart (`ErrTooManySeries`); `plot.Fold` sums the smallest
  parts into one, and `Pie.Other` draws it last, in neutral ink. A pie is
  drawn alone, and does not animate between frames. With no `Pie` in it a
  chart's markup is byte-identical; the stylesheet gains the rules for
  slices, leaders, `hp-neutral` and the outline (`hx-plot.css`, and the
  copy inside every standalone SVG).
- Hover mode `el` (spec.md §3.5, §3.5.1, §6.5, §6.6), for charts without
  an x and a y axis: each row of the hover metadata names the element that
  draws it (`data-hp-i`), and the client reads the element under the
  pointer. The tooltip sits by the mouse, the active element is outlined,
  all four arrow keys step and a step past an end scrolls the page, and a
  click, a second tap or Enter selects. Additive: spec version 1 stands,
  and a client that does not know the mode leaves such a chart to its
  native titles and its table. `checkSpec` and hpcheck check it.
- Conformance: the `pie-el` fixture; client expectations gain `over`
  (what lies under the pointer) and `consumed` (whether a key was).
- The Python example draws dot symbols, histograms (`Bins`, `bin_edges`,
  `bin_counts`), log axes (`Chart.x_log`, `Chart.y_log`) and pies and
  donuts in hover mode `el` (`Pie`, and `fold` in the new `render_el.py`),
  and must pass their fixtures: `dot-symbols-xy`, `bins-linear`,
  `bins-time`, `log-y`, `log-x` and `pie-el`. Its other charts are
  unchanged.
- `plot.Bins`, one bar per interval of a linear or time x axis: histograms
  and counts per time bucket, side by side or stacked, beside lines, areas,
  dots and annotations. `Edges` (`Floats` or `Times`) are evenly spaced
  and one more than the values. `plot.BinEdges` picks round, even edges
  over raw values and `plot.BinCounts` counts the values between them. An
  interval's tooltip and table row are headed by its range ("10–20 ms",
  "Mar 3, 2026 2:05–2:10 PM", "Mar 3, 2026" for a day), the row of a line's
  point anywhere in an interval reads the interval's value too, and the bars slide,
  select and brush. Other charts are byte-identical, and the client is
  unchanged.
- Wire spec, additive within version 1: bars over the intervals of a time
  or linear axis (`path.hp-bar.hp-bin`) use mode `x`, with rows, row keys
  and bar ids at the intervals' centres and a row for an interval without a
  value (spec.md §3.3, §3.5, §4.1, §4.2); on such a chart a server matches
  the interval that contains `hp-x` (§5.2) and SHOULD widen a brush to
  whole intervals (§5.3). `checkSpec` and hpcheck check them, and the
  `bins-linear` and `bins-time` fixtures pin them.
- A Histogram page in the variants, two histogram cards in the gallery and
  a Histogram thumbnail in the README.
- `Axis.Log` (Go): a base-10 log scale on either axis, for latency
  percentiles, sizes and other heavy-tailed data. Values at or below zero
  are missing, never an error, and the description counts them. Y takes
  `Line`, `Dot`, bubbles, `Box` and `Candle`; X takes `Line`, `Area` and
  `Dot` over `Floats`. What a log axis would draw wrongly is an error:
  `Bar`, `Bins`, `Area` and `Waterfall` on Y, `Bins` and `Candle` on X, `Cells`, `Shape`, `EqualScale`,
  `Zero`, and a `Domain` that is not positive (DESIGN.md "Log axes").
- `scale.Log`: `NewLog`, `Map`, `Invert`, `Nice` (outward to 1, 2 or 5
  times a power of ten), `Ticks` and `TickFormat`.
- Spec 1 defines the kind `log` for `data-hp-x` and `data-hp-y` (spec.md
  §4.2), with the fixtures `log-y` and `log-x`; `checkSpec` and hpcheck
  accept it. The client is unchanged: hover, the keyboard and select work
  on log axes, a log-y chart slides and brushes, and a log-x chart does
  neither.
- The Node example draws dot symbols, point classes and keys, log axes,
  bins, and pies with hover mode `el`, and must pass the same six fixtures
  and `dot-keys-xy` and `dot-keys-x`. What it drew before is
  byte-identical.
- The Node example draws horizontal charts (`horizontal`: bars, boxes,
  dots and bubbles, with rules and ranges), funnels and treemaps in one or
  two levels, reads `hp-y` (`readSelect`), and must pass `hbar-el`,
  `funnel-el` and `treemap-el`. What it drew before is byte-identical, but
  for a chart that set `horizontal`, which it ignored: such a chart is
  now turned, or an error where a mark cannot be.
- The Python example draws horizontal charts (`Chart.horizontal`: bars,
  boxes, dots and bubbles, with rules and ranges), `Funnel`, and `Treemap`
  in one or two levels, reads `hp-y` (`selected`), and must pass
  `hbar-el`, `funnel-el` and `treemap-el`. What it drew before is
  byte-identical, but for lone surrogates (see Fixed).

### Changed

- The core script is 22,304 bytes minified and 9,448 gzipped with hover mode
  `el`, second row keys and grid keys, within its budget of 22,528 and 9,728
  ([DESIGN.md, "Size budget"](docs/DESIGN.md#size-budget)).

### Fixed

- The tooltip of a cell (`Cells`, and now `Heatmap`) shows no colour key,
  as spec.md §3.5 has it for slot 0. `hx-plot.css` drew a dash in the
  text's colour.
- `scale.FormatExponent` writes the right number for subnormal values: 1e-310
  was `0.0×10⁻³⁰⁸`.
- `checkSpec` and hpcheck no longer take a table's first heading, which
  names the x values, for a series spelled the same.
- The Python example draws a value far outside a tiny fixed domain (1e300
  over 0 to 1e-10): it raised `ValueError: inf`. Every pixel coordinate is
  held to ±1,000,000, as in Go, which moves only what lay further out.
- The Python example writes a lone surrogate as U+FFFD in the table of a
  chart with rows, and in a pie's sizes and titles, as in the metadata. It
  dropped it there, so the two differed (spec §3.7, §3.8).
- The Python example writes no outline for a radar without spokes, where it
  wrote a path of a lone `Z`.
- A dash with spaces around it from a format of the caller's, and a dot's
  label or a series name that is itself a dash, no longer stand in the
  table as a bare dash, which screen readers skip: the cell is written as a
  missing value is (spec §3.8). In Go, and in the Python and Node examples.
- hpcheck asks a server for everything over one connection for as long as
  the server keeps it open. A long run opened thousands, which on Windows
  could use up the ports and fail with WinError 10048.
- The Node example draws an upright chart whose `y.domain` has its ends
  reversed (as if in order) or equal (an automatic domain), as Go does. The
  first threw a `TypeError`, and the second could loop forever, as could
  values that differ by float noise. A `y.domain` with an end that is no
  number is an error that says so. Values too close for a step between them,
  such as 5e-324 and 0, are drawn as one; they threw `not a finite number`.
- `hx-plot-brush.js` puts no inline style on a chart during a drag. Chrome
  could leave an empty `style` attribute after a quick press, and when a swap
  replaced the chart then or during a drag, htmx copied the attribute to the
  new one, an error in the console under a strict `style-src`.
- A fixed `TimeDomain` whose ends are one time (Go) draws what lies at other
  times at its own place, a second on each side of that time, as `data-hp-x`
  says. It drew all of it in the middle of the plot. Points in those two
  seconds have rows. And a rule at the only time a chart has keeps its label
  when that time is not a whole millisecond.

## [0.20.0] - 2026-12-23

A minor release, additive within spec version 1. Dots can be drawn as
symbols, point by point or for a whole series (`Dot.Symbols`,
`Dot.Symbol`), and a series the page hides with `display: none` is no
longer hovered, read or selected in Chrome.

### Added

- `Dot.Symbol` and `Dot.Symbols`: draw dots as a `"square"`, `"x"`,
  `"triangle"`, `"triangle-down"` or `"diamond"` in place of circles, the
  whole series or point by point, so that kinds of point differ by form as
  well as by colour (Puckdelta's request). A symbol is a filled outline
  with the area of the circle of the same `Radius`, with its ring;
  classes, keys, labels, hover, keyboard, select and slides work as on a
  circle. `Symbol` also draws the legend key and the tooltip's key as the
  symbol; a point's own symbol shows in its tooltip in a scatter plot
  (mode `xy`). A page's CSS that names `circle.hp-dot` should say `.hp-dot`
  to match symbols too. An unknown name, or a symbol on a `Dot` with `Size`,
  is an error. With neither field set, a chart's markup is unchanged.
- On the wire (spec.md §3.3, §6.5, §6.8.3), additive within spec version 1:
  `path.hp-dot`, whose `d` opens `M{cx},{cy}H{cx}V{cy}`, and
  `data-hp-symbol` on it, on a series group and on its legend key. The
  extension copies the symbol to the tooltip's key, moves a symbol in a
  slide without squeezing it, and `hx-plot-marks.js` hovers, selects and
  marks symbols over their whole drawn reach. v0.19.0's core already hovers
  and selects them. Load the core and its companions from one release:
  v0.19.0's `hx-plot-marks.js` counts only circles as keyed dots, and its
  `hx-plot-tween.js` would tween a symbol in Safari, where the client then
  loses track of it; from now on a symbol snaps there (§6.8.4).
- Conformance fixture `dot-symbols-xy`, and a universal check on the `d` of
  every `path.hp-dot` in the Go and Python checkers. The Python and Node
  example servers skip the fixture.

### Changed

- `hx-plot.css` (and `Theme.CSS()`) gains one rule per symbol for the
  tooltip's key, so files rendered with `Standalone`, which embed the
  stylesheet, are a little larger.
- The core script's size budget is 22,528 bytes minified and 9,728 gzipped
  (from 20,480 and 8,704), raised once for dot symbols and the marks planned
  next. The core is 20,769 and 8,793.

### Fixed

- A series the page hides with `display: none` on its group (`.hp-s2 {
  display: none }`) is passed over in Chrome too, by the pointer, the
  keys, the tooltip, select and the tab stop, as spec.md §6.5 has it.
  Chrome's `checkVisibility` is true for such a group and all it holds, so
  the client also asks the group's computed `display`.
  `hx-plot-marks.js` now uses the core's check, one more reason to load
  both from one release.
- spec.md §6.5 said that a row with two or more keyed entries marks nothing
  (`data-hp-active`). That holds for the keyboard only: the dot under the
  pointer is marked however many keyed entries its row has, as the
  reference client has always done.

## [0.19.0] - 2026-12-21

A minor release from Puckdelta's goal click-through pilot, additive
within spec version 1. A new optional companion, `hx-plot-marks.js`,
makes a click or tap on a keyed dot in a mode `x` chart select that dot
and marks the active keyed mark with `data-hp-active`. The tooltip no
longer catches clicks, Ctrl and Cmd+Enter select, and `Waterfall.Headings`
gives a step its own tooltip heading. The core was trimmed to fit and is
20,456 bytes minified and 8,688 gzipped, within its unchanged budget.

### Added

- `client/hx-plot-marks.js`, a third optional companion (2,048 bytes
  minified and 1,024 gzipped at most; 1,658 and 903 now), loaded after
  `hx-plot.js`. In a mode-`x` chart (a line or area beside dots) a dot
  with a point key takes the pointer within 6 CSS px of a mouse or pen,
  or 24 px of a touch, or anywhere on it when it is drawn larger (its
  radius plus half its stroke, so a large `Dot.Radius` dot selects with
  its key wherever it is clicked, as in v0.18.0); the later dot wins an
  exact tie, and a dot the page's CSS hides is none. The tooltip and
  crosshair go to its row, wherever the nearest x is, and a click sends
  its series and key as `hp-series` and `hp-key`. Enter and assistive-technology clicks keep the row rule
  (spec.md §6.5, §6.6). Go serves it with `client.MarksJS` and
  `client.MarksHandler`; npm exports `htmx-ext-plot/hx-plot-marks.js`.
- `data-hp-active` (with the companion): an empty attribute on the
  active keyed mark, for a page's CSS to ring
  (`.hp [data-hp-active] { … }`). For the pointer it is the active dot
  (mode `x`) or keyed point (mode `xy`), the one a click selects; for
  the keyboard, the dot of the row's one keyed entry (mode `x`), whose
  key Enter sends, or the keyed point it is on (mode `xy`). None in mode
  `band`, and none for the keyboard on a row with two or more keyed
  entries. It is the client's, like `circle.hp-focus`: removed
  when the point hides, set again after every swap, and left out of
  `hx-history-cache` copies. A server MUST NOT write it (spec.md §3.3,
  §6.8.8); `checkSpec` and hpcheck reject it.
- `Waterfall.Headings` (Go): one optional heading per step, shown as its
  band's tooltip heading and in the keyboard's reading in place of the
  category ("CAR 18:15 Staal" for a goal step; `""` keeps the category,
  and a skipped step keeps its heading). Escaped like any text. The
  step's native title, the data table, the ids and the row key keep the
  category; with `Headings` unset output is byte-identical. Spec 1
  stands: §3.5 now says a mode-`band` heading MAY be the server's words
  (§2.3), the table's row header then reading the category (§3.8), and
  `checkSpec` and hpcheck accept that header. No client bytes.
- Ctrl+Enter and Meta+Enter (Cmd+Enter) select, with `ctrlKey` or
  `metaKey` in the detail, as a Ctrl- or Cmd-click does (spec.md §6.5,
  §6.6). Alt+Enter is still the browser's.
- Conformance: `dot-keys-x` gains Ctrl/Meta/Alt+Enter cases and a
  `marks` section of client cases for a client with such a companion
  (hover and select by keyed dots, touch taps, a scale, `active`); the
  client select cases gain `tap`, `scale` and `active`. No reference
  file changed.
- `client/browser/marks.browser.mjs`: the companion in Chrome on a
  390 px wide shot-flow chart (every keyed dot selects at its centre, an
  r 12 dot 9 px below its centre, a touch tap 20 px off selects, `data-hp-active` follows the pointer and
  keyboard and survives a morph, none in a history-cache copy, and the
  tooltip does not catch a click).

### Changed

- The tooltip takes no pointer events (`pointer-events: none`, inline as
  in the stylesheet; it was `auto`), so a click or tap where it lies
  reaches the chart under it: a dot under the tooltip is clickable. The
  pointer can still rest on it (WCAG 1.4.13): the client decides the
  hold by the tooltip's box instead of the event target (spec.md §6.5).
- With `hx-plot-marks.js`, a pointer click in a mode-`x` chart that is
  on no keyed dot sends no `hp-key`, even when the row has one keyed
  entry (without the companion nothing changes).
- The client no longer warns on the console when it starts without
  htmx on a page with htmx attributes (spec.md §6.1 now makes the
  warning a MAY); the client README says how to load htmx first.
- The core finds the open dialog or popover with one
  `:is(dialog[open],:popover-open)` selector (a forgiving list, so
  browsers without popovers still match the dialog); browsers without
  `:is()` at all (Chrome 85 to 87) are no longer covered there.
- The core measures 20,456 bytes minified and 8,688 gzipped, within its
  unchanged budget (20,480 and 8,704).

### Fixed

- A dot (or any part of the chart) under the tooltip could not be
  clicked: the tooltip took the click. It no longer does.

## [0.18.0] - 2026-12-19

A minor release for Puckdelta's chart click-through, additive within spec
version 1. Bars, waterfall steps and dots in line or area charts can
carry keys that reach the select's `key` and `hp-key`, and the select
detail says which modifier keys were held, so a page can leave a
modified click to the browser. The core was trimmed to fit and is
20,450 bytes minified and 8,679 gzipped, within its unchanged budget.

### Added

- `Bar.Keys` and `Waterfall.Keys`: one key of the author's per bar or
  step (`""` for none), written as `data-hp-key` on the drawn bar's path
  (a waterfall's totals included; a missing value or skipped step has no
  bar and no key). With `Keys` nil or all `""`, output is byte-identical.
- Point keys in hover modes `x` and `band`: a keyed point of a Bar,
  Waterfall or Dot puts its key in its series' tooltip entry as a 4th
  element, `[slot,"name","value","key"]` (spec.md §3.5). Repeated dots
  of one series at one x share an entry and carry the key their
  non-empty keys share, or none when two differ. Mode `xy` is unchanged
  (the row's `p`).
- The client sends such a key as `hp-key` (`hx.Selected`'s
  `Selection.Key`): a click on a bar or dot sends its series' entry key;
  a click off the series, an assistive-technology click or Enter sends
  the key of the one keyed entry the reader sees in the row, and none
  when there are several (spec.md §6.6). Series the page's CSS hides
  are left out; a dot hidden through its point classes keeps its entry.
- The `htmx:plot:select` detail gains `ctrlKey`, `metaKey`, `shiftKey`
  and `altKey`, from the click or keydown, so a page can leave a
  modified click to the browser (the client README has a recipe).
  Enter with Ctrl, Meta or Alt held never selects, so for Enter only
  `shiftKey` can be true. They are not request parameters.
- Spec text, all within spec version 1 (§2.3): `data-hp-key` on bars
  (§3.3), the entry's point key (§3.5), `hp-key` in modes `x` and
  `band` (§5.1), the detail's key rule and modifier flags (§6.6, §6.9),
  and the general rule that clients ignore entry elements past those
  they know (§2.2, §3.5). New conformance fixtures `bar-keys-band` and
  `dot-keys-x`, with client select expectations; the fixtures' `tips`
  assertion gains `entryKeys`, and client select cases gain `hide` and
  `modifiers`. hpcheck and `checkSpec` check the new element. No other
  golden, preview or reference file changed.
- `client/browser/select-keys.browser.mjs`: under htmx 4.0.2, a click on
  a dot of a mode-`x` chart and Enter on a bar chart send the entry key,
  a Ctrl-click and Shift+Enter set their flags, and the README's recipes
  leave a modified click alone.

### Changed

- `Dot.Keys` in a mixed chart (a Dot beside a Line, Area or Bar, or on
  a fixed linear x, so hover mode `x` or `band`) now reaches the
  tooltip payload, and a select there sends `hp-key`. Before, the keys
  went on the circles alone and such a select sent none. A server that
  reads `hp-key` only for scatter plots should check it handles a key
  from these charts too.
- The standalone warning when the extension loads without htmx on a page
  that uses `hx-*` attributes is now `hx-plot: no htmx, so no hp-*
  parameters or slides`.
- The minified build no longer carries `slideOf`'s outcome reasons,
  which only tests read. With the shorter warning this pays for the
  additions above: the core measures 20,450 bytes minified and 8,679
  gzipped, within its unchanged budget.

## [0.17.1] - 2026-12-15

A patch release with two small fixes. A tooltip name after an empty
value is no longer capped at 60% of its row, and an `hx` example now
shows on pkg.go.dev. The scripts change only in their version, the wire
is unchanged, and spec version 1 stands.

### Fixed

- A tooltip name after an empty value is no longer capped at 60% of its
  row (Puckdelta's report): with `ValueFormat` returning `""`, the name
  is all a row says, yet one such as "UTA missed and blocked shots" was
  ellipsized in a card with room to spare. The stylesheet gains
  `.hp-tip-v:empty+.hp-tip-n{max-width:none;flex:0 1 auto;min-width:0}`,
  so the name shows in full and one longer than the card (at most
  320 px) is ellipsized at its edge. Rows with a value are unchanged.
  `client/hx-plot.css` and the goldens and previews that embed the
  stylesheet gain that one rule and nothing else; the scripts and the
  wire are unchanged, and spec version 1 stands.
- The `hx` example for `Selection.Key` is renamed `ExampleSelection_key`
  (vibehyper's report). As `ExampleSelection_Key` it named a field, and
  `go/doc` attaches examples only to types, functions and methods, so
  pkg.go.dev showed it nowhere. It now appears under `Selection`.

## [0.17.0] - 2026-12-15

A minor release with five more of Puckdelta's requests for its rink
visualizer. `Dot.XFormat` rewrites or leaves out a point's x text in its
tooltip heading and title; `Chart.NoEmptyText` leaves out "No data";
`Chart.KeyOrder` sets a scatter chart's keyboard order, sent as the new
optional hp-tips field `ko`. In the extension, an exact tie goes to the
point drawn on top, and a chart whose points the page's CSS all hides
is not a tab stop. Additive: spec version 1 stands, with a new
conformance fixture, `keyorder-xy`; no existing fixture or golden
changed, and output is byte-identical unless the new fields are set
(apart from a stray trailing space dropped from one rare empty-chart
description). The extension moves to 0.17.0 with the module; its core
is 20,470 bytes minified and 8,674 gzipped, within its budget.

### Added

- `Dot.XFormat func(i int, x string) string` sets the x text a point
  reads (Puckdelta's request, for a rink whose x in feet says nothing to
  a reader): it is given the x text hyperplot would write and returns
  the replacement, such as a game clock, in the point's tooltip heading
  in hover mode `xy` (and so its keyboard reading) and its native
  title. `""` leaves the x out: a labelled point reads its label alone
  (`"Keller"`, and `"Home · Keller: 3 ft"` as a title), an unlabelled one
  has an empty heading and the title `"Home: 3 ft"`; with `ValueFormat`
  returning `""` too, a labelled point's row reads just its label. In
  hover modes `x` and `band` the row heading is the x every series
  shares, so it keeps the x and only the titles change. The data table
  keeps its x column; row keys, ids and `data-hp-*` are unchanged.
  Called once per plotted point on each render (not on `Table`). nil
  leaves the output byte-identical.
- `Chart.NoEmptyText bool` leaves out the "No data" message
  (`text.hp-label.hp-empty`) of a chart with no data, for pages whose
  empty state is normal and shown their own way (an empty rink before
  the first event). The description still says "No data.". false
  leaves the output byte-identical.
- `Chart.KeyOrder string` sets the client's keyboard order through the
  points of a chart in hover mode `xy`: `""` or `"x"` left to right (as
  before), `"y"` bottom to top, `"y-desc"` top to bottom, each left to
  right at equal y; any other value is a Render error naming the field.
  `"y"` and `"y-desc"` are written in the hover metadata as the new
  top-level field `"ko"`, which the extension follows (an unknown value,
  or `ko` in modes `x` and `band`, gives the old order); modes `x` and
  `band`, which step through x values, ignore it. Unset, the output is
  byte-identical.
- The extension takes a chart whose points the page's CSS all hides out
  of the tab order (Puckdelta's request, for a rink whose filters can
  hide every event): it sets the chart's `tabindex` from `0` to `-1`, and
  back to `0` once a point shows again, changing only a `tabindex` of
  `0` and restoring only one it changed itself; a focused chart keeps
  the focus. It checks at load, after every swap, and a frame after each
  `change` or `click` event on the page (so the page's own handlers have
  toggled their classes); a filter that script toggles with neither
  event is seen at the next one. A chart that is not rendered at all (a
  closed dialog, a hidden panel) keeps its tab stop, and htmx's history
  cache saves the server's `tabindex`.
- Spec 1 additions: §3.5 adds the optional payload field `ko` (mode `xy`
  only, `"y"` or `"y-desc"`), which a version-1 client ignores, and says
  that a mode `xy` heading `t` is the server's words, which need not
  carry the x label; §3.7 gives a dot's title forms without an x label;
  §3.8 says a point table's row header need not appear in `t`; §3.3 lets
  a server leave out the empty-chart message; §6.5 gives the keyboard
  order `ko` sets, the pointer's exact-tie rule and the tab stop of a
  chart whose points are all hidden (with §3.2's `tabindex` row and §8).
  Both checkers (`checkSpec` and hpcheck) check that
  `ko` is `"y"` or `"y-desc"` and only in mode `xy`, and no longer
  require a point table's row header to be part of the row's heading.
- Conformance fixture `keyorder-xy`: `ko` `"y-desc"` (a `should`) with
  three points at one y from two series, and client cases for the order
  (Home, End, arrows, announcements, select). The fixture input gains
  `keyOrder` and the fixtures' `tips` assertion gains `ko`. The Python
  and Node example servers skip it, as they skip `dot-keys-xy`.
- Goldens `rink_events` (XFormat, ValueFormat's `""`, KeyOrder) and
  `rink_empty` (NoEmptyText).
- Browser tests in `client/browser/hidden-points.browser.mjs`: a filter
  whose own `change` handler hides every dot (Tab skips the chart, then
  reaches it again; a focused chart keeps the focus), and two coincident
  dots, one in `g.hp-marks.hp-above`, where the dot painted on top takes
  the pointer and the click.

### Changed

- In hover mode `xy`, of points at exactly the same distance from the
  pointer, the one drawn on top now wins, for the tooltip and for select
  (Puckdelta's request, for coincident events on a rink): the one whose
  element comes later in the document, so a dot in `g.hp-marks.hp-above`
  beats a series listed after it; without elements, the later point.
  Before, the earlier point won, which is the one drawn underneath. A
  nearer point always wins, and the keyboard order is unchanged. The
  core stays within its size budget (20,470 bytes minified, 8,674
  gzipped).

### Fixed

- The description of a chart with no data no longer ends in a space
  (`"Scatter plot of Home. No data. "`) when its only x values are a
  `Shape`'s and its x axis has no kind, as on an empty rink: a Dot with
  `X: plot.Floats{}` under a rink `Shape`.

## [0.16.0] - 2026-12-15

A minor release with Puckdelta's requests for filtering and drilling
into a rink's events. `Dot.Classes` puts author classes on single
points, so a page filters them with its own CSS; `Dot.Keys` gives each
point a key that a select sends back as `hp-key`, beside `hp-x`; and the
extension now passes over points the page's CSS hides, so they get no
tooltip, keyboard stop, announcement or select. Additive: spec version 1
stands, with a new conformance fixture, `dot-keys-xy`, and new
`params.json` cases; no existing fixture or golden changed, and output
is byte-identical unless the new fields are set. The extension moves to
0.16.0 with the module; its core stays within its size budget.

### Added

- `Dot.Classes []string` puts author classes on single points
  (Puckdelta's request, for filters on a rink's events): entry i holds
  point i's class names, validated as `Class` is (errors name the mark
  and `Classes[i]`), `""` for none. They go on the point's
  `circle.hp-dot` after its `hp-*` classes and on its drawn label, so
  one page rule such as `.hp .missed{display:none}` hides a point and
  its label together; never on the series group, the legend, tooltip
  keys or the table. If set, one entry per value of Y.
- `Dot.Keys []string` gives each point a key of the author's, such as
  the id of the event it draws (`""` for none; keys need not be unique):
  written on the point's circle as `data-hp-key` and, in a chart of only
  dots and cells (hover mode `xy`), in its tooltip row as `"p"`. In
  charts with lines, areas, bars or candles, whose rows are per x value,
  keys go on the circles alone. The table is unchanged. If set, one
  entry per value of Y.
- The client's `htmx:plot:select` detail gains `key`, the selected row's
  `p`, when it has one (absent otherwise), and the extension sends it as
  the request parameter `hp-key` (an author's own `hp-key` wins, as for
  every `hp-*` parameter).
- `hx.ParamKey` (`"hp-key"`) and `hx.Selection.Key`: `hx.Selected` reads
  the selected point's key, so a handler finds the one event among
  several at the same x. A request with `hp-key` and no `hp-x` is still
  no selection.
- Spec 1 additions: §3.3 lets a point carry author classes and
  `data-hp-key`; §3.5 adds the optional row field `p` (mode `xy` only);
  §5.1, §5.2, §6.6, §6.7, §6.9 and §9.1 add `hp-key` and the detail's
  `key`; Appendix C lists point classes. A version-1 client ignores them
  and selects as before. Both checkers (`checkSpec` and hpcheck) check
  that `p` is a string and only in mode `xy`.
- Conformance fixture `dot-keys-xy`: point classes, keys, a key that is
  empty and a point with no y (the class, key and `p` assertions are
  `should`s), with client select cases that send `hp-key`; the fixtures'
  `tips` assertion gains `p`, and `params.json` gains `hp-key` cases for
  the client and for servers. The fixture input gains `marks[].classes`
  and `marks[].keys`. The Python and Node example servers skip it, as
  they skip `markers-time` and `above-time`.
- Browser test `client/browser/hidden-points.browser.mjs`: a 300-dot
  scatter plot with a CSS filter checkbox (pointer, keyboard, select with
  `hp-key`, and what the visibility checks cost a pointer move).

### Fixed

- Accessibility: points and series that the page's CSS hides
  (`display: none`, or `visibility` `hidden` or `collapse`, on the
  element or an ancestor) are no longer hovered, stepped to, announced
  or selected (spec §6.5, §6.6, §8). In a chart of only dots and cells
  (mode `xy`) each point is checked; in line and bar charts a hidden
  series group leaves the tooltip and the announcement, and a position
  where only hidden series have values activates nothing. It uses
  `Element.checkVisibility`; a browser without it behaves as before.
  Client behaviour only: the markup is unchanged and spec 1 stands. The
  core `hx-plot.js` is 19,834 bytes minified and 8,443 gzipped, within
  its budget.

## [0.15.0] - 2026-12-13

A minor release with one addition, Puckdelta's request: `Dot.Above`
draws a Dot series over the x axis line and the rules, so goal markers
on a zero line drawn as a heavy rule stay visible. Additive: spec
version 1 stands, with §3.3 documenting the new
`g.hp-marks.hp-above` group and a new conformance fixture,
`above-time`; no existing fixture or golden changed, and output is
byte-identical unless the new field is set. The extension moves to
0.15.0 with the module: its scripts and stylesheet are unchanged apart
from the version.

### Added

- `Dot.Above bool` draws the series over the x axis line and the `RuleY`
  lines instead of under them (Puckdelta's request): goals marked on a
  momentum chart's zero line, which a page may draw as a heavy rule, no
  longer have the rule painted across them. The series group, unchanged
  (id, classes, `data-hp-series`, dots and their native `<title>`s), goes
  in a second `g.hp-marks`, with class `hp-above` and the plot's clip,
  after `g.hp-rules` and straight before `g.hp-labels`: the dots paint
  over the other series, shapes with `Over`, the axes and the rules (and
  a rule's or tick's label where a dot reaches it), and under end dots,
  labels and the hover crosshair and focus ring. Tooltips, keyboard
  reading, the legend, the data table, ids, slots and series order are
  unchanged. Unset, no output changes. The extension and its stylesheet
  are unchanged: the client already finds series groups wherever they
  are, and `.hp-marks` rules, the forced-colours exemption among them,
  cover the second group.
- Spec 1 addition: §3.3 allows that second group,
  `g.hp-marks.hp-above`, with its place in the element order, a MUST row
  (at most one, a root child straight before `g.hp-labels`, after the
  first `g.hp-marks`, with the plot's clip, holding only series groups)
  and a paragraph; the `g.hp-overlay` and `g.hp-series` rows name which
  `g.hp-marks` they mean; §3.5 says series order is not always the
  groups' document order; Appendix C lists `hp-above`. A version-1
  client reads, hovers, selects and slides such series as it does the
  others. Both checkers (`checkSpec` and hpcheck) check the group.
- Conformance fixture `above-time`: the `slide` frames with a dot series
  listed first, drawn above at y 0 on the x axis line (the group's
  assertions are `should`s; rows keep series order; the client slides
  the dots). The fixture input gains `marks[].above`. The Python and
  Node example servers skip it, as they skip `markers-time`.

## [0.14.0] - 2026-12-13

A minor release with three of Puckdelta's requests, all for goal
markers drawn as a Dot on a chart's zero line: `Dot.ValueFormat` sets
or blanks a point's value text, `Dot.OmitMissing` leaves a sparse Dot
out of tooltip rows where it has no point, and a dot on a `RuleY` or
the zero line is drawn on that line's crisp pixel. Additive: spec
version 1 stands. §3.5 now allows an empty value and rows that leave
a series out, with a new conformance fixture, `markers-time`; no
existing fixture changed. Output changes only where the new options
are set or a dot sits on a rule or the zero line, apart from one new
stylesheet rule. The extension moves to 0.14.0 with the module: its
scripts are unchanged apart from the version, and its stylesheet gains
`.hp-tip-v:empty{display:none}`.

### Added

- `Dot.ValueFormat func(i int, v float64) string` sets the value text a
  Dot's point reads out, apart from `Y.Format` (Puckdelta's request): its
  tooltip entry (and so keyboard reading), its native `<title>` and its
  data table cell, for markers whose y only places them, such as goals
  drawn on a shot-flow line. `""` shows no value: the tooltip value is
  empty (not `"–"`, which reads as "no data"), the title reads
  `"Goals · Keller P1 10:00 · 10"` with no `": "`, the table cell is
  empty, and the label still reads. On a bubble it formats the y part
  alone, and `""` leaves that part out (`"Size 4"`); repeated points at
  one x join their values that are not `""`. Axes and the chart
  description keep `Y.Format`. It is called once per plotted point, in
  point order, on each render (and each `Table` call), so it must be
  pure and safe for concurrent use. Unset, no output changes. Spec 1
  stands: spec §3.5 now says a value MAY be `""` (with notes in §3.7,
  §3.8 and §6.5), which version-1 clients already show as nothing and
  announce as the name alone; no client code changed, and new client
  tests and the `markers-time` fixture (below) pin that reading.
- `Dot.OmitMissing bool` leaves the series out of a tooltip row (and so
  the keyboard reading) in hover modes `x` and `band` wherever it has no
  plotted point at that x, rather than list it with `"–"` (Puckdelta's
  request): sparse markers, such as two teams' goals on a shot flow, no
  longer fill most rows with "UTA goals –" and "WPG goals –". The data
  table keeps the series' column and its missing cells; the legend,
  description, titles and mode `xy` are unchanged. Unset, no output
  changes. Spec 1 stands: spec §3.5 now allows a row of modes `x` and
  `band` to leave out a series with no point at its x (the rest keep
  series order, and clients MUST identify an entry by its slot and name,
  never its position), with notes in §3.8 and §6.5. The reference
  client, and any client that iterates a row's entries and keys colour
  by slot, reads such rows unchanged. A client that paired entries with
  series by position, which the old text allowed but never asked for,
  would misread one; that is why only charts that set OmitMissing send
  them, and rows listing every series stay valid. Both spec
  checkers (`checkSpec` and `hpcheck`) now accept such rows and still
  check order and duplicates, and they check the table by slot: each
  entry's value MUST be in its own series' column, every other column
  holds the missing form, and a row has a value per series column. The
  series order they place by never comes from the series groups'
  document order, which the spec does not pin: when the table head names
  every series once, it is the head's order (a head order that a row
  contradicts is reported), so two sparse series' cells swapped under
  their heads fail; otherwise it comes from the rows (two series in one
  row keep series order), and where no row relates two series, the table
  passes if any order the rows allow fits every row (an exact search,
  with no cap, even for eight series). Spec §3.8 gains a SHOULD (spec 1
  stands, as it asks nothing new of a version-1 client): a series'
  plain column, and its colgroup cell where the head has one, is headed
  by its name as `data-hp-series` holds it, as the reference's already
  were.
- The `markers-time` conformance fixture pins both new forms on the
  wire: a time-x line beside a marker Dot with `omitMissing` and
  `valueTexts` (new `input.json` fields, read by the Go runner), whose
  rows leave the markers out where they have no point and whose first
  marker's value is `""`; the table keeps a cell per series. Its `tips`
  assertion of the rows' entries (a new `entries` key, in `TestConformance`
  and `hpcheck`) is a `should`, as both forms are MAYs, and its client
  expectations pin the tooltip and the keyboard reading (a new
  `keyboard` expectation in `client/conformance.test.mjs`). The Python
  and Node example servers skip it, since they list every series in
  every row and format every value, so it is not among the fixtures
  every port must pass.

### Changed

- The stylesheet hides an empty tooltip value
  (`.hp-tip-v:empty{display:none}`), so an entry with no value, such as
  a goal marker's with `Dot.ValueFormat` returning `""`, has its name
  beside its colour key, as in other rows, rather than 6 px further
  away. `client/hx-plot.css` and the standalone SVGs that embed the
  stylesheet gain that one rule.

### Fixed

- A `Dot`'s point at a horizontal line's value is drawn on the line
  (reported by Puckdelta: goal markers at 0 on an area chart with
  `RuleY{Y: 0}` sat beside the line, 1 px at 2× on their cards; the
  offset, `round(v)+0.5 − v`, can reach 1 px at 1×). Rules and the
  baseline are drawn on half pixels (`round(v)+0.5`) and dots were drawn
  where their values map. Now a dot or bubble moves in y, onto the line
  as drawn, when its y equals a drawn `RuleY`'s `Y`, or is 0 where the
  baseline is the zero line (bars, areas or a waterfall, 0 in the Y
  domain, `X.NoLine` unset). Values are compared exactly, not by pixel
  distance. The circle, its hover point, its label and the label's
  obstacles all use the moved centre, and a label keeps the side it
  takes around the mapped point (a dot at 0 at the bottom of the Y
  domain moves half a pixel below the plot, and its label still fits
  beside it). Only y moves: a dot at a `RuleX` value stays at the x its
  value maps to, up to 1 px beside the line, since spec §4.2 has a
  row's key map through `data-hp-x` to where the row is drawn.
  Gridlines, ticks, the baseline at the plot bottom and a `Line`'s
  `Points` and end dots are unchanged. Charts with no dot on a `RuleY`
  or a zero baseline render byte for byte as before: no golden, preview
  or conformance fixture changed, and the wire is unchanged.

## [0.13.0] - 2026-12-11

A minor release with one addition, Puckdelta's request #8: a Dot can
draw a shorter text beside its points than the label its tooltips,
native `<title>`, keyboard reading and table show. Additive, Go-only
and off the wire: spec version 1 stands, with no spec text, fixture,
client or example-server change, and no output changes unless the new
field is set. The extension moves to 0.13.0 with the module: its
scripts are unchanged apart from the version, and its stylesheet is
unchanged.

### Added

- `Dot.LabelFormat func(i int, label string) string` sets the text drawn
  beside a point apart from its label, as `X.CategoryFormat` does for
  band ticks (Puckdelta's request #8): a card can draw "Keller" while
  tooltips, the native `<title>` (the only tooltip on a page without
  hx-plot.js), keyboard reading and the data table
  keep "Keller P2 3:03". The drawn text is what placement measures,
  truncates and keeps clear of dots and other labels, so shorter text
  places labels that the full ones lost; `""` draws no label for that
  point, and two points may share a text. It is called once per point
  whose label is not `""`, in point order, on each render (and each
  `Table` call), so it must be pure and safe for concurrent use. Unset,
  no output changes. Go-only and off the wire: no spec, fixture or
  client change.

## [0.12.2] - 2026-12-11

A patch from a design spike on Puckdelta's v0.12.1 edge case 4 (dot
labels beside their dots can sit across a rule line). Measured on 244
charts, no change to default placement fixed the named cases without
making them read as the next dot's label, so default placement is
unchanged and the gap is on the Roadmap; the fix is to the opt-in
`Dot.LabelsAvoidLines`. Go-only placement, off the wire: spec version 1
stands, with no spec text, fixture, client or example-server change.
The extension moves to 0.12.2 with the module: its scripts are
unchanged apart from the version, and its stylesheet is unchanged.

### Fixed

- `Dot.LabelsAvoidLines` keeps the labels it moves on their dot's side
  of rule lines, and also moves labels that lie across one. It tested
  the positions beside the dot for lines only, so it could move a label
  off a line to a spot wholly past a `RuleX` or `RuleY` line, where it
  read as the next period's: on Puckdelta's narrow intermission state
  "Trocheck P1 1:05" went from a step line to above-right of its dot,
  past the P2 rule; it now goes above-left. Every position the option
  moves a label to, beside the dot as at twice or three times the
  distance, must now have no rule line across it from the dot, and a
  label with a rule line between it and its dot moves too, where a free
  position is clear of both. Getting off the lines still comes first: a
  label that crosses a line and has no such position takes, as before,
  the first free position beside its dot that crosses no line, even
  past a rule. The option still never drops or adds a label. With
  `LabelsAvoidLines` unset no output changes, and no committed golden,
  preview or export changes. Placement only: no markup or spec change.
  Labels beside their dots may still sit across a rule line by default,
  and with the option where no free position allows otherwise (see the
  Roadmap in `docs/DESIGN.md`).

## [0.12.1] - 2026-12-10

A patch for two gaps Puckdelta found on real data in v0.12.0's far dot
labels. Go-only placement, off the wire: spec version 1 stands, with no
spec text, fixture, client or example-server change. The extension
moves to 0.12.1 with the module: its scripts are unchanged apart from
the version, and its stylesheet is unchanged.

### Fixed

- A dot label at twice or three times the usual distance from its dot
  could read as another point's label. Such a far position is now taken
  only where no `RuleX` or `RuleY` line lies across it from its dot (a
  rule within 1 px of the dot's center runs through the dot: the label
  may sit on either side of it, but not across it), and where its own
  dot is nearer it than every other dot by at least 4 px or a quarter
  of its own distance, whichever is more, not just nearer. This holds
  for dropped labels and for `Dot.LabelsAvoidLines` alike. The first
  pass still places labels beside their dots (the near positions) as
  before, but as placement is greedy the room a refused far spot
  leaves can change later labels: a label dropped before may now take
  a far spot that passes both tests, and with `LabelsAvoidLines` even
  labels the first pass placed may end elsewhere, or one be dropped.
  Reported by Puckdelta on v0.12.0: on its 640 px flow chart "Marchand
  P3 14:48" sat across the P3 rule, mostly in P2, and is dropped again;
  with `LabelsAvoidLines`, "Trocheck P1 1:05" took a spot 40.0 px from
  its dot and 41.9 px from another goal's. Committed output changes
  only in `plot/testdata/dot_labels_avoid_lines.svg` and its preview:
  there `LabelsAvoidLines` no longer moves "Guenther 2–1" and "Connor
  2–2" (and, in the preview, "Scheifele 1–1") to far spots that were
  across the P3 rule or about as near another goal, so they stay across
  a line. Placement only: no markup or spec change.

## [0.12.0] - 2026-12-10

Labels for Puckdelta's narrow charts, the second and third of three
pull requests from the 2026-12-10 labels spike: wrapped and staggered
band tick labels (PR 2), and dot labels that keep off end dots, try far
positions and, opt-in, move off lines (PR 3). With `X.WrapLabels` and
`Dot.LabelsAvoidLines` unset, the only output change is one golden dot
label (see Fixed). `X.WrapLabels` writes a wrapped tick label as `tspan`
lines in one `text.hp-tick`, which spec §3.3 now allows in one additive
paragraph; dot-label placement is presentation and off the wire. Spec
version 1 stands, with no fixture, client or example-server change.
`Axis.KeepTick` now resolves kept labels that collide pair by pair, the
later winning, so a kept label that collides with no other is always
drawn (Puckdelta's request #7; see Fixed). The extension moves to 0.12.0
with the module: its scripts are unchanged apart from the version, and
its stylesheet is unchanged.

### Added

- `Axis.WrapLabels`: band X tick labels that collide wrap or stagger
  before they are truncated or thinned. A label wider than its band
  splits once into two lines, after a space or an en dash ("10–" over
  "20 ft"; never at a hyphen); where that is not enough, every second
  band's label moves to a second row, whole (up to the usual 160 px
  label cap). Only when neither fits are
  labels truncated to their band, or, wrapped where they can be, thinned
  (with `KeepTick` honored). It wraps `CategoryFormat`'s text. The second
  row is kept whenever the option is set on a visible band X axis, so the
  plot is the tick size plus 2 px shorter even when nothing wraps, and
  does not move as the data changes. A wrapped label is one
  `text.hp-tick` holding a `tspan` per line. It does nothing on Y, on
  time and numeric axes, or with `Hide`. Requested by Puckdelta for its
  narrow (366 px) render: its eight shot types, thinned to four, all
  show whole; at 640 px with 16 px ticks, "Backhand", "Deflected" and
  "Wrap-around" are no longer truncated.
- `Dot.LabelsAvoidLines`: moves the mark's labels off the chart's lines
  where it can. A label that crosses the stroked line of a `Line`, an
  `Area`'s upper edge, or a `RuleX` or `RuleY` line moves to the first
  position beside its dot, in the usual order, that crosses none and is
  free of dots, rule labels and other labels (and, at twice or three
  times the distance, nearest its own dot, as for any far label); a
  label with no such position stays where it was, across the line. So
  it never drops or adds a label. Off by default, because a label then
  may sit farther from its dot. Requested by Puckdelta, whose goal
  labels cross its period rules on narrow charts. On its 366 px minimal
  repro two labels move off the rules ("Keller P1 10:11" and "Keller P2
  3:03") and five have no such position and stay. For "Trocheck P3
  0:49" and "Lowry P2 16:08" no position beside the dot fits between
  the rules; "Lowry P2 16:08" and "Barron P2 15:44" do have a free spot
  clear of the lines above-left at three times the distance, but
  "Trocheck P1 1:05"'s dot is nearer it than their own. New golden
  `plot/testdata/dot_labels_avoid_lines.svg`, with a preview.

### Changed

- Dot labels the eight positions beside their dots cannot place now try
  the same eight at twice and then three times the distance, before
  they are dropped, and take such a far position only where their own
  dot is the nearest dot to it (there is no leader line). This runs
  after every label has tried the near positions, so it moves no label
  that was drawn before: only labels that were dropped can appear. No
  committed output changed (goldens, previews, fixtures and the gallery,
  variants and recipe exports). Five labeled points on one spot now draw
  five labels, and Puckdelta's "Marchand P3 14:48" is kept on its
  640 px flow chart.

### Fixed

- Dot labels could be drawn over the end dot of a line or an area, or
  over a `Line`'s `Points` dots. Every drawn dot is now an obstacle for
  dot labels, at its drawn radius (`EndRadius`, `PointRadius`).
  Requested by Puckdelta (a goal label touching the end dot). One
  committed label moves: in `plot/testdata/dot_radius.svg`, "OT" goes
  from left of its dot, over the Shots line's end dot, to below-left.

### Fixed

- `Axis.KeepTick`: kept tick labels that collide with each other no
  longer drop kept labels that collide with nothing. One colliding pair
  used to thin the whole kept set from the first label, so on
  Puckdelta's lead chart (kept "P1", "P2", "P3" and "OT", only the last
  two too close) "P1" and "P3" were drawn. Now the later of two
  colliding kept labels wins: going from the last kept label to the
  first, each is drawn if it clears the last one drawn, so the last
  kept label and every kept label that collides with no other are
  always drawn ("P1", "P2" and "OT" there). Charts whose kept labels
  collide may draw different labels, and a `KeepTick` that keeps every
  label may draw different labels than nil does: the labels are counted
  from the last instead of the first. Without `KeepTick`, or where kept labels do
  not collide, the output is unchanged. Reported by Puckdelta.

## [0.11.0] - 2026-12-10

Tick and dot labels for Puckdelta's narrow charts (the first of three
pull requests from the 2026-12-10 labels spike), and `Line.PointRadius`.
The three new fields are Go-only and off the wire: unset, the output is
unchanged byte for byte. Dot labels now avoid rule labels and try
diagonal positions, which adds two labels to the `scatter_labels`
golden and its preview (see Changed).
Spec version 1 stands, with no spec text, fixture, client or
example-server change. The extension moves to 0.11.0 with the module:
its scripts are unchanged apart from the version, and its stylesheet is
unchanged.

### Added

- `Axis.CategoryFormat`: the tick label drawn for each category on a
  band X axis, apart from the category itself, such as "Bkhd" for
  "Backhand" on a narrow chart; `""` draws no label for that band. Ids,
  row keys, tooltips, titles, the data table and the description keep
  the full category. Labels are truncated and thinned as categories
  are, and two categories may share one. It is called once per category
  per render, in category order, so it must be pure and safe for
  concurrent use; it does nothing on other axes or with `Hide`.
  Requested by Puckdelta, whose 366 px render of its shot-type chart
  thinned 8 bands to 4: with "Bkhd", "Tip", "Defl" and "Wrap" every
  band keeps a label (shortening "Tip-in" too matters: beside "Bkhd" it
  still misses the gap).
- `Axis.KeepTick`: the categories whose tick labels survive thinning on
  a band X axis, such as the "End P2" bands among a game's goals. Where
  labels must be thinned, kept labels are drawn (thinned among
  themselves only if they collide with each other), and the other labels
  are thinned between them, each still clear of its neighbors by the
  usual gap; the axis may then draw fewer labels than without it. It is
  passed the category, not its `CategoryFormat` label. Requested by
  Puckdelta for its narrow game chart.
- `Line.PointRadius`: the radius in px of the dots `Points` draws. 0
  keeps r 4; any other value must be in [0.5, 100], like `Dot.Radius`
  (validated even without `Points`). As with `Dot.Radius`, the direct
  label moves out with it and the plot's clip widens. `Points` still
  draws no end dot, so `EndRadius` has no effect there. Requested by
  Puckdelta.

### Changed

- Dot labels whose four sides (right, left, above, below) are taken now
  try the four diagonals, below-right, below-left, above-right and
  above-left, before they are dropped. Placement is greedy in mark and
  point order, so a rescued label can take the place of a later one, and
  labels may move. `plot/testdata/scatter_labels.svg` and
  `plot/testdata/preview/scatter_labels.svg` gain two labels
  ("hyperplot" and "petite") and the gallery gains one ("catalog"); no
  other label in the goldens, previews, fixtures or example exports
  moves.

### Fixed

- Dot labels could be drawn over the labels of `RuleX`, `RuleY`,
  `SpanX` and `SpanY`. Each drawn rule label is now an obstacle for dot
  labels, like a dot, from a font size above its baseline to a fifth of
  one below it. No committed output changed; a chart where a dot label
  sat on a rule label places that label elsewhere, or drops it.

## [0.10.0] - 2026-12-10

The rink's Phase 2 (ADR 0008): a binned heat map of shot counts or
rates, drawn under the shots and over the ice, with the rink's lines
over it, in the Go server and in the Python and Node example servers,
with a heat view in the shot-map recipe and a cells card in the gallery
and the variants. Spec version 1 stands: cells and `g.hp-overlay` are
additive (spec.md §2.3), and a version-1 client reads cells as scatter
points. One breaking change: `Palette` gains a field (see Changed). The
extension moves to 0.10.0 with the module: its scripts are unchanged
apart from the version, and `hx-plot.css` gains the ramp and a halo on
the focus ring. ADR 0008 is accepted.

### Added

- `plot.Cells`, a grid of square cells in data units coloured in 2 to 7
  steps of a sequential ramp by caller-chosen `Thresholds` (an edge
  starts the step above it): one `path.hp-cell.hp-q{N}` per cell with a
  value, row-major from the bottom row, with an id keyed by the cell's
  centre (`{id}-c-{series}-{cell}`) so it stays put as other cells empty,
  a native title and a fallback opacity per step. A missing value is not
  drawn. Hover is the scatter mode at cell centres, with the cell's x
  and y ranges (or `Headings`) as the heading and its formatted value (or
  `Texts`) without a colour key; the legend shows one key per step with
  its range; the table has a row per cell; the description names the
  highest cells. A chart holds at most one `Cells`, beside dots and
  annotations only, on `Floats` x; grids are capped at 2,000 cells, and
  a fixed `X.Domain` edge must sit on a grid line. Values never make
  `Render` fail.
- `plot.BinXY`, `plot.Ratio` and `plot.NiceThresholds`: count points
  into a grid exactly as `Cells` draws it, divide two grids (a goal
  rate, with a minimum number of shots), and pick round thresholds once
  for a live chart. Each returns nil for bad arguments, never an error.
- `Palette.Sequential`, the ramp's seven steps (`--hp-seq-1` to
  `--hp-seq-7`, classes `hp-q1` to `hp-q7`): ColorBrewer Blues in the
  default theme and a phosphor ramp in `TraceTheme()`, each moving away
  from the surface in both schemes and checked under three colour-vision
  simulations. An empty step falls back to the default theme's.
- `Shape.Over`: draws a shape over the data, in a new `g.hp-overlay`
  right after `g.hp-marks` (clipped, `aria-hidden`), so a rink's lines
  show over opaque cells. The validators check its place, clip and
  children.
- The `cells-xy` conformance fixture: cells beside dots, a missing
  value, cells outside the x domain, a heading and a text, and an
  over-shape. The Python and Node example servers draw `cells` and a
  shape's `over`, and `cells-xy` joins the fixtures every port must
  pass (`HPREQUIRE`).
- The shot-map recipe's heat view: a season's shots binned in 5 ft
  cells over the whole rink, and, for display only (a stream overlay),
  tonight's shots over the season's 10 ft cells on the attacking half.
  The gallery gains a room heat map and the variants' annotations page
  a court with its lines over binned shots.

### Changed

- **Breaking:** `Palette` has a new field, `Sequential`, so a `Palette`
  literal without field names no longer compiles; name the fields. A
  keyed literal that leaves it empty gets the default ramp.
- `LegendAuto` shows the legend for a chart with cells even when it has
  one series, since the ramp's keys are its only scale.
- The stylesheet edges the mode-`xy` focus ring (`circle.hp-focus`) with
  a 1 px halo in the surface colour (`Canvas` under forced colours). Over
  the ramp's darkest steps the bare ring was all but invisible (1.38:1
  on the light theme's darkest step, about 1.05:1 in dark); a browser
  test now measures it at 3:1 or more over the two darkest steps in both
  schemes, with and without forced colours. Over the bare surface the
  halo does not show; on scatter charts it shows only where the ring
  crosses a dot or a bubble, parting the two.

## [0.9.1] - 2026-12-10

`Chart.Class`, author classes on the root `<svg>`, for a page that
renders a chart twice and shows one at a breakpoint. Spec version 1
stands: the change is additive. The extension moves to 0.9.1 with the
module: its scripts are unchanged apart from the version, and its
stylesheet is unchanged.

### Added

- `Chart.Class`: author classes on the root `<svg>`, after hyperplot's
  own (`class="hp hp-anim narrow"`), for a page's stylesheet. Puckdelta
  asked for it for its narrow twin render: each chart is rendered 640
  and 366 wide, and CSS shows one of the two at 720 px. The names follow
  a mark's `Class` rules: ASCII letters, digits, `-` and `_`, starting
  with a letter, and never `hp` or `hp-*`, which are reserved, so
  `Render` returns an error for `hp-n` (`hyperplot: Class name "hp-n" is
  reserved (hp and hp-* are hyperplot's)`). The same classes go on a
  `Standalone` root. Additive in spec 1: spec.md §3.2 now says the root
  MAY carry author classes after the `hp-*` ones, and the client, which
  reads the root's classes as tokens, is unchanged. Go-only: the Python
  and Node examples don't take it. With `Class` empty the output is
  unchanged byte for byte.

## [0.9.0] - 2026-12-10

A rink under a shot map (Puckdelta's request, Phase 1 of the design
spike of 2026-12-09): an equal-unit plot box, a switch for the x axis
line, and a generic `Shape` annotation, with a rink recipe built on
them. Spec version 1 stands: shapes are additive (spec.md §2.3), and a
version-1 client slides and ignores them as it does any `hp-xa`
annotation. The extension moves to 0.9.0 with the module: its scripts
are unchanged apart from the version, and `hx-plot.css` gains the
`.hp-shape` rules.

### Added

- `Chart.EqualScale`: one x unit spans as many pixels as one y unit, for
  data in physical units (a rink, a court, a floor plan), so circles
  stay round. It needs `X.Domain` and `Y.Domain` and `Floats` x values
  (or none yet, so a shot map renders before its first shot); otherwise
  `Render` returns an error. It is applied after the usual layout and
  only ever shrinks the plot, which is centred in the space it leaves;
  `Width` and `Height` stay as given. The plot never shrinks below 1 px
  wide or high: where the equal size would be smaller (domains of very
  different spans in a small chart, such as x 0 to 1 against y 0 to
  1000), it stops at 1 px and the two scales stay unequal, so the plot
  box is never empty (spec §4.2). Not a map projection: geographic
  maps stay a non-goal.
- `Axis.NoLine`: hides the x axis line (`line.hp-baseline`), whose ink
  ran along a rink's bottom boards through its rounded corners. It
  applies to X only.
- `plot.Shape`, an annotation of lines, arcs, circles and rounded
  rectangles in data units (`ShapeLine`, `ShapeCircle`, `ShapeArc`,
  `ShapeRect`), drawn under the data as one `path.hp-shape.hp-xa` per
  mark in `g.hp-annot`, before the rules and ranges, stroked in the axis
  ink or, with `Fill`, a faint wash (`hp-shape-fill`). `Class` styles
  each group from a page's stylesheet; `Label` adds a sentence to the
  generated description ("Drawn over an NHL rink."). Shapes are
  decoration: no slot, legend entry, tooltip, table row, id, `<title>`
  or focus, and a pointer passes through them. On a sliding linear x
  they move with the data, in existing clients too. Their figures join
  the automatic domains. A figure with a missing coordinate or a bad
  radius is not drawn; a `Shape` on `Times` or `Categories` x is an
  error. Spec 1 (additive) describes shapes in §3.3 and §3.4 and lists
  `hp-shape` and `hp-shape-fill` in Appendix C; `hx-plot.css` gains
  their rules, with `CanvasText` in forced colours. Neither validator
  needed a new check.
- New fixture `annotations-shape`: every kind of figure, a filled shape,
  author classes, figures that are not drawn, a shape that draws
  nothing, and a rule beside the shapes whose id they leave alone.
- The `shot-map` recipe in `examples/recipes/`: a rink preset built from
  `Shape` marks (one per group of markings, so a page colours each),
  under a shot scatter with `EqualScale`, the axes, grid and baseline
  hidden; a half rink is the same preset with `X.Domain` 0 to 100. Its
  `rink.css` colours the markings for 3:1 against the surface in light
  and dark, inside `@media (forced-colors: none)`. Callers copy it; the
  hockey stays out of the core.
- The Python and Node example renderers draw `shape` marks and pass the
  new fixture; `make conformance` requires it from each. They also take
  `equal_scale` / `equalScale` and `x_no_line` / `x.noLine`, as Go does.
- Gallery and variants cards: "Shapes at equal scale" in the gallery (a
  room's plan in meters under sensors) and on the variants annotations
  page (a basketball half court under shots).

### Changed

- The Node example renderer's description of an `xy` chart no longer
  ends its x axis sentence with "N points.", which Go's and Python's
  never wrote; the new fixture's description is the same text in all
  three.

## [0.8.1] - 2026-12-09

Two fixes. Bubble charts with an automatic linear domain no longer run
far past their data. In `hx-plot.js`, tooltips keep clear of a sticky
header that the page declares as its `scroll-padding-top`. Spec version 1
stands and nothing on the wire changed. Output does change for bubble charts
with automatic linear domains: they get tighter domains (see Fixed). The
extension moves to 0.8.1 with the module. `hx-plot.js` gains the
tooltip inset. Its companions are unchanged apart from the version, and its
stylesheet is unchanged.

### Changed

- `hx-plot.js`: tooltips keep clear of a sticky header that the page
  declares as its `scroll-padding-top`
  (`html { scroll-padding-top: 57px }`). The extension reads the root element's computed value (a
  percentage is of the viewport's height; `auto`, the default, is 0) and
  treats the band above it as covered: a tooltip, pointer or keyboard,
  is placed below it (flipping below its point rather than reaching
  under the header), and a keyboard tooltip hides while its point, or
  in modes `x` and `band` the plot's whole vertical span, is under it,
  as it already did off screen. Pages without `scroll-padding-top` are
  unchanged. Requested by the vibehyper.media site, where a keyboard
  tooltip sat hidden under the header for about 240 px of scroll. No
  new attribute, config or CSS variable; spec.md §6 now describes it
  and spec version 1 stands (client behaviour, no change to the wire).
  The client README's "Styling" section shows the rule.

### Fixed

- Bubble charts: an automatic linear domain no longer runs far past the
  data. Each end used to move out by span·R/(P−2R) for the largest
  bubble wherever it was, and `Nice` then rounded the padded domain
  outward, which in a short plot ratcheted it (the README's bubble tile
  at 320 × 160 got 0 to 600 for latencies of 130 to 330 ms, and −500 to
  500 with `Y.Zero`; bars of 30 to 50 beside bubbles −100 to 100). Now
  the domain is rounded first, as for any chart, and kept, round ends
  and all, when every bubble fits inside it (the tile: 0 to 400, with or
  without `Y.Zero`); otherwise an end moves out just past the bubbles
  that reach beyond it, at a margin of r·S/(P−2R), is not rounded again (its ends
  may be unround, like a candle chart's padded x domain) and never
  crosses zero, so a bubble at a zero baseline is cut by the plot's
  edge. An extended axis keeps the tick step of the round domain, so
  every tick it had is among its ticks, plus any multiples of the step
  in the extension; where those would crowd a short or narrow plot (y
  ticks less than the tick font size apart; x ticks closer than the
  widest label plus a gap: in Go the measured width plus the gap it
  keeps between x labels (12 px by default), half the widest more when
  an edge label anchored at its end would still crowd, and in the
  Python and Node examples an estimate plus 12 px), every k-th multiple
  is drawn: the multiples of k·step, or, where every k-th from the
  lowest would keep one more, those (never fewer than two, even when the
  two crowd), except that when 0 is among the multiples and at least two
  multiples of k·step are inside, those are drawn, so a 0 tick stays. Go
  does not thin an extended x's labels again by its usual rule (every
  k-th from the first, which could leave one label on a narrow plot).
  Where the two labels left would still overlap in Go, an edge one
  anchored at its end, Go takes the k whose labels clear by the gap, or
  else leave the most space, so a 110 px chart draws −0.038 and −0.012,
  not −0.038 and −0.008 over it; only when every k overlaps (a plot
  narrower than two labels) are the two drawn overlapping. At
  the threshold a domain jumps from round ends to extended ones, as a
  candle chart's does. Fixed domains, categories and the time-axis
  padding are unchanged, and nothing on the wire changed
  (spec version 1, the `bubble-xy` fixture fixes both domains). Output
  changes for bubble charts with automatic linear domains: the `bubble`
  golden now draws x 20 to 90.13 and y 50 to 250 (was 10 to 100 and 0 to
  300). `examples/charttypes` drops the fixed y domain it worked around
  this with; its thumbnails are unchanged. The Python and Node examples
  follow the same rule (docs/DESIGN.md, "Bubble padding").

## [0.8.0] - 2026-12-08

Dot and end-dot radius (`Dot.Radius`, `Line.EndRadius`,
`Area.EndRadius`), a fix in `hx-plot.js` that hides a keyboard tooltip
while its point is off screen, a "Styling" section in the client README
and a bubble thumbnail in the README's chart-type grid. The radius
fields are Go-only and off the wire: with them at 0 the output is
unchanged byte for byte. Spec version 1 stands; nothing on the wire
changed. The extension moves to 0.8.0 with the module: `hx-plot.js`
gains the tooltip fix, its companions are unchanged apart from the
version, and its stylesheet is unchanged.

### Added

- README: a bubble thumbnail in "What it draws", after scatter, so the
  grid shows 10 chart types (three rows of three, then sparklines
  centered alone in a fourth). `examples/charttypes` draws it
  (`preview/bubble.svg`, `preview/bubble-dark.svg`), and its test checks
  the grid's rows as well as its order.
- Dot sizes: `Dot.Radius` sets the radius in px of a `Dot`'s plain dots,
  and `Line.EndRadius` and `Area.EndRadius` that of a series' end dot
  (`circle.hp-end`). 0 keeps r 4; any other value must be in [0.5, 100]
  (`hyperplot: mark 2 (Dot "Goals"): Radius 200 is out of range (0.5 to
  100)`). `Radius` is ignored for a bubble (a `Dot` with `Size`), and
  `EndRadius` for a line with `Points`, whose dots stay r 4. Dot labels,
  direct labels and the right margin follow the radius (a direct label
  beside a large end dot is truncated more, or dropped, so it stays
  inside the chart), and the plot's clip rect overhangs by
  `max(6, min(R + 2, 12))` px for the largest plain dot radius R, so an
  edge dot up to r 10 stays whole (a larger one is cut at the edge, as
  a bubble is); domains are not widened. The clip rect is shared, so
  with a dot larger than r 4 every mark and annotation outside a fixed
  domain may show up to that overhang (at most 12 px, against 6) past
  the plot, into the header, legend row and tick column. The
  ring is CSS (`.hp .goal .hp-dot, .hp .hp-end.goal { stroke-width:
  3px }` with `Class: "goal"`). Go-only and off the wire: with the
  fields at 0 the output is unchanged byte for byte. The variants
  scatter page gains a "Two dot sizes" card.
- `client/README.md`: a "Styling" section. `hx-plot.css` gives `.hp-tip`
  a `z-index` of 1000; a page with a sticky header or nav at a lower
  `z-index` lowers the tooltip's below it in a rule loaded after
  `hx-plot.css` (`.hp-tip { z-index: 10 }`).

### Fixed

- `hx-plot.js`: a keyboard tooltip whose point was scrolled out of the
  viewport stayed pinned to the viewport's edge (top 8 px) over unrelated
  content until the point scrolled back. It now hides while its point is
  off screen (in modes `x` and `band`, while the plot's whole vertical
  span is) and shows again when the point returns; the active point, the
  crosshair, band highlight or ring, focus and the status region are
  kept. Pointer tooltips are unchanged. spec.md §6 now describes this;
  spec version 1 stands (client behaviour toward the stated intent, no
  change to the wire).

## [0.7.0] - 2026-12-07

Bubble charts (ADR 0007, wave W4), drawn by the Go reference server and
the Python and Node examples, and a chart-type index in the README.
Bubbles are an additive change to spec version 1: a new class, a value
with parts and part columns in the point table, pinned by the new
`bubble-xy` fixture. The extension moves to 0.7.0 with the module; its
scripts are unchanged apart from the version, and `hx-plot.css` gains
the `.hp-bubble` rule, so every standalone SVG that embeds the
stylesheet changes by that one line. A `Dot` without `Size` is drawn
as before.

### Added

- README: "What it draws", a 3 × 3 grid of every chart type (line, area,
  bar, waterfall, box plot, candlestick, scatter, annotations and
  sparklines), each thumbnail in light and dark and linked to its live
  charts. `examples/charttypes` draws the thumbnails as standalone SVG
  files in `preview/`, which its test keeps current (`make golden`
  rewrites them) and checks the README's grid against.
- Bubble charts: `Dot.Size` and `Chart.Bubble` (`plot.BubbleScale`:
  `Label`, `Unit`, `Format`, `Max`, `Radius`). A sized `Dot` draws each
  point as `circle.hp-dot.hp-bubble` whose area follows the size,
  `r = Radius·sqrt(size/Max)` (`Radius` 20 px by default; `Max` 0 takes
  the largest drawn size), on one scale for every sized `Dot`, clamped to
  a quarter of the plot's shorter side, at 55% fill opacity, in data
  order. A missing or negative size leaves the point out (no circle, no
  row), as a missing y does. Its reading is in parts, `41 ms; Requests
  1.2K`, in the tooltip, the native title and the table. Automatic x
  (time or linear) and y domains are padded once so the largest bubble
  fits; categories and fixed domains are not. The description says
  "Bubble chart" and gives the size range ("Requests, 12 to 4,800 (shown
  as area)"), with notes for all-zero sizes and clamped bubbles. A
  `Bubble.Max` that is negative or not finite, or a `Bubble.Radius`
  outside [1, 1000], is an error, as is a `Size` whose length differs
  from `X`. A `Dot` without `Size` is drawn byte for byte as before, and
  sized and plain dots may share a chart. Known limit (ADR 0007's plan,
  question 18, decided 2026-12-07): the pointer finds a bubble by its
  centre within 12 CSS px (24 for touch), so the outer part of a large bubble activates
  nothing, or a nearer centre; its native title still reads there. (ADR
  0007, wave W4.)
- Spec 1 (additive) gains bubbles: `hp-bubble` (§3.3, Appendix C), a
  bubble's value with parts (§3.5), bubbles in the native-title rule with
  an informative note on the centre hit (§3.7), and part columns in the
  point table of
  mode `xy` (§3.8): with a sized dot the Y column becomes the y value and
  the size label, whose cells join to the row's value. Both validators
  check the new table rule (`TestCheckersAgree`). `hx-plot.css` gains the
  `.hp-bubble` rule; the scripts are unchanged.
- New fixture `bubble-xy` (two series on a fixed linear domain, a fixed
  `bubble.max`, a big bubble under a small one, a zero size and a
  missing size), with the fixture input keys `size` on a dot and
  `bubble` on the chart, and a client expectation that a pointer on the
  small bubble's centre reads the small one.
- The Python and Node example renderers draw bubbles (the sqrt scale,
  the clamp, the padding, the parts and part columns) and pass
  `bubble-xy`; `make conformance` requires it from each.
- Bubbles in the gallery (two tiers with a unit, and bubbles beside
  plain dots), and two cards on the variants' scatter page: a static one
  with automatic domains and a live one sliding on a time axis with a
  fixed `Max`.

### Fixed

- A tooltip, table or description value from 999,950,000,000,000 up to
  1e15, which rounds to 1e15, read "1.0×1¹⁵"; it now reads "1×10¹⁵",
  as 1e15 itself does.

## [0.6.0] - 2026-12-06

Layout controls for the Go reference server, requested by Puckdelta's
design: per-role type sizes, a bar corner radius, a way to turn direct
labels off and floor-band spans. None of them touches the wire: they
change geometry and presentation attributes only, so the spec stays at
version 1 with no fixture change, the Python and Node examples are
unchanged, and `hx-plot.css` is unchanged. The extension moves to 0.6.0
with the module; its scripts are unchanged apart from the version. With
none of them set, every chart is drawn byte for byte as before.

### Added

- `Chart.TypeSizes` (`plot.TypeSizes`): the font size of each kind of
  chart text in pixels, `Tick`, `AxisLabel`, `RuleLabel` (`RuleY`,
  `RuleX`, `SpanX` and `SpanY` labels), `DotLabel` (dot labels and
  waterfall value labels), `DirectLabel` and `Legend`; a zero field means
  `FontSize`. The layout measures every text at its own role's size
  (widths, rows, margins, thinning, collision and placement), so every
  role at 16 with `FontSize` 12 has the same geometry as `FontSize` 16
  (without a visible title, which is sized from `FontSize`). A
  text whose size differs from `FontSize` gets a `font-size` attribute
  (on the text, or on a group holding only that role's texts), never
  `style=`; the title stays 1.25 × `FontSize` and "No data" stays at
  `FontSize`. A non-zero field must be finite and within [4, 96], as
  `FontSize` is (`hyperplot: TypeSizes.Tick 2 is out of range [4, 96]`).
- `Chart.BarRadius` and `plot.SquareCorners`: the corner radius of a
  bar's data end in pixels; 0 keeps the default 4, a positive value (at
  most 96) sets it, and `SquareCorners` (any finite negative value) draws
  square corners. Bars keep the same path commands (`A0,0` arcs when
  square), so `d` still transitions. NaN, ±Inf and values above 96 are
  errors. Waterfall steps, boxes, candles and legend keys are unchanged.
- `Chart.DirectLabels` (`plot.DirectLabelMode`): `DirectLabelsAuto`, the
  default, keeps today's rules; `DirectLabelsHide` never draws the series
  names at line ends and keeps no right margin for them, which also keeps
  a live chart's right margin from moving as its labels come and go. End
  dots and the legend's rule are unchanged. An unknown mode is an error.
- `SpanX.Height`: a span's height in pixels measured up from the plot's
  floor (its bottom edge, not the zero baseline), for short floor bands;
  0 means the full plot height, as before, and a value above the plot
  height is clamped to it. The path keeps the same commands, so `d`
  still transitions, and the label stays on the plot's top row. A
  negative or non-finite `Height` is an error that names the mark.
- A test in `plot` that fails if `Stylesheet()` (and so `hx-plot.css`)
  uses `@layer`, `@import` or `!important`, so pages can load the
  stylesheet inside a cascade layer; DESIGN.md's CSS section says so.
  Requested by Puckdelta.
- spec.md Appendix C (informative) says that the reference server does
  not rename or remove the classes it lists within spec version 1, so
  pages may style them. Nothing else in the spec changes.

## [0.5.0] - 2026-12-04

Wave W13 of [ADR 0007](docs/adr/0007-new-chart-types.md), ahead of the
waves before it because Puckdelta asked for it: `plot.RuleX`,
`plot.SpanX` and `plot.SpanY`, vertical rules and shaded ranges with
`Class`, drawn by the Go, Python and Node servers. The spec stays at
version 1: the additions are additive (spec.md §2.3). The extension
moves to 0.5.0 with the module: its scripts are unchanged apart from the
version, and `hx-plot.css` gains the `.hp-span` rules.

### Added

- `plot.RuleX`, `plot.SpanX` and `plot.SpanY`: vertical rules (deploys,
  incidents, period ends), shaded x ranges (maintenance windows, power
  plays) and a shaded y range (a target zone), drawn in a new
  `g.hp-annot` group behind the data. A rule is a 1 px line like a
  `RuleY`, at the band centre over categories; a span is a 6% wash of
  the text colour, covering whole bands over categories, and at least
  1 px wide, so a very short range never vanishes. Labels are optional:
  a `RuleX`'s at the top of the plot, flipped to the left of the rule
  or dropped when it collides; a `SpanX`'s inside its left edge, drawn
  only where it fits inside the range and dropped otherwise; a
  `SpanY`'s at its right end. Rule and span labels are placed in mark
  order. Annotations are not series: no slot, no
  legend entry, no tooltip, no table row; the description lists them
  ("Marked: Deploy v2.1 at 2:10 PM. Shaded: Maintenance from 2:30 PM to
  2:45 PM. Shaded on the y axis: Target from 40 to 60."). They join the
  automatic x and y domains, as `RuleY` does; an explicit `X.Domain`, `X.TimeDomain` or `Y.Domain` is kept exactly,
  and an annotation outside it is clipped, unlabelled and left out of
  the description. On a sliding window, rules and `SpanX` ranges
  (`hp-xa`) move with the data, in existing clients too. A reversed or
  missing range is not drawn; a mismatched length or a wrong x kind is
  an error that names the mark. `RuleY` is unchanged. (ADR 0007, wave
  W13, built ahead of order.)
- `Class` on `RuleX`, `SpanX` and `SpanY`, with the same names, limits
  and errors as a series' `Class`: written after the `hp-*` classes on
  each rule's line and span's path, never on labels, and not part of an
  annotation's id. DESIGN.md documents an order-independent rule,
  `.hp .hp-span.pd-edm { fill: …; fill-opacity: .15 }`, wrapped in
  `@media (forced-colors: none)` so forced colours still show the
  theme's `Highlight` wash. Requested by Puckdelta.
- Spec 1 (additive) gains `g.hp-annot` in the element order, with no
  `transform` on it, inside it, or on any ancestor of an `hp-xa`
  element (§3.3); `{id}-a-{annKey}` ids for rules and ranges and
  `{id}-a-{annKey}-l` for their labels, with the annotation key set
  (§4.1); and annotation elements among those that may carry author
  classes (§3.3, Appendix C). Both validators check the new rules
  (`TestCheckersAgree`). `hx-plot.css` gains the `.hp-span` rules,
  including a forced-colours `Highlight` wash; the scripts are unchanged.
- New fixtures `annotations-time` (two frames of a sliding window: rules
  and a span crossing the window start stay anchored, the client's slide
  decision is `slide`) and `annotations-linear` (a game chart on an
  explicit domain: period rules, classed and overlapping spans, a short
  span, a span to the domain's end, and a rule outside the domain that is
  clipped, unlabelled and left out of the description).
- The Python and Node example renderers draw `RuleX`, `SpanX` and
  `SpanY` and pass both new fixtures; `make conformance` requires them
  from each.
- Annotations in the gallery, and vertical rules and shaded ranges on
  the variants' annotations page, sliding over SSE included, with a card
  shaped like Puckdelta's game chart.

## [0.4.0] - 2026-12-04

Wave W3 of [ADR 0007](docs/adr/0007-new-chart-types.md): `plot.Box` and
`plot.Candle`, drawn by the Go, Python and Node servers, and `Class`, so
a page can colour a series from its own stylesheet. The spec stays at
version 1: the additions are additive (spec.md §2.3). The extension moves
to 0.4.0 with the module: `hx-plot.js` copies author classes onto tooltip
keys, the companions are unchanged apart from the version, and
`hx-plot.css` gains the box and candle rules.

### Added

- `plot.Box`, a box plot over categories, side by side at grouped-bar
  width. Each box comes from raw `Samples` (quartiles by R's type 7, the
  NumPy and d3 default; whiskers by Tukey's 1.5 IQR fences, inclusive,
  with the samples beyond them drawn as outliers, or to the extremes with
  `MinMax`) or from precomputed `BoxStats`. One `path.hp-box` holds the
  box, whiskers and caps, `path.hp-median` the median, and
  `circle.hp-outlier` each outlier (the first 50 per box with a
  `<title>`). Its reading is in parts (`Low 1; Q1 3.25; Median 5.5; Q3
  7.75; High 9; Outliers 1 (40); n 10`), with a part column each in the
  table. A summary out of order is not drawn and the description counts
  it. Boxes are at most `BarWidth` wide, as bars are. Every outlier is
  drawn (no cap): 10⁶ normal samples give about 7,000 outliers and
  782 KB of SVG, so pass `Stats` for data that large. (ADR 0007, wave W3.)
- `plot.Candle`, a candlestick series on a time, linear or category axis:
  one `path.hp-candle` per candle, wick and body together, hollow when it
  closes up (`hp-up`) and filled when it closes down (`hp-down`), never
  red and green. Bodies are 0.6 of the smallest gap between candles, at
  most `BarWidth`; below 5 px every candle becomes an OHLC bar
  (`hp-ohlc`). Its reading is `Open 10.2; High 12; Low 9.8; Close 11.5;
  Change +1.3`, in mode `x` on a time or linear axis (so a candle chart
  slides and brushes) and `band` on categories. An automatic x domain on
  a time or linear axis is widened by half the smallest gap between drawn
  candles on each side, so the first and last bodies are whole; a fixed
  `X.TimeDomain` or `X.Domain`, as a sliding window uses, is kept exactly.
  A candle with a missing price, or prices out of order, is not drawn; it
  reads `–` on categories, or where another series has a point at its x,
  and otherwise has no row. The description counts the ones out of order.
  The legend shows the encoding, as the waterfall's does: a hollow "Up"
  key and a filled "Down" key in the series color, then any lines. Lines
  and annotations may share its chart, so a moving average sits on the
  candles. (ADR 0007, wave W3.)
- Spec 1 (additive) gains the box and candle classes (Appendix C), the
  `{id}-m-` median ids and the candle key set (§4.1), and boxes and candles
  in the mode, parts and native-title rules. Both validators check the new
  ids (`TestCheckersAgree` covers box and candle charts and mutations).
  New fixtures `box-band` and `candle-time`, with client expectations
  (band hit and select on a box; hover snap, select and brush on a
  candle). `hx-plot.css` gains the `.hp-box`, `.hp-median`,
  `.hp-outlier`, `.hp-candle` and `.hp-ohlc` rules; the scripts are
  unchanged.
- A box plot and a candlestick card in the gallery, and box and candle
  pages in `examples/variants`. Box covers static, poll, select to a
  histogram of a box's samples, autosize and themes; it has no slide or
  brush, because it sits on a band axis. Candle covers every mode,
  including one candle a second sliding over SSE and a brush that zooms
  half a year of OHLC bars back into candles. Both pages are checked by
  hpcheck and by the examples browser test.
- The Python and Node example renderers draw box plots and candlesticks
  and pass `box-band` and `candle-time`; `make conformance` now requires
  both from each.
- `Class` on `Line`, `Area`, `Bar`, `Dot`, `Waterfall`, `Box`, `Candle`
  and `Sparkline`: author CSS classes, so a page colours a series from
  its own stylesheet (a team's colour) under a strict CSP, with no
  `style=`. The classes are written after `hp-s{N}` on the series group,
  its legend keys (a waterfall's Increase and Decrease, not its neutral
  Total; a candle's Up and Down) and its end dot, and on a sparkline's
  group; never on labels. Names are ASCII letters, digits, `-` and `_`,
  starting with a letter, at most 64 bytes; `hp` and `hp-*` in any case
  are reserved, and `Render` returns an error for an invalid name. An
  empty `Class` changes no byte of the output, and `Class` is not part of
  the default id. DESIGN.md and the README document an order-independent
  rule, `:is(.hp, .hp-spark, .hp-tip) .team-tor { color: … }`, with its
  caveats (the palette's checks don't cover author colours; a standalone
  file keeps its slot colour). The theming recipe adds a chart coloured
  this way. Requested by Puckdelta.
- The extension copies a series group's author classes onto its tooltip
  keys (`span.hp-key.hp-s1.team-tor`), leaving out `hp` and `hp-*`, and
  refills an open tooltip after a swap that changed only those classes.
- Spec 1 (additive) gains author classes: a series group MAY carry
  classes after `hp-series` and `hp-s{N}`, never `hp` or `hp-*` (§3.3),
  the specificity note and recipe (§3.4), tooltip keys that copy them
  (§6.5), unknown classes ignored (§2.2) and an Appendix C row. New
  fixture `series-class`, with server assertions on groups, legend keys
  and end dots, and a client expectation on tooltip keys.
- The Python and Node example renderers write `Class` (`class` in the
  fixture input) and pass `series-class`; `make conformance` requires it
  from each.

### Changed

- `make check` now runs what CI runs on one machine more closely: `make
  py-oldest` runs both Python suites on `PYTHON_OLDEST` (Python 3.10, the
  oldest in CI's matrix), and `make lint` and `make fmt` build gofumpt,
  staticcheck and golangci-lint at `ci.yml`'s pinned versions with `go
  run`. An optional, git-ignored `local.mk` holds per-machine settings,
  and `TestLocalToolsMatchCI` fails when the Makefile and CI drift.

### Fixed

- `time_value` in the spec's Appendix B (and its copy,
  `examples/python/hp_wire.py`) wrote years before 1000 without leading
  zeros (`1-01-01T00:00:00Z`) on Linux with Python 3.10, because
  `strftime('%Y')` follows the C library there; it now formats the year
  as four digits itself. hpcheck's brush request had the same pattern.

## [0.3.0] - 2026-12-02

The first new chart type of [ADR 0007](docs/adr/0007-new-chart-types.md)
(wave W2): `plot.Waterfall` and values with parts, drawn by the Go, Python
and Node servers. The spec stays at version 1: the additions are additive
(spec.md §2.3). The extension moves to 0.3.0 with the
module: its scripts are unchanged apart from the version, and
`hx-plot.css` gains the waterfall rules.

### Added

- `plot.Waterfall`, a running total drawn as floating bars: increases
  hollow, decreases filled, totals from zero in neutral ink, 1 px links at
  each running total. Its readings are the first with **parts**
  (`Change +30; Total 130`), and its table gives each part its own column
  (`th[data-hp-part]`). Spec 1 gains the parts and part-column text, the
  `{id}-l-` link ids and Appendix B's `join_parts`; both validators check
  part columns by joining them (`TestCheckersAgree` keeps them in step);
  new fixture `waterfall-band`; a gallery entry and a waterfall page in
  `examples/variants`. The Python and Node example renderers draw it too
  (without value labels) and pass `waterfall-band`. (ADR 0007, wave W2.)
- `examples/variants`, a live gallery: one page per chart type (line,
  area, bar, waterfall, scatter, annotations, compact), each card a chart beside the
  Go function that drew it and the modes it supports: static, a sliding
  window over SSE, polling with content tags, select to a detail panel,
  brush to zoom, autosize (width and both) and themes (light, dark,
  Trace), under a strict CSP. The index is a chart-type × mode matrix
  that links each check mark to its card and gives the reason for each
  dash. Takes `-addr`, `-speed`, `-now`, `-utc` and `-out DIR`. hpcheck
  checks its export and its server (`spec/hpcheck/targets/variants.json`)
  in `make conformance`, and the examples browser test opens every page.
- `examples/recipes/trace-theme`: the first example of `plot.TraceTheme()`,
  the opt-in branded palette, served with `TraceTheme().CSS()` in place of
  `Stylesheet()`. It has three charts using all eight slots, light (paper)
  and dark (glass), switched with plain links; `-out DIR` export; and
  preview SVGs drawn with `Chart.Theme`.
- `examples/recipes/sse-events`: one SSE stream that sends chart frames and
  a named `alert` event (`hx.Stream.Event`) when the queue crosses its
  limit; an alerts panel reacts with `hx-trigger="alert from:body"` and a
  GET, with no script and no `hx-on`; a reconnect with `Last-Event-ID`
  replays a missed alert, and the panel also re-reads the list whenever a
  stream opens (`htmx:sse:after:connection from:body`), which covers the
  gap a new stream cannot replay. Its real-browser test is
  `client/browser/recipe-sse-events.browser.mjs`.
- `examples/recipes/errors-noswap`: what a live chart does when its server
  fails. `noSwap` keeps the last good frame through 503 (with
  `Retry-After`), 500 (a real render error), 429, a timeout and 204. A
  status line written by a same-origin script from `htmx:after:request`
  and `htmx:error` says why, and skips polls during a `Retry-After` wait.
  The handler renders before it writes, answers failures in plain text
  with `no-store`, logs them, and writes nothing to a client that has gone
  away. Real-browser test: `client/browser/recipe-errors-noswap.browser.mjs`.
- The server guide's Python server serves its SSE variant at `/live`: a
  page whose chart connects to `/stream` with `hx-sse:connect`,
  `innerMorph` and `hx-plot:autosize`.
  `client/browser/tutorial-stream.browser.mjs` builds the guide's server
  from its Markdown and runs both its pages in Chrome.
- The Python and Node example renderers (`examples/python/render.py`,
  `examples/node/render.mjs`) draw areas (to zero or to a base), dots on
  a time, linear or band x axis, horizontal rules, and stacked bars (by
  category, positive and negative apart) and areas, and mix marks that
  share one kind of x. Both are rebuilt as one pipeline with the same
  stages and names: x mappers, y mappers, the mark list with one drawer
  per kind, the mode chooser with one tips writer per mode, table
  writers, the key-set helper, and stacking. Their output for every
  fixture they drew before and every chart the example servers draw is
  unchanged, byte for byte.

### Changed

- `make conformance` now requires the `scatter-xy` and `waterfall-band`
  fixtures of the Python and Node fixture output too, so both examples pass
  every fixture.
- The Python and Node example renderers let lines and bars share a chart
  (it is mode `band`), and their errors name the mark by its index.
  Node now rejects an unknown mark type, which it used to draw as a line.
- The Python and Node example renderers agree with the Go renderer on
  data: a value beyond ±1e300 is missing (Python used to raise
  `OverflowError` on bars of 1e308 and -1e308, and to plot such values),
  a category given twice in one bar series is an error (Python used to
  drop the later value), several values of one series at one x are all
  listed in the tip and the table cell, joined by ", " (Python listed the
  first), an area's base is ignored when the chart stacks, Python widens
  an automatic linear x domain to whole tick steps (as Node and, with its
  own tick count, Go do), and a series named `""`
  is unnamed, shown as "Series N" (Node showed an empty name).

### Fixed

- The server guide's `/stream` sent `retry:` in a message of its own,
  which hx-sse 4.0.2 ignores. It now rides on the first frame.

## [0.2.0] - 2026-11-29

The first release: the Go module's first tag, shared with the `hx-plot`
extension's version 0.2.0 (the v0 client was `hyperplot.js` 0.1.0; there
is no `v0.1.0` tag). The npm package `htmx-ext-plot` is not published
yet. The project is now presented as an htmx extension first: `hx-plot`
(npm `htmx-ext-plot`) for charts a server renders as SVG, with a
language-neutral wire spec, and the Go library as its reference server ([ADR 0005](docs/adr/0005-htmx-community-first.md)).

### Added

- `TraceTheme()`, hyperplot's own branded palette: a phosphor trace on
  dark glass, with slot 1 as the brand color and no red series. It is
  opt-in; `DefaultTheme()` and `Stylesheet()` are unchanged. The brand
  assets are in [docs/brand/](docs/brand/README.md), and the README now
  opens with the lockup and a hero image.
- The wire spec, [spec/spec.md](spec/spec.md) (spec version 1): the chart
  markup, hover payload, ids, geometry attributes and row keys a server
  writes; the `hx-plot:` attributes, `hp-*` request parameters and
  `htmx:plot:*` events; the extension's swap behaviour; three conformance
  levels (static, live, interactive); and Python helpers for the value
  forms, escaping and parsing.
- Conformance fixtures in `spec/conformance/`: language-neutral chart
  inputs, reference output and assertions for servers (geometry numbers
  are checked against the spec's number pattern), and expectations for
  clients. The Go renderer reproduces every reference file byte for
  byte, and the client tests run every client expectation.
- The `hx-plot` extension 0.2.0 (`client/hx-plot.js`), registered as `plot`
  and started only when htmx accepts it (it honours
  `htmx.config.extensions`). It reads the container attributes
  `hx-plot:autosize` and `hx-plot:brush` in every htmx spelling, takes its
  settings from `htmx.config.plot` and the request's `hx-config`, and sends
  its events through htmx. It also works without htmx.
- Select: a click, Enter, a second tap or an assistive-technology click on a
  point dispatches `htmx:plot:select`, and requests it triggers carry
  `hp-chart`, `hp-x` (the row key) and `hp-series`.
- Brush, in the optional companion `hx-plot-brush.js`: a mouse or pen drag,
  or Shift+Arrow keys then Enter, on a time or linear x axis dispatches
  `htmx:plot:brush`, and requests it triggers carry `hp-chart`, `hp-x0` and
  `hp-x1`. The range keeps its data values across live swaps.
- Sliding windows: when a chart's time window moves between frames, the
  extension slides the content with the Web Animations API instead of
  letting CSS tween the line's `d`, and snaps a window that can't slide
  (a zoom, a resize, a jump). On by default for animated charts;
  `hx-config="plot.slide:false"` turns it off.
- Live tables: the extension keeps a `<details>` holding a chart's table
  open or closed as the reader left it, and keeps a table scrolled to its
  newest row there as rows arrive.
- The optional companion `hx-plot-tween.js`, which animates value changes
  in browsers whose CSS can't transition a path's `d` (Safari).
- npm packaging for `htmx-ext-plot` (not yet published), with a size check
  and a minified build (`npm run size`, `npm run build`). The size check
  runs in `make check` and CI (`make size`), with terser 5.36.0 as an
  exact-version devDependency.
- Renderer output for spec 1: `data-hp="1"`, the geometry attributes
  `data-hp-plot`, `data-hp-x` and `data-hp-y`, a row key `k` in every
  tooltip row, and ids on the table and every table row.
- Package `hx`: `Selected` and `Brushed` read the gesture parameters, with
  `Selection.Time`, `Selection.Float`, `Brush.Times`, `Brush.TimesIn` (which
  also reads the HTML `datetime-local` form in a given zone) and
  `Brush.Floats`, plus the `Param*` constants.
- Package `client`: `BrushJS`, `BrushHandler`, `TweenJS` and `TweenHandler`
  serve the companions.
- Stylesheet rules for spec 1: `touch-action: pan-y pinch-zoom` on charts
  (touch scrubbing depends on it), the brush rectangle, and a crosshair
  cursor on brushable charts.
- Real-browser tests in `client/browser/` (Chrome, through the dev-only
  `playwright-core`): the two reported bugs (`tables.browser.mjs`,
  `slide.browser.mjs`); select, brush, the extension without htmx, SSE and
  the tween (`extension.browser.mjs`); the extension's hooks under the real
  htmx 4.0.2 (`htmx.browser.mjs`: history, swaps, hx-ptag, live tables,
  dialogs); edge cases found in review (`edges.browser.mjs`); and the
  example dashboard's gestures and accessibility (`dashboard.browser.mjs`,
  `dashboard-a11y.browser.mjs`). `make browser` runs them, and CI runs
  them in a "Browser tests (Chrome)" job.
- Example dashboard: brush-to-zoom on the latency chart (with a
  `datetime-local` from/to form, `HX-Push-Url` and "Back to live") and
  drill-down on the requests chart (with window links as the plain-HTML
  equivalent), each with a polite live region; one bucket of overscan in
  the sliding charts.
- Spec checks on every chart the Go tests render, including the fuzz test.
- Documentation: a [server guide](docs/implementing-a-server.md) that builds
  a Level 3 server in standard-library Python, with a conformance
  checklist (`go test ./docs` runs its Python and the spec's helpers when
  Python 3.8+ is installed); the README and the extension's README repositioned around the
  extension; the htmx guide's drill-down, zoom and sliding-window patterns.
- `plot.Chart`: server-side rendering of charts to deterministic,
  well-formed, accessible SVG, with `Render`, `WriteTo`, `HTML` (for
  `html/template`), `Component` (structurally compatible with
  `templ.Component`) and `Table` (an accessible `<table>` equivalent).
- Marks: `Line`, `Area`, `Bar`, `Dot` and `RuleY`, with linear, monotone and
  step curves, grouped and stacked bars and areas, gaps for missing values,
  end dots, direct labels and an automatic legend.
- X values as `Floats`, `Times` or `Categories`, selecting a linear, time or
  band scale, and the generic `Map` helper for row-oriented data.
- Fixed-order, colorblind-aware 8-color categorical palette with a selected
  dark mode; `Slot` pins a series to a color; `ErrTooManySeries` for more than
  8 series.
- `Theme`, `DefaultTheme` and `Stylesheet` for CSS theming via custom
  properties, with `prefers-color-scheme`, `data-theme`, reduced-motion and
  forced-colors support, and `Standalone` charts with embedded styles.
- `Sparkline` for compact, axis-free charts in stat tiles.
- Package `scale`: `Linear`, `Time` (DST-safe; US calendar with Sunday weeks and 12-hour labels) and `Band`
  scales, "nice" tick generation, and number formatting (`FormatNumber`,
  `FormatCompact`, `TickFormat`) with a typographic minus sign.
- Package `hx`: htmx 4 server helpers: `IsRequest`, `IsPartial`, content tags
  (`Tag`, `CheckPTag` with `304 Not Modified`), a concurrency-safe SSE
  `Stream` with replay support, multi-target `Partial`, and responsive `Size`.
- The client extension's base features: tooltips, crosshair, band
  highlight and a ring on the active scatter point, keyboard reading
  announced through a persistent status region, morph-safe hover and focus
  state, and responsive re-rendering; no dependencies and no build step.
  Package `client` embeds it and serves it with caching headers.
- `scale.Time.FormatterFor`: full time labels at the tick precision, made
  finer where the data needs it. Tooltips and tables use it, so 30-second
  buckets under minute ticks no longer print as duplicate rows.
- `scale.Time.TickFormatFor`: tick labels that know their interval, so the
  first of a month reads "Mar 1" among daily ticks instead of a bare "Mar".
- Visual polish found by screenshot review: "No data" in empty charts; dot
  labels that try four positions, stay inside the plot and never cover
  another point; band labels truncated to their band when that keeps every
  label (and never truncated and thinned at once); tooltip and table values
  from 100,000 up compact at four significant digits ("1.104M", "575.4K");
  a surface-colored halo behind chart labels.
- Example live dashboard (`examples/dashboard`) demonstrating polling with
  content tags, server-sent events, filters, multi-target updates and
  autosizing under a strict Content-Security-Policy, and a minimal
  `examples/basic` matching the README quick start.
- Project infrastructure: CI on Linux, Windows and macOS, linting, fuzzing,
  golden-file tests, contribution guidelines and architecture decision
  records. A docs test compiles every Go sample in the README, the htmx
  guide and the `hx` package doc against the current API, with the
  helpers a sample leaves to the reader declared at their documented
  types, so calls on their results are checked too. Other docs tests
  check that every `htmx-config` shown sets `noSwap` for 4xx and 5xx,
  that SSE samples skip frames that fail to render, and that samples
  serving a page or a fragment from one URL send `Vary`, that
  `examples/basic` stays identical to the README quick start, and that
  every relative link and anchor in the Markdown files resolves. `make check`
  runs the same lint, hygiene, golden-file and client checks as CI.
- More examples, indexed in [examples/README.md](examples/README.md):
  Level 3 servers in standard-library Python (`examples/python`) and in
  Node with `node:` built-ins only (`examples/node`), with the same pages
  and URLs; two more Go demos, `examples/sensors` (SSE sparkline tiles,
  select, brush, threshold rules, a live alerts table) and
  `examples/builds` (polling with content tags, a scatter with brush,
  stacked bars with select, a filter form); a chart gallery,
  `examples/gallery`, with every mark and variant beside the Go code that
  drew it, in light and dark, which `-out DIR` writes as static files; and
  ten one-pattern Go recipes under `examples/recipes`
  ([index](examples/recipes/README.md)): polling-ptag, sse-stream,
  filters-form, select-drilldown and brush-zoom, one per htmx guide
  pattern and linked from it, and static-page, sizing, theming,
  sparkline-table and standalone-svg, with preview SVGs their tests keep
  current and `make golden` rewrites.
- A real-browser test of every example,
  `client/browser/examples.browser.mjs` (in `npm run test:browser`,
  `make browser` and the CI browser job, which now sets up Python): it
  starts each Go, Python and Node example on a free port and opens it in
  one Chrome, and fails on a console error or CSP violation, a failed
  request, a chart that does not draw, a live chart that does not update
  or a gesture with no answer. The harness gains `buildGo` and
  `startServer` for any example server.
- The example dashboard's stream sends `retry: 2000`, as the htmx guide
  recommends. The Go spec checks (`checkSpec`) reject a chart reference to
  anything outside the chart (`href`, `src`, `url(…)`), like hpcheck, and
  hpcheck checks every `svg.hp` in an HTML file as a chart.
- `spec/hpcheck`, a conformance checker for servers in any language: one
  standard-library Python file that runs the universal spec checks and
  each fixture's `checks.json` on a renderer's output, and checks a running
  server's content tags, `hp-w`, gesture parameters and SSE frames over
  HTTP. Every failure names its spec section.
- The Python and Node example tests and the checker's tests run in
  `make test`, `make check` and CI (`make py`, `make nodeex`; a Python
  job on 3.10 and current 3.x, and the Node examples on the client job's
  Node 22 and 24). `make conformance` and a CI conformance job run the
  checker on the Python and Node fixture renderers' output, on the
  gallery's static export, and on the dashboard, Python and Node servers. Docs tests fail when a directory of
  examples or tools gains Python or Node tests, a fixture renderer or a
  checker config that the Makefile's `test` and `check` targets or CI
  never run (matching the commands, not comments or names), and when any
  file mentions an example or tool path that does not exist. Further docs
  tests fail when an example page's htmx tags differ from the dashboard's
  pinned, SRI-hashed ones, when an example is missing from the examples
  indexes or the browser test, and when `make golden` would not rewrite a
  `preview/` directory. `.gitignore` covers `__pycache__/` and the `out/`
  directory the fixture renderers and the gallery export write to.
- A roadmap in `docs/DESIGN.md` listing known gaps: horizontal and
  time-axis bars, a log scale, small multiples, annotations, a locale
  option, browser tests in Firefox and WebKit (the tween has never run in
  a real Safari), and publishing to pkg.go.dev and npm.
- The htmx guide covers error pages that the handler never writes (proxy,
  timeout and middleware errors, which htmx 4 swaps and `hx-ptag` then pins
  in place), `Vary` for URLs that serve a page or a fragment, and autosized
  charts in a filtered area. Package `scale` has runnable examples.
- Repeatable clocks for the example servers. Every Go server that draws
  times (the dashboard, sensors, builds and nine recipes) takes the same
  `-addr`, `-speed`, `-now TIME` and `-utc` flags, and the Python and Node
  servers take `--now` beside `--speed` (they already draw UTC). `-now`
  starts the simulated clock at an RFC 3339 instant and anchors it rather
  than freezing it: the clock keeps running at `-speed`, so polls and
  streams still move. `-utc` draws times in UTC instead of the local zone,
  which Go on Windows reads from the system whatever `TZ` says, so a
  recording looks the same on any machine.
- `-out DIR` for the static-page, theming and sparkline-table recipes:
  each writes its pages and the assets they load as static files, with
  relative URLs and a `<meta>` CSP, the way the gallery's `-out` does
  (theming writes one page per scheme and palette). With `-now` and `-utc`
  an export is the same bytes on every run.

### Changed

These change behaviour of the initial commit on `main`; nothing had been
published.

- **Breaking:** the Go library moved from the repository root to `plot/`. Import
  `github.com/ironystock/hyperplot/plot` and write `plot.Chart`,
  `plot.Stylesheet()` and so on. The wire spec, its fixtures and the
  checker now live together in `spec/` (`spec/spec.md`, `spec/conformance/`,
  `spec/hpcheck/`), and the community files are in `.github/`
  ([ADR 0006](docs/adr/0006-monorepo-layout.md)).
- **Breaking:** the client script is `hx-plot.js` and registers as `plot`
  (was `hyperplot.js`, registered as `hyperplot`). `data-hp-autosize` is
  now `hx-plot:autosize`, and the `hp:resize` event is now
  `htmx:plot:resize`. There are no aliases.
- **Breaking:** `hp-w` and `hp-h` are sent only on requests whose target
  is, or is inside, an `hx-plot:autosize` element (the triggering element
  no longer counts).
- Pages no longer need `"open"` in `morphIgnore`; the extension keeps
  tables' `<details>` open itself.
- Charts write `data-hp="1"` instead of `data-hp=""`, and a CR in element
  text as `&#13;`, so a chart never contains a raw CR byte.
- The root `<svg>` names its title with `aria-labelledby="{id}-title"` and
  its description with a new `aria-describedby="{id}-desc"` (was
  `aria-labelledby="{id}-title {id}-desc"`), so screen readers read the
  description once, as a description. Every chart's markup changes.
- The crosshair and the band highlight (and the new brush rectangle) have a
  1.5px non-scaling edge in the muted text color at full opacity (the
  crosshair was at opacity .6), so they reach 3:1 against the surface
  (WCAG 1.4.11).
- `scale.Linear.Nice` always contains the original domain; float rounding
  could leave the largest point just outside it.
- **Breaking:** `Sparkline` writes `<svg class="hp-spark">` (was
  `class="hp hp-spark"`): every `svg.hp` is a chart under the spec, and a
  sparkline meets none of a chart's contract. The stylesheet themes
  `.hp-spark` itself; page CSS that styled sparklines as `.hp` must use
  `.hp-spark`.
- The default chart id is `"hp-"` and 16 hex digits of a SHA-256 (was 8 of
  a 32-bit FNV-1a, which a chosen series name could make equal to another
  chart's id). Set `Chart.ID` whenever titles or series names come from
  users.
- The `htmx-ext-plot` package's optional peer dependency on `htmx.org` is
  `>=4.0.2 <5` (was `>=4.0.0`): 4.0.2 is the only release the tests run
  against, and htmx 5 may change the extension API.
- The core `hx-plot.js` size budget is 20,480 bytes minified and 8,704
  gzipped (was 13,312 and 5,632); it measures 18,318 and 7,797, so
  `npm run size` passes. `make size`, `make check` and CI now run it.

### Fixed

- Live data tables looked stale: they opened at their oldest rows, and
  scroll anchoring kept a scrolled table on the same rows while new ones
  arrived. The extension now follows a table that is scrolled to its end.
- Sliding-window line charts wobbled on every update, each point tweening
  towards its neighbour's value, and tick labels jumped. They now slide.
- A line on a category axis listed categories without a value in its
  table, and a scatter plot's table listed points with a missing y; tables
  now have exactly one row per tooltip row.
- Truncated labels no longer keep a space before the ellipsis ("6:06…",
  not "6:06 …").
- Example dashboard: the streamed throughput chart was never fitted to its
  card and showed scaled down (at half size on a phone); Close and "Back
  to live" no longer drop keyboard focus to the top of the page.
- Example dashboard: the requests chart's window labels repeated "1 AM" on
  a daylight-saving fall-back day at range 6h, so the page answered 500,
  and in half-hour-offset zones they dropped the minutes. Labels now keep
  the minutes and add the zone to wall-clock times that repeat. Back after
  a keyboard zoom no longer drops focus to `<body>`.
- Example dashboard: its legend swatches were `<svg class="hp">`, which
  the spec reserves for charts, so a checker read twelve broken charts;
  they are `hp-spark` now.
- `hx.Brush.TimesIn` read a `datetime-local` wall time in an hour the zone
  skips an hour early (02:10 in New York's gap was 01:10 EST), so a range
  across the gap came back reversed; in zones east of UTC, a repeated wall
  time read as its second instant. It now reads them as browsers and
  Python's `fold=0` do. It also rejects year 0000, like the spec's Python
  helper, which in turn now rejects offset minutes past 59.
- Default tooltip headings and table row headers no longer repeat in the
  hour after the clocks go back: those times gain the zone ("1:30 AM EDT",
  "1:30 AM EST").
- A series name with bytes that are not UTF-8 is keyed by its U+FFFD text,
  like a category, so its id follows the spec and `hp-series` matches it.
- A fixed `Axis.Domain` beyond ±1e300 is rejected as "must be finite and
  within ±1e300" (it said "must be finite" of finite values).
- The htmx guide and the client README said to load htmx "and the
  extensions" without `defer`, though every example defers `hx-plot.js`.
  They now say that htmx and htmx's own extensions (`hx-sse`, `hx-ptag`)
  load without `defer`, and that `hx-plot.js` and its companions may load
  with or without it, the companions after the core and the same way.
- The docs recommended `hx-on::plot:select` without saying that htmx 4.0.2
  compiles `hx-on` code with `new Function`, which the guide's strict
  `script-src 'self'` policy blocks. They now point pages under that policy
  to `hx-trigger="htmx:plot:select"` or `addEventListener` in a script
  file, and the CSP section names `hx-on`.
- `npm run size` counted source and minified sizes in UTF-16 code units,
  which undercounts the scripts' non-ASCII characters; it now counts UTF-8
  bytes, as served (the core reads 18,318 bytes minified, not 18,316).
- The client README's jsDelivr URLs for `htmx-ext-plot` are marked as not
  working until the package is published.

[Unreleased]: https://github.com/ironystock/hyperplot/compare/v0.21.0...HEAD
[0.21.0]: https://github.com/ironystock/hyperplot/compare/v0.20.0...v0.21.0
[0.20.0]: https://github.com/ironystock/hyperplot/compare/v0.19.0...v0.20.0
[0.19.0]: https://github.com/ironystock/hyperplot/compare/v0.18.0...v0.19.0
[0.18.0]: https://github.com/ironystock/hyperplot/compare/v0.17.1...v0.18.0
[0.17.1]: https://github.com/ironystock/hyperplot/compare/v0.17.0...v0.17.1
[0.17.0]: https://github.com/ironystock/hyperplot/compare/v0.16.0...v0.17.0
[0.16.0]: https://github.com/ironystock/hyperplot/compare/v0.15.0...v0.16.0
[0.15.0]: https://github.com/ironystock/hyperplot/compare/v0.14.0...v0.15.0
[0.14.0]: https://github.com/ironystock/hyperplot/compare/v0.13.0...v0.14.0
[0.13.0]: https://github.com/ironystock/hyperplot/compare/v0.12.2...v0.13.0
[0.12.2]: https://github.com/ironystock/hyperplot/compare/v0.12.1...v0.12.2
[0.12.1]: https://github.com/ironystock/hyperplot/compare/v0.12.0...v0.12.1
[0.12.0]: https://github.com/ironystock/hyperplot/compare/v0.11.0...v0.12.0
[0.11.0]: https://github.com/ironystock/hyperplot/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/ironystock/hyperplot/compare/v0.9.1...v0.10.0
[0.9.1]: https://github.com/ironystock/hyperplot/compare/v0.9.0...v0.9.1
[0.9.0]: https://github.com/ironystock/hyperplot/compare/v0.8.1...v0.9.0
[0.8.1]: https://github.com/ironystock/hyperplot/compare/v0.8.0...v0.8.1
[0.8.0]: https://github.com/ironystock/hyperplot/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/ironystock/hyperplot/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/ironystock/hyperplot/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/ironystock/hyperplot/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/ironystock/hyperplot/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/ironystock/hyperplot/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/ironystock/hyperplot/releases/tag/v0.2.0
