// textwidth.mjs: estimated text widths, from the advance widths of
// Helvetica and Arial, as Go's internal/textwidth has them. A server cannot
// measure text; these err slightly wide. The older charts' margins and
// labels use render.mjs's 6.6 px a character.

// Advance widths of U+0020 to U+007E, in thousandths of an em.
const ASCII = [
  278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278, // space - /
  556, 556, 556, 556, 556, 556, 556, 556, 556, 556, // 0-9
  278, 278, 584, 584, 584, 556, 1015, // : - @
  667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, // A-M
  722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, // N-Z
  278, 278, 278, 469, 556, 333, // [ - `
  556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, // a-m
  556, 556, 556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, // n-z
  334, 260, 334, 584, // { - ~
]

const SAFETY = 1.04 // absorbs the differences between fonts

const OTHER = {
  0x2212: 0.584, // minus
  0x2013: 0.584, // en dash
  0x2014: 1, // em dash
  0x2026: 1, // ellipsis
  0xa0: 0.278, // no-break space
  0x2009: 0.278, // thin space
  0x202f: 0.278, // narrow no-break space
}

const MARK = /\p{Mn}/u // combining marks take no space
// East Asian wide and fullwidth characters, and emoji, take about one em.
const WIDE = /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}\u{ff01}-\u{ff60}\u{1f300}-\u{1faff}]/u

function advance(c) {
  const o = c.codePointAt(0)
  if (o >= 0x20 && o <= 0x7e) return ASCII[o - 0x20] / 1000
  if (o in OTHER) return OTHER[o]
  if (MARK.test(c)) return 0
  return WIDE.test(c) ? 1 : 0.6
}

/** textWidth estimates the width of s in px at the given font size. */
export function textWidth(s, size) {
  let em = 0
  for (const c of String(s)) em += advance(c)
  return em * size * SAFETY
}

/** truncate shortens s with an ellipsis so that its estimated width fits in max px, without a space before the ellipsis; s unchanged when it fits. */
export function truncate(s, size, max) {
  if (textWidth(s, size) <= max) return s
  let w = textWidth('…', size)
  let out = ''
  for (const c of s) {
    w += advance(c) * size * SAFETY
    if (w > max) break
    out += c
  }
  return `${out.trimEnd()}…`
}
