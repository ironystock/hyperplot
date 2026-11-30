---
status: accepted
date: 2026-11-29
decision-makers: hyperplot maintainers
---

# New chart types: one element hover mode, values with parts, spec 1

## Context and Problem Statement

hyperplot v0.2.0 draws lines, areas, vertical bars on category bands, dots
and horizontal reference lines. The request relayed to this design work
(2026-11-29) asked for the "rudimentary" chart types it lacks: pie and
donut, candlestick, heatmap, treemap, radar, waterfall, bubble, box plot,
gauge, comparison, funnel and pictorial charts (scatterplots exist and
stay as they are). The workflow brief that commissioned the design widened
this with horizontal bars, histograms and bars on a time or numeric axis,
a log scale, vertical rules and shaded ranges, bullet, dumbbell and slope,
diverging bars and small multiples, and described the wider scope as
approved by the maintainer. The maintainer approved the direction on
2026-11-29, in a comment on PR #9 that also settled the plan's main open
questions (new-marks.md §11); the revision that accepted this record
lists the full scope, the widened items included, and its merge confirms
it. The plan builds the requested charts first. Every new type is to be drawn by all three
reference servers (Go, Python, Node) and pinned by conformance fixtures.

The wire spec ([spec.md](../../spec/spec.md), version 1) knows three hover
modes, all keyed along x: `x` (the nearest x), `band` (the vertical band
under the pointer) and `xy` (the nearest point within 12 px). None can hit
a slice, a tile, a grid cell, a spoke or a horizontal row. Rows carry one
value per series, and both validators enforce that count, so a box's five
numbers or a candle's four have nowhere to go. The client has about 2.1 KB
minified and 907 bytes gzipped of headroom in its core budget, the tween
companion 10 bytes gzipped.

Five drafts proposed designs: three hover models (minimal, a11y, live) and
three chart families (cartesian, comparison, shape, the last with a fourth
hover model of its own). Three reviews (wire, accessibility,
implementation) then read the synthesis. The detailed judgement, the
reconciled names, the build plan and what each review changed are in
[docs/design/new-marks.md](../design/new-marks.md).

## Decision Drivers

* A version-1 client must never misread a new chart (spec §2.3): it may
  only fall back to less.
* Server-rendered, deterministic SVG; standard library only in Go, Python
  and Node; no `style=""` or inline script; all text escaped.
* Accessible without the client: a table equivalent, a native `<title>`
  on what a pointer can read, keyboard reading through the status region.
* Colours from the fixed 8-slot palette through classes, never by hue
  alone, never status colours, and never more than 3 colours told apart by
  colour alone.
* The client's size budget, with no new script tag an author can forget.
* Implementable from the spec alone, in three languages, with fixtures
  that pin it.
* A live chart never fails because of its data.

## Considered Options

**Hover model for charts the existing modes cannot hit**

1. **One new mode, `el`, with browser hit testing**: targets carry
   `data-hp-i`, the client asks `elementsFromPoint` for the topmost target
   (looking past labels and other marks), and the JSON carries one anchor
   per row. Horizontal charts use the same mode with one transparent row
   band per category.
2. Geometric hit shapes (rectangles and annular sectors) in the JSON,
   tested by arithmetic in the client (family:shape).
3. Option 1 split into core hooks and an opt-in `hx-plot-shapes.js`
   companion (a11y).
4. A mode per family: `yband` for horizontal charts (with new `value` and
   y `band` kinds), an element mode for the rest (cartesian with an
   element draft).

**Readings with several numbers** (box, candle, waterfall, bullet, …)

5. **Parts**: labelled numbers joined by `"; "` inside the series' one
   value string, with a table column each.
6. Detail entries: extra slot-0 entries after the series entries.
7. A new row structure with one entry per number.

**Spec version**

8. **Keep spec 1**: every wire change is one a version-1 client ignores.
9. Bump to spec 2.

## Decision Outcome

Chosen: **options 1, 5 and 8.**

* **Mode `el`.** One new hover mode for pie and donut, gauge, treemap,
  radar, heatmap and unit charts, and for every horizontal chart
  (horizontal bars, boxes and dot plots, funnel, and the horizontal forms
  of bullet, dumbbell and diverging bars) through row-band targets. The
  base is the minimal draft: exact for any shape a server draws, the least
  work for a server, and the smallest complete client by every draft's
  figures. Its own figure (+778 bytes minified, +336 gzipped) and its test
  against the unmodified 0.2.0 core are reported only: the prototype is
  not in the repository, so a spike rebuilds, commits and measures it
  before the mode lands. Grafted onto it: anchors per row and a
  nearest-anchor fallback (a11y, live); a surface halo under the outline,
  always in the core, a contrast test against every slot, the native
  `<title>` as a MUST on every target with exact text, and table-first
  designs including a matrix table for grids (a11y); a second key `ky`,
  sent as `hp-y`, for heatmap cells and treemap leaves (live, shape); a
  pointer-placed tooltip for mouse and pen, anchored for touch and
  keyboard, and a re-hit after transitions (live).
* **Bubble** stays in mode `xy` with no new field in this plan (a radius
  field and a radius-aware hit are later, additive work); histograms and
  candles on time axes use mode `x`; waterfall, box, bullet, dumbbell and
  diverging bars use mode `band`. One ordered mode rule decides.
* **Parts** carry every multi-number reading, including a pie's share, a
  bullet's target and range, a dumbbell's change (on its second series),
  a funnel's conversion and a gauge's scale. They keep one entry per
  series, so the row rule and the client are untouched. A missing part is
  left out; a value with no parts is `"–"`; labels are the server's words.
* **One mark, one series.** Every new mark except the pie is one series,
  as every existing mark is: several `Dumbbell` marks make a dumbbell
  chart, one `Diverging` mark per level a Likert chart, one `Treemap` mark
  per group a grouped treemap. A pie draws one series group per slice, so
  spec §1 gains a definition of **series** and §3.3 and §4.1 say "one per
  series" instead of "one per data mark"; no existing id changes.
* **Data values never cause an error.** Values that cannot be drawn
  (negative sizes, inconsistent candles, log values at or below zero) are
  missing and counted in the description; errors stay for structure.
* **Arcs do not animate.** A server should not put `hp-anim` on a chart
  whose arcs change, so pies and gauges snap; an arc spike is later work.
* **Everything lands in the core client**, about +1,434 bytes minified
  and +588 gzipped, leaving about 319 gzipped. Gate G1 measured mode
  `el` (W5) at +1,174 / +463, 8,260 bytes gzipped; the W9 and W10 parts
  are estimated. It sits behind a gate set from what must still fit: if the core passes 8,429 bytes gzipped when
  mode `el` lands, the grid keys, the edge re-announcement and the re-hit
  move to an opt-in companion behind a core hook (DESIGN.md's overflow
  rule). The halo never moves: without it the outline is under 3:1 against
  most dark slots. Neither companion changes.
* **Simpler APIs where the first design over-built**: a slope chart is `Line`s
  with `EndLabels`, and small multiples are an `Align` helper plus a
  recipe, each still with a fixture and Python and Node work.
* **Delivery** in sixteen waves: a Go refactor (W0) and a Python and
  Node restructure (W1) that runs in parallel, then the requested charts
  (W2 to W11: waterfall, box and candle, bubble, mode `el` with the pie,
  horizontal charts and funnel, bullet and gauge, radar and units,
  treemap, heatmap, dumbbell, slope and diverging), then the widened items
  (W12 to W15: log scale, annotations, bins, small multiples). Each wave
  is two PRs: Go with the spec text, fixture, validators and client, then
  Python and Node straight after, with no release in between. One spike
  (real hit testing) gates mode `el`. The plan sums to about 72
  engineer-weeks, about 60 of them for the requested charts.

### Spec version

**Spec 1 is kept.** Under §2.3, additions a version-1 client can ignore
keep version 1, and each change here is one:

| Change | What a version-1 client does |
|---|---|
| mode `el` | the reference 0.2.0 client's `parseTips` returns null for an unknown mode (pinned by the `'unknown mode'` test in `client/hx-plot.test.mjs`): no hover, keys or select; the native titles, made a MUST on every target, and the table remain |
| `el` charts carry no `time`, `linear` or `log` `data-hp-x` | `frameOf` is not ok: no slide, snap or brush, which would misplace their marks |
| `data-hp-y` absent in mode `el`; `log` y kind | no client reads `data-hp-y` |
| `log` x kind | already foreseen by §4.2, which makes clients treat an unknown kind like `band` |
| parts | values are preformatted strings the client shows unchanged; rows keep one entry per series |
| `ky`, `cols` | unknown JSON fields, ignored (§2.2) |
| `hp-y`, select detail `y` | a new parameter and detail field; servers and handlers that do not know them ignore them |
| new classes, ids, `g.hp-annot`, `g.hp-ranges` | unknown markup; the 0.2.0 stylesheet colours `.hp-sN` on any element and degrades the rest to monochrome |
| "one per series" in §3.3 | every existing chart draws one series per data mark, so nothing a version-1 client or server sees changes |
| no `hp-anim` on changing arcs | protects the 0.2.0 stylesheet's `d` transition and the tween companion from arcs |

The guarantee for clients other than the reference rests on two sentences
added to §2.2 as clarifications of spec 1: a client ignores a hover `mode`
it does not know, and a client that uses `data-hp-y` treats an unknown y
kind as no y geometry. §2.2 already says "ignore" for attributes, fields
and parameters but not for an unknown *value* of `mode`; the reference
client already behaves as the sentences say. A third-party client that
instead fell back to another mode would be inert (modes `x` and `band`
find no `xs`) or read the right rows (mode `xy` reads index-aligned `pts`
and `rows`). A §2.3 sentence records why a new mode is additive only while
its charts invite no slide or brush.

What would have bumped the version, and is avoided: a `linear` or `time`
`data-hp-x` on a value axis (a version-1 client would slide and brush it),
a new field on an existing mode that moves its hits (`band` with an axis
field), extra entries in `x` and `band` rows, three-number `pts`, and
`<use>` or `<symbol>` in the moving groups.

### Consequences

* Good, because one hit model covers every shape a server can draw, with
  no geometry duplicated in the JSON and nothing that can disagree with
  the drawing: what the reader sees is what the pointer hits.
* Good, because horizontal charts need no mode of their own, which saves
  the cartesian draft's estimated 150 bytes gzipped of core and one hit
  model to test.
* Good, because every new chart reads without script (native titles,
  tables, descriptions) and with a keyboard, and a version-1 client
  degrades to exactly that.
* Good, because a server that never draws element charts sees no change
  at all, and existing charts keep their bytes (W0 is a refactor with
  byte-identical goldens).
* Good, because the Python and Node ports no longer block Go: each wave's
  port follows in its own PR.
* Bad, because a version-1 client gives element and horizontal charts no
  hover or keyboard reading, only native titles and the table. Pages
  pinned to 0.2.0 get less on those charts.
* Bad, because real hit testing is verified in Chrome only: gate G1
  rebuilt the prototype and its 20 `client/browser/` tests pass in Chrome
  ([g1-findings.md](../design/g1-findings.md)), while Firefox and WebKit
  remain unchecked.
* Bad, because the core's headroom falls to about 319 bytes gzipped;
  W5's figure is measured (169 bytes under the gate), W9's and W10's are
  estimated.
* Bad, because v0.2.0 `hpcheck` and `checkSpec` reject every new chart, and
  both must change, in step, in every wave.
* Bad, because the work is large: about 72 engineer-weeks, half of it in
  the Python and Node ports.
* Bad, because colour measurements may lower the pie's slice cap or
  change slot assignments: W0 added the colour-vision test helper
  (`plot/cvd_test.go`), and it already measures the 8-slice wrap pair
  below the palettes' floor in one theme.
* Neutral, because pies and gauges snap on live updates; a later wave can
  animate them without a wire change.
* Neutral, because bubbles larger than 12 CSS px activate only near their
  centre until the radius field lands; their native titles still read.
* Neutral, because pie charts were a v0 non-goal in DESIGN.md; the
  confirmed scope replaces it, and W5 drops it from DESIGN.md. Dual y-axes
  stay a non-goal, so a radar has one scale for every spoke.

### Confirmation

* Each wave's fixtures in `spec/conformance/`: the Go renderer reproduces
  the reference files byte for byte, Python and Node pass their
  `checks.json` (required through `HPREQUIRE` in the wave's second PR),
  and the client tests run their client expectations.
* W0 changes no golden, conformance reference or fuzz corpus byte, and
  its colour-vision helper reproduces a passing floor for the existing
  palettes.
* The spike commits its prototype and `npm run size` output; `npm run
  size` after W5, W9 and W10 against the ledger, and the W5 gate.
* A test against the unmodified 0.2.0 core shows it ignores an `el` chart
  (no tooltip, keys, select, slide or brush).
* `client/browser/` hit tests on real geometry, and an outline contrast
  test against all 8 slots in both palettes.

## Pros and Cons of the Options

### 1. One `el` mode with browser hit testing

* Good, because it is exact for any shape and needs one attribute and one
  anchor per row from a server.
* Good, because it is the smallest complete design by every draft's own
  figures (none of them measured in this repository).
* Bad, because node tests must stub `elementsFromPoint`; real behaviour
  (touch capture, view transitions, labels over targets) needs a browser.
* Bad, because a re-hit right after a morph sees transition-start
  geometry, which needs one more hit after the transitions.

### 2. Geometric hit shapes in the JSON

* Good, because hits are arithmetic, exact in the spec text and testable
  in node.
* Bad, because every server draws every shape twice, once as SVG and once
  as JSON, with nothing checking they agree.
* Bad, because it covers only rectangles and sectors.
* Neutral on size: about 25 bytes per row, less than option 1 already
  spends per target on its title, index, id and row.

### 3. Core hooks and an `hx-plot-shapes.js` companion

* Good, because it keeps most of the core's headroom.
* Bad, because the hooks cost most of what the split saves, a third script
  tag is an ergonomic cost, and a page that forgets it gets a half-working
  chart that looks like a bug. It remains the fallback behind the size
  gate, for the parts that can move.

### 4. A mode per family (`yband` and an element mode)

* Good, because `yband` hit-tests whole row bands with simple arithmetic.
* Bad, because it needs new `value` and y `band` kinds and two new hit
  models in the core; row-band targets in mode `el` give the same hit area.

### 5. Parts in the value string

* Good, because rows keep one entry per series, so the client, the row
  rule and keyboard announcements are untouched, and two series with
  parts stay apart.
* Bad, because both table checkers need a column mapping (join the part
  cells, compare), which Go and Python must implement identically.

### 6. Detail entries

* Good, because the table check needs no mapping.
* Bad, because a detail belongs to the row, not a series: two box series'
  quartiles cannot be told apart, and every row's length changes, which
  both validators reject today.

### 7. One entry per number

* Bad, because entry positions stop matching series, which a version-1
  consumer may rely on, and the tooltip repeats colour keys.

### 8. Keep spec 1

* Good, because no existing chart, server or client changes, and the
  extension ships the new charts as a minor release.
* Bad, because the guarantee for third-party clients rests on the two
  clarifying sentences.

### 9. Spec 2

* Good, because a per-chart `data-hp="2"` on element charts only would
  protect their geometry from third-party version-1 clients without the
  §2.3 sentence; existing chart types could stay at version 1.
* Bad, because it still needs the §2.2 unknown-mode sentence for hover,
  and it adds a second version to every server, validator and fixture set,
  for changes the 0.2.0 client already ignores safely.

## More Information

* [docs/design/new-marks.md](../design/new-marks.md): the judgement of the
  drafts, the reconciliation ledger, per-chart designs, the proposed spec
  text by section and wave, the byte ledger, the wave plan with its
  effort, the open questions for the maintainer, and the review notes.
* Prior art: Highcharts' accessibility module (keyboard navigation,
  `pointArrayMap` readings, `announceNewData` throttling); Vega-Lite's
  box plot (Tukey whiskers); Observable Plot (area-proportional bubbles);
  Stephen Few, "Bullet Graph Design Specification"; Mike Bostock, "Arc
  Tween" (interpolate angles, not path strings); Machado, Oliveira and
  Fernandes, "A Physiologically-based Model for Simulation of Color Vision
  Deficiency" (2009); Crameri et al., "The misuse of colour in science
  communication" (Nature Communications, 2020) and Datawrapper's guides on
  sequential and diverging scales; Zong et al., "Rich Screen Reader
  Experiences for Accessible Data Visualization" (2022).
