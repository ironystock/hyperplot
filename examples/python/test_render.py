"""Tests of render.py against the conformance fixtures in
spec/conformance/, and of its pipeline stages on charts no fixture has
(areas, rules, stacking, mixed marks, every x kind, waterfall, box,
candle and bubble edge cases, author classes, shapes and equal scales),
and the box summary (R-7 quartiles, Tukey's fences) on a hand-checked
table.
This is not the
checker (spec/hpcheck runs every assertion of every checks.json); it
checks the spec rules this renderer could get wrong, reading the expected
values from each fixture's checks.json where it can, and runs the
checker's universal spec checks on the charts no fixture covers.
"""

from __future__ import annotations

import dataclasses
import json
import math
import os
import re
import statistics
import sys
import unittest
import xml.etree.ElementTree as ET
from fractions import Fraction
from datetime import datetime, timedelta, timezone, tzinfo
from typing import Optional

import textwidth
from hp_wire import parse_time_value, reading
from hp_wire import epoch_ms, number, time_value
from render import (DASH, DRAWERS, MINUS, MISSING_CELL, RAMP_CLASSES, RAMP_OPACITY, SYMBOLS, TICK_GAP_X, TICK_GAP_Y, Bins, Bubble, Bullet, Cells, Chart, Figure,
                    Mark, Pie, Rule, RuleX, Shape, SpanX, SpanY, annot_list, bin_counts, bin_edges, bin_xy, bubble_fit, candle_prices, choose_mode,
                    compact, cos_sin_deg, draw_cells, draw_overlay, equal_scale, figure_extent, fnv1a, keys,
                    log10, log_domain, log_label, log_ticks, mark_list, nice_thresholds, num, plan, quantile7, ratio, render, shape_arc, shape_circle,
                    shape_line, shape_path, shape_rect, stack, stats_summary, summarize, thin_steps, value_form,
                    x_band, x_linear, x_time)
from render_el import MAX_SLICES, fill_slots, fold, label_box, place_labels, share_text
from render_el import plan as plan_el
from render_fixtures import FIXTURES, HERE, chart_from_input, left_out

sys.path.insert(0, os.path.join(HERE, '..', '..', 'spec', 'hpcheck'))
import hpcheck  # noqa: E402  (the language-neutral checker, standard library only)

SVG = '{http://www.w3.org/2000/svg}'
NUMBER = r'-?(0|[1-9][0-9]*)(\.[0-9]*[1-9])?(e[+-][1-9][0-9]*)?'  # spec §1.1
SUPPORTED = ['line-time', 'bars-band', 'empty', 'escaping', 'collisions', 'scatter-xy', 'waterfall-band', 'box-band',
             'candle-time', 'series-class', 'annotations-time', 'annotations-linear', 'bubble-xy', 'annotations-shape',
             'cells-xy', 'dot-symbols-xy', 'bins-linear', 'bins-time', 'log-y', 'log-x', 'pie-el',
             'hbar-el', 'funnel-el', 'treemap-el']
T0 = parse_time_value('2026-03-03T14:00:00Z')


def fixture(name: str) -> tuple[dict, dict]:
    with open(os.path.join(FIXTURES, name, 'input.json'), encoding='utf-8') as f:
        doc = json.load(f)
    with open(os.path.join(FIXTURES, name, 'checks.json'), encoding='utf-8') as f:
        checks = json.load(f)
    return doc, checks


def rendered(name: str) -> dict[str, tuple[str, str]]:
    """A fixture's documents as (svg, table): its chart as 'chart', or each
    frame of a fixture with frames (slide, annotations-time) by name."""
    doc, _ = fixture(name)
    charts = doc['frames'] if 'frames' in doc else {'chart': doc['chart']}
    return {n: render(chart_from_input(c)) for n, c in charts.items()}


def failed_assertions(name: str) -> list[tuple[str, bool]]:
    """The (selector, should) of every server assertion of a fixture that
    this renderer's documents fail, by the checker's own reading of
    checks.json."""
    docs = {n: hpcheck.parse_xml(svg.encode()) for n, (svg, _) in rendered(name).items()}
    if 'chart' in docs:
        docs['table'] = hpcheck.parse_table(rendered(name)['chart'][1].encode())
    return [(a['sel'], bool(a.get('should'))) for a in fixture(name)[1]['server']
            if hpcheck.check_assert(a, docs[a.get('frame') or a.get('in', 'chart')])]


def on_reference_box(name: str, frame: str = '') -> tuple[ET.Element, ET.Element]:
    """A fixture's marks as this renderer draws them on the reference's
    plot box and y domain (its layout, and so its own box, differs a
    little), and the reference: (g.hp-marks, svg), to compare path data byte for byte."""
    doc, _ = fixture(name)
    with open(os.path.join(FIXTURES, name, (frame or 'chart') + '.svg'), encoding='utf-8') as f:
        ref = ET.fromstring(f.read())
    p = plan(chart_from_input(doc['frames'][frame] if frame else doc['chart']))
    p.left, p.top, p.right, p.bottom = map(float, ref.get('data-hp-plot').split())
    p.x.bind(p.left, p.right)
    p.y.bind(p.top, p.bottom)
    p.y.y0, p.y.y1 = map(float, ref.get('data-hp-y').split()[1:])  # an automatic domain may be rounded otherwise
    for s in p.series:
        for pt in s.points:
            if pt.k is not None:
                pt.px = p.x.px(pt.x)
    marks = ''.join(f'<g>{"".join(DRAWERS[s.kind](p, s))}</g>' for s in p.series)
    return ET.fromstring(f'<g xmlns="http://www.w3.org/2000/svg">{marks}</g>'), ref


def local(el: ET.Element) -> str:
    return el.tag.rsplit('}', 1)[-1]


def tips(root: ET.Element) -> dict:
    """The parsed hp-tips payload. The XML parser decodes the text first,
    so this also proves the JSON needs no XML escaping (spec §3.5)."""
    (meta,) = [el for el in root.iter() if el.get('class') == 'hp-tips']
    return json.loads(meta.text)


class Fixtures(unittest.TestCase):
    def render(self, name: str) -> tuple[str, str, ET.Element, ET.Element]:
        """The fixture's chart, or its first frame."""
        svg, table = next(iter(rendered(name).values()))
        return svg, table, ET.fromstring(svg), ET.fromstring(table)

    def test_documents(self):
        """The root contract (spec §3.2, §3.3), safe markup (§3.6) and the
        number form of the geometry attributes (§1.1, §4.2), in every
        document (each frame of a fixture with frames)."""
        for name in SUPPORTED:
            for doc, (svg, table) in rendered(name).items():
                with self.subTest(fixture=name, doc=doc):
                    self.check_document(svg, table, 'log' if name == 'log-y' else None if name.endswith('-el') else 'linear')

    def check_document(self, svg: str, table: str, y_kind: Optional[str]):
        """test_documents' checks on one chart and its table, whose y scale is
        y_kind, or None for a chart without axes."""
        root = ET.fromstring(svg)
        self.assertNotIn('\r', svg + table)
        self.assertEqual(root.tag, SVG + 'svg')
        cid = root.get('id')
        for attr, want in {'role': 'img', 'tabindex': '0', 'data-hp': '1',
                           'aria-labelledby': cid + '-title', 'aria-describedby': cid + '-desc'}.items():
            self.assertEqual(root.get(attr), want, attr)
        self.assertIn('hp', root.get('class').split())
        first, second = list(root)[:2]
        self.assertEqual((local(first), first.get('id')), ('title', cid + '-title'))
        self.assertEqual((local(second), second.get('id')), ('desc', cid + '-desc'))
        self.assertRegex(root.get('data-hp-plot'), f'^{NUMBER}( {NUMBER}){{3}}$')
        if y_kind is None:  # spec §3.5.1: mode el has no scales
            self.assertEqual([a for a in root.attrib if a in ('data-hp-x', 'data-hp-y')], [])
        else:
            self.assertRegex(root.get('data-hp-y'), f'^{y_kind} {NUMBER} {NUMBER}$')
        for el in root.iter():
            self.assertNotIn(local(el), ('script', 'foreignObject', 'svg', 'symbol', 'use')
                             if el is not root else ())
            for attr in el.attrib:
                self.assertFalse(attr == 'style' or attr.startswith('on') or attr == 'transform',
                                 f'{local(el)} has {attr}')
        hover = [el for el in root if el.get('class') == 'hp-hover']
        self.assertEqual(len(hover), 1)

    def test_server_assertions(self):
        """The fixture's own expectations: root attributes, tips payloads
        and the ids its selectors name (FNV-1a keys, spec §4.1)."""
        for name in SUPPORTED:
            _, checks = fixture(name)
            docs = rendered(name)
            svgs = {n: svg for n, (svg, _) in docs.items()}
            trees = {n: ET.fromstring(svg) for n, svg in svgs.items()}
            if 'chart' in docs:
                trees['table'] = ET.fromstring(docs['chart'][1])
            for a in checks['server']:
                with self.subTest(fixture=name, sel=a['sel']):
                    doc = a.get('frame') or a.get('in', 'chart')
                    tree = trees[doc]
                    svg = svgs.get(doc, '')
                    if a['sel'] == 'svg':
                        for attr, want in a.get('attrs', {}).items():
                            self.assertEqual(tree.get(attr), want, attr)
                        self.assertLessEqual(set(a.get('classes', [])), set(tree.get('class').split()))
                    if 'tips' in a:
                        self.check_tips(tips(tree), a['tips'])
                    if a['sel'] != 'svg' and 'classes' in a and doc != 'table':
                        self.assertEqual(hpcheck.check_assert(a, hpcheck.parse_xml(svg.encode())), [])
                    if '#' in a['sel'] and a.get('count', 1):
                        want = re.search(r'#([\w:.-]+)', a['sel']).group(1)
                        self.assertIn(want, [el.get('id') for el in tree.iter()])

    def check_tips(self, got: dict, want: dict):
        if 'mode' in want:
            self.assertEqual(got['mode'], want['mode'])
        if 'count' in want:
            self.assertEqual(len(got['rows']), want['count'])
        if 'k' in want:
            self.assertEqual([r['k'] for r in got['rows']], want['k'])
        entries = [(e[0], e[1]) for r in got['rows'] for e in r['v']]
        if 'names' in want:
            self.assertEqual(list(dict.fromkeys(n for _, n in entries)), want['names'])
        if 'slots' in want:
            self.assertEqual([list(p) for p in dict.fromkeys(entries)], want['slots'])

    def test_ids_are_unique(self):
        for name in SUPPORTED:
            for doc, (svg, table) in rendered(name).items():
                with self.subTest(fixture=name, doc=doc):
                    for tree in (ET.fromstring(svg), ET.fromstring(table)):
                        ids = [el.get('id') for el in tree.iter() if el.get('id')]
                        self.assertEqual(len(ids), len(set(ids)))

    def test_table_matches_the_payload(self):
        """One row per payload row, in order, with the row's key as its id
        (spec §3.8, §4.1), and the en dash written for screen readers."""
        for name in ('line-time', 'bars-band', 'escaping', 'collisions', 'waterfall-band', 'box-band', 'candle-time',
                     'series-class', 'annotations-time', 'annotations-linear', 'bins-linear', 'bins-time', 'log-y', 'pie-el', 'hbar-el',
                     'funnel-el', 'treemap-el'):
            with self.subTest(fixture=name):
                _, _, root, table = self.render(name)
                rows = tips(root)['rows']
                trs = [el for el in table.iter('tr') if el.get('id')]
                cid = root.get('id')
                self.assertEqual([tr.get('id') for tr in trs], [f'{cid}-r-{k}' for k in keys(
                    r['k'] + ('\x1f' + r['ky'] if 'ky' in r else '') for r in rows)])
        _, _, _, table = self.render('bars-band')
        self.assertEqual([el.text for el in table.iter('span') if el.get('class') == 'hp-sr'], [' no data'])

    def test_escaping_round_trips(self):
        doc, _ = fixture('escaping')
        name = doc['chart']['marks'][0]['name']
        _, _, root, _ = self.render('escaping')
        self.assertEqual(root.find(SVG + 'title').text, 'Q&A <1>')
        series = [el for el in root.iter() if el.get('data-hp-series') is not None]
        self.assertEqual(series[0].get('data-hp-series'), name.replace(chr(1), ''))  # XML drops U+0001
        self.assertEqual(tips(root)['rows'][0]['v'][0][1], name)  # the JSON keeps it

    def test_slide_frames(self):
        """frame-b's overscan point (14:00) is drawn but has no row (§3.5),
        and the series keeps its id in both frames (§4.1)."""
        with open(os.path.join(FIXTURES, 'slide', 'input.json'), encoding='utf-8') as f:
            frames = json.load(f)['frames']
        a, b = (ET.fromstring(render(chart_from_input(frames[n]))[0]) for n in ('frame-a', 'frame-b'))
        self.assertEqual(b.get('data-hp-x'), 'time 1772546700000 1772548500000')
        self.assertEqual(b.get('data-hp-y'), 'linear 0 100')
        self.assertEqual(len(tips(b)['rows']), 7)
        self.assertEqual(tips(b)['rows'][0]['k'], '2026-03-03T14:05:00Z')
        sid = [el.get('id') for el in a.iter() if el.get('class', '').startswith('hp-series')]
        self.assertEqual(sid, [el.get('id') for el in b.iter() if el.get('class', '').startswith('hp-series')])
        self.assertEqual(sid, ['sl-s-9f07c3c1'])


    def test_stable_across_frames(self):
        """A fixture with frames keeps what its checks.json calls stable
        (the series' and the annotations' ids, spec §4.1) in every frame."""
        for name in ('slide', 'annotations-time', 'bins-time'):
            _, checks = fixture(name)
            roots = [hpcheck.parse_xml(svg.encode()) for svg, _ in rendered(name).values()]
            for st in checks.get('stable') or []:
                with self.subTest(fixture=name, sel=st['sel']):
                    vals = [[n.get(st['attr']) for n in hpcheck.query(root, st['sel'])] for root in roots]
                    self.assertTrue(vals[0])
                    self.assertTrue(all(v == vals[0] for v in vals), vals)


class Renderer(unittest.TestCase):
    def test_same_chart_same_bytes(self):
        doc, _ = fixture('line-time')
        self.assertEqual(render(chart_from_input(doc['chart'])), render(chart_from_input(doc['chart'])))

    def test_gaps_and_missing_values(self):
        t = [parse_time_value(f'2026-03-03T14:0{n}:00Z') for n in range(4)]
        svg, table = render(Chart('g', 'Gaps', [Mark('line', 'a', t, [1, None, 3, float('nan')]),
                                                Mark('line', None, t, [None, None, None, 4])]))
        root = ET.fromstring(svg)
        rows = tips(root)['rows']
        self.assertEqual([r['k'][11:16] for r in rows], ['14:00', '14:02', '14:03'])  # 14:01 has no value
        self.assertEqual(rows[0]['v'], [[1, 'a', '1'], [2, 'Series 2', chr(0x2013)]])
        self.assertIn('d="M', svg)
        self.assertEqual(svg.count('class="hp-line"'), 2)
        ET.fromstring(table)

    def test_narrow_charts_still_have_a_plot(self):
        t = [parse_time_value('2026-03-03T14:00:00Z'), parse_time_value('2026-03-03T14:10:00Z')]
        for w in (50, 51.5, 4096):
            with self.subTest(width=w):
                root = ET.fromstring(render(Chart('n', 'N', [Mark('line', 'a', t, [1, 2])], width=w))[0])
                left, _, right, _ = map(float, root.get('data-hp-plot').split())
                self.assertLess(left, right)

    def test_runs_without_int_is_integer(self):
        """The README promises Python 3.10, where int has no is_integer
        (added in 3.12). Every int that round() hands back here lacks it,
        so a render that calls it on an int fails on any version."""
        import builtins
        from unittest import mock

        import render as render_module

        class Int310(int):
            def is_integer(self):
                raise AttributeError("'int' object has no attribute 'is_integer'")

        def round310(v, *nd):
            r = builtins.round(v, *nd)
            return Int310(r) if type(r) is int else r

        with mock.patch.object(render_module, 'round', round310, create=True):
            for name in SUPPORTED:
                with self.subTest(fixture=name):
                    for svg, _ in rendered(name).values():
                        ET.fromstring(svg)
            for name, c in corpus().items():
                with self.subTest(chart=name):
                    ET.fromstring(render(c)[0])

    def test_rejects_what_it_cannot_draw(self):
        t = [parse_time_value('2026-03-03T14:00:00Z')]
        bad = [Chart('bad id', 'x'),
               Chart('m', 'x', [Mark('line', 'a', t, [1]), Mark('bar', 'b', ['c'], [1])]),
               Chart('n', 'x', [Mark('line', str(n), t, [1]) for n in range(9)]),
               Chart('o', 'x', [Mark('line', 'a', t, [1, 2])]),
               Chart('p', 'x', [Mark('pie', 'a', ['c'], [1])]),
               Chart('q', 'x', [Mark('bar', 'a', t, [1])]),
               Chart('r', 'x', [Mark('dot', 'a', [1, 'c'], [1, 2])]),
               Chart('s', 'x', [Mark('dot', 'a', [1], [1], labels=['a', 'b'])]),
               Chart('t', 'x', [Mark('dot', 'a', [1], [1])], x_domain=(t[0], t[0] + timedelta(1))),
               Chart('u', 'x', [Mark('line', 'a', t, [1]), 'not a mark']),
               Chart('v', 'x', [Mark('bar', 'a', ['A', 'A', 'B'], [1, 2, 3])]),  # as Go and Node
               Chart('w', 'x', [Mark('bar', 'a', ['A', None, 'B', 'A'], [1, None, 2, None])], stack=True),
               Chart('wa', 'x', [Mark('waterfall', 'a', ['A', 'B'], [1, 2], totals=[True])]),
               Chart('wb', 'x', [Mark('waterfall', 'a', ['A'], [1]), Mark('waterfall', 'b', ['B'], [1])]),
               Chart('wc', 'x', [Mark('line', 'l', ['A'], [1]), Mark('waterfall', 'a', ['A'], [1])]),
               Chart('wd', 'x', [Mark('waterfall', 'a', t, [1])]),
               Chart('we', 'x', [Mark('waterfall', 'a', ['A', 'B', 'A'], [1, 2, 3])])]
        for c in bad:
            with self.subTest(chart=c.id):
                with self.assertRaises(ValueError):
                    render(c)
        with self.assertRaisesRegex(ValueError, r"mark 0 \(bar 'a'\): category 'A' appears more than once"):
            render(bad[-7])
        with self.assertRaisesRegex(ValueError, r"mark 0 \(waterfall 'a'\): 1 totals but 2 y values"):
            render(bad[-5])
        with self.assertRaisesRegex(ValueError, r"mark 1 \(waterfall 'b'\): a chart holds at most one waterfall"):
            render(bad[-4])
        with self.assertRaisesRegex(ValueError, r"mark 1 \(waterfall 'a'\) cannot share a chart with mark 0 \(line 'l'\)"):
            render(bad[-3])
        with self.assertRaisesRegex(ValueError, r"mark 0 \(waterfall 'a'\): category 'A' appears more than once"):
            render(bad[-1])

    def test_data_never_raises(self):
        """Values beyond ±1e300 are missing, as in Go and Node, so spans and
        piles stay finite; so are values no float holds (10**400) and spans
        too small for a float step."""
        cases = {
            'huge-values': Chart('b4', 't', [Mark('bar', 'h', ['a', 'b', 'c'], [1e308, -1e308, 2])], width=400, height=200),
            'huge-line': Chart('b5', 't', [Mark('line', 'L', [0, 1, 2], [1e301, 5, 6])], width=400, height=200),
            'huge-int': Chart('hi', 't', [Mark('line', 'L', [0, 10**400, 2], [10**400, 5, 6])]),
            'huge-stack': Chart('hs', 't', [Mark('area', 'a', [0, 1], [1e300, 1]), Mark('area', 'b', [0, 1], [1e300, 1]),
                                            Rule(1e301, 'off')], stack=True),
            'huge-flat': Chart('hf', 't', [Mark('line', 'L', [0, 1], [1e300, 1e300])]),
            'tiny-span': Chart('ts', 't', [Mark('line', 'L', [0, 5e-324], [0, 5e-324])]),
            'not-numbers': Chart('nn', 't', [Mark('line', 'L', [0, 1, 2], ['3', b'4', 5])]),
        }
        for name, c in cases.items():
            with self.subTest(chart=name):
                svg, table = render(c)
                root = ET.fromstring(svg)
                ET.fromstring(table)
                for v in root.get('data-hp-y').split()[1:]:
                    self.assertLessEqual(abs(float(v)), 1e301)
        rows = tips(ET.fromstring(render(cases['huge-values'])[0]))['rows']
        self.assertEqual([r['v'][0][2] for r in rows], [chr(0x2013), chr(0x2013), '2'])
        root = ET.fromstring(render(cases['huge-line'])[0])
        self.assertEqual(root.get('data-hp-y'), 'linear 5 6')
        self.assertEqual([r['k'] for r in tips(root)['rows']], ['1', '2'])
        rows = tips(ET.fromstring(render(cases['huge-stack'])[0]))['rows']
        self.assertEqual([r['v'] for r in rows], [[[1, 'a', '1e+300'], [2, 'b', chr(0x2013)]],
                                                  [[1, 'a', '1'], [2, 'b', '1']]])


def corpus() -> dict[str, Chart]:
    """Charts no fixture covers: areas, rules, stacking, mixed marks, and
    dots and lines on every x kind, with gaps and points outside the
    domain."""
    t = [T0 + timedelta(minutes=n) for n in range(5)]
    cats = ['a', 'b', 'c']
    return {
        'area': Chart('ar', 'Area', [Mark('area', 'load', t, [1, 3, None, 2, 4])]),
        'area-base': Chart('ab', 'Band', [Mark('area', 'range', t, [5, 6, 7, 8, 9], base=[1, 2, None, 3, 4]),
                                          Mark('line', 'mid', t, [3, 4, 5, 6, 7])]),
        'stacked-areas': Chart('sa', 'Stacked', [Mark('area', 'a', t, [1, 2, 3, 4, 5]),
                                                 Mark('area', 'b', t, [2, None, 2, 2, 2])], stack=True),
        'stacked-bars': Chart('sb', 'Stacked bars', [Mark('bar', 'up', cats, [3, -2, 1]),
                                                     Mark('bar', 'down', cats, [4, -1, None]),
                                                     Mark('line', 'goal', cats, [5, 0, 2])], stack=True, unit=' ms'),
        'bars-and-dots': Chart('gd', 'Mixed', [Mark('bar', 'x', cats, [1, 2, 3]),
                                               Mark('dot', 'y', cats, [2, 1, 0], labels=['p', '', 'q<']),
                                               Mark('bar', 'z', cats, [3, 2, 1])]),
        'rules': Chart('ru', 'Rules', [Mark('line', 'v', t, [10, 20, 30, 40, 50]), Rule(45, 'target <45>'),
                                       Rule(100, 'off the chart'), Rule(float('nan'))], y_domain=(0, 60)),
        'rules-only': Chart('ro', 'Rules', [Rule(5, 'only a rule')]),
        'dots-time': Chart('dt', 'Events', [Mark('dot', 'deploys', t[:3], [1, 2, 3], labels=['v1', 'v2', ''])],
                           x_domain=(t[1], t[4])),
        'line-linear': Chart('ll', 'Linear', [Mark('line', 'f', [0, 0.5, 1, None, 2, float('nan')], [0, 1, 4, 5, 6, 7]),
                                              Mark('dot', 'obs', [0.25, 1.5], [1, 3])]),
        'line-band': Chart('lb', 'On bands', [Mark('line', 'q', ['x', 'y', 'z'], [1, None, 3])]),
        'scatter-dupes': Chart('sd', 'Dupes', [Mark('dot', 'a', [2, 2, 3, float('inf')], [1, 2, 3, 4]),
                                               Mark('dot', None, [-0.0, 1e301], [1, 2])]),
        'scatter-flat': Chart('sf', 'Flat', [Mark('dot', 'one', [7, 7], [1, 1])]),
        'no-points': Chart('np', 'Nothing yet', [Mark('line', 'a', [], []), Mark('dot', 'b', [], [])]),
        'dots-band': Chart('db', 'Dots on bands', [Mark('dot', 'a', ['x', 'y', 'x'], [1, 2, 3], labels=['', 'l', '']),
                                                   Mark('dot', 'b', ['z', 'y'], [None, 4])]),
        # Waterfalls: a skipped step between two drawn ones, an opening
        # balance and a total with a value mid-run, a pure subtotal, a
        # running total below zero with a unit and a rule, a total past
        # 1e300, and every step missing.
        'wf-skip': Chart('ws', 'Skip', [Mark('waterfall', 'flow', ['a', 'b', 'c', 'd'], [10, None, float('nan'), -4])]),
        'wf-totals': Chart('wt', 'Totals', [Mark('waterfall', 'cash', ['open', 'in', 'adj', 'sub', 'out'],
                                                 [100, 30, 5, None, 0], totals=[True, False, True, True, False])]),
        'wf-negative': Chart('wn', 'Below zero', [Mark('waterfall', 'p&l', ['q1', 'q2', 'q3', 'end'], [-20, 5.5, -10, None],
                                                       totals=[False, False, False, True]), Rule(-10, 'floor')],
                             unit=' k'),
        'wf-huge': Chart('wh', 'Huge', [Mark('waterfall', 'h', ['a', 'b', 'c'], [1e300, 1e300, -1])]),
        'wf-missing': Chart('wm', 'Missing', [Mark('waterfall', 'none', ['a', 'b'], [None, None], totals=[True, True])]),
        'wf-empty': Chart('we', 'No steps', [Mark('waterfall', None, [], [])]),
        # Author classes on lines, areas and labelled dots, one normalised.
        'classed': Chart('cl', 'Classed', [Mark('line', 'a', t, [1, 2, 3, 4, 5], css='team-a'),
                                           Mark('area', 'b', t, [2, 1, None, 3, 2], css=' x  Y_2 '),
                                           Mark('dot', 'c', t[:2], [3, 4], labels=['p', ''], css='dot-c')]),
        # Boxes: Tukey's rule with a unit, outliers on both sides and a rule;
        # whiskers to the extremes beside Tukey's; summaries with a missing
        # one, one out of order and one flat; one sample, an empty sample
        # and every value missing; more outliers than get titles; and no
        # categories at all.
        'box-tukey': Chart('bt', 'Latency', [Mark('box', 'p', ['eu', 'us', 'ap'],
                                                  samples=[[-50, 1, 2, 3, 4, 5, 6, 7, 8, 100], [1, 2, 3, 4, 7.5],
                                                           [12, 2]]), Rule(50, 'slo')], unit=' ms'),
        'box-minmax': Chart('bm', 'Spread', [Mark('box', 'tukey', cats, samples=[[1, 2, 3, 4, 5, 6, 7, 8, 9, 40]] * 3),
                                             Mark('box', 'range', cats, samples=[[1, 2, 3, 4, 5, 6, 7, 8, 9, 40]] * 3,
                                                  min_max=True)]),
        'box-stats': Chart('bs', 'Summaries', [Mark('box', 's', ['a', 'b', 'c', 'd', 'e'],
                                                    stats=[[2, 4, 5, 7, 9], None, [1, 2, None, 4, 5], [9, 7, 5, 4, 2],
                                                           [3, 3, 3, 3, 3]])]),
        'box-sparse': Chart('bp', 'Sparse', [Mark('box', 'x', cats, samples=[[7], [], [float('nan'), None, 1e301]])]),
        'box-many': Chart('bn', 'Many', [Mark('box', 'm', ['k'], samples=[[*range(1, 401), *range(10000, 10060)]])]),
        'box-none': Chart('b0', 'Nothing', [Mark('box', None, [])]),
        # Candles: with a moving average, a unit, an overscan candle, a
        # missing price, a doji and one out of order; prices below zero on a
        # linear axis with a missing x; trading days on a band axis; too
        # many to read as candlesticks (OHLC bars); one alone; history far
        # outside a fixed window; every price missing; and none at all.
        'candle-ma': Chart('cm', 'ACME', [candle('ACME', t, [10, 11, 12, 11, 10], [12, 13, 12.5, 11, 9],
                                                 [9, 10, 11, 10, 8], [11, 10.5, None, 11, 9.5]),
                                          Mark('line', 'MA', t, [10.5, 10.8, 11, 11.2, 11])],
                           width=200, unit=' $', x_domain=(t[1] - timedelta(seconds=30), t[4] + timedelta(seconds=30))),
        'candle-linear': Chart('cl', 'Below zero', [candle('p', [1, 2, 4, None, 8], [-3, -2, -1, 5, 0],
                                                           [-1, -1, 0, 6, 1], [-4, -3, -1, 4, -1],
                                                           [-2, -2.5, -1, 5, 0.5])]),
        'candle-band': Chart('cb', 'Week', [candle('w', ['Mon', 'Tue', 'Wed', 'Thu'], [5, 6, None, 6], [7, 7, 8, 9],
                                                   [4, 5, 5, 5], [6, 5, 7, 8]),
                                            Mark('line', 'avg', ['Mon', 'Tue', 'Wed', 'Thu'], [5.5, 5.5, 6, 6.5])]),
        'candle-ohlc': Chart('co', 'Narrow', [candle('n', [T0 + timedelta(minutes=n) for n in range(60)],
                                                     [10 + n % 3 for n in range(60)],
                                                     [11.5 + n % 3 for n in range(60)],
                                                     [8.5 + n % 3 for n in range(60)],
                                                     [10 + n % 3 + (1 if n % 2 else -1) for n in range(60)])],
                             width=240, height=120),
        'candle-one': Chart('c1', 'One', [candle('o', [T0], [1], [3], [0.5], [2])],
                            x_domain=(T0 - timedelta(minutes=5), T0 + timedelta(minutes=5))),
        'candle-far': Chart('cf', 'Far', [candle('f', [T0 - timedelta(days=10), T0 - timedelta(days=9), T0,
                                                       T0 + timedelta(minutes=1), T0 + timedelta(minutes=2)],
                                                 [1] * 5, [2] * 5, [0] * 5, [1.5] * 5)],
                            x_domain=(T0 - timedelta(minutes=1), T0 + timedelta(minutes=3))),
        'candle-huge': Chart('ch', 'Huge', [candle('h', [T0], [-1e300], [1e300], [-1e300], [1e300])]),
        'candle-missing': Chart('cn', 'Missing', [candle('m', t[:2], [None, 1], [2, None], [0, 0], [1, 1])]),
        'candle-none': Chart('c0', 'Nothing', [candle(None, [], [], [], [], [])]),
        # Annotations: a game chart on a fixed linear domain, with a rule
        # outside it, overlapping and short spans and one to the domain's
        # end; a sliding time window with a rule leaving it and a span
        # across its start; categories with stacked bars, a rule and a
        # target zone; and an automatic domain they widen.
        'annot-game': game(),
        'annot-time': Chart('at', 'Window', [Mark('line', 'p99', t, [10, 40, 30, 60, 50]),
                                             RuleX([t[0], t[2], t[4] + timedelta(minutes=5)], ['old', 'Deploy', 'next']),
                                             SpanX([t[0] - timedelta(minutes=2)], [t[1]], ['Maint']),
                                             SpanY(20, 45, 'SLO', css='slo')],
                            x_domain=(t[1], t[4]), animate=True, width=240, height=120),
        'annot-band': Chart('an', 'Standings', [Mark('bar', 'W', cats, [3, 4, 2]), Mark('bar', 'L', cats, [1, 0, 2]),
                                                RuleX(['b', 'zz', None], ['mid', 'gone', '']),
                                                SpanX(['a', 'c', 'b'], ['b', 'a', 'zz'], ['top two', '', '']),
                                                SpanY(0, 4, 'Wild card'), Rule(3.5, 'cut')], stack=True),
        'annot-auto': Chart('aa', 'Auto', [Mark('line', 'f', [0, 10], [1, 2]), RuleX([-5, 25]),
                                           SpanX([12, 8], [14, 1]), SpanY(-3, 0.5, css='zone low')]),
        'annot-only': Chart('ao', 'Only', [RuleX([1]), SpanY(1, 2, 'z')]),
        # Bubbles: on a sliding time window with a missing, a negative and a
        # NaN size; beside plain dots, labelled; beside a line (mode x,
        # part columns in the flat table) and beside bars (mode band); all
        # sizes zero; and clamped by a fixed max below the sizes.
        'bubbles-time': Chart('bt2', 'Load', [Mark('dot', 'req', t, [10, 40, 30, 60, 50],
                                                   size=[100, None, -5, float('nan'), 400])],
                              x_domain=(t[1], t[4]), animate=True, unit=' ms',
                              bubble=Bubble(max=400, label='Requests', unit=' req')),
        'bubbles-mixed': Chart('bm2', 'Mixed', [Mark('dot', 'big', [1, 2, 3], [1, 2, 3], size=[9, 4, 1],
                                                     labels=['a', '', 'c<']),
                                                Mark('dot', 'plain', [1.5, 2.5], [2, 1])]),
        'bubbles-line': Chart('bl', 'With a line', [Mark('line', 'trend', [0, 1, 2], [1, 2, 3]),
                                                    Mark('dot', 'obs', [0, 2], [1.5, 2.5], size=[10, 40])]),
        'bubbles-bars': Chart('bb', 'With bars', [Mark('bar', 'n', cats, [3, 1, 2]),
                                                  Mark('dot', 's', cats, [2, None, 1], size=[1, 2, 3])]),
        'bubbles-zero': Chart('bz', 'Zero', [Mark('dot', 'z', [1, 2], [1, 2], size=[0, 0])]),
        'bubbles-clamped': Chart('bc', 'Clamped', [Mark('dot', 'c', [1, 2, 3], [1, 2, 3], size=[1, 100, 400])],
                                 width=240, height=120, bubble=Bubble(max=1, radius=10)),
        # Symbols: every one, labelled, with '' and 'circle' among them, on
        # a series drawn as one; and beside a line (mode x), on a band axis.
        'symbols': Chart('sy', 'Symbols', [Mark('dot', 'a', [1, 2, 3, 4, 5, 6, 7], [1, 2, 3, 4, 5, None, 7],
                                                labels=['p', '', 'q', '', '', '', 'r'], symbol='triangle',
                                                symbols=['', 'circle', 'x', 'square', 'diamond', 'x', 'triangle-down']),
                                           Mark('dot', 'b', [1, 2], [2, 1], symbol='circle', css='own')]),
        'symbols-line': Chart('sl', 'Events', [Mark('line', 'v', cats, [1, 2, 3]),
                                               Mark('dot', 'e', cats, [1, None, 2], symbol='x')]),
        # Bins: beside a line, a rule and symbols; several side by side, in
        # wide and in narrow intervals; stacked with values below zero, on a
        # sliding window with an overscan bucket; days; every value
        # missing; one interval below zero; and no intervals, alone and
        # beside a line.
        'bins-mixed': Chart('hm', 'Times', [Bins('n', [0, 10, 20, 30], [1, 5, 2]),
                                            Mark('line', 'fit', [5, 15, 25, 31], [2, 4, 3, 1]),
                                            Mark('dot', 'goal', [12, 25], [4, None], symbol='x', labels=['p', '']),
                                            RuleX([12], ['p50'])], unit=' req'),
        'bins-grouped': Chart('hg', 'Two', [Bins('A', [0, 5, 10, 15], [1, 6, 4], css='own'),
                                            Bins('B', [0, 5, 10, 15], [3, None, 0])]),
        'bins-narrow': Chart('hn', 'Many', [Bins('A', range(401), [n % 7 for n in range(400)]),
                                            Bins('B', range(401), [n % 5 for n in range(400)])]),
        'bins-stacked': Chart('hs', 'Traffic', [Bins('ok', t, [3, 4, None, 5]), Bins('bad', t, [2, 0, 1, 1]),
                                                Bins('lost', t, [-3, -1, 0, -2])], stack=True, animate=True,
                              x_domain=(t[1], t[4])),
        'bins-days': Chart('hd', 'Days', [Bins('d', [T0.replace(hour=0) + timedelta(days=n) for n in range(4)],
                                               [1, 2, 3])]),
        'bins-missing': Chart('hx', 'Missing', [Bins('b', [0, 5, 10], [None, float('inf')])]),
        'bins-negative': Chart('hv', 'Below', [Bins(None, [-20, -10], [-3])]),
        'bins-none': Chart('h0', 'Nothing', [Bins('b', [])]),
        'bins-none-yet': Chart('h1', 'Nothing yet', [Bins('b', [3]), Mark('line', 'l', [1, 2], [1, 2])]),
        # Log axes: every mark that may stand on a log y, with values at or
        # below zero among them; annotations reaching there on both axes;
        # areas on a log x; symbols and bubbles on both; and nothing left.
        'log-lines': Chart('gl', 'Latency', [Mark('line', 'p99', t, [0.004, 0, 30, None, 1700]), Rule(0, 'zero'),
                                             Rule(100, 'slo')], y_log=True, animate=True),
        'log-boxes': Chart('gb', 'Boxes', [Mark('box', 'b', cats, samples=[[0, 1, 2, 3, 400], [-1, 0], [5, 6, 7]]),
                                           Mark('box', 's', cats, stats=[[0, 1, 2, 3, 4], [1, 2, 3, 40, 500], None])],
                           y_log=True),
        'log-candles': Chart('gc', 'Candles', [candle('c', t[:4], [5, 5, 5, 5], [9, 90, 9, 1], [2, 1, 0, 0],
                                                      [6, 60, 6, 6]), Mark('line', 'ma', t, [5, 50, -1, 6, 7])], y_log=True),
        'log-annots': Chart('ga', 'Annotations', [
            Mark('line', 'a', [1, 100], [1, 100]), Rule(-3), RuleX([0, 10, -2], ['none', 'ten', 'minus']),
            SpanX([0, -4, 5], [4, -1, 20]), SpanY(-1, 5, 'low'), SpanY(-1, 0, 'gone')], x_log=True, y_log=True),
        'log-areas': Chart('gr', 'Areas', [Mark('area', 'a', [0, 1, 10, 100], [9, 1, 2, 3]),
                                           Mark('area', 'b', [1, 10, 100], [4, 5, 6])], stack=True, x_log=True),
        'log-symbols': Chart('gs', 'Symbols', [Mark('dot', 'd', [1, 10, 0, 100, 1000], [2, 0, 5, 30, 400],
                                                    symbols=['x', 'square', 'triangle', 'diamond', 'triangle-down'])],
                             x_log=True, y_log=True),
        'log-bubbles': Chart('gu', 'Bubbles', [Mark('dot', 'd', [1, 30, 1000, 0], [1, 50, 100, 5],
                                                    size=[100, 20, 100, 1])], x_log=True, y_log=True,
                             bubble=Bubble(radius=30)),
        'log-nothing': Chart('gn', 'Nothing', [Mark('dot', 'd', [0, -2], [1, 1]), Mark('line', 'l', [1, 2], [0, -1])],
                             x_log=True, y_log=True),
        # Pies: none, all missing, all 0, a slice of 0% and one of 100%, a
        # missing size, the cap with Other in the middle, names that are
        # empty, long or markup, and short charts whose labels stand in columns.
        'pie-empty': Chart('pe', 'None yet', [Pie('Spend', [], [])]),
        'pie-missing': Chart('pm', 'Missing', [Pie('Spend', ['a', 'b'], [None, -1], hole=0.5)]),
        'pie-zeros': Chart('pz', 'Zeros', [Pie('', ['a', 'b', 'c'], [0, 0, 0], other='a')], unit=' k'),
        'pie-whole': Chart('pw', 'Whole', [Pie('Spend', ['a', 'b'], [5, 0])]),
        'pie-ring': Chart('pr', 'Ring', [Pie('Spend', ['a'], [1e300], hole=0.9, no_labels=True)], width=120, height=60),
        'pie-gap': Chart('pg', 'Gap', [Pie('Spend', ['a', 'b', 'c'], [3, math.nan, 1], hole=0.4)], animate=True),
        'pie-full': Chart('pf', 'Full', [Pie('Errors', ['Upstream connection refused', '', 'Rest', '<b>&"', 'e\x01\r', '日本'],
                                             [1, 1e-9, 5, 1, 1, 100], other='Rest', css='mine')], width=240, height=120),
        # Shapes: a rink under shots with equal scales and no axis line
        # (the plot shortened), its right half (narrowed), a rink before
        # the first shot, shapes alone on automatic domains, and shapes
        # beside a sliding line with a rule.
        'shapes-rink': rink('sr'),
        'shapes-half': rink('sh', x_domain=(0, 100)),
        'shapes-first': rink('sf', shots=([], [])),
        'shapes-only': Chart('so', 'Only', [Shape([shape_circle(0, 0, 5), shape_line(-8, 2, 8, 2)], fill=True,
                                                  css='ice', label='Drawn over a circle')]),
        'shapes-live': Chart('sl', 'Live', [Mark('line', 'p', [0, 10, 20, 30], [1, 3, 2, 4]),
                                            Shape([shape_rect(5, 0.5, 25, 3.5, 2), shape_arc(15, 2, 1, 0, 270)]),
                                            RuleX([15], ['mid'])], x_domain=(5, 30), animate=True),
        # Cells: binned shots on a rink under its lines (over) with the
        # shots on top, equal scales; cells alone on automatic domains,
        # with a missing value and a rule; cells none of which has a
        # value; a grid with no values yet; and an overlay alone beside
        # dots, its shape drawing nothing.
        'cells-rink': cell_rink('cr'),
        'cells-only': Chart('co', 'Rates', [Cells('rate', 0, 0, 5, 3, [0.1, None, 0.3, 0.45, 0.2, 0.05],
                                                  [0.1, 0.2, 0.4], css='rate'), Rule(4, 'cap')]),
        'cells-missing': Chart('cm', 'Missing', [Cells('n', 0, 0, 1, 2, [None, float('nan')], [1]),
                                                 Mark('dot', 'd', [], [])]),
        'cells-none': Chart('cn', 'None', [Cells('n', 0, 0, 1, 4, [], [1, 2])], x_domain=(0, 4), y_domain=(0, 2)),
        'cells-overlay': Chart('ov', 'Over', [Mark('dot', 'd', [1, 2], [1, 2]),
                                              Shape([shape_circle(0, 0, -1)], over=True)]),
    }


def rink(cid: str, x_domain: tuple = (-100, 100), shots: tuple = ([-60, -20, 35, 77], [10, -30, 5, 22])) -> Chart:
    """A 200 × 85 ft rink under shots, as Go's shapes_rink golden draws
    it: equal scales, no x axis line, a filled sheet of ice, the boards,
    the red and blue lines in two marks and the centre circle. 640 × 320
    is the y branch of equal_scale; x_domain (0, 100) is the x branch."""
    return Chart(cid, 'Shots', [
        Mark('dot', 'Shots', shots[0], shots[1]),
        Shape([shape_rect(-100, -42.5, 100, 42.5, 28)], fill=True, css='ice'),
        Shape([shape_rect(-100, -42.5, 100, 42.5, 28)], css='boards', label='Drawn over a hockey rink'),
        Shape([shape_line(0, -42.5, 0, 42.5), shape_line(-89, -42.5, -89, 42.5), shape_line(89, -42.5, 89, 42.5)],
              css='red'),
        Shape([shape_line(-25, -42.5, -25, 42.5), shape_line(25, -42.5, 25, 42.5)], css='blue'),
        Shape([shape_circle(0, 0, 15)], css='blue'),
    ], x_domain=x_domain, y_domain=(-42.5, 42.5), equal_scale=True, x_no_line=True)


def cell_rink(cid: str, values: Optional[list] = None, **kw) -> Chart:
    """Goals per shot in 25 ft cells over a 200 × 85 ft rink (8 × 4 cells,
    the top row past the boards, clipped): the ice
    under the cells, the boards and the centre line over them (over), and
    shots over the cells, equal scales and no x axis line, as Go's
    cells_rink golden."""
    shots = ([-60, -20, 35, 77], [10, -30, 5, 22])
    goals = bin_xy(shots[0][:2], shots[1][:2], -100, -42.5, 25, 8, 4)  # the first two shots scored
    rates = values if values is not None else ratio(goals, bin_xy(*shots, -100, -42.5, 25, 8, 4), 1)
    return Chart(cid, 'Shots', [
        Shape([shape_rect(-100, -42.5, 100, 42.5, 28)], fill=True, css='ice'),
        Cells('Rate', -100, -42.5, 25, 8, rates, [0.5, 1], format=lambda v: f'{v:.0%}'),
        Mark('dot', 'Shots', *shots),
        Shape([shape_rect(-100, -42.5, 100, 42.5, 28), shape_line(0, -42.5, 0, 42.5)], css='lines', over=True),
    ], x_domain=(-100, 100), y_domain=(-42.5, 42.5), equal_scale=True, x_no_line=True, **kw)


def game(**kw) -> Chart:
    """Puckdelta's game chart: cumulative goals over a 65-minute game, the
    periods' ends, power plays of two teams (one short, one overlapping)
    and overtime, and a rule past the domain."""
    return Chart('gm', 'Game', [Mark('line', 'goals', [0, 10, 20, 30, 40, 50, 60, 65], [0, 1, 1, 2, 3, 3, 4, 4]),
                                RuleX([20, 40, 60, 70], ['2nd', '3rd', 'OT', 'far'], css='period'),
                                SpanX([4.2, 31.0, 46.0], [6.2, 33.0, 47.3], css='pp-edm'),
                                SpanX([32.1], [34.1], css='pp-tor'), SpanX([60], [65])],
                 width=240, height=120, x_domain=(0, 65), **kw)


def candle(name, xs, o, h, lo, c) -> Mark:
    """A candle series from its four price lists."""
    return Mark('candle', name, xs, open=o, high=h, low=lo, close=c)


def py(root: ET.Element, v: float) -> float:
    """Where y value v lands, through the root's geometry attributes."""
    _, top, _, bottom = map(float, root.get('data-hp-plot').split())
    kind, y0, y1 = root.get('data-hp-y').split()
    y0, y1 = float(y0), float(y1)
    if kind == 'log':
        v, y0, y1 = math.log10(v), math.log10(y0), math.log10(y1)
    return bottom - (v - y0) / (y1 - y0) * (bottom - top)


def by_id(root: ET.Element, i: str) -> ET.Element:
    (el,) = [el for el in root.iter() if el.get('id') == i]
    return el


def bar_box(el: ET.Element) -> tuple[float, float, float, float]:
    """(x, base, top, right) of a bar path M{x},{base}V{top}H{right}V{base}Z."""
    m = re.fullmatch(r'M([^,]+),([^V]+)V([^H]+)H([^V]+)V[^Z]+Z', el.get('d'))
    return tuple(map(float, m.groups()))


class Stages(unittest.TestCase):
    """The pipeline stages on their own."""

    def test_choose_mode(self):
        """The mode rule of spec §3.5."""
        for kinds, want in [(set(), 'x'), ({'line'}, 'x'), ({'area'}, 'x'), ({'dot'}, 'xy'),
                            ({'line', 'dot'}, 'x'), ({'area', 'dot'}, 'x'), ({'bar'}, 'band'),
                            ({'bar', 'line', 'dot', 'area'}, 'band'), ({'waterfall'}, 'band')]:
            with self.subTest(kinds=sorted(kinds)):
                self.assertEqual(choose_mode(kinds), want)
                self.assertEqual(choose_mode(kinds, horizontal=True), 'el')

    def edges(self, marks, x, on=True):
        series = mark_list(marks, x)
        stack(series, on)
        return [[(p.lo, p.hi) for p in s.points] for s in series]

    def test_stack_bars(self):
        """Bars stack by category, positive and negative values apart; a
        missing value adds nothing; a pile beyond ±1e300 is not plotted and
        adds nothing. (plan() rejects a category twice in one series.)"""
        x = x_band(['a', 'b'])
        marks = [Mark('bar', 'A', ['a', 'b'], [3, -2]), Mark('bar', 'B', ['a', 'b'], [4, -1]),
                 Mark('bar', 'C', ['b', 'a'], [5, None]), Mark('bar', 'D', ['b'], [1e300]),
                 Mark('bar', 'E', ['b'], [1e300]), Mark('bar', 'F', ['b'], [1])]
        self.assertEqual(self.edges(marks, x), [[(0, 3), (0, -2)], [(3, 7), (-2, -3)], [(0, 5), (None, None)],
                                                [(5, 5 + 1e300)], [(None, None)], [(5 + 1e300, 6 + 1e300)]])
        self.assertEqual(self.edges(marks, x, on=False), [[(0, 3), (0, -2)], [(0, 4), (0, -1)],
                                                          [(0, 5), (None, None)], [(0, 1e300)], [(0, 1e300)],
                                                          [(0, 1)]])

    def test_stack_areas(self):
        """Areas stack on earlier areas by x key; a series never stacks on
        itself (a repeated x keeps its last total for the next series); a
        missing value adds nothing; lines never stack."""
        t = [T0 + timedelta(minutes=n) for n in range(3)]
        x = x_time((t[0], t[2]), T0.tzinfo, '%H')
        marks = [Mark('area', 'A', t, [1, 2, None]), Mark('area', 'B', t, [10, 20, 30]),
                 Mark('line', 'L', t, [5, 5, 5]), Mark('area', 'D', [t[0], t[0]], [1, 2]),
                 Mark('area', 'E', [t[0]], [1])]
        self.assertEqual(self.edges(marks, x), [[(0, 1), (0, 2), (None, None)],
                                                [(1, 11), (2, 22), (0, 30)],
                                                [(None, 5), (None, 5), (None, 5)],
                                                [(11, 12), (11, 13)], [(13, 14)]])

    def test_area_base(self):
        """Unstacked, an area spans its base (or zero) to its value; a
        point without a base is not plotted. Stacked, the base is ignored,
        a missing base value included (as in Go: Area.Base)."""
        x = x_linear((0, 2))
        marks = [Mark('area', 'A', [0, 1, 2], [5, 6, 7], base=[1, None, 2]), Mark('area', 'B', [0], [3])]
        self.assertEqual(self.edges(marks, x, on=False), [[(1, 5), (None, None), (2, 7)], [(0, 3)]])
        self.assertEqual(self.edges(marks, x), [[(0, 5), (0, 6), (0, 7)], [(5, 8)]])

    def test_stacked_area_with_a_missing_base(self):
        """The review's area-stacked-base-missing case: the tips and the
        table show u's value at x 1, as Go and Node do."""
        c = Chart('a8', 't', [Mark('area', 'u', [0, 1, 2], [1, 2, 3], base=[0, None, 0]),
                              Mark('area', 'v', [0, 1, 2], [1, 1, 1])], width=400, height=200, stack=True)
        svg, table = render(c)
        rows = tips(ET.fromstring(svg))['rows']
        self.assertEqual(rows[1]['v'], [[1, 'u', '2'], [2, 'v', '1']])
        self.assertIn('<th scope="row">1</th><td>2</td><td>1</td>', table)

    def test_repeated_x(self):
        """Several points of one series at one x: the tip and the table
        cell list every value, joined by ', ', as Go and Node do, and a
        dot's labels there follow its series name."""
        c = Chart('b1', 't', [Mark('line', 's', [1, 2, 3], [1, 5, 3]),
                              Mark('line', 'r', [1, 2, 2, 3], [1, 4, 5, 3])], width=400, height=200)
        svg, table = render(c)
        rows = tips(ET.fromstring(svg))['rows']
        self.assertEqual(rows[1]['v'], [[1, 's', '5'], [2, 'r', '4, 5']])
        self.assertIn('<th scope="row">2</th><td>5</td><td>4, 5</td>', table)
        c = Chart('d', 't', [Mark('line', 'l', [1, 2], [0, 0]),
                             Mark('dot', 'p', [2, 2, 2], [1, 2, None], labels=['a', '', 'c'])])
        svg, table = render(c)
        self.assertEqual(tips(ET.fromstring(svg))['rows'][1]['v'][1], [2, 'p · a', '1, 2'])
        self.assertIn('<td>a</td><th scope="row">2</th><td>0</td><td>1, 2</td>', table)

    def test_dash_labels(self):
        """A dot's label or a series name that is itself a dash is written
        as a missing value is (spec §3.8), as Go's TestDashNames has it."""
        for text in (DASH, f' {DASH} ', f'{DASH}\x01', f'\ufffe {DASH}', f'\x85{DASH}'):
            a, b = Mark('dot', text, [1, 2], [1, 2], labels=[text, '']), Mark('dot', 'b', [1, 2], [2, 3])
            for marks in ([a], [a, b], [a, Mark('line', 'l', [1, 2], [2, 3])]):
                with self.subTest(text=text, marks=len(marks), kind=marks[-1].kind):
                    svg, table = render(Chart('d', 't', marks))
                    self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])
                    self.assertIn('<span class="hp-sr"> no data</span>', table)

    def test_unnamed_series(self):
        """No name and '' are both unnamed, as in Go: 'Series N' for
        display, '#index' for the key."""
        for name in (None, ''):
            with self.subTest(name=name):
                svg, table = render(Chart('u', 't', [Mark('line', 'a', [1, 2], [1, 2]), Mark('line', name, [1, 2], [2, 3])]))
                root = ET.fromstring(svg)
                g = [el for el in root.iter() if 'hp-series' in el.get('class', '').split()][1]
                self.assertEqual((g.get('id'), g.get('data-hp-series')), ('u-s-' + keys(['a', '#1'])[1], 'Series 2'))
                self.assertIn('<th scope="col">Series 2</th>', table)

    def test_x_linear(self):
        """Keys are the number form (§1.1), a degenerate domain is widened
        (§4.2), and non-finite or huge values are not plottable."""
        x = x_linear((1, 3))
        self.assertEqual([x.key(v) for v in (2, 2.0, -0.0, 0.1, 1e21, 1.5e-7)], ['2', '2', '0', '0.1', '1e+21', '1.5e-7'])
        d0, d1 = x_linear((7, 7)).domain
        self.assertTrue(6 < d0 < 7 < d1 < 8)
        self.assertEqual(x_linear((0, 0)).domain, (-1, 1))
        self.assertEqual([x_linear.valid(v) for v in (0, -1e300, 1e301, float('nan'), float('inf'), None, 10**400)],
                         [True, True, False, False, False, False, False])
        with self.assertRaises(ValueError):
            x_linear((3, 1))

    def test_x_linear_nices_the_data_extent(self):
        """The data's extent widens to whole tick steps once bound, as in
        Node (the review's line-linear case at width 400: 0.5 to 7 gives 0
        to 8, as in Go and Node); a given domain is used exactly."""
        c = Chart('a2', 't', [Mark('line', 'L', [0.5, 1, 2.25, 7], [1, 2, 3, 4]), Mark('line', None, [1, 3], [2, 2])],
                  width=400, height=200)
        self.assertEqual(ET.fromstring(render(c)[0]).get('data-hp-x'), 'linear 0 8')
        c.x_domain = (0.5, 7)
        self.assertEqual(ET.fromstring(render(c)[0]).get('data-hp-x'), 'linear 0.5 7')

    def test_stacked_tips_show_own_values(self):
        """Tips and the table read each series' own value, not the pile."""
        svg, table = render(corpus()['stacked-bars'])
        rows = tips(ET.fromstring(svg))['rows']
        self.assertEqual(rows[0]['v'], [[1, 'up', '3 ms'], [2, 'down', '4 ms'], [3, 'goal', '5 ms']])
        self.assertEqual(rows[2]['v'][1], [2, 'down', chr(0x2013)])
        self.assertIn('<td>4 ms</td>', table)

    def test_fixture_reader_extras(self):
        """chart_from_input takes what no fixture uses yet but the Node
        reader passes through (area with base, rule, stack) and x.domain,
        which Go's runner reads; a domain of the wrong length, or both x
        domains, is an error."""
        c = {'id': 'fx', 'title': 'Extras', 'stack': True, 'x': {'domain': [-1, 9]},
             'marks': [{'type': 'area', 'name': 'a', 'x': {'floats': [0, 1]}, 'y': [1, 2], 'base': [0, None]},
                       {'type': 'area', 'name': 'b', 'x': {'floats': [0, 1]}, 'y': [1, 1]},
                       {'type': 'rule', 'y': 2.5, 'label': 'goal'}]}
        chart = chart_from_input(c)
        self.assertTrue(chart.stack)
        svg, _ = render(chart)
        root = ET.fromstring(svg)
        self.assertEqual(root.get('data-hp-x'), 'linear -1 9')
        self.assertEqual(len([el for el in root.iter() if el.get('class') == 'hp-rule']), 1)
        self.assertIn('>goal</text>', svg)
        self.assertEqual(tips(root)['rows'][1]['v'], [[1, 'a', '2'], [2, 'b', '1']])  # stacked: base ignored
        for bad in ({'x': {'domain': [1]}}, {'y': {'domain': [0, 1, 2]}},
                    {'x': {'domain': [0, 1], 'timeDomain': ['2026-03-03T14:00:00Z', '2026-03-03T14:01:00Z']}}):
            with self.subTest(bad=bad):
                with self.assertRaises(ValueError):
                    chart_from_input({'id': 'fx', 'marks': [], **bad})

    def test_fixture_reader_skips(self):
        """The fixtures whose dot or chart sets what this renderer does
        not read are skipped: markers-time (valueTexts, omitMissing),
        above-time (above, every frame), dot-keys-xy (classes, keys),
        bar-keys-band and dot-keys-x (keys) and keyorder-xy (the chart's
        keyOrder)."""
        cases = [('markers-time', fixture('markers-time')[0]['chart'], 'valueTexts and omitMissing')]
        cases += [('above-time ' + n, c, 'above') for n, c in fixture('above-time')[0]['frames'].items()]
        cases += [(name, fixture(name)[0]['chart'], 'classes and keys') for name in ('dot-keys-xy', 'bar-keys-band', 'dot-keys-x')]
        cases += [('keyorder-xy', fixture('keyorder-xy')[0]['chart'], 'keyOrder')]
        cases += [('a mark nobody draws', {'id': 'f', 'marks': [{'type': 'sunburst'}]}, 'a sunburst mark is not supported')]
        for name, c, want in cases:
            with self.subTest(name):
                with self.assertRaisesRegex(ValueError, want):
                    chart_from_input(c)


class Drawers(unittest.TestCase):
    """Each drawer, through render(), and the spec checks on every chart no
    fixture covers."""

    def test_spec_checks(self):
        """hpcheck's universal checks (spec MUSTs), on the chart and its
        table, and the same bytes on a second render."""
        for name, c in corpus().items():
            with self.subTest(chart=name):
                svg, table = render(c)
                self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])
                self.assertEqual(render(c), (svg, table))

    def test_area(self):
        """One closed subpath per run of two or more points, the line on
        top, and an end dot; a lone point between gaps encloses nothing."""
        root = ET.fromstring(render(corpus()['area'])[0])
        (area,) = [el for el in root.iter() if el.get('class') == 'hp-area']
        self.assertEqual((area.get('d').count('M'), area.get('d').count('Z')), (2, 2))
        self.assertEqual(area.get('fill'), 'currentColor')
        self.assertEqual(len([el for el in root.iter() if el.get('class') == 'hp-line']), 1)
        self.assertEqual(len([el for el in root.iter() if (el.get('class') or '').startswith('hp-end')]), 1)
        self.assertTrue(root.get('data-hp-y').startswith('linear 0 '))  # areas include zero
        lone = render(Chart('lo', 'Lone', [Mark('area', 'a', [1, 2, 3, 4, 5], [1, None, 2, None, None])]))[0]
        self.assertIn('class="hp-area" d=""', lone)

    def test_stacked_area_edges(self):
        """A stacked area's top edge is the pile; its line runs along it."""
        root = ET.fromstring(render(corpus()['stacked-areas'])[0])
        lines = [el.get('d') for el in root.iter() if el.get('class') == 'hp-line']
        first_b = re.match(r'M[^,]+,([0-9.]+)', lines[1]).group(1)
        self.assertAlmostEqual(float(first_b), py(root, 3), places=1)  # 1 + 2

    def test_stacked_bars(self):
        """Stacked bars share one x per category; positives stack upward
        from zero and negatives downward from zero, apart, with a 2 px gap
        between segments."""
        root = ET.fromstring(render(corpus()['stacked-bars'])[0])
        x, cat = x_band(['a', 'b', 'c']), lambda c: x.cat_keys[c]
        s = dict(zip(['up', 'down'], keys(['up', 'down', 'goal'])))
        box = {(n, c): bar_box(by_id(root, f'sb-b-{s[n]}-{cat(c)}')) for n in s for c in 'ab'}
        self.assertEqual(box['up', 'a'][0], box['down', 'a'][0])
        for (n, c), lo, hi in [(('up', 'a'), 0, 3), (('down', 'a'), 3, 7), (('up', 'b'), 0, -2), (('down', 'b'), -2, -3)]:
            with self.subTest(bar=(n, c)):
                _, base, top, _ = box[n, c]
                gap = 0 if lo == 0 else 2 if hi > lo else -2
                self.assertAlmostEqual(top, py(root, hi), places=1)
                self.assertAlmostEqual(base, py(root, lo) - gap, places=1)
        self.assertEqual(root.get('data-hp-y'), 'linear -5 10')
        self.assertEqual(tips(root)['mode'], 'band')

    def test_grouped_bars_count_bar_series_only(self):
        """Dots on a band chart sit at band centres and take no bar slot:
        the two bar series share each band."""
        root = ET.fromstring(render(corpus()['bars-and-dots'])[0])
        t = tips(root)
        sk = dict(zip(['x', 'y', 'z'], keys('xyz')))
        ck = x_band(['a']).cat_keys['a']
        bx, bz = bar_box(by_id(root, f'gd-b-{sk["x"]}-{ck}')), bar_box(by_id(root, f'gd-b-{sk["z"]}-{ck}'))
        self.assertAlmostEqual(bz[0] - bx[0], bx[3] - bx[0] + 2, places=1)
        self.assertAlmostEqual((bx[0] + bz[3]) / 2, t['xs'][0], places=1)
        dots = [el for el in root.iter() if el.get('class') == 'hp-dot']
        self.assertEqual([float(d.get('cx')) for d in dots], t['xs'])
        self.assertEqual([d.find(SVG + 'title').text for d in dots], ['y · p · a: 2', 'y · b: 1', 'y · q< · c: 0'])
        labels = [el.text for el in root.iter() if el.get('class') == 'hp-label hp-dot-label']
        self.assertEqual(labels, ['p', 'q<'])
        self.assertEqual(t['rows'][0]['v'][1], [2, 'y · p', '2'])  # a label follows its series name

    def test_rules(self):
        """Rules sit between the y axis and the labels, inside the y domain
        only, and are not series: no slot, legend or hover row."""
        root = ET.fromstring(render(corpus()['rules'])[0])
        kids = [el.get('class') for el in root]
        self.assertLess(kids.index('hp-axis hp-axis-y'), kids.index('hp-rules'))
        self.assertLess(kids.index('hp-rules'), kids.index('hp-labels'))
        (g,) = [el for el in root if el.get('class') == 'hp-rules']
        (line,) = g.iter(SVG + 'line')
        self.assertAlmostEqual(float(line.get('y1')), py(root, 45), places=1)
        self.assertEqual([el.text for el in g.iter(SVG + 'text')], ['target <45>'])
        self.assertNotIn('hp-legend', kids)
        self.assertEqual(len(tips(root)['rows'][0]['v']), 1)
        only = ET.fromstring(render(corpus()['rules-only'])[0])
        _, y0, y1 = only.get('data-hp-y').split()
        self.assertTrue(float(y0) <= 5 <= float(y1))  # a rule widens an automatic domain
        many = Chart('m', 'Eight and a rule', [Mark('line', str(n), [T0], [n]) for n in range(8)] + [Rule(1)])
        self.assertEqual(len(re.findall('class="hp-series ', render(many)[0])), 8)

    def test_dots_on_time(self):
        """Mode xy on a time axis: a point before the domain is drawn
        (clipped) but has no point, row or table row (§3.5)."""
        svg, table = render(corpus()['dots-time'])
        root = ET.fromstring(svg)
        t = tips(root)
        self.assertEqual(t['mode'], 'xy')
        self.assertTrue(root.get('data-hp-x').startswith('time '))
        self.assertEqual([r['k'] for r in t['rows']], ['2026-03-03T14:01:00Z', '2026-03-03T14:02:00Z'])
        self.assertEqual(t['rows'][0]['t'], 'v2 · 14:01:00')
        self.assertEqual(svg.count('class="hp-dot"'), 3)
        self.assertEqual(table.count('<tr id='), 2)

    def test_dots_on_bands(self):
        """Only dots over categories: mode xy on data-hp-x="band", every
        plotted point a row, keyed by its category."""
        svg, table = render(corpus()['dots-band'])
        root = ET.fromstring(svg)
        t = tips(root)
        self.assertEqual((t['mode'], root.get('data-hp-x')), ('xy', 'band'))
        self.assertEqual([r['k'] for r in t['rows']], ['x', 'y', 'x', 'y'])
        self.assertEqual(t['rows'][1]['t'], 'l · y')
        self.assertIsNone(root.find(f'.//{SVG}rect[@class="hp-band-hl"]'))
        self.assertEqual(table.count('<tr id='), 4)

    def test_lines_on_linear_and_band(self):
        """Lines on a linear axis skip points with a missing x, rows hold
        every x with a value (dots included), and a line on bands is mode
        x over the band centres."""
        root = ET.fromstring(render(corpus()['line-linear'])[0])
        self.assertEqual(root.get('data-hp-x'), 'linear 0 2')
        t = tips(root)
        self.assertEqual([r['k'] for r in t['rows']], ['0', '0.25', '0.5', '1', '1.5', '2'])
        (line,) = [el.get('d') for el in root.iter() if el.get('class') == 'hp-line']
        self.assertEqual((line.count('M'), line.count('L')), (1, 3))
        band = ET.fromstring(render(corpus()['line-band'])[0])
        self.assertEqual(band.get('data-hp-x'), 'band')
        self.assertEqual([r['k'] for r in tips(band)['rows']], ['x', 'z'])
        self.assertIsNone(band.find(f'.//{SVG}rect[@class="hp-band-hl"]'))

    def test_point_table(self):
        """One row per plotted point; row ids come from one key set per
        series, so a repeated x gets '#1'; -0 is keyed 0; inf and values
        past 1e300 are not plotted."""
        svg, table = render(corpus()['scatter-dupes'])
        t = tips(ET.fromstring(svg))
        self.assertEqual([r['k'] for r in t['rows']], ['2', '2', '3', '0'])
        a, unnamed = keys(['a', '#1'])
        rows = [f'sd-r-{a}-{k}' for k in keys(['2', '2', '3'])] + [f'sd-r-{unnamed}-{keys(["0"])[0]}']
        self.assertEqual(re.findall(r'<tr id="([^"]+)"', table), rows)
        self.assertIn('<th scope="col">Series</th><th scope="col">X</th><th scope="col">Y</th>', table)
        flat = ET.fromstring(render(corpus()['scatter-flat'])[0])
        _, d0, d1 = flat.get('data-hp-x').split()
        self.assertTrue(float(d0) < 7 < float(d1))  # a degenerate domain is widened (§4.2)


    def test_far_outside_the_domain(self):
        """A value whose pixel would overflow a float, 1e300 over a tiny
        domain, is drawn at the edge of ±1e6 px, as in Go, by every mark."""
        v, abc, xs = [1, 1e300, -1e300], ['a', 'b', 'c'], [0, 1, 2]
        two = [[2, 3, 1e300], [2, 3, -1e300]]
        marks = {'line': [Mark('line', 's', xs, v)], 'area': [Mark('area', 's', xs, v, base=v[::-1])],
                 'stack': [Mark('area', n, xs, v) for n in 'st'], 'dots': [Mark('dot', 's', xs, v, labels=abc)],
                 'bubbles': [Mark('dot', 's', xs, v, size=[1, 1e300, 2])], 'far x': [Mark('line', 's', v[::-1], v), Mark('dot', 't', v, v)],
                 'bars': [Mark('bar', n, abc, v) for n in 'st'], 'waterfall': [Mark('waterfall', 's', abc, v)],
                 'box': [Mark('box', 's', abc[:2], samples=two)], 'dumbbells': [Mark('dumbbell', n, abc, y) for n, y in zip('st', (v, xs))],
                 'candle': [Mark('candle', 's', xs, open=v, high=[1, 1e300, 1], low=[-1, 0, -1e300], close=v)],
                 'diverging': [Mark('diverging', n, abc, [1, 1e300, 2]) for n in 'st'],
                 'bins': [Bins('s', [-1e300, 0, 1e300], [1, 1e300])], 'cells': [Cells('s', -1e300, 0, 1e300, 2, [1, 2], [1])],
                 'bullet': [Bullet('s', abc, v, v)], 'slope': [Mark('line', n, abc, v, points=True, end_labels=True) for n in 'st'],
                 'annotations': [Mark('line', 's', xs, xs), Rule(1e300, 'r'), RuleX([1e300]), SpanX([-1e300], [1e300]), SpanY(-1e300, 1e300),
                                 Shape([shape_circle(0, 1e300, 1e300), shape_line(1e300, 0, 0, -1e300)])]}
        for name, ms in marks.items():
            category = isinstance(ms[0].xs[0] if isinstance(ms[0], (Mark, Bullet)) else 0, str)
            turns = category and name not in ('waterfall', 'slope')
            for d in ((0, 1e-10), (5, 5 + 1e-9), (0, 1e-300), (-1e300, 1e300), None):
                for x, turned in (((d, None) if not category else (None,)), False), ((None,), turns):
                    for dx in x:
                        with self.subTest(marks=name, domain=d, x=dx, horizontal=turned):
                            svg, table = render(Chart('c', '', ms, x_domain=dx, y_domain=d, horizontal=turned, stack=name == 'stack'))
                            self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])
                            for el in ET.fromstring(svg).iter():
                                for a in ('d', 'cx', 'cy', 'x1', 'y1', 'x', 'y', 'width'):
                                    for n in re.findall(r'-?\d+(?:\.\d+)?', el.get(a) or ''):
                                        self.assertLessEqual(abs(float(n)), 2.1e6, (a, el.get('d')))
        # A bin keeps the gap of its width though the first ones are clamped.
        svg, _ = render(Chart('c', '', [Bins('s', list(range(0, 101)), [1] * 100)], x_domain=(99, 99.05)))
        far, last = re.findall(r'class="hp-bar hp-bin" d="M([-\d.]+),', svg)[0], re.findall(r'class="hp-bar hp-bin" d="M([-\d.]+),', svg)[99]
        self.assertEqual((float(far) <= -1e6 + 1, float(last) - plan(Chart('c', '', [Bins('s', [99, 100], [1])], x_domain=(99, 99.05))).left),
                         (True, 0.5))

    def test_far_times(self):
        """The same on a time axis, whose ends are 8,000 years apart."""
        ends = [datetime(1, 1, 1, tzinfo=timezone.utc), datetime(9999, 12, 31, tzinfo=timezone.utc)]
        svg, _ = render(Chart('c', '', [Mark('line', 's', ends, [1, 2])], x_domain=(T0, T0 + timedelta(milliseconds=1))))
        self.assertIn('d="M-1000000,', svg)
        self.assertIn('L1000000,', svg)


def cells(table: str) -> list[list[str]]:
    """Each body row's cells after its heading, the missing form as None."""
    out = []
    for tr in ET.fromstring(table).iter('tr'):
        if tr.get('id'):
            out.append([None if td.find('span') is not None else td.text for td in tr.iter('td')])
    return out


class Waterfall(unittest.TestCase):
    """The waterfall's running total, step classes, links, parts and edge
    cases (the corpus' wf-* charts, which test_spec_checks also runs through
    the checker's join rule)."""

    def test_running_totals(self):
        """An opening balance, a total with a value mid-run (added first),
        a pure subtotal (no value) and a zero change; a total step spans
        from zero."""
        marks = corpus()['wf-totals'].marks
        series = mark_list(marks, x_band(list(marks[0].xs)))
        stack(series, False)
        self.assertEqual([(p.lo, p.hi, p.total) for p in series[0].points],
                         [(0, 100, 100), (100, 130, 130), (0, 135, 135), (0, 135, 135), (135, 135, 135)])

    def test_classes_values_and_titles(self):
        """Totals are hp-total, a zero change is hp-up (hollow); a total
        step has no change part, so its Change cell is missing."""
        svg, table = render(corpus()['wf-totals'])
        root = ET.fromstring(svg)
        bars = [el for el in root.iter() if 'hp-bar' in (el.get('class') or '').split()]
        self.assertEqual([b.get('class') for b in bars],
                         ['hp-bar hp-total', 'hp-bar hp-up', 'hp-bar hp-total', 'hp-bar hp-total', 'hp-bar hp-up'])
        self.assertEqual([b.find(SVG + 'title').text for b in bars],
                         ['cash · open: Total 100', 'cash · in: Change +30; Total 130', 'cash · adj: Total 135',
                          'cash · sub: Total 135', 'cash · out: Change 0; Total 135'])
        self.assertEqual([e[2] for r in tips(root)['rows'] for e in r['v']],
                         ['Total 100', 'Change +30; Total 130', 'Total 135', 'Total 135', 'Change 0; Total 135'])
        self.assertIn('<th scope="col">Step</th><th scope="col" data-hp-part="Change">Change</th>'
                      '<th scope="col" data-hp-part="Total">Total</th>', table)
        self.assertEqual(cells(table), [[None, '100'], ['+30', '130'], [None, '135'], [None, '135'], ['0', '135']])
        self.assertIn('Running total from 100 to 135; changes from 0 to +30.', svg)

    def test_hollow_inset(self):
        """An increase is inset by half its 1.5 px stroke, so its outer box
        is a filled bar's; a zero change is inset only horizontally."""
        root = ET.fromstring(render(corpus()['wf-totals'])[0])
        k = dict(zip(['open', 'in', 'adj', 'sub', 'out'], keys(['open', 'in', 'adj', 'sub', 'out'])))
        sk = keys(['cash'])[0]
        fx, _, _, fr = bar_box(by_id(root, f'wt-b-{sk}-{k["open"]}'))
        ux, ub, ut, ur = bar_box(by_id(root, f'wt-b-{sk}-{k["in"]}'))
        self.assertAlmostEqual(ur - ux, fr - fx - 1.5, places=1)
        self.assertAlmostEqual(ub, py(root, 100) - 0.75, places=1)
        self.assertAlmostEqual(ut, py(root, 130) + 0.75, places=1)
        zx, zb, zt, zr = bar_box(by_id(root, f'wt-b-{sk}-{k["out"]}'))
        self.assertEqual((zr - zx, zb), (ur - ux, zt))
        self.assertEqual(by_id(root, f'wt-b-{sk}-{k["in"]}').get('fill'), 'none')

    def test_skipped_steps(self):
        """Missing and NaN steps draw nothing and carry the total over: the
        one link is keyed by the left drawn step and spans them; their rows
        stay, with the missing value and both part cells missing."""
        svg, table = render(corpus()['wf-skip'])
        root = ET.fromstring(svg)
        ka, kd = x_band(['a', 'b', 'c', 'd']).cat_keys['a'], x_band(['d']).cat_keys['d']
        sk = keys(['flow'])[0]
        links = [el for el in root.iter() if el.get('class') == 'hp-link']
        self.assertEqual([el.get('id') for el in links], [f'ws-l-{ka}'])
        a, d = bar_box(by_id(root, f'ws-b-{sk}-{ka}')), bar_box(by_id(root, f'ws-b-{sk}-{kd}'))
        m = re.fullmatch(r'M([^,]+),([^H]+)H(.+)', links[0].get('d'))
        x0, y, x1 = map(float, m.groups())
        self.assertEqual((x0, x1), (a[3] + 0.75, d[0]))  # a is hollow: its outer edge
        self.assertAlmostEqual(y, py(root, 10), places=1)
        self.assertEqual(by_id(root, f'ws-b-{sk}-{kd}').get('class'), 'hp-bar hp-down')
        self.assertEqual([r['v'][0][2] for r in tips(root)['rows']],
                         ['Change +10; Total 10', chr(0x2013), chr(0x2013), f'Change {MINUS}4; Total 6'])
        self.assertEqual(cells(table), [['+10', '10'], [None, None], [None, None], [f'{MINUS}4', '6']])
        self.assertEqual(len([el for el in root.iter() if 'hp-bar' in (el.get('class') or '')]), 2)

    def test_below_zero(self):
        """A running total below zero, with a unit: the minus sign is
        U+2212, zero stays in the y domain, and a rule joins the chart."""
        svg, table = render(corpus()['wf-negative'])
        root = ET.fromstring(svg)
        _, y0, y1 = root.get('data-hp-y').split()
        self.assertTrue(float(y0) <= -24.5 and float(y1) >= 0)
        self.assertEqual([r['v'][0][2] for r in tips(root)['rows']],
                         [f'Change {MINUS}20 k; Total {MINUS}20 k', f'Change +5.5 k; Total {MINUS}14.5 k',
                          f'Change {MINUS}10 k; Total {MINUS}24.5 k', f'Total {MINUS}24.5 k'])
        self.assertEqual(root.find(SVG + 'desc').text,
                         f'Waterfall chart of p&l over 4 steps, from q1 to end. Running total from {MINUS}24.5 to '
                         f'{MINUS}14.5 k; changes from {MINUS}20 to +5.5 k. Y axis {y0} to {y1} k.')
        self.assertEqual(len([el for el in root.iter() if el.get('class') == 'hp-rule']), 1)
        self.assertEqual(len([el for el in root.iter() if el.get('class') == 'hp-link']), 3)

    def test_total_past_the_limit(self):
        """A step whose total would pass 1e300 is skipped, and the total
        before it carries over."""
        root = ET.fromstring(render(corpus()['wf-huge'])[0])
        self.assertEqual([r['v'][0][2] for r in tips(root)['rows']],
                         ['Change +1e+300; Total 1e+300', chr(0x2013), f'Change {MINUS}1; Total 1e+300'])

    def test_all_missing_says_no_data(self):
        """Every step missing (totals included: a subtotal of no data is
        not data), or no steps: no bars or links, "No data" in the plot and
        the description, and every row and cell missing."""
        for name, desc, rows in [('wf-missing', 'Waterfall chart of none over 2 steps, from a to b. No data.', 2),
                                 ('wf-empty', 'Waterfall chart of Series 1. No data.', 0)]:
            with self.subTest(chart=name):
                svg, table = render(corpus()[name])
                root = ET.fromstring(svg)
                self.assertEqual(root.find(SVG + 'desc').text, desc)
                self.assertIn('>No data</text>', svg)
                self.assertNotIn('hp-bar', svg)
                self.assertNotIn('hp-link', svg)
                t = tips(root)
                self.assertEqual((t['mode'], len(t['rows'])), ('band', rows))
                self.assertEqual(cells(table), [[None, None]] * rows)

    def test_one_step(self):
        svg, _ = render(Chart('w1', 'One', [Mark('waterfall', 'only', ['x'], [3])]))
        self.assertIn('Waterfall chart of only over 1 step, x. Running total 3; change +3. ', svg)
        self.assertNotIn('hp-link', svg)


NAN, INF = float('nan'), float('inf')

# The box summary, hand-checked: the rows of Go's TestBoxSummary
# (plot/box_test.go), so all three languages pin the same table. Each row is
# (name, samples, min_max, (low, q1, median, q3, high), outliers, n).
BOX_SUMMARIES = [
    # n = 10: h = 2.25, 4.5, 6.75, so Q1 = 3 + 0.25, the median 5.5 and
    # Q3 = 7 + 0.75; IQR 4.5, fences -3.5 and 14.5: 40 is beyond.
    ('fixture', [1, 2, 3, 4, 5, 6, 7, 8, 9, 40], False, (1, 3.25, 5.5, 7.75, 9), [40], 10),
    ('fixture, min-max', [1, 2, 3, 4, 5, 6, 7, 8, 9, 40], True, (1, 3.25, 5.5, 7.75, 40), [], 10),
    # Unsorted, with missing values (NaN, ±Inf, beyond ±1e300, None), ignored.
    ('unsorted and missing', [40, NAN, 9, 1, 8, 2, 7, INF, 3, 6, -INF, 4, None, 5, 2e300], False,
     (1, 3.25, 5.5, 7.75, 9), [40], 10),
    # n = 9: h = 2, 4, 6 fall on samples.
    ('odd count', [9, 8, 7, 6, 5, 4, 3, 2, 1], False, (1, 3, 5, 7, 9), [], 9),
    # n = 10: Q1 = 2 + 0.25, the median 4.5, Q3 = 6 + 0.75; IQR 4.5, fences
    # -4.5 and 13.5: an outlier on each side.
    ('outliers both sides', [-50, 1, 2, 3, 4, 5, 6, 7, 8, 100], False, (1, 2.25, 4.5, 6.75, 8), [-50, 100], 10),
    # n = 5: quartiles 2, 3, 4; IQR 2, fences -1 and 7. A sample on a fence
    # is inside it; past it, an outlier.
    ('on the fence', [1, 2, 3, 4, 7], False, (1, 2, 3, 4, 7), [], 5),
    ('past the fence', [1, 2, 3, 4, 7.5], False, (1, 2, 3, 4, 4), [7.5], 5),
    # n = 4: Q1 = 0 + 0.75·100 = 75, the median and Q3 100; IQR 25, fences
    # 37.5 and 137.5. No sample lies between the lower fence and Q1, so the
    # whisker ends at Q1 rather than inside the box.
    ('whisker never inside the box', [0, 100, 100, 100], False, (75, 75, 100, 100, 100), [0], 4),
    # n = 2: h = 0.25, 0.5, 0.75; IQR 5, fences -5.5 and 14.5.
    ('two samples', [12, 2], False, (2, 4.5, 7, 9.5, 12), [], 2),
    ('one sample', [7], False, (7, 7, 7, 7, 7), [], 1),
    ('all equal', [5, 5, 5, 5], False, (5, 5, 5, 5, 5), [], 4),
    ('negative', [-4, -3, -2, -1], False, (-4, -3.25, -2.5, -1.75, -1), [], 4),
]


def box_ids(root: ET.Element, cls: str) -> list[str]:
    return [el.get('id') for el in root.iter() if el.get('class') == cls]


class Box(unittest.TestCase):
    """The box summary on its own, then box plots through render(): parts,
    titles, the table's colgroups, the description and the edge cases (the
    corpus' box-* charts, which test_spec_checks also runs through the
    checker's join and id rules)."""

    def test_summary(self):
        for name, samples, min_max, five, out, n in BOX_SUMMARIES:
            with self.subTest(name):
                given = list(samples)
                b = summarize(given, min_max)
                self.assertEqual((b.low, b.q1, b.med, b.q3, b.high), five)
                self.assertEqual((b.out, b.n), (out, n))
                self.assertEqual(repr(given), repr(samples))  # not modified (repr: NaN != NaN)
        for samples in (None, [], [NAN, -INF, 1e301, None]):
            with self.subTest(samples=samples):
                self.assertIsNone(summarize(samples, False))

    def test_quartiles_agree_with_the_standard_library(self):
        """statistics.quantiles' 'inclusive' method is R-7 too, computed
        another way: an independent check of quantile7 for n >= 2."""
        for _, samples, _, _, _, _ in BOX_SUMMARIES:
            v = sorted(x for x in samples if x is not None and math.isfinite(x) and abs(x) <= 1e300)
            if len(v) < 2:
                continue
            want = statistics.quantiles(v, n=4, method='inclusive')
            for p, w in zip((0.25, 0.5, 0.75), want):
                self.assertAlmostEqual(quantile7(v, p), w, places=9)

    def test_quantile7_ends(self):
        v = [10, 20, 30, 40, 50]
        self.assertEqual([quantile7(v, p) for p in (0, 0.1, 0.25, 0.5, 1)], [10, 14, 20, 30, 50])

    def test_stats_summary(self):
        """In order (ties allowed) it is drawn; out of order it is not, and
        counts; None or a missing field is no data, and does not count."""
        b, bad = stats_summary([2, 4, 5, 7, 9])
        self.assertEqual(((b.low, b.q1, b.med, b.q3, b.high), b.out, b.n, bad), ((2, 4, 5, 7, 9), [], 0, False))
        self.assertFalse(stats_summary([3, 3, 3, 3, 3])[1])
        self.assertEqual(stats_summary([9, 7, 5, 4, 2]), (None, True))
        self.assertEqual(stats_summary([1, 2, 3, 5, 4]), (None, True))
        for missing in (None, [1, 2, None, 4, 5], [1, 2, NAN, 4, 5], [1, 2, 3, 4, 1e301]):
            with self.subTest(stats=missing):
                self.assertEqual(stats_summary(missing), (None, False))

    def test_tukey_parts_and_titles(self):
        """Values with the unit (a negative one with U+2212, as in Go),
        outliers listed ascending with the unit,
        an outlier circle per outlier with its own title, a rule beside the
        boxes, and the y domain over whiskers and outliers without zero."""
        svg, table = render(corpus()['box-tukey'])
        root = ET.fromstring(svg)
        self.assertEqual([e[2] for r in tips(root)['rows'] for e in r['v']],
                         [f'Low 1 ms; Q1 2.25 ms; Median 4.5 ms; Q3 6.75 ms; High 8 ms; Outliers 2 ({MINUS}50 ms, 100 ms); '
                          'n 10',
                          'Low 1 ms; Q1 2 ms; Median 3 ms; Q3 4 ms; High 4 ms; Outliers 1 (7.5 ms); n 5',
                          'Low 2 ms; Q1 4.5 ms; Median 7 ms; Q3 9.5 ms; High 12 ms; Outliers 0; n 2'])
        outliers = [el for el in root.iter() if el.get('class') == 'hp-outlier']
        self.assertEqual([el.find(SVG + 'title').text for el in outliers],
                         [f'p · eu: outlier {MINUS}50 ms', 'p · eu: outlier 100 ms', 'p · us: outlier 7.5 ms'])
        self.assertEqual(float(outliers[0].get('cy')), round(py(root, -50), 2))
        boxes = [el for el in root.iter() if el.get('class') == 'hp-box']
        self.assertEqual(boxes[2].find(SVG + 'title').text,
                         'p · ap: Low 2 ms; Q1 4.5 ms; Median 7 ms; Q3 9.5 ms; High 12 ms; Outliers 0; n 2')
        self.assertEqual(len([el for el in root.iter() if el.get('class') == 'hp-rule']), 1)
        _, y0, y1 = root.get('data-hp-y').split()
        self.assertTrue(float(y0) <= -50 and float(y1) >= 100)
        self.assertIn('<thead><tr><th scope="col">Category</th><th scope="col" data-hp-part="Low">Low</th>', table)
        self.assertEqual(cells(table)[1], ['1 ms', '2 ms', '3 ms', '4 ms', '4 ms', '1 (7.5 ms)', '5'])
        self.assertEqual(root.find(SVG + 'desc').text,
                         f'Box plot of p over 3 categories, from eu to ap. Y axis {y0} to {y1} ms. '
                         'Whiskers reach 1.5 interquartile ranges; 3 outliers.')

    def test_path_and_median(self):
        """One path per box with the same commands for every box, the
        whiskers and caps on the centre line; the median across the box,
        inside its outline; a flat box of one sample keeps the commands."""
        root = ET.fromstring(render(corpus()['box-tukey'])[0])
        cmds = r'M([^,]+),([^V]+)V([^H]+)H([^V]+)V([^Z]+)ZM([^,]+),([^V]+)V([^M]+)M([^,]+),([^H]+)H([^M]+)' \
               r'M([^,]+),([^V]+)V([^M]+)M([^,]+),([^H]+)H(.+)'
        k = x_band(['eu', 'us', 'ap']).cat_keys
        sk = keys(['p'])[0]
        box = by_id(root, f'bt-b-{sk}-{k["eu"]}')
        x0, q3, q1, x1, _, cx, _, lo, _, _, _, _, _, hi, _, _, _ = map(float, re.fullmatch(cmds, box.get('d')).groups())
        self.assertAlmostEqual(q1, py(root, 2.25), places=1)
        self.assertAlmostEqual(q3, py(root, 6.75), places=1)
        self.assertAlmostEqual(lo, py(root, 1), places=1)
        self.assertAlmostEqual(hi, py(root, 8), places=1)
        self.assertAlmostEqual(cx, (x0 + x1) / 2, places=1)
        med = by_id(root, f'bt-m-{sk}-{k["eu"]}')
        m = re.fullmatch(r'M([^,]+),([^H]+)H(.+)', med.get('d'))
        self.assertEqual((float(m.group(1)), float(m.group(3))), (x0, x1))
        self.assertAlmostEqual(float(m.group(2)), py(root, 4.5), places=1)
        flat = by_id(ET.fromstring(render(corpus()['box-sparse'])[0]), f'bp-b-{keys(["x"])[0]}-{keys(["a"])[0]}')
        self.assertRegex(flat.get('d'), cmds)

    def test_side_by_side_and_min_max(self):
        """Two box series stand side by side in each band, as grouped bars
        do; whiskers to the extremes have no outliers and no Outliers part;
        the table head is two rows with a colgroup per series."""
        svg, table = render(corpus()['box-minmax'])
        root = ET.fromstring(svg)
        ka, kt, kr = x_band(['a']).cat_keys['a'], keys(['tukey'])[0], keys(['range'])[0]
        a = re.match(r'M([^,]+),', by_id(root, f'bm-b-{kt}-{ka}').get('d'))
        b = re.match(r'M([^,]+),', by_id(root, f'bm-b-{kr}-{ka}').get('d'))
        self.assertLess(float(a.group(1)), float(b.group(1)))
        self.assertEqual(len([el for el in root.iter() if el.get('class') == 'hp-outlier']), 3)  # the Tukey series'
        self.assertEqual(tips(root)['rows'][0]['v'][1],
                         [2, 'range', 'Low 1; Q1 3.25; Median 5.5; Q3 7.75; High 40; n 10'])
        self.assertIn('<thead><tr><th scope="col" rowspan="2">Category</th><th scope="colgroup" colspan="7">tukey</th>'
                      '<th scope="colgroup" colspan="6">range</th></tr><tr><th scope="col" data-hp-part="Low">', table)
        self.assertEqual(root.find(SVG + 'desc').text,
                         'Box plot with 2 series: tukey, range, over 3 categories, from a to c. Y axis 0 to 40. '
                         'Whiskers reach 1.5 interquartile ranges (the extremes for range); 3 outliers.')

    def test_stats(self):
        """Summaries: five parts; a missing one and one out of order are not
        drawn and read as missing (every part cell missing); a flat one is
        drawn; the description counts the one out of order and says nothing
        about whiskers."""
        svg, table = render(corpus()['box-stats'])
        root = ET.fromstring(svg)
        self.assertEqual([r['v'][0][2] for r in tips(root)['rows']],
                         ['Low 2; Q1 4; Median 5; Q3 7; High 9', chr(0x2013), chr(0x2013), chr(0x2013),
                          'Low 3; Q1 3; Median 3; Q3 3; High 3'])
        self.assertEqual(len(box_ids(root, 'hp-box')), 2)
        self.assertEqual(len(box_ids(root, 'hp-median')), 2)
        self.assertEqual(cells(table)[1:4], [[None] * 5] * 3)
        self.assertEqual(root.find(SVG + 'desc').text,
                         'Box plot of s over 5 categories, from a to e. Y axis 2 to 10. '
                         '1 summary is out of order and not shown.')
        self.assertNotIn('hp-outlier', svg)

    def test_sparse_and_empty(self):
        """One sample is a flat box (n 1); no valid sample is no box, and
        reads as missing; no box at all says "No data", as no categories do."""
        svg, table = render(corpus()['box-sparse'])
        root = ET.fromstring(svg)
        self.assertEqual([r['v'][0][2] for r in tips(root)['rows']],
                         ['Low 7; Q1 7; Median 7; Q3 7; High 7; Outliers 0; n 1', chr(0x2013), chr(0x2013)])
        self.assertEqual(cells(table)[2], [None] * 7)
        self.assertNotIn('No data', svg)
        for name, desc in [('box-none', 'Box plot of Series 1. No data.')]:
            svg, table = render(corpus()[name])
            root = ET.fromstring(svg)
            self.assertEqual(root.find(SVG + 'desc').text, desc)
            self.assertIn('>No data</text>', svg)
            self.assertEqual(tips(root)['mode'], 'band')
        svg, _ = render(Chart('ba', 'All missing', [Mark('box', 'z', ['a', 'b'], samples=[[], [None]]),
                                                    Mark('box', 'y', ['a', 'b'], stats=[None, [5, 4, 3, 2, 1]])]))
        root = ET.fromstring(svg)
        self.assertIn('>No data</text>', svg)
        self.assertEqual(root.find(SVG + 'desc').text,
                         'Box plot with 2 series: z, y, over 2 categories, from a to b. No data. '
                         '1 summary is out of order and not shown.')

    def test_many_outliers(self):
        """Every outlier is drawn, the first 50 of a box with a title; the
        reading lists 10 of them, then "…"."""
        svg, table = render(corpus()['box-many'])
        root = ET.fromstring(svg)
        outliers = [el for el in root.iter() if el.get('class') == 'hp-outlier']
        self.assertEqual(len(outliers), 60)
        self.assertEqual(sum(el.find(SVG + 'title') is not None for el in outliers), 50)
        self.assertEqual(cells(table)[0][5], '60 (' + ', '.join(str(v) for v in range(10000, 10010)) + ', …)')

    def test_rejects(self):
        """Structure errors name the mark: neither or both of samples and
        stats, lengths, a stats entry not five values, a repeated category,
        a mark it cannot share with, and x values that are not categories."""
        cases = [
            (Chart('e1', 'x', [Mark('box', 'b', ['a'])]), r"mark 0 \(box 'b'\): set one of samples and stats"),
            (Chart('e2', 'x', [Mark('box', 'b', ['a'], samples=[[1]], stats=[[1, 2, 3, 4, 5]])]),
             r"mark 0 \(box 'b'\): set one of samples and stats"),
            (Chart('e3', 'x', [Mark('box', 'b', ['a', 'c'], samples=[[1]])]),
             r"mark 0 \(box 'b'\): samples has 1 values but xs has 2"),
            (Chart('e4', 'x', [Mark('box', 'b', ['a'], stats=[[1, 2, 3, 4, 5], None])]),
             r"mark 0 \(box 'b'\): stats has 2 values but xs has 1"),
            (Chart('e5', 'x', [Mark('box', 'b', ['a'], stats=[[1, 2, 3]])]),
             r"mark 0 \(box 'b'\): stats entry 0 is not five values"),
            (Chart('e6', 'x', [Mark('box', 'b', ['a'], samples=[5])]), r"mark 0 \(box 'b'\): samples entry 0"),
            (Chart('e7', 'x', [Mark('box', 'b', ['a', 'a'], samples=[[1], [2]])]),
             r"mark 0 \(box 'b'\): category 'a' appears more than once"),
            (Chart('e8', 'x', [Mark('box', 'b', ['a'], samples=[[1]]), Mark('line', 'l', ['a'], [1])]),
             r"mark 1 \(line 'l'\) cannot share a chart with mark 0 \(box 'b'\): a box shares a chart only with "
             r"other boxes and rules"),
            (Chart('e9', 'x', [Mark('bar', 'r', ['a'], [1]), Mark('box', 'b', ['a'], samples=[[1]])]),
             r"mark 1 \(box 'b'\) cannot share a chart with mark 0 \(bar 'r'\)"),
            (Chart('ea', 'x', [Mark('waterfall', 'w', ['a'], [1]), Mark('box', 'b', ['a'], samples=[[1]])]),
             r"a waterfall shares a chart only with rules"),
            (Chart('eb', 'x', [Mark('box', 'b', [T0], samples=[[1]])]), r'x kinds'),
            (Chart('ec', 'x', [Mark('box', str(n), ['a'], samples=[[1]]) for n in range(9)]), r'9 series'),
        ]
        for c, want in cases:
            with self.subTest(chart=c.id):
                with self.assertRaisesRegex(ValueError, want):
                    render(c)

    def test_fixture_reader(self):
        """type "box" with samples (a null sample ignored), stats (a null
        summary missing) and minMax."""
        c = chart_from_input({'id': 'fb', 'title': 'Boxes', 'marks': [
            {'type': 'box', 'name': 'a', 'x': {'categories': ['p', 'q']}, 'samples': [[1, None, 3], [2]],
             'minMax': True},
            {'type': 'box', 'name': 'b', 'x': {'categories': ['p', 'q']}, 'stats': [None, [1, 2, 3, 4, 5]]}]})
        self.assertEqual([(m.kind, m.min_max) for m in c.marks], [('box', True), ('box', False)])
        rows = tips(ET.fromstring(render(c)[0]))['rows']
        self.assertEqual([[e[2] for e in r['v']] for r in rows],
                         [['Low 1; Q1 1.5; Median 2; Q3 2.5; High 3; n 2', chr(0x2013)],
                          ['Low 2; Q1 2; Median 2; Q3 2; High 2; n 1', 'Low 1; Q1 2; Median 3; Q3 4; High 5']])


CANDLE = re.compile(r'M([^,]+),([^V]+)V([^M]+)M([^,]+),([^H]+)H([^V]+)V([^H]+)H([^Z]+)ZM([^,]+),([^V]+)V(.+)')
OHLC = re.compile(r'M([^,]+),([^V]+)V([^M]+)M([^,]+),([^H]+)H([^M]+)M([^,]+),([^H]+)H(.+)')


def candles(root: ET.Element) -> list[ET.Element]:
    return [el for el in root.iter() if 'hp-candle' in el.get('class', '').split()]


def plot_width(root: ET.Element) -> float:
    left, _, right, _ = map(float, root.get('data-hp-plot').split())
    return right - left


class Candle(unittest.TestCase):
    """Candlesticks through render(): prices, parts and titles, both path
    forms, the width rule, ids, modes, the table and the description, and
    the edge cases (the corpus' candle-* charts, which test_spec_checks
    also runs through the checker's join and id rules)."""

    def test_prices(self):
        """Drawn when every price is valid and in order (ties allowed); a
        missing one is no data, one out of order is counted."""
        m = candle('c', [T0] * 8, [10, 10, 1, None, 10, 10, 1e301, NAN], [12, 10, 1, 2, 9, 12, 2, 2],
                   [9, 10, 1, 0, 8, 10.5, 0, 0], [11, 10, 1, 1, 9.5, 11, 1, 1])
        self.assertEqual([candle_prices(m, j) for j in range(8)],
                         [((10, 12, 9, 11), False), ((10, 10, 10, 10), False), ((1, 1, 1, 1), False), (None, False),
                          (None, True), (None, True), (None, False), (None, False)])

    def test_choose_mode(self):
        """Mode x on a time or linear axis (a crosshair, as for a moving
        average), band on categories."""
        self.assertEqual(choose_mode({'candle'}), 'x')
        self.assertEqual(choose_mode({'candle', 'line'}), 'x')
        self.assertEqual(choose_mode({'candle'}, band=True), 'band')
        self.assertEqual(choose_mode({'candle', 'line'}, band=True), 'band')
        self.assertEqual(choose_mode({'line'}, band=True), 'x')  # unchanged for lines on categories

    def test_parts_titles_and_table(self):
        """Values in parts with the unit, a fall with U+2212 and a doji's
        change unsigned; the overscan candle drawn, with no row; a missing
        price and one out of order drawn as nothing, read as missing, their
        part cells missing; the line's plain column after the parts; the
        description counting only the candles in the domain."""
        svg, table = render(corpus()['candle-ma'])
        root = ET.fromstring(svg)
        t = tips(root)
        self.assertEqual(t['mode'], 'x')
        self.assertEqual([r['k'] for r in t['rows']], [time_value(T0 + timedelta(minutes=n)) for n in (1, 2, 3, 4)])
        self.assertEqual([[e[2] for e in r['v']] for r in t['rows']],
                         [[f'Open 11 $; High 13 $; Low 10 $; Close 10.5 $; Change {MINUS}0.5 $', '10.8 $'],
                          [chr(0x2013), '11 $'],
                          ['Open 11 $; High 11 $; Low 10 $; Close 11 $; Change 0 $', '11.2 $'],
                          [chr(0x2013), '11 $']])
        drawn = candles(root)
        self.assertEqual([el.get('class') for el in drawn],
                         ['hp-candle hp-up', 'hp-candle hp-down', 'hp-candle hp-up'])  # t0 (overscan), t1, t3
        self.assertEqual(drawn[1].find(SVG + 'title').text,
                         f'ACME · 14:01:00: Open 11 $; High 13 $; Low 10 $; Close 10.5 $; Change {MINUS}0.5 $')
        self.assertIn('<thead><tr><th scope="col">Time</th><th scope="col" data-hp-part="Open">Open</th>', table)
        self.assertIn('<th scope="col" data-hp-part="Change">Change</th><th scope="col">MA</th></tr></thead>', table)
        self.assertEqual(cells(table), [['11 $', '13 $', '10 $', '10.5 $', f'{MINUS}0.5 $', '10.8 $'],
                                        [None] * 5 + ['11 $'],
                                        ['11 $', '11 $', '10 $', '11 $', '0 $', '11.2 $'],
                                        [None] * 5 + ['11 $']])
        self.assertTrue(root.find(SVG + 'desc').text.endswith(
            ' $. 1 candle closed up (hollow) and 1 down (filled). 1 candle is out of order and not shown.'))
        self.assertTrue(root.find(SVG + 'desc').text.startswith('Candlestick chart of ACME, MA. Time from '))
        self.assertEqual(len([el for el in root.iter() if el.get('class') == 'hp-legend-item']), 3)  # Up, Down, MA

    def test_legend(self):
        """As in Go, a candle series' legend entry is its encoding, not its
        name: a hollow "Up" key and a filled "Down" key in its colour, then
        the lines' keys in series order. A lone candle has no legend, on
        any axis, and the keys stay hollow and filled for OHLC bars."""
        def legend(c: Chart) -> list[tuple[str, str, Optional[str], str]]:
            root = ET.fromstring(render(c)[0])
            out = []
            for g in root.iter(SVG + 'g'):
                if g.get('class') == 'hp-legend-item':
                    key, label = list(g)
                    out.append((key.get('class'), key.tag[len(SVG):], key.get('fill'), label.text))
            return out

        self.assertEqual(legend(corpus()['candle-ma']), [('hp-key hp-s1 hp-up', 'rect', 'none', 'Up'),
                                                         ('hp-key hp-s1 hp-down', 'rect', 'currentColor', 'Down'),
                                                         ('hp-key hp-s2', 'rect', 'currentColor', 'MA')])
        self.assertEqual([e[3] for e in legend(corpus()['candle-band'])], ['Up', 'Down', 'avg'])
        t = [T0 + timedelta(minutes=n) for n in range(3)]
        first = Chart('lf', 'x', [Mark('line', 'avg', t, [1, 2, 3]), candle('c', t, [1, 2, 3], [2, 3, 4], [0, 1, 2],
                                                                          [1.5, 1.5, 3.5])])
        self.assertEqual(legend(first), [('hp-key hp-s1', 'rect', 'currentColor', 'avg'),
                                         ('hp-key hp-s2 hp-up', 'rect', 'none', 'Up'),
                                         ('hp-key hp-s2 hp-down', 'rect', 'currentColor', 'Down')])
        for c in (corpus()['candle-linear'], corpus()['candle-one'], chart_from_input(fixture('candle-time')[0]['chart'])):
            self.assertEqual(legend(c), [], c.id)
        svg, _ = render(corpus()['candle-ma'])
        # The hollow key inset by half its 1.5 stroke; "Up" is 2 letters wide.
        self.assertIn('<g class="hp-legend-item"><rect class="hp-key hp-s1 hp-up" x="0.75" y="4.75" width="8.5" '
                      'height="8.5" rx="1.5" fill="none" stroke="currentColor" stroke-width="1.5"/><text '
                      'class="hp-legend-label" x="16" y="9" dy="0.32em" fill="currentColor" fill-opacity="0.7">Up'
                      '</text></g><g class="hp-legend-item"><rect class="hp-key hp-s1 hp-down" x="43" y="4" '
                      'width="10" height="10" rx="2" fill="currentColor"/>', svg)
        ohlc = corpus()['candle-ohlc']
        ohlc.marks = [*ohlc.marks, Mark('line', 'MA', ohlc.marks[0].xs, [10] * 60)]
        svg, table = render(ohlc)
        self.assertTrue(all('hp-ohlc' in el.get('class').split() for el in candles(ET.fromstring(svg))))
        self.assertEqual([e[2] for e in legend(ohlc)], ['none', 'currentColor', 'currentColor'])
        self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])

    def test_padding(self):
        """With an automatic time or linear x domain, the domain is widened
        so that the first and last bodies are whole, by half the smallest
        gap between drawn candles, as in Go. Time: the extent of every x
        value (drawn or not, of every series) ± the pad, exactly. Linear:
        whole tick steps first, then each end moved out only where it
        falls short. A fixed domain, fewer than two drawn candles and
        categories are left alone."""
        def x_attr(c: Chart) -> str:
            return ET.fromstring(render(c)[0]).get('data-hp-x')

        def ms(t: datetime) -> str:
            return epoch_ms(t)

        m = [T0 + timedelta(minutes=n) for n in (0, 10, 13, 30)]
        o, h, lo, c = [1] * 4, [2] * 4, [0] * 4, [1.5] * 4
        cases = {
            # Even, irregular and unsorted gaps: the smallest is 3 minutes.
            'irregular': (candle('c', m, o, h, lo, c), T0 - timedelta(seconds=90), m[3] + timedelta(seconds=90)),
            'unsorted': (candle('c', [m[2], m[0], m[3], m[1]], o, h, lo, c), T0 - timedelta(seconds=90),
                         m[3] + timedelta(seconds=90)),
            # The 13-minute candle is not drawn (out of order): the smallest
            # gap between drawn ones is 10 minutes, and its x still counts.
            'undrawn': (candle('c', m, o, h, [0, 0, 5, 0], c), T0 - timedelta(minutes=5),
                        m[3] + timedelta(minutes=5)),
            'missing price': (candle('c', m, [1, 1, None, 1], h, lo, c), T0 - timedelta(minutes=5),
                              m[3] + timedelta(minutes=5)),
            # An odd number of microseconds: the half is rounded down.
            'odd': (candle('c', [T0, T0 + timedelta(microseconds=3)], [1] * 2, [2] * 2, [0] * 2, [1] * 2),
                    T0 - timedelta(microseconds=1), T0 + timedelta(microseconds=4)),
        }
        for name, (mk, d0, d1) in cases.items():
            with self.subTest(case=name):
                self.assertEqual(x_attr(Chart('p', 'x', [mk])), f'time {ms(d0)} {ms(d1)}')
        # A line past the candles is padded too: the whole extent is.
        both = Chart('p', 'x', [candle('c', m[1:3], [1] * 2, [2] * 2, [0] * 2, [1] * 2),
                                Mark('line', 'l', [T0, m[3]], [1, 1])])
        self.assertEqual(x_attr(both), f'time {ms(T0 - timedelta(seconds=90))} {ms(m[3] + timedelta(seconds=90))}')
        # Fewer than two drawn candles: no pad, and a single value is
        # widened as any is; with a line, the line's extent.
        self.assertEqual(x_attr(Chart('p', 'x', [candle('c', m[:2], [1, None], [2] * 2, [0] * 2, [1] * 2)])),
                         f'time {ms(T0)} {ms(m[1])}')
        self.assertEqual(x_attr(Chart('p', 'x', [candle('c', [T0], [1], [2], [0], [1])])),
                         f'time {ms(T0 - timedelta(seconds=30))} {ms(T0 + timedelta(seconds=30))}')
        # A fixed domain is used exactly, however the candles fall.
        self.assertEqual(x_attr(Chart('p', 'x', [candle('c', m, o, h, lo, c)], x_domain=(m[0], m[3]))),
                         f'time {ms(m[0])} {ms(m[3])}')
        self.assertEqual(x_attr(Chart('p', 'x', [candle('c', [0, 1, 10], [1] * 3, [2] * 3, [0] * 3, [1] * 3)],
                                      x_domain=(0, 10))), 'linear 0 10')
        # Within years 1 to 9999 UTC: a day's pad past either end is clamped.
        first, last = datetime.min.replace(tzinfo=timezone.utc), datetime(9999, 12, 31, tzinfo=timezone.utc)
        for xs, want in (([first, first + timedelta(days=2), first + timedelta(days=4)],
                          f'time {ms(first)} {ms(first + timedelta(days=5))}'),
                         ([last - timedelta(days=4), last - timedelta(days=2), last],
                          f'time {ms(last - timedelta(days=5))} {ms(datetime.max.replace(tzinfo=timezone.utc))}')):
            with self.subTest(clamp=xs[0].year):
                edge = Chart('p', 'x', [candle('c', xs, [1] * 3, [2] * 3, [0] * 3, [1] * 3)])
                svg, table = render(edge)
                self.assertEqual(ET.fromstring(svg).get('data-hp-x'), want)
                self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])
        # Linear, 640 px wide (8 tick steps): whole steps first, then each
        # end moved out only where it does not reach pad past the extent.
        lin = {
            (1, 2, 4, 8): 'linear 0.5 8.5',  # the corpus' candle-linear: steps of 1 give 1 to 8; pad 0.5 on both
            (0.9, 1, 7.1): 'linear 0 8',  # pad 0.05: the whole steps 0 and 8 already reach past it
            (0.5, 1, 7.75): 'linear 0 8',  # pad 0.25: 7.75 + 0.25 is exactly the step 8
            (0.8, 1, 8): 'linear 0 8.1',  # pad 0.1: short at the top only
            (2.25, 4, 5.5): 'linear 1.5 6.25',  # steps of 0.5 give 2 to 5.5; pad 0.75 is past both
        }
        for xs, want in lin.items():
            with self.subTest(xs=xs):
                n = len(xs)
                self.assertEqual(x_attr(Chart('p', 'x', [candle('c', list(xs), [1] * n, [2] * n, [0] * n, [1] * n)])),
                                 want)
        # ±1e300: the pad is 1e300, and the domain stays finite.
        svg, table = render(Chart('p', 'x', [candle('c', [-1e300, 1e300], [1] * 2, [2] * 2, [0] * 2, [1] * 2)]))
        self.assertEqual(ET.fromstring(svg).get('data-hp-x'), 'linear -2e+300 2e+300')
        self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])
        # Every body whole, inside the plot, on each padded chart. (OHLC
        # bars keep their 3 px ticks, which can pass a pad under 3 px:
        # only their wicks are inside, as in Go.)
        for c in (corpus()['candle-linear'], corpus()['candle-ohlc'], *(Chart('p', 'x', [mk]) for mk, _, _ in
                                                                         cases.values())):
            root = ET.fromstring(render(c)[0])
            left, _, right, _ = map(float, root.get('data-hp-plot').split())
            for el in candles(root):
                pat = r'^M(-?[0-9.]+),' if 'hp-ohlc' in el.get('class') else r'[MH](-?[0-9.]+)'
                xs = [float(v) for v in re.findall(pat, el.get('d'))]
                self.assertTrue(left <= min(xs) and max(xs) <= right, (c.id, el.get('d')))
        # Categories: no domain to pad, and the bodies are the band's.
        self.assertEqual(ET.fromstring(render(corpus()['candle-band'])[0]).get('data-hp-x'), 'band')

    def test_paths_and_width(self):
        """A candlestick is its upper wick, its body and its lower wick on
        the centre line: hollow and stroked when it rises, filled when it
        falls; a doji's body has zero height. Its width is 0.6 of the
        smallest gap between drawn candles (overscan included): 1 minute in
        a 4-minute domain."""
        root = ET.fromstring(render(corpus()['candle-ma'])[0])
        w = 0.6 * (60 / 240) * plot_width(root)
        self.assertLess(w, 28)  # the gap decides, not the cap
        up, down, doji = candles(root)
        for el, (o, h, lo, c) in ((up, (10, 12, 9, 11)), (down, (11, 13, 10, 10.5)), (doji, (11, 11, 10, 11))):
            cx, yh, top, x0, top2, x1, bot, x0b, cx2, bot2, yl = map(float, CANDLE.fullmatch(el.get('d')).groups())
            self.assertEqual((cx2, top2, x0b, bot2), (cx, top, x0, bot))
            self.assertAlmostEqual(x1 - x0, w, places=1)
            self.assertAlmostEqual((x0 + x1) / 2, cx, places=1)
            self.assertAlmostEqual(yh, py(root, h), places=1)
            self.assertAlmostEqual(yl, py(root, lo), places=1)
            self.assertAlmostEqual(top, py(root, max(o, c)), places=1)
            self.assertAlmostEqual(bot, py(root, min(o, c)), places=1)
        self.assertEqual((up.get('fill'), up.get('stroke-width')), ('none', '1'))
        self.assertEqual((down.get('fill'), down.get('stroke'), down.get('stroke-width')),
                         ('currentColor', 'currentColor', '1'))
        g = CANDLE.fullmatch(doji.get('d'))
        self.assertEqual(g.group(7), g.group(3))  # the body's bottom is its top: zero height
        _, y0, y1 = root.get('data-hp-y').split()
        self.assertTrue(0 < float(y0) <= 9 and float(y1) >= 13)  # the drawn lows and highs, not zero

    def test_ids(self):
        """On a time or linear axis the x key comes from one key set over
        the series' plottable x values, drawn or not; on categories it is
        the category's key."""
        root = ET.fromstring(render(corpus()['candle-ma'])[0])
        sk = keys(['ACME'])[0]
        xk = keys(time_value(T0 + timedelta(minutes=n)) for n in range(5))
        self.assertEqual([el.get('id') for el in candles(root)], [f'cm-b-{sk}-{xk[n]}' for n in (0, 1, 3)])
        root = ET.fromstring(render(corpus()['candle-linear'])[0])
        sk = keys(['p'])[0]
        self.assertEqual([el.get('id') for el in candles(root)],
                         [f'cl-b-{sk}-{fnv1a(number(float(v)))}' for v in (1, 2, 4, 8)])
        root = ET.fromstring(render(corpus()['candle-band'])[0])
        k = x_band(['Mon', 'Tue', 'Wed', 'Thu']).cat_keys
        self.assertEqual([el.get('id') for el in candles(root)],
                         [f'cb-b-{keys(["w"])[0]}-{k[c]}' for c in ('Mon', 'Tue', 'Thu')])

    def test_band(self):
        """On categories: mode band with its highlight, every category a row
        (a missing candle reads as missing), a lone bar series' width, and
        the line on the band centres."""
        svg, table = render(corpus()['candle-band'])
        root = ET.fromstring(svg)
        t = tips(root)
        self.assertEqual(t['mode'], 'band')
        self.assertIn('class="hp-band-hl"', svg)
        self.assertNotIn('hp-crosshair', svg)
        self.assertEqual([r['v'][0][2] for r in t['rows']],
                         ['Open 5; High 7; Low 4; Close 6; Change +1', f'Open 6; High 7; Low 5; Close 5; Change {MINUS}1',
                          chr(0x2013), 'Open 6; High 9; Low 5; Close 8; Change +2'])
        bw = t['bw']
        for el, cx in zip(candles(root), (t['xs'][0], t['xs'][1], t['xs'][3])):
            g = list(map(float, CANDLE.fullmatch(el.get('d')).groups()))
            self.assertAlmostEqual(g[5] - g[3], min(28, bw * 0.8), places=1)
            self.assertAlmostEqual(g[0], cx, places=1)
        self.assertEqual(cells(table)[2], [None] * 5 + ['6'])
        self.assertTrue(root.find(SVG + 'desc').text.endswith('2 candles closed up (hollow) and 1 down (filled).'))

    def test_linear_and_negative_prices(self):
        """On a linear axis, mode x; negative prices with U+2212; a missing
        x draws nothing and has no row."""
        root = ET.fromstring(render(corpus()['candle-linear'])[0])
        t = tips(root)
        self.assertEqual((t['mode'], [r['k'] for r in t['rows']]), ('x', ['1', '2', '4', '8']))
        self.assertEqual(t['rows'][0]['v'][0][2], f'Open {MINUS}3; High {MINUS}1; Low {MINUS}4; Close {MINUS}2; Change +1')
        self.assertEqual(t['rows'][1]['v'][0][2],
                         f'Open {MINUS}2; High {MINUS}1; Low {MINUS}3; Close {MINUS}2.5; Change {MINUS}0.5')
        self.assertEqual(t['rows'][2]['v'][0][2], f'Open {MINUS}1; High 0; Low {MINUS}1; Close {MINUS}1; Change 0')
        self.assertEqual(len(candles(root)), 4)
        self.assertEqual([el.get('class').split()[1] for el in candles(root)], ['hp-up', 'hp-down', 'hp-up', 'hp-up'])

    def test_ohlc(self):
        """Bodies under 5 px: every candle an OHLC bar, the wick with an open
        tick 3 px left and a close tick 3 px right, stroked 1.5 and not
        filled; the description says so."""
        root = ET.fromstring(render(corpus()['candle-ohlc'])[0])
        drawn = candles(root)
        self.assertEqual(len(drawn), 60)
        self.assertTrue(all('hp-ohlc' in el.get('class').split() for el in drawn))
        self.assertLess(0.6 * plot_width(root) / 59, 5)
        el = drawn[0]  # n = 0: open 10, close 9, a fall
        self.assertEqual(el.get('class'), 'hp-candle hp-ohlc hp-down')
        self.assertEqual(drawn[1].get('class'), 'hp-candle hp-ohlc hp-up')
        self.assertEqual((el.get('fill'), el.get('stroke'), el.get('stroke-width')), ('none', 'currentColor', '1.5'))
        cx, yh, yl, ox, yo, oh, cx2, yc, ch = map(float, OHLC.fullmatch(el.get('d')).groups())
        self.assertEqual((oh, cx2), (cx, cx))
        self.assertAlmostEqual(cx - ox, 3, places=1)
        self.assertAlmostEqual(ch - cx, 3, places=1)
        for got, v in ((yh, 11.5), (yl, 8.5), (yo, 10), (yc, 9)):
            self.assertAlmostEqual(got, py(root, v), places=1)
        self.assertTrue(root.find(SVG + 'desc').text.endswith('30 candles closed up and 30 down, drawn as OHLC bars.'))

    def test_single_and_far_history(self):
        """A single candle takes 28 px or 0.6 of the plot; history far
        outside a fixed window does not narrow the bodies, since the gaps
        are measured in data units (the smallest is a minute here)."""
        root = ET.fromstring(render(corpus()['candle-one'])[0])
        (el,) = candles(root)
        g = list(map(float, CANDLE.fullmatch(el.get('d')).groups()))
        self.assertAlmostEqual(g[5] - g[3], min(28, 0.6 * plot_width(root)), places=1)
        root = ET.fromstring(render(corpus()['candle-far'])[0])
        drawn = candles(root)
        self.assertEqual(len(drawn), 5)
        self.assertFalse(any('hp-ohlc' in el.get('class') for el in drawn))
        g = list(map(float, CANDLE.fullmatch(drawn[2].get('d')).groups()))
        self.assertAlmostEqual(g[5] - g[3], min(28, 0.6 * (60 / 240) * plot_width(root)), places=1)
        self.assertEqual(len(tips(root)['rows']), 3)

    def test_no_data(self):
        """Every price missing, or no candles at all: "No data", in the plot
        and the description."""
        svg, table = render(corpus()['candle-missing'])
        root = ET.fromstring(svg)
        self.assertIn('>No data</text>', svg)
        self.assertEqual(candles(root), [])
        self.assertTrue(root.find(SVG + 'desc').text.startswith('Candlestick chart of m. No data. Time from '))
        self.assertEqual(tips(root)['rows'], [])
        svg, _ = render(corpus()['candle-none'])
        root = ET.fromstring(svg)
        self.assertEqual(root.find(SVG + 'desc').text, 'Candlestick chart of Series 1. No data.')
        self.assertEqual(tips(root)['mode'], 'x')
        svg, _ = render(Chart('cy', 'Line only', [candle('c', [T0, T0 + timedelta(minutes=1)], [None] * 2, [1, 2],
                                                         [0, 0], [1, 1]),
                                                  Mark('line', 'l', [T0, T0 + timedelta(minutes=1)], [1, 2])]))
        self.assertNotIn('>No data</text>', svg)  # the line is drawn

    def test_change_beyond_the_limit(self):
        """Prices at ±1e300 are drawn, but their change (2e300) is beyond
        the limit: the Change part is left out of the value, and its cell
        is the missing form (as in Go)."""
        svg, table = render(corpus()['candle-huge'])
        root = ET.fromstring(svg)
        self.assertEqual(len(candles(root)), 1)
        self.assertEqual(tips(root)['rows'][0]['v'][0][2],
                         f'Open {MINUS}1e+300; High 1e+300; Low {MINUS}1e+300; Close 1e+300')
        self.assertEqual(cells(table), [[f'{MINUS}1e+300', '1e+300', f'{MINUS}1e+300', '1e+300', None]])

    def test_ys_ignored(self):
        """A candle does not read ys: they neither draw nor widen y."""
        root = ET.fromstring(render(Chart('ci', 'x', [Mark('candle', 'c', [T0], [999], open=[1], high=[2], low=[0],
                                                           close=[1.5])]))[0])
        _, _, y1 = root.get('data-hp-y').split()
        self.assertLess(float(y1), 10)

    def test_rejects(self):
        """Structure errors name the mark: a price list of the wrong length
        or missing, an x value or a category twice (-0 and 0 are one value),
        two candles, a mark a candle cannot share with (the later named
        first), and x values of two kinds."""
        t1 = T0 + timedelta(minutes=1)
        ok = dict(open=[1], high=[2], low=[0], close=[1])
        cases = [
            (Chart('r1', 'x', [candle('c', [T0, t1], [1], [2, 2], [0, 0], [1, 1])]),
             r"mark 0 \(candle 'c'\): open has 1 values but xs has 2"),
            (Chart('r2', 'x', [Mark('candle', 'c', [T0], open=[1], high=[2], low=[0])]),
             r"mark 0 \(candle 'c'\): close has 0 values but xs has 1"),
            (Chart('r3', 'x', [candle('c', [T0, T0], [1, 1], [2, 2], [0, 0], [1, 1])]),
             r"mark 0 \(candle 'c'\): x value 2026-03-03T14:00:00Z appears more than once"),
            (Chart('r4', 'x', [candle('c', [0.0, -0.0], [1, 1], [2, 2], [0, 0], [1, 1])]),
             r"mark 0 \(candle 'c'\): x value 0 appears more than once"),
            (Chart('r5', 'x', [candle('c', ['a', 'a'], [1, 1], [2, 2], [0, 0], [1, 1])]),
             r"mark 0 \(candle 'c'\): category 'a' appears more than once"),
            (Chart('r6', 'x', [Mark('candle', 'a', [T0], **ok), Mark('candle', 'b', [T0], **ok)]),
             r"mark 1 \(candle 'b'\): a chart holds at most one candle; use small multiples"),
            (Chart('r7', 'x', [Mark('candle', 'c', [T0], **ok), Mark('area', 'a', [T0], [1])]),
             r"mark 1 \(area 'a'\) cannot share a chart with mark 0 \(candle 'c'\): a candle shares a chart only "
             r"with lines and rules"),
            (Chart('r8', 'x', [Mark('dot', 'd', [T0], [1]), Mark('candle', 'c', [T0], **ok)]),
             r"mark 1 \(candle 'c'\) cannot share a chart with mark 0 \(dot 'd'\)"),
            (Chart('r9', 'x', [Mark('box', 'b', ['a'], samples=[[1]]), Mark('candle', 'c', ['a'], **ok)]),
             r"a box shares a chart only with other boxes and rules"),
            (Chart('ra', 'x', [Mark('candle', 'c', [T0], **ok), Mark('line', 'l', ['a'], [1])]), r'x kinds'),
        ]
        for c, want in cases:
            with self.subTest(chart=c.id):
                with self.assertRaisesRegex(ValueError, want):
                    render(c)
        # A missing x value may repeat: it draws nothing.
        render(Chart('rb', 'x', [candle('c', [None, None, T0], [1] * 3, [2] * 3, [0] * 3, [1] * 3)]))

    def test_fixture_reader(self):
        """type "candle" with open, high, low and close, null a missing
        price."""
        c = chart_from_input({'id': 'fc', 'title': 'Candles', 'marks': [
            {'type': 'candle', 'name': 'k', 'x': {'categories': ['p', 'q']}, 'open': [1, None], 'high': [3, 3],
             'low': [0, 0], 'close': [2, 2]}]})
        self.assertEqual([(m.kind, m.open, m.close) for m in c.marks], [('candle', [1, None], [2, 2])])
        rows = tips(ET.fromstring(render(c)[0]))['rows']
        self.assertEqual([r['v'][0][2] for r in rows], ['Open 1; High 3; Low 0; Close 2; Change +1', chr(0x2013)])


class SeriesClass(unittest.TestCase):
    """A mark's author classes (css, Go's Class; spec §3.3): after the
    hp-* classes on its series group, legend keys and end dot, nowhere
    else, normalised, and checked as Go checks them."""

    @staticmethod
    def classes(root: ET.Element, hp: str) -> list[str]:
        """The class attributes of the elements whose classes include hp,
        in document order."""
        return [el.get('class') for el in root.iter() if hp in el.get('class', '').split()]

    def test_sites(self):
        c = corpus()['classed']
        root = ET.fromstring(render(c)[0])
        self.assertEqual(self.classes(root, 'hp-series'), ['hp-series hp-s1 team-a', 'hp-series hp-s2 x Y_2',
                                                           'hp-series hp-s3 dot-c'])
        self.assertEqual(self.classes(root, 'hp-key'), ['hp-key hp-s1 team-a', 'hp-key hp-s2 x Y_2',
                                                        'hp-key hp-s3 dot-c'])
        self.assertEqual(self.classes(root, 'hp-end'), ['hp-end hp-s1 team-a', 'hp-end hp-s2 x Y_2'])
        self.assertEqual(self.classes(root, 'hp-label'), ['hp-label hp-dot-label'])  # labels stay muted
        for hp in ('hp-line', 'hp-area', 'hp-dot'):  # the marks inside the group inherit
            self.assertTrue(all(cls == hp for cls in self.classes(root, hp)), hp)

    def test_only_the_classes_change(self):
        """The same bytes once the classes are taken out: ids (the series
        key ignores the class), tips and table do not change."""
        c = corpus()['classed']
        plain = Chart(c.id, c.title, [Mark(m.kind, m.name, m.xs, m.ys, labels=m.labels) for m in c.marks])
        svg, table = render(c)
        want, want_table = render(plain)
        self.assertEqual(table, want_table)
        for cls in (' team-a', ' x Y_2', ' dot-c'):
            svg = svg.replace(cls + '"', '"')
        self.assertEqual(svg, want)

    def test_empty_and_normalised(self):
        t = [T0 + timedelta(minutes=n) for n in range(3)]

        def chart(*css: str) -> Chart:
            return Chart('e', 'x', [Mark('line', 'a', t, [1, 2, 3], css=css[0]), Mark('line', 'b', t, [3, 2, 1], css=css[1])])

        plain = render(Chart('e', 'x', [Mark('line', 'a', t, [1, 2, 3]), Mark('line', 'b', t, [3, 2, 1])]))
        for blank in ('', ' ', '   '):
            with self.subTest(css=blank):
                self.assertEqual(render(chart(blank, blank)), plain)
        self.assertEqual(render(chart('  a   b ', 'c ')), render(chart('a b', 'c')))
        self.assertIn('class="hp-series hp-s1 a b"', render(chart('  a   b ', ''))[0])

    def test_bars_boxes_candles_waterfalls(self):
        """Every kind: a candle's Up and Down keys both, after hp-up and
        hp-down. A waterfall is its chart's only series, so it has no
        legend (and no Total key to leave unclassed) here."""
        cats = ['a', 'b']
        bars = ET.fromstring(render(Chart('b', 'x', [Mark('bar', 'p', cats, [1, 2], css='q'),
                                                     Mark('bar', 'r', cats, [2, 1])]))[0])
        self.assertEqual(self.classes(bars, 'hp-key'), ['hp-key hp-s1 q', 'hp-key hp-s2'])
        self.assertEqual(self.classes(bars, 'hp-series'), ['hp-series hp-s1 q', 'hp-series hp-s2'])
        self.assertTrue(all(cls == 'hp-bar' for cls in self.classes(bars, 'hp-bar')))
        boxes = ET.fromstring(render(Chart('x', 'x', [Mark('box', 'p', cats, samples=[[1, 2, 3], [2, 3]], css='bx'),
                                                      Mark('box', 'r', cats, stats=[(1, 2, 3, 4, 5), None],
                                                           css='by bz')]))[0])
        self.assertEqual(self.classes(boxes, 'hp-key'), ['hp-key hp-s1 bx', 'hp-key hp-s2 by bz'])
        t = [T0 + timedelta(minutes=n) for n in range(3)]
        k = candle('k', t, [1, 2, 3], [2, 3, 4], [0, 1, 2], [1.5, 1.5, 3.5])
        k.css = 'stock'
        root = ET.fromstring(render(Chart('k', 'x', [k, Mark('line', 'MA', t, [1, 2, 3], css='avg')]))[0])
        self.assertEqual(self.classes(root, 'hp-key'), ['hp-key hp-s1 hp-up stock', 'hp-key hp-s1 hp-down stock',
                                                        'hp-key hp-s2 avg'])
        self.assertEqual(self.classes(root, 'hp-series'), ['hp-series hp-s1 stock', 'hp-series hp-s2 avg'])
        self.assertEqual(self.classes(root, 'hp-end'), ['hp-end hp-s2 avg'])
        self.assertTrue(all(c.get('class').split()[-1] in ('hp-up', 'hp-down', 'hp-ohlc') for c in candles(root)))
        wf = ET.fromstring(render(Chart('w', 'x', [Mark('waterfall', 'w', ['a', 'b', 'c'], [3, -1, None],
                                                        totals=[False, False, True], css='flow')]))[0])
        self.assertEqual(self.classes(wf, 'hp-series'), ['hp-series hp-s1 flow'])
        self.assertEqual(self.classes(wf, 'hp-key'), [])

    def test_rejects(self):
        """As Go: names of ASCII letters, digits, '-' and '_', starting with
        a letter, not hp or hp-* in any case, at most 64 bytes; checked on
        every kind, boxes and candles included."""
        t = [T0]
        long = 'a' * 65
        for css, want in (('pd-team tor!', r"'pd-team tor!' has an invalid name 'tor!': use ASCII letters, "
                                           r"digits, '-' and '_', starting with a letter$"),
                          ('a\tb', r".* invalid name 'a\\tb'"), ('1st', ".* invalid name '1st'"),
                          ('-x', ".* invalid name '-x'"), ('café', '.* invalid name'),
                          ('hp-s3', r"name 'hp-s3' is reserved \(hp and hp-\* are hyperplot's\)$"),
                          ('ok HP-x', "name 'HP-x' is reserved"), ('hp', "name 'hp' is reserved"),
                          ('Hp', "name 'Hp' is reserved"),
                          (long, f"name '{long}' is longer than 64 bytes$"), (None, 'None is not a string'),
                          ('hp-' + long, "name 'hp-a+' is longer than 64 bytes$")):  # Go's order: length first
            with self.subTest(css=css):
                with self.assertRaisesRegex(ValueError, r"^mark 1 \(line 'Toronto'\): css " + want):
                    render(Chart('r', 'x', [Mark('line', 'a', t, [1]), Mark('line', 'Toronto', t, [1], css=css)]))
        for m in (Mark('box', 'b', ['a'], samples=[[1]], css='hp-x'), candle('k', t, [1], [2], [0], [1])):
            m.css = 'hp-x'
            with self.subTest(kind=m.kind):
                with self.assertRaisesRegex(ValueError, rf"^mark 0 \({m.kind} '[bk]'\): css name 'hp-x' is reserved"):
                    render(Chart('r', 'x', [m]))
        for ok in ('a' * 64, 'hpx', 'hp_x', 'xhp-', 'A-_9'):  # reserved only as hp or a prefix hp-
            with self.subTest(css=ok):
                self.assertIn(f' {ok}"', render(Chart('r', 'x', [Mark('line', 'a', t, [1], css=ok)]))[0])

    def test_fixture_reader(self):
        """A mark's "class" becomes its css; none is ''."""
        c = chart_from_input({'id': 'fc', 'title': 'Classes', 'marks': [
            {'type': 'line', 'name': 'a', 'class': 'team-a b', 'x': {'floats': [0, 1]}, 'y': [1, 2]},
            {'type': 'line', 'name': 'b', 'x': {'floats': [0, 1]}, 'y': [2, 1]}]})
        self.assertEqual([m.css for m in c.marks], ['team-a b', ''])
        root = ET.fromstring(render(c)[0])
        self.assertEqual(self.classes(root, 'hp-series'), ['hp-series hp-s1 team-a b', 'hp-series hp-s2'])


def annot_els(root: ET.Element) -> list[ET.Element]:
    """The elements of g.hp-annot, in document order."""
    (g,) = [el for el in root if el.get('class') == 'hp-annot']
    return list(g)


def span_x(el: ET.Element) -> tuple[float, float]:
    """A span path's left and right x (d is M x0,y0 H x1 V y1 H x0 Z)."""
    x0, _, x1, _, back = re.fullmatch(r'M([^,]+),([^H]+)H([^V]+)V([^H]+)H([^Z]+)Z', el.get('d')).groups()
    assert x0 == back
    return float(x0), float(x1)


def ann_labels(root: ET.Element) -> dict[str, ET.Element]:
    """The annotation labels in g.hp-labels, by id."""
    (g,) = [el for el in root if el.get('class') == 'hp-labels']
    return {el.get('id'): el for el in g if '-a-' in (el.get('id') or '')}


def desc(root: ET.Element) -> str:
    return root.find(SVG + 'desc').text


class Annotations(unittest.TestCase):
    """RuleX, SpanX and SpanY (Go's W13 marks): g.hp-annot's place and
    elements, the -a- ids, author classes, geometry (the 1 px minimum,
    reversed and missing ranges, outside a fixed domain, bands), labels,
    the description and the extents."""

    def test_structure(self):
        """g.hp-annot after g.hp-grid and before rect.hp-band-hl and
        g.hp-marks, clipped and aria-hidden, with no transform; rules and
        x spans are x-anchored, a y span is not; ids and label ids."""
        root = ET.fromstring(render(game())[0])
        kids = [el.get('class') for el in root]
        self.assertEqual(kids.index('hp-annot'), kids.index('hp-grid') + 1)
        self.assertLess(kids.index('hp-annot'), kids.index('hp-marks'))
        (g,) = [el for el in root if el.get('class') == 'hp-annot']
        self.assertEqual((g.get('clip-path'), g.get('aria-hidden')), ('url(#gm-clip)', 'true'))
        els = annot_els(root)
        self.assertEqual([local(el) for el in els], ['line'] * 4 + ['path'] * 5)
        self.assertEqual([el.get('class') for el in els],
                         ['hp-rule hp-rule-x hp-xa period'] * 4 + ['hp-span hp-xa pp-edm'] * 3 +
                         ['hp-span hp-xa pp-tor', 'hp-span hp-xa'])
        self.assertTrue(all(re.fullmatch('gm-a-[0-9a-f]{8}', el.get('id')) for el in els))
        self.assertEqual(len({el.get('id') for el in els}), 9)
        labels = ann_labels(root)
        self.assertEqual([el.text for el in labels.values()], ['2nd', '3rd', 'OT'])  # "far" is outside the domain
        self.assertEqual([el.get('id') for el in labels.values()], [el.get('id') + '-l' for el in els[:3]])
        self.assertTrue(all(el.get('class') == 'hp-label hp-rule-label hp-xa' for el in labels.values()))
        for el in root.iter():
            self.assertIsNone(el.get('transform'))
        band = ET.fromstring(render(corpus()['annot-band'])[0])
        kids = [el.get('class') for el in band]
        self.assertEqual(kids.index('hp-annot') + 1, kids.index('hp-band-hl'))
        (zone,) = [el for el in annot_els(band) if el.get('class') == 'hp-span']
        self.assertEqual(ann_labels(band)[zone.get('id') + '-l'].get('class'), 'hp-label hp-rule-label')
        self.assertNotIn('hp-annot', render(corpus()['line-linear'])[0])  # no annotation marks, no group

    def test_keys(self):
        """{chart}-a-{annKey}: one key set in mark order over the drawn
        annotations, from "{type}:{from}[/{to}]:{label}" (spec §4.1), so a
        repeated range gets a second key and an id ignores author classes."""
        root = ET.fromstring(render(game())[0])
        want = keys(['rulex:20:2nd', 'rulex:40:3rd', 'rulex:60:OT', 'rulex:70:far', 'spanx:4.2/6.2:',
                     'spanx:31/33:', 'spanx:46/47.3:', 'spanx:32.1/34.1:', 'spanx:60/65:'])
        self.assertEqual([el.get('id') for el in annot_els(root)], ['gm-a-' + k for k in want])
        t = [T0, T0 + timedelta(minutes=10)]
        twice = ET.fromstring(render(Chart('tw', 'x', [Mark('line', 'a', t, [1, 2]), SpanX([t[0]] * 2, [t[1]] * 2),
                                                       SpanY(1, 1.5, 'z', css='q')]))[0])
        span = 'spanx:2026-03-03T14:00:00Z/2026-03-03T14:10:00Z:'
        self.assertEqual([el.get('id') for el in annot_els(twice)],
                         ['tw-a-' + k for k in keys([span, span, 'spany:1/1.5:z'])])
        self.assertEqual(keys([span, span])[1], fnv1a(span + '#1'))
        band = ET.fromstring(render(corpus()['annot-band'])[0])  # categories are their own keys; undrawn take none
        self.assertEqual([el.get('id') for el in annot_els(band)],
                         ['an-a-' + k for k in keys(['rulex:b:mid', 'spanx:a/b:top two', 'spany:0/4:Wild card'])])

    def test_geometry(self):
        """A span is at least 1 px wide from x(from); one that reaches the
        domain's end ends at the plot's edge; a rule sits on a half pixel,
        one past a fixed domain still drawn (the clip cuts it)."""
        root = ET.fromstring(render(game())[0])
        left, top, right, bottom = map(float, root.get('data-hp-plot').split())
        px = lambda v: left + v / 65 * (right - left)  # noqa: E731
        els = annot_els(root)
        for el, v in zip(els[:4], (20, 40, 60, 70)):
            self.assertEqual(el.get('x1'), el.get('x2'))
            self.assertEqual(float(el.get('x1')), math.floor(px(v) + 0.5) + 0.5)
            self.assertEqual((float(el.get('y1')), float(el.get('y2'))), (top, bottom))
        self.assertGreater(float(els[3].get('x1')), right)  # 70, outside [0, 65]: emitted, clipped
        for el, (f, t) in zip(els[4:], ((4.2, 6.2), (31, 33), (46, 47.3), (32.1, 34.1), (60, 65))):
            x0, x1 = span_x(el)
            self.assertAlmostEqual(x0, px(f), places=1)
            self.assertAlmostEqual(x1, max(px(t), px(f) + 1), places=1)
        self.assertEqual(span_x(els[-1])[1], right)
        narrow = ET.fromstring(render(Chart('n', 'x', [Mark('line', 'a', [0, 65], [0, 1]),
                                                        SpanX([46, 46, 10], [46.001, 46, 9])], width=240,
                                            x_domain=(0, 65)))[0])
        widths = [round(x1 - x0, 2) for x0, x1 in map(span_x, annot_els(narrow))]
        self.assertEqual(widths, [1, 1])  # shorter than a pixel, equal ends; 10 to 9 is not drawn
        flat = ET.fromstring(render(Chart('f', 'x', [Mark('line', 'a', [0, 1], [0, 10]), SpanY(5, 5)]))[0])
        (zone,) = annot_els(flat)
        self.assertRegex(zone.get('d'), f'^M{NUMBER},({NUMBER})H{NUMBER}V({NUMBER})H')
        y0, y1 = (float(v) for v in re.match(r'M[^,]+,([^H]+)H[^V]+V([^H]+)H', zone.get('d')).groups())
        self.assertAlmostEqual(y1 - y0, 1)

    def test_missing_and_reversed_never_raise(self):
        """Data never raises: missing, non-finite, huge, reversed ends and
        categories the axis lacks are simply not drawn."""
        t = [T0, T0 + timedelta(minutes=10)]
        cases = [
            Chart('a', 'x', [Mark('line', 'a', [0, 1], [0, 1]), RuleX([None, float('nan'), 1e301, float('inf'), 0.5]),
                             SpanX([0.8, None, 0, float('nan')], [0.2, 1, None, 1]), SpanY(None, 1),
                             SpanY(2, 1), SpanY(float('inf'), 1)]),
            Chart('b', 'x', [Mark('line', 'a', t, [0, 1]), RuleX([None]), SpanX([t[1]], [t[0]])]),
            Chart('c', 'x', [Mark('bar', 'a', ['p', 'q'], [1, 2]), RuleX(['r']), SpanX(['q', 'p'], ['p', 'r'])]),
        ]
        for c, n in zip(cases, (1, 0, 0)):
            with self.subTest(chart=c.id):
                svg, table = render(c)
                self.assertEqual(len(annot_els(ET.fromstring(svg))), n)
                self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])
        self.assertEqual(ET.fromstring(render(cases[0])[0]).get('data-hp-x'), 'linear 0 1')  # the bad ends join nothing

    def test_outside_a_fixed_domain(self):
        """A rule exactly on the domain's end is drawn and its label flips
        left; one past it is drawn, clipped, unlabelled and undescribed; so
        is a span outside, and a span across the start is described but
        has no label when it would start before the plot."""
        root = ET.fromstring(render(game())[0])
        _, _, right, _ = map(float, root.get('data-hp-plot').split())
        labels = list(ann_labels(root).values())
        self.assertEqual(labels[-1].get('text-anchor'), 'end')  # OT at 60 of 65: no room to its right
        edge = ET.fromstring(render(Chart('e', 'x', [Mark('line', 'a', [0, 60], [0, 1]), RuleX([60], ['end'])],
                                          width=240, x_domain=(0, 60)))[0])
        (rule,) = annot_els(edge)
        _, _, r, _ = map(float, edge.get('data-hp-plot').split())
        self.assertEqual(float(rule.get('x1')), r - 0.5)  # the half pixel inside the plot's edge (r is whole here)
        self.assertEqual([el.get('text-anchor') for el in ann_labels(edge).values()], ['end'])
        self.assertNotIn('far', desc(root))
        win = ET.fromstring(render(corpus()['annot-time'])[0])
        self.assertEqual([el.text for el in ann_labels(win).values()], ['Deploy', 'SLO'])
        self.assertEqual(len(annot_els(win)), 5)
        self.assertIn('Marked: Deploy at 14:02:00. Shaded: Maint from 13:58:00 to 14:01:00. Shaded on the y axis: '
                      'SLO from 20 to 45.', desc(win))
        far = ET.fromstring(render(Chart('o', 'x', [Mark('line', 'a', [0, 10], [0, 1]), SpanX([20], [30], ['away']),
                                                    SpanY(5, 6, 'high')], x_domain=(0, 10), y_domain=(0, 1)))[0])
        self.assertEqual(len(annot_els(far)), 2)
        self.assertEqual(ann_labels(far), {})
        self.assertNotIn('Shaded', desc(far))

    def test_labels(self):
        """Greedy in mark order at the top of the plot: right of a rule,
        flipped left when that collides or leaves the plot, dropped when
        both do; a span's label only inside its range, never flipped."""
        xs = [0, 100]
        c = Chart('l', 'x', [Mark('line', 'a', xs, [0, 1]), RuleX([50, 40, 45], ['first', 'second', 'third']),
                             SpanX([10, 60, 80], [40, 61, 82], ['wide', 'narrow', 'second'])],
                  width=400, x_domain=(0, 100))
        root = ET.fromstring(render(c)[0])
        labels = {el.text: el for el in ann_labels(root).values()}
        self.assertEqual(list(labels), ['first', 'second', 'wide'])  # third fits neither side; narrow not inside
        self.assertEqual((labels['first'].get('text-anchor'), labels['second'].get('text-anchor')), ('start', 'end'))
        _, top, _, _ = map(float, root.get('data-hp-plot').split())
        self.assertTrue(all(float(el.get('y')) == top + 12 for el in labels.values()))
        x0, _ = span_x(annot_els(root)[3])
        self.assertEqual(float(labels['wide'].get('x')), round(x0 + 4, 2))
        for el in labels.values():
            self.assertNotIn('period', el.get('class'))
        # A span whose from is just before the domain is labelled when its
        # label still starts inside the plot, as in Go: the test is the
        # label's box, not whether from is in the domain.
        pre = Chart('p', 'x', [Mark('line', 'a', [0, 10], [0, 1]), SpanX([-0.05, 3], [2, 6], ['Pre', 'Mid'])],
                    x_domain=(0, 10))
        self.assertEqual([el.text for el in ann_labels(ET.fromstring(render(pre)[0])).values()], ['Pre', 'Mid'])

    def test_extents(self):
        """RuleX values and drawn SpanX ranges join an automatic x domain
        (before it is widened to ticks), a drawn SpanY the y domain; a
        fixed domain is kept."""
        root = ET.fromstring(render(corpus()['annot-auto'])[0])
        self.assertEqual(root.get('data-hp-x'), 'linear -5 25')  # the reversed 8 to 1 adds nothing
        self.assertEqual(root.get('data-hp-y'), 'linear -4 2')
        t = [T0, T0 + timedelta(minutes=10)]
        late = T0 + timedelta(minutes=30)
        root = ET.fromstring(render(Chart('t', 'x', [Mark('line', 'a', t, [1, 2]), RuleX([late])]))[0])
        self.assertEqual(root.get('data-hp-x'), f'time {epoch_ms(T0)} {epoch_ms(late)}')
        self.assertEqual(ET.fromstring(render(game())[0]).get('data-hp-x'), 'linear 0 65')
        band = ET.fromstring(render(corpus()['annot-band'])[0])
        self.assertEqual(band.get('data-hp-x'), 'band')
        self.assertEqual(tips(band)['xs'], [float(x) for x in tips(band)['xs']])
        self.assertEqual([r['k'] for r in tips(band)['rows']], ['a', 'b', 'c'])  # annotations add no category

    def test_bands(self):
        """On categories a rule is at its band's centre and a span covers
        whole bands; the hover payload and the table are the data's only."""
        root = ET.fromstring(render(corpus()['annot-band'])[0])
        t = tips(root)
        rule, span, zone = annot_els(root)
        self.assertAlmostEqual(float(rule.get('x1')), math.floor(t['xs'][1] + 0.5) + 0.5)
        left, _, right, _ = map(float, root.get('data-hp-plot').split())
        self.assertEqual(span_x(span), (left, round(left + 2 * t['bw'], 2)))
        self.assertEqual(span_x(zone), (left, right))
        self.assertEqual(len(t['rows'][0]['v']), 2)
        self.assertNotIn('mid', render(corpus()['annot-band'])[1])

    def test_description(self):
        """In-domain annotations, the first five of each kind, in mark
        order, then how many more."""
        c = Chart('d', 'x', [Mark('line', 'a', [0, 10], [0, 1]), RuleX(list(range(8)), ['r0', '', 'r2', '', '', '', '', '']),
                             SpanX([1, 3], [2, 4], ['one', '']), SpanY(0, 0.5)], unit=' ms')
        self.assertEqual(desc(ET.fromstring(render(c)[0])),
                         'Line chart of a. X axis 0 to 10. Y axis 0 to 1 ms. Marked: r0 at 0; at 1; r2 at 2; at 3; at 4; '
                         '3 more marks. Shaded: one from 1 to 2; from 3 to 4. Shaded on the y axis: from 0 ms to 0.5 ms.')
        one = Chart('o', 'x', [Mark('line', 'a', [0, 10], [0, 1]), RuleX(list(range(6)))])
        self.assertTrue(desc(ET.fromstring(render(one)[0])).endswith('Marked: at 0; at 1; at 2; at 3; at 4; 1 more mark.'))
        # An empty chart is "Empty chart." alone, as Go's: its drawn SpanY
        # is not described.
        empty = ET.fromstring(render(Chart('e', 'x', [SpanY(0, 1, 'zone')]))[0])
        self.assertEqual(len(annot_els(empty)), 1)
        self.assertEqual(desc(empty), 'Empty chart.')

    def test_classes(self):
        """Author classes as a Mark's: normalised, written last on each
        line and path, never on labels; empty is the same bytes as none,
        and the ids do not change."""
        def chart(css: str) -> Chart:
            return Chart('k', 'x', [Mark('line', 'a', [0, 10], [0, 1]), RuleX([5], ['five'], css=css),
                                    SpanX([1], [2], ['s'], css=css), SpanY(0, 0.5, 'y', css=css)])
        plain = render(chart(''))
        self.assertEqual(render(chart('   ')), plain)
        svg = render(chart(' team  b '))[0]
        self.assertEqual(svg.replace(' team b"', '"'), plain[0])
        root = ET.fromstring(svg)
        self.assertEqual([el.get('class') for el in annot_els(root)],
                         ['hp-rule hp-rule-x hp-xa team b', 'hp-span hp-xa team b', 'hp-span team b'])
        self.assertTrue(all('team' not in el.get('class') for el in ann_labels(root).values()))
        for m, kind in ((RuleX([1], css='hp-x'), 'rulex'), (SpanX([1], [2], css='ok 1x'), 'spanx'),
                        (SpanY(1, 2, css='a' * 65), 'spany')):
            with self.subTest(kind=kind):
                with self.assertRaisesRegex(ValueError, rf'^mark 1 \({kind}\): css '):
                    render(Chart('r', 'x', [Mark('line', 'a', [0, 10], [0, 1]), m]))

    def test_rejects(self):
        """As Go: an x kind other than the chart's, and labels or ends that
        do not match the values in length, named by the mark's index in
        Chart.marks."""
        line = Mark('line', 'a', [0, 10], [0, 1])
        bad = [
            (RuleX([T0]), r"^mark 1 \(rulex\): xs holds times, but the chart's x values are numbers$"),
            (SpanX(['a'], ['b']), r"^mark 1 \(spanx\): from_ and to holds categories, but the chart's x values are "),
            (RuleX([1, 2], ['a']), r'^mark 1 \(rulex\): labels has 1 values but xs has 2$'),
            (SpanX([1, 2], [3]), r'^mark 1 \(spanx\): to has 1 values but from_ has 2$'),
            (SpanX([1], [3], ['a', 'b']), r'^mark 1 \(spanx\): labels has 2 values but from_ has 1$'),
            (RuleX([1], []), r'^mark 1 \(rulex\): labels has 0 values but xs has 1$'),  # [] is not None
            (SpanX([1], [3], []), r'^mark 1 \(spanx\): labels has 0 values but from_ has 1$'),
            (SpanY(1, 2, None), r'^mark 1 \(spany\): label None is not a string$'),
            (RuleX([1, 'a']), r'^mark 1 \(rulex\): x values of kinds'),
        ]
        for m, want in bad:
            with self.subTest(mark=m):
                with self.assertRaisesRegex(ValueError, want):
                    render(Chart('r', 'x', [line, m]))
        with self.assertRaisesRegex(ValueError, r'^mark 2 \(rulex\)'):  # indexed among all marks, rules included
            render(Chart('r', 'x', [Rule(1), line, RuleX(['c'])]))
        with self.assertRaisesRegex(ValueError,
                                    "^marks: draw Mark, Cells, Bins, Bullet, Rule, RuleX, SpanX, SpanY and Shape values$"):
            render(Chart('r', 'x', [line, 'rule']))
        # A chart whose data marks have no x values draws no x annotations,
        # and takes any kind for them, even with an x domain (as Go).
        root = ET.fromstring(render(corpus()['annot-only'])[0])
        self.assertEqual([el.get('class') for el in annot_els(root)], ['hp-span'])
        root = ET.fromstring(render(Chart('d', 'x', [Mark('line', 'a', [], []), RuleX([T0, None]), SpanY(0, 1)],
                                          x_domain=(0, 10)))[0])
        self.assertEqual(root.get('data-hp-x'), 'linear 0 10')
        self.assertEqual([el.get('class') for el in annot_els(root)], ['hp-span'])

    def test_slide(self):
        """A sliding window: the annotations keep their ids from frame to
        frame and move with their x values, as the series do."""
        t = [T0 + timedelta(minutes=5 * n) for n in range(9)]

        def frame(n: int) -> Chart:
            return Chart('sw', 'Window', [Mark('line', 'p', t[:n + 7], list(range(n + 7))),
                                          RuleX([t[3], t[7]], ['deploy', 'next']),
                                          SpanX([t[0] - timedelta(minutes=2)], [t[1]], ['maint']), SpanY(1, 3)],
                         x_domain=(t[n], t[n + 6]), animate=True, width=240, height=120)

        svgs = [render(frame(n))[0] for n in (0, 1)]
        a, b = (ET.fromstring(svg) for svg in svgs)
        self.assertEqual([el.get('id') for el in annot_els(a)], [el.get('id') for el in annot_els(b)])
        ra, rb = (float(annot_els(r)[0].get('x1')) for r in (a, b))
        self.assertLess(rb, ra)  # the window moved right, so the rule moved left
        for svg in svgs:
            self.assertEqual(hpcheck.check_spec(svg.encode()), [])

    def test_fixture_reader(self):
        """rulex with x, spanx with from and to (x-value objects), spany
        with numbers; labels and class optional, a spany's one label."""
        c = chart_from_input({'id': 'fr', 'title': 'Annotations', 'marks': [
            {'type': 'line', 'name': 'a', 'x': {'floats': [0, 1]}, 'y': [1, 2]},
            {'type': 'rulex', 'x': {'floats': [0.5]}, 'labels': ['half'], 'class': 'period'},
            {'type': 'spanx', 'from': {'floats': [0.1, 0.6]}, 'to': {'floats': [0.2, 0.9]}, 'labels': ['p', '']},
            {'type': 'spany', 'from': 0, 'to': 1.5, 'labels': ['zone'], 'class': ''},
            {'type': 'spany', 'from': 1, 'to': 2}]})
        self.assertEqual(c.marks[1:], [RuleX([0.5], ['half'], 'period'), SpanX([0.1, 0.6], [0.2, 0.9], ['p', '']),
                                       SpanY(0, 1.5, 'zone'), SpanY(1, 2)])
        t = chart_from_input({'id': 't', 'marks': [{'type': 'rulex', 'x': {'times': ['2026-03-03T14:00:00Z']}},
                                                   {'type': 'spanx', 'from': {'categories': ['a']},
                                                    'to': {'categories': ['b']}}]})
        self.assertEqual(t.marks, [RuleX([T0]), SpanX(['a'], ['b'])])
        with self.assertRaisesRegex(ValueError, 'one label, not 2'):
            chart_from_input({'id': 'y', 'marks': [{'type': 'spany', 'from': 0, 'to': 1, 'labels': ['a', 'b']}]})



def circles(root: ET.Element) -> list[ET.Element]:
    """The bubbles (circle.hp-bubble), in document order."""
    return [el for el in root.iter(SVG + 'circle') if 'hp-bubble' in (el.get('class') or '').split()]


def plot_box(root: ET.Element) -> tuple[float, float, float, float]:
    return tuple(map(float, root.get('data-hp-plot').split()))


class Bubbles(unittest.TestCase):
    """Dots with sizes: the sqrt scale and its clamp, missing sizes, the
    padding of an automatic time domain and the fit of automatic linear
    ones (two layouts, as the brief pins them), parts
    in the payload, titles and tables, the description, labels and the
    errors. The bubbles-* charts of the corpus also pass the checker's spec
    checks (test_spec_checks), the part-column join rule among them."""

    def test_fixture(self):
        """bubble-xy: radii 16, 8, 3.2 and 0 on a fixed max; the null size
        has no circle, point or row; values, titles and the point table's
        two part columns."""
        svg, table = rendered('bubble-xy')['chart']
        root = ET.fromstring(svg)
        self.assertEqual([el.get('r') for el in circles(root)], ['16', '8', '3.2', '0'])
        self.assertTrue(all(el.get('class') == 'hp-dot hp-bubble' and el.get('fill-opacity') == '0.55'
                            for el in circles(root)))
        t = tips(root)
        self.assertEqual(t['mode'], 'xy')
        self.assertEqual(len(t['pts']), 4)
        self.assertEqual([r['v'][0][2] for r in t['rows']],
                         ['40; Requests 5K', '60; Requests 1.25K', '42; Requests 200', '70; Requests 0'])
        self.assertEqual([el.find(SVG + 'title').text for el in circles(root)][2], 'us-east · 2.3: 42; Requests 200')
        self.assertIn('<th scope="col">Series</th><th scope="col">X</th><th scope="col" data-hp-part="">Y</th>'
                      '<th scope="col" data-hp-part="Requests">Requests</th></tr></thead>', table)
        self.assertEqual(cells(table), [['eu-west', '40', '5K'], ['eu-west', '60', '1.25K'],
                                        ['us-east', '42', '200'], ['us-east', '70', '0']])
        self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])

    def test_scale(self):
        """r = radius·sqrt(size/max), max automatic (the largest drawn size,
        across series) or fixed; a size above a fixed max draws past the
        radius; plain dots keep r 4."""
        auto = Chart('sc', 'Scale', [Mark('dot', 'a', [1, 2], [1, 2], size=[100, 25]),
                                     Mark('dot', 'b', [3], [3], size=[4]), Mark('dot', 'c', [4], [4])],
                     x_domain=(0, 5), y_domain=(0, 5))
        root = ET.fromstring(render(auto)[0])
        self.assertEqual([el.get('r') for el in circles(root)], ['20', '10', '4'])
        plain = [el for el in root.iter(SVG + 'circle') if el.get('class') == 'hp-dot']
        self.assertEqual([el.get('r') for el in plain], ['4'])
        fixed = Chart('sf', 'Fixed', [Mark('dot', 'a', [1, 2], [1, 2], size=[100, 400])], x_domain=(0, 5),
                      y_domain=(0, 5), bubble=Bubble(max=100, radius=12))
        self.assertEqual([el.get('r') for el in circles(ET.fromstring(render(fixed)[0]))], ['12', '24'])

    def test_clamp(self):
        """A radius is clamped to a quarter of the plot's shorter side, and
        the description counts the clamped bubbles."""
        svg, _ = render(corpus()['bubbles-clamped'])
        root = ET.fromstring(svg)
        l, t, r, b = plot_box(root)
        most = min(r - l, b - t) / 4
        self.assertEqual([float(el.get('r')) for el in circles(root)], [10, most, most])
        self.assertIn('Size, 1 to 400 (shown as area). 2 bubbles are drawn smaller than their sizes, to fit the plot.',
                      root.find(SVG + 'desc').text)
        one = Chart('c1', 'One', [Mark('dot', 'c', [1, 2], [1, 2], size=[1, 9])], width=240, height=120,
                    bubble=Bubble(max=1, radius=15))
        self.assertIn(' 1 bubble is drawn smaller than its size, to fit the plot.',
                      ET.fromstring(render(one)[0]).find(SVG + 'desc').text)

    def test_missing_sizes(self):
        """A missing, NaN, infinite, negative or too large size, like a
        missing y, is a point not plotted: no circle, point, row or table
        row, and its y does not join the domain. A size of 0 is drawn."""
        c = Chart('ms', 'Missing', [Mark('dot', 'a', [1, 2, 3, 4, 5, 6, 7, 8],
                                         [1, 2, 3, 4, 5, 6, None, 1000],
                                         size=[1, None, float('nan'), float('inf'), -1, 1e301, 1, 0])])
        svg, table = render(c)
        root = ET.fromstring(svg)
        self.assertEqual(len(circles(root)), 2)
        self.assertEqual([r['k'] for r in tips(root)['rows']], ['1', '8'])
        self.assertEqual(table.count('<tr id='), 2)
        self.assertEqual(circles(root)[1].get('r'), '0')
        self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])
        none = Chart('mn', 'None', [Mark('dot', 'a', [1, 2], [1, 2], size=[None, -3])])
        root = ET.fromstring(render(none)[0])
        self.assertEqual((circles(root), tips(root)['rows']), ([], []))
        self.assertEqual(root.find(SVG + 'desc').text, 'Bubble chart of a. X axis 1 to 2. Y axis 0 to 1.')

    def test_all_zero(self):
        """Every size 0 with an automatic max: every radius 0, a note in the
        description, and no padding (the domains of plain dots)."""
        svg, _ = render(corpus()['bubbles-zero'])
        root = ET.fromstring(svg)
        self.assertEqual([el.get('r') for el in circles(root)], ['0', '0'])
        self.assertTrue(root.find(SVG + 'desc').text.endswith(
            'Size, 0 (shown as area). Every size is zero, so no bubble shows.'))
        plain = ET.fromstring(render(Chart('bz', 'Zero', [Mark('dot', 'z', [1, 2], [1, 2])]))[0])
        for attr in ('data-hp-x', 'data-hp-y', 'data-hp-plot'):
            self.assertEqual(root.get(attr), plain.get(attr), attr)

    def unpadded(self, c: Chart) -> ET.Element:
        """The chart's first layout: the same chart with plain dots."""
        marks = [Mark(m.kind, m.name, m.xs, m.ys) for m in c.marks]
        return ET.fromstring(render(Chart(c.id, c.title, marks, width=c.width, height=c.height,
                                          x_domain=c.x_domain, y_domain=c.y_domain))[0])

    @staticmethod
    def tick_labels(root: ET.Element, axis: str) -> list[str]:
        """The tick labels of the x or y axis, in order."""
        g = next(g for g in root.iter(SVG + 'g') if g.get('class') == f'hp-axis hp-axis-{axis}')
        return [t.text for t in g.iter(SVG + 'text') if t.get('class') == 'hp-tick']

    def same_layout(self, a: ET.Element, b: ET.Element) -> None:
        """a and b have the same domains and plot rectangle."""
        for attr in ('data-hp-x', 'data-hp-y', 'data-hp-plot'):
            self.assertEqual(a.get(attr), b.get(attr), attr)

    def test_fit(self):
        """bubble_fit on literal numbers: the rounded domain is kept when
        every bubble fits it at r·S/P (an exact fit and a large bubble mid
        range included), and otherwise extended to v ± r·S/(P − 2R) past
        every bubble, R the largest radius; never across zero, evaluated
        left to right, and kept when nothing is drawn or the result is not
        finite."""
        self.assertIsNone(bubble_fit(0, 100, 200, []))
        self.assertIsNone(bubble_fit(0, 100, 200, [(50, 40)]))  # 50 ± 40·100/200: 30 to 70
        self.assertIsNone(bubble_fit(-100, 100, 200, [(-80, 20)]))  # -80 − 20·200/200 = -100 exactly
        # Just past it the domain jumps: -80.5 − 20·200/160 = -105.5, and the
        # other end is extended only where its own bubble needs it.
        self.assertEqual(bubble_fit(-100, 100, 200, [(-80.5, 20)]), (-105.5, 100))
        self.assertEqual(bubble_fit(-100, 100, 200, [(-80.5, 20), (90, 10)]), (-105.5, 102.5))  # 90 + 10·200/160
        # Never across zero: a low end at 0 or above stays there, a high end
        # at 0 or below too (the bubble at that edge is cut).
        self.assertEqual(bubble_fit(0, 10, 100, [(1, 20), (9, 20)]), (0, 9 + 20 * 10 / 60))
        self.assertEqual(bubble_fit(-10, 0, 100, [(-1, 20), (-9, 20)]), (-9 - 20 * 10 / 60, 0))
        self.assertEqual(bubble_fit(2, 10, 100, [(3, 20), (9, 20)]), (3 - 20 * 8 / 60, 9 + 20 * 8 / 60))
        self.assertEqual(bubble_fit(2, 10, 100, [(2.5, 20), (9, 5)]), (0, 10))  # 2.5 − 20·8/60 < 0: held at 0
        self.assertIsNone(bubble_fit(0, 10, 100, [(1, 20)]))  # clamped back to 0..10: kept
        # Left to right: (10·0.7)/150, which differs from 10·(0.7/150) here.
        self.assertEqual(bubble_fit(-0.35, 0.35, 170, [(0.35, 10)]), (-0.35, 0.39666666666666667))
        self.assertIsNone(bubble_fit(-1.7e308, 1.7e308, 200, [(1.7e308, 20)]))  # S overflows
        self.assertIsNone(bubble_fit(0, 1e300, 200, [(9e299, 20)]))  # 1.025e300 is past MAX_VALUE: not a valid value

    def test_padding_linear(self):
        """Automatic linear x and y: the first layout rounds them to 0..10
        (steps of 5, 343 px) and 0..100 (steps of 50, 170 px); the r-20
        bubble at (9.5, 98) does not fit either, so each high end goes to
        v + r·S/(P − 2R), the low ends stay at 0, nothing is rounded
        again (the ticks stay on the first layout's steps, 5 and 50), and
        the plot is laid out again (here in the same rectangle)."""
        c = Chart('pl', 'Pad', [Mark('dot', 'a', [1, 4, 9.5], [12, 40, 98], size=[1, 1, 4])], width=400, height=200)
        first = self.unpadded(c)
        self.assertEqual((first.get('data-hp-x'), first.get('data-hp-y')), ('linear 0 10', 'linear 0 100'))
        self.assertEqual(plot_box(first), (33, 8, 376, 178))
        root = ET.fromstring(render(c)[0])
        self.assertEqual(root.get('data-hp-x'), f'linear 0 {number(9.5 + 20 * 10 / 303)}')
        self.assertEqual(root.get('data-hp-y'), f'linear 0 {number(98 + 20 * 100 / 130)}')
        self.assertEqual(plot_box(root), (33, 8, 376, 178))
        self.assertEqual(self.tick_labels(root, 'x'), ['0', '5', '10'])
        self.assertEqual(self.tick_labels(root, 'y'), ['0', '50', '100'])
        l, t, r, b = plot_box(root)
        big = circles(root)[2]
        self.assertLessEqual(float(big.get('cx')) + float(big.get('r')), r)
        self.assertGreaterEqual(float(big.get('cy')) - float(big.get('r')), t)

    def test_fit_keeps(self):
        """Bubbles inside the rounded domains change nothing: a large one
        mid range, and one at a zero edge, which the zero clamp keeps at
        0..10 and 0..100 (it is cut); the chart is laid out as with plain
        dots."""
        for c in (Chart('fk', 'Mid', [Mark('dot', 'a', [1, 5, 9], [10, 50, 90], size=[1, 9, 1])], width=400, height=200),
                  Chart('fz', 'Edge', [Mark('dot', 'a', [0, 3, 10], [0, 37, 100], size=[4, 1, 0])], width=400, height=200)):
            with self.subTest(chart=c.id):
                root = ET.fromstring(render(c)[0])
                self.same_layout(root, self.unpadded(c))
                self.assertEqual((root.get('data-hp-x'), root.get('data-hp-y')), ('linear 0 10', 'linear 0 100'))

    @staticmethod
    def services(width: float, height: float) -> Chart:
        """The charttypes bubble tile's data: y 130..330, x 24..72, sizes
        to 46,000 on a fixed max of 50,000 at radius 14."""
        return Chart('sv', 'Services', [
            Mark('dot', 'web', [58, 34, 46, 24], [180, 130, 270, 220], size=[46000, 21000, 9000, 3500]),
            Mark('dot', 'batch', [72, 40, 64], [300, 330, 230], size=[28000, 12000, 5000])],
            width=width, height=height, unit=' ms', bubble=Bubble(max=50000, radius=14, label='Requests'))

    def test_fit_cases(self):
        """The design brief's cases. The services tile at 320 x 160 rounds
        to x 20..80 (263 px) and y 100..350 (112 px), and every bubble
        fits (the r-9.07 one at y 130 reaches 109.75, the r-6.86 one at
        330 reaches 345.3): kept, as with plain dots (it was 0..400). In a
        72 px plot (320 x 120) the one at 130 reaches 98.5, so y is
        extended past every bubble by r·250/(72 − 2R), R = 14·sqrt(0.92):
        unround ends from the bubbles at 130 (r 14·sqrt(0.42)) and 330 (r
        14·sqrt(0.24)), with the first layout's ticks every 50 inside
        them (a step for the wider span alone would be 100), 12.5 px
        apart, not under TICK_GAP_Y, so not thinned. Bars 30..50 with bubbles at 320 x 160 round to
        0..60 (112 px), which every bubble fits (it was -20..80)."""
        tile = self.services(320, 160)
        root = ET.fromstring(render(tile)[0])
        self.same_layout(root, self.unpadded(tile))
        self.assertEqual((root.get('data-hp-x'), root.get('data-hp-y')), ('linear 20 80', 'linear 100 350'))
        self.assertEqual(plot_box(root), (33, 26, 296, 138))
        short = ET.fromstring(render(self.services(320, 120))[0])
        self.assertEqual(plot_box(short), (33, 26, 296, 98))
        big = 14 * math.sqrt(46000 / 50000)
        lo = 130 - 14 * math.sqrt(21000 / 50000) * 250 / (72 - 2 * big)
        hi = 330 + 14 * math.sqrt(12000 / 50000) * 250 / (72 - 2 * big)
        self.assertEqual(short.get('data-hp-y'), f'linear {number(lo)} {number(hi)}')
        self.assertEqual(short.get('data-hp-x'), 'linear 20 80')
        self.assertEqual(self.tick_labels(short, 'y'), ['100', '150', '200', '250', '300', '350'])
        self.assertEqual(self.tick_labels(short, 'y'), self.tick_labels(self.unpadded(self.services(320, 120)), 'y'))
        cats = ['a', 'b', 'c', 'd']
        bars = Chart('bb', 'Bars', [Mark('bar', 'reqs', cats, [30, 45, 38, 50]),
                                    Mark('dot', 'lat', cats, [32, 41, 47, 35], size=[10, 40, 20, 30])],
                     width=320, height=160, bubble=Bubble(radius=18))
        self.assertEqual(ET.fromstring(render(bars)[0]).get('data-hp-y'), 'linear 0 60')

    def test_fit_holds_x(self):
        """A kept linear x stays as the first layout drew it when the
        other axis moves the plot: y 0..80 (step 20, 170 px) is extended
        for the r-40 bubble at 78 to 78 + 40·80/90, which keeps step 20
        and adds the tick 100, whose wider label narrows the plot from 280
        to 273 px; x 0..10 keeps its step of 2 (6 ticks at 280 px) rather
        than the step of 5 an automatic x would take at 273 px."""
        c = Chart('hx', 'Held', [Mark('dot', 'a', [1, 5, 8.5], [10, 78, 40], size=[1, 4, 1])], width=330, height=200,
                  bubble=Bubble(radius=40))
        first = self.unpadded(c)
        self.assertEqual(plot_box(first), (26, 8, 306, 178))
        self.assertEqual(self.tick_labels(first, 'y'), ['0', '20', '40', '60', '80'])
        root = ET.fromstring(render(c)[0])
        self.assertEqual(root.get('data-hp-y'), f'linear 0 {number(78 + 40 * 80 / 90)}')
        self.assertEqual(self.tick_labels(root, 'y'), ['0', '20', '40', '60', '80', '100'])
        self.assertEqual(plot_box(root), (33, 8, 306, 178))
        self.assertEqual(root.get('data-hp-x'), 'linear 0 10')
        self.assertEqual(self.tick_labels(root, 'x'), ['0', '2', '4', '6', '8', '10'])
        plain = ET.fromstring(render(Chart('hp', 'Plain', [Mark('dot', 'a', [1, 5, 8.5], [10, 78, 40])],
                                           width=323, height=200))[0])
        self.assertEqual(plot_box(plain), (26, 8, 299, 178))  # 273 px wide
        self.assertEqual(self.tick_labels(plain, 'x'), ['0', '5', '10'])

    @staticmethod
    def first_and_final(c: dict) -> tuple[ET.Element, ET.Element]:
        """A fixture-style chart's first layout (every size 0, so no
        bubble is drawn and nothing is fitted) and its final one."""
        zero = {**c, 'marks': [{**m, 'size': [0] * len(m['size'])} for m in c['marks']]}
        return (ET.fromstring(render(chart_from_input(zero))[0]), ET.fromstring(render(chart_from_input(c))[0]))

    @staticmethod
    def tick_places(root: ET.Element, axis: str) -> list[float]:
        """The positions of the x or y axis's tick labels, in order."""
        g = next(g for g in root.iter(SVG + 'g') if g.get('class') == f'hp-axis hp-axis-{axis}')
        return [float(t.get(axis)) for t in g.iter(SVG + 'text') if t.get('class') == 'hp-tick']

    def assert_keeps_ticks(self, first: ET.Element, final: ET.Element, axis: str) -> None:
        """The axis was extended and keeps the first layout's step: its
        ticks are every k-th multiple of it inside the domain, k 1 unless
        they would crowd the plot (thin_steps), so every first-layout tick
        k steps from them is among them (each one, with k 1). At least two
        are drawn, and with more than two and k over 1 they are the room
        apart that k is for (TICK_GAP_Y on y; on x the widest label at 7 px
        a character and TICK_GAP_X)."""
        attr = f'data-hp-{axis}'
        self.assertNotEqual(first.get(attr), final.get(attr), f'{axis} not extended')
        want, got = self.tick_labels(first, axis), self.tick_labels(final, axis)
        num = lambda s: float(s.replace(MINUS, '-').replace(',', ''))  # noqa: E731
        self.assertGreaterEqual(len(want), 2, axis)
        self.assertGreaterEqual(len(got), 2, axis)
        self.assertEqual(got, sorted(got, key=num), axis)
        step = float(f'{num(want[1]) - num(want[0]):.6g}')  # a 1, 2 or 5 step, without the labels' float noise
        k = round((num(got[1]) - num(got[0])) / step)
        self.assertGreaterEqual(k, 1, axis)

        def on(s: str) -> bool:  # a whole number of k steps from got[0]
            q = num(s) / step
            return abs(q - round(q)) < 1e-3 and (round(q) - round(num(got[0]) / step)) % k == 0
        self.assertTrue(all(on(g) for g in got), f'{axis}: {got} not on {k}·{step}')
        self.assertTrue(all(abs(num(b) - num(a) - k * step) < 1e-3 * step for a, b in zip(got, got[1:])), f'{axis}: {got}')
        self.assertLessEqual({w for w in want if on(w)}, set(got), axis)
        if k > 1 and len(got) > 2:
            at = self.tick_places(final, axis)
            room = TICK_GAP_Y if axis == 'y' else max(len(g) for g in got) * 7 + TICK_GAP_X
            self.assertGreaterEqual(min(abs(b - a) for a, b in zip(at, at[1:])), room - 0.02, axis)

    def test_fit_ticks_regressions(self):
        """An extended axis keeps the first layout's tick step (the sweep
        that found these: a step chosen for the wider span left no
        multiple of it inside a narrow plot's unround domain, so an axis
        had 0 or 1 labels). c1856 and c1812: x had no label; m1 and m3:
        short plots whose y is extended. With the step kept, a wider domain
        fits more of its multiples into the plot: c2543's y (0.0002 apart
        in a 70 px plot, 7.95 px) and c2172's x (1,000 apart, -34000 and
        its neighbours running into each other) are thinned to every other
        one (thin_steps), as is m1's y."""
        cases = {
            'c1856': ({'id': 'c1856', 'title': '', 'width': 200, 'height': 194, 'bubble': {'radius': 60, 'max': 0},
                       'marks': [{'type': 'dot', 'name': 'a',
                                  'x': {'floats': [65.517472092, 81.449176828, 69.6906767, 80.474657042, 74.582836601]},
                                  'y': [43.235, 70.927, 54.328, 14.026, 98.307],
                                  'size': [100, 100, 66.544, 48.048, 15.257]}]},
                      'x', ['60', '70', '80', '90']),
            'c1812': ({'id': 'c1812', 'title': 'Title', 'width': 220, 'height': 177, 'bubble': {'radius': 40, 'max': 0},
                       'marks': [{'type': 'dot', 'name': 'a', 'x': {'floats': [0.318164526, 0.336834775]},
                                  'y': [96.258, 92.027], 'size': [100, 100]}]},
                      'x', ['0.31', '0.32', '0.33', '0.34']),
            'm1': ({'id': 'm1', 'title': '', 'width': 320, 'height': 104, 'bubble': {'radius': 24, 'max': 0},
                    'marks': [{'type': 'dot', 'name': 'a', 'x': {'floats': [0, 100]}, 'y': [1469.4, 1484.7],
                               'size': [1, 1]}]},
                   'y', ['1460', '1470', '1480', '1490']),
            'm3': ({'id': 'm3', 'title': '', 'width': 320, 'height': 120, 'bubble': {'radius': 40, 'max': 0},
                    'marks': [{'type': 'dot', 'name': 'a', 'x': {'floats': [0, 100]}, 'y': [-55.9, 34.2],
                               'size': [1, 1]}]},
                   'y', ['-100', '-50', '0', '50', '100']),
            'c2543': ({'id': 'c2543', 'title': '', 'width': 320, 'height': 100, 'ticks': {'x': 2, 'y': 2},
                       'bubble': {'radius': 20, 'max': 0},
                       'marks': [{'type': 'dot', 'name': 'a', 'x': {'floats': [55.330188, -5.927202]},
                                  'y': [0.007737, 0.006977], 'size': [100, 100]}]},
                      'y', ['0.0066', '0.007', '0.0074', '0.0078', '0.0082']),
            'c2172': ({'id': 'c2172', 'title': 'Title', 'width': 200, 'height': 163, 'standalone': True,
                       'bubble': {'radius': 40, 'max': 0},
                       'marks': [{'type': 'dot', 'name': 'a',
                                  'x': {'floats': [-33230.152169196, -31418.784159919, -31602.607185189]},
                                  'y': [84.388, 71.026, 99.9], 'size': [100, 100, 68.824]}]},
                      'x', ['-34000', '-32000']),
        }
        for name, (c, axis, want) in cases.items():
            with self.subTest(case=name):
                first, final = self.first_and_final(c)
                self.assert_keeps_ticks(first, final, axis)
                self.assertEqual(self.tick_labels(final, axis), want)

    def test_thin_keeps_zero(self):
        """Where every k-th multiple from the lowest would drop a 0 the
        first layout drew, the thinned ticks are the multiples of k·step,
        0 among them, even one fewer: c14's y (-0.06 to 0.1 by 0.02,
        every other one) and c906's x (-0.0002 to 0.0006 by 0.0002). The
        sweep that found them: -0.06, -0.02, 0.02, ... and -0.0002,
        0.0002, 0.0006 were drawn. y is thinned on the first layout's
        plot height, which is the final one's."""
        cases = {
            'c14': ({'id': 'c14', 'title': 'Title', 'width': 320, 'height': 125, 'standalone': True,
                     'bubble': {'radius': 40, 'max': 150},
                     'marks': [{'type': 'dot', 'name': 'a',
                                'x': {'floats': [-50.844001, 7.921854, 97.659531, -48.391561]},
                                'y': [-0.000195, 0.023798, 0.050166, -0.024666],
                                'size': [99.983, 76.878, 93.806, 69.197]}]},
                    'y', ['-0.04', '-0.02', '0', '0.02', '0.04', '0.06'], ['-0.04', '0', '0.04', '0.08']),
            'c906': ({'id': 'c906', 'title': '', 'width': 320, 'height': 169, 'bubble': {'radius': 40, 'max': 50},
                      'marks': [{'type': 'dot', 'name': 'a', 'x': {'floats': [0.000505, -1.8e-05]},
                                 'y': [-162.732001, -366.03539], 'size': [32.061, 82.183]}]},
                     'x', ['-0.0002', '0', '0.0002', '0.0004', '0.0006'], ['0', '0.0004']),
        }
        for name, (c, axis, first_want, want) in cases.items():
            with self.subTest(case=name):
                first, final = self.first_and_final(c)
                self.assertEqual(self.tick_labels(first, axis), first_want)
                self.assertEqual(self.tick_labels(final, axis), want)
                self.assert_keeps_ticks(first, final, axis)
                (_, t0, _, b0), (_, t1, _, b1) = plot_box(first), plot_box(final)
                self.assertEqual(b0 - t0, b1 - t1)

    def test_thin_steps(self):
        """thin_steps keeps the multiples of k·step, the same floats as
        steps', k the smallest that puts them room px apart but at most
        m − 1, when they are as many as every k-th from the lowest or
        zero is among the multiples and they are at least two (zero
        stays); otherwise every k-th from the lowest. Go's linearTicks
        (TestLinearTicksThin) and Node's thinSteps share the table."""
        cases = (
            ((20, 120, 20, 36, TICK_GAP_Y), [40, 80, 120]),  # 7.2 px apart: every other one, as many as from 20
            ((20, 120, 20, 100, TICK_GAP_Y), [20, 40, 60, 80, 100, 120]),  # 20 px: all
            ((-0.35, 0.95, 0.1, 50, TICK_GAP_Y), [n * 0.1 for n in (0, 4, 8)]),  # 3.85 px: every 4th, one fewer than from -0.3, but 0 among them
            ((25, 55, 10, 20, TICK_GAP_Y), [30, 50]),  # 6.7 px: the multiples of 20 leave one, no 0: from the lowest
            ((0, 10, 5, 4, TICK_GAP_Y), [0, 10]),  # 2 px: at most every 2nd of three
            ((-55.9, 34.2, 20, 50, TICK_GAP_Y), [-40, 0]),  # 11.1 px: every 2nd, as many as from -40
            ((-0.085169, 0.07259, 0.05, 30, TICK_GAP_Y), [-0.05, 0.05]),  # the multiples of 0.1 leave only 0: from the lowest
            ((-6.456905, 3.141578, 2, 30, TICK_GAP_Y), [-4, 0]),  # -6, -2, 2 from the lowest would drop 0
            ((-3, 5, 1, 24, TICK_GAP_Y), [0, 4]),  # every 4th: -3, 1, 5 from the lowest would drop 0
        )
        for args, want in cases:
            with self.subTest(args=args):
                got = thin_steps(*args)
                self.assertEqual(got, want)
                self.assertFalse(any(v == 0 and math.copysign(1, v) < 0 for v in got), got)  # no -0
                lo, hi, step = args[:3]
                every = [n * step for n in range(math.ceil(lo / step - 1e-9), math.floor(hi / step + 1e-9) + 1)]
                self.assertLessEqual(set(got), set(every))

    def test_fit_ticks_grid(self):
        """Over a grid of plot sizes, radii and data ranges, every axis the
        bubbles extend keeps the first layout's step and its ticks, or
        every k-th of the multiples where they would crowd the plot
        (assert_keeps_ticks), and a kept axis keeps its ticks exactly."""
        extended = 0
        for width in (200, 260, 320):
            for height in (100, 140, 200):
                for radius in (14, 30, 60):
                    for xs, ys in (([65.5, 81.5, 70.2], [10, 90, 43]), ([0.318, 0.3368, 0.33], [96.3, 92.0, 94.1]),
                                   ([0, 100, 50], [1469.4, 1484.7, 1477]), ([-3337, -3108, -3200], [-55.9, 34.2, 0.3])):
                        c = {'id': 'g', 'title': '', 'width': width, 'height': height,
                             'bubble': {'radius': radius, 'max': 0},
                             'marks': [{'type': 'dot', 'name': 'a', 'x': {'floats': xs}, 'y': ys, 'size': [100, 60, 20]}]}
                        first, final = self.first_and_final(c)
                        for axis in ('x', 'y'):
                            with self.subTest(width=width, height=height, radius=radius, x=xs[0], axis=axis):
                                if first.get(f'data-hp-{axis}') == final.get(f'data-hp-{axis}'):
                                    self.assertEqual(self.tick_labels(final, axis), self.tick_labels(first, axis))
                                else:
                                    extended += 1
                                    self.assert_keeps_ticks(first, final, axis)
        self.assertGreater(extended, 100)

    def test_fit_threshold(self):
        """At the fit threshold the domain jumps from round ends to extended
        ones (accepted, as with candles): y 0..100 in 170 px keeps an r-20
        bubble at 88 (88 + 20·100/170 is 99.8) and extends for one at 89,
        to 89 + 20·100/130."""
        for top, want in ((88, 'linear 0 100'), (89, f'linear 0 {number(89 + 20 * 100 / 130)}')):
            with self.subTest(top=top):
                c = Chart('ft', 'Threshold', [Mark('dot', 'a', [2, 8], [12, top], size=[1, 4])], x_domain=(0, 10),
                          width=400, height=200)
                self.assertEqual(ET.fromstring(render(c)[0]).get('data-hp-y'), want)

    def test_fit_zero(self):
        """Never across zero: y 0.4..6 rounds to 0..6 (130 px); the r-20
        bubble at 0.4 does not fit, but the low end stays at 0 and that
        bubble is cut, while the high end makes room for the r-6.67 one at
        6. x 0..100 (277 px) is kept: its low end is held at 0 for the
        bubble at 2, and 97 + 6.67·100/237 stays below 100."""
        c = Chart('fz', 'Near zero', [Mark('dot', 'a', [2, 30, 55, 97], [0.4, 2.5, 4, 6], size=[900, 300, 200, 100])],
                  width=320, height=160)
        root = ET.fromstring(render(c)[0])
        self.assertEqual(root.get('data-hp-x'), 'linear 0 100')
        self.assertEqual(root.get('data-hp-y'), f'linear 0 {number(6 + 20 * math.sqrt(100 / 900) * 6 / 90)}')
        l, t, r, b = plot_box(root)
        big = circles(root)[0]
        self.assertGreater(float(big.get('cy')) + float(big.get('r')), b)  # cut by the plot's bottom edge

    def test_padding_time(self):
        """An automatic time domain is padded by a duration rounded down to
        the microsecond; one point first gets the one-point widening (±30 s),
        then the padding."""
        for xs in ([T0, T0 + timedelta(seconds=7)], [T0]):
            with self.subTest(points=len(xs)):
                c = Chart('pt', 'Time', [Mark('dot', 'a', xs, [5] * len(xs), size=[1] * len(xs))], width=300, height=150)
                l1, t1, r1, b1 = plot_box(self.unpadded(c))
                rmax = min(20, min(r1 - l1, b1 - t1) / 4)
                lo, hi = xs[0], xs[-1]
                if lo == hi:
                    lo, hi = lo - timedelta(seconds=30), hi + timedelta(seconds=30)
                by = timedelta(microseconds=math.floor(Fraction((hi - lo) // timedelta(microseconds=1))
                                                       * Fraction(rmax) / Fraction(r1 - l1 - 2 * rmax)))
                root = ET.fromstring(render(c)[0])
                self.assertEqual(root.get('data-hp-x'), f'time {epoch_ms(lo - by)} {epoch_ms(hi + by)}')
                self.assertGreater(by, timedelta(0))

    def test_no_padding(self):
        """A band x and given domains are never padded or fitted (the clip
        cuts); the automatic y beside a given x, and the automatic x beside
        a given y, still are."""
        band = Chart('nb', 'Bands', [Mark('dot', 'a', ['p', 'q'], [1, 2], size=[1, 2])])
        root = ET.fromstring(render(band)[0])
        self.assertEqual(root.get('data-hp-x'), 'band')
        self.assertNotEqual(root.get('data-hp-y'), self.unpadded(band).get('data-hp-y'))
        fx = Chart('nx', 'Fixed x', [Mark('dot', 'a', [0, 10], [0, 10], size=[1, 2])], x_domain=(0, 10))
        root = ET.fromstring(render(fx)[0])
        self.assertEqual(root.get('data-hp-x'), 'linear 0 10')
        self.assertNotEqual(root.get('data-hp-y'), self.unpadded(fx).get('data-hp-y'))
        fy = Chart('ny', 'Fixed y', [Mark('dot', 'a', [0, 10], [0, 10], size=[1, 2])], y_domain=(0, 10))
        root = ET.fromstring(render(fy)[0])
        self.assertEqual(root.get('data-hp-y'), 'linear 0 10')
        self.assertNotEqual(root.get('data-hp-x'), self.unpadded(fy).get('data-hp-x'))
        both =Chart('nf', 'Fixed', [Mark('dot', 'a', [0, 10], [0, 10], size=[1, 2])], x_domain=(0, 10),
                     y_domain=(0, 10))
        root = ET.fromstring(render(both)[0])
        self.assertEqual((root.get('data-hp-x'), root.get('data-hp-y')), ('linear 0 10', 'linear 0 10'))
        tw = corpus()['bubbles-time']  # a fixed window slides: kept exactly
        self.assertEqual(ET.fromstring(render(tw)[0]).get('data-hp-x'), f'time {epoch_ms(tw.x_domain[0])} '
                         f'{epoch_ms(tw.x_domain[1])}')

    def test_mixed_and_parts(self):
        """Bubbles beside plain dots: plain values have no parts and their
        size cell is the missing form; beside a line or bars the flat
        table gives the bubble series a Y and a size column (headed by the
        series name and the label), and the description adds the sizes."""
        svg, table = render(corpus()['bubbles-mixed'])
        root = ET.fromstring(svg)
        self.assertEqual([r['v'][0][2] for r in tips(root)['rows']], ['1; Size 9', '2; Size 4', '3; Size 1', '2', '1'])
        self.assertEqual(cells(table)[3:], [[None, 'plain', '2', None], [None, 'plain', '1', None]])
        self.assertTrue(root.find(SVG + 'desc').text.startswith('Scatter plot of big, plain.'))
        svg, table = render(corpus()['bubbles-line'])
        root = ET.fromstring(svg)
        self.assertEqual(tips(root)['mode'], 'x')
        self.assertEqual(tips(root)['rows'][1]['v'][1], [2, 'obs', chr(0x2013)])
        self.assertIn('<th scope="col" data-hp-part="">obs</th><th scope="col" data-hp-part="Size">Size</th>', table)
        self.assertEqual(cells(table)[0], ['1', '1.5', '10'])
        # x 0..2 (step 0.5, 583 px): the r-10 bubble at 0 does not fit, so x
        # is extended, its low end held at 0 and its high end 2 + 20·2/543;
        # y 1..3 (290 px) fits both bubbles and is kept.
        self.assertEqual(root.find(SVG + 'desc').text,
                         'Line chart of trend, obs. X axis 0 to 2.073664825. Y axis 1 to 3. Size, 10 to 40 (shown as area).')
        root = ET.fromstring(render(corpus()['bubbles-bars'])[0])
        self.assertEqual(tips(root)['mode'], 'band')
        self.assertEqual(tips(root)['rows'][0]['v'][1], [2, 's', '2; Size 1'])

    def test_repeated_x(self):
        """Bubbles at one x beside a line or bars merge part by part, as in
        Go, so the table's part cells still join to the row's value."""
        for c in (Chart('rb', 'Bars', [Mark('bar', 'n', ['a', 'b'], [3, 1]),
                                       Mark('dot', 's', ['a', 'a', 'b'], [2, 1, 4], size=[1, 2, None])]),
                  Chart('rl', 'Line', [Mark('line', 'n', [0, 1], [3, 1]),
                                       Mark('dot', 's', [0, 0], [2, 1], size=[1, 2])])):
            with self.subTest(chart=c.id):
                svg, table = render(c)
                self.assertEqual(tips(ET.fromstring(svg))['rows'][0]['v'][1], [2, 's', '2, 1; Size 1, 2'])
                self.assertEqual(cells(table)[0], ['3', '2, 1', '1, 2'])
                self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])

    def test_format_unit_and_label(self):
        """bubble.format and bubble.unit write the size, as the chart's unit
        the y; the label names the part, the column and the description."""
        c = Chart('fu', 'Format', [Mark('dot', 'a', [1, 2], [3, 4], size=[1500, 3000])], unit=' ms',
                  bubble=Bubble(label='Load <x>', unit=' req', format=lambda v: f'{v:.0f}'))
        svg, table = render(c)
        root = ET.fromstring(svg)
        self.assertEqual(tips(root)['rows'][1]['v'][0][2], '4 ms; Load <x> 3000 req')
        self.assertIn('data-hp-part="Load &lt;x&gt;">Load &lt;x&gt;</th>', table)
        self.assertTrue(root.find(SVG + 'desc').text.endswith(' Size, Load <x>, 1500 to 3000 req (shown as area).'))
        self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])
        timed = corpus()['bubbles-time']
        self.assertTrue(ET.fromstring(render(timed)[0]).find(SVG + 'desc').text.endswith(
            ' Size, Requests, 400 req (shown as area).'))  # inside the window only

    def test_compact(self):
        """The compact size form, as Go's formatSize and the Node example's
        (the same table as render.test.mjs, written by Go): never "0" for a
        positive size, the suffix chosen after rounding, scientific from
        1e15 and under 1e-4."""
        for v, want in ((0, '0'), (12, '12'), (0.25, '0.25'), (200, '200'), (12.345, '12.35'), (999.9, '999.9'), (999.96, '1K'),
                        (1250, '1.25K'), (5000, '5K'), (12345, '12.35K'), (1234, '1.234K'), (999960, '1M'), (999940, '999.9K'), (4.8e6, '4.8M'),
                        (2.5e9, '2.5B'), (7e12, '7T'), (9.9994e14, '999.9T'), (9.9995e14, '1×10¹⁵'), (9.9996e14, '1×10¹⁵'),
                        (1.234e15, '1.234×10¹⁵'), (1.0625e15, '1.062×10¹⁵'), (5e21, '5×10²¹'), (3.14159e18, '3.142×10¹⁸'),
                        (1e-4, '0.0001'), (9.9996e-5, '1×10⁻⁴'), (1.5e-5, '1.5×10⁻⁵'), (1.125e-5, '1.12×10⁻⁵'),
                        (1.234e-7, '1.23×10⁻⁷'), (1.5e-9, '1.5×10⁻⁹'), (999.9499999999999, '1,000')):
            with self.subTest(v=v):
                self.assertEqual(compact(v), want)
        self.assertEqual(compact(5e-324), '4.94×10⁻³²⁴')  # subnormal: a correct form (Go writes "0×10⁻³⁰⁸")

    def test_label_sanitised(self):
        """A bubble label is cleaned as Go's sizeLabel cleans it: the
        characters XML cannot carry dropped, "Size" when nothing is left,
        so the payload's parts, the table's data-hp-part and the
        description agree."""
        for label, part, desc in (('\x10', 'Size', ' Size, 1 to 2 (shown as area).'),
                                  ('Lo\x10ad', 'Load', ' Size, Load, 1 to 2 (shown as area).'),
                                  ('Size', 'Size', ' Size, 1 to 2 (shown as area).')):
            with self.subTest(label=label):
                c = Chart('sl', 'Label', [Mark('dot', 'a', [1, 2], [3, 4], size=[1, 2])], bubble=Bubble(label=label))
                svg, table = render(c)
                root = ET.fromstring(svg)
                self.assertEqual(tips(root)['rows'][0]['v'][0][2], f'3; {part} 1')
                self.assertIn(f'data-hp-part="{part}">{part}</th>', table)
                self.assertTrue(root.find(SVG + 'desc').text.endswith(desc), root.find(SVG + 'desc').text)
                self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])

    def test_labels(self):
        """A labelled bubble's label starts 3 px past its edge; a plain
        dot's 7 px right of its centre, as before."""
        root = ET.fromstring(render(corpus()['bubbles-mixed'])[0])
        labels = [el for el in root.iter(SVG + 'text') if el.get('class') == 'hp-label hp-dot-label']
        self.assertEqual([el.text for el in labels], ['a', 'c<'])
        for el, b in zip(labels, (circles(root)[0], circles(root)[2])):
            self.assertAlmostEqual(float(el.get('x')), float(b.get('cx')) + float(b.get('r')) + 3, delta=0.011)

    def test_unchanged_without_sizes(self):
        """A bubble scale with no sized dot is ignored: the same bytes."""
        c = corpus()['line-linear']
        with_scale = Chart(c.id, c.title, c.marks, bubble=Bubble(max=10, radius=30, label='x', unit='u'))
        self.assertEqual(render(with_scale), render(c))

    def test_does_not_modify_the_chart(self):
        c = corpus()['bubbles-time']
        sizes = list(c.marks[0].size)
        first = render(c)
        self.assertEqual(c.marks[0].size[:1] + c.marks[0].size[4:], sizes[:1] + sizes[4:])
        self.assertEqual(render(c), first)

    def test_rejects(self):
        mk = [Mark('dot', 'a', [1, 2], [1, 2], size=[1, 2])]
        for bad, msg in (
                (Chart('r1', 'x', [Mark('dot', 'a', [1, 2], [1, 2], size=[1])]),
                 r"mark 0 \(dot 'a'\): size has 1 values but xs has 2"),
                (Chart('r2', 'x', [Mark('line', 'l', [1], [1], size=[1])]), r"mark 0 \(line 'l'\): size is for dots only"),
                (Chart('r3', 'x', [Mark('box', 'b', ['a'], samples=[[1]], size=[1])]), 'size is for dots only'),
                (Chart('r4', 'x', mk, bubble=Bubble(max=-3)), 'bubble.max -3 is not a positive finite number'),
                (Chart('r5', 'x', mk, bubble=Bubble(max=float('nan'))), 'bubble.max nan is not'),
                (Chart('r6', 'x', mk, bubble=Bubble(max=float('inf'))), 'bubble.max inf is not'),
                (Chart('r7', 'x', mk, bubble=Bubble(radius=1001)), r'bubble.radius 1001 is out of range \(1 to 1000\)'),
                (Chart('r8', 'x', mk, bubble=Bubble(radius=0.5)), 'bubble.radius 0.5 is out of range'),
                (Chart('r9', 'x', mk, bubble=Bubble(radius=-1)), 'bubble.radius -1 is out of range'),
                (Chart('ra', 'x', [], bubble=Bubble(radius=float('nan'))), 'bubble.radius nan is out of range')):
            with self.subTest(chart=bad.id):
                with self.assertRaisesRegex(ValueError, msg):
                    render(bad)
        for ok in (Bubble(max=0, radius=0), Bubble(max=1e-9, radius=1), Bubble(radius=1000)):
            render(Chart('ok', 'x', mk, bubble=ok))

    def test_fixture_reader(self):
        """A dot's size (null: missing) and the chart's bubble object, all
        of its fields optional."""
        c = chart_from_input({'id': 'fb', 'bubble': {'max': 10, 'radius': 12, 'label': 'Load', 'unit': ' u'},
                              'marks': [{'type': 'dot', 'name': 'a', 'x': {'floats': [1, 2]}, 'y': [1, 2],
                                         'size': [3, None]}]})
        self.assertEqual(c.marks[0].size, [3, None])
        self.assertEqual(c.bubble, Bubble(max=10, radius=12, label='Load', unit=' u'))
        self.assertEqual(chart_from_input({'id': 'fe', 'marks': []}).bubble, Bubble())
        self.assertEqual(chart_from_input({'id': 'fp', 'bubble': {'label': 'L'}, 'marks': []}).bubble, Bubble(label='L'))
        with self.assertRaisesRegex(ValueError, 'bubble is an object'):
            chart_from_input({'id': 'fx', 'bubble': [1], 'marks': []})


def shape_els(root: ET.Element) -> list[ET.Element]:
    """The shape paths (path.hp-shape), in document order."""
    return [el for el in root.iter(SVG + 'path') if 'hp-shape' in (el.get('class') or '').split()]


def axis_x(root: ET.Element) -> ET.Element:
    (g,) = [el for el in root if el.get('class') == 'hp-axis hp-axis-x']
    return g


def domain(root: ET.Element, attr: str) -> tuple[float, float]:
    """A linear data-hp-x or data-hp-y's domain."""
    kind, lo, hi = root.get(attr).split()
    assert kind == 'linear'
    return float(lo), float(hi)


def radii(d: str) -> list[tuple[float, float]]:
    """The (rx, ry) of every arc command in path data d."""
    return [(float(rx), float(ry)) for rx, ry in re.findall(r'A([^,]+),([^,]+),', d)]


class Shapes(unittest.TestCase):
    """Shapes (Go's Shape, spec §3.3 "Shapes"): figures in data units as
    one path.hp-shape.hp-xa per mark, first in g.hp-annot, with no id, key
    or row; which figures are drawn; their extents; the description; and
    Chart.equal_scale and x_no_line. The shapes-* charts of the corpus
    also pass the checker's spec checks (test_spec_checks)."""

    def fixture_docs(self) -> dict:
        svg, table = rendered('annotations-shape')['chart']
        return {'chart': hpcheck.parse_xml(svg.encode()), 'table': hpcheck.parse_table(table.encode())}

    def test_fixture_assertions(self):
        """Every server assertion of annotations-shape, the should ones
        too (the checker only warns on those): counts, classes, the d and
        class patterns, the rule's id and the description's words."""
        _, checks = fixture('annotations-shape')
        docs = self.fixture_docs()
        for a in checks['server']:
            with self.subTest(sel=a['sel'], note=a.get('note', '')):
                self.assertEqual(hpcheck.check_assert(a, docs[a.get('in', 'chart')]), [])

    def test_reference_paths(self):
        """On the reference's plot box (the fixture's client geometry) the
        path data are the reference's bytes: Go's command forms, its
        radii (r·kx, r·ky), sweeps and large-arc flags."""
        doc, checks = fixture('annotations-shape')
        with open(os.path.join(FIXTURES, 'annotations-shape', 'chart.svg'), encoding='utf-8') as f:
            want = [el.get('d') for el in shape_els(ET.fromstring(f.read()))]
        p = plan(chart_from_input(doc['chart']))
        p.left, p.top, p.right, p.bottom = checks['client']['geometry']['plot']
        p.x.bind(p.left, p.right)
        p.y.bind(p.top, p.bottom)
        got = [d for m in p.c.marks if isinstance(m, Shape) and (d := shape_path(p, m.figures))]
        self.assertEqual(got, want)

    def test_output(self):
        """Shapes come first in g.hp-annot, before the rule whatever the
        mark order, stroked or filled, with their author classes last, no
        id, title or tabindex; the rule keeps the id it has without them,
        and no label of a shape is drawn."""
        svg, table = rendered('annotations-shape')['chart']
        root = ET.fromstring(svg)
        els = annot_els(root)
        self.assertEqual([el.get('class') for el in els],
                         ['hp-shape hp-shape-fill hp-xa ice', 'hp-shape hp-xa boards', 'hp-shape hp-xa lines',
                          'hp-shape hp-xa', 'hp-rule hp-rule-x hp-xa mark'])
        for el in els[:4]:
            self.assertIsNone(el.get('id'))
            self.assertIsNone(el.get('tabindex'))
            self.assertEqual(list(el), [])
        self.assertEqual([(el.get('fill'), el.get('fill-opacity'), el.get('stroke')) for el in els[:2]],
                         [('currentColor', '0.04', None), ('none', None, 'currentColor')])
        self.assertEqual(els[1].get('stroke-opacity'), '0.3')
        self.assertEqual(els[4].get('id'), 'as-a-' + fnv1a('rulex:25:'))
        doc, _ = fixture('annotations-shape')
        plain = dict(doc['chart'], marks=[m for m in doc['chart']['marks'] if m['type'] != 'shape'])
        self.assertEqual(annot_els(ET.fromstring(render(chart_from_input(plain))[0]))[0].get('id'), els[4].get('id'))
        self.assertEqual(ann_labels(root), {})
        self.assertNotIn('rink', table)

    def test_figures_not_drawn(self):
        """A missing, non-finite or too large number, a negative radius (or
        zero, for a circle or an arc) and an arc whose end is not after its
        start draw nothing, and never raise; a rectangle with radius 0 keeps
        its corner arcs. A shape with nothing to draw writes no element,
        but g.hp-annot is still written."""
        line = Mark('dot', 'a', [0, 10], [0, 10])
        bad = [shape_line(None, 0, 1, 1), shape_line(0, float('nan'), 1, 1), shape_line(0, 0, float('inf'), 1),
               shape_line(0, 0, 1, 1e301), shape_circle(1, 1, 0), shape_circle(1, 1, -1), shape_arc(1, 1, 0, 0, 90),
               shape_arc(1, 1, 1, 90, 90), shape_arc(1, 1, 1, 90, 0), shape_rect(0, 0, 1, 1, -1),
               shape_rect(0, 0, 1, 1, None), shape_line('1', 0, 1, 1)]
        for f in bad:
            with self.subTest(figure=f):
                root = ET.fromstring(render(Chart('nd', 'x', [line, Shape([f], css='gone')]))[0])
                self.assertEqual(annot_els(root), [])
        root = ET.fromstring(render(Chart('sq', 'x', [line, Shape([shape_rect(10, 0, 0, 10)])],
                                          x_domain=(0, 10), y_domain=(0, 10)))[0])
        (el,) = shape_els(root)
        L, T, R, B = plot_box(root)
        self.assertEqual(el.get('d'), f'M{num(L)},{num(T)}H{num(R)}A0,0,0,0,1,{num(R)},{num(T)}V{num(B)}'
                                      f'A0,0,0,0,1,{num(R)},{num(B)}H{num(L)}A0,0,0,0,1,{num(L)},{num(B)}'
                                      f'V{num(T)}A0,0,0,0,1,{num(L)},{num(T)}Z')

    def test_arcs(self):
        """Counter-clockwise from the first angle, sweep 0, the large-arc
        flag past 180 degrees, a turn or more the whole ellipse, and the
        quarter points exact."""
        c = Chart('ar', 'x', [Mark('dot', 'a', [], []), Shape([shape_arc(0, 0, 1, 0, 270)]),
                              Shape([shape_arc(0, 0, 1, -30, 400)]), Shape([shape_circle(0, 0, 1)])],
                  x_domain=(-2, 2), y_domain=(-2, 2))
        root = ET.fromstring(render(c)[0])
        L, T, R, B = plot_box(root)
        cx, cy, rx, ry = (L + R) / 2, (T + B) / 2, (R - L) / 4, (B - T) / 4
        arc, turn, circle = (el.get('d') for el in shape_els(root))
        self.assertEqual(arc, f'M{num(cx + rx)},{num(cy)}A{num(rx)},{num(ry)},0,1,0,{num(cx)},{num(cy + ry)}')
        self.assertEqual(turn, circle)
        self.assertEqual(circle.count('A'), 2)
        self.assertEqual([cos_sin_deg(a) for a in (0, 90, -90, 180, 450, -270, 720)],
                         [(1, 0), (0, 1), (0, -1), (-1, 0), (0, 1), (0, 1), (1, 0)])

    def test_extents(self):
        """A drawn figure's bounding box joins the automatic domains (an
        arc's ends and the quarter points it passes); one not drawn does
        not."""
        self.assertEqual(figure_extent('arc', (0, 0, 1, -90, 90)), (0, -1, 1, 1))
        self.assertEqual(figure_extent('arc', (0, 0, 2, 45, 135))[3], 2)
        self.assertEqual(figure_extent('arc', (5, 5, 1, 0, 360)), (4, 4, 6, 6))
        self.assertEqual(figure_extent('rect', (3, 4, 1, 2, 9)), (1, 2, 3, 4))
        root = ET.fromstring(render(Chart('ex', 'x', [Mark('dot', 'a', [1, 2], [1, 2]),
                                                      Shape([shape_circle(0, 0, 30), shape_line(-500, None, 0, 0)])]))[0])
        x0, x1 = domain(root, 'data-hp-x')
        y0, y1 = domain(root, 'data-hp-y')
        self.assertTrue(x0 <= -30 and x1 >= 30 and y0 <= -30 and y1 >= 30 and x0 > -500, (x0, x1, y0, y1))

    def test_x_kinds(self):
        """A shape needs a linear x: on times or categories it raises, as
        Go; with no x values at all it makes the x linear over its figures
        and is drawn (rules are not, as Go draws no x annotations there)."""
        for marks, kind in (([Mark('bar', 'b', ['a'], [1])], 'categories'),
                            ([Mark('line', 'l', [T0], [1])], 'times')):
            with self.subTest(kind=kind):
                with self.assertRaisesRegex(ValueError, rf"^mark 1 \(shape\): a shape needs numbers for x, but the "
                                                        rf"chart's x values are {kind}$"):
                    render(Chart('k', 'x', marks + [Shape([shape_line(0, 0, 1, 1)])]))
        with self.assertRaisesRegex(ValueError, "x values are times$"):
            render(Chart('k', 'x', [Shape()], x_domain=(T0, T0 + timedelta(hours=1))))
        root = ET.fromstring(render(Chart('k', 'x', [RuleX([100]), Shape([shape_circle(5, 5, 5)])]))[0])
        self.assertEqual([el.get('class') for el in annot_els(root)], ['hp-shape hp-xa'])
        x0, x1 = domain(root, 'data-hp-x')
        self.assertTrue(x0 <= 0 and 10 <= x1 < 100, (x0, x1))

    def test_description(self):
        """Each drawn shape's label is a sentence, in mark order, before
        the rules' and ranges'; a full stop is added unless it ends in one,
        '!' or '?'; a shape that draws nothing, or has no label, adds none,
        and an empty chart is still "Empty chart." alone."""
        line = Mark('dot', 'a', [0, 10], [0, 10])
        c = Chart('d', 'x', [line, RuleX([5]), Shape([shape_line(0, 0, 1, 1)], label='  A rink  '),
                             Shape([shape_line(0, 0, 1, 1)], label='Wow!'), Shape([shape_line(0, 0, 1, 1)]),
                             Shape([shape_circle(0, 0, 0)], label='Hidden'), Shape([shape_line(0, 0, 1, 1)], label='Ok.')])
        self.assertTrue(desc(ET.fromstring(render(c)[0])).endswith(' A rink. Wow! Ok. Marked: at 5.'))
        self.assertEqual(desc(ET.fromstring(render(corpus()['shapes-only'])[0])), 'Empty chart.')

    def test_rejects(self):
        """Figures from the shape_* functions only, a string label and
        author classes as a Mark's; equal_scale needs both domains and a
        linear x."""
        line = Mark('dot', 'a', [0, 10], [0, 10])
        for m, want in ((Shape([(0, 0, 1, 1)]), r'^mark 1 \(shape\): figures\[0\] is not a figure'),
                        (Shape([Figure('oval', (1, 2, 3))]), r'figures\[0\] is not a figure'),
                        (Shape([Figure('line', (1, 2, 3))]), r'figures\[0\] is not a figure'),
                        (Shape(label=None), r'^mark 1 \(shape\): label None is not a string$'),
                        (Shape(css='hp-x'), r"^mark 1 \(shape\): css name 'hp-x' is reserved")):
            with self.subTest(mark=m):
                with self.assertRaisesRegex(ValueError, want):
                    render(Chart('r', 'x', [line, m]))
        for kw, want in ((dict(x_domain=(0, 1)), '^equal_scale needs x_domain and y_domain$'),
                         (dict(y_domain=(0, 1)), '^equal_scale needs x_domain and y_domain$')):
            with self.subTest(kw=kw):
                with self.assertRaisesRegex(ValueError, want):
                    render(Chart('r', 'x', [line], equal_scale=True, **kw))
        with self.assertRaisesRegex(ValueError, "^equal_scale needs numbers for x, but the chart's x values are "
                                                "categories$"):
            render(Chart('r', 'x', [Mark('bar', 'b', ['a'], [1])], equal_scale=True, x_domain=(0, 1),
                         y_domain=(0, 1)))

    def test_equal_scale(self):
        """One x unit spans as many px as one y unit (to the two decimals
        data-hp-plot shows), read back from the output in both branches:
        the plot only shrinks, along one axis, centred in the box the
        usual layout gave it; circles are round; the X tick labels stay
        16 px under the plot and the Y tick labels 8 px left of it."""
        for name, branch in (('shapes-rink', 'y'), ('shapes-half', 'x'), ('shapes-first', 'y')):
            with self.subTest(chart=name):
                c = corpus()[name]
                root = ET.fromstring(render(c)[0])
                L, T, R, B = plot_box(root)
                (x0, x1), (y0, y1) = domain(root, 'data-hp-x'), domain(root, 'data-hp-y')
                self.assertAlmostEqual((R - L) / (x1 - x0), (B - T) / (y1 - y0), delta=0.01)
                L0, T0_, R0, B0 = plot_box(ET.fromstring(render(dataclasses.replace(c, equal_scale=False))[0]))
                if branch == 'y':
                    self.assertEqual((L, R), (L0, R0))
                    self.assertLess(B - T, B0 - T0_)
                    self.assertAlmostEqual(T - T0_, B0 - B, delta=0.01)
                else:
                    self.assertEqual((T, B), (T0_, B0))
                    self.assertLess(R - L, R0 - L0)
                    self.assertAlmostEqual(L - L0, R0 - R, delta=0.01)
                for rx, ry in radii(shape_els(root)[-1].get('d')):  # the centre circle
                    self.assertAlmostEqual(rx, ry, delta=0.01)
                ticks = [el for el in axis_x(root) if el.get('class') == 'hp-tick']
                self.assertTrue(ticks)
                self.assertTrue(all(float(el.get('y')) == round(B + 16, 2) for el in ticks))
                (gy,) = [el for el in root if el.get('class') == 'hp-axis hp-axis-y']
                self.assertTrue(all(float(el.get('x')) == round(L - 8, 2) for el in gy))
        # Already equal: unchanged; and the function alone, exactly.
        self.assertEqual(equal_scale((0, 10), (0, 5), (0, 0, 100, 50)), (0, 0, 100, 50))
        for box in ((10, 20, 610, 300), (10, 20, 110, 300)):
            L, T, R, B = equal_scale((-100, 100), (-42.5, 42.5), box)
            self.assertAlmostEqual((R - L) / 200, (B - T) / 85, places=9)

    def test_equal_scale_floor(self):
        """Domains whose equal plot would be under 1 px along one axis, as
        Go's TestEqualScaleFloor: the plot stops at 1 px about the same
        centre, its scales unequal, and the plot box is never empty (spec
        §4.2)."""
        for xd, yd, axis in (((0, 1), (0, 1e5), 'x'), ((0, 1), (0, 1e3), 'x'),
                             ((0, 1000), (0, 1), 'y'), ((0, 1e9), (0, 1), 'y')):
            with self.subTest(x=xd, y=yd):
                c = Chart('o', '', [Mark('dot', 'a', [xd[1] / 2], [yd[1] / 2])], width=640, height=320,
                          x_domain=xd, y_domain=yd, equal_scale=True)
                L, T, R, B = plot_box(ET.fromstring(render(c)[0]))
                L0, T0_, R0, B0 = plot_box(ET.fromstring(render(dataclasses.replace(c, equal_scale=False))[0]))
                if axis == 'x':
                    self.assertAlmostEqual(R - L, 1, delta=0.011)
                    self.assertAlmostEqual((L + R) / 2, (L0 + R0) / 2, delta=0.011)
                else:
                    self.assertAlmostEqual(B - T, 1, delta=0.011)
                    self.assertAlmostEqual((T + B) / 2, (T0_ + B0) / 2, delta=0.011)
        self.assertEqual(equal_scale((0, 1), (0, 1e9), (10, 20, 610, 300)), (309.5, 20, 310.5, 300))
        self.assertEqual(equal_scale((0, 1e9), (0, 1), (10, 20, 610, 300)), (10, 159.5, 610, 160.5))

    def test_equal_scale_bubbles(self):
        """The bubbles' clamp (a quarter of the shorter side) is the final,
        equal-scale plot's."""
        c = dataclasses.replace(rink('eb'), marks=[Mark('dot', 'big', [0], [0], size=[1e6])], bubble=Bubble(max=1))
        root = ET.fromstring(render(c)[0])
        L, T, R, B = plot_box(root)
        (el,) = circles(root)
        self.assertAlmostEqual(float(el.get('r')), min(R - L, B - T) / 4, delta=0.01)

    def test_x_no_line(self):
        """x_no_line drops line.hp-baseline and nothing else; without it the
        X tick labels sit at the chart's height less 6, as before."""
        c = corpus()['shapes-rink']
        with_line = render(dataclasses.replace(c, x_no_line=False))[0]
        without = render(c)[0]
        self.assertIn('class="hp-baseline"', with_line)
        self.assertNotIn('hp-baseline', without)
        self.assertEqual(re.sub(r'<line class="hp-baseline"[^>]*/>', '', with_line), without)
        for name, chart in corpus().items():
            if chart.equal_scale or any(isinstance(m, Pie) for m in chart.marks):  # (a pie has no axes)
                continue
            with self.subTest(chart=name):
                root = ET.fromstring(render(chart)[0])
                self.assertTrue(all(el.get('y') == number(chart.height - 6) for el in axis_x(root)
                                    if el.get('class') == 'hp-tick'))

    def test_slide(self):
        """Shapes are x-anchored (hp-xa), with no transform anywhere, and
        keep their positions in g.hp-annot from frame to frame."""
        a = ET.fromstring(render(corpus()['shapes-live'])[0])
        b = ET.fromstring(render(dataclasses.replace(corpus()['shapes-live'], x_domain=(10, 35)))[0])
        for root in (a, b):
            self.assertEqual([el.get('class') for el in annot_els(root)],
                             ['hp-shape hp-xa', 'hp-rule hp-rule-x hp-xa'])
            self.assertTrue(all(el.get('transform') is None for el in root.iter()))
        self.assertNotEqual(shape_els(a)[0].get('d'), shape_els(b)[0].get('d'))

    def test_fixture_reader(self):
        """A shape mark: figures as objects with one key (null: missing),
        fill, class and at most one label; anything else raises."""
        c = chart_from_input({'id': 'fs', 'marks': [
            {'type': 'shape', 'class': 'ice', 'fill': True, 'labels': ['Rink'],
             'figures': [{'line': [0, 1, 2, 3]}, {'circle': [0, 0, None]}, {'arc': [0, 0, 1, 0, 90]},
                         {'rect': [0, 0, 1, 1, 0]}]},
            {'type': 'shape', 'figures': []}]})
        self.assertEqual(c.marks, [Shape([shape_line(0, 1, 2, 3), shape_circle(0, 0, None), shape_arc(0, 0, 1, 0, 90),
                                          shape_rect(0, 0, 1, 1, 0)], True, 'ice', 'Rink'), Shape([])])
        for m, want in (({'figures': [{'oval': [1]}]}, "'oval' with 1 numbers"),
                        ({'figures': [{'line': [1, 2, 3]}]}, "'line' with 3 numbers"),
                        ({'figures': [{'line': [0, 0, 1, 1], 'circle': [0, 0, 1]}]}, 'one key'),
                        ({'labels': ['a', 'b']}, 'at most one label'),
                        ({'x': {'floats': [1]}}, 'at most one label')):
            with self.subTest(mark=m):
                with self.assertRaisesRegex(ValueError, want):
                    chart_from_input({'id': 'fs', 'marks': [dict(m, type='shape')]})


def cell_els(root: ET.Element) -> list[ET.Element]:
    return [el for el in root.iter() if 'hp-cell' in (el.get('class') or '').split()]


def nan_equal(got: Optional[list], want: Optional[list]) -> bool:
    """Whether two lists of floats are equal, NaN equal to NaN."""
    if got is None or want is None:
        return got is want
    return len(got) == len(want) and all(a == b or (math.isnan(a) and math.isnan(b)) for a, b in zip(got, want))


NAN = math.nan


class CellsTests(unittest.TestCase):
    """Cells (Go's Cells, ADR 0008) and Shape.over: the cells-xy fixture
    (every server assertion, the should ones too, and the reference's
    table, tooltip rows, legend and description), the ramp's steps and
    classes, missing values, keys, domains, validation, sharing, the
    overlay, and the binning helpers on Go's test tables. The cells-*
    charts of the corpus also pass the checker's spec checks
    (test_spec_checks)."""

    def reference(self) -> tuple[ET.Element, str]:
        with open(os.path.join(FIXTURES, 'cells-xy', 'chart.svg'), encoding='utf-8') as f:
            svg = f.read()
        with open(os.path.join(FIXTURES, 'cells-xy', 'table.html'), encoding='utf-8') as f:
            return ET.fromstring(svg), f.read()

    def test_fixture_assertions(self):
        """Every server assertion of cells-xy, the should ones too (the
        checker only warns on those). None pins path data in pixels, which
        depend on the layout (this renderer's plot box is 26 26 216 98, the
        reference's 24 44 228 98: its own y margin and a one-row legend);
        test_reference_geometry checks the paths on the reference's box."""
        _, checks = fixture('cells-xy')
        svg, table = rendered('cells-xy')['chart']
        docs = {'chart': hpcheck.parse_xml(svg.encode()), 'table': hpcheck.parse_table(table.encode())}
        for a in checks['server']:
            with self.subTest(sel=a['sel'], note=a.get('note', '')):
                self.assertEqual(hpcheck.check_assert(a, docs[a.get('in', 'chart')]), [])

    def test_reference_geometry(self):
        """On the reference's plot box (the fixture's client geometry) the
        cells' and the overlay's path data are the reference's bytes."""
        doc, checks = fixture('cells-xy')
        ref, _ = self.reference()
        p = plan(chart_from_input(doc['chart']))
        p.left, p.top, p.right, p.bottom = checks['client']['geometry']['plot']
        p.x.bind(p.left, p.right)
        p.y.bind(p.top, p.bottom)
        (s,) = [s for s in p.series if s.kind == 'cells']
        got = ET.fromstring(f'<g xmlns="http://www.w3.org/2000/svg">{"".join(draw_cells(p, s))}</g>')
        self.assertEqual([(el.get('id'), el.get('d')) for el in cell_els(got)],
                         [(el.get('id'), el.get('d')) for el in cell_els(ref)])
        p.annots = annot_list(p, [m for m in p.c.marks if isinstance(m, Shape)])
        over = ET.fromstring(''.join(draw_overlay(p)).replace('<g ', '<g xmlns="http://www.w3.org/2000/svg" ', 1))
        (want,) = [el for el in ref if el.get('class') == 'hp-overlay']
        self.assertEqual([el.get('d') for el in over], [el.get('d') for el in want])

    def test_reference_text(self):
        """What does not depend on the layout is the reference's: the
        table, byte for byte, the tooltip rows, the cells' classes, ids,
        fallback opacities and titles, the legend's keys and labels, and
        the description's sentences on the cells."""
        ref, ref_table = self.reference()
        svg, table = rendered('cells-xy')['chart']
        root = ET.fromstring(svg)
        self.assertEqual(table, ref_table)
        self.assertEqual(tips(root)['rows'], tips(ref)['rows'])

        def cells_of(r):
            return [(el.get('id'), el.get('class'), el.get('fill-opacity'), el.find(SVG + 'title').text)
                    for el in cell_els(r)]
        self.assertEqual(cells_of(root), cells_of(ref))

        def legend(r):
            (g,) = [el for el in r if el.get('class') == 'hp-legend']
            return [(item[0].get('class'), item[0].get('fill-opacity'), item[1].text) for item in g]
        self.assertEqual(legend(root), legend(ref))
        self.assertEqual(desc(root).split(' Cells of ')[1], desc(ref).split(' Cells of ')[1])
        self.assertTrue(desc(root).startswith('Heatmap and scatter plot of Rate, Shots. '))

    def test_steps(self):
        """n steps take RAMP_CLASSES[n], spread over the seven classes; a
        value on a threshold is in the step above it, below the first in
        step 1; each class has its fallback opacity."""
        self.assertEqual(RAMP_CLASSES, {2: (2, 6), 3: (1, 4, 7), 4: (1, 3, 5, 7), 5: (1, 2, 4, 6, 7),
                                        6: (1, 2, 3, 5, 6, 7), 7: (1, 2, 3, 4, 5, 6, 7)})
        for n in range(2, 8):
            with self.subTest(steps=n):
                values = [k + 0.5 for k in range(n)] + list(range(1, n))  # inside each step, then on each edge
                root = ET.fromstring(render(Chart('st', 'S', [Cells('v', 0, 0, 1, len(values), values,
                                                                    list(range(1, n)))]))[0])
                classes = [el.get('class') for el in cell_els(root)]
                want = [f'hp-cell hp-q{q}' for q in RAMP_CLASSES[n]]
                self.assertEqual(classes, want + want[1:])
                self.assertEqual([el.get('fill-opacity') for el in cell_els(root)][:n],
                                 [RAMP_OPACITY[q] for q in RAMP_CLASSES[n]])

    def test_missing_values_and_keys(self):
        """None, NaN, ±inf and values beyond ±1e300 draw no cell and have no
        row, but never raise; a cell's key is its centre's, so the others
        keep their ids and rows as a cell empties."""
        full = [1, 2, 3, 4, 5, 6]
        ids = {}
        for gap in (None, NAN, math.inf, -math.inf, 1e301, '1'):
            with self.subTest(gap=gap):
                vals = [full[0], gap, *full[2:]]
                svg, table = render(Chart('mv', 'M', [Cells('v', 0, 0, 2, 3, vals, [3])]))
                root = ET.fromstring(svg)
                self.assertEqual(len(cell_els(root)), 5)
                self.assertEqual(len(tips(root)['rows']), 5)
                self.assertEqual(table.count('<tr id='), 5)
                ids[repr(gap)] = [el.get('id') for el in cell_els(root)]
        root = ET.fromstring(render(Chart('mv', 'M', [Cells('v', 0, 0, 2, 3, full, [3])]))[0])
        every = [el.get('id') for el in cell_els(root)]
        self.assertTrue(all(got == every[:1] + every[2:] for got in ids.values()))
        self.assertEqual(every[0], 'mv-c-' + fnv1a('v') + '-' + fnv1a('1/1'))
        self.assertEqual(every[4], 'mv-c-' + fnv1a('v') + '-' + fnv1a('3/3'))

    def test_domains(self):
        """The automatic domains cover the whole grid, empty cells and the
        empty top row included, so the axes stay put as cells fill; a grid
        with no values has no x."""
        for vals in ([1, None, None, None, None, None], [1, 2, 3, 4, 5, 6]):
            with self.subTest(values=vals):
                root = ET.fromstring(render(Chart('d', 'D', [Cells('v', 10, 20, 5, 2, vals, [2])]))[0])
                self.assertLessEqual(domain(root, 'data-hp-x')[0], 10)
                self.assertGreaterEqual(domain(root, 'data-hp-x')[1], 20)
                self.assertLessEqual(domain(root, 'data-hp-y')[0], 20)
                self.assertGreaterEqual(domain(root, 'data-hp-y')[1], 35)
        root = ET.fromstring(render(Chart('d', 'D', [Cells('v', 10, 20, 5, 2, [], [2])]))[0])
        self.assertIsNone(root.get('data-hp-x'))
        self.assertEqual(desc(root), 'Heatmap of v. No data. Cells of v: none with a value.')

    def test_alone(self):
        """Cells alone: a legend all the same (the ramp is the only key to
        the colours), mode xy, a table of "Cell" and the series' name, the
        "Heatmap" description, its unit on the y ranges and a format on the
        values and the legend (an empty text the missing form), and "No
        data" when no cell has a value."""
        c = Chart('al', 'Alone', [Cells('Rate', 0, 0, 10, 2, [0.25, 0.5], [0.4], format=lambda v: f'{v:.0%}' if v
                                        else '')], unit=' ft')
        svg, table = render(c)
        root = ET.fromstring(svg)
        self.assertEqual([item[1].text for g in root if g.get('class') == 'hp-legend' for item in g],
                         ['< 40%', '≥ 40%'])
        self.assertEqual(tips(root)['mode'], 'xy')
        self.assertEqual(tips(root)['rows'][0], {'t': '0–10, 0–10 ft', 'k': '5', 'v': [[0, 'Rate', '25%']]})
        self.assertIn('<th scope="col">Cell</th><th scope="col">Rate</th>', table)
        self.assertIn('Highest: 50% at 10–20, 0–10 ft; 25% at 0–10, 0–10 ft.', desc(root))
        self.assertTrue(desc(root).startswith('Heatmap of Rate. '))
        zero = render(dataclasses.replace(c, marks=[dataclasses.replace(c.marks[0], values=[0, 1])]))[0]
        self.assertIn(f'<title>Rate · 0–10, 0–10 ft: {chr(0x2013)}</title>', zero)
        root = ET.fromstring(render(corpus()['cells-missing'])[0])
        self.assertIn('No data', [el.text for el in root.iter() if el.get('class') == 'hp-label hp-empty'])
        self.assertEqual(cell_els(root), [])
        self.assertTrue(desc(root).endswith('Cells of n: none with a value.'))
        one = ET.fromstring(render(Chart('o', 'O', [Cells('n', 0, 0, 1, 2, [None, 3], [1])]))[0])
        self.assertIn('Cells of n: 1 cell of 1 by 1 over x 0 to 2 and y 0 to 1; values 3 to 3 in 2 steps.', desc(one))

    def test_outside_the_domain(self):
        """A cell whose centre is outside the x domain is drawn, clipped,
        but has no row, nor a place in the description."""
        c = Chart('od', 'O', [Cells('v', 0, 0, 10, 4, [1, 2, 3, 4], [2])], x_domain=(10, 30))
        svg, table = render(c)
        root = ET.fromstring(svg)
        self.assertEqual(len(cell_els(root)), 4)
        self.assertEqual([r['k'] for r in tips(root)['rows']], ['15', '25'])
        self.assertEqual(table.count('<tr id='), 2)
        self.assertIn('Cells of v: 2 cells of 10 by 10', desc(root))

    def test_rejects(self):
        """The grid's shape, as Go checks it; values never raise."""
        bad = [
            (Cells('v', None, 0, 1, 1, [1], [1]), r'x0 None and y0 0 must be finite'),
            (Cells('v', 0, math.inf, 1, 1, [1], [1]), r'must be finite and within'),
            (Cells('v', 0, 0, 0, 1, [1], [1]), r'size 0 must be finite and positive'),
            (Cells('v', 0, 0, NAN, 1, [1], [1]), r'size nan must be finite and positive'),
            (Cells('v', 0, 0, 1, 0, [1], [1]), r'cols 0 must be a whole number, at least 1'),
            (Cells('v', 0, 0, 1, 2.0, [1, 1], [1]), r'cols 2.0 must be a whole number'),
            (Cells('v', 0, 0, 1, 2, [1, 2, 3], [1]), r'values has 3 values, not a whole number of rows of cols 2'),
            (Cells('v', 0, 0, 1, 1, [1] * 2001, [1]), r'the grid has 2001 cells, more than 2000'),
            (Cells('v', 0, 0, 1e300, 2, [1, 1], [1]), r"the grid's far edges"),
            (Cells('v', 0, 0, 1, 1, [1], []), r'thresholds has 0 edges; give 1 to 6'),
            (Cells('v', 0, 0, 1, 1, [1], [1, 2, 3, 4, 5, 6, 7]), r'thresholds has 7 edges'),
            (Cells('v', 0, 0, 1, 1, [1], [2, 1]), r'must be finite and strictly ascending'),
            (Cells('v', 0, 0, 1, 1, [1], [1, 1]), r'must be finite and strictly ascending'),
            (Cells('v', 0, 0, 1, 1, [1], [None]), r'must be finite and strictly ascending'),
            (Cells('v', 0, 0, 1, 1, [1], [1], headings=['a', 'b']), r'headings has 2 values but values has 1'),
            (Cells('v', 0, 0, 1, 1, [1], [1], texts=[]), r'texts has 0 values but values has 1'),
            (Cells('v', 0, 0, 1, 1, [1], [1], css='hp-x'), r"css name 'hp-x' is reserved"),
        ]
        for m, want in bad:
            with self.subTest(mark=m):
                with self.assertRaisesRegex(ValueError, r"^mark 0 \(cells 'v'\): .*" + want):
                    render(Chart('r', 'x', [m]))
        # A fixed x domain's edges inside the grid lie on its grid lines.
        cells = Cells('v', 0, 0, 10, 4, [1, 2, 3, 4], [2])
        for d in ((10, 30), (0, 40), (-5, 45), (0.0, 20.000000000001)):
            with self.subTest(domain=d):
                render(Chart('r', 'x', [cells], x_domain=d))
        with self.assertRaisesRegex(ValueError, r'^mark 0 \(cells .v.\): x_domain edge 15 cuts through a column'):
            render(Chart('r', 'x', [cells], x_domain=(15, 30)))

    def test_sharing(self):
        """A chart holds one cells mark, beside dots, rules and annotations
        only, on numbers for x; the later of two marks is named first."""
        cells = Cells('c', 0, 0, 1, 1, [1], [1])
        t = [T0]
        for marks, want in (
            ([cells, Cells('d', 0, 0, 1, 1, [1], [1])], r"^mark 1 \(cells 'd'\): a chart holds at most one cells"),
            ([Mark('line', 'l', [0], [1]), cells], r"^mark 1 \(cells 'c'\) cannot share a chart with mark 0 \(line"),
            ([cells, Mark('bar', 'b', ['a'], [1])], r"^mark 1 \(bar 'b'\) cannot share a chart with mark 0 \(cells"),
            ([cells, Mark('dot', 'd', t, [1])], r'^x kinds'),
            ([Cells('c', 0, 0, 1, 1, [], [1]), Mark('dot', 'd', t, [1])], r"^mark 0 \(cells 'c'\): cells need numbers"),
        ):
            with self.subTest(marks=[m.kind for m in marks]):
                with self.assertRaisesRegex(ValueError, want):
                    render(Chart('s', 'S', marks))
        root = ET.fromstring(render(Chart('s', 'S', [cells, Mark('dot', 'd', [0.5], [0.5]), Rule(0.5),
                                                     RuleX([0.5]), SpanY(0, 1)]))[0])
        self.assertEqual(len(cell_els(root)), 1)

    def test_beside_bubbles(self):
        """Beside labelled bubbles the point table keeps one header row: a
        cell's size part is the missing form, its label empty, and a
        labelled dot's row heading its x alone (the label has its column);
        the chart passes the spec checks."""
        c = Chart('cb', 'B', [Cells('c', 0, 0, 1, 2, [1, 2], [1.5]),
                              Mark('dot', 'b', [0.5, 1.5], [0.5, 0.5], size=[1, 4], labels=['x', ''])])
        svg, table = render(c)
        self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])
        self.assertIn('<th scope="col" data-hp-part="">Value</th><th scope="col" data-hp-part="Size">Size</th>', table)
        rows = [[el.text or '' for el in tr] for tr in ET.fromstring(table).iter('tr') if tr.get('id')]
        self.assertEqual(rows[0][:4], ['', 'c', '0–1, 0–1', '1'])
        self.assertEqual(rows[2][:5], ['x', 'b', '0.5', '0.5', '1'])
        self.assertEqual(tips(ET.fromstring(svg))['rows'][2]['t'], 'x · 0.5')

    def test_overlay(self):
        """A shape with over is drawn in g.hp-overlay straight after
        g.hp-marks, whenever a shape has over, even when it draws nothing;
        g.hp-annot is left out when every annotation is a shape with over,
        and the output without over shapes is unchanged."""
        def groups(c):
            return [el.get('class') for el in ET.fromstring(render(c)[0]) if local(el) == 'g']

        dots = Mark('dot', 'd', [1, 2], [1, 2])
        self.assertEqual(groups(corpus()['cells-overlay']),
                         ['hp-grid', 'hp-marks', 'hp-overlay', 'hp-axis hp-axis-x', 'hp-axis hp-axis-y', 'hp-labels',
                          'hp-hover'])
        self.assertNotIn('<path', render(corpus()['cells-overlay'])[0].split('hp-overlay')[1].split('</g>')[0])
        both = Chart('ob', 'B', [dots, Shape([shape_line(0, 0, 3, 3)], css='a', over=True),
                                 Shape([shape_line(0, 3, 3, 0)], css='b')])
        root = ET.fromstring(render(both)[0])
        self.assertEqual([el.get('class') for el in root if local(el) == 'g'][1:4], ['hp-annot', 'hp-marks',
                                                                                    'hp-overlay'])
        (over,) = [el for el in root if el.get('class') == 'hp-overlay']
        self.assertEqual([el.get('class') for el in over], ['hp-shape hp-xa a'])
        self.assertEqual((over.get('clip-path'), over.get('aria-hidden')), ('url(#ob-clip)', 'true'))
        under = render(Chart('ob', 'B', [dots, Shape([shape_line(0, 3, 3, 0)], css='b')]))[0]
        self.assertNotIn('hp-overlay', under)
        self.assertEqual(hpcheck.check_spec(*(d.encode() for d in render(both))), [])

    def test_cells_rink(self):
        """The rink: the ice under the cells, its lines over them and the
        shots on top, the cells clipped at the boards, the legend's ramp
        keys before the shots' key, with the format's percentages."""
        root = ET.fromstring(render(corpus()['cells-rink'])[0])
        self.assertEqual([el.get('class') for el in root if local(el) == 'g'][1:5],
                         ['hp-grid', 'hp-annot', 'hp-marks', 'hp-overlay'])
        self.assertEqual([el.get('class') for el in cell_els(root)],
                         ['hp-cell hp-q7', 'hp-cell hp-q1', 'hp-cell hp-q7', 'hp-cell hp-q1'])  # row-major
        (g,) = [el for el in root if el.get('class') == 'hp-legend']
        self.assertEqual([(item[0].get('class'), item[1].text) for item in g],
                         [('hp-key hp-q1', '< 50%'), ('hp-key hp-q4', '50%–100%'), ('hp-key hp-q7', '≥ 100%'),
                          ('hp-key hp-s2', 'Shots')])

    def test_value_form(self):
        """value_form is Go's formatValue."""
        for v, want in ((0, '0'), (-0.0, '0'), (0.05, '0.05'), (0.41666, '0.4167'), (12.5, '12.5'),
                        (999.96, '1,000'), (1234.5, '1,235'), (-12345, MINUS + '12,345'), (99999.4, '99,999'),
                        (123456, '123.5K'), (999960, '1M'), (-2.5e9, MINUS + '2.5B'), (0.00001234, '1.23×10⁻⁵'),
                        (1.5e15, '1.5×10¹⁵')):
            with self.subTest(v=v):
                self.assertEqual(value_form(v), want)

    def test_bin_xy(self):
        """Go's TestBinXY table."""
        for name, xs, ys, x0, y0, sz, cols, rows, want in (
            ('empty', [], [], 0, 0, 1, 2, 1, [NAN, NAN]),
            ('one per cell', [0.5, 1.5], [0.5, 0.5], 0, 0, 1, 2, 1, [1, 1]),
            ('edges go up', [1, 1], [0, 1], 0, 0, 1, 2, 2, [NAN, 1, NAN, 1]),
            ('last column and row closed', [2, 2, 0], [2, 0, 2], 0, 0, 1, 2, 2, [NAN, 1, 1, 1]),
            ('outside and missing skipped', [-0.1, 2.1, NAN, math.inf, 1, None], [0, 0, 0, 0, -1, 0], 0, 0, 1, 2, 1,
             [NAN, NAN]),
            ('unpaired points ignored', [0.5, 0.5, 0.5], [0.5], 0, 0, 1, 1, 1, [1]),
            ('tenths follow the computed edges', [0.1, 0.2, 0.3], [0, 0, 0], 0, 0, 0.1, 4, 1, [NAN, 1, 2, NAN]),
            ('zero size', [1], [1], 0, 0, 0, 1, 1, None),
            ('NaN size', [1], [1], 0, 0, NAN, 1, 1, None),
            ('no columns', [1], [1], 0, 0, 1, 0, 1, None),
            ('no rows', [1], [1], 0, 0, 1, 1, 0, None),
            ('too many cells', [], [], 0, 0, 1, 50, 41, None),
            ('missing corner', [], [], NAN, 0, 1, 1, 1, None),
            ('far edge beyond 1e300', [], [], 0, 0, 1e300, 2, 1, None),
        ):
            with self.subTest(name):
                self.assertTrue(nan_equal(bin_xy(xs, ys, x0, y0, sz, cols, rows), want))
        got = bin_xy([-100, -95, 99.9, 100], [-42.5, 0, 42.5, 47.5], -100, -42.5, 5, 40, 18)
        self.assertEqual((len(got), got[0], got[8 * 40 + 1], got[17 * 40 + 39]), (720, 1, 1, 2))

    def test_ratio(self):
        """Go's TestRatio table; a None numerator counts as NaN does."""
        for name, num_, den, min_den, want in (
            ('rates', [1, 3], [4, 12], 0, [0.25, 0.25]),
            ('no goals is zero', [NAN], [12], 3, [0]),
            ('None is no goals', [None], [12], 3, [0]),
            ('below the minimum', [1, 1], [1, 3], 3, [NAN, 1 / 3]),
            ('no shots', [NAN, 1], [NAN, 0], 0, [NAN, NAN]),
            ('short numerator', [2], [4, 5], 0, [0.5, 0]),
            ('infinite numerator', [math.inf], [4], 0, [NAN]),
            ('infinite denominator', [1], [math.inf], 0, [NAN]),
            ('none', [], [], 0, []),
        ):
            with self.subTest(name):
                self.assertTrue(nan_equal(ratio(num_, den, min_den), want))

    def test_nice_thresholds(self):
        """Go's TestNiceThresholds table; each result is valid thresholds."""
        for name, values, n, want in (
            ('rates', [0, 0.37, 0.12, NAN], 5, [0.1, 0.2, 0.3, 0.4]),
            ('counts', [1, 47, 3], 5, [10, 20, 30, 40]),
            ('counts in fours', [1, 9], 4, [2.5, 5, 7.5]),
            ('two steps', [3, 17], 2, [10]),
            ('seven steps', [0, 1], 7, [0.2, 0.4, 0.6, 0.8, 1, 1.2]),
            ('negative', [-7, 3], 5, [-5, -2.5, 0, 2.5]),
            ('one value', [3, 3], 4, [4, 5, 6]),
            ('zero only', [0], 2, [0.5]),
            ('step reaches the top', [0, 10], 2, [5]),
            ('no valid value', [NAN, math.inf, None], 5, None),
            ('one step', [0, 1], 1, None),
            ('eight steps', [0, 1], 8, None),
            ('edges beyond 1e300', [1e300], 2, None),
        ):
            with self.subTest(name):
                got = nice_thresholds(values, n)
                self.assertEqual(got, want)
                if got is not None:
                    render(Chart('nt', 'N', [Cells('v', 0, 0, 1, 1, [1], got)]))

    def test_fixture_reader(self):
        """A cells mark: name, x0, y0, cellSize, cols, values (null:
        missing), thresholds, headings, texts and class; any other key, or
        a missing corner, raises. A shape's over."""
        c = chart_from_input({'id': 'fc', 'marks': [
            {'type': 'cells', 'name': 'r', 'class': 'k', 'x0': 1, 'y0': 2, 'cellSize': 3, 'cols': 2,
             'values': [1, None], 'thresholds': [1], 'headings': ['', 'h'], 'texts': ['t', '']},
            {'type': 'shape', 'over': True, 'figures': []}]})
        self.assertEqual(c.marks, [Cells('r', 1, 2, 3, 2, [1, None], [1], headings=['', 'h'], texts=['t', ''],
                                         css='k'), Shape([], over=True)])
        for m, want in (({'size': [1]}, 'not size'), ({'x': {'floats': [1]}}, 'not x'),
                        ({'slot': 1}, 'not slot'), ({'x0': None}, 'needs x0 and y0')):
            with self.subTest(mark=m):
                with self.assertRaisesRegex(ValueError, want):
                    chart_from_input({'id': 'fc', 'marks': [dict({'type': 'cells', 'x0': 0, 'y0': 0}, **m)]})


class Symbols(unittest.TestCase):
    """Dots drawn as symbols (Mark.symbol, Mark.symbols; spec §3.3)."""

    def test_fixture_assertions(self):
        """dot-symbols-xy passes every assertion of its checks.json but the
        point's author class and key, which this renderer does not draw."""
        self.assertEqual(failed_assertions('dot-symbols-xy'), [('g.hp-series.hp-s1 > path.hp-dot.missed', True)])

    def test_reference_paths(self):
        """The same d as the Go renderer's for every symbol of the fixture:
        on the reference's plot box."""
        paths = [[(el.get('data-hp-symbol'), el.get('d'), el.get('paint-order')) for el in root.iter(SVG + 'path')
                  if 'hp-dot' in el.get('class').split()] for root in on_reference_box('dot-symbols-xy')]
        self.assertEqual(len(paths[0]), 5)
        self.assertEqual(*paths)

    def test_shapes(self):
        """Each symbol has the area of its circle, its centroid at the
        point, its reach and middle as listed, and its own number of
        corners."""
        for name, y in SYMBOLS.items():
            with self.subTest(symbol=name):
                c = y.corners
                cross = [a[0] * b[1] - b[0] * a[1] for a, b in zip(c, c[1:] + c[:1])]
                area = sum(cross) / 2
                self.assertAlmostEqual(abs(area), math.pi, places=4)
                for k in (0, 1):
                    mid = sum((a[k] + b[k]) * w for a, b, w in zip(c, c[1:] + c[:1], cross)) / (6 * area)
                    self.assertAlmostEqual(mid, 0, places=5)
                self.assertAlmostEqual(max(math.hypot(*p) for p in c), y.reach, places=5)
                self.assertAlmostEqual((min(p[1] for p in c) + max(p[1] for p in c)) / 2, y.mid, places=5)
        self.assertEqual(len({len(y.corners) for y in SYMBOLS.values()}), len(SYMBOLS))

    def test_output(self):
        """A point's own symbol, else the series'; 'circle' stays a circle;
        the series' name on its group and legend key only; a label clears
        the symbol; the clip shows the widest whole."""
        root = ET.fromstring(render(corpus()['symbols'])[0])
        a, b = [g for g in root.iter() if (g.get('class') or '').startswith('hp-series')]
        self.assertEqual([el.get('data-hp-symbol') for el in a], ['triangle', None, 'x', 'square', 'diamond', 'triangle-down'])
        self.assertEqual([local(el) for el in a], ['path', 'circle', 'path', 'path', 'path', 'path'])
        self.assertEqual((a.get('data-hp-symbol'), b.get('data-hp-symbol')), ('triangle', None))
        self.assertEqual({local(el) for el in b}, {'circle'})
        legend = [el for el in root.iter() if (el.get('class') or '').startswith('hp-key')]
        self.assertEqual([(local(el), el.get('data-hp-symbol')) for el in legend], [('path', 'triangle'), ('circle', None)])
        ys = [float(y) for y in re.findall(r',([0-9.]+)', legend[0].get('d'))]
        self.assertAlmostEqual((min(ys) + max(ys)) / 2, 9, places=1)  # centred on the row, as a circle's key is
        label = next(el for el in root.iter() if el.text == 'p')
        cx = float(re.match(r'M([0-9.]+),', a[0].get('d'))[1])
        self.assertAlmostEqual(float(label.get('x')), cx + 4 * SYMBOLS['triangle'].reach + 3, places=1)
        left = float(root.get('data-hp-plot').split()[0])
        clip = next(el for el in root.iter(SVG + 'rect'))
        self.assertAlmostEqual(left - float(clip.get('x')), 4 * SYMBOLS['triangle'].reach + 2, places=1)
        self.assertEqual(tips(root)['rows'][0], {'t': 'p · 1', 'k': '1', 'v': [[1, 'a', '1']]})  # as without symbols

    def test_far_outside_the_domain(self):
        """A point far outside a fixed domain keeps a d of plain decimals
        (§3.3, a MUST), its centre clamped as in Go."""
        for x, y in ((1, 1e300), (1, -1e21), (1e300, 1), (-1e30, 1)):
            with self.subTest(x=x, y=y):
                c = Chart('f', 'F', [Mark('dot', 'a', [1, x], [1, y], symbol='diamond'), Mark('line', 'l', [1, 2], [1, 2])],
                          x_domain=(0, 2), y_domain=(0, 2))
                svg, table = render(c)
                self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])
                d = [el.get('d') for el in ET.fromstring(svg).iter() if el.get('class') == 'hp-dot'][1]
                self.assertRegex(d, '1000000[,H]' if y == 1 and x > 0 else '-1000000[,H]' if x < 0 or y > 1 else ',1000000H')

    def test_unchanged_without_symbols(self):
        """Naming circles changes no byte."""
        marks = [Mark('dot', 'a', [1, 2], [3, 4])]
        want = render(Chart('u', 'U', marks))
        for extra in ({'symbol': 'circle'}, {'symbols': ['', 'circle']}):
            with self.subTest(extra):
                self.assertEqual(render(Chart('u', 'U', [dataclasses.replace(marks[0], **extra)])), want)

    def test_rejects(self):
        for extra, want in (({'symbol': 'star'}, "symbol 'star' is not a symbol \\(circle, square, x, "),
                            ({'symbols': ['x', 'star']}, r"symbols\[1\] 'star' is not a symbol"),
                            ({'symbols': ['x']}, '1 symbols but 2 y values'),
                            ({'symbol': 'x', 'size': [1, 2]}, 'cannot be combined with size'),
                            ({'kind': 'line', 'symbol': 'x'}, 'are for dots only')):
            with self.subTest(extra):
                m = Mark(**{'kind': 'dot', 'name': 'a', 'xs': [1, 2], 'ys': [3, 4], **extra})
                with self.assertRaisesRegex(ValueError, want):
                    render(Chart('u', 'U', [m]))

    def test_fixture_reader(self):
        """symbol and symbols are read; classes and keys pass only beside
        them, unread, and main's note says so."""
        c = fixture('dot-symbols-xy')[0]['chart']
        marks = chart_from_input(c).marks
        self.assertEqual([(m.symbol, m.symbols) for m in marks],
                         [(m.get('symbol', ''), m['symbols']) for m in c['marks']])
        self.assertEqual(left_out(c), " (without its points' classes and keys)")
        self.assertEqual(left_out(fixture('scatter-xy')[0]['chart']), '')


class BinsTests(unittest.TestCase):
    """Bins (Go's Bins): the bins-linear and bins-time fixtures, geometry,
    rows, words, validation and the binning helpers, on Go's test
    tables."""

    def heads(self, c: Chart) -> list[str]:
        return [r['t'] for r in tips(ET.fromstring(render(c)[0]))['rows']]

    def test_fixture_assertions(self):
        """Every assertion but three pins of path data and the y range in
        the description, which depend on the layout and on how the y domain
        is rounded (0 to 8 here, 0 to 10 in Go)."""
        self.assertEqual(failed_assertions('bins-linear'),
                         [('svg > desc', True), ('path.hp-bin#bl-b-340586f3-300ca0d0', True),
                          ('path.hp-bin#bl-b-340586f3-18eb258b', True), ('path.hp-bin#bl-b-340586f3-8cf05955', True)])
        self.assertEqual(failed_assertions('bins-time'), [])

    def test_reference_paths(self):
        """The reference's ids and path data on its plot box, to the hundredth
        of a pixel that the box itself is rounded to."""
        for name, frame in (('bins-linear', ''), ('bins-time', 'frame-a'), ('bins-time', 'frame-b')):
            with self.subTest(fixture=name, frame=frame):
                got, want = [[el for el in root.iter(SVG + 'path') if 'hp-bin' in el.get('class').split()]
                             for root in on_reference_box(name, frame)]
                self.assertTrue(got)
                self.assertEqual([(el.get('id'), el.get('class')) for el in got],
                                 [(el.get('id'), el.get('class')) for el in want])
                for a, b in zip(got, want):
                    for u, v in zip(bar_box(a), bar_box(b)):
                        self.assertAlmostEqual(u, v, delta=0.0101)

    def test_reference_table(self):
        """The table of bins-linear is the reference's, byte for byte."""
        with open(os.path.join(FIXTURES, 'bins-linear', 'table.html'), encoding='utf-8') as f:
            self.assertEqual(rendered('bins-linear')['chart'][1], f.read().rstrip('\n'))

    def bars(self, c: Chart) -> list[tuple[float, float, float, float]]:
        root = ET.fromstring(render(c)[0])
        return [bar_box(el) for el in root.iter(SVG + 'path') if 'hp-bin' in (el.get('class') or '').split()]

    def test_side_by_side_and_stacked(self):
        """Two series share each interval, 1 px apart inside a gap of a
        fifth of it, at most 8 px; stacked ones fill it, 2 px between
        segments; narrow intervals leave no gap."""
        c = corpus()['bins-grouped']
        p = plan(c)
        w = (p.right - p.left) / 3
        a0, a1, a2, b0, b2 = self.bars(c)
        self.assertAlmostEqual(a0[0], p.left + 4, places=2)
        self.assertAlmostEqual(b0[3], p.left + w - 4, places=2)
        self.assertAlmostEqual(b0[0] - a0[3], 1, places=2)
        self.assertAlmostEqual(b0[3] - b0[0], a0[3] - a0[0], places=1)
        self.assertAlmostEqual(a1[0] - a0[0], w, places=1)
        self.assertEqual(b2[1], b2[2])  # a zero: a bar of no height; a missing value has none
        ok, _, _, bad, *_ = self.bars(corpus()['bins-stacked'])
        self.assertEqual((ok[0], ok[3]), (bad[0], bad[3]))
        self.assertAlmostEqual(bad[1], ok[2] - 2, places=2)
        p = plan(corpus()['bins-narrow'])
        first, second = self.bars(corpus()['bins-narrow'])[:2]
        self.assertAlmostEqual(first[0], p.left, places=2)
        self.assertAlmostEqual(second[0], p.left + (p.right - p.left) / 400, places=2)

    def test_off_centre(self):
        """A line's point away from the centres has a row of its own, in
        which the bins read the interval that holds it: on an edge the one
        it starts, on the last edge the last."""
        c = Chart('o', 'Off', [Bins('n', [0, 10, 20, 30], [1, None, 3]),
                               Mark('line', 'l', [-2, 0, 9, 10, 20, 30, 31], [0] * 7)])
        rows = tips(ET.fromstring(render(c)[0]))['rows']
        self.assertEqual([f"{r['t']}: {r['v'][0][2]}, {r['v'][1][2]}" for r in rows],
                         ['-2: –, 0', '0: 1, 0', '0–10: 1, –', '9: 1, 0', '10: –, 0', '10–20: –, –', '20: 3, 0',
                          '20–30: 3, –', '30: 3, 0', '31: –, 0'])

    def test_domain(self):
        """First edge to last, not rounded, over the other marks too; a
        fixed domain is kept, and the bucket outside it has no row."""
        attr = lambda c: ET.fromstring(render(c)[0]).get('data-hp-x')  # noqa: E731
        bins = Bins('n', [0.5, 7.25, 14], [1, 2])
        self.assertEqual(attr(Chart('d', 'D', [bins])), 'linear 0.5 14')
        self.assertEqual(attr(Chart('d', 'D', [bins, Mark('line', 'l', [33], [1])])), 'linear 0.5 33')
        t = [T0 + timedelta(minutes=5 * n) for n in range(4)]
        self.assertEqual(attr(Chart('d', 'D', [Bins('n', t, [1, 2, 3])])), f'time {epoch_ms(t[0])} {epoch_ms(t[3])}')
        window = Chart('d', 'D', [Bins('n', t, [1, 2, 3])], x_domain=(t[1], t[3]))
        self.assertEqual((len(self.bars(window)), self.heads(window)), (3, ['14:05:00–14:10:00', '14:10:00–14:15:00']))

    def test_clip(self):
        bins, at = Bins('n', [0, 10, 20], [1, 2]), [5, 15]
        for name, marks, want in (('alone', [bins], 1), ('no data yet', [Bins('n', [])], 1),
                                  ('line', [bins, Mark('line', 'l', at, [1, 2])], 1),
                                  ('dots', [bins, Mark('dot', 'd', at, [1, 2])], 6),
                                  ('squares', [bins, Mark('dot', 'd', at, [1, 2], symbol='square')], 4 * 1.253314 + 2),
                                  ('bubbles', [bins, Mark('dot', 'd', at, [1, 2], size=[1, 2])], 1)):
            with self.subTest(name):
                self.assertAlmostEqual(plan(Chart('c', 'C', marks)).clip, want)

    def test_words(self):
        """Headings and descriptions: units of time, whole days by their
        dates, a negative start joined with "to", and "No data"."""
        desc = lambda c: ET.fromstring(render(c)[0]).find(SVG + 'desc').text  # noqa: E731
        cases = corpus()
        self.assertEqual(desc(cases['bins-mixed']),
                         'Histogram and line and dot chart with 3 series: n, fit, goal. 3 intervals from 0 to 30. '
                         'X axis 0 to 31. Y axis 0 to 6 req. Marked: p50 at 12.')
        self.assertEqual(desc(cases['bins-stacked']),
                         'Stacked histogram with 3 series: ok, bad, lost. 3 intervals of 1 minute from 14:01:00 to '
                         '14:04:00. Y axis -5 to 10.')
        self.assertEqual(desc(cases['bins-days']), 'Histogram of d: 3 intervals of 1 day from Mar 3, 2026 to '
                                                   'Mar 5, 2026. Y axis 0 to 3.')
        self.assertEqual(self.heads(cases['bins-days']), ['Mar 3, 2026', 'Mar 4, 2026', 'Mar 5, 2026'])
        week = [T0.replace(hour=0) + timedelta(days=7 * n) for n in range(2)]
        self.assertEqual(self.heads(Chart('w', 'W', [Bins('w', week, [1])])), ['Mar 3, 2026 – Mar 9, 2026'])
        self.assertEqual(self.heads(Chart('w', 'W', [Bins('w', week, [1])], heading='%d %b')), ['03 Mar – 10 Mar'])
        self.assertEqual(self.heads(cases['bins-negative']), ['-20 to -10'])
        self.assertEqual(desc(cases['bins-missing']), 'Histogram of b. No data. X axis 0 to 10.')
        self.assertEqual(self.heads(cases['bins-missing']), ['0–5', '5–10'])
        self.assertEqual(desc(cases['bins-none']), 'Histogram of b. No data.')
        self.assertIn('>No data</text>', render(cases['bins-none'])[0])
        self.assertNotIn('>No data</text>', render(cases['bins-none-yet'])[0])

    def test_daylight_saving(self):
        """Datetimes are compared as instants, not by the clock on the wall:
        midnights either side of a clock change are 23 hours apart, and so
        not even."""
        class Zone(tzinfo):  # New York in March 2026, without needing the time zone database
            def utcoffset(self, t):
                return timedelta(hours=-4 if t.replace(tzinfo=None) >= datetime(2026, 3, 8, 3) else -5)

            def dst(self, t):
                return self.utcoffset(t) + timedelta(hours=5)

            def tzname(self, t):
                return 'New York'
        midnights = [datetime(2026, 3, d, tzinfo=Zone()) for d in (7, 8, 9)]
        with self.assertRaisesRegex(ValueError, r'interval 1 is 23:00:00 wide, interval 0 is 1 day, 0:00:00'):
            render(Chart('z', 'Z', [Bins('b', midnights, [1, 2])]))
        hours = [datetime(2026, 3, 8, 5, tzinfo=timezone.utc) + timedelta(hours=n) for n in range(4)]
        local_hours = [t.astimezone(Zone()) for t in hours]
        self.assertEqual(render(Chart('z', 'Z', [Bins('b', local_hours, [1, 2, 3])])),
                         render(Chart('z', 'Z', [Bins('b', hours, [1, 2, 3])])))

    def test_rejects(self):
        b = lambda e, y: [Bins('b', e, y)]  # noqa: E731
        for marks, want in ((b([0, 1], [1, 2]), 'edges has 2 values; want 3'), (b([], [1]), 'edges has 0 values'),
                            (b([0, 1, 1], [1, 2]), 'edges must increase'), (b([0, 1, 3], [1, 2]), 'evenly spaced'),
                            (b([0, None], [1]), r'edges\[1\]'), (b(['a', 'b'], [1]), r'edges\[0\]'),
                            (b([T0, 5], [1]), 'not an aware datetime'), (b([datetime(2026, 1, 1)] * 2, [1]), 'aware'),
                            (b([1, math.nextafter(1, 2)], [1]), 'too narrow to have a centre'),
                            ([*b([0, 1], [1]), Bins('c', [0, 2], [1])], "edges differ from mark 0's"),
                            ([*b([0, 1], [1]), Mark('bar', 'c', ['x'], [1])], 'cannot share a chart'),
                            ([Cells('c', 0, 0, 1, 1, [1], [1]), *b([0, 1], [1])], 'cells share a chart only'),
                            ([*b([0, 1], [1]), Mark('line', 'c', [T0], [1])], 'one kind of x')):
            with self.subTest(want):
                with self.assertRaisesRegex(ValueError, want):
                    render(Chart('r', 'R', marks))
        m = Bins('b', [0, 0.1, 0.2, 0.30000000000000004], [1, 2, 3])  # float noise is even
        before = dataclasses.replace(m, edges=list(m.edges), ys=list(m.ys))
        render(Chart('r', 'R', [m]))
        self.assertEqual(m, before)

    def test_bin_edges(self):
        nan = math.nan
        for name, values, n, want in (
            ('none', [], 10, None),
            ('all missing', [nan, math.inf, 1e301, None], 10, None),
            ('round', [3, 97, nan, 50], 10, [0, 10, 20, 30, 40, 50, 60, 70, 80, 90, 100]),
            ('on the edges', [0, 100], 5, [0, 20, 40, 60, 80, 100]),
            ('negative', [-25, 12], 4, [-30, -20, -10, 0, 10, 20]),
            ('tenths', [0.1, 0.7], 6, [0.1, 0.2, 0.3, 0.4, 0.5, 0.6, 0.7]),
            ('one bin', [1, 9], 1, [0, 10]),
            ('n below 1', [1, 9], -4, [0, 10]),
            ('same value', [42, 42], 10, [40, 50]),
            ('same value on an edge', [100], 10, [100, 200]),
            ('same negative', [-5], 10, [-5, -4]),
            ('zeros', [0, -0.0], 10, [0, 1]),
        ):
            with self.subTest(name):
                self.assertEqual(bin_edges(values, n), want)
        for lo, hi in ((0, 1), (-1, 1e-9), (1.7e9, 1.7e9 + 1), (1e15, 1e15 + 3), (1, math.nextafter(1, 2)),
                       (-1e300, 1e300), (1e300, 1e300), (5e-324, 1e-323), (-3e-310, 7e-308), (1e-300, 1e300),
                       (-0.7, -0.1)):
            for n in (1, 7, 30, 1000, 1 << 40):
                with self.subTest(range=(lo, hi), n=n):
                    values = [lo, hi, lo / 2 + hi / 2]
                    e = bin_edges(values, n)
                    self.assertEqual(sum(bin_counts(values, e)), 3)
                    render(Chart('e', 'E', [Bins('b', e[:50], [0] * (min(len(e), 50) - 1))]))

    def test_bin_counts(self):
        e = [0, 10, 20, 30]
        for name, values, edges, want in (
            ('on edges', [0, 10, 20, 30], e, [1, 1, 2]),
            ('just below edges', [math.nextafter(10, 0), math.nextafter(30, 0)], e, [1, 0, 1]),
            ('outside and missing', [-1, 31, math.nan, math.inf, None, 5], e, [1, 0, 0]),
            ('no values', [], e, [0, 0, 0]),
            ('no edges', [1], None, None),
            ('one edge', [1], [1], None),
            ('negative zero', [-0.0], e, [1, 0, 0]),
            ('negative', [-20, -10, -5], [-20, -10, 0], [1, 2]),
            ('tenths', [0.1 + 0.2, 0.3], [0.1, 0.2, 0.3, 0.4], [0, 0, 2]),
        ):
            with self.subTest(name):
                self.assertEqual(bin_counts(values, edges), want)

    def test_fixture_reader(self):
        mark = {'type': 'bins', 'name': 'n', 'class': 'k', 'edges': {'floats': [0, 1, 2]}, 'y': [1, None]}
        self.assertEqual(chart_from_input({'id': 'f', 'marks': [mark]}).marks, [Bins('n', [0, 1, 2], [1, None], 'k')])
        for change, want in (({'x': {'floats': [1]}}, 'not x'), ({'labels': ['a']}, 'not labels'),
                             ({'edges': {'categories': ['a']}}, 'needs edges'), ({'edges': None}, 'needs edges')):
            with self.subTest(change):
                with self.assertRaisesRegex(ValueError, want):
                    chart_from_input({'id': 'f', 'marks': [{**mark, **change}]})


class Log(unittest.TestCase):
    """Log axes (Chart.x_log, Chart.y_log; spec §4.2): the log-y and log-x
    fixtures, the scale on Go's test tables, what each mark does on one,
    and the values it leaves out."""

    def root(self, c: Chart) -> ET.Element:
        return ET.fromstring(render(c)[0])

    def desc(self, c: Chart) -> str:
        return self.root(c).find(SVG + 'desc').text

    def test_fixture_assertions(self):
        """Every assertion but the reference's own words for the description,
        whose log scale and count of values left out this renderer writes
        as Go does."""
        self.assertEqual(failed_assertions('log-y'), [('svg > desc', True)])
        self.assertEqual(failed_assertions('log-x'), [])
        self.assertIn(' ms, log scale. 2 values at or below zero are not shown.', rendered('log-y')['chart'][0])

    def test_reference_positions(self):
        """The reference's circles and lines on its plot box."""
        for name, tag, attrs in (('log-x', 'circle', ('cx', 'cy')), ('log-y', 'path', ('d',))):
            with self.subTest(fixture=name):
                got, want = [[el for g in root.iter(SVG + 'g') for el in g if local(el) == tag
                              and el.get('class') in ('hp-dot', 'hp-line')] for root in on_reference_box(name)]
                self.assertTrue(got)
                num_re = re.compile(r'-?[0-9.]+')
                for a, b in zip(got, want, strict=True):
                    for attr in attrs:
                        for u, v in zip(num_re.findall(a.get(attr)), num_re.findall(b.get(attr)), strict=True):
                            self.assertAlmostEqual(float(u), float(v), delta=0.0101)

    def test_log10(self):
        for e in range(-307, 309):  # below, a float has fewer digits
            self.assertEqual(log10(float(f'1e{e}')), e)
        self.assertAlmostEqual(log10(5e-324), -323.30621534)

    def test_domain(self):
        for values, want in (([1, 30, 900], (1, 1000)), ([0.004, 1700], (0.002, 2000)), ([120, 480], (100, 500)),
                             ([30, 30], (5, 100)), ([30, 30.00001], (5, 100)), ([], (1, 10)),
                             ([1e300, 1e300], (2e299, 1e300)), ([5e-324, 5e-324], (5e-324, 2e-323)),
                             ([0.00021, 6e7], (0.0002, 1e8)), ([999, 1001], (500, 2000)),
                             ([999.9999, 1000.0001], (200, 5000))):  # closer than a part in a million
            with self.subTest(values=values):
                self.assertEqual(log_domain(values), want)

    def test_ticks(self):
        for lo, hi, count, labels in (
            (100, 500, 5, '100 200 300 400 500'), (1200, 1800, 3, '1200 1400 1600 1800'), (1, 10, 5, '1 2 5 10'),
            (1, 1000, 5, '1 2 5 10 20 50 100 200 500 1K'), (0.002, 2, 5, '0.002 0.005 0.01 0.02 0.05 0.1 0.2 0.5 1 2'),
            (1, 1000, 4, '1 10 100 1K'), (20, 500, 2, '20 100 500'), (20, 500, 1, '20 200'),
            (1, 1e4, 5, '1 10 100 1K 10K'), (1, 1e6, 5, '1 10 100 1K 10K 100K 1M'), (1, 1e6, 3, '1 100 10K 1M'),
            (10, 1e6, 3, '100 10K 1M'), (1e-3, 1e3, 2, '0.01 1 100'),
            (1e-6, 1e18, 3, '1×10⁻⁶ 1 1M 1T 1×10¹⁸'), (1e-300, 1e300, 1, '1×10⁻³⁰⁰ 1×10¹⁰⁰'),
        ):
            with self.subTest(domain=(lo, hi), count=count):
                self.assertEqual(' '.join(log_label(lo, hi, v) for v in log_ticks(lo, hi, count)), labels)

    def test_ticks_apart(self):
        """The labels of a short or a narrow log chart keep the gaps of an
        extended linear axis, down to one label where two do not fit, as in
        Go."""
        for size in range(90, 400, 10):
            for d in ((100, 500), (1, 9), (1, 10), (2, 14), (9, 95), (3350, 17350), (0.0039, 0.05), (1, 700), (1, 1e5),
                      (4.62, 5.21)):
                with self.subTest(size=size, domain=d):
                    p = plan(Chart('a', 'A', [Mark('dot', 'd', list(d), list(d))], width=max(size, 120), height=size,
                                   x_domain=d, y_domain=d, x_log=True, y_log=True))
                    ys = [p.y.py(v) for v in p.y.ticks]
                    self.assertTrue(all(a - b >= TICK_GAP_Y for a, b in zip(ys, ys[1:])), ys)
                    xs = p.x.ticks()
                    self.assertTrue(all(b - a >= (len(s) + len(t)) * 3.5 + TICK_GAP_X - 1e-9
                                        for (a, s), (b, t) in zip(xs, xs[1:])), xs)
                    self.assertGreaterEqual(min(len(p.y.ticks), len(xs)), 1)

    def test_positions(self):
        xs, ys = [1, 10, 40, 1000], [0.01, 3, 100, 1]
        p = plan(Chart('p', 'P', [Mark('dot', 'd', xs, ys)], x_log=True, y_log=True))
        self.assertEqual((p.x.domain, p.y.y0, p.y.y1), ((1, 1000), 0.01, 100))
        for pt, x, y in zip(p.series[0].points, xs, ys):
            self.assertAlmostEqual(pt.px, p.left + (p.right - p.left) * math.log10(x) / 3)
            self.assertAlmostEqual(p.y.py(pt.hi), p.bottom - (p.bottom - p.top) * (math.log10(y) + 2) / 4)

    def test_marks(self):
        """Every kind of mark on a log x, a log y and both: drawn, and the
        spec checks pass, or refused with an error that says why. A new
        kind fails here until it is listed."""
        ys, cats, times = [2, 30, 400], ['a', 'b', 'c'], [T0 + timedelta(minutes=n) for n in range(3)]
        line = Mark('line', 'l', [1, 10, 100], ys)
        no_zero, nums = 'need a linear y axis; a log axis has no zero', 'x_log needs numbers for x'
        cases = {
            'line': ([line], '', ''),
            'line-times': ([Mark('line', 'l', times, ys)], nums, ''),
            'area': ([Mark('area', 'a', [1, 10, 100], ys)], '', 'areas ' + no_zero),
            'bar': ([Mark('bar', 'b', cats, ys)], nums, 'bars ' + no_zero),
            'dot': ([Mark('dot', 'd', [1, 10, 100], ys)], '', ''),
            'waterfall': ([Mark('waterfall', 'w', cats, ys)], nums, 'waterfalls ' + no_zero),
            'box': ([Mark('box', 'x', cats, samples=[ys, ys, ys])], nums, ''),
            'candle': ([candle('c', [1, 10, 100], ys, [3, 40, 500], [1, 20, 300], ys)],
                       'candles need a linear x axis', ''),
            'cells': ([Cells('h', 1, 1, 1, 2, [1, 2, 3, 4], [2])], 'cells need a linear x axis',
                      'cells need a linear y axis'),
            'bullet': ([Bullet('b', cats, ys, target=ys)], nums, 'bullets ' + no_zero),
            'bins': ([Bins('n', [1, 2, 3, 4], ys)], 'bins need a linear x axis', 'bins ' + no_zero),
            'dumbbell': ([Mark('dumbbell', n, cats, ys) for n in 'de'], nums, ''),
            'diverging': ([Mark('diverging', n, cats, ys) for n in 'de'], nums, 'diverging bars ' + no_zero),
            'rule': ([line, Rule(20, 'SLO')], '', ''),
            'rulex': ([line, RuleX([20], ['knee'])], '', ''),
            'spanx': ([line, SpanX([5], [50])], '', ''),
            'spany': ([line, SpanY(5, 50, 'ok')], '', ''),
            'shape': ([line, Shape([shape_rect(1, 2, 3, 4)])], 'a shape needs linear axes, but the chart has x_log',
                      'a shape needs linear axes, but the chart has y_log'),
        }
        self.assertLessEqual({*DRAWERS}, {*cases})
        for name, (marks, x_err, y_err) in cases.items():
            for axes in ({'x_log': True}, {'y_log': True}, {'x_log': True, 'y_log': True}):
                with self.subTest(mark=name, **axes):
                    c = Chart('m', 'M', marks, **axes)
                    want = [e for a, e in (('x_log', x_err), ('y_log', y_err)) if a in axes and e]
                    if want:
                        with self.assertRaises(ValueError) as e:
                            render(c)
                        self.assertTrue(any(w in str(e.exception) for w in want), e.exception)
                        continue
                    svg, table = render(c)
                    self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])
                    root = ET.fromstring(svg)
                    self.assertEqual([root.get(f'data-hp-{a}').split()[0] == 'log' for a in 'xy'],
                                     ['x_log' in axes, 'y_log' in axes])

    def test_dropped(self):
        """Values at or below zero are missing and counted when a linear axis
        would have drawn them; the caller's columns do not change."""
        x4, nan = [1, 2, 3, 4], math.nan
        for name, x, y, x_domain, marks, want in (
            ('line', 0, 1, None, [Mark('line', 'a', x4, [1, 0, 30, 900])],
             'Y axis 1 to 1000, log scale. 1 value at or below zero is not shown.'),
            ('missing values do not count', 0, 1, None, [Mark('line', 'a', [1, 2, nan, 4, 5], [1, nan, 0, -2, 0])],
             ' 2 values at or below zero are not shown.'),
            ('x and y at once count once', 1, 1, None, [Mark('dot', 'a', [0, -1, 3, 4], [0, 5, -3, 7])],
             ' 3 values at or below zero are not shown.'),
            ('outside a fixed x domain', 0, 1, (2, 4), [Mark('line', 'a', [1, 2, 3, 9], [0, 5, 0, 0])],
             ' 1 value at or below zero is not shown.'),
            ('bubbles without a size', 0, 1, None, [Mark('dot', 'a', [1, 2, 3], [0, 0, 5], size=[1, -1, 2])],
             ' 1 value at or below zero is not shown. Size, 2 (shown as area).'),
            ('areas on x', 1, 0, None, [Mark('area', 'a', [0, 10, 100], [-1, 0, 5])],
             'X axis 10 to 100, log scale. Y axis 0 to 6. 1 value at or below zero is not shown.'),
            ('nothing left', 0, 1, None, [Mark('line', 'a', [1, 2], [0, -1])],
             ' 2 values at or below zero are not shown.'),
            ('candles', 0, 1, None, [candle('c', x4, [5] * 4, [9, 9, 9, 1], [2, 0, -3, 0], [6] * 4)],
             ' 2 candles with a price at or below zero are not shown. 1 candle closed up (hollow) and 0 down (filled). '
             '1 candle is out of order and not shown.'),
            ('samples', 0, 1, None, [Mark('box', 'b', ['a', 'b'], samples=[[0, 1, 2, 3, nan], [-1, 0]])],
             ' 3 samples at or below zero are left out.'),
            ('summaries', 0, 1, None, [Mark('box', 'b', ['a', 'b', 'c'],
                                            stats=[[0, 1, 2, 3, 4], [1, 2, 3, 4, 5], [0, 4, 2, 3, 9]])],
             ' 1 summary with a value at or below zero is not shown. 1 summary is out of order and not shown.'),
        ):
            with self.subTest(name):
                before = repr(marks)
                c = Chart('d', 'D', marks, x_log=bool(x), y_log=bool(y), x_domain=x_domain)
                svg, table = render(c)
                self.assertIn(want, self.desc(c))
                self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])
                self.assertEqual(repr(marks), before)
        # Quartiles are those of the samples above zero.
        b = plan(Chart('d', 'D', [Mark('box', 'b', ['a'], samples=[[-5, 0, 1, 2, 3]])], y_log=True)).series[0].points[0].box
        self.assertEqual((b.med, b.n, b.low), (2, 3, 1))

    def test_missing_row(self):
        """Beside another series' value a dropped one reads the missing form,
        never 0."""
        c = Chart('r', 'R', [Mark('line', 'a', [1, 2], [10, 0]), Mark('line', 'b', [1, 2], [20, 25])], y_log=True)
        self.assertEqual(tips(self.root(c))['rows'][1]['v'], [[1, 'a', '–'], [2, 'b', '25']])

    def test_small_values_never_read_zero(self):
        """decimals rounds values on a log y axis too, but leaves one under 1
        three significant digits, in every kind of mark."""
        for v, want in ((0.004, '0.004'), (0.0123456, '0.0123'), (0.5678, '0.568'), (1.236, '1.24'), (0.9999, '1'),
                        (1e-9, '1e-9'), (5e-324, '5e-324')):
            with self.subTest(v=v):
                c = Chart('z', 'Z', [Mark('line', 'a', [1, 2], [v, 5])], y_log=True, unit=' ms')
                svg, table = render(c)
                self.assertEqual(tips(ET.fromstring(svg))['rows'][0]['v'], [[1, 'a', want + ' ms']])
                self.assertIn(f'<td>{want} ms</td>', table)
        c = Chart('z', 'Z', [candle('c', [1], [0.002], [0.004], [0.001], [0.0025])], y_log=True)
        self.assertEqual(tips(self.root(c))['rows'][0]['v'][0][2],
                         'Open 0.002; High 0.004; Low 0.001; Close 0.0025; Change +0.0005')
        # A linear axis rounds as it always did.
        c = Chart('z', 'Z', [Mark('line', 'a', [1, 2], [0.004, 5])])
        self.assertEqual(tips(self.root(c))['rows'][0]['v'], [[1, 'a', '0']])

    def test_narrow_domains_keep_a_tick(self):
        """A fixed domain well within a decade on a short or narrow plot,
        whose step for so few ticks can be longer than the domain."""
        for d in ((4255.8, 4298.36), (1.01, 1.02), (3350, 3400), (0.0123, 0.0129)):
            for size in (80, 120, 200):
                with self.subTest(domain=d, size=size):
                    p = plan(Chart('n', 'N', [Mark('dot', 'a', list(d), list(d))], x_domain=d, y_domain=d, x_log=True,
                                   y_log=True, width=size + 40, height=size))
                    self.assertTrue(p.y.ticks)
                    self.assertTrue(p.x.ticks())

    def test_no_tick_fits(self):
        """A domain among the smallest floats has no round number to tick:
        the chart is drawn without labels, since no value may fail it."""
        c = Chart('z', 'Z', [Mark('line', 'a', [1, 2], [5e-324, 5e-324])], y_log=True)
        svg, table = render(c)
        self.assertEqual(plan(c).y.ticks, [])
        self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])

    def test_symbols_keep_their_points(self):
        c = corpus()['log-symbols']
        self.assertEqual([el.get('data-hp-symbol') for el in self.root(c).iter() if el.get('class') == 'hp-dot'],
                         ['x', 'diamond', 'triangle-down'])

    def test_annotations(self):
        """A rule at or below zero is not drawn, and a range that starts there
        runs from the plot's edge; neither moves the domain."""
        root = self.root(corpus()['log-annots'])
        self.assertEqual((root.get('data-hp-x'), root.get('data-hp-y')), ('log 1 100', 'log 1 100'))
        els = [el for el in root.iter() if re.match('hp-(rule|span)( |$)', el.get('class') or '')]
        self.assertEqual([local(el) for el in els], ['line', 'path', 'path', 'path'])
        self.assertTrue(els[1].get('d').startswith('M-1000000,'))
        desc = root.find(SVG + 'desc').text
        for want in ('Marked: ten at 10.', 'from 0 to 4', 'low from -1 to 5'):
            self.assertIn(want, desc)
        for gone in ('zero', 'none', 'minus', 'gone'):
            self.assertNotIn(gone, desc)
        p = plan(Chart('a', 'A', [Mark('line', 'l', [1, 2], [20, 30]), SpanY(0, 3000)], y_log=True))
        self.assertEqual((p.y.y0, p.y.y1), (20, 5000))

    def test_bubbles_fit(self):
        """Automatic log domains hold every bubble whole, an end they move is
        three digits long at most, and a given domain stays."""
        c = corpus()['log-bubbles']
        p = plan(c)
        for pt in p.series[0].plotted():
            y = p.y.py(pt.hi)
            self.assertTrue(p.left - 1 <= pt.px - pt.r and pt.px + pt.r <= p.right + 1, pt)
            self.assertTrue(p.top - 1 <= y - pt.r and y + pt.r <= p.bottom + 1, pt)
        for v in (*p.x.domain, p.y.y0, p.y.y1):
            self.assertEqual(float(f'{v:.3g}'), v)
        self.assertNotEqual((p.x.domain, p.y.y0, p.y.y1), ((1, 1000), 1, 100))
        p = plan(dataclasses.replace(c, x_domain=(1, 1000), y_domain=(1, 100)))
        self.assertEqual((p.x.domain, p.y.y0, p.y.y1), ((1, 1000), 1, 100))

    def test_rejects(self):
        for kw, want in (({'y_log': True, 'y_domain': (0, 100)}, 'a log scale needs a positive domain'),
                         ({'x_log': True, 'x_domain': (-1, 100)}, 'a log scale needs a positive domain'),
                         ({'y_log': True, 'y_domain': (1, math.inf)}, 'a log scale needs a positive domain'),
                         ({'y_log': True, 'y_domain': (100, 1)}, 'y0 must be below y1'),
                         ({'y_log': True, 'y_domain': (1, 1.0000001)}, 'too narrow for a log scale'),
                         ({'x_log': True, 'x_domain': (T0, T0 + timedelta(1))}, 'x_log needs numbers'),
                         ({'y_log': True, 'x_domain': (1, 2), 'y_domain': (1, 2), 'equal_scale': True},
                          'equal_scale needs linear axes, but the chart has y_log')):
            with self.subTest(kw):
                with self.assertRaisesRegex(ValueError, want):
                    marks = [] if isinstance(kw.get('x_domain', (0,))[0], datetime) else [Mark('line', 'l', [1, 2], [1, 2])]
                    render(Chart('r', 'R', marks, **kw))

    def test_fixture_reader(self):
        c = chart_from_input({'id': 'f', 'x': {'log': True}, 'y': {'log': True}, 'marks': []})
        self.assertEqual((c.x_log, c.y_log), (True, True))
        self.assertEqual((chart_from_input({'id': 'f', 'marks': []}).x_log), False)


LETTERS = 'abcdefgh'


class Pies(unittest.TestCase):
    """Pies (render_el.py, hover mode el, spec §3.5.1): the pie-el fixture
    and Go's test tables (plot/pie_test.go)."""

    def slices(self, pie: Pie, **kw) -> list[ET.Element]:
        root = ET.fromstring(render(Chart('p', 'P', [pie], **kw))[0])
        return [el for el in root.iter() if el.get('class') == 'hp-slice']

    def test_fixture(self):
        """Every assertion of pie-el, and the reference's own bytes: text is
        measured as Go measures it (textwidth.py), so nothing moves."""
        self.assertEqual(failed_assertions('pie-el'), [])
        with open(os.path.join(FIXTURES, 'pie-el', 'chart.svg'), encoding='utf-8') as f:
            self.assertEqual(rendered('pie-el')['chart'][0], f.read().rstrip('\n'))

    def test_validation(self):
        line, ab = Mark('line', 'l', [1], [1]), {'xs': ['a', 'b'], 'ys': [1, 2]}
        six = {'xs': [*LETTERS[:6]], 'ys': [1] * 6}

        def pie(**kw) -> Chart:
            return Chart('p', 'P', [Pie('n', **{**ab, **kw})])

        for c, want in (
            (pie(), None),
            (pie(xs=[], ys=[]), None),
            (pie(xs=[], ys=[], other='z'), None),
            (pie(ys=[1]), 'mark 0 (pie \'n\'): 2 x values but 1 y values'),
            (pie(slots=[1]), '1 slots but 2 x values'),
            (pie(slots=[0, 9]), 'slots[1] 9 is outside 1 to 8 (0 picks one)'),
            (pie(slots=[-1, 0]), 'slots[0] -1 is outside 1 to 8 (0 picks one)'),
            (pie(slots=[1.5, 0]), 'slots[0] 1.5 is outside 1 to 8 (0 picks one)'),
            (pie(slots=[3, 3]), "categories 'a' and 'b' are both pinned to slot 3"),
            (pie(slots=[0, 1]), None),
            (pie(hole=math.nan), 'hole nan is outside 0 to 0.9'),
            (pie(hole=-0.1), 'hole -0.1 is outside 0 to 0.9'),
            (pie(hole=0.91), 'hole 0.91 is outside 0 to 0.9'),
            (pie(hole=None), 'hole None is outside 0 to 0.9'),
            (pie(hole=0.9), None),
            (pie(xs=['a', 'a']), "category 'a' appears more than once"),
            # Two names that differ only in lone surrogates read alike.
            (pie(xs=['a\ud800', 'a\udfff']), "category 'a\ufffd' appears more than once"),
            (pie(xs=['', None]), "category '' appears more than once"),
            (pie(other='z'), "other 'z' is not a category"),
            (pie(css='hp-x'), "'hp-x'"),
            (pie(xs=[*LETTERS[:7]], ys=[1] * 7), '7 slices; at most 6'),
            (pie(**six), None),
            (pie(xs=[*LETTERS[:4]], ys=[1] * 4, no_labels=True), 'no_labels needs at most 3 slices'),
            (pie(no_labels=True), None),
            (pie(ys=[-1, math.nan]), None),
            (pie(ys=[1e300, 1e300]), None),
            (Chart('p', 'P', [Pie('n', **ab), line]),
             "mark 1 (line 'l') cannot share a chart with mark 0 (pie 'n'): a pie is drawn alone"),
            (Chart('p', 'P', [line, Pie('n', **ab)]),
             "mark 1 (pie 'n') cannot share a chart with mark 0 (line 'l'): a pie is drawn alone"),
            (Chart('p', 'P', [Pie('n', **ab), Rule(1)]), 'mark 1 (rule) cannot share a chart with mark 0'),
            (Chart('p', 'P', [Pie('n', **ab), Pie('m', [], [])]), "mark 1 (pie 'm') cannot share a chart with mark 0"),
            (Chart('p', 'P', [Pie('n', **ab), None]), 'a pie is drawn alone'),
            (Chart('p', 'P', [Pie('n', **six)], height=80), 'height 80 is too small for 6 slice labels; at least 84'),
            (Chart('p', 'P', [Pie('n', **ab, no_labels=True)], height=50), None),
            (Chart('p', 'P', [Pie('n', **ab, no_labels=True)], height=49), 'too small to draw a pie'),
            (Chart('p', 'P', [Pie('n', **ab)], width=math.nan), 'too small to draw a pie'),
            (Chart('p q', 'P', [Pie('n', **ab)]), "chart id 'p q'"),
            # It has no axes, so it ignores what they are told.
            (Chart('p', 'P', [Pie('n', **ab)], x_log=True, y_log=True, equal_scale=True, stack=True), None),
        ):
            with self.subTest(want=want, marks=c.marks):
                if want is None:
                    svg, table = render(c)
                    self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])
                    continue
                with self.assertRaises(ValueError) as e:
                    render(c)
                self.assertIn(want, str(e.exception))

    def test_live_data(self):
        """No size makes a chart fail that rendered with others, and the pie
        keeps its place and its groups while they change."""
        nan, plots = math.nan, set()
        for ys in ([1, 2, 3, 4, 5, 6], [0] * 6, [nan] * 6, [1e300] * 6, [5e-324, 0, 0, 0, 0, 0], [1] + [1e-9] * 5,
                   [-1, 5, math.inf, 2, 2, 1e301], [1, 0, 0, 0, 0, 0], [0, 0, 0, 0, 0, 1], [1, 0, 1, 0, 1, 0],
                   [None, 'x', 10 ** 400, True, 2, 3]):
            with self.subTest(ys=ys):
                svg, table = render(Chart('p', 'P', [Pie('n', [*LETTERS[:6]], ys, other='c')], width=200, height=110))
                self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])
                root = ET.fromstring(svg)
                plots.add(root.get('data-hp-plot'))
                self.assertEqual(len([g for g in root.iter() if (g.get('class') or '').startswith('hp-series')]), 6)
                self.assertEqual([r['k'] for r in tips(root)['rows']], ['a', 'b', 'd', 'e', 'f', 'c'])
                self.assertNotRegex(svg, 'nan|inf|e\\+')
        self.assertEqual(len(plots), 1)

    def test_arcs(self):
        def path(hole: float, *ys: float) -> list[str]:
            return [el.get('d') for el in self.slices(Pie('', [*LETTERS[:len(ys)]], ys, hole=hole, no_labels=True),
                                                      width=200, height=100 + 18 * (len(ys) > 1))]

        # (18 px taller with two slices, for the legend Go's test hides, so
        # y is 18 more than there.)
        for name, got, want in (
            ('whole', path(0, 1), ['M100,8A42,42,0,0,1,100,92A42,42,0,0,1,100,8Z']),
            ('whole ring', path(0.5, 1), ['M100,8A42,42,0,0,1,100,92A42,42,0,0,1,100,8Z'
                                          'M100,29A21,21,0,0,0,100,71A21,21,0,0,0,100,29Z']),
            ('halves', path(0, 1, 1), ['M100,68L100,26A42,42,0,0,1,100,110Z', 'M100,68L100,110A42,42,0,0,1,100,26Z']),
            ('three quarters', path(0, 3, 1), ['M100,68L100,26A42,42,0,1,1,58,68Z', 'M100,68L58,68A42,42,0,0,1,100,26Z']),
            ('ring quarters', path(0.5, 1, 3), ['M100,26A42,42,0,0,1,142,68L121,68A21,21,0,0,0,100,47Z',
                                                'M142,68A42,42,0,1,1,100,26L100,47A21,21,0,1,0,121,68Z']),
            ('a zero slice', path(0, 1, 0), ['M100,26A42,42,0,0,1,100,110A42,42,0,0,1,100,26Z']),
            # Under a hundredth of a unit of arc: its ends coincide.
            ('too thin', path(0, 1e9, 1), ['M100,26A42,42,0,0,1,100,110A42,42,0,0,1,100,26Z']),
            # A sliver whose ends part on the rim but not on the hole's
            # smaller circle: the hole is cut out as a whole one.
            ('ring but a sliver', path(0.5, 1e5, 3), [
                'M100,26A42,42,0,1,1,99.99,26ZM100,47A21,21,0,0,0,100,89A21,21,0,0,0,100,47Z',
                'M99.99,26A42,42,0,0,1,100,26L100,47A21,21,0,0,0,100,47Z']),
        ):
            with self.subTest(name):
                self.assertEqual(got, want)

    def test_hole_stays_open(self):
        """No arc of a slice over half a turn ends where it starts, however
        little is left for the others: a browser skips such an arc."""
        arc = re.compile(r'([-0-9.]+,[-0-9.]+)A[-0-9.]+,[-0-9.]+,0,[01],[01],([-0-9.]+,[-0-9.]+)')
        for hole in (0.01, 0.1, 0.5, 0.9):
            for e in range(20, 180):
                d = plan_el(Chart('p', 'P', [Pie('', ['a', 'b'], [10 ** (e / 20), 1], hole=hole)])).slices[0].d
                found = arc.findall(d)
                self.assertGreaterEqual(len(found), 2)
                self.assertTrue(all(a != b for a, b in found), (hole, e, d))

    def test_entries(self):
        """What the rows, the groups, the titles, the table and the
        description say."""
        c = Chart('p', 'P', [Pie('Votes', ['Rest', 'A', '', 'B'], [1, 7, None, 0.001], other='Rest', css='party',
                                 format='{:.1f}'.format)], x_label='Party', unit=' k')
        svg, table = render(c)
        root, tab = ET.fromstring(svg), ET.fromstring(table)
        rows = tips(root)['rows']
        self.assertEqual([r['v'][0][2] for r in rows],
                         ['7.0 k; Share 87.5%', '–', '0.0 k; Share <0.1%', '1.0 k; Share 12.5%'])
        self.assertEqual([(g.get('class'), g.get('data-hp-series')) for g in root.iter() if g.get('data-hp-series')], [
            ('hp-series hp-s1 party', 'A'), ('hp-series hp-s2 party', 'Series 2'), ('hp-series hp-s3 party', 'B'),
            ('hp-series hp-s4 hp-neutral party', 'Rest')])
        self.assertEqual([el.get('class') for el in root.iter() if (el.get('class') or '').startswith('hp-key')],
                         ['hp-key hp-s1 party', 'hp-key hp-s2 party', 'hp-key hp-s3 party', 'hp-key hp-s4 hp-neutral party'])
        self.assertEqual((rows[1]['t'], rows[1]['k']), ('Series 2', ''))
        self.assertEqual(root.find(SVG + 'desc').text,
                         'Pie chart of Votes with 4 slices: A 87.5% (7.0 k), Series 2, B <0.1% (0.0 k), '
                         'Rest 12.5% (1.0 k). Total 8.0 k. 1 slice with no data.')
        self.assertEqual([el.find(SVG + 'title').text for el in root.iter() if el.get('data-hp-i') in ('0', '3')],
                         ['A: Votes 7.0 k; Share 87.5%', 'Rest: Votes 1.0 k; Share 12.5%'])
        self.assertEqual([th.text for th in tab.find('thead').iter('th')], ['Party', 'Votes', 'Share'])
        self.assertEqual([''.join(el.itertext()) for el in tab.find('tfoot/tr')], ['Total', '8.0 k', '100%'])
        none = ET.fromstring(render(corpus()['pie-zeros'])[1])
        self.assertIsNone(none.find('tfoot'))
        self.assertEqual([''.join(td.itertext()) for td in none.iter('td')], ['0 k', '– no data'] * 3)

    def test_format_without_text(self):
        """A format that gives no text, or (as in Go) the dash, leaves the size out of
        the value: a part is never written as a dash (§3.5). The
        slice still has a size, so nothing counts as missing."""
        for text in ('', '–'):
            with self.subTest(text):
                c = Chart('p', 'P', [Pie('Votes', ['A', 'B'], [1, 3], format=lambda v: text)], unit=' k')
                svg, table = render(c)
                root = ET.fromstring(svg)
                self.assertEqual([r['v'][0][2] for r in tips(root)['rows']], ['Share 25%', 'Share 75%'])
                self.assertEqual(root.find(SVG + 'desc').text, 'Pie chart of Votes with 2 slices: A 25%, B 75%.')
                self.assertEqual(table.count(MISSING_CELL), 3)
                self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])

    def test_lone_surrogate_in_name(self):
        """A target's title is its row's reading (§3.7), also where the name
        holds a lone surrogate, which the metadata writes as U+FFFD."""
        root = ET.fromstring(render(Chart('p', 'P', [Pie('a\ud800', ['A'], [1])]))[0])
        title = next(el for el in root.iter(SVG + 'path') if el.get('class') == 'hp-slice')[0].text
        self.assertEqual(title, reading(tips(root)['rows'][0]))
        self.assertIn('\ufffd', title)

    def test_nothing_to_draw(self):
        """With no size above 0 the rims stand in the grid, inside the chart
        whatever its shape, and it says "No data"."""
        for name, circles in (('pie-empty', 1), ('pie-missing', 2), ('pie-zeros', 1)):
            root = ET.fromstring(render(corpus()[name])[0])
            self.assertEqual(len([el for el in root.iter() if local(el) == 'circle']), circles, name)
            self.assertIn('No data', [el.text for el in root.iter(SVG + 'text')], name)
            self.assertTrue(root.find(SVG + 'desc').text.endswith('. No data.'), name)
        box = plan_el(Chart('p', 'P', [Pie('', [], [])], width=100, height=300)).box
        self.assertEqual(box, (0, 100, 100, 200))

    def test_never_animates(self):
        root = ET.fromstring(render(corpus()['pie-gap'])[0])
        self.assertEqual(root.get('class'), 'hp')

    def test_share_text(self):
        for v, want in ((0, '0%'), (1, '100%'), (0.45, '45%'), (0.125, '12.5%'), (1 / 3, '33.3%'), (1e-9, '<0.1%'),
                        (0.0005, '0.1%'), (0.9995, '>99.9%'), (1 - 1e-9, '>99.9%'), (0.9994, '99.9%')):
            self.assertEqual(share_text(v), want, v)

    def test_slots(self):
        for slots, want in (([0, 0, 0], [1, 2, 3]), ([0, 1, 0], [2, 1, 3]), ([8, 0, 2], [8, 1, 2]), ([], [])):
            got = [*slots]
            self.assertIsNone(fill_slots(got))
            self.assertEqual(got, want)
        self.assertEqual(fill_slots([0, 4, 4]), (1, 2))
        # Pinned slots follow their categories when Other moves to the end.
        p = plan_el(Chart('p', 'P', [Pie('', ['z', 'a', 'b'], [1, 1, 1], slots=[7, 0, 5], other='z')]))
        self.assertEqual([(s.k, s.slot) for s in p.slices], [('a', 1), ('b', 5), ('z', 7)])

    def test_fold(self):
        x = [*'abcd']
        for name, xs, ys, keep, want in (
            ('largest, in order', x, [1, 5, 2, 9], 2, (['b', 'd', 'rest'], [5, 9, 3])),
            ('nothing to fold', x, [1, 5, 2, 9], 4, (['a', 'b', 'c', 'd', 'rest'], [1, 5, 2, 9, 0])),
            ('keep past the end', ['a'], [1], 9, (['a', 'rest'], [1, 0])),
            ('keep none', x, [1, 5, 2, 9], 0, (['rest'], [17])),
            ('keep negative', x, [1, 5, 2, 9], -1, (['rest'], [17])),
            ('ties keep the earlier', x, [1, 1, 1, 1], 2, (['a', 'b', 'rest'], [1, 1, 2])),
            ('missing last', x, [None, 5, -2, 0], 2, (['b', 'd', 'rest'], [5, 0, 0])),
            ('missing kept in room', ['a', 'b'], [None, 5], 2, (['a', 'b', 'rest'], [None, 5, 0])),
            ('already a rest', ['rest', 'b', 'c'], [9, 1, 2], 1, (['c', 'rest'], [2, 10])),
            ('empty', [], [], 3, ([], [])),
            ('lengths differ', x, [1], 3, (x, [1])),
        ):
            with self.subTest(name):
                before = [*xs], [*ys]
                self.assertEqual(fold(xs, ys, keep, 'rest'), want)
                self.assertEqual((xs, ys), before)

    def test_labels(self):
        """No label overlaps another or leaves the chart, in the layouts that
        push them hardest, and none is dropped."""
        long = ['Upstream connection refused', 'b', 'Certificate expired', 'd', 'e', 'Something else entirely']
        columns = 0
        for ys in ([1] * 6, [100, 1, 1, 1, 1, 1], [1, 1, 1, 1, 1, 100], [1, 1, 100, 1, 1, 1], [50, 1, 1, 50, 1, 1],
                   [1, 0, 0, 0, 0, 0]):
            for W, H in ((640, 320), (240, 120), (160, 200), (400, 84)):
                with self.subTest(ys=ys, size=(W, H)):
                    p = plan_el(Chart('p', 'P', [Pie('', long, ys)], width=W, height=H))
                    labels = place_labels(p)
                    self.assertEqual(len(labels), MAX_SLICES)
                    columns += any(l.leader for l in labels)
                    boxes = [label_box(l) for l in labels]
                    for i, (x0, y0, x1, y1) in enumerate(boxes):
                        self.assertTrue(x0 >= -0.5 and x1 <= W + 0.5 and y0 >= -1.5 and y1 <= H + 0.5, boxes[i])
                        self.assertFalse(any(x0 < b[2] and b[0] < x1 and y0 < b[3] and b[1] < y1 for b in boxes[:i]))
        self.assertGreater(columns, 0)

    def test_labels_keep_names(self):
        """A chart as wide as a phone writes the names in full where they fit:
        the labels, not the colours, tell four slices apart."""
        for W, H, xs, ys, want in (
            (292, 260, ['Compute', 'Storage', 'Network', 'Support'], [450, 280, 170, 100],
             ['Compute 45%', 'Storage 28%', 'Network 17%', 'Support 10%']),
            (200, 200, [*'abc'], [1, 1, 1], ['a 33.3%', 'b 33.3%', 'c 33.3%']),
        ):
            p = plan_el(Chart('p', 'P', [Pie('', xs, ys)], width=W, height=H))
            self.assertEqual([l.text for l in place_labels(p)], want)

    def test_legend(self):
        """One item per slice from two slices up, on as many rows as they need;
        names are cut, with the whole one as a title, or the legend is left
        out, before the labels lose their room."""
        def legend(n: int, name: str, **kw) -> list[tuple[str, float, float]]:
            p = plan_el(Chart('p', 'P', [Pie('', [name + c for c in LETTERS[:n]], [1] * n)], **kw))
            self.assertEqual(p.top, max((it.y + 9 for it in p.legend), default=0))
            return [(it.text, it.x, it.y) for it in p.legend]
        self.assertEqual(legend(1, ''), [])
        self.assertEqual([(t, y) for t, _, y in legend(3, '')], [('a', 9), ('b', 9), ('c', 9)])
        self.assertEqual([y for *_, y in legend(4, 'a long name ', width=240)], [9, 9, 27, 27])
        self.assertEqual({t for t, *_ in legend(6, 'a very long series name ', width=240, height=200)}, {'a very lo…'})
        self.assertEqual(legend(6, 'a very long series name ', width=120, height=100), [])
        svg, _ = render(Chart('p', 'P', [Pie('', ['a very long series name ' + c for c in LETTERS[:6]], [1] * 6)],
                              width=240, height=200))
        self.assertIn('<g class="hp-legend-item"><title>a very long series name a</title><rect', svg)

    def test_reads_like_the_client(self):
        """The fixture's hover expectations hold for this chart's anchors and
        targets: every drawn slice's anchor is inside its own sector, a 0%
        slice's 8 px off the rim, and data-hp-plot holds them all."""
        for name in ('pie-gap', 'pie-full', 'pie-whole', 'pie-ring'):
            p = plan_el(corpus()[name])
            x0, y0, x1, y1 = p.box
            for s in p.slices:
                with self.subTest(chart=name, slice=s.name):
                    self.assertTrue(x0 <= s.at[0] <= x1 and y0 <= s.at[1] <= y1)
                    r = math.hypot(s.at[0] - p.cx, s.at[1] - p.cy)
                    self.assertAlmostEqual(r, (p.ro + p.ri) / 2 if s.d else p.ro + 8, delta=0.02)
                    if s.d and s.end - s.start < 1:
                        t = math.atan2(s.at[0] - p.cx, p.cy - s.at[1]) / (2 * math.pi) % 1
                        self.assertTrue(s.start <= t <= s.end)

    def test_fixture_reader(self):
        pie = {'type': 'pie', 'name': 'n', 'x': {'categories': ['a']}, 'y': [None], 'slots': [3], 'other': 'a',
               'hole': 0.5, 'noLabels': True, 'class': 'k'}
        (m,) = chart_from_input({'id': 'f', 'marks': [pie]}).marks
        self.assertEqual(m, Pie('n', ['a'], [None], [3], 'a', 0.5, True, 'k'))
        for bad, want in (({**pie, 'keys': []}, 'not keys'), ({**pie, 'x': {'floats': [1]}}, 'x on categories')):
            with self.assertRaisesRegex(ValueError, want):
                chart_from_input({'id': 'f', 'marks': [bad]})


class TextWidth(unittest.TestCase):
    """textwidth.py on Go's test tables (internal/textwidth)."""

    def test_width(self):
        for s, ems in (('', 0), ('0', 0.556), ('1234', 4 * 0.556), ('M', 0.833), (' ', 0.278), (MINUS, 0.584),
                       (chr(0x2013), 0.584), (chr(0x2026), 1), ('中', 1), ('カ', 1), ('한', 1), ('😀', 1),
                       ('e\u0301', 0.556), ('é', 0.6), ('\u00a0', 0.278)):
            self.assertAlmostEqual(textwidth.width(s, 10), ems * 10 * textwidth.SAFETY, msg=s)

    def test_truncate(self):
        for s, room, want in (('short', 100, 'short'), ('ab', textwidth.width('ab', 12), 'ab'),
                              ('a very long series name', 60, 'a very lo…'), ('hello', 1, '…'), ('', 0, ''),
                              ('日本語のシリーズ名', 40, '日本…'),
                              ('6:06 AM', textwidth.width('6:06 …', 12) * textwidth.SAFETY, '6:06…')):
            self.assertEqual(textwidth.truncate(s, 12, room), want)


if __name__ == '__main__':
    unittest.main()
