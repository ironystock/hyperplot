# Shot map

A hockey shot map: one game's shots as dots over an NHL rink, the whole
rink and its attacking half. hyperplot has no rink. This recipe builds
one from `Shape` marks (lines, arcs, circles and rounded rectangles in
feet), and its `rink.css` colours each group of markings. Copy both.

| Whole rink | Whole rink, dark | Attacking half |
|---|---|---|
| ![Shots and goals over an NHL rink](preview/rink.svg) | ![The same shot map in the dark palette](preview/rink-dark.svg) | ![The attacking half of the rink with its shots](preview/half.svg) |

The pictures are standalone files: they carry the theme's CSS but not
`rink.css`, so the markings show in one grey (the theme's axis ink) and
the face-off spots as a faint wash. On the page each group takes its
own colour.

## Run

```sh
go run ./examples/recipes/shot-map            # http://localhost:8080
go run ./examples/recipes/shot-map -addr :9000
go run ./examples/recipes/shot-map -out out/shot-map   # static files, the same bytes every run
```

The charts draw no times, so the clock flags every recipe takes (`-now`,
`-speed`, `-utc`; see the [recipes index](../README.md#run)) are checked
and change nothing.

`-out DIR` writes one page per scheme (`index.html`, `light.html`,
`dark.html`), whose Scheme links name each other's files, with the
stylesheets and `hx-plot.js` under `static/`, and exits.

## What to look at

1. The circles are round and the rink keeps its proportions (200 by
   85 ft, its half 100 by 85) in both charts: `Chart.EqualScale` makes
   a foot as many pixels across the rink as along it. Inspect a chart: `data-hp-plot` is the plot box it settled
   on, centred in the chart, and each chart's size is picked so that
   little is left around it.
2. Inspect the markings: each group is one
   `<path class="hp-shape hp-xa red">` (or `blue`, `crease`, `faceoff`…)
   in `g.hp-annot`, under the dots. The ice, the creases' light blue and
   the face-off spots are filled (`hp-shape-fill`). No marking has an id,
   a `<title>` or a tooltip: the rink is decoration, and the pointer
   passes through it to the shots.
3. The goal lines stop at the boards: at x = ±89 ft the rounded corners
   have already begun, so `rink()` draws each as a chord about ±36.75 ft
   long.
4. The half rink is the same `rink()` and the same shots with
   `X.Domain` 0 to 100. The three long shots from the far half keep their
   coordinates; the plot's clip crops them, and they are left out of its
   table and its tooltips.
5. Hover a shot or focus a chart and press the arrow keys: the tooltip
   and keyboard read the shots, never the rink.
6. Click **Dark**: the ice, the lines and the dots switch palettes. The
   chart's surface is the ice's colour, so the dots' rings and the
   tooltip match it.
7. Emulate a contrast theme: devtools, Ctrl+Shift+P, "Show Rendering",
   then "Emulate CSS media feature forced-colors: active". Every marking
   takes the system's text colour and the ice a faint wash, because
   `rink.css` keeps its colours inside `@media (forced-colors: none)`.

## Key code

| What | Where |
|---|---|
| The rink as `Shape` marks, one per group of markings, in feet | `main.go`: `rink` |
| The rule book's numbers, with the rule each comes from | `main.go`: the constants above `rink` |
| The goal line as a chord of the corner | `main.go`: `goalLineY` |
| `EqualScale`, fixed domains, hidden axes, `X.NoLine` | `main.go`: `shotMap` |
| The half rink: the same chart with `X.Domain` 0 to 100 | `main.go`: `halfRink` |
| An ice-coloured surface: `Theme.CSS()` in place of `Stylesheet()` | `main.go`: `rinkTheme`, `routes` |
| Each group's colour, light and dark, and the line widths | `rink.css` |

## How it works

### The rink

`rink()` returns thirteen `Shape` marks, drawn in order: the ice and the
creases' fill first, the boards last. Each has an author class
(`Class`) that `rink.css` styles, and the boards carry a `Label`, which
adds "Drawn over an NHL rink." to the chart's description. The numbers
are from the NHL's
[Official Rules 2024-2025](https://media.nhl.com/site/asset/public/ext/2024-25/2024-25Rules.pdf),
Rules 1 and 2 and the diagrams before them, with the origin at centre
ice:

| Marking | Class | Rule |
|---|---|---|
| Boards: 200 × 85 ft, corners of radius 28 ft | `ice` (filled), `boards` | 1.2 |
| Goal lines 11 ft from the ends (x = ±89); blue lines 64 ft out from them (x = ±25); the centre line | `goal`, `blue`, `red` | 1.5 |
| Goal crease: sides 1 ft outside each post (y = ±4), joined by an arc of radius 6 ft about the centre of the goal line, which they meet √20 ≈ 4.47 ft out (the rule's 4 ft 6 in) | `crease`, `crease-area` (filled) | 1.7 |
| Goalkeeper's trapezoid: from 8 ft outside each post on the goal line (y = ±11) to 11 ft outside on the end boards (y = ±14) | `trapezoid` | 1.8 |
| Centre circle, radius 15 ft, and its 12 in spot | `center`, `center-spot` (filled) | 1.9 |
| End zone circles, radius 15 ft, 20 ft from the goal lines and 44 ft apart (±69, ±22), with their hash marks (2 ft long, 5 ft 7 in apart) | `faceoff` | 1.9 |
| Face-off spots, 2 ft across: the end zone ones and four in the neutral zone, 5 ft from the blue lines (±20, ±22) | `spot` (filled) | 1.9 |
| Nets: posts 6 ft apart, the frame 40 in deep, drawn with rounded back corners | `net` | 2.1, frame diagram |

Left out: the L-shaped marks beside the end zone spots, the 5 in marks
inside the crease, the centre line's interval markings and the
referee's crease. Add them as more figures if you need them. The
goalkeeper's trapezoid is optional: drop the `trapezoid` mark from
`rink()` to leave it out.

### Equal scale

Without `EqualScale` the plot box is whatever the margins leave, and a
200 × 85 ft rink stretches to fit it. With it, `Render` lays the chart
out as usual and then shrinks the plot along one axis until a foot spans
the same pixels both ways, centred in the space it leaves. It needs
fixed `X.Domain` and `Y.Domain`, which also keep the rink in place
whatever the shots. A shape's radius scales by each axis, so without
`EqualScale` a circle is drawn as the ellipse the axes imply.

`Width` and `Height` stay as given, so pick a size near the rink's
aspect, as `fullRink` and `halfRink` do, or the plot sits in a
letterbox. That includes `hx-plot:autosize`: drawn at the box's width
with a fixed height, an equal-scale chart letterboxes.

### Colours

The core stylesheet strokes a shape in the axis ink and fills a filled
one with a faint wash. `rink.css` overrides both per class with
three-class selectors (`.hp .hp-shape.red`), which beat the core's two in
any order ([spec §3.4](../../../spec/spec.md#34-presentation)). An
outline sets `stroke`; a filled shape sets `fill` and `fill-opacity`.
Every colour rule sits inside `@media (forced-colors: none)`, so in a
contrast theme the core's `CanvasText` rules stand. The inks are chosen
for at least 3:1 against the ice, light and dark, and the test measures
them. The crease's light blue is a wash under the lines, not an ink.

The ice is the theme's surface: `rinkTheme()` is `DefaultTheme()` with
`Light.Surface` and `Dark.Surface` set to ice colours, served as
`rink-theme.css` in place of `hx-plot.css`. The dots' rings, the labels'
halos and the tooltip paint with the surface, so they match the ice.
The tooltip lives outside the chart and declares its own tokens, so a
page rule can't reach it; a theme's `CSS()` does, in both schemes. The
theme's `Axis` is darkened to 3:1 against the ice too: it is the
markings' ink wherever `rink.css` is missing, such as in a standalone
file, and nothing else on these charts uses it, since their axes are
hidden.

For a stream overlay (OBS), leave the page's background transparent:
`rink.css` fills only the ice inside the boards, so the corners outside
them show the scene.

## Tests

```sh
go test ./examples/recipes/shot-map
go test ./examples/recipes/shot-map -update   # rewrite preview/
make golden   # every golden file and preview, after a renderer change
```

They check the page in each scheme (the `data-theme` attribute, the
current link, that untrusted values are dropped), the CSP header,
well-formed charts with no `style` or `on*` attributes, the rink's
thirteen paths in order with their classes, equal pixels per foot both
ways with little letterbox, the side of the goal line each crease, net
and trapezoid is on, the rule book's numbers against each other, every
shot on the ice, `rink.css`'s inks at 3:1 against the ice in both
schemes and its colour rules inside `@media (forced-colors: none)`, the
stylesheets, the static export (the same bytes every run) and that the
previews are current. The browser test (`client/browser/examples.browser.mjs`)
opens the page, checks the markings' colours, and that under forced
colours they take the system's.
