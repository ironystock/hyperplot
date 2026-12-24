"""render_rows.py: draw charts that are read row by row: horizontal charts
(Chart.horizontal), of bars, bullets, boxes, dots, dumbbells and diverging
bars, and funnels (Funnel), as Go's plot/horizontal.go and plot/funnel.go.

Both give each category, or stage, a band across the whole plot, with its
name beside it. The band is the target of hover mode el (spec §3.5.1): a
path#{chart}-e-{rowKey}.hp-hit[data-hp-i] that is not painted, under every
mark, so that a pointer anywhere in a row reads it and the marks keep
their own native titles.

A horizontal chart is a chart of render.py with its axes exchanged. plan()
there places everything by role and calls, from here, check_horizontal,
auto_height, layout and anchors; svg writes the document, with the drawers
of render.py. Names and value labels are measured (textwidth.py), since a
row's name can be long; what else render.py lays out its own way (the bars'
thickness, the ticks, the one legend row) stays so.

A funnel is an element chart (render_el.py) drawn where Go draws it:
plan_funnel checks and lays out, render_funnel writes.
"""

from __future__ import annotations

import math
from dataclasses import dataclass, field, replace
from typing import Callable, Optional, Sequence, TypeVar

from hp_wire import join_parts, number, reading, tips_json, wire_text, xml_text
from render import (ANNOTATIONS, BUBBLE_RADIUS, DASH, ELEMENTS, Annot, Bins, Bullet, Cells, Chart, Funnel,
                    Mark, Plan, Rule, Series, Shape, SpanX, SpanY, Units, _check_id, _desc, _describe_annots,
                    _describe_boxes, _describe_dropped, _describe_sizes, _describe_y, _dot_labels, _groups_svg, _legend_svg,
                    _plural, _pow10, _round_half_up, _svg_head, _table, author_classes, clear_log_ticks, coord, draw_annots,
                    dot_reach, draw_ranges, finite, keys, log_label, num, thin_steps, tips_el, value_form, y_linear, y_log)
from render_el import (FONT_SIZE, Box, cell, check_mark, check_share, check_size, check_slot, group_tag, px, r2,
                       size_text, size_value, svg_el)
from render_comparisons import describe_diverging, describe_dumbbell, value_at
from render_frame import cat_list, grown, hold_box, in_order
from render_ranges import describe_bullet
from textwidth import truncate, width

NAME_GAP = 8  # between a row's name, or a stage's value, and the plot
MIN_NAMES = 24  # the least room for the names
LINE_GAP = 2  # the least room between two names, one above the other
BAR_WIDTH = 24  # Go's bar thickness: a funnel's, and what an automatic height counts on
ROW_PAD, MIN_ROW = 8, 24  # an automatic row's room beside its marks, and its least height (WCAG 2.5.8)
MAX_HEIGHT = 32768  # the highest an automatic height makes a chart, as in Go
PLOT_PAD = 8  # above the plot
AXIS_ROW = 22  # below it: the value ticks, as render.py's
TOP_ROW = FONT_SIZE  # the labels of vertical lines and ranges, above it
TICK_GAP = 12  # between two value ticks' labels
LABEL_GAP = 4  # between two labels in the row above the plot

T = TypeVar('T')


# ---- Rows ----------------------------------------------------------------------

def thin(items: Sequence[T], clear: Callable[[T, T], bool]) -> Sequence[T]:
    """Every k-th item, for the smallest k at which every two neighbours
    kept are clear of each other; the first alone when there is none."""
    for k in range(1, len(items)):
        kept = items[::k]
        if all(map(clear, kept, kept[1:])):
            return kept
    return items[:1]


def bands(n: int, a: float, b: float) -> tuple[float, float, float]:
    """n bands from a to b, as Go's scale.Band places them: where the first
    starts, the step from one to the next, and the size of each, which
    leaves a fifth of the step between two."""
    step = (b - a) / max(1, n - 0.2 + 0.1 * 2)
    return a + (b - a - step * (n - 0.2)) * 0.5, step, step * (1 - 0.2)


def _apart(a: tuple, b: tuple) -> bool:
    """Whether two lines of text, whose middles are at a[1] and b[1], leave
    LINE_GAP between them."""
    return (b[1] - FONT_SIZE / 2) - (a[1] + FONT_SIZE / 2) >= LINE_GAP


def row_names(names: Sequence[str], centre: Callable[[int], float], room: float) -> tuple[list, float]:
    """The rows' names as drawn, [(row, y, text)], and the width of the
    margin they need. Each is cut to a third of the chart's width, room, so
    that none leaves it; when the rows are too low for all of them, every
    k-th is drawn. A row without a name has none."""
    drawn = [(i, centre(i), truncate(s, FONT_SIZE, max(room / 3 - NAME_GAP, 0))) for i, s in enumerate(names) if s]
    widest = max((width(s, FONT_SIZE) for *_, s in drawn), default=0.0)
    return list(thin(drawn, _apart)), max(widest + NAME_GAP, MIN_NAMES)


def names_svg(drawn: list, left: float) -> list[str]:
    """g.hp-axis-y with the rows' names, right-aligned beside the plot."""
    return ['<g class="hp-axis hp-axis-y" aria-hidden="true">',
            *(f'<text class="hp-tick" x="{px(left - NAME_GAP)}" y="{px(y)}" dy="0.32em" text-anchor="end" '
              f'fill="currentColor" fill-opacity="0.7">{xml_text(s)}</text>' for _, y, s in drawn), '</g>']


def row_band(chart: str, i: int, key: str, box: Box, y: float, step: float, row: dict) -> str:
    """The target of metadata row i: its band, step px high about y, across
    the plot, titled with what the client announces (spec §3.7)."""
    left, _, right, _ = box
    return (f'<path id="{chart}-e-{key}" class="hp-hit" data-hp-i="{i}" d="M{px(left)},{px(y - step / 2)}H{px(right)}'
            f'V{px(y + step / 2)}H{px(left)}Z" fill="none" pointer-events="all">'
            f'<title>{xml_text(wire_text(reading(row)))}</title></path>')


# ---- Horizontal charts -----------------------------------------------------------

_HORIZONTAL = ('bar', 'bullet', 'box', 'dot', 'dumbbell', 'diverging')  # the kinds of Mark that can be drawn with the axes exchanged
_NOUNS = {'line': 'lines', 'area': 'areas', 'waterfall': 'a waterfall', 'candle': 'candles', 'cells': 'cells',
          'bins': 'bins', 'pie': 'a pie', 'treemap': 'a treemap', 'gauge': 'a gauge', 'heatmap': 'a heatmap', 'radar': 'a radar',
          'shape': 'shapes'}


def check_horizontal(c: Chart) -> None:
    """That every mark of a horizontal chart can be drawn with the axes
    exchanged, as Go's checkHorizontal: bars, bullets, boxes, dots,
    dumbbells and diverging bars over categories, a funnel (which is always horizontal), rules and ranges.
    The list names the marks that can, so that a new one is refused until
    someone has worked out what the exchange means for it."""
    if not c.horizontal:
        return
    for i, m in enumerate(c.marks):
        if isinstance(m, (Funnel, Units)) or not isinstance(m, (Mark, Cells, Bins, Bullet, *ELEMENTS, *ANNOTATIONS)):
            continue  # always horizontal, or a Rule, or no mark at all, which plan() says
        if isinstance(m, Shape) or not isinstance(m, ANNOTATIONS) and m.kind not in _HORIZONTAL:
            raise ValueError(f'{_desc(i, m)}: a horizontal chart cannot draw {_NOUNS.get(m.kind, m.kind)}; it draws '
                             'bars, bullets, boxes, diverging bars, dots, dumbbells, units and a funnel')
        xs = () if isinstance(m, SpanY) else [*m.from_, *m.to] if isinstance(m, SpanX) else m.xs
        if any(x is not None and not isinstance(x, str) for x in xs):
            raise ValueError(f'{_desc(i, m)}: a horizontal chart needs categories for x')


def _has_top_row(c: Chart) -> bool:
    """Whether a Rule or a SpanY has a label, which stands in a row above the
    plot. It asks the marks and not the domain, so that the row stays as the
    data changes."""
    return any(isinstance(m, (Rule, SpanY)) and m.label for m in c.marks)


def auto_height(c: Chart, series: list[Series], cats: Sequence[str], legend: int) -> float:
    """The height of a chart whose height is 0: rows as high as the widest
    marks of one take side by side, and never less than MIN_ROW, below a
    legend legend px high."""
    side = [sum(s.kind == k for s in series) for k in ('bar', 'box', 'bullet')]
    if c.stack:
        side[0] = min(side[0], 1)
    side.append(any(s.kind == 'diverging' for s in series))  # its levels stand in one bar
    reach = 0.0
    for s in series:
        if s.sized:
            reach = max(reach, c.bubble.radius or BUBBLE_RADIUS)
        else:
            reach = max(reach, dot_reach(s))
    row = max(max(side) * BAR_WIDTH + ROW_PAD, 2 * reach + ROW_PAD, MIN_ROW)
    top, below = grown(c, _top(legend) + _has_top_row(c) * TOP_ROW, AXIS_ROW)
    return math.ceil(min(max(top + max(len(cats), 1) * row + below, 50), MAX_HEIGHT))


def _top(legend: int) -> int:
    """The plot's top edge without a row of labels above it, below a legend
    legend px high: render.py's."""
    return PLOT_PAD + legend


def legend_room(c: Chart) -> float:
    """The most px a legend that wraps may take of a chart with axes, turned
    or not, as in Go: with the row of labels, half of the height above the
    values' ticks, so that a low chart still has a plot. An automatic
    height has room for any."""
    if c.height == 0:
        return math.inf
    room = (c.height - AXIS_ROW) / 2 - PLOT_PAD
    return room - TOP_ROW if c.horizontal and _has_top_row(c) and TOP_ROW <= room else room


def layout(c: Chart, x, y: y_linear, legend: int, auto: bool = False) -> Box:
    """The plot rectangle, as render._layout's, and y's ticks for its width:
    the names on the left, the values below, and above it the legend and a
    row for the labels of vertical lines, which a low chart leaves out (an
    automatic height, auto, has room for it). A last tick whose label
    passes the plot gets room on the right, up to a quarter of the chart."""
    W, top, bottom = c.width, _top(legend), c.height - AXIS_ROW
    if _has_top_row(c) and (auto or top + TOP_ROW <= bottom / 2):
        top += TOP_ROW
    small = not top < bottom < math.inf
    _, top, _, bottom = hold_box(c, (0, top, W, bottom), auto)
    left = row_names(x.cats, x.centre, W)[1] if _bound(x, top, bottom) else MIN_NAMES
    right = W - 12
    if small or not left < right < math.inf:
        raise ValueError(f'{W} x {c.height} is too small to draw a plot')
    left, _, right, _ = hold_box(c, (left, top, right, bottom), auto)
    value_ticks(y, right - left)
    if y.ticks:
        y.bind(right, left)
        spill = y.py(y.ticks[-1]) + width(y.labels[-1], FONT_SIZE) / 2 - right
        if (need := min(spill, W / 4)) > W - right:
            right = max(W - need, left + 1)
            value_ticks(y, right - left)
    return left, top, right, bottom


def _bound(x, top: float, bottom: float) -> bool:
    """Bind the categories to the plot's height; False without any."""
    x.bind(top, bottom)
    return bool(x.cats)


def value_ticks(y: y_linear, length: float) -> None:
    """Choose y's ticks for an axis length px long, thinned until their
    labels, as measured, stand TICK_GAP apart."""
    if isinstance(y, y_log):
        def label(v: float) -> str:
            return log_label(y.y0, y.y1, v)
        y.bind(length, 0.0)
        y.ticks = clear_log_ticks(y.y0, y.y1, max(2, math.floor(length / 90 + 0.5)), y.py, lambda a, b: (
            width(label(a), FONT_SIZE) + width(label(b), FONT_SIZE)) / 2 + TICK_GAP)
        y.labels = [label(v) for v in y.ticks]
        return
    room = max((width(y.text(v), FONT_SIZE) for v in thin_steps(y.y0, y.y1, y.step, length, 0)), default=0.0) + TICK_GAP
    y.ticks = thin_steps(y.y0, y.y1, y.step, length, room)
    if len(y.ticks) > 1 and (y.ticks[1] - y.ticks[0]) / (y.y1 - y.y0) * length < room:
        y.ticks = y.ticks[:1]  # not even two fit
    y.labels = [y.text(v) for v in y.ticks]


def baseline(p: Plan) -> Optional[float]:
    """The value the axis line stands at: 0 when the chart has bars, a
    bullet's and diverging ones among them, and shows it, or None for the plot's left edge."""
    return 0.0 if any(s.kind in ('bar', 'bullet', 'diverging') for s in p.series) and p.y.inside(0.0) else None


def anchors(p: Plan) -> list[tuple[float, float]]:
    """Each row's anchor (spec §3.5.1): the middle of its band's height, at
    the visible end of the mark, a bullet's target among them, that reaches
    farthest from the baseline, or at the baseline without one. Where the
    domain leaves out zero, that is the edge the bars come in from."""
    def inside(x: float) -> float:
        return min(max(x, p.left), p.right)
    base = inside(p.y.py(0.0)) if any(s.kind in ('bar', 'bullet') for s in p.series) else p.left
    out = []
    for r in p.rows:
        ends = [inside(p.y.py(v)) for pts in r.points for pt in pts for v in (pt.lo, pt.hi, pt.target) if v is not None]
        far = max(ends, key=lambda v: abs(v - base), default=base)
        out.append((far, r.px))
    return out


@dataclass
class Placed:
    """A label of a rule or a range, where it is drawn."""
    text: str
    x: float
    y: float  # its baseline
    anchor: str

    def box(self) -> Box:
        w = width(self.text, FONT_SIZE)
        x = self.x - {'start': 0, 'middle': w / 2, 'end': w}[self.anchor]
        return x, self.y - FONT_SIZE, x + w, self.y + 0.2 * FONT_SIZE


def place_labels(p: Plan, rules: list[Rule]) -> tuple[list[Optional[Placed]], list[Optional[Placed]]]:
    """Where the labels of the drawn rules, and of p.annots, go, None for one
    without a place, which only the description names. Those of vertical
    lines and ranges (a Rule, a SpanY) share the row above the plot: each
    centred over its line or range, or beside it where that would leave the
    chart or meet a label already placed. Those of horizontal ones (a RuleX,
    a SpanX) stand at the plot's right end: a rule's above its line, or
    below it, and a range's inside its top edge."""
    W, taken = p.c.width, []
    longest = max(40, (p.right - p.left) / 2)

    def free(b: Box, gap: float = 0.0) -> bool:
        return not any(b[0] - gap < t[2] and t[0] < b[2] + gap and b[1] < t[3] and t[1] < b[3] for t in taken)

    def above(label: str, at: float) -> Optional[Placed]:
        if not label or p.top == _top(p.legend):  # no row for it (layout)
            return None
        text, ly = truncate(label, FONT_SIZE, longest), p.top - 5
        half = width(text, FONT_SIZE) / 2
        for l in (Placed(text, max(half, min(W - half, at)), ly, 'middle'), Placed(text, at, ly, 'start'),
                  Placed(text, at, ly, 'end')):
            b = l.box()
            if b[0] >= -0.01 and b[2] <= W + 0.01 and free(b, LABEL_GAP):
                taken.append(b)
                return l
        return None

    def beside(a: Annot) -> Optional[Placed]:
        text = truncate(a.label, FONT_SIZE, longest)
        for ly in (a.y0 - 5, a.y0 + FONT_SIZE + 3) if a.kind == 'rulex' else (a.y0 + FONT_SIZE + 2,):
            l = Placed(text, p.right, ly, 'end')
            b = l.box()
            if b[1] >= p.top and b[3] <= (p.bottom if a.kind == 'rulex' else min(p.bottom, a.y1)) and free(b):
                taken.append(b)
                return l
        return None

    of_rules = [above(r.label, p.y.py(finite(r.y))) for r in rules]
    of_annots = []
    for a in p.annots:
        if not (a.label and a.inside):
            of_annots.append(None)
        elif a.kind == 'spany':
            of_annots.append(above(a.label, (max(p.left, a.x0) + min(p.right, a.x1)) / 2))
        else:
            of_annots.append(beside(a))
    return of_rules, of_annots


def _drawn_rules(p: Plan) -> list[Rule]:
    return [r for r in p.rules if (v := finite(r.y)) is not None and p.y.inside(v)]


def svg(p: Plan) -> str:
    """A horizontal chart's markup, as render._svg's for an upright one: the
    values' gridlines run down the plot and their labels below it, in
    g.hp-axis-x with the baseline, the names stand in g.hp-axis-y, and the
    row bands come first in g.hp-marks. There is no crosshair, no band
    highlight, and no data-hp-x or data-hp-y."""
    c, y, i = p.c, p.y, p.c.id
    left, top, right, bottom = box = p.left, p.top, p.right, p.bottom
    zero = baseline(p)
    base = y.y0 if zero is None else zero
    line = f'y1="{num(top)}" y2="{num(bottom)}"'
    out = _svg_head(c, box, p.clip, '', describe(p), c.animate)
    out += _legend_svg(p)
    out.append('<g class="hp-grid" aria-hidden="true" stroke="currentColor" stroke-opacity="0.12">')
    out += [f'<line x1="{num(v)}" x2="{num(v)}" {line}/>' for v in (y.py(t) for t in y.ticks if t != base)]
    out.append('</g>')
    if p.has_annots:
        out += draw_annots(p)
    out += draw_ranges(p)

    out.append(f'<g class="hp-marks" clip-path="url(#{i}-clip)">')
    out += [row_band(i, n, p.x.cat_keys[r.k], box, r.px, p.x.bw, row)
            for n, (r, row) in enumerate(zip(p.rows, tips_el(p)['rows']))]
    out += _groups_svg(p)

    out.append('</g><g class="hp-axis hp-axis-x" aria-hidden="true">')
    if not c.x_no_line:
        at = num(math.floor((left if zero is None else y.py(zero)) + 0.5) + 0.5)
        out.append(f'<line class="hp-baseline" x1="{at}" x2="{at}" {line} stroke="currentColor" stroke-opacity="0.3"/>')
    for t, label in zip(y.ticks, y.labels):
        v, half = y.py(t), width(label, FONT_SIZE) / 2
        anchor = 'start' if v - half < 0 else 'end' if v + half > c.width else 'middle'
        out.append(f'<text class="hp-tick" x="{num(v)}" y="{num(bottom + 16)}" text-anchor="{anchor}" '
                   f'fill="currentColor" fill-opacity="0.7">{label}</text>')
    out += ['</g>', *names_svg(row_names(p.x.cats, p.x.centre, c.width)[0], left)]

    rules = _drawn_rules(p)
    of_rules, of_annots = place_labels(p, rules)
    if rules:
        out.append('<g class="hp-rules" aria-hidden="true">')
        for r, l in zip(rules, of_rules):
            v = num(y.py(finite(r.y)))
            out.append(f'<line class="hp-rule" x1="{v}" x2="{v}" {line} stroke="currentColor" stroke-opacity="0.5"/>')
            if l:
                out.append(f'<text class="hp-rule-label" x="{num(l.x)}" y="{num(l.y)}" text-anchor="{l.anchor}" '
                           f'fill="currentColor" fill-opacity="0.7">{xml_text(l.text)}</text>')
        out.append('</g>')

    # The labels let the pointer through to the row bands (§3.3).
    out.append('<g class="hp-labels" aria-hidden="true" pointer-events="none">')
    out += _dot_labels(p)
    out += [f'<text id="{i}-a-{a.key}-l" class="hp-label hp-rule-label" x="{num(l.x)}" y="{num(l.y)}" '
            f'text-anchor="{l.anchor}" fill="currentColor" fill-opacity="0.7">{xml_text(l.text)}</text>'
            for a, l in zip(p.annots, of_annots) if l]
    if not _has_data(p):
        out.append(f'<text class="hp-label hp-empty" x="{num((left + right) / 2)}" y="{num((top + bottom) / 2)}" '
                   'dy="0.32em" text-anchor="middle" fill="currentColor" fill-opacity="0.7">No data</text>')
    out.append(f'</g><g class="hp-hover" aria-hidden="true"><metadata class="hp-tips">{tips_json(tips_el(p))}'
               '</metadata></g></svg>')
    return ''.join(out)


def _has_data(p: Plan) -> bool:
    return any(s.has_data() for s in p.series)


def describe(p: Plan) -> str:
    """A horizontal chart's <desc>, as Go writes it: "Horizontal bar chart
    with 2 series: 2025, 2026. Categories: 3, from North to West. Values 0
    to 8.", then its rules, which are named here even where their labels
    have no place, and its annotations."""
    c, cats, names = p.c, p.x.cats, [s.name for s in p.series]
    if not names:
        return 'Empty chart.'
    where = ''
    if cats:
        where = ' Categories' + (f' ({c.x_label})' if c.x_label else '') + (
            f': 1, {cats[0]}.' if len(cats) == 1 else f': {len(cats)}, from {cats[0]} to {cats[-1]}.')
    if p.series[0].kind == 'box':  # with other boxes only (plan)
        out = _describe_boxes(p)
    elif p.series[0].kind == 'bullet':  # alone
        out = describe_bullet(p, p.series[0], where)
    elif p.series[0].kind == 'dumbbell':  # with its own kind only
        out = 'Horizontal dumbbell chart' + describe_dumbbell(p)
    elif p.series[0].kind == 'diverging':  # likewise
        out = 'Horizontal diverging bar chart' + describe_diverging(p)
    else:
        kinds = {s.kind for s in p.series}
        what = ' and '.join(w for k, w in (('bar', 'stacked bar' if c.stack else 'bar'), ('dot', 'dot')) if k in kinds)
        if all(s.sized for s in p.series):
            what = 'bubble'
        out = f'Horizontal {what} chart ' + (f'of {names[0]}.' if len(names) == 1 else
                                             f'with {len(names)} series: {", ".join(names)}.')
        if _has_data(p):
            out += f'{where} {_describe_y(p)}{_describe_dropped(p)}{_describe_sizes(p)}'
        else:
            out += f' No data.{where}{_describe_dropped(p)}'
    for r in _drawn_rules(p):
        out += f' Reference line{f" {r.label}" if r.label else ""} at {value_at(p, finite(r.y))}.'
    return out + _describe_annots(p)


# ---- A funnel ----------------------------------------------------------------------

@dataclass
class Stage:
    """One stage: a row, its band and its bar."""
    k: str  # the category
    v: Optional[float]  # its value, None for a missing one
    size: Optional[str] = None  # the value as rows and the table write it
    conversion: Optional[str] = None  # from the last drawn stage before it, "40%"
    overall: Optional[str] = None  # and from the first
    label: str = ''  # beside its bar
    key: str = ''
    y: float = 0.0  # the middle of its band
    x: float = 0.0  # its anchor's x: the bar's right end
    d: str = ''  # its bar's path, '' for none

    def parts(self) -> list[tuple[str, Optional[str]]]:
        """Its value in parts (spec §3.5)."""
        return [('', self.size), ('Conversion', self.conversion), ('Overall', self.overall)]


@dataclass
class FunnelPlan:
    c: Chart
    mark: Funnel
    name: str  # what the values are called, '' for nothing
    group: str  # the series group's name
    key: str  # and key
    stages: list[Stage]
    most: float  # the largest value
    box: Box = (0.0, 0.0, 0.0, 0.0)
    step: float = 0.0  # a row's height
    names: list = field(default_factory=list)  # row_names
    labels: list[Stage] = field(default_factory=list)  # the stages whose value is drawn

    def row(self, s: Stage) -> dict:
        return {'t': s.k, 'k': s.k, 'v': [[self.mark.slot or 1, self.name, join_parts(s.parts())]]}


def conversion(v: float, of: float) -> Optional[str]:
    """v as a percentage of another value, with three significant digits
    ("40%", "2.58%"), or None when that is 0 or the percentage is no number
    that can be written."""
    if not of > 0 or (pct := finite(v / of * 100)) is None:
        return None
    if pct > 0:
        e = 2 - math.floor(math.log10(pct))
        if 0 <= e <= 300:
            pct = _round_half_up(pct * _pow10(e)) / _pow10(e)
        elif e < 0:
            pct = _round_half_up(pct / _pow10(-e)) * _pow10(-e)
    return value_form(pct) + '%'


def plan_funnel(c: Chart) -> FunnelPlan:
    """Check chart c, whose first element mark is a Funnel, and lay it out."""
    _check_id(c)
    check_share(c, 'a funnel is drawn alone')
    m = c.marks[0]
    cats = check_mark(0, m)
    check_slot(0, m)
    ys, auto = m.ys, c.height == 0
    if (listed := cat_list(c)) is not None:
        in_order(_desc(0, m), cats, listed)
        given = dict(zip(cats, ys))
        cats, ys = listed, [given.get(k) for k in listed]
    if c.y_log:
        raise ValueError(f'{_desc(0, m)}: a funnel needs a linear y axis; a log axis has no zero')
    if c.height == 0:
        rows, (top, below) = max(len(cats), 1) * max(BAR_WIDTH + ROW_PAD, MIN_ROW), grown(c, PLOT_PAD)
        c = replace(c, height=math.ceil(min(max(top + rows + below, 50), MAX_HEIGHT)))
    W, H = check_size(c, 'funnel')

    stages, first, prev = [Stage(k, size_value(v)) for k, v in zip(cats, ys)], None, None
    for s, key in zip(stages, keys(cats)):
        s.key = key
        if s.v is None:
            continue
        s.size = size_text(c, m, s.v)
        if first is None:
            first = s.v
        else:
            s.conversion, s.overall = conversion(s.v, prev), conversion(s.v, first)
        text = m.format(s.v) if m.format else value_form(s.v)
        s.label = ' · '.join(t for t in ('' if text == DASH else text, s.conversion) if t)
        prev = s.v
    name = wire_text(m.name or '')
    p = FunnelPlan(c, m, name or wire_text(c.y_label), name or 'Series 1', keys([name or '#0'])[0], stages,
                   max((s.v for s in stages if s.v is not None), default=0.0))
    _layout_funnel(p, W, H, auto)
    return p


def _layout_funnel(p: FunnelPlan, W: float, H: float, auto: bool) -> None:
    """Place the names left of the plot, the values in a margin right of it
    that is as wide as the widest, and the bars, centred, between them. A
    chart too narrow for the values, which would take half of it, draws
    none; and a row whose name is left out for want of height draws no
    value either, which would seem to belong to the name above or below."""
    _, top, _, bottom = hold_box(p.c, (0, PLOT_PAD, W, max(H, PLOT_PAD + 1)), auto)
    start, p.step, band = bands(len(p.stages), top, bottom)
    for i, s in enumerate(p.stages):
        s.y = start + p.step * i + band / 2
    p.names, left = row_names([s.k for s in p.stages], lambda i: p.stages[i].y, W)
    margin = max((width(s.label, FONT_SIZE) for s in p.stages), default=0.0) + NAME_GAP
    fits = margin <= W / 2
    right = max(W - margin if fits else W, left + 1)
    p.box = left, _, right, _ = hold_box(p.c, (left, top, right, bottom), auto)

    named, mid, thick = {i for i, *_ in p.names}, (left + right) / 2, min(BAR_WIDTH, band)
    if fits:
        shown = [(s, s.y) for i, s in enumerate(p.stages) if s.label and (i in named or not s.k)]
        p.labels = [s for s, _ in thin(shown, _apart)]
    for i, s in enumerate(p.stages):
        s.x = mid
        if s.v is not None and p.most > 0:
            half = s.v / p.most * (right - left) / 2
            s.x = mid + half
            s.d = rounded_bar(mid - half, start + p.step * i + (band - thick) / 2, mid + half, thick, 2)


def rounded_bar(x0: float, y: float, x1: float, height: float, r: float) -> str:
    """The path of a bar from x0 to x1 below y with corners of radius r, less
    where it is too small for them, by the same commands for every bar, so
    that CSS can interpolate it."""
    r, b = max(0.0, min(r, height / 2, (x1 - x0) / 2)), y + height

    def arc(x: float, y: float) -> str:
        return f'A{px(r)},{px(r)},0,0,1,{px(x)},{px(y)}'
    return (f'M{px(x0 + r)},{px(y)}H{px(x1 - r)}{arc(x1, y + r)}V{px(b - r)}{arc(x1 - r, b)}'
            f'H{px(x0 + r)}{arc(x0, b - r)}V{px(y + r)}{arc(x0 + r, y)}Z')


def describe_funnel(p: FunnelPlan) -> str:
    """A funnel's <desc>, as Go writes it: "Funnel of People over 4 stages,
    from Visit (100) to Pay (10): 10% of the first stage."."""
    out = 'Funnel' + (f' of {p.name}' if p.name else '')
    if p.stages:
        out += f' over {_plural(len(p.stages), "stage")}'
    if not p.most > 0:
        return out + '. No data.'
    drawn = [s for s in p.stages if s.v is not None]
    first, last = (s.k + (f' ({s.size})' if s.size else '') for s in (drawn[0], drawn[-1]))
    if len(drawn) == 1:
        out += f', {first}'
    else:
        out += f', from {first} to {last}'
        if (part := conversion(drawn[-1].v, drawn[0].v)) is not None:
            out += f': {part} of the first stage'
    bad = len(p.stages) - len(drawn)
    return out + '.' + (f' {_plural(bad, "stage")} with no data.' if bad else '')


def render_funnel(c: Chart) -> tuple[str, str]:
    """One frame of chart c, whose first element mark is a Funnel: (svg,
    table)."""
    p = plan_funnel(c)
    c, i = p.c, p.c.id
    left, top, right, bottom = p.box
    rows = [p.row(s) for s in p.stages]
    tips = {'mode': 'el', 'pts': [[coord(r2(s.x)), coord(r2(s.y))] for s in p.stages], 'rows': rows}
    marks = [row_band(i, n, s.key, p.box, s.y, p.step, row) for n, (s, row) in enumerate(zip(p.stages, rows))]
    marks.append(group_tag(c, p.key, p.mark.slot or 1, author_classes(p.mark.css), p.group))
    marks += [f'<path id="{i}-b-{p.key}-{s.key}" class="hp-bar hp-funnel" d="{s.d}" fill="currentColor">'
              f'<title>{xml_text(f"{p.group} · {s.k}: {join_parts(s.parts())}")}</title></path>' for s in p.stages if s.d]
    marks.append('</g>')
    empty = not p.most > 0
    # No values run along the bottom: each stands beside its bar.
    axes = ['<g class="hp-axis hp-axis-x" aria-hidden="true"></g>', *names_svg(p.names, left)]
    labels = [f'<text class="hp-label" x="{px(right + NAME_GAP)}" y="{px(s.y)}" dy="0.32em" fill="currentColor" '
              f'fill-opacity="0.7">{xml_text(s.label)}</text>' for s in p.labels if not empty]
    svg = svg_el(c, p.box, describe_funnel(p), c.animate, tips, marks, axes=axes, labels=labels,
                 empty=((left + right) / 2, (top + bottom) / 2) if empty else None)

    head = (f'<th scope="col">{xml_text(c.x_label or "Stage")}</th>'
            f'<th scope="col" data-hp-part="">{xml_text(p.name or "Value")}</th>'
            + ''.join(f'<th scope="col" data-hp-part="{part}">{part}</th>' for part in ('Conversion', 'Overall')))
    body = [f'<tr id="{i}-r-{s.key}"><th scope="row">{xml_text(s.k)}</th>{"".join(cell(v) for _, v in s.parts())}</tr>'
            for s in p.stages]
    return svg, _table(c, [head], body)
