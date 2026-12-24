"""Tests of render_comparisons.py, the marks that compare the values of one
category: dumbbells, diverging bars, and lines with points and end labels
(slope charts), on their fixtures and on the tables of Go's own tests
(plot/dumbbell_test.go, diverging_test.go and endlabels_test.go).
"""

from __future__ import annotations

import math
import random
import re
import unittest
import xml.etree.ElementTree as ET
from datetime import timedelta

import render_comparisons
from render import DUMBBELL_RADIUS, Bullet, Chart, Mark, Rule, SpanX, SpanY, fnv1a, plan, render
from render_comparisons import EndLabel, end_text, spread_labels
from test_render import SVG, T0, failed_assertions, hpcheck, tips
from test_rows import ODD, Checks, box, description, drawn, plot, texts, with_class
from textwidth import width

NAN = math.nan
STATES = ['Ohio', 'Iowa', 'Utah', 'Texas', 'Maine']
QUESTIONS = ['Quick service', 'Friendly staff', 'Fair prices', 'Would return']
LEVELS = ['Strongly disagree', 'Disagree', 'Neutral', 'Agree', 'Strongly agree']


def dumbbells(names: str, *ys, cats=STATES, **kw) -> list[Mark]:
    return [Mark('dumbbell', n, cats[:len(y)], y, **kw) for n, y in zip(names.split(), ys, strict=True)]


def states(horizontal: bool) -> Chart:
    """Every state a category can be in: a rise, a fall, two equal values,
    no first value and no second."""
    return Chart('db', 'Share with a degree', dumbbells('2020 2025', [46, 58, 50, None, 40], [58, 47, 50, 55, NAN]),
                 width=480, height=280, animate=True, horizontal=horizontal, unit='%')


def levels(*ys, cats=QUESTIONS, names='abcdefghi') -> list[Mark]:
    """Diverging bars, the middle one of an odd count neutral."""
    n = len(ys)
    return [Mark('diverging', names[i], cats[:len(y)], y, neutral=n % 2 == 1 and i == n // 2) for i, y in enumerate(ys)]


def survey(horizontal: bool, neutral: bool = True) -> Chart:
    """Five levels, or four without the neutral one, over categories whose
    shares add up to 100, to less and to more, with a zero and a missing
    value."""
    ys = [[5, 2, 20, 8], [12, 6, 28, 0], [15, 20, 0, 12], [40, 42, 40, None], [28, 10, 32, 32]]
    keep = [i for i in range(5) if neutral or i != 2]
    return Chart('dv', 'Survey', levels(*(ys[i] for i in keep), names=[LEVELS[i] for i in keep]),
                 width=480, height=300, animate=True, horizontal=horizontal, unit='%')


def slope(name: str, a, b) -> Mark:
    return Mark('line', name, ['2020', '2025'], [a, b], points=True, end_labels=True)


def slopes() -> Chart:
    """A rise, two that collide on both sides, a fall, and lines without
    either end."""
    return Chart('sl', 'Share with a degree', [slope('Ohio', 46, 58), slope('Iowa', 58, 47), slope('Utah', 46.5, 57.5),
                                               slope('Texas', None, 52), slope('Maine', 41, None)],
                 width=420, height=300, animate=True)


def values(root: ET.Element) -> list[str]:
    return [' | '.join(v[2] for v in r['v']) for r in tips(root)['rows']]


def table_rows(c: Chart) -> list[str]:
    return [' | '.join(''.join(cell.itertext()) for cell in tr) for tr in ET.fromstring(render(c)[1]).iter('tr')]


def middle(el: ET.Element) -> tuple[float, float]:
    """The middle of a dot of any shape."""
    if el.tag == SVG + 'circle':
        return float(el.get('cx')), float(el.get('cy'))
    return tuple(float(v) for v in re.match(r'M([^,]+),([^H]+)', el.get('d')).groups())


def ends(root: ET.Element, anchor: str) -> list[str]:
    """The end labels of one side, from the top down."""
    side = [el for el in with_class(root, 'hp-end-label') if el.get('text-anchor') == anchor]
    return [el.text for el in sorted(side, key=lambda el: float(el.get('y')))]


def shape(root: ET.Element, *names: str) -> dict[str, str]:
    """What a morph finds of the elements with one of the classes: their
    tags and path commands, by id."""
    return {el.get('id'): el.tag + re.sub(r'-?[\d.]+', '0', el.get('d') or '') for n in names for el in with_class(root, n)}


class Legends(Checks):
    NAMES = [f'Series number {i}' for i in range(8)]

    def legend(self, c: Chart) -> list[tuple[str, str, str]]:
        """Each entry's label, its key's element and its key's classes, all
        inside the chart and above the plot."""
        svg, table = render(c)
        self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])
        root, out = ET.fromstring(svg), []
        for item in with_class(root, 'hp-legend-item'):
            key, label = item[-2], item[-1]
            self.assertLessEqual(float(label.get('x')) + width(label.text, 12), c.width)
            self.assertLess(float(label.get('y')), plot(root)[1])
            out.append((label.text, key.tag.removeprefix(SVG), key.get('class')))
        return out

    def test_wraps(self):
        """Eight names take the rows they need on a narrow chart, upright,
        turned and on a log axis, where one row would leave most of them
        outside it."""
        cats = ['a', 'b']
        dots = [Mark('dumbbell', n, cats, [i + 1, 9 - i]) for i, n in enumerate(self.NAMES)]
        bars = [Mark('diverging', n, cats, [i, i]) for i, n in enumerate(self.NAMES)]
        lines = [Mark('line', n, cats, [i + 1, 9 - i], points=True, end_labels=True) for i, n in enumerate(self.NAMES)]
        for marks, kw in ((dots, {}), (dots, {'horizontal': True}), (dots, {'horizontal': True, 'height': 0}), (dots, {'y_log': True}),
                          (bars, {}), (bars, {'horizontal': True, 'height': 0}), (lines, {})):
            with self.subTest(kind=marks[0].kind, **kw):
                c = Chart('w', 'W', marks, **{'width': 300, 'height': 260, **kw})
                self.assertEqual([name for name, _, _ in self.legend(c)], self.NAMES)
        rows = [float(drawn(Chart('w', 'W', dots, width=w, height=0, horizontal=True)).get('height')) for w in (1200, 300)]
        self.assertEqual(rows[1] - rows[0], 3 * 18)  # and an automatic height has room for them

    def test_keys(self):
        """The keys keep their shapes and classes, and a candle beside a
        line with end labels those of its encoding."""
        two = ['a', 'b']
        self.assertEqual(self.legend(Chart('k', 'K', dumbbells('p q', [1, 2], [3, 4], cats=two, css='mine'), width=300)),
                         [('p', 'circle', 'hp-key hp-s1 mine'), ('q', 'path', 'hp-key hp-s2 mine')])
        self.assertEqual(self.legend(Chart('k', 'K', levels([1], [2], [3]), width=300)),
                         [('a', 'rect', 'hp-key hp-s1'), ('b', 'rect', 'hp-key hp-s3 hp-neutral'), ('c', 'rect', 'hp-key hp-s2')])
        candle = Mark('candle', 'ACME', two, open=[5, 6], high=[9, 9], low=[1, 1], close=[6, 5])
        for on, kind in ((True, 'line'), (False, 'rect')):
            self.assertEqual(self.legend(Chart('k', 'K', [candle, Mark('line', 'MA', two, [5, 6], end_labels=on)], width=300)),
                             [('Up', 'rect', 'hp-key hp-s1 hp-up'), ('Down', 'rect', 'hp-key hp-s1 hp-down'), ('MA', kind, 'hp-key hp-s2')])

    def test_low(self):
        """A chart too low for its legend leaves it out, as Go's does, and one
        series has none."""
        lines = [Mark('line', n, ['a', 'b'], [1, 2], end_labels=True) for n in self.NAMES]
        self.assertEqual(self.legend(Chart('w', 'W', lines, width=200, height=90)), [])
        self.assertEqual(self.legend(Chart('w', 'W', lines[:1])), [])


class Dumbbells(Checks):
    def test_fixture(self):
        self.assertEqual(failed_assertions('dumbbell-band'), [])

    def test_errors(self):
        a, b = dumbbells('a b', [1, 2, 3], [1, 2, 3])
        bar, line, dot = (Mark(k, 'c', STATES[:3], [1, 2, 3]) for k in ('bar', 'line', 'dot'))
        level = Mark('diverging', 'd', STATES[:3], [1, 2, 3])
        nine = dumbbells(' '.join('123456789'), *[[1]] * 9)
        only = 'a dumbbell shares a chart only with other dumbbells and annotations'
        self.rejects((Chart('e', 'E', marks, **kw), want) for marks, kw, want in (
            ([a], {}, "mark 0 (dumbbell 'a'): a chart of dumbbells needs 2 or more"),
            (nine, {}, '9 series: at most 8'),
            ([a, Mark('dumbbell', 'b', STATES[:3], [1])], {}, "mark 1 (dumbbell 'b'): 3 x values but 1 y values"),
            ([Mark('dumbbell', n, ['p', 'p'], [1, 2]) for n in 'ab'], {}, "category 'p' appears more than once"),
            ([a, Mark('dumbbell', 'b', STATES[1:4], [1, 2, 3])], {}, "mark 1 (dumbbell 'b'): xs differ from mark 0's; dumbbells share"),
            ([a, Mark('dumbbell', 'b', STATES[2::-1], [1, 2, 3])], {}, "xs differ from mark 0's"),
            ([a, Mark('dumbbell', 'b', [], [])], {}, "xs differ from mark 0's"),
            ([Mark('dumbbell', n, [1, 2], [1, 2]) for n in 'ab'], {}, 'all marks in a chart use one kind of x'),
            ([a, Mark('dumbbell', 'b', STATES[:3], [1, 2, 3], symbol='star')], {}, "symbol 'star' is not a symbol"),
            ([a, Mark('dumbbell', 'b', STATES[:3], [1, 2, 3], symbols=['x'] * 3)], {}, 'symbols are for dots only'),
            ([a, Mark('dumbbell', 'b', STATES[:3], [1, 2, 3], css='hp-x')], {}, 'hp-x'),
            ([a, b, bar], {}, f"mark 2 (bar 'c') cannot share a chart with mark 0 (dumbbell 'a'): {only}"),
            ([dot, a, b], {}, f"mark 1 (dumbbell 'a') cannot share a chart with mark 0 (dot 'c'): {only}"),
            ([a, b, line], {}, only), ([a, b, level], {}, only),
            ([a, b, Bullet('t', STATES[:3], [1, 2, 3])], {}, 'a bullet shares a chart only with annotations'),
            ([a, b, Rule(1), SpanX(['Iowa'], ['Iowa']), SpanY(1, 2)], {}, None),
            ([Mark('dumbbell', None, [], []), Mark('dumbbell', 'b', [], [])], {}, None),
            (nine[:8], {}, None), ([a, b], {'y_log': True}, None), ([a, b], {'stack': True}, None),
        ))

    def test_reading(self):
        """The values and the change of every state are one text in the
        metadata, the native titles and the table, both ways up, on dots
        that a line joins."""
        want = ['46% | 58%; Change +12%', '58% | 47%; Change −11%', '50% | 50%; Change 0%', '– | 55%', '40% | –']
        for horizontal in (False, True):
            root = self.check(states(horizontal))
            self.assertEqual(values(root), want)
            self.assertEqual(table_rows(states(horizontal)), [
                'Category | 2020 | 2025 | Change', 'Ohio | 46% | 58% | +12%', 'Iowa | 58% | 47% | −11%', 'Utah | 50% | 50% | 0%',
                'Texas | – no data | 55% | – no data', 'Maine | 40% | – no data | – no data'])
            at = {el.get('id'): middle(el) for el in with_class(root, 'hp-dot')}
            titles = {el.get('id'): el[0].text for el in with_class(root, 'hp-dot')}
            self.assertEqual(titles, {f'db-d-{fnv1a(n)}-{fnv1a(cat)}': f'{n} · {cat}: {v}' for cat, row in zip(STATES, want)
                                      for n, v in zip(('2020', '2025'), row.split(' | ')) if v != '–'})
            (group,) = (g for g in with_class(root, 'hp-marks')[0] if g.get('aria-hidden'))
            self.assertEqual((group.get('pointer-events'), [el.get('id') for el in group]),
                             ('none', [f'db-l-{fnv1a(cat)}' for cat in ('Ohio', 'Iowa')]))
            for el, cat in zip(group, STATES):
                a, b = (at[f'db-d-{fnv1a(n)}-{fnv1a(cat)}'] for n in ('2020', '2025'))
                x0, y0, x1, y1 = box(el)
                self.assertEqual((x0, y0, x1, y1), (min(a[0], b[0]), min(a[1], b[1]), max(a[0], b[0]), max(a[1], b[1])))
            a, b = (at[f'db-d-{fnv1a(n)}-{fnv1a("Utah")}'] for n in ('2020', '2025'))
            self.assertEqual(math.dist(a, b), 2 * DUMBBELL_RADIUS + 2)  # equal, and both to be seen
            self.assertEqual([el.get('data-hp-symbol') for el in with_class(root, 'hp-key')], [None, 'diamond'])

    def test_shapes(self):
        for given, want in ((' ', 'circle diamond'), ('x ', 'x circle'), (' circle', 'diamond circle'),
                            ('circle circle', 'circle circle'), (' diamond  ', 'circle diamond square triangle'),
                            (' ' * 7, 'circle diamond square triangle triangle-down x circle diamond'),
                            ('square' + ' ' * 7, 'square circle diamond triangle triangle-down x circle diamond')):
            marks = [Mark('dumbbell', str(i), ['p'], [1], symbol=s) for i, s in enumerate(given.split(' '))]
            with self.subTest(given=given):
                self.assertEqual(' '.join(s.mark.symbol for s in plan(Chart('s', 'S', marks)).series), want)

    def test_spread(self):
        """Dots that would hide one another stand side by side, in mark
        order, about the middle of their band and inside it."""
        for ys, want in (([10, 50, 90], [0, 0, 0]), ([50, 50, 90], [-6, 6, 0]), ([90, 50.5, 50], [0, -6, 6]),
                         ([50, 51, 52], [-12, 0, 12]), ([50, None, 90], [0, 0, 0]), ([50, None, 50], [-6, 0, 6])):
            for horizontal in (False, True):
                marks = [Mark('dumbbell', str(i), ['a', 'b'], [y, i * 30]) for i, y in enumerate(ys)]
                c = Chart('s', 'S', marks, width=320, height=240, y_domain=(0, 100), horizontal=horizontal)
                aside = render_comparisons.spread(p := plan(c))
                with self.subTest(ys=ys, horizontal=horizontal):
                    self.assertEqual([aside.get((s.key, 'a'), 0) for s in p.series], want)
                    self.check(c)
        crowd = Chart('s', 'S', [Mark('dumbbell', str(i), [str(j) for j in range(20)], [5] * 20) for i in range(8)], width=300)
        p = plan(crowd)
        self.assertTrue(all(abs(v) < p.x.bw / 2 for v in render_comparisons.spread(p).values()))

    def test_change(self):
        def two(a, b, **kw):
            return Chart('c', 'C', dumbbells('p q', [a], [b]), **kw)
        for c, want in ((two(0.1, 0.3), '0.1 | 0.3; Change +0.2'),
                        (two(-5, -7.5, unit=' °C'), '−5 °C | −7.5 °C; Change −2.5 °C'),
                        (two(1.234, 1.25, decimals=1), '1.2 | 1.2; Change +0'),
                        (two(-9e299, 9e299), None), (two(-1.5e308, 1.5e308), '– | –'), (two(-1, 5, y_log=True), '– | 5')):
            got = values(self.check(c))[0]
            if want is None:
                self.assertNotIn('Change', got)  # beyond what a value can be
            else:
                self.assertEqual(got, want)
        self.assertEqual(values(drawn(Chart('c', 'C', dumbbells('p q r', [1], [3], [4])))), ['1 | 3 | 4'])

    def test_description(self):
        both = 'Dumbbell chart comparing a and b'
        for marks, kw, want in (
            (states(False).marks, {'unit': '%'}, 'Dumbbell chart comparing 2020 and 2025 across 5 categories from Ohio to '
             'Maine: 2025 is higher in 1, lower in 1, equal in 1. 2 categories lack a value. Y axis 40 to 60%.'),
            (dumbbells('a b', [1, 2], [2, 3]), {'horizontal': True, 'x_label': 'State', 'y_label': 'Share'},
             'Horizontal dumbbell chart comparing a and b across 2 categories (State) from Ohio to Iowa: b is higher in 2. '
             'Values (Share) 1 to 3.'),
            (dumbbells('a b c', [1, 2], [2, None], [2, 3]), {}, 'Dumbbell chart comparing 3 series (a, b, c) across 2 '
             'categories from Ohio to Iowa. 1 category lacks a value. Y axis 1 to 3.'),
            (dumbbells('a b', [1], [1]), {}, f'{both} across 1 category, Ohio: b is equal in 1. Y axis 0 to 2.'),
            (dumbbells('a b', [None, None], [None, None]), {}, f'{both} across 2 categories from Ohio to Iowa. No data.'),
            (dumbbells('a b', [], []), {}, f'{both}. No data.'),
            (dumbbells('a b', [-1, 10], [1, 100]), {'y_log': True}, f'{both} across 2 categories from Ohio to Iowa: b is '
             'higher in 1. 1 category lacks a value. Y axis 1 to 100, log scale. 1 value at or below zero is not shown.'),
            ([*dumbbells('a b', [1, 2], [2, 3]), Rule(2, 'Goal')], {'horizontal': True}, 'Horizontal dumbbell chart comparing '
             'a and b across 2 categories from Ohio to Iowa: b is higher in 2. Values 1 to 3. Reference line Goal at 2.'),
        ):
            root = self.check(Chart('d', 'D', marks, **kw))
            self.assertEqual(description(root), want)
            self.assertEqual(len(with_class(root, 'hp-empty')), int('No data' in want))

    def test_updates(self):
        """A swap finds the same ids and path commands whatever the values,
        so that dots and lines move by a transition; only a tie has no
        line."""
        for horizontal in (False, True):
            rise, fall, tie = (shape(drawn(Chart('u', 'U', dumbbells('a b', *ys), horizontal=horizontal, animate=True)),
                                     'hp-dot', 'hp-link')
                               for ys in (([1, 2, 3], [4, 5, 6]), ([400, 500, 600], [-1, 0, 1]), ([1, 2, 3], [4, 2, 6])))
            self.assertEqual(rise, fall)
            self.assertEqual((len(rise), len(tie)), (9, 8))

    def test_height(self):
        """An automatic height counts on a row for the dots' shapes, which
        a horizontal chart's clip shows whole at the plot's edge."""
        c = Chart('h', 'H', dumbbells('a b', [1] * 5, [2] * 5), horizontal=True, height=0, y_domain=(1, 2))
        root = self.check(c)
        left, top, right, bottom = plot(root)
        clip = next(root.iter(SVG + 'rect'))
        self.assertGreaterEqual((bottom - top) / 5, 24)
        self.assertGreater(left - float(clip.get('x')), 5 * 1.25 + 1)

    def test_odd(self):
        for horizontal in (False, True):
            c = Chart('o', '<O>', [Mark('dumbbell', n, ODD, [3, -2, None, 5, 0, 1e300], css='mine') for n in ('<n>', '', None)],
                      unit=' <k>', horizontal=horizontal, height=0 if horizontal else 200, x_label='<X>', stack=True)
            self.check(c)


class DivergingBars(Checks):
    def test_fixture(self):
        self.assertEqual(failed_assertions('diverging-band'), [])

    def test_errors(self):
        a, b, c = levels([1, 2], [1, 2], [1, 2])
        plain = [Mark('diverging', n, QUESTIONS[:2], [1, 2]) for n in 'abcd']
        neutral = Mark('diverging', 'n', QUESTIONS[:2], [1, 2], neutral=True)
        nine = levels(*[[1]] * 9)
        only = 'a diverging bar shares a chart only with other diverging bars and annotations'
        self.rejects((Chart('e', 'E', marks, **kw), want) for marks, kw, want in (
            ([a], {}, "mark 0 (diverging 'a'): a chart of diverging bars needs 2 or more"),
            ([neutral], {}, 'needs 2 or more'), (nine, {}, '9 series: at most 8'),
            (plain[:3], {}, "mark 1 (diverging 'b'): 3 diverging bars without a neutral middle; an odd count needs one"),
            ([plain[0], neutral], {}, "mark 1 (diverging 'n'): neutral is set, but 2 diverging bars have no middle one"),
            ([neutral, *plain[:2]], {}, "mark 0 (diverging 'n'): neutral is set on a mark that is not the middle one"),
            ([a, Mark('diverging', 'b', QUESTIONS[1:3], [1, 2])], {}, "xs differ from mark 0's; diverging bars share"),
            ([a, c], {'y_log': True}, "mark 0 (diverging 'a'): diverging bars need a linear y axis"),
            ([a, c, Mark('bar', 'x', QUESTIONS[:2], [1, 2])], {}, f"mark 2 (bar 'x') cannot share a chart with mark 0 "
             f"(diverging 'a'): {only}"),
            ([Mark('bar', 'x', ['p'], [1], neutral=True)], {}, 'neutral is for diverging bars only'),
            ([a, b, c, Rule(1), SpanY(-1, 1)], {}, None), (plain, {'stack': True}, None),
            ([Mark('diverging', n, [], []) for n in 'ab'], {}, None),
        ))

    def test_slots(self):
        """The neutral level takes the last slot, so that those beside it,
        which touch where it is 0, have neighbouring ones."""
        for n, want in ((2, [1, 2]), (3, [1, 3, 2]), (5, [1, 2, 5, 3, 4]), (7, [1, 2, 3, 7, 4, 5, 6]), (8, [*range(1, 9)])):
            self.assertEqual([s.slot for s in plan(Chart('s', 'S', levels(*[[1]] * n))).series], want)

    def test_stacks(self):
        """Every level lies outward from the neutral one, unscaled, and a
        value that is missing, below 0 or too large for its stack in none."""
        n = (None, None)
        for c, want in ((survey(False), [
            [(-19.5, -24.5), (-16, -18), (-28, -48), (-6, -14)], [(-7.5, -19.5), (-10, -16), (0, -28), (-6, -6)],
            [(-7.5, 7.5), (-10, 10), (0, 0), (-6, 6)], [(7.5, 47.5), (10, 52), (0, 40), n],
            [(47.5, 75.5), (52, 62), (40, 72), (6, 38)]]), (survey(True, False), [
                [(-12, -17), (-6, -8), (-28, -48), (0, -8)], [(0, -12), (0, -6), (0, -28), (0, 0)],
                [(0, 40), (0, 42), (0, 40), n], [(40, 68), (42, 52), (40, 72), (0, 32)]]),
            (Chart('o', 'O', levels([math.inf, 9e299], [-1, 9e299], [None, 0], [3, 0], [0, 2])),
             [[n, n], [n, (0, -9e299)], [n, (0, 0)], [(0, 3), (0, 0)], [(3, 3), (0, 2)]])):
            self.assertEqual([[(pt.lo, pt.hi) for pt in s.points] for s in plan(c).series], want)
            self.assertNotIn('−0', render(c)[0])

    def test_reading(self):
        want = ['5% | 12% | 15% | 40% | 28%', '2% | 6% | 20% | 42% | 10%', '20% | 28% | 0% | 40% | 32%', '8% | 0% | 12% | – | 32%']
        for horizontal in (False, True):
            root = self.check(survey(horizontal))
            self.assertEqual(values(root), want)
            self.assertEqual(table_rows(survey(horizontal)), [
                f'Category | {" | ".join(LEVELS)}', *(f'{q} | {v.replace("–", "– no data")}' for q, v in zip(QUESTIONS, want))])
            self.assertEqual([v[0] for v in tips(root)['rows'][0]['v']], [1, 2, 5, 3, 4])
            self.assertEqual([el.get('class') for el in with_class(root, 'hp-neutral')],
                             ['hp-key hp-s5 hp-neutral', 'hp-series hp-s5 hp-neutral'])
            self.assertEqual({el.get('id'): el[0].text for el in with_class(root, 'hp-bar')}, {
                f'dv-b-{fnv1a(n)}-{fnv1a(q)}': f'{n} · {q}: {v}' for q, row in zip(QUESTIONS, want)
                for n, v in zip(LEVELS, row.split(' | ')) if v != '–'})
            ticks = [el.text for el in with_class(with_class(root, f'hp-axis-{"x" if horizontal else "y"}')[0], 'hp-tick')]
            self.assertEqual(ticks, ['100', '50', '0', '50', '100'])
            self.assertEqual(root.get('data-hp-y'), None if horizontal else 'linear -100 100')

    def test_domain(self):
        def two(a, b, *more, **kw):
            return Chart('d', 'D', [*levels([a], [b]), *more], **kw)
        for c, want in ((two(30, 50), 'linear -50 50'), (two(0, 50), 'linear -50 50'), (two(18, None), 'linear -20 20'),
                        (two(0, 0), 'linear -1 1'), (two(None, None), 'linear -1 1'), (two(3, 5, Rule(-9)), 'linear -10 10'),
                        (two(3, 5, SpanY(-60, 0)), 'linear -100 100'), (two(30, 50, y_domain=(-20, 100)), 'linear -20 100')):
            self.assertEqual(self.check(c).get('data-hp-y'), want)

    def test_geometry(self):
        """The segments of one side follow one another outward, 2 px apart,
        the neutral one lies evenly over the center line, which the axis
        line marks and no gridline doubles."""
        for horizontal in (False, True):
            root, i = self.check(survey(horizontal)), 0 if horizontal else 1
            left, top, right, bottom = plot(root)
            zero, unit = ((left + right) / 2, (right - left) / 200) if horizontal else ((top + bottom) / 2, (bottom - top) / 200)
            bars = {el.get('id'): sorted((box(el)[i] - zero, box(el)[i + 2] - zero)) for el in with_class(root, 'hp-bar')}
            for name, lo, hi, gap in (('Strongly disagree', -24.5, -19.5, (0, -2)), ('Disagree', -19.5, -7.5, (0, -2)),
                                      ('Neutral', -7.5, 7.5, (0, 0)), ('Agree', 7.5, 47.5, (2, 0)),
                                      ('Strongly agree', 47.5, 75.5, (2, 0))):
                got = bars[f'dv-b-{fnv1a(name)}-{fnv1a("Quick service")}']
                want = [lo * unit + gap[0], hi * unit + gap[1]]
                if not horizontal:
                    want = [-v for v in reversed(want)]
                for a, b in zip(got, want):
                    self.assertAlmostEqual(a, b, delta=0.02)
            line = with_class(root, 'hp-baseline')[0]
            at = float(line.get('x1' if horizontal else 'y1'))
            self.assertLessEqual(abs(at - zero), 1)
            self.assertTrue(all(abs(float(g.get('x1' if horizontal else 'y1')) - at) > 5 for g in with_class(root, 'hp-grid')[0]))

    def test_description(self):
        two = levels([40], [50], names=['No', 'Yes'])
        five = 'iverging bar chart of 5 levels from Strongly disagree to Strongly agree, Neutral centered, for 4 categories from ' \
               'Quick service to Would return. 1 value missing. Values '
        for marks, kw, want in (
            (survey(False).marks, {'unit': '%'}, f'D{five}up to 100% on either side of the center line.'),
            ([*survey(True).marks, Rule(-20, 'Alarm'), Rule(0), SpanY(-30, 20, 'Even'), SpanY(0, 100)],
             {'unit': '%', 'horizontal': True}, f'Horizontal d{five}up to 100% on either side of the center line. Reference line '
             'Alarm at 20% left of the center line. Reference line at the center line. Shaded on the value axis: Even from 30% '
             'left of the center line to 20% right of the center line; from the center line to 100% right of the center line.'),
            ([*two, SpanY(-30, -10)], {'unit': '%'}, 'Diverging bar chart of 2 levels from No to Yes for 1 category, Quick '
             'service. Values up to 50% on either side of the center line. Shaded on the y axis: from 30% below the center line '
             'to 10% below the center line.'),
            (two, {'unit': '%', 'y_label': 'Share', 'x_label': 'Question'}, 'Diverging bar chart of 2 levels from No to Yes for '
             '1 category (Question), Quick service. Values (Share) up to 50% on either side of the center line.'),
            (survey(True).marks, {'unit': '%', 'horizontal': True, 'y_domain': (-20, 100)},
             f'Horizontal d{five}from 20% left of the center line to 100% right of the center line.'),
            ([Mark('diverging', n, [], []) for n in ('No', 'Yes')], {}, 'Diverging bar chart of 2 levels from No to Yes. No data.'),
            (levels([None, -1], [None, None], names=['No', 'Yes']), {}, 'Diverging bar chart of 2 levels from No to Yes for 2 '
             'categories from Quick service to Friendly staff. No data.'),
        ):
            root = self.check(Chart('d', 'D', marks, **kw))
            self.assertEqual(description(root), want)
            self.assertEqual(len(with_class(root, 'hp-empty')), int('No data' in want))

    def test_updates(self):
        for horizontal in (False, True):
            a, b = (shape(drawn(Chart('u', 'U', levels(*([k + i, 2 * k, 3 * k] for i in range(5))), horizontal=horizontal)), 'hp-bar')
                    for k in (1, 5000))
            self.assertEqual(a, b)
            self.assertEqual(len(a), 15)

    def test_row(self):
        """A row of an automatic height holds one bar, whatever the levels."""
        heights = {drawn(Chart('r', 'R', levels(*[[1, 2, 3]] * n), horizontal=True, height=0)).get('height') for n in (2, 5, 8)}
        self.assertEqual(len(heights), 1)

    def test_odd(self):
        for horizontal in (False, True):
            marks = [Mark('diverging', n, ODD, [3, -2, None, 5, 0, 1e299], css='mine', neutral=n == '') for n in ('<n>', '', None)]
            self.check(Chart('o', '<O>', marks, unit=' <k>', horizontal=horizontal, height=0 if horizontal else 200, stack=True))


class Slopes(Checks):
    def draw(self, c: Chart) -> ET.Element:
        """The spec's universal checks on one chart of lines."""
        svg, table = render(c)
        self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])
        self.assertEqual(render(c), (svg, table))
        return ET.fromstring(svg)

    def test_fixture(self):
        self.assertEqual(failed_assertions('slope-band'), [])

    def test_slope(self):
        """A slope chart whole: its labels, which name the series and their
        values in the order of their points, the lines back to those that
        moved, its rows and its description."""
        root = self.draw(slopes())
        self.assertEqual(tips(root)['mode'], 'x')
        self.assertEqual(values(root), ['46 | 58 | 46.5 | – | 41', '58 | 47 | 57.5 | 52 | –'])
        self.assertEqual(ends(root, 'end'), ['Iowa 58', 'Utah 46.5', 'Ohio 46', 'Maine 41'])
        self.assertEqual(ends(root, 'start'), ['58 Ohio', '57.5 Utah', '52 Texas', '47 Iowa'])
        self.assertEqual(description(root), 'Slope chart of 5 series from 2020 to 2025: 2 rose, 1 fell. 2 lack a value. '
                                            'Y axis 40 to 60.')
        p = plan(slopes())
        for side in (True, False):
            at = sorted(e.y for e in p.ends if e.left == side)
            self.assertEqual(len({e.x() for e in p.ends if e.left == side}), 1)
            self.assertTrue(all(b - a >= 14 - 1e-9 for a, b in zip(at, at[1:])))
        moved = [e for e in p.ends if e.moved]
        self.assertEqual(len(with_class(root, 'hp-leader')), len(moved))
        self.assertGreater(len(moved), 0)
        for el, e in zip(with_class(root, 'hp-leader'), moved):
            x0, y0, x1, y1 = (float(v) for v in re.findall(r'-?[\d.]+', el.get('d')))
            for got, want in ((y0, e.from_y), (y1, e.y), (abs(x0 - e.pt.px), 6), (abs(x1 - e.x()), 3)):
                self.assertAlmostEqual(got, want, delta=0.02)
        self.assertEqual(with_class(root, 'hp-end'), [])
        self.assertEqual([el[0].text for el in with_class(root, 'hp-dot')][:2], ['Ohio · 2020: 46', 'Ohio · 2025: 58'])

    def test_points(self):
        """A line with points has a dot on every one, on any axis, and no
        end dot; without them a line with end labels keeps its end dot."""
        for xs in ([T0, T0 + timedelta(hours=1), T0 + timedelta(hours=2)], [1, 2, 3], ['a', 'b', 'c']):
            for points in (False, True):
                root = self.draw(Chart('p', 'P', [Mark('line', 'l', xs, [1, None, 3], points=points)]))
                self.assertEqual((len(with_class(root, 'hp-dot')), len(with_class(root, 'hp-end'))), (2, 0) if points else (0, 1))
        root = self.draw(Chart('p', 'P', [Mark('line', 'l', ['a', 'b'], [1, 3], end_labels=True)]))
        self.assertEqual((ends(root, 'end'), ends(root, 'start'), len(with_class(root, 'hp-end'))), (['l 1'], ['3 l'], 1))

    def test_errors(self):
        self.rejects((Chart('e', 'E', [m]), want) for m, want in (
            (Mark('line', 'l', [1, 2], [1, 2], end_labels=True), "mark 0 (line 'l'): end_labels needs categories for x"),
            (Mark('line', 'l', [T0], [1], end_labels=True), 'end_labels needs categories for x'),
            (Mark('bar', 'b', ['p'], [1], end_labels=True), 'points and end_labels are for lines only'),
            (Mark('dot', 'd', ['p'], [1], points=True), 'points and end_labels are for lines only'),
            (Mark('line', 'l', [], [], end_labels=True), None),
        ))

    def test_categories(self):
        """More columns than two, and other marks beside the lines: a line
        chart, with labels at the first and the last category each line has
        a value in, along the axis."""
        cats = ['a', 'b', 'c', 'd']
        root = self.draw(Chart('m', 'M', [
            Mark('line', 'p', cats, [None, 2, 3, 4], end_labels=True), Mark('line', 'q', ['d', 'b', 'a'], [8, 9, 7], end_labels=True),
            Mark('line', 'r', cats, [1] * 4), Mark('dot', 's', cats, [5] * 4, labels=['w', 'x', 'y', 'z'])]))
        self.assertEqual((ends(root, 'end'), ends(root, 'start')), (['q 7', 'p 2'], ['8 q', '4 p']))
        self.assertTrue(description(root).startswith('Line chart of p, q, r, s.'))

    def test_one_point(self):
        """A line with one value has one label, where the value stands."""
        one = 'Slope chart of a from 2020 to 2025'
        for marks, left, right, want in (
            ([slope('a', 3, None)], ['a 3'], [], f'{one}. 1 lacks a value. Y axis 2 to 4.'),
            ([slope('a', None, 3)], [], ['3 a'], f'{one}. 1 lacks a value. Y axis 2 to 4.'),
            ([slope('a', 3, 3)], ['a 3'], ['3 a'], f'{one}: 1 stayed the same. Y axis 2 to 4.'),
            ([slope('a', None, None), slope('b', None, None)], [], [], 'Slope chart of 2 series from 2020 to 2025. No data.'),
            ([Mark('line', 'a', ['2025'], [3], points=True, end_labels=True)], [], ['3 a'],
             'Line chart of a. 1 categories from 2025 to 2025. Y axis 2 to 4.'),
        ):
            root = self.draw(Chart('o', 'O', marks))
            self.assertEqual((ends(root, 'end'), ends(root, 'start'), description(root)), (left, right, want))
            self.assertEqual(texts(root, 'hp-empty'), ['No data'] * ('No data' in want))

    def test_room(self):
        """The labels lie inside the plot, whatever the names and widths; a
        name is cut, a value is not; and the lines keep a third of the
        plot."""
        for w in (200, 320, 480, 900):
            for name in ('a', 'Ohio', 'Commonwealth of Massachusetts and the Islands'):
                for n in (2, 5, 12):
                    cats, ys = [str(2000 + i) for i in range(n)], [100 + i for i in range(n)]
                    p = plan(Chart('r', 'R', [Mark('line', name, cats, ys, points=True, end_labels=True),
                                              Mark('line', 'Iowa', cats, [100 + 3 * i for i in range(n)], end_labels=True)],
                                   width=w, height=240))
                    self.assertEqual(len(p.ends), 4)
                    self.assertGreater(p.x.centre(n - 1) - p.x.centre(0), (p.right - p.left) / 3 / n * (n - 1) - 0.01)
                    for e in p.ends:
                        far = e.x() + (-1 if e.left else 1) * width(e.text, 12)
                        self.assertTrue(p.left - 0.01 <= min(far, e.x()) and max(far, e.x()) <= p.right + 0.01, (w, name, e))
                        self.assertIn(p.fmt(e.pt.v), e.text)
        plain = plan(Chart('r', 'R', [Mark('line', 'a', ['p', 'q'], [1, 2], points=True)]))
        self.assertEqual((plain.ends, plain.x.left, plain.x.right), ([], plain.left, plain.right))

    def test_spread_labels(self):
        """In order, inside the plot, a gap apart while there is room, and
        none moved that need not."""
        rnd = random.Random(1)
        for _ in range(300):
            at = [10 + rnd.randrange(9) * 25.0 for _ in range(rnd.randrange(20))]
            labels = [EndLabel(None, '', True, y, y) for y in at]
            spread_labels(labels, 10, 210, 14)
            want = min(14, 200 / max(len(at) - 1, 1))
            order = sorted(range(len(at)), key=lambda i: at[i])  # level points in the order of the marks
            ys = [labels[i].y for i in order]
            self.assertTrue(all(10 - 1e-6 <= y <= 210 + 1e-6 for y in ys))
            self.assertTrue(all(b - a >= want - 1e-6 for a, b in zip(ys, ys[1:])))
            if len(set(at)) == len(at):
                self.assertFalse(any(e.moved for e in labels))

    def test_options(self):
        base = [slope('Ohio', 10, 1000), slope('Iowa', 100, 20)]
        for marks, kw, want in (
            (base, {}, 'Iowa 100, Ohio 10, 1000 Ohio, 20 Iowa'),
            (base, {'unit': ' K'}, 'Iowa 100 K, Ohio 10 K, 1000 K Ohio, 20 K Iowa'),
            (base, {'y_log': True}, 'Iowa 100, Ohio 10, 1000 Ohio, 20 Iowa'),
            (base, {'y_domain': (0, 100)}, 'Iowa 100, Ohio 10, 20 Iowa'),  # one point is not in the domain
            ([slope('Ohio', -1, 1000), base[1]], {'y_log': True}, 'Iowa 100, 1000 Ohio, 20 Iowa'),
        ):
            root = self.draw(Chart('o', 'O', marks, **kw))
            self.assertEqual(', '.join(ends(root, 'end') + ends(root, 'start')), want)

    def test_updates(self):
        """A morph finds the labels in the order of the marks, whichever way
        their values stand, and every line back to a point after them."""
        def names(*marks: Mark) -> tuple[list[str], int]:
            group = with_class(self.draw(Chart('u', 'U', list(marks), animate=True)), 'hp-labels')[0]
            kinds = [el.get('class').split()[-1] for el in group]
            self.assertEqual(kinds, sorted(kinds))  # hp-end-label, then hp-leader
            return [re.sub(r'[\d .]+', '', el.text) for el in with_class(group, 'hp-end-label')], kinds.count('hp-leader')
        a, b = names(slope('a', 1, 9), slope('b', 9, 1)), names(slope('a', 9, 1), slope('b', 9, 1))
        self.assertEqual((a[0], b[0]), (['a', 'b', 'a', 'b'],) * 2)
        self.assertGreater(b[1], 0)

    def test_end_text(self):
        """What a label gives up first."""
        for name, value, room, left, right in (
            ('Ohio', '58%', 200, 'Ohio 58%', '58% Ohio'), ('Massachusetts', '58%', 76, 'Mass… 58%', '58% Mass…'),
            ('Massachusetts', '58%', 26, '58%', '58%'), ('Massachusetts', '58%', 44, '58%', '58%'),  # no three letters fit
            ('', '58%', 200, '58%', '58%')):
            self.assertEqual((end_text(name, value, True, room), end_text(name, value, False, room)), (left, right))


if __name__ == '__main__':
    unittest.main()
