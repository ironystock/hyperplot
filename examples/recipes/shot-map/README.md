# Shot map

A hockey shot map: one game's shots as dots over an NHL rink, the whole
rink and its attacking half, and a season's shots binned into a heat
map on the same rink. hyperplot has no rink. This recipe builds one from
`Shape` marks (lines, arcs, circles and rounded rectangles in feet), and
its `rink.css` colours each group of markings. Copy both.

| Whole rink | Whole rink, dark | Attacking half |
|---|---|---|
| ![Shots and goals over an NHL rink](preview/rink.svg) | ![The same shot map in the dark palette](preview/rink-dark.svg) | ![The attacking half of the rink with its shots](preview/half.svg) |

| Heat map | Heat map, dark | Overlay (display only) |
|---|---|---|
| ![A season's shots counted in 5 ft cells over the rink, in five steps of blue](preview/heat.svg) | ![The same heat map in the dark palette](preview/heat-dark.svg) | ![One game's shots as dots over the season's shots in 10 ft cells, on the attacking half](preview/overlay.svg) |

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
   and keyboard read the shots, never the rink. The goals are diamonds
   (`Dot.Symbol`), so they stand out by form as well as by colour, and so
   is their key in the legend and in the tooltip.
6. Click **Dark**: the ice, the lines and the dots switch palettes. The
   chart's surface is the ice's colour, so the dots' rings and the
   tooltip match it.
7. Emulate a contrast theme: devtools, Ctrl+Shift+P, "Show Rendering",
   then "Emulate CSS media feature forced-colors: active". Every marking
   takes the system's text colour and the ice a faint wash, because
   `rink.css` keeps its colours inside `@media (forced-colors: none)`.
8. The heat map: a season's 1,200 shots counted in 5 ft cells. Each
   bin with shots is one `<path class="hp-cell hp-qN">`, coloured by its
   step of the ramp; a bin with none is not drawn, so the ice shows
   through. The legend shows the five steps and their ranges ("< 5",
   "5–10" … "≥ 20") in place of a series entry.
9. Inspect the heat map's markings: the ice and the creases' fill are
   still in `g.hp-annot`, under the cells, but every line is in
   `g.hp-overlay`, after `g.hp-marks`, so it shows over the opaque cells.
10. Hover a cell, or focus the heat map and press the arrow keys: each
    cell reads as its x and y ranges and its count, with no colour key
    (the ramp, not a series colour, says how hot it is). At this size a
    cell is about 15 px wide, so the pointer reaches it anywhere.
11. The last chart is tonight's shots over the season's, for display
    (a stream overlay), and its title says so. The pointer and the keys
    reach cells and dots alike, so a shot near a cell's centre reads in
    the cell's place: read the data from a chart of cells only or dots
    only. Its shots are teal rather than the shot map's blue, which would
    sink into the blue ramp.

## Key code

| What | Where |
|---|---|
| The rink as `Shape` marks, one per group of markings, in feet | `main.go`: `rink` |
| The rule book's numbers, with the rule each comes from | `main.go`: the constants above `rink` |
| The goal line as a chord of the corner | `main.go`: `goalLineY` |
| `EqualScale`, fixed domains, hidden axes, `X.NoLine` | `main.go`: `shotMap` |
| Goals as diamonds beside the shots' circles: `Dot.Symbol` | `main.go`: `shots` |
| The half rink: the same chart with `X.Domain` 0 to 100 | `main.go`: `halfRink` |
| An ice-coloured surface: `Theme.CSS()` in place of `Stylesheet()` | `main.go`: `rinkTheme`, `routes` |
| Each group's colour, light and dark, and the line widths | `rink.css` |
| A season's shots, deterministic | `main.go`: `seasonShots` |
| `BinXY`, `NiceThresholds` and `Cells` | `main.go`: `heatCells` |
| The rink's lines over the cells: `Shape.Over` | `main.go`: `heatRink` |
| The heat map for reading, cells only, 5 ft | `main.go`: `heatMap` |
| Cells and dots on one chart, for display, 10 ft | `main.go`: `heatOverlay` |
| A ramp whose first step shows on the ice | `main.go`: `rinkTheme` |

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

### The heat map

`plot.Cells` draws a grid of square cells, each coloured by its value
in steps; the caller bins. `heatCells` does it in three calls:

1. `plot.BinXY(xs, ys, x0, y0, size, cols, rows)` counts the shots in
   each cell, row by row from the bottom. A cell with no shots is NaN,
   not 0, and `Cells` leaves it out: not drawn, no tooltip, no table
   row. To draw empty cells as zero, replace NaN with 0.
2. `plot.NiceThresholds(counts, 5)` picks four round edges, so five
   steps of equal width (here 5, 10, 15, 20; the overlay asks for four
   steps, 20, 40 and 60, since a fifth would hold no cell). The steps
   decide the
   colours, so a live chart must not recompute them every frame, or a
   cell would change colour while its count did not: run it once per
   period (a season, or last season's counts) and pass the result to
   every frame.
3. `plot.Cells{X0, Y0, Size, Cols, Values, Thresholds}` draws them.
   With a fixed `X.Domain`, a domain edge inside the grid must fall on
   one of its lines, so that no cell straddles it: the half rink's 0 does,
   on a grid from 0 here (or from −100 at 5 or 10 ft).

For a rate rather than a count (goals per shot, say), bin the goals and
the shots, then `plot.Ratio(goals, shots, 3)`: a cell with fewer than 3
shots is left empty, so one goal from one shot doesn't read as the
hottest, and a cell with shots but no goals is 0%, not empty. Pass a
`Format` that writes a percentage, and `Texts` for a cell's tooltip
("25%; Goals 3; Shots 12").

The cells are opaque (the stylesheet fills each step from its
`--hp-seq-N` token), so a marking drawn under them disappears.
`heatRink()` is `rink()` with `Over` set on every line: those go in
`g.hp-overlay`, over the cells, clipped to the plot like the marks. The
ice and the creases' fill stay under the cells, where they show through
the empty ones. Lines drawn `Over` cross dots too, so keep them thin.

The cells are square, so in the rounded corners they overhang the
boards, and the overlay's 10 ft rows (from −45 to 45 ft, centred on the
slot) overhang the side boards a little; the plot's clip trims them.

**Reading or display.** The pointer and the keyboard reach a cell at its
centre: the pointer finds the nearest centre within 12 px. On the whole
rink at 5 ft a cell is 15.5 px wide, so the pointer reaches it anywhere;
at 10 ft on the half rink cells are 46 px, and the pointer misses their
corners (each cell's native `<title>` still names it there). On a chart
with dots too, the pointer and the keys reach cells and dots alike, and
a shot near a cell's centre reads in its place. So a chart to read shows
cells or dots; one with both, like the last chart here, is for display.

**Live.** Every drawn cell adds its path, its tooltip row and its table
row to every frame: about 380 bytes before compression, measured on
these two charts (the heat map's 172 cells are 65 of its 72 KB). For a
live overlay, use 10 ft cells (at most 20 × 9 = 180 on the whole rink,
about 68 KB of cells, against 680 at 5 ft, about 260 KB), poll with
content tags so unchanged frames aren't sent again, and leave the tween
companion out: it reads every cell's path on each swap.

**Colours.** The ramp is the theme's `Sequential`, seven blues, light to
dark on a light surface and the reverse on a dark one. `rinkTheme()`
darkens the light ramp's first step: the default's is 1.13:1 against
the ice, and the lowest cells need 1.2:1 to show. The overlay pins its
shots to teal (`Slot: 3`), since the shot map's blue would sink into the
ramp; its goals keep their orange. Red would not do: the face-off spots
are red dots, drawn over everything. The blue lines cross the ramp's
blues where they meet the hot cells; on this rink they run where few
shots are.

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
shot on the ice (the game's and the season's), `rink.css`'s inks at 3:1
against the ice in both schemes and its colour rules inside
`@media (forced-colors: none)`, the ramp against the ice (each step 8
L* from the last, the first 1.2:1 against the surface), the heat maps
(the washes under the cells and the lines over them, one cell per bin
with shots, the thresholds, rows with no colour key, cells only on the
chart for reading, each within the pointer's reach, and the overlay's
warm slots and "display only"), the stylesheets, the static export (the
same bytes every run) and that the previews are current. The browser
test (`client/browser/examples.browser.mjs`) opens the page, checks the
markings' colours, that under forced colours they take the system's,
and that the heat map's cells fill opaque from the ramp with the lines
over them.
