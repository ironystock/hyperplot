# Trace theme

Three charts in Trace, hyperplot's own branded palette
(`plot.TraceTheme()`), light and dark, switched with plain links. Trace is
opt-in: the page serves `plot.TraceTheme().CSS()` where other pages serve
`plot.Stylesheet()`, and nothing else changes.

| Paper (light) | Glass (dark) |
|---|---|
| ![API latency percentiles in the Trace palette on paper, each line labeled at its end](preview/latency-light.svg) | ![The same chart on glass, with p50 in the phosphor yellow](preview/latency-dark.svg) |

![Throughput over the last six hours as a phosphor area on glass](preview/throughput-dark.svg)

## Run

```sh
go run ./examples/recipes/trace-theme            # http://localhost:8080
go run ./examples/recipes/trace-theme -addr :9000
go run ./examples/recipes/trace-theme -now 2026-03-03T14:00:00Z -utc   # a fixed start, times in UTC
go run ./examples/recipes/trace-theme -out out/trace-theme -now 2026-03-03T14:00:00Z -utc   # static files, the same bytes every run
```

`-now` starts the clock at that instant and keeps it running (at `-speed`,
default 1); `-utc` draws times in UTC instead of the local zone. The
[recipes index](../README.md#run) lists the flags every recipe takes.

`-out DIR` writes one page per scheme (`index.html`, `light.html`,
`dark.html`), whose Scheme links name each other's files, with the
stylesheets and `hx-plot.js` under `static/`, and exits.

## Opting in

```go
// Instead of plot.Stylesheet():
mux.HandleFunc("GET /static/trace.css", css(plot.TraceTheme().CSS()))
```

and link `static/trace.css` where the page linked `hx-plot.css`. Load one
or the other, not both: each declares every `--hp-*` token. For a
standalone SVG file, set the theme on the chart instead, which is how the
pictures above were made:

```go
theme := plot.TraceTheme()
chart.Standalone, chart.Theme = true, &theme
```

## What to look at

1. Click **Dark**, **Light** and **System**. The server writes
   `<html data-theme="dark">` (or nothing, for System); the charts' markup
   doesn't change, only the custom properties they read.
2. On glass, slot 1 is the phosphor `#fae431`: the p50 line and the
   throughput area lead every chart. On paper it is `#a88d00`, the nearest
   yellow with 3:1 contrast; the phosphor itself is only 1.2:1 on paper.
3. The latency chart labels each line at its end (direct labels, for 2 to
   4 lines). The four percentiles keep their bands apart, so the labels
   never collide and are never dropped.
4. The three charts use all eight series colors: lines in slots 1 to 4,
   the area in slot 1, bars pinned to slots 5 to 8 with `Slot`. None is
   red: in the brand, red belongs only to the spot in the mark, and a red
   series reads as an alarm.
5. The page itself is paper and ink, or glass, from the same tokens
   (`app.css`). Inline charts draw no background, and their end-dot rings
   and label halos paint in the surface color, so the page must match it.
   Links are ink on paper, never gold, and the phosphor on glass.
6. Hover a chart: the tooltip uses the same palette (`.hp-tip` reads the
   same tokens).

## Key code

| What | Where |
|---|---|
| `plot.TraceTheme().CSS()` served instead of `Stylesheet()` | `main.go`: `traceCSS`, `routes` |
| `<html data-theme="…">` from `?theme=` | `main.go`: `page`, `render`; `page.html` |
| `-out`: a page per scheme, links by file name | `main.go`: `export`, `exportFile` |
| Lines that keep their direct labels | `main.go`: `percentiles`, `latencyChart` |
| `Slot: 5 + i` pins the bars' colors | `main.go`: `runnersChart` |
| The page in the theme's own tokens | `app.css` |
| `Chart.Theme` for a standalone file | `main_test.go`: `TestPreview` |

## How it works

Charts carry classes, never colors: each series is `hp-s1` … `hp-s8` and
marks use `currentColor`, so the stylesheet decides every color through
the `--hp-*` custom properties ([spec §3.4](../../../spec/spec.md#34-presentation)).
`TraceTheme()` is a `Theme` like any other: `Theme.CSS()` writes its light
and dark palettes, the switch on `prefers-color-scheme` and `data-theme`,
and the forced-colors rules. The tokens and how they were validated are in
the design ([Trace theme](../../../docs/DESIGN.md#trace-theme-tracetheme));
the brand rules are in [docs/brand](../../../docs/brand/README.md).
[theming](../theming/) builds a palette of its own from `DefaultTheme`
instead.

## Tests

```sh
go test ./examples/recipes/trace-theme
go test ./examples/recipes/trace-theme -update   # rewrite preview/
make golden   # every golden file and preview, after a renderer change
```

They check each scheme link (the `data-theme` attribute, which link is
current, that untrusted values are dropped), that the page loads
`trace.css` and not the default stylesheet, the CSP header, well-formed
charts with no `style` or `on*` attributes, all eight slots, the four
direct labels at every hour of three days, that `trace.css` is
`TraceTheme().CSS()`, that `app.css` uses the theme's tokens and no red,
the clock flags, the export, and that the previews are current.
