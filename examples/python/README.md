# hx-plot from Python

A live dashboard served by Python's standard library alone, implementing the
[hx-plot wire spec](../../spec/spec.md) at Level 3 with no Go, as proof that
the htmx extension works with a server in any language.

## Run

From the repository root (Python 3.10 or later, no packages to install; on
Windows, type `python` or `py` for `python3`):

```sh
python3 examples/python/server.py                        # http://127.0.0.1:8080
python3 examples/python/server.py --addr 127.0.0.1:9000
python3 examples/python/server.py --speed 5              # simulated time runs 5x faster
python3 examples/python/server.py --now 2026-03-03T14:00:00Z  # the clock starts there
```

`--now` takes an RFC 3339 time with an offset, written with an uppercase
`T` and `Z` as the Go servers require, and starts the simulated clock
there; it anchors the clock rather than freezing it, so the charts
keep moving at `--speed`. Every time is drawn in UTC, so with `--now` a
recording looks the same on any machine. Open the URL it prints. The page loads htmx 4.0.2 and its `hx-sse` and
`hx-ptag` extensions from jsDelivr (pinned, with Subresource Integrity), so
the browser needs network access. The server reads `hx-plot.js`,
`hx-plot-brush.js` and `hx-plot.css` from this repository's
[`client/`](../../client/README.md) directory; a real app self-hosts
copies of them or, once `htmx-ext-plot` is published (it is not yet), gets
them from npm or a CDN. Ctrl-C stops it.

## What to look at

1. **Polling with 304s.** Open the network panel. The latency chart polls
   `/charts/latency` every 2 seconds, but its data moves in 10-second
   buckets, so most polls are answered `304 Not Modified` with no body. Each
   200 carries an `HX-PTag` header, and the next poll sends it back. The
   server's log in the terminal shows the same.
2. **Sliding windows.** Every 10 seconds the latency window moves one bucket
   and the lines slide left instead of wobbling in place. Throughput slides
   every second. Run with `--speed 5` to see more of it.
3. **Server-sent events.** In the network panel, open the
   `/stream/throughput?hp-w=…` request and its EventStream tab: one unnamed
   message per second, whose `data:` lines are the chart and its table.
4. **`hp-w`.** Make the window narrower. Each chart's container fires
   `htmx:plot:resize`, and the next request carries `hp-w`, the container's
   width in CSS px; the server draws the chart that wide. The stream
   reconnects with the new width in its URL.
5. **Brush to zoom.** Drag across the latency chart (or focus it, press
   Shift+Arrow a few times, then Enter). The request carries `hp-chart`,
   `hp-x0` and `hp-x1`; the response sets `HX-Push-Url`, so the address bar
   shows the range and Back undoes the zoom. Polls stay zoomed. A drag of
   a few pixels is a brush of a second or two, which can fall between two
   data points, so the server widens a zoom to at least a minute
   (`MIN_ZOOM`). The From/To
   form sends the same request without a pointer.
6. **Select to drill down.** Click a bar of "Requests by region". The
   request carries `hp-x`, the window's category, and `hp-series`, the
   bar's region; the detail for that window and region opens below. Tab to
   the chart, use the arrow keys, then press Enter: the keyboard selects a
   category, not a bar, so the request carries `hp-x` without `hp-series`
   and the detail shows every region for that window. The "Details" links under the chart are the plain-HTML
   equivalent (spec §5.5): they send the same request without
   `hp-series`, so they show every region for that window, and they work
   without JavaScript.
7. **Reading the data.** Hover any chart, or focus it and use the arrow
   keys: the tooltip and the screen-reader announcements come from the
   `metadata.hp-tips` JSON in each chart. Open "View as table": it updates
   with the chart and stays open.
8. **Theme.** The Light, Dark and System links are plain links; the server
   writes the choice into `<html data-theme>`.
9. **No inline anything.** Every response carries a strict
   `Content-Security-Policy`, and the console stays clean.

## Key code

| What | Where |
|---|---|
| `hx-get` + `hx-trigger="load delay:1ms, every 2s, htmx:plot:resize"` + `hx-ptag` on the latency poller | [`server.py`](server.py): `App.latency_poller` |
| `HX-PTag` compared after trimming `W/` and quotes, bodiless 304 | [`server.py`](server.py): `Handler.tagged`, `bare` |
| `hx-plot:brush`, `hx-trigger="htmx:plot:brush"`, `hx-swap="outerMorph"`, `hx-sync` pair | [`page.html`](page.html), `.zoom`; [`server.py`](server.py): `Handler.latency` |
| `hp-x0`/`hp-x1` read and ordered, any RFC 3339 offset or `datetime-local` | [`server.py`](server.py): `brushed`, `brush_times`, `App.zoom_range` |
| `HX-Push-Url` and the live region as `<hx-partial>` | [`server.py`](server.py): `Handler.latency`, `partial` |
| `hx-trigger="htmx:plot:select"`, `hp-x`, `hp-y`, `hp-series` | [`page.html`](page.html), `.drill`; [`server.py`](server.py): `selected`, `App.detail` |
| the stream container: first frame without `hx-sse:connect`, `load` fetches the stream element | [`page.html`](page.html), `#throughput-body`; [`server.py`](server.py): `App.stream_element` |
| `text/event-stream`, `retry:`, `data:` lines, 503 with `HX-Reswap: none` | [`server.py`](server.py): `Handler.throughput_stream`; [`hp_wire.py`](hp_wire.py): `sse_message` |
| `hx-plot:autosize` and `hp-w`, clamped to [50, 4096] | [`server.py`](server.py): `size` |
| the chart: root attributes, ids, geometry, hover payload, table | [`render.py`](render.py): `render` |
| pies and donuts, hovered slice by slice (mode `el`): slices, layout, labels, tips and table | [`render_el.py`](render_el.py): `build`, `layout`, `place_labels`, `tips_el`, `table_el`; [`textwidth.py`](textwidth.py) |
| horizontal charts and funnels: names, automatic height, row bands, value ticks, conversions | [`render_rows.py`](render_rows.py): `row_names`, `auto_height`, `row_band`, `value_ticks`, `svg`, `render_funnel` |
| bullets, upright and horizontal, and gauges: ranges, targets, their parts and legend | [`render_ranges.py`](render_ranges.py): `range_text`, `bullet_parts`, `draw_ranges`, `draw_bullet`, `plan_gauge`, `render_gauge` |
| heatmaps over two sets of categories: the grid and its `cols`, the values printed in it, the matrix table | [`render_heatmap.py`](render_heatmap.py): `build`, `layout`, `value_labels`, `table`, `render` |
| radars: the scale from the centre, names around the rim, outlines, wedges | [`render_radar.py`](render_radar.py): `build`, `layout`, `place_names`, `outline`, `render` |
| unit charts: what an icon stands for, the grid that fits, icons in lines of tens | [`render_units.py`](render_units.py): `next_step`, `grid_for`, `layout`, `render`; [`render_el.py`](render_el.py): `ICONS` |
| dumbbells, diverging bars and the end labels of a slope chart: shapes, links, the centre line, labels moved apart | [`render_comparisons.py`](render_comparisons.py): `check`, `links`, `spread`, `diverging_edges`, `end_labels`, `spread_labels` |
| small multiples: one domain, one list of categories, one colour per name and plots in one place for all panels | [`render_align.py`](render_align.py): `align`, `merge_order`; [`render_frame.py`](render_frame.py): `use_list`, `hold_box` |
| treemaps in one or two levels, with the row key part `ky` | [`render_treemap.py`](render_treemap.py): `squarify`, `labels`, `table`, `render` |
| the pipeline: x mappers, mark list, stacking, y mappers, mode chooser, drawers, tips and table writers | [`render.py`](render.py): `X_MAPPERS`, `mark_list`, `stack`, `Y_MAPPERS`, `choose_mode`, `DRAWERS`, `TIPS_WRITERS`, `TABLE_WRITERS` |
| FNV-1a keys with the collision rule | [`render.py`](render.py): `fnv1a`, `keys` |
| value forms and escaping | [`hp_wire.py`](hp_wire.py), the spec's Appendix B verbatim |

## How it works

[`server.py`](server.py) is an `http.server.ThreadingHTTPServer` with one
route per fragment, and every route answers HTML, as in any htmx app. It
decides what to draw and [`render.py`](render.py) draws it: the root
attributes, ids and geometry that the extension reads
([§3](../../spec/spec.md#3-the-chart-document-level-1),
[§4.1](../../spec/spec.md#41-identity),
[§4.2](../../spec/spec.md#42-geometry-attributes)), and the table equivalent
([§3.8](../../spec/spec.md#38-the-table-equivalent)). The page draws
lines on a time axis and grouped bars, but `render.py` also draws areas,
dots, bubbles (dots with a `size`, on the chart's one `Bubble` scale: the
radius grows with the square root of the size, clamped to a quarter of
the plot's shorter side; an automatic time domain is padded so the
largest fits, and an automatic linear x or y keeps its round ends when
every bubble fits inside them and is otherwise extended just enough,
never across zero and not rounded again, its ticks on the first
layout's step, thinned to every k-th where they would crowd the plot
(0 among them where at least two such ticks keep it);
values in parts,
`40; Requests 5K`, with a Y and a size column in the point table),
waterfalls (a running total, its values in parts, with a table column
per part), box plots (R-7 quartiles and Tukey's fences, as the
[conformance README](../../spec/conformance/README.md) defines them, side
by side, with a colgroup of part columns per series), candlesticks (hollow
when a candle closes at or above its open and filled below it, OHLC bars
when the bodies would be under 5 px, one per chart beside lines such as
a moving average, its prices and change in parts; as in Go, an automatic
x domain is widened by half the smallest gap between candles so that the
first and last bodies are whole, and its legend entry is a hollow "Up" and
a filled "Down" key), horizontal rules,
vertical rules and shaded ranges (`RuleX`, `SpanX` and `SpanY`, as Go's:
in a clipped `g.hp-annot` under the marks with ids `{id}-a-{annKey}`,
sliding with the data, a range at least 1 px wide, joining the automatic
domains, labelled where they fit and named in the description), shapes
(`Shape`, as Go's: lines, circles, arcs and rounded rectangles in data
units, made with `shape_line`, `shape_circle`, `shape_arc` and
`shape_rect`, drawn first in `g.hp-annot` as one `path.hp-shape.hp-xa`
per mark, stroked or, with `fill`, a faint wash (`hp-shape-fill`), with
no id, key, row or label drawn, their bounding boxes joining the
automatic domains, on a linear x only; a `label` is a sentence of the
description) and
stacked bars and areas, on a time, linear, log or band x axis, so it can render
the conformance fixtures. `Chart.equal_scale` (Go's `EqualScale`) makes
one x unit span as many pixels as one y unit, for a rink or a court: it
needs `x_domain` and `y_domain` and a linear x, and shrinks the plot
along one axis, centred, after the usual layout (one step, where Go's
layout may take several, since this renderer's margins never depend on
the plot's height); the X tick labels stay 16 px under the plot. As in
Go, the plot never shrinks below 1 px wide or high, so domains of very
different spans leave the scales unequal rather than the plot box empty.
`Chart.x_no_line` (Go's `X.NoLine`) drops the x axis line, and a shape
with `over` (Go's `Shape.Over`) is drawn over the data, in a clipped
`g.hp-overlay` straight after `g.hp-marks`, so a rink's lines stay
visible over opaque cells.

`Cells` (Go's `Cells`, [ADR 0008](../../docs/adr/0008-binned-cells-in-mode-xy.md))
draws a binned heatmap of positions on a linear x: an even grid of square
cells from `x0`, `y0`, `size` and `cols`, its `values` row-major from the
bottom row (a missing one is a cell not drawn), each cell a
`path.hp-cell.hp-q{N}` coloured by the step its value takes among 1 to 6
`thresholds` (a value on one is in the step above it; the steps are
spread over the ramp's seven classes, with a fallback `fill-opacity`),
with the id `{id}-c-{seriesKey}-{cellKey}`, keyed by its centre so ids
stay put as cells fill. A chart holds one, beside dots and annotations
only; its cells are hovered in mode xy at their centres with slot 0 (no
colour key), headed by their x and y ranges or `headings`, their values
through `format` (Go's plain number form, `value_form`, by default) or
`texts`, and a cell's table row shares its key. The legend shows one ramp
key per step in place of the series entry, even when the cells are the
only series. The automatic domains cover the whole grid, and a fixed
`x_domain`'s edges inside the grid must lie on its grid lines. The
binning is the caller's, with the helpers Go has (`bin_xy`, `ratio` and
`nice_thresholds`, as `BinXY`, `Ratio` and `NiceThresholds`):

```python
shots = bin_xy(xs, ys, -100, -42.5, 5, 40, 17)    # NaN where no shot
goals = bin_xy(gx, gy, -100, -42.5, 5, 40, 17)
rate = ratio(goals, shots, 3)                       # empty below 3 shots
chart = Chart('heat', 'Goal rate', [
    Cells('Rate', -100, -42.5, 5, 40, rate, [0.05, 0.1, 0.2], format=lambda v: f'{v:.0%}'),
    Shape([shape_line(0, -42.5, 0, 42.5)], over=True),
], x_domain=(-100, 100), y_domain=(-42.5, 42.5), equal_scale=True)
```

Dots can be drawn as symbols (`Mark.symbol`, or `symbols` per point: Go's
`Dot.Symbol` and `Dot.Symbols`): `square`, `x`, `triangle`,
`triangle-down` and `diamond`, a `path.hp-dot` with the area of the circle
it replaces, whose path starts at the dot's centre
([§3.3](../../spec/spec.md#33-required-and-conventional-descendants)). The
series' `symbol` is also its legend and tooltip key.

`Bins` (Go's `Bins`) draws a histogram, or counts per time bucket: one
`path.hp-bar.hp-bin` per interval between evenly spaced `edges` on a time
or linear x, 1 px apart, side by side or stacked, beside lines, areas,
dots and annotations. The intervals' centres are the rows of mode `x`, each
headed by its range ("10–20"), and an automatic x domain runs from the
first edge to the last. `bin_edges` and `bin_counts` (Go's `BinEdges` and
`BinCounts`) make both from raw values:

```python
edges = bin_edges(latencies, 20)
chart = Chart('hist', 'Latency', [Bins('Requests', edges, bin_counts(latencies, edges))], unit=' ms')
```

`Chart.x_log` and `Chart.y_log` (Go's `Axis.Log`) make an axis
logarithmic, for data over several powers of ten: ticks at 1, 2 and 5
times each power of ten or at the powers alone, and domains rounded
outward to such a number. A value at or below zero is missing, never an
error, and the description counts it. A log y takes lines, dots, bubbles,
boxes and candles, a log x lines, areas and dots over numbers; what needs
a zero or an even width there (bars, bins, areas on y, cells, shapes,
`equal_scale`) raises.

`Pie` (Go's `Pie`) has no axes and is drawn alone, so
[`render_el.py`](render_el.py), a module of its own, draws it: slices
clockwise from 12 o'clock, a donut with a `hole`, at most 6 with the
`other` category last in neutral ink, each labelled with its category and
share, around the pie or in columns with leader lines. It is hovered in
mode `el` ([§3.5.1](../../spec/spec.md#351-targets-mode-el)): each slice
is a target, `{id}-e-{rowKey}` with `data-hp-i`, whose native title is what
the client announces. `fold` sums the smallest parts into one:

```python
xs, ys = fold(regions, visits, 5, 'Other')
chart = Chart('share', 'Visits', [Pie('Visits', xs, ys, other='Other', hole=0.6)])
```

`Chart.horizontal` (Go's `Horizontal`) turns a chart over categories on its
side, for long names or many rows: the categories run from top to bottom
with their names on the left, and the values from left to right. It takes
bars (grouped, stacked, below zero), bullets, boxes, dots, bubbles, dumbbells
and diverging bars, with `Rule`, `RuleX`, `SpanX` and `SpanY`; any other mark, or an x that is not
categories, is an error, as in Go. [`render_rows.py`](render_rows.py) draws
it. The pointer reads a whole row: each row is a target of mode `el`, a
transparent `path.hp-hit` as wide as the plot, over the marks. `height=0`
makes the chart as high as its rows need:

```python
chart = Chart('langs', 'Requests by service', [
    Mark('bar', '2025', services, last_year),
    Mark('bar', '2026', services, this_year),
], horizontal=True, height=0)
```

`Funnel` (Go's `Funnel`) draws the stages of a process as centred bars,
one row per stage, each with its value and its conversion from the last
stage drawn; the tooltip and the table add the overall one. It takes
`height=0` too:

```python
chart = Chart('signup', 'Signup funnel', [
    Funnel('Users', ['Visited', 'Signed up', 'Paid'], [12000, 4800, 960]),
], height=0)
```

`Treemap` (Go's `Treemap`) draws the parts of a whole as rectangles, each
of an area that is its share. [`render_treemap.py`](render_treemap.py) lays
them out as Go does (squarified, in the order given). One `Treemap` is flat;
several are groups, each with a name and a colour:

```python
chart = Chart('spend', 'Spend by team', [
    Treemap('Cloud', ['Compute', 'Storage'], [420, 180]),
    Treemap('People', ['Travel', 'Compute'], [90, 60]),
], y_label='Spend')
```

Two groups may each have a leaf of the same name, so there a row's key has
two parts, `k` the leaf and `ky` the group
([§3.5](../../spec/spec.md#35-hover-metadata)), and a select sends the group
as `hp-y`. `selected` in [`server.py`](server.py) returns it as `y`, and `''`
when the request has none.

`Bullet` (Go's `Bullet`) compares one value per category with a target, on
up to 5 qualitative ranges: a thin bar over tints of the text colour, with
a line across it at the target, upright or `horizontal`. The value, its
target and its range are parts of the reading ("270 K; Target 250 K; Range
Good") and columns of the table, so a tint never says a range by itself. A
category without a value keeps its target and its ranges. One per chart,
beside annotations only:

```python
quarter = [Range(150, 'Poor'), Range(225, 'Satisfactory'), Range(300, 'Good')]
chart = Chart('revenue', 'Revenue against target', [
    Bullet('Revenue', regions, revenue, target=goals, ranges=quarter),
], unit=' K', horizontal=True, height=0)
```

`Gauge` (Go's `Gauge`) draws one value on a scale over half a circle, alone
in its chart, with the same ranges and a target (`None` for none, where Go
takes a NaN). The value and the name of its range are written in it.
[`render_ranges.py`](render_ranges.py) draws both:

```python
chart = Chart('cpu', 'CPU load', [
    Gauge('CPU', 72, 0, 100, [Range(50, 'Low'), Range(80, 'Good'), Range(100, 'High')], target=80),
], unit='%', width=240, height=160)
```

`Heatmap` (Go's `Heatmap`) colours a grid of cells over two sets of
categories by the steps of `Cells`' ramp, from `thresholds` or five round
steps, one entry per cell in any order; a cell without data is hollow with
a slash. A cell's row has the keys `k`, its column, and `ky`, its row, and
the payload says how many columns there are (`cols`, spec
[§3.5](../../spec/spec.md#35-hover-metadata)), so the arrow keys step in
four directions. The table is a matrix of the same rows and columns, and
`show_values` prints the values where every one fits.
[`render_heatmap.py`](render_heatmap.py) draws it:

```python
chart = Chart('load', 'Latency by day and hour', [
    Heatmap('Latency', hours, days, latencies, [10, 20, 40], show_values=True),
], unit=' ms', height=0)
```

`Radar` (Go's `Radar`) draws a series as a closed outline over 3 to 12
spokes, up to five on one scale, from 0 at the centre or over `y_domain`. Each
spoke is a target, read over every series. A missing value breaks the
outline, and one past a fixed rim is drawn on the rim and read as it is; a
wash inside comes with `fill`. [`render_radar.py`](render_radar.py) draws it:

```python
chart = Chart('profile', 'Player profile', [
    Radar('2025', ['Speed', 'Power', 'Skill', 'Stamina', 'Defense'], [80, 55, 70, None, 60]),
    Radar('2026', ['Speed', 'Power', 'Skill', 'Stamina', 'Defense'], [65, 75, 72, 80, 58]),
], y_domain=(0, 100))
```

`Units` (Go's `Units`) draws small counts as rows of icons (`dot`, `square`
or `person`), one for each `per`, in lines of tens. The icons are the count
rounded to a whole icon; the row, the titles and the table give the count.
Where more than 1,000 icons would be needed, or they would be too small,
each stands for more, and the legend and the description say so.
[`render_units.py`](render_units.py) draws it:

```python
chart = Chart('seats', 'Seats', [
    Units('Booked', ['Mon', 'Tue'], [37, 41], icon='person'),
    Units('Free', ['Mon', 'Tue'], [15, 11], icon='person'),
], height=0)
```

Three charts compare values within a category, on the axes of the other
marks; [`render_comparisons.py`](render_comparisons.py) holds what is
theirs. Their legends wrap on a narrow chart, as a bullet's does, where
those of lines, bars and dots stay in one row. Two or more marks of the kind `dumbbell` (Go's `Dumbbell`) over the
same categories draw a dot each, joined by a line in every category. With
two, the second's values name the change ("58%; Change +12%"). Each has a
shape of its own, or its `symbol`:

```python
chart = Chart('degrees', 'Share with a degree', [
    Mark('dumbbell', '2020', states, before),
    Mark('dumbbell', '2025', states, after),
], unit='%', horizontal=True, height=0)
```

One mark of the kind `diverging` (Go's `Diverging`) per level of a scale,
in its order, stacks shares on both sides of a centre line, the `neutral`
middle one centred on it. Values and tick labels are magnitudes on both
sides, and nothing scales the shares to add up to 100:

```python
chart = Chart('survey', 'Survey', [
    Mark('diverging', 'Disagree', questions, disagree),
    Mark('diverging', 'Neither', questions, neither, neutral=True),
    Mark('diverging', 'Agree', questions, agree),
], unit='%', horizontal=True, height=0)
```

A slope chart is lines over two or more categories with `points`, a dot at
each value, and `end_labels` (Go's `Line.Points` and `Line.EndLabels`), the
series' name and value at both ends. Labels that would collide are moved
apart, with a thin line back to their point, and never dropped:

```python
chart = Chart('ranks', 'Requests by region', [
    Mark('line', name, ['2025', '2026'], ys, points=True, end_labels=True)
    for name, ys in regions.items()
])
```

Small multiples are one chart per region, host or customer, to compare what
a single chart could not hold. `align` (Go's `plot.Align`, in
[`render_align.py`](render_align.py)) takes them and returns copies with
one x and one y domain, one list of categories, one colour per series name
and plots of one size in one place; each is then rendered as any chart, and
the page lays them out. Panels may differ in size: those on axes then have
equal margins, and pies, gauges and radars line up with those of their size.

```python
panels = align([
    Chart(f'latency-{region}', f'Latency, {region}', [
        Mark('line', name, times, ys) for name, ys in series.items()
    ], width=240, height=140, unit=' ms')
    for region, series in regions.items()
])
html = ''.join(svg + table for svg, table in map(render, panels))
```

`align(charts, 'x')` shares the x axis alone and lets each panel fit its own
y, `'y'` the reverse, and `'none'` only the colours and the place of the
plots. What it writes into the copies any chart can set for itself:
`categories`, the categories of the axis in their order, so that a weekday
without data keeps its place; `min_margins`, the least room around the
plot (`Margins(left=48)`); and a mark's `slot`, 1 to 8, which pins its colour.
Align all charts of a live figure on every render, since a shared domain
moves when any of them does.

A mark's `css` (Go's `Class`) adds author
classes after the `hp-*` ones on its series group, legend keys and end dot
([§3.3](../../spec/spec.md#33-required-and-conventional-descendants)), so a page's own stylesheet can
colour that series; an annotation's `css` goes on each of its rules and
ranges, or on a shape's path, but not on its labels; names are checked as Go checks them. It is a pipeline with
the seven stages of the [Node example](../node/README.md)'s renderer,
numbered and named as there (in snake case): (1) x mappers (time, linear,
log, band), (2) y mappers (linear, log), (3) the mark list with one drawer per kind
of mark, (4) the mode chooser of [§3.5](../../spec/spec.md#35-hover-metadata)
with one tips writer per mode, (5) the table writers (flat and point),
(6) the key-set helper of [§4.1](../../spec/spec.md#41-identity) and (7)
stacking.
[`data.py`](data.py) makes up values that depend only on their time bucket,
so an unchanged window renders the same bytes and its poll costs a 304.
[`hp_wire.py`](hp_wire.py) is the spec's
[Appendix B](../../spec/spec.md#appendix-b-an-exchange-and-helpers-in-python),
copied verbatim: number and time forms, escaping, the tips JSON and SSE
messages.

The htmx patterns are the ones the integration guide describes for Go:

- polling with tags: [Pattern 1](../../docs/htmx.md#pattern-1-polling-with-content-tags)
  and [spec §4.5](../../spec/spec.md#45-transports);
- the stream: [Pattern 2](../../docs/htmx.md#pattern-2-server-sent-events),
  with the container of spec §4.5 so that a resize opens a new stream;
- the live region in the same response:
  [Pattern 4](../../docs/htmx.md#pattern-4-multi-target-updates);
- select: [Pattern 5](../../docs/htmx.md#pattern-5-drill-down-on-select) and
  [spec §5.2](../../spec/spec.md#52-select);
- brush: [Pattern 6](../../docs/htmx.md#pattern-6-brush-to-zoom) and
  [spec §5.4](../../spec/spec.md#54-example-brush-to-zoom-a-live-chart);
- sliding windows: [Pattern 7](../../docs/htmx.md#pattern-7-sliding-windows)
  and [spec §4.4](../../spec/spec.md#44-frame-stability);
- sizing: [autosize](../../docs/htmx.md#responsive-charts-with-autosize) and
  [spec §4.6](../../spec/spec.md#46-size-parameters).

[Implementing an hx-plot server](../../docs/implementing-a-server.md) builds a
smaller version of this server step by step. Everything is in UTC: the axes,
the row headings and the zoom form's `datetime-local` inputs.

## Tests

From the repository root:

```sh
python3 -m unittest discover examples/python
```

- `test_wire.py`: `hp_wire.py` equals the spec's Appendix B; the keys of
  Appendix A; the parameter readers against the server cases of
  [`params.json`](../../spec/conformance/params.json) (the time-zone
  cases are skipped on a Python without a tz database, such as Windows
  without the `tzdata` package).
- `test_render.py`: the renderer against the
  [conformance fixtures](../../spec/conformance/README.md), its stages on
  their own (the mode rule, stacking, the linear x mapper), the box
  summary on a hand-checked table (the same rows as Go's), and each drawer
  on charts no fixture covers (areas, rules, stacking, mixed marks,
  waterfall, box, candle, bubble and cells edge cases, annotations), which also
  pass the checker's universal spec checks. The bubbles' tests cover the
  sqrt scale and the clamp, missing and zero sizes, the padding of
  automatic time domains and the fit of automatic linear x and y ones
  (kept when the bubbles fit, the jump at the threshold, the zero clamp;
  none on categories or given domains), parts in the payload, titles and table, the description, label
  offsets, mixed plain dots and the errors. The annotations' tests cover
  `g.hp-annot`'s place, the `-a-` ids (one key set over the key texts,
  without the class), the 1 px minimum, ranges to the domain's end,
  reversed and missing ones, a rule on the domain's edge, those outside a
  fixed domain (drawn and clipped, unlabelled, undescribed), whole bands on
  categories, label placement, the description, the extents they join,
  author classes, ids stable while a window slides, and the errors. The
  shapes' tests run every assertion of `annotations-shape` (its `should`
  ones too), compare the path data with the reference's bytes on the
  reference's plot box, and cover the figures that are not drawn, arcs
  and their extents, the order in `g.hp-annot`, the description, a
  chart with no x values, `x_no_line`, the errors, and `equal_scale` in
  both branches (equal pixels per unit read back from the output, shrink
  only, centred, round circles, the bubbles' clamp) and at its 1 px
  floor. The cells' tests run every assertion of `cells-xy` (its `should`
  ones too), check the cells' and the overlay's path data on the Go
  reference's plot box, compare the table, tooltip
  rows, cell titles, legend and the description's cell sentences with the
  reference's bytes, and cover the ramp classes for 2 to 7 steps, missing
  values and stable keys, the domains, cells alone and outside the
  domain, the overlay, the errors and sharing rules, `value_form`, and
  `bin_xy`, `ratio` and `nice_thresholds` on Go's test tables. The tests
  of symbols, bins, log axes and pies likewise run every assertion of
  their fixtures and name the `should` ones this renderer misses, compare
  what they draw with the reference (`pie-el`'s chart is its bytes, the
  others' marks on its plot box), and run Go's tables: `bin_edges` and
  `bin_counts`, log domains, ticks and labels, which marks a log axis
  takes and what it leaves out, a pie's checks, arcs, labels, shares and
  slots, `fold`, and `textwidth.py`.
- `test_rows.py`: horizontal charts, funnels and treemaps: every assertion of
  `hbar-el`, `funnel-el` and `treemap-el`, their references' bytes (the
  chart's and the table's for a funnel and a treemap, the table's and the
  rows' for the horizontal chart), Go's tables (which marks turn, automatic
  heights, conversions, squarified boxes, labels, shares and slots), the
  errors, and the universal spec checks on more charts.
- `test_ranges.py` and `test_heatmap.py`: the same for bullets and gauges
  (`bullet-band`, `bullet-el`, `gauge-el`) and for heatmaps
  (`heatmap-el`): the references' bytes for a gauge and a heatmap, and
  Go's tables: the errors, a value's parts and range, the domain, the
  places of ranges, bars and targets, arcs, legends, descriptions, steps,
  the matrix, the values printed in the cells, and ids that stay while the
  data changes.
- `test_radar.py`, `test_units.py` and `test_comparisons.py`: the same for
  radars (`radar-el`), unit charts (`units-el`), and dumbbells, diverging
  bars and slope charts (`dumbbell-band`, `diverging-band`, `slope-band`):
  the references' bytes for a radar and a unit chart, and Go's tables: what
  shares a chart and which options are errors, a radar's scale, ring values
  and names, how many icons are drawn and what one stands for, a dumbbell's
  shapes and dots side by side, the levels around the centre line, and end
  labels cut and moved apart.
- `test_align.py`: small multiples: the `multiples` fixture, and Go's
  tables: the shared domains, the merged categories, colours and shapes by
  name, empty panels, the errors, two charts of every kind of mark aligned
  each way and again, in one size and in four, round plots no smaller than
  they need be, the ticks of a panel without marks beside diverging bars, a
  chart aligned with itself alone (the same bytes),
  and a chart's own `categories` and `min_margins`.
- `test_server.py`: a server on a free port with a fixed clock: CSP, XML
  well-formedness, 304s, `hp-w`, brush, select, the stream, and that no
  parameter gets a 5xx.

The language-neutral checker in [`spec/hpcheck/`](../../spec/hpcheck/README.md)
checks the same output against every assertion of the fixtures, and a
running server against the spec. The fixtures go to a scratch directory
outside the repository:

```sh
out=$(mktemp -d)
python3 examples/python/render_fixtures.py "$out"
python3 spec/hpcheck/hpcheck.py fixtures --out "$out" \
    --require line-time,empty,bars-band,escaping,collisions,scatter-xy,waterfall-band,box-band,candle-time,series-class,annotations-time,annotations-linear,bubble-xy,annotations-shape,cells-xy,dot-symbols-xy,log-y,log-x,bins-linear,bins-time,pie-el,hbar-el,funnel-el,treemap-el,bullet-band,bullet-el,gauge-el,heatmap-el,radar-el,units-el,dumbbell-band,slope-band,diverging-band,multiples
python3 spec/hpcheck/hpcheck.py server http://127.0.0.1:8080 \
    --config examples/python/hpcheck.json \
    --spawn "python3 examples/python/server.py --addr 127.0.0.1:{port}"
```

`render_fixtures.py` draws the fixtures `line-time`, `empty`,
`bars-band`, `scatter-xy`, `escaping`, `collisions`, `slide`,
`waterfall-band`, `box-band`, `candle-time`, `series-class`,
`annotations-time`, `annotations-linear`, `bubble-xy`,
`annotations-shape`, `cells-xy`, `dot-symbols-xy`, `bins-linear`,
`bins-time`, `log-y`, `log-x`, `pie-el`, `hbar-el`, `funnel-el`,
`treemap-el`, `bullet-band`, `bullet-el`, `gauge-el`, `heatmap-el`,
`radar-el`, `units-el`, `dumbbell-band`, `slope-band`, `diverging-band` and
`multiples`, and skips, with a note, one whose
input sets what it does not read: `markers-time`, whose dot sets `valueTexts` and
`omitMissing`, which this renderer does not read (it lists every series
in every row and formats every value, as spec §3.5 allows), and
`above-time`, whose dot sets `above`, which it does not read either (it
draws every series in `g.hp-marks`, as spec §3.3 allows), and
`dot-keys-xy`, whose dots set `classes` and `keys`, which it does not
read (it writes no point classes, no `data-hp-key` and no row `p`, which
spec §3.3 and §3.5 make optional), and `keyorder-xy`, whose chart sets
`keyOrder`, which it does not read (it writes no `ko`, so the client
steps left to right, as spec §3.5 allows), and `bar-keys-band` and
`dot-keys-x`, whose bars and dots set `keys`, which it does not read
(it writes no `data-hp-key` and no entry keys, which spec §3.3 and §3.5
make optional, so a select there sends no `hp-key`).
The dots of
`dot-symbols-xy` set `classes` and `keys` too: beside symbols they are left
out rather than refused, which the note on that fixture says, and one
`should` of its `checks.json` is a warning.
[`hpcheck.json`](hpcheck.json) tells the checker which URLs to exercise.
