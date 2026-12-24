"""render_comparisons.py: the marks that compare the values of one category:
dumbbells and diverging bars, and the labels at the ends of lines that make
a slope chart, as Go's plot/dumbbell.go, plot/diverging.go and
plot/endlabels.go.

They are series of render.py like any other (Mark kinds 'dumbbell' and
'diverging', and 'line' with points and end_labels), drawn on its axes.
What is theirs alone is here: how their marks share a chart, where a
category's levels or dots stand, and their sentences in the description.
"""

from __future__ import annotations

import math
from dataclasses import dataclass, replace
from typing import Callable, Optional

from hp_wire import number, xml_text
from render import (DUMBBELL_RADIUS, Chart, Mark, Pen, Plan, Point, Series, _desc, _describe_dropped, _describe_y,
                    _plural, finite, legend_entries, num)
from render_el import LegendItem, legend_items
from textwidth import truncate, width

FONT_SIZE = 12
# The shapes dumbbells without a symbol take, in order.
SHAPES = ('circle', 'diamond', 'square', 'triangle', 'triangle-down', 'x')
LABEL_OFFSET = 8  # from a line's end to its label
LEADER_ROOM = 14  # and how much more where a label has moved, for the line back to its point
LEADER_FROM = 2  # how far a label moves before it gets that line


# ---- What shares a chart --------------------------------------------------------

def check(marks: list[Mark]) -> list[Mark]:
    """The chart's data marks, each dumbbell with its shape. Raises
    ValueError when dumbbells or diverging bars stand alone, beside another
    kind of mark or over other categories than the first's, or when the
    middle of an odd number of diverging bars is not the neutral one."""
    for kind, what, many in (('dumbbell', 'a dumbbell', 'dumbbells'), ('diverging', 'a diverging bar', 'diverging bars')):
        first = next((i for i, m in enumerate(marks) if m.kind == kind), None)
        if first is None:
            continue
        for i, m in enumerate(marks):
            if m.kind != kind:
                a, b = max(i, first), min(i, first)
                raise ValueError(f'{_desc(a, marks[a])} cannot share a chart with {_desc(b, marks[b])}: '
                                 f'{what} shares a chart only with other {many} and annotations')
            if list(m.xs) != list(marks[first].xs):
                raise ValueError(f"{_desc(i, m)}: xs differ from mark {first}'s; {many} share their categories")
        if len(marks) == 1:
            raise ValueError(f'{_desc(0, marks[0])}: a chart of {many} needs 2 or more')
        if kind == 'dumbbell':
            return _shapes(marks)
        _check_neutral(marks)
    return marks


def _shapes(marks: list[Mark]) -> list[Mark]:
    """The dumbbells, each with a symbol: its own, or one fill_shapes gives
    it."""
    names = [m.symbol for m in marks]
    fill_shapes(names)
    return [replace(m, symbol=n) for m, n in zip(marks, names)]


def fill_shapes(names: list[str]) -> None:
    """Give each '' in names the first of SHAPES that no other entry has;
    when they run out, they start over."""
    taken, left = set(names), list(SHAPES)
    for i, n in enumerate(names):
        if not n:
            left = [s for s in left if s not in taken]
            if not left:  # more names than shapes
                left, taken = list(SHAPES), set()
            names[i] = left.pop(0)


def _check_neutral(marks: list[Mark]) -> None:
    n = len(marks)
    for i, m in enumerate(marks):
        if m.neutral and n % 2 == 0:
            raise ValueError(f'{_desc(i, m)}: neutral is set, but {n} diverging bars have no middle one')
        if m.neutral and i != n // 2:
            raise ValueError(f'{_desc(i, m)}: neutral is set on a mark that is not the middle one')
    if n % 2 and not marks[n // 2].neutral:
        raise ValueError(f'{_desc(n // 2, marks[n // 2])}: {n} diverging bars without a neutral middle; an odd count '
                         'needs one')


def legend(c: Chart, series: list[Series], room: float) -> tuple[list[LegendItem], int]:
    """The legend of dumbbells, diverging bars, or lines of which any has
    end_labels, as placed, and its height. It wraps, as Go's does: these
    charts have up to eight names, a level's are often long, and an end
    label may lose its name, which the legend alone then gives. None when
    it would take more than room px (render_rows.legend_room)."""
    return legend_items([LegendItem(label, key='line' if s.kind == 'line' else shape, cls=cls.removeprefix('hp-key '))
                         for s in series for cls, shape, label, _ in legend_entries([s])], c.width, room)


# ---- Diverging bars ----------------------------------------------------------------

def diverging_edges(series: list[Series]) -> None:
    """Set the edges of the levels of a diverging bar chart, which share
    their categories: the neutral one from -v/2 to v/2, the others outward
    from there, the first half below zero and the second above. lo is a
    segment's inner end and hi its outer. A missing value, or one below 0,
    has none."""
    n = len(series)
    for i in range(len(series[0].points)):
        pts = [s.points[i] for s in series]
        for pt in pts:
            pt.lo = pt.hi = None

        def drawn(pt: Point) -> bool:
            return pt.k is not None and pt.v is not None and pt.v >= 0
        start = 0.0
        if series[n // 2].neutral and drawn(pts[n // 2]):
            start = pts[n // 2].v / 2
            pts[n // 2].lo, pts[n // 2].hi = 0 - start, start
        for sign, side in ((-1, reversed(pts[:n // 2])), (1, pts[n - n // 2:])):
            at = start
            for pt in side:
                if not drawn(pt) or finite(at + pt.v) is None:
                    continue
                pt.lo, pt.hi = 0 + sign * at, 0 + sign * (at + pt.v)
                at += pt.v


def value_at(p: Plan, v: float) -> str:
    """A place on the value axis, a rule's or an end of a range, for the
    description: on that of diverging bars, whose labels have no sign, "20%
    below the center line"."""
    return _from_center(p, v, p.fmt(abs(v))) if p.y.signless else p.fmt(v)


def _from_center(p: Plan, v: float, size: str) -> str:
    if v == 0:
        return 'the center line'
    side = ('left of' if v < 0 else 'right of') if p.turn else 'below' if v < 0 else 'above'
    return f'{size} {side} the center line'


def describe_diverging(p: Plan) -> str:
    """The <desc> of a diverging bar chart after its type, as Go writes it:
    " of 5 levels from Never to Always, Neutral centered, for 2 categories
    from Service to Prices. Values up to 100% on either side of the center
    line."."""
    n, mid = len(p.series), p.series[len(p.series) // 2]
    out = f' of {n} levels from {p.series[0].name} to {p.series[-1].name}'
    if mid.neutral:
        out += f', {mid.name} centered' + ',' * bool(p.x.cats)
    out += _across(p, 'for') + '.'
    if not any(s.has_data() for s in p.series):
        return out + ' No data.'
    if bad := sum(pt.hi is None for s in p.series for pt in s.points):
        out += f' {_plural(bad, "value")} missing.'
    lo, hi = p.y.y0, p.y.y1

    def end(v: float) -> str:
        return number(round(abs(v), 9)) + p.c.unit
    out += ' Values' + (f' ({p.c.y_label})' if p.c.y_label else '')
    if lo == -hi:
        return f'{out} up to {end(hi)} on either side of the center line.'
    return f'{out} from {_from_center(p, lo, end(lo))} to {_from_center(p, hi, end(hi))}.'


# ---- Dumbbells -----------------------------------------------------------------------

def spread(p: Plan) -> dict[tuple[str, str], float]:
    """How far along the category axis dots stand from the middle of their
    band, by (series key, category): only dots whose middles are within a
    radius of one another do, side by side in mark order, as close as the
    band makes them. Drawn on one another, only the last would show."""
    out: dict[tuple[str, str], float] = {}
    for cat in p.x.cats:
        run: list[tuple[float, int]] = []  # (pixel, series index), neighbours
        for at in [*sorted(_dots(p, cat)), None]:
            if run and (at is None or at[0] - run[-1][0] >= DUMBBELL_RADIUS):
                step, n = min(2 * DUMBBELL_RADIUS + 2, p.x.bw / len(run)), len(run)
                for j, i in enumerate(sorted(i for _, i in run) if n > 1 else ()):
                    out[p.series[i].key, cat] = (j - (n - 1) / 2) * step
                run = []
            if at is not None:
                run.append(at)
    return out


def _dots(p: Plan, cat: str) -> list[tuple[float, int]]:
    """Where the dots of a category stand on the value axis, in px, each
    with its series' index."""
    return [(p.y.py(pt.hi), i) for i, s in enumerate(p.series) for pt in s.at.get(cat, ())]


def links(p: Plan) -> list[str]:
    """The line of every category from its lowest dot to its highest, in a
    group of its own under the series: it is of no one series, and lets the
    pointer through to what lies under it."""
    out = ['<g aria-hidden="true" pointer-events="none">']
    for cat in p.x.cats:
        ends = [v for v, _ in _dots(p, cat)]
        if not ends or min(ends) >= max(ends):
            continue  # one dot, none, or all at one value
        d = Pen(p.turn).move(p.x.px(cat), min(ends)).value(max(ends)).d
        out.append(f'<path id="{p.c.id}-l-{p.x.cat_keys[cat]}" class="hp-link" d="{d}" fill="none" '
                   'stroke="currentColor" stroke-width="1"/>')
    return [*out, '</g>']


def _across(p: Plan, word: str) -> str:
    """" across 12 categories from Ohio to Utah", with word for "across",
    and the x label where there is one."""
    cats, label = p.x.cats, f' ({p.c.x_label})' if p.c.x_label else ''
    if not cats:
        return ''
    if len(cats) == 1:
        return f' {word} 1 category{label}, {cats[0]}'
    return f' {word} {len(cats)} categories{label} from {cats[0]} to {cats[-1]}'


def _counts(pairs: list[tuple[float, float]], *words: str) -> str:
    """How many of the pairs (a, z) go up, down and nowhere, each count in
    its words, without those of 0: "higher in 8, lower in 3"."""
    n = [sum(z > a for a, z in pairs), sum(z < a for a, z in pairs), sum(z == a for a, z in pairs)]
    return ', '.join(w.format(k) for w, k in zip(words, n) if k)


def describe_dumbbell(p: Plan) -> str:
    """The <desc> of a dumbbell chart after its type, as Go writes it: "
    comparing 2020 and 2025 across 4 categories from Ohio to Texas: 2025 is
    higher in 1, lower in 2. 1 category lacks a value. Y axis 40 to
    60%."."""
    names = [s.name for s in p.series]
    out = ' comparing ' + (' and '.join(names) if len(names) == 2 else f'{len(names)} series ({", ".join(names)})')
    out += _across(p, 'across')
    whole = [cat for cat in p.x.cats if all(s.at.get(cat) for s in p.series)]
    if len(names) == 2 and whole:
        first, second = (s.at for s in p.series)
        out += f': {names[1]} is ' + _counts([(first[cat][0].hi, second[cat][0].hi) for cat in whole],
                                             'higher in {}', 'lower in {}', 'equal in {}')
    out += '.'
    if not any(s.has_data() for s in p.series):
        return f'{out} No data.{_describe_dropped(p)}'
    gaps = len(p.x.cats) - len(whole)
    if gaps:
        out += ' 1 category lacks a value.' if gaps == 1 else f' {gaps} categories lack a value.'
    return f'{out} {_describe_y(p)}{_describe_dropped(p)}'


# ---- The labels at a line's ends, and slope charts --------------------------------------

@dataclass
class EndLabel:
    """A label at an end of a line with end_labels: the series' name and its
    value there."""
    pt: Point
    name: str
    left: bool  # of its point
    y: float  # its middle
    from_y: float  # and its point's
    text: str = ''
    gap: float = 0.0  # from the point's centre to the label

    @property
    def moved(self) -> bool:
        """Whether it stands away from its point's y, with a line back to it."""
        return abs(self.y - self.from_y) > LEADER_FROM

    def x(self) -> float:
        """Where it starts, or for one on the left ends."""
        return self.pt.px - self.gap if self.left else self.pt.px + self.gap


def ends_of(s: Series, x) -> Optional[tuple[Point, Point]]:
    """The leftmost and the rightmost plotted point of a line over
    categories, or None without any."""
    pts = [pt for pt in s.points if pt.hi is not None]
    if not pts:
        return None
    first = min(pts, key=lambda pt: x.order(pt.x))
    return first, max(reversed(pts), key=lambda pt: x.order(pt.x))


def end_labels(series: list[Series], x, y, fmt: Callable[[Optional[float]], str],
               box: tuple[float, float, float, float]) -> tuple[list[EndLabel], float, float]:
    """The labels of every line with end_labels for the plot box, whose y
    axis is bound, and the range left for the categories: the plot, less
    the room the labels need outside the first and last points. The labels
    stay inside the plot, so the tick labels beside it keep their place."""
    left, top, right, bottom = box
    room, n = right - left, max(len(x.cats), 1)
    out, need = [], []
    for on_left in (True, False):
        side = []
        for s in series:
            if not s.mark.end_labels or (ends := ends_of(s, x)) is None:
                continue
            if ends[0] is ends[1]:  # one point has one label, on the side where it stands
                if on_left != (n > 1 and x.order(ends[0].x) == 0):
                    continue
            pt = ends[0] if on_left else ends[1]
            py = y.py(pt.hi)
            if top - 1 <= py <= bottom + 1:  # else outside a fixed domain: the point is not drawn either
                side.append(EndLabel(pt, s.name, on_left, py, py))
        spread_labels(side, top, bottom, FONT_SIZE + 2)
        gap = LABEL_OFFSET + LEADER_ROOM * any(e.moved for e in side)
        for e in side:
            e.gap, e.text = gap, end_text(e.name, fmt(e.pt.v), on_left, max(room / 3 - gap, 0))
        need.append(min(max(width(e.text, FONT_SIZE) for e in side) + gap, room / 3) if side else 0.0)
        out += side
    # The middle of the first band is half a step from the start of the
    # range, room that the labels use before the range gives way. With h the
    # half step and n bands, 2nh is what is left of the plot after each side
    # gave up need - h, or nothing.

    def give(total: float, sides: int) -> float:
        return (room - total) / (2 * n - sides)
    h, small, big = give(0, 0), min(need), max(need)
    if big > h:
        h = give(big, 1)
        if small > h and n > 1:
            h = give(big + small, 2)
    return out, left + max(need[0] - h, 0), right - max(need[1] - h, 0)


def end_text(name: str, value: str, left: bool, room: float) -> str:
    """A label: the value next to the point, and the name, cut first, on its
    far side. A cut name keeps three letters or is left out."""
    cut = truncate(name, FONT_SIZE, max(room - width(' ' + value, FONT_SIZE), 0))
    if cut != name and len(cut) < 4:
        cut = ''
    if not cut or width(f'{cut} {value}', FONT_SIZE) > room:
        return truncate(value, FONT_SIZE, room)
    return f'{cut} {value}' if left else f'{value} {cut}'


def spread_labels(labels: list[EndLabel], top: float, bottom: float, gap: float) -> None:
    """Move the labels of one side apart, so that their middles are gap or
    more from one another and between top and bottom: once down and once up,
    in the order of their points, and of the marks where two points are
    level. Where there is no room for that they share what there is."""
    order = sorted(labels, key=lambda e: e.y)
    if len(order) > 1:
        gap = min(gap, (bottom - top) / (len(order) - 1))
    at = top
    for e in order:
        e.y = max(e.y, at)
        at = e.y + gap
    at = bottom
    for e in reversed(order):
        e.y = min(e.y, at)
        at = e.y - gap


def end_labels_svg(p: Plan) -> list[str]:
    """The end labels, and after them the lines of those that moved, so that
    a morph, which matches both by position, keeps each label its own."""
    out = [f'<text class="hp-label hp-end-label" x="{num(e.x())}" y="{num(e.y)}" dy="0.32em" '
           f'text-anchor="{"end" if e.left else "start"}" fill="currentColor" fill-opacity="0.7">{xml_text(e.text)}</text>'
           for e in p.ends]
    for e in p.ends:
        if e.moved:  # from just outside the point to just short of the label
            side = -1 if e.left else 1
            out.append(f'<path class="hp-leader" d="M{num(e.pt.px + side * (LABEL_OFFSET - 2))},{num(e.from_y)}'
                       f'L{num(e.x() - side * 3)},{num(e.y)}" fill="none" stroke="currentColor" stroke-opacity="0.4"/>')
    return out


def is_slope(p: Plan) -> bool:
    """Whether p is a slope chart: lines over two categories, all with
    end_labels."""
    return (bool(p.series) and p.x is not None and p.x.kind == 'band' and len(p.x.cats) == 2
            and all(s.kind == 'line' and s.mark.end_labels for s in p.series))


def describe_slope(p: Plan) -> str:
    """The <desc> of a slope chart, as Go writes it: "Slope chart of 3 series
    from 2020 to 2025: 2 rose, 1 fell. Y axis 40 to 60%."."""
    ends = [ends_of(s, p.x) for s in p.series]
    whole = [(e[0].hi, e[1].hi) for e in ends if e and e[0] is not e[1]]
    of = p.series[0].name if len(p.series) == 1 else f'{len(p.series)} series'
    counts = _counts(whole, '{} rose', '{} fell', '{} stayed the same')
    out = f'Slope chart of {of} from {p.x.cats[0]} to {p.x.cats[1]}' + (f': {counts}' if counts else '') + '.'
    if not any(ends):
        return f'{out} No data.{_describe_dropped(p)}'
    if gaps := len(ends) - len(whole):
        out += f' {gaps} lack{"s" if gaps == 1 else ""} a value.'
    return f'{out} {_describe_y(p)}{_describe_dropped(p)}'
