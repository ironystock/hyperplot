"""render_ranges.py: draw values against a target and qualitative ranges:
bullets (Bullet) and gauges (Gauge), as Go's plot/bullet.go, gauge.go and
ranges.go.

Both read the same: a value, its target and the range it is in, each a part
of the value (spec §3.5: "270 K; Target 250 K; Range Good"), so that shade
alone never says a range. check_ranges, range_at, range_text and range_keys
are what they share.

A bullet stands on axes: it is a series of a chart of render.py, whose
plan() calls check_bullet and legend from here, and whose writers call the
rest: bullet_parts, draw_ranges (g.hp-ranges, under the marks), draw_bullet
and describe_bullet. They place everything by role, so that a horizontal
chart (render_rows.py) draws the same bullet turned.

A gauge is an element chart (render_el.py) drawn where Go draws it, with one
row, whose target of the pointer is the whole arc: plan_gauge checks and
lays out, render_gauge writes.
"""

from __future__ import annotations

import math
from dataclasses import dataclass, field
from typing import Callable, Optional, Sequence, Union

from hp_wire import join_parts, reading, wire_text, xml_text
from render import (DASH, Bullet, Chart, Gauge, Mark, Pen, Plan, Point, Range, Series, _check_css, _check_id, _desc,
                    _describe_y, _plural, _round_half_up, _show, _table, author_classes, coord, dash_text, finite, keys, value,
                    value_form, wf_number)
from render_el import (FONT_SIZE, Box, LegendItem, Ring, cell, check_share, check_size, check_slot, group_tag, legend_items,
                       px, r2, sector, size_text, svg_el)
from render_frame import Round, hold_round
from textwidth import truncate, width

MAX_RANGES = 5  # with more, neighbours' shades are too close to tell apart
MAX_KEYED = 3  # and past this many too close to match with a legend key
# The ranges' fill opacities in the text's ink, by how many there are: the
# darkest first, so that a bullet's bar starts on it.
RANGE_OPACITY = {1: ('0.1',), 2: ('0.14', '0.07'), 3: ('0.14', '0.09', '0.05'), 4: ('0.14', '0.11', '0.08', '0.05'),
                 5: ('0.14', '0.115', '0.09', '0.065', '0.04')}
TARGET_THICK = 3  # a target's line, along the values
BULLET_WIDTH = 24  # the widest a bullet's ranges are, as in Go (its bar is a third of that)
GAUGE_FROM = 0.75  # where a gauge's scale starts, in turns from 12 o'clock; it runs over half a turn
GAUGE_REACH = 3  # the room around its arc, for the target's line
BOLD = 1.1  # how much wider its value, semibold, is than textwidth.py measures

Text = Callable[[float], str]


# ---- Ranges ----------------------------------------------------------------------

def check_ranges(i: int, m: Union[Bullet, Gauge]) -> list[Range]:
    """A mark's ranges, at most MAX_RANGES, each end finite and above the one
    before, with their labels as the wire writes them."""
    rs = list(m.ranges)
    if len(rs) > MAX_RANGES:
        raise ValueError(f'{_desc(i, m)}: {len(rs)} ranges; at most {MAX_RANGES} can be told apart (3 is usual)')
    out: list[Range] = []
    for j, r in enumerate(rs):
        if (to := finite(r.to)) is None:
            raise ValueError(f"{_desc(i, m)}: range {j + 1}'s end is not finite")
        if out and not to > out[-1].to:
            raise ValueError(f"{_desc(i, m)}: range {j + 1} ends at {_show(to)}, not above range {j}'s {_show(out[-1].to)}")
        out.append(Range(to, wire_text(r.label)))
    return out


def range_at(rs: Sequence[Range], v: float) -> int:
    """The index of the range that holds v: the first that does not end below
    it, or len(rs) past the last."""
    return next((j for j, r in enumerate(rs) if v <= r.to), len(rs))


def bounds_text(a: Optional[float], b: float, number: Text, text: Text) -> str:
    """The values from a to b with the unit once, "150–225 K", or "−20 to
    −10 K" from a negative one, whose minus would run into the dash; "up to
    150 K" when a is None. number writes a value without its unit, text with
    it."""
    if a is None:
        return f'up to {text(b)}'
    return f'{number(a)}{" to " if a < 0 else DASH}{text(b)}'


def range_text(rs: Sequence[Range], v: float, start: Optional[float], number: Text, text: Text) -> Optional[str]:
    """What a value v reads of its range: the range's label, or its bounds
    without one; past the last, "above " and its label or its end. start is
    where the first range starts, None for wherever the axis does. None, a
    part left out, for a label that is a dash, which would read as
    missing."""
    j = range_at(rs, v)
    if j == len(rs):
        return f'above {rs[-1].label or text(rs[-1].to)}'
    s = rs[j].label or bounds_text(rs[j - 1].to if j else start, rs[j].to, number, text)
    return None if dash_text(s) == DASH else s


def range_keys(rs: Sequence[Range]) -> list[LegendItem]:
    """The legend's keys to the ranges that have a label (the axis names the
    others' ends), none for more than MAX_KEYED ranges."""
    if len(rs) > MAX_KEYED:
        return []
    return [LegendItem(r.label, key='range', cls=range_class(j), opacity=RANGE_OPACITY[len(rs)][j])
            for j, r in enumerate(rs) if r.label]


def range_class(j: int) -> str:
    return f'hp-range hp-range{j + 1}'


def target_key() -> LegendItem:
    return LegendItem('Target', key='target', cls='hp-target')


# ---- Bullets ---------------------------------------------------------------------

@dataclass
class BulletMark(Mark):
    """A Bullet as plan() hands it on: a Mark of kind 'bullet' with its
    targets, one per category or None for no targets, and its ranges."""
    target: Optional[Sequence[Optional[float]]] = None
    ranges: Sequence[Range] = ()


def check_bullet(i: int, m: Bullet) -> BulletMark:
    """A Bullet's input, but for what plan() checks of every mark over
    categories. Its values never raise."""
    _check_css(i, m)
    if len(m.xs) != len(m.ys):
        raise ValueError(f'{_desc(i, m)}: {len(m.xs)} x values but {len(m.ys)} y values')
    if m.target is not None and len(m.target) != len(m.xs):
        raise ValueError(f'{_desc(i, m)}: target has {len(m.target)} values but xs has {len(m.xs)}')
    return BulletMark('bullet', m.name, m.xs, m.ys, css=m.css, target=m.target, ranges=check_ranges(i, m),
                      slot=check_slot(i, m))


def legend(c: Chart, s: Series, room: float) -> tuple[list[LegendItem], int]:
    """A bullet's legend as placed and its height: the measure, the targets
    and the ranges. None when there is nothing but the measure to explain,
    or when it would take more than room px (render_rows.legend_room)."""
    keyed = ([target_key()] if s.mark.target is not None else []) + range_keys(s.mark.ranges)
    if not keyed:
        return [], 0
    return legend_items([LegendItem(s.name, s.slot, s.css), *keyed], c.width, room)


def _texts(p: Plan) -> tuple[Text, Text]:
    """How a bullet writes a value: without the chart's unit, and with it."""
    return (lambda v: wf_number(p, v, False)), (lambda v: wf_number(p, v))


def bullet_parts(p: Plan, s: Series, pt: Optional[Point]) -> list[tuple[str, Optional[str]]]:
    """The parts of a bullet's point: its value, then its target and the
    range the value is in, each only when the mark has any. A category with
    a target and no value has the target alone."""
    m, v, t = s.mark, pt and pt.v, pt and pt.target
    out = [('', None if v is None else wf_number(p, v))]
    if m.target is not None:
        out.append(('Target', None if t is None else wf_number(p, t)))
    if m.ranges:
        out.append(('Range', None if v is None else range_text(m.ranges, v, None, *_texts(p))))
    return out


def _thickness(p: Plan) -> tuple[float, float, float]:
    """How thick a bullet's ranges, its bar and its target are across a
    band: the bar a third of the ranges, the target two thirds."""
    thick = min(BULLET_WIDTH, p.x.bw * 0.8)
    return thick, max(_round_half_up(thick / 3), min(2, thick)), max(_round_half_up(thick * 2 / 3), min(4, thick))


def draw_ranges(p: Plan, s: Series) -> list[str]:
    """g.hp-ranges: a path per range, whose shade every category shares, and
    one of the lines that end them, which keep neighbours apart where their
    shades alone would not. A range outside a fixed y domain keeps its path,
    empty, so that a morph, which matches these by position, keeps every
    range's."""
    thick, _, _ = _thickness(p)
    starts, edges = [p.x.px(cat) - thick / 2 for cat in p.x.cats], Pen(p.turn)
    out, a, rs = ['<g class="hp-ranges" aria-hidden="true">'], p.y.y0, s.mark.ranges
    for j, r in enumerate(rs):
        b, d = min(r.to, p.y.y1), Pen(p.turn)
        if a < b:
            end = p.y.py(b)
            line = _round_half_up(end) + 0.5
            if line > (p.right if p.turn else p.bottom):
                line -= 1  # inside the plot
            for k in starts:
                d.move(k, p.y.py(a)).value(end).key(k + thick).value(p.y.py(a)).close()
                if p.y.inside(r.to):
                    edges.move(k, line).key(k + thick)
        a = max(a, r.to)
        out.append(f'<path class="{range_class(j)}" d="{d.d}" fill="currentColor" '
                   f'fill-opacity="{RANGE_OPACITY[len(rs)][j]}"/>')
    return [*out, f'<path class="hp-range-edge" d="{edges.d}" fill="none" stroke="currentColor" stroke-opacity="0.7"/>',
            '</g>']


def draw_bullet(p: Plan, s: Series) -> list[str]:
    """A bar per value and, over it, a line per target, a category without a
    value too, both with the ids of §4.1 and the native title of the whole
    value. A bar's ends are square: its end is the value. A target outside
    a fixed y domain is drawn, and clipped."""
    _, bar, target = _thickness(p)
    out = []

    def path(kind: str, cls: str, pt: Point, across: float, a: float, b: float) -> None:
        d = Pen(p.turn).move(pt.px - across / 2, a).value(b).key(pt.px + across / 2).value(a).close().d
        out.append(f'<path id="{p.c.id}-{kind}-{s.key}-{p.x.cat_keys[pt.k]}" class="{cls}" d="{d}" fill="currentColor">'
                   f'<title>{xml_text(f"{s.name} · {pt.k}: {value(p, s, pt)}")}</title></path>')
    for pt in s.points:
        if pt.hi is not None:
            path('b', 'hp-bar hp-bullet', pt, bar, p.y.py(p.y.clamp(pt.lo)), p.y.py(p.y.clamp(pt.hi)))
        if pt.target is not None:
            v = p.y.py(pt.target)
            path('t', 'hp-target', pt, target, v - TARGET_THICK / 2, v + TARGET_THICK / 2)
    return out


def describe_bullet(p: Plan, s: Series, where: str) -> str:
    """A bullet's part of the chart's <desc>, as Go writes it: "Bullet chart
    of Revenue with targets and 3 ranges (Poor up to 150 K, Fair up to 225
    K, Good up to 300 K). 1 value missing.", then where, the sentence on the
    categories, and the values' axis."""
    _, text = _texts(p)
    out = ('Horizontal bullet' if p.turn else 'Bullet') + f' chart of {s.name}'
    has = ['targets'] if any(pt.target is not None for pt in s.points) else []
    if rs := s.mark.ranges:
        ends = ', '.join(f'{r.label} up to {text(r.to)}'.lstrip(' ') for r in rs)
        has.append(f'{_plural(len(rs), "range")} ({ends})')
    out += f' with {" and ".join(has)}.' if has else '.'
    bad = sum(pt.v is None for pt in s.points)
    if bad == len(s.points):
        out += ' No data.'
    elif bad:
        out += f' {_plural(bad, "value")} missing.'
    return out + where + (f' {_describe_y(p)}' if s.has_data() else '')


# ---- Gauges ----------------------------------------------------------------------

@dataclass
class Arc(Ring):
    """The ring a gauge's arcs are of."""
    cx: float = 0.0
    cy: float = 0.0
    ro: float = 0.0
    ri: float = 0.0


@dataclass
class GaugePlan:
    """A gauge, checked and laid out."""
    c: Chart
    mark: Gauge
    name: str
    key: str  # its group's key (§4.1)
    lo: float  # the ends of the scale
    hi: float
    value: Optional[float]
    target: Optional[float]
    ranges: list[Range]
    text: Optional[str] = None  # the value as written
    where: Optional[str] = None  # and the range it is in
    legend: list[LegendItem] = field(default_factory=list)
    arc: Arc = field(default_factory=Arc)
    round: Optional[Round] = None

    @property
    def box(self) -> Box:
        a = self.arc
        return a.cx - a.ro, a.cy - a.ro, a.cx + a.ro, a.cy

    @property
    def target_drawn(self) -> bool:
        return self.target is not None and self.lo <= self.target <= self.hi

    def number(self, v: float) -> str:
        return wire_text(self.mark.format(v) if self.mark.format else value_form(v))

    def full(self, v: float) -> str:
        """v with the unit."""
        return self.number(v) + wire_text(self.c.unit)

    def part(self, v: float) -> Optional[str]:
        """v as a part, None when the mark's format gives it no text, or a
        dash with spaces around it, which would read as missing too."""
        s = size_text(self.c, self.mark, v)
        return None if s is None or dash_text(s) == DASH else s

    @property
    def scale(self) -> str:
        return f'{self.full(self.lo)} to {self.full(self.hi)}'

    def parts(self) -> list[tuple[str, Optional[str]]]:
        """Its value in parts (spec §3.5), all missing without a value. A
        part, and a column, for the target and the range only when it has
        any."""
        has = self.value is not None
        out = [('', self.text)]
        if self.target is not None:
            out.append(('Target', self.part(self.target) if has else None))
        if self.ranges:
            out.append(('Range', self.where))
        return [*out, ('Scale', self.scale if has else None)]

    def turn_of(self, v: float) -> float:
        """The place of v on the scale, in turns, no farther than its ends."""
        return GAUGE_FROM + max(0.0, min(1.0, (v - self.lo) / (self.hi - self.lo))) / 2

    def line(self, v: float, reach: float) -> str:
        """A line across the ring at v, reach px past both its edges."""
        (x0, y0), (x1, y1) = (self.arc.point(self.turn_of(v), r) for r in (self.arc.ri - reach, self.arc.ro + reach))
        return f'M{px(x0)},{px(y0)}L{px(x1)},{px(y1)}'


def plan_gauge(c: Chart) -> GaugePlan:
    """Check chart c, whose first element mark is a Gauge, and lay it out."""
    _check_id(c)
    check_share(c, 'a gauge is drawn alone')
    m = c.marks[0]
    pre = _desc(0, m)
    _check_css(0, m)
    check_slot(0, m)
    lo, hi = finite(m.min), finite(m.max)
    if lo is None or hi is None:
        raise ValueError(f'{pre}: min and max must be finite')
    if not lo < hi:
        raise ValueError(f'{pre}: min {_show(lo)} is not less than max {_show(hi)}')
    ranges = check_ranges(0, m)
    for j, r in enumerate(ranges):
        if not lo < r.to <= hi:
            raise ValueError(f'{pre}: range {j + 1} ends at {_show(r.to)}, outside the scale from {_show(lo)} to {_show(hi)}')
    W, H = check_size(c, 'gauge')

    name = wire_text(m.name or '') or wire_text(c.y_label)
    p = GaugePlan(c, m, name or 'Series 1', keys([name or '#0'])[0], lo, hi, finite(m.value), finite(m.target), ranges)
    if (v := p.value) is not None:
        p.text = p.part(v)
        if ranges:
            p.where = ('below the scale' if v < lo else 'above the scale' if v > hi else
                       range_text(ranges, v, lo, p.number, p.full))
    top, keyed = 0, ([target_key()] if p.target_drawn else []) + range_keys(ranges)
    if keyed:
        p.legend, top = legend_items([LegendItem(p.name, m.slot or 1, author_classes(m.css)), *keyed], W, H / 2)
    # The arc over a row of text. Its size depends on the chart's alone, so
    # a live gauge keeps its place.
    row, h, a = FONT_SIZE + 8, H - top, p.arc
    a.ro = float(max(math.floor(min(h - row, W / 2) - GAUGE_REACH), 4))
    a.cx, a.cy = _round_half_up(W / 2), _round_half_up(top + (h - row - a.ro + GAUGE_REACH) / 2 + a.ro)
    room = GAUGE_REACH, top + GAUGE_REACH, W - GAUGE_REACH, H - row
    p.round = Round(a.ro, 4, 0.5, lambda _: room)
    a.cx, top, a.ro = hold_round(c, p.round, a.cx, a.cy - a.ro)
    a.cy = top + a.ro
    a.ri = a.ro - max(_round_half_up(a.ro / 4), 3)
    return p


def _draw_gauge(p: GaugePlan) -> list[str]:
    """What is seen of the arc over its target, which stays the one under the
    pointer: the scale, its ranges and the lines that end them, the value's
    arc and the target. What has no length is left out."""
    a, out, last = p.arc, [], GAUGE_FROM + 0.5

    def path(cls: str, d: str, paint: str = 'fill="currentColor"') -> None:
        if d:
            out.append(f'<path {cls} d="{d}" pointer-events="none" {paint}/>')
    # The track is what no range covers: under one it would darken the shade.
    start, track = (p.ranges[-1].to, '0.04') if p.ranges else (p.lo, '0.1')
    path('class="hp-gauge-track"', sector(a, p.turn_of(start), last), f'fill="currentColor" fill-opacity="{track}"')
    start = p.lo
    for j, r in enumerate(p.ranges):
        path(f'class="{range_class(j)}"', sector(a, p.turn_of(start), p.turn_of(r.to)),
             f'fill="currentColor" fill-opacity="{RANGE_OPACITY[len(p.ranges)][j]}"')
        start = r.to
    path('class="hp-range-edge"', ''.join(p.line(r.to, 0) for r in p.ranges),
         'fill="none" stroke="currentColor" stroke-opacity="0.7"')
    if p.value is not None:
        mid, half = (a.ro + a.ri) / 2, (a.ro - a.ri) / 4
        path('class="hp-gauge-value"', sector(Arc(a.cx, a.cy, r2(mid + half), r2(mid - half)), GAUGE_FROM, p.turn_of(p.value)))
    if p.target_drawn:
        path(f'id="{p.c.id}-t-{p.key}-{keys([p.name])[0]}" class="hp-target"', p.line(p.target, 2),
             f'fill="none" stroke="currentColor" stroke-width="{TARGET_THICK}"')
    return out


def _gauge_labels(p: GaugePlan) -> list[str]:
    """The ends of the scale under the ends of the arc, the name of the
    value's range between them, and the value in the hole."""
    a, W, f, out = p.arc, p.c.width, FONT_SIZE, []
    y, middle = px(a.cy + 4 + f / 2), 'dy="0.32em" text-anchor="middle"'
    free = math.inf  # from the centre to the nearer of the two ends' labels
    for v, side in ((p.lo, -1), (p.hi, 1)):
        if (s := p.part(v)) is None:
            continue
        s = truncate(s, f, W / 2 - 2)
        half = width(s, f) / 2
        x = max(half, min(W - half, a.cx + side * max((a.ro + a.ri) / 2, half + 1)))
        out.append(f'<text class="hp-label" x="{px(x)}" y="{y}" {middle} fill="currentColor" fill-opacity="0.7">'
                   f'{xml_text(s)}</text>')
        free = min(free, abs(x - a.cx) - half)
    if p.where and (room := 2 * (min(free, W / 2) - 6)) >= 2 * f:
        out.append(f'<text class="hp-label hp-gauge-label" x="{px(a.cx)}" y="{y}" fill="currentColor" {middle}>'
                   f'{xml_text(truncate(p.where, f, room))}</text>')
    if p.text is not None:
        # Twice the text's size, or what fits in the hole, but never less
        # than the text's, and cut only where the chart ends.
        size = 2 * f
        hole = 2 * math.sqrt(max(a.ri * a.ri - size * size, 0)) - 8
        if (w := width(p.text, size * BOLD)) > hole:
            size = max(math.floor(size * hole / w), f)
        big = f' font-size="{size}"' if size != f else ''
        out.append(f'<text class="hp-label hp-gauge-label" x="{px(a.cx)}" y="{px(a.cy - _round_half_up(size * 0.6))}" '
                   f'fill="currentColor" {middle} font-weight="600"{big}>{xml_text(truncate(p.text, size * BOLD, W))}</text>')
    return out


def describe_gauge(p: GaugePlan) -> str:
    """The chart's <desc>, as Go writes it: "Gauge: CPU 72% on a scale of 0%
    to 100%. Target 80%. Range: Good (50–80%)."."""
    out = f'Gauge: {p.name}{f" {p.text}" if p.text else ""} on a scale of {p.scale}.'
    if p.value is None:
        out += ' No data.'
    if p.target is not None:
        out += f' Target {p.full(p.target)}.'
    if p.where:
        out += f' Range: {p.where}'
        j = range_at(p.ranges, p.value)
        if p.value >= p.lo and j < len(p.ranges) and p.ranges[j].label:
            out += f' ({bounds_text(p.ranges[j - 1].to if j else p.lo, p.ranges[j].to, p.number, p.full)})'
        out += '.'
    return out


def render_gauge(c: Chart) -> tuple[str, str]:
    """One frame of chart c, whose first element mark is a Gauge: (svg,
    table). Never hp-anim, whatever the chart asks: a transition would pull
    the arcs off the circle (§6.8.4)."""
    p = plan_gauge(c)
    a, parts, row_key = p.arc, p.parts(), keys([p.name])[0]
    row = {'t': p.name, 'k': p.name, 'v': [[p.mark.slot or 1, '', join_parts(parts)]]}
    at = a.point(p.turn_of(p.lo if p.value is None else p.value), (a.ro + a.ri) / 2)
    marks = [group_tag(c, p.key, p.mark.slot or 1, author_classes(p.mark.css), p.name),
             f'<path id="{c.id}-e-{row_key}" class="hp-hit" data-hp-i="0" d="{sector(a, GAUGE_FROM, GAUGE_FROM + 0.5)}" '
             f'fill="none" pointer-events="all"><title>{xml_text(reading(row))}</title></path>', *_draw_gauge(p), '</g>']
    left, top, right, bottom = p.box
    svg = svg_el(c, p.box, describe_gauge(p), False, {'mode': 'el', 'pts': [[coord(v) for v in at]], 'rows': [row]}, marks,
                 legend=p.legend, labels=_gauge_labels(p),
                 empty=((left + right) / 2, (top + bottom) / 2) if p.value is None else None)
    head = '<th scope="col">Name</th>' + ''.join(
        f'<th scope="col" data-hp-part="{label}">{label or "Value"}</th>' for label, _ in parts)
    body = f'<tr id="{c.id}-r-{row_key}"><th scope="row">{xml_text(p.name)}</th>{"".join(cell(v) for _, v in parts)}</tr>'
    return svg, _table(c, [head], [body])
