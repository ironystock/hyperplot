"""Tests of the charts read in hover mode el (spec §3.5.1) beside the pies
of test_render.py: horizontal charts and funnels (render_rows.py) and
treemaps (render_treemap.py), on their fixtures and on the tables of Go's
own tests (plot/horizontal_test.go, funnel_test.go and treemap_test.go).
test_ranges.py, test_heatmap.py, test_radar.py, test_units.py and
test_comparisons.py, which share Checks, test the other marks.
"""

from __future__ import annotations

import copy
import math
import os
import random
import re
import unittest
import xml.etree.ElementTree as ET
from dataclasses import replace

from hp_wire import reading
from render import (Bins, Bubble, Bullet, Cells, Chart, Funnel, Heatmap, Mark, Pie, Rule, RuleX, Shape, SpanX, SpanY, Treemap, fnv1a, keys,
                    render, shape_circle)
from render_fixtures import FIXTURES, chart_from_input
from render_rows import conversion
from render_treemap import MAX_LEAVES, _round, squarify
from test_render import LETTERS, NUMBER, SVG, T0, failed_assertions, hpcheck, rendered, tips
from textwidth import width

DASH = '–'
REGIONS = ['North', 'South', 'West']
STAGES = ['Visit', 'Sign up', 'Trial', 'Paid']
ODD = ['', 'Middle East and North Africa', '<b>&"', 'a\x1fb', 'é\x01\r', '日本']  # empty, long, markup, controls


def charts() -> dict[str, Chart]:
    """Horizontal charts, funnels and treemaps with no data yet and with
    all of it missing, with odd names, with one leaf name in two groups,
    and too small for their labels."""
    return {
        'h-empty': Chart('ha', 'None yet', [], horizontal=True, height=0),
        'h-no-rows': Chart('hb', 'None yet', [Mark('dot', 'd', [], []), Rule(1, 'one')], horizontal=True, height=0),
        'h-missing': Chart('hc', 'Missing', [Mark('bar', 'a', ['p', 'q'], [None, math.nan])], horizontal=True),
        'h-bars': Chart('hd', 'Bars', [Mark('bar', 'a', ODD, [3, -2, None, 5, 0, 1]), Mark('bar', 'b', ODD, [1, 1, 2, -5, 4, None]),
                                       Mark('dot', 'goal', ODD, [4] * 6, labels=['', 'x', '', '', 'y<', ''])],
                        horizontal=True, height=0, unit=' ms', animate=True, x_label='Region', y_label='Time'),
        'h-stacked': Chart('he', 'Stacked', [Mark('bar', 'a', ODD[:3], [3, -2, 4]), Mark('bar', 'b', ODD[1:4], [1, -1, 2])],
                           horizontal=True, stack=True, x_no_line=True, width=120, height=60),
        'h-boxes': Chart('hf', 'Boxes', [Mark('box', 'x', ODD[:3], samples=[[1, 2, 3, 4, 90], [1], None]),
                                         Mark('box', 'y', ODD[:3], stats=[(1, 2, 3, 4, 9), None, (4, 3, 2, 1, 0)])],
                         horizontal=True, height=0),
        'h-bubbles': Chart('hg', 'Bubbles', [Mark('dot', 'a', ODD, [1, 20, 300, 4, 5, None], size=[1, 20, 300, None, 0, 5])],
                           horizontal=True, height=0, y_log=True, bubble=Bubble(label='Users')),
        'h-symbols': Chart('hh', 'Symbols', [Mark('dot', 'a', ['p', 'q', 'p'], [1, 2, 3], symbol='x',
                                                  symbols=['', 'square', 'triangle'])], horizontal=True, height=0),
        'h-annots': Chart('hi', 'Annotations', [
            Mark('bar', 'a', ['p', 'q', 'r'], [10, 60, 100]), Rule(50, 'Target'), Rule(0, 'Zero'), Rule(1e6, 'off'),
            SpanY(80, 90, 'Typical', css='ok'), RuleX(['q'], ['HQ']), SpanX(['p'], ['q'], ['Old'], css='old')],
            horizontal=True, height=0, y_domain=(0, 100)),
        'f-none': Chart('fa', 'None yet', [Funnel('People', [], [])]),
        'f-missing': Chart('fb', 'Missing', [Funnel(None, ['a', 'b'], [None, -1])], y_label='People', height=0),
        'f-odd': Chart('fc', 'Odd', [Funnel('<n>', ODD, [12000, 0, None, 40, 90, 1e-9], slot=3, css='mine')], unit=' k',
                       height=0, animate=True, x_label='Step'),
        'f-tiny': Chart('fd', 'Tiny', [Funnel('', ODD, [1e300, 1, 2, 3, 4, 5])], width=50, height=50),
        't-none': Chart('ta', 'None yet', [Treemap('', [], [])]),
        't-zeros': Chart('tb', 'Zeros', [Treemap('g', ['a'], [0]), Treemap('h', ['a'], [-1])], y_label='Spend'),
        't-flat': Chart('tc', 'Flat', [Treemap('Cost', ODD, [9, 5, None, 3, 1e-9, 1], css='mine')], x_label='Part'),
        't-groups': Chart('td', 'Groups', [Treemap('<g>', ODD, [9, 5, 0, 3, 1, 1]), Treemap('b', ODD[1:4], [1, 2, 3], slot=1),
                                           Treemap('none', [], [])], unit='K', y_label='Spend', animate=True),
        't-tiny': Chart('te', 'Tiny', [Treemap(n, ODD, [1e300, 1, 2, 3, 4, 5]) for n in LETTERS], width=50, height=50),
    }


def drawn(c: Chart) -> ET.Element:
    return ET.fromstring(render(c)[0])


def with_class(root: ET.Element, name: str) -> list[ET.Element]:
    return [el for el in root.iter() if name in (el.get('class') or '').split()]


def texts(root: ET.Element, name: str) -> list[str]:
    return [el.text for el in with_class(root, name)]


def description(root: ET.Element) -> str:
    return root.find(SVG + 'desc').text


def plot(root: ET.Element) -> list[float]:
    return [float(v) for v in root.get('data-hp-plot').split()]


def box(el: ET.Element) -> tuple[float, float, float, float]:
    """(left, top, right, bottom) of a path of M, H and V."""
    d = el.get('d')
    (x, y), = re.findall(r'M([^,]+),([^HV]+)', d)
    xs = [float(v) for v in (x, *re.findall(r'H([-\d.]+)', d))]
    ys = [float(v) for v in (y, *re.findall(r'V([-\d.]+)', d))]
    return min(xs), min(ys), max(xs), max(ys)


class Checks(unittest.TestCase):
    """What the tests below share."""

    def check(self, c: Chart) -> ET.Element:
        """The spec's universal checks and mode el's own, on one chart. An
        upright bullet, dumbbell or diverging bar, whose chart is in mode
        band, has the scales and the highlight of its mode, and no targets
        of the pointer."""
        before = copy.deepcopy(c)
        svg, table = render(c)
        self.assertEqual(c, before, 'the chart changed')
        self.assertEqual(render(c), (svg, table))
        self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])
        root, payload = ET.fromstring(svg), tips(ET.fromstring(svg))
        heat, band = isinstance(c.marks[0] if c.marks else None, Heatmap), not c.horizontal and any(
            isinstance(m, Bullet) or isinstance(m, Mark) and m.kind in ('dumbbell', 'diverging') for m in c.marks)
        self.assertEqual(payload['mode'], 'band' if band else 'el')
        self.assertEqual(len(payload['xs' if band else 'pts']), len(payload['rows']))
        self.assertEqual([a for a in ('data-hp-x', 'data-hp-y') if root.get(a)],
                         ['data-hp-x', 'data-hp-y'] if band else ['data-hp-x'] if heat and payload['rows'] else [])
        self.assertRegex(root.get('data-hp-plot'), f'^{NUMBER}( {NUMBER}){{3}}$')
        self.assertEqual(len(with_class(root, 'hp-crosshair') + with_class(root, 'hp-band-hl')), int(band))
        row_keys = keys(r['k'] + ('\x1f' + r['ky'] if 'ky' in r else '') for r in payload['rows'])
        for el in root.iter():
            if (n := el.get('data-hp-i')) is not None:
                self.assertEqual(el.get('id'), f'{c.id}-e-{row_keys[int(n)]}')
                # XML drops the controls that the JSON keeps.
                self.assertEqual(*(re.sub('[\x00-\x1f]', '', s) for s in (el[0].text, reading(payload['rows'][int(n)]))))
        if heat:  # a row of the matrix (§3.8) is a row of cells
            row_keys = keys(dict.fromkeys(r['ky'] for r in payload['rows']))
        self.assertEqual([tr.get('id') for tr in ET.fromstring(table).iter('tr') if tr.get('id')],
                         [f'{c.id}-r-{k}' for k in row_keys])
        left, top, right, bottom = plot(root)
        for x, y in payload.get('pts', []):
            self.assertTrue(left - 0.01 <= x <= right + 0.01 and top - 0.01 <= y <= bottom + 0.01, (x, y))
        return root

    def rejects(self, cases):
        """Render each (chart, error or None): the error is contained in the
        message, and a chart without one passes the spec checks."""
        for c, want in cases:
            with self.subTest(want=want, marks=c.marks):
                if want is None:
                    svg, table = render(c)
                    self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])
                    continue
                with self.assertRaises(ValueError) as e:
                    render(c)
                self.assertIn(want, str(e.exception))


class El(Checks):
    """The charts of charts(), and the fixtures."""

    def test_charts(self):
        for name, c in charts().items():
            with self.subTest(chart=name):
                self.check(c)

    def test_fixtures(self):
        """Every server assertion, should included. A funnel and a treemap
        are the reference's own bytes; a horizontal chart keeps this
        renderer's square bars and its ticks, on the reference's plot."""
        for name in ('hbar-el', 'funnel-el', 'treemap-el'):
            with self.subTest(fixture=name):
                self.assertEqual(failed_assertions(name), [])
                svg, table = rendered(name)['chart']
                want = {}
                for f in ('chart.svg', 'table.html'):
                    with open(os.path.join(FIXTURES, name, f), encoding='utf-8') as file:
                        want[f] = file.read().rstrip('\n')
                self.assertEqual(table, want['table.html'])
                if name != 'hbar-el':
                    self.assertEqual(svg, want['chart.svg'])
                    continue
                got, ref = ET.fromstring(svg), ET.fromstring(want['chart.svg'])
                self.assertEqual((plot(got), description(got), tips(got)), (plot(ref), description(ref), tips(ref)))

                def bands(root: ET.Element) -> list[tuple]:
                    return [(el.attrib, el[0].text) for el in with_class(root, 'hp-hit')]
                self.assertEqual(bands(got), bands(ref))

    def test_fixture_reader(self):
        """Funnel and treemap marks, horizontal and y.label; a key the
        README does not give them is an error."""
        for kind, cls in (('funnel', Funnel), ('treemap', Treemap)):
            m = {'type': kind, 'name': 'n', 'x': {'categories': ['a']}, 'y': [None], 'class': 'k'}
            c = chart_from_input({'id': 'f', 'marks': [m], 'horizontal': True, 'y': {'label': 'Y'}})
            self.assertEqual(c.marks, [cls('n', ['a'], [None], css='k')])
            self.assertEqual((c.horizontal, c.y_label), (True, 'Y'))
            for bad, want in (({**m, 'slot': 1}, 'not slot'), ({**m, 'x': {'floats': [1]}}, 'x on categories')):
                with self.assertRaisesRegex(ValueError, want):
                    chart_from_input({'id': 'f', 'marks': [bad]})


def hchart(*marks, **kw) -> Chart:
    return Chart('h', 'H', list(marks), **{'horizontal': True, 'height': 0, 'width': 480, **kw})


class Horizontal(Checks):
    def test_anchors_outside_zero(self):
        """Go's TestHorizontalAnchorOutsideZero: with a domain that leaves
        out zero, a row's anchor is at the bar's visible end."""
        cats = ['in', 'past', 'short', 'none']
        for name, domain, ys, want in (
                ('above zero', (50, 100), [[80, 130, 30, None]], [0.6, 1, 0, 0]),
                ('below zero', (-100, -50), [[-80, -130, -30, None]], [0.4, 0, 1, 1]),
                ('two series', (50, 100), [[60, 130, 30, None], [90, 70, 55, None]], [0.8, 1, 0.1, 0]),
                ('zero inside', (-100, 100), [[80, 130, -30, None]], [0.9, 1, 0.35, 0.5])):
            with self.subTest(name):
                root = drawn(hchart(*(Mark('bar', f's{i}', cats, y) for i, y in enumerate(ys)), y_domain=domain))
                left, _, right, _ = plot(root)
                for (x, _), w in zip(tips(root)['pts'], want):
                    self.assertAlmostEqual((x - left) / (right - left), w, delta=1e-3)

    def test_marks(self):
        """Go's TestHorizontalMarks: what a horizontal chart draws, and a
        clear error for everything else."""
        ys, bar = [3, -1, None], Mark('bar', 'b', REGIONS, [1, 2, 3])
        five = (1, 2, 3, 4, 9)
        price = {k: ys for k in ('open', 'high', 'low', 'close')}
        draws = 'it draws bars, bullets, boxes, diverging bars, dots, dumbbells, units and a funnel'
        self.rejects([
            (hchart(Mark('line', 'l', REGIONS, ys)), f"mark 0 (line 'l'): a horizontal chart cannot draw lines; {draws}"),
            (hchart(bar, Mark('line', 'l', REGIONS, ys)), "mark 1 (line 'l'): a horizontal chart cannot draw lines"),
            (hchart(Mark('area', 'a', [1, 2, 3], ys)), "mark 0 (area 'a'): a horizontal chart cannot draw areas"),
            (hchart(Bins('n', [0, 1], [1])), "mark 0 (bins 'n'): a horizontal chart cannot draw bins"),
            (hchart(Mark('waterfall', 'w', REGIONS, ys)), "(waterfall 'w'): a horizontal chart cannot draw a waterfall"),
            (hchart(Mark('candle', 'c', REGIONS, **price)), "(candle 'c'): a horizontal chart cannot draw candles"),
            (hchart(Cells('h', 0, 0, 1, 1, [], [])), "mark 0 (cells 'h'): a horizontal chart cannot draw cells"),
            (hchart(Pie('p', REGIONS, ys)), "mark 0 (pie 'p'): a horizontal chart cannot draw a pie"),
            (hchart(Treemap('t', REGIONS, ys)), "mark 0 (treemap 't'): a horizontal chart cannot draw a treemap"),
            (hchart(bar, Shape([shape_circle(0, 0, 1)])), 'a horizontal chart cannot draw shapes'),
            (hchart(Mark('dot', 'd', [1, 2, 3], ys)), "mark 0 (dot 'd'): a horizontal chart needs categories for x"),
            (hchart(Mark('dot', 'd', [T0], [1])), "mark 0 (dot 'd'): a horizontal chart needs categories for x"),
            (hchart(bar, RuleX([1])), 'a horizontal chart needs categories for x'),
            (hchart(bar, SpanX([T0], [T0])), 'a horizontal chart needs categories for x'),
            (hchart(bar, SpanX(['North'], [1])), 'a horizontal chart needs categories for x'),
            (hchart(bar, Mark('box', 'x', REGIONS, stats=[five] * 3)), 'a box shares a chart only with other boxes and rules'),
            (hchart(Mark('bar', 'b', ['a', 'a'], [1, 2])), "category 'a' appears more than once"),
            (hchart(bar, y_log=True), 'log axis has no zero'),
            (hchart(bar, height=40), None),
            (hchart(bar, height=28), '480 x 28 is too small to draw a plot'),
            (hchart(bar, width=math.inf), 'inf x 126 is too small to draw a plot'),
            (hchart(bar, height=math.inf), '480 x inf is too small to draw a plot'),
            (hchart(), None),
            (hchart(Mark('dot', 'd', [], [])), None),
            (hchart(bar, Mark('bar', 'c', ['East', 'North'], [1, 2])), None),
            (hchart(bar, Mark('bar', 'c', REGIONS, ys), stack=True), None),
            (hchart(Mark('box', 'x', REGIONS, samples=[[1, 2, 3, 4, 90], [1], None])), None),
            (hchart(Mark('dot', 'd', REGIONS, ys, labels=['p', '', 'r'])), None),
            (hchart(Mark('dot', 'd', ['North', 'South', 'North'], [1, 2, 3])), None),
            (hchart(bar, RuleX(['South', None], ['HQ', ''])), None),
            (hchart(bar, SpanY(1, 2, 'ok')), None),
            (hchart(Funnel('f', REGIONS, [3, 2, 1])), None),
        ])

    def test_reads_as_upright(self):
        """The rows, keys and table of the upright chart: only its places
        change. Dots alone, which an upright chart lists one by one, are
        rows here."""
        ys = [3, -1, None]
        for marks, kw in (([Mark('bar', 'a', REGIONS, ys), Mark('bar', 'b', REGIONS[1:], [1, 2])], {}),
                          ([Mark('bar', 'a', REGIONS, ys), Mark('dot', 'b', REGIONS, ys, labels=['p', '', 'r'])], {'stack': True}),
                          ([Mark('box', 'a', REGIONS, samples=[[1, 2, 3, 40], [], [5]])], {'unit': ' ms'})):
            c = hchart(*marks, **kw)
            up = replace(c, horizontal=False, height=320)
            with self.subTest(marks=marks):
                (svg, table), (up_svg, up_table) = render(c), render(up)
                self.assertEqual(table, up_table)
                self.assertEqual(tips(ET.fromstring(svg))['rows'], tips(ET.fromstring(up_svg))['rows'])
        dots = tips(drawn(hchart(Mark('dot', 'd', ['p', 'q', 'p'], [1, 2, 3], labels=['one', '', 'three']))))['rows']
        self.assertEqual([(r['k'], r['v'][0][2]) for r in dots], [('p', '1, 3'), ('q', '2')])

    def test_bars(self):
        """Row bands tile the plot, under the bars, which grow from zero to
        the right and to the left; the anchor is the end of the longer
        one."""
        c = hchart(Mark('bar', 'a', REGIONS, [10, -10, None]), Mark('bar', 'b', REGIONS, [20, -20, 5]))
        root = self.check(c)
        left, top, right, bottom = plot(root)
        bands, pts = [box(el) for el in with_class(root, 'hp-hit')], tips(root)['pts']
        self.assertEqual((bands[0][1], bands[-1][3]), (top, bottom))
        for a, b in zip(bands, bands[1:]):
            self.assertEqual(a[3], b[1])
        self.assertTrue(all((b[0], b[2]) == (left, right) for b in bands))
        marks, = with_class(root, 'hp-marks')
        self.assertEqual([el.get('class').split()[0] for el in marks], ['hp-hit'] * 3 + ['hp-series'] * 2)
        a, b = ([box(el) for el in g if el.get('class') == 'hp-bar'] for g in with_class(root, 'hp-series'))
        zero, line = a[0][0], with_class(root, 'hp-baseline')[0]
        self.assertEqual((len(a), len(b)), (2, 3))
        self.assertEqual([a[1][2], b[0][0], b[1][2], b[2][0]], [zero] * 4)
        self.assertAlmostEqual(b[0][2] - zero, 2 * (a[0][2] - zero), delta=0.03)
        self.assertAlmostEqual(zero - b[1][0], 2 * (zero - a[1][0]), delta=0.03)
        self.assertLess(a[0][3], b[0][1])  # side by side
        self.assertEqual([p[0] for p in pts], [b[0][2], b[1][0], b[2][2]])
        self.assertEqual(line.get('x1'), line.get('x2'))
        self.assertAlmostEqual(float(line.get('x1')), zero, delta=1)

        c.stack = True
        a, b = ([box(el) for el in g if el.get('class') == 'hp-bar'] for g in with_class(self.check(c), 'hp-series'))
        self.assertEqual((a[0][1], a[0][3]), (b[0][1], b[0][3]))
        self.assertAlmostEqual(b[0][0], a[0][2] + 2, delta=0.02)  # the gap between two segments
        self.assertAlmostEqual(b[1][2], a[1][0] - 2, delta=0.02)

    def test_boxes_and_dots(self):
        """Every part of a box, and a dot, stand on their row's middle."""
        root = self.check(hchart(Mark('box', 'ms', ['p'], samples=[[10, 20, 30, 40, 50, 200]])))
        (x, y), = tips(root)['pts']
        out, = [el for el in root.iter(SVG + 'circle')]
        self.assertEqual((float(out.get('cx')), float(out.get('cy'))), (x, y))
        root = self.check(hchart(Mark('dot', 'd', REGIONS, [1, 2, None])))
        self.assertEqual([[float(el.get('cx')), float(el.get('cy'))] for el in root.iter(SVG + 'circle')], tips(root)['pts'][:2])
        self.assertEqual(tips(root)['pts'][2][0], plot(root)[0])  # a row without data: at the baseline

    def test_dot_labels(self):
        """Right of the dot, or left of it where the chart ends first: the
        largest value of a row stands at the plot's right end. A label with
        room on neither side is not drawn; the dot's title has it."""
        def label(text: str, at: float, w: float) -> list[tuple[str, float]]:
            root = self.check(hchart(Mark('dot', 'd', ['p'], [at], labels=[text]), width=w, y_domain=(0, 10)))
            self.assertIn(text, root.find(f'.//{SVG}circle')[0].text)
            out = []
            for el in with_class(root, 'hp-dot-label'):
                x, tw = float(el.get('x')), width(el.text, 12)
                x -= {'start': 0, 'end': tw}[el.get('text-anchor')]
                self.assertTrue(plot(root)[0] <= x and x + tw <= w + 0.01, (text, x, tw))
                out.append((el.get('text-anchor'), float(el.get('x')) - float(root.find(f'.//{SVG}circle').get('cx'))))
            return out
        self.assertEqual([label('slow', at, 480) for at in (0, 9, 10)], [[('start', 7)], [('start', 7)], [('end', -7)]])
        self.assertEqual(label('the slowest of them', 9, 480), [('end', -7)])
        self.assertEqual(label('the slowest of them', 5, 160), [])

    def test_height(self):
        """Go's TestHorizontalHeight, less the options this renderer has
        not: a height of 0 is as high as the rows need."""
        def height(*marks, **kw) -> float:
            return float(drawn(hchart(*marks, **kw)).get('height'))

        def bar(n: int, name: str = 'a') -> Mark:
            return Mark('bar', name, [str(i) for i in range(n)], [1] * n)
        one = height(bar(1))
        self.assertEqual(one, 62)
        for got, want in ((height(bar(2)), 32), (height(Mark('dot', 'a', [], [])), -8),
                          (height(Mark('dot', 'a', ['p'], [1])), -8), (height(bar(1), bar(1, 'b')), 24 + 18),
                          (height(bar(1), bar(1, 'b'), stack=True), 18), (height(bar(1), Rule(1, 'x')), 12),
                          (height(bar(1), Rule(1)), 0), (height(Mark('dot', 'a', ['p'], [1], size=[1])), 16),
                          (height(Mark('dot', 'a', ['p'], [1], size=[1]), bubble=Bubble(radius=30)), 36)):
            self.assertEqual(got - one, want)
        self.assertEqual(height(bar(1100)), 32768)
        self.assertEqual(height(bar(1), height=200), 200)

    def test_names(self):
        """As wide as they are up to a third of the chart, inside it
        whatever they are, and thinned when the rows are too low."""
        long = ['North America and the Caribbean', 'Oceania', 'Middle East and North Africa']

        def names(xs, **kw) -> tuple[list[str], float]:
            root = drawn(hchart(Mark('bar', 'a', xs, [1] * len(xs)), **kw))
            axis, = with_class(root, 'hp-axis-y')
            left = plot(root)[0]
            self.assertLessEqual(left, max(kw.get('width', 480) / 3 + 0.01, 24))
            for a, b in zip(axis, list(axis)[1:]):
                self.assertGreaterEqual(float(b.get('y')) - float(a.get('y')), 13.99)
            for el in axis:
                self.assertGreaterEqual(float(el.get('x')) - width(el.text, 12), -0.01)
            return [el.text for el in axis], left
        self.assertEqual(names(long, width=640)[0], long)
        got = names(long, width=300)[0]
        self.assertEqual((got[0][-1], got[1], got[2][-1]), ('…', 'Oceania', '…'))
        self.assertLess(names(['a', 'b'])[1], 40)
        got = names([f'c{i}' for i in range(40)], height=200)[0]
        self.assertTrue(got[0] == 'c0' and 1 < len(got) < 40)
        self.assertEqual(names(['', 'b'])[0], ['b'])

    def test_value_ticks(self):
        """Their labels never touch and never leave the chart, at any width."""
        for w in (80, 120, 200, 333, 640, 1200):
            for kw in ({}, {'y_domain': (0, 1e9)}, {'y_domain': (1, 1e6), 'y_log': True}, {'y_domain': (-0.00005, 0.00005)}):
                with self.subTest(width=w, **kw):
                    root = self.check(hchart(Mark('dot', 'a', REGIONS, [1, 20, 100]), width=w, **kw))
                    axis, = with_class(root, 'hp-axis-x')
                    ends = [-12.0]
                    for el in axis.iter(SVG + 'text'):
                        x, tw = float(el.get('x')), width(el.text, 12)
                        x -= {'start': 0, 'middle': tw / 2, 'end': tw}[el.get('text-anchor')]
                        self.assertGreaterEqual(x, -0.01)
                        self.assertLessEqual(x + tw, w + 0.01)
                        self.assertGreaterEqual(x - ends[-1], 11.9 if len(ends) == 1 else 0)
                        ends.append(x + tw)
                    self.assertGreater(len(ends), 1)

    def test_annotations(self):
        """Go's TestHorizontalAnnotations: rules and ranges turn with the
        axes, their labels stay in the chart and clear of each other, and
        one without room is left to the description."""
        c = charts()['h-annots']
        root = self.check(c)
        left, top, right, bottom = plot(root)
        rules = [tuple(float(el.get(a)) for a in ('x1', 'x2', 'y1', 'y2')) for el in with_class(root, 'hp-rule')]
        middle = [r for r in rules if r[0] == r[1] and abs(r[0] - (left + right) / 2) < 0.02]
        self.assertEqual([r[2:] for r in middle], [(top, bottom)])
        self.assertEqual(sorted(texts(root, 'hp-rule-label')), ['HQ', 'Old', 'Target', 'Typical', 'Zero'])
        boxes = []
        for el in with_class(root, 'hp-rule-label'):
            x, y, tw = float(el.get('x')), float(el.get('y')), width(el.text, 12)
            x -= {'start': 0, 'middle': tw / 2, 'end': tw}[el.get('text-anchor')]
            self.assertTrue(x >= -0.01 and x + tw <= c.width + 0.01 and 10 <= y <= bottom, el.text)
            for b in boxes:
                self.assertFalse(x < b[2] and b[0] < x + tw and y - 12 < b[3] and b[1] < y, el.text)
            boxes.append((x, y - 12, x + tw, y))
        self.assertNotIn('hp-xa', render(c)[0])  # x annotations do not slide here

        ten = hchart(Mark('bar', 'a', REGIONS, [10, 60, 100]), *(Rule(50, f'limit {i}') for i in range(10)))
        root = self.check(ten)
        self.assertEqual(len(texts(root, 'hp-rule-label')), 1)
        for at in range(50, 70):  # two labels, ever farther apart: 4 px between them or only one
            two = hchart(Mark('bar', 'a', REGIONS, [10, 60, 100]), Rule(50, 'limit 0'), Rule(at, 'limit 1'))
            spans = []
            for el in with_class(self.check(two), 'hp-rule-label'):
                x, tw = float(el.get('x')), width(el.text, 12)
                x -= {'start': 0, 'middle': tw / 2, 'end': tw}[el.get('text-anchor')]
                spans.append((x, x + tw))
            spans.sort()
            self.assertTrue(len(spans) == 1 or spans[1][0] - spans[0][1] >= 3.98, (at, spans))
        self.assertEqual(len(spans), 2)
        self.assertIn('Reference line limit 9 at 50.', description(root))
        # A given height too low for the row of labels does without it.
        ten.height = 60
        self.assertEqual(texts(self.check(ten), 'hp-rule-label'), [])

    def test_text(self):
        """A target's title is its row's reading for any text (spec §3.7):
        a lone surrogate is U+FFFD in both, and in the table (§3.8)."""
        bad = 'b\ud800'
        for c in (hchart(Mark('bar', bad, REGIONS, [1, 2, 3])), hchart(Mark('bar', 'a', [bad], [1])),
                  hchart(Mark('dot', 'a', ['p'], [1], labels=[bad])), hchart(Mark('bar', 'a', ['p'], [1]), unit=bad),
                  Chart('f', 'F', [Funnel(bad, [bad], [1])], unit=bad),
                  Chart('t', 'T', [Treemap(bad, [bad], [1], format=lambda v: bad)], unit=bad)):
            with self.subTest(marks=c.marks, unit=c.unit):
                root = self.check(c)
                target, = [el for el in root.iter() if el.get('data-hp-i') == '0']
                self.assertEqual(target[0].text, reading(tips(root)['rows'][0]))
                self.assertIn('\ufffd', target[0].text)

    def test_description(self):
        c = hchart(Mark('bar', 'a', REGIONS, [1, 2, 3]), x_label='Region', y_label='Revenue', unit=' USD')
        self.assertEqual(description(drawn(c)), 'Horizontal bar chart of a. Categories (Region): 3, from North to West. '
                                                'Values (Revenue) 0 to 3 USD.')
        for marks, kw, want in (
            ([], {}, 'Empty chart.'),
            ([Mark('dot', 'd', [], [])], {}, 'Horizontal dot chart of d. No data.'),
            ([Mark('bar', 'a', ['p'], [None])], {}, 'Horizontal bar chart of a. No data. Categories: 1, p.'),
            ([Mark('bar', 'a', ['p'], [4]), Mark('dot', 'b', ['p'], [2])], {'stack': True},
             'Horizontal stacked bar and dot chart with 2 series: a, b. Categories: 1, p. Values 0 to 4.'),
            ([Mark('dot', 'd', ['p'], [4], size=[2])], {'y_domain': (0, 8)},
             'Horizontal bubble chart of d. Categories: 1, p. Values 0 to 8. Size'),
            ([Mark('box', 'x', ['p'], samples=[[1, 2, 3]])], {'y_domain': (0, 8)},
             'Horizontal box plot of x over 1 category, p. Values 0 to 8. Whiskers'),
            ([Mark('bar', 'a', ['p'], [4]), Rule(2, 'SLO'), Rule(9, 'off')], {'y_domain': (0, 8)},
             'Values 0 to 8. Reference line SLO at 2.'),
        ):
            got = description(drawn(hchart(*marks, **kw)))
            with self.subTest(want=want):
                self.assertIn(want, got)
                self.assertNotRegex(got, 'X axis|Y axis')

    def test_live_data(self):
        """No value makes a chart fail that was drawn with others."""
        nan = math.nan
        for ys in ([0, 0, 0], [nan] * 3, [1e300, -1e300, 0], [5e-324, 0, 0], [None, 'x', 10 ** 400], [1e301, 1, 2]):
            for w, h in ((480, 0), (120, 60)):
                for kind in ('bar', 'dot'):
                    with self.subTest(ys=ys, kind=kind, width=w):
                        root = self.check(hchart(Mark(kind, 'a', REGIONS, ys), width=w, height=h))
                        self.assertEqual(len(with_class(root, 'hp-hit')), 3)


def funnel(*ys, **kw) -> Chart:
    return Chart('f', 'Signups', [Funnel('People', STAGES[:len(ys)], list(ys))], **{'width': 480, 'height': 0, **kw})


class Funnels(Checks):
    def test_validation(self):
        """Go's TestFunnelValidation."""
        ab, line = {'xs': ['a', 'b'], 'ys': [2, 1]}, Mark('line', 'l', [1], [1])

        def one(chart: dict = {}, **kw) -> Chart:
            return Chart('f', 'F', [Funnel('n', **{**ab, **kw})], **chart)
        f, pre, alone = Funnel('n', **ab), "mark 0 (funnel 'n'): ", ': a funnel is drawn alone'
        self.rejects([
            (one(), None),
            (Chart('f', 'F', [Funnel('', [])]), None),
            (one({'horizontal': True}), None),
            (one(ys=[2]), pre + '2 x values but 1 y values'),
            (one(slot=9), pre + 'slot 9 is outside 1 to 8 (0 picks one)'),
            (one(slot=-1), pre + 'slot -1 is outside 1 to 8 (0 picks one)'),
            (one(slot=True), pre + 'slot True is outside'),
            (one(slot=8), None),
            (one(xs=['a', 'a']), pre + "category 'a' appears more than once"),
            (one(xs=['a\ud800', 'a\udfff']), pre + "category 'a\ufffd' appears more than once"),
            (one(css='hp-x'), "'hp-x'"),
            (one(ys=[-1, math.nan]), None),
            (Chart('f', 'F', [f, line]), "mark 1 (line 'l') cannot share a chart with mark 0 (funnel 'n')" + alone),
            (Chart('f', 'F', [line, f]), "mark 1 (funnel 'n') cannot share a chart with mark 0 (line 'l')" + alone),
            (Chart('f', 'F', [f, Rule(1)]), "mark 1 (rule) cannot share a chart with mark 0 (funnel 'n')" + alone),
            (Chart('f', 'F', [f, Funnel('m', [])]), "mark 1 (funnel 'm') cannot share a chart with mark 0"),
            (Chart('f', 'F', [f, Mark('bar', 'b', **ab)], horizontal=True), "mark 1 (bar 'b') cannot share a chart"),
            (one({'y_log': True}), pre + 'a funnel needs a linear y axis; a log axis has no zero'),
            (one({'x_log': True}), None),
            (one({'width': 50, 'height': 50}), None),
            (one({'width': 49}), 'too small to draw a funnel'),
            (one({'height': math.nan}), 'too small to draw a funnel'),
            (Chart('f q', 'F', [f]), "chart id 'f q'"),
        ])

    def test_readings(self):
        """Go's TestFunnelReadings: the rows, the labels and the
        description."""
        for ys, rows, labels, desc in (
            ([12000, 4800, 1920, 310],
             ['12,000', '4,800; Conversion 40%; Overall 40%', '1,920; Conversion 40%; Overall 16%',
              '310; Conversion 16.1%; Overall 2.58%'], ['12,000', '4,800 · 40%', '1,920 · 40%', '310 · 16.1%'],
             'Funnel of People over 4 stages, from Visit (12,000) to Paid (310): 2.58% of the first stage.'),
            ([100, None, 50, 25], ['100', DASH, '50; Conversion 50%; Overall 50%', '25; Conversion 50%; Overall 25%'],
             ['100', '50 · 50%', '25 · 50%'],
             'Funnel of People over 4 stages, from Visit (100) to Paid (25): 25% of the first stage. 1 stage with no data.'),
            ([-5, 50, 60], [DASH, '50', '60; Conversion 120%; Overall 120%'], ['50', '60 · 120%'],
             'Funnel of People over 3 stages, from Sign up (50) to Trial (60): 120% of the first stage. 1 stage with no data.'),
            ([10, 0, 5], ['10', '0; Conversion 0%; Overall 0%', '5; Overall 50%'], ['10', '0 · 0%', '5'],
             'Funnel of People over 3 stages, from Visit (10) to Trial (5): 50% of the first stage.'),
            ([7], ['7'], ['7'], 'Funnel of People over 1 stage, Visit (7).'),
            ([0, math.nan], ['0', DASH], [], 'Funnel of People over 2 stages. No data.'),
            ([], [], [], 'Funnel of People. No data.'),
        ):
            with self.subTest(ys=ys):
                root = self.check(funnel(*ys))
                self.assertEqual([r['v'][0][2] for r in tips(root)['rows']], rows)
                self.assertEqual([el.text for el in with_class(root, 'hp-label') if el.get('class') == 'hp-label'], labels)
                self.assertEqual(description(root), desc)
                self.assertEqual(len(with_class(root, 'hp-hit')), len(ys))
                self.assertEqual(len(with_class(root, 'hp-empty')), 'No data.' in desc)

    def test_conversion(self):
        """Go's TestConversion; None is its empty text."""
        for v, of, want in ((1, 3, '33.3%'), (2, 3, '66.7%'), (1, 1, '100%'), (999.6, 1000, '100%'), (31, 1200, '2.58%'),
                            (1, 30000, '0.00333%'), (12345, 1000, '1,230%'), (0, 5, '0%'), (5, 0, None), (0, 0, None),
                            (1e300, 5e-324, None), (5e-324, 1e300, '0%')):
            self.assertEqual(conversion(v, of), want, (v, of))

    def test_bars(self):
        """Centred on one line, as wide as their values, by the same path
        commands, so that CSS can glide them; the widest spans the plot."""
        root = self.check(funnel(100, 50, 0, 25))
        left, _, right, _ = plot(root)
        paths = with_class(root, 'hp-funnel')
        self.assertEqual({re.sub(r'[\d.,-]+', '', el.get('d')) for el in paths}, {'MHAVAHAVAZ'})
        spans = [box(el) for el in paths]
        for v, (x0, _, x1, _), (ax, _) in zip((100, 50, 0, 25), spans, tips(root)['pts']):
            r = 2 if v else 0  # H stops where the corners start
            self.assertAlmostEqual(x1 - x0 + r, (right - left) * v / 100, delta=2.05)
            self.assertAlmostEqual(ax, (left + right) / 2 + (right - left) * v / 200, delta=0.02)

    def test_labels_without_values(self):
        """A format that writes nothing leaves the conversion; a chart too
        narrow for the values draws none; a row without its name draws no
        value either."""
        c = funnel(100, 50)
        c.marks[0].format = lambda v: ''
        root = self.check(c)
        self.assertEqual([el.text for el in with_class(root, 'hp-label')], ['50%'])
        self.assertEqual([r['v'][0][2] for r in tips(root)['rows']], [DASH, 'Conversion 50%; Overall 50%'])
        self.assertEqual(with_class(self.check(funnel(123456, 50, width=100)), 'hp-label'), [])
        root = self.check(Chart('f', 'F', [Funnel('n', [f's{i}' for i in range(12)], [12 - i for i in range(12)])], height=100))
        ys = [el.get('y') for el in with_class(root, 'hp-tick')]
        self.assertTrue(1 < len(ys) < 12)
        self.assertLessEqual({el.get('y') for el in with_class(root, 'hp-label')}, set(ys))
        root = self.check(Chart('f', 'F', [Funnel('n', [f's{i}' for i in range(12)], [None] + [5] * 11)], height=100))
        ys = [el.get('y') for el in with_class(root, 'hp-tick')]
        self.assertLessEqual({el.get('y') for el in with_class(root, 'hp-label')}, set(ys[1:]))

    def test_live_data(self):
        for ys in ([0] * 4, [math.nan] * 4, [1e300] * 4, [5e-324, 1, 0, 1e300], [None, 'x', 10 ** 400, 1e301]):
            for w, h in ((480, 0), (50, 50)):
                with self.subTest(ys=ys, width=w):
                    root = self.check(funnel(*ys, width=w, height=h))
                    self.assertNotRegex(ET.tostring(root, encoding='unicode'), r'nan|\binf\b')


def grouped() -> Chart:
    return Chart('tm', 'Spend', [
        Treemap('Cloud', ['Compute', 'Storage', 'Other', 'DNS'], [450, 200, 50, 0.01]),
        Treemap('People', ['Salaries', 'Other'], [240, math.nan], css='people')], width=400, height=240, y_label='Spend', unit='K')


class Treemaps(Checks):
    def test_validation(self):
        """Go's TestTreemapValidation."""
        ab, line = {'xs': ['a', 'b'], 'ys': [1, 2]}, Mark('line', 'l', [1], [1])

        def one(**kw) -> Chart:
            return Chart('t', 'T', [Treemap('n', **{**ab, **kw})])

        def many(*marks, **kw) -> Chart:
            return Chart('t', 'T', list(marks), **kw)

        def groups(n: int, leaves: int = 2) -> Chart:
            return many(*(Treemap(f'g{i}', [f'Leaf {j}' for j in range(leaves)], [1] * leaves) for i in range(n)))
        t, m = Treemap('n', **ab), Treemap('m', [])
        pre, alone = "mark 0 (treemap 'n'): ", ': a treemap shares one only with other treemaps'
        self.rejects([
            (one(), None),
            (many(t, m), None),
            (many(Treemap('', [])), None),
            (one(ys=[1]), pre + '2 x values but 1 y values'),
            (one(slot=9), pre + 'slot 9 is outside 1 to 8 (0 picks one)'),
            (one(slot=-1), pre + 'slot -1 is outside 1 to 8 (0 picks one)'),
            (many(Treemap('a', [], slot=3), Treemap('b', []), Treemap('c', [], slot=3)),
             "mark 0 (treemap 'a') and mark 2 (treemap 'c') are both pinned to slot 3"),
            (one(css='hp-x'), "'hp-x'"),
            (one(xs=['a', 'a']), pre + "category 'a' appears more than once"),
            (one(xs=['a\ud800', 'a\udfff']), pre + "category 'a\ufffd' appears more than once"),
            (many(t, Treemap('m', **ab)), None),
            (many(t, Treemap(None, **ab)), 'a chart with several treemaps needs a name on each'),
            (many(t, m, t), "mark 2 (treemap 'n'): mark 0 (treemap 'n') has the same name; each group needs its own"),
            (many(Treemap('\ud800', []), Treemap('\udfff', [])), 'has the same name'),
            (groups(8), None),
            (groups(9), '9 series; at most 8'),
            (groups(5, 100), None),
            (groups(6, 84), f'a treemap of 504 leaves; at most {MAX_LEAVES} can be drawn, so sum the smallest into one'),
            (one(ys=[-1, math.nan]), None),
            (one(ys=[1e300, 1e300]), None),
            (many(t, line), "mark 1 (line 'l') cannot share a chart with mark 0 (treemap 'n')" + alone),
            (many(line, t), "mark 1 (treemap 'n') cannot share a chart with mark 0 (line 'l')" + alone),
            (many(t, m, Rule(1)), "mark 2 (rule) cannot share a chart with mark 0 (treemap 'n')" + alone),
            (many(t, Pie('p', [])), "mark 1 (pie 'p') cannot share a chart with mark 0 (treemap 'n')" + alone),
            (many(t, Funnel('f', [])), "mark 1 (funnel 'f') cannot share a chart with mark 0 (treemap 'n')" + alone),
            (many(Funnel('f', []), t), "mark 1 (treemap 'n') cannot share a chart with mark 0 (funnel 'f'): a funnel is drawn alone"),
            (many(Pie('p', []), t), "mark 1 (treemap 'n') cannot share a chart with mark 0 (pie 'p'): a pie is drawn alone"),
            (many(t, x_log=True, y_log=True), None),
            (many(t, Treemap('m', **ab), width=50, height=50), None),
            (many(t, height=0), 'too small to draw a treemap'),
            (many(t, Treemap('m', **ab, format=str)), "mark 1 (treemap 'm'): the treemaps of a chart need the same format"),
            (many(Treemap('n', **ab, format=str), Treemap('m', **ab, format=str)), None),
        ])

    def boxes(self, got, want):
        self.assertEqual(len(got), len(want))
        for g, w in zip(got, want):
            for a, b in zip(g, w):
                self.assertAlmostEqual(a, b, delta=1e-9)

    def test_squarify(self):
        """Go's TestSquarify."""
        third, x = 7 / 3, 3 + 12 / 7
        for sizes, r, want in (
            ([6, 6, 4, 3, 2, 2, 1], (0, 0, 6, 4), [  # the paper's
                (0, 0, 3, 2), (0, 2, 3, 4), (3, 0, x, third), (x, 0, 6, third), (3, third, 4.2, 4), (4.2, third, 5.4, 4),
                (5.4, third, 6, 4)]),
            ([], (0, 0, 6, 4), []),
            ([3], (1, 2, 6, 4), [(1, 2, 6, 4)]),
            ([0, 0], (1, 2, 7, 4), [(4, 3, 4, 3)] * 2),
            ([0, 3, 0, 1, 0], (0, 0, 10, 4), [(0, 0, 7.5, 0), (0, 0, 7.5, 4), (0, 4, 7.5, 4), (7.5, 0, 10, 4), (10, 0, 10, 4)]),
            ([1, 1], (3, 0, 3, 4), [(3, 0, 3, 4)] * 2),
            ([1, 1], (0, 3, 4, 3), [(0, 3, 4, 3)] * 2),
        ):
            with self.subTest(sizes=sizes, r=r):
                self.boxes(squarify(sizes, r), want)

    def test_squarify_ties(self):
        """Go's TestSquarifyTies: rounding noise never flips equal sizes."""
        for sizes in ([1, 1], [1, 1 + 1e-12], [1 + 1e-12, 1], [0.1 + 0.2, 0.3], [0.3, 0.1 + 0.2]):
            self.assertEqual(_round(squarify(sizes, (0, 0, 100, 100))[0]), (0, 0, 100, 50), sizes)
        self.assertEqual(squarify([1.1, 1], (0, 0, 100, 100))[0][3], 100)
        for n in (4, 9, 16, 25):
            for x0, y0, x1, y1 in squarify([1] * n, (0, 0, 120, 120)):
                self.assertAlmostEqual(x1 - x0, 120 / math.sqrt(n), delta=1e-9)
                self.assertAlmostEqual(y1 - y0, 120 / math.sqrt(n), delta=1e-9)

    def test_squarify_fills(self):
        """Go's TestSquarifyFills: each box has its size's share of the
        whole, inside it, and no two overlap."""
        rnd = random.Random(9)
        for _ in range(100):
            at = 8, 30.5, 48 + rnd.random() * 900, 70.5 + rnd.random() * 500
            sizes = [rnd.choice([0.0, math.exp(-20 * rnd.random()), rnd.random(), rnd.random()]) for _ in range(rnd.randint(1, 40))]
            if not (total := sum(sizes)):
                continue
            whole, got = (at[2] - at[0]) * (at[3] - at[1]), squarify(sizes, at)
            for i, (b, v) in enumerate(zip(got, sizes)):
                self.assertTrue(at[0] <= b[0] <= b[2] <= at[2] and at[1] <= b[1] <= b[3] <= at[3], b)
                self.assertAlmostEqual((b[2] - b[0]) * (b[3] - b[1]), whole * v / total, delta=1e-6 * whole)
                for a in got[:i]:
                    self.assertFalse(min(a[2], b[2]) - max(a[0], b[0]) > 1e-9 and min(a[3], b[3]) - max(a[1], b[1]) > 1e-9)

    def test_rows(self):
        """Go's TestTreemapRows: what the rows, the table and the
        description say, group by group."""
        none = f'{DASH} no data'
        for c, rows, table, desc in (
            (grouped(),
             ['Cloud|Compute: Cloud, Compute: Spend 450K; Share 47.9%; Of group 64.3%',
              'Cloud|Storage: Cloud, Storage: Spend 200K; Share 21.3%; Of group 28.6%',
              'Cloud|Other: Cloud, Other: Spend 50K; Share 5.3%; Of group 7.1%',
              'Cloud|DNS: Cloud, DNS: Spend 0.01K; Share <0.1%; Of group <0.1%',
              'People|Salaries: People, Salaries: Spend 240K; Share 25.5%; Of group 100%',
              'People|Other: People, Other: Spend no data'],
             ['Group|Item|Spend|Share|Of group', 'Cloud|Compute|450K|47.9%|64.3%', 'Cloud|Storage|200K|21.3%|28.6%',
              'Cloud|Other|50K|5.3%|7.1%', 'Cloud|DNS|0.01K|<0.1%|<0.1%', 'People|Salaries|240K|25.5%|100%',
              f'People|Other|{none}|{none}|{none}', 'Total|940K|100%|'],
             'Treemap of Spend: 6 items in 2 groups: Cloud 74.5%, People 25.5%. Total 940K. 1 item is too small to draw; '
             'the table lists every item. 1 item with no data.'),
            (Chart('t', 'T', [Treemap('Cost', ['a', '', 'c'], [1, 3, 0])], x_label='Service'),
             ['|a: a: Cost 1; Share 25%', '|: Item 2: Cost 3; Share 75%', '|c: c: Cost 0; Share 0%'],
             ['Service|Cost|Share', 'a|1|25%', 'Item 2|3|75%', 'c|0|0%', 'Total|4|100%'],
             'Treemap of Cost: 3 items, the largest Item 2 with 75%. Total 4. 1 item is too small to draw; the table lists '
             'every item.'),
            (Chart('t', 'T', [Treemap('g', ['a'], [0]), Treemap('h', ['a'], [-1])]),
             ['g|a: g, a: 0', 'h|a: h, a: no data'],
             ['Group|Item|Value|Share|Of group', f'g|a|0|{none}|{none}', f'h|a|{none}|{none}|{none}'],
             'Treemap: 2 items in 2 groups: g, h. No data.'),
            (Chart('t', 'T', [Treemap('g', [])]), [], ['Item|g|Share'], 'Treemap. No data.'),
        ):
            with self.subTest(desc=desc):
                root = self.check(c)
                self.assertEqual([f'{r.get("ky", "")}|{r["k"]}: {reading(r)}' for r in tips(root)['rows']], rows)
                self.assertEqual(['|'.join(''.join(td.itertext()) for td in tr)
                                  for tr in ET.fromstring(render(c)[1]).iter('tr')], table)
                self.assertEqual(description(root), desc)

    def test_keys(self):
        """Go's TestTreemapKeys: ids hash the leaf and its group, U+001F
        between them, and a flat treemap's the leaf alone; two pairs that
        read alike still differ."""
        root = self.check(grouped())
        tile, = [el for el in root.iter() if el.get('data-hp-i') == '0']
        self.assertEqual(tile.get('id'), 'tm-e-' + fnv1a('Compute\x1fCloud'))
        self.assertIn(f'<tr id="tm-r-{fnv1a("Other" + chr(31) + "Cloud")}">', render(grouped())[1])
        root = self.check(Chart('tm', 'T', [Treemap(None, ['Compute'], [1])]))
        self.assertEqual(with_class(root, 'hp-tile')[0].get('id'), 'tm-e-' + fnv1a('Compute'))
        self.assertNotIn('ky', tips(root)['rows'][0])
        g, = with_class(root, 'hp-series')
        self.assertEqual((g.get('data-hp-series'), g.get('id')), ('Series 1', 'tm-s-' + fnv1a('#0')))
        self.check(Chart('tm', 'T', [Treemap('c', ['a\x1fb'], [1]), Treemap('b\x1fc', ['a'], [1])]))

    def test_labels(self):
        """Names inside their tiles and clear of their group's, cut to three
        letters at least, none on a tile too small for one."""
        root = self.check(grouped())
        self.assertEqual(texts(root, 'hp-group-label'), ['Cloud', 'People'])
        self.assertEqual(texts(root, 'hp-tile-label'), ['Compute', 'Storage', 'Other', 'Salaries'])
        self.assertEqual({el.get('pointer-events') for el in with_class(root, 'hp-labels') + with_class(root, 'hp-group')}, {'none'})
        for w in range(50, 400, 25):
            root = self.check(Chart('t', 'T', [Treemap('A long group name', ['A long leaf name', 'b'], [9, 1]),
                                               Treemap('m', ['W' * 40], [9])], width=w, height=120))
            boxes = []
            for el in with_class(root, 'hp-label'):
                x, y = float(el.get('x')), float(el.get('y'))
                tw = width(el.text, 12)
                self.assertLessEqual(x + tw, w + 0.01)
                self.assertTrue(not el.text.endswith('…') or len(el.text) >= 4, el.text)
                for b in boxes:
                    self.assertFalse(x < b[2] and b[0] < x + tw and y - 6 < b[3] and b[1] < y + 6, (w, el.text))
                boxes.append((x, y - 6, x + tw, y + 6))

    def test_live_data(self):
        """No size makes a chart fail that was drawn with others."""
        for ys in ([0] * 4, [math.nan] * 4, [1e300] * 4, [5e-324] * 4, [5e-324, 1, 0, 1e300], [None, 'x', 10 ** 400, 1e301]):
            for w, h in ((480, 200), (50, 50)):
                with self.subTest(ys=ys, width=w):
                    root = self.check(Chart('t', 'T', [Treemap('g', STAGES, ys), Treemap('h', STAGES, ys[::-1])], width=w, height=h))
                    self.assertEqual(len(tips(root)['rows']), 8)
                    self.assertNotRegex(ET.tostring(root, encoding='unicode'), r'nan|\binf\b')


if __name__ == '__main__':
    unittest.main()
