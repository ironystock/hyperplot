"""render_units.py: draw unit charts (Units), rows of icons that each stand
for so many, as Go's plot/units.go.

render.render() hands a chart with Units to render() here. It is an element
chart (render_el.py), read in hover mode el (spec §3.5.1), with the rows of
a horizontal chart (render_rows.py): each category's band is a target,
path#{chart}-e-{rowKey}.hp-hit[data-hp-i], under the icons.

1. build: the marks' checks and their series over the categories;
2. layout: the legend, the rows and the icons' size. While no size will do,
   each icon stands for more, which the legend must say;
3. render: the bands, each series' icons, one path per category, the rows'
   names, the metadata and the table.

Text is measured as Go measures it (textwidth.py), so a unit chart is drawn
where Go draws it.
"""

from __future__ import annotations

import math
from dataclasses import dataclass, field, replace
from typing import Optional

from render import MAX_SERIES, Chart, _check_id, _desc, _plural, coord, finite, keys, value_form
from render_el import (FONT_SIZE, ICONS, MIN_SIZE, Box, CatSeries, LegendItem, cat_rows, cat_series, cat_table, cat_title,
                       check_size, describe_values, group_tag, icon_path, legend_items, r2, series_phrase, share_error, svg_el,
                       value_text)
from render_frame import grown, hold_box
from render_rows import MAX_HEIGHT, MIN_ROW, PLOT_PAD, ROW_PAD, bands, names_svg, row_band, row_names

MAX_ICONS = 1000  # the most icons a chart draws
MIN_PITCH = 6  # the least distance between two; past either, each icon stands for more
FULL_PITCH = 18  # the distance between icons at their full size (Go's fullPitch at 12 px)
ROW_LINES = 2  # how many full-size lines of icons a row of an automatic height has room for


@dataclass
class UnitsPlan:
    c: Chart
    cats: list[str]
    series: list[CatSeries]
    icon: str
    asked: float  # what one icon stands for, as the marks say
    per: float  # and as drawn: layout may raise it
    legend: list[LegendItem] = field(default_factory=list)
    box: Box = (0.0, 0.0, 0.0, 0.0)
    names: list = field(default_factory=list)  # row_names
    ys: list[float] = field(default_factory=list)  # the middles of the rows
    step: float = 0.0  # a row's height
    pitch: float = 0.0  # from one icon to the next
    line: int = 1  # icons per line

    @property
    def empty(self) -> bool:
        return all(v is None for s in self.series for v in s.ys)

    @property
    def gap(self) -> float:
        """The space between two icons."""
        return min(max(1, math.floor(self.pitch / 6 + 0.5)), self.pitch / 3)

    def icons(self, v: Optional[float]) -> float:
        """How many icons v is drawn as: v/per to the nearest whole number,
        halves up, where a quotient that is a half but for the last bits of
        a float is one (0.35/0.1)."""
        q = 0.0 if v is None else v / self.per
        return float(math.floor(q * (1 + 1e-12) + 0.5)) if math.isfinite(q) else math.inf

    def longest(self) -> tuple[float, float]:
        """The icons of the chart and of its longest row."""
        rows = [sum(self.icons(s.ys[i]) for s in self.series) for i in range(len(self.cats))]
        return sum(rows), max(rows, default=0.0)

    def at(self, i: int, n: int, k: int) -> tuple[float, float]:
        """The left top corner of icon k of the n in row i, whose lines stand
        together in the middle of the row."""
        col, lines = k % self.line, (n + self.line - 1) // self.line
        return (self.box[0] + col * self.pitch + (col // 10) * self.pitch / 2,
                self.ys[i] + self.gap / 2 + (k // self.line - lines / 2) * self.pitch)


def build(c: Chart) -> UnitsPlan:
    """Check the chart's marks, of which one is a Units, and make them series
    over the categories. Values never raise; what the caller wrote does, as
    in Go."""
    first = next(i for i, m in enumerate(c.marks) if getattr(m, 'kind', '') == 'units')
    for i, m in enumerate(c.marks):
        if getattr(m, 'kind', '') != 'units':
            raise share_error(c, max(i, first), min(i, first), 'units share one only with other units')
        pre, per = _desc(i, m), finite(m.per)
        if m.icon not in ICONS:
            raise ValueError(f'{pre}: unknown icon {m.icon!r} (one of {", ".join(ICONS)})')
        if per is None or per < 0:
            raise ValueError(f'{pre}: per {m.per!r} is not a positive number (0 means 1)')
        if i == 0:
            asked = per or 1.0
        if (per or 1.0) != asked:
            raise ValueError(f'{pre}: per {m.per!r} differs from that of {_desc(0, c.marks[0])}; all icons of a chart stand '
                             'for the same')
        if m.icon != c.marks[0].icon:
            raise ValueError(f'{pre}: icon {m.icon!r} differs from that of {_desc(0, c.marks[0])}; colours tell the series '
                             'apart')
    if len(c.marks) > MAX_SERIES:
        raise ValueError(f'{len(c.marks)} series; at most {MAX_SERIES} can be told apart by colour')
    cats, series = cat_series(c, 0.0)
    return UnitsPlan(c, cats, series, c.marks[0].icon, asked, asked)


# ---- Layout ----------------------------------------------------------------------

def next_step(v: float, or_equal: bool = False) -> float:
    """The least 1, 2 or 5 times a power of ten above v, or not below it."""
    e = math.floor(math.log10(v)) - 1
    while True:
        for d in (1, 2, 5):
            # Parsed, not multiplied, so that it is the float of its decimal.
            if (s := float(f'{d}e{e}')) > v or or_equal and s == v:
                return s
        e += 1


def grid_for(longest: float, w: float, h: float) -> tuple[float, int, bool]:
    """The pitch of the largest icons of which the longest row fits a box of w
    by h px, the icons of a line, and whether they do fit: False when none
    is at least MIN_PITCH apart. A row lower than that has one line of icons
    as large as it is high."""
    least = float(max(1, min(MIN_PITCH, math.floor(h))))
    pitch, grid = max(min(FULL_PITCH, math.floor(h)), least), (0.0, 1)
    while pitch >= least:
        # Lines are tens long, the same for every row, so that columns
        # compare; only a plot too narrow for ten has shorter ones.
        line = 10 * math.floor((w + pitch / 2) / (10.5 * pitch))
        if line < 10:
            line = max(1, math.floor(w / pitch))
        if line >= 10 or pitch <= least:
            grid = pitch, line
            if max(1, math.floor(h / pitch)) * line >= longest:
                return *grid, True
        pitch -= 1
    return *grid, False


def legend_entries(p: UnitsPlan) -> list[LegendItem]:
    """The series, when there are several or an icon is not 1, and then what
    one icon stands for."""
    extra = [LegendItem(f'= {value_text(p.c, p.per)}', key='icon', cls='hp-neutral', icon=p.icon)] if p.per != 1 else []
    if len(p.series) < 2 and not extra:
        return []
    return [LegendItem(s.name, s.slot, s.css, key='icon', icon=p.icon) for s in p.series] + extra


def layout(p: UnitsPlan) -> None:
    """Place the rows as those of any horizontal chart, then find the icons'
    size, and while no size will do make each stand for more. That changes
    the legend, which may take a row more from the plot, so everything is
    placed again; an icon only ever comes to stand for more, so this ends.

    The rows' height follows from their number alone, so that a live chart
    without a height keeps it while its values change."""
    c, n = p.c, len(p.cats)
    auto = c.height == 0
    W, H = check_size(replace(c, height=MIN_SIZE) if auto else c, 'unit chart')
    while True:
        p.legend, top = legend_items(items, W, math.inf if auto else H / 2) if (items := legend_entries(p)) else ([], 0.0)
        if auto:
            above, below = grown(c, top + PLOT_PAD)
            need = above + max(n, 1) * max(ROW_LINES * FULL_PITCH + ROW_PAD, MIN_ROW) + below
            H = math.ceil(min(max(need, MIN_SIZE), MAX_HEIGHT))
            p.c = replace(c, height=H)
        top += PLOT_PAD
        _, top, _, bottom = hold_box(p.c, (0, top, W, max(H, top + 1)), auto)
        start, p.step, band = bands(n, top, bottom)
        p.ys = [start + p.step * i + band / 2 for i in range(n)]
        p.names, left = row_names(p.cats, p.ys.__getitem__, W)
        left, *_ = p.box = hold_box(p.c, (left, top, max(W, left + 1), bottom), auto)
        if not n:
            return
        h, per = p.step - min(ROW_PAD, p.step / 4), p.per
        if p.longest()[0] > MAX_ICONS:  # straight to about the right step, however far it is
            p.per = max(p.per, next_step(sum(v for s in p.series for v in s.ys if v is not None) / (100 * MAX_ICONS), True))
        while True:
            total, longest = p.longest()
            p.pitch, p.line, fits = grid_for(longest, p.box[2] - left, h)
            # One icon a row fits any row, however many rows there are.
            if longest <= 1 or fits and total <= MAX_ICONS:
                break
            p.per = next_step(p.per)
        if p.per == per:
            return


# ---- What it says ----------------------------------------------------------------

def describe(p: UnitsPlan) -> str:
    """The chart's <desc>, as Go writes it, which says what an icon stands for
    and that values are rounded to icons, where any is: "Unit chart of
    Seats, over 2 categories from Left to Right. Each icon is 10; counts are
    rounded to the nearest icon. Values 14 to 37."."""
    c, cats = p.c, p.cats
    out = 'Unit chart' + series_phrase(p.series)
    if cats:
        out += f', over 1 category: {cats[0]}' if len(cats) == 1 else (
            f', over {len(cats)} categories from {cats[0]} to {cats[-1]}')
    if p.empty:
        return out + '. No data.'
    vs = [v for s in p.series for v in s.ys]
    drawn = [(v, p.icons(v)) for v in vs if v is not None]
    out += f'. Each icon is {value_text(c, p.per)}'
    if p.per != p.asked:
        out += f', raised from {value_form(p.asked)} so that the icons fit'
    if any(abs(n * p.per - v) > 1e-9 * v for v, n in drawn):
        out += '; counts are rounded to the nearest icon'
    out += f'.{describe_values(c, p.series)}.'
    small, bad = sum(n == 0 < v for v, n in drawn), vs.count(None)
    return out + (f' {_plural(small, "value")} too small for an icon.' if small else '') + (
        f' {_plural(bad, "value")} missing.' if bad else '')


# ---- The markup --------------------------------------------------------------------

def render(c: Chart) -> tuple[str, str]:
    """One frame of chart c, whose first element mark is a Units: (svg,
    table)."""
    _check_id(c)
    p = build(c)
    layout(p)
    c, size, (left, top, right, bottom) = p.c, p.pitch - p.gap, p.box
    counts = [[int(p.icons(s.ys[i])) for s in p.series] for i in range(len(p.cats))]
    rows, pts, marks = cat_rows(c, p.cats, p.series), [], []
    for i, (key, row) in enumerate(zip(keys(p.cats), rows)):
        marks.append(row_band(c.id, i, key, p.box, p.ys[i], p.step, row))
        # The anchor: the end of the row's first line of icons.
        n = sum(counts[i])
        x = min(right, p.at(i, n, min(n, p.line) - 1)[0] + size) if n else left
        pts.append([coord(r2(x)), coord(r2(p.ys[i]))])
    for j, s in enumerate(p.series):
        marks.append(group_tag(c, s.key, s.slot, s.css, s.name))
        for i, cat in enumerate(p.cats):
            before, n = sum(counts[i][:j]), sum(counts[i])
            # One path per category, without a d for a value drawn as nothing,
            # so that a morph finds each in its place.
            icons = [icon_path(p.icon, *p.at(i, n, before + k), size) for k in range(counts[i][j])]
            d = f' d="{"".join(icons)}"' if icons else ''
            marks.append(f'<path class="hp-units"{d} fill="currentColor">{cat_title(c, s, cat, i)}</path>')
        marks.append('</g>')
    axes = ['<g class="hp-axis hp-axis-x" aria-hidden="true"></g>', *names_svg(p.names, left)]
    svg = svg_el(c, p.box, describe(p), c.animate, {'mode': 'el', 'pts': pts, 'rows': rows}, marks, legend=p.legend, axes=axes,
                 empty=((left + right) / 2, (top + bottom) / 2) if p.empty else None)
    return svg, cat_table(c, p.cats, p.series)
