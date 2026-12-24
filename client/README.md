# htmx-ext-plot

`hx-plot` is an [htmx 4](https://four.htmx.org) extension for charts that
the **server** draws as SVG. There is no client chart library: your server
renders each chart as plain markup, htmx keeps it live with ordinary
requests, polling or server-sent events, and the extension makes it feel
native. It adds tooltips and keyboard reading, keeps hover and focus across
`innerMorph` swaps, slides moving time windows instead of redrawing them,
keeps live data tables at their newest row, and turns clicks and drags on a
chart into htmx requests (`hp-x`, `hp-x0`, `hp-x1`) so that drill-down and
zoom are hypermedia exchanges.

Any server can produce the charts: the markup, the parameters and the events
are a short wire specification, [spec.md](../spec/spec.md), with
conformance fixtures in [`spec/conformance`](../spec/conformance/).
The Go module [hyperplot](https://github.com/ironystock/hyperplot) is the
reference server; the Python sample below shows the parts a server in
another language writes.

## Installing

Load the extension after htmx. It registers itself as `plot`.

**`htmx-ext-plot` is not published on npm yet**, so the two
`htmx-ext-plot` jsDelivr URLs below do not work yet; they show what the
tags will be once it is published. Until then, self-host the files (next
paragraph).

```html
<script src="https://cdn.jsdelivr.net/npm/htmx.org@4.0.2/dist/htmx.min.js"></script>
<!-- Not published yet: these two URLs work once htmx-ext-plot is on npm. -->
<script src="https://cdn.jsdelivr.net/npm/htmx-ext-plot@0.20.0/hx-plot.js"></script>
<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/htmx-ext-plot@0.20.0/hx-plot.css">
```

Until the package is on npm, copy `hx-plot.js` (and the
stylesheet, `plot.Stylesheet()` in Go) into your static files. Go
programs serve the copies embedded in the `client` package:

```go
mux.Handle("GET /static/hx-plot.js", client.Handler())
mux.Handle("GET /static/hx-plot-brush.js", client.BrushHandler()) // optional
mux.Handle("GET /static/hx-plot-tween.js", client.TweenHandler()) // optional
mux.Handle("GET /static/hx-plot-marks.js", client.MarksHandler()) // optional
```

Three optional companions load after `hx-plot.js` with their own script
tags: `hx-plot-brush.js` adds brushing (`hx-plot:brush`),
`hx-plot-tween.js` animates value changes in Safari, whose CSS cannot
transition a path's `d`, and `hx-plot-marks.js` makes keyed dots in a
line chart hover and select on their own (see "Keyed marks" below).

If you restrict extensions with `htmx.config.extensions`, list `plot`:
`<meta name="htmx-config" content='{"noSwap":[204,304,"4xx","5xx"],"extensions":"sse,ptag,plot"}'>`.
Load htmx itself without `defer`, and htmx's own extensions (`hx-sse`,
`hx-ptag`) after it, also without `defer`: a deferred htmx 4.0.2 can start
before a deferred extension has loaded. `hx-plot.js` and its companions may
load with `defer`, as every example in the repository does, or without. A
non-deferred htmx starts at `DOMContentLoaded`, after deferred scripts have
run, and `hx-plot.js` registers with htmx whenever it runs. Load the
companions after `hx-plot.js` and the same way (all deferred or none); a
companion that runs before `hx-plot.js` does nothing.

A module script (`<script type="module">`, which the `htmx.org` package's
`module` entry needs) and an `async` script run later than a classic script
placed after them. The extension copes with a module htmx: when htmx is not
there yet and the page is still loading, it waits for `DOMContentLoaded`
before it decides whether to run with htmx. An htmx that arrives later than
that (an `async` script, or one a script adds) is too late: the extension
then runs without htmx, so requests carry no `hp-*` parameters and nothing
slides (since v0.19.0 it no longer says so on the console). With a bundler, import htmx first;
imports run in order:

```js
import 'htmx.org'
import 'htmx-ext-plot'
import 'htmx-ext-plot/hx-plot-brush.js' // optional
```

## How it works

A chart is an `<svg class="hp">` with an id, a `<metadata class="hp-tips">`
JSON payload (where the chart can be hovered and what each position reads),
and a few root attributes that describe its scales (`data-hp-plot`,
`data-hp-x`, `data-hp-y`). The extension reads those; it never formats or
draws data itself.

- **Pointer and keyboard.** Hover shows a tooltip and a crosshair (a band
  highlight on bar charts, a ring on scatter plots). A focused chart steps
  through its points with the arrow keys, Home and End, and announces each
  step through a `role="status"` region. This works with or without htmx.
  A scatter plot steps left to right, or by y when the server asks for it
  (the payload's `ko`, a Go chart's `KeyOrder`: `"y"` bottom to top,
  `"y-desc"` top to bottom). Of dots at exactly the same distance from the
  pointer, the one painted on top wins, so a series drawn above (a Go
  `Dot`'s `Above`) wins over the dot it covers.
  A chart without axes, such as a pie, a treemap or a heatmap, and one read by its
  rows, such as horizontal bars or a funnel, use hover mode `el`: the tooltip
  shows for the element under the pointer (`data-hp-i`), or beside them
  all for the nearest anchor within reach, the element is outlined, and the arrow keys step through the
  elements in the payload's order, scrolling each into view.
  In a grid (a heatmap; the payload's `cols`) the arrow keys step in four
  directions and stop at the edges, Home and End go to the ends of the row,
  and Ctrl+Home and Ctrl+End to the first and the last cell.
  Each tooltip key is coloured by its series slot (`hp-key hp-s{N}`) and
  also gets that series group's author classes, such as a Go mark's
  `Class`. The tooltip sits outside the chart, so a page rule that should
  colour the key as well must also match under `.hp-tip`, for example
  `:is(.hp, .hp-spark, .hp-tip) .team-tor`. `hp` and `hp-*` classes are
  never copied. When a point is drawn as a symbol (a square, an x, a
  triangle: `path.hp-dot` with `data-hp-symbol`), the key carries the same
  `data-hp-symbol` and the stylesheet draws it as that symbol: the point's
  own in a scatter plot, the series' in other charts. Select dots in your CSS
  as `.hp-dot`, not `circle.hp-dot`, to match both.
- **Hidden points.** What the page's CSS hides is never shown, read or
  selected. A dot that is `display: none` or `visibility: hidden` (itself
  or through an ancestor, such as its series group) is left out of the
  pointer's nearest-point search and the keyboard's steps; in line and bar
  charts a hidden series group leaves the tooltip and the announcement, and
  a position where only hidden series have values is skipped. So a filter
  can be plain CSS on author classes (a Go `Dot`'s `Classes`) and needs no
  script or request:

  ```css
  body:has(#hide-misses:checked) .hp .miss { display: none }
  ```

  The check runs on every pointer move and key press, so a toggle needs no
  event. It uses `Element.checkVisibility()`: a browser without it treats
  every point as shown, as before, and one whose `checkVisibility()` is
  older than its `visibilityProperty` option sees `display: none` only.
  A chart whose points the filter all hides is no tab stop: the extension
  sets its `tabindex="0"` to `-1`, and back to `0` once a point shows
  again (a chart with focus keeps it). It changes only a `tabindex` of `0`
  and restores only one it changed itself. It checks at load, after every
  swap, and a frame after each `change` or `click` event in the document,
  so a filter that a script toggles with no such event is seen only at the
  next one.
- **Swaps.** The extension takes part in every htmx swap through its swap
  hooks, so polls, form responses and SSE messages all get the same
  treatment; `innerMorph` stays the swap style. A chart whose x window moved
  slides to its new place (a transform, so it animates in every browser); a
  window that jumped or zoomed snaps; anything else keeps the stylesheet's
  CSS transitions. Hover and keyboard state carry over by row key. A table
  scrolled to its newest row stays there, and an opened `<details>` around a
  table stays open.
- **Gestures.** A click or Enter on a point dispatches `htmx:plot:select`,
  a drag (or Shift+Arrow, then Enter) dispatches `htmx:plot:brush`. Use them
  as `hx-trigger`s: the extension adds the chart id and the selected key or
  range to the request those events trigger.
- **Sizing.** An element with `hx-plot:autosize` reports its width as `hp-w`
  on requests that target it, and dispatches `htmx:plot:resize` when it
  changes, so the server renders at the size the page has.
- **Keyed marks** (optional, `hx-plot-marks.js`). In a chart whose x
  positions are rows (lines, areas, bars on a time or linear axis) the
  pointer reads the nearest x, so a dot a minute away from another is hard
  to pick, and a click sends the row's key. With `hx-plot-marks.js`
  loaded, a dot that has a key of its own (a Go `Dot`'s `Keys`) takes the
  pointer when it is within 6 px of a mouse or pen, or 24 px of a touch,
  or anywhere on the dot when it is drawn larger than that (its radius
  plus half its stroke): the tooltip and crosshair go to its row, and a
  click sends its series and key; a click near no dot sends the row with
  no key. Enter is unchanged. It also marks the active keyed point with
  an empty `data-hp-active` attribute, for your CSS to ring: for the
  pointer, the dot (or in a scatter plot the keyed point) a click
  selects; for the keyboard, the dot of the row's one keyed entry, whose
  key Enter sends (in a scatter plot, the keyed point it is on), and none
  when the row has two or more keyed entries:

  ```css
  .hp [data-hp-active] { stroke: CanvasText; stroke-width: 3 }
  ```

  Pages with keyed dots in a line chart should load it:

  ```html
  <script src="/static/hx-plot.js" defer></script>
  <script src="/static/hx-plot-marks.js" defer></script>
  ```

## Usage

A chart that polls, re-renders at its container's width, drills down on a
click and zooms on a drag:

```html
<div class="zoom" hx-get="/charts/latency" hx-trigger="htmx:plot:brush"
     hx-target="#latency" hx-swap="outerMorph" hx-sync="replace" hx-plot:brush>
  <div id="latency" hx-get="/charts/latency" hx-trigger="load, every 2s, htmx:plot:resize"
       hx-swap="innerMorph" hx-sync="closest .zoom:drop" hx-plot:autosize>
    <!-- the server's chart -->
  </div>
</div>
<div hx-get="/detail" hx-trigger="htmx:plot:select from:#latency" hx-target="#detail"></div>
<section id="detail" aria-live="polite"></section>
```

Dragging across 2:05 PM to 2:15 PM sends:

```http
GET /charts/latency?hp-w=800&hp-chart=lt&hp-x0=2026-03-03T14%3A05%3A00Z&hp-x1=2026-03-03T14%3A15%3A00Z HTTP/1.1
HX-Request: true
HX-Target: div#latency
```

The server answers with the zoomed polling element (its `hx-get` carries the
range, so later polls stay zoomed) and an `HX-Push-Url` naming the page URL
for that range; the [spec](../spec/spec.md#54-example-brush-to-zoom-a-live-chart)
walks through the exchange. A click on 2:10 PM sends
`GET /detail?hp-chart=lt&hp-x=2026-03-03T14%3A10%3A00Z`.

### Server: Python

A server in any language writes the chart per the spec and reads the
parameters. The value and escaping helpers (`number`, `time_value`,
`parse_time_value`, `xml_attr`, `tips_json`, ...) are in the spec's
[Appendix B](../spec/spec.md#appendix-b-an-exchange-and-helpers-in-python);
`render_latency` stands for your renderer. The
[server guide](../docs/implementing-a-server.md) builds a complete Level 3
server, renderer included, in standard-library Python.

```python
import math
from http.server import BaseHTTPRequestHandler
from urllib.parse import parse_qs, urlparse


class Charts(BaseHTTPRequestHandler):
    def do_GET(self):
        q = {k: v[0] for k, v in parse_qs(urlparse(self.path).query).items()}
        try:
            width = float(q.get('hp-w', ''))
        except ValueError:
            width = 0
        width = min(max(width, 50), 4096) if math.isfinite(width) and width > 0 else 640
        window = None
        if q.get('hp-x0') and q.get('hp-x1'):  # a brush, not a poll
            try:
                window = sorted([parse_time_value(q['hp-x0']), parse_time_value(q['hp-x1'])])
            except ValueError:
                pass  # ignore a brush that does not parse
        body = render_latency(width, window).encode()  # <svg class="hp" ...> per the spec
        self.send_response(200)
        self.send_header('Content-Type', 'text/html; charset=utf-8')
        self.send_header('Vary', 'HX-Request, HX-Request-Type')
        self.end_headers()
        self.wfile.write(body)
```

### Server: Go

With hyperplot, `hx.Size`, `hx.Selected` and `hx.Brushed` read the
parameters:

```go
mux.HandleFunc("GET /charts/latency", func(w http.ResponseWriter, r *http.Request) {
	width, _ := hx.Size(r, 640, 0) // keep the height on the server
	chart := latencyChart(width, 320)
	if b, ok := hx.Brushed(r); ok {
		if t0, t1, err := b.Times(); err == nil {
			chart.X.TimeDomain = [2]time.Time{t0, t1}
		}
	}
	svg, err := chart.Render()
	if err != nil {
		w.WriteHeader(http.StatusNoContent) // keep the last good chart
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(svg)
})
```

### Server implementations

| Server | Language | Level |
|---|---|---|
| [hyperplot](https://github.com/ironystock/hyperplot) (the reference) | Go | 3 |
| [the server guide's example](../docs/implementing-a-server.md) (line charts on a time axis) | Python, standard library | 3 |
| [`examples/python`](../examples/python/) (every fixture but `markers-time`, whose forms are optional, `above-time`, whose `g.hp-marks.hp-above` is optional, `dot-keys-xy`, whose point classes, `data-hp-key` and row `p` are optional, `keyorder-xy`, whose payload field `ko` is optional, `bar-keys-band` and `dot-keys-x`, whose `data-hp-key` and entry keys are optional, and `multiples`, as it aligns no panels yet; pages with lines, grouped bars, SSE) | Python, standard library | 3 |
| [`examples/node`](../examples/node/) (every fixture but `markers-time`, whose forms are optional, `above-time`, whose `g.hp-marks.hp-above` is optional, `keyorder-xy`, whose payload field `ko` is optional, `bar-keys-band`, whose `data-hp-key` and entry keys are optional, and `multiples`, as it aligns no panels yet; pages with lines, grouped bars, SSE) | Node, `node:` built-ins | 3 |

To add yours, check it against the
[conformance fixtures](../spec/conformance/README.md) with
[hpcheck](../spec/hpcheck/README.md) and open a pull request.

## Attributes

Both attributes are container attributes: the extension finds the nearest
element at or above the one in question that carries it. They accept htmx's
spellings: `data-hx-plot:…` (or `htmx.config.prefix`), and
`htmx.config.metaCharacter` in place of `:`. Tuning is configuration, not
attributes (see [Config](#config)).

### `hx-plot:autosize`

On the element whose content box sizes the chart, usually the swap target.
Requests whose target is this element or inside it carry `hp-w`, its content
width in CSS px, and the element dispatches `htmx:plot:resize` when its width
changes by 8 px or more. With `hx-plot:autosize="both"` they also carry `hp-h`
and height changes count; use it only when CSS sets the element's height,
because a wrapper as tall as its chart would grow on every request.

### `hx-plot:brush`

On an ancestor of the charts that may be brushed (needs `hx-plot-brush.js`).
Only charts whose x axis is a time or linear scale can be brushed, not a
log one. A mouse or
pen drag of at least 4 px across the plot, or Shift+ArrowLeft/ArrowRight and
Shift+Home/End from a keyboard point followed by Enter, dispatches
`htmx:plot:brush`. Escape cancels. Touch drags keep scrubbing the tooltip.

## Request parameters

The extension adds these in `htmx_config_request`. It never replaces a value
the request already has, in its body (form values, `hx-vals`) or in its URL.

| Parameter | Sent | Value |
|---|---|---|
| `hp-w`, `hp-h` | on requests that target an `hx-plot:autosize` element or something inside it | content width (and, for `both`, height) in CSS px |
| `hp-chart` | with a select or brush | the chart's id |
| `hp-x` | with a select | the selected row's key: a time (`2026-03-03T14:10:00Z`), a number or a category |
| `hp-y` | with a select, when the row has a second key | that key, `ky`: the group of a treemap's leaf, the row of a heatmap's cell |
| `hp-series` | with a select, when known | the series name |
| `hp-key` | with a select, when the point has one | the point's own key (a dot's or a bar's, such as a Go `Dot`'s, `Bar`'s or `Waterfall`'s `Keys` entry), any string |
| `hp-x0`, `hp-x1` | with a brush | the range's ends, as times or numbers (servers must order them) |

## Headers

The extension reads and sends no headers of its own. The exchanges it
takes part in use htmx's:

| Header | Direction | Use |
|---|---|---|
| `HX-PTag` | both | with htmx's `hx-ptag` extension: the server answers `304` while a polled chart is unchanged |
| `HX-Push-Url` | response | a zoom names the page URL for its range, so it can be bookmarked and Back undoes it |
| `Vary: HX-Request, HX-Request-Type` | response | on a URL that serves either a page or a fragment |

## Events

| Event | Target | Bubbles | `detail` |
|---|---|---|---|
| `htmx:plot:resize` | the `hx-plot:autosize` element | no | `{width, height}` |
| `htmx:plot:select` | the `svg.hp` | yes | `{chart, x, series, index, ctrlKey, metaKey, shiftKey, altKey}`, plus `y` when the row has a second key and `key` when the point has one |
| `htmx:plot:brush` | the `svg.hp` | yes | `{chart, x0, x1}` |

A select's `key` is the point's own key, when its server writes one: in a
scatter plot the payload row's `p`; in a chart with lines, areas or bars,
whose rows are x values, the key of the clicked series' entry in the row,
or, for a click off the series or Enter, of the one entry in the row that
has a key, counting only the series the page's CSS shows (none when there
are two). Without one the detail has no `key`. `x` stays the row's x key.
A select's `y` is the row's second key, `ky`, such as the group of a
treemap's leaf, whose name alone may stand in several groups, or the row of
a heatmap's cell, whose `x` is the column.

`ctrlKey`, `metaKey`, `shiftKey` and `altKey` are those of the click or
keydown that made the select. Ctrl+Enter and Cmd+Enter select, with
`ctrlKey` or `metaKey` set, like a Ctrl- or Cmd-click (since v0.19.0);
Enter held with Alt is the browser's and selects nothing, so for Enter
`altKey` is never true.
They are not sent as parameters. A page that leaves a modified click to
the browser, or keeps it for a gesture of its own, checks them in the
trigger's filter:

```html
<!-- A plain click or Enter loads the detail; a click with a modifier key held does not. -->
<div hx-get="/detail" hx-target="#detail"
     hx-trigger="htmx:plot:select[!(detail.ctrlKey || detail.metaKey || detail.shiftKey || detail.altKey)] from:#latency"></div>
```

htmx compiles a trigger filter with `new Function`, as it does `hx-on`, so
under a strict Content Security Policy (below) a script file does the same
by stopping the event before it reaches the trigger:

```js
document.addEventListener('htmx:plot:select', (e) => {
  const d = e.detail
  if (d.ctrlKey || d.metaKey || d.shiftKey || d.altKey) e.stopPropagation()
}, true) // capture: before the element whose hx-trigger listens
```

They go through htmx, so `htmx.config.metaCharacter` applies to their names,
`logAll` logs them and `hx-on::plot:select="…"` works. Without htmx they are
plain `CustomEvent`s.

Under a strict Content Security Policy (`script-src 'self'`, as the
[htmx guide](../docs/htmx.md#content-security-policy) recommends),
`hx-on` does not run: htmx 4.0.2 compiles its code with `new Function`,
which needs `'unsafe-eval'`. Use `hx-trigger="htmx:plot:select"` on an
ancestor, or `addEventListener('htmx:plot:select', …)` in a script file,
instead.

## Config

Set page defaults in `htmx.config.plot` (for example in the `htmx-config`
meta tag: `{"plot":{"slide":false}}`), and per request with `hx-config` on
the polling or `hx-sse:connect` element: `hx-config="plot.slide:false"`.

| Key | Default | |
|---|---|---|
| `slide` | `true` | slide a moved time window; `false` snaps it |
| `follow` | `true` | a table scrolled to its newest row stays there |
| `keepOpen` | `true` | morphs never open or close a `<details>` holding a table |
| `duration` | `350` | slide (and tween) duration in ms |
| `easing` | `"ease-out"` | slide (and tween) timing function, any CSS easing; anything else (`"easeOutCubic"`) counts as the default |
| `strings` | `{"noData": "no data", "range": "{0} to {1}"}` | the extension's own words, for announcements |

Motion stops with `prefers-reduced-motion: reduce` and during view
transitions.

## Styling

`hx-plot.css` gives the tooltip (`div.hp-tip`, `position: fixed`) a
`z-index` of 1000, so it is drawn over most of the page. If the page has
a sticky header or nav at a lower `z-index`, a tooltip near the top of
the viewport covers it; lower the tooltip's `z-index` below the header's
in a rule loaded after `hx-plot.css`:

```css
.hp-tip { z-index: 10 } /* below a header at z-index 20 */
```

A keyboard tooltip follows its point as the page scrolls and hides while
the point is off screen, so it never sits at the viewport's edge over
unrelated content.

With a sticky header, also set the page's `scroll-padding-top` to the
header's height (which also keeps in-page links and focused elements from
scrolling under it):

```css
html { scroll-padding-top: 57px } /* the sticky header's height */
```

The extension reads it from the root element and treats the band above
it as covered: no tooltip is placed there (it goes below its point
instead), and a keyboard tooltip hides while its point, or in modes `x`
and `band` the whole plot, is under the header, as it does off screen. A
chart in an open dialog or popover ignores it: the dialog covers the
header. A
percentage is of the viewport's height; `auto`, the default, is 0. Use a
plain length or percentage: a `calc()` that mixes the two counts as 0.

## Keyboard and accessibility

| Input | Read values | Select | Brush |
|---|---|---|---|
| mouse, pen | hover | click | drag |
| keyboard | Arrow, Home, End; in a grid also Ctrl+Home, Ctrl+End | Enter (also with Ctrl or Cmd) | Shift+Arrow, Shift+Home/End, then Enter |
| touch | tap, sideways scrub | second tap on the active point | no |

Each keyboard step, and a keyboard range, is announced through a visually
hidden `role="status"` region; refreshes are never announced, and neither
is what the page's CSS hides (see "Hidden points" above). Offer plain
HTML equivalents for gestures (a link per table row, a from/to form), and
have the server update a polite live region after a gesture: see
[spec.md §5.5](../spec/spec.md#55-equivalents-in-plain-html).

## Notes

- All text from the server is inserted with `textContent`. Styles are set
  through the CSSOM and the Web Animations API, so pages can use a strict
  `Content-Security-Policy` (`script-src 'self'; style-src 'self'`).
- Charts and autosize elements inside `hx-ignore` are left alone.
- One global, `globalThis.hyperplot`, guards against loading the script twice
  and is how the companion scripts find it.
- `hyperplot.tween.force = true` makes `hx-plot-tween.js` tween in every
  browser (a test hook).
- The tooltip takes no pointer events (`pointer-events: none`, since
  v0.19.0), so a click where it lies reaches the chart under it. A pointer
  that rested on a point can still move onto the tooltip and stay there
  (WCAG 1.4.13): the extension compares the pointer with the tooltip's
  box.

## Migration

From `hyperplot.js` 0.1.0, which was never published:

| 0.1.0 | 0.2.0 |
|---|---|
| `hyperplot.js`, registered as `hyperplot` | `hx-plot.js`, registered as `plot` (list `plot` in `htmx.config.extensions`) |
| `data-hp-autosize` | `hx-plot:autosize` |
| `hp:resize` | `htmx:plot:resize` |
| `"morphIgnore":["data-htmx-powered","open"]` in the page's htmx config | not needed: the extension keeps a table's `<details>` open |

There are no aliases for the old names. Charts rendered before spec 1
(`data-hp=""`) still get tooltips and keyboard reading, but no slide, row-key
carry-over or gestures.

## Size

Measured in bytes with terser 5.36 (`-c -m`) and `gzip -9` by `npm run size`,
against the budgets in `build.mjs`:

| File | Minified (budget) | Minified + gzip (budget) |
|---|---|---|
| `hx-plot.js` | 22,304 (22,528) | 9,448 (9,728) |
| `hx-plot-brush.js` | 3,280 (4,096) | 1,692 (2,048) |
| `hx-plot-tween.js` | 1,856 (2,048) | 1,023 (1,024) |
| `hx-plot-marks.js` | 1,733 (2,048) | 971 (1,024) |

Every script is within its budget, and CI runs the check. The core's
budget was raised from 13,312 and 5,632 on 2026-11-29 rather than cut by
about a quarter, and to 22,528 and 9,728 on 2026-12-23 for charts
without axes (hover mode `el`), dot symbols and the marks planned next;
trimming it is still on the roadmap
([DESIGN.md, "Size budget"](../docs/DESIGN.md#size-budget)).

## Development

From this directory (from the repository root, `make client`):

```sh
node --test
```

No dependencies are needed. `hx-plot.test.mjs` covers the pure helpers;
`dom.test.mjs`, `el.test.mjs`, `grid.test.mjs`, `swap.test.mjs`,
`brush.test.mjs`, `tween.test.mjs` and `marks.test.mjs` run the scripts against the small fake browser in
`fakedom.mjs` (registration and the allow-list, attributes, autosize,
pointer and keyboard, hidden points, select, swaps, brushing, tweens,
keyed marks); `conformance.test.mjs` runs every client expectation of
`spec/conformance`.

The real-browser tests in `browser/` drive an installed Chrome through
`playwright-core`, a dev-only dependency. `extension.browser.mjs` uses static
test pages (gestures, the client without htmx, SSE, the tween);
`htmx.browser.mjs` runs the extension's hooks under the real htmx 4.0.2 on
static pages (Back with `hx-history-cache` and after a boosted link,
innerHTML and outerHTML swaps of a focused chart, `transition:true`,
`hx-ptag` 304s, the `data-hx-plot` spelling with a metaCharacter, live
tables, a chart in a modal dialog, the brush); `edges.browser.mjs` covers
edge cases found in review (marks through settle delays and view
transitions, a module htmx, `hx-targets`, a polled chart in a dialog, a bad
easing, `hx-history-cache` under a strict CSP, transformed dialogs, the client
without htmx on added content, a cancelled tween, a brush across a slide,
the band highlight, a hoverable tooltip that takes no pointer events); `above.browser.mjs` checks, on
the `above-time` fixture's frames, that a dot in `g.hp-marks.hp-above`
takes the pointer over the x axis line, and that the morph keeps the
series and its dots there when `g.hp-rules` appears and goes beside it;
`hidden-points.browser.mjs` checks, on a 300-dot scatter plot with a CSS
filter checkbox, that hidden dots are skipped by the pointer, the keyboard
and select, that a select carries the point key, that a chart whose dots
a script filter all hides leaves the tab order until one shows again, and
that of two coincident dots the one painted on top takes the pointer, and
reports what the visibility checks cost a pointer move;
`select-keys.browser.mjs` checks, on the `dot-keys-x` and `bar-keys-band`
fixtures under htmx, that a click on a dot of a line-and-dot chart and
Enter on a bar chart send the entry's point key as `hp-key`, that a
Ctrl-click, Shift+Enter and Ctrl+Enter set their flags in the detail and
in no parameter, and that the recipes above (a trigger filter, a capture
listener) leave a modified click alone;
`marks.browser.mjs` checks `hx-plot-marks.js` on a 390 px wide shot-flow
chart (a line with keyed shot and goal dots a minute apart): every keyed
dot selects at its centre, a touch tap 20 px off selects, a click up the
column selects the row with no key, `data-hp-active` follows the pointer
and the keyboard and survives a morph but not a history-cache copy, and
the tooltip does not catch a click;
`symbols.browser.mjs` checks dots drawn as symbols: the pointer, the
keyboard, select and a CSS filter treat them as circles, the tooltip key is
painted as the symbol (in forced colours too), a morph that changes symbols
draws nothing half way, a slide never scales one, the client still finds
each where `hx-plot-tween.js` runs, and `hx-plot-marks.js`
marks and selects one in mode `x`;
`heatmap.browser.mjs` checks a heatmap: every cell by the pointer, touch and
the grid's keys, a morph that adds a column, a phone's width, the contrast
of values printed on each step, and the released v0.20.0 client on the same
chart (skipped where the git tag is not there);
`radar.browser.mjs` checks radars and unit charts: the spokes and rows by
pointer and keys, the series a click names where outlines cross, on a wash
and between icons, a morph, forced colours, a phone's width, and the
released v0.20.0 client on the same charts (skipped as above);
`el.browser.mjs` checks hover mode `el` on pies, treemaps and small
hand-written charts: what lies under the pointer beside labels, holes and
edges, the outline in both themes and in forced colours, touch, the keys,
and swaps under a resting pointer;
`horizontal.browser.mjs` checks horizontal charts and funnels on a phone:
long names stay inside, a swipe down a chart scrolls the page, and a tap or
the pointer beside a bar reads its row;
`bullet.browser.mjs` checks bullets and gauges, and `comparison.browser.mjs`
dumbbells, slope charts and diverging bars: what lies under the pointer, a
morph that keeps the elements and glides, forced colours, and text that
stays inside the chart on a phone;
`log.browser.mjs` checks log axes, which the client has no code for: hover,
keys and select on both, a slide and a brush beside a log y axis, and
neither on a log x axis.
`tables.browser.mjs`, `slide.browser.mjs`, `dashboard.browser.mjs` and
`dashboard-a11y.browser.mjs` build and run the Go dashboard.
`recipe-sse-events.browser.mjs` runs the sse-events recipe (a named SSE event
makes the alerts panel fetch, also after the stream element is replaced), and
`recipe-errors-noswap.browser.mjs` the errors-noswap recipe (the chart survives
a 5xx, a timeout, a 204 and a stopped server, and the status line updates).
`recipe-small-multiples.browser.mjs` runs the small-multiples recipe (four
panels line up and move their shared axis together, and a brush of one zooms
all).
`showcase.browser.mjs` drives every control of the showcase's two pages.
`examples.browser.mjs` opens every example but `basic` and the variants, and
`variants.browser.mjs`, `variants-shapes.browser.mjs`,
`variants-parts.browser.mjs` and `variants-comparisons.browser.mjs` the pages
of the variants, and each checks that nothing fails, that the charts are
drawn and that one update or gesture works.
`tutorial-stream.browser.mjs` assembles the Python server of
[Implementing a server](../docs/implementing-a-server.md) from its Markdown and
runs its polling page and its SSE page (`/live`).

```sh
npm ci
npm run test:browser
```

Set `CHROME_PATH` when Chrome is not at its usual install path and
`HP_BROWSER_TMP` to choose where Chrome profiles go; `browser/harness.mjs`
lists the other settings. `npm run size` minifies and gzips each script and
checks it against its budget, and `npm run build` writes the `.min.js` files
with source maps; both run terser through `npx` (or the command in `TERSER`),
so the package declares no minifier.

MIT licensed.
