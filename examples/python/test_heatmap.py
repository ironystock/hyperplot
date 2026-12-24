"""Tests of render_heatmap.py, the heatmaps over two sets of categories: the
fixture and the tables of Go's own tests (plot/heatmap_test.go).
"""

from __future__ import annotations

import math
import os
import random
import re
import unittest
import xml.etree.ElementTree as ET

from hp_wire import reading
from render import DASH, MAX_CELLS, Bubble, Cells, Chart, Funnel, Heatmap, Mark, Pie, Rule, Treemap, fnv1a, render
from render_fixtures import FIXTURES, chart_from_input
from render_treemap import box_path
from test_render import failed_assertions, hpcheck, rendered, tips
from test_rows import ODD, Checks, box, description, drawn, plot, texts, with_class
from textwidth import width

INF, NAN = math.inf, math.nan


def grid(rows, cols, f, **kw) -> Heatmap:
    """A heatmap whose cell in row r and column c, counted from 0, is
    f(r, c)."""
    at = [(r, c) for r in range(len(rows)) for c in range(len(cols))]
    return Heatmap('Latency', [cols[c] for _, c in at], [rows[r] for r, _ in at], [f(r, c) for r, c in at], **kw)


def numbered(n: int) -> list[str]:
    return [str(i + 1) for i in range(n)]


def chart(m: Heatmap, **kw) -> Chart:
    return Chart('h', 'H', [m], **kw)


def charts() -> dict[str, Chart]:
    """Heatmaps with no data yet and with all of it missing, with odd names
    and text, and too small for their labels."""
    names = [n for n in ODD if n]
    vals = [3, -2, None, 5, 0, 1, NAN, 1e301, -1e300, 5e-324]
    return {
        'none': chart(Heatmap('n', [], [], [])), 'none, no name': chart(Heatmap(None, [], [], []), height=0),
        'missing': chart(grid(['r', 's'], ['a', 'b'], lambda r, c: None, show_values=True)),
        'odd': chart(grid(names, names[::-1], lambda r, c: vals[(3 * r + c) % 10], show_values=True), unit=' <k>', y_label='Unused',
                     animate=True, x_label='Unused', width=1200),
        'unnamed': Chart('h', '', [Heatmap('', ['a'], ['r'], [1])], y_label='Errors', height=0),
        'tiny': chart(grid(names, names, lambda r, c: r * c), width=50, height=50),
        'cap': chart(grid(numbered(40), numbered(50), lambda r, c: r * c), height=0),
    }


class Heatmaps(Checks):
    def test_fixture(self):
        """Every server assertion, and the reference's own bytes."""
        self.assertEqual(failed_assertions('heatmap-el'), [])
        for f, got in zip(('chart.svg', 'table.html'), rendered('heatmap-el')['chart'], strict=True):
            with open(os.path.join(FIXTURES, 'heatmap-el', f), encoding='utf-8') as file:
                self.assertEqual(got, file.read().rstrip('\n'))

    def test_charts(self):
        for name, c in charts().items():
            with self.subTest(chart=name):
                self.check(c)

    def test_reader(self):
        """The fixtures' keys, and an error for any other."""
        m = {'type': 'heatmap', 'name': 'n', 'x': {'categories': ['a']}, 'rows': {'categories': ['r']}, 'y': [None],
             'thresholds': [1], 'showValues': True}
        self.assertEqual(chart_from_input({'id': 'f', 'marks': [m]}).marks,
                         [Heatmap('n', ['a'], ['r'], [None], [1], show_values=True)])
        for bad in ({**m, 'class': 'k'}, {**m, 'x': {'floats': [1]}}, {**m, 'rows': {'floats': [1]}}):
            with self.assertRaises(ValueError):
                chart_from_input({'id': 'f', 'marks': [bad]})

    def test_errors(self):
        """Go's TestHeatmapValidation."""
        def ab(**kw) -> Chart:
            return chart(Heatmap(**{'name': 'n', 'xs': ['a', 'b'], 'rows': ['r', 'r'], 'ys': [1, 2], **kw}))
        m, line, pre = ab().marks[0], Mark('line', 'l', [1], [1]), "mark 0 (heatmap 'n'): "
        alone, asc = ': a heatmap is drawn alone', 'must be finite and strictly ascending'

        def many(*marks, **kw) -> Chart:
            return Chart('h', 'H', list(marks), **kw)
        sparse = Heatmap('', numbered(50), numbered(50), [1] * 50)
        self.rejects([
            (ab(), None), (ab(xs=['a']), pre + '1 x values but 2 y values'), (ab(rows=['r'] * 3), pre + '3 row values but 2 y values'),
            (ab(thresholds=[1, 2, 3, 4, 5, 6]), None), (ab(thresholds=[*range(7)]), pre + 'thresholds has 7 edges; give 1 to 6'),
            (ab(thresholds=[2, 1]), pre + f'thresholds [2, 1] {asc}'), (ab(thresholds=[1, 1]), pre + f'thresholds [1, 1] {asc}'),
            (ab(thresholds=[NAN]), asc), (ab(thresholds=[]), None),
            (ab(xs=['a', '']), pre + 'column 1 is empty; each column needs a name'),
            (ab(rows=['', 'r']), pre + 'row 0 is empty; each row needs a name'),
            (ab(xs=['a', 'a']), pre + "the cell in row 'r' and column 'a' appears more than once"),
            (ab(xs=['a\ud800', 'a\ud801']), 'appears more than once'),
            (ab(rows=['a', 'a']), None), (chart(grid(numbered(40), numbered(50), lambda r, c: r * c)), None),
            (chart(grid(numbered(3), numbered(667), lambda r, c: 1)),
             f"mark 0 (heatmap 'Latency'): 3 rows by 667 columns are 2001 cells, more than {MAX_CELLS}"),
            (chart(sparse), '50 rows by 50 columns are 2500 cells, more than 2000'),  # the cap counts the grid, not the data
            (ab(ys=[NAN, -INF]), None), (ab(ys=[-1e300, 1e300]), None),
            (many(m, line), "mark 1 (line 'l') cannot share a chart with mark 0 (heatmap 'n')" + alone),
            (many(line, m), "mark 1 (heatmap 'n') cannot share a chart with mark 0 (line 'l')" + alone),
            (many(m, m), "mark 1 (heatmap 'n') cannot share a chart with mark 0 (heatmap 'n')" + alone),
            (many(m, Rule(1)), "mark 1 (rule) cannot share a chart with mark 0 (heatmap 'n')" + alone),
            (many(Pie('p', [], []), m), "mark 1 (heatmap 'n') cannot share a chart with mark 0 (pie 'p'): a pie is drawn alone"),
            (many(m, horizontal=True), 'a horizontal chart cannot draw a heatmap'),
            (many(m, width=50, height=50), None), (many(m, width=49), 'too small to draw a heatmap'),
        ])

    def test_rows(self):
        """Go's TestHeatmapRows: the readings, titles, classes, legend, table
        and description of zero, negative, equal and missing values."""
        five = '< 20|20–40|40–60|60–80|≥ 80'
        for name, c, rows, table, legend, desc in (
            # The cells come in no order, and one of the grid's is not there.
            ('thresholds', chart(Heatmap('p95', ['am', 'pm', 'eve', 'pm', 'am'], ['Mon', 'Mon', 'Mon', 'Tue', 'Tue'],
                                         [0, 10, 20, None, -5], [0, 10]), unit=' ms'),
             ['Mon|am hp-q4: Mon, am: p95 0 ms', 'Mon|pm hp-q7: Mon, pm: p95 10 ms', 'Mon|eve hp-q7: Mon, eve: p95 20 ms',
              'Tue|am hp-q1: Tue, am: p95 −5 ms', 'Tue|pm hp-nodata: Tue, pm: p95 no data',
              'Tue|eve hp-nodata: Tue, eve: p95 no data'],
             ['|am|pm|eve', 'Mon|0 ms|10 ms|20 ms', 'Tue|−5 ms|– no data|– no data'], 'p95|< 0 ms|0–10 ms|≥ 10 ms|No data',
             'Heatmap of p95: 2 rows (Mon to Tue) by 3 columns (am to eve). Values −5 ms to 20 ms in 3 steps. '
             'Highest: 20 ms at Mon, eve; 10 ms at Mon, pm; 0 ms at Mon, am. 2 cells have no data.'),
            ('five round steps', chart(Heatmap('n', numbered(5), ['r'] * 5, [0, 25, 50, 75, 99])),
             ['r|1 hp-q1: r, 1: n 0', 'r|2 hp-q2: r, 2: n 25', 'r|3 hp-q4: r, 3: n 50', 'r|4 hp-q6: r, 4: n 75',
              'r|5 hp-q7: r, 5: n 99'],
             ['|1|2|3|4|5', 'r|0|25|50|75|99'], 'n|' + five,
             'Heatmap of n: 1 row (r) by 5 columns (1 to 5). Values 0 to 99 in 5 steps. Highest: 99 at r, 5; 75 at r, 4; 50 at r, 3.'),
            # The steps of a fixed domain do not move with the data.
            ('steps of a domain', chart(Heatmap('n', ['a', 'b'], ['r', 'r'], [1, 2]), y_domain=(0, 100)),
             ['r|a hp-q1: r, a: n 1', 'r|b hp-q1: r, b: n 2'], ['|a|b', 'r|1|2'], 'n|' + five,
             'Heatmap of n: 1 row (r) by 2 columns (a to b). Values 1 to 2 in 5 steps. Highest: 2 at r, b; 1 at r, a.'),
            # As nice_thresholds has it: the one value, in the lowest step.
            ('equal values', chart(Heatmap('', ['a', 'a'], ['r', 's'], [7, 7]), y_label='Errors'),
             ['r|a hp-q1: r, a: Errors 7', 's|a hp-q1: s, a: Errors 7'], ['|a', 'r|7', 's|7'], 'Errors|< 8|8–10|10–12|12–14|≥ 14',
             'Heatmap of Errors: 2 rows (r to s) by 1 column (a). Values 7 to 7 in 5 steps. Highest: 7 at r, a; 7 at s, a.'),
            ('no value', chart(Heatmap(None, ['a'], ['r'], [NAN])), ['r|a hp-nodata: r, a: no data'], ['|a', 'r|– no data'],
             'No data', 'Heatmap: 1 row (r) by 1 column (a). No data.'),
            ('no cells', chart(Heatmap('n', [], [], [])), [], ['Row|n'], 'n', 'Heatmap of n. No data.'),
        ):
            with self.subTest(name):
                svg, html = render(c)
                root, got = ET.fromstring(svg), []
                for i, r in enumerate(tips(root)['rows']):
                    el, = [e for e in root.iter() if e.get('data-hp-i') == str(i)]
                    got.append(f'{r["ky"]}|{r["k"]} {el.get("class").removeprefix("hp-cell ")}: {reading(r)}')
                self.assertEqual(got, rows)
                self.assertEqual(['|'.join(''.join(td.itertext()) for td in tr) for tr in ET.fromstring(html).iter('tr')], table)
                self.assertEqual('|'.join(texts(root, 'hp-legend-label')), legend)
                self.assertEqual(description(root), desc)

    def test_wire(self):
        """Go's TestHeatmapWire: cols, the scales, the matrix, and the keys: a
        cell's of its column and row, a table row's of the row alone, so
        that they stay when the rows and columns change order."""
        rows, cols = ['Mon', 'Tue'], ['a', 'b', 'c']
        svg, table = render(chart(grid(rows, cols, lambda r, c: r + c)))
        root = ET.fromstring(svg)
        self.assertIn('{"mode":"el","cols":3,"pts":', svg)
        self.assertEqual((root.get('data-hp-x'), root.get('data-hp-y')), ('band', None))
        self.assertIn('<thead><tr><td></td><th scope="col">a</th>', table)
        self.assertIn(f'<tr id="h-r-{fnv1a("Tue")}"><th scope="row">Tue</th>', table)

        def cells(c: Chart) -> dict[str, str]:
            return {el.get('id'): el[0].text for el in with_class(drawn(c), 'hp-cell')}
        want = {f'h-e-{fnv1a(c + chr(31) + r)}' for r in rows for c in cols}
        got = cells(chart(grid(rows, cols, lambda r, c: r + c)))
        self.assertEqual({*got}, want)
        self.assertEqual(cells(chart(grid(rows[::-1], cols[::-1], lambda r, c: 3 - r - c))), got)

    def test_layout(self):
        """Go's TestHeatmapLayout: the cells tile the plot, neighbours on the
        same written edge, and without a height each row gets 24 px."""
        for nr, nc in ((1, 1), (1, 24), (7, 24), (31, 7), (40, 50)):
            for w in (60, 320, 777.7):
                with self.subTest(rows=nr, cols=nc, w=w):
                    c = chart(grid(numbered(nr), numbered(nc), lambda r, c: None if (r + c) % 5 == 3 else r * c), width=w, height=0)
                    root = self.check(c)
                    left, top, right, bottom = plot(root)
                    self.assertGreaterEqual((bottom - top) / nr, 23.9)
                    at = {int(el.get('data-hp-i')): el for el in with_class(root, 'hp-cell')}
                    boxes = [box(ET.Element('p', d=at[i].get('d').split('Z')[0] + 'Z')) for i in range(nr * nc)]
                    for i, b in enumerate(boxes):
                        r, q = divmod(i, nc)
                        self.assertEqual(b[0], left if q == 0 else boxes[i - 1][2])
                        self.assertEqual(b[1], top if r == 0 else boxes[i - nc][3])
                    self.assertEqual(boxes[-1][2:], (right, bottom))
                    for (x, y), b in zip(tips(root)['pts'], boxes, strict=True):
                        self.assertTrue(b[0] <= x <= b[2] and b[1] <= y <= b[3])
                    # A missing cell is outlined and struck through, after the others.
                    hollow = [el for el in with_class(root, 'hp-nodata') if el.get('data-hp-i')]
                    self.assertEqual([el.get('id') for el in with_class(root, 'hp-cell')][nr * nc - len(hollow):],
                                     [el.get('id') for el in hollow])
                    for el in hollow:
                        b = boxes[int(el.get('data-hp-i'))]
                        self.assertTrue(el.get('d').startswith(box_path(b) + 'M'))
                        self.assertEqual((el.get('fill'), el.get('pointer-events')), ('none', 'all'))

    def test_values(self):
        """Go's TestHeatmapLabels: each value inside its cell, without the
        unit and in the ink of its step, or none at all where one does not
        fit."""
        def m(show: bool) -> Heatmap:
            return grid(['Mon', 'Tue', 'Wed'], numbered(12), lambda r, c: [0, -12, 1250, None, 7.5][(r + c) % 5], show_values=show)
        shown = 0
        for w in range(100, 901, 50):
            self.assertEqual(texts(drawn(chart(m(False), width=w)), 'hp-cell-label'), [])
            root = self.check(chart(m(True), width=w, unit=' ms'))
            labels = with_class(root, 'hp-cell-label')
            if not labels:
                self.assertLessEqual(w, 700)
                continue
            shown += 1
            cells = [el for el in with_class(root, 'hp-cell') if el.get('fill-opacity')]
            for el, at in zip(cells, labels, strict=True):
                b, x, y, half = box(el), float(at.get('x')), float(at.get('y')), width(at.text, 12) / 2
                self.assertTrue(b[0] <= x - half and x + half <= b[2] and b[1] <= y - 6 and y + 6 <= b[3])
                self.assertNotIn('ms', at.text)
                q = el.get('class').split()[-1]
                self.assertIn(q, at.get('class').split())
                self.assertEqual(at.get('fill'), '#fff' if q >= 'hp-q4' else 'currentColor')
        self.assertGreaterEqual(shown, 3)
        self.assertEqual(texts(drawn(chart(m(True), width=900, height=80)), 'hp-cell-label'), [])

    def test_long_names(self):
        """Go's TestHeatmapNamesOnAPhone: names are cut so that the grid keeps
        at least half of the chart and no two of the columns' overlap; the
        rows and the table have them whole."""
        rows = ['Payments and billing reconciliation service', 'データベースのバックアップと復元', 'W' * 200, 'x']
        cols = ['North America (East)', 'Europe, the Middle East and Africa', 'Asia-Pacific', 'South America', 'Everywhere else, combined']
        for names in (cols, numbered(24), [f'{h:02}:00' for h in range(24)]):
            c = chart(grid(rows, names, lambda r, c: r * c), width=320)
            root = self.check(c)
            left, _, right, _ = plot(root)
            self.assertGreaterEqual(right - left, 160)
            ends = 0.0
            ticks = [el for el in with_class(root, 'hp-axis-x')[0]]
            self.assertTrue(ticks)
            for el in ticks:
                w, x = width(el.text, 12), float(el.get('x'))
                x -= {'middle': w / 2, 'end': w}.get(el.get('text-anchor'), 0)
                self.assertGreaterEqual(x, ends)
                ends = x + w
            self.assertLessEqual(ends, 320.01)
            table = render(c)[1]
            for n in rows + names:
                self.assertIn(f'>{n}</th>', table)

    def test_live_data(self):
        """Go's TestHeatmapLiveData: whatever the values, the cells keep their
        ids and their places."""
        rnd, rows, cols, places = random.Random(3), numbered(3), numbered(4), set()
        for v in (0, 1, -1, 1e300, -1e300, 5e-324, NAN, INF):
            root = self.check(chart(grid(rows, cols, lambda r, c: v if rnd.random() < .5 else r * c, show_values=True), width=1200))
            places.add(tuple(sorted((el.get('id'), el.get('d').split('Z')[0]) for el in with_class(root, 'hp-cell'))))
        self.assertEqual(len(places), 1)

    def test_text(self):
        """A format's text, a unit and names that need escaping; a format
        that gives a dash prints none in its cell and reads as missing."""
        m = Heatmap('n', ['a', 'b'], ['r', 'r'], [1, 2], show_values=True, format=lambda v: DASH if v == 1 else '<2>')
        root = self.check(chart(m, unit='&'))
        self.assertEqual(texts(root, 'hp-cell-label'), ['<2>'])
        self.assertEqual([r['v'][0][2] for r in tips(root)['rows']], [DASH, '<2>&'])
        self.assertIn('<td>&lt;2&gt;&amp;</td>', render(chart(m, unit='&'))[1])

    def test_dash_with_spaces(self):
        """A format whose text is a dash with spaces around it gives no
        value: the table writes the missing form, never a bare dash (spec
        §3.8), as Go's TestFormatterDash has it."""
        dash, ys, cats = lambda v: f' {DASH}\x01', [1, 2], ['a', 'b']
        cells = dict(x0=0, y0=0, size=1, cols=2, values=ys, thresholds=[1])
        for mark, more in ((Heatmap('n', cats, ['r', 'r'], ys, show_values=True, format=dash), {}),
                           (Pie('n', cats, ys, format=dash), {}),
                           (Funnel('n', cats, ys, format=dash), {}),
                           (Treemap('n', cats, ys, format=dash), {}),
                           (Cells('n', **cells, format=dash), {}),
                           (Cells('n', **cells, texts=[f' {DASH}', f'{DASH} ']), {}),
                           (Mark('dot', 'n', [1, 2], ys, size=ys), {'bubble': Bubble(format=dash)})):
            with self.subTest(type(mark).__name__):
                svg, table = render(Chart('d', 'D', [mark], **more))
                self.assertEqual(hpcheck.check_spec(svg.encode(), table.encode()), [])
                self.assertIn('<span class="hp-sr"> no data</span>', table)
                self.assertNotRegex(table, f'<td>\\s*{DASH}\\s*</td>')


if __name__ == '__main__':
    unittest.main()
