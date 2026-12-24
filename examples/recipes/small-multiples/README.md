# Small multiples

One live chart per region, side by side on the same axes: spend by service
in four regions, with one legend, zoomed together.

## Run

```sh
go run ./examples/recipes/small-multiples            # http://localhost:8080
go run ./examples/recipes/small-multiples -addr :9000
go run ./examples/recipes/small-multiples -now 2026-03-03T14:23:00Z -utc -speed 30   # a fixed start, just before the axis moves
```

`-now` starts the clock at that instant and keeps it running (at `-speed`,
default 1); `-utc` draws times in UTC instead of the local zone. The
[recipes index](../README.md#run) lists the flags every recipe takes.

## What to look at

1. Compare heights across the panels: $50 is as high in LATAM as in the US,
   and 2:15 PM stands at the same place in every panel. LATAM uses no
   Network, and its other two lines keep their colors.
2. Run the third command above and wait a few seconds. The US starts a batch
   job at 14:25, its compute more than doubles, and the axis of all four
   panels moves from $100 to $200 in one update.
3. Drag across any panel. All four zoom to that range, the address bar and
   the status line follow, and Back undoes it. Without a mouse: Tab to a
   panel, mark a range with Shift and the arrow keys, and press Enter; or
   use the From and To fields.
4. Zoom into 14:11 to 14:16, where APAC's billing feed was quiet. Its panel
   stays, on the same axes, and says that it has no data in the range.
5. In devtools' Network panel, most polls are an empty `304`: the live window
   moves every 30 seconds, and the panels in between are the same bytes.
6. Narrow the window to a phone's width: the panels stack in one column.
7. With a screen reader, Tab moves from panel to panel: "Spend, US", then
   "Panel 2 of 4; the same time axis and the same spend axis in all 4
   panels." The arrow keys read that panel's values, and each panel has its
   own table.

## Key code

| What | Where |
|---|---|
| `plot.Align(charts, plot.ShareXY)`: the same domains, slots and margins | `main.go`: `charts` |
| `Slot` pinned per service, so that the page's legend knows the colors | `main.go`: `services`; `page.html`: `legend` |
| `LegendHide` and `DirectLabelsHide`: no legend per panel | `main.go`: `charts` |
| `Title` and `Description` name the panel and say that heights compare | `main.go`: `charts` |
| One polling element for all the panels | `page.html`: `figure-body`; `main.go`: `panels` |
| `hx.Tag` over the whole figure, seeded into `hx-ptag` | `main.go`: `panels`, `execute` |
| `hx-plot:brush` around the panels | `page.html` |
| A brush of any panel, or of no other chart | `main.go`: `brushed`, `isPanel` |
| The columns, one on a phone | `app.css`: `.panels` |

## How it works

`plot.Align` plans each chart as it would be drawn alone, and returns copies
with what they are to share written into their fields: one `X.TimeDomain`, one
`Y.Domain` that holds the largest region, one slot per service, and
`MinMargins` that fit the widest labels of any panel. The copies are ordinary
charts. Nothing in the markup ties them together, and the extension reads,
announces and selects in each as in any other
([DESIGN.md](../../../docs/DESIGN.md#small-multiples) has the rules).

The panels travel together, because a new shared domain is news for all of
them. An update that sent the US alone would leave three panels on the old
axis, which look comparable and are not. A page that must update one panel
at a time fixes `Y.Domain` itself.

The brush is the [brush-zoom recipe](../brush-zoom/)'s, on an element around
all the panels. They share an x domain, so a drag in any of them names the
same range, and the server checks only that `hp-chart` is one of its panels.

The legend is a list on the page. Its keys have the classes a chart's own
have (`hp-key hp-s1`), inside an element with class `hp`, which carries the
theme's colors, dark mode and forced colors included.

See [Small multiples](../../../docs/htmx.md#small-multiples) in the htmx
guide.

## Tests

```sh
go test ./examples/recipes/small-multiples
cd client && node --test --test-timeout=180000 browser/recipe-small-multiples.browser.mjs   # needs Chrome and npm ci
```

The Go tests check that every answer has four panels with one plot, one x and
one y domain, that each has its own name, place, table and colors, that the
batch job moves the shared axis while polls in between are `304`s, that the
range without APAC data still draws four panels, that a brush of any panel
gets the same answer, and that bad brushes are ignored. The browser test
checks the same page in Chrome: the plots line up in two columns and on a
phone, the legend has the lines' colors, each panel announces its own data,
and one drag zooms all of them.
