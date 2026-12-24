"""render_heatmap.py: draw heatmaps (Heatmap), a grid of cells over two
sets of categories, each coloured by its value, as Go's plot/heatmap.go.

render.render() hands a chart with a Heatmap to render() here. Like a
treemap (render_treemap.py) it is an element chart, read in hover mode el
(spec §3.5.1): each cell is a target, path#{chart}-e-{rowKey}.hp-cell
[data-hp-i], and a row's key has two parts, k its column and ky its row.
The metadata's cols says how many columns the rows wrap into, so that the
keyboard steps in four directions, and the table is a matrix of the same
rows and columns (§3.8).

The steps, their classes and their opacities are those of Cells
(render.Grid). The names of the rows stand beside the grid as those of a
horizontal chart (render_rows.py), and the columns' below it.

1. build: the mark's checks, the grid of its values and its steps;
2. layout: the legend, the names around the grid and its edges;
3. render: the cells, the values printed in them, the metadata and the
   table.

Text is measured as Go measures it (textwidth.py), so a heatmap is drawn
where Go draws it, and written as Go writes it.
"""

from __future__ import annotations

import math
from dataclasses import dataclass, field, replace
from typing import Optional, Sequence

from hp_wire import reading, wire_text, xml_text
from render import (DASH, MAX_CELLS, MAX_CELLS_NAMED, RAMP_OPACITY, Chart, Grid, Heatmap, _check_id, _desc, _plural, _table,
                    coord, dash_text, finite, keys, nice_thresholds)
from render_el import (FONT_SIZE, MIN_SIZE, Box, LegendItem, cell, check_share, check_size, group_tag, legend_items, px, r2,
                       size_text, svg_el)
from render_frame import cat_list, grown, hold_box
from render_rows import AXIS_ROW, MAX_HEIGHT, MIN_ROW, PLOT_PAD, bands, names_svg, row_names, thin
from render_treemap import box_path
from textwidth import truncate, width

MAX_COLUMN = 160  # the widest a column's name is drawn
MIN_COLUMN = 40  # the least that one is cut to so that every column keeps its name
COLUMN_GAP = 12  # between two columns' names
CELL_PAD = 1.5  # on each side of a value printed in a cell


@dataclass
class HeatmapPlan:
    c: Chart
    mark: Heatmap
    name: str  # what the values are called, '' for nothing
    cols: list[str]
    rows: list[str]
    vals: list[Optional[float]]  # per cell, in row-major order, None for a missing one
    steps: Grid  # its thresholds, step and ramp class alone; no edges without a value to colour
    legend: list[LegendItem] = field(default_factory=list)
    box: Box = (0.0, 0.0, 0.0, 0.0)
    names: list = field(default_factory=list)  # the rows' names (row_names)
    ticks: list = field(default_factory=list)  # and the columns', [(x, text, anchor)]

    def text(self, v: Optional[float]) -> Optional[str]:
        """A value as rows, titles and the table write it, None for a missing
        one."""
        return None if v is None else size_text(self.c, self.mark, v)

    def cell_box(self, i: int) -> Box:
        """Cell i's box. Cells that touch share the edge as it is written."""
        def edge(a: float, b: float, k: int, n: int) -> float:
            return r2(a + (b - a) * k / n)
        (left, top, right, bottom), nc, nr = self.box, len(self.cols), len(self.rows)
        c, r = i % nc, i // nc
        return edge(left, right, c, nc), edge(top, bottom, r, nr), edge(left, right, c + 1, nc), edge(top, bottom, r + 1, nr)


def build(c: Chart) -> HeatmapPlan:
    """Check the chart's mark, a Heatmap drawn alone, and make its grid.
    Values never raise; what the caller wrote does, as in Go."""
    check_share(c, 'a heatmap is drawn alone')
    m = c.marks[0]

    def fail(msg: str):
        raise ValueError(f'{_desc(0, m)}: {msg}')
    n = len(m.ys)
    for what, vs in (('x', m.xs), ('row', m.rows)):
        if len(vs) != n:
            fail(f'{len(vs)} {what} values but {n} y values')
    edges = [finite(t) for t in m.thresholds]
    if len(edges) > 6:
        fail(f'thresholds has {len(edges)} edges; give 1 to 6')
    if None in edges or any(not b > a for a, b in zip(edges, edges[1:])):
        fail(f'thresholds {list(m.thresholds)!r} must be finite and strictly ascending')
    domain = c.y_domain
    if domain is not None and (None in (d := [finite(v) for v in domain]) or not d[0] < d[1]):
        raise ValueError(f'y domain {domain!r}: y0 must be below y1, both finite')

    xs, ys = ([wire_text(v or '') for v in vs] for vs in (m.xs, m.rows))
    for what, vs in (('column', xs), ('row', ys)):
        if '' in vs:
            fail(f'{what} {vs.index("")} is empty; each {what} needs a name')
    cols, rows = list(dict.fromkeys(xs)), list(dict.fromkeys(ys))
    if (listed := cat_list(c)) is not None and rows:  # without a row there is no cell
        if '' in listed:
            fail('categories holds an empty name; each column needs one')
        cols = listed
    nc, size = len(cols), len(cols) * len(rows)
    if size > MAX_CELLS:
        fail(f'{len(rows)} rows by {nc} columns are {size} cells, more than {MAX_CELLS}')
    col_at, row_at = ({s: k for k, s in enumerate(names)} for names in (cols, rows))
    given, vals = set(), [None] * size
    for x, y, v in zip(xs, ys, m.ys):
        if x not in col_at:
            continue  # not listed
        if (i := row_at[y] * nc + col_at[x]) in given:
            fail(f'the cell in row {y!r} and column {x!r} appears more than once')
        given.add(i)
        vals[i] = finite(v)
    if not edges:
        edges = auto_steps(vals if domain is None else domain)
    return HeatmapPlan(c, m, wire_text(m.name or '') or wire_text(c.y_label), cols, rows, vals,
                       Grid(0, 0, 1, 1, 0, edges, m.format))


def auto_steps(values: Sequence[Optional[float]]) -> list[float]:
    """The thresholds of a heatmap that names none: five steps of equal,
    round width over values, or for values too large, for how close they
    are, to split so, the largest in a step of its own."""
    over = [v for v in values if v is not None]
    return nice_thresholds(over, 5) or [finite(max(over))] if over else []


# ---- Layout ----------------------------------------------------------------------

def legend_entries(p: HeatmapPlan) -> list[LegendItem]:
    """The legend: what the values are called, a key per step with its range,
    and one for a cell without data when there is one."""
    out = [LegendItem(p.name, key='none')] if p.name else []
    if p.steps.edges:
        out += [LegendItem(label + p.c.unit, cls=f'hp-q{q}', opacity=RAMP_OPACITY[q]) for q, label in p.steps.ramp_keys()]
    if None in p.vals:
        out.append(LegendItem('No data', key='nodata', cls='hp-nodata'))
    return out


def column_names(names: Sequence[str], left: float, right: float, W: float) -> list[tuple[float, str, str]]:
    """The columns' names as drawn, [(x, text, anchor)], each centred under
    its column, or at the chart's edge where it would pass it. When they
    are too wide to stand side by side, each is cut to its column if that
    keeps every one readable, and otherwise every k-th is drawn."""
    start, step, band = bands(len(names), left, right)

    def cut(room: float) -> list[tuple]:
        out = []
        for i, name in enumerate(names):
            x, s = start + step * i + band / 2, truncate(name, FONT_SIZE, room)
            half = width(s, FONT_SIZE) / 2
            anchor = 'start' if x - half < 0 else 'end' if x + half > W else 'middle'
            x0 = x - {'start': 0, 'middle': half, 'end': 2 * half}[anchor]
            out.append((x0, x0 + 2 * half, x, s, anchor))
        return out

    def clear(a: tuple, b: tuple) -> bool:
        return b[0] - a[1] >= COLUMN_GAP
    drawn = cut(MAX_COLUMN)
    if not all(map(clear, drawn, drawn[1:])):
        short = cut(step - COLUMN_GAP) if step - COLUMN_GAP >= MIN_COLUMN else []
        drawn = short if short and all(map(clear, short, short[1:])) else thin(drawn, clear)
    return [(x, s, anchor) for _, _, x, s, anchor in drawn]


def layout(p: HeatmapPlan) -> None:
    """Place the legend, the rows' names left of the grid, the columns' below
    it, and the grid in what is left. Without a height the chart gets one:
    MIN_ROW px a row."""
    auto = p.c.height == 0
    W, H = check_size(replace(p.c, height=MIN_SIZE) if auto else p.c, 'heatmap')
    items, top = legend_entries(p), 0
    if items:
        p.legend, top = legend_items(items, W, math.inf if auto else H / 2)
    if auto:
        above, below = grown(p.c, top + PLOT_PAD, AXIS_ROW)
        need = above + below + max(len(p.rows), 1) * MIN_ROW
        H = math.ceil(min(max(need, MIN_SIZE), MAX_HEIGHT))
        p.c = replace(p.c, height=H)
    top += PLOT_PAD
    _, top, _, bottom = hold_box(p.c, (0, top, W, max(H - AXIS_ROW, top + 1)), auto)
    top, bottom = r2(top), r2(bottom)
    start, step, band = bands(len(p.rows), top, bottom)
    p.names, left = row_names(p.rows, lambda i: start + step * i + band / 2, W)
    left, _, right, _ = hold_box(p.c, (left, top, W, bottom), auto)
    p.box = r2(left), top, r2(right), bottom
    p.ticks = column_names(p.cols, p.box[0], p.box[2], W)


# ---- What it says ----------------------------------------------------------------

def describe(p: HeatmapPlan) -> str:
    """The chart's <desc>, as Go writes it: "Heatmap of Latency: 3 rows (Mon
    to Wed) by 4 columns (Night to Evening). Values 0 ms to 61 ms in 4
    steps. Highest: 61 ms at Wed, Noon; …. 2 cells have no data."."""
    def side(names: list[str], one: str) -> str:
        return f'{_plural(len(names), one)} ({names[0]}{f" to {names[-1]}" if len(names) > 1 else ""})'

    def full(i: int) -> str:
        return p.steps.number(p.vals[i]) + p.c.unit
    out = 'Heatmap' + (f' of {p.name}' if p.name else '')
    if p.vals:
        out += f': {side(p.rows, "row")} by {side(p.cols, "column")}'
    there = sorted((i for i, v in enumerate(p.vals) if v is not None), key=lambda i: -p.vals[i])  # stable
    if not there:
        return out + '. No data.'
    nc = len(p.cols)
    out += (f'. Values {full(there[-1])} to {full(there[0])} in {len(p.steps.edges) + 1} steps. Highest: '
            + '; '.join(f'{full(i)} at {p.rows[i // nc]}, {p.cols[i % nc]}' for i in there[:MAX_CELLS_NAMED]) + '.')
    bad = len(p.vals) - len(there)
    return out + (f' {_plural(bad, "cell")} {"has" if bad == 1 else "have"} no data.' if bad else '')


def value_labels(p: HeatmapPlan) -> list[str]:
    """The values printed in their cells (Heatmap.show_values), without the
    unit and in an ink for the step under it, or none when one does not
    fit, so that no cell looks as if it had no value."""
    if not p.mark.show_values or not p.vals:
        return []
    left, top, right, bottom = p.box
    w, h = (right - left) / len(p.cols), (bottom - top) / len(p.rows)
    texts = ['' if v is None or dash_text(s := p.steps.number(v)) == DASH else s for v in p.vals]
    if FONT_SIZE + 2 > h or any(width(s, FONT_SIZE) + 2 * CELL_PAD > w for s in texts):
        return []
    out = []
    for i, s in enumerate(texts):
        if s:
            q, (x, y) = p.steps.ramp(p.vals[i]), anchor(p.cell_box(i))
            out.append(f'<text class="hp-label hp-cell-label hp-q{q}" x="{px(x)}" y="{px(y)}" dy="0.32em" '
                       f'text-anchor="middle" fill="{"#fff" if q > 3 else "currentColor"}">{xml_text(s)}</text>')
    return out


def table(p: HeatmapPlan) -> str:
    """The matrix (§3.8): an empty corner and a heading per column, and a row
    per row of the grid, whose id hashes its name alone."""
    nc = len(p.cols)
    if not nc:  # no matrix: the headings of a table of cells, and no rows
        return _table(p.c, [''.join(f'<th scope="col">{xml_text(s)}</th>' for s in ('Row', p.name or 'Value'))], [])
    head = '<td></td>' + ''.join(f'<th scope="col">{xml_text(s)}</th>' for s in p.cols)
    body = [f'<tr id="{p.c.id}-r-{k}"><th scope="row">{xml_text(s)}</th>'
            f'{"".join(cell(p.text(v)) for v in p.vals[r * nc:(r + 1) * nc])}</tr>'
            for r, (k, s) in enumerate(zip(keys(p.rows), p.rows))]
    return _table(p.c, [head], body)


# ---- The markup ------------------------------------------------------------------

def anchor(b: Box) -> tuple[float, float]:
    """The middle of a cell."""
    return r2((b[0] + b[2]) / 2), r2((b[1] + b[3]) / 2)


def render(c: Chart) -> tuple[str, str]:
    """One frame of chart c, whose first element mark is a Heatmap: (svg,
    table)."""
    _check_id(c)
    p = build(c)
    layout(p)
    c, nc = p.c, len(p.cols)
    boxes, group = [p.cell_box(i) for i in range(len(p.vals))], wire_text(p.mark.name or '')
    rows, filled, hollow = [], [], []
    for i, (v, b) in enumerate(zip(p.vals, boxes)):
        col, row = p.cols[i % nc], p.rows[i // nc]
        rows.append({'t': f'{row}, {col}', 'k': col, 'ky': row, 'v': [[0, p.name, p.text(v) or DASH]]})
    for i, (v, b, k) in enumerate(zip(p.vals, boxes, keys(f'{r["k"]}\x1f{r["ky"]}' for r in rows))):
        if v is None:  # a slash through its outline
            cls, d = 'hp-nodata', f'{box_path(b)}M{px(b[0])},{px(b[3])}L{px(b[2])},{px(b[1])}'
            paint = 'fill="none" stroke="currentColor" pointer-events="all"'
        else:
            q = p.steps.ramp(v)
            cls, d, paint = f'hp-q{q}', box_path(b), f'fill="currentColor" fill-opacity="{RAMP_OPACITY[q]}"'
        (hollow if v is None else filled).append(
            f'<path id="{c.id}-e-{k}" class="hp-cell {cls}" data-hp-i="{i}" d="{d}" {paint}>'
            f'<title>{xml_text(reading(rows[i]))}</title></path>')
    # The hollow ones last: the strokes of later neighbours would cover half
    # their outlines.
    marks = [group_tag(c, keys([group or '#0'])[0], 1, '', group or 'Series 1'), *filled, *hollow, '</g>']
    left, top, right, bottom = p.box
    axes = ['<g class="hp-axis hp-axis-x" aria-hidden="true">',  # cells need no line under them
            *(f'<text class="hp-tick" x="{px(x)}" y="{px(bottom + FONT_SIZE + 4)}" text-anchor="{a}" fill="currentColor" '
              f'fill-opacity="0.7">{xml_text(s)}</text>' for x, s, a in p.ticks), '</g>', *names_svg(p.names, left)]
    tips = {'mode': 'el', **({'cols': nc} if nc else {}), 'pts': [[coord(v) for v in anchor(b)] for b in boxes], 'rows': rows}
    svg = svg_el(c, p.box, describe(p), c.animate, tips, marks, scales=' data-hp-x="band"' if nc else '', legend=p.legend, axes=axes,
                 labels=value_labels(p), empty=None if p.vals else ((left + right) / 2, (top + bottom) / 2))
    return svg, table(p)
