"""Tests of hpcheck.py: it passes every reference fixture, and it is not
vacuous: each mutation of a valid chart, table, fixture output or server
must be reported, with the right section of spec/spec.md.

    python3 -m unittest discover spec/hpcheck

Standard library only. The server tests run a small fake hx-plot server
in a thread (and once through --spawn, in a child process).
"""

from __future__ import annotations

import contextlib
import io
import json
import os
import re
import shutil
import socket
import subprocess
import sys
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from unittest import mock
from urllib.parse import parse_qs, urlsplit

import hpcheck

HERE = os.path.dirname(os.path.abspath(__file__))
FIX = hpcheck.FIXTURES


def read(*parts: str) -> bytes:
    with open(os.path.join(FIX, *parts), 'rb') as f:
        return f.read()


CHART = read('line-time', 'chart.svg')
TABLE = read('line-time', 'table.html')


def run(*argv: str) -> tuple[int, str]:
    """hpcheck's exit status and output."""
    out = io.StringIO()
    with contextlib.redirect_stdout(out), contextlib.redirect_stderr(out):
        code = hpcheck.main(list(argv))
    return code, out.getvalue()


class ParseTest(unittest.TestCase):
    def test_selectors(self):
        root = hpcheck.parse_xml(CHART)
        self.assertEqual(len(hpcheck.query(root, 'g.hp-marks > g.hp-series')), 1)
        self.assertEqual(len(hpcheck.query(root, 'svg > title')), 1)
        self.assertEqual(len(hpcheck.query(root, '*[data-hp-series="p50"]')), 1)
        self.assertEqual(hpcheck.query(root, 'g#lt-s-2e119f3a')[0].get('data-hp-series'), 'p50')
        self.assertEqual(hpcheck.query(root, 'g.hp-hover metadata')[0].name, 'metadata')
        for bad in ('', '> g', 'g >', 'g[x=y]', 'g.', '#', 'g[x="y"'):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                hpcheck.parse_selector(bad)

    def test_html_table(self):
        """An HTML5 table that is not XML still parses."""
        root = hpcheck.parse_table(b'<table id="t"><tr><td>a<br>b&nbsp;</td></tr></table>')
        self.assertEqual(root.get('id'), 't')
        self.assertEqual(hpcheck.query(root, 'td')[0].text(), 'ab\xa0')

    def test_value_forms(self):
        self.assertIsNotNone(hpcheck.time_key_ms('2026-03-03T14:10:00Z'))
        self.assertEqual(hpcheck.time_key_ms('1970-01-01T00:00:00.25Z'), 250)
        for bad in ('2026-03-03T14:10:00.000Z', '2026-03-03T14:10:00+00:00', '2026-02-30T00:00:00Z',
                    '0000-01-01T00:00:00Z', '2026-03-03t14:10:00z', '2026-03-03T14:10:60Z'):
            with self.subTest(bad=bad):
                self.assertIsNone(hpcheck.time_key_ms(bad))
        self.assertEqual([hpcheck.number(v) for v in (24.0, 0.1 + 0.2, 1e21, -1e-7)],
                         ['24', '0.30000000000000004', '1e+21', '-1e-7'])


class SpecTest(unittest.TestCase):
    """The universal checks, on the line-time reference and mutations of it
    (the cases of the Go reference's TestSpecCheckCatchesViolations)."""

    def test_reference_passes(self):
        self.assertEqual(hpcheck.check_spec(CHART, TABLE), [])

    def mutated(self, doc: bytes, old: str, new: str) -> bytes:
        self.assertIn(old.encode(), doc)
        return doc.replace(old.encode(), new.encode(), 1)

    def test_chart_mutations(self):
        for name, old, new, section in [
            ('raw CR', '<title id="lt-title">Latency', '<title id="lt-title">Lat\rency', '§3.1'),
            ('not XML', '</title>', '', '§3.1'),
            ('no data-hp', ' data-hp="1"', '', '§3.2'),
            ('version', 'data-hp="1"', 'data-hp=""', '§3.2'),
            ('viewBox', 'viewBox="0 0 240 120"', 'viewBox="0 0 -240 120"', '§3.2'),
            ('duplicate id', 'id="lt-s-2e119f3a"', 'id="lt-title"', '§4.1'),
            ('foreign id', 'id="lt-s-2e119f3a"', 'id="other"', '§4.1'),
            ('style', '<g class="hp-hover"', '<g style="x" class="hp-hover"', '§3.6'),
            ('on* attribute', '<g class="hp-hover"', '<g onclick="x()" class="hp-hover"', '§3.6'),
            ('javascript: link', '<g class="hp-hover"',
             '<a href="javascript:x()"><text>x</text></a><g class="hp-hover"', '§3.6'),
            ('external image', '<g class="hp-hover"', '<image href="https://x.example/i.png"/><g class="hp-hover"',
             '§3.6'),
            ('external use', '<g class="hp-hover"', '<use xlink:href="https://x.example/s.svg#a"/><g class="hp-hover"',
             '§3.6'),
            ('external paint', 'class="hp-hover"', 'fill="url(https://x.example/f)" class="hp-hover"', '§3.6'),
            ('url() to no id', 'clip-path="url(#lt-clip)"', 'clip-path="url(#lt-nope)"', '§3.6'),
            ('quoted external paint', 'class="hp-hover"', 'fill="url(\'https://x.example/f\')" class="hp-hover"',
             '§3.6'),
            ('relative src', '<g class="hp-hover"', '<g src="i.png"/><g class="hp-hover"', '§3.6'),
            ('unclosed url()', 'clip-path="url(#lt-clip)"', 'clip-path="url(#lt-clip"', '§3.6'),
            ('style element @import', '<g class="hp-hover"',
             '<style>@import url(https://x.example/a.css);</style><g class="hp-hover"', '§3.6'),
            ('style element external url()', '<g class="hp-hover"',
             '<style>.hp{background:url(https://x.example/b.png)}</style><g class="hp-hover"', '§3.6'),
            ('SMIL set of href', '<g class="hp-hover"',
             '<a href="#lt"><set attributeName="href" to="javascript:x()"/><text>x</text></a><g class="hp-hover"',
             '§3.6'),
            ('SMIL animate of href', '<g class="hp-hover"',
             '<a href="#lt"><animate attributeName="href" values="javascript:x()"/><text>x</text></a>'
             '<g class="hp-hover"', '§3.6'),
            ('SMIL animateTransform', '<g class="hp-hover"',
             '<animateTransform attributeName="transform"/><g class="hp-hover"', '§3.6'),
            ('external cursor', 'class="hp-hover"', 'cursor="url(https://x.example/c.cur), auto" class="hp-hover"',
             '§3.6'),
            ('external url() in any attribute', 'class="hp-hover"',
             'x-paint="url(https://x.example/f)" class="hp-hover"',
             '§3.6'),
            ('lowercased SVG element', '<g class="hp-hover"', '<lineargradient id="lt-g"/><g class="hp-hover"',
             '§3.1'),
            ('lowercased SVG attribute', 'viewBox="0 0 240 120"', 'viewbox="0 0 240 120"', '§3.1'),
            ('uppercase attribute', 'class="hp-hover"', 'CLASS="hp-hover"', '§3.1'),
            ('second url() external', 'clip-path="url(#lt-clip)"',
             'clip-path="url(#lt-clip) url(https://x.example/c)"', '§3.6'),
            ('transform on a tick', '<text class="hp-tick"', '<text transform="rotate(-45)" class="hp-tick"', '§3.3'),
            ('transform on a series', 'class="hp-series hp-s1"', 'transform="scale(2)" class="hp-series hp-s1"',
             '§3.3'),
            ('two slots', 'class="hp-series hp-s1"', 'class="hp-series hp-s1 hp-s2"', '§3.3'),
            ('focus ring', '<metadata', '<circle class="hp-focus"/><metadata', '§3.3'),
            ('active mark', '<metadata', '<circle data-hp-active=""/><metadata', '§3.3'),
            ('number form', 'data-hp-plot="24 8 228 98"', 'data-hp-plot="24.0 8 228 98"', '§1.1'),
            ('rounded domain', 'data-hp-y="linear 40 46"', 'data-hp-y="linear 40.0 46"', '§1.1'),
            ('reversed domain', 'data-hp-y="linear 40 46"', 'data-hp-y="linear 46 40"', '§4.2'),
            ('missing key', '"k":"2026-03-03T14:10:00Z",', '', '§4.3'),
            ('key outside domain', '"k":"2026-03-03T14:10:00Z"', '"k":"2026-03-03T15:10:00Z"', '§3.5'),
            ('non-canonical key', '"k":"2026-03-03T14:10:00Z"', '"k":"2026-03-03T14:10:00.000Z"', '§1.1'),
            ('raw < in metadata', '"k":"2026-03-03T14:10:00Z"', '"k":"2026-03-03T14:10:00Z","x":"\\u003c"', None),
            ('bad JSON', '"k":"2026-03-03T14:10:00Z"', '"k":2026', '§3.5'),
            ('NaN in JSON', '"bw":0', '"bw":NaN', '§3.5'),
        ]:
            with self.subTest(name=name):
                bad = self.mutated(CHART, old, new)
                v = hpcheck.check_spec(bad, TABLE)
                if section is None:
                    self.assertEqual(v, [], 'a \\u003c escape is fine')
                    continue
                self.assertTrue(any(m.startswith(section) for m in v), f'{name}: {v}')

    def test_internal_references(self):
        """§3.6: references to ids inside the chart are fine (the cases of
        the Go reference's TestSpecCheckExternalReferences)."""
        for name, old, new in [
            ('use of an id', '<g class="hp-hover"', '<use href="#lt-clip"/><g class="hp-hover"'),
            ('quoted url() to an id', 'clip-path="url(#lt-clip)"', 'clip-path="url(&quot;#lt-clip&quot;)"'),
            ('spaced URL() to an id', 'clip-path="url(#lt-clip)"', 'clip-path="URL( #lt-clip )"'),
            ('plain paint', '<g class="hp-hover"', '<g fill="currentColor" class="hp-hover"'),
            ('style element with url() to an id', '<g class="hp-hover"',
             '<style>.hp-line{stroke:url(#lt-clip)}</style><g class="hp-hover"'),
            ('a series named url()', 'data-hp-series="p50"', 'data-hp-series="url(https://x.example/)"'),
            ('a label naming url()', '<g class="hp-hover"', '<g aria-label="url(x)" class="hp-hover"'),
        ]:
            with self.subTest(name=name):
                v = hpcheck.check_spec(self.mutated(CHART, old, new), TABLE)
                self.assertEqual([m for m in v if m.startswith('§3.6')], [], name)

    def test_names_as_the_html_parser_reads_them(self):
        """§3.6 compares names the way the HTML parser does: inlined in a
        page, <SCRIPT> is a live script, STYLE= a style attribute and HREF=
        a link, whatever XML makes of them. Each such name is also not the
        canonical spelling, which the two parsers read differently (§3.1)."""
        for name, old, new in [
            ('SCRIPT', '<g class="hp-hover"', '<SCRIPT>x()</SCRIPT><g class="hp-hover"'),
            ('HREF', '<g class="hp-hover"', '<a HREF="javascript:x()"><text>x</text></a><g class="hp-hover"'),
            ('xlink:HREF', '<g class="hp-hover"', '<use xlink:HREF="https://x.example/s.svg#a"/><g class="hp-hover"'),
            ('STYLE', '<g class="hp-hover"', '<g STYLE="fill:red" class="hp-hover"'),
            ('FOREIGNOBJECT', '<g class="hp-hover"', '<FOREIGNOBJECT></FOREIGNOBJECT><g class="hp-hover"'),
            ('foreignobject', '<g class="hp-hover"', '<foreignobject></foreignobject><g class="hp-hover"'),
            ('ONCLICK', '<g class="hp-hover"', '<g ONCLICK="x()" class="hp-hover"'),
            ('SET', '<g class="hp-hover"', '<a href="#lt"><SET attributeName="href" to="javascript:x()"/></a>'
                                          '<g class="hp-hover"'),
            ('FILL url()', 'class="hp-hover"', 'FILL="url(https://x.example/f)" class="hp-hover"'),
        ]:
            with self.subTest(name=name):
                v = hpcheck.check_spec(self.mutated(CHART, old, new), TABLE)
                self.assertTrue(any(m.startswith('§3.6') for m in v), f'{name}: {v}')
                self.assertTrue(any(m.startswith('§3.1') for m in v), f'{name}: {v}')
        # The canonical camelCase spellings are what the HTML parser keeps.
        ok = self.mutated(CHART, '<g class="hp-hover"',
                          '<linearGradient id="lt-g" gradientUnits="userSpaceOnUse"/><g class="hp-hover"')
        self.assertEqual(hpcheck.check_spec(ok, TABLE), [])

    def test_author_classes(self):
        """§3.3: a series group may carry author classes after hp-series and
        hp-s{N}; a second hp-sN among them is a second slot."""
        ok = self.mutated(CHART, 'class="hp-series hp-s1"', 'class="hp-series hp-s1 team-tor rival"')
        self.assertEqual(hpcheck.check_spec(ok, TABLE), [])
        bad = self.mutated(CHART, 'class="hp-series hp-s1"', 'class="hp-series hp-s1 team-tor hp-s3"')
        v = hpcheck.check_spec(bad, TABLE)
        self.assertTrue(any(m.startswith('§3.3') and 'has 2 hp-sN classes' in m for m in v), v)

    def test_raw_metadata_text(self):
        """§3.5: the metadata's raw text needs no XML escaping."""
        bad = self.mutated(CHART, '"k":"2026-03-03T14:10:00Z"', '"k":"2026-03-03T14:10:00Z","x":"&amp;"')
        self.assertIn("§3.5: the raw metadata text holds '&'", hpcheck.check_spec(bad, TABLE))

    def test_table_mutations(self):
        for name, old, new, section in [
            ('table id', 'id="lt-table"', 'id="x-table"', '§3.8'),
            ('row id', 'id="lt-r-f9457bc2"', 'id="lt-x-f9457bc2"', '§4.1'),
            ('duplicate row id', 'id="lt-r-f94eeddf"', 'id="lt-r-f9457bc2"', '§4.1'),
            ('row count', '</tbody>', '<tr id="lt-r-0"><th scope="row">x</th></tr></tbody>', '§3.8'),
            ('value differs', '<td>42 ms</td>', '<td>999</td>', '§3.8'),
            ('heading differs', '<th scope="row">Mar 3, 2026 2:00 PM</th>', '<th scope="row">bogus</th>', '§3.8'),
            ('extra cell', '<td>42 ms</td>', '<td>42 ms</td><td>42 ms</td>', '§3.8'),
            ('bare dash', '<td>42 ms</td>', '<td>' + hpcheck.MISSING + '</td>', '§3.8'),
            ('no caption', '<caption>Latency</caption>', '', '§3.8'),
            ('raw CR', '<caption>Latency', '<caption>Lat\rency', '§3.6'),
            ('style', '<caption>', '<caption style="x">', '§3.6'),
            ('STYLE', '<caption>', '<caption STYLE="x">', '§3.6'),
            ('SCRIPT', '<caption>', '<caption><SCRIPT>x()</SCRIPT>', '§3.6'),
        ]:
            with self.subTest(name=name):
                v = hpcheck.check_spec(CHART, self.mutated(TABLE, old, new))
                self.assertTrue(any(m.startswith(section) for m in v), f'{name}: {v}')

    def test_swapped_rows(self):
        trs = re.findall(rb'<tr id="lt-r-[^"]*">.*?</tr>', TABLE)
        swapped = TABLE.replace(trs[0] + trs[1], trs[1] + trs[0])
        self.assertNotEqual(swapped, TABLE)
        self.assertNotEqual(hpcheck.check_spec(CHART, swapped), [])

    def test_every_reference_chart_passes(self):
        for name in sorted(os.listdir(FIX)):
            for f in sorted(os.listdir(os.path.join(FIX, name))) if os.path.isdir(os.path.join(FIX, name)) else []:
                if f.endswith('.svg'):
                    with self.subTest(fixture=name, file=f):
                        table = read(name, 'table.html') if f == 'chart.svg' and os.path.exists(
                            os.path.join(FIX, name, 'table.html')) else None
                        self.assertEqual(hpcheck.check_spec(read(name, f), table), [])


def band_chart(series: list[tuple[str, str]], rows: list[tuple[str, list[str]]], links: list[str] = ()) -> bytes:
    """A minimal band chart, built by hand: series are (key, name), in slot
    order; rows are (category, values), one value per series; links are the
    ids of the path.hp-link connectors. Row and bar keys are the category."""
    n = len(rows)
    tips = {'mode': 'band', 'xs': [40 + 160 * i / max(n - 1, 1) for i in range(n)], 'bw': 30, 'top': 10,
            'bottom': 90, 'rows': [{'t': c, 'k': c, 'v': [[s + 1, series[s][1], v] for s, v in enumerate(vals)]}
                                   for c, vals in rows]}
    groups = ''.join(
        f'<g id="wf-s-{key}" class="hp-series hp-s{s + 1}" data-hp-series="{name}">'
        + ''.join(f'<path id="wf-b-{key}-{c}" class="hp-bar" d="M0,0Z"/>' for c, _ in rows)
        + (''.join(f'<path id="{lid}" class="hp-link" d="M0,0H1"/>' for lid in links) if s == 0 else '')
        + '</g>' for s, (key, name) in enumerate(series))
    return (
        '<svg xmlns="http://www.w3.org/2000/svg" id="wf" class="hp" viewBox="0 0 240 120" role="img" '
        'aria-labelledby="wf-title" aria-describedby="wf-desc" tabindex="0" data-hp="1" '
        'data-hp-plot="20 10 220 90" data-hp-x="band" data-hp-y="linear 0 150">'
        '<title id="wf-title">Cash flow</title><desc id="wf-desc">Waterfall chart.</desc>'
        '<rect class="hp-band-hl" visibility="hidden" x="20" y="10" width="30" height="80"/>'
        f'<g class="hp-marks">{groups}</g><g class="hp-hover" aria-hidden="true"><metadata class="hp-tips">'
        + json.dumps(tips, ensure_ascii=False, separators=(',', ':')) + '</metadata></g></svg>').encode()


def cell(v: str | None) -> str:
    """A table cell: the value, or the missing-value form for None."""
    if v is None:
        return '<td><span aria-hidden="true">' + hpcheck.MISSING + '</span><span class="hp-sr"> no data</span></td>'
    return f'<td>{v}</td>'


def band_table(head: str, rows: list[tuple[str, list[str | None]]]) -> bytes:
    """A table for band_chart: head is the <thead>'s rows, rows are
    (category, cells)."""
    body = ''.join(f'<tr id="wf-r-{c}"><th scope="row">{c}</th>' + ''.join(cell(v) for v in cells) + '</tr>'
                   for c, cells in rows)
    return (f'<table class="hp-table" id="wf-table"><caption>Cash flow</caption><thead>{head}</thead>'
            f'<tbody>{body}</tbody></table>').encode()


ONE_ROW_HEAD = ('<tr><th scope="col">Step</th><th scope="col" data-hp-part="Change">Change</th>'
                '<th scope="col" data-hp-part="Total">Total</th></tr>')
# A waterfall: an opening total, a rise, a fall, a skipped step (all its
# parts missing) and a closing total, which has no Change.
WF_ROWS = [('Opening', ['Total 100']), ('Q1', ['Change +30; Total 130']), ('Q2', ['Change −20; Total 110']),
           ('Q3', [hpcheck.MISSING]), ('Closing', ['Total 110'])]
WF_CELLS = [('Opening', [None, '100']), ('Q1', ['+30', '130']), ('Q2', ['−20', '110']), ('Q3', [None, None]),
            ('Closing', [None, '110'])]
WF_LINKS = ['wf-l-Opening', 'wf-l-Q1', 'wf-l-Q2']
# Three series, two with parts (A: Change and Total; B: an unlabelled main
# value, then Change) and one without (C), so a two-row header.
TWO_HEAD = ('<tr><th scope="col" rowspan="2">Step</th><th scope="colgroup" colspan="2">A</th>'
            '<th scope="col" rowspan="2">C</th><th scope="colgroup" colspan="2">B</th></tr>'
            '<tr><th scope="col" data-hp-part="Change">Change</th><th scope="col" data-hp-part="Total">Total</th>'
            '<th scope="col" data-hp-part="">Value</th><th scope="col" data-hp-part="Change">Change</th></tr>')
TWO_SERIES = [('a1', 'A'), ('c3', 'C'), ('b2', 'B')]
TWO_ROWS = [('Q1', ['Change +30; Total 130', '7', '58; Change +12']),
            ('Q2', [hpcheck.MISSING, hpcheck.MISSING, '61']),
            ('Q3', ['Total 90', '9', 'Change −3'])]
TWO_CELLS = [('Q1', ['+30', '130', '7', '58', '+12']), ('Q2', [None, None, None, '61', None]),
             ('Q3', [None, '90', '9', None, '−3'])]


class PartsTest(unittest.TestCase):
    """W2: part columns (th[data-hp-part], colgroups) are rebuilt into the
    metadata's value by joining, never by splitting (spec §3.5, §3.8), and
    connectors carry {id}-l-{xKey} ids (§4.1). The charts are built by hand,
    so this does not wait for the waterfall fixture."""

    def check(self, rows=WF_ROWS, cells=WF_CELLS, head=ONE_ROW_HEAD, series=(('5e1f', 'Cash'),), links=WF_LINKS):
        return hpcheck.check_spec(band_chart(list(series), rows, links), band_table(head, cells))

    def assertReports(self, v: list[str], want: str):
        self.assertTrue(any(want in m for m in v), f'want {want!r} in {v}')

    def test_valid(self):
        for name, kw in [
            ('single series, one header row', {}),
            ('two series with parts and one without, two header rows',
             {'rows': TWO_ROWS, 'cells': TWO_CELLS, 'head': TWO_HEAD, 'series': TWO_SERIES, 'links': []}),
            ('one series with parts under a two-row header',
             {'head': '<tr><th scope="col" rowspan="2">Step</th><th scope="colgroup" colspan="2">Cash</th></tr>'
                      '<tr><th scope="col" data-hp-part="Change">Change</th>'
                      '<th scope="col" data-hp-part="Total">Total</th></tr>'}),
            ('parts in one column: no part columns is the server\'s choice',
             {'head': '<tr><th scope="col">Step</th><th scope="col">Cash</th></tr>',
              'cells': [(c, [None if v == hpcheck.MISSING else v]) for c, (v,) in WF_ROWS]}),
            ('a row whose parts are all missing',
             {'rows': [('Q3', [hpcheck.MISSING])], 'cells': [('Q3', [None, None])], 'links': []}),
        ]:
            with self.subTest(name=name):
                self.assertEqual(self.check(**kw), [])

    def test_band_heading(self):
        """§3.5, §3.8: in mode band a row's heading t may be the server's
        words for the band (a waterfall step's heading); the table's row
        header then reads the category, the row key k. Any other header
        is reported."""
        def chart(t):
            doc = band_chart([('5e1f', 'Cash')], WF_ROWS, WF_LINKS).decode()
            return doc.replace('"t":"Q1"', f'"t":"{t}"', 1).encode()

        table = band_table(ONE_ROW_HEAD, WF_CELLS)
        self.assertEqual(hpcheck.check_spec(chart('CAR 18:15 Staal'), table), [])
        bad = table.replace(b'<th scope="row">Q1</th>', b'<th scope="row">bogus</th>', 1)
        self.assertReports(hpcheck.check_spec(chart('CAR 18:15 Staal'), bad), "is headed 'bogus'")
        # A header that reads the heading passes too: the checker cannot
        # tell the server's words from an x label, so it accepts t or k.
        words = table.replace(b'<th scope="row">Q1</th>', b'<th scope="row">CAR 18:15 Staal</th>', 1)
        self.assertEqual(hpcheck.check_spec(chart('CAR 18:15 Staal'), words), [])

    def test_join_differs(self):
        for name, cells, want in [
            ('a part cell holds another value', [('Q1', ['+30', '131'])], "holds ['Change +30; Total 131']"),
            ('a missing part cell where the value has the part', [('Q1', [None, '130'])], "holds ['Total 130']"),
            ('a part cell where the value has no such part', [('Opening', ['+0', '100'])],
             "holds ['Change +0; Total 100']"),
            ('a cell short', [('Q1', ['+30'])], 'has 1 cells after its heading, but the header has 2'),
        ]:
            with self.subTest(name=name):
                row = [r for r in WF_ROWS if r[0] == cells[0][0]]
                self.assertReports(self.check(rows=row, cells=cells, links=[]), want)
        cells = [(c, ['+30' if v == '7' else v for v in vals]) for c, vals in TWO_CELLS]  # C's 7 becomes +30
        self.assertReports(self.check(rows=TWO_ROWS, cells=cells, head=TWO_HEAD, series=TWO_SERIES, links=[]),
                           "holds ['Change +30; Total 130', '+30', '58; Change +12']")
        # An empty cell is not the missing form: B's empty main value and
        # missing Change do not join to "–".
        rows = [('Q2', [hpcheck.MISSING, hpcheck.MISSING, hpcheck.MISSING])]
        self.assertReports(self.check(rows=rows, cells=[('Q2', [None, None, None, '', None])], head=TWO_HEAD,
                                      series=TWO_SERIES, links=[]),
                           "holds ['–', '–', '']")
        self.assertEqual(self.check(rows=rows, cells=[('Q2', [None] * 5)], head=TWO_HEAD, series=TWO_SERIES,
                                    links=[]), [])

    def test_dash_inside_a_value(self):
        """A missing part is left out, never written as "–": no cells join
        to such a value, and the checker says why."""
        v = self.check(rows=[('Q2', ['Change ' + hpcheck.MISSING + '; Total 110'])], cells=[('Q2', [None, '110'])],
                       links=[])
        self.assertReports(v, "§3.5: row wf-r-Q2 value 'Change –; Total 110' writes a missing part as '–'")
        self.assertReports(v, "§3.8: row wf-r-Q2 holds ['Total 110']")
        # Nor can a cell hold the dash: that is the bare-dash rule.
        v = self.check(rows=[('Q2', ['Change ' + hpcheck.MISSING + '; Total 110'])],
                       cells=[('Q2', [hpcheck.MISSING, '110'])], links=[])
        self.assertReports(v, '§3.8: row wf-r-Q2 writes a missing value as a bare dash')
        # A dash inside a part's value is the server's formatting (an en
        # dash as a minus sign), not a missing part: cells that join to it
        # exactly pass, as they do in Go's checkSpec.
        dashed = 'Change ' + hpcheck.MISSING + '5; Total 110'
        self.assertEqual(self.check(rows=[('Q2', [dashed])], cells=[('Q2', [hpcheck.MISSING + '5', '110'])],
                                    links=[]), [])
        # A value without part columns may hold a dash (a series named
        # "min–max" is fine, and so is such a value in a plain table).
        self.assertEqual(self.check(rows=[('Q2', ['1' + hpcheck.MISSING + '5'])], cells=[('Q2', ['1–5'])],
                                    head='<tr><th scope="col">Step</th><th scope="col">Cash</th></tr>', links=[]), [])

    def test_bad_headers(self):
        part = '<th scope="col" data-hp-part="{0}">{0}</th>'
        for name, head, want in [
            ('two series\' parts under one header row',
             '<tr><th scope="col">Step</th>' + part.format('Change') + '<th scope="col">C</th>'
             + part.format('Total') + '</tr>', 'runs of part columns under a one-row header'),
            ('a part header that is not scope=col',
             '<tr><th scope="col">Step</th><th data-hp-part="Change">Change</th>' + part.format('Total') + '</tr>',
             'is not th[scope=col]'),
            ('three header rows', '<tr><th scope="col">Step</th></tr>' * 2 + '<tr><th scope="col">Step</th>'
             + part.format('Change') + part.format('Total') + '</tr>', 'has 3 header rows, want 1 or 2'),
            ('a colgroup wider than the part row',
             '<tr><th scope="col" rowspan="2">Step</th><th scope="colgroup" colspan="3">Cash</th></tr><tr>'
             + part.format('Change') + part.format('Total') + '</tr>', 'spans 3 part columns'),
            ('a colgroup without colspan',
             '<tr><th scope="col" rowspan="2">Step</th><th scope="colgroup">Cash</th></tr><tr>'
             + part.format('Change') + part.format('Total') + '</tr>', 'with a colspan of at least 1'),
            ('a first-row cell that spans one row',
             '<tr><th scope="col">Step</th><th scope="colgroup" colspan="2">Cash</th></tr><tr>'
             + part.format('Change') + part.format('Total') + '</tr>', 'neither spans both rows'),
            ('a part column without data-hp-part under a colgroup',
             '<tr><th scope="col" rowspan="2">Step</th><th scope="colgroup" colspan="2">Cash</th></tr><tr>'
             '<th scope="col">Change</th>' + part.format('Total') + '</tr>', 'under a colgroup has no data-hp-part'),
        ]:
            with self.subTest(name=name):
                self.assertReports(self.check(head=head), want)

    def test_link_ids(self):
        for lid in ('wf-l-', 'wf-x-Q1', 'wf-lQ1', 'wf-b-5e1f-Q1-l'):
            with self.subTest(id=lid):
                v = self.check(links=[lid])
                self.assertReports(v, f"§4.1: link id {lid!r} is not wf-l-{{xKey}}")
                self.assertEqual([m for m in v if not m.startswith('§4.1: link id')], [], v)


OMIT_SERIES = [('a1', 'Shots'), ('b2', 'Goals')]
OMIT_HEAD = '<tr><th scope="col">Step</th><th scope="col">Shots</th><th scope="col">Goals</th></tr>'


def omit_chart(rows: list[tuple[str, list[tuple[int, str]]]]) -> bytes:
    """band_chart over OMIT_SERIES whose rows are (category, entries), each
    entry (series index, value), so a row may leave a series out (§3.5)."""
    doc = band_chart(OMIT_SERIES, [(c, ['0'] * len(OMIT_SERIES)) for c, _ in rows]).decode()
    head, rest = doc.split('<metadata class="hp-tips">')
    body, tail = rest.split('</metadata>')
    tips = json.loads(body)
    for row, (_, entries) in zip(tips['rows'], rows):
        row['v'] = [[s + 1, OMIT_SERIES[s][1], v] for s, v in entries]
    return (head + '<metadata class="hp-tips">' + json.dumps(tips, ensure_ascii=False, separators=(',', ':'))
            + '</metadata>' + tail).encode()


class OmitTest(unittest.TestCase):
    """Modes x and band: a row MAY leave out a series with no point at its
    x (a sparse marker), keeping the others in series order; the table
    keeps the series' column, whose cell is then missing (§3.5, §3.8)."""

    ROWS = [('Q1', [(0, '5'), (1, 'goal')]), ('Q2', [(0, '6')])]
    CELLS = [('Q1', ['5', 'goal']), ('Q2', ['6', None])]

    def check(self, rows=ROWS, cells=CELLS):
        return hpcheck.check_spec(omit_chart(rows), band_table(OMIT_HEAD, cells))

    def assertReports(self, v: list[str], want: str):
        self.assertTrue(any(want in m for m in v), f'want {want!r} in {v}')

    def test_valid(self):
        for name, rows, cells in [
            ('a series left out where it is missing', self.ROWS, self.CELLS),
            ('the first series left out', [('Q1', [(1, 'goal')]), ('Q2', [(0, '6'), (1, '')])],
             [('Q1', [None, 'goal']), ('Q2', ['6', ''])]),
            ('a row with no entries', [('Q1', [(0, '5'), (1, 'goal')]), ('Q2', [])],
             [('Q1', ['5', 'goal']), ('Q2', [None, None])]),
            ('a missing value listed as well as left out', [('Q1', [(0, hpcheck.MISSING)]), ('Q2', [(0, '6')])],
             [('Q1', [None, None]), ('Q2', ['6', None])]),
        ]:
            with self.subTest(name=name):
                self.assertEqual(self.check(rows, cells), [])

    def test_violations(self):
        for name, rows, cells, want in [
            ('a left-out series whose cell holds a value', self.ROWS, [('Q1', ['5', 'goal']), ('Q2', ['6', '3'])],
             "§3.8: row wf-r-Q2 holds ['6', '3'], but its metadata row ['6', '–']"),
            # A server that pairs a short row with the columns by position:
            # the left-out series' cell dropped, or a value in the column
            # of the series before it.
            ('a short table row', self.ROWS, [('Q1', ['5', 'goal']), ('Q2', ['6'])],
             "§3.8: row wf-r-Q2 holds ['6'], but its metadata row ['6', '–']"),
            ('a value in another series\' column', [('Q1', [(0, '5'), (1, 'goal')]), ('Q2', [(1, 'goal')])],
             [('Q1', ['5', 'goal']), ('Q2', ['goal', None])],
             "§3.8: row wf-r-Q2 holds ['goal', '–'], but its metadata row ['–', 'goal']"),
            ('a cell that is neither the value nor missing', self.ROWS, [('Q1', ['5', 'goal']), ('Q2', ['7', None])],
             "§3.8: row wf-r-Q2 holds ['7', '–']"),
            ('a series listed twice', [('Q1', [(0, '5'), (0, '5')]), ('Q2', [(0, '6')])], self.CELLS,
             '§3.5: row 0 lists slot 1 twice'),
            ('more entries than series', [('Q1', [(0, '5'), (1, 'goal'), (1, 'goal')]), ('Q2', [(0, '6')])],
             self.CELLS, '§3.5: row 0 lists 3 series, want at most 2'),
            ('series order differing between rows', [('Q1', [(0, '5'), (1, 'goal')]), ('Q2', [(1, 'goal'), (0, '6')])],
             [('Q1', ['5', 'goal']), ('Q2', ['6', 'goal'])],
             '§3.5: row 1 lists slot 2 before slot 1, another row the other way round'),
        ]:
            with self.subTest(name=name):
                self.assertReports(self.check(rows, cells), want)


class SeriesOrderTest(unittest.TestCase):
    """The spec pins series order in rows (§3.5) but not the series
    groups' document order, and with sparse series no row may list every
    series: here B's group is drawn before A's, and no row relates A and
    B. A head that names each series (§3.8) fixes the columns' order;
    without names (UNNAMED), the table is checked against each order the
    rows allow."""

    SERIES = [('s', 'Shots'), ('a', 'A goals'), ('b', 'B goals')]
    HEAD = '<tr><th scope="col">Step</th>' + ''.join(f'<th scope="col">{n}</th>' for _, n in SERIES) + '</tr>'
    UNNAMED = '<tr><th scope="col">Step</th><th scope="col">Shots</th><th scope="col">Home</th><th scope="col">Away</th></tr>'
    ROWS = [('Q1', [(0, '5'), (1, 'a')]), ('Q2', [(0, '6'), (2, 'b')]), ('Q3', [(0, '7')])]
    CELLS = [('Q1', ['5', 'a', None]), ('Q2', ['6', None, 'b']), ('Q3', ['7', None, None])]

    def check(self, cells, rows=ROWS, th=HEAD):
        doc = band_chart(self.SERIES, [(c, ['0'] * len(self.SERIES)) for c, _ in rows]).decode()
        a = re.search(r'<g id="wf-s-a".*?</g>', doc).group(0)
        b = re.search(r'<g id="wf-s-b".*?</g>', doc).group(0)
        self.assertIn(a + b, doc)
        doc = doc.replace(a + b, b + a)
        head, rest = doc.split('<metadata class="hp-tips">')
        body, tail = rest.split('</metadata>')
        tips = json.loads(body)
        for row, (_, entries) in zip(tips['rows'], rows):
            row['v'] = [[s + 1, self.SERIES[s][1], v] for s, v in entries]
        chart = (head + '<metadata class="hp-tips">' + json.dumps(tips, ensure_ascii=False, separators=(',', ':'))
                 + '</metadata>' + tail).encode()
        return hpcheck.check_spec(chart, band_table(th, cells))

    def test_valid(self):
        for head in (self.HEAD, self.UNNAMED):
            with self.subTest(head=head):
                self.assertEqual(self.check(self.CELLS, th=head), [])
                # A row listing every series fixes the order, and still passes.
                rows = self.ROWS + [('Q4', [(0, '8'), (1, 'a'), (2, 'b')])]
                self.assertEqual(self.check(self.CELLS + [('Q4', ['8', 'a', 'b'])], rows, head), [])

    def test_violations(self):
        only_b = [('Q1', [(0, '5')]), ('Q2', [(0, '6'), (2, 'b')]), ('Q3', [(0, '7')])]
        full = self.ROWS + [('Q4', [(0, '8'), (1, 'a'), (2, 'b')])]
        for name, cells, rows, head, want in [
            # Paired by position, each row fits one order, but no order
            # fits both.
            ('a short row paired with the columns by position',
             [('Q1', ['5', 'a', None]), ('Q2', ['6', 'b', None]), ('Q3', ['7', None, None])], self.ROWS,
             self.HEAD, '§3.8: row wf-r-Q'),
            ('a short row paired with the columns by position, unnamed',
             [('Q1', ['5', 'a', None]), ('Q2', ['6', 'b', None]), ('Q3', ['7', None, None])], self.ROWS,
             self.UNNAMED, '§3.8: row wf-r-Q'),
            # The order [Shots, B, A] fits every row, but the head names
            # the columns.
            ('A\'s and B\'s cells swapped under kept heads',
             [('Q1', ['5', None, 'a']), ('Q2', ['6', 'b', None]), ('Q3', ['7', None, None])], self.ROWS,
             self.HEAD, '§3.8: row wf-r-Q'),
            # Only B has a point: paired by position, its value sits under
            # A's head.
            ('only the second sparse series, paired by position',
             [('Q1', ['5', None, None]), ('Q2', ['6', 'b', None]), ('Q3', ['7', None, None])], only_b,
             self.HEAD, "§3.8: row wf-r-Q2 holds ['6', 'b', '–']"),
            # The head names B before A, which the full row Q4 lists the
            # other way round, its cells following the head.
            ('a head in an order a row contradicts',
             [('Q1', ['5', None, 'a']), ('Q2', ['6', 'b', None]), ('Q3', ['7', None, None]), ('Q4', ['8', 'b', 'a'])],
             full, '<tr><th scope="col">Step</th><th scope="col">Shots</th><th scope="col">B goals</th>'
             '<th scope="col">A goals</th></tr>', '§3.8: the table head puts slot 3 before slot 2'),
            ('a wrong value', [('Q1', ['5', 'a', None]), ('Q2', ['6', None, 'b']), ('Q3', ['9', None, None])],
             self.ROWS, self.HEAD, "§3.8: row wf-r-Q3 holds ['9', '–', '–']"),
            ('columns in another order than a full row fixes',
             [('Q1', ['5', None, 'a']), ('Q2', ['6', 'b', None]), ('Q3', ['7', None, None]), ('Q4', ['8', 'b', 'a'])],
             full, self.UNNAMED, '§3.8: row wf-r-Q'),
        ]:
            with self.subTest(name=name):
                v = self.check(cells, rows, head)
                self.assertTrue(any(want in m for m in v), f'want {want!r} in {v}')

    def test_tips_entries_assertion(self):
        # The fixtures' tips "entries" (markers-time): every row's entries
        # as [name, value], a null value matching any.
        with open(os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', 'conformance', 'markers-time',
                               'chart.svg'), 'rb') as f:
            chart = f.read()
        tips = hpcheck.query(hpcheck.parse_xml(chart), 'metadata.hp-tips')[0]
        want = [[['Shots', None]], [['Shots', None], ['Goals', '']], [['Shots', None]], [['Shots', None], ['Goals', 'PP']]]
        self.assertEqual(hpcheck._check_tips_assert({'entries': want}, tips), [])
        for name, bad in [
            ('a value', [want[0], [['Shots', '5'], ['Goals', '–']], want[2], want[3]]),
            ('an entry too many', [want[0] + [['Goals', None]], want[1], want[2], want[3]]),
            ('a name', [want[0], [['Shots', None], ['Goal', '']], want[2], want[3]]),
            ('a row too few', want[:3]),
        ]:
            with self.subTest(name=name):
                errs = hpcheck._check_tips_assert({'entries': bad}, tips)
                self.assertEqual(len(errs), 1, errs)
                self.assertIn('tips entries', errs[0])
        # Wrong charts, as Go's TestTipsEntriesAssertion and the Node
        # example's render.test.mjs: each entry is [slot, name, value].
        for name, old, new in [
            ('a full row with –', '"v":[[1,"Shots","3"]]', '"v":[[1,"Shots","3"],[2,"Goals","–"]]'),
            ('– in place of an empty value', '[2,"Goals",""]', '[2,"Goals","–"]'),
            ('a null value', '[2,"Goals",""]', '[2,"Goals",null]'),
            ('an entry of two', '[1,"Shots","3"]', '[1,"Shots"]'),
        ]:
            with self.subTest(name=name):
                self.assertIn(old.encode(), chart)
                bad = hpcheck.query(hpcheck.parse_xml(chart.replace(old.encode(), new.encode(), 1)), 'metadata.hp-tips')[0]
                errs = hpcheck._check_tips_assert({'entries': want}, bad)
                self.assertTrue(any(e.startswith('tips entries') for e in errs), errs)

    def test_tips_p_assertion(self):
        # The fixtures' tips "p" (dot-keys-xy): every row's point key, in
        # order, null for a row without one; the cases of Go's
        # TestTipsPAssertion.
        with open(os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', 'conformance', 'dot-keys-xy',
                               'chart.svg'), 'rb') as f:
            chart = f.read()
        tips = hpcheck.query(hpcheck.parse_xml(chart), 'metadata.hp-tips')[0]
        want = ['ev-1', 'ev-2', None, 'ev-5', 'ev-9']
        self.assertEqual(hpcheck._check_tips_assert({'p': want}, tips), [])
        for name, bad in [
            ('a key', ['ev-1', 'ev-2', None, 'ev-4', 'ev-9']),
            ('a key for the row without one', ['ev-1', 'ev-2', '', 'ev-5', 'ev-9']),
            ('a row too few', want[:4]),
        ]:
            with self.subTest(name=name):
                errs = hpcheck._check_tips_assert({'p': bad}, tips)
                self.assertEqual(len(errs), 1, errs)
                self.assertIn('tips p', errs[0])
        for name, old, new in [
            ('a key dropped', '"p":"ev-9",', ''),
            ('an empty key written', '"t":"2","k":"2",', '"t":"2","k":"2","p":"",'),
            ('keys shifted', '"p":"ev-5"', '"p":"ev-4"'),
        ]:
            with self.subTest(name=name):
                self.assertIn(old.encode(), chart)
                bad = hpcheck.query(hpcheck.parse_xml(chart.replace(old.encode(), new.encode(), 1)), 'metadata.hp-tips')[0]
                errs = hpcheck._check_tips_assert({'p': want}, bad)
                self.assertTrue(any(e.startswith('tips p') for e in errs), errs)

    def test_point_key_rule(self):
        # A row's p (spec 3.5) is a string, and only in mode xy: the
        # mutations of Go's TestSpecCheckPointKey and the crosscheck's.
        fix = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', 'conformance')
        with open(os.path.join(fix, 'dot-keys-xy', 'chart.svg'), 'rb') as f:
            keyed = f.read()
        self.assertEqual(hpcheck.check_spec(keyed, None), [])
        for name, new, bad in [('a number', b'"p":1', True), ('null', b'"p":null', True),
                               ('an array', b'"p":["ev-1"]', True), ('an empty string', b'"p":""', False)]:
            with self.subTest(name=name):
                self.assertIn(b'"p":"ev-1"', keyed)
                errs = hpcheck.check_spec(keyed.replace(b'"p":"ev-1"', new, 1), None)
                self.assertEqual(any('p' in e and 'not a string' in e for e in errs), bad, errs)
        with open(os.path.join(fix, 'line-time', 'chart.svg'), 'rb') as f:
            line = f.read()
        old = b'"k":"2026-03-03T14:00:00Z",'
        self.assertIn(old, line)
        errs = hpcheck.check_spec(line.replace(old, old + b'"p":"e",', 1), None)
        self.assertTrue(any('has a p in mode x' in e for e in errs), errs)

    def test_tips_entry_keys_assertion(self):
        # The fixtures' tips "entryKeys" (bar-keys-band): every row's
        # entries' point keys, in order, null for an entry without one;
        # the cases of Go's TestTipsEntryKeysAssertion.
        with open(os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', 'conformance', 'bar-keys-band',
                               'chart.svg'), 'rb') as f:
            chart = f.read()
        tips = hpcheck.query(hpcheck.parse_xml(chart), 'metadata.hp-tips')[0]
        want = [['n1', 's1', None], ['n2', None, None], [None, 's3', None]]
        self.assertEqual(hpcheck._check_tips_assert({'entryKeys': want}, tips), [])
        for name, bad in [
            ('a key', [['n1', 's1', None], ['n2', None, None], [None, 's1', None]]),
            ('a key for an entry without one', [['n1', 's1', None], ['n2', '', None], [None, 's3', None]]),
            ('an entry too few', [['n1', 's1', None], ['n2', None, None], [None, 's3']]),
        ]:
            with self.subTest(name=name):
                errs = hpcheck._check_tips_assert({'entryKeys': bad}, tips)
                self.assertEqual(len(errs), 1, errs)
                self.assertIn('tips entryKeys', errs[0])
        for name, old, new in [
            ('a key dropped', '"3","n1"]', '"3"]'),
            ('a key that is a number', '"3","n1"]', '"3",1]'),
            ('an empty key written', '[3,"West","2"]', '[3,"West","2",""]'),
            ('keys swapped', '"3","n1"],[2,"South","4","s1"]', '"3","s1"],[2,"South","4","n1"]'),
        ]:
            with self.subTest(name=name):
                self.assertIn(old.encode(), chart)
                bad = hpcheck.query(hpcheck.parse_xml(chart.replace(old.encode(), new.encode(), 1)), 'metadata.hp-tips')[0]
                errs = hpcheck._check_tips_assert({'entryKeys': want}, bad)
                self.assertTrue(any(e.startswith('tips entryKeys') for e in errs), errs)

    def test_entry_key_rule(self):
        # An entry's point key (spec 3.5) is a 4th element, a non-empty
        # string, and only in modes x and band: the mutations of Go's
        # TestSpecCheckEntryKey and the crosscheck's.
        fix = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', 'conformance')
        with open(os.path.join(fix, 'bar-keys-band', 'chart.svg'), 'rb') as f:
            band = f.read()
        self.assertEqual(hpcheck.check_spec(band, None), [])
        for name, old, new, bad in [
            ('a number', b'"3","n1"]', b'"3",1]', True),
            ('null', b'"3","n1"]', b'"3",null]', True),
            ('an empty string', b'"3","n1"]', b'"3",""]', True),
            ('an array', b'"3","n1"]', b'"3",["n1"]]', True),
            ('a 5th element', b'"3","n1"]', b'"3","n1","x"]', True),
            ('a key on an entry that had none', b'[3,"West","2"]', b'[3,"West","2","w1"]', False),
        ]:
            with self.subTest(name=name):
                self.assertIn(old, band)
                errs = hpcheck.check_spec(band.replace(old, new, 1), None)
                self.assertEqual(bool(errs), bad, errs)
        with open(os.path.join(fix, 'dot-keys-xy', 'chart.svg'), 'rb') as f:
            xy = f.read()
        old = b'[1,"Shots","10"]'
        self.assertIn(old, xy)
        errs = hpcheck.check_spec(xy.replace(old, b'[1,"Shots","10","ev-1"]', 1), None)
        self.assertTrue(any('point key in mode xy' in e for e in errs), errs)

    def test_symbol_rule(self):
        # The d of a dot drawn as a symbol (spec 3.3): the mutations of
        # Go's TestSpecCheckSymbols and the crosscheck's.
        with open(os.path.join(FIX, 'dot-symbols-xy', 'chart.svg'), encoding='utf-8') as f:
            good = f.read()
        self.assertEqual(hpcheck.check_spec(good.encode(), None), [])
        for name, pat, new, bad in [
            ('the outline alone', r'^M[^M]*', '', True),
            ('the centre alone', r'^(M[^M]*).*', r'\1', True),
            ('the centre elsewhere', 'H', 'H1', True),
            ("the middle's y elsewhere", 'V', 'V1', True),
            ('no V', r'V[^M]*', '', True),
            ('relative lines', 'L', 'l', True),
            ('an open outline', r'Z$', '', True),
            ('a curve', r'Z$', 'Q1,1,2,2Z', True),
            ('an exponent', r'Z$', 'L1e1,2Z', True),
            ('two corners', r'(M[^M]*M[^L]*L[^L]*).*', r'\1Z', True),
            ('implicit lines', 'L', ' ', True),
            ('spaces for commas', ',', ' ', False),
            ('spaces between commands', r'([HVMLZ])', r' \1 ', False),
            ('two outlines', r'$', 'M1,1L2,1L2,2Z', False),
        ]:
            with self.subTest(name=name):
                chart = re.sub(r'(<path class="hp-dot[^"]*" d=")([^"]*)',
                               lambda m: m.group(1) + re.sub(pat, new, m.group(2)), good)
                self.assertNotEqual(chart, good)
                errs = hpcheck.check_spec(chart.encode(), None)
                self.assertEqual(any(e.startswith('§3.3') and ' d ' in e for e in errs), bad, errs)

    def test_keyorder_rule(self):
        # The payload's ko (spec 3.5) is "y" or "y-desc", and only in mode
        # xy: the mutations of Go's TestSpecCheckKeyOrder and the
        # crosscheck's.
        fix = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', 'conformance')
        with open(os.path.join(fix, 'keyorder-xy', 'chart.svg'), 'rb') as f:
            ordered = f.read()
        with open(os.path.join(fix, 'keyorder-xy', 'table.html'), 'rb') as f:
            table = f.read()
        self.assertEqual(hpcheck.check_spec(ordered, table), [])
        old = b',"ko":"y-desc"'
        self.assertIn(old, ordered)
        for name, new, bad in [('y', b',"ko":"y"', False), ('escaped', b',"ko":"\\u0079"', False), ('none', b'', False),
                               ('x', b',"ko":"x"', True), ('empty', b',"ko":""', True),
                               ('upper case', b',"ko":"Y-DESC"', True), ('a number', b',"ko":1', True),
                               ('null', b',"ko":null', True), ('an array', b',"ko":["y"]', True)]:
            with self.subTest(name=name):
                errs = hpcheck.check_spec(ordered.replace(old, new, 1), table)
                self.assertEqual(any('ko' in e for e in errs), bad, errs)
        with open(os.path.join(fix, 'line-time', 'chart.svg'), 'rb') as f:
            line = f.read()
        self.assertIn(b'{"mode":"x",', line)
        errs = hpcheck.check_spec(line.replace(b'{"mode":"x",', b'{"mode":"x","ko":"y",', 1), None)
        self.assertTrue(any('ko in mode x' in e for e in errs), errs)

    def test_log_rule(self):
        # A log domain (spec 4.2) is positive and ascending, and row keys
        # map through its logarithm: the mutations of Go's
        # TestSpecCheckLog and the crosscheck's.
        fix = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', 'conformance')
        for name, muts in {
            'log-y': [('kind', b'"log 1 1000"', b'"log2 1 1000"'), ('from zero', b'"log 1 1000"', b'"log 0 1000"'),
                      ('negative', b'"log 1 1000"', b'"log -1 1000"'), ('reversed', b'"log 1 1000"', b'"log 1000 1"'),
                      ('no domain', b'"log 1 1000"', b'"log"')],
            'log-x': [('from zero', b'"log 1 1000"', b'"log 0 1000"'), ('reversed', b'"log 1 1000"', b'"log 1000 1"'),
                      ('number form', b'"log 1 1000"', b'"log 1.0 1000"'), ('other domain', b'"log 1 1000"', b'"log 1 2000"'),
                      ('linear', b'"log 1 1000"', b'"linear 1 1000"'),
                      ('equal logarithms', b'"log 1 1000"', b'"log 1000 1000.0000000000001"'), ('a key past the domain', b'"k":"1000"', b'"k":"1001"'),
                      ('a key of zero', b'"k":"1"', b'"k":"0"'), ('a negative key', b'"k":"1"', b'"k":"-1"'),
                      ('a key elsewhere', b'"k":"10"', b'"k":"11"'), ('a key form', b'"k":"10"', b'"k":"10.0"')],
        }.items():
            with open(os.path.join(fix, name, 'chart.svg'), 'rb') as f:
                chart = f.read()
            self.assertEqual(hpcheck.check_spec(chart, None), [])
            for what, old, new in muts:
                with self.subTest(fixture=name, name=what):
                    self.assertIn(old, chart)
                    self.assertNotEqual(hpcheck.check_spec(chart.replace(old, new, 1), None), [])

    def test_tips_ko_assertion(self):
        # The fixtures' tips "ko" (keyorder-xy): the payload's keyboard
        # order, present and equal; the cases of Go's TestTipsKoAssertion.
        with open(os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', 'conformance', 'keyorder-xy',
                               'chart.svg'), 'rb') as f:
            chart = f.read()
        tips = hpcheck.query(hpcheck.parse_xml(chart), 'metadata.hp-tips')[0]
        self.assertEqual(hpcheck._check_tips_assert({'ko': 'y-desc'}, tips), [])
        for name, doc, want in [
            ('another order', chart, 'y'),
            ('x for the default', chart, 'x'),
            ('ko dropped', chart.replace(b',"ko":"y-desc"', b'', 1), 'y-desc'),
            ('ko changed', chart.replace(b'"ko":"y-desc"', b'"ko":"y"', 1), 'y-desc'),
        ]:
            with self.subTest(name=name):
                bad = hpcheck.query(hpcheck.parse_xml(doc), 'metadata.hp-tips')[0]
                errs = hpcheck._check_tips_assert({'ko': want}, bad)
                self.assertTrue(any(e.startswith('tips ko') for e in errs), errs)

    def test_many_sparse_series(self):
        # One series in every row and seven sparse ones, never two in a
        # row, drawn in reverse: 5,040 orders keep the rows' pairs, and the
        # search finds the one the table fits without trying them all.
        series = [('s', 'Shots')] + [(f'm{i}', f'M{i}') for i in range(1, 8)]
        rows = [(f'Q{i}', [(0, str(i)), (i, f'g{i}')]) for i in range(1, 8)]
        cells = [(f'Q{i}', [str(i)] + [f'g{i}' if j == i else None for j in range(1, 8)]) for i in range(1, 8)]
        doc = band_chart(series, [(c, ['0'] * len(series)) for c, _ in rows]).decode()
        groups = re.findall(r'<g id="wf-s-.*?</g>', doc)
        self.assertEqual(len(groups), 8)
        doc = doc.replace(''.join(groups), groups[0] + ''.join(reversed(groups[1:])))
        head, rest = doc.split('<metadata class="hp-tips">')
        body, tail = rest.split('</metadata>')
        tips = json.loads(body)
        for row, (_, entries) in zip(tips['rows'], rows):
            row['v'] = [[s + 1, series[s][1], v] for s, v in entries]
        chart = (head + '<metadata class="hp-tips">' + json.dumps(tips, ensure_ascii=False, separators=(',', ':'))
                 + '</metadata>' + tail).encode()
        # A head that names the markers fixes the order; one that does not
        # leaves it to the search.
        for heads in ([n for _, n in series], ['Shots'] + [f'Marker {i}' for i in range(1, 8)]):
            th = '<tr><th scope="col">Step</th>' + ''.join(f'<th scope="col">{n}</th>' for n in heads) + '</tr>'
            with self.subTest(heads=heads):
                self.assertEqual(hpcheck.check_spec(chart, band_table(th, cells)), [])
                # Swap two markers' cells in one row: no order fits.
                bad = [(c, [v[0], v[2], v[1]] + v[3:]) if c == 'Q1' else (c, v) for c, v in cells]
                v = hpcheck.check_spec(chart, band_table(th, bad))
                self.assertTrue(any('§3.8: row wf-r-' in m for m in v), v)


def hp_chart(cid: str, x: str, y: str, marks: str, hover: str, tips: dict, before: str = '') -> bytes:
    """A chart root around hand-built marks: x and y are data-hp-x and
    data-hp-y, hover is what g.hp-hover holds before the metadata, before
    what comes ahead of g.hp-marks (a band chart's rect.hp-band-hl)."""
    return (
        f'<svg xmlns="http://www.w3.org/2000/svg" id="{cid}" class="hp" viewBox="0 0 240 120" role="img" '
        f'aria-labelledby="{cid}-title" aria-describedby="{cid}-desc" tabindex="0" data-hp="1" '
        f'data-hp-plot="20 10 220 90" data-hp-x="{x}" data-hp-y="{y}">'
        f'<title id="{cid}-title">Chart</title><desc id="{cid}-desc">A chart.</desc>{before}'
        f'<g class="hp-marks">{marks}</g><g class="hp-hover" aria-hidden="true">{hover}<metadata class="hp-tips">'
        + json.dumps(tips, ensure_ascii=False, separators=(',', ':')) + '</metadata></g></svg>').encode()


def hp_table(cid: str, head: str, rows: list[tuple[str, str, list[str | None]]]) -> bytes:
    """A chart's table: head is the <thead>'s rows, rows are (rowKey,
    heading, cells)."""
    body = ''.join(f'<tr id="{cid}-r-{k}"><th scope="row">{t}</th>' + ''.join(cell(v) for v in cells) + '</tr>'
                   for k, t, cells in rows)
    return (f'<table class="hp-table" id="{cid}-table"><caption>Chart</caption><thead>{head}</thead>'
            f'<tbody>{body}</tbody></table>').encode()


# A box plot (W3): two series over two categories, A from samples (R-7
# quartiles of 1..9 and 40, which is beyond the upper fence, so an
# outlier; its "us" sample is empty) and B from stats, which carry no
# outliers or counts. Each series' parts get a colgroup. Series are (key,
# name, part labels); rows are (category, per series (value, part cells,
# outliers)).
BOX_SERIES = [('ab12', 'Latency', ['Low', 'Q1', 'Median', 'Q3', 'High', 'Outliers', 'n']),
              ('cd34', 'Budget', ['Low', 'Q1', 'Median', 'Q3', 'High'])]
BOX_ROWS = [
    ('eu', [('Low 1; Q1 3.25; Median 5.5; Q3 7.75; High 9; Outliers 1 (40); n 10',
             ['1', '3.25', '5.5', '7.75', '9', '1 (40)', '10'], ['40']),
            ('Low 2; Q1 4; Median 5; Q3 7; High 9', ['2', '4', '5', '7', '9'], [])]),
    ('us', [(hpcheck.MISSING, [None] * 7, []),
            ('Low 1; Q1 2; Median 3; Q3 4; High 5', ['1', '2', '3', '4', '5'], [])]),
]


def box_chart() -> bytes:
    """BOX_ROWS drawn: per drawn box a path.hp-box, its path.hp-median and
    an id-less circle.hp-outlier per outlier; a missing box draws nothing."""
    tips = {'mode': 'band', 'xs': [70, 170], 'bw': 60, 'top': 10, 'bottom': 90,
            'rows': [{'t': c, 'k': c, 'v': [[s + 1, BOX_SERIES[s][1], per[s][0]] for s in range(len(BOX_SERIES))]}
                     for c, per in BOX_ROWS]}
    marks = ''
    for s, (key, name, _) in enumerate(BOX_SERIES):
        marks += f'<g id="bx-s-{key}" class="hp-series hp-s{s + 1}" data-hp-series="{name}">'
        for c, per in BOX_ROWS:
            v, _, outliers = per[s]
            if v == hpcheck.MISSING:
                continue
            marks += (f'<path id="bx-b-{key}-{c}" class="hp-box" d="M0,0H1V1H0Z"><title>{name} · {c}: {v}</title>'
                      f'</path><path id="bx-m-{key}-{c}" class="hp-median" d="M0,0H1"/>')
            marks += ''.join(f'<circle class="hp-outlier" cx="1" cy="1" r="2"><title>{name} · {c}: outlier {o}'
                             '</title></circle>' for o in outliers)
        marks += '</g>'
    return hp_chart('bx', 'band', 'linear 0 45', marks, '', tips,
                    '<rect class="hp-band-hl" visibility="hidden" x="20" y="10" width="100" height="80"/>')


def box_table() -> bytes:
    head = ('<tr><th scope="col" rowspan="2">Region</th>'
            + ''.join(f'<th scope="colgroup" colspan="{len(parts)}">{name}</th>' for _, name, parts in BOX_SERIES)
            + '</tr><tr>'
            + ''.join(f'<th scope="col" data-hp-part="{p}">{p}</th>' for _, _, parts in BOX_SERIES for p in parts)
            + '</tr>')
    return hp_table('bx', head, [(c, c, [v for _, cells, _ in per for v in cells]) for c, per in BOX_ROWS])


# A candlestick on time x (W3, mode x): a candle series and a line (a
# moving average) as a plain column. Rows are (key id, x key, heading,
# candle value, candle part cells, line value); the third candle is
# missing. Candle ids use the short keys; an overscan candle (k0, left of
# the domain) is drawn without a row, as on a sliding window.
CANDLE_PARTS = ['Open', 'High', 'Low', 'Close', 'Change']
CANDLE_ROWS = [
    ('k1', '2026-03-03T14:01:00Z', '14:01', 'Open 10; High 12; Low 9; Close 11.5; Change +1.5',
     ['10', '12', '9', '11.5', '+1.5'], '10.5'),
    ('k2', '2026-03-03T14:02:00Z', '14:02', 'Open 11.5; High 11.5; Low 10; Close 10.2; Change −1.3',
     ['11.5', '11.5', '10', '10.2', '−1.3'], '10.8'),
    ('k3', '2026-03-03T14:03:00Z', '14:03', hpcheck.MISSING, [None] * 5, '10.9'),
]
CANDLE_DOMAIN = ('2026-03-03T14:00:00Z', '2026-03-03T14:04:00Z')


def candle_chart(rows=CANDLE_ROWS, ohlc: bool = False) -> bytes:
    """rows drawn on time x: a path.hp-candle per candle with a value (and
    the overscan one), the line, and the crosshair; xs are the keys mapped
    through data-hp-x, so keyX holds."""
    d0, d1 = (hpcheck.time_key_ms(k) for k in CANDLE_DOMAIN)
    xs = [float(20 + (hpcheck.time_key_ms(x) - d0) / (d1 - d0) * 200) for _, x, *_ in rows]
    tips = {'mode': 'x', 'xs': xs, 'bw': 0, 'top': 10, 'bottom': 90,
            'rows': [{'t': t, 'k': x, 'v': [[1, 'ACME', v], [2, 'MA 3', line]]} for _, x, t, v, _, line in rows]}
    kind = ' hp-ohlc' if ohlc else ''
    candles = f'<path id="ck-b-c0-k0" class="hp-candle{kind} hp-down" d="M0,0V1"/>'
    for i, (k, _, _, v, _, _) in enumerate(rows):
        if v != hpcheck.MISSING:
            candles += f'<path id="ck-b-c0-{k}" class="hp-candle{kind} hp-{"up" if i % 2 == 0 else "down"}" d="M0,0V1"/>'
    marks = (f'<g id="ck-s-c0" class="hp-series hp-s1" data-hp-series="ACME">{candles}</g>'
             '<g id="ck-s-m1" class="hp-series hp-s2" data-hp-series="MA 3"><path class="hp-line" d="M0,0L1,1"/></g>')
    x = f'time {hpcheck.number(float(d0))} {hpcheck.number(float(d1))}'
    return hp_chart('ck', x, 'linear 8 13', marks,
                    '<line class="hp-crosshair" visibility="hidden" x1="0" y1="10" x2="0" y2="90"/>', tips)


def candle_table(rows=CANDLE_ROWS) -> bytes:
    head = ('<tr><th scope="col">Time</th>'
            + ''.join(f'<th scope="col" data-hp-part="{p}">{p}</th>' for p in CANDLE_PARTS)
            + '<th scope="col">MA 3</th></tr>')
    return hp_table('ck', head, [(k, t, cells + [line]) for k, _, t, _, cells, line in rows])


class BoxCandleTest(unittest.TestCase):
    """W3: boxes and candles carry bar ids, {id}-b-{seriesKey}-{xKey}, and
    a box's median {id}-m-{seriesKey}-{xKey} (spec §4.1); only the form is
    checked, as the key derivation is RECOMMENDED. Outliers need no id.
    Part columns join in mode x as in band. The charts are built by hand,
    so this does not wait for the box-band and candle-time fixtures."""

    def assertOnly(self, v: list[str], prefix: str, want: str):
        """v reports want, and nothing that does not start with prefix."""
        self.assertTrue(any(want in m for m in v), f'want {want!r} in {v}')
        self.assertEqual([m for m in v if not m.startswith(prefix)], [], v)

    def test_valid(self):
        for name, chart, table in [
            ('box plot, two series, colgroups', box_chart(), box_table()),
            ('candles on time x with a line column', candle_chart(), candle_table()),
            ('candles drawn as OHLC bars', candle_chart(ohlc=True), candle_table()),
            ('one candle row', candle_chart(CANDLE_ROWS[:1]), candle_table(CANDLE_ROWS[:1])),
            ('box chart alone', box_chart(), None),
            ('candle chart alone', candle_chart(), None),
        ]:
            with self.subTest(name=name):
                self.assertEqual(hpcheck.check_spec(chart, table), [])

    def test_outliers_need_no_id(self):
        root = hpcheck.parse_xml(box_chart())
        outliers = hpcheck.query(root, 'circle.hp-outlier')
        self.assertEqual(len(outliers), 1)
        self.assertIsNone(outliers[0].attr('id'))
        # One with an id is fine too, in the chart's namespace.
        chart = box_chart().replace(b'<circle class="hp-outlier"', b'<circle id="bx-o-1" class="hp-outlier"')
        self.assertEqual(hpcheck.check_spec(chart, box_table()), [])

    def mutate(self, chart: bytes, old: str, new: str | None) -> bytes:
        """chart with the id old replaced by new, or removed for None."""
        frm = f' id="{old}"'.encode()
        self.assertIn(frm, chart)
        return chart.replace(frm, b'' if new is None else f' id="{new}"'.encode(), 1)

    def test_box_ids(self):
        for new, shown in [('bx-x-ab12-eu', 'bx-x-ab12-eu'), ('bx-b-ab12eu', 'bx-b-ab12eu'),
                           ('bx-b-cd34-zz', 'bx-b-cd34-zz'), ('bx-m-ab12-zz', 'bx-m-ab12-zz'), (None, '')]:
            with self.subTest(id=new):
                v = hpcheck.check_spec(self.mutate(box_chart(), 'bx-b-ab12-eu', new), box_table())
                self.assertOnly(v, '§4.1: box id', f"§4.1: box id {shown!r} is not bx-b-ab12-{{xKey}}")

    def test_median_ids(self):
        for new, shown in [('bx-b-cd34-zz', 'bx-b-cd34-zz'), ('bx-m-cd34-zz', None), ('bx-x-cd34-eu', 'bx-x-cd34-eu'),
                           ('bx-m-ab12-us', 'bx-m-ab12-us'), ('bx-mcd34-eu', 'bx-mcd34-eu'), ('bx-m-ab12-eu', 'dup'),
                           (None, '')]:
            with self.subTest(id=new):
                v = hpcheck.check_spec(self.mutate(box_chart(), 'bx-m-cd34-eu', new), box_table())
                if shown is None:  # another key in the right form: the derivation is not checked
                    self.assertEqual(v, [])
                elif shown == 'dup':
                    self.assertOnly(v, '§4.1: ', "§4.1: median id 'bx-m-ab12-eu' is not bx-m-cd34-{xKey}")
                    self.assertTrue(any('duplicate id' in m for m in v), v)
                else:
                    self.assertOnly(v, '§4.1: median id', f"§4.1: median id {shown!r} is not bx-m-cd34-{{xKey}}")

    def test_candle_ids(self):
        for ohlc in (False, True):
            for new, shown in [('ck-c-c0-k1', 'ck-c-c0-k1'), ('ck-b-m1-k1', 'ck-b-m1-k1'),
                               ('ck-b-c0k1', 'ck-b-c0k1'), ('ck-m-c0-k1', 'ck-m-c0-k1'), (None, '')]:
                with self.subTest(ohlc=ohlc, id=new):
                    v = hpcheck.check_spec(self.mutate(candle_chart(ohlc=ohlc), 'ck-b-c0-k1', new), candle_table())
                    self.assertOnly(v, '§4.1: candle id', f"§4.1: candle id {shown!r} is not ck-b-c0-{{xKey}}")
        # The overscan candle has no row, and its key is checked by form only.
        v = hpcheck.check_spec(self.mutate(candle_chart(), 'ck-b-c0-k0', 'ck-b-m1-k0'), candle_table())
        self.assertOnly(v, '§4.1: candle id', "§4.1: candle id 'ck-b-m1-k0' is not ck-b-c0-{xKey}")

    def test_bar_rule_unchanged(self):
        """The bar rule is as before: a path.hp-bar among the boxes passes
        with a bar id and is reported, as a bar, without one."""
        chart = box_chart().replace(b'class="hp-box"', b'class="hp-bar"', 1)
        self.assertEqual(hpcheck.check_spec(chart, box_table()), [])
        v = hpcheck.check_spec(self.mutate(chart, 'bx-b-ab12-eu', 'bx-x-ab12-eu'), box_table())
        self.assertOnly(v, '§4.1: bar id', "§4.1: bar id 'bx-x-ab12-eu' is not bx-b-ab12-{catKey}")

    def test_candle_parts_do_not_join(self):
        def with_cells(i: int, cells: list[str | None], line: str | None = None):
            rows = list(CANDLE_ROWS)
            k, x, t, v, _, ln = rows[i]
            rows[i] = (k, x, t, v, cells, ln if line is None else line)
            return hpcheck.check_spec(candle_chart(), candle_table(rows))

        for name, i, cells, line, want in [
            ('a part cell differs', 0, ['10', '12', '9', '11.6', '+1.5'], None,
             "§3.8: row ck-r-k1 holds ['Open 10; High 12; Low 9; Close 11.6; Change +1.5', '10.5']"),
            ('a part cell missing', 1, ['11.5', '11.5', None, '10.2', '−1.3'], None,
             "§3.8: row ck-r-k2 holds ['Open 11.5; High 11.5; Close 10.2; Change −1.3', '10.8']"),
            ('a missing candle with a part cell', 2, [None, None, None, '10', None], None,
             "§3.8: row ck-r-k3 holds ['Close 10', '10.9']"),
            ('the line column differs', 0, CANDLE_ROWS[0][4], '10.6',
             "§3.8: row ck-r-k1 holds ['Open 10; High 12; Low 9; Close 11.5; Change +1.5', '10.6']"),
            ('a cell short', 0, ['10', '12', '9', '11.5'], None,
             'row ck-r-k1 has 5 cells after its heading, but the header has 6 columns there'),
        ]:
            with self.subTest(name=name):
                v = with_cells(i, cells, line)
                self.assertTrue(any(want in m for m in v), f'want {want!r} in {v}')
                self.assertEqual([m for m in v if not m.startswith('§3.8: ')], [], v)

    def test_candle_missing_part_as_dash(self):
        rows = list(CANDLE_ROWS)
        k, x, t, _, _, line = rows[0]
        rows[0] = (k, x, t, f'Open 10; High 12; Low {hpcheck.MISSING}; Close 11.5; Change +1.5',
                   ['10', '12', None, '11.5', '+1.5'], line)
        v = hpcheck.check_spec(candle_chart(rows), candle_table(rows))
        self.assertTrue(any(m.startswith('§3.5: row ck-r-k1 value') and 'writes a missing part' in m for m in v), v)
        self.assertTrue(any(m.startswith('§3.8: row ck-r-k1 holds') for m in v), v)


# Bins (W14) in mode x on a linear x from 0 to 40: four even intervals, 50
# px wide each, whose rows are at their centres; the third has no value,
# so no bar, but a row. Rows are (key id, x key, heading, value).
BIN_ROWS = [('k1', '5', '0–10', '3'), ('k2', '15', '10–20', '8'), ('k3', '25', '20–30', hpcheck.MISSING),
            ('k4', '35', '30–40', '5')]


def bin_chart(x: str = 'linear 0 40', gap: float = 0.5) -> bytes:
    """BIN_ROWS drawn: a path.hp-bar.hp-bin per interval with a value, less
    gap px on each side."""
    tips = {'mode': 'x', 'xs': [45, 95, 145, 195], 'bw': 0, 'top': 10, 'bottom': 90,
            'rows': [{'t': t, 'k': k, 'v': [[1, 'Requests', v]]} for _, k, t, v in BIN_ROWS]}
    bars = ''.join(f'<path id="bn-b-r0-{kid}" class="hp-bar hp-bin" d="M{20 + 50 * i + gap},90V40H{70 + 50 * i - gap}V90Z"/>'
                   for i, (kid, _, _, v) in enumerate(BIN_ROWS) if v != hpcheck.MISSING)
    return hp_chart('bn', x, 'linear 0 10', f'<g id="bn-s-r0" class="hp-series hp-s1" data-hp-series="Requests">{bars}</g>',
                    '<line class="hp-crosshair" visibility="hidden" x1="0" y1="10" x2="0" y2="90"/>', tips)


class BinsTest(unittest.TestCase):
    """W14: bars over intervals of a time or linear axis (path.hp-bin) carry
    bar ids and stand on their rows: mode x, xs at the bars' centres
    (spec §4.1, §4.2). The charts are built by hand, but the fixtures'
    reference files pass too."""

    TABLE = hp_table('bn', '<tr><th scope="col">Latency</th><th scope="col">Requests</th></tr>',
                     [(kid, t, [None if v == hpcheck.MISSING else v]) for kid, _, t, v in BIN_ROWS])

    def test_valid(self):
        self.assertEqual(hpcheck.check_spec(bin_chart(), self.TABLE), [])
        self.assertEqual(hpcheck.check_spec(bin_chart(gap=0), self.TABLE), [])
        # Two series side by side, or a path of another form: not measured.
        two = bin_chart().replace(b'</g><g class="hp-hover"',
                                  b'<g id="bn-s-e1" class="hp-series hp-s2" data-hp-series="Errors"/></g><g class="hp-hover"')
        two = two.replace(b'M20.5,90V40H69.5', b'M20.5,90V40H45')
        self.assertEqual(hpcheck.check_spec(two), [])
        self.assertEqual(hpcheck.check_spec(bin_chart().replace(b'd="M20.5,90V40H69.5V90Z"', b'd="M20.5,90L20.5,40"')), [])

    def test_references(self):
        fixtures = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', 'conformance')
        for name, table in [('bins-linear/chart.svg', 'bins-linear/table.html'),
                            ('bins-time/frame-a.svg', None), ('bins-time/frame-b.svg', None)]:
            with self.subTest(name=name):
                docs = []
                for f in (name, table):
                    if f is None:
                        docs.append(None)
                        continue
                    with open(os.path.join(fixtures, f), 'rb') as fh:
                        docs.append(fh.read())
                self.assertEqual(hpcheck.check_spec(*docs), [])

    def test_broken(self):
        for name, old, new, want in [
            ('id', b'id="bn-b-r0-k1"', b'id="bn-x-r0-k1"', "§4.1: bar id 'bn-x-r0-k1' is not bn-b-r0-{catKey}"),
            ('off its row', b'M20.5,90V40H69.5', b'M20.5,90V40H89.5', '§4.2: no row at the centre 55 of bin bn-b-r0-k1'),
            ('keyed by the start', b'"k":"5"', b'"k":"0"', "§4.2: row 0 key '0' maps through data-hp-x to x 20.0 but is drawn at 45"),
            ('no hp-bar', b'class="hp-bar hp-bin"', b'class="hp-bin"', 'is an hp-bin without hp-bar'),
            ('on a log axis', b'data-hp-x="linear 0 40"', b'data-hp-x="log 1 40"', "§4.2: bins in mode 'x' on a 'log' x axis"),
            ('on a band axis', b'data-hp-x="linear 0 40"', b'data-hp-x="band"', "§4.2: bins in mode 'x' on a 'band' x axis"),
        ]:
            with self.subTest(name=name):
                chart = bin_chart()
                self.assertIn(old, chart)
                v = hpcheck.check_spec(chart.replace(old, new, 1))
                self.assertTrue(any(want in m for m in v), f'want {want!r} in {v}')


# Bubbles (W4) in mode xy on a linear x from 0 to 10 and y from 0 to 100:
# two sized series and a plain dot series. Points are (series key, slot,
# name, x, y, size cell), the size None for a plain dot; a point's value is
# its y, then "Requests {size}" when it has one. The point table's head is
# one row: Series, X (the row heading), then the Y and size part columns.
BUBBLE_POINTS = [('e1', 1, 'eu-west', '2', '40', '5K'), ('e1', 1, 'eu-west', '5', '60', '1.3K'),
                 ('u2', 2, 'us-east', '2.3', '42', '200'), ('u2', 2, 'us-east', '7', '70', '0'),
                 ('p3', 3, 'plain', '8', '30', None)]
BUBBLE_HEAD = ('<tr><th scope="col">Series</th><th scope="col">X</th><th scope="col" data-hp-part="">Y</th>'
               '<th scope="col" data-hp-part="Requests">Requests</th></tr>')


def bubble_value(y: str, size: str | None) -> str:
    return y if size is None else f'{y}; Requests {size}'


def bubble_chart(points=BUBBLE_POINTS, values: dict[int, str] | None = None) -> bytes:
    """points drawn as circle.hp-dot (sized ones also hp-bubble) in their
    series groups, with pts at the keys mapped through the geometry; values
    overrides the value of the point at an index."""
    values = values or {}
    tips = {'mode': 'xy', 'pts': [[20 + 20 * float(x), 90 - 0.8 * float(y)] for _, _, _, x, y, _ in points],
            'rows': [{'t': x, 'k': x, 'v': [[slot, name, values.get(i, bubble_value(y, size))]]}
                     for i, (_, slot, name, x, y, size) in enumerate(points)]}
    marks = ''
    for key, slot, name in dict.fromkeys((k, s, n) for k, s, n, *_ in points):
        marks += f'<g id="bb-s-{key}" class="hp-series hp-s{slot}" data-hp-series="{name}">'
        for k, _, _, x, y, size in points:
            if k == key:
                kind = 'hp-dot' if size is None else 'hp-dot hp-bubble'
                marks += (f'<circle class="{kind}" cx="{20 + 20 * float(x)}" cy="{90 - 0.8 * float(y)}" r="4">'
                          f'<title>{name} · {x}: {bubble_value(y, size)}</title></circle>')
        marks += '</g>'
    return hp_chart('bb', 'linear 0 10', 'linear 0 100', marks, '', tips)


def bubble_table(points=BUBBLE_POINTS, head: str = BUBBLE_HEAD, cells: dict[int, list[str | None]] | None = None,
                 parts: bool = True) -> bytes:
    """The point table: per point its series, its x as the row heading,
    and its y and size cells (only y, under a head without part columns,
    when not parts); cells overrides the cells after the heading of the
    point at an index."""
    cells = cells or {}
    body = ''
    for i, (key, _, name, x, y, size) in enumerate(points):
        after = cells.get(i, [y, size] if parts else [y])
        body += (f'<tr id="bb-r-{key}-{x}"><td>{name}</td><th scope="row">{x}</th>'
                 + ''.join(cell(v) for v in after) + '</tr>')
    return (f'<table class="hp-table" id="bb-table"><caption>Chart</caption><thead>{head}</thead>'
            f'<tbody>{body}</tbody></table>').encode()


class BubbleTest(unittest.TestCase):
    """W4: a point table (mode xy) with part columns, a bubble's y and
    size: joining a row's part cells (spec §3.5, §3.8) MUST give the point's
    value, as in modes x and band; without part columns the mode xy rule is
    unchanged (some cell holds the value). Go's checkTable does the same
    (TestCheckersAgree)."""

    def assertOnly(self, v: list[str], want: str, prefixes=('§3.8: ',)):
        self.assertTrue(any(want in m for m in v), f'want {want!r} in {v}')
        self.assertEqual([m for m in v if not m.startswith(prefixes)], [], v)

    def test_valid(self):
        plain_head = '<tr><th scope="col">Series</th><th scope="col">X</th><th scope="col">Y</th></tr>'
        plain = [p[:5] + (None,) for p in BUBBLE_POINTS]
        for name, chart, table in [
            ('bubbles and a plain series, part columns', bubble_chart(), bubble_table()),
            ('bubbles only', bubble_chart(BUBBLE_POINTS[:4]), bubble_table(BUBBLE_POINTS[:4])),
            ('plain dots, part columns', bubble_chart(plain), bubble_table(plain)),
            ('plain dots, no part columns', bubble_chart(plain), bubble_table(plain, plain_head, parts=False)),
            ('a size of zero', bubble_chart(BUBBLE_POINTS[3:4]), bubble_table(BUBBLE_POINTS[3:4])),
            ('chart alone', bubble_chart(), None),
        ]:
            with self.subTest(name=name):
                self.assertEqual(hpcheck.check_spec(chart, table), [])

    def test_part_cells_do_not_join(self):
        for name, i, after, want in [
            ('a wrong size cell', 0, ['40', '6K'], "§3.8: row bb-r-e1-2 holds ['40; Requests 6K'], but its metadata row "
                                                   "['40; Requests 5K']"),
            ('a wrong y cell', 2, ['41', '200'], "§3.8: row bb-r-u2-2.3 holds ['41; Requests 200']"),
            ('a sized point with its size cell missing', 1, ['60', None], "§3.8: row bb-r-e1-5 holds ['60']"),
            ('a plain point with a size', 4, ['30', '1K'], "§3.8: row bb-r-p3-8 holds ['30; Requests 1K']"),
            ('a size cell written as "Requests –"', 0, ['40', f'Requests {hpcheck.MISSING}'],
             f"§3.8: row bb-r-e1-2 holds ['40; Requests Requests {hpcheck.MISSING}']"),
            ('every part missing', 3, [None, None], f"§3.8: row bb-r-u2-7 holds ['{hpcheck.MISSING}']"),
            ('a cell short', 2, ['42'], 'row bb-r-u2-2.3 has 3 cells, but the header has 4 columns'),
            ('a cell too many', 2, ['42', '200', '9'], 'row bb-r-u2-2.3 has 5 cells, but the header has 4 columns'),
        ]:
            with self.subTest(name=name):
                self.assertOnly(hpcheck.check_spec(bubble_chart(), bubble_table(cells={i: after})), want)

    def test_missing_size_written_as_dash(self):
        """A plain point (or one whose size is missing) whose value writes
        the missing size as "Requests –": the part is left out (§3.5), so
        the join of its cells, "30", does not give it."""
        v = hpcheck.check_spec(bubble_chart(values={4: f'30; Requests {hpcheck.MISSING}'}), bubble_table())
        self.assertOnly(v, "§3.5: row bb-r-p3-8 value '30; Requests –' writes a missing part", ('§3.8: ', '§3.5: '))
        self.assertTrue(any(m.startswith("§3.8: row bb-r-p3-8 holds ['30']") for m in v), v)

    def test_dash_inside_a_size(self):
        """A dash inside a real value is the server's formatting: its cell
        produces it."""
        points = BUBBLE_POINTS[:1] + [('e1', 1, 'eu-west', '5', '60', f'{hpcheck.MISSING}5')]
        self.assertEqual(hpcheck.check_spec(bubble_chart(points), bubble_table(points)), [])

    def test_without_parts_the_rule_is_unchanged(self):
        """Without part columns a cell must hold the whole value, so a
        bubble's value split over two plain columns is reported."""
        head = BUBBLE_HEAD.replace(' data-hp-part=""', '').replace(' data-hp-part="Requests"', '')
        v = hpcheck.check_spec(bubble_chart(), bubble_table(head=head))
        self.assertOnly(v, "§3.8: row bb-r-e1-2 does not hold its metadata value '40; Requests 5K'")

    def test_point_row_header_is_the_servers(self):
        """A point table's row header need not be part of the point's
        heading (§3.5, §3.8): the heading is the server's words, such as
        Go's Dot.XFormat text, and the table keeps the x value."""
        table = bubble_table().replace(b'<th scope="row">2.3</th>', b'<th scope="row">9</th>')
        self.assertNotEqual(table, bubble_table())
        self.assertEqual(hpcheck.check_spec(bubble_chart(), table), [])


# Annotations (W13) on a linear x from 0 to 65: an x range with an author
# class, a y range, a vertical rule with its label and one outside the
# plot (drawn, clipped, unlabelled), beside an id-less horizontal rule in
# g.hp-rules and a legend moved by a transform, which is allowed there.
ANNOT = ('<g class="hp-annot" clip-path="url(#an-clip)" aria-hidden="true">'
         '<path id="an-a-0a1b2c3d" class="hp-span hp-xa pp-edm" d="M33,10H39V90H33Z"/>'
         '<path id="an-a-1a1b2c3d" class="hp-span" d="M20,70H220V90H20Z"/>'
         '<line id="an-a-2a1b2c3d" class="hp-rule hp-rule-x hp-xa period" x1="81.5" y1="10" x2="81.5" y2="90"/>'
         '<line id="an-a-3a1b2c3d" class="hp-rule hp-rule-x hp-xa period" x1="235.5" y1="10" x2="235.5" y2="90"/>'
         '</g>')
ANNOT_LABELS = ('<g class="hp-labels" aria-hidden="true">'
                '<text id="an-a-2a1b2c3d-l" class="hp-label hp-rule-label hp-xa" x="84.5" y="20">2nd</text>'
                '<text id="an-a-1a1b2c3d-l" class="hp-label hp-rule-label" x="218" y="68">Low</text></g>')


def annot_chart(annot: str = ANNOT, labels: str = ANNOT_LABELS, after_marks: str = '', defs: str = '') -> bytes:
    """A line chart on linear x with annot before g.hp-marks (after_marks
    after it), then g.hp-rules and labels; defs adds to the clip path."""
    tips = {'mode': 'x', 'xs': [20, 220], 'bw': 0, 'top': 10, 'bottom': 90,
            'rows': [{'t': '0', 'k': '0', 'v': [[1, 'Shots', '0']]}, {'t': '65', 'k': '65', 'v': [[1, 'Shots', '31']]}]}
    before = ('<defs><clipPath id="an-clip"><rect x="14" y="4" width="212" height="92"/></clipPath>' + defs + '</defs>'
              '<g class="hp-legend" aria-hidden="true" transform="translate(20,0)"><rect class="hp-key hp-s1" '
              'width="8" height="8"/></g><g class="hp-grid" aria-hidden="true"><line x1="20" y1="90" x2="220" y2="90"/>'
              '</g>' + annot)
    marks = '<g id="an-s-5e1f" class="hp-series hp-s1" data-hp-series="Shots"><path class="hp-line" d="M20,90L220,30"/></g>'
    chart = hp_chart('an', 'linear 0 65', 'linear 0 40', marks,
                     '<line class="hp-crosshair" visibility="hidden" x1="0" y1="10" x2="0" y2="90"/>', tips, before)
    rest = (after_marks + '<g class="hp-rules" aria-hidden="true"><line class="hp-rule" x1="20" y1="50" x2="220" y2="50"/>'
            '<text class="hp-rule-label" x="220" y="47">Goal</text></g>' + labels)
    return chart.replace(b'<g class="hp-hover"', rest.encode() + b'<g class="hp-hover"', 1)


class AnnotationTest(unittest.TestCase):
    """W13: g.hp-annot is a child of the root, before g.hp-marks, with the
    plot's clip path (spec §3.3); rules (line.hp-rule-x) and ranges
    (path.hp-span) have ids {id}-a-{annKey} (§4.1, the form only); nothing
    in g.hp-annot carries a transform, and no hp-xa element has a
    transformed ancestor (§3.3). The cases of Go's checkSpec
    (TestCheckersAgree keeps the two in step)."""

    def assertReports(self, chart: bytes, want: str):
        """The chart breaks only the rule whose message starts with want."""
        v = hpcheck.check_spec(chart)
        self.assertTrue(any(m.startswith(want) for m in v), f'want {want!r} in {v}')
        self.assertEqual([m for m in v if not m.startswith(want)], [], v)

    def test_valid(self):
        for name, chart in [
            ('annotations', annot_chart()),
            ('no annotations', annot_chart(annot='', labels='<g class="hp-labels" aria-hidden="true"></g>')),
            ('an empty annotation group', annot_chart(annot='<g class="hp-annot" clip-path="url(#an-clip)"></g>',
                                                      labels='')),
            ('a transform on g.hp-rules, which holds no hp-xa', annot_chart().replace(
                b'<g class="hp-rules"', b'<g transform="translate(0,1)" class="hp-rules"', 1)),
            ('an hp-xa element outside the groups, without a transformed ancestor', annot_chart(
                after_marks='<g class="notes"><text class="hp-xa" x="40" y="30">note</text></g>')),
        ]:
            with self.subTest(name=name):
                self.assertEqual(hpcheck.check_spec(chart), [])

    def test_position_and_clip(self):
        moved = annot_chart(annot='', after_marks=ANNOT)
        self.assertReports(moved, '§3.3: svg#an > g.hp-annot comes after g.hp-marks')
        inside = annot_chart(annot='').replace(b'<g class="hp-marks">', b'<g class="hp-marks">' + ANNOT.encode(), 1)
        self.assertReports(inside, '§3.3: svg#an > g.hp-marks > g.hp-annot ')
        v = hpcheck.check_spec(inside)
        self.assertIn('§3.3: svg#an > g.hp-marks > g.hp-annot is not a child of the root', v)
        self.assertIn('§3.3: svg#an > g.hp-marks > g.hp-annot comes after g.hp-marks', v)
        # Before the marks, but inside another group: not a child of the root.
        nested = annot_chart(annot='<g class="layer">' + ANNOT + '</g>')
        self.assertReports(nested, '§3.3: svg#an > g.layer > g.hp-annot is not a child of the root')
        for old, new in [(' clip-path="url(#an-clip)"', ''), ('url(#an-clip)', 'url(#an-other)')]:
            with self.subTest(clip=new):
                chart = annot_chart(annot=ANNOT.replace(old, new),
                                    defs='<clipPath id="an-other"><rect width="1" height="1"/></clipPath>')
                self.assertReports(chart, '§3.3: svg#an > g.hp-annot clip-path = ')

    def test_ids(self):
        for old, new in [('an-a-0a1b2c3d', 'an-x-0a1b2c3d'), ('an-a-2a1b2c3d"', 'an-a-"'), (' id="an-a-1a1b2c3d"', ''),
                         ('an-a-3a1b2c3d', 'an-a0a1b2c3d')]:
            with self.subTest(id=new):
                self.assertIn(old, ANNOT)
                self.assertReports(annot_chart(annot=ANNOT.replace(old, new, 1)), '§4.1: ')
                self.assertTrue(any(' id ' in m and 'is not an-a-{annKey}' in m
                                    for m in hpcheck.check_spec(annot_chart(annot=ANNOT.replace(old, new, 1)))))
        # Any key in the right form passes: the derivation is RECOMMENDED.
        self.assertEqual(hpcheck.check_spec(annot_chart(annot=ANNOT.replace('an-a-0a1b2c3d', 'an-a-x'))), [])
        dup = annot_chart(annot=ANNOT.replace('an-a-1a1b2c3d', 'an-a-0a1b2c3d', 1))
        self.assertReports(dup, "§4.1: duplicate id 'an-a-0a1b2c3d'")

    def test_no_transform(self):
        for name, chart in [
            ('on g.hp-annot', annot_chart(annot=ANNOT.replace('<g class="hp-annot"',
                                                              '<g transform="translate(1,0)" class="hp-annot"'))),
            ('on a y range', annot_chart(annot=ANNOT.replace('class="hp-span"', 'transform="scale(2)" class="hp-span"'))),
            ('on a group in g.hp-annot', annot_chart(annot=ANNOT.replace(
                '<path id="an-a-1a1b2c3d"', '<g transform="translate(1,0)"><path id="an-a-1a1b2c3d"').replace(
                'H20Z"/>', 'H20Z"/></g>'))),
            ('on an hp-xa label', annot_chart(labels=ANNOT_LABELS.replace('class="hp-label hp-rule-label hp-xa"',
                                                                          'transform="rotate(5)" class="hp-label '
                                                                          'hp-rule-label hp-xa"'))),
            ('on the ancestor of an hp-xa element outside the groups', annot_chart(
                after_marks='<g class="notes" transform="translate(2,0)"><text class="hp-xa" x="40" y="30">n</text></g>')),
            ('on the legend, holding an hp-xa element', annot_chart().replace(
                b'width="8" height="8"/></g>', b'width="8" height="8"/><text class="hp-xa" x="1" y="1">k</text></g>', 1)),
        ]:
            with self.subTest(name=name):
                self.assertReports(chart, '§3.3: ')
                self.assertTrue(any('transform' in m for m in hpcheck.check_spec(chart)))
        for el in ('<symbol id="an-sym"/>', '<use href="#an-clip"/>', '<svg/>'):
            with self.subTest(element=el):
                self.assertReports(annot_chart(annot=ANNOT.replace('</g>', el + '</g>')),
                                   f'§3.3: svg#an > g.hp-annot holds <{el[1:4].rstrip("/")}')


# Shapes drawn over the data (ADR 0008): g.hp-overlay straight after
# g.hp-marks, with the plot's clip path, holding only shapes.
OVERLAY = ('<g class="hp-overlay" clip-path="url(#an-clip)" aria-hidden="true">'
           '<path class="hp-shape hp-xa boards" d="M20,10H220V90H20Z" fill="none" stroke="currentColor"/></g>')


class OverlayTest(unittest.TestCase):
    """ADR 0008: g.hp-overlay is a child of the root straight after
    g.hp-marks, carries the plot's clip path and holds only path.hp-shape;
    nothing in it carries a transform (§3.3). The cases of Go's checkSpec."""

    def assertReports(self, chart: bytes, want: str):
        v = hpcheck.check_spec(chart)
        self.assertTrue(any(m.startswith(want) for m in v), f'want {want!r} in {v}')
        self.assertEqual([m for m in v if not m.startswith(want)], [], v)

    def test_valid(self):
        self.assertEqual(hpcheck.check_spec(annot_chart(after_marks=OVERLAY)), [])
        empty = '<g class="hp-overlay" clip-path="url(#an-clip)" aria-hidden="true"></g>'
        self.assertEqual(hpcheck.check_spec(annot_chart(after_marks=empty)), [])

    def test_position_and_clip(self):
        late = annot_chart().replace(b'<g class="hp-hover"', OVERLAY.encode() + b'<g class="hp-hover"', 1)
        self.assertReports(late, '§3.3: svg#an > g.hp-overlay does not come straight after g.hp-marks')
        # The last child of g.hp-marks, after the series group.
        inside = annot_chart().replace(b'"/></g></g>', b'"/></g>' + OVERLAY.encode() + b'</g>', 1)
        self.assertNotEqual(inside, annot_chart())
        v = hpcheck.check_spec(inside)
        self.assertIn('§3.3: svg#an > g.hp-marks > g.hp-overlay is not a child of the root', v)
        self.assertIn('§3.3: svg#an > g.hp-marks > g.hp-overlay does not come straight after g.hp-marks', v)
        for old, new in [(' clip-path="url(#an-clip)"', ''), ('url(#an-clip)', 'url(#an-other)')]:
            with self.subTest(clip=new):
                chart = annot_chart(after_marks=OVERLAY.replace(old, new),
                                    defs='<clipPath id="an-other"><rect width="1" height="1"/></clipPath>')
                self.assertReports(chart, '§3.3: svg#an > g.hp-overlay clip-path = ')

    def test_only_shapes(self):
        chart = annot_chart(after_marks=OVERLAY.replace('</g>', '<circle r="1"/></g>'))
        self.assertReports(chart, '§3.3: svg#an > g.hp-overlay holds ')

    def test_no_transform(self):
        for name, ov in [
            ('on g.hp-overlay', OVERLAY.replace('<g class="hp-overlay"', '<g transform="translate(1,0)" class="hp-overlay"')),
            ('on a shape', OVERLAY.replace('<path class=', '<path transform="scale(2)" class=')),
        ]:
            with self.subTest(name=name):
                chart = annot_chart(after_marks=ov)
                self.assertReports(chart, '§3.3: ')
                self.assertTrue(any('transform' in m for m in hpcheck.check_spec(chart)))
        self.assertReports(annot_chart(after_marks=OVERLAY.replace('</g>', '<use href="#an-clip"/></g>')), '§3.3: ')


class AboveTest(unittest.TestCase):
    """Series over the axes and rules (§3.3): g.hp-marks.hp-above is at
    most one, a child of the root straight before g.hp-labels, after the
    first g.hp-marks, carries the plot's clip path and holds only series
    groups; g.hp-overlay stays straight after the first g.hp-marks. The
    cases of Go's TestSpecCheckAbove, on the above-time fixture's frame-a."""

    OPEN = b'<g class="hp-marks hp-above" clip-path="url(#ab-clip)">'

    def setUp(self):
        with open(os.path.join(FIX, 'above-time', 'frame-a.svg'), 'rb') as f:
            self.chart = f.read()
        m = re.search(rb'<g class="hp-marks hp-above"[^>]*>.*?</g></g>', self.chart)
        self.assertIsNotNone(m)
        self.group = m.group(0)
        self.without = self.chart.replace(self.group, b'', 1)

    def assertReports(self, chart: bytes, want: str):
        self.assertNotEqual(chart, self.chart)
        v = hpcheck.check_spec(chart)
        self.assertTrue(any(want in m for m in v), f'want {want!r} in {v}')

    def test_valid(self):
        self.assertEqual(hpcheck.check_spec(self.chart), [])
        # The first g.hp-marks empty, every series above.
        marks = re.search(rb'<g class="hp-marks" clip-path="url\(#ab-clip\)">(.*?</g>)</g>', self.chart)
        moved = self.chart.replace(marks.group(1), b'', 1).replace(self.OPEN, self.OPEN + marks.group(1), 1)
        self.assertNotEqual(moved, self.chart)
        self.assertEqual(hpcheck.check_spec(moved), [])

    def test_place_and_clip(self):
        for name, chart, want in [
            ('no clip', self.chart.replace(self.OPEN, b'<g class="hp-marks hp-above">'),
             "clip-path = '', want 'url(#ab-clip)'"),
            ('another clip', self.chart.replace(self.OPEN, b'<g class="hp-marks hp-above" clip-path="url(#ab-other)">'),
             "want 'url(#ab-clip)'"),
            ('wrapped in a g', self.chart.replace(self.group, b'<g>' + self.group + b'</g>'),
             'g.hp-marks.hp-above is not a child of the root'),
            ('before the x axis', self.without.replace(b'<g class="hp-axis hp-axis-x"',
                                                       self.group + b'<g class="hp-axis hp-axis-x"', 1),
             'does not come straight before g.hp-labels'),
            ('before the first g.hp-marks',
             self.without.replace(b'<g class="hp-marks" ', self.group + b'<g class="hp-marks" ', 1),
             'does not come after a g.hp-marks without hp-above'),
            ('two groups', self.chart.replace(self.group, self.group + self.group.replace(b'id="ab-s-', b'id="ab-t-'), 1),
             '2 g.hp-marks.hp-above groups, at most 1'),
            ('a shape over the data after it', self.chart.replace(
                self.group, self.group + b'<g class="hp-overlay" clip-path="url(#ab-clip)" aria-hidden="true"></g>', 1),
             'g.hp-overlay does not come straight after g.hp-marks'),
        ]:
            with self.subTest(name=name):
                self.assertReports(chart, want)

    def test_only_series(self):
        self.assertReports(self.chart.replace(self.OPEN, self.OPEN + b'<circle cx="1" cy="1" r="1"/>'),
                           'circle, not a g.hp-series')

    def test_no_transform(self):
        self.assertReports(self.chart.replace(self.OPEN, self.OPEN[:-1] + b' transform="translate(1,0)">'),
                           'carries a transform attribute')
        self.assertReports(self.chart.replace(b'<circle class="hp-dot"', b'<circle transform="scale(2)" class="hp-dot"', 1),
                           'carries a transform attribute')


class ElementTest(unittest.TestCase):
    """Mode el (§3.5, §3.5.1): no y scale, one target per index with its
    id, title and entry. The cases of Go's elMutations, on the pie-el
    reference; "row 0" is Search, whose target is a slice in the series
    group of slot 1."""

    CHART = read('pie-el', 'chart.svg')
    TABLE = read('pie-el', 'table.html')
    TITLE = '<title>Search: Visits 50; Share 50%</title>'

    def mutated(self, old: str, new: str, doc: bytes | None = None) -> bytes:
        doc = self.CHART if doc is None else doc
        self.assertIn(old.encode(), doc)
        return doc.replace(old.encode(), new.encode(), 1)

    def test_valid(self):
        self.assertEqual(hpcheck.check_spec(self.CHART, self.TABLE), [])
        self.assertEqual(hpcheck.check_spec(self.mutated(' data-hp-plot=', ' data-hp-x="band" data-hp-plot=')), [])

    def test_mutations(self):
        for name, old, new, want in [
            ('y scale', ' data-hp-plot=', ' data-hp-y="linear 0 1" data-hp-plot=', '§3.2: mode el with data-hp-y'),
            ('linear x scale', ' data-hp-plot=', ' data-hp-x="linear 0 1" data-hp-plot=',
             '§3.2: mode el with data-hp-x kind'),
            ('signed index', 'data-hp-i="0"', 'data-hp-i="+0"', "data-hp-i '+0' is not a decimal integer"),
            ('padded index', 'data-hp-i="1"', 'data-hp-i="01"', "data-hp-i '01' is not a decimal integer"),
            ('Arabic digit', 'data-hp-i="1"', 'data-hp-i="\u0661"', 'is not a decimal integer'),
            ('index past the rows', 'data-hp-i="1"', 'data-hp-i="5"', 'but there are 5 rows'),
            ('two targets', 'data-hp-i="1"', 'data-hp-i="0"', '§3.5.1: row 0 has two targets'),
            ('target of another row', 'data-hp-i="1"', 'data-hp-i="3"', "but its row reads 'Gone: Visits 0; Share 0%'"),
            ('target outside g.hp-marks', '<g class="hp-legend"', '<g data-hp-i="3" class="hp-legend"',
             'has data-hp-i outside g.hp-marks'),
            ('nested target', 'class="hp-series hp-s1"', 'data-hp-i="3" class="hp-series hp-s1"',
             'lies inside another target'),
            ('target id', 'id="pi-e-', 'id="pi-x-', 'is not pi-e-{rowKey}'),
            ('another title', self.TITLE, '<title>Search: Visits 50</title>',
             "but its row reads 'Search: Visits 50; Share 50%'"),
            ('no title', self.TITLE, '', 'has no <title> as its first child'),
            ('title not first', self.TITLE, '<desc>x</desc>' + self.TITLE, 'has no <title> as its first child'),
            ('unfilled target', 'fill="currentColor" stroke="#fff"', 'fill="none" stroke="#fff"',
             'has no pointer-events="all"'),
            ('another slot', '[[2,"Visits"', '[[3,"Visits"', '§3.5: row 1 has slot 3'),
            ('two entries', '"25; Share 25%"]]', '"25; Share 25%"],[3,"m","1"]]', '§3.5: row 1 lists 2 series, want 1'),
            ('point key', '"25; Share 25%"]', '"25; Share 25%","k"]', 'has a point key, but its target is no row band'),
            ('row without a key', '"k":"Direct",', '', 'row 1 has no k'),
            ('anchor count', '"pts":[', '"pts":[[100,60],', '6 pts for 5 rows'),
            ('anchor outside', '"pts":[[137.6', '"pts":[[237.6', 'is outside data-hp-plot'),
            ('xs', '{"mode":"el",', '{"mode":"el","xs":[1,2,3,4,5],', 'xs, bw, top or bottom in mode el'),
        ]:
            with self.subTest(name=name):
                v = hpcheck.check_spec(self.mutated(old, new), self.TABLE)
                self.assertTrue(any(want in m for m in v), f'want {want!r} in {v}')

    def test_table(self):
        for old, new, want in [('<td>50%</td>', '<td>49%</td>', 'but its metadata row'),
                               ('<th scope="row">Search</th>', '<th scope="row">Serch</th>', 'is headed')]:
            with self.subTest(want=want):
                v = hpcheck.check_spec(self.CHART, self.mutated(old, new, self.TABLE))
                self.assertTrue(any(want in m for m in v), f'want {want!r} in {v}')

    def test_row_bands(self):
        """Row bands: targets outside every series group, whose rows are a
        band's. On the hbar-el reference, and the table with it."""
        chart, table = read('hbar-el', 'chart.svg'), read('hbar-el', 'table.html')
        self.assertEqual(hpcheck.check_spec(chart, table), [])
        band = '<path id="hb-e-675e4fa4"'
        for name, old, new, want in [
            ('after the series', band, '<g id="hb-s-x" class="hp-series hp-s3" data-hp-series="x"></g>' + band,
             'does not come before them'),
            ('point key', '[2,"2026","6"]', '[2,"2026","6","k"]', None),
            ('empty point key', '[2,"2026","6"]', '[2,"2026","6",""]', 'is not a non-empty string'),
            ('series out of order', '[1,"2025","4"],[2,"2026","6"]', '[2,"2026","6"],[1,"2025","4"]',
             'the other way round'),
            ('series twice', '[2,"2026","6"]', '[1,"2025","6"]', 'lists slot 1 twice'),
            ('not hit', ' pointer-events="all"', '', 'has no pointer-events="all"'),
        ]:
            with self.subTest(name=name):
                v = hpcheck.check_spec(self.mutated(old, new, chart), table)
                if want is None:
                    self.assertEqual(v, [])
                else:
                    self.assertTrue(any(want in m for m in v), f'want {want!r} in {v}')
        # A series left out of a row where the table says it has no data.
        sparse = self.mutated('[1,"2025","–"],', '', chart)
        sparse = self.mutated('West: 2025 no data, 2026 5', 'West: 2026 5', sparse)
        self.assertEqual(hpcheck.check_spec(sparse, table), [])

    TREEMAP = read('treemap-el', 'chart.svg')
    TREEMAP_TABLE = read('treemap-el', 'table.html')

    def test_second_key(self):
        """A row's ky (§3.5), on the treemap-el reference; row 2 is Other of
        Cloud."""
        self.assertEqual(hpcheck.check_spec(self.TREEMAP, self.TREEMAP_TABLE), [])
        other = '"k":"Other","ky":"Cloud"'
        for name, old, new, want in [
            ('none', other, '"k":"Other"', '4 of 5 rows have a ky; every row has one, or none'),
            ('empty', other, '"k":"Other","ky":""', "row 2 ky '' is not a non-empty string"),
            ('null', other, '"k":"Other","ky":null', 'row 2 ky None is not a non-empty string'),
            ('a number', other, '"k":"Other","ky":3', 'row 2 ky 3 is not a non-empty string'),
            ('repeated', other, '"k":"Other","ky":"People"', "row key 'Other' with ky 'People' repeats"),
        ]:
            with self.subTest(name=name):
                v = hpcheck.check_spec(self.mutated(old, new, self.TREEMAP))
                self.assertTrue(any(want in m for m in v), f'want {want!r} in {v}')
        v = hpcheck.check_spec(CHART.replace(b'"v":', b'"ky":"a","v":', 1))
        self.assertTrue(any('row 0 has a ky in mode x' in m for m in v), v)

    def test_two_row_headers(self):
        """A table row with a ky has one row header or two (§3.8)."""
        two = '<th scope="row">Cloud</th><th scope="row">Other</th>'
        for name, new, want in [
            ('three', two + '<th scope="row">x</th>', 'is not headed by one or two th[scope=row]'),
            ('one', '<th scope="row">Cloud, Other</th>', 'has 1 row headers, the rows before it 2'),
            ('swapped', '<th scope="row">Other</th><th scope="row">Cloud</th>', "is headed 'Other, Cloud'"),
            ('another group', '<th scope="row">People</th><th scope="row">Other</th>', "is headed 'People, Other'"),
        ]:
            with self.subTest(name=name):
                v = hpcheck.check_spec(self.TREEMAP, self.mutated(two, new, self.TREEMAP_TABLE))
                self.assertTrue(any(want in m for m in v), f'want {want!r} in {v}')
        v = hpcheck.check_spec(self.TREEMAP, self.mutated('<td>13.3%</td>', '<td>13%</td>', self.TREEMAP_TABLE))
        self.assertTrue(any('but its metadata row' in m for m in v), v)
        v = hpcheck.check_spec(self.CHART, self.mutated('<th scope="row">Search</th>', '<th scope="row">Search</th>' * 2, self.TABLE))
        self.assertTrue(any('is not headed by one th[scope=row]' in m for m in v), v)
        one = self.TREEMAP_TABLE.replace(b'<th scope="col">Group</th>', b'').replace(b'</th><th scope="row">', b', ')
        self.assertIn(b'<th scope="row">Cloud, Other</th>', one)
        self.assertEqual(hpcheck.check_spec(self.TREEMAP, one), [])

    def test_ky_assertion(self):
        tips = hpcheck.query(hpcheck.parse_xml(self.TREEMAP), 'metadata.hp-tips')[0]
        want = ['Cloud', 'Cloud', 'Cloud', 'People', 'People']
        self.assertEqual(hpcheck._check_tips_assert({'ky': want}, tips), [])
        for bad in (want[:4], want[:4] + ['Cloud'], want[:4] + [None]):
            errs = hpcheck._check_tips_assert({'ky': bad}, tips)
            self.assertEqual(len(errs), 1, errs)
            self.assertIn('tips ky', errs[0])
        tips = hpcheck.query(hpcheck.parse_xml(self.CHART), 'metadata.hp-tips')[0]
        self.assertEqual(hpcheck._check_tips_assert({'ky': [None] * 5}, tips), [])

    def test_radar_and_units(self):
        """The radar-el and units-el references, and a radar whose outline
        has a fill, whose wedge lets the pointer through or whose row leaves
        a series out (§3.5.1)."""
        radar = read('radar-el', 'chart.svg')
        self.assertEqual(hpcheck.check_spec(radar, read('radar-el', 'table.html')), [])
        self.assertEqual(hpcheck.check_spec(read('units-el', 'chart.svg'), read('units-el', 'table.html')), [])
        outline = 'L120.2,126.07Z" fill="none"'
        for name, old, new, want in [
            ('a filled outline', outline, 'L120.2,126.07Z" fill="currentColor"', "has fill 'currentColor'"),
            ('an outline without fill', outline, 'L120.2,126.07Z"', "has fill ''"),
            ('a wedge the pointer misses', 'fill="none" pointer-events="all"', 'fill="none"', 'has no pointer-events="all"'),
            ('a series left out of a row', '[[1,"2025","80"],[2,"2026","65"]]', '[[1,"2025","80"]]', "but its row reads 'Speed: 2025 80'"),
        ]:
            with self.subTest(name=name):
                v = hpcheck.check_spec(self.mutated(old, new, radar))
                self.assertTrue(any(want in m for m in v), f'want {want!r} in {v}')

    HEATMAP = read('heatmap-el', 'chart.svg')
    HEATMAP_TABLE = read('heatmap-el', 'table.html')

    def test_grid(self):
        """cols, a grid's number of columns (§3.5), on the heatmap-el
        reference: 3 rows of 4. (crosscheck_test.go holds the rest of the
        rules to the Go checker's.)"""
        self.assertEqual(hpcheck.check_spec(self.HEATMAP, self.HEATMAP_TABLE), [])
        for name, old, new, want in [
            ('none', '"cols":4,', '', None),
            ('zero', '"cols":4,', '"cols":0,', 'cols 0 is not an integer of 1 or more'),
            ('true', '"cols":4,', '"cols":true,', 'cols true is not an integer of 1 or more'),
            ('text', '"cols":4,', '"cols":"4",', 'cols "4" is not an integer of 1 or more'),
            ('null', '"cols":4,', '"cols":null,', 'cols null is not an integer of 1 or more'),
            ('huge', '"cols":4,', '"cols":1e999,', 'is not'),
            ('uneven', '"cols":4,', '"cols":5,', '12 rows are not whole grid rows of 5'),
            ('too narrow', '"cols":4,', '"cols":2,', 'but its column begins with'),
            ('another mode', '{"mode":"el",', '{"mode":"xy",', 'cols in mode xy'),
            ('a cell of another row', '"k":"Noon","ky":"Tue"', '"k":"Noon","ky":"Wed"', 'row 6 has ky "Wed", but its grid row began with "Tue"'),
            ('a cell without a row', '"k":"Noon","ky":"Tue"', '"k":"Noon"', 'row 6 of a grid has no ky'),
        ]:
            with self.subTest(name=name):
                v = hpcheck.check_spec(self.mutated(old, new, self.HEATMAP))
                if want is None:
                    self.assertEqual(v, [])
                else:
                    self.assertTrue(any(want in m for m in v), f'want {want!r} in {v}')
        # Without cols the table is one of rows, which a matrix is not.
        v = hpcheck.check_spec(self.mutated('"cols":4,', '', self.HEATMAP), self.HEATMAP_TABLE)
        self.assertTrue(any('3 table rows for 12 metadata rows' in m for m in v), v)

    def test_matrix(self):
        """The table of a grid (§3.8)."""
        for name, old, new, want in [
            ('a value', '<td>19 ms</td>', '<td>18 ms</td>', 'but its metadata rows'),
            ('a named corner', '<tr><td></td>', '<tr><th scope="col">Day</th>', None),
            ('no corner', '<tr><td></td>', '<tr>', '4 cells for 4 columns and a corner'),
            ('no row header', '<th scope="row">Mon</th>', '<td>Mon</td>', 'is not headed by one th[scope=row]'),
            ('an id', 'id="hm-r-', 'id="hm-c-', 'is not a unique hm-r-{rowKey}'),
        ]:
            with self.subTest(name=name):
                v = hpcheck.check_spec(self.HEATMAP, self.mutated(old, new, self.HEATMAP_TABLE))
                if want is None:
                    self.assertEqual(v, [])
                else:
                    self.assertTrue(any(want in m for m in v), f'want {want!r} in {v}')

    def test_cols_assertion(self):
        tips = hpcheck.query(hpcheck.parse_xml(self.HEATMAP), 'metadata.hp-tips')[0]
        self.assertEqual(hpcheck._check_tips_assert({'cols': 4}, tips), [])
        self.assertEqual(hpcheck._check_tips_assert({'cols': 3}, tips), ['tips cols 4, want 3'])
        tips = hpcheck.query(hpcheck.parse_xml(self.TREEMAP), 'metadata.hp-tips')[0]
        self.assertEqual(hpcheck._check_tips_assert({'cols': 4}, tips), ['tips cols None, want 4'])

    def test_select_query(self):
        """What a server's select handler is sent: a row's two keys."""
        self.assertEqual(hpcheck._select_query('tm', self.TREEMAP), 'hp-chart=tm&hp-x=Compute&hp-y=Cloud')
        self.assertEqual(hpcheck._select_query('pi', self.CHART), 'hp-chart=pi&hp-x=Search')
        self.assertEqual(hpcheck._select_query('e', b'"k":"\\u003ca\\"","ky":"R&D b"'), 'hp-chart=e&hp-x=%3Ca%22&hp-y=R%26D%20b')
        self.assertEqual(hpcheck._select_query('e', b''), '')

    def test_reading(self):
        for row, want in [
            ({'t': 'a', 'v': [[1, 'n', '3']]}, 'a: n 3'),
            ({'t': 'a', 'v': [[1, '', '3']]}, 'a: 3'),
            ({'t': 'a', 'v': [[1, 'n', '']]}, 'a: n'),
            ({'t': 'a', 'v': [[1, 'n', '\u2013'], [2, 'm', '4']]}, 'a: n no data, m 4'),
            ({'t': 'a', 'v': [[1, '', '']]}, 'a'),
            ({'t': '', 'v': [[1, 'n', '3']]}, 'n 3'),
        ]:
            with self.subTest(want=want):
                self.assertEqual(hpcheck.row_reading(row), want)


class RangesTest(unittest.TestCase):
    """W7: g.hp-ranges is at most one, a child of the root after g.hp-annot
    and before rect.hp-band-hl and g.hp-marks, without transforms (spec
    §3.3); a target (path.hp-target) has the id {id}-t-{seriesKey}-{xKey}
    (§4.1). The cases of Go's rangeCases, on the fixtures' references."""

    BAND = read('bullet-band', 'chart.svg')
    BAND_TABLE = read('bullet-band', 'table.html')
    EL = read('bullet-el', 'chart.svg')
    GAUGE = read('gauge-el', 'chart.svg')
    GROUP = re.compile(rb'<g class="hp-ranges".*?</g>', re.DOTALL)
    ANNOT = (b'<g class="hp-annot" clip-path="url(#bu-clip)" aria-hidden="true"><path id="bu-a-1" class="hp-span" '
             b'd="M28.82,60H308V80H28.82Z"/></g>')

    def moved(self, doc: bytes, before: bytes) -> bytes:
        """doc with its g.hp-ranges moved to straight before the text."""
        group = self.GROUP.search(doc).group()
        out = doc.replace(group, b'', 1)
        self.assertIn(before, out)
        return out.replace(before, group + before, 1)

    def test_valid(self):
        self.assertEqual(hpcheck.check_spec(self.BAND, self.BAND_TABLE), [])
        self.assertEqual(hpcheck.check_spec(self.EL, read('bullet-el', 'table.html')), [])
        self.assertEqual(hpcheck.check_spec(self.GAUGE, read('gauge-el', 'table.html')), [])
        annotated = self.BAND.replace(b'<g class="hp-ranges"', self.ANNOT + b'<g class="hp-ranges"', 1)
        self.assertEqual(hpcheck.check_spec(annotated), [])
        none = self.GROUP.sub(b'', self.BAND)
        self.assertNotEqual(none, self.BAND)
        self.assertEqual(hpcheck.check_spec(none), [])

    def test_mutations(self):
        annotated = self.BAND.replace(b'<g class="hp-ranges"', self.ANNOT + b'<g class="hp-ranges"', 1)
        for name, chart, want in [
            ('before the annotations', self.moved(annotated, b'<g class="hp-annot"'), 'comes before svg#bu > g.hp-annot'),
            ('after the highlight', self.moved(self.BAND, b'<g class="hp-marks"'), 'comes after rect.hp-band-hl'),
            ('after the marks', self.moved(self.EL, b'<g class="hp-axis hp-axis-x"'), 'comes after g.hp-marks'),
            ('in the grid', self.moved(self.EL, b'<line x1='), 'is not a child of the root'),
            ('twice', self.EL.replace(b'<g class="hp-marks"', b'<g class="hp-ranges"></g><g class="hp-marks"', 1),
             '2 g.hp-ranges groups, at most 1'),
            ('a transform', self.BAND.replace(b'<g class="hp-ranges"', b'<g transform="scale(2)" class="hp-ranges"', 1),
             'transform'),
            ('a transform inside', self.BAND.replace(b'<path class="hp-range ',
                                                     b'<path transform="scale(2)" class="hp-range ', 1), 'transform'),
            ("a target's id", self.BAND.replace(b'<path id="bu-t-', b'<path id="bu-x-', 1), '§4.1: target id '),
            ('no id', self.EL.replace(b'<path id="bh-t-', b'<path data-x="', 1), '§4.1: target id '),
            ("a gauge's target", self.GAUGE.replace(b'id="ga-t-', b'id="ga-x-', 1), '§4.1: target id '),
        ]:
            with self.subTest(name=name):
                v = hpcheck.check_spec(chart)
                self.assertTrue(any(want in m for m in v), f'want {want!r} in {v}')
                self.assertEqual([m for m in v if want not in m], [], v)


class DumbbellTest(unittest.TestCase):
    """W11: a link outside every series group joins the dots of a dumbbell
    chart, whose ids are {id}-d-{seriesKey}-{xKey} (spec §3.3, §4.1). The
    cases of Go's dumbbellCases, on the fixtures' references."""

    BAND = read('dumbbell-band', 'chart.svg')
    BAND_TABLE = read('dumbbell-band', 'table.html')
    DOT = b'id="db-d-41293f26-b92c839a"'

    def swap(self, old: bytes, new: bytes) -> bytes:
        self.assertIn(old, self.BAND)
        return self.BAND.replace(old, new, 1)

    def test_valid(self):
        self.assertEqual(hpcheck.check_spec(self.BAND, self.BAND_TABLE), [])
        for name in ('slope-band', 'diverging-band'):
            with self.subTest(name=name):
                self.assertEqual(hpcheck.check_spec(read(name, 'chart.svg'), read(name, 'table.html')), [])

    def test_the_corner_is_no_series(self):
        # The head's first cell names the category column, even when it is
        # spelled as a series that has a column of parts.
        corner = self.BAND_TABLE.replace(b'<th scope="col">X</th>', b'<th scope="col">2025</th>', 1)
        self.assertNotEqual(corner, self.BAND_TABLE)
        self.assertEqual(hpcheck.check_spec(self.BAND, corner), [])

    def test_dots_without_links(self):
        # Without a link the dots are plain ones, whose ids are the server's.
        none = re.sub(rb'<path id="db-l-.*?/>', b'', self.swap(self.DOT, b'id="db-p-1"'))
        self.assertEqual(hpcheck.check_spec(none), [])

    def test_mutations(self):
        for name, chart, want in [
            ('no dot id', self.swap(self.DOT, b'data-x="1"'), 'dumbbell dot id'),
            ("a dot id as a bar's", self.swap(self.DOT, self.DOT.replace(b'-d-', b'-b-')), 'dumbbell dot id'),
            ('a dot id of the other series', self.swap(self.DOT, b'id="db-d-46294705-x"'), 'dumbbell dot id'),
            ('a dot id without a category', self.swap(self.DOT, b'id="db-d-41293f26-"'), 'dumbbell dot id'),
            ('a link id', self.swap(b'id="db-l-', b'id="db-k-'), 'link id'),
        ]:
            with self.subTest(name=name):
                v = hpcheck.check_spec(chart)
                self.assertTrue(any(want in m for m in v), f'want {want!r} in {v}')
                self.assertEqual([m for m in v if want not in m], [], v)


class FixturesTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.mkdtemp(prefix='hpcheck-')
        self.addCleanup(shutil.rmtree, self.tmp)
        for name in ('line-time', 'empty', 'slide'):
            os.mkdir(os.path.join(self.tmp, name))
            for f in os.listdir(os.path.join(FIX, name)):
                if f.endswith(('.svg', '.html')):
                    shutil.copy(os.path.join(FIX, name, f), os.path.join(self.tmp, name, f))

    def edit(self, rel: str, old: bytes, new: bytes):
        path = os.path.join(self.tmp, rel)
        with open(path, 'rb') as f:
            b = f.read()
        self.assertIn(old, b)
        with open(path, 'wb') as f:
            f.write(b.replace(old, new, 1))

    def test_references_pass(self):
        code, out = run('fixtures')
        self.assertEqual(code, 0, out)
        self.assertIn('PASS line-time (reference)', out)

    def test_output_passes_and_missing_ones_skip(self):
        code, out = run('fixtures', '--out', self.tmp, '--require', 'line-time,empty')
        self.assertEqual(code, 0, out)
        self.assertIn('SKIP bars-band', out)

    def test_required_but_missing(self):
        code, out = run('fixtures', '--out', self.tmp, '--require', 'bars-band')
        self.assertEqual(code, 1, out)
        self.assertIn('FAIL §2: required fixture bars-band was not rendered', out)

    def test_missing_document(self):
        os.remove(os.path.join(self.tmp, 'line-time', 'table.html'))
        self.assertEqual(run('fixtures', '--out', self.tmp)[0], 1)

    def test_universal_failure(self):
        self.edit('line-time/chart.svg', b' data-hp="1"', b'')
        code, out = run('fixtures', '--out', self.tmp)
        self.assertEqual(code, 1)
        self.assertRegex(out, r'FAIL §3\.2: root data-hp = .*, line-time/chart\.svg')

    def test_fixture_assertion(self):
        """checks.json server assertions: the series name is the fixture's."""
        self.edit('line-time/chart.svg', b'data-hp-series="p50"', b'data-hp-series="p95"')
        code, out = run('fixtures', '--out', self.tmp)
        self.assertEqual(code, 1)
        self.assertIn('checks.json server[3]', out)

    def test_should_warns_unless_strict(self):
        """A line drawn as something other than path.hp-line is a should."""
        self.edit('line-time/chart.svg', b'<path class="hp-line"', b'<path class="hp-curve"')
        code, out = run('fixtures', '--out', self.tmp)
        self.assertEqual(code, 0, out)
        self.assertIn('WARN checks.json server[5]', out)
        self.assertEqual(run('fixtures', '--out', self.tmp, '--strict')[0], 1)

    def test_stable_across_frames(self):
        self.edit('slide/frame-b.svg', b'id="sl-s-9f07c3c1"', b'id="sl-s-00000000"')
        code, out = run('fixtures', '--out', self.tmp)
        self.assertEqual(code, 1, out)

    def test_same_across_panels(self):
        """The cases of plot's TestConformanceSame."""
        a, b = '<g class="s" id="a"/>', '<g class="s" id="b"/>'
        cases = [
            ('same', [a, a], None),
            ('one without', [a, '', a], None),
            ('different', [a, a, b], "panel-1 has 'a', panel-3 has 'b'"),
            ('different in one', [a + b, a], "panel-1 has 'a', panel-1 has 'b'"),
            ('only one', [a, ''], '1 documents have a match'),
            ('none', ['', ''], '0 documents have a match'),
            ('no attribute', [a, '<g class="s"/>'], 'panel-2 has no id'),
        ]
        for name, bodies, want in cases:
            with self.subTest(name):
                charts = [(f'panel-{i + 1}', hpcheck.parse_xml(f'<svg xmlns="http://www.w3.org/2000/svg">{x}</svg>'.encode()))
                          for i, x in enumerate(bodies)]
                errs = '; '.join(hpcheck.check_same('g.s', 'id', charts))
                self.assertIn(want, errs) if want else self.assertEqual(errs, '')

    def test_panels(self):
        """multiples: a panel off the shared domain fails, and so does a
        panel's table that is not its own."""
        def fresh():
            shutil.rmtree(os.path.join(self.tmp, 'multiples'), ignore_errors=True)
            shutil.copytree(os.path.join(FIX, 'multiples'), os.path.join(self.tmp, 'multiples'))
        fresh()
        code, out = run('fixtures', '--out', self.tmp, '--require', 'multiples')
        self.assertEqual(code, 0, out)
        self.assertIn('PASS multiples (your output)', out)
        self.edit('multiples/panel-2.svg', b'data-hp-y="linear 0 2000"', b'data-hp-y="linear 0 3000"')
        code, out = run('fixtures', '--out', self.tmp)
        self.assertEqual(code, 1, out)
        self.assertIn("checks.json same svg data-hp-y: panel-1 has 'linear 0 2000', panel-2 has 'linear 0 3000'", out)
        fresh()
        shutil.copy(os.path.join(FIX, 'multiples', 'panel-1-table.html'),
                    os.path.join(self.tmp, 'multiples', 'panel-2-table.html'))
        code, out = run('fixtures', '--out', self.tmp)
        self.assertEqual(code, 1, out)
        self.assertRegex(out, r'FAIL §3\.8: .*, multiples/panel-2\.svg')

    def test_usage(self):
        self.assertEqual(run('fixtures', '--require', 'nope')[0], 2)
        self.assertEqual(run('fixtures', '--out', os.path.join(self.tmp, 'nope'))[0], 2)
        self.assertEqual(run()[0], 2)
        self.assertEqual(run('server', 'http://127.0.0.1:1')[0], 2)  # no --config


class FileTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.mkdtemp(prefix='hpcheck-')
        self.addCleanup(shutil.rmtree, self.tmp)

    def write(self, name: str, b: bytes) -> str:
        path = os.path.join(self.tmp, name)
        with open(path, 'wb') as f:
            f.write(b)
        return path

    def test_page(self):
        page = b'<!doctype html><p><svg class="icon"><path/></svg></p><div>' + CHART + TABLE + b'</div>'
        code, out = run('file', self.write('page.html', page))
        self.assertEqual(code, 0, out)
        bad = page.replace(b'<td>42 ms</td>', b'<td>1</td>')
        code, out = run('file', self.write('bad.html', bad))
        self.assertEqual(code, 1, out)
        self.assertIn('FAIL §3.8: row lt-r-f9457bc2 holds', out)

    def test_svg_and_table(self):
        svg, table = self.write('c.svg', CHART), self.write('t.html', TABLE)
        self.assertEqual(run('file', svg, '--table', table)[0], 0)
        self.assertEqual(run('file', self.write('x.svg', CHART.replace(b'data-hp="1"', b'data-hp="2"')))[0], 1)

    def test_page_ids(self):
        """§4.1 across a page: two charts pass; the same chart twice, or two
        charts that share an id, fail."""
        other = CHART.replace(b'id="lt"', b'id="lu"').replace(b'lt-', b'lu-')
        other_table = TABLE.replace(b'lt-', b'lu-')
        two = b'<!doctype html><body>' + CHART + TABLE + other + other_table
        code, out = run('file', self.write('two.html', two))
        self.assertEqual(code, 0, out)
        code, out = run('file', self.write('dup.html', b'<!doctype html><body>' + (CHART + TABLE) * 2))
        self.assertEqual(code, 1, out)
        self.assertIn("FAIL §4.1: chart id 'lt' appears 2 times on the page", out)
        self.assertIn('FAIL §4.1: the table lt-table appears 2 times on the page', out)
        shared = two.replace(b'id="lu-r-', b'id="lt-r-', 1)
        code, out = run('file', self.write('shared.html', shared))
        self.assertEqual(code, 1, out)
        self.assertIn('FAIL §4.1: ids shared by two charts or tables', out)

    def test_svg_hp_that_is_not_a_chart(self):
        """§6.4: the client treats every svg.hp as a chart, so a page swatch
        or icon with the class hp fails even without data-hp, whatever the
        attribute quoting. Other hp-* classes (hp-spark) are left alone."""
        ok = b'<!doctype html><body>' + CHART + TABLE
        for name, swatch in [
            ('quoted', b'<svg class="hp swatch" viewBox="0 0 10 10"><rect class="hp-s1"/></svg>'),
            ('single-quoted', b"<svg viewBox='0 0 10 10' class='swatch hp'><rect/></svg>"),
            ('bare', b'<svg class=hp viewBox="0 0 10 10"><rect/></svg>'),
            ('no space before class', b'<svg viewBox="0 0 10 10"class="hp"><rect/></svg>'),
        ]:
            with self.subTest(name=name):
                code, out = run('file', self.write('swatch.html', ok + swatch))
                self.assertEqual(code, 1, out)
                self.assertIn('FAIL §6.4: <svg id=', out)
                # Then the chart checks; the last swatch is not even XML.
                self.assertTrue('FAIL §3.2: root data-hp' in out or 'FAIL §3.1: not well-formed' in out, out)
        for name, other in [
            ('sparkline', b'<svg class="hp-spark" viewBox="0 0 10 10"><path/></svg>'),
            ('swatch', b'<svg class="hp-spark swatch"viewBox="0 0 10 10"><rect class="hp-s1"/></svg>'),
            ('hp in another attribute', b'<svg class="icon" aria-label="hp"><path/></svg>'),
        ]:
            with self.subTest(name=name):
                code, out = run('file', self.write('other.html', ok + other))
                self.assertEqual(code, 0, out)

    def test_self_closing_svg(self):
        """A self-closing <svg .../> is a whole element in HTML, so an icon
        written that way does not hide the charts after it."""
        broken = CHART.replace(b'<g class="hp-hover"', b'<g style="x" class="hp-hover"', 1)
        for name, icon in [
            ('self-closing', b'<svg class="icon" viewBox="0 0 1 1" aria-hidden="true"/>'),
            ('self-closing, no attributes', b'<svg/>'),
            ('quoted > and />', b'<svg class="icon" aria-label="a > b />"/>'),
            ('unquoted value then />', b'<svg class="icon" viewBox=0/><path/></svg>'),
            ('closed', b'<svg class="icon" aria-label="a > b"><path/></svg>'),
        ]:
            with self.subTest(name=name):
                page = b'<!doctype html><p>' + icon + b'</p>' + broken + TABLE
                self.assertEqual([cid for cid, _ in hpcheck.find_charts(page)], ['lt'])
                code, out = run('file', self.write('page.html', page))
                self.assertEqual(code, 1, out)
                self.assertIn('FAIL §3.6: svg#lt > g.hp-hover carries the attribute style', out)
        # A self-closing svg that claims to be a chart is reported, not skipped.
        code, out = run('file', self.write('empty.html', b'<p><svg id="e" class="hp" data-hp="1"/></p>' + CHART))
        self.assertEqual(code, 1, out)
        self.assertIn(', ' + os.path.join(self.tmp, 'empty.html') + ' #e', out)

    def test_svg_text_that_is_not_a_tag(self):
        """The text '<svg' in a comment, in another tag's attribute value,
        in raw text or in a template does not hide the charts after it: a
        second chart that holds <script> still fails §3.6."""
        bad = (CHART.replace(b'id="lt"', b'id="lu"').replace(b'lt-', b'lu-')
               .replace(b'<metadata', b'<script>alert(1)</script><metadata', 1))
        bad_table = TABLE.replace(b'lt-', b'lu-')
        for name, stray in [
            ('comment', b'<!-- old: <svg class="hp-icon"> -->'),
            ('unclosed comment marker in a comment', b'<!-- a <!-- <svg> --!>'),
            ('empty comments', b'<!--><!---><svg class="icon"><path/></svg>'),
            ('attribute value', b'<button data-icon="<svg>">x</button>'),
            ('single-quoted attribute value', b"<i data-x='<svg class=\"hp\">'></i>"),
            ('script', b'<script type="text/template"><svg class="hp-icon"></script>'),
            ('textarea', b'<textarea><svg></textarea>'),
            ('title, upper case', b'<TITLE>a <svg> b</TITLE>'),
            ('bogus comment', b'<![CDATA[ <svg> ]]><? <svg> ?>'),
            ('template', b'<template><svg class="hp-icon"></template>'),
        ]:
            with self.subTest(name=name):
                page = b'<!doctype html><body>' + CHART + TABLE + stray + bad + bad_table
                self.assertEqual([cid for cid, _ in hpcheck.find_charts(page)], ['lt', 'lu'])
                code, out = run('file', self.write('page.html', page))
                self.assertEqual(code, 1, out)
                self.assertIn('FAIL §3.6: chart holds <script>', out)
                # With the stray text before the only chart, the failure is
                # still §3.6, not a missing chart.
                code, out = run('file', self.write('one.html', stray + bad + bad_table))
                self.assertEqual(code, 1, out)
                self.assertIn('FAIL §3.6: chart holds <script>', out)
                self.assertNotIn('§3.1: no chart', out)
        # Inside SVG a <title> or <style> is not raw text, and a CDATA
        # section runs to ']]>', so the charts around them are still found.
        inner = CHART.replace(b'<g class="hp-hover"', b'<style><![CDATA[ </svg> <svg> ]]></style><g class="hp-hover"', 1)
        page = b'<!doctype html><body>' + inner + TABLE + bad + bad_table
        self.assertEqual([cid for cid, _ in hpcheck.find_charts(page)], ['lt', 'lu'])

    def test_fragment_that_starts_with_a_chart(self):
        """A poll response is the chart, then its table: a page fragment,
        whatever its first bytes. A file that is one <svg> is one chart."""
        frag = self.write('frag.html', CHART + b'\n<details><summary>Table</summary>' + TABLE + b'</details>\n')
        code, out = run('file', frag)
        self.assertEqual(code, 0, out)
        bad = self.write('bad.html', CHART + TABLE.replace(b'<td>42 ms</td>', b'<td>1</td>'))
        code, out = run('file', bad)
        self.assertEqual(code, 1, out)
        self.assertIn('FAIL §3.8: row lt-r-f9457bc2 holds', out)
        self.assertEqual(run('file', self.write('chart.html', b'\n' + CHART + b'\n'), '--table',
                             self.write('t.html', TABLE))[0], 0)
        # A .svg file is one chart, so anything after it is not XML.
        code, out = run('file', self.write('frag.svg', CHART + TABLE))
        self.assertEqual(code, 1, out)
        self.assertIn('FAIL §3.1: not well-formed XML', out)

    def test_style_element_in_a_page_warns(self):
        """A standalone file may carry its theme in <style>; inlined in a
        page, a strict CSP refuses it (§7), which is a warning."""
        styled = CHART.replace(b'<g class="hp-hover"', b'<style>.hp{color:red}</style><g class="hp-hover"', 1)
        self.assertEqual(run('file', self.write('c.svg', styled)), (0, f'PASS {self.tmp}{os.sep}c.svg\n'
                                                                       'hpcheck: 0 failure(s), 0 warning(s)\n'))
        code, out = run('file', self.write('p.html', b'<!doctype html><body>' + styled + TABLE))
        self.assertEqual(code, 0, out)
        self.assertIn('WARN §7: chart lt holds a <style> element', out)
        self.assertEqual(run('file', '--strict', self.write('p.html', b'<body>' + styled))[0], 1)

    def test_no_chart(self):
        self.assertEqual(run('file', self.write('p.html', b'<p>hello</p>'))[0], 1)
        self.assertEqual(run('file', os.path.join(self.tmp, 'missing.svg'))[0], 2)


# ---- A fake server ---------------------------------------------------------------------


class Fake(BaseHTTPRequestHandler):
    """Serves the line-time reference as a live chart. Faults (a set on the
    server) break one behaviour each."""

    protocol_version = 'HTTP/1.0'

    def log_message(self, *args):
        pass

    def chart(self, width: int) -> bytes:
        return CHART.replace(b'viewBox="0 0 240 120"', b'viewBox="0 0 %d 120"' % width) + TABLE

    def send(self, status: int, body: bytes = b'', headers: dict | None = None):
        self.send_response(status)
        self.send_header('Content-Type', 'text/html; charset=utf-8')
        for k, v in (headers or {}).items():
            self.send_header(k, v)
        self.send_header('Content-Length', str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        faults = self.server.faults
        u = urlsplit(self.path)
        q = {k: v[0] for k, v in parse_qs(u.query, keep_blank_values=True).items()}
        if 'crash' in faults and q.get('hp-x0') == '1_0':
            return self.send(500)
        if u.path == '/':
            return self.send(200, b'<!doctype html><main>' + self.chart(240) + b'</main>')
        if u.path == '/stream':
            self.send_response(200)
            self.send_header('Content-Type', 'text/event-stream')
            self.end_headers()
            frame = self.chart(240).decode()
            if 'cr' in faults:
                frame = frame.replace('Latency', 'Lat\rency', 1)
            eol = '\r\n' if 'crlf' in faults else '\n'  # CRLF framing is fine
            retry = '' if 'no-retry' in faults else 'retry: 2000' + eol
            for i in range(2):
                lines = ''.join(f'data: {line}{eol}' for line in frame.split('\n'))
                self.wfile.write(f'{retry if i == 0 else ""}id: {i}{eol}{lines}{eol}'.encode())
            return
        if u.path != '/chart':
            return self.send(404)
        try:
            w = float(q.get('hp-w', ''))
            width = 240 if not (w > 0 and w < float('inf')) else int(min(max(w, 50), 4096))
        except ValueError:
            width = 240
        if 'fixed-width' in faults:
            width = 240
        body = self.chart(width)
        if 'nan-width' in faults and not re.fullmatch(r'[0-9.]+', q.get('hp-w', '0')):
            body = body.replace(b'viewBox="0 0 240 ', b'viewBox="0 0 NaN ')
        # A brush zooms only when both ends are times in the key form (this
        # fake reads no other form); anything else is a poll.
        ends = [hpcheck.time_key_ms(q.get(k, '')) for k in ('hp-x0', 'hp-x1')]
        if None not in ends:
            if 'brush-ignored' in faults:
                return self.send(204)
            return self.send(200, body, {'HX-Push-Url': '/?zoomed'})
        tag = '"t%d"' % width
        sent = self.headers.get('HX-PTag', '').strip()
        sent = sent[2:] if sent.startswith('W/') else sent
        if 'no-304' not in faults and sent.strip('"') == tag.strip('"'):
            return self.send(304, b'', {'HX-PTag': tag})
        self.send(200, body, {'HX-PTag': tag})


CONFIG = {
    'level': 3, 'pages': ['/'],
    'charts': [{'url': '/chart', 'ptag': True, 'autosize': True, 'table': True,
                'brush': '/chart', 'select': '/chart'}],
    'sse': [{'url': '/stream', 'frames': 2, 'timeout': 5}],
}


class ClientTest(unittest.TestCase):
    """hpcheck's connections, to a server that answers GET /N with N and
    closes after `most` answers on one connection, without saying so."""

    def serve(self, most: int) -> tuple[hpcheck.Client, list]:
        opened = []

        class Counting(BaseHTTPRequestHandler):
            protocol_version = 'HTTP/1.1'

            def setup(self):
                super().setup()
                opened.append(self)
                self.answers = 0

            def do_GET(self):
                self.send_response(200)
                self.send_header('Content-Length', str(len(self.path)))
                self.end_headers()
                self.wfile.write(self.path.encode())
                self.answers += 1
                self.close_connection = self.answers >= most

            def log_message(self, *args):
                pass

        srv = ThreadingHTTPServer(('127.0.0.1', 0), Counting)
        self.addCleanup(srv.server_close)
        self.addCleanup(srv.shutdown)
        threading.Thread(target=srv.serve_forever, daemon=True).start()
        client = hpcheck.Client(f'http://127.0.0.1:{srv.server_address[1]}')
        self.addCleanup(client.close)
        return client, opened

    def test_one_connection(self):
        client, opened = self.serve(100)
        self.assertEqual([client.get(f'/{n}')[2] for n in range(20)], [b'/%d' % n for n in range(20)])
        self.assertEqual(len(opened), 1)

    def test_closed_by_the_server(self):
        client, opened = self.serve(2)
        self.assertEqual([client.get(f'/{n}')[2] for n in range(6)], [b'/%d' % n for n in range(6)])
        self.assertEqual(len(opened), 3)

    def test_no_second_try_on_a_new_connection(self):
        client, _ = self.serve(100)
        for kept, tries in ((False, 1), (True, 2)):
            if kept:
                client.get('/')
            with self.subTest(kept=kept), mock.patch.object(client, '_get', side_effect=ConnectionResetError) as get:
                self.assertRaises(ConnectionResetError, client.get, '/')
                self.assertEqual(get.call_count, tries)


class ServerTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.mkdtemp(prefix='hpcheck-')
        self.addCleanup(shutil.rmtree, self.tmp)
        self.config = os.path.join(self.tmp, 'hpcheck.json')
        with open(self.config, 'w', encoding='utf-8', newline='\n') as f:

            json.dump(CONFIG, f)

    def check(self, *faults: str, strict: bool = False) -> tuple[int, str]:
        srv = ThreadingHTTPServer(('127.0.0.1', 0), Fake)
        srv.daemon_threads = True
        srv.faults = set(faults)
        t = threading.Thread(target=srv.serve_forever, daemon=True)
        t.start()
        try:
            args = ['server', f'http://127.0.0.1:{srv.server_address[1]}', '--config', self.config]
            return run(*args, *(['--strict'] if strict else []))
        finally:
            srv.shutdown()
            srv.server_close()

    def test_good_server(self):
        code, out = self.check()
        self.assertEqual(code, 0, out)
        self.assertNotIn('WARN', out)

    def test_faults(self):
        for fault, code, want in [
            ('no-304', 1, 'FAIL §4.5: HX-PTag'),
            ('crash', 1, 'FAIL §5.3: 500 for a brush'),
            ('cr', 1, 'FAIL §3.6: a raw CR inside a line'),
            ('no-retry', 0, 'WARN §4.5: no retry:'),
            ('fixed-width', 0, 'WARN §4.6: hp-w asks for width'),
            ('brush-ignored', 0, 'WARN §5.3: a brush across the chart was not answered as a zoom (status 204)'),
            ('nan-width', 1, "FAIL §3.2: viewBox size 'NaN' is not a positive number"),
        ]:
            with self.subTest(fault=fault):
                got, out = self.check(fault)
                self.assertEqual(got, code, out)
                self.assertIn(want, out)
        self.assertEqual(self.check('no-retry', strict=True)[0], 1)
        self.assertEqual(self.check('brush-ignored', strict=True)[0], 1)

    def test_crlf_stream(self):
        """An event stream may end its lines with CRLF; only a CR inside a
        fragment's line is a fault."""
        code, out = self.check('crlf')
        self.assertEqual(code, 0, out)
        code, out = self.check('crlf', 'cr')
        self.assertEqual(code, 1, out)
        self.assertIn('FAIL §3.6: a raw CR inside a line', out)

    def test_level_1_skips_live_checks(self):
        self.assertEqual(self.check('no-304', 'cr')[0], 1)
        with open(self.config, 'w', encoding='utf-8', newline='\n') as f:
            json.dump({**CONFIG, 'level': 1}, f)
        code, out = self.check('no-304', 'cr')
        self.assertEqual(code, 0, out)

    def test_spawn(self):
        """--spawn starts the server on a port, checks it and stops it."""
        cmd = f'"{sys.executable}" "{os.path.abspath(__file__)}" --serve {{port}}'
        code, out = run('server', 'http://127.0.0.1:8080', '--config', self.config, '--spawn', cmd)
        self.assertEqual(code, 0, out)
        port = int(re.search(r'checking http://127\.0\.0\.1:(\d+)', out).group(1))

        with self.assertRaises(OSError):
            socket.create_connection(('127.0.0.1', port), timeout=1).close()

    def test_spawn_failure(self):
        cmd = f'"{sys.executable}" -c "raise SystemExit(3)"'
        code, out = run('server', 'http://127.0.0.1:8080', '--config', self.config, '--spawn', cmd)
        self.assertEqual(code, 2, out)
        self.assertIn('exited with 3', out)

    def test_spawn_port_taken(self):
        """--port names a port another server holds: a usage error, never
        a check of that other server."""
        with socket.socket() as busy:
            busy.bind(('127.0.0.1', 0))
            busy.listen()
            port = busy.getsockname()[1]
            cmd = f'"{sys.executable}" "{os.path.abspath(__file__)}" --serve {{port}}'
            code, out = run('server', 'http://127.0.0.1:8080', '--config', self.config, '--spawn', cmd,
                            '--port', str(port))
        self.assertEqual(code, 2, out)
        self.assertIn('already listens', out)
        self.assertNotIn('checking', out)

    def test_spawned_server_dies(self):
        """The port is taken after the check that it is free (a race), so
        the spawned server cannot bind and exits, while another server
        answers. hpcheck must not pass: it reports the exit."""
        other = ThreadingHTTPServer(('127.0.0.1', 0), Fake)
        other.daemon_threads = True
        other.faults = set()
        port = other.server_address[1]
        threading.Thread(target=other.serve_forever, daemon=True).start()
        # A server that fails to bind: it exits a moment after it starts.
        cmd = f'"{sys.executable}" -c "import time; time.sleep(0.3); raise SystemExit(1)"'
        real = hpcheck._listening
        first = [True]

        def listening(host, p):  # the free-port check ran before the other server took the port
            if first[0]:
                first[0] = False
                return False
            return real(host, p)

        try:
            with mock.patch.object(hpcheck, '_listening', listening):
                code, out = run('server', 'http://127.0.0.1:8080', '--config', self.config, '--spawn', cmd,
                                '--port', str(port))
        finally:
            other.shutdown()
            other.server_close()
        self.assertNotEqual(code, 0, out)
        self.assertIn('exited with 1', out)

    def test_spawn_interrupted(self):
        """Ctrl-C while the server starts up stops the server too."""
        children = []
        real_popen = subprocess.Popen

        def popen(*a, **kw):
            p = real_popen(*a, **kw)
            children.append(p)
            return p

        calls = [0]

        def sleep(_s):
            calls[0] += 1
            if calls[0] >= 3:
                raise KeyboardInterrupt

        cmd = f'"{sys.executable}" -c "import time; time.sleep(60)"'
        with mock.patch.object(hpcheck.subprocess, 'Popen', popen), \
                mock.patch.object(hpcheck.time, 'sleep', sleep), self.assertRaises(KeyboardInterrupt):
            hpcheck.spawn(cmd, '127.0.0.1', hpcheck._free_port())
        p = children[0]  # the server; on Windows taskkill follows
        self.assertIsNotNone(p.poll(), 'the server is still running')


if __name__ == '__main__':
    if sys.argv[1:2] == ['--serve']:  # the --spawn test's child: the fake server on a port
        srv = ThreadingHTTPServer(('127.0.0.1', int(sys.argv[2])), Fake)
        srv.daemon_threads = True
        srv.faults = set()
        srv.serve_forever()
    else:
        unittest.main()
