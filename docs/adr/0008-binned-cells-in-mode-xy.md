---
status: accepted
date: 2026-12-10
decision-makers: hyperplot maintainers
---

# A second heatmap route: pre-binned cells in mode `xy`, beside dots and shapes

## Context and Problem Statement

Puckdelta draws shot locations as dots on a hockey rink and asked for two
things on that chart: a rink drawn behind the dots at a fixed aspect
ratio, and a binned heatmap (shot counts, or rates such as goals per
shot) on the same rink. The rink shipped in v0.9.0 as Phase 1:
`Chart.EqualScale`, `Axis.NoLine` and the generic `Shape` annotation
(`path.hp-shape.hp-xa` in `g.hp-annot`), with the hockey kept in the
`shot-map` recipe (DESIGN.md, Roadmap, "Shot map, Phase 1"). This record
covers Phase 2, the heatmap.

[ADR 0007](0007-new-chart-types.md) already plans a heatmap: W10's
`Heatmap` ([new-marks.md §6.6](../design/new-marks.md)), in the element
hover mode `el`. That is a different chart from the one asked for here:

| | W10 `Heatmap` (ADR 0007) | What a shot map needs |
|---|---|---|
| Axes | categories (`Floats` x rejected), `data-hp-x="band"`; rows by category | linear x and y in data units (feet), the rink's domain |
| Company | drawn alone | dots and shapes on the same chart |
| Empty cells | drawn, slashed (`hp-nodata`), hoverable | transparent: an empty bin is ice, not "no data" |
| Hover | mode `el`, `cols` and `ky`, grid keys in the core client | any mode a version-1 client already reads |
| Table | a matrix | any table that reads |

Mode `el` is not built (W5), and the core client is at 7,979 of its
8,704 gzipped bytes (DESIGN.md, "Size budget"). Gate G1 measured W5 at
+463 gzipped on an older base; added to today's core by arithmetic, not
measurement, that is about 8,442, over the 8,429 gate ADR 0007 set for
W5, before the grid keys arrive. And mode `el` on a chart that keeps a
linear `data-hp-x` (a heatmap beside dots) is what ADR 0007's "Spec
version" avoids: a version-1 client would slide and brush a chart whose
hover it cannot read.

The question: how does hyperplot draw binned cells on linear axes, beside
dots and shapes, without a new mode, a version bump or client bytes, and
without taking W10's names or plan?

## Decision Drivers

* A version-1 client must never misread a new chart (spec §2.3): the
  change must be additive within spec 1.
* No client bytes: the core has 725 gzipped bytes of headroom and W5 needs
  most of them.
* Colour by classes and custom properties only: no `style=""`, no
  per-element colours, so themes, dark mode and forced colours keep
  working. Colour is therefore stepped, never continuous.
* The renderer stays a drawer, as W14 plans to split `Bins` from
  `BinEdges` and `BinCounts`: binning is pure, deterministic and
  portable.
* Live frames must not reclassify cells on their own: the same value
  keeps its colour from frame to frame.
* One look for cells across hyperplot: what Phase 2 ships, W10 inherits,
  not a second set of names for the same idea.
* Implementable by the Python and Node servers from the spec, pinned by a
  fixture all three pass.

## Considered Options

**Heat input** (D6)

1. **A pre-binned `Cells` mark plus pure helpers** `BinXY`, `Ratio` and
   `NiceThresholds`: the caller bins, the renderer draws.
2. A binning mark that takes raw points (and a weight) and bins in the
   renderer.
3. Wait for W10's `Heatmap`, in mode `el`, drawn alone.

**Recording it** (D7)

4. **A new record (this one)**, with new-marks.md §3.2, §3.3, §3.5 and
   §4.3 updated to match.
5. Amend ADR 0007 in place.

**Names and look** (D8)

6. **Share W10's names and look**: `path.hp-cell.hp-qN`, the `--hp-seq-N`
   ramp and every cell rule W10 plans, landed now.
7. A distinct class (`hp-density`) with its own rules, leaving `hp-cell`
   to W10.

**Shape lines over opaque cells** (D9)

8. **`Shape.Over`** drawing a shape into a new clipped root group
   `g.hp-overlay`, straight after `g.hp-marks`.
9. Translucent cells (`.hp .hp-cell.hp-qN{fill-opacity:.8}`) so lines in
   `g.hp-annot` show through.
10. Reuse `g.hp-rules`, adding a clip and the no-transform MUST to it.
11. Accept that cells hide the lines.

The smaller decisions (D10 to D14) are listed in the outcome.

## Decision Outcome

Chosen: **options 1, 4, 6 and 8**, and the recommended option of every
smaller decision, all accepted by the maintainer.

* **`Cells`, pre-binned (D6).** A new mark draws an even grid of square
  cells over `Floats` x and a linear y, each coloured by its value in
  steps of a sequential ramp. It is a second heatmap route beside W10,
  not a replacement: **W10's `Heatmap` stays the chart for categorical
  grids** (mode `el`, drawn alone, matrix table), and **`Cells` is the
  chart for binned positions on linear axes** (mode `xy`, beside dots and
  shapes). Never named `Heatmap` or `Bins`, which the plan reserves.

  ```go
  type Cells struct {
  	Name       string
  	X0, Y0     float64              // the grid's lower-left corner, data units
  	Size       float64              // cell width and height, data units
  	Cols       int                  // cells per grid row
  	Values     []float64            // row-major, bottom row first; NaN = empty
  	Thresholds []float64            // 1 to 6 ascending edges between steps, required
  	Format     func(float64) string // the value's text; default a plain number
  	Headings   []string             // optional per cell: hover and table heading
  	Texts      []string             // optional per cell: replaces the value text
  	Slot       int
  	Class      string
  }
  func BinXY(xs, ys []float64, x0, y0, size float64, cols, rows int) []float64
  func Ratio(num, den []float64, minDen float64) []float64
  func NiceThresholds(values []float64, n int) []float64
  ```

  Cell i covers `[X0+c·Size, X0+(c+1)·Size) × [Y0+r·Size, Y0+(r+1)·Size)`
  with `c = i % Cols`, `r = i / Cols`. Edges and centres are computed as
  `X0 + float64(float64(c)*Size)` and `X0 + float64((float64(c)+0.5)*Size)`
  (the explicit conversions stop fused multiply-add, as `scale/linear.go`
  and `plot/wire.go` do), and the spec states the same order for ports.
  Square cells only; hexagonal cells are later (`Hex bool`, `BinHex`,
  class `hp-hex`).
* **Empty bins (D11).** `BinXY` counts points per cell (the last column
  and row closed, as W14 plans for `BinCounts`; NaN and outside points
  skipped) and
  returns **NaN for a cell with no points**, so a count map leaves it
  empty. `Ratio` returns `num/den`, NaN where the denominator is NaN or
  below `minDen`, and treats **a NaN numerator over a valid denominator
  as 0** (no goals from 12 shots is 0%, the lowest step, not empty). A
  NaN value is not drawn and has no row; a caller who wants zeros drawn
  replaces NaN with 0.
* **Thresholds are required (D12).** Automatic thresholds would
  reclassify cells on every live frame. `NiceThresholds(values, n)`
  returns n−1 ascending, nicely rounded edges over the finite values, for
  the caller to run once per period (a game, a season) and pass to every
  frame. A value v is in step i of n when `t(i−1) ≤ v < t(i)`, below the
  first edge in step 1, at or above the last in step n; step i of n maps
  to a ramp class by W10's table (2→{2,6}, 3→{1,4,7}, 4→{1,3,5,7},
  5→{1,2,4,6,7}, 6→{1,2,3,5,6,7}, 7→{1…7}).
* **Mode `xy` (spec §3.5).** The mode rule's last branch becomes "only
  dots and cells → `xy`". `pts` are the cell centres; `k` is the centre
  x's key; `t` is `Headings[i]`, by default the cell's x and y ranges,
  `"65–70, 20–25"`, through `X.Format` and `Y.Format`; `v` is
  `[[0, Name, Texts[i] or Format(v)]]`. Every version-1 client reads
  mode `xy` today, so this needs no client change.
* **Slot 0 in the rows (D10).** A slot-coloured tooltip key would
  contradict the ramp, so the cells' entry uses slot 0 (no key). The cost:
  a select on a cell carries an empty `series` and sends no `hp-series`
  (spec §5.1 omits it when there is none).
* **Sharing.** `Cells` (at most one) shares a chart with `Dot`s and with
  annotations (`RuleX`, `SpanX`, `SpanY`, `Shape`) on `Floats` x, and
  with nothing else. A `Line` or `Area` would put the chart in mode `x`,
  so `Cells` with one is a sharing error, not a fall to another mode.
  A caller lists `Cells` before the dots, so the dots paint over the
  cells; series order then gives the cells slot 1 unless a dot pins it
  (the `shot-map` recipe's overlay chart pins its dots: the shots on
  slot 3, teal, which stands off the blue ramp, and the goals on
  slot 2).
* **Names (D8): W10's, landed early.**

  | Item | Name |
  |---|---|
  | Go type | `Cells`; helpers `BinXY`, `Ratio`, `NiceThresholds` |
  | cell | `path.hp-cell.hp-q{N}` inside the series' `g.hp-series.hp-s{slot}`, a rectangle `M… H… V… H… Z` |
  | id | `{id}-c-{seriesKey}-{cellKey}`; key set: the series' drawn cells in row-major order; key input `"{x}/{y}"`, the centre's x and y in the **number** form (spec §1.1), through FNV-1a and the `#n` rule |
  | table row id | `{id}-r-{seriesKey}-{cellKey}`, in a point table: the row id uses the cell's key (from `"{x}/{y}"`), not the row's `k`, which stays the centre x's key |
  | ramp classes | `hp-q1` … `hp-q7` on cells and on legend keys (`rect.hp-key.hp-qN`) |
  | ramp tokens | `--hp-seq-1` … `--hp-seq-7`, on the same scopes as the series tokens (light, dark, the `data-theme` overrides) |
  | palette | `Palette.Sequential [7]string`, falling back token by token to the default |
  | overlay | `g.hp-overlay` (below) |
  | shape field | `Shape.Over bool` |

  The `-c-` prefix is unused by the spec and by new-marks.md. The key is
  the centre, not the column: the x-only key of bars and bins would
  collide within a column and renumber as cells empty, animating the
  wrong `d`. The `/` in the key input sits only inside the hash (as in
  the annotation key `"{type}:{from}[/{to}]:{label}"`), and the number
  form cannot contain it, so it cannot make two centres collide. Hexagonal
  cells, whose centres are irrational, will key on `"{col}/{row}"`
  instead.
* **The look (D8): all of W10's planned cell rules, opaque.** The
  stylesheet gains `.hp-qN{fill:var(--hp-seq-N);fill-opacity:1}`,
  surface-coloured separators `.hp .hp-cell{stroke:var(--hp-surface)}`,
  the cell transition inside the `prefers-reduced-motion:no-preference`
  block with its full list
  (`.hp-anim .hp-cell{transition:d .35s ease-out,fill .35s ease-out,opacity .35s ease-out}`,
  so a step change fades rather than snaps), and Canvas separators on
  `.hp-cell` in the forced-colours block. `.hp-marks` already opts out of
  forced colours, so the ramp survives there. Without the stylesheet a
  cell falls back to its presentation attributes, `fill="currentColor"`
  and a `fill-opacity` that rises with the step class (W10's plan: 0.15
  for `hp-q1` to 1 for `hp-q7`); Phase 2 fixes the per-class values in
  the spec and the fixture, and W10 reuses them.
* **What lands early, and what stays with W10.** Phase 2 lands the ramp
  tokens, `Palette.Sequential`, the `hp-qN` and `hp-cell` rules above,
  ramp legend keys, and `TestRampTokens` with the criteria that apply to
  cells drawn without labels, in both themes (`DefaultTheme`,
  `TraceTheme`, which gets its own ramp in its slot-1 hue) and both
  modes: CIELAB L\* monotone over the 7 steps, ΔL\* ≥ 8 between
  neighbours, a span ≥ 55, monotone lightness under the three
  colour-vision simulations, and step 1 at least 1.2:1 against the
  surface. **W10 keeps** `hp-nodata`, `hp-cell-label`, their two
  criteria (the no-data mark at 3:1 against the surface, label ink at
  4.5:1 on every step), mode `el`, `cols`, `ky`, the grid keys and the
  matrix table. Once Phase 2 ships, its names and the step table are
  wire, and W10 reuses them unchanged; the ramp's values are theme
  defaults that `TestRampTokens` governs, and W10 shares the same
  tokens.
* **The ramp's values.** `DefaultTheme` uses ColorBrewer Blues from
  its second step, reversed for dark, and `TraceTheme` has its own ramps;
  all of them pass `TestRampTokens` in light and dark.
* **`g.hp-overlay` (D9).** Cells are opaque, so they cover a rink's lines
  in `g.hp-annot`. `Shape.Over` draws a shape into a new root group,
  `<g class="hp-overlay" clip-path="url(#{id}-clip)" aria-hidden="true">`,
  a child of the root **straight after `g.hp-marks`** and before
  `g.hp-axis-x`, `g.hp-rules` and `g.hp-labels`, so labels stay on top.
  It holds only shapes (`path.hp-shape.hp-xa`, with `hp-shape-fill` when
  filled, and author classes), carries the plot's clip path, and joins
  the spec's no-transform list (no `transform` on it or inside it, no
  `svg`, `symbol` or `use`). It is written only when a shape has `Over`
  set. This is additive: the no-transform MUST is new text for a new
  element, and a version-1 client slides its paths through `hp-xa`, which
  its anchored selector already finds anywhere. Over-shapes cross the
  dots too; thin board lines allow that.
* **Palette (D14).** `Palette.Sequential [7]string` breaks unkeyed
  `Palette{…}` literals in callers' code. Accepted before 1.0: the
  CHANGELOG lists it under "Changed", marked **Breaking**.
* **Ports (D13).** Python and Node draw `Cells`, the ramp classes and
  `g.hp-overlay`; the new fixture (`cells-xy`: a 4 × 2 grid with one NaN
  cell, thresholds, a dot series, `Texts`, one cell outside the x domain)
  joins `HPREQUIRE`. The helpers are Go API; the ports need not export
  them.
* **Legend, table, title, description.** The cells' series has no
  series-legend entry; one ramp key per step with its range (`"0–10%"`)
  replaces it. The table is a point table, as for dots, one row per drawn
  cell inside the x domain. The native title is
  `"{series} · {t}: {value}"` (`Shot rate · 65–70, 20–25: 25%; Goals 3; Shots 12`).
  The description counts the cells, gives the grid and the value range,
  and names the three highest cells, so a screen reader hears the hot
  spots without walking the grid.
* **Out of domain and caps.** A cell whose centre lies outside the x
  domain is drawn (clipped) with no `pts`, row or table row, as dots are.
  With a fixed `X.Domain`, the grid's x edges must lie on the domain's
  edges or outside them on grid lines, so no drawn cell straddles a
  domain edge. At most 2,000 drawn cells (W10's cap); a full rink at
  5 ft is 680. The other structural errors, under the usual
  `mark N (Cells "name")` template: `Size` not finite and positive,
  `Cols` below 1, `Values` not a multiple of `Cols`, thresholds not
  finite and ascending or not 1 to 6, and `Headings` or `Texts`, when
  set, of another length than `Values`. Values never cause an error (ADR 0007).

### Reading limits, accepted

Mode `xy` is the price of spec 1 and no client bytes. It reads cells
well on their own and poorly beside dots:

* **Cells with dots are for display.** Mode `xy` hits the nearest entry
  of `pts`; shots lie inside the non-empty cells, so over a cell with a
  few shots the pointer mostly reads a shot. The keyboard (Left, Right,
  Home, End) steps every point left to right, cells and shots
  interleaved: 300 cells and 500 shots are 800 stops. A chart with both
  is for display (an overlay on a stream, with `Texts` summarising the
  shots in each cell); for reading, a chart shows cells or dots, and the
  recipe shows both kinds of chart.
* **An empty cell reads its neighbour.** Empty cells have no point, so a
  pointer over one within 12 CSS px of a neighbour's centre reads the
  neighbour.
* **Large cells miss at their corners.** At 3.1 px per foot (a full rink
  at 640 px) a 5 ft cell is 15.5 px, half-diagonal 11 px: every point of
  it is within the 12 px hit. At 6.2 px per foot (a half rink) it is
  31 px, and a mouse misses its corners (touch, at 24 px, does not); the
  native title still reads there, as for large bubbles.
* **The focus ring is a dot's.** Mode `xy` marks the active point with an
  `r=7` ring at the centre, not the cell's outline. The bare ring, a
  2 px stroke in the text ink, measured 1.38:1 against `hp-q7` in light
  and about 1.05:1 in dark, so the stylesheet edges it with a 1 px halo
  in the surface colour (`Canvas` under forced colours): one of its two
  inks then stands off any step by at least the square root of the
  text's contrast with the surface. The `gallery` case of
  `client/browser/examples.browser.mjs` measures Chrome's pixels over
  `hp-q7` and `hp-q6` in both schemes, with and without forced colours,
  at 3:1 or more. A browser without CSS filters on SVG elements shows
  the bare ring.
* **The keyboard's place is a column.** The client keeps the active
  point across a live update by its row's `k`, the centre x, which every
  cell of a column shares; when cells empty or fill, a keyboard reader
  may land on another cell of the same column, as with dots that share
  an x.
* **A flat table.** One row per cell (several hundred on a rink) is weaker
  than W10's matrix table.
* **No y on select.** A select sends `hp-x` (the centre x) and, with slot
  0, no `hp-series`; a cell's y cannot be sent in spec 1. An
  additive `hp-y` is W9's plan.

### Spec version

**Spec 1 is kept.** Every change is one a version-1 client ignores or
already reads:

| Change | What a version-1 client does |
|---|---|
| cells in mode `xy` | reads `pts` and `rows` as it reads dots' |
| slot-0 entries | shows the value without a colour key (spec §3.5: clients MUST tolerate slot 0) |
| `path.hp-cell.hp-qN`, `-c-` ids, cell table rows | unknown classes and ids; a 0.9.0 stylesheet colours the cells by slot with their `fill-opacity` steps |
| `--hp-seq-N`, ramp legend keys | unknown custom properties; keys fall back to their presentation fill |
| `g.hp-overlay` | an unknown group; its `hp-xa` paths slide with the data |
| mode rule "only dots and cells" | the rule is the server's; the client reads the mode it is sent |

What would have bumped the version, and is avoided: W10's mode `el` on a
chart with a linear `data-hp-x`, and tightening a MUST on an existing
group (option 10's clip and no-transform on `g.hp-rules`).

### Consequences

* Good, because a shot map gets heat, rink and shots on one chart with no
  client bytes, no new hover mode and no version bump.
* Good, because the ramp, its tokens, its test and the cell rules land
  once and W10 inherits them: one look for cells, one set of names.
* Good, because binning is pure and portable: a caller can pass grids it
  already holds (league-wide rates from a warehouse), and the ports draw
  cells without porting the binning.
* Good, because empty bins stay ice, not "no data", and a 0% rate stays
  distinct from no attempts.
* Bad, because a chart with cells and dots reads poorly by pointer and
  keyboard; it is documented as display-only.
* Bad, because large cells miss at their corners, the focus ring is a
  dot's, and a cell's y cannot be selected in spec 1.
* Bad, because the table is flat: several hundred rows on a rink.
* Bad, because `Palette.Sequential` breaks unkeyed `Palette{…}` literals.
* Bad, because a live chart of 680 cells is heavy (roughly 285 KB per
  frame before compression, an estimate): the recipe advises 10 ft bins,
  ptag polling and no tween companion on cell charts.
* Neutral, because hyperplot now has two heatmap routes; the choice is
  the axes (categories: W10; linear positions: `Cells`).
* Neutral, because shapes in `g.hp-overlay` cross dots as well as cells.

### Confirmation

* Fixture `cells-xy`: Go reproduces it byte for byte; Python and Node pass
  its `checks.json` through `HPREQUIRE`; the client tests run its client
  expectations.
* `TestRampTokens` passes in both themes and both modes; the stylesheet
  test finds the cell transition inside the reduced-motion block.
* `checkSpec` and `hpcheck` check `g.hp-overlay`'s position, clip and
  transforms, in step.
* A browser test of the focus ring against the darkest steps, with a
  forced-colours case that also checks the cells keep their ramp and
  `Canvas` separators (`cellFocus` in
  `client/browser/examples.browser.mjs`); `TestCellRules` pins the
  halo's rules.
* `npm run size` shows no change to the core.

## Pros and Cons of the Options

### 1. Pre-binned `Cells` plus helpers

* Good, because the renderer stays a drawer and the ports port drawing
  only.
* Good, because rates need no numerator and denominator API in the mark.
* Bad, because a caller writes about ten more lines than with a binning
  mark.

### 2. A binning mark from raw points

* Good, because it is the shortest call.
* Bad, because every port must match Go's binning at bin edges, and rates
  need a numerator and denominator API in the mark.

### 3. Wait for W10

* Bad, because W10 rejects linear x, is drawn alone, slashes empty cells,
  and needs mode `el`, which would cost a version bump beside dots and
  client bytes the core lacks.

### 4. A new record

* Good, because ADR 0007 stays as accepted, and the second route, its
  limits and its names are in one place.

### 5. Amend ADR 0007

* Bad, because accepted records are not rewritten (see the
  [README](README.md)).

### 6. Share W10's names and look

* Good, because one class, one ramp and one set of rules serve both
  heatmaps, and W10 lands smaller.
* Bad, because W10's names are fixed before W10 is built; W10 must use
  them as shipped.

### 7. A distinct `hp-density`

* Good, because W10 stays free to change its plan.
* Bad, because two classes, two ramps and two rule sets would draw the
  same idea, and Appendix C would carry both for the life of spec 1.

### 8. `Shape.Over` into `g.hp-overlay`

* Good, because the ramp stays opaque, as `TestRampTokens` measures it.
* Good, because it is a new element, so its MUSTs are new text, not a
  tighter rule on an existing group.
* Bad, because over-shapes cross the dots too.

### 9. Translucent cells

* Bad, because the ramp becomes a composite with whatever lies under it,
  which `TestRampTokens` does not define (and over video, as on a
  stream, cannot).

### 10. Reuse `g.hp-rules`

* Bad, because `g.hp-rules` is unclipped and outside the no-transform
  list today; adding both tightens a MUST on an existing group, a §2.3
  question.

### 11. Accept hidden lines

* Bad, because a rink's lines are what place the heat.

## More Information

* [ADR 0007](0007-new-chart-types.md) and
  [new-marks.md](../design/new-marks.md): mode `el`, W10's `Heatmap`, the
  ramp's plan (§4.11) and the reconciled names (§3), which now list
  `Cells`, `-c-` ids and `g.hp-overlay`.
* [DESIGN.md](../DESIGN.md), Roadmap: "Shot map, Phase 1" and the phases
  after it. Phase 3, later: hexagonal cells, a diverging ramp (`hp-d1` …
  `hp-d7`, `--hp-div-N`, `Palette.Diverging`, `Cells.Mid`), `hp-y` on
  select (with W9), and `Height` derived from the aspect under `hx.Size`.
* Prior art: ColorBrewer sequential schemes; Crameri et al., "The misuse
  of colour in science communication" (Nature Communications, 2020).
