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
  area.html … bar.html … scatter.html … annotations.html … compact.html …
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
| `/` | the chart-type × mode matrix: a check mark links to the first card that shows the mode, a dash gives the reason a type has none (bars: no brush, band axis) |
| `/line` | the model page: direct labels, legend only, gaps, curves, categorical x, linear x, fixed domains, custom formats; a sliding window over SSE; polling with content tags; select to a detail panel; brush to zoom; autosize width and both; themes |
| `/area`, `/bar`, `/scatter`, `/annotations`, `/compact` | one placeholder card each, for now (see the TODO in each file) |

`?theme=light` or `?theme=dark` writes `data-theme` on `<html>`, and
`?palette=trace` serves `plot.TraceTheme().CSS()` instead of
`plot.Stylesheet()`. Themes are page-wide: a chart carries classes, never
colors, so the stylesheet and `data-theme` color every card at once.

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
sparklines, a brush that is also polled or autosized. A chart func takes a
`Frame` (the instant, the zone, the box's size and the brushed range) and
must be a pure function of it. A mode a type cannot have is a `Gap` with
its reason, which the matrix shows. Every page shares `package main`, so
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
cd out/variants && python3 ../../spec/hpcheck/hpcheck.py file line.html area.html bar.html scatter.html annotations.html   # after -out out/variants
```

`main_test.go` is driven by `pages`: every card draws at many frames
(well-formed SVG, its id), its code is the source of the func it calls,
every chart func in a page file is a card, the claims match the charts
(brush and slide on a time or linear x, slide animated), every page
renders in every theme with its cards, every fragment endpoint answers,
the matrix's links resolve, and `TestClock`, `TestUTCFlag` and
`TestExport` (twice with the same `-now`, the same bytes; a second later,
other bytes). `line_test.go` drives the line page's stream, polls (`304`
on an unchanged tag), select, brush and autosize endpoints; each other
page has its own test file.
