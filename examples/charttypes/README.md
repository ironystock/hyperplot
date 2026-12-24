# Chart types

The thumbnails in the [repository README](../../README.md#what-it-draws):
one small standalone SVG per chart type, light and dark, in the order of
the [live charts](https://hyperplot.vibehyper.media/charts/).

| `line.svg` (always light) | `line-dark.svg` (always dark) |
|---|---|
| ![Requests per second](preview/line.svg) | ![Requests per second](preview/line-dark.svg) |

## Run

```sh
go run ./examples/charttypes                               # writes to a temp directory
go run ./examples/charttypes -out ../hyperplot-charttypes  # or to a directory you pick
```

Run it from the repository root and pick a directory outside the
repository, so the files don't show up in `git status`. Without `-out` it
writes to `hyperplot-charttypes` in the system's temporary directory, the
same directory on every run. It writes `<slug>.svg` and `<slug>-dark.svg`
for each type: line, area, bar, horizontal, histogram, waterfall, box, candle, pie, donut,
funnel, treemap, bullet, gauge, heatmap, radar, units, dumbbell, slope, diverging,
scatter, bubble, annotations and
sparklines.

## What to look at

1. Each chart is 320 × 160 with `Chart.Standalone` set, as in
   [standalone-svg](../recipes/standalone-svg/): its stylesheet, a
   background and its title travel in the file, so it shows in an `<img>`.
2. The palette is fixed per file (`Chart.Theme` with the same palette for
   light and dark). The README's `<picture>` picks the file by color
   scheme, and GitHub's theme need not match the reader's system setting.
3. `sparklines.svg` is not a chart: a sparkline has no standalone mode, so
   the file is one `<svg>` with the stylesheet, a background, and three
   `Sparkline` renders placed with `<g transform>`.
4. The data is fixed, with no clock: run the command twice and the files
   are byte-identical.

## Key code

| What | Where |
|---|---|
| The tiles, their order, captions and alt text | `main.go`: `tiles` |
| `Standalone`, the fixed `Theme`, unique ids | `main.go`: `render`, `theme` |
| Three sparklines in one file | `main.go`: `sparklines` |
| `preview/` kept current; the README grid checked against `tiles` | `main_test.go`: `TestPreview`, `TestReadme` |

## Tests

```sh
go test ./examples/charttypes            # the files, preview/ and the README grid
go test ./examples/charttypes -update    # rewrite preview/ (make golden does it too)
```
