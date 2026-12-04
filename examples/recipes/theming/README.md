# Theming

The same charts in two palettes, each light and dark: the default theme
and a custom one built from it with `Theme.CSS()`, switched with plain
links. A third chart colors its series from the page's own stylesheet
instead, through author classes (`Class`).

| Brand palette, light | Brand palette, dark |
|---|---|
| ![Requests by region in the brand palette, light](preview/brand-light.svg) | ![The same chart in the brand palette, dark](preview/brand-dark.svg) |

## Run

```sh
go run ./examples/recipes/theming            # http://localhost:8080
go run ./examples/recipes/theming -addr :9000
go run ./examples/recipes/theming -now 2026-03-03T14:00:00Z -utc   # a fixed start, times in UTC
go run ./examples/recipes/theming -out out/theming -now 2026-03-03T14:00:00Z -utc   # static files, the same bytes every run
```

`-now` starts the clock at that instant and keeps it running (at `-speed`,
default 1); `-utc` draws times in UTC instead of the local zone. The
[recipes index](../README.md#run) lists the flags every recipe takes.

`-out DIR` writes one page per scheme and palette (`index.html`,
`light.html`, `dark.html`, `brand.html`, `brand-light.html`,
`brand-dark.html`), whose Scheme and Palette links name each other's
files, with the stylesheets and `hx-plot.js` under `static/`, and exits.

## What to look at

1. Click **Dark**, **Light** and **System**. The server writes
   `<html data-theme="dark">` (or nothing, for System); the charts' markup
   doesn't change, only the CSS custom properties they read.
2. Click **Brand**: the page loads `/static/brand.css` instead of
   `/static/hx-plot.css`. Slot 1 is now the page's own `--brand` color
   (the links use it too); the surface and ink are warmer; slots 2 to 8 are
   unchanged.
3. The first two charts use all eight series colors: lines in slots 1 to
   4, bars pinned to slots 5 to 8 with `Slot`.
4. The teams chart's lines are in slots 1 to 3 too, but each also has a
   `Class` (`team-tor`, `team-bos`, `team-mtl`), and `app.css` colors
   those classes. Click **Brand** and **Default**: the teams keep their
   colors while slot 1 changes on the regions chart. Click **Dark**: they
   switch to their own dark values. Inspect a line: its group is
   `<g class="hp-series hp-s1 team-tor">`, and its legend key and end dot
   carry the class too.
5. Hover a chart: the tooltip uses the same palette (`.hp-tip` reads the
   same tokens), and on the teams chart its keys carry the team classes,
   which `hx-plot.js` copies from the series groups.
6. Emulate a contrast theme: devtools, Ctrl+Shift+P, "Show Rendering",
   then "Emulate CSS media feature forced-colors: active". Text, grid and
   frame take the system colors; the series keep their colors so they stay
   apart, the team colors included.
7. Try `/?theme=nonsense&palette=../x`: unknown values fall back to the
   defaults and are never written into the page.

## Key code

| What | Where |
|---|---|
| `plot.DefaultTheme()`, change some tokens | `main.go`: `brandTheme` |
| A palette value of `var(--brand, #0b6bcb)` | `main.go`: `brandTheme`; `--brand` in `app.css` |
| `Theme.CSS()` served as a stylesheet | `main.go`: `routes` |
| `<html data-theme="…">` from `?theme=` | `main.go`: `page`, `render`; `page.html` |
| `-out`: a page per scheme and palette, links by file name | `main.go`: `export`, `exportFile` |
| `Slot: 5 + i` pins the bars' colors | `main.go`: `clientsChart` |
| `Class: "team-tor"` adds an author class to a series | `main.go`: `teams`, `teamsChart` |
| The author classes' colors, light and dark | `app.css`, at the end |
| The page's own colors follow `data-theme` too | `app.css` |

## How it works

Charts carry classes, never colors: each series is `hp-s1` … `hp-s8` and
marks use `currentColor`, so the stylesheet decides every color through the
`--hp-*` custom properties ([spec §3.4](../../../spec/spec.md#34-presentation)).
`Theme.CSS()` writes those properties for a light and a dark palette, the
switch on `prefers-color-scheme` and `data-theme`, and the forced-colors
rules ([CSS](../../../docs/DESIGN.md#css-themecss) in the design;
[Dark mode](../../../docs/htmx.md#dark-mode) in the htmx guide).

Keep the series order when you make your own palette: it is what keeps
adjacent series distinguishable for readers with color-vision deficiencies
([the default tokens](../../../docs/DESIGN.md#default-theme-tokens-validated-palette)).
Changing the surface, the ink and one brand slot, as here, is the safe
kind of change. `Theme.CSS` replaces any value that isn't shaped like a
color with the default, so even a palette from user input cannot inject
CSS.

A standalone file (`Chart.Standalone`, see
`examples/recipes/standalone-svg`) embeds the same CSS, which is how the
pictures above were made. There, `var(--brand, …)` has no page to read
from and uses its fallback.

### Author classes

A slot color belongs to a position in the palette; some colors belong to
the data, such as a team's. `Class` on a mark (or a `Sparkline`) adds
classes of your own after the `hp-*` ones, wherever that series' `hp-sN`
goes: the series group, its legend keys and its end dot; `hx-plot.js`
copies them onto the tooltip keys. Labels don't get them, and `Class`
doesn't change the chart's id. Names are ASCII letters, digits, `-` and
`_`, starting with a letter; `hp` and `hp-*` are hyperplot's, and
`Render` rejects them.

`.hp-sN` sets `color` with one class, so a one-class rule of yours would
win only by coming later. The recipe in `app.css` is two classes, which
wins in any order, and lists `.hp-tip` because the tooltip lives outside
the chart ([CSS](../../../docs/DESIGN.md#css-themecss) in the design,
[spec §3.4](../../../spec/spec.md#34-presentation)):

```css
:root { --team-tor: #00205b }
@media (prefers-color-scheme: dark) { :root:not([data-theme="light"]) { --team-tor: #8fb3ff } }
:root[data-theme="dark"] { --team-tor: #8fb3ff }
:is(.hp, .hp-spark, .hp-tip) .team-tor { color: var(--team-tor) }
```

The page owns these colors: the palette's color-vision and contrast
checks don't cover them, so check them yourself, light and dark. Under
forced colors they behave like slot colors, kept on marks, keys and end
dots. A standalone file has no page stylesheet, so a classed series shows
its slot color there; that is why the pictures above show only the
regions chart.

## Tests

```sh
go test ./examples/recipes/theming
go test ./examples/recipes/theming -update   # rewrite preview/
make golden   # every golden file and preview, after a renderer change
```

They check each combination of the links (the `data-theme` attribute, the
stylesheet, which links are current, that untrusted values are dropped),
the CSP header, well-formed charts with no `style` or `on*` attributes,
all eight slots on the page, the brand stylesheet's tokens and rules, the
teams chart's author classes on its groups, legend keys and end dots (and
none on the other charts), `app.css`'s team colors, light and dark, and
that the previews are current.
