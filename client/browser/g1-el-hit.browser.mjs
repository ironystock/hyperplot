// Gate G1 of ADR 0007 (spike, not spec): real hit testing of the mode el
// prototype in client/hx-plot.js, in Chrome, on charts generated here (no
// Go, no change to plot/ output). Each test answers one question of the
// plan's G1 row and prints what it measured as a TAP diagnostic ("# G1 …");
// docs/design/g1-findings.md records the numbers. Bounds on timings are
// generous, since other pipelines may share the CPU.
//
//   - labels drawn over targets, with and without pointer-events="none" on
//     g.hp-labels: what elementFromPoint (the native title) and the client
//     find;
//   - fill="none" targets with and without pointer-events="all", and a
//     fill-opacity="0" one; a visible mark drawn over a hit-only target;
//   - a target cut by the plot's clip path;
//   - the nearest-anchor fallback (12 px mouse, 24 px touch), and a row
//     without a target whose anchor lies on a neighbour;
//   - keyboard order, ArrowUp/ArrowDown, unconsumed ends, select;
//   - a sideways touch scrub under implicit capture, and a vertical drag
//     that pans the page;
//   - a swap under a resting pointer (snap, and hp-anim with the re-hit),
//     polls that keep the outline, a view-transition swap;
//   - frame time of hit testing at the heatmap cap (2,000 cells) and the
//     treemap cap (500 leaves), against a 2,000-bar band chart;
//   - the halo's colour, and the native <title> beside the client's
//     tooltip, moved aside while active (hyperplot.titleAside).
//
// Run with `npm run test:browser` (see harness.mjs).
import { after, before, test } from 'node:test'
import assert from 'node:assert/strict'
import { cleanup, launch, startStatic, waitFor } from './harness.mjs'

let server
let browser
let page

// ---- Chart generators: spec-shaped mode el markup, written by hand. ----

const r2 = (v) => Math.round(v * 100) / 100
const esc = (s) => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/"/g, '&quot;')
// reading is a row's reading (plan §4.5), the text of its target's <title>.
const reading = (row) => row.t + (row.v.length ? ': ' + row.v.map(([, n, v]) => (n ? n + ' ' : '') + (v === '–' ? 'no data' : v)).join(', ') : '')
const rectD = (x, y, w, h) => `M${r2(x)},${r2(y)}h${r2(w)}v${r2(h)}h${r2(-w)}Z`
const titled = (row) => `<title>${esc(reading(row))}</title>`

function chart({ id, w, h, plot, body, labels = '', labelsNone = true, tips, anim = false, clip = plot, extraHover = '' }) {
  const [l, t, r, b] = clip
  return (
    `<svg xmlns="http://www.w3.org/2000/svg" id="${id}" class="hp${anim ? ' hp-anim' : ''}" viewBox="0 0 ${w} ${h}" width="${w}" height="${h}" role="img" aria-labelledby="${id}-title" tabindex="0" data-hp="1" data-hp-plot="${plot.join(' ')}" font-family="sans-serif" font-size="12">` +
    `<title id="${id}-title">Chart ${id}</title><defs><clipPath id="${id}-clip"><rect x="${l}" y="${t}" width="${r - l}" height="${b - t}"/></clipPath></defs>` +
    `<g class="hp-marks" clip-path="url(#${id}-clip)">${body}</g>` +
    `<g class="hp-labels" aria-hidden="true"${labelsNone ? ' pointer-events="none"' : ''}>${labels}</g>` +
    `<g class="hp-hover" aria-hidden="true">${extraHover}<metadata class="hp-tips">${esc(JSON.stringify(tips))}</metadata></g></svg>`
  )
}

// arc is a ring sector from angle a0 to a1 (radians clockwise from 12 o'clock).
function arc(cx, cy, r0, r1, a0, a1) {
  const P = (r, a) => `${r2(cx + r * Math.sin(a))},${r2(cy - r * Math.cos(a))}`
  const large = a1 - a0 > Math.PI ? 1 : 0
  return `M${P(r1, a0)}A${r1},${r1} 0 ${large} 1 ${P(r1, a1)}L${P(r0, a1)}A${r0},${r0} 0 ${large} 0 ${P(r0, a0)}Z`
}

// pie: a donut of five slices, one of them 0% (a row without a target,
// anchored on the slice boundary as §4.1.1 says: mid-angle, mid-radius),
// with a percentage label over each drawn slice.
const PIE = { cx: 160, cy: 120, r0: 45, r1: 90, vals: [40, 25, 0, 20, 15], names: ['North', 'East', 'Zero', 'South', 'West'] }
function pie(id, labelsNone = true) {
  const { cx, cy, r0, r1, vals, names } = PIE
  let a = 0
  let body = ''
  let labels = ''
  const pts = []
  const rows = []
  vals.forEach((v, i) => {
    const a1 = a + (v / 100) * 2 * Math.PI
    const mid = (a + a1) / 2
    const rm = (r0 + r1) / 2
    const p = [r2(cx + rm * Math.sin(mid)), r2(cy - rm * Math.cos(mid))]
    const row = { t: names[i], k: names[i], v: [[i + 1, 'Share', v + '%']] }
    rows.push(row)
    pts.push(p)
    body +=
      `<g id="${id}-s-${i}" class="hp-series hp-s${i + 1}" data-hp-series="${names[i]}">` +
      (v > 0 ? `<path id="${id}-e-${i}" class="hp-slice" data-hp-i="${i}" d="${arc(cx, cy, r0, r1, a, a1)}" fill="currentColor" stroke="#fff">${titled(row)}</path>` : '') +
      `</g>`
    if (v > 0) labels += `<text class="hp-label" x="${p[0]}" y="${p[1]}" dy="0.32em" text-anchor="middle" fill="#000">${v}%</text>`
    a = a1
  })
  return chart({ id, w: 320, h: 240, plot: [60, 20, 260, 220], body, labels, labelsNone, tips: { mode: 'el', pts, rows } })
}

// wedges: hit-only targets. 0 is fill="none" pointer-events="all" with a
// visible mark drawn over it (not a target), 1 is fill="none" without
// pointer-events (the control), 2 is fill-opacity="0", and row 3 has no
// target, its anchor in empty space.
const WG = { pts: [[85, 70], [235, 70], [85, 175], [235, 175]] }
function wedges(id) {
  const rows = [0, 1, 2, 3].map((i) => ({ t: 'W' + i, k: 'w' + i, v: [[1, 'Score', String(10 * (i + 1))]] }))
  const body =
    `<path class="hp-hit" data-hp-i="0" d="${rectD(20, 20, 130, 100)}" fill="none" pointer-events="all">${titled(rows[0])}</path>` +
    `<path class="hp-hit" data-hp-i="1" d="${rectD(170, 20, 130, 100)}" fill="none">${titled(rows[1])}</path>` +
    `<path class="hp-hit" data-hp-i="2" d="${rectD(20, 130, 130, 90)}" fill="currentColor" fill-opacity="0">${titled(rows[2])}</path>` +
    `<g id="${id}-s-0" class="hp-series hp-s1" data-hp-series="Score"><path class="hp-area" d="${rectD(40, 40, 90, 60)}" fill="currentColor"/></g>`
  return chart({ id, w: 320, h: 240, plot: [20, 20, 300, 220], body, tips: { mode: 'el', pts: WG.pts, rows } })
}

// clipped: target 0 runs past the plot's clip path (x 300 to 400 is drawn
// nowhere); its anchor is 100 px from the clipped part, far beyond 24.
function clipped(id) {
  const rows = [{ t: 'Cut', k: 'cut', v: [[1, '', '1']] }, { t: 'Whole', k: 'whole', v: [[2, '', '2']] }]
  const body =
    `<g class="hp-series hp-s1" data-hp-series="Cut"><path class="hp-tile" data-hp-i="0" d="${rectD(200, 60, 200, 120)}" fill="currentColor">${titled(rows[0])}</path></g>` +
    `<g class="hp-series hp-s2" data-hp-series="Whole"><path class="hp-tile" data-hp-i="1" d="${rectD(20, 60, 160, 120)}" fill="currentColor">${titled(rows[1])}</path></g>`
  return chart({ id, w: 420, h: 240, plot: [20, 20, 300, 220], body, tips: { mode: 'el', pts: [[250, 120], [100, 120]], rows } })
}

// rowBands: a horizontal chart's row bands (plan §4.1.6), bars drawn over them.
function rowBands(id) {
  const rows = []
  const pts = []
  let body = ''
  let bars = ''
  for (let i = 0; i < 5; i++) {
    const y = 20 + 40 * i
    const v = 40 + 30 * i
    rows.push({ t: 'Row ' + i, k: 'r' + i, v: [[1, 'Count', String(v)]] })
    pts.push([80 + v, y + 20])
    body += `<path id="${id}-e-r${i}" class="hp-hit" data-hp-i="${i}" d="${rectD(80, y, 220, 40)}" fill="none" pointer-events="all">${titled(rows[i])}</path>`
    bars += `<path class="hp-bar" d="${rectD(80, y + 8, v, 24)}" fill="currentColor"/>`
  }
  body += `<g id="${id}-s-0" class="hp-series hp-s1" data-hp-series="Count">${bars}</g>`
  return chart({ id, w: 320, h: 240, plot: [80, 20, 300, 220], body, tips: { mode: 'el', pts, rows } })
}

// grid: a heatmap of cols × rowsN cells of cw × ch in one series group.
function grid(id, cols, rowsN, cw, ch, pad = 6) {
  const rows = []
  const pts = []
  let cells = ''
  for (let r = 0; r < rowsN; r++) {
    for (let c = 0; c < cols; c++) {
      const i = r * cols + c
      const row = { t: `C${c} R${r}`, k: 'c' + c, ky: 'r' + r, v: [[1, 'Load', String((i * 37) % 100)]] }
      rows.push(row)
      pts.push([r2(pad + (c + 0.5) * cw), r2(pad + (r + 0.5) * ch)])
      cells += `<path class="hp-cell" data-hp-i="${i}" d="${rectD(pad + c * cw, pad + r * ch, cw, ch)}" fill="currentColor" fill-opacity="${r2(0.15 + ((i * 37) % 100) / 120)}" stroke="#fff" stroke-width="0.5">${titled(row)}</path>`
    }
  }
  const w = 2 * pad + cols * cw
  const h = 2 * pad + rowsN * ch
  const body = `<g id="${id}-s-0" class="hp-series hp-s1" data-hp-series="Load">${cells}</g>`
  return chart({ id, w, h, plot: [pad, pad, w - pad, h - pad], body, tips: { mode: 'el', cols, pts, rows } })
}

// treemap: 25 groups (a 5 × 5 grid of 192 × 120) of 20 leaves (4 × 5) each.
function treemap(id) {
  const rows = []
  const pts = []
  let body = ''
  for (let g = 0; g < 25; g++) {
    const gx = (g % 5) * 192
    const gy = Math.floor(g / 5) * 120
    let leaves = ''
    for (let j = 0; j < 20; j++) {
      const i = g * 20 + j
      const x = gx + (j % 4) * 48
      const y = gy + Math.floor(j / 4) * 24
      const row = { t: `G${g} L${j}`, k: 'l' + j, ky: 'g' + g, v: [[(g % 8) + 1, '', String(i)]] }
      rows.push(row)
      pts.push([x + 24, y + 12])
      leaves += `<path class="hp-tile" data-hp-i="${i}" d="${rectD(x, y, 48, 24)}" fill="currentColor" stroke="#fff">${titled(row)}</path>`
    }
    body += `<g id="${id}-s-${g}" class="hp-series hp-s${(g % 8) + 1}" data-hp-series="G${g}">${leaves}</g>`
  }
  return chart({ id, w: 960, h: 600, plot: [0, 0, 960, 600], body, tips: { mode: 'el', pts, rows } })
}

// bars: the baseline, a band chart of n bars (mode band, arithmetic hit).
function bars(id, n) {
  const bw = 960 / n
  const xs = []
  const rows = []
  let body = ''
  for (let i = 0; i < n; i++) {
    const x = r2((i + 0.5) * bw)
    xs.push(x)
    const row = { t: 'B' + i, k: 'b' + i, v: [[1, 'Count', String(i % 97)]] }
    rows.push(row)
    const hgt = 40 + ((i * 53) % 500)
    body += `<rect class="hp-bar" x="${r2(i * bw + bw * 0.1)}" y="${600 - hgt}" width="${r2(bw * 0.8)}" height="${hgt}" fill="currentColor"><title>${esc('Count · ' + reading(row))}</title></rect>`
  }
  body = `<g class="hp-series hp-s1" data-hp-series="Count">${body}</g>`
  const hl = `<rect class="hp-band-hl" visibility="hidden" x="0" y="0" width="0" height="600" fill="currentColor" fill-opacity="0.08"/>`
  return chart({ id, w: 960, h: 600, plot: [0, 0, 960, 600], body, extraHover: hl, tips: { mode: 'band', xs, bw: r2(bw), top: 0, bottom: 600, rows } })
}

// tiles: two tiles split at x = split, for swaps under a resting pointer.
function tiles(id, split, anim) {
  const rows = [
    { t: 'Tile A', k: 'a', v: [[1, 'Size', '1']] },
    { t: 'Tile B', k: 'b', v: [[2, 'Size', '2']] },
  ]
  const body =
    `<g id="${id}-s-a" class="hp-series hp-s1" data-hp-series="A"><path id="${id}-e-a" class="hp-tile" data-hp-i="0" d="${rectD(20, 20, split - 20, 200)}" fill="currentColor" stroke="#fff">${titled(rows[0])}</path></g>` +
    `<g id="${id}-s-b" class="hp-series hp-s2" data-hp-series="B"><path id="${id}-e-b" class="hp-tile" data-hp-i="1" d="${rectD(split, 20, 300 - split, 200)}" fill="currentColor" stroke="#fff">${titled(rows[1])}</path></g>`
  const pts = [[r2((20 + split) / 2), 120], [r2((split + 300) / 2), 120]]
  return chart({ id, w: 320, h: 240, plot: [20, 20, 300, 220], body, anim, tips: { mode: 'el', pts, rows } })
}

// ---- Pages. ----

// The spike's stylesheet: page layout, and the halo rule W5 adds to Theme.CSS.
const G1CSS = `.grid{display:flex;flex-wrap:wrap;gap:16px;padding:16px;align-items:flex-start}.tall{height:3000px}
.hp .hp-halo{stroke:var(--hp-surface)}`
const REC = `window.__ev = []
window.__sel = []
const who = (n) => n && n.nodeType === 1 ? (n.closest('svg') ? n.closest('svg').id + ':' : '') + n.localName + (n.getAttribute('data-hp-i') != null ? '#' + n.getAttribute('data-hp-i') : '') : String(n)
for (const type of ['pointerdown', 'pointermove', 'pointerup', 'pointercancel']) {
  document.addEventListener(type, (e) => window.__ev.push({ type, pt: e.pointerType, target: who(e.target) }), true)
}
document.addEventListener('htmx:plot:select', (e) => window.__sel.push(e.detail))
window.addEventListener('keydown', (e) => (window.__kd = { key: e.key, prevented: e.defaultPrevented }))
if (location.search.includes('aside')) window.hyperplot.titleAside = true`
const head = (title, extra = '') =>
  `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>G1 ${title}</title>` +
  `<link rel="stylesheet" href="/plot.css"><link rel="stylesheet" href="/g1.css">` +
  `<script src="/htmx.js"></script><script src="/hx-plot.js"></script><script src="/g1-rec.js"></script>${extra}</head><body>`

const serve = (path, type, body, headers = {}) =>
  server.handle(path, (req, res) => {
    res.writeHead(200, { 'content-type': type, 'cache-control': 'no-store', ...headers })
    res.end(body)
  })
// Cross-origin isolated pages get 5 µs timers instead of 100 µs.
const ISOLATED = { 'cross-origin-opener-policy': 'same-origin', 'cross-origin-embedder-policy': 'require-corp', 'cross-origin-resource-policy': 'same-origin' }

const A_SPLIT = 160 // tile A ends at x 160 in frame A,
const B_SPLIT = 260 // and at x 260 in frame B: a pointer resting at x 200 changes tiles

before(async () => {
  server = await startStatic()
  serve('/g1.css', 'text/css; charset=utf-8', G1CSS)
  serve('/g1-rec.js', 'text/javascript; charset=utf-8', REC)

  server.page('/static', head('static') + `<div class="grid">${pie('pa')}${pie('pb', false)}${wedges('wg')}${clipped('cl')}</div></body></html>`)
  server.page('/touch', head('touch') + `<div class="grid">${grid('hm', 12, 4, 24, 24)}${rowBands('rb')}</div><div class="tall"></div></body></html>`)

  // Swaps under a resting pointer.
  for (const [name, anim] of [
    ['snap', false],
    ['anim', true],
  ]) {
    server.page(`/swap-${name}`, head('swap') + `<div id="w" hx-get="/swap-${name}-f" hx-trigger="go" hx-swap="innerMorph">${tiles('tl', A_SPLIT, anim)}</div></body></html>`)
    server.frames(`/swap-${name}-f`, [tiles('tl', B_SPLIT, anim)])
  }
  server.page('/vt', head('vt') + `<div id="w" hx-get="/vt-f" hx-trigger="go" hx-swap="innerMorph transition:true">${tiles('tl', A_SPLIT, false)}</div></body></html>`)
  server.frames('/vt-f', [tiles('tl', B_SPLIT, false)])
  server.page('/poll', head('poll') + `<div id="w" hx-get="/poll-f" hx-trigger="every 300ms" hx-swap="innerMorph">${pie('pp')}</div></body></html>`)
  server.frames('/poll-f', [pie('pp')])

  // Frame time at the caps, cross-origin isolated (finer timers).
  const iso = (path, svg) => serve(path, 'text/html; charset=utf-8', head(path) + `<div class="grid">${svg}</div></body></html>`, ISOLATED)
  iso('/heat', grid('h2', 50, 40, 19.2, 15, 0))
  iso('/tree', treemap('t5'))
  iso('/bars', bars('b2', 2000))

  browser = await launch(server.url)
  page = browser.page
})

after(cleanup)

const noErrors = () => assert.deepEqual(browser.errors.splice(0).map((e) => e.message), [], 'page errors')
const ready = () => waitFor(page, () => window.hyperplot?._ && window.htmx, null, { what: 'the extension' })
const open = async (path) => {
  await page.goto(server.url + path)
  await ready()
  await page.mouse.move(1270, 890)
  await page.waitForTimeout(50)
}

// at returns the client coordinates of viewBox point (x, y) of chart id.
const at = (id, x, y) =>
  page.evaluate(
    ([id, x, y]) => {
      const p = new DOMPoint(x, y).matrixTransform(document.getElementById(id).getScreenCTM())
      return [p.x, p.y]
    },
    [id, x, y],
  )
// state returns the tooltip's heading ('' when hidden) and the outline.
const state = () =>
  page.evaluate(() => {
    const tip = document.querySelector('.hp-tip')
    const f = document.querySelector('path.hp-focus')
    return {
      t: tip && tip.style.display === '' ? (tip.querySelector('.hp-tip-t')?.textContent ?? '') : '',
      focus: f && f.getAttribute('visibility') === 'visible' ? f.getAttribute('d') : '',
    }
  })
const settle = () => page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))))
const moveTo = async (id, x, y) => {
  const [px, py] = await at(id, x, y)
  await page.mouse.move(px, py)
  await settle()
  return state()
}
const stack = (id, x, y) =>
  page.evaluate(
    ([id, x, y]) => {
      const p = new DOMPoint(x, y).matrixTransform(document.getElementById(id).getScreenCTM())
      const name = (n) => n.localName + (n.getAttribute('data-hp-i') != null ? '#' + n.getAttribute('data-hp-i') : n.classList[0] ? '.' + n.classList[0] : '')
      return { top: name(document.elementFromPoint(p.x, p.y)), all: document.elementsFromPoint(p.x, p.y).filter((n) => document.getElementById(id).contains(n)).map(name) }
    },
    [id, x, y],
  )

test('labels over targets: the client finds the slice under a label, with or without pointer-events="none"', async (t) => {
  await open('/static')
  const out = {}
  for (const id of ['pa', 'pb']) {
    // The centre of the label over the first slice.
    const p = await page.evaluate((id) => {
      const l = document.querySelector(`#${id} g.hp-labels text`)
      const b = l.getBBox()
      return [b.x + b.width / 2, b.y + b.height / 2]
    }, id)
    out[id] = { stack: await stack(id, p[0], p[1]), state: await moveTo(id, p[0], p[1]) }
  }
  t.diagnostic('G1 labels ' + JSON.stringify(out))
  // pointer-events="none": the label is not hit at all, so the slice's
  // native title is the browser's, and e.target is the slice.
  assert.equal(out.pa.stack.top, 'path#0')
  assert.equal(out.pa.state.t, 'North')
  // Without it the label is the topmost element (a v1 client shows no
  // title there), but the client looks past it.
  assert.equal(out.pb.stack.top, 'text.hp-label')
  assert.equal(out.pb.state.t, 'North')
  noErrors()
})

test('hit-only targets: fill="none" needs pointer-events="all"; fill-opacity="0" is hit; a visible mark over a target is looked past', async (t) => {
  await open('/static')
  const probe = { all: [60, 30], none: [200, 30], opacity0: [50, 200], over: [85, 70] }
  const out = {}
  for (const [k, [x, y]] of Object.entries(probe)) out[k] = { stack: await stack('wg', x, y), state: (await moveTo('wg', x, y)).t }
  t.diagnostic('G1 hit-only ' + JSON.stringify(out))
  assert.equal(out.all.state, 'W0', 'fill="none" pointer-events="all" is hit')
  assert.equal(out.none.state, '', 'fill="none" alone is not (and its anchor is 53 px away)')
  assert.deepEqual(out.none.stack.all.filter((n) => n.startsWith('path#')), [])
  assert.equal(out.opacity0.state, 'W2', 'fill-opacity="0" is painted, so hit')
  assert.equal(out.over.stack.top, 'path.hp-area', 'the visible mark is on top (it keeps its own native title)')
  assert.equal(out.over.state, 'W0', 'the client looks past it to the target')
  noErrors()
})

test('the plot clip path removes a target from hit testing where it is cut', async (t) => {
  await open('/static')
  const cut = { stack: await stack('cl', 350, 120), state: (await moveTo('cl', 350, 120)).t }
  const kept = { stack: await stack('cl', 280, 120), state: (await moveTo('cl', 280, 120)).t }
  t.diagnostic('G1 clip ' + JSON.stringify({ cut, kept }))
  assert.equal(cut.state, '', 'no hit in the clipped-away part (anchor 100 px away)')
  assert.ok(!cut.stack.all.includes('path#0'), `elementsFromPoint leaves it out: ${cut.stack.all}`)
  assert.equal(kept.state, 'Cut')
  noErrors()
})

test('the nearest-anchor fallback reaches a row without a target: 12 px for a mouse, 24 for touch', async (t) => {
  await open('/static')
  const [ax, ay] = WG.pts[3]
  const m10 = (await moveTo('wg', ax + 10, ay)).t
  const m18 = (await moveTo('wg', ax + 18, ay)).t
  const ring = await moveTo('wg', ax, ay)
  // A touch tap 18 px off the anchor (CDP touch emulation).
  await page.mouse.move(1270, 890)
  const cdp = await page.context().newCDPSession(page)
  let t18
  try {
    await cdp.send('Emulation.setTouchEmulationEnabled', { enabled: true, maxTouchPoints: 1 })
    const [px, py] = await at('wg', ax + 18, ay)
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x: px, y: py }] })
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
    await settle()
    await page.waitForTimeout(50)
    t18 = (await state()).t
  } finally {
    await cdp.send('Emulation.setTouchEmulationEnabled', { enabled: false }).catch(() => {})
    await cdp.detach()
  }
  // The pie's 0% slice is anchored on the boundary of its neighbours: the
  // pointer at its anchor finds a neighbour's target first.
  const zero = await page.evaluate(() => JSON.parse(document.querySelector('#pa metadata.hp-tips').textContent).pts[2])
  const atZero = (await moveTo('pa', zero[0], zero[1])).t
  t.diagnostic('G1 fallback ' + JSON.stringify({ m10, m18, t18, ringD: ring.focus, zeroAnchor: zero, atZeroAnchor: atZero }))
  assert.equal(m10, 'W3')
  assert.equal(m18, '')
  assert.equal(t18, 'W3', 'touch reaches 24 px')
  assert.match(ring.focus, /^M228,175a7,7 0 1 0 14,0a7,7 0 1 0-14,0$/, 'a ring path at the anchor')
  assert.notEqual(atZero, 'Zero', 'a target-less row anchored on another target is unreachable by pointer')
  noErrors()
})

test('the outline: a copy of the target d over a halo in the surface colour', async (t) => {
  await open('/static')
  await moveTo('pa', ...(await page.evaluate(() => JSON.parse(document.querySelector('#pa metadata.hp-tips').textContent).pts[0])))
  const o = await page.evaluate(() => {
    const svg = document.getElementById('pa')
    const f = svg.querySelector('path.hp-focus')
    const h = svg.querySelector('path.hp-halo')
    // Does Chrome resolve var() in a presentation attribute?
    const probe = document.createElementNS('http://www.w3.org/2000/svg', 'path')
    probe.setAttribute('stroke', 'var(--hp-surface)')
    svg.querySelector('.hp-hover').append(probe)
    const pv = getComputedStyle(probe).stroke
    probe.remove()
    return {
      same: f.getAttribute('d') === svg.querySelector('[data-hp-i="0"]').getAttribute('d'),
      order: [...svg.querySelector('.hp-hover').children].map((n) => n.getAttribute('class')).filter(Boolean),
      haloStroke: getComputedStyle(h).stroke,
      haloWidth: getComputedStyle(h).strokeWidth,
      focusStroke: getComputedStyle(f).stroke,
      surface: getComputedStyle(svg).getPropertyValue('--hp-surface').trim(),
      varInPresentationAttribute: pv,
      vectorEffect: getComputedStyle(f).vectorEffect,
    }
  })
  t.diagnostic('G1 outline ' + JSON.stringify(o))
  assert.ok(o.same)
  assert.deepEqual(o.order.slice(-2), ['hp-halo', 'hp-focus'], 'the halo is under the outline')
  assert.equal(o.haloStroke, 'rgb(255, 255, 255)')
  assert.equal(o.vectorEffect, 'non-scaling-stroke')
  await page.mouse.move(1270, 890)
  await settle()
  assert.equal(await page.evaluate(() => document.querySelector('#pa path.hp-halo').getAttribute('visibility')), 'hidden', 'hidden with the outline')
  noErrors()
})

test('the mouse tooltip follows the pointer on both axes', async (t) => {
  await open('/static')
  const pos = []
  for (const [x, y] of [[100, 60], [120, 70]]) {
    const [px, py] = await at('wg', x, y)
    await page.mouse.move(px, py)
    await settle()
    pos.push(await page.evaluate(([px, py]) => {
      const b = document.querySelector('.hp-tip').getBoundingClientRect()
      return { dx: Math.round(b.left - px), dy: Math.round(b.bottom - py) }
    }, [px, py]))
  }
  t.diagnostic('G1 follow ' + JSON.stringify(pos))
  for (const p of pos) assert.deepEqual(p, { dx: 12, dy: -12 })
  noErrors()
})

test('keyboard: data order, ArrowDown and ArrowUp step too, ends are left to the page, Enter selects', async (t) => {
  await open('/static')
  await page.focus('#pa')
  const seen = []
  for (let k = 0; k < 5; k++) {
    await page.keyboard.press(k % 2 ? 'ArrowDown' : 'ArrowRight')
    seen.push(await page.evaluate(() => document.querySelector('.hp-live').textContent))
  }
  await page.keyboard.press('ArrowRight')
  const end = await page.evaluate(() => window.__kd)
  await page.keyboard.press('ArrowUp')
  const mid = await page.evaluate(() => window.__kd)
  await page.keyboard.press('Home')
  await page.keyboard.press('ArrowLeft')
  const start = await page.evaluate(() => window.__kd)
  // Row 2 (0%) has no target: the ring at its anchor.
  await page.keyboard.press('End')
  await page.keyboard.press('ArrowLeft')
  await page.keyboard.press('ArrowLeft')
  const ring = await state()
  await page.keyboard.press('Enter')
  const sel = await page.evaluate(() => window.__sel.at(-1))
  t.diagnostic('G1 keys ' + JSON.stringify({ seen, end, mid, start, ring, sel }))
  assert.deepEqual(seen, ['North: Share 40%', 'East: Share 25%', 'Zero: Share 0%', 'South: Share 20%', 'West: Share 15%'])
  assert.deepEqual(end, { key: 'ArrowRight', prevented: false }, 'past the last row: not consumed')
  assert.deepEqual(mid, { key: 'ArrowUp', prevented: true })
  assert.deepEqual(start, { key: 'ArrowLeft', prevented: false }, 'before the first row: not consumed')
  assert.equal(ring.t, 'Zero')
  assert.match(ring.focus, /a7,7 0 1 0 14,0/)
  assert.deepEqual(sel, { chart: 'pa', x: 'Zero', series: 'Zero', index: 2 }, 'a row without a target: the slot rule')
  noErrors()
})

test('select by pointer: the clicked mark names its series, a target outside every group none', async (t) => {
  await open('/static')
  const click = async (x, y) => {
    // From off the chart, so the tooltip of the last point is not in the
    // way (see the next test).
    await page.mouse.move(1270, 890)
    await settle()
    const [px, py] = await at('wg', x, y)
    await page.mouse.move(px, py)
    await settle()
    await page.evaluate(() => (window.__ev = []))
    await page.mouse.click(px, py)
    await settle()
    return page.evaluate(() => ({ ...window.__sel.at(-1), n: window.__sel.length, ev: window.__ev.filter((e) => e.type !== 'pointermove').map((e) => e.type + ' ' + e.target) }))
  }
  const out = { hitOnly: await click(60, 30), over: await click(85, 70), anchor: await click(WG.pts[3][0] + 8, WG.pts[3][1]) }
  await page.mouse.move(1270, 890)
  await settle()
  const [px, py] = await at('pa', ...(await page.evaluate(() => JSON.parse(document.querySelector('#pa metadata.hp-tips').textContent).pts[1])))
  await page.mouse.move(px, py)
  await settle()
  await page.mouse.click(px, py)
  await settle()
  out.slice = await page.evaluate(() => window.__sel.at(-1))
  t.diagnostic('G1 select ' + JSON.stringify(out))
  const pick = ({ chart, x, series, index }) => ({ chart, x, series, index })
  assert.deepEqual(pick(out.hitOnly), { chart: 'wg', x: 'w0', series: '', index: 0 }, 'a target outside every series group')
  assert.deepEqual(pick(out.over), { chart: 'wg', x: 'w0', series: 'Score', index: 0 }, 'the visible mark clicked names its series')
  assert.deepEqual(pick(out.anchor), { chart: 'wg', x: 'w3', series: 'Score', index: 3 }, 'a row without a target: the slot rule')
  assert.deepEqual(out.slice, { chart: 'pa', x: 'East', series: 'East', index: 1 })
  assert.equal(out.anchor.n, 3, 'one select per click')
  noErrors()
})

test('the pointer-placed tooltip: a move of more than 12 px a frame toward it lands on it and holds the row (finding)', async (t) => {
  await open('/static')
  // From W0 near the chart's top (the tooltip flips below the pointer, so
  // it sits down and right) moving down and right; and from the middle of
  // W2 (tooltip up and right) moving up and right.
  const cases = { down: [[40, 30], 1], up: [[40, 200], -1] }
  const out = {}
  for (const [name, [[x0, y0], dir]] of Object.entries(cases)) {
    for (const s of [8, 12, 16, 24]) {
      await page.mouse.move(1270, 890)
      await settle()
      const [px, py] = await at('wg', x0, y0)
      await page.mouse.move(px, py)
      await settle()
      let on = false
      for (let k = 1; k <= 4; k++) {
        await page.mouse.move(px + s * k, py + dir * s * k)
        await settle()
        on ||= await page.evaluate(([x, y]) => !!document.elementFromPoint(x, y)?.closest('.hp-tip'), [px + s * k, py + dir * s * k])
      }
      out[`${name}${s}`] = on
    }
  }
  t.diagnostic('G1 tooltip-trap ' + JSON.stringify(out))
  assert.equal(out.down8, false)
  assert.equal(out.up8, false)
  noErrors()
})

// touch drives a CDP touch gesture on chart id through viewBox points.
async function touch(id, points, wait = 34) {
  const cdp = await page.context().newCDPSession(page)
  const seen = []
  try {
    await cdp.send('Emulation.setTouchEmulationEnabled', { enabled: true, maxTouchPoints: 1 })
    const client = []
    for (const [x, y] of points) client.push(await at(id, x, y))
    await page.evaluate(() => (window.__ev = []))
    const [x0, y0] = client[0]
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x: x0, y: y0 }] })
    await page.waitForTimeout(wait)
    seen.push((await state()).t)
    for (const [x, y] of client.slice(1)) {
      await cdp.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: [{ x, y }] })
      await page.waitForTimeout(wait)
      seen.push((await state()).t)
    }
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
    await page.waitForTimeout(wait)
  } finally {
    await cdp.send('Emulation.setTouchEmulationEnabled', { enabled: false }).catch(() => {})
    await cdp.detach()
  }
  const ev = await page.evaluate(() => window.__ev)
  return { seen, ev }
}

test('touch: a sideways scrub along a heatmap row moves through its cells under implicit capture', async (t) => {
  await open('/touch')
  const pts = []
  for (let c = 0; c <= 11; c++) pts.push([6 + 24 * c + 12, 6 + 24 + 12])
  const { seen, ev } = await touch('hm', pts)
  const moves = ev.filter((e) => e.type === 'pointermove' && e.pt === 'touch')
  const targets = [...new Set(moves.map((e) => e.target))]
  const cancel = ev.some((e) => e.type === 'pointercancel')
  const scrollY = await page.evaluate(() => scrollY)
  t.diagnostic('G1 scrub ' + JSON.stringify({ seen, moves: moves.length, targets, cancel, scrollY }))
  assert.equal(seen[0], 'C0 R1')
  assert.equal(seen.at(-1), 'C11 R1', 'the scrub reached the last cell')
  assert.ok(new Set(seen).size >= 10, `the tooltip followed the finger: ${seen}`)
  assert.deepEqual(targets, ['hm:path#12'], 'every move went to the pressed cell (implicit capture)')
  assert.ok(!cancel && scrollY === 0)
  noErrors()
})

test('touch: a vertical drag over row bands pans the page and hides the tooltip', async (t) => {
  await open('/touch')
  // Upward, so the page scrolls down (it starts at the top).
  const pts = [[150, 200]]
  for (let k = 1; k <= 10; k++) pts.push([150, 200 - 18 * k])
  const { seen, ev } = await touch('rb', pts)
  const cancel = ev.findIndex((e) => e.type === 'pointercancel')
  // (The compositor scrolls; the main thread sees it a little later.)
  await page.waitForTimeout(400)
  const after = await state()
  const scrollY = await page.evaluate(() => scrollY)
  t.diagnostic('G1 pan ' + JSON.stringify({ seen, cancelAt: cancel, events: ev.map((e) => e.type[7]).join(''), scrollY, after }))
  assert.equal(seen[0], 'Row 4', 'the press shows the row')
  assert.ok(cancel >= 0, 'pointercancel once the page takes the gesture')
  assert.ok(scrollY > 0, `the page scrolled: ${scrollY}`)
  assert.equal(after.t, '', 'the tooltip is hidden')
  noErrors()
})

// swapUnder rests the pointer at x 200 of tiles chart tl, swaps, and samples
// the active row and outline on every frame for ms milliseconds.
async function swapUnder(path, ms) {
  await open(path)
  const first = await moveTo('tl', 200, 120)
  const out = await page.evaluate(
    (ms) =>
      new Promise((done) => {
        const a0 = document.getElementById('tl-e-a')
        const samples = []
        const vt = []
        const t0 = performance.now()
        const [px, py] = (() => {
          const p = new DOMPoint(200, 120).matrixTransform(document.getElementById('tl').getScreenCTM())
          return [p.x, p.y]
        })()
        document.addEventListener('htmx:before:viewTransition', () => vt.push(['before', Math.round(performance.now() - t0)]))
        document.addEventListener('htmx:after:viewTransition', () => vt.push(['after', Math.round(performance.now() - t0)]))
        document.addEventListener('htmx:after:swap', () => vt.push(['swap', Math.round(performance.now() - t0)]))
        const tick = () => {
          const tip = document.querySelector('.hp-tip')
          const f = document.querySelector('#tl path.hp-focus')
          const a = document.getElementById('tl-e-a')
          samples.push({
            ms: Math.round(performance.now() - t0),
            t: tip?.style.display === '' ? tip.querySelector('.hp-tip-t')?.textContent : '',
            focus: f?.getAttribute('visibility') === 'visible' ? f.getAttribute('d') : '',
            aD: a ? getComputedStyle(a).d : '',
            under: document.elementsFromPoint(px, py).slice(0, 2).map((n) => n.localName + (n.id ? '#' + n.id : '')).join(' '),
          })
          if (performance.now() - t0 < ms) requestAnimationFrame(tick)
          else done({ samples, vt, same: a0 === document.getElementById('tl-e-a') })
        }
        htmx.trigger('#w', 'go')
        requestAnimationFrame(tick)
      }),
    ms,
  )
  // Collapse runs of equal samples for the report.
  const runs = []
  for (const s of out.samples) {
    const key = `${s.t}|${s.focus === '' ? '-' : s.focus.slice(0, 12)}|${s.under}`
    if (runs.at(-1)?.key !== key) runs.push({ key, from: s.ms, aD: s.aD.slice(0, 26) })
  }
  return { first, runs, vt: out.vt, same: out.same, last: out.samples.at(-1) }
}

test('a swap under a resting pointer (no hp-anim): the row under the pointer is hit again at once, the target node survives', async (t) => {
  const r = await swapUnder('/swap-snap', 600)
  t.diagnostic('G1 swap-snap ' + JSON.stringify(r))
  assert.equal(r.first.t, 'Tile B')
  assert.equal(r.last.t, 'Tile A', 'the pointer now rests on tile A')
  assert.ok(r.same, 'the morph kept the target element (matched by id)')
  assert.ok(!r.runs.some((x) => x.key.startsWith('|')), 'never hidden')
  noErrors()
})

test('a swap under a resting pointer (hp-anim): the re-hit after duration finds the row the transition moved there', async (t) => {
  const r = await swapUnder('/swap-anim', 900)
  t.diagnostic('G1 swap-anim ' + JSON.stringify(r))
  assert.equal(r.first.t, 'Tile B')
  assert.equal(r.last.t, 'Tile A', 'after the transition, the re-hit finds tile A')
  const firstA = r.runs.find((x) => x.key.startsWith('Tile A'))
  assert.ok(firstA && firstA.from >= 300, `tile A only once the transition ended: ${JSON.stringify(r.runs)}`)
  noErrors()
})

test('a view-transition swap under a resting pointer', async (t) => {
  const r = await swapUnder('/vt', 1200)
  t.diagnostic('G1 vt ' + JSON.stringify(r))
  assert.equal(r.first.t, 'Tile B')
  assert.ok(!r.runs.some((x) => x.key.startsWith('|')), 'the tooltip and outline stay through the transition')
  noErrors()
})

test('polls under a resting pointer keep the outline and halo drawn on every frame', async (t) => {
  for (const q of ['', '?aside']) {
    await open('/poll' + q)
    const p = await page.evaluate(() => JSON.parse(document.querySelector('#pp metadata.hp-tips').textContent).pts[0])
    await moveTo('pp', p[0], p[1])
    const r = await page.evaluate(
      () =>
        new Promise((done) => {
          let n = 0
          let hidden = 0
          let swaps = 0
          let titles = new Set()
          const t0 = document.getElementById('pp-e-0')
          document.addEventListener('htmx:after:swap', () => swaps++)
          const end = performance.now() + 1500
          const tick = () => {
            n++
            for (const s of ['#pp path.hp-focus', '#pp path.hp-halo']) {
              const el = document.querySelector(s)
              if (!el || getComputedStyle(el).visibility !== 'visible') hidden++
            }
            titles.add([...document.querySelectorAll('#pp [data-hp-i]')].map((g) => g.querySelectorAll(':scope>title').length).join(''))
            if (performance.now() < end) requestAnimationFrame(tick)
            else done({ n, hidden, swaps, same: t0 === document.getElementById('pp-e-0'), titles: [...titles] })
          }
          requestAnimationFrame(tick)
        }),
    )
    t.diagnostic(`G1 poll${q} ` + JSON.stringify(r))
    assert.ok(r.swaps >= 3, `swaps: ${r.swaps}`)
    assert.equal(r.hidden, 0, 'no frame without the outline or halo')
    assert.ok(r.same)
    if (q) assert.ok(r.titles.every((s) => /^0111$/.test(s)), `the active slice's title stays aside through every morph: ${r.titles}`)
    else assert.deepEqual(r.titles, ['1111'])
    await page.mouse.move(1270, 890)
    await settle()
    assert.equal(await page.evaluate(() => [...document.querySelectorAll('#pp [data-hp-i]')].map((g) => g.querySelectorAll(':scope>title').length).join('')), '1111', 'every title back once inactive')
  }
  noErrors()
})

test('the native title beside the client tooltip, and moved aside while active', async (t) => {
  await open('/static?aside')
  const pts = await page.evaluate(() => JSON.parse(document.querySelector('#pa metadata.hp-tips').textContent).pts)
  const count = () => page.evaluate(() => [...document.querySelectorAll('#pa [data-hp-i]')].map((g) => g.querySelectorAll(':scope>title').length).join(''))
  await moveTo('pa', ...pts[0])
  const on0 = await count()
  await moveTo('pa', ...pts[1])
  const on1 = await count()
  const text = await page.evaluate(() => document.querySelector('#pa [data-hp-i="0"] > title')?.textContent)
  await page.mouse.move(1270, 890)
  await settle()
  const off = await count()
  // Is a target's title in the accessibility tree under the root's
  // role="img"? (Measured: Chrome exposes each titled target as a
  // graphics-symbol, so moving a title aside renames a node.)
  const axNames = async () => {
    const cdp = await page.context().newCDPSession(page)
    try {
      const { nodes } = await cdp.send('Accessibility.getFullAXTree')
      return nodes.filter((n) => !n.ignored && /Share \d+%/.test(n.name?.value ?? '')).map((n) => `${n.role?.value}: ${n.name.value}`)
    } finally {
      await cdp.detach()
    }
  }
  const ax = await axNames()
  await moveTo('pa', ...pts[0])
  const axAside = await axNames()
  await page.mouse.move(1270, 890)
  await settle()
  // What the markup pays for native titles at the heatmap cap.
  const svg = grid('x', 50, 40, 19.2, 15, 0)
  const titleBytes = [...svg.matchAll(/<title>[^<]*<\/title>/g)].reduce((a, m) => a + m[0].length, 0)
  t.diagnostic('G1 titles ' + JSON.stringify({ on0, on1, text, off, ax, axAside: axAside.length, heatmapBytes: svg.length, titleBytes }))
  assert.equal(ax.length, 8, 'both pies expose their four drawn slices')
  assert.ok(ax.every((n) => n.startsWith('graphics-symbol: ')))
  assert.equal(axAside.length, 7, 'the active slice loses its name while its title is aside')
  assert.equal(on0, '0111')
  assert.equal(on1, '1011')
  assert.equal(text, 'North: Share 40%', 'put back as it was')
  assert.equal(off, '1111')
  noErrors()
})

// frameTime measures, at the chart's cap: elementsFromPoint alone, the
// client's whole render (hit, outline, tooltip fill and placement) at
// random points, tipsOf on an unchanged payload, and the client's own
// pointermove frame callbacks under real mouse moves.
async function frameTime(path, id, { aside = false } = {}) {
  await open(path + (aside ? '?aside' : ''))
  assert.ok(await page.evaluate(() => crossOriginIsolated), 'isolated: 5 µs timers')
  const [l, tp, r, b] = (await page.evaluate((id) => document.getElementById(id).getAttribute('data-hp-plot'), id)).split(' ').map(Number)
  await moveTo(id, (l + r) / 2, (tp + b) / 2)
  const run = () =>
    page.evaluate(
      ([id, l, tp, r, b]) => {
        const svg = document.getElementById(id)
        const m = svg.getScreenCTM()
        let seed = 7
        const rnd = () => ((seed = (seed * 16807) % 2147483647) / 2147483647)
        const pts = Array.from({ length: 400 }, () => {
          const p = new DOMPoint(l + rnd() * (r - l), tp + rnd() * (b - tp)).matrixTransform(m)
          return [p.x, p.y]
        })
        const stats = (a) => {
          const s = [...a].sort((x, y) => x - y)
          const q = (f) => +s[Math.min(s.length - 1, Math.floor(f * s.length))].toFixed(3)
          return { median: q(0.5), p95: q(0.95), max: +s.at(-1).toFixed(3), mean: +(a.reduce((x, y) => x + y, 0) / a.length).toFixed(3) }
        }
        const efp = pts.map(([x, y]) => {
          const t0 = performance.now()
          document.elementsFromPoint(x, y)
          return performance.now() - t0
        })
        const c = hyperplot._.cur()
        const rend = pts.map(([x, y]) => {
          c.x = x
          c.y = y
          const t0 = performance.now()
          hyperplot._.render()
          return performance.now() - t0
        })
        const tips = Array.from({ length: 50 }, () => {
          const t0 = performance.now()
          hyperplot._.tips(svg)
          return performance.now() - t0
        })
        // (A render that hits nothing hides and drops cur; every point here is on a target.)
        return { elementsFromPoint: stats(efp), render: stats(rend), tipsOf: stats(tips), rows: hyperplot._.tips(svg).rows.length, alive: hyperplot._.cur() === c }
      },
      [id, l, tp, r, b],
    )
  const x1 = await run()
  const cdp = await page.context().newCDPSession(page)
  let x4
  try {
    await cdp.send('Emulation.setCPUThrottlingRate', { rate: 4 })
    x4 = await run()
  } finally {
    await cdp.send('Emulation.setCPUThrottlingRate', { rate: 1 })
    await cdp.detach()
  }
  // Real mouse moves: time the client's own frame callbacks.
  await page.evaluate(() => {
    window.__raf = []
    const raf = window.requestAnimationFrame
    window.requestAnimationFrame = (fn) =>
      raf((ts) => {
        const t0 = performance.now()
        fn(ts)
        window.__raf.push(performance.now() - t0)
      })
  })
  const [sx, sy] = await at(id, l + 2, tp + (b - tp) * 0.37)
  const [ex, ey] = await at(id, r - 2, tp + (b - tp) * 0.63)
  await page.mouse.move(sx, sy)
  await page.mouse.move(ex, ey, { steps: 120 })
  await settle()
  const cb = await page.evaluate(() => {
    const s = [...window.__raf].sort((x, y) => x - y)
    return { frames: s.length, median: +s[Math.floor(s.length / 2)].toFixed(3), p95: +s[Math.floor(0.95 * s.length)].toFixed(3), max: +s.at(-1).toFixed(3) }
  })
  return { x1, x4, mouse: cb }
}

for (const [name, path, id] of [
  ['heatmap cap, 2,000 cells', '/heat', 'h2'],
  ['treemap cap, 500 leaves', '/tree', 't5'],
  ['baseline: band chart of 2,000 bars', '/bars', 'b2'],
]) {
  test(`frame time of hit testing: ${name}`, async (t) => {
    const r = await frameTime(path, id)
    t.diagnostic(`G1 frame ${id} ` + JSON.stringify(r))
    assert.ok(r.x1.alive && r.x4.alive, 'every render hit a row')
    // Generous: a frame is 16.7 ms, and the CPU may be shared.
    assert.ok(r.x1.render.median < 8, `render median ${r.x1.render.median} ms`)
    noErrors()
  })
}

test('frame time with the title moved aside on every activation (heatmap cap)', async (t) => {
  const r = await frameTime('/heat', 'h2', { aside: true })
  t.diagnostic('G1 frame h2-aside ' + JSON.stringify(r))
  assert.ok(r.x1.render.median < 8)
  noErrors()
})
