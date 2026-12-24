"""Tests of render_align.py, the panels of one figure on shared axes, with
what they need of a chart alone: categories, min_margins and pinned slots.
The multiples fixture, and the tables of Go's own tests (plot/align_test.go
and plot/categories_test.go).
"""

from __future__ import annotations

import copy
import math
import random
import tempfile
import unittest
import xml.etree.ElementTree as ET
from contextlib import redirect_stdout
from dataclasses import replace
from datetime import timedelta
from io import StringIO

import render_fixtures
from render import (Bins, Bullet, Cells, Chart, Funnel, Gauge, Heatmap, Margins, Mark, Pie, Radar, Range, Rule, RuleX,
                    Shape, Treemap, Units, render)
from render_align import SHARES, align, merge_order
from test_render import T0, corpus, hpcheck, tips
from test_rows import description, drawn, plot, texts, with_class

NAN = math.nan
QUARTERS = ['Q1', 'Q2', 'Q3', 'Q4']


def minutes(n: int, step: int) -> list:
    return [T0 + timedelta(minutes=step * i) for i in range(n)]


def of(*marks, **kw) -> Chart:
    return Chart('c', '', list(marks), **kw)


def line(*ys, name='l', xs=(0, 1, 2), **kw) -> Chart:
    return of(Mark('line', name, list(xs[:len(ys)]), list(ys)), **kw)


def numbers(root: ET.Element, attr: str) -> list[float]:
    return [float(v) for v in (root.get(attr) or 'none').split()[1:]]


def ticks(root: ET.Element, axis: str) -> list[str]:
    return [t for g in with_class(root, f'hp-axis-{axis}') for t in texts(g, 'hp-tick')]


def slots(root: ET.Element) -> list[str]:
    """name=slot of every series, in drawing order."""
    return [f"{g.get('data-hp-series')}={g.get('class').split()[1][4:]}" for g in with_class(root, 'hp-series')]


def rows(c: Chart) -> list[str]:
    return [' | '.join(''.join(cell.itertext()) for cell in tr) for tr in ET.fromstring(render(c)[1]).iter('tr')]


def entries(root: ET.Element) -> list[str]:
    """What each row of the tooltips says after its category."""
    return [' | '.join(v[2] for v in r['v']) for r in tips(root)['rows']]


class Figures(unittest.TestCase):
    """What the tests below share."""

    def aligned(self, share: str, *charts: Chart) -> tuple[list[Chart], list[ET.Element]]:
        """Align the charts, hold every copy to the spec, and return them
        and their documents."""
        charts = [replace(c, id=f'p{i}') for i, c in enumerate(charts)]
        before = copy.deepcopy(charts)
        out = align(charts, share)
        self.assertEqual(repr(charts), repr(before), 'align changed its charts')
        self.assertEqual([c.id for c in out], [c.id for c in charts])
        for c in out:
            svg, table = render(c)
            self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])
        return out, [drawn(c) for c in out]

    def same(self, docs: list[ET.Element], *attrs: str) -> list:
        """Each attribute's one value over the roots."""
        for a in attrs:
            self.assertEqual(len({d.get(f'data-hp-{a}') for d in docs}), 1, [d.get(f'data-hp-{a}') for d in docs])
        return [docs[0].get(f'data-hp-{a}') for a in attrs]


class Align(Figures):
    def test_fixture(self):
        """The renderer's files pass every check of the fixture, its should
        ones too, the attributes and slots that all panels share among them."""
        with tempfile.TemporaryDirectory() as out:
            with redirect_stdout(StringIO()) as said:
                self.assertEqual(render_fixtures.main([out]), 0)
            self.assertRegex(said.getvalue(), r'(?m)^rendered multiples$')
            with redirect_stdout(StringIO()) as said:
                code = hpcheck.main(['fixtures', '--out', out, '--require', 'multiples'])
        self.assertEqual(code, 0, said.getvalue())
        self.assertEqual([s for s in said.getvalue().splitlines() if 'multiples' in s], ['PASS multiples (your output)'])

    def test_one(self):
        """A chart aligned with none but itself is drawn as it was."""
        charts = {**corpus(), **{f'{k} {i}': c for k, pair in alignable().items() for i, c in enumerate(pair)}}
        for name, c in charts.items():
            want = render(c)
            for share in SHARES:
                with self.subTest(chart=name, share=share):
                    self.assertEqual(render(align([c], share)[0]), want)

    def test_one_with_bubbles_at_zero(self):
        """A bubble that zero cuts asks for no more room, however often its
        chart is aligned: nothing it could get would make it whole."""
        c = of(Mark('dot', 'l', [0, 90], [0.1, 400], size=[100, 3]))
        pair = align([c, c])
        self.assertEqual([render(v) for v in pair], [render(c)] * 2)
        self.assertEqual([render(v) for v in align(pair)], [render(c)] * 2)
        # And one share of a lone chart with bubbles or cells moves nothing.
        cells = of(Cells('p50', -5, 5, 5, 5, [], [1]), Mark('dot', 's', [18, 18], [3, 20]), width=240, height=140)
        for v in (c, cells):
            for share in SHARES:
                self.assertEqual(render(align([v], share)[0]), render(v))

    def test_lines(self):
        """Three lines over time that differ in all that can differ: extents,
        the width of their labels, a label above, a direct label."""
        a = of(Mark('line', 'p50', minutes(5, 5), [1, 2, 3, 2, 1]), y_label='ms')
        b = of(Mark('line', 'p95', minutes(9, 5), [1e6, 2e6, 3e6, 1, 1, 1, 1, 1, 12345678]),
               Mark('line', 'p50', minutes(9, 5), [1, 2, 3, 4, 5, 6, 7, 8, 9]))
        c = of(Mark('line', 'p95', minutes(2, 90), [5, -400]), x_label='Time')
        t0 = int(T0.timestamp() * 1000)
        _, docs = self.aligned('xy', a, b, c)
        _, x, y = self.same(docs, 'plot', 'x', 'y')
        self.assertEqual(x, f'time {t0} {t0 + 90 * 60000}')
        lo, hi = map(float, y.split()[1:])
        self.assertTrue(lo <= -400 and 12345678 <= hi <= 2e7, y)
        for axis in 'xy':
            self.assertGreater(len(ticks(docs[0], axis)), 1)
            self.assertEqual(ticks(docs[0], axis), ticks(docs[2], axis))
        # p50 comes first, so it has slot 1 in every chart, second in b.
        self.assertEqual([slots(d) for d in docs], [['p50=1'], ['p95=2', 'p50=1'], ['p95=2']])

        _, docs = self.aligned('x', a, b, c)
        self.same(docs, 'plot', 'x')
        self.assertEqual([d.get('data-hp-y') for d in docs], [drawn(v).get('data-hp-y') for v in (a, b, c)])
        _, docs = self.aligned('y', a, b, c)
        self.same(docs, 'plot', 'y')
        self.assertEqual([d.get('data-hp-x') for d in docs], [drawn(v).get('data-hp-x') for v in (a, b, c)])
        _, docs = self.aligned('none', a, b, c)
        self.same(docs, 'plot')
        self.assertEqual(slots(docs[2]), ['p95=2'])

    def test_domains(self):
        """The shared domains are what each kind of chart asks of its own."""
        xs = [0, 1, 2]
        area = of(Mark('area', 'l', xs, [20, 30, 40]))
        stacked = of(Mark('area', 'l', xs, [20, 30, 40]), Mark('area', 'm', xs, [20, 30, 60]), stack=True)
        zeros = of(Mark('area', 'l', xs, [0, 0, 0]))
        for name, charts, x, y in (
                ('union, rounded once', [line(12, 13, 14), line(97, 55, 41)], 'linear 0 2', 'linear 0 100'),
                ('an area brings zero', [line(52, 53, 54), area], 'linear 0 2', 'linear 0 60'),
                ('after stacking', [line(1, 2, 3), stacked], 'linear 0 2', 'linear 0 100'),
                ('a fixed domain that holds all', [line(12, 13, 14), line(4, 5, 6, y_domain=(3, 97))], 'linear 0 2', 'linear 3 97'),
                ('two fixed domains', [line(4, 5, 6, y_domain=(3, 50)), line(1, 2, 3, y_domain=(40, 97))], 'linear 0 2', 'linear 3 97'),
                ('a fixed domain that does not', [line(12, 13, 114), line(1, 2, 3, y_domain=(3, 97))], 'linear 0 2', 'linear 0 150'),
                ('data outside a fixed domain', [line(12, 13, 14), line(1, 2, 3000, y_domain=(3, 97))], 'linear 0 2', 'linear 3 97'),
                ('all zeros', [zeros, area], 'linear 0 2', 'linear 0 40'),
                ('nothing but zeros', [zeros, line(0, 0, 0)], 'linear 0 2', 'linear 0 1'),
                ('one value each', [line(5, 5, 5), line(5, 5, 5)], 'linear 0 2', 'linear 4 6'),
                ('a rule counts', [line(1, 2, 3), of(Mark('line', 'l', xs, [1, 2, 3]), Rule(38))], 'linear 0 2', 'linear 0 40'),
                ('log', [line(3, 40, 400, y_log=True), line(0, 4000, 80000, y_log=True)], 'linear 0 2', 'log 2 100000'),
                ('bins are not rounded', [of(Bins('l', [0.5, 1.5, 2.5], [3, 4])), line(1, 2, 3)], 'linear 0 2.5', 'linear 0 4'),
                ('missing values', [line(None, 13, 14), line(NAN, 55, math.inf)], 'linear 0 2', 'linear 0 60'),
                ('a fixed x', [line(12, 13, 14, x_domain=(-1, 9)), line(97, 55, 41)], 'linear -1 9', 'linear 0 100')):
            with self.subTest(name):
                _, docs = self.aligned('xy', *charts)
                self.assertEqual(self.same(docs, 'plot', 'x', 'y')[1:], [x, y])

    def test_bubbles(self):
        """Every bubble of every chart is whole, though the shared domain is
        wider than the one its own chart fitted it in, and one size has one
        radius."""
        near = Mark('dot', 'l', [0, 1, 2], [10, 14, 19.9], size=[1, 4, 9])
        far = Mark('dot', 'l', [0, 90], [0.1, 400], size=[100, 3])
        for log in (False, True):
            out, docs = self.aligned('xy', of(near, y_log=log), of(far, y_log=log))
            self.same(docs, 'plot', 'x', 'y')
            self.assertEqual([c.bubble.max for c in out], [100, 100])
            for d in docs:
                self.assertGreater(len(ticks(d, 'y')), 1)
                _, top, _, bottom = plot(d)
                for el in with_class(d, 'hp-dot'):
                    y, r = float(el.get('cy')), float(el.get('r'))
                    x = float(el.get('cx'))
                    if log or y < bottom - 1 and x > plot(d)[0] + 1:  # not at zero, which a domain does not cross
                        self.assertTrue(top - 0.1 <= y - r and y + r <= bottom + 0.1, (log, y, r))
        self.assertEqual([c.bubble.max for c in align([of(near), of(far)], 'none')], [0, 0])

    def test_then_another_domain(self):
        """A chart that align returned takes another domain as any does: the
        ticks that came with a shared domain go with that domain only."""
        a, b = (of(Mark('dot', 'l', [0, 1, 2], ys, size=[1, 4, 9])) for ys in ([100, 140, 199], [300, 140, 990]))
        out = align([a, b])
        self.assertIsNotNone(out[0].shared.y)
        for d in ((0, 1e6), (150, 260), (0.5, 0.9), None):
            c = replace(out[0], x_domain=d, y_domain=d)
            self.assertEqual(render(c), render(replace(c, shared=None)), d)

    def test_one_step(self):
        """Panels of one width have the same ticks, though the wide labels
        of one leave it a narrower plot than the others have alone."""
        bins, wide = of(Bins('b', [0, 700], [1]), width=340), line(1e6, 2e6, 33333333, xs=[0, 350, 700], width=340)
        for name, charts in (('bins', (bins, wide)), ('a fixed domain', (line(1, 2, 3, x_domain=(0, 700), width=340), wide)),
                             ('no data', (bins, wide, of(width=340)))):
            with self.subTest(name):
                _, docs = self.aligned('x', *charts)
                self.assertEqual(self.same(docs, 'plot', 'x')[1], 'linear 0 700')
                self.assertEqual([ticks(d, 'x') for d in docs], [['0', '500']] * len(docs))

    def test_categories(self):
        """One list of categories, in which a chart keeps the places of those
        it lacks."""
        def bars(*cats):
            return of(Mark('bar', 'Spend', list(cats), [10 * i + 10 for i in range(len(cats))]))
        out, docs = self.aligned('xy', bars('Jan', 'Mar'), bars('Jan', 'Feb', 'Mar'), bars('Dec', 'Jan'), bars('x'))
        for c in out:
            self.assertEqual(c.categories, ['Dec', 'Jan', 'Feb', 'Mar', 'x'])
        self.same(docs, 'plot', 'x', 'y')
        self.assertEqual(entries(docs[0]), ['–', '10', '–', '20', '–'])
        self.assertEqual(len(rows(out[0])), 6)
        out[0].categories[0] = 'changed'
        self.assertEqual(out[1].categories[0], 'Dec', 'two charts share one list')
        out, _ = self.aligned('y', bars('Jan', 'Mar'), bars('Feb'))
        self.assertIsNone(out[0].categories)

    def test_merge_order(self):
        for lists, want in (
                ('', ''), ('abc', 'abc'), ('abc abc', 'abc'), ('ac abc', 'abc'), ('bc ab', 'abc'), ('ab bc', 'abc'),
                ('ab cd', 'abcd'), (' ab', 'ab'), ('abc xyb', 'axybc'), ('abd cd', 'abcd'),
                ('ab ba', 'ab'),  # the first list's order stands
                ('abc cxa', 'abcx'),  # x after c, as in its list
                ('d abcd ef', 'abcdef'),
                ('c bc ac abc', 'abc'),  # the last list tells a from b
                ('ad de abcf af abef', 'abcdef'),
                ('c bc ac abc ba', 'abc'),  # too late to tell otherwise
                ('cab bc ad da', 'cadb')):
            self.assertEqual(''.join(merge_order([list(s) for s in lists.split(' ')])), want, lists)
        # Lists that leave out some of one order keep it, all of them.
        r = random.Random(1)
        for _ in range(500):
            lists = [[str(c) for c in range(70) if r.random() < 1 / 9] for _ in range(r.randint(2, 6))]
            at = {s: i for i, s in enumerate(merge_order(lists))}
            self.assertEqual(len(at), len({s for v in lists for s in v}))
            for v in lists:
                self.assertEqual(v, sorted(v, key=at.get), lists)

    def test_steps(self):
        """Waterfalls and funnels take the steps of all, each keeping its own
        order."""
        for kind in ('waterfall', 'funnel'):
            def steps(*cats):
                ys = [9 - i for i in range(len(cats))]
                return of(Funnel('Cash', list(cats), ys) if kind == 'funnel' else Mark(kind, 'Cash', list(cats), ys))
            out, _ = self.aligned('xy', steps('Refunds', 'Tax'), steps('Sales', 'Tax'), steps('Sales', 'Refunds', 'Tax'))
            self.assertEqual(out[0].categories, ['Sales', 'Refunds', 'Tax'])

    def test_empty(self):
        """A chart waiting for data draws the shared axes, has no say in the
        domains and describes itself as it does alone, but for the axes."""
        for kind, xs in (('linear', [3, 9]), ('time', minutes(2, 5)), ('band', ['a', 'b'])):
            full = of(Mark('line', 'a', xs, [100, 200]))
            for name, empty in (('no points', of(Mark('line', 'a', [], []))), ('no marks', of()),
                                ('no values', of(Mark('line', 'a', xs, [None, NAN]))), ('only rules', of(RuleX(xs)))):
                with self.subTest(kind=kind, empty=name):
                    out, docs = self.aligned('xy', full, empty, empty)
                    _, x, y = self.same(docs, 'plot', 'x', 'y')
                    self.assertEqual((x.split()[0], y), (kind, 'linear 100 200'))
                    self.assertTrue(ticks(docs[0], 'x'))
                    self.assertEqual(ticks(docs[0], 'x'), ticks(docs[1], 'x'))
                    self.assertEqual(texts(docs[1], 'hp-empty'), texts(drawn(empty), 'hp-empty'))
                    self.assertEqual(description(docs[1]).split('.')[0], description(drawn(empty)).split('.')[0])
                    self.assertFalse([el for el in with_class(docs[1], 'hp-line') if el.get('d')])
        # Without values, areas among them still ask for zero.
        _, docs = self.aligned('xy', line(100, 200), of(Mark('area', 'b', [], [])))
        self.assertEqual(numbers(docs[0], 'data-hp-y')[0], 0)
        # Beside a heatmap that waits too, the axis is one of categories.
        for c, want in ((of(Heatmap('h', [], [], [])), 'band'), (of(Units('u', [], [])), None)):
            self.assertEqual(self.aligned('x', of(), c)[1][0].get('data-hp-x'), want)
        # All wait: they are as they were.
        wait = line()
        out, docs = self.aligned('xy', wait, wait)
        self.assertEqual((docs[0].get('data-hp-x'), out[0].x_domain), (drawn(wait).get('data-hp-x'), None))

    def test_colors(self):
        """A name keeps one colour, whatever its place and its mark."""
        ab, abc = ['a', 'b', 'rest'], [3, 2, 1]

        def ln(name, slot=0):
            return Mark('line', name, [1], [1], slot=slot)

        def div(name, neutral=False):
            return Mark('diverging', name, ab, abc, neutral=neutral)
        for name, charts, want in (
                ('by appearance', [of(ln('a')), of(ln('b'), ln('a'))], ['a=1', 'b=2 a=1']),
                ('a pin in a later chart', [of(ln('a'), ln('b')), of(ln('a', 2))], ['a=2 b=1', 'a=2']),
                ('one pin twice', [of(ln('a', 3)), of(ln('a', 3))], ['a=3', 'a=3']),
                ('markup', [of(ln('"><script>')), of(ln('</g>'), ln('"><script>'))], ['"><script>=1', '</g>=2 "><script>=1']),
                ('one name twice', [of(ln('a'), ln('a')), of(ln('b'), ln('a'))], ['a=1 a=2', 'b=3 a=1']),
                ('other marks', [of(ln('a')), of(Funnel('b', ab, abc)), of(Gauge('a', None, 0, 1)), of(Radar('z', [], []))],
                 ['a=1', 'b=2', 'a=1', 'z=3']),
                ('slices, and the rest last', [of(Pie('', ab, abc, other='rest')), of(ln('c'), ln('b'))], ['a=1 b=2 rest=4', 'c=3 b=2']),
                ('a pinned slice', [of(Pie('', ab, abc, slots=[0, 0, 1])), of(ln('rest'))], ['a=2 b=3 rest=1', 'rest=1']),
                ('groups of leaves', [of(Treemap('b', ab, abc), Treemap('a', ab, abc)), of(ln('a'))], ['b=1 a=2', 'a=2']),
                ('the neutral level last', [of(div('no'), div('so so', True), div('yes')), of(ln('d'))], ['no=1 so so=4 yes=2', 'd=3'])):
            with self.subTest(name):
                _, docs = self.aligned('none', *charts)
                self.assertEqual([' '.join(slots(d)) for d in docs], want)

    def test_shapes(self):
        """A dumbbell's name has one shape as it has one colour."""
        def d(name, symbol=''):
            return Mark('dumbbell', name, ['x'], [1], symbol=symbol)
        for name, charts, want in (
                ('a chart lacks one', [of(d('a'), d('b'), d('c')), of(d('a'), d('c'))], ['a=circle b=diamond c=square', 'a=circle c=square']),
                ('another order', [of(d('a'), d('b')), of(d('b'), d('a'))], ['a=circle b=diamond', 'b=diamond a=circle']),
                ('set in a later chart', [of(d('a'), d('b')), of(d('b', 'circle'), d('a'))], ['a=diamond b=circle', 'b=circle a=diamond']),
                ('set in both', [of(d('a', 'x'), d('b')), of(d('a', 'square'), d('b'))], ['a=x b=circle', 'a=square b=circle']),
                ('color alone', [of(d('a', 'circle'), d('b', 'circle')), of(d('b'), d('a'))], ['a=circle b=circle', 'b=circle a=']),
                ('two names that ask for one', [of(d('a', 'x'), d('b')), of(d('b', 'x'), d('a'))], ['a=x b=', 'b=x a=']),
                ('more names than shapes', [of(d('a'), d('b'), d('c')), of(d('d'), d('e'), d('f')), of(d('a'), d('g'))],
                 ['a=circle b=diamond c=square', 'd=triangle e=triangle-down f=x', 'a=circle g='])):
            with self.subTest(name):
                out, _ = self.aligned('none', *charts)
                self.assertEqual([' '.join(f'{m.name}={m.symbol}' for m in c.marks) for c in out], want)

    def test_errors(self):
        ab, ys = ['a', 'b'], [1, 2]

        def l(name, slot=0, **kw):
            return of(Mark('line', name, [1, 2], ys, slot=slot), **kw)

        def heat(edges, *names):
            return of(Heatmap('h', ['c'] * len(names), list(names), [0] * len(names), edges))
        nine, wf = [l(str(i)) for i in range(9)], [of(Mark('waterfall', 'w', x, ys)) for x in (ab, ab[::-1])]
        kinds = 'charts that share x need one kind'
        for name, charts, share, want in (
                ('none', [], 'xy', 'align takes 1 to 64 charts, not 0'),
                ('65', [of()] * 65, 'xy', 'align takes 1 to 64 charts, not 65'),
                ('64', [of()] * 64, 'xy', None),
                ('a share', [of()], 'yx', "unknown share 'yx' (one of xy, x, y, none)"),
                ("a chart's own error", [of(), of(), of(Mark('line', 'p', [1, 2], []))], 'xy', "chart 2: mark 0 (line 'p')"),
                ('one name, two pins', [l('p95', 1), of(), l('p95', 3)], 'xy',
                 "chart 2: mark 0 (line 'p95'): slot 3, but chart 0 pins 'p95' to slot 1"),
                ('two names, one pin', [l('a', 1), l('b', 1)], 'none', "chart 1: mark 0 (line 'b'): slot 1, but chart 0 pins 'a' to slot 1"),
                ('two pins in one chart', [of(Mark('line', 'a', [1], [1], slot=3), Mark('dot', 'b', [1], [1], slot=3))], 'xy',
                 "mark 0 (line 'a') and mark 1 (dot 'b') are both pinned to slot 3"),
                ("a slice's pin", [l('b', 1), of(Pie('', ab, ys, slots=[0, 2]))], 'none', "slot 2, but chart 0 pins 'b' to slot 1"),
                ('nine names', nine, 'xy', 'the charts have 9 series names; at most 8 can be told apart'),
                ('eight names', nine[:8], 'xy', None),
                ('kinds', [of(), l('a'), of(Mark('bar', 'a', ab, ys))], 'xy', kinds),
                ('kinds, a radar', [l('a'), of(Radar('r', ['a', 'b', 'c'], [1, 2, 3]))], 'x', kinds),
                ('kinds, a rule', [l('a'), of(RuleX(minutes(1, 1)))], 'x', kinds),
                ('kinds, a list', [l('a'), of(categories=ab)], 'x', kinds),
                ('kinds not shared', [l('a'), of(Mark('bar', 'a', ab, ys))], 'y', None),
                ('kinds beside a pie', [of(Pie('', ab, ys)), l('c'), of(Gauge('g', 0, 0, 1))], 'xy', None),
                ('log and linear y', [l('a'), l('a', y_log=True)], 'y',
                 "chart 1: the y axis is log, but chart 0's is linear; charts that share it need one scale"),
                ('log and linear x', [l('a', x_log=True), l('a')], 'xy', "chart 1: the x axis is linear, but chart 0's is log"),
                ('log and linear, not shared', [l('a'), l('a', y_log=True)], 'x', None),
                ('a waterfall in another order', wf, 'xy', "chart 1: mark 0 (waterfall 'w'): categories lists 'a' before 'b'"),
                ('thresholds', [heat([1, 2], 'r'), heat([], 'r'), heat([1, 3], 'r')], 'xy',
                 "chart 2: mark 0 (heatmap 'h'): thresholds differ from chart 0's"),
                ('thresholds, not shared', [heat([1, 2], 'r'), heat([1, 3], 'r')], 'x', None),
                ('too many cells together', [heat([], *(f'{k}{i}' for i in range(1500))) for k in 'rs'], 'xy',
                 '3000 rows by 1 columns are 3000 cells, more than 2000'),
                ('too many spokes together', [of(Radar('r', list(s), [0] * len(s))) for s in ('1234567', 'abcdef')], 'x', '13 spokes')):
            with self.subTest(name):
                if want is None:
                    align(charts, share)
                    continue
                with self.assertRaises(ValueError) as e:
                    align(charts, share)
                self.assertIn(want, str(e.exception))

    def test_marks(self):
        """Two charts of every kind of mark, one with other labels than its
        partner: what they share is the same, the charts given are untouched,
        and aligned again they stay as they are."""
        for name, pair in alignable().items():
            for share in SHARES:
                for height in (0, 260) if pair[0].height == 0 else (260,):
                    with self.subTest(marks=name, share=share, height=height):
                        out, docs = self.aligned(share, *(replace(c, height=height) for c in pair))
                        if height or share in ('xy', 'x'):  # else the height goes by a chart's own rows
                            self.same(docs, 'plot')
                        if share == 'xy':
                            self.same(docs, 'x', 'y')
                        self.assertEqual([render(c) for c in align(out, share)], [render(c) for c in out])

    def test_elements(self):
        """What marks without axes share: the scale of radars, the rows and
        the colours of heatmaps, and the icons of units."""
        pairs = alignable()
        a, b = pairs['radar']
        out, _ = self.aligned('xy', a, b, of(Radar('a', [], [])))
        for c in out:
            self.assertEqual((tuple(c.y_domain), len(c.categories)), ((0, 6000), 4))
        out, _ = self.aligned('xy', replace(a, y_domain=(0, 7000)), b)
        self.assertEqual(tuple(out[1].y_domain), (0, 7000))
        self.assertIsNone(align([a, b], 'x')[0].y_domain)

        a, b = pairs['heatmap']
        out, docs = self.aligned('xy', a, b, of(Heatmap('a', [], [], [])))
        for c, d in zip(out, docs):
            self.assertTrue(c.marks[0].thresholds)
            self.assertEqual(c.marks[0].thresholds, out[0].marks[0].thresholds)
            self.assertEqual(ticks(d, 'y'), ['r', 's', 'a long row name'])
            self.assertEqual(len(with_class(d, 'hp-cell')), 12)
        self.assertGreaterEqual(len(with_class(docs[2], 'hp-nodata')), 12)
        a, b = pairs['units']
        out, _ = self.aligned('xy', a, b)
        self.assertEqual(out[0].marks[0].per, out[1].marks[0].per)
        self.assertEqual([c.marks[0].per for c in align([a, b], 'x')], [0, 0])

    def settled(self, share: str, *charts: Chart) -> tuple[list[Chart], list[ET.Element]]:
        """Align the charts, and again, which changes nothing."""
        out, docs = self.aligned(share, *charts)
        for i, (once, twice) in enumerate(zip(out, align(out, share))):
            self.assertEqual(render(twice), render(once), f'chart {i} is drawn differently when aligned twice')
        return out, docs

    def test_sizes(self):
        """Panels of every kind in four sizes settle."""
        sizes = (640, 320), (320, 200), (240, 140), (200, 300)
        for name, pair in alignable().items():
            for share in SHARES:
                with self.subTest(kind=name, share=share):
                    charts = [replace(pair[(i + k) % 2], width=w, height=h) for i, (w, h) in enumerate(sizes) for k in (0, 1)]
                    _, docs = self.settled(share, *charts)
                    for i in range(0, len(docs), 2):
                        self.same(docs[i:i + 2], 'plot')

    def test_round(self):
        """Pies, gauges and radars line up with those of their size, and are
        no smaller than that takes."""
        marks = (Gauge('a', 3, 0, 10), Pie('', ['Search', 'Direct', 'A category with a long name'], [5, 3, 2]),
                 Radar('a', ['Speed', 'Power', 'Range', 'Cost', 'Comfort'], [5, 3, 2, 4, 1]))

        def wide(root):
            return plot(root)[2] - plot(root)[0]
        # The width of the first two panels' plots, None for that of each alone.
        for name, mark, charts, want in (
                *(('one large', m, [{'width': w, 'height': h} for w, h in ((320, 200), (240, 140), (240, 140))], None) for m in marks),
                ('one tall', marks[0], [{'width': 320, 'height': 200}, {'width': 320, 'height': 400}], None),
                ('two with their own margins', marks[0], [{'width': 320, 'height': 200, 'min_margins': Margins(left=100)},
                                                          {'width': 320, 'height': 200, 'min_margins': Margins(right=100)}], 120),
                ('margins of one', marks[0], [{'width': 320, 'height': 200, 'min_margins': Margins(left=100)},
                                              {'width': 320, 'height': 200}], 217),
                # The middle of the room is farther from the edge than a margin may be.
                ('the widest', marks[0], [{'width': 32768, 'height': 200, 'min_margins': Margins(left=16000)},
                                          {'width': 32768, 'height': 200}], None)):
            with self.subTest(name, kind=mark.kind):
                given = [of(mark, **kw) for kw in charts]
                out, docs = self.settled('xy', *given)
                for c, d, doc in zip(out, given, docs):
                    self.assertAlmostEqual(wide(doc), want or wide(drawn(d)), delta=0.02)
                at = {}
                for c, doc in zip(out, docs):
                    self.assertEqual(at.setdefault((c.width, c.height), plot(doc)), plot(doc))

    def test_signs(self):
        """The ticks beside diverging bars have no sign, in a chart that has
        no marks too; its axis line stays at the bottom."""
        def level(name):
            return Mark('diverging', name, ['a', 'b'], [80, 60])
        full, values = of(level('no'), level('yes')), of(Mark('line', 'no', ['a', 'b'], [-80, 80]))
        sizes, signed = ['100', '50', '0', '50', '100'], ['-100', '-50', '0', '50', '100']
        for name, share, charts, want in (
                ('no marks', 'xy', [full, of()], sizes),
                ('y alone', 'y', [of(), full, of()], sizes),
                ('a rule', 'xy', [full, of(Rule(-40))], sizes),
                ('bars without values', 'xy', [full, of(Mark('bar', 'no', ['a', 'b'], [None, NAN]))], signed),
                ('beside values too', 'xy', [full, values, of()], signed),
                ('y not shared', 'x', [full, of(y_domain=(-100, 100))], signed)):
            with self.subTest(name):
                _, docs = self.settled(share, *charts)
                self.assertEqual(ticks(docs[-1], 'y'), want)
                base = with_class(docs[-1], 'hp-baseline')[0].get('y1')
                self.assertEqual(float(base), plot(docs[-1])[3] + 0.5)
        # In other company a chart takes the ticks of that.
        out, _ = self.aligned('xy', full, of())
        _, docs = self.settled('xy', values, out[1])
        self.assertEqual(ticks(docs[1], 'y'), signed)
        _, docs = self.settled('xy', replace(full, horizontal=True), of(horizontal=True))
        self.assertEqual(ticks(docs[1], 'x'), ticks(docs[0], 'x'))
        self.assertFalse([t for t in ticks(docs[1], 'x') if t[0] == '-'])

    def test_lone(self):
        """The only chart on axes, or the only one of its kind, is drawn as
        it was beside others."""
        x = ['a', 'b', 'c']
        pie, bubble = of(Pie('', x, [1, 2, 3])), of(Mark('dot', 'z', [0, 90], [0.1, 400], size=[100, 3]))
        units = of(Units('u', x, [4000, 2000, 9000], per=10))  # which it raises, and says so
        self.assertIn('raised from 10', description(drawn(units)))
        self.assertEqual(description(self.settled('y', pie, units)[1][1]), description(drawn(units)))
        for c in (line(1, 2, 3), bubble, of(Gauge('g', 3, 0, 10)), of(Treemap('', x, [1, 2, 3])), of(Radar('r', x, [1, 2, 3]))):
            with self.subTest(kind=c.marks[0].kind):
                out, _ = self.settled('y', pie, c)
                self.assertEqual(plot(drawn(out[1])), plot(drawn(c)))
                self.assertEqual(tuple(out[1].min_margins), (0, 0, 0, 0))
                if isinstance(c.marks[0], Mark):
                    self.assertEqual((out[1].x_domain, out[1].y_domain), (None, None))
                self.assertEqual([drawn(out[1]).get(f'data-hp-{a}') for a in 'xy'], [drawn(c).get(f'data-hp-{a}') for a in 'xy'])

    def test_empty_cells(self):
        """A grid that waits for its values asks for no room, so a domain
        that align gives may cut through it. A caller's may not."""
        grid = Cells('g', -5, 5, 5, 5, [], [1])
        c = of(grid, Mark('dot', 's', [18, 18], [3, 20]), width=240, height=140)
        for other in (of(grid), line(1, 2, name='s', x_domain=(0, 32))):
            out, docs = self.settled('xy', c, other)
            self.same(docs, 'x', 'y')
            with self.assertRaisesRegex(ValueError, 'edge 12 cuts through a column of cells'):
                render(replace(out[0], x_domain=(12, 32)))
        # Nor may align's own once the grid has values.
        out = align([c, line(1, 2, name='s', x_domain=(0, 32))])
        render(replace(out[0], marks=[replace(grid, x0=0, values=[1, 2, 3, 4, 5])]))
        with self.assertRaisesRegex(ValueError, 'edge 0 cuts through a column of cells'):
            render(replace(out[0], marks=[replace(grid, x0=-2, values=[1, 2, 3, 4, 5])]))

    def test_many_and_small(self):
        """The most panels there may be, at the least size, and beside a large
        one."""
        charts = [line(i, 2 * i, 3 * i, width=60, height=40) for i in range(64)]
        self.same(self.aligned('xy', *charts)[1], 'plot', 'x', 'y')
        _, docs = self.aligned('xy', line(1, 2, 3, width=60, height=40), line(1e6, 2, 3, width=640, height=320, y_label='ms'))
        self.same(docs, 'x', 'y')

    def test_equal_scale(self):
        """Panels of one scale in both directions stay so, on one plot."""
        def rink(label, n):
            return of(Mark('dot', 'Shots', [0] * n, [0] * n), equal_scale=True, width=400, height=400, y_label=label,
                      x_domain=(0, 100), y_domain=(-42.5, 42.5))
        _, docs = self.aligned('xy', rink('', 0), rink('Feet', 3), rink('', 1))
        self.same(docs, 'plot', 'x', 'y')
        (left, top, right, bottom), (x0, x1), (y0, y1) = plot(docs[0]), numbers(docs[0], 'data-hp-x'), numbers(docs[0], 'data-hp-y')
        self.assertAlmostEqual((right - left) / (x1 - x0), (bottom - top) / (y1 - y0), places=2)


def alignable() -> dict[str, tuple[Chart, Chart]]:
    """Charts of every kind of mark, in pairs that differ in their data and
    their labels. Height 0 is a chart whose rows set it."""
    x, more = QUARTERS[:3], ['Q2', 'Q3', 'A quarter with a long name']
    a, b = [4, 7, 5], [2000, 3000, 6000]
    hi, lo = [9, 9, 9], [1, 1, 1]

    def title(*marks, **kw):
        return of(*marks, y_label='Spend', x_label='When', **{'height': 260, **kw})

    def first(*marks, **kw):
        return of(*marks, **{'height': 260, **kw})

    def two(kind, x, a, b, names='ab'):
        return Mark(kind, names[0], x, a), Mark(kind, names[1], x, b)
    turned = {'horizontal': True, 'height': 0}
    return {
        'line': (first(Mark('line', 'a', x, a)), title(Mark('line', 'a', more, b))),
        'area': (first(*two('area', x, a, b), stack=True), title(*two('area', more, b, b), stack=True)),
        'bar': (first(Mark('bar', 'a', x, a)), title(Mark('bar', 'b', more, b))),
        'horizontal bar': (first(Mark('bar', 'a', x, a), **turned), title(Mark('bar', 'b', more, b), Rule(9, 'goal'), **turned)),
        'dot': (first(Mark('dot', 'a', a, a)), title(Mark('dot', 'a', b, b))),
        'bubble': (first(Mark('dot', 'a', a, a, size=a)), title(Mark('dot', 'a', b, b, size=b))),
        'waterfall': (first(Mark('waterfall', 'a', x, a)), title(Mark('waterfall', 'a', x, b))),
        'box': (first(Mark('box', 'a', x[:1], samples=[a])), title(Mark('box', 'a', more[:1], samples=[b]))),
        'candle': (first(Mark('candle', 'a', minutes(3, 5), open=a, high=hi, low=lo, close=a)),
                   title(Mark('candle', 'a', minutes(2, 90), open=a[:2], high=[99, 99], low=lo[:2], close=a[:2]))),
        'bins': (first(Bins('a', [0, 1, 2, 3], a)), title(Bins('a', [2, 4, 6, 8], b))),
        'cells': (first(Cells('a', 0, 0, 1, 3, a, [5])), title(Cells('a', 5, 5, 2, 1, b, [5]))),
        'bullet': (first(Bullet('a', x, a, a)), title(Bullet('a', more, b, ranges=[Range(9000, 'ok')]))),
        'dumbbell': (first(*two('dumbbell', x, a, b)), title(*two('dumbbell', more, a, a, 'ba'))),
        'horizontal dumbbell': (first(*two('dumbbell', x, a, b), **turned), title(*two('dumbbell', more, a, a, 'ba'), **turned)),
        'diverging': (first(*two('diverging', x, a, b)), title(*two('diverging', more, b, a))),
        'pie': (first(Pie('', x, a)), title(Pie('', more, b, hole=0.6))),
        'gauge': (first(Gauge('a', 3, 0, 10)), title(Gauge('a', 3000, 0, 10000, [Range(10, 'ok')]))),
        'treemap': (first(Treemap('', x, a)), title(Treemap('', more, b))),
        'funnel': (first(Funnel('a', x, [9, 5, 1]), height=0), title(Funnel('a', more, [90000, 5, 1]), height=0)),
        'heatmap': (first(Heatmap('a', x, ['r', 'r', 's'], a)),
                    title(Heatmap('a', more, ['s', 'a long row name', 's'], b, show_values=True))),
        'radar': (first(Radar('a', x, a)), title(Radar('a', more, b))),
        'units': (first(Units('a', x, a), height=0), title(Units('a', more, b), height=0)),
    }


def category_charts() -> dict[str, Chart]:
    """Charts of every mark that has categories, over Q1, Q2 and Q3."""
    x, a, b = QUARTERS[:3], [4, 7, 5], [2, 3, 6]
    return {
        'line': of(Mark('line', 'a', x, a, points=True)),
        'area': of(Mark('area', 'a', x, a), Mark('area', 'b', x, b), stack=True),
        'bars': of(Mark('bar', 'a', x, a), Mark('bar', 'b', x, b)),
        'horizontal bars': of(Mark('bar', 'a', x, a), horizontal=True),
        'dots': of(Mark('dot', 'a', x, a, size=b, labels=['one', 'two', 'three'])),
        'box': of(Mark('box', 'a', x, samples=[[1, 2], [3, 4], [5, 6]])),
        'candle': of(Mark('candle', 'a', x, open=a, high=[9] * 3, low=[1] * 3, close=b)),
        'bullet': of(Bullet('a', x, a, b, [Range(5), Range(9)])),
        'dumbbells': of(Mark('dumbbell', 'a', x, a), Mark('dumbbell', 'b', x, b)),
        'diverging': of(Mark('diverging', 'a', x, a), Mark('diverging', 'b', x, b)),
        'heatmap': of(Heatmap('a', x, ['r', 'r', 's'], a)),
        'units': of(Units('a', x, a)),
        'radar': of(Radar('a', x, a)),
        'waterfall': of(Mark('waterfall', 'a', x, a)),
        'funnel': of(Funnel('a', x, [9, 7, 5])),
    }


class Categories(Figures):
    def test_as_they_are(self):
        """Naming the categories a chart has, in the order it has them,
        changes no byte."""
        for name, c in category_charts().items():
            with self.subTest(name):
                self.assertEqual(render(replace(c, categories=QUARTERS[:3])), render(c))

    def test_order(self):
        """Every mark is drawn over the categories of the list and no others,
        in its order, with the values its own."""
        for name, c in category_charts().items():
            if name in ('waterfall', 'funnel'):
                continue
            with self.subTest(name):
                def said(root):
                    return {(r['k'], r.get('ky')): v for r, v in zip(tips(root)['rows'], entries(root))}
                before, listed = said(drawn(c)), replace(c, categories=['Q3', 'Q4', 'Q1'])
                after = said(drawn(listed))
                want = ['Q3', 'Q1'] if name in ('line', 'area', 'dots') else ['Q3', 'Q4', 'Q1'] * (2 if name == 'heatmap' else 1)
                self.assertEqual([k for k, _ in after], want)
                for key, v in after.items():
                    if key[0] == 'Q4':
                        self.assertIn('–', v)
                    else:
                        self.assertEqual(v, before[key])
                self.assertNotIn('Q2', render(listed)[1])

    def test_errors(self):
        charts, num = category_charts(), line(1, 2)
        for name, c, cats, want in (
                ('twice', charts['bars'], ['Q1', 'Q1'], "categories lists 'Q1' more than once"),
                ('twice, units', charts['units'], ['Q1', 'Q1'], "categories lists 'Q1' more than once"),
                ('twice, heatmap', charts['heatmap'], ['Q1', 'Q1'], "categories lists 'Q1' more than once"),
                ('a string', charts['bars'], 'Q1', 'is a string, not a list'),
                ('not a string', charts['bars'], ['Q1', 2], 'categories[1] 2 is not a string'),
                ('numbers', num, QUARTERS, "categories needs categories for x, but mark 0 (line 'l')"),
                ('bins', of(Bins('b', [])), QUARTERS, "categories needs categories for x, but mark 0 (bins 'b')"),
                ('log', of(x_log=True), QUARTERS, 'categories cannot be combined with x_log'),
                ('a rule at a time', of(RuleX([T0])), QUARTERS, 'mark 0'),
                ('a shape', of(Shape()), QUARTERS, 'mark 0'),
                ('a waterfall without a step', charts['waterfall'], ['Q1', 'Q3'], "mark 0 (waterfall 'a'): categories leaves out 'Q2'"),
                ('a waterfall in another order', charts['waterfall'], ['Q1', 'Q3', 'Q2'], "categories lists 'Q3' before 'Q2'"),
                ('a waterfall with a step more', charts['waterfall'], QUARTERS, None),
                ('a funnel without a stage', charts['funnel'], ['Q1', 'Q3'], "mark 0 (funnel 'a'): categories leaves out 'Q2'"),
                ('a funnel with a stage more', charts['funnel'], ['Q1', 'Q0', 'Q2', 'Q3'], None),
                ('no name for a column', charts['heatmap'], ['Q1', ''], 'empty'),
                ('too few spokes', charts['radar'], ['Q1', 'Q2'], '2 spokes'),
                ("none of the bars'", charts['bars'], ['x'], None),
                ('no marks', of(), QUARTERS, None),
                ('no marks, horizontal', of(horizontal=True), QUARTERS, None),
                ('an empty heatmap', of(Heatmap('', [], [])), QUARTERS, None),
                ('empty units', of(Units('', [])), QUARTERS, None),
                ('an empty funnel', of(Funnel('', [])), QUARTERS, None),
                ('a pie', of(Pie('', QUARTERS, [1, 2, 3, 4])), ['x', 'x'], None),
                ('an empty list', num, [], None)):
            with self.subTest(name):
                c = replace(c, categories=cats)
                if want is None:
                    svg, table = render(c)
                    self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])
                    continue
                with self.assertRaises(ValueError) as e:
                    render(c)
                self.assertIn(want, str(e.exception))

    def test_domain(self):
        """A value whose category is not listed does not count toward the y
        domain, annotations follow the list, and a chart waiting for its
        first point draws the axis."""
        c = of(Mark('bar', 'a', QUARTERS, [1, 2, 900, 3]), RuleX(['Q3', 'Q4']), categories=['Q4', 'Q1', 'Q2'])
        root = drawn(c)
        self.assertEqual(root.get('data-hp-y'), 'linear 0 3')
        self.assertEqual(len(with_class(root, 'hp-rule-x')), 1)
        root = drawn(of(Mark('line', 'a', [], []), categories=QUARTERS))
        self.assertEqual((root.get('data-hp-x').split()[0], ticks(root, 'x')), ('band', QUARTERS))


class MinMargins(Figures):
    def test_margins(self):
        """The plot of every kind of chart keeps the margins asked for."""
        charts = {**category_charts(), 'pie': of(Pie('', QUARTERS, [1, 2, 3, 4])), 'gauge': of(Gauge('', 3, 0, 10)),
                  'treemap': of(Treemap('', QUARTERS, [1, 2, 3, 4])),
                  'time': of(Mark('line', 'a', minutes(3, 5), [1, 2, 3]), y_label='ms', x_label='Time'),
                  'equal': of(equal_scale=True, x_domain=(0, 10), y_domain=(0, 10))}
        for name, c in charts.items():
            self.assertEqual(render(replace(c, min_margins=Margins(0, 0, 0, 0))), render(c))
            for m in (Margins(40, 90, 70, 80), Margins(left=200), Margins(top=100), Margins(right=150), Margins(bottom=120),
                      Margins(500, 500, 500, 500), Margins(16383, 0, 0, 16383)):
                with self.subTest(name, margins=m):
                    svg, table = render(replace(c, min_margins=m))
                    self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])
                    root = ET.fromstring(svg)
                    (left, top, right, bottom), (w, h) = plot(root), map(float, root.get('viewBox').split()[2:])
                    self.assertTrue(0 <= left < right <= w and 0 <= top < bottom <= h, (left, top, right, bottom))
                    if m.left + m.right > w - 20 or m.top + m.bottom > h - 20:
                        continue  # no room for them
                    for got, least in zip((top, w - right, h - bottom, left), m):
                        self.assertGreaterEqual(got, least - 0.011)

    def test_halves(self):
        """The margins align sets put a round plot's centre on half a
        hundredth, which is written as Go writes it: up, in data-hp-plot
        and in the arcs alike."""
        for mark, box, d in (
                (Pie('p', ['a', 'b'], [1, 2], hole=0.6), '52.4 83 76.4 107', 'M64.4,91A4,4,0,0,1,67.86,97L66.47,96.2A2.4,2.4,0,0,0,64.4,92.6Z'),
                (Radar('r', ['a', 'b', 'c'], [1, 2, 3]), '52.4 83 76.4 107', 'M64.4,93L66.13,96L62.66,96Z'),
                (Gauge('g', 3, 0, 10), '52.4 89 76.39 101',
                 'M52.4,101A11.99,11.99,0,0,1,76.39,101L73.39,101A8.99,8.99,0,0,0,55.4,101Z')):
            svg, _ = render(of(mark, width=240, height=200, min_margins=Margins(83, 163.61, 93, 52.4)))
            self.assertIn(f' data-hp-plot="{box}"', svg)
            self.assertIn(f' d="{d}"', svg)

    def test_errors(self):
        for m in (Margins(top=-1), Margins(right=NAN), Margins(bottom=math.inf), Margins(left=16384)):
            with self.assertRaisesRegex(ValueError, r'^min_margins\.\w+ .* is out of range \(0 to 16383\)$'):
                render(of(min_margins=m))


if __name__ == '__main__':
    unittest.main()
