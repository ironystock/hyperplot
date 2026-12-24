// rows.mjs: the rows of a chart whose categories run down its left side,
// a horizontal chart (horizontal.mjs) or a funnel (funnel.mjs), as Go's
// plot/horizontal.go lays them out: a band per category, its label in the
// left margin, and the row band that is its target, which covers the
// band's step across the whole plot, paints nothing and takes every
// pointer event.
import { num } from './common.mjs'
import { textWidth, truncate } from './textwidth.mjs'
import { xmlText } from './wire.mjs'

const F = 12 // the font size
export const BAR_WIDTH = 24 // the thickest a bar or a box is drawn
export const BAR_GAP = 2 // between bars side by side
export const ROW_PAD = 8 // the room a row of automatic height has beside its bars
export const ROW_TEXT = F + 6 // the least height its label takes
export const MIN_ROW = 24 // the least height of a pointer's target (WCAG 2.2, 2.5.8)
export const ROW_LABEL_GAP = 2 // the least room between the labels of two rows
export const LABEL_X = 8 // px between the plot and the labels left of it
const MIN_LEFT = 24
const [MIN_HEIGHT, MAX_HEIGHT] = [50, 32768]

export const BAND_PAINT = 'fill="none" pointer-events="all"'

/** autoHeight is the height of a chart without one that needs h px. */
export const autoHeight = (h) => Math.ceil(Math.min(Math.max(h, MIN_HEIGHT), MAX_HEIGHT))

/** bands divides T to B into n rows: step px apart, each with a band of 0.8 of it (bw) from start(i), about centre(i). */
export function bands(n, T, B) {
  const step = (B - T) / Math.max(1, n - 0.2 + 0.2)
  const bw = step * (1 - 0.2)
  const top = T + (B - T - step * (n - 0.2)) * 0.5
  const start = (i) => top + step * i
  return { step, bw, start, centre: (i) => start(i) + bw / 2 }
}

/** sideBySide returns where the gi-th of n bars or boxes side by side starts in a band, and how thick it is: at most BAR_WIDTH, BAR_GAP apart. */
export function sideBySide({ bw }, gi, n) {
  if (n <= 1) {
    const thick = Math.min(BAR_WIDTH, bw)
    return { offset: (bw - thick) / 2, thick }
  }
  let gap = BAR_GAP
  let thick = (bw - gap * (n - 1)) / n
  if (thick < 1) [gap, thick] = [0, bw / n]
  thick = Math.min(thick, BAR_WIDTH)
  const group = thick * n + gap * (n - 1)
  return { offset: (bw - group) / 2 + gi * (thick + gap), thick }
}

/** thin keeps every k-th of labels, each { from, to }, for the smallest k at which they are gap px apart. */
export function thin(labels, gap) {
  for (let k = 1; k < labels.length; k++) {
    const kept = labels.filter((_, i) => i % k === 0)
    if (kept.every((l, i) => i === 0 || l.from - kept[i - 1].to >= gap)) return kept
  }
  return labels.slice(0, 1)
}

/**
 * rowLabels returns the labels of the rows cats, [{ i, text, y }], and the
 * margin they need (width): the widest, up to a third of the chart, where
 * they are cut. Labels too close together are thinned.
 */
export function rowLabels(cats, band, chartWidth) {
  const max = Math.max(chartWidth / 3 - LABEL_X, 0)
  const all = cats.flatMap((c, i) => {
    if (c === '') return []
    const y = band.centre(i)
    return [{ i, text: truncate(c, F, max), y, from: y - F / 2, to: y + F / 2 }]
  })
  const widest = Math.max(0, ...all.map((l) => textWidth(l.text, F)))
  return { labels: thin(all, ROW_LABEL_GAP), width: Math.max(widest + LABEL_X, MIN_LEFT) }
}

/** rowAxis writes g.hp-axis-y of the rows' labels, right-aligned beside the plot. */
export const rowAxis = (labels, L) => '<g class="hp-axis hp-axis-y" aria-hidden="true">' +
  labels.map((l) => `<text class="hp-tick" x="${num(L - LABEL_X)}" y="${num(l.y)}" dy="0.32em" text-anchor="end" fill="currentColor" fill-opacity="0.7">${xmlText(l.text)}</text>`).join('') + '</g>'

/** rowBand is the path of row i's target: its step across the whole plot, so that the rows leave no gap between them. */
export function rowBand(band, i, L, R) {
  const [y, half] = [band.centre(i), band.step / 2]
  return `M${num(L)},${num(y - half)}H${num(R)}V${num(y + half)}H${num(L)}Z`
}
