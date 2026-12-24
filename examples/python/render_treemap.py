"""render_treemap.py: draw treemaps, each part of a whole as a rectangle
whose area is its share of the total, as Go's plot/treemap.go.

render.render() hands a chart with a Treemap to render() here. Like a pie
(render_el.py) it is an element chart, read in hover mode el (spec
§3.5.1): each tile is a target, path#{chart}-e-{rowKey}.hp-tile[data-hp-i].

One Treemap is a flat treemap. Several make a grouped one, in two levels:
each mark is a group and its items are the leaves. There two groups may
each have a leaf of the same name, so a row's key has two parts, k the leaf
and ky the group (spec §3.5, §4.1), and a select sends the group as hp-y
(server.py, selected).

1. build: the marks' checks, the groups' slots and what each leaf says;
2. layout: squarify divides the plot among the groups, then each group's
   box among its leaves;
3. render: the tiles, the labels that fit, the metadata and the table.

Text is measured as Go measures it (textwidth.py), so a treemap is drawn
where Go draws it, and written as Go writes it.
"""

from __future__ import annotations

import math
from dataclasses import dataclass, field
from typing import Optional, Sequence

from hp_wire import join_parts, reading, wire_text, xml_text
from render import MAX_SERIES, Chart, Treemap, _check_id, _desc, _plural, _table, author_classes, coord, keys
from render_el import (FONT_SIZE, Box, LegendItem, _overlap, cell, check_mark, check_size, check_slot, fill_slots,
                       group_tag, legend_items, px, r2, share_error, share_text, size_text, size_value, svg_el)
from render_frame import hold_box
from textwidth import truncate, width

MAX_LEAVES = 500  # in one chart: past it, tiles are slivers and the markup is large
MIN_TILE = 4  # the least width and height of a tile that is drawn
PAD_X, PAD_Y = 6, 5  # between a tile's sides and top and its label
MIN_LETTERS = 3  # the fewest letters a cut label keeps before its ellipsis
BOLD = 1.1  # how much wider a group's name, semibold, is than textwidth.py measures
TIE = 1e-9  # how much worse a row's worst aspect ratio may get and still be a tie, which keeps the row open


@dataclass
class Leaf:
    """One item: a tile, a metadata row and a table row."""
    name: str  # the category, or "Item N" for one without a name
    k: str  # the category
    v: Optional[float]  # its size, None for a missing one
    size: Optional[str] = None  # the size as rows and the table write it
    share: Optional[str] = None  # of the total
    of_group: Optional[str] = None  # and of its group, when there are several
    key: str = ''  # its target's and its table row's (§4.1)
    box: Box = (0.0, 0.0, 0.0, 0.0)

    @property
    def at(self) -> tuple[float, float]:
        """Its anchor, the middle of its box, drawn or not."""
        x0, y0, x1, y1 = self.box
        return r2((x0 + x1) / 2), r2((y0 + y1) / 2)


@dataclass
class Group:
    """One mark: a series group and its leaves."""
    name: str
    slot: int
    css: str
    leaves: list[Leaf]
    total: float
    key: str = ''
    box: Box = (0.0, 0.0, 0.0, 0.0)


@dataclass
class TreePlan:
    c: Chart
    mark: Treemap  # the first, for its format
    name: str  # what the sizes are called, '' for nothing
    groups: list[Group]
    total: float
    legend: list[LegendItem] = field(default_factory=list)
    box: Box = (0.0, 0.0, 0.0, 0.0)  # the plot

    @property
    def grouped(self) -> bool:
        return len(self.groups) > 1

    def parts(self, l: Leaf) -> list[tuple[str, Optional[str]]]:
        """A leaf's value in parts (spec §3.5)."""
        out = [('', l.size), ('Share', l.share)]
        return [*out, ('Of group', l.of_group)] if self.grouped else out

    def rows(self) -> list[dict]:
        """The metadata's rows, group by group."""
        return [{'t': f'{g.name}, {l.name}' if self.grouped else l.name, 'k': l.k,
                 **({'ky': g.name} if self.grouped else {}),
                 'v': [[g.slot, self.name, join_parts(self.parts(l))]]} for g in self.groups for l in g.leaves]


# ---- The parts -------------------------------------------------------------------

def build(c: Chart) -> TreePlan:
    """Check the chart's marks, all treemaps, and turn them into groups of
    leaves. Sizes never raise; what the caller wrote does, as in Go."""
    marks = c.marks
    first = next(i for i, m in enumerate(marks) if isinstance(m, Treemap))
    for i, m in enumerate(marks):
        if not isinstance(m, Treemap):
            raise share_error(c, max(i, first), min(i, first), 'a treemap shares one only with other treemaps')
    if len(marks) > MAX_SERIES:
        raise ValueError(f'{len(marks)} series; at most {MAX_SERIES} can be told apart by colour')
    grouped, owner, slots, groups = len(marks) > 1, {}, [], []
    for i, m in enumerate(marks):
        cats, name = check_mark(i, m), wire_text(m.name or '')
        if grouped and not name:
            raise ValueError(f'{_desc(i, m)}: a chart with several treemaps needs a name on each')
        if owner.setdefault(name, i) != i:
            raise ValueError(f'{_desc(i, m)}: {_desc(owner[name], marks[owner[name]])} has the same name; each group '
                             'needs its own')
        slots.append(check_slot(i, m))
        if m.format != marks[0].format:
            # One total is written for them all, as Go has one Y.Format.
            raise ValueError(f'{_desc(i, m)}: the treemaps of a chart need the same format')
        leaves = [Leaf(x or f'Item {j + 1}', x, size_value(v)) for j, (x, v) in enumerate(zip(cats, m.ys))]
        groups.append(Group(name or 'Series 1', 0, author_classes(m.css), leaves, _total(l.v for l in leaves)))
    if (n := sum(len(g.leaves) for g in groups)) > MAX_LEAVES:
        raise ValueError(f'a treemap of {n} leaves; at most {MAX_LEAVES} can be drawn, so sum the smallest into one')
    if (two := fill_slots(slots)) is not None:
        a, b = (_desc(i, marks[i]) for i in two)
        raise ValueError(f'{a} and {b} are both pinned to slot {slots[two[0]]}')

    p = TreePlan(c, marks[0], wire_text(c.y_label) or ('' if grouped else wire_text(marks[0].name or '')), groups,
                 _total(g.total for g in groups))
    for g, slot, key in zip(groups, slots, keys(wire_text(m.name or '') or '#0' for m in marks)):
        g.slot, g.key = slot, key
        for l in g.leaves:
            if l.v is not None:
                l.size = size_text(c, p.mark, l.v)
                l.share = share_text(l.v / p.total) if p.total > 0 else None
                l.of_group = share_text(l.v / g.total) if g.total > 0 else None
    every = [l for g in groups for l in g.leaves]
    for l, key in zip(every, keys(f'{l.k}\x1f{g.name}' if grouped else l.k for g in groups for l in g.leaves)):
        l.key = key
    return p


def _total(sizes) -> float:
    """The sizes' sum, added in order as Go adds them (sum() compensates
    for rounding from Python 3.12 on)."""
    total = 0.0
    for v in sizes:
        total += v or 0.0
    return total


# ---- Layout ----------------------------------------------------------------------

def layout(p: TreePlan) -> None:
    """Place the legend above the plot, and divide the plot among the
    groups, then each group's box among its leaves."""
    W, H = check_size(p.c, 'treemap')
    top = 0.0
    if p.grouped:
        p.legend, top = legend_items([LegendItem(g.name, g.slot, g.css) for g in p.groups], W, H / 2)
    p.box = _round(hold_box(p.c, (0.0, top, W, H)))
    boxes = [p.box]
    if p.grouped:
        boxes = squarify([g.total / p.total if p.total > 0 else 0.0 for g in p.groups], p.box)
    for g, box in zip(p.groups, boxes):
        tiles = squarify([l.v / g.total if g.total > 0 and l.v is not None else 0.0 for l in g.leaves], box)
        g.box = _round(box)
        for l, tile in zip(g.leaves, tiles):
            l.box = _round(tile)


def _round(b: Box) -> Box:
    """A box with its edges as they are written. Boxes that share an edge
    share it still."""
    return r2(b[0]), r2(b[1]), r2(b[2]), r2(b[3])


def is_drawn(b: Box) -> bool:
    """Whether a tile is large enough to draw: a smaller one could not be
    seen between its separators, nor pointed at."""
    return b[2] - b[0] >= MIN_TILE and b[3] - b[1] >= MIN_TILE


def box_path(b: Box) -> str:
    """A box's outline, by the same commands for every box, so that CSS can
    interpolate it."""
    return f'M{px(b[0])},{px(b[1])}H{px(b[2])}V{px(b[3])}H{px(b[0])}Z'


def squarify(sizes: Sequence[float], r: Box) -> list[Box]:
    """Divide r among sizes, each finite and 0 or more, in their order, with
    the squarified layout of Bruls, Huizing and van Wijk: rows run along the
    shorter side of what is left (down its left, when it is square), each
    taking sizes while its worst aspect ratio does not get worse. A size of
    0 joins the open row with an empty box and never closes it. When every
    size is 0, every box is r's centre. Boxes that touch share an edge's
    exact value."""
    x0, y0, x1, y1 = r
    n, rest = len(sizes), [0.0] * (len(sizes) + 1)  # rest[i] is the sum of sizes[i:]
    for i in range(n - 1, -1, -1):
        rest[i] = rest[i + 1] + sizes[i]
    if rest[0] == 0:
        cx, cy = (x0 + x1) / 2, (y0 + y1) / 2
        return [(cx, cy, cx, cy)] * n
    out: list[Box] = []
    i = 0
    while i < n:
        w, h = x1 - x0, y1 - y0
        down = w >= h  # the row is a column at the left
        short, long = (h, w) if down else (w, h)
        # Take sizes[i:j], of sum total, whose last size above 0 is last.
        j = last = i
        total, least, most, worst = 0.0, math.inf, 0.0, math.inf
        while j < n:
            if v := sizes[j]:
                s, lo, hi = total + v, min(least, v), max(most, v)
                ratio = _worst(short, long * s / rest[i], s, lo, hi)
                if total > 0 and ratio > worst and ratio > worst * (1 + TIE):
                    break
                total, least, most, worst, last = s, lo, hi, ratio, j
            j += 1
        # The row runs from start to end, and from r's near edge to far,
        # which for the last row is r's own.
        near, limit, start, end = (x0, x1, y0, y1) if down else (y0, y1, x0, x1)
        far = min(near + long * total / rest[i], limit) if rest[last + 1] > 0 else limit
        at, done = start, 0.0
        for k in range(i, j):
            done += sizes[k]
            to = end if k >= last else min(start + short * done / total, end)
            out.append((x0, at, far, to) if down else (at, y0, to, far))
            at = to
        if down:
            x0 = far
        else:
            y0 = far
        i = j
    return out


def _worst(short: float, thick: float, s: float, lo: float, hi: float) -> float:
    """The worst aspect ratio in a row of sizes that sum to s, the least lo
    and the largest hi, on a side of short px and thick px across. Infinite
    where a side is 0, on which Go divides and Python raises."""
    if not (thick > 0 and (least := short * lo / s) > 0):
        return math.inf
    ratio = max(short * hi / s / thick, thick / least)
    return ratio if ratio < math.inf else math.inf


# ---- What it says ----------------------------------------------------------------

def fit_text(s: str, size: float, room: float) -> str:
    """s, cut to fit in room px where it must be, or '' when fewer than
    MIN_LETTERS letters would be left before the ellipsis."""
    t = truncate(s, size, room)
    return '' if t != s and len(t) <= MIN_LETTERS else t


def labels(p: TreePlan) -> list[str]:
    """Each group's name at its top left, over its first tiles, and each
    tile's at its own, under the group's where the two would meet; none
    where it does not fit. They have the text's full ink: the secondary ink
    of other labels is too faint on a tile."""
    f, out = FONT_SIZE, []

    def text(cls: str, s: str, x: float, y: float, bold: str = '') -> None:
        out.append(f'<text class="hp-label {cls}" x="{px(x)}" y="{px(y)}" dy="0.32em"{bold} fill="currentColor">'
                   f'{xml_text(s)}</text>')
    for g in p.groups:
        x0, y0, x1, y1 = g.box
        head = (0.0, 0.0, 0.0, 0.0)
        if p.grouped and y1 - y0 >= f + 2 * PAD_Y and (s := fit_text(g.name, f * BOLD, x1 - x0 - 2 * PAD_X)):
            x, y = x0 + PAD_X, y0 + PAD_Y
            head = x, y, x + width(s, f * BOLD) + PAD_X, y + f + 2
            text('hp-group-label', s, x, y + f / 2, ' font-weight="600"')
        for l in g.leaves:
            x0, y0, x1, y1 = l.box
            if not is_drawn(l.box) or not (s := fit_text(l.name, f, x1 - x0 - 2 * PAD_X)):
                continue
            x, y = x0 + PAD_X, y0 + PAD_Y
            if _overlap((x, y, x + width(s, f), y + f), head):
                y = head[3]
            if y + f + PAD_Y <= y1:
                text('hp-tile-label', s, x, y + f / 2)
    return out


def describe(p: TreePlan) -> str:
    """The chart's <desc>, as Go writes it: "Treemap of Spend: 5 items in 2
    groups: Cloud 75%, People 25%. Total 1,000K."."""
    leaves = [l for g in p.groups for l in g.leaves]
    out = 'Treemap'
    if leaves:
        out += (f' of {p.name}' if p.name else '') + f': {_plural(len(leaves), "item")}'
    if p.grouped:
        out += f' in {_plural(len(p.groups), "group")}: ' + ', '.join(
            g.name + (f' {share_text(g.total / p.total)}' if p.total > 0 else '') for g in p.groups)
    elif p.total > 0:
        largest = max((l for l in leaves if l.v is not None), key=lambda l: l.v)  # the first of equal ones
        out += f', the largest {largest.name} with {largest.share}'
    out += '.'
    if not p.total > 0:
        return out + ' No data.'
    if (total := size_text(p.c, p.mark, p.total)) is not None:
        out += f' Total {total}.'
    if small := sum(l.v is not None and not is_drawn(l.box) for l in leaves):
        out += f' {_plural(small, "item")} {"is" if small == 1 else "are"} too small to draw; the table lists every item.'
    if bad := sum(l.v is None for l in leaves):
        out += f' {_plural(bad, "item")} with no data.'
    return out


def table(p: TreePlan) -> str:
    """One row per leaf, in the metadata's order, headed by its group's name
    and its own (§3.8), with its value's parts in a column each and the
    total in a <tfoot>."""
    c, heads = p.c, ['Group'] if p.grouped else []
    head = ''.join(f'<th scope="col">{xml_text(h)}</th>' for h in (*heads, c.x_label or 'Item'))
    head += f'<th scope="col" data-hp-part="">{xml_text(p.name or "Value")}</th>'
    head += ''.join(f'<th scope="col" data-hp-part="{part}">{part}</th>' for part in ('Share', 'Of group')[:1 + p.grouped])
    body = []
    for g in p.groups:
        group = f'<th scope="row">{xml_text(g.name)}</th>' if p.grouped else ''
        body += [f'<tr id="{c.id}-r-{l.key}">{group}<th scope="row">{xml_text(l.name)}</th>'
                 f'{"".join(cell(v) for _, v in p.parts(l))}</tr>' for l in g.leaves]
    span, last = (' colspan="2"', '<td></td>') if p.grouped else ('', '')
    foot = (f'<tr><th scope="row"{span}>Total</th>{cell(size_text(c, p.mark, p.total))}<td>100%</td>{last}</tr>'
            if p.total > 0 else '')
    return _table(c, [head], body, foot)


# ---- The markup ------------------------------------------------------------------

def render(c: Chart) -> tuple[str, str]:
    """One frame of chart c, whose first element mark is a Treemap: (svg,
    table)."""
    _check_id(c)
    p = build(c)
    layout(p)
    rows, marks, n, empty = p.rows(), [], 0, not p.total > 0
    for g in p.groups:
        marks.append(group_tag(c, g.key, g.slot, g.css, g.name))
        for l in g.leaves:
            if is_drawn(l.box) and not empty:
                marks.append(f'<path id="{c.id}-e-{l.key}" class="hp-tile" data-hp-i="{n}" d="{box_path(l.box)}" '
                             'fill="currentColor" fill-opacity="0.3" stroke="#fff" stroke-width="1">'
                             f'<title>{xml_text(reading(rows[n]))}</title></path>')
            n += 1
        if p.grouped and is_drawn(g.box):  # a wider gap between groups than between leaves
            marks.append(f'<path class="hp-group" d="{box_path(g.box)}" fill="none" stroke="#fff" stroke-width="3" '
                         'pointer-events="none"/>')
        marks.append('</g>')
    tips = {'mode': 'el', 'pts': [[coord(v) for v in l.at] for g in p.groups for l in g.leaves], 'rows': rows}
    left, top, right, bottom = p.box
    svg = svg_el(c, p.box, describe(p), c.animate, tips, marks, legend=p.legend,
                 grid=[f'<path d="{box_path(p.box)}" fill="none"/>'] if empty else [],
                 labels=[] if empty else labels(p),
                 empty=((left + right) / 2, (top + bottom) / 2) if empty else None)
    return svg, table(p)
