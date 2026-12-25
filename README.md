<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/brand/lockup-dark.svg">
    <img src="docs/brand/lockup.svg" alt="hyperplot" width="320">
  </picture>
</h1>

**`hx-plot`: an htmx 4 extension for live charts that your server draws as SVG.
No client chart library.**

[![Go Reference](https://pkg.go.dev/badge/github.com/ironystock/hyperplot/plot.svg)](https://pkg.go.dev/github.com/ironystock/hyperplot/plot)
[![CI](https://github.com/ironystock/hyperplot/actions/workflows/ci.yml/badge.svg)](https://github.com/ironystock/hyperplot/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![hyperplot on vibehyper](https://vibehyper.media/badge/hyperplot.svg)](https://hyperplot.vibehyper.media/)

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/brand/hero-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/brand/hero-light.svg">
    <img src="docs/brand/hero-dark.svg" alt="A live latency chart drawn by hyperplot (p50, p95 and p99 over five minutes, with an SLO line at 250 ms), shown between the opening and closing tags of the div that fetches it: hx-get=&quot;/charts/latency&quot; hx-trigger=&quot;every 2s, htmx:plot:resize&quot; hx-swap=&quot;innerMorph&quot; hx-plot:autosize.">
  </picture>
</p>

Your server renders each chart as SVG markup and sends it like any other
fragment. htmx keeps it live with the requests you already know (polling,
server-sent events, forms) and `innerMorph` swaps. The extension
(`hx-plot.js`, npm `htmx-ext-plot`) reads the markup and adds what a chart
needs in the browser: tooltips and keyboard reading, state that survives
swaps, time windows that slide instead of redrawing, and clicks and drags
that become ordinary htmx requests. The browser never receives a data API,
and never formats a number.

Any server language can produce the charts. The contract between server and
extension is a short [wire spec](spec/spec.md) with
[conformance fixtures](spec/conformance/README.md). The Go library in
this repository is the reference server, and the
[server guide](docs/implementing-a-server.md) builds one in Python.

## What it draws

The main chart types, drawn by the Go reference server
([examples/charttypes](examples/charttypes/)). Each name opens its live
charts, or its code while the website has no page for it yet; [Chart types](#chart-types) lists every mark in detail, including
heat-map cells and shapes.

<table>
<tr>
<td align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="examples/charttypes/preview/line-dark.svg">
  <img src="examples/charttypes/preview/line.svg" alt="Requests per second" width="260">
</picture><br>
<a href="https://hyperplot.vibehyper.media/charts/line/">Line</a><br>
<code>plot.Line</code>
</td>
<td align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="examples/charttypes/preview/area-dark.svg">
  <img src="examples/charttypes/preview/area.svg" alt="Storage used, TB" width="260">
</picture><br>
<a href="https://hyperplot.vibehyper.media/charts/area/">Area</a><br>
<code>plot.Area</code>
</td>
<td align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="examples/charttypes/preview/bar-dark.svg">
  <img src="examples/charttypes/preview/bar.svg" alt="Deploys per quarter" width="260">
</picture><br>
<a href="https://hyperplot.vibehyper.media/charts/bar/">Bar</a><br>
<code>plot.Bar</code>
</td>
</tr>
<tr>
<td align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="examples/charttypes/preview/horizontal-dark.svg">
  <img src="examples/charttypes/preview/horizontal.svg" alt="First response by queue, hours" width="260">
</picture><br>
<a href="https://hyperplot.vibehyper.media/charts/horizontal/">Horizontal bar</a><br>
<code>plot.Bar</code> + <code>Horizontal</code>
</td>
<td align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="examples/charttypes/preview/histogram-dark.svg">
  <img src="examples/charttypes/preview/histogram.svg" alt="Requests by latency, ms" width="260">
</picture><br>
<a href="https://hyperplot.vibehyper.media/charts/histogram/">Histogram</a><br>
<code>plot.Bins</code>
</td>
<td align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="examples/charttypes/preview/waterfall-dark.svg">
  <img src="examples/charttypes/preview/waterfall.svg" alt="Revenue bridge, $k" width="260">
</picture><br>
<a href="https://hyperplot.vibehyper.media/charts/waterfall/">Waterfall</a><br>
<code>plot.Waterfall</code>
</td>
</tr>
<tr>
<td align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="examples/charttypes/preview/box-dark.svg">
  <img src="examples/charttypes/preview/box.svg" alt="Latency by region, ms" width="260">
</picture><br>
<a href="https://hyperplot.vibehyper.media/charts/box/">Box plot</a><br>
<code>plot.Box</code>
</td>
<td align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="examples/charttypes/preview/candle-dark.svg">
  <img src="examples/charttypes/preview/candle.svg" alt="Share price, 20 days" width="260">
</picture><br>
<a href="https://hyperplot.vibehyper.media/charts/candle/">Candlestick</a><br>
<code>plot.Candle</code>
</td>
<td align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="examples/charttypes/preview/pie-dark.svg">
  <img src="examples/charttypes/preview/pie.svg" alt="Budget by team" width="260">
</picture><br>
<a href="https://hyperplot.vibehyper.media/charts/pie/">Pie</a><br>
<code>plot.Pie</code>
</td>
</tr>
<tr>
<td align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="examples/charttypes/preview/donut-dark.svg">
  <img src="examples/charttypes/preview/donut.svg" alt="Visits by source" width="260">
</picture><br>
<a href="https://hyperplot.vibehyper.media/charts/donut/">Donut</a><br>
<code>plot.Pie</code> + <code>Hole</code>
</td>
<td align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="examples/charttypes/preview/funnel-dark.svg">
  <img src="examples/charttypes/preview/funnel.svg" alt="Signups, last week" width="260">
</picture><br>
<a href="https://hyperplot.vibehyper.media/charts/funnel/">Funnel</a><br>
<code>plot.Funnel</code>
</td>
<td align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="examples/charttypes/preview/treemap-dark.svg">
  <img src="examples/charttypes/preview/treemap.svg" alt="Disk use, GB" width="260">
</picture><br>
<a href="https://hyperplot.vibehyper.media/charts/treemap/">Treemap</a><br>
<code>plot.Treemap</code>
</td>
</tr>
<tr>
<td align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="examples/charttypes/preview/bullet-dark.svg">
  <img src="examples/charttypes/preview/bullet.svg" alt="Revenue against target, $k" width="260">
</picture><br>
<a href="https://hyperplot.vibehyper.media/charts/bullet/">Bullet</a><br>
<code>plot.Bullet</code>
</td>
<td align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="examples/charttypes/preview/gauge-dark.svg">
  <img src="examples/charttypes/preview/gauge.svg" alt="CPU load" width="260">
</picture><br>
<a href="https://hyperplot.vibehyper.media/charts/gauge/">Gauge</a><br>
<code>plot.Gauge</code>
</td>
<td align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="examples/charttypes/preview/heatmap-dark.svg">
  <img src="examples/charttypes/preview/heatmap.svg" alt="Tickets by day and shift" width="260">
</picture><br>
<a href="https://hyperplot.vibehyper.media/charts/heatmap/">Heatmap</a><br>
<code>plot.Heatmap</code>
</td>
</tr>
<tr>
<td align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="examples/charttypes/preview/radar-dark.svg">
  <img src="examples/charttypes/preview/radar.svg" alt="Two laptops, scored" width="260">
</picture><br>
<a href="https://hyperplot.vibehyper.media/charts/radar/">Radar</a><br>
<code>plot.Radar</code>
</td>
<td align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="examples/charttypes/preview/units-dark.svg">
  <img src="examples/charttypes/preview/units.svg" alt="Seats on the 8:15" width="260">
</picture><br>
<a href="https://hyperplot.vibehyper.media/charts/units/">Units</a><br>
<code>plot.Units</code>
</td>
<td align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="examples/charttypes/preview/dumbbell-dark.svg">
  <img src="examples/charttypes/preview/dumbbell.svg" alt="Commute in 2020 and 2025, min" width="260">
</picture><br>
<a href="https://hyperplot.vibehyper.media/charts/dumbbell/">Dumbbell</a><br>
<code>plot.Dumbbell</code>
</td>
</tr>
<tr>
<td align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="examples/charttypes/preview/slope-dark.svg">
  <img src="examples/charttypes/preview/slope.svg" alt="Share of energy by source" width="260">
</picture><br>
<a href="https://hyperplot.vibehyper.media/charts/slope/">Slope</a><br>
<code>plot.Line</code> + <code>EndLabels</code>
</td>
<td align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="examples/charttypes/preview/diverging-dark.svg">
  <img src="examples/charttypes/preview/diverging.svg" alt="Survey answers" width="260">
</picture><br>
<a href="https://hyperplot.vibehyper.media/charts/diverging/">Diverging bars</a><br>
<code>plot.Diverging</code>
</td>
<td align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="examples/charttypes/preview/scatter-dark.svg">
  <img src="examples/charttypes/preview/scatter.svg" alt="Latency vs payload size" width="260">
</picture><br>
<a href="https://hyperplot.vibehyper.media/charts/scatter/">Scatter</a><br>
<code>plot.Dot</code>
</td>
</tr>
<tr>
<td align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="examples/charttypes/preview/bubble-dark.svg">
  <img src="examples/charttypes/preview/bubble.svg" alt="Services by CPU and latency" width="260">
</picture><br>
<a href="https://hyperplot.vibehyper.media/charts/bubble/">Bubble</a><br>
<code>plot.Dot</code> + <code>Size</code>
</td>
<td align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="examples/charttypes/preview/annotations-dark.svg">
  <img src="examples/charttypes/preview/annotations.svg" alt="p95 latency around a deploy" width="260">
</picture><br>
<a href="https://hyperplot.vibehyper.media/charts/annotations/">Annotations</a><br>
<code>plot.RuleY</code> <code>plot.RuleX</code><br>
<code>plot.SpanX</code> <code>plot.SpanY</code>
</td>
<td align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="examples/charttypes/preview/sparklines-dark.svg">
  <img src="examples/charttypes/preview/sparklines.svg" alt="Sparklines of requests, latency and errors" width="260">
</picture><br>
<a href="https://hyperplot.vibehyper.media/charts/sparklines/">Sparklines and tables</a><br>
<code>plot.Sparkline</code>
</td>
</tr>
</table>

> **Status: early release.** The extension (0.21.0) and spec version 1 are
> complete and tested. The Go module is tagged v0.21.0, but nothing is on
> npm yet, and names may still change before the first npm publish. Feedback is very welcome. See
> [Status](#status).

**Contents**

- [What it draws](#what-it-draws)
- [Why server-rendered charts with htmx](#why-server-rendered-charts-with-htmx)
- [Quick start: the extension](#quick-start-the-extension)
- [Gestures become requests](#gestures-become-requests)
- [Live updates](#live-updates)
- [Reference server: Go](#reference-server-go)
- [Implement a server in your language](#implement-a-server-in-your-language)
- [Status](#status)
- [Documentation](#documentation)

## Why server-rendered charts with htmx

The htmx chart extensions we know of (htmx-echarts, htmx-plotly, hx-chart)
send JSON to a client-side charting library, which draws the chart in the
browser. hyperplot sends the chart itself:
the response is the hypermedia. That keeps the htmx way of working all the
way down:

- **The server already has the data.** It renders where the data lives, so
  there is no chart-specific JSON endpoint and no client formatting code.
  Units, time zones and number formats are decided once, on the server, and
  the tooltip says exactly what the axis does.
- **The chart is in the first response.** No bundle to load, no spinner, no
  layout shift. It works with JavaScript off, in a `.svg` file, and through a
  strict Content Security Policy.
- **Live updates are ordinary swaps.** Re-render on the server, send the new
  chart, and htmx's morph updates the existing elements in place. CSS
  transitions animate changed values, and when a time window moves the
  extension slides the chart rather than redrawing it.
- **It is accessible by construction.** Every chart has an accessible name
  and description, takes keyboard focus, and comes with an equivalent data
  table that stays in sync.

A fair objection to server-rendered charts is that a live update redraws
the whole chart and looks clunky. With morph swaps it doesn't: the elements
survive the swap, so they animate to their new values, and the extension
keeps the tooltip and keyboard position where they were.

When should you use something else? If readers need to pan and zoom through
very large datasets, or filter data in the browser without a round trip, a
client-side library fits better.

## Quick start: the extension

Load htmx 4 and the extension with plain script tags, no build step and no
`hx-ext` attribute (htmx 4 activates an extension when its script loads):

```html
<!-- Don't swap error pages from proxies or middleware over the charts. -->
<meta name="htmx-config" content='{"noSwap":[204,304,"4xx","5xx"]}'>
<link rel="stylesheet" href="/static/hx-plot.css">
<script src="https://cdn.jsdelivr.net/npm/htmx.org@4.0.2/dist/htmx.min.js"></script>
<script src="/static/hx-plot.js"></script>
```

`hx-plot.js` and the stylesheet `hx-plot.css` come from the npm package
`htmx-ext-plot`. It isn't published yet: until it is, copy them from
[`client/`](client/) (the stylesheet is the Go library's
`plot.Stylesheet()`), or serve them from Go with the `client` package.
The extension registers itself as `plot`; a page that restricts
`htmx.config.extensions` must list it.

Then put a chart your server rendered inside an element that refreshes it:

```html
<div hx-get="/charts/latency" hx-trigger="every 2s, htmx:plot:resize"
     hx-swap="innerMorph" hx-plot:autosize>
  <svg xmlns="http://www.w3.org/2000/svg" id="latency" class="hp hp-anim" data-hp="1" …>…</svg>
</div>
```

That chart now has:

- **Tooltips and a crosshair** on hover (a band highlight on bar charts, a
  ring on scatter plots), filled with text the server formatted.
- **Keyboard reading**: focus the chart, then step through it with the arrow
  keys, Home and End. Each step is announced to screen readers.
- **Updates that keep their place.** After every poll or SSE message the
  tooltip and keyboard position stay on the same data, a moved time window
  slides, an open data table stays open and scrolled to its newest row.
- **Responsive rendering.** `hx-plot:autosize` adds the container's width to
  requests as `hp-w`, and fires `htmx:plot:resize` when it changes, so the
  server renders at the size the page has instead of scaling the text.

Without htmx, the extension still gives charts on a page their tooltips and
keyboard reading.

### Attributes

| Attribute | On | Does |
|---|---|---|
| `hx-plot:autosize` (or `="both"`) | the element whose width sizes the chart, usually the swap target | adds `hp-w` (and `hp-h`) to requests that target it; fires `htmx:plot:resize` when it changes size |
| `hx-plot:brush` | an ancestor of the charts | lets readers drag across a time or linear x axis (needs the companion `hx-plot-brush.js`) |

Both accept htmx's other spellings (`data-hx-plot:…`, and
`htmx.config.metaCharacter` in place of `:`). Tuning, such as turning the
slide off, is configuration: `htmx.config.plot`, or per request
`hx-config="plot.slide:false"`. The [extension's
README](client/README.md) has the events, the config keys and the
accessibility table.

## Gestures become requests

A click on a point, or Enter on a keyboard point, dispatches
`htmx:plot:select`. A drag across a chart inside `hx-plot:brush` (or
Shift+Arrow keys, then Enter) dispatches `htmx:plot:brush`. Use them as
triggers, and the extension adds the gesture to the request as form
parameters:

```html
<section hx-get="/detail" hx-trigger="htmx:plot:select" hx-target="#detail">
  <div class="zoom" hx-get="/charts/latency" hx-trigger="htmx:plot:brush"
       hx-target="#latency" hx-swap="outerMorph" hx-sync="replace" hx-plot:brush>
    <div id="latency" hx-get="/charts/latency" hx-trigger="every 2s, htmx:plot:resize"
         hx-swap="innerMorph" hx-sync="closest .zoom:drop" hx-plot:autosize>…</div>
  </div>
</section>
<p id="detail" aria-live="polite"></p>
```

Clicking 2:10 PM, then dragging from 2:05 PM to 2:15 PM, sends:

```http
GET /detail?hp-chart=lt&hp-x=2026-03-03T14%3A10%3A00Z
GET /charts/latency?hp-w=800&hp-chart=lt&hp-x0=2026-03-03T14%3A05%3A00Z&hp-x1=2026-03-03T14%3A15%3A00Z
```

`hp-x` is the key the server wrote for that point, so the server can match
it exactly. A dot, bar or waterfall step given a key of yours (`Keys`)
adds it as `hp-key`, to tell apart several records at one x. The server answers the brush with a zoomed polling element and
`HX-Push-Url`, so the zoom is a URL: it can be bookmarked, and Back undoes
it. Drill-down and zoom are hypermedia exchanges, with no client state.
Because the parameters are plain form fields, a link per table row and a
from/to form send the same requests without a pointer, or without script
([spec §5.5](spec/spec.md#55-equivalents-in-plain-html)).

## Live updates

The extension adds no transport of its own; htmx's are enough.

**Polling with a polling tag.** With htmx's `hx-ptag` extension the server
answers `304 Not Modified` while a chart is unchanged, so an idle dashboard
costs one empty response per tick. Charts render deterministically, so the
same data always hashes to the same tag.

```html
<div hx-get="/charts/latency" hx-trigger="every 2s, htmx:plot:resize"
     hx-swap="innerMorph" hx-ptag='"hp-1a2b3c4d5e6f7a8b"' hx-plot:autosize>…</div>
```

**Server-sent events.** The server pushes a new chart whenever the data
changes; each unnamed message is swapped in.

```html
<div hx-sse:connect="/stream/throughput" hx-swap="innerMorph">…</div>
```

**Filters and other forms.** A form re-requests the charts for a new slice
of data, and the morph animates from the old values to the new ones.

```html
<form hx-get="/dashboard" hx-trigger="change" hx-target="#charts" hx-swap="innerMorph">…</form>
```

The [htmx integration guide](docs/htmx.md) covers each pattern in depth,
with the htmx 4 behaviours that differ from htmx 2.

## Reference server: Go

The Go module `github.com/ironystock/hyperplot` renders charts to
deterministic, well-formed, accessible SVG that meets every level of the
spec, and its `hx` package reads and writes the htmx side: polling tags, SSE
streams, sizes and gestures. It uses only the standard library.

```go
chart := plot.Chart{
	Title: "Latency",
	Y:     plot.Axis{Label: "ms", Unit: " ms"},
	Marks: []plot.Mark{
		plot.Line{Name: "p50", X: plot.Times(times), Y: p50},
		plot.Line{Name: "p99", X: plot.Times(times), Y: p99},
	},
}
svg, err := chart.Render() // []byte of well-formed, deterministic SVG
```

### Install

```sh
go get github.com/ironystock/hyperplot/plot
```

It requires Go 1.24 or later, and fetches the latest tagged version
(v0.21.0 or later).

### Quick start

A complete program, also in [`examples/basic`](examples/basic/)
(`go run ./examples/basic`): a bar chart served by `net/http` and rendered
into an `html/template` page. The stylesheet is served as a file, so the
page needs no inline styles.

```go
package main

import (
	"html/template"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/ironystock/hyperplot/plot"
)

var page = template.Must(template.New("page").Parse(`<!doctype html>
<title>Deploys</title>
<link rel="stylesheet" href="/hyperplot.css">
<main>{{.}}</main>`))

func main() {
	http.HandleFunc("/hyperplot.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		_, _ = io.WriteString(w, plot.Stylesheet())
	})
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		chart := plot.Chart{
			Title: "Deploys per day",
			Marks: []plot.Mark{plot.Bar{
				Name: "deploys",
				X:    plot.Categories{"Mon", "Tue", "Wed", "Thu", "Fri"},
				Y:    []float64{12, 19, 7, 15, 22},
			}},
		}
		svg, err := chart.HTML() // template.HTML: every label is escaped
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if err := page.Execute(w, svg); err != nil {
			log.Print(err)
		}
	})
	// The timeouts drop clients that send a request or read a response
	// too slowly, so one stalled client cannot hold a connection forever.
	srv := &http.Server{
		Addr:              "localhost:8080",
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
	}
	log.Fatal(srv.ListenAndServe())
}
```

Every string in the chart, including series names and categories, is escaped
by the renderer, so `chart.HTML()` is safe to embed even when labels come
from users. For [templ](https://templ.guide) users, `chart.Component()`
satisfies `templ.Component` structurally, without hyperplot importing templ.

### Live charts from Go

Serve the extension from the embedded copy in the `client` package (with an
`ETag` and caching headers), and set `Chart.ID` and `Chart.Animate` on every
chart you update:

```go
mux.Handle("GET /static/hx-plot.js", client.Handler())
mux.Handle("GET /static/hx-plot-brush.js", client.BrushHandler()) // optional: brushing
```

A polling handler renders at the width the extension reports and lets
`hx.CheckPTag` answer `304` when nothing changed:

```go
func latency(w http.ResponseWriter, r *http.Request) {
	width, _ := hx.Size(r, 640, 0)    // hp-w from hx-plot:autosize; keep the height
	chart := latencyChart(width, 320) // a *plot.Chart with ID and Animate set
	svg, err := chart.Render()
	if err != nil {
		w.WriteHeader(http.StatusNoContent) // keep the last good chart
		return
	}
	if hx.CheckPTag(w, r, hx.Tag(svg)) {
		return // 304: unchanged, htmx skips the swap
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(svg)
}
```

A stream sends a fresh chart on every tick and skips a frame that fails to
render:

```go
func throughput(w http.ResponseWriter, r *http.Request) {
	stream, err := hx.NewStream(w, r)
	if err != nil {
		log.Print(err)
		w.Header().Set("HX-Reswap", "none")          // keep the chart
		w.WriteHeader(http.StatusServiceUnavailable) // reconnects back off
		return
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
			svg, err := throughputChart().Render()
			if err != nil {
				log.Print(err)
				continue // skip the frame; returning makes every client reconnect
			}
			if stream.Send(svg) != nil {
				return // client gone
			}
		}
	}
}
```

`hx.Selected` and `hx.Brushed` read the gestures. A brush and a poll can
share a handler: `Brushed` reports a brush only when `hp-x0` and `hp-x1` are
present.

```go
func zoom(w http.ResponseWriter, r *http.Request) {
	width, _ := hx.Size(r, 640, 0)
	chart := latencyChart(width, 320)
	if b, ok := hx.Brushed(r); ok {
		if t0, t1, err := b.Times(); err == nil { // ordered, in UTC
			chart.X.TimeDomain = [2]time.Time{t0, t1}
		}
	}
	svg, err := chart.Render()
	if err != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(svg)
}
```

Pin each series to a colour `Slot` when filters can hide some of them, so a
series keeps its colour:

```go
plot.Line{Name: "eu-west", Slot: 1, X: plot.Times(ts), Y: eu}
plot.Line{Name: "us-east", Slot: 2, X: plot.Times(ts), Y: us}
```

To colour a series from your own stylesheet instead (a team's or a brand's
colour), give it a `Class`. The class follows the series' slot class onto
its group, legend keys and end dot, and the extension copies it onto its
tooltip keys, with no `style=` anywhere, so a strict CSP is fine:

```go
plot.Line{Name: "eu-west", Slot: 1, Class: "region-eu", X: plot.Times(ts), Y: eu}
```

```css
:root { --region-eu: #00205b }
@media (prefers-color-scheme: dark) { :root:not([data-theme="light"]) { --region-eu: #8fb3ff } }
:root[data-theme="dark"] { --region-eu: #8fb3ff }
:is(.hp, .hp-spark, .hp-tip) .region-eu { color: var(--region-eu) }
```

The `:is(…)` prefix makes the rule outrank the stylesheet's slot colours
wherever it sits. Names are ASCII letters, digits, `-` and `_`, starting
with a letter; `hp` and `hp-*` are reserved. The palette's contrast and
colour-vision checks don't cover your colours, and a standalone SVG file
keeps its slot colour ([DESIGN.md](docs/DESIGN.md#css-themecss)).

### Chart types

| Mark | Draws | Notes |
|---|---|---|
| `Line` | A 2 px line per series | Linear, monotone or step curves; breaks at `NaN`; end dot (`EndRadius` sizes it), optional point dots (`PointRadius` sizes them); over two or more categories, `Points` and `EndLabels` make a slope chart, with the name and the value at both ends of each line |
| `Area` | A filled wash with a line on top | Stacks with `Chart.Stack`; `Base` draws a band between two series; end dot (`EndRadius` sizes it) |
| `Bar` | One column per category, or with `Chart.Horizontal` one row | Grouped side by side, or stacked with `Chart.Stack`; rounded data ends; `Keys` gives each bar a key of yours, which a select sends as `hp-key` |
| `Bins` | One bar per interval of a number or time axis: a histogram, or counts per time bucket | Evenly spaced `Edges` (`Floats` or `Times`), one more than the values; `BinEdges` and `BinCounts` make both from raw values; bars fill their intervals, side by side or stacked with `Chart.Stack`; tooltips are headed by the range ("10–20 ms", "Mar 3, 2026 2:05–2:10 PM"); calendar months, which are not evenly wide, go in a `Bar` |
| `Dot` | One point per value | Scatter plots; optional per-point `Labels`, drawn beside the dots where they fit and read in full by tooltips and the table (`LabelFormat` draws shorter text; `LabelsAvoidLines` moves them off lines); `ValueFormat` sets the value they read, or none for a marker; `XFormat` sets the x they read (a game clock for an event on a rink), or none; `OmitMissing` leaves sparse markers out of tooltip rows where they have no point; `Above` draws them over the axes and rules (goals on a zero line); `Classes` puts your own CSS classes on single points (filters in plain CSS); `Keys` gives each point a key of yours, which a select sends as `hp-key`; `Symbol` and `Symbols` draw squares, x's, triangles or diamonds in place of circles, for a series or for single points; `Radius` sizes the dots; with `Size`, bubbles whose area shows a third value on one scale for every series (`Chart.Bubble`); tooltips read "41 ms; Requests 1.2K" |
| `Waterfall` | A running total as floating bars | Increases hollow, decreases filled, totals from zero in neutral ink, 1 px links between steps; `Totals` marks opening balances and subtotals; `Keys` gives each step a key of yours, as `Bar`'s; tooltips read "Change +12; Total 140" |
| `Box` | A box plot: quartiles, median and whiskers per category | From raw `Samples` (R-7 quartiles, Tukey 1.5 IQR whiskers, outliers as hollow dots; `MinMax` for whiskers to the extremes) or precomputed `Stats`; several `Box` marks sit side by side; tooltips read "Low 2; Q1 4; Median 5; Q3 7; High 9; Outliers 2 (21, 40); n 40" |
| `Candle` | A candlestick per x value: wick from low to high, body from open to close | Up hollow, down filled, in one colour (never red and green); OHLC bars when bodies are under 5 px wide; time, linear or category x; tooltips read "Open 10.2; High 12; Low 9.8; Close 11.5; Change +1.3" |
| `Cells` | A heat map: square cells in data units, coloured by value in 2 to 7 steps of a sequential ramp | Counts binned with `BinXY`, rates from them with `Ratio`, steps from `NiceThresholds`; an empty cell is not drawn; the legend keys each step |
| `Pie` | The parts of a whole as slices, clockwise from 12 o'clock; with `Hole`, a donut | At most six slices, each labelled with its category and share; `Fold` sums the smallest parts into one and `Other` draws it last, in neutral ink; tooltips read "Spend $450K; Share 45%"; a select sends the slice's category. For totals, or many parts, use bars |
| `Funnel` | The stages of a process as centred bars, top to bottom, each as wide as its value | Each value and its conversion stand beside the bar; tooltips read "Signups 4,800; Conversion 40%; Overall 40%"; a stage without data keeps its row; a select sends the stage |
| `Treemap` | The parts of a whole as tiles, each as large as its share; several marks are groups, with a name, a colour and a heavier border each | For many parts, up to 500 in 8 groups, two levels deep; tiles keep the order given, so a live one keeps its layout; names where they fit; tooltips read "Spend $450K; Share 36%; Of group 65%"; a select sends the leaf as `hp-x` and its group as `hp-y`. To compare sizes exactly, use bars |
| `Bullet` | A thin bar per category, a line across it at its target, over shaded ranges (poor, satisfactory, good); upright, or with `Chart.Horizontal` one row each | For many measures against their goals in little room; `Ranges` are the same for every category, `Target` one number each; tooltips read "270 K; Target 250 K; Range Good"; the ranges are tints of the text colour, never red and green |
| `Gauge` | One value on a scale over half a circle, with ranges and a target | The value and the name of its range stand in the arc; tooltips read "72%; Target 80%; Range Good; Scale 0% to 100%"; set `Target` to `math.NaN()` for none. For several values, use a `Bullet` |
| `Heatmap` | A grid of cells over two sets of categories (hours by weekday), coloured by value in 2 to 7 steps of the sequential ramp | `Thresholds` fixes the steps, or five round ones are chosen; every value is in the tooltip, the native title and the table, a matrix, and with `ShowValues` in the cells; a cell without data is hollow with a slash; the arrow keys step in four directions; up to 2,000 cells; a select sends the column as `hp-x` and the row as `hp-y`. For cells over two number axes, use `Cells` |
| `Radar` | A closed outline per series over 3 to 12 shared spokes, all on one scale | For the shape of up to five items over a few comparable scores; `Fill` washes the inside; the pointer reads every series on the nearest spoke ("Speed: Air 64, Pro 96"); a missing value breaks the outline, and one past a fixed `Domain` is drawn on the rim; a select sends the spoke. To compare values, use bars |
| `Units` | Counts as rows of icons (dots, squares or people), one for each thing or for each `Per` of them | For small counts over few categories; several marks follow one another in a row; the legend says what an icon stands for, and tooltips and the table give the exact count, never the rounded one; past 1,000 icons, or where they get too small, each stands for more; a select sends the category. For large counts, use bars |
| `Dumbbell` | A dot per category for each of two or more series, joined by a line; upright, or with `Chart.Horizontal` one row each | For what changed between two measurements: the second's tooltips read "58%; Change +12%"; each series has a shape of its own (`Symbol`), so the direction never rests on colour; equal dots stand side by side; the axis need not start at zero, and may be a log one |
| `Diverging` | Stacked bars on both sides of a centre line, one mark per level from the most negative to the most positive | For answers such as "Strongly disagree" to "Strongly agree"; the middle one of an odd number is `Neutral`, centred on the line in neutral ink; values and tick labels are magnitudes on both sides; shares that do not add up to 100 are drawn as they are. One series of gains and losses is a `Bar` |
| `RuleY` | A horizontal reference line | Targets, thresholds, averages; not a series |
| `RuleX` | Vertical reference lines at x values | Deploys, incidents, period ends; optional labels at the top; not a series |
| `SpanX` | Shaded x ranges | Maintenance windows, power plays; whole bands over categories; at least 1 px wide |
| `SpanY` | A shaded y range across the plot | Target zones; optional label at its right end |
| `Shape` | Lines, arcs, circles and rounded rectangles in data units, under the data or, with `Over`, over it | A rink's or a court's markings under a shot map or over a heat map; `Chart.EqualScale` keeps circles round; styled by `Class`; not a series |
| `Sparkline` | A compact, axis-free line | For stat tiles; separate type, same stylesheet |

Marks share the chart's scales, so you can combine them, for example bars with
a `RuleY` target; a `Waterfall` is drawn alone, with annotations only,
`Box` marks only with each other and annotations, a `Candle` (one per
chart) with lines, such as a moving average, and annotations, `Bins` with
lines, areas, dots, annotations and `Bins` on the same edges, a `Cells`
(one per chart) with dots and annotations on `Floats` x, a `Bullet` (one
per chart) with annotations, `Dumbbell`s and `Diverging`s each only with
their own kind and annotations, a `Pie`, a `Funnel`, a `Gauge` or a
`Heatmap` alone, and `Treemap`s, `Radar`s and `Units` only with their own
kind. The x
values pick the scale: `Floats` (linear), `Times`
(time) or `Categories` (band). `Log: true` on an `Axis` makes a numeric
axis logarithmic, for heavy-tailed data in lines and dots: values at or
below zero are left out and counted in the description, and bars, bins
and areas, which need a zero, are refused on a log Y. `Chart.Table()` renders
the accessible `<table>` equivalent of any chart. The defaults follow data-visualization
practice: a colourblind-aware 8-colour palette in a fixed order (and a
7-step sequential ramp for cells), each with its own dark mode, recessive
gridlines, direct labels when they fit, and a legend only when it is
needed.

`Chart.Horizontal` turns a chart of `Bar`, `Box`, `Bullet`, `Diverging`, `Dot` or
`Dumbbell` marks over `Categories`, for long names and many categories. The axes change places
and keep their roles: `X` is still the categories, now down the left, `Y`
the values, and a `RuleY` target a vertical line. Leave `Height` out and
the chart is as tall as its rows need. The pointer, the arrow keys and a
select read a row at a time; such a chart does not slide or brush:

```go
chart := plot.Chart{
	ID:         "queues",
	Horizontal: true,
	Y:          plot.Axis{Label: "Hours", Unit: " h"},
	Marks: []plot.Mark{
		plot.Bar{
			Name: "First response",
			X:    plot.Categories{"Integrations and the public API", "Data exports and reports", "Billing"},
			Y:    []float64{6.8, 4.1, 3.5},
		},
		plot.RuleY{Y: 4, Label: "Target"},
	},
}
```

A `Dot` with `Size` draws a bubble chart: each size is the circle's area,
on one scale shared by every sized `Dot`, so bubbles compare across
series. Put large bubbles first, since later ones are drawn on top, and
fix `Max` on a live chart so the bubbles don't resize whenever the
largest one changes:

```go
chart := plot.Chart{
	ID:     "regions",
	X:      plot.Axis{Label: "Load", Unit: "%"},
	Y:      plot.Axis{Label: "Latency", Unit: " ms"},
	Bubble: plot.BubbleScale{Label: "Requests", Max: 5000},
	Marks: []plot.Mark{
		plot.Dot{Name: "eu-west", X: plot.Floats{20, 50}, Y: []float64{40, 60}, Size: []float64{5000, 1250}},
		plot.Dot{Name: "us-east", X: plot.Floats{23, 70}, Y: []float64{42, 70}, Size: []float64{200, 800}},
	},
}
```

The tooltip, the native title and the table read the size in words
(`41 ms; Requests 1.2K`), and the table gives it a column. The pointer
finds a bubble by its centre, so the outer part of a large bubble shows
only its native title; the keyboard and the table reach every one.

A `Heatmap` takes one entry per cell, in any order: its column, its row
and its value. Columns and rows stand in the order they first appear, and
a cell that is left out, or whose value is `NaN`, is drawn as having no
data. Fix `Thresholds` on a live chart, so that a colour keeps its meaning:

```go
chart := plot.Chart{
	ID:    "load",
	Title: "Requests by day and part of the day",
	Marks: []plot.Mark{
		plot.Heatmap{
			Name:       "Requests",
			X:          plot.Categories{"Morning", "Evening", "Morning", "Evening"},
			Rows:       plot.Categories{"Sat", "Sat", "Sun", "Sun"},
			Y:          []float64{820, 1400, 310, math.NaN()},
			Thresholds: []float64{500, 1000},
			ShowValues: true,
		},
	},
}
```

Annotations mark context on the data's scales: `RuleY` a threshold,
`RuleX` a moment, `SpanX` and `SpanY` a range. They are neutral grey,
take no colour slot or legend entry, and join the automatic domains; an
explicit domain clips them instead. On a sliding window, vertical rules
and x ranges move with the data:

```go
deploy := time.Date(2026, 3, 3, 14, 10, 0, 0, time.UTC)
chart := plot.Chart{
	ID: "latency",
	Marks: []plot.Mark{
		plot.Line{Name: "p99", X: plot.Times(ts), Y: p99},
		plot.RuleY{Y: 250, Label: "SLO"},
		plot.RuleX{X: plot.Times{deploy}, Labels: []string{"Deploy v2.1"}},
		plot.SpanX{
			From:   plot.Times{deploy.Add(20 * time.Minute)},
			To:     plot.Times{deploy.Add(35 * time.Minute)},
			Labels: []string{"Maintenance"},
			Class:  "maintenance",
		},
	},
}
```

`Class` works on annotations as on series. Spans and rules are painted
with `fill` and `stroke`, so style them by class at three classes'
specificity, which outranks the stylesheet wherever it sits, and leave
forced colours to the stylesheet:

```css
@media (forced-colors: none) {
  .hp .hp-span.maintenance { fill: var(--maintenance, #b26b00); fill-opacity: .15 }
}
```

A few layout controls fit a chart to a page's design without CSS.
`TypeSizes` sizes each kind of text apart from `FontSize` (a zero field
keeps `FontSize`), and the layout measures every text at its own size;
`BarRadius` rounds bars' data ends by that many pixels, or squares them
with `plot.SquareCorners`:

```go
chart := plot.Chart{
	ID:       "shots",
	FontSize: 12,
	TypeSizes: plot.TypeSizes{
		Tick:      16,
		AxisLabel: 15,
		Legend:    16,
	},
	BarRadius: plot.SquareCorners,
	Marks: []plot.Mark{
		plot.Bar{Name: "Home", X: plot.Categories{"P1", "P2", "P3"}, Y: []float64{9, 12, 7}},
		plot.Bar{Name: "Away", X: plot.Categories{"P1", "P2", "P3"}, Y: []float64{11, 6, 10}},
	},
}
```

`DirectLabels: plot.DirectLabelsHide` drops the series names at line
ends (the legend and end dots stay), and `SpanX.Height` draws a span as a
band that many pixels tall on the plot's floor. With none of them set, the
defaults apply.

On narrow charts, band x tick labels can be shortened, kept and wrapped:
`X.CategoryFormat` draws a shorter label than the category that tooltips
and the table read ("Bkhd" for "Backhand"), `X.KeepTick` names the
categories whose labels survive thinning, and `X.WrapLabels` wraps or
staggers labels that collide before they are truncated or thinned. All
three apply to a band x axis only. `Dot.LabelFormat` likewise draws a
shorter text beside each point, and the opt-in `Dot.LabelsAvoidLines`
moves dot labels off lines and rules where a free position allows.
`Dot.ValueFormat` sets the value a point's tooltip, title and table cell
read, or none at all for markers whose height only places them, such as
goals drawn on a shot-flow line, and `Dot.OmitMissing` keeps such sparse
markers out of the tooltip rows where they have no point. `Dot.XFormat`
likewise sets the x a point's tooltip heading and title read, such as a
game clock for an event placed on a rink, or none, so that a labelled
point reads its label alone; the table keeps the x.

`Chart.NoEmptyText` leaves out the "No data" message of a chart with no
data, for a page that shows the empty state its own way (an empty rink
before the first event; the description still says "No data."), and
`Chart.KeyOrder` sets the order in which the keyboard steps through a
scatter plot's points: `"y"` bottom to top, `"y-desc"` top to bottom,
and `""` (the default) left to right.

Deliberately not included: dual y-axes, 3D, geographic maps
and canvas output. See the goals and non-goals in the
[design document](docs/DESIGN.md).

## Implement a server in your language

A server in Python, PHP, Ruby or anything else implements the
[wire spec](spec/spec.md) and gets the same extension behaviour. The spec is
in three cumulative levels, so you can start small:

| Level | Your server | The page gets |
|---|---|---|
| 1. Static | emits chart markup with a JSON hover payload | native tooltips without script; with the extension, tooltips, a crosshair and keyboard reading |
| 2. Live | adds stable ids, three geometry attributes and row keys, and serves frames over htmx polling or SSE | morph updates that keep their place, sliding windows, live tables, `304`s for unchanged polls |
| 3. Interactive | reads the gesture parameters | drill-down on click or Enter, brush-to-zoom with history |

- [Implementing a server](docs/implementing-a-server.md) builds a Level 3
  server in about 350 lines of standard-library Python, step by step (with
  an SSE variant at `/live`), and
  ends with a conformance checklist.
- [The spec's Appendix B](spec/spec.md#appendix-b-an-exchange-and-helpers-in-python)
  has the value-form, escaping and parsing helpers in Python.
- [`spec/conformance/`](spec/conformance/README.md) has
  language-neutral fixtures: chart inputs, reference output, and assertions
  any server's output can be checked against.
- [`spec/hpcheck`](spec/hpcheck/README.md) checks them for you: one
  standard-library Python file that runs the fixtures' assertions on your
  renderer's output and the spec's wire rules against your running server.
- [`examples/python`](examples/python/) and [`examples/node`](examples/node/)
  are complete Level 3 servers with no dependencies, built on Python's and
  Node's standard libraries.

## Examples

Every example runs from the repository root with one command and has a
README that says what to try. The [examples index](examples/README.md)
lists them all.

| Kind | Examples | Start with |
|---|---|---|
| Showcase | [two whole pages](examples/showcase/), designed first and charted throughout: a simulated rocket launch told live over one SSE stream, and an almanac of the sun and the moon for any place, date and year | `go run ./examples/showcase` |
| Servers in other languages | [Python](examples/python/) and [Node](examples/node/), standard library only, with the same pages and URLs | `python3 examples/python/server.py` (`python` on Windows) |
| Go demos | the [dashboard](examples/dashboard/) (every pattern on one page), [sensors](examples/sensors/) (SSE sparkline tiles, select, brush, alerts) and [builds](examples/builds/) (polling, scatter with brush, stacked bars with select, filters) | `go run ./examples/dashboard` |
| Chart gallery | the [gallery](examples/gallery/): every mark and variant, each beside the Go code that drew it, in light and dark; `-out` writes it as static files. The [chart types](examples/charttypes/) draw the thumbnails [above](#what-it-draws) | `go run ./examples/gallery` |
| Live gallery | the [variants](examples/variants/): every chart type in every mode the extension gives it (SSE, polling, select, brush, autosize, themes), each card beside its code, with a type × mode matrix | `go run ./examples/variants` |
| Go recipes | [fifteen recipes](examples/recipes/README.md), one pattern each: polling with ptag, SSE, named SSE events, filters, select, brush, small multiples, server errors, a static page, sizing, theming, the Trace palette, a sparkline table, standalone SVG files, a shot map and a heat map over a rink | `go run ./examples/recipes/polling-ptag` |

Each has its own tests, and a [browser test](client/browser/examples.browser.mjs)
opens every one in Chrome and checks that its charts draw, that live ones
update and gesture ones answer their gesture, with no console error under
a strict Content Security Policy.

## Status

Pre-release. Built and tested: the extension (`hx-plot.js` 0.21.0 and its brush,
tween and marks companions), spec version 1 with its fixtures and the
`hpcheck` checker, the Go reference server at Level 3 (renderer, `scale`,
`hx`, the `client` package), and the [examples](examples/README.md),
including Level 3 servers in Python and Node that pass the checker.
The Go module is tagged v0.21.0; nothing is on npm yet.

Known gaps, all on the [roadmap](docs/DESIGN.md#roadmap):

- The extension is tested in Node against a fake DOM and in Chrome. Firefox
  and Safari are untested, and the Safari tween companion has never run in
  Safari.
- The core script is about 21.8 KiB minified and 9.2 KiB gzipped (the
  extension's [size table](client/README.md#size)), larger than first
  planned; its budget has been raised twice, to 22 KiB and 9.5 KiB now.
- Touch readers can't brush, and mobile screen-reader users can't select or
  brush, in spec 1; pages should offer the plain HTML equivalents.
- The Go renderer has no labeled-point annotations or locale option
  (labels follow US conventions).

Until v1.0.0, minor versions may change the API and the markup; changes are
listed in the [changelog](CHANGELOG.md), and markup changes go through the
spec.

## Documentation

- [Wire spec](spec/spec.md): the contract between any server and the
  extension, with conformance levels.
- [Implementing a server](docs/implementing-a-server.md): a step-by-step
  guide in Python.
- [The extension's README](client/README.md): attributes, events, config,
  parameters and accessibility, in the layout of htmx's own extension pages.
- [htmx 4 integration guide](docs/htmx.md): every live-update and gesture
  pattern in depth, with Go handlers.
- [Design document](docs/DESIGN.md): how the Go library and the reference
  client are built, with the current status and the [roadmap](docs/DESIGN.md#roadmap).
- [Architecture decision records](docs/adr/README.md): why it is built this
  way, including [why the extension is the product](docs/adr/0005-htmx-community-first.md).
- [Examples](examples/README.md): a [showcase](examples/showcase/) of two
  whole pages, servers in Python and Node, three Go
  demos (the [dashboard](examples/dashboard/), run with `make demo`, has
  polling, SSE, filters, drill-down and brush-to-zoom on one page), a
  chart gallery, a live gallery of every chart type in every mode, and
  fifteen [Go recipes](examples/recipes/README.md) that
  each show one pattern. [`examples/basic`](examples/basic/) is the Go
  quick start.
- [hpcheck](spec/hpcheck/README.md): the conformance checker for a server
  in any language.
- Go API reference on [pkg.go.dev](https://pkg.go.dev/github.com/ironystock/hyperplot/plot).

## Contributing

Contributions are welcome. Please read [CONTRIBUTING.md](.github/CONTRIBUTING.md) and
the [code of conduct](.github/CODE_OF_CONDUCT.md). Report security issues privately as
described in [SECURITY.md](.github/SECURITY.md). Project decisions follow
[GOVERNANCE.md](.github/GOVERNANCE.md).

## License

[MIT](LICENSE) © 2026 The hyperplot Authors
