"""render.py: draw hx-plot charts as SVG, and their data tables, in Python.

This is the part of a server that the wire spec (spec/spec.md) is about. It
draws lines, areas, bars, bullets, dots, waterfalls, box plots, candles,
dumbbells, diverging bars and binned cells, horizontal rules, and vertical rules, shaded ranges and shapes
(RuleX, SpanX, SpanY, Shape), on a time, linear, log or band (category) x
axis and a linear or log y axis:

- lines and areas are hovered by x (mode "x", spec §3.5), and on a time
  axis they can slide as their window moves (spec §4.4); a line may have a
  dot on every point (Mark.points) and, over categories, its name and value
  at both ends (Mark.end_labels): over two categories the two make a slope
  chart, whose lines rise and fall between named ends;
- bars take a band axis, grouped or stacked (mode "band");
- bullets (Bullet, Go's Bullet) take a band axis too: a thin bar per
  category on its qualitative ranges, g.hp-ranges under the marks, with a
  line across it at its target (path.hp-target, id {chart}-t-…, spec
  §4.1). Their values are in parts, only those that the mark has ("270 K;
  Target 250 K; Range Good"), and their legend, which wraps, says which
  shade is which range. A chart holds one, with annotations only;
  render_ranges.py checks and draws them;
- a waterfall takes a band axis too (mode "band"), alone but for rules:
  floating bars of a running total, whose values are in parts (spec §3.5:
  "Change +30; Total 130"), with one table column per part (§3.8);
- box plots take a band axis (mode "band"), side by side and only with
  other boxes and rules: R-7 quartiles and Tukey's fences from samples
  (summarize), or precomputed summaries, their values in parts
  ("Low 1; Q1 3.25; Median 5.5; Q3 7.75; High 9; Outliers 1 (40); n 10"),
  with a colgroup of part columns per series in the table;
- dumbbells (kind 'dumbbell', Go's Dumbbell) take a band axis (mode
  "band"), two or more over the same categories: a dot per series, in a
  shape of its own, with the id {chart}-d-{seriesKey}-{catKey}, and a line
  from the lowest to the highest ({chart}-l-{catKey}). The second of two
  has its change from the first in parts ("58%; Change +12%");
- diverging bars (kind 'diverging', Go's Diverging) take one too: the
  levels of an answer, stacked outward on either side of a center line,
  with the neutral level across it, on a value axis labelled with
  magnitudes. render_comparisons.py places them, the dots of dumbbells
  and the labels at the ends of lines, and describes their charts;
- a candlestick series takes a time, linear or band axis, one per chart,
  alone but for lines (a moving average) and rules: a wick from low to
  high and a body from open to close, hollow when it closes at or above
  its open and filled below it (direction never depends on hue), or OHLC
  bars when the bodies would be under 5 px; it is hovered by x (mode
  "x") on a time or linear axis, by band on categories, and its values
  are in parts ("Open 10; High 12; Low 9.5; Close 11.5; Change +1.5").
  As in Go, an automatic time or linear x domain is widened by half the
  smallest gap between drawn candles (candle_pad), so that the first and
  last bodies are whole, and its legend entry is its encoding, a hollow
  "Up" key and a filled "Down" key, rather than its name;
- a chart of only dots is a scatter plot (mode "xy");
- a dot may be drawn as a symbol in place of its circle (Mark.symbol for
  the series, Mark.symbols for a point; SYMBOLS), a path.hp-dot whose d
  opens at the point and which names its symbol in data-hp-symbol (spec
  §3.3), so that shape can tell groups apart as well as colour does;
- dots with sizes (Mark.size) are bubbles, circle.hp-dot.hp-bubble on the
  chart's one bubble scale (Chart.bubble: the radius grows with the
  square root of the size, clamped to a quarter of the plot's shorter
  side), their values in parts ("40; Requests 5000") and, in the point
  table, two part columns (Y and the size); a missing or negative size is
  a point not plotted. An automatic time domain is padded so the largest
  bubble fits; an automatic linear x or y domain keeps its whole steps
  when every bubble fits inside them, and is otherwise extended just
  enough, never across zero and not rounded again, its ticks on the
  first layout's step, thinned where they would crowd (bubble_fit,
  thin_steps, plan);
  sizes never change the mode;
- annotations (RuleX, SpanX, SpanY, as Go's) are not series: they are
  drawn in g.hp-annot under the marks, with ids {chart}-a-{annKey} (spec
  §4.1), their labels in g.hp-labels, and x-anchored (hp-xa) so a sliding
  window moves them; they join the automatic domains, and outside a
  fixed one they are drawn, clipped, but neither labelled nor described
  (annot_list);
- shapes (Shape, as Go's: lines, circles, arcs and rounded rectangles in
  data units, made with shape_line, shape_circle, shape_arc and
  shape_rect) are annotations on a linear x: one path.hp-shape.hp-xa per
  mark, first in g.hp-annot, with no id, key, label or row, their
  figures' bounding boxes joining the automatic domains (shape_path);
- Chart.equal_scale makes one x unit as many pixels as one y unit (a
  rink, a court), shrinking the plot along one axis and centring it
  (equal_scale), and Chart.x_no_line drops the x axis line;
- a shape with over (Go's Shape.Over) is drawn over the data instead, in
  g.hp-overlay straight after g.hp-marks (draw_overlay), so a rink's
  lines show over opaque cells;
- cells (Cells, Go's Cells, ADR 0008) are a binned heatmap on a linear x:
  an even grid of square cells, row-major from the bottom row, each a
  path.hp-cell.hp-q{N} whose ramp class N comes from the step its value
  takes among the thresholds (RAMP_CLASSES), with the id
  {chart}-c-{seriesKey}-{cellKey}, the key its centre's (check_cells).
  A chart holds one, beside dots and annotations only; it is hovered in
  mode xy at the cells' centres, with slot 0, and a cell's table row
  shares its key. The legend shows its steps' ramp keys in place of its
  series entry, even when it is the only series. bin_xy, ratio and
  nice_thresholds bin positions for it, as Go's BinXY, Ratio and
  NiceThresholds;
- bins (Bins, Go's Bins) are a histogram, or counts per time bucket: one
  bar (path.hp-bar.hp-bin) per interval between evenly spaced edges on a
  time or linear x, side by side or stacked when a chart has several, in
  mode x at the intervals' centres, whose rows are headed by the interval
  ("10–20"; bin_headings). They share a chart with lines, areas, dots and
  annotations, and an automatic x domain then runs from the first edge to
  the last, not rounded. bin_edges and bin_counts make both from raw
  values, as Go's BinEdges and BinCounts;
- Chart.x_log and Chart.y_log make an axis logarithmic (Go's Axis.Log;
  x_log, y_log, data-hp-x and data-hp-y "log d0 d1", spec §4.2): equal
  ratios span equal distances. A value at or below zero has no place on
  it: it is missing, never an error, and the description counts it
  (drop_non_positive). A log y takes lines, dots, bubbles, boxes, candles
  and dumbbells; a log x takes lines, areas and dots over numbers
  (_check_log);
- Chart.horizontal (Go's Horizontal) exchanges the axes of a chart of
  bars, bullets, boxes, dots, dumbbells or diverging bars over
  categories: the categories run down the left
  and the values along the bottom. It is hovered in mode "el", row by row
  (spec §3.5.1). Everything keeps its position by role, px on the
  category's axis and y.py on the values', and Plan.at and Pen turn a
  position into x and y; render_rows.py lays it out and writes it;
- a pie or donut (Pie, Go's Pie), a funnel (Funnel), a treemap (Treemap,
  one per group), a gauge (Gauge), a heatmap over two sets of categories
  (Heatmap), a radar (Radar) and a unit chart (Units) have no axes and are
  hovered in mode "el", element by element: render() hands their charts to
  render_el.py, render_rows.py, render_treemap.py, render_ranges.py,
  render_heatmap.py, render_radar.py and render_units.py, and nothing below is about them.

A chart with no data marks is drawn as an empty mode "x" chart. render()
returns the <svg> and the <table> that goes with it (spec §3.8). Nothing in
here knows about HTTP or htmx: server.py decides what to draw, this module
only draws it, and render_fixtures.py feeds it the conformance fixtures.

render() is a pipeline with the stages of the Node example
(examples/node/render.mjs), numbered and named as there, in snake case:

1. x mappers (X_MAPPERS): time, linear, log, band (x_time, x_linear,
   x_log, x_band);
2. y mappers (Y_MAPPERS): linear and log (y_linear, y_log), over every
   point's edges and the rules;
3. the mark list (3a, mark_list: one series per data mark, with keys and
   slots; rules are kept apart, since they are not series) with one
   drawer per kind (3b, DRAWERS): line, area, bar, dot, waterfall, box,
   candle, cells, bins, bullet, dumbbell, diverging, rule;
4. the mode chooser (4a, choose_mode, spec §3.5, with what each mode
   hovers: rows_x, rows_band, points_xy) and one tips writer per mode (4b,
   TIPS_WRITERS): x, band, xy, el; a value with parts goes through parts() and
   hp_wire's join_parts;
5. table writers (TABLE_WRITERS): flat (modes x, band and el, with part
   columns for a series whose values have parts, under a colgroup per
   series when several have them) and point (charts of only dots and
   cells), spec §3.8;
6. the key-set helper of spec §4.1 (keys), which every id and row id goes
   through;
7. stacking (stack): each point's lower and upper edge in data units, a
   waterfall's running total, a box's summary (box_edges), a candle's
   prices (candle_edges), a cell's centre (cell_edges) and the levels of
   diverging bars (render_comparisons.diverging_edges).

plan() chooses the mode, then runs the x mapper, the mark list, stacking
and the y mapper, in that order; _svg() runs the drawers and the tips
writer, and render() the table writer.

The output meets spec Level 2: ids for every chart, series, bar and table
row (§4.1), the geometry attributes (§4.2) and row keys (§4.3). Every string
that comes from data goes through hp_wire's xml_text, xml_attr or tips_json
(§3.6), and every number that is compared as text goes through number,
epoch_ms or time_value (§1.1). The same Chart always gives the same bytes
(§4.4), which is what lets polls be answered with 304. Data never raises:
a missing or non-finite value, or one beyond ±1e300 (as in the Go and Node
renderers), is a gap (in a waterfall, a skipped step; in a box's samples,
ignored), and a box summary or a candle out of order is not drawn. Only a
chart that cannot be drawn (a bad id, mismatched lengths, mixed x kinds, a
category twice in one bar, bullet, waterfall, box, candle, dumbbell or
diverging series, an x value twice in a candle series, a bullet, a
waterfall, a box, a candle, bins, a dumbbell or a diverging bar beside a
data mark they cannot share with, dumbbells or diverging bars alone or over
different categories, an odd count of diverging bars without a neutral
middle, end_labels on a line that is not over categories, two candles, bins whose edges are not
even or differ from another's, too small, an annotation of
another x kind or whose labels or ends do not match its values in length,
a shape on a time or band x, equal_scale without both domains or on a
time or band x, a log axis under a mark that needs a linear one or with a
domain not above zero, a cells grid of the wrong shape, two cells marks, cells
beside a mark other than dots, or on a time or band x, a horizontal chart of
marks that are not bars, bullets, boxes, dots, dumbbells or diverging bars
over categories)
or that names an author class Go would reject (Mark.css, or an
annotation's css) raises ValueError. An annotation range that ends before
it starts, or has a missing end, is data: it is not drawn.

A mark's author classes (Mark.css, Go's Class) follow its hp-s{slot}
class onto its series group, its legend keys and its end dot (spec
§3.3), so a page's own stylesheet can colour that series; an annotation's
(RuleX.css and the others) go on each of its lines and paths, not on its
labels.
"""

from __future__ import annotations

import bisect
import copy
import math
import re
import sys
from dataclasses import dataclass, field, replace
from fractions import Fraction
from functools import partial
from datetime import datetime, timedelta, timezone, tzinfo
from typing import Callable, Iterable, NamedTuple, Optional, Sequence, Union

from hp_wire import _xml_chars, epoch_ms, join_parts, number, time_value, tips_json, wire_text, xml_attr, xml_text
from textwidth import width as text_width

FONT = "system-ui, -apple-system, 'Segoe UI', sans-serif"
DASH = chr(0x2013)  # the en dash that stands for a missing value (spec §3.5)
MINUS = chr(0x2212)  # the minus sign of a waterfall's values, as in the Go renderer
MISSING_CELL = f'<td><span aria-hidden="true">{DASH}</span><span class="hp-sr"> no data</span></td>'  # spec §3.8
MAX_SERIES = 8  # the stylesheet has eight colour slots (spec §3.3)
KINDS = ('line', 'area', 'bar', 'dot', 'waterfall', 'box', 'candle', 'dumbbell', 'diverging')
MAX_VALUE = 1e300  # as in the Go renderer: beyond it a value is missing, so spans and piles stay finite
WATERFALL_PARTS = ('Change', 'Total')  # the part labels of a waterfall step (presentation, as in Go)
UP_STROKE = 1.5  # a hollow (increase) step's stroke; it is inset by half of it
# A box's part labels (presentation, as in Go), by what its series computes:
# summaries give the five numbers, samples add the count, and Tukey's rule
# the outliers.
BOX_STATS_PARTS = ('Low', 'Q1', 'Median', 'Q3', 'High')
BOX_MINMAX_PARTS = (*BOX_STATS_PARTS, 'n')
BOX_TUKEY_PARTS = (*BOX_STATS_PARTS, 'Outliers', 'n')
BOX_STROKE = 1.5  # a box's outline and whiskers; the box is inset by half of it
TUKEY_K = 1.5  # the reach of Tukey's fences, in interquartile ranges
MAX_OUTLIER_TITLES = 50  # outliers per box with a native <title>; the rest have none
MAX_OUTLIER_VALUES = 10  # outlier values a box's reading lists before "…"
DUMBBELL_PARTS = ('', 'Change')  # the second of two dumbbells': its value, then the change from the first's
CANDLE_PARTS = ('Open', 'High', 'Low', 'Close', 'Change')  # a candle's part labels (presentation, as in Go)
BAR_MAX = 28.0  # the widest bar this renderer draws (draw_bar's cap), and so the widest candle body
CANDLE_SHARE = 0.6  # on a time or linear axis, a body's share of the smallest gap between candles
MIN_CANDLE_BODY = 5  # narrower bodies have no readable hollow: the chart's candles become OHLC bars
OHLC_TICK = 3  # an OHLC bar's open and close ticks
MAX_PX = 1e6  # pixel coordinates are clamped to ±MAX_PX, as in Go: beyond it a browser draws no better
EQUAL_TOL = 1e-9  # equal_scale leaves px per unit this close (relatively) alone: float noise, as Go's equalTol


@dataclass
class Mark:
    """One data series. kind is 'line', 'area', 'bar', 'dot', 'waterfall',
    'box', 'candle', 'dumbbell' or 'diverging'. xs are aware datetimes
    (a time axis), numbers (a linear axis) or category strings (a band
    axis); every mark in a chart uses one kind, and bars, waterfalls,
    boxes, dumbbells and diverging bars take categories, each once per
    series. ys holds one value per x. A missing or non-finite value or one
    beyond ±1e300, or a None x, is a point that is not plotted: lines and
    areas break there.

    A waterfall's ys are the change at each step (a missing one skips the
    step: the running total carries over), and it is the chart's only data
    mark (rules may join it). totals marks the steps drawn from zero to the
    running total: a value there is added first (an opening balance), and a
    missing one makes a pure subtotal.

    A box has no ys (they are not read): it draws one box-and-whisker
    summary per category, from exactly one of samples and stats. samples
    holds the observations of each category (a missing value among them is
    ignored); its quartiles are R's type 7 and, unless min_max, its
    whiskers follow Tukey's rule, with the samples beyond 1.5 interquartile
    ranges drawn as outliers. stats holds a precomputed (low, q1, median,
    q3, high) per category, or None: one with a missing field is no data,
    and one out of order is not drawn (the description counts it). Box
    marks share a chart only with each other, side by side, and with rules;
    the chart's stack does not apply.

    A candle has no ys either: open, high, low and close hold one price per
    x value, and each x value (a time, a number or a category) appears at
    most once. A candle is drawn only when its x and all four prices are
    valid and in order (low <= min(open, close), high >= max(open, close));
    otherwise it is missing, and one out of order is counted by the
    description. A chart holds one candle series, which shares it only
    with lines (a moving average) and rules; the chart's stack does not
    apply.

    Two to eight dumbbells over the same categories make a dumbbell chart
    (Go's Dumbbell): a dot per series in each category, and a line from
    the lowest to the highest. With exactly two, the second's values carry
    the change from the first's ("58; Change +12"). Values are positions,
    so the y axis need not include zero. Dots at one value, or too close to
    tell apart, stand side by side.

    Two to eight diverging marks over the same categories, from the most
    negative level to the most positive, make a diverging bar chart (Go's
    Diverging), such as the answers of a survey: the first half stacks
    below the center line and the second half above it, and the middle one
    of an odd count, which must be neutral, stands on it. ys are
    magnitudes, drawn as given; one below 0 is missing. The value axis is
    labelled with magnitudes on both sides and, unless y_domain is set,
    reaches as far on one as on the other; in y_domain, and for rules, the
    lower side is negative. Both kinds share a chart only with their own
    and with annotations; the chart's stack does not apply.

    css holds the series' author classes (spec §3.3), Go's Class: names
    separated by spaces, which a page's own stylesheet uses to style the
    series. They are written, after the hp-* classes and normalised to
    single spaces, wherever the series' hp-s{slot} is: its group, its
    legend keys (a candle's Up and Down keys both) and its end dot, but not
    its labels. Each name is ASCII letters, digits, '-' and '_', starting
    with a letter, at most 64 bytes, and neither 'hp' nor 'hp-*' in any
    letter case (spec §9.1); plan() raises ValueError for any other. Empty
    (or only spaces) means no class, and the output is the same bytes as
    without it."""
    kind: str
    name: Optional[str]  # None: an unnamed series
    xs: Sequence
    ys: Sequence[Optional[float]] = ()
    labels: Optional[Sequence[str]] = None  # dots: one label per point, '' for none
    # dots: one size per point makes them bubbles (Go's Dot.Size), drawn as
    # the dot's area on the chart's Bubble scale; a missing, non-finite or
    # negative size (or one beyond ±1e300) is a point not plotted. None:
    # ordinary dots.
    size: Optional[Sequence[Optional[float]]] = None
    # dots: the symbol every point is drawn as (Go's Dot.Symbol), one of
    # SYMBOL_NAMES; '' and 'circle' keep circles. symbols (Go's
    # Dot.Symbols) gives one per point, '' for the series' symbol and
    # 'circle' for a circle. Not with size: a bubble is a circle. A
    # dumbbell takes symbol too, where '' is the first of circle, diamond,
    # square, triangle, triangle-down and x that no other mark has: name
    # 'circle' for every mark to tell them apart by colour alone.
    symbol: str = ''
    symbols: Optional[Sequence[str]] = None
    base: Optional[Sequence[Optional[float]]] = None  # areas: the lower edge per point; None fills to zero; ignored when stacked
    totals: Optional[Sequence[bool]] = None  # waterfalls: one per step, True for a total step; None: none
    samples: Optional[Sequence[Optional[Sequence]]] = None  # boxes: the observations per category; not modified
    stats: Optional[Sequence[Optional[Sequence]]] = None  # boxes: (low, q1, median, q3, high) per category instead
    min_max: bool = False  # boxes from samples: whiskers to the extremes, no outliers
    open: Optional[Sequence[Optional[float]]] = None  # candles: the opening price per x value
    high: Optional[Sequence[Optional[float]]] = None  # candles: the highest price
    low: Optional[Sequence[Optional[float]]] = None  # candles: the lowest price
    close: Optional[Sequence[Optional[float]]] = None  # candles: the closing price
    css: str = ''  # author classes, space-separated: written after the hp-* ones (spec §3.3); see author_classes
    points: bool = False  # lines: a dot on every point, and so no end dot (Go's Line.Points)
    # lines over categories: the series' name and value beside its first
    # point and its last (Go's Line.EndLabels). Lines over two categories
    # with points and end_labels make a slope chart.
    end_labels: bool = False
    neutral: bool = False  # diverging bars: the middle level, centred on the line, in neutral ink
    # Its colour slot (1 to 8); 0 is the lowest free one, in mark order, the
    # neutral level's after all others.
    slot: int = 0


@dataclass
class Rule:
    """A horizontal reference line at y, such as a target or a threshold. It
    is an annotation, not a series: it takes no slot, no legend entry and no
    hover row, and a rule outside a fixed y domain is not drawn."""
    y: float
    label: str = ''  # drawn above the rule's right end


@dataclass
class RuleX:
    """Vertical lines across the plot, one at each x value, such as deploys
    or incidents (Go's RuleX). Like Rule it is an annotation: no slot, no
    legend entry, no hover row, no table column. xs are of the chart's x
    kind; on a band axis a rule sits at its category's band centre (a
    category not on the axis is not drawn). A missing x is not drawn. The
    values join an automatic x domain; outside a fixed one a rule is still
    drawn and the clip cuts it, but it has no label and the description
    does not list it. labels, one per value ('' for none), are drawn at
    the top of the plot where they fit. css holds author classes, as a
    Mark's, written on each line but not on the labels."""
    xs: Sequence
    labels: Optional[Sequence[str]] = None
    css: str = ''
    kind = 'rulex'  # how an error names it (not a field)


@dataclass
class SpanX:
    """Shaded x ranges, from_[i] to to[i], such as a maintenance window
    (Go's SpanX). Ends are of the chart's x kind; on a band axis a range
    covers whole bands, from_'s through to's. A range with a missing end,
    or whose end comes before its start, is not drawn (data never raises);
    one shorter than 1 px is drawn 1 px wide. Drawn ranges join an
    automatic x domain; outside a fixed one a range is drawn and the clip
    cuts it. labels, one per range ('' for none), are drawn at the top of
    the plot just inside the range's left edge when the range meets the
    domain and the label fits inside both the range and the plot. css as
    RuleX's, on each range."""
    from_: Sequence
    to: Sequence
    labels: Optional[Sequence[str]] = None
    css: str = ''
    kind = 'spanx'


@dataclass
class SpanY:
    """A shaded y range from from_ to to across the plot, such as a target
    zone (Go's SpanY). It joins an automatic y domain, as Rule does; a
    missing end, or to below from_, draws nothing. label is drawn at its
    right end, as a Rule's. css as RuleX's."""
    from_: Optional[float]
    to: Optional[float]
    label: str = ''
    css: str = ''
    kind = 'spany'


@dataclass(frozen=True)
class Figure:
    """One piece of a Shape, in data units (Go's Figure). Make one with
    shape_line, shape_circle, shape_arc or shape_rect. kind is 'line',
    'circle', 'arc' or 'rect', and values its numbers in the order those
    take them."""
    kind: str
    values: tuple


def shape_line(x0, y0, x1, y1) -> Figure:
    """A straight line from (x0, y0) to (x1, y1)."""
    return Figure('line', (x0, y0, x1, y1))


def shape_circle(cx, cy, r) -> Figure:
    """The circle of radius r (positive) around (cx, cy)."""
    return Figure('circle', (cx, cy, r))


def shape_arc(cx, cy, r, from_, to) -> Figure:
    """The arc of the circle of radius r (positive) around (cx, cy), drawn
    counter-clockwise as the chart shows it (y growing upward) from the
    angle from_ to the angle to, in degrees: 0 along +x, 90 along +y. to
    must be greater than from_; a sweep of 360 or more is the whole
    circle."""
    return Figure('arc', (cx, cy, r, from_, to))


def shape_rect(x0, y0, x1, y1, r=0) -> Figure:
    """The rectangle with opposite corners (x0, y0) and (x1, y1), in either
    order, its corners rounded with radius r (0: square), held to half a
    side."""
    return Figure('rect', (x0, y0, x1, y1, r))


FIGURE_SIZES = {'line': 4, 'circle': 3, 'arc': 5, 'rect': 5}


@dataclass
class Shape:
    """Lines, arcs, circles and rounded rectangles in data units under the
    data, such as a rink's markings (Go's Shape). Like RuleX it is an
    annotation: no slot, legend entry, hover row, table column, id or
    label drawn, and it is never focusable. It needs a linear x (numbers,
    or no x values yet). Its figures are drawn as one path
    (path.hp-shape.hp-xa, first in g.hp-annot), stroked, or filled with a
    faint wash (hp-shape-fill) when fill is set, and their bounding boxes
    join the automatic domains. Without Chart.equal_scale a circle is the
    ellipse the two axes imply. A figure with a missing coordinate (None,
    not finite or beyond ±1e300), a negative radius (or zero, for a
    circle or an arc) or an arc whose to is not after its from_ is not
    drawn, and a shape none of whose figures is drawn writes nothing.
    label is a sentence the description adds (a full stop added when it
    ends without one), never drawn. css as RuleX's, on the path.

    over draws the shape over the data instead (Go's Shape.Over): in
    g.hp-overlay, a group of its own straight after g.hp-marks, clipped to
    the plot as g.hp-annot is, so that a rink's lines show over opaque
    Cells. Shapes with over keep their mark order among themselves; they
    cross the dots too, so keep them thin."""
    figures: Sequence[Figure] = ()
    fill: bool = False
    css: str = ''
    label: str = ''
    over: bool = False
    kind = 'shape'


MAX_CELLS = 2000  # the most cells a Cells grid holds (Go's maxCells)
# The ramp class (1 to 7) of each step among n steps, n = 2 to 7 (spec
# §3.3): the steps are spread over the seven classes so that their
# lightness stays far apart.
RAMP_CLASSES = {2: (2, 6), 3: (1, 4, 7), 4: (1, 3, 5, 7), 5: (1, 2, 4, 6, 7), 6: (1, 2, 3, 5, 6, 7),
                7: (1, 2, 3, 4, 5, 6, 7)}
# Each ramp class's fill-opacity: the fallback that keeps the steps apart
# without the stylesheet, whose .hp-qN rules fill them opaque.
RAMP_OPACITY = {1: '0.15', 2: '0.3', 3: '0.42', 4: '0.55', 5: '0.7', 6: '0.85', 7: '1'}
MAX_CELLS_NAMED = 3  # how many of the highest cells the description names


@dataclass
class Cells:
    """An even grid of square cells over a linear x and y, each coloured by
    its value in steps of the sequential ramp (Go's Cells, ADR 0008): a
    binned heatmap of positions, such as shot counts or goal rates on a
    rink, beside dot marks and shapes. The caller bins (bin_xy, ratio,
    nice_thresholds); Cells draws.

    Cell i covers [x0 + c·size, x0 + (c+1)·size) × [y0 + r·size, y0 +
    (r+1)·size), with c = i % cols and r = i // cols: values is row-major,
    its bottom row first. A missing value (None, not finite or beyond
    ±1e300) is a cell not drawn, with no tooltip or table row. The
    automatic domains cover the whole grid, empty cells included, so a
    live chart's axes stay put as cells fill.

    thresholds (1 to 6 edges, finite and strictly ascending) split the
    values into 2 to 7 steps: below the first edge is step 1, and a value
    on an edge is in the step above it. Each step takes a ramp class
    (path.hp-cell.hp-q{N}, RAMP_CLASSES) and a fallback fill-opacity; the
    legend shows one key per step, with its range, in place of an entry
    for the series. Pass the same thresholds to every frame of a live
    chart, so that a cell keeps its colour while its value does.

    Cells are hovered in mode xy at their centres, each row headed by its
    heading (headings[i], or its x and y ranges, "65–70, 20–25") and
    holding its value (texts[i], or format(value), or the value form of
    Go's formatValue, value_form), with slot 0: no colour key. A cell
    whose centre is outside the x domain is drawn, clipped, but has no
    row. Beside dots, cells are hard to read that way: a chart with both
    is for display, and one for reading shows cells or dots.

    A chart holds at most one Cells, which shares it only with dots and
    annotations (rules included), on a linear x; list it before the dots
    so that they paint over it, and put lines that must show over the
    opaque cells in a Shape with over. Values never raise; the grid's
    shape does: size finite and positive, cols at least 1, values a whole
    number of rows and at most 2,000 cells, and with a fixed x_domain each
    domain edge inside the grid on a grid line. css as Mark's."""
    name: Optional[str]
    x0: float
    y0: float
    size: float
    cols: int
    values: Sequence[Optional[float]] = ()
    thresholds: Sequence[float] = ()
    format: Optional[Callable[[float], str]] = None  # a value's and a threshold's text; None: value_form
    headings: Optional[Sequence[str]] = None  # one per cell, '' keeps the x and y ranges
    texts: Optional[Sequence[str]] = None  # one per cell, '' keeps the formatted value
    css: str = ''
    slot: int = 0  # as Mark's: the series takes one, though the cells show the ramp
    kind = 'cells'


@dataclass(frozen=True)
class Symbol:
    """An outline a dot may be drawn as in place of a circle (Go's
    dotSymbol): its corners as offsets from the centre of a dot of radius
    1, with the area of that dot's circle and their centroid at its
    centre; reach, the distance to the farthest corner; mid, the y offset
    of the middle of its height, which a legend key is centred by; and
    ring_outside, which paints the stroke under the fill. No two symbols
    have as many corners, so a stylesheet's transition of d never turns
    one symbol into another (spec §3.3): the diamond and the
    triangle-down list middles of edges too."""
    corners: tuple[tuple[float, float], ...]
    reach: float
    mid: float = 0.0
    ring_outside: bool = False

    def outline(self, cx: float, cy: float, r: float) -> str:
        """The closed outline for a dot of radius r centred at (cx, cy)."""
        return 'M' + 'L'.join(f'{num(cx + r * x)},{num(cy + r * y)}' for x, y in self.corners) + 'Z'

    def path(self, cx: float, cy: float, r: float) -> str:
        """A dot's d: M{cx},{cy}H{cx}V{cy}, which draws nothing and by which
        a client finds the dot's centre (spec §3.3, a MUST), then the
        outline. The centre is clamped to ±MAX_PX, as in Go: d holds plain
        decimals only (a MUST too), and a value far outside a fixed domain
        would be written with an exponent."""
        cx, cy = _clamp_px(cx), _clamp_px(cy)
        return f'M{num(cx)},{num(cy)}H{num(cx)}V{num(cy)}{self.outline(cx, cy, r)}'


# The offsets, from the area π: a square's half side √π/2, a diamond's half
# diagonal √(π/2), an x's arm width √(π/5) (five squares of that side,
# turned by 45°), a triangle's side √(4π/√3). Decimals, as in Go, so every
# platform reads the same values.
_SQ, _DI, _XX = 0.886227, 1.253314, 0.560499
_TRI_HALF, _TRI_APEX, _TRI_BASE = 1.346774, 1.55512, 0.77756  # half the side; centroid to apex and to base
_TRI_SHIFT = (_TRI_APEX - _TRI_BASE) / 2
SYMBOLS = {
    'square': Symbol(((-_SQ, -_SQ), (_SQ, -_SQ), (_SQ, _SQ), (-_SQ, _SQ)), _DI),
    # Its arms are thin, so a ring centred on its edge, as the other dots
    # have, would leave little of a small x: it goes outside.
    'x': Symbol(((-_XX, -2 * _XX), (0, -_XX), (_XX, -2 * _XX), (2 * _XX, -_XX), (_XX, 0), (2 * _XX, _XX),
                 (_XX, 2 * _XX), (0, _XX), (-_XX, 2 * _XX), (-2 * _XX, _XX), (-_XX, 0), (-2 * _XX, -_XX)), _DI,
                ring_outside=True),
    'triangle': Symbol(((0, -_TRI_APEX), (_TRI_HALF, _TRI_BASE), (-_TRI_HALF, _TRI_BASE)), _TRI_APEX, -_TRI_SHIFT),
    'triangle-down': Symbol(((0, _TRI_APEX), (-_TRI_HALF / 2, _TRI_BASE / 2), (-_TRI_HALF, -_TRI_BASE),
                             (0, -_TRI_BASE), (_TRI_HALF, -_TRI_BASE), (_TRI_HALF / 2, _TRI_BASE / 2)),
                            _TRI_APEX, _TRI_SHIFT),
    'diamond': Symbol(((0, -_DI), (_DI, 0), (0, _DI), (-_DI, 0), (-_DI / 2, -_DI / 2)), _DI),
}
SYMBOL_NAMES = ('circle', *SYMBOLS)  # what Mark.symbol and Mark.symbols take, besides ''


@dataclass
class Bins:
    """One bar per interval of a numeric or time x axis (Go's Bins): a
    histogram, or counts per time bucket. Bar i spans edges[i] to
    edges[i+1] and fills it but for a 1 px gap; bin_edges and bin_counts
    make the edges and the counts of a histogram from raw values.

    edges holds the ends of the intervals, numbers or aware datetimes,
    strictly increasing, evenly spaced and one more than ys (both may be
    empty: a live chart with no data yet). They are even because the
    pointer reads the interval whose centre is nearest, which is the one
    under it only then (spec §4.2); datetimes are compared as instants, so
    a day is 24 hours. ys holds one value per interval, usually a count: a
    missing one draws no bar and its row reads the missing form, a zero is
    a bar of no height.

    Several Bins in a chart share their edges and stand side by side in
    each interval, or stack with Chart.stack. They share it only with each
    other, lines, areas, dots and annotations. The y axis includes zero,
    and an automatic x domain runs from the first edge to the last (and
    over the other marks), not rounded, so the bars meet the plot's edges.
    Every interval whose centre is in the x domain has a row, headed by
    its range; one whose centre is outside (the bucket leaving a sliding
    window) is drawn, clipped, without one. In the row of another mark's
    point at any other x the bins read the interval that holds it.
    css as Mark's."""
    name: Optional[str]
    edges: Sequence
    ys: Sequence[Optional[float]] = ()
    css: str = ''
    slot: int = 0  # as Mark's
    kind = 'bins'


@dataclass
class Pie:
    """The parts of a whole as slices of a circle, clockwise from 12
    o'clock in the order of xs (Go's Pie); hole above 0 makes it a donut.
    render_el.py draws it, in hover mode el. Use it for about five parts at
    most, one of them clearly large or small; to compare totals, or many
    parts, use bars.

    xs holds one category per slice, each at most once, and ys their sizes:
    a slice's share is its part of their sum. A missing size (None, not
    finite, beyond ±1e300 or negative) draws nothing, reads "no data" and
    is counted in the description. Every slice is labelled beside the pie
    with its category and share ("Compute 45%"); labels that would collide
    move to a column on each side with leader lines, and a chart too short
    for them raises. Values are in parts ("450; Share 45%"), and the table
    adds the total.

    A pie is drawn alone and has at most 6 slices, other included, since
    more colours around a ring cannot be told apart: render_el.fold sums
    the smallest parts into one. For a live pie sort the parts once and
    keep that order, and set slots when categories come and go, so that a
    slice keeps its place and colour. It has no axes: of the chart's
    options it uses id, title, width, height, unit and x_label (the heading
    of the table's first column, "Category" by default). It never animates:
    a transition would pull the arcs off the circle (spec §6.8.4)."""
    name: Optional[str]  # what the sizes measure, such as "Spend"
    xs: Sequence[str]
    ys: Sequence[Optional[float]] = ()
    slots: Optional[Sequence[int]] = None  # one per slice: its colour slot (1 to 8), or 0 for the lowest free one
    other: str = ''  # the category that stands for the rest: drawn last, in neutral ink; '' for none
    hole: float = 0.0  # the hole's radius as a fraction of the pie's, 0 to 0.9
    no_labels: bool = False  # leave the labels out, for at most 3 slices
    css: str = ''  # as Mark's, on every slice's group and legend key
    format: Optional[Callable[[float], str]] = None  # a size's text, '' for none; None: value_form
    kind = 'pie'


@dataclass
class Funnel:
    """The stages of a process as centred horizontal bars from top to
    bottom, each as wide as its value (Go's Funnel). render_rows.py draws
    it, in hover mode el, one row per stage. They are bars and not
    trapezoids, so that width alone carries the value.

    xs holds the stages in order, each at most once, and ys their values. A
    missing one (None, not finite, beyond ±1e300 or negative) draws no bar,
    reads "no data" and is passed over. Beside each bar stand its value and
    its conversion, the value divided by that of the last drawn stage
    before it ("1,200 · 40%"); the tooltip, the titles and the table add
    the overall one, from the first ("1,200; Conversion 40%; Overall
    16%").

    A funnel is drawn alone. It has no axis of values: of the chart's
    options it uses id, title, width, height (0: 32 px a stage), animate,
    unit, x_label (the heading of the stages, "Stage" by default) and
    y_label (what the values are called when name is empty)."""
    name: Optional[str]  # what the values count, such as "Signups"
    xs: Sequence[str]
    ys: Sequence[Optional[float]] = ()
    slot: int = 0  # its colour slot (1 to 8); 0 is 1
    css: str = ''  # as Mark's
    format: Optional[Callable[[float], str]] = None  # a value's text, '' for none; None: value_form
    kind = 'funnel'


@dataclass
class Treemap:
    """The parts of a whole as rectangles, each of an area that is its share
    (Go's Treemap). render_treemap.py draws it, in hover mode el, one row
    per leaf. Use it for many parts, or parts in groups.

    One Treemap is a flat treemap of one colour. Several make a grouped
    one: each mark is a group, with a name, a colour and a heavier border,
    whose area is its leaves' sum. A row then names both ("Cloud, Compute",
    k the leaf, ky the group), and a select sends the group in hp-y. xs
    holds the leaves, each at most once in a mark, and ys their sizes. A
    missing size (None, not finite, beyond ±1e300 or negative) draws
    nothing, reads "no data" and is counted in the description, as are the
    leaves whose tile would be under 4 px wide or high, which only the
    keyboard and the table reach.

    Groups and leaves keep the order they are given in, so a live treemap
    keeps its layout; sorted largest first they give the squarest tiles.
    For a live grouped treemap keep every group's mark, an empty one too:
    whether a chart has groups is whether it has several marks. A chart
    holds nothing beside treemaps, at most 8 of them and 500 leaves. It has
    no axes: of the chart's options it uses id, title, width, height,
    animate, unit, x_label (the heading of the leaves, "Item" by default)
    and y_label (what the sizes are called, by default a lone mark's
    name)."""
    name: Optional[str]  # the group's name, required when there are several
    xs: Sequence[str]
    ys: Sequence[Optional[float]] = ()
    slot: int = 0  # its colour slot (1 to 8), 0 for the lowest free one
    css: str = ''  # as Mark's
    format: Optional[Callable[[float], str]] = None  # as Funnel's; the same on every mark of a chart
    kind = 'treemap'


@dataclass
class Range:
    """One qualitative range of a Bullet or a Gauge, such as "Poor", "Fair" or
    "Good" (Go's Range). It starts where the one before it ends, so ranges
    touch and leave no gap; the first starts at the end of the axis (a
    Gauge's min)."""
    to: float  # its upper end, which belongs to it: finite, and above the end of the range before
    label: str = ''  # its name in values, the table, the description and the legend; '' reads as its bounds, "150–225 K"


@dataclass
class Bullet:
    """One measure per category against a target, over qualitative ranges
    (Go's Bullet): a thin bar from zero, a short line across it at the
    target, and the ranges behind both. render_ranges.py draws it, in a
    chart of its categories, upright (mode band) or, with
    Chart.horizontal, one row per category (mode el).

    xs holds the categories, each at most once, and ys their values. A
    missing value draws no bar and still shows its category's ranges and
    target. target holds one target per category (None or not finite for
    none); without it the chart has no targets. ranges are at most 5, 3 is
    usual; the first covers everything up to its end, values below zero
    included. Values are in parts ("270 K; Target 250 K; Range Good"), so
    that shade alone never says a range; one above the last range reads
    "above Good".

    A chart holds at most one Bullet, which shares it only with
    annotations: measures on different scales take a chart each. The y
    domain covers zero, every value, every target and every range's end."""
    name: Optional[str]  # what the bars measure, such as "Revenue"
    xs: Sequence[str]
    ys: Sequence[Optional[float]] = ()
    target: Optional[Sequence[Optional[float]]] = None
    ranges: Sequence[Range] = ()
    slot: int = 0  # its colour slot (1 to 8); 0 is 1
    css: str = ''  # as Mark's
    kind = 'bullet'


@dataclass
class Gauge:
    """One value on a scale over the top half of a circle, with optional
    ranges and a target (Go's Gauge). render_ranges.py draws it, in hover
    mode el with one row. Prefer a Bullet for several values side by side:
    lengths on one scale are easier to compare than angles.

    The value is written in the middle, over the name of its range. A
    missing one (None, not finite, beyond ±1e300) draws the scale alone and
    reads "no data"; one past an end of the scale is drawn at that end,
    written as it is, and with ranges reads "above the scale" or "below the
    scale". A target off the scale is read, not drawn. Its values are in
    parts: "72%; Target 80%; Range Good; Scale 0% to 100%".

    A gauge is drawn alone. It has no axes: of the chart's options it uses
    id, title, width, height, unit and y_label (what it measures when name
    is empty). It never animates, as a Pie does not."""
    name: Optional[str]  # what it measures, such as "CPU"
    value: Optional[float]
    min: float  # the ends of the scale: finite, min below max
    max: float
    ranges: Sequence[Range] = ()  # at most 5, each ending above min and not above max
    target: Optional[float] = None  # None for none; 0 is a target of 0
    slot: int = 0  # its colour slot (1 to 8); 0 is 1
    css: str = ''  # as Mark's
    format: Optional[Callable[[float], str]] = None  # a value's text, '' for none; None: value_form
    kind = 'gauge'


@dataclass
class Heatmap:
    """A grid of cells over two sets of categories, each coloured by its
    value in steps of the sequential ramp (Go's Heatmap), such as load by
    weekday and hour. render_heatmap.py draws it, in hover mode el, one row
    per cell, which the keyboard steps through in four directions. For
    cells over two axes of numbers use Cells.

    The data are one entry per cell, in any order: ys[i] is the value in
    column xs[i] and row rows[i]. Columns and rows stand in the order in
    which they first appear. A cell that is not given, or whose value is
    missing (None, not finite, beyond ±1e300), is drawn hollow with a
    slash, which no step looks like, and reads "no data".

    thresholds (1 to 6 edges, finite and strictly ascending) split the
    values into steps as those of Cells do, and the legend gives the range
    of each. Without them there are five steps of equal, round width over
    the chart's y_domain or, without that, over the values
    (nice_thresholds), which moves with the data: give a live chart
    thresholds or a y_domain, so that a cell keeps its colour while its
    value does. show_values prints every value in its cell, or none when
    one does not fit.

    A cell's row has two keys, k its column and ky its row, and a select
    sends both, hp-x and hp-y. The table is a matrix of the same rows and
    columns.

    A heatmap is drawn alone, with at most 2,000 cells. Every column and row
    needs a name, and a cell given twice is an error. Of the chart's options
    it uses id, title, width, height (0: 24 px a row), animate, unit,
    y_domain and y_label (what the values are called when name is empty)."""
    name: Optional[str]  # what the values measure, such as "Latency"
    xs: Sequence[str]  # the column of each value
    rows: Sequence[str]  # and its row
    ys: Sequence[Optional[float]] = ()
    thresholds: Sequence[float] = ()
    show_values: bool = False  # print the values, without the unit
    format: Optional[Callable[[float], str]] = None  # a value's and a threshold's text; None: value_form
    kind = 'heatmap'


@dataclass
class Radar:
    """One series as a closed outline over spokes, one per category,
    clockwise from 12 o'clock, with a dot at each value (Go's Radar).
    render_radar.py draws it, in hover mode el with one row per spoke.
    Several radars in a chart share the spokes, in the order in which the
    categories first appear across the marks, and one scale, from 0 at the
    centre to a round number at the rim, or over the chart's y_domain. Give
    a live chart a y_domain, such as (0, 100) for scores: a rim that moves
    makes every value look different.

    All spokes have that one scale, so the values must be comparable: one
    unit, or scores. Put related aspects next to each other, since the shape
    depends on the order, and prefer bars when readers compare values.

    A chart takes 3 to 12 spokes (none: "No data") and at most 5 radars, and
    nothing else shares it. A value that is missing (None, not finite,
    beyond ±1e300) or below the centre reads "no data" and the outline
    breaks there; one past the rim of a y_domain is drawn on the rim and
    written as it is. Of the chart's options it uses id, title, width,
    height, animate, unit, y_domain and x_label (the table's first column)."""
    name: Optional[str]  # the series' name in the legend, tooltips and the table
    xs: Sequence[str]  # the spokes it has values for, each at most once
    ys: Sequence[Optional[float]] = ()
    # Wash the inside of the outline with a tenth of its colour. An area
    # exaggerates differences and hides the outlines under it: prefer none.
    fill: bool = False
    slot: int = 0  # its colour slot (1 to 8), 0 for the lowest free one
    css: str = ''  # as Mark's
    kind = 'radar'


@dataclass
class Units:
    """Each value as a row of icons, one per `per`, for small counts over few
    categories, such as "37 of 52 seats" (Go's Units). render_units.py draws
    it, in hover mode el with one row per category. Several in a chart are
    its series, whose icons follow one another in the row; they must agree
    on per and icon, and nothing else shares their chart.

    A value is drawn as the nearest whole number of icons, halves up: with
    a per of 10, 37 is four icons and 4 is none. Rows, titles and the table
    give the value itself; the description says when values were rounded,
    and the legend, unless an icon is 1, what one stands for.

    Icons stand in lines of tens, with a gap after every tenth, and shrink
    to fit. When a chart needs more than 1,000, or they would be less than
    6 px apart, each stands for the next larger 1, 2 or 5 times a power of
    ten that fits, and the legend and the description say so.

    Units are always horizontal, whatever Chart.horizontal says, and a
    height of 0 follows from the number of categories. A value that is
    missing (None, not finite, beyond ±1e300) or negative is drawn as
    nothing and reads "no data"; a zero is drawn as nothing and reads "0"."""
    name: Optional[str]  # the series' name in the legend, tooltips and the table
    xs: Sequence[str]  # the categories it has values for, each at most once
    ys: Sequence[Optional[float]] = ()
    per: float = 0  # what one icon stands for; 0 means 1
    icon: str = 'dot'  # 'dot', 'square' or 'person'
    slot: int = 0  # its colour slot (1 to 8), 0 for the lowest free one
    css: str = ''  # as Mark's
    kind = 'units'


# The kinds of mark that take categories, each at most once per series, and make their chart's mode band.
ONCE_PER_CATEGORY = {'bar', 'bullet', 'waterfall', 'box', 'dumbbell', 'diverging'}
ELEMENTS = (Pie, Funnel, Treemap, Gauge, Heatmap, Radar, Units)  # the marks that stand on no axes, each drawn by a module of its own
ANNOTATIONS = (RuleX, SpanX, SpanY, Shape)
LABEL_CHAR = 6.5  # the width estimate of one label character, as the legend's (no width table here)
DOT_RADIUS = 4  # a plain dot's radius
DUMBBELL_RADIUS = 5  # and a dumbbell's, larger, as its dots' shapes are to be told apart
BIN_CLIP = 1  # beside bins it overhangs by this, or the bucket leaving a sliding window shows past the axis
CLIP_PAD = 6  # the clip overhangs the plot by at least this, so strokes and edge dots show
MAX_CLIP = 12  # and by at most this, however far a dot reaches (Go's maxClip)
BUBBLE_RADIUS = 20  # a bubble of size Bubble.max, when Bubble.radius is 0
BUBBLE_OPACITY = '0.55'  # a bubble's fill-opacity, so overlapping bubbles show through


@dataclass
class Bubble:
    """The bubble scale shared by every dot mark with sizes (Go's
    BubbleScale): a size s is drawn as a circle of radius
    radius·sqrt(s / max), so its area is proportional to s and bubbles in
    different series compare. Every radius is clamped to a quarter of the
    plot's shorter side (the description counts the ones that are). It is
    ignored when no dot has sizes."""
    max: float = 0  # the size drawn at radius; 0 uses the largest drawn size (fix it for live charts)
    radius: float = 0  # px of a bubble of size max: 0 means 20, else 1 to 1000
    label: str = ''  # names the size in values, the table and the description; '' means "Size"
    unit: str = ''  # appended to every formatted size, as Chart.unit to values
    format: Optional[Callable[[float], str]] = None  # formats a size; None: the chart's value form


@dataclass(frozen=True)
class Ticks:
    """The ticks of a linear axis whose domain align set: their step, which
    another domain, rounded already, could round to another one (0 where
    the chart picks its own), and whether bubbles extended the domain, so
    that the ticks need thinning (bubble_fit). They hold for that domain
    alone: a caller may give the chart another."""
    domain: tuple[float, float]
    step: float
    extended: bool


@dataclass(frozen=True)
class Shared:
    """What a chart has from the others of its figure beyond its public
    fields (render_align.align): the kind of its x axis, which a chart
    without x values draws none of itself, the ticks of its domains, and
    whether the others draw diverging bars, whose axis has no signs, which
    a chart without series cannot know."""
    kind: Optional[str] = None
    x: Optional[Ticks] = None
    y: Optional[Ticks] = None
    signless: bool = False

    def ticks(self, axis: str, domain: tuple[float, float]) -> Optional[Ticks]:
        """The ticks of the 'x' or the 'y' axis over domain, None when align
        gave it another or none."""
        t = getattr(self, axis)
        return t if t is not None and t.step and tuple(domain) == t.domain else None

    def gave(self, domain: tuple[float, float]) -> bool:
        """Whether align gave the x axis domain, which may then end anywhere
        in a grid that waits for its cells, since that asks for no room."""
        return self.x is not None and tuple(domain) == self.x.domain


class Margins(NamedTuple):
    """The distances from the edges of a chart to its plot, in px (Go's
    Margins)."""
    top: float = 0
    right: float = 0
    bottom: float = 0
    left: float = 0


@dataclass
class Chart:
    """Everything render() needs. Sizes are in viewBox units, which the page
    shows 1:1 as CSS px."""
    id: str  # unique on the page and stable across frames (spec §4.1)
    title: str
    marks: list[Union[Mark, Cells, Bins, Bullet, Pie, Funnel, Treemap, Gauge, Heatmap, Radar, Units, Rule, RuleX,
                      SpanX, SpanY, Shape]] = field(default_factory=list)
    width: float = 640
    height: float = 320  # 0: as high as the rows of a horizontal chart, a funnel, units or a heatmap need
    animate: bool = False  # class hp-anim: slide and tween updates (spec §6.8)
    x_domain: Optional[tuple] = None  # (t0, t1) datetimes or (x0, x1) numbers, used exactly
    y_domain: Optional[tuple[float, float]] = None  # used exactly; else a nice extent (a heatmap: what its steps split)
    unit: str = ''  # appended to every formatted value
    decimals: int = 2  # values are rounded to this many decimals for display
    tz: tzinfo = timezone.utc  # the zone of tick labels and row headings
    heading: str = '%H:%M:%S'  # strftime format of a row heading on a time axis
    x_label: str = ''  # the table's x column; default "Time", "X", "Category" or, for a waterfall, "Step"
    stack: bool = False  # stack bars (by category) and areas (by x) instead of grouping or overlapping them
    bubble: Bubble = field(default_factory=Bubble)  # the scale of dots with sizes
    # One x unit spans as many px as one y unit (Go's EqualScale), for a
    # rink or a court: needs x_domain and y_domain, numbers, and a linear
    # x (or no x values yet). The plot shrinks along one axis, never
    # grows, and is centred; width and height stay as given.
    equal_scale: bool = False
    x_no_line: bool = False  # drop the x axis line (line.hp-baseline), Go's X.NoLine
    # Logarithmic axes (Go's X.Log and Y.Log), for data over several powers
    # of ten. x_log needs numbers for x. A fixed domain must be above zero;
    # values at or below zero are missing, and the description counts them.
    # On a log y axis decimals leaves values under 1 three significant
    # digits, so that a small one never reads 0 (shown).
    x_log: bool = False
    y_log: bool = False
    # Exchange the axes (Go's Horizontal): the categories down the left,
    # the values along the bottom, read row by row in mode el. For names
    # that are long or many. Bars, bullets, boxes and dots over categories,
    # and their annotations; x_ and y_ options keep their roles.
    horizontal: bool = False
    # What the values are called, in a treemap, a funnel, a gauge or a
    # heatmap without a name and the description of a horizontal chart. Not
    # drawn but there, and no other chart reads it.
    y_label: str = ''
    # The categories of a band axis and their order (Go's X.Categories), in
    # place of the order in which the marks first have them. Values in
    # others are not drawn, have no row and do not count toward the y
    # domain; a listed category without a value keeps its place. It applies
    # to a heatmap's columns, a radar's spokes and the rows of units too. A
    # waterfall and a funnel need all of their steps listed, in their order.
    # Each is listed once; numbers or times for x are an error. A pie, a
    # treemap and a gauge ignore it. Empty is unset.
    categories: Optional[Sequence[str]] = None
    # The least distances from the edges of the chart to its plot
    # (data-hp-plot), inside the axis labels (Go's MinMargins), each 0 to
    # 16383; the layout uses larger ones where labels need them. Two that
    # leave less than 1 px between them shrink in proportion. A pie, a gauge
    # or a radar stays round, and a chart with an automatic height grows.
    min_margins: Margins = Margins()
    shared: Optional[Shared] = None  # what align adds to the other fields; not for callers


# ---- Stage 6: the key-set helper (spec §4.1, Appendix A) --------------------

def fnv1a(s: str) -> str:
    """32-bit FNV-1a of the UTF-8 bytes, as 8 lowercase hex digits. wire_text
    replaces lone surrogates first, which str.encode() would raise on."""
    h = 0x811C9DC5
    for c in wire_text(s).encode():
        h = (h ^ c) * 0x01000193 & 0xFFFFFFFF
    return '%08x' % h


def keys(strings: Iterable[str]) -> list[str]:
    """The keys of one key set, in order. A hash that is already taken (a
    repeated string or a collision) becomes the hash of 's#n' for the
    smallest free n >= 1, so every id stays unique."""
    taken: set[str] = set()
    out = []
    for s in strings:
        k, n = fnv1a(s), 0
        while k in taken:
            n += 1
            k = fnv1a('%s#%d' % (s, n))
        taken.add(k)
        out.append(k)
    return out


# ---- Small helpers -----------------------------------------------------------

def num(v: float) -> str:
    """A coordinate in markup: rounded to 2 decimals, in the number form."""
    return number(round(v, 2))


def coord(v: float):
    """A coordinate in the hp-tips JSON: rounded to 2 decimals, and an int
    when whole, so json.dumps writes 24 rather than 24.0.

    float(v) first: round() of an int returns an int, and int.is_integer
    only exists from Python 3.12 (this example supports 3.10)."""
    r = round(float(v), 2)
    return int(r) if r.is_integer() else r


def nice(span: float, count: float) -> float:
    """A 1, 2 or 5 step that cuts span into about count intervals; 1 when
    span is too small for a float step (a span of 5e-324)."""
    raw = span / count
    if not (raw > 0 and math.isfinite(raw)):
        return 1.0
    p = 10 ** math.floor(math.log10(raw))
    return next((m * p for m in (1, 2, 5, 10) if m * p >= raw), 1.0)


def clean(v: float) -> float:
    """v rounded to 12 significant digits, which drops float noise such as
    0.30000000000000004 from a multiple of a step."""
    return float(f'{v:.12g}')


def steps(lo: float, hi: float, step: float) -> list[float]:
    """The multiples of step from lo to hi, with a little slack for float
    noise at both ends."""
    return [n * step for n in range(math.ceil(lo / step - 1e-9), math.floor(hi / step + 1e-9) + 1)]


LEGEND_ROW = 18  # a row of the legend, in px
TICK_GAP_Y = 12  # an extended y's ticks: at least the tick font size apart (as Go)
TICK_GAP_X = 12  # an extended x's labels: at least the tick font size apart (as Go's x labels)


def thin_steps(lo: float, hi: float, step: float, length: float, room: float) -> list[float]:
    """steps on an axis length px long whose bubbles extended it to [lo,
    hi], keeping the first layout's step, thinned when neighbouring
    multiples would sit less than room px apart (a wider domain fits up
    to about twice as many into the same plot), as Go thins an extended
    y: with m multiples, k is the smallest whole number that puts every
    k-th one room px apart or more, but at most m − 1, and the ticks are
    the multiples of k·step (every k-th in the phase of zero's index) when
    they are as many as every k-th from the lowest, ⌈m/k⌉, or when zero is
    one of the m multiples and they are at least two (so zero stays one);
    otherwise every k-th multiple from the lowest. The ticks kept are
    steps' own floats."""
    ns = range(math.ceil(lo / step - 1e-9), math.floor(hi / step + 1e-9) + 1)
    k = 1
    if len(ns) > 2:
        gap = length * step / (hi - lo)
        while k * gap < room and k < len(ns) - 1:
            k += 1
    kept = [n for n in ns if n % k == 0]
    if len(kept) < (len(ns) - 1) // k + 1 and not (0 in ns and len(kept) >= 2):
        kept = list(ns[::k])
    return [n * step for n in kept]


def finite(v) -> Optional[float]:
    """v as a float, or None when it cannot be drawn: missing, not a number,
    not finite (an int too large for a float, 10**400, included) or beyond
    ±MAX_VALUE. Every data value (x, y, base, rule y) goes through it."""
    if v is None or isinstance(v, (str, bytes)):
        return None
    try:
        f = float(v)
    except (TypeError, ValueError, OverflowError):
        return None
    return f if math.isfinite(f) and abs(f) <= MAX_VALUE else None


NAMED = (Mark, Cells, Bins, Bullet, *ELEMENTS)


def _desc(i: int, m) -> str:
    """How an error names a mark: by index and name, or an annotation
    (which has no name) by index and kind."""
    return f'mark {i} ({m.kind} {m.name!r})' if isinstance(m, NAMED) else f'mark {i} ({m.kind})'


_CLASS_NAME = re.compile(r'[A-Za-z][A-Za-z0-9_-]*')  # an author class name, as Go's Class
MAX_CLASS_NAME = 64  # bytes per author class name, as in Go


def author_classes(css: str) -> str:
    """A mark's css normalised as Go normalises Class: split on ASCII
    spaces only (a tab stays in its name, which then fails the check), the
    empty names dropped, rejoined with single spaces. '' means none."""
    return ' '.join(n for n in css.split(' ') if n)


def _check_css(i: int, m: Mark) -> None:
    """A mark's author classes, as Go checks Class and in its order: each
    name ASCII letters, digits, '-' and '_', starting with a letter, at
    most 64 bytes, and not 'hp' or 'hp-*' in any letter case (spec §9.1
    reserves them)."""
    if not isinstance(m.css, str):
        raise ValueError(f'{_desc(i, m)}: css {m.css!r} is not a string of class names')
    for n in author_classes(m.css).split(' '):
        if not n:
            continue
        if not _CLASS_NAME.fullmatch(n):
            raise ValueError(f"{_desc(i, m)}: css {m.css!r} has an invalid name {n!r}: "
                             "use ASCII letters, digits, '-' and '_', starting with a letter")
        if len(n) > MAX_CLASS_NAME:
            raise ValueError(f'{_desc(i, m)}: css name {n!r} is longer than {MAX_CLASS_NAME} bytes')
        if n.lower() == 'hp' or n.lower().startswith('hp-'):
            raise ValueError(f"{_desc(i, m)}: css name {n!r} is reserved (hp and hp-* are hyperplot's)")


_ID = re.compile(r'[A-Za-z0-9_:.-]+')  # spec §3.2: the id appears in url(#...)
_TIME_STEPS = (1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600,
               7200, 10800, 21600, 43200, 86400)


# ---- Stage 1: x mappers ------------------------------------------------------
#
# One class per kind of x axis, all with the same methods. Each knows its
# domain, maps an x value to a viewBox x once bound to the plot's left and
# right edges, and writes what the wire says about x: data-hp-x (§4.2), the
# row key (§1.1, §4.3) and the row heading.

class x_time:
    """A time axis over aware datetimes. The domain is used exactly: it is
    the window a sliding chart compares between frames (spec §6.8.3)."""
    kind = 'time'
    room = 24  # room right of the plot for a tick label centred on its edge

    def __init__(self, domain: tuple[datetime, datetime], tz: tzinfo, heading: str):
        if domain[0] == domain[1]:  # a degenerate domain is widened (§4.2)
            domain = (domain[0] - timedelta(seconds=30), domain[1] + timedelta(seconds=30))
        if not domain[0] < domain[1]:
            raise ValueError('time domain: the start must come before the end')
        self.domain, self.tz, self.fmt = domain, tz, heading

    @staticmethod
    def valid(t) -> bool:
        """Whether x value t is plottable."""
        return t is not None

    def bind(self, left: float, right: float) -> None:
        self.left, self.right = left, right
        self.s0, self.s1 = self.domain[0].timestamp(), self.domain[1].timestamp()

    def raw_px(self, t: datetime) -> float:
        return self.left + (t.timestamp() - self.s0) / (self.s1 - self.s0) * (self.right - self.left)

    def px(self, t: datetime) -> float:
        return _clamp_px(self.raw_px(t))

    def key(self, t: datetime) -> str:
        return time_value(t)  # a time value (§1.1)

    def order(self, t: datetime):
        return t

    def heading(self, t: datetime) -> str:
        return t.astimezone(self.tz).strftime(self.fmt)

    def inside(self, t: datetime) -> bool:
        return self.domain[0] <= t <= self.domain[1]

    def attr(self) -> str:
        # Written exactly, never rounded: the client compares the domain
        # between frames to tell a moved window from changed values.
        return f'time {epoch_ms(self.domain[0])} {epoch_ms(self.domain[1])}'

    def ticks(self) -> list[tuple[float, str]]:
        """Ticks on round times, about 70 px apart, with labels in tz."""
        s0, s1 = self.s0, self.s1
        step = next((s for s in _TIME_STEPS if (s1 - s0) / s <= max(1.0, (self.right - self.left) / 70)), 86400)
        label = '%b %d' if step >= 86400 else '%H:%M' if step >= 60 else '%H:%M:%S'
        out = []
        end = self.domain[1] - _UNIX  # exact: s1 is a float, and the end of year 9999 rounds up to year 10000
        for s in range(math.ceil(s0 / step) * step, math.floor(s1) + 1, step):
            if timedelta(seconds=s) > end:
                break
            t = _UNIX + timedelta(seconds=s)  # not fromtimestamp, which on Windows rejects times before 1970
            out.append((self.px(t), t.astimezone(self.tz).strftime(label)))
        return out

    def describe(self) -> str:
        return f'Time from {self.heading(self.domain[0])} to {self.heading(self.domain[1])}.'


class x_linear:
    """A linear axis over numbers. A given domain is used exactly; the
    data's extent is widened to the tick step once the plot's width is
    known (bind), with the Node renderer's rule. (Go widens it too, but
    counts ticks its own way, so at some widths its domain differs.)
    data-hp-x writes the
    domain exactly and every point is drawn through it, so a key mapped
    through data-hp-x lands on its point (§4.2). held() keeps a bound
    automatic axis's step, and its domain or the one the bubbles extend
    it to, for good (bubble_fit)."""
    kind = 'linear'
    room = 24

    def __init__(self, domain: tuple[float, float], fixed: bool = True, pad: float = 0.0):
        d0, d1 = finite(domain[0]), finite(domain[1])
        if d0 is None or d1 is None:
            raise ValueError(f'x domain {domain!r}: both ends must be finite numbers')
        if d0 == d1:  # a degenerate domain is widened (§4.2)
            pad0 = abs(d0) * 0.1 or 1.0
            d0, d1 = d0 - pad0, d1 + pad0
        if not d0 < d1:
            raise ValueError('x domain: x0 must be below x1')
        self.domain, self.fixed, self.pad, self.frozen, self.extended = (d0, d1), fixed, pad, False, False

    def held(self, domain: Optional[tuple[float, float]] = None) -> 'x_linear':
        """A copy of this bound axis that keeps its tick step, and its
        domain or, when given, domain (the one bubble_fit extended it to,
        which holds the bound domain): binding it again sets only the
        edges, so the second layout cannot round it differently or choose
        another step when it moves the plot. On an extended domain the
        ticks are then the multiples of the first layout's step inside it,
        every first-layout tick among them, thinned when their labels
        would sit closer than TICK_GAP_X (ticks)."""
        x = copy.copy(self)
        x.fixed = x.frozen = True
        if domain is not None:
            x.domain, x.extended = domain, True
        return x

    @staticmethod
    def valid(v) -> bool:
        return finite(v) is not None

    def bind(self, left: float, right: float) -> None:
        """Bind to the plot's edges, choose the tick step (about one per
        70 px) and, for the data's extent, widen it to whole steps. A
        candle's pad (candle_pad) then moves each end out only where the
        whole steps do not already reach pad past the extent, as in Go:
        rounding the padded extent instead would often add a whole step
        on each side. A held axis (held) only takes the edges."""
        self.left, self.right = left, right
        if self.frozen:
            return
        d0, d1 = self.domain
        self.step = nice(d1 - d0, max(2, math.floor((right - left) / 70)))
        if not self.fixed:
            n0, n1 = clean(math.floor(d0 / self.step) * self.step), clean(math.ceil(d1 / self.step) * self.step)
            if finite(n0) is not None and finite(n1) is not None:
                self.domain = (min(n0, d0), max(n1, d1))
            if self.pad > 0:
                self.domain = (min(self.domain[0], d0 - self.pad), max(self.domain[1], d1 + self.pad))

    def raw_px(self, v: float) -> float:
        """Where v lies, not clamped: infinite for one far outside a tiny
        domain."""
        d0, d1 = self.domain
        return self.left + (v - d0) / (d1 - d0) * (self.right - self.left)

    def px(self, v: float) -> float:
        return _clamp_px(self.raw_px(v))

    def key(self, v: float) -> str:
        return number(float(v))  # a number (§1.1): 2, not 2.0

    def order(self, v: float):
        return float(v)

    def heading(self, v: float) -> str:
        return number(float(v))

    def inside(self, v: float) -> bool:
        return self.domain[0] <= v <= self.domain[1]

    def attr(self) -> str:
        return f'linear {number(self.domain[0])} {number(self.domain[1])}'

    def ticks(self) -> list[tuple[float, str]]:
        """Ticks on the 1-2-5 step chosen in bind. On a domain the bubbles
        extended (held), whose labels can sit closer, they are thinned
        (thin_steps) so that every label, at 7 px a character as the y
        margin estimates it, clears the next by TICK_GAP_X, with room for
        the widest."""
        d0, d1 = self.domain
        vs = steps(d0, d1, self.step)
        if self.extended:
            room = max((len(number(clean(v))) for v in vs), default=0) * 7 + TICK_GAP_X
            vs = thin_steps(d0, d1, self.step, self.right - self.left, room)
        return [(self.px(v), number(clean(v))) for v in vs]

    def describe(self) -> str:
        d0, d1 = self.domain
        return f'X axis {number(round(d0, 9))} to {number(round(d1, 9))}.'


# ---- Log scales (Go's scale.Log; spec §4.2) -----------------------------------

MIN_LOG_RATIO = 1e-6  # a log domain's ends differ by more than this share: closer, a client cannot map as we do
DECADE_TOL = 1e-9  # decades by which a domain may fall short of a whole number of them and still count as that many


def _pow10_of(m: float, e: int) -> float:
    """The float nearest m·10^e for a whole m, 0.0 or inf out of range (Go's
    scale decimal): multiplying by a power of ten would round twice."""
    return float(f'{m:.0f}e{e}')


def log10(v: float) -> float:
    """The base-10 logarithm of v > 0, exact at powers of ten and right for
    subnormal numbers, as Go's scale.Log computes it."""
    lg = math.log10(v * 1e100) - 100 if v < 1e-290 else math.log10(v)
    r = math.floor(lg + 0.5)
    return float(r) if lg != r and abs(lg - r) < 1e-9 and v == _pow10_of(1, r) else lg


def _wide_log(lo: float, hi: float) -> bool:
    """Whether lo to hi, both positive, is wide enough for a log domain."""
    return hi - lo > MIN_LOG_RATIO * lo


def check_log_domain(what: str, d: tuple) -> tuple[float, float]:
    """A fixed log domain as floats: positive, ascending and more than one
    part in a million wide; ValueError otherwise."""
    d0, d1 = finite(d[0]), finite(d[1])
    if d0 is None or d1 is None or not (d0 > 0 and d1 > 0):
        raise ValueError(f'{what} domain {d!r}: a log scale needs a positive domain')
    if d1 < d0:
        raise ValueError(f'{what} domain {d!r}: {what}0 must be below {what}1')
    if not _wide_log(d0, d1):
        raise ValueError(f'{what} domain {d!r} is too narrow for a log scale')
    return d0, d1


def log_domain(values: Sequence[float]) -> tuple[float, float]:
    """The automatic domain of a log axis over positive values: their
    extent, or half a decade either side of values too close together to
    span an axis, rounded outward to 1, 2 or 5 times a power of ten (an end
    that would pass what a float or MAX_VALUE holds is kept); 1 to 10 with
    no values."""
    if not values:
        return 1.0, 10.0
    lo, hi = min(values), max(values)
    if not _wide_log(lo, hi):
        half = 3.1622776601683795  # √10
        lo, hi = max(lo / half, 5e-324), min(hi * half, MAX_VALUE)
    n0, n1 = _floor125(lo), _ceil125(hi)
    return n0, n1 if n1 <= MAX_VALUE else hi


def _floor125(v: float) -> float:
    """The largest of 1, 2 and 5 times a power of ten at or below v > 0, or
    v itself when no float is."""
    e = math.floor(log10(v)) + 1  # one decade up first: a logarithm may round
    while True:
        for m in (5, 2, 1):
            d = _pow10_of(m, e)
            if d == 0:
                return v
            if d <= v:
                return d
        e -= 1


def _ceil125(v: float) -> float:
    """The smallest of 1, 2 and 5 times a power of ten at or above v > 0, or
    v itself when no float is."""
    e = math.floor(log10(v)) - 1
    while True:
        for m in (1, 2, 5):
            d = _pow10_of(m, e)
            if math.isinf(d):
                return v
            if d >= v:
                return d
        e += 1


def _powers_of_ten(lo: float, hi: float, count: int) -> list[float]:
    """The powers of ten inside [lo, hi]: all m of them when that is at most
    1.5·count steps, otherwise those whose exponent is a multiple of k, the
    smallest whole number that leaves at most 1.5·count steps (at most m −
    1), or, when only one is, every k-th from the lowest."""
    first, last = math.floor(log10(lo)) - 1, math.floor(log10(hi)) + 1
    while first <= last and _pow10_of(1, first) < lo:
        first += 1
    while last >= first and _pow10_of(1, last) > hi:
        last -= 1
    m = last - first + 1
    if m <= 0:
        return []
    k = max(1, min((2 * (m - 1) + 3 * count - 1) // (3 * count), m - 1))
    start = first + (-first) % k
    if start + k > last:
        start = first
    return [_pow10_of(1, e) for e in range(start, last + 1, k)]


def _within_decade(lo: float, hi: float) -> bool:
    return log10(hi) - log10(lo) < 1 - DECADE_TOL


def log_ticks(lo: float, hi: float, count: int) -> list[float]:
    """About count ticks inside the log domain [lo, hi], as Go's
    scale.Log.Ticks chooses them: over less than a decade evenly spaced
    ones on a 1-2-5 step; over one to three decades 1, 2 and 5 times each
    power of ten, when there are at most 2·count; otherwise powers of ten
    (_powers_of_ten), or every k-th of those multiples where the powers
    would leave fewer than two."""
    if _within_decade(lo, hi):
        return [clean(v) for v in steps(lo, hi, nice(hi - lo, count)) if lo <= clean(v) <= hi]
    if log10(hi) - log10(lo) > 3 + DECADE_TOL:
        return _powers_of_ten(lo, hi, count)
    some = [d for e in range(math.floor(log10(lo)) - 1, math.floor(log10(hi)) + 2) for m in (1, 2, 5)
            if lo <= (d := _pow10_of(m, e)) <= hi]
    if len(some) <= 2 * count:
        return some
    if len(p := _powers_of_ten(lo, hi, count)) >= 2:
        return p
    return some[::min((len(some) + 2 * count - 1) // (2 * count), len(some) - 1)]


def clear_log_ticks(lo: float, hi: float, count: int, px: Callable[[float], float],
                    room: Callable[[float, float], float]) -> list[float]:
    """log_ticks for count, or for the largest smaller count that puts each
    neighbouring pair room(a, b) px apart or more through px, and failing
    that every k-th of the last ones, as Go's logYTicks thins them: the
    ticks of a log axis crowd toward the top of a decade, so a count alone
    does not keep their labels apart. Failing that too, the lowest tick
    stands alone, as Go thins its x labels."""
    def apart(ts: list[float]) -> bool:
        return all(abs(px(b) - px(a)) >= room(a, b) for a, b in zip(ts, ts[1:]))

    # Within a decade the step may be about as long as the domain, or longer
    # (4256 to 4298 for count 2: 50), which leaves one tick or none.
    ticks, more = log_ticks(lo, hi, count), count
    while len(ticks) < 2 and more < count + 3:
        more += 1
        ticks = log_ticks(lo, hi, more)
    while not apart(ticks) and count > 1:
        count -= 1
        fewer = log_ticks(lo, hi, count)
        if len(fewer) < 2:
            break
        ticks = fewer
    every, k = ticks, 2
    while not apart(ticks) and k < len(every):
        ticks, k = every[::k], k + 1
    return ticks if apart(ticks) else ticks[:1]


def log_label(lo: float, hi: float, v: float) -> str:
    """A tick's label on the log domain [lo, hi]: over a decade or more each
    its own compact form ("0.001", "1", "10K"), since no one form suits
    ticks of such different sizes; within a decade the number form."""
    return number(v) if _within_decade(lo, hi) else compact(v)


def _log_range(lo: float, hi: float) -> str:
    """A log domain's ends for the description."""
    return f'{number(clean(lo))} to {number(clean(hi))}'


class x_log(x_linear):
    """A log axis over positive numbers (spec §4.2, "log"): equal ratios
    span equal distances. A given domain is used exactly; the data's
    extent is rounded outward to 1, 2 or 5 times a power of ten
    (log_domain), whatever the plot's width. Values at or below zero never
    reach it (drop_non_positive) but as the start of a SpanX, which lies
    left of everything. Keys, headings and order are a linear axis's."""
    kind = 'log'

    def __init__(self, domain: Optional[tuple], values: Sequence[float] = ()):
        self.domain = check_log_domain('x', domain) if domain is not None else log_domain(values)
        self.pad, self.fixed, self.frozen, self.extended = 0.0, True, False, False

    def bind(self, left: float, right: float) -> None:
        self.left, self.right = left, right
        self.l0, self.l1 = map(log10, self.domain)

    @staticmethod
    def valid(v) -> bool:
        return (f := finite(v)) is not None and f > 0

    def px(self, v: float) -> float:
        if not v > 0:
            return -MAX_PX
        return _clamp_px(self.left + (log10(v) - self.l0) / (self.l1 - self.l0) * (self.right - self.left))

    def attr(self) -> str:
        return f'log {number(self.domain[0])} {number(self.domain[1])}'

    def ticks(self) -> list[tuple[float, str]]:
        """Ticks as log_ticks chooses them, about one per 70 px, fewer where
        their labels, at 7 px a character, would come closer than
        TICK_GAP_X."""
        def label(v: float) -> str:
            return log_label(*self.domain, v)

        vs = clear_log_ticks(*self.domain, max(2, math.floor((self.right - self.left) / 70)), self.px,
                             lambda a, b: (len(label(a)) + len(label(b))) * 3.5 + TICK_GAP_X)
        return [(self.px(v), label(v)) for v in vs]

    def describe(self) -> str:
        return f'X axis {_log_range(*self.domain)}, log scale.'


class x_band:
    """A band axis: one band per category, in order of first appearance
    across series in mark order. The category is its own key and heading."""
    kind = 'band'
    room = 12

    def __init__(self, cats: list[str]):
        self.cats = cats
        self.index = {c: i for i, c in enumerate(cats)}
        self.cat_keys = dict(zip(cats, keys(cats)))  # the bar id key set (§4.1)

    @staticmethod
    def valid(cat) -> bool:
        return cat is not None

    def bind(self, left: float, right: float) -> None:
        self.left, self.right = left, right
        self.bw = (right - left) / max(len(self.cats), 1)  # the band step

    def centre(self, i: int) -> float:
        return self.left + self.bw * (i + 0.5)

    def px(self, cat: str) -> float:
        return self.centre(self.index[cat])

    def key(self, cat: str) -> str:
        return cat

    def order(self, cat: str):
        return self.index[cat]

    def heading(self, cat: str) -> str:
        return cat

    def inside(self, cat: str) -> bool:
        return True

    def attr(self) -> str:
        return 'band'

    def ticks(self) -> list[tuple[float, str]]:
        every = max(1, math.ceil(len(self.cats) * 60 / (self.right - self.left)))  # thin crowded labels
        return [(self.centre(n), cat) for n, cat in enumerate(self.cats) if n % every == 0]

    def describe(self) -> str:
        cats = self.cats
        return f'{len(cats)} categories from {cats[0]} to {cats[-1]}.' if cats else 'No categories.'


def _x_kind(i: int, m, values: Optional[Iterable] = None) -> Optional[str]:
    """The kind of x axis a mark's xs (or the x values given) need, or None
    when it has none."""
    found = set()
    for v in m.xs if values is None else values:
        if v is None:
            continue
        if isinstance(v, datetime):
            found.add('time')
        elif isinstance(v, str):
            found.add('band')
        elif isinstance(v, (int, float)) and not isinstance(v, bool):
            found.add('linear')
        else:
            raise ValueError(f'{_desc(i, m)}: x value {v!r} is not a datetime, a number or a category')
    if len(found) > 1:
        raise ValueError(f'{_desc(i, m)}: x values of kinds {sorted(found)}; use one kind')
    return found.pop() if found else None


X_MAPPERS = {'time': x_time, 'linear': x_linear, 'log': x_log, 'band': x_band}


_KIND_VALUES = {'time': 'times', 'linear': 'numbers', 'band': 'categories'}  # x kinds in errors


def _annot_xs(a) -> list:
    """An x annotation's x values, for its kind: a RuleX's xs, a SpanX's
    starts and ends."""
    return list(a.xs) if isinstance(a, RuleX) else [*a.from_, *a.to]


def _annot_extent(a, kind: str) -> list:
    """The x values an x annotation adds to an automatic time or linear x
    domain, as Go's RuleX and SpanX join it: a rule's valid xs, and both
    ends of each range that is drawn (valid ends, the end not before the
    start)."""
    ok = (lambda v: v is not None) if kind == 'time' else (lambda v: finite(v) is not None)
    val = (lambda v: v) if kind == 'time' else finite
    if isinstance(a, RuleX):
        return [val(v) for v in a.xs if ok(v)]
    return [val(v) for f, t in zip(a.from_, a.to) if ok(f) and ok(t) and val(t) >= val(f) for v in (f, t)]


def data_x_kind(marks: list[Mark]) -> Optional[str]:
    """The kind of x the data marks need ('time', 'linear' or 'band'), or
    None when none has an x value: band for categories, and always when
    the chart has a bar, a bullet, a waterfall, a box, a dumbbell or a
    diverging bar. Raises ValueError for marks of two kinds."""
    found = {}
    for i, m in enumerate(marks):
        if (k := _x_kind(i, m)) is not None:
            found.setdefault(k, i)
    if any(m.kind in ONCE_PER_CATEGORY for m in marks):
        found.setdefault('band', None)
    if len(found) > 1:
        raise ValueError(f'x kinds {sorted(found)}: all marks in a chart use one kind of x '
                         '(bars, bullets, waterfalls, boxes, dumbbells and diverging bars take categories)')
    return next(iter(found), None)


@dataclass
class XExtent:
    """What the marks ask of the x axis (x_extent): its kind, 'time',
    'linear' or 'band', or None for a chart that draws none. On a time or
    linear axis lo and hi are the least and the greatest value (None:
    there is none, or the chart gives the domain), pad what a candle's body needs beyond them
    (candle_pad), and whole says that an automatic domain is the extent
    itself, not rounded, as bins need it. On a band axis cats holds the
    categories."""
    kind: Optional[str] = None
    lo: object = None
    hi: object = None
    pad: object = 0.0
    whole: bool = False
    cats: Sequence[str] = ()


def x_extent(c: Chart, marks: list[Mark], kind: Optional[str], annots: Sequence[tuple[int, object]] = (),
             shape_x: Sequence[float] = ()) -> XExtent:
    """What the marks, whose x values are of kind (data_x_kind), ask of the
    x axis. annots are the chart's RuleX and SpanX marks with their index
    in c.marks: each must use the chart's kind of x, their values join an
    automatic time or linear domain, and on a band axis they add no
    category. They never set the kind: as in Go, a chart whose data marks
    have no x values draws no x annotations (annot_list) and accepts any
    kind for them, even with an x_domain. shape_x, the x edges of the
    shapes' drawn figures (shape_extents), join an automatic linear
    domain, and make a chart with no x values linear, as in Go (prepare
    has checked that the chart's x is not time or band). The ends of bins'
    intervals join an automatic domain too, which is then not rounded.
    With c.x_log the values are those above zero."""
    edges = [m.edges for m in marks if m.kind == 'bins' and m.edges]
    for i, a in annots:
        if (k := _x_kind(i, a, _annot_xs(a))) is not None and kind is not None and k != kind:
            what = 'xs' if isinstance(a, RuleX) else 'from_ and to'
            raise ValueError(f"{_desc(i, a)}: {what} holds {_KIND_VALUES[k]}, but the chart's x values are "
                             f'{_KIND_VALUES[kind]}')
    if kind == 'band':
        return XExtent(kind, cats=list(dict.fromkeys(v for m in marks for v in m.xs if v is not None)))
    d = c.x_domain
    if d is not None:
        dk = 'time' if isinstance(d[0], datetime) else 'linear'
        if kind not in (None, dk):
            raise ValueError(f'x domain {d!r} does not fit {kind} x values')
        return XExtent(dk)
    extra = [v for _, a in annots for v in _annot_extent(a, kind)] if kind else []
    if kind is None and shape_x:  # no x values: rules and ranges are not drawn (annot_list), shapes are
        kind = 'linear'
    if kind is None:
        return XExtent()
    extra += [e for es in edges for e in (es[0], es[-1])]
    if kind == 'linear':
        v = [f for m in marks for x in m.xs if (f := finite(x)) is not None] + extra + list(shape_x)
        if c.x_log:
            v = [f for f in v if f > 0]  # a range may start at or below zero
    else:
        v = [t for m in marks for t in m.xs if t is not None] + extra
    if not v:  # only ranges that are not drawn, or values that are missing
        return XExtent(kind)
    return XExtent(kind, min(v), max(v), candle_pad(marks, kind), bool(edges))


def x_mapper(c: Chart, e: XExtent, fit: tuple[float, float] = (0.0, 0.0)):
    """The x mapper of chart c, whose marks ask for e (None without an
    axis, or without a domain): time, linear or band, or with c.x_log a
    log one, whose domain is given or covers the values above zero
    (x_log). c.x_domain fixes a time or linear domain, with the ticks that
    align gave it, if it did (Shared); without it a candle's pad widens the data's extent. fit, a
    bubble radius and the plot's width in px, pads an automatic time
    domain so a bubble that large fits, by a duration rounded down to the
    microsecond (bubble_time_pad); an automatic linear domain is fitted to
    the bubbles in lay_out instead (bubble_fit)."""
    if e.kind == 'band':
        return X_MAPPERS['band'](e.cats)
    d = c.x_domain
    if e.kind is None or d is None and e.lo is None:
        return None
    if e.kind == 'time':
        if d is not None:
            return X_MAPPERS['time'](d, c.tz, c.heading)
        t0, t1 = _shift(e.lo, -e.pad), _shift(e.hi, e.pad)
        if fit[0] > 0:
            if t0 == t1:  # x_time's one-point widening, then the padding
                t0, t1 = _shift(t0, -timedelta(seconds=30)), _shift(t1, timedelta(seconds=30))
            by = bubble_time_pad(t1 - t0, *fit)
            t0, t1 = _shift(t0, -by), _shift(t1, by)
        return X_MAPPERS['time']((t0, t1), c.tz, c.heading)
    if c.x_log:
        return X_MAPPERS['log'](d, (e.lo, e.hi))
    if d is None:
        return X_MAPPERS['linear']((e.lo, e.hi), fixed=e.whole, pad=e.pad)
    x = X_MAPPERS['linear'](d)
    if ticks := c.shared and c.shared.ticks('x', d):
        x.step, x.frozen, x.extended = ticks.step, True, ticks.extended
    return x


_FIRST, _LAST = datetime.min.replace(tzinfo=timezone.utc), datetime.max.replace(tzinfo=timezone.utc)
_UNIX = datetime(1970, 1, 1, tzinfo=timezone.utc)


def _shift(t: datetime, by: timedelta) -> datetime:
    """t moved by by, within years 1 to 9999 UTC, as in Go."""
    try:
        return t + by
    except OverflowError:
        return _LAST if by > timedelta(0) else _FIRST


def candle_pad(marks: list[Mark], kind: str):
    """How far an automatic time or linear x domain is widened on each side
    so that a candle series' first and last bodies are whole, as in Go:
    half the smallest gap between the x values of its drawn candles (an x
    and four prices in order; candle_prices), a timedelta on a time axis
    (rounded down to the microsecond) and a number on a linear one. It is
    zero with fewer than two drawn candles or no candle. A time domain is
    the extent of every x value of every series (drawn or not) widened by
    it on each side (x_mapper); a linear one is widened only where its
    whole steps fall short (x_linear.bind). A fixed x_domain is used as
    given, so a sliding window keeps exactly the span it asks for."""
    zero = timedelta(0) if kind == 'time' else 0.0
    m = next((m for m in marks if m.kind == 'candle'), None)  # a chart holds one candle
    if m is None:
        return zero
    if kind == 'time':
        xs = sorted(x for j, x in enumerate(m.xs) if x is not None and candle_prices(m, j)[0] is not None)
    else:
        xs = sorted(f for j, x in enumerate(m.xs)
                    if (f := finite(x)) is not None and candle_prices(m, j)[0] is not None)
    if len(xs) < 2:
        return zero
    gap = min(b - a for a, b in zip(xs, xs[1:]))
    return gap // 2 if kind == 'time' else gap / 2


# ---- Stage 3a: the mark list -------------------------------------------------

@dataclass
class Point:
    """One data point of a series. v is its own value (None: missing), k the
    row key of its x (None: a missing x), base an area's lower edge (None:
    missing, or no base), and lo and hi its lower and upper edges in data
    units after stacking (hi None: not plotted). A waterfall step also has
    is_total (a total step) and total, the running total after it (None:
    a skipped step). A box's point has its summary in box (None: no box
    drawn), its median in v, and the extent of its whiskers and outliers in
    lo and hi. A candle's point has its (open, high, low, close) in ohlc
    (None: no candle drawn), its close in v, and its low and high in lo
    and hi. A bubble's point has its size (None: missing, so not plotted)
    and its radius in px, r, which plan() sets once the plot is laid out
    (capped: clamped). A cell's point is its centre, its value in v and
    its index in the grid in cell. A bullet's point is its value, and has
    its target in target (None: none), without a value too."""
    x: object
    v: Optional[float]
    k: Optional[str]
    label: str = ''
    size: Optional[float] = None
    r: float = DOT_RADIUS
    capped: bool = False  # a bubble drawn smaller than its size: clamped to a quarter of the plot
    base: Optional[float] = None
    lo: Optional[float] = None
    hi: Optional[float] = None
    px: float = 0.0
    is_total: bool = False
    total: Optional[float] = None
    box: Optional[BoxSummary] = None
    ohlc: Optional[tuple[float, float, float, float]] = None
    cell: int = -1
    symbol: str = ''  # the symbol a dot is drawn as (SYMBOLS), '' for a circle
    target: Optional[float] = None


@dataclass
class Series:
    """A data mark as the drawers see it: display name, key, slot, and its
    points with their keys (spec §4.1)."""
    mark: Mark
    kind: str
    name: str
    key: str
    slot: int
    points: list[Point]
    bar: int = 0  # position among the series of its kind: bars, or boxes, stand side by side by it
    at: dict = field(default_factory=dict)  # row key -> the plotted Points there, in data order
    prior: Optional['Series'] = None  # the second of two dumbbells: the first, which its change is from
    disorder: int = 0  # boxes: the summaries not drawn for being out of order
    css: str = ''  # the mark's author classes, normalised (author_classes)
    size_label: str = 'Size'  # bubbles: the size's part label, size_label(bubble.label)
    grid: Optional['Grid'] = None  # cells: the grid (check_cells)
    edges: Sequence = ()  # bins: the intervals' ends (check_bins)
    dropped: Dropped = field(default_factory=lambda: Dropped())  # what a log axis leaves out (drop_non_positive)

    def classes(self, hp: str) -> str:
        """A class attribute's value: the hp-* classes hp, with hp-neutral
        for the neutral level of diverging bars, then the series' author
        classes, if any (spec §3.3)."""
        if self.neutral:
            hp += ' hp-neutral'
        return f'{hp} {self.css}' if self.css else hp

    @property
    def sized(self) -> bool:
        """Whether s is a dot series with sizes: bubbles."""
        return self.kind == 'dot' and self.mark.size is not None

    @property
    def neutral(self) -> bool:
        """Whether s is the neutral level of a diverging bar chart."""
        return self.kind == 'diverging' and self.mark.neutral

    @property
    def symbol(self) -> str:
        """The symbol a dot series or a dumbbell is drawn as, for its group and its
        legend key, or '' for circles (single points' symbols leave both
        alone)."""
        return self.mark.symbol if self.mark.symbol != 'circle' else ''

    def plotted(self) -> list[Point]:
        """The plotted points, in data order."""
        return [p for p in self.points if p.hi is not None]

    def has_data(self) -> bool:
        """Whether the series shows anything: a plotted point, or a bullet's
        target or ranges, which say something without a value."""
        if self.kind == 'bullet' and any(p.k is not None and (self.mark.ranges or p.target is not None)
                                         for p in self.points):
            return True
        return bool(self.plotted())


def mark_list(marks: list[Mark], x) -> list[Series]:
    """The chart's series in mark order: display names, keys from the series
    key set, and slots: those the marks name, and the lowest free ones for
    the others, the neutral level of diverging bars last,
    so that the levels it stands between have neighbouring ones. An unnamed series (no name, or ''), as in
    the Go renderer, is shown as 'Series N' (N from 1) and keyed '#index'
    (from 0) among data marks. Two marks that name one slot are an error. Every point stays in the list, so lines can
    break at missing values. A box has one point per category, whose value
    box_edges fills in; a candle's points take its closes as values, and
    candle_edges checks its prices. A cells mark (check_cells has made
    it a CellsMark) has one point per cell, at its centre, with its value
    and its index in the grid, and a bins mark (a BinsMark, check_bins)
    one per interval, at its centre."""
    from render_el import fill_slots  # here, because it imports this module
    names = [m.name or f'Series {i + 1}' for i, m in enumerate(marks)]
    skeys = keys(m.name or f'#{i}' for i, m in enumerate(marks))
    out, before = [], {}  # before: the series of each kind so far
    order = sorted(range(len(marks)), key=lambda i: marks[i].kind == 'diverging' and marks[i].neutral)
    pins = [marks[i].slot for i in order]
    if (two := fill_slots(pins)) is not None:
        i, j = sorted(order[k] for k in two)
        raise ValueError(f'{_desc(i, marks[i])} and {_desc(j, marks[j])} are both pinned to slot {marks[i].slot}')
    slots = dict(zip(order, pins))
    for i, (m, n, sk) in enumerate(zip(marks, names, skeys)):
        pts = []
        ys = [None] * len(m.xs) if m.kind == 'box' else (m.close or ()) if m.kind == 'candle' else m.ys
        for j, (xv, yv) in enumerate(zip(m.xs, ys)):
            ok = x is not None and x.valid(xv)
            pt = Point(xv, finite(yv), x.key(xv) if ok else None)
            if m.kind == 'dot' and m.labels is not None:
                pt.label = m.labels[j] or ''
            if m.kind == 'dot' and m.size is not None and (sz := finite(m.size[j])) is not None and sz >= 0:
                pt.size = sz  # else missing: stack() leaves the point unplotted
            if m.kind == 'dot':
                own = (m.symbols[j] or '') if m.symbols is not None else ''
                pt.symbol = own or m.symbol
                if pt.symbol == 'circle':
                    pt.symbol = ''
            if m.kind == 'area' and m.base is not None:
                pt.base = finite(m.base[j])  # used only when the chart does not stack
            if m.kind == 'waterfall' and m.totals is not None:
                pt.is_total = bool(m.totals[j])
            if m.kind == 'cells':
                pt.cell = j
            if m.kind == 'bullet' and m.target is not None and ok:
                pt.target = finite(m.target[j])
            pts.append(pt)
        out.append(Series(m, m.kind, n, sk, slots[i], pts, before.get(m.kind, 0),
                          css=author_classes(m.css), grid=getattr(m, 'grid', None), edges=getattr(m, 'edges', ())))
        before[m.kind] = before.get(m.kind, 0) + 1
    if before.get('dumbbell') == 2:
        out[1].prior = out[0]
    return out


# ---- Stage 7: stacking -------------------------------------------------------

def stack(series: list[Series], on: bool) -> None:
    """Set each point's edges, lo and hi, in data units.

    Unstacked, a line or dot is its value, a bar (or an interval's, of
    bins, or a bullet's) spans zero to its value and
    an area its base (or zero) to its value; an area point whose base value
    is missing is not plotted. Stacked (on), bars stack by category,
    positive values upward from zero and negative values downward from
    zero, apart; areas stack on the areas before them in mark order,
    matching points by x key, and ignore base (as in the Go renderer). A
    series never stacks on itself: an area's totals join the pile after its
    last point (a repeated x keeps the last). A missing value adds nothing
    to its pile, and a total beyond ±MAX_VALUE is not plotted and not
    added. Lines and dots never stack; a bubble with a missing size is
    not plotted. A waterfall is its running total
    (running_total), stacked or not, a box its summary (box_edges), a
    candle its low and high (candle_edges) and a cell its centre
    (cell_edges), never stacked; diverging bars stack outward from the
    center line (render_comparisons.diverging_edges), whatever on says.

    Then each series' at lists its plotted points by row key, and a
    bullet's points that have a target alone."""
    pile: dict = {}  # area totals by x key
    pos: dict = {}  # bar totals by category, upward
    neg: dict = {}  # and downward
    if series and series[0].kind == 'diverging':  # with its own kind only (plan)
        import render_comparisons  # here, because it imports this module
        render_comparisons.diverging_edges(series)
    for s in series:
        if s.kind == 'diverging':
            continue
        if s.kind == 'waterfall':
            running_total(s)
            continue
        if s.kind == 'box':
            box_edges(s)
            continue
        if s.kind == 'candle':
            candle_edges(s)
            continue
        if s.kind == 'cells':
            cell_edges(s)
            continue
        own: dict = {}
        for pt in s.points:
            pt.lo = pt.hi = None
            if pt.v is None or pt.k is None:
                continue
            if s.kind in ('line', 'dot', 'dumbbell'):
                if s.sized and pt.size is None:
                    continue  # a bubble with no size is not plotted, as a missing y
                pt.hi = pt.v
                continue
            totals = None  # the pile this point adds to
            if s.kind == 'area' and on:
                totals = own
                lo = pile.get(pt.k, 0.0)
                hi = lo + pt.v
            elif s.kind == 'area':
                lo = pt.base if s.mark.base is not None else 0.0
                hi = pt.v
            elif on:  # a bar, or an interval's
                totals = pos if pt.v >= 0 else neg
                lo = totals.get(pt.k, 0.0)
                hi = lo + pt.v
            else:
                lo, hi = 0.0, pt.v
            if lo is None or finite(hi) is None:
                continue  # no lower edge, or a pile past ±MAX_VALUE
            pt.lo, pt.hi = lo, hi
            if totals is not None:
                totals[pt.k] = hi
        pile.update(own)
    for s in series:
        s.at = {}
        for pt in s.points:
            if pt.hi is not None or pt.target is not None:
                s.at.setdefault(pt.k, []).append(pt)


def running_total(s: Series) -> None:
    """A waterfall's edges and running totals, in step order, as in the Go
    renderer: a change step spans from the total before it to the total
    after it; a total step spans from zero to the running total, after
    adding its value when it has one (an opening balance). A step with a
    missing change (and no total), with no category, or whose total would
    pass ±MAX_VALUE is skipped: no edges and no total, and the running
    total carries over to the next step. When every value is missing,
    nothing is drawn, totals included: a subtotal of no data is not data,
    so the chart says "No data"."""
    run = 0.0
    has_value = any(pt.v is not None for pt in s.points)
    for pt in s.points:
        pt.lo = pt.hi = pt.total = None
        if not has_value:
            continue
        if pt.k is None or (pt.v is None and not pt.is_total):
            continue
        nxt = run if pt.v is None else finite(run + pt.v)
        if nxt is None:
            continue
        pt.lo, pt.hi = (0.0 if pt.is_total else run), nxt
        pt.total = run = nxt


# ---- Box summaries (part of stage 7) -------------------------------------------
#
# The algorithm is the conformance README's (marks[].samples), so that every
# server draws the same boxes and finds the same outliers: R-7 quartiles,
# Tukey's fences, and a whisker that never ends inside the box.

@dataclass
class BoxSummary:
    """One category's box: whisker ends, quartiles and median, the outliers
    in ascending order (samples with Tukey's rule only), and the count of
    valid samples (0 for a precomputed summary)."""
    low: float
    q1: float
    med: float
    q3: float
    high: float
    out: list[float] = field(default_factory=list)
    n: int = 0


def quantile7(v: Sequence[float], p: float) -> float:
    """The p-quantile of v (sorted ascending, not empty) by R's type 7, the
    default of NumPy and d3: at h = (n - 1)·p, interpolated between the
    values at ⌊h⌋ and ⌊h⌋ + 1 as v0 + (v1 - v0)·(h - ⌊h⌋), d3.quantile's
    arithmetic (and Go's)."""
    n = len(v)
    h = (n - 1) * p
    i = math.floor(h)
    if i >= n - 1:
        return v[n - 1]
    return v[i] + (v[i + 1] - v[i]) * (h - i)


def summarize(samples: Optional[Iterable], min_max: bool) -> Optional[BoxSummary]:
    """The box of samples (None: no valid sample, no box). Missing values
    (finite() is None) are ignored, and samples is not modified: one sorted
    copy is made. The quartiles are R-7; the whiskers reach the extremes
    (min_max) or, by Tukey's rule, the most extreme samples on or inside
    the fences Q1 - 1.5·IQR and Q3 + 1.5·IQR, and the samples strictly
    beyond them are outliers. A whisker never ends inside the box: with no
    sample between a fence and its quartile it ends at the quartile
    (matplotlib's rule, and Go's)."""
    v = sorted(f for s in (samples or ()) if (f := finite(s)) is not None)
    n = len(v)
    if not n:
        return None
    b = BoxSummary(v[0], quantile7(v, 0.25), quantile7(v, 0.5), quantile7(v, 0.75), v[-1], [], n)
    if min_max:
        return b
    iqr = b.q3 - b.q1
    lo_fence, hi_fence = b.q1 - TUKEY_K * iqr, b.q3 + TUKEY_K * iqr
    lo = bisect.bisect_left(v, lo_fence)  # the first sample on or above the lower fence
    hi = n
    while hi > lo and v[hi - 1] > hi_fence:
        hi -= 1
    if lo < n:
        b.low = min(v[lo], b.q1)
    if hi > 0:
        b.high = max(v[hi - 1], b.q3)
    b.out = v[:lo] + v[hi:]
    return b


def stats_summary(st: Optional[Sequence]) -> tuple[Optional[BoxSummary], bool]:
    """The box of a precomputed (low, q1, median, q3, high), and whether it
    was left out for being out of order. None, or a missing field, is no
    data (not counted as out of order)."""
    if st is None:
        return None, False
    v = [finite(f) for f in st]
    if any(f is None for f in v):
        return None, False
    if any(b < a for a, b in zip(v, v[1:])):
        return None, True
    return BoxSummary(*v), False


def box_edges(s: Series) -> None:
    """A box series' summaries, one per point (category), from its samples
    or its stats, and each drawn point's value (the median) and edges: from
    the lowest to the highest whisker end or outlier, so that the y domain
    covers both. Counts the summaries out of order in s.disorder."""
    m, s.disorder = s.mark, 0
    for j, pt in enumerate(s.points):
        pt.lo = pt.hi = pt.v = pt.box = None
        if m.stats is not None:
            b, bad = stats_summary(m.stats[j])
            s.disorder += bad
        else:
            b = summarize(m.samples[j], m.min_max)
        if b is None or pt.k is None:
            continue
        pt.box, pt.v = b, b.med
        pt.lo, pt.hi = min([b.low, *b.out[:1]]), max([b.high, *b.out[-1:]])


# ---- Candle prices (part of stage 7) ------------------------------------------

def candle_prices(m: Mark, j: int) -> tuple[Optional[tuple[float, float, float, float]], bool]:
    """Candle j's (open, high, low, close), and whether it was left out for
    being out of order: a high below its open or close, or a low above
    them, cannot be drawn and is missing (as in Go). A missing price
    (finite() is None) is no data, not counted as out of order."""
    o, h, lo, c = (finite(v[j]) for v in (m.open, m.high, m.low, m.close))
    if o is None or h is None or lo is None or c is None:
        return None, False
    if h < max(o, c) or lo > min(o, c):
        return None, True
    return (o, h, lo, c), False


def candle_edges(s: Series) -> None:
    """A candle series' prices, one set per point, and each drawn point's
    value (its close) and edges (its low and high), so that the y domain is
    the extent of the lows and highs. A candle with no x, a missing price or
    prices out of order is not drawn."""
    for j, pt in enumerate(s.points):
        pt.lo = pt.hi = pt.v = pt.ohlc = None
        prices, _ = candle_prices(s.mark, j)
        if prices is None or pt.k is None:
            continue
        pt.ohlc, pt.v = prices, prices[3]
        pt.lo, pt.hi = prices[2], prices[1]


# ---- Stage 2: y mappers ------------------------------------------------------

class y_linear:
    """A linear y axis: the given domain exactly, or the data's extent
    widened to nice ticks, with zero included when asked. An automatic
    domain the bubbles extend (bubble_fit) comes back as a given one, so
    it is not rounded again, with the first layout's step (step), so its
    ticks are the multiples of that step inside it, every first-layout
    tick among them, thinned (thin_steps) when they would sit closer than
    TICK_GAP_Y on a plot length px high. The axis of diverging bars is
    signless: its labels are magnitudes on both sides of zero."""
    signless = False
    extended = False  # past its whole steps, by bubbles: its ticks are thinned

    def __init__(self, fixed: Optional[tuple[float, float]], values: list[float], zero: bool,
                 step: Optional[float] = None, length: float = 0.0, signless: bool = False):
        self.signless = signless
        if fixed:
            y0, y1 = fixed
            if not (y0 < y1 and finite(y0) is not None and finite(y1) is not None and math.isfinite(y1 - y0)):
                raise ValueError(f'y domain {fixed!r}: y0 must be below y1, both finite')
            step = step or nice(y1 - y0, 4)
        else:
            lo, hi = (min(values), max(values)) if values else (0.0, 1.0)
            if zero:
                lo, hi = min(lo, 0.0), max(hi, 0.0)
            if lo == hi:  # widened by 1, or by a tenth when 1 is lost to rounding (1e300)
                pad = 1.0 if lo - 1 != lo else abs(lo) * 0.1
                lo, hi = (lo - pad, hi + pad) if lo else (0.0, 1.0)
            step = nice(hi - lo, 4)
            y0, y1 = math.floor(lo / step) * step, math.ceil(hi / step) * step
            if not (y0 < y1 and math.isfinite(y0) and math.isfinite(y1)):
                y0, y1, step = lo, hi, hi - lo  # float precision ran out: the extent itself
        self.y0, self.y1, self.step, self.extended = y0, y1, step, bool(fixed) and length > 0
        self.ticks = thin_steps(y0, y1, step, length, TICK_GAP_Y) if self.extended else steps(y0, y1, step)
        self.labels = [self.text(v) for v in self.ticks]

    def text(self, v: float) -> str:
        """The label of a tick at v."""
        return number(round(abs(v) if self.signless else v, 9))

    def bind(self, top: float, bottom: float) -> None:
        """Bind to the plot's edges: the pixels of y1 and of y0, in a
        horizontal chart the right edge and the left one."""
        self.top, self.bottom = top, bottom

    def py(self, v: float) -> float:
        return _clamp_px(self.bottom - (v - self.y0) / (self.y1 - self.y0) * (self.bottom - self.top))

    def clamp(self, v: float) -> float:
        return min(max(v, self.y0), self.y1)

    def inside(self, v: float) -> bool:
        return self.y0 <= v <= self.y1

    def attr(self) -> str:
        return f'linear {number(self.y0)} {number(self.y1)}'

    def describe(self, unit: str) -> str:
        return f'Y axis {number(round(self.y0, 9))} to {number(round(self.y1, 9))}{unit}.'


class y_log(y_linear):
    """A log y axis (spec §4.2, "log"): the given domain exactly, or the
    values' extent rounded outward to 1, 2 or 5 times a power of ten
    (log_domain). length is the plot's height in px, which decides how many
    ticks fit: about one per 50 px, their labels TICK_GAP_Y apart or more.
    Values at or below zero never reach it (drop_non_positive) but as the
    start of a SpanY, which lies below everything."""

    def __init__(self, fixed: Optional[tuple[float, float]], values: list[float], length: float):
        self.y0, self.y1 = check_log_domain('y', fixed) if fixed else log_domain(values)
        self.l0, self.l1 = log10(self.y0), log10(self.y1)
        self.ticks = clear_log_ticks(self.y0, self.y1, max(2, math.floor(length / 50 + 0.5)),
                                     lambda v: (log10(v) - self.l0) / (self.l1 - self.l0) * length,
                                     lambda a, b: TICK_GAP_Y)
        self.labels = [log_label(self.y0, self.y1, v) for v in self.ticks]

    def py(self, v: float) -> float:
        if not v > 0:
            return MAX_PX if self.bottom > self.top else -MAX_PX  # to the left in a horizontal chart
        return _clamp_px(self.bottom - (log10(v) - self.l0) / (self.l1 - self.l0) * (self.bottom - self.top))

    def attr(self) -> str:
        return f'log {number(self.y0)} {number(self.y1)}'

    def describe(self, unit: str) -> str:
        return f'Y axis {_log_range(self.y0, self.y1)}{unit}, log scale.'


Y_MAPPERS = {'linear': y_linear, 'log': y_log}


# What a log axis leaves out (part of stage 7, but before it: everything
# after sees a value at or below zero as any other missing value).

@dataclass
class Dropped:
    """What a log axis leaves out of a series, for the description
    (_describe_dropped): only what a linear axis would have drawn."""
    x: int = 0  # points whose x is at or below zero
    y: list = field(default_factory=list)  # the xs of points whose y alone is, or a price of a candle
    samples: int = 0  # a box's samples there
    stats: int = 0  # and its summaries that reach there


def _off(v) -> bool:
    """Whether v is a valid value with no place on a log axis."""
    return (f := finite(v)) is not None and f <= 0


def _box_off(m: Mark) -> tuple[Mark, Dropped]:
    """A box without its samples at or below zero, so that its quartiles,
    whiskers and count are those of the rest, and without the summaries
    that reach there."""
    drop = Dropped()
    if m.stats is not None:
        stats = list(m.stats)
        for j, st in enumerate(stats):
            b, _ = stats_summary(st)
            if b is not None and b.low <= 0:
                stats[j] = None
                drop.stats += 1
        return replace(m, stats=stats), drop
    samples = [None if vs is None else list(vs) for vs in m.samples or ()]
    for j, vs in enumerate(samples):
        if vs is not None:
            samples[j] = [v for v in vs if not _off(v)]
            drop.samples += len(vs) - len(samples[j])
    return replace(m, samples=samples), drop


def drop_non_positive(m: Mark, x: bool, y: bool) -> tuple[Mark, Dropped]:
    """Mark m with every value at or below zero on a log axis (x, y) made a
    missing one, in copies of its columns, and what that left out, as Go's
    dropNonPositive. A candle goes when its lowest price does; one out of
    order stays that."""
    if y and m.kind == 'box':
        return _box_off(m)
    drop, n = Dropped(), len(m.xs)
    xs, ys = list(m.xs), list(m.ys)
    sized = [m.size is None or ((s := finite(m.size[j])) is not None and s >= 0) for j in range(n)]
    if x:
        for j, v in enumerate(xs):
            if _off(v):
                xs[j] = None
                based = m.base is None or finite(m.base[j]) is not None
                drop.x += finite(ys[j]) is not None and sized[j] and based
    if y and m.kind == 'candle':
        low = list(m.low)
        for j, v in enumerate(xs):
            if candle_prices(m, j)[0] is not None and low[j] <= 0:
                low[j] = None
                if v is not None:
                    drop.y.append(v)
        return replace(m, xs=xs, low=low), drop
    if y:
        for j, v in enumerate(ys):
            if _off(v):
                ys[j] = None
                if xs[j] is not None and sized[j]:
                    drop.y.append(xs[j])
    return replace(m, xs=xs, ys=ys), drop


def _annot_off(a, x: bool, y: bool):
    """An annotation with what has no place on a log axis missing: a RuleX's
    values, a SpanX's and a SpanY's ranges that end at or below zero. A
    range that only starts there keeps its start: it is drawn from the edge
    of the plot."""
    if x and isinstance(a, RuleX):
        return replace(a, xs=[None if _off(v) else v for v in a.xs])
    if x and isinstance(a, SpanX):
        return replace(a, to=[None if _off(v) else v for v in a.to])
    if y and isinstance(a, SpanY) and _off(a.to):
        return replace(a, to=None)
    return a


def _describe_dropped(p: Plan) -> str:
    """The description's sentences on what a log axis left out, as Go's
    describeDropped writes them ("2 values at or below zero are not
    shown."), or ''. A point left out for its y counts only when its x is
    in the x domain, as it would have had no row either."""
    points = candles = samples = stats = 0
    for s in p.series:
        n = s.dropped.x + sum(p.x.inside(v) for v in s.dropped.y)
        points, candles = (points, candles + n) if s.kind == 'candle' else (points + n, candles)
        samples += s.dropped.samples
        stats += s.dropped.stats
    out = ''
    for n, one, many in (
        (points, 'value at or below zero is not shown', 'values at or below zero are not shown'),
        (candles, 'candle with a price at or below zero is not shown',
         'candles with a price at or below zero are not shown'),
        (samples, 'sample at or below zero is left out', 'samples at or below zero are left out'),
        (stats, 'summary with a value at or below zero is not shown',
         'summaries with a value at or below zero are not shown'),
    ):
        if n:
            out += f' {n} {one if n == 1 else many}.'
    return out


LOG_Y_REFUSES = {'bar': 'bars', 'bullet': 'bullets', 'area': 'areas', 'waterfall': 'waterfalls', 'bins': 'bins',
                 'diverging': 'diverging bars'}


def _check_log(c: Chart, marks: list[Mark], annots: Sequence[tuple[int, object]], kind: Optional[str]) -> None:
    """That every mark can be drawn on the axes that are log ones, as Go's
    checkLog: a log y takes marks that are positions (lines, dots, boxes,
    candles, dumbbells), not lengths from a zero it does not have; a log x takes
    lines, areas (which fill along y) and dots over numbers, not candles or
    bins, whose even widths it would not draw evenly; cells, shapes and
    equal_scale need linear axes. kind is the data's kind of x, before
    anything is dropped, so that a live chart does not fail on its first
    point."""
    if not (c.x_log or c.y_log):
        return
    axis = 'x' if c.x_log else 'y'
    if c.equal_scale:
        raise ValueError(f'equal_scale needs linear axes, but the chart has {axis}_log')
    if c.x_log and kind in ('time', 'band'):
        raise ValueError(f"x_log needs numbers for x, but the chart's x values are {_KIND_VALUES[kind]}")
    for i, m in enumerate(marks):
        if c.y_log and m.kind in LOG_Y_REFUSES:
            raise ValueError(f'{_desc(i, m)}: {LOG_Y_REFUSES[m.kind]} need a linear y axis; a log axis has no zero')
        if m.kind == 'cells':
            raise ValueError(f'{_desc(i, m)}: cells need a linear {axis} axis; a log axis would not draw them even')
        if c.x_log and m.kind in ('candle', 'bins'):
            what = {'candle': 'candles', 'bins': 'bins'}[m.kind]
            raise ValueError(f'{_desc(i, m)}: {what} need a linear x axis; a log axis would not draw them evenly wide')
    for i, a in annots:
        if isinstance(a, Shape):
            raise ValueError(f'{_desc(i, a)}: a shape needs linear axes, but the chart has {axis}_log')


# ---- Stage 4a: the mode chooser and what each mode hovers --------------------

def choose_mode(kinds: set[str], band: bool = False, horizontal: bool = False) -> str:
    """The hover mode of spec §3.5: el in a horizontal chart, whose rows run
    down it; otherwise band if the chart has a bar, a bullet, a
    waterfall, a box, a dumbbell or a diverging bar, or a candle on a band axis (band: the x axis is a
    band axis); otherwise x if it has a line, an area, bins or a candle, or no
    data marks; otherwise (only dots and cells) xy."""
    if horizontal:
        return 'el'
    if kinds & ONCE_PER_CATEGORY or ('candle' in kinds and band):
        return 'band'
    if not kinds or kinds & {'line', 'area', 'candle', 'bins'}:
        return 'x'
    return 'xy'


@dataclass
class Row:
    """One hover row of modes x and band, or a horizontal chart's of mode el
    (spec §3.5): its heading, key, position on the x axis and, for each series, its plotted points there in data order
    (empty: no value)."""
    t: str
    k: str
    px: float
    points: list[list[Point]]


def rows_band(series: list[Series], x: x_band) -> list[Row]:
    """Every category is a row, in axis order."""
    return [Row(cat, cat, x.centre(i), [s.at.get(cat, []) for s in series]) for i, cat in enumerate(x.cats)]


def rows_x(series: list[Series], x) -> list[Row]:
    """Every x inside the domain where some series has a value, in axis
    order. Points outside the domain (the overscan point of a sliding
    window, spec §4.4) are drawn, clipped, but have no row (§3.5). An
    interval of bins has one at its centre even when no series has a value
    there, so the pointer over it does not read its neighbour, and it is
    headed by the interval (bin_headings); at any other x bins read the
    interval that holds it (bin_at), so that a row does not say it is
    missing over a drawn bar."""
    at: dict = {}
    heads: dict = {}
    if (b := next((s for s in series if s.kind == 'bins' and s.points), None)) is not None:
        heads = dict(zip((pt.k for pt in b.points), bin_headings(b, x)))
        at = {pt.k: pt for pt in b.points if x.inside(pt.x)}
    for s in series:
        for k, pts in s.at.items():
            if k not in at and x.inside(pts[0].x):
                at[k] = pts[0]
    cols = sorted(at.values(), key=lambda p: x.order(p.x))
    return [Row(heads.get(p.k) or x.heading(p.x), p.k, x.px(p.x),
                [s.at.get(p.k) or (bin_at(s, p.x) if s.kind == 'bins' else []) for s in series]) for p in cols]


def points_xy(series: list[Series], x) -> list[tuple[Series, Point]]:
    """Mode xy: every plotted point inside the x domain, series by series in
    mark order and in data order within a series (§3.5)."""
    return [(s, p) for s in series for p in s.plotted() if x.inside(p.x)]


# ---- The plan: every number the writers need --------------------------------------

@dataclass
class Plan:
    c: Chart
    series: list[Series]
    rules: list[Rule]
    mode: str
    x: object  # an x mapper, or None when the chart has no x values
    y: y_linear
    left: float
    top: float
    right: float
    bottom: float
    rows: list[Row]  # modes x and band, and mode el
    points: list[tuple[Series, Point]]  # mode xy
    fmt: Callable[[Optional[float]], str]
    annots: list[Annot] = field(default_factory=list)  # the drawn annotations, in mark order (annot_list)
    # The chart has RuleX, SpanX, SpanY or Shape marks other than shapes
    # with over: it writes g.hp-annot.
    has_annots: bool = False
    has_overlay: bool = False  # the chart has a Shape with over: it writes g.hp-overlay
    bubble_max: float = 0.0  # the size drawn at the bubble radius (bubble_max): 0 when every size is 0
    # The height of the legend in px, 0 for none: one row for two or more
    # series or for cells, and what a bullet's keys need.
    legend: int = 0
    keys: list = field(default_factory=list)  # a legend that wraps, placed (render_ranges.legend, render_comparisons.legend)
    clip: float = CLIP_PAD  # how far the clip rect overhangs the plot (_clip)
    ends: list = field(default_factory=list)  # the labels of lines with end_labels (render_comparisons.end_labels)
    frame: tuple[float, float, float, float] = (0.0, 0.0, 0.0, 0.0)  # the plot before equal_scale shrank it

    @property
    def turn(self) -> bool:
        """Whether the axes are exchanged (Chart.horizontal)."""
        return self.c.horizontal

    def at(self, k: float, v: float) -> tuple[float, float]:
        """The point at pixel k of the x axis and pixel v of the y axis, as
        (x, y) on the screen."""
        return (v, k) if self.turn else (k, v)


class Pen:
    """A path drawn by the chart's axes, not the screen's (Go's axisPath):
    key moves along the x axis and value along the y axis, whichever way
    each runs."""

    def __init__(self, turn: bool):
        self.d, self.turn = '', turn

    def move(self, k: float, v: float) -> 'Pen':
        x, y = (v, k) if self.turn else (k, v)
        self.d += f'M{num(x)},{num(y)}'
        return self

    def key(self, k: float) -> 'Pen':
        self.d += ('V' if self.turn else 'H') + num(k)
        return self

    def value(self, v: float) -> 'Pen':
        self.d += ('H' if self.turn else 'V') + num(v)
        return self

    def close(self) -> 'Pen':
        self.d += 'Z'
        return self


def _check_box(i: int, m: Mark) -> None:
    """A box's input, as Go checks it: exactly one of samples and stats (an
    empty box, with no categories, may give neither), one entry per
    category, each entry of samples a list of values (or None) and each of
    stats five values (or None). Its ys are not read."""
    n = len(m.xs)
    if (m.samples is not None and m.stats is not None) or (m.samples is None and m.stats is None and n):
        raise ValueError(f'{_desc(i, m)}: set one of samples and stats')
    for what, entries in (('samples', m.samples), ('stats', m.stats)):
        if entries is not None and len(entries) != n:
            raise ValueError(f'{_desc(i, m)}: {what} has {len(entries)} values but xs has {n}')
    for j, e in enumerate(m.samples or ()):
        if e is not None and (isinstance(e, (str, bytes)) or not hasattr(e, '__iter__')):
            raise ValueError(f'{_desc(i, m)}: samples entry {j} is not a list of values')
    for j, e in enumerate(m.stats or ()):
        if e is not None and (isinstance(e, (str, bytes)) or not hasattr(e, '__len__') or len(e) != 5):
            raise ValueError(f'{_desc(i, m)}: stats entry {j} is not five values (low, q1, median, q3, high)')


def _check_symbols(i: int, m: Mark) -> None:
    """A mark's symbol and symbols, as Go checks them: only on dots without
    sizes, one per point, each a name of SYMBOL_NAMES or '', also for a
    point that is not drawn. A dumbbell takes one symbol for all."""
    if not m.symbol and m.symbols is None:
        return
    if m.kind != 'dot' and (m.kind != 'dumbbell' or m.symbols is not None):
        raise ValueError(f'{_desc(i, m)}: symbol and symbols are for dots only, and symbol for dumbbells')
    if m.size is not None:
        raise ValueError(f'{_desc(i, m)}: symbol and symbols cannot be combined with size (a bubble is a circle)')
    if m.symbols is not None and len(m.symbols) != len(m.ys):
        raise ValueError(f'{_desc(i, m)}: {len(m.symbols)} symbols but {len(m.ys)} y values')
    named = [('symbol', m.symbol)] + [(f'symbols[{j}]', n) for j, n in enumerate(m.symbols or ())]
    for what, name in named:
        if name and name not in SYMBOL_NAMES:
            raise ValueError(f'{_desc(i, m)}: {what} {name!r} is not a symbol ({", ".join(SYMBOL_NAMES)})')


def _clip(series: list[Series]) -> float:
    """How far the clip rect overhangs the plot on every side, as Go's
    setClip: CLIP_PAD, or as much as shows a dot on the plot's edge whole
    when a dot mark names a symbol that reaches farther than its circle
    (its farthest corner and 2 px of ring), or for a dumbbell's larger
    dots, at most MAX_CLIP. A symbol
    counts even on a point that is not drawn, so that the clip stays put
    as a live chart's points come and go. Beside bins, with no plain dots,
    it is BIN_CLIP."""
    if any(s.kind == 'bins' for s in series) and not any(s.kind == 'dot' and not s.sized or s.mark.points for s in series):
        return BIN_CLIP
    return max(CLIP_PAD, min(max([DOT_RADIUS, *(dot_reach(s) for s in series)]) + 2, MAX_CLIP))


def dot_reach(s: Series) -> float:
    """How far a dot of s reaches from its centre: its radius, or the
    farthest corner of its symbols; 0 for a mark without dots."""
    if s.kind not in ('dot', 'dumbbell'):
        return 0
    r = DUMBBELL_RADIUS if s.kind == 'dumbbell' else DOT_RADIUS
    return max([r, *(r * SYMBOLS[n].reach for n in (s.mark.symbol, *(pt.symbol for pt in s.points)) if n in SYMBOLS)])


def _check_annot(i: int, a) -> None:
    """A RuleX's, SpanX's, SpanY's or Shape's input, as Go checks it: as
    many to values and labels (when given) as from_ values, or labels as
    xs, a string label, figures made by the shape_* functions, and author
    classes as a Mark's. Its values are data: missing, non-finite or
    reversed ones are not drawn, never an error. plan() checks the x
    kind, which needs the chart's."""
    _check_css(i, a)
    if isinstance(a, Shape):
        if not isinstance(a.label, str):
            raise ValueError(f'{_desc(i, a)}: label {a.label!r} is not a string')
        for j, f in enumerate(a.figures):
            if not (isinstance(f, Figure) and len(f.values) == FIGURE_SIZES.get(f.kind, -1)):
                raise ValueError(f'{_desc(i, a)}: figures[{j}] is not a figure (use shape_line, shape_circle, '
                                 'shape_arc or shape_rect)')
        return
    if isinstance(a, SpanY):
        if not isinstance(a.label, str):
            raise ValueError(f'{_desc(i, a)}: label {a.label!r} is not a string')
        return
    n, first = (len(a.xs), 'xs') if isinstance(a, RuleX) else (len(a.from_), 'from_')
    if isinstance(a, SpanX) and len(a.to) != n:
        raise ValueError(f'{_desc(i, a)}: to has {len(a.to)} values but from_ has {n}')
    if a.labels is not None and len(a.labels) != n:
        raise ValueError(f'{_desc(i, a)}: labels has {len(a.labels)} values but {first} has {n}')


def _check_candle(i: int, m: Mark) -> None:
    """A candle's input, as Go checks it: one open, high, low and close per
    x value. Its ys are not read; plan() checks that each x value appears
    once, which needs the x mapper."""
    n = len(m.xs)
    for what in ('open', 'high', 'low', 'close'):
        got = len(getattr(m, what) or ())
        if got != n:
            raise ValueError(f'{_desc(i, m)}: {what} has {got} values but xs has {n}')


def _show(v) -> str:
    """A number in an error message: in the number form when finite."""
    f = finite(v)
    return number(f) if f is not None else repr(v)


def _check_bubble(b: Bubble) -> None:
    """The chart's bubble scale, as Go checks it (whether or not a dot has
    sizes): max 0 (automatic) or a positive finite number, radius 0 (20) or
    1 to 1000."""
    mx, rd = finite(b.max), finite(b.radius)
    if isinstance(b.max, bool) or mx is None or mx < 0:
        raise ValueError(f'bubble.max {_show(b.max)} is not a positive finite number')
    if isinstance(b.radius, bool) or rd is None or (rd != 0 and not 1 <= rd <= 1000):
        raise ValueError(f'bubble.radius {_show(b.radius)} is out of range (1 to 1000)')
    if not isinstance(b.label, str) or not isinstance(b.unit, str):
        raise ValueError('bubble.label and bubble.unit are strings')


def _layout(c: Chart, x, y: y_linear, legend: int) -> tuple[float, float, float, float]:
    """The plot rectangle (§4.2), as (left, top, right, bottom): room for
    the y tick labels on the left, the x tick labels below and, when it
    draws one (legend, its height), a legend above. A time or
    linear axis keeps room on the right for a tick label centred on the
    edge."""
    import render_frame  # here, because it imports this module
    W, H = c.width, c.height
    L = min(max((len(s) for s in y.labels), default=0) * 7 + 12, W * 0.4)
    R = W - (x.room if x else 12)
    T = 8 + legend
    B = H - 22  # T and B as _plot_height counts on
    if not (L < R and T < B):
        raise ValueError(f'{W} x {H} is too small to draw a plot')
    return render_frame.hold_box(c, (L, T, R, B))


def _plot_height(c: Chart, legend: int) -> float:
    """The plot's height in px, which depends on the chart's, its least
    margins and the legend only, so that a log y axis can choose its ticks before _layout."""
    import render_frame  # here, because it imports this module
    _, top, _, bottom = render_frame.hold_box(c, (0, 8 + legend, c.width, c.height - 22))
    return bottom - top


def bubble_max(c: Chart, series: list[Series]) -> float:
    """The size drawn at the bubble radius: c.bubble.max, or when it is 0
    the largest drawn size of every dot series with sizes (0 when there is
    none, or every size is 0: then every radius is 0)."""
    return c.bubble.max or max((pt.size for s in series if s.sized for pt in s.plotted()), default=0.0)


def bubble_radius(c: Chart, mx: float, size: float) -> float:
    """The radius in px of a bubble of size, before the clamp: the area
    grows with the size, so the radius with its square root."""
    return (c.bubble.radius or BUBBLE_RADIUS) * math.sqrt(size / mx) if mx > 0 else 0.0


def bubble_fit(n0: float, n1: float, length: float, bubbles: Sequence[tuple[float, float]],
               hold_zero: bool = True, again: bool = False) -> Optional[tuple[float, float]]:
    """The domain an automatic linear axis takes so its bubbles fit, or
    None to keep [n0, n1], the domain the first layout drew (after the
    zero rules, the one-point widening and the rounding to whole steps).
    length is that layout's plot length in px along the axis, and bubbles
    holds each drawn bubble's (value on the axis, radius in px), every
    radius above 0.

    With S = n1 − n0, the domain is kept when every bubble fits it:
    v − r·S/length >= n0 and v + r·S/length <= n1. Otherwise, with R the
    largest radius, it becomes [min(n0, v − r·S/(length − 2R)), max(n1,
    v + r·S/(length − 2R))] over the bubbles, each evaluated left to right
    (r·S first) as in Go and Node; it never crosses zero (n0 >= 0 keeps
    the low end at or above 0, n1 <= 0 the high end at or below 0, and a
    bubble at that edge is cut; bubble_fit_log, whose decades have no zero
    to stop at, turns that off with hold_zero). A bubble cut there does not
    fit, but asks nothing of a domain that was fitted to bubbles before
    (again). It is not rounded again: its ticks
    stay on the first layout's step (plan). The clamp keeps R at most a
    quarter of the plot's shorter side, so length − 2R >= length / 2.
    None too when the result is not an increasing domain of valid values
    (finite, within ±MAX_VALUE), or is [n0, n1] itself."""
    if not bubbles:
        return None
    s = n1 - n0
    cut0, cut1 = (again and hold_zero and n == 0 for n in (n0, n1))  # ends that cannot move
    if all((cut0 or v - r * s / length >= n0) and (cut1 or v + r * s / length <= n1) for v, r in bubbles):
        return None
    big = max(r for _, r in bubbles)
    lo = min(n0, min(v - r * s / (length - 2 * big) for v, r in bubbles))
    hi = max(n1, max(v + r * s / (length - 2 * big) for v, r in bubbles))
    if n0 >= 0 and hold_zero:
        lo = max(lo, 0.0)
    if n1 <= 0 and hold_zero:
        hi = min(hi, 0.0)
    if not (finite(lo) is not None and finite(hi) is not None and lo < hi and math.isfinite(hi - lo)):
        return None
    return None if (lo, hi) == (n0, n1) else (lo, hi)


def bubble_fit_log(n0: float, n1: float, length: float,
                   bubbles: Sequence[tuple[float, float]]) -> Optional[tuple[float, float]]:
    """bubble_fit on a log axis (Go's bubbleFitLog): the same rule in
    decades, so that a radius is the same distance wherever a bubble lies.
    An end it moves is rounded outward to three significant digits."""
    l0, l1 = log10(n0), log10(n1)
    fit = bubble_fit(l0, l1, length, [(log10(v), r) for v, r in bubbles], hold_zero=False)
    if fit is None:
        return None
    lo = min(n0, _round_out(_ten_to(fit[0]), False)) if fit[0] < l0 else n0
    hi = max(n1, _round_out(_ten_to(fit[1]), True)) if fit[1] > l1 else n1
    if not lo > 0 or finite(hi) is None or (lo, hi) == (n0, n1):
        return None
    return lo, hi


def _ten_to(e: float) -> float:
    """10**e, inf past what a float holds."""
    try:
        return 10.0 ** e
    except OverflowError:
        return math.inf


def _round_out(v: float, up: bool) -> float:
    """v > 0 rounded to three significant digits, up or down; v itself where
    a float has too few digits for that, or past MAX_VALUE."""
    if not 1e-300 < v <= MAX_VALUE:
        return v
    e = math.floor(math.log10(v)) - 2
    m = math.floor(v / 10.0 ** e)
    if up:  # the division may be off by its last bit: start one below, or above
        m -= 1
        while _pow10_of(m, e) < v:
            m += 1
    else:
        m += 1
        while _pow10_of(m, e) > v:
            m -= 1
    return _pow10_of(m, e)


def bubble_time_pad(span: timedelta, r: float, length: float) -> timedelta:
    """How far each end of an automatic time domain of duration span moves
    out so a bubble of radius r px fits a plot length px long: span·r /
    (length − 2r), computed exactly and rounded down to the microsecond
    (Go: to the nanosecond)."""
    den = length - 2 * r
    if not (r > 0 and den > 0 and math.isfinite(den)):
        return timedelta(0)
    us = Fraction(span // timedelta(microseconds=1)) * Fraction(r) / Fraction(den)
    return timedelta(microseconds=math.floor(us))


def _check_id(c: Chart) -> None:
    """The chart's id, safe afterwards in attributes and url(#...)."""
    if not _ID.fullmatch(c.id):
        raise ValueError(f'chart id {c.id!r}: use ASCII letters, digits, "-", "_", ":" and "."')


@dataclass
class Draft:
    """A chart checked but not laid out (prepare): its series, and what
    they ask of its axes. lay_out draws it from there, and render_align
    reads what a chart asks alone, and writes what the charts of a figure
    ask together, between the two."""
    c: Chart
    series: list[Series]
    rules: list[Rule]
    annots: list[tuple[int, object]]
    fmt: Callable[[Optional[float]], str]
    mode: str
    x: XExtent
    lo: Optional[float]  # the least and the greatest value the y domain holds, None without any
    hi: Optional[float]
    zero: bool  # the y domain holds zero
    centered: bool  # it reaches as far below zero as above
    has_x: bool  # its marks have x values, without which x annotations are not drawn
    fit_x: bool  # bubbles may widen the domain, which the caller has not fixed
    fit_y: bool
    fitted: bool = False  # they have been, to those of several charts (render_align)


def plan(c: Chart) -> Plan:
    """Validate c and lay it out: scales, series, plot rectangle and rows."""
    return lay_out(prepare(c))


def prepare(c: Chart) -> Draft:
    """Validate c, and read from its marks the series and their extents."""
    import render_el
    import render_frame
    import render_comparisons  # here, because they import this module
    import render_ranges
    import render_rows
    _check_id(c)
    render_rows.check_horizontal(c)
    marks = [m for m in c.marks if isinstance(m, (Mark, Cells, Bins, Bullet))]
    rules = [m for m in c.marks if isinstance(m, Rule)]
    annots = [(i, m) for i, m in enumerate(c.marks) if isinstance(m, ANNOTATIONS)]
    if len(marks) + len(rules) + len(annots) != len(c.marks):
        raise ValueError('marks: draw Mark, Cells, Bins, Bullet, Rule, RuleX, SpanX, SpanY and Shape values')
    for i, a in annots:
        _check_annot(i, a)
    if len(marks) > MAX_SERIES:
        raise ValueError(f'{len(marks)} series: at most {MAX_SERIES}')
    render_frame.margins(c)
    for i, m in enumerate(marks):
        render_el.check_slot(i, m)
        if isinstance(m, Cells):  # from here on a CellsMark: one point per cell, at its centre
            _check_css(i, m)
            marks[i] = check_cells(i, m, c)
            continue
        if isinstance(m, Bins):  # and a BinsMark: one point per interval, at its centre
            _check_css(i, m)
            marks[i] = check_bins(i, m)
            continue
        if isinstance(m, Bullet):  # and a BulletMark
            marks[i] = render_ranges.check_bullet(i, m)
            continue
        if m.kind not in KINDS:
            raise ValueError(f'{_desc(i, m)}: the kind is one of {", ".join(KINDS)}')
        _check_css(i, m)
        if m.size is not None and m.kind != 'dot':
            raise ValueError(f'{_desc(i, m)}: size is for dots only')
        if (m.points or m.end_labels) and m.kind != 'line':
            raise ValueError(f'{_desc(i, m)}: points and end_labels are for lines only')
        if m.end_labels and _x_kind(i, m) in ('time', 'linear'):
            raise ValueError(f'{_desc(i, m)}: end_labels needs categories for x')
        if m.neutral and m.kind != 'diverging':
            raise ValueError(f'{_desc(i, m)}: neutral is for diverging bars only')
        _check_symbols(i, m)
        if m.kind == 'box':
            _check_box(i, m)
            continue
        if m.kind == 'candle':
            _check_candle(i, m)
            continue
        if len(m.xs) != len(m.ys):
            raise ValueError(f'{_desc(i, m)}: {len(m.xs)} x values but {len(m.ys)} y values')
        for extra in ('labels', 'base', 'totals'):
            if getattr(m, extra) is not None and len(getattr(m, extra)) != len(m.ys):
                raise ValueError(f'{_desc(i, m)}: {len(getattr(m, extra))} {extra} but {len(m.ys)} y values')
        if m.size is not None and len(m.size) != len(m.xs):
            raise ValueError(f'{_desc(i, m)}: size has {len(m.size)} values but xs has {len(m.xs)}')
    _check_bubble(c.bubble)
    # As in the Go renderer: a waterfall is its chart's only data mark (rules
    # may join it). The later of two marks that cannot share is named first.
    if (wf := next((i for i, m in enumerate(marks) if m.kind == 'waterfall'), None)) is not None:
        for i, m in enumerate(marks):
            if i == wf:
                continue
            if m.kind == 'waterfall':
                raise ValueError(f'{_desc(i, m)}: a chart holds at most one waterfall; use small multiples')
            a, b = max(i, wf), min(i, wf)
            raise ValueError(f'{_desc(a, marks[a])} cannot share a chart with {_desc(b, marks[b])}: '
                             'a waterfall shares a chart only with rules')
    # And so is a bullet, whose ranges lie behind the whole chart.
    if (bl := next((i for i, m in enumerate(marks) if m.kind == 'bullet'), None)) is not None and len(marks) > 1:
        i = next(i for i in range(len(marks)) if i != bl)
        if marks[i].kind == 'bullet':
            raise ValueError(f'{_desc(i, marks[i])}: a chart holds at most one bullet; use small multiples')
        a, b = max(i, bl), min(i, bl)
        raise ValueError(f'{_desc(a, marks[a])} cannot share a chart with {_desc(b, marks[b])}: '
                         'a bullet shares a chart only with annotations')
    # And a box shares a chart only with other boxes and rules.
    if (bx := next((i for i, m in enumerate(marks) if m.kind == 'box'), None)) is not None:
        for i, m in enumerate(marks):
            if m.kind != 'box':
                a, b = max(i, bx), min(i, bx)
                raise ValueError(f'{_desc(a, marks[a])} cannot share a chart with {_desc(b, marks[b])}: '
                                 'a box shares a chart only with other boxes and rules')
    # And so do dumbbells and diverging bars, over the same categories.
    marks = render_comparisons.check(marks)
    # And a chart holds one candle, which shares it only with lines and rules.
    if (cd := next((i for i, m in enumerate(marks) if m.kind == 'candle'), None)) is not None:
        for i, m in enumerate(marks):
            if i == cd or m.kind == 'line':
                continue
            if m.kind == 'candle':
                raise ValueError(f'{_desc(i, m)}: a chart holds at most one candle; use small multiples')
            a, b = max(i, cd), min(i, cd)
            raise ValueError(f'{_desc(a, marks[a])} cannot share a chart with {_desc(b, marks[b])}: '
                             'a candle shares a chart only with lines and rules')
    # And a chart holds one cells mark, which shares it only with dots and
    # annotations (ADR 0008).
    if (cl := next((i for i, m in enumerate(marks) if m.kind == 'cells'), None)) is not None:
        for i, m in enumerate(marks):
            if i == cl or m.kind == 'dot':
                continue
            if m.kind == 'cells':
                raise ValueError(f'{_desc(i, m)}: a chart holds at most one cells mark; use small multiples')
            a, b = max(i, cl), min(i, cl)
            raise ValueError(f'{_desc(a, marks[a])} cannot share a chart with {_desc(b, marks[b])}: '
                             'cells share a chart only with dots and annotations')
    # And bins share theirs with each other, on the same edges, and with
    # lines, areas, dots and annotations.
    if (bn := next((i for i, m in enumerate(marks) if m.kind == 'bins'), None)) is not None:
        drawn = next((i for i, m in enumerate(marks) if m.kind == 'bins' and m.edges), None)
        for i, m in enumerate(marks):
            if m.kind == 'bins':
                if m.edges and m.edges != marks[drawn].edges:
                    raise ValueError(f"{_desc(i, m)}: edges differ from mark {drawn}'s; bins in one chart share their "
                                     'edges')
            elif m.kind not in ('line', 'area', 'dot'):
                a, b = max(i, bn), min(i, bn)
                raise ValueError(f'{_desc(a, marks[a])} cannot share a chart with {_desc(b, marks[b])}: '
                                 'bins share a chart only with other bins, lines, areas, dots and annotations')

    def fmt(v: Optional[float]) -> str:
        return DASH if v is None else number(shown(c, v)) + c.unit

    # Cells, shapes and equal_scale need a linear x: numbers, or no x values
    # yet (a shot map before its first shot), as Go checks them, cells
    # first, then shapes.
    shapes = [a for _, a in annots if isinstance(a, Shape)]
    kind = data_x_kind(marks)
    if (cats := render_frame.cat_list(c)) is not None:
        render_frame.check_kinds(marks)
        kind = 'band'
    elif kind is None and c.shared:
        kind = c.shared.kind
    if kind is None and c.x_domain is not None and isinstance(c.x_domain[0], datetime):
        kind = 'time'
    if c.horizontal:
        kind = 'band'  # before its first category too
    if cl is not None and kind in ('time', 'band'):
        raise ValueError(f"{_desc(cl, marks[cl])}: cells need numbers for x, but the chart's x values are "
                         f'{_KIND_VALUES[kind]}')
    if shapes and kind in ('time', 'band'):
        i = next(i for i, a in annots if isinstance(a, Shape))
        raise ValueError(f"{_desc(i, shapes[0])}: a shape needs numbers for x, but the chart's x values are "
                         f'{_KIND_VALUES[kind]}')
    if c.equal_scale:
        if c.x_domain is None or c.y_domain is None:
            raise ValueError('equal_scale needs x_domain and y_domain')
        if kind in ('time', 'band'):
            raise ValueError(f"equal_scale needs numbers for x, but the chart's x values are {_KIND_VALUES[kind]}")
    _check_log(c, marks, annots, kind)
    if cats is not None:
        _check_once(marks, X_MAPPERS['band'](cats))
        marks = render_frame.use_list(marks, cats)
    # On a log axis a value at or below zero is missing from here on.
    dropped = [Dropped() for _ in marks]
    if c.x_log or c.y_log:
        for i, m in enumerate(marks):
            marks[i], dropped[i] = drop_non_positive(m, c.x_log, c.y_log)
        annots = [(i, _annot_off(a, c.x_log, c.y_log)) for i, a in annots]
        rules = [r for r in rules if not (c.y_log and _off(r.y))]
    shape_x, shape_y = shape_extents(shapes)
    # The whole grid joins the automatic domains, as the shapes' extents do.
    for m in marks:
        if m.kind == 'cells' and m.grid.vals:
            g = m.grid
            shape_x, shape_y = [*shape_x, g.edge_x(0), g.edge_x(g.cols)], [*shape_y, g.edge_y(0), g.edge_y(g.rows)]

    xannots = [(i, a) for i, a in annots if isinstance(a, (RuleX, SpanX))]
    xkind = data_x_kind(marks) or c.shared and c.shared.kind
    if c.horizontal or cats is not None:
        xkind = 'band'
    extent = x_extent(c, marks, xkind, xannots, shape_x)
    if cats is not None:
        extent.cats = cats
    x = x_mapper(c, extent)
    mode = choose_mode({m.kind for m in marks}, x is not None and x.kind == 'band', c.horizontal)
    _check_once(marks, x)
    series = mark_list(marks, x)
    for s, drop in zip(series, dropped):
        s.size_label = size_label(c.bubble.label)
        s.dropped = drop
    stack(series, c.stack)

    # The y mapper, over every edge, rule, drawn SpanY and drawn figure, and a bullet's
    # targets and ranges. Bars, bullets, bins, areas and waterfalls include zero; boxes
    # and candles do not.
    values = [v for s in series for p in s.points for v in (p.lo, p.hi) if v is not None]
    values += [y for r in rules if (y := finite(r.y)) is not None]
    values += [v for _, a in annots if isinstance(a, SpanY) and (ends := _span_y(a)) for v in ends
               if v > 0 or not c.y_log]  # on a log axis a range may start at or below zero
    values += shape_y
    if bl is not None:
        values += [pt.target for pt in series[0].points if pt.target is not None] + [r.to for r in marks[bl].ranges]
    zero = any(s.kind in ('bar', 'bullet', 'area', 'waterfall', 'bins') for s in series)
    signless = any(s.kind == 'diverging' for s in series)
    return Draft(c, series, rules, annots, fmt, mode, extent, min(values, default=None), max(values, default=None), zero,
                 signless, xkind is not None, c.x_domain is None, c.y_domain is None)


def _check_once(marks: Sequence[Mark], x) -> None:
    """That a mark that draws one bar, step, box or candle per x value has
    each once, as Go checks it."""
    band = x is not None and x.kind == 'band'
    for i, m in enumerate(marks):
        if m.kind in ONCE_PER_CATEGORY or (m.kind == 'candle' and band):
            seen: set = set()
            for cat in m.xs:
                if cat in seen:
                    raise ValueError(f'{_desc(i, m)}: category {cat!r} appears more than once')
                if cat is not None:
                    seen.add(cat)
        elif m.kind == 'candle' and x is not None:  # one candle per x value, compared by row key (-0 is 0)
            seen = set()
            for v in m.xs:
                if not x.valid(v):
                    continue
                if (k := x.key(v)) in seen:
                    raise ValueError(f'{_desc(i, m)}: x value {k} appears more than once')
                seen.add(k)


def lay_out(d: Draft) -> Plan:
    """Place what d holds: its scales, over the extents d gives or the
    chart's domains, the plot rectangle, and every point and row."""
    import render_comparisons  # here, because they import this module
    import render_ranges
    import render_rows
    c, series, annots, mode = d.c, d.series, d.annots, d.mode
    x, zero = x_mapper(c, d.x), d.zero
    signless = any(s.kind == 'diverging' for s in series) or not series and c.shared is not None and c.shared.signless
    values = [] if d.lo is None else [d.lo, d.hi]
    if d.centered:  # as far on one side of the center line as on the other
        most = max(map(abs, values), default=0) or 1
        values = [-most, most]
    # The ramp's keys are the only key to the cells' colours, as a bullet's are to its targets and ranges.
    legend, legend_keys = LEGEND_ROW * (len(series) > 1 or any(s.kind == 'cells' for s in series)), []
    if any(s.kind == 'bullet' for s in series):
        legend_keys, legend = render_ranges.legend(c, series[0], render_rows.legend_room(c))
    elif len(series) > 1 and any(s.kind in ('dumbbell', 'diverging') or s.mark.end_labels for s in series):
        legend_keys, legend = render_comparisons.legend(c, series, render_rows.legend_room(c))
    layout = _layout
    if c.horizontal:
        layout = partial(render_rows.layout, auto=c.height == 0)
        if c.height == 0:
            c = replace(c, height=render_rows.auto_height(c, series, x.cats, legend))

    def log_y(domain: Optional[tuple[float, float]]) -> y_log:
        return Y_MAPPERS['log'](domain, values, _plot_height(c, legend))

    def linear_y(domain: Optional[tuple[float, float]], step: Optional[float] = None, length: float = 0.0) -> y_linear:
        return Y_MAPPERS['linear'](domain, values, zero=zero, step=step, length=length, signless=signless)
    if c.y_log:
        y = log_y(c.y_domain)
    elif ticks := c.y_domain and c.shared and c.shared.ticks('y', c.y_domain):
        y = linear_y(c.y_domain, ticks.step, _plot_height(c, legend) if ticks.extended and not c.horizontal else 0.0)
    else:
        y = linear_y(c.y_domain)
    L, T, R, B = layout(c, x, y, legend)

    # Bubbles: lay out once without them and take each drawn bubble's
    # radius against that plot (clamped), R0 the largest. An automatic time
    # x is padded by span·R0 / (length − 2·R0) at each end; an automatic
    # linear x (as that layout rounds it) and an automatic y are kept when
    # every bubble fits inside them and otherwise extended, never across
    # zero (bubble_fit). An extended domain is then used as a given one,
    # not rounded again, but keeps the first layout's tick step: its ticks
    # are the multiples of that step inside it, every first-layout tick
    # among them (a new step for the wider span could leave no multiple
    # inside a short plot's domain), thinned to every k-th when they would
    # crowd the plot (thin_steps). A linear x, kept or extended, is held
    # (x_linear.held) at its step and domain, so the second layout's width
    # cannot round it differently or choose another step. When an axis
    # moved, lay out again; no further pass: the final radii use the final
    # plot, so a bubble may sit a pixel or two off the edge, which the
    # clip's 6 px pad covers. A band x and a given domain are never changed
    # (the clip cuts). A log axis follows the same rule in decades
    # (bubble_fit_log), and chooses its ticks afresh.
    mx = bubble_max(c, series)
    most = min(R - L, B - T) / 4
    drawn = [(pt, r) for s in series if s.sized for pt in s.plotted()
             if (r := min(bubble_radius(c, mx, pt.size), most)) > 0]
    if drawn:
        moved, along = False, R - L if c.horizontal else B - T  # along: the y axis's length
        if x is not None and x.kind == 'time' and d.fit_x:
            x = x_mapper(c, d.x, fit=(max(r for _, r in drawn), R - L))
            moved = True
        elif x is not None and x.kind in ('linear', 'log') and d.fit_x:
            first = copy.copy(x)
            first.bind(L, R)
            bubbles = [(finite(pt.x), r) for pt, r in drawn]
            fit = (bubble_fit_log(*first.domain, R - L, bubbles) if c.x_log else
                   bubble_fit(*first.domain, R - L, bubbles, again=d.fitted))
            x = first.held(fit)
            moved = fit is not None
        if d.fit_y and c.y_log:
            if fit := bubble_fit_log(y.y0, y.y1, along, [(pt.v, r) for pt, r in drawn]):
                y, moved = log_y(fit), True
        elif d.fit_y and (fit := bubble_fit(y.y0, y.y1, along, [(pt.v, r) for pt, r in drawn], again=d.fitted)):
            # The ticks are thinned on this layout's B − T, before the
            # second one, whose left margin they set; it is the final
            # plot's height too, as _layout's T and B depend only on the
            # height and the legend, never on x or y. (A horizontal
            # chart's layout thins them again, by their labels' widths.)
            y = linear_y(fit, y.step, along)
            moved = True
        if moved:
            L, T, R, B = layout(c, x, y, legend)
    frame = L, T, R, B
    if c.equal_scale and x is not None:  # last, so the bubbles fit the final plot (both domains are fixed)
        L, T, R, B = equal_scale(x.domain, (y.y0, y.y1), (L, T, R, B))
    most = min(R - L, B - T) / 4
    for s in series:
        for pt in s.plotted() if s.sized else ():
            pt.r = bubble_radius(c, mx, pt.size)
            pt.capped = pt.r > most
            if pt.capped:
                pt.r = most
    y.bind(*((R, L) if c.horizontal else (T, B)))
    rows, points = [], []
    ends, l, r = [], L, R  # l to r: what the labels at the ends of lines leave of the plot
    if x is not None and any(s.mark.end_labels for s in series):
        ends, l, r = render_comparisons.end_labels(series, x, y, d.fmt, (L, T, R, B))
    if x:
        x.bind(*((T, B) if c.horizontal else (l, r)))
        for s in series:
            for p in s.points:
                if p.k is not None:
                    p.px = x.px(p.x)
        if mode in ('band', 'el'):
            rows = rows_band(series, x)
        elif mode == 'x':
            rows = rows_x(series, x)
        else:
            points = points_xy(series, x)
    p = Plan(c, series, d.rules, mode, x, y, L, T, R, B, rows, points, d.fmt)
    p.frame = frame
    p.has_annots = any(not (isinstance(a, Shape) and a.over) for _, a in annots)
    p.has_overlay = any(isinstance(a, Shape) and a.over for _, a in annots)
    p.bubble_max = mx
    p.legend, p.keys, p.ends = legend, legend_keys, ends
    p.clip = _clip(series)
    # As in Go, x annotations need data marks with x values; shapes and
    # y ranges do not.
    p.annots = annot_list(p, [a for _, a in annots if d.has_x or isinstance(a, (SpanY, Shape))])
    return p


# ---- Values and their parts (spec §3.5) ---------------------------------------
#
# A waterfall step's value holds two numbers, its change and its running
# total, written as parts: "Change +30; Total 130", "Total 100" for a total
# step and the missing form for a skipped one. A box's holds its five
# numbers and, from samples, its outliers and count (box_parts), and a
# candle's its prices and change ("Open 10; High 12; Low 9.5; Close 11.5;
# Change +1.5"). The tips
# writer, the native titles and the table's part columns all read a point
# through parts(), so the table's cells always join back to the value in the
# metadata.

def shown(c: Chart, v: float) -> float:
    """v as values show it: rounded to c.decimals, but on a log y axis a
    value under 1 keeps three significant digits at least, so that a point
    drawn there never reads 0, a value the axis has no place for."""
    d = c.decimals
    if c.y_log and 0 < abs(v) < 1:
        d = max(d, 2 - math.floor(log10(abs(v))))
    return round(v, d)


def wf_number(p: Plan, v: float, unit: bool = True) -> str:
    """A waterfall or box value, as p.fmt writes it but with a minus sign
    (U+2212) for a negative one, as in the Go renderer."""
    s = number(shown(p.c, v))
    return (MINUS + s[1:] if s.startswith('-') else s) + (p.c.unit if unit else '')


def signed(p: Plan, v: float, unit: bool = True) -> str:
    """A change with its sign: '+30' for an increase, '−20' for a decrease,
    '0' for none (as in Go, a rounded increase keeps its '+': '+0')."""
    return ('+' if v > 0 else '') + wf_number(p, v, unit)


def part_labels(s: Series) -> Optional[tuple[str, ...]]:
    """The part labels of s's values, in order, or None when its values
    have no parts. A box's depend on what it computes: stats give the five
    numbers, samples add the count n, and Tukey's rule the outliers."""
    if s.kind == 'waterfall':
        return WATERFALL_PARTS
    if s.kind == 'box':
        return BOX_STATS_PARTS if s.mark.stats is not None else BOX_MINMAX_PARTS if s.mark.min_max else BOX_TUKEY_PARTS
    if s.kind == 'candle':
        return CANDLE_PARTS
    if s.sized:
        return ('', s.size_label)
    if s.prior is not None:
        return DUMBBELL_PARTS
    if s.kind == 'bullet' and (s.mark.target is not None or s.mark.ranges):  # a part, and a column, only for what it has
        return ('', *('Target',) * (s.mark.target is not None), *('Range',) * bool(s.mark.ranges))
    return None


def box_parts(p: Plan, s: Series, pt: Optional[Point]) -> list[Optional[str]]:
    """The part values of a box, one per part_labels(s), all None when no
    box is drawn: the five numbers as formatted values (a negative one
    with U+2212, as in Go and a waterfall's values); the outliers as
    their count and, in parentheses, up to MAX_OUTLIER_VALUES of them with
    the unit, then ", …" when there are more ("2 (21 ms, 40 ms)", "0" for
    none); and the count of samples as a plain integer."""
    labels = part_labels(s)
    if pt is None or pt.box is None:
        return [None] * len(labels)
    b = pt.box
    out: list[Optional[str]] = [wf_number(p, v) for v in (b.low, b.q1, b.med, b.q3, b.high)]
    if 'Outliers' in labels:
        shown = [wf_number(p, v) for v in b.out[:MAX_OUTLIER_VALUES]] + ['…'] * (len(b.out) > MAX_OUTLIER_VALUES)
        out.append(f'{len(b.out)} ({", ".join(shown)})' if b.out else '0')
    if 'n' in labels:
        out.append(str(b.n))
    return out


def parts(p: Plan, s: Series, pt: Optional[Point]) -> list[tuple[str, Optional[str]]]:
    """The (label, value) parts of point pt of s, in the mark's order, None
    for a part with no value; pt None is a point with no data. Waterfalls
    and boxes have values with parts: a waterfall step its change (none for
    a total step) and its running total (none for a skipped step, which has
    no change either); a box those of box_parts; a candle its four prices
    and its change from open to close, with a sign ("0" for none), all
    none when no candle is drawn. A change beyond ±1e300 (prices near the
    limit) is missing, and so left out, as in Go. A bubble's are its y
    value, unlabelled, and its size labelled with the bubble scale's label
    ("40 ms; Requests 5000"), and a bullet's its value, its target and the
    range the value is in (render_ranges.bullet_parts). The second of two
    dumbbells has its value, unlabelled, and its change from the first's,
    none where that is missing."""
    if s.kind == 'box':
        return list(zip(part_labels(s), box_parts(p, s, pt)))
    if s.kind == 'bullet':
        import render_ranges  # here, because it imports this module
        return render_ranges.bullet_parts(p, s, pt)
    if s.kind == 'dumbbell':
        if pt is None or pt.hi is None:
            return [(label, None) for label in DUMBBELL_PARTS]
        # Dumbbells share their categories (plan), so one row has one point of each.
        change = finite(pt.v - before[0].v) if (before := s.prior.at.get(pt.k)) else None
        return [('', wf_number(p, pt.v)), ('Change', None if change is None else signed(p, change))]
    if s.kind == 'dot':  # a bubble: its y, unlabelled, then its size
        if pt is None or pt.hi is None:
            return [('', None), (s.size_label, None)]
        size = size_text(p, pt.size)
        return [('', p.fmt(pt.v)), (s.size_label, None if size == DASH else size)]
    if s.kind == 'candle':
        if pt is None or pt.ohlc is None:
            return [(label, None) for label in CANDLE_PARTS]
        o, h, lo, c = pt.ohlc
        change = finite(c - o)
        return [('Open', wf_number(p, o)), ('High', wf_number(p, h)), ('Low', wf_number(p, lo)),
                ('Close', wf_number(p, c)), ('Change', None if change is None else signed(p, change))]
    if pt is None or pt.total is None:
        return [(label, None) for label in WATERFALL_PARTS]
    return [('Change', None if pt.is_total else signed(p, pt.v)), ('Total', wf_number(p, pt.total))]


COMPACT = ((1e12, 'T'), (1e9, 'B'), (1e6, 'M'), (1e3, 'K'))


def _round_half_up(v: float) -> float:
    """v rounded to an integer, halves up, as ECMAScript's Math.round
    (Python's round() rounds halves to even)."""
    return float(math.floor(v + 0.5))


def size_label(label: str) -> str:
    """The size's part label, as Go's sizeLabel: bubble.label with lone
    surrogates replaced (wire_text) and the characters XML 1.0 cannot
    carry dropped (as the markup drops them), so the table's data-hp-part
    reads exactly the label the payload's values hold; "Size" when that
    leaves nothing, so a label never turns into the unlabelled part."""
    return _xml_chars(wire_text(label)) or 'Size'


def _pow10(n: int) -> float:
    """10**n as Go's math.Pow10 computes it (a product or quotient of two
    correctly rounded powers), so mantissas divide out as in Go."""
    if n >= 0:
        return float(f'1e{n // 32 * 32}') * float(f'1e{n % 32}')
    return float(f'1e-{-n // 32 * 32}') / float(f'1e{-n % 32}')


_SUPERSCRIPTS = str.maketrans('-0123456789', '⁻⁰¹²³⁴⁵⁶⁷⁸⁹')


def _trim(s: str) -> str:
    """s without trailing zeros after a decimal point, nor a bare point."""
    return s.rstrip('0').rstrip('.') if '.' in s else s


def _exponent(a: float, d: int) -> str:
    """a > 0 in Go's scientific notation, trailing zeros dropped: a
    mantissa of d decimals and a superscript power of ten ("1.5×10⁻⁹",
    "1.234×10¹⁵"). The mantissa is a divided by the power, as Go divides
    it, and rounded half to even, as Go's strconv rounds. A subnormal a
    (under 2.2e-308) takes its mantissa straight from the e format, where
    Go misreads its power of ten."""
    if a < sys.float_info.min:
        m, e = f'{a:.{d}e}'.split('e')
        return f'{_trim(m)}×10{str(int(e)).translate(_SUPERSCRIPTS)}'
    e = math.floor(math.log10(a))
    if f'{a / _pow10(e):.{d}f}'.startswith('10'):  # 9.9996 rounds to "10.000"
        e += 1
    return f'{_trim(f"{a / _pow10(e):.{d}f}")}×10{str(e).translate(_SUPERSCRIPTS)}'


def compact(v: float) -> str:
    """A size without its unit, as Go's formatSize and the Node example
    write it: under 1,000 (after rounding to four significant digits) the
    value form ("12", "0.25", "200", "999.9"; under 1e-4 scientific with
    three significant digits, "1.5×10⁻⁹"), from 1,000 four significant
    digits with a K, M, B or T suffix chosen after the rounding ("1.25K",
    "5K", "12.35K", "4.8M"; 999.96 is "1K"), and from 1e15 scientific with
    four ("1.234×10¹⁵"; 9.9996e14 is "1×10¹⁵"). Sizes are never negative."""
    a = abs(v)
    if a == 0:
        return '0'
    if a >= 1e15:
        return _exponent(a, 3)
    if a < 1e-4:  # Go's value form, as it rounds below 1,000
        return _exponent(a, 2)
    q = _pow10(math.floor(math.log10(a)) - 3)
    r = _round_half_up(a / q) * q  # 999,960 is "1M", not "1000K"
    if r >= 1e15:
        return _exponent(r, 3)
    if r < 1000:
        d = max(0, min(3 - math.floor(math.log10(a)), 8))
        t = _round_half_up(a * 10 ** d) / 10 ** d
        return number(t) if t < 1000 else '1,000'  # 999.9499999999999 rounds up here only, as in Go
    div, suffix = next(((d, u) for d, u in COMPACT if r >= d), (1.0, ''))
    return number(clean(r / div)) + suffix


def dash_text(s: str) -> str:
    """A value's text, or the missing form for a dash with spaces or characters
    XML drops around it, which a table must not write bare (spec §3.8)."""
    return DASH if _xml_chars(s).strip() == DASH else s


def size_text(p: Plan, v: float, unit: bool = True) -> str:
    """A bubble's size as values and the description show it: through
    bubble.format, or the compact format (compact), then bubble.unit,
    appended as the chart's unit is to values (unit False leaves it off)."""
    b = p.c.bubble
    return dash_text((b.format(v) if b.format else compact(v)) + (b.unit if unit else ''))


def parts_at(p: Plan, s: Series, pts: list[Point]) -> list[tuple[str, Optional[str]]]:
    """The parts of several points of s at one row key (bubbles at a
    repeated x), as Go's partsAt merges them: each part's values in data
    order joined by ", ", a part with none left out, so the row's value
    and its table cells agree ("2, 1; Size 1, 2"). One point (or none) is
    its own parts."""
    if len(pts) < 2:
        return parts(p, s, pts[0] if pts else None)
    each = [parts(p, s, pt) for pt in pts]
    return [(label, ', '.join(v for q in each if (v := q[k][1]) is not None) or None)
            for k, (label, _) in enumerate(each[0])]


def value(p: Plan, s: Series, pt: Point) -> str:
    """The value of point pt as the tooltip, its native title and the table
    read it: its parts joined, a cell's value (cell_value), or its own
    value."""
    if s.kind == 'cells':
        return cell_value(s, pt)
    if part_labels(s):
        return join_parts(parts(p, s, pt))
    # A bullet, and the dumbbells of a chart, write a value one way, in parts or not.
    return wf_number(p, pt.v) if s.kind in ('bullet', 'dumbbell') else p.fmt(pt.v)


# ---- Stage 3b: drawers, one per kind -----------------------------------------
#
# A drawer returns the elements inside its series group. Points outside the
# x domain (the overscan point before a sliding window, spec §4.4) are drawn
# and then clipped. No transform attributes in here: the client slides
# these with CSS (spec §3.3).

def _in_axis_order(p: Plan, s: Series) -> list[Point]:
    """The points with an x, in axis order (data order among equal xs)."""
    return sorted((pt for pt in s.points if pt.k is not None), key=lambda pt: p.x.order(pt.x))


def draw_line(p: Plan, s: Series) -> list[str]:
    """The path of one line through each point's upper edge, in axis
    order, broken at missing values, and with points a dot on each, in data
    order."""
    d, pen = [], 'M'
    for pt in _in_axis_order(p, s):
        if pt.hi is None:
            pen = 'M'  # a gap
            continue
        d.append(f'{pen}{num(pt.px)},{num(p.y.py(pt.hi))}')
        pen = 'L'
    return [f'<path class="hp-line" d="{"".join(d)}" fill="none" stroke="currentColor" stroke-width="2" '
            'stroke-linejoin="round" stroke-linecap="round"/>', *(draw_dot(p, s) if s.mark.points else ())]


def draw_area(p: Plan, s: Series) -> list[str]:
    """A light wash between each point's lower and upper edge, one closed
    subpath per run of two or more plotted points, then the line on its
    upper edge."""
    d, run = [], []
    for pt in [*_in_axis_order(p, s), None]:
        if pt is not None and pt.hi is not None:
            run.append(pt)
            continue
        if len(run) > 1:  # a single point encloses nothing
            top = [f'{num(q.px)},{num(p.y.py(q.hi))}' for q in run]
            bottom = [f'{num(q.px)},{num(p.y.py(q.lo))}' for q in reversed(run)]
            d.append(f'M{"L".join(top)}L{"L".join(bottom)}Z')
        run = []
    return [f'<path class="hp-area" d="{"".join(d)}" fill="currentColor" fill-opacity="0.1"/>', *draw_line(p, s)]


def draw_bar(p: Plan, s: Series) -> list[str]:
    """Series s in a grouped or stacked bar chart: one path per present
    value, with the id {chart}-b-{seriesKey}-{catKey} (§4.1) and a native
    <title> tooltip that works without script (§3.7). Only bar series share
    a band; a stacked segment leaves a 2 px gap above the one below. The
    levels of diverging bars stand on one another too, from the center line
    outward, the neutral one across it."""
    gap = 2
    stacked = p.c.stack or s.kind == 'diverging'
    k, j = (1, 0) if stacked else (sum(t.kind == 'bar' for t in p.series), s.bar)
    w = max(1.0, min(28.0, (p.x.bw * 0.8 - gap * (k - 1)) / k))
    out = []
    for cat in p.x.cats:
        if not (pts := s.at.get(cat)):
            continue  # a missing value has no bar
        pt = pts[0]  # plan() allows each category once in a bar series
        bx = p.x.px(cat) - (k * w + (k - 1) * gap) / 2 + j * (w + gap)
        base = p.y.py(p.y.clamp(pt.lo))  # from zero (or the pile below), or the domain's edge
        top = p.y.py(p.y.clamp(pt.hi))
        if stacked and pt.lo != 0 and not s.neutral:
            base = max(base - gap, top) if top <= base else min(base + gap, top)
        d = Pen(p.turn).move(bx, base).value(top).key(bx + w).value(base).close().d
        out.append(f'<path id="{p.c.id}-b-{s.key}-{p.x.cat_keys[cat]}" class="hp-bar" d="{d}" fill="currentColor">'
                   f'<title>{xml_text(f"{s.name} · {cat}: {p.fmt(pt.v)}")}</title></path>')
    return out


def draw_bullet(p: Plan, s: Series) -> list[str]:
    """A bullet's bars and targets (render_ranges.draw_bullet)."""
    import render_ranges  # here, because it imports this module
    return render_ranges.draw_bullet(p, s)


def draw_dot(p: Plan, s: Series) -> list[str]:
    """One circle per plotted point, in data order, with a native <title>
    (§3.7): "{series} · {label} · {x}: {value}". A bubble (a dot with a
    size) is circle.hp-dot.hp-bubble, its radius from the bubble scale
    (plan) and a translucent fill, so the ones beneath show through; its
    value has parts ("40; Requests 5000"). A dot with a symbol is a
    path.hp-dot (Symbol.path) that names it in data-hp-symbol (spec
    §3.3)."""
    out = []
    for pt in s.plotted():
        cx, cy = p.at(pt.px, p.y.py(pt.hi))
        what = f'{pt.label} · {p.x.heading(pt.x)}' if pt.label else p.x.heading(pt.x)
        title = f'<title>{xml_text(f"{s.name} · {what}: {value(p, s, pt)}")}</title>'
        if not s.sized:
            out.append(dot_svg(cx, cy, DOT_RADIUS, pt.symbol, title))
            continue
        out.append(f'<circle class="hp-dot hp-bubble" cx="{num(cx)}" cy="{num(cy)}" '
                   f'r="{num(pt.r)}" fill="currentColor" fill-opacity="{BUBBLE_OPACITY}" stroke="#fff" '
                   f'stroke-width="1">{title}</circle>')
    return out


def dot_svg(cx: float, cy: float, r: float, symbol: str, title: str, ident: str = '') -> str:
    """One dot of radius r with its native title: a circle, or a symbol's
    path. ident is its id, or ''."""
    ident = f' id="{ident}"' if ident else ''
    if not symbol:
        return (f'<circle{ident} class="hp-dot" cx="{num(cx)}" cy="{num(cy)}" r="{r}" '
                f'fill="currentColor" stroke="#fff" stroke-width="2">{title}</circle>')
    y = SYMBOLS[symbol]
    ring = ' paint-order="stroke"' if y.ring_outside else ''
    return (f'<path{ident} class="hp-dot" d="{y.path(cx, cy, r)}" fill="currentColor" '
            f'stroke="#fff" stroke-width="2" stroke-linejoin="round"{ring} data-hp-symbol="{symbol}">{title}</path>')


def draw_dumbbell(p: Plan, s: Series) -> list[str]:
    """A dumbbell's dots, each with the id {chart}-d-{seriesKey}-{catKey}, so
    that a swap moves it to its new value. Those of a category that would
    lie on one another stand side by side (render_comparisons.spread)."""
    import render_comparisons  # here, because it imports this module
    aside, out = render_comparisons.spread(p), []
    for pt in s.plotted():
        cx, cy = p.at(pt.px + aside.get((s.key, pt.k), 0), p.y.py(pt.hi))
        title = f'<title>{xml_text(f"{s.name} · {pt.k}: {value(p, s, pt)}")}</title>'
        out.append(dot_svg(cx, cy, DUMBBELL_RADIUS, s.symbol, title, f'{p.c.id}-d-{s.key}-{p.x.cat_keys[pt.k]}'))
    return out


def step_class(pt: Point) -> str:
    """The class of a waterfall step's bar, direction without hue: a total
    is neutral, a decrease filled, an increase (or no change) hollow."""
    return 'hp-total' if pt.is_total else 'hp-down' if pt.v < 0 else 'hp-up'


def draw_waterfall(p: Plan, s: Series) -> list[str]:
    """A waterfall: first a 1 px link between each pair of drawn
    neighbouring steps at the running total, with the id
    {chart}-l-{catKey} of the left one (§4.1), spanning any skipped steps
    between them; then one bar per drawn step, as wide as a lone bar
    series' bar, with the id {chart}-b-{seriesKey}-{catKey}, the class of
    step_class and a native <title> (§3.7). An increase is hollow, inset by
    half its stroke so that every bar has one outer size. Every bar has the
    same commands, so CSS can interpolate d when a step changes
    direction."""
    w = max(1.0, min(28.0, p.x.bw * 0.8))
    drawn = [pt for pt in s.points if pt.hi is not None]
    left = {pt.k: p.x.px(pt.k) - w / 2 for pt in drawn}
    out = []
    for a, b in zip(drawn, drawn[1:]):
        out.append(f'<path id="{p.c.id}-l-{p.x.cat_keys[a.k]}" class="hp-link" '
                   f'd="M{num(left[a.k] + w)},{num(p.y.py(a.hi))}H{num(left[b.k])}" fill="none" '
                   'stroke="currentColor" stroke-width="1"/>')
    for pt in drawn:
        x0, x1 = left[pt.k], left[pt.k] + w
        ends = (p.y.py(p.y.clamp(pt.lo)), p.y.py(p.y.clamp(pt.hi)))
        y0, y1 = min(ends), max(ends)
        cls = step_class(pt)
        paint = 'fill="currentColor"'
        if cls == 'hp-up':
            dx, dy = min(UP_STROKE / 2, (x1 - x0) / 2), min(UP_STROKE / 2, (y1 - y0) / 2)
            x0, x1, y0, y1 = x0 + dx, x1 - dx, y0 + dy, y1 - dy
            paint = f'fill="none" stroke="currentColor" stroke-width="{number(UP_STROKE)}"'
        out.append(f'<path id="{p.c.id}-b-{s.key}-{p.x.cat_keys[pt.k]}" class="hp-bar {cls}" '
                   f'd="M{num(x0)},{num(y1)}V{num(y0)}H{num(x1)}V{num(y1)}Z" {paint}>'
                   f'<title>{xml_text(f"{s.name} · {pt.k}: {value(p, s, pt)}")}</title></path>')
    return out


def draw_box(p: Plan, s: Series) -> list[str]:
    """Series s in a box plot, beside the other box series as grouped bars
    are: per drawn box, one path for the box, its whiskers and their caps,
    with the id {chart}-b-{seriesKey}-{catKey} (§4.1), always the same
    commands (so CSS can interpolate d), and a native <title> (§3.7); the
    median's path, {chart}-m-{seriesKey}-{catKey}; and a circle per
    outlier, ascending, the first MAX_OUTLIER_TITLES with a <title>. The
    box is inset by half its stroke, so its outer width is a bar's. A box
    of one sample, or of equal ones, is flat, with zero-length whiskers."""
    gap = 2
    k, j = sum(t.kind == 'box' for t in p.series), s.bar
    w = max(1.0, min(28.0, (p.x.bw * 0.8 - gap * (k - 1)) / k))
    dx, cap = min(BOX_STROKE / 2, w / 2), w / 4
    stroke = f'stroke="currentColor" stroke-width="{number(BOX_STROKE)}"'
    out = []
    for cat in p.x.cats:
        if not (pts := s.at.get(cat)):
            continue  # no box
        pt = pts[0]  # plan() allows each category once in a box series
        b = pt.box
        x0 = p.x.px(cat) - (k * w + (k - 1) * gap) / 2 + j * (w + gap)
        x1, cx = x0 + w, x0 + w / 2
        lo, q1, med, q3, hi = (p.y.py(v) for v in (b.low, b.q1, b.med, b.q3, b.high))
        d = (Pen(p.turn).move(x0 + dx, q3).value(q1).key(x1 - dx).value(q3).close()
             .move(cx, q1).value(lo).move(cx - cap, lo).key(cx + cap)
             .move(cx, q3).value(hi).move(cx - cap, hi).key(cx + cap).d)
        median = Pen(p.turn).move(x0 + dx, med).key(x1 - dx).d
        key = f'{s.key}-{p.x.cat_keys[cat]}'
        out.append(f'<path id="{p.c.id}-b-{key}" class="hp-box" d="{d}" fill="currentColor" fill-opacity="0.12" '
                   f'{stroke}><title>{xml_text(f"{s.name} · {cat}: {value(p, s, pt)}")}</title></path>')
        out.append(f'<path id="{p.c.id}-m-{key}" class="hp-median" d="{median}" '
                   'fill="none" stroke="currentColor" stroke-width="2"/>')
        for n, v in enumerate(b.out):
            ox, oy = p.at(cx, p.y.py(v))
            circle = f'<circle class="hp-outlier" cx="{num(ox)}" cy="{num(oy)}" r="3" fill="none" {stroke}'
            if n >= MAX_OUTLIER_TITLES:
                out.append(circle + '/>')
            else:
                out.append(f'{circle}><title>{xml_text(f"{s.name} · {cat}: outlier {wf_number(p, v)}")}</title></circle>')
    return out


def candle_width(p: Plan, s: Series) -> tuple[float, bool]:
    """The width of candle series s's bodies, and whether the chart draws
    its candles as OHLC bars instead. On a band axis it is a lone bar
    series' bar width; on a time or linear axis CANDLE_SHARE of the
    smallest gap between drawn candles (overscan ones included, so the
    width holds as a window slides), at most BAR_MAX; a single candle
    takes BAR_MAX or CANDLE_SHARE of the plot, whichever is less. Below
    MIN_CANDLE_BODY px every candle is an OHLC bar.

    The gaps are measured in data units and then scaled, as in Go, so two
    candles far outside a fixed domain cannot make every body zero wide."""
    if p.x.kind == 'band':
        w = max(1.0, min(BAR_MAX, p.x.bw * 0.8))
        return w, w < MIN_CANDLE_BODY
    plot = p.right - p.left
    w = min(BAR_MAX, CANDLE_SHARE * plot)
    if p.x.kind == 'time':
        at, span = sorted(pt.x.timestamp() for pt in s.plotted()), p.x.s1 - p.x.s0
    else:
        at, span = sorted(float(pt.x) for pt in s.plotted()), p.x.domain[1] - p.x.domain[0]
    if len(at) > 1 and span > 0:
        gap = min(b - a for a, b in zip(at, at[1:]))
        w = min(w, CANDLE_SHARE * (gap / span) * plot)  # gap / span first: each may pass ±1e300, the ratio not
    return w, w < MIN_CANDLE_BODY


def candle_class(pt: Point) -> str:
    """A candle's direction class: one that closes below its open is
    filled (hp-down), one that closes at or above it hollow (hp-up), so
    direction never depends on hue."""
    o, _, _, c = pt.ohlc
    return 'hp-down' if c < o else 'hp-up'


def draw_candle(p: Plan, s: Series) -> list[str]:
    """A candlestick series: per drawn candle one path, with the id
    {chart}-b-{seriesKey}-{xKey} (§4.1) and a native <title> (§3.7). xKey
    is the category's key on a band axis; on a time or linear axis it comes
    from one key set over the series' plottable x values' row keys, in data
    order, drawn or not, so an id does not depend on which candles are
    drawn. A candlestick is its upper wick, its body and its lower wick, so
    the wick never crosses a hollow body (a doji's body has zero height);
    an OHLC bar (candle_width) is its wick, an open tick to the left and a
    close tick to the right. Each form always has the same commands, so CSS
    can interpolate d. Presentation fallbacks, as in Go: a rising candle
    hollow, a falling one filled, an OHLC bar stroked."""
    if p.x is None or not s.plotted():
        return []
    w, ohlc = candle_width(p, s)
    xkeys = iter(keys(pt.k for pt in s.points if pt.k is not None)) if p.x.kind != 'band' else None
    out = []
    for pt in s.points:
        if pt.k is None:
            continue
        xk = p.x.cat_keys[pt.k] if xkeys is None else next(xkeys)
        if pt.ohlc is None:
            continue
        o, h, lo, c = map(p.y.py, pt.ohlc)
        cx, cls = pt.px, candle_class(pt)
        if ohlc:
            d = (f'M{num(cx)},{num(h)}V{num(lo)}M{num(cx - OHLC_TICK)},{num(o)}H{num(cx)}'
                 f'M{num(cx)},{num(c)}H{num(cx + OHLC_TICK)}')
            cls, paint = f'hp-ohlc {cls}', 'fill="none" stroke="currentColor" stroke-width="1.5"'
        else:
            top, bot, x0, x1 = min(o, c), max(o, c), cx - w / 2, cx + w / 2
            d = (f'M{num(cx)},{num(h)}V{num(top)}M{num(x0)},{num(top)}H{num(x1)}V{num(bot)}H{num(x0)}Z'
                 f'M{num(cx)},{num(bot)}V{num(lo)}')
            paint = ('fill="none"' if cls == 'hp-up' else 'fill="currentColor"') + ' stroke="currentColor" stroke-width="1"'
        out.append(f'<path id="{p.c.id}-b-{s.key}-{xk}" class="hp-candle {cls}" d="{d}" {paint}>'
                   f'<title>{xml_text(f"{s.name} · {p.x.heading(pt.x)}: {value(p, s, pt)}")}</title></path>')
    return out


def draw_rule(p: Plan, r: Rule) -> list[str]:
    """A rule across the plot, in g.hp-rules rather than a series group,
    with its label above the right end (or below it, when there is no room
    above)."""
    ry = p.y.py(r.y)
    out = [f'<line class="hp-rule" x1="{num(p.left)}" x2="{num(p.right)}" y1="{num(ry)}" y2="{num(ry)}" '
           'stroke="currentColor" stroke-opacity="0.5"/>']
    if r.label:
        ly = ry - 5 if ry - 17 >= 0 else ry + 15
        out.append(f'<text class="hp-rule-label" x="{num(p.right)}" y="{num(ly)}" text-anchor="end" '
                   f'fill="currentColor" fill-opacity="0.7">{xml_text(r.label)}</text>')
    return out


# ---- Annotations: vertical rules and shaded ranges (spec §3.3, §4.1) ---------
#
# RuleX, SpanX and SpanY are drawn in g.hp-annot, under the marks: after
# g.hp-grid, before rect.hp-band-hl and g.hp-marks, clipped to the plot,
# with no transform anywhere in it, so the slide can move each x-anchored
# (hp-xa) element by its own x (spec §6.8.3). Each element has the id
# {chart}-a-{annKey} and its label, in g.hp-labels, {chart}-a-{annKey}-l,
# the keys from one key set over the drawn annotations in mark order
# (author classes are not part of the key input).

@dataclass
class Annot:
    """One drawn annotation: a vertical rule (x0 == x1, on a half pixel), an
    x range or a y range, in viewBox units. text is its key input, spec
    §4.1's "{type}:{from}[/{to}]:{label}"; ends name its x or range in the
    description; inside says whether it meets the domain (described, and
    labelled where the label fits, as Go's placeAnnotLabels)."""
    kind: str  # 'rulex', 'spanx', 'spany' or 'shape' (which has no key, so text is '')
    text: str
    label: str
    css: str
    x0: float
    x1: float
    y0: float
    y1: float
    inside: bool
    ends: tuple[str, ...]
    key: str = ''
    d: str = ''  # a shape's path data (shape_path)
    fill: bool = False  # a filled shape
    over: bool = False  # a shape drawn over the data, in g.hp-overlay (draw_overlay)

    def classes(self, hp: str) -> str:
        """hp, then the mark's author classes (on the line or path only)."""
        return f'{hp} {self.css}' if self.css else hp


def _span_y(a: SpanY) -> Optional[tuple[float, float]]:
    """A SpanY's (from, to) when it is drawn: both finite and to not below
    from."""
    f, t = finite(a.from_), finite(a.to)
    return None if f is None or t is None or t < f else (f, t)


def _clamp_px(v: float) -> float:
    """A pixel coordinate clamped to ±MAX_PX, as Go clamps it."""
    return min(max(v, -MAX_PX), MAX_PX)


# ---- Shapes: figures in data units (spec §3.3 "Shapes") ----------------------

def figure_values(f: Figure) -> Optional[tuple[float, ...]]:
    """A figure's numbers as floats when it is drawn, else None: every
    number valid (finite) and the radius positive for a circle or an arc
    (at least 0 for a rectangle's corners), and an arc's to after its
    from_, as Go's Figure.drawn."""
    v = tuple(finite(n) for n in f.values)
    if any(n is None for n in v):
        return None
    if f.kind in ('circle', 'arc') and not v[2] > 0:
        return None
    if f.kind == 'arc' and not v[4] > v[3]:
        return None
    if f.kind == 'rect' and v[4] < 0:
        return None
    return v


def cos_sin_deg(a: float) -> tuple[float, float]:
    """The cosine and sine of a degrees, exact at multiples of 90 degrees
    (as Go's cosSinDeg), so that the ends of a rink's arcs, and the
    bytes, do not depend on how π/2 rounds."""
    a = math.fmod(a, 360)
    if a < 0:
        a += 360
    exact = {0: (1.0, 0.0), 90: (0.0, 1.0), 180: (-1.0, 0.0), 270: (0.0, -1.0)}
    if a in exact:
        return exact[a]
    r = a * math.pi / 180
    return math.cos(r), math.sin(r)


def figure_extent(kind: str, v: tuple[float, ...]) -> tuple[float, float, float, float]:
    """A drawn figure's bounding box in data units, (x0, y0, x1, y1), held
    to ±MAX_VALUE: an arc's by its ends and the quarter points (0, 90,
    180 or 270 degrees, give or take whole turns) it passes, or its whole
    circle's when it sweeps a turn or more."""
    def hold(n: float) -> float:
        return max(-MAX_VALUE, min(MAX_VALUE, n))
    if kind == 'circle' or (kind == 'arc' and v[4] - v[3] >= 360):
        cx, cy, r = v[:3]
        box = (cx - r, cy - r, cx + r, cy + r)
    elif kind == 'arc':
        cx, cy, r, f, t = v
        pts = []
        first = math.ceil(f / 90) * 90
        for a in [f, t] + [q for q in (first + i * 90 for i in range(4)) if q < t]:
            c, s = cos_sin_deg(a)
            pts.append((cx + r * c, cy + r * s))
        box = (min(p[0] for p in pts), min(p[1] for p in pts), max(p[0] for p in pts), max(p[1] for p in pts))
    else:
        box = (min(v[0], v[2]), min(v[1], v[3]), max(v[0], v[2]), max(v[1], v[3]))
    return tuple(hold(n) for n in box)


def shape_extents(shapes: Iterable[Shape]) -> tuple[list[float], list[float]]:
    """The x and the y values the drawn figures of shapes add to the
    automatic domains: each bounding box's two edges on each axis."""
    xs: list[float] = []
    ys: list[float] = []
    for s in shapes:
        for f in s.figures:
            if (v := figure_values(f)) is not None:
                x0, y0, x1, y1 = figure_extent(f.kind, v)
                xs += [x0, x1]
                ys += [y0, y1]
    return xs, ys


def _ellipse(cx: float, cy: float, rx: float, ry: float) -> str:
    """A whole ellipse as two half arcs (one arc cannot end where it
    starts), counter-clockwise on screen: sweep 0."""
    return (f'M{num(cx + rx)},{num(cy)}A{num(rx)},{num(ry)},0,0,0,{num(cx - rx)},{num(cy)}'
            f'A{num(rx)},{num(ry)},0,0,0,{num(cx + rx)},{num(cy)}Z')


def shape_path(p: Plan, figures: Sequence[Figure]) -> str:
    """The path data of a shape's drawn figures, one subpath each, in
    viewBox units, or '' when none is drawn, in Go's command forms. Radii
    scale by the px per unit of each axis (rx = r·kx, ry = r·ky, each at
    most MAX_PX), so a circle is round only when the two agree
    (Chart.equal_scale). An arc runs counter-clockwise in data units,
    which is counter-clockwise on screen too, since y grows downward
    there (sweep 0), with the large-arc flag when it sweeps over 180
    degrees; a rectangle runs clockwise from its top edge's left end,
    keeping its four corner arcs at a zero radius."""
    x, y = p.x, p.y
    xd = x.domain
    kx = abs((p.right - p.left) / (xd[1] - xd[0]))
    ky = abs((p.bottom - p.top) / (y.y1 - y.y0))
    if not (math.isfinite(kx) and math.isfinite(ky)):
        return ''

    px, py = x.px, y.py
    out = []
    for f in figures:
        if (v := figure_values(f)) is None:
            continue
        if f.kind == 'line':
            out.append(f'M{num(px(v[0]))},{num(py(v[1]))}L{num(px(v[2]))},{num(py(v[3]))}')
            continue
        if f.kind in ('circle', 'arc'):
            cx, cy, rx, ry = px(v[0]), py(v[1]), min(v[2] * kx, MAX_PX), min(v[2] * ky, MAX_PX)
            if f.kind == 'circle' or v[4] - v[3] >= 360:
                out.append(_ellipse(cx, cy, rx, ry))
                continue
            c0, s0 = cos_sin_deg(v[3])
            c1, s1 = cos_sin_deg(v[4])
            large = 1 if v[4] - v[3] > 180 else 0
            out.append(f'M{num(_clamp_px(cx + rx * c0))},{num(_clamp_px(cy - ry * s0))}'
                       f'A{num(rx)},{num(ry)},0,{large},0,{num(_clamp_px(cx + rx * c1))},{num(_clamp_px(cy - ry * s1))}')
            continue
        left, right = sorted((px(v[0]), px(v[2])))
        top, bottom = sorted((py(v[1]), py(v[3])))
        rx = min(min(v[4] * kx, MAX_PX), (right - left) / 2)
        ry = min(min(v[4] * ky, MAX_PX), (bottom - top) / 2)
        arc = f'A{num(rx)},{num(ry)},0,0,1,'
        out.append(f'M{num(left + rx)},{num(top)}H{num(right - rx)}{arc}{num(right)},{num(top + ry)}'
                   f'V{num(bottom - ry)}{arc}{num(right - rx)},{num(bottom)}'
                   f'H{num(left + rx)}{arc}{num(left)},{num(bottom - ry)}'
                   f'V{num(top + ry)}{arc}{num(left + rx)},{num(top)}Z')
    return ''.join(out)


def equal_scale(xd: tuple[float, float], yd: tuple[float, float],
                box: tuple[float, float, float, float]) -> tuple[float, float, float, float]:
    """The plot box (left, top, right, bottom) shrunk along one axis so
    that one x unit of xd spans as many px as one y unit of yd (Go's
    EqualScale), centred in the box it leaves: shorter about its middle
    when y has more px per unit, narrower about its middle when x has.
    Never larger, and never under 1 px either way: where the equal size
    would be smaller, the plot stops at 1 px and its scales stay unequal,
    as Go's do, so the plot box is never empty (spec §4.2). The y ticks
    of a fixed domain and _layout's margins do not depend on the plot's
    height, so one step settles it (Go's y pass lays out again, as its Y
    labels can widen)."""
    left, top, right, bottom = box
    kx, ky = (right - left) / (xd[1] - xd[0]), (bottom - top) / (yd[1] - yd[0])
    if not (kx > 0 and ky > 0 and math.isfinite(kx) and math.isfinite(ky)):
        return box
    if ky > kx * (1 + EQUAL_TOL):
        inset = max(min(((bottom - top) - kx * (yd[1] - yd[0])) / 2, (bottom - top - 1) / 2), 0)
        return left, top + inset, right, bottom - inset
    if kx > ky * (1 + EQUAL_TOL):
        w, mid = min(max(ky * (xd[1] - xd[0]), 1), right - left), (left + right) / 2
        return mid - w / 2, top, mid + w / 2, bottom
    return box


def annot_list(p: Plan, annots: list) -> list[Annot]:
    """The drawn annotations, in mark order and, within a mark, in value
    order, with their keys. A SpanX range is at least 1 px wide (its width
    is max(x(to) - x(from), 1), from x(from)), and so is a SpanY range
    high; one whose end comes before its start, or with a missing end, is
    not drawn. On a time or linear axis a rule or range outside the domain
    is still drawn (clamped only at ±MAX_PX) and the clip cuts it, but it
    is not inside: no label, not described. On a band axis a rule is at its
    band's centre and a range covers whole bands, from_'s through to's; a
    category not on the axis, or to's band before from_'s, is not drawn. A
    SpanY is full width; outside a fixed y domain it is drawn, clipped,
    and not inside. A rule on the plot's right edge takes the half pixel
    inside it, as in Go. A shape (on a linear x only) is one item when it
    draws a figure (shape_path) and none otherwise; it takes no key, so
    the rules' and ranges' keys are those they have without it. In a
    horizontal chart all of them turn with the axes: a RuleX's line and a
    SpanX's band run across the plot, a SpanY's band down it."""
    from render_comparisons import value_at  # here, because it imports this module
    out: list[Annot] = []
    x, y, L, T, R, B = p.x, p.y, p.left, p.top, p.right, p.bottom

    def ends_of(k0: float, k1: float, v0: float, v1: float) -> tuple[float, float, float, float]:
        """(x0, x1, y0, y1) of what spans k0 to k1 on the x axis and v0 to
        v1 on the y axis."""
        return (v0, v1, k0, k1) if p.turn else (k0, k1, v0, v1)

    along_x, along_y = ((T, B), (L, R)) if p.turn else ((L, R), (T, B))  # the plot's edges on each axis
    band = x is not None and x.kind == 'band'

    def ok(v) -> bool:
        return x.valid(v) and (not band or v in x.index)

    for a in annots:
        css = author_classes(a.css)
        if isinstance(a, Shape):
            if x is not None and x.kind == 'linear' and (d := shape_path(p, a.figures)):
                out.append(Annot('shape', '', a.label, css, L, R, T, B, True, (), d=d, fill=bool(a.fill),
                                 over=bool(a.over)))
            continue
        if isinstance(a, SpanY):
            if (ends := _span_y(a)) is None:
                continue
            f, t = ends
            bot, top = y.py(f), y.py(t)
            v0, v1 = (bot, max(top, bot + 1)) if p.turn else (min(top, bot - 1), bot)  # at least 1 px high (or wide)
            inside = f <= y.y1 and t >= y.y0
            out.append(Annot('spany', f'spany:{number(f)}/{number(t)}:{a.label}', a.label, css,
                             *ends_of(*along_x, v0, v1), inside, (value_at(p, f), value_at(p, t))))
            continue
        if x is None:
            continue
        labels = a.labels or ()
        if isinstance(a, RuleX):
            for j, v in enumerate(a.xs):
                if not ok(v):
                    continue
                label = (labels[j] or '') if labels else ''
                px = x.px(v)
                rx = math.floor(px + 0.5) + 0.5  # on a half pixel, as Go's crisp
                if rx > along_x[1] >= px:
                    rx -= 1  # on the plot's right edge: the half pixel inside it
                inside = x.inside(v)
                out.append(Annot('rulex', f'rulex:{x.key(v)}:{label}', label, css,
                                 *ends_of(rx, rx, *along_y), inside, (x.heading(v),)))
            continue
        lo, hi = x.domain if not band else (None, None)
        for j, (f, t) in enumerate(zip(a.from_, a.to)):
            starts = ok(f) or x.kind == 'log' and finite(f) is not None  # at or below zero: left of the plot (x_log.px)
            if not (starts and ok(t)) or x.order(t) < x.order(f):
                continue
            label = (labels[j] or '') if labels else ''
            if band:
                x0, x1 = x.left + x.bw * x.index[f], x.left + x.bw * (x.index[t] + 1)
                inside = True
            else:
                x0 = x.px(f)
                x1 = _clamp_px(x0 + max(x.px(t) - x0, 1))
                inside = x.order(f) <= x.order(hi) and x.order(t) >= x.order(lo)
            out.append(Annot('spanx', f'spanx:{x.key(f)}/{x.key(t)}:{label}', label, css,
                             *ends_of(x0, x1, *along_y), inside, (x.heading(f), x.heading(t))))
    keyed = [an for an in out if an.kind != 'shape']
    for an, k in zip(keyed, keys(an.text for an in keyed)):
        an.key = k
    return out


def draw_shapes(p: Plan, over: bool) -> list[str]:
    """The drawn shapes whose over is over, in mark order: each a
    path.hp-shape.hp-xa with no id, stroked in the axis ink or, filled,
    hp-shape-fill too with a faint wash, the mark's author classes last."""
    out = []
    for a in p.annots:
        if a.kind != 'shape' or a.over != over:
            continue
        if a.fill:
            out.append(f'<path class="{a.classes("hp-shape hp-shape-fill hp-xa")}" d="{a.d}" fill="currentColor" '
                       'fill-opacity="0.04"/>')
        else:
            out.append(f'<path class="{a.classes("hp-shape hp-xa")}" d="{a.d}" fill="none" stroke="currentColor" '
                       'stroke-opacity="0.3"/>')
    return out


def draw_annots(p: Plan) -> list[str]:
    """g.hp-annot and its elements: first every shape without over
    (draw_shapes), in mark order, so that shapes paint under the rules and
    ranges and keep their positions (by which a morph matches them) while
    rules and ranges come and go; then in mark order a RuleX's
    line.hp-rule.hp-rule-x.hp-xa from the plot's top to its bottom, a
    SpanX's path.hp-span.hp-xa and a SpanY's path.hp-span (full width, not
    x-anchored), the mark's author classes last. Paths, so the slide's
    scaleX applies. Written whenever the chart has annotation marks other
    than shapes with over (p.has_annots), so the group does not come and
    go between frames. In a horizontal chart, which never slides, none is
    x-anchored."""
    i, xa = p.c.id, '' if p.turn else ' hp-xa'
    out = [f'<g class="hp-annot" clip-path="url(#{i}-clip)" aria-hidden="true">', *draw_shapes(p, False)]
    for a in p.annots:
        if a.kind == 'shape':
            continue
        if a.kind == 'rulex':
            out.append(f'<line id="{i}-a-{a.key}" class="{a.classes(f"hp-rule hp-rule-x{xa}")}" x1="{num(a.x0)}" '
                       f'x2="{num(a.x1)}" y1="{num(a.y0)}" y2="{num(a.y1)}" stroke="currentColor" stroke-opacity="0.5"/>')
            continue
        cls = f'hp-span{xa}' if a.kind == 'spanx' else 'hp-span'
        out.append(f'<path id="{i}-a-{a.key}" class="{a.classes(cls)}" '
                   f'd="M{num(a.x0)},{num(a.y0)}H{num(a.x1)}V{num(a.y1)}H{num(a.x0)}Z" fill="currentColor" '
                   'fill-opacity="0.06"/>')
    out.append('</g>')
    return out


def draw_overlay(p: Plan) -> list[str]:
    """g.hp-overlay, straight after g.hp-marks: every drawn shape with
    over (draw_shapes), in mark order, clipped to the plot as g.hp-annot
    is, so that it paints over the data (a rink's lines over opaque
    cells) and under the axes, rules and labels. Written whenever a shape
    has over (p.has_overlay), even when none of its figures is drawn, so
    that the group stays put from frame to frame, and never otherwise."""
    return [f'<g class="hp-overlay" clip-path="url(#{p.c.id}-clip)" aria-hidden="true">', *draw_shapes(p, True),
            '</g>']


def annot_labels(p: Plan) -> list[str]:
    """The annotations' labels, for g.hp-labels, in mark order, muted and
    without author classes. A RuleX's label is at the top of the plot,
    right of its rule, or left of it when that collides with a label placed
    before it or leaves the plot, and dropped when both do; a SpanX's
    likewise just inside its left edge, drawn only where it fits inside
    the range, with no flip. Both are
    x-anchored (hp-xa). A SpanY's sits at its right end, above its upper
    edge (below it when there is no room), as a Rule's does. Widths are
    estimated at LABEL_CHAR px a character, and labels are not truncated
    (Go measures and truncates them)."""
    i, L, R, T = p.c.id, p.left, p.right, p.top
    placed: list[tuple[float, float]] = []
    out = []
    for a in p.annots:
        if not (a.label and a.inside) or a.kind == 'shape':  # a shape's label is the description's only
            continue
        head = f'<text id="{i}-a-{a.key}-l" class="hp-label hp-rule-label'
        tail = f'fill="currentColor" fill-opacity="0.7">{xml_text(a.label)}</text>'
        if a.kind == 'spany':
            top = max(a.y0, T)  # the range's top edge, inside the plot
            ly = top - 5 if top - 17 >= 0 else top + 15
            out.append(f'{head}" x="{num(R)}" y="{num(ly)}" text-anchor="end" {tail}')
            continue
        w = len(a.label) * LABEL_CHAR
        tries = [(a.x0 + 4, 'start', a.x0 + 4, a.x0 + 4 + w)]
        if a.kind == 'rulex':
            tries.append((a.x0 - 4, 'end', a.x0 - 4 - w, a.x0 - 4))
        for tx, anchor, x0, x1 in tries:
            if x0 >= L and x1 <= R and (a.kind == 'rulex' or x1 <= a.x1) and all(x1 <= u or x0 >= v for u, v in placed):
                placed.append((x0, x1))
                out.append(f'{head} hp-xa" x="{num(tx)}" y="{num(T + 12)}" text-anchor="{anchor}" {tail}')
                break
    return out


def _describe_annots(p: Plan) -> str:
    """What the description adds for annotations, as Go writes it: one
    sentence per kind, in-domain ones only, the first 5 in mark order and
    how many more: " Marked: Deploy at 14:10:00; at 14:40:00; 2 more
    marks. Shaded: Maintenance from 14:30:00 to 14:45:00. Shaded on the y
    axis: Target from 40 to 60." ('' for none). Before them come the labels
    of the drawn shapes, in mark order, each a sentence of its own, with a
    full stop added unless it ends in '.', '!' or '?' ("Drawn over a
    rink.")."""
    out = []
    for a in p.annots:
        if a.kind == 'shape' and (s := a.label.strip()):
            out.append(f' {s}' if s.endswith(('.', '!', '?')) else f' {s}.')
    for word, kind, more in (('Marked', 'rulex', 'mark'), ('Shaded', 'spanx', 'range'),
                             (f'Shaded on the {"value" if p.turn else "y"} axis', 'spany', 'range')):
        items = []
        for a in p.annots:
            if a.kind != kind or not a.inside:
                continue
            where = f'at {a.ends[0]}' if kind == 'rulex' else f'from {a.ends[0]} to {a.ends[1]}'
            items.append(f'{a.label} {where}' if a.label else where)
        if not items:
            continue
        n = len(items) - 5
        rest = [f'{n} more {more}{"s" if n > 1 else ""}'] if n > 0 else []
        out.append(f' {word}: {"; ".join(items[:5] + rest)}.')
    return ''.join(out)


# ---- Cells (Go's Cells, ADR 0008) --------------------------------------------
#
# A Cells mark is checked and turned into a CellsMark (check_cells): a
# Mark of kind 'cells' with one point per cell, at its centre, so that
# the x mapper, mark_list, the mode chooser (xy), points_xy and the
# table see it as they see dots, and its Grid for the rest: the cells'
# edges, ramp classes, keys, headings and values.

def value_form(v: float) -> str:
    """A finite number as Go's formatValue writes it, the plain form of a
    cell's value and of a threshold when Cells.format is None: four
    significant digits under 1,000 ("0.05", "0.4167", "12.5"; under 1e-4
    scientific, "1.5×10⁻⁹"), a whole number with grouped thousands up to
    100,000 ("12,345"), then four significant digits with a K, M, B or T
    suffix ("123.5K"; from 1e15 scientific), and a minus sign (U+2212)
    for a negative one."""
    a = abs(v)
    if a == 0:
        return '0'
    sign = MINUS if v < 0 else ''
    if a >= 1e5 or a < 1e-4:  # compact's scientific and suffixed forms are formatValue's
        return sign + compact(a)
    if a >= 1000:
        return sign + f'{int(_round_half_up(a)):,}'
    d = max(0, min(3 - math.floor(math.log10(a)), 8))
    t = _round_half_up(a * 10 ** d) / 10 ** d
    return sign + (number(t) if t < 1000 else '1,000')  # 999.96 is "1,000", where a size is "1K"


@dataclass
class Grid:
    """A Cells mark as the renderer sees it (Go's cellGrid): the grid, its
    values (finite, or None for a missing one) and thresholds, and per
    cell its ramp class (1 to 7, or 0 for a cell not drawn) and its id key
    ('' for a cell not drawn), both set by check_cells."""
    x0: float
    y0: float
    size: float
    cols: int
    rows: int
    edges: list[float]
    format: Optional[Callable[[float], str]] = None
    headings: Sequence[str] = ()
    texts: Sequence[str] = ()
    vals: list[Optional[float]] = field(default_factory=list)
    q: list[int] = field(default_factory=list)
    key: list[str] = field(default_factory=list)

    def edge_x(self, c: int) -> float:
        """The x of grid line c: x0 + c·size, computed as Go computes it (a
        product, then a sum, never fused), so that every port finds the
        same edges and centres (spec §3.3)."""
        return self.x0 + c * self.size

    def edge_y(self, r: int) -> float:
        """The y of grid line r; see edge_x."""
        return self.y0 + r * self.size

    def centre_x(self, c: int) -> float:
        """The x of the centre of the cells in column c."""
        return self.x0 + (c + 0.5) * self.size

    def centre_y(self, r: int) -> float:
        """The y of the centre of the cells in row r."""
        return self.y0 + (r + 0.5) * self.size

    def step(self, v: float) -> int:
        """The step of v among the thresholds: 1 below the first edge, up
        to len(edges) + 1 at or above the last."""
        return 1 + sum(v >= t for t in self.edges)

    def ramp(self, v: float) -> int:
        """The ramp class of v, 1 to 7 (RAMP_CLASSES)."""
        return RAMP_CLASSES[len(self.edges) + 1][self.step(v) - 1]

    def ramp_keys(self) -> list[tuple[int, str]]:
        """The legend's keys to the steps, each its ramp class and its range
        ("< 10%", "10%–20%", "≥ 40%"). They depend on the thresholds only,
        so the legend stays put while values change."""
        at = [self.number(t) for t in self.edges]
        return list(zip(RAMP_CLASSES[len(at) + 1],
                        [f'< {at[0]}', *(f'{a}–{b}' for a, b in zip(at, at[1:])), f'≥ {at[-1]}']))

    def number(self, v: float) -> str:
        """A value or a threshold as text: Cells.format's (the missing form
        when it writes nothing), or value_form's."""
        if self.format is not None:
            return dash_text(self.format(v)) or DASH
        return value_form(v)


@dataclass
class CellsMark(Mark):
    """A Cells mark as plan() hands it on (check_cells): a Mark of kind
    'cells' whose xs are its cells' centres and whose ys their values,
    with its grid."""
    grid: Optional[Grid] = None


def check_cells(i: int, m: Cells, c: Chart) -> CellsMark:
    """A Cells mark's grid, checked as Go's checkCells checks it, as a
    CellsMark: x0 and y0 finite, size finite and positive, cols a whole
    number from 1, values a whole number of rows and at most MAX_CELLS,
    the grid's far edges within ±1e300, 1 to 6 thresholds, finite and
    strictly ascending, headings and texts (when given) one per value,
    and with a numeric c.x_domain each of its edges inside the grid on a
    grid line (within 1e-9·size), so that no cell straddles it. Values
    are never an error: a missing one is a cell not drawn. Each drawn
    cell's key is the hash of "{x}/{y}", its centre in the number form, in
    one key set per series in row-major order (spec §4.1), so a cell's id
    stays put as other cells empty or fill."""
    def fail(msg: str):
        raise ValueError(f'{_desc(i, m)}: {msg}')

    x0, y0, size = finite(m.x0), finite(m.y0), finite(m.size)
    if x0 is None or y0 is None:
        fail(f'x0 {_show(m.x0)} and y0 {_show(m.y0)} must be finite and within ±1e300')
    if size is None or not size > 0:
        fail(f'size {_show(m.size)} must be finite and positive')
    if isinstance(m.cols, bool) or not isinstance(m.cols, int) or m.cols < 1:
        fail(f'cols {m.cols!r} must be a whole number, at least 1')
    n, cols = len(m.values), m.cols
    if n % cols:
        fail(f'values has {n} values, not a whole number of rows of cols {cols}')
    if n > MAX_CELLS:
        fail(f'the grid has {n} cells, more than {MAX_CELLS}')
    edges = [finite(t) for t in m.thresholds]
    g = Grid(x0, y0, size, cols, n // cols, edges, m.format, m.headings or (), m.texts or ())
    if finite(g.edge_x(g.cols)) is None or finite(g.edge_y(g.rows)) is None:
        fail(f"the grid's far edges ({_show(g.edge_x(g.cols))}, {_show(g.edge_y(g.rows))}) are beyond ±1e300")
    if not 1 <= len(edges) <= 6:
        fail(f'thresholds has {len(edges)} edges; give 1 to 6')
    if None in edges or any(not b > a for a, b in zip(edges, edges[1:])):
        fail(f'thresholds {list(m.thresholds)!r} must be finite and strictly ascending')
    for what in ('headings', 'texts'):
        if (got := getattr(m, what)) is not None and len(got) != n:
            fail(f'{what} has {len(got)} values but values has {n}')
    d = c.x_domain
    if d is not None and not isinstance(d[0], datetime) and (lo := finite(d[0])) is not None \
            and (hi := finite(d[1])) is not None and lo != hi and (n or not (c.shared and c.shared.gave(d))):
        for e in (min(lo, hi), max(lo, hi)):
            if e <= g.edge_x(0) or e >= g.edge_x(cols):
                continue
            k = math.floor((e - x0) / size + 0.5)  # Go's math.Round, for a quotient above zero
            if abs(g.edge_x(k) - e) > 1e-9 * size:
                fail(f'x_domain edge {number(e)} cuts through a column of cells; start the grid or the domain '
                     'on a grid line')
    g.vals = [finite(v) for v in m.values]
    g.q = [0 if v is None else g.ramp(v) for v in g.vals]
    drawn = [j for j, q in enumerate(g.q) if q]
    g.key = [''] * n
    for j, k in zip(drawn, keys(f'{number(g.centre_x(j % cols))}/{number(g.centre_y(j // cols))}' for j in drawn)):
        g.key[j] = k
    return CellsMark('cells', m.name, [g.centre_x(j % cols) for j in range(n)], list(g.vals), css=m.css, slot=m.slot, grid=g)


def cell_edges(s: Series) -> None:
    """A cells series' edges: each drawn cell's centre y as its hi (so it
    is plotted there and hovered at its centre), None for the others; lo
    is None throughout. The grid's own edges join the y domain in plan()."""
    g = s.grid
    for pt in s.points:
        pt.lo = None
        pt.hi = g.centre_y(pt.cell // g.cols) if pt.v is not None and pt.k is not None else None


def cell_value(s: Series, pt: Point) -> str:
    """A cell's value as its tooltip, its native title and its table row
    read it: its texts entry, or its value through Cells.format or
    value_form (not the chart's unit or decimals: the grid's units are
    not y's)."""
    g = s.grid
    if pt.cell < len(g.texts) and g.texts[pt.cell]:
        return dash_text(g.texts[pt.cell])
    return DASH if pt.v is None else g.number(pt.v)


def cell_heading(p: Plan, s: Series, i: int) -> str:
    """Cell i's heading: its headings entry, or its x and y ranges,
    "65–70, 20–25", x as the ticks write it and y as values are written,
    with the chart's unit."""
    g = s.grid
    if i < len(g.headings) and g.headings[i]:
        return g.headings[i]
    c, r = i % g.cols, i // g.cols

    def y(v: float) -> str:
        return number(round(v, p.c.decimals))
    return (f'{number(clean(g.edge_x(c)))}–{number(clean(g.edge_x(c + 1)))}, '
            f'{y(g.edge_y(r))}–{y(g.edge_y(r + 1))}{p.c.unit}')


def draw_cells(p: Plan, s: Series) -> list[str]:
    """A cells series' drawn cells, in row-major order (bottom row first):
    each a rectangle path.hp-cell.hp-q{N}, its ramp class, with the id
    {chart}-c-{seriesKey}-{cellKey} (spec §4.1) and a native <title>
    ("{series} · {heading}: {value}"), filled in currentColor at its
    class's fallback opacity (RAMP_OPACITY). A cell outside the x domain is
    drawn and clipped."""
    g, out = s.grid, []
    for pt in s.points:
        if not (q := g.q[pt.cell]):
            continue
        c, r = pt.cell % g.cols, pt.cell // g.cols
        lx, rx = p.x.px(g.edge_x(c)), p.x.px(g.edge_x(c + 1))
        b, t = p.y.py(g.edge_y(r)), p.y.py(g.edge_y(r + 1))
        title = f'{s.name} · {cell_heading(p, s, pt.cell)}: {cell_value(s, pt)}'
        out.append(f'<path id="{p.c.id}-c-{s.key}-{g.key[pt.cell]}" class="hp-cell hp-q{q}" '
                   f'd="M{num(lx)},{num(b)}H{num(rx)}V{num(t)}H{num(lx)}Z" fill="currentColor" '
                   f'fill-opacity="{RAMP_OPACITY[q]}"><title>{xml_text(title)}</title></path>')
    return out


def cell_legend(s: Series) -> list[tuple[str, str, str, str]]:
    """The legend's ramp keys for a cells series, one per step with its
    range (Grid.ramp_keys), as _legend's entries: a swatch of class hp-key
    hp-q{N} at the class's fallback opacity, without the series' slot or
    author classes."""
    return [(f'hp-key hp-q{q}', 'swatch', label, RAMP_OPACITY[q]) for q, label in s.grid.ramp_keys()]


def describe_cells(p: Plan, s: Series) -> str:
    """The description's sentences on a cells series' drawn cells inside
    the x domain, as Go writes them: how many, the grid, the range of
    their values and the number of steps, and the highest three (ties in
    row-major order), so that a screen reader hears the hot spots without
    reading every row."""
    g = s.grid
    inside = [pt for pt in s.plotted() if p.x.inside(pt.x)]
    out = f' Cells of {s.name}: '
    if not inside:
        return out + 'none with a value.'
    count = '1 cell' if len(inside) == 1 else f'{len(inside)} cells'
    size = value_form(g.size)
    out += (f'{count} of {size} by {size} over x {number(clean(g.edge_x(0)))} to {number(clean(g.edge_x(g.cols)))} '
            f'and y {p.fmt(g.edge_y(0))} to {p.fmt(g.edge_y(g.rows))}')
    vs = [pt.v for pt in inside]
    out += f'; values {g.number(min(vs))} to {g.number(max(vs))} in {len(g.edges) + 1} steps.'
    top = sorted(inside, key=lambda pt: -pt.v)[:MAX_CELLS_NAMED]  # stable: ties stay in row-major order
    return out + ' Highest: ' + '; '.join(f'{g.number(pt.v)} at {cell_heading(p, s, pt.cell)}' for pt in top) + '.'


# The binning helpers that feed Cells (Go's BinXY, Ratio and
# NiceThresholds): pure, deterministic, and they never raise on data.

def _bin_index(v, n: int, edge: Callable[[int], float]) -> int:
    """The bin of v among n bins whose edges edge(0) to edge(n) ascend,
    the last bin closed, or -1 when v is missing or outside. The index is
    estimated, then moved to the bin whose computed edges hold v, so that
    a value on an edge lands where the edges drawn for it say."""
    lo, hi = edge(0), edge(n)
    f = finite(v)
    if f is None or f < lo or f > hi:
        return -1
    if f == hi:
        return n - 1
    i = max(0, min(math.floor(n * ((f - lo) / (hi - lo))), n - 1))
    while i > 0 and f < edge(i):
        i -= 1
    while i < n - 1 and f >= edge(i + 1):
        i += 1
    return i


def bin_xy(xs: Sequence, ys: Sequence, x0: float, y0: float, size: float, cols: int,
           rows: int) -> Optional[list[float]]:
    """The number of points (xs[i], ys[i]) in each cell of the grid Cells
    draws with the same x0, y0, size and cols, row-major and bottom row
    first, its edges computed as Cells computes them (Go's BinXY). The
    last column and row are closed, so a point on the grid's right or top
    edge counts in them. A point with a missing coordinate (None, not
    finite or beyond ±1e300) or outside the grid is skipped, and xs and ys
    pair up to the shorter. An empty cell is NaN, not 0, so Cells leaves
    it empty. None when size is not finite and positive, x0 or y0 is
    missing, cols or rows is below 1, or the grid would hold more than
    MAX_CELLS cells."""
    x0, y0, size = finite(x0), finite(y0), finite(size)
    whole = all(isinstance(k, int) and not isinstance(k, bool) for k in (cols, rows))
    if size is None or not size > 0 or x0 is None or y0 is None or not whole or cols < 1 or rows < 1 \
            or cols > MAX_CELLS // rows:
        return None
    g = Grid(x0, y0, size, cols, rows, [])
    if finite(g.edge_x(cols)) is None or finite(g.edge_y(rows)) is None:
        return None
    out = [math.nan] * (cols * rows)
    for xv, yv in zip(xs, ys):
        c, r = _bin_index(xv, cols, g.edge_x), _bin_index(yv, rows, g.edge_y)
        if c < 0 or r < 0:
            continue
        k = r * cols + c
        out[k] = 1.0 if math.isnan(out[k]) else out[k] + 1
    return out


def ratio(num: Sequence, den: Sequence, min_den: float = 0) -> list[float]:
    """num[i] / den[i] for each cell, a rate such as goals per shot, one
    per entry of den (Go's Ratio). A cell is NaN, empty, where its
    denominator is missing, zero or below min_den, so that one goal from
    one shot does not read as the hottest cell. A missing numerator (None
    or NaN, as bin_xy gives a cell with shots but no goals, or past the
    end of num) over a valid denominator counts as 0: no goals from 12
    shots is 0, the lowest step, not an empty cell. An infinite numerator,
    or a ratio beyond ±1e300, is NaN."""
    out = []
    for i, d in enumerate(den):
        f, r = finite(d), math.nan
        if f is not None and f != 0 and not f < min_den:
            n = num[i] if i < len(num) else None
            if n is None or isinstance(n, (str, bytes)):
                n = 0.0
            try:
                n = float(n)
            except (TypeError, ValueError, OverflowError):
                n = math.inf  # not a number at all: NaN, as an infinite numerator
            if math.isnan(n):
                n = 0.0
            if (q := finite(n / f)) is not None:
                r = q
        out.append(r)
    return out


NICE_MANTISSAS = (10, 20, 25, 50, 100)  # nice_thresholds' steps, times a power of ten: 1, 2, 2.5 and 5


def _decimal(n: float, e: int) -> float:
    """n × 10^e for a whole n, correctly rounded, so that an edge such as
    0.3 prints as 0.3, not 0.30000000000000004 (Go's decimal)."""
    return n * _pow10(e) if e >= 0 else n / _pow10(-e)


def nice_thresholds(values: Iterable, n: int) -> Optional[list[float]]:
    """n − 1 ascending, round edges that split the range of the valid
    values (missing ones are ignored) into n steps of equal width: a step
    of 1, 2, 2.5 or 5 times a power of ten, the first edge one step above
    a multiple of the step at or below the smallest value (Go's
    NiceThresholds). Valid as Cells.thresholds. Thresholds decide the
    colours, so a live chart runs this once per period (a game, a season)
    and passes its result to every frame. None when n is not 2 to 7, no
    value is valid, or the values are too large for their spread to give
    n − 1 distinct edges. A single distinct value v is spread over v to 2v
    (0 to 1 for zero)."""
    if isinstance(n, bool) or not isinstance(n, int) or not 2 <= n <= 7:
        return None
    vs = [f for v in values if (f := finite(v)) is not None]
    if not vs:
        return None
    lo, hi = min(vs), max(vs)
    if lo == hi:
        lo, hi = (0.0, 1.0) if lo == 0 else (min(lo, 2 * lo), max(lo, 2 * lo))
    raw = (hi - lo) / n
    if finite(raw) is None or raw == 0:
        return None
    e = math.floor(math.log10(raw)) - 1
    for _ in range(4):
        for m in NICE_MANTISSAS:
            step = m * _pow10(e)
            if step < raw:
                continue
            if not math.isfinite(lo / step):
                return None
            k = float(math.floor(lo / step))
            if (k + n) * step < hi:
                continue
            edges = [_decimal((k + (j + 1)) * m, e) for j in range(n - 1)]
            if any(finite(t) is None for t in edges) or any(not b > a for a, b in zip(edges, edges[1:])):
                return None
            return edges
        e += 1
    return None


# ---- Bins (Go's Bins, spec §4.2) ----------------------------------------------
#
# A Bins mark is checked and turned into a BinsMark (check_bins): a Mark of
# kind 'bins' with one point per interval, at its centre, so that the x
# mapper, mark_list, stack and the table see it as they see other marks,
# and its edges for the rest: the domain, the headings and the bars.

BIN_GAP = 1  # px between intervals, half of it on each side
BIN_GROUP_GAP, MAX_BIN_GROUP_GAP = 0.2, 8  # the gap around side by side bins: a share of the interval, at most 8 px
MIN_GAP_BIN = 3  # px: narrower intervals have no gap, which would take over a third of the ink
DAY = timedelta(days=1)


@dataclass
class BinsMark(Mark):
    """A Bins mark as plan() hands it on (check_bins): a Mark of kind
    'bins' whose xs are its intervals' centres, with its edges as floats
    or as UTC datetimes (empty when it has no intervals)."""
    edges: Sequence = ()


def _uneven_at(e: Sequence[float]) -> int:
    """The first interval of the ascending edges e whose width is not that
    of interval 0, or 0 when they are even, as Go's unevenAt: to within
    1e-9 of the width, plus the rounding of the edges themselves (a few
    units in the last place of the largest)."""
    w = e[1] - e[0]
    tol = 1e-9 * w + 2.0 ** -50 * max(abs(e[0]), abs(e[-1]))
    return next((i for i in range(1, len(e) - 1) if abs(e[i + 1] - e[i] - w) > tol), 0)


def check_bins(i: int, m: Bins) -> BinsMark:
    """A Bins mark checked as Go's checkBins checks it, as a BinsMark:
    edges all numbers (finite and within ±1e300) or all aware datetimes,
    one more than ys, strictly increasing and evenly spaced (datetimes
    exactly, numbers to one part in 1e9), and wide enough to have a centre
    between them. No values and at most one edge is a series with no
    intervals. A centre is (a + b) / 2, or halfway in time, rounded down
    to the microsecond; datetimes go to UTC first, since Python subtracts
    two of one time zone by the clock on the wall."""
    def fail(msg: str):
        raise ValueError(f'{_desc(i, m)}: {msg}')

    e, n = list(m.edges), len(m.ys)
    if not n and len(e) <= 1:
        return BinsMark('bins', m.name, [], [], css=m.css, slot=m.slot)
    if len(e) != n + 1:
        fail(f'edges has {len(e)} values; want {n + 1} (one more than ys)')
    times = isinstance(e[0], datetime)
    if times:
        for j, t in enumerate(e):
            if not isinstance(t, datetime) or t.utcoffset() is None:
                fail(f'edges[{j}] {t!r} is not an aware datetime')
            try:
                e[j] = t.astimezone(timezone.utc)
            except OverflowError:
                fail(f'edges[{j}] {t} is outside years 1 to 9999 (UTC)')
    else:
        for j, v in enumerate(e):
            if (f := None if isinstance(v, bool) else finite(v)) is None:
                fail(f'edges[{j}] {v!r} must be a finite number within ±1e300, as every edge, or a datetime, as every '
                     'edge')
            e[j] = f
    text = time_value if times else number
    for j in range(1, n + 1):
        if not e[j] > e[j - 1]:
            fail(f'edges must increase (edge {j}, {text(e[j])}, is not above edge {j - 1}, {text(e[j - 1])})')
    wide = next((j for j in range(1, n) if e[j + 1] - e[j] != e[1] - e[0]), 0) if times else _uneven_at(e)
    if wide:
        def width(j: int) -> str:
            return str(e[j + 1] - e[j]) if times else value_form(e[j + 1] - e[j])
        fail(f'edges must be evenly spaced (interval {wide} is {width(wide)} wide, interval 0 is {width(0)})')
    mids = [a + (b - a) // 2 if times else (a + b) / 2 for a, b in zip(e, e[1:])]
    for j, mid in enumerate(mids if not times else ()):
        if not e[j] < mid < e[j + 1]:
            fail(f'interval {j}, from {number(e[j])} to {number(e[j + 1])}, is too narrow to have a centre')
    return BinsMark('bins', m.name, mids, list(m.ys), css=m.css, slot=m.slot, edges=e)


def bin_at(s: Series, xv) -> list[Point]:
    """The point of the interval of bins series s that holds x value xv, as
    bin_counts assigns values (from its first edge up to its second, the
    last interval closed): a list of one, or empty when none holds it or
    its value is missing."""
    e = s.edges
    i = bisect.bisect_right(e, xv) - 1
    if e and xv == e[-1]:
        i -= 1
    return [s.points[i]] if 0 <= i < len(s.points) and s.points[i].hi is not None else []


def _dashed(a: str, b: str) -> str:
    """The ends of a range joined by an en dash, spaced when either end
    holds a space; ends that read alike are written once."""
    if a == b:
        return a
    return f'{a} – {b}' if ' ' in a or ' ' in b else f'{a}–{b}'


def _date(t: datetime) -> str:
    """The date of t as Go writes one: "Mar 3, 2026"."""
    return f'{t:%b} {t.day}, {t.year}'


def _bin_ends(s: Series, x, i: int, j: int) -> tuple[str, str]:
    """The words for where intervals i to j of bins series s start and end:
    on a linear axis the edges as the ticks write them, on a time axis as
    headings write them. Intervals of whole days, midnight to midnight in
    the chart's time zone, are named by their first and last day while the
    heading has its default form (Chart.heading), which is a clock time."""
    e = s.edges
    if x.kind == 'linear':
        return number(clean(e[i])), number(clean(e[j + 1]))
    a, b = e[i].astimezone(x.tz), e[j + 1].astimezone(x.tz)
    if x.fmt == Chart.heading and (e[1] - e[0]) % DAY == timedelta(0) and not any(
            (t.hour, t.minute, t.second, t.microsecond) != (0, 0, 0, 0) for t in (v.astimezone(x.tz) for v in e)):
        return _date(a), _date(b - DAY)
    return x.heading(a), x.heading(b)


def bin_headings(s: Series, x) -> list[str]:
    """Each interval's heading (Go's binHeadings): "10–20", or "-20 to
    -10" from a negative number, whose sign would run into the dash; on a
    time axis both ends as headings write them, "14:05:00–14:10:00"; whole
    days "Mar 3, 2026", or "Mar 1, 2026 – Mar 7, 2026" (_bin_ends)."""
    out = []
    for i in range(len(s.points)):
        a, b = _bin_ends(s, x, i, i)
        out.append(f'{a} to {b}' if x.kind == 'linear' and s.edges[i] < 0 else _dashed(a, b))
    return out


def draw_bins(p: Plan, s: Series) -> list[str]:
    """The bars of bins series s: one path.hp-bar.hp-bin per interval with a
    value, with the id {chart}-b-{seriesKey}-{centreKey} (spec §4.1, one key
    set over every interval, drawn or not, so an id does not depend on
    which are drawn) and a native <title>. A bar fills its interval but
    for BIN_GAP; several series side by side share it 1 px apart with a
    wider gap around them, and stacked ones fill it, 2 px between segments,
    as Go's writeBins. Each edge is mapped once for both of its
    intervals, so neighbours meet exactly."""
    if not s.points:
        return []
    sets = [t for t in p.series if t.kind == 'bins']
    j, n = (0, 1) if p.c.stack else (s.bar, len(sets))
    at = [p.x.px(e) for e in s.edges]
    wide, gap, inner = p.x.raw_px(s.edges[1]) - p.x.raw_px(s.edges[0]), 0.0, 0.0
    if wide >= MIN_GAP_BIN:
        gap = BIN_GAP
        if n > 1:
            gap = max(BIN_GAP, min(wide * BIN_GROUP_GAP, MAX_BIN_GROUP_GAP))
            inner = BIN_GAP if (wide - gap) / n >= MIN_GAP_BIN else 0.0
    heads = bin_headings(s, p.x)
    out = []
    for i, (pt, k) in enumerate(zip(s.points, keys(pt.k for pt in s.points))):
        if pt.hi is None:
            continue
        x0, x1 = at[i] + gap / 2, max(at[i + 1] - gap / 2, at[i] + gap / 2)
        if n > 1:
            each = (x1 - x0 + inner) / n
            x0 += each * j
            x1 = x0 + each - inner
        base, top = p.y.py(p.y.clamp(pt.lo)), p.y.py(p.y.clamp(pt.hi))
        if p.c.stack and pt.lo != 0:
            base = max(base - 2, top) if top <= base else min(base + 2, top)
        out.append(f'<path id="{p.c.id}-b-{s.key}-{k}" class="hp-bar hp-bin" '
                   f'd="M{num(x0)},{num(base)}V{num(top)}H{num(x1)}V{num(base)}Z" fill="currentColor">'
                   f'<title>{xml_text(f"{s.name} · {heads[i]}: {value(p, s, pt)}")}</title></path>')
    return out


def _plural(n: int, thing: str) -> str:
    """"1 interval", "1,200 intervals"."""
    return f'{n:,} {thing}{"" if n == 1 else "s"}'


def _gap_words(g: timedelta) -> str:
    """g in its largest whole unit: "5 minutes", "1 day" (24 hours), "90
    seconds", "250 milliseconds", as Go's xGap.words."""
    us = g // timedelta(microseconds=1)
    for size, unit in ((86400_000_000, 'day'), (3600_000_000, 'hour'), (60_000_000, 'minute'), (1_000_000, 'second'),
                       (1000, 'millisecond')):
        if us % size == 0:
            return _plural(us // size, unit)
    return _plural(us, 'microsecond')


def describe_bins(p: Plan) -> tuple[str, bool]:
    """The description's words on the intervals in the x domain ("4
    intervals from 0 to 40.", "6 intervals of 5 minutes from 14:05:00 to
    14:35:00."), and whether they span the whole x axis, whose range then
    needs no words of its own; ('', False) when there are none."""
    s = next((s for s in p.series if s.kind == 'bins' and s.points), None)
    inside = [i for i, pt in enumerate(s.points) if p.x.inside(pt.x)] if s else []
    if not inside:
        return '', False
    i, j = inside[0], inside[-1]
    a, b = _bin_ends(s, p.x, i, j)
    of = f' of {_gap_words(s.edges[1] - s.edges[0])}' if p.x.kind == 'time' else ''
    return (f'{_plural(j - i + 1, "interval")}{of} from {a} to {b}.',
            tuple(p.x.domain) == (s.edges[i], s.edges[j + 1]))


def _describe_histogram(p: Plan) -> str:
    """The <desc> of a chart with bins, as the Go renderer writes it:
    "Histogram of Requests: 4 intervals from 0 to 40. Y axis 0 to 10."
    alone, "Histogram and line chart with 2 series: Requests, Fit. 12
    intervals from 0 to 120. …" with others; the x axis's range only when
    the intervals do not span it."""
    kinds = {s.kind for s in p.series}
    stacked = 'stacked ' if p.c.stack else ''
    also = [f'{stacked if k == "area" else ""}{k}' for k in ('area', 'line', 'dot') if k in kinds]
    out = ' and '.join([f'{stacked}histogram', *also]) + (' chart' if also else '')
    out = out[0].upper() + out[1:]
    data = not _nothing_drawn(p)
    words, whole = describe_bins(p) if data else ('', False)
    if len(p.series) == 1:
        out += f' of {p.series[0].name}' + (f': {words}' if words else '.')
    else:
        out += f' with {len(p.series)} series: {", ".join(s.name for s in p.series)}.' + (f' {words}' if words else '')
    xrange = f' {p.x.describe()}' if p.x and not whole else ''
    if not data:
        return f'{out} No data.{xrange}'
    return f'{out}{xrange} {p.y.describe(p.c.unit)}{_describe_sizes(p)}'


# The helpers that make a histogram's edges and counts from raw values
# (Go's BinEdges and BinCounts): pure, and they never raise on data.

MAX_BIN_EDGES = 10000  # the most intervals bin_edges aims for
BIN_STEPS = (1.0, 2.0, 5.0, 10.0)  # its widths, times a power of ten


def bin_edges(values: Iterable, n: int) -> Optional[list[float]]:
    """The edges of about n intervals that cover every valid value (missing
    ones are ignored), for Bins and bin_counts (Go's BinEdges). The
    intervals are 1, 2 or 5 times a power of ten wide and the edges whole
    multiples of that, so they read as round numbers; there may be fewer
    or more than n, by up to about half. They depend on the values' range:
    a live histogram computes them once, over a reference range. n is
    taken as 1 to MAX_BIN_EDGES. Values that are all the same get the one
    interval that holds them, one power of ten wide. None with no valid
    value; Bins(name, bin_edges(v, n) or [], bin_counts(...) or []) then
    draws an empty chart."""
    vs = [f for v in values if (f := finite(v)) is not None]
    if not vs:
        return None
    lo, hi = min(vs), max(vs)
    n = max(1, min(n, MAX_BIN_EDGES))
    mi, e = 0, 0
    if (raw := (hi - lo) / n) > 0:
        e = math.floor(math.log10(raw))
        p10 = _pow10(e)  # 0 for the smallest subnormals: the ratio is then past every step
        while mi < 3 and (raw / p10 if p10 else math.inf) > math.sqrt(BIN_STEPS[mi] * BIN_STEPS[mi + 1]):
            mi += 1
    elif lo != 0:
        e = math.floor(math.log10(abs(lo)))
    # Steps too fine for the values' magnitude give edges that repeat or
    # are uneven: take the next coarser one.
    while e <= 300:
        if mi >= 3:
            mi, e = 0, e + 1
        if (edges := _step_edges(lo, hi, BIN_STEPS[mi], e)) is not None:
            return edges
        mi += 1
    return [-MAX_VALUE, 0.0, MAX_VALUE]  # the widest range there is


def _step_edges(lo: float, hi: float, m: float, e: int) -> Optional[list[float]]:
    """The multiples of m × 10^e from the last at or below lo to the first
    at or above hi, at least two, or None when they are not valid as
    Bins.edges."""
    def at(k: float) -> float:
        return _decimal(k * m, e)

    step = finite(at(1))
    if not step:
        return None
    if not (math.isfinite(lo / step) and math.isfinite(hi / step)):
        return None
    k0, k1 = float(math.floor(lo / step)), float(math.ceil(hi / step))
    exact = 2.0 ** 52 / m  # the whole numbers k·m must stay exact
    if not (abs(k0) < exact and abs(k1) < exact) or k1 - k0 > 8 * MAX_BIN_EDGES:
        return None
    # The division rounds: hold the edges themselves to the values.
    while at(k0) > lo:
        k0 -= 1
    while at(k0 + 1) <= lo:
        k0 += 1
    k1 = max(k1, k0 + 1)
    while at(k1) < hi:
        k1 += 1
    while k1 > k0 + 1 and at(k1 - 1) >= hi:
        k1 -= 1
    edges = [at(k0 + i) + 0.0 for i in range(int(k1 - k0) + 1)]  # + 0.0: a -0 is 0
    if any(finite(v) is None for v in edges) or any(not a < (a + b) / 2 < b for a, b in zip(edges, edges[1:])):
        return None
    return None if _uneven_at(edges) else edges


def bin_counts(values: Iterable, edges: Optional[Sequence[float]]) -> Optional[list[int]]:
    """How many of the values fall in each interval between edges, for Bins
    (Go's BinCounts): entry i counts those in [edges[i], edges[i+1]), the
    last interval closed. Missing values and those outside the edges are
    not counted; an empty interval is 0. None with fewer than two edges.
    The edges must ascend, as bin_edges returns them."""
    if edges is None or len(edges) < 2:
        return None
    out = [0] * (len(edges) - 1)
    for v in values:
        if (f := finite(v)) is None:
            continue
        i = bisect.bisect_right(edges, f)
        if 0 < i < len(edges):
            out[i - 1] += 1
        elif i == len(edges) and f == edges[-1]:
            out[-1] += 1
    return out


DRAWERS = {'line': draw_line, 'area': draw_area, 'bar': draw_bar, 'bullet': draw_bullet, 'dot': draw_dot, 'waterfall': draw_waterfall,
           'box': draw_box, 'candle': draw_candle, 'cells': draw_cells, 'bins': draw_bins, 'dumbbell': draw_dumbbell,
           'diverging': draw_bar, 'rule': draw_rule}


def end_dot(p: Plan, s: Series) -> Optional[tuple[float, float]]:
    """The newest plotted point of a line or area inside the domain, for its
    end dot; none on a line with points, which has a dot there."""
    end = None
    if s.mark.points:
        return None
    for pt in _in_axis_order(p, s):
        if pt.hi is not None and p.x.inside(pt.x):
            end = (pt.px, p.y.py(pt.hi))
    return end


def _in_plot(p: Plan, px: float, py: float) -> bool:
    """Whether a point lies inside the clip-padded plot."""
    return p.left - 6 <= px <= p.right + 6 and p.top - 6 <= py <= p.bottom + 6


# ---- Stage 4b: tips writers, one per mode (spec §3.5) ------------------------

def _entries(p: Plan, r: Row) -> list:
    """[slot, name, value] for every series, in series order, the value
    DASH where a series has none. Several points of a series at one x list
    every value, joined by ", " (as in the Go and Node renderers); the
    labels of dots there follow the series name, joined the same way. A
    value with parts (a waterfall step) is its parts joined (value), and
    several bubbles at one x merge part by part (parts_at)."""
    out = []
    for s, pts in zip(p.series, r.points):
        labels = ', '.join(pt.label for pt in pts if pt.label)
        if part_labels(s):  # parts merged part by part (parts_at), as in Go
            v = join_parts(parts_at(p, s, pts)) if pts else DASH
        else:
            v = ', '.join(value(p, s, pt) for pt in pts) if pts else DASH
        out.append([s.slot, f'{s.name} · {labels}' if labels else s.name, v])
    return out


def tips_x(p: Plan) -> dict:
    return {'mode': 'x', 'xs': [coord(r.px) for r in p.rows], 'bw': 0, 'top': coord(p.top),
            'bottom': coord(p.bottom), 'rows': [{'t': r.t, 'k': r.k, 'v': _entries(p, r)} for r in p.rows]}


def tips_band(p: Plan) -> dict:
    return {'mode': 'band', 'xs': [coord(r.px) for r in p.rows], 'bw': coord(p.x.bw), 'top': coord(p.top),
            'bottom': coord(p.bottom), 'rows': [{'t': r.t, 'k': r.k, 'v': _entries(p, r)} for r in p.rows]}


def xy_heading(p: Plan, s: Series, pt: Point) -> str:
    """A point's heading in its mode xy row: its x, after its label when it
    has one, or a cell's heading (cell_heading). Its table row heads with
    its x alone, the label having a column of its own."""
    if s.kind == 'cells':
        return cell_heading(p, s, pt.cell)
    return f'{pt.label} · {p.x.heading(pt.x)}' if pt.label else p.x.heading(pt.x)


def tips_xy(p: Plan) -> dict:
    """One point and one row per plotted point. A label heads the row,
    ahead of the x value; the row lists the point's own series only. pts
    hold the centres, bubbles' and cells' too. A cell's row is headed by
    its heading and keyed by its centre's x, and its entry has slot 0, no
    colour key: the ramp, not the slot, colours it (ADR 0008)."""
    return {'mode': 'xy', 'pts': [[coord(pt.px), coord(p.y.py(pt.hi))] for _, pt in p.points],
            'rows': [{'t': xy_heading(p, s, pt), 'k': pt.k,
                      'v': [[0 if s.kind == 'cells' else s.slot, s.name, value(p, s, pt)]]} for s, pt in p.points]}


def tips_el(p: Plan) -> dict:
    """A horizontal chart's rows, read as mode band's, each with its anchor
    (render_rows.anchors)."""
    import render_rows  # here, because it imports this module
    return {'mode': 'el', 'pts': [[coord(x), coord(y)] for x, y in render_rows.anchors(p)],
            'rows': [{'t': r.t, 'k': r.k, 'v': _entries(p, r)} for r in p.rows]}


TIPS_WRITERS = {'x': tips_x, 'band': tips_band, 'xy': tips_xy, 'el': tips_el}


# ---- Stage 5: table writers (spec §3.8) --------------------------------------

def _x_head(p: Plan) -> str:
    if p.c.x_label:
        return p.c.x_label
    if any(s.kind == 'waterfall' for s in p.series):
        return 'Step'
    kind = p.x.kind if p.x else 'time'
    return {'band': 'Category', 'linear': 'X', 'log': 'X'}.get(kind, 'Time')


def _labelled(p: Plan) -> bool:
    return any(s.kind == 'dot' and s.mark.labels is not None for s in p.series)


def table_flat(p: Plan) -> str:
    """Modes x, band and el: one row per hover row, in the same order and with
    the same formatted values, one column per series, and the ids of §4.1.
    A band row shares its key with the category's bars. Dot labels, when
    there are any, fill a first column.

    A series whose values have parts (a waterfall, a box, a candle) has one column
    per part instead, headed <th scope="col" data-hp-part="{label}">, each
    cell one part's value or the missing form; joined with join_parts they
    give the row's value (§3.8). With one such series the header is one
    row. With several (box series side by side) it is two: the first holds
    the other columns' headers (rowspan="2") and a
    <th scope="colgroup" colspan="n"> per series with parts, the second
    their part headers."""
    c, labelled = p.c, _labelled(p)
    two = sum(part_labels(s) is not None for s in p.series) > 1
    span = ' rowspan="2"' if two else ''
    names = ['Label'] * labelled + [_x_head(p)]
    head = ''.join(f'<th scope="col"{span}>{xml_text(n)}</th>' for n in names)
    sub = ''  # the second header row
    for s in p.series:
        if (labels := part_labels(s)) is None:
            head += f'<th scope="col"{span}>{xml_text(s.name)}</th>'
            continue
        cols = ''.join(f'<th scope="col" data-hp-part="{xml_attr(l)}">{xml_text(l or s.name)}</th>' for l in labels)
        if two:
            head += f'<th scope="colgroup" colspan="{len(labels)}">{xml_text(s.name)}</th>'
            sub += cols
        else:
            head += cols
    body = []
    for rk, r in zip(keys(r.k for r in p.rows), p.rows):
        lead = ''
        if labelled:
            lead = _value_cell(dash_text(', '.join(pt.label for pts in r.points for pt in pts if pt.label)))
        cells = ''
        for s, pts, (_, _, v) in zip(p.series, r.points, _entries(p, r)):
            if part_labels(s):  # bubbles at a repeated x merge part by part, so the cells join to the value
                cells += ''.join(MISSING_CELL if pv is None else f'<td>{xml_text(wire_text(pv))}</td>'
                                 for _, pv in parts_at(p, s, pts))
            else:
                cells += f'<td>{xml_text(wire_text(v))}</td>' if pts else MISSING_CELL
        body.append(f'<tr id="{c.id}-r-{rk}">{lead}<th scope="row">{xml_text(wire_text(r.t))}</th>{cells}</tr>')
    return _table(c, [head, sub] if two else [head], body)


def table_point(p: Plan) -> str:
    """Mode xy: one row per point, in the metadata's order, headed by its x.
    Row ids are {seriesKey}-{key}, from one key set per series (§4.1).

    When any dot has sizes (bubbles), the Y column becomes two part columns
    shared by every series, still under one header row: the y value
    (data-hp-part="") and the size (data-hp-part="{label}"). A plain dot's
    size cell is the missing form, so joining a row's part cells gives its
    value: "40; Requests 5000" for a bubble, "40" for a plain dot (§3.8).

    A drawn cell inside the x domain has a row too, headed by its heading
    and holding its value, its id sharing its cell's key (§4.1). In a
    chart of cells alone the columns are "Cell" and the series' name;
    beside dots the value column is "Value"."""
    c, labelled, multi = p.c, _labelled(p), len(p.series) > 1
    sized = next((s for s in p.series if s.sized), None)
    x_head, y_head = _x_head(p), 'Y'
    if any(s.kind == 'cells' for s in p.series):
        x_head, y_head = (x_head, 'Value') if multi else ('Cell', p.series[0].name)
    names = ['Label'] * labelled + ['Series'] * multi + [x_head] + [y_head] * (sized is None)
    head = ''.join(f'<th scope="col">{xml_text(n)}</th>' for n in names)
    if sized is not None:
        head += (f'<th scope="col" data-hp-part="">{xml_text(y_head)}</th>'
                 f'<th scope="col" data-hp-part="{xml_attr(sized.size_label)}">{xml_text(sized.size_label)}</th>')
    body = []
    for s in p.series:
        mine = [pt for t, pt in p.points if t is s]
        row_keys = [s.grid.key[pt.cell] for pt in mine] if s.kind == 'cells' else keys(pt.k for pt in mine)
        for rk, pt in zip(row_keys, mine):
            cells = _value_cell(dash_text(pt.label)) * labelled + _value_cell(dash_text(s.name)) * multi
            vals = _value_cell(value(p, s, pt) if s.kind == 'cells' else p.fmt(pt.v))
            if sized is not None:
                vals += _value_cell(size_text(p, pt.size) if s.sized else DASH)
            th = cell_heading(p, s, pt.cell) if s.kind == 'cells' else p.x.heading(pt.x)  # a label has its column
            body.append(f'<tr id="{c.id}-r-{s.key}-{rk}">{cells}<th scope="row">{xml_text(th)}</th>{vals}</tr>')
    return _table(c, [head], body)


def _value_cell(v: str) -> str:
    """A value's cell, or the missing form for the dash."""
    return MISSING_CELL if v == DASH else f'<td>{xml_text(v)}</td>'


def _table(c: Chart, head: list[str], body: list[str], foot: str = '') -> str:
    """The table, its head one <tr> per entry of head, with a <tfoot> when
    foot, its rows, is given."""
    rows = ''.join(f'<tr>{h}</tr>' for h in head)
    return (f'<table class="hp-table" id="{c.id}-table"><caption>{xml_text(c.title)}</caption>'
            f'<thead>{rows}</thead><tbody>{"".join(body)}</tbody>{f"<tfoot>{foot}</tfoot>" if foot else ""}</table>')


TABLE_WRITERS = {'flat': table_flat, 'point': table_point}


# ---- The chart ----------------------------------------------------------------

def render(c: Chart) -> tuple[str, str]:
    """One frame of chart c: (svg, table). A chart with an element mark
    (ELEMENTS) goes to the module of the first of them, which shares no
    axes with what follows."""
    import render_el  # here, because they import this module
    import render_heatmap
    import render_radar
    import render_ranges
    import render_rows
    import render_treemap
    import render_units
    el = next((m for m in c.marks if isinstance(m, ELEMENTS)), None)
    if el is not None:
        render_rows.check_horizontal(c)
        draw = {'pie': render_el.render, 'funnel': render_rows.render_funnel, 'treemap': render_treemap.render,
                'gauge': render_ranges.render_gauge, 'heatmap': render_heatmap.render, 'radar': render_radar.render,
                'units': render_units.render}
        return draw[el.kind](c)
    p = plan(c)
    return (render_rows.svg if p.turn else _svg)(p), TABLE_WRITERS['point' if p.mode == 'xy' else 'flat'](p)


def legend_entries(series: list[Series]) -> list[tuple[str, str, str, str]]:
    """The legend's entries, in series order, as (key class, key shape,
    label, fill-opacity or ''): a dot series or a dumbbell a dot, or its symbol's name
    (SYMBOLS) when it is drawn as one, any other a swatch, and a candle
    series, as in Go, its encoding rather than its name (which the title
    and tooltips carry): a hollow "Up" key and a filled "Down" key in its
    colour, the classes of its candles. A cells series' entries are
    its ramp keys, one per step (cell_legend). A chart draws a legend only
    with several series or with cells, so a lone candle has none and a
    candle with a moving average shows Up, Down and the average. Every key
    but a ramp key ends with its series' author classes, after the hp-*
    ones (spec §3.3)."""
    out = []
    for s in series:
        cls = f'hp-key hp-s{s.slot}'
        if s.kind == 'candle':
            out += [(s.classes(f'{cls} hp-up'), 'hollow', 'Up', ''),
                    (s.classes(f'{cls} hp-down'), 'swatch', 'Down', '')]
        elif s.kind == 'cells':
            out += cell_legend(s)
        else:
            out.append((s.classes(cls), s.symbol or ('dot' if s.kind in ('dot', 'dumbbell') else 'swatch'), s.name, ''))
    return out


def _svg_head(c: Chart, box: tuple[float, float, float, float], clip: float, scales: str, desc: str,
              animate: bool, num: Callable[[float], str] = num) -> list[str]:
    """The root's start tag, with its geometry (box is the plot; scales the
    data-hp-x and data-hp-y attributes, or ''), <title>, <desc> and the
    clip. num writes a coordinate."""
    L, T, R, B = box
    W, H = c.width, c.height
    i = c.id  # checked by _check_id: safe in attributes and url(#...)
    return [f'<svg xmlns="http://www.w3.org/2000/svg" id="{i}" class="hp{" hp-anim" if animate else ""}"'
            f' viewBox="0 0 {number(W)} {number(H)}" width="{number(W)}" height="{number(H)}"'
            f' role="img" aria-labelledby="{i}-title" aria-describedby="{i}-desc" tabindex="0"'
            # spec §4.2: the scales actually used to draw this frame.
            f' data-hp="1" data-hp-plot="{num(L)} {num(T)} {num(R)} {num(B)}"{scales}'
            f' font-family="{FONT}" font-size="12">',
            # spec §3.3: <title> and <desc> are the first two children.
            f'<title id="{i}-title">{xml_text(c.title)}</title>',
            f'<desc id="{i}-desc">{xml_text(desc)}</desc>',
            # The clip is padded a little, so strokes and end dots on the
            # plot's edge are not cut. The plot above is the unpadded area.
            f'<defs><clipPath id="{i}-clip"><rect x="{num(L - clip)}" y="{num(T - clip)}" '
            f'width="{num(R - L + 2 * clip)}" height="{num(B - T + 2 * clip)}"/></clipPath></defs>']


def key_svg(cls: str, shape: str, opacity: str, x: float, y: float) -> str:
    """One key of legend_entries, 10 px wide from x, its middle at y."""
    if shape in SYMBOLS:  # the outline alone, the middle of its height on the row's
        d = SYMBOLS[shape].outline(x + 5, y - DOT_RADIUS * SYMBOLS[shape].mid, DOT_RADIUS)
        return f'<path class="{cls}" d="{d}" fill="currentColor" data-hp-symbol="{shape}"/>'
    if shape == 'dot':
        return f'<circle class="{cls}" cx="{num(x + 5)}" cy="{num(y)}" r="4" fill="currentColor"/>'
    if shape == 'hollow':  # inset by half its stroke, so its outer size is the swatch's
        return (f'<rect class="{cls}" x="{num(x + UP_STROKE / 2)}" y="{num(y - 5 + UP_STROKE / 2)}" '
                f'width="{num(10 - UP_STROKE)}" height="{num(10 - UP_STROKE)}" rx="1.5" fill="none" '
                f'stroke="currentColor" stroke-width="{number(UP_STROKE)}"/>')
    fo = f' fill-opacity="{opacity}"' if opacity else ''
    return f'<rect class="{cls}" x="{num(x)}" y="{num(y - 5)}" width="10" height="10" rx="2" fill="currentColor"{fo}/>'


def _legend_svg(p: Plan) -> list[str]:
    """g.hp-legend with the entries of legend_entries in one row, or those
    of a legend that wraps (Plan.keys), or nothing."""
    if not p.legend:
        return []
    if p.keys:
        import render_el  # here, because it imports this module
        return render_el.legend_svg(p.keys)
    out = ['<g class="hp-legend" aria-hidden="true">']
    lx = 0.0
    for cls, shape, label, opacity in legend_entries(p.series):
        out.append(f'<g class="hp-legend-item">{key_svg(cls, shape, opacity, lx, 9)}<text class="hp-legend-label" x="{num(lx + 16)}" '
                   f'y="9" dy="0.32em" fill="currentColor" fill-opacity="0.7">{xml_text(label)}</text></g>')
        lx += 16 + len(label) * 6.5 + 14
    out.append('</g>')
    return out


def _groups_svg(p: Plan) -> list[str]:
    """One group per series, its id from the series key (§4.1), with what
    its drawer draws, after the lines of a dumbbell chart, which are of no
    one series."""
    out = []
    if any(s.kind == 'dumbbell' for s in p.series):
        import render_comparisons  # here, because it imports this module
        out += render_comparisons.links(p)
    for s in p.series:
        sym = f' data-hp-symbol="{s.symbol}"' if s.symbol else ''  # for the tooltip's key in modes x and band
        out.append(f'<g id="{p.c.id}-s-{s.key}" class="{s.classes(f"hp-series hp-s{s.slot}")}" '
                   f'data-hp-series="{xml_attr(s.name)}"{sym}>')
        out += DRAWERS[s.kind](p, s)
        out.append('</g>')
    return out


def _dot_labels(p: Plan) -> list[str]:
    """The labels of dots, 3 px right of the dot's or bubble's edge, or of a
    symbol's farthest corner (this renderer does not avoid overlaps). In a
    horizontal chart, whose dot of the largest value stands at the right
    end, one that would pass the chart's edge stands left of its dot, or,
    without room there, is not drawn."""
    out = []
    for pt in (pt for s in p.series if s.kind == 'dot' for pt in s.plotted()):
        px, py = p.at(pt.px, p.y.py(pt.hi))
        if pt.label and _in_plot(p, px, py):
            off, anchor = (pt.r * SYMBOLS[pt.symbol].reach if pt.symbol else pt.r) + 3, 'start'
            if p.turn and px + off + (w := text_width(pt.label, 12)) > p.c.width:
                if px - off - w < p.left:
                    continue
                off, anchor = -off, 'end'
            out.append(f'<text class="hp-label hp-dot-label" x="{num(px + off)}" y="{num(py)}" dy="0.32em" '
                       f'text-anchor="{anchor}" fill="currentColor" fill-opacity="0.7">{xml_text(pt.label)}</text>')
    return out


def draw_ranges(p: Plan) -> list[str]:
    """g.hp-ranges with a bullet's ranges, or nothing."""
    if not any(s.kind == 'bullet' and s.mark.ranges for s in p.series):
        return []
    import render_ranges  # here, because it imports this module
    return render_ranges.draw_ranges(p, p.series[0])


def _svg(p: Plan) -> str:
    c, x, y = p.c, p.x, p.y
    L, T, R, B = p.left, p.top, p.right, p.bottom
    i = c.id
    scales = (f' data-hp-x="{x.attr()}"' if x else '') + f' data-hp-y="{y.attr()}"'
    out = _svg_head(c, (L, T, R, B), p.clip, scales, _describe(p), c.animate)

    out += _legend_svg(p)
    # The axis line, which no gridline doubles, stands at the bottom, or for
    # diverging bars at the line they part from.
    centered = p.series and y.signless
    base = 0 if centered and y.inside(0) else y.y0
    out.append('<g class="hp-grid" aria-hidden="true" stroke="currentColor" stroke-opacity="0.12">')
    out += [f'<line x1="{num(L)}" x2="{num(R)}" y1="{num(y.py(v))}" y2="{num(y.py(v))}"/>' for v in y.ticks if v != base]
    out.append('</g>')
    if p.has_annots:  # under the band highlight and the marks
        out += draw_annots(p)
    out += draw_ranges(p)
    if p.mode == 'band':  # spec §3.3: the band highlight sits under the bars, hidden
        out.append(f'<rect class="hp-band-hl" visibility="hidden" x="{num(L)}" y="{num(T)}" width="{num(x.bw)}" '
                   f'height="{num(B - T)}" fill="currentColor" fill-opacity="0.06"/>')

    out.append(f'<g class="hp-marks" clip-path="url(#{i}-clip)">')
    out += _groups_svg(p)
    out.append('</g>')
    if p.has_overlay:  # spec §3.3: shapes with over, straight after the marks
        out += draw_overlay(p)

    # The x axis. Tick labels are positioned with x and y only (§3.3): a
    # rotated label would need a transform, which the slide would replace.
    # They sit 16 px below the plot (H − 6 but under equal_scale, which
    # can lift the plot's bottom), and x_no_line drops the axis line.
    out.append('<g class="hp-axis hp-axis-x" aria-hidden="true">')
    if not c.x_no_line:
        at = num((B if base else math.floor(y.py(0) + 0.5)) + 0.5) if centered else num(B + 0.5)
        out.append(f'<line class="hp-baseline" x1="{num(L)}" x2="{num(R)}" y1="{at}" y2="{at}" '
                   'stroke="currentColor" stroke-opacity="0.3"/>')
    tick = ('<text class="hp-tick" x="{}" y="' + num(B + 16) + '" text-anchor="middle" fill="currentColor" '
            'fill-opacity="0.7">{}</text>')
    if x:
        out += [tick.format(num(tx), xml_text(label)) for tx, label in x.ticks()]
    out.append('</g><g class="hp-axis hp-axis-y" aria-hidden="true">')
    out += [f'<text class="hp-tick" x="{num(L - 8)}" y="{num(y.py(v))}" dy="0.32em" text-anchor="end" '
            f'fill="currentColor" fill-opacity="0.7">{label}</text>' for v, label in zip(y.ticks, y.labels)]
    out.append('</g>')

    rules = [r for r in p.rules if (v := finite(r.y)) is not None and y.inside(v)]
    if rules:
        out.append('<g class="hp-rules" aria-hidden="true">')
        for r in rules:
            out += DRAWERS['rule'](p, r)
        out.append('</g>')

    # Direct labels: end dots on lines and areas, then the labels at the
    # ends of lines, and dot labels beside their points.
    out.append('<g class="hp-labels" aria-hidden="true">')
    for s in p.series:
        if s.kind in ('line', 'area') and (end := end_dot(p, s)):
            out.append(f'<circle class="{s.classes(f"hp-end hp-s{s.slot}")}" cx="{num(end[0])}" cy="{num(end[1])}" r="4" '
                       'fill="currentColor" stroke="#fff" stroke-width="2"/>')
    if p.ends:
        import render_comparisons  # here, because it imports this module
        out += render_comparisons.end_labels_svg(p)
    out += _dot_labels(p)
    out += annot_labels(p)
    if not p.series or _nothing_drawn(p):
        out.append(f'<text class="hp-label hp-empty" x="{num((L + R) / 2)}" y="{num((T + B) / 2)}" dy="0.32em" '
                   'text-anchor="middle" fill="currentColor" fill-opacity="0.7">No data</text>')
    out.append('</g>')

    # The hover group (§3.3): the crosshair outside mode band, and the
    # payload. tips_json escapes <, > and &, so the JSON can never close
    # the element.
    out.append('<g class="hp-hover" aria-hidden="true">')
    if p.mode != 'band':
        out.append(f'<line class="hp-crosshair" visibility="hidden" x1="{num(L)}" x2="{num(L)}" y1="{num(T)}" '
                   f'y2="{num(B)}" stroke="currentColor" stroke-opacity="0.4"/>')
    out.append(f'<metadata class="hp-tips">{tips_json(TIPS_WRITERS[p.mode](p))}</metadata></g></svg>')
    return ''.join(out)


def _nothing_drawn(p: Plan) -> bool:
    """Whether the chart is a waterfall with no step drawn (no steps, or
    every one skipped), a box plot with no box drawn, a candlestick chart
    with no candle and no line point drawn or a heatmap with no cell and
    no dot drawn, or one with bins and nothing drawn, which says "No data"
    as an empty chart does. (A waterfall or a box shares its chart only with its own kind, a candle
    only with lines and cells only with dots, so one such series
    decides.) A bullet's targets and ranges are drawn without a value too.
    So does a chart of dumbbells, diverging bars or lines with end_labels."""
    return (any(s.kind in ('waterfall', 'bullet', 'box', 'candle', 'cells', 'bins', 'dumbbell', 'diverging')
                or s.mark.end_labels for s in p.series)
            and not any(s.has_data() for s in p.series))


def _describe_candles(p: Plan) -> str:
    """A candlestick chart's <desc>, as the Go renderer writes it: the
    series, then, with data, the axes, then how many candles inside the x
    domain closed up and down and how they are drawn, and how many are out
    of order and not shown."""
    out = f'Candlestick chart of {", ".join(s.name for s in p.series)}.'
    if _nothing_drawn(p):
        out += ' No data.' + (f' {p.x.describe()}' if p.x else '')
    else:
        out += f' {p.x.describe()} {p.y.describe(p.c.unit)}'
    out += _describe_dropped(p)
    for s in p.series:
        if s.kind != 'candle':
            continue
        up = down = disorder = 0
        for j, pt in enumerate(s.points):
            if pt.k is None or not p.x.inside(pt.x):
                continue
            prices, bad = candle_prices(s.mark, j)
            disorder += bad
            if prices is not None:
                up, down = (up, down + 1) if prices[3] < prices[0] else (up + 1, down)
        if up + down:
            out += f' {up} candle{"" if up == 1 else "s"}'
            if candle_width(p, s)[1]:
                out += f' closed up and {down} down, drawn as OHLC bars.'
            else:
                out += f' closed up (hollow) and {down} down (filled).'
        if disorder == 1:
            out += ' 1 candle is out of order and not shown.'
        elif disorder:
            out += f' {disorder} candles are out of order and not shown.'
    return out


def _describe_y(p: Plan) -> str:
    """The sentence on the y axis; a horizontal chart, which has none a
    reader would call Y, says "Values (Revenue) 0 to 5 USD." as in Go."""
    text = p.y.describe(p.c.unit)
    if not p.turn:
        return text
    return 'Values' + (f' ({p.c.y_label})' if p.c.y_label else '') + text.removeprefix('Y axis')


def _describe_boxes(p: Plan) -> str:
    """A box plot's <desc>, as the Go renderer writes it: the series and
    categories, then, with data, the y axis and how far the whiskers reach
    (_describe_whiskers), and how many summaries are out of order."""
    cats = p.x.cats if p.x else []
    what = 'Horizontal box plot' if p.turn else 'Box plot'
    if len(p.series) == 1:
        out = f'{what} of {p.series[0].name}'
    else:
        out = f'{what} with {len(p.series)} series: {", ".join(s.name for s in p.series)}{"," if cats else ""}'
    if len(cats) == 1:
        out += f' over 1 category, {cats[0]}'
    elif cats:
        out += f' over {len(cats)} categories, from {cats[0]} to {cats[-1]}'
    out += '.'
    out += ' No data.' if _nothing_drawn(p) else f' {_describe_y(p)}{_describe_whiskers(p)}'
    out += _describe_dropped(p)
    disorder = sum(s.disorder for s in p.series)
    if disorder == 1:
        out += ' 1 summary is out of order and not shown.'
    elif disorder:
        out += f' {disorder} summaries are out of order and not shown.'
    return out


def _describe_whiskers(p: Plan) -> str:
    """How far the whiskers of the boxes from samples reach, and how many
    outliers Tukey's rule found; '' when every series gives stats, whose
    whiskers are the caller's."""
    tukey = [s for s in p.series if s.mark.stats is None and not s.mark.min_max]
    extremes = [s.name for s in p.series if s.mark.stats is None and s.mark.min_max]
    if not tukey:
        return ' Whiskers reach the extremes.' if extremes else ''
    out = ' Whiskers reach 1.5 interquartile ranges'
    if extremes:
        out += f' (the extremes for {", ".join(extremes)})'
    n = sum(len(pt.box.out) for s in tukey for pt in s.points if pt.box is not None)
    return out + ('; no outliers.' if n == 0 else '; 1 outlier.' if n == 1 else f'; {n} outliers.')


def _describe_waterfall(p: Plan, s: Series) -> str:
    """A waterfall's <desc>, as the Go renderer writes it: the series, its
    steps and, with data, the range of its running total and of its
    changes (total steps have none), then the y axis."""
    cats = p.x.cats if p.x else []
    out = f'Waterfall chart of {s.name}'
    if len(cats) == 1:
        out += f' over 1 step, {cats[0]}'
    elif cats:
        out += f' over {len(cats)} steps, from {cats[0]} to {cats[-1]}'
    out += '.'
    drawn = s.plotted()
    if not drawn:
        return out + ' No data.'
    unit = p.c.unit
    t = [pt.total for pt in drawn]
    ch = [pt.v for pt in drawn if not pt.is_total]
    if min(t) == max(t):
        out += f' Running total {wf_number(p, t[0])}'
    else:
        out += f' Running total from {wf_number(p, min(t), False)} to {wf_number(p, max(t))}'
    if ch and min(ch) == max(ch):
        out += f'; change {signed(p, ch[0])}'
    elif ch:
        out += f'; changes from {signed(p, min(ch), False)} to {signed(p, max(ch))}'
    return f'{out}. {p.y.describe(unit)}'


def _describe(p: Plan) -> str:
    """The chart's <desc>: its type, series and the range of each axis
    (§3.3), then its annotations inside the domain (_describe_annots); an
    empty chart is "Empty chart." alone, as in Go."""
    if not p.series:
        return 'Empty chart.'
    return _describe_data(p) + _describe_annots(p)


def _describe_data(p: Plan) -> str:
    """The chart's description without its annotations, for a chart with
    data marks."""
    if p.series[0].kind == 'waterfall':  # the only data mark (plan)
        return _describe_waterfall(p, p.series[0])
    if p.series[0].kind == 'bullet':  # likewise
        import render_ranges  # here, because it imports this module
        return render_ranges.describe_bullet(p, p.series[0], f' {p.x.describe()}' if p.x and p.x.cats else '')
    if p.series[0].kind == 'box':  # with other boxes only (plan)
        return _describe_boxes(p)
    import render_comparisons  # here, because it imports this module
    if p.series[0].kind == 'dumbbell':  # with other dumbbells only (plan)
        return 'Dumbbell chart' + render_comparisons.describe_dumbbell(p)
    if p.series[0].kind == 'diverging':  # with other levels only
        return 'Diverging bar chart' + render_comparisons.describe_diverging(p)
    if render_comparisons.is_slope(p):
        return render_comparisons.describe_slope(p)
    if any(s.kind == 'candle' for s in p.series):  # with lines only (plan)
        return _describe_candles(p)
    if any(s.kind == 'cells' for s in p.series):  # with dots only (plan)
        return _describe_heatmap(p)
    if any(s.kind == 'bins' for s in p.series):
        return _describe_histogram(p)
    kinds = {s.kind for s in p.series}
    names = ", ".join(s.name for s in p.series)
    if all(s.sized for s in p.series):
        opening = (f'Bubble chart of {names}.' if len(p.series) == 1
                   else f'Bubble chart with {len(p.series)} series: {names}.')
    else:
        kind = {'band': 'Bar chart', 'xy': 'Scatter plot'}.get(p.mode)
        kind = kind or ('Area chart' if 'line' not in kinds and 'area' in kinds else 'Line chart')
        opening = f'{kind} of {names}.'
    xrange = p.x.describe() if p.x else 'No x values.'
    return f'{opening} {xrange} {p.y.describe(p.c.unit)}{_describe_dropped(p)}{_describe_sizes(p)}'


def _describe_heatmap(p: Plan) -> str:
    """A heatmap's <desc>: "Heatmap" (or "Heatmap and scatter plot" beside
    dots) and the series, then, with data, the axes and the bubbles'
    sentences, or "No data.", then the cells' sentences (describe_cells)."""
    kind = 'Heatmap and scatter plot' if any(s.kind == 'dot' for s in p.series) else 'Heatmap'
    out = f'{kind} of {", ".join(s.name for s in p.series)}.'
    if _nothing_drawn(p):
        out += ' No data.' + (f' {p.x.describe()}' if p.x else '')
    else:
        out += f' {p.x.describe()} {p.y.describe(p.c.unit)}{_describe_sizes(p)}'
    return out + ''.join(describe_cells(p, s) for s in p.series if s.kind == 'cells')


def _describe_sizes(p: Plan) -> str:
    """The bubbles' sentences, as the Go renderer writes them: the range of
    the sizes drawn inside the x domain, after the bubble label when it has
    one ("Size, Requests, 12 to 4.8K (shown as area)."), then a note when
    every size is zero (nothing shows) and one counting the bubbles there
    that were clamped to a quarter of the plot. '' when no bubble is drawn
    inside the domain."""
    drawn = [pt for s in p.series if s.sized for pt in s.plotted() if p.x.inside(pt.x)]
    if not drawn:
        return ''
    lo, hi = min(pt.size for pt in drawn), max(pt.size for pt in drawn)
    name = size_label(p.c.bubble.label)
    label = f'{name}, ' if name != 'Size' else ''
    span = size_text(p, lo, False) if lo == hi else f'{size_text(p, lo, False)} to {size_text(p, hi, False)}'
    out = f' Size, {label}{span}{p.c.bubble.unit} (shown as area).'
    if p.bubble_max == 0:
        out += ' Every size is zero, so no bubble shows.'
    capped = sum(pt.capped for pt in drawn)
    if capped == 1:
        out += ' 1 bubble is drawn smaller than its size, to fit the plot.'
    elif capped:
        out += f' {capped} bubbles are drawn smaller than their sizes, to fit the plot.'
    return out
