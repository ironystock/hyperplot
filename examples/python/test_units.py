"""Tests of render_units.py, the unit charts: the fixture and the tables of
Go's own tests (plot/units_test.go).
"""

from __future__ import annotations

import math
import os
import random
import re
import unittest
import xml.etree.ElementTree as ET

from render import Chart, Funnel, Mark, Units
from render_el import ICONS
from render_fixtures import FIXTURES, chart_from_input
from render_units import MAX_ICONS, MIN_PITCH, build, grid_for, layout, next_step
from test_render import failed_assertions, rendered
from test_rows import ODD, Checks, description, plot, texts, with_class

INF, NAN = math.inf, math.nan
TEAMS = ['Engineering', 'Design', 'Operations']


def chart(per: float, *ys, **kw) -> Chart:
    """The ys over the first teams, as series named A, B and so on."""
    return Chart('u', 'Staff', [Units(chr(65 + i), TEAMS[:len(y)], y, per) for i, y in enumerate(ys)],
                 **{'width': 480, 'height': 0, **kw})


def titles(root: ET.Element, name: str) -> list[str]:
    return [el[0].text for el in with_class(root, name)]


def icons(root: ET.Element) -> list[int]:
    return [(el.get('d') or '').count('M') for el in with_class(root, 'hp-units')]


def charts() -> dict[str, Chart]:
    """Unit charts with no data yet and with all of it missing, with odd
    names and text, and too small for their icons."""
    vals = [3, -2, None, 5, 0, 1e300]
    return {
        'none': Chart('u', 'U', [Units(None, [], []), Units('b', [], [])], height=0),
        'missing': chart(0, [None, NAN, -1]),
        'odd': Chart('u', '<U>', [Units('<n>', ODD, vals, icon='person', css='mine', slot=8), Units('', ODD[::-1], vals, 1, 'person')],
                     unit=' <k>', animate=True, x_label='<Team>', y_label='Unused', horizontal=True, stack=True, x_no_line=True, y_log=True),
        'tiny': chart(0, [90, 20, 3], [30, 2, 1], width=50, height=50),
        'many rows': Chart('u', 'U', [Units('n', [str(i) for i in range(1200)], [1] * 1200)], height=0),
    }


class UnitCharts(Checks):
    def test_fixture(self):
        """Every server assertion, and the reference's own bytes."""
        self.assertEqual(failed_assertions('units-el'), [])
        for f, got in zip(('chart.svg', 'table.html'), rendered('units-el')['chart'], strict=True):
            with open(os.path.join(FIXTURES, 'units-el', f), encoding='utf-8') as file:
                self.assertEqual(got, file.read().rstrip('\n'))

    def test_charts(self):
        for name, c in charts().items():
            with self.subTest(chart=name):
                root = self.check(c)
        self.assertEqual(icons(root), [1] * 1200)  # Go's TestUnitsManyRows: a row keeps its one icon

    def test_reader(self):
        """The fixtures' keys, and an error for any other."""
        m = {'type': 'units', 'name': 'n', 'x': {'categories': ['a']}, 'y': [None], 'per': 5, 'icon': 'square'}
        self.assertEqual(chart_from_input({'id': 'f', 'marks': [m]}).marks, [Units('n', ['a'], [None], 5, 'square')])
        self.assertEqual(chart_from_input({'id': 'f', 'marks': [{k: m[k] for k in ('type', 'name', 'x', 'y')}]}).marks,
                         [Units('n', ['a'], [None])])
        for bad in ({**m, 'class': 'k'}, {**m, 'x': {'floats': [1]}}, {**m, 'fill': True}):
            with self.assertRaises(ValueError):
                chart_from_input({'id': 'f', 'marks': [bad]})

    def test_errors(self):
        """Go's TestUnitsValidation."""
        def with_(**kw) -> Chart:
            return Chart('u', 'U', [Units(**{'name': 'n', 'xs': ['a', 'b'], 'ys': [2, 1], **kw})])
        m, line = with_().marks[0], Mark('line', 'l', [1], [1])

        def many(*marks, **kw) -> Chart:
            return Chart('u', 'U', list(marks), **kw)

        def and_(**kw) -> Chart:
            return many(m, Units('m', ['a'], [1], **kw))
        pre, pre1, only = "mark 0 (units 'n'): ", "mark 1 (units 'm'): ", ': units share one only with other units'
        self.rejects([
            (with_(), None), (many(Units(None, [])), None), (many(m, horizontal=True), None),
            (many(*(Units(str(i), []) for i in range(9))), '9 series; at most 8 can be told apart by colour'),
            (with_(ys=[1]), pre + '2 x values but 1 y values'), (with_(slot=9), pre + 'slot 9 is outside 1 to 8 (0 picks one)'),
            (many(Units('a', [], slot=2), Units('b', [], slot=2)), "mark 0 (units 'a') and mark 1 (units 'b') are both pinned to slot 2"),
            (with_(xs=['a', 'a']), pre + "category 'a' appears more than once"), (with_(css='hp-x'), 'reserved'),
            (with_(per=-1), pre + 'per -1 is not a positive number (0 means 1)'), (with_(per=NAN), 'per nan is not'),
            (with_(per=INF), 'per inf is not'), (with_(per=5e-324), None), (with_(per=1e300), None),
            (and_(per=5), pre1 + "per 5 differs from that of mark 0 (units 'n'); all icons of a chart stand for the same"),
            (and_(per=1), None),
            (and_(icon='person'), pre1 + "icon 'person' differs from that of mark 0 (units 'n'); colours tell the series apart"),
            (with_(icon='star'), pre + "unknown icon 'star' (one of dot, square, person)"),
            (many(m, line), "mark 1 (line 'l') cannot share a chart with mark 0 (units 'n')" + only),
            (many(line, m), "mark 1 (units 'n') cannot share a chart with mark 0 (line 'l')" + only),
            (many(m, Funnel('f', [], [])), "mark 1 (funnel 'f') cannot share a chart with mark 0 (units 'n')" + only),
            (many(m, x_log=True, y_log=True), None), (many(m, width=50, height=50), None),
            (many(m, width=49), 'too small to draw a unit chart'), (many(m, height=49), 'too small to draw a unit chart'),
        ])

    def test_rows(self):
        """Go's TestUnitsReadings: the icons, what the texts say and what the
        legend and the description say of an icon agree: values are written
        exactly, icons are their rounding, and a chart that rounds says so."""
        three = 'over 3 categories from Engineering to Operations'
        for name, c, count, dots, rows, legend, desc in (
            ('one to one', chart(0, [3, 0, 5]), [3, 0, 5], ['A · Engineering: 3', 'A · Design: 0', 'A · Operations: 5'],
             ['Engineering: A 3', 'Design: A 0', 'Operations: A 5'], '', f'Unit chart of A, {three}. Each icon is 1. Values 0 to 5.'),
            ('whole tens round nothing', chart(10, [30, 0, 50]), [3, 0, 5],
             ['A · Engineering: 30', 'A · Design: 0', 'A · Operations: 50'], ['Engineering: A 30', 'Design: A 0', 'Operations: A 50'],
             'A|= 10', f'Unit chart of A, {three}. Each icon is 10. Values 0 to 50.'),
            ('rounded', chart(10, [37, 52, 3], [35, 34.9, NAN]), [4, 5, 0, 4, 3, 0],
             ['A · Engineering: 37', 'A · Design: 52', 'A · Operations: 3', 'B · Engineering: 35', 'B · Design: 34.9',
              'B · Operations: no data'], ['Engineering: A 37, B 35', 'Design: A 52, B 34.9', 'Operations: A 3, B no data'], 'A|B|= 10',
             f'Unit chart with 2 series: A, B, {three}. Each icon is 10; counts are rounded to the nearest icon. Values 3 to 52. '
             '1 value too small for an icon. 1 value missing.'),
            ('fractions without a half that is not one', chart(.1, [.35, .3, .05]), [4, 3, 1],
             ['A · Engineering: 0.35', 'A · Design: 0.3', 'A · Operations: 0.05'],
             ['Engineering: A 0.35', 'Design: A 0.3', 'Operations: A 0.05'], 'A|= 0.1',
             f'Unit chart of A, {three}. Each icon is 0.1; counts are rounded to the nearest icon. Values 0.05 to 0.35.'),
            ('zeros are data', chart(0, [0]), [0], ['A · Engineering: 0'], ['Engineering: A 0'], '',
             'Unit chart of A, over 1 category: Engineering. Each icon is 1. Every value is 0.'),
            ('huge', chart(0, [3.7e6, 1.4e6, 1000], unit=' people'), [185, 70, 0],
             ['A · Engineering: 3.7M people', 'A · Design: 1.4M people', 'A · Operations: 1,000 people'],
             ['Engineering: A 3.7M people', 'Design: A 1.4M people', 'Operations: A 1,000 people'], 'A|= 20,000 people',
             f'Unit chart of A, {three}. Each icon is 20,000 people, raised from 1 so that the icons fit; counts are rounded to the '
             'nearest icon. Values 1,000 to 3.7M people. 1 value too small for an icon.'),
            ('no rows', chart(0, []), [], [], [], '', 'Unit chart of A. No data.'),
        ):
            with self.subTest(name):
                root = self.check(c)
                self.assertEqual((icons(root), titles(root, 'hp-units'), titles(root, 'hp-hit')), (count, dots, rows))
                self.assertEqual('|'.join(texts(root, 'hp-legend-label')), legend)
                self.assertEqual(description(root), desc)
                self.assertEqual(len(with_class(root, 'hp-empty')), int('No data.' in desc))

    def test_icons(self):
        """Go's TestUnitsIcons: one closed subpath each, in its box."""
        for icon in ICONS:
            with self.subTest(icon):
                c = chart(0, [3])
                c.marks[0].icon = icon
                d = with_class(self.check(c), 'hp-units')[0].get('d')
                self.assertEqual((d.count('M'), d.count('Z')), (3, 3))
                p = build(c)
                layout(p)
                size, xs = p.pitch - p.gap, []
                for cmd, args in re.findall('([MHA])([^A-Z]+)', d.split('Z')[0]):
                    xs.append(float(args.split(',')[{'M': 0, 'H': 0, 'A': 5}[cmd]]))
                self.assertTrue(size / 2 <= max(xs) - min(xs) <= size + .02)

    def test_layout(self):
        """Go's TestUnitsLayout: icons stand in their row and in the plot, no
        two in one place, at every size and count; there are at most 1,000;
        and no smaller step would have done."""
        for per in (0, 5, 1e-9):
            for top in (0, 1, 10, 11, 333, 2500, 1e6, 1e300):
                for w, h in ((50, 0), (90, 50), (320, 0), (320, 120), (640, 400)):
                    with self.subTest(per=per, top=top, w=w, h=h):
                        p = build(chart(per, [top, top / 2, 1], [top / 3, 0, None], width=w, height=h))
                        layout(p)
                        total, longest = p.longest()
                        self.assertGreaterEqual(p.per, p.asked)
                        self.assertLessEqual(total, MAX_ICONS)
                        room = p.step - min(8, p.step / 4)
                        self.assertGreaterEqual(p.line * max(1, math.floor(room / p.pitch)), longest)
                        if p.per != p.asked:  # and no smaller step would have done
                            drawn_as, p.per = p.per, next_step(p.per / 10, True)
                            while (n := next_step(p.per)) < drawn_as:
                                p.per = n
                            if p.per >= p.asked:
                                n, l = p.longest()
                                self.assertFalse(grid_for(l, p.box[2] - p.box[0], room)[2] and n <= MAX_ICONS, p.per)
                            p.per = drawn_as
                        size = p.pitch - p.gap
                        for i, y0 in enumerate(p.ys):
                            n = int(sum(p.icons(s.ys[i]) for s in p.series))
                            at = [p.at(i, n, k) for k in range(n)]
                            self.assertEqual(len({(round(x, 2), round(y, 2)) for x, y in at}), n)
                            for x, y in at:
                                self.assertTrue(p.box[0] - .01 <= x and (x + size <= p.box[2] + .01 or p.line == 1))
                                self.assertTrue(y0 - p.step / 2 - .01 <= y and y + size <= y0 + p.step / 2 + .01)
                        if w == 320:
                            self.assertGreaterEqual(p.pitch, MIN_PITCH)

    def test_next_step(self):
        for v, above, least in ((1, 2, 1), (2, 5, 2), (5, 10, 5), (.1, .2, .1), (.3, .5, .5), (7, 10, 10), (1000, 2000, 1000),
                                (999.9999, 1000, 1000), (1e300, 2e300, 1e300)):
            self.assertEqual((next_step(v), next_step(v, True)), (above, least))
        self.assertGreater(next_step(5e-324), 5e-324)

    def test_live_data(self):
        """Go's TestUnitsLiveData and TestUnitsAutoHeight: whatever the
        values, the rows keep their ids and, without the key of an icon that
        stands for more, their places."""
        rnd, places = random.Random(3), set()
        for v in (0, 1, -1, 1e300, 5e-324, NAN, INF, 1e301):
            c = chart(0, *([v if rnd.random() < .5 else rnd.randint(0, 9) for _ in TEAMS] for _ in range(2)))
            root = self.check(c)
            self.assertEqual(len(with_class(root, 'hp-units')), 6)
            self.assertEqual(plot(root)[3] - plot(root)[1], 132)  # 44 px a row
            places.add(tuple((el.get('id'), el.get('d')) for el in with_class(root, 'hp-hit')))
        self.assertEqual(len(places), 1)


if __name__ == '__main__':
    unittest.main()
