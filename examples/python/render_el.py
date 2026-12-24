"""render_el.py: draw element charts, whose marks stand on no axes: pies.

render.render() hands a chart with a Pie to render() here. An element chart
is read in hover mode el (spec §3.5.1): each slice is a target of its own,
path#{chart}-e-{rowKey}[data-hp-i], and the metadata holds one anchor and
one row per slice. It shares the sizes, the ids, the tooltip rows and the
table's frame with the charts of render.py, and nothing about axes: the
root has no data-hp-x and no data-hp-y, and there is no crosshair or band
highlight.

The pipeline, as Go's plot/el.go and plot/pie.go:

1. build: a Pie's checks, its slices in drawing order (Other last), their
   slots and what they say (Slice);
2. legend_rows and layout: the legend's rows, then the pie between its
   labels, and each slice's sector and anchor;
3. place_labels: the labels around the pie, or in a column on each side
   with leader lines when two would touch;
4. _svg, tips_el and table_el.

The labels and the legend measure text as Go does (textwidth.py), so a pie
is drawn where Go draws it. fold() sums the smallest parts into one.
"""

from __future__ import annotations

import math
from dataclasses import dataclass, field
from typing import Optional, Sequence

from hp_wire import join_parts, reading, tips_json, wire_text, xml_attr, xml_text
from render import (CLIP_PAD, DASH, MAX_SERIES, MISSING_CELL, Chart, Pie, Rule, _check_css, _check_id, _desc, _plural,
                    _round_half_up, _svg_head, _table, author_classes, coord, finite, keys, num, value_form)
from textwidth import truncate, width

# The most slices, Other included. They sit in a ring, so the last coloured
# slice touches the first, a pair of slots the palettes do not validate;
# Go's TestPieRing measures every ring.
MAX_SLICES = 6
MAX_UNLABELLED = 3  # and the most that no_labels allows: up to here colour alone tells slices apart
MAX_HOLE = 0.9
MIN_SIZE = 50  # the least width and height of a chart, as in Go
FONT_SIZE = 12
SLICE_REACH = 8  # a label's distance from the rim, and a 0% slice's anchor's
COLUMN_REACH = 16  # the distance of a label column from the rim
LEADER_GAP = 3  # between a leader and its label
MAX_LABEL = 160  # the widest a label is drawn
LEGEND_ROW = FONT_SIZE + 6
LEGEND_KEY = 16  # a swatch and the gap to its label
LEGEND_GAP = 16  # between two items


@dataclass
class Slice:
    """One slice: a series group, a metadata row and a table row, all in
    drawing order."""
    name: str  # the category, or "Series N" for one without a name
    k: str  # the category
    slot: int
    css: str  # the classes after hp-s{slot}: hp-neutral for Other, then the author's
    size: Optional[str]  # the formatted size, None for a missing one or without text (size_text)
    missing: bool = False  # it has no size, which the description counts
    share: Optional[str] = None  # "45%", None while the total is 0
    start: float = 0.0  # in turns, clockwise from 12 o'clock
    end: float = 0.0
    key: str = ''  # its group's key (§4.1)
    row_key: str = ''  # its target's and its table row's
    d: str = ''  # its sector, '' for one with no area
    at: tuple[float, float] = (0.0, 0.0)  # its anchor


@dataclass
class Label:
    """A slice's label as placed, with its leader line when it stands in a
    column."""
    slice: Slice
    mid: float  # the slice's middle, in turns
    x: float
    y: float
    side: int  # 1 to the right of the pie, -1 to the left
    text: str = ''
    leader: str = ''


@dataclass
class PiePlan:
    """A pie, laid out. The plot box is the square around the pie that
    holds every slice and anchor (data-hp-plot, spec §4.2)."""
    c: Chart
    mark: Pie
    name: str
    slices: list[Slice]
    total: float
    legend: list[tuple[Slice, str, float, float]] = field(default_factory=list)  # the slice, its text, x and y
    top: float = 0.0  # below the legend
    cx: float = 0.0
    cy: float = 0.0
    ro: float = 0.0  # the outer and the inner radius
    ri: float = 0.0

    @property
    def box(self) -> tuple[float, float, float, float]:
        reach = self.ro + SLICE_REACH
        return self.cx - reach, self.cy - reach, self.cx + reach, self.cy + reach

    def point(self, t: float, r: float) -> tuple[float, float]:
        """The point at t turns and radius r, to the two decimals it is
        written with."""
        dx, dy = turn(t)
        return coord(self.cx + r * dx), coord(self.cy + r * dy)


def render(c: Chart) -> tuple[str, str]:
    """One frame of chart c, which has a Pie: (svg, table)."""
    p = plan(c)
    return _svg(p), table_el(p)


def plan(c: Chart) -> PiePlan:
    """Validate c and lay it out."""
    _check_id(c)
    p = build(c)
    legend_rows(p)
    layout(p)
    return p


# ---- The parts ----------------------------------------------------------------

def _size(v) -> Optional[float]:
    """A slice's size, or None when it is missing: not finite, beyond
    ±1e300 or negative."""
    f = finite(v)
    return f if f is not None and f >= 0 else None


def fold(xs: Sequence[str], ys: Sequence[Optional[float]], keep: int,
         other: str) -> tuple[Sequence[str], Sequence[Optional[float]]]:
    """Categories and sizes for a Pie that would have too many slices (Go's
    Fold): the keep largest parts, in their order in xs, then the sum of the
    rest as the category other, always last. Set Pie.other to the same name
    and keep at most 5.

    The result ends with other even when there was nothing to fold (its size
    is then 0), so a live pie keeps its slices and colours as parts come and
    go. Of equal parts the earlier is kept. A missing part is kept only when
    there is room and adds nothing to the sum, and a category that is itself
    named other is always part of the rest. Empty xs, and lists of unequal
    length (an error a Pie reports), come back as they are."""
    if not xs or len(xs) != len(ys):
        return xs, ys
    size = [_size(v) for v in ys]
    order = sorted((i for i, x in enumerate(xs) if x != other), key=lambda i: -1.0 if size[i] is None else size[i],
                   reverse=True)  # reverse keeps the order of equal parts
    kept = {*order[:max(0, keep)]}
    fx, fy, rest = [], [], 0.0
    for i, x in enumerate(xs):
        if i in kept:
            fx.append(x)
            fy.append(ys[i])
        elif size[i] is not None:
            rest += size[i]
    return [*fx, other], [*fy, rest]


def share_text(v: float) -> str:
    """A share from 0 to 1 as a percentage with at most one decimal: "45%",
    "12.5%". One that is not quite nothing or everything never reads as if
    it were: "<0.1%", ">99.9%"."""
    pct = _round_half_up(v * 1000) / 10
    if v > 0 and pct == 0:
        return '<0.1%'
    if v < 1 and pct == 100:
        return '>99.9%'
    return value_form(pct) + '%'


def fill_slots(slots: list[int]) -> Optional[tuple[int, int]]:
    """Give each 0 in slots the lowest free slot, in order. Two pinned to
    one slot are returned as their indexes, and nothing is filled."""
    owner: dict[int, int] = {}
    for i, s in enumerate(slots):
        if s and owner.setdefault(s, i) != i:
            return owner[s], i
    free = (s for s in range(1, MAX_SERIES + 1) if s not in owner)
    slots[:] = [s or next(free) for s in slots]
    return None


def build(c: Chart) -> PiePlan:
    """Check the chart's marks, of which one is a Pie, and turn it into
    slices. Sizes never raise; what the caller wrote does, as in Go."""
    i = next(i for i, m in enumerate(c.marks) if isinstance(m, Pie))
    m = c.marks[i]
    if len(c.marks) > 1:
        a = max(i, 1)
        late, early = (f'mark {j} (rule)' if isinstance(o, Rule) else _desc(j, o) if hasattr(o, 'kind')
                       else f'mark {j} ({o!r})' for j, o in ((a, c.marks[a]), (0, c.marks[0])))
        raise ValueError(f'{late} cannot share a chart with {early}: a pie is drawn alone')
    _check_css(i, m)
    pre, n = _desc(i, m), len(m.xs)
    if n != len(m.ys):
        raise ValueError(f'{pre}: {n} x values but {len(m.ys)} y values')
    if m.slots is not None and len(m.slots) != n:
        raise ValueError(f'{pre}: {len(m.slots)} slots but {n} x values')
    hole = finite(m.hole)
    if isinstance(m.hole, bool) or hole is None or not 0 <= hole <= MAX_HOLE:
        raise ValueError(f'{pre}: hole {m.hole!r} is outside 0 to {MAX_HOLE}')
    cats = [wire_text(x or '') for x in m.xs]
    for j, x in enumerate(cats):
        if x in cats[:j]:
            raise ValueError(f'{pre}: category {x!r} appears more than once')
    other = wire_text(m.other)
    if other and n and other not in cats:
        raise ValueError(f'{pre}: other {other!r} is not a category')
    if n > MAX_SLICES:
        raise ValueError(f'{pre}: {n} slices; at most {MAX_SLICES}, other included, can be told apart around a ring '
                         '(sum the smallest into other with fold)')
    if m.no_labels and n > MAX_UNLABELLED:
        raise ValueError(f'{pre}: no_labels needs at most {MAX_UNLABELLED} slices, other included; {n} would be told '
                         'apart by colour alone')
    W, H = finite(c.width), finite(c.height)
    if W is None or H is None or min(W, H) < MIN_SIZE:
        raise ValueError(f'{c.width} x {c.height} is too small to draw a pie')
    if not m.no_labels and H < labels_height(n):
        raise ValueError(f'{pre}: height {c.height} is too small for {n} slice labels; at least {labels_height(n)}')

    order = [j for j, x in enumerate(cats) if not other or x != other]
    if len(order) < n:
        order.append(cats.index(other))
    slots = [0] * n
    for g, j in enumerate(order):
        slots[g] = m.slots[j] if m.slots is not None else 0
        if isinstance(slots[g], bool) or not isinstance(slots[g], int) or not 0 <= slots[g] <= MAX_SERIES:
            raise ValueError(f'{pre}: slots[{j}] {slots[g]!r} is outside 1 to {MAX_SERIES} (0 picks one)')
    if (two := fill_slots(slots)) is not None:
        raise ValueError(f'{pre}: categories {cats[order[two[0]]]!r} and {cats[order[two[1]]]!r} are both pinned to '
                         f'slot {slots[two[0]]}')

    css = author_classes(m.css)
    sizes = [_size(m.ys[j]) for j in order]
    total = 0.0
    for v in sizes:
        total += v or 0.0  # finite: at most six values up to 1e300
    p = PiePlan(c, m, wire_text(m.name or ''), [], total)
    upto = 0.0
    for g, (j, slot, v) in enumerate(zip(order, slots, sizes)):
        neutral = 'hp-neutral' if other and cats[j] == other else ''
        s = Slice(cats[j] or f'Series {g + 1}', cats[j], slot, ' '.join(filter(None, (neutral, css))),
                  None if v is None else size_text(p, v), missing=v is None)
        s.start = s.end = upto / total if total > 0 else 0.0
        if v is not None and total > 0:
            upto += v
            s.end = upto / total  # exactly 1 after the last: the same sum
            s.share = share_text(v / total)
        p.slices.append(s)
    for s, k in zip(p.slices, keys(s.k or f'#{g}' for g, s in enumerate(p.slices))):
        s.key = k
    for s, k in zip(p.slices, keys(s.k for s in p.slices)):
        s.row_key = k
    return p


def size_text(p: PiePlan, v: float) -> Optional[str]:
    """A size, or the total, as values and the description show it: through
    Pie.format or the value form, then the chart's unit. None when the
    format gives no text, or the dash: a part without a value is left out,
    never written as a dash (spec §3.5)."""
    s = p.mark.format(v) if p.mark.format else value_form(v)
    return None if s in ('', DASH) else s + p.c.unit


def value_parts(s: Slice) -> list[tuple[str, Optional[str]]]:
    """A slice's value in parts (spec §3.5): its size, then its share."""
    return [('', s.size), ('Share', s.share)]


# ---- Layout -------------------------------------------------------------------

def labels_height(n: int) -> float:
    """The height that n labels need when all stand in one column. It counts
    on the slices alone, never on their sizes, so no data can make a chart
    fail."""
    return n * (FONT_SIZE + 2)


def legend_rows(p: PiePlan) -> None:
    """Place the legend, one item per slice, on as many rows as they need,
    and set p.top below it. As in Go, one that would take more than half the
    chart, or the room the labels need, cuts its names to 60 px and failing
    that is left out: the labels name the slices too."""
    W, H = p.c.width, p.c.height
    if len(p.slices) < 2:
        return
    budget = H - max(H / 2, 0 if p.mark.no_labels else labels_height(len(p.slices)))
    widest = max(40, min(200, W - 24))
    for room in (widest, min(widest, 60)):
        items, x, row = [], 0.0, 0
        for s in p.slices:
            text = truncate(s.name, FONT_SIZE, room)
            w = LEGEND_KEY + width(text, FONT_SIZE)
            if x > 0 and x + w > W:
                x, row = 0.0, row + 1
            items.append((s, text, x, (row + 0.5) * LEGEND_ROW))
            x += w + LEGEND_GAP
        if (row + 1) * LEGEND_ROW <= budget:
            p.legend, p.top = items, (row + 1) * LEGEND_ROW
            return


def turn(t: float) -> tuple[float, float]:
    """The unit vector at t turns clockwise from 12 o'clock, y down. Quarter
    turns are exact, so a half or a quarter pie has clean edges."""
    if (t * 4).is_integer():
        return ((0.0, -1.0), (1.0, 0.0), (0.0, 1.0), (-1.0, 0.0))[int(t * 4) % 4]
    a = 2 * math.pi * t
    return math.sin(a), -math.cos(a)


def layout(p: PiePlan) -> None:
    """Fit the pie between its labels, and set each slice's sector and
    anchor. The radius depends on the chart's size and the categories' names,
    never on the sizes, so a live pie keeps its place as they change."""
    W, H, f = p.c.width, p.c.height, FONT_SIZE
    p.cx, p.cy = _round_half_up(W / 2), _round_half_up((p.top + H) / 2)
    r = (H - p.top) / 2 - SLICE_REACH
    if p.mark.no_labels or not p.slices:
        r = min(r, W / 2 - SLICE_REACH)
    else:
        r -= f  # half a label above the rim, and room to breathe
        # The pie makes room for names only down to two fifths of the
        # width. (A name then has what its place leaves it: label_text.)
        label = min(MAX_LABEL, max(W / 2 - COLUMN_REACH - min(r, W / 5), 40))
        share = width(' >99.9%', f)  # the widest a share can be
        widest = max(share + width(truncate(s.name, f, max(label - share, 0)), f) for s in p.slices)
        r = min(r, W / 2 - COLUMN_REACH - widest)
    p.ro = float(max(math.floor(r), 4))
    p.ri = coord(p.ro * finite(p.mark.hole))
    for s in p.slices:
        mid = (s.start + s.end) / 2
        s.d = sector(p, s.start, s.end)
        # One without a sector is anchored off every slice, so that the
        # pointer can reach its row (spec §3.5.1).
        s.at = p.point(mid, (p.ro + p.ri) / 2 if s.d else p.ro + SLICE_REACH)


def _arc(r: float, large: bool, clockwise: bool, x: float, y: float) -> str:
    return f'A{num(r)},{num(r)},0,{int(large)},{int(clockwise)},{num(x)},{num(y)}'


def _circle(p: PiePlan, r: float, clockwise: bool) -> str:
    """A whole circle, as two halves: an arc that ends where it starts is
    not drawn."""
    top, bottom = p.cy - r, p.cy + r
    return (f'M{num(p.cx)},{num(top)}{_arc(r, False, clockwise, p.cx, bottom)}'
            f'{_arc(r, False, clockwise, p.cx, top)}Z')


def sector(p: PiePlan, a: float, b: float) -> str:
    """The path of the slice from a to b turns, '' when it is too thin to
    draw: its ends, as written, coincide. A donut's hole is cut the other way
    round."""
    (x0, y0), (x1, y1) = p.point(a, p.ro), p.point(b, p.ro)
    hole = _circle(p, p.ri, False) if p.ri > 0 else ''
    if (x0, y0) == (x1, y1):
        return _circle(p, p.ro, True) + hole if b - a >= 0.5 else ''
    large = b - a > 0.5
    rim = _arc(p.ro, large, True, x1, y1)
    if p.ri == 0:
        return f'M{num(p.cx)},{num(p.cy)}L{num(x0)},{num(y0)}{rim}Z'
    (x2, y2), (x3, y3) = p.point(b, p.ri), p.point(a, p.ri)
    if large and (x2, y2) == (x3, y3):
        # All but a sliver, whose ends coincide on the hole's smaller circle
        # though not on the rim.
        return f'M{num(x0)},{num(y0)}{rim}Z{hole}'
    return f'M{num(x0)},{num(y0)}{rim}L{num(x2)},{num(y2)}{_arc(p.ri, large, False, x3, y3)}Z'


def label_text(p: PiePlan, s: Slice, x: float, side: int) -> str:
    """A slice's label from x to the right (side 1) or to the left (-1): its
    name, cut only where the label would leave the chart or pass MAX_LABEL,
    and its share."""
    share = ' ' + s.share
    # (Half a unit more: the pie's centre is rounded to a whole one.)
    room = min((p.c.width - x if side > 0 else x) + 0.5, MAX_LABEL) - width(share, FONT_SIZE)
    return truncate(s.name, FONT_SIZE, max(room, 0)) + share


def label_box(l: Label, pad: float = 0.0) -> tuple[float, float, float, float]:
    """The box a label's text covers, as (left, top, right, bottom), pad px
    more above and below."""
    w, h = width(l.text, FONT_SIZE), FONT_SIZE / 2 + pad
    return (l.x if l.side > 0 else l.x - w, l.y - h, l.x + w if l.side > 0 else l.x, l.y + h)


def _overlap(a: tuple, b: tuple) -> bool:
    return a[0] < b[2] and b[0] < a[2] and a[1] < b[3] and b[1] < a[3]


def place_labels(p: PiePlan) -> list[Label]:
    """The label of every slice that has a share: around the pie, each at its
    slice's middle, or, when any two would touch, all in a column on each
    side. None is ever dropped."""
    if p.mark.no_labels:
        return []
    out: list[Label] = []
    for s in p.slices:
        if s.share is not None:
            mid = (s.start + s.end) / 2
            l = Label(s, mid, *p.point(mid, p.ro + SLICE_REACH), side=-1 if mid > 0.5 else 1)
            l.text = label_text(p, s, l.x, l.side)
            out.append(l)
    boxes = [label_box(l, 1) for l in out]
    if not any(_overlap(a, b) for i, a in enumerate(boxes) for b in boxes[:i]):
        return out
    step = FONT_SIZE + 2
    for side in (1, -1):
        column = sorted((l for l in out if l.side == side), key=lambda l: l.y)
        # Down, each clear of the one above, then up from the bottom: the
        # column fits, as build checked.
        lo, hi = p.top + step / 2, p.c.height - step / 2
        for l in column:
            l.y = max(l.y, lo)
            lo = l.y + step
        for l in reversed(column):
            l.y = coord(min(l.y, hi))
            hi = l.y - step
        for l in column:
            l.x = p.cx + side * (p.ro + COLUMN_REACH)
            l.text = label_text(p, l.slice, l.x, side)
            x, y = p.point(l.mid, p.ro + 2)
            l.leader = f'M{num(x)},{num(y)}L{num(l.x - side * LEADER_GAP)},{num(l.y)}'
    return out


# ---- What it says ---------------------------------------------------------------

def tips_el(p: PiePlan) -> dict:
    """The metadata of mode el: one anchor and one row per slice, those
    without a target too."""
    return {'mode': 'el', 'pts': [[coord(v) for v in s.at] for s in p.slices],
            'rows': [{'t': s.name, 'k': s.k, 'v': [[s.slot, p.name, join_parts(value_parts(s))]]} for s in p.slices]}


def _cell(v: Optional[str]) -> str:
    return MISSING_CELL if v is None else f'<td>{xml_text(v)}</td>'


def table_el(p: PiePlan) -> str:
    """One row per slice, in the metadata's order, with its value's parts in
    a column each (§3.8), and the total in a <tfoot>."""
    c = p.c
    head = (f'<th scope="col">{xml_text(c.x_label or "Category")}</th>'
            f'<th scope="col" data-hp-part="">{xml_text(p.name or "Value")}</th>'
            '<th scope="col" data-hp-part="Share">Share</th>')
    body = [f'<tr id="{c.id}-r-{s.row_key}"><th scope="row">{xml_text(s.name)}</th>'
            + ''.join(_cell(v) for _, v in value_parts(s)) + '</tr>'
            for s in p.slices]
    foot = f'<tr><th scope="row">Total</th>{_cell(size_text(p, p.total))}<td>100%</td></tr>' if p.total > 0 else ''
    return _table(c, [head], body, foot)


def describe(p: PiePlan) -> str:
    """The chart's <desc>, as Go writes it: "Donut chart of Visits with 2
    slices: Search 75% (30), Direct 25% (10). Total 40."."""
    out = ('Donut' if finite(p.mark.hole) > 0 else 'Pie') + ' chart'
    if p.name:
        out += f' of {p.name}'
    if p.slices:
        out += f' with {_plural(len(p.slices), "slice")}: ' + ', '.join(
            ' '.join(filter(None, (s.name, s.share, s.size and s.share and f'({s.size})'))) for s in p.slices)
    if not p.total > 0:
        return out + '. No data.'
    out += '.' + (f' Total {total}.' if (total := size_text(p, p.total)) else '')
    bad = sum(s.missing for s in p.slices)
    return out + (f' {_plural(bad, "slice")} with no data.' if bad else '')


def _svg(p: PiePlan) -> str:
    """The markup, in the order of spec §3.3: the legend, the empty pie's
    rims in g.hp-grid, the slices, their labels and the metadata. Never
    hp-anim, whatever the chart asks: a transition would pull the arcs off
    the circle (§6.8.4)."""
    i = p.c.id
    out = _svg_head(p.c, p.box, CLIP_PAD, '', describe(p), animate=False)
    if p.legend:
        out.append('<g class="hp-legend" aria-hidden="true">')
        for s, text, x, y in p.legend:
            whole = f'<title>{xml_text(s.name)}</title>' if text != s.name else ''
            cls = f'hp-key hp-s{s.slot} {s.css}'.rstrip()
            out.append(f'<g class="hp-legend-item">{whole}<rect class="{cls}" x="{num(x)}" y="{num(y - 5)}" width="10" '
                       f'height="10" rx="2" fill="currentColor"/><text class="hp-legend-label" x="{num(x + LEGEND_KEY)}" '
                       f'y="{num(y)}" dy="0.32em" fill="currentColor" fill-opacity="0.7">{xml_text(text)}</text></g>')
        out.append('</g>')

    out.append('<g class="hp-grid" aria-hidden="true" stroke="currentColor" stroke-opacity="0.12">')
    if not p.total > 0:
        out += [f'<circle cx="{num(p.cx)}" cy="{num(p.cy)}" r="{num(r)}" fill="none"/>' for r in (p.ro, p.ri) if r > 0]
    out.append(f'</g><g class="hp-marks" clip-path="url(#{i}-clip)">')
    for n, (s, row) in enumerate(zip(p.slices, tips_el(p)['rows'])):
        out.append(f'<g id="{i}-s-{s.key}" class="{f"hp-series hp-s{s.slot} {s.css}".rstrip()}" '
                   f'data-hp-series="{xml_attr(s.name)}">')
        if s.d:  # its native title is what the client announces (§3.7)
            out.append(f'<path id="{i}-e-{s.row_key}" class="hp-slice" data-hp-i="{n}" d="{s.d}" fill="currentColor" '
                       f'stroke="#fff" stroke-width="2"><title>{xml_text(reading(row))}</title></path>')
        out.append('</g>')

    # The labels let the pointer through to the slices under them (§3.3).
    out.append('</g><g class="hp-labels" pointer-events="none" aria-hidden="true">')
    labels = place_labels(p)
    out += [f'<path class="hp-leader" d="{l.leader}" fill="none" stroke="currentColor" stroke-opacity="0.4"/>'
            for l in labels if l.leader]
    out += [f'<text class="hp-label hp-slice-label" x="{num(l.x)}" y="{num(l.y)}" dy="0.32em" '
            f'text-anchor="{"start" if l.side > 0 else "end"}" fill="currentColor" fill-opacity="0.7">'
            f'{xml_text(l.text)}</text>' for l in labels]
    if not p.total > 0:
        out.append(f'<text class="hp-label hp-empty" x="{num(p.cx)}" y="{num(p.cy)}" dy="0.32em" text-anchor="middle" '
                   'fill="currentColor" fill-opacity="0.7">No data</text>')
    out.append(f'</g><g class="hp-hover" aria-hidden="true"><metadata class="hp-tips">{tips_json(tips_el(p))}'
               '</metadata></g></svg>')
    return ''.join(out)
