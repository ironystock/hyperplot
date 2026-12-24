# New chart types: design and build plan

Status: **accepted** with [ADR 0007](../adr/0007-new-chart-types.md),
2026-11-29. Base: `main` at f03dd04 (v0.2.0, spec 1). Revised the same
day after three reviews (wire, accessibility, implementation); §13 records
what each finding changed. Revised on 2026-11-30 with the maintainer's
decisions (§11), the measurements of gate G1 and what W0 and W1 left for
later waves; §14 records what that changed. Revised on 2026-12-10 for
[ADR 0008](../adr/0008-binned-cells-in-mode-xy.md), a second heatmap
route (`Cells`, in mode `xy`) that lands W10's ramp and cell names early:
§3.2, §3.3, §3.5 and §4.3. W5a and W5b (hover mode `el` and the pie) were
built on 2026-12-23, against v0.19.0; §15 records where they differ from
the text below, §16 where W6 (horizontal charts and the funnel, built on
2026-12-24) does, §17 where W9's PR A (the treemap and `ky`, built on
2026-12-24) does, §18 where W7's PR A (the bullet and the gauge, built
on 2026-12-24) does, §19 where W10's PR A (the heatmap and `cols`, built
on 2026-12-24) does, §20 where W8's PR A (radars and units, built on
2026-12-24) does, §21 where W11's PR A (dumbbells, slope charts and
diverging bars, built on 2026-12-24) does, and §22 where W15's PR A (small
multiples, built on 2026-12-24) does.

This is the detailed design behind ADR 0007: one hover mode for every chart
that x, band and xy cannot hit, one convention for readings with several
numbers, and the chart types of §1, drawn by all three reference servers
(Go, Python, Node) and pinned by conformance fixtures. It is a plan: W0
and W1 (internals with no output change) and gate G1 (a spike) are done,
no chart type in it is built yet, and [spec.md](../../spec/spec.md) and
[DESIGN.md](../DESIGN.md) stay the contract until each wave lands its part
of the text below in the same pull request as the code.

Byte figures are labelled **measured** (from code in this repository that
ran under the client tests), **reported** (a draft's figure whose code is
not in the repository and cannot be re-run) or **estimated** (no code).
The measured figures are today's sizes (18,318 / 7,797 core, 1,014 /
1,024 tween), which the accessibility review reproduced with build.mjs
and terser 5.36, and those of gate G1 (§4.12, §4.13), from the prototype
on the `spike/g1-el-hit` branch ([g1-findings.md](g1-findings.md)).

Go blocks in this document are sketches: field comments trail the fields
for density. The code follows CLAUDE.md (a doc comment above each exported
field, starting with its name).

## Contents

1. [Scope and coverage](#1-scope-and-coverage)
2. [Judging the drafts](#2-judging-the-drafts)
3. [Reconciliation ledger](#3-reconciliation-ledger)
4. [Shared infrastructure](#4-shared-infrastructure)
5. [Cartesian charts](#5-cartesian-charts)
6. [Element charts](#6-element-charts)
7. [Comparison charts and small multiples](#7-comparison-charts-and-small-multiples)
8. [Proposed spec.md text, by section](#8-proposed-specmd-text-by-section)
9. [DESIGN.md changes owed](#9-designmd-changes-owed)
10. [Wave plan](#10-wave-plan)
11. [Open questions for the maintainer](#11-open-questions-for-the-maintainer)
12. [Risks](#12-risks)
13. [Review notes](#13-review-notes)
14. [After W0, W1 and G1](#14-after-w0-w1-and-g1)
15. [What W5 changed](#15-what-w5-changed)
16. [What W6 changed](#16-what-w6-changed)
17. [What W9 changed](#17-what-w9-changed)
18. [What W7 changed](#18-what-w7-changed)
19. [What W10 changed](#19-what-w10-changed)
20. [What W8 changed](#20-what-w8-changed)
21. [What W11 changed](#21-what-w11-changed)
22. [What W15 changed](#22-what-w15-changed)

## 1. Scope and coverage

**Where the scope comes from.** The request relayed to this design work
(2026-11-29) asked for pie and donut, candlestick, heatmap, treemap,
radar, waterfall, bubble, box plot, scatterplot, gauge, "comparison",
funnel and pictorial charts. The workflow brief that commissioned the
design widened it with horizontal bars, histograms and bars on a time or
numeric axis, a log scale, vertical rules and shaded ranges, bullet,
dumbbell and slope, diverging bars and small multiples, and described the
wider scope as approved by the maintainer on that date. The maintainer
approved the plan's direction on 2026-11-29 (§11); the scope and the
priority (item 1) are recorded as confirmed by the revision that marked
this plan accepted, whose merge is the confirmation. The wave order (§10)
builds the requested charts first;
the widened items that nothing requested depends on (log scale,
annotations, bins, small multiples) come last.

Every item is drawn by the Go, Python and Node reference servers and
pinned by a fixture that `HPREQUIRE` makes required of Python and Node in
the wave that adds it (in the wave's second PR, §10).

| # | Item | Go API | Hover mode | Wave | Fixture(s) |
|---|---|---|---|---|---|
| 1 | Waterfall | `Waterfall` | `band` | W2 | `waterfall-band` |
| 2 | Box plot | `Box`, `BoxStats` | `band` (`el` horizontal) | W3 | `box-band` |
| 3 | Candlestick (OHLC) | `Candle` | `x` (time, linear) or `band` | W3 | `candle-time` |
| 4 | Bubble | `Dot.Size`, `Chart.Bubble` | `xy` | W4 | `bubble-xy` |
| 5 | Pie and donut | `Pie`, `Fold` | `el` | W5 | `pie-el` |
| 6 | Horizontal bars, boxes, dot plots | `Chart.Horizontal` | `el` (row bands) | W6 | `hbar-el` |
| 7 | Funnel | `Funnel` | `el` (row bands) | W6 | `funnel-el` |
| 8 | Bullet chart | `Bullet`, `Range` | `band`; `el` horizontal | W7 | `bullet-band`, `bullet-el` |
| 9 | Gauge | `Gauge`, `Range` | `el` | W7 | `gauge-el` |
| 10 | Radar / spider | `Radar` | `el` (spoke wedges) | W8 | `radar-el` |
| 11 | Icon / unit (pictorial) | `Units`, `Icon` | `el` (row bands) | W8 | `units-el` |
| 12 | Treemap | `Treemap` (one mark per group) | `el` + `ky` | W9 | `treemap-el` |
| 13 | Heatmap | `Heatmap` | `el` + `cols` + `ky` | W10 | `heatmap-el` |
| 14 | Dumbbell | `Dumbbell` (one mark per series) | `band`; `el` horizontal | W11 | `dumbbell-band` |
| 15 | Slope | `Line.EndLabels` on `Line`s over two or more categories | `x` | W11 | `slope-band` |
| 16 | Diverging bars | `Diverging` (one mark per level); signed `Bar` (docs only) | `band`; `el` horizontal | W11 | `diverging-band` |
| 17 | Log scale | `Axis.Log`, `scale.Log` | unchanged | W12 | `log-y`, `log-x` |
| 18 | Vertical rules, shaded ranges | `RuleX`, `SpanX`, `SpanY` | unchanged (not hover targets) | W13 | `annotations-time`, `annotations-linear` |
| 19 | Histogram, bars on time or numeric x | `Bins`, `BinEdges`, `BinCounts` | `x` | W14 | `bins-linear`, `bins-time` |
| 20 | Small multiples | `Align`, `Share`, `Axis.Categories` | each panel's own | W15 | `multiples` |
| – | Scatterplot | `Dot` over `Floats` (exists) | `xy` | unchanged | `scatter-xy` (required of Python and Node from W1) |

Comparison charts ("comparison" in the request) are items 8 and 14 to
16, with small multiples (20) for comparing whole charts. The horizontal
forms of box plots, dot plots, dumbbells and diverging bars are pinned by
goldens and the fuzzer: on the wire they are row bands (§4.1.6), which
`hbar-el`, `funnel-el` and `bullet-el` pin.

## 2. Judging the drafts

### 2.1 Hover model: three drafts and a fourth

Four designs proposed how a reader hovers, steps and selects a chart that
the existing modes cannot hit (`x` snaps along x, `band` hits a vertical
band, `xy` the nearest point within 12 px):

| | minimal (`shape`) | a11y (`el`) | live (`item`) | family:shape (`el`) |
|---|---|---|---|---|
| Hit test | browser, `elementsFromPoint` through non-targets | browser, `elementsFromPoint`; nearest anchor on touch | `elementFromPoint`; geometric for grids; nearest anchor | arithmetic on rects and sectors sent in the JSON |
| Geometry in the JSON | none | an anchor per row | an anchor per row | an anchor and a shape per row |
| Grid | `cols`, row-major | `cols`, row-major | `ny`, column-major | `cols`, row-major |
| Trees | no | `p` parent index, tree keys | no | no |
| Second key | U+001F joined into `k` | escaped path key `a/b` | `ky` + `hp-y` | `ky` + `hp-y` |
| Highlight | client `path.hp-focus` copies `d` or bbox | the same, over a surface halo | the same | client `path.hp-outline` built from the shape |
| Arcs | no `hp-anim` | no `hp-anim` | dashed `circle` strokes, animate in CSS | no `hp-anim` on pies; gauge dash on a fixed path |
| Placement | all core | core hooks + `hx-plot-shapes.js` | all core | core hooks + companion |
| Core cost | +778 / +336 **reported** | +372 / +174 hooks (unexecuted) + companion 2,144 / 1,228 | +1,050 / +450 unexecuted | +250 / +120 hooks estimated + companion 900 / 500 estimated |
| v1 degradation | reported tested against the unmodified 0.2.0 core | argued | argued | argued |

No draft's code is in the repository: `git log --all -S elementsFromPoint`
finds nothing, and no branch, stash or scratch directory holds the minimal
prototype. Its figure and its v1 test are reported, not reproducible, and
the choice below does not rest on them. Gate G1 (§10) rebuilt the
prototype on a spike branch and committed it with its `npm run size`
output; its measurements replace the W5 estimates of §4.12, and its 20
Chrome tests pass ([g1-findings.md](g1-findings.md)).

**Correctness.** Browser hit testing is exact by construction: what the
reader sees is what the pointer hits, for any shape the server draws, and
no server can send a hit shape that disagrees with its drawing. The
geometric design (family:shape) is exact only for the shapes the spec
enumerates, and makes every server compute every shape twice, once as SVG
and once as JSON, with nothing that checks they agree. Its strongest
argument, node-testable hits, is met well enough by stubbing
`elementsFromPoint` in `fakedom.mjs` plus real-browser tests, which every
hit model needs anyway. Live's geometric grid hit buys exactness during a
slide, which this plan does not offer for grids in the first cut (§6.6).

**Spec-1 compatibility.** All four use a new mode name, which the reference
0.2.0 client ignores (`parseTips` returns null for unknown modes,
`client/hx-plot.js` line 127, pinned by the `'unknown mode'` case of
`client/hx-plot.test.mjs` line 198; both checked in the repository).
minimal and live found the two spec gaps the others missed: §2.2 makes
clients ignore unknown attributes, fields and parameters but says nothing
of an unknown *value* of `mode`, and a new mode is harmless only if its
`data-hp-x` does not invite a v1 slide or brush. Both sentences go into
spec 1 as clarifications (§8, §2.2 and §2.3).

**Accessibility.** a11y is the best draft here: it designs each chart's
table first (browse-mode screen readers and mobile screen readers never
reach the chart's keys), makes the native `<title>` a MUST on every target
(it is the v1 client's only reading), adds a halo so the outline keeps 3:1
against both the surface and the slot colour it sits on, and writes the §8
input rows. Its tree keys are good but serve only a treemap deeper than two
levels, which this plan defers.

**Client bytes.** minimal is the smallest complete design by every draft's
own figures. The companion split (a11y, family:shape) saves at most 100 to
150 gz bytes of core once its hooks are paid for, adds a third script
tag, and gives a chart whose author forgot the tag a degraded half-mode
that looks like a bug.

**Three languages.** Browser hit testing asks the least of a server: put
`data-hp-i` on one element per row and write an anchor. Path keys with
escaping (a11y) or U+001F joins (minimal) ask every server, the `hx`
package and every Level 3 handler to split keys; a second key field (`ky`,
sent as `hp-y`) asks nothing of servers that do not draw grids.

**Winner: minimal**, for correctness, the least server work and the
smallest client, with these grafts:

| Graft | From | Why |
|---|---|---|
| `pts`: one anchor per row, REQUIRED in mode `el` | a11y, live | the keyboard tooltip goes where the server says (a slice's centroid, not its bounding box's top, which can lie outside a large slice); a row with no drawn mark stays reachable; the same code path as mode `xy` |
| no target under the pointer: nearest anchor within 12 CSS px (24 touch) | a11y, live, family:shape | rows without a target, and gaps at a chart's edge, stay reachable; reuses `nearestPoint` |
| halo under the outline, always in the core, and a contrast test against all 8 slots | a11y | the ink alone is under 3:1 against most dark slots (§4.12); with the halo the outline keeps 3:1 against the surface and the mark (WCAG 1.4.11) |
| table first; matrix table for grids; `<title>` MUST on every target, with exact text; §8 rows | a11y, wire review | browse-mode and mobile screen readers depend on the table; a v1 client depends on the title |
| `ky` row field, `hp-y` parameter, `y` in the select detail | live, family:shape | a heatmap cell and a two-level treemap leaf are named by two keys; nothing to split |
| grid keys: Left/Right stop at the row's edges, Home/End go to the row's ends, Ctrl+Home/End to the first and last cell | a11y, family:shape | data-grid practice |
| the pointer tooltip follows a mouse or pen on both axes; touch and keyboard tooltips sit at the anchor | a11y, live, a11y review | it never covers the region being read, nor sits under a fingertip |
| one re-hit after `duration` when a swap moved targets under a resting pointer | live | a re-hit right after the morph reads transition-start geometry |
| §2.3 sentence on `data-hp-x` and new modes; v1-stylesheet table | live | the compatibility argument, stated in the spec |
| tiles and cells as rectangle `path`s, not `rect` | live | the stylesheet transitions `d`, and the tween companion already handles paths; `width` and `height` are not transitioned |
| slots pinned by category and a fixed order for live pies and treemaps | live | §3.3 assigns slots in series order, so a slice leaving recolours every later slice |

**Rejected, with reasons:**

* *Geometric hit shapes in the JSON* (family:shape): duplicate geometry,
  limited to rects and sectors, and about 25 bytes per row. The size
  argument is the weakest of the three: the chosen design already spends
  more than that per heatmap cell on its `<title>`, `data-hp-i`, id and
  row (§4.13).
* *Companion split* (a11y, family:shape): see "client bytes". It stays the
  documented fallback for the movable parts if the W5 measurement fails
  the gate (§4.12); the halo never moves.
* *Tree keys `p` and path keys* (a11y): the treemap is two levels in this
  plan (§6.4); deeper trees and tree navigation are later work.
* *Column-major `ny` grids* (live): row-major matches the matrix table
  (one body row per grid row) and the reading order of every grid in the
  prior art; live chose column-major for a sliding time heatmap, which is
  deferred (§6.6).
* *Dashed-circle arcs* (live): attractive (CSS interpolates arc lengths in
  every engine) but untested in any browser. Pies and gauges snap in this
  plan; an arc spike is later work (§10).

### 2.2 Families: what was reconciled

The three family drafts (cartesian, comparison, shape) were written before
the hover model was chosen. The reconciliation, decided once:

1. **One new mode, not three.** The cartesian draft added `yband` (with a
   `value` x kind and a `band` y kind) for horizontal charts; the
   comparison draft assumed a `band-y`. Both are replaced by mode `el` with
   one transparent **row-band target** per category (§4.1.6): the whole row
   is the hit target, as generous as `yband`, and its outline is the band
   highlight. This saves the cartesian draft's estimated 350 / 150 bytes of
   core for `yband` and leaves one hit model to test. The cartesian draft
   named this swap itself.
2. **Parts, not detail entries.** Two schemes carried multi-number
   readings: cartesian "parts" (several labelled numbers inside one value
   string, a column each in the table) and comparison "detail entries"
   (extra slot-0 entries after the series entries). Tested against two box
   series in one chart (five numbers each) and the validators'
   `len(v) == nSeries` rule, only parts survive both: detail entries
   belong to the row, not to a series, so two boxes' quartiles cannot be
   told apart, and they change every row's length. Parts apply everywhere:
   a pie's share, a bullet's target and range, a dumbbell's change (on its
   second series), a funnel's conversion, a waterfall's total (§4.2).
3. **One mark, one series.** Every new mark except `Pie` is one series
   (`Name`, `X`, `Y`, `Slot`), as every existing mark is, and charts
   compose marks: several `Dumbbell` marks make a dumbbell chart, one
   `Diverging` mark per level a Likert chart, one `Treemap` mark per
   group a grouped treemap. No exported `Series` type and no container
   marks; existing error formatting and slot pinning apply unchanged. A
   pie draws one `g.hp-series` per slice, each with its own `hp-sN`, as
   three of the four hover drafts did. That is not "one per data mark",
   so spec §1, §3.3 and §4.1 gain a definition of **series** (§8):
   family:shape's alternative (one group, slices coloured individually)
   would have relaxed a §3.3 MUST. The cost, that a pie's `hp-series` is
   the slice's category, is an open question (§11).
4. **One ordered mode rule** (§4.3) merging the cartesian and comparison
   rewrites.
5. **Names, ids, classes, Go types and errors** from one ledger (§3).
6. **One plan for Python and Node** (§4.10): restructure both renderers
   once (W1), in parallel with the first Go waves, and port each wave in
   its own PR straight after the Go one (§10).

## 3. Reconciliation ledger

Every name below is wire or public API once it lands; renaming later is a
wire change.

### 3.1 Wire names

| Thing | Chosen | Alternatives seen | Reason |
|---|---|---|---|
| new hover mode | `el` | `shape`, `item`, `yband`, `band-y` | it names the hit model (the element under the pointer), as `x`, `band` and `xy` name theirs; it covers row bands of horizontal bars, which are not shapes |
| target attribute | `data-hp-i` (decimal row index) | (unanimous) | |
| anchors | `pts` (reused field name) | | one `[x, y]` per row, as in mode `xy` |
| grid | `cols`, row-major | `ny`, column-major | §2.1 |
| second key | row field `ky`; parameter `hp-y`; detail field `y` | U+001F joins, `/` path keys | §2.1 |
| bubble radius | none in this plan; later an `rs` field in mode `xy` | a third number in `pts` | deferred (§5.4); both validators reject three-number points, and a separate field is one a v1 client ignores |
| y kind | `log` (and the rule for unknown y kinds) | `band`, `value` | horizontal charts use mode `el` and need no y kind |
| x kind | `log` (already foreseen in §4.2) | `value` | as above |
| parts separator | `"; "` | `", "`, parentheses | §3.5 already joins repeated observations with `", "`, and thousands separators contain commas |
| part column marker | `th[data-hp-part]` | | lets a checker rebuild a value from its cells |

### 3.2 Ids (§4.1)

Every key is FNV-1a with the `#n` rule (spec Appendix A). Key input in mode
`el` is `k`, or `k` + U+001F + `ky` when the row has `ky`; the control
character exists only inside the hash input, never on the wire. Every id
below is a MUST at Level 2, like bar ids today (spec §4.1 is the Level 2
section), because each names an element the morph matches between frames.

| Id | For | Key set |
|---|---|---|
| `{id}-e-{rowKey}` | every `el` target (`[data-hp-i]`) that is not itself a series group | the rows, in row order |
| `{id}-r-{rowKey}` | `el` table rows (flat table) | the same keys as the targets |
| `{id}-r-{kyKey}` | `el` matrix-table rows (grid) | the grid rows' `ky`, in order |
| `{id}-b-{seriesKey}-{xKey}` | every bar, bin, box, candle, funnel stage, waterfall step, bullet bar, diverging segment | categories (band) or the bars' row keys (time, linear: a bin's centre), first appearance across series in mark order |
| `{id}-m-{seriesKey}-{xKey}` | a box's median | as bars |
| `{id}-t-{seriesKey}-{xKey}` | a bullet's target tick | as bars |
| `{id}-d-{seriesKey}-{xKey}` | a dumbbell dot | as bars |
| `{id}-l-{xKey}` | a connector: waterfall step to step (keyed by its left step), a dumbbell category's link | as bars (one connector per category per chart) |
| `{id}-a-{annKey}`, label `{id}-a-{annKey}-l` | `RuleX`, `SpanX`, `SpanY` (not `RuleY`, which keeps today's id-less output) | those annotations in mark order; input `"{type}:{from}[/{to}]:{label}"`, `type` one of `rulex`, `spanx`, `spany`; `from` and `to` the x's key for `rulex` and `spanx`, numbers in the **number** form for `spany` |
| `{id}-c-{seriesKey}-{cellKey}` | every drawn cell of a `Cells` mark ([ADR 0008](../adr/0008-binned-cells-in-mode-xy.md); mode `xy`, not W10's `Heatmap`, whose cells are `-e-` targets) | the series' drawn cells in row-major order, bottom row first, out-of-domain cells included; input `"{x}/{y}"`, the cell's centre in the **number** form, computed as `X0 + float64((float64(c)+0.5)*Size)` |
| `{id}-r-{seriesKey}-{cellKey}` | `Cells` table rows (a point table, as for dots) | the same keys as the cells (from `"{x}/{y}"`, not the row's `k`, which stays the centre x's key), for the cells inside the x domain |

Bubbles, outliers, icons, labels and shapes (in `g.hp-annot` or
`g.hp-overlay`) have no ids (matched by position; never re-sorted between
frames). A cell keys on its centre, not its column: the x-only key of bars
and bins would collide within a column and renumber as cells empty. The
`/` in its key input is not §3.1's rejected path key: it sits only inside
the hash, like the annotation key's, and the number form cannot contain
it. Hexagonal cells (later) key on `"{col}/{row}"`, since their centres
are irrational.

### 3.3 Classes (spec Appendix C, `Theme.CSS`)

| Class | Element | What |
|---|---|---|
| `hp-hit` | `path` in `g.hp-marks` | a target that is not visibly drawn (row band, radar wedge, gauge annulus): `fill="none" pointer-events="all"` |
| `hp-focus` | `circle` (mode `xy`), `path` (mode `el`) | client only: the ring, or the outline of the active target (in mode `el` also the ring of a row without a target, drawn as a circular path) |
| `hp-halo` | `path` | client only: the outline's surface-coloured underlay |
| `hp-up`, `hp-down`, `hp-total` | bar-like `path` | direction without hue: hollow, filled, neutral ink |
| `hp-ohlc` | `path` (with `hp-candle`) | a candle too narrow to read hollow from filled: open tick left, close tick right |
| `hp-link` | `path` | connector (waterfall, dumbbell) |
| `hp-box`, `hp-median`, `hp-outlier` | `path`, `path`, `circle` | box plot |
| `hp-candle` | `path` | candlestick (with `hp-up`/`hp-down`) |
| `hp-bubble` | `circle` (with `hp-dot`) | a sized dot |
| `hp-bin` | `path` (with `hp-bar`) | histogram bin |
| `hp-funnel` | `path` (with `hp-bar`) | funnel stage |
| `hp-bullet`, `hp-target` | `path`, `path` | bullet bar, target tick (bullet and gauge) |
| `hp-ranges`, `hp-range`, `hp-range1` … `hp-range5`, `hp-range-edge` | `g`, `path`, `path` | qualitative ranges in neutral ink, and the ticks at their boundaries (bullet, gauge) |
| `hp-neutral` | `g.hp-series`, `.hp-key` | a series drawn in neutral ink (diverging middle level, a pie's Other) |
| `hp-end-label` | `text` | a line's end label (`Line.EndLabels`, slope charts) |
| `hp-annot`, `hp-span`, `hp-rule-x` | `g`, `path`, `line` (with `hp-rule`, `hp-xa`) | annotations; shapes (`path.hp-shape`, `hp-shape-fill`, with `hp-xa`) joined them in v0.9.0 |
| `hp-slice`, `hp-leader` | `path`, `path` | pie or donut slice; a label's leader line |
| `hp-gauge-track`, `hp-gauge-value` | `path` | gauge |
| `hp-tile`, `hp-group`, `hp-group-label` | `path`, `path`, `text` | treemap leaf; a group's border; its header |
| `hp-radar`, `hp-spoke` | `path`, `line` | radar polygon, spoke (in `g.hp-grid`) |
| `hp-cell`, `hp-nodata`, `hp-cell-label` | `path`, `path`, `text` | heatmap cell (W10's `Heatmap` and `Cells`), cell without a value (outline and slash; W10 only), value text (W10 only) |
| `hp-q1` … `hp-q7` | `path`, `.hp-key` | sequential ramp steps (W10's `Heatmap` and `Cells`) |
| `hp-overlay` | `g` | shapes drawn over the marks (`Shape.Over`): a root child straight after `g.hp-marks`, with the plot's clip path and `aria-hidden`, under the no-transform rule of `g.hp-annot` (ADR 0008) |
| `hp-units` | `path` | one series' icons in one category, as subpaths |

**Cells land first.** [ADR 0008](../adr/0008-binned-cells-in-mode-xy.md)
adds a second heatmap route, `Cells` (pre-binned square cells on linear
axes, in mode `xy`, beside dots and shapes), which shares W10's names and
look and lands them early, in Phase 2 of the shot-map work: `hp-cell`,
`hp-q1` … `hp-q7`, the tokens `--hp-seq-1` … `--hp-seq-7`,
`Palette.Sequential`, the step-to-class table of §6.6, and of §4.11's
rules the `.hp-qN` fill, the surface-coloured `.hp-cell` separators, the
`.hp-anim .hp-cell` transition, the forced-colours Canvas separators on
`.hp-cell`, and `TestRampTokens` without its no-data and label criteria.
`hp-nodata`, `hp-cell-label` and those two criteria stay with W10. Once
shipped, these names and the step table are wire: W10 reuses them
unchanged, and shares the same tokens, whose values are theme defaults
that `TestRampTokens` governs. Where §3.4, §4.11, §6.6 and §10 still place this
work in W10, ADR 0008 takes precedence.

Rejected spellings: `hp-r1`, `hp-outline`, `hp-connector`, `hp-cell-none`,
`hp-q0`, `hp-arc`, `hp-axis-r`, `hp-hits`, `hp-icon`, `hp-unit`,
`hp-slope-label`, `hp-density` (a separate class for `Cells`; ADR 0008
shares `hp-cell`). Deferred with their features: `hp-d1` … `hp-d7`
(diverging ramp, for W10 and `Cells`), `hp-hex` (hexagonal cells, with
`hp-cell`), `hp-multiples`, `hp-panels`, `hp-legend-list` (the small
multiples figure is a recipe, §7.4).

### 3.4 Go types

| Type | Used by | Note |
|---|---|---|
| `Range{To float64; Label string}` | `Bullet.Ranges`, `Gauge.Ranges` | one type for both (the shape draft's `Bands`/`BandLabels` are dropped) |
| `BubbleScale` | `Chart.Bubble` | bubbles; not `SizeAxis` (it has no ticks or line) and not `Chart.Size` (beside `Width`, `Height` and `hx.Size`, which read chart dimensions) |
| `BoxStats` | `Box.Stats` | |
| `Icon` (`IconDot`, `IconSquare`, `IconPerson`) | `Units.Icon` | the mark is `Units`, not `Icons` |
| `Share` (`ShareXY`, `ShareX`, `ShareY`, `ShareNone`), `Align` | small multiples | `Align` returns aligned copies of charts; no figure type (§7.4) |
| `Axis.Categories`, `Chart.MinMargins` | `Align`, filtered charts | the hooks `Align` needs, public (§11) |
| `Palette.Sequential [7]string` | heatmap (lands with `Cells`, [ADR 0008](../adr/0008-binned-cells-in-mode-xy.md), before W10) | breaks unkeyed `Palette{…}` literals (§11, item 15) |

No exported `Series` type, and the internal `series` struct keeps its
name: every new mark is one series (§2.2).

### 3.5 Which marks share a chart

`Render` checks this after per-mark validation. "Annotations" are `RuleY`,
`RuleX`, `SpanX`, `SpanY` and `Shape` (v0.9.0; `Floats` x only).

| Mark | May share a chart with |
|---|---|
| `Line`, `Area`, `Bar` | each other, `Dot` and annotations (as today); `Bins` on the same x kind |
| `Dot` | `Line`, `Area`, `Bar`, other `Dot` and annotations (as today); `Bins` on the same x kind; `Cells` on `Floats` x |
| `Cells` (at most one; [ADR 0008](../adr/0008-binned-cells-in-mode-xy.md)) | `Dot` and annotations, on `Floats` x; not `Line`, `Area` or `Bar`, which would take the chart out of mode `xy` (§4.3); listed before the dots in mark order, so they paint over it |
| `Bins` | other `Bins` with the same edges, `Line`, `Area` and `Dot` on the same x kind, annotations |
| `Candle` (at most one) | `Line`, annotations |
| `Box` | other `Box`, annotations |
| `Waterfall`, `Bullet` (at most one) | annotations |
| `Dumbbell` | other `Dumbbell` over the same categories (2 to 8 in all), annotations |
| `Diverging` | other `Diverging` over the same categories (the levels, 2 to 8), annotations |
| `Funnel` | nothing |
| `Pie`, `Gauge`, `Heatmap` (at most one) | nothing (`Cells`, not `Heatmap`, is the heatmap that shares a chart) |
| `Treemap` | other `Treemap` (one per group, at most 8) |
| `Radar` | other `Radar` (at most 5 in all) |
| `Units` | other `Units` with the same `Per` and `Icon` |

One error template, naming both marks by index and name:

```
hyperplot: mark 1 (Line "p50") cannot share a chart with mark 0 (Pie "spend"): a Pie is drawn alone
hyperplot: mark 2 (Candle "B"): a chart holds at most one Candle; use small multiples
```

## 4. Shared infrastructure

### 4.1 Mode `el`

#### 4.1.1 Payload

```json
{"mode":"el", "pts":[[160,69.6],[104,138]], "rows":[ROW, …]}
{"mode":"el", "cols":24, "pts":[…], "rows":[ROW, …]}
ROW = {"t":"Mon, 2 PM", "k":"14:00", "ky":"Mon", "v":[[0,"Latency","45 ms"]]}
```

* `pts`: one anchor per row, in viewBox units, inside `data-hp-plot`
  (edges included): where the keyboard and touch tooltips point and where
  a near-miss pointer lands. It SHOULD be the target's visual centre: a
  slice's mid-angle at mid-radius, a tile's or cell's centre, a spoke's
  rim point, the end of a row band's longest bar, the end of a gauge's
  value arc. Anchors SHOULD also lie inside the plot's clip, where the
  row is drawn: the anchor fallback ignores `clip-path` (G1 §2.3 and its
  verifier notes).
* A row **without a target** SHOULD be anchored where no target lies. The
  anchor fallback runs only when no target is under the pointer (G1
  §2.4), so an anchor on another target is unreachable by pointer: a 0%
  slice at mid-angle sits on its neighbours' boundary. A 0% slice is
  anchored at its angle on the outer radius plus 8, still inside
  `data-hp-plot`. Where no point off every target exists (a treemap leaf
  too small to draw lies inside its group's tiles, which cover the
  plot), the row is reached by the keyboard and the table only, and the
  mark's godoc says so.
* `cols` (optional, integer ≥ 1): the rows form a row-major grid of `cols`
  columns. The grid contract: the row count is a multiple of `cols`; every
  row has `ky`; rows `r·cols` to `r·cols + cols − 1` share one `ky` (grid
  row `r`), distinct between grid rows; the rows at one column position
  share one `k` in every grid row; each row lists exactly one entry.
* `ky` (optional): the row's second key, a category, never `""`. Either
  every row of a chart has `ky` or none does. Rows MUST be unique by
  (`k`, `ky`).
* Rows are in reading order, which is keyboard and table order: clockwise
  from 12 o'clock (pie, radar), top to bottom (row bands, units), depth
  first (treemap: group order, then leaf order), row-major (heatmap).
* Entries: a target **inside** a series group reads that series: exactly one
  entry, with the group's slot or 0. A target **outside** every series
  group (a row band, a radar wedge) reads every series: one entry per
  series, in series order, as in mode `band`. A row **without a target**
  lists exactly one entry whose slot names the series group it belongs to
  (a pie slice of 0%, a treemap leaf too small to draw), or 0 when it
  belongs to none.
* In mode `el` an entry's name is what the value measures (a pie's `Name`,
  a heatmap's `Name`, `Chart.Y.Label` for a treemap), and MAY be empty when
  `t` names the reading on its own.

#### 4.1.2 Targets

* Every index 0 to `rows.length − 1` appears in `data-hp-i` (a decimal
  integer, no sign, no leading zeros) on **at most one** element inside
  `g.hp-marks`. A target MUST NOT contain another target. A row MAY have
  no target (a treemap leaf too small to draw); its anchor reaches it
  where it lies off every target, and the keyboard and table always do
  (§4.1.1).
* A target MUST be hit-testable. A target whose presentation attributes do
  not fill it (`fill="none"`), or whose class the reference stylesheet
  draws unfilled (`hp-hit`, `hp-nodata`), MUST carry
  `pointer-events="all"`, so a pointer over its interior hits it whatever
  the stylesheet. This is the static rule both validators check. Hit-only
  targets SHOULD come first in `g.hp-marks`, under the visible marks, so
  the visible marks keep their native titles. G1 confirmed the rule as
  necessary and sufficient in Chrome: `fill="none"` without
  `pointer-events="all"` is not hit, a `fill-opacity="0"` fill is, and
  the plot clip removes clipped parts from hit testing (G1 §2.2, §2.3).
* Every target MUST have a `<title>` first child whose text is exactly the
  row's **reading** (§4.5): what a v1 client shows instead of a tooltip.
* Neighbouring targets SHOULD be separated by a stroke in the surface
  colour on the target itself, not by geometry gaps, so the pointer never
  falls between them (the tooltip would flicker). This is a deliberate
  difference from stacked bars, whose 2 px gaps are geometry.
* In mode `el`, the server writes `pointer-events="none"` on
  `g.hp-labels`, so a label over a slice does not hide the slice's native
  title from a v1 client. Other modes keep today's behaviour (a click on
  a direct label is not routed to the mark under it); the stylesheet gets
  no global rule.

#### 4.1.3 Hover (client)

* The pointer activates the row of the topmost element at its position
  that is a target or inside one, looking past everything that is not
  (`document.elementsFromPoint`, filtered to this chart). Not
  `event.target`: `render()` re-hits from stored coordinates after every
  swap, a touch pointer stays captured by the element it pressed so a scrub
  would never leave it, and labels lie over slices.
* No target there: the nearest anchor within 12 CSS px (24 for touch),
  converted to viewBox units through the screen matrix, as in mode `xy`.
  Otherwise nothing is active.
* Outline: two client-owned paths in `g.hp-hover`, `path.hp-halo` (4 px,
  surface colour) under `path.hp-focus` (2 px, `currentColor`), both
  `fill="none"`, `vector-effect: non-scaling-stroke`, copying the target's
  `d`, or for a `rect` or `g` target its `getBBox()` rectangle grown by 2
  viewBox units. They move at once, with no transition. A row without a
  target gets a ring of radius 7 viewBox units at its anchor, drawn as the
  same `path.hp-focus` (two arcs) over the same halo, so mode `el` owns
  paths only: the client's `own()` finds its elements by class alone, and
  a `circle.hp-focus` beside a `path.hp-focus` in one chart would collide.
  During a CSS transition of an `hp-anim` chart the outline shows the
  target's **final** shape, since it copies the `d` attribute: for up to
  `duration` the outline and the animating target disagree (G1 §2.6).
  The client hands the element the hit found, and its own two paths, to
  the outline, instead of searching for them again (G1 §2.8).
* Tooltip: for a mouse or pen, by the pointer on both axes; for touch, the
  keyboard and under reduced motion, at the anchor (a touch tooltip by the
  pointer would sit under the fingertip).
* **The pointer-placed tooltip must not trap the pointer.** The tooltip
  starts 12 px right of and above the pointer, so a diagonal move of more
  than 12 px a frame (an ordinary 1,000 px/s mouse moves about 16) can
  land on it, and a click there selects nothing (G1 §2.11, measured).
  That today's hoverable rule (`tip.contains(e.target)`, WCAG 1.4.13)
  then holds the row while the pointer crosses the tooltip follows from
  the code path; G1 did not measure it. In mode `el` the client honours "pointer on the tooltip" only
  after the pointer has rested on its row for 400 ms, as `toward()`
  already requires. (The alternative, keeping the mouse tooltip at the
  anchor horizontally as modes `x` and `band` do, gives up the pointer
  placement.) W5's browser tests assert the 16 and 24 px diagonal cases
  and a click after each. Modes `x` and `band` have the same mechanism
  along y only; W5 measures whether they need the same rule.
* View transitions: no key keep. The re-hit at the swap runs inside the
  transition's update callback, where `elementsFromPoint` sees the live
  new DOM and finds the right row; only frames sampled during the
  transition see `html` alone, and pointer events then target the
  snapshot, which `point()` already ignores while `vt` is set. Keeping
  the row by key (`keepIndex`), as first planned, held the old row until
  the transition ended (G1 §2.7). The re-hit timer is skipped while `vt`
  is set, or runs after the transition; that rule is inferred, not
  measured, so W5 adds a test that combines `transition:true` with an
  `hp-anim` chart before adopting it, and asserts the no-keep behaviour.
* After a swap of an `hp-anim` chart, the client re-hits once more at
  `duration` plus one frame, since a transition starts at the next style
  recalculation. Until then its row is stale while hit testing already
  follows the animated geometry; the re-hit finds the right row (G1
  §2.6).
* Touch scrubbing is sideways only: the stylesheet's `.hp{touch-action:
  pan-y pinch-zoom}` gives a vertical drag to the page (it pans, the
  client gets `pointercancel` and hides), which is what keeps page
  scrolling working over charts. Row-band charts, whose targets are
  stacked vertically, are read by tapping each row; a heatmap is scrubbed
  along a grid row. `touch-action` does not change. G1 confirmed both in
  Chrome: a sideways scrub over a heatmap row follows the finger through
  every cell under implicit capture, with no `pointercancel` and no
  scroll, and a vertical drag over row bands pans the page and hides the
  tooltip (G1 §2.5).

#### 4.1.4 Keyboard

| Key | Flat rows | Grid (`cols`) |
|---|---|---|
| ArrowRight / ArrowLeft | next / previous row | next / previous cell in the grid row; stops at the edge |
| ArrowDown / ArrowUp | next / previous row, as ArrowRight / ArrowLeft (rows of row bands and unit charts read top to bottom) | the cell below / above; stops at the edge |
| Home / End | first / last row | first / last cell of the grid row |
| Ctrl+Home / Ctrl+End | left to the page | first / last cell |
| no active row | ArrowRight, ArrowDown and Home go to row 0, ArrowLeft, ArrowUp and End to the last | ArrowRight, ArrowDown, Home and Ctrl+Home go to cell 0; the others to the last |

* On flat rows, a key that would move past the first or last row is **not
  consumed** (no `preventDefault`), so the page scrolls; today's `onKey`
  consumes every mapped key while the chart has rows, which mode `el`
  changes for itself only.
* In a grid, a key stopped at an edge is consumed and the cell is
  announced again (the status region is cleared and rewritten on the next
  frame), so a reader can tell an edge from a missed key.
* Today's `onKey` returns early on `ctrlKey`; the grid keys need that
  guard opened for Ctrl+Home and Ctrl+End (counted in the grid-keys row of
  §4.12).
* The client cannot tell a chart's visual orientation, so ArrowUp and
  ArrowDown step on every flat `el` chart; on a pie they step like the
  horizontal arrows.

Announcements are unchanged: `"{t}: {name} {value}, …"`. Shift+Arrow
keyboard brushing is not defined in mode `el`; the core routes `el` keys
before the brush companion's `B('key')`.

#### 4.1.5 Select

* `x` is the row's `k`; `y` (new) is its `ky`, sent as `hp-y`, omitted when
  absent.
* `series`: for a pointer click, the `data-hp-series` of the `g.hp-series`
  holding the click's target element (as in mode `band`: a click on a bar
  in a row band names its series); else, and for Enter and `detail` 0
  clicks, that of the group holding the row's target; for a row without a
  target, mode `xy`'s rule: the group whose class is `hp-s{slot}` of the
  row's single entry, or empty for slot 0; empty when the target is
  outside every series group (a radar wedge, a row band's empty part).
* The detail becomes `{chart, x, y, series, index}`; `y` is present only
  when the row has `ky`, so existing charts' details are unchanged.
* No brush in mode `el`.

#### 4.1.6 Row bands: horizontal charts in mode `el`

Horizontal bars, boxes, dot plots, bullets, dumbbells, diverging bars,
funnels and unit charts draw one **row band** per category: a
`path.hp-hit` covering the category's band across the whole plot width
(`M l y H r V y+h H l Z`), first in `g.hp-marks`, outside the series
groups, with `data-hp-i`, `pointer-events="all"`, an id `{id}-e-{catKey}`
and a `<title>` holding the row's reading (every series). The bars are
drawn over it and are not targets: the client looks past them to the band,
and a click on a bar still names the bar's series (§4.1.5). The outline of
the active band is the band highlight. Rows list every series, like band
rows. No `rect.hp-band-hl`.

#### 4.1.7 Live updates

* An `el` chart carries no time or linear `data-hp-x`, so it never slides,
  snaps on a moved window, or brushes.
* Arcs: a server SHOULD NOT put `hp-anim` on a chart whose targets' or
  marks' `d` holds arc commands that change between frames. CSS `d`
  interpolation and `hx-plot-tween.js` move an arc's ends along chords, off
  the circle, and engines disagree on interpolating its flags (Bostock,
  "Arc Tween"). Pies and gauges snap. Dashed-circle arcs, which CSS
  interpolates as arc lengths, are later work behind a browser spike
  (§10); the spec text holds either way.
* Rectangles (tiles, cells, row bands) are `path`s with a fixed command
  sequence (`M x y h w v h h −w Z`), so CSS `d` and the tween companion
  animate them; polygons (radar) keep their vertex count, and each vertex
  moves along its own spoke, so linear interpolation is exact.
* Live pies and treemaps SHOULD keep a fixed category order and pin slots
  by category, or every later slice changes colour when one leaves.

#### 4.1.8 What a version-1 client does

| Party | With an `el` chart |
|---|---|
| reference client 0.2.0 | `parseTips` returns null: no tooltip, keys, announcement or select (`onKey` gets an empty `ord` and returns before `preventDefault`); no `data-hp-x` of kind time or linear, so `frameOf().ok` is false: no slide, no brush (`hx-plot-brush.js` acts only on an ok frame). Keeps focus with name and description, every target's native `<title>`, the table, slot colours |
| 0.2.0 stylesheet | colours `.hp-sN` on any element; no arc animation (no `hp-anim`); tiles, row bands and radar polygons animate `d`; ramp classes are unknown, so cells fall back to their `fill-opacity` presentation ramp |
| 0.2.0 tween companion | captures `g.hp-series path` with an unchanged command sequence; arc charts carry no `hp-anim`, so it never sees an arc |
| a third-party v1 client that falls back to another mode | in `x` or `band` it finds no `xs` and stays inert; in `xy` it reads index-aligned `pts` and `rows`, so a hit gives the right row |
| 0.2.0 `hpcheck` and `checkSpec` | reject every new chart (unknown mode, missing `data-hp-y`, row length): servers that draw them need the checker of the same wave |

### 4.2 Parts: readings with several numbers

A series whose reading has several numbers at one x (or one target) writes
them all into its **one** entry value as **parts**:

* a part is `{label} {value}`, or `{value}` alone for an unlabelled main
  value, which comes first;
* parts are joined by `"; "`, in a fixed order per mark;
* a part with no value is **left out**, never written as `"–"`;
* a value whose parts are all missing is `"–"`, the one missing form
  clients translate ("no data");
* the client shows and speaks the string unchanged, and nothing parses it.

Part labels are presentation, like every formatted value: the reference
writes the English words below, other servers may write others (the
locale item on the roadmap), and fixtures assert label text only as
`should` (§4.9).

| Mark | Value |
|---|---|
| Waterfall step | `Change +12; Total 140`; a total step `Total 140`; a skipped step `–` |
| Box | `Low 2; Q1 4; Median 5; Q3 7; High 9; Outliers 2 (21, 40); n 40` |
| Candle | `Open 10.2; High 12; Low 9.8; Close 11.5; Change +1.3` |
| Bubble | `41 ms; Requests 1.2K` |
| Funnel stage | `1,200; Conversion 40%; Overall 12%` |
| Bullet | `270 K; Target 250 K; Range Good` |
| Dumbbell, second series | `58; Change +12`; `58` when either value is missing |
| Pie slice | `$450K; Share 45%` |
| Treemap leaf | `$450K; Share 36%; Of group 65%` |
| Gauge | `72%; Target 80%; Range good; Scale 0% to 100%` |

The table MAY give each part its own column; the reference does:

* a part column is `<th scope="col" data-hp-part="{label}">{label, or the
  value's name for the unlabelled part}</th>`;
* when more than one series has parts, the header is two rows: row 1
  holds the row heading (`rowspan="2"`), `<th scope="colgroup"
  colspan="n">{series}</th>` per series with parts and `rowspan="2"`
  headers for series without; row 2 the part headers;
* each cell holds one part's value, or the missing-value form;
* joining a series' part cells as above (labels from `data-hp-part`,
  missing parts left out, all missing giving `"–"`) MUST give the entry
  value. Both validators check it by joining, never by splitting; the
  rule also rejects a part written as `"–"`, since a missing cell is left
  out. An en dash inside a real value (`"Change –5"`) passes, because its
  cell produces it (W2, decided 2026-11-30).

This keeps `len(v)` equal to the series count in modes `x` and `band`, so
the row rule and `checkTableRow`'s order are unchanged apart from the
column mapping.

### 4.3 The mode rule (spec §3.5), merged

1. **`el`** if the chart is horizontal (`Chart.Horizontal`, or a `Funnel`)
   or its marks are `Pie`, `Gauge`, `Treemap`, `Radar`, `Heatmap` or
   `Units`;
2. otherwise **`band`** if it has a mark keyed by category bands: `Bar`,
   `Box`, `Waterfall`, `Bullet`, `Dumbbell`, `Diverging`, or a `Candle` over
   `Categories`;
3. otherwise **`x`** if it has a `Line`, `Area`, `Bins` or a `Candle` over
   `Times` or `Floats`, or no data marks;
4. otherwise **`xy`** (only `Dot`s, sized or not, and `Cells`).

`Cells` ([ADR 0008](../adr/0008-binned-cells-in-mode-xy.md)) are in rule
4, not rule 1: they are drawn on a linear x and y beside dots, so they
take the mode a version-1 client already reads, with one row per drawn
cell inside the x domain, its anchor in `pts` the cell's centre, `k` the
centre x's key, `t` the cell's heading and one slot-0 entry. W10's
`Heatmap` stays in rule 1. Rule 4 is never reached by a `Cells` chart
with a `Line`, `Area` or `Bar`: §3.5 rejects that combination, so the
mode never silently changes to `x` or `band`. Shapes, like the other
annotations, do not affect the mode.

Every existing chart keeps its mode. A slope chart is `Line`s over
`Categories`, which today's rule already puts in mode `x` over band
centres. In Go, `tipMode` switches on a kinds bitset, and
`rect.hp-band-hl` is written when the mode is `band`, not when the chart
has a bar (equivalent today).

### 4.4 Root geometry

| Attribute | Modes `x`, `band`, `xy` | Mode `el` |
|---|---|---|
| `data-hp-plot` | the plot | a box containing every target and every anchor, edges included: the square around a radial chart's outer reach (a radar's wedges reach the rim plus 8), the grid, the row bands' plot |
| `data-hp-x` | `time`, `linear`, `band` (as now), `log d0 d1` (new) | absent, or `band`; never `time`, `linear` or `log` |
| `data-hp-y` | `linear y0 y1`, `log y0 y1` (new) | absent |

`log`: `d0 > 0` (and `y0 > 0` for y), mapped by
`px = l + (log10 v − log10 d0) / (log10 d1 − log10 d0) · (r − l)` (and the
same for y). A v1 client treats `log` x like `band` (§4.2 already says so):
hover over `xs` works, slide and brush do not.

### 4.5 Native titles and the reading (spec §3.7)

"Each bar and each dot SHOULD" becomes "each data element that reads one x
(bar, bin, box, candle, funnel stage, waterfall step, bullet bar, dot,
bubble, outlier) SHOULD, and every `el` target MUST". A data element's
text is `"{series} · {x label}: {value}"` with the value's parts.

An `el` target's text is exactly its row's **reading**, which mirrors the
client's `announcement()`: the row's `t`; then, when any entry has text,
`": "` and the entries joined by `", "`, each entry being `{name} {value}`
or the value alone when the name is empty, with a value of `"–"` written
as `no data`. Both validators build this string from the row and compare
it with the title text exactly. On horizontal and element charts it is the
v1 client's only reading by pointer, so it must be complete.

With the client running, the browser's own tooltip for a `<title>` can
appear beside the client's tooltip where the pointer rests, which bars do
today and `el` targets now do over the whole plot. This is accepted (user
agent tooltips are outside WCAG 1.4.13) and stated in §3.7 and DESIGN.md.

**Titles stay in place.** G1 measured moving the active target's title
aside (G1 §2.9). It works, a morph's restored title is removed again
before paint, and its run-time cost is below run-to-run noise, but it
costs 96 bytes gzipped (more than half of what W5 has left under the
gate, §4.12), and it renames an accessibility node while active: Chrome
exposes every titled target as a `graphics-symbol` node named by its
title, even under the root's `role="img"`. Whether it hides a native
tooltip cannot be tested by automation (the native tooltip is browser
UI), so its benefit is unverified. It is not adopted. W5's browser
checklist adds a manual check of native tooltips beside the client's in
headed browsers, and W5's accessibility work looks at the
`graphics-symbol` exposure of titled targets, bars included.

### 4.6 Horizontal orientation

`Chart.Horizontal bool` swaps the axes' places, not the data roles: `X`
still configures the categories (now down the left, top to bottom in first
appearance), `Y` the values (along the bottom), `RuleY` draws a vertical
line at a value, `SpanY` shades a vertical band. `Bar`, `Box`, `Dot`,
`Bullet`, `Dumbbell` and `Diverging` over `Categories` can be drawn
horizontally; `Funnel` and `Units` always are.

In Go it is a layout transposition (`keyPx`/`valPx` helpers through
layout, axes, grid, labels, hover and desc), not a second renderer.
Margins: left the widest category label (at most a third of the width,
truncated like band labels), bottom the value ticks plus `Y.Label`.
`Height == 0` on a horizontal chart means auto (header, plus categories ×
`max(BarWidth·series + 8, f + 6)`, plus axis); see §11.

Errors, one line for every mark that cannot transpose (`Line`, `Area`,
`Bins`, `Waterfall`, `Candle`, `Pie`, `Gauge`, `Treemap`, `Radar`,
`Heatmap`): `hyperplot: mark 0 (Line "p50"): a Horizontal chart cannot
draw a Line; it draws Bar, Box, Dot, Bullet, Dumbbell, Diverging, Funnel
and Units`; and `hyperplot: mark 0 (Bar "rev"): a Horizontal chart needs
Categories x values`.

### 4.7 Go internals (W0, no output change)

* `seriesKind` gains the new kinds; `hasLine`/`hasArea`/`hasBar`/`hasDot`
  become a bitset `p.kinds` with `p.has(k…)` (used by `tipMode`,
  `chartType`, `baselineY`, band-highlight emission, `yDomain`'s zero rule
  and the legend key).
* The three type switches (`buildSeries`, `kindOf`, `nameOf`) fold into one
  table-driven `markInfo(m) (kind, name, x Values)`, value and pointer
  forms, so a new mark is added once. `kindOf` feeds `defaultIDKey`, so new
  kinds' names change default ids only for new charts.
* `plan.y` and `xScale.lin` become an internal `axisScale` interface
  (`Map`, `Invert`, `Ticks`, `Domain`, `Kind`) implemented by `scale.Linear`
  and, from W12, `scale.Log`.
* The internal `series` gains optional channels that alias caller data:
  `size`, `open`/`close` (a candle's `lo`/`hi` are low and high), `box`,
  `x1` pixels (bin right edges), `total`.
* `layoutLegend`/`writeLegend` take legend items (slot or class, label, key
  shape) instead of series, so pies, treemap groups and ramp steps reuse
  them.
* Both unchecked casts to `Categories` become checked: `build.go:641`
  (bar rounding) and `marks_render.go:104` (`writeBars`), which bar-like
  marks on time or linear x (bins, candles) would otherwise reach.
* **A colour-vision test helper** (`plot/cvd_test.go`): fixed simulation
  matrices (Machado, Oliveira and Fernandes 2009, severity 1.0, for
  protanopia, deuteranopia and tritanopia), CIEDE2000, and WCAG contrast.
  W0 runs it on the existing palettes (default and Trace, light and dark)
  and records the measured floor of the validated adjacent pairs
  (`i`, `i+1`) as the threshold later tests use. No such code exists
  today (the palettes were validated outside the test suite;
  `plot/theme.go` line 90 only describes it), so every colour claim the
  later waves make is measured by this helper, not assumed. The figures
  the accessibility review computed by hand (for example deutan 3.6 for
  slots 2 and 4 in dark mode) are approximate until it runs.
* A second pipeline for element charts (`buildEl`, `elPlan`, the drawers,
  `tipsEl`, `tableEl`, `descEl`) starts in W5 and leaves the cartesian
  pipeline untouched, so the existing goldens never churn because of it.

Test: every golden, conformance reference and fuzz corpus entry is byte
identical before and after.

**W0 status: done** (PR #13, 2026-11-30), with no change to any golden,
conformance reference or fuzz corpus output. The colour-vision helper
records the palettes' floors in DESIGN.md ("Measured floors"), and later
colour tests compare with `cvdFloorDeltaE` and `seriesContrastFloor`.
Left for later waves:

* the series' channel fields (`size`, `open`/`close`, `box`, `x1`,
  `total`) land with the waves that read them, and `scale.Log` behind
  `axisScale` with W12;
* **measured for W5**: the pair a pie's ring adds, slots 8 and 1, falls
  to ΔE00 6.2 in Trace light under protanopia, below `cvdFloorDeltaE`, so
  W5's slice-ring check (§6.1) starts from a known failure;
* the two casts are checked, but instead of failing, the bar rounding
  (`computeEdges`) and `writeBars` skip a series whose x is not
  `Categories`, without an error (`TestBarOnNonCategoryX`). W3 (candles
  on time or linear x) and W14 (bins) each give their mark its own
  rounding and writer, or a validation error, so the silent skip never
  ships (§10).

### 4.8 Validators (`checkSpec` and `hpcheck.py`, always together)

Each wave changes `plot/speccheck_test.go` and `spec/hpcheck/hpcheck.py`
in the same commit, with matching cases in `spec/hpcheck/test_hpcheck.py`:

| Wave | Rule change |
|---|---|
| W2 | table: part columns (`data-hp-part`, colgroups) rebuilt by joining, all-missing giving `"–"`; `path.hp-link` ids |
| W3 | `path.hp-box`, `path.hp-candle` id prefixes; `-m-` ids |
| W5 | mode `el`: `pts` length and bounds (inside `data-hp-plot`, inclusive); `data-hp-i` canonical, ≤ 1 per index, no nesting, inside `g.hp-marks`; `<title>` first child, its text equal to the row's reading (§4.5); `pointer-events="all"` on every target with `fill="none"` or class `hp-hit` or `hp-nodata`; `{id}-e-` ids; entry layout (one entry inside a group or without a target, every series outside); no `data-hp-x` time/linear/log; `data-hp-y` absent; no `hp-anim` with changing arcs is a `should`; flat `el` table; `pointer-events="none"` on `g.hp-labels` is a `should` |
| W6 | row bands: `path.hp-hit` before the series groups |
| W7 | `-t-` ids; `g.hp-ranges` position |
| W9 | `ky`: present on every row or none, never empty; rows unique by (`k`, `ky`); a flat table row with `ky` may have two row headers whose texts joined by `", "` give `t`; `params.json` `hp-y` cases |
| W10 | the `cols` grid contract of §4.1.1; matrix table (`cols + 1` head cells, the corner a `th` or `td`; `rows/cols` body rows; cells in row-major order) |
| W11 | `-d-` ids; dumbbell `-l-` links |
| W12 | `data-hp-x` accepts `log d0 d1` (0 < d0 < d1) and `keyX` maps it logarithmically; `data-hp-y` accepts `log y0 y1` (0 < y0 < y1) |
| W13 | `g.hp-annot` position and clip; `-a-` ids unique; no `transform` on `g.hp-annot`, anything inside it, or any `hp-xa` element or its ancestors |
| W14 | bar ids on time and linear axes; `xs` of bins at interval centres; `keyX` passes |

`plot/conformance_test.go` (`confChart`, `confMark`, `confAssert`, the
`chart()` switch; strict decoding) and `client/conformance.test.mjs`
(`CHARTS`) gain each wave's fields and fixtures.

### 4.9 Fixture and documentation checklist (every wave)

1. `spec/conformance/{name}/`: `input.json`, the Go reference output
   (`chart.svg`, `table.html`, or frames), `checks.json`; a README row.
2. The README's `input.json` field table gains every field the fixture
   uses, with type and default (§4.10 lists the proposed fields), and its
   `checks.json` section every new assertion kind the wave introduces
   (`same` in W15; the client kinds `hoverTarget` and `keys` in W5).
   Assertions that quote formatted text (part labels, `"Median 5"`, range
   labels) or a server's own choice (slot assignment) are `should`. The
   structural part checks need no new kind: a `count` of
   `th[data-hp-part]` with `in: "table"`, plus the validators' join rule.
3. Where a check depends on an algorithm, the fixture either gives
   precomputed input (box `stats`, explicit `edges`, pinned `slots`) or
   the README states the algorithm as the meaning of the input (R-7
   quantiles and 1.5 IQR Tukey fences for box `samples`).
4. The Go reader and both validators (§4.8).
5. `client/conformance.test.mjs` `CHARTS`, with client expectations.
6. Required of Python and Node, in the wave's second PR (§10):
   `Makefile` `HPREQUIRE`, `docs/wiring_test.go` `fixtureRequire`,
   `examples/python/test_render.py` `SUPPORTED`,
   `examples/node/render.test.mjs`, and the docstrings of
   `examples/python/render_fixtures.py` and
   `examples/node/render-fixtures.mjs`.
7. Go: a golden, a `FuzzRender` generator branch (which runs `checkSpec`),
   an `Example*`, a gallery entry in `examples/gallery/charts.go`, a
   table-driven validation test per mark that also checks every error
   starts `hyperplot: ` plus `markDesc`, and the benchmarks of §4.13.
8. Documents and tests that already check the docs:
   * a spec Appendix B helper and a `docs/wire_test.go` case for each new
     wire form: the parts join (W2), `el` row keys including the
     `k` + U+001F + `ky` hash (W5, W9), `hp-y` parsing (W9);
   * a `docs/implementing-a-server.md` section for parts (W2) and for mode
     `el` (W5), run against the extension in a browser as CLAUDE.md asks;
   * rows in `README.md`'s chart list, `examples/README.md` (which
     `docs/examples_test.go` enforces) and `client/README.md`, and
     `docs/htmx.md` where a wave changes what a page does (W5 select on
     `el`, W9 `hp-y`, W14 bin keys);
   * recipes in `examples/recipes/`: select on a pie (W5), heatmap select
     with `hp-y` (W10), small multiples (W15);
   * a variants page per new mark once `feat/variants` (an existing
     branch) has merged, which `examples.browser.mjs` then opens.

### 4.10 Python and Node

Before W1, both renderers (`examples/python/render.py`, 405 lines;
`examples/node/render.mjs`, 282 lines) drew only lines on time and bars on
band, branched on one `band` flag at every stage, refused mixed kinds, and
drew no dots, `Floats` x, areas, rules or stacking (so the checker skipped
`scatter-xy` for them: `HPREQUIRE` was
`line-time,empty,bars-band,escaping,collisions`).

**W1 restructures each once**, in one PR for both, into a pipeline:

1. x mappers: `time`, `linear`, `band` (and `log` from W12);
2. y mappers: `linear` (and `log`);
3. a mark list with one drawer per kind: line, bar, dot, area, rule;
4. the mode chooser of §4.3 and one tips writer per mode;
5. a table writer (flat, point, and from W2 part columns);
6. the key-set helper of §4.1 (`fnv1a`, `#n`), shared by ids and rows;
7. stacking (bars by category, positive and negative apart).

W1 adds dots on linear x, so `scatter-xy` joins `HPREQUIRE` and closes the
open item in DESIGN.md's roadmap. W1 runs in parallel with the first Go
waves; it must land before the first port PR (W2's).

**W1 status: done** (PR #14, 2026-11-30). Both renderers are the pipeline
above, with the same stages and names, and their output for every
fixture they drew before and every chart the example servers draw is
unchanged, byte for byte. `scatter-xy` is in `HPREQUIRE`. They agree with
Go on data (values beyond ±1e300 missing, a repeated category an error,
every value at one x listed, an area's base ignored when stacking, the
automatic linear x domain widened to whole ticks, `""` unnamed); the
differences that remain where no fixture looks are listed in DESIGN.md's
roadmap, and each later fixture that looks there removes one. Left for
later waves:

* Both fixture readers take four inputs that no fixture uses yet:
  `type: "area"` with `base`, `type: "rule"` with `y` and `label`, a
  chart's `stack`, and `x.domain`. Go's conformance runner reads
  `x.domain` but not the other three, and the conformance README's
  `input.json` table names none of them. The first fixture that uses one
  adds its row to the README table and its field to Go's runner (the row
  marked W1 below).
* The tick count of the linear x widening differs (one tick per 70 px;
  Go's own count is about one per 90 px), so the domains can differ at
  some widths. A fixture with a linear x and an automatic domain must
  either pin the domain or port Go's count.

**From W5**, element charts go in a separate module beside each renderer
(a dispatch at the top of `render()`), because they share no axes with
the cartesian code: the `el` tips writer, sector and rectangle path
builders, row-band layout, legend items, and the `el` and matrix tables.

**Shared algorithms are fixed in the conformance README or the spec**
wherever a check depends on them, and in this design text otherwise: R-7
quantiles and Tukey fences (box, README), the sqrt size scale (bubble),
interval-centre keys (bins, spec), the 1-2-5 log nice rule,
clockwise-from-12 angles, the squarify tie-break (treemap), the
bin-to-step table (heatmap). Python and Node pass `checks.json`, not Go's
bytes, so fixture assertions pin structure, keys and text, and fixture
inputs avoid rounding boundaries (quarter-turn pies; Go may fuse
multiply-adds on arm64).

**Proposed `input.json` vocabulary** (each wave lands its rows in the
README; names in the fixtures' camelCase):

| Wave | `marks[].type` | New fields |
|---|---|---|
| W1 (read, not yet in the README) | `area`, `rule` | area `base`; rule `y`, `label`; chart `stack`; `x.domain` (Go reads only `x.domain`); each lands in the README and Go's runner with the first fixture that uses it |
| W2 | `waterfall` | `totals` (booleans, one per step) |
| W3 | `box`, `candle` | box `samples` (arrays of numbers) or `stats` (`[low, q1, median, q3, high]` per category), `minMax`; candle `open`, `high`, `low`, `close` |
| W4 | (`dot`) | `size` (numbers); chart `bubble.max`, `bubble.radius` |
| W5 | `pie` | `hole`, `other`, `slots`, `noLabels` |
| W6 | `funnel` | chart `horizontal` |
| W7 | `bullet`, `gauge` | bullet `target`, `ranges` (`[{to, label}]`); gauge `value`, `min`, `max`, `ranges`, `target` |
| W8 | `radar`, `units` | radar `fill`; units `per`, `icon` (`dot`, `square`, `person`) |
| W9 | `treemap` | (the mark's `name` is the group) |
| W10 | `heatmap` | `rows` (categories), `bucketMs` (integer milliseconds), `thresholds`, `showValues` |
| W11 | `dumbbell`, `diverging` | diverging `neutral`; line `endLabels` |
| W12 | | `x.log`, `y.log` |
| W13 | `rulex`, `spanx`, `spany` | `from`, `to` (x values or numbers), `labels` |
| W14 | `bins` | `edges` (`{"floats": …}` or `{"times": …}`) |
| W15 | | top-level `panels` (a list of charts, like `frames`) and `share` |

Label fit needs text widths: Python and Node port the advance table of
`internal/textwidth` (about 100 lines each) in W5, or fixtures do not pin
label presence (§11).

### 4.11 Stylesheet and tokens

All rules go in `Theme.CSS`, then `go test ./plot -run StylesheetFile
-update` regenerates `client/hx-plot.css`; spec Appendix C lists every new
class.

* Direction without hue (W2, W3): `.hp-up{fill:var(--hp-surface);stroke:currentColor;stroke-width:1.5px}`,
  `.hp-down{fill:currentColor}`, `.hp-total{color:var(--hp-text-muted)}`.
  Presentation fallback: up `fill="none" stroke="currentColor"`, down and
  total `fill="currentColor"`. Never status colours, never red and green.
* Box, candle, bubble, link (W2, W3, W4): `.hp-box{fill:currentColor;fill-opacity:.12;stroke:currentColor;stroke-width:1.5px}`,
  `.hp-median{stroke:currentColor;stroke-width:2px}`,
  `.hp-outlier{fill:var(--hp-surface);stroke:currentColor;stroke-width:1.5px}`,
  `.hp-candle{stroke:currentColor;stroke-width:1px}`,
  `.hp-ohlc{fill:none;stroke-width:1.5px}`,
  `.hp-bubble{fill-opacity:.55;stroke:var(--hp-surface);stroke-width:1px}`,
  `.hp-link{stroke:var(--hp-text-muted);stroke-width:1px}`.
* Element charts (W5): `.hp .hp-slice,.hp .hp-tile,.hp .hp-cell{stroke:var(--hp-surface)}`;
  `.hp .hp-halo{stroke:var(--hp-surface)}`; `.hp-leader{stroke:var(--hp-text-muted);fill:none}`;
  `.hp-anim .hp-slice{transition:none}` (protects new stylesheets only).
  No global `.hp-labels` rule: servers write `pointer-events="none"` on
  `g.hp-labels` in mode `el` only (§4.1.2).
* **The halo on an older stylesheet.** The client draws the halo with a
  presentation fallback, and only the stylesheet's `.hp .hp-halo` rule
  gives it the surface colour, so a W5 client on a 0.2.0 stylesheet
  draws a white halo, wrong on a dark surface (G1 §2.10). Chrome resolves
  `var()` in a presentation attribute (`stroke="var(--hp-surface)"`
  computes to the surface colour), so W5 writes
  `stroke="var(--hp-surface,#fff)"` if Firefox and WebKit do too, and
  otherwise lists the white halo beside the "0.2.0 stylesheet" row of
  §4.1.8 and in DESIGN.md. W5's halo test runs on the dark theme (or a
  non-white surface): on the light theme it cannot tell the rule from the
  `#fff` fallback.
* Ranges (W7): `.hp-ranges{color:var(--hp-text)}` with `fill-opacity` per
  range count (bullet table in §7.1), darkest first; a 0.14 ceiling keeps
  a slot-1 bar at about 3.2:1 (light) and 3.4:1 (dark) against the darkest
  range (the comparison draft's figures; W7's test measures them).
  `.hp-range-edge{stroke:var(--hp-text-muted)}` (1 px boundary ticks).
  `.hp-target{color:var(--hp-text)}`.
* Treemap groups (W9): `.hp .hp-group{fill:none;stroke:var(--hp-surface);stroke-width:3px}`,
  `.hp-group-label` as `.hp-label`.
* Neutral (W5, W11): `.hp-series.hp-neutral,.hp-key.hp-neutral{color:var(--hp-text-muted)}`.
* Ramps (W10): tokens `--hp-seq-1` … `--hp-seq-7` on the same scopes as
  the series tokens (light, dark, the `data-theme` overrides), classes
  `.hp-qN{fill:var(--hp-seq-N);fill-opacity:1}`,
  `.hp-cell-label.hp-qN{fill:…}` with ink chosen per step and mode, and
  `.hp-nodata{fill:none;stroke:var(--hp-text-muted);stroke-width:1px}`
  (the cell's outline and a diagonal slash in one path, so no data never
  looks like the lowest step, also in monochrome and forced colours; the
  legend's "No data" key is the same shape). `.hp-marks` already opts out
  of forced colours, so ramps survive there; cell separators and outlines
  stay.
* Annotations (W13): `.hp-span{fill:var(--hp-text);fill-opacity:.06;pointer-events:none}`,
  `.hp-rule-x` as `.hp-rule`.
* **Transitions.** `transition` is a shorthand: a separate rule replaces
  the whole list of `.hp-anim path`. Every new transition is written
  inside the existing `@media (prefers-reduced-motion:no-preference)`
  block with the full list, for example
  `.hp-anim .hp-cell{transition:d .35s ease-out,fill .35s ease-out,opacity .35s ease-out}`
  (W10). A stylesheet test checks that every `transition` declaration
  sits inside that block.
* **Forced colours**, wave by wave in the existing
  `@media (forced-colors:active)` block, following its `.hp-dot{stroke:Canvas}`
  and `.hp-band-hl` (Highlight) patterns:
  W2 `.hp .hp-up{fill:Canvas}`; W3 `.hp .hp-outlier{fill:Canvas}`;
  W4 `.hp .hp-bubble{stroke:Canvas}`;
  W5 `.hp path.hp-focus{stroke:Highlight}`, `.hp .hp-halo{stroke:Canvas}`
  and Canvas separators on `.hp-slice` (scoped to `path.hp-focus` so the
  existing `circle.hp-focus` ring of mode `xy` is unchanged);
  W7 ranges as `GrayText` steps with `CanvasText` edges;
  W9 Canvas separators on `.hp-tile` and `.hp-group`;
  W10 Canvas separators on `.hp-cell`, `.hp .hp-nodata{stroke:CanvasText}`
  and `.hp .hp-cell-label{forced-color-adjust:none}` so a label keeps the
  ink tested against its step (`.hp text{fill:CanvasText}` would otherwise
  put CanvasText on a light ramp step);
  W13 `.hp .hp-span{fill:Highlight;fill-opacity:.25}`.
  `TestForcedColorsKeepSeriesAndTooltipText` (`plot/robustness_test.go`)
  extends to the new classes, and the W5 browser tests add a forced-colours
  case, because how far forcing reaches SVG fill and stroke varies by
  engine.

**Ramp values land with `Cells`.** `Palette` gains `Sequential [7]string`;
`vars(def)` falls back token by token to the default, so existing custom
themes keep working, and `CSS()` sanitises them like the series tokens.
`Cells` ([ADR 0008](../adr/0008-binned-cells-in-mode-xy.md)) picked the
values before W10 (ColorBrewer Blues from its second step, reversed for
dark; DESIGN.md "Default theme tokens" and "Trace theme") and landed
`TestRampTokens` with W0's helper, without the no-data and cell-label
criteria below, which W10 adds with `hp-nodata` and `hp-cell-label`. The
test must pass in both themes and both modes:

* CIELAB L\* monotone over the 7 steps, ΔL\* ≥ 8 between neighbours, span
  ≥ 55;
* monotone lightness under the three simulations;
* step 1 against the surface at least 1.2:1, and the no-data mark at
  least 3:1 against the surface;
* cell-label ink at least 4.5:1 on every step it sits on.

`TraceTheme` gets its own ramp (in its slot-1 hue). A diverging ramp (and
`hp-dN`) is later work.

### 4.12 Client changes and byte ledger

All in the core `client/hx-plot.js`. Neither companion changes in this
plan (the tween has 10 bytes gzipped to spare; nothing here touches it).
The W5 rows are **measured** by gate G1 (G1 §3): the prototype on the
`spike/g1-el-hit` branch fences each item, and `client/g1-size.mjs` there
minifies and gzips the core with each one removed, with `build.mjs`'s
terser and gzip settings. The W9 and W10 rows stay **estimated**.

| Change | Wave | min / gz | Basis |
|---|---|---|---|
| mode `el` base: parse, element hit, outline (path `d` or grown bbox), select by target group, index keys, the `el` checks in `render` | W5 | +760 / +307 | measured (G1, every fenced item removed) |
| W5 grafts: the anchor fallback, ring path and slot rule for rows without a target (+104 / +52); the halo (+119 / +31); ArrowUp/ArrowDown with ends not consumed (+89 / +36); the mouse tooltip by the pointer on both axes, touch at the anchor (+23 / +10); the view-transition keep (+7 / −1), which §4.1.3 drops | W5 | +342 / +128 | measured (G1); the sum of each item's marginal cost, and gzip deltas depend on the rest of the file, so they do not add exactly |
| re-hit after `duration` | W5 | +72 / +23 | measured (G1; movable) |
| **W5 as built in G1** | W5 | **+1,174 / +463** | measured: 19,492 / 8,260 |
| `ky`, `rowKey` folding, `y` in the detail, `hp-y` parameter | W9 | +90 / +45 | estimated (inside live's unexecuted +649 / +254) |
| grid keys: `cols`, edge stops and re-announce, Home/End per grid row, Ctrl+Home/End with the `ctrlKey` guard opened | W10 | +170 / +80 | estimated (movable) |
| **total** | | **about +1,434 / +588** | |

Against the core's 2,162 / 907 headroom (18,318 / 7,797 of 20,480 /
8,704, measured), that leaves about 728 minified and 319 gzipped. Dropping
`yband` (§2.2) and deferring `rs` (§5.4) is what makes it fit. The plan
had estimated W5 at +1,030 / +465 and 8,262 gzipped; the measurement
agrees within 2 bytes gzipped.

**Measured for W5** (G1): 8,260 bytes gzipped and 19,492 minified. The
experimental title move-aside, +233 / +96, is not in that figure and not
adopted (§4.5).

**Gate**, set from what must still fit: after W5 the core must leave room
for W9 and W10 (45 + 80) and a fix reserve of 150 bytes gzipped, so W5
passes when the core measures at most **8,429** gzipped (8,704 − 275).
**The gate stays at 8,429.** G1's prototype measures 8,260, which leaves
169 bytes gzipped (and about 990 minified under 20,480) for what the
production W5 adds beyond the prototype: the tooltip-trap rule and the
transition re-hit of §4.1.3 (a few bytes each); robustness the spike
skipped (a target inside a transformed group, since `getBBox` is local,
and an anchor without finite coordinates). Handing the hit element to the
outline (§4.1.3) saves bytes. If W5 still measures more than 8,429, the
movable parts, grid keys, Ctrl+Home/End, the edge re-announce and the
re-hit after `duration`, move behind a core hook into an opt-in
`hx-plot-shapes.js` with its own budget (`S('hit' | 'mark' | 'step')`,
beside `B` and `T`). The re-hit is only 23 bytes gzipped, so in practice
the grid keys (W10) are the only part worth moving, and only if W10
measures over.
The core always keeps mode `el` hover, anchors, the outline **with its
halo**, select and index-order keys: the halo is what gives the outline
3:1 against the slot fills (the ink alone, `--hp-text` #efefef, measures
about 2.4 to 3.2:1 against the dark slots by the accessibility review's
figures, which W5's contrast test re-measures), so it is never optional.
This is DESIGN.md's overflow rule applied before the budget moves.

Tests: `fakedom.mjs` gains a per-test `elementsFromPoint` hook and
per-element rect stubs (not a global `getBoundingClientRect`, which the
tooltip code would then mis-correct); `conformance.test.mjs` gains
`hoverTarget` (stub the hit to `[data-hp-i=N]`, check tooltip, outline `d`
and select) and `keys` expectations; a client test steps from a
target-less row to a slice and back (the `own()` collision). `client/browser/`
gains real hits: slice centroids, a label over a slice, the donut hole, a
transparent wedge, the clip edge, a touch tap-tap-select, a sideways scrub
under implicit capture, a vertical scrub on a row-band chart that pans the
page and hides cleanly, a swap under a resting pointer, a view-transition
swap, a forced-colours case, and the outline's contrast against every slot.
G1's `client/browser/g1-el-hit.browser.mjs` (on the spike branch) is the
starting point, with what G1 learned (G1 §2.5 and the verifier's notes):

* drive touch with CDP `Input.dispatchTouchEvent` under
  `Emulation.setTouchEmulationEnabled`, which reaches the compositor (a
  vertical drag scrolls the page); `Input.synthesizeScrollGesture` with
  touch did not scroll in headless Chrome. Read `scrollY` about 400 ms
  after the gesture ends;
* trace the whole frame (CDP Tracing, `devtools.timeline`), not only the
  script: paint, prepaint, layerize and commit about double it (§4.13);
* read each chart's own focus outline and tooltip, not the document's
  first;
* test the halo on the dark theme (§4.11), the tooltip trap at 16 and
  24 px a frame with a click after each, and a view transition over an
  `hp-anim` chart (§4.1.3);
* not covered by G1, still owed by W5: Firefox and WebKit, forced
  colours, the outline's contrast against all 8 slots, the history-cache
  save with the halo, targets inside transformed groups, and native
  tooltips (manual, §4.5).

### 4.13 Errors, ignored fields, caps and costs

**Data values never cause an error.** Today `Render` fails only on
structure (lengths, mixed kinds, repeated categories, slots, too many
series, the id, the size); `checkSeries` never inspects a value, and NaN,
±Inf and values beyond 1e300 are missing. The new marks keep that rule, so
a live chart cannot turn into a 500 because of one bad tick:

* values that cannot be drawn are **missing**, and the description gives
  their count: a negative pie or treemap size, a candle whose high is below
  its open or close (or low above), box `Stats` out of order, a radar value
  below the centre, a negative diverging level or unit count, a log value
  at or below zero, a heatmap time outside years 1 to 9999;
* errors stay for structure: lengths, duplicates, bad configuration
  (`Hole` out of range, `Min ≥ Max`, uneven bin edges), and counts of
  input items (slices, leaves, cells, spokes, series);
* where a count of *drawn things* depends on values (unit icons), the
  chart adapts instead of failing (§6.5).

**Ignored, not errors.** A `Chart` field that does not apply to a mark is
ignored, as `Stack` is ignored for lines today, and each mark's godoc says
which: `Stack` on waterfalls, boxes, candles and element charts;
`BarWidth` on element charts, and its grouping on waterfalls (it still
caps a waterfall step, a box and a candle's body, as bars are capped:
§5.2 and §5.3; W3, agreed 2026-12-03); `Y.Zero` on element charts; `X.*` on element charts except the
heatmap (labels, hiding, time formats) and the radar (`X.Hide` hides spoke
labels); `Y.Domain` on element charts except the radar (the radius) and
the heatmap (the bin extent); `Y.Ticks` except the radar (rings).
`Y.Format`, `Y.Unit` and `Y.Label` format and name values everywhere.
Errors remain only where the output would be wrong: a log axis under
bar-like marks (bars, bins, waterfalls, funnels, bullets, diverging bars
need a zero), and `Horizontal` on marks that cannot transpose (§4.6).

**Caps** (input counts, errors naming the mark), provisional until each
wave's benchmark confirms them: 8 coloured pie slices at most, lowered to
what the W0 helper passes for the slice ring (§6.1); 500 treemap leaves;
2,000 heatmap cells; 3 to 12 radar spokes and at most 5 radar series.

**Costs.** No chart has a render budget today beyond CLAUDE.md's "well
under 1 ms for typical charts". The implementation review measured the
current code as a lower-bound proxy: 1,000 stacked bars in 3.1 ms and
256 KB, 5,000 in 10.6 ms and 1.08 MB (about 216 bytes per element);
element-chart cells add a `<title>`, `data-hp-i`, an id and a JSON row
with an anchor, so they cost more. Each wave adds benchmarks and states
the result in DESIGN.md: `BenchmarkRenderPie8`, `Heatmap168` (7 × 24, the
typical case) and `Heatmap2000` (the cap), `Treemap500`, `Radar6x3`,
`Box` over 4 × 1,000 samples (W3: `BenchmarkRenderBox4x1000`), `Units1000`.
No benchmark or work test goes past what a page would show (about 1,000
points) or a mark's own cap (decided 2026-12-24).
Target: under 1 ms for the typical
sizes, and a documented time and size at each cap; a cap that misses a
reasonable figure is lowered before its wave lands. W3 measured
(DESIGN.md, "Testing standards"): 2 boxes × 8 categories × 200 samples
in about 0.14 ms; 10⁶ samples in about 77 ms and 782 KB, with about
7,000 outliers, every one drawn: **no outlier cap** (decided 2026-12-03;
a page with that much data passes `Stats`); 250 daily candles with a
moving average in about 1.08 ms after formatting each value with parts
once per render (decided 2026-12-03), still above the target.

**Hover at the caps (measured, G1 §2.8 with the verifier's
corrections).** In Chrome 158, headless on Windows, a whole hover frame
(script plus paint, prepaint, layerize and commit) costs about 1.4 to
2.0 ms at the heatmap cap (2,000 cells in one group), about 0.7 ms at
the treemap cap (500 leaves in 25 groups), and about 1.3 to 1.5 ms for
today's mode `band` over 2,000 bars; about 6 to 8 ms under 4× CPU
throttling. Mode `el` costs 1.1 to 1.4 times a band chart of the same
count for the whole frame (the script alone is about 3.5 times, which
the paint hides). Hit testing is linear in the targets under one parent.
Script-only figures are bimodal across runs (render median 0.29 to
0.6 ms at the heatmap cap, worst frame up to about 5 ms), so W5's frame
test traces the whole frame. **The caps hold for hover**; the server's
render time and output size at each cap remain W9's and W10's to
measure. At the heatmap cap the cells' `<title>`s are 9% of the chart's
bytes (60,900 of 679,424).

## 5. Cartesian charts

Each chart lists its Go API, validation, SVG, hover rows, table,
description and native title, ids, live and gesture behaviour, edge cases,
fixture, the Python and Node work, and effort (S, M, L per server). Errors
all start `hyperplot: mark {i} ({Kind} "{name}"): `, written `…:` below,
and use the existing templates (`X has %d values but Y has %d`,
`category %q appears more than once`). Validation lists only errors;
values that cannot be drawn are missing (§4.13).

### 5.1 Waterfall (W2)

```go
// Waterfall draws a running total as floating bars: each step's bar spans
// from the total before the step to the total after it. Increases are drawn
// hollow and decreases filled, both in the series color, and every value
// states its sign; totals are drawn from zero in neutral ink. A Waterfall is
// the chart's only data mark (annotations may join it). Chart.Stack and
// Chart.BarWidth's grouping do not apply and are ignored.
type Waterfall struct {
	Name   string     // the series, in tooltips, the table and the description
	X      Categories // the steps, in order, each at most once
	Y      []float64  // the change at each step; missing skips the step (the total carries over)
	Totals []bool     // optional, one per step: drawn from zero to the running total; a valid Y there is added first (an opening balance), NaN is a pure subtotal
	Slot   int
}
```

* **Validation**: `…: category "Q2" appears more than once`; `…: Totals
  has 5 values but X has 6`; `…: a Waterfall needs a linear Y axis` (with
  `Y.Log`); sharing per §3.5.
* **SVG**: one `g.hp-series`; per drawn step
  `path#{id}-b-{sk}-{ck}.hp-bar.hp-up|hp-down|hp-total` with square ends
  and grouped-bar width (at most `BarWidth`), hollow bars inset by half
  the 1.5 px stroke so both kinds have one outer size; between drawn
  neighbours a 1 px `path#{id}-l-{ck}.hp-link` at the running total. Zero
  and every running total are in the y domain. `rect.hp-band-hl` as in
  band charts.
* **Rows**: mode `band`; `t` the step; one entry,
  `[slot, name, "Change +12; Total 140"]`, a total step `"Total 140"`. A
  skipped step has no data of its own: its value is `"–"` and both its
  part cells are missing (the carried-over total is on the next drawn
  step).
* **Table**: Step | Change | Total (part columns); a total step's Change
  cell is missing.
* **Description**: "Waterfall chart of Cash flow over 6 steps, from Opening
  to Closing. Running total from 0 to 140; changes from −30 to +50. Y axis
  0 to 150." **Title**: `"Cash flow · Q2: Change −30; Total 110"`.
* **Legend**: none under `LegendAuto`; `LegendShow` explains the encoding
  with three keys (Increase, Decrease, Total).
* **Live**: constant command sequences, so `d` transitions and the tween
  apply; a direction change swaps the class. No slide (band). Select:
  `hp-x` the step, `hp-series` the name. No brush.
* **Labels**: optional value labels at each bar's outer end, only when
  every one fits its band step less 4 px; otherwise none.
* **Edge cases**: empty or all missing: "No data"; one step; a total that
  crosses zero straddles the baseline; more than about 40 steps thins band
  labels.
* **Fixture `waterfall-band`**: Opening (total 100), +30, −20, a NaN step,
  Closing (total). Checks: one series group, 4 `path.hp-bar` with `-b-`
  ids, classes (`should`), `-l-` links, mode `band`, 2
  `th[data-hp-part]` in the table, part labels "Change" and "Total"
  (`should`), the `"–"` row with both part cells missing. Client: band hit
  and select detail.
* **Python and Node**: running totals, classes, links, parts table. S.
* **Effort**: Go M (with the parts mechanism); validators M (both table
  checkers' column mapping); Python and Node S each.

### 5.2 Box plot (W3)

```go
// Box draws a box-and-whisker summary per category: a box from the first to
// the third quartile, a line at the median, and whiskers. Several Box marks
// over the same categories are drawn side by side; Chart.Stack is ignored.
type Box struct {
	Name    string
	X       Categories
	Samples [][]float64 // observations per category; missing values ignored; quartiles by R type 7 (NumPy's and d3's default); not modified
	Stats   []BoxStats  // precomputed summaries instead; exactly one of Samples and Stats; no outliers or counts
	MinMax  bool        // whiskers to the extremes, no outliers; default Tukey 1.5 IQR, beyond drawn as outliers
	Slot    int
}

// BoxStats is a precomputed box summary. One with a missing field, or
// whose fields are not in order, is not drawn and reads as missing.
type BoxStats struct{ Low, Q1, Median, Q3, High float64 }
```

* **Validation**: `…: set one of Samples and Stats`; `…: Samples has 3
  values but X has 4`; `…: category "eu" appears more than once`.
* **SVG**: per category `path#{id}-b-{sk}-{ck}.hp-box` (box, whiskers and
  caps in one path with a constant command sequence),
  `path#{id}-m-{sk}-{ck}.hp-median`, and `circle.hp-outlier` per outlier
  (sorted; titles stop after 50 per box). Grouped-bar width, at most
  `BarWidth` (§4.13). The y domain covers whiskers and outliers; zero is
  not forced. **No outlier cap** (W3, decided 2026-12-03): every outlier
  is drawn, which costs about 7,000 circles and 782 KB at 10⁶ normal
  samples; a page with that much data passes `Stats`.
* **Rows**: mode `band` (vertical) or `el` row bands (horizontal); value
  `"Low 2; Q1 4; Median 5; Q3 7; High 9; Outliers 2 (21, 40); n 40"` (up
  to 10 outlier values, then `"…"`; from `Stats` only the five numbers).
* **Table**: part columns per series (colgroups with two Box series).
  **Description**: "Box plot of Latency over 4 categories, from eu to us.
  Y axis 0 to 120 ms. Whiskers reach 1.5 interquartile ranges; 7
  outliers." (plus "1 summary is out of order and not shown." when a
  `Stats` entry is skipped). **Titles**: box `"Latency · eu: Low 2 ms; …;
  n 40"`, outlier `"Latency · eu: outlier 40 ms"`.
* **Live**: box and median tween; outliers matched by position, count
  changes snap. Select (band); no brush.
* **Edge cases**: an empty sample `"–"`; n = 1 is a flat box without
  whiskers; all equal is flat; many samples cost one sort per category
  (benchmark); on a log axis (W12) values ≤ 0 are left out and counted.
* **Fixture `box-band`**: two series × two categories; A from samples
  (`[1,2,3,4,5,6,7,8,9,40]`, whose R-7 quartiles are Q1 3.25, median 5.5
  and Q3 7.75, with one outlier, 40), B from stats (`[2,4,5,7,9]`, median
  5). The README defines `samples` by R-7 and 1.5 IQR fences, so the
  outlier count could be a plain check; it stays `should`, as W2's
  checks of the server's choices did. Checks: `-b-` and `-m-` ids, outlier
  count (`should`), the part-column count and colgroups, part labels and
  B's `"Median 5"` (`should`), mode `band`.
* **Python and Node**: R-7, Tukey fences, the path, outliers, colgroups.
  M each.
* **Effort**: Go M.

### 5.3 Candlestick (W3)

```go
// Candle draws one candlestick per x value: a wick from Low to High and a
// body from Open to Close. A candle that closes at or above its open is
// hollow and one that closes below is filled, in the series color, so
// direction never depends on hue; a body too narrow to show that is drawn
// as an OHLC bar instead (open tick left, close tick right). A chart holds
// one Candle; lines (a moving average) and annotations may join it.
// Chart.Stack is ignored; Chart.BarWidth caps the bodies.
type Candle struct {
	Name                   string
	X                      Values // Times, Floats or Categories; each at most once
	Open, High, Low, Close []float64
	Slot                   int
}
```

* **Validation**: `…: Close has 29 values but X has 30`; `…: x value
  2026-03-03T14:05:00Z appears more than once`; one Candle per chart;
  `Horizontal` is an error (§4.6). A candle whose high is below its open
  or close, or whose low is above them, is missing (§4.13).
* **SVG**: `path#{id}-b-{sk}-{xk}.hp-candle.hp-up|hp-down`, wick and body
  in one path (the wick never crosses a hollow body; a doji is a
  zero-height body). Width: band thickness on Categories; on time or
  linear `0.6 ×` the smallest gap between drawn candles, at most
  `BarWidth` (§4.13). **X edges** (W3, decided 2026-12-03): an automatic
  x domain on time or linear is widened on each side by half the
  smallest gap between drawn candles, so the first and last bodies are
  whole. On a time axis that is the extent of every x value (every
  series, drawn or not) ± the pad, exact to the nanosecond and clamped
  to years 1 to 9999; on a linear axis the extent is made nice first and
  each end then moves out only where it falls short (`lo = min(nice lo,
  xMin − pad)`, `hi = max(nice hi, xMax + pad)`), because padding before
  rounding could add a whole tick step per side. No padding with fewer
  than two drawn candles, on Categories, or with a fixed `X.Domain` or
  `X.TimeDomain`, which a sliding window keeps exactly.
  **Below 5 px** a hollow body has no readable interior under a 1.5 px
  stroke, so every candle of the chart is drawn as an OHLC bar,
  `path.hp-candle.hp-ohlc.hp-up|hp-down` (the wick, a tick left at the
  open and a tick right at the close, each 3 px), which carries direction
  by position; the class still names the direction for styling. The y
  domain is the lows' and highs' extent.
* **Rows**: mode `x` on time or linear (a crosshair, consistent with a
  moving-average line), `band` on Categories; value
  `"Open 10.2; High 12; Low 9.8; Close 11.5; Change +1.3"`.
* **Table**: part columns, plus plain columns for line series.
  **Description**: "Candlestick chart of ACME. X axis time from … to ….
  Y axis 180 to 200 USD. 12 candles closed up (hollow) and 8 down
  (filled)." ("…closed up and 8 down, drawn as OHLC bars." when narrow.)
  The title, the tooltip value and the table's part cells read one
  string per candle, formatted once per render (W3, decided 2026-12-03;
  byte-identical output).
* **Legend** (W3, decided 2026-12-03): the encoding, as the waterfall's
  is: in place of the name, a hollow "Up" key and a filled "Down" key in
  the series color (classes `hp-up` and `hp-down` on `rect.hp-key`, as
  the waterfall's keys have; no new CSS), then the keys of any lines in
  series order. `LegendAuto` still counts series: a lone candle has no
  legend, a candle with a moving average shows Up, Down and the average.
  The keys stay hollow and filled in the OHLC form.
* **Live and gestures**: slides on a time window; overscan candles are
  drawn clipped without rows; select and brush on time or linear.
* **Colour**: no regional red/green option (§11); a page may restyle
  `.hp-up` and `.hp-down`.
* **Edge cases**: irregular gaps (weekends) narrow the bodies (the godoc
  suggests Categories for trading days); a missing value: no candle, and
  `"–"` where its x has a row (always on Categories; on time or linear
  only when a line has a point there, since a lone missing candle gives
  no row); on a log axis (W12) values ≤ 0 are missing.
* **Fixture `candle-time`**: four candles (up, down, doji, one NaN) on
  time x, with an automatic x domain (W3: the padding above gives 13:55
  to 14:35, a `should`; any domain passes the number pattern). Checks:
  mode `x`, 3 `xs`, ids, classes `should`, native titles counted
  (`should`; the grammar matches text exactly, and headings are
  presentation), the part-column count, `keyX`. Client: hover snap,
  select and a brush value; the frame check (`frameOf`, kind time) is
  the per-frame precondition of a slide, and no second frame checks the
  slide itself (W3). A golden at a narrow width pins the OHLC form.
* **Python and Node**: width rule, both paths, parts. M each.
* **Effort**: Go M.

### 5.4 Bubble (W4)

```go
// Dot gains:
	// Size makes the dots bubbles: one value per point, drawn as the dot's
	// area (the radius grows with the square root of the size) on the scale
	// Chart.Bubble sets for every Dot, so bubbles in different series
	// compare. A point whose size is missing or negative is not plotted.
	// Bubbles are drawn in data order: put large ones first. nil draws
	// ordinary dots.
	Size []float64

// BubbleScale configures the bubble scale shared by every Dot with Size.
type BubbleScale struct {
	Label  string               // names the size; "Size" when empty
	Unit   string
	Format func(float64) string // nil: the compact value format
	Max    float64              // the size drawn at Radius; 0 uses the data's largest (fix it for live charts)
	Radius float64              // px of a bubble of size Max: 20 by default
}

// Chart gains:
	Bubble BubbleScale
```

* **Validation**: `…: Size has 11 values but X has 12`; `hyperplot:
  Bubble.Max -3 is not a positive finite number`; `hyperplot:
  Bubble.Radius 900 is out of range (1 to 1000)`. Sized and plain dots may
  mix.
* **SVG**: `circle.hp-dot.hp-bubble` with `r = Radius·sqrt(size/Max)`
  through `svg.Num`, clamped to a quarter of the plot's shorter side (a
  size above a fixed `Max` can exceed `Radius`; the description says how
  many were clamped), `fill-opacity="0.55"`, in data order. Automatic
  linear (and, from W12, log) domains are padded so the largest radius
  fits; fixed domains are not (the clip cuts). (Superseded on
  2026-12-09: see DESIGN.md, "Bubble padding".)
* **Rows**: mode `xy`, unchanged: `pts` hold the centres, and hits use
  the existing 12 CSS px nearest-centre rule. Value `"41 ms; Requests
  1.2K"`. **Known limit**: on a bubble larger than 12 CSS px, the pointer
  over its outer part activates nothing, or a nearer centre; the circle's
  native title still reads there. A radius field (`rs`, parallel to
  `pts`, which a v1 client ignores) and a radius-aware hit are later,
  additive work, estimated at +120 / +60 bytes of core.
* **Table**: the point table with part columns (Y, then the size label).
  **Description**: "Bubble chart with 2 series: eu-west, us-east. X axis
  … Y axis … Size, Requests, 12 to 4,800 (shown as area)."
* **Labels**: dot labels use per-point obstacles of `r + 0.5` and offsets
  `r + 3` (replacing `dotRadius` in `labels.go`).
* **Live**: `cx`, `cy`, `r` transition; time and linear x slide. A size
  key (two reference circles in the legend row) is later work.
* **Edge cases**: all sizes 0: no visible bubbles, a description note; one
  point draws at `Radius`; NaN y or size: not plotted, no row.
* **Fixture `bubble-xy`**: two series on floats, `bubble.max` fixed,
  radius 16, one big bubble over a small one, one NaN size. Checks: mode
  `xy`; circle `r` values (`should`, ±0.01); the part columns rebuilt.
  Client: a pointer on the small bubble's centre hits the small one.
* **Python and Node**: size channel, sqrt scale, padding, parts. M each.
* **Effort**: Go M; no client change.

### 5.5 Horizontal bars, boxes and dot plots (W6)

**Done** (2026-12-24, with the Python and Node ports). §16 says what the
build changed.

`Chart.Horizontal` (§4.6) with `Bar`, `Box` and `Dot`; the marks are
unchanged.

* **SVG**: no `data-hp-x`, no `data-hp-y`; `data-hp-plot` the plot.
  Vertical gridlines at value ticks, a vertical `line.hp-baseline` at 0 in
  `g.hp-axis-x`, value ticks along the bottom (`text.hp-tick`), category
  labels right-aligned in `g.hp-axis-y`. First in `g.hp-marks`, one
  `path#{id}-e-{ck}.hp-hit` row band per category (§4.1.6), then the
  series groups; bars `path#{id}-b-{sk}-{ck}.hp-bar`, rounded at their
  data end, grouped series top to bottom within a band, `Chart.Stack`
  stacks left and right.
* **Rows**: mode `el`; `pts` at each band's centre y and its longest bar's
  end x; `t` the category; every series (as band rows). Keys top to
  bottom.
* **Table**: as band (one row per category, top to bottom).
  **Description**: "Horizontal bar chart with 2 series: 2025, 2026.
  Categories: 5, from Q1 to Q5. Values 0 to 150 USD." **Titles**: each
  bar as today; each row band its reading, `"Q1: 2025 120, 2026 140"`.
* **Live**: bars and row bands tween `d`; no slide. Select: `hp-x` the
  category, `hp-series` from the clicked bar (empty on the band's empty
  part). No brush.
* **Labels**: category labels thin to every k-th when the band step is
  under `f + 2`, or truncate; never rotated.
* **Edge cases**: one category; negative values extend left; an
  all-missing category keeps its band and reads `"–"`; a fixed `Domain`.
* **Fixture `hbar-el`**: 2 series × 3 categories, one missing value.
  Checks: no `data-hp-x`/`data-hp-y`; mode `el`, 3 rows, 2 entries each,
  `pts` inside the plot; 3 `path.hp-hit` first in `g.hp-marks` with `-e-`
  ids, `pointer-events="all"` and titles equal to the readings; bar ids;
  the missing cell. Client: `hoverTarget` on a band from any x inside the
  plot; ArrowDown and ArrowRight step down; ArrowDown on the last row is
  not consumed; slide `unsupported`; select from a bar names its series.
* **Python and Node**: transposed band layout, row bands, the `el` writer.
  M each.
* **Effort**: Go L (layout, axes, grid, legend placement, labels, hover
  and desc all transpose; both orientations go through the golden review
  and the fuzzer).

### 5.6 Funnel (W6)

**Done** (2026-12-24, with the Python and Node ports). §16 says what the
build changed.

```go
// Funnel draws the stages of a process as centred horizontal bars, top to
// bottom, each as wide as its value, with each stage's conversion from the
// one before and from the first. Bars, not trapezoids, so width alone
// carries the value. A Funnel is drawn alone and always horizontal.
type Funnel struct {
	Name string
	X    Categories // the stages, in order, each at most once
	Y    []float64  // negative or missing values are not drawn
	Slot int
}
```

* **Validation**: `…: category "Paid" appears more than once`; sharing
  per §3.5; `…: a Funnel needs a linear Y axis` (with `Y.Log`).
* **SVG**: no value ticks or grid; `g.hp-axis-x` present and empty; row
  bands as §4.1.6; per stage `path#{id}-b-{sk}-{ck}.hp-bar.hp-funnel`
  centred, `value / max ×` the plot width, 2 px corners; value labels
  (`"1,200 · 40%"`) in a reserved right margin, so they always fit.
* **Rows**: mode `el`; one entry (a single series), value `"1,200;
  Conversion 40%; Overall 12%"`; the first stage `"12,000"`. Conversion is
  value ÷ the previous drawn value, overall value ÷ the first, at 3
  significant digits (they may exceed 100%); a previous stage of 0 leaves
  its part out.
* **Table**: Stage | Signups | Conversion | Overall (part columns).
  **Description**: "Funnel of Signups over 5 stages, from Visit (12,000)
  to Paid (310): 2.6% of the first stage."
* **Edge cases**: one stage is full width; non-monotone allowed; all zero:
  "No data"; more than 12 stages: the godoc advises against it.
* **Fixture `funnel-el`**: 4 stages, one zero. Checks: no geometry
  kinds, mode `el`, 3 part columns, labels "Conversion" and "Overall"
  (`should`), the first row's single part, missing cells.
* **Python and Node**: reuse W6's row-band layout. S each.
* **Effort**: Go S–M after horizontal bars.

### 5.7 Log scale (W12)

**Done** (2026-12-23, Go, PR A; the Python and Node ports 2026-12-24). [DESIGN.md](../DESIGN.md)
"Log axes" is what was built. Beyond this plan: shapes, cells,
`EqualScale`, and candles on a log x are errors too; powers of ten are
thinned to at most one and a half times the tick count, not to
`plotH/50`; and a fixed domain narrower than one part in a million is an
error.

```go
// Axis gains:
	// Log draws the axis on a base-10 logarithmic scale, for heavy-tailed data
	// such as latency percentiles. Values at or below zero cannot be placed:
	// they are not drawn, and the description says how many were left out.
	// On X it needs Floats. Bars, areas, bins, waterfalls, funnels, bullets
	// and diverging bars need a linear Y axis, and Zero cannot be set.
	Log bool
```

`scale.Log{Domain, Range [2]float64}` with `Map`, `Invert`, `Ticks(n)`,
`Nice()`, `TickFormat`. Nice rounds outward on 1-2-5 (120–480 becomes
100–500). Ticks: within a decade, the linear nice ticks; up to three
decades, 1, 2 and 5 per decade; beyond, powers of 10, thinned to every
k-th decade to fit `plotH/50`. Labels use the compact format (`1`, `10`,
`1K`).

* **Validation** (configuration only): `hyperplot: Y axis: a log scale
  needs a positive Domain, got [0, 100]`; `hyperplot: Y axis: Log and Zero
  cannot both be set`; `hyperplot: mark 0 (Bar "x"): bars need a linear Y
  axis; a log axis has no zero`; `hyperplot: X axis: Log needs Floats x
  values; mark 0 (Line "p50") has Times`.
* **Wire**: `data-hp-y="log y0 y1"`, `data-hp-x="log d0 d1"` (§4.4).
  Points at or below zero are missing (no `xs`/`pts` entry; `"–"` in x and
  band rows).
* **Description**: "Y axis Latency, 1 to 10,000 ms, log scale. 3 values at
  or below zero are not shown."
* **Live and gestures**: log y slides like linear; log x never slides (a
  v1 client treats it like `band`), select works, brush does nothing (a
  log brush in `hx-plot-brush.js` is later work, about 150 / 80 bytes
  estimated, inside its 736 / 313 headroom).
* **Edge cases**: all values ≤ 0: "No data", domain [1, 10]; one value: a
  decade around it, niced; a fixed `Domain` with d0 ≤ 0 is an error.
* **Fixtures**: `log-y` (a time line through 1, 30, 900 and 0; checks
  `^log ` on `data-hp-y`, 3 `xs`, the missing row, the description
  `should`); `log-x` (a scatter on log floats; `keyX` with the log map;
  client: slide `unsupported`, no brush, hover works).
* **Python and Node**: a log mapper, the 1-2-5 nice rule, ticks. M.
* **Effort**: Go M+ (`scale.Log` S–M, the `axisScale` interface through
  layout and axes M); Python and Node M each.

### 5.8 Vertical rules and shaded ranges (W13)

```go
// RuleX draws a vertical line across the plot at each x value, such as
// deploys or incidents. Like RuleY it is an annotation: no slot, no legend
// entry, no tooltip. Rules move with a sliding window.
type RuleX struct {
	X      Values   // Times, Floats or Categories (drawn at the band centre), the chart's x kind
	Labels []string // optional, one per value, drawn at the top where they fit
}

// SpanX shades the x ranges From[i] to To[i], such as a maintenance window.
// On a band axis a span covers whole bands, From's through To's. A range
// that ends before it starts is not drawn.
type SpanX struct {
	From, To Values   // the same kind and length
	Labels   []string // optional, one per range
}

// SpanY shades the y range From to To across the plot, such as a target
// zone. It joins the y domain, as RuleY does.
type SpanY struct {
	From, To float64
	Label    string
}
```

* **Validation**: `hyperplot: mark 3 (RuleX): X holds Times, but the
  chart's x values are Categories`; `hyperplot: mark 4 (SpanX): Labels
  has 2 values but From has 3`; `hyperplot: mark 4 (SpanX): To has 2
  values but From has 3`. A non-finite or reversed range is not drawn.
* **SVG**: a new group after `g.hp-grid`, before `rect.hp-band-hl`:
  `<g class="hp-annot" clip-path="url(#{id}-clip)" aria-hidden="true">`
  with `path#{id}-a-{k}.hp-span.hp-xa` (SpanX, unclamped up to the ±1e6 px
  clamp and cut only by the clip, so it stays anchored while sliding),
  `path#{id}-a-{k}.hp-span` (SpanY, full width, not `hp-xa`) and
  `line#{id}-a-{k}.hp-rule.hp-rule-x.hp-xa` (RuleX, on a half pixel). The
  group and everything in it carry no `transform`: the slide computes each
  `hp-xa` element's move from its own x, which must be in root units.
  Paths, not rects, so `d` transitions and the slide's `scaleX` apply.
  Labels: `text#{id}-a-{k}-l.hp-label.hp-rule-label.hp-xa` in
  `g.hp-labels`, greedy in mark order, flipped left on collision, dropped
  if that fails (the description lists every mark). Keys per §3.2;
  `RuleY` keeps today's id-less output.
* **Hover, table**: none; annotations are not data. **Description**:
  "Marked: Deploy v2.1 at 2:10 PM; 2 more marks. Shaded: Maintenance from
  2:30 PM to 2:45 PM." (in-domain only, the first 5 of each kind).
* **Extents**: RuleX and SpanX join the automatic x extent and SpanY the y
  extent, as RuleY does today (decided on 2026-12-04, §11 item 11: all
  four join; an explicit domain is kept exactly and clips what is outside
  it).
* **Live**: `hp-xa` elements slide in v1 and new clients alike (spec
  §6.8.3 reserved the class for this). **Gestures**: none;
  `.hp-span{pointer-events:none}` keeps the brush cursor.
* **On a horizontal chart**: data roles hold (§4.6): RuleX at a category is
  horizontal, SpanY vertical.
* **Fixture `annotations-time`**: two frames of a sliding window, one line,
  three RuleX (one outside, one leaving), a SpanX across the window start,
  a SpanY. Checks: `g.hp-annot` before `g.hp-marks` with the clip; counts;
  `-a-` ids `unique` and `stable`; `forbid.where`
  `{sel: "g.hp-annot", attrs: ["transform"], deep: true}`; the description
  (`should`). Client: `anchored` includes them; slide decision `slide`.
* **Python and Node**: the annotation layer. S each.
* **Effort**: Go S–M.

**W13 status: done** (2026-12-04), ahead of the waves before it, at the
request of Puckdelta (a downstream app under a strict CSP: a game chart
with period rules and power-play spans). The maintainer's decisions of
that day settle what this section left open or override it:

* **Extents** (§11 item 11): annotations join the automatic domains, as
  above. An explicit `X.Domain`, `X.TimeDomain` or `Y.Domain` is kept
  exactly; an annotation outside it is still written (x clamped only at
  ±1e6 px) and clipped by `#{id}-clip`, has no label, and the
  description leaves it out.
* **`Class`** on `RuleX`, `SpanX` and `SpanY`, with v0.4.0's rules and
  errors, per mark rather than per range, after the `hp-*` classes on
  each rule's `line` and span's `path`, never on a label, and not part
  of the annotation key. Spec §3.3's author-class paragraph and
  Appendix C's row cover annotation elements. DESIGN.md ("CSS")
  documents an order-independent recipe at (0,3,0), wrapped in
  `@media (forced-colors: none)` so the theme's forced colours still
  apply.
* **Short spans**: a span is drawn from x(From), `max(x(To) − x(From),
  1)` px wide, so it never vanishes; equal ends give 1 px; on a band
  axis it covers From's band start to To's band end. A reversed,
  missing or non-finite range is not drawn and is not an error.
* **Labels**: a `RuleX` label at the top of the plot and a `SpanX` label
  just inside its span's left edge, greedy in mark order. A rule's label
  flips left on collision and is dropped if that fails; a span's label
  never flips: it is drawn inside its range where it fits, and dropped
  otherwise. A `SpanY` label at its right end, as a `RuleY`'s.
* **Fixtures**: `annotations-time` as above, and `annotations-linear`
  (Puckdelta's chart: Floats x with an explicit domain [0, 65], period
  rules at 20, 40 and 60, two classed `SpanX` marks with overlapping
  ranges and a short one, a span to the domain's end, and a rule at 70
  outside the domain). Both are required of Python and Node.
* **Horizontal**: `Chart.Horizontal` did not exist yet, so the
  horizontal bullet above was left for W6, which built it (§16). `RuleY`
  is unchanged (in `g.hp-rules`, without ids).

### 5.9 Bins: histograms and bars on time or numeric x (W14)

```go
// Bins draws one bar per interval of a numeric or time x axis: a histogram,
// or counts per time bucket. Bar i spans Edges[i] to Edges[i+1] and fills
// its interval less a 1 px gap, with square ends. The edges are evenly
// spaced; for calendar months or other uneven buckets, use Bar over
// Categories. Several Bins in one chart share their Edges and are drawn
// side by side, or stacked with Chart.Stack.
type Bins struct {
	Name  string
	Edges Values    // Floats or Times, strictly increasing and evenly spaced, one more than Y
	Y     []float64 // one value per interval
	Slot  int
}

// BinEdges returns about n evenly spaced edges at round numbers covering
// every valid value. BinCounts counts values per [edges[i], edges[i+1]),
// the last interval closed. Neither modifies its input.
func BinEdges(values []float64, n int) Floats
func BinCounts(values []float64, edges Floats) []float64
```

* **Validation**: `…: Edges has 13 values; want 14 (one more than Y)`;
  `…: Edges must increase (edge 4, 30, is not above edge 3, 30)`;
  `…: Edges must be evenly spaced (interval 3 is 20 wide, interval 0 is
  10)`, exact for Times (milliseconds), within 1e-9 of the interval for
  Floats; `…: Edges must be Floats or Times`; `hyperplot: mark 1 (Bins
  "b"): Edges differ from mark 0's; Bins in one chart share their edges`;
  `…: Bins need a linear Y axis`.
* **Why even edges**: mode `x` hovers the nearest `xs` (`hit()` in
  `client/hx-plot.js` takes `nearestIndex`), not the containing interval.
  With edges 0, 10, 100 the centres are 5 and 55, and a pointer at 25,
  inside the second bin, would read the first, in the 0.2.0 client as in
  a new one. Even edges make the nearest centre the containing interval.
  Uneven bins would need an interval field that new clients use for
  containment while v1 clients still misread, which is a version decision
  under §2.3, left for later.
* **SVG**: `path#{id}-b-{sk}-{binKey}.hp-bar.hp-bin`
  (`M x0+0.5 base V top H x1−0.5 V base Z`; no gap under 3 px). The x
  domain is first to last edge (Floats not niced, so bars meet the plot
  edges). Baseline at 0. `line.hp-crosshair` as mode `x`. This is the
  exception to DESIGN.md's 24 px bar cap (§9). Lines, areas and dots on
  the same x kind may share the chart (a threshold or a moving average).
* **Rows**: mode `x`; `xs` the interval centres (inside the domain only);
  `t` the interval (`"10–20 ms"`, `"2:05–2:10 PM"`); `k` the **centre**
  in the number or time value form, so `k` maps through `data-hp-x` to
  `xs` exactly (spec §4.2) and `keyX` holds.
* **Table**: one row per interval, the range as row header, one column
  per series. **Title**: `"Latency · 10–20 ms: 42"`. **Description**:
  "Histogram of Latency: 12 intervals from 0 to 120 ms. Y axis 0 to 340."
  (on Times: "…24 intervals of 5 minutes from … to …").
* **Live and gestures**: time bins slide (`scaleX` is exact for full-width
  paths); select sends the centre key and a server matches "the interval
  containing it"; brush works; a keyboard range sends two centre keys and
  a server SHOULD widen the range to the edges of the intervals that
  contain `hp-x0` and `hp-x1` (spec §5.3; `docs/htmx.md` and the `hx`
  godoc show the pattern). §11 asks whether start keys would be better.
* **Edge cases**: one interval; zero count `"0"`, drawn as nothing; NaN
  `"–"`; thousands of intervals (no gap, unique ids); Times across DST
  (exact instants, so a day bucket is 24 hours).
* **Fixtures**: `bins-linear` (4 intervals, one NaN; mode `x`, centres,
  `keyX`, ids, bars fill the interval `should`); `bins-time` (two frames of
  a 5-minute window with one overscan bucket; client slide and
  `anchored`).
* **Python and Node**: edges, centre keys, range headings. S–M each.
* **Effort**: Go M.

**W14 status: done**, with the Python and Node ports. Built as
above, with these differences and additions:

* `Bins` has `Class`, as every series does, and no `Keys`.
* On a log axis (W12), x or y, `Bins` is an error; the one for
  `Chart.Horizontal` is left to W6.
* No edges, or one, with no `Y` is an empty series, so a live chart with
  no data yet draws "No data" (`BinEdges` of nothing returns nil).
* Edges that are `Floats` may also differ by a few units in the last place
  of the largest edge, which exceeds 1e-9 of a narrow interval far from
  zero.
* An interval whose value is missing keeps its row, reading `"–"`: without
  one the nearest-x hover would read its neighbour (now a SHOULD of spec
  §3.5). One whose centre is outside the domain is drawn, clipped, without
  a row.
* Headings keep the date (`"Mar 3, 2026 2:05–2:10 PM"`), as every time
  heading does; whole days read as dates; a range from a negative number is
  written `"−20 to −10 ms"`.
* Side by side, the bars of one interval are 1 px apart and intervals a
  fifth of their width, at most 8 px, so that each interval reads as a
  group.
* In the row of a line's or dot's point away from a centre, a `Bins` reads
  the interval that holds that x, so a threshold or a density curve never
  makes a drawn bar read `"–"` (a SHOULD of spec §3.5).
* The clip's overhang is 1 px, not 6, beside no plain dots, so that the
  overscan bucket does not show as a sliver past the axis.
* The bars' ids are keyed in axis order (spec §4.1), overscan included.

## 6. Element charts

These charts take the chart for themselves (§3.5) and go through the
element pipeline (§4.7). They write no `data-hp-x` (the heatmap may write
`band`) and no `data-hp-y`. Fields of `Chart` that do not apply are
ignored (§4.13); caps on input counts are errors naming the mark.

**Colour.** These marks put several slot colours side by side or in two
dimensions, while the palette is validated for adjacent slots (`i`,
`i+1`), and DESIGN.md records that more than 3 series fail the all-pairs
colour-vision checks. So no element chart identifies more than 3 colours
by colour alone: a pie labels every slice (labels are never dropped), a
treemap labels its groups, and every adjacency a mark can produce is
checked with W0's helper in the mark's wave.

### 6.1 Pie and donut (W5, with mode `el`)

```go
// Pie draws the parts of a whole as slices of a circle, clockwise from
// 12 o'clock in the order of X. Hole above 0 makes it a donut. A Pie is
// drawn alone. Use it for about five parts at most; to compare totals or
// many parts, use bars or small multiples. Every slice is labelled beside
// the pie; labels that would collide move to columns at the sides with
// leader lines, and are never dropped.
type Pie struct {
	Name     string     // the whole, e.g. "Spend": names the values in tooltips and the table
	X        Categories // one category per slice, each at most once
	Y        []float64  // sizes; NaN, and values below 0, are missing
	Slots    []int      // optional pins, parallel to X; 0 picks the lowest free slot
	Other    string     // optional: the category drawn in neutral ink, last (it still counts toward the slice cap)
	Hole     float64    // inner radius as a fraction of the outer, in [0, 0.9]
	NoLabels bool       // leave out the labels beside the slices; at most 3 coloured slices
}

// Fold keeps the keep largest parts and sums the rest into other, for Pie.
func Fold(x Categories, y []float64, keep int, other string) (Categories, []float64)
```

* **Validation**: `…: X has 3 values but Y has 4`; `…: category "a"
  appears more than once`; `…: Slots has 4 values but X has 5`; `…: Hole
  0.95 is outside [0, 0.9]`; `…: 9 slices; at most 8, Other included
  (fold the rest into Other)` (wraps `ErrTooManySeries`; the cap becomes
  what W0's helper passes, see Slots); `…: Other "x" is not a category`;
  `…: NoLabels needs at most 3 coloured slices; 5 would be told apart by
  colour alone`; `…: Height 120 is too small for 8 slice labels; at least
  180` (the side columns need `slices × (f + 2)`; the check uses the
  number of slices in X and the chart's size alone, whether or not the
  labels collide, so it never depends on the values); pin errors as for slots
  today. A negative size is missing and counted in the description.
* **Slots**: unpinned slices take slots 1, 2, … in X order, so
  neighbouring slices are validated adjacent pairs; the ring adds the
  wrap pair (last coloured slice, slot 1), unless Other (neutral, drawn
  last) sits between them. W5 checks every pair the reference can put next
  to each other (consecutive slots and the wrap pair, for 2 to 8 slices,
  both themes, both modes) and sets the slice cap to the largest count
  that passes (the accessibility review estimated the 7-slice wrap pair at
  protan 1.4 in dark mode, so the cap is expected to fall; W0's helper
  measured the 8-slice wrap pair, slots 8 and 1, at ΔE00 6.2 in Trace
  light under protanopia, below `cvdFloorDeltaE`, §4.7). Pinned slots
  (for live pies) can produce other adjacencies; the labels carry identity
  there, and the godoc says to pin in consecutive order.
* **SVG**: one `g#{id}-s-{key(category)}.hp-series.hp-sN` per slice,
  `data-hp-series` the category, also for a slice of 0% (an empty group,
  so its slot, legend key and select stay stable across frames). Other
  holds a slot like any slice but adds `hp-neutral`, which draws it in
  neutral ink, and its entry uses slot 0. Inside each group
  `path#{id}-e-{rowKey}.hp-slice` with `data-hp-i`, `fill="currentColor"
  stroke="#fff" stroke-width="2"` (the stylesheet sets the surface
  colour) and a `<title>` holding the reading, `"Compute: Spend $450K;
  Share 45%"`. Over 180° sets the large-arc flag; a 100% slice is two half
  arcs (a donut adds the reversed inner circle); a 0% slice has no path
  but keeps its row. `g.hp-labels` carries `pointer-events="none"`.
* **Labels**: `"Compute 45%"`. First, each at mid-angle, radius R + 8,
  anchored start on the right half and end on the left. If any two
  collide, every label moves instead to a column at x = cx ± (R + 16),
  right half and left half apart: each at its mid-angle's y, sorted, then
  spread to `f + 2` spacing by one pass down and one pass up within the
  plot, with a 1 px `path.hp-leader` from the rim (R + 2) to the label.
  Never dropped.
* **Rows**: `t` and `k` the category; one entry `[slot, Name, "$450K;
  Share 45%"]`; anchors at mid-angle, mid-radius, except a 0% slice's,
  which lies at its angle on the outer radius plus 8, off every target
  (§4.1.1).
* **Table**: Category | Spend | Share (part columns); the total in
  `<tfoot>`, not a body row.
* **Legend**: one item per coloured slice (`LegendAuto` shows it for two
  or more), Other last; it stays when labels are drawn, so the layout
  never jumps.
* **Description**: "Pie chart of Spend with 4 slices: Compute 45%
  ($450K), Storage 30% ($300K), People 15% ($150K), Other 10% ($100K).
  Total $1M." ("Donut chart" when `Hole > 0`; "No data." when the total
  is 0.)
* **Live**: slices snap (no `hp-anim`, whatever `Chart.Animate` says,
  §4.1.7); ids keep them matched; a fixed input order keeps frames stable
  (the godoc says: sort once, descending, and keep that order). Select:
  `hp-x` and `hp-series` the category, also for the 0% slice (by its
  entry's slot). No brush.
* **Edge cases**: one slice is a full disc or ring; all zero or missing:
  an empty ring in `--hp-grid` and "No data"; more slices than the cap:
  the error, with `Fold`.
* **Fixture `pie-el`**: values 50, 25, 12.5, 12.5, 0 (quarter turns), an
  Other, a category `<b>&"`, `Hole` 0.6, `animate: true` (to check it is
  dropped). Checks: mode `el`, 5 rows and 5 anchors, 4 targets (the 0%
  row has none), titles first and equal to the readings, `-e-` ids, no
  `hp-anim`, `tfoot`, slots 1–3 and 0 (`should`), 5 series groups.
  Client: `hoverTarget` on a slice, the 0% row by anchor (its ring as a
  path), ArrowRight order, select `x` and `series` on a slice and on the
  0% row.
* **Python and Node**: the `el` module (§4.10), sector paths, slot pins,
  labels and leader columns with the ported text widths, `tfoot`. M each.
* **Effort**: Go M (plus the element pipeline, M); client M (mode `el`);
  validators M.

### 6.2 Gauge (W7, with Bullet)

```go
// Gauge draws one value on a 180° arc between Min and Max, with optional
// qualitative ranges and a target tick. A Gauge is drawn alone and snaps
// on live updates; prefer a Bullet where space is tight.
type Gauge struct {
	Name     string
	Value    float64 // NaN is missing
	Min, Max float64 // Min < Max, both finite
	Ranges   []Range // optional, from Min outward, at most 5 (3 is usual)
	Target   float64 // optional reference tick; NaN for none
	Slot     int
}
```

* **Validation**: `…: Min 100 is not less than Max 0`; `…: Min and Max
  must be finite`; ranges as Bullet's (§7.1), inside (Min, Max]. A
  non-finite target is no target.
* **SVG**: one series group holding first a `path#{id}-e-{key}.hp-hit`
  annulus target (`pointer-events="all"`) with the `<title>` reading
  `"CPU: 72%; Target 80%; Range good; Scale 0% to 100%"`, then
  `path.hp-gauge-track` (the track arc, neutral ink), one
  `path.hp-range.hp-rangeN` per range (its own arc), `path.hp-range-edge`
  ticks at each range's end, `path.hp-gauge-value` (its own arc from Min to
  the value, half the track width) and `path.hp-target`. Min and Max as
  `text.hp-label` at the arc ends, the value text centred at twice the
  font size. No `hp-anim`: the value arc's `d` changes, so the gauge snaps
  like a pie (§4.1.7).
* **Rows**: one row, `t` and `k` the Name, one entry `[slot, "", "72%;
  Target 80%; Range good; Scale 0% to 100%"]` (the name is empty because
  `t` names the reading, so the reading and the title are `"CPU: 72%; …"`);
  the anchor at the value arc's end.
* **Table**: one row: Name | Value | Target | Range | Scale.
  **Description**: "Gauge: CPU 72% on a scale of 0% to 100%. Target 80%.
  Range: good (60% to 80%)." The root stays `role="img"` (not
  `role="meter"`, which would claim a widget).
* **Edge cases**: NaN: no value arc, `"–"`, "No data"; a value outside
  the scale clamps the arc, the text stays exact ("above the scale"); a
  target outside the scale is listed but not drawn.
* **Fixture `gauge-el`**: 72 of 0–100, ranges to 50, 80, 100 with labels,
  target 80. Checks: one row, one entry, 4 part columns, `k` the name, the
  title equal to the reading, no `hp-anim`, no geometry kinds. Client: hit
  in the annulus, Enter selects with `x` the name.
* **Python and Node**: arcs. S each.
* **Effort**: Go S.

### 6.3 Radar / spider (W8)

Built; §20 lists what differs from this section.

```go
// Radar draws one series as a closed outline over spokes, one per
// category, clockwise from 12 o'clock. Several Radar marks share the spokes
// (categories in first appearance across marks) and one radial scale from 0
// (or Chart.Y.Domain). Use 3 to about 8 spokes and at most 5 series; more
// than 3 series fail the palette's all-pairs colour-vision checks, so
// compare more in small multiples. Order related spokes next to each other.
type Radar struct {
	Name string
	X    Categories // the spokes this series has values for
	Y    []float64  // NaN, and values below the centre, are missing (the outline breaks)
	Slot int
	Fill bool // a 10% wash inside the outline; off by default: area exaggerates differences
}
```

* **Validation**: lengths; a repeated category; `hyperplot: the chart has
  2 spokes; a radar needs 3 to 12`; `…: 6 Radar series; at most 5`.
  Values above a fixed domain clamp to the rim; the tooltip stays exact.
  Per-spoke scales are rejected (no dual axes).
* **SVG**: `g.hp-grid` holds ring polygons at the ticks and
  `line.hp-spoke`s; first in `g.hp-marks`, one
  `path#{id}-e-{key}.hp-hit` wedge per spoke (centre to rim + 8, ±half the
  spoke angle, `pointer-events="all"`) with the `<title>` reading
  `"Speed: 2025 80, 2026 65"`; then per series `g.hp-series.hp-sN` with
  `path.hp-radar` and `circle.hp-dot`s (titled `"2026 · Speed: 82"`);
  spoke labels as `text.hp-tick` in `g.hp-axis-x`, anchored by angle,
  thinned on overlap; ring values in `g.hp-axis-y`. `data-hp-plot` covers
  the wedges' reach.
* **Rows**: `t` and `k` the spoke; every series, in series order (the
  wedge is outside the groups); anchors at the rim.
* **Table**: spokes × series, like band. **Description**: "Radar chart
  with 2 series: 2025, 2026, over 6 spokes: Speed, Power, … Values 0 to
  100 on one scale for every spoke."
* **Live**: keeps `hp-anim`; vertices move along spokes, so `d`
  interpolation is exact; a change in the spoke set snaps. Select: `hp-x`
  the spoke; `hp-series` from a clicked polygon or dot, else empty.
* **Fixture `radar-el`**: 2 series over 5 spokes, one missing value.
  Checks: 5 wedge targets outside the groups, 2 entries per row, slot
  classes, dot titles. Client: wedge hit; select from a dot names its
  series, from an empty wedge none.
* **Python and Node**: polar scale, ring grid, band-style rows and table.
  M each.
* **Effort**: Go M.

### 6.4 Treemap (W9, with `ky`)

Built; §17 lists what differs from this section.

```go
// Treemap draws each leaf as a rectangle whose area is its share of the
// total. Each Treemap mark is one group, coloured by its slot; several
// marks make a grouped treemap, with each group's name as a header where
// it fits and a heavier border between groups. Leaves are laid out in the
// order given (squarified within each group), so a live chart that keeps
// its order keeps its layout; pass leaves sorted largest first for the
// squarest tiles. Treemaps are drawn alone. Chart.Y.Label names the values.
type Treemap struct {
	Name string     // the group; required when the chart has several Treemap marks
	X    Categories // leaf names, each at most once in the group
	Y    []float64  // leaf sizes; NaN, and values below 0, are missing
	Slot int
}
```

* **Validation**: lengths; `…: category "Compute" appears more than
  once`; `hyperplot: mark 1 (Treemap): a chart with several Treemap marks
  needs a Name on each`; two marks with one name; more than 8 marks (the
  series cap); more than 500 leaves in all.
* **Layout**: groups by their totals in mark order, then leaves inside
  each, both squarified (Bruls et al.) without sorting; a row closes when
  the next item does not improve the worst aspect ratio, ties keeping it
  open. Gaps are surface strokes (§4.1.2): 1 px between leaves, a 3 px
  `path.hp-group` border around each group.
* **SVG**: one `g.hp-series.hp-sN` per mark (`data-hp-series` the group,
  or `Name` without groups), leaves `path#{id}-e-{rowKey}.hp-tile`
  (`M x y h w v h h −w Z`, a 30% wash in CSS and as `fill-opacity`)
  titled with the reading `"Cloud, Compute: Spend $450K; Share 36%; Of
  group 65%"`. A leaf under 16 px² or 4 px on a side has no path; its
  anchor is its computed centre. With several groups, each group's name
  is a `text.hp-group-label` at its top-left when it fits, so groups are
  not told apart by colour alone; a group too small for its header is
  named in its leaves' titles, the legend and the table. Leaf labels
  top-left inside a tile (below the header) when they fit
  (`internal/textwidth`), truncated with an ellipsis if at least 3
  characters fit, otherwise dropped.
* **Rows**: `t` `"Cloud, Compute"` (group, then leaf; just the leaf
  without groups); `k` the leaf, `ky` the group (absent without groups);
  one entry `[slot, Y.Label, …]` with parts (Of group only with groups).
* **Table**: Group | Item | Spend | Share | Of group, each body row headed
  by two `<th scope="row">` cells (group, leaf), whose texts joined by
  `", "` give `t`; without groups one row header. The total in `<tfoot>`.
  **Description**: "Treemap of Spend: 12 items in 3 groups: Cloud 55%,
  People 30%, Other 15%. Total $1.2M. 2 items are too small to draw; the
  table lists every item."
* **Live**: keeps `hp-anim`: tiles glide through `d` (and the tween in
  Safari); entering and leaving tiles appear and disappear. Select: `hp-x`
  the leaf, `hp-y` the group, `hp-series` the group. No brush.
* **Fixture `treemap-el`**: two groups, 5 leaves, a leaf "Other" in both
  groups (so `ky` separates them), one leaf too small to draw. Checks:
  `ky` on every row, uniqueness by (`k`, `ky`), one row without a target
  whose entry's slot names its group, ids, the two row headers, `tfoot`.
  Client: hit, select `y`, select on the target-less row names its
  group; `params.json` gains `hp-y` cases and `hx.Selection.Y`.
* **Python and Node**: squarify with the same tie-break, insets, group
  headers, label fit, `hp-y` in their select handlers. M each.
* **Effort**: Go M; `hx` S.

### 6.5 Icon / unit chart (W8)

Built; §20 lists what differs from this section.

```go
// Units draws each value as a row of icons, one per Per units, rounded to
// the nearest whole icon, in blocks of ten so counts read by tens. Several
// Units marks are series: each category row shows them one after another.
// When the values need more than 1,000 icons, or icons smaller than a
// 6 px pitch, the chart raises Per to the next 1-2-5 step that fits and
// says so in its legend and description. Use it for small counts across
// few categories.
type Units struct {
	Name string
	X    Categories // one row per category, each at most once
	Y    []float64  // counts; NaN, and values below 0, are missing
	Per  float64    // value per icon; 0 means 1
	Icon Icon
	Slot int
}

// Icon is the shape a Units mark repeats.
type Icon int

const (
	IconDot    Icon = iota // a filled circle
	IconSquare             // a rounded square
	IconPerson             // a head and shoulders
)
```

* **Validation**: lengths; a repeated category; `Per` not finite or below
  0; an unknown `Icon`; marks disagreeing on `Per` or `Icon`.
* **SVG**: row bands per category (§4.1.6) titled with the reading
  `"Engineering: Women 37, Men 52"`; per series `g.hp-series.hp-sN` with
  one `path.hp-units` per category holding all its icons as subpaths at
  absolute positions (no `use` or `symbol`, spec §3.3), titled `"Women ·
  Engineering: 37"`. Pitch `round(1.25f) + 3`, a line length that is a
  multiple of 10, half a pitch more after every tenth icon.
* **Rows**: `t` and `k` the category; every series; anchors past each
  row's last icon.
* **Table**: Category | one column per series. **Legend**: series keys
  in the icon's shape, plus "● = 10 people" when the effective `Per` ≠ 1.
  **Description**: "Unit chart with 2 series: Women, Men, over 3
  categories. Each icon is 10 people; counts are rounded to the nearest
  icon. Values 12 to 52." (plus "Per was raised from 1 to 20 to fit." when
  adapted).
* **Live**: keeps `hp-anim`; a count change changes the subpath count and
  snaps; a change of the effective `Per` redraws every row. One keyboard
  stop per category, never per icon.
* **Edge cases**: a value under `Per/2` draws no icons and keeps its
  value; NaN `"–"`; partial icons are later work.
* **Fixture `units-el`**: 3 categories, 2 series, `Per` 10, `IconPerson`,
  one value that rounds to 0. Checks: row bands, 2 entries per row, the
  subpath count per path (`M` count in `d`), titles equal to the readings.
* **Python and Node**: the three icon outlines as shared constants (fixed
  in the design text), the layout arithmetic, the Per step. S–M each.
* **Effort**: Go M.

### 6.6 Heatmap (W10, with `cols` and a ramp)

Built; §19 lists what differs from this section.

`Cells` ([ADR 0008](../adr/0008-binned-cells-in-mode-xy.md)) lands the
ramp, `hp-cell`, `hp-q1` … `hp-q7`, the step table and the threshold
rule first; this section's `Heatmap` reuses them unchanged and adds the
element mode, `cols`, `hp-nodata` and `hp-cell-label`. Where this
section and ADR 0008 disagree on shared work, the ADR takes precedence.

```go
// Heatmap draws a grid of cells, one column per distinct X and one row per
// distinct Rows value, coloured by Y in binned steps of a sequential ramp.
// A Heatmap is drawn alone. Chart.Y formats the values; Chart.X labels the
// columns.
type Heatmap struct {
	Name       string        // what the values measure, in tooltips and the description
	X          Values        // Categories, or Times with Bucket set
	Rows       Categories    // one per value
	Y          []float64     // NaN is missing
	Bucket     time.Duration // Times only: each cell spans [t, t+Bucket)
	Thresholds []float64     // optional ascending bin edges between steps (1 to 6); default 5 equal nice bins over the values or Chart.Y.Domain
	ShowValues bool          // print each value in its cell where it fits
}
```

* **Validation**: `…: Rows has 11 values but Y has 12`; X as `Floats`
  (`use Categories of bin labels`); Times without `Bucket > 0`; `…: cell
  ("Mon", 2 PM) appears more than once`; thresholds finite and ascending,
  at most 6; more than 2,000 cells. A time outside years 1 to 9999 is
  missing.
* **Bins**: v is in bin i when t(i−1) ≤ v < t(i), the top bin closed. The
  ramp step for bin i of n is fixed by a table and a test: 2→{2,6},
  3→{1,4,7}, 4→{1,3,5,7}, 5→{1,2,4,6,7}, 6→{1,2,3,5,6,7}, 7→{1…7}.
* **SVG**: `data-hp-x="band"` (also over Times in this plan); one
  `g.hp-series.hp-s1` holding row-major cells
  `path#{id}-e-{rowKey}.hp-cell.hp-qN`, `fill-opacity` from 0.15 to 1 by
  step as the monochrome fallback, titled with the reading `"Mon, 2 PM:
  Latency 45 ms"`. A missing cell is `path.hp-cell.hp-nodata` with
  `fill="none" pointer-events="all"`, its `d` the cell's outline plus a
  diagonal slash, titled `"Mon, 3 PM: Latency no data"`: a target whose
  interior is hit-testable, and a shape that never reads as the lowest
  step. Column labels in `g.hp-axis-x`, row labels in `g.hp-axis-y`;
  `text.hp-cell-label.hp-qN` in `g.hp-labels` when `ShowValues` and they
  fit. The legend: `Y.Label`, then one ramp key per bin with its range
  (`"0–25 ms"`), and a "No data" key in the slashed shape when needed.
* **Rows**: mode `el`, `cols` the column count; row-major, missing cells
  included, following the grid contract of §4.1.1; `t` `"Mon, 2 PM"`; `k`
  the column key (a category, or the bucket start's time value); `ky` the
  row; one entry `[0, Name, "45 ms"]` (slot 0: a slot-1 key would
  mislead).
* **Table**: the matrix: a corner cell (`<th scope="col">` with
  `X.Label`, or an empty `<td></td>` when there is none, so no table
  header is empty), a `<th scope="col">` per column, then one body row per
  grid row headed `<th scope="row">` with its label and holding `cols`
  cells; row ids `{id}-r-{kyKey}`.
* **Description**: "Heatmap of Latency: 7 rows (Mon to Sun) by 24 columns
  (12 AM to 11 PM). Values 3 ms to 120 ms in 5 bins of 25 ms. 4 cells
  have no data."
* **Live**: keeps `hp-anim`; a bin change swaps the class and the new
  stylesheet transitions `fill` (§4.11). Over Times the window moves but
  does not slide in this plan (`band`); a sliding time heatmap is later,
  additive work (`data-hp-x="time …"` plus a rule tying `k` to columns),
  §11.
* **Gestures**: select `hp-x` the column, `hp-y` the row, `hp-series` the
  name. No brush.
* **Fixture `heatmap-el`**: 3 rows × 4 categories, one missing cell,
  explicit thresholds, `showValues`. Checks: `cols` 4, 12 rows, `ky`, the
  grid contract, the matrix table, ramp classes (`should`),
  `fill-opacity`, the no-data cell's `pointer-events`. Client: ArrowDown
  moves by 4, Home and End stay in the grid row, Ctrl+End goes to the last
  cell, Left stops at the edge and re-announces, select `y`.
* **Python and Node**: bins and the step table, ramp classes, the matrix
  table. M each.
* **Effort**: Go L (tokens and `TestRampTokens`, stylesheet, Times
  buckets, matrix table); client S (grid keys).

## 7. Comparison charts and small multiples

Bullet, dumbbell and diverging bars ship vertical in mode `band` and
horizontal (their usual form) in mode `el` row bands with
`Chart.Horizontal`; nothing in them depends on the orientation beyond
§4.6.

### 7.1 Bullet (W7)

```go
// Bullet draws a bullet graph per category (Stephen Few's replacement for
// gauges): a thin bar for the measured value, a short perpendicular tick
// for its target, and up to five qualitative ranges behind them in shades
// of neutral ink, darkest first, with a tick at each range's end. All
// categories share one value axis and one set of ranges, so a chart holds
// one Bullet (annotations may join it). Measures with different units go
// in small multiples.
type Bullet struct {
	Name   string
	X      Categories
	Y      []float64 // missing draws no bar
	Target []float64 // optional, one per category; NaN is no target there
	Ranges []Range   // from the axis start outward, at most 5 (3 is usual)
	Slot   int
}

// Range is one qualitative range of a Bullet or a Gauge, such as "Poor" up
// to 150. Range i covers values above the previous To up to and including
// its own; the first extends down to the start of the axis.
type Range struct {
	To    float64 // finite, above the previous To
	Label string  // empty reads as the bounds ("150–225")
}
```

* **Validation**: `…: Target has 2 values but X has 3`; `…: 6 ranges; at
  most 5 can be told apart (3 is usual)`; `…: range 2 ends at 200, not
  above range 1's 225`; `…: range 1's To is not finite`; sharing per §3.5.
* **Domain**: 0, every Y, every Target and the last range's To; zero is
  forced (the bar is a length).
* **SVG**: `g.hp-ranges` (between `g.hp-grid` and `rect.hp-band-hl`,
  `aria-hidden`) with one `path.hp-range.hp-rangeN` per range level, a
  subpath per category, separated by 1 px surface gaps, `fill-opacity` by
  range count, darkest at range 1, and one `path.hp-range-edge` holding a
  1 px tick in `--hp-text-muted` at each range's end in every category, so
  the boundaries read where the shades are too close to tell apart (about
  1.05:1 between neighbours by the accessibility review's figures, which
  W7's test re-measures):

  | Ranges | Opacities |
  |---|---|
  | 1 | 0.10 |
  | 2 | 0.14, 0.07 |
  | 3 | 0.14, 0.09, 0.05 |
  | 4 | 0.14, 0.11, 0.08, 0.05 |
  | 5 | 0.14, 0.115, 0.09, 0.065, 0.04 |

  In the series group, `path#{id}-b-{sk}-{ck}.hp-bar.hp-bullet` (a third
  of the range width, at least 2 px, square ends) and
  `path#{id}-t-{sk}-{ck}.hp-target` (a 3 px tick, a path so `d`
  transitions). A target without a value carries the `<title>`.
* **Rows**: mode `band` (vertical) or `el` row bands (horizontal); value
  `"270 K; Target 250 K; Range Good"`, the range being the label of the
  range holding the value, its bounds when unlabelled, `"above Good"`
  past the last.
* **Table**: Category | Revenue | Target | Range (part columns).
  **Legend**: a Target key; range swatches only with at most 3 ranges
  (beyond that the swatches cannot be matched by eye, and the range is in
  every reading). **Description**: "Bullet chart of Revenue with targets
  and 3 ranges (Poor up to 150 K, Satisfactory up to 225 K, Good up to
  300 K). X axis 3 categories from North to West. Y axis 0 to 300 K."
* **Live**: bar and target transition `d`; ranges are position-matched
  paths and snap in Safari (outside `g.hp-series`, so the tween skips
  them). Select: `hp-series` from a bar or target, empty on a range.
* **Edge cases**: every value missing: ranges and targets still drawn, no
  "No data"; negative values grow down from 0; no ranges and no targets
  is a thin bar chart.
* **Fixtures**: `bullet-band` (3 categories, one NaN value, one NaN
  target, three labelled ranges, one value above the last; checks the
  part columns, `g.hp-ranges` count, `-t-` ids, the header, `"above Good"`
  (`should`), no transform); `bullet-el` (the same data horizontal; row
  bands).
* **Python and Node**: ranges group and edges, thin bars, targets, parts.
  M each.
* **Effort**: Go M; W7's contrast test covers bar against range and range
  against surface.

### 7.2 Dumbbell and slope (W11)

Built; [§21](#21-what-w11-changed) says what differs.

```go
// Dumbbell is one series of a dumbbell chart: a dot per category in the
// series' color. Two or more Dumbbell marks over the same categories make
// the chart, and each category's dots are joined by a line from the lowest
// to the highest. Values are positions, so the axis need not include zero.
// With exactly two marks the second's values carry the change from the
// first.
type Dumbbell struct {
	Name string
	X    Categories
	Y    []float64
	Slot int
}

// Line gains:
	// EndLabels writes the series' name and value beside its first and last
	// valid points, as in a slope chart (Lines over two or more categories
	// with Points). Labels that would collide are moved apart vertically,
	// never dropped.
	EndLabels bool
```

**Dumbbell.**

* **Validation**: `hyperplot: mark 0 (Dumbbell "2020"): a dumbbell chart
  needs 2 or more Dumbbell marks`; `hyperplot: mark 1 (Dumbbell "2025"):
  X differs from mark 0's; Dumbbell marks share their categories`; the
  usual lengths and repeats; at most 8 marks (the series cap).
* **SVG**: first in `g.hp-marks` an `aria-hidden` `g` of
  `path#{id}-l-{ck}.hp-link` (zero-length links omitted), then a series
  group per mark with `circle#{id}-d-{sk}-{ck}.hp-dot` at the band
  centre, titled `"2025 · Ohio: 58; Change +12"`.
* **Rows**: mode `band` (dots on band), every series; with two marks the
  second's value is `"58; Change +12"`, and `"58"` when either value is
  missing (the Change part is left out, §4.2; its table cell is missing).
* **Table**: Category | 2020 | 2025 | Change (the second series' part
  columns). **Description**: "Dumbbell chart comparing 2020 and 2025
  across 12 categories from Ohio to Utah: 2025 is higher in 8, lower in 3,
  equal in 1. Y axis 40 to 80."
* **Fixture `dumbbell-band`**: 2 marks, 4 categories (one missing, one
  tie, one fall). Checks: the part columns, `"+12"` (`should`), the
  missing Change cell, 2 links, dot ids, band highlight once before the
  marks.
* **Effort**: Go M; Python and Node M each (neither draws dots on band
  before W1).

**Slope.** A slope chart is `Line`s over two or more `Categories` with
`Points` and `EndLabels`: no new mark, sharing rule or mode.

* **SVG**: lines and points as today; end labels
  `text.hp-label.hp-end-label` (`"Ohio 46"` left, end-anchored at x − 8;
  `"58 Ohio"` right). Per side, labels sit at their points' y, sorted,
  then spread to `f + 2` spacing by one pass down and one pass up within
  the plot, with a 1 px `path.hp-leader` when a label moved more than 2
  px from its point; never dropped, so a series is never named by colour
  alone. The legend stays under `LegendAuto`.
* **Rows**: mode `x` over band centres (the existing line-on-band rule);
  rows are columns, every series. **Description**: "Slope chart of 5
  series from 2020 to 2025: 3 rose, 2 fell. Y axis 40 to 60." when every
  line has two columns and `EndLabels`.
* **Fixture `slope-band`**: 3 lines × 2 columns with `endLabels`, one
  label collision. Checks: mode `x`, the line-on-band rows (an existing
  rule that no fixture pins today), dot titles; label count and positions
  `should` (the label rule is not wire).
* **Effort**: Go S; Python and Node S each (lines on band and points on
  W1's pipeline, end labels with the text widths ported in W5; the first
  version's M assumed a new mark).

### 7.3 Diverging bars (W11)

Built; [§21](#21-what-w11-changed) says what differs, above all that the
neutral level keeps its slot in the entries.

**One signed series** needs nothing new: `Bar` already draws negative
values down from the baseline. W11 adds a gallery entry and a godoc
note; colouring by sign is not offered (one series has one slot, and the
tooltip key must match the bar), so position and an explicit sign carry
it.

**Diverging stacked bars (Likert):**

```go
// Diverging is one level of a diverging stacked bar chart, such as one
// answer of a Likert survey. Two to eight Diverging marks over the same
// categories, from the most negative level to the most positive, make the
// chart: the first half stacks below (left of) a centre line, the second
// half above (right of) it. Values are magnitudes; the value axis is
// labelled with magnitudes on both sides and is symmetric unless Y.Domain
// is set. With an odd count, the middle mark must set Neutral: it is
// centred on the line, in neutral ink.
type Diverging struct {
	Name    string
	X       Categories
	Y       []float64 // magnitudes; NaN, and values below 0, are missing
	Slot    int
	Neutral bool
}
```

* **Validation**: `hyperplot: mark 2 (Diverging "Neutral"): Neutral is set
  on a mark that is not the middle one`; `…: 3 Diverging marks without a
  Neutral middle; an odd count needs one`; `…: X differs from mark 0's`;
  fewer than 2 or more than 8 marks.
* **Slots**: unpinned levels take slots in level order, **skipping the
  neutral level, which takes the next slot after them**: SD, D, A, SA get
  1, 2, 3, 4 and Neutral 5; without a neutral, 1 to 4. Every visible
  adjacency in a stack is then a validated pair (`i`, `i+1`): SD|D, D|A
  (where the neutral bar is zero, or there is none), A|SA, and the neutral
  bar is grey. Pinned slots win; unpinned levels take the lowest free
  slots in that order. This departs from §3.3's SHOULD (series order)
  only for the neutral level, whose slot is never seen; W11's table test
  checks the assignment and, with W0's helper, every adjacency it can
  produce. Colouring levels from a diverging ramp instead is later work,
  with the diverging heatmap ramp.
* **Neutral**: `g.hp-series.hp-s5.hp-neutral` keeps its slot (§3.3 MUST)
  but is drawn in `--hp-text-muted`; its entries use slot 0 (no
  misleading key); one neutral bar per category spans [−n/2, +n/2].
* **Geometry**: negative levels stack outward from −n/2 (innermost the last
  negative level), positive from +n/2; stacked-bar gaps and rounding;
  domain symmetric `[−m, m]` niced; ticks labelled `|t|`;
  `data-hp-y="linear -60 60"` stays the signed domain drawn.
* **Rows**: mode `band` or `el` row bands; every level in level order.
* **Description**: "Diverging bar chart of 5 levels from Strongly disagree
  to Strongly agree, Neutral centred, for 4 categories from Q1 to Q4.
  Values up to 60% on either side of the centre line."
* **Live**: segments transition `d`; a segment that becomes outermost
  changes shape and snaps, as stacked bars do today. Select names the
  clicked level.
* **Fixture `diverging-band`**: 5 levels with Neutral, 2 categories, one
  zero, one missing. Checks: the slots `[1,2,0,3,4]` in the entries
  (`should`: slot order is a server's choice), the neutral group's
  classes, a symmetric `data-hp-y`, tick text without "-", a 5-column
  table.
* **Effort**: Go M; Python and Node M each (stacking arrives in W1).

### 7.4 Small multiples (W15)

N independent spec-1 charts with shared scales and aligned plots. It
cannot be one `svg`: the spec allows one `data-hp-plot`, one clip and one
metadata per chart, and nested `svg` is banned in the moving groups. Each
panel keeps its own name, description, metadata, status reading, table,
ids and gestures. **No client or spec change**, and no new output kind:
the library aligns the charts and the page lays them out.

```go
// Align returns copies of charts drawn to compare at a glance: the remedy
// ErrTooManySeries recommends. It fixes the shared scales (the union of
// every chart's automatic extent, after stacking and zero forcing, niced
// once), pins each series name to one slot in every chart, gives band
// charts one category list, and sets MinMargins so every plot has the same
// size and position. It does not modify its input.
func Align(charts []Chart, share Share) ([]Chart, error)

// Share selects the scales Align shares.
type Share int

const (
	ShareXY   Share = iota // both axes (the default)
	ShareX                 // x only; each chart fits its own y
	ShareY                 // y only
	ShareNone              // none; plots are still aligned
)

// Axis gains:
	// Categories fixes a band axis's categories and their order; values in
	// the marks that are not listed are not drawn.
	Categories Categories

// Chart gains:
	// MinMargins sets the smallest margins around the plot, in px; the
	// layout uses larger ones where labels need them.
	MinMargins Margins
```

* **Validation**: 1 to 64 charts; mixed x kinds when x is shared;
  conflicting pins `hyperplot: chart 2: mark 0 (Line "p95"): slot 3, but
  chart 0 pins "p95" to slot 1`; more than 8 distinct series names across
  the charts wraps `ErrTooManySeries`; each chart's own errors wrapped as
  `hyperplot: chart 2: …`.
* **Inside**: each chart planned once for its extents and margins, then
  the copies get the shared domains, the pinned slots, `Axis.Categories`
  and the maximum margins as `MinMargins`.
* **The figure**: a new small-multiples recipe in `examples/recipes/` writes a
  `<figure>` with a caption, one shared legend (the charts' own legends
  hidden through `Legend`), and the panels' `svg`s, with its own
  stylesheet (no `style=""`). Each panel's `Title` and `Description` are
  the author's; the recipe shows "Spend, EU" and "Panel 2 of 3; the same
  Y axis in all 3 panels."
* **Live**: poll the whole figure with `hx-ptag` (deterministic bytes), or
  send per-panel partials and the whole figure when a shared domain moves.
  Select sends `hp-chart` = the panel's id. A brush on a shared x
  re-renders every panel with the x domain fixed, so they zoom together.
  Tab moves between panels; Shift+Arrow between panels is later client
  work.
* **Element panels**: pies and gauges per panel use ShareNone.
* **Fixture `multiples`**: `input.json` holds `panels` (three charts, like
  `slide`'s `frames`) and `share`; the server aligns them and writes each
  panel's `chart.svg`. Checks: a new `same` assertion on `data-hp-plot`,
  `data-hp-x` and `data-hp-y` across the panels, the same `hp-sN` for a
  name in every panel (`should` for the slot number), one table per panel.
* **Python and Node**: an `align()` beside each renderer (union domains,
  pinned slots, fixed categories and margins). S each.
* **Effort**: Go M (`Align`, `Axis.Categories`, `MinMargins` through
  layout); the recipe S.

## 8. Proposed spec.md text, by section

Each block is text to add or replace in [spec.md](../../spec/spec.md),
tagged with the wave that lands it. A wave lands only its own blocks, with
the fixtures that pin them; the version stays **1** throughout (ADR 0007,
"Spec version").

### §1 Conventions (W2, W5)

Replace the **Data mark** definition (W2):

> - **Data mark**: a mark that draws data and has hover rows: a line,
>   area, bar or dot series, and the marks §3.5's mode rule names.
>   Reference lines and shaded ranges (annotations) are not data marks.

Add (W5):

> - **Series**: one named, coloured set of values. A data mark is one
>   series, except a mark that draws several parts of one whole, each in
>   its own colour (a pie's slices), which draws one series per part.

### §1.1 Value forms (W5)

Replace the **key** row's first cell and text:

> | **key** (of an x value, or of a row in mode `el`) | the time value, linear value or category of that x, by axis kind; in mode `el`, the row's category, or a column's time value (§3.5.1) | the same; clients treat keys as opaque strings |

### §2.1 Server levels (W2)

In the Level 1 row, "native `<title>` tooltips on bars and dots" becomes
"native `<title>` tooltips on the elements §3.7 names".

### §2.2 Client (W5, W12)

Append:

> A client MUST also ignore a hover-metadata `mode` it does not know: it
> offers no hover, keyboard reading or select for that chart, whose native
> titles (§3.7) and table remain (W5). A client that uses `data-hp-y`
> MUST treat a y kind it does not know as no y geometry (W12). Both clarify
> what "ignore" already meant for version 1; the reference client 0.2.0
> behaves this way.

### §2.3 Versions (W5)

Append:

> A new hover mode is an addition a version-1 client can ignore only
> because §2.2 makes it ignore the metadata; slides, snaps and the brush
> still follow `data-hp-x` (§4.2, §6.6, §6.8). A new mode therefore keeps
> version 1 only when its charts carry no `data-hp-x` that would invite a
> slide or brush that misplaces their marks.

### §3.2 The root element (W5, W12)

Replace two rows:

> | `data-hp-x` | the x scale (§4.2) | MUST at Level 2 when the chart has x values in modes `x`, `band` and `xy`; in mode `el` absent or `band`, never `time`, `linear` or `log` |
> | `data-hp-y` | the y scale (§4.2) | MUST at Level 2 in modes `x`, `band` and `xy`; absent in mode `el` |

### §3.3 Required and conventional descendants

Replace the `g.hp-series` row (W5):

> | `g.hp-series` | one per series (§1), at most 8 per chart, inside `g.hp-marks`, with class `hp-s{N}` and `data-hp-series` holding the series' full display name |

In the order listing (W7, W13):

```xml
  <g class="hp-grid" aria-hidden="true">…</g>
  <g class="hp-annot" clip-path="url(#{id}-clip)" aria-hidden="true">…</g>  annotations
  <g class="hp-ranges" aria-hidden="true">…</g>                             bullet ranges
  <rect class="hp-band-hl" visibility="hidden" …/>                         mode band
```

In the **Positions are in root viewBox units** paragraph (W13), the list
of groups that, with everything inside them, MUST NOT carry `transform`
or contain `svg`, `symbol` or `use` gains `g.hp-annot`, and a sentence:

> An element of class `hp-xa` MUST NOT have an ancestor that carries
> `transform`: the client moves it by its own position, which must be in
> root units.

Add to "What the client relies on" (W5):

> | `[data-hp-i]` | in mode `el`: at most one element per metadata row inside `g.hp-marks`, none containing another (§3.5.1) |

Add after the slot paragraph (W5):

> In mode `el`, `g.hp-labels` SHOULD carry `pointer-events="none"`, so
> that a label over a target does not hide the target's native title.

Replace the paragraph on client-owned elements (W5):

> The client adds elements of its own to `g.hp-hover`: `circle.hp-focus`
> (the active scatter point), `path.hp-focus` and `path.hp-halo` (the
> outline of the active target in mode `el`, or a ring at the anchor of a
> row without a target) and `rect.hp-brush` (§6.6). A server MUST NOT emit
> them; a morph removes them and the client re-creates them.

Add to "what the stylesheet relies on" (each wave): the new classes of
Appendix C for the marks it draws.

### §3.5 Hover metadata

Add to the shape list (W5, W9, W10):

```json
{"mode":"el",  "pts":[[160,69.6],[104,138]],                          "rows":[ROW, …]}
{"mode":"el",  "cols":24, "pts":[…],                                  "rows":[ROW, …]}
ROW = {"t":"Mon, 2 PM", "k":"14:00", "ky":"Mon", "v":[[0,"Latency","45 ms"]]}
```

Replace the mode rule (each wave adds its marks; the final text):

> The mode follows from the chart's data marks: **`el`** if the chart is
> horizontal (its categories run down the vertical axis) or its marks are
> not drawn on an x and a y axis (slices, a gauge, tiles, spokes, grid
> cells, icon rows); otherwise **`band`** if it has any mark drawn per
> category band (bars, boxes, waterfall steps, bullets, dumbbells,
> diverging bars, candles over categories); otherwise **`x`** if it has
> any line, area, bin or candle over a time or linear axis, any line over
> a band axis, or no data marks at all; otherwise (only dots) **`xy`**.

Field table, new and changed rows:

> | `mode` | all | `"x"`, `"band"`, `"xy"`, `"el"` | …; `el`: the element under the pointer (§3.5.1) (W5) |
> | `pts` | xy, el | array of `[x, y]` | …; in mode `el`, each row's **anchor**: where the keyboard and touch tooltips point and a near-miss pointer lands, inside `data-hp-plot` and the plot's clip, SHOULD be the target's visual centre, and for a row without a target SHOULD lie off every target (W5) |
> | `cols` | el, optional | integer ≥ 1 | the rows form a grid of `cols` columns in row-major order (W10) |
> | `ky` | ROW, el, optional | a **key**, not empty | the row's second key: the grid row of a cell, the group of a treemap leaf (W9) |
> | `v` | ROW | as now | …; in mode `el` the name is what the value measures, and MAY be empty when `t` names the reading (W5) |

Rules, add (W2):

> - **Values with parts.** A value that holds several numbers (a box's
>   quartiles, a candle's prices, a total beside a change) writes them as
>   **parts**: `{label} {value}`, or `{value}` alone for an unlabelled main
>   value, which comes first, joined by `"; "` in a fixed order per mark.
>   A part with no value is left out, never written as `"–"`; a value
>   whose parts are all missing is `"–"`. The value stays one preformatted
>   string: clients show and speak it unchanged and MUST NOT parse it.
>   Labels are the server's words, like every formatted value.

Rules, add (W5):

> - In mode `el`, `pts` and `rows` have one entry per row, in reading
>   order, which is also keyboard and table order. A row whose target lies
>   inside a series group lists exactly one entry, with that group's slot
>   or 0; a row without a target lists exactly one entry, whose slot is
>   that of the series group it belongs to, or 0 when it belongs to none;
>   a row whose target lies outside every series group lists every series,
>   in series order, like a row in mode `band`. `xs`, `bw`, `top` and
>   `bottom` are absent.
> - A client MUST ignore a payload whose `mode` it does not know (§2.2).

Rules, add (W9):

> - When any row has `ky`, every row has it. `ky` is never empty.

Rules, add (W10):

> - With `cols`, the row count is a multiple of `cols`, and every row has
>   `ky`. Rows `r·cols` to `r·cols + cols − 1` share one `ky`, distinct
>   between grid rows (grid row `r`); the rows at one column position
>   share one `k` in every grid row; each row lists exactly one entry.

### §3.5.1 Targets (mode `el`), new (W5; row bands W6)

> In mode `el` the elements a reader can point at are **targets**:
>
> - A target carries `data-hp-i`, the index of its row in `rows`, written
>   as a decimal integer without sign or leading zeros. Each index appears
>   on at most one element inside `g.hp-marks`, and a target MUST NOT
>   contain another. A row MAY have no target (an item too small to
>   draw); its anchor reaches it by pointer where the anchor lies off
>   every target, and the keyboard and the table always reach it.
> - A target MUST be hit-testable over its whole area: a target with
>   `fill="none"`, or one a stylesheet may draw unfilled, MUST carry
>   `pointer-events="all"`. A target that is not visibly drawn (a row
>   band, a wedge) SHOULD come before the visible marks, so they keep
>   their native titles.
> - Neighbouring targets SHOULD be separated by a stroke in the surface
>   colour on the targets, not by gaps, so the pointer never falls between
>   them.
> - A **row band** is a target covering one category's band across the
>   whole plot, outside the series groups, in a horizontal chart; the
>   marks over it are not targets.
> - The key `k` of a target's row is its category (a slice, a spoke, a
>   row band's category, a treemap leaf) or its column's key (a heatmap
>   column, a category or a time value); `ky`, when present, is its second
>   category. Rows MUST be unique by (`k`, `ky`).
> - A target's `d` SHOULD keep its command sequence from frame to frame.
>   A server SHOULD NOT put `hp-anim` on a chart whose targets' or marks'
>   `d` holds arc commands (`A`, `a`) that change between frames (§6.8.4).

### §3.7 Native fallback (W2, W5)

Replace:

> Each data element that reads one x (a bar, bin, box, candle, funnel
> stage, waterfall step, bullet bar, dot, bubble or outlier) SHOULD have a
> `<title>` child, `"{series} · {x label}: {value}"`, with the value's
> parts. In mode `el` every target MUST have a `<title>` first child whose
> text is its row's **reading**: the row's `t`; then, when any entry has
> text, `": "` and the entries joined by `", "`, each entry being
> `{name} {value}`, or the value alone when the name is empty, with a
> value of `"–"` written as `no data` (W5). For a client that does not
> know the mode it is the only reading by pointer. A browser may show a
> title's own tooltip beside the client's; that is expected. Lines and
> areas have no native tooltip, so for a line chart without the client the
> table (§3.8) is the only way to read values.

### §3.8 The table equivalent

Amend the first bullet (W2): the `<thead>` holds a row of
`th scope="col"`, or, when a value has parts (below), two rows, the first
holding `th scope="colgroup"` cells and the cells that span both rows.

Add bullets:

> - MAY give each part of a value its own column (W2). A part column is
>   headed `<th scope="col" data-hp-part="{label}">` (an empty label for
>   the unlabelled part), and each of its cells holds that part's value or
>   the missing form. When more than one series has parts, the header is
>   two rows: the row heading and the series without parts span both
>   (`rowspan="2"`), each series with parts heads its part columns with
>   `<th scope="colgroup" colspan="n">`. Joining a series' part cells by
>   the rule of §3.5 (missing parts left out, all missing giving `"–"`)
>   MUST give its value;
> - in mode `el` without `cols`, MUST have one row per metadata row, in
>   the same order, headed by `<th scope="row">` with the row's `t` (W5),
>   or, for a row with `ky`, by two `<th scope="row">` cells whose texts
>   joined by `", "` give `t` (W9);
> - in mode `el` with `cols`, MUST be a matrix (W10): a head row of a
>   corner cell (`th scope="col"`, or an empty `td`) and one
>   `<th scope="col">` per column, then one body row per grid row
>   (`rows.length / cols`), headed by `<th scope="row">` with the grid
>   row's label and holding the values of its `cols` rows in column order;
> - MAY put totals in a `<tfoot>`; they are not body rows (W5).

### §4.1 Identity

Replace "MUST give every bar an id" (W14 for the key text; each wave adds
its elements):

> - MUST give every bar, bin, box, candle, funnel stage, waterfall step,
>   bullet bar and diverging segment an id, `{id}-b-{seriesKey}-{xKey}`;

Add, each with its wave:

> - MUST give every target in mode `el` that is not itself a series group
>   an id, `{id}-e-{rowKey}` (W5);
> - MUST give every connector (a waterfall's step links, a dumbbell's
>   links) an id, `{id}-l-{xKey}` (W2, W11);
> - MUST give every box median an id, `{id}-m-{seriesKey}-{xKey}` (W3);
> - MUST give every bullet target tick an id, `{id}-t-{seriesKey}-{xKey}` (W7);
> - MUST give every dumbbell dot an id, `{id}-d-{seriesKey}-{xKey}` (W11);
> - MUST give every vertical rule and shaded range an id,
>   `{id}-a-{annKey}`, and its label `{id}-a-{annKey}-l` (W13).

Replace the series row of the key-set table (W5):

> | series `{key}` | the chart's series, in mark order and, within a mark that draws several (§1), in that mark's order | the series name; for an unnamed series `#` followed by its index among the chart's series, from 0 |

(Every existing data mark is one series, so the index among series equals
today's index among data marks, and no existing id changes.)

Add to the key-set table (each wave):

> | bar `{xKey}` on a time or linear axis | the bars' row keys, in order of first appearance across series in mark order | the bar's row key, a bin's centre (W14) |
> | median `{id}-m-`, target `{id}-t-`, dot `{id}-d-` + `{seriesKey}-{xKey}` | as bars | as bars (W3, W7, W11) |
> | connector `{id}-l-{xKey}` | as bars | the category of the connector's left end, or its category (W2, W11) |
> | annotation `{id}-a-{annKey}` | the vertical rules and shaded ranges, in mark order | `"{type}:{from}[/{to}]:{label}"`, `type` one of `rulex`, `spanx`, `spany`; `from` and `to` the x's key, or for `spany` numbers in the **number** form (W13) |
> | target and table row `{rowKey}`, mode `el` | the rows, in row order | `k`, or `k`, U+001F, `ky` when the row has `ky` (W5, W9) |
> | table row `{rowKey}`, mode `el` with `cols` | the grid rows, in order | the grid row's `ky` (W10) |

### §4.2 Geometry attributes

Grammar (W12):

```
data-hp-x    = "time" SP d0 SP d1 / "linear" SP d0 SP d1 / "log" SP d0 SP d1 / "band"
data-hp-y    = "linear" SP y0 SP y1 / "log" SP y0 SP y1
```

> On a `log` scale `d0 > 0` (and `y0 > 0`) and values map linearly in
> their base-10 logarithm. A client treats `log` x like `band` (no slide,
> no brush).

Replace the last paragraph's two sentences on bars (W14):

> Bars on a time or linear axis (a histogram, time-bucketed counts) use
> mode `x` and span evenly spaced intervals: `xs` are the bars' centres,
> and a bar's row key is its centre's key, so that it maps to where its
> row is drawn.

Add (W5):

> A chart in mode `el` has no numeric scales; `data-hp-plot` is a box
> that contains every target and every anchor, edges included.

### §4.3 Row keys (W5, W9)

> Keys MUST be unique among the rows of a chart in modes `x` and `band`,
> and the pairs (`k`, `ky`) among the rows in mode `el`.

### §5.1 Parameters (W9)

> | `hp-y` | select | the `ky` of the selected row (omitted when it has none) |

### §5.2 Select (W9, W14)

> - MUST parse `hp-x` by the chart's x kind (a time value, a linear value
>   or a category; a category or a column's time value in mode `el`) and
>   `hp-y` as a category …
> - on a bin chart, `hp-x` is an interval's centre; a server matches the
>   interval that contains it.

### §5.3 Brush (W14)

> - on a bin chart, a server SHOULD widen the range to the edges of the
>   intervals that contain `hp-x0` and `hp-x1`.

### §6.5 Pointer and keyboard

Add to **Hover** (W5):

> In mode `el` the pointer activates the row of the topmost element at
> its position that is a target or lies inside one, looking past elements
> that are neither (`document.elementsFromPoint`), and otherwise the row
> whose anchor is nearest within 12 CSS px (24 for touch), converted to
> viewBox units. The client outlines the active target with
> `path.hp-focus` over `path.hp-halo`, copying the target's `d`, or its
> bounding box for an element without `d`; a row without a target gets a
> ring at its anchor. During a CSS transition the outline shows the
> target's final shape. After a swap the client hits again at the stored
> pointer position, and after a swap of an `hp-anim` chart once more when
> `duration` and one frame have passed.

Add to **Tooltip** (W5):

> In mode `el` a mouse or pen tooltip sits by the pointer; a touch or
> keyboard one, and any under reduced motion, by the anchor. A pointer
> that lands on the tooltip keeps its row only after it has rested on
> that row for 400 ms, so a fast move across the tooltip does not hold a
> row the pointer has left.

Add to **Keyboard** (W5, W10):

> Mode `el` steps in index order, and without `cols` ArrowDown and ArrowUp
> step like ArrowRight and ArrowLeft; a key that would step past the first
> or last row is not consumed. With `cols`, ArrowLeft and ArrowRight stop
> at the grid row's edges, Home and End go to its ends, ArrowUp and
> ArrowDown move by `cols` and stop at the top and bottom, and Ctrl+Home
> and Ctrl+End go to the first and last cell; a key stopped at an edge
> announces the cell again.

### §6.6 Select and brush (W5, W9)

Replace the end of the detail sentence:

> … and in mode `el` the `data-hp-series` of the series group holding the
> click target, else (and for Enter and `detail` 0 clicks) of the one
> holding the row's target; for a row without a target, that of the series
> group whose class is `hp-s{slot}` of the row's entry, as in mode `xy`;
> empty when none applies. The detail also carries `y`, the row's `ky`,
> when the row has one. A chart in mode `el` is never brushed.

### §6.7 Request parameters (W9)

"its detail becomes `hp-chart`, `hp-x`, `hp-series`" becomes "`hp-chart`,
`hp-x`, `hp-y`, `hp-series`".

### §6.8.2 Outcomes (W10)

The **none** outcome's transition list adds "and, on the classes of
Appendix C that use it, `fill`".

### §6.8.4 Path tweening where CSS cannot (W5)

Append:

> **Arcs.** Neither the stylesheet's `d` transition nor this companion
> can interpolate an arc correctly: they move its ends along chords, off
> its circle, and engines disagree on interpolating its flags. A server
> SHOULD NOT put `hp-anim` on a chart whose arcs change between frames
> (§3.5.1); such charts snap.

### §6.8.6 Hover and keyboard carry-over (W9)

"A keyboard point stays on the row with the same key `k`" becomes "…the
same key `k` (and the same `ky`, when rows have one)".

### §6.8.8 Elements the client owns (W5)

"`circle.hp-focus`, `rect.hp-brush`" becomes "`circle.hp-focus`,
`path.hp-focus`, `path.hp-halo`, `rect.hp-brush`", in both paragraphs.

### §6.9 Events (W9)

The select detail becomes `{chart, x, y, series, index}` (`y` only when the
row has `ky`).

### §8 Accessibility considerations (W5)

Add rows for mode `el` to the input table:

> | keyboard, mode `el` | the four arrows, Home, End; with a grid also Ctrl+Home, Ctrl+End | Enter | no |
> | touch, mode `el` | tap; sideways scrub (row-band charts: tap each row) | second tap | no |
> | screen reader in browse mode, mode `el` | the table (a grid's matrix table gives two-dimensional table navigation); the chart's keys in focus mode | `detail` 0 click | no |

Add bullets:

> - In mode `el` the outline is the focus state: a 2 px ink line over a
>   4 px surface halo, which keeps 3:1 against the surface and against the
>   fill of the target it outlines.
> - Small targets (a thin slice, a small cell) meet WCAG 2.5.8 through the
>   page's plain-HTML equivalents of §5.5, which pages SHOULD offer; tiled
>   targets touch, so the nearest-anchor fallback does not enlarge them.

### §9.1 Names (W9)

The request parameters row gains `hp-y`.

### Appendix B (W2, W5, W9)

Helpers, each run by `docs/wire_test.go`: joining part cells into a value
(W2), the `el` row key with `k` + U+001F + `ky` (W5, W9), parsing `hp-y`
(W9).

### Appendix C (each wave)

The rows of §3.3 of this plan, each landing with the wave that first draws
the class.

## 9. DESIGN.md changes owed

Each wave amends [DESIGN.md](../DESIGN.md) with its code, as CLAUDE.md
requires. Known places:

| Section | Change | Wave |
|---|---|---|
| Goals, "Non-goals for v0" | drop "pie charts", citing ADR 0007 and the maintainer's confirmation (§11); dual y-axes stay a non-goal (radar per-spoke scales are rejected for that reason) | W5 |
| Public API | every new type, field and helper; the `Render` godoc's rule that data values never cause an error (§4.13) | each |
| Output structure (the DOM contract) | targets and row bands, the element pipeline's order, new ids, `g.hp-ranges`, `g.hp-annot` | W5, W6, W7, W13 |
| Layout | element layouts (radial box, pie label columns, squarify and group headers, grid, icon pitch), horizontal margins, bubble padding, log ticks | W4–W10, W12 |
| Visual spec | hollow up, filled down, OHLC below 5 px; target separators as strokes; ranges with boundary ticks; the diverging slot rule; the ramp; neutral annotations; the bins exception to the 24 px bar cap ("bars are at most `BarWidth` … never filling the band") | W2, W3, W5, W7, W10, W11, W13, W14 |
| Palette | the colour-vision helper and its measured floor; the pie slice cap it sets | W0, W5 |
| Default theme tokens, Trace theme | ramp tokens and `TestRampTokens` | W10 |
| CSS (Theme.CSS) | the rules of §4.11, including forced colours and transitions inside the reduced-motion block | each |
| Accessibility | parts, mode `el` keys and outline, touch scrubbing, native titles beside the client tooltip (accepted), matrix tables | W2, W5, W10 |
| Client extension, Size budget | each measured core size; the gate's outcome | W5, W9, W10 |
| Testing standards | new fixtures, `fakedom` hooks, browser tests, the benchmarks of §4.13 | each |
| Roadmap, "Charts" | close each item as it lands ("Horizontal bars", "Bars on a time or numeric x axis", "A log scale", "Small multiples", the vertical-rule and shaded-range half of "Annotations"); add the later items of §10 | each |
| Roadmap, "Rev 2: open", item 2 | `scatter-xy` required of Python and Node | W1 |

## 10. Wave plan

Infrastructure lands with the smallest chart that uses it, so every spec
sentence is pinned by a fixture in the same PR; a spec change without one
would be unpinned. **Each wave is two PRs**, the second straight after the
first:

* **PR A**: the spec.md, DESIGN.md and Appendix C text, the fixture
  (input, checks, the Go reference output), both validators, the client
  change if any, and Go. Go's byte-for-byte reference is what pins a spec
  sentence.
* **PR B**: Python and Node, and the `HPREQUIRE`, `fixtureRequire` and
  `SUPPORTED` additions (§4.9 item 6). No release is tagged while a PR B
  is outstanding, so every released fixture is required of all three
  servers.

W5 has three PRs: W5a (spec text, `pie-el`, both validators, the Go
element pipeline and `Pie`), W5b (client mode `el`, the `fakedom` hooks,
the client expectations, the browser hit tests and the size gate), W5c
(PR B: the Python and Node `el` modules and the text-width ports).

`Cells` ([ADR 0008](../adr/0008-binned-cells-in-mode-xy.md), the shot
map's Phase 2) follows the same pattern ahead of W10: its PR A holds
the spec text, the `cells-xy` fixture, both validators' `g.hp-overlay`
checks and Go; its PR B the Python and Node ports and the `HPREQUIRE`
and `fixtureRequire` additions.

The order builds the requested charts first (§1): W2 to W11. The widened
items nothing requested depends on, W12 to W15, come after, unless the
maintainer sets another priority (§11).

**Effort** in engineer-weeks: S ≈ 0.4 (two days), S–M ≈ 0.7, M ≈ 1 (a
week), L ≈ 2, summed from the per-chart lines of §5 to §7. "Val+docs" is
both validators, the conformance README and the documents of §4.9 item 8.

| Wave | Contents | Spec | Fixtures | Go | Client | Val+docs | Python | Node | Total |
|---|---|---|---|---|---|---|---|---|---|
| **W0** Go internals | **done** (PR #13): kinds bitset, `markInfo`, `axisScale`, legend items, band highlight by mode, both checked casts, the colour-vision test helper (§4.7) | none | none; every golden, conformance reference and fuzz corpus byte-identical | 1.4 | | | | | 1.4 |
| **W1** Python and Node pipelines | **done** (PR #14, §4.10): both renderers restructured; dots on linear x, areas, rules, stacking | none | `scatter-xy` joins `HPREQUIRE` | | | | 2 | 2 | 4 |
| **G1** element hit spike | **done** (PR #15, closed unmerged; [g1-findings.md](g1-findings.md)): minimal's prototype rebuilt on a spike branch and committed with its `npm run size` output; `client/browser/` tests of real `elementsFromPoint`: labels over targets, `fill="none" pointer-events="all"`, the clip, a sideways scrub under implicit touch capture and a vertical one that pans, a swap under a resting pointer, a view-transition swap, frame time at the heatmap cap, the cost of moving a title aside; all pass in Chrome, W5 measures 8,260 gz under the 8,429 gate | none (not merged as spec) | none | | 1 | | | | 1 |
| **W2** parts + waterfall | §4.2 parts; part columns; `hp-up`/`hp-down`/`hp-total`; `-l-` ids | §1, §2.1, §3.5 parts, §3.7, §3.8 parts, §4.1 links, Appendix B join | `waterfall-band` | 1 | | 1 | 0.4 | 0.4 | 2.8 |
| **W3** box + candle | `Box`, `BoxStats`, `Candle` (with OHLC below 5 px); the bar rounding skips non-Categories x without an error (`TestBarOnNonCategoryX`), so this wave gives the candle its own rounding and writer, or a validation error | §3.5 mode rule (boxes, candles), §4.1 `-m-` | `box-band`, `candle-time` | 2 | | 0.4 | 2 | 2 | 6.4 |
| **W4** bubble | **done** (2026-12-07, with the ports; §5.4, §11 item 18): `Dot.Size`, `BubbleScale`, `Chart.Bubble`, `circle.hp-bubble`, the point table's part columns; no client change | §3.7 bubbles | `bubble-xy` | 1 | | 0.4 | 1 | 1 | 3.4 |
| **W5** mode `el` + pie and donut | **done** (2026-12-23, with the ports, W5c, 2026-12-24; §15): the element pipeline, `Pie`, `Fold`; mode `el` in the core (without `cols` and `ky`); text-width ports; the slice-ring colour check | §1, §1.1, §2.2 mode, §2.3, §3.2, §3.3, §3.5 `el`, §3.5.1, §3.7, §3.8 flat and `tfoot`, §4.1 `-e-` and series, §4.2, §4.3, §6.5, §6.6, §6.8.4, §6.8.8, §8, Appendix B row keys | `pie-el` | 2 | 1.4 | 1.4 | 1.4 | 1.4 | 7.6 |
| **W6** horizontal + funnel | **done** (2026-12-24, with the ports; §16): `Chart.Horizontal` (Bar, Box, Dot), row bands, `Funnel` | §3.5.1 row bands | `hbar-el`, `funnel-el` | 2.7 | | 0.4 | 1.4 | 1.4 | 5.9 |
| **W7** bullet + gauge | **done** (2026-12-24, with the ports; §18): `Bullet`, `Range`, `Gauge`; `g.hp-ranges` | §3.3 order, §4.1 `-t-` | `bullet-band`, `bullet-el`, `gauge-el` | 1.4 | | 0.4 | 1.4 | 1.4 | 4.6 |
| **W8** radar + units | **done** (2026-12-24, with the ports; §20): `Radar`, `Units`, `Icon` | none beyond W5 and W6 | `radar-el`, `units-el` | 2 | | 0.4 | 1.7 | 1.7 | 5.8 |
| **W9** treemap + `ky` | **done** (2026-12-24, with the ports; §17): `Treemap`; `ky`, `hp-y`, `y`; `hx.Selection.Y`, `hx.ParamY` | §3.5 `ky`, §3.8 two row headers, §4.3, §5.1, §5.2, §6.6, §6.7, §6.8.6, §6.9, §9.1, Appendix B `hp-y` | `treemap-el`, `params.json` `hp-y` cases | 1.4 | 0.4 | 0.8 | 1 | 1 | 4.6 |
| **W10** heatmap + `cols` | **done** (2026-12-24, with the ports; §19): `Heatmap` over categories, the ink tokens (the ramp and `TestRampTokens` came with `Cells`), matrix table, grid keys | §3.5 `cols`, §3.8 matrix, §4.1 matrix rows, §6.5 grid keys, §6.8.2 `fill` | `heatmap-el` | 2 | 0.4 | 0.8 | 1 | 1 | 5.2 |
| **W11** dumbbell, slope, diverging | **done** (2026-12-24, with the ports; §21): `Dumbbell`, `Line.EndLabels`, `Diverging` | §3.5 mode rule (dumbbells, diverging, lines on band), §4.1 `-d-` | `dumbbell-band`, `slope-band`, `diverging-band` | 2.4 | | 0.4 | 2.4 | 2.4 | 7.6 |
| **W12** log scale | **done** (2026-12-23, with the ports 2026-12-24; §5.7): `scale.Log`, `Axis.Log`, `log` kinds | §2.2 y kinds, §3.2, §4.2 grammar | `log-y`, `log-x` | 1.5 | | 0.4 | 1 | 1 | 3.9 |
| **W13** annotations | **done** (2026-12-04, ahead of order, with `Class`; §5.8): `RuleX`, `SpanX`, `SpanY`, `g.hp-annot` | §3.3 order, transforms and author classes, §4.1 `-a-`, Appendix C | `annotations-time`, `annotations-linear` | 0.7 | | 0.8 | 0.4 | 0.4 | 2.3 |
| **W14** bins | **done** (2026-12-23, with the ports 2026-12-24; §5.9): `Bins`, `BinEdges`, `BinCounts`; bar ids by row key; bins have their own geometry and writer, since the bar rounding skips non-Categories x without an error (`TestBarOnNonCategoryX`) | §4.1 bars, §4.2 bars on time and linear, §5.2, §5.3 | `bins-linear`, `bins-time` | 1 | | 0.4 | 0.7 | 0.7 | 2.8 |
| **W15** small multiples | **done** (2026-12-24, with the ports; §22): `Align`, `Share`, `Axis.Categories`, `Chart.MinMargins`; the recipe | none | `multiples` (`panels` input, `same` assertion) | 1 | | 0.4 | 0.4 | 0.4 | 2.2 |
| **total** | | | | **23.5** | **3.2** | **8.4** | **18.2** | **18.2** | **71.5** |

About 72 engineer-weeks in all: 35 on the PR A side (Go, client,
validators and documents) and 36 for the ports, which run in parallel
once W1 lands. The requested charts (W0 to W11 and G1) are about 60 of
them. Tests beyond the checklist: W2 cross-checks both table checkers on
one corpus; W3 R-7 and Tukey table tests in all three languages and the
box benchmark; W5 the `fakedom` hooks, the browser hit tests from G1, the
outline contrast test against all 8 slots in both palettes, a v1 test
against the 0.2.0 core (rebuilt, since the draft's is not in the
repository) and the size gate; W6 both orientations through goldens and
the fuzzer; W7 the range contrast test; W8 wedge hits in the browser; W9
squarify tie-break tests in all three languages and the `docs/htmx.md`
sample; W10 ramp CVD and contrast tests and `npm run size`; W11 the
diverging slot table test; W12 `scale` table tests and fuzzing of `Nice`
and `Ticks`; W13 slide anchoring in `client/browser/slide.browser.mjs`;
W14 `keyX` on centres and slide frames; W15 alignment across `Share`
modes.

Why this order:

* W0 first: every Go wave builds on it, it changes no output, and its
  colour-vision helper is what W5, W10 and W11 measure with. W1 runs in
  parallel and must land before the first PR B.
* Cartesian marks next (W2 to W4): they use existing modes, need no
  client change, and prove the parts convention and the validators'
  column mapping on the simplest charts.
* Mode `el` (W5) waited for gate G1, which passed; it carries the largest client and
  spec change, so it lands with one chart only. Horizontal charts (W6)
  follow, because the funnel, bullet, dumbbell and diverging bars want
  them.
* `ky` (W9) and `cols` (W10) land with their first consumers, after the
  flat `el` model has settled, so the size gate after W5 can still move
  the grid keys to a companion.
* The widened items last (W12 to W15), small multiples at the end because
  they compose every other chart.

Later work, kept out of these waves: an arc spike (dashed `circle`
slices and dashes on fixed paths in Chrome, WebKit and Firefox) and, if it
passes, animated pies and gauges; a bubble radius field `rs` with a
radius-aware hit; a diverging ramp (for heatmaps and Likert levels); a
sliding time heatmap (`data-hp-x="time …"` on a grid); uneven bins; tree
navigation and treemaps deeper than two levels; a log brush in
`hx-plot-brush.js`; a bubble size key; partial icons; nested donuts;
Shift+Arrow between small-multiple panels; an angle-tween companion.

## 11. Open questions for the maintainer

**Decided on 2026-11-29** (a maintainer comment on PR #9): the direction
is approved, with W0, W1 and G1 first and then wave by wave. Items 2, 3,
4, 5, 7 and 8 below are answered there, each as the plan proposed, and
each carries its answer. Item 1 is recorded as confirmed by the
2026-11-30 revision (§14), whose merge confirms it. The others stay open
until the wave that needs them.

**Decided on 2026-12-03** (four questions W3 raised, outside the list
below): a Candle widens an automatic x domain by half the smallest gap
between its candles so the first and last bodies are whole, and leaves
a fixed domain as given (§5.3, "X edges"); a Candle's legend shows its
encoding, a hollow Up and a filled Down key, as the waterfall's does
(§5.3, "Legend"); each value with parts is formatted once per render
and reused for the title, the tooltip and the table (§5.3, §4.13); and
box outliers have no cap, at a documented cost (§5.2, §4.13). Agreed
with them: boxes and candles are capped at `BarWidth` (§4.13 now says
so, as §5.2 and §5.3 did); a box with no outliers reads `"Outliers 0"`;
the Go table's x heading over boxes stays "X", as over bars; and
`box-band`'s outlier counts stay `should`, as W2's checks of the
server's choices did.

**Decided on 2026-12-04** (W13, built ahead of order at Puckdelta's
request): item 11 below, annotations join the automatic domains, with an
explicit domain kept exactly; `Class` on `RuleX`, `SpanX` and `SpanY`
with v0.4.0's rules, per mark; a span at least 1 px wide; no
`Chart.Horizontal` until W6 (§5.8, "W13 status").

**Decided on 2026-12-07** (W4): item 18 below, bubbles ship without a
radius-aware hit; W4 is one pull request with the Python and Node ports
(`bubble-xy` required of both), released as v0.7.0 after it merges.
Settled in the W4 design alongside them (not maintainer decisions): a sized Dot makes the point table's Y column a run of
two part columns (the y value, then the size label) shared by every
series, which both validators check in mode `xy`; automatic x (time or
linear) and y domains are padded once for the largest bubble, `span · R
/ (P − 2R)` per end before the nice widening, without iterating (§5.4).
(Superseded on 2026-12-09: a linear domain is now rounded first and
widened only where a bubble does not fit, never across zero; see
DESIGN.md, "Bubble padding".)

1. **Confirmed with the 2026-11-30 revision**: the widened scope and the
   order. **Scope and priority.** The relayed request did not list log scale,
   annotations, bins, horizontal bars or small multiples; the brief
   described them as approved, which nothing in the repository records.
   Confirm the widened scope, and the order that builds the requested
   charts first (W2 to W11)?
2. **Decided: `el`.** **The mode name `el`.** It is permanent wire vocabulary. Alternatives:
   `item` (reads better in prose), `shape` (wrong for row bands).
3. **Decided: the core, with the measured gate at W5** (over 8,429 bytes
   gzipped, the grid features move to an opt-in `hx-plot-shapes.js`).
   G1 has since measured W5 at 8,260 (§4.12). **Core placement and the
   gate.** Every figure was estimated: about 8,262 bytes gzipped after W5
   and 8,387 after W10, leaving about 317 of 8,704. Keep everything in the
   core with the W5 gate (8,429, with the halo never movable), or decide
   now to ship `hx-plot-shapes.js` with the grid keys and the re-hit?
   (W10 put the grid keys in the core, which measures 9,448 with them,
   under the budget of 9,728 set on 2026-12-23; §19.)
4. **Decided: they snap.** **Pies and gauges snap** on live updates in this plan; arc animation is
   later work. Acceptable for the first release?
5. **Decided: the standard model; pie select = the slice** (`hp-series`
   is the slice's category). **Pie series model.** One series group per slice keeps §3.3's MUSTs,
   with a new definition of series, but a pie's select sends `hp-series`
   = the slice's category, not the pie's name. The alternative (one
   group, slices coloured individually) relaxes a MUST. Keep the standard
   model?
6. **Pie slice cap.** It is set by measuring every adjacency the ring can
   produce (§6.1), and is expected to fall below 8. Acceptable, with
   `Fold` as the remedy?
7. **Decided: no red and green candles** (hollow up, filled down, OHLC
   ticks when narrow). **Direction without hue.** Candles and waterfall steps are hollow when
   up and filled when down, in one slot, with OHLC bars when narrow and no
   red and green option (pages may restyle `.hp-up` and `.hp-down`).
   Acceptable?
8. **Decided: agreed**, data never errors (undrawable values become
   missing values and are counted in the description). **Data values
   never cause an error** (§4.13): impossible values are
   missing and counted in the description, including log values at or
   below zero, so live data cannot turn into 500s. Agree?
9. **Bin keys at interval centres.** They keep spec §4.2's "a key lands
   where its row is drawn", but select sends 14:07:30 for a 5-minute
   bucket. Start keys would need an exception to §4.2.
10. **Even bin edges only.** Uneven bins would be hovered by the nearest
    centre (a wrong reading, also in v1 clients), so `Bins` rejects them,
    and calendar months go in `Bar` over `Categories`. Agree?
11. **Decided: they join, as RuleY does** (2026-12-04; an explicit domain
    is kept exactly and clips annotations outside it). **Annotations and
    automatic extents.** RuleX, SpanX and SpanY join the
    automatic domains, as RuleY does, so a far-off marker can squash the
    data. Keep one rule for all four, or stop all four from extending?
12. **Diverging slot order.** Levels take slots in level order with the
    neutral level last, which departs from §3.3's SHOULD only for a slot
    that is never seen. Accept, or require pins? Built so (§21); still open
    for the maintainer.
13. **Treemap depth.** Two levels (group and leaf) in this plan. Deeper
    trees need tree keys and navigation (the a11y draft's `p`). Built so
    (§17); still open for the maintainer.
14. **Python and Node label fit.** Port `internal/textwidth` to both (about
    100 lines each), or let their fixtures not pin label presence?
15. **Decided: accepted** (with ADR 0008's D6 to D14, which land the ramp
    with `Cells`). **`Palette` gains a field**, which breaks unkeyed
    `Palette{…}` literals in users' code. Acceptable at 0.x with a
    changelog note (listed under Changed, marked Breaking). W10 adds no
    field: the inks of the steps are worked out from the ramp (§19).
16. **Simplified slope and small multiples.** A slope chart is `Line`s with
    `EndLabels`, and small multiples are `Align` plus a recipe, not a
    figure type; both keep a fixture and the Python and Node work. Does
    that meet the scope? The slope chart is built so (§21), and so are the
    multiples (§22); still open for the maintainer.
17. **Public `Axis.Categories` and `Chart.MinMargins`**, which `Align` needs
    and filtered charts would like. Names and W15 timing? Built under these
    names in W15 (§22), for the maintainer to confirm.
18. **Decided: ship without it** (2026-12-07; mode `xy` keeps the 12 CSS
    px nearest-centre hit, no `rs` field and no client change; the limit
    is documented, and `rs` with a radius-aware hit stays later, additive
    work). **Bubbles without a radius-aware hit** in the first cut (§5.4): the
    outer part of a large bubble does not activate the tooltip until `rs`
    lands. Acceptable?
19. **Horizontal auto height** (`Height == 0` sizes the chart from its
    categories) changes a default for the new flag only. Keep or drop?
    Built in W6 as proposed, with rows of at least 24 px (§16), and W7's
    horizontal bullets take it; still to be confirmed.

## 12. Risks

1. **Real hit testing is verified in Chrome only.** G1 rebuilt the
   prototype and its 20 browser tests pass in Chrome 158, headless, on
   Windows (§4.1, [g1-findings.md](g1-findings.md)). Firefox and WebKit
   stay unverified, as they are for the slide today, and so do forced
   colours, targets inside transformed groups and the native tooltip's
   appearance (§4.12).
2. **Budget.** W5's client figure is measured (8,260 bytes gzipped, 169
   under the gate); W9's and W10's are estimated. The W5 gate and the
   companion fallback for the movable parts bound the risk; the halo stays
   in the core whatever happens; the tween companion is not touched.
3. **Spec 1 rests on two clarifying sentences** (§2.2: unknown modes and y
   kinds are ignored). They describe the reference client. A third-party
   version-1 client that fell back to another mode would be inert (`x`,
   `band`: no `xs`) or read the right rows (`xy`: index-aligned `pts`), so
   the remaining risk is a client that does something else again; none is
   known.
4. **Validators drift.** `checkSpec` and `hpcheck.py` change in every
   wave, the part-column mapping and the reading string are easy to get
   subtly different between Go and Python, and v0.2.0 `hpcheck` rejects
   every new chart. Each wave cross-checks both on one corpus.
5. **Effort.** About 72 engineer-weeks (§10). Python and Node are half of
   it; the PR A/B split keeps them off Go's critical path, but every wave
   still ends with its port before a release. Shared algorithms (R-7,
   Tukey, squarify, bin steps, log nice, angles, pie label columns) must
   be fixed in text so the three agree; float last-bit differences make
   fixture inputs avoid rounding boundaries.
6. **Horizontal layout** is the largest Go change after the element
   pipeline and risks regressions in the vertical path; both go through
   the golden review and the fuzzer.
7. **Colour measurements may tighten the design.** W0's helper can show
   that the pie cap, the diverging adjacencies or the ramp candidates fail;
   each wave then lowers a cap or changes an assignment before it lands.
8. **Accessibility limits that remain.** Browse-mode and mobile screen
   readers depend on the table; a large heatmap's matrix table is long;
   row-band charts cannot be scrubbed by touch, only tapped; small tiled
   targets rely on the page's §5.5 equivalents for WCAG 2.5.8; the
   outline's contrast is argued until W5's test measures it.
9. **Arcs.** A third-party server that sets `hp-anim` on a pie anyway gets
   string-interpolated arcs in Chromium. The SHOULD NOT and the
   stylesheet's `.hp-anim .hp-slice{transition:none}` (new stylesheets
   only) are the mitigation.
10. **Slot stability** in live pies and treemaps depends on authors pinning
    slots and keeping order; the godoc says so, nothing enforces it.
11. **Built-in English words** grow ("Share", "Target", "Range", "Change",
    "Total", "Conversion", "Overall", "Of group", "no data"), adding to the
    locale item on the roadmap; fixtures assert them only as `should`.
12. **Render cost.** Element charts cost more per element than bars; the
    benchmarks of §4.13 can lower the caps.

## 13. Review notes

Three reviews read the first version of this plan: **wire** (spec and
fixtures), **a11y** (accessibility and colour) and **impl** (Go API,
effort and process). Each finding was checked against the repository;
this is what it changed. "Applied" means as the reviewer proposed;
"applied differently" and "rejected" give the reason.

**Wire**

* wire-1, §3.3 "one per data mark": applied (§1 defines series, §3.3 and
  §4.1 say "one per series"; the ADR's "keeps §3.3 as it is" is gone).
  With impl-7 only the pie draws several series per mark; ids of existing
  charts do not change.
* wire-2, parts not testable across languages: applied. No `tips.parts`
  kind: structure is a `count` of `th[data-hp-part]` plus the validators'
  join rule; label and formatted-value assertions are `should`; new
  assertion kinds land in the README with their wave (§4.9).
* wire-3, the join rule's gaps: applied (all missing is `"–"`; a missing
  part is left out, never `"–"`; the dumbbell reads `"58"`; a skipped
  waterfall step reads `"–"` with both cells missing).
* wire-4, the `el` title is not testable: applied (§4.5 defines the
  reading exactly; both validators compare it; the heatmap title now
  includes the name).
* wire-5, the `cols` grid contract: applied (§4.1.1, §3.5 W10 rule,
  validators).
* wire-6, a no-data cell is not hit-testable: applied (`pointer-events="all"`
  on `fill="none"`, `hp-hit` and `hp-nodata` targets, as a static rule).
* wire-7, a transform on `g.hp-annot`: applied (§3.3 list, the `hp-xa`
  ancestor sentence, the fixture's `forbid.where`).
* wire-8, select for a row without a target: applied (mode `xy`'s slot
  rule; the row's single entry names its group; the pie's 0% slice keeps
  an empty group).
* wire-9, the fixture input vocabulary and algorithms: applied (§4.9
  items 2 and 3, the vocabulary table in §4.10; `bucketMs` in
  milliseconds; R-7 and Tukey fences stated in the README; slot checks
  `should`).
* wire-10, the case against spec 2 was overstated: applied (ADR option 9
  and risk 3 rewritten; a fallback client is inert or reads correct rows).
* wire-11, `rs` units: moot, `rs` is deferred (impl-14); the later design
  keeps the rule in viewBox units.
* wire-12, ids: applied (every new id a MUST at Level 2; annotation type
  tokens and SpanY's number form; RuleY excluded; `ky` non-empty, on every
  row or none).
* wire-13, precision gaps: applied, all six (§5.3 bin widening, bin row
  keys, `y0 > 0`, `data-hp-plot` in mode `el`, keys that are a column's
  time value, the two-row header in §3.8).

**A11y**

* a11y-1, the diverging slot reorder: applied differently. Not the ramp
  (deferred with the diverging heatmap ramp, impl-14): levels take slots
  in level order with the neutral level last, so every visible adjacency
  is a validated pair; W11 checks it with W0's helper.
* a11y-2, more than 3 colours side by side: applied differently. Pie
  labels are never dropped (side columns with leaders), `NoLabels` is
  limited to 3 coloured slices, the slice cap is measured including the
  wrap pair; treemap groups get headers and heavier borders; radars are
  capped at 5 series with the godoc's all-pairs note; slope end labels
  move instead of dropping. No leader lines for treemaps (headers suffice).
* a11y-3, no colour-vision code in the repository: applied (confirmed by
  grep; W0 adds the helper and measures the existing palette's floor
  before any later test relies on it).
* a11y-4, uneven bins read the wrong bin: applied (confirmed in `hit()`);
  even edges are required, months go in `Bar` over `Categories` (§11 Q10).
* a11y-5, touch scrubbing is sideways only: applied (§4.1.3, the §8 row,
  touch tooltips at the anchor, a G1 test of a vertical scrub).
* a11y-6, `own()` finds elements by class alone: applied (confirmed at
  `client/hx-plot.js` line 422; the ring is a path in mode `el`; a client
  test steps between the two).
* a11y-7, the byte figures: applied. The prototype is not in the
  repository (confirmed), so its figure is "reported"; the ledger is split
  by wave, the gate is computed from what must still fit, and the halo has
  no slide or unpin entries (an `el` chart never slides). G1 rebuilds and
  commits the prototype.
* a11y-8, the halo in the fallback: applied (the halo never moves to a
  companion).
* a11y-9, no data looks like the lowest step: applied (outline and slash
  in `--hp-text-muted`, the same legend key, a 3:1 test).
* a11y-10, narrow candles: applied with the non-error branch (OHLC bars
  below 5 px), per impl-5.
* a11y-11, forced colours: applied (rules per wave in §4.11, the test
  extended, a browser case; the `xy` ring is unchanged because the new
  rule is scoped to `path.hp-focus`).
* a11y-12, a dash inside the dumbbell's value: applied (with wire-3; the
  join rule rejects it).
* a11y-13, WCAG 2.5.8: applied (the §8 bullet names the §5.5
  equivalents).
* a11y-14, range shades too close: applied (boundary ticks; swatches only
  with up to 3 ranges; W7 measures).
* a11y-15, the transition shorthand: applied (rules spelled out in the
  reduced-motion block, a stylesheet test).
* a11y-16, the global `.hp-labels` rule: applied (servers write
  `pointer-events="none"` in mode `el` only).
* a11y-17, ArrowUp and ArrowDown swallow scrolling: applied in part. A
  clamped key is no longer consumed on flat rows. Mapping the vertical
  arrows only on visually vertical charts is rejected: the client cannot
  tell orientation without a new payload field, and a focused chart's
  arrows are its reading keys.
* a11y-18, the treemap group lives only in the row header: applied (two
  row headers; `t` is "group, leaf" with a comma, not "›").
* a11y-19, an empty corner header: applied (`<td></td>`; checkers accept
  either).
* a11y-20, a silent edge: applied as a re-announcement, with no new
  string to localise.
* a11y-21, native titles beside the tooltip: applied as a documented
  acceptance; moving a title aside is measured in G1, not planned.

**Impl**

* impl-1, wave efforts: applied (§10's table sums the per-chart lines per
  server: about 72 engineer-weeks; the ADR states it).
* impl-2, W8 (now W5) too large: applied (W5a, W5b, W5c).
* impl-3, ports block Go: applied (PR A and PR B per wave, W1 in
  parallel, no release while a PR B is outstanding).
* impl-4, requested charts scheduled late, and the approval: applied (the
  requested charts are W2 to W11; the approval is attributed to the brief,
  not asserted, and is §11 Q1). The waves are renumbered in delivery order.
* impl-5, data-dependent errors: applied (§4.13; the unit-icon cap now
  raises `Per` instead of failing).
* impl-6, ignore versus error: applied (§4.13: ignore where output is only
  unstyled; errors for log under bar-likes and non-transposable marks).
* impl-7, one mark, one series: applied (`Dumbbell`, `Diverging` and
  `Treemap` are one series each; no `Series` type and no `seriesData`
  rename).
* impl-8, the §3.3 claim: applied (with wire-1).
* impl-9, the gate and the prototype: applied in part. Prototype relabelled
  and rebuilt in G1; the ledger split; the gate recomputed. Shipping the
  companion from the start is rejected: the halo cannot leave the core
  (a11y-8), the rest fits by estimate with `rs` deferred, and a page that
  forgets a third script would get a half-working chart. It stays §11 Q3.
* impl-10, no performance budget: applied (benchmarks and targets in
  §4.13; caps lowered to 500 leaves and 2,000 cells, provisional; G1 runs
  at the cap). The 10.6 ms and 1.08 MB proxy is the reviewer's figure.
* impl-11, name collisions: applied (`ShowValues`, `Thresholds`, the
  diverging heatmap options dropped with their ramp; `Chart.Bubble` and
  `BubbleScale`; `Gauge.Target float64`).
* impl-12, Slope over-designed: applied in part. The mark is cut for
  `Line.EndLabels`; the `slope-band` fixture stays, slimmer, because the
  scope pins every chart type and no fixture pins lines on a band axis
  today. §11 Q16.
* impl-13, Multiples over-designed: applied in part. `Align` plus a recipe
  replaces the figure type and its methods; the `multiples` fixture and a
  small Python and Node `align()` stay, because the scope has every chart
  type drawn by all three servers. §11 Q16.
* impl-14, optional extras on the critical path: applied (gauges snap with
  no dash animation and no G2 gate; the diverging ramp and `rs` are later
  work). The cost for bubbles is stated (§5.4, §11 Q18).
* impl-15, documents the checklist missed: applied (§4.9 item 8).
* impl-16, missing validation rules: applied (`Slots` length, a bubble
  above a fixed `Max` clamped, treemap names required with several groups,
  the order of pinned diverging levels, one line for `Horizontal`, a
  table-driven validation test per mark); the heatmap `Mid` question is
  moot with the diverging ramp deferred.
* impl-17, error wording: applied (existing templates; a test of the
  `hyperplot: ` plus `markDesc` prefix).
* impl-18, field doc comments: rejected as a rewrite of every sketch; the
  note at the top says the Go blocks are sketches and the code follows
  CLAUDE.md's godoc rule, which each wave's review enforces.
* impl-19, English labels asserted: applied (with wire-2).
* impl-20, the second cast and Bins sharing: applied (both cast sites in
  W0; `Bins` may share with `Line`, `Area` and `Dot`).
* impl-21, the commit note in §11: applied (removed; it belongs in the PR
  description).

## 14. After W0, W1 and G1

The revision of 2026-11-30 folds in the maintainer's decisions, gate G1's
measurements and what W0 and W1 left for later waves. G1's record is
[g1-findings.md](g1-findings.md); where its verifier's notes correct its
text (frame times were script only, the ranges were wider, some claims
were inferred), the plan uses the corrected figures. What changed:

* **Status**: accepted with ADR 0007; §11 marks items 2 to 5, 7 and 8 as
  decided in the maintainer's PR #9 comment, and item 1 (the widened
  scope) as confirmed by this revision; §10 marks W0, W1 and G1 done.
* **Picks for the maintainer to confirm.** G1 offered options; this
  revision picks one in each case: the 400 ms rule against the tooltip
  trap (§4.1.3, and the proposed §6.5 text) rather than a tooltip at the
  anchor horizontally; anchoring target-less rows off every target (a 0%
  slice at the outer radius plus 8) rather than leaving them to the
  keyboard and table; and `stroke="var(--hp-surface,#fff)"` for the halo
  if Firefox and WebKit resolve it (§4.11).
* **§4.1.1**: anchors lie inside the plot's clip, and a row without a
  target is anchored off every target where it can be (a 0% slice at its
  angle on the outer radius plus 8, also in §6.1), else reached by the
  keyboard and the table only (G1 §2.4).
* **§4.1.2**: the target rule confirmed as written (G1 §2.2, §2.3).
* **§4.1.3** and the proposed §6.5 text: the outline shows a target's
  final shape during a transition; the re-hit runs at `duration` plus one
  frame; the view-transition key keep is dropped, pending W5's combined
  test; the pointer-placed tooltip honours "pointer on the tooltip" only
  after 400 ms on the row, which fixes the trap G1 found (G1 §2.11); the
  hit element is handed to the outline. The scrub and the pan are
  confirmed (G1 §2.5–§2.8).
* **§4.5**: titles are not moved aside (G1 §2.9); a manual native-tooltip
  check and the `graphics-symbol` question join W5.
* **§4.7 and §6.1**: W0's status, including the measured pie wrap pair
  (slots 8 and 1, ΔE00 6.2 in Trace light under protanopia) and the bar
  rounding's silent skip that W3 and W14 must replace (also in §10).
* **§4.10**: W1's status; the fixture inputs the examples read that the
  conformance README does not name yet (area `base`, rule `y` and
  `label`, `stack`, `x.domain`), as a W1 row of the vocabulary table.
* **§4.11**: the halo on a 0.2.0 stylesheet, and a dark-theme halo test.
* **§4.12**: the W5 rows measured (+1,174 / +463, 8,260 gzipped, 169
  under the gate, which stays at 8,429); the total about +1,434 / +588,
  leaving about 319 gzipped of 8,704; G1's lessons for W5's browser tests.
* **§4.13**: hover cost at the caps, as whole frames (about 1.4 to
  2.0 ms at the heatmap cap): the caps hold for hover.
* **§12**: risks 1 and 2 restated from measurements.

## 15. What W5 changed

W5a and W5b were built on 2026-12-23 on v0.19.0, long after the
plan's base (v0.2.0). [spec.md](../../spec/spec.md) and
[DESIGN.md](../DESIGN.md) hold what was built; where §4, §6.1 and §8
above differ, they are superseded. The differences:

**Because the contract had moved on**

* **Author classes** (v0.4.0): `Pie.Class` goes on every slice's group,
  legend key and tooltip key, as on every series.
* **Point keys** (v0.16.0, v0.18.0): none in mode `el`. A row's `k` is its
  category and already names the one element it stands for, so the spec
  forbids `p` and an entry's 4th element there, and both checkers say so.
* **Hidden points** (v0.16.0): a row is hidden when its target is, or when
  every series group its entries name is. The pointer, the keys, select
  and the tab stop pass over it as in the other modes.
* **Exact ties** (v0.17.0): between anchors as in mode `xy`; the hit by
  element has none.
* **Key order** (`ko`, v0.17.0) belongs to mode `xy` only; mode `el` steps
  in row order.
* **The tooltip trap** (§4.1.3's 400 ms rule) was solved in v0.19.0 for
  every mode: the tooltip takes no pointer events. W5 adds nothing, and
  G1's scans pass, with a click after each step.
* **`Cells`** (ADR 0008) took the ramp and the word "cell" for mode `xy`.
  Mode `el`'s grid (`cols`) stays W10's, as `Heatmap`.
* **The marks companion** (v0.19.0) is for keyed dots in mode `x`. Mode
  `el` never calls for it and marks nothing with `data-hp-active`.
* **The budget**: the maintainer raised the core to 22,528 / 9,728 bytes
  on 2026-12-23, so §4.12's gate of 8,429 is void. Mode `el` cost
  +1,155 / +468 (G1's prototype: +1,174 / +463), and the core measured
  21,611 / 9,156 with it (21,727 / 9,190 after its review, which made a
  group hidden by `display: none` count as hidden in Chrome).

**Decided while building** (the first four are for the maintainer to
confirm)

* **The slice cap is six**, `Other` included (question 6). It is the
  largest count whose ring passes the floor without `Other`; rings of
  four, and of three and five coloured slices with `Other`, fail and rely
  on their labels. `NoLabels` allows three slices, `Other` included, where
  the plan said three coloured ones: `Other` with three fails.
* **Other's entry carries its group's slot**, not 0, and `hp-neutral`
  colours it. With slot 0 the client could not find the group, so the
  tooltip had no key, and hiding the group by CSS or selecting an `Other`
  of 0% would not have worked. The client copies `hp-neutral` to the
  tooltip's key.
* **A pie is drawn alone**: annotations, which need an axis, are an error
  beside it rather than ignored.
* **`Fold` always ends with `other`**, at size 0 when nothing was left to
  fold, so that a live pie keeps its slices.
* **A missing size** keeps its row (`"–"`), group and legend key and has no
  label; a slice of 0% has one. A pie without categories draws "No data".
* **No crosshair line** is written in mode `el`, and no `rect.hp-band-hl`.
* **The view-transition key keep** stays out: G1's combined test passes
  without it.
* **The hit element is not handed to the outline**: `elOf`, which hidden
  points needed anyway, finds the target by index from a cache.
* **The halo's fallback** is `stroke="#fff"` with the stylesheet's
  `var(--hp-surface)` over it, not `var()` in the attribute, which was not
  checked in Firefox and WebKit. On a dark page with a stylesheet older
  than the client the halo is white.
* **The fixture's fields**: `over` (what hit testing finds at a position)
  and `consumed` (whether a key was) extend the `hover`, `tooltip` and
  `keyboard` expectations, in place of the kinds `hoverTarget` and `keys`.
* **Tests**: pies have their own `FuzzPie` instead of a branch in
  `FuzzRender`, whose inputs are all about axes, and the benchmark is
  `BenchmarkRenderPie6`, at the cap. A test-only mark, `elBands`, covers
  what the spec allows and a pie does not use.

**Left open**: Firefox and WebKit (hit testing, the outline and the
arcs were tested in Chrome only); a manual look at the native tooltip
beside the client's (§4.5) and the `graphics-symbol` question; and
`-e-` ids of charts whose rows have `ky` (W9).

**For the waves that follow**: "Element charts" in DESIGN.md says what a
new element mark needs. The funnel (W6), units and radar (W8), gauge (W7)
and treemap (W9) are `elMark`s. Horizontal bars, boxes and dots (W6) have
axes, so they go through the cartesian pipeline with the axes exchanged
and use this one's payload (`tipsEl`), titles (`reading`) and target
attributes.

## 16. What W6 changed

PR A of W6 (Go, the spec, both checkers, the fixtures and the examples)
was built on 2026-12-24 on W5. [spec.md](../../spec/spec.md) and
[DESIGN.md](../DESIGN.md) hold what was built; where §4.1.6, §4.6, §5.5,
§5.6 and §8 above differ, they are superseded. The client gained one line.
The differences:

**For the maintainer to confirm**

* **The automatic height** (question 19) is built as proposed, plus one
  floor: no row is lower than 24 px, the least size of a target (WCAG
  2.5.8), and with `X.WrapLabels` a row has room for two lines. Dots count
  with their symbols' reach and bubbles with `Bubble.Radius`, which the
  plan's formula did not cover.
* **A row band's row follows mode `band`'s rules**, as §4.1.6 meant but
  W5's spec text, released in no version, did not say: a series may be
  left out (`Dot.OmitMissing`), and entries may carry point keys, which a
  select sends as `hp-key`. `Bar.Keys` so works on its side too. Every
  other row of mode `el` keeps W5's rule against keys.
* **Row bands MUST come before every series group**, not only SHOULD:
  otherwise a click on a bar could not name its series.
* **Dots alone are read by category**, not by point, unlike an upright
  chart of dots, which is mode `xy`: a dot plot has a row per category,
  and repeated values in one category share it.
* **The error's list** names the marks that exist ("it draws Bar, Box, Dot
  and Funnel"); W7, W8 and W11 add theirs.

**Decided while building**

* **Labels of vertical rules and ranges** (`RuleY`, `SpanY`) stand in a row
  of their own above the plot, because inside it the first bar is in the
  way. Those of `RuleX` and `SpanX`, which run across, stand at the right
  end. One that finds no room is left out, as upright.
* **`SpanX.Height`** is measured from the plot's left edge.
* **`X.Label`** stands at the top left and `Y.Label` at the bottom right,
  where a reader looks for each; the classes name the places
  (`hp-ylabel`, `hp-xlabel`).
* **`KeyOrder`** is ignored, as in modes `x` and `band`, not an error.
* **The description** names the roles instead of x and y: "Categories
  (Region): 5, from A to E. Values (Revenue) 0 to 150 USD."
* **Two lines** (`X.WrapLabels`, newer than the plan) are tried before a
  name is cut.
* **The funnel's conversion** has three significant digits everywhere, so
  the plan's "2.6% of the first stage" reads 2.58%. A missing stage is
  passed over, and a stage after one of 0 has no conversion.
* **A funnel's values** go when they would take half the chart, rather than
  squeeze the bars. `Funnel.Class` exists, as every series has one since
  v0.4.0. `Y.Log` on it is an error; annotations beside it are too.
* **`Waterfall` and `Candle`** stay errors, as planned.
* **A key step scrolls its row into view** (`scrollIntoView`, `block:
  "nearest"`), in mode `el` only, +53 / +29 bytes. With the automatic
  height a chart is often taller than the screen, and ArrowDown, which no
  longer scrolls the page inside the chart, stepped to rows nobody could
  see: no outline and no tooltip.

**Left open**: Firefox and WebKit, as for W5.

**For the waves that follow**: a mark over categories turns by itself if it
draws through `series.at`, `plan.xy` or an `axisPath` and is added to
`checkHorizontal`'s list and to the matrix in `horizontal_test.go`. Bullet
(W7), dumbbell and diverging bars (W11) are such marks. Pictorial units
(W8), always horizontal like the funnel, are an `elMark` that takes its
rows from `layoutRows`, `writeRowAxis` and `rowBand`.

## 17. What W9 changed

W9's PR A (Go, `hx`, the client, both checkers, the fixture and the
documents) was built on 2026-12-24 on W5. [spec.md](../../spec/spec.md)
and [DESIGN.md](../DESIGN.md) hold what was built; where §4.11, §6.4 and
§8 above differ, they are superseded. The differences, all for the
maintainer to confirm:

* **A group's name lies over its first tiles**, and a leaf's name that it
  would cross moves under it. A strip of its own, which "header" may
  suggest, would take area from the leaves, and equal areas would no
  longer be equal shares.
* **Names are in the text ink, without a halo.** §4.11 gave group labels
  `.hp-label`'s muted ink, which on a 30% wash falls to 3.44:1 and fails
  4.5:1 on many slots. The text ink measures 6.35:1 or more on every slot
  of both themes, light and dark. Leaf names have a class of their own,
  `hp-tile-label`.
* **The wash is faint** against the surface (1.24:1 to 2.34:1), as the
  plan's 30% makes it; the strokes in the surface colour and the names
  tell tiles apart. A deeper wash would cost the names their contrast.
* **The group's border** (`path.hp-group`) is drawn after its tiles, only
  where there are several groups, and takes no pointer events.
* **One threshold**: a tile under 4 px on a side is not drawn. The plan's
  16 px² follows from it.
* **Ties**: a row stays open while the worst aspect ratio gets no worse
  than by a relative 1e-9, so that rounding noise does not flip equal
  sizes. Sizes of zero join the open row.
* **Tiles are `Mx,y H V H Z`** in absolute coordinates, not relative ones:
  neighbours then share an edge's exact number.
* **`ky` depends on the number of marks**, not on the names: one Treemap
  has none. A live grouped chart keeps the mark of a group that empties,
  or its rows' keys and ids would change; the godoc and spec.md §3.5.1 say
  so.
* **What the sizes measure** is `Y.Label`, as planned; one Treemap alone
  falls back to its `Name`. An unnamed leaf reads "Item 3", as an unnamed
  slice reads "Series 3".
* **The total's `Of group` cell** is empty in the table's foot: 100% would
  be true of each group and of nothing in the row.
* **A flat treemap's description** names its largest leaf, in place of the
  groups.
* **Author classes** (`Class`) on a group, as on every series since v0.4.0.
* **Two row headers or one** (§3.8): the checkers accept both for rows with
  `ky`, the same in every row, so a server may write one header with both.
  The stylesheet sets the second column of names at the left, as the first.
* **Older clients**: a client of v0.20.0 or before does not know mode `el`,
  so it ignores a treemap's metadata as it does a pie's, and the chart
  reads by its native titles and its table. A client that knows `el` but
  not `ky` hovers, steps and reads a treemap the same, and selects without
  `hp-y`; `hp-series` still names the group, which a server may fall back
  on. Hence spec 1.
* **Cost**: +93 / +45 bytes in the core (estimated +90 / +45), which with
  W6's scrolling measures 22,079 / 9,336 and leaves W10 449 / 392. A treemap at the cap
  of 500 leaves takes about 1.6 ms and 183 KB, with a 72 KB table.
* **Appendix B** gained no helper: Appendix A gives the key of a row with
  `ky` as an example, which `docs/wire_test.go` checks.

**Left open**: Firefox and WebKit; and trees deeper than two levels
(question 13).

**For W10**: a heatmap's rows carry `ky` (the grid row) and select with
`hp-y` with no more work in the client, `hx` or the keys. `elGroup.over`
draws over a group's targets, and `elRow.heads` gives two row headers; the
matrix table and `cols` are still to come.

## 18. What W7 changed

W7's PR A (Go, both checkers, the three fixtures and the documents) was
built on 2026-12-24 on W5, W6 and W9. [spec.md](../../spec/spec.md) and
[DESIGN.md](../DESIGN.md) hold what was built; where §4.11, §6.2, §7.1 and
§8 above differ, they are superseded. The differences, all for the
maintainer to confirm:

* **Contrast, measured** (`TestRangeContrast`). On the darkest of three
  shades a bar in slot 1 has 3.09:1 in light and 3.47:1 in dark, a little under 3.2:1
  and about the 3.4:1 of the review; the Trace theme has 2.32:1 in light
  and 9.37:1 in dark. The palest slot of each palette has less: 1.54:1,
  3.21:1, 2.29:1 and 2.12:1. Neighbouring shades have 1.09:1 to 1.17:1,
  not 1.05:1. Targets keep 4.5:1 and the edges 3:1 on every shade. The
  bar was first built without an outline, as no other bar has one; the
  maintainer then chose 1 px in the surface colour, among paler shades and
  a gray outline (2026-12-24). Slot 1 has 4.13:1, 5.12:1, 3.11:1 and
  13.66:1 against it, and the palest slots 2.05:1, 4.75:1, 3.06:1 and
  3.09:1, as in a plain bar chart.
* **Range ends are lines across the whole range**, in place of a 1 px gap
  in the surface colour beside a tick: one sign, at 3:1, where the gap is
  as faint as the shades it parts.
* **A gauge's track stops where its ranges are.** The plan drew it under
  them too, which would darken every shade: the value's arc in slot 1 would
  have 2.86:1 on the first of three in light, under the 3:1 that the 0.14
  ceiling keeps.
* **Ranges cannot overlap or leave a gap**: a `Range` has only its end, and
  an end that is not above the one before it is an error, as planned. A
  value equal to an end is in the range below it.
* **Every target has a `<title>`**, its bar's, not only one without a value:
  the target is drawn over the bar, and would hide the bar's title there.
* **A category with a target and no value** reads `"Target 200 K"`, with no
  "no data" beside it: parts that are missing are left out (§4.2), and only
  a value whose parts are all missing is `"–"`. The table's cells say
  "no data" for the value and for its range.
* **A gauge without a value** reads "no data" alone; its target and scale
  are drawn, and are in the description. Its anchor is the start of the
  scale.
* **A gauge's target has an id** (`-t-`) like a bullet's, so that one rule
  covers `path.hp-target`.
* **The range's name stands in the gauge**, under the value, so that the
  shade is not the only visible sign of it.
* **Values past a gauge's scale** read `"Range above the scale"` or `"Range
  below the scale"`, only when the gauge has ranges; the text of the value
  is exact either way. A value at `Min` draws no arc.
* **The legend shows by itself** for a target or for up to three labelled
  ranges: nothing else in the chart says what the line and the shades are.
  The keys of ranges are outlined, as a 5% tint alone is hard to see.
* **`Gauge.Target` is a plain number**, as §3.5 settled, so its zero value
  is a target of 0 and "none" is `math.NaN()`. That is easy to forget: a
  `Gauge` literal without `Target` on a scale from 0 draws a target at 0.
* **Author classes** (`Class`) on both, as on every series since v0.4.0.
* **`Y.Log` with a bullet is an error**, as for bars.
* **A range that a fixed domain hides** keeps its path with an empty `d`,
  as a morph matches the ranges by position.
* **The client needed nothing**: a target is a mark of its series, a range
  lies outside every one, and a gauge is a chart in mode `el` with one row.
  The core is byte for byte what W9 left. The tween companion moves the
  targets with the bars in engines that do not animate `d`; the ranges
  snap there, as planned.

**Left open**: Firefox and WebKit. The Python and Node ports are done
(2026-12-24).

**For later waves**: `rangeText`, `checkRanges` and the shades serve any
mark with ranges, `elChart.keys` adds legend keys to an element chart, and
`annulus` draws the rings and wedges a radar needs.

## 19. What W10 changed

W10's PR A (Go, the client, both checkers, the fixture and the documents)
was built on 2026-12-24 on W9. [spec.md](../../spec/spec.md) and
[DESIGN.md](../DESIGN.md) hold what was built; where §4.1.1, §4.11, §6.6,
§7 and §8 above differ, they are superseded. The differences, all for the
maintainer to confirm:

* **`X` is `Categories` only.** Columns over `Times` with a `Bucket` are
  not built and no field stands in for them: without a slide they are
  categories with formatted names, which a caller can write today, and the
  payload would have to say how wide a bucket is (`bucketMs`, §4.10) for
  the slide to come later. Additive when it does.
* **What `Cells` had settled** (ADR 0008) is used as it is: the table of
  steps, the classes, the `fill-opacity` fallbacks, a value on an edge in
  the step above it, at most six thresholds, the legend's ranges
  (`"10–20 ms"`, `"< 10 ms"`, `"≥ 40 ms"`) and `NiceThresholds`. So the
  top step is open, not closed as §6.6 has it, and no value lies outside
  the steps.
* **Steps without `Thresholds`** are five round ones over the values or
  `Y.Domain`, as planned. They move with a live chart's values; the godoc
  and spec.md §3.5.1 say to fix them.
* **A printed value has an ink per step.** §6.6 gave `hp-cell-label` the
  ramp class and no colours. No one ink has 4.5:1 on all seven steps, so
  the theme writes seven more tokens, `--hp-on-seq-1..7`, black or white
  by contrast with the step. They are worked out, not a field of
  `Palette`; a page that overrides `--hp-seq-*` in CSS must override these
  as well.
* **`ShowValues` prints all or none.** One value left out for want of room
  would look like a missing one.
* **The corner is always an empty `<td>`.** §6.6 put `X.Label` there, but
  that names the columns, and the corner heads the column of row names.
  The rule of §3.8 allows a `th scope="col"` for other servers.
* **Empty names are errors**, of a column or of a row: `ky` cannot be empty.
* **Cells without data come last** in their group, so their outline is not
  under a neighbour's stroke; `data-hp-i` is then not in document order,
  which nothing asks for. They are stroked in the muted ink.
* **Values all missing** draw a grid of slashed cells, not the words "No
  data", which are for a chart without cells.
* **At an edge a key stays, is consumed and announces its cell again.** To
  have the same words read twice, the client empties the status region
  first. Ctrl+Home and Ctrl+End are taken in a grid only; with Meta they
  stay the browser's.
* **`cols` is checked by the client** (a whole number that divides the
  rows) and ignored otherwise.
* **Cost**: +225 / +112 bytes in the core, above the plan's +170 / +80; the
  core measures 22,304 / 9,448 and keeps 224 / 280 of its budget. The tween
  companion is untouched. A week of hours takes 0.33 ms and 51 KB; the cap
  of 2,000 cells 4.6 ms and 606 KB (72 KB gzipped), 853 KB with values
  printed. The cap is as planned, and it is far above what fits a page.
* **Older clients**: v0.20.0 does not know mode `el` and leaves a heatmap
  alone; tested in Chrome with that release, every cell's title and every
  table cell are right. A client with `el` and without `cols` hovers and
  selects the same and steps in row order, ArrowDown to the next cell.
  Hence spec 1.
* **On a phone** the rows keep 24 px and the columns do not: 24 of them at
  320 px are 11 to 16 px wide. A scrub, the keyboard and the table reach
  every cell.

**Left open**: none of §11's open questions is about the heatmap. The
Python and Node ports are done (2026-12-24). Open:
columns over `Times`; a diverging ramp; Firefox and WebKit.

## 20. What W8 changed

W8's PR A (Go, both checkers, the fixtures and the documents) was built on
2026-12-24 on W10. [spec.md](../../spec/spec.md) and
[DESIGN.md](../DESIGN.md) hold what was built; where §6.3, §6.5 and §8
above differ, they are superseded. The client's scripts and the stylesheet
are unchanged. The differences, all for the maintainer to confirm:

* **A radar without spokes says "No data"**; one or two are the planned
  error. A live chart may start before its first category.
* **A log Y is an error on a radar**, which needs a zero at its center, and
  ignored by units, which have no axis, as by a pie.
* **The wash lets the pointer through.** §6.3 lets a click on the polygon
  name a series. The outline and its dots do; a wash does not, or the last
  series would claim every click inside it, over outlines that show
  through. A click there names the spoke and no series.
* **Icons are animated though they hold arcs**: they only move and change
  size, which the `d` transition does exactly (tested in Chrome). spec.md
  §3.5.1 now says so, beside the same exception for a bar's corners.
* **An outline must have no fill** (spec.md §3.5.1), for the same reason.
  `checkSpec` and hpcheck check it on `path.hp-radar`.
* **Names have a budget.** A spoke's name asks for a quarter of the width
  at most, is cut to the room it has, and goes where it meets another; a
  radar with less than 24 units of radius left has neither names nor ring
  values. `X.NoGrid` leaves out the spokes and `Y.NoGrid` all rings but the
  rim.
* **The description** gives the range of the data and then the scale:
  "Values 45 to 90, on one scale from 0 to 100 for every spoke." It counts
  the values past the rim, which are drawn on it.
* **Icons are counted in one place**, halves up, with a tolerance for the
  last bits of a float. A raised `Per` reads "Each icon is 20, raised from
  1 so that the icons fit"; the rounding is mentioned only when a value was
  rounded, and values too small for an icon are counted.
* **The key of an icon** shows whenever one is not 1, also with a single
  series, which otherwise has no legend. It is in the neutral ink, since it
  holds for every series.
* **`Per` is never raised for a row's only icon**, so a chart of more than
  1,000 rows draws more than 1,000 icons rather than none.
* **Automatic height** has room for two lines of icons in every row. It
  depends on the number of rows and not on the values, so that a live chart
  does not jump, but for the legend row that a raised `Per` can add; a
  `Height` or a larger `Per` avoids that.
* **`path.hp-units` has no id**, as planned: a morph matches the paths by
  their place, one per category.
* **No icon comes from the caller.** `Icon` is one of three constants and
  anything else is an error, so there is no path to validate.
* **Colours**: any two of the first three slots differ enough in every
  palette (ΔE00 9.6), as §6.3 says, and four or five do not (2.5 and 1.4).
* **Cost**: a radar of 3 series over 6 spokes takes 0.14 ms, one of 2 is
  7.7 KB; 1,000 icons take 1.5 ms and 63 KB as dots, 148 KB as squares or
  people.
* **Older clients**: v0.20.0 leaves both alone; tested in Chrome with that
  release, every title is right.

**Left open**: none of §11's open questions is about these marks. The
ports are done (2026-12-24). Open: part icons; Firefox and WebKit.

## 21. What W11 changed

W11's PR A (Go, both checkers, the three fixtures and the documents) was
built on 2026-12-24 on W10. [spec.md](../../spec/spec.md) and
[DESIGN.md](../DESIGN.md) hold what was built; where §4, §7.2, §7.3 and §8
above differ, they are superseded. The differences, all for the maintainer
to confirm:

* **A dumbbell's dots have shapes.** The plan drew circles in the series'
  colors, so which end was the newer one, and with it the direction of
  every change, rested on color alone. Each mark without a `Symbol` takes
  the first shape no other has: a circle, then a diamond, a square, two
  triangles and an x. `Dumbbell.Symbol` picks one, and `"circle"` on every
  mark brings the plan's drawing back. The dots' radius is 5, not 4, for the
  shapes to be read.
* **Equal and near dots stand side by side.** On one another, only the last
  would show, and a tie would read as a missing value.
* **The links are in a group of their own**, outside every series and
  transparent to the pointer, so a click on one names the category. Both
  checkers take a link outside the series groups as the sign of a dumbbell
  chart, and then hold its dots to their ids (`-d-`, §4.1): plain dots,
  whose ids are the server's own, look the same otherwise.
* **The neutral level keeps its slot in the entries**, `[1, 2, 5, 3, 4]`,
  where §7.3 has 0. W5 superseded the reason: the client finds a slot's
  group and copies `hp-neutral` to the tooltip's key, so the key is in the
  neutral ink and not misleading. Slot 0 would take the key away.
* **The fixture does not check that the domain is symmetric**, as §7.3 has
  it: the assertions read `data-hp-y` by the number pattern of §1.1 only, and
  the Node example's selectors take no value with a space. spec.md has it as
  a SHOULD, and `TestDivergingDomain` checks it in Go.
* **The neutral bar has square ends**, as neither is an outer one.
* **`Chart.Horizontal`** draws dumbbells and diverging bars, whose usual
  form it is. A slope chart, or any `Line`, on its side is an error, as W6
  has it: its lines would run down the page.
* **`Y.Log`** works for dumbbells, whose dots are positions, and is an error
  for diverging bars, as for all lengths.
* **`EndLabels` over anything but categories is an error.** A time axis has
  direct labels at one end.
* **The end labels stay inside the plot**, and the categories move in, up to
  a third of the plot on each side; past that a name is cut before its
  value. The plan did not say where the room comes from. A side with a
  leader leaves 14 px more for it. In a plot too low for all its labels they
  share the height and may touch, as "never dropped" and "never overlap"
  cannot both hold there.
* **The leaders come after all the labels**, so that a morph, which matches
  them by position, never turns one into the other.
* **A line with one valid point** has one label, and "lacks a value" in the
  description; it is counted in neither "rose" nor "fell".
* **The descriptions** count the categories that lack a value, and name every
  series when a dumbbell chart has more than two. They say "Horizontal" for
  charts on their side, as W6's do.
* **A tick label of a diverging chart carries no sign** is a MUST in spec.md
  (§3.3): "−40%" would say that a share is below zero. `data-hp-y` keeps
  the signed domain, and so do `RuleY`, `SpanY` and `Y.Domain`; the
  description puts them left or right of the center line.
* **Shares that do not add up to 100** are drawn as they are. Nothing scales
  them, and nothing warns.
* **Author classes** (`Class`) on both marks, as on every series since v0.4.0.
* **Both checkers skip a table's first heading** when they look for the
  series' columns. The fuzz test found that a chart whose x label is spelled
  as a series with a part column was reported as out of order.
* **The client and the stylesheet needed nothing.**

**Left open**: Firefox and WebKit (the ports are done, 2026-12-24). A
`RuleY` label at the right end
of a slope chart may meet the labels there.

**For later waves**: `checkGroup` holds marks to one set of categories,
`yTickFormat` labels an axis by magnitude, and `spreadLabels` moves any
column of labels apart.

## 22. What W15 changed

W15's PR A (Go, the fixture, both validators, the recipe and the documents)
was built on 2026-12-24 on W11. [DESIGN.md](../DESIGN.md) ("Small multiples")
holds what was built; where §7.4 above differs, it is superseded. No wire,
client or stylesheet change, as planned. The differences and the choices the
plan left open, all for the maintainer to confirm:

* **Axes are shared by role.** `ShareX` shares a `Horizontal` chart's
  categories, which run down its left, and `ShareY` its values. A figure may
  mix upright and turned charts.
* **Element charts share what they have of an axis**, where §7.4 has only
  "use ShareNone" for pies and gauges. A heatmap's columns are X and its rows
  and thresholds Y; a radar's spokes X and its rings' scale Y; units share
  their rows as X and `Per` as Y; a funnel shares its stages. Pies, treemaps
  and gauges have no axis, so any `Share` does for them. All of them take
  part in the colors, a pie's slices and a treemap's groups by name.
* **A fixed domain is an extent like any other.** When the charts' fixed
  domains hold everything, their union is used unrounded, so that one chart
  with `Domain: {0, 100}` can set the scale for all.
* **A shared axis that is log in one chart and linear in another is an
  error**, as are x values of two kinds. A chart with no x values yet draws
  the others' axis.
* **Two names pinned to one slot are an error** beside one name pinned to
  two: two series would look the same across the panels.
* **A `Dumbbell`'s name keeps its shape** as it keeps its color: the shapes
  go by place in a chart, so a panel without one of three series would have
  drawn the next in its shape.
* **More than eight names** is `ErrTooManySeries` with its own text. The
  usual cause is a name that carries the panel ("CPU, EU"), so the message
  says to name a series for what it measures.
* **Categories merge**; they are not appended. Where the charts' orders
  agree, the list keeps them all; where they contradict each other, the
  earlier chart wins. The steps of waterfalls and funnels may not be
  reordered, so there it is an error.
* **`Axis.Categories` drops rows, too.** A value in an unlisted category has
  no mark, no row in the metadata or the table, and no say in the y domain.
  Over `Times` or `Floats` it is an error.
* **`Bubble.Max` is shared** unless the share is `ShareNone`: a bubble's area
  is a scale as well.
* **`MinMargins` goes to 16383 px a side.** Two that do not fit shrink in
  proportion rather than fail, as a live page's width can be anything. The
  round charts stay round.
* **Plots line up by kind.** A pie's plot and a line chart's have different
  reasons for their margins, so pies line up with pies. Charts of unequal
  sizes get equal margins, but for pies, gauges and radars: their plots have
  no edge to read along, so those line up only with charts of their size, in
  the largest box that all of them have room for.
* **What nothing shares stays.** One chart, the only one on axes, and the
  only one of its kind (and size, for a round one) keep their own scales and
  margins.
* **A chart without marks beside diverging bars** has their ticks without a
  sign. It cannot know that by itself, so `Align` notes it on the axis, as it
  does the kind of the x values.
* **`same` compares every match in every panel**, passes over a panel without
  one and needs two with one. Panels are the documents `panel-1`, `panel-2`
  and so on; the tables are `in: "table"` with that `frame`.
* **The recipe polls the whole figure** (the plan's first way), with one
  `hx-ptag`. Its page has class names of its own: `hp-multiples`,
  `hp-panels` and `hp-legend-list` stay reserved (§3.3). It has four panels
  where the plan's example text has three.
* **No page in the variants and no card in the gallery**: multiples are a way
  to lay charts out, not a chart type, and the gallery draws one chart per
  card.

**Left open** (the ports are done, 2026-12-24):
Firefox and WebKit; Shift+Arrow between panels, later client work. Slope
panels have one plot, but end labels of different widths put their categories
at different places in it.
