"""render_radar.py: draw radars (Radar), outlines over spokes, one per
category, as Go's plot/radar.go.

render.render() hands a chart with a Radar to render() here. Like a pie
(render_el.py) it is an element chart, read in hover mode el (spec §3.5.1):
the wedge around each spoke is a target, path#{chart}-e-{rowKey}.hp-hit
[data-hp-i], which is not painted and lies under every group, so that it
reads every series of its spoke and the outlines keep their clicks.

1. build: the marks' checks, their series over the spokes, and the values
   at the centre and the rim;
2. layout: the legend, the radius that leaves room for the spokes' names,
   the rings and the names around the rim;
3. render: the rings and the spokes, the wedges, each series' wash, outline
   and dots, the names and the rings' values, the metadata and the table.

The rings stand at Go's round numbers (nice and ticks), which are finer than
those of render.py's axes, and the names are measured as Go measures them
(textwidth.py), so a radar is drawn where Go draws it.
"""

from __future__ import annotations

import math
from dataclasses import dataclass, field
from typing import Optional, Sequence

from hp_wire import reading, xml_text
from render import (_SUPERSCRIPTS, COMPACT, DOT_RADIUS, MINUS, Chart, _check_id, _desc, _plural, _pow10, _round_half_up,
                    coord, finite, keys)
from render_el import (FONT_SIZE, Box, CatSeries, LegendItem, Ring, cat_rows, cat_series, cat_table, cat_title, check_size,
                       describe_values, group_tag, legend_items, px, sector, series_phrase, share_error, svg_el, turn,
                       value_text)
from render_frame import Round, hold_round
from render_rows import thin
from textwidth import truncate, width

MIN_SPOKES, MAX_SPOKES = 3, 12  # with fewer there is no outline; with more the names are too close
MAX_RADARS = 5  # the most outlines that can lie over each other
REACH = 8  # how far the wedges reach past the rim
NAME_GAP = 12  # from the rim to the spokes' names
MIN_NAMED = 24  # the least radius with names; a chart with less room draws none
RING_SPACE = 30  # about how far one ring is from the next


# ---- Round numbers ---------------------------------------------------------------

def _round(v: float) -> float:
    """v to a whole number, halves away from zero, as Go's math.Round."""
    return math.copysign(_round_half_up(abs(v)), v)


def tick_spec(start: float, stop: float, count: float) -> tuple[float, float, float]:
    """The first and the last tick as multiples of the step, and the step, a
    power of ten times 1, 2 or 5; -n stands for a step of 1/n, by which the
    ticks divide, so that 0.3 stays 0.3 (Go's scale.tickSpec)."""
    step = (stop - start) / max(0, count)
    power = math.floor(math.log10(step))
    err = step / _pow10(power)
    factor = 10 if err >= math.sqrt(50) else 5 if err >= math.sqrt(10) else 2 if err >= math.sqrt(2) else 1
    if power < 0:
        inc = _pow10(-power) / factor
        i1, i2 = _round(start * inc), _round(stop * inc)
        i1, i2, inc = i1 + (i1 / inc < start), i2 - (i2 / inc > stop), -inc
    else:
        inc = _pow10(power) * factor
        i1, i2 = _round(start / inc), _round(stop / inc)
        i1, i2 = i1 + (i1 * inc < start), i2 - (i2 * inc > stop)
    return tick_spec(start, stop, count * 2) if i2 < i1 and 0.5 <= count < 2 else (i1, i2, inc)


def nice(lo: float, hi: float, count: int) -> tuple[float, float]:
    """The domain widened to round numbers a step of count ticks apart."""
    start, stop, before = lo, hi, 0.0
    for _ in range(10):
        step = tick_spec(start, stop, count)[2]
        if step == before:
            break
        if step > 0:
            start, stop = math.floor(start / step) * step, math.ceil(stop / step) * step
        else:
            start, stop = math.ceil(start * step) / step, math.floor(stop * step) / step
        before = step
    start, stop = min(start, lo), max(stop, hi)
    return (start, stop) if None not in (finite(start), finite(stop)) and start != stop else (lo, hi)


def ticks(lo: float, hi: float, count: int) -> list[float]:
    """About count round numbers from lo to hi, none over a span too small to
    divide."""
    if (hi - lo) / count < 1e-300:
        return []
    i1, i2, inc = tick_spec(lo, hi, count)
    return [(i1 + i) / -inc if inc < 0 else (i1 + i) * inc for i in range(int(i2 - i1) + 1)]


def tick_texts(ts: Sequence[float]) -> list[str]:
    """The ticks' labels in one form (Go's TickFormat): with as few decimals
    as tell them apart, thousands grouped, from 10,000 with one suffix for
    all, and very large or small ones with one power of ten."""
    most = max(map(abs, ts), default=0.0)
    div, suffix = 1.0, ''
    if most >= 1e15 or 0 < most < 1e-4:
        e = math.floor(math.log10(most))
        div, suffix = _pow10(e), f'×10{str(e).translate(_SUPERSCRIPTS)}'
    elif most >= 1e4:
        div, suffix = next((d, u) for d, u in COMPACT if most >= d)
    vs = [t / div for t in ts]
    gap = min((abs(b - a) for a, b in zip(vs, vs[1:]) if a != b), default=math.inf)

    def exact(d: int, near: float) -> bool:
        return all(abs(float(f'{v:.{d}f}') - v) <= min(1e-9 * max(1, abs(v)), near) for v in vs)
    d = next((d for near in (1e-3 * gap, math.inf) for d in range(13) if exact(d, near)), 12)
    return ['0' if v == 0 else f'{v:,.{d}f}'.replace('-', MINUS) + suffix for v in vs]


# ---- The chart ---------------------------------------------------------------------

@dataclass
class Name:
    """A spoke's name as placed: x, and y the middle of its height."""
    text: str
    x: float
    y: float
    anchor: str
    box: Box


@dataclass
class RadarPlan(Ring):
    """A radar, laid out. ro is the reach of the wedges, past the rim."""
    c: Chart
    cats: list[str]
    series: list[CatSeries]
    lo: float  # the values at the centre and the rim
    hi: float
    legend: list[LegendItem] = field(default_factory=list)
    cx: float = 0.0
    cy: float = 0.0
    ro: float = 0.0
    ri: float = 0.0
    rim: float = 0.0
    round: Optional[Round] = None
    rings: list[tuple[float, str]] = field(default_factory=list)  # (radius, value)
    names: list[Name] = field(default_factory=list)

    @property
    def empty(self) -> bool:
        return all(v is None for s in self.series for v in s.ys)

    @property
    def box(self) -> Box:
        return self.cx - self.ro, self.cy - self.ro, self.cx + self.ro, self.cy + self.ro

    def turn_of(self, i: int) -> float:
        """The place of spoke i, in turns from 12 o'clock."""
        return i / len(self.cats)

    def radius(self, v: float) -> float:
        """How far from the centre v is drawn."""
        return self.rim * max(0, min(1, (v - self.lo) / (self.hi - self.lo)))

    def dot(self, s: CatSeries, i: int) -> tuple[float, float]:
        """Where series s has its dot on spoke i."""
        return self.point(self.turn_of(i), self.radius(s.ys[i]))


def build(c: Chart) -> RadarPlan:
    """Check the chart's marks, of which one is a Radar, and make them
    series over the spokes. Values never raise; what the caller wrote does,
    as in Go."""
    first = next(i for i, m in enumerate(c.marks) if getattr(m, 'kind', '') == 'radar')
    for i, m in enumerate(c.marks):
        if getattr(m, 'kind', '') != 'radar':
            raise share_error(c, max(i, first), min(i, first), 'a radar shares one only with other radars')
    if (n := len(c.marks)) > MAX_RADARS:
        raise ValueError(f'{_desc(MAX_RADARS, c.marks[MAX_RADARS])}: {n} radars; at most {MAX_RADARS} outlines can be told '
                         'apart, so use small multiples')
    if c.y_log:
        raise ValueError(f'{_desc(0, c.marks[0])}: a radar needs a linear y axis; a log axis has no zero for the centre')
    if c.y_domain is None:
        lo = 0.0
    else:
        lo, hi = map(finite, c.y_domain)
        if lo is None or hi is None or not lo < hi:
            raise ValueError(f'y domain {c.y_domain!r}: y0 must be below y1, both finite')
    cats, series = cat_series(c, lo)
    if (n := len(cats)) and not MIN_SPOKES <= n <= MAX_SPOKES:
        raise ValueError(f'the chart has {_plural(n, "spoke")}; a radar needs {MIN_SPOKES} to {MAX_SPOKES}')
    if c.y_domain is None:
        hi = max((v for s in series for v in s.ys if v is not None), default=0.0)
        if hi < 1e-290:  # all zero, or nothing
            hi = 1.0
    return RadarPlan(c, cats, series, lo, hi)


def layout(p: RadarPlan) -> None:
    """The largest radar whose names have the room they ask for: no more than
    a quarter of the width each, so that long ones do not leave a small
    radar. The size depends on the chart and the names, never on the values,
    so a live radar keeps it."""
    c, f = p.c, FONT_SIZE
    W, H = check_size(c, 'radar')
    top = 0.0
    if len(p.series) >= 2:
        p.legend, top = legend_items([LegendItem(s.name, s.slot, s.css, key='line') for s in p.series], W, H / 2)
    top += 4
    h = max(H - top, 1)

    def reach(r: float, named: bool) -> tuple[float, float, float, bool]:
        """How far a radar of radius r reaches from its centre with its names,
        up, down and to either side, and whether it fits."""
        up = down = side = r + REACH
        for i, name in enumerate(p.cats):
            if not named or not name:
                continue
            dx, dy = turn(p.turn_of(i))
            v = abs(dy) * (r + NAME_GAP + f / 2) + f / 2
            if dy < 0:
                up = max(up, v)
            else:
                down = max(down, v + f / 12)  # a descender reaches below the box
            if abs(dx) > 1e-9:
                side = max(side, abs(dx) * (r + NAME_GAP) + min(width(name, f), W / 4))
        return up, down, side, side <= W / 2 and up + down <= h

    def fit(named: bool) -> float:
        lo, hi = 0, int(min(W, h) / 2) + 1  # lo fits, or is the least; hi does not
        while hi - lo > 1:
            mid = (lo + hi) // 2
            lo, hi = (mid, hi) if reach(mid, named)[3] else (lo, mid)
        return float(lo)
    p.rim = fit(True)
    named = p.rim >= MIN_NAMED
    if not named:
        p.rim = max(fit(False), 4.0)
    up, down, _, _ = reach(p.rim, named)
    p.cx, p.cy = _round_half_up(W / 2), _round_half_up(top + up + max(h - up - down, 0) / 2)
    p.ro = p.rim + REACH

    def room(ro: float) -> Box:
        up, down, side, _ = reach(ro - REACH, named and ro - REACH >= MIN_NAMED)
        return side - ro, top + (up - ro), W - (side - ro), H - (down - ro)
    p.round = Round(p.ro, 4 + REACH, 1, room)
    p.cx, y, p.ro = hold_round(c, p.round, p.cx, p.cy - p.ro)
    p.cy, p.rim = y + p.ro, p.ro - REACH
    named = named and p.rim >= MIN_NAMED
    place_rings(p, named)
    if named:
        place_names(p, W)


def place_rings(p: RadarPlan, named: bool) -> None:
    """Round the rim's value, unless the chart gives the domain, and set the
    rings, thinned until their values do not touch. A radar without room for
    names has none for these either."""
    count = min(max(2, int(_round_half_up(p.rim / RING_SPACE))), 100)
    if p.c.y_domain is None:
        p.hi = nice(p.lo, p.hi, count)[1]
    ts = ticks(p.lo, p.hi, count)
    rings = [(p.radius(t), text if named else '') for t, text in zip(ts, tick_texts(ts))
             if p.lo <= t <= p.hi and not t == p.lo == 0]  # a 0 at the centre says nothing
    p.rings = list(thin(rings, lambda a, b: (b[0] - FONT_SIZE / 2) - (a[0] + FONT_SIZE / 2) >= 2))


def place_names(p: RadarPlan, W: float) -> None:
    """Place the spokes' names outside the rim, each on the side of its
    spoke, cut to the room between it and the chart's edge. One that meets
    another is left out."""
    f = FONT_SIZE
    for i, name in enumerate(p.cats):
        if not name:
            continue
        dx, dy = turn(p.turn_of(i))
        x, y = p.cx + dx * (p.rim + NAME_GAP), p.cy + dy * (p.rim + NAME_GAP + f / 2)
        if dx > 1e-9:
            anchor, room = 'start', W - x
        elif dx < -1e-9:
            anchor, room = 'end', x
        else:
            anchor, room, x = 'middle', 2 * min(p.cx, W - p.cx), p.cx
        text = truncate(name, f, room)
        w = width(text, f)
        x0 = x - {'start': 0, 'middle': w / 2, 'end': w}[anchor]
        b = (x0 - 2, y - f / 2 - 1, x0 + w + 2, y + f / 2 + 1)
        if not any(b[0] < o.box[2] and o.box[0] < b[2] and b[1] < o.box[3] and o.box[1] < b[3] for o in p.names):
            p.names.append(Name(text, x, y, anchor, b))


# ---- What it says ----------------------------------------------------------------

def describe(p: RadarPlan) -> str:
    """The chart's <desc>, as Go writes it: "Radar chart with 2 series: 2025,
    2026, over 5 spokes: Speed, …. Values 45 to 82, on one scale from 0 to
    100 for every spoke. 1 value missing."."""
    c, n = p.c, len(p.cats)
    out = 'Radar chart' + series_phrase(p.series)
    if n:
        out += f', over {_plural(n, "spoke")}: {", ".join(p.cats)}'
    if p.empty:
        return out + '. No data.'
    out += (f'.{describe_values(c, p.series)}, on one scale from {value_text(c, p.lo, unit=False)} to {value_text(c, p.hi)} for '
            'every spoke.')
    vs = [v for s in p.series for v in s.ys]
    past, bad = sum(v is not None and v > p.hi for v in vs), vs.count(None)
    return out + (f' {_plural(past, "value")} past the rim.' if past else '') + (
        f' {_plural(bad, "value")} missing.' if bad else '')


# ---- The markup --------------------------------------------------------------------

def _path(points: Sequence[tuple[float, float]]) -> str:
    return 'M' + 'L'.join(f'{px(x)},{px(y)}' for x, y in points)


def polygon(p: RadarPlan, r: float) -> str:
    """The closed outline through the point at radius r of every spoke."""
    return _path([p.point(p.turn_of(i), r) for i in range(len(p.cats))]) + 'Z'


def outline(p: RadarPlan, s: CatSeries) -> tuple[str, str]:
    """The path through a series' values and, for its wash, the area inside.
    It is closed when no value is missing, by the same commands for any
    values, so that CSS can move its corners along the spokes; else it is one
    open line per run of neighbouring spokes with values, and the wash goes
    from each to the centre. A value between two missing ones is its dot
    alone, and without spokes there is nothing."""
    n = len(s.ys)
    if not n:
        return '', ''
    first = next((i for i in range(n) if s.ys[i - 1] is None), None)  # the spoke after a missing value
    if first is None:
        d = _path([p.dot(s, i) for i in range(n)]) + 'Z'
        return d, d
    runs: list[list[tuple[float, float]]] = [[]]
    for i in ((first + k) % n for k in range(n)):
        if s.ys[i] is not None:
            runs[-1].append(p.dot(s, i))
        elif runs[-1]:
            runs.append([])
    runs = [r for r in runs if len(r) > 1]
    return ''.join(map(_path, runs)), ''.join(_path([(p.cx, p.cy), *r]) + 'Z' for r in runs)


def draw(p: RadarPlan, s: CatSeries, fill: bool) -> list[str]:
    """A series: its wash, its outline and its dots. The wash lets the pointer
    through, or the topmost would take every click inside it from the
    outlines and dots under it."""
    line, wash = outline(p, s)
    out = [group_tag(p.c, s.key, s.slot, s.css, s.name)]
    if wash and fill:
        out.append(f'<path class="hp-area" d="{wash}" fill="currentColor" fill-opacity="0.1" pointer-events="none"/>')
    if line:
        out.append(f'<path class="hp-radar" d="{line}" fill="none" stroke="currentColor" stroke-width="2" '
                   'stroke-linejoin="round" stroke-linecap="round"/>')
    for i, (cat, v) in enumerate(zip(p.cats, s.ys)):
        if v is not None:
            x, y = p.dot(s, i)
            out.append(f'<circle class="hp-dot" cx="{px(x)}" cy="{px(y)}" r="{DOT_RADIUS}" fill="currentColor" stroke="#fff" '
                       f'stroke-width="2">{cat_title(p.c, s, cat, i)}</circle>')
    return [*out, '</g>']


def _axes(p: RadarPlan) -> list[str]:
    """The spokes' names, and the rings' values beside the first spoke. They
    let the pointer through to the wedges."""
    def text(cls: str, x: float, y: float, anchor: str, s: str) -> str:
        return (f'<text class="{cls}" x="{px(x)}" y="{px(y)}" dy="0.32em" text-anchor="{anchor}" fill="currentColor" '
                f'fill-opacity="0.7">{xml_text(s)}</text>')
    tag = '<g class="hp-axis hp-axis-{}" aria-hidden="true" pointer-events="none">'
    return [tag.format('x'), *(text('hp-tick', n.x, n.y, n.anchor, n.text) for n in p.names), '</g>', tag.format('y'),
            *(text('hp-tick hp-label', p.cx - 6, p.cy - r, 'end', s) for r, s in p.rings if s and p.cats), '</g>']


def render(c: Chart) -> tuple[str, str]:
    """One frame of chart c, whose first element mark is a Radar: (svg,
    table)."""
    _check_id(c)
    p = build(c)
    layout(p)
    n, rows = len(p.cats), cat_rows(c, p.cats, p.series)
    pts = [p.point(p.turn_of(i), p.rim) for i in range(n)]
    grid = [f'<path d="{polygon(p, r)}" fill="none"/>' for r in (*(r for r, _ in p.rings if 0 < r < p.rim), p.rim) if n]
    grid += [f'<line class="hp-spoke" x1="{px(p.cx)}" y1="{px(p.cy)}" x2="{px(x)}" y2="{px(y)}"/>' for x, y in pts]
    half = 0.5 / n if n else 0
    marks = [f'<path id="{c.id}-e-{key}" class="hp-hit" data-hp-i="{i}" '
             f'd="{sector(p, p.turn_of(i) - half, p.turn_of(i) + half)}" fill="none" pointer-events="all">'
             f'<title>{xml_text(reading(row))}</title></path>' for i, (key, row) in enumerate(zip(keys(p.cats), rows))]
    for s, m in zip(p.series, c.marks):
        marks += draw(p, s, m.fill)
    svg = svg_el(c, p.box, describe(p), c.animate, {'mode': 'el', 'pts': [[coord(v) for v in pt] for pt in pts], 'rows': rows},
                 marks, legend=p.legend, grid=grid, axes=_axes(p), empty=(p.cx, p.cy) if p.empty else None)
    return svg, cat_table(c, p.cats, p.series)
