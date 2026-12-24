# Examples

Runnable servers that draw charts as SVG and keep them live with htmx 4 and
the [hx-plot extension](../client/README.md). Every one speaks the
[wire spec](../spec/spec.md), so the page side is the same whichever
language draws the charts. Run them from the repository root; each README
says what to try and where to look in the browser's developer tools.

Where to start:

- **Want to see how far it goes?** Run the [showcase](showcase/).
- **Not using Go?** Read the [Python](python/) or [Node](node/) server.
- **Want one pattern?** Pick a [recipe](recipes/README.md).
- **Want to see what it draws?** Run the [gallery](gallery/).
- **Want every chart type in every mode, live?** Run the [variants](variants/).
- **Want everything at once?** Run the [dashboard](dashboard/).

## Showcase

Two whole pages with a design of their own, to show what a server that
draws its charts can carry.

| Example | Shows | Run |
|---|---|---|
| [showcase](showcase/) | Launch night: a simulated rocket flight whose seven charts, clock and log move together over one SSE stream, with brush to zoom and events to read; A year of light: an almanac of the sun and the moon computed by the server, with a plain GET form behind every choice, an address for every view and a page that works without JavaScript | `go run ./examples/showcase` |

It serves http://localhost:8080 and takes the clock flags of the Go demos
([Repeatable clocks](#repeatable-clocks)).

## Servers in other languages

Proof that the extension needs no Go: each is a complete Level 3 server
([spec §2.1](../spec/spec.md#21-server-levels)) built on the standard
library alone, with the same pages and URLs, so they read side by side.
Both serve `hx-plot.js` from this repository's `client/` directory; a
real app would install it from npm or a CDN once `htmx-ext-plot` is
published (it is not yet; until then, self-host a copy).

| Example | Language | Shows | Run |
|---|---|---|---|
| [python](python/) | Python 3.10+, standard library | polling with `hx-ptag`, SSE, grouped bars, select, brush-to-zoom, a live table | `python3 examples/python/server.py` |
| [node](node/) | Node 22+, `node:` built-ins only | the same pages and URLs as the Python example | `node examples/node/server.mjs` |

Both take `--addr host:port`, `--speed N` and `--now TIME` (see
[Repeatable clocks](#repeatable-clocks)) and listen on port 8080 by
default (Python on http://127.0.0.1:8080, Node on http://localhost:8080). Their fixture renderers and
`hpcheck.json` files plug into the conformance checker,
[`spec/hpcheck`](../spec/hpcheck/README.md), which checks a server in any
language against the spec.

## Go demos

Whole pages built with the Go reference server, several patterns at once.

| Example | Shows | Run |
|---|---|---|
| [dashboard](dashboard/) | polling, SSE, filters, multi-target updates, drill-down and brush-to-zoom on one page; also the end-to-end test of the Go packages | `go run ./examples/dashboard` (`make demo`) |
| [sensors](sensors/) | a grid of sparkline tiles over one SSE stream, select a sensor, brush to zoom its chart, threshold rules, a live alerts table | `go run ./examples/sensors` |
| [builds](builds/) | polling with content tags, a scatter with brush-to-zoom, stacked bars with select-to-drill-down, one filter form | `go run ./examples/builds` |

All three serve http://localhost:8080 and take `-addr` to change it,
`-speed` to make simulated time run faster, and `-now` and `-utc` for a
clock that starts at a fixed instant and draws in UTC
([Repeatable clocks](#repeatable-clocks)).

## Chart gallery

| Example | Shows | Run |
|---|---|---|
| [gallery](gallery/) | every mark and variant the Go renderer draws (lines, areas, bars, horizontal bars, boxes and dots, histograms, a waterfall, a box plot, candlesticks, a pie and a donut, a funnel, treemaps, bullets, a gauge, heatmaps, radars, units, dumbbells, a slope chart, diverging bars, scatter, bubbles, rules, vertical rules, shaded ranges, shapes at equal scale, binned heat cells, fixed domains, formats, type sizes, square bars and floor bands, edge cases, sparklines, a data table), each card beside the Go function that drew it, in light and dark | `go run ./examples/gallery` |
| [variants](variants/) | a live gallery: one page per chart type (line, area, bar, horizontal bar, histogram, waterfall, box, candle, pie, funnel, treemap, bullet, gauge, heatmap, radar, units, dumbbell, slope, diverging bars, scatter (with bubbles), annotations, compact), each card beside the Go function that drew it and the modes it supports (static, a sliding window over SSE, polling with content tags, select, brush, autosize, themes), with an index matrix of chart type × mode | `go run ./examples/variants` |
| [charttypes](charttypes/) | the chart-type thumbnails at the top of the repository README: one small standalone SVG per type, light and dark, kept current by its test and `make golden` | `go run ./examples/charttypes -out DIR` |

`go run ./examples/gallery -out out/gallery` writes the same pages as
static files instead (`out/` is ignored by git). The variants take the
clock flags of the Go demos ([Repeatable clocks](#repeatable-clocks)) and
`-out DIR` too: `go run ./examples/variants -out out/variants -now
2026-03-03T14:00:00Z -utc` writes every page in every scheme and palette,
the same bytes on every run. The chart types only write files, like
standalone-svg: to `-out DIR`, or, without it, to `hyperplot-charttypes`
in the system's temporary directory. They have no clock.

## Go recipes

One pattern each, in one `main.go` you can read top to bottom. The
[recipes index](recipes/README.md) says which htmx pattern and spec level
each one is.

| Recipe | Shows | Run |
|---|---|---|
| [polling-ptag](recipes/polling-ptag/) | polling every 2 s, with an empty `304` while the data is unchanged | `go run ./examples/recipes/polling-ptag` |
| [sse-stream](recipes/sse-stream/) | a chart pushed once a second over server-sent events, with `retry:` and `Last-Event-ID` | `go run ./examples/recipes/sse-stream` |
| [sse-events](recipes/sse-events/) | one stream with chart frames and a named `alert` event that makes a panel fetch its list (`hx-trigger="alert from:body"`, no `hx-on`) | `go run ./examples/recipes/sse-events` |
| [filters-form](recipes/filters-form/) | one form that redraws three charts, plus a summary updated by `<hx-partial>` | `go run ./examples/recipes/filters-form` |
| [select-drilldown](recipes/select-drilldown/) | click or Enter on a bar for its detail, with a plain link per bar | `go run ./examples/recipes/select-drilldown` |
| [brush-zoom](recipes/brush-zoom/) | drag to zoom a live chart; the zoom is a URL and Back undoes it | `go run ./examples/recipes/brush-zoom` |
| [small-multiples](recipes/small-multiples/) | one live chart per region on the same axes (`plot.Align`), with one legend; a drag across any panel zooms all of them | `go run ./examples/recipes/small-multiples` |
| [errors-noswap](recipes/errors-noswap/) | a live chart that keeps its last good frame when the server answers 503, 500, 429, times out or sends 204, with a status line that says why | `go run ./examples/recipes/errors-noswap` |
| [static-page](recipes/static-page/) | charts rendered once, no htmx: `hx-plot.js` alone adds tooltips, a crosshair and keyboard reading | `go run ./examples/recipes/static-page` |
| [sizing](recipes/sizing/) | scaled by CSS, `hx-plot:autosize` and `hx-plot:autosize="both"` | `go run ./examples/recipes/sizing` |
| [theming](recipes/theming/) | a custom palette with `Theme.CSS()`, light and dark, switched with plain links, and per-series colours from the page's CSS through `Class` | `go run ./examples/recipes/theming` |
| [trace-theme](recipes/trace-theme/) | hyperplot's branded palette, `plot.TraceTheme()`, served in place of `Stylesheet()`, light and dark | `go run ./examples/recipes/trace-theme` |
| [sparkline-table](recipes/sparkline-table/) | a KPI table with a sparkline per row and no JavaScript | `go run ./examples/recipes/sparkline-table` |
| [shot-map](recipes/shot-map/) | a hockey shot map: dots over an NHL rink built from `Shape` marks, with `EqualScale` and a half-rink view, and a season's shots as a heat map (`Cells`, `BinXY`) with the rink's lines over it (`Shape.Over`); the rink's colours from the page's CSS | `go run ./examples/recipes/shot-map` |
| [standalone-svg](recipes/standalone-svg/) | self-contained `.svg` files for a README, report or `<img>` | `go run ./examples/recipes/standalone-svg -out DIR` |
| [basic](basic/) | the README quick start: one bar chart from `net/http` | `go run ./examples/basic` |

`standalone-svg` writes files: to `-out DIR`, or, when `-out` is left
out, to `hyperplot-standalone` in the system's temporary directory, the
same directory on every run. The others serve
http://localhost:8080, and all of them but `basic` take `-addr` and the
clock flags below. static-page, theming, trace-theme, sparkline-table
and shot-map also take `-out DIR`, which writes their pages and the
assets they load as static files and exits, the way the gallery's `-out`
does.

## Repeatable clocks

Every server that draws times takes the same clock flags, so one command
template records any of them:

| Flag | Does |
|---|---|
| `-speed N` | runs the clock N times faster than real time, N in (0, 1000] (default 1) |
| `-now TIME` | starts the clock at TIME, an RFC 3339 instant such as `2026-03-03T14:00:00Z`, with an uppercase `T` and `Z` (default: the real time) |
| `-utc` | draws times in UTC instead of the local time zone |

`-now` anchors the clock rather than freezing it: the clock keeps running
from TIME at `-speed`, so polls and streams still move. Go on Windows
reads the local zone from the system and ignores `TZ`, so without `-utc`
two machines draw different hours. The Python and Node servers take
`--speed` and `--now` and always draw UTC, so they have no `--utc`. The
gallery, the chart types, standalone-svg and basic have no clock: their charts use fixed
dates or no times at all. shot-map takes the flags, as every recipe
does, but draws no times, so they change nothing.

With an export, the flags make the files repeatable: `go run
./examples/recipes/theming -out out/theming -now 2026-03-03T14:00:00Z -utc`
writes the same bytes on every run, on any machine.

## What every example has in common

- The page loads htmx 4.0.2 and only the extensions it uses (`hx-sse`,
  `hx-ptag`) from pinned jsDelivr URLs with Subresource Integrity, without
  `defer`, then `hx-plot.js` with `defer`
  ([setup](../docs/htmx.md#scripts-and-stylesheet)), and any script of
  its own (errors-noswap's `status.js`, the showcase's `showcase.js`) from
  its own origin. The browser needs
  network access for htmx. The gallery, the variants export and the
  static-page, theming, trace-theme, sparkline-table and shot-map
  recipes load no htmx at all.
- Every page a server sends comes with a strict Content Security Policy,
  and no markup carries `style=""` or inline event handlers.
- Data is simulated and deterministic, so the tests can check exact output.

## Tests

```sh
go test ./examples/...                       # every Go example
python3 -m unittest discover examples/python # make py (also runs the checker's tests)
cd examples/node && node --test              # make nodeex
make conformance                             # hpcheck on the Python and Node output, the gallery and variants exports, and the dashboard, variants, Python and Node servers
make golden                                  # after a renderer change: also rewrites the examples' preview/ SVGs
make browser                                 # opens every example in Chrome (needs npm ci in client/)
```

`make test` runs all of them but the browser tests, and `make check` all
of them. On Windows, where Python is usually `python` (or `py`) rather
than `python3`, type that instead in the commands here, in the Python
and checker READMEs and at the top of their scripts, and pass
`PYTHON=python` to make.

The browser test, [`examples.browser.mjs`](../client/browser/examples.browser.mjs),
starts every example but `basic` on a free port in turn (the variants
once per page, in
[`variants.browser.mjs`](../client/browser/variants.browser.mjs),
[`variants-shapes.browser.mjs`](../client/browser/variants-shapes.browser.mjs),
[`variants-parts.browser.mjs`](../client/browser/variants-parts.browser.mjs) and
[`variants-comparisons.browser.mjs`](../client/browser/variants-comparisons.browser.mjs)) and
opens it in one Chrome: the page must draw all its
charts with no console error,
failed request or Content Security Policy violation; it must load
`hx-plot.js` (all but sparkline-table) and answer the keyboard; a live
example must update a chart on its own; and a gesture example must
answer its gesture. The showcase, sse-events and errors-noswap also have
browser tests of their own
([`showcase.browser.mjs`](../client/browser/showcase.browser.mjs),
[`recipe-sse-events.browser.mjs`](../client/browser/recipe-sse-events.browser.mjs),
[`recipe-errors-noswap.browser.mjs`](../client/browser/recipe-errors-noswap.browser.mjs)).
charttypes and standalone-svg write files instead,
which it serves and opens directly and through `<img>`.
