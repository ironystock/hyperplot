"""render_frame.py: what a chart can be told of its frame, so that several
line up: the categories of its x axis (Chart.categories) and the least
margins around its plot (Chart.min_margins), as Go's plot/categories.go and
plot/margins.go.

render_align.align sets both for the charts of a figure; a caller can set
them too. The charts with axes (render.prepare, render._layout and
render_rows.layout) and the element charts all come here for them.
"""

from __future__ import annotations

import math
from dataclasses import replace
from typing import Optional, Sequence

from hp_wire import wire_text
from render import _KIND_VALUES, Chart, Mark, Margins, _desc, _show, _x_kind, finite

MAX_MARGIN = 16383  # as in Go: two of them and a plot fit in the largest chart

Box = tuple[float, float, float, float]  # left, top, right, bottom


# ---- The categories -------------------------------------------------------------

def cat_list(c: Chart) -> Optional[list[str]]:
    """c.categories as the client sees them, None when it is not set."""
    if c.categories is None or len(c.categories) == 0:
        return None
    if c.x_log:
        raise ValueError('categories cannot be combined with x_log')
    if isinstance(c.categories, str):
        raise ValueError(f'categories {c.categories!r} is a string, not a list of them')
    out: dict[str, None] = {}
    for i, v in enumerate(c.categories):
        if not isinstance(v, str):
            raise ValueError(f'categories[{i}] {v!r} is not a string')
        if (v := wire_text(v)) in out:
            raise ValueError(f'categories lists {v!r} more than once')
        out[v] = None
    return list(out)


def check_kinds(marks: Sequence[Mark]) -> None:
    """That a chart with categories draws only marks over categories."""
    for i, m in enumerate(marks):
        k = 'linear' if m.kind in ('bins', 'cells') else _x_kind(i, m)
        if k not in (None, 'band'):
            raise ValueError(f'categories needs categories for x, but {_desc(i, m)} has {_KIND_VALUES[k]}')


def in_order(what: str, cats: Sequence[str], listed: Sequence[str]) -> None:
    """Refuse a list without every one of cats in their order, for a mark
    whose values follow from the ones before them; what names it."""
    at = {k: i for i, k in enumerate(listed)}
    for i, k in enumerate(cats):
        if k not in at:
            raise ValueError(f'{what}: categories leaves out {k!r}; list every step, since each follows from the one before')
        if i and at[k] < at[cats[i - 1]]:
            raise ValueError(f'{what}: categories lists {k!r} before {cats[i - 1]!r}; keep the order of the steps, since '
                             'each follows from the one before')


# The columns of a Mark that hold one entry per point.
_COLUMNS = ('ys', 'labels', 'size', 'symbols', 'base', 'totals', 'samples', 'stats', 'open', 'high', 'low', 'close', 'target')


def use_list(marks: Sequence[Mark], listed: Sequence[str]) -> list[Mark]:
    """The marks with their points in the categories listed, in the order of
    the axis, so that nothing after this sees another category. The marks
    given, and their columns, stay as they are. Dumbbells and diverging
    bars, which are read side by side by position, get one value per
    category, None for none; a waterfall must have all its steps listed,
    in their order."""
    at, out = {k: i for i, k in enumerate(listed)}, []
    for i, m in enumerate(marks):
        cats = [None if x is None else wire_text(x) for x in m.xs]
        if m.kind == 'waterfall':
            in_order(_desc(i, m), [k for k in cats if k is not None], listed)
            out.append(replace(m, xs=cats))
            continue
        if m.kind in ('dumbbell', 'diverging'):
            given = dict(zip(cats, m.ys))
            out.append(replace(m, xs=list(listed), ys=[given.get(k) for k in listed], labels=None, base=None, totals=None))
            continue
        places = [-1 if k is None else at.get(k, -1) for k in cats]
        keep = sorted((j for j, p in enumerate(places) if p >= 0), key=lambda j: places[j])  # stable
        if len(keep) == len(cats) and keep == sorted(keep):
            out.append(replace(m, xs=cats))
            continue
        picked = {f: [v[j] for j in keep] for f in _COLUMNS if (v := getattr(m, f, None)) is not None and len(v)}
        out.append(replace(m, xs=[cats[j] for j in keep], **picked))
    return out


# ---- The margins ----------------------------------------------------------------

def margins(c: Chart) -> Margins:
    """c.min_margins, each 0 to MAX_MARGIN, its sides held to what leaves a
    plot 1 px wide."""
    m = Margins(*c.min_margins)
    for side, v in m._asdict().items():
        if isinstance(v, bool) or finite(v) is None or not 0 <= v <= MAX_MARGIN:
            raise ValueError(f'min_margins.{side} {_show(v)} is out of range (0 to {MAX_MARGIN})')
    left, right = _hold_pair(m.left, m.right, c.width - 1)
    return m._replace(left=left, right=right)


def _hold_pair(a: float, b: float, room: float) -> tuple[float, float]:
    """a and b, shrunk in proportion until they take at most room."""
    if a + b <= room:
        return a, b
    k = max(room, 0) / (a + b)
    return a * k, b * k


def _up_down(c: Chart, m: Margins, auto: bool) -> tuple[float, float]:
    """The least margins above and below the plot, held to what leaves it 1
    px, or as they are in a chart whose height follows from them (auto)."""
    return (m.top, m.bottom) if auto else _hold_pair(m.top, m.bottom, c.height - 1)


def hold_box(c: Chart, box: Box, auto: bool = False) -> Box:
    """The plot box with its edges moved in to the least margins, where they
    lie outside them. It keeps 1 px each way."""
    if not any(c.min_margins):
        return box
    m, (left, top, right, bottom) = margins(c), box
    up, down = _up_down(c, m, auto)
    left, top = max(left, m.left), max(top, up)
    return left, top, max(min(right, c.width - m.right), left + 1), max(min(bottom, c.height - down), top + 1)


def hold_round(c: Chart, cx: float, top: float, r: float, ratio: float, least: float) -> tuple[float, float, float]:
    """A round plot, of radius r about cx with its top edge at top, held to
    the least margins: where it lies outside them, the largest that fits, no
    larger than it was and no smaller than least, in the middle of the room
    they leave. ratio is the height of its box over its width: 1 for a
    circle, half for the upper half of one."""
    if not any(c.min_margins):
        return cx, top, r
    m, W, H = margins(c), c.width, c.height
    up, down = _up_down(c, m, False)
    x0, x1, y0, y1 = m.left, W - m.right, up, H - down
    if cx - r >= x0 and cx + r <= x1 and top >= y0 and top + 2 * r * ratio <= y1:
        return cx, top, r
    r = max(min(r, (x1 - x0) / 2, (y1 - y0) / (2 * ratio)), least)
    high = 2 * r * ratio
    return max(r, min(W - r, (x0 + x1) / 2)), max(0, min(H - high, (y0 + y1 - high) / 2)), r


def grown(c: Chart, top: float, below: float = 0.0) -> tuple[float, float]:
    """Of a chart whose height follows from its rows: the space above its
    plot and below it, which its layout asks for, and as much as the least
    margins ask for besides."""
    if not any(c.min_margins):
        return top, below
    m = margins(c)
    return max(top, m.top), max(below, m.bottom)
