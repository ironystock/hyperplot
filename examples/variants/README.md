# Variants: a live gallery

Every chart type hyperplot draws, one page per type, and every mode the
extension gives it. Each card is a chart, the Go function that drew it,
and a "Supports" line naming the modes it demonstrates: static, live (a
sliding window over SSE, or polling with content tags), interactive
(select to a detail panel, brush to zoom), sized (`hx-plot:autosize`,
`"both"`) or themed (light, dark and Trace). Everything runs under a
strict Content Security Policy: no inline script or style, no `hx-on`.

Where the [gallery](../gallery/) draws every chart once, this example
keeps them live.

## Run

```sh
go run ./examples/variants                    # http://localhost:8080
go run ./examples/variants -addr :9000
go run ./examples/variants -speed 10          # the live cards move 10 times faster
go run ./examples/variants -now 2026-03-03T14:00:00Z -utc   # clock starts there, keeps running; UTC times
go run ./examples/variants -out out/variants -now 2026-03-03T14:00:00Z -utc   # write static files and exit
```

`-addr`, `-speed`, `-now` and `-utc` are the flags of every Go example
server, with the same help text. Live data is a pure function of the
instant and the series name, so a recording made with `-now` and `-utc`
shows the same charts on every run. The stream still sends one frame per
real second, so past `-speed 15` a frame moves the one-minute window by
more than a quarter of its width and the client snaps it instead of
sliding ([§6.8.3](../../spec/spec.md#683-sliding-windows), rule 9); from
`-speed 5` on, every 2-second poll of the 10-second buckets finds new
data, so there are no `304`s.

`-out DIR` writes every page as static HTML, once per scheme and palette,
with the assets under `static/`:

```text
out/variants/
  index.html  index-light.html  index-dark.html  index-trace.html  …
  line.html   line-light.html   line-dark.html   line-trace.html   line-trace-light.html  line-trace-dark.html
  area.html … bar.html … horizontal.html … histogram.html … waterfall.html … box.html … candle.html … pie.html … funnel.html … treemap.html … bullet.html … gauge.html … heatmap.html … radar.html … units.html … dumbbell.html … slope.html … diverging.html … scatter.html … annotations.html … compact.html …
  static/hx-plot.js  static/hx-plot.css  static/trace.css  static/app.css
```

The export loads no htmx: `hx-plot.js` alone adds tooltips and keyboard
reading ([spec §6.10](../../spec/spec.md#610-without-htmx)). A live card
is one frame at the clock's time, with a note that it is live when
served; the clock is read once, so with `-now` and `-utc` every run
writes the same bytes. URLs are relative and the policy is a `<meta>` tag.

## Pages

| Route | Contents |
|---|---|
| `/` | the chart-type × mode matrix: a check mark links to the first card that shows the mode, a dash gives the first sentence of the reason a type has none and links to the page's "Not on this page" list, which gives all of it (bars, waterfalls and box plots: no slide or brush on a band axis; pies, funnels, treemaps, bullets, gauges, radars, units and horizontal bars: no x scale to slide or brush; heatmaps, dumbbells, slopes and diverging bars: their columns are categories; compact: no slide, select or brush) |
| `/line` | the model page: direct labels, legend only, gaps, curves, a log y axis (`Axis.Log`), categorical x, linear x, fixed domains, custom formats; a sliding window over SSE; polling with content tags; select to a detail panel; brush to zoom; autosize width and both; themes |
| `/area` | one area, overlapping areas, stacked (`Chart.Stack`), a band across zero (`Area.Base`, with a `Line` along its base so the low has a row), steps; stacked areas sliding over SSE; a polled area with content tags; select by stacked layer (a click inside a layer sends it as `hp-series`); brush to zoom; autosize width and both; themes |
| `/bar` | single, grouped, negative, stacked with negatives, long category names; a card on the band axis (no brush, no slide); polling with content tags (stacked bars whose heights morph in place); select to a detail panel (the clicked service and class, by hour); autosize width and both; themes |
| `/horizontal` | `Chart.Horizontal`: long names ranked by value, two series side by side with negatives, a `RuleY` target and a `SpanY` range (both upright here), stacked to both sides of zero, names on two lines (`X.WrapLabels`), a dot plot on a log axis, box plots; polled bars whose ends move in place; select a row, or one bar of it, to its week; autosize width (the height follows from the rows) and both; themes. No slide or brush: such a chart is read by its rows and declares no x scale |
| `/histogram` | a distribution from raw values (`BinEdges`, `BinCounts`) with a `RuleX` at its 95th percentile, two series side by side, stacked counts per hour, intervals and values below zero, days with a seven-day average (a `Line` whose points sit at the intervals' centers), a bucket of 0 beside one without data; a bucket a second sliding over SSE; polled 10-second buckets, stacked; select an interval to its requests by endpoint (the server finds the interval that holds `hp-x`); brush to zoom, the range widened to whole intervals and counted again in finer ones; autosize width (more intervals when wide) and both; themes. Every mode: bins on a number or time axis slide and brush like a line |
| `/waterfall` | cash flow (an opening balance, hollow rises, filled falls, a closing subtotal), a skipped step whose total carries over, subtotals, a running total below zero, the legend's three keys with a `RuleY` target, all changes missing ("No data"); a polled ledger whose steps move in place; select a step to its quarters, which add up to it; autosize width and both; themes. No slide or brush: a waterfall sits on a band axis |
| `/box` | latency by region from raw samples (R-7 quartiles, Tukey's whiskers, outliers), two series side by side, precomputed summaries (`BoxStats`, one missing and one out of order), Tukey against `MinMax` on the same samples, few samples (one, two, all equal, none), a `RuleY` objective; polled boxes that morph in place; select a box to a histogram of its samples; autosize width and both; themes. No slide or brush: a box plot sits on a band axis |
| `/candle` | daily candles (hollow rises, filled falls) with a moving average, trading days as `Categories` (a band axis) with a stop `RuleY`, half a year drawn as OHLC bars, a missing and an out-of-order candle beside an average; one candle a second sliding over SSE; polled 10-second candles; select a day to its hours, which the candle summarizes; brush half a year to zoom from OHLC bars back to candles; autosize width (OHLC bars when narrow) and both; themes. Every mode: a candle on a time axis slides and brushes like a line |
| `/pie` | shares of a whole, a donut without labels (three slices), eleven parts folded into six (`Fold`, `Other`), crowded labels in columns with leader lines, a slice of 0 and one with no data, nothing to draw ("No data"); a polled donut whose slices keep their places and colors; select a slice to its months, which add up to it; autosize width and both; themes. No slide or brush: a pie has no x axis |
| `/funnel` | a signup in five stages with values and conversions, a stage without data and one larger than the stage before, all zero ("No data"); a polled checkout whose bars change width in place; select a stage to its devices, which add up to it; autosize width (the height follows from the stages) and both; themes. No slide or brush: a funnel has no x scale |
| `/treemap` | a budget in three groups, one flat treemap, very uneven sizes with leaves too small to draw, a leaf of 0 and one with no data, nothing to draw ("No data"); a polled treemap whose tiles glide; select a tile to its months, found by service and region (`hp-x` and `hp-y`); autosize width and both; themes with all eight groups. No slide or brush: a treemap has no x axis |
| `/bullet` | revenue against targets over three ranges, on its side (`Chart.Horizontal`) and upright, a value past the last range; missing values and targets, and a negative value; targets without ranges; all missing ("No data"); polled bars and targets that glide in place; select a row to its months, which add up to it; autosize width (the height follows from the rows) and both; themes with five ranges. No slide or brush: a bullet chart has categories, not a time axis |
| `/gauge` | a load with ranges and a target, a value on a plain scale that starts below zero, a value past the end of its scale, no value yet; a polled gauge, whose arc jumps in place; select it to the hours behind the number; autosize width and both; themes. No slide or brush: a gauge has no x axis |
| `/heatmap` | a week by day and hour, values printed in the cells, losses and gains with a cell that has no value and one that is not in the data, long names of rows and columns, a single row, no cells yet ("No data"); a polled heatmap whose cells change color in place; select a cell to its weeks, found by weekday and team (`hp-x` and `hp-y`); autosize width and both; themes with all seven steps. No slide or brush: its columns are categories |
| `/radar` | two laptops over six scores, one filled outline (`Radar.Fill`), a spoke without a value beside a 0 and one past the rim, five outlines over twelve spokes, long names on two lines, three spokes with no spokes drawn (`X.NoGrid`), nothing to draw ("No data"); a polled radar whose outlines change shape in place; select a spoke to its weeks, for the service whose outline or dot was clicked or for both; autosize width and both; themes. No slide or brush: a radar has no x axis |
| `/units` | seats taken and free, one icon each, visitors at one icon for ten (`Units.Per`), a day of 0 and one with no data, counts that need a larger step, long names, nothing to draw ("No data"); polled machines, busy and idle; select a row to its days, for the outcome whose icon was clicked or for both; autosize width (the icons break into more lines, then shrink) and both; themes. No slide or brush: a unit chart has no x scale |
| `/dumbbell` | two years joined by a line, one category that did not change, rows for long names (`Chart.Horizontal`), three measurements, categories with one value or none, a log axis, all missing ("No data"); polled dots and lines that glide in place; select a row to its months, which start and end at its dots; autosize width (the height follows from the rows) and both; themes with pinned slots and shapes (`Symbol`). No slide or brush: a dumbbell chart has categories, not a time axis |
| `/slope` | five lines over two years with their names at both ends (`Line.EndLabels`), three of which would collide, four columns, a line with one value, all missing ("No data"); a polled slope chart whose lines glide in place; select a column to its split; autosize width (long names are cut before their values) and both; themes. No slide or brush: a slope chart has categories, not a time axis |
| `/diverging` | five answers around a neutral one, four upright, shares that do not add up to 100 with missing values, answers on one side only, all missing ("No data"); polled segments that glide in place; select a row to its answers as counts; autosize width (the height follows from the rows) and both; themes with pinned slots. No slide or brush: a diverging bar chart has categories, not a time axis |
| `/scatter` | two series over a linear x, labeled points, dots with a fitted line (mode x), both axes on a log scale, bubbles (`Dot.Size`: an automatic domain keeps its round ends while the bubbles fit, else widens just past them), two dot sizes (`Dot.Radius`, with a `Class` ring rule); slow requests sliding over SSE, and bubbles sliding over SSE with a fixed `Bubble.Max`, so each keeps its size; polled queries that move every 10 s; select a service to its panel (mode xy); brush to zoom a linear x; autosize width and both; themes |
| `/annotations` | `RuleY` thresholds over a line (a fitted y stretches to a rule), a target over bars, a mean computed from the data over an area, fixed domains (a rule outside one is not drawn), `Axis.Format` shared with a rule's label; `RuleX` deploys (labels flipped or left to the description), `SpanX` maintenance windows (overlapping, a 1 px minimum, a reversed range not drawn), whole bands on a category axis, a `SpanY` target zone under stacked bars beside a `RuleY`, a basketball half court drawn with `Shape` under shots, kept round by `EqualScale`, and over a season's shots binned into 5 ft `Cells` (`BinXY`, `NiceThresholds`, `Shape.Over`); a threshold under a sliding window (the rule stays still, §6.8.3), and deploys and maintenance windows that slide with it (`hp-xa`); polled bars under a fixed capacity rule; select and brush with the rules kept, and a brush that cuts incidents at the zoom's edge; autosize width and both; themes, and a hockey game whose period rules and power plays carry `Class` and take team colors from `app.css` |
| `/compact` | sparklines with Label and Unit, gaps and no data; an empty chart; untrusted text in a chart and its table; a live table the client keeps open and at its end as rows arrive; live sparklines with content tags; sparklines sized to their box (width, and both); themes. No slide, select or brush: sparklines are not charts, and the page's charts are there for their tables |

`?theme=light` or `?theme=dark` writes `data-theme` on `<html>`, and
`?palette=trace` serves `plot.TraceTheme().CSS()` instead of
`plot.Stylesheet()`. Themes are page-wide: a chart carries classes, never
colors, so the stylesheet and `data-theme` color every card at once.
The annotations page's game card adds author classes (`Class`):
`app.css` colors its lines with the series recipe and its power-play
spans and period rules with three-class selectors inside
`@media (forced-colors: none)`, which win over the stylesheet in any
order and leave forced colors to it
([DESIGN.md, CSS](../../docs/DESIGN.md#css-themecss)).

## What to look at

1. **Slide.** The SSE card's box (`hx-plot:autosize`) fetches its stream
   element at its real width on `load`; `hx-sse:connect` then morphs a
   frame a second into it, each a minute ending at that second, and
   `hx-plot.js` slides the lines
   ([§6.8.3](../../spec/spec.md#683-sliding-windows)).
2. **Poll.** The page seeds `hx-ptag` with the chart's tag, so even the
   first poll is a bodiless `304`; the data moves every 10 s, so most
   polls are ([§4.5](../../spec/spec.md#45-transports)). Watch devtools'
   Network panel.
3. **Select.** Click a point (or Enter on a focused one): `hx.Selected`
   reads `hp-x` and `hp-series` and the detail panel shows that hour by
   endpoint ([§5.2](../../spec/spec.md#52-select)).
4. **Brush.** Drag across the two-week chart, or mark a range with Shift
   and the arrow keys and press Enter: `hx.Brushed` reads `hp-x0` and
   `hp-x1`, the server fixes the x domain to the range, and the status
   line rides along as an `<hx-partial>`
   ([§5.3](../../spec/spec.md#53-brush)). Reset zoom brings back the whole
   range.
5. **Autosize.** Resize the window: the width card is drawn again at its
   box's width (`hp-w`), the "both" card at its box's width and height
   (`hp-h`), which CSS fixes ([§4.6](../../spec/spec.md#46-size-parameters)).
6. **Themes.** The themes card links to this page in light, dark and
   Trace; the header switches every page.

## How a page registers its cards

Each page is one file (`line.go`, `area.go`, …) that declares one `Page`
value; `pages` in `variants.go` lists them, and `source.go` embeds the
files. A card names the func that draws it and the modes it shows:

```go
{
	Title: "Brush to zoom", Modes: []Mode{Static, Brush}, Chart: lineBrush,
	Note: "Drag across the chart, or mark a range with Shift and the arrow keys.",
},
```

A card has exactly one data mode (`Static`, `Slide` or `Poll`) and any of
`Select` (with a `Detail` func), `Brush`, `Autosize`, `AutosizeBoth` and
`Themed`. The framework wires each mode (htmx attributes, endpoints,
detail panel, status line) and refuses at startup what it cannot keep:
a brush or slide on a band axis, a slide without `Animate`, a gesture on
sparklines, a brush that is also polled or autosized, two cards or panels
with one id. A chart func takes a `Frame` (the instant, the zone, the
box's size and the brushed range) and must be a pure function of it. A
mode a page has no card for is a `Gap` with its reason, whose first
sentence stands alone in the matrix ("No brush: bars sit on a band
axis.", at most 80 bytes); `build` refuses a page that leaves a mode
with neither. A card's
id is its func's name in kebab case (`lineSelect` is `line-select`), and
the page derives its box, status and panel ids from it (`#line-select-body`,
`#line-select-detail`), so name a detail func `xSelectPanel`, not
`xSelectDetail`. Every page shares `package main`, so
every top-level name in a page file and its test file starts with the
page's name (`lineRegions`, `TestLineBrush`); shared helpers live in
`data.go` and `main_test.go`.

## Key code

| What | Where |
|---|---|
| `Mode`, `Card`, `Page`, `Frame`, `Gap`, the `pages` list, `build` | `variants.go` |
| `//go:embed` of the page files, `go/parser`, the source found by func name | `source.go` |
| The card's wiring for its modes, the matrix, the export notes | `views.go`: `card`, `index`, `liveNote` |
| One route per page; the chart, live, stream and detail endpoints | `server.go` |
| `hx.Tag` and `hx.CheckPTag` (poll), `hx.Stream` (slide), `hx.Selected`, `hx.Brushed`, `hx.Size` | `server.go`: `chart`, `stream`, `detail`, `zoom`, `frame` |
| Static and live data, the zoom helpers | `data.go` |
| `-out`: every page in every theme, one clock read | `main.go`: `export` |

## Tests

```sh
go test ./examples/variants
cd out/variants && python3 ../../spec/hpcheck/hpcheck.py file line.html area.html bar.html horizontal.html histogram.html waterfall.html box.html candle.html pie.html funnel.html treemap.html bullet.html gauge.html heatmap.html radar.html units.html dumbbell.html slope.html diverging.html scatter.html annotations.html compact.html   # after -out out/variants
```

`main_test.go` is driven by `pages`: every card draws at many frames
(well-formed SVG, its id), its code is the source of the func it calls,
every chart func in a page file is a card, the claims match the charts
(brush and slide on a time or linear x, slide animated), every page
renders in every theme with its cards, every fragment endpoint answers,
the matrix's links resolve, and `TestClock`, `TestUTCFlag` and
`TestExport` (twice with the same `-now`, the same bytes; a second later,
other bytes). Each page's own test file (`line_test.go`, `area_test.go`,
`bar_test.go`, `horizontal_test.go` (the horizontal and the funnel page),
`histogram_test.go`, `waterfall_test.go`, `box_test.go`, `candle_test.go`, `pie_test.go`, `treemap_test.go`,
`bullet_test.go` (the bullet and the gauge page), `heatmap_test.go`,
`radar_test.go` (the radar and the units page),
`comparison_test.go` (the dumbbell, the slope and the diverging page),
`scatter_test.go`, `annotations_test.go`, `compact_test.go`) drives its stream, polls (`304` on an unchanged tag),
select, brush and autosize endpoints, and checks what its static cards
claim. `make conformance` runs hpcheck on the export and on the server
(`spec/hpcheck/targets/variants.json`), and `make browser` opens every
page in Chrome, follows every matrix link, and drives the live cards, a
select and a brush.
