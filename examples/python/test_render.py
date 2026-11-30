"""Tests of render.py against the conformance fixtures in
spec/conformance/, and of its pipeline stages on charts no fixture has
(areas, rules, stacking, mixed marks, every x kind, waterfall edge cases).
This is not the
checker (spec/hpcheck runs every assertion of every checks.json); it
checks the spec rules this renderer could get wrong, reading the expected
values from each fixture's checks.json where it can, and runs the
checker's universal spec checks on the charts no fixture covers.
"""

from __future__ import annotations

import json
import os
import re
import sys
import unittest
import xml.etree.ElementTree as ET
from datetime import timedelta

from hp_wire import parse_time_value
from render import (MINUS, Chart, Mark, Rule, choose_mode, keys, mark_list, render, stack, x_band,
                    x_linear, x_time)
from render_fixtures import FIXTURES, HERE, chart_from_input

sys.path.insert(0, os.path.join(HERE, '..', '..', 'spec', 'hpcheck'))
import hpcheck  # noqa: E402  (the language-neutral checker, standard library only)

SVG = '{http://www.w3.org/2000/svg}'
NUMBER = r'-?(0|[1-9][0-9]*)(\.[0-9]*[1-9])?(e[+-][1-9][0-9]*)?'  # spec §1.1
SUPPORTED = ['line-time', 'bars-band', 'empty', 'escaping', 'collisions', 'scatter-xy', 'waterfall-band']
T0 = parse_time_value('2026-03-03T14:00:00Z')


def fixture(name: str) -> tuple[dict, dict]:
    with open(os.path.join(FIXTURES, name, 'input.json'), encoding='utf-8') as f:
        doc = json.load(f)
    with open(os.path.join(FIXTURES, name, 'checks.json'), encoding='utf-8') as f:
        checks = json.load(f)
    return doc, checks


def local(el: ET.Element) -> str:
    return el.tag.rsplit('}', 1)[-1]


def tips(root: ET.Element) -> dict:
    """The parsed hp-tips payload. The XML parser decodes the text first,
    so this also proves the JSON needs no XML escaping (spec §3.5)."""
    (meta,) = [el for el in root.iter() if el.get('class') == 'hp-tips']
    return json.loads(meta.text)


class Fixtures(unittest.TestCase):
    def render(self, name: str) -> tuple[str, str, ET.Element, ET.Element]:
        doc, _ = fixture(name)
        svg, table = render(chart_from_input(doc['chart']))
        return svg, table, ET.fromstring(svg), ET.fromstring(table)

    def test_documents(self):
        """The root contract (spec §3.2, §3.3), safe markup (§3.6) and the
        number form of the geometry attributes (§1.1, §4.2)."""
        for name in SUPPORTED:
            with self.subTest(fixture=name):
                svg, table, root, _ = self.render(name)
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
                self.assertRegex(root.get('data-hp-y'), f'^linear {NUMBER} {NUMBER}$')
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
            doc, checks = fixture(name)
            svg, table = render(chart_from_input(doc['chart']))
            trees = {'chart': ET.fromstring(svg), 'table': ET.fromstring(table)}
            for a in checks['server']:
                with self.subTest(fixture=name, sel=a['sel']):
                    tree = trees[a.get('in', 'chart')]
                    if a['sel'] == 'svg':
                        for attr, want in a.get('attrs', {}).items():
                            self.assertEqual(tree.get(attr), want, attr)
                        self.assertLessEqual(set(a.get('classes', [])), set(tree.get('class').split()))
                    if 'tips' in a:
                        self.check_tips(tips(tree), a['tips'])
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
            with self.subTest(fixture=name):
                _, _, root, table = self.render(name)
                for tree in (root, table):
                    ids = [el.get('id') for el in tree.iter() if el.get('id')]
                    self.assertEqual(len(ids), len(set(ids)))

    def test_table_matches_the_payload(self):
        """One row per payload row, in order, with the row's key as its id
        (spec §3.8, §4.1), and the en dash written for screen readers."""
        for name in ('line-time', 'bars-band', 'escaping', 'collisions', 'waterfall-band'):
            with self.subTest(fixture=name):
                _, _, root, table = self.render(name)
                rows = tips(root)['rows']
                trs = [el for el in table.iter('tr') if el.get('id')]
                cid = root.get('id')
                self.assertEqual([tr.get('id') for tr in trs], [f'{cid}-r-{k}' for k in keys(r['k'] for r in rows)])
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
                    doc, _ = fixture(name)
                    svg, _ = render(chart_from_input(doc['chart']))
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
    }


def py(root: ET.Element, v: float) -> float:
    """Where y value v lands, through the root's geometry attributes."""
    _, top, _, bottom = map(float, root.get('data-hp-plot').split())
    _, y0, y1 = root.get('data-hp-y').split()
    y0, y1 = float(y0), float(y1)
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


if __name__ == '__main__':
    unittest.main()
