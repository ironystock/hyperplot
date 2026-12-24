# hyperplot design

hyperplot is an htmx 4 extension for live, server-rendered SVG charts, and the
Go library that is its reference server. The server renders a chart to SVG;
htmx 4 swaps it into the page and keeps it live through polling, server-sent
events and morph swaps. The extension (`hx-plot.js`, npm `htmx-ext-plot`,
registered as `plot`) adds hover tooltips, a crosshair, keyboard reading,
sliding-window animation, select and brush gestures, and responsive
re-rendering. The Go core uses only the standard library.

Since rev 2 ([ADR 0005](adr/0005-htmx-community-first.md)) the contract
between any server and the extension is [spec.md](../spec/spec.md), the wire
specification (spec version 1). It is normative for markup, attributes,
request parameters, events and swap behaviour; where this document and
spec.md overlap, spec.md wins, and a change to one changes the other in the
same commit. This document remains the contract the Go packages and the
reference client are built against: their APIs, layout, visual spec,
palette, CSS, htmx facts and tests. If code and this document disagree, fix
one of them in the same change.

## Goals

1. **Correct and beautiful by default.** The defaults follow established data-viz
   practice (see "Visual spec"), so a chart with no options already looks right.
2. **Hypermedia-native.** The server owns rendering *and* formatting. The
   browser never receives raw data that it has to format; it receives SVG plus
   preformatted tooltip text.
3. **Live without JavaScript frameworks.** Output is deterministic and
   morph-friendly, so `hx-swap="innerMorph"` updates a chart in place and CSS
   transitions animate the change.
4. **Accessible.** Every chart has an accessible name and description, works with
   the keyboard, has a data-table equivalent, and degrades to readable monochrome
   when no stylesheet is loaded.
5. **Safe.** All text, including series names and categories (which are often
   user-controlled), is escaped. Output is always well-formed XML. The client
   inserts text with `textContent` only. No inline event handlers, and CSP-friendly
   (classes plus an external stylesheet; no `style=""` attributes).
6. **Zero dependencies.** The root, `scale`, and `hx` packages and everything in
   `internal/` import only the standard library. The JS client has no runtime
   dependencies and needs no build step.
7. **Any server (rev 2).** The extension's contract with the server is a
   language-neutral wire spec ([spec.md](../spec/spec.md)) with conformance
   fixtures, so a Python, PHP or Ruby server can produce the same live
   charts. The Go library is the reference implementation, not a
   requirement.

Non-goals for v0: canvas/raster output, geographic maps, 3D, dual y-axes (never), and charts that need client-side
data processing. (Pie charts were a non-goal too, until ADR 0007 took them in
with limits, which `Pie` holds to: at most six slices, every slice
labelled, and a godoc that sends totals and many parts to bars.) `Chart.EqualScale` and `Shape` do not change the maps
non-goal: they give an equal-unit plot box and markings for data already in
physical units (a rink, a court, a floor plan), not projections, tiles or
map layers.

## Module layout

```
github.com/ironystock/hyperplot   (module root: go.mod and docs only, Go ≥ 1.24)
├── plot/                package plot, the reference server: Chart, marks, render,
│                        theme/CSS, Table, Sparkline (plot/testdata/: golden SVG files,
│                        plot/testdata/preview/: standalone copies)
├── spec/                the language-neutral contract: spec.md (wire spec),
│                        conformance/ (fixtures for every language), hpcheck/ (checker)
├── scale/               public: Linear, Time, Band scales; ticks; number formatting
├── hx/                  public: htmx 4 server helpers (PTag, SSE stream, partials, sizing)
├── client/              hx-plot.js (the htmx 4 extension, npm htmx-ext-plot), hx-plot.css,
│                        and the Go package embedding the script
├── internal/svg/        deterministic SVG writer + path builder
├── internal/textwidth/  text width estimation
├── examples/showcase/   two whole pages: a launch told live, an almanac of sun and moon
├── examples/dashboard/  runnable live demo: go run ./examples/dashboard
├── examples/basic/      the README quick start: go run ./examples/basic
├── examples/sensors/,   two more live Go demos (SSE tiles; polling, filters, gestures)
│   examples/builds/
├── examples/gallery/    every mark and variant beside the Go code that drew it
│                        (-out DIR writes it as static files)
├── examples/variants/   a live gallery: chart type × mode, each card beside its code
│                        (one page file per type; -out DIR writes static files)
├── examples/charttypes/ the README's chart-type thumbnails: one standalone SVG per
│                        type, light and dark (preview/, rewritten by make golden)
├── examples/recipes/    one Go pattern each: polling-ptag, sse-stream, sse-events,
│                        filters-form, select-drilldown, brush-zoom, errors-noswap
│                        (live); static-page, sizing, theming, trace-theme,
│                        sparkline-table, standalone-svg (static);
│                        -now/-utc clocks, -out DIR on four static ones
├── examples/python/,    Level 3 servers in Python and Node, standard library only
│   examples/node/       (not Go packages; see "Testing standards")
├── .github/             CI, CONTRIBUTING, CODE_OF_CONDUCT, SECURITY, GOVERNANCE
└── docs/                DESIGN.md (this file), adr/, htmx.md guide, brand/,
                         documentation tests
```

`internal/` keeps the low-level writer private until its API settles; it can be
promoted later without breaking anything.

## Status of existing code

v0 (everything below) is implemented, documented and tested against this
document. The first module version was `v0.2.0` (2026-11-29); the latest
is `v0.21.0` (2026-12-24: the chart types of ADR 0007, log axes, small
multiples and the showcase), shared with the extension's 0.21.0; the npm package is not published yet.
Known gaps
and planned work are listed under [Roadmap](#roadmap).

**Rev 2 (spec 1) is built and released as v0.2.0, and the two reported
bugs are fixed; publishing to npm is open** (Roadmap, "Releasing"). Servers in Python and Node and the checker `spec/hpcheck/`
now show the spec without Go (Roadmap, "Rev 2: open", item 2).
[spec.md](../spec/spec.md), [ADR 0005](adr/0005-htmx-community-first.md) and the
fixtures in `spec/conformance/` were revised after a design review by
three critics (findings and resolutions in the rev-2 workspace notes); the
sections of this document marked "(rev 2)" describe what rev 2 added. The
documentation is repositioned around the extension: the README, the
extension's README, `docs/htmx.md` (patterns 5 to 7) and a server guide,
`docs/implementing-a-server.md`, whose standard-library Python server was
checked against the `line-time` and `empty` fixtures' assertions and run
against the extension in Chrome. Its SSE variant is served at `/live` (a
stream element with `hx-plot:autosize`, so the stream connects with
`hp-w`), and `client/browser/tutorial-stream.browser.mjs` runs both pages
in Chrome. Built, to fix the two reported bugs (Roadmap items
1 and 2): the renderer writes `data-hp="1"`, the geometry attributes, row
keys `k`, table and row ids, and leaves points outside the x domain out of
the payload and the table; the client slides, snaps, follows and keeps
tables open in htmx's swap hooks, with
its settings from `htmx.config.plot` and `hx-config`; the dashboard draws
one bucket of overscan; and `client/browser/` holds real-browser
regression tests for both bugs. The Go reference server is now complete
for spec 1 (Level 3): CR in element text is written as `&#13;`, the
stylesheet has the spec-1 additions, `hx` reads the gesture parameters
(`Selected`, `Brushed`), and `TestConformance` reproduces every reference
file of `spec/conformance/` byte for byte and passes every server
assertion. The client is built too: `client/hx-plot.js` registers `plot`
and starts from `init` (honouring `htmx.config.extensions`), reads the
container attributes `hx-plot:autosize` and `hx-plot:brush` in every htmx
spelling, dispatches `htmx:plot:*` through `triggerHtmxEvent`, selects on
click, Enter and assistive-technology clicks, and adds the gesture
parameters; brushing is in the companion `hx-plot-brush.js`, the Safari
path tween in `hx-plot-tween.js`, and keyed dots in mode `x` and
`data-hp-active` in `hx-plot-marks.js` (see "Client extension"). Every script
is within its size budget; the core's was raised on 2026-11-29 (see "Size
budget").

- Package `plot` (the reference server, `plot/`): complete. `chart.go` (API), `build.go`
  (validation, slots, keys, stacking, extents), `layout.go`, `legend.go`,
  `axes.go`, `axisscale.go`, `curve.go`, `marks_render.go`, `annot.go`, `labels.go` +
  `labellines.go`, `hover.go` +
  `tipsjson.go`, `desc.go`, `format.go`, `theme.go`, `table.go`,
  `sparkline.go`, `render.go`. Covered by 41 golden files (plus 17 standalone
  previews), unit and robustness tests, the well-formedness fuzz test,
  `Example*` functions and benchmarks (see "Testing standards").
  - **Internals that new marks build on** (wave W0 of ADR 0007's plan,
    `docs/design/new-marks.md` §4.7 in PR #9; no output changed). A mark
    is viewed through one table, `markTypes` in `build.go`, with one entry
    per mark type: `markInfo(m)` returns its kind name (which the default
    id is hashed from, see `defaultIDKey`) and its series (with the name
    and x the caller set) or its rule, and `viewAs` handles the pointer
    forms, so a new mark is added in one place. A nil mark or nil pointer
    is "mark N is nil", and a type with no entry (a caller's struct that
    embeds a mark, or a new mark nobody listed) is "mark N has unknown
    mark type T". The kinds of a chart's series are a bitset,
    `p.kinds`, read through `p.has(kind…)` by the hover mode (`tipMode`),
    the chart type in the description, the baseline (`baselineY`) and
    `yDomain`'s zero rule. `rect.hp-band-hl` is written in hover mode
    `band` (spec.md §3.5), not "when the chart has bars"; since W3 that is
    charts with bars, boxes, a waterfall or candles over categories.
  - The y scale and a linear x scale are an `axisScale` (`axisscale.go`:
    `Map`, `Invert`, `Ticks`, `TickFormat`, `Domain`, `Kind`), so one of
    another kind takes an axis without changing what draws it, as the log
    scale does (W12, see "Log axes"); `Kind`
    is the word `data-hp-x` and `data-hp-y` write. `linearAxis` and
    `logAxis` wrap `scale.Linear` and `scale.Log`, which cannot implement
    the interface themselves because their `Domain` is a field. Time and
    band x axes keep `scale.Time` and `scale.Band` in `xScale`.
  - The legend lays out and writes `legendEntry` values (a color slot or
    a key class, the full label, and a key shape: swatch, line or dot)
    rather than series, so legends of other things (pie slices, ramp
    steps) can reuse it; `seriesLegend` makes the entries of a chart's
    series. The two casts of a bar's x to `Categories` (rounding in
    `computeEdges`, and `writeBars`) are checked, so a bar-like mark on a
    time or numeric axis is skipped there instead of panicking. W0 left
    the internal `series` without fields for the channels later marks
    need (size, open and close, box statistics, bin edges, totals):
    fields nothing reads fail `unused` in `make lint`, so each wave adds
    the ones it reads (W2 totals, W3 box statistics and prices, W4
    sizes).
- `scale/`: done and tested. `Linear` (Map/Invert/Ticks/TickStep/Nice),
  `Log` (Map/Invert/Ticks/TickFormat/Nice, base 10; W12, see "Log axes"), `Ticks`,
  `TickStep`, `Time` (Map/Invert/Ticks/TickFormat/TickFormatFor/Format/Formatter/FormatterFor,
  US calendar: Sunday weeks, 12-hour clock), `Band` (Map/MapIndex/Index/Bandwidth/Step), `FormatNumber`,
  `FormatCompact`, `FormatExponent`, `TickFormat`, and `Minus` (U+2212). Negative numbers use the
  typographic minus. The tick interval type is internal: no exported API takes
  or reads one, and `TickFormatFor`/`FormatterFor` cover what callers need.
  - **Time ticks** step from 1 ns (1-2-5 steps through 500 µs, then 1-2-5 ms
    steps up to 500 ms) to 1-2-5 multiples of years; spans are measured in
    float seconds, so domains longer than `time.Duration`'s ~292 years still
    get sensible steps. `Map` measures seconds from `Domain[0]` (whole seconds
    and nanoseconds subtracted separately), so precision follows the span,
    not the distance from 1970: float64 Unix seconds resolve only ~240 ns in
    2026, which collapsed 100 ns data into a few columns. Ticks are
    DST-safe: day and coarser steps use calendar arithmetic, and hour steps
    advance through local hours keeping those that are multiples of the step
    (d3's `timeHour.every`), so a 6-hour axis reads 12 AM, 6 AM, 12 PM after a
    clock change and still lands on local midnight. Sub-day floors subtract
    the local remainder in absolute time instead of rebuilding the wall
    time, which in the repeated hour after a fall-back resolved to the
    earlier occurrence and started every tick an hour before the domain;
    `Ticks` also advances until the first tick is inside the domain. 2-day
    steps restart on the 1st of each month (d3's `timeDay.every`: Jan 29,
    Jan 31, Feb 1, Feb 3), so a tick's date depends only on the calendar and
    labels stay put as a window slides across a month end. Millisecond ticks
    read ".100", finer ticks show six or nine digits (".123450"); year labels
    are unpadded ("50", not "0050"). Full labels (`Format*`) follow the tick
    step down to nanoseconds, and `FormatterFor` goes finer when the data
    needs it. A zero-span domain (a single instant, the first sample of a
    live chart) is labeled at the precision its own time needs, never coarser
    than a day ("Mar 3, 2026 2:00 PM", not "…2:00:00.000 PM").
  - **Number ticks** (`TickFormat`) switch to scientific notation with one
    power of ten from the largest tick when it reaches 1e15 or is under 1e-4
    (`0.5×10¹⁸`, `1.5×10⁻¹⁰`), and choose decimals against the tick spacing,
    so ticks never share a label. `FormatCompact` also uses scientific notation
    from 1e15 up, where a suffix would leave long digit runs ("1,000,000T").
- `internal/svg/`: done, tested, fuzzed. `Writer` (Open/Void/Close/Elem/Text/Raw/
  RawBytes/Grow), `A`/`N`/`Flag` attribute helpers (`Flag` writes `name=""`),
  `Num` (≤2 decimals, trims zeros, −0→0, non-finite→0; an exact integer fast
  path), and `Path` (M/L/H/V/C/Q/A/Z; `A` is the elliptical arc used for rounded
  bar corners, and a zero radius draws a straight line).
- `internal/textwidth/`: `Width(s, fontSize)` and `Truncate`, using Helvetica/Arial
  advance widths. Tested and fuzzed.
- `data.go`: `Values` interface (`Floats`, `Times`, `Categories`), generic `Map`, and
  `valid()`. A value is missing when it is NaN, ±Inf, or beyond ±1e300 (scale
  arithmetic on spans near ±MaxFloat64 overflows).
- `marks.go`: `Mark` (sealed; pointers such as `*Line` are accepted too), `Curve`
  (Linear/Monotone/Step), `Line`, `Area`, `Bar`, `Dot` (with `Size`, bubbles,
  wave W4; `BubbleScale` is beside `Chart`), `Waterfall` (wave W2
  of ADR 0007's plan), `Box`, `BoxStats` and `Candle` (W3), `Bins` (W14, in
  `bins.go` with `BinEdges` and `BinCounts`), `RuleY`, the
  annotations `RuleX`, `SpanX` and `SpanY` (W13), and the internal
  `series` view. `Shape` and its `Figure`s (`ShapeLine`, `ShapeCircle`,
  `ShapeArc`, `ShapeRect`) are in `shape.go`, and `Chart.EqualScale` in
  `equalscale.go`. `Cells` (binned positions, ADR 0008; shares W10's cell names)
  is in `cells.go` and its helpers `BinXY`, `Ratio` and `NiceThresholds`
  in `bin.go`; the ramp it is coloured by is `Palette.Sequential`
  (`theme.go`, checked by `TestRampTokens` in `ramp_test.go`). `Pie` and
  `Fold` (W5) are in `pie.go`, on the element pipeline of `el.go` (see
  "Element charts" under "Output structure"). `Funnel` (W6) is in
  `funnel.go`, on the same pipeline, and what it shares with
  `Chart.Horizontal` (rows, their labels and their bands) is in
  `horizontal.go` with the rest of the exchanged axes. `Treemap` (W9) is in
  `treemap.go` and `Heatmap` (W10) in `heatmap.go`, on the element pipeline
  too; a heatmap takes its steps, ramp classes and legend from `cells.go`.
  `Radar` is in `radar.go` and `Units` in `units.go` (W8), over the same
  pipeline; what marks that share their categories have in common (series,
  colors, rows, readings) is in `catseries.go`, a radar's wedges are the
  sectors of `annulus.go`, as a pie's slices are, and a unit chart's rows those of
  `horizontal.go`.
  `Bullet` (W7) is a series
  kind, in `bullet.go`, and `Gauge` an element mark, in `gauge.go`; what
  they share, `Range` and its shades, texts and legend keys, is in
  `ranges.go`, and the arcs a gauge shares with a pie are `annulus`
  (`annulus.go`). `Dumbbell` and `Diverging` (W11) are series kinds, in
  `dumbbell.go` and `diverging.go`; `Line.EndLabels`, with the description
  of a slope chart, is in `endlabels.go`.
- `hx/`: done and tested (see "htmx 4 integration"). The SSE framing tests
  parse `Stream` output with `sseparse_test.go`, a Go port of `parseSSE` from
  hx-sse 4.0.2 made by hand; it has not been checked mechanically against the
  JavaScript original. `TestStreamOutlivesWriteTimeout` and
  `TestStreamDisconnectOverHTTP` depend on timing (about 360 ms of sleeps,
  with a 15 s safety timeout) and could be slow on a heavily loaded machine.
- `client/`: `hx-plot.js` 0.21.0 (npm `htmx-ext-plot`), its companions
  `hx-plot-brush.js`, `hx-plot-tween.js` and
  `hx-plot-marks.js`, and the Go package that embeds and serves all four. `node --test` covers the pure helpers, the
  conformance fixtures' client expectations and, through `fakedom.mjs`, the
  extension wiring; `client_test.go` covers the handlers. Real-browser
  tests in `client/browser/` drive Chrome (see "Testing standards") and run
  in CI (job "Browser tests", ubuntu-latest's preinstalled Chrome); Firefox
  and Safari are untested (see "Roadmap").
- `examples/dashboard/`: done, on the rev 2 names (`hx-plot:autosize`,
  `htmx:plot:resize`, `/static/hx-plot.js` and `hx-plot-brush.js`), with
  the brush-to-zoom demo on the latency chart (pattern 6: `hx-sync` pair,
  outerMorph of the polling element, `HX-Push-Url`, a `datetime-local`
  from/to form, "Back to live") and the drill-down demo on the requests
  bars (pattern 5: `hx.Selected`, window links as the plain-HTML
  equivalent, Close), each with a polite live region. `main_test.go`
  exercises every endpoint and the gesture parameter parsing;
  `client/browser/dashboard.browser.mjs` drives both gestures in Chrome. It
  carries the workarounds for the htmx 4.0.2 extension bugs listed in the
  pitfalls under "htmx 4 integration" below.
- `examples/basic/`: the README quick start. `docs/quickstart_test.go` fails
  when the two differ (other than the example's package comment).
- `examples/showcase/`: two whole pages designed before they were charted,
  drawn through the public API alone. `/launch` steps a two-stage rocket
  through the laws of motion at startup and tells its flight over one SSE
  stream (seven charts, a clock, a log); the five on one time axis have
  fixed `MinMargins`, so their plots line up and stay put. A brush, an event or a new width
  replaces the streaming element, so a page never has two streams.
  `/light` computes the sun and the moon (Meeus) with the standard
  library for 20 cities, any latitude and the years 1970 to 2100; its one
  GET form, its links and the clicks on its charts all end in an address
  that holds the whole view, with or without JavaScript. `sky_test.go`
  compares it with the US Naval Observatory's tables (rising, setting and
  twilight within a minute, phases within three), and
  `client/browser/showcase.browser.mjs` drives every control in Chrome.
- `examples/sensors/` (SSE tiles, select, brush, threshold rules, a live
  alerts table) and `examples/builds/` (polling with `hx-ptag`, a scatter
  with brush, stacked bars with select, a filter form): done, each with a
  `main_test.go` in the dashboard's style. `examples/gallery/` shows every
  mark and variant (62 cards) beside the source of the function that drew
  it, parsed from the embedded `charts.go` with `go/parser` at startup and
  looked up by the function actually called, so code and chart cannot
  drift; `-out DIR` writes it as static files with a `<meta>` CSP.
  `examples/variants/` is the live counterpart: one page per chart type
  (line, area, bar, horizontal, histogram, waterfall, box, candle, pie, funnel, treemap, bullet, gauge, heatmap, radar, units, dumbbell, slope, diverging, scatter, annotations, compact), each a file declaring
  its cards in a `Page` value listed in `variants.go`, with the gallery's
  source technique. A card names its chart func and its modes; the
  framework wires each mode (SSE slide, polling with tags, select, brush,
  autosize width and both, themes) and refuses at startup a combination
  it cannot keep, a claim the chart contradicts (brush or slide on a band
  x, slide without `Animate`), two cards or panels with one id, and a page
  that leaves a mode without a card or a `Gap` with its reason. The index
  is a type × mode matrix linking each check mark to its card.
  `examples/charttypes/` draws the chart-type grid at the top of the
  README: per type (in the order of the live charts' index), a 320 × 160
  `Standalone` chart with a fixed light or dark `Theme` in `preview/`,
  and for sparklines one SVG holding three `Sparkline` renders and the
  stylesheet; its test keeps `preview/` current (`make golden` rewrites
  it) and checks the README's grid against its list of tiles.
  `examples/recipes/` holds fifteen one-file Go recipes: eight live
  patterns (polling-ptag, sse-stream, filters-form, select-drilldown,
  brush-zoom, htmx guide patterns 1 to 6; sse-events, pattern 2's named
  SSE events; small-multiples, the guide's "Small multiples";
  errors-noswap, its "Errors" section) and seven
  static ones (static-page, sizing, theming, trace-theme,
  sparkline-table, standalone-svg and shot-map, each with preview SVGs
  its test keeps current and `make golden` rewrites). `examples/README.md` and
  `examples/recipes/README.md` index them (`docs/examples_test.go` fails
  when one is missing), and `client/browser/examples.browser.mjs`
  (`variants*.browser.mjs` for the variants' pages) opens
  every example in Chrome.
- **Example clocks.** Every Go server that draws times (showcase,
  dashboard, sensors, builds, variants and the fourteen recipes other than
  standalone-svg; shot-map draws none, but takes and checks the same
  flags) takes one flag set: `-addr`, `-speed N` (in (0, 1000], default 1), `-now
  TIME` and `-utc`. `-now` takes an RFC 3339 time (`time.RFC3339Nano`)
  and starts the simulated clock there; it is an anchor, not a frozen
  clock, so the clock runs on at `-speed` and polls and streams still
  move. `-utc` draws times in UTC instead of `time.Local`, which Go on
  Windows takes from the system whatever `TZ` says; there is no zone-name
  flag, since `time.LoadLocation` needs tzdata that a Windows binary may
  lack. A bad value exits with an error that names the flag. Each package
  has the same two functions, `clock` (flags to clock and zone) and
  `fastClock(wall, start, speed)`, inline in each recipe so a recipe stays
  one file; tests check the parsing, the anchoring, and that `-utc` draws
  the same page whatever offset `-now` is written in. SSE keeps one frame
  per real second at any speed. The Python and Node servers take
  `--speed` and `--now` with the same meaning (`data.fast_clock`,
  `fastClock`) and refuse a `--now` without an offset or with a lowercase
  `t` or `z`, which RFC 3339 allows but `time.RFC3339Nano` refuses, so one
  value works on every server; they always draw UTC, so they have no
  `--utc`. The help text of each flag is the same in every Go server. The gallery, the chart types, standalone-svg and basic have
  no clock.
- **Recipe exports.** static-page, theming, trace-theme and
  sparkline-table take `-out DIR` like the gallery: the page template uses
  relative asset URLs (`static/…`, which the server resolves to
  `/static/…`), the export writes the policy as a `<meta>` CSP without
  `frame-ancestors`, theming writes one page per scheme and palette
  (`index.html`, `light.html`, `dark.html`, `brand.html`,
  `brand-light.html`, `brand-dark.html`) and trace-theme one per scheme
  (`index.html`, `light.html`, `dark.html`); the exported pages' links name
  each other's files, where the server links with `?theme=` (and theming
  also `?palette=`). The snapshot pages drop
  "Reload for the next minute". With `-now` and `-utc` an export is the
  same bytes on every run, which each recipe's `TestExport` checks.
  variants' `-out` works the same way and writes every page once per
  scheme and palette (`line.html`, `line-dark.html`,
  `line-trace-light.html`, …) from one clock read, a live card as one
  frame with a note that it is live when served.
- `examples/python/` and `examples/node/`: Level 3 servers on each
  language's standard library, with the same URLs, tested by `unittest`
  and `node --test` (see "Testing standards").
- `spec/hpcheck/`: the conformance checker in standard-library Python
  (universal checks, fixture assertions, live server checks), with its own
  `unittest` suite that mutates valid charts to prove each check fails.
- `docs/`: `snippets_test.go` and `config_test.go` check the documentation's
  samples (see "Testing standards").

## Public API (package plot)

```go
type Chart struct {
    ID          string  // DOM id; unique on the page, stable for live updates. Default: see below.
    Title       string  // accessible name (<title>); shown visibly only if ShowTitle or Standalone
    Description string  // accessible description (<desc>); auto-generated summary if empty
    Width, Height float64 // default 640 × 320; minimum 50 each (smaller → error); a horizontal chart's and a Funnel's
                        // default Height follows from its number of rows (W6, see "Layout")
    FontSize    float64 // default 12
    TypeSizes   TypeSizes // per-role text sizes; a zero field means FontSize (see "Layout")
    MinMargins  Margins // least distances from the edges to the plot, each in [0, 16383] (W15, see "Small multiples")
    X, Y        Axis
    Marks       []Mark
    Stack       bool    // stack Bars (and Areas) instead of grouping/overlapping
    Horizontal  bool    // exchange the axes' places, not their roles (W6): categories down the left, values along the
                        // bottom; Bar, Box, Bullet, Diverging, Dot and Dumbbell over Categories, with any annotation but Shape (see "Output structure")
    Legend      LegendMode // LegendAuto (default: shown for ≥2 series, and for what else needs a key: Cells, ranges and targets, Units whose icon is not 1), LegendShow, LegendHide
    Animate     bool    // add the "hp-anim" class so CSS transitions animate morph updates
    Class       string  // author classes on the root <svg>, after hp and hp-anim; hp and hp-* are errors (see "Output structure")
    ShowTitle   bool    // draw Title as visible text at the top-left
    Standalone  bool    // self-contained file: embed <style>, draw a background, imply ShowTitle
    Theme       *Theme  // used only when Standalone; nil means DefaultTheme()
    Location    *time.Location // time axis zone; nil = UTC
    BarWidth    float64 // max bar thickness in px; default 24
    BarRadius   float64 // corner radius of a bar's data end in px; 0 = default 4, negative (SquareCorners) = square
    DirectLabels DirectLabelMode // DirectLabelsAuto (default), DirectLabelsHide
    Bubble      BubbleScale // the size scale shared by every Dot with Size (W4); ignored without one
    EqualScale  bool    // one x unit spans as many px as one y unit; needs X.Domain, Y.Domain and Floats x (see "Layout")
    NoEmptyText bool    // leave out the "No data" message (text.hp-empty) of a chart with no data; the description keeps "No data."
    KeyOrder    string  // keyboard order in hover mode xy: "" or "x" left to right, "y" bottom to top, "y-desc" top to
                        // bottom (written as the metadata's "ko"); ignored in modes x and band; any other value is an error
}

type BubbleScale struct {   // the bubble scale shared by every Dot with Size (W4)
    Label  string               // names the size in values, titles, the table and the description; "Size" when empty
    Unit   string               // appended to formatted sizes, as Y.Unit is to y values
    Format func(float64) string // size formatter; nil = the compact value format (`1.2K`)
    Max    float64              // the size drawn at Radius; 0 = the largest drawn size (fix it for live charts)
    Radius float64              // px of a bubble of size Max; 0 = 20, otherwise in [1, 1000]
}

type TypeSizes struct {     // font size of each kind of chart text, in px; a zero field means Chart.FontSize
    Tick        float64      // tick labels on both axes (text.hp-tick)
    AxisLabel   float64      // axis titles (hp-xlabel, hp-ylabel)
    RuleLabel   float64      // RuleY labels and RuleX/SpanX/SpanY labels (hp-rule-label)
    DotLabel    float64      // labels on data points and bars: hp-dot-label, and waterfall value labels
    DirectLabel float64      // series names at line ends (hp-direct)
    Legend      float64      // legend labels (hp-legend-label)
}
const SquareCorners = -1    // as Chart.BarRadius: bars with square corners

type Axis struct {
    Label  string                 // axis title. Y label is drawn horizontally above the plot, top-left.
    Unit   string                 // appended to tooltip/table values, e.g. " ms" (not to ticks); shortened past 32 runes there
    Ticks  int                    // approximate tick count; 0 = auto from length (Y: h/50, X: w/90)
    Format func(float64) string   // numeric tick + value formatter; nil = scale.TickFormat for ticks, smart format for values
    TimeFormat func(time.Time) string // time tick formatter only; nil = scale.Time.TickFormatFor (12-hour, "6 AM")
    TimeValueFormat func(time.Time) string // full time label (tooltips, table, description); nil = scale.Time.FormatterFor
    CategoryFormat func(string) string // X band only: a category's tick label ("" = none); ids, row keys, tooltips, titles, table
                                  // and description keep the category; called once per category per render; nil = the category
    KeepTick func(string) bool    // X band only: the categories whose tick labels survive thinning (see "Layout"); passed the
                                  // category, not its label; called once per category per render; nil = none
    WrapLabels bool               // X band only: labels that collide wrap in two lines (after a space or an en dash) or stagger
                                  // on two rows before truncating (see "Layout"); keeps the second row whenever set
    Categories Categories         // X band only: the categories and their order; values in others are not drawn (W15, see
                                  // "Small multiples"). Y ignores it
    Domain [2]float64             // fixed numeric domain; used when Domain[0] != Domain[1]
    TimeDomain [2]time.Time       // fixed time domain; used when both are non-zero
    Zero   bool                   // always include 0 (bars and areas always do)
    Log    bool                   // base-10 log scale (W12, see "Log axes"): Y with Line, Dot, Dumbbell, Box and Candle, X with Floats and Line, Area
                                  // and Dot; values at or below zero are missing and counted in the description; not with Zero
    Hide   bool                   // hide labels (gridlines stay)
    NoGrid bool                   // Y only: hide the horizontal gridlines; in a Radar, Y's are the rings and X's the spokes
    NoLine bool                   // X only: hide the axis line (line.hp-baseline)
}

func (c *Chart) Render() ([]byte, error)
func (c *Chart) WriteTo(w io.Writer) (int64, error)     // io.WriterTo
func (c *Chart) HTML() (template.HTML, error)           // for html/template
func (c *Chart) Component() Component                    // satisfies templ.Component structurally:
//   type Component interface{ Render(ctx context.Context, w io.Writer) error }  (no templ import!)
func (c *Chart) Table() (template.HTML, error)          // accessible <table> equivalent of the data
func Stylesheet() string                                 // DefaultTheme().CSS()
type Palette struct { Surface, Text, TextMuted, Grid, Axis string; Series [8]string
    Sequential [7]string }   // the cells' ramp, --hp-seq-1 … 7, from near the surface to far from it; "" falls back to the default's step; CSS works out the ink of each step, --hp-on-seq-1 … 7
type Theme struct { Light, Dark Palette }
func DefaultTheme() Theme; func (t Theme) CSS() string
func TraceTheme() Theme                                  // opt-in branded palette (see "Trace theme")
type Sparkline struct { Values []float64; Width, Height float64; Label string; Area bool; Unit string; Format func(float64) string; Class string }
func (s Sparkline) Render() ([]byte, error)
func (s Sparkline) WriteTo(w io.Writer) (int64, error)  // io.WriterTo
func (s Sparkline) HTML() (template.HTML, error)        // for html/template, so callers never cast
func (s Sparkline) Component() Component
var ErrTooManySeries error  // >8 series: fold into "Other" or use small multiples (Align)

type Margins struct { Top, Right, Bottom, Left float64 }
type Share int  // ShareXY (default), ShareX, ShareY, ShareNone
func Align(charts []Chart, share Share) ([]Chart, error)  // small multiples (W15, see "Small multiples")

type Mark interface{ /* sealed */ }    // Line, Area, Bar, Dot, Waterfall, Box, Candle, Cells, Bins, Pie, Funnel, Treemap, Bullet, Gauge, Heatmap, Radar, Units, Dumbbell, Diverging, RuleY, RuleX, SpanX, SpanY, Shape, or pointers to them
type Line struct { Name string; X Values; Y []float64; Curve Curve; Slot int; Points bool
    PointRadius float64      // px of the Points dots; 0 = 4, otherwise in [0.5, 100]; validated without Points too
    Class string
    EndRadius float64        // px of the end dot; 0 = 4, otherwise in [0.5, 100]; no effect with Points (no end dot)
    EndLabels bool }         // the name and the value beside the first and the last point, over Categories: a slope chart (W11)
type Area struct { Name string; X Values; Y []float64; Curve Curve; Slot int; Class string; Base []float64
    EndRadius float64 }      // as Line's
type Bar struct { Name string; X Categories; Y []float64; Slot int; Class string
    Keys []string }          // one entry per bar: the author's key ("" none), as data-hp-key on its path and as its
                             // series' entry key in its row (hover mode band or x), which a select sends as hp-key
type Dot struct {            // one point per value: a scatter plot, or with Size a bubble chart (W4)
    Name   string
    X      Values
    Y      []float64
    Slot   int
    Class  string
    Labels []string
    LabelFormat func(i int, label string) string // the drawn text of a label that is not "" ("" = none); tooltips,
                             // titles and the table keep Labels; nothing else changes (see "Visual spec", Dot labels)
    ValueFormat func(i int, v float64) string // the value text of plotted point i (y v) in its tooltip entry,
                             // <title> and table cell, in place of Y.Format+Y.Unit; "" = no value (see "Output
                             // structure", hover metadata); a bubble's y part only; axes and the description keep Y.Format
    XFormat func(i int, x string) string // the x text of plotted point i (given hyperplot's x text) in its mode xy
                             // row heading and its <title>; "" = no x (a labelled point reads its label alone); mode x and
                             // band headings, the table, row keys and ids keep the x (see "Output structure", hover metadata)
    OmitMissing bool         // leave the series out of tooltip rows (modes x and band, and Horizontal) where it has no plotted point,
                             // rather than list "–"; the table, legend, description and titles are unchanged
    Above  bool              // draw the series over the axes and rules, in g.hp-marks.hp-above (a zero line's
                             // goal markers); its group, tooltips, keyboard reading and table are unchanged
    Size   []float64         // one size per point, drawn as the area on Chart.Bubble's scale; nil = plain dots;
                             // a missing or negative size leaves the point out; drawn in data order (large first)
    Radius float64           // px of every plain dot; 0 = 4, otherwise in [0.5, 100]; ignored (still validated)
                             // for a sized Dot, whose radius is Chart.Bubble's
    LabelsAvoidLines bool    // move Labels off series lines, area edges, RuleX and RuleY lines, and onto their
                             // dot's side of rule lines, where a free position allows; never drops or adds a
                             // label (see "Visual spec", Dot labels)
    Classes []string         // one entry per point: author classes for that point's circle and drawn label
                             // ("" none), validated as Class; nil = none (see "Output structure", point classes)
    Keys   []string          // one entry per point: the author's key for it ("" none), written as data-hp-key on
                             // its circle and, in hover mode xy, as its row's "p", or in modes x and band, and with Horizontal, as its
                             // series' entry key in the row of its x (shared by repeats at that x, or none when two
                             // differ), which a select sends as hp-key
    Symbol string            // every dot as "square", "x", "triangle", "triangle-down" or "diamond", with the legend
                             // and tooltip keys; "" and "circle" = circles; not with Size (see "Visual spec", Dot symbols)
    Symbols []string         // one entry per point: that point's symbol, "" = Symbol, "circle" = a circle; nil = none
}
type Waterfall struct {      // a running total as floating bars (W2); the chart's only data mark
    Name   string
    X      Categories        // the steps, in order, each at most once
    Y      []float64         // the change at each step; missing skips the step (the total carries over)
    Totals []bool            // optional, one per step: drawn from zero to the running total; a valid Y
                             // there is added first (an opening balance), a missing one is a pure subtotal
    Slot   int
    Class  string
    Keys   []string          // one entry per step, as Bar's: on each drawn step (totals included); a skipped step has none
    Headings []string        // one entry per step: the author's heading for its band's hover row ("" the category),
                             // in place of the category; titles, table, ids and row keys keep the category (v0.19.0)
}
type Box struct {            // a box-and-whisker summary per category (W3); several Box marks group side by side
    Name    string
    X       Categories       // each at most once
    Samples [][]float64      // observations per category; missing values ignored; quartiles by R type 7
                             // (NumPy's and d3's default); not modified
    Stats   []BoxStats       // precomputed summaries instead; exactly one of Samples and Stats; no outliers or counts
    MinMax  bool             // whiskers to the extremes, no outliers; default Tukey 1.5 IQR, beyond drawn as outliers
    Slot    int
    Class   string
}
type BoxStats struct{ Low, Q1, Median, Q3, High float64 } // one with a missing field, or out of order, is not drawn
type Candle struct {         // one candlestick per x (W3): wick Low–High, body Open–Close; at most one per chart
    Name                   string
    X                      Values    // Times, Floats or Categories; each at most once
    Open, High, Low, Close []float64
    Slot                   int
    Class                  string
}
type Cells struct {          // binned positions on a grid of square cells (W10, ADR 0008): a shot map's counts or rates
    Name       string
    X0, Y0     float64           // the grid's lower-left corner, data units
    Size       float64           // a cell's width and height, data units; finite, > 0
    Cols       int               // cells per row, ≥ 1
    Values     []float64         // row-major, bottom row first; a whole number of rows, ≤ 2,000 cells; missing = not drawn
    Thresholds []float64         // 1 to 6 edges, strictly ascending: 2 to 7 steps; an edge starts the step above it
    Format     func(float64) string // a value's and a threshold's text; nil = a plain number (not Y.Format)
    Headings   []string          // optional, one per value: a cell's heading instead of its x and y ranges
    Texts      []string          // optional, one per value: a cell's value text instead of Format's
    Slot       int
    Class      string
}
func BinXY(xs, ys []float64, x0, y0, size float64, cols, rows int) []float64 // counts per cell (NaN when empty) for Cells; nil on bad arguments
func Ratio(num, den []float64, minDen float64) []float64                    // num/den per cell; NaN where den is missing, 0 or below minDen
func NiceThresholds(values []float64, n int) []float64                      // n−1 round edges (1, 2, 2.5, 5 × 10^k) over the values; nil if it cannot
type Bins struct {           // one bar per interval of a linear or time x axis (W14): a histogram, counts per time bucket
    Name  string
    Edges Values             // Floats or Times: the intervals' ends, strictly increasing, evenly spaced, one more than Y
    Y     []float64          // one value per interval; missing = no bar, and its row reads "–"
    Slot  int
    Class string
}
func BinEdges(values []float64, n int) Floats              // about n even intervals, 1, 2 or 5 × 10^k wide, over the values; nil without one
func BinCounts(values []float64, edges Floats) []float64   // values per [edge i, edge i+1), the last interval closed; nil under two edges
type RuleY struct { Y float64; Label string }
type RuleX struct {          // vertical rules (W13): deploys, incidents, period ends; an annotation, not a series
    X      Values            // the chart's x kind: Times, Floats, or Categories (drawn at the band centre)
    Labels []string          // optional, one per value ("" for none), at the top of the plot where they fit
    Class  string            // author classes on each rule's line, not on its label
}
type SpanX struct {          // shaded x ranges From[i] to To[i] (W13): maintenance windows, power plays
    From, To Values          // the chart's x kind, the same length; on Categories whole bands, From's through To's
    Labels   []string        // optional, one per range ("" for none), inside the span's left edge where it fits
    Class    string          // author classes on each span's path, not on its label
    Height   float64         // px up from the plot floor (a floor band); 0 = the full plot height
}
type SpanY struct {          // a shaded y range across the plot (W13): a target zone
    From, To float64
    Label    string          // optional, at the right end, as a RuleY's
    Class    string
}
type Shape struct {          // lines, arcs, circles and rectangles in data units under the data: a rink's markings; an annotation
    Figures []Figure         // one path.hp-shape.hp-xa per Shape, a subpath per drawn figure
    Fill    bool             // a faint wash (hp-shape-fill) instead of outlines
    Class   string           // author classes on the path (a rink's red, blue, crease…)
    Label   string           // a sentence the generated description adds ("Drawn over an NHL rink."); not drawn
    Over    bool             // drawn over the data, in g.hp-overlay (a rink's lines over opaque cells)
}
type Figure struct{ /* opaque; the zero Figure draws nothing */ }
func ShapeLine(x0, y0, x1, y1 float64) Figure
func ShapeCircle(cx, cy, r float64) Figure            // r > 0
func ShapeArc(cx, cy, r, from, to float64) Figure     // counter-clockwise (y up) from `from` to `to` degrees, 0 = +x; to > from; ≥ 360 = the circle
func ShapeRect(x0, y0, x1, y1, r float64) Figure      // corners in either order, corner radius r ≥ 0 held to half a side
type Curve int        // CurveLinear (default), CurveMonotone, CurveStep
type LegendMode int   // LegendAuto (default), LegendShow, LegendHide
type Pie struct {            // the parts of a whole, clockwise from 12 o'clock (W5); drawn alone
    Name     string            // what the sizes measure, "Spend"; names every value
    X        Categories        // one per slice, each at most once; at most 6, Other included
    Y        []float64         // sizes; NaN, ±Inf, beyond ±1e300 and below 0 = missing
    Slots    []int             // pins, parallel to X; 0 = the lowest free slot; nil = none
    Other    string            // the category that is the rest: drawn last, in neutral ink; "" = none
    Hole     float64           // inner radius as a fraction of the outer, 0 (a pie) to 0.9
    NoLabels bool              // no labels beside the slices; at most 3 slices, Other included
    Class    string
}
func Fold(x Categories, y []float64, keep int, other string) (Categories, []float64) // the keep largest in x's order, then other with the sum of the rest, always
type Funnel struct {         // the stages of a process as centred horizontal bars, top to bottom (W6); drawn alone
    Name  string               // what the values count, "Signups"
    X     Categories           // the stages in order, each at most once; at most 12 is the advice, not a rule
    Y     []float64            // NaN, ±Inf, beyond ±1e300 and below 0 = missing
    Slot  int
    Class string
}
type Treemap struct {        // the parts of a whole as tiles; several marks are groups (W9); alone, or beside other Treemaps
    Name  string               // the group; required, and distinct, when the chart has several; alone, stands in for Y.Label
    X     Categories           // leaf names, each at most once in the mark; at most 500 in the chart
    Y     []float64            // sizes; NaN, ±Inf, beyond ±1e300 and below 0 = missing
    Slot  int                  // the group's color slot; 0 = the lowest free one
    Class string
}                            // Y.Label names the sizes, X.Label ("Item") heads the leaves' names
type Range struct { To float64; Label string } // a qualitative range of a Bullet or a Gauge (W7): from the To before it, up to and including its own
type Bullet struct {         // one measure per category against a target, over ranges (W7); at most one, with annotations only
    Name   string
    X      Categories        // each at most once
    Y      []float64         // NaN, ±Inf and beyond ±1e300 = missing: no bar, its target stays
    Target []float64         // nil = no targets; NaN = none for that category
    Ranges []Range           // To strictly ascending, at most 5; the first starts where the axis does
    Slot   int
    Class  string
}
type Gauge struct {          // one value on a scale over half a circle (W7); drawn alone
    Name     string          // "" takes Y.Label
    Value    float64         // NaN = missing: the scale, the target and "–"
    Min, Max float64         // the ends of the scale, Min < Max
    Ranges   []Range         // each To above Min and at most Max
    Target   float64         // NaN = none; the zero value is a target of 0, as Value's is a value of 0
    Slot     int
    Class    string
}                            // of Chart.Y only Format, Unit and Label apply
type Heatmap struct {        // a grid of cells over two sets of categories, coloured by steps (W10); alone in its chart
    Name       string        // what the values measure; "" = Y.Label
    X, Rows    Categories    // the column and the row of each value, in the order they first appear; no empty names, no cell twice, at most 2,000 cells
    Y          []float64     // NaN, ±Inf and beyond ±1e300 = missing, as is a cell not listed
    Thresholds []float64     // 1 to 6 ascending edges, as Cells'; nil = five round steps over the values or Y.Domain
    ShowValues bool          // print the values in the cells, all or none
}
type Radar struct {          // one series as an outline over spokes (W8); alone, or beside other Radars, at most 5
    Name  string
    X     Categories         // the spokes it has values for, each at most once; 3 to 12 in the chart, in the order they first appear across the marks
    Y     []float64          // NaN, ±Inf, beyond ±1e300 and below the center = missing
    Slot  int
    Fill  bool               // a 10% wash inside the outline
    Class string
}                            // Y.Domain fixes the center and the rim; without it 0 and a round number
type Icon int                // IconDot (default), IconSquare, IconPerson
type Units struct {          // counts as rows of icons, one row per category (W8); alone, or beside other Units, at most 8
    Name  string
    X     Categories         // each at most once in the mark
    Y     []float64          // NaN, ±Inf, beyond ±1e300 and below 0 = missing
    Per   float64            // what one icon stands for; 0 = 1; the same in every Units of the chart
    Icon  Icon               // the same too
    Slot  int
    Class string
}
type Dumbbell struct {       // one measurement of a dumbbell chart (W11): 2 to 8 over the same categories, with annotations only
    Name   string
    X      Categories        // each at most once; the same, in the same order, in every Dumbbell
    Y      []float64         // NaN, ±Inf and beyond ±1e300 = missing: no dot
    Slot   int
    Class  string
    Symbol string            // Dot.Symbol's names; "" = the first of circle, diamond, square, triangle, triangle-down and x no other mark has
}
type Diverging struct {      // one level of a diverging stacked bar chart (W11): 2 to 8, most negative first, with annotations only
    Name    string
    X       Categories       // as Dumbbell's
    Y       []float64        // magnitudes; NaN, ±Inf, beyond ±1e300 and below 0 = missing
    Slot    int              // 0 = in level order, the neutral level's after all others'
    Neutral bool             // required on the middle one of an odd count, an error elsewhere: centered on the line, in neutral ink
    Class   string
}
type DirectLabelMode int // DirectLabelsAuto (default: the rules under "Visual spec"), DirectLabelsHide
type Values interface{ Len() int /* sealed */ } // Floats, Times, Categories
type Floats []float64; type Times []time.Time; type Categories []string
func Map[T, V any](data []T, fn func(T) V) []V  // row-oriented records → a column
type Component interface{ Render(ctx context.Context, w io.Writer) error }
```

`Render` returns errors, never panics, for: mismatched X/Y lengths (also `Area.Base`
and `Dot.Labels` against `Y`, `Waterfall.Totals` against `X`, a non-nil `Dot.Size`
against `X` (`hyperplot: mark 0 (Dot "eu-west"): Size has 11 values but X has
12`), and a nil `X` with values), X kinds mixed across marks,
a `Bar` with an empty `X`, a `Bar` or `Waterfall` with a repeated category (it would
need two ids), a `Waterfall` beside another data mark or a second `Waterfall` (only the
annotations `RuleY`, `RuleX`, `SpanX` and `SpanY` may join it; an empty `Waterfall`, or one whose every `Y` is missing, totals
included, draws "No data": a subtotal of no data is not data), a `Box`
with both `Samples` and `Stats`, or neither while it has categories (an
empty `Box` draws "No data"), or with either not matching `X` in length,
a `Box` with a repeated category, a `Candle` whose `Open`,
`High`, `Low` or `Close` does not match `X` in length or whose `X` repeats
a value, a second `Candle` (a chart holds at most one), a `Box` beside a
data mark other than `Box`, or a `Candle` beside one other than `Line`
(only annotations and, for a candle, lines may join them; the error names
both marks by index and name), a `Bins` whose `Edges` are `Categories`,
are not one more than `Y`, hold a missing value, do not increase or are
not evenly spaced (`hyperplot: mark 0 (Bins "b"): Edges must be evenly
spaced (interval 1 is 23h0m0s wide, interval 0 is 24h0m0s)`; no edge or
one, with no `Y`, is an empty series), a second `Bins` with other edges, a
`Bins` beside a data mark other than `Line`, `Area`, `Dot` and `Bins`, an annotation whose x values are not
the chart's x kind (`hyperplot: mark 3 (RuleX): X holds Times, but the
chart's x values are Categories`), a `RuleX` whose `Labels`, or a `SpanX`
whose `To` or `Labels`, does not match its `X` or `From` in length
(`hyperplot: mark 4 (SpanX): To has 2 values but From has 3`), a
`SpanX` whose `To` holds another kind than its `From`, a time in an
annotation outside years 1 to 9999 (as for `Times`), a slot
outside 0–8 or two series pinned to the same slot, an unknown `Curve`, a nil mark,
a `Class` with an invalid, reserved or over-long name (see below), a
`Shape` on a chart whose x values are `Times` or `Categories`
(`hyperplot: mark 2 (Shape): a Shape needs Floats x values, but the
chart's x values are Times`), a `Cells` whose grid is malformed (a
`Size` that is not finite and positive, `Cols` under 1, `Values` not a
whole number of rows or over 2,000 cells, a non-finite corner or far
edge, `Thresholds` not 1 to 6 finite ascending edges, `Headings` or
`Texts` not matching `Values` in length: `hyperplot: mark 0 (Cells
"h"): Size 0 must be finite and positive`), a fixed `X.Domain` edge that
cuts through a column of cells (it must sit on a grid line), a second
`Cells` (`a chart holds at most one Cells`) or a `Cells` beside a data
mark other than `Dot` (`Cells share a chart only with dots and
annotations`), or on `Times` or `Categories` x, `EqualScale` without both `X.Domain` and
`Y.Domain` (`hyperplot: EqualScale needs X.Domain and Y.Domain`) or on
such a chart (`hyperplot: EqualScale needs Floats x values, but the
chart's x values are Categories`), what an axis with `Log` cannot take
(marks, options and domains, listed under "Log axes"),
a `Pie` (W5) beside any other mark or annotation (`hyperplot: mark 1
(RuleY) cannot share a chart with mark 0 (Pie "Spend"): a Pie is drawn
alone`), whose `Y` or `Slots` does not match `X` in length, with a
repeated category, a `Slots` entry outside 0–8 or pinned twice, a `Hole`
outside [0, 0.9], an `Other` that is not a category, more than 6 slices
(also wrapping `ErrTooManySeries`; `Fold` makes them fit), `NoLabels`
with more than 3, or a `Height` too small for one column of all its
labels (a rule on the count and the font size, never on the sizes),
with `Horizontal` (W6) a mark that has no horizontal form (`hyperplot:
mark 0 (Line "p50"): a Horizontal chart cannot draw a Line; it draws Bar,
Box, Bullet, Diverging, Dot, Dumbbell, Funnel and Units`; so too `Area`, `Bins`, `Waterfall`, `Candle`,
`Cells`, `Pie`, `Treemap`, `Gauge`, `Heatmap`, `Radar` and `Shape`) or a mark, `RuleX` or `SpanX` over anything
but categories (`a Horizontal chart needs Categories x values`, by the
column's type, so an empty live chart fails or passes as a full one
does), a `Funnel` (W6) beside any other mark or annotation, whose `X` and
`Y` differ in length, with a repeated stage, a `Slot` outside 0–8, or
with `Y.Log`,
a `Treemap` (W9) beside any mark that is not one (`hyperplot: mark 1
(RuleY) cannot share a chart with mark 0 (Treemap "Cloud"): a Treemap
shares one only with other Treemaps`), whose `Y` does not match `X` in
length, with a repeated leaf, a `Slot` outside 0–8 or pinned twice, or,
among several, without a `Name` or with another's, and more than 500
leaves in all,
a `Bullet` (W7) beside another data mark, whose `Y` or `Target` does not
match `X` in length, with a repeated category or with `Y.Log`, a `Gauge`
(W7) beside any other mark or annotation, or whose `Min` or `Max` is not
finite or whose `Min` is not below its `Max`, and in either, more than 5
`Ranges`, a range whose `To` is not finite or not above the one before it
(`hyperplot: mark 0 (Bullet "Revenue"): range 2 ends at 150, not above
range 1's 225`: ranges touch by construction, and cannot overlap), and in
a `Gauge` one that ends outside its scale,
a `Heatmap` (W10) beside any other mark or annotation (`hyperplot: mark 1
(RuleY) cannot share a chart with mark 0 (Heatmap "p95"): a Heatmap is
drawn alone`), whose `X` or `Rows` does not match `Y` in length, with an
empty column or row name (`X[3] is empty; each column needs a name`), a
cell given twice, `Thresholds` that are more than 6, not finite or not
ascending, or more than 2,000 cells (rows times columns, listed or not),
a `Radar` or a `Units` (W8) beside a mark of another kind (`hyperplot: mark
1 (RuleY) cannot share a chart with mark 0 (Radar "2026"): Radars share one
only with other Radars`), whose `X` and `Y` differ in length, with a
category given twice or a `Slot` outside 0–8 or pinned twice; `Radar`s over
one, two or more than 12 spokes (`hyperplot: the chart has 2 spokes; a
radar needs 3 to 12`; none is "No data", as before a live chart's first
value), more than 5 of them (wrapping `ErrTooManySeries`) or a log Y; and a
`Units` whose `Per` is negative or not finite, whose `Icon` is none of the
three, or whose `Per` or `Icon` is not the first's,
`Dumbbell`s or `Diverging`s (W11) beside another kind of data mark, fewer
than two of them, with categories that repeat or differ from the first's
(`hyperplot: mark 1 (Dumbbell "2025"): X differs from mark 0's; Dumbbell
marks share their categories`), a `Dumbbell.Symbol` that is no symbol's
name, an odd number of `Diverging`s whose middle one is not `Neutral`, or
`Neutral` on any other (`hyperplot: mark 2 (Diverging "Neutral"): Neutral
is set on a mark that is not the middle one`), `Diverging`s with `Y.Log`,
`EndLabels` on a `Line` over anything but categories,
more than 8 series (wrapping `ErrTooManySeries`), a non-finite fixed `Domain`, a
time in `Times` or a used `TimeDomain` outside years 1 to 9999 in UTC (its row key
or `data-hp-x` end could not be an RFC 3339 time value, spec.md §1.1, nor parsed
back by `hx.Selection.Time` or Python's `datetime`), and
sizes out of range: `Width`/`Height` in [50, 32768], `FontSize` in [4, 96],
`BarWidth` in (0, 32768] (0 means the default everywhere), a non-zero
`TypeSizes` field that is not finite or outside `FontSize`'s range [4, 96]
(the message names the field, in `FontSize`'s style: `hyperplot:
TypeSizes.Tick 2 is out of range [4, 96]`), a `BarRadius` that is NaN,
±Inf or a positive value above 96 (any finite negative value is
`SquareCorners`), an unknown `DirectLabels` mode, a `SpanX` whose
`Height` is negative, NaN or ±Inf (named by index and name like the other
mark errors; `Height` is configuration, not data, so a non-finite one is
an error rather than missing), and (W4) a `Bubble.Max` that is negative,
NaN or ±Inf (`hyperplot: Bubble.Max -3 is not a positive finite number`;
0 means automatic) or a non-zero `Bubble.Radius` outside [1, 1000], NaN
and ±Inf included (`hyperplot: Bubble.Radius 900 is out of range (1 to
1000)`), and a non-zero `Dot.Radius`, `Line.PointRadius`,
`Line.EndRadius` or `Area.EndRadius` outside [0.5, 100], NaN and ±Inf
included, named by index and name in `Bubble.Radius`'s shape
(`hyperplot: mark 2 (Dot "Goals"): Radius 200 is out of range (0.5 to
100)`, `hyperplot: mark 0 (Line "Shots"): EndRadius NaN is out of range
(0.5 to 100)`), and checked where the field has no effect too (a sized
`Dot`, `EndRadius` on a `Line` with `Points`, `PointRadius` on one
without), as `Chart.Bubble` is, a `Dot.Symbol` or an entry of
`Dot.Symbols` that is no symbol's name, whether or not its point is drawn
(`hyperplot: mark 0 (Dot "Shots"): Symbols[3] "star" is not a symbol
(circle, square, x, triangle, triangle-down, diamond)`), and either one,
even `"circle"`, on a `Dot` with `Size` (`Symbol and Symbols cannot be
combined with Size (a bubble is a circle)`). An explicit `ID` may
contain only ASCII letters, digits, `-`, `_`, `:` and `.`, because it is used in
`url(#…)` references. Validation messages name the mark by index and name.
Data values never cause an error: NaN, ±Inf and values beyond ±1e300 are
missing (a missing waterfall change skips its step), so one bad value in a
live feed cannot turn a chart into an error; errors are for structure
(lengths, repeats, configuration, counts), as ADR 0007's plan (§4.13)
keeps for every new mark. Values that cannot be drawn are missing too,
and the description counts the ones out of order: a `BoxStats` with a
missing field (no data, not counted) or whose fields are not in order
(`Low ≤ Q1 ≤ Median ≤ Q3 ≤ High`; counted), and a candle whose high is
below its open or close, or whose low is above them (counted; a candle
with a missing price is simply missing). An annotation range whose end
is missing or non-finite, or whose `To` comes before its `From`, is not
drawn and not counted (W13). A bubble's size that is missing or negative
makes its point missing, exactly as a missing y does: no circle, no `pts`
entry, no payload row and no table row (W4). A pie's size that is
missing or negative keeps its row, which reads `"–"`, and its legend
entry, draws no slice, and is counted (W5), and so does a funnel's stage
(W6); a treemap leaf's keeps its row and is counted too (W9), and a
heatmap's cell, whether missing or not listed, keeps its place, drawn
hollow (W10). A radar's outline breaks at a missing value, and a unit
chart's row is empty there (W8); both read `"–"`, and a value that a series
of the chart was not given is missing too. So does a
bullet's category without a value, which keeps its ranges and its target,
and a gauge without one (W7). A value or a target past the last range, or
past a gauge's scale, is data and never an error. A `Dumbbell`'s missing
value draws no dot, and its category no line unless two others are there;
a `Diverging`'s, which a value below 0 is too, draws no segment and is
counted (W11). `Horizontal`
on a `Funnel` or `Units`, which always are, is ignored. A `Chart` field that
does not apply to a mark is ignored, not an error: `Stack` and the grouping of `BarWidth` on a
`Waterfall`, whose steps take a single bar's width (at most `BarWidth`),
and `Stack` on `Box` and `Candle`. `BarWidth` still caps a box, as it caps
a waterfall step and a candle's body, but not a `Bins`, whose bars fill
their intervals. `BarRadius` shapes `Bar` marks only
(waterfall steps, boxes, candles, bins and legend keys keep their shapes), and
`DirectLabels` matters only where direct labels could be drawn.
`Chart.Bubble` without a sized `Dot` is ignored, though its `Max` and
`Radius` are still validated, so a live chart keeps its scale while its
data is empty (W4). Sized and plain dots may mix in
one chart, and in one with lines or bars.
A category's bytes that are not valid UTF-8 each become U+FFFD before
anything else sees them (copying, never modifying, the caller's slice), so
categories are told apart, keyed and checked for repeats by the text the
metadata and the client carry: `"a\xff"` and `"a\xfe"` are one category (a
`Bar` listing both is a repeated category). Before, they passed as two and
wrote two rows with the same key, which spec.md §4.3 forbids. Series names
get the same treatment (and are then compared, keyed and written as that
text): a series named `"a\xff"` was keyed from its raw bytes while
`data-hp-series`, the JSON and a select's `hp-series` carried `a` + U+FFFD,
so its id disagreed with the spec's derivation and a handler matching
`hp-series` against its names never found it (`TestSeriesNamesInvalidUTF8`).

Unnamed series are shown as "Series N" (N = position among data marks, from 1) in
the legend, tooltips, table, description and `data-hp-series`. Theme color values
are sanitized in `CSS()`: only characters CSS colors need survive, so a theme can
never break out of its declaration, and a value must be shaped like a color (#hex
of 3/4/6/8 digits, one keyword, or a call of the color functions, `var`, `calc`,
`min`, `max` or `clamp`, nested only within that list). Anything else, notably
`url()` and `image-set()`, which would make every viewer fetch a URL, is replaced
by the default theme's value for that token.

`Class` (on every data mark and on `Sparkline`) gives a series **author
classes**: CSS class names a page's own stylesheet uses to colour that
series instead of through its slot (spec.md §3.3, §3.4; the recipe is under
"CSS" below). It is split on ASCII spaces, empty names are dropped and the
rest rejoined with single spaces, so the output is deterministic; a value
that is empty after this means no class, and the output is byte for byte
what it is without the field. Each name must match
`^[A-Za-z][A-Za-z0-9_-]*$` and be at most 64 bytes, and `hp` (in any case)
and any name whose lower-case form starts with `hp-` are reserved (spec.md
§9.1: an `hp-s3` would give the group two slots, and quirks-mode pages
match classes case-insensitively). The errors name the mark in the usual
way: `hyperplot: mark 1 (Line "Toronto"): Class "pd-team tor!" has an
invalid name "tor!": use ASCII letters, digits, '-' and '_', starting with
a letter`, `… Class name "hp-s3" is reserved (hp and hp-* are hyperplot's)`
and `… Class name "…" is longer than 64 bytes`; a sparkline's read
`hyperplot: Sparkline Class name "hp-x" is reserved (hp and hp-* are
hyperplot's)`. `Class` is styling, so it is not part of the default id
below, and a series keeps its slot: the hover payload and the tooltip
keys still identify a series by slot.

`RuleX`, `SpanX` and `SpanY` take `Class` too (W13), with the same
normalising, names, limits and errors (`hyperplot: mark 2 (SpanX): Class
name "hp-x" is reserved (hp and hp-* are hyperplot's)`), through the same
`authorClass` and `className` in build.go. It is per mark, not per range:
two team colours are two `SpanX` marks. It goes after the `hp-*` classes
on each rule's `line` and each span's `path` that mark draws
(`hp-span hp-xa pp-edm`), never on an annotation's label, which stays
muted like a series' labels. It is not part of the annotation id key, and
an empty `Class` changes no byte. The client needs nothing for it:
tooltips never show annotations. `Shape` takes `Class` the same way, on
its one path (`hp-shape hp-xa red`), and with it a page colours each
group of a rink's markings (one `Shape` per group).

The default `ID` is `"hp-"` + the first 16 hex digits of the SHA-256 of the
Title, Description, axis labels and every series' kind and name (it was the
Title alone, which gave every untitled chart the same id, and then the 8-hex
FNV-1a of these, which a meet-in-the-middle search inverts in milliseconds: a
user who could name a series found a name that gave their chart a victim
chart's id, and with it the victim's accessible name, description and clip
path; `TestDefaultIDResistsChosenNames`). It does not depend on data, size or
styling (`Class`, `Dot.Radius`, `Dot.LabelFormat`, `Dot.ValueFormat`, `Dot.XFormat`, `Dot.OmitMissing`, `Dot.Above`, `Dot.Classes`, `Dot.Keys`, `Dot.Symbol`, `Dot.Symbols`, `PointRadius`, `EndRadius`, `CategoryFormat`, `KeepTick`, `WrapLabels`, `NoEmptyText` and `KeyOrder` included), so a chart keeps its id across live updates and autosizing. Charts
that agree on all of those inputs (untitled charts of unnamed series, one chart
rendered for two filters, or a user copying another chart's title and names)
still collide, and duplicate ids cross-wire `aria-labelledby`, `clip-path` and
the client's lookup; the `ID` godoc says to set an ID for them, for every live
chart, and whenever the hashed inputs can come from users. Element keys
(series, bars, rows) stay 32-bit FNV-1a (spec.md §4.1): they are scoped to a
chart's own id, so a forced key collision only reaches the `#n` rehash.

`Render` must be safe to call concurrently on different `Chart`s and must not mutate
the `Chart` or its slices.

## Output structure (the DOM contract)

The client extension, the CSS, and the tests all rely on this structure. Change it
only deliberately. The wire-level requirements (what any server must emit)
are in [spec.md §3–4](../spec/spec.md#3-the-chart-document-level-1); this section is
the Go renderer's exact output, which meets Level 3.

```xml
<svg xmlns="http://www.w3.org/2000/svg" id="{ID}" class="hp [hp-anim] [{Class}]"
     viewBox="0 0 W H" width="W" height="H" role="img"
     aria-labelledby="{ID}-title" aria-describedby="{ID}-desc" tabindex="0" data-hp="1"
     data-hp-plot="L T R B" [data-hp-x="{kind} [d0 d1]"] data-hp-y="{linear|log} y0 y1"
     font-family="system-ui, -apple-system, 'Segoe UI', sans-serif" font-size="12">
  <title id="{ID}-title">…</title>
  <desc id="{ID}-desc">…</desc>
  [<style>…theme CSS…</style><rect class="hp-bg" …/>]        (Standalone only)
  [<text class="hp-title" …>]                                (ShowTitle)
  <defs><clipPath id="{ID}-clip"><rect …plot area…/></clipPath></defs>
  <g class="hp-legend" aria-hidden="true">…</g>               (when shown)
  <text class="hp-axis-label hp-ylabel" …>…</text>           (Y.Label)
  <g class="hp-grid" aria-hidden="true"><line …/>…</g>
  <g class="hp-annot" clip-path="url(#{ID}-clip)" aria-hidden="true">  (RuleX, SpanX, SpanY; W13; Shape without Over; left out when it would be empty)
    <path class="hp-shape hp-xa [{Class}]" d="…" fill="none" stroke="currentColor" stroke-opacity="0.3"/>   (Shape: every one first, in mark order; no id)
    <path class="hp-shape hp-shape-fill hp-xa [{Class}]" d="…" fill="currentColor" fill-opacity="0.04"/>   (Shape with Fill)
    <path id="{ID}-a-{annKey}" class="hp-span hp-xa [{Class}]" …/>      (SpanX)
    <path id="{ID}-a-{annKey}" class="hp-span [{Class}]" …/>            (SpanY)
    <line id="{ID}-a-{annKey}" class="hp-rule hp-rule-x hp-xa [{Class}]" …/>  (RuleX)
  </g>
  <rect class="hp-band-hl" visibility="hidden" …/>            (hover mode band, i.e. charts with bars, boxes, a waterfall or candles over categories: hover band highlight)
  <g class="hp-marks" clip-path="url(#{ID}-clip)">
    <g id="{ID}-s-{key}" class="hp-series hp-s{slot} [{Class}]" data-hp-series="{name}">
      <path class="hp-area" …/> <path class="hp-line" …/> <path class="hp-bar" id="{ID}-b-{key}-{catkey}" … [data-hp-key="{point key}"]><title>…</title></path>  (key: Bar.Keys)
      <circle class="hp-dot [{point classes}]" … [data-hp-key="{point key}"]><title>…</title></circle>  (point classes and key: Dot.Classes, Dot.Keys)
      <path class="hp-dot [{point classes}]" d="M cx,cy H cx V cy M x,y L … Z" … data-hp-symbol="{symbol}" [data-hp-key="{point key}"]><title>…</title></path>  (a dot drawn as a symbol: Dot.Symbol, Dot.Symbols; with Dot.Symbol the group above carries data-hp-symbol too, last)
      <circle class="hp-dot hp-bubble [{point classes}]" cx cy r fill-opacity="0.55" … [data-hp-key="{point key}"]><title>…</title></circle>  (Dot with Size: a bubble, no id; W4)
      <path class="hp-link" id="{ID}-l-{catkey}" …/>                                                   (Waterfall links, first)
      <path class="hp-bar hp-up|hp-down|hp-total" id="{ID}-b-{key}-{catkey}" … [data-hp-key="{point key}"]><title>…</title></path>   (Waterfall steps; key: Waterfall.Keys)
      <path class="hp-box" id="{ID}-b-{key}-{catkey}" …><title>…</title></path>                       (Box: box, whiskers and caps)
      <path class="hp-median" id="{ID}-m-{key}-{catkey}" …/>                                            (Box median)
      <circle class="hp-outlier" …><title>…</title></circle>                                          (Box outliers, no id)
      <path class="hp-candle hp-up|hp-down [hp-ohlc]" id="{ID}-b-{key}-{xkey}" …><title>…</title></path> (Candle: wick and body)
      <path id="{ID}-b-{key}-{xkey}" class="hp-bar hp-bin" d="M x0,base V end H x1 V base Z" …><title>…</title></path> (Bins: one per interval with a value; xkey hashes the centre's key)
      <path id="{ID}-c-{key}-{cellkey}" class="hp-cell hp-q{N}" d="M l,b H r V t H l Z" fill="currentColor" fill-opacity="…"><title>…</title></path>  (Cells: one per cell with a value, row-major from the bottom row; cellkey hashes "{cx}/{cy}")
    </g>
  </g>
  <g class="hp-overlay" clip-path="url(#{ID}-clip)" aria-hidden="true">  (when a Shape has Over)
    <path class="hp-shape hp-xa [{Class}]" …/>                (each Shape with Over, in mark order, as in g.hp-annot)
  </g>
  <g class="hp-axis hp-axis-x" aria-hidden="true">baseline + tick labels</g>
  <g class="hp-axis hp-axis-y" aria-hidden="true">tick labels</g>
  <g class="hp-rules" aria-hidden="true">…</g>
  <g class="hp-marks hp-above" clip-path="url(#{ID}-clip)">  (when a Dot has Above)
    <g id="{ID}-s-{key}" class="hp-series hp-s{slot} [{Class}]" data-hp-series="{name}">…</g>  (each Dot with Above, in series order, as in g.hp-marks)
  </g>
  <g class="hp-labels" aria-hidden="true">direct labels, end dots, annotation labels</g>
  <g class="hp-hover" aria-hidden="true">
    <line class="hp-crosshair" visibility="hidden" …/>
    <metadata class="hp-tips">{JSON}</metadata>
    [<circle class="hp-focus" r="7" …/>]                     (added by the client in mode xy, never by the server)
  </g>
</svg>
```

- **Root classes.** The root's class is `hp`, then `hp-anim` when
  `Animate` is set, then `Chart.Class` normalized by `authorClass`
  (build.go): names split on spaces and rejoined with single spaces, each
  ASCII letters, digits, `-` and `_` starting with a letter, at most 64
  bytes, and never `hp` or `hp-*` in any letter case (spec.md §3.2,
  §3.3), the rules of a mark's `Class`; a name that breaks them is an
  error (`hyperplot: Class name "hp-n" is reserved (hp and hp-* are
  hyperplot's)`). The same classes go on the inline and the
  `Standalone` root, and nowhere else. They change no id, the default
  chart id included, so a `Chart.Class` of `""` or of spaces renders
  byte for byte as before. The client matches the root by `svg.hp` and
  reads `hp-anim` as one of the words of `class`, so author classes
  change nothing it does.
- **Point classes and keys (`Dot.Classes`, `Dot.Keys`).** Puckdelta's
  rink visualizer draws about 290 located events per game as Dots and
  filters them by team, kind, period and player; the page hides points
  with its own CSS and drills into one event on select. `Classes[i]` is
  normalized by `authorClasses` (build.go), the rules of a mark's
  `Class`, into a slice the plan owns (the caller's is never written);
  an error names the mark and the point (`hyperplot: mark 1 (Dot
  "Shots"): Classes[3] name "hp-x" is reserved (hp and hp-* are
  hyperplot's)`), and `Classes` or `Keys` of another length than `Y` is
  an error like `Labels`'. The classes go after `hp-dot` (and
  `hp-bubble`) on the point's circle (`series.pointCSS`) and after
  `hp-label hp-dot-label` on its drawn label, so `.hp .missed{display:none}`
  hides a point and its label together; nowhere else: not the series
  group, the legend, tooltip keys or the table (spec.md §3.3). A key that
  is not `""` goes on the circle as `data-hp-key`, the circle's last
  attribute, escaped like any attribute (characters XML forbids dropped),
  and in mode `xy` in the row as `p` (below), through the JSON escaping,
  so `hp-key` carries the key exactly, characters XML forbids included,
  while `data-hp-key` may lose them; invalid UTF-8 becomes U+FFFD in
  both, as in all text. Keys need not be unique. A
  point that is not plotted (missing x, y or size) carries neither; a
  point outside the x domain is drawn with both but has no row. With
  `Classes` and `Keys` nil, or every entry `""`, output is
  byte-identical (`TestDotClassesKeysEmpty`, `FuzzRender`, which also
  cuts the classes and keys out again and expects the plain chart). The
  table, ids, titles and description are unchanged. Keyed dot ids are on
  the Roadmap.
- **Dot symbols (`Dot.Symbol`, `Dot.Symbols`).** Puckdelta's request
  (they asked for "Shapes"; the maintainer chose "Symbols", since `Shape`
  is the annotation mark): kinds of event told apart by form as well as by
  colour. `plot/symbol.go` holds the one table, `dotSymbols`: each
  symbol's name, corners for a radius of 1, reach, and where the middle of
  its height lies. `checkSymbols` resolves the two fields into `series.sym`
  and `series.syms` (slices the plan owns), and `series.symbol(i)` is the
  one reader. A point drawn as a symbol is a `path.hp-dot` in its circle's
  place, with the circle's fill, ring, classes, key and `<title>`, and a
  `d` that opens `M{cx},{cy}H{cx}V{cy}` (spec.md §3.3, a MUST that
  `checkSpec` and hpcheck hold every `path.hp-dot` to). That opening is
  what the v0.19.0 client's `pointEls` reads as an empty cell at the point's
  centre, so an older client hovers, hides and selects the point too. The
  corners come out of the products rounded before the sum (ADR 0008). With
  both fields unset, or every entry `""` or `"circle"`, output is
  byte-identical (`TestDotSymbolsUnset`, on every golden with dots; the
  other tests are in `plot/symbol_test.go`, with the golden
  `dot_symbols`, `ExampleDot_symbols` and `FuzzRender`). The
  payload, table, ids, titles and description never mention symbols.
- **Bar and step keys (`Bar.Keys`, `Waterfall.Keys`; v0.18.0).** The same
  per-point keys for bars: one entry per value of `Y` (another length is
  an error naming the mark, as for `Dot.Keys`), and a key that is not
  `""` goes on the drawn bar's path as `data-hp-key`, its last attribute
  before the `<title>`, and in its series' entry of its category's row
  (below). Grouped and stacked bars key each series' bar on its own; a
  waterfall's totals are keyed like its steps; a missing value, or a
  skipped step, has no bar and so no key anywhere. With `Keys` nil, or
  every entry `""`, output is byte-identical (`TestStripPointKeys`, and
  `FuzzRender`'s strip of every key). The table ignores keys.
- **Step headings (`Waterfall.Headings`; v0.19.0).** One entry per value
  of `Y` (another length is an error naming the mark, as for `Keys`). A
  step's heading that is not `""` is its band's hover row heading `t` in
  place of the category, so the tooltip card and the keyboard's reading
  show it ("CAR 18:15 Staal" for a goal step); `""` keeps the category.
  A skipped step keeps its heading, as its band still has a row. If
  several marks gave one band a heading, the first non-empty one in mark
  order would win; a chart holds one Waterfall, so today there is at
  most one (`TestBandHeadingsFirstWins`). The heading is text like any
  other, escaped by the JSON writer (invalid UTF-8 becomes U+FFFD). The
  step's `<title>`, the description, the table (whose row header stays
  the category, the row key `k`, as spec.md §3.5 and §3.8 allow in mode
  band), the ids and `k` keep the category. With `Headings` nil, or
  every entry `""`, output is byte-identical (`TestWaterfallHeadings`).
  No client bytes; the checkers (`checkSpec`, hpcheck) accept a band
  row header that reads `t` or `k`.
- **Stable keys.** `{key}` is the 8-hex FNV-1a hash of the series name (or of
  `"#"+index` when unnamed); `{catkey}` is the same hash of the category, and
  a candle's `{xkey}` is its `{catkey}` over categories or, on a time or
  linear axis, the hash of its x value's key (spec.md §1.1, §4.1), which
  the overscan candle has too; a `Bins` bar's is that of its interval's
  centre. Stable ids
  let htmx's morph match nodes across updates, so bars animate rather than being
  replaced. `uniqueKey` (build.go) assigns keys in order within a set (series
  in mark order; categories in first-appearance order) and rehashes
  `s + "#" + n` for the smallest free `n` when a hash is taken, so two
  series named `p50` get distinct ids; spec.md §4.1 makes this the
  RECOMMENDED rule for every server (the `collisions` fixture).
- **Spec-1 renderer changes (rev 2).** Besides the geometry attributes and
  row keys below: a point whose x lies outside the x scale's domain (the
  overscan point of a sliding window) is drawn, clipped, but gets no column
  or row in the payload and no row in the table (spec.md §3.5, §3.8;
  `xColumns` in hover.go and `xInDomain`); and a CR in element text is
  written as `&#13;` by `internal/svg` (it was already a character
  reference in attributes), so output never contains a raw CR byte
  (spec.md §3.6). No element of the output carries a `transform`
  attribute, which spec.md §3.3 requires for the root, the marks, labels,
  x axis and hover groups. The table has exactly one body row per payload
  row (spec.md §3.8): a line on a band axis (mode `x`) lists only the
  categories where some series has a value, as its payload does, and a
  point table leaves out points with a missing y (or, W4, a missing or
  negative size), which are not plotted.
  `scale.Linear.Nice` never returns a domain that leaves out part of the
  original one (float rounding in the step arithmetic could nice
  `-0.19999999999999998` to `-0.2`, which put the largest point outside
  `data-hp-x` while it still had a payload row).
- **Geometry attributes (rev 2).** `data-hp="1"` is the wire-spec version
  (it was the empty flag `data-hp=""` in v0). `data-hp-plot` is the plot
  rectangle `svg.Num(p.l) svg.Num(p.t) svg.Num(p.r) svg.Num(p.b)` (the
  unpadded plot, the same numbers as the grid's `x1`/`x2` and the payload's
  `top`/`bottom`). `data-hp-x` is `time {ms0} {ms1}` (Unix milliseconds of
  the time scale's domain), `linear {d0} {d1}` (the linear scale's domain,
  after `Nice`), `log {d0} {d1}` (W12, both positive) or `band`; it is
  omitted when the chart has no x values
  (`xNone`). `data-hp-y` is `linear {y0} {y1}` or `log {y0} {y1}`, the y
  scale's domain. Domain
  numbers are written in full, not through `svg.Num`, with
  `strconv.AppendFloat(b, v, 'f', -1, 64)` when `1e-6 ≤ |v| < 1e21` and the
  `encoding/json` exponent form otherwise (spec.md §1.1 "number"; zero is
  `0`). Unix milliseconds are `float64(t.Unix())*1000 +
  float64(t.Nanosecond())/1e6`, exact for whole milliseconds. These let the
  client tell a sliding window from a change of values, and turn a brush
  into data values.
- **Determinism.** The same input gives byte-identical output: no map-iteration
  order, no time-dependent values, and numbers through `svg.Num` (domain
  numbers in the geometry attributes excepted, which are written in full).
- **Graceful degradation.** Marks carry presentation attributes in terms of
  `currentColor` (lines: `fill="none" stroke="currentColor" stroke-width="2"`; grid:
  `stroke="currentColor" stroke-opacity="0.12"`; muted text: `fill="currentColor"
  fill-opacity="0.7"`; area: `fill="currentColor" fill-opacity="0.1"`). With no
  stylesheet the chart is legible in monochrome; the stylesheet overrides these with
  theme colors. **Do not** use `style=""` attributes (CSP).
- **Tooltip payload.** `<metadata class="hp-tips">` holds JSON, escaped exactly as
  `encoding/json` escapes it (`<>&` become `\u003c` etc., U+2028/9 and invalid
  UTF-8 are handled), plus `\ufffe`/`\uffff`, the only characters valid UTF-8 can
  carry that XML forbids, so the JSON is written raw into the XML. It is encoded by
  hand (`tipsjson.go`) because reflection-based `encoding/json` dominated render
  time; tests compare it with `encoding/json` byte for byte and fuzz it.
  Coordinates are in viewBox units, rounded to 2 decimals.
  ```json
  {"mode":"x",  "xs":[x0,x1,…], "bw":0, "top":T, "bottom":B, "rows":[{"t":"Mar 3, 14:05","k":"2026-03-03T14:05:00Z","v":[[slot,"name","12.3 ms"],…]}]}
  {"mode":"band","xs":[centers…], "bw":step, "top":T, "bottom":B, "rows":[…]}
  {"mode":"xy", "ko":"y-desc", "pts":[[x,y],…], "rows":[{"t":"label or x value","k":"x key","p":"point key","v":[[slot,"name","y value"]]}]}
  ```
  **Keyboard order (`Chart.KeyOrder`).** In mode `xy` a `KeyOrder` of
  `"y"` or `"y-desc"` is written as `"ko"`, straight after `"mode"`
  (`tipsXY.ko`); `""` and `"x"` write nothing, so a chart without it is
  byte-identical, and modes `x` and `band` never write it (their keys
  step through x values in axis order). `newPlan` rejects any other
  value in every mode, naming the field. The client sorts `pts` by it
  (spec.md §3.5, §6.5): bottom to top or top to bottom, then left to
  right, then by index.
  **Point keys (`Dot.Keys`).** In mode `xy` a row whose point has a key
  that is not `""` carries it as `"p"`, written between `k` and `v`
  (`tipRow.p`, `appendRows`); a row without one has no `p`, so a chart
  without keys is byte-identical. `k` stays the point's x. Modes `x` and
  `band` never write `p`: their rows are x values, which may hold several
  points.
  **Entry keys (v0.18.0).** In modes `x` and `band` the key goes in the
  series' entry instead, as its 4th element,
  `[slot,"name","value","key"]` (`tipEntry.key`, written by `appendRows`
  only when not `""`, so a chart without keys is byte-identical). The
  key is `series.pointKey(i)` of the plotted point the entry stands for:
  a Bar's, a Waterfall step's (totals included) or a Dot's. A Dot whose
  points repeat at one x joins them into one entry (values joined, as
  before); its key is the key their non-empty keys share, and none when
  two differ (`pointKeys`, in `entries`). An entry for a missing value or
  a skipped step has no key. Mode `xy` entries never carry one: there
  the row's `p` is the point's key. This changed what `Dot.Keys` does in
  a mixed chart (a Dot beside a Line or Bar, or on a fixed linear x):
  before v0.18.0 the keys went on its circles alone; now they also reach
  the payload, so a select there sends `hp-key` (spec.md §3.5, §6.6).
  `checkSpec` checks the element (a non-empty string, never in mode
  `xy`), as do hpcheck's `_check_tips` and the conformance runner's
  `entryKeys` assertion.
  **Row keys (rev 2).** Every row carries `k`, written after `t`: the key of
  the row's x value (spec.md §1.1): the time as
  `t.UTC().Format(time.RFC3339Nano)`, a linear x in the spec's number form
  (as for `data-hp-x`), or the category. In mode `xy` it is the point's x.
  The client keeps a keyboard reader on the same row by `k` and sends it
  back with `htmx:plot:select`, so a server can match it exactly.
  Mode `x` covers line/area charts, and candles and bins on a time or linear axis
  (crosshair snaps to the nearest x). Mode `band`
  covers charts with bars, boxes, a waterfall or candles over categories
  (the band under the pointer is
  highlighted and the series are listed). Mode `xy` covers dot-only charts, bubbles
  included (nearest point in 2-D, hit radius ≥ 12 px; a bubble's `pts`
  entry is its centre, see "Bubble" below for what that leaves out). Row `v` lists **every** series at that x, in series order,
  with `"–"` for missing values, except a Dot with `OmitMissing` (below). A series with several points at one x (repeated
  observations in a scatter beside a line) lists every value in data order, joined
  by `", "` (`"8, 10, 12"`), here and in the table. The series name in `v` (and in
  each bar's and dot's `<title>`) is shortened with an ellipsis past 100 runes,
  because it repeats once per point; the legend, table header, description and
  `data-hp-series` carry it whole. Likewise `X.Unit` and `Y.Unit` are shortened
  past 32 runes where they follow each value (tooltips, titles, table cells);
  the description carries them whole. A labeled Dot in mode `x` or `band`
  adds its labels at that x after its series name (`[2,"deploys · v2.1
  rollout","30"]`), so the tooltip and keyboard reading carry them.
  **`Dot.ValueFormat`** (Go-only) replaces a Dot's value text: the text it
  returns (through `validText`) is the value of point i in its `v` entry,
  its `<title>` and its table cell, for markers whose y is a position
  rather than a value (a goal drawn on a shot-flow line). `""` shows no
  value: the entry's value is `""` (not `"–"`, which says data is
  missing; spec §3.5 allows an empty value), the `<title>` reads
  `"{series} · {x}"` with no `": "`, the table cell is an empty `<td>`,
  and the label still heads or follows the name, so the client reads
  `"Keller · 10: Goals"`. Repeated points at one x join only their values
  that are not `""` (all `""` gives `""`). On a bubble it is the y part
  alone, and `""` leaves that part out by the parts rule (`"Size 4"`), so
  the table's y part cell holds the missing form and the row still joins
  to the value; a plain dot beside bubbles with `""` has an empty y cell
  and the missing size cell, which join to `""` (spec §3.8: only the
  missing form is a missing part). The function is called once per
  plotted point (x, y and size present; points outside the x domain
  included, as they are drawn with a title), in mark and point order,
  right after the edges are computed (`dotValueText`, so after every
  check; `Table()` builds its own plan and calls it too), cached in the
  plan's series (`fvals`) and never recovered from. Unset, no byte
  changes; one returning what `Y.Format` and `Y.Unit` write changes no
  byte either when `Y.Unit` is valid UTF-8 (`TestDotValueFormatIdentity`,
  and `FuzzRender`; with invalid bytes in the unit the text reads the
  same, but the tooltip JSON spells the U+FFFD that `validText` makes as
  the character rather than `\ufffd`). The
  description summarises the chart (its type, series and axis ranges),
  not points, so it keeps `Y.Format`, as the axes do, and never calls
  `ValueFormat`.
  **`Dot.XFormat`** (Go-only, Puckdelta's request for a rink whose x in
  feet says nothing to a reader) replaces a Dot's x text where the
  point's own reading carries it: given the text `xValue` writes, it
  returns the text of point i in its mode `xy` row heading `t` and its
  `<title>`, both built by `pointHead` (label, then x). `""` leaves the
  x out with its `" · "`: a labelled point's heading is its label alone
  and its title `"{series} · {label}: {value}"`, an unlabelled one's
  heading is `""` and its title `"{series}: {value}"`; with
  `ValueFormat`'s `""` too the title loses its `": "` as well
  (`"{series} · {label}"`). In modes `x` and `band` a row's heading is
  the column's x, shared by every series and taken from the first
  series with a point there, so it keeps the x text, and only the Dot's
  titles change (a band's heading is replaced only by
  `Waterfall.Headings`, above). The table keeps its x column and `k`, ids and
  `data-hp-*` keep the x value; the description never reads it. Spec
  §3.5 lets a mode `xy` heading be the server's words, and §3.8 no
  longer ties a point table's row header to it, so both checkers dropped
  their rule that the row header be part of the heading. The function
  is called once per plotted point, in mark and point order, at the start
  of `render` (`dotXText`, after layout, which sets the x formats
  `xValue` reads), cached in the series (`fxs`), and never by `Table()`.
  Unset, no byte changes; one returning its x changes no byte either,
  except where that x is `""` (an empty category), which it then leaves
  out (`TestDotXFormatIdentity`, `FuzzRender`).
  **`Dot.OmitMissing`** (Go-only) leaves the Dot out of a row of modes
  `x` and `band` where it has no plotted point at that x (none there, or
  only points with a missing x, y or size), rather than list it with
  `"–"`: sparse markers (goals on a shot flow) would otherwise put a
  `"–"` entry for each team in nearly every row. Spec §3.5 allows a row
  to leave out a series with no point at its x; the entries that remain
  keep series order, and clients identify an entry by its slot and name,
  never its position (the reference client iterates `v` and keys colour
  by slot). `entries(idx, k, omit)` skips such a series only with
  `omit`, which `tipsBand` and `tipsX` pass; `seriesTable`, which zips
  entries with `p.series` by index, does not, so the table keeps the
  series' column and its missing cells, and the checkers place a row's
  values in the table's columns by slot, with the missing form for each
  series left out (`placeValues` in `speccheck_test.go`,
  `_place_values` in `hpcheck`), so a table that pairs a short row with
  its columns by position fails. They never take series order from the
  series groups' document order, which the spec does not pin. When the
  table head names every series once (spec §3.8 now recommends heading
  a series' column, or colgroup, with its `data-hp-series`, as the
  reference does), the head's order is the columns' order
  (`headOrder`, `_head_order`), and a head order that a row listing two
  series contradicts is reported, as columns out of series order always
  were. So a table whose sparse columns' cells are swapped under kept
  heads fails, and so does one paired by position when only the second
  sparse series has points (every game until both teams score). When
  the head does not name them (duplicate names, part columns under a
  one-row head, other text), the order comes from the rows: two series
  in one row keep series order, and where no row relates two series
  (sparse markers that never share an x), the table passes if any order
  the rows allow fits every row, the document order preferred
  (`seriesOrder`, `_series_order`); such a table can swap two sparse
  series' columns unnoticed. The search is exact, with no cap: it fills
  the columns left to right, and whether the columns from one on can be
  filled depends only on which series are left, so it tries each of at
  most 2⁸ sets once. `sparseCorpus` (`TestSpecCheckSeriesOrder`, and
  `TestCheckersAgree` for both checkers) and `SeriesOrderTest` cover
  both ways, named and unnamed heads, with seven markers in reverse,
  which 5,040 orders keep. Mode `xy` rows already list only their
  point's own series, so nothing changes there, nor in the legend,
  description, titles or table. A row always keeps an entry: mode
  `band` needs a bar, waterfall, box or candle, and mode `x` a line,
  area, candle or bins, none of which has the field, and an `x` column exists
  only where some series has a point or a `Bins` an interval. The spec allows a row with no
  entries (from another server), which the reference client shows and
  reads as its heading alone (`client/dom.test.mjs`). `false` changes no
  byte (`TestDotOmitMissingGoldens` sets it on every golden chart's Dots:
  `false` changes nothing, `true` only the tooltip payload, less those
  Dots' `"–"` entries; `FuzzRender` likewise).
  Values are formatted server-side with the Y
  formatter plus `Y.Unit`; with no formatter, about four significant digits
  (`0.01235`, `12.35`, `123.5`, `1,235`, `12,345`, `575.4K`, `1.25M`). From
  100,000 up every value is compact at four significant digits, so values of
  different sizes in one tooltip read alike (`1.104M`, `575.4K`) rather than
  mixing `1.1M` with `575,359`. From 1e15 up (and from 9.9995e14, which
  rounds to it) and under 1e-4 values use scientific
  notation like the ticks (`3.142×10¹⁸`, `1×10¹⁵`, `1.23×10⁻⁵`). Mode `x` lists only x values
  where at least one series has a value, sorted along the axis; a line over a
  band axis uses mode `x` with band centers. Full time labels (tooltip `t`,
  table rows) use the tick interval's precision, made finer when the data
  needs it (`scale.Time.FormatterFor`), so an hour of 30-second buckets reads
  "2:00:30 PM" rather than two rows of "2:00 PM"; `X.TimeValueFormat` replaces
  them (and the description's times) when set. Numeric x values (tooltip `t`,
  table rows, the description's X range) use the four-significant-digit value
  format unless it would print two distinct x values alike; then every x value
  is written in full with enough decimals to tell the closest pair apart
  (`100,001`, `1,001.2`), or as the shortest round-trip form for float noise.
  The description's Y range gets the same treatment for its two end points. In
  mode `xy`, `t` is the point's label followed by its x value (`"GET /users ·
  512 KB"`), or the x value alone when unlabeled, so the x half of a scatter
  point is never lost, unless `Dot.XFormat` replaces or leaves out the x
  text; `v` holds only that point's series.
- **No-JS fallback.** Each bar, bin, waterfall step, box, outlier, candle and
  dot has a `<title>` child
  (native browser tooltip): `"{series} · {x label}: {value}"`, where a labeled
  Dot reads `"{series} · {label} · {x label}: {value}"` and a waterfall step's
  value has its parts (`"Cash flow · Q2: Change −30; Total 110"`), as do a
  box's (`"Latency · eu: Low 2 ms; …; n 40"`), a candle's and a bubble's
  (`"eu-west · 2: 40; Requests 5K"`, W4); an outlier
  reads `"Latency · eu: outlier 40 ms"`. A plain dot whose
  `Dot.ValueFormat` returns `""` reads `"{series} · {label} · {x label}"`,
  with no `": "`, and one whose `Dot.XFormat` returns `""` reads
  `"{series} · {label}: {value}"`, or `"{series}: {value}"` without a
  label.
- **Waterfall (W2).** One `g.hp-series`; each drawn step is a
  `path.hp-bar` with `hp-up` (an increase or no change), `hp-down` (a
  decrease) or `hp-total` (a `Totals` step), id `{ID}-b-{key}-{catkey}`
  like a bar, after the links. Between drawn neighbours (across skipped
  steps) a `path.hp-link` sits at the running total, id
  `{ID}-l-{catkey}` keyed by the category of its left step (spec.md §4.1),
  so the morph matches it across frames like a step. A skipped step (a missing change) draws nothing and has no
  link; the next drawn step carries the total over. Each step's command
  sequence is the same from frame to frame, so a live waterfall's steps
  transition `d` (and the tween companion applies); a step whose
  direction changes swaps its class. Mode `band`, one entry per row: a
  step reads `"Change +12; Total 140"`, a total step `"Total 140"` and a
  skipped step `"–"` (spec.md §3.5, values with parts). The table gives
  the series two part columns, `th[data-hp-part="Change"]` and
  `th[data-hp-part="Total"]`; a total step's Change cell, and both cells
  of a skipped step, are missing. Select sends `hp-x` (the step) and
  `hp-series` (the name); a band chart has no brush.
- **Box (W3).** One `g.hp-series` per `Box`; several Box marks over the
  same categories sit side by side at grouped-bar width. Per category
  with something to draw: a `path.hp-box` (the box from Q1 to Q3, the
  whiskers and their caps in one path, with the same command sequence in
  every frame), id `{ID}-b-{key}-{catkey}` like a bar; a
  `path.hp-median`, id `{ID}-m-{key}-{catkey}` (spec.md §4.1); and a
  `circle.hp-outlier` per outlier, sorted by value, without ids (matched
  by position; their `<title>`s stop after 50 per box). From `Samples`
  the quartiles are R type 7 and the whiskers reach the most extreme
  samples inside the Tukey fences (1.5 interquartile ranges beyond the
  box), inclusive, a whisker never ending inside the box (at Q1 or Q3
  when no sample lies between), or the extremes with `MinMax`; a sample of one is a flat box
  without whiskers, and equal samples a flat box. Mode `band`, one entry
  per series: `"Low 2; Q1 4; Median 5; Q3 7; High 9; Outliers 2 (21,
  40); n 40"`, Low and High being the whisker ends, with up to 10
  outlier values and then `"…"` (`"Outliers 0"` when there are none);
  with `MinMax` no Outliers part; from `Stats` only the five numbers. A
  category without a valid sample, or a skipped summary, draws nothing
  and reads `"–"`. The table gives each Box
  series its part columns (with colgroups when there are two or more).
  Live, the box and median transition `d`; outliers whose count changes
  snap. Select sends the category and the series; no brush.
- **Candle (W3).** One `g.hp-series`; each drawn candle is a
  `path.hp-candle` with `hp-up` (it closed at or above its open) or
  `hp-down`, id `{ID}-b-{key}-{xkey}`, its wick and body in one path (the
  wick never crosses a hollow body; a doji is a body of zero height).
  When the body would be narrower than 5 px, every candle of the chart is
  drawn as an OHLC bar instead, `path.hp-candle.hp-ohlc` with `hp-up` or
  `hp-down` (the wick, a 3 px tick left at the open and one right at the
  close). Mode `x` on a time or linear axis, so a moving-average `Line`
  beside it shares the crosshair, and mode `band` over `Categories`. The
  value reads `"Open 10.2; High 12; Low 9.8; Close 11.5; Change +1.3"`; a
  missing candle draws nothing and reads `"–"` where its x has a row
  (always over `Categories`; on a time or linear axis only when a line
  has a point there, since a missing candle alone at its x gives no
  row). The table gives the
  candle series its part columns and each line a plain column. On a
  sliding time window the candles slide like a line's points (spec.md
  §6.8.3), and the overscan candle is drawn clipped, with its id but
  without a row; select works on every axis and the brush on time and
  linear axes.
- **Bins (W14).** One `g.hp-series` per `Bins`; each interval with a value
  is a `path.hp-bar.hp-bin` with a `<title>`, a value of 0 included (a bar
  of no height). Hover mode `x`: every interval whose centre is in the x
  domain has a row at that centre, `k` its key, whether or not a series
  has a value there, because the client reads the row nearest the pointer
  and would otherwise show the neighbour's. The row's heading `t` (and its
  table row header, and the `x label` of its `<title>`) is the interval's
  range: `"10–20 ms"`, `"−20 to −10 ms"` from a negative number, `"Mar 3,
  2026 2:05–2:10 PM"`, `"Mar 3, 2026"` for a day and `"Mar 1, 2026 – Mar 7,
  2026"` for a week, both from midnight to midnight in the chart's zone;
  with `X.Format` or `X.TimeValueFormat`, their text for both ends. A mark
  beside it joins an interval's row when its point is at the centre, and
  has a row of its own at any other x, in which each `Bins` reads the
  interval that holds that x (`binAt`: from its first edge up to its
  second, the last one closed, as `BinCounts` counts), in the tooltip and
  the table; `"–"` there means a missing value or no interval. An interval whose centre is outside
  the domain is drawn, clipped, with its id and no row: the overscan of a
  sliding window (spec.md §4.4). Series that share a chart share their
  edges, so bars, rows and stacks match by interval index.
- **Bubble (W4).** A `Dot` with `Size` draws each point as
  `circle.hp-dot.hp-bubble` (the series' `Class` stays on its group, as
  for every dot), in data order within the series and series in mark
  order, so a later small bubble sits over an earlier large one; the
  godoc says to put large ones first. `r` is `Radius·sqrt(size/max)`
  through `svg.Num` (see "Visual spec"), `fill-opacity="0.55"` is a
  presentation attribute, and the existing dot `<title>` is kept, its
  value with parts. Bubbles have no ids, as dots have none (matched by
  position). A `Dot` without `Size` is byte for byte what it was (r 4,
  or its `Radius`; see "Dot radius" below), and sized and plain dots may
  share a chart. A point whose y or size is
  missing (NaN, ±Inf, beyond ±1e300) or whose size is negative is not
  drawn and has no `pts` entry, no payload row and no table row; a size
  of 0 draws a circle of `r="0"`. The mode is unchanged by sizes: only
  dots give `xy`, with bars `band`, with lines `x`. In mode `xy` `pts`
  holds the centres and the client's hit stays the 12 CSS px (24 for
  touch) nearest-centre rule (ADR 0007's plan §11, question 18, decided
  2026-12-07): **known limit**, the outer part of a bubble wider than
  12 CSS px activates nothing, or a nearer centre, though its native
  title still reads there (see "Roadmap"). The value has parts: the y
  value first, unlabelled, as a dot's y is written today (with `Y.Unit`),
  then `{Label} {size}`, the size formatted by `Bubble.Format` or the
  compact value format (four significant digits, with K, M, B or T from
  1,000: `200`, `1.2K`, `5K`, `12.35K`; scientific under 1e-4 and from
  1e15, as values are), plus `Bubble.Unit` as the y unit is appended
  (`"41 ms; Requests 1.2K"`; `Label` defaults to `Size`); the payload
  entry, the native title and the table carry the same string.
  - **Point table.** A chart of only dots writes the point table (one
    row per point, `[Label] [Series] {X} {Y}`, one head row). When any
    `Dot` is sized, the head stays one row and the Y column becomes one
    run of two part columns shared by every series: `<th
    scope="col">{X}</th><th scope="col" data-hp-part="">{Y head}</th><th
    scope="col" data-hp-part="{Label}">{Label}</th>`. A row's Y cell
    holds the y value and its size cell the formatted size, or, for a
    point of a plain `Dot`, the missing-value form. Joining a row's part
    cells (spec.md §3.8: labels from `data-hp-part`, missing parts left
    out, all missing giving `"–"`) gives its payload value exactly:
    `40; Requests 5K` for a bubble, `40` for a plain dot. Without a
    sized `Dot` the point table is unchanged byte for byte. A chart that
    mixes bubbles with lines or bars keeps its own table (modes `x` and
    `band`) and gives the sized series W2's part columns there, one
    colgroup per series with parts.
- **Annotations (W13).** `RuleX`, `SpanX` and `SpanY` are drawn in
  `g.hp-annot`, after `g.hp-grid` and before `rect.hp-band-hl` and
  `g.hp-marks`, clipped by `#{ID}-clip` and `aria-hidden`, in mark order
  and, within a mark, in value order. A `RuleX` is one
  `line.hp-rule.hp-rule-x.hp-xa` per value, from the plot's top to its
  bottom on a half pixel (`round(x)+0.5`), at the band centre over
  `Categories`. A `SpanX` is one `path.hp-span.hp-xa` per drawn range,
  a rectangle from the plot's top to its bottom, or with `Height` a floor
  band from the plot's bottom up; a `SpanY` is one
  `path.hp-span` (not `hp-xa`) across the plot's width from `From` to
  `To`. Spans are paths, not rects, so `d` transitions and the slide's
  `scaleX` apply. Each carries the mark's `Class` after its `hp-*`
  classes. `RuleY` is unchanged: it stays in `g.hp-rules`, without ids.
  - **Ids.** Every rule and span has an id `{ID}-a-{annKey}`, and its
    label `{ID}-a-{annKey}-l` (spec.md §4.1). `annKey` is the 8-hex FNV-1a
    hash of `"{type}:{from}[/{to}]:{label}"`: `type` is `rulex`, `spanx`
    or `spany`; `from` and `to` are the x values' keys (spec.md §1.1: an
    RFC 3339 time, a number in the number form, or the category), or for
    `spany` its numbers in the number form; `/{to}` is left out for a
    rule; `label` is the label, empty when there is none. The set is
    every rule and range in mark order, de-duplicated by `uniqueKey` like
    the other key sets (`s + "#" + n`), so two identical ranges get two
    ids. `Class` is not part of the key.
  - **Geometry.** A `SpanX` is drawn from x(From), `max(x(To) − x(From),
    1)` px wide, so a span shorter than a pixel (or with `From` equal to
    `To`) is still 1 px wide and never vanishes. On `Categories` it
    covers whole bands, from `From`'s band start to `To`'s band end.
    Vertically it covers the plot, unless `SpanX.Height` is set: then it
    is `Height` px tall, measured up from the plot's floor (its bottom
    edge, not the zero baseline) and clamped to the plot's height, so
    the path is `M x0,max(top, bottom − Height) H x1 V bottom H x0 Z`,
    the same commands as the full-height span (`d` still transitions).
    `Height` 0 is the full height, byte for byte as before. It changes
    neither the id key nor where the span's label goes (the plot's top
    row, as for every `SpanX`). A
    range whose `To` comes before its `From` (on `Categories`, whose
    `To` band comes before its `From` band), or whose ends are missing or
    non-finite, is not drawn and not an error; nor is a rule or range at
    a category the data marks do not have (annotations add no bands). A
    `SpanY` is at least 1 px high in the same way. A span that reaches the
    domain end is drawn to the plot's edge. Overlapping ranges are each
    drawn and their washes stack. Positions are clamped only at ±1e6 px,
    like every mapped coordinate, so an `hp-xa` element stays anchored
    to its data while the window slides and the clip cuts what is
    outside.
  - **Labels.** `text#{ID}-a-{annKey}-l.hp-label.hp-rule-label` in
    `g.hp-labels`, with `hp-xa` for a `RuleX` or `SpanX` label, and never
    the mark's `Class`. A `RuleX` label sits at the top of the plot,
    right of its rule; a `SpanX` label the same way just inside its
    span's left edge. They are placed greedily in mark order: a rule's
    label that would overlap one already placed or leave the plot flips
    to the left of its rule, and is dropped if it fits neither way; a
    span's label is not flipped: it is drawn only where it fits inside
    its range without overlapping another, and dropped otherwise.
    Labels are truncated to the larger of 40 px and a third of the plot
    width. A rule exactly on the domain's right end is drawn on the half
    pixel inside the plot and its label flips left. A `SpanY` label sits
    above the right end of its top edge (below it where there is no
    room), as a `RuleY`'s does, without `hp-xa`. An annotation that does
    not meet the domain has no label.
  - **Outside an explicit domain.** With `X.Domain`, `X.TimeDomain` or
    `Y.Domain` set, the domain is kept exactly (see "Layout"): an
    annotation outside it is still written, clipped by `#{ID}-clip`
    (which, like every mark, can show it up to the clip's overhang past
    the plot edge: 6 px by default, `max(6, min(R + 2, 12))` with a
    plain `Dot` larger than r 4, so never more than 12 px; see "Layout"),
    without its label, and the description leaves it out.
  - **Transforms.** Neither `g.hp-annot` nor anything in it carries
    `transform`, and no `hp-xa` element has an ancestor that does
    (spec.md §3.3): the client slides each `hp-xa` element by its own
    `x`, `x1` or path, which must be in root units, and `move()` in
    `hx-plot.js` already does so for `line.hp-xa` and `path.hp-xa`, so
    annotations slide in v1 clients too. Annotations are not data: no
    hover, no payload rows, no table rows, no gestures
    (`.hp-span { pointer-events: none }` keeps the brush cursor).
- **Shapes (`Shape`).** Each `Shape` that draws at least one figure is
  one `path.hp-shape.hp-xa` in `g.hp-annot` (with `hp-shape-fill` too
  when `Fill`), then its `Class`; every shape is written before every
  rule and span, in mark order, so shapes paint under them and keep
  their positions while rules and ranges come and go. A shape has no id
  and takes no annotation key (rules and spans keep the ids they have
  without it), no `<title>`, no label drawn and no `tabindex`; it is
  matched by position in a morph (keep a live chart's shapes the same
  from frame to frame). Its `d` holds one subpath per drawn figure, in
  root viewBox units through `svg.Num`, mapped through the x and y
  scales, with radii `r·kx` and `r·ky` (px per unit along each axis,
  clamped to 10⁶ px), so a circle is round only with `EqualScale`: a
  line `M x0,y0 L x1,y1`; a circle two half arcs `M cx+rx,cy A … cx−rx,cy
  A … cx+rx,cy Z`; an arc `M start A rx,ry,0,{large},0,end` (sweep 0:
  y grows downward, so counter-clockwise in data is counter-clockwise on
  screen; large when it sweeps more than 180°; 360° or more is the
  circle); a rectangle clockwise from its top edge, `M H A V A H A V A Z`
  with radii held to half of each side (zero radii keep the arcs, which
  then draw square corners, so the commands never change). Points at
  multiples of 90° use exact cosines and sines, and products are wrapped
  in `float64()` against FMA fusion, so every platform writes the same
  bytes. A figure with a missing coordinate (NaN, ±Inf, beyond ±1e300), a
  negative radius (or zero, for a circle or an arc) or an arc whose `to`
  is not after its `from` is not drawn, never an error; the zero
  `Figure` is not drawn either. Shapes need a linear x: on `Times` or
  `Categories` x a `Shape` is an error, and on a chart whose data marks
  have no x values yet (a shot map before the first shot) shapes are
  still drawn, on the x scale of the fixed or automatic domain. Each
  drawn figure's bounding box joins the automatic x and y extents (an
  arc's by its ends and the quarter points it passes). A non-empty
  `Label` is one sentence of the generated description, after the axes
  and before the other annotations' sentences, with a full stop added
  when it ends without `.`, `!` or `?`. The client needs nothing:
  `ANCHORED` already selects `.hp-xa`, and `startTransform` gives a path
  `translateX … scaleX`, so a shape slides with its data on a sliding
  linear x (0 client bytes).
- **Shapes over the data (`Shape.Over`).** A `Shape` with `Over` is
  written the same way but in `g.hp-overlay`, a root child straight after
  `g.hp-marks` with the plot's clip and `aria-hidden="true"`, holding
  only those shapes in mark order: a rink's lines show over the opaque
  cells (and dots) and stay under the axes, labels and hover machinery.
  The group is written whenever some `Shape` has `Over`, even if it draws
  nothing (so live frames keep one structure), and `g.hp-annot` is left
  out when every annotation is an over-shape. No transform on it or in it
  (spec.md §3.3); `checkSpec` and hpcheck check its place, clip and
  children.
- **Series over the axes and rules (`Dot.Above`).** `writeMarks`,
  `writeAbove` and `writeSeries` (marks_render.go) split the series
  groups between two groups: `g.hp-marks` holds every series without
  `above`, and `g.hp-marks hp-above`, a root child written after
  `g.hp-rules` (after `g.hp-axis-y` when no rule is drawn) and straight
  before `g.hp-labels`, with the plot's clip and no `aria-hidden`, holds
  each Dot with `Above`, in series order. A series group is written
  byte for byte as in the first group (id, classes, `data-hp-series`,
  circles and `<title>`s); only its parent changes, so tooltips, keyboard
  reading, the legend, the table, ids, slots and series order do not.
  Bars and boxes are grouped over every series, so where a Dot is drawn
  moves no bar. The dots paint over the other series, `g.hp-overlay`,
  the x axis line, tick labels where a dot reaches them, `RuleY` lines
  and their labels, and under the end dots, labels and `g.hp-hover`
  (crosshair, focus ring, brush). The first `g.hp-marks` is always
  written, empty when every series is above; the second only when some
  Dot has `Above`, even with no points. The class is `hp-marks hp-above`
  rather than a new one so that every rule for `g.hp-marks` covers it
  unchanged: the forced-colours exemption `.hp .hp-marks{forced-color-adjust:none}`
  in `Theme.CSS()` (a new class would have needed a new selector, which
  changes `client/hx-plot.css` and every Standalone golden, preview and
  export, and without it above dots would lose their series colour in
  forced colours), the series-parent and no-transform checks, and the
  fixtures' `g.hp-marks > g.hp-series` counts; with `Above` false the
  output is byte-identical everywhere. The cost is a second `g.hp-marks`:
  spec.md says the placement rules (`g.hp-annot`, `rect.hp-band-hl`,
  `g.hp-overlay`) mean the first, and the overlay check skips the one
  with `hp-above`. 0 client bytes: the client finds series groups as
  `g.hp-series` anywhere (tooltip key classes and mode-xy select by
  `g.hp-series.hp-s{N}`, select's series by `closest('g.hp-series')`,
  the slide by `svg.querySelectorAll('g.hp-series')`, the tween by `g.hp-series
  path`), and a group whose parent carries the clip slides as one on a
  plain shift, its children otherwise. Decisions: `Dot` alone (the
  mechanism is per series, `series.above`, so another mark is a
  one-field change in build.go, but bars or lines over the axes need
  their own design); a mark option, so the group is written in every
  frame and a series stays in one group. `checkSpec`'s `checkAbove` and
  hpcheck's `_check_above` check the group (at most one, a root child
  straight before `g.hp-labels`, after the first `g.hp-marks`, the
  plot's clip, only `g.hp-series` children). Tests: `above_test.go`
  (`TestDotAboveGoldens` sets it on every golden chart's Dots and checks
  that the output is the chart without it with the Dots' groups moved,
  and nothing else changed; charts with Dots between bars, all series
  above, bubbles, no points; the root order; the checks' mutations),
  `ExampleDot_above`, the golden `dot_above_rule` (with a preview), the
  sparse corpus's goal flow with the goals above and listed first (group
  order is not series order) and a mode-`xy` chart, `FuzzRender`
  (`false` changes no byte; `true` on the Dots `shape` picks only moves
  their groups), the fixture `above-time`, crosscheck mutations, and
  client tests of the slide, select and tooltip keys with a group in
  `g.hp-marks.hp-above`, and a browser test (`above.browser.mjs`: hit
  testing, and morphs that add and drop `g.hp-rules` beside the group).
- **Cells (`Cells`, ADR 0008; W10's cell names).** One `path.hp-cell.hp-q{N}` per
  cell with a value, in the series group, row-major from the bottom row:
  `M l,b H r V t H l Z` with edges `X0 + float64(float64(c)*Size)` (and
  centres `X0 + float64((float64(c)+0.5)*Size)`, wrapped against FMA as
  shapes are), `fill="currentColor"` and the class's fallback
  `fill-opacity` (q1 0.15, q2 0.3, q3 0.42, q4 0.55, q5 0.7, q6 0.85, q7
  1), and a `<title>` `"{Name} · {heading}: {value}"`. The id is
  `{ID}-c-{seriesKey}-{cellKey}`, the key set the drawn cells in order,
  the key input `"{cx}/{cy}"` in the number form (`wireNumber`), so a
  cell keeps its id while others empty; its table row is
  `{ID}-r-{seriesKey}-{cellKey}`. Steps: a value below `Thresholds[0]` is
  step 1, at or above the last edge step n, an edge starts the step above
  it, and step j of n takes the class of spec.md §3.3's table
  (`rampClasses`), spreading few steps over the seven colours. A missing
  value (NaN, ±Inf, beyond ±1e300) is not drawn and has no row. The
  automatic domains cover the whole grid, empty cells included, so a
  live chart's axes stay put. With a fixed `X.Domain`, a domain edge
  strictly inside the grid must sit on a grid line (within 1e-9·`Size`),
  so no cell straddles it; a cell whose centre is outside the domain is
  drawn, clipped, with no `pts` entry and no table row. Hover is mode
  `xy` at the centres (only dots and cells give `xy`): `t` is the
  heading (`Headings[i]`, or `"{x0}–{x1}, {y0}–{y1}"` through the axes'
  formats and units), `k` the centre x's key, `v` `[[0, Name, Texts[i]
  or Format(v)]]` with slot 0, since the ramp, not the slot, colours a
  cell. The legend (shown by `LegendAuto` whenever a chart has cells)
  replaces the cells' entry with one `rect.hp-key.hp-q{N}` per step with
  its fallback opacity, labelled `"< t1"`, `"a–b"`, `"≥ tn"` through
  `Format`. The description names the chart a heatmap ("Heatmap and
  scatter plot" with dots) and adds one sentence: how many cells inside
  the x domain, the grid and its extent, the range of values and the
  number of steps, and the three highest cells with their headings
  (ties in row-major order). The point table treats a cell as a point:
  with cells alone its heads are "Cell" and the series name; beside dots
  "Value". A chart holds at most one `Cells`, shares it only with `Dot`s
  and annotations, needs `Floats` x, and should list the `Cells` before
  the dots (with their `Slot` pinned) so dots paint over it. The client
  needs nothing (0 bytes): version-1 clients read cells as scatter
  points. `BinXY` counts points into a grid as `Cells` draws it (each
  coordinate placed against the computed edges, the last row and column
  closed, outside or missing points skipped, empty cells NaN), `Ratio`
  divides two such grids (NaN where the denominator is missing, 0, not
  finite or under `minDen`; a missing numerator counts as 0), and
  `NiceThresholds` picks n−1 edges on a step of 1, 2, 2.5 or 5 × 10^k
  from the valid values' range (a single value v spreads over v to 2v);
  each returns nil rather than an error for bad arguments.
- **Element charts (mode `el`, W5; `el.go`).** A chart whose mark is not
  drawn on an x and a y axis takes a pipeline of its own: `newPlan`
  finds a mark whose `markView.el` is set and hands over to `planEl`, so
  a chart on axes runs none of it. What it shares with them is the size
  and margins, the header (`layoutHeader`), the legend, the tooltip rows,
  the table head (`headCol`) and the writer. The mark implements `elMark`:
  `build` validates the marks and returns an `elChart` (series groups;
  rows in reading order, each with its heading, key or keys (`k`, `ky`),
  row headers (one, or two where `rowHead` has two), entries and, unless
  it is drawn as nothing, the group its target lies in; the table's
  columns and footer; the description), `layout` gives each row its
  anchor and its target's path and sets the box of `data-hp-plot`, and
  `decorate` draws guides and labels. The pipeline writes everything the
  spec has a rule for, so a mark cannot break one: ids, `data-hp-i`, the
  titles, the metadata, the table, the labels' `pointer-events`, and no
  `data-hp-x` or `data-hp-y`.

  ```xml
  <g class="hp-grid" …>…guides…</g>
  <g class="hp-marks" clip-path="url(#{ID}-clip)">
    <path id="{ID}-e-{rowKey}" class="…" data-hp-i="{row}" d="…" …><title>{reading}</title></path>   (targets outside every group, first)
    <g id="{ID}-s-{key}" class="hp-series hp-s{slot} [hp-neutral] [{Class}]" data-hp-series="{name}">
      <path id="{ID}-e-{rowKey}" class="hp-slice" data-hp-i="{row}" d="…" …><title>{reading}</title></path>
    </g>
  </g>
  <g class="hp-labels" aria-hidden="true" pointer-events="none">…</g>
  <g class="hp-hover" aria-hidden="true"><metadata class="hp-tips">{"mode":"el","pts":[[x,y],…],"rows":[…]}</metadata></g>
  ```

  A row is keyed by its `k`, or by `k`, U+001F and `ky` when it has a
  second key (`elRow.id`, then `uniqueKey` over the rows), so its target and
  its table row share `{rowKey}`. `tipRow.reading` is the one place that
  words a title; it mirrors the client's `announcement`, and
  `conformance.test.mjs` checks the two against each other. A mark whose
  drawn targets hold arcs that change sets `snaps`, which leaves `hp-anim`
  off whatever `Animate` says (spec.md §6.8.4). A radar's wedges are not
  drawn, and a unit chart's icons only move and change size, which the
  transition does exactly, so neither sets it.

  *A new element mark* needs: an entry in `markTypes` (`build.go`) with
  `el` set; a type that implements `elMark`; its classes in `theme.go`
  and spec.md's Appendix C; and a fixture. The checkers, the client, the
  table and the legend need nothing. Three things a pie does not use
  serve the others, a funnel and a treemap among them, and `TestElPipeline`
  draws them with a small test mark, `elBands`: a row whose target lies
  outside every group and reads several series (a band or a wedge over
  several marks), a target that is not drawn (`fill="none"`), and marks in
  a group that are no target (`elGroup.draw`, before the group's targets,
  and `elGroup.over`, after them, which a treemap's borders use). A mark
  whose rows run down the chart sets `elChart.autoHeight` and `axes`, and
  takes its bands and their labels from `horizontal.go`, as a funnel does.
  A mark whose rows are the cells of a grid sets `elChart.grid`: the payload
  gets `cols` and `elChart.matrix` writes the table (a heatmap, below).
- **Pie (`Pie`, W5).** One series group per slice in drawing order (`X`'s,
  `Other` last), each holding at most one `path.hp-slice`; the group of a
  slice of 0%, of a missing size or too thin to draw (its rim's ends
  coincide at two decimals) is empty and keeps its slot, legend key and
  select. Slots are the lowest free ones in drawing order after the pins.
  `Other`'s group and legend key carry `hp-neutral`; its entry keeps its
  group's slot. The slice runs `M` rim, `A` outer arc, `L`, `A` inner arc
  back, `Z` for a donut, and `M` centre, `L`, `A`, `Z` for a pie, with the
  large-arc flag past half a turn; a whole pie is two half arcs (and a
  donut's hole two more, the other way round). Points come from
  `math.Sincos` rounded to two decimals, with quarter turns exact and no
  fused multiply-add. This is the renderer's first trigonometry: the
  goldens pin it on the platforms CI runs. Rows: `t` and `k` the category
  (`t` the series name, "Series 2", for a slice whose category is empty),
  one entry `[slot, Name, "{size}; Share {share}"]`; the anchor lies at
  the slice's middle, halfway between the radii, and for a row without a
  slice 8 units outside the rim, where the pointer reaches it. A share has
  at most one decimal and never rounds to a lie (`<0.1%`, `>99.9%`). Name
  falls back to `Y.Label`. The table is Category | {Name} | Share with the
  total in a `<tfoot>`. The legend is shown from two slices on
  (`LegendAuto`), labels or not. Description: `"Pie chart of Spend with 4
  slices: Compute 45% ($450K), …. Total $1M."`, `"Donut chart"` with a
  hole, `"No data."` when nothing has a size, when the rims are drawn in
  the grid's ink.
- **Horizontal charts (`Chart.Horizontal`, W6; `horizontal.go`).** The
  places of the axes are exchanged, not their roles: `X` is still the
  categories, now down the left in first appearance order, and `Y` the
  values, along the bottom. It is a transposition of the one pipeline and
  not a second renderer. A plan keeps every position by its data role (the
  key axis, the value axis), and `p.turn` gives the key axis the plot's
  height and the value axis its width; whatever puts a position on the
  screen goes through `series.at`, `plan.xy` or an `axisPath`. A new mark
  that works by these is ready to turn; `checkHorizontal` refuses it until
  it is listed there, so none is drawn wrongly by default.

  ```xml
  <svg class="hp" … data-hp-plot="…">                    (no data-hp-x, no data-hp-y)
    <g class="hp-grid" …>…a vertical line per value tick…</g>
    <g class="hp-marks" clip-path="url(#{ID}-clip)">
      <path id="{ID}-e-{catkey}" class="hp-hit" data-hp-i="{row}" d="…" fill="none" pointer-events="all"><title>{reading}</title></path>   (a row band per category, first)
      <g id="{ID}-s-{key}" class="hp-series hp-s{slot}" …>…as in an upright chart…</g>
    </g>
    <g class="hp-axis hp-axis-x" …>…value labels, line.hp-baseline (vertical, at zero)…</g>
    <g class="hp-axis hp-axis-y" …>…category labels…</g>
    <g class="hp-rules" …>…RuleY, vertical lines…</g>
    <g class="hp-labels" aria-hidden="true" pointer-events="none">…</g>
    <g class="hp-hover" aria-hidden="true"><metadata class="hp-tips">{"mode":"el","pts":[…],"rows":[…]}</metadata></g>
  </svg>
  ```

  The mode is `el`, with a **row band** (spec.md §3.5.1) per category,
  its step high and the plot wide, under every series, so the marks keep
  their own titles and a click on one names its series while anywhere else
  in the band names the category alone. A row's entries are those of mode
  `band` (`plan.entries`): every series in order, or fewer with
  `Dot.OmitMissing`, with point keys. Its anchor is the visible end of the
  mark that reaches farthest from the baseline (with a domain that leaves out
  zero, from the plot's edge nearest it), at the middle of the band. No
  `line.hp-crosshair` and no `rect.hp-band-hl` is written; the client
  outlines the band. The table is an upright bar chart's. Dots alone are
  read by category too, where an upright chart of dots alone is read by
  point (mode `xy`).

  What the rest does: `Stack` stacks away from zero to both sides; `RuleY`
  is a vertical line and `SpanY` a vertical band, labelled in a row of
  their own above the plot; `RuleX` and `SpanX`, at categories, run across
  the plot, labelled at its right end, and `SpanX.Height` is then a width
  from the plot's left edge. None of them carries `hp-xa`. Labels that find
  no room are left out, and the description names them all the same.
  `X.Label` stands at the top left (`hp-ylabel`) and `Y.Label` at the
  bottom right (`hp-xlabel`): the classes name the places. `Y.Log` works
  as it does upright (dots and boxes), as do symbols, bubbles, `Dot.Labels`
  and `Dot.Above`. Nothing slides or brushes, since no axis is declared.
  `KeyOrder` is ignored, as in modes `x` and `band`. The description reads
  "Horizontal bar chart with 2 series: 2025, 2026. Categories (Region): 5,
  from A to E. Values (Revenue) 0 to 150 USD." A default id does not depend
  on `Horizontal`. With it unset, output is byte-identical to what it was.
- **Funnel (`Funnel`, W6).** An element mark with one series group, whose
  rows are the stages: a row band each, first in `g.hp-marks`, and over it
  `path.hp-bar.hp-funnel` with the id `{ID}-b-{serieskey}-{catkey}` and a
  bar's title. The bar is centred, `value / largest value` of the plot
  wide, with corners of radius 2. One entry per row, with the parts `""`,
  `Conversion` (from the last stage before it that has a value) and
  `Overall` (from the first that has one): `"4,800; Conversion 40%;
  Overall 40%"`. A conversion has three significant digits, may pass 100%,
  and is left out where it would divide by 0. A missing stage keeps its
  band, label and row (`"–"`) and is passed over by the next conversion.
  `text.hp-label` right of the plot gives the value and the conversion
  ("1,200 · 40%"). `g.hp-axis-x` is there and empty; there is no grid. The
  table is Stage | {Name} | Conversion | Overall. Description: "Funnel of
  Signups over 5 stages, from Visit (12,000) to Paid (310): 2.58% of the
  first stage.", then the count of stages with no data; "No data." when no
  stage is above 0.
- **Treemap (`Treemap`, W9).** Two levels at most: each mark is a group,
  `g.hp-series` with its name, and its leaves are the targets,
  `<path id="{ID}-e-{rowKey}" class="hp-tile" data-hp-i="{row}" d="Mx,yHx1Vy1HxZ" fill="currentColor" fill-opacity="0.3" stroke="#fff" stroke-width="1">`.
  With several marks each group ends with its border over its tiles,
  `<path class="hp-group" … fill="none" stroke="#fff" stroke-width="3" pointer-events="none"/>`.
  All tiles have the same commands, in absolute coordinates, so they
  glide under `hp-anim` by the stylesheet's `.hp-anim path` rule, and
  shared edges stay shared on the way; the names, being text, move at
  once. `squarify` lays the groups out in the content
  box by their sums, then each group's leaves in its box, in the caller's
  order: sorting would move a live chart's tiles about whenever two sizes
  cross. Each row runs along the shorter side of what is left, down its
  left side when it is square, and takes the next size as long as the
  worst aspect ratio in it does not get worse; ratios within a relative
  1e-9 are ties, which keep it open, so rounding never decides a layout.
  Neighbours share an edge's exact coordinate, and the last box of a row
  and the last row end at the box's own edges, so nothing is left over at
  two decimals. Sizes are shares before they are laid out, so 1e300 does
  not overflow. A tile under 4 px wide or high is not drawn (`minTile`);
  its row's anchor is the centre of where it would be, and a leaf of size
  0, or a missing one, stands at an edge with no space. Rows: mark by
  mark, `t` `"Cloud, Compute"`, `k` the leaf, `ky` the group, one entry
  `[slot, Y.Label, "$450K; Share 36%; Of group 65%"]`; a single Treemap
  has no `ky` and no `Of group`, its `t` is the leaf and its `Name` stands
  in for `Y.Label`. An unnamed leaf reads `"Item 3"`. The table is Group |
  Item | {Y.Label} | Share | Of group with two row headers a row, and a
  total in a `<tfoot>` whose `Of group` cell is empty. A group whose
  leaves are all missing or gone keeps its series group, slot, legend key
  and rows. Description: `"Treemap of Spend: 12 items in 3 groups: Cloud
  55%, People 30%, Other 15%. Total $1.2M. 2 items are too small to draw;
  the table lists every item."`; a single Treemap names its largest leaf
  in place of the groups.
- **Bullet (`Bullet`, W7).** A series kind over categories, on the band
  pipeline upright and on the row bands of `Chart.Horizontal` turned. Its
  ranges are one group for the chart, straight before `rect.hp-band-hl` and
  `g.hp-marks`: `<g class="hp-ranges" aria-hidden="true">` with a
  `path.hp-range.hp-range{N}` per range (one subpath per category,
  `fill="currentColor"`, `fill-opacity` from `rangeOpacity`), then one
  `path.hp-range-edge`, a line at the end of every range in every category
  (`stroke-opacity="0.7"`). A range that a fixed `Domain` hides keeps its
  path with an empty `d`, so that a morph, which matches these by position,
  never takes one range for another. In the series group each category has
  `<path id="{ID}-b-{serieskey}-{catkey}" class="hp-bar hp-bullet">` and,
  straight after it, `<path id="{ID}-t-{serieskey}-{catkey}" class="hp-target">`,
  both with the bar's `<title>`; a category without a value has its target
  alone. Every `d` is a rectangle of the same commands, so bars, targets
  and ranges glide under `hp-anim`. Values are parts: `"270 K; Target 250
  K; Range Good"`; the range is its label, or its bounds (`"150–225 K"`),
  and `"above Good"` past the last. `Target` and `Range` are parts, and
  columns of the table, only when the mark has any. A category with a
  target and no value reads `"Target 200 K"`; with neither, `"–"`. The Y
  domain covers zero, every value, target and range. Description: `"Bullet
  chart of Revenue with targets and 3 ranges (Poor up to 150 K,
  Satisfactory up to 225 K, Good up to 300 K). 1 value missing. …"`.
- **Gauge (`Gauge`, W7).** An element mark (`snaps`: it holds arcs, so no
  `hp-anim`) with one group and one row. The target of the pointer is the
  whole half ring, `path.hp-hit` with the id `{ID}-e-{rowKey}`, first in
  the group; over it, all with `pointer-events="none"`, `hp-gauge-track`
  (`fill-opacity="0.1"`; in a gauge with ranges only the part of the ring
  past the last of them, at 0.04, and none when they reach `Max`, since a
  wash under a range would darken its shade),
  the ranges and their edges as in a bullet but as arcs, `hp-gauge-value`
  from the start of the scale to the value, and the target,
  `<path id="{ID}-t-{serieskey}-{rowKey}" class="hp-target">`, a line. A
  value past an end of the scale draws up to the end and reads `"Range
  above the scale"`; a target past one is read, not drawn, and has no
  legend key; a value at `Min` draws no arc. The row: `t` and `k` the name,
  one entry `[slot, "", "72%; Target 80%; Range Good; Scale 0% to 100%"]`,
  its anchor the value's end on the ring (the scale's start without a
  value). Table: Name | Value | Target | Range | Scale. `g.hp-labels` holds
  the ends of the scale as `text.hp-label`, and the value (twice the text
  size, semibold) and its range's name as `text.hp-label.hp-gauge-label`.
  Description: `"Gauge: CPU 72% on a scale of 0% to 100%. Target 80%.
  Range: Good (50–80%)."`
- **Dumbbell (`Dumbbell`, W11).** Series kinds on the band pipeline, and on
  the row bands of `Chart.Horizontal`. First in `g.hp-marks`, a `<g
  aria-hidden="true" pointer-events="none">` with
  `<path id="{ID}-l-{catkey}" class="hp-link">` for each category that has
  two values apart, from the lowest dot to the highest; it is of no series,
  and lets the pointer through to the band. Then a group per mark with
  `{ID}-d-{serieskey}-{catkey}` on each `.hp-dot`, drawn as `Dot.Symbol`
  draws it. The spec's rule on those ids keys on the links, the one sign in
  the markup that dots are a dumbbell's, so both checkers use it. Dots
  whose middles are within a radius (5) stand side by side across the band,
  in mark order, as close as the band makes them: drawn on one another only
  the last would show. With exactly two marks the second's values are parts,
  `"58%; Change +12%"`, with a `Change` column in the table; without either
  value there is no `Change`. The Y domain need not include zero.
  Description: `"Dumbbell chart comparing 2020 and 2025 across 6 categories
  from Ohio to Idaho: 2025 is higher in 2, lower in 1, equal in 1. 2
  categories lack a value. Y axis Share, 40 to 60%."`; with more marks it
  names them all and counts nothing.
- **Slope chart (`Line.EndLabels`, W11).** No mark of its own: a line over
  categories, in mode `x`. `g.hp-labels` has, for each such line, `<text
  class="hp-label hp-end-label">` beside its first valid point (`"Ohio 46%"`,
  end-anchored) and its last (`"58% Ohio"`), then a `path.hp-leader` for
  each label that moved. Labels first, all of them, and leaders after, both
  in mark order: a morph matches them by position. They stand in place of
  direct labels. A line with one valid point has one label, on the side
  where the point is; a point outside a fixed `Domain` has none. When every
  mark is such a line and there are two categories the description is
  `"Slope chart of 5 series from 2020 to 2025: 2 rose, 1 fell. 2 lack a
  value. Y axis 40 to 60%."`, otherwise a line chart's.
- **Diverging bars (`Diverging`, W11).** Stacked bars: `path.hp-bar` with a
  bar's ids, its rounded outer ends and the 2 px between segments
  (`divergingEdges`). The neutral level is one bar across the line, square,
  as neither end is an outer one, in a group with `hp-neutral`. It keeps its
  slot in the group and in its entries, since the client finds a group's
  classes by the slot and so gives the tooltip's key the neutral ink. The
  1 px center line is the baseline, drawn over the bars, so a click exactly
  on it names the category and no level. The
  domain is as far below zero as above (`divergingDomain`), and
  `data-hp-y` holds it with its sign; ticks go through `|v|`
  (`yTickFormat`), and values, titles and the table are magnitudes.
  Shares are never scaled. A value of 0 draws an empty bar, as a `Bar`'s
  does. Description: `"Horizontal diverging bar chart of 5 levels from
  Strongly disagree to Strongly agree, Neutral centered, for 4 categories
  from Quick service to Would return. 1 value missing. Values up to 100% on
  either side of the center line."`; a rule on the axis reads
  `"at 50% right of the center line"`, and a range `"from 30% left of the
  center line to 20% right of the center line"`.
- **Heatmap (`Heatmap`, W10).** One series group with the heatmap's name
  and slot 1's class, holding a target for every cell of the grid, in
  row-major order,
  `<path id="{ID}-e-{rowKey}" class="hp-cell hp-q{N}" data-hp-i="{row}" d="Mx,yHx1Vy1HxZ" fill="currentColor" fill-opacity="…">`.
  A cell without data, given as missing or not given at all, is
  `path.hp-cell.hp-nodata` with a slash after its outline,
  `M x,y1 L x1,y`, `fill="none"`, `stroke="currentColor"` and
  `pointer-events="all"`; those come after the others (`elRow.over`), or
  the surface-coloured strokes of later neighbours would cover half their
  outlines. So `data-hp-i` is not in document order. Steps, classes and
  opacities are `Cells`' (`cellGrid.class`, `rampOpacity`,
  `rampLegend`). Without `Thresholds` they come from `NiceThresholds` for
  five steps over the values, or over `Y.Domain`, and values all equal,
  or too close for that, still get a step. Cells that share an edge write
  the same coordinate. The root has `data-hp-x="band"` and no
  `data-hp-y`. The payload has `cols`; a row is `t` `"Mon, 2 PM"`, `k` the
  column, `ky` the row, and one entry `[0, Name, "45 ms"]`, `"–"` without
  data. Its keys hash both; a table row's id hashes the grid row alone.
  The table is a matrix (`elChart.matrix`): an empty corner `<td>`, a column
  heading per column, a row per grid row. The columns' names are ticks as
  on any band axis, in `g.hp-axis-x` (thinned, wrapped or staggered by
  `X`'s settings), the rows' are placed as a horizontal chart's
  (`rowLabels`), in `g.hp-axis-y`. A chart without a `Height` gives a row
  24 px (`minRow`) or what its text needs. Labels of `ShowValues` are
  `<text class="hp-label hp-cell-label hp-q{N}">` at the cells' centres,
  in the `TypeSizes.DotLabel` size, without the unit; if one of them does
  not fit its cell with 1.5 px on each side, none is written. The legend
  is the name as a title without a key, a key per step, and "No data" with
  a small slashed box when a cell has none. Description: `"Heatmap of p95:
  7 rows (Mon to Sun) by 24 columns (00 to 23). Values 3 ms to 120 ms in 5
  steps. Highest: 120 ms at Thu, 14; …; 2 cells have no data."`, with up
  to three of the highest; "No data." when no cell has any.
- **Radar (`Radar`, W8).** In `g.hp-grid`, a ring per tick of the Y scale
  as a polygon through the spokes (`path`, `fill="none"`) and
  `line.hp-spoke` per spoke. First in `g.hp-marks`, before the series, a
  wedge per spoke,
  `<path id="{ID}-e-{rowKey}" class="hp-hit" data-hp-i="{row}" … fill="none" pointer-events="all"><title>Speed: 2025 80, 2026 65</title></path>`,
  from the center to 8 units past the rim and half the way to the next
  spoke on each side. Then per series `<g id="{ID}-s-{serieskey}"
  class="hp-series hp-sN">` with, for `Fill`, `path.hp-area`
  (`fill-opacity="0.1"`, `pointer-events="none"`), then `path.hp-radar`
  (`fill="none"`, 2 px) and a `circle.hp-dot` per value, titled `"2026 ·
  Speed: 65"`. The outline has the same commands for any values, so that
  `hp-anim` moves its corners along the spokes; where a value is missing it
  is one open line per run of values, and a value between two missing ones
  is its dot alone. The names of the spokes are ticks in `g.hp-axis-x`, 12
  units off the rim on their spoke's side, wrapped (`X.WrapLabels`), then
  cut to the room beside them, and left out where they meet another
  (`X.KeepTick`'s last); the values of the rings are ticks in `g.hp-axis-y`
  along the first spoke. The radar is as large as its box leaves beside the
  names (each asks for up to a quarter of the width); with less than 24
  units of radius the names and ring values go. Nothing of the layout
  depends on the values but the rim, and a `Y.Domain` fixes that. A value
  past the rim is drawn on it. A row lists every series, `"–"` for a
  missing value; its anchor is the spoke's end. Table: a row per spoke, a
  column per series. Description: `"Radar chart with 2 series: 2025, 2026,
  over 6 spokes: Speed, Power, …. Values 45 to 90, on one scale from 0 to
  100 for every spoke. 1 value past the rim. 1 value missing."`
- **Units (`Units`, W8).** Rows, names and bands are a horizontal chart's
  (`layoutRows`, `rowBand`): `path.hp-hit` per category, before the series,
  titled `"Engineering: Women 37 people, Men 52 people"`. Per series, one
  `path.hp-units` per category, without an id, holding one closed subpath
  per icon and titled `"Women · Engineering: 37 people"`; a value that
  draws none keeps the path, without a `d`. The icons of the next series
  follow in the row. `units.icons` is the one place that counts them: the
  value over `Per`, to the nearest whole number, halves up, with a
  tolerance of 1e-12 of the quotient so that 0.35 at 0.1 an icon is the 4
  it is on paper. A row is a line of tens, as many as fit, with half a
  pitch after each ten; the pitch is `round(1.25 × FontSize) + 3` (18 at
  12) at most and 6 at least, whole, and the same for all rows. When the
  rows need more than 1,000 icons, or no pitch fits the longest, `Per` goes
  up to the next 1, 2 or 5 times a power of ten until they do; it never
  goes up for a row's only icon. Without a `Height` a row has room for two
  lines of icons at the full pitch and its name, whatever its value; but a
  raised `Per` brings a legend, or a key more in it, and the chart grows by
  that row, so a live chart whose counts can outgrow their icons sets
  `Height`, or a `Per` they do not outgrow. The legend has a key in
  the icon's shape per series (`legendEntry.icon`) and, when an icon is not
  1, one in the neutral ink reading `"= 10 people"` (`elChart.keys`; in
  `Y.Format`, or as a plain number where that gives the text of the next
  number with a digit less, `aroundStep`), also in a chart of one series; since its text can change with `Per`, the
  layout measures the header again (`layoutElHeader`). Tooltips, titles and
  the table give the value. Table: a row per category, a column per series.
  Description: `"Unit chart with 2 series: Women, Men, over 3 categories
  from Engineering to Support. Each icon is 10 people; counts are rounded
  to the nearest icon. Values 3 to 52 people. 1 value too small for an
  icon. 1 value missing."`, with `", raised from 1 so that the icons fit"`
  after a raised `Per`, and the rounding only when a value was rounded.
- **Text in `hp-labels`.** Direct labels are `<text class="hp-label hp-direct">`,
  Dot labels `<text class="hp-label hp-dot-label">` (holding
  `Dot.LabelFormat`'s text where it is set; a point whose text is `""`
  has none, and no other element changes), and end dots
  `<circle class="hp-end hp-s{slot} [{Class}]">`. Tick labels are `text.hp-tick`
  (on a band axis, `X.CategoryFormat`'s text where it is set; a band whose
  label is `""` or thinned away has none, and no other element changes;
  with `X.WrapLabels` a wrapped label is one `text.hp-tick` holding a
  `tspan` per line, each with its own `x` and `y` through `svg.N`, the
  `text` keeping the first line's, and a staggered label is a one-line
  `text.hp-tick` with the second row's `y`: additive in spec 1, spec §3.3), legend
  entries `g.hp-legend-item` holding a key (`.hp-key.hp-s{slot}`, then the
  series' `Class`), a
  `text.hp-legend-label` and, when the name was truncated, a `<title>` with the
  full name. Rules are `line.hp-rule` plus `text.hp-rule-label`, and the baseline
  is `line.hp-baseline` inside `hp-axis-x`, left out when `X.NoLine` is set
  (a rink's boards are its bottom edge; `Y.NoLine` is ignored, as
  `X.NoGrid` is).
- **Dot radius (`Dot.Radius`, `EndRadius`; released in v0.8.0).** A plain dot's
  `circle.hp-dot` and an end dot's `circle.hp-end` write `r` through
  `svg.N`, so the default writes `r="4"` exactly as before and `6.5`
  writes `r="6.5"`. Nothing else in the element changes: the ring is
  still `stroke-width="2"` (CSS widens it; see "CSS"), and no class,
  id, attribute or payload field is added. The wire is untouched (spec
  1 never pins `r`), so the fixtures, the Python and Node examples and
  the client are unchanged. A `Line`'s `Points` dots (`circle.hp-dot`
  in its series group) take `Line.PointRadius` the same way (since v0.11.0,
  Puckdelta's request; before it they were always r 4). Legend keys
  (`circle.hp-key`, a fixed 8 px key) and the sparkline's end dot
  (r 2.5) keep their sizes. In mode `xy` the client's
  hit is still 12 CSS px from the centre (24 for touch), which covers a
  dot up to r 9 with its ring; above r 12 a dot has the bubble's known
  limit (its outer part activates nothing, or a nearer centre), and
  the client's focus ring (`circle.hp-focus`, r 7) sits inside any dot
  larger than about r 6, as it does inside a bubble.
- **Type sizes (`TypeSizes`).** The root `<svg>` always carries
  `font-size="{FontSize}"`. A text whose role's size (see "Layout")
  differs from `FontSize` gets a `font-size` attribute, written through
  `svg.Num`, once on a group whose texts are all of that role
  (`g.hp-axis-y` for y ticks, `g.hp-rules` for `RuleY` labels,
  `g.hp-legend` for legend labels; their lines and keys ignore it), and
  otherwise on each text: x tick labels (`g.hp-axis-x` also holds the x
  axis label), axis labels, and the direct, dot, waterfall value and
  annotation labels in the mixed `g.hp-labels`. A text whose
  role's size equals `FontSize` gets none, so a chart
  without `TypeSizes` is byte for byte what it was. It is a presentation
  attribute, never `style=`; the title's `font-size` (`round(1.25 ×
  FontSize)`) is unchanged, and the client never reads font sizes, so a
  group-level attribute does not affect sliding `hp-xa` labels.
- **Author classes (`Class`, v0.4.0).** The normalised `Class` goes wherever
  that series' `hp-s{slot}` goes, after the `hp-*` classes (spec.md §3.3):
  the series group (`hp-series hp-s2 team-tor`), its legend keys
  (`hp-key hp-s2 team-tor`), its end dot (`hp-end hp-s2 team-tor`) and a
  sparkline's `g.hp-s1` (`hp-s1 team-tor`). A waterfall's Increase and
  Decrease keys (`hp-key hp-s1 hp-up team-tor`) and a candle's Up and Down
  keys carry it; the waterfall's Total key (`hp-key hp-total`) does not,
  because total bars are neutral ink, not the series colour. Direct
  labels, dot labels and value labels (`hp-label`, muted text) never carry
  it, and the elements inside a group inherit the group's colour, so they
  are unchanged. The client copies the classes onto tooltip keys (see
  "Tooltip DOM"). Since W13 an annotation's `Class` goes on each rule's
  `line` and each span's `path` (`hp-rule hp-rule-x hp-xa period`,
  `hp-span hp-xa pp-edm`), never on its label. `Chart.Class` goes on the
  root `<svg>` only (`hp hp-anim narrow`; see "Root classes").

## Layout

All in viewBox pixels. FontSize f = 12 by default.

**Type sizes.** Each kind of chart text has a role size: `TypeSizes`' field
for that role, or f when the field is zero. Every measurement of a text
(its width through `internal/textwidth`, its height and the gaps derived
from it) uses its own role's size, so a chart without a visible title
whose roles are all 16 at f = 12 has the same geometry as one at f = 16
with no `TypeSizes`; only the `font-size` attributes differ (a visible
title, sized from f, would also move the plot's top). The roles and what
each size drives:

| Role (field) | Texts | Measurements |
|---|---|---|
| tick (`Tick`) | `text.hp-tick`, both axes | x tick widths and thinning gap `max(6, size)`, the bottom row `size + 10` (and `X.WrapLabels`' second row `size + 2`), the x tick baseline, the y tick column's width, the right margin's tick overflow |
| axis label (`AxisLabel`) | `hp-xlabel`, `hp-ylabel` | the x label row `size + 8` and its baseline, the y label's row, placement and width |
| legend (`Legend`) | `text.hp-legend-label` | label widths and wrapping, the row height `size + 6` |
| direct label (`DirectLabel`) | `text.hp-direct` | label widths, the collision threshold `size + 2`, the right margin |
| dot label (`DotLabel`) | `text.hp-dot-label`, waterfall value labels | label box height, vertical gap, placement grid cell; whether a waterfall's value labels fit |
| rule label (`RuleLabel`) | `text.hp-rule-label` of `RuleY`, `RuleX`, `SpanX` and `SpanY` | label widths and heights, the annotation labels' top row (baseline at the plot top + size) and their collision boxes |

The title stays `round(1.25 · f)` and the "No data" message (`hp-empty`)
stays at f; neither has a role.

- **Top:** visible title row (if shown), then legend rows (each the legend
  size plus 6 px, wrapped to
  width), then the Y-label row (if set), then 8 px of padding. These header rows
  may take at most half of the height left after the X-axis rows (less the
  padding), so a short or narrow chart with many series keeps a plot. Rows that do
  not fit are dropped whole: first the legend (after retrying with names
  truncated to 60 px), then the Y label, then the visible title. The tooltip,
  table and description still name every series.
- **Left:** the widest Y tick label (textwidth estimate at the tick size) + 8 px,
  at least 24 px.
  Y tick labels are right-aligned, `dy="0.32em"`, in muted ink.
- **Bottom:** tick size + 10 for X tick labels, plus axis-label size + 8 for an
  X label (right-aligned under the plot end). With `X.WrapLabels` on a
  visible band X axis, a second row of tick size + 2 under the first,
  whether or not a label uses it (D1): the bottom margin is fixed before
  the band step exists, and a row that came and went with the data would
  move the plot between frames (spec §4.4).
- **Right:** if direct end labels are drawn, the widest label (at the direct-label
  size) + 14, where a label beside an end dot of `EndRadius` r (or, on a
  `Line` with `Points`, its last point's dot of `PointRadius` r) counts as
  `r − 4` px wider (it starts that much further out; see "Direct labels");
  otherwise enough room for the last X tick label's half-width
  overflow, at least 12. With `DirectLabels: DirectLabelsHide` no direct labels
  are planned, so the margin is always the second kind.
- **Y ticks:** `Ticks` or `max(2, round(plotH/50))`. The linear Y domain is the
  extent of every y, base, stacked total, RuleY value and drawable SpanY
  end (W13), and for a
  `Waterfall` every running total, for a `Box` its whisker ends and
  outliers, and for a `Candle` its lows and highs. Include 0 if any bar,
  bin, waterfall or area is present or if `Y.Zero` is set (boxes and candles
  do not force it); then `Nice()`, after which bubbles may widen it
  (see "Bubble padding"). A fixed `Domain` overrides this. With no finite data the domain is [0, 1].
- **X:** linear → extent then `Nice` (after which bubbles may widen it,
  see "Bubble padding"; with a `Bins`, its first edge to its last and the
  other marks' extent, not rounded, so that the bars meet the plot's
  edges); time → exact extent (or `TimeDomain`;
  a `Candle` widens an automatic domain of either kind, see "Candle
  width", and bubbles pad an automatic one, see "Bubble padding"), then drawn through its ends as float64 epoch ms, rounded outward to the
  nearest representable numbers (`timeWire`), which is what `data-hp-x`
  writes, so the attribute describes the drawing exactly (spec.md §4.2). Ends
  at whole milliseconds are exact and unchanged; a domain a few µs wide
  widens by up to one float64 step at each end (about 0.24 µs near 2026), so
  100 ns data fills about half the plot rather than all of it. `scale.Time`
  over the exact extent still places and labels the ticks. A single instant
  is drawn mid-plot with 1 s on each side, and written so; a fixed
  `TimeDomain` with equal ends is one, and what lies at other times is
  drawn at its own place in those two seconds or past them; band → categories in order of first appearance across marks. Band X labels thin
  out to every k-th label when they would collide, and lines and dots on a band
  axis are placed at band centers.
- **Candle width (W3):** over `Categories` a candle takes a single bar's
  width in its band (at most `BarWidth`); on a time or linear axis
  0.6 × the smallest gap between drawn candles (overscan included,
  measured in data units so clamped positions cannot shrink it), at most
  `BarWidth`, so irregular gaps (weekends on a time axis) narrow every
  body; a single candle takes min(`BarWidth`, 0.6 × the plot width); the
  godoc suggests `Categories` for trading days. Below 5 px the chart's
  candles become OHLC bars (see "Visual spec").
- **Candle x edges (W3, the maintainer's decision of 2026-12-03):** when
  a chart with a `Candle` on `Times` or `Floats` has an automatic x
  domain, the domain is widened so that the first and last bodies are
  whole, by pad = half the smallest gap between the x values of drawn
  candles (`candlePad`). A candle that is not drawn (a missing price,
  or prices out of order) does not count toward the gap, but its x
  still counts toward the extent. Time axis: the extent of every x
  value of every series, minus pad and plus pad, exact to the
  nanosecond (half of an odd number of nanoseconds rounds down),
  clamped to years 1 to 9999 UTC. Linear axis: the extent is made nice
  as usual (after `X.Zero` and the widening of a single value), then
  each end moves out only where it falls short, lo = min(nice lo,
  xMin − pad) and hi = max(nice hi, xMax + pad), not rounded again
  (padding before rounding pushed {0, 1, 10} at 220 px to a domain 40
  wide, and every candle into an OHLC bar). No padding with fewer than
  two drawn candles, on `Categories`, or when `X.Domain` or
  `X.TimeDomain` is set: those are used exactly as given, which is what
  live sliding windows rely on. The description and the ticks name the
  padded domain: the `candle_ohlc` golden's daily candles start on
  Mar 1 and its description says "from Feb 2026", because the pad
  reaches back to Feb 28 at noon.
- **Bin edges (W14):** each edge maps to a pixel once, for the two bars
  that share it, and a bar runs between its edges less 0.5 px at each end,
  so intervals are 1 px apart; when they are under 3 px wide there is no
  gap, which would take a third of the ink. Several `Bins` split the
  interval evenly in mark order, 1 px apart (none under 3 px each), with
  a fifth of the interval, at most 8 px, between intervals, so that one
  interval's bars read as a group; or they stack
  (`Stack`), positive values upward and negative ones downward, 2 px apart
  as bars are. `writeBins` never reaches the bars' rounding, which goes by
  category (`computeEdges`).
- **Annotation extents (W13, the maintainer's decision of 2026-12-04):**
  annotations join the automatic domains, as `RuleY` always has: every
  `RuleX` value and `SpanX` end joins the automatic x extent (before
  `Nice` on a linear axis), and every `SpanY` end the y extent, so one
  rule for all four. A far-off marker therefore widens the chart; a page
  that does not want that sets the domain. On `Categories` annotations add
  no categories, and a chart whose data marks have no x values draws no
  x annotations. An explicit `X.Domain`,
  `X.TimeDomain` or `Y.Domain` is kept exactly: an annotation outside it
  is clipped, not drawn wider, and has no label (see "Annotations" under
  "Output structure"). A live sliding window, which sets
  `X.TimeDomain`, keeps its domain however its rules move. A `Shape`
  joins both automatic extents by the bounding boxes of the figures it
  draws, so shapes alone set the domains of a chart without data; a shot
  map fixes both anyway, as `EqualScale` requires.
- **Log axes (`Axis.Log`, W12; `logaxis.go`, `scale.Log`).** Either
  numeric axis can be base-10 logarithmic. What that means for each part:
  - *Values at or below zero* have no place. `dropNonPositive` makes them
    NaN in copies of the columns before edges, extents and layout look at
    them, so they are missing everywhere, never an error and never drawn
    at the plot's edge. The description says how many: points, candles
    with such a price, box samples and box summaries each in their own
    words. It counts only points a linear axis would have drawn: a point
    left out for its y counts when its x lies inside the x domain, one
    left out for its x always does. A caller's own `Description` replaces
    it.
  - *Marks on log Y:* `Line`, `Dot` (bubbles and symbols too), `Dumbbell`, `Box`
    and `Candle`, whose marks are positions. A `Box` takes its quartiles, whiskers and
    count from its samples above zero, as values (not of their
    logarithms). `Bar`, `Bins`, `Diverging`, `Area` (with a `Base` or
    stacked too) and `Waterfall` are lengths from zero, which a log axis does not have, so
    they are errors: `hyperplot: mark 0 (Bar "x"): bars need a linear Y
    axis; a log axis has no zero`.
  - *Marks on log X:* `Line`, `Area` (stacking runs along the linear y)
    and `Dot`, over `Floats`; `Times` and `Categories` are errors, judged
    on the column's type so that a live chart does not fail on its first
    point. `Candle` is an error: a body has one width in data units, which
    a log axis would draw uneven; so is `Bins`, whose intervals are even
    for the pointer's sake (`hyperplot: mark 0 (Bins "n"): bins need a linear X
    axis; a log axis would not draw them evenly wide`). Buckets that grow
    by a factor go in a `Bar` over `Categories`.
  - `Cells`, `Shape` and `EqualScale` need linear axes, and `Log` with
    `Zero` is an error. A `Radar` is an error too: a log scale has
    no zero for its center. A `Pie`, a `Treemap`, a `Gauge`, a `Heatmap` and `Units` have no numeric axes, so they ignore `Log` as they
    ignore the rest of `Axis`, but not an `Axis` that is wrong in itself
    (`Log` with `Zero`, a `Domain` from 0). `checkLog` lists the marks that may, so a new mark
    is refused until someone has worked it out (`TestLogMarks` counts its
    table against `markTypes`).
  - *Annotations:* a `RuleY` or `RuleX` at or below zero is not drawn; a
    `SpanY` or `SpanX` that starts there is drawn from the plot's edge,
    and only its other end joins the extent; one wholly there is not
    drawn.
  - *Domain:* a fixed one must be positive (`hyperplot: Y axis: a log
    scale needs a positive Domain, got [0, 100]`) and wider than one part
    in a million (`minLogRatio`), since the logarithms of closer ends keep
    too few digits for `data-hp-*` to describe the drawing. An automatic
    one is rounded outward to 1, 2 or 5 times a power of ten (120 to 480
    becomes 100 to 500); values that close together, or one value, first
    get half a decade each way; none gives 1 to 10.
  - *Ticks* (`scale.Log.Ticks(count)`): within a decade, the linear
    ticks; up to three decades, 1, 2 and 5 per decade while they number at
    most 2·count; otherwise powers of ten, every k-th for the smallest k
    leaving at most 1.5·count steps, so that 1 to 1,000 on a 72 px plot
    keeps 1, 10, 100 and 1K. Labels use the compact format. On y the count
    is lowered until the labels are their height apart (`logYTicks`), as
    ticks crowd toward the top of a decade, and then every k-th is drawn;
    neither leaves fewer than two of them.
  - *Bubble padding* works in decades (`bubbleFitLog`), with no zero to
    stop at, and an end it moves is rounded outward to three significant
    digits, so the domain does not hang on the last bit of a power.
  - *Client:* nothing changed. It reads positions from the payload, so
    hover, keyboard and select work on both axes, and it never reads
    `data-hp-y`, so a log-y chart slides and brushes. A `log` x is
    outcome `none` (`unsupported`) and cannot be brushed, by pointer or
    keyboard. A live chart that moves a log x window with `Animate` gets
    the stylesheet's transitions, which move dots to their places but can
    make a line wobble (spec.md §6.8.2): leave `Animate` unset there.
- **Equal scale (`Chart.EqualScale`).** One x unit spans as many pixels
  as one y unit, for data in physical units (a rink, a court, a floor
  plan). It needs `X.Domain` and `Y.Domain` (so `Nice` cannot round them
  apart: ±42.5 would become ±50) and a linear x (`Floats`, or no x values
  yet). It is applied last and only ever shrinks the plot, which is
  centred in the space the usual layout gave it; the chart's `Width`
  and `Height` stay as given, so the margins widen (the plot letterboxes
  under `hp-w`-only autosizing, spec.md §4.6). With `kx = (r−l)/(x1−x0)`
  and `ky = (b−t)/(y1−y0)` after the usual layout (`equalscale.go`):
  - **y branch (`ky > kx`):** the plot is too tall. The layout runs
    again from the plan as it was before the first, with the plot inset
    at its top and bottom by equal amounts to the height `kx·(y1−y0)`
    (the inset applies after `layoutHeader`, which budgets the header
    from the bottom, so it never drops the legend). That re-run
    recomputes everything derived from the plot's height: the Y ticks,
    and with them the left margin, the X tick and X label rows (moved up
    with the bottom, the tick labels still `tick size + 4` below the
    plot), the direct labels and the x pass. Should wider Y tick labels
    move the left edge right, `kx` falls below `ky` again, so the pass
    repeats (at most 8 times) with the left margin never narrower than
    the last pass's, until the two agree; a pass whose Y labels came out
    narrower leaves `kx > ky`, which the x branch finishes.
  - **x branch (`kx > ky`):** the plot narrows about its centre to the
    width `ky·(x1−x0)`; the x scale, its tick labels (anchored and
    thinned again), the X label's truncation and every position are
    recomputed (`finishX`). Nothing on the y side depends on the plot's
    left or right edge, except that the Y tick labels are drawn at the
    left edge, so they follow it.
  - The two agree to within 10⁻⁹ of each other, far below the two
    decimals `data-hp-plot` writes; `TestEqualScale` reads `data-hp-plot`,
    `data-hp-x` and `data-hp-y` back from the output and checks them to
    2 decimals in both branches, with axes shown and hidden, a legend, a
    pass that repeats, no x values yet, bubbles (refitted to the final
    plot: their radius cap follows the plot's shorter side) and reversed
    domains. Bubbles never re-lay out for `EqualScale`: they refit only
    automatic domains, and it requires fixed ones.
  - **1 px floor.** Neither branch takes the plot below 1 px: the y
    pass caps its inset so the plot keeps 1 px of height about the same
    middle (`layout.go`), and the x branch keeps 1 px of width about the
    same centre. Where the equal size would be smaller (domains of very
    different spans in a small chart: x 0 to 1 against y 0 to 1000 at
    640 × 320, or x 0 to 1000 against y 0 to 1), the plot stops at 1 px
    and `kx` and `ky` stay unequal, so circles there are ellipses,
    without an error. An empty plot box would break spec.md §4.2 (the
    fuzz test found one: a plot narrower than the 0.01 px that
    `data-hp-plot`'s two decimals show had its left and right equal);
    `TestEqualScaleFloor` and the Python and Node ports' tests check
    both floors.
  - No wire change: `data-hp-plot` describes whatever box the server
    picks (spec.md §4.2).
- **Bubble padding (W4, pinned; fit after rounding since v0.8.1, the
  maintainer's decision of 2026-12-09; the Python and Node examples use
  the same rule):** automatic domains make room for the bubbles: y, and x
  when it is linear or time. `Categories` are never changed, and a fixed
  `X.Domain`, `X.TimeDomain` or `Y.Domain` is kept exactly (the clip cuts
  what is outside). Non-iterative:
  1. Lay the chart out once as usual, without regard to bubbles. From it
     take, per axis: `P`, the plot's length along it (the plot width for
     x, the plot height for y); every drawn bubble's value `v_i` on it
     (finite, with a finite size and a radius over 0) and radius `r_i` in
     px in that box (with the quarter-of-the-shorter-side clamp), and
     `R`, the largest radius; and on a linear axis the automatic domain
     as that layout drew it, `[n0, n1]`, after the `Zero` rules, the
     one-point widening and `Nice` (the examples: their whole-step
     rounding), with `S = n1 − n0`. With no bubble drawn, or `R` 0,
     nothing changes.
  2. Linear axis (x or y), the fit test: when every bubble has
     `v_i − r_i·S/P ≥ n0` and `v_i + r_i·S/P ≤ n1`, `[n0, n1]` is kept,
     round ends and all.
  3. Otherwise `lo = min(n0, min_i(v_i − r_i·S/(P − 2R)))` and
     `hi = max(n1, max_i(v_i + r_i·S/(P − 2R)))`, evaluated left to right
     in float64 as written (`r_i·S` first, then the division), and the
     fit test likewise (`P − 2R ≥ P/2 > 0` because of the clamp). Once
     any bubble fails the test, every bubble is measured with this wider
     margin `S/(P − 2R)`, so an end moves out only past the bubbles that
     reach beyond it at that margin; an end no bubble reaches stays put,
     and a large bubble mid-range moves neither.
  4. Never across zero: when `n0 ≥ 0`, `lo = max(lo, 0)`; when `n1 ≤ 0`,
     `hi = min(hi, 0)`. A bubble at such an end is cut by the plot's
     edge, which is accepted: all-positive data keeps its zero baseline.
  5. `[lo, hi]` is not rounded again (no `Nice`, no whole-step widening):
     its ends may be unround, as a `Candle`'s padded x domain is. Its
     ticks keep the first layout's step: `step` is the tick step that
     layout drew `[n0, n1]` with (at that layout's tick count), and the
     ticks are every multiple `i·step` with `lo ≤ i·step ≤ hi`, `i` an
     integer, ascending, computed as the usual ticks are (for a step
     below 1, `i/k` with `k = round(1/step)`, so decimal ticks stay
     exact: 0.3, not 0.30000000000000004). Since `[lo, hi]` holds
     `[n0, n1]`, every tick the first layout drew is among them, the
     same value, plus any multiples in the extension. A step chosen
     afresh for the wider, unround span would often be larger than the
     first one while the plot is short, and then no multiple of it, or
     only one, might fall inside `[lo, hi]`: a 320 × 120 chart with y
     −55.9 to 34.2, whose first layout draws −100, 0 and 100, would get
     the single label "0", and the ports none at all on some short or
     narrow plots.
     The same step on a domain up to about twice as wide puts up to
     about twice as many multiples into the same plot, which on a short
     one stacks the labels (a 36 px plot, 320 × 124 with a title, drew
     20 to 120 by 20, 7.2 px apart). So they are thinned: with `m`
     multiples (when there are more than two) and `g` the distance in px
     between neighbours in the final layout (`P · step / (hi − lo)`),
     `every` is the smallest whole number with `every · g ≥ room`, but at
     most `m − 1`, and the ticks are the multiples of `every · step`
     (those whose `i` is a multiple of `every`, the same values: every
     `every`-th multiple in the phase of zero's index) when they number
     `⌈m / every⌉`, as many as any choice of every `every`-th multiple
     can, or when zero is one of the `m` multiples and they number at
     least two, so that zero stays a tick even at one label fewer (a 320
     × 129 chart with a title whose y multiples −0.02 to 0.06 by 0.02 sit
     under 12 px apart draws 0 and 0.04, not −0.02, 0.02 and 0.06);
     otherwise they are every `every`-th multiple from the lowest, as
     usual x labels are thinned, which keeps one more, and at least two
     (a 320 × 120 chart whose y −0.05, 0 and 0.05 would sit 10.46 px
     apart draws −0.05 and 0.05: the multiples of 0.1 are 0 alone, fewer
     than two, so there zero is not drawn). Never fewer than two: when
     even the lowest and the highest crowd, both are drawn. On y, ticks,
     gridlines and labels alike, `room` is the tick font size (12 px by
     default), so that no two labels' boxes overlap, about as close as
     Go's usual layout sets y labels on a short plot: that 36 px plot
     draws 40, 80 and 120, 14.4 px apart. On x the rule applies in Go,
     Python and Node alike, with `room` the widest label's width plus a
     gap: in Go the width `textwidth` measures for the multiples' labels
     at the tick size, formatted as all of them would be, plus the gap
     Go keeps between x labels, `max(6, f)` (12 px by default), measured
     in the plot of the pass that draws them (the right margin's two
     passes, see "Layout"); in Python and Node an estimate, 7 px a
     character in Python and 6.6 in Node, + 12 px. In Go an edge label
     whose centred box would leave the chart is anchored at its end and
     reaches up to half its width further in, so when Go's usual
     thinning would still drop one of the labels the rule drew, `room`
     grows by half the widest label, which clears them whenever more
     than two are drawn; Go does not thin these labels again (that
     thinning keeps every k-th label from the first, ignores zero, and
     keeps one of two that crowd). When the labels so drawn still
     overlap (in practice two, the edge one anchored, with `every` at its
     cap `m − 1`), Go alone goes on (the Python and Node examples centre
     every x label, so theirs overlap only when even the lowest and the
     highest do):
     the ticks are the rule's choice for another `every`, from 1 to
     `m − 1`, the smallest whose labels, drawn as they would be, clear
     each other by the gap, or failing that the one whose labels leave
     the most space between them, 0 px or more (the smaller `every` on a
     tie). A 110 × 158 chart with a title and `X.Ticks` 8 whose sixteen
     multiples run −0.038 to −0.008 by 0.002 would draw −0.038 and
     −0.008, the latter anchored at its end and overlapping the former
     by 5.4 px; it draws −0.038 and −0.012 (every 13th from the lowest),
     with 10.5 px between the labels. When every choice overlaps (a 28 px plot whose labels
     are 49 px wide), the lowest and the highest are drawn, overlapping,
     rather than one alone: never fewer than two. Only the rule's
     choices are tried, so a pair that is neither (a 128 px chart whose
     14.8K and 15.4K would clear, every third from the lowest, where the
     rule's every 3 draws the multiples of 600, 15.0K and 15.6K) is not
     drawn. So the first layout's ticks that the
     thinning keeps are drawn again, all of them when nothing crowds, and
     a narrow plot keeps two labels where Go's usual thinning would keep
     one (a 124 × 120 chart with a title whose x −0.005, 0 and 0.005 sit
     19.4 px apart, their labels 38.5 px wide, draws −0.005 and 0.005,
     not −0.005 alone).
     A kept axis (step 2) is unchanged, its ticks chosen as usual and
     never thinned by this rule. A result with an end that
     is not a valid value (NaN, ±Inf or beyond ±1e300, see `valid()`)
     keeps `[n0, n1]`.
  6. Time axis: each end moves out by `span · R / (P − 2R)`, with `span`
     the exact automatic extent; a time axis has no one-point widening,
     so one instant is not padded. The pad is a duration, computed
     exactly and rounded down to the nanosecond (Python's to the
     microsecond, rounding down, and Node's to the millisecond, as for
     candles).
  7. When a domain changed, the chart is laid out again, with each
     automatic linear domain drawn exactly as steps 2 to 5 left it (one
     that fit keeps the first layout's `[n0, n1]`, so the second
     layout's margins do not round it afresh; one that moved keeps the
     first layout's tick step, step 5). There is no further
     iteration: the final radii use the final plot box and its clamp,
     and its margins may move the plot a little, so a bubble may sit a
     pixel or so past the exact edge, which the clip's 6 px padding
     covers.

  The trade-off, accepted as for candles: at the fit threshold the
  domain jumps from its round ends to extended ones, so a live chart
  whose bubble drifts toward an edge may see its axis change from
  round to unround ends (its ticks stay, at the same step, with more
  where the domain grew, or every k-th of them on a plot too short for
  all). Before v0.8.1 each end of the unrounded
  domain moved out by `span · R / (P − 2R)` for the largest `R`
  wherever that bubble was, then `Nice` rounded the result outward,
  which in a short plot ratcheted the domain far past the data (the
  charttypes tile at 320 × 160: 0 to 600 for data 130 to 330, and with
  `Y.Zero` −500 to 500 for all-positive data).
- **Crisp lines:** 1 px gridlines and baselines sit on half-pixels (`round(y)+0.5`).
- **Baseline:** draw a 1 px axis-color line at y=0 if 0 is in the domain and any bar,
  bin, waterfall or area exists, otherwise at the plot bottom. The gridline it covers is skipped.
- **Dots on lines** (`snapDots`, `plot/dotsnap.go`): a crisp line sits up to
  1 px from where its value maps (`round(v)+0.5 − v` is in (0, 1]), so a
  dot at its value would sit beside it (Puckdelta: goal markers at 0 on
  an area chart with a `RuleY` at 0, 1 px off at 2×). A `Dot`'s point
  (plain or bubble) is drawn on the line as drawn, in y only, when its y
  value equals the `Y` of a `RuleY` inside the Y domain, or is 0 where
  the baseline is the zero line and drawn (not `X.NoLine`). Values are
  compared exactly, never by pixel distance. The snap runs once at the
  end of the build, after `annotLayout`, on the plan's own `pyHi`, so the
  circle, its `<title>`-bearing element, the hover point (`pts`, mode
  `xy`), dot labels and their obstacles and `LabelsAvoidLines`' rule
  test all read the same centre. `snapDots` keeps each move (`snapY`),
  and a dot label's fit to the plot (`labelFits`) is tested where the
  position would be around the mapped point (`dotLabelItem.fits`), so
  the label moves rigidly with its dot: a dot at the bottom of the Y
  domain moves half a pixel below the plot (the bottom is usually a
  whole number) and would otherwise lose its right-hand spot to
  `labelFits`' bottom limit. No point moves in x, not even one at a
  `RuleX` value: spec.md §4.2 says a row's key maps through `data-hp-x`
  to where the row is drawn (its `pts` x in mode `xy`, within 0.05), and
  a point moved onto a vertical rule's line would break that (the
  maintainer chose y only over a §4.2 exception; see the Roadmap).
  Out of scope: the baseline at the plot bottom (a scatter's point at
  the domain's lower end would move, and with it the `scatter-xy`
  fixture, whose bytes the Python and Node servers and the client tests
  reproduce), gridlines and ticks (faint lines, much churn), and a
  `Line`'s `Points` and end dots (the line itself passes through the
  exact position). §4.2's "a key lands where its row is drawn" is about
  the key, an x value, so the y snap needs no spec change. Charts with
  no dot on a `RuleY` or a zero baseline render byte for byte as before.
- No tick marks; the gridlines and labels are enough.

Details settled during implementation:

- **Standalone** charts get a 16 px margin on every side (the title, legend and
  axes sit inside it) because they are drawn on their own background.
- **Title row** is `round(1.25·f)` px text plus 10 px. Long titles, legend names
  (max 200 px), axis labels, rule labels, band labels (max 160 px) and direct
  labels (max a quarter of the width) are truncated with an ellipsis (spaces
  before it are dropped: "6:06…", not "6:06 …"). When
  band labels would need thinning but truncating each to its band step (less
  the label gap, and at least 40 px) lets every band keep a label, they are
  truncated to the step instead, so one long category cannot hide its
  neighbors. They are never both truncated to the step and thinned.
- **Wrapped and staggered band labels (`X.WrapLabels`).** With it set
  on a visible band X axis the cascade is, first that fits: (1) whole
  labels up to 160 px on one row; (2) wrapped: each label wider than the
  step less the gap splits once, at the break whose wider line is the
  shortest (the earliest of equals), after a run of spaces (dropped) or
  after an en dash "–" (kept on line 1, spaces after it dropped), never
  at a hyphen or a no-break space (D2), and never leaving a line empty;
  each line is truncated to 160 px, and a label with no break stays on
  one line; (3) staggered: the whole one-line labels, odd band indices
  on the second row (the row follows the band, so a `""` band leaves a
  gap on its row rather than shifting its neighbors), checked row by
  row on anchored extents; (4) truncated to the step less the gap, when
  that is at least 40 px; (5) otherwise the wrapped labels of (2),
  thinned in `finishX` (by `thinKeep` with `X.KeepTick`), narrower than
  one line, so fewer bands drop. Results (1) to (4) are marked spaced,
  and `finishX` anchors them without thinning (as for an extended linear
  axis): its one-row `thin` would undo a stagger, and for (1) and (4) it
  was a no-op anyway. Labels that fit whole render as without the
  option, a row higher (the plot is `size + 2` shorter); labels that
  were truncated wrap or stagger instead, and one over-long label among
  short ones staggers the whole axis rather than losing characters (the
  godoc says so). A wrapped label's lines are `tspan`s of one `text` (see
  "Output structure"), so a morph still matches ticks by position. At a
  space break the text content runs the lines together ("Wrap around"
  reads "Wraparound"; an en dash break keeps "10–20 ft"), which nothing
  reads (`g.hp-axis-x` is
  `aria-hidden`, and the client and its companions never read band tick
  text). Puckdelta's presets (`wrap_test.go`): at 366 × 220 (Tick 12)
  the shot types Wrist, Snap, Slap, Backhand, Tip-in, Deflected,
  Wrap-around and Poke, thinned to four today, all show whole,
  staggered; at 640 × 280 with Tick 16, "Back…", "Defle…" and "Wrap…"
  stagger whole instead; the wide distance labels ("0–10 ft", …) fit
  whole at 640 and, at 366, wrap after the en dash ("10–" over "20 ft")
  where they are wider than the step. Only the X axis of a band chart
  uses it; on Y, time and numeric axes and with `X.Hide` it changes no
  byte (`TestWrapLabelsElsewhereIsIdentical`, over every golden).
- **Band tick labels apart from their keys (`X.CategoryFormat`).** With
  it set, a band's tick label is the text it returns for the category
  (through `validText`), and everything above applies to that text, not
  to the category: it is measured, truncated to 160 px or to the step,
  and thinned as a category is. A `""` label draws nothing on its band,
  and neither the cascade's trials nor thinning see it, so its
  neighbors may use the room. Two categories may share a label. The
  function is called once per category, in category order, while the
  plan is built (layout may run twice, and `Table()` builds its own
  plan), and not at all with `X.Hide`; ids, row keys `k`, tooltips,
  `<title>`, the table and the description keep the category
  (`TestCategoryFormatKeepsTheKey`: everything outside `g.hp-axis-x`
  and the table are byte for byte the same with and without it).
- **Time tick labels** use `scale.Time.TickFormatFor(count)`: when ticks are
  finer than a month, the first of a month reads "Mar 1", not "Mar", which
  among "Mar 3, Mar 5" looked like a label missing its day.
- **Empty charts** (no series with a valid value) draw "No data" in muted ink
  at the plot's center, `text.hp-label.hp-empty` in `hp-labels`, unless
  `Chart.NoEmptyText` leaves it out (spec.md §3.3 makes it a MAY) for a
  page that shows the empty state its own way, such as Puckdelta's empty
  rink; the description still says "No data." (`TestNoEmptyText`, golden
  `rink_empty`).
- **Hidden Y labels** leave an 8 px left margin. The left margin is capped at half
  the width and the right margin at a third, so tiny charts still have a plot.
- **X label thinning** applies to every x kind, not only bands: keep every k-th
  label for the smallest k at which kept labels are at least `max(6, f)` px apart
  (f being the tick size). A linear x domain the bubbles extended is the
  exception: its ticks are thinned by the rule of "Bubble padding" step 5
  instead, and not again.
  On a band axis with `X.KeepTick` set, this final thinning (reached only
  when whole labels need it and truncating to the step is not tried, its
  width being under 40 px, or needs it too) never drops a label for an
  unkept one. The truncation trials ask only whether every label fits
  (`rowsClear`, the test `wrapLabels` uses), and where every label fits
  thinning with keeps draws them all, as thinning without does, so keeps
  cannot change a trial (`TestKeepTickTruncateTrial`). `KeepTick`
  is evaluated once per category while the plan is built, on the
  category, not its label. If every label fits, or no label is
  kept, the result is exactly the rule above. Otherwise the kept labels
  are drawn, except where two of them collide, and there the later
  wins (`keepClear`): from the last kept label to the first, each is
  drawn if it clears the last one drawn by the gap (and so every drawn
  label after it), so the gap always holds. The last kept label is
  always drawn, and so is every kept label that collides with no other
  kept label; of a chain of kept labels that each collide with the next,
  the last is drawn and then, leftwards, each that clears it. This is
  one comparison per kept label, and it does not promise the most
  labels (one wide late label can cost two narrow earlier ones). On the
  geometry of Puckdelta's lead chart (14 bands at 366 px, Tick 12, kept
  period ends "P1", "P2", "P3" and "OT", only the last two colliding,
  about 23.5 px apart; `TestKeepTickPuckdelta` rebuilds it on made-up keys)
  it draws "P1", "P2" and "OT"; thinning the kept labels every k-th
  from the first, as v0.11.0 did, drew "P1" and "P3", dropping "P2",
  which collided with nothing. A kept label dropped there is not
  drawn at all, nor counted among the unkept labels of the run around
  it. Each run of unkept labels between
  two drawn kept labels (or one and an end of the axis) is thinned on
  its own: from the first label that clears the kept label on its left
  by the gap, keep every k-th label for the smallest k ≥ 1 at which they
  clear each other, stopping before the first one that does not clear
  the kept label on its right; a run whose first label does not clear
  it draws nothing. Spacing may change across a kept label (it is the
  anchor), and the axis may draw fewer labels than without keeps (5
  against 6 for a game's goals and period ends at 480 px,
  `ExampleAxis_keepTick`). Each k stops at its first collision, so a run
  of n labels costs O(n log n) comparisons, as plain thinning does
  (`TestThinKeepWork`: 10,000 labels in nine shapes, under 4·n·log2 n).
  With `X.WrapLabels` this final thinning sees only the wrapped one-row
  fallback (step 5 above): the labels the cascade spaced are not thinned
  again.
  The search starts at k = 1 rather than at the spike's
  `ceil((widest + gap) / step)`, which assumes even widths and one label
  per band; blank bands and edge anchoring break both.
  Edge labels whose centered box would leave the chart are anchored `start`/`end`.
  The right margin is measured in a first pass and widened (up to a quarter of the
  width) so the last tick label usually fits centered.
- **Degenerate domains:** a span narrower than 1e-12 of the values' magnitude is
  flat; a flat domain is padded by 10% of its value (±1 at zero), so a flat series
  sits mid-plot. All-zero bars or areas get [0, 1]. A failed `Nice` keeps the raw
  domain.
- **Clip path:** the clip rect is the plot area grown by an overhang on each side,
  so dots and round caps on the plot edge are not cut in half. The overhang is
  `max(6, min(R + 2, 12))`, where R is the largest `Radius` of a plain `Dot`
  or `PointRadius` of a `Line` with `Points` (4 when every one is smaller, or
  there is none); a `Dot` with symbols counts the reach of the widest one its
  `Symbol` or `Symbols` names, 1.253 or 1.555 times its `Radius` (see "Visual
  spec", Dot symbols). It is 6 px by default and for dots up to
  r 4, 11 px for an r 9 dot, and at most 12 px. The `+ 2` keeps a dot on the edge
  whole with a ring up to 4 px wide (the stroke reaches half its width past r).
  The cap keeps that true up to r 10; a larger dot on the edge is cut there, as a
  bubble is. The cap exists because the one clip rect clips all of `g.hp-marks`
  and `g.hp-annot`: whatever the overhang, every line, area, bar and annotation
  outside a fixed domain, and any overscan point (spec.md §4.4), shows that far
  past the plot, into the header, legend row and tick column, so a dot larger
  than r 4 doubles that spill at most (12 px against 6). Keep `Radius` small on
  charts with fixed domains or annotations. It follows the marks, not the
  data, so a live chart's clip rect does not move as points come and go (it may
  with `Dot.Symbols`, by at most 6 px outside the plot, when the only triangle
  comes or goes). In a
  chart with a `Bins` and no plain dots the overhang is 1 px (`binClip`): bars that
  fill the plot from edge to edge would show the bucket that has left a sliding
  window as a sliver past the axis, and 1 px keeps a 2 px line or a rule on the
  plot's edge whole. Bubbles do
  not count (the plot's edge cuts them by design, see "Bubble padding"), nor do end
  dots, which are drawn in `hp-labels`, outside the clip. A `Line`'s `Points`
  dots count since `PointRadius` (they are plain dots in `g.hp-marks`; at the
  default r 4 they add nothing). Plain dots never widen the domains, only the clip: marks outside a
  fixed domain may show up to the overhang past the plot edge, and a large dot on
  the plot's top or left edge may reach into the header rows or the y tick column,
  since the margins are not widened for it. Dot-label placement keeps its 6 px
  bounds (labels within the plot horizontally, within 6 px of it vertically; a dot
  whose centre lies more than 6 px outside the plot gets no label and is no
  obstacle); its collision grid reaches past the clip rect by R.
- **Pixel clamp:** mapped coordinates are clamped to ±1e6 px so far-out values in
  a fixed domain cannot produce huge numbers.
- **Dot radius (`Dot.Radius`, `PointRadius`, `EndRadius`).** Every quantity that depends on a
  dot's radius uses the real one and is written as the old expression plus
  `(r − 4)`, so the default adds an exact 0 and every chart without the fields
  is byte for byte what it was: a dot label sits `r + 3` px from its dot (W4's
  rule, now with the plain dot's own r), each dot's label obstacle is `r + 0.5`,
  a direct label starts `8 + (r − 4)` px right of its line's last point (r the
  `EndRadius`, or for a `Line` with `Points`, which has no end dot, its
  `PointRadius`), the right margin reserves the
  same `r − 4` more, and the clip overhang is as above. Because the right
  margin is capped at a third of the chart, a direct label beside an end dot
  (or a last `Points` dot) larger than r 4 is truncated to `min(maxW, cw/3 − 8 − (r − 4))` (cw the
  chart's width, maxW the usual `max(40, cw/4)`), so it still ends inside the
  chart; on a narrow chart that may leave only "…", and with no room even for
  that no direct labels are drawn (the legend, unless hidden, still names the
  series). At r 4 and below the truncation is the old `maxW`, so the default is
  unchanged, including its known overflow (see "Roadmap"): a label is never
  truncated below 40 px, and 40 px plus the 8 px offset can exceed the margin's
  cap of a third of the chart, so a long label passes the right edge on charts
  narrower than about 130 px. An end dot on the plot's
  right edge above r 11 (with its 2 px ring) reaches past the minimum right
  margin (12 px) when no direct labels are drawn; the margin is not widened for
  it, as it is not for plain dots.

**Horizontal charts and funnels** (W6, `layoutTurned`, `layoutRows`):

- *Height.* With `Height` 0 the chart is as tall as its rows need: header,
  rows and axis, clamped to [50, 32768]. A row is the tallest of its marks
  side by side at the size their options ask for (bars and boxes `BarWidth`
  each, stacked bars one; a dot its symbol's reach twice; a bubble
  `Bubble.Radius` twice) plus 8, its label plus 6 (two lines with
  `X.WrapLabels`), and 24, a pointer target's least size (WCAG 2.5.8). It
  so depends on the categories, the series and the options, never on the
  values: a live chart keeps its height until a category comes or goes. A
  set `Height` is kept, and the rows share what it leaves.
- *Left margin.* The widest category label plus the tick gap, up to a
  third of the chart; longer labels are cut, or with `X.WrapLabels` first
  split over two lines where the rows have room (step ≥ 2f + 4). Labels are
  never rotated. Rows closer than a label's height thin their labels as a
  band axis does, `X.KeepTick`'s last. `X.Hide` drops the column.
- *Bottom.* The value ticks and then `Y.Label`, as an x axis; the tick
  count follows the width (one per 90 px). A last tick label that spills
  past the plot widens the right margin, as on a time axis.
- *Top.* The header as elsewhere, and with a labelled `RuleY` or `SpanY` a
  row of the rule label's size above the plot, left out of a chart too
  short for it. It depends on the marks' labels, not on where they fall,
  so the plot stays put as the data moves.
- *A funnel* has no axis below it. Its right margin is the widest value
  label plus 8; when that would take half the chart, no value labels are
  drawn. A row whose name is thinned has no value label either.

**Bullets and gauges** (W7): a bullet's ranges are `BarWidth` (24 px)
thick, or what the band leaves, its bar a third of that and its target two
thirds, 3 px along the values; turned, a row is as high as a bar's. A
gauge's arc is the largest that fits the chart's width and its height less
one row of text, so it depends on the chart's size and never on the value;
its ring is a quarter of the radius thick, the value's arc half of that,
centred in it. The value's size shrinks from twice the text size to the
text size to fit the hole; the ends of the scale stand under the ends of
the ring, and the range's name between them, cut to the room there is.
Both show the legend by themselves (`LegendAuto`) when they have a
target or at most three labelled ranges to explain.

**End labels** (W11, `planEndLabels`): the labels of `Line.EndLabels` stay
inside the plot, so that the tick labels beside it keep their place, and
the categories give way to them. Each side needs its widest label and the
gap to the point (8 px, or 22 when a label on that side has moved, for its
leader), at most a third of the plot; half a band beyond the outer
categories is room already, and only what is missing is taken off the
range of the band scale (`scale.Band` over an inset range). A name that
does not fit is cut, or left out where three letters and an ellipsis do
not fit either, before the value is touched: the legend, the tooltip and
the table still give it. The
labels of a side are sorted by their points, and by mark where two are
level, moved to `size + 2` apart by one pass down and one up between the
top and the bottom of the plot, and never dropped: in a plot too low for
all of them they share what there is, and may touch. One that moved more
than 2 px gets a leader. The room depends on the values' text, so the
categories of a live chart can move by a few px when a label gets longer.
Two things are not kept clear of: a label at a category between the outer
ones, where a line starts late or ends early, may cover a point or a label
of the other side when the categories are closer than it is wide, and the
label of a `RuleY`, at the right end of the plot, may meet the labels there.

### Small multiples

A figure of small multiples (W15) is N charts, each complete by itself, with
shared scales, shared colors and plots of one size at one place in their
`svg`s. It is not one chart: spec §3.2 gives a chart one plot, one metadata
and one set of ids. The wire has nothing for it, and the client treats each
panel as any chart; the `multiples` fixture pins what makes panels
comparable, `data-hp-plot`, `data-hp-x`, `data-hp-y` and a name's slot being
the same in all of them. `Align` prepares the charts and the page lays them
out; the [small-multiples recipe](../examples/recipes/small-multiples/) shows
the figure, its one legend, live updates and a brush for all.

`Align(charts, share)` returns copies (the data columns are shared, nothing
of the input is written). It takes 1 to 64 charts. Each is planned as
`Render` would, its plan is read for what the chart alone would draw, and the
answer is written into fields a caller could set:

- **Colors.** A name has one slot in every chart: a chart's pin (`Slot`) if
  it has one, else the lowest free slot in order of first appearance. One
  name pinned to two slots and two names pinned to one are errors that name
  the chart and the mark. More than eight names in all is
  `ErrTooManySeries`, wrapped. A `Pie`'s slices and a `Treemap`'s groups are
  names as a series' is, so "Compute" is one color in a pie and in a line; a
  `Diverging`'s neutral level takes its slot after the others. A `Heatmap`,
  whose colors are its values', takes no slot.
- **Shapes.** A `Dumbbell`'s name has one `Symbol` in every chart too, found
  the same way, since the shape tells the ends of a dumbbell apart without
  color. A chart that sets a `Symbol` keeps it, and one that has the shape
  for another name already picks its own, so that no chart draws two alike.
- **Domains** (`Domain`, `TimeDomain`). The union of the charts' extents as
  they stand before rounding (stacking, zero and symmetry included), rounded
  once. A domain a chart fixes counts as its extent; when the fixed ones hold
  all the rest, their union is used as it is, unrounded. Bubbles need room
  that depends on the scale, so the domain is refitted until it holds
  (at most eight passes; it only grows). A bubble that only zero cuts asks
  for nothing, as no domain makes it whole. A `Cells` grid without values has
  no extent, and this domain, unlike a caller's, may cut through it. One
  chart on axes alone in its figure keeps its own domains. A shared axis that is log in one
  chart and linear in another, or whose x values are of two kinds, is an
  error. A chart with no x values takes the kind of the others.
- **Categories** (`X.Categories`): the union, merged so that each chart's
  order holds where the charts agree; where they contradict each other the
  earlier chart wins. The steps of a `Waterfall` and the stages of a `Funnel`
  must keep their order, or it is an error.
- **Margins** (`MinMargins`): the widest of each side over the charts of one
  kind, rounded up to 0.01 px, found by laying out again until nothing grows.
  Charts on axes line up with each other, turned or not, and treemaps with
  treemaps. Panels of different sizes get the same margins, not the same
  plot: a reader follows the bottom edge of a row of panels, or the left one
  of a column, and there one plot starts where the next does. A pie, a gauge
  or a radar has no such edge. What compares two of them is one circle at one
  place, which panels of different sizes cannot have, and equal margins would
  only make the larger one's circle small. So these line up by kind and by
  size (`Width` and `Height`): charts of one size get the margins of one box,
  the largest that all of them have room for between their legends, titles,
  names and own least margins, as near the middle of it as whole pixels go
  (`commonRound`), and a chart of another size keeps the plot it has alone.
  The only chart that would line up with none gets no margins. Aligning an
  aligned figure again changes nothing.

What the axes are for each mark, `share` naming them by role, so that a
`Horizontal` chart shares its categories as X:

| Mark | X | Y |
|---|---|---|
| Line, Area, Bar, Dot, Box, Candle, Waterfall, Bullet, Dumbbell | domain or categories | domain |
| Diverging | categories | domain, symmetric about zero |
| Bins, Cells | domain | domain; `Cells` keeps its own `Thresholds`, which it must have |
| Heatmap | columns | rows and `Thresholds`; two charts that set different ones are an error |
| Radar | spokes | the scale of the rings |
| Units | rows | `Per`, the largest that any chart needs |
| Funnel | stages | nothing: its bars are fractions of its own largest |
| Pie, Treemap, Gauge | nothing | nothing |

`Bubble.Max` is shared unless `share` is `ShareNone`. An empty chart takes
part: it draws the shared axes and adds no values to a domain, but its bars
still ask for zero and its `Diverging` marks for zero in the middle. One
without marks of its own beside charts that all draw `Diverging` bars has
their ticks, sizes without a sign, on a shared Y; its axis line stays at the
bottom of the plot, since no bars part from another. One chart given alone
gets its slots and symbols and is drawn as it was.

Two fields it sets are of use without it:

- `X.Categories` fixes a band axis's categories. The renderer compacts and
  reorders each mark's columns to the list before anything else reads them,
  so a value in an unlisted category has no mark, row, table row or say in
  the Y domain, and a listed one without values keeps an empty band. The
  callbacks that take an index (`ValueFormat`, `LabelFormat`) still get the
  caller's.
- `MinMargins` are least margins, measured from the svg's edges to the
  plot's (`data-hp-plot`); the layout uses larger ones where labels need
  them. Two that leave less than 1 px shrink in proportion. The round charts
  (`Pie`, `Gauge`, `Radar`) shrink and center in what is left. A chart whose
  height follows from its rows grows instead.

Not done: `Align` cannot see that charts will get different widths from
autosize, or two ids that are the same; and end labels (`Line.EndLabels`)
move the categories in by what each chart's own labels need, so slope panels
have one plot but not one place for a category.

## Visual spec (from data-viz practice; non-negotiable defaults)

- **Marks:** lines 2 px with round joins and caps. Bars are at most `BarWidth`
  (24 px) thick, never filling the band, with a rounded data end of radius
  `BarRadius` (default 4 px) and a square end at the baseline (a path with arcs;
  for negative values the rounded end points down). The radius is clamped per
  bar to `min(r, width/2, |y1 − y0|)`. `BarRadius: plot.SquareCorners` (any
  negative value) draws square corners with the same path commands, its arcs
  written as `A0,0,…`, so CSS still interpolates `d` and a page can switch
  between rounded and square bars without a jump in structure. Grouped bars have
  a 2 px gap; stacked segments have a 2 px surface gap and
  only the outermost segment is rounded. The bars of a `Bins` (W14) are the
  exception: they fill their intervals, less 1 px between them, with
  square ends, since their width is the interval and not a choice. Dots have r = 4 (`Dot.Radius` sets it
  per mark, 0.5 to 100) with a 2 px ring in the surface color (a page widens the
  ring with CSS; see "CSS"), or are symbols (below). The area fill is a wash at 10% opacity of the series color with the
  2 px line on top.
- **Dot symbols** (`Dot.Symbol`, `Dot.Symbols`; decided by the maintainer,
  2026-12-23). Five symbols beside the circle: square, x, triangle,
  triangle-down and diamond. Each is a filled outline with the circle's area,
  πr², and its centroid on the point, so symbols of one `Radius` weigh
  about the same and sit where the value is. Its stroke is the circle's (2 px in the
  surface colour, round joins); on the x alone it is painted under the fill
  (`paint-order="stroke"`), because a ring centred on the edge leaves little
  of a small x's arms (at r 2.5, nothing). The x so shows its whole outline
  where the ring covers 1 px of the others' edge: at r 4 about 50 px² of
  ink against a circle's 28, at r 10 314 against 254. Painting it under on every symbol was
  rejected: it makes them heavier than circles and halves an edge a page
  sets itself. The corners reach past r: 1.253 r for the square, x and
  diamond, 1.555 r for the triangles, and labels and the clip use that reach.
  No two symbols have the same number of corners (the diamond lists one
  middle of an edge, the triangle-down three), so with `Chart.Animate` a
  morph that gives an element another symbol shows it at once: CSS
  interpolates `d` only between equal commands, and would otherwise turn a
  square into a diamond, or fold one triangle through itself into the other.
  A point that keeps its symbol tweens to its new place as a circle does
  (in Safari, whose CSS cannot set `d`, it snaps, with `hx-plot-tween.js`
  too; see "Rev 2 implementation", Tween).
- **End dot:** every line and area gets an r=4 dot on its last valid point
  (surface ring; `EndRadius` sets r per mark, 0.5 to 100), drawn in `hp-labels`
  so the clip never cuts it. With
  `Line.Points`, every point gets an `hp-dot` (with a `<title>`) in the series
  group instead, and no separate end dot is drawn; those dots are r 4, or
  `Line.PointRadius` (0.5 to 100), and `EndRadius` has no effect.
- **Gaps:** a missing value breaks a line or area. An isolated point between gaps
  is a zero-length segment, which the round cap draws as a 2 px dot. Monotone
  curves are computed per unbroken run, in pixel space (d3 `curveMonotoneX`).
- **Stacking** matches points by x value. Positive bar values stack upward and
  negative values downward from 0; areas stack cumulatively in mark order, and
  `Area.Base` is ignored when stacking. An area stacks only on earlier series:
  two of its own points at one x (a vertical step, a duplicate timestamp) both
  stack on the earlier series, and later series stack on its last value
  there. The gap between stacked bar segments is
  geometry (the inner end moves 2 px), not a stroke.
- **Gridlines:** 1 px, solid (never dashed), recessive. The axis or baseline is one
  step darker.
- **Color:** categorical slots 1–8 in **fixed order, never cycled**. A 9th series is
  an error (`ErrTooManySeries`). Color follows the entity: `Slot` pins it, and
  `Class` lets a page's own stylesheet replace it (see "CSS"). Text
  never wears a series color; it uses the text tokens. Identity comes from a key
  (swatch, line key, or dot) next to the text.
- **Legend:** shown for ≥2 series (none for 1, because the title names it). Placed
  in a top-left row that wraps. The key mirrors the mark: a short 2 px line for
  lines, a 10×10 rounded rect for bars and areas, a dot for dots (always r 4,
  whatever the mark's `Radius`, so legend rows keep their height), and for a
  `Dot` with `Symbol` that symbol, with the area of the r 4 dot and centred
  in the 10 px box (`Symbols` leaves the key alone: a dot, or `Symbol`'s). Names use
  secondary ink.
- **Direct labels:** for 2–4 line/area series, label each series name at its last
  point (x + 8, or x + 8 + (r − 4) beside an end dot of `EndRadius` r, or a
  last `Points` dot of `PointRadius` r, so the gap to the dot stays 4 px). If any two labels would be within s+2 px vertically (s being the
  direct-label size, `TypeSizes.DirectLabel` or `FontSize`), draw **no**
  direct labels (never nudge them apart); the legend and tooltip carry identity.
  Labels are used only when every series is a line or area and every one has a
  last point inside the plot, vertically and horizontally (a fixed `Domain` or
  `TimeDomain` can leave it outside; the check uses the domain, because the right
  margin the labels need is chosen before the x scale exists). The legend stays (LegendAuto) even when direct labels
  are drawn, so the layout does not jump when a live update toggles them.
  `DirectLabels: DirectLabelsHide` turns them off: none are drawn and no right
  margin is kept for them, while the end dots stay and the legend follows its
  own rule (`LegendAuto` already shows one for 2 or more series). It also
  keeps a live chart's right margin from changing as its labels come and go.
  There is no mode that forces them on, because the automatic rules exist to
  avoid collisions.
- **Dot labels:** tried right of the point (x + 7), then left, then centered
  above, then centered below, then on the diagonals in the order below-right,
  below-left, above-right, above-left (a side position's x offset and
  text-anchor with the above or below position's y); the first position that stays inside the plot
  (horizontally; vertically within 6 px of it, `clipPad`) and overlaps no placed
  label, no rule label and no dot wins. The diagonals (since v0.11.0) rescue a
  label whose four sides are taken; below-first was measured to move no
  other label in the goldens and the gallery, where above-first moved one.
  Because placement is greedy, a rescued label can still take the room of a
  later one. Rule labels (since v0.11.0, a fix: dot labels used to be drawn
  over them) are the drawn `text.hp-rule-label`s of `RuleX`, `RuleY`,
  `SpanX` and `SpanY`, all placed before any dot label and never moved;
  each is an obstacle from a font size above its baseline to a fifth of one
  below it (descenders), at the rule-label size, and as wide as its drawn,
  possibly truncated, text. `RuleY` and `SpanY` labels come from one helper
  (`ruleYLabel`) for both the drawing and the obstacle, so the two cannot
  drift apart. **The dots that are obstacles** are every dot drawn: a
  `Dot`'s (plain or bubble), a `Line`'s `Points` dots at `PointRadius`,
  and (since labels PR 3, a fix: a label used to be drawn over them) the
  end dot of each line without `Points` and each area, at its
  `EndRadius`, found by the same helper (`endDot`) that draws it. As
  the end dots are always obstacles, one can push a label off a spot
  that crossed only a rule onto one that crosses a series line
  (Puckdelta's "Keller P1 10:11", see the Roadmap). Since W4 the offset
  and the obstacle are per point: a label sits `r + 3` px from its
  point and each dot's obstacle is `r + 0.5`, where r is a plain dot's
  `Radius` (4 by default, so placement among default dots is unchanged),
  the reach of a dot drawn as a symbol (its farthest corner, on every
  side: a label beside a triangle's base sits a little farther off),
  and the bubble's radius for a bubble, so a label never sits on a
  large dot or bubble.
  **Far rings** (since labels PR 3, always on): those eight positions are
  the near ring. A label the near ring cannot place tries the same eight
  at twice the offsets (`2(r + 3)` beside, `2(r + 2 + f/2)` above or
  below), then at three times, by the same rules, in a second pass that
  runs after every label has tried the near ring. So the far rings move no
  label the near ring places: only labels that were dropped before can
  appear, and `TestDotLabelFarRingsMoveNoLabel` checks it by blanking the
  far labels and comparing. A far label must still read as its dot's
  (there is no leader line), so a far position is taken only where two
  more tests pass (since v0.12.1; by default neither applies to the near
  ring, whose positions sit beside their dot, so a near label may lie
  across a rule line: see the Roadmap; `LabelsAvoidLines` applies the
  rule-line test to the near ring too, below). **No rule line across
  it:** no drawn `RuleX` line, and no `RuleY` line inside the Y domain,
  passes through the label's box or between the box and its dot's
  center, the line taken across the whole plot. A line touching the
  box's far edge, away from the dot, does not count, nor one touching a
  side edge of a box centered above, below or beside the dot (the test
  asks which side of the line the box is on, where `LabelsAvoidLines`
  keeps a label 1 px clear of a line); one touching its near edge lies
  between the box and the dot, and is refused. A line within 1 px of
  the dot's center (a rule at the dot's own value, drawn on the half
  pixel: since `snapDots`, a `RuleY` exactly through a `Dot`'s center,
  and still beside a `Line`'s point; a `RuleX` beside either) runs through the dot, so the box may lie on either side of it
  but not across it: a `RuleX` through a dot refuses its far spots
  above and below, which are centered on it. On Puckdelta's OBS strip
  v0.12.0 put "Marchand P3 14:48" below-left at three times the offset,
  across the P3 rule and mostly in P2, where it read as a P2 goal's
  label. The rule positions are kept sorted, so the test is two binary
  searches. **Its own dot clearly nearest:** every other drawn dot is
  farther from the box than the label's own dot, edge to edge (from
  each dot's obstacle, as a circle, to the nearest point of the box),
  by at least 4 px or a quarter of the own dot's distance, whichever is
  more (`farMargin`, `farRatio`). v0.12.0 asked only that the own dot
  be strictly nearest, which let Puckdelta's "Trocheck P1 1:05" take a
  spot 40.0 px from its dot and 41.9 px from another goal's. The 4 px
  floor rules where the own dot is under 16 px away (most of ring 2);
  the quarter beyond, in ring 3 and beside large dots, where 4 px is
  too fine a difference to read. Two times and three times were
  measured on Puckdelta's OBS strip, where twice the offset rescued
  nothing. The nearest-dot test scans a separate grid of the dots
  alone, built when a far position is first free, with its products
  rounded explicitly (ADR 0008) so that ties break alike on every
  platform. A label that fits nowhere is skipped (greedy, in mark
  order). Its full text stays in the tooltip and table. Label boxes and
  gaps are measured at the dot-label size (`TypeSizes.DotLabel` or
  `FontSize`). Staying inside
  the plot keeps labels out of the Y tick column; avoiding dots means a label
  never hides another point. Placed boxes live in a uniform grid (at most
  256 × 256 cells), so placement stays near linear: 50,000 labeled dots on a
  4096 × 4096 chart render in about 0.16 s (the far rings add about a
  quarter there, trying 16 more positions for each of the 16,000 labels the
  near ring drops; none fits). Clustered dots are bounded too:
  dot obstacles are centered on the nearest whole pixel and grown by half a
  pixel (so each still covers its dot), dots on the same pixel are one
  obstacle, and a cell holding 64 boxes counts as full (no label fits there
  at the default size). 80,000 labeled dots on one point took 15 s when each
  label scanned the whole pile. The regression test counts the box
  comparisons the renderer's own grid makes.
  **`Dot.LabelsAvoidLines`** (labels PR 3, opt-in, Go-only, D7's soft
  priority) keeps a mark's labels off the chart's lines where it can. The
  lines are the stroked upper edge of each `Line` and `Area` (rebuilt from
  its points as `linePath` draws it: straight pieces, step pairs, monotone
  pieces flattened to 8 segments, an isolated point as a zero-length
  segment; an area's unstroked base is no line), and each `RuleX` and
  drawn `RuleY` line, beyond D7's series lines because Puckdelta's crossings
  are its period rules. A label crosses a line when the segment enters its
  box grown by 1 px (half a series line's stroke). It runs as a third pass,
  after the near and far rings: each placed label of such a Dot that
  crosses a line, or that has a rule line across it from its dot (a rule
  between the label and its dot, clear of both), moves to the first
  position, near ring first, that the usual rules allow, that crosses no
  line and that, in the near ring too, has no rule line across it from
  its dot (the far rings' rule-line test). So such a move keeps the label
  on its dot's side of the rules: v0.12.1 tested the near ring for lines
  only, and on Puckdelta's narrow intermission state moved "Trocheck P1
  1:05" off a step line from left of its dot to above-right, wholly past
  the P2 rule (dot at x 128.0, rule at 134.5, box from 136.2), where it
  now goes above-left. A label that crosses a line and finds no such
  position falls back to the first near position the usual rules allow that
  crosses no line, even one across a rule line, since getting off the
  lines is the option's first purpose (without the fallback, labels on a
  line beside a rule would stay on the line). With none it stays, across
  the line or rule, legible through its halo. So a moved label lies
  across a rule line only if it crossed a line and had no position clear
  of both when it moved (room a later move frees is not offered to a
  label that fell back), which `TestDotLabelsAvoidLines` and
  `TestDotLabelsAvoidLinesRandom` check by brute force (see the Roadmap
  for the default near ring). The pass repeats while a round moves
  a label (a move frees room for an earlier one), at most 3 rounds, each
  after the first retrying only the labels whose positions reach a box the
  last round freed. So the option never drops or adds a label (the
  `FuzzRender` check), and the labels of Dots without it stay where they
  would be without it. Segments live in a grid with the box grid's cells,
  each recorded only in the cells it passes within 1 px of (a long
  diagonal costs a line of cells, not its bounding box), at most 64 per
  cell (a full cell counts as crossed); the grid is built only when a Dot
  sets the option. The segment test rejects by bounding box, then misses
  when the box's corners all lie strictly on one side of the segment's
  line, with its side products rounded explicitly (ADR 0008). The work
  test runs 20,000 labels beside four 1,000-point lines at about 100
  comparisons per label (the bound is 200).
  **`Dot.LabelFormat`** (Puckdelta's request #8, Go-only) sets the drawn
  text apart from the label, as `X.CategoryFormat` does for band ticks:
  a point's label is drawn as the text it returns (through `validText`),
  and everything above applies to that text, not to the label: it is
  measured, truncated to the larger of 40 px and a third of the plot
  width, kept clear of dots, rule labels and other labels, tried in the
  far rings and moved by `LabelsAvoidLines`. A `""` result draws no
  label for that point, which then takes no room; two points may share
  a text ("Keller" for two of Keller's goals). The function is called
  only for labels that are not `""` (a point without a label stays
  without one, and without `Labels` it is never called), once per such
  label in mark and point order while the plan is built
  (`dotLabelText`, beside `tickOptions`; `Table()` builds its own plan
  and calls it too), and it is never recovered from, as no
  caller-supplied function is. Without it the drawn text is `Labels`
  itself, so no byte changes. Tooltip rows, `<title>`, keyboard
  reading and the table keep `Labels`, and nothing else changes
  (`TestDotLabelFormatDrawsOnlyTheLabel`: everything outside the
  `text.hp-dot-label` elements and the table are byte for byte the
  same with and without it, and those elements are byte for byte those
  of a chart whose `Labels` hold the formatted text). On a 260 × 140
  card with a step line and two period rules, nine Puckdelta-style goal
  labels ("Keller P1 3:12") place four, all truncated; the scorer's
  name alone places six, whole (`TestDotLabelFormatPlacesMore`;
  Puckdelta measured 4 to 9 on its 520 × 220 game card). A card without
  hx-plot.js, whose only tooltip is the native `<title>`, so draws
  "Keller" and keeps "Keller P2 3:03" in the title and the table.
- **Label halo:** `.hp-label` and `.hp-rule-label` get a 3 px stroke in the
  surface color painted under the fill (`paint-order: stroke`, CSS only), so a
  line passing behind a label (a spike through a rule label) does not make it
  illegible. A chart that wants its dot labels kept off lines where
  possible sets `Dot.LabelsAvoidLines` (see "Dot labels").
- **Waterfall (W2): direction without hue.** Each step's bar spans from the
  running total before it to the total after it, with square ends and a
  single bar's width (at most `BarWidth`). An increase (or no change) is
  **hollow** (a 1.5 px outline in the series color, inset by half the
  stroke so hollow and filled bars have one outer size) and a decrease
  **filled**, both in the series slot; a total (`Totals`) is drawn from
  zero to the running total in neutral ink (`--hp-text-muted`). Every
  value states its sign ("Change +12", "Change −30"), so direction never
  rests on the fill alone. Never status colors, never red and green (the
  maintainer's decision on ADR 0007's plan, §11 item 7); pages may
  restyle `.hp-up` and `.hp-down`. Every step is a rectangle with the
  same path commands, so `d` transitions even when a step changes
  direction. Between drawn neighbouring steps a 1 px link in
  `--hp-text-muted` runs at the running total. A total that crosses zero straddles the baseline.
  Value labels (the signed change, or a total's total, without the unit)
  sit at each bar's outer end, only when every one fits its band step
  less 4 px and inside the plot vertically (measured at the dot-label
  size); otherwise there are none. The legend is
  hidden under `LegendAuto` (one series); `LegendShow` explains the
  encoding with three keys, Increase, Decrease and Total (the first two
  in the series slot and carrying its `Class`, Total neutral and without
  it). More than about
  40 steps thin the band labels as for bars.
- **Box (W3).** The box is a 12% wash of the series color with a 1.5 px
  outline, from Q1 to Q3, with whiskers and caps in the same stroke; the
  median is a 2 px line across the box; outliers are hollow circles
  (surface fill, 1.5 px outline in the series color), so they read as
  points apart from the summary. Boxes take the grouped-bar width (at
  most `BarWidth`, as bars), never filling the band. The y axis does not
  start at zero for boxes: it covers the whiskers and outliers. Every
  outlier is drawn, with no cap (the maintainer's decision of
  2026-12-03): 10⁶ normal samples give about 7,000 outliers and 782 KB
  of SVG, so a page with that much data
  should pass `Stats`, which has no outliers.
- **Candle (W3): hollow up, filled down.** A candle that closed at or
  above its open is **hollow** and one that closed below is **filled**,
  both in the series slot, with the wick from low to high drawn in the
  same path and stroke; direction never depends on hue, and never on red
  and green (the maintainer's decision on ADR 0007's plan, §11 item 7: no
  regional red/green option; pages may restyle `.hp-up` and `.hp-down`).
  The value
  states the change with its sign ("Change +1.3"), so the reading never
  rests on the fill either. **OHLC below 5 px:** a hollow body narrower
  than 5 px has no readable interior under a 1.5 px stroke, so
  when the computed body width falls below 5 px every candle of the chart
  is drawn as an OHLC bar (the wick, a 3 px tick left at the open and a
  3 px tick right at the close), which carries direction by position;
  `hp-up` and `hp-down` still name it for styling. The y domain is the
  lows' and highs' extent, without zero. **Legend** (the maintainer's
  decision of 2026-12-03): a Candle's entry is its encoding, as the
  waterfall's is: two keys in the series' color, "Up" (hollow:
  `rect.hp-key.hp-sN.hp-up`, x + 0.75, y − 4.25, 8.5 × 8.5, rx 1.5,
  `fill="none"`, `stroke="currentColor"`, `stroke-width="1.5"`) and
  "Down" (a filled swatch: `rect.hp-key.hp-sN.hp-down`, 10 × 10, rx 2,
  `fill="currentColor"`), each followed by the series' `Class`, in place
  of the series name, followed in series order by the keys of any lines. `LegendAuto` still counts series: a
  lone candle shows no legend; a candle with a moving average shows Up,
  Down and the average. The keys stay hollow and filled in the OHLC
  form. No new CSS rule: `.hp-up` and `.hp-down` already style them.
- **Bubble (W4): size as area.** A sized `Dot` is drawn as a circle
  whose area, not radius, follows the size: `r = Radius·sqrt(size/max)`,
  where `max` is `Bubble.Max` or, when that is 0, the largest drawn size
  across every sized `Dot` of the chart, so bubbles in different series
  compare, and `Radius` is `Bubble.Radius` (default 20 px). A live chart
  should fix `Max`, or every bubble resizes when the largest one changes.
  A size of 0 draws `r` 0; when every size is 0 (`max` 0) every `r` is 0
  and the description says the sizes are all zero. A radius is clamped to
  a quarter of the plot's shorter side (a size above a fixed `Max` can
  exceed `Radius`), and the description counts the clamped bubbles. The
  fill is the series colour at 55% opacity (`fill-opacity="0.55"` as a
  presentation attribute, and in the stylesheet) with a 1 px ring in the
  surface colour, so overlapping bubbles stay readable and each edge
  shows. A sized series keeps the dot legend key; a size key (two
  reference circles in the legend row) is later work (see "Roadmap").
  Live, `cx`, `cy` and `r` transition (`.hp-anim` already lists `r`),
  and on a time or linear x the bubbles slide like dots.
- **RuleY:** 1 px solid line in primary ink at 50% opacity, with its label above the
  right end in secondary ink, at the rule-label size (as every annotation label).
- **Annotations (W13): neutral, behind the data.** A `RuleX` looks like a
  `RuleY` turned upright (1 px, primary ink at 50%, on a half pixel), its
  label at the top of the plot in secondary ink with the label halo. A
  span (`SpanX`, `SpanY`) is a 6% wash of primary ink without an
  outline (the band highlight's wash), so the data drawn over it keeps
  its contrast; overlapping spans darken where they meet. Annotations take
  no slot and no legend entry: they are context, not series, and never
  use the series palette. A page that wants a coloured span (a team's
  power play) gives the mark a `Class` and styles it (see "CSS"). A span
  is at least 1 px wide, so a very short range (a 1.3-minute penalty on a
  65-minute axis at 240 px) still shows. A `SpanX` with `Height` is a floor
  band, `Height` px up from the plot's bottom (Puckdelta's game chart uses
  10 px bands), the same wash in a shorter rectangle.
- **Shapes: a backdrop under the data.** A `Shape` is outlined in the
  axis ink (the x axis line's), 1 px, or filled with a 4% wash of
  primary ink, fainter than a span's, so the data drawn over it keeps
  its contrast. Like the other annotations it takes no slot and no
  legend entry. A page colours groups of markings with `Class`
  (see "CSS"); with `EqualScale` its circles stay round. Over opaque
  cells, the markings that must show go in a `Shape` with `Over`.
- **Cells: stepped, never continuous.** A heat map's colour is a ramp of
  seven steps of one hue (`Palette.Sequential`), lightness moving away
  from the surface as values grow, in both schemes, and a chart uses 2
  to 7 of them, spread by spec.md §3.3's table so that few steps stay far
  apart. Thresholds are the caller's (`NiceThresholds` picks round ones),
  fixed across a live chart's frames so a cell keeps its colour while its
  value does; the legend shows each step's range. Cells are outlined in
  the surface colour and empty cells are not drawn, so an empty bin shows
  the plot, never the lowest step. `TestRampTokens` measures every
  palette's ramp: under normal vision and the three simulations each
  step's CIELAB L* moves away from the surface, adjacent steps differ by
  at least 8 L* (normal vision), the ramp spans at least 55 L*, step 7 is
  farther from the surface than step 1, and step 1 has at least 1.2:1
  contrast against the surface, so it is not lost on it.
- **Heatmaps: the ramp for the overview, words for the values.** The cells
  of a `Heatmap` take the same ramp and steps, but fill a table of two
  categories, so a cell without data is drawn, not left out: a hollow box
  with a slash, in muted ink, a shape no step has, so neither a hole in
  the ramp nor its lowest step can be mistaken for it. Neighbouring steps
  are too close to read a value from (adjacent ones may differ by as
  little as 8 L*), so the value is always elsewhere too: the tooltip, the
  native title, the status region, the table, the legend's ranges and,
  with `ShowValues`, the cell. No single ink has 4.5:1 on all seven steps
  of either scheme, so a printed value takes black or white by its step
  (`--hp-on-seq-N`, whichever has the higher contrast, which is never
  under 4.58:1). Measured in Chrome (`browser/heatmap.browser.mjs`), step
  1 to 7: default light 17.33, 11.99, 8.65, 6.16, 5.13, 7.87, 12.76, and
  default dark the same in reverse; Trace light 16.31, 12.14, 8.78, 6.19,
  4.93, 7.33, 10.78; Trace dark 12.38, 8.23, 5.38, 5.91, 8.61, 12.15,
  16.73. The no-data outline has 5.74:1 or more against the surface. Rows
  are at least 24 px high; columns share the width, so 24 of them on a
  phone are 11 to 16 px wide, under WCAG 2.5.8's 24, which a scrub, the
  keyboard and the table make up for (its "equivalent" exception).
- **Radars: few outlines, one scale.** Every spoke has the same scale; a
  scale per spoke would let the author draw any shape. Outlines cross, so
  any two series must be told apart, not neighbours alone. The first three
  slots are in every shipped palette (ΔE00 9.6 at least, under normal
  vision and the three simulations); four and five are not (2.5 and 1.4,
  `TestRadarColors`), so the godoc advises three, five is the cap, and the
  tooltip, the titles and the table name every value. A wash is off by
  default: area grows with the square of the values, and washes hide what
  lies under them.
- **Units: the words are exact, the icons are not.** An icon is never cut,
  so the icons of a value are a rounding of it, and the chart says so
  wherever they stand for more than one: the legend and the description
  give what one icon is, and every reading the value itself. Icons stand
  in tens and keep one size in a chart, so that rows compare by length. No
  icon is a picture from the caller: the three shapes are in the package,
  so there is no path to check or escape.
- **Pies: few slices, every one labelled.** Colour never tells slices
  apart on its own: each is labelled beside the pie with its category and
  its share (`text.hp-slice-label`, muted ink), at its middle, 8 units off
  the rim. When any two labels would touch, all of them move into a
  column on each side, 16 units off the rim, spread to one line each and
  joined to their slices by `path.hp-leader` lines; none is ever dropped.
  A name is cut only where its label would leave the chart (or pass 160
  units); the radius makes room for names down to two fifths of the width.
  The pie's place and radius depend on the chart's size and the category
  names, never on the sizes, so a live pie stays put. Slices are parted
  by a 2 px stroke in the surface colour drawn on them, not by a gap, so
  the pointer never falls between two. The rest (`Other`) is neutral ink
  and last. The cap of six slices comes from the ring rule under
  "Measured floors".
- **Horizontal bars** (W6) are the way to show long names and many
  categories: names run along the bars and are read without tilting. They
  keep an upright bar's look, its rounded end at the data and its 2 px
  gaps, and groups run top to bottom in series order, as the legend does.
- **Funnels are bars, not trapezoids.** A stage's width is its value and
  nothing else; sloping sides would draw numbers between two stages that
  are in neither. The bars are centred, with small corners all round, since
  neither end is a baseline. One colour: the stages are one series, told
  apart by their names. Each value and its conversion stand beside the
  bar, in muted ink.
- **Treemaps: area, then names.** A tile is a 30% wash of its group's
  colour, parted from its neighbours by a 1 px stroke in the surface
  colour and from other groups' by a 3 px one, drawn on the tiles, so the
  pointer never falls between two. The wash alone is faint (1.24:1 to
  2.34:1 against the surface over the default and Trace palettes, light
  and dark), so
  tiles are told apart by the strokes and their names, never by the wash.
  A group's name is semibold at its top left; a leaf's is at its tile's
  top left, 6 units in and 5 down, moved under the group's name when the
  two would overlap. The group's name takes no strip of its own, so every
  area stays its exact share. A name that does not fit is cut to at least
  three letters and an ellipsis, or left out: the tooltip, the native
  title, the legend (groups) and the table still give it. Names are in the
  text ink without a halo, not in the muted ink of other labels, which
  falls under 4.5:1 on the wash (from 3.44:1): `TestTreemapLabelContrast`
  measures every slot of both themes in both schemes, at 11.27:1 or more
  in the default light, 9.12:1 in the default dark, 9.53:1 in Trace light
  and 6.35:1 in Trace dark.
- **Ranges are ink, and words.** The ranges of a bullet and a gauge (W7)
  are tints of the text ink, the first the darkest (14%, 9% and 5% for
  three), never red, amber and green: hue is for series, and a state told
  by hue is lost on readers who cannot tell the hues apart. Tints faint enough for a bar to
  stand on are too close to each other to tell apart (1.09:1 to 1.17:1 for
  three), so a line in the muted ink ends each range, at 3:1 or more on
  every tint, and the value names its range in words. A bullet's bar has a
  1 px outline in the surface color, so it stands out as it would in a
  plain bar chart: slot 1 has 4.13:1 (default light), 5.12:1 (default
  dark), 3.11:1 (Trace light) and 13.66:1 (Trace dark), and the palest slot
  of each 2.05:1, 4.75:1, 3.06:1 and 3.09:1. Straight on the darkest tint,
  as a gauge's arc is, slot 1 would have 3.09:1, 3.47:1, 2.32:1 and 9.37:1,
  and the palest slot 1.54:1, 3.21:1, 2.29:1 and 2.12:1. The target is a
  short thick line across the bar, in the text ink, at 4.5:1 or more on every tint: it differs from the bar by its shape
  and its ink, not by hue. `TestRangeContrast` measures all of this.
- **Direction is shape, place and words** (W11). A dumbbell's rise and fall
  look the same but for which dot is which, so each series has a shape as
  well as a slot, the change is written with its sign, and the dots are 5 px
  in radius, one more than other dots, so that the shapes can be told
  apart. The line between them is 1 px in the muted ink, drawn under the
  dots' rings. A slope chart names each line at both ends. A diverging bar
  has its place on either side of the line, the order of the legend and the
  names in every reading. Its levels take slots in order without the
  neutral one, whose slot comes last, so that segments that touch, across a
  neutral level that is 0 too, are neighbours in the palette, the pairs its
  order was chosen for (`TestDivergingSlots` measures every one). There is
  no coloring by sign or from red to green.
- **Typography:** system-ui stack, with no display or serif faces. Axis ticks use
  `font-variant-numeric: tabular-nums` (via CSS). One size (`FontSize`, 12) by
  default; `TypeSizes` sets each role's size apart (a design that reads at 16
  on a 640-unit chart), and the layout measures every text at its own size
  (see "Layout").
- **One axis.** There are no dual y-axes, ever.

### Default theme tokens (validated palette)

| token | light | dark |
|---|---|---|
| surface | `#ffffff` | `#191919` |
| text (primary ink) | `#191919` | `#efefef` |
| text-muted (secondary ink) | `#666666` | `#9c9c9c` |
| grid | `#e7e7e7` | `#303030` |
| axis/baseline | `#c2c2c2` | `#474747` |
| series 1 blue | `#257de0` | `#338ced` |
| series 2 orange | `#f47230` | `#e76624` |
| series 3 aqua | `#00b894` | `#00a888` |
| series 4 yellow | `#f2a600` | `#d28e05` |
| series 5 magenta | `#ee7fac` | `#e24d8b` |
| series 6 green | `#008a17` | `#0aac23` |
| series 7 violet | `#6a4ce2` | `#9887ef` |
| series 8 red | `#ec4647` | `#eb6263` |
| sequential 1 … 7 (`--hp-seq-N`) | `#deebf7` `#9ecae1` `#6baed6` `#4292c6` `#2171b5` `#08519c` `#08306b` | `#08306b` `#08519c` `#2171b5` `#4292c6` `#6baed6` `#9ecae1` `#deebf7` |
| ink on step 1 … 7 (`--hp-on-seq-N`, derived) | black on 1 to 4, white on 5 to 7 | white on 1 to 3, black on 4 to 7 |

The sequential ramp is ColorBrewer's Blues from its second step, reversed
in dark mode so that step 7 is always farthest from the surface (see
"Cells: stepped, never continuous").

The order is the colorblind-safety mechanism; don't reorder it. For scatter plots,
more than 3 series fails the all-pairs color-vision checks, so document this in
godoc. Status colors (good `#0aac23`, warning `#fbb315`, serious `#f18a59`, critical
`#dc3c3d`) belong to the page (deltas, badges), never to chart series; hyperplot
itself never draws them. They are chosen to differ from the series colors at a
glance, with one exception inherited from the validated palette: status good is
the same green as **dark series 6** (`#0aac23`), and in light mode it sits close
to series 6 too. (This document used to call the status colors "reserved and
never used as series colors", which the palette contradicted.) So a status color
never carries meaning by hue alone: pair it with an icon and a label, and keep a
same-hue status cue away from a series in that slot (on a dark page, slot 6 for
good; slots 2 and 8 sit near serious and critical). A page's own dark-mode
status colors must not reuse a series token either. `TestStatusColorsDifferFromSeries`
fails if any other series token equals a status color.

**Measured floors** (`plot/cvd_test.go`, 2026-11-29). The palettes were
validated outside the test suite; the color-vision helper measures them,
and every later color claim (pie slices, ramps, diverging levels) is
checked with it. It simulates protanopia, deuteranopia and tritanopia
with the severity-1.0 matrices of Machado, Oliveira and Fernandes (2009),
applied to linear sRGB and clamped, takes CIEDE2000 differences in CIELAB
(D65; checked against all 34 pairs of Sharma, Wu and Dalal's test data),
and WCAG contrast. The floors below are the smallest ΔE00 of the
validated adjacent pairs (slots 1–2 to 7–8) and the smallest contrast of
a slot against its surface, exactly as `paletteFloors` records them:
each measured minimum rounded down, ΔE00 to 0.1 and contrast to 0.01
(the test's `-v` log has the measurements to four decimals):

| palette | normal | protanopia | deuteranopia | tritanopia | contrast |
|---|---|---|---|---|---|
| default light | 41.3 | 19.3 | 23.4 | 8.1 (slots 4–5) | 2.05:1 (slot 4) |
| default dark | 35.3 | 19.5 | 20.4 | 11.9 (slots 4–5) | 4.74:1 (slot 5) |
| Trace light | 46.8 | 33.7 | 20.4 | 24.0 | 3.06:1 |
| Trace dark | 48.6 | 30.0 | 18.1 | 20.3 | 3.09:1 |

`TestPaletteFloors` fails when a palette drops below its row, and
`cvdFloorDeltaE` (8.1) and `seriesContrastFloor` (2.05) are the lowest
of them, the bar new adjacencies and new colors must clear. The ΔE00
floors hold for these exact constants (the sRGB-to-XYZ matrix, the D65
white and the clamp to [0, 1]), not only for the palettes: default
light under normal vision measures 41.3011, 0.001 above its floor, and
the tritanopia floor's pair (`#f2a600`, `#ee7fac`) measures 8.17
clamped but 8.56 unclamped, because the simulation pushes `#f2a600`'s
red past 1. A change to those constants re-measures every floor in the
same change; it is not a palette regression.
Two findings: default light slots 2 to 5 are below WCAG 1.4.11's 3:1
against white (2.88, 2.54, 2.05, 2.54), so "3:1 against the surface"
holds for the dark default and both Trace palettes only; and pairs the
palette does not validate can be far closer (default dark slots 2 and 4
under deuteranopia: 3.6), which is why marks that put more than three
colors side by side label them.

*Rings of slices* (W5, `TestPieRing` in `pie_test.go`). A pie adds one
pair the palettes do not validate: its last coloured slice touches its
first, unless `Other`, in the muted text ink, lies between them. The test
measures the closest touching pair of every ring from 2 to 8 slices, with
and without `Other`, in all four palettes, under normal vision and the
three simulations:

| coloured slices | without `Other` | with `Other` |
|---|---|---|
| 1 | | 22.40 |
| 2 | 40.55 | 17.77 |
| 3 | 9.58 | **4.98** |
| 4 | **2.54** | 22.40 |
| 5 | 16.45 | **5.83** |
| 6 | 12.84 | 22.40 |
| 7 | **1.36** | 11.27 |
| 8 | **6.19** | 15.48 |

Bold is under `cvdFloorDeltaE`. Hence the cap of six slices, `Other`
included, and `NoLabels` for three at most, where every ring passes. Three
rings under the cap fail (four slices; `Other` with three or five): their
labels tell the slices apart, as they do where a slice of 0% brings two
others together or an author pins slots, and `failingRings` lists them,
so a palette change that adds one fails the test.

### Trace theme (TraceTheme)

`TraceTheme()` is hyperplot's own branded palette: a phosphor trace on an
oscilloscope's dark glass, the "Trace" identity in [docs/brand/](brand/README.md).
It is **opt-in**. `DefaultTheme()` and `Stylesheet()` are unchanged, so goldens,
conformance fixtures and `client/hx-plot.css` are unaffected. Pages use it by
serving `TraceTheme().CSS()` in place of `Stylesheet()`; standalone SVG uses it
by setting `Chart.Theme`. [examples/recipes/trace-theme](../examples/recipes/trace-theme/)
shows the opt-in on a page and in standalone files.

| token | light (paper) | dark (glass) |
|---|---|---|
| surface | `#fbfaf6` | `#111a1a` |
| text | `#101818` | `#efecd6` |
| text-muted | `#525d5e` | `#a3b3a6` |
| grid | `#e3e1db` | `#253432` |
| axis | `#b3b1aa` | `#455755` |
| series 1 trace | `#a88d00` | `#fae431` |
| series 2 cyan | `#239cbe` | `#00aed4` |
| series 3 magenta | `#940080` | `#ad368a` |
| series 4 orange | `#df7100` | `#e77c00` |
| series 5 sky | `#3080c5` | `#3f8ed3` |
| series 6 umber | `#904900` | `#995602` |
| series 7 violet | `#4936b6` | `#6054d4` |
| series 8 green | `#008a2a` | `#24ae56` |
| sequential 1 … 7 | `#ffe17c` `#e3c33e` `#c3a60d` `#a38a01` `#846f01` `#665501` `#483d0c` | `#3b3501` `#575001` `#756c01` `#958a02` `#b5a830` `#d5c672` `#f1e6b6` |

Rules:
- **Slot 1 is the brand color** in both modes. On glass it is the phosphor
  `#fae431`. On paper it is `#a88d00`, because the phosphor is 1.2:1 on paper.
- **No series is red.** Red (`#db0018`, the vibehyper Signal red) belongs only
  to the spot in the mark.
- It was validated with the same method as the default: a target of 3:1
  against the surface, which Trace meets in every slot of both modes (the
  light default does not; see "Measured floors"), and adjacent slots
  distinguishable under the three color-vision simulations. Dark slot 1 is lighter than the usual lightness band, on
  purpose, so the trace leads.
- `TestTraceTheme` checks contrast, that no series is red or a status color,
  that every value survives `CSS()`, and slot 1.
  `TestActivePointIndicatorsContrast` covers both themes.

### CSS (Theme.CSS)

- Custom properties `--hp-surface`, `--hp-text`, `--hp-text-muted`, `--hp-grid`,
  `--hp-axis`, `--hp-series-1..8`, `--hp-seq-1..7`, `--hp-on-seq-1..7` are declared on `.hp, .hp-spark, .hp-tip, .hp-table`.
- Dark mode is a **selected** palette, not an inversion, applied two ways:
  `@media (prefers-color-scheme: dark) { :root:where(:not([data-theme="light"])) .hp {…} }`
  and `:root[data-theme="dark"] .hp {…}` (and likewise for `.hp-spark`, `.hp-tip` and `.hp-table`).
- `.hp-s1`…`.hp-s8 { color: var(--hp-series-N) }`. Marks use `currentColor`.
- **Author classes** (`Class`, see "Public API"). The theme writes no rule
  for them; a page styles them. `.hp-sN` has the specificity of one
  class, so an author rule of one class wins only when it comes later.
  The documented recipe is order-independent at (0,2,0), because
  `:is()` takes its most specific argument:
  ```css
  :root { --pd-tor: #00205b }
  @media (prefers-color-scheme: dark) { :root:not([data-theme="light"]) { --pd-tor: #8fb3ff } }
  :root[data-theme="dark"] { --pd-tor: #8fb3ff }
  :is(.hp, .hp-spark, .hp-tip) .pd-team-tor { color: var(--pd-tor) }
  ```
  It colours the series group (whose marks use `currentColor`), legend
  keys, end dots, a sparkline and the tooltip keys, which the client
  appends to `body` (or a dialog), hence `.hp-tip` in the list. A
  waterfall's total bars keep `.hp-total`'s neutral ink inside a classed
  group, since that rule sets the bar's own colour. Caveats: the
  palette's colour-vision and contrast validation ("Measured floors")
  does not cover author colours, so the page owns them, in both modes.
  In forced colours an author colour behaves like the slot colour it
  replaces: the elements the block below exempts with
  `forced-color-adjust: none` (`.hp .hp-marks`, `.hp .hp-key`, `.hp
  .hp-end`, `.hp-spark .hp-end`, and the whole `.hp-tip`) keep it, so
  chart marks, legend keys, end dots and tooltip keys show the author
  colour against the system background, unchecked; a sparkline's
  `g.hp-s1` is not exempt, so its line takes the system colour either
  way. A standalone file opened on its own or as an `<img>` has only the
  Theme CSS in its own `<style>`, so `Class` has no effect there and the
  slot colour applies (spec.md §3.4).
- **Tooltip keys of symbols.** The client copies a point's or a series'
  `data-hp-symbol` to its tooltip key, and one rule per symbol, written
  from the same table as the marks (`dotSymbol.polygon`), cuts a 12 px key
  to it: `.hp-tip .hp-key[data-hp-symbol=x]{height:12px;clip-path:polygon(…)}`.
  The key's fill stays `background: currentColor`, which the forced-colours
  exemption of `.hp-tip` keeps, so it needs no rule there; an unknown name
  keeps the bar. The legend's key is the symbol's own path and needs none.
  `Theme.CSS()` is embedded in Standalone files, so adding the five rules
  changed every standalone golden and preview, in their `<style>` alone.
- **No tooltip key for slot 0.** The ramp, not a slot, colours a cell, so
  its entry has slot 0 and the client gives its key the class `hp-key`
  alone. `.hp-tip [class=hp-key]{display:none}` takes it out: until W10 it
  showed as a dash in the text's colour, which beside the `"–"` of a
  heatmap's cell without data read as two.
- **Dot rings** (with `Dot.Radius` and `EndRadius`). A dot's 2 px ring is
  its own `stroke-width="2"` attribute, coloured `var(--hp-surface)` by the
  theme. A page widens it through `Class`, and the rule must select the
  dots themselves: plain dots sit in the classed series group, and a dot's
  own attribute beats a `stroke-width` inherited from it, while an end dot
  carries the class itself:
  ```css
  .hp .goal .hp-dot, .hp .hp-end.goal { stroke-width: 3px }
  ```
  A rule on the class alone (`.hp .goal { stroke-width: 3px }`) changes no
  plain dot, because each dot's own attribute beats the inherited value, and
  on a line it reaches only the elements that carry the class themselves:
  the end dot and the legend key. The clip's `+ 2` (see "Layout") keeps a
  ring up to 4 px whole on the plot's edge for a dot up to r 10. For phones, the server picks the radius
  per request: `width, _ := hx.Size(r, 640, 0)`, then `Radius: 9` below
  some width (say 420 px) and `6.5` above. Neither needs an API of its own.
- `.hp { max-width: 100%; height: auto; overflow: visible; touch-action: pan-y pinch-zoom }`.
  The `touch-action` lets a sideways finger drag reach the client as
  pointer events (the touch scrub) while vertical scrolling and pinch zoom
  keep working; spec.md §3.4 makes it a MUST for replacement stylesheets.
- The brush (rev 2): `.hp .hp-brush { fill: currentColor; fill-opacity: .1;
  pointer-events: none }` plus the indicator edge below for the client's
  `rect.hp-brush` (forced colours: `Highlight` at 25% with a `Highlight`
  edge), and `:is([hx-plot\:brush],[data-hx-plot\:brush]) .hp
  { cursor: crosshair }` over brushable charts.
- Indicator edge: `.hp-crosshair` (no longer `--hp-text-muted` at 60%),
  `.hp-band-hl` (its 6% `--hp-text` wash kept) and `.hp-brush` get
  `stroke: var(--hp-text-muted); stroke-opacity: 1; stroke-width: 1.5px;
  vector-effect: non-scaling-stroke` (see "Accessibility" for why).
- `client/hx-plot.css` is `Stylesheet()` byte for byte, for servers in other
  languages; `TestStylesheetFile` checks it (and fails when it is missing:
  npm would pack without it silently) and `go test ./plot -run StylesheetFile
  -update` writes it. `client/build.mjs` also refuses to pack when a
  `package.json` "files" entry is missing, and `client/LICENSE` is the
  repository's (checked by `client`'s `TestPackageFiles`).
- The stylesheet never uses `@layer`, `@import` or `!important`, so a page
  can load it inside a cascade layer of its own (`@import
  url(hx-plot.css) layer(charts)`) and order it against its other styles;
  a Go test in `plot` fails if `Stylesheet()` contains any of the three.
  `@media` blocks are fine. Requested by Puckdelta.
- `@media (prefers-reduced-motion: no-preference) { .hp-anim … { transition: d .35s, x …, cx …, cy …, r …, opacity … ease-out } }`.
  Bars and areas are paths, so `d` carries their transitions (this works in Chromium
  and Firefox; Safari snaps, which is acceptable).
- Refetch keeps the frame: `.htmx-request .hp, .hp.htmx-request { opacity: .6; transition: opacity .2s .5s }`.
  The half-second delay matters: htmx 4 puts `htmx-request` on the requesting
  element itself when it has no `hx-indicator`, so a polling wrapper carries it on
  every poll, including bodiless 304s. Without the delay every chart would pulse
  each poll; with it only a request slower than 0.5 s dims the chart.
- Tooltip (`.hp-tip`): a fixed-position card in surface color with a hairline border
  ring and shadow. Values come first and are strong, names follow in secondary ink.
  Each row is keyed by a short colored line (`.hp-key` using `.hp-sN`). The client
  builds `div.hp-tip > div.hp-tip-t` (heading) and `div.hp-tip-row > span.hp-key.hp-sN
  + b.hp-tip-v + span.hp-tip-n`; the stylesheet styles exactly these classes.
  An empty value (`b.hp-tip-v:empty`, spec §3.5) is not displayed, so the
  row's 6 px gap does not push its name away from the key.
  The key also carries the series group's author classes (see "Tooltip DOM").
  The card is at most 320 px wide and long content wraps inside it: the heading
  (a band category the axis truncates) and values (repeated observations)
  break with `overflow-wrap: anywhere`, while the series name keeps its own
  width (`flex: none`) up to 60% of the row and is ellipsized beyond, so a row
  is never identified by its color alone. The 60% leaves room for a value, so
  after an empty one (`.hp-tip-v:empty + .hp-tip-n`, as when `ValueFormat`
  returns `""` for every point) the name loses the cap (`max-width: none;
  flex: 0 1 auto; min-width: 0`): it shows in full, and one longer than the
  card shrinks to the card's edge and is ellipsized there. Rows with a value
  are unchanged.
- The token selectors also match a standalone file's own root
  (`svg.hp:root[data-theme="dark"]`, and `svg.hp:root:not([data-theme="light"])`
  under the dark media query), because there `:root` is the `<svg>` itself.
- The `@media (forced-colors: active)` block gives text, grid and frame the system
  colors, but keeps the series palette on data marks and keys
  (`.hp-marks`, `.hp-key`, `.hp-end` get `forced-color-adjust: none`), the usual
  data-viz practice: with every series in `CanvasText` the legend and grouped bars
  could no longer tell series apart. The tooltip opts out of forcing to keep its
  keys, so its text (`.hp-tip-t`, `.hp-tip-v`, `.hp-tip-n`) is set to `CanvasText`
  explicitly rather than following page tokens that may not match the system
  theme. The band highlight becomes a 2 px `Highlight` outline over a 25%
  `Highlight` wash: the normal 6% wash is about 1:1 against `Canvas`, and in
  band mode it is the only on-plot mark of the active category.
- Waterfall (W2): `.hp-up { fill: var(--hp-surface); stroke: currentColor;
  stroke-width: 1.5px }`, `.hp-down { fill: currentColor }`, `.hp-total
  { color: var(--hp-text-muted) }` and `.hp-link { stroke:
  var(--hp-text-muted); stroke-width: 1px }`. Without the stylesheet the
  presentation attributes keep the encoding in monochrome: an increase
  `fill="none" stroke="currentColor"`, a decrease and a total
  `fill="currentColor"`. In the forced-colours block `.hp .hp-up { fill:
  Canvas }` keeps an increase hollow against the system background.
- Box and candle (W3): `.hp-box { fill: currentColor; fill-opacity: .12;
  stroke: currentColor; stroke-width: 1.5px }`, `.hp-median { stroke:
  currentColor; stroke-width: 2px }`, `.hp-outlier { fill:
  var(--hp-surface); stroke: currentColor; stroke-width: 1.5px }`,
  `.hp-candle { stroke: currentColor; stroke-width: 1px }` and `.hp-ohlc
  { fill: none; stroke-width: 1.5px }`; a candle's direction uses the
  waterfall's `.hp-up` and `.hp-down`. In the forced-colours block `.hp
  .hp-outlier { fill: Canvas }` keeps an outlier hollow.
- Bubble (W4): `.hp .hp-bubble { fill-opacity: .55; stroke-width: 1px }`
  beside the existing `.hp .hp-dot { stroke: var(--hp-surface) }`, which
  already gives a bubble its surface ring (a bubble is also `hp-dot`), so
  the rule repeats nothing `.hp-dot` sets. Without the stylesheet the
  `fill-opacity="0.55"` presentation attribute keeps bubbles translucent.
  The forced-colours block's `.hp .hp-dot { stroke: Canvas }` covers
  bubbles, and `.hp-marks` is exempt from forcing, so they keep the
  series colour. No transition change: `.hp-anim circle` already
  transitions `r`.
- Annotations (W13): `.hp .hp-span { fill: var(--hp-text); fill-opacity:
  .06; pointer-events: none }`; a `RuleX` line carries `hp-rule`, so the
  existing `.hp .hp-rule` styles it as a `RuleY`. Without the stylesheet
  the presentation attributes keep them legible in monochrome (a span
  `fill="currentColor" fill-opacity="0.06"`, a rule `stroke="currentColor"
  stroke-opacity="0.5"`, as `RuleY`'s). Spans need no transition rule:
  `.hp-anim path` already transitions `d`. In the forced-colours block
  `.hp .hp-span { fill: Highlight; fill-opacity: .25 }` (the band
  highlight's wash, which a 6% `CanvasText` would lose against `Canvas`),
  and the existing `.hp .hp-rule { stroke: CanvasText }` covers `RuleX`.
  `g.hp-annot` is not inside `.hp-marks`, so annotations are not exempt
  from forcing: they are context, not series.
  - **Coloured annotations** (`Class`). Both theme rules above are
    `.hp .hp-span` and `.hp .hp-rule`, specificity (0,2,0), so an author
    rule of one or two classes loses to them or wins only by order, and
    the series recipe (`:is(.hp, …) .team-tor { color: … }`) does nothing
    here, because spans and rules are painted with `fill` and `stroke`
    from the theme, not `currentColor`. The documented recipe is
    order-independent at (0,3,0):
    ```css
    :root { --pd-edm: #00205b; --pd-period: #5f6b7a }
    @media (prefers-color-scheme: dark) { :root:not([data-theme="light"]) { --pd-edm: #8fb3ff } }
    :root[data-theme="dark"] { --pd-edm: #8fb3ff }
    @media (forced-colors: none) {
      .hp .hp-span.pd-edm { fill: var(--pd-edm); fill-opacity: .15 }
      .hp .hp-rule.pd-period { stroke: var(--pd-period); stroke-opacity: .8 }
    }
    ```
    The `forced-colors: none` wrapper is the forced-colours caveat: at
    (0,3,0) the author rule also outranks the forced-colours block's
    `.hp .hp-span` and `.hp .hp-rule`, which would trade the `Highlight`
    wash and the `CanvasText` rule for a page colour that the system
    theme then forces or not depending on the engine (`g.hp-annot` is
    not exempt). Inside the wrapper the theme's forced colours apply as
    for an unclassed annotation. The other caveats are the series
    recipe's: the palette's checks don't cover the page's colours, a
    span's opacity is the page's to choose (stacked spans darken), and a
    standalone file has only the Theme CSS, so its annotations stay
    neutral.
- Shapes (`Shape`): `.hp .hp-shape { fill: none; stroke: var(--hp-axis);
  stroke-opacity: 1; pointer-events: none }` (the baseline's ink; the
  presentation attributes `fill="none" stroke="currentColor"
  stroke-opacity="0.3"` keep it legible without the stylesheet, as the
  baseline's do), then `.hp .hp-shape-fill { fill: var(--hp-text);
  fill-opacity: .04; stroke: none }`, after it so that it wins at the
  same (0,2,0) (presentation attributes `fill="currentColor"
  fill-opacity="0.04"`). In the forced-colours block `.hp .hp-shape {
  stroke: CanvasText } .hp .hp-shape-fill { fill: CanvasText }`, as for
  the baseline and rules: how far forcing reaches SVG strokes and fills
  varies by engine. Author classes colour them at (0,3,0) inside
  `@media (forced-colors: none)`, as for the other annotations:
  `.hp .hp-shape.red { stroke: var(--rink-red) }`. The axis ink is under
  3:1 against the surface (`#c2c2c2` light, `#474747` dark), which is
  fine for a backdrop; where the markings carry meaning (a shot map's
  boards), the page colours them for 3:1, as the shot-map recipe does.
- Cells (`Cells`): `--hp-seq-1` … `--hp-seq-7` are declared with the other
  tokens (light and dark, from `Palette.Sequential`), then
  `.hp-q1{fill:var(--hp-seq-1);fill-opacity:1}` … `.hp-q7{…}` (one
  class, so legend keys and cells take them alike; `fill-opacity:1`
  overrides the presentation fallback) and `.hp .hp-cell{stroke:var(--hp-surface)}`,
  a hairline in the surface colour between neighbouring cells. Inside the
  reduced-motion block, `.hp-anim .hp-cell{transition:d .35s
  ease-out,fill .35s ease-out,opacity .35s ease-out}`, so a cell that
  changes step fades to its new colour. In the forced-colours block
  `.hp .hp-cell{stroke:Canvas}`; cells sit in `.hp-marks`, which keeps its
  colours (`forced-color-adjust: none`), so the ramp stays readable.
  `.hp .hp-shape` already has `pointer-events: none`, so over-shapes in
  `g.hp-overlay` let the pointer through to the data. The client's focus
  ring (`circle.hp-focus`, a 2 px stroke in `currentColor`, the text ink)
  gets `.hp circle.hp-focus{filter:drop-shadow(1px 0 var(--hp-surface))
  drop-shadow(-1px 0 …) drop-shadow(0 1px …) drop-shadow(0 -1px …)}`
  (`focusHalo`), a 1 px halo in the surface colour on both sides of the
  ring, and the same in `Canvas` in the forced-colours block (circles
  only: mode `el`'s planned `path.hp-focus` brings its own
  `path.hp-halo`, new-marks.md). Over the
  ramp's darkest steps the bare ring measured 1.38:1 (`hp-q7`, light)
  and about 1.05:1 (dark); with the halo one of its two inks stands off
  any colour under it by at least the square root of text against
  surface. Over the bare surface the halo is invisible; on a scatter
  chart it shows only where the ring crosses a dot or a bubble. Four unblurred shadows, not a blur, so the halo is a
  whole pixel; a browser without CSS filters on SVG elements shows the
  bare ring. `TestCellRules` pins both rules, and the gallery case of
  `client/browser/examples.browser.mjs` (`cellFocus`) measures Chrome's
  pixels over `hp-q7` and `hp-q6` in both schemes, with and without
  forced colours, at 3:1 or more, and checks that the cells keep their
  ramp and `Canvas` separators under forced colours.
- Pies (`Pie`): `.hp .hp-slice{stroke:var(--hp-surface)}` parts the
  slices; `.hp-series.hp-neutral,.hp-key.hp-neutral{color:var(--hp-text-muted)}`
  comes after the slot rules and outranks them, so the rest is neutral in
  the chart, the legend and the tooltip; `.hp .hp-leader{stroke:var(--hp-text-muted);stroke-opacity:1}`.
  `.hp-anim .hp-slice{transition:none}`, inside the reduced-motion block,
  is for other servers: the Go renderer never writes `hp-anim` on a pie.
  The client's outline in mode `el` is `path.hp-focus` over
  `.hp .hp-halo{stroke:var(--hp-surface)}`; with 2 px of ink over 4 px of
  surface it measured 4.26:1 or more against every slot and `Other` in
  both default schemes. Under forced colours slices and halo are stroked
  in `Canvas`, `path.hp-focus` in `Highlight` and leaders in
  `CanvasText`.
- Horizontal charts and funnels (W6) add no rule. A row band (`hp-hit`)
  is `fill="none"` by its attribute, `path.hp-focus` outlines it like any
  target, and `hp-funnel` is a hook for pages, drawn as `hp-bar`.
- Bullets and gauges (W7): `.hp-range,.hp-target,.hp-gauge-track{color:var(--hp-text)}`
  puts them in the text ink inside a series group too,
  `.hp-range-edge{stroke:var(--hp-text-muted);stroke-opacity:1}` and
  `.hp .hp-gauge-label{fill:var(--hp-text)}`. `.hp-anim .hp-gauge-value`
  has no transition, as a slice has none. Under forced colours the tints
  are `GrayText`, and the edges and targets `CanvasText`.
  `.hp .hp-bullet{stroke:var(--hp-surface);stroke-width:2px;paint-order:stroke}`
  (`Canvas` under forced colours) outlines a bullet's bar: half of the
  stroke is under the fill, so 1 px shows and the bar keeps its size.
- Dumbbells, slopes and diverging bars (W11) add no rule: `hp-link`,
  `hp-leader`, `hp-label` and `hp-neutral` have theirs, and `hp-end-label`
  is a hook for pages. A dot's position glides under `hp-anim` as a circle's
  `cx` and `cy` or a symbol's `d`, and a link's as its `d`, so they snap
  where the browser does not animate `d`.
- Treemaps (`Treemap`): `.hp .hp-tile,.hp .hp-group{stroke:var(--hp-surface)}`
  (`Canvas` under forced colours) and
  `.hp .hp-tile-label,.hp .hp-group-label{fill:var(--hp-text);stroke:none}`,
  which outranks the muted ink and the halo of `.hp-label`. The wash is
  the tile's `fill-opacity` attribute, as an area's is. In the table,
  `.hp-table:has(tbody th+th) th:nth-child(2){text-align:left}` sets the
  leaves' column at the left, as the groups' is, not at the right like a
  number. Under forced colours the names are `CanvasText` with the halo in
  `Canvas`, as all text of a chart is.
- Heatmaps (`Heatmap`) add to the cells' rules
  `.hp .hp-nodata{fill:none;stroke:var(--hp-text-muted)}` (`CanvasText`
  under forced colours), after `.hp .hp-cell`'s surface stroke, and, for a
  value printed in a cell, `.hp .hp-cell-label{stroke:none}` and
  `.hp .hp-cell-label.hp-q1{fill:var(--hp-on-seq-1)}` … `.hp-q7`. The
  halo of other labels would show as a smudge on a cell. Under forced
  colours the cells keep their ramp, so `.hp .hp-cell-label` has
  `forced-color-adjust: none` to keep the ink that goes with it. The
  `--hp-on-seq-N` tokens are worked out from `Palette.Sequential` when it
  is `#rgb` or `#rrggbb`, and are the default theme's for a step written
  any other way; a page that sets `--hp-seq-N` in its own CSS sets
  `--hp-on-seq-N` too.
- `.hp-table`: a visually tidy table that is also screen-reader friendly, with
  tabular numerals. `.hp-sr` is visually hidden text for screen readers (1 px,
  `clip-path: inset(50%)`).

## Accessibility

- `role="img"`, `aria-labelledby` points to `<title>` and `aria-describedby`
  to `<desc>`, and `tabindex="0"` makes the chart keyboard-reachable (the
  client binds arrow keys). Until rev 2 QA, `aria-labelledby` named both
  title and desc; Chrome then made the name "title + desc" and the
  description the desc again, so a screen reader read the description
  twice on every focus (verified in Chrome's accessibility tree).
- The active point's on-plot indicators (`.hp-crosshair`, `.hp-band-hl`,
  `.hp-brush`) are the chart's keyboard focus state, so each has an edge at
  3:1 or more against the surface (WCAG 1.4.11): a 1.5 px
  `--hp-text-muted` stroke with `vector-effect: non-scaling-stroke`, which
  antialiasing never thins below 75% of a pixel (`#666` on white: 3.4:1 at
  worst; dark `#9c9c9c` on `#191919`: 4.2:1). The washes alone measured
  about 1.1:1 to 1.6:1 in Chrome. `TestActivePointIndicatorsContrast`
  checks both default palettes. In mode `xy` the focus state is the
  client's ring, `circle.hp-focus`, with a halo in the surface colour so
  that it shows over cells of any step (see "CSS", cells).
- The auto description is factual and brief, for example: "Line chart with 2 series:
  p50, p99. X axis time from Mar 3, 2026 2:00 PM to Mar 3, 2026 3:00 PM. Y axis
  Latency, 0 to 120 ms." It names the chart type(s), the series, and the range of
  each axis. A chart whose series hold no valid value says "No data." in place of
  the ranges (keeping the X range only when x values exist), matching the visible
  "No data". A log axis (W12) adds ", log scale" to its range, and what it
  left out follows the axes: "Y axis 1 to 1,000 ms, log scale. 2 values at
  or below zero are not shown." A waterfall's description names its steps
  and both ranges
  (the running total from the lowest to the highest drawn total):
  "Waterfall chart of Cash over 5 steps, from Opening to Closing. Running
  total from 100 to 130; changes from −20 to +30. Y axis 0 to 200."
  A box plot's description (W3) names its categories, the y range, the
  whisker rule and the outliers: "Box plot of Latency over 4 categories,
  from eu to us. Y axis 0 to 120 ms. Whiskers reach 1.5 interquartile
  ranges; 7 outliers.", adding "1 summary is out of order and not shown."
  when a `Stats` entry is skipped. A candlestick chart's description
  counts the directions, so the hollow and filled bodies are explained in
  words: "Candlestick chart of ACME. X axis time from … to …. Y axis 180
  to 200 USD. 12 candles closed up (hollow) and 8 down (filled).", or
  "… closed up and 8 down, drawn as OHLC bars." when they are narrow,
  adding "1 candle is out of order and not shown." when one is skipped
  (candles inside the x domain only, as in the table). A histogram's (W14)
  names its intervals: "Histogram of Requests: 12 intervals from 0 to 120
  ms. Y axis 0 to 40.", or on time "24 intervals of 5 minutes from … to
  …"; the x range follows only where it differs. A bubble chart's
  description (W4), when every data mark is a sized `Dot`, opens "Bubble
  chart with 2 series: eu-west, us-east." and after the axes adds the
  size: "Size, Requests, 12 to 4,800 (shown as area)." (the label, then
  the range of the drawn sizes); a chart mixing bubbles with other marks
  keeps its own opening and adds the same size sentence. The range
  covers the bubbles with rows (drawn, inside the x domain). Notes
  follow when every size is zero ("Every size is zero, so no bubble
  shows.") and when bubbles were clamped to a quarter of the plot ("2
  bubbles are drawn smaller than their sizes, to fit the plot."; none
  when no bubble is). Annotations (W13)
  add a sentence per kind after the `RuleY` sentences ("Reference line …
  at …."): "Marked: Deploy v2.1 at 2:10 PM; at 2:40 PM; 2 more marks."
  for vertical rules, "Shaded: Maintenance from 2:30 PM to 2:45 PM." for
  `SpanX` ranges and "Shaded on the y axis: Target from 40 to 60." for
  `SpanY`, each naming the first 5 in mark order (with the full label,
  when there is one) and counting the rest ("1 more range"). Only
  annotations that are drawn and meet the domain count: one outside an
  explicit domain, or a range that is not drawn, is left out
  (`describeAnnots` in annot.go).
- **Mode `el` (W5)** is read like any other: the arrows (all four, since
  its rows have no left or right), Home and End step through the rows
  with an announcement each, a step past an end is left to the page, and
  the outline of the active element is the focus state. Every target has
  a native `<title>` that says what the client announces, and the table
  has one row per element. A pie's parts are spoken with their share
  (`"Compute: Spend $450K; Share 45%"`), and its total is in the table's
  footer and the description. A horizontal chart (W6) is read a category at
  a time, top to bottom, every series in one announcement, as mode `band`
  is, and a funnel a stage at a time with its conversions. Touch: a tap
  reads the row under it wherever in the row it lands, and a vertical
  swipe still scrolls the page (`browser/horizontal.browser.mjs`). A
  treemap's leaves (W9) are read group by group, each with its group's name
  first, and its table heads each row by the group and the leaf. A bullet
  is read with its target and its range (`"North: Revenue 310 K; Target 250
  K; Range above Good"`), a gauge with its scale too (W7); neither the
  shade nor the place of a mark is the only sign of either.
  A dumbbell chart (W11) is read a category at a time, every series in one
  announcement with the change in words (`"Ohio: 2020 46%, 2025 58%; Change
  +12%"`), a slope chart a column at a time, and a diverging bar chart a
  category at a time, every level in level order and as a magnitude; which
  side a level is on follows from its name, and the description says which
  levels are the ends and which is the center.
  A heatmap (W10) is read cell by cell, `"Mon, 2 PM: Latency 45 ms"` or
  `"… no data"`, in the four directions of the grid, with Home and End for
  the ends of a row and Ctrl+Home and Ctrl+End for those of the chart. A key
  stopped at an edge announces its cell again. The table has the grid's
  own rows and columns, with headers for both.
  A radar (W8) is read a spoke at a time, clockwise, and a unit chart a
  category at a time, every series in one announcement (`"Range: 2025 72,
  2026 no data"`); no key stops at a single icon.
- `Chart.Table()` returns a `<table class="hp-table">` whose `<caption>` is the
  title (or "Chart data"), with one row per x value and one column per series. The x
  column is headed by `X.Label`, or "Time" (time axes), "Step" (a waterfall),
  "Category" (a pie, a horizontal chart, a radar, a unit chart), "Stage" (a funnel), "Item" (a
  treemap, after a "Group" column when it has groups), "Name" (a gauge) or "X" when
  that is empty (a heatmap's table is a matrix, with an empty corner). Values
  use the same formatter plus unit. Dot labels become the first column when present.
  A chart of only dots lists one row per point instead (Label, Series when there
  are several, X, Y); with a sized `Dot` (W4) the Y column is two part
  columns, Y and the size label (see "Bubble" under "Output structure"). Put it in `<details>` or a toggle so it stays reachable
  without hovering.
- **Table ids (rev 2).** The table is `<table class="hp-table" id="{ID}-table">`
  and every body row has an id: `{ID}-r-{rowkey}`, where `{rowkey}` is the
  FNV-1a key of the row's `k`, assigned with `uniqueKey` over the table's
  rows in order (so a band row's key equals the bars' `{catkey}`); in a
  point table it is `{seriesKey}-{key}`, with `uniqueKey` per series, so a
  repeated x in one series gets `hash(k + "#1")`. The morph then keeps a
  row's node for as long as its x stays in the table, so a screen reader's
  reading position stays on the same data while a live window slides, and
  slides cost one removal and one insertion. `Table` stays an ascending
  table: the extension keeps a reader who scrolled to the end at the end
  (spec.md §6.8.7), and keeps an expanded `<details>` open across morphs.
- **Values with parts (W2).** A reading with several numbers (a waterfall
  step's change and running total) is one string of labelled parts,
  `"Change +12; Total 140"` (spec.md §3.5): the tooltip, the keyboard
  announcement and the native `<title>` say the whole reading in one
  string, which the client speaks unchanged, and every change states its
  sign, so direction never depends on the hollow or filled bar. A part
  with no value is left out rather than read as "no data" (a total step
  reads `"Total 140"`); only a step with nothing to read is `"–"`, which
  the client speaks as "no data". The table gives each part its own
  column (`th[data-hp-part]`, spec.md §3.8), so a screen reader's table
  navigation reads Change and Total as columns with headers; a missing
  part's cell is written in the missing form below. The part labels are
  English words the server writes, like every formatted value, and join
  the locale item on the roadmap. Boxes and candles (W3) read the same
  way: `"Low 2; Q1 4; Median 5; Q3 7; High 9; Outliers 2 (21, 40); n 40"`
  and `"Open 10.2; High 12; Low 9.8; Close 11.5; Change +1.3"`, each part
  a column of the table; a candle's change states its sign, so direction
  never depends on the hollow or filled body (nor on the OHLC ticks).
  A bubble (W4) reads `"41 ms; Requests 1.2K"`, so its size is said in
  words, never left to the circle's area; in the point table the y value
  and the size are two part columns.
- **Missing values** show an en dash, which NVDA and JAWS skip at their default
  punctuation level, so the dash alone would read as a blank cell or a name
  with no value. A table cell holds `<span aria-hidden="true">–</span><span
  class="hp-sr"> no data</span>`, and the client's announcement speaks a `"–"`
  value as "no data". (Without the stylesheet the cell reads "– no data".)
  An empty value (`Dot.ValueFormat`'s `""`, a marker with no value worth
  reading) is not missing: its cell is empty and the announcement reads
  the entry's name alone (`"Keller · 10: Goals"`), never "no data".
  A caller's own text may be a dash too: a formatter's, a `Dot`'s label or
  a series' name, with or without spaces around it. The table then writes
  the same cell, since the dash would be skipped whoever wrote it.
- **Screen-reader browse mode.** NVDA and JAWS stay in browse mode on a focused
  `role="img"`, where the arrow keys move their virtual cursor and never reach
  the page, so keyboard reading works for screen-reader users only after they
  switch to focus mode (NVDA+Space; in JAWS, Insert+Z turns the virtual cursor
  off). The chart does not
  advertise the keys (`aria-keyshortcuts`) or switch itself to
  `role="application"`: the server cannot know whether the optional client is
  loaded, and `role="application"` takes away the screen reader's own reading
  commands. The description and the data table carry the content either way.
  Changing this is a client design decision (see the client section).
- **Gestures (rev 2)** have keyboard paths: Enter selects the active point,
  and with `hx-plot:brush` Shift+ArrowLeft/Right (and Shift+Home/End) extend
  a range, drawn as `rect.hp-brush`, that Enter commits and Escape cancels;
  the range is announced as "{t0} to {t1}". They do not reach everyone:
  touch cannot brush, mobile screen readers cannot select or brush, and
  NVDA/JAWS in browse mode get only a `detail` 0 click, which selects the
  active keyboard point (spec.md §8 has the table). So the guide and the
  dashboard pair every gesture with plain HTML: a link per table row for
  select and a `datetime-local` from/to form for zoom (spec.md §5.5), plus a
  polite live region the server updates after the request.

## Sparkline

`Sparkline` renders a compact, axis-free SVG (default 120×28) for stat tiles: a
2 px line, an optional area wash, and an accent end dot. It is `role="img"` with an
`aria-label` built from Label plus first, min, max and last values, each with
`Unit` (shortened past 32 runes) and formatted by `Format` when set, so a tile
showing "212 ms" is not read as "212". NaN creates gaps. Like `Chart`, it has
`WriteTo`, `HTML` (so templates never cast bytes to `template.HTML` themselves)
and `Component`.
Its root is `<svg class="hp-spark">`, deliberately not `hp`: spec.md makes
every `svg.hp` a chart (§1, §6.4) with the §3.2 contract (id, `data-hp`,
`tabindex`, title and desc), which a sparkline does not meet, so with `hp`
the client and any spec validator took it for a broken chart (it was
`hp hp-spark` before rev 2; `TestSparklineIsNotAChart`). Inside it uses the
chart classes (`hp-s1`, `hp-line`, `hp-area`, `hp-end`), and the stylesheet
declares the tokens on `.hp-spark` too, so the same stylesheet themes it.
The y extent is the data's own (no forced zero) with 4 px of padding; the end dot
is `circle.hp-end` with r = 2.5. Width and Height must be in [10, 32768], and
`Class` follows the marks' rules (see "Public API"); `Render` returns an
error for either. A non-empty `Class` is written after `hp-s1` on the
sparkline's group (`<g class="hp-s1 team-tor">`), so the recipe under
"CSS" colours a sparkline like its chart series. No data
gives an empty frame labelled "{Label}: no data". It has no ids, so it can be
repeated freely on a page.

## htmx 4 integration (package hx)

htmx 4.0.2 is current (released 2026-11-18; 4.0.0 was 2026-08-28). Key
facts verified against four.htmx.org:
- Requests use `fetch()`. Inheritance is explicit (`hx-target:inherited`).
  Events are named `htmx:phase:action` (for example `htmx:after:swap`). All
  responses swap except 204/304 (`config.noSwap`; see the error-page pitfall
  below).
- Core swaps include `innerMorph`/`outerMorph`, which preserve node identity.
  **This is the main live-update mechanism.** (Corrected in rev 2: it is
  htmx's own morph, not idiomorph. For each new child it takes an old
  sibling that shares an id from its id set, else one that `isEqualNode`,
  else the first of the same tag without a conflicting id, looking ahead
  `morphScanLimit` (10) siblings; text nodes and id-less elements therefore
  match by position. A new element whose id is not in the old tree is
  inserted fresh. Options are global only: `morphIgnore`, `morphSkip`,
  `morphSkipChildren`, `morphScanLimit`. Extensions can veto a node or an
  attribute with `htmx_before_morph_node` and `htmx_before_morph_attr`.)
- Extension facts that rev 2 relies on (htmx 4.0.2 `htmx.js`):
  `htmx_after_swap` also fires for a 304 or other no-swap response, with
  `ctx.swap === "none"`; `htmx_before_swap` sees the old DOM and the new
  fragments (`detail.tasks[i].fragment`); `htmx_before_settle` runs right
  after the morph, before the browser renders; `htmx_after_init` fires only
  for elements with an `hx-<verb>` attribute, so `hx-plot:*` elements are
  found by scanning in `htmx_after_process`; `htmx_before_cleanup` fires only
  for elements that have `_htmx` (`api.htmxProp(elt)` creates it); changing
  any `hx-*` attribute (including `hx-plot:*`) in a morph re-initializes the
  element; `api.attributeValue` applies `htmx.config.prefix` (default
  `data-hx-`), `metaCharacter` and `:inherited`; a custom swap style name
  cannot contain `:`; view transitions are off by default and run swaps
  through a serial queue when on. hx-sse swaps each unnamed message with the
  public `htmx.swap`, so all swap hooks fire for SSE frames too.
- More extension facts for rev 2 (checked in the 4.0.2 source after the
  design review): `registerExtension` returns `false` when the name is not
  in `htmx.config.extensions` (read once, from the meta tag, at startup) or
  is already registered, and `undefined` on success, calling `init(api)`
  synchronously only on success, so "started" is best detected in `init`;
  `api.triggerHtmxEvent(elt, name, detail, bubbles)` runs extension hooks
  (`name` with `:` → `_`), applies `metaCharacter` to the name, logs under
  `logAll`, and dispatches a cancelable `CustomEvent` (on `document` when
  `elt` is detached); `hx-on::plot:select` is shorthand for
  `hx-on:htmx:plot:select`, and with a metaCharacter `hx-on--plot-select`
  maps to `htmx-plot-select`, the name htmx dispatches (but `hx-on` code
  is compiled with `new Function`, in `#executeJavaScript`, so it needs
  `script-src 'unsafe-eval'` and does not run under the examples' strict
  policy, where pages use `hx-trigger` or `addEventListener` in a script
  file; htmx's `hx-csp` extension with `safeEval` is the nonce-based
  alternative, untested here); `hx-config` (HCON or
  JSON, own attribute or `:inherited`) is merged into `ctx.request` when the
  request context is created, so `hx-config="plot.slide:false"` arrives as
  `ctx.request.plot.slide`, and SSE messages reuse the stream's context;
  `htmx_before_settle` gets `{task, newContent, settleTasks}` but no `ctx`,
  so per-request settings must be captured in `htmx_before_swap`; a task
  runs as a view transition when
  `task.swapSpec?.transition ?? mainSwap?.transition ?? ctx.transition`;
  after settle core applies the swap's `scroll:`/`show:` modifiers;
  `hx-ignore` (and `data-hx-ignore`) excludes a subtree from processing;
  `hx-sync="<selector>:<strategy>"` shares one request queue per selected
  element, where a new `replace` request aborts the one in flight and a new
  `drop` request is dropped while one is in flight.
- `<hx-partial hx-target="#id" hx-swap="…">…</hx-partial>` updates several targets
  from one response, after the main swap.
- Extensions are loaded by script tag; there is no `hx-ext`. Register them with
  `htmx.registerExtension(name, {init(api), htmx_config_request(elt, detail), htmx_after_swap(elt, detail), …})`.
  Hook names use underscores. `detail.ctx.request.body` is a `FormData` during
  `htmx_config_request`.
- `hx-sse` extension: `<div hx-sse:connect="/stream" hx-swap="innerMorph">`. Each
  unnamed `data:` message is swapped into the element. Named events (`event: foo`)
  dispatch DOM events (`htmx.trigger` on the stream element, with the name
  verbatim, bubbling; a named event is never swapped). An `hx-trigger`
  `from:` selector is resolved once, so listen `from:body` when the stream
  element is replaced (the sse-events recipe). `id:` and `Last-Event-ID` handle replay, and `retry:` sets
  the reconnect delay. A new stream (not a reconnect) has no `Last-Event-ID`,
  so a listener that must not miss a change also fetches on
  `htmx:sse:after:connection from:body`, which `hx-sse` fires, bubbling, on the
  stream element each time a stream opens (`hx-sse.js`, both on the first
  response and after a reconnect). Multi-line data uses repeated `data:` lines.
  CDN: `https://cdn.jsdelivr.net/npm/htmx.org@4.0.2/dist/ext/hx-sse.min.js`.
- `hx-ptag` extension: the server sends `HX-PTag: "v42"`, the client echoes it as
  the `HX-PTag` request header, and the server replies `304` when unchanged, which
  skips the swap. The `hx-ptag="v42"` attribute seeds the initial tag.
  CDN: `…/dist/ext/hx-ptag.js`.
- Request headers: `HX-Request: true`, `HX-Request-Type: full|partial`,
  `HX-Source` (`tag#id`), `HX-Target` (`tag#id`).

Package `hx` API:

```go
func IsRequest(r *http.Request) bool                 // HX-Request: true
func IsPartial(r *http.Request) bool                 // HX-Request-Type: partial
func Tag(b []byte) string                            // quoted, stable content hash: `"hp-1a2b3c4d5e6f7a8b"`
func CheckPTag(w http.ResponseWriter, r *http.Request, tag string) bool
     // sets HX-PTag; if the request's HX-PTag equals tag, writes 304 and returns true
type Stream struct{ … }                              // SSE writer, safe for concurrent use
func NewStream(w http.ResponseWriter, r *http.Request) (*Stream, error)
     // sets Content-Type: text/event-stream, Cache-Control: no-cache, X-Accel-Buffering: no;
     // errors if w can't flush (via http.ResponseController)
func (s *Stream) Send(html []byte) error             // unnamed message; splits lines into data: fields; flushes
func (s *Stream) SendID(id string, html []byte) error
func (s *Stream) Event(name string, data []byte) error // named event (DOM event on the client)
func (s *Stream) Retry(d time.Duration) error
func (s *Stream) Comment(text string) error          // keep-alive
func (s *Stream) LastEventID() string                // from the reconnect request header
func Partial(target, swap string, content []byte) []byte // <hx-partial hx-target=".." hx-swap="..">content</hx-partial>, attrs escaped
func Size(r *http.Request, defW, defH float64) (w, h float64)
     // reads "hp-w"/"hp-h" query or form params sent by the client extension, clamped to [50, 4096]
const HeaderRequest, HeaderRequestType, HeaderPTag, HeaderLastEventID // header names
const MinSize = 50; const MaxSize = 4096                               // Size bounds

// rev 2: the Level 3 gesture parameters (spec.md §5)
type Selection struct{ Chart, X, Y, Series, Key string } // hp-chart, hp-x, hp-y, hp-series, hp-key, raw
func Selected(r *http.Request) (Selection, bool)  // ok when hp-x is non-empty (hp-y or hp-key alone is no selection)
func (s Selection) Time() (time.Time, error)      // X as RFC 3339 (any offset), in UTC
func (s Selection) Float() (float64, error)       // X as a finite number
type Brush struct{ Chart, X0, X1 string }         // hp-chart, hp-x0, hp-x1, raw and unordered
func Brushed(r *http.Request) (Brush, bool)       // ok when hp-x0 and hp-x1 are both non-empty
func (b Brush) Times() (t0, t1 time.Time, err error)  // = TimesIn(time.UTC)
func (b Brush) TimesIn(loc *time.Location) (t0, t1 time.Time, err error)
     // RFC 3339 (any offset), or HTML datetime-local (no offset) read in loc; UTC, ordered t0 <= t1
func (b Brush) Floats() (x0, x1 float64, err error)   // parsed, finite, ordered x0 <= x1
const ParamWidth, ParamHeight, ParamChart, ParamX, ParamY, ParamSeries, ParamKey, ParamX0, ParamX1 // "hp-w" … "hp-x1"
```

The gesture readers read the parameters the way `Size` does (`r.Form` when
the handler parsed it, else the query plus an urlencoded body of at most
64 KiB, never a multipart or larger body), so they accept query and form
bodies alike without making the server buffer an upload, and they never
fail or panic on bad input: a missing or empty value is `ok == false`, an
unparsable one an error (prefixed `hyperplot: `) from the typed accessor,
which then returns zero values. The raw strings are untrusted input;
escape them if they are echoed. `spec/conformance/params.json` lists
the cases (its `server` section, run by `TestConformanceParams`).

Both parsers are written by hand to accept exactly what the Python helpers
of spec.md Appendix B accept, so every reference implementation agrees:
numbers follow the JSON grammar (no `NaN`, `Inf`, `+1`, `0x10`, `1_0`,
`.5` or surrounding space) and must be finite after parsing (`1e999` is
rejected); times are `YYYY-MM-DD[Tt]hh:mm[:ss[.fraction]][Z|z|±hh:mm]`,
where an offset needs seconds, fraction digits past nanoseconds are
dropped, no leap second, and the result must lie in years 1 to 9999 in
UTC (as Python's `datetime`). The form without an offset is HTML's
`datetime-local`, which lets a plain from/to form send a zoom with no
script (spec.md §5.3, §5.5); `Brush.TimesIn` reads it as a wall time in
the chart's zone (a nil location is UTC). Where that zone's clocks change
it does not keep `time.Date`'s choice, which depends on the side of UTC
the zone is on (02:10 in New York's skipped hour came back as 01:10 EST,
so a range across the gap was reversed): like JavaScript's `Date` and
Python's `fold=0`, a repeated wall time is its first instant and a
skipped one is read with the offset before the change (`wallTime` in
`hx/gesture.go`; `TestParseTimeWallClock` checks every quarter hour around
the changes of several zones against a brute-force reading, and
`params.json` has a gap and a repeat case). Year 0000 is rejected as
written, and offset minutes run to 59, in Go and in the Python helper
alike.
`Selection.Time` requires an offset: an `hp-x` is a key the server wrote.
`FuzzParseTime`, `FuzzParseNumber` and `FuzzGestureParams` check that the
parsers never panic, that accepted times round-trip and agree with
`time.Parse`, that every finite float64 in `encoding/json` form parses
back to itself, and that `Size` stays in bounds for any request.

Security: escape `target` and `swap` attribute values. Normalize CRLF and lone CR
to LF and split on LF so a value can never inject SSE fields (a lone CR is an SSE
line terminator, so it becomes a line break rather than being dropped). Event
names must not contain CR, LF, or NUL and must not be empty. Event ids must be
printable ASCII (U+0020–U+007E) with no leading or trailing space, because hx-sse
sends the last id back as the `Last-Event-ID` fetch header: browsers throw on
characters above U+00FF (so every reconnect fails), send Latin-1 as single bytes,
and trim surrounding spaces, so such an id could never compare equal to
`LastEventID()`. Invalid names and ids are rejected with an error and nothing is
written. Comments are split the same way.

Behavior details, settled during implementation and checked against the htmx
4.0.2 sources (`dist/ext/hx-sse.js`, `dist/ext/hx-ptag.js`):
- `IsPartial` also requires `HX-Request: true`.
- `CheckPTag` compares tags after trimming whitespace, a `W/` prefix, and one pair
  of surrounding quotes, because hx-ptag echoes the response header verbatim but
  the seeding `hx-ptag` attribute is often written unquoted. An empty tag
  disables the check. On a match it drops `Content-Type`/`Content-Length` and
  writes a bodiless 304.
- `Retry` writes a bare `retry:` block (applied at once by EventSource) **and**
  repeats the field on the next message. hx-sse 4.0.2 drops blocks that carry
  only `retry:` and applies the field only together with data or an event name.
- `Event` always writes at least one `data:` line so that EventSource clients
  dispatch it too.
- Every Stream method returns an error after `r.Context()` is done or after a
  failed write (sticky). Each write sets a write deadline 30 s ahead (when
  supported), so the stream outlives `http.Server.WriteTimeout` while a client
  that stops reading is still dropped. `NewStream` writes nothing and restores
  the headers when `w` cannot flush, so the caller can still send an error.
- `Size` ignores missing, non-numeric, non-finite, zero, and negative values and
  returns the default for them **unclamped** (so a default of 0 can still mean
  "chart default"). Only client-reported values are clamped.
- Returning from an SSE handler makes hx-sse reconnect after its base delay
  (500 ms or `retry:`, ±30% jitter). The delay doubles, up to 60 s, only while
  reconnects fail (network error or non-2xx); any 2xx resets it. So a stream
  handler skips frames that fail to render instead of returning, and one that
  cannot stream answers `503` with `HX-Reswap: none` (no swap on the first
  request, backoff on reconnects), not `204`. To stop for good, send a named
  event that matches the element's `hx-sse:close`. Spec §4.5 states these
  rules, and the replace-don't-morph rule below, for servers in any
  language.

Pitfalls found while building `examples/dashboard`, verified in Chrome against
the 4.0.2 sources (`htmx.js`, `hx-sse.js`, `hx-ptag.js`):
- **Do not morph a new `hx-sse:connect` URL into an existing element.** The morph
  re-initializes the element and the extension cancels its reader, but the read
  loop only stops when the element leaves the document, so it reconnects to the
  old URL and two streams swap into one element. Replace the element instead
  (a plain `innerHTML` swap of its parent removes the old one).
- **An element that htmx processes twice before its stream answers opens two
  streams.** hx-sse's duplicate guard is set only when the response arrives,
  and a morph that inserts a new element processes it once as a placeholder
  and again after the swap. The dashboard swaps its stream element with
  `innerHTML`, triggered by an `HX-Trigger` event that htmx fires after the
  filter response has been swapped, and its container carries
  `hx-morph-skip-children` so the filter morph leaves the stream alone.
- **`load` fires before hx-ptag reads a seeded `hx-ptag` attribute** (load runs
  during element initialization, the seed is read in `htmx:after:init`), so a
  `load` request never sends the seed. `load delay:1ms` sends it.
- **Morphs remove attributes the server did not send**, including the `open`
  of a `<details>` the reader expanded, inline styles and classes a script
  added. The extension keeps the `open` of any `<details>` that holds an
  `hp-table` (spec.md §6.8.7), so pages need no `"open"` in `morphIgnore`
  (v0 pages had `"morphIgnore":["data-htmx-powered","open"]`; the array
  replaces the default, so a page that ignores other attributes keeps
  `data-htmx-powered`). The extension never keeps its own state in
  attributes of server-rendered elements.
- **The "stale table" (roadmap bug 1) was scroll anchoring, not the morph.**
  The table's DOM was current after every poll and SSE message. Opened, the
  table shows its oldest rows; scrolled anywhere, CSS scroll anchoring
  (`overflow-anchor: auto`) lowered `scrollTop` by one row each time the
  morph removed the top row, so the visible rows never changed. The
  extension keeps a table scrolled to its end at its end (follow, spec.md
  §6.8.7), in every browser. Anchoring itself stays on: it is what keeps a
  reader in the middle of a table on the same rows as rows come and go
  (verified in Chrome by `client/browser/tables.browser.mjs`), as spec.md
  §6.8.7 promises, and row ids keep its anchor row the same element. The
  research's `overflow-anchor: none` for the dashboard was dropped for that
  reason: with it, a reader mid-table sees the rows shift under them by one
  per bucket.
- **Deferred htmx and extensions race.** Run from a `defer` script, htmx
  4.0.2 starts on `setTimeout` (the document is no longer `loading`), and
  that timer can fire while a deferred extension script is still
  downloading. The extension then misses htmx's first pass: an
  `hx-sse:connect` element never connects (the "unexplained SSE stall" of
  the bug research, reproduced by the browser tests). The dashboard loads
  htmx and its extensions without `defer`; `hx-plot.js` may keep it,
  because htmx then waits for `DOMContentLoaded`, which follows deferred
  scripts, and every example page defers `hx-plot.js` and its companions.
  A companion loads after `hx-plot.js` and the same way (it does nothing
  if it runs before the core); docs/htmx.md and client/README.md say so.
- **Error pages the handler never wrote are swapped too** (a proxy's 502, the
  503 of `http.TimeoutHandler`, middleware 401/403, ServeMux 404/405), and
  `makeFragment` copies their `<title>` into `document.title`. hx-ptag then
  pins them: it updates the stored tag only from a response with an `HX-PTag`
  header, so after recovery the next poll sends the last good tag and gets a
  304. The guard is client-side: `"noSwap":[204,304,"4xx","5xx"]` (htmx
  matches `Nxx` patterns; the array replaces the default `[204, 304]`). The
  guide and the dashboard set it in the meta tag
  `<meta name="htmx-config" content='{"noSwap":[204,304,"4xx","5xx"]}'>`,
  plus `"plot":{…}` when a page changes the extension's defaults.
- A URL that serves a page or a fragment by `hx.IsPartial` sends
  `Vary: HX-Request, HX-Request-Type`, so caches keep the two apart.
- An element's `hx-get` is read at request time, so a morph that changes it
  (new filters in the URL) takes effect on the next poll; any changed `hx-*`
  attribute also re-initializes the element, which re-fires `load`.

## Client extension (client/hx-plot.js)

Plain ES2020 with no dependencies and no build step: `client/hx-plot.js`
and three optional companions, `hx-plot-brush.js` (brushing),
`hx-plot-tween.js` (the Safari path tween) and `hx-plot-marks.js` (keyed
dots that hover and select in mode `x`, and `data-hp-active`; v0.19.0),
each loaded with its own script tag after it. It works with or without htmx (pointer and keyboard features
use event delegation on `document`). v0 was `client/hyperplot.js`,
registered `htmx.registerExtension("hyperplot", …)`; rev 2 renamed the
file to `hx-plot.js`, registers `plot`, and implements
[spec.md §6](../spec/spec.md#6-the-extension). The bullets under "Behaviour"
describe v0 behaviour, which rev 2 keeps (with the rev 2 names), followed
by the rev 2 implementation.

### Size budget

Measured with terser 5.36 (`-c -m`) and `gzip -9` on 2026-11-26; the
three "after the second review's fixes" rows were re-measured in UTF-8
bytes on 2026-11-29, and the author-classes row in UTF-8 bytes with
`npm run size` (terser 5.51.4) on 2026-12-04. Gzip figures are bytes throughout; the older
`hx-plot*` rows' source and minified figures are characters (see the note
below the table):

| Script | Source | Minified | Minified + gzip |
|---|---|---|---|
| `hyperplot.js` 0.1.0 (v0) | 21,173 | 7,928 | 3,737 |
| `hyperplot.js` after the two bug fixes | | 12,394 | 5,547 |
| `hx-plot.js` 0.2.0 | 40,413 | 14,823 | 6,488 |
| `hx-plot.js` 0.2.0 after the review fixes | 44,567 | 15,899 | 6,866 |
| `hx-plot.js` 0.2.0 after the second review's fixes | 53,042 | 18,318 | 7,797 |
| `hx-plot.js` with author classes on tooltip keys (2026-12-04) | 53,737 | 18,468 | 7,853 |
| `hx-plot.js` with the off-screen keyboard tooltip fix (2026-12-08) | 54,378 | 18,568 | 7,898 |
| `hx-plot.js` with the `scroll-padding-top` inset (2026-12-09) | 55,181 | 18,728 | 7,979 |
| `hx-plot.js` with point keys and hidden points (2026-12-13) | 59,153 | 19,834 | 8,443 |
| `hx-plot.js` with exact ties, key order and tab stops (2026-12-15) | 61,861 | 20,470 | 8,674 |
| `hx-plot.js` with the v0.18.0 trims (2026-12-19) | | 20,315 | 8,587 |
| `hx-plot.js` with entry keys and modifier flags (2026-12-19) | 62,677 | 20,450 | 8,679 |
| `hx-plot.js` with the v0.19.0 trims (2026-12-20) | | 20,210 | 8,592 |
| `hx-plot.js` with Ctrl/Meta+Enter, the geometric tooltip hold and the marks hooks (2026-12-20) | 63,815 | 20,456 | 8,688 |
| `hx-plot.js` with dot symbols (2026-12-23) | 64,648 | 20,644 | 8,755 |
| `hx-plot.js` with groups under `display: none` hidden in Chrome (2026-12-23) | 64,962 | 20,769 | 8,793 |
| `hx-plot.js` with hover mode `el` (W5, 2026-12-23) | 68,460 | 21,933 | 9,262 |
| `hx-plot.js` with the keyboard's row scrolled into view (W6, 2026-12-24) | 68,645 | 21,986 | 9,291 |
| `hx-plot.js` with second row keys (W9, 2026-12-24) | 69,031 | 22,079 | 9,336 |
| `hx-plot.js` with the keys of a grid (W10, 2026-12-24) | 70,041 | 22,304 | 9,448 |
| `hx-plot-brush.js` 0.2.0 | 9,663 | 3,161 | 1,631 |
| `hx-plot-brush.js` 0.2.0 after the second review's fixes | 10,684 | 3,360 | 1,735 |
| `hx-plot-brush.js` without an inline style (2026-12-24) | 10,648 | 3,280 | 1,692 |
| `hx-plot-tween.js` 0.2.0 | 4,717 | 1,674 | 923 |
| `hx-plot-tween.js` 0.2.0 after the second review's fixes | 5,514 | 1,842 | 1,014 |
| `hx-plot-tween.js` leaving dot symbols out (2026-12-23) | 5,743 | 1,856 | 1,023 |
| `hx-plot-marks.js` (v0.19.0, 2026-12-20) | 5,570 | 1,575 | 860 |
| `hx-plot-marks.js` with a large dot's reach (its r plus half its stroke) | 6,064 | 1,658 | 903 |
| `hx-plot-marks.js` with dot symbols (2026-12-23) | 6,696 | 1,784 | 990 |
| `hx-plot-marks.js` using the core's visibility check (2026-12-23) | 6,537 | 1,733 | 971 |
| htmx 4.0.2 `htmx.js` | | 37,541 | 13,414 |
| htmx 4.0.2 `hx-sse.js` | 17,482 | 5,918 | 2,363 |
| htmx 4.0.2 `hx-live.js` | 35,656 | 15,011 | 5,775 |

Until 2026-11-29, `build.mjs` counted the source and minified figures with
a string's `length`, in UTF-16 code units, while gzip was always counted
in bytes. The scripts hold a few non-ASCII characters (`§`, `→`, `…`,
mostly in comments; the minified core keeps one `–`), so the older
`hx-plot*` rows' source and minified figures are characters, a few bytes
under the byte counts; on 2026-11-26 the core read 53,010 and 18,316, the
brush 10,682 and the tween 5,507. `build.mjs` now counts every figure in
UTF-8 bytes, as served, and compares the budgets in bytes.

**Outcome (rev 2 build).** The estimate below was low: the bug fixes alone
took the v0 file to 12,394 bytes minified, and rev 2's start-up, container
attributes, events, select, gesture parameters, `strings` and the companion
hooks added about 2.4 KB more. As the overflow rule says, the brush moved
to `hx-plot-brush.js`, and the tween is its own file; both companions are
within their budgets. The core is **5,006 bytes minified and 2,165 gzipped
over** (18,318 and 7,797 bytes against 13,312 and 5,632). It was 1,511 and 856
over when first built; the review fixes added about 1,080 and 380, and the
second review's fixes the rest: marks redrawn inside the swap, a deferred
mode decision, records that survive task copies, settings validation,
history copies without inline styles, tooltip placement in transformed
dialogs, a hoverable tooltip, and autosize on added content without htmx.
No spec-1 feature was dropped to fit. Getting back under 13 KiB would
have meant cutting about 27% of the minified core, a rewrite rather than
a trim (moving select and its parameters out would save only about 250
bytes gzipped), so the maintainer raised the core budget (2026-11-29;
see "Revised" below). The minified build drops the test-only exports
(`globalThis.__HYPERPLOT_TEST__` blocks) with terser's `--define`.

The v0 budget was 8 KiB minified, with 260 bytes left. Rev 2 adds, by
estimate in minified bytes: container-attribute selectors, start-up through
`init`, discovery in `htmx_after_process` and cleanup (≈ 650); swap
bookkeeping and the slide with per-element start transforms and the
effective duration, through the Web Animations API (≈ 1,250, about the
same as the first draft's transition juggling, which needed `transitionend`
and timeout cleanup); table follow and keep-open (≈ 350); select with the
touch snapshot and `detail` 0 clicks (≈ 500); pointer and keyboard brush
with its rectangle, re-projection across swaps and Shift+Home/End
(≈ 1,500); gesture parameters, config merging and `strings` (≈ 500); less
the SSE hook and raw autosize reads (≈ −150). That is about 12.6 KiB.

**Decision** (approved by the maintainer, 2026-11-26). The core
`hx-plot.js` budget is **5,632 bytes gzipped and
13,312 bytes minified** (5.5 KiB and 13 KiB; gzipped is what users
download), which leaves well under 1 KiB for fixes after rev 2, against
htmx 4.0.2's 13.1 KiB gzipped core. If the measured core goes over, the
brush (both pointer and keyboard, with its rectangle) moves to an opt-in
`hx-plot-brush.js` loaded after `hx-plot.js` like the tween, and the core
budget stays. Everything else spec 1 requires stays in the core, including
the slide: it is the fix for the launch-blocking wobble and the only
animation that works in Safari. The one optional piece, the JavaScript `d`
tween for Safari (spec.md §6.8.4), is a separate file, `hx-plot-tween.js`,
with a budget of **2,048 bytes minified and 1,024 gzipped**, included with
its own `<script>` tag after `hx-plot.js` and found through
`globalThis.hyperplot`. Nothing is loaded lazily at run time: a dynamic
`import()` or injected script would need a `script-src` exception, defeat
vendoring, and save little at these sizes.

**Revised** (approved by the maintainer, 2026-11-29). The core budget is
now **20,480 bytes minified and 8,704 gzipped** (20 KiB and 8.5 KiB).
The core measures 18,318 and 7,797, which leaves about 2.1 KB minified
and 900 bytes gzipped for fixes. The companions' budgets are unchanged;
the tween has 10 bytes gzipped to spare, so a change to it may need its
budget revisited too. The overflow rule above still holds: a feature that
would push the core over moves to a companion before the budget moves
again. Trimming the core stays on the Roadmap, but nothing waits on it.

**v0.16.0** (2026-12-15). The brief for point keys and hidden points
said to stop rather than raise the budget; both fit in the core, which
measures 19,834 bytes minified and 8,443 gzipped, leaving 646 and 261.
By stage (minified / gzipped; gzip figures don't add exactly): the select detail's `key` and `hp-key`
+74 / +33; hidden points in mode xy (`shows`, `seen`, `pointEls`, the
`nearestPoint` skip, keyboard search) +855 / +370; in modes x and band
+169 / +59; moving `pointEls` into the test-export section +6 / +1. The
next core feature is likely to need a companion or a decision.

**v0.17.0** (2026-12-15). Puckdelta's three client items fit within the
unchanged budget, as the brief required (it said to stop rather than
raise the budget or move a feature to a companion): the core measures
20,470 bytes minified and 8,674 gzipped, leaving 10 and 30. By item
(minified / gzipped, measured in stages on the final code): exact ties
won by the point drawn on top (`nearestPoint`'s `above`,
`compareDocumentPosition`) +75 / +42; the key order `ko` +80 / +41; no
tab stop while every point is hidden (`tabs`, the capture listeners, the
history-cache step) +481 / +148. `keyOrder` takes the variant smaller
minified (+80 / +41) over the one smaller gzipped (+87 / +39), since the
minified headroom is the tighter. The next core feature of any size
needs a companion or a budget decision.

**v0.18.0** (2026-12-19). Entry keys in modes `x` and `band` (R1) and
the select's modifier flags (R2) fit within the unchanged budget, as
the brief required (it said to stop rather than raise the budget or cut
behaviour), after two trims made first: `slideOf`'s outcome `reason`
strings, which only tests read, are now kept only under
`globalThis.__HYPERPLOT_TEST__` (terser's `--define` drops them from
the minified build), and the standalone no-htmx warning is shorter
(`hx-plot: no htmx, so no hp-* parameters or slides`). The trims saved
155 / 87 (20,470 / 8,674 to 20,315 / 8,587); R1 (`parseTips` keeping
the 4th element, `group`, the key rule in `select`) added +47 / +64,
measured on a copy without R2; R2 (the four flags in the detail)
+88 / +28. The core measures 20,450 bytes minified and
8,679 gzipped, leaving 30 and 25 (see the Roadmap). The figures are
`npm run size`'s.

**v0.19.0** (2026-12-20). The brief again said to stop rather than raise
the core budget; this time the new behaviour went to a fourth script,
`hx-plot-marks.js` (keyed dots in mode `x` and `data-hp-active`), with a
budget of **2,048 bytes minified and 1,024 gzipped**, like the tween's,
and the core took only the hooks that call it. Two trims came first: the
standalone no-htmx warning is gone (spec §6.1 makes it a MAY)
−176 / −79, and `host()` finds the open dialog or popover with one
`closest(':is(dialog[open],:popover-open)')` instead of a `try`/`catch`
around `:popover-open` −64 / −8. `:is()` takes a forgiving selector list
(Selectors Level 4, "Forgiving Selector Parsing"), so a browser that
does not know `:popover-open` drops that branch and still matches
`dialog[open]`; checked in Chrome 159, where `:is(dialog[open],:not-a-real-pseudo)`
matches the dialog and the plain list `dialog[open],:not-a-real-pseudo`
throws. A browser without `:is()` at all (Chrome before 88, Safari
before 14, Firefox before 78) now throws in `host()` where the old
`try` fell back to `<body>`; the script already needs ES2021 (`||=`,
Chrome 85), so the gap is Chrome 85 to 87 and the like, which
we accept. Ctrl/Meta+Enter selecting added +19 / +8; the tooltip's
`pointer-events: none` with the hold decided by its box (`toward`
returning "on the tooltip", `point` using it) +42 / +27; the hooks
(`M`, `hit`'s and `select`'s extra argument, `pick` in `onClick`,
`active` in `render`, `hide` and the history-cache steps) +168 / +56;
then two review fixes, `pointerout` hiding only when the pointer is
outside the tooltip's box too (item 4) and the after-save step passing
`cur` to the companion, +17 / +5. The core measures 20,456 bytes minified and 8,688 gzipped,
leaving 24 and 16; the companion 1,658 and 903 (after a large dot's
reach, its drawn radius plus half its stroke, +83 / +43), leaving 390
and 121.
Measured by `npm run size` (`npx terser@5.36.0`); terser 5.51.4, the
lockfile's, gives the core 20,358 and 8,659.

**Revised** (approved by the maintainer, 2026-12-23). The core budget is
now **22,528 bytes minified and 9,728 gzipped** (22 KiB and 9.5 KiB),
raised once for four features together: dot symbols, and the waves W5
(pie charts, in hover mode `el`), W9 and W10 of ADR 0007's plan (its later
keys and grids), whose client parts were
estimated at about 22,040 and 9,340 with everything in. They belong in
the core: they are how a chart is read, not a gesture a page opts in to.
v0.19.0 had left 24
and 16 bytes. The companions' budgets are unchanged. Dot symbols take
+188 / +67 of it: the tooltip key's `data-hp-symbol` and the slide that
moves a symbol without scaling it, both in the core because every chart
page needs them. Reading hidden groups right in Chrome takes +125 / +38,
and mode `el` +1,164 / +469, more than gate G1's prototype
because v0.16.0 to v0.19.0 gave hovering more to do (hidden points, exact
ties, the tooltip's hold, history copies). W6 takes +53 / +29: a key
step in mode `el` scrolls its row into view. W9's second key takes
+93 / +45, as estimated (+90 / +45): `ky` in `parseTips`, in the row key
the keyboard carry-over compares and in the select detail, and `hp-y`.
W10's grid keys take +225 / +112, more than the estimate of +170 / +80:
stopping at an edge with the cell announced again, hidden cells in four
directions, and the check that `cols` fits the rows. With all of these,
the four the raise was for, the core measures 22,304 and 9,448, leaving
224 and 280. The marks companion reads a symbol's centre and corners
from its `d`, +126 / +87, and now calls the core's visibility check
instead of its own: 1,733 and 971, leaving 315 and 53. The tween
companion leaves symbols out, +13 / +8: 1,856 and 1,023, 1 byte gzipped
under its budget, so its next change needs a trim or a decision.

**Enforcement.** `client/build.mjs` (Node built-ins only) backs two
scripts: `npm run size` minifies and gzips the four files, counts each
size in UTF-8 bytes, and fails over budget (the brush's budget is 4,096
bytes minified and 2,048 gzipped; the tween's and the marks companion's
2,048 and 1,024), and `npm run build` writes
`hx-plot.min.js` and the companions' `.min.js` with source maps (run by
`prepack`; the minified files are not committed).
As the maintainer approved (2026-11-26), terser 5.36.0 is an
exact-version devDependency in `client/package.json`. `build.mjs` runs
`npx --yes terser@5.36.0`, which uses the copy `npm ci` installed (or
downloads one into npx's cache), or the command in the `TERSER`
environment variable. `make size` runs the check, `make check` includes
it, and the CI client job runs `npm ci` and `npm run size` after the
tests. `node --test` keeps needing nothing, so `make client` still works
offline. The Go package
embeds the unminified sources (18,849 bytes gzipped for `hx-plot.js`), the
readable, vendorable files.

### Behaviour

- **Tooltips.** On `pointermove` inside `svg.hp`, read and cache (by text) the JSON
  in `metadata.hp-tips` and convert the pointer to viewBox coordinates with
  `getScreenCTM().inverse()`. Find the nearest x (binary search) or, in mode `xy`,
  the nearest point within 12 px. Show the crosshair (mode x), the band highlight
  (mode band, setting `x`/`width`/`y`/`height` from xs/bw/top/bottom), or, in mode
  xy, a ring around the active point: the tooltip alone cannot tell dots closer
  than its 12 px offset apart. The ring is a `<circle class="hp-focus">` that the
  client appends to `g.hp-hover` on first use (`r="7"` around the 4 px dots,
  `fill="none"`, `stroke="currentColor"`, `stroke-width="2"`,
  `pointer-events="none"`, `aria-hidden="true"`, and `transition: none` through
  the CSSOM so it keeps up with the tooltip). The client styles it by
  presentation attributes only, which any stylesheet rule overrides, and
  `currentColor` makes it `CanvasText` in forced colors; the reference
  stylesheet adds a 1 px halo in the surface colour (`Canvas` in forced
  colors) so that it shows over cells (see "CSS"). The server does not write it, so a morph
  removes it and the next render adds it again. Fill one
  global `div.hp-tip` appended to `document.body` (or to the open `<dialog>` or
  popover holding the chart, which is in the top layer), `position: fixed`, flipping to
  stay inside the viewport, `width: max-content` (so a dialog does not squeeze
  it). The viewport's top is the root's computed `scroll-padding-top`
  (`placeTooltip`'s `inset`, read once per `render`: a percentage of
  `clientHeight`; `auto`, anything `parseFloat` cannot read, a negative
  value or no `getComputedStyle` give 0; at most `clientHeight`): the box's
  top stays at least `inset + 8` px, and it flips below the anchor when
  above would cross that line, for pointer and keyboard tooltips alike, so
  a tooltip is never placed under a sticky header that the page declares
  there. A tooltip in an open dialog or popover (its host, not the body)
  is in the top layer, over any header, so the inset is 0 there. The bottom, left and right edges keep their 8 px. In a dialog or
  popover with a transform, filter or `contain`, that element positions
  the fixed tooltip, so after placing it the client
  measures where it went and moves it back by the difference. Build rows
  with `textContent` only. When the pointer leaves the chart and the
  tooltip (`pointerout` to outside both), hide everything. The band
  highlight gets `transition: none` through the CSSOM too (it is a `rect`,
  which the stylesheet's value transitions would otherwise slide 350 ms
  behind the tooltip). The tooltip has `pointer-events: none`, inline as
  in the stylesheet (v0.19.0; before, `auto` inline), so it is never an
  event target and a click where it lies reaches the chart under it (a
  dot the tooltip covers stays clickable). It can still be hovered (WCAG
  1.4.13), by geometry: `toward(e)` compares the pointer with the
  tooltip's bounding box. A mouse or pen pointer that rested on its point
  for 400 ms (or is already held, `cur.on`) and is inside the box holds
  the active point (`toward` returns 2; `point` sets `cur.on` and
  returns); one that rested and moves inside the convex hull of that
  position and the box is heading for it, so the tooltip stays put (300 ms
  grace after the last such move). Once held, leaving the box lets the
  pointer take the point under it again, and a `pointerout` that leaves
  the chart (or the window) from under the tooltip hides everything
  unless the pointer is still in the box. A pointer scanning the chart
  never rests, so it is never held; touch never holds.
  Modes `x` and `band` respond only between `top` and `bottom` (and, for `band`,
  inside the outer bands). Touch uses pointer events: a tap shows the tooltip,
  which stays until a tap outside the chart (the hit radius doubles to 24 px).
  Escape hides any open tooltip (WCAG 1.4.13: dismissible; hoverable as
  above; persistent, as it stays until the pointer leaves). With
  `prefers-reduced-motion: reduce`, the tooltip moves only when the active point
  changes instead of following the pointer.
  Points the page's CSS hides are passed over (spec.md §6.5; v0.16.0,
  for filters such as Puckdelta's, whose rink hides events by team, kind,
  period and player). `shows(el)` asks `el.checkVisibility({visibilityProperty:
  true})` and the computed `display` of every `g` at and above `el` (Chrome
  keeps a box for a `g` with `display: none`, and `checkVisibility` is true
  for it and all it holds); it is true without the method, so older
  browsers behave as before; `hx-plot-marks.js` calls it through `I.shows`,
  and `seen(svg, t, i)` returns row i as the reader sees it, or null when
  hidden. In mode xy, `pointEls(svg, t)` maps each point to its element
  by walking its slot's `g.hp-series.hp-s{slot} > *` (slot 0: the
  `path.hp-cell` elements) in order to the next element at the point's
  position, a circle's centre within 0.03 units or inside a cell's
  rectangle (a dot drawn as a symbol opens its `d` with an empty one at
  its centre, so it needed no code); it walks by position rather than counting dots because a
  dot outside the x domain is drawn but not listed in `pts`. The map is
  cached on the parsed payload and rebuilt when a cached element is
  disconnected (a swap that replaced the circles but not the payload).
  `nearestPoint(pts, x, y, r, skip, above)` asks `skip` only about a
  point that would be the closest so far or tie it, and on an exact tie
  then asks `above(i, best)` (`best` is -1 when nothing came before and
  i lies exactly at distance r). hit's `above` is
  `!(e && t.els[best]?.compareDocumentPosition(e) & 2)` with
  `e = t.els?.[i]`: the later point wins, unless its element precedes the
  best one's (a dot in `g.hp-marks.hp-above` over a series listed after
  it), so the point drawn on top takes the pointer and the click; without
  both elements, or without `above`, the later point wins (v0.17.0,
  Puckdelta's coincident events; before, the earlier point won, which is
  the one drawn underneath). `skip` runs first, so `seen` has filled
  `t.els`. So a pointer move over 300 dots costs a few
  `checkVisibility` calls (about 0.5 µs each in Chrome; one render took
  350 to 590 µs with and without them, the same within noise, measured by
  `client/browser/hidden-points.browser.mjs`). In modes x and band the
  entries of hidden series groups leave the tooltip and the announcement,
  a column whose entries are all hidden activates nothing (the pointer
  does not snap to the nearest shown column), and `tipFor` also keys on
  the shown entries, so a toggle under a resting pointer refreshes the
  tooltip. A dot with its own classes in a chart in mode x or band hides
  its circle but stays in its row: those modes read series groups only.
  A chart whose points CSS all hides is not a tab stop (v0.17.0,
  Puckdelta's rink, whose filters can hide every event). `tabs()` walks
  every `svg.hp` not in hx-ignore (`chartOf`) and parses its payload
  (`tipsOf`; the parse cache is a WeakMap that cannot be iterated, so
  it does not stop at charts the pointer reached). A rendered chart
  (`shows(svg)`) whose `ord` is non-empty and all `seen(...) === null`
  has its tabindex changed from exactly `"0"` to `"-1"` and is recorded
  in the WeakSet `untabbed`; otherwise a recorded chart whose tabindex
  still reads `"-1"` gets `"0"` back. Nothing else is written, and the
  focus stays where it is. In modes x and band a row with no entries
  counts as shown, as in keyboard steps. With nothing hidden the check
  stops at the first shown point (one `checkVisibility` call per chart).
  It runs from `ready`, at the end of `unsave()` (so after every swap,
  which `refresh` ends with, and after a history-cache save), and in one
  `requestAnimationFrame`, shared by all pending events, after `change`
  and `click` events listened for at the document in the capture phase:
  no handler can stop them there, and a frame later the page's own
  handlers (Puckdelta's `_hyperscript` `on change`) have toggled their
  classes. A filter toggled by script alone is not seen until the next
  of these. `htmx_history_cache_before_save` writes `"0"` back on the
  recorded charts first, so the saved copy holds the server's markup; a
  chart restored by Back is new to the client, which could otherwise
  never give its tab stop back. A chart that is not rendered at all (a
  closed dialog, a hidden panel) keeps its tab stop, since
  `checkVisibility` counts every ancestor and would otherwise take it at
  load on a page with no filter.
- **Mode `el` (W5).** `hit` asks `document.elementsFromPoint` and takes
  the first element that is, or lies inside, a `g.hp-marks [data-hp-i]`
  of this chart whose row has a position and is not hidden, so labels and
  visible marks over a target are looked past; with none it falls back to
  `nearestPoint` over the anchors, at mode `xy`'s 12 and 24 px. Not the
  event's target: implicit capture keeps a touch pointer on the element it
  pressed, and `render` hits again after a swap with no event at all.
  `pointEls` returns the targets by index in this mode, and `elOf` caches
  them per payload for hiding, outlining and selecting. `outline` writes
  the target's own `d` (or its `getBBox`, grown by 2 units, or a 7 unit
  ring at the anchor) to `path.hp-halo` (4 px, `#fff` until a stylesheet
  says otherwise) and `path.hp-focus` over it (2 px), both client-owned:
  a morph removes them, the next render adds them, and the history cache
  saves neither. A mouse or pen tooltip follows the pointer on both axes;
  touch, keys and reduced motion put it at the anchor. After a swap of an
  `hp-anim` chart under a resting pointer `render` runs once more at
  `duration + 17` ms, when what is drawn has stopped moving, except in a
  view transition, whose end refreshes the chart anyway. A step past
  either end is not consumed, so the page scrolls. `hp-neutral` is the
  one `hp-*` class `fill` copies to a tooltip key. A pinned slide never
  concerns this mode: its charts have no numeric x.
- **Tooltip DOM** (the stylesheet styles these classes):
  ```html
  <div class="hp-tip" aria-hidden="true">
    <div class="hp-tip-t">Mar 3, 14:05</div>                  <!-- row "t", omitted if empty -->
    <div class="hp-tip-row"><span class="hp-key hp-s1"></span><b class="hp-tip-v">12.3 ms</b><span class="hp-tip-n">p50</span></div>
  </div>
  <div class="hp-live" role="status">Mar 3, 14:05: p50 12.3 ms</div>
  ```
  The key's classes are `hp-key hp-s{slot}`, the slot from the row's JSON,
  followed by the author classes of the chart's
  `g.hp-series.hp-s{slot}` (spec.md §6.5): `fill(el, row, svg)` finds the
  group with `querySelector`, reads its `class` attribute with
  `getAttribute` (on SVG, `className` is an `SVGAnimatedString`), and
  appends every token that is not `hp` or `hp-*` in any case. The client
  filters them itself, because other servers may not validate. So
  `<span class="hp-key hp-s1 team-tor">` takes the page's colour for the
  series.
  The script sets only `position: fixed`, `pointer-events: none`,
  `width: max-content`, `left`/`top`, and `display` on the tooltip, and the usual visually hidden styles (1 px,
  `clip-path: inset(50%)`, `overflow: hidden`) on `.hp-live`, all through the
  CSSOM, which CSP allows. The empty `.hp-key` needs its look (a short 2 px line
  in `currentColor`) from the stylesheet. The visual tooltip is always
  `aria-hidden="true"`.
- **Announcements.** Keyboard steps are announced through `div.hp-live`, a
  separate `role="status"` region that is created empty when the script starts
  (and re-created after a swap if one removed it). Screen readers only announce
  changes to a live region that was already in the accessibility tree, so it is
  never `display: none` or `aria-hidden`, and the tooltip (which is hidden and
  shown) is not the live region. Only a keyboard step writes to it, as
  "heading: name value, name value"; pointer hover and refreshes never do.
  Hiding a keyboard tooltip clears it, so the same row is announced again on
  the next step. A chart in an open `<dialog>` or popover gets the region
  inside that element when it takes focus (`focusin`), before its first step:
  a modal dialog makes the rest of the page inert, which would remove a region
  in `<body>` from the accessibility tree. With no keyboard point (just
  focused, or after Escape), the region is placed for the focused chart, at
  start-up (`showModal()` focuses a chart before the extension starts) and
  after every swap; before, a background swap moved it back to `<body>`, and
  the first step then inserted and wrote it in one task.
- **Keyboard.** When an `svg.hp` has focus, ArrowLeft and ArrowRight step through
  points, Home and End jump to the ends, and Escape hides. Anchor the tooltip to the
  point. Modes x and band step in index order (left to right). Mode xy lists its
  points series by series in data order, so the client steps through them in
  spatial order instead (`keyOrder(pts, ko)`): by viewBox x, then bottom to top at the same
  x, then by index, leaving out points without a finite position. With the
  payload's `ko` (v0.17.0, `Chart.KeyOrder`) `"y"` it sorts by viewBox y
  descending (bottom to top), with `"y-desc"` ascending (top to bottom),
  then by viewBox x, then by index; `parseTips` passes `o.ko` in mode xy
  only, and any other value is the default.
  In mode el a payload with `cols` (W10, a heatmap) steps in a grid:
  `parseTips` keeps `cols` when it is a whole number above 0 that divides
  the number of rows and every row has a position, and drops it otherwise,
  so a bad one steps the rows one after another. In `onKeyDown` a key has a
  step (1, or `cols` for ArrowUp and ArrowDown) and bounds (the grid row
  for the others); Ctrl+Home and Ctrl+End, taken in a grid only, have the
  whole chart's. A step that finds no shown cell in its bounds stays, is
  `preventDefault`-ed, and announces the cell again: the status region is
  emptied and written a frame later, since the same text twice is read
  once.
  Steps pass over hidden points (above): a step searches in its direction
  from where it would land, then back from there; with none shown the keys
  are not `preventDefault`-ed and nothing is announced. A keyboard point
  that CSS hides after it became active shows nothing (`render` calls
  `hide(keep)`, which keeps `cur`), and the next step starts from its index.
  On scroll (capture, so any scroller) and resize the keyboard tooltip is
  placed again (`reflow` calls `render`). While its anchor's screen position
  (`getScreenCTM`, so viewport coordinates, also in a transformed dialog) is
  outside `documentElement`'s client box, it gets `display: none` instead of
  being clamped to the edge, where it sat over unrelated content; in modes x
  and band, whose anchor is the plot's top, only once the screen y of the
  plot's bottom is above the viewport too. The top of the box is the
  `scroll-padding-top` inset (above), so a point or plot under a sticky
  header hides as one above the viewport does (a request from the
  vibehyper.media site, whose sticky header is 57 to 99 px tall: there a
  keyboard tooltip sat under the header for about 240 px of scroll).
  `render` returns there without
  `hide()`, so the point, the crosshair, band highlight or ring, `cur` and
  the status region stay, and the next scroll that brings the point back
  shows the tooltip (refilled if a step changed its row meanwhile). Pointer
  tooltips close on scroll as before.
  In mode `el`, whose rows may run down a chart taller than the screen, a
  key step first scrolls its row's target into view (`scrollIntoView`,
  `block: "nearest"`, which keeps clear of `scroll-padding-top` and does
  nothing for a row in view). Only a key press scrolls, never a swap, and
  no other mode does.
- **Survives morph.** In the extension hook `htmx_after_swap` (which SSE
  messages also run; an app that restricts `htmx.config.extensions` must
  include `plot`), re-apply the active
  hover or focus state to the updated chart, so polling does not make the tooltip flicker or vanish. A
  keyboard point is kept by its row key (`k`, else its heading `t`), nearest its old index, so a
  sliding window keeps the reader on the same x; when that row is gone the old
  index is kept, clamped. Refreshing updates the visual tooltip but never
  announces, so a focused live chart does not re-read its row on every poll or
  SSE message. A chart replaced by a non-morph swap is found again by its `id`.
  If it is gone, the tooltip hides. `focusout` decides a frame later whether to
  hide a keyboard tooltip: htmx 4.0.2's innerHTML and outerHTML swaps blur
  the focused chart while removing it (it still reports `isConnected`), then
  focus the replacement. After every swap the client also removes any
  `div.hp-tip` or `div.hp-live` it does not track and hides marks outside the
  active chart (a page copy restored by htmx's `hx-history-cache` brings them
  back), and it leaves what it owns out of that extension's copies in the
  first place (`htmx_history_cache_before_save` and `…_after_save`):
  its elements, and the `style` attribute of every element of a chart (a
  slide's `transition: none`, a tween's, the band highlight's, an emptied
  `style=""`), put back through the CSSOM, which a strict `style-src` allows,
  and the `tabindex` of a chart `tabs()` took out of the tab order (see
  Tooltips), written back as `"0"` and taken again after the save.
- **Responsive.** Elements with `hx-plot:autosize` are observed with a
  `ResizeObserver`. When the width changes by ≥ 8 px (debounced 150 ms), dispatch
  the `htmx:plot:resize` event on the element (it does not bubble; `detail` holds
  `width`/`height`), so authors can write
  `hx-trigger="load, htmx:plot:resize"`. In `htmx_config_request`, when the
  request target is, or is inside, an `hx-plot:autosize` element, add `hp-w`
  (the rounded content width: `clientWidth` less padding; omitted if 0, and never
  overriding a value already in the request, in its body or in the query string of
  `ctx.request.action`) to `ctx.request.body`. The URL check matters: for GET and
  DELETE, htmx 4.0.2 deletes every URL parameter whose name is in the body before
  appending the body, so a body `hp-w` would silently replace an `hp-w` the author
  wrote into `hx-get` or `hx-sse:connect`. `hp-h` (the
  content height) is added, and height changes fire `htmx:plot:resize`, only for
  `hx-plot:autosize="both"`: a wrapper without a CSS height is as tall as the
  chart inside it plus the inline baseline gap (a 640×320 chart in an 800 px
  `div` measures 324 px), so echoing that height back grows the chart on every
  poll and defeats the ptag `304`. Documentation samples therefore keep the
  height on the server (`width, _ := hx.Size(r, 640, 0)`). That body is a
  `FormData` at this point, and for GET and DELETE htmx 4.0.2 copies it into the
  query string afterwards (verified in `htmx.js`), so `hx-get` and
  `hx-sse:connect` carry the size too. Sets `globalThis.hyperplot = {version}`,
  which also guards against loading the script twice.
- Export the pure helpers (`nearestIndex`, `nearestPoint`, `placeTooltip`,
  `keyOrder`, `parseTips`, `keepIndex`, `announcement`) for tests via
  `globalThis.__hyperplotTest` only when `globalThis.__HYPERPLOT_TEST__` is set.
  Test them with `node --test` (`client/hx-plot.test.mjs`, with no
  dependencies). `client/dom.test.mjs` runs the whole script in a `node:vm`
  context against `client/fakedom.mjs`, a minimal fake browser (elements,
  selectors, events, `getScreenCTM`, `ResizeObserver`, timers, an htmx stub), to
  cover the extension hooks, autosize, pointer and keyboard handling, the status
  region and refresh. A change to the wiring needs a test there.
- The Go package `client` uses `//go:embed` for `hx-plot.js`,
  `hx-plot-brush.js`, `hx-plot-tween.js` and `hx-plot-marks.js` into
  unexported strings and exposes `JS()`, `BrushJS()`, `TweenJS()` and
  `MarksJS() []byte` (a new copy on each call) and `Handler()`,
  `BrushHandler()`, `TweenHandler()` and `MarksHandler() http.Handler`,
  which serve them with the correct Content-Type, a strong ETag each (304 on
  a match), and `Cache-Control`. That lets Go users serve them without npm.
  The scripts are not exported `[]byte` variables because the ETags are
  computed once at init: a caller writing into a shared slice would change
  the served bytes under the same validator, and browsers revalidating would
  keep a stale copy.
- `client/package.json` is prepared for publishing to npm as `htmx-ext-plot`
  (with `"files"`, `"exports"`, MIT license, and keywords). Do not publish.
  Its `version` is the single source of truth: the banners
  (`/*! hx-plot X.Y.Z | MIT */` and the companions' `hx-plot-brush`,
  `hx-plot-tween`, `hx-plot-marks`) and `globalThis.hyperplot.version` must match it, and
  `dom.test.mjs` fails when they do not, so a release bumps them together.

### Rev 2 implementation (spec 1)

Normative behaviour is in [spec.md §6](../spec/spec.md#6-the-extension); this is how
the reference client does it. It was revised after a three-critic design
review (htmx conventions, a non-Go implementer, interaction and
accessibility); `.qa/rev2/design.md` lists each finding and its resolution.

**Built** (2026-11-26) as described below, with these differences, found
while building:

- **Companions.** The brush (pointer and keyboard, its rectangle,
  re-projection across swaps, the range announcement, `timeValue` and
  `brushValues`) is `hx-plot-brush.js`, by the size budget's overflow rule;
  `hx-plot-tween.js` is built now rather than after rev 2. The core calls
  them through optional hook objects on the global (a third,
  `hyperplot.marks`, since v0.19.0; see "Marks companion" below),
  `hyperplot.brush` (`key`, `enter`, `cancel`, `click`, `swap`) and
  `hyperplot.tween` (`capture`, `play`), passing its internal API, which it
  publishes as `hyperplot._` once it has started (`attrs`, `own`, `emit`,
  `say`, `render`, `settings`, `tips`, `chart`, `attr`, `cur`, `frame`,
  `vb`; not a public interface). A companion loaded without a started core
  (refused by the allow-list, or loaded first) does nothing. Without the
  brush companion, `hx-plot:brush` has no effect and Enter selects.
- **Marks companion** (v0.19.0). `hx-plot-marks.js` sets
  `hyperplot.marks = {hit, pick, active}`, which the core calls through
  `M(fn, …)` (like `B` for the brush; every call is a no-op without it):
  - `hit(I, svg, t, m, x, y, touch)`, at the end of the core's `hit` for
    modes `x` and `band`, may return a row index that replaces the core's
    (`??`: `undefined` keeps it). In mode `x` it scans
    `g.hp-series > .hp-dot`, converts the pointer distance to CSS px
    through the screen matrix (`a² + b²`), and keeps the nearest keyed dot
    within its reach, the later on a tie (`<=`). A dot's reach is 6 px (24
    for touch) or, when more, its `r` (for a symbol's path, the distance
    from its centre to the farthest corner of its `d`: a bounding box would
    miss a triangle's apex) plus half its `stroke-width`, scaled
    the same way, so a click anywhere on a large dot (`Dot.Radius` over 6)
    takes it, as in v0.18.0, where the click's target named it (attributes,
    not computed style: the server writes both, and reading them costs no
    style lookup per dot per move; a non-number gives no reach of its own).
    A dot is keyed
    when its `cx` (the first number of a symbol's `d`) is within 0.03 of `xs[j]`, the entry of row `j` whose
    slot's group is the dot's parent has a key, and it `shows` (checked
    only for dots in reach). It remembers `{el, j, series, key}` as the
    active dot; outside mode `x` it forgets it.
  - `pick(I, svg, t, i)`, in `onClick` for clicks with `detail` 1 or more,
    returns `[series, key]` for the active dot of that row, or `[, '']`
    in mode `x` with no dot (so the select sends no key), and `undefined`
    elsewhere. `select` takes the key as its 6th argument (`k`), used
    before the row rule.
  - `active(I, c)`, from `render` (after the ring), from `hide` and around
    the history-cache save, sets `data-hp-active` on the active keyed mark
    (spec.md §6.5) and removes it from the previous one and from any other
    element that carries it (a restored copy): `t.els[i]` in mode `xy` when
    the row has `p` and the element shows; in mode `x` the pointer's active
    dot, whatever the row's count of keyed entries, or for a keyboard point
    the dot of the row's one keyed seen entry, and nothing when it has two;
    nothing in mode `band`. Called with no state
    it removes the mark.
  Enter and `detail` 0 clicks keep the v0.18.0 row rule. Without the
  companion the core behaves exactly as v0.18.0, apart from Ctrl/Meta+Enter
  and the tooltip's pointer events.
- **Brush press.** A press starts a brush anywhere on the chart within the
  plot's vertical span, with x clamped to the plot, not only inside the
  plot: the `scatter-xy` fixture presses at x 0 and expects the left edge.
  spec.md §6.6 says so now. `setPointerCapture` is wrapped, because a
  synthetic press (a test, another script) has no pointer to capture.
- **Tween.** Runs only where CSS cannot set `d`, tested once by drawing (a
  path with a point `d` attribute and a CSS `d` with width; its bounding
  box tells which won), because Safari parses `d`; elsewhere the stylesheet's
  `d` transition does the job and the companion stays out of the way.
  `hyperplot.tween.force = true` (a test hook) tweens everywhere. The clock
  is an empty Web Animation (`svg.animate(null, {duration, easing})`), whose
  `getComputedTiming().progress` applies the easing, so `easing` takes any
  CSS timing function; each frame writes the interpolated `d` attribute.
  The inline `transition: none` is given back two frames after the last
  frame (giving it back with the final `d` would start a CSS transition),
  never on a path a newer tween holds. `capture` (from `htmx_before_swap`)
  only reads: the page or another extension can still cancel the swap, and
  a running tween must then finish on its frame. `play` (from
  `htmx_before_settle`) ends the running tween and starts each path it held
  from where it last drew it; without a capture (a slide, a snap, a static
  frame) it only ends it. It leaves `path.hp-dot` out, so where CSS cannot
  set `d` a symbol snaps to its new place (a circle's `cx` and `cy` still
  transition there): a tween writes the `d` attribute, and the core
  (`pointEls`) and the marks companion find a symbol by its `d`. Tweened, no
  symbol was found on the swap's first frame, nor again for as long as that
  payload stood, so a symbol the page's CSS hid was hovered, read and
  selected.
- **Older htmx 4.** Without `api.triggerHtmxEvent` (htmx 4.0.0-alpha7, as
  vendored by the htmx-4-community-extensions test harness) events fall
  back to plain `CustomEvent`s, and without `api.htmxProp` autosize
  elements get no htmx state.
- **Styles.** The tooltip's and the status region's inline styles are set
  with `style.cssText` (CSSOM, allowed by `style-src 'self'`; the browser
  tests run under that policy).

- **Names.** `client/hx-plot.js`, banner `/*! hx-plot X.Y.Z | MIT */`,
  `htmx.registerExtension('plot', …)`, `globalThis.hyperplot = {version}`
  (still the double-load guard, and the documented exception to htmx's
  no-globals pattern). Events `htmx:plot:resize`, `htmx:plot:select`,
  `htmx:plot:brush`. `client/package.json`: name `htmx-ext-plot`, version
  0.21.0 (0.2.0 was the first release), `main`/`unpkg`/`jsdelivr` `hx-plot.js`,
  `files` `hx-plot.js`, `hx-plot.min.js`, `hx-plot.min.js.map`,
  `hx-plot.css`, `README.md`, `peerDependencies`
  `{"htmx.org": ">=4.0.2 <5"}` (4.0.2 is the only release the tests run
  against, and htmx 5 may change the extension API) marked optional in
  `peerDependenciesMeta`, keywords including `htmx`,
  `htmx-extension`, `htmx-4`. `dom.test.mjs` keeps checking that the
  banner, the global and `package.json` agree.
- **Start-up.** The script decides once: htmx mode when
  `globalThis.htmx?.registerExtension` exists, standalone otherwise. It
  decides when it runs or, with no htmx yet in a document that is still
  loading, at `DOMContentLoaded`, by which time a module or deferred htmx
  has run (before, a classic extension script after a module htmx ran
  standalone and its gesture requests went out without `hp-*`
  parameters, silently). Until v0.18.0 it warned on the console when it
  went standalone on a page with `hx-get`, `hx-post` or `hx-trigger`;
  v0.19.0 dropped the warning for size (spec.md §6.1 makes it a MAY). A
  companion that loads while the
  core is undecided queues itself on `hyperplot.later` and runs again when
  the core starts. In
  htmx mode it registers and attaches its document listeners (pointer,
  click, keyboard, focus, scroll, resize), observers and status region from
  the extension's `init(api)`, which htmx calls only when it accepts the
  registration; `registerExtension` returns `false` when
  `htmx.config.extensions` excludes `plot` and `undefined` on success, so
  the return value cannot be tested for `true`. Refused, the script does
  nothing. Standalone, it attaches the same listeners at once. A
  `dom.test.mjs` case runs with `extensions: "sse,ptag"` and expects no
  listener, no status region and no events.
- **Attributes.** Two container attributes, found with
  `el.closest(SEL(name))`, where `SEL` joins, for each of `hx-plot` and
  `htmx.config.prefix + 'plot'` (default `data-hx-plot`) and each separator
  of `:` and `htmx.config.metaCharacter`, the pieces
  `[${CSS.escape(base + sep + name)}]` (the hx-sse pattern); the value is
  that element's `getAttribute`, tested with `!= null` because
  `hx-plot:brush=""` is a value. `api.attributeValue` is not used for them:
  its `implicitInheritance: false` default would make an ancestor's
  `hx-plot:brush` invisible. `hx-plot:slide` is gone (the setting is
  `slide` in `hx-config`/`htmx.config.plot`). `data-hp-autosize` and the
  `AUTO` selector go away. Charts and autosize elements inside
  `[hx-ignore]`/`[data-hx-ignore]` are skipped in htmx mode.
- **Discovery and cleanup.** `htmx_after_process(root)` scans `root` and its
  descendants for autosize elements (the extension never gets
  `htmx_after_init` for them); `init` also scans `document.body` once the
  DOM is ready, for a script that loads after htmx's first pass. Setup is
  idempotent (the existing `sizes` WeakMap). With htmx, each autosize element
  gets `api.htmxProp(el).plot = true` so that `htmx_before_cleanup` fires
  for it, and the hook unobserves it. Without htmx, a `MutationObserver` on
  the document scans added elements, so autosize elements that page script
  adds later are observed too.
- **Config.** Per swap, `{slide: true, follow: true, keepOpen: true,
  duration: 350, easing: 'ease-out', strings: {noData: 'no data', range:
  '{0} to {1}'}, ...htmx.config.plot, ...ctx.request.plot}` (`strings`
  merged one level deep), computed in `htmx_before_swap`, which has `ctx`,
  and kept with the recorded charts for `htmx_before_settle`, which does
  not. Pointer and keyboard code outside a swap uses the page-level part.
  A `duration` that is not a finite number ≥ 0, or an `easing` that
  `CSS.supports('transition-timing-function', …)` rejects (a JavaScript
  library's `"easeOutCubic"`), falls back to the default: `Element.animate`
  throws on it inside `htmx_before_settle`, which aborted htmx's swap after
  the DOM had changed (no `htmx:after:swap`, new content never processed).
- **Swap hooks.** No class on the swap target and no forced style read: the
  `hp-swapping` guard of the first draft is dropped. Its removal order
  forced a style recalculation while the guard was on, which stopped the
  CSS transitions of every other chart in the target (verified in Chrome
  by the review), and it is unnecessary: an inline `transition: none` set
  after a recalculation started a transition cancels it (verified in
  Chrome, `.qa/rev2/design.md`).
  - `htmx_before_swap(elt, {ctx, tasks})`: return at once when
    `ctx.swap === 'none'` or every task's `swapSpec.style` is `none`. Record,
    for the whole page rather than the task targets, every `svg.hp` (id →
    the root attributes of spec.md §6.8.3) and, per `hp-table` (by id), its
    scrollable ancestors innermost first with whether each overflows and is
    at its end; plus the settings above and `mainSwap?.transition` and
    `ctx.transition`. The record rides on every task under a `Symbol` key
    (and is the latest record, for a task an extension built from scratch):
    htmx runs `htmx_before_swap` hooks in registration order, and htmx's
    `hx-targets`, registered after plot, replaces the main task (whose
    target is the button) with `{...task, target}` copies, which a
    `WeakMap` keyed by task missed (no slide, no follow).
    `htmx_before_settle` decides per task whether it runs as a view
    transition (`task.swapSpec?.transition ?? mainSwap?.transition ??
    ctx.transition`) and whether it has `scroll:` or `show:`; the follow box
    is the innermost overflowing (else the innermost) recorded box inside
    the task's target, a replaced box counting as inside.
  - `htmx_before_morph_attr(elt, {attrName, newValue})`: return `false` for
    `attrName === 'open'` on a `details` that contains `table.hp-table`
    (when `keepOpen`).
  - `htmx_before_settle(target)`: runs after the morph, before paint. For
    each recorded chart in `target`, compute the outcome with the pure
    `slideOf(old, new, {slide, scale, interval})` (`scale` from the old
    chart's `getScreenCTM().a`, read in `htmx_before_swap` so nothing forces
    a style computation after the morph; `interval` from a per-id map of
    the last swap's `performance.now()`). For **slide** and **snap**: set
    `style.transition = 'none'` on the chart's `path, circle, rect, line,
    text`, and cancel the slide animations still running on it (kept in a
    per-chart list). For **slide**, call
    `el.animate([{transform: start}, {transform: 'none'}], {duration:
    effective, easing})` on each anchored element, with `start` per
    spec.md §6.8.3 (affine for `path`/`rect`/`polyline`/`polygon`,
    translate-only by `(a − 1)·x + b` for the rest, `x` from `x`, `cx` or
    `x1`; numbers rounded to 6 decimals), and clear the inline transitions
    (and an emptied `style` attribute) when the last animation finishes;
    for **snap**, two animation frames later, once the browser has
    computed the new frame's style. When `|a − 1| < 0.001`, animate each
    `g.hp-series` once (affine) instead of its children, unless it carries
    a `clip-path` or `mask` attribute (a CSS transform moves the element's
    own clip region with it). Anchored tick and dot labels are found at any
    depth (`g.hp-axis-x text.hp-tick`): spec.md allows a plain `g` per tick.
    Then, when the active chart (by id) is in the target, redraw its marks
    there (`render()` and the brush's `swap`; before `render()` the client
    forgets which row the tooltip was last filled for, `tipFor`, so a morph
    that changes only a series group's author classes, and so leaves the
    payload as it was, still refills an open tooltip's keys), focus the replacement of a
    keyboard reader's chart that a non-morph swap replaced, and give a
    keyboard reader's crosshair, ring and brush range the slide's translate
    animation. A pointer's crosshair and a brush being dragged stay under
    the pointer. Redrawing here, not in `htmx_after_swap`, matters: htmx
    fires `htmx:after:swap` only after the settle delay (`settle:300ms`, or
    the default 1 ms for innerHTML/outerHTML, whose id-matched elements
    always include the svg) and after a view transition's `finished`, so
    the marks were missing for that long and from the transition's new
    snapshot. During a view transition Chrome hit-tests the snapshot and
    sends `pointerout`/`pointerleave` from the chart; the client ignores
    pointer exits between `htmx_before_viewTransition` and
    `htmx_after_viewTransition` (and `htmx_after_swap`).
  - `htmx_after_swap`: `refresh()` (hover, keyboard, brush, status region,
    scan); then scroll the noted at-end containers to `scrollHeight`. The
    `htmx_sse_after_message` hook goes: SSE frames already fire
    `htmx_after_swap`, and v0 refreshed twice per frame.
- **Keyboard key.** `keepIndex` keeps the reader by `k` when rows have one,
  else by `t` (v0).
- **Select.** A `click` listener on `document` (delegated, like pointer
  handling) hit-tests with the same code as hover. A click with
  `detail === 0` selects the active keyboard point or nothing. A click right
  after a pointer brush is swallowed. Touch: the `pointerdown` listener
  records `{svg, index}` of the active point synchronously, before the
  rAF-coalesced hover runs, and the click selects only when the tapped
  point equals that record. Enter in `onKey` dispatches for the active
  keyboard point. The detail is `{chart, x, series, index, ctrlKey,
  metaKey, shiftKey, altKey}`, plus `key`. In mode `xy` `key` is the
  row's `p` (a point key, `Dot.Keys`), when the row has one that is not
  `""`. In modes `x` and `band` (v0.18.0) `select` filters the row the
  reader sees (`seen`: entries of hidden series groups left out) to the
  entries with a key (`parseTips` keeps a non-empty 4th element as text
  and drops the rest) and, when `series` is not empty, of that series
  (matched by the group's `data-hp-series`); exactly one such entry gives
  its key, none or several give no `key` (spec.md §6.6). So a click on a
  bar or dot sends its own key, and a click off the series, a `detail` 0
  click or Enter sends the row's one keyed entry's. Without a key the
  detail has none, so the details of charts without keys are unchanged
  apart from the flags. The four flags are the `click`'s or `keydown`'s
  own (v0.18.0); `onKey` returns before Enter when Alt is held, and
  (v0.19.0) selects on Enter with Ctrl or Meta held, so Enter carries
  `ctrlKey`, `metaKey` and `shiftKey` but never `altKey`; other keys with
  Ctrl or Meta (Escape aside) stay the browser's. They are not parameters.
  With `hx-plot-marks.js`, a pointer click in mode `x` takes its series
  and key from the active keyed dot, and with no dot sends no key (see
  "Marks companion"). A
  hidden point (see
  "Tooltips") is never selected, by click, Enter or a `detail` 0 click
  (spec.md §6.6). Events go through `api.triggerHtmxEvent(svg, name,
  detail)` in htmx mode and `svg.dispatchEvent(new CustomEvent(name,
  {bubbles: true, detail}))` standalone (`htmx:plot:resize` with bubbles
  false).
- **Brush.** `pointerdown` (mouse or pen, primary button, inside
  `data-hp-plot`, chart inside an `hx-plot:brush` element, x kind time or
  linear) stores the press as a data value, sets pointer capture and calls
  `preventDefault`, as it does for a `selectstart` during the drag;
  `rect.hp-brush` is created in `g.hp-hover` like `hp-focus`; `pointerup`
  after ≥ 4 CSS px dispatches. After a swap, the client re-projects the
  stored value through the new geometry and redraws the rectangle (a slide
  does not translate a rectangle being dragged: its dragged edge stays under
  the pointer). The chart gets no inline `user-select`: htmx's settle
  copies a `style` attribute to the chart that replaces it, against a strict
  `style-src`, also during a drag, and Chrome can leave an empty one behind
  when the style is taken away again. The drag
  ends on `lostpointercapture`, `pointercancel`, or a frame whose x kind
  cannot be brushed. Keyboard: Shift+Arrow and Shift+Home/End set
  `cur.anchor` (by key) and extend, the rectangle spans the two rows' x;
  Enter commits; Escape cancels. The status region announces the range.
- **Parameters.** `htmx_config_request` adds the size when `ctx.target`
  is, or is inside, an autosize element (the source element no longer
  counts), and the gesture parameters when `ctx.sourceEvent.type` equals
  `htmx:plot:select` or `htmx:plot:brush` with `metaCharacter` applied
  (`api` exposes no helper, so the client applies `replace(/:/g, mc)`
  itself), sharing the "never override body or URL" check: a select's
  `hp-chart`, `hp-x`, `hp-y` (the detail's `y`, the row's `ky`), `hp-series` and `hp-key` (the detail's `key`), each
  only when not empty; never the modifier flags.
- **Test exports** add `slideOf`, `brushValues` (the inversion and rounding
  of spec.md §6.6), `timeValue` (ms → canonical time value), `startTransform`
  (per element kind), `gestureParams` and `pointEls` (v0.16.0; a node test
  checks its map against every mode-xy chart the repository renders) to
  `nearestIndex`, `nearestPoint`,
  `placeTooltip`, `keyOrder`, `parseTips`, `keepIndex` and `announcement`. A
  new `client/conformance.test.mjs` reads `../spec/conformance/` and
  checks every `client` expectation, through the pure helpers and through
  `fakedom.mjs` (which grows `click` with `detail`, pointer capture and
  `lostpointercapture`, `Element.animate`/`getAnimations` recording, enough
  `getComputedStyle` for the scroll checks, and an htmx stub whose
  `registerExtension` honours an allow-list and whose `triggerHtmxEvent`
  applies `metaCharacter`). New `dom.test.mjs` cases: two charts in one
  swap target, one slides and the other keeps its `d` transition; a fast
  stream shortens the slide and below 60 ms snaps; a tap's rAF flush
  between `pointerdown` and `click` does not select on the first tap.
- **Stylesheet additions** (`Theme.CSS`, mirrored to `client/hx-plot.css`):
  `.hp{touch-action:pan-y pinch-zoom}` (the touch scrub; `pinch-zoom` keeps
  page zoom for low-vision readers); `.hp-brush{fill:currentColor;
  fill-opacity:.1}` and, under forced colours,
  `.hp-brush{fill:Highlight;fill-opacity:.25}`;
  `:is([hx-plot\:brush],[data-hx-plot\:brush]) .hp{cursor:crosshair}` so a
  brushable chart shows it (default spellings only). `client/hx-plot.css`
  is byte-identical to `plot.Stylesheet()`; a root-package test
  compares them and `-update` rewrites the file.

## Live-update patterns (documented in docs/htmx.md, shown in the example)

[docs/htmx.md](htmx.md) documents all seven, with Go handlers that
`docs/snippets_test.go` compiles; the example dashboard shows them all, and
the [server guide](implementing-a-server.md) builds 1, 2, 5, 6 and 7 in
Python.

1. **Polling with ptag:**
   `<div hx-get="/charts/latency" hx-trigger="every 2s, htmx:plot:resize" hx-swap="innerMorph" hx-plot:autosize hx-ptag="…">`.
   The handler renders, computes `hx.Tag(svg)`, calls `hx.CheckPTag`, and writes.
   Unchanged data costs one 304.
2. **Streaming with SSE:**
   `<div hx-sse:connect="/stream/throughput" hx-swap="innerMorph">`. The handler
   loops on a ticker and calls `stream.Send(svg)`, stopping on `r.Context().Done()`.
3. **Filters:** a form row above the charts with
   `hx-get="/dashboard" hx-trigger="change" hx-target="#charts" hx-swap="innerMorph"`.
   The server re-renders every chart for the slice. Series keep their colors via
   `Slot`.
4. **Multi-target:** one response updates a chart plus KPI tiles via `hx.Partial`.
5. **Drill-down (rev 2):** `hx-get="/detail" hx-trigger="htmx:plot:select"
   hx-target="#detail"` on an ancestor of the chart; the handler reads
   `hx.Selected(r)` and renders the detail for that x (and series, and in
   with `Keys` on a Dot, Bar or Waterfall, for the point or bar its `Key`
   names). The
   table gets a link per row to the same URL with `hp-x` (spec.md §5.5),
   and the response updates a polite live region.
6. **Brush to zoom (rev 2):** `class="zoom" hx-get="/charts/latency"
   hx-trigger="htmx:plot:brush" hx-target="#latency" hx-swap="outerMorph"
   hx-sync="replace" hx-plot:brush` on an ancestor of the polling element,
   which carries `hx-sync="closest .zoom:drop"` so a late poll cannot undo
   the zoom; the handler reads `hx.Brushed(r)`, renders a new polling
   element whose `hx-get` carries the range and a chart with
   `X.TimeDomain` set to it, and sends `HX-Push-Url` with the page URL for
   that range (spec.md §5.4). A from/to form with `datetime-local` inputs
   sends the same request without a pointer (spec.md §5.5;
   `hx.Brush.TimesIn` reads it in the chart's zone).
7. **Sliding windows (rev 2):** with `Animate` set, a window that moves
   slides instead of wobbling, with no code. The data source SHOULD include
   the last point before the window start (drawn, but not hoverable or in
   the table); `X.TimeDomain` fixes the window. `hx-config="plot.slide:false"`
   on the polling or stream element turns the slide into a snap.

## Testing standards

- Table-driven unit tests per package, with `-race` clean.
- **Golden files**: `plot/testdata/*.svg`, regenerated with `go test ./plot -run Golden -update`.
  Cases marked `preview` also write a `Standalone` copy to `plot/testdata/preview/`
  for opening directly in a browser. Every golden file is also parsed with
  `encoding/xml` to assert well-formedness, and a file that no golden case
  writes (left over from a renamed case) fails.
- **Type sizes are measured where they are drawn.** A chart with every
  `TypeSizes` role at 16 and `FontSize` 12 must have exactly the geometry
  of the same chart at `FontSize` 16 without `TypeSizes` (every number
  and `data-hp-*` attribute, ignoring `font-size` attributes and the
  title, which is sized from `FontSize`), on a
  line chart with a legend, axis labels, direct labels, rule, annotation
  and dot labels, and on a waterfall with value labels; a measurement
  site still using `FontSize` fails it. The layout controls' defaults
  change no golden, preview or conformance reference.
- A **well-formedness fuzz test** over chart inputs (names with markup, NaN/Inf
  values, empty series) that also varies the series count (1–8), point count
  (0–11), fixed X/Y/time domains, font size, bar width, legend mode, slots, tick
  counts and time zone, and (W13) adds `RuleX`, `SpanX` and `SpanY` marks
  from the fuzz bytes (reversed, missing and out-of-domain ranges
  included), the layout controls (`TypeSizes` fields, `BarRadius`
  and `SpanX.Height`), and (W4) dot sizes and a `BubbleScale` (missing,
  negative and zero sizes included), and dot, point-dot and end-dot radii
  (`Dot.Radius`, `PointRadius`, `EndRadius`; opt bit 24, with NaN, under 0.5 and past
  100 included), and rejects `NaN`/`Inf` in the output, x ticks
  outside the plot, and any spec violation `checkSpec` finds (see the spec
  checks below). The zones include ones whose clocks change
  (America/New_York, and Australia/Lord_Howe's 30-minute shift), seeded in
  their repeated hours. Its failure messages print the inputs, and CI uploads
  failing inputs as an artifact.
- `scale.FuzzTimeTicks` checks that time ticks are strictly increasing, inside
  the domain and bounded in number, over arbitrary domains in DST zones.
- `scale.FuzzLog` checks `Log`'s ticks (ascending, inside the domain,
  bounded in number), `Nice` (never inward) and `Map` with `Invert`, and
  `FuzzRenderLog` renders lines, areas, dots, bubbles and annotations on
  log axes and runs the spec checks on the result.
- Tests that need zones with clock changes import `time/tzdata` (test files
  only, so the library stays small), so they run everywhere instead of
  skipping where the OS has no zoneinfo.
- CI runs every benchmark once (`-benchtime 1x`), so a broken benchmark fails CI.
- `Example*` functions for godoc (`ExampleChart_Render`, `ExampleSparkline`, the
  `hx` examples).
- **Color vision** (`plot/cvd_test.go`): `cvdSims` (normal vision and the
  Machado 2009 dichromacy matrices), `deltaE2000`, `cvdDeltaE` and, from
  `robustness_test.go`, `contrastRatio`. `TestCVDMatrices` is a coarse
  guard on the matrices' transcription (each row sums to 1, which a swap
  within a row passes; the values were checked by hand against the
  source), `TestDeltaE2000` checks the
  formula against Sharma, Wu and Dalal's 34 pairs, and `TestPaletteFloors`
  measures every palette against `paletteFloors` and logs the full table
  (`go test ./plot -run PaletteFloors -v`); see "Measured floors" under
  the default theme tokens. Tests of new colors compare with
  `cvdFloorDeltaE` and `seriesContrastFloor`.
- **Mode `el` and pies** (W5): `el_test.go` draws the pipeline's cases a
  pie does not use with a test-only mark, `elBands`, checks every rule of
  spec.md §3.5.1 by breaking it (`elMutations`) and the wording of titles
  (`TestReading`); `pie_test.go` checks validation, the arcs, the entries,
  `Fold`, the labels (no two overlap, none leaves the chart) and the rings,
  and `FuzzPie` renders pies of any sizes, names and options through
  `checkSpec`. `BenchmarkRenderPie6` takes about 45 µs. In `client/`,
  `el.test.mjs` runs what the fixture does not reach, with
  `elementsFromPoint` from `fakedom.mjs`'s `doc.under`, and
  `browser/el.browser.mjs` hits, outlines, scans, taps, selects and
  morphs pies in Chrome.
- **Horizontal charts and funnels** (W6): `horizontal_test.go` tries
  `Horizontal` with every mark (drawn, or its error) and every option,
  bars against the same chart upright, keys, automatic heights, labels,
  annotations and the description; `funnel_test.go` the conversions, the
  bars, the labels and the errors. `FuzzHorizontal` renders both from any
  marks, values and options through `checkSpec`. The row-band rules are
  broken one at a time in `elMutations`, for both checkers.
  `BenchmarkRenderHorizontal50` takes as long as the upright 50 bars
  plus a third (0.24 ms against 0.18), `BenchmarkRenderFunnel12` about 0.1 ms.
  `browser/horizontal.browser.mjs` measures long names at phone width,
  touches (a swipe down a chart that fills the screen scrolls the
  page, and a tap reads a row), and steps by key down a chart taller than
  the screen, whose every row must come into view.
- **Treemaps** (W9): `treemap_test.go` checks `squarify` against the worked
  example of Bruls et al., equal sizes on boxes of equal and nearly equal
  sides, and that boxes fill theirs without gaps or overlaps for zeros,
  very uneven sizes and many of them; validation, the entries, the
  table and the description; keys, with hostile names that join alike;
  a live chart's groups emptying and filling; the labels (none leaves its
  tile or crosses another) and their contrast; and the size at the cap.
  `FuzzTreemap` renders any names and sizes through `checkSpec`. The
  `ky` rules have mutations for both checkers (`elMutations`). A chart at
  the cap, 500 leaves in 8 groups, takes about 1.6 ms, over the 1 ms the
  typical charts keep under, and is 183 KB, its table 72 KB
  (`BenchmarkRenderTreemap500`, `TestTreemapSize`); 30 leaves take about
  0.13 ms. `browser/el.browser.mjs` hits and selects its tiles, measures
  the names on them in Chrome, in both schemes and under forced colours,
  and checks that they glide after a morph and don't under reduced motion.
- **Bullets and gauges** (W7): `ranges_test.go` checks the ranges' errors,
  their texts at and past every end, and their contrast in both themes and
  schemes; `bullet_test.go` the readings (values and targets past the
  ranges, missing, negative, all missing), the domain, the drawing upright
  and turned, what a live update keeps, the description, the legend, and 12
  long names at a phone's width; `gauge_test.go` the same for a gauge, at
  every size from 50 × 50. `FuzzRanges` renders both from any numbers and
  names through `checkSpec`. The rules on `g.hp-ranges` and on target ids
  are broken one at a time for both checkers (`rangeCases`).
  `browser/bullet.browser.mjs` hovers, taps, steps and selects both,
  checks that bars and targets keep their nodes through a morph while the
  values, the targets and the number of ranges change or a value comes or
  goes, that the tween companion moves them where CSS cannot and leaves
  ranges and a gauge alone, and measures long names at phone width.
- **Comparisons** (W11): `dumbbell_test.go` checks the errors, the readings,
  the shapes, dots that are equal or near, links, the change, the
  description, what a live update keeps, 12 long names at a phone's width
  and log axes; `endlabels_test.go` the slope chart's labels: collisions, up
  to eight at one value, one valid point, the room at every width, the
  order in the markup, and that a chart without them is unchanged;
  `diverging_test.go` the slots with every adjacent pair of colours
  (`TestDivergingSlots`), the stacks, the neutral level, sums other than
  100, one side alone, the domain, and segments that meet but do not
  overlap. `FuzzComparison` renders all three, upright and turned, from any
  names and values through `checkSpec`. The rule on the ids of a dumbbell's
  dots is broken for both checkers (`dumbbellCases`). 50 pairs take about
  0.6 ms, eight slopes 0.16 ms and five levels over 20 categories 0.52 ms
  (`BenchmarkRenderDumbbell50`, `BenchmarkRenderSlope8`,
  `BenchmarkRenderDiverging20`). `browser/comparison.browser.mjs` hovers,
  taps, steps and selects all three, checks that every mark keeps its node
  through a morph, and measures the labels at a phone's width and under
  forced colours.
- **Heatmaps** (W10): `heatmap_test.go` checks validation, the rows and
  the step of values at zero, below it, on an edge, equal and missing; the
  markup and the order of cells without data; that cells meet and that the
  rows keep 24 px; long names at 320 px; `ShowValues`; what stays put in a
  live chart; and the size at the cap. `FuzzHeatmap` renders any names,
  values and thresholds through `checkSpec`. The rules of `cols` and of
  the matrix table have mutations for both checkers (`elMutations`), and
  `TestInkOn` and `TestHeatmapCSS` check the inks. 168 cells, a week of
  hours, take 0.33 ms and 51 KB, their table 3.5 KB; the cap of 2,000
  takes 4.6 ms and 606 KB (72 KB gzipped), its table 30 KB, and 853 KB
  with the values printed (`BenchmarkRenderHeatmap168`,
  `BenchmarkRenderHeatmap2000`, `TestHeatmapSize`). In Chrome a chart at
  the cap is parsed in 0.6 ms, hovers in 6.8 ms with the frame, and steps
  by key in 0.2 ms. `grid.test.mjs` covers the keys;
  `browser/heatmap.browser.mjs` the pointer, touch, a morph, a phone's
  width and the inks of all four schemes with and without forced colours.
  It also loads the released v0.20.0 client over a heatmap, from the git
  tag: that client changes nothing, and every value is right in the titles
  and the table. Where the tag is not there (CI's shallow checkout) those
  two tests are skipped.
- **Radars and units** (W8): `radar_test.go` and `units_test.go` check
  validation; readings, titles and table for equal, zero, missing and
  out-of-range values; the outline with runs of missing values; 3 to 12
  spokes; that names neither touch nor leave the chart from 60 to 640 px
  wide and that the radar's size does not depend on its values; that the
  icons drawn are the value's, halves, `Per` below 1 and huge counts
  included; that rows never run into each other; what stays put in a live
  chart; and the size at the cap. `FuzzRadar` and `FuzzUnits` render any
  names, values and sizes through `checkSpec`, and the outline's
  `fill="none"` and the wedges' `pointer-events` have mutations for both checkers.
  A radar of 3 series over 6 spokes takes 0.14 ms (`BenchmarkRenderRadar6x3`)
  and one of 2 is 7.7 KB; the cap of 1,000 icons 1.5 ms, 63 KB of dots or
  148 KB of squares or people (`BenchmarkRenderUnits1000`, `TestUnitsSize`).
  `browser/radar.browser.mjs` checks both in Chrome: the pointer from the
  center to past the rim, the series a click names where outlines cross, on
  a wash and between icons, the keys, a morph, forced colours, names at a
  phone's width in the font the server measures by, and the released v0.20.0 client,
  as for heatmaps.
- Benchmarks: render 1 line × 1,000 points, 8 series × 200 points, 50 bars,
  a 50-step waterfall, and (W3) box plots (2 series × 8 categories × 200
  samples; 4 categories × 1,000 samples, whose cost is one sort per
  category), 250 daily candles with a 20-day moving average, and (W14) two
  stacked `Bins` of 60 intervals; and the labels of 500 dots.
  Benchmarks and work tests draw charts of the sizes that pages show: up to
  about 1,000 points, or a mark's own cap (the maintainer's decision of
  2026-12-24). Larger ones ran on every build and measured charts that
  would stall the browser first.
  Target well under 1 ms for typical charts (up to a few hundred points),
  which they meet. Measured on a Ryzen 5 5600X, across runs and machine load:
  50 bars ≈ 0.10–0.14 ms, 2 × 60 stacked bins ≈ 0.38 ms, a 50-step waterfall ≈ 0.18 ms, 1 × 1,000 points ≈ 0.85–1.1 ms, 8 × 200 points
  ≈ 1.1–1.5 ms, box plots of 2 × 8 × 200 samples ≈ 0.14 ms (120 KB
  allocated, 967 allocations) and of 4 × 1,000 samples ≈ 0.22 ms, 250
  candles ≈ 1.08 ms (1.03 MB allocated, 8,943 allocations), and 500
  labeled dots on a 960 × 540 chart ≈ 1.6 ms. Since W3's follow-ups
  (2026-12-03), each value with parts (a candle's, a box's, a waterfall
  step's) is formatted once per render and kept in the plan
  (`series.vals`, never the `Chart`); the native title, the tooltip row
  and the table read the same string, so the output is byte-identical.
  That took the 250 candles from ≈ 1.37 ms and 13,255 allocations to
  ≈ 1.08 ms and 8,943 (the padding and the three-key legend included),
  and the 2 × 8 boxes from ≈ 0.17 ms and 1,329 allocations. The two
  1,000+ point benchmarks sit at or above 1 ms; most of their time goes
  to formatting one tooltip value per point and building the row lookup maps
  (see "Roadmap"). The 250 candles are still above the target, for the
  same reason: what is left is mostly formatting the moving average's
  values and the numbers of the tooltip payload.
- Client: `node --test`, run inside `client/` (`make client`). From the
  repository root, `node --test client/` finds no test files and passes.
  `swap.test.mjs` drives the swap hooks (slide, snap, follow, keep open)
  against `fakedom.mjs`, and `hx-plot.test.mjs` runs the `slide`
  fixture's decision table through `slideOf`. `dom.test.mjs` covers
  registration and the allow-list, the attribute spellings, `hx-ignore`,
  autosize, select and the events; `brush.test.mjs`, `tween.test.mjs`
  and `marks.test.mjs` the companions; `conformance.test.mjs` every `client` expectation of the
  fixtures (including `brushAcrossSwap` and the anchored elements of a real
  slide) and the `client` cases of `params.json`. `fakedom.mjs` parses the
  reference SVGs with a small XML parser.
- Example servers in other languages: `python3 -m unittest discover
  examples/python` from the root (`make py`, Python 3.10+, standard library
  only) and `node --test` inside `examples/node` (`make nodeex`). `go test
  ./...` never sees them, but they test against files this repository owns
  (spec Appendix B, `spec/conformance/`, `client/`), so `make test`,
  `make check` and CI run both, and the checker's own tests
  (`python3 -m unittest discover spec/hpcheck`, also in `make py`).
  `make check` also runs both Python suites on Python 3.10 on Linux
  (`make py-oldest`, `PYTHON_OLDEST`), the oldest version of CI's
  matrix, and `make lint` runs the linters at CI's pinned versions;
  `TestLocalToolsMatchCI` (`docs/wiring_test.go`) keeps the Makefile and
  the workflow in step.
  `make conformance` (in `make test`, `make check` and a CI job) runs the
  checker on what those tests never read: the files the Python and Node
  fixture renderers write (`hpcheck fixtures --out DIR --require
  line-time,empty,bars-band,escaping,collisions,scatter-xy,waterfall-band,box-band,candle-time,series-class,annotations-time,annotations-linear,bubble-xy,annotations-shape,cells-xy,dot-symbols-xy,log-y,log-x,bins-linear,bins-time,pie-el,hbar-el,funnel-el,treemap-el,bullet-band,bullet-el,gauge-el,heatmap-el,radar-el,units-el,dumbbell-band,slope-band,diverging-band,multiples`,
  the Makefile's `HPREQUIRE`, and for Node's files also `dot-keys-xy` and
  `dot-keys-x`: `HPREQUIRE_NODE`), the
  gallery's and the variants' `-out` exports (`hpcheck file`, every chart
  kind against the universal rules), and the dashboard, variants, Python
  and Node servers through their configs (`spec/hpcheck/targets/` and
  each `hpcheck.json`)
  (`hpcheck server --spawn`). `docs/wiring_test.go` fails if a directory
  of examples or tools has Python or Node tests, a fixture renderer or a
  checker config that `make test`, `make check` or CI does not run. It
  matches the commands that run them (the recipes reachable from each
  entry point, through prerequisites and `$(MAKE)` calls, and the
  workflow's `run:` lines, `working-directory` included), not mentions,
  so a comment, help text or step name that names a directory does not
  count. `docs/paths_test.go` fails if any file mentions an example
  or tool path (run lines and comments included) that does not exist.
- **Example indexes and pins** (`docs/examples_test.go`): every example
  page loads htmx and its extensions with exactly the dashboard's tags
  (version, SRI hash, crossorigin, never deferred); `examples/README.md`
  and `examples/recipes/README.md` link every example and promise none
  that is missing; the browser test starts every example but `basic`; and
  `make golden` rewrites every `preview/` directory, whose packages define
  `-update` and `TestPreview`.
- **Real-browser tests**: `client/browser/*.browser.mjs`, run with
  `npm run test:browser` in `client/` (`make browser`) after `npm ci`. They
  use `playwright-core` (a dev-only dependency, chosen over
  `puppeteer-core` because the same test code can later drive Firefox and
  WebKit, where scroll anchoring and `d` transitions differ) with an
  installed Chrome (`CHROME_PATH`, or the usual install path); it downloads
  no browser. `harness.mjs` builds `examples/dashboard` and starts it on a
  free port with `-speed 5` (simulated time five times faster, so windows
  slide on most polls), gives each Chrome a fresh profile in its own
  temporary directory (`HP_BROWSER_TMP`), answers the page's pinned htmx
  files from the `htmx.org` dev dependency (same bytes, so the SRI hashes
  match) and refuses every other request off the test server, so the tests
  need no network. It kills the server's process tree and closes Chrome
  when a file ends, also on failure. Files run one at a time, so one
  Chrome runs at a time. `tables.browser.mjs` covers bug 1: a table at its
  end shows each new row, a reader mid-table keeps their rows, the table
  matches the chart after every poll and SSE message, and `<details>`
  stays open. `slide.browser.mjs` covers bug 2, sampled on every frame:
  the drawn path is its new `d`, the only motion is
  `matrix(a, 0, 0, 1, e, 0)`, no vertex moves vertically, and a mid-line
  vertex and every tick label move left steadily; `slide: false` and
  reduced motion snap. Since W13 it also checks that a chart's vertical
  rules and shaded ranges (`hp-xa`) stay anchored to their data while
  the window slides. The two tests of one swap (those rules and ranges,
  and time bins) repeat a run in which the browser drew fewer than six
  frames, moving or not, in the slide's 350 ms, up to eight runs in all;
  a chart that does not slide fails the first run that drew enough.
  `HP_REPO` runs them against another checkout (the
  committed v0 tree fails both files, which is how the fixes were
  verified), and `HP_SHOTS` saves screenshots. `extension.browser.mjs`
  needs no Go: `harness.startStatic()` serves the client scripts, htmx and
  hx-sse from `node_modules`, the stylesheet and pages built from the
  conformance fixtures, under a strict Content-Security-Policy, and logs
  every request. It covers select by click and Enter (parameters, and no
  `hp-w` for a target outside the autosize element), a pointer brush (one
  request with the range and `hp-w`, no select, no text selection), a
  keyboard brush and its announcement, the client without htmx on an
  inline chart and an inline standalone chart, slides on SSE messages with
  an open `<details>` that stays open, and the tween (forced, then
  unforced in Chrome, where it must stay out of the way).
  `htmx.browser.mjs` (also static) runs the hooks under the real htmx
  rather than the node suites' stub: Back with `hx-history-cache` (no
  stale tooltip, crosshair or second status region) and after a boosted
  link, a focused chart replaced by innerHTML and by outerHTML (focus,
  tooltip and keyboard point kept), `innerMorph transition:true` (no
  slide), `hx-ptag` 304 polls, `data-hx-plot-autosize` with metaCharacter
  `-`, a followed live table (the pointer tooltip stays) and one that
  starts shorter than its box, a chart in a modal `<dialog>` (tooltip
  painted, status region in the accessibility tree), a click on a line
  of a brushable chart (its series), Escape during a drag (no select),
  a quick press whose click replaces the chart and a swap during a drag (no
  `style` attribute left or copied, no policy violation), a drag over a
  chart's text (nothing selected),
  and elements named `hyperplot`. `harness.startStatic()` also serves
  htmx's own extensions at `/ext/hx-*.js`.
  `dashboard.browser.mjs` drives the dashboard's gestures: a real drag
  zooms the latency chart, two counted polls carry the zoom and keep it,
  Back undoes it, a keyboard
  zoom undone with Back keeps focus on the chart, the from/to
  form and "Back to live", a click on a bar and Enter open the window
  detail at the detail container's width, and the window links.
  `dashboard-a11y.browser.mjs` runs the dashboard at `-speed 60`: a
  focused window link keeps its window (its id) as windows slide, and the
  page reflows at 320 CSS px without sideways scrolling.
  `hidden-points.browser.mjs` needs no Go: it writes a 300-dot scatter
  plot in spec markup (per-dot classes, `data-hp-key`, rows with `p`) and
  a filter checkbox whose rule (`body:has(#hide:checked) #ev .k-hit`) it
  serves as a file, since the policy forbids inline styles; the pointer,
  the keyboard and select pass over hidden dots, a select carries the
  point key as `hp-key`, and it reports what a pointer move costs with
  everything shown, half hidden and without `checkVisibility`. A second
  page has a checkbox whose own `change` handler toggles a body class
  that hides every dot: Tab then skips the chart, it is a tab stop again
  once the dots show, and a focused chart keeps the focus while it hides
  and comes back. A third page has two coincident dots, Goals in
  `g.hp-marks.hp-above` listed first; the dot the browser paints on top
  (`elementFromPoint`) takes the pointer and the click (v0.17.0).
  `select-keys.browser.mjs` (v0.18.0) needs no Go either: on the
  `dot-keys-x` and `bar-keys-band` references under htmx, a click on a
  dot beside a line sends its entry key as `hp-key` and a click on the
  line none, Enter on a bar chart sends the one keyed entry's key and
  none for two, a Ctrl-click and Shift+Enter set their detail flags
  (Ctrl+Enter selects with `ctrlKey`, v0.19.0, and Alt+Enter selects
  nothing), and the client README's trigger filter (on a page without the
  policy) and capture listener leave a modified click without a request.
  `marks.browser.mjs` (v0.19.0, no Go) loads `hx-plot-marks.js` on a
  390 px wide chart shaped like a shot flow (a line, with shot and goal
  dots keyed by event, some a minute apart): every keyed dot selects at
  its centre pixel with its series and key, a touch tap (CDP touch
  events) 20 px off a dot selects it on the second tap, a click up the
  column off the dots selects the row with no key, `data-hp-active`
  follows the pointer and the keyboard (the pointer parked off the chart
  past the tooltip's grace first), a morph keeps it on every frame, an
  `hx-history-cache` copy has none, and the tooltip (no pointer events)
  does not catch a click on a dot under it. `edges.browser.mjs`'s
  hoverable-tooltip case checks that `elementFromPoint` in the tooltip's
  box is the chart, not the tooltip, while the hold keeps the point, and
  that a click there selects what lies under it.
  `log.browser.mjs` (W12, no Go) runs the client, which has no log code,
  on the `log-y` and `log-x` references: hover, keyboard and select on
  both, a slide and a brush on the log-y chart's time x, and on log x a
  moved window that never slides and a drag and Shift+Arrow that never
  brush.
  `symbols.browser.mjs` (dot symbols, no Go) checks on the
  `dot-symbols-xy` reference that the pointer, the keyboard and select
  find every symbol, that a symbol the page's CSS hides is skipped, and
  that the tooltip key's painted pixels are the symbol's outline, in light
  and in forced colours. On charts it writes with the reference's
  outlines: a filter drops a point and the y scale follows, so the morph
  gives kept elements another symbol, and no frame draws a shape between
  two symbols while a point that only moves glides (dots that change
  nothing are matched to themselves, so without the new scale no element
  would change symbol); a slide from the window [0, 60] to [3, 66] scales
  the line and only translates the symbols; with `hx-plot-tween.js`
  forced, a symbol the page hides stays hidden after a value change, and
  the tooltip key stays the active one's symbol; and with `hx-plot-marks.js`,
  `data-hp-active` and select land on a `path` in mode `x`, also 15 px
  off the centre of a triangle of r 12.
  `tutorial-stream.browser.mjs` builds the server guide's Python from its
  Markdown (Appendix B as `hp_wire.py`, the five `server.py` parts,
  `static/` from `node_modules` and `client/`), runs the guide's Handler
  on a free port through a small runner, and serves its pages under the
  strict policy. On `/live` the stream connects once with `hp-w`, the
  first frame is drawn at that width, and a moved window morphs into the
  same chart, which slides and keeps its focus and open `<details>`, with
  no polls and no errors. On `/` the load poll draws at `hp-w`.
  `recipe-sse-events.browser.mjs` runs the sse-events recipe at `-speed
  10`: every named `alert` event, bubbling from the connected stream
  element, and every stream opening (`htmx:sse:after:connection`)
  triggers a GET from the alerts panel (`HX-Source` `div#alerts`) and no
  frame does; the panel's newest row is the crossing the event named, and
  its summary is what `GET /alerts` answers; after a resize replaces the
  stream element (the test holds the new stream back 7 s, so the queue
  crosses the limit while no stream is open), the new connection's GET
  shows that crossing, and alerts from the new stream still trigger the
  GET (`from:body`).
  `recipe-errors-noswap.browser.mjs` runs the errors-noswap recipe at
  `-speed 30`: a 503 and a 500 keep the frame and the status line says
  why, polls inside a `Retry-After` wait are skipped (the next 503 comes
  at least the 5 s `Retry-After` after the first; in practice 6 s, the
  first 2 s poll after the wait), a timeout and a 204 keep the frame, the
  server logs the timed-out client leaving, and a stopped server keeps the
  frame. It fails on a page error or a CSP violation, but not on console
  errors, since Chrome logs every 5xx.
  `recipe-small-multiples.browser.mjs` runs the small-multiples recipe: the
  panels' plots have one size and line up, a poll moves the shared axis in
  all of them, and a brush of one zooms every one.
  `examples.browser.mjs` opens every example but the variants, and
  `variants.browser.mjs`, `variants-shapes.browser.mjs`,
  `variants-parts.browser.mjs` and `variants-comparisons.browser.mjs` the pages of
  those, each file in one Chrome, one page at a time, through
  `openExamples` in `examples.mjs` (five files since 2026-12-24: one had
  grown to within 20 s of the 180 s limit per file, and a page takes
  about 10 s, so split a file before it takes 120 s):
  `harness.buildGo` builds all the Go examples with one `go build`, and
  `harness.startServer` runs each (or the Python and Node servers, with
  `PYTHON` and `node`) on `127.0.0.1:0` and reads the port from its
  "listening on" line. Each page must answer 200, draw exactly the number
  of charts its entry declares, each with a size (a chart is
  `svg.hp[data-hp]` or a sparkline, `svg.hp-spark[role="img"]`; the
  `aria-hidden` color-key swatches do not count), log no console error (a
  CSP violation is one), fail no request and answer no 4xx or 5xx. Every
  page but sparkline-table (declared `kbd: false`, and checked to load
  none) must load `hx-plot.js`, and Home on a chart must announce a row.
  `docs/csp_test.go` pins every example's policy to the dashboard's (or
  it with `script-src 'self'` or `'none'`), since each example's own test
  compares the header with its own constant. Live examples (run at `-speed 30` where they take
  it) must show new data on their own, compared by the hover payload's
  rows so a resize does not count; the others answer one gesture or
  feature: a brush zooms and pushes the URL, Enter on a bar opens the
  detail, a filter change redraws, autosize draws at the `hp-w` it sent,
  polls get `304`, `?theme=dark` changes the palette, and standalone-svg's
  files render opened directly and as `<img>`. `examples/basic` listens
  on :8080 only and is left out. The CI job "Browser tests" runs the
  whole suite on ubuntu-latest with its preinstalled Chrome
  (`CHROME_BIN`) and setup-python's Python, after `npm ci` in `client/`;
  `make check` runs it too.
- Documentation samples: `docs/snippets_test.go` compiles every Go code block in
  `README.md`, `docs/htmx.md`, `client/README.md` and the `hx` package doc
  against the current API. Helpers that samples leave to the reader
  (`latencyChart`, `metrics`, `w`, …) are declared at their documented types in
  a prelude, so calls on their results are type-checked too; only unused
  variables and imports are ignored, and a new helper must be added to the
  prelude. The tests also reject samples that misbehave under htmx 4:
  `http.Error` in a handler that uses `hx`, using the height from `hx.Size`,
  returning from an SSE handler when `Render` fails, and serving a page or a
  fragment by `hx.IsPartial` without `Vary`. `docs/config_test.go` checks that
  every `htmx-config` meta tag in the docs and the dashboard sets
  `"noSwap":[204,304,"4xx","5xx"]`. `docs/quickstart_test.go` checks that
  `examples/basic/main.go` is the README quick start, so the program CI
  builds and lints is the one readers copy.
- **Conformance fixtures (rev 2)**: `spec/conformance/` (format in its
  README). The root-package `TestConformance` (`conformance_test.go`) maps
  each `input.json` to a `Chart` (a small decoder that rejects unknown
  fields, so a fixture that grows a field fails until the decoder learns
  it), renders it and its table, compares them byte for byte with the
  reference files (`go test ./plot -run Conformance -update` rewrites them;
  review like goldens), and runs every `server` assertion, `should` ones
  included, with a selector matcher over `encoding/xml`
  (`specdom_test.go`: the README's subset of type and `*`, class, id,
  attribute presence and equality, descendant and child combinators),
  plus `forbid` (including `where`), `raw.absent` (on the raw bytes),
  `tipsRaw.absent`, `unique` and `stable`. The golden well-formedness test
  ignores subdirectories, so the fixtures are exempt from its "no stray
  files" rule. `hx` runs the `server` cases of `params.json`
  (`TestConformanceParams`, including `timesIn` through `Brush.TimesIn`).
- **Spec checks on every chart**: `checkSpec` (`speccheck_test.go`) checks
  the MUSTs of spec.md that hold whatever the data: the root contract and
  first children, no `style`/`on*`/`script`, no external references
  (`href`/`src` only to `#…`, every `url(…)` to an id in the chart, the
  same lists as `spec/hpcheck`), no `transform` on the root or
  in the slid groups, ids unique and in the `{id}-*` namespace, series
  groups and slots, the `d` of every `path.hp-dot` (`checkSymbolDots`: the
  centre first, then closed outlines of absolute `M`, `L` and `Z`), bar ids under their series key, geometry attributes in
  the canonical number form with `d0 < d1`, one hover group and payload,
  `xs` ascending and inside the plot, `top`/`bottom` equal to the plot,
  every row with a key in the x domain (canonical time value or number),
  unique keys in modes `x` and `band`, at most one entry per series
  in a consistent order (a series with no point at that x may be left
  out, §3.5), the
  crosshair or band highlight, no raw CR, and the table (id, caption,
  `th[scope]`, one row per payload row with a unique `{id}-r-` id, missing
  values spelled out, and each row compared in order with its payload row:
  in modes `x` and `band` the `th[scope=row]` is the row's `t` and the
  cells after it are its values in series order, a series the row
  leaves out in the missing form; in a chart of only dots
  a cell holds the value (the row header is not compared with `t`,
  the server's words since v0.17.0's `Dot.XFormat`), and since W4,
  when the head has part columns, the row's one payload value must equal
  the join of its part cells), the payload field `ko` (v0.17.0) is
  `"y"` or `"y-desc"` and only in mode `xy`, and (W13)
  `g.hp-annot` after `g.hp-grid` and before `g.hp-marks` with the clip,
  `{id}-a-` ids unique, and no `transform` on `g.hp-annot`, anything
  inside it, or any `hp-xa` element or its ancestors. `FuzzRender`
  also checks that distinct time keys never share a heading in mode `x`. It runs on the fixtures, on every golden case and
  its standalone copy (`TestGoldensMeetSpec`), and on every chart
  `FuzzRender` accepts; `TestSpecCheckCatchesViolations` mutates a valid
  chart and table to prove each check can fail. In `client/`,
  `conformance.test.mjs` runs every `client` expectation and the `client`
  cases of `params.json`. The evidence that the spec needs no Go is
  `spec/hpcheck/`, the same checks in standard-library Python, run by
  `make conformance` on the Python and Node examples' fixture output and
  servers (see "Example servers in other languages" above and Roadmap,
  "Rev 2: open", item 2). `TestCheckersAgree` (`crosscheck_test.go`,
  W2) keeps the two checkers from drifting: it runs both on one corpus
  (every golden, every conformance reference, and mutations of a
  waterfall's chart and table, of a two-series part-column table and,
  W4, of a bubble chart's point table with part columns) and
  requires the same verdict, and the expected one, on each (and, W5, of
  a pie's chart and table and of `elBands`: every rule of spec.md §3.5.1,
  `elMutations` in `el_test.go`, with W6's row bands and W9's second key,
  and rows that are both, `sparseBandsKY`); with
  `HP_CROSSCHECK_DIR` it adds charts taken from pages (the gallery and
  variants exports). It needs Python and is skipped under `-short`. The
  part-column rules both apply: part columns are read only when a head
  cell has `data-hp-part`; under one head row they are one adjacent run;
  only a cell in the missing form is a missing part (an empty cell is an
  empty part); a part written as `"–"` never joins; and in mode `xy`
  (W4), when any head cell is a part column, the row's value must be
  the join of its part cells instead of appearing in some cell. The server guide's Python
  (`docs/implementing-a-server.md`) was run through the assertions of
  `line-time` and `empty`; `docs/wire_test.go` runs its helpers on edge
  cases (Appendix B's `join_parts` too: the unlabelled main value first,
  missing parts left out, all missing giving `"–"`) and checks `/live`
  and the first `/stream` message (`retry:`
  riding on data, a frame at `hp-w`), and
  `client/browser/tutorial-stream.browser.mjs` runs its pages against the
  extension in Chrome.
- **Client size (rev 2)**: `npm run size` in `client/` (see "Size budget").

## Conventions

- **US locale by default** (maintainer decision). Time ticks and labels use a
  12-hour clock ("3 PM", "3:30 PM"; tooltips "Mar 3, 2026 3:05 PM"), dates are
  month-first ("Mar 3"), weeks start on Sunday, and numbers use comma thousands
  separators. Never emit 24-hour times or Monday-start weeks by default. A
  locale option is on the roadmap.
- Format with `gofumpt` and keep `go vet` and `staticcheck` clean.
- Every exported identifier has godoc that starts with its name.
- Use LF line endings, enforced by `.gitattributes`.
- Errors are prefixed `hyperplot: `.
- Agents working for the maintainer branch, commit and push as the work
  needs; every change goes through a pull request, merged once its CI is
  green.

## Roadmap

Known gaps and planned work, roughly in priority order within each group.
None of these is promised for a particular release; API additions follow
the same rule as everything else here (this document first, then the code).

**Rev 2 (spec 1): closed**

The design is [spec.md](../spec/spec.md), [ADR 0005](adr/0005-htmx-community-first.md)
and `spec/conformance/`. The two maintainer-reported bugs
(2026-11-26) are closed, and the renderer, `hx`, the client, the dashboard
and the docs are built; what rev 2 leaves open is listed under "Rev 2:
open" below.

- **Bug 1, closed: example tables don't update with their charts.** Diagnosed in headless
   Chrome: the table DOM was current after every poll and SSE message, with
   `<details>` open or closed, for all three live charts. The three suspects
   (`morphIgnore` `open`, position-matched rows, the SSE body) are cleared.
   The reader's *view* was stale: the table opens at its oldest rows, and
   CSS scroll anchoring pins any scrolled position as the morph removes the
   top row (see the pitfall under "htmx 4 integration"). It is an
   accessibility bug first, because the table is the chart's equivalent.
   **Fixed** (in the client, now `hx-plot.js`): the
   extension's follow and keep-open (spec.md §6.8.7) and table row ids
   (spec.md §4.1); the dashboard drops `"open"` from `morphIgnore` and keeps
   scroll anchoring (the pitfall under "htmx 4 integration" says why not
   `overflow-anchor: none`). Regression: `client/browser/tables.browser.mjs`.
- **Bug 2, closed: sliding-window line charts wobble instead of shifting.** Measured on
   the latency chart: after a one-bucket slide every vertex keeps its x and
   tweens vertically to its neighbour's value (mean 15.8 px, up to 55.3 px,
   0 px horizontally), and the x tick labels lurch right by one tick
   spacing whenever a tick leaves the window. Fix: the geometry attributes
   (spec.md §4.2) and the slide (spec.md §6.8.3; Bostock's "interpolate the
   transform, not the path"), on by default for animated time and linear
   axes (the maintainer chose default-on over opt-in, 2026-11-26), off with
   `hx-config="plot.slide:false"` or `htmx.config.plot`,
   never under reduced motion. A frame whose window moved but cannot slide
   (a zoom, a resize, a jump) snaps instead of tweening `d`, so the wobble
   cannot come back through another path. It is also the only update
   animation that works in Safari. The right margin follows the last tick
   label's overflow, so the plot width changes while a window slides (the
   `slide` fixture's frames differ by 11 px); the slide maps between plot
   widths, and the stable right margin (open item 3) removes the cause. **Fixed** (in the client, now
   `hx-plot.js`), with the geometry attributes and one
   bucket of overscan in the dashboard's sliding charts. Regression:
   `client/browser/slide.browser.mjs` (on the v0 build, vertices travel up
   to 81 viewBox units vertically during a slide; with the fix, 0).
- **Renderer:** done: `data-hp="1"`, `data-hp-plot`, `data-hp-x`,
   `data-hp-y`; row `k` in the payload; table and row ids (with
   `uniqueKey`); points outside the x domain left out of the payload and
   the table; CR in element text as `&#13;`;
   `.hp{touch-action:pan-y pinch-zoom}`, the brush rules and the brushable
   cursor in `Theme.CSS`; goldens regenerated; `TestConformance` and the
   spec checks in `FuzzRender`. **Done**, including `client/hx-plot.css`
   (`go test ./plot -run StylesheetFile -update`, which must be re-run after any
   change to `Theme.CSS`; the test fails otherwise).
- **hx:** `Selected`, `Brushed`, `Brush.TimesIn` (with the
   `datetime-local` form) and the `Param*` constants, with tests over
   `params.json` and fuzz targets for the parsers. **Done.**
- **Client:** rename to `hx-plot.js` and `htmx-ext-plot`; register `plot`
   and start from `init` (honouring the allow-list); the two container
   attributes; `htmx:plot:*` events through `triggerHtmxEvent`; config from
   `htmx.config.plot` and `hx-config`; the swap hooks (slide with the Web
   Animations API, snap, follow, keep-open); select and brush; gesture
   parameters; one refresh per SSE frame; `hx-plot.css`; `npm run size`;
   `conformance.test.mjs`. `client/README.md` rewritten in the layout of
   core extension pages, with Go and Python server samples. **Done**
   (see "Rev 2 implementation" for what differs from the plan: the brush
   and tween companions, the brush press rule, the tween's feature test),
   including the size budget (raised; open item 1). Real-htmx coverage:
   `client/browser/htmx.browser.mjs` runs the hooks under htmx 4.0.2 (hx-history-cache and boosted Back,
   innerHTML/outerHTML, `transition:true`, hx-ptag 304s, `data-hx-plot` with
   metaCharacter, followed tables, a modal dialog, the brush), and
   `client/browser/edges.browser.mjs` the second review's cases.
- **Examples and docs:** the plan was the dashboard on the new names, without `"open"` in
   `morphIgnore`, with `overflow-anchor: none`, one point of overscan in
   sliding windows, and a brush-to-zoom (with `hx-sync` and a from/to form)
   plus a drill-down demo (with row links and a live region);
   `examples/python/` (Level 2 at least, standard library only, using the
   helpers of spec.md Appendix B) with its conformance check (open item 2);
   `docs/htmx.md` and the README repositioned as an htmx extension
   ("server-rendered SVG, no client chart library").
   **Dashboard done** (see "Status"), with two differences from this plan:
   no `overflow-anchor: none` (dropped for the reason given in the htmx
   pitfalls), and the select equivalent is one link per bar group under
   the chart rather than per table row, since `Chart.Table` writes the
   table. A filter change ends a zoom and closes the detail.
   Browser QA (2026-11-26) fixed two dashboard bugs: the throughput chart
   was never fitted to its container (the page connected its stream at the
   default 640 px, and `htmx:plot:resize` fires only on a change, so at
   phone width the chart sat at half size; the page now renders it without
   `hx-sse:connect` and the container's `load` opens the one stream at its
   real width), and Close and "Back to live" dropped keyboard focus to
   `<body>` when they removed themselves (they now carry
   `data-focus-return`, which `app.js` honours). Regressions in
   `main_test.go` and `client/browser/dashboard.browser.mjs`.
   Two more dashboard fixes: the requests chart's window labels (its
   categories and the select key) repeated "1 AM" on a fall-back day at
   range 6h, so Render failed and the page returned 500, and in
   half-hour-offset zones they dropped the minutes ("7 AM" for 7:30);
   labels now keep the minutes when a window does not start on the hour
   and add the zone abbreviation, or the offset, to wall-clock times that
   repeat (`TestRequestWindowsZones`). And Back after a keyboard zoom
   dropped focus to `<body>` when no keyboard point was shown, because
   htmx restores history by replacing the children of `<body>`; `app.js`
   now notes the focused id on `htmx:before:history:restore` and focuses
   it again after the restore's swap.
   **Docs done**: the README and `client/README.md` lead with the
   extension; `docs/htmx.md` has the new names and patterns 5 to 7; and
   `docs/implementing-a-server.md` builds a Level 3 server in
   standard-library Python (one live line chart: polling with ptag, SSE
   on a page of its own at `/live`, select, brush-to-zoom with `HX-Push-Url`, the from/to form and live
   regions). The guide's Python is run by `docs/wire_test.go`
   (lone surrogates in names, out-of-range brushes and select keys, and
   every server brush case of `params.json` through the Appendix B
   parsers), and `docs/links_test.go` checks every relative link and
   anchor in the repository's Markdown. Docs review fixes: spec §4.5 now
   states the hx-sse facts a server in any language needs (a failed first
   connection is never retried; non-2xx backs off and 2xx resets; a stream
   element whose URL changes MUST be replaced, not morphed) with a
   container recipe for resize and zoom, checked in Chrome; §5.5's form
   shares the brush's `hx-sync` queue; §5.3 rejects every non-JSON number
   spelling, as `hx` and Appendix B already did, and `params.json` pins
   it. The fixtures'
   geometry `match` assertions use spec §1.1's number pattern.

**Rev 2: open**

1. **Client size**: **done** by raising the budget. The maintainer
   raised the core budget to 20,480 bytes minified and 8,704 gzipped
   (2026-11-29; see "Size budget"), so `npm run size` passes. terser is
   an exact-version devDependency, and `make size`, `make check` and the
   CI client job run the check. Left open: trimming the core back towards
   the old 13 KiB budget.
2. **`examples/python/`**: **done**, and more than planned. The Python
   example is a Level 3 server on the standard library (lines, grouped
   bars, SSE, select, brush) using a verbatim copy of spec.md Appendix B,
   which its tests compare with the spec; `examples/node/` is the same
   server on Node's built-ins. Their renderers (`render.py`,
   `render.mjs`) are one pipeline in two languages, with the same seven
   stages under the same names: x mappers (time, linear, band), y mappers
   (linear), the mark list with one drawer per kind (line, area, bar, dot,
   waterfall, box, candle, rule), the mode chooser of spec §3.5 with one tips writer per mode,
   table writers (flat and point), the key-set helper of spec §4.1, and
   stacking (bars by category, positive and negative apart; areas on
   earlier areas by x). They draw lines, areas, bars, dots and horizontal
   rules on a time, linear or band x axis, grouped or stacked, and mixed
   marks on one kind of x, and (W2, W3, W13, W4) waterfalls, box plots,
   candlesticks, vertical rules and shaded ranges, and bubbles. The checker is its own tool,
   `spec/hpcheck/` (one standard-library Python file), rather than a
   script in the example's directory: it runs every fixture's
   `checks.json` and the universal checks of `checkSpec` on any renderer's
   output, and checks a running server over HTTP. Both examples also draw
   dot symbols, bins, log axes and, with Go's text widths ported
   (`textwidth.py`, `textwidth.mjs`), pies, horizontal charts, funnels,
   treemaps, bullets, gauges, heatmaps, radars, unit charts, dumbbells,
   slope charts and diverging bars (2026-12-24), so
   both must pass every fixture of `HPREQUIRE`: `line-time`, `empty`,
   `bars-band`, `escaping`, `collisions`, `scatter-xy` (required since the
   pipelines, wave W1 of ADR 0007's plan, drew dots on a linear axis),
   `waterfall-band` (W2), `box-band` and `candle-time` (W3),
   `series-class` (author classes, v0.4.0), `annotations-time` and
   `annotations-linear` (W13), `bubble-xy` (W4), `annotations-shape` (shot
   map, Phase 1), `cells-xy` (Phase 2), `dot-symbols-xy` (v0.20.0),
   `log-y` and `log-x` (W12), `bins-linear` and `bins-time` (W14),
   `pie-el` (W5), `hbar-el` and `funnel-el` (W6), `treemap-el` (W9),
   `bullet-band`, `bullet-el` and `gauge-el` (W7), `heatmap-el` (W10),
   `radar-el` and `units-el` (W8), `dumbbell-band`, `slope-band` and
   `diverging-band` (W11) and `multiples` (W15).
   Both skip `markers-time` (v0.14.0), whose short rows and
   empty value are MAYs they do not use, `above-time` (v0.15.0), whose
   second `g.hp-marks` is a MAY they do not use, `keyorder-xy` (v0.17.0),
   whose payload field `ko` is optional, and `bar-keys-band` (v0.18.0),
   whose `data-hp-key` and entry keys are optional too. Python also skips
   `dot-keys-xy` (v0.16.0) and `dot-keys-x` (v0.18.0), whose point
   classes, keys and row `p` are optional; Node draws both
   (`HPREQUIRE_NODE`). Both renderers pass their fixtures,
   and both servers, like the dashboard, pass the server checks (`make
   conformance`, also a CI job that has not run on GitHub yet). ADR 0005's
   confirmation names this item.
3. **Stable right margin.** Reserve half the widest x tick label on time
   and linear axes whether or not a tick sits at the plot's end, so the
   plot width stops changing as ticks move (spec.md §4.4 SHOULD). Today the
   reference server itself makes `a` alternate between about 0.94 and 1.06
   on a sliding window, so the affine path is the common case and the clip's
   right edge jumps 11 px every other frame. It changes most goldens and the
   `slide` fixture's reference frames (its `a ≠ 1` case would move into an
   attribute-only frame), so it lands after the rev 2 goldens settle.
   Direct labels are the other cause of a moving right margin (they
   appear and disappear as a live update's labels collide or not); a
   chart that sets `DirectLabels: DirectLabelsHide` removes that cause
   today, though the tick-overflow part above stays open.
4. **Browser tests**: done for the two bugs, and for select, brush, the
   client without htmx, SSE slides with `<details>` kept open, and the
   tween (`client/browser/`, see "Testing standards"; Chrome only, run by
   the CI job "Browser tests", which has not run on GitHub yet). To do: the
   touch scrub (a scratch check showed `touch-action` is what keeps it
   working), touch select on a real device (only emulated touch and the
   fake DOM cover the second-tap rule), and Firefox and WebKit (see
   "Client" below; scroll anchoring for a reader mid-table, the slide's
   look, and the tween, which has never run in a real Safari).
5. **Conformance gaps.** No portable assertion ties each row's `xs` to its
   `k` through `data-hp-x` and `data-hp-plot`, so a server whose domain
   doesn't describe its drawing passes the `server` assertions; `checkSpec`
   also leaves out what the DOM alone cannot show (the mode rule, slot
   order, `data-hp-series` on unnamed series), which the fixtures cover.
   `Chart.Table` has no option for the select equivalent of spec.md §5.5
   (a link per row); pages add links themselves.
6. **Assistive technology.** Clicks with `detail` 0 (spec.md §6.6), which
   is how screen readers click, are tested against the fake DOM, not with
   a screen reader such as NVDA.

**Releasing**

- **Done:** the first module version, `v0.2.0` (2026-11-29), so the API
  reference appears on pkg.go.dev. The maintainer chose 0.2.0 so that the
  Go module and the extension (`htmx-ext-plot` 0.2.0) share their first
  release number; there is no `v0.1.0` (the unpublished v0 client was
  `hyperplot.js` 0.1.0). Later releases move the changelog's Unreleased
  section under the new version, tag the merged `main` commit and publish
  a GitHub Release from that section (every tag from v0.2.0 on has one).
- **Done:** `v0.3.0` (2026-12-02), after ADR 0007 wave W2 (parts and
  `plot.Waterfall`, drawn by all three servers). The extension moved to
  0.3.0 with it, keeping the shared number: its scripts are unchanged
  apart from the version, and its stylesheet gained the waterfall rules.
- **Done:** `v0.4.0` (2026-12-04), after ADR 0007 wave W3 (`plot.Box`
  and `plot.Candle`, drawn by all three servers) and per-series `Class`.
  The extension moved to 0.4.0 with it: `hx-plot.js` now copies a
  series' author classes onto its tooltip keys, the companions are
  unchanged apart from the version, and the stylesheet gained the box and
  candle rules.
- **Done:** `v0.5.0` (2026-12-04), after ADR 0007 wave W13 (`RuleX`,
  `SpanX` and `SpanY`, with `Class`, drawn by all three servers). The
  extension moved to 0.5.0 with it: its scripts are unchanged apart from
  the version, and its stylesheet gained the `.hp-span` rules.
- **Done:** `v0.6.0` (2026-12-06), after the layout controls
  (`Chart.TypeSizes`, `Chart.BarRadius` with `SquareCorners`,
  `Chart.DirectLabels` and `SpanX.Height`), requested by Puckdelta's
  design. Go only and off the wire: the extension moved to 0.6.0 with it,
  but its scripts are unchanged apart from the version and its
  stylesheet is unchanged.
- **Done:** `v0.7.0` (2026-12-07), after ADR 0007 wave W4 (bubbles:
  `Dot.Size` and `Chart.Bubble`, drawn by all three servers) and the
  README's chart-type thumbnails. The extension moved to 0.7.0 with it:
  its scripts are unchanged apart from the version, and its stylesheet
  gained the `.hp-bubble` rule.
- **Done:** `v0.8.0` (2026-12-08), after the dot and end-dot radius
  (`Dot.Radius`, `Line.EndRadius` and `Area.EndRadius`, Go-only and off
  the wire), the README's bubble thumbnail and the client README's
  "Styling" section. The extension moved to 0.8.0 with it: `hx-plot.js`
  hides a keyboard tooltip while its point is off screen, its companions
  are unchanged apart from the version, and its stylesheet is unchanged.
- **Done:** `v0.8.1` (2026-12-09), a patch with two fixes. An automatic
  linear domain on a bubble chart is fitted after rounding and never
  crosses zero ("Bubble padding"). Tooltips keep below the root's
  `scroll-padding-top`. The extension moved to 0.8.1 with it: `hx-plot.js`
  gains the inset, its companions are unchanged apart from the version,
  and its stylesheet is unchanged.
- **Done:** `v0.9.0` (2026-12-10), the rink's Phase 1 ("Shot map, Phase
  1"): `Chart.EqualScale`, `X.NoLine` and the `Shape` annotation
  (additive in spec 1), the `annotations-shape` fixture, the shot-map
  recipe, and the Python and Node ports. The extension moved to 0.9.0
  with it: its scripts are unchanged apart from the version, and its
  stylesheet gained the `.hp-shape` rules.
- **Done:** `v0.9.1` (2026-12-10), a patch with `Chart.Class` ("Chart
  class"), additive in spec 1. The extension moved to 0.9.1 with it: its
  scripts are unchanged apart from the version, and its stylesheet is
  unchanged.
- **Done:** `v0.10.0` (2026-12-10), a minor release with the rink's
  Phase 2 ("Shot map, Phase 2"): `Cells`,
  `Palette.Sequential` (a new field: unkeyed `Palette` literals stop
  compiling, the one breaking change), `BinXY`, `Ratio`,
  `NiceThresholds`, `Shape.Over` and `g.hp-overlay`, all additive in
  spec 1; the `cells-xy` fixture, drawn by the Python and Node ports and
  required of them (`HPREQUIRE`); the shot-map recipe's heat and overlay
  charts; the gallery's room heat map and the variants' court heat card.
  The stylesheet gains the ramp tokens, the `.hp-q*` and `.hp-cell`
  rules and the focus ring's halo; the scripts are unchanged apart from
  the version (0 client bytes). ADR 0008 is accepted.
- **Done:** `v0.11.0` (2026-12-10), a minor release with Puckdelta's
  labels PR 1 ("Puckdelta's tick and dot labels, PR 1"):
  `Axis.CategoryFormat`, `Axis.KeepTick`, dot labels that avoid rule
  labels and try diagonals, and `Line.PointRadius`, all Go-only and off
  the wire. The extension moved to 0.11.0 with it: its scripts are
  unchanged apart from the version, and its stylesheet is unchanged.
- **Done:** `v0.12.0` (2026-12-10), a minor release with Puckdelta's
  labels PR 2 and PR 3 and request #7: `Axis.WrapLabels` (wrapped and
  staggered band tick labels; one additive spec §3.3 paragraph on
  `tspan` tick lines, spec 1 stands), end dots and `Points` dots as
  dot-label obstacles and far label rings (both always on; one golden
  label moved), `Dot.LabelsAvoidLines`, and `KeepTick`'s pairwise,
  later-wins rule. The extension moved to 0.12.0 with it: its scripts
  are unchanged apart from the version, and its stylesheet is unchanged.
- **Done:** `v0.12.1` (2026-12-10), a patch release with the fix for
  findings 1 and 4 of Puckdelta's v0.12.0 report: a far dot label must
  sit on its dot's side of every rule line and have its own dot nearer
  than any other by max(4 px, 25%). Go-only and off the wire; the
  `dot_labels_avoid_lines` golden and its preview changed. The extension
  moved to 0.12.1 with it: its scripts are unchanged apart from the
  version, and its stylesheet is unchanged.
- **Done:** `v0.12.2` (2026-12-11), a patch release from the ring-1 rule
  spike (Puckdelta's v0.12.1 edge case 4): `Dot.LabelsAvoidLines` keeps
  the labels it moves on their dot's side of rule lines and also moves
  labels that lie across one. Default placement is unchanged (the near
  ring's rule gap is a Roadmap item), and no golden, preview or export
  changed. Go-only and off the wire. The extension moved to 0.12.2 with
  it: its scripts are unchanged apart from the version, and its
  stylesheet is unchanged.
- **Done:** `v0.13.0` (2026-12-11), a minor release with
  `Dot.LabelFormat` (Puckdelta's request #8): the text drawn beside a
  point, apart from its label, which tooltips, the native `<title>`,
  keyboard reading and the table keep. Additive, Go-only and off the
  wire; no golden, preview or export changed. The extension moved to
  0.13.0 with it: its scripts are unchanged apart from the version, and
  its stylesheet is unchanged.
- **Done:** `v0.14.0` (2026-12-13), a minor release with three of
  Puckdelta's requests for goal markers: `Dot.ValueFormat` (a point's
  value text, `""` for none), `Dot.OmitMissing` (a sparse Dot left out of
  tooltip rows where it has no point) and dots drawn on the crisp
  `RuleY` or zero line they sit on. Additive; spec version 1 stands, with
  §3.5 now allowing an empty value and rows that leave a series out, and
  a new fixture, `markers-time`. The extension moved to 0.14.0 with it:
  its scripts are unchanged apart from the version, and its stylesheet
  gains `.hp-tip-v:empty{display:none}`, the only change in the goldens
  and previews that embed it.
- **Done:** `v0.15.0` (2026-12-13), a minor release with `Dot.Above`
  (Puckdelta's request): a Dot series drawn in a second
  `g.hp-marks.hp-above`, over the axes and rules, so goal markers show
  over a heavy zero rule. Additive; spec version 1 stands, with §3.3
  documenting the group and a new fixture, `above-time`; with `Above`
  false, output is byte-identical. The extension moved to 0.15.0 with
  it: its scripts and stylesheet are unchanged apart from the version.
- **Done:** `v0.16.0` (2026-12-15), a minor release with Puckdelta's
  rink-filter requests: `Dot.Classes` (author classes on a point's
  circle and label), `Dot.Keys` (`data-hp-key`, the mode-`xy` row field
  `p`, the select detail's `key` and the `hp-key` parameter, read by
  `hx.Selection.Key`), and the client passing over points the page's CSS
  hides (pointer, keyboard, live region and select). Additive; spec
  version 1 stands, with a new fixture, `dot-keys-xy`, and `params.json`
  cases; with neither field set, output is byte-identical. The core
  grew to 19,834 bytes minified, 8,443 gzipped, within its budget.
- **Done:** `v0.17.0` (2026-12-15), Puckdelta's five rink-visualizer requests,
  all done: `Dot.XFormat` (a point's x text in its mode `xy` heading and
  title, or none; the table keeps x), `Chart.NoEmptyText` (no "No data"
  message; the description keeps it), `Chart.KeyOrder` (the keyboard
  order of a mode `xy` chart, written as the payload's `ko` and followed
  by the client, with the fixture `keyorder-xy`), and in the client the
  point drawn on top winning an exact tie for the pointer and select, and
  no tab stop while CSS hides every point of a chart. Additive; spec
  version 1 stands, and with none of the Go fields set output is
  byte-identical. The core grew to 20,470 bytes minified, 8,674 gzipped,
  within its unchanged budget (10 and 30 to spare). No conformance
  fixture pins the tie rule yet (node and browser tests do).
- **Done:** `v0.17.1` (2026-12-15), a patch: a tooltip name after an
  empty value (`.hp-tip-v:empty+.hp-tip-n`) loses the 60% cap, so a
  chart whose `ValueFormat` returns `""` shows its series names in full
  (Puckdelta's report); rows with a value are unchanged. The stylesheet
  gains that one rule; no script bytes, no wire change. The `hx` example
  for `Selection.Key` is renamed `ExampleSelection_key` so `go/doc`
  attaches it to `Selection` (vibehyper's report).
- **Done:** `v0.18.0` (2026-12-19): point keys in modes `x` and
  `band`, and the select's modifier keys. `Bar.Keys` and
  `Waterfall.Keys` write `data-hp-key` on bars and steps, and every
  keyed point of a Bar, Waterfall or Dot in those modes puts its key in
  its series' entry as a 4th element (see "Output structure", "Entry
  keys"); the client sends the clicked series' entry key as `hp-key`,
  or, for a click off the series, a `detail` 0 click or Enter, the one
  keyed entry's, and none for several (spec.md §6.6). The select detail
  gains `ctrlKey`, `metaKey`, `shiftKey` and `altKey`, which no
  parameter carries. Additive within spec 1 (spec.md §2.3, which also
  now says a client ignores entry elements past those it knows); two new
  fixtures, `bar-keys-band` and `dot-keys-x`, and no other golden,
  preview or reference byte changed. A behaviour change: `Dot.Keys` in
  a mixed chart (modes `x` and `band`) now reaches the payload and
  `hp-key`. Two trims paid for it (see "Size budget", v0.18.0).
- **Done:** `v0.19.0` (2026-12-21): keyed marks and the tooltip's pointer
  events. A new optional companion, `hx-plot-marks.js` (budget 2,048 /
  1,024), makes keyed dots in mode `x` hover and select on their own
  (the nearest keyed dot within 6 CSS px of a mouse or pen, 24 of a
  touch, or anywhere on a larger dot, its drawn radius plus half its
  stroke; the later on a tie; a pointer select names its series and key,
  and with no dot no key) and sets `data-hp-active` on the active keyed
  mark for CSS to ring (spec.md §6.5, §6.6, §6.8.8). In the core:
  Ctrl+Enter and Meta+Enter select (Alt+Enter still doesn't); the
  tooltip takes no pointer events and its WCAG 1.4.13 hold is decided by
  its box, so a dot under the tooltip is clickable; the no-htmx console
  warning is gone; and the companion's hooks. Client behaviour within
  spec 1 (spec.md §2.3); `data-hp-active` is a client-owned attribute
  that a server MUST NOT write (§3.3; `checkSpec` and hpcheck reject
  it). The `dot-keys-x` fixture gains Ctrl/Meta/Alt+Enter cases and a
  `marks` section of client cases; no reference bytes changed. No
  example draws a mode-`x` chart with keyed dots, so none loads the
  companion yet; the client README and docs/htmx.md say when to load it.
  Also Go-only: `Waterfall.Headings` gives a step's band a hover heading
  of the author's in place of the category (Puckdelta: a goal step
  headed "CAR 18:15 Staal"); spec.md §3.5 now allows a mode-`band`
  heading to be the server's words, the table's row header reading the
  category (§3.8, §2.3), and both checkers accept it. No golden,
  preview or reference byte changed.
- **Done:** `v0.21.0` (2026-12-24): waves W5 to W12, W14 and W15 of
  [new-marks.md](design/new-marks.md) (see "Charts"), with their Python and
  Node ports, and the showcase. To do: README captions of 13 chart types link
  to `examples/variants` until the website has their pages (`awaitingPage` in
  `examples/charttypes/main_test.go`).
- **Done:** `v0.20.0` (2026-12-23): dot symbols (Puckdelta's request): `Dot.Symbol` and
  `Dot.Symbols` draw dots as squares, x's, triangles and diamonds, with the
  legend and tooltip keys to match (see "Output structure", "Visual spec").
  Additive within spec 1 (spec.md §2.3), with the fixture `dot-symbols-xy`,
  which the Python and Node examples draw too. The core
  budget was raised with it (see "Size budget").
- **A fixture for the exact-tie rule** (spec.md §6.5, v0.17.0): two
  coincident dots, one series `Above` and earlier in mark order, with a
  hover and a select expectation on the `Above` point, so other clients
  are held to it. The maintainer chose to release v0.17.0 without it.
- Publish `client/` to npm as `htmx-ext-plot`, then add SRI hashes to the
  pinned jsDelivr URLs in `client/README.md` and remove the notes there,
  in the examples and in `README.md` that say the package is not
  published yet. The maintainer kept the name
  (2026-11-26) after weighing the fallback `htmx-ext-hyperplot` and the
  soft collision with `c-cube/hx-plot`, an inactive, unlicensed htmx 2
  Vega-Lite extension that also registers `plot` (ADR 0005); check that the
  name is still free just before publishing. A release bumps
  `package.json`, the banner and `globalThis.hyperplot.version` together
  (`dom.test.mjs` checks them) and moves the changelog's Unreleased section
  under the version.
- After publishing, open one pull request against `bigskysoftware/htmx`,
  base `four`, adding one bullet to `www/src/content/extensions/community.md`
  (ADR 0005, "Submission path").
- Report the htmx 4.0.2 extension bugs found while building the dashboard to
  bigskysoftware/htmx: hx-sse keeps reconnecting to the old URL after a
  morph changes `hx-sse:connect`; hx-sse opens two streams for an element
  processed twice before its response arrives; hx-ptag never sends the seeded
  tag on a `load` trigger. The workarounds (see the pitfalls under "htmx 4
  integration") stay until fixed releases are out, then the guide and the
  dashboard drop them.

**Charts**

- **New chart types**: [ADR 0007](adr/0007-new-chart-types.md)
  and [design/new-marks.md](design/new-marks.md) design the chart types
  requested on 2026-11-29 and the wider scope the design brief added
  (several in the list below among them; the plan and ADR are accepted,
  scope included), and the waves W0 to W15 that build them; each wave
  amends this document with its code. W1 (the Python and Node pipelines)
  and gate G1 (the element hit spike, [design/g1-findings.md](design/g1-findings.md),
  folded into the plan) are done too. **W0 is done**: the Go internals of
  the plan's §4.7 (see "Status of existing code", under package `plot`),
  with no change to any
  golden, conformance reference or fuzz corpus output, and the
  color-vision helper with the palettes' measured floors (see "Measured
  floors"). Left to the waves that read them: the series' channel
  fields, and `scale.Log` behind `axisScale` (W12, done). Measured for W5: the
  pair a pie adds, slots 8 and 1, falls to ΔE00 6.2 in Trace light under
  protanopia, below `cvdFloorDeltaE`. **W5a and W5b (mode `el` and the
  pie): done** (2026-12-23). Hover mode `el` (spec.md §3.5, §3.5.1, §6.5,
  §6.6): the element pipeline in Go, both checkers, and the core client;
  `Pie`, donuts by `Hole`, and `Fold` (see "Element charts" and "Pie"
  under "Output structure", "Visual spec", "CSS", "Rings of slices" and
  "Size budget"); the classes `hp-slice`, `hp-slice-label`, `hp-leader`,
  `hp-neutral` and `hp-halo`; and the `pie-el` fixture. All additive, so
  the spec stays version 1: the released 0.19.0 client, run once against
  a pie in Chrome, shows no tooltip and selects nothing there, without an
  error, and the native titles and the table read it. What the build
  changed from the plan is in its §15. W5c, the ports, is done
  (`examples/python/render_el.py`, `examples/node/pie.mjs`). Open: the
  slice cap (the plan's question 6), where
  slots 1, 2, 7, 5 for four slices would pass every simulation, at the
  price of a slot rule of its own; and a check in Firefox and Safari, as
  the browser tests run Chrome only. **W6 (horizontal
  charts and the funnel): PR A done** (2026-12-24): `Chart.Horizontal`
  for `Bar`, `Box` and `Dot`, row bands in mode `el`, and `Funnel` (see
  "Horizontal charts" and "Funnel" under "Output structure", "Layout" and
  "Visual spec"), with the classes `hp-hit` and `hp-funnel` and the
  `hbar-el` and `funnel-el` fixtures. The client gained one thing, a key
  step in mode `el` that scrolls its row into view: rows that
  read several series, and their point keys, already worked in mode `el`.
  All additive, so the spec stays version 1. What the build changed from
  the plan is in its §16. The Python and Node examples draw all of it but
  `Bar.Keys` (2026-12-24; both fixtures are in `HPREQUIRE`). Open: the
  automatic height (the plan's question 19), which
  is built as proposed. **W9 (the treemap, and the second row
  key): done in Go and the client** (2026-12-24). `Treemap` in two levels
  (see "Treemap" under "Output structure", "Visual spec", "CSS" and
  "Size budget"); the row field `ky`, the select detail's `y` and the
  parameter `hp-y`, read by `hx.Selection.Y` (spec.md §3.5, §3.5.1, §3.8,
  §4.1, §4.3, §5.1, §5.2, §6.6, §6.7); the classes `hp-tile`, `hp-group`,
  `hp-tile-label` and `hp-group-label`; and the `treemap-el` fixture. All
  additive, so the spec stays version 1. What the build changed from the
  plan is in its §17. The Python and Node examples draw it and read `hp-y`
  (2026-12-24; `treemap-el` is in `HPREQUIRE`). Open:
  deeper trees (the plan's question 13), and Firefox and
  Safari. **W7 (bullets and gauges): done in Go** (2026-12-24): `Bullet`,
  upright and horizontal, `Gauge`, and the `Range`s they share (see
  "Bullet" and "Gauge" under "Output structure", "Layout", "Visual spec"
  and "CSS"); `g.hp-ranges` and the target ids `-t-` (spec.md §3.3, §3.5.1,
  §4.1); the classes `hp-bullet`, `hp-target`, `hp-ranges`, `hp-range`,
  `hp-range1` … `hp-range5`, `hp-range-edge`, `hp-gauge-track`,
  `hp-gauge-value` and `hp-gauge-label`; and the `bullet-band`, `bullet-el`
  and `gauge-el` fixtures. The client's scripts are unchanged. All
  additive, so the spec stays version 1. What the build changed from the
  plan is in its §18. The Python and Node examples draw all of it
  (2026-12-24; the three fixtures are in `HPREQUIRE`). Open: Firefox and
  Safari. **W10 (the heatmap, and grid keys): done in Go and the client**
  (2026-12-24). `Heatmap` over two sets of categories (see "Heatmap" under
  "Output structure", "Visual spec", "CSS" and "Size budget"), on the ramp
  and the steps of `Cells`; the payload's `cols` and the client's grid
  keys; the matrix table (spec.md §3.4, §3.5, §3.5.1, §3.8, §4.1, §6.5,
  §8); the classes `hp-nodata` and `hp-cell-label`, the tokens
  `--hp-on-seq-1..7`; and the `heatmap-el` fixture. All additive, so the
  spec stays version 1. What the build changed from the plan is in its
  §19. The Python and Node examples draw it (2026-12-24; `heatmap-el` is in
  `HPREQUIRE`). Open: columns
  over `Times`, and Firefox and Safari. **W8 (radars and units): done
  in Go** (2026-12-24): `Radar`, and `Units` with `Icon` (see "Radar" and
  "Units" under "Output structure" and "Visual spec"); the classes
  `hp-radar`, `hp-spoke` and `hp-units`, which need no rule in the
  stylesheet; spec.md §3.3, §3.5.1 and Appendix C; and the `radar-el` and
  `units-el` fixtures. The client's scripts are unchanged. All additive, so
  the spec stays version 1. What the build changed from the plan is in its
  §20. The Python and Node examples draw both (2026-12-24; the two fixtures
  are in `HPREQUIRE`). Open: Firefox and Safari. **W11 (dumbbell, slope, diverging
  bars): done in Go** (2026-12-24): `Dumbbell` and `Diverging`, upright and
  horizontal, and `Line.EndLabels` (see "Dumbbell", "Slope chart" and
  "Diverging bars" under "Output structure", "Layout" and "Visual spec");
  the dot ids `-d-` (spec.md §3.3, §3.5, §4.1); the class `hp-end-label`;
  and the `dumbbell-band`, `slope-band` and `diverging-band` fixtures. The
  client's scripts and the stylesheet are unchanged. All additive, so the
  spec stays version 1. What the build changed from the plan is in its
  §21. The Python and Node examples draw all three (2026-12-24; their
  fixtures are in `HPREQUIRE`). Open: Firefox and Safari.
  **W15 (small multiples): done** (2026-12-24):
  `Align` and `Share`, `Axis.Categories` and `Chart.MinMargins` (see "Small
  multiples" under "Layout"); the `multiples` fixture, with `panels` in its
  input and the `same` assertion in both validators; and the
  small-multiples recipe. The spec, the client's scripts and the stylesheet
  are unchanged. What the build changed from the plan is in its §22. Open:
  Firefox and Safari. The Python and Node examples draw it too (2026-12-24;
  the fixture is in `HPREQUIRE`). **W2 (parts and the waterfall)**:
  `Waterfall` (see "Public API", "Visual spec" and the Waterfall entry
  under "Output structure"); values with parts in the payload, the native
  titles and the table's part columns (spec.md §3.5, §3.7, §3.8, with
  Appendix B's `join_parts`); the classes `hp-up`, `hp-down`, `hp-total`
  and `hp-link`; connector ids `{id}-l-{xKey}` (spec.md §4.1); and the
  `waterfall-band` fixture. All additive, so the spec stays version 1.
  The Python and Node examples draw it too (`waterfall-band` is in
  `HPREQUIRE`), without value labels.
  Decided with the maintainer (2026-11-30): a part written as `"–"` is
  rejected, but an en dash inside a real value (`"Change –5"`, a minus
  written as a dash) passes, in both checkers (`TestCheckersAgree`); a
  zero change is `hp-up` and reads `"Change 0"`, the reference's choice
  and not a spec rule. Value labels are all or nothing and must fit
  inside the plot, so they rarely appear: never on the variants' 14-step
  autosize card at 640 to 2000 px. Headroom in the y domain for them is
  open. **W3 (box plot and candlestick)**: `Box`, `BoxStats` and `Candle`
  (see "Public API", "Layout", "Visual spec" and their entries under
  "Output structure"); the mode rule's boxes and candles (spec.md §3.5:
  boxes and candles over categories in mode `band`, candles over a time
  or linear axis in mode `x`), their values with parts, their native
  titles (spec.md §3.7), box and candle ids `{id}-b-{seriesKey}-{xKey}`
  (a candle on a time or linear axis keyed by its x value's key) and
  median ids `{id}-m-{seriesKey}-{xKey}` (spec.md §4.1); the classes
  `hp-box`, `hp-median`, `hp-outlier`, `hp-candle` and `hp-ohlc`; and the
  `box-band` and `candle-time` fixtures. All additive, so the spec stays
  version 1. The Python and Node examples draw them too (`box-band` and
  `candle-time` are in `HPREQUIRE`): R-7 quartiles, Tukey's fences,
  outliers (all drawn, titles stopping after 50 per box) and colgroups for
  boxes; both candle paths, the OHLC form, the parts and the x-edge
  padding for candles; and the Up and Down legend keys. Where they still
  differ from Go is listed under "Other examples" below.
  Decided with the maintainer (ADR 0007's plan, §11 items 7 and 8):
  candles are hollow when up and filled when down, in one slot, never red
  and green and with no regional option, and drawn as OHLC bars below
  5 px; impossible values (a `BoxStats` out of order, a candle whose high
  is below its open or close) are missing and counted in the
  description, never an error. Boxes are vertical only, like bars.
  Decided on 2026-12-03 (plan §11): the candle x-edge padding (see
  "Layout"), the candle's Up and Down legend keys and no cap on box
  outliers (see "Visual spec"), and each value with parts formatted once
  per render (see "Testing standards"); boxes and candles are capped at
  `BarWidth`, as the plan's §5.2 and §5.3 said (its §4.13 now agrees).
  Candles have their own geometry and
  writer, so they never reach the bar rounding; nor do bins (W14, below).
  **W4 (bubbles)**: done. `Dot.Size`, `BubbleScale` and `Chart.Bubble`
  (see "Public API", "Layout", "Visual spec", "CSS" and the Bubble entry
  under "Output structure"): `circle.hp-dot.hp-bubble` (spec.md §3.3,
  Appendix C), a bubble's value with parts (§3.5), the bubble in the
  native-title rule with an informative note on the centre hit (§3.7),
  and the point table's part columns in mode `xy` (§3.8), checked by both
  validators (`TestCheckersAgree`), the `.hp-bubble` rule in
  `hx-plot.css`, and the `bubble-xy` fixture. All additive, so the spec
  stays version 1, and the client is unchanged. The Python and Node
  examples draw bubbles too (`bubble-xy` is in `HPREQUIRE`): the size
  channel, the sqrt scale and its clamp, the padding formula, the parts
  and part columns, and missing sizes. Decided with the maintainer
  (2026-12-07; ADR 0007's plan, §11 question 18): bubbles ship without a
  radius-aware hit, so mode `xy` keeps the 12 CSS px nearest-centre
  rule, with no `rs` field and no client change, and the known limit is
  documented (below, and one informative sentence in spec.md); W4 is
  one pull request with the Python and Node ports, released as
  v0.7.0. Settled in the W4 design: a sized `Dot` turns the point
  table's Y column into two part columns shared by every series, and
  automatic domains make room for the bubbles once, without iterating
  (padded for the largest bubble before rounding in v0.7.0; since
  v0.8.1 a linear domain keeps its round ends while every bubble fits
  inside them, see "Layout", "Bubble padding").
- **W14 (bins)**: done. `Bins`, `BinEdges` and `BinCounts` (see "Public
  API", "Output structure", "Layout" and "Visual spec"):
  `path.hp-bar.hp-bin` (spec.md §3.3, Appendix C), mode `x` with rows at
  the intervals' centres (§3.5, §4.2), bar ids keyed by the centre (§4.1),
  and matching and widening by interval in select and brush (§5.2, §5.3),
  checked by both validators, and the `bins-linear` and `bins-time`
  fixtures. All additive, so the spec stays version 1, and the client is
  unchanged. Bins have their own geometry and writer, because the bars'
  rounding in `computeEdges` and `writeBars` skips a series whose x is not
  `Categories` without a sound (`TestBarOnNonCategoryX`). Built as the plan
  proposes and still to confirm (ADR 0007's plan, §11 items 9 and 10): keys
  at the intervals' centres, not their starts, and even edges only, so
  calendar months, and local days across a clock change, need a `Bar` over
  `Categories`. The Python and Node examples draw bins too (both fixtures
  are in `HPREQUIRE`). Left open: a `Bins`
  has no `Keys`, a threshold (`RuleX`) is drawn under the bars like every
  annotation, so it shows only above them, and the newest bucket of a live
  window has no row while the window ends before its middle.
- Bubble hits and keys, left open after W4: the hit in mode `xy` is by
  centre within 12 CSS px (24 for touch), so on a bubble larger than
  that the pointer over its outer part activates nothing, or a nearer
  centre; the circle's native title still reads there, and the
  keyboard, the payload and the table reach every bubble. A radius field (`rs`,
  parallel to `pts`, which a v1 client ignores) and a radius-aware hit
  are later, additive work, estimated at about +120 bytes minified and
  +60 gzipped of the core script (ADR 0007's plan, §5.4). A size
  key (two reference circles in the legend row) is later work too: a
  sized series keeps the dot legend key, and the description states the
  size range.
- Candle x edges, left open after W3's follow-ups (2026-12-03): a single
  drawn candle has no gap and so no padding, so one candle at the end of
  a longer line sits on the plot's edge with half its body clipped (a
  line at x 0 to 4 and a candle at 4: domain `0 4`); on a time axis the
  pad widens the whole chart's extent, so a line that runs past the
  candles is padded too (candles at 10 and 20 min beside a line from 0
  to 40 give −5 to 45 min); the description and ticks name the padded
  domain ("from Feb 2026" for candles from Mar 1); and the OHLC form's
  3 px ticks can pass a pad smaller than 3 px (the `candle_ohlc` golden
  has an open tick at x 22.58 beside a plot starting at 24). The legend
  keys stay hollow and filled in the OHLC form, because the legend is
  laid out before the body width is known. No fixture checks the candle
  legend (`candle-time` has one series, so `LegendAuto` draws none).
- **Author classes (`Class`, v0.4.0): done.** `Class` on every data mark
  and on `Sparkline` (see "Public API", "Output structure" and "CSS"),
  copied by the client onto tooltip keys; spec 1 gains author classes
  (§2.2, §3.3, §3.4, §6.5, Appendix C), all additive, and the
  `series-class` fixture, which the Python and Node examples draw too
  (it is in `HPREQUIRE`). Decided with the maintainer (2026-12-04):
  requested by Puckdelta, a downstream app under a strict CSP (no
  `style=`) that colours each team's series in its own colour. Names are
  strict (ASCII letters, digits, `-` and `_`, starting with a letter, at
  most 64 bytes, never `hp` or `hp-*`) and rejected with an error rather
  than dropped. The theme keeps `.hp-sN` at one class's specificity and
  documents an order-independent recipe (`:is(.hp, .hp-spark, .hp-tip)
  .team-tor`) rather than lowering it with `:where()`, which would change
  `hx-plot.css` and every page's cascade. The waterfall's Total key gets
  no class, because total bars are neutral ink. The 8-series cap stays:
  a classed series still takes a slot, because the hover payload and the
  tooltip keys identify a series by its slot.
- **Annotations (W13, ADR 0007's plan §5.8): done**, ahead of the
  waves before it, released in v0.5.0. `RuleX`, `SpanX` and
  `SpanY` (see "Public API", "Layout", "Visual spec", "CSS" and their
  entry under "Output structure"): `g.hp-annot` and its order and
  transforms (spec.md §3.3), `{id}-a-{annKey}` ids and the annotation key
  set (§4.1), annotation elements among those that MAY carry author
  classes (§3.3, Appendix C), the `.hp-span` rules in `hx-plot.css`, and
  the fixtures `annotations-time` (a sliding window: rules and spans
  stay anchored, the slide decision is `slide`) and `annotations-linear`
  (Puckdelta's game chart: an explicit domain, period rules, classed and
  overlapping power plays, a short penalty, a span to the domain's end
  and a rule outside the domain). All additive, so the spec stays
  version 1, and the client is unchanged: `move()` already slides
  `line.hp-xa` and `path.hp-xa`, and `slide.browser.mjs` checks it. The
  Python and Node examples draw all three marks (both fixtures are in
  `HPREQUIRE`), and the gallery and the variants' annotations page show
  them. Decided with the maintainer (2026-12-04): requested by
  Puckdelta (a game chart under a strict CSP with periods and power
  plays). Annotations join the automatic domains, as `RuleY` always did
  (plan §11, item 11, decided: one rule for all four), and an explicit
  domain is kept exactly, clipping what is outside it, without its
  label, and leaving it out of the description. `Class` on all three,
  with v0.4.0's rules, per mark rather than per range, on the rule's
  line and the span's path but not on labels, and outside the id key;
  the documented CSS recipe is order-independent and keeps the theme's
  forced colours (see "CSS"). A span is at least 1 px wide
  (`max(x(To) − x(From), 1)` from x(From), in all three servers), so a
  short penalty never vanishes. On a horizontal chart (W6) they turn
  with the axes: see "Horizontal charts". Labeled points are still open
  (below).
- **Layout controls: done**, released in v0.6.0. `Chart.TypeSizes`,
  `Chart.BarRadius` (with `SquareCorners`), `Chart.DirectLabels`
  (`DirectLabelsHide`) and `SpanX.Height` (see "Public API", "Output
  structure", "Layout" and "Visual spec"), and a test that keeps
  `@layer`, `@import` and `!important` out of `Stylesheet()` (see
  "CSS"). Decided with the maintainer (2026-12-06): requested by
  Puckdelta's design, which draws chart text at 16 on a 640-unit chart,
  square bars, short floor-band spans and one chart without end labels.
  None of it touches the wire: the options change geometry and
  presentation attributes only, so the spec stays version 1 with no
  fixture, port or `hx-plot.css` change, and with none of them set every
  golden, preview and conformance reference is unchanged byte for byte.
  The options are Go-only: the Python and Node examples don't take them.
  The spec gains one informative sentence in Appendix C: the reference
  server does not rename or remove the classes listed there within
  spec version 1, so pages may style them. Not done: a mode that forces
  direct labels on (the automatic rules exist for collisions), a
  `Height` on `SpanY`, and per-role sizes in the fixture inputs.
- **Dot radius: done**, released in v0.8.0. `Dot.Radius`,
  `Line.EndRadius` and `Area.EndRadius` (0 = r 4, otherwise 0.5 to 100;
  see "Public API", "Output structure", "Layout" and "Visual spec").
  Requested by Puckdelta's design (goal dots at r 6.5 with a 3 px ring,
  end dots at 4.5, saves at 3, r 9 on phones) and approved by the
  maintainer (2026-12-07) as its own pull request after v0.7.0. Go-only
  and off the wire: `r` is written through `svg.N`, and with the fields
  at 0 every golden, preview, fixture and conformance file is unchanged
  byte for byte; the Python and Node examples don't take them. Labels,
  the direct-label offset, the right margin and the clip rect use the
  real radius (the clip overhang rule is `max(6, min(R + 2, 12))` over
  plain dots, capped because the clip rect is shared by every mark and
  annotation; a direct label beside a large end dot is truncated more,
  or dropped, so that it stays inside the chart); domains are not
  widened for plain dots, only for bubbles (see "Bubble padding"). The
  ring and the phone size need no API: the ring is a `Class` rule and
  the phone size a per-request radius from `hx.Size` (see "CSS"). Known
  gaps: a `Line`'s `Points` dots stay r 4 (closed in v0.11.0:
  `Line.PointRadius` takes the same `dotRad` path; see "Puckdelta's tick
  and dot labels" below), legend keys stay
  r 4, and the margins are not widened for a large dot on the plot's
  edge. Tests: `radius_test.go` (validation, r 4 explicit equals the
  default over every golden case, the clip overhang with an r 9 dot on
  the domain's edge and its cap, label offsets, direct labels beside a
  large end dot on a narrow chart, the markup), the `dot_radius`
  golden, `ExampleDot_radius`, `FuzzRender` (opt bit 24) and the
  variants scatter card "Two dot sizes".
- **Shot map, Phase 1 (rink): done**, released in v0.9.0, Puckdelta's request for a
  rink under its shot-location scatter, designed in a spike (2026-12-09)
  whose recommended decisions the maintainer accepted: a generic
  `Shape` annotation plus a rink recipe, no `Rink` mark in core; the
  preset lives in the `shot-map` recipe under `examples/recipes/`, which
  callers copy; `Chart.EqualScale bool` (fixed domains required, applied
  last, shrink-only, centred); `Axis.NoLine` (read for X only); `hp-xa`
  on every shape path (0 client bytes); Python and Node ports, the
  fixture joining `HPREQUIRE`. Done: `EqualScale`, `X.NoLine` and
  `Shape` with `ShapeLine`, `ShapeCircle`, `ShapeArc` and `ShapeRect`
  (see "Public API", "Output structure", "Layout", "Visual spec" and
  "CSS"), the `shapes_rink`, `shapes_half` and `shapes_axes` goldens,
  `TestEqualScale` (2-decimal `kx == ky` from `data-hp-plot`,
  `data-hp-x` and `data-hp-y` in both branches) and
  `TestEqualScaleFloor` (the 1 px floor, see "Layout"), the shape tests
  and `ExampleShape`, `FuzzRender` (opt bit 25), and the
  `annotations-shape` fixture (spec.md §3.3 "Shapes", additive within
  spec 1; no new validator check: the existing ones cover `g.hp-annot`
  and every `hp-xa`); the `shot-map` recipe with its `rink.css`
  (accents chosen for 3:1 against the surface in both themes, inside
  `@media (forced-colors: none)`, with a contrast test); the Python and
  Node ports (the fixture joins `HPREQUIRE`); a browser test of the
  forced-colours case (`examples.browser.mjs`); the examples index; the
  gallery card "Shapes at equal scale" (a room's plan) and the variants
  annotations card of the same name (a basketball half court). The
  ports' `equalScale` and `x.noLine` are tested by their own unit
  tests, not through fixture inputs: no fixture sets them, since
  neither adds markup a client reads (one moves the plot box, the
  other drops a line). Known gaps: under `hp-w`-only autosizing
  the height stays fixed, so an equal-scale plot letterboxes (deriving
  `Height` from the aspect is Phase 3); shapes have no ids, so a live
  chart whose shapes change from frame to frame morphs them by
  position; a Y pass that settles on narrower Y labels keeps the wider
  left margin of an earlier pass. Phase 2 (the binned heatmap: `Cells`,
  the sequential ramp, `g.hp-overlay`, ADR 0008) comes after.
- **Chart class: done**, released in v0.9.1. `Chart.Class`, author classes on
  the root `<svg>` after `hp` and `hp-anim` (see "Public API" and
  "Output structure"). Requested by Puckdelta, which renders each chart
  twice (640 wide, and 366 wide with ids ending `-n`) and shows one at
  a 720 px breakpoint from CSS; approved by the maintainer.
  Its example names, `hp-w` and `hp-n`, are reserved (spec.md §3.3,
  §9.1), and `Chart.Class` rejects them as a mark's `Class` does, so the
  page names them otherwise (`wide`, `narrow`). Additive in spec 1: in
  spec.md §3.2 a clause in the `class` row (the root MAY carry author
  classes after the `hp-*` ones, under §3.3's rules) and a short
  paragraph under the table (what they are for, and that the client
  reads the root's classes as tokens), and the root in Appendix C's
  author-classes row. Neither
  `checkSpec` nor `hpcheck` changed: both test the root's classes as
  tokens (`hp` present), so extra classes pass, and neither can tell a
  server's `hp-*` class from a reserved author one. No client change:
  `hx-plot.js` matches `svg.hp` and reads `hp-anim` among the words of
  `class`; nothing in it or its companions compares the root's whole
  `class` or `className`. Go-only, with no fixture: the client reads
  nothing from these classes, so the Python and Node examples don't take
  them (as with `Dot.Radius`). With `Class` empty every golden, preview
  and conformance reference is unchanged byte for byte. Tests:
  `TestChartClass` (empty, blank, one, several, with `Animate`,
  standalone, invalid and reserved names, `checkSpec` on each),
  `ExampleChart_class`, and `FuzzRender`'s classed render, which now
  sets the chart's `Class` too.
- **Shot map, Phase 2 (binned heatmap): done**, released in v0.10.0, as
  ADR 0008 decided (D6 to D14 accepted as recommended; hover is mode `xy`
  at cell centres, a chart of cells and dots is for display, all
  additive in spec 1). Done: `Palette.Sequential` with the `--hp-seq-N`
  tokens and `.hp-q1` … `.hp-q7` rules (`TestRampTokens`,
  `TestRampFallsBackByStep`, `TestCellRules`), `Cells` (see "Public
  API", "Output structure", "Visual spec" and "CSS"), the helpers
  `BinXY`, `Ratio` and `NiceThresholds`, `Shape.Over` and
  `g.hp-overlay` (with `checkSpec` and hpcheck checks of its place, clip
  and children, and both validators' no-transform lists), the
  `cells_rink` (preview) and `cells_axes` goldens, the cells tests and
  `ExampleCells`, `ExampleBinXY`, `ExampleRatio` and
  `ExampleNiceThresholds`, `FuzzRender` cases (flags bit 16 for
  `Over`; opt bit 25 with flags bit 128 and `flags/3%7 == 3` for
  `Cells`), the `cells-xy` fixture (Go reference, client
  expectations), the Python and Node ports (a `cells` mark and a shape's
  `over` in each renderer; `cells-xy` in `HPREQUIRE` and
  `fixtureRequire`), the shot-map recipe's heat map and display-only
  overlay, the gallery's `room-heat` and the variants' court heat card,
  and the focus ring's halo with its browser measurement (`cellFocus`;
  see "CSS"). Known
  gaps: a cell's y cannot be selected in spec 1 (a select on a cell
  sends its centre x and no `hp-series`; an additive `hp-y` is W9's
  plan); cells larger than the 12 px hit radius are reached at their
  corners by their native titles only; the focus ring's halo needs CSS
  filters on SVG elements (Chrome measured; a browser without them shows
  the bare ring, nearly invisible on the darkest steps); a keyboard
  reader kept across a live update by the row key `k`, the centre x,
  may move to another cell of the same column; the cells' headings put
  an en dash next to a minus sign on negative ranges (`−5–0`);
  and `Render` does not enforce that the `Cells` comes before the dots
  (the godoc asks for it).
- **Puckdelta's tick and dot labels, PR 1: done**, released in v0.11.0.
  Puckdelta's asks #2 to #5, designed in a spike (2026-12-10) whose
  recommended decisions D1 to D10 the maintainer accepted, in three pull
  requests. PR 1: `Axis.CategoryFormat` (#4, D9: computed once in
  build, `""` draws no label, everything but the tick keeps the
  category) and `Axis.KeepTick` (#4, D8, with D4's rule for kept labels
  that collide, since superseded by request #7's), see "Public API", "Output structure" and "Layout"; dot
  labels that keep off rule labels (#3, D6, always on, a fix) and try
  the four diagonals below-first (D5, always on), see "Visual spec"; and
  `Line.PointRadius` (#5), which takes `Dot.Radius`'s path, so a set
  radius also moves the direct label and widens the clip (see "Layout").
  Go-only and off the wire: no new markup (tick text and dot-label
  placement are presentation, and the spec asserts neither), so spec 1
  stands with no spec text, fixture, port or client change, and the
  Python and Node examples take none of it. With the three fields unset
  no byte changes: every golden, preview and conformance reference is
  unchanged apart from the diagonals below, `KeepTick` is byte-identical
  where it keeps nothing or every label fits
  (`TestKeepTickUnusedIsIdentical`), and `TestDotRadiusDefault` sets
  `PointRadius` 4 on every golden with identical output. The rule-label obstacles move
  no committed file. The diagonals add two labels to
  `scatter_labels.svg` and its preview ("hyperplot" below-right,
  "petite" above-left) and one to the gallery export ("catalog"), and
  move no other label; the variants export, the charttypes and recipe
  previews and the fixtures are unchanged. Two
  `TestDotLabelsStayInPlotAndOffDots` cases ("left edge", "boxed in")
  now place a diagonal label, and two new ones block all eight
  positions. On the narrow twin (366 wide, Tick 12, with the spike's
  assumed shot types), shortening "Backhand" and "Deflection" is not
  enough: "Bkhd" and "Tip-in" still collide by about 0.7 px, so
  "Tip-in" must shorten too (`ExampleAxis_categoryFormat`). Tests:
  `ticks_test.go` (the key kept outside `g.hp-axis-x` and in the table
  for bars, waterfalls, boxes and band candles; one call per category
  in order; blank, shared, invalid and truncated labels with the spec
  checks; kept period ends at 366 and 640, keeps at the axis ends,
  colliding keeps, a blank kept band; `thinKeep` cases and its work
  bound), `labels_test.go` (`TestDotLabelsAvoidRuleLabels` with `RuleX`,
  `RuleY`, `SpanY` and `SpanX` at the narrow twin's sizes, each first
  checking that the label's first choice would cover a rule label;
  `TestDotLabelDiagonals`), `PointRadius` rows in `radius_test.go`,
  `ExampleAxis_categoryFormat`, `ExampleAxis_keepTick`,
  `ExampleLine_pointRadius` and `FuzzRender` (opt bit 24). Known gap:
  "Trocheck P3 0:49" (a dot label Puckdelta saw dropped beside the `P2`
  and `P3` rule labels) is tested on synthetic data only. (`FuzzRender`
  sets `CategoryFormat` and `KeepTick` since PR 2, and Puckdelta has
  since sent its real categories and presets.)
- **Puckdelta's labels, PR 2: done**, released in v0.12.0: wrapped and staggered
  band tick labels (#2), `Axis.WrapLabels bool` (D3: wrapping and
  staggering together). A band label wider than its step less the gap
  splits once, after a space or an en dash (D2: not a hyphen), into two
  lines, and where that is not enough the bands alternate between two
  rows (staggering), tried before truncation; a second row is reserved
  whenever it is set on a visible band X axis (D1), so the plot does not
  move with the data. See "Public API", "Output structure" and "Layout".
  Wrapped labels are `tspan` lines in one `text.hp-tick`: additive in
  spec 1, with a §3.3 paragraph and no fixture (D10: other servers need
  not wrap, and fixtures never assert tick text); Go-only, so the
  Python and Node examples and the client are unchanged (the client
  reads a tick's `x` only, in a slide, which band axes never do). Unset,
  no byte changes: every golden, preview and conformance reference is
  unchanged, and set on Y, a time or numeric X or a hidden X it changes
  no golden either. Built on Puckdelta's real data (its shot types
  Wrist, Snap, Slap, Backhand, Tip-in, Deflected, Wrap-around and Poke,
  its shot distances, and its 640 × 280 Tick 16 and 366 × 220 Tick 12
  presets): at 366 all eight shot types show whole, staggered, where
  four did; at 640 "Backhand", "Deflected" and "Wrap-around" are no
  longer truncated; the distance labels fit whole at 640 and wrap after
  the en dash where they crowd. Tests: `wrap_test.go` (the cascade on
  those presets, with `CategoryFormat`, a blank band, `KeepTick` in the
  thinned fallback and truncation; each row's gap and bounds; the
  symptoms without the option; the reserved row and a plot that does
  not move with the categories; the `tspan` markup; concurrent renders;
  `splitLabel`'s breaks, its ties at sizes 4 to 96, and its linear cost), goldens `band_stagger.svg` and
  `band_wrap.svg`, `ExampleAxis_wrapLabels`, and `FuzzRender` (opt bits
  10, 12 and 14 set `WrapLabels`, a `CategoryFormat` that blanks bands
  and adds breaks, and a `KeepTick`; spaced labels must clear each other
  on each row). Known gap: Puckdelta's hyphenated "Tip-in" and
  "Wrap-around" never wrap (D2), so a chart of them staggers; a
  `CategoryFormat` that returns "Wrap around" wraps it. Also: wrapping and
  staggering are not combined, so multi-word labels that need both (six
  NHL team names at 366 px) fall through to truncation, as without the
  option; and the 160 px label cap still applies to whole and staggered
  labels, so a one-line label over 160 px is cut even where wrapping it
  would fit.
- **Puckdelta's labels, PR 3: done**, released in v0.12.0. Three dot-label
  changes, all Go-only placement with no new markup, so spec 1 stands
  with no spec text, fixture, port or client change (see "Visual spec",
  Dot labels):
  - End dots and a `Line`'s `Points` dots are obstacles, always on, a
    fix (Puckdelta's request #6, which folded the old "Better dot-label
    placement" end-dot gap into this PR). It moves one committed label:
    `dot_radius.svg`'s "OT" goes from left of its dot, where it covered
    the Shots line's end dot, to below-left (a diagonal; the spike
    predicted a drop, before PR 1 added the diagonals).
  - Far rings, always on: the eight positions at twice and three times
    the offset, in a second pass for the labels the near ring drops, and
    only where the label's own dot is the nearest dot (no leader line).
    They move no committed file: every golden, preview, conformance
    reference and the gallery, variants and recipe exports are unchanged.
    Five coincident labeled points now draw five labels
    (`TestDotLabelsAvoidCollisions`). On Puckdelta's OBS strip (640 ×
    168) "Marchand P3 14:48" is kept, below-left at three times the
    offset and clear of the P3 rule label, with no other label moved
    (dropped again since, as that spot is across the P3 rule: see
    Puckdelta's v0.12.0 report below); on the 480 × 160 golden,
    Marchand's and Reinhart's free far spots are all nearer McDavid's or
    Marchand's dot, so both stay dropped (`TestDotLabelsPuckdeltaFlow`).
  - `Dot.LabelsAvoidLines bool` (#3, D7), opt-in: soft priority as a
    relocation pass, so it never drops or adds a label. Its lines include
    `RuleX` and `RuleY` lines beside D7's series lines and area edges,
    because Puckdelta's crossings in its minimal repro are the period
    rules. On the narrow twin (366 × 220) two labels move off the
    rules, "Keller P1 10:11" and "Keller P2 3:03", and five have no
    position that is free, clear of the lines and, in a far ring,
    nearest their own dot, so they stay across one: "Lowry P1 15:55",
    "Barron P2 15:44", "Iafallo P3 13:38", "Trocheck P3 0:49" (4 px left
    of the OT rule, its label 1.9 px too wide for the room left of it
    before the P3 rule) and "Lowry P2 16:08" (20 px right of the P2 rule,
    its label and gap 87.7 px against the 82 px before the P3 rule, so no
    near position fits). "Lowry P2 16:08" and "Barron P2 15:44" each have
    a free, line-clear spot above-left in the third ring, but it is
    refused because "Trocheck P1 1:05"'s dot is nearer it (for Lowry's,
    Barron's dot is too). New
    golden `dot_labels_avoid_lines.svg` with a preview, whose six labels
    all clear the lines (four in the golden and two in the preview since
    the fix for Puckdelta's v0.12.0 report below).

  Tests: `labelobst_test.go` (end dots, `EndRadius` and `Points` dots as
  obstacles; Puckdelta's request #6, checking that the below-right spot
  covers the end dot and the near ring's four sides are taken; the far
  rings' order and offsets; the nearest-dot rule; far rings moving no
  near-ring label on Puckdelta's charts, the `scatter_labels` golden and
  random scatters; the flow charts; `LabelsAvoidLines` on the golden's
  flow, the narrow twin, a monotone line, an area edge and a `RuleY`,
  checking that labels left across a line have no clear free position;
  the segment test and the segment grid against testing every segment),
  `TestDotLabelPlacementWork` with four 1,000-point lines,
  `ExampleDot_labelsAvoidLines`, and `FuzzRender`, which renders every
  input with labeled dots again with `LabelsAvoidLines` set (well-formed,
  spec checks, as many dot labels). A benchmark of 50,000 labeled
  dots, since replaced by `BenchmarkDotLabels500` (none
  of its 16,000 dropped labels fits a far ring), went from about 131 to
  162 ms per render, 182 to 195 MB, and 1.77 to 1.89 million
  allocations (the dots-only grid). Known gaps: Puckdelta's real flow
  data was not tried, only its minimal repros; and a far label is
  placed by the nearest-dot rule alone, with no leader line.
- **Puckdelta's request #7, kept tick labels that collide: fixed**,
  released in v0.12.0. `X.KeepTick`'s godoc promised that kept labels drop only
  where they collide with each other, but `thinKeep` thinned the whole
  kept set every k-th from the first as soon as one pair collided, so
  on Puckdelta's lead chart (kept "P1", "P2", "P3", "OT"; only "P3" and
  "OT" collide) "P2" dropped too, and the first of a pair always won.
  Now `keepClear` resolves kept labels pairwise, the later winning (the
  owner's decision: "OT" over "P3", "End P3" over "End P2"; no priority
  hook): from the last to the first, each is drawn if it clears the last
  one drawn, so a kept label that collides with no other is always drawn
  and the cost is one comparison per kept label (see "Layout"). The
  truncate-or-thin trial in `xTickLabels` now uses `rowsClear` instead of
  `thin`, the same fit test `wrapLabels` uses: a change of wording, not
  of output, as only "does every label fit" was ever asked and `thin`
  and `thinKeep` agree on it. Go-only, off the wire, spec 1 unchanged.
  With `KeepTick` unset no byte changes; with it set, only charts whose
  kept labels collide change, and no committed golden, preview, export
  or fixture sets it. Tests: `TestKeepClear` (no collisions, one pair,
  first and last pairs, chains, all colliding), `TestKeepClearRule`
  (random mixed widths against every pair), `TestKeepTickPuckdelta`,
  `TestKeepTickTruncateTrial`, a `TestWrapLabels` case with colliding
  keeps in the thinned fallback, and `TestKeepTick` and `TestThinKeep`
  cases that encoded the first winning (all labels kept now draws from
  the last, not as with `KeepTick` nil). Known gap, found on the way and
  not new: on a narrow chart a band label nearly as wide as the chart
  (a 158 px name on a 160 px chart) is drawn past the chart's edge,
  kept or not, as anchoring it at either end cannot fit it.
- **Puckdelta's v0.12.0 report, far dot labels: findings 1 and 4
  fixed**, released in v0.12.1. Puckdelta tried v0.12.0 on its real flow data
  and reported five findings on dot labels. Two were far labels that
  read as another goal's, and are fixed: a far position (rings 2 and 3,
  in the pass for dropped labels and in `LabelsAvoidLines`' pass alike)
  now needs no `RuleX` or `RuleY` line across it from its dot (finding
  1: "Marchand P3 14:48" across the P3 rule on the 640 × 168 strip) and
  its own dot nearer it than every other dot by 4 px or a quarter of
  its own distance, whichever is more, not just strictly nearer
  (finding 4: "Trocheck P1 1:05" 40.0 px from its dot and 41.9 px from
  Keller's). See "Visual spec", Dot labels. Go-only placement, off the
  wire: spec 1 stands, with no spec text, fixture, client or port
  change. The near ring's pass is not touched, so every label it places
  is placed where it was (`TestDotLabelFarRingsMoveNoLabel`; in a sweep
  of 4,000 random charts all 57,656 matched main). A refused far
  position leaves the label to the next one that passes, or to be
  dropped, or, under `LabelsAvoidLines`, where it was. As labels are
  placed greedily, the room that leaves can change later labels, so the
  fix is not strictly a removal: in the sweep it let 7 labels dropped
  on main take a far spot that passes both tests, and under
  `LabelsAvoidLines` 51 labels the near ring placed ended elsewhere and
  4 were dropped, all cascades from a refused far spot. The margin also
  closes a tie hole in v0.12.0's `boxGrid.nearest`: its bounding-box
  prefilter grew the label's box by exactly d, the own dot's distance,
  so float rounding could skip a dot at exactly d and place a far label
  tied between two dots (39 to 44 in the sweep); it now grows the box
  by at least 4 px more, so a dot that near is always compared.
  Committed outputs: only `dot_labels_avoid_lines.svg` and its preview
  change. In the golden "Guenther 2–1" goes from above at twice the
  offset (13.4 px from its dot, 14.7 px from "Connor 2–2"'s) back to
  left of its dot, and "Connor 2–2" from below-right at three times
  (across the P3 rule) back to right of its dot, both across a line
  again. In the preview (the standalone render, a shorter plot)
  "Guenther 2–1" (25.6 against 29.0 px), "Scheifele 1–1" (18.2 against
  20.3 px) and "Connor 2–2" (across the P3 rule) return to the near
  ring, to the positions they had without the option, so there the
  option moves no label. Every other golden, preview, conformance
  reference and the gallery, variants and recipe exports are unchanged
  (the exports diffed before and after). On Puckdelta's repros: the OBS
  strip drops Marchand again, with or without `LabelsAvoidLines`; the
  480 × 160 golden, the narrow twin and the wide chart are unchanged;
  the minimal repro at 640 × 168 with r 4 dots no longer moves
  "Trocheck P1 1:05" (19.8 against 21.4 px) and drops "Barron P2 15:44"
  (its spot above at three times is across the P2 rule).
  The benchmark of 50,000 labeled dots is unchanged (same bytes and
  allocations, time within noise; none of its labels reaches the new
  tests). Tests: `TestDotLabelFarRingsNearestDot` (a lone dot nearer,
  farther by less than the margin, farther by more),
  `TestDotLabelFarRingsRules` (`RuleY` and `RuleX` lines between the
  spot and the dot, through the spot, beyond it, through the dot and
  2.5 px off it, with the near ring unmoved), `TestRuleLinesAcross`,
  Marchand's v0.12.0 spot in `TestDotLabelsPuckdeltaFlow` (free and
  clearly nearest, refused for the rule alone), and
  `TestDotLabelsAvoidLines`, whose check that a label left across a
  line has no allowed position, and a new check of
  every far label, test both rules by brute force over every rule and
  dot; its golden case also checks that the option still moves "Ehlers
  3–3" to a far spot (twice the offset, below) that passes both. Still
  open from the same report: (2) on the real narrow final
  `LabelsAvoidLines` moves only "Keller P2 3:03", and "Keller P1 10:11"
  stays across the P2 rule, having no allowed spot clear of the lines;
  (3) at Puckdelta's site sizes the far rings rescue no dropped label
  (two of ten on the narrow final, two of seven on game 2024030415),
  which the nearest-dot rule, now stricter, may keep doing for
  clustered goals; (5), not new, the near ring has no nearest-dot test,
  so a near label can sit nearer another dot than its own ("Lowry P2
  16:08", 12.7 px from its dot and 12.5 px from "Barron P2 15:44"'s).
- **Puckdelta's request #8, drawn dot-label text apart from `Labels`:
  done**, released in v0.13.0. Puckdelta's MCP game card loads no hx-plot.js,
  so the native `<title>` is its only tooltip, and wants the scorer's
  name drawn ("Keller") with the full key ("Keller P2 3:03") everywhere
  else. `Dot.LabelFormat func(i int, label string) string`, as
  Puckdelta asked, mirrors `X.CategoryFormat`: computed once in build
  through `validText`, `""` draws no label, everything but the drawn
  label keeps `Labels`, and the drawn text is what placement measures
  (see "Visual spec", Dot labels). Decisions: it is called only for
  labels that are not `""`, so it cannot label an unlabelled point and
  does nothing without `Labels` (no error, as `CategoryFormat` does
  nothing on a non-band axis); it is on `Dot` only, the one mark with
  point labels (bubbles are `Dot`s; `Line` has no `Labels`, and
  `RuleX` and `SpanX` labels are annotation labels, placed and
  truncated by their own rules); it gets the point's index as well as its
  label, so a page can draw from its own data; and it is not recovered
  from, as `CategoryFormat` is not. Go-only and off the wire: the spec
  says nothing of a dot label's text (§3.3 lists the class; the
  `scatter-xy` fixture's dot-label check is a SHOULD on its own input),
  no other element or attribute depends on it, and the client reads
  only a dot label's `x` (to slide it, §6.8.3), so spec 1 stands with
  no spec text, fixture, client or port change. Unset, no byte
  changes: every golden, preview and conformance reference is
  unchanged, and an identity function changes no byte
  (`TestDotLabelFormatIdentity`). Tests: `labelformat_test.go` (the
  equivalence and keep-the-label checks on scatters, a narrow scatter,
  a step line with rules with and without `LabelsAvoidLines`, bubbles
  and two Dots on categories; blank, shared, invalid UTF-8 and markup
  text; calls in order, once per render and per `Table`, none for an
  invalid chart, `Labels` not written; more labels placed on a card;
  concurrent renders), `ExampleDot_labelFormat`, and `FuzzRender`,
  which renders every input with labeled dots again with a
  `LabelFormat` that blanks, cuts mid-rune, and adds invalid UTF-8 and
  markup, and checks the output against the plain render, the table
  and a render of the formatted text as `Labels`. It also eases (3)
  of Puckdelta's v0.12.0 report above where short text is acceptable:
  shorter labels fit where long ones were dropped or truncated. No
  golden: it adds no markup, and the equivalence test covers placement.
- **Puckdelta's request, a Dot's value text apart from `Y.Format`:
  done**, released in v0.14.0. Goal markers drawn on a shot-flow
  line sit at the flow's y, a position rather than a value, so their
  tooltips, titles and table cells read a meaningless number.
  `Dot.ValueFormat func(i int, v float64) string`, modelled on
  `LabelFormat`, sets the value text per plotted point, and `""` shows
  none (see "Output structure", hover metadata, for every channel).
  Decisions: `""` is an empty value, not `"–"`, because nothing is
  missing (the point is plotted and its label still reads), and "no
  data" would be read aloud; on a bubble it formats the y part only and
  `""` drops that part by the parts rule, since the size is still a
  value worth reading; repeated points at one x join only their values
  that are not `""`; other marks have no such field (their y is a
  value); the description and the axes keep `Y.Format`. On the wire
  this is one additive sentence in spec §3.5 (a value MAY be `""`), with
  matching notes in §3.7, §3.8 and §6.5, so spec 1 stands: version-1
  clients already show an empty value as nothing and announce the name
  alone (`announcement` drops an empty value; `client/dom.test.mjs`
  and `hx-plot.test.mjs` now pin it), and both checkers already read an
  empty cell as an empty part. No client code, existing fixture, golden,
  preview or export changed; the `markers-time` fixture (in the
  `OmitMissing` entry below) pins the empty value on the wire. Tests: `valueformat_test.go` (a scatter, a Dot over
  an Area with repeated points, bubbles beside a plain dot, repeated
  bubbles, identity on the LabelFormat charts with the description
  unchanged, invalid UTF-8 and markup, calls once per plotted point per
  render and per `Table` with none for missing x, y or size or an
  invalid chart, concurrent renders; each with `checkSpec` on the
  chart and its own table), `ExampleDot_valueFormat`, and `FuzzRender`
  (an identity `ValueFormat` changes no byte when `Y.Unit` is valid
  UTF-8; one that blanks, cuts
  mid-rune and adds invalid UTF-8 and markup stays within the spec,
  table included). An empty `.hp-tip-v` took part in the tooltip row's
  flex `gap`, so the name sat 6 px further from the key than in other
  rows; the stylesheet now hides it (`.hp-tip-v:empty{display:none}`,
  added with `Dot.OmitMissing` below), which changed only that rule in
  `client/hx-plot.css` and in every golden and preview that embeds the
  stylesheet.
- **Puckdelta's request, sparse markers left out of tooltip rows:
  done**, released in v0.14.0. Their momentum chart, an Area with
  two sparse goal-marker Dot series (`Labels`, `LabelFormat` and
  `ValueFormat` returning `""`), hovers in mode `x`, where every row
  listed every series, so most rows read "UTA goals –" and "WPG goals
  –". `Dot.OmitMissing bool` leaves the series out of a row of modes
  `x` and `band` where it has no plotted point (see "Output structure",
  hover metadata). Decisions: a field on `Dot` alone, since the request
  is about markers and the other marks are the series a row exists for
  (with them in every row, a row is never empty); the table keeps the
  series' column and its missing cells, as it is the complete record and
  §3.8 pins one column per series, and native titles, the legend and the
  description are per point or per series, so unchanged; mode `xy` is
  untouched. On the wire, spec §3.5's "every row lists every series, in
  series order" becomes a MAY: a server may leave out a series with no
  point at the row's x, the rest keep series order, a row may then have
  no entries, and clients MUST identify an entry by its slot and name,
  never its position; §3.8 says a series left out has the missing form
  in its table cell, and §6.5 that it is not read. Spec 1 stands
  (§2.3): the reference client, and any client that iterates a row's
  entries and keys colour by slot, reads such a row unchanged (the
  reference iterates `v`, keys colour by slot, reads each entry's own
  name and value, and shows a row with no entries as its heading); a
  client that paired entries with series by position, which the old
  text allowed but never asked for, would misread one, so only charts
  that set `OmitMissing` send such rows; every row that listed every series is
  still valid, so other servers and the existing conformance fixtures are
  unaffected, and the Python and Node servers keep listing every
  series. Keeping spec 1 rests on that reading of §2.3: only a client
  relying on what the old text never asked for misreads such a row. Both checkers changed together: a row of modes `x` and `band`
  lists at most one entry per series, no slot twice, the slots in the
  same order in every row, and its table row lines up with it once the
  missing form is put back for each series left out
  (`TestSpecCheckOmittedEntries`, `OmitTest` in `test_hpcheck.py`). No
  client code changed. A new fixture, `markers-time`, pins both forms
  on the wire (spec/conformance/README.md): a line beside a marker Dot
  with the input fields `omitMissing` and `valueTexts` (the Go runner
  maps them to `OmitMissing` and a `ValueFormat` returning each text),
  two short rows and an empty value; a `tips` `entries` assertion
  (new, in `checkTipsAssert` and hpcheck's `_check_tips_assert`) that is
  a `should`, as both forms are MAYs; and client expectations for the
  tooltip and a new `keyboard` expectation (the status region's
  reading). The Python and Node example servers skip it (their readers
  reject the two fields), so it is not in `HPREQUIRE`. With it, the stylesheet gained
  `.hp-tip-v:empty{display:none}`, closing the cosmetic gap the
  `ValueFormat` entry above found (the goal entries' empty values had
  pushed their names 6 px from the key); the 55 goldens and previews
  that embed the stylesheet changed by that rule alone, and nothing
  else in them. Tests:
  `omitmissing_test.go` (every golden chart with `false` and `true`, the
  goal flow, a Dot without it beside one with it and points that are not
  plotted, a Dot over bars, a chart of only dots; each with `checkSpec`
  on the chart and its own table), `ExampleDot_omitMissing`, a client
  test of rows with fewer entries than series and none at all, and
  `FuzzRender` (`false` changes no byte; `true` on the Dots `shape`
  picks changes only the tooltip payload, as the golden test checks).
- **Puckdelta's request, goal markers over the zero rule: done**,
  released in v0.15.0. Their momentum chart marks goals with a
  `Dot` at y 0, where it also draws `RuleY{Y: 0}` and the x axis line (a
  3 px zero rule in their CSS); `g.hp-marks` came before the axes and
  `g.hp-rules`, so the rule painted across every goal dot, while end
  dots, in `g.hp-labels`, sat above it. `Dot.Above` draws the series in
  `g.hp-marks.hp-above`, after the axes and rules and before
  `g.hp-labels` (see "Output structure", "Series over the axes and
  rules"). On the wire it is an addition within spec 1 (spec.md §2.3):
  §3.3 gains the group, its order, its MUST row and a paragraph, §3.5
  says that series order is not always the groups' document order, and
  Appendix C gains `hp-above`. A version-1 client finds series groups
  wherever they are (§6.5, §6.6, §6.8.3), so it reads, hovers, selects
  and slides them; a client that moved only the first `g.hp-marks` would
  leave the dots in place until a slide ends, a cosmetic difference. A
  new fixture, `above-time`, pins it: the slide fixture's frames with a
  Dot listed first, at y 0 on the axis line (the group's assertions are
  `should`, as the group is a MAY; the tips names pin series order; the
  client's anchored count includes the dots above). The fixture schema
  has no `RuleY`, so the golden covers the rule. The Python and Node
  example servers skip the fixture (their readers reject `above`), so it
  is not in `HPREQUIRE`. No client code, stylesheet, golden, preview or
  export changed apart from the new golden and its preview.
  `client/browser/above.browser.mjs` checks it in Chrome under htmx
  4.0.2: the pointer finds a dot above at its centre where, in
  `g.hp-marks`, the axis line takes it; and when the id-less
  `g.hp-rules` appears and goes beside the group (a `RuleY` entering and
  leaving the y domain), the morph keeps the series in
  `g.hp-marks.hp-above` and its dots as the same elements (the group
  matched by id, its dots by position). Known limit: above dots cover a
  `RuleY`'s label and, within the clip's overhang, tick labels where
  they reach them.
- **`Above` for other marks.** Only `Dot` has it; bars, lines or areas
  drawn over the axes would need their own design (an area over the
  axis line, a bar over a rule's label).
- **Puckdelta's request, rink filters and event drill-down: released
  in v0.16.0.** Their rink visualizer draws about
  290 located events per game as Dots over the shot-map recipe's rink,
  with filters for team, kind, period and player, and drills into one
  event on select. `Dot.Classes` puts author classes on single points
  (circle and label), so a filter is the page's own CSS; `Dot.Keys` gives
  each point a key of the author's, written as `data-hp-key` and, in mode
  `xy`, as the row's `p`, which the client sends as `hp-key` and
  `hx.Selected` reads as `Selection.Key`, so a select names one event
  among several at one x (see "Output structure", "Point classes and
  keys"). On the wire it is an addition within spec 1 (spec.md §2.3):
  §3.3 lets a point carry author classes and `data-hp-key`, §3.5 adds the
  optional row field `p` (mode `xy` only; a server MUST NOT write it in
  modes `x` and `band`), §5.1, §5.2, §6.6, §6.7, §6.9 and §9.1 add
  `hp-key` and the detail's `key` (absent when the row has none), and
  Appendix C lists point classes. A version-1 client ignores `p` and
  selects as before. A new fixture, `dot-keys-xy`, pins it (its class,
  key and `p` assertions are `should`s; `params.json` gains three client
  and three server cases); the Python example skips it (its
  reader rejects `classes` and `keys`), so it is not in `HPREQUIRE`; the
  Node example draws it since 2026-12-24 (`HPREQUIRE_NODE`).
  `checkSpec` and hpcheck check that `p` is a string and appears only in
  mode `xy`; the fixtures' `tips` assertion gains `p`. With `Classes`
  and `Keys` nil, output is byte-identical; the one new golden is
  `dot_keys`. Keys in modes `x` and `band` went on the circles only: a
  row there is an x value that may hold several points, so it has no
  single key to send (v0.18.0 put them in the row's entries, one per
  series, instead; see "Entry keys"). The client half: the select detail's `key` and `hp-key`,
  and hidden points, which the pointer, the keyboard, the announcement
  and select pass over (spec.md §6.5; see "Client extension", Tooltips),
  all in the core within its budget (see "Size budget", v0.16.0).
- **Hidden points by element in modes x and band.** The client hides a
  row's entries there by series group only, so a Dot with `Classes` in a
  line or bar chart (mode x or band) loses its circle to the page's CSS
  but is still read in its row. Doing better needs a per-x map from
  entries to elements, and bytes the core budget has few of; open. Since
  v0.18.0 the same holds for entry keys: such a dot's entry keeps its
  key, which still counts in the select's key rule (spec.md §6.6 says
  so). With `hx-plot-marks.js` (v0.19.0) such a dot is no keyed dot: the
  pointer passes over it and a click where it is drawn sends no key; its
  entry still reads in the row and still counts for Enter.
- **A series-level key** (deferred at v0.18.0). A `Line.Key` (and
  `Area`, `Bar`, …) naming the whole series, written as a `seriesKey`
  on the group or in the payload and sent as `hp-series-key`, so a
  click on a line names its record without a key per point. Needs spec
  text (§3.3, §3.5, §5.1) and a version decision; not started.
- **Keyboard series stepping within a row.** In modes `x` and `band`
  Enter selects with an empty `series`, so a row with two or more keyed
  entries sends no `hp-key` from the keyboard, while a click on a bar or
  dot does. Keyboard parity would step through a row's series (Up and
  Down, say) and select the one stepped to; it needs announcement text,
  a spec rule (§6.5, §6.6) and core bytes; open. Since v0.19.0 the
  pointer can name a dot in such a row with `hx-plot-marks.js`, and
  `data-hp-active` shows when Enter would send a key (it marks a dot only
  for a row with one keyed entry); a companion is the likely home for
  the stepping too.
- **Enter uses the active mark** (open, v0.19.0). With
  `hx-plot-marks.js`, a pointer that chose a dot and then Enter (the
  chart focused) selects the row by the keyboard rule, which in a row
  with two keyed entries sends no key, though the pointer's dot is
  marked. Making Enter (and a `detail` 0 click) take the marked dot would
  match what the reader sees; it needs a spec rule (§6.6) and a decision
  on which of pointer and keyboard state wins.
- **The hold gives way to a keyed dot** (open, v0.19.0). The tooltip's
  WCAG 1.4.13 hold keeps the active point while the pointer is in the
  tooltip's box, so a reader who rested on a point and then moves onto a
  keyed dot that the tooltip covers sees the old point until they leave
  the box, though a click there selects the dot under it. Letting a keyed
  dot within reach end the hold (with the companion) would fix that; it
  needs the hit test inside `toward`, and core bytes.
- **Browsers without `:is()`** (v0.19.0). `host()` now uses
  `closest(':is(dialog[open],:popover-open)')`, which throws where `:is()`
  is unknown (Chrome 85 to 87, which run the script's ES2021); before, a
  `try` fell back to `<body>`. Accepted for size; reopen if such a
  browser matters.
- **Table links for entry keys.** `Table` links a row's point with
  `hp-key` only for mode `xy` points (spec.md §5.5); bars, waterfall
  steps and dots in modes `x` and `band` keep their table output
  unchanged at v0.18.0, though their keys now reach the select. Extending
  the links needs a §5.5 rule for cells that stand for several keyed
  entries; open.
- **Client key in mode xy.** The client's key rule
  (`row.p || the one keyed entry`) would also take a point key a
  non-conforming server wrote in mode `xy` without `p`; conforming
  servers never do (§3.5 forbids it), and guarding it costs core bytes.
- **terser versions.** `build.mjs` runs `npx --yes terser@5.36.0`, the
  exact devDependency, but `client/package-lock.json` resolves 5.51.4,
  so `npm run size` can measure with either, depending on what `npm ci`
  and npx's cache hold (the author-classes row of "Size budget" says
  5.51.4). The v0.18.0 figures were measured with `npm run size` and
  cross-checked with terser 5.36.0 directly. Making the lock file and
  `build.mjs` agree is open; the tooling is unchanged.
- **Core budget headroom.** Raised to 22,528 and 9,728 on 2026-12-23
  for dot symbols, W5, W9 and W10 together (see "Size budget"). With dot
  symbols, W5, W6, W9 and W10 the core measures 22,304 bytes minified and
  9,448 gzipped, 224 and 280 under it; the marks companion
  has 315 and 53 left, the tween companion 192 and 1.
- **Keyed dot ids.** Dots have no ids, so a morph matches them by
  position within their series group: when a filter on the server drops
  one event from a live chart, every later dot of the series morphs into
  its neighbour (a CSS transition then animates the wrong dots). With
  `Dot.Keys` a server could give each keyed dot the id
  `{id}-p-{seriesKey}-{pointKey}`, `{pointKey}` the FNV-1a hash of its
  key with collisions resolved as for categories (spec.md §4.1,
  Appendix A), and leave unkeyed dots without one. Needs spec text
  (§4.1 ids), a fixture and a decision for repeated keys; out of scope for
  v0.16.0.
- **End-dot obstacles can trade a rule crossing for a series-line
  crossing**, a v0.12.0 side effect found in Puckdelta's real data;
  open. Since v0.12.0 every end dot is an obstacle, always on, so a
  label whose spot covers one moves on to the next free spot, which can
  cross a series line where the refused one crossed only a rule. On
  live-pp "Keller P1 10:11" left its right-hand spot, which covered
  WPG's end dot by 2.6 px and crossed the P2 rule, went above, and
  crosses the UTA step line; `LabelsAvoidLines` finds no free spot
  clear of the lines among its 24 positions, so it stays there (compare
  finding 2 of Puckdelta's v0.12.0 report above, the same label on the
  real narrow final). A possible later improvement, not done: when no
  position is clear, take the free one with the fewest series-line
  crossings. It would not change Keller's label.
- **Ring-1 (near) dot labels may sit across a rule line by default**;
  open (Puckdelta's v0.12.1 edge case 4, "ring 1 never gets the rule
  check"). The near ring has neither far-ring test, so a label beside
  its dot can straddle a `RuleX` or `RuleY` line, or sit past it, and
  read as the next period's: "Keller P1 10:11", right of its dot and
  18% to 43% past the P2 rule on Puckdelta's charts, and "Marchand P1
  10:48", 30% to 33% past it on the flow chart. A spike (2026-12-11, 244
  charts: the goldens, 40 Puckdelta charts and 200 random ones) measured
  three default variants. None fixes the named cases cleanly; each
  trades them for a neighbour misread, moving Keller and Marchand
  centred above their dots, level with the next goal's dot and just
  left of it (1.9 px from "Trocheck P1 1:05"'s dot on the narrow final,
  ambiguous on the wide states). Refusing such near positions outright
  leaves no label across a rule but drops 928 labels net (1,033 gross,
  among them Puckdelta's narrow final's five). Preferring the near
  ring's rule-clear positions drops 27 net (86 gross), puts 51 others
  newly across a rule through knock-on moves and costs 32% more grid
  comparisons; cascading to the far rings before a near position across
  a rule drops 44 net (202 gross), puts 62 newly across and costs 40%
  more. Revisiting the default needs a test that a near position other
  than the first reads as its own dot's, such as refusing a box level
  with another dot within a few px of its end; a centre-or-majority
  "across" criterion would not catch Keller or Marchand. Related: (2)
  and (5) of Puckdelta's v0.12.0 report above, and the end-dot entry
  just above. Meanwhile `Dot.LabelsAvoidLines` narrows it for charts
  that opt in (since v0.12.2; see "Visual spec", Dot labels), though Keller
  and Marchand stay across the rule with it too, having no position it
  allows: its
  pass also moves a label that lies across a rule line from its dot, and
  tries every ring, the near one first, with the rule-line test before
  falling back, for a label on a line only, to a near position across a
  rule. On the spike's corpus it moves 9 labels (8 now clear of the
  rules, among them "Trocheck P1 1:05" on the narrow intermission state;
  one knock-on newly across a rule, falling back off a line), puts none
  newly on a series line, changes no committed output and no label
  without the option, and costs 12.8% more grid comparisons; rule-clear
  is a preference there, not a guarantee. `RuleX` and `RuleY` count
  alike, as in the far rings, though a `RuleY` is often a threshold
  where a label straddling it beside its dot is conventional. Tests:
  `TestDotLabelsAvoidLinesRules` (a label above its dot across the rule
  line goes below-left, clear of the rule, where v0.12.1 took
  below-right, past it; a label past a rule, clear of every line, moves
  back to its dot's side; a label on a line past a rule with no position
  clear of both still gets off the line), those three cases and a
  brute-force check (`checkAvoidRules`: a label left or moved across a
  rule had no position clear of the lines and rules, and one moved
  there crossed a line before) in `TestDotLabelsAvoidLines`, the same
  check on 300 random charts (`TestDotLabelsAvoidLinesRandom`), and
  `FuzzRender`, which now compares the labels placed with and without
  the option, text by text, not just their count.
- Classed series beyond 8. With author classes a page could tell more
  than eight series apart by its own colours, but each series still
  needs one of the eight slots (`ErrTooManySeries`), because the hover
  payload's entries and the tooltip keys carry a slot and the client
  finds a series group by `hp-s{slot}`. Lifting it needs a way to name a
  series without a slot in the payload (its series key, say), a spec
  addition, and a decision on what an unslotted series looks like
  without the page's stylesheet.
- The focus ring under `TraceTheme()` on paper is gold: `Theme.CSS()`
  writes `.hp:focus-visible { outline: 2px solid var(--hp-series-1) }`,
  and slot 1 is `#a88d00` in light, while [docs/brand](brand/README.md)
  says focus on light grounds uses ink, not gold. Found by the trace-theme
  recipe; to decide between a per-theme focus color and a clarification
  in the brand doc.
- Horizontal charts and funnels (W6) are done in the Go server and the
  Python and Node examples. Open: turning a waterfall or candles, which are
  errors today.
- Treemaps (W9) are done in the Go server, the client and the Python and
  Node examples. Open: deeper trees and a check in Firefox and Safari (see
  "Status").
- Bullets and gauges (W7) are done in the Go server and the Python and
  Node examples; the client needed nothing. Open: a check in Firefox and
  Safari (see "Status").
- Heatmaps (W10) are done in the Go server, the client and the Python and
  Node examples. Open:
  columns over `Times` in buckets, which would need the payload to say how
  wide one is, and later a slide; and a diverging ramp.
- Radars and units (W8) are done in the Go server and the Python and Node
  examples; the client needed nothing. Open: part icons, for a value
  between two whole ones.
- Dumbbells, slope charts and diverging bars (W11) are done in the Go
  server and the Python and Node examples; the client needed nothing.
  Open: more room for eight end labels at one value in a very low plot;
  and coloring the levels from a diverging ramp, with the heatmap's.
- Log axes (W12: `Axis.Log`, `scale.Log`) are done in the Go server and
  the Python and Node examples. Open: a brush on a log x axis in
  `hx-plot-brush.js`.
- Small multiples (W15: `Align`, `Axis.Categories`, `Chart.MinMargins`) are
  done in the Go server, with a recipe, and in the Python and Node examples
  (`align()`); the client needed nothing. Open: Shift+Arrow between panels,
  which is client work.
- Labeled points: an annotation at one (x, y) with a note, beyond
  `RuleY`, `RuleX`, `SpanX` and `SpanY` (W13, done above). A labeled
  `Dot` covers part of it today.
- A locale option. Labels follow US conventions (12-hour clock, month-first
  dates, Sunday weeks, comma thousands separators); today other locales need
  `Axis.Format`, `Axis.TimeFormat` and `Axis.TimeValueFormat`.
- Stacked areas with separate positive and negative stacks. Areas stack the
  raw signed sum today, and `Area.Base` is ignored when `Chart.Stack` is set.
- Better dot-label placement. Placement is greedy (eight positions in
  each of three rings since PR 3 above, first fit wins), so labels in
  dense scatters are dropped; they stay in the tooltip and the table. A
  global placement (or leader lines for far labels) would keep more.
- Two-line time ticks, after PR 2's band labels (`X.WrapLabels` applies
  to band axes only); the slide reads a time tick's `x`, so a wrapped
  time tick must keep it on its `text`, as spec §3.3 now requires.
- Tighter clipping for fixed domains. The clip rectangle is padded 6 px (more
  for a plain `Dot`, or `Line.Points` dots, larger than r 4:
  `max(6, min(R + 2, 12))`; 1 px with `Bins` and no plain dots; see "Layout") so
  edge dots and round caps are whole, which lets marks outside a fixed domain
  show up to that overhang past the plot. Clipping lines and areas to the exact
  plot (and only dots to the padded one) would remove that.
- Direct labels on very narrow charts. A direct label is never truncated
  below 40 px, while the right margin is capped at a third of the chart,
  so on a chart narrower than about 130 px a long label runs past the
  right edge (found with `Dot.Radius`; an end dot larger than r 4
  already truncates to the cap, see "Layout"). Applying the same cap at
  r 4 would fix it but changes default output, so it needs its own
  golden review.
- `scale.Linear.Nice` ratchets at a tick count of 2, for any mark. Its
  iterative rounding grows the step as it widens the domain, so a plain
  line over −83.4 to 413.4 with `Y.Ticks` 2 (or a plot under 125 px
  tall, where the automatic count is 2) gets −1000 to 1000, where 3 ticks give
  −200 to 600. Found while fixing the bubble padding (v0.8.1), which no
  longer feeds it padded domains but does not change it. A fix (stop at
  the first step that holds the extent, or round once with floor and
  ceil as the Python and Node examples do) changes default output, so it
  needs its own golden and conformance review.
- A larger marker for an isolated point between gaps, which is drawn as a
  2 px round-cap dot and is easy to miss.
- Render speed for charts of 1,000+ points, which take about 1 ms or more
  (see "Testing standards"): format tooltip values lazily or in bulk, and
  avoid the per-row lookup maps.
- Dots on a `RuleX`: `snapDots` moves a `Dot` in y only, so a dot at a
  `RuleX`'s x is still drawn up to 1 px off the crisp vertical line (the
  rule on its half pixel, the dot where its value maps). Snapping x
  would move a point off where its key maps through `data-hp-x`, which
  spec.md §4.2 requires of the hover metadata (mode `xy` `pts`, and the
  checkers' 0.05 tolerance); doing it needs a §4.2 exception (a spec
  decision) and matching checker changes.
- Dots on the baseline at the plot bottom: `snapDots` centres a `Dot` on
  a `RuleY` and the zero line, but not on the baseline drawn
  at the plot bottom (a chart without bars, areas or a waterfall, or
  whose Y domain leaves out 0), where a point at the domain's lower end
  sits up to 1 px above the line. Snapping there changes the
  `scatter-xy` fixture (its first point is at the plot bottom, y 98 →
  98.5), so it needs the same snap in `examples/python/render.py` and
  `examples/node/render.mjs` (drawing, `pts` and dot labels), the
  client's conformance expectations for that fixture reviewed, and its
  own golden review. Gridlines and ticks stay out (faint lines).

**Client**

- Path tweening for Safari: built as the optional `hx-plot-tween.js`
  (spec.md §6.8.4) and tested in Chrome with its `force` hook, but never in
  a real Safari. Check the feature test and the tween there (WebKit through
  playwright-core, with the browser tests' other WebKit work). The
  companion tweens only path `d`; whether Safari transitions the other
  geometry properties the stylesheet animates (`cx`, `cy`, `r`, `x`, `y`)
  is unchecked.
- Opt-in, throttled announcements of data changes for live charts (the
  Highcharts accessibility module's "dynamic data" feature), never on every
  poll by default; and a server-written summary of ranges in `<desc>`.
- Drill-down links: an SVG `<a href>` around a mark as a hypermedia control
  that works without script. Not in spec 1; it needs a spec addition and a
  check that htmx processes `hx-*` attributes inside inline SVG.
- Brushing on band axes and two-dimensional brushing in scatter plots (spec
  1 brushes time and linear x axes only), and touch brushing (a long press).
- Gesture access beyond spec 1 (spec.md §8): touch brushing, and select
  and brush for mobile screen readers (an actionable role or a companion
  control). Pages use the plain HTML equivalents of spec.md §5.5 meanwhile.
- Keyboard parity for series: ArrowUp/ArrowDown to cycle the series in the
  active row (announced as "{name} {value}"), so Enter can send
  `hp-series` in modes x and band as a mouse click on a line does.
- Composing a slide with one still in flight (fold the running
  transform into `b`) instead of ending it at once; the effective duration
  (spec.md §6.8.3) already keeps fast streams smooth.
- Keyboard tooltips at the top edge of the plot cover the legend while open.
  Placing them below the point there would keep the legend visible.
- A keyboard tooltip hides only when its point leaves the viewport (or
  goes under the page's `scroll-padding-top`). A
  point scrolled out of a scrolling ancestor (a chart in an
  `overflow: auto` panel) but still inside the viewport keeps its tooltip
  where the clipped point would be, over whatever is shown there; testing
  against the ancestors' clip boxes as well would hide it there too.
- Browser tests in Firefox and WebKit. The Chrome suite runs in CI
  (playwright-core, a dev-only dependency outside the Go module and the
  published client, so the same tests can drive the other engines); the
  CI job would need those browsers installed.

**hx**

- A configurable SSE write deadline. Each write is bounded by a fixed 30 s
  (`writeTimeout` in `stream.go`); changing it needs new API, such as a
  `NewStream` option.
- A mechanical parity check of `sseparse_test.go` against hx-sse's own
  `parseSSE` (run under Node in CI), instead of the hand port alone.
- `Partial` cannot verify that its content is free of `</hx-`; the godoc
  requires trusted content. A checked variant could escape or reject it.

**Example dashboard**

- Smaller SSE messages. Each throughput message is a whole chart plus its
  data table, roughly 40–60 KB per second at the 1h range; a production page
  would send fewer points or update the table less often.
- Layout: grid rows stretch to the tallest card, so the throughput and
  scatter cards have empty space at the bottom next to the requests card
  (more with a detail open). `align-items: start` would trade that for
  uneven card bottoms.
- A filter change ends a zoom and closes the detail. Keeping the zoom
  would need hidden `from`/`to` inputs in the filter form.
- After a keyboard zoom the keyboard tooltip opens at the chart's top left
  and covers part of the zoom status line until the reader moves.
- Close empties `#requests-detail-status` instead of announcing that the
  detail closed (focus does return to the chart).
- At 390 CSS px the requests chart's band labels lose their "AM"/"PM"
  ("6:06…"); the tooltip, the table and the window links keep the full
  label. Shorter labels at narrow widths would fix it, and
  `X.CategoryFormat` (since v0.11.0) now allows them without touching the
  keys; the dashboard does not use it yet.

**Other examples**

- Browser coverage is a smoke test. `examples.browser.mjs` and
  `variants*.browser.mjs` open every example but `basic` (fixed port) and check one update or gesture each;
  only the dashboard and the showcase have gesture-by-gesture browser
  tests, and only the sse-events, errors-noswap and small-multiples recipes
  have browser tests of their own.
  The sensors' select and brush, the builds' brush and filters, and the
  Python and Node gestures are tested over HTTP only.
- What the showcase had to work around, each a gap in the renderer or the
  client. An axis takes no tick step or tick values, only a count, so an
  axis of hours is drawn in units of three hours to get its ticks at 06:00
  and 12:00. Nothing but a `Shape` draws over opaque areas, and a `Shape`
  needs a linear x, so the year chart counts in months instead of using
  `Times`. A `Heatmap` takes no annotation, so the chosen day is outlined
  by a generated stylesheet that matches `data-hp-i`. For a new width
  Launch night swaps its live part with `settle:0`: htmx gives a new element the `width` and `height` of the
  old one with its id until an `innerHTML` swap settles, so a chart drawn
  for the new width would be stretched to the old one for a frame.
- The recipes are longer than one pattern needs: the live recipes'
  `main.go` files run 273 to 502 lines and the static ones 153 to 398,
  mostly the deliberately repeated server setup (now with the clock
  flags' two functions) and the comments at each htmx attribute.
- The recipes' clock is real time by default, so `examples.browser.mjs`
  starts them without `-speed`; polling-ptag and errors-noswap wait up to
  25 s for their data to move.
- variants: the brush cards send no `HX-Push-Url` (spec §5.3 SHOULD), so
  a zoom is not page state; on a page of many cards the URL would have to
  carry the card, the range and the theme. hpcheck warns, once per brush
  card.
- variants: Brush with Poll, Autosize or AutosizeBoth is refused at
  startup, since a poll or resize would fetch the chart unzoomed; it
  needs the brush-zoom recipe's pattern (the range in the polling
  element's `hx-get`).
- variants: some allowed combinations have unit tests but no browser
  test: Poll with Autosize or AutosizeBoth, Slide with Select, Brush with
  Select. `variants*.browser.mjs` open every page and the index, watch
  every live card update, follow every matrix link, and drive a select
  on line, area, bar and scatter and a brush on line, scatter and
  annotations; the deeper checks each page's author ran once in Chrome (a
  click inside a stacked layer, the band axis refusing a brush, the live
  table kept open and followed) are not in the suite.
- variants: the stream sends a frame a real second and the polls run
  every 2 s over 10-second buckets whatever `-speed` says, so past
  `-speed 15` the slide snaps (spec §6.8.3, rule 9) and from `-speed 5`
  there are no `304`s. Each SSE frame carries the chart's table (about
  20 KB a second), and the export is about 8 MB (each page in six
  schemes and palettes).
- The Python and Node renderers draw areas, rules and stacking, but no
  fixture pins them, and the conformance README's `input.json` table
  does not name their fields (ADR 0007's vocabulary table,
  new-marks.md §4.10, lists them as a W1 row). Both example fixture
  readers take the same extra set:
  `type: "area"` with `base`, `type: "rule"` with `y` and `label`, a
  chart's `stack`, and `x.domain`. Go's conformance runner reads
  `x.domain` but not the other three, so the first fixture that uses them
  adds them to the README table and to Go's runner. Unit tests in each
  example cover them.
- The two example renderers agree with Go on data: values beyond ±1e300
  are missing, a category twice in one bar series is an error, every
  value of a series at one x is listed (joined by ", "), an area's base
  is ignored when stacking, an automatic linear x domain is widened to
  whole tick steps, and an unnamed series (no name, or `""`) is "Series
  N". They still differ from Go where no fixture looks: the linear x
  widening uses one tick per 70 px (Go: its own count, about one per 90
  px), so at some widths the domains differ (0.5 to 7 at width 500: `0 8`
  in the examples, `0 7` in Go); a bar series with
  no categories is an error in Go and draws nothing in the examples (an
  empty poll is data); the table's x column defaults to "Time" or
  "Category" rather than Go's "X"; negative values use "-" rather than
  Go's "−" (U+2212); mode `band` has no crosshair line (Go draws a hidden
  one), nor does Node's mode `xy`; Node writes no `hp-area` path for an
  area with no run of two points, where Go and Python write one with no
  outline;
  and Node places dot labels so they do not overlap each other or a dot
  (right, left, above or below), where Python puts each to the right of
  its point; Go also tries the four diagonals and keeps dot labels off
  rule labels (since v0.11.0; neither example does) and, since labels
  PR 3, off end dots and `Points` dots, with far rings (neither example
  does). `X.CategoryFormat`, `X.KeepTick`, `X.WrapLabels`,
  `Line.PointRadius` and `Dot.LabelsAvoidLines` are Go-only, as
  `Dot.Radius` is (no fixture sets them; tick text, kept ticks, tick
  lines, `r` and dot-label placement are presentation the client never
  reads): Python thins band ticks by count and never truncates or wraps
  them, and Node draws every band tick on one row. Waterfalls (W2): the examples write
  U+2212 only in waterfall, box and candle values and titles and in a
  waterfall's description ("-" elsewhere, so a waterfall below zero mixes
  the two, and a moving-average line beside a candle writes "-"), draw no value labels (Go's
  need text widths, which W5 ports), and size the bars by their own bar
  rules (Python at most 28 px where Go caps at 24; Node uncapped); Python
  formats with 2 decimals and Node with 1, so they disagree on values
  such as −0.25. Boxes and candles (W3): both examples pad a candle's
  automatic x domain as Go does (half the smallest gap between drawn
  candles; a fixed `x.timeDomain` or `x.domain` as given), but Python
  rounds the time pad down to the microsecond (its datetimes have no
  nanoseconds) and Node keeps times as epoch milliseconds (the pad and
  the year 1 to 9999 clamp are exact to the millisecond; half an odd
  number of ms is a .5 ms float), where Go is exact to the nanosecond;
  on a linear axis each pads after its own whole-step widening (a tick
  per 70 px), so at some widths the padded ends differ from Go's. Both
  draw a legend only when a chart has two or more series (no
  `LegendShow` or `LegendHide`), in one row without wrapping and with
  square swatches for lines where Go draws a short stroke, so a candle's
  hollow Up and filled Down keys (Go's shapes and classes) appear only
  beside a line, at other positions than Go's, and a waterfall never
  shows its keys. Widths: Python caps candle bodies, like its bars, at
  28 px (on categories 0.8 of the band) and sizes boxes by its bar
  formula (0.8 of the band, 28 px cap, 2 px gap); Node caps bodies at a
  fixed 24 px with no bar-width option (on categories min(24 px, 0.72 of
  the band less 2 px)) and gives boxes 0.72 of the band split between
  series, uncapped, where Go caps both at `BarWidth` (24 px). So
  `candle-time`'s plot is 26 8 216 98 with 28 px bodies in Python and
  starts at x 27.2 in Node (its own left margin), against Go's 24 8 228
  98 with 24 px bodies; of that geometry the fixture asserts only the
  `data-hp-x` ends (13:55 to 14:35 in all three), as a `should`. Python describes a candle chart as "Candlestick
  chart of ACME, MA. Time from … to …." where Go writes "with 2 series:
  ACME, MA." and "X axis time from …". Node formats prices and the
  change with about four significant digits (no thousands separators,
  K/M compaction or exponent form; a change too small to show is "0")
  while a moving-average line keeps one decimal, its description names
  the first and last rows rather than the domain, and a time no row key
  can write (outside years 1 to 9999) is a missing x value rather than
  Go's error. Box outliers match Go in both: every one is drawn, with at
  most 50 native titles and 10 listed values per box. Bubbles (W4): both
  examples draw `circle.hp-dot.hp-bubble` with Go's attributes, scale,
  clamp, missing sizes, parts and point-table part columns, and
  `bubble-xy`'s table is the same bytes in all three; its plot is Go's
  28.82 26 228 98, Python's 33 26 216 98 and Node's 33.8 26 228 98 (their
  own margins), so its circles' `cx` differ while their `r` (16, 8, 3.2,
  0) agree. Sizes are written in Go's `formatSize` form in all three
  (`200`, `5K`, `1.25K`, `12.35K`; `1.5×10⁻⁹` under 1e-4; `1.234×10¹⁵`
  from 1e15, and from 9.9995e14, which rounds to it): the examples
  divide out the mantissa as Go does and round it half to even, and the
  Go, Python and Node tests share one table of edge cases. Subnormal
  sizes (under 2.2e-308) are the exception: Go's `math.Log10` puts them
  near 10⁻³⁰⁸ (5e-324 reads `0×10⁻³⁰⁸`), where the examples write
  `4.94×10⁻³²⁴`.
  The description's size range uses that compact form in the examples
  (`0 to 5K`) and Go's value form (`0 to 5,000`). Both fit automatic linear domains by
  the pinned rule ("Bubble padding": the fit test, then `r_i·S/(P − 2R)`
  past the bubbles that do not fit, never across zero, not rounded
  again, ticks at the first layout's step), starting from their own
  rounded domain and tick step, after their own
  one-point widening and one-shot whole-step rounding (a tick per
  70 px, floor and ceil, where Go's `Nice` iterates), so `[n0, n1]`, and
  with it the fitted domain, can differ from Go's; the rule after it is
  the same arithmetic. A time pad is rounded down to the microsecond in
  Python and the millisecond in Node (Go: exact to the nanosecond). One
  instant on a time axis is widened by 30 s each side and then padded in
  both, where Go neither widens nor pads it. Node offsets a bubble's
  label by r + 4 to the side and r + 10 above or below (its plain-dot 8
  and 14), where Go and Python use r + 3. Errors keep each
  example's style (`render: bubble.max …` in Node, `bubble.max …` and
  `mark 0 (dot 'a'): size has …` in Python); Python also refuses a
  `size` on another mark (Node ignores it; Go's types have no such
  field) and treats a `bubble.max` or `bubble.radius` beyond 1e300 as
  invalid, where Go accepts such a `Max`.
- The Node example takes a fixed `y.domain` as Go does, upright or
  `horizontal`: its ends in either order, equal ends for an automatic
  domain, and an error for an end that is no number within ±1e300, in a
  heatmap and a radar too. A linear `x.domain` with such an end is automatic
  there, where Go returns an error. Values with no step between them, such as
  5e-324 and 0, are drawn on −1 to 1, as in Go, which does so for every span
  under 1e-290 where the example still cuts it.
- Where the Node example's dot symbols, log axes, bins and pies (`pie.mjs`,
  `symbols.mjs`, `log.mjs`, `bins.mjs`) differ from Go's. Symbols: the paths are
  Go's; a scatter's legend keys are circles only beside a series with a
  symbol, and squares otherwise. `keys` is read on dots only, not on
  bars or waterfalls, and `keyOrder`, `valueTexts`, `omitMissing` and
  `above` are not read. Log axes: domains, ticks and coordinates follow
  `scale.Log`; the description uses the example's own words ("X axis time
  (UTC) from …", "Line chart of p95, p50."), so `log-y`'s `svg > desc`
  `should` fails (hpcheck warns; `render.test.mjs` pins it as the only
  one); values, titles and the description have no thousands separators
  ("GET · 1000: 30" for "GET · 1,000: 30"); and a log x on which no value
  can be drawn has no `data-hp-x`, where Go writes `log 1 10`. Bins: a
  time interval is headed in UTC and the example's 24-hour
  style ("Mar 3, 14:05–14:10"), edges have no thousands separators, and
  "-" stands for Go's "−"; the left margin comes from the ported
  `textwidth` table, so that the bars stand where the reference's do,
  while the other cartesian charts keep the 6.6 px estimate; there are no
  helpers like `BinEdges` and `BinCounts`. Pies: `pie-el`'s SVG is Go's
  byte for byte, but values have no thousands separators, K or M
  ("1103" for "1,103"), so the native titles, the description, the hover
  data and the table differ there, and nothing drawn does; and there is
  no `Fold`. A value under 1e-4 on a log y axis, or in a pie, is written
  as Go writes it ("1.5×10⁻⁹"), so that it does not read as 0.
- Where the Node example's horizontal charts, funnels and treemaps
  (`horizontal.mjs`, `rows.mjs`, `funnel.mjs`, `treemap.mjs`) differ from
  Go's. `hbar-el` and `funnel-el` are Go's byte for byte, chart and table,
  and `treemap-el` but for the total's separator ("1000K" for "1,000K").
  Rows, bars, boxes, tiles, targets, rules and ranges stand where Go's do,
  with Go's automatic height, label widths and value ticks (one per 90 px;
  the example's upright charts have their own domains). As in its other
  charts, values have no thousands separators, K or M, "-" stands for "−",
  and bars and dots without `y.format` have one decimal; tick labels have
  no trailing zeros ("1" for "1.0"), so that where the last one widens the
  right margin the plot ends elsewhere, and like the upright charts' they
  do not take `y.format`; the description writes a domain widened for
  bubbles to more digits. No axis titles are drawn (`x.label`
  and `y.label` name the columns and the description's axes), dots do not
  snap onto a rule or the zero line, dot labels are placed by the example's
  own rule, and a legend's dots are swatches unless a series has a symbol, 2 px
  wider than Go's dots, so that its rows can break earlier and the plot
  start a row lower. The clip of a chart whose series with a symbol have no
  point yet is a plain dot's.
  Under about 100 px of width, value ticks that a
  bubble's domain leaves too close are thinned where Go lets them touch,
  so the plot's right edge can differ there too. A value tick of 10000 is
  wider than Go's "10K", so a crowded axis can keep fewer ticks than Go's.
  `Hide`, `CategoryFormat`, `KeepTick`, `WrapLabels` and a bar's `keys`
  are not read. A mark that
  cannot be turned is the same error as Go's, with the marks named as the
  example names them ("bar, box, bullet, diverging, dot, dumbbell, funnel
  and units").
- Where the Node example's bullets, gauges and heatmaps (`bullet.mjs`,
  `gauge.mjs`, `heatmap.mjs`) differ from Go's. `bullet-el`, `gauge-el`
  and `heatmap-el` are Go's byte for byte, chart and table. Their values
  keep Go's digits and minus sign, and its scientific form under 1e-4, but
  without `y.format` they have no thousands separators, K or M from 1,000,
  nor the scientific form from 1e15 (`1000000000000000` for `1×10¹⁵`,
  `1e+300` for `1×10³⁰⁰`), as the example's other charts; a legend and a gauge's text are laid out from
  the text that is written, so they can differ in place there too. A
  horizontal bullet has the axes and annotations of the example's other
  horizontal charts (above). An upright one (`bullet-band`) stands on the
  example's own margins, ticks and domain, with Go's thicknesses, legend,
  parts and ids, and the category column of its table is headed "Category"
  where Go says "X". `y.unit` is not written after `y.format`, and a
  heatmap's cell whose text a formatter makes a dash with spaces around it
  has no data, as Go has it for a dash alone; a range whose label is only
  spaces is left out of the value, where Go writes the spaces. `Hide`, `CategoryFormat`,
  `KeepTick` and `WrapLabels` are not read; `x.label` is drawn under a
  heatmap's columns, since its table has no place for it.
- Where the Node example's radars, unit charts, dumbbells, diverging bars
  and slope charts (`radar.mjs`, `units.mjs`, `icons.mjs`,
  `catseries.mjs`, `dumbbell.mjs`, `diverging.mjs`, `endlabels.mjs`,
  `compare.mjs`) differ from Go's. `radar-el` and `units-el` are Go's byte
  for byte, chart and table. The values of all but the slope charts keep
  Go's digits, as a bullet's do, with the same exceptions (above); a slope
  chart's, being a line's, have one decimal and "-". A coordinate that
  falls halfway between two hundredths can differ by 0.01, since the last
  bits of sines and products do. Horizontal dumbbells and
  diverging bars have the axes and annotations of the example's other
  horizontal charts. The upright ones and slope charts stand on the
  example's own margins, ticks and domain, with Go's dots, links, bars,
  labels, leaders, parts and ids at the places that domain gives; the
  center line of diverging bars is the chart's baseline, which the
  example's other charts have at the bottom. The legend of a chart with
  end labels is Go's, wrapped and with a short stroke per line, where the
  example's other lines have swatches in one row; dots beside them keep a
  swatch unless a series has a symbol. `PointRadius`,
  `Chart.BarRadius`, `SquareCorners`, `X.WrapLabels` and the other
  options named above are not read. Errors keep the example's style, with
  marks named by their types ("a dumbbell chart needs 2 or more dumbbell
  marks").
- Where the Node example's small multiples (`align.mjs`, `categories.mjs`,
  `margins.mjs`) differ from Go's. `align(charts, share)` takes `'xy'`,
  `'x'`, `'y'` or `'none'`; one chart comes back as it is, with nothing
  pinned (Go pins its slots and shapes, to the same bytes). Slots, shapes,
  categories, thresholds, rows, the largest bubble, the scales of radars and
  fixed domains are Go's, on every random figure compared, and so are, without
  bubbles, times (but for a single one, which has the example's own minute
  around it) and log axes. The values of `horizontal` charts and `per` are
  too, but where labels are written differently ("1000" for "1,000") and
  leave another width for ticks or icons. The domain of an upright linear
  axis holds the same data, rounded once by the example's own rule, so its
  ends and ticks can differ; the upright charts of one size have the same
  ticks on it, at the largest of the steps they were rounded to. The one box
  of pies, of gauges and of radars is Go's. The other margins are the widest that the example's own charts
  need, whose labels beside upright charts are estimated at one width a
  character: the plots of a figure line up as Go's do, not at Go's place,
  except where `minMargins` asks for more than either needs, which gives
  Go's; a heatmap's legend with longer numbers can take a line more. A bar
  without categories, which Go refuses, is a chart waiting for data. Where
  no panel has x values yet, the columns' kind still gives them an axis, as
  it does a chart alone (Go: none). Errors read `align: chart 2: …`, those of `render()` included, and
  more than 8 names have no error type of their own. `x.categories` and
  `minMargins` work without `align()`, as in Go; the description of a chart of
  dots alone says how many categories there are and not, as Go's, which are
  the first and the last.
- The Python example's symbols, bins, log axes and pies follow Go but for
  this. Symbols: `classes` and `keys` are read past beside them, not
  drawn. Bins: values, ticks and domains are the example's own (so
  `bins-linear`'s y runs to 8 where Go's runs to 10), and an interval is
  headed in `Chart.heading`'s form ("14:05:00–14:10:00", or the days while
  `heading` is the default and the edges are midnights), not in Go's
  words. Log axes: `x_log` and `y_log` on the chart; a reversed
  domain is an error, as on its linear axes (Go reverses the axis), and so
  is one whose ends are equal (Go: automatic); x ticks number one per
  70 px, as on its linear axes, and fewer, down to one, where labels at
  7 px a character would crowd; there is no x axis when every x is at or below zero
  (Go writes `log 1 10`), and `Chart.decimals` still rounds
  what is shown, but leaves a value under 1 on a log y three significant
  digits, so that 0.004 never reads 0. Pies: the chart's SVG for
  `pie-el` is Go's byte for byte, sizes take `Pie.format` rather than an
  axis's, no label or type size can be set, and there is no standalone
  form. `textwidth.py` takes the
  wide characters from Unicode's width data where Go lists scripts, so
  wide punctuation, Bopomofo and emoji below U+1F300 (U+3001, U+231A)
  count as 1 em (Go: 0.6), and halfwidth katakana and hangul as 0.6
  (Go: 1).
- Where the Python example's horizontal charts, funnels and treemaps
  (`render_rows.py`, `render_treemap.py`) differ from Go's. A series' name
  is whole in tooltips and native titles, where Go cuts it at 100
  characters, and the widths of `textwidth.py` differ as above; with
  neither, funnels and treemaps are Go's byte for byte, chart and table
  (`funnel-el`, `treemap-el` and every random one compared), but that a
  table escapes no `"` or line break in text and leaves the caption of an
  untitled chart empty (Go: "Chart data"). A horizontal
  chart has Go's rows, ids, order, titles, table, description, names and
  automatic height, on linear and log values, but for this. Its bars are
  square. But for a bullet, dumbbells and diverging bars (below), it has one
  legend row, always drawn, where Go wraps a long one
  (so that the plot is lower and the automatic height larger) and drops it
  from a low chart; fewer names may then fit. Its linear ticks are its own,
  thinned where their labels would crowd, and values have no thousands
  separators, K or M and, outside a box's parts, a hyphen for a minus
  sign, so that where the last label widens the right margin
  the plot ends elsewhere. No axis titles are drawn (`y_label` names the
  values in the description), a dot's label dodges only the chart's right edge
  (it then stands left of its dot, or is left out), not another label, and
  an anchor may lie under 1 px from Go's, which snaps its baselines. A bar
  mark with no values at all is an empty one, not an error. The height is
  automatic when `Chart.height` is 0, not when it is left out (that is
  320, as before), and 0 is an error on any other chart, a treemap too.
  `Hide`, `CategoryFormat`, `KeepTick`, `WrapLabels` and a bar's `keys`
  are not read.
- Where the Python example's bullets, gauges and heatmaps
  (`render_ranges.py`, `render_heatmap.py`) differ from Go's. Gauges and
  heatmaps are Go's byte for byte, chart and table (`gauge-el`,
  `heatmap-el` and every random one compared), but for text of a width that
  `textwidth.py` measures differently, a table's quotes, line breaks and
  empty caption, both as above, and a long series name or unit, which Go
  cuts. Their numbers take the mark's `format` rather than the axis's, and
  one that it writes as `""` or `"–"` is left out of the row and the table,
  as a pie's is here, where Go can still write its unit alone (a heatmap's
  cell then reads "no data"). A
  gauge without a target has `target=None` (Go: `math.NaN()`), a gauge
  needs a height, and a heatmap draws no name for its columns: `x_label`,
  the heading of the table's first column elsewhere, is not read by either.
  A gauge reads neither `y_log` nor `y_domain`, and a heatmap no `y_log`,
  where Go checks them as an axis's (a log scale over [0, 100] is its
  error); a heatmap's `y_domain` whose ends are equal or exchanged is an
  error here.
  A bullet has Go's
  ids, rows, ranges, titles, legend, 24 px and shares of it, on the plot,
  ticks and domain of this renderer's other bars, horizontal ones as above
  and upright ones as in the fixtures' notes; its bar and target ends are
  Go's as fractions of a fixed domain. Its values are in the example's
  form (two decimals, no thousands separators, K or M) with Go's "−", so
  its axis writes "-10" where its tooltip has "−10", as beside a box. Its
  legend is Go's, which wraps and which a low chart leaves out, as are
  those of the comparison charts below. A bar that passes a fixed domain
  ends at the plot's edge, where Go's runs on and is clipped.
- Where the Python example's radars, unit charts, dumbbells, diverging bars
  and slope charts (`render_radar.py`, `render_units.py`,
  `render_comparisons.py`) differ from Go's. Radars and unit charts are Go's
  byte for byte, chart and table (`radar-el`, `units-el` and the random ones
  compared), but for a corner that now and then falls a hundredth of a unit
  apart, where the last bit of a float decides the rounding, and for text
  widths, a table's quotes, line breaks and empty caption, and long names
  and units, as for gauges. Neither takes a `format`. A radar needs a
  height, a `y_domain` whose ends are exchanged is an error, and a rim near
  1e300 may have a ring value that Go leaves out; a unit
  chart reads neither `y_log` nor `y_domain`, where Go checks the domain of
  a log axis. The other three have Go's rows, ids, order, titles, classes,
  shapes, tables and descriptions, and, on one plot and domain, its places
  of dots, links, bar ends, end labels and their lines, but for this. They
  stand on the plot, ticks and domain of this renderer's other marks, with
  its square bars and values (two decimals, where Go keeps
  four significant digits, and no thousands separators, K or M). Their
  legend is Go's, which wraps, has a short stroke per line and is left out
  of a low chart, but that a dot's key is 10 px wide, not 8. A
  dumbbell's values, which have parts, take Go's "−", as a bullet's do; a
  slope chart's take a hyphen, as other lines'. A line takes no radius for
  its points. A line is drawn in the
  order of the axis, Go's in the order of its data; its end dot is drawn
  even outside a fixed domain, where Go leaves it out; and a value between
  two missing ones shows only with `points`, or as the end dot, where Go
  marks it with the line's round cap. The center line of
  diverging bars is the baseline. A diverging bar that passes a fixed
  domain ends at the plot's edge, as a bullet's does, and in a horizontal
  row that reaches as far on one side of the center as on the other, such
  as one with nothing but the neutral level, the anchor may stand at the
  other end: the last bit of a float picks one, here and in Go.
- Where the Python example's small multiples (`align` in `render_align.py`)
  differ from Go's. What each chart asks of the axes, the merged categories,
  the slots and shapes, thresholds, `Per`, the largest bubble and fixed
  domains are Go's. An automatic domain is rounded as this renderer rounds
  any chart's (the domains of `multiples` are Go's; another figure may have
  another tick step), and charts on axes have this renderer's margins. A
  line, an area or a dot without x values names no kind of them, where Go
  has the type of the empty column, and takes that of the other panels. A
  panel whose marks have no values yet draws the shared axes, but not
  always the words "No data", as such a chart does not alone. The one box of
  pies, of gauges and of radars is Go's. `share` is `'xy'`, `'x'`, `'y'` or
  `'none'`.
- The Node example's zoom URL (`HX-Push-Url: /?from=…&to=…`) drops the
  `theme` parameter, so reloading a zoomed page returns to the system
  theme.
- `examples/python/test_wire.py` skips its `America/New_York` cases when
  Python has no time zone database (Windows without `tzdata`); CI on Linux
  runs them.
