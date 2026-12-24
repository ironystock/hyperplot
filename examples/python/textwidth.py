"""textwidth.py: estimate how wide text is drawn, without fonts or a browser.

A server that renders SVG cannot measure text, and a pie's radius, its
labels and its legend's rows depend on it. This is a port of Go's
internal/textwidth: the advance widths of Helvetica and Arial, which the
system fonts track closely, a little on the wide side. The element charts
(render_el.py, render_treemap.py, render_ranges.py, render_heatmap.py,
render_radar.py, render_units.py), the horizontal ones (render_rows.py), a
bullet's legend and the labels at the ends of lines (render_comparisons.py)
use it; the other charts of render.py count characters instead (LABEL_CHAR).
"""

import unicodedata

# Advance widths in thousandths of an em, for U+0020 to U+007E.
_ASCII = (
    278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278,  # space - /
    556, 556, 556, 556, 556, 556, 556, 556, 556, 556,  # 0-9
    278, 278, 584, 584, 584, 556, 1015,  # : - @
    667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833,  # A-M
    722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611,  # N-Z
    278, 278, 278, 469, 556, 333,  # [ - `
    556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833,  # a-m
    556, 556, 556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500,  # n-z
    334, 260, 334, 584,  # { - ~
)
_OTHERS = {
    0x2212: 0.584, 0x2013: 0.584,  # minus, en dash
    0x2014: 1.0, 0x2026: 1.0,  # em dash, ellipsis
    0x00A0: 0.278, 0x202F: 0.278, 0x2009: 0.278,  # no-break and thin spaces
}
SAFETY = 1.04  # estimates err wide by this much, to absorb the differences between fonts
ELLIPSIS = chr(0x2026)


def _char(c: str) -> float:
    """The width of one character in ems. East Asian wide and fullwidth
    characters and emoji take one, combining marks none, and others 0.6."""
    o = ord(c)
    if 0x20 <= o <= 0x7E:
        return _ASCII[o - 0x20] / 1000
    if o in _OTHERS:
        return _OTHERS[o]
    if unicodedata.category(c) == 'Mn':
        return 0.0
    # (Go lists the wide scripts, which Python cannot ask for, and so takes
    # wide punctuation, such as U+3001, as 0.6, and halfwidth katakana and
    # hangul as 1.)
    return 1.0 if unicodedata.east_asian_width(c) in 'WF' or 0x1F300 <= o <= 0x1FAFF else 0.6


def width(s: str, size: float) -> float:
    """The estimated width of s in px at font size px."""
    em = 0.0
    for c in s:
        em += _char(c)
    return em * size * SAFETY


def truncate(s: str, size: float, room: float) -> str:
    """s when it fits in room px, else its start and an ellipsis, without
    the spaces before it."""
    if width(s, size) <= room:
        return s
    ellipsis, w = _char(ELLIPSIS) * size * SAFETY, 0.0
    for i, c in enumerate(s):
        w += _char(c) * size * SAFETY
        if w + ellipsis > room:
            return s[:i].rstrip() + ELLIPSIS
    return s
