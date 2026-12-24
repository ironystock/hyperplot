"""Tests of render_radar.py, the radars: the fixture and the tables of Go's
own tests (plot/radar_test.go).
"""

from __future__ import annotations

import math
import os
import random
import re
import unittest
import xml.etree.ElementTree as ET

from render import Chart, Funnel, Mark, Pie, Radar, Rule
from render_fixtures import FIXTURES, chart_from_input
from render_radar import MAX_SPOKES, MIN_NAMED, MIN_SPOKES, nice, tick_texts, ticks
from test_render import failed_assertions, rendered, tips
from test_rows import ODD, Checks, description, drawn, plot, texts, with_class
from textwidth import width

INF, NAN = math.inf, math.nan
ASPECTS = ['Speed', 'Power', 'Range', 'Handling', 'Comfort', 'Price']


def chart(*ys, **kw) -> Chart:
    """The ys over the first aspects, as series named A, B and so on."""
    return Chart('r', 'Cars', [Radar(chr(65 + i), ASPECTS[:len(y)], y) for i, y in enumerate(ys)],
                 **{'width': 480, 'height': 360, **kw})


def numbered(n: int) -> list[str]:
    return [str(i + 1) for i in range(n)]


def titles(root: ET.Element, name: str) -> list[str]:
    return [el[0].text for el in with_class(root, name)]


def charts() -> dict[str, Chart]:
    """Radars with no data yet and with all of it missing, with odd names and
    text, over a domain below zero, and too small for their labels."""
    vals = [3, -2, None, 5, 0, 1e300]
    return {
        'none': Chart('r', 'R', [Radar(None, [], []), Radar('b', [], [], fill=True)]),
        'missing': chart([None, NAN, -1], y_domain=(0, 1)),
        'odd': Chart('r', '<R>', [Radar('<n>', ODD, vals, fill=True, css='mine', slot=8), Radar('', ODD[::-1], vals), Radar('', ODD, [1] * 6)],
                     unit=' <k>', animate=True, x_label='<Aspect>', y_label='Unused', stack=True, x_no_line=True),
        'below zero': chart([-3, -7, 4, -12], y_domain=(-10, -2)),
        'tiny': chart([1, 2, 3], [3, 2, 1], width=50, height=50),
        'twelve': Chart('r', 'R', [Radar(str(i), numbered(12), [i * j for j in range(12)]) for i in range(5)], width=200),
    }


class Radars(Checks):
    def test_fixture(self):
        """Every server assertion, and the reference's own bytes."""
        self.assertEqual(failed_assertions('radar-el'), [])
        for f, got in zip(('chart.svg', 'table.html'), rendered('radar-el')['chart'], strict=True):
            with open(os.path.join(FIXTURES, 'radar-el', f), encoding='utf-8') as file:
                self.assertEqual(got, file.read().rstrip('\n'))

    def test_charts(self):
        for name, c in charts().items():
            with self.subTest(chart=name):
                self.check(c)

    def test_reader(self):
        """The fixtures' keys, and an error for any other."""
        m = {'type': 'radar', 'name': 'n', 'x': {'categories': ['a']}, 'y': [None], 'fill': True}
        self.assertEqual(chart_from_input({'id': 'f', 'marks': [m]}).marks, [Radar('n', ['a'], [None], fill=True)])
        for bad in ({**m, 'class': 'k'}, {**m, 'x': {'floats': [1]}}, {**m, 'per': 1}):
            with self.assertRaises(ValueError):
                chart_from_input({'id': 'f', 'marks': [bad]})

    def test_errors(self):
        """Go's TestRadarValidation."""
        abc = ['a', 'b', 'c']

        def with_(**kw) -> Chart:
            return Chart('r', 'R', [Radar(**{'name': 'n', 'xs': abc, 'ys': [1, 2, 3], **kw})])

        def many(*marks, **kw) -> Chart:
            return Chart('r', 'R', list(marks), **kw)

        def over(n: int) -> Chart:
            return with_(xs=numbered(n), ys=[1] * n)
        m, line, pre = with_().marks[0], Mark('line', 'l', [1], [1]), "mark 0 (radar 'n'): "
        only = ': a radar shares one only with other radars'
        self.rejects([
            (with_(), None), (over(12), None), (many(Radar(None, [])), None), (many(Radar('a', []), Radar('b', [])), None),
            (over(1), 'the chart has 1 spoke; a radar needs 3 to 12'), (over(2), 'the chart has 2 spokes; a radar needs 3 to 12'),
            (over(13), 'the chart has 13 spokes; a radar needs 3 to 12'),
            (many(Radar('a', abc[:2], [1, 1]), Radar('b', abc[1:], [1, 1])), None),
            (many(*(Radar(str(i), abc, [1, 2, 3]) for i in range(6))),
             "mark 5 (radar '5'): 6 radars; at most 5 outlines can be told apart, so use small multiples"),
            (with_(ys=[1]), pre + '3 x values but 1 y values'), (with_(slot=9), pre + 'slot 9 is outside 1 to 8 (0 picks one)'),
            (with_(slot=-1), pre + 'slot -1 is outside 1 to 8 (0 picks one)'),
            (many(Radar('a', abc, [1, 2, 3], slot=2), Radar('b', [], slot=2)),
             "mark 0 (radar 'a') and mark 1 (radar 'b') are both pinned to slot 2"),
            (with_(xs=['a', 'b', 'a']), pre + "category 'a' appears more than once"),
            (with_(xs=['a\ud800', 'a\ud801', 'b']), 'appears more than once'), (with_(css='hp-x'), 'reserved'),
            (many(m, line), "mark 1 (line 'l') cannot share a chart with mark 0 (radar 'n')" + only),
            (many(line, m), "mark 1 (radar 'n') cannot share a chart with mark 0 (line 'l')" + only),
            (many(m, Rule(1)), "mark 1 (rule) cannot share a chart with mark 0 (radar 'n')" + only),
            (many(m, Pie('p', [], [])), "mark 1 (pie 'p') cannot share a chart with mark 0 (radar 'n')" + only),
            (many(Funnel('f', [], []), m), "mark 1 (radar 'n') cannot share a chart with mark 0 (funnel 'f'): a funnel is drawn alone"),
            (many(m, horizontal=True), pre + 'a horizontal chart cannot draw a radar'),
            (many(m, y_log=True), pre + 'a radar needs a linear y axis; a log axis has no zero for the centre'),
            (many(m, x_log=True), None), (many(m, width=50, height=50), None), (many(m, width=49), 'too small to draw a radar'),
            (many(m, y_domain=(2, 1)), 'y0 must be below y1'), (many(m, y_domain=(0, INF)), 'y0 must be below y1'),
        ])

    def test_rows(self):
        """Go's TestRadarReadings: what the wedges, the dots and the
        description say of missing, clamped, equal and zero values."""
        one, spokes = 'Radar chart of A, over ', ' spokes: Speed, Power, Range'
        for name, c, rows, dots, desc in (
            ('two series', chart([80, 55, 72], [65, 70, 88]),
             ['Speed: A 80, B 65', 'Power: A 55, B 70', 'Range: A 72, B 88'],
             ['A · Speed: 80', 'A · Power: 55', 'A · Range: 72', 'B · Speed: 65', 'B · Power: 70', 'B · Range: 88'],
             f'Radar chart with 2 series: A, B, over 3{spokes}. Values 55 to 88, on one scale from 0 to 100 for every spoke.'),
            ('missing', chart([8, NAN, -1, 2, INF, 1e301]),
             ['Speed: A 8', 'Power: A no data', 'Range: A no data', 'Handling: A 2', 'Comfort: A no data', 'Price: A no data'],
             ['A · Speed: 8', 'A · Handling: 2'],
             f'{one}6{spokes}, Handling, Comfort, Price. Values 2 to 8, on one scale from 0 to 8 for every spoke. 4 values missing.'),
            ('a fixed domain', chart([120, 10, 50, 20], y_domain=(20, 100), unit=' pt'),
             ['Speed: A 120 pt', 'Power: A no data', 'Range: A 50 pt', 'Handling: A 20 pt'],
             ['A · Speed: 120 pt', 'A · Range: 50 pt', 'A · Handling: 20 pt'],
             f'{one}4{spokes}, Handling. Values 20 to 120 pt, on one scale from 20 to 100 pt for every spoke. 1 value past the rim. '
             '1 value missing.'),
            ('all zero', chart([0, 0, 0]), ['Speed: A 0', 'Power: A 0', 'Range: A 0'], ['A · Speed: 0', 'A · Power: 0', 'A · Range: 0'],
             f'{one}3{spokes}. Every value is 0, on one scale from 0 to 1 for every spoke.'),
            ('spokes of one series only', Chart('r', '', [Radar(None, ['a', 'b'], [1, 2]), Radar('T', ['c', 'a'], [3, 4])]),
             ['a: Series 1 1, T 4', 'b: Series 1 2, T no data', 'c: Series 1 no data, T 3'],
             ['Series 1 · a: 1', 'Series 1 · b: 2', 'T · a: 4', 'T · c: 3'],
             'Radar chart with 2 series: Series 1, T, over 3 spokes: a, b, c. Values 1 to 4, on one scale from 0 to 4 for every spoke. '
             '2 values missing.'),
            ('nothing yet', chart([NAN] * 3), ['Speed: A no data', 'Power: A no data', 'Range: A no data'], [], f'{one}3{spokes}. No data.'),
            ('no spokes', chart([]), [], [], 'Radar chart of A. No data.'),
        ):
            with self.subTest(name):
                root = self.check(c)
                self.assertEqual((titles(root, 'hp-hit'), titles(root, 'hp-dot'), description(root)), (rows, dots, desc))
                self.assertEqual(len(with_class(root, 'hp-empty')), int('No data.' in desc))

    def test_outline(self):
        """Go's TestRadarOutline: closed and of one structure without missing
        values, so that a morph can interpolate it, and broken at the
        missing ones."""
        for y, line, wash in (
            ([1, 2, 3, 4, 5, 6], 'MLLLLLZ', 'MLLLLLZ'), ([3] * 6, 'MLLLLLZ', 'MLLLLLZ'), ([0] * 6, 'MLLLLLZ', 'MLLLLLZ'),
            ([1, None, 3, 4, 5, 6], 'MLLLL', 'MLLLLLZ'), ([None, 2, 3, 4, 5, 6], 'MLLLL', 'MLLLLLZ'),
            ([1, 2, None, 4, 5, None], 'MLML', 'MLLZMLLZ'), ([1, None, 3, None, 5, 6], 'MLL', 'MLLLZ'),
            ([1, None, 3, None, 5, None], '', ''), ([None, None, 3, None, None, None], '', ''),
        ):
            with self.subTest(y=y):
                c = chart(y)
                c.marks[0].fill = True
                root = self.check(c)
                lines, washes = (with_class(root, k) for k in ('hp-radar', 'hp-area'))
                self.assertEqual([re.sub('[^MLZ]', '', el.get('d')) for el in lines], [line] if line else [])
                self.assertEqual([re.sub('[^MLZ]', '', el.get('d')) for el in washes], [wash] if wash else [])
                self.assertEqual({el.get('pointer-events') for el in washes}, {'none'} if wash else set())
                self.assertEqual(len(with_class(root, 'hp-dot')), sum(v is not None for v in y))
                c.marks[0].fill = False
                self.assertEqual(with_class(drawn(c), 'hp-area'), [])

    def test_no_spokes(self):
        """Go's radar without spokes: neither an outline nor a wash."""
        root = drawn(Chart('r', '', [Radar('A', [], [], fill=True)]))
        self.assertEqual([e.get('class') for e in root.iter() if e.get('d') == 'Z'], [])

    def test_geometry(self):
        """Go's TestRadarGeometry: a value's distance from the centre carries
        it, the wedges meet on their circle, and the anchors lie on the rim,
        for every number of spokes."""
        for n in range(MIN_SPOKES, MAX_SPOKES + 1):
            with self.subTest(spokes=n):
                y = [i * 100 / (n - 1) for i in range(n)]
                root = self.check(Chart('r', 'R', [Radar('A', numbered(n), y)], width=480, height=360, y_domain=(0, 100)))
                left, top, right, _ = plot(root)
                cx, cy, rim = (left + right) / 2, top + (right - left) / 2, (right - left) / 2 - 8
                for v, el in zip(y, with_class(root, 'hp-dot'), strict=True):
                    self.assertAlmostEqual(math.hypot(float(el.get('cx')) - cx, float(el.get('cy')) - cy), rim * v / 100, delta=.02)
                for x, yy in tips(root)['pts']:
                    self.assertAlmostEqual(math.hypot(x - cx, yy - cy), rim, delta=.02)
                ends = [re.match(r'M[^L]+L([^A]+)A.*,([^,]+,[^,]+)Z$', el.get('d')).groups() for el in with_class(root, 'hp-hit')]
                self.assertEqual([b for _, b in ends], [a for a, _ in ends[1:] + ends[:1]])
                self.assertEqual(len(with_class(root, 'hp-spoke')), n)

    def test_names(self):
        """Go's TestRadarLabels: the names stay in the chart, touch neither
        each other nor the outlines, and are left out of a small one."""
        long = ['Payments and billing', 'データベースの', 'W' * 60, 'x', 'Fuel economy in town', '', 'Resale value', 'Boot space']
        for w in (50, 90, 160, 240, 320, 480, 900):
            for h in (50, 90, 160, 300, 600):
                for names in (long, ASPECTS, numbered(12)):
                    with self.subTest(w=w, h=h, names=names):
                        root = self.check(Chart('r', 'R', [Radar(s, names, [1] * len(names)) for s in ('a', 'b')], width=w, height=h))
                        left, top, right, bottom = plot(root)
                        cx, cy, rim = (left + right) / 2, (top + bottom) / 2, (right - left) / 2 - 8
                        boxes = []
                        for el in with_class(root, 'hp-axis-x')[0]:
                            tw, x, y = width(el.text, 12), float(el.get('x')), float(el.get('y'))
                            x -= {'start': 0, 'middle': tw / 2, 'end': tw}[el.get('text-anchor')]
                            b = (x, y - 6, x + tw, y + 6)
                            self.assertTrue(b[0] >= -.01 and b[1] >= -.01 and b[2] <= w + .01 and b[3] <= h + .01, b)
                            near = min(max(cx, b[0]), b[2]), min(max(cy, b[1]), b[3])
                            self.assertGreater(math.hypot(near[0] - cx, near[1] - cy), rim)
                            for o in boxes:
                                self.assertFalse(b[0] < o[2] and o[0] < b[2] and b[1] < o[3] and o[1] < b[3], (b, o))
                            boxes.append(b)
                        if rim < MIN_NAMED:
                            self.assertEqual(boxes, [])
                            self.assertEqual(texts(root, 'hp-tick'), [])
                        elif w >= 320 and h >= 300:
                            self.assertEqual(len(boxes), len([n for n in names if n]))

    def test_live_data(self):
        """Go's TestRadarLiveData: over a fixed domain, whatever the values,
        the spokes, the rings, the wedges and the names keep their places
        and the series their ids."""
        rnd, places = random.Random(3), set()
        for v in (0, 1, -1, 1e300, -1e300, 5e-324, NAN, INF):
            c = chart(*([v if rnd.random() < .5 else rnd.random() * 10 for _ in ASPECTS] for _ in range(3)), y_domain=(0, 10))
            root = self.check(c)
            places.add(''.join(ET.tostring(el, encoding='unicode') for k in ('hp-grid', 'hp-axis') for el in with_class(root, k))
                       + str([(el.get('id'), el.get('d')) for k in ('hp-hit', 'hp-series') for el in with_class(root, k)]))
        self.assertEqual(len(places), 1)

    def test_ticks(self):
        """Go's round numbers and their labels, at a few ends."""
        for lo, hi, n, want, labels in (
            (0, 88, 3, [0, 50, 100], '0 50 100'), (0, 4, 4, [0, 1, 2, 3, 4], '0 1 2 3 4'),
            (0, .3, 3, [0, .1, .2, .3], '0 0.1 0.2 0.3'), (-1, 1, 2, [-1, 0, 1], '−1 0 1'),
            (0, 23456, 3, [0, 10000, 20000, 30000], '0 10K 20K 30K'), (0, 6e15, 3, [0, 2e15, 4e15, 6e15], '0 2×10¹⁵ 4×10¹⁵ 6×10¹⁵'),
            (0, 1100, 3, [0, 500, 1000, 1500], '0 500 1,000 1,500'), (0, 2.4, 5, [0, .5, 1, 1.5, 2, 2.5], '0 0.5 1.0 1.5 2.0 2.5'),
        ):
            with self.subTest(lo=lo, hi=hi):
                got = ticks(*nice(lo, hi, n), n)
                self.assertEqual((got, ' '.join(tick_texts(got))), (want, labels))
        self.assertEqual(ticks(0, 5e-324, 2), [])


if __name__ == '__main__':
    unittest.main()
