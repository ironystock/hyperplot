# Conformance fixtures (wire spec 1)

These fixtures pin [spec/spec.md](../../spec/spec.md) to concrete bytes. Three
kinds of consumers read them:

- **Servers in any language** render each `input.json` and run the `server`
  assertions in `checks.json` against their own output. Their bytes will
  differ from ours (layout and number formatting are theirs to choose); the
  assertions only test what the spec requires, and those that test a SHOULD
  are marked. [hpcheck](../../spec/hpcheck/README.md) runs them, and the
  spec's universal checks, on your renderer's output.
- **The Go reference renderer** (`go test ./plot -run Conformance`) must reproduce
  every reference file byte for byte and pass every assertion.
- **The client** (`client/` tests under `node --test`) loads the reference
  files and checks the `client` expectations: parsing, hit testing, keyboard
  order, select and brush details, the slide decision and request
  parameters.

Everything here is small enough to audit by eye. Every chart but one is 240 × 120
with a handful of points, and the times are all on 2026-03-03 in UTC.

## Layout

| Path | Level | What it covers |
|---|---|---|
| `line-time/` | 3 | time-x line: root contract, geometry attributes, mode `x`, row keys, table row ids, hover, select (pointer, Enter, assistive-technology clicks), brush (pointer and keyboard) and its rectangle |
| `bars-band/` | 3 | grouped bars on a band axis: bar ids, native `<title>`s, mode `band`, band highlight, missing-value cell, select on a bar; band axes never slide or brush |
| `scatter-xy/` | 3 | two-series scatter: mode `xy`, point order, keyboard order, point table with per-series row ids, select of a point, brush rounding on a linear axis |
| `escaping/` | 3 | markup characters, TAB, LF, CR and U+0001 in the title, series name and a category, through every channel (text, attributes, JSON, table, tooltip, event detail, URL) |
| `collisions/` | 2 | two series with one name and two categories whose hashes collide: every id stays unique (spec Appendix A) |
| `empty/` | 1 | no marks: still a complete document, mode `x`; no `data-hp-x`; nothing to hover or select |
| `waterfall-band/` | 3 | a waterfall on a band axis (an opening total, an increase, a decrease, a skipped step, a closing subtotal): step bar ids and native `<title>`s, connector (`-l-`) ids, mode `band` with values in parts, part columns (`th[data-hp-part]`) that join back to each value, a skipped step's missing part cells, select on a step; band axes never slide or brush |
| `box-band/` | 3 | two box series on a band axis, side by side, one from `samples` (R-7 quartiles, Tukey's 1.5 IQR fences, one outlier, a `null` sample ignored) and one from `stats`: box (`-b-`) and median (`-m-`) ids, native `<title>`s on boxes and the outlier, mode `band` with values in parts, a two-row table head with a colgroup per series and part columns (`th[data-hp-part]`) that join back to each value, select on a box; band axes never slide or brush |
| `candle-time/` | 3 | one candlestick series on a time axis with an automatic x domain, which the reference widens by half the smallest gap between drawn candles on each side (13:55 to 14:35, a `should`) so that the first and last bodies are whole: a rising (hollow, `hp-up`), a falling (filled, `hp-down`) and a doji candle, and one with a missing open (not drawn, no row): candle ids (`-b-` with the hash of the x value's key), native `<title>`s, mode `x` with values in parts, part columns (`th[data-hp-part]`) that join back to each value, hover, select, and brush on a time axis (so the chart can slide) |
| `bins-linear/` | 3 | a histogram (`bins`) of four even intervals on a linear axis with an automatic x domain, one of them without a value: bars as `path.hp-bar.hp-bin` (a `should`) that fill their intervals, ids (`-b-` with the hash of the centre's key), native `<title>`s, mode `x` with `xs` and row keys at the intervals' centres, a row for the interval without a value too, hover, select of a centre, and pointer and keyboard brush |
| `series-class/` | 1 | two time-x line series with author classes (`class`, one name and two): the classes after `hp-series` and `hp-s{N}` on each series group and, a `should`, on that series' legend key and end dot; the client copies them onto the tooltip's keys |
| `markers-time/` | 1 | a time-x line with sparse markers, a dot series with `omitMissing` and `valueTexts`: rows of mode `x` that leave the markers out where they have no point, and a marker whose value is the empty string (both MAYs of spec §3.5, so their `tips` assertion is a `should`); the table keeps a cell per series, the missing form where a row leaves the markers out and an empty cell for the empty value; the client shows and reads each row's own entries, an empty value as nothing and as the entry's name alone |
| `slide/` | 2 | the sliding-window decision between frames, the elements that slide and how, an overscan point, and a pointer brush across a swap |
| `bins-time/` | 2 | counts per five minutes in a window that slides by one bucket: bars keep their ids, the bucket that left the window stays as overscan (drawn, clipped, no row), a count of 0 is a bar of no height rather than a missing one; the client slides the bars with the axis |
| `annotations-time/` | 2 | the `slide` frames with vertical rules, a shaded x range and a shaded y range: `g.hp-annot` before `g.hp-marks` with the plot's clip, annotation (`-a-`) ids unique and stable across frames, rules outside the window still drawn (clipped, unlabelled), no `transform` in `g.hp-annot` or above an `hp-xa` element, no rows for annotations; the client slides the rules, the x range and their labels with the data, and not the y range |
| `above-time/` | 2 | the `slide` frames with a dot series listed first, its markers at y 0 on the x axis line and drawn over it (`above`): the dots in a second `g.hp-marks`, `g.hp-marks.hp-above`, with the plot's clip, straight before `g.hp-labels` (a MAY of spec §3.3, so those assertions are `should`s; where the group is present, the universal checks hold it to its MUSTs), both series groups children of a `g.hp-marks` with their ids, slots and names unchanged, and rows in series order (the dots first), not the groups' document order; the client slides the dots above with the line |
| `annotations-linear/` | 2 | a game chart on a linear x with an explicit domain: rules and shaded x ranges with author classes (`class`) after their `hp-*` classes and never on labels, a rule outside the domain (drawn, clipped, unlabelled), overlapping ranges, a short range, a range to the domain's end, `-a-` ids unique, no rows or table rows for annotations |
| `annotations-shape/` | 2 | shapes on a linear x with explicit domains: lines, circles, arcs and rounded rectangles in data units as one `path.hp-shape.hp-xa` per shape mark in `g.hp-annot`, a filled one with `hp-shape-fill`, author classes after the `hp-*` classes, figures that are not drawn (a reversed arc, a missing coordinate, a zero radius) and a shape that draws nothing; shapes have no id, take no annotation key, no `<title>`, no `tabindex`, no rows, and are never hovered |
| `bubble-xy/` | 3 | a bubble chart: two dot series with sizes on one fixed scale (`bubble.max` drawn at `bubble.radius`), both domains fixed, a big bubble with a small one of the other series over it, a size of zero (r 0, still a point) and a `null` size (not plotted, no row): `circle.hp-bubble` radii (`should`), mode `xy` with values in parts (the y, then the size), native `<title>`s, a one-row point-table head whose y and size part columns (`th[data-hp-part]`) join back to each value, hover and select where the small bubble sits inside the big one |
| `cells-xy/` | 3 | binned cells beside dots on a linear x with both domains fixed: one `path.hp-cell.hp-q{N}` per drawn cell (four steps take `hp-q1`, `hp-q3`, `hp-q5` and `hp-q7`, a value on a threshold the step above it) with its fallback `fill-opacity`, ids (`-c-`) and table row ids keyed by the cell's centre, a `null` value not drawn, cells outside the x domain drawn (clipped) with no metadata or table row, mode `xy` with the cells' entries in slot 0 beside the dots', the legend's ramp keys in place of the cells' series entry, a heading and a text on single cells, a `shape` with `over` alone in `g.hp-overlay` straight after `g.hp-marks`, and hover, tooltip and select of a cell and of a dot |
| `dot-keys-xy/` | 3 | two dot series on a linear x with both domains fixed whose points carry author classes and keys of their own (`classes`, `keys`): a point with two classes, a labelled point whose label takes its classes, a point with an empty key (none), and a point with no y, whose class and key go nowhere. The classes after `hp-dot` on each drawn point's circle and on its label, never on the series group or the legend, and `data-hp-key` on its circle (spec §3.3, a MAY, so `should`s); `p` in each mode `xy` row whose point has a key (spec §3.5, optional, so a `should`), in the plotted points' order; the table unchanged. The client sends the selected row's `p` as `hp-key`, and nothing for a row without one |
| `bar-keys-band/` | 3 | three grouped bar series on a band axis, two with keys of their own (`keys`) and one without: a bar that is not drawn (its key goes nowhere) and an empty key. `data-hp-key` on each drawn bar with a key (spec §3.3, a MAY, so `should`s), each entry's point key as its 4th element (spec §3.5, optional, so a `should`), no `p` in mode `band`, the table unchanged. The client sends the clicked bar's key as `hp-key`, none for the series without keys, and for a click off the bars, an assistive-technology click or Enter the key of the one keyed entry the reader sees, none for two, with a series the page's CSS hides left out (spec §6.6); a click's modifier keys go in the detail, never in the parameters |
| `dot-keys-x/` | 3 | a line beside two dot series with keys (`keys`) on a linear x with both domains fixed, so mode `x`: each entry's point key (spec §3.5, a `should`), none for two points of a series at one x whose keys differ or for a point with no y, `data-hp-key` on each drawn dot with a key, no `p`. The client sends the clicked series' entry key, none for the line, and for a click off the series or Enter the one keyed entry's, none for two or none, with a series the page's CSS hides left out; Shift+Enter's `shiftKey`, Ctrl+Enter's `ctrlKey`, Meta+Enter's `metaKey` and a click's modifier keys in the detail, never in the parameters, and Alt+Enter no select. Its `marks` section: the reference client with `hx-plot-marks.js`, where a pointer on a keyed dot (within its reach, spec §6.5: at least 6 px for a mouse and 24 px for a touch, and the whole drawn dot; the later dot on an exact tie, a hidden dot none) hovers and selects that dot's row, series and key, a pointer select on no dot sends no key, Enter keeps the row rule, and `data-hp-active` marks the active dot |
| `dot-symbols-xy/` | 3 | two dot series on a linear x with both domains fixed whose points are drawn as symbols (`symbol`, `symbols`): one of circles with an x (which has a class and a key), a triangle-down and a square with no y, which is not drawn, and one drawn as triangles with a diamond, a circle and a square of their own. Each symbol a `path.hp-dot` with `data-hp-symbol` in its circle's place (spec §3.3, a MAY, so `should`s; the universal checks hold the `d` of every `path.hp-dot` to its MUST), the series' symbol on its group and its legend key, single points' on neither, the metadata and the table unchanged. The client hovers, selects and passes over a symbol the page's CSS hides, and its tooltip key carries the symbol of the active point, and none for a circle |
| `keyorder-xy/` | 3 | two dot series on a linear x with both domains fixed whose chart asks the keyboard to step top to bottom (`keyOrder` `"y-desc"`), with three points at one y from both series: `ko` `"y-desc"` in the mode `xy` payload (spec §3.5, optional, so a `should`), and nothing else changed (rows in the plotted points' order, the table as without it). The client steps through the points top to bottom, left to right at equal y, on the `pts` coordinates: Home, End, the arrows, the announcement and a select by keys |
| `log-y/` | 3 | two time-x lines on a log y axis (`y.log`) with values at zero: `data-hp-y="log y0 y1"` with both ends positive, the points at or below zero missing (`"–"` in their rows, no row where no series has a value), and, `should`s, the description that counts them and names the scale. The client slides and brushes the time x as ever |
| `log-x/` | 3 | a scatter on a log x axis (`x.log`) with one x at zero, which has no point and no row: `data-hp-x="log d0 d1"`, keys as linear values, each point where its key maps through the logarithms. The client hovers, steps and selects; a moved window never slides (`unsupported`) and nothing can be brushed |
| `pie-el/` | 3 | a donut (`pie` with `hole`) with a slice of 0%, an `other` that is not last in the input and a category of markup characters: mode `el` with one target per drawn slice (`data-hp-i`, `-e-` ids, a first-child `<title>` equal to its row's reading), a row and an anchor but no target for the slice of 0%, one series group per slice, no `data-hp-y` and no numeric x scale, no `hp-anim` though the input asks for it (`should`), labels that take no pointer events (`should`), and a table whose part columns join back to each value, with the total in a `<tfoot>`. The client hovers the slice under the pointer whatever anchor is nearer, and the slice of 0% by its anchor, steps with all four arrows, leaves a step past an end to the page, and selects a slice by click, tap and Enter |
| `hbar-el/` | 3 | two series of bars over three categories in a horizontal chart (`horizontal`), one value missing: mode `el` with one row band per category (`path.hp-hit`, a `should`), its target, outside every series group and before the marks, taking the pointer over the whole plot, titled with a row that lists the series as a band's does; no `data-hp-y` and no numeric x scale; bars with the ids and titles they have in an upright chart, which are no targets. The client reads a category anywhere in its band, steps down the rows, leaves a step past the last to the page, names a clicked bar's series, and never slides (`unsupported`) or brushes |
| `funnel-el/` | 3 | a funnel of four stages, one of them 0: mode `el` with one row band per stage, one series whose values hold parts (the count, its conversion from the stage before, and from the first), a stage of 0 with a bar of no width, a stage after it with no conversion, and part columns that join back to each value, with missing cells for the parts a value lacks |
| `treemap-el/` | 3 | a treemap (`treemap`) of two groups and five leaves, 400 × 200, with a leaf "Other" in both groups and one leaf too small to draw: mode `el` with one series group per group of leaves, one target per drawn leaf, a second row key `ky` on every row (spec §3.5), rows unique by the two keys, ids of targets and table rows from both (`should`: the hash of `k`, U+001F and `ky`), a row, an anchor and no target for the undrawn leaf, borders and labels that take no pointer events (`should`), and a table with two row headers per row (one is allowed too) and the total in a `<tfoot>`. The client hovers the tile under the pointer, steps through the leaves group by group, and selects by click, tap and Enter with `y` in the detail and `hp-y` in the parameters, the undrawn leaf naming its group too |
| `bullet-band/` | 3 | a bullet chart (`bullet`) of one measure over three categories, with three ranges on a fixed y domain that goes past them, one value above the last range, one missing value that has a target and one value without a target: the ranges in `g.hp-ranges` under the marks, outside every series group (`should`; the universal checks hold the group's place), a line at each range's end, a target mark with an id of its own (`-t-`, spec §4.1) in its series, a row whose text gives the value, the target and the range, each left out when missing (`should`), and a table with a column for each. The client hovers a category over its ranges, and a click names the series on the bar and on the target, and the category alone on a range |
| `bullet-el/` | 3 | the chart of `bullet-band` in a horizontal chart: mode `el` with one row band per category over the ranges, bars and targets with the ids and titles they have upright, the same rows, readings and table |
| `gauge-el/` | 3 | a gauge (`gauge`) with three ranges and a target: mode `el` with one row, one target of the pointer (`path.hp-hit`, a `should`), an anchor at the value's end on the arc, everything drawn over the ring letting the pointer through (`should`), the value, the target, the range and the scale as parts of the row's text and as columns of the table (`should`), the ends of the scale, the value and the range's name written in the chart (`should`), and no `hp-anim` though the input asks for it (`should`) |
| `heatmap-el/` | 3 | a heatmap (`heatmap`) of three rows by four columns, 400 × 160, with a value of zero, a negative one, three equal to a threshold, one `null` and one cell that is not in the input: mode `el` with `cols` in the payload (spec §3.5), so a row for every cell, `k` its column and `ky` its row; one target per cell in one series group, the ramp classes (`should`), the two cells without data hollow with a slash (`hp-nodata`, a `should`), values printed in the cells (`should`), the kind `band` and no `data-hp-y`, and a table that is a matrix: a table row per grid row, its id from `ky` alone (`should`: the hash). The client steps in four directions, takes Home and End as the ends of a row and Ctrl+Home and Ctrl+End as those of the chart, stays on its cell at an edge, reads a cell without data as "no data", and selects with the column as `hp-x` and the row as `hp-y` |
| `radar-el/` | 3 | a radar (`radar`) of two series over five spokes, 320 × 240, on a fixed scale, one value missing and one series washed: mode `el` with one wedge per spoke as its target, outside the series groups (`path.hp-hit`, a `should`), so every row lists both series; outlines without a fill, closed and broken (`should`), a wash that lets the pointer through (`should`), a dot per value. The client reads a spoke anywhere in its wedge, steps clockwise, and a click names the series on a dot and on an outline, and the spoke alone elsewhere |
| `units-el/` | 3 | a unit chart (`units`) of two series over three categories, 320 × 180, with ten people to an icon, one value that rounds to no icon and one missing: mode `el` with one row band per category; one path per series and category, of one closed subpath per icon (`should`), and texts that give the values and not their rounding. The client reads a row past its icons, takes one step per category, and a click names the series on an icon |
| `dumbbell-band/` | 3 | a dumbbell chart (`dumbbell`) of two series over four categories, 320 × 200, with a rise, a fall, two equal values and a missing one, on a fixed y domain without zero: mode `band`, a dot per value with an id of the `-d-` form in its series group, a link per category whose values differ, of no series and transparent to the pointer (`should`), the second series' `Change` part in the metadata, the titles and the table (`should`), a shape per series (`should`), and a select on a dot and between two |
| `slope-band/` | 3 | a slope chart: three `line` marks over two categories with `points` and `endLabels`, 320 × 200, two values close together on the right: mode `x` over a band axis, a row per category that lists every line, a label at each end of every line and one line back to a label that moved (`should`) |
| `diverging-band/` | 3 | a diverging bar chart (`diverging`) of five levels with a `neutral` middle over two categories, 400 × 200, one level 0 and one missing: a signed, symmetric y domain (`should`) with no signed number on the chart or in the table, one neutral bar over the centre line, the neutral group's and key's `hp-neutral` and its own slot (`should`), every level in level order in the rows and the table's columns, and a select that names a level |
| `multiples/` | 3 | small multiples: three line charts of one figure on shared axes (`panels`), with other time ranges, other series orders, a series missing from one and a missing value: each panel a chart of its own with its ids, rows and table; one `viewBox`, `data-hp-plot`, `data-hp-x` and `data-hp-y` and one slot per name over all of them (`same`); the keyboard reads each panel by itself, and one drag is one range in every panel |
| `params.json` | 2, 3 | what the extension adds to requests, and how servers read `hp-*` parameters |

Each chart directory holds:

- `input.json`: the chart, described independently of any language.
- `chart.svg`, `table.html` (or `frame-*.svg`, or `panel-*.svg` and
  `panel-*-table.html`): the reference output of the
  Go renderer, byte for byte, with no final newline.
- `checks.json`: the assertions.

## `input.json`

```json
{ "spec": 1, "chart": { … }, "table": true }
```

`table: true` means the fixture also covers the table equivalent.
`slide/input.json`, `bins-time/input.json`, `annotations-time/input.json` and `above-time/input.json` hold several charts
under `frames`. `multiples/input.json` holds charts that stand side by side
under `panels`, a list, and `share`, the axes they share: `"xy"` (the
default), `"x"`, `"y"` or `"none"`. A shared axis has one domain in every
panel that holds the data of all of them, every plot has the same place in
its `svg`, and a series name has one slot in all of them; how a server
arrives at that is its own. The panels' documents are `panel-1`, `panel-2`
and so on, in the order of the list, each with its table. A server without
small multiples skips the fixture. The fields the
fixtures use:

| Field | Meaning | Default |
|---|---|---|
| `id` | the chart id | none: every fixture sets it |
| `title` | the accessible name (`<title>`, table `<caption>`) | none |
| `width`, `height` | the viewBox size | 640, 320 |
| `animate` | `true` adds class `hp-anim` | `false` |
| `horizontal` | `true` exchanges the places of the axes and not their roles: `x` (the categories) runs down the left, first to last, and `y` (the values) along the bottom, `y.domain` included. Only marks over `categories` can be drawn so. Mode `el`, with a row band per category (spec §3.5.1). With a `funnel`, which is always so, it has no effect | `false` |
| `keyOrder` | the keyboard order of a mode `xy` chart (spec §3.5, §6.5): `"x"` left to right, `"y"` bottom to top, `"y-desc"` top to bottom. A server that writes it puts `"y"` or `"y-desc"` in the payload as `ko`, and nothing for `"x"`; in modes `x` and `band` it has no effect | `"x"` |
| `x.timeDomain` | two RFC 3339 times: the x domain, exactly (`data-hp-x` is those two instants in epoch ms) | the data's extent, widened as the server likes |
| `x.domain` | two numbers: the linear x domain, exactly (`data-hp-x="linear d0 d1"`); give `x.timeDomain` or `x.domain`, not both | the data's extent, widened as the server likes |
| `y.domain` | two numbers: the y domain, exactly (`data-hp-y="linear y0 y1"`) | the data's extent, widened as the server likes |
| `x.log`, `y.log` | `true` draws the axis on a base-10 log scale (spec §4.2): the kind `log`, and every value at or below zero missing. `x.log` needs `floats` | `false` |
| `y.unit` | a suffix on every formatted y value (`" ms"`) | none |
| `y.label` | what the y values measure: in a `treemap` chart the name of every row's entry (`"Spend"`) and the head of the sizes' column | none |
| `bubble` | the size scale shared by every `dot` with `size`: `{"max", "radius", "label", "unit"}`, each optional. A point of size s is drawn with radius `radius`·sqrt(s / `max`), so its area shows the size; `max` 0 or absent is the largest drawn size in the chart, and `radius` 0 or absent is 20. A radius is at most a quarter of the plot's shorter side. The size is the value's second part, `{label} {size}` (`label` defaults to `"Size"`, the size formatted as the server likes, then `unit` as `y.unit` is appended). With automatic domains the reference pads them so the largest bubble fits; a fixed `x.domain` or `y.domain` is kept exactly. Ignored when no `dot` has `size` | none |
| `marks[].type` | `line`, `bar`, `dot`, `waterfall`, `box`, `candle`, `bins`, `pie`, `funnel`, `treemap`, `bullet`, `gauge`, `heatmap`, `radar`, `units`, `dumbbell`, `diverging` or `cells` (below), or an annotation: `rulex`, `spanx`, `spany` or `shape` (below) | |
| `marks[].name` | the series name | an unnamed series |
| `marks[].x` | `{"times": […]}` (RFC 3339), `{"floats": […]}` or `{"categories": […]}`; a `bins` has `edges` instead | |
| `marks[].y` | numbers; `null` is a missing value (for a `waterfall`, the change at each step: `null` skips the step and the running total carries over); a `box` has no `y`, and a `candle` has none either (its prices are `open`, `high`, `low`, `close`) | |
| `marks[].totals` | `waterfall` only: booleans, one per step; `true` draws that step from zero to the running total, adding its `y` first when it is a number (an opening balance), or as a pure subtotal when it is `null` | none: no total steps |
| `marks[].edges` | `bins` only: the ends of its intervals, `{"times": […]}` or `{"floats": […]}`, strictly increasing, evenly spaced and one more than `y`: value i covers `edges` i to i+1. Its bar is `path.hp-bar.hp-bin` over that interval (the reference leaves a 1 px gap between intervals), its x value, row key and bar key are the interval's centre (spec §4.2), and its row's heading the interval's range. The automatic x domain is exactly the first edge to the last. An interval whose value is `null` has no bar but keeps its row; one whose centre is outside a fixed x domain is drawn, clipped, with no row. Mode `x` | none |
| `marks[].samples` | `box` only: one array of numbers per category, its observations; `null` is a missing sample and is ignored. Quartiles are R's type 7 (NumPy's and d3's default): for the n valid samples sorted ascending as v, the quantile p lies at h = (n − 1)·p and is v[⌊h⌋] + (v[⌊h⌋+1] − v[⌊h⌋])·(h − ⌊h⌋) (v[n−1] when ⌊h⌋ = n − 1). Unless `minMax`, the whiskers follow Tukey's rule: the fences are Q1 − 1.5·IQR and Q3 + 1.5·IQR (IQR = Q3 − Q1); each whisker ends at the most extreme sample on or inside its fence, but never inside the box (it ends at Q1 or Q3 when no sample lies between), and the samples strictly beyond a fence are outliers. A category without a valid sample draws no box. Set exactly one of `samples` and `stats` | none |
| `marks[].stats` | `box` only: one `[low, q1, median, q3, high]` per category, precomputed (no outliers, no count); `null`, or a `null` inside, is a missing summary; one not in order (low ≤ q1 ≤ median ≤ q3 ≤ high) is not drawn | none |
| `marks[].minMax` | `box` with `samples` only: `true` draws the whiskers to the smallest and largest samples, with no outliers | `false`: Tukey's rule |
| `marks[].open`, `marks[].high`, `marks[].low`, `marks[].close` | `candle` only: one number per x value each, `null` a missing price. A candle is drawn when its x and all four prices are present and `low ≤ min(open, close)` and `high ≥ max(open, close)`; otherwise it is missing: no candle, and its value is `"–"` where its x has a row (always on `categories`; on `times` or `floats` only when another series has a point there, since a missing candle alone at its x gives no row). It closes up (class `hp-up`, hollow) when `close ≥ open` and down (`hp-down`, filled) otherwise. Its value is the parts `Open`, `High`, `Low`, `Close` and `Change` (close − open, with a sign; `0` unsigned). On `times` or `floats` each body is 0.6 × the smallest gap between drawn candles in pixels, at most the server's bar width (24 px in the reference; a single candle takes the bar width or 0.6 of the plot, whichever is less); on `categories` it is the bar width of one series in the band. With an automatic x domain on `times` or `floats`, the reference widens the domain by half the smallest gap between drawn candles on each side (on `times` the extent ± that, exactly; on `floats` the nice domain, extended only where it falls short), so the first and last bodies are whole. When that is under 5 px, every candle is an OHLC bar (`hp-ohlc`: the wick, an open tick 3 px left, a close tick 3 px right). Mode `x` on `times` or `floats`, `band` on `categories` | none |
| `marks[].size` | `dot` only: one number per point, its size, which makes the dots bubbles (`circle.hp-dot.hp-bubble`) on the chart's `bubble` scale; `null` (or a negative or non-finite size) makes the point missing, as a `null` y does: no circle, no point, no row. The point's value is the parts `{y}; {label} {size}` | none: plain dots |
| `marks[].valueTexts` | `dot` only: one string per point, the value text of a plotted point in place of its formatted y: in its metadata entry, its native `<title>` (`"{series} · {x label}"` alone when the text is `""`) and its table cell. `""` is an empty value (spec §3.5), not a missing one: an empty table cell, never `"–"`. Unlike a cells mark's `texts`, where only a non-empty text replaces, every entry here replaces. On a bubble it is the y part alone, and `""` leaves that part out | none: the formatted y |
| `marks[].omitMissing` | `dot` only: `true` leaves the series out of a metadata row of modes `x` and `band` where it has no plotted point (spec §3.5); the other entries keep series order, and the table keeps the series' column, with the missing form in that row | `false`: every row lists every series |
| `marks[].classes` | `dot` only: one string per point, its author classes (spec §3.3): names separated by spaces, never `hp` or `hp-*`, `""` for none. A server that writes them puts them on the point's `circle.hp-dot` after its `hp-*` classes, SHOULD repeat them on the point's `text.hp-dot-label`, and SHOULD NOT write them anywhere else. A point that is not plotted carries none | none |
| `marks[].keys` | `dot`, `bar` and `waterfall`: one string per point (per value of `y`), its own key (spec §3.3, §3.5), `""` for none. A server that writes keys puts a plotted point's key on its circle or bar (`path.hp-bar`, a waterfall step's included) as `data-hp-key` and, in mode `xy`, in its row as `p`, or in modes `x` and `band` in its series' entry of its x value's row as the entry's point key (its 4th element; for several points of the series at that x, the key they share, none when two differ); a point without a key, or one that is not plotted, gets none of these. Keys need not be unique | none |
| `marks[].symbol` | `dot` without `size`, and `dumbbell`: the symbol every point is drawn as in place of a circle (spec §3.3): `square`, `x`, `triangle`, `triangle-down` or `diamond`, or `circle`. A server that draws symbols writes each point as a `path.hp-dot`, SHOULD name the symbol in `data-hp-symbol` there, on the series group and on the legend key, and writes none of it for `circle` | `circle` |
| `marks[].symbols` | `dot` without `size` only: one string per point, that point's own symbol, `""` for the series'; it changes neither the group nor the legend key | none |
| `marks[].above` | `dot` only: `true` draws the series over the axes and rules, its group in `g.hp-marks.hp-above` straight before `g.hp-labels` (spec §3.3), unchanged; nothing else changes, rows and the table keep series order | `false`: the series is drawn in `g.hp-marks` |
| `marks[].labels` | dot labels, one per point; for `rulex` one per rule and for `spanx` one per range; for `spany` at most one, its label; for `shape` at most one, a sentence the description may add (it is not drawn); `""` for none | none |
| `marks[].class` | author classes (spec §3.3): names separated by spaces, never `hp` or `hp-*`. For a series, a server that writes them puts them on the series group after `hp-series` and `hp-s{N}`, and SHOULD repeat them on that series' legend keys and end dot. For an annotation, on each of its rules' `line` or ranges' `path`, or a shape's `path`, after the `hp-*` classes, and never on its labels | none |
| `marks[].from`, `marks[].to` | `spanx`: two x-value objects like `x` (`times`, `floats` or `categories`, the chart's x kind), of one length: range i runs from `from` i to `to` i. `spany`: two numbers, a y range | |
| `marks[].figures` | `shape` only: its figures, in data units, each an object with one key: `{"line": [x0, y0, x1, y1]}`, a straight line; `{"circle": [cx, cy, r]}`; `{"arc": [cx, cy, r, from, to]}`, the arc of that circle counter-clockwise (as drawn, y growing upward) from the angle `from` to the angle `to` in degrees, 0 along +x and 90 along +y, the whole circle when `to − from` ≥ 360; `{"rect": [x0, y0, x1, y1, r]}`, the rectangle with those opposite corners (in either order) and corners rounded with radius `r` (0 square), held to half of each side. Without equal scales a circle is drawn as the ellipse the two axes imply. A figure with a `null` or non-finite number, a radius under 0 (or 0, for a circle or an arc), or an arc whose `to` is not after its `from` is not drawn (and is not an error) | |
| `marks[].fill` | `shape`: `true` fills the figures with a faint wash (`hp-shape-fill`) instead of stroking them. `radar`: `true` washes the inside of the outline (`path.hp-area`) and still strokes it | `false` |
| `marks[].over` | `shape` only: `true` draws the shape over the data, in `g.hp-overlay` straight after `g.hp-marks`, instead of under it in `g.hp-annot` | `false` |
| `marks[].points` | `line` only: `true` draws a dot (`circle.hp-dot`) at every point, with a `<title>` | `false` |
| `marks[].endLabels` | `line` over `categories` only: `true` writes the series' name and value beside its first and its last valid point (`text.hp-end-label`), and moves labels that would collide apart rather than drop one (spec §3.3 "Comparisons of categories") | `false` |
| `marks[].neutral` | `diverging` only: `true` on the middle one of an odd number of marks, and only there: its bar stands half on either side of the centre line, in neutral ink | `false` |
| `marks[].hole` | `pie` only: the inner radius as a fraction of the outer, 0 to 0.9; above 0 the pie is a donut | 0 |
| `marks[].other` | `pie` only: the category that is the rest of the whole. It is drawn last, after every other slice, wherever it stands in `x`, and in neutral ink (`hp-neutral`, spec §3.3) | none |
| `marks[].slots` | `pie` only: one slot per category, 1 to 8, 0 for the lowest free one | every slice takes the lowest free slot, in drawing order |
| `marks[].noLabels` | `pie` only: `true` leaves out the slices' labels, which a server SHOULD allow for three slices at most | `false` |
| `marks[].target` | `bullet`: one number per category, its target, `null` for none. `gauge`: one number, or `null` for none | none |
| `marks[].ranges` | `bullet` and `gauge`: the ranges of the scale, at most five, `[{"to", "label"}]`, `to` strictly ascending; `label` is optional. Each holds the values above the `to` before it, up to and including its own; the first starts where the axis does in a bullet, and at `min` in a gauge (whose every `to` is above `min` and at most `max`) | none |
| `marks[].value`, `marks[].min`, `marks[].max` | `gauge` only: its value, `null` a missing one, and the ends of its scale, `min` < `max` | a missing value; 0 and 0 (an error) |
| `marks[].x0`, `marks[].y0`, `marks[].cellSize`, `marks[].cols` | `cells` only: the grid's lower-left corner in data units, the width and height of a cell in data units (finite and positive), and the number of cells in a row (at least 1). Cell i covers [`x0` + c·`cellSize`, `x0` + (c+1)·`cellSize`) × [`y0` + r·`cellSize`, `y0` + (r+1)·`cellSize`), with c = i mod `cols` and r = ⌊i / `cols`⌋ | |
| `marks[].values` | `cells` only: one number per cell, row-major with the bottom row first, a whole number of rows; `null` is an empty cell: not drawn, no row | |
| `marks[].thresholds` | `cells` and `heatmap` only: 1 to 6 numbers, strictly ascending, splitting the values into 2 to 7 steps: a value is in step 1 below the first, in step i+1 at or above the i-th and below the next. Steps take the ramp classes of spec §3.3 | |
| `marks[].headings`, `marks[].texts` | `cells` only: one string per value; a non-empty heading replaces the cell's x and y ranges as its row's heading, and a non-empty text replaces its formatted value | none |
| `marks[].rows` | `heatmap` only: `{"categories": […]}`, the row of each value, as `x` holds its column | |
| `marks[].showValues` | `heatmap` only: `true` prints each value in its cell (spec §3.3), without the unit. The reference prints all of them or, where one does not fit, none | `false` |
| `marks[].per` | `units` only: what one icon stands for, above 0, the same in every mark of the chart | 1 |
| `marks[].icon` | `units` only: the shape of the icons, `dot`, `square` or `person`, the same in every mark of the chart | `dot` |

The annotation marks (spec §3.3 "Annotations") are not series: no slot,
legend entry, metadata row or table row. A `rulex` draws a vertical rule
at each `x` (on `categories`, at the band's centre); a `spanx` shades each
x range (on `categories`, whole bands, from `from`'s band through `to`'s);
a `spany` shades its y range across the plot. Rules and x ranges join the
automatic x extent and a `spany` the automatic y extent, but an explicit
`x.timeDomain`, `x.domain` or `y.domain` is kept exactly: an annotation
outside it is still drawn, cut by the plot's clip, without its label, and
the description does not name it. A range whose `to` comes before its
`from`, or with a missing or non-finite end, is not drawn (and is not an
error); one that is drawn is at least 1 px wide, so a short range never
vanishes. Labels of rules are drawn at the top of the plot in mark order,
flipped to the left of the rule when they would overlap the one before or
leave the plot, and left out when neither fits; a `spanx` label likewise
at the range's left edge, inside it; a `spany` label at the plot's right
end, as a reference line's.

A `cells` mark (spec §3.3 "Cells") is a series: it takes a slot and a
name like any data mark, needs a linear x (no `x` of its own), comes
first among the marks and shares the chart only with `dot` marks and
annotations. Its whole grid joins the automatic x and y extents, empty
cells included. With a fixed `x.domain`, a cell whose centre is outside
it is drawn, clipped, but has no metadata or table row. A cell's key
input is `"{cx}/{cy}"`, its centre in the number form.

A `pie` (spec §3.5.1) is drawn alone. Its `x` holds categories, each at
most once, and its `y` their sizes; a `null` or negative size is missing.
Slices run clockwise from 12 o'clock in the order of `x` (with `other`
last), each a series of its own whose name is the category; the pie's
`name` says what the sizes measure, and heads the entries. A row's value
is the size and its share of the whole, `"50; Share 50%"`. A missing size
has a row, with `"–"`, and no slice.

A `funnel` (spec §3.5.1) is drawn alone. Its `x` holds the stages in
order, each at most once, and its `y` how many reach each; a `null` or
negative number is missing: no bar, and its row's value is `"–"`. It is
one series of bars centred on the plot, one under the other, each as wide
as its value, with a row band per stage. A value has the parts
`Conversion`, the value over that of the last stage before it that is not
missing, and `Overall`, over that of the first such stage, both as
percentages with three significant digits; the first has neither, and a
part whose divisor is 0 is left out: `"40; Conversion 40%; Overall 40%"`.

A chart of `treemap` marks (spec §3.5.1) holds nothing else. Each mark is
one group of leaves and one series, named `name`; its `x` holds the
leaves, each at most once in the mark, and its `y` their sizes, where a
`null` or negative size is missing. With several marks a row has the leaf
as `k`, the group as `ky` and both, `"Cloud, Compute"`, as its heading,
and its value is the size, its share of the total and its share of the
group; with one mark there is no `ky` and no share of a group. Rows run
mark by mark, in the order of `x`. The layout is the server's own, and no
assertion reads a tile's `d`. The reference first divides the plot among
the groups by their sums, in mark order, then each group's rectangle among
its leaves, in their order, both times "squarified" (Bruls, Huizing and van
Wijk) without sorting: a row of rectangles runs along the shorter side of
the space left (down its left side when it is square) and takes the next
size as long as the worst aspect ratio in the row does not get worse,
ratios within 1e-9 of each other (relative) counting as equal; sizes of
zero, and missing ones, join the open row and take no space. A group's name takes no
space from its leaves either. A leaf whose tile would be under 4 px wide or high is
not drawn: it has a row, and no target.

A `bullet` (spec §3.3 "Ranges and targets") is drawn over categories, up or
in a `horizontal` chart, and shares its chart with rules and other
annotations, not with other data marks. A row's value has the parts value,
`Target` and `Range`: `"270 K; Target 250 K; Range Good"`. The range is the
label of the one the value is in, or its bounds when it has none; above the
last one it is `above {label}`. A `null` value has no bar, and no range; a
category with neither a value nor a target reads `"–"`. The automatic y
domain holds zero and every value, target and range.

A `gauge` (spec §3.5.1) is drawn alone and has no `x` and no `y`. It is one
series with one row, whose key and heading are its `name` and whose entry's
name is empty. The value has the parts value, `Target`, `Range` and `Scale`:
`"72%; Target 80%; Range Good; Scale 0% to 100%"`; one past an end of the
scale is in the range `above the scale` or `below the scale`. `y.unit` is
the unit of the value, the target and the scale.

A `heatmap` (spec §3.5.1) is drawn alone. Its `x`, `rows` and `y` hold one
entry per cell, in any order: the column, the row and the value. Columns
and rows stand in the order in which they first appear, the first row at
the top. A cell that is not in the input, and one whose value is `null`,
has no data: it is drawn hollow, has a row like any other, and its value
is `"–"`. Every cell is an entry of the one series, slot 0, whose name is
the heatmap's `name`; a row has the column as `k`, the row as `ky` and
both, `"Tue, Noon"`, as its heading. `thresholds` splits the values as a
`cells` mark's does. `y.unit` follows the values.

A chart of `radar` marks (spec §3.5.1) holds nothing else. Each mark is a
series over its `x`, the spokes, each at most once in the mark; spokes
stand clockwise from 12 o'clock in the order in which they first appear
across the marks, 3 to 12 of them. The scale runs from 0, or over
`y.domain`, whose lower end is the centre. A `null` value and one below the
centre are missing: no dot, and the outline breaks there. A value past the
rim is drawn on it, and keeps its text.

A chart of `units` marks (spec §3.5.1) holds nothing else. Each mark is a
series over its `x`, the rows, in the order in which they first appear
across the marks. A value v is drawn as ⌊v / `per` + 1/2⌋ icons, so halves
round up (the reference counts a quotient that is a half but for the last
bits of a float, such as 0.35 / 0.1, as one), and its text is v with the `y.unit`; a `null` or negative value is
missing. The icons' outlines, their size and the lines they stand in are
the server's own, but each icon is one closed subpath.

Two to eight `dumbbell` marks (spec §3.3 "Comparisons of categories") over
the same `categories` share a chart with annotations only. Each is a
series of dots, one per category with a value. The y axis need not hold
zero. With exactly two marks the second's value has the parts value and
`Change`, its value less the first's, with its sign: `"58%; Change +12%"`;
the part is left out where either value is missing. Without a `symbol` the
reference gives each mark a shape no other mark of the chart has.

Two to eight `diverging` marks (the same section) over the same
`categories`, from the most negative level to the most positive, share a
chart with annotations only. `y` holds magnitudes; a `null` or negative one
is missing. The first half stacks down from zero and the second half up, or
from half the `neutral` mark's value on either side; values are not scaled
to add up to 100. The automatic y domain reaches as far below zero as above
it, and `y.domain` is in the signed scale. The reference gives the neutral
mark the first slot after all the others'.

A `shape` (spec §3.3 "Shapes") needs a linear x (`floats`, or no x values
yet). Each `shape` mark is drawn as one path of its figures, one subpath
each, in `g.hp-annot` before every rule and range; a shape none of whose
figures is drawn writes nothing. Its figures join the automatic x and y
extents by their bounding boxes. It has no id and takes no annotation key,
so the ids of the rules and ranges beside it are those they would have
without it, and it never has a label drawn. A shape with `over` is drawn
in `g.hp-overlay` instead, in mark order with the other over-shapes.

Formatted text (headings, values, tick labels, the description) is
presentation and is never asserted, except where an assertion quotes a
plain value such as `"1"`, and as a `should` where `annotations-linear`
quotes the reference's description to show which annotations it names
(a time axis's wording is the server's own, so `annotations-time` does not). Where a result depends on a server's own choices
(an automatic domain, slot order, class names the spec only recommends, the
FNV-1a ids), the assertion is marked `should`. So are part labels
(`"Change"`, `"Total"`; a box's `"Low"`, `"Q1"`, `"Median"`, `"Q3"`,
`"High"`, `"Outliers"`, `"n"`; a candle's `"Open"`, `"High"`, `"Low"`,
`"Close"`, `"Change"`; a bubble's size label, `bubble.label`; a pie's
`"Share"`; a funnel's `"Conversion"` and `"Overall"`; a treemap's `"Share"` and `"Of group"`; a dumbbell's `"Change"`; a bullet's and a gauge's `"Target"`
and `"Range"`, and a gauge's `"Scale"`), text that quotes them (a native `<title>`), and
part columns (`th[data-hp-part]`), since spec §3.8 makes part columns a
MAY; the validators' join rule checks part columns wherever a table has
them.

## `checks.json`

- `level`: the highest conformance level the fixture exercises.
- `forbid`: what must appear nowhere in the chart or table:
  - `elements`, `attrs`, `attrPrefixes`: element names, attribute names and
    attribute-name prefixes (`style`, `on*`, `script`);
  - `where`: a list of `{sel, attrs, elements, deep}`: no element matched by
    `sel` (and with `deep`, none of its descendants) carries one of `attrs`,
    and no descendant is one of `elements`. The fixtures use it for the
    no-`transform` rule of spec §3.3.
- `raw.absent`: strings that must not occur in the raw bytes (read without
  any newline translation: `"\r"` means no CR byte).
- `tipsRaw.absent`: characters that must not occur in the raw text of
  `metadata.hp-tips` (the JSON must escape them).
- `server`: a list of assertions. Each one selects elements and checks them:
  - `sel`: a selector in a small subset of CSS: type selectors (matched on
    local names, ignoring namespaces) and `*`, `.class`, `#id`, `[attr]` and
    `[attr="value"]`, compounds of these, and the descendant (space) and
    child (`>`) combinators. `svg` matches the root.
  - `in`: `"chart"` (default) or `"table"`; `frame` picks a frame in `slide/`, `bins-time/`, `annotations-time/` or `above-time/`, or a
    panel in `multiples/`, whose table is `in: "table"` with that `frame`.
    A server that offers no table (spec §3.8 is a SHOULD) skips the `table`
    assertions.
  - `count`: the exact number of matches. Without it, at least one.
  - `classes`: classes every match must have (others are allowed).
  - `attrs`: exact attribute values (after XML decoding).
  - `match`: attribute values as regular expressions (ECMAScript and RE2
    agree on the ones used). The geometry attributes are matched number by
    number with the **number** pattern of spec §1.1, so a default float
    format (`24.0`, `1772546400000.0`) fails.
  - `text`: the exact text content (after XML decoding).
  - `tips`: checks on the JSON in a `metadata.hp-tips` match; each key given
    is checked: `mode`, `count` (number of rows), `k` (every row's key, in
    order), `ky` (every row's second key, in order, `null` for a row
    without one), `cols` (the payload's columns, which must be present and
    equal), `names` (the distinct series names of all rows' entries, in
    order of first appearance), `slots` (the distinct `[slot, name]`
    pairs, in order of first appearance), `entries` (every row's
    entries, in order, as `[name, value]`; a `null` value matches any, as
    servers format numbers their own way), `p` (every row's point key
    `p`, in order, `null` for a row without one), `entryKeys` (every
    row's entries' point keys, their 4th elements, in order, as one list
    per row with `null` for an entry without one) and `ko` (the payload's
    keyboard order, which must be present and equal).
  - `should: true` marks an assertion of a SHOULD or a RECOMMENDED
    derivation (for example the FNV-1a ids). A server may fail it and still
    conform; the Go reference must pass it.
- `unique`: `{sel, attr, in}`: the attribute's values over all matches are
  distinct.
- `stable` (frames): attributes that must be identical across frames.
- `same` (panels): `{sel, attr, should}`: the attribute has one value over
  every match in every panel. A panel without a match is passed over; at
  least two have one.
- `client`: expectations for the reference client, run against the
  reference files:
  - `geometry`: the parsed `data-hp-plot`, `data-hp-x` and `data-hp-y`.
  - `tips`: the parsed payload (`mode`, `n` points, keyboard `ord`, row keys,
    second keys `ky` where given, and the columns `cols` of a grid, absent for
    any other chart).
  - `hover`: a pointer at viewBox coordinates `at` activates `index` (-1: none);
    `scale` and `active` as under `select`. `over`, when given (here and under
    `tooltip`), lists selectors of the elements that lie
    at that position, topmost first (`[]`: none), for a test whose DOM
    cannot hit-test: mode `el` reads what is under the pointer (spec §6.5).
    Under `select`, the `target` of a click or tap, when it is not `svg`,
    is what lies there, unless `over` lists more (a bar and the row band
    under it).
  - `tooltip`: the heading and rows the tooltip shows at `at`; `keys`,
    when given, is the `class` of each row's key, in row order, and
    `symbols` each key's `data-hp-symbol` (spec §6.5), `null` for none.
  - `keyboard`: after focusing the chart and pressing `keys`, the
    `role="status"` region reads `live` (spec §6.5). `consumed`, when
    given, is whether the client called `preventDefault` on the last key:
    one it leaves alone scrolls the page.
  - `select`: a click at viewBox coordinates `click` on `target` (`svg` or
    a selector), a key sequence `keys`, or both (the keys first), dispatches
    `htmx:plot:select` with `detail` (`null`: no event). `clickDetail` is the
    click's `detail` (default 1; 0 is a click from assistive technology or
    script), and `modifiers` the modifier keys held during the click
    (`{"ctrlKey": true}`; none by default). A key written `Shift+Enter`
    holds Shift. `hide` lists selectors whose matches the page's CSS hides
    (`display: none`) before the keys and the click. The `detail`'s
    modifier flags `ctrlKey`, `metaKey`, `shiftKey` and `altKey` are
    `false` where it does not list them. `params` are the parameters the
    event adds to a request; `query` is their
    `application/x-www-form-urlencoded` form. `tap` in place of `click`
    sends two touch taps there (the first shows the tooltip, the second
    selects, spec §6.6); `scale`, when given, draws the chart at that many
    CSS px per viewBox unit (default 1), so that pixel reaches can be
    tested; `active`, when given, is a selector for the one element that
    carries `data-hp-active` afterwards (`null`: none).
  - `marks`: `hover` and `select` cases as above, for the reference client
    with its optional companion `hx-plot-marks.js` loaded (spec §6.5,
    §6.6); `about` says what changes. The cases outside this section hold
    for the client without it. A client without such a companion skips
    the section.
  - `brush` and `keyboardBrush`: a drag from viewBox x `from` to `to` inside
    the plot, or a key sequence, on a chart whose ancestor carries
    `hx-plot:brush`, dispatches `htmx:plot:brush` with `detail`; `rect` is
    the `rect.hp-brush` drawn (viewBox units). After a pointer brush the
    browser's `click` dispatches no select.
  - `slide`: the decision between two frames (`result` `slide`, `snap` or
    `none`, with the `reason` of spec §6.8.3), and for a slide the shift `s`
    and the map `x_old = a · x_new + b`, within `tolerance`. `scale` is the
    chart's CSS px per viewBox unit (default 1) and `config` overrides the
    settings of spec §6.3.
  - `anchored`: the elements that move during a slide (`count`, the
    `selectors` that define them, and some that must not move), the start
    transform per kind of element (`effects`; numbers within `tolerance`),
    and where some of them start (`positions`).
  - `panels` (`multiples/`): every panel on one page inside one
    `hx-plot:brush`. `keyboard` focuses `panel`, presses `keys` and expects
    the status `live`; `brush` drags from `from` to `to` in each panel in
    turn, and each dispatches the same `x0` and `x1` with its own chart id
    of `charts`.
  - `brushAcrossSwap`: a pointer drag that starts on one frame and ends after
    a swap to the next; the press keeps its data value (`anchorAfter` is
    where the rectangle's anchor is redrawn in the new frame).

In `params.json`, `client` cases give a request's URL (`action`), the body
already collected, the autosize box (the `hx-plot:autosize` element at or
above the request's target; `null`: none), `metaCharacter` when htmx has
one, and the triggering event, and list what the extension `adds`; `url` is
informative (htmx builds it). `server` cases give a query string and what a
server reads from it:

- `size`: `default` is the server's own `[width, height]`, `want` what it
  uses (spec §4.6; in Go, `hx.Size(r, defW, defH)`).
- `select`: `ok` is whether a selection is present (`hp-x` non-empty;
  `hp-key` or `hp-y` alone is none); `chart`, `x`, `series`, `key`
  (`hp-key`) and `y` (`hp-y`; both `""` when absent from the case) are the
  raw values; `time` is `x` parsed
  as a time value and written canonically.
- `brush`: `ok` is whether both `hp-x0` and `hp-x1` are present; `chart`,
  `x0`, `x1` are the raw values; `times` are the two parsed and ordered as
  time values in UTC (a value without offset is read as UTC), `timesIn` the
  same with values without offset read in `zone`, and `floats` the two
  parsed and ordered as finite numbers. `"error"` means parsing must fail;
  a server then ignores the brush (spec §5.3).

## Changing a fixture

The reference files are the Go renderer's output, and `TestConformance`
(`conformance_test.go` in the module root) fails when the renderer no
longer reproduces them byte for byte. (They were first made by applying
exactly the spec-1 changes to the v0 output; the spec-1 renderer now
reproduces them unchanged.) After an intentional renderer change,
regenerate them with `go test ./plot -run Conformance -update` and review the
diff like a golden file. `TestConformance` also runs every `server`
assertion (including `should`) and the spec's universal checks
(`speccheck_test.go`) on them. A change to `checks.json` is a change to
the spec: change [spec/spec.md](../../spec/spec.md) in the same commit.
