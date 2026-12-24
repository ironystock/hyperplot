"""Tests of render_ranges.py, the bullets and the gauges: their fixtures and
the tables of Go's own tests (plot/bullet_test.go, gauge_test.go and
ranges_test.go).
"""

from __future__ import annotations

import math
import os
import re
import unittest
import xml.etree.ElementTree as ET
from dataclasses import replace

from hp_wire import reading
from render import DASH, Bullet, Chart, Gauge, Mark, Pie, Range, Rule, RuleX, SpanX, SpanY, fnv1a, render, value_form
from render_fixtures import FIXTURES, chart_from_input
from render_ranges import RANGE_OPACITY, range_at, range_text
from render_rows import MAX_HEIGHT
from test_render import SVG, failed_assertions, rendered, tips
from test_rows import DASH as MISSING
from test_rows import ODD, REGIONS, Checks, box, description, drawn, plot, texts, with_class

INF, NAN = math.inf, math.nan
THREE = [Range(150, 'Poor'), Range(225, 'Satisfactory'), Range(300, 'Good')]
LOAD = [Range(50, 'Low'), Range(80, 'Good'), Range(100, 'High')]
NAMES = ['North', 'South', 'West', 'East', 'Centre']


def bullet(ys=(1, 2, 3), xs=None, **kw) -> Bullet:
    return Bullet('b', REGIONS if xs is None else xs, list(ys), **kw)


def revenue(horizontal: bool = False, **kw) -> Chart:
    """Go's bulletChart: a value in every kind of range, one without a value
    and one without a target."""
    return Chart('b', 'Revenue', [Bullet('Revenue', NAMES, [270, 140, 330, None, 225], [250, 200, 225, 180, None], THREE)],
                 **{'unit': ' K', 'horizontal': horizontal, **kw})


def gauge(value, target=None, ranges=(), **kw) -> Chart:
    return Chart('g', 'CPU load', [Gauge('CPU', value, 0, 100, list(ranges), target)],
                 **{'width': 240, 'height': 160, 'unit': '%', 'animate': True, **kw})


def charts() -> dict[str, Chart]:
    """Bullets both ways up and gauges with no data yet and with all of it
    missing, with odd names, and too small for their labels."""
    ys, ts = [3, -2, None, 5, 0, 1], [1, None, 4, NAN, 1e301, -9]
    odd = [Range(-1, '<b>&"'), Range(2, 'a\x1fb'), Range(4, 'é\x01\r')]
    out = {}
    for up in (False, True):
        kw = {'horizontal': up, 'height': 0 if up else 200}
        out |= {f'{name}{" turned" if up else ""}': replace(c, **{**kw, **more}) for name, c, more in (
            ('no rows', Chart('ba', 'None yet', [Bullet('b', [], [], [], THREE)]), {}),
            ('missing', Chart('bb', 'Missing', [bullet([None, NAN, INF], target=[None] * 3)]), {}),
            ('only targets', Chart('bc', 'Targets', [bullet([None] * 3, target=[1, 2, None])]), {}),
            ('odd', Chart('bd', 'Odd', [Bullet('<n>', ODD, ys, ts, odd, slot=3, css='mine')], unit=' k', animate=True), {}),
            ('unnamed', Chart('be', '', [Bullet(None, ODD, ys, ranges=[Range(2, ''), Range(3, DASH)])], x_label='<x>'), {}),
            ('annotated', Chart('bf', 'Annotated', [bullet([10, 60, 100], ranges=[Range(50, 'low')]), Rule(50, 'Target'),
                                                    Rule(1e6, 'off'), SpanY(80, 90, 'Typical', css='ok'), RuleX(['South'], ['HQ']),
                                                    SpanX(['North'], ['West'], ['Old'], css='old')], y_domain=(0, 80)), {}),
            ('huge', Chart('bg', 'Huge', [bullet([1e300, -1e300, 5e-324], target=[1, 2, -1e300],
                                                 ranges=[Range(-1e300, 'x'), Range(1e300, 'y')])]), {}),
            ('small', Chart('bh', 'Small', [Bullet('A name', ODD, ys, ts, odd)], width=120), {'height': 90}))}
    return out | {
        'g none': gauge(None, 80, LOAD),
        'g odd': Chart('ga', 'Odd', [Gauge('<n>\x01', 5, -9, 9, [Range(0, 'a\x1f<b>'), Range(9, 'é\r')], 3, css='mine', slot=8)],
                       unit=' &', x_label='Unused', width=333.3, height=317.7),
        'g unnamed': Chart('gb', '', [Gauge(None, 1e300, -1e300, 1e300, [], -1e300)]),
        'g tiny': gauge(123456789, 60, LOAD, width=50, height=50, unit=' requests per second'),
        'g low': gauge(12.5, 60, LOAD, width=640, height=60),
        'g no text': Chart('gc', 'No text', [Gauge('n', 1, 0, 2, [Range(1, DASH)], 1, format=lambda v: DASH)]),
        'g a dash with spaces': Chart('gd', 'No text', [Gauge('n', 1, 0, 2, [Range(1, 'low')], 1, format=lambda v: f' {DASH} ')]),
    }


class Fixtures(Checks):
    def test_assertions(self):
        """Every server assertion, should included, and the table's bytes: a
        gauge's chart is the reference's own bytes too, and a bullet's
        horizontal one has the reference's plot, bands and tooltips."""
        for name in ('bullet-band', 'bullet-el', 'gauge-el'):
            with self.subTest(fixture=name):
                self.assertEqual(failed_assertions(name), [])
                svg, table = rendered(name)['chart']
                want = {}
                for f in ('chart.svg', 'table.html'):
                    with open(os.path.join(FIXTURES, name, f), encoding='utf-8') as file:
                        want[f] = file.read().rstrip('\n')
                got, ref = ET.fromstring(svg), ET.fromstring(want['chart.svg'])

                def marks(root: ET.Element, *classes: str) -> list[tuple]:
                    return [(el.attrib, el[0].text if len(el) else '') for c in classes for el in with_class(root, c)]
                if name == 'gauge-el':
                    self.assertEqual((svg, table), (want['chart.svg'], want['table.html']))
                elif name == 'bullet-el':
                    self.assertEqual(table, want['table.html'])
                    drawn = ('hp-range', 'hp-range-edge', 'hp-bullet', 'hp-target', 'hp-hit', 'hp-key', 'hp-legend-label')
                    self.assertEqual(marks(got, *drawn), marks(ref, *drawn))
                    self.assertEqual((plot(got), tips(got), description(got)), (plot(ref), tips(ref), description(ref)))
                else:  # the plot stands where this renderer's upright charts stand
                    self.assertEqual(table, want['table.html'].replace('>X</th>', '>Category</th>'))
                    self.assertEqual(marks(got, 'hp-key', 'hp-legend-label'), marks(ref, 'hp-key', 'hp-legend-label'))
                    self.assertEqual(tips(got)['rows'], tips(ref)['rows'])

    def test_charts(self):
        for name, c in charts().items():
            with self.subTest(chart=name):
                self.check(c)

    def test_reader(self):
        """The fixtures' keys, and an error for one that the README does not
        give the mark."""
        rs = [{'to': 1, 'label': 'x'}, {'to': 2}]
        b = {'type': 'bullet', 'name': 'n', 'x': {'categories': ['a']}, 'y': [None], 'target': [2], 'ranges': rs, 'class': 'k'}
        g = {'type': 'gauge', 'name': 'n', 'value': None, 'min': -1, 'max': 2, 'ranges': rs, 'target': 0, 'class': 'k'}
        for m, want in ((b, Bullet('n', ['a'], [None], [2], [Range(1, 'x'), Range(2, '')], css='k')),
                        (g, Gauge('n', None, -1, 2, [Range(1, 'x'), Range(2, '')], 0, css='k'))):
            self.assertEqual(chart_from_input({'id': 'f', 'marks': [m]}).marks, [want])
            for more in ({'slot': 1}, {'symbol': 'x'}):
                with self.assertRaises(ValueError):
                    chart_from_input({'id': 'f', 'marks': [{**m, **more}]})
        del g['target'], b['target']
        self.assertEqual([chart_from_input({'id': 'f', 'marks': [m]}).marks[0].target for m in (g, b)], [None, None])


class Ranges(Checks):
    def test_errors(self):
        """Go's TestRangeErrors, on both marks."""
        cases = [([1, 2, 3, 4, 5, 6], '6 ranges; at most 5 can be told apart (3 is usual)'),
                 ([5, 4], "range 2 ends at 4, not above range 1's 5"), ([4, 4, 5], "range 2 ends at 4, not above range 1's 4"),
                 ([NAN], "range 1's end is not finite"), ([1, INF], "range 2's end is not finite"),
                 ([2e300], "range 1's end is not finite"), ([None], "range 1's end is not finite")]
        self.rejects([(Chart('r', 'R', [m]), pre + want) for ends, want in cases for rs in [[Range(v) for v in ends]]
                      for pre, m in (("mark 0 (bullet 'b'): ", bullet(ranges=rs)),
                                     ("mark 0 (gauge 'g'): ", Gauge('g', 1, 0, 10, rs)))])

    def test_text(self):
        """Go's TestRangeText: ranges touch, an end belongs to the range it
        ends, and a bound below zero keeps its minus out of the dash."""
        some = [Range(150, 'Poor'), Range(225), Range(300, 'Good')]
        below = [Range(-20), Range(-10), Range(0), Range(5)]
        for rs, v, start, want in (
                (some, -1e9, None, 'Poor'), (some, 150, None, 'Poor'), (some, 150.001, None, '150–225 K'),
                (some, 225, None, '150–225 K'), (some, 300, None, 'Good'), (some, 300.5, None, 'above Good'),
                (below, -20, None, 'up to −20 K'), (below, -20, -40, '−40 to −20 K'), (below, -15, None, '−20 to −10 K'),
                (below, 0, None, '−10 to 0 K'), (below, 1, None, '0–5 K'), (below, 6, None, 'above 5 K'),
                ([Range(1, DASH)], 0, None, None), ([Range(1, DASH)], 2, None, 'above –')):
            with self.subTest(v=v, start=start):
                self.assertEqual(range_text(rs, v, start, value_form, lambda v: value_form(v) + ' K'), want)
        self.assertEqual([range_at(some, v) for v in (0, 150, 151, 301)], [0, 0, 1, 3])

    def test_shades(self):
        """One fill opacity per range, the darkest first."""
        for n, shades in RANGE_OPACITY.items():
            self.assertEqual(len(shades), n)
            self.assertEqual(sorted({*shades}, key=float, reverse=True), list(shades))


class Bullets(Checks):
    def test_errors(self):
        """Go's TestBulletErrors: what a bullet needs, and what it shares a
        chart with."""
        b, bar, five = bullet(), Mark('bar', 'a', REGIONS, [1, 2, 3]), Mark('box', 'x', REGIONS, samples=[[1]] * 3)

        def many(*marks, **kw) -> Chart:
            return Chart('b', 'B', list(marks), **kw)
        own = "mark 0 (bullet 'b'): "
        shares = 'a bullet shares a chart only with annotations'
        self.rejects([
            (many(bullet([1])), own + '3 x values but 1 y values'),
            (many(bullet(target=[1, 2])), own + 'target has 2 values but xs has 3'),
            (many(bullet(target=[])), own + 'target has 0 values but xs has 3'),
            (many(bullet(xs=['a', 'b', 'a'])), own + "category 'a' appears more than once"),
            (many(bullet(slot=9)), own + 'slot 9 is outside 1 to 8 (0 picks one)'),
            (many(bullet(css='hp-x')), own + "css name 'hp-x' is reserved"),
            (many(b, y_log=True), 'log axis has no zero'),
            (many(bullet(xs=[1, 2, 3])), 'bullet'),
            (many(b, Bullet('c', REGIONS, [1, 2, 3])),
             "mark 1 (bullet 'c'): a chart holds at most one bullet; use small multiples"),
            (many(b, Mark('dot', 'd', REGIONS, [1, 2, 3])), f"mark 1 (dot 'd') cannot share a chart with mark 0 (bullet 'b'): {shares}"),
            (many(bar, b), f"mark 1 (bullet 'b') cannot share a chart with mark 0 (bar 'a'): {shares}"),
            (many(bar, b, horizontal=True), f"mark 1 (bullet 'b') cannot share a chart with mark 0 (bar 'a'): {shares}"),
            (many(five, b), 'cannot share a chart with'),
            (many(b, Pie('p', ['a'], [1])), "a pie is drawn alone"),
            (many(b, Gauge('g', 0, 0, 1)), "mark 1 (gauge 'g') cannot share a chart with mark 0 (bullet 'b'): a gauge is drawn alone"),
            (many(Rule(1), b, SpanX(['South'], ['South']), SpanY(1, 2)), None),
            (many(Bullet('', [], [])), None), (many(Bullet('', [], [], ranges=[Range(1)])), None),
            (many(b, stack=True), None),
        ])

    def test_readings(self):
        """Go's TestBulletReading: the value, its target and its range in the
        tooltip, the native titles and the table, both ways up."""
        want = ['270 K; Target 250 K; Range Good', '140 K; Target 200 K; Range Poor', '330 K; Target 225 K; Range above Good',
                'Target 180 K', '225 K; Range Satisfactory']
        cells = [['270 K', '250 K', 'Good'], ['140 K', '200 K', 'Poor'], ['330 K', '225 K', 'above Good'],
                 ['– no data', '180 K', '– no data'], ['225 K', '– no data', 'Satisfactory']]
        ids = {}
        for turned in (False, True):
            c = revenue(turned)
            with self.subTest(turned=turned):
                root = self.check(c)
                self.assertEqual([r['v'] for r in tips(root)['rows']], [[[1, 'Revenue', v]] for v in want])
                ids[turned] = [el.get('id') for k in ('hp-bullet', 'hp-target') for el in with_class(root, k) if el.get('id')]
                s = fnv1a('Revenue')
                self.assertEqual(ids[turned], [f'b-b-{s}-{fnv1a(n)}' for n in NAMES if n != 'East']
                                 + [f'b-t-{s}-{fnv1a(n)}' for n in NAMES if n != 'Centre'])
                for el in with_class(root, 'hp-bullet') + [t for t in with_class(root, 'hp-target') if t.get('id')]:
                    i = next(i for i, n in enumerate(NAMES) if el.get('id').endswith(fnv1a(n)))
                    self.assertEqual(el[0].text, f'Revenue · {NAMES[i]}: {want[i]}')
                table = ET.fromstring(render(c)[1])
                self.assertEqual([[''.join(td.itertext()) for td in tr.iter('td')] for tr in table.iter('tr')][1:], cells)
                self.assertEqual([(th.get('data-hp-part'), th.text) for th in table.iter('th') if th.get('scope') == 'col'],
                                 [(None, 'Category'), ('', 'Revenue'), ('Target', 'Target'), ('Range', 'Range')])
        self.assertEqual(ids[False], ids[True])

    def test_parts(self):
        """Go's TestBulletParts: a part, and a column, for the target and the
        range only when the mark has any, whatever the data says yet."""
        ys, twos = [1, None, 3], [2, 2, 2]
        for kw, want, heads in (({}, ['1', MISSING, '3'], 2),
                                ({'target': twos}, ['1; Target 2', 'Target 2', '3; Target 2'], 3),
                                ({'target': [None, INF, -2e300]}, ['1', MISSING, '3'], 3),
                                ({'ranges': [Range(2, 'low')]}, ['1; Range low', MISSING, '3; Range above low'], 3),
                                ({'ranges': []}, ['1', MISSING, '3'], 2)):
            for turned in (False, True):
                with self.subTest(**kw, turned=turned):
                    c = Chart('p', 'P', [bullet(ys, **kw)], horizontal=turned)
                    root = self.check(c)
                    self.assertEqual([r['v'][0][2] for r in tips(root)['rows']], want)
                    self.assertEqual(render(c)[1].count('<th scope="col"'), heads)
                    self.assertEqual(len(with_class(root, 'hp-ranges')), int(bool(kw.get('ranges'))))

    def test_domain(self):
        """Go's TestBulletDomain: zero, every value, target and range end are
        on the axis; under a fixed one a range that is outside keeps its
        path, empty."""
        for m, lo, hi in ((bullet([10, 20], 'ab', ranges=[Range(50), Range(100)]), 0, 100),
                          (bullet([10, None], 'ab', target=[20, 60]), 0, 60),
                          (bullet([-10, -20], 'ab', target=[-40, None]), -40, 0),
                          (bullet([10, 20], 'ab', ranges=[Range(-30), Range(-10), Range(40)]), -30, 40),
                          (bullet([None] * 2, 'ab', target=[5, 10]), 0, 10), (bullet([None] * 2, 'ab', ranges=[Range(8)]), 0, 8)):
            with self.subTest(m=m):
                y0, y1 = [float(v) for v in drawn(Chart('d', 'D', [replace(m, xs=list(m.xs))])).get('data-hp-y').split()[1:3]]
                self.assertTrue(y0 <= lo and hi <= y1 and (y0 == 0 or lo < 0) and (y1 == 0 or hi > 0), (y0, y1))
                self.assertLess(y1 - y0, 2 * (hi - lo))
        for domain, bands, edges in (((0, 200), [5, 5, 0], 1), ((160, 220), [0, 5, 0], 0), ((400, 500), [0, 0, 0], 0),
                                     ((-100, 1000), [5, 5, 5], 3)):
            for turned in (False, True):
                with self.subTest(domain=domain, turned=turned):
                    root = self.check(revenue(turned, y_domain=domain))
                    paths = with_class(with_class(root, 'hp-ranges')[0], 'hp-range')
                    self.assertEqual([el.get('d').count('M') for el in paths], bands)
                    self.assertEqual(with_class(root, 'hp-range-edge')[0].get('d').count('M'), 5 * edges)
                    left, top, right, bottom = plot(root)
                    for el in paths:
                        for axis, a, b in (('H', left, right), ('V', top, bottom)):
                            for v in re.findall(axis + r'([-\d.]+)', el.get('d')):
                                self.assertTrue(a - 0.01 <= float(v) <= b + 0.01, el.get('d'))

    def test_geometry(self):
        """Go's TestBulletGeometry: the ranges touch from the start of the
        axis to the last end, at most 24 px across, the bar a third of that
        and the target two thirds, centred on the same line."""
        for turned in (False, True):
            for w, h in ((640, 320), (320, 200), (200, 320)):
                with self.subTest(turned=turned, w=w, h=h):
                    c = revenue(turned, width=w, height=h, y_domain=(0, 400))
                    root = self.check(c)
                    left, top, right, bottom = plot(root)

                    def across(b):  # (from, to) over the band, then along the values
                        return (b[1], b[3], b[0], b[2]) if turned else (b[0], b[2], b[3], b[1])

                    def at(v):
                        return left + (right - left) * v / 400 if turned else bottom - (bottom - top) * v / 400
                    bands = [[across(box(ET.Element('path', d='M' + d))) for d in el.get('d')[1:].split('M')]
                             for el in with_class(with_class(root, 'hp-ranges')[0], 'hp-range')]
                    step = ((bottom - top) if turned else (right - left)) / 5
                    for i, (a, b, d) in enumerate(zip(*bands)):
                        self.assertEqual([a[:2], a[3], b[3]], [b[:2], b[2], d[2]])
                        self.assertAlmostEqual(a[1] - a[0], min(24, step * 0.8), delta=0.02)
                        for v, got in ((0, a[2]), (150, a[3]), (225, b[3]), (300, d[3])):
                            self.assertAlmostEqual(got, at(v), delta=0.02)
                        name, mid = fnv1a(NAMES[i]), (a[0] + a[1]) / 2
                        for kind, share in (('b', 1 / 3), ('t', 2 / 3)):
                            el = [e for e in root.iter() if e.get('id') == f'b-{kind}-{fnv1a("Revenue")}-{name}']
                            if el:
                                p, q, lo, hi = across(box(el[0]))
                                self.assertAlmostEqual((p + q) / 2, mid, delta=0.02)
                                self.assertAlmostEqual(q - p, (a[1] - a[0]) * share, delta=0.55)
                                m = c.marks[0]
                                if kind == 'b':
                                    self.assertAlmostEqual(hi, at(m.ys[i]), delta=0.02)
                                else:
                                    self.assertAlmostEqual(abs(hi - lo), 3, delta=0.02)
                                    self.assertAlmostEqual((lo + hi) / 2, at(m.target[i]), delta=0.02)

    def test_updates(self):
        """The same ids, and paths with the same commands, whatever the
        values become, so that a poll moves them (spec §6.8)."""
        shapes = []
        for k in (1, 0.5, -1):
            for turned in (False, True):
                c = revenue(turned, animate=True)
                c.marks[0].ys = [270 * k, 140, 330 * k, 1, 225]
                root = self.check(c)
                self.assertIn('hp-anim', root.get('class').split())
                shapes.append((turned, [(el.get('id'), re.sub(r'-?[\d.]+', '#', el.get('d'))) for el in with_class(root, 'hp-bullet')
                                        + with_class(root, 'hp-target') if el.get('id')]))
        for turned in (False, True):
            self.assertEqual(len({str(s) for t, s in shapes if t == turned}), 1)

    def test_descriptions(self):
        """Go's TestBulletDescription, with this renderer's words for the
        categories of an upright chart, and its whole steps."""
        rs, nines, none = [Range(150, 'Poor'), Range(300)], [9, 9, 9], [None] * 3
        cats = '3 categories from North to West.'
        for m, turned, want, empty in (
                (bullet([1, None, 3], target=nines, ranges=rs), False, 'Bullet chart of b with targets and 2 ranges (Poor up to 150 K, '
                 f'up to 300 K). 1 value missing. {cats} Y axis 0 to 300 K.', False),
                (bullet(target=nines), True, 'Horizontal bullet chart of b with targets. Categories: 3, from North to West. Values 0 to 10 K.',
                 False),
                (bullet(ranges=rs[:1]), False, f'Bullet chart of b with 1 range (Poor up to 150 K). {cats} Y axis 0 to 150 K.', False),
                (bullet(none, target=[9, None, None], ranges=rs), False, 'Bullet chart of b with targets and 2 ranges (Poor up to 150 K, '
                 f'up to 300 K). No data. {cats} Y axis 0 to 300 K.', False),
                (bullet(none, target=none), False, f'Bullet chart of b. No data. {cats}', True),
                (Bullet('b', [], [], ranges=rs), False, 'Bullet chart of b with 2 ranges (Poor up to 150 K, up to 300 K). No data.', True)):
            with self.subTest(want=want):
                root = self.check(Chart('d', 'D', [m], horizontal=turned, unit=' K'))
                self.assertEqual(description(root), want)
                self.assertEqual(bool(with_class(root, 'hp-empty')), empty)

    def test_legend(self):
        """Go's TestBulletLegend: targets, and up to three ranges that have a
        label, and no legend for the measure alone. It wraps, and leaves
        half of the height above the ticks to the plot: it cuts its names
        for that, then goes."""
        some = [Range(1, 'x'), Range(2), Range(3, 'z')]
        for kw, want in (({}, []), ({'target': [1] * 3, 'css': 'team'}, ['b', 'Target']),
                         ({'target': [1] * 3, 'ranges': some}, ['b', 'Target', 'x', 'z']),
                         ({'ranges': [Range(v, 'x') for v in (1, 2, 3, 4)]}, []), ({'ranges': [Range(1), Range(2)]}, [])):
            for turned in (False, True):
                with self.subTest(**kw, turned=turned):
                    root = self.check(Chart('l', 'L', [bullet(**kw)], horizontal=turned))
                    self.assertEqual(texts(root, 'hp-legend-label'), want)
                    self.assertEqual([el.get('class') for el in with_class(root, 'team') if 'hp-key' in el.get('class')],
                                     ['hp-key hp-s1 team'] if 'css' in kw else [])
        for turned in (False, True):
            tops = [plot(self.check(revenue(turned, width=w, height=200)))[1] for w in (640, 240, 120)]
            self.assertEqual(sorted(set(tops)), tops)
            for w, h, rows, cut in ((640, 73, 0, False), (640, 74, 1, False), (300, 109, 1, True), (300, 110, 2, False)):
                with self.subTest(turned=turned, w=w, h=h):
                    long = [Range(1, 'Poor'), Range(2, 'Satisfactory, mostly'), Range(3, 'Good')]
                    root = self.check(Chart('l', 'L', [bullet(target=[1] * 3, ranges=long)], horizontal=turned, width=w, height=h))
                    self.assertEqual(plot(root)[1], 8 + 18 * rows)
                    self.assertEqual('…' in ' '.join(texts(root, 'hp-legend-label')), cut)

    def test_height(self):
        """An automatic height gives every row a target's 24 px, below the
        legend, up to MAX_HEIGHT."""
        for w in (640, 120):
            root = self.check(revenue(True, width=w, height=0))
            left, top, right, bottom = plot(root)
            self.assertGreaterEqual((bottom - top) / 5, 24)
        n = 2000
        c = Chart('m', 'Many', [Bullet('b', [f'c{i}' for i in range(n)], [1] * n)], horizontal=True, height=0)
        self.assertLessEqual(float(drawn(c).get('height')), MAX_HEIGHT)


class Gauges(Checks):
    def test_errors(self):
        """Go's TestGaugeErrors."""
        def g(lo=0.0, hi=1.0, **kw) -> Chart:
            return Chart('g', 'G', [Gauge('', 0, lo, hi, **kw)])
        alone = 'cannot share a chart with'
        self.rejects([
            (g(0, 0), "mark 0 (gauge ''): min 0 is not less than max 0"), (g(100, 0), 'min 100 is not less than max 0'),
            (g(0, NAN), 'min and max must be finite'), (g(-INF, 1), 'min and max must be finite'),
            (g(0, 2e300), 'min and max must be finite'), (g(None, 1), 'min and max must be finite'),
            (g(slot=9), 'slot 9 is outside 1 to 8 (0 picks one)'), (g(css='hp'), "css name 'hp' is reserved"),
            (g(0, 10, ranges=[Range(5), Range(11)]), 'range 2 ends at 11, outside the scale from 0 to 10'),
            (g(2, 10, ranges=[Range(2)]), 'range 1 ends at 2, outside the scale from 2 to 10'),
            (Chart('g', 'G', [Gauge('g', 0, 0, 1), Rule(1)]), f"mark 1 (rule) {alone} mark 0 (gauge 'g'): a gauge is drawn alone"),
            (Chart('g', 'G', [Rule(1), Gauge('g', 0, 0, 1)]), f"mark 1 (gauge 'g') {alone} mark 0 (rule): a gauge is drawn alone"),
            (Chart('g', 'G', [Gauge('g', 0, 0, 1)] * 2), f"mark 1 (gauge 'g') {alone} mark 0 (gauge 'g'): a gauge is drawn alone"),
            (Chart('g', 'G', [Gauge('g', 0, 0, 1)], horizontal=True), 'a horizontal chart cannot draw a gauge'),
            (gauge(1, width=49), 'too small to draw a gauge'), (gauge(1, height=0), 'too small to draw a gauge'),
            (gauge(1, width=50, height=50), None),
        ])

    def test_readings(self):
        """Go's TestGaugeReading: every state's title, table, description and
        marks, and what is read without a pointer."""
        scale, d = 'Scale 0% to 100%', '– no data'
        for name, v, t, rs, reading, cells, desc, arc, line in (
                ('in a range', 72, 80, LOAD, f'72%; Target 80%; Range Good; {scale}', '72%|80%|Good|0% to 100%',
                 '72% on a scale of 0% to 100%. Target 80%. Range: Good (50–80%).', 1, 1),
                ('on an end', 50, 50, LOAD, f'50%; Target 50%; Range Low; {scale}', '50%|50%|Low|0% to 100%',
                 '50% on a scale of 0% to 100%. Target 50%. Range: Low (0–50%).', 1, 1),
                ('no target', 72, None, LOAD, f'72%; Range Good; {scale}', '72%|Good|0% to 100%',
                 '72% on a scale of 0% to 100%. Range: Good (50–80%).', 1, 0),
                ('bare', 72, INF, [], f'72%; {scale}', '72%|0% to 100%', '72% on a scale of 0% to 100%.', 1, 0),
                ('unlabelled', 72, 1e301, [Range(50), Range(80)], f'72%; Range 50–80%; {scale}', '72%|50–80%|0% to 100%',
                 '72% on a scale of 0% to 100%. Range: 50–80%.', 1, 0),
                ('past the ranges', 90, None, [Range(50), Range(80, 'Good')], f'90%; Range above Good; {scale}',
                 '90%|above Good|0% to 100%', '90% on a scale of 0% to 100%. Range: above Good.', 1, 0),
                ('above', 130, 120, LOAD, f'130%; Target 120%; Range above the scale; {scale}', '130%|120%|above the scale|0% to 100%',
                 '130% on a scale of 0% to 100%. Target 120%. Range: above the scale.', 1, 0),
                ('below', -4, -2, LOAD, f'−4%; Target −2%; Range below the scale; {scale}', '−4%|−2%|below the scale|0% to 100%',
                 '−4% on a scale of 0% to 100%. Target −2%. Range: below the scale.', 0, 0),
                ('at min', 0, 0, [], f'0%; Target 0%; {scale}', '0%|0%|0% to 100%', '0% on a scale of 0% to 100%. Target 0%.', 0, 1),
                ('missing', None, 80, LOAD, 'no data', '|'.join([d] * 4), 'on a scale of 0% to 100%. No data. Target 80%.', 0, 1)):
            with self.subTest(name):
                c = gauge(v, t, rs)
                root = self.check(c)
                hit, = with_class(root, 'hp-hit')
                self.assertEqual((hit[0].text, hit.get('id')), (f'CPU: {reading}', f'g-e-{fnv1a("CPU")}'))
                self.assertEqual('|'.join(''.join(td.itertext()) for td in ET.fromstring(render(c)[1]).iter('td')), cells)
                self.assertEqual(description(root), 'Gauge: CPU ' + desc)
                self.assertEqual(len(with_class(root, 'hp-gauge-value')), arc)
                keyed = [el.tag.removeprefix(SVG) for el in with_class(root, 'hp-target')]
                self.assertEqual(sorted(keyed), ['path', 'rect'] * line)
                self.assertEqual(len(with_class(root, 'hp-empty')), int(v is None))
                seen = [] if v is None else [*re.findall(r'; Range ([^;]+)', reading), reading.split(';')[0]]
                self.assertEqual(texts(root, 'hp-gauge-label'), seen)
                self.assertNotIn('hp-anim', root.get('class').split())

    def test_names(self):
        """Go's TestGaugeNames: the name, else the y label, else Series 1,
        with the key of what it is."""
        for name, label, want, key in (('CPU', 'Load', 'CPU', 'CPU'), ('', 'Load', 'Load', 'Load'), (None, '', 'Series 1', '#0'),
                                       ('<b>', '', '<b>', '<b>')):
            with self.subTest(name=name, label=label):
                root = self.check(Chart('n', 'N', [Gauge(name, 1, 0, 2)], y_label=label))
                g, = with_class(root, 'hp-series')
                self.assertEqual((g.get('data-hp-series'), g.get('id')), (want, f'n-s-{fnv1a(key)}'))
                self.assertEqual(tips(root)['rows'][0]['t'], want)

    def test_sizes(self):
        """Go's TestGaugeSizes: the arc and its targets inside the chart,
        in the same place whatever the value, and every label too."""
        long = [Range(50, 'Well within what the machine was bought for'), Range(100, 'Over')]
        for w, h in ((640, 320), (320, 240), (320, 120), (200, 480), (120, 90), (50, 50)):
            for unit in ('%', ' requests per second'):
                places = set()
                for v in (0, 12.5, 100, 123456789, None):
                    with self.subTest(w=w, h=h, v=v, unit=unit):
                        root = self.check(gauge(v, 60, long, width=w, height=h, unit=unit))
                        places.add((root.get('data-hp-plot'), with_class(root, 'hp-hit')[0].get('d')))
                        left, top, right, bottom = plot(root)
                        self.assertTrue(0 <= left < right <= w and 0 <= top < bottom <= h, plot(root))
                        for el in with_class(root, 'hp-labels')[0]:
                            self.assertTrue(0 <= float(el.get('x')) <= w and 0 <= float(el.get('y')) <= h)
                self.assertEqual(len(places), 1)

    def test_wire_text(self):
        """A lone surrogate in the unit or the format's text is U+FFFD in the
        range and the scale too, so that the title, the row and the table
        agree (spec §3.5, §3.8)."""
        plain = [Range(1), Range(2)]
        for name, c, want in (
            ('unit', Chart('g', 'G', [Gauge('n', 1.5, 0, 2, plain, 1.7)], unit='\ud800'),
             'n: 1.5\ufffd; Target 1.7\ufffd; Range 1–2\ufffd; Scale 0\ufffd to 2\ufffd'),
            ('format', Chart('g', 'G', [Gauge('n', 1.5, 0, 2, plain, format=lambda v: '\ud800x')]),
             'n: \ufffdx; Range \ufffdx–\ufffdx; Scale \ufffdx to \ufffdx'),
        ):
            with self.subTest(name):
                root = self.check(c)
                self.assertEqual(reading(tips(root)['rows'][0]), want)
                self.assertEqual(with_class(root, 'hp-hit')[0][0].text, want)

    def test_arcs(self):
        """The value's arc ends at the value's place on the half circle, and
        the target's line crosses the ring at its own."""
        for v, t in ((25, 75), (50, 50), (99, 1), (100, 0)):
            with self.subTest(v=v, t=t):
                root = self.check(gauge(v, t))
                left, top, right, bottom = plot(root)
                cx, r = (left + right) / 2, (right - left) / 2
                x, y = tips(root)['pts'][0]
                turn = math.atan2(bottom - y, cx - x) / math.pi
                self.assertAlmostEqual(turn, v / 100, delta=0.01)
                self.assertLess(math.hypot(x - cx, y - bottom), r)
                line = [el for el in with_class(root, 'hp-target') if el.tag == SVG + 'path'][0]
                self.assertEqual(line.get('id'), f'g-t-{fnv1a("CPU")}-{fnv1a("CPU")}')
                ends = [tuple(float(n) for n in p.split(',')) for p in re.split('[ML]', line.get('d'))[1:]]
                for x, y in ends:
                    self.assertAlmostEqual(math.atan2(bottom - y, cx - x) / math.pi, t / 100, delta=0.01)
                self.assertGreater(math.hypot(ends[1][0] - cx, ends[1][1] - bottom), r)

    def test_track(self):
        """Go's TestGaugeTrack: the track is what no range covers."""
        for rs, n in (([], 1), ([Range(60)], 1), (LOAD, 0)):
            self.assertEqual(len(with_class(self.check(gauge(5, None, rs)), 'hp-gauge-track')), n)


if __name__ == '__main__':
    unittest.main()
