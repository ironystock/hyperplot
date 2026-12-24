"""render_fixtures.py: render the conformance fixtures with render.py.

    python3 examples/python/render_fixtures.py OUT [--fixtures spec/conformance]

For every fixture in spec/conformance/ (its marks are lines, bars, dots
and bubbles, bullets, waterfalls, boxes, candles, dumbbells, diverging bars,
cells and bins, on a time, linear, log or band axis, the annotations rulex,
spanx, spany and shape, bars, bullets, boxes and dots of a horizontal chart,
and a pie, a funnel, treemaps, a gauge, a heatmap, a radar and a unit chart,
which have no axes), it reads
input.json and writes OUT/<fixture>/chart.svg and table.html, one
OUT/slide/<frame>.svg per frame, or OUT/multiples/panel-1.svg,
panel-1-table.html and so on for the panels of one figure, which
render_align.align puts on shared axes first. A fixture whose input it cannot read is skipped, with a note:
markers-time, whose dot sets valueTexts and omitMissing, above-time, whose dot sets above,
dot-keys-xy, whose dots set classes and keys, bar-keys-band and dot-keys-x, whose bars
and dots set keys, and keyorder-xy, whose chart sets keyOrder. dot-symbols-xy is rendered without
the classes and keys its points set too, which the note on it says.
The language-neutral checker then runs each fixture's checks.json against
them:

    python3 spec/hpcheck/hpcheck.py fixtures --out OUT --require line-time,empty,bars-band,escaping,collisions,scatter-xy,waterfall-band,box-band,candle-time,series-class,annotations-time,annotations-linear,bubble-xy,annotations-shape,cells-xy,dot-symbols-xy,log-y,log-x,bins-linear,bins-time,pie-el,hbar-el,funnel-el,treemap-el,bullet-band,bullet-el,gauge-el,heatmap-el,radar-el,units-el,dumbbell-band,slope-band,diverging-band,multiples
"""

from __future__ import annotations

import argparse
import json
import os
import sys

from hp_wire import parse_time_value
from render import (FIGURE_SIZES, KINDS, Bins, Bubble, Bullet, Cells, Chart, Figure, Funnel, Gauge, Heatmap, Mark, Pie, Radar, Range, Rule,
                    RuleX, Shape, SpanX, SpanY, Treemap, Units, render, shape_arc, shape_circle, shape_line, shape_rect)
from render_align import align

HERE = os.path.dirname(os.path.abspath(__file__))
FIXTURES = os.path.join(HERE, '..', '..', 'spec', 'conformance')


def x_values(x: dict, what: str) -> list:
    """The x values of an x-value object: {"times": [...]}, {"floats":
    [...]} or {"categories": [...]}. Raises ValueError for any other."""
    if 'times' in x:
        return [parse_time_value(t) for t in x['times']]
    if 'floats' in x:
        return list(x['floats'])
    if 'categories' in x:
        return list(x['categories'])
    raise ValueError(f'a {what} on {sorted(x)} is not supported')


def left_out(c: dict) -> str:
    """What chart_from_input reads past in a fixture it does not skip, for
    main()'s note, or '': the classes and keys of points drawn as symbols
    (dot-symbols-xy), both optional (spec §3.3, §3.5)."""
    found = [k for k in ('classes', 'keys') if any(k in m for m in c.get('marks', []))]
    return f" (without its points' {' and '.join(found)})" if found else ''


FIGURE_MAKERS = {'line': shape_line, 'circle': shape_circle, 'arc': shape_arc, 'rect': shape_rect}


def shape_from_input(i: int, m: dict) -> Shape:
    """A Shape from a fixture's shape mark: figures, each an object with
    one key, "line", "circle", "arc" or "rect", holding its numbers (null
    for a missing one), fill, over, class and at most one label, the
    description's sentence. Raises ValueError for anything else, as Go's
    conformance runner does."""
    extra = sorted(set(m) - {'type', 'figures', 'fill', 'over', 'class', 'labels'})
    labels = m.get('labels') or []
    if extra or len(labels) > 1:
        raise ValueError(f'mark {i}: a shape has only figures, fill, over, class and at most one label')
    figures: list[Figure] = []
    for j, f in enumerate(m.get('figures') or []):
        if not isinstance(f, dict) or len(f) != 1:
            raise ValueError(f'mark {i}: figures[{j}] is not an object with one key')
        (kind, nums), = f.items()
        if kind not in FIGURE_MAKERS or not isinstance(nums, list) or len(nums) != FIGURE_SIZES[kind]:
            raise ValueError(f'mark {i}: figures[{j}]: {kind!r} with {len(nums) if isinstance(nums, list) else 0} '
                             'numbers')
        figures.append(FIGURE_MAKERS[kind](*nums))
    return Shape(figures, bool(m.get('fill', False)), m.get('class') or '', labels[0] if labels else '',
                 bool(m.get('over', False)))


CELLS_KEYS = {'type', 'name', 'class', 'x0', 'y0', 'cellSize', 'cols', 'values', 'thresholds', 'headings', 'texts'}


def cells_from_input(i: int, m: dict) -> Cells:
    """A Cells from a fixture's cells mark: name, x0, y0, cellSize (not
    size, which is a dot's sizes), cols, values (null for a missing one),
    thresholds, and optional headings, texts and class. Raises ValueError
    for any other key and for a missing x0 or y0, as Go's conformance
    runner does."""
    if extra := sorted(set(m) - CELLS_KEYS):
        raise ValueError(f'mark {i}: a cells mark has only name, x0, y0, cellSize, cols, values, thresholds, '
                         f'headings, texts and class, not {", ".join(extra)}')
    if m.get('x0') is None or m.get('y0') is None:
        raise ValueError(f'mark {i}: a cells mark needs x0 and y0')
    return Cells(m.get('name'), m['x0'], m['y0'], m.get('cellSize', 0), m.get('cols', 0), m.get('values') or [],
                 m.get('thresholds') or [], headings=m.get('headings'), texts=m.get('texts'),
                 css=m.get('class') or '')


def bins_from_input(i: int, m: dict) -> Bins:
    """A Bins from a fixture's bins mark: name, edges (an x-value object of
    floats or times), y (null for a missing value) and class. Raises
    ValueError for any other key and for edges on categories."""
    if extra := sorted(set(m) - {'type', 'name', 'class', 'edges', 'y'}):
        raise ValueError(f'mark {i}: a bins mark has only name, edges, y and class, not {", ".join(extra)}')
    edges = m.get('edges')
    if not edges or 'categories' in edges:
        raise ValueError(f'mark {i}: a bins mark needs edges, floats or times')
    return Bins(m.get('name'), x_values(edges, 'bins mark'), m.get('y') or [], m.get('class') or '')


def pie_from_input(i: int, m: dict) -> Pie:
    """A Pie from a fixture's pie mark: name, x (categories), y (null for a
    missing size), slots, other, hole, noLabels and class. Raises ValueError
    for any other key and for an x that is not categories."""
    if extra := sorted(set(m) - {'type', 'name', 'class', 'x', 'y', 'slots', 'other', 'hole', 'noLabels'}):
        raise ValueError(f'mark {i}: a pie mark has only name, x, y, slots, other, hole, noLabels and class, not '
                         f'{", ".join(extra)}')
    if 'categories' not in m.get('x', {}):
        raise ValueError(f'mark {i}: a pie mark needs x on categories')
    return Pie(m.get('name'), x_values(m['x'], 'pie mark'), m.get('y') or [], slots=m.get('slots'),
               other=m.get('other') or '', hole=m.get('hole', 0), no_labels=bool(m.get('noLabels', False)),
               css=m.get('class') or '')


def parts_from_input(i: int, m: dict) -> Funnel | Treemap:
    """A Funnel or a Treemap from a fixture's mark of that type: name, x
    (categories), y (null for a missing value) and class. Raises
    ValueError for any other key and for an x that is not categories."""
    kind = m['type']
    if extra := sorted(set(m) - {'type', 'name', 'class', 'x', 'y'}):
        raise ValueError(f'mark {i}: a {kind} mark has only name, x, y and class, not {", ".join(extra)}')
    if 'categories' not in m.get('x', {}):
        raise ValueError(f'mark {i}: a {kind} mark needs x on categories')
    return (Funnel if kind == 'funnel' else Treemap)(m.get('name'), x_values(m['x'], f'{kind} mark'), m.get('y') or [],
                                                     css=m.get('class') or '')


def ranges_from_input(i: int, m: dict) -> list[Range]:
    """The ranges of a bullet or a gauge: a list of objects with to, a
    number, and an optional label."""
    out = []
    for j, r in enumerate(m.get('ranges') or []):
        if not isinstance(r, dict) or 'to' not in r or set(r) - {'to', 'label'}:
            raise ValueError(f'mark {i}: ranges[{j}] is not an object with to and an optional label')
        out.append(Range(r['to'], r.get('label') or ''))
    return out


def bullet_from_input(i: int, m: dict) -> Bullet:
    """A Bullet from a fixture's bullet mark: name, x (categories), y (null
    for a missing value), target (one per category, null for none), ranges
    and class. Raises ValueError for any other key and for an x that is not
    categories."""
    if extra := sorted(set(m) - {'type', 'name', 'class', 'x', 'y', 'target', 'ranges'}):
        raise ValueError(f'mark {i}: a bullet mark has only name, x, y, target, ranges and class, not {", ".join(extra)}')
    if 'categories' not in m.get('x', {}):
        raise ValueError(f'mark {i}: a bullet mark needs x on categories')
    return Bullet(m.get('name'), x_values(m['x'], 'bullet mark'), m.get('y') or [], m.get('target'),
                  ranges_from_input(i, m), css=m.get('class') or '')


def gauge_from_input(i: int, m: dict) -> Gauge:
    """A Gauge from a fixture's gauge mark: name, value and target (null for
    none), min and max (0 by default), ranges and class. It has no x and no
    y. Raises ValueError for any other key."""
    if extra := sorted(set(m) - {'type', 'name', 'class', 'value', 'min', 'max', 'target', 'ranges'}):
        raise ValueError(f'mark {i}: a gauge mark has only name, value, min, max, target, ranges and class, not '
                         f'{", ".join(extra)}')
    return Gauge(m.get('name'), m.get('value'), m.get('min', 0), m.get('max', 0), ranges_from_input(i, m),
                 m.get('target'), css=m.get('class') or '')


def heatmap_from_input(i: int, m: dict) -> Heatmap:
    """A Heatmap from a fixture's heatmap mark: name, x and rows
    (categories, one per value), y (null for a missing value), thresholds
    and showValues. Raises ValueError for any other key and for an x or
    rows that are not categories."""
    if extra := sorted(set(m) - {'type', 'name', 'x', 'rows', 'y', 'thresholds', 'showValues'}):
        raise ValueError(f'mark {i}: a heatmap mark has only name, x, rows, y, thresholds and showValues, not '
                         f'{", ".join(extra)}')
    if 'categories' not in m.get('x', {}) or 'categories' not in m.get('rows', {}):
        raise ValueError(f'mark {i}: a heatmap mark needs x and rows on categories')
    return Heatmap(m.get('name'), x_values(m['x'], 'heatmap mark'), x_values(m['rows'], 'heatmap mark'), m.get('y') or [],
                   m.get('thresholds') or [], bool(m.get('showValues', False)))


def radar_from_input(i: int, m: dict) -> Radar:
    """A Radar from a fixture's radar mark: name, x (categories), y (null for
    a missing value) and fill. Raises ValueError for any other key and for an
    x that is not categories."""
    if extra := sorted(set(m) - {'type', 'name', 'x', 'y', 'fill'}):
        raise ValueError(f'mark {i}: a radar mark has only name, x, y and fill, not {", ".join(extra)}')
    if 'categories' not in m.get('x', {}):
        raise ValueError(f'mark {i}: a radar mark needs x on categories')
    return Radar(m.get('name'), x_values(m['x'], 'radar mark'), m.get('y') or [], bool(m.get('fill', False)))


def units_from_input(i: int, m: dict) -> Units:
    """A Units from a fixture's units mark: name, x (categories), y (null for
    a missing value), per and icon (dot by default). Raises ValueError for
    any other key and for an x that is not categories."""
    if extra := sorted(set(m) - {'type', 'name', 'x', 'y', 'per', 'icon'}):
        raise ValueError(f'mark {i}: a units mark has only name, x, y, per and icon, not {", ".join(extra)}')
    if 'categories' not in m.get('x', {}):
        raise ValueError(f'mark {i}: a units mark needs x on categories')
    return Units(m.get('name'), x_values(m['x'], 'units mark'), m.get('y') or [], m.get('per') or 0, m.get('icon') or 'dot')


FROM_INPUT = {'shape': shape_from_input, 'cells': cells_from_input, 'bins': bins_from_input, 'pie': pie_from_input,
              'funnel': parts_from_input, 'treemap': parts_from_input, 'bullet': bullet_from_input,
              'gauge': gauge_from_input, 'heatmap': heatmap_from_input, 'radar': radar_from_input,
              'units': units_from_input}


def chart_from_input(c: dict) -> Chart:
    """A Chart from a fixture's language-neutral chart description (see
    spec/conformance/README.md). It reads the README's fields (type
    "waterfall" with totals, type "box" with samples or stats and minMax,
    a dot's size (null: missing) and the chart's bubble scale (bubble:
    max, radius, label and unit, all optional),
    type "candle" with open, high, low and close, any mark's class, which
    becomes Mark.css, and the annotations: type "rulex" with x, type
    "spanx" with from and to, x-value objects like a mark's x, and type
    "spany" with numbers from and to, each with optional labels (a spany's
    at most one, its label) and class, among them, and type "shape" with
    figures, fill, over, class and at most one label: shape_from_input),
    type "cells" with x0, y0, cellSize, cols, values, thresholds, headings
    and texts (cells_from_input), type "bins" with edges and y
    (bins_from_input), type "pie" with slots, other, hole and noLabels
    (pie_from_input), types "funnel" and "treemap" (parts_from_input),
    types "bullet" and "gauge" with target and ranges (bullet_from_input,
    gauge_from_input), type "heatmap" with rows, thresholds and showValues
    (heatmap_from_input), types "radar" with fill and "units" with per and
    icon (radar_from_input, units_from_input), type "dumbbell" with symbol,
    type "diverging" with neutral, a line's points and endLabels, a dot's
    symbol and symbols, an axis's log, y.label, horizontal, plus
    x.domain (which Go's conformance runner reads too) and the fields the Node example's reader
    passes through and no fixture uses yet: type "area" with base, type
    "rule" with y and label, and the chart's stack. Raises ValueError for
    marks this renderer does not draw, and for a dot's valueTexts and
    omitMissing (markers-time), above (above-time), and a mark's classes
    and keys (dot-keys-xy, bar-keys-band, dot-keys-x) but beside symbols
    (dot-symbols-xy), and for the chart's keyOrder (keyorder-xy), which it does not read."""
    if 'keyOrder' in c:
        # keyorder-xy: this renderer writes no ko, so the client steps
        # left to right (ko is optional: spec §3.5).
        raise ValueError("a chart's keyOrder is not supported")
    marks: list = []
    for m in c.get('marks', []):
        x = m.get('x', {})
        if m.get('type') == 'rule':
            marks.append(Rule(m.get('y'), m.get('label', '')))
            continue
        if m.get('type') == 'rulex':
            marks.append(RuleX(x_values(x, 'rulex mark'), m.get('labels'), m.get('class') or ''))
            continue
        if m.get('type') == 'spanx':
            marks.append(SpanX(x_values(m.get('from', {}), 'spanx mark'), x_values(m.get('to', {}), 'spanx mark'),
                               m.get('labels'), m.get('class') or ''))
            continue
        if m.get('type') in FROM_INPUT:
            marks.append(FROM_INPUT[m['type']](len(marks), m))
            continue
        if m.get('type') == 'spany':
            labels = m.get('labels') or []
            if len(labels) > 1:
                raise ValueError(f'a spany mark has one label, not {len(labels)}')
            marks.append(SpanY(m.get('from'), m.get('to'), labels[0] if labels else '', m.get('class') or ''))
            continue
        if m.get('type') not in KINDS:
            raise ValueError(f"a {m.get('type')} mark is not supported")
        if 'valueTexts' in m or 'omitMissing' in m:
            # markers-time: this renderer lists every series in every row
            # and formats every value (both allowed by spec §3.5).
            raise ValueError("a dot's valueTexts and omitMissing are not supported")
        if 'above' in m:
            # above-time: this renderer draws every series in g.hp-marks
            # (allowed by spec §3.3).
            raise ValueError("a dot's above is not supported")
        if ('classes' in m or 'keys' in m) and not ('symbol' in m or 'symbols' in m):
            # dot-keys-xy, bar-keys-band, dot-keys-x: this renderer writes
            # no point classes, no data-hp-key, no row p and no entry
            # point keys (all optional: spec §3.3, §3.5). Only beside
            # symbols, which dot-symbols-xy is about, are they left out
            # without skipping the fixture (left_out reports them).
            raise ValueError("a mark's classes and keys are not supported")
        xs = x_values(x, f"{m.get('type')} mark")
        marks.append(Mark(m['type'], m.get('name'), xs, m.get('y', []), labels=m.get('labels'), base=m.get('base'),
                          totals=m.get('totals'), samples=m.get('samples'), stats=m.get('stats'),
                          min_max=bool(m.get('minMax', False)), open=m.get('open'), high=m.get('high'),
                          low=m.get('low'), close=m.get('close'), css=m.get('class') or '', size=m.get('size'),
                          symbol=m.get('symbol') or '', symbols=m.get('symbols'),
                          points=bool(m.get('points', False)), end_labels=bool(m.get('endLabels', False)),
                          neutral=bool(m.get('neutral', False))))
    td, xd, yd = c.get('x', {}).get('timeDomain'), c.get('x', {}).get('domain'), c.get('y', {}).get('domain')
    for name, d in (('x.timeDomain', td), ('x.domain', xd), ('y.domain', yd)):
        if d is not None and len(d) != 2:
            raise ValueError(f'{name} needs two values')
    if td and xd:
        raise ValueError('x.timeDomain and x.domain: give one')
    b = c.get('bubble') or {}
    if not isinstance(b, dict):
        raise ValueError('bubble is an object')
    return Chart(
        id=c['id'],
        title=c.get('title', ''),
        marks=marks,
        width=c.get('width', 640),
        height=c.get('height', 320),
        animate=c.get('animate', False),
        x_domain=tuple(parse_time_value(t) for t in td) if td else tuple(xd) if xd else None,
        y_domain=tuple(yd) if yd else None,
        unit=c.get('y', {}).get('unit', ''),
        y_label=c.get('y', {}).get('label', ''),
        stack=bool(c.get('stack', False)),
        horizontal=bool(c.get('horizontal', False)),
        x_log=bool(c.get('x', {}).get('log', False)),
        y_log=bool(c.get('y', {}).get('log', False)),
        bubble=Bubble(max=b.get('max', 0), radius=b.get('radius', 0), label=b.get('label', ''), unit=b.get('unit', '')),
    )


def write(path: str, text: str) -> None:
    """Write text as UTF-8 bytes, exactly: no newline translation, which on
    Windows would turn every LF into CRLF (spec §3.1 forbids raw CRs)."""
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, 'wb') as f:
        f.write(text.encode('utf-8'))


def main(argv: list[str] | None = None) -> int:
    p = argparse.ArgumentParser(description=__doc__.split('\n\n')[0])
    p.add_argument('out', help='directory to write OUT/<fixture>/... into')
    p.add_argument('--fixtures', default=FIXTURES, help='the conformance fixtures directory')
    args = p.parse_args(argv)
    for name in sorted(os.listdir(args.fixtures)):
        path = os.path.join(args.fixtures, name, 'input.json')
        if not os.path.isfile(path):
            continue
        with open(path, encoding='utf-8') as f:
            doc = json.load(f)
        note = ''
        try:
            if 'panels' in doc:  # multiples: the panels of one figure
                for i, c in enumerate(align([chart_from_input(c) for c in doc['panels']], doc.get('share', 'xy')), 1):
                    svg, table = render(c)
                    write(os.path.join(args.out, name, f'panel-{i}.svg'), svg)
                    if doc.get('table'):
                        write(os.path.join(args.out, name, f'panel-{i}-table.html'), table)
            elif 'frames' in doc:  # slide: several frames of one chart
                for frame, c in doc['frames'].items():
                    svg, _ = render(chart_from_input(c))
                    write(os.path.join(args.out, name, frame + '.svg'), svg)
            else:
                svg, table = render(chart_from_input(doc['chart']))
                note = left_out(doc['chart'])
                write(os.path.join(args.out, name, 'chart.svg'), svg)
                if doc.get('table'):
                    write(os.path.join(args.out, name, 'table.html'), table)
        except ValueError as e:
            print(f'skip {name}: {e}')
            continue
        print(f'rendered {name}{note}')
    return 0


if __name__ == '__main__':
    sys.exit(main())
