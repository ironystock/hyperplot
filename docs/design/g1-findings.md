# G1 findings: the element hit spike

Status: **done**, gate G1 of ADR 0007's build plan (the plan's §10 row
"G1 element hit spike"). Branch `spike/g1-el-hit` (PR #15, closed
unmerged; commit 39da668), base `main` at f03dd04 (v0.2.0, spec 1). The
prototype and its tests stay on that branch, linked below; only this
record is on `main`. Nothing here changes the wire, spec.md, DESIGN.md,
the stylesheet or any Go output. The figures are folded into the plan,
[new-marks.md](new-marks.md) (its §14 lists what changed), whose section
numbers are used below. Where the verifier's notes at the end correct
the text, the plan uses the corrected figures.

What was built:

* **The prototype**: mode `el` in the core
  [`client/hx-plot.js`](https://github.com/ironystock/hyperplot/blob/39da668591fb1462ebe28f69bb672eeff2bfcd39/client/hx-plot.js), as the plan's §4.1
  and §4.12 describe for W5. It covers targets carrying `data-hp-i`, hit
  through `document.elementsFromPoint` (looking past everything that is not
  a target), and per-row `pts` anchors with a nearest-anchor fallback
  within 12 CSS px (24 for touch). The outline is a copy of the target's
  `d`, or its bounding box grown by 2, over `path.hp-halo`; a row without a
  target gets a ring path at its anchor. A mouse tooltip follows the
  pointer on both axes; touch and keyboard tooltips sit at the anchor. The
  keyboard steps in data order, ArrowUp and ArrowDown step too, and a step
  past either end is not consumed. Select uses the clicked mark's series,
  else the target's group, else the slot rule. The view-transition key keep
  and one re-hit after `duration` complete it. Not in it: `cols`, `ky` and
  the grid keys (W9, W10). Existing modes are unchanged: the 176 node tests
  and the whole browser suite pass (§4).
* **One experimental extra**: `hyperplot.titleAside`, off by default. It
  moves the active target's `<title>` aside, to measure what that costs.
* **Ablation markers**: each measurable item is fenced by `/*<g1:NAME*/ …
  /*g1:NAME>*/`. [`client/g1-size.mjs`](https://github.com/ironystock/hyperplot/blob/39da668591fb1462ebe28f69bb672eeff2bfcd39/client/g1-size.mjs)
  minifies and gzips the core with each item removed, using the same
  terser 5.36.0 arguments and gzip level as `build.mjs`.
* **The Chrome tests**:
  [`client/browser/g1-el-hit.browser.mjs`](https://github.com/ironystock/hyperplot/blob/39da668591fb1462ebe28f69bb672eeff2bfcd39/client/browser/g1-el-hit.browser.mjs),
  with 20 tests on charts the test generates (pie and donut, hit-only
  wedges, a clipped tile, row bands, heatmaps, a treemap, a 2,000-bar
  baseline). Each test prints its measurements as a `# G1 …` TAP
  diagnostic.

Reproduce: `cd client && npm ci && npm run size && node g1-size.mjs`, then
`node --test --test-concurrency=1 browser/g1-el-hit.browser.mjs`. Chrome
here was the installed stable Chrome 158.0.8127.37, headless through
playwright-core 1.65.1, at 1280 × 900 with deviceScaleFactor 1, on
Windows 11. Frame times (§2.8) are from 3 full runs. The swap and
view-transition timings (§2.6, §2.7) are from one run each and vary by
some tens of ms.

## 1. Verdict per question

| # | Question | Result |
|---|---|---|
| 1 | Labels drawn over targets: does `pointer-events="none"` on `g.hp-labels` let the target be found? | **pass**, and the client finds the target without it too (§2.1) |
| 2 | `fill="none" pointer-events="all"` targets | **pass**; the control without `pointer-events` is not hit, so the MUST is needed (§2.2) |
| 3 | Hits clipped by the plot clip path | **pass**: the clipped part is not hit (§2.3) |
| 4 | Nearest-anchor fallback, 12 px mouse, 24 px touch | **pass**, with a gap: a target-less row anchored on another target is unreachable by pointer (§2.4) |
| 5 | Sideways touch scrub under implicit capture | **pass** (§2.5) |
| 6 | Vertical drag that pans the page | **pass** (§2.5) |
| 7 | Swap under a resting pointer: does the active target survive a morph? | **pass** (snap and polls); with `hp-anim` the row is stale until the re-hit, which works (§2.6) |
| 8 | View-transition swap | **pass**, but the plan's key keep is not needed: the re-hit at the morph sees the live new DOM and finds the right row (§2.7) |
| 9 | Frame time at the heatmap cap (2,000) and treemap cap (500) | **pass**: render median 0.52 to 0.54 ms and 0.24 to 0.30 ms (§2.8) |
| 10 | Native `<title>` beside the client tooltip, and moved aside | **not verifiable by automation** (it is browser UI). Moving aside works and costs no measurable time; **not recommended** (§2.9) |
| 11 | Size of mode `el` in the core | **measured**: +1,174 / +463 for W5's scope, **8,260 gz**, under the 8,429 gate (§3) |
| – | Keyboard, select, outline and halo (not asked, checked anyway) | **pass** (§2.10) |
| – | Found: a pointer-placed tooltip traps fast diagonal moves | **design issue** for §4.1.3 (§2.11) |

## 2. Hit testing in Chrome, measured

### 2.1 Labels over targets

At the centre of the label over a pie's first slice:

| `g.hp-labels` | `elementFromPoint` (whose native title shows) | `elementsFromPoint` in the chart | client's row |
|---|---|---|---|
| `pointer-events="none"` | the slice (`path#0`) | slice, svg | North |
| none | the label (`text.hp-label`) | label, slice, svg | North |

The client finds the slice either way, because it looks past non-targets.
`pointer-events="none"` matters only for the native title, which is what a
v1 client shows, and for `event.target`. The §4.1.2 rule is confirmed as
written.

### 2.2 Hit-only targets

| Target | Hit? |
|---|---|
| `fill="none" pointer-events="all"` | yes (row W0) |
| `fill="none"`, no `pointer-events` (control; its anchor 53 px away) | **no**: not in `elementsFromPoint` at all |
| `fill="currentColor" fill-opacity="0"` | yes: a zero opacity fill still counts as painted |
| a visible mark (`path.hp-area` in a series group) drawn over a hit-only target | the mark is topmost and keeps its own native title; the client looks past it to the target (W0) |

The static rule of §4.1.2 (`fill="none"`, `hp-hit` and `hp-nodata` need
`pointer-events="all"`) is necessary and sufficient. `fill-opacity="0"`
needs nothing.

### 2.3 Clip path

A tile running past the plot's clip rectangle (x 300 to 400 of a 420-wide
chart), probed 100 px from its anchor: `elementsFromPoint` leaves the
target out, and nothing is active. Inside the clip, the same tile is hit.
Only the anchor fallback could activate a clipped part. That is one more
reason for §4.1.1's "anchors inside `data-hp-plot`", and they must also be
inside the clip.

### 2.4 The anchor fallback, and rows without a target

| Probe | Result |
|---|---|
| mouse 10 px from a target-less row's anchor in empty space | row W3 |
| mouse 18 px from it | nothing |
| touch tap 18 px from it (CDP touch emulation) | row W3 (24 px radius) |
| outline of that row | `M228,175a7,7 0 1 0 14,0a7,7 0 1 0-14,0`, the ring as a path over the halo |
| mouse exactly at a **0% pie slice's** anchor (mid-angle, mid-radius, as §4.1.1 says) | **South**, the neighbouring slice |

**Gap.** The fallback runs only when no target is under the pointer. An
anchor that lies on another target is therefore unreachable by pointer. A
0% slice's mid-angle sits on the boundary of its neighbours, and a treemap
leaf too small to draw sits inside its group's tiles. Keyboard and table
still reach these rows (keyboard checked in §2.10).

Plan change, §4.1.1: either say that such rows are reached by keyboard and
table only, or anchor a target-less row off every target. For a 0% slice
that is its angle at the outer radius plus 8, still inside
`data-hp-plot`. I'd take the second: it costs nothing in the client.

### 2.5 Touch: sideways scrub and vertical pan

The kept tests drive touch with CDP `Input.dispatchTouchEvent` under
`Emulation.setTouchEmulationEnabled`. That reaches the compositor:
pointer events arrive with `pointerType` `touch`, and a vertical drag
scrolls the page. A throwaway probe, not kept, found the same without
touch emulation. It also found that `Input.synthesizeScrollGesture` with
`gestureSourceType: "touch"` did **not** scroll the page in headless
Chrome, so W5's tests should use `dispatchTouchEvent`.
The main thread sees the scroll only some time after the touch ends: read
`scrollY` after about 400 ms.

* **Sideways scrub** along one grid row of a 12 × 4 heatmap (24 px cells),
  11 moves of 24 px. All 11 `pointermove`s were targeted at the pressed
  cell (`hm:path#12`), which is implicit capture. The tooltip followed the
  finger through all 12 cells (C0 R1 to C11 R1). There was no
  `pointercancel` and no scroll (`touch-action: pan-y pinch-zoom`).
  `elementsFromPoint`, not `event.target`, is what makes a scrub work.
* **Vertical drag** over row bands, 10 moves of 18 px upward. The press
  showed Row 4. `pointercancel` came at the first move (events: down,
  move, cancel), the page scrolled 204 px, and the tooltip was hidden.

### 2.6 Swaps under a resting pointer

The test used two tiles, split at x 160 in frame A and x 260 in frame B.
The pointer rests at x 200 (tile B, then tile A), and the swap is an
`innerMorph`. Targets carry ids (`tl-e-a`), and idiomorph kept the same
element across every swap.

* **No `hp-anim` (snap)**: the morph happens 43 ms after the trigger. On
  that same frame the client shows Tile A with the outline on A's new
  geometry. The re-hit in `beforeSettle` sees the new geometry, and no
  frame is without the outline.
* **`hp-anim` (CSS `d` transition, 350 ms)**: the morph happens at 31 ms.
  * **Hit testing follows the animated geometry.** `elementsFromPoint`
    switched from tile B to tile A at 126 ms, when the transition moved A
    under the pointer.
  * **The client's row is stale.** It still showed Tile B until the re-hit
    at **383 ms** (swap + `duration`), which then found Tile A. So the
    re-hit after `duration` is needed, and it works.
  * **The outline copies the final `d` attribute.** From the morph on it
    drew tile B's end shape (x 260 to 300), not the animating tile and not
    under the pointer. For about 350 ms the outline and the tile disagree.
    This is consistent with §4.1.3's "they move at once", but it is
    visible.

  Plan change, §4.1.3: state that the outline shows the target's final
  shape during a transition. The re-hit could run at `duration` plus one
  frame, since a transition starts at the next style recalculation. Here
  the 350 ms timer landed after the transition had visibly ended.
* **Polls**: a pie polled every 300 ms with `innerMorph` and the pointer
  resting on a slice. Over 217 frames and 5 swaps, `path.hp-focus` and
  `path.hp-halo` were never hidden, and the slice element survived every
  morph.

### 2.7 View transition

The same two tiles, swapped with `innerMorph transition:true`, and the
prototype as written (pointer rows kept by key while `vt` is set):

| Time | Event | What `elementsFromPoint` returns at the pointer, sampled per frame | Client |
|---|---|---|---|
| 14 ms | `htmx:before:viewTransition` | `html`, then the old tile | Tile B |
| 27 to 278 ms | transition running | **only `html`** (the `::view-transition` pseudo-elements on the root take hit testing) | Tile B kept by key; outline drawn on the new frame's tile B |
| 278 ms | `htmx:after:viewTransition` | | |
| 279 ms | `htmx:after:swap` (refresh, re-hit) | the new tile A | **Tile A** |

**The same test without the keep.** The `g1:vt` fence was removed for one
run, then restored. The re-hit in `beforeSettle` runs inside the
transition's update callback. There `elementsFromPoint` hit-tests the
**live, new DOM**, and found **Tile A** at once (142 ms, with the
transition running from 16 to 399 ms). The tooltip and outline stayed
drawn, on the right row. Only samples taken from frames during the
transition see `html` alone. The client renders a pointer row on such a
frame only from the re-hit timer, since pointer events during the
transition target the snapshot and `point()` already leaves the state
alone while `vt` is set.

The keep therefore makes the reading worse: it holds the old row until the
transition ends. It does not prevent a hide. Plan change, §4.1.3: drop the
`keepIndex` keep for the swap. Instead, skip the re-hit timer while `vt`
is set, or let it re-hit after the transition. The keep costs +7 / −1
bytes, so the byte figures do not move. htmx 4.0.2 runs `htmx:after:swap`
after the transition has finished, so that re-hit is right in either
version. Both runs drew the tooltip and outline on every frame. These are
single runs; the times vary from run to run.

### 2.8 Frame time at the caps

The isolated test pages are cross-origin isolated (COOP and COEP), which
gives 5 µs timers. Each run takes 400 seeded random points over the plot.
"render" is the client's whole `render()`: the hit, outline, tooltip fill
and placement, including the forced layout. "mouse" is the client's own
pointermove frame callback under 120 real mouse moves across the chart.
The ranges are over 3 full runs of the file; figures are in ms.

| Chart | `elementsFromPoint` median / p95 | render median / p95 | mouse frame median / p95 / max |
|---|---|---|---|
| heatmap cap, 2,000 cells in one group | 0.155–0.16 / 0.185–0.19 | 0.515–0.54 / 0.675–0.805 | 0.425–0.66 / 0.57–1.155 / 2.6 |
| treemap cap, 500 leaves in 25 groups | 0.03–0.045 / 0.05 | 0.24–0.295 / 0.32–0.38 | 0.235–0.375 / 0.41–0.585 / 2.3 |
| baseline: mode `band`, 2,000 bars (arithmetic hit) | 0.06–0.11 / 0.105–0.135 | 0.12–0.21 / 0.205–0.345 | 0.425–0.435 / 0.61–0.715 / 2.5 |

* **The caps hold for hover.** At the heatmap cap, a hover frame costs
  about 0.5 ms, 3% of a 16.7 ms frame. The worst frame seen was 2.6 ms
  (4.9 ms in an earlier exploratory run).
* **Hit testing is linear in the targets under one parent.** 2,000 cells
  cost about 0.16 ms, while 500 leaves in 25 groups cost about 0.04 ms.
* **Under 4× CPU throttling** (CDP `setCPUThrottlingRate`), the mean
  render was 2.3 to 3.3 ms at the heatmap cap and 1.2 to 1.4 ms at the
  treemap cap. Per-call percentiles there are bimodal (the throttle pauses
  the thread), so only means are given. The band baseline's mean was 1.2
  to 1.4 ms.
* **The `tipsOf` check costs nothing.** Comparing the payload text on an
  unchanged payload took at most 5 µs at 2,000 rows.
* **`render` is about 3.5× the band baseline** at the same count. Per
  render, mode `el` does the hit (about 0.16 ms here), one
  `[data-hp-i="N"]` lookup in `outline`, and two `own()` class lookups
  (`.hp-halo`, `.hp-focus`) that also scan past every mark. The split
  between them was not measured. W5 could hand the element the hit found
  to the outline, and keep references to its two paths, instead of
  searching for them again.

### 2.9 Native titles beside the client tooltip

* **Not verifiable by automation.** The browser's own tooltip for an SVG
  `<title>` is browser or OS UI: headless Chrome has none, and screenshots
  do not include it. Whether it appears beside the client's tooltip, and
  whether removing the title hides one already shown, needs a manual check
  in headed Chrome (and the other engines). This question is open, not
  passed.
* **What the markup pays.** At the heatmap cap, the cells' `<title>`
  elements are 60,900 of the chart's 679,424 bytes (9%).
* **Moving the title aside works.** The active target's title is removed
  and put back when the row changes or the tooltip hides; titles read
  `0111` while slice 0 is active, then `1011`, then `1111`. A morph adds
  the server's title back on every swap, and the client removes it again
  in `beforeSettle`, before paint: over 5 polls and 217 frames, the active
  slice never showed its title. It costs **+233 / +96 bytes**, and no
  measurable render time (median 0.52 to 0.53 ms with it, 0.515 to
  0.54 ms without, at the heatmap cap, over the same 3 runs).
* **Accessibility tree.** Chrome exposes every titled target as a
  `graphics-symbol` node named by its title, even under the root's
  `role="img"`. Both test pies' 4 drawn slices appeared; while a title was
  aside there were 7 instead of 8. So moving a title aside renames a node
  that a screen reader can reach while the pointer is on it. Today's bar
  titles presumably show up the same way (same mechanism, not measured
  here).

**Recommendation:** don't move titles aside. Keep §4.5's position that a
native tooltip beside the client's is accepted. Its 96 gz bytes are more
than half of the 169 left under the W5 gate (and about a fifth of the 444
left under the 8,704 budget). The visual benefit is unverified, and the
change touches the accessibility tree. W5's accessibility work should look
at the `graphics-symbol` exposure of titled targets, for bars too.

### 2.10 Keyboard, select, outline and halo

* **Keyboard.**
  * Focus and ArrowRight, ArrowDown, ArrowRight, ArrowDown, ArrowRight
    announce `North: Share 40%`, `East: Share 25%`, `Zero: Share 0%`,
    `South: Share 20%`, `West: Share 15%` (data order; ArrowDown steps
    too).
  * ArrowRight past the last row and ArrowLeft before the first are not
    consumed (`defaultPrevented` false); ArrowUp mid-way is.
  * The 0% row (no target) gets the ring at its anchor, and Enter on it
    selects `{chart: "pa", x: "Zero", series: "Zero", index: 2}` (the slot
    rule).
* **Select by pointer.**
  * A hit-only target outside every series group: `series: ""`.
  * A visible mark in a group, clicked over a hit-only target:
    `series: "Score"`.
  * A target-less row reached by the fallback: `series: "Score"` (slot
    rule).
  * A pie slice: `series: "East"`.
  * One select per click.
* **Outline.** `path.hp-focus` has the same `d` as the slice, and its
  `vector-effect` is `non-scaling-stroke`. `path.hp-halo` is under it
  (it is created first in `g.hp-hover`), and both hide together.
* **Halo colour.**
  * The prototype writes the presentation fallback `stroke="#fff"`. The
    spike's page stylesheet adds `.hp .hp-halo{stroke:var(--hp-surface)}`;
    computed, it is white on the light theme.
  * Chrome resolves `var()` in a presentation attribute:
    `stroke="var(--hp-surface)"` computed to `rgb(255, 255, 255)`. Other
    engines were not checked.
  * For §4.1.8 and §4.11: a W5 client on a 0.2.0 stylesheet draws a white
    halo, wrong on a dark surface. W5 could write
    `stroke="var(--hp-surface,#fff)"` once Firefox and WebKit are checked,
    or accept this and list it in the v1-stylesheet table.

### 2.11 Found: a pointer-placed tooltip traps fast diagonal moves

**What happens.**

* With the mouse tooltip by the pointer on both axes (§4.1.3), the tooltip
  box starts 12 px right of the pointer and 12 px above it. Near the
  chart's top, `placeTooltip` flips it to 12 px below.
* The pointer was moved in 4 frames toward the tooltip's corner. It landed
  **on the tooltip** at 16 and 24 px per frame, in both directions (down
  and right after a flip, up and right in the middle), and not at 8 or
  12 px.
* Once there, `point()` keeps the row (`tip.contains(e.target)` sets
  `cur.on`, the WCAG 1.4.13 hoverable rule) until the pointer leaves the
  tooltip.
* An ordinary mouse at 1,000 px/s moves about 16 px per 60 Hz frame, so
  diagonal scanning hits this.
* The first run of the select test caught it: a 47 px diagonal jump landed
  on the tooltip, and the click selected nothing.

**Plan change, §4.1.3.** In mode `el`, honour "pointer on the tooltip"
only after the pointer rested on its row for 400 ms, as `toward()`
already requires. Or keep the mouse tooltip at the anchor horizontally,
as modes `x` and `band` do, which also saves the +23 / +10 of the
both-axes placement. Either costs a few bytes. Modes `x` and `band` have
the same mechanism along y only; that was not measured.

## 3. Bytes (measured)

`npm run size` (terser 5.36.0, gzip -9), core `hx-plot.js`:

| Build | min | gz | Δ vs main |
|---|---|---|---|
| main (f03dd04) | 18,318 | 7,797 | |
| G1 prototype as on the branch, with the experimental title move-aside | 19,725 | 8,356 | +1,407 / +559 |
| **G1 prototype in W5's scope** (title move-aside removed) | **19,492** | **8,260** | **+1,174 / +463** |
| all fenced items removed | 19,078 | 8,104 | +760 / +307 |

The base, with no fenced items, covers: parse; the element hit; the
outline as a copied `d` or grown box; select by the target's group; index
keys; and the `el` checks in `render`. The `follow` fence removes the
whole both-axes placement, so the base places the tooltip as mode `xy`
does. Each item's marginal cost is the full build minus the full
build without that item. Gzip deltas depend on the rest of the file, so
they do not sum.

| Item (plan §4.12 row) | marked as | marginal min / gz |
|---|---|---|
| anchor fallback + ring path + slot rule for rows without a target | `fallback` | +104 / +52 |
| halo (`own()`, copied `d`, `MARK`, history-cache save) | `halo` | +119 / +31 |
| ArrowUp/ArrowDown, ends not consumed | `keys` | +89 / +36 |
| re-hit after `duration` (movable) | `rehit` | +72 / +23 |
| mouse tooltip by the pointer on both axes; touch at the anchor | `follow` | +23 / +10 |
| view-transition keep | `vt` | +7 / −1 |
| title move-aside (experimental, not proposed) | `title` | +233 / +96 |

Against the plan's estimates for W5:

| | estimated | measured (W5 scope) |
|---|---|---|
| mode `el` base | +650 / +280 | +760 / +307 (base with no items) |
| W5 grafts | +330 / +160 | `fallback`, `halo`, `keys`, `follow`, `vt`: marginal sum +342 / +128 (gz order-dependent) |
| re-hit | +50 / +25 | +72 / +23 |
| **W5 total** | **+1,030 / +465** | **+1,174 / +463** |
| expected after W5 | about 8,262 gz | **8,260 gz**, 19,492 min |

**Gate (§4.12).** W5 passes at 8,429 gz or less. The spike measures 8,260,
which leaves **169** bytes gzipped for what the production W5 adds beyond
it, and about 990 minified under 20,480. Candidates for that 169:

* comments and test-only hooks: none count, since they are stripped or
  live in `fakedom`;
* reusing the hit element: saves bytes;
* the tooltip-trap fix of §2.11: a few bytes;
* robustness the spike skipped: a target with a transform (`getBBox` is
  local), an anchor with no finite coordinates.

The plan's W9 and W10 rows (+45, +80) stay estimates; after them the core
would be about 8,385, with 319 bytes gzipped left of the 8,704 budget.
**Keep the gate at 8,429.** The movable re-hit is only 23 gz, so moving it
behind a companion hook would save almost nothing; the grid keys are the
only movable part worth a companion if W10 measures over.

## 4. The existing suites with the prototype in

* `make client`: 176 tests, 176 pass (unchanged count; the prototype adds
  no node test).
* `go test ./client ./docs`: pass.
* `make browser` (the whole `client/browser/` suite, which now includes
  `g1-el-hit.browser.mjs`): 95 tests; 94 pass, and 1 is skipped by design
  (`screenshots of one update`, which needs `HP_SHOTS`); none fail. The
  dashboard, the examples, slides, brushes, tweens, tables and htmx edge
  cases all behave as on main.

## 5. What the plan should change

1. **§4.12**: replace the estimated W5 rows with §3's measured figures.
   W5 measures +1,174 / +463, 8,260 gz and 19,492 min. Keep the 8,429
   gate. Note that the companion fallback matters only for the W10 grid
   keys.
2. **§4.1.1**: a row without a target is reachable by pointer only where
   no target lies. Anchor such rows off every target (a 0% slice: its
   angle at the outer radius plus 8, inside `data-hp-plot`), or say that
   keyboard and table reach them (§2.4).
3. **§4.1.3**:
   * fix the tooltip trap (§2.11);
   * say that the outline shows the target's final shape during a CSS
     transition (§2.6);
   * run the re-hit at `duration` plus one frame (§2.6);
   * drop the view-transition key keep for the swap. The re-hit inside
     the update callback sees the new DOM and is right. Only frames
     during the transition see `html` alone, so skip the re-hit timer
     while `vt` is set (§2.7);
   * have W5 hand the hit element and its own paths to `outline` (§2.8).
4. **§4.1.2**: confirmed as written. `fill="none"` without
   `pointer-events="all"` is not hit, `fill-opacity="0"` is, and the clip
   path removes clipped parts, so anchors must lie inside the clip too
   (§2.2, §2.3).
5. **§4.5**: drop "moving a title aside … is an option G1 measures".
   Measured: it works and is free at run time, but costs 96 gz bytes,
   renames an accessibility node while active (titled targets are
   `graphics-symbol` nodes in Chrome), and its visual benefit cannot be
   tested automatically. Not recommended. Add a manual check of native
   tooltips to W5's browser checklist (§2.9).
6. **§4.11 and §4.1.8**: the halo needs `.hp .hp-halo{stroke:var(--hp-surface)}`
   in `Theme.CSS`. A 0.2.0 stylesheet leaves the presentation colour, so
   either write `stroke="var(--hp-surface,#fff)"` (Chrome resolves `var()`
   in presentation attributes; check Firefox and WebKit) or list the
   white-on-dark halo in the v1-stylesheet row (§2.10).
7. **§4.12, browser tests**: drive touch with CDP `Input.dispatchTouchEvent`
   and touch emulation, not `Input.synthesizeScrollGesture`, and read
   `scrollY` about 400 ms after the gesture (§2.5).
8. **§4.13, caps**: 2,000 heatmap cells and 500 treemap leaves are fine
   for hover: about 0.5 ms and 0.3 ms a frame (§2.8). Render time and size
   on the server side remain W9's and W10's to measure.
9. **§12, risk 1**: real hit testing is now verified in Chrome only
   (158, headless, Windows). Firefox and WebKit are unverified, as for
   the slide.

Not covered by this spike:

* Firefox and WebKit;
* forced colours;
* the outline's contrast against all 8 slots;
* the history-cache save with the halo (the code path is in; no browser
  test);
* targets inside transformed groups;
* the native tooltip's appearance.

## Verifier notes (independent re-run, 2026-11-30)

An independent verifier re-ran the size ledger and the browser file
(logs `D:/tmp/hyperplot/logs/g1-verify*`, not committed). The sizes
reproduce exactly (19,725 / 8,356 with the title experiment; 19,492 /
8,260 for the W5 scope), the file passed 20 of 20 twice, and `make
browser` passed with it (94 pass, 1 skipped). Corrections to the text
above, which the plan must use instead:

* **Frame time is script only.** §2.8's per-frame figures leave out
  paint, prepaint, layerize and commit, which a trace (CDP Tracing,
  devtools.timeline) puts at about twice the script. Whole frames:
  heatmap at 2,000 cells about 1.4 to 2.0 ms, a 2,000-bar band chart
  (today's mode) about 1.3 to 1.5 ms, treemap at 500 leaves about
  0.7 ms; under 4x throttling about 6 to 8 ms. Mode `el` costs about the
  same as a band chart at the same count (1.1 to 1.4x for the whole
  frame, not the script-only 3.5x), and the caps still hold. W5's frame
  test should trace the whole frame.
* **Ranges are wider than stated.** Over every run, including `make
  browser`: heatmap render median about 0.29 to 0.6 ms, treemap 0.19 to
  0.37 ms, band at 4x mean 0.74 to 1.53 ms, mouse frame max up to about
  5 ms, `tipsOf` up to 10 µs. The runs look bimodal; moving the title
  aside costs "below run-to-run noise", not "nothing measurable".
* **§2.11:** a diagonal move of more than 12 px a frame lands on the
  tooltip and a click there selects nothing; that the row is held while
  the pointer crosses the tooltip follows from the code path, not a
  measurement. W5 should assert the 16 and 24 px cases and the click.
* **View transitions:** "skip the re-hit timer while `vt` is set" is
  inferred; no test combines `transition:true` with an `hp-anim` chart.
  W5 adds that test before adopting the rule, and asserts the no-keep
  behaviour.
* **Weak measurements:** the halo test on the light theme cannot tell
  the stylesheet rule from the `#fff` fallback (test it on dark or with
  a non-white surface); `state()` reads the document's first focus and
  tooltip, not the chart's; anchors inside the clip are a visual rule,
  not a hit-testing one (the anchor fallback ignores `clip-path`).
* **Pan distance** is about 165 px (204 in one single-test run). The
  frame-time runs predate the final pan test; the final file passed 20
  of 20.
