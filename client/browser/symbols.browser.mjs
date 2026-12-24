// Dots drawn as symbols (path.hp-dot, spec/spec.md §3.3 "Dot symbols") in
// a real browser, on static pages (no Go). On the dot-symbols-xy fixture:
// the pointer, the keyboard and select find every symbol as they find a
// circle; the tooltip's key is painted as the point's symbol, pixel for
// pixel, in light and in forced colours, and the legend key keeps its
// series colour; a symbol the page's CSS hides is skipped. On charts
// written here with the fixture's outlines: a morph where a filter drops a
// point, so that elements change symbol, never draws a shape between two
// symbols (while a point that only moves still tweens); a slide whose
// window changes length moves each symbol without scaling it; and with
// hx-plot-marks.js in mode x, data-hp-active and select land on a path.
// With hx-plot-tween.js forced, as in a browser whose CSS cannot set d,
// the client still finds every symbol after a value change.
//
// Run with `npm run test:browser` (see harness.mjs).
import { after, before, test } from 'node:test'
import assert from 'node:assert/strict'
import { cleanup, fixture, launch, shot, startStatic, waitFor } from './harness.mjs'

const FIXTURE = fixture('dot-symbols-xy/chart.svg')
const numbers = (s) => s.match(/-?[\d.]+/g).map(Number)
const r2 = (v) => +v.toFixed(2)

// OUTLINE[symbol] is the outline of a symbol of r 4 as offsets from its
// centre, read from the fixture's dots.
const OUTLINE = {}
for (const [, d, symbol] of FIXTURE.matchAll(/<path class="hp-dot[^>]*? d="([^"]+)"[^>]*? data-hp-symbol="([\w-]+)"/g)) {
  const [cx, cy, , , ...at] = numbers(d)
  OUTLINE[symbol] ??= at.map((v, i) => v - (i % 2 ? cy : cx))
}

// dot returns a dot as a server writes it: a circle, or a symbol's path.
function dot(symbol, x, y, { key, r = 4 } = {}) {
  const attrs = `fill="currentColor" stroke="#fff" stroke-width="2"`
  const k = key ? ` data-hp-key="${key}"` : ''
  if (!symbol) return `<circle class="hp-dot" cx="${x}" cy="${y}" r="${r}" ${attrs}${k}/>`
  const o = OUTLINE[symbol].map((v, i) => r2((v * r) / 4 + (i % 2 ? y : x)))
  let d = `M${x},${y}H${x}V${y}M${o[0]},${o[1]}`
  for (let i = 2; i < o.length; i += 2) d += `L${o[i]},${o[i + 1]}`
  return `<path class="hp-dot" d="${d}Z" ${attrs} stroke-linejoin="round"${symbol === 'x' ? ' paint-order="stroke"' : ''} data-hp-symbol="${symbol}"${k}/>`
}

const [L, R, T, B] = [30, 390, 10, 190]
// svg returns a 400 × 200 chart #c over the x window [d0, d1], with marks
// inside g.hp-marks.
const svg = (d0, d1, marks, tips) =>
  `<svg xmlns="http://www.w3.org/2000/svg" id="c" class="hp hp-anim" viewBox="0 0 400 200" width="400" height="200" role="img" aria-label="Events" tabindex="0" ` +
  `data-hp="1" data-hp-plot="${L} ${T} ${R} ${B}" data-hp-x="linear ${d0} ${d1}" data-hp-y="linear 0 10"><g class="hp-marks">${marks}</g>` +
  `<g class="hp-hover" aria-hidden="true"><line class="hp-crosshair" visibility="hidden" x1="${L}" x2="${L}" y1="${T}" y2="${B}" stroke="currentColor"/>` +
  `<metadata class="hp-tips">${JSON.stringify(tips)}</metadata></g></svg>`

// scatter draws points [{x, y, s: symbol, id}] in one series, in mode xy.
const scatter = (points) =>
  svg(
    0,
    10,
    `<g id="c-s-1" class="hp-series hp-s1" data-hp-series="Events">${points.map((p) => dot(p.s, p.x, p.y)).join('')}</g>`,
    { mode: 'xy', pts: points.map((p) => [p.x, p.y]), rows: points.map((p) => ({ t: p.id, k: p.id, v: [[1, 'Events', p.s || 'circle']] })) },
  )

// A filter drops the second point and the y scale follows what is left, so
// every dot's d changes. (Dots that change nothing the morph matches to
// themselves; these it can only match in order, so each element after the
// second takes the next point's place and symbol. Square to diamond and
// triangle to triangle-down are the pairs that would tween if their paths
// had the same number of corners.)
const POINTS = [
  { x: 60, y: 100, s: 'square', id: 'a' },
  { x: 110, y: 60, s: 'x', id: 'b' },
  { x: 160, y: 140, s: 'square', id: 'c' },
  { x: 210, y: 80, s: 'diamond', id: 'd' },
  { x: 260, y: 120, s: 'triangle', id: 'e' },
  { x: 310, y: 50, s: 'triangle-down', id: 'f' },
  { x: 360, y: 150, s: 'x', id: 'g' },
]
const FULL = scatter(POINTS)
const LEFT = POINTS.filter((p) => p.id !== 'b').map((p) => ({ ...p, y: r2(B - (B - p.y) * 1.25) }))
const FILTERED = scatter(LEFT)

// timeline draws, over the window [d0, d1], a line and a series of symbols
// at fixed x values, in mode x: what a slide moves.
const DATA = [10, 20, 30, 40, 50]
const SYMS = ['square', 'x', 'triangle', 'triangle-down', 'diamond']
function timeline(d0, d1, r = 4) {
  const X = (v) => r2(L + ((v - d0) / (d1 - d0)) * (R - L))
  const Y = (i) => 60 + 20 * (i % 3)
  const xs = DATA.map(X)
  const rows = DATA.map((v, i) => ({ t: String(v), k: String(v), v: [[1, 'Flow', '5'], [2, 'Goals', SYMS[i], `g-${v}`]] }))
  return svg(
    d0,
    d1,
    `<g id="c-s-1" class="hp-series hp-s1" data-hp-series="Flow"><path class="hp-line" d="M${xs.map((x) => `${x},150`).join('L')}" fill="none" stroke="currentColor" stroke-width="2"/></g>` +
      `<g id="c-s-2" class="hp-series hp-s2" data-hp-series="Goals" data-hp-symbol="diamond">${DATA.map((v, i) => dot(SYMS[i], xs[i], Y(i), { key: `g-${v}`, r })).join('')}</g>`,
    { mode: 'x', xs, bw: 0, top: T, bottom: B, rows },
  )
}

const page$ = (body, { scripts = ['htmx', 'hx-plot'], css = '' } = {}) =>
  `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>hx-plot symbols test</title><link rel="stylesheet" href="/plot.css">` +
  (css && `<link rel="stylesheet" href="${css}">`) +
  scripts.map((s) => `<script src="/${s}.js"></script>`).join('') +
  `</head><body>${body}</body></html>`

let server
let browser
let page

before(async () => {
  server = await startStatic()
  server.handle('/hide.css', (req, res) => {
    res.writeHead(200, { 'content-type': 'text/css; charset=utf-8', 'cache-control': 'no-store' })
    res.end('body:has(#hide:checked) #ds .missed{display:none}\n')
  })
  server.page('/fixture', page$(`<label><input type="checkbox" id="hide"> Hide missed</label><div>${FIXTURE}</div>`, { css: '/hide.css' }))
  const swaps = (path, first, next, scripts) => {
    server.page(path, page$(`<div id="w" hx-get="${path}-next" hx-trigger="go" hx-swap="innerMorph">${first}</div>`, { scripts }))
    server.frames(path + '-next', [next])
  }
  swaps('/filter', FULL, FILTERED)
  server.handle('/hide-x.css', (req, res) => {
    res.writeHead(200, { 'content-type': 'text/css; charset=utf-8', 'cache-control': 'no-store' })
    res.end('#c [data-hp-symbol=x]{display:none}\n')
  })
  const lower = scatter(POINTS.map((p) => ({ ...p, y: p.y + 20 })))
  server.page('/tween', page$(`<div id="w" hx-get="/tween-next" hx-trigger="go" hx-swap="innerMorph">${FULL}</div>`, { css: '/hide-x.css', scripts: ['htmx', 'hx-plot', 'hx-plot-tween'] }))
  server.frames('/tween-next', [lower])
  swaps('/slide', timeline(0, 60), timeline(3, 66))
  const marks = ['htmx', 'hx-plot', 'hx-plot-marks']
  swaps('/marks', timeline(0, 60), timeline(0, 60), marks)
  swaps('/big', timeline(0, 60, 12), timeline(0, 60, 12), marks)
  browser = await launch(server.url)
  page = browser.page
})

after(cleanup)

const noErrors = () => assert.deepEqual(browser.errors.splice(0).map((e) => e.message), [], 'page errors')

// open loads path and records every select's detail in window.__sel.
async function open(path) {
  // Off every chart, so no pointer state carries over from the last page.
  await page.mouse.move(1200, 880)
  await page.goto(server.url + path)
  await waitFor(page, () => window.hyperplot?._ && window.htmx, null, { what: 'the extension' })
  await page.evaluate(() => {
    window.__sel = []
    document.addEventListener('htmx:plot:select', (e) => window.__sel.push(e.detail))
  })
}

// dots returns every dot's client centre, tag and symbol, in document order.
const dots = () =>
  page.evaluate(() =>
    [...document.querySelectorAll('svg.hp .hp-dot')].map((el) => {
      const [x, y] = el.localName === 'circle' ? [el.getAttribute('cx'), el.getAttribute('cy')] : el.getAttribute('d').match(/-?[\d.]+/g)
      const p = new DOMPoint(+x, +y).matrixTransform(el.ownerSVGElement.getScreenCTM())
      return { x: p.x, y: p.y, tag: el.localName, symbol: el.getAttribute('data-hp-symbol'), key: el.getAttribute('data-hp-key') }
    }),
  )

// tip returns the tooltip's heading and keys, or null while it is hidden.
const tip = () =>
  page.evaluate(() => {
    const el = document.querySelector('div.hp-tip')
    if (!el || el.style.display === 'none') return null
    return {
      t: el.querySelector('.hp-tip-t').textContent,
      v: [...el.querySelectorAll('.hp-tip-v')].map((e) => e.textContent),
      keys: [...el.querySelectorAll('.hp-key')].map((e) => e.getAttribute('data-hp-symbol')),
    }
  })

// hover moves the pointer to (x, y) and returns the tooltip once drawn.
async function hover(x, y) {
  await page.mouse.move(x, y)
  await page.waitForTimeout(60)
  return tip()
}

// keyShape compares the painted pixels of the tooltip's first key with the
// active symbol's outline at r 4, its bounds centred in the key's box (a
// triangle's centroid is not the middle of its height): it returns how many
// pixels lie clearly inside and clearly outside the outline, and how
// many of each are painted wrong. Pixels near an edge are not judged.
async function keyShape(symbol) {
  const box = await page.evaluate(() => {
    const r = document.querySelector('.hp-tip .hp-key').getBoundingClientRect()
    return { x: r.x, y: r.y, width: r.width, height: r.height }
  })
  assert.deepEqual([box.width, box.height], [12, 12], `${symbol}: the key's box`)
  const mid = (k) => {
    const v = OUTLINE[symbol].filter((_, i) => i % 2 === k)
    return (Math.min(...v) + Math.max(...v)) / 2
  }
  const clip = { x: Math.floor(box.x) - 1, y: Math.floor(box.y) - 1, width: 15, height: 15 }
  const png = (await page.screenshot({ clip })).toString('base64')
  return page.evaluate(
    async ([png, o, cx, cy]) => {
      const img = new Image()
      img.src = 'data:image/png;base64,' + png
      await img.decode()
      const g = Object.assign(document.createElement('canvas'), { width: 15, height: 15 }).getContext('2d')
      g.drawImage(img, 0, 0)
      const px = g.getImageData(0, 0, 15, 15).data
      const at = (x, y) => [...px.slice((y * 15 + x) * 4, (y * 15 + x) * 4 + 3)]
      const path = new Path2D()
      for (let i = 0; i < o.length; i += 2) path[i ? 'lineTo' : 'moveTo'](cx + o[i], cy + o[i + 1])
      path.closePath()
      const back = at(0, 0)
      const far = (a, b) => a.some((v, i) => Math.abs(v - b[i]) > 40)
      const out = { inside: 0, outside: 0, wrong: 0, colour: null }
      for (let y = 0; y < 15; y++) {
        for (let x = 0; x < 15; x++) {
          const near = [-1, 0, 1].flatMap((i) => [-1, 0, 1].map((j) => g.isPointInPath(path, x + 0.5 + i, y + 0.5 + j)))
          if (near.every(Boolean)) {
            out.inside++
            out.colour = at(x, y)
            if (!far(at(x, y), back)) out.wrong++
          } else if (!near.some(Boolean)) {
            out.outside++
            if (far(at(x, y), back)) out.wrong++
          }
        }
      }
      return out
    },
    [png, OUTLINE[symbol], box.x + 6 - mid(0) - clip.x, box.y + 6 - mid(1) - clip.y],
  )
}

test('the fixture draws all five symbols', () => {
  assert.deepEqual(Object.keys(OUTLINE).sort(), ['diamond', 'square', 'triangle', 'triangle-down', 'x'])
})

test('the pointer finds every symbol, and the tooltip key is painted as it', async (t) => {
  for (const forced of ['none', 'active']) {
    await page.emulateMedia({ forcedColors: forced })
    await open('/fixture')
    assert.equal(await page.evaluate(() => matchMedia('(forced-colors: active)').matches), forced === 'active')
    const rows = await page.evaluate(() => JSON.parse(document.querySelector('.hp-tips').textContent).rows)
    const all = await dots()
    assert.equal(all.length, rows.length)
    const seen = new Set()
    for (const [i, d] of all.entries()) {
      const got = await hover(d.x + 2, d.y - 2)
      assert.deepEqual(got, { t: rows[i].t, v: [rows[i].v[0][2]], keys: [d.symbol] }, `point ${i}`)
      if (!d.symbol) continue
      seen.add(d.symbol)
      const k = await keyShape(d.symbol)
      assert.ok(k.inside >= 4 && k.outside >= 40, `${d.symbol}: ${JSON.stringify(k)}`)
      assert.equal(k.wrong, 0, `${d.symbol}, forced colours ${forced}: the key is painted as its symbol: ${JSON.stringify(k)}`)
      if (d.symbol === 'triangle') {
        t.diagnostic(`forced colours ${forced}: triangle key ${JSON.stringify(k)}`)
        await shot(page.locator('.hp-tip'), `symbols-tip-${forced}`)
      }
    }
    assert.equal(seen.size, 5)
    // The legend key and the dots keep the series colour, forced or not.
    const fills = await page.evaluate(() => {
      const fill = (sel) => getComputedStyle(document.querySelector(sel)).fill
      return [fill('path.hp-key.hp-s2'), fill('.hp-series.hp-s2 path.hp-dot'), fill('.hp-legend-label')]
    })
    assert.equal(fills[0], fills[1], 'the legend key has the colour of its dots')
    assert.notEqual(fills[0], fills[2], 'and not the text colour')
    await shot(page.locator('#ds'), `symbols-chart-${forced}`)
  }
  await page.emulateMedia({ forcedColors: 'none' })
  noErrors()
})

test('the keyboard steps through symbols and circles alike, and Enter and a click select them', async () => {
  await open('/fixture')
  const { rows, pts } = await page.evaluate(() => JSON.parse(document.querySelector('.hp-tips').textContent))
  const order = pts.map((_, i) => i).sort((a, b) => pts[a][0] - pts[b][0] || pts[b][1] - pts[a][1])
  const all = await dots()
  await page.focus('#ds')
  for (const [n, i] of order.entries()) {
    await page.keyboard.press(n ? 'ArrowRight' : 'Home')
    await page.waitForTimeout(30)
    assert.deepEqual(await tip(), { t: rows[i].t, v: [rows[i].v[0][2]], keys: [all[i].symbol] }, `step ${n}`)
  }
  // To the x at 2: the one symbol with a point key.
  await page.keyboard.press('Home')
  while ((await page.evaluate(() => document.querySelector('div.hp-live').textContent)) !== '2: Shots 20') await page.keyboard.press('ArrowRight')
  await page.keyboard.press('Enter')
  const x = all.find((d) => d.key === 'ev-2')
  await page.mouse.click(x.x, x.y)
  const down = all.find((d) => d.symbol === 'square')
  await page.mouse.click(down.x, down.y)
  const sel = await page.evaluate(() => window.__sel.map((d) => [d.x, d.series, d.key ?? null]))
  assert.deepEqual(sel, [
    ['2', 'Shots', 'ev-2'],
    ['2', 'Shots', 'ev-2'],
    ['5.5', 'Goals', null],
  ])
  noErrors()
})

test('a whole series hidden by display: none on its group is skipped, and the chart gives up its tab stop with its last', async () => {
  await open('/fixture')
  /** hide applies css to the page (none: takes it back) and clicks beside the chart, after which the client reads the page again. */
  const hide = async (css) => {
    // (A constructed sheet, which a strict style-src allows.)
    await page.evaluate((css) => {
      const sheet = new CSSStyleSheet()
      sheet.replaceSync(css)
      document.adoptedStyleSheets = [sheet]
    }, css)
    await page.mouse.click(1200, 880)
    await page.waitForTimeout(400)
  }
  const tabindex = () => page.getAttribute('#ds', 'tabindex')
  const x = (await dots()).find((d) => d.key === 'ev-2')
  assert.equal((await hover(x.x, x.y))?.v[0], '20')
  await hide('#ds g.hp-series[data-hp-series=Shots]{display:none}')
  assert.equal(await hover(x.x, x.y), null, 'nothing under the hidden series')
  await page.mouse.move(1200, 880)
  await page.waitForTimeout(400)
  await page.focus('#ds')
  const read = new Set()
  for (let i = 0; i < 8; i++) {
    await page.keyboard.press(i ? 'ArrowRight' : 'Home')
    read.add(await page.evaluate(() => document.querySelector('div.hp-live').textContent))
  }
  assert.ok(![...read].some((t) => t.includes('Shots')), [...read].join(' | '))
  assert.ok([...read].some((t) => t.includes('Goals')), [...read].join(' | '))
  await hide('#ds g.hp-series{display:none}')
  assert.equal(await tabindex(), '-1', 'nothing left to step through')
  await hide('')
  assert.equal(await tabindex(), '0')
  assert.equal((await hover(x.x, x.y))?.v[0], '20', 'shown again')
  noErrors()
})

test('a symbol hidden by CSS is skipped by the pointer and the keyboard', async () => {
  await open('/fixture')
  const x = (await dots()).find((d) => d.key === 'ev-2')
  assert.equal((await hover(x.x, x.y))?.v[0], '20')
  await page.click('#hide')
  assert.equal(await page.evaluate(() => document.querySelector('path.missed').checkVisibility()), false)
  assert.equal(await hover(x.x, x.y), null, 'nothing under the hidden symbol')
  await page.mouse.move(1200, 880)
  await page.waitForTimeout(400)
  await page.focus('#ds')
  const read = []
  for (let i = 0; i < 8; i++) {
    await page.keyboard.press(i ? 'ArrowRight' : 'Home')
    read.push(await page.evaluate(() => document.querySelector('div.hp-live').textContent))
  }
  assert.ok(!read.includes('2: Shots 20'), read.join(' | '))
  assert.ok(read.includes('2: Goals 5') && read.includes('5.5: Goals 8'), read.join(' | '))
  await page.click('#hide')
  assert.equal((await hover(x.x, x.y))?.v[0], '20', 'shown again')
  noErrors()
})

// sampleSwap runs in the page: it triggers the swap of #w and records, on
// every animation frame from the swap on for ms milliseconds, each path's
// d attribute, computed d and computed transform.
function sampleSwap(ms) {
  return new Promise((resolve, reject) => {
    const before = document.querySelector('.hp-tips').textContent
    const start = performance.now()
    const frames = []
    let t0 = 0
    const tick = () => {
      const now = performance.now()
      if (!t0 && document.querySelector('.hp-tips').textContent !== before) t0 = now
      if (t0) {
        frames.push(
          [...document.querySelectorAll('#c g.hp-series path')].map((el) => {
            const s = getComputedStyle(el)
            const m = s.transform === 'none' ? new DOMMatrix() : new DOMMatrix(s.transform)
            const r = el.getBoundingClientRect()
            return { symbol: el.getAttribute('data-hp-symbol'), attr: el.getAttribute('d'), drawn: s.d, m: [m.a, m.b, m.c, m.d, m.e, m.f], w: r.width, h: r.height }
          }),
        )
      }
      if (t0 && now - t0 > ms) return resolve(frames)
      if (!t0 && now - start > 10000) return reject(new Error('no swap in 10 s'))
      requestAnimationFrame(tick)
    }
    htmx.trigger('#w', 'go')
    requestAnimationFrame(tick)
  })
}

// corners returns the outline a path's d (written or computed) draws after
// its opening M H V, as offsets from its centre.
function corners(d) {
  const [, tail] = /^[^M]*M[^M]*(M.*)$/.exec(d)
  const [cx, cy] = numbers(d)
  return numbers(tail).map((v, i) => r2(v - (i % 2 ? cy : cx)))
}

// isSymbol reports whether d draws the outline of symbol, wherever it is.
function isSymbol(d, symbol) {
  const got = corners(d)
  return got.length === OUTLINE[symbol].length && got.every((v, i) => Math.abs(v - OUTLINE[symbol][i]) < 0.05)
}

test('a filter that drops a point changes symbols under the morph, and none is drawn half way', async (t) => {
  await open('/filter')
  await page.evaluate(() => {
    window.__els = [...document.querySelectorAll('#c .hp-dot')]
  })
  const frames = await page.evaluate(sampleSwap, 600)
  const want = LEFT
  const kept = await page.evaluate(() => [...document.querySelectorAll('#c .hp-dot')].map((el) => window.__els.indexOf(el)))
  t.diagnostic(`${frames.length} frames; the new dots reuse the old elements ${kept}`)
  // The premise: elements were kept and changed symbol.
  const changed = want.filter((p, i) => kept[i] >= 0 && POINTS[kept[i]].s !== p.s)
  assert.equal(changed.length, 5, `elements that changed symbol: ${changed.length}`)
  assert.ok(frames.length >= 10, `${frames.length} frames`)
  let tweened = 0
  for (const [n, f] of frames.entries()) {
    assert.deepEqual(f.map((e) => e.symbol), want.map((p) => p.s))
    for (const [i, e] of f.entries()) {
      assert.ok(isSymbol(e.drawn, e.symbol), `frame ${n}, point ${want[i].id}: draws ${e.drawn}, not a ${e.symbol}`)
      const [x, y] = numbers(e.drawn)
      if (Math.hypot(x - want[i].x, y - want[i].y) > 0.1) tweened++
    }
  }
  // The first point keeps its symbol and moves up from 100 to 77.5: it
  // glides there, so the transitions these symbols did not take were on.
  const ys = frames.map((f) => numbers(f[0].drawn)[1])
  assert.ok(ys.some((y) => y > 78.5 && y < 99), `the first square glides: ${ys.slice(0, 5)}`)
  assert.ok(tweened > 0)
  // paint-order follows the symbol, and the pointer reads the new points.
  const order = await page.evaluate(() => [...document.querySelectorAll('#c .hp-dot')].map((el) => el.getAttribute('paint-order')))
  assert.deepEqual(order, want.map((p) => (p.s === 'x' ? 'stroke' : null)))
  for (const [i, d] of (await dots()).entries()) {
    assert.deepEqual(await hover(d.x, d.y), { t: want[i].id, v: [want[i].s], keys: [want[i].s] })
  }
  noErrors()
})

test('a slide whose window changes length moves the symbols and scales only the line', async (t) => {
  await open('/slide')
  const frames = await page.evaluate(sampleSwap, 600)
  // The windows [0, 60] and [3, 66]: a = 63/60, so the line starts wider.
  const moving = frames.filter((f) => Math.abs(f[0].m[4]) > 0.01 || Math.abs(f[0].m[0] - 1) > 1e-4)
  t.diagnostic(`${moving.length} of ${frames.length} frames moving; line scale from ${moving[0]?.[0].m[0]}`)
  assert.ok(moving.length >= 5, `${moving.length} frames moving`)
  assert.ok(Math.abs(moving[0][0].m[0] - 1) > 0.01, 'the line is scaled')
  const end = frames.at(-1)
  for (const [n, f] of moving.entries()) {
    const [la, , , , le] = f[0].m
    for (const [i, e] of f.slice(1).entries()) {
      const [a, b, c, d, ex, fy] = e.m
      assert.deepEqual([a, b, c, d, fy], [1, 0, 0, 1, 0], `frame ${n}, ${e.symbol}: only moves sideways`)
      assert.ok(Math.abs(e.w - end[i + 1].w) < 0.02 && Math.abs(e.h - end[i + 1].h) < 0.02, `frame ${n}, ${e.symbol}: keeps its size`)
      // Its centre stays where the line's map puts that x.
      const [x] = numbers(e.attr)
      assert.ok(Math.abs(x + ex - (la * x + le)) < 0.1, `frame ${n}, ${e.symbol}: ${x + ex} beside the line's ${la * x + le}`)
      assert.ok(isSymbol(e.drawn, e.symbol), `frame ${n}, ${e.symbol}: ${e.drawn}`)
    }
  }
  assert.deepEqual(end.map((e) => e.m), end.map(() => [1, 0, 0, 1, 0, 0]), 'the slide ended')
  noErrors()
})

test('where hx-plot-tween.js runs, a value change leaves every symbol findable', async () => {
  await open('/tween')
  await page.evaluate(() => (window.hyperplot.tween.force = true))
  await page.focus('#c')
  await page.keyboard.press('Home')
  assert.deepEqual(await tip(), { t: 'a', v: ['square'], keys: ['square'] })
  // The keyboard's point is redrawn right after the morph, on the first
  // frame of a tween, which is when the client looks its elements up.
  const frames = await page.evaluate(sampleSwap, 600)
  for (const f of frames) assert.equal(numbers(f[0].attr)[1], POINTS[0].y + 20, 'the d says where the point is')
  assert.deepEqual(await tip(), { t: 'a', v: ['square'], keys: ['square'] })
  await page.keyboard.press('ArrowRight')
  assert.equal((await tip()).t, 'c', 'the keyboard passes over the hidden x')
  const x = (await dots())[1]
  assert.equal(x.symbol, 'x')
  await page.keyboard.press('Escape')
  assert.equal(await hover(x.x, x.y), null, 'nothing under the hidden x')
  noErrors()
})

const active = () => page.evaluate(() => [...document.querySelectorAll('[data-hp-active]')].map((e) => `${e.localName} ${e.getAttribute('data-hp-key')}`))

test('with hx-plot-marks.js, data-hp-active and select land on a symbol in mode x', async () => {
  await open('/marks')
  const all = await dots()
  for (const d of all) {
    // Mode x: the key of the line's row stays plain, the dots' is the series symbol.
    assert.deepEqual((await hover(d.x + 2, d.y - 2)).keys, [null, 'diamond'])
    assert.deepEqual(await active(), [`path ${d.key}`])
    await page.mouse.click(d.x, d.y)
  }
  assert.deepEqual(
    await page.evaluate(() => window.__sel.map((s) => [s.series, s.key])),
    all.map((d) => ['Goals', d.key]),
  )
  // A morph of the chart keeps the mark on the pointer's dot.
  const last = all.at(-1)
  await page.evaluate(() => {
    window.__swapped = false
    document.addEventListener('htmx:after:settle', () => (window.__swapped = true), { once: true })
    htmx.trigger('#w', 'go')
  })
  await waitFor(page, () => window.__swapped, null, { what: 'the swap' })
  await page.waitForTimeout(60)
  assert.deepEqual(await active(), [`path ${last.key}`])
  // The keyboard marks its row's one keyed dot.
  await page.mouse.move(1200, 880)
  await page.waitForTimeout(400)
  await page.focus('#c')
  await page.keyboard.press('Home')
  await page.keyboard.press('ArrowRight')
  assert.deepEqual(await active(), [`path ${all[1].key}`])
  noErrors()
})

test('a click anywhere on a large symbol takes it, past the 6 px reach', async () => {
  await open('/big')
  const up = (await dots()).find((d) => d.symbol === 'triangle')
  // The top corner of a triangle of r 12 lies 18.7 px above its centre.
  assert.ok(12 * (Math.hypot(OUTLINE.triangle[0], OUTLINE.triangle[1]) / 4) > 18)
  await page.mouse.click(up.x, up.y - 15)
  await waitFor(page, () => window.__sel.length === 1, null, { what: 'the select' })
  assert.deepEqual(await page.evaluate(() => window.__sel.map((s) => [s.series, s.key])), [['Goals', up.key]])
  noErrors()
})
