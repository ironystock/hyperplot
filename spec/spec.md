# hx-plot wire specification

**Spec version 1** · Status: draft for rev 2 · 2026-11-26

This document defines how a server and the `hx-plot` htmx 4 extension (npm
`htmx-ext-plot`, file `hx-plot.js`) talk to each other about charts: the
markup a server sends, the attributes page authors write, the request
parameters the extension adds, the events it dispatches and what it does
during a swap. A server written in any language can implement it from this
document alone. The Go module `github.com/ironystock/hyperplot` is the
reference server, `client/hx-plot.js` is the reference client, and
[`spec/conformance/`](../spec/conformance/README.md) holds fixtures
that pin this text to bytes.

Why the extension is the product and Go is the reference: see
[ADR 0005](../docs/adr/0005-htmx-community-first.md). How the Go library implements
it: [DESIGN.md](../docs/DESIGN.md).

## Contents

1. [Conventions](#1-conventions)
2. [Conformance](#2-conformance)
3. [The chart document (Level 1)](#3-the-chart-document-level-1)
4. [Live updates (Level 2)](#4-live-updates-level-2)
5. [Gestures (Level 3)](#5-gestures-level-3)
6. [The extension](#6-the-extension)
7. [Security considerations](#7-security-considerations)
8. [Accessibility considerations](#8-accessibility-considerations)
9. [Names, versions and changes from pre-spec output](#9-names-versions-and-changes-from-pre-spec-output)
10. [Appendix A: FNV-1a keys](#appendix-a-fnv-1a-keys)
11. [Appendix B: an exchange, and helpers in Python](#appendix-b-an-exchange-and-helpers-in-python)
12. [Appendix C: class names (informative)](#appendix-c-class-names-informative)

## 1. Conventions

The key words MUST, MUST NOT, REQUIRED, SHALL, SHALL NOT, SHOULD, SHOULD NOT,
RECOMMENDED, NOT RECOMMENDED, MAY and OPTIONAL are to be interpreted as
described in BCP 14 (RFC 2119, RFC 8174) when, and only when, they appear in
all capitals.

- **Server**: whatever produces chart markup and answers requests.
- **Client**: the extension script running in the browser.
- **Author**: the person writing the page that contains charts.
- **Chart**: one `<svg class="hp">` element and its content. A **frame** is
  one rendering of a chart; live charts replace frames with newer frames.
- **Plot**: the rectangle inside the chart where data is drawn.
- **Data mark**: a mark that draws data and has hover rows: a line,
  area, bar or dot series, and the marks §3.5's mode rule names.
  Reference lines (rules) and other annotations are not data marks.
- **Series**: one named, coloured set of values. A data mark is one
  series, except a mark that draws the parts of one whole, each in its own
  colour (a pie's slices), which draws one series per part. In a chart of
  parts in groups (a treemap), each group is one series.
- **viewBox units**: the chart's own coordinate system (`viewBox="0 0 W H"`).
  **CSS px**: page pixels.

### 1.1 Value forms

These forms are used wherever this document says so. Producers MUST write
them exactly; consumers MUST accept the wider input stated.

| Form | Producers write | Consumers accept |
|---|---|---|
| **number** | a finite JSON number (RFC 8259 §6) in its shortest round-trip form, formatted like ECMAScript `Number.prototype.toString`: `1`, `2.5`, `0.001`, `1e+21`, `1e-7` | any finite JSON number |
| **epoch ms** | a number: milliseconds since 1970-01-01T00:00:00Z, fractional when needed | the same |
| **time value** | an RFC 3339 `date-time` in UTC with `Z`, in years 0001 to 9999; fractional seconds only when non-zero, without trailing zeros, at most 9 digits: `2026-03-03T14:05:00Z`, `2026-03-03T14:05:00.25Z` | any RFC 3339 `date-time` (any offset, any number of fraction digits) |
| **linear value** (an x value on a linear or a log axis) | a number | a number |
| **category** | the category string itself | the same |
| **key** (of an x value, or of a row in mode `el`) | the time value, linear value or category of that x, by axis kind; in mode `el` the row's category (§3.5.1), as is a row's second key, `ky` | the same; clients treat keys as opaque strings |

The **number** form is required where a value is compared as text or read
back by a server: row keys `k`, the `data-hp-*` geometry attributes, and
`hp-x0`/`hp-x1` on a linear axis. A key written with a language's default
float formatting (Python's `str(2.0)` is `"2.0"`) is not the number form and
will not match. Coordinates in the hover metadata (§3.5) MAY be any finite
JSON number.

Every value in the **number** form matches this regular expression
(ECMAScript and RE2 syntax), which the fixtures use to check it:

```
^-?(0|[1-9][0-9]*)(\.[0-9]*[1-9])?(e[+-][1-9][0-9]*)?$
```

It rejects a trailing `.0`, trailing zeros in a fraction, leading zeros, `E`
and an exponent without a sign. Matching it is necessary, not sufficient: the
form is also the shortest one (`1000`, not `1e+3`; `0.1`, not
`0.10000000000000001`).

Go's `encoding/json` writes `float64` exactly as **number** requires, and
`time.Time.UTC().Format(time.RFC3339Nano)` writes a **time value** for times
in years 1 to 9999 (outside them it writes forms such as `-0249-…` and
`12000-…`, which are not RFC 3339, and year `0000`, which Python's
`datetime` cannot read; a server rejects such data or leaves it out).
Appendix B has Python equivalents.

## 2. Conformance

### 2.1 Server levels

Levels are cumulative: a Level 2 server also meets Level 1.

| Level | Name | A server at this level | The page gets |
|---|---|---|---|
| 1 | Static | emits charts per §3 | native `<title>` tooltips on the elements §3.7 names without script; with the client: tooltips, crosshair, band highlight, keyboard reading and announcements, on any page, with or without htmx |
| 2 | Live | also emits §4 identity, geometry and keys, and serves frames over htmx polling or SSE | morph updates that keep hover and keyboard state, sliding windows, tables that keep their place, open disclosures that stay open, 304s for unchanged polls (with `hx-ptag`) |
| 3 | Interactive | also reads the §5 gesture parameters | drill-down on click or Enter, and brush-to-zoom with history |

A server SHOULD state its level. The Go reference meets Level 3.

### 2.2 Client

The reference client implements every level. Another client claiming spec 1
MUST implement §6 for each level it claims and MUST ignore attributes,
classes, JSON fields, entry elements (§3.5) and parameters it does not
know (apart from copying a series' author classes onto its tooltip keys,
§6.5). It MUST treat an x kind it does not know like `band`, and a y kind
it does not know as no y geometry (§4.2). It MUST also ignore a
hover-metadata `mode` it does not know: it
offers no hover, keyboard reading or select for that chart, whose native
titles (§3.7) and table (§3.8) remain.

### 2.3 Versions

The root attribute `data-hp` carries the spec version, `1` for this
document. Additions that a version-1 client can ignore (a new optional
attribute, a new JSON field) keep version 1: point classes and point keys
(`data-hp-key`, the row field `p`, the select detail's `key` and the
parameter `hp-key`; §3.3, §3.5, §5.1, §6.6) were added that way, and a
version-1 client that knows nothing of them reads such a chart correctly
and selects without a key; so was the keyboard order `ko` (§3.5, §6.5),
which such a client ignores, stepping left to right; so were point keys
in modes `x` and `band` (`data-hp-key` on bars and waterfall steps, an
entry's point key as its 4th element, and `hp-key` sent from it; §3.3,
§3.5, §5.1, §6.6), which a version-1 client ignores, as it ignores any
entry element past the value, so that it selects without a key; and so
were the select detail's modifier flags `ctrlKey`, `metaKey`, `shiftKey`
and `altKey` (§6.6), which no parameter carries; and so were dots drawn
as symbols (`path.hp-dot` and `data-hp-symbol`; §3.3, §6.5), whose `d` is
written so that a version-1 client of before them finds, hovers and
selects each point (it shows the plain key in the tooltip, and squeezes a
symbol while a slide changes the scale, both cosmetic; the
`hx-plot-marks.js` of v0.19.0 counts only circles as keyed dots, and its
`hx-plot-tween.js`, which works only where CSS cannot set `d` (Safari),
makes the client lose the symbols' elements after a value change, so that
it shows and selects points the page's CSS hides: a page takes the core and
its companions from one release). Client behaviour that
changes no markup stays within version 1 too, as the v0.17.0 tie rule
did (§6.5); since v0.19.0: Ctrl+Enter and Meta+Enter select (§6.5,
§6.6); the tooltip takes no pointer events, and the pointer's hold on it
is decided by the tooltip's box (§6.5); and the reference client's
optional companion `hx-plot-marks.js` hovers and selects keyed dots in
mode `x` (§6.5, §6.6) and marks the active keyed mark with
`data-hp-active`, an attribute only the client writes (§3.3, §6.8.8);
and the console warning when htmx did not load first went from SHOULD
to MAY (§6.1), the reference client no longer giving it. Servers do
nothing new for any of them, and a client without them reads every
chart as before. Since v0.19.0 too, a mode `band` row's heading `t` MAY
be the server's words for the band in place of its category, the table's
row header, the native titles and `k` keeping the category (§3.5, §3.8):
a version-1 client shows `t` as any heading, and a server that writes
the category, as before, is unchanged. The `log` kinds of `data-hp-x`
and `data-hp-y` (§4.2) were added within version 1 as well: a version-1
client already had to treat an x kind it does not know like `band`, so it
hovers, steps and selects on a log x axis, whose positions it reads from
the metadata, and neither slides nor brushes it; and it has no use for
the y kind, no behaviour in §6 reading `data-hp-y`. So were bars over the
intervals of
a time or linear axis (`hp-bin`, a histogram; §3.3, §3.5, §4.1, §4.2),
which a version-1 client reads as any chart in mode `x`: the tooltip, the
keyboard, the slide and the brush need nothing new. The hover mode `el` and its
targets (§3.5, §3.5.1, §6.5) were added within version 1 as well: a
client that does not know the mode ignores the metadata (§2.2), and the
chart carries no numeric x scale that would invite a slide or a brush
(§4.2), so it reads by its native titles and its table. Horizontal charts,
funnels, treemaps, heatmaps, radars and unit charts (§3.5.1) use it on the
same terms. A new mode keeps
version 1 only on those terms. A row's second key, `ky` (§3.5), its
request parameter `hp-y` (§5.1) and `y` in the select detail (§6.6) were
added within version 1 too: a version-1 client that knows mode `el` but
not `ky` shows, steps and reads such a chart the same and selects without
`hp-y`, so a server that needs both keys treats that select as one that
names no single row (§5.2). So was `cols`, the number of columns of a grid
(§3.5): a client that knows mode `el` but not `cols` ignores the field,
as any it does not know, and steps through the cells one after another in
row order, reading and selecting each one right. The ranges and targets of bullet charts and
gauges (`g.hp-ranges`, `hp-target`; §3.3, §3.5.1, §4.1) were added within
version 1 as well: a version-1 client never reads a range, clicks and
hovers over one as over the empty plot, takes a target for one more mark of
its series, and shows a gauge as any chart in mode `el`. So were dumbbell
and diverging bar charts and the labels at the ends of lines (§3.3, §4.1):
their rows are those of any chart in mode `band`, `x` or `el`, a dot is
clicked as a mark of its series, and the client reads no link and no label.
Any change that
would make a version-1 client misread a chart increments it. A client that meets a chart
whose `data-hp` is a version it does not know MUST NOT use that chart's
geometry (§4.2) and MAY still offer Level 1 behaviour if the metadata
parses. A chart whose `data-hp` is empty or missing is pre-spec output
(§9.2) and gets Level 1 behaviour only.

## 3. The chart document (Level 1)

### 3.1 Embedding

A chart is an `<svg>` element in the SVG namespace, inlined in an HTML page
or fragment. Its markup MUST be well-formed XML (so the same bytes also work
as a standalone `.svg` file) and MUST parse to the same tree under the HTML
parser (no constructs the two parsers read differently; §3.5 and §3.6 cover
the ones that matter). It MUST NOT contain a raw CR byte (§3.6), which keeps
it intact in SSE messages and in repositories that normalize line endings.
Fragments are served as `text/html; charset=utf-8`. A chart saved as a file
MAY be served as `image/svg+xml`; shown on its own or through `<img>`, it
gets only the native fallback (§3.7).

### 3.2 The root element

| Attribute | Value | Requirement |
|---|---|---|
| `xmlns` | `http://www.w3.org/2000/svg` | MUST |
| `id` | the chart id (§4.1): only ASCII letters, digits, `-`, `_`, `:` and `.` (it appears in `url(#…)`); it SHOULD start with a letter | MUST |
| `class` | space-separated; MUST include `hp`; `hp-anim` opts the chart in to animated updates (§6.8); MAY carry author classes after the `hp-*` ones, under the rules of §3.3 (never `hp` or `hp-*`), for a page's own stylesheet | MUST |
| `viewBox` | `0 0 W H`, W and H positive numbers | MUST |
| `width`, `height` | W, H | SHOULD |
| `role` | `img` | MUST |
| `aria-labelledby` | `{id}-title` | MUST |
| `aria-describedby` | `{id}-desc` (not also in `aria-labelledby`, which would make browsers read the description twice: in the name and again as the description) | MUST |
| `tabindex` | `0` (a client MAY set `-1` while CSS hides every point, §6.5) | MUST |
| `data-hp` | `1` | MUST |
| `data-hp-plot` | the plot rectangle (§4.2) | MUST at Level 2 |
| `data-hp-x` | the x scale (§4.2) | MUST at Level 2 when the chart has x values in modes `x`, `band` and `xy`; MAY be omitted otherwise; in mode `el` absent or `band`, never `time` or `linear` |
| `data-hp-y` | the y scale (§4.2) | MUST at Level 2 in modes `x`, `band` and `xy`; MUST be absent in mode `el` |
| `font-family`, `font-size` | presentation defaults | SHOULD |

The root MUST NOT carry `style`, `transform` or any `on*` attribute.

Author classes on the root let a page style a whole chart from its own
stylesheet: for example, a page that renders a chart twice, wide and
narrow, shows one of the two at each width. The client reads the root's
classes as tokens (`svg.hp`, and `hp-anim` among the words of `class`),
so author classes change nothing it does.

### 3.3 Required and conventional descendants

The first child element MUST be `<title id="{id}-title">` holding the
chart's accessible name, and the second child element `<desc
id="{id}-desc">` holding a short factual description (chart type, series,
the range of each axis). Whitespace text between elements is allowed; it
SHOULD be the same in every frame, because the morph matches text nodes by
position. The rest SHOULD follow this order, which keeps morph matching
stable (§4.4):

```xml
<svg …>
  <title id="{id}-title">…</title>
  <desc id="{id}-desc">…</desc>
  <defs><clipPath id="{id}-clip"><rect …/></clipPath></defs>
  <g class="hp-legend" aria-hidden="true">…</g>                    when shown
  <text class="hp-axis-label hp-ylabel">…</text>                   when labelled
  <g class="hp-grid" aria-hidden="true">…</g>
  <g class="hp-annot" clip-path="url(#{id}-clip)" aria-hidden="true">…</g>   annotations
  <g class="hp-ranges" aria-hidden="true">…</g>                    ranges behind bars
  <rect class="hp-band-hl" visibility="hidden" …/>                 mode band
  <g class="hp-marks" clip-path="url(#{id}-clip)">
    <g id="{id}-s-{key}" class="hp-series hp-s{N}" data-hp-series="{name}">…marks…</g>
  </g>
  <g class="hp-overlay" clip-path="url(#{id}-clip)" aria-hidden="true">…</g>   shapes over the data
  <g class="hp-axis hp-axis-x" aria-hidden="true">…<text class="hp-tick">…</text></g>
  <g class="hp-axis hp-axis-y" aria-hidden="true">…</g>
  <g class="hp-rules" aria-hidden="true">…</g>
  <g class="hp-marks hp-above" clip-path="url(#{id}-clip)">        series over the axes and rules
    <g id="{id}-s-{key}" class="hp-series hp-s{N}" data-hp-series="{name}">…marks…</g>
  </g>
  <g class="hp-labels" aria-hidden="true">…</g>
  <g class="hp-hover" aria-hidden="true">
    <line class="hp-crosshair" visibility="hidden" …/>               mode x
    <metadata class="hp-tips">{JSON}</metadata>
  </g>
</svg>
```

What the client relies on, and so what a server MUST emit:

| Element | Requirement |
|---|---|
| `g.hp-hover` | exactly one, holding exactly one `metadata.hp-tips` (§3.5) |
| `line.hp-crosshair` in `g.hp-hover` | in mode `x`: exactly one, `visibility="hidden"` |
| `rect.hp-band-hl` | in mode `band`: exactly one, `visibility="hidden"`, before `g.hp-marks` so it paints under the bars |
| `g.hp-annot` | when present: a child of the root, before `g.hp-marks`, carrying the plot's clip path, `clip-path="url(#{id}-clip)"` (annotations, below) |
| `g.hp-ranges` | when present: at most one, a child of the root, after `g.hp-annot` and before `rect.hp-band-hl` and `g.hp-marks` (ranges and targets, below) |
| `g.hp-overlay` | when present: a child of the root whose previous element sibling is the `g.hp-marks` without `hp-above`, carrying the plot's clip path, `clip-path="url(#{id}-clip)"`, and holding only `path.hp-shape` children (shapes over the data, below) |
| `g.hp-marks.hp-above` | when present: at most one, a child of the root whose next element sibling is `g.hp-labels` (which a server that writes this group MUST write too, empty if need be), after the `g.hp-marks` without `hp-above`, carrying the plot's clip path, `clip-path="url(#{id}-clip)"`, and holding only `g.hp-series` children (series over the axes and rules, below) |
| `[data-hp-i]` | in mode `el`: the targets, at most one element per metadata row, inside `g.hp-marks`, none containing another (§3.5.1) |
| `g.hp-series` | one per series (§1), at most 8 per chart, inside `g.hp-marks` (either one, below), with class `hp-s{N}` and `data-hp-series` holding the series' full display name |

N, the series' **slot**, is an integer from 1 to 8, unique in the chart; the
stylesheet colours series by slot. Slots SHOULD be assigned in series order
starting at 1, skipping any slot an author pinned to a series (pinning keeps
a series' colour when other series come and go).

One series of a mark that draws the parts of a whole MAY be the **rest**:
the parts too small to show, summed (a pie's Other). It takes a slot like
any series, and its group and its legend key MAY carry `hp-neutral` after
`hp-s{N}`, which draws it in neutral ink in place of the slot's colour, so
that it never reads as one more category. The middle level of a diverging
bar chart (below) MAY carry it too; its entries keep its slot, by which a
client finds the group and gives the tooltip's key the same ink. As no one
sees that slot, a server SHOULD give it the one after all the other
levels', so that levels that touch have neighbouring slots. In mode `el`, `g.hp-labels`
SHOULD carry `pointer-events="none"`, so that a label over a target does
not hide the target's native title.

A series group MAY carry further classes after `hp-series` and `hp-s{N}`:
**author classes**, which a page's own stylesheet uses to style that series
(§3.4). An author class MUST NOT be `hp` or begin with `hp-`, in any letter
case (§9.1; quirks-mode pages match classes case-insensitively, and a
second `hp-s{N}` would give the group two slots). A server that writes
author classes on a series group SHOULD write the same classes, after the
`hp-*` ones, on every other element it marks with that series' `hp-s{N}`:
its legend keys and its end dot. A server SHOULD limit them to ASCII
letters, digits, `-` and `_`, starting with a letter. Annotation elements
(below: `line.hp-rule-x`, `path.hp-span` and `path.hp-shape`) MAY carry
author classes too, after their `hp-*` classes and under the same rules,
so that a page can style a rule, a range or a shape from its own
stylesheet. A server SHOULD NOT
write them on an annotation's label, which keeps the muted label colour,
as series labels do.

**Point classes and keys.** A data element that draws one point (a dot or
a bubble, `circle.hp-dot`, or a symbol, `path.hp-dot`, below) MAY carry author classes of its own, after its
`hp-*` classes and under the same rules, so that a page can style or hide
single points from its own stylesheet (`.hp .missed{display:none}`); a
server that writes them on a point SHOULD write the same classes, after
the `hp-*` ones, on that point's label (`text.hp-dot-label`), so that one
rule hides a point and its label together, and SHOULD NOT write them
anywhere else (the series group, legend keys, tooltip keys or the table).
Such an element MAY also carry `data-hp-key="{key}"`, a key of the
server's own for that point (the id of the event it draws, for example):
any text, escaped as attribute text (§3.6), not necessarily unique, and
absent for a point without one. So MAY a bar (`path.hp-bar`, a waterfall
step's included), for the record it draws. In mode `xy` the same key goes
in the point's metadata row as `p` (§3.5), and in modes `x` and `band`
in its series' entry of the row of its x value, as the entry's point key
(§3.5): that is what a select sends back (§5.1, §6.6); the attribute is
for the page's own scripts and styles. A
client MUST NOT rely on any class outside `hp` and `hp-*` (beyond copying
a series' author classes onto its tooltip keys, §6.5), nor on
`data-hp-key`: neither changes what it reads, hovers or selects, and the
key it sends comes from `p` or an entry's point key. What the page's own CSS hides through such
classes, the client leaves out (§6.5), by reading the computed visibility,
never the class names. Point classes and keys, and the keys of bars and
of points in modes `x` and `band`, were added within spec version 1.

**Dot symbols.** A server MAY draw a dot (not a bubble) as a **symbol** in
place of its circle, so that kinds of point differ by shape and not by
colour alone: a `path.hp-dot`, in the circle's place in the series group,
with the circle's `fill`, `stroke` and `stroke-width`, its `<title>` and
its author classes and key. Its `d` MUST be

```
M{cx},{cy}H{cx}V{cy}M{x},{y}L{x},{y}L{x},{y}…Z
```

that is, the point's centre three times over, which draws nothing, then
one or more closed outlines, each an absolute `M`, two or more absolute
`L` and a `Z`. Every pair is written out, as plain decimals without
an exponent, with a comma or a space between x and y; more white space
around a command or a number changes nothing. A client finds the
point by the opening (the numbers a circle has in `cx` and `cy`; to a
client that knows only cells, below, they are an empty rectangle there),
and how far the symbol reaches by the outline's corners. The element
SHOULD carry `data-hp-symbol="{name}"`, the symbol's name, one of the
reference's where its outline is:

| Name | Outline, for a dot of radius r | Farthest corner |
|---|---|---|
| `square` | an upright square | 1.253 r |
| `x` | a cross of two bars, turned by 45° | 1.253 r |
| `triangle` | an equilateral triangle, apex up | 1.555 r |
| `triangle-down` | the same, apex down | 1.555 r |
| `diamond` | a square on its corner | 1.253 r |

A symbol SHOULD have the area of the circle it stands for, πr², and its
centroid at the point, so that symbols of one radius weigh about the same;
`stroke-linejoin="round"` keeps its ring even. A ring centred on the
edge eats into thin arms, so the reference draws an `x`, and no other
symbol, with `paint-order="stroke"` (a small `x` then shows more ink than
the others, whose edge the ring covers). Labels and the clip path SHOULD
allow for the farthest corner as they do for a circle's radius. When a
whole series is drawn as one symbol, its series group SHOULD carry the
name in `data-hp-symbol` too, and so SHOULD its legend key, a
`path.hp-key` of the outline alone; symbols of single points change
neither. The attribute is for the tooltip's key (§6.5) and the page's
styles: a circle has none, and a client MUST read a chart alike with any
value of it, or without it. Symbols change nothing in the metadata or the
table, so a page SHOULD name in its text or legend what they mean. A morph
that gives an element another symbol shows it at once where the two `d`
have different commands; the reference gives each symbol its own number
of corners for that. Dot symbols were added within spec version 1.

**Annotations.** Vertical rules (at an x value) and shaded ranges (an x
range, or a y range across the plot) are annotations, not data: they take
no slot and have no legend entry, no metadata row and no table row. A
server SHOULD draw them in one `g.hp-annot` after `g.hp-grid`, so that
they paint under the data: a rule as `line.hp-rule.hp-rule-x`, a range as
`path.hp-span` (a path, not a `rect`, so that a slide's `scaleX` and a
`d` transition apply to it), and each one placed at an x value or over an
x range with class `hp-xa` too, so that it slides with the data (§6.8.3).
`g.hp-annot` MUST be a child of the root, come before `g.hp-marks` and
carry the plot's clip path: an x-anchored annotation is drawn at its data
position even when that is outside the plot (a server MAY clamp
coordinates far outside the viewBox, the reference at ±10⁶ units), and
only the clip keeps it, and the part of it sliding in or out, inside the
plot. Their labels go in `g.hp-labels` as `text.hp-label.hp-rule-label`,
with `hp-xa` for those placed at an x value. A server SHOULD leave out the
label of an annotation outside the plot, and MAY name the annotations
inside it in the description. Their ids are in §4.1. In a horizontal
chart (§3.5) a rule at a category runs across the plot and a range of
values down it, and none of them carries `hp-xa`: nothing there slides.

**Shapes** are annotations too: lines, arcs, circles and rectangles placed
in data units on linear axes, such as the markings of a rink, a court
or a floor plan drawn under the data. A server SHOULD draw them in
`g.hp-annot`, before its rules and ranges so that they paint under them,
each as a `path.hp-shape` with `hp-xa` (so that, on a sliding linear x,
a shape moves with its data, §6.8.3), stroked, or with `hp-shape-fill`
too when it is filled, and its coordinates in root viewBox units like
every other annotation's. One path MAY hold several figures as subpaths.
A shape is decoration, never data: besides having no slot, legend entry,
metadata row or table row, it MUST NOT carry `tabindex` or contain a
`<title>`, and it has no id and no label of its own (§4.1). A morph
matches it by position, so a server SHOULD draw the same shapes in the
same order in every frame of a live chart. Shapes were added within spec
version 1: a version-1 client that knows nothing of them reads a chart
with shapes correctly, sliding them as it slides any `hp-xa` element, and
never hovers or focuses them.

A shape that must show **over the data** (a rink's lines over opaque
cells, below) goes in `g.hp-overlay` instead: a child of the root straight
after `g.hp-marks`, with the plot's clip path and `aria-hidden="true"`,
holding nothing but `path.hp-shape` elements, each as above. It paints
over the marks and under the axes, labels and hover machinery, so it
never hides a tick, a label or the focus ring, and the pointer still
reaches the data through it (the client hit-tests by position, §6.5). A
server writes `g.hp-overlay` only when a chart has such a shape, and
SHOULD then write it in every frame. `g.hp-overlay` was added within spec
version 1: a version-1 client reads a chart with it correctly.

**Series over the axes and rules.** A series whose marks must show over
the x axis line and the horizontal rules (event markers on a zero line
that a page draws as a heavy rule) MAY be drawn in a second `g.hp-marks`,
with class `hp-marks hp-above`: a child of the root straight before
`g.hp-labels`, and so after the axes and `g.hp-rules`, with the plot's
clip path and, like the first, no `aria-hidden`, holding nothing but
series groups. Each is written exactly as in the first `g.hp-marks` (id,
classes, author classes, `data-hp-series`, marks and their `<title>`s,
and no `clip-path` or `mask` of its own); only its parent differs. It
paints over the other marks, `g.hp-overlay`, the axes and the rules, and
under the labels, end dots and `g.hp-hover`. `g.hp-labels` is otherwise
a SHOULD (below), but a server that writes this group MUST write
`g.hp-labels` too, empty when the chart has no labels, so that the group
has its place. What this document says of
`g.hp-marks` holds for both groups, except where it places the first:
`g.hp-annot` and `rect.hp-band-hl` come before it, and `g.hp-overlay`
straight after it. A chart with the second group still has the first,
empty when every series is drawn above. A server writes the group only
when a chart has such a series, SHOULD then write it in every frame, and
SHOULD keep each series in the same group from frame to frame (the morph
would otherwise move it between groups by its id). The group was added
within spec version 1: a version-1 client finds series groups wherever
they are (§6.5, §6.6, §6.8.3), so it reads, hovers, selects and slides
these series as it does the others. A client that moved only the first
`g.hp-marks` during a slide would leave them in place until the slide
ends, a cosmetic difference, not a misreading.

**Cells** are a data mark for binned positions (a shot map's counts or
rates): a grid of square cells in data units on linear axes, each
coloured by the step its value falls in. A series of cells is drawn as
one `path.hp-cell` per cell with a value, in its series group, in
row-major order with the bottom row first, each a rectangle
`M{left},{bottom}H{right}V{top}H{left}Z` in root viewBox units with
`fill="currentColor"` and a `<title>` (§3.7); a cell without a value is
not drawn. Cell i of a grid with corner (x0, y0), side `size` and `cols`
columns covers [x0 + c·size, x0 + (c+1)·size) × [y0 + r·size,
y0 + (r+1)·size), with c = i mod cols and r = ⌊i / cols⌋; its centre is
(x0 + (c + ½)·size, y0 + (r + ½)·size). Each edge and centre coordinate
is computed in float64 with the product rounded before the sum (no fused
multiply-add): first c·size (or (c + ½)·size), then x0 (or y0) plus it,
so that every server finds the same edges and centres, and from the
centres the same keys (§4.1). Thresholds t₁ < … < tₙ₋₁ split the values
into n steps, 2 ≤ n ≤ 7: a value v is in step 1 when v < t₁,
in step n when v ≥ tₙ₋₁, and otherwise in step i + 1 for the i with
tᵢ ≤ v < tᵢ₊₁ (a value on a threshold is in the step above it). Step j of
n takes the ramp class `hp-q{N}`, N from this table, so that the steps
spread over the ramp's seven colours:

| n | classes of steps 1 … n |
|---|---|
| 2 | `hp-q2`, `hp-q6` |
| 3 | `hp-q1`, `hp-q4`, `hp-q7` |
| 4 | `hp-q1`, `hp-q3`, `hp-q5`, `hp-q7` |
| 5 | `hp-q1`, `hp-q2`, `hp-q4`, `hp-q6`, `hp-q7` |
| 6 | `hp-q1`, `hp-q2`, `hp-q3`, `hp-q5`, `hp-q6`, `hp-q7` |
| 7 | `hp-q1` … `hp-q7` |

A cell SHOULD also carry the fallback `fill-opacity` of its class (§3.4).
Cells take a slot like any series but are read in mode `xy` (§3.5) at
their centres, with slot 0 in their rows, because the ramp, not the slot,
colours them. Their legend, when shown, SHOULD give one key per step
(`rect.hp-key.hp-q{N}` with the step's range) in place of the series'
own entry. A chart SHOULD hold at most one series of cells, and SHOULD
draw beside it only dots and annotations: a line or bar would put the
chart in another mode, where cells cannot be read. Cells were added
within spec version 1: a version-1 client reads them as scatter points.
A heatmap (§3.5.1), whose cells stand in rows and columns of categories,
takes its steps, their classes and its legend by the same rules.

**Ranges and targets.** A chart that measures values against a scale of
its own (a **bullet chart**, one bar per category; a **gauge**, §3.5.1)
MAY shade the **ranges** of that scale (poor, satisfactory, good) and mark
a **target** beside each value.

- *Ranges.* Behind bars, in `g.hp-ranges`: one `path.hp-range.hp-range{N}`
  per range, over every category at once, N from 1 upwards from the start
  of the scale. The group is decoration: it stands outside `g.hp-marks`
  and every series group, so it holds no series, no target of mode `el`
  and no id, and a click on it names a category and no series (§6.6). A
  range holds every value above the end of the range before it, up to and
  including its own end; the first starts where the scale does. Ranges
  SHOULD be drawn in tints of the text colour and never in a hue, so that
  they carry no state by colour (red, amber, green), and tints that keep a
  bar readable over them are too close to tell apart: a server SHOULD draw
  a line at each range's end (`path.hp-range-edge`, in the muted text
  colour), and SHOULD write the range a value falls in as a part of the
  value (§3.5).
- *Targets.* A target is a mark of its series: a `path.hp-target` in the
  series group, straight after the bar it belongs to, across the bar and
  longer than the bar is thick, so that it reads by its shape, in the text
  colour and not in the slot's. It MUST have an id of its own (§4.1), and
  SHOULD have the `<title>` its bar has (§3.7). A category with a target
  and no value has its target alone.
- *Text.* The value of such a row SHOULD be the value, the target and the
  range, as parts (§3.5): `"270 K; Target 250 K; Range Good"`. A value past
  the last range is in no range and says so (`"Range above Good"`); a
  value, a target or a range that is missing is left out, as every part is,
  so a bullet with a target alone reads `"Target 200 K"`. A gauge without
  a value reads `"–"` alone (§3.5.1).

The legend, when it shows ranges, has a key per range
(`rect.hp-key.hp-range`, outlined, as the tints are faint) and one for the
target (`rect.hp-key.hp-target`). Ranges and targets were added within spec
version 1; the [`bullet-band`](../spec/conformance/bullet-band/checks.json)
and [`bullet-el`](../spec/conformance/bullet-el/checks.json) fixtures show
them.

**Comparisons of categories.** Three charts compare a few measurements of
each category. All were added within spec version 1.

- *Dumbbells.* A **dumbbell chart** draws a dot per category for each of
  two or more series, and in each category a line from its lowest dot to
  its highest. It is read in mode `band` (`el` when horizontal), a row per
  category that lists every series. The dots are `.hp-dot` in their series
  group and MUST each have an id (§4.1), so that a morph moves a dot to its
  new value; plain dots need none. The lines, `path.hp-link`, are of no
  series: they MUST lie in `g.hp-marks` outside every series group, and
  SHOULD come before the series, so that the dots cover their ends, and let
  the pointer through (`pointer-events="none"`), so that a click on one
  names the category alone (§6.6). A category with fewer than two values, or whose
  values are equal, SHOULD have no line. Which dot is which MUST NOT rest
  on colour alone, as it is all that gives a change its direction: the
  reference gives each series a symbol (above). Dots at one place SHOULD
  stand side by side, or the last would hide the others. With two series
  the second's value SHOULD give the change from the first as a part
  (§3.5): `"58%; Change +12%"`.
- *Slopes.* A **slope chart** is lines over two or more categories, read in
  mode `x` as such lines are, with the series' name and value beside each
  line's first and last point: `text.hp-label.hp-end-label` in
  `g.hp-labels`. Labels that would collide SHOULD be moved apart and not
  dropped, as the names are what tells the lines apart without colour, with
  a `path.hp-leader` from a label that moved back to its point. The
  `hp-leader` elements SHOULD come after all the labels and the labels
  SHOULD keep the order of the series, whichever stands higher, as a morph
  matches both by position (§4.4).
- *Diverging bars.* A **diverging bar chart** stacks the levels of a scale,
  such as the answers from "Strongly disagree" to "Strongly agree", on both
  sides of a centre line at zero: the first half of the series, from the
  most negative, below it (left of it when horizontal), and the second half
  above it (right). The middle one of an odd number is centred on the line,
  half on either side, as one bar. The segments are bars, `path.hp-bar`
  with a bar's ids (§4.1), and a row lists every level in level order. The
  values are magnitudes, in the metadata, the table and the titles, and the
  tick labels of the value axis MUST be magnitudes on both sides, without a
  sign, as a sign would say that a share is below zero. `data-hp-y` still
  holds the domain that is drawn, its lower end below zero. A server SHOULD
  let the axis reach as far on one side as on the other, and SHOULD draw
  shares that do not add up to 100 as they are, not scaled.

The [`dumbbell-band`](../spec/conformance/dumbbell-band/checks.json),
[`slope-band`](../spec/conformance/slope-band/checks.json) and
[`diverging-band`](../spec/conformance/diverging-band/checks.json) fixtures
show them.

**Positions are in root viewBox units.** The client moves elements with the
CSS `transform` property during a slide (§6.8.3) and maps the pointer to
viewBox units, and an inline CSS transform replaces an SVG `transform`
attribute. So the root, `g.hp-annot`, `g.hp-ranges`, `g.hp-marks`, `g.hp-overlay`, `g.hp-labels`,
`g.hp-axis-x` and `g.hp-hover` and everything inside them,
`rect.hp-band-hl`, and any element of class `hp-xa` (§6.8.3) MUST NOT carry
a `transform` attribute, and those groups MUST NOT contain `svg`, `symbol`
or `use` elements (no nested viewports or offsets). An element of class
`hp-xa` MUST NOT have an ancestor that carries `transform` either: the
client moves it by its own position, which must be in root units.
Position these elements with `x`, `y`, `cx`, `cy`, `x1`…`y2`, `width`,
`height` and `d`. A server that rotates crowded x tick
labels cannot do it with `transform` in spec 1; it SHOULD thin the ticks
instead. Elsewhere (the legend, the y axis) `transform` is allowed.

A tick label MAY hold its text in `tspan` lines, such as a long category
split after a space, each `tspan` placed with its own `x` and `y` in root
viewBox units, and the `text.hp-tick` keeping its own `x` and `y` (the
first line's), which the slide reads (§6.8.3). A label's lines stay in
one `text`, so that a morph matches tick labels by position whether or
not one wraps (§4.4); a server that alternates crowded labels between
two rows draws each as one `text` at its row's `y`. Tick lines were added
within spec version 1: a version-1 client never reads tick text, and
moves a tick's lines with its `text`.

What the stylesheet and the slide (§6.8.3) rely on, and so what a server
SHOULD use when it draws these things: `path.hp-line`, `path.hp-area`,
`path.hp-bar`, `circle.hp-dot` inside series groups, with `hp-bubble` on a
dot drawn with a size (a bubble), or `path.hp-dot` for a dot drawn as a
symbol; a bar over an interval of a time or
linear axis (§4.2) as `path.hp-bar.hp-bin`; a waterfall's steps as
`path.hp-bar` with one of `hp-up`, `hp-down` or `hp-total`, and its
connectors, and a dumbbell chart's, as `path.hp-link`; a box as `path.hp-box`, its median as
`path.hp-median` and its outliers as `circle.hp-outlier`; a candle as
`path.hp-candle` with `hp-up` or `hp-down`, and with `hp-ohlc` when it is
drawn as an OHLC bar; a slice of a pie as `path.hp-slice`, with its label
as `text.hp-slice-label` and that label's leader line as `path.hp-leader`,
both in `g.hp-labels`; a tile of a treemap as `path.hp-tile`, the border
of a group of tiles as `path.hp-group` after them in their series group
(no target, so with `pointer-events="none"`), and their names, in
`g.hp-labels`, as `text.hp-tile-label` and `text.hp-group-label`; a cell as `path.hp-cell` with its ramp class
`hp-q{N}`, a heatmap's cell without data as `path.hp-cell.hp-nodata` and
the value printed in a cell as `text.hp-cell-label` with the cell's ramp
class, in `g.hp-labels`; a radar's outline as `path.hp-radar` and its
spokes as `line.hp-spoke` in `g.hp-grid`; the icons of one series in one
row of a unit chart as `path.hp-units`; a bullet's bar as `path.hp-bar.hp-bullet`, and its target and
ranges as above; annotations as above, in `g.hp-annot`
(`line.hp-rule.hp-rule-x`, `path.hp-span`, `path.hp-shape` with
`hp-shape-fill` on a filled one, with `hp-xa` on those placed on x), and
shapes over the data in `g.hp-overlay`;
`g.hp-labels` for direct labels (`text.hp-direct`), the labels at the ends
of a line (`text.hp-end-label`, and `path.hp-leader` for one that moved),
dot labels (`text.hp-dot-label`), annotation labels (`text.hp-rule-label`), end
dots (`circle.hp-end`) and the message of a chart with no data
(`text.hp-label.hp-empty`, "No data", at the plot's centre; a server MAY
leave it out where the page shows an empty chart its own way, such as an
empty rink before the first event, and SHOULD then still say in the
description that the chart has no data); `text.hp-tick` in `g.hp-axis-x` for x tick labels
(directly or in a plain `g`); the plot's clip path on `g.hp-marks`, not on a
`g.hp-series` (a slide may move a series group, and its own clip with it);
and the group classes above. Decorative groups SHOULD carry
`aria-hidden="true"`. [Appendix C](#appendix-c-class-names-informative)
lists every class the reference stylesheet styles.

The client adds elements of its own to `g.hp-hover`: `circle.hp-focus`
(the active scatter point), `path.hp-focus` over `path.hp-halo` (the
outline of the active target in mode `el`, §6.5) and `rect.hp-brush`
(§6.6). A
server MUST NOT emit them; a morph removes them and the client re-creates
them. In the same way the attribute `data-hp-active` belongs to the
client, which may set it (empty) on the one mark that is the active
keyed mark (§6.5, with the reference client's `hx-plot-marks.js`): a
server MUST NOT write it on any element.

### 3.4 Presentation

Marks SHOULD carry presentation attributes in terms of `currentColor` (for
example `stroke="currentColor"` on lines), so a chart is legible in
monochrome without a stylesheet. The stylesheet colours series through
`.hp-sN { color: … }`. The reference stylesheet ships as `hx-plot.css` in
the npm package and is `plot.Stylesheet()` in Go; servers in other
languages SHOULD serve that file rather than write their own. A stylesheet
that replaces it MUST keep `.hp { touch-action: pan-y pinch-zoom }`: without
it a browser takes a sideways finger drag on a chart as a pan and cancels
the pointer, and the touch scrub (§6.5) never happens.

Author classes (§3.3) let a page colour a series from its own stylesheet
instead of through its slot. `.hp-sN` has the specificity of one class, so
an author rule needs more, or must come later: for example
`:is(.hp, .hp-spark, .hp-tip) .team-tor { color: #00205b }`, with its own
dark-mode value. Without the page's stylesheet (a standalone file), the
slot colour applies.

Author classes on annotations (§3.3) work the same way, with two
differences. The reference stylesheet paints annotations itself, not
through `currentColor`, so an author rule for one sets `fill` (a range or
a filled shape) or `stroke` (a rule or a shape). And its selectors for
them, `.hp .hp-span`, `.hp .hp-rule`, `.hp .hp-shape` and
`.hp .hp-shape-fill`, have the specificity of two classes, so an author
selector of three wins in any order: for example
`.hp .hp-span.pp-edm { fill: var(--pp-edm); fill-opacity: .15 }`,
`.hp .hp-rule-x.period { stroke: var(--period) }` and
`.hp .hp-shape.red { stroke: var(--rink-red) }`. It strokes shapes in the
axis ink, as the x axis line, and fills a filled one with a faint wash of
the text colour. In forced colours the reference stylesheet paints ranges
in `Highlight`, and rules and shapes in `CanvasText`, with selectors of
the same two classes, and does not exempt
`g.hp-annot` from forcing (as it does `g.hp-marks`); a three-class author
selector outranks those too, so a page that wants the system colours there
writes its annotation rules inside `@media (forced-colors: none)`.

Cells are coloured by a **ramp**, not by slot: the reference stylesheet
gives `.hp-q1` … `.hp-q7` the fills `var(--hp-seq-1)` … `var(--hp-seq-7)`,
seven steps from near the surface (step 1) to far from it (step 7) in
both colour schemes, and outlines each cell with the surface colour
(`.hp .hp-cell`), so neighbouring cells stay apart. Without the
stylesheet a cell is filled in its series' colour with a
`fill-opacity` per class, so the steps still read in order: `hp-q1` 0.15,
`hp-q2` 0.3, `hp-q3` 0.42, `hp-q4` 0.55, `hp-q5` 0.7, `hp-q6` 0.85 and
`hp-q7` 1; the ramp classes set `fill-opacity: 1` over it. A page that
wants other colours sets the seven `--hp-seq-*` properties. Text printed
on a cell (`text.hp-cell-label.hp-q{N}`) takes the ink made for its step,
`var(--hp-on-seq-1)` … `var(--hp-on-seq-7)`, black or white in the
reference, which has 4.5:1 or more against that step (§8); a page that
sets the ramp sets these seven with it. A cell without data
(`.hp .hp-nodata`) is an outline and a slash in the muted ink, unfilled.

### 3.5 Hover metadata

`metadata.hp-tips` holds one JSON object describing where the chart can be
hovered and what each position reads. Its shape depends on `mode`:

```json
{"mode":"x",   "xs":[24,126,228], "bw":0,     "top":8,  "bottom":98, "rows":[ROW, …]}
{"mode":"band","xs":[78.61,178.2],"bw":99.59, "top":26, "bottom":98, "rows":[ROW, …]}
{"mode":"xy",  "pts":[[24,98],[126,26]],                             "rows":[ROW, …]}
{"mode":"el",  "pts":[[137.6,78],[107.55,90.45]],                    "rows":[ROW, …]}
ROW = {"t":"Mar 3, 2026 2:10 PM", "k":"2026-03-03T14:10:00Z", "v":[[1,"p50","45 ms"], …]}
ROW = {"t":"Keller · 64 ft", "k":"64", "p":"ev-117", "v":[[1,"Home","3 ft"]]}     mode xy, with a point key
ROW = {"t":"Q1", "k":"Q1", "v":[[1,"North","3","ord-1"],[2,"South","4"]]}     modes x and band, an entry with a point key
{"mode":"xy",  "ko":"y-desc", "pts":[[24,26],[126,98]],                    "rows":[ROW, …]}   with a keyboard order
```

The mode follows from the chart's data marks: **`el`** if they are not
drawn on an x and a y axis (a pie's slices, a funnel's stages, a treemap's
tiles, a gauge's arc, a radar's outlines, a unit chart's icons) or are the
cells of a grid of categories (a heatmap), each row's
value then being read from its own element, or if the chart is
**horizontal**, its categories running down the vertical axis and its
values along the bottom (§3.5.1); otherwise **`band`** if it has any
mark drawn per category band (boxes, waterfall steps, dumbbells, bars and
candles over categories); otherwise **`x`** if it has any line or area, any bar
or candle over a time or linear axis, or no data marks at all; otherwise (only dots,
with sizes or without, and cells) **`xy`**. A cell (§3.3) is a point at
its centre, its row's `k` the key of the centre's x, its `t` a heading
(the reference writes the cell's x and y ranges, `"10–20, 0–10"`), and
its entry's slot 0.

| Field | Mode | Type | Meaning |
|---|---|---|---|
| `mode` | all | `"x"`, `"band"`, `"xy"`, `"el"` | `x`: the pointer snaps to the nearest x; `band`: the band under the pointer; `xy`: the nearest point in 2-D; `el`: the element under the pointer (§3.5.1) |
| `xs` | x, band | array of numbers | x positions in viewBox units, **non-decreasing**: data x values in mode x (only those where some series has a value, and the centres of intervals, below), band centres in mode band, in axis order |
| `bw` | x, band | number ≥ 0 | 0 in mode x; the band step in mode band |
| `top`, `bottom` | x, band | numbers | the plot's vertical span in viewBox units; the pointer is active only between them |
| `ko` | xy | `"y"` or `"y-desc"` | the keyboard order (§6.5): optional, absent for left to right (below) |
| `pts` | xy, el | array of `[x, y]` | point positions in viewBox units; in mode `el` each row's **anchor** (§3.5.1) |
| `cols` | el | integer ≥ 1 | the rows are the cells of a **grid** this many columns wide (below): optional |
| `rows` | all | array of ROW | exactly one per entry of `xs` (or `pts`), in the same order |
| `t` | ROW | string | the heading, preformatted; may be empty |
| `k` | ROW | string, a **key** (§1.1) | the row's x value, in mode `el` its category (Level 2: MUST; Level 1: MAY be omitted) |
| `ky` | ROW, mode el | string, a **key** (§1.1), not empty | the row's second key, the group of a treemap's leaf or the row of a heatmap's cell: optional, written on every row of a chart or on none (Level 2: MUST where two rows share a `k`); a select sends it as `hp-y` (§5.1) |
| `p` | ROW, mode xy | string | the point's own key, the server's (§3.3): optional, written only for a point that has one; a select sends it as `hp-key` (§5.1) |
| `v` | ROW | array of `[slot, name, value]`, or in modes x and band, and for a row band's row in mode `el` (§3.5.1), `[slot, name, value, key]` | slot: the series' slot (1–8), or 0 for a cell row (§3.3); clients MUST tolerate 0 and show no colour key; name: the series name (MAY be shortened), in mode `el` what the value measures, which MAY be empty when `t` names the reading; value: preformatted, `"–"` (U+2013) when missing, MAY be `""` (below); key: the entry's **point key**, optional, a non-empty string (below) |

Rules:

- In modes `x` and `band` a row lists the series in series order, each
  at most once: every series, with `"–"` for one that has no value there,
  or fewer, as a server MAY leave out of a row a series that has no
  plotted point at that row's x (sparse markers, such as goals on a
  game's shot flow, whose `"–"` would fill most rows). The entries that
  are present keep series order. A row MAY then have no entries (a
  heading alone). Clients MUST identify an entry by its slot and name,
  never by its position in the row. Series order is the order of the
  chart's series (in the reference server, mark order), which slots
  follow by default; it is not always the document order of the series
  groups, as a group in `g.hp-marks.hp-above` (§3.3) comes after those
  in the first `g.hp-marks`. In mode `xy`, `pts` and `rows` list
  the plotted points series by series in mark order, and in data order
  within a series; a row lists only the point's own series, and `k` is
  the point's x value.
- In mode `el`, `pts` and `rows` have one entry per row, in reading
  order, which is also the keyboard's order and the table's; `xs`, `bw`,
  `top`, `bottom` and `ko` MUST be absent. A row whose target lies inside
  a series group lists exactly one entry, whose slot is that group's or
  0. A row without a target lists exactly one entry too, whose slot is
  that of the series group it belongs to, or 0 when it belongs to none. A
  row whose target lies outside every series group (a row band, §3.5.1,
  which stands for one category of every series) lists the series as a row
  of mode `band` does, by the first rule above, and its entries MAY carry
  point keys (below). A server MUST NOT write `p` in mode `el`, nor a point
  key in any other row of it: such a row's `k`, with its `ky`, already
  names its one element.
- `ky` belongs to mode `el`: a server MUST NOT write it in another mode,
  nor empty, and when one row of a chart has it every row MUST. Its `k`
  and `ky` together name a row (§4.3), so two groups may each have a leaf
  called "Other"; `t` SHOULD name both.
- `cols` belongs to mode `el` too, and says that the rows are the cells of
  a grid, row by row from the top and left to right within a row: rows
  `r·cols` to `r·cols + cols − 1` are grid row `r`. A server that writes
  it MUST list every cell, one without data included, so that the number
  of rows is a multiple of `cols`; MUST give every row a `ky`, the grid
  row's key, the same within a grid row and different between them; MUST
  give the rows at one place in every grid row the same `k`, the column's
  key, different between columns; and MUST write exactly one entry in each
  row. It MUST NOT write `cols` in another mode. A client uses `cols` for
  the keyboard (§6.5) and nothing else. It treats a `cols` that is not an
  integer of 1 or more, or that does not divide the number of rows, as
  absent.
- Where bars span the intervals of a time or linear axis (§4.2), a row's
  x is an interval's centre. Every interval whose centre is in the x
  domain SHOULD have a row, one whose values are all missing (`"–"`)
  too: the client reads the row nearest the pointer, so an interval
  without one would show its neighbour's. Its heading SHOULD name the
  interval (the reference writes its range, `"10–20 ms"`). In a row at
  another x (a line's point away from a centre), such a series SHOULD
  read the interval that holds that x, not `"–"`, which would say that a
  drawn bar has no value.
- `p` is optional and belongs to mode `xy`, whose rows are points: a
  server MUST NOT write it in modes `x` and `band`, whose rows are x
  values (a point's key then goes in its series' entry, below), and
  leaves it out of a row whose point has no key. Keys need not be unique,
  and `k` stays the x value whatever `p` holds. A client treats an empty
  `p` as none.
- An entry's **point key**, its optional 4th element, belongs to modes
  `x` and `band`, and in mode `el` to the rows of row bands: the key (§3.3) of the series' plotted point at the
  row's x, a bar's or a dot's, as a non-empty string, written only when
  that point has a key. An entry that stands for several plotted points
  of its series at that x (repeated observations, whose values it joins)
  carries the key their non-empty keys share, and none when two of them
  differ. An entry with no plotted point (a missing value, a skipped
  waterfall step) has no key, whatever key the server holds for that
  point. Each series keys its own entries: grouped or stacked bars carry
  one key per bar. A server MUST NOT write a point key in mode `xy`,
  whose rows carry `p` instead, nor an empty one, nor any element after
  it; a client treats an empty key as none. Point keys
  were added within spec version 1 (§2.3).
- In mode `xy` a row's `t` is the server's words for its point, not
  necessarily its x label: the reference writes the point's label and x
  label (`"Keller · 64 ft"`), but MAY write other words in place of the x
  label (a game clock for an event on a rink: `"Keller · P2 14:05"`), the
  label alone, or nothing (`""`). `k` stays the x value, and the table
  (§3.8) keeps its x labels. A client shows an empty `t` as no heading.
- In mode `band` a row's `t` is its category's x label, or MAY be the
  server's words for the band in its place (the reference writes a
  waterfall step's heading, such as `"CAR 18:15 Staal"` for a goal
  step). `k` stays the category, and so do the table's row header
  (§3.8), the native titles (§3.7) and the ids (§4.1). Band headings
  were allowed within spec version 1 (§2.3).
- `ko` is optional and belongs to mode `xy`: it sets the order in which
  the keyboard steps through the points (§6.5). `"y"` steps bottom to
  top, by data y ascending, which is `pts` y descending (viewBox y grows
  downward); `"y-desc"` steps top to bottom, by `pts` y ascending. Points
  at equal y go left to right (`pts` x ascending), then in `pts` order.
  Without `ko` the order is left to right, then bottom to top at equal
  x, then in `pts` order. A server MUST NOT write `ko` in modes `x` and
  `band`, whose keyboard steps through the rows in axis order, nor any
  other value, and writes none for left to right. `ko` was added within
  spec version 1: a version-1 client that knows nothing of it ignores
  it, as it ignores any unknown field, and steps left to right.
- A point with a missing x or y value is not plotted and has no entry.
- A point whose x lies outside the x domain in `data-hp-x` (§4.2), for
  example the overscan point of a sliding window (§4.4), is drawn only
  (clipped). It MUST NOT appear in `xs`, `pts` or `rows`, and a column of
  `xs` exists only for x values inside the domain. Otherwise the pointer,
  which has no horizontal bound in mode `x`, could land on data that is not
  visible.
- Coordinates SHOULD be rounded to 2 decimals. All numbers MUST be finite.
- Values are preformatted by the server, with units. The client never
  formats data.
- A value MAY be the empty string when the server has no value worth
  showing for a plotted point, such as a marker whose y only places it (a
  goal drawn on a shot-flow line); its entry still names the series and
  any label. An empty value is not missing: clients show it as nothing,
  never as `"–"` or `strings.noData`, and the keyboard announcement
  (§6.5) reads the entry's name alone. Within values with parts (below)
  a part with no value is left out instead, as always.
- **Values with parts.** A value that holds several numbers (a box's
  quartiles, a candle's prices, a total beside a change) writes them as
  **parts**: `{label} {value}`, or `{value}` alone for an unlabelled main
  value, which comes first, joined
  by `"; "` in a fixed order per mark. A part with no value is left out,
  never written as `"–"`; a value whose parts are all missing is `"–"`.
  The value stays one preformatted string: clients show and speak it
  unchanged and MUST NOT parse it. Labels are the server's words, like
  every formatted value. A waterfall step reads `"Change +12; Total 140"`,
  a total step `"Total 140"`, and a skipped step `"–"`; a box
  `"Low 2; Q1 4; Median 5; Q3 7; High 9; Outliers 2 (21, 40); n 40"`; a
  candle `"Open 10.2; High 12; Low 9.8; Close 11.5; Change +1.3"`; a
  bubble (a dot drawn with a size) its y, then its size,
  `"41 ms; Requests 1.2K"`; a slice of a pie its size, then its share of
  the whole, `"$450K; Share 45%"`; a leaf of a grouped treemap its share
  of its group too, `"$450K; Share 36%; Of group 65%"`; the second of a
  dumbbell chart's two series its value, then the change from the first,
  `"58%; Change +12%"`; a bullet its value,
  its target and its range, `"270 K; Target 250 K; Range Good"`, and a gauge
  its scale after them, `"72%; Target 80%; Range Good; Scale 0% to 100%"`. Appendix B's `join_parts` writes the form.
- The JSON MUST be written with `<`, `>` and `&` escaped as `\u003c`,
  `\u003e` and `\u0026`, and MUST escape the characters XML forbids
  (C0 controls other than tab, LF and CR, and U+FFFE, U+FFFF) as `\uXXXX`.
  The text then needs no XML escaping, reads the same under the XML and
  HTML parsers, and can never close the element. JSON's own escapes
  (`\n`, `\r`, `\t`) are fine.
- Strings in the JSON MUST be valid Unicode. A lone surrogate has no UTF-8
  encoding, so a server whose strings can hold one (Python and JavaScript
  strings can; a Go string cannot) MUST replace each with U+FFFD before it
  writes the JSON, as invalid UTF-8 becomes U+FFFD (§3.6). The same applies
  to the strings that keys are hashed from (§4.1, Appendix A), so a key and
  the `k` or name it came from agree. Appendix B's `wire_text` does this.
- Consumers MUST ignore unknown fields and MUST NOT fail on missing
  optional ones (`bw`, `top`, `bottom` default to none). Likewise they
  MUST ignore the elements of an entry past those they know, so that a
  later addition after the point key, or a client that knows only
  `[slot, name, value]`, reads every entry. They MUST ignore a payload
  whose `mode` they do not know (§2.2).

#### 3.5.1 Targets (mode `el`)

In mode `el` the elements a reader can point at are **targets**, and each
stands for one row:

- A target carries `data-hp-i`, the index of its row in `rows`, written as
  a decimal integer without sign or leading zeros. It MUST lie inside
  `g.hp-marks`; an index appears on at most one element, and a target MUST
  NOT contain another. A row MAY have no target (a part of 0%, an item too
  small to draw): the keyboard and the table always reach it, and the
  pointer does by its anchor.
- A row's **anchor**, its entry in `pts`, is where the tooltip of the
  keyboard and of touch points, and where a pointer that just misses every
  target lands (§6.5). It MUST lie inside `data-hp-plot`, edges included.
  It SHOULD be the target's visual centre, or for a row band the end of
  the mark in it that reaches farthest, at the middle of the band's
  height; a row without a target SHOULD have it off every target, where the
  pointer can reach it.
- A target MUST be hit-testable over its whole area: one with
  `fill="none"`, or one a stylesheet may draw unfilled (a `hp-hit` area
  or a `hp-nodata` one), MUST carry `pointer-events="all"`. A target that
  is not visibly drawn (a band or a wedge over several marks) SHOULD come
  before the visible marks, so that they keep their native titles.
- A **row band** is a target that stands for one category (or stage) of
  every series: the category's band across the whole plot, not drawn
  (`fill="none"`). It lies outside every series group and MUST come before
  them all; the marks over it are not targets. A pointer anywhere in the
  band, on a mark or beside one, reads the category, and a click on a mark
  still names the mark's series (§6.6). Row bands SHOULD tile the plot,
  each the band's whole step high, and a chart with them SHOULD keep that
  step at 24 px or more, the least size of a target (WCAG 2.5.8).
- Neighbouring targets that are drawn and touch SHOULD be parted by a stroke in the
  surface colour on the targets, not by a gap, so that the pointer never
  falls between them.
- A target MUST have an id (§4.1) and, as its first child, a `<title>`
  that holds its row's **reading** (§3.7).
- A target's `d` SHOULD keep its command sequence from frame to frame, so
  that it can be animated. A server SHOULD NOT put `hp-anim` on a chart
  whose marks' `d` holds arcs (`A`, `a`) that change between frames
  (§6.8.4); such a chart changes at once. (That is about arcs that are a
  mark's shape. The small rounded corners of a bar move with its end, and
  bars MAY be animated. So MAY icons, which only move and change size as a
  whole, their arcs with them, and marks whose targets hold arcs but are
  not drawn, as a radar's.)

A **pie**, for example, draws each part of a whole as one series: a group
`g.hp-series.hp-s{N}` whose `data-hp-series` is the part's category, with
one target, `path.hp-slice`. A part of 0% keeps its group, empty, so that
its slot, its legend key and a select of it stay the same from frame to
frame; its row has no target. Colour alone SHOULD NOT tell more than three
parts apart: a server labels every slice with its category. Slices run
clockwise from 12 o'clock in the data's order, so neighbouring slots meet,
and the last slice meets the first: a server SHOULD keep the count to one
whose neighbours all stay apart in the palette it serves (the reference
allows six, its Other included).

A **horizontal chart** exchanges the places of a chart's axes and not
their roles: x values are still the categories, now down the left in the
order of their first appearance, and y values are still the numbers, along
the bottom. Only marks over categories (bars, diverging bars, bullets, boxes, dots,
dumbbells) can be drawn so, and not lines. Each category has a row band and a row, read as a row of mode `band`
is; bars, boxes, dots, rules and the table keep the markup, ids and native
titles they have in an upright chart. `g.hp-axis-x` holds what stands
along the bottom (the values' tick labels and the baseline, a vertical
line at zero under bars, else at the plot's left edge), and `g.hp-axis-y` the category labels beside the plot. The
chart has no `line.hp-crosshair` and no `rect.hp-band-hl`; the client
outlines the row band. Category labels SHOULD stay inside the chart
whatever their length: cut, or on two lines.

A **funnel** shows the stages of a process, such as the steps of a signup,
top to bottom in their order. It is one series: a bar per stage
(`path.hp-bar.hp-funnel`), centred and as wide as the stage's value, over
a row band per stage. A bar and not a trapezoid, whose slope would show a
number that is in no stage. The value of a row SHOULD give how much of the
stage before it and of the first came through, as parts (§3.5): `"4,800;
Conversion 40%; Overall 40%"`. A stage with no value keeps its band and
its row (`"–"`) and has no bar. The chart has no axis of values, so a
server SHOULD write each stage's value beside its bar. The
[`hbar-el`](../spec/conformance/hbar-el/checks.json) and
[`funnel-el`](../spec/conformance/funnel-el/checks.json) fixtures show
both.

A **treemap** draws each part of a whole as a rectangle whose area is its
share, the parts in groups or not. Each group is one series: a group
`g.hp-series.hp-s{N}` whose `data-hp-series` is the group's name and whose
targets, `path.hp-tile`, are its leaves. A row's `k` is the leaf and its
`ky` the group (absent when the treemap has no groups); its `t` names the
group, then the leaf, `"Cloud, Compute"`; its one entry's slot is its
group's, also for a leaf too small to draw, whose row has no target. Such
a leaf's anchor is the centre of the space it would take, a sliver the
pointer hardly finds: the keyboard and the table are how it is read. A
group's name SHOULD stand on it where it
fits, and a heavier line SHOULD part the groups, so that colour alone does
not tell them. A chart that updates SHOULD keep the order of its groups
and leaves, and with it their places, and SHOULD keep writing `ky` when
all but one of its groups are empty: a row's id and what a select sends
are made of both keys.

A **gauge** shows one value on a scale of its own, as an arc that grows
along a ring from one end of the scale to the other. It is one series with
one row, whose `k` is the gauge's name. Its one target is the whole ring,
not drawn (`path.hp-hit`, `pointer-events="all"`), first in the series
group, and its anchor is the value's end on the arc. What is drawn over it
carries `pointer-events="none"`: the ring where no range covers it
(`path.hp-gauge-track`), the ranges (`path.hp-range.hp-range{N}` and
`path.hp-range-edge`, §3.3, here inside the series group), the value's arc
(`path.hp-gauge-value`) and the target (`path.hp-target`), a line across
the ring. A value past an end of the scale draws the arc to that end, and
in a gauge with ranges its range SHOULD say so in words (`"Range above the
scale"`); a target past an end is read as any other and not drawn. The
value, the ends of the scale and the name of the range SHOULD be written in
the chart (`text.hp-label` in `g.hp-labels`, the value and the range
`hp-gauge-label`), as an arc alone cannot be read exactly and a shade does
not say what it means. A gauge without a value keeps its row, which reads
`"–"` alone, and still draws its target and its scale. It holds arcs that change, so it has no `hp-anim`.
See the [`gauge-el`](../spec/conformance/gauge-el/checks.json) fixture.

A **heatmap** draws a value for each pair of two categories as a grid of
cells, coloured by the steps of the ramp (§3.3, §3.4). It writes `cols`
(§3.5), so its metadata lists every cell: `k` is the cell's column, `ky`
its row, `t` both, the row first (`"Mon, 2 PM"`), and the one entry has
slot 0, as the ramp and not a slot colours the cell. The targets,
`path.hp-cell`, lie in one series group, whose `data-hp-series` says what
the values measure; each carries its ramp class and SHOULD carry that
class's `fill-opacity` (§3.4). For the reader:

- The steps of a ramp are hard to tell apart, for some readers impossible,
  so a server MUST NOT leave a value to its colour: the native title, the
  metadata and the table (§3.8) give every value, and the legend, when
  drawn, SHOULD give each step's range in words. A server MAY print the
  values in the cells, as text in the ink of the cell's step (§3.4); it
  SHOULD then print all of them or none, or a cell whose value did not fit
  would look like one that has none.
- A cell without data MUST keep its place, its row and its target, whose
  title reads `no data` (§3.7), and MUST differ from every step by more
  than its colour. The reference draws it as `path.hp-cell.hp-nodata`, the
  cell's outline with a slash across it, with `fill="none"` and
  `pointer-events="all"` so that its inside is still a target, after the
  other cells, so that no neighbour covers its outline. The legend then
  SHOULD have a "No data" key of that shape.
- A chart that updates SHOULD keep its thresholds, its columns and its
  rows: steps worked out from each frame's values change the colour of a
  value that has not changed.

The [`heatmap-el`](../spec/conformance/heatmap-el/checks.json) fixture
shows one.

A **radar** draws each series as an outline over spokes, one per category,
clockwise from 12 o'clock, all on one scale from the centre to the rim. A
row's `k` is the spoke, and it lists every series. Its target is the wedge
around the spoke, halfway to the next on each side and a little past the
rim: `path.hp-hit`, outside the series groups and before them, as a row
band is. Its anchor is the spoke's end. Each series group holds the outline
(`path.hp-radar`), closed when the series has a value on every spoke and
broken at a missing one, and SHOULD hold a dot (`circle.hp-dot`) at each
value. The rest is for the reader:

- The outlines overlap, and a click names the series of the topmost mark
  under it. So an outline MUST have no fill (`fill="none"`), and a wash inside it
  (`path.hp-area`) SHOULD carry `pointer-events="none"`: what shows through
  a wash can then be clicked, and a click on the wash alone names the spoke
  and no series.
- A value past the ends of a fixed scale SHOULD NOT leave the radar: past
  the rim it is drawn on the rim, below the centre it is missing. Its text
  stays exact.
- With the same spokes, outlines without missing values SHOULD have the
  same path commands whatever the values, so that a client or a stylesheet
  can move the corners along the spokes (§6.8.4).

A **unit chart** draws a value as so many icons, each standing for the same
amount, over a row band per category; the icons of its series follow one
another in the row. A row's `k` is the category, and it lists every series.
Each series group SHOULD hold one path per row (`path.hp-units`), of one
closed subpath per icon, and SHOULD keep it, empty, for a value that draws
none. The icons need no ids and are no targets. An icon SHOULD have the
same path commands at every place and size, arc flags included, so that it
can be animated.

- Icons are a rounding of the value. The metadata, the titles and the table
  MUST give the value itself, not the icons' sum. When an icon stands for
  anything but 1, the chart SHOULD say in words for what, in its legend
  (`"= 10 people"` beside an icon) and in its description.
- A server MAY let an icon stand for more than was asked when the icons do
  not fit. The words then give what each stands for now.

See the [`radar-el`](../spec/conformance/radar-el/checks.json) and
[`units-el`](../spec/conformance/units-el/checks.json) fixtures.

### 3.6 Text and safety

Every string that comes from data (series names, categories, labels,
titles, units) MUST be escaped for its context. HTML escapers such as
Django's `escape` and Jinja's autoescape are not enough: they leave control
characters and raw CRs in place.

| Context | Escape |
|---|---|
| element text | `&` → `&amp;`, `<` → `&lt;`, `>` → `&gt;`, CR → `&#13;` |
| attribute value (double-quoted) | as element text, plus `"` → `&quot;`, TAB → `&#9;`, LF → `&#10;` |
| both | characters outside the XML 1.0 `Char` production (C0 controls other than TAB, LF and CR; lone surrogates; U+FFFE and U+FFFF) MUST be dropped; invalid UTF-8 MUST become U+FFFD |
| `metadata.hp-tips` | the JSON escaping of §3.5 |

Character references keep TAB, LF and CR intact through XML attribute
normalization, so an attribute decodes to the same string under both
parsers. A raw CR in element text would be read as LF by both parsers, and
would split an SSE `data:` line (§4.5). Note that a dropped character makes
`data-hp-series` differ from the name in the JSON: a series named
`"a\x01b"` arrives in `hp-series` (§5.1) as `"ab"`, while row keys, which
come from the JSON, round-trip exactly. So do point keys: `hp-key` comes
from a row's `p` or an entry's point key, not from `data-hp-key`, which
drops such characters too.

A chart MUST NOT contain `<script>`, `<foreignObject>`, `style` attributes,
`on*` attributes, or references to external resources; `url(#…)` references
point inside the chart only. These rules keep charts safe under a strict
Content Security Policy and with user-controlled names. The
[`escaping` fixture](../spec/conformance/escaping/checks.json) checks
every channel. Appendix B has `xml_text` and `xml_attr` in Python.

### 3.7 Native fallback

Each data element that reads one x (a bar or a segment, box, candle, waterfall step,
funnel stage, bullet, target, dot, bubble, cell, outlier or row of a series' icons) SHOULD have a `<title>` child,
`"{series} · {x label}: {value}"`, with the value's parts (§3.5), or
`"{series} · {x label}"` when the value is empty, so
browsers show a native tooltip with no script, in
standalone files and through `<img>`. A dot with a label writes it before
the x label (`"{series} · {label} · {x label}: {value}"`). As in a mode
`xy` heading (§3.5), a server MAY write words of its own in place of a
dot's x label, or leave the x label out: `"{series} · {label}: {value}"`,
or `"{series}: {value}"` without a label, and `"{series} · {label}"` or
`"{series}"` when the value is empty as well. In mode `el` every target
MUST have a `<title>` as its first child, whose text is its row's
**reading**, what the client announces for the row (§6.5): the row's `t`;
then, when any entry has text, `": "` and the entries joined by `", "`,
each `{name} {value}`, or the one of the two that is not empty, with a
value of `"–"` written `no data`: `"Compute: Spend $450K; Share 45%"`.
For a client that does not know the mode it is the only reading by
pointer. A browser may show a title's own
tooltip beside the client's; that is expected. Lines and areas have no
native tooltip, so for a line chart without the client the table (§3.8) is
the only way to read values.

A bubble's hover row is its centre in `pts`, like any dot's: mode `xy`
hits the nearest centre within 12 CSS px, or 24 for touch (§6.5), and
spec 1 has no field for a radius. Over the outer part of a bubble larger
than that, the pointer therefore activates nothing, or a nearer centre;
the bubble's native title still reads there (informative). The same
holds for a cell larger than the hit radius, whose corners are reached by
its native title only.

### 3.8 The table equivalent

A server SHOULD offer a data table next to each chart (for example inside
`<details>`), because the table is the accessible equivalent of the chart
and, for line charts, the only fallback without script. When it does, the
table:

- MUST be `<table class="hp-table">` with a `<caption>` (the chart title),
  a `<thead>` and a `<tbody>`; the `<thead>` holds a row of
  `<th scope="col">`, or, when more than one series has its own part
  columns (below), two rows, the first holding `<th scope="colgroup">`
  cells and the cells that span both rows;
- in a chart with modes `x` or `band`, MUST have one row per entry of the
  metadata's `rows`, in the same (axis) order, each headed by
  `<th scope="row">` with the x label (the row's `t`, or in mode `band`
  its category `k` where `t` holds the server's words, §3.5), and
  SHOULD have one column per series in series order (or, for a series
  with parts, its part columns), every series in every row: a series a metadata row leaves out (§3.5)
  has the missing form there; a series' plain column, and the
  `colgroup` cell over a series' part columns where the head has one
  (below), SHOULD be headed by the series' name as `data-hp-series`
  holds it, which tells a reader, and a checker, whose column is whose
  when no row lists every series;
- in a chart of only dots and cells, MUST have one row per point (a cell
  is a point), in the metadata's
  order (series by series, data order); its columns and where its
  `<th scope="row">` sits are the server's choice, and its row header
  need not appear in the point's heading `t`, which may hold other
  words (§3.5). When the points' values
  have parts (bubbles: the y, then the size), it MAY give them part
  columns (below) under a head of one row, one run of part columns that
  every series shares; joining a row's part cells then MUST give that
  point's value (a plain dot's size cell holds the missing form, so its
  row joins to its y alone);
- in a chart in mode `el`, MUST have one row per entry of the metadata's
  `rows`, in the same order, each headed by `<th scope="row">` with the
  row's `t`, or, for a row with a `ky`, by two `<th scope="row">` cells
  whose texts joined by `", "` give its `t` (a treemap's group and leaf,
  under two column heads); every row has the same number of them. The values of its cells MUST give the row's values, and a
  value with parts MAY have part columns (below) under a head of one row,
  which every row shares, as in a pie's table (Category, Spend, Share);
  a chart whose rows are row bands' has the columns of a chart in mode
  `band`, one per series, with the missing form for a series its row
  leaves out;
- in a chart in mode `el` with `cols` (§3.5), MUST be a matrix in place
  of the above: a head of one row, a corner cell (an empty `<td></td>`, or
  a `<th scope="col">` that heads the column of row headings) and then one
  `<th scope="col">` per column; and one body row per grid row, in the same
  order, headed by one `<th scope="row">` with the grid row's name and
  holding the values of its `cols` metadata rows in the same order;
- MAY put totals in a `<tfoot>`, whose rows are no body rows and stand for
  no row of the metadata;
- MUST NOT have rows for points outside the x domain (§3.5);
- MUST write a missing value as
  `<td><span aria-hidden="true">–</span><span class="hp-sr"> no data</span></td>`,
  because screen readers skip a bare en dash;
- MUST use the same formatted values as the metadata; an empty value
  (§3.5) is an empty cell, not the missing form, and an empty cell is
  an empty part when part cells are joined, so only the missing form
  leaves a part out;
- MAY give each part of a value (§3.5) its own column. A part column is
  headed `<th scope="col" data-hp-part="{label}">` (an empty label for
  the unlabelled part), whose text is the label, or a name for the value
  when the label is empty, and each of its cells holds that part's value
  or the missing form. When more than one series has its own part
  columns, the header is two rows: the row heading and the series without parts span both
  (`rowspan="2"`), each series with parts heads its part columns with
  `<th scope="colgroup" colspan="n">` holding the series name. Joining a
  series' part cells by the rule of §3.5 (labels from `data-hp-part`,
  missing parts left out, all missing giving `"–"`) MUST give its value;
  a waterfall's series, for example, gets a Change and a Total column,
  and a bubble chart's point table a column for the y and one for the
  size;
- at Level 2, MUST carry the ids of §4.1.

## 4. Live updates (Level 2)

### 4.1 Identity

htmx 4's morph matches an element to its new version by id first, then by
equality, then by position. Ids are therefore part of the wire. A server at
Level 2:

- MUST give every chart an id that is unique on the page and stable across
  frames;
- MUST give every series group an id, `{id}-s-{key}`, unique in the chart
  and stable for as long as the series exists;
- MUST give every bar, box, candle, waterfall step and funnel stage's bar an id,
  `{id}-b-{seriesKey}-{xKey}`;
- MUST give every dot of a dumbbell chart (§3.3) an id,
  `{id}-d-{seriesKey}-{xKey}`;
- MUST give every target of a bullet or a gauge (`path.hp-target`, §3.3) an id,
  `{id}-t-{seriesKey}-{xKey}`;
- MUST give every box median an id, `{id}-m-{seriesKey}-{xKey}`;
- MUST give every cell of binned positions (§3.3) an id,
  `{id}-c-{seriesKey}-{cellKey}` (a heatmap's cells are targets, next);
- MUST give every target of mode `el` (§3.5.1) that is not itself a
  series group an id, `{id}-e-{rowKey}`;
- MUST give every connector (a waterfall's link from one step to the
  next, a dumbbell chart's line in a category) an id, `{id}-l-{xKey}`;
- MUST give every vertical rule and shaded range (§3.3) an id,
  `{id}-a-{annKey}`, and its label, when drawn, `{id}-a-{annKey}-l`
  (a shape, §3.3, needs no id and takes no key: the morph matches it by
  position);
- MUST give a table `id="{id}-table"` and every body row an id,
  `{id}-r-{rowKey}`, stable for as long as the row's x value is in the
  table (and a page MUST NOT show the same chart's table twice);
- MUST NOT reuse an id for a different series, bar, dot, target, cell, median, connector,
  annotation or row, and MUST keep every id unique, even when two series
  share a name (or two annotations are the same).

Stable row ids keep a screen reader's reading position on the same data row
while rows come and go, and let the morph move rows instead of rewriting
their text.

The key derivation is RECOMMENDED, so that ids agree with the reference
server, the fixtures and authors' CSS. A key is the 32-bit FNV-1a hash of a
UTF-8 string, written as 8 lowercase hex digits (Appendix A); lone
surrogates in the key input are first replaced by U+FFFD (§3.5). Keys are
assigned in order within a **key set**; when a string's hash is already
taken in its set (a repeated string, or a hash collision), the key is the
hash of the string followed by `#` and `n`, for the smallest `n ≥ 1` whose
hash is free.

| Id | Key set, in assignment order | Key input |
|---|---|---|
| series `{key}` | the chart's series, in mark order and, within a mark that draws several (§1), in that mark's order | the series name; for an unnamed series `#` followed by its index among the chart's series, from 0 |
| bar `{xKey}` over categories | the chart's categories, in order of first appearance across series in mark order | the category |
| bar `{xKey}` on a time or linear axis | the intervals, in axis order | the **key** (§1.1) of the interval's centre, so a bar and its table row share `{xKey}` |
| candle `{xKey}` on a time or linear axis | the candle's x values, in data order | the **key** (§1.1) of the x value, so a candle and its table row share `{xKey}` |
| median `{xKey}` | as bars | as bars |
| target mark `{xKey}` (`-t-`) | as bars, so a bullet and its target share `{xKey}`; in a gauge its one row | the category; a gauge's name |
| cell `{cellKey}` | the series' drawn cells, in row-major order | `"{cx}/{cy}"`, the cell's centre x and y in the **number** form (§1.1), computed as in §3.3, so a cell keeps its id while other cells empty or fill |
| dumbbell dot `{xKey}` (`-d-`) | as bars, so the dots of a category share `{xKey}` with one another, their line and their table row | the category |
| connector `{xKey}` | as bars, so a connector shares the `{xKey}` of the step at its left end, or of the dots it joins | the category of the connector's left end, or a dumbbell's own |
| annotation `{annKey}` | the vertical rules and shaded ranges, in mark order and, within a mark, in value order | `"{type}:{from}[/{to}]:{label}"`: `type` is `rulex`, `spanx` or `spany`; `from` and `to` are the **keys** (§1.1) of the x values, or for `spany` the two y values in the **number** form, `/{to}` only for a range; `label` is the label, or empty |
| table row `{rowKey}`, modes x and band | the table's rows, in row order | the row's **key** (§1.1); in mode band this gives the same keys as the categories, so a band row and its bars share `{xKey}` |
| target and table row `{rowKey}`, mode `el` | the rows, in row order | the row's `k`, or, for a row with a `ky`, `k`, then U+001F, then `ky`, so a target and its table row share `{rowKey}` |
| table row `{rowKey}`, mode `el` with `cols` | the grid rows, in order | the grid row's `ky`: a table row stands for `cols` targets, so it shares no key with them |
| table row `{rowKey}`, charts of only dots | per series, that series' rows in row order; the id is `{seriesKey}-{key}` | the row's key |
| table row `{rowKey}`, a cell's | as cells; the id is `{seriesKey}-{cellKey}`, so a cell and its row share `{cellKey}` | as cells |

For example, two series both named `p50` get `2e119f3a` (`p50`) and
`4e3e42de` (`p50#1`); see the
[`collisions` fixture](../spec/conformance/collisions/checks.json).

### 4.2 Geometry attributes

Three root attributes tell the client how the chart maps data to the plot,
so it can tell a sliding window from a change of values (§6.8.3) and turn a
drag into data values (§6.6). They MUST describe the scales actually used to
draw the frame.

```
data-hp-plot = left SP top SP right SP bottom        ; viewBox units, left < right, top < bottom
data-hp-x    = "time" SP d0 SP d1                    ; epoch ms, d0 < d1
             / "linear" SP d0 SP d1                  ; linear values, d0 < d1
             / "log" SP d0 SP d1                     ; linear values, 0 < d0 < d1
             / "band"                                ; categories; no numeric domain
data-hp-y    = "linear" SP y0 SP y1                  ; y0 < y1
             / "log" SP y0 SP y1                     ; 0 < y0 < y1
```

All numbers are in the **number** form. `d0` maps to `left` and `d1` to
`right`, `y0` to `bottom` and `y1` to `top`; values between map linearly
(on a `log` scale, linearly in their logarithm, below). A
degenerate domain (one point, or all values equal) MUST be widened, in any
way, so that `d0 < d1` and `y0 < y1`. Plot coordinates SHOULD be rounded to
2 decimals like other coordinates; domain values MUST NOT be rounded (a
sliding window compares them exactly). The plot is the unclipped data area,
not the clip rectangle (which may be padded). "Describe" is exact: a key
mapped through these attributes lands where its row is drawn. A float64
of epoch ms resolves only about 0.24 µs near 2026, so for a time domain a
few microseconds wide, rounded ends describe a different scale (by tens of
pixels); such a server meets this rule by drawing through the numbers it
writes (the reference server rounds the ends outward to representable
numbers). For example, the reference `line-time` fixture has
`data-hp-plot="24 8 228 98" data-hp-x="time 1772546400000 1772547600000" data-hp-y="linear 40 46"`.

A chart in mode `el` has no numeric scales: it writes no `data-hp-y`, and
no `data-hp-x` or `data-hp-x="band"`, so no client slides or brushes it.
Its `data-hp-plot` is a box that contains every target and every anchor,
edges included.

On a `log` scale both ends are above zero and values map linearly in
their base-10 logarithm: `x = left + (log10 v − log10 d0) / (log10 d1 −
log10 d0) × (right − left)`, and the same for y. The ends SHOULD differ
by more than one part in a million, as the difference of two logarithms
keeps too few digits below that to describe the scale. A value at or below
zero has no place on it: it is missing, in the metadata, the table and the
marks alike (§3.5, §3.8), never drawn at an edge, and a server SHOULD say
in the description how many it left out, and that the scale is
logarithmic. Marks that are lengths from zero (bars, diverging ones too, bullets, areas and waterfall
steps over a log y axis) are not defined on a log scale, which has no
zero, nor are candles or bars over intervals (below) over a log x axis,
which would not draw them evenly wide; cells and shapes need linear axes
(§3.3). Log x values are linear values (§1.1) wherever they are sent or
compared. See the [`log-y`](../spec/conformance/log-y/checks.json) and
[`log-x`](../spec/conformance/log-x/checks.json) fixtures.

A client treats a `log` x axis like `band`, with no slide (§6.8.3) and
no brush (§6.6), and MUST NOT map positions on a log axis as if it were
linear. Later kinds will be new keywords; a client MUST treat an x
kind it does not know the same way, and a y kind it does not know as no y
geometry. Spec 1 defines mode `band`
only with `data-hp-x="band"`.

Bars on a time or linear axis (a histogram, time-bucketed counts) use mode
`x` and span evenly spaced intervals: `xs` are the bars' centres, and a
bar's row key is its centre's key, so that it maps to where its row is
drawn. The intervals are even because the client reads the row nearest the
pointer, which is the interval under it only when all are equally wide; a
server SHOULD draw uneven ones (calendar months) over categories.

### 4.3 Row keys

At Level 2 every metadata row MUST carry `k` (§3.5). The client keeps a
keyboard reader on the same x by key across frames, and select and brush
send keys back to the server (§5). Keys MUST be unique among the rows of a
chart in modes `x` and `band` (one row per x value), and in mode `el` (one
row per category) the pairs of `k` and `ky` MUST be, with no `ky` counting
as an empty one. In mode `xy` two points
of a series may share a key. An empty category is a valid key, but the
client sends no empty parameter (§6.7), so such a row cannot be selected.

### 4.4 Frame stability

- A server SHOULD produce the same bytes for the same data (no clock reads
  or map-iteration order in the output), so `HX-PTag` and 304s work.
- Element order and structure SHOULD stay the same from frame to frame,
  apart from added and removed data. Id-less elements (tick labels, grid
  lines) are matched by position.
- A server SHOULD keep the plot rectangle stable while only the x window
  moves. A rectangle that changes width by more than 10% between frames
  turns the slide into a snap (§6.8.3).
- A sliding window SHOULD include the last point before the window start
  (drawn, clipped by the plot's clip path, and left out of the metadata and
  the table per §3.5), so the line reaches the plot's left edge during a
  slide instead of leaving a gap.

### 4.5 Transports

Level 2 uses htmx's own transports. The client adds no transport of its own.

- **Polling.** `hx-get` with `hx-trigger="every Ns"` and
  `hx-swap="innerMorph"`. With the `hx-ptag` extension, a server SHOULD send
  `HX-PTag: "<tag>"` with each frame, where the tag is a content hash of the
  response body, and answer a request whose `HX-PTag` header equals the
  current tag with a bodiless `304`. Tags are compared after trimming
  whitespace, a `W/` prefix and one pair of quotes.
- **Server-sent events.** `hx-sse:connect` with `hx-swap="innerMorph"`. Each
  unnamed message's `data:` lines carry one complete fragment (the chart,
  and its table when the page shows one). A server MUST split the fragment
  into `data:` lines at every CRLF, CR and LF, as hx-sse does when it reads
  them. A server SHOULD send `retry:`. The rest of this item describes
  hx-sse 4.0.2, which a server and a page have to work with:
  - **Starting.** A stream that cannot start SHOULD answer `503` with
    `HX-Reswap: none`. hx-sse takes over a response only when its
    `Content-Type` is `text/event-stream`; any other answer goes through the
    normal htmx swap (so without `HX-Reswap: none` an error body would
    replace the chart), and a failed *first* connection is never retried:
    hx-sse reconnects only a stream that was once open. No status code
    changes this, so a `503` on the first connection leaves the chart on its
    current frame until the page reloads. A page that must recover from that
    needs its own retry, such as a trigger that fetches the stream element
    again (see the container below).
  - **Reconnecting.** When an open stream ends, hx-sse reconnects after the
    `retry:` delay (500 ms by default), give or take 30%. It doubles the
    delay, up to a minute, only while reconnects fail with a network error
    or a non-2xx status; any 2xx resets it. A server that cannot serve a
    reconnect therefore SHOULD answer a non-2xx status such as `503`, never
    a `204` (which keeps every open page reconnecting about twice a second).
    For the same reason a server SHOULD skip a frame it fails to render and
    keep the stream open, rather than end the stream.
  - **Changing the stream.** The stream URL, including any `hp-w`, is fixed
    when the stream connects. To change it (a new size, a zoom, a filter), a
    page MUST replace the stream element with a swap that removes the old
    element from the document: `innerHTML` on its container, or
    `outerHTML`. It MUST NOT morph a new `hx-sse:connect` value into a live
    element (`outerMorph`, or a morph of its container). A morph keeps the
    node, so hx-sse's read loop, which runs while the element is in the
    document, reconnects to the old URL, and two streams swap frames into
    one element.

  The usual shape is a container that fetches its stream element, so that
  a resize or a zoom replaces it:

  ```html
  <div class="zoom" hx-get="/cards/tp" hx-trigger="htmx:plot:brush"
       hx-target="#tp" hx-swap="outerHTML" hx-sync="replace" hx-plot:brush>
    <div id="tp" hx-get="/cards/tp" hx-trigger="load, htmx:plot:resize"
         hx-swap="innerHTML" hx-plot:autosize>
      <div class="stream"><svg id="tp-chart" class="hp" data-hp="1" …>…</svg></div>
    </div>
  </div>
  ```

  `/cards/tp` answers a request from `#tp` with a stream element whose URL
  carries the size and any range:
  `<div class="stream" hx-sse:connect="/stream/tp?hp-w=800" hx-swap="innerMorph">…</div>`.
  The page renders the first frame without `hx-sse:connect`, and `load`
  fetches the stream element at the container's real width, so only one
  stream opens. `htmx:plot:resize` fires on `#tp` itself, so `#tp`'s own
  trigger sees it although the event does not bubble. A brush answers with
  the whole container (`outerHTML`), whose `hx-get` carries the range
  (`/cards/tp?from=…&amp;to=…`) and whose child is the zoomed frame without
  `hx-sse:connect`; the new container's `load` then opens the zoomed stream,
  and later resizes keep the range.
- **Several targets.** One response MAY update other elements with
  `<hx-partial hx-target="…" hx-swap="…">`.
- **Errors.** Pages SHOULD set
  `<meta name="htmx-config" content='{"noSwap":[204,304,"4xx","5xx"]}'>` so
  an error page from a proxy is never swapped into a chart.
- A URL that serves either a full page or a fragment depending on
  `HX-Request` SHOULD send `Vary: HX-Request, HX-Request-Type`.

### 4.6 Size parameters

When the page uses `hx-plot:autosize` (§6.2), requests carry `hp-w` and,
for `both`, `hp-h` (§6.7). A server:

- MUST accept these parameters on every chart URL without error;
- SHOULD render the chart that wide (or that tall), in CSS px;
- SHOULD clamp values to [50, 4096] and use its default for missing,
  non-numeric, non-finite, zero or negative values.

Only `hp-w` is sent by default, because a wrapper without a CSS height takes
its height from the chart inside it; echoing that back would grow the chart
on every request.

## 5. Gestures (Level 3)

Select and brush are hypermedia exchanges: the client dispatches an event
(§6.9), the author's `hx-trigger` turns it into an ordinary htmx request,
and the extension adds the gesture's values as parameters (§6.7). The server
answers with HTML like any other request.

### 5.1 Parameters

| Parameter | Sent with | Value |
|---|---|---|
| `hp-chart` | select, brush | the chart's id |
| `hp-x` | select | the **key** of the selected x |
| `hp-y` | select | the second key, `ky`, of the selected row (§3.5; omitted when it has none) |
| `hp-series` | select | the name of the selected series, from `data-hp-series` (omitted when none) |
| `hp-key` | select | the selected point's own key: in mode `xy` its row's `p`, in modes `x` and `band` the point key of an entry of its row, by the rule of §6.6 (§3.5; omitted when there is none) |
| `hp-x0`, `hp-x1` | brush | the range's ends: **time values** on a time axis, **linear values** on a linear axis |

The values are form values: htmx encodes them as
`application/x-www-form-urlencoded` (in the query string for GET and DELETE,
in the body otherwise). An author's own `hp-*` values always win (§6.7).

### 5.2 Select

A select means "the reader chose this x (and maybe this series)". A Level 3
server:

- MUST parse `hp-x` by the chart's x kind (a time value, a linear value, on a
  log axis too, or a category; in mode `el` a category) and MAY match it against its data exactly,
  because the value is a key the server itself wrote;
- when its rows have a `ky` (§3.5), SHOULD read `hp-y`, a category, with
  `hp-x`: the two together name the row. `hp-x` alone, from a client that
  does not know `ky` or from a link written without it, may match several;
- SHOULD treat a missing or unknown value as no selection, not an error.
- MAY use `hp-key`, when its charts write point keys (§3.3), to find the
  one point selected among several at that x (or the bar of the series
  selected), and SHOULD treat an unknown key as no selection. A select always sends `hp-x`; a request with
  `hp-key` and no `hp-x` is not a select.

What it answers is the application's business: a detail fragment, a
filtered table, a highlighted chart. On a chart of intervals (§4.2) `hp-x`
is an interval's centre, so a server matches the interval that contains
it.

### 5.3 Brush

A brush means "the reader marked this x range", usually to zoom. A Level 3
server:

- MUST NOT assume `hp-x0 ≤ hp-x1`; it orders them;
- on a time axis, MUST accept any RFC 3339 `date-time` and SHOULD also
  accept the HTML `datetime-local` form (`YYYY-MM-DDTHH:MM`, optionally
  `:SS` and a fraction, no offset), read in the chart's time zone, so that a
  plain `<input type="datetime-local">` form can send a range (§5.5). Where
  that zone's clocks change, it SHOULD read a wall time as JavaScript's
  `Date` and Python's `fold=0` do: a time the clocks repeat is the first of
  its two instants, and a time they skip is read with the offset in effect
  before the change (in New York on 2026-03-08, `02:10` is 07:10Z, which
  is 03:10 EDT). Appendix B's `parse_time_value` does this;
- on a linear axis, MUST accept any finite JSON number and MUST reject
  everything else: values that overflow to infinity (`1e999`), and forms
  that a language's float parser may take but JSON does not (`inf`,
  `Infinity`, `NaN`, `1_0`, `0x10`, `+1`, `1.`, `.5`, surrounding spaces);
- SHOULD ignore a brush whose values do not parse;
- SHOULD answer a zoom by re-rendering the chart with the x domain fixed to
  the range, so that axes, ticks and labels are the server's again;
- on a chart of intervals (§4.2), SHOULD widen the range to the edges of
  the intervals that contain `hp-x0` and `hp-x1`: a keyboard brush sends
  their centres, which would cut the first and last bars in half.

A zoom SHOULD become page state: the server answers with an
`HX-Push-Url` header naming the page URL that shows this range (not the
fragment URL), so the zoomed view can be bookmarked and Back undoes it.

### 5.4 Example: brush to zoom a live chart

```html
<div class="zoom" hx-get="/charts/latency" hx-trigger="htmx:plot:brush"
     hx-target="#latency" hx-swap="outerMorph" hx-sync="replace" hx-plot:brush>
  <div id="latency" hx-get="/charts/latency" hx-trigger="every 10s"
       hx-swap="innerMorph" hx-sync="closest .zoom:drop" hx-plot:autosize>
    <svg id="lt" class="hp hp-anim" data-hp="1" …>…</svg>
  </div>
</div>
```

Dragging across 2:05 PM to 2:15 PM sends:

```http
GET /charts/latency?hp-w=800&hp-chart=lt&hp-x0=2026-03-03T14%3A05%3A00Z&hp-x1=2026-03-03T14%3A15%3A00Z HTTP/1.1
HX-Request: true
HX-Request-Type: partial
HX-Source: div
HX-Target: div#latency
```

`hp-w` comes from `#latency`, the request's target, because it carries
`hx-plot:autosize`. The server tells this request from a poll of the same
URL by the presence of `hp-x0` and `hp-x1`. Because the swap is
`outerMorph`, it answers with the whole polling element, whose `hx-get` now
carries the range so later polls stay zoomed:

```http
HTTP/1.1 200 OK
Content-Type: text/html; charset=utf-8
HX-Push-Url: /dashboard?from=2026-03-03T14%3A05%3A00Z&to=2026-03-03T14%3A15%3A00Z

<div id="latency" hx-get="/charts/latency?from=2026-03-03T14%3A05%3A00Z&amp;to=2026-03-03T14%3A15%3A00Z"
     hx-trigger="every 10s" hx-swap="innerMorph" hx-sync="closest .zoom:drop" hx-plot:autosize>
  <svg id="lt" class="hp hp-anim" data-hp="1" data-hp-x="time 1772546700000 1772547300000" …>…</svg>
</div>
```

A poll answers with the inner content only (`innerMorph`). A polling element
is the one place where the outer swap matters: an inner swap cannot change
the polling element's own `hx-get`. The two `hx-sync` attributes put both
elements on one request queue (htmx 4 takes the queue from the selector
before the last colon): the brush aborts a poll in flight, and polls are
dropped while the brush is pending, so a late poll cannot swap the unzoomed
frame back.

### 5.5 Equivalents in plain HTML

Pointer gestures are not available to every reader (§8). A page that offers
select or brush SHOULD offer the same requests through ordinary HTML
controls. Because the parameters are plain form fields, these work with no
client and no script:

```html
<!-- select: one link per table row, with the row's key -->
<a href="/detail?hp-chart=lt&amp;hp-x=2026-03-03T14%3A10%3A00Z">Details for 2:10 PM</a>

<!-- brush: a from/to form, inside the .zoom wrapper of §5.4 -->
<form action="/dashboard" hx-get="/charts/latency" hx-target="#latency" hx-swap="outerMorph"
      hx-sync="closest .zoom:replace">
  <input type="hidden" name="hp-chart" value="lt">
  <label>From <input type="datetime-local" name="hp-x0" step="1"></label>
  <label>To <input type="datetime-local" name="hp-x1" step="1"></label>
  <button>Zoom</button>
</form>
```

A point with a key of its own (§3.3) gets a link with `hp-key` too, as a
select of it would send:
`/detail?hp-chart=dk&hp-x=2&hp-key=ev-2` (written `&amp;` in an `href`).
In the same way a row with a `ky` gets a link with `hp-y`:
`/detail?hp-chart=tm&hp-x=Compute&hp-y=Cloud`.
A heatmap's cell is linked the same way, its column as `hp-x` and its row
as `hp-y`.

The form needs the same `hx-sync` as the brush in §5.4, for the same
reason: without it, its request has a queue of its own, a poll already in
flight is not aborted, and when that poll lands it morphs the live frame
back into the zoomed element, which then stays wrong until the next poll.
A "back to live" link that targets the polling element needs it too.

After a select or a zoom, the server SHOULD also update a polite live region
on the page (for example through `<hx-partial>`) with what changed, such as
"Showing 2:05 PM to 2:15 PM": the client cannot know what the request did,
and a morph of `<title>` or `<desc>` is not announced.

## 6. The extension

### 6.1 Loading and registration

- The script is `hx-plot.js`, with no dependencies and no build
  step, loaded with a plain `<script>` tag after htmx 4
  (`htmx.org@4.0.2` or later 4.x). The reference client keeps three parts
  in optional companion scripts, each loaded with its own tag after
  `hx-plot.js`: brushing (§6.6) in `hx-plot-brush.js`, the path tween
  (§6.8.4) in `hx-plot-tween.js`, and keyed marks (hovering and selecting
  keyed dots in mode `x`, and `data-hp-active`; §6.5, §6.6) in
  `hx-plot-marks.js`. A companion does nothing unless
  `hx-plot.js` has started. It MUST register the extension under the
  name **`plot`**: `htmx.registerExtension('plot', …)`. A page that
  restricts extensions lists it by that name:
  `<meta name="htmx-config" content='{"noSwap":[204,304,"4xx","5xx"],"extensions":"sse,ptag,plot"}'>`.
- The client decides once between **htmx mode** (htmx is loaded) and
  **standalone mode** (§6.10): when it runs, or, when htmx is not loaded
  yet and the document is still loading, at `DOMContentLoaded`. By then
  an htmx loaded by a module script (the `htmx.org` package's `module`
  entry) or a deferred script has run, though such a script runs after a
  classic `<script>` placed after it. Standalone mode on a page that has
  htmx attributes (`hx-get`, `hx-post`, `hx-trigger`) usually means htmx
  loaded later still: its requests then carry no `hp-*` parameters. A
  client MAY warn on the console then; the reference client did until
  v0.18.0 and no longer does, for size (its README's set-up says how to
  load htmx first). In htmx mode it MUST start only
  if htmx accepts the registration: when `htmx.config.extensions` is
  non-empty and does not list `plot`, the client MUST do nothing at all (no
  listeners, observers, status region or events), as the page's operator
  asked.
- It MUST be safe to load twice (the second copy does nothing). It sets
  `globalThis.hyperplot = {version}`, which is that guard and the hook for
  the optional companion script (§6.8.4). This one global is the
  extension's only deviation from htmx's no-globals pattern. The guard and
  the companions MUST test for an own property of `globalThis`, not a truthy
  `globalThis.hyperplot`: an element with `id="hyperplot"` (or an `<img>`,
  `<form>`, `<embed>` or `<iframe>` named so, which user content can
  carry) also appears as `window.hyperplot`, from the window's prototype
  chain.
- In htmx mode the client ignores charts and autosize elements inside
  `[hx-ignore]` (or the prefixed `[data-hx-ignore]`), as htmx itself does.
- There is no `hx-ext` attribute; htmx 4 removed it.

### 6.2 Attributes

Authors put these attributes on elements around charts. Both are
**container attributes**: the client finds the nearest element at or above
the element in question that carries the attribute, with `closest()`, and
reads its value there. htmx's `:inherited` and `:append` suffixes and
`htmx.config.implicitInheritance` do not apply to them. The client accepts
htmx's spellings: `hx-plot` and `htmx.config.prefix + 'plot'` (default
`data-hx-plot`), each joined to the name by `:` or by
`htmx.config.metaCharacter` when one is set (`hx-plot:brush`,
`data-hx-plot:brush`, `hx-plot-brush` with metaCharacter `-`). An empty
value is a value: the client tests for presence, not truthiness.

| Attribute | On | Values | Meaning |
|---|---|---|---|
| `hx-plot:autosize` | the element whose content box sizes the chart (usually the swap target) | empty or `width`; `both` | watch the element's size: dispatch `htmx:plot:resize` when it changes, and add `hp-w` (and for `both`, `hp-h`) to requests whose target is this element or inside it |
| `hx-plot:brush` | a chart's ancestor | empty or `x` | allow brushing the x axis of the charts inside (time and linear axes only, not log) |

Unknown values MUST be treated as the default. Changing any `hx-*`
attribute in a morph makes htmx re-initialize the element; servers that
render these attributes SHOULD keep them constant across frames. Tuning
(whether to slide, how long) is configuration, not an attribute (§6.3).

### 6.3 Configuration

The settings for a swap are, from lowest to highest precedence: the
defaults below, `htmx.config.plot` (usually set from the `htmx-config` meta
tag: `{"plot":{"slide":false}}`), and the `plot` object of the request's
`hx-config`, which htmx merges into `ctx.request` for every request,
including SSE messages, whose request is the stream's. So an element can
tune the swaps its own requests cause:
`hx-config='{"plot":{"slide":false}}'`, or in htmx's short form
`hx-config="plot.slide:false"`, on a polling element or an
`hx-sse:connect` element (with `hx-config:inherited` on an ancestor to cover
several). Without htmx only the defaults apply.

| Key | Default | Meaning |
|---|---|---|
| `slide` | `true` | sliding-window animation (§6.8.3); `false` makes a moved window snap instead |
| `follow` | `true` | live tables that were scrolled to their end stay at the end (§6.8.7) |
| `keepOpen` | `true` | morphs never close or open a `<details>` that holds a table (§6.8.7) |
| `duration` | `350` | slide duration in ms; it matches the stylesheet's transitions. A value that is not a finite number ≥ 0 counts as the default |
| `easing` | `"ease-out"` | slide timing function; `"linear"` suits charts that update every second. A value that is not a CSS easing function (such as a JavaScript library's `"easeOutCubic"`) counts as the default, so a configuration mistake never breaks a swap |
| `strings` | `{"noData": "no data", "range": "{0} to {1}"}` | the client's own words in announcements: a `"–"` value, and a brush range (`{0}`, `{1}`: the two row headings) |

### 6.4 Finding charts

A chart is any `svg.hp` element. The client parses its metadata when it
first needs it and re-parses only when the text changes. It MUST tolerate
malformed JSON (the chart is then inert) and MUST NOT throw.

### 6.5 Pointer and keyboard (Level 1)

- **Hover.** In mode `x` the pointer activates the nearest `xs` entry (the
  lowest index on a tie) while it is between `top` and `bottom`; the client
  shows `line.hp-crosshair` there. In mode `band` it activates the nearest
  band centre while inside the outer bands (`xs[0] − bw/2` to
  `xs[n−1] + bw/2`) and between `top` and `bottom`, and shows
  `rect.hp-band-hl` over that band. In mode `xy` it activates the nearest
  point within 12 CSS px (24 for touch) and rings it with `circle.hp-focus`.
  Of points at exactly the same distance, the one drawn on top wins: the
  one whose element (found as under Hidden points, below) comes later in
  document order, which is paint order (within a series, data order; a
  series in `g.hp-marks.hp-above` over those in the first `g.hp-marks`).
  Where either point has no element, the later point in `pts` wins. Only
  exact ties are decided this way; a nearer point always wins, and select
  (§6.6) takes the same point. (Before v0.17.0 the reference client took
  the earlier point; this is client behaviour within spec version 1.)
- **Hover in mode `el`** (§3.5.1). The pointer activates the row of the
  topmost element at its position that is a target of the chart or lies
  inside one, looking past elements that are neither
  (`document.elementsFromPoint`); where there is none, the row whose
  anchor is nearest within 12 CSS px (24 for touch), as in mode `xy`,
  exact ties included. (The event's own target does not do: a touch pointer
  stays with the element it pressed, and a swap moves elements under a
  pointer that sends no event.) The client outlines the active target with
  `path.hp-focus` over `path.hp-halo`: the `d` of a target that is a
  `path`, or the bounding box of any other; a row without a target gets a
  ring at its anchor. There is no crosshair. During a CSS transition the
  outline shows the target's final shape. After a swap the client hits
  again at the pointer's last position, and after a swap that animates a
  chart with `hp-anim` once more when the transitions have ended
  (`duration` and one frame), since what is drawn then moves under a
  resting pointer.
- **Hover by keyed dots in mode `x`** (the reference client with its
  optional companion `hx-plot-marks.js`, §6.1; client behaviour within
  spec version 1, §2.3). A **keyed dot** is a `circle.hp-dot`, or a
  symbol's `path.hp-dot` (§3.3), that is a
  child of a `g.hp-series`, is rendered (as under Hidden points, below:
  a dot that the page's CSS hides, through its own classes or its
  series', is none), has a `cx` (a symbol: the first number of its `d`)
  within 0.03 units of an `xs[j]` (both are
  written to 2 decimals, §1.1), and whose series' entry in row `j` (the
  entry whose slot's series group, the `g.hp-series` whose class is
  `hp-s{slot}`, is the dot's parent) has a point key (§3.5). The key
  comes from that entry, never from the dot's `data-hp-key`, which a
  client MUST NOT rely on (§3.3). Two points of one series at one x with
  different keys share an entry with no key (§3.5), so their dots are no
  keyed dots. A keyed dot's **reach** is 6 CSS px from its centre (`cx`,
  `cy`) for a mouse or pen pointer, or 24 CSS px for a touch, or, when
  that is more, its drawn radius plus half its stroke width (its `r`,
  or the distance to a symbol's farthest corner, and its
  `stroke-width` attribute, in CSS px at the chart's scale), so that a
  click anywhere on a large dot reaches it. In mode `x`, the keyed dot
  nearest the pointer (by distance to its centre) among those whose
  reach the pointer is within is the **active dot**, and its row `j` is
  the active point, wherever the nearest `xs` entry is; of keyed dots at
  exactly the same distance the later in document order wins. With no
  keyed dot in reach the pointer activates the nearest `xs` entry, as
  above. The crosshair, the
  tooltip, the two-tap rule for touch (§6.6) and select follow the active
  row. Modes `band` and `xy`, and the keyboard, are unchanged. Without the
  companion the nearest `xs` entry is the active point, as above, and
  select keeps its row rule (§6.6). Pages whose mode-`x` charts have
  keyed dots (a line beside keyed events, say) are best served with the
  companion loaded: a click on a dot then names that dot.
- **Active keyed mark** (the reference client with `hx-plot-marks.js`).
  The client sets the attribute `data-hp-active` (value empty) on the one
  element that is the active keyed mark, for a page's CSS to ring it
  (`[data-hp-active] { … }`): in mode `x`, the pointer's active dot, or,
  for a keyboard point, the dot (in the series group of the entry, at the
  row's x) of the row's one keyed entry among those the reader sees, the
  entry whose key Enter sends (§6.6); in mode `xy`, the element of the
  pointer's or the keyboard's point (found as under Hidden points) when
  its row has a key `p` and the element is rendered. For a keyboard point
  in mode `x`, a row with two or more keyed entries marks nothing; the
  pointer's active dot is marked however many keyed entries its row has. A
  point without a key, and mode `band`, mark nothing. The client removes the attribute when the point is hidden and
  before it marks another element, and sets it again after every swap
  (§6.8.8).
- **Tooltip.** One `div.hp-tip` (`aria-hidden="true"`) for the page:
  `div.hp-tip-t` with `t`, then per entry `div.hp-tip-row` holding
  `span.hp-key.hp-s{slot}`, `b.hp-tip-v` (value) and `span.hp-tip-n` (name).
  The key's `hp-s{slot}` is followed by the author classes (§3.3) of the
  series group whose classes include `hp-s{slot}`: a client SHOULD copy them and
  MUST NOT copy `hp` or `hp-*`, `hp-neutral` (§3.3) excepted, which it
  SHOULD copy too. The key SHOULD also carry the symbol its
  point is drawn as (§3.3), as `data-hp-symbol`: in mode `xy` that of the
  point's element (found as under Hidden points, below), and none when the
  element has none, whatever its series group has; in modes `x`,
  `band` and `el`, whose entries are per series, that of the series group. The
  reference stylesheet draws a key with a name it knows (the table of §3.3)
  as that symbol, at the legend key's size, in forced colours too, and
  any other as the plain bar.
  All text MUST be inserted with `textContent`. The tooltip and the status
  region (below) go in the open `<dialog>` or popover that holds the active
  chart, else in `<body>`: a modal dialog or a popover is in the top layer
  and makes the rest of the page inert, so a tooltip outside it is painted
  under it and a status region outside it is not exposed. The client moves
  the status region when a chart takes focus, before its first step is
  announced, and keeps it with the focused chart across swaps. In a dialog
  or popover that has a transform, filter or `contain` (which then
  positions a fixed element instead of the viewport), the tooltip still
  sits by its point, at its own width. A pointer tooltip closes when the
  page, or an element that holds the chart, scrolls; scrolling any other
  element (a followed live table, a log) leaves it. A keyboard tooltip
  follows its point as the page scrolls; while the point is outside the
  viewport (in modes `x` and `band`, while the plot's whole vertical span
  is), it is hidden rather than held at the viewport's edge, and it shows
  again when the point scrolls back, with the active point, its marks and
  the focus unchanged. The reference client takes the top of the viewport
  to be the page's `scroll-padding-top` (the root element's computed
  value, which a page with a sticky header sets to the header's height;
  a percentage is of the viewport's height, and `auto` is 0): a keyboard
  tooltip is also hidden while its point (or plot) is above that line,
  and no tooltip, pointer or keyboard, is placed above it; a tooltip in an
  open dialog or popover, which covers the header, ignores it. The
  tooltip takes no pointer events (`pointer-events: none`, which the
  client sets inline as the stylesheet does): it is never the target of
  a pointer event, and a click or tap where it lies reaches the chart (or
  whatever is) under it, and selects what lies there (§6.6). The pointer
  can still rest on the tooltip (WCAG 1.4.13, hoverable), which the client
  decides by geometry: once a mouse or pen pointer has rested on its
  active point for 400 ms (a reader, not a pointer scanning the chart),
  the active point stays while the pointer is inside the tooltip's box
  (its bounding rectangle), and while it heads there (inside the convex
  hull of the position where it chose the point and that box; the
  reference client allows 300 ms after the last such move). Once the
  pointer is inside the box the point stays as long as it is; moving out
  of the box, or out of the window from it, acts as moving out of the
  chart does. A pointer that has not rested hovers the chart under the
  tooltip, and touch is never held. (Before v0.19.0 the reference
  client's tooltip took pointer events and the hold followed the event
  target; this is client behaviour within spec version 1.)
  `rect.hp-band-hl` and the ring, like the crosshair, move to the active
  point at once, with no CSS transition. In mode `el`, whose targets can be
  large, a mouse or pen tooltip sits by the pointer on both axes; one for
  touch, for the keyboard or under reduced motion sits by the row's anchor.
- **Keyboard.** A focused chart steps through its points with ArrowLeft and
  ArrowRight, Home and End; Escape hides. A key pressed with Alt held, or
  with Ctrl or Meta held, is the browser's, and the reference client
  ignores it, with these exceptions: Ctrl+Home and Ctrl+End in a grid
  (below), Escape, and Enter with Ctrl or Meta
  held (and Alt not), which selects as Enter does (§6.6), so that a page
  can treat it as it treats a Ctrl- or Cmd-click (since v0.19.0; before,
  the client ignored it). Modes `x` and `band` step in index
  order; mode `xy` steps in the order the payload's `ko` gives (§3.5), on
  the `pts` coordinates: without it left to right, then bottom to top at
  equal x; with `"y"` bottom to top and with `"y-desc"` top to bottom,
  then left to right at equal y; and points at the same position in
  `pts` order. A client that meets a `ko` value it does not know steps
  left to right, and ignores `ko` in modes `x` and `band`. Mode `el` steps
  in index order, and there ArrowDown and ArrowUp step as ArrowRight and
  ArrowLeft do, since its rows may run down the chart or around it; an
  Arrow key that would step past the first or the last row, or past the
  last one that shows (Hidden points, below), does nothing and is not
  consumed, so the page scrolls. A chart whose rows run down it can be
  taller than the screen, so in mode `el` the client SHOULD scroll the
  target of the row it steps to into view, by the least distance that
  shows it (`scrollIntoView({block: "nearest"})`), and not at all when it
  is in view already; refreshes scroll nothing. With a valid `cols`
  (§3.5) the keys move in the **grid** instead: ArrowLeft and ArrowRight
  by one cell and Home and End to the ends, all within the grid row, and
  ArrowUp and ArrowDown by one grid row in the same column; Ctrl+Home and
  Ctrl+End go to the chart's first
  and last cell. Nothing wraps. A key that would leave the grid stays on
  its cell and is consumed all the same, so that a reader who holds it
  down does not start to scroll the page, and the cell is announced again,
  which tells a reader who cannot see it that it is the last one that way.
  With no active cell, the arrows, Home and End start at the first or the
  last cell, as without `cols`. A client that reads `cols` MUST move this
  way; one that does not know it steps as in any chart of mode `el`. Each
  step is announced through a `role="status"` region as
  `"{t}: {name} {value}, …"` (an empty `t` is left out with its `": "`), with `"–"` spoken as `strings.noData` and
  an entry whose value is empty (§3.5) read as `"{name}"` alone, so a
  row of one such entry reads `"{t}: {name}"`; the entries are the
  row's, so a series a row leaves out (§3.5) is not read, and a row with
  no entries reads `"{t}"`.
  Refreshes are never announced. Focus that leaves the chart hides the
  keyboard tooltip, but only once it has really moved (the client decides a
  frame later): a swap that removes a focused chart blurs it first, and the
  chart is then found again (§6.8.6).
- **Hidden points.** What the page's CSS hides is not read. An element is
  hidden when it, or an ancestor up to the root `svg`, is not rendered:
  computed `display: none`, or `visibility` `hidden` or `collapse` (the
  reference client asks `Element.checkVisibility({visibilityProperty:
  true})`, and the computed `display` of each `g` at or above the element,
  since Chrome's answer is true inside a `g` with `display: none`). In mode `xy` a point is hidden when its element is. The client
  finds point i's element from the payload: it walks the children of the
  series group whose class is `hp-s{slot}` for the row's first entry (for
  slot 0, the `path.hp-cell` elements) in document order to the next
  element at the point's position (a circle whose `cx` and `cy` are within
  0.03 units of it, a symbol whose `d` opens there, §3.3, or a cell whose rectangle, §3.3, contains it), passing
  over elements drawn but not listed, such as a dot outside the x domain
  (§3.5); a point with no such element is shown. In modes `x` and `band`
  an entry is hidden when the series group whose class is `hp-s{slot}` is;
  a row that has entries, all of them hidden, is hidden, and a row with no
  entries is not. In mode `el` a row is hidden when its target is, or, as in
  modes `x` and `band`, when every series group its entries name is. A hidden point or row is left out of the pointer's
  search (in mode `xy` the nearest shown point within reach is taken; in
  modes `x` and `band` the pointer there activates nothing), of keyboard
  steps (Arrow, Home and End pass over it in their direction, and when no
  shown point is left that way the step lands on the nearest shown point
  back from where it would have landed; with nothing shown the keys do
  nothing and are not consumed), of the tooltip and of the announcement,
  and it is never selected (§6.6). A keyboard point that becomes hidden
  shows no tooltip or marks, and the next step starts from it. Visibility
  is read again on every pointer move and key press, so a CSS toggle needs
  no event there; the tab stop alone (next) is updated on the events
  named below. A rendered chart whose points CSS all hides (in mode `xy`
  or `el` every point that has a position; in modes `x` and `band` every row,
  each having entries, all of them hidden) is taken out of the tab order:
  the client sets the root `svg`'s `tabindex` from `"0"` to `"-1"`, and
  back to `"0"` once a point shows again. It changes only a `tabindex` of
  `"0"`, and restores only one it changed itself that still reads `"-1"`.
  A chart with no positioned points keeps its tab stop, and so does a
  chart that is not rendered at all (in a closed dialog or a hidden
  panel: its own `checkVisibility()` is false). A chart that has focus
  keeps the focus. The reference client checks at load, after every swap,
  and one animation frame after each `change` and `click` event at the
  document (listened for in the capture phase, so that no handler can
  stop it, and read a frame later, so that the page's own handlers have
  toggled their classes); a filter that script toggles with no such event
  is seen only at the next one. Before htmx's `hx-history-cache` saves a
  copy of the page, it writes `"0"` back, so the copy holds the server's
  markup. The reference client does this; other clients SHOULD. A
  client without `checkVisibility` treats every point as shown, as
  earlier clients did, and one whose `checkVisibility` lacks the
  `visibilityProperty` option sees `display: none` only. This is client
  behaviour within spec version 1: the markup does not change.
- **Touch.** A tap shows the tooltip, which stays until a tap outside the
  chart. A sideways drag scrubs the tooltip along the chart; it depends on
  the stylesheet's `touch-action` (§3.4).

[DESIGN.md, "Client extension"](../docs/DESIGN.md#client-extension-clienthx-plotjs)
has the complete behaviour of the reference client.

### 6.6 Select and brush

**Select.** The client dispatches `htmx:plot:select` (§6.9) when:

- the chart is clicked and the click's position activates a point under the
  hover rules of §6.5. For touch, the point must have been active before
  this tap's `pointerdown` (so the first tap still just shows the tooltip,
  and the second selects); the client records the active point when
  `pointerdown` arrives, before any coalesced hover update can activate it;
- a `click` with `detail` 0 arrives (a click made by assistive technology or
  by script, such as Enter in a screen reader's browse mode): it selects the
  active keyboard point if there is one, and nothing otherwise, whatever its
  coordinates; or
- Enter is pressed while the chart has focus and a keyboard point is active.

No point, no event. A `click` that ends a pointer brush (below), or the
release of a drag that was cancelled (Escape, or a swap), selects nothing.
A point the page's CSS hides (§6.5) is no point: a click where it is
drawn, Enter, or a `detail` 0 click while it is the keyboard point
selects nothing. The detail is `{chart, x, y, series, index, key, ctrlKey,
metaKey, shiftKey, altKey}`: `chart` the svg's id;
`index` the active point; `x` that row's `k` (no event when the row has no
`k`); `y` its `ky`, present only when the row has one that is not empty; `series` the `data-hp-series` of the `g.hp-series` that contains the
click target in modes `x` and `band` (when pointer capture, such as a
brush's, made the svg the click target, the target of the `pointerdown`
counts instead; empty when the target is in no series,
and always empty for Enter in those modes; a 2 px line is hard to hit, so
treat `series` in mode `x` as a hint), in mode `xy` the
`data-hp-series` of the group whose class is `hp-s{slot}` for the point's
first entry; and in mode `el` the `data-hp-series` of the series group that
contains the click target, else (and for Enter and a `detail` 0 click) of
the one that contains the row's target, and for a row without a target of
the group whose class is `hp-s{slot}` for its entry, empty when there is
none; `key` the selected point's own key (§3.3), present only when
there is one:

- in mode `xy`, the row's `p` (§3.5), when it is not empty;
- in modes `x` and `band`, and in mode `el` for a row whose entries
  carry point keys (a row band's), a point key of an entry (§3.5): take the
  entries of the row as the reader sees it, without those of the series
  groups the page's CSS hides (§6.5), and of them those that carry a
  non-empty point key and, when `series` is not empty, whose series group
  (the one whose class is `hp-s{slot}` for the entry's slot) has
  `data-hp-series` equal to `series`. When exactly one entry remains,
  `key` is its point key; otherwise (none, or two or more) there is no
  `key`. So a click on a series sends the key of that series' entry, or
  none for a series without keys, and a click on no series, a `detail` 0
  click or Enter, whose `series` is empty, sends the key of the one keyed
  entry of the row, and none when the row has several. In these modes
  CSS hides whole series only: a point the page hides inside a series
  that shows (a dot hidden through its point classes, §3.3) keeps its
  entry, whose key still counts.
- in mode `x` with the reference client's companion `hx-plot-marks.js`
  (§6.5, "Hover by keyed dots"), for a pointer click (`detail` 1 or more,
  mouse, pen or touch): when the click has an active dot, `series` is the
  `data-hp-series` of the dot's series group and `key` the point key of
  its entry, whatever the click's target; when it has none, `series` is
  found as above and there is no `key`, even for a row with one keyed
  entry, so that a click near a dot but outside its reach (which covers
  the whole of a large dot, §6.5) never names it. Enter and a `detail` 0 click keep the rule above. Without the
  companion the rule above applies to every select. (Client behaviour
  within spec version 1, since v0.19.0; §2.3.)

The reference client leaves `key`
out of the detail when there is none; another client MAY write `""`
there instead, and a listener treats a missing `key` and `""` alike.
`x` is the row's `k` whether or not there is a key. `ctrlKey`,
`metaKey`, `shiftKey` and `altKey` are copied from the properties of the
same names of the `click` or `keydown` event that caused the select
(booleans for every event a browser fires; a script's plain `Event` has
none, so they are absent there), so that a page can treat a modified
click as its own (open the detail in a new tab, say, or add to a
selection) or leave it to the browser. The reference client never selects
on a `keydown` with Alt held, and selects on Enter with Ctrl or Meta held
(§6.5; since v0.19.0, before which it ignored those too), so with it
Enter can carry `ctrlKey`, `metaKey` and `shiftKey` as true but never
`altKey`; a `detail` 0 click carries the flags its event has. They are
not request parameters (§6.7).

**Brush.** Only charts inside an `hx-plot:brush` element whose
`data-hp-x` kind is `time` or `linear` can be brushed.

- *Pointer*: a primary-button mouse or pen press on the chart within the
  plot's vertical span (`data-hp-plot`, top to bottom) starts a range; a
  press beside the plot starts at its nearer edge, because the position is
  clamped to the plot (the `scatter-xy` fixture presses at x 0). At the
  press the client converts the
  press position to a data value through the current frame's geometry, and
  keeps that value, not the pixel. Moving draws `rect.hp-brush` across the
  plot's full height, clamped to the plot. Releasing after a horizontal
  travel of at least 4 CSS px dispatches `htmx:plot:brush`, with the release
  position read through the geometry current at release; less travel is a
  click. So is a release whose value equals the press's once both are
  written as below (a drag that stayed beside the plot clamps both ends to
  the same edge): an empty range is not a brush. A drag MUST NOT start a text selection. When a swap replaces the
  frame during a drag, the client re-projects the kept value through the new
  frame and redraws the rectangle; it cancels the drag when the chart is
  gone, the new frame's x kind cannot be brushed, or pointer capture is lost.
  Touch never brushes in spec 1 (a sideways drag stays a tooltip scrub).
- *Keyboard*: with a keyboard point active, Shift+ArrowLeft and
  Shift+ArrowRight extend a range from that point (the anchor) one point at
  a time, and Shift+Home and Shift+End extend it to the ends; the client
  draws `rect.hp-brush` from the anchor row's x to the active row's x, and
  the region announces `strings.range` (`"{t0} to {t1}"`); Enter
  dispatches `htmx:plot:brush` for the range; Escape cancels it.
- *Values*: a keyboard range sends the two rows' keys, lower first. A
  pointer value inverts a viewBox x position through the plot and the x
  domain:
  `v = d0 + (clamp(px, left, right) − left) / (right − left) × (d1 − d0)`;
  the two values are then ordered. On a time axis each value is rounded to
  whole milliseconds and written as a **time value**. On a linear axis each
  value is rounded to `d` decimals, the smallest `d` in 0–15 with
  `10^−d ≤ (d1 − d0) / (10 × (right − left))` (a tenth of a pixel), and
  written as a **number**.
- The detail is `{chart, x0, x1}`.
- `rect.hp-brush` (`fill="currentColor" fill-opacity="0.1"`,
  `pointer-events="none"`, `aria-hidden="true"`) stays until Escape or the
  next press on the chart; after a swap the client redraws it while the
  range is still in progress, and drops it otherwise.

### 6.7 Request parameters

In `htmx_config_request` the client adds parameters to the request's body
(a `FormData` at that point; htmx copies it into the query string for GET
and DELETE):

- **Size**: when the request's target (`ctx.target`) is an
  `hx-plot:autosize` element or inside one, `hp-w` is the nearest such
  element's content-box width in CSS px (client width less padding), rounded
  to an integer, and for `both` also `hp-h` (the content-box height). A
  value of 0 is never sent. A request that targets something else, such as
  a drill-down into another element, gets no size.
- **Gestures**: when the request's triggering event (`ctx.sourceEvent`) is
  an `htmx:plot:select` or `htmx:plot:brush` event (its type compared with
  the name as htmx dispatches it, with `htmx.config.metaCharacter` applied),
  its detail becomes `hp-chart`, `hp-x`, `hp-y` (from the detail's `y`),
  `hp-series`, `hp-key` (from the detail's `key`) or `hp-chart`, `hp-x0`, `hp-x1` (§5.1). Empty and
  missing values are not sent, and neither are the select's modifier
  flags.
- The client MUST NOT add a parameter that the request already has, in its
  body (form values, `hx-vals`) or in the query string of its URL. htmx
  deletes a URL parameter whose name is in the body before appending the
  body, so this check protects values the author wrote into `hx-get` or
  `hx-sse:connect`.

[`params.json`](../spec/conformance/params.json) has the cases.

### 6.8 Swap behaviour

#### 6.8.1 Scope

The client takes part in every htmx swap: poll responses, SSE messages,
form responses, any `hx-swap` style. It does nothing for a swap whose style
is `none` (a ptag 304 still runs htmx's swap events with `ctx.swap` set to
`"none"`). There is no custom swap style: `innerMorph` (or `outerMorph`)
stays the documented swap, so a server only has to emit morph-friendly HTML.

Before the swap the client records, for each chart in the page, its id and
root attributes, and the settings of §6.3 for this request; after it, it
pairs each new chart in a swap target with the old chart of the same id. A
new chart with no old partner is simply shown. (It records the page rather
than the swap targets, and keeps the record with the request rather than
with htmx's swap task objects, because another extension may still change
the targets or replace the tasks with copies: htmx's `hx-targets` does
both.)

#### 6.8.2 Outcomes

For each pair the client chooses one outcome:

- **slide**: the x window moved; the content slides (§6.8.3).
- **snap**: the x window changed in a way that cannot slide; the new frame
  appears at once, with no transitions.
- **none**: anything else (the x window is unchanged, or the chart cannot
  be compared); the swap proceeds untouched, and the stylesheet's CSS
  transitions (on `d`, `x`, `y`, `cx`, `cy`, `r`, `opacity`, and on cells
  `fill`) animate value changes in browsers that support them.

A frame whose time or linear x window changed never gets **none**:
interpolating a path's `d` across a moved window moves every vertex
toward its neighbour's value, so the line wobbles in place. On a log x
axis it does get **none**, as in any chart rule 1 below calls unsupported,
so a server that moves the window of one live SHOULD leave out `hp-anim`,
which makes its frames appear at once.

#### 6.8.3 Sliding windows

The fix for the wobble is Bostock's: interpolate a transform, not the path.
With `o` the old frame and `n` the new one, the client decides in this order
(the first rule that applies wins; the reason names are the fixtures'):

1. Either frame lacks `data-hp="1"`, a `data-hp-plot` of four finite
   numbers, or a `data-hp-x` of kind `time` or `linear` with finite
   `d0 < d1`: **none** (`unsupported`).
2. The new frame's class lacks `hp-anim`, motion is reduced (§6.8.5), or
   the swap runs as a view transition (§6.8.5): **none** (`static`).
3. The x kind and both domain ends are equal: **none** (`still`). This
   covers value changes and resizes that keep the window.
4. `slide` is false (§6.3): **snap** (`off`).
5. The x kinds differ: **snap** (`kind`).
6. The `viewBox` differs: **snap** (`size`).
7. The plot's top or bottom differ: **snap** (`plot`).
8. `a` (below) is not within [0.9, 1.1]: **snap** (`scale`). A zoom in or
   out lands here.
9. `|s| > (o.right − o.left) / 4`: **snap** (`far`).
10. The largest displacement, `max(|Δ(n.left)|, |Δ(n.right)|)`, is under
    0.5 CSS px at the chart's current scale (CSS px per viewBox unit):
    **snap** (`tiny`).
11. The effective duration (below) is under 60 ms: **snap** (`fast`).
12. Otherwise **slide**.

where

```
s    = (n.d0 − o.d0) / (o.d1 − o.d0) × (o.right − o.left)   ; content shift, old viewBox units
a    = ((o.right − o.left) / (o.d1 − o.d0)) / ((n.right − n.left) / (n.d1 − n.d0))
b    = o.left + s − a · n.left
Δ(x) = (a − 1) · x + b                                        ; x_old − x_new for new position x
```

`x_old = a · x_new + b` maps a position in the new frame to where the same
data was drawn in the old one. `a` is 1 when the plot keeps its width and
the window its span; it differs slightly when tick labels change the
margins or the window's span changes a little (a server whose window
follows the data's own first and last timestamps), which is why the map is
not a plain translation.

**Anchored elements.** These elements of the new frame move with the data:
the children of every `g.hp-series`, the `text.hp-dot-label` elements of
`g.hp-labels` and the `text.hp-tick` elements of `g.hp-axis-x` (at any depth:
a server may group each tick's line and label in a plain `g`), and any element
of class `hp-xa` (reserved for x-anchored marks a server adds, such as the
vertical rules, x ranges and shapes of `g.hp-annot` and `g.hp-overlay` and the rules' and
ranges' labels, §3.3). End
dots (`circle.hp-end`), direct series labels (`text.hp-direct`) and an
empty-chart message (`text.hp-empty`) are not anchored: they sit at the
newest point and move to their new place at once while the line's head
slides in under them.

**Effect.** Right after the morph and before the browser renders, the
client:

1. sets `transition: none` on every `path`, `circle`, `rect`, `line` and
   `text` of the new chart, so no CSS transition starts for this swap and
   any that a style recalculation during the morph started is cancelled
   (the marks' vertical changes snap, which also handles a y domain
   change);
2. stops any slide still running on the chart: the previous slide ends at
   once, and this one starts from the new frame's geometry;
3. animates each anchored element's CSS `transform` from a start value to
   `none` over the effective duration with `easing`. The start value puts
   the element where its data was drawn in the old frame. For `path`,
   `rect`, `polyline` and `polygon` it is
   `translateX(b px) scaleX(a)` (viewBox units; the transform origin is
   `0 0`, the SVG default). For every other element (`text`, `circle`,
   `line`, …) it is the translation alone, `translateX(Δ(x) px)`, with `x`
   the element's own `x` (its first value), `cx` or `x1`, so glyphs and dots
   are never squeezed. A dot drawn as a symbol (`path.hp-dot`, §3.3)
   SHOULD take the translation alone too, with `x` the first number of its
   `d`, its centre's: a symbol moves in a slide, and keeps its form;
4. clears its inline styles when the slide ends; a later morph also strips
   them, because the server sends no `style`.

The effective duration is `min(duration, 0.8 × t)`, where `t` is the time
since this chart's previous swap (no limit for its first), so a stream that
updates faster than `duration` slides continuously instead of jumping and
restarting.

The reference client animates with the Web Animations API
(`el.animate([{transform: start}, {transform: 'none'}], {duration, easing})`),
which needs no forced style read, so charts with outcome **none** in the
same swap target keep their CSS transitions. A client MAY move a whole
`g.hp-series` instead of its children when `|a − 1| < 0.001` and the group
carries no `clip-path` or `mask` attribute (a CSS transform moves an
element's own clip region and mask with it; the clip path on its parent
`g.hp-marks` stays put).

The clip path on `g.hp-marks` keeps sliding marks inside the plot; a
server SHOULD clip there (§3.3) rather than on each `g.hp-series`. Tick and
dot labels are not clipped and may show beyond the plot's edges for the
length of the slide. Hover and keyboard state follow the final positions
(§6.8.6); the client's own `line.hp-crosshair`, `circle.hp-focus` and
`rect.hp-brush`, redrawn right after the morph (before a settle delay or
the end of a view transition, so no frame shows the chart without them),
get the same translation so they move with their data when they mark a
keyboard point or a keyboard range. A pointer's crosshair and a brush
being dragged with the pointer are not translated: they stay under the
pointer, where the new frame's data now is (the dragged brush's other end
moves to its data at once).

**Snap** performs steps 1 and 2 and nothing else, so neither the `d`
wobble nor a long horizontal tween plays.

The [`slide` fixture](../spec/conformance/slide/checks.json) pins every
branch, including a plot whose width changes between frames.

#### 6.8.4 Path tweening where CSS cannot

Safari does not transition the CSS `d` property: it parses and ignores it,
so value changes snap there. Slides use `transform` and work in every
engine. An OPTIONAL companion script, `hx-plot-tween.js`, loaded after
`hx-plot.js`, tweens `d` in JavaScript for outcome **none** (on a chart with
`hp-anim`, with motion allowed) in browsers where CSS cannot set a path's
`d`, for the series paths whose old and new `d` have the same command
sequence; others snap, and so does a dot drawn as a symbol
(`path.hp-dot`), because its `d` is where a client finds the point (§3.3)
and must say so at every moment. It suppresses the CSS `d` transition on the paths it
handles while it runs, with the duration and easing of §6.3. It tests this
once by drawing, not with a feature query (Safari parses `d`, so
`CSS.supports` may accept it): a path whose `d` attribute is a point gets a
CSS `d` with width, and its bounding box tells which one the browser drew. Where CSS sets `d`, the
stylesheet's transition already animates these changes and the companion
does nothing. It is not needed for conformance at any level.

**Arcs.** Neither the stylesheet's `d` transition nor this companion turns
one arc into another correctly: the arc's ends move along chords, off
their circle, and engines disagree on what lies between two flags. So a
server SHOULD NOT put `hp-anim` on a chart whose marks' arcs change
between frames (§3.5.1). Such a chart changes at once.

#### 6.8.5 Reduced motion and view transitions

With `prefers-reduced-motion: reduce` the client never slides or tweens, and
the stylesheet's transitions are already off. When a swap runs as a view
transition the client does not animate: the browser cross-fades snapshots,
and a slide underneath would show twice. A task runs as a view transition
when `task.swapSpec.transition ?? mainSwap.transition ?? ctx.transition` is
true, the same precedence htmx uses, so `transition:false` on a swap turns
the slide back on even with `htmx.config.transitions` set.

#### 6.8.6 Hover and keyboard carry-over

After every swap the client re-applies the active state to the new frame,
without announcing it:

- A pointer stays where it is; the active point is recomputed from the new
  metadata, so the tooltip updates in place instead of flickering.
- A keyboard point stays on the row with the same key `k`, and the same
  `ky` where rows have one (nearest the old
  index when several rows share it; by `t` when rows have no `k`); when that
  row has left the window, it keeps its index, clamped. A chart that a
  non-morph swap replaced is found again by id and keeps focus.
- An unfinished keyboard brush keeps its anchor by key, and its rectangle
  is redrawn; it is cancelled when the anchor's row is gone. An unfinished
  pointer brush is re-projected (§6.6).

#### 6.8.7 Tables

For each `table.hp-table` inside the swap target:

- **Follow.** Before the swap the client notes, for the table's nearest
  scrollable ancestor up to and including the swap target (computed
  `overflow-y` of `auto` or `scroll`, content taller than the box; the
  table itself counts), whether it is scrolled to its end (within 2 px).
  When no such ancestor has content taller than its box yet, the nearest
  with `overflow-y` `auto` or `scroll` counts, and is at its end: the
  reader sees every row, and must keep seeing the newest once the table
  outgrows the box.
  After the swap it scrolls those back to the end. A reader at the end keeps
  seeing the newest rows in every browser, whatever its scroll-anchoring
  behaviour; a reader elsewhere keeps their rows, which stable row ids
  (§4.1) make possible. When the swap's own `scroll:` or `show:` modifier is
  set, the author has said where to scroll, and follow does nothing for that
  task.
- **Keep open.** During the morph the client keeps the current `open` state
  of every `<details>` that contains an `hp-table`: the server's frame does
  not know whether the reader expanded it. Pages no longer need a global
  `morphIgnore` for `open`. This also ignores an `open` change the server
  sends on purpose (a reset view); `hx-config="plot.keepOpen:false"` on the
  requesting element lets such a response through.

#### 6.8.8 Elements the client owns

`circle.hp-focus`, `path.hp-focus`, `path.hp-halo`, `rect.hp-brush`, inline
styles and running animations on chart elements, and the display attributes the client writes on
`line.hp-crosshair` and `rect.hp-band-hl` (`visibility`, `x1`, `x2`, `x`,
`y`, `width`, `height`) are the client's. A morph removes or resets them
(the server's frame has only its own values), and the client re-applies
what the current state needs after the swap. The client keeps no state of
its own in server-rendered attributes: everything it needs survives in
memory, keyed by chart id. (The one server attribute it writes, a root
`tabindex` of `-1` while CSS hides every point, §6.5, it works out again
after every swap.) The attribute `data-hp-active` (§6.5) is the client's
in the same way, though it sits on a server-rendered mark: a server MUST
NOT write it (§3.3), and the client derives it from the active point
alone: it removes it from the element it marked when the point moves or
hides (and, when the mark moves, from any other element that carries
it), and sets it again after every swap (a morph removes it, the
server's frame not having it).

A swap can also bring back a copy of the page taken earlier (htmx's
`hx-history-cache` extension restores one on Back). The client keeps what
it owns out of such copies where it can: `div.hp-tip`, the status region,
`circle.hp-focus`, `path.hp-focus`, `path.hp-halo`, `rect.hp-brush`,
`data-hp-active` and inline styles on chart elements are left out, and a `tabindex` it set to `-1` reads `0`
again, while
`hx-history-cache` saves the page (its
`htmx:history:cache:before:save` and `…:after:save` events; what the live
page still shows, such as `data-hp-active`, is put back after the save).
After every
swap it also removes any `div.hp-tip` or status region it does not track
and hides any crosshair, band highlight or ring outside the active chart,
which covers copies taken any other way.

### 6.9 Events

| Event | Target | Bubbles | `detail` | When |
|---|---|---|---|---|
| `htmx:plot:resize` | the `hx-plot:autosize` element | no | `{width, height}` in CSS px (content box) | its width changed by at least 8 px (or, for `both`, its height did), after 150 ms without further change |
| `htmx:plot:select` | the `svg.hp` | yes | `{chart, x, series, index, ctrlKey, metaKey, shiftKey, altKey}`, `y` when the selected row has a `ky`, and `key` when the selected point has a key (a row's `p`, or an entry's point key) | §6.6 |
| `htmx:plot:brush` | the `svg.hp` | yes | `{chart, x0, x1}` | §6.6 |

The names follow the convention of htmx 4's own extensions
(`htmx:sse:after:message`, `htmx:head:after:merge`). In htmx mode the client
dispatches them through the extension API's `triggerHtmxEvent`, so htmx
applies `htmx.config.metaCharacter` to the name (with metaCharacter `-`,
`htmx:plot:select` is dispatched as `htmx-plot-select`), logs them with
`logAll`, and calls other extensions' `htmx_plot_select` hooks. They are
cancelable, as all htmx events are; cancelling one has no effect. In
standalone mode the client dispatches a `CustomEvent` with the same name.

Authors use them in `hx-trigger` (`hx-trigger="every 10s,
htmx:plot:resize"`, with the metaCharacter spelling when one is set), in
`hx-on::plot:select="…"` (htmx's shorthand for `hx-on:htmx:plot:select`),
or in their own listeners. htmx 4.0.2 compiles `hx-on` code with
`new Function`, so `hx-on` does not run under the `script-src 'self'`
policy of §7; pages under such a policy use `hx-trigger` or an
`addEventListener` call in a script file. Later lifecycle events, if any,
will follow the same pattern (`htmx:plot:before:slide`).

### 6.10 Without htmx

Without htmx the client still provides every Level 1 behaviour (§6.5) on
any page that contains charts inline, still dispatches `htmx:plot:resize`,
`htmx:plot:select` and `htmx:plot:brush` as plain `CustomEvent`s, and reads
`hx-plot:*` attributes with the default spellings (`hx-plot:` and
`data-hx-plot:`). Configuration is the defaults of §6.3. There are no swaps,
so §6.7 and §6.8 do not apply. Nothing tells the client about content that
page script or another library adds later, so it watches the document for
added `hx-plot:autosize` elements (the reference client uses a
`MutationObserver`). A standalone SVG file has no page around it;
the client does not run inside SVG documents in spec 1, and such files rely
on the native fallback (§3.7).

## 7. Security considerations

- **Injection.** Series names, categories and labels are often
  user-controlled. §3.5 and §3.6 keep them text in every channel. The
  client inserts all text with `textContent` and builds no markup from
  data.
- **CSP.** Charts carry no inline styles, scripts or handlers, and the client
  sets styles only through the CSSOM and the Web Animations API, so pages
  can use `style-src 'self'` and `script-src 'self'` (the client never
  evaluates code; gestures need no `hx-vals="js:…"`). Under such a
  policy `hx-on` handlers do not run: htmx compiles them with
  `new Function` (§6.9).
- **Parameters are input.** `hp-*` values arrive from the browser and can be
  anything. Servers MUST validate them like any parameter (§4.6, §5), and
  escape them if they echo them. A value that parses can still be absurd:
  a brush from year 1 to year 9999 is a valid pair of time values. Bound a
  range by the data the chart can show before it drives a query or date
  arithmetic, and ignore it otherwise (§5.3).
- **No exfiltration.** Charts reference nothing outside themselves (§3.6),
  and the extension makes no network requests of its own (§4.5).

## 8. Accessibility considerations

- Every chart has an accessible name and description and takes keyboard
  focus. With the client, a keyboard user reads it point by point through a
  status region (§6.5).
- What the page's CSS hides is never hovered, announced or selected
  (§6.5): a filter that hides points or series with `display: none` or
  `visibility: hidden` hides them from the keyboard and the status region
  too. A chart whose points are all hidden is also taken out of the tab
  order (`tabindex="-1"`) until one shows again (§6.5). (The reference
  client did not do this at first: it read and announced hidden points.)
- The table (§3.8) is the equivalent for screen readers, for exact values,
  and for line charts without script. It must stay in sync with the chart:
  stable row ids, follow and keep-open (§4.1, §6.8.7) keep a live table
  usable.
- Which inputs reach which gesture:

  | Input | Read values | Select | Brush |
  |---|---|---|---|
  | mouse, pen | hover | click | drag |
  | keyboard | Arrow, Home, End; in a grid (§3.5) all four arrows, and Ctrl+Home/End | Enter | Shift+Arrow, Shift+Home/End, then Enter; no in mode `el` |
  | touch | tap, sideways scrub (a chart of row bands: tap a row; a vertical swipe scrolls the page) | second tap on the active point | no |
  | screen reader in browse mode (NVDA, JAWS) | the table; the chart's keys only after switching to focus mode | its click (`detail` 0) selects the active keyboard point, if any | no |
  | mobile screen reader (VoiceOver, TalkBack) | the table | no | no |

  Touch users cannot brush, and mobile screen-reader users cannot select or
  brush, in spec 1. Pages SHOULD therefore offer the plain HTML equivalents
  of §5.5 for every gesture they rely on; the chart remains `role="img"`.
- Motion respects `prefers-reduced-motion` (§6.8.5).
- The two sides of a diverging bar chart, and the direction of a change in
  a dumbbell or slope chart, are told by place, shape and words, never by
  colour alone (§3.3).
- Charts degrade to monochrome without a stylesheet (§3.4), and the
  reference stylesheet handles forced colours.
- With a keyboard, `line.hp-crosshair`, `rect.hp-band-hl` and
  `rect.hp-brush` are the chart's focus state. The reference stylesheet
  gives each a 1.5 px edge (`vector-effect: non-scaling-stroke`) in
  `--hp-text-muted`, at least 3:1 against the surface even when
  antialiased (WCAG 1.4.11); a replacement stylesheet SHOULD keep them at
  3:1. In mode `xy` the focus state is `circle.hp-focus`, in the text
  ink; over cells (§3.3), whose darkest steps it barely contrasts with,
  the reference stylesheet edges it with a 1 px halo in the surface
  colour (`Canvas` under forced colours). In mode `el` it is the outline
  of the active target (§6.5): a 2 px line in the text ink over a 4 px
  halo in the surface colour, which keeps 3:1 against the surface and
  against every slot's colour.
- A name drawn on a tile (§3.5.1) needs 4.5:1 against the tile, not only
  against the surface (WCAG 1.4.3), whatever the slot. The reference
  stylesheet washes tiles at 30% and draws their names in the text ink,
  as the muted ink falls below 4.5:1 there. A value printed in a cell needs
  4.5:1 against its step, whatever the step, which one ink cannot give
  over a whole ramp: the reference has an ink per step (§3.4). Under
  forced colours it keeps both the ramp and these inks.
- A heatmap's colours only give the overview: every value is in the
  titles, the status region and the table, and a cell without data is told
  by its shape, whose lines need 3:1 against the surface (§3.5.1).
- The tints of ranges (§3.3) are too close to each other to tell apart, and
  no colour says which one a value is in: the words in the value and the
  table do. The reference stylesheet keeps the line at a range's end at 3:1
  and a target at 4.5:1 against every tint, in both schemes; under forced
  colours both are `CanvasText`.
- A small target of mode `el`, such as a thin slice, a small tile or a cell
  in one of many columns, is hard to hit, and
  one that touches its neighbours gains nothing from the nearest anchor.
  The keyboard and the table reach every row, and pages SHOULD offer the
  plain HTML equivalents of §5.5 for a select (WCAG 2.5.8).
- The client's own words are configurable (`strings`, §6.3) for pages that
  are not in English.

## 9. Names, versions and changes from pre-spec output

### 9.1 Names

| Thing | Name |
|---|---|
| npm package | `htmx-ext-plot` |
| script | `hx-plot.js` (optional `hx-plot.min.js`; companions `hx-plot-brush.js`, `hx-plot-tween.js`, `hx-plot-marks.js`); stylesheet `hx-plot.css` |
| registered extension | `plot` |
| attributes | `hx-plot:autosize`, `hx-plot:brush` |
| config | `htmx.config.plot`; per request, `hx-config` key `plot` |
| events | `htmx:plot:resize`, `htmx:plot:select`, `htmx:plot:brush` |
| request parameters | `hp-w`, `hp-h`, `hp-chart`, `hp-x`, `hp-y`, `hp-series`, `hp-key`, `hp-x0`, `hp-x1`; every `hp-` name is reserved |
| markup | classes `hp` and `hp-*` (including `hp-xa`), attributes `data-hp` and `data-hp-*`, ids `{id}-*`; all reserved |
| global | `globalThis.hyperplot` |

The rule behind the two prefixes: **authors write `plot`** (attributes,
event names, config), **servers read and write `hp`** (markup and request
parameters).

### 9.2 Pre-spec (v0) output

Output from before this spec (`data-hp=""`) has no geometry, row keys or
table ids; clients give it Level 1 behaviour. v0 of the client used the
names `hyperplot` (registration), `data-hp-autosize` (attribute) and
`hp:resize` (event). They were never published, and spec 1 replaces them
with no aliases.

## Appendix A: FNV-1a keys

The 32-bit FNV-1a hash of the UTF-8 bytes of a string, as 8 lowercase hex
digits. A string holding lone surrogates, which have no UTF-8 encoding, is
hashed with each replaced by U+FFFD (§3.5):

```
h = 0x811c9dc5
for each byte c: h = (h XOR c) × 0x01000193  (mod 2^32)
```

`p50` → `2e119f3a`, `p50#1` → `4e3e42de`, `Q1` → `9bfcdfb7`,
`2026-03-03T14:00:00Z` → `f9457bc2`. `Q1149599` and `Q1312382` both hash to
`e0864ec2`; in one key set the second becomes `Q1312382#1` → `eb6f4726`
(§4.1). A row with `k` `Compute` and `ky` `Cloud` (§3.5) is keyed by the
two with U+001F between them, `Compute\u001fCloud` → `93dd26dc`.

## Appendix B: an exchange, and helpers in Python

A poll of a Level 2 chart, then an unchanged poll:

```http
GET /charts/latency?hp-w=800 HTTP/1.1
HX-Request: true
HX-PTag: "hp-1a2b3c4d5e6f7a8b"

HTTP/1.1 200 OK
Content-Type: text/html; charset=utf-8
HX-PTag: "hp-9f8e7d6c5b4a3921"
Vary: HX-Request, HX-Request-Type

<svg xmlns="http://www.w3.org/2000/svg" id="lt" class="hp hp-anim" … data-hp="1"
     data-hp-plot="24 8 788 298" data-hp-x="time 1772546400000 1772547600000"
     data-hp-y="linear 40 46" …>…</svg>
<details><summary>View as table</summary><table class="hp-table" id="lt-table">…</table></details>

GET /charts/latency?hp-w=800 HTTP/1.1
HX-Request: true
HX-PTag: "hp-9f8e7d6c5b4a3921"

HTTP/1.1 304 Not Modified
HX-PTag: "hp-9f8e7d6c5b4a3921"
```

The same chart over server-sent events (one message per frame):

```
retry: 2000
data: <svg xmlns="http://www.w3.org/2000/svg" id="lt" class="hp hp-anim" … data-hp="1" …>
data: …</svg>
data: <details><summary>View as table</summary><table class="hp-table" id="lt-table">…</table></details>

```

The value forms, the escaping, the parsing and the parts join in Python
(standard library only, Python 3.8+; `number` agrees with JavaScript's
`String(v)` and Go's `encoding/json`, and `xml_text`/`xml_attr` reproduce
the reference bytes of the `escaping` fixture):

```python
import json
import math
import re
from datetime import datetime, timedelta, timezone
from decimal import Decimal


def number(v: float) -> str:
    """A finite float written like ECMAScript's Number.prototype.toString."""
    if not math.isfinite(v):
        raise ValueError(v)
    if v == 0:
        return '0'
    sign = '-' if v < 0 else ''
    t = Decimal(repr(abs(v))).normalize().as_tuple()  # shortest round-trip digits
    d = ''.join(map(str, t.digits))
    k, n = len(d), len(d) + t.exponent  # the value is 0.d × 10**n
    if k <= n <= 21:
        return sign + d + '0' * (n - k)
    if 0 < n <= 21:
        return sign + d[:n] + '.' + d[n:]
    if -6 < n <= 0:
        return sign + '0.' + '0' * -n + d
    e = n - 1
    return sign + d[0] + ('.' + d[1:] if k > 1 else '') + 'e' + ('+' if e > 0 else '-') + str(abs(e))


def time_value(t: datetime) -> str:
    """RFC 3339 in UTC; a fraction only when non-zero, without trailing zeros."""
    if t.utcoffset() is None:
        raise ValueError('naive datetime: attach its time zone first')
    t = t.astimezone(timezone.utc)
    # Not strftime('%Y'), which writes year 1 as '1' on some platforms.
    s = '%04d-%02d-%02dT%02d:%02d:%02d' % (t.year, t.month, t.day, t.hour, t.minute, t.second)
    if t.microsecond:
        s += ('.%06d' % t.microsecond).rstrip('0')
    return s + 'Z'


_EPOCH = datetime(1970, 1, 1, tzinfo=timezone.utc)


def epoch_ms(t: datetime) -> str:
    """Milliseconds since the epoch, from integer microseconds."""
    if t.utcoffset() is None:
        raise ValueError('naive datetime: attach its time zone first')
    d = t - _EPOCH
    return number(((d.days * 86400 + d.seconds) * 1_000_000 + d.microseconds) / 1000)


_TIME = re.compile(r'([0-9]{4})-([0-9]{2})-([0-9]{2})[Tt]([0-9]{2}):([0-9]{2})'
                   r'(?::([0-9]{2})(?:\.([0-9]+))?)?([Zz]|[+-][0-9]{2}:[0-9]{2})?')


def parse_time_value(s: str, tz=timezone.utc) -> datetime:
    """An RFC 3339 date-time (any offset, any number of fraction digits) or the
    HTML datetime-local form (no offset, seconds optional), which is read in
    tz. Returns an aware UTC datetime; digits past microseconds are dropped.
    Works on Python 3.8+ (fromisoformat rejects 'Z' before 3.11)."""
    m = _TIME.fullmatch(s)
    if not m or (m[8] and not m[6]):  # an offset needs seconds (RFC 3339)
        raise ValueError(s)
    y, mo, d, h, mi, sec, frac, off = m.groups()
    t = datetime(int(y), int(mo), int(d), int(h), int(mi), int(sec or 0), int((frac or '0')[:6].ljust(6, '0')))
    if off is None:
        t = t.replace(tzinfo=tz)
    elif off in 'Zz':
        t = t.replace(tzinfo=timezone.utc)
    else:
        if int(off[4:6]) > 59:  # RFC 3339: offset minutes run to 59
            raise ValueError(s)
        sign = 1 if off[0] == '+' else -1
        t = t.replace(tzinfo=timezone(sign * timedelta(hours=int(off[1:3]), minutes=int(off[4:6]))))
    try:
        return t.astimezone(timezone.utc)
    except OverflowError:  # outside years 1 to 9999 once moved to UTC
        raise ValueError(s) from None


_NUMBER = re.compile(r'-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?')


def parse_number(s: str) -> float:
    """A finite JSON number. float() alone also takes 'inf', 'nan', '1_0'
    and surrounding whitespace."""
    if not _NUMBER.fullmatch(s):
        raise ValueError(s)
    v = float(s)
    if not math.isfinite(v):  # 1e999
        raise ValueError(s)
    return v


def _xml_chars(s: str) -> str:
    """Drop what XML 1.0 cannot carry: C0 controls other than TAB, LF and CR,
    lone surrogates, U+FFFE and U+FFFF. (Decode bytes with errors='replace'
    first, so invalid UTF-8 becomes U+FFFD.)"""
    return ''.join(c for c in s if (o := ord(c)) in (9, 10, 13) or 0x20 <= o <= 0xD7FF
                   or 0xE000 <= o <= 0xFFFD or o >= 0x10000)


def xml_text(s: str) -> str:
    """Element text. HTML escapers (Django's escape, Jinja's autoescape) do
    not drop control characters, so they are not enough."""
    s = _xml_chars(s).replace('&', '&amp;').replace('<', '&lt;').replace('>', '&gt;')
    return s.replace('\r', '&#13;')


def xml_attr(s: str) -> str:
    """A double-quoted attribute value."""
    return xml_text(s).replace('"', '&quot;').replace('\t', '&#9;').replace('\n', '&#10;')


def wire_text(s: str) -> str:
    """s with each lone surrogate replaced by U+FFFD (§3.5). Python strings
    can hold them (json.loads of an escaped surrogate, or bytes decoded with
    errors='surrogateescape'), and str.encode() raises on them. Apply it to
    every string you hash into a key; tips_json applies it itself."""
    return ''.join(chr(0xFFFD) if 0xD800 <= ord(c) <= 0xDFFF else c for c in s)


def tips_json(payload: dict) -> str:
    """The hp-tips text: compact JSON with <, > and & escaped (plus U+FFFE/F),
    and lone surrogates replaced by U+FFFD."""
    s = wire_text(json.dumps(payload, ensure_ascii=False, separators=(',', ':'), allow_nan=False))
    for c in '<>&' + chr(0xFFFE) + chr(0xFFFF):
        s = s.replace(c, '\\u%04x' % ord(c))
    return s


def sse_message(fragment: str) -> str:
    """One unnamed SSE message: a data: line per line of the fragment, split
    on CRLF, CR and LF as hx-sse splits them."""
    return ''.join('data: ' + line + '\n' for line in re.split(r'\r\n|\r|\n', fragment)) + '\n'


def join_parts(parts) -> str:
    """A value with parts (§3.5) from (label, value) pairs in the mark's
    order: '{label} {value}', or the value alone for the unlabelled main
    part (label ''), joined by '; '. A part whose value is None is left
    out; when every part is, the value is the missing form, an en dash."""
    out = [v if not label else label + ' ' + v for label, v in parts if v is not None]
    return '; '.join(out) if out else chr(0x2013)


def reading(row: dict) -> str:
    """What a client announces for a metadata row, and the <title> of its
    target in mode el (§3.7): 't: name value, name value'."""
    out = []
    for _, name, value, *_ in row['v']:
        value = 'no data' if value == chr(0x2013) else value
        out.append(' '.join(s for s in (name, value) if s))
    return ': '.join(s for s in (row['t'], ', '.join(s for s in out if s)) if s)
```

Python's `str(2.0)` is `"2.0"` and `datetime.isoformat()` writes
`+00:00` and six fraction digits; neither is the wire form, so use `number`
and `time_value` for every `k`, `data-hp-*` value and parameter. Python
strings can also hold lone surrogates, which neither UTF-8 nor XML can carry:
`xml_text` and `xml_attr` drop them, `tips_json` replaces them with U+FFFD,
and a key's input needs `wire_text` before it is encoded and hashed.

`join_parts` gives a payload value from its parts, and a checker gives the
same value from a table's part cells (§3.8), reading a cell in the missing
form as `None`: `join_parts([('Change', '+12'), ('Total', '140')])` is
`"Change +12; Total 140"`, `join_parts([('', '58'), ('Change', None)])` is
`"58"`, and with every value `None` it is `"–"`. `reading` of a pie's row
`{"t": "Search", "k": "Search", "v": [[1, "Visits", "50; Share 50%"]]}` is
`"Search: Visits 50; Share 50%"`.

## Appendix C: class names (informative)

The classes of the reference server's output. The reference stylesheet
(`hx-plot.css`) styles many of them, so a server that serves that
stylesheet should use them for the same things. Those marked † are also
read by the client (§3.3, §6.8.3). The reference server does not rename
or remove any class listed in this appendix within spec version 1, so
pages may style them.

| Class | Element | What |
|---|---|---|
| `hp` † | `svg` | every chart |
| `hp-anim` † | `svg` | animated updates (§6.8) |
| `hp-s1` … `hp-s8` † | series groups, keys, end dots | the series colour |
| *(author classes)* | the root `svg`; series groups, legend keys, end dots, tooltip keys; vertical rules, shaded ranges and shapes (`line.hp-rule-x`, `path.hp-span`, `path.hp-shape`); single points (`circle.hp-dot`, `path.hp-dot`) and their labels (`text.hp-dot-label`) | a page's own chart, series, annotation and point styles (§3.2, §3.3, §3.4); never `hp` or `hp-*` |
| `hp-legend`, `hp-legend-item`, `hp-legend-label`, `hp-key` | `g`, `g`, `text`, `rect` | the legend and its colour keys (a symbol's key is a `path`, §3.3) |
| `hp-grid` | `g` of `line` | gridlines |
| `hp-axis`, `hp-axis-x` †, `hp-axis-y` | `g` | axes |
| `hp-tick` † | `text` | tick labels |
| `hp-baseline` | `line` in `hp-axis-x` | the x axis line; in a horizontal chart a vertical line, at zero under bars |
| `hp-axis-label`, `hp-ylabel` | `text` | axis titles |
| `hp-marks` † | `g` | the clipped data group; with `hp-above`, a second one for series over the axes and rules (§3.3) |
| `hp-series` † | `g` | one series |
| `hp-line`, `hp-area`, `hp-bar`, `hp-dot` | `path`, `path`, `path`, `circle` | data marks; a dot drawn as a symbol is a `path.hp-dot` (§3.3) |
| `hp-bin` | `path` (with `hp-bar`) | a bar over an interval of a time or linear axis: a histogram, time-bucketed counts (§4.2) |
| `hp-bubble` | `circle` (with `hp-dot`) | a dot drawn with a size, a bubble: its area shows the size; hovered by its centre like any dot (§3.7) |
| `hp-up`, `hp-down`, `hp-total` | bar-like `path` (with `hp-bar` or `hp-candle`), and the legend keys (`rect.hp-key`) that show them | direction without hue: an increase drawn hollow, a decrease filled, a total in neutral ink (waterfall steps; candles use `hp-up` and `hp-down`) |
| `hp-link` | `path` | a connector between marks (a waterfall's step links, a dumbbell chart's lines) |
| `hp-box`, `hp-median`, `hp-outlier` | `path`, `path`, `circle` | a box plot: the box with its whiskers and caps, the median line, an outlier |
| `hp-candle` | `path` (with `hp-up` or `hp-down`) | a candlestick: its wick and body in one path |
| `hp-cell` | `path` | a cell of a grid of binned positions (§3.3), or of a heatmap, a target of mode `el` (§3.5.1), outlined in the surface colour |
| `hp-nodata` | `path` (with `hp-cell`), `path.hp-key` | a heatmap's cell without data, and its legend key: an unfilled outline with a slash, in the muted ink (§3.5.1) |
| `hp-cell-label` | `text` (with `hp-label` and `hp-q{N}`) | a value printed in a cell, in the ink of its step (§3.4) |
| `hp-slice` | `path` | a slice of a pie, a target of mode `el` (§3.5.1), outlined in the surface colour |
| `hp-hit` | `path` | a target of mode `el` that is not drawn: the row band of a category or a stage, the wedge of a radar's spoke, a gauge's ring (§3.5.1) |
| `hp-radar`, `hp-spoke` | `path`, `line` | a radar's outline of one series, and a spoke, in `hp-grid` (§3.5.1) |
| `hp-units` | `path` | the icons of one series in one row of a unit chart (§3.5.1) |
| `hp-funnel` | `path` (with `hp-bar`) | the bar of a funnel's stage (§3.5.1) |
| `hp-bullet` | `path` (with `hp-bar`) | the bar of a bullet chart, thinner than its ranges (§3.3) |
| `hp-target` | `path`, and its legend key (`rect.hp-key`) | the target of a bullet or a gauge, in the text colour (§3.3) |
| `hp-ranges` | `g` | the ranges behind a bullet chart's bars; decoration (§3.3) |
| `hp-range`, `hp-range1` … `hp-range5` | `path`, and the legend keys (`rect.hp-key`) | a range of a bullet or a gauge, from the start of the scale: tints of the text colour, the first the darkest (§3.3) |
| `hp-range-edge` | `path` | a line at the end of each range |
| `hp-gauge-track`, `hp-gauge-value` | `path`, `path` | a gauge's ring where no range covers it, and the arc of its value (§3.5.1) |
| `hp-gauge-label` | `text` (with `hp-label`) | a gauge's value, and the name of its range, inside the arc |
| `hp-slice-label`, `hp-leader` | `text` (with `hp-label`), `path` | a slice's label beside the pie, and the line that leads to it from the slice where labels stand in columns; `hp-leader` also from the end of a line to a label that moved |
| `hp-tile` | `path` | a leaf of a treemap, a target of mode `el` (§3.5.1): a wash of the slot's colour, outlined in the surface colour |
| `hp-group` | `path` | the border of a group of a treemap, in the surface colour, over its tiles |
| `hp-tile-label`, `hp-group-label` | `text` (with `hp-label`) | a tile's name, and a group's (semibold) at the top left of its tiles |
| `hp-neutral` † | `g.hp-series`, `rect.hp-key` (with `hp-s{N}`), tooltip keys | the rest, a pie's Other, or the middle level of a diverging bar chart: neutral ink in place of the slot's colour (§3.3) |
| `hp-q1` … `hp-q7` | `path.hp-cell`, `rect.hp-key`, `text.hp-cell-label` | the ramp's seven steps, from near the surface to far from it: a cell's step, its legend key, and the ink of a value printed on it (§3.4) |
| `hp-ohlc` | `path` (with `hp-candle`) | a candle too narrow to read hollow from filled, drawn as an OHLC bar: the wick, an open tick left and a close tick right |
| `hp-rules`, `hp-rule`, `hp-rule-label` | `g`, `line`, `text` | reference lines; `hp-rule` and `hp-rule-label` also on vertical rules and the labels of annotations |
| `hp-annot` | `g` | annotations: shapes, vertical rules and shaded ranges, clipped, under the marks (§3.3) |
| `hp-overlay` | `g` | shapes over the data, clipped, straight after the marks (§3.3) |
| `hp-above` | `g` (with `hp-marks`) | series drawn over the axes and rules, clipped, straight before `g.hp-labels` (§3.3) |
| `hp-rule-x` | `line` (with `hp-rule` and `hp-xa`) | a vertical rule at an x value (across the plot, and without `hp-xa`, in a horizontal chart) |
| `hp-span` | `path` (with `hp-xa` for an x range) | a shaded range: an x range, or a y range across the plot |
| `hp-shape` | `path` (with `hp-xa`) | a shape: lines, arcs, circles and rectangles in data units, under the data or, in `g.hp-overlay`, over it (a rink's markings, a court's lines); decoration, never hovered or focused |
| `hp-shape-fill` | `path` (with `hp-shape`) | a filled shape: a faint wash instead of an outline |
| `hp-labels` † | `g` | text over the plot |
| `hp-label`, `hp-direct` †, `hp-dot-label` † | `text` | labels: every label, a series label at its end, a dot's label |
| `hp-end-label` | `text` (with `hp-label`) | a line's name and value beside its first and last points, as in a slope chart (§3.3) |
| `hp-end` † | `circle` | the newest point of a line |
| `hp-empty` † | `text` | the "No data" message of a chart with no data, which a server MAY leave out (§3.3) |
| `hp-band-hl` † | `rect` | the band highlight |
| `hp-hover`, `hp-crosshair` †, `hp-tips` † | `g`, `line`, `metadata` | hover machinery |
| `hp-focus`, `hp-halo`, `hp-brush` | `circle` or `path`, `path`, `rect` | written by the client only: the ring or outline of the active point, the halo under an outline, the brush |
| `hp-xa` † | any | an extra x-anchored element (§6.8.3): a vertical rule, an x range, their labels, a shape |
| `hp-title`, `hp-bg` | `text`, `rect` | a visible title; a standalone file's background |
| `hp-tip`, `hp-tip-t`, `hp-tip-row`, `hp-tip-v`, `hp-tip-n` | `div`, `div`, `div`, `b`, `span` | the tooltip (written by the client) |
| `hp-live` | `div` | the status region (written by the client) |
| `hp-table`, `hp-sr` | `table`, `span` | the table equivalent; text for screen readers only |
| `hp-spark` | `svg` | a sparkline: a small decorative line with an `aria-label`, not a chart (it is not `svg.hp`, so clients and validators leave it alone); its line and end dot use `hp-s1`, `hp-line`, `hp-area` and `hp-end` |
