// hx-plot-marks.js under the real htmx 4.0.2 in Chrome, on static pages
// (no Go): a 390 px wide chart shaped like a hockey game's shot flow (a
// line in hover mode x, with shot and goal dots keyed by event, some a
// minute apart), as a phone shows it. Every keyed dot selects at its centre
// pixel with its own series and key, and a large one (r 12) 9 px off its
// centre too; a touch tap 20 px off a dot selects
// it; a click up the dot's column, away from every dot, selects the row
// with no key; data-hp-active follows the pointer and the keyboard and
// survives a morph; a history-cache copy has none; and the tooltip, which
// takes no pointer events, does not catch a click on a dot under it. Every
// test fails on a page error.
//
// Run with `npm run test:browser` (see harness.mjs).
import { after, before, test } from 'node:test'
import assert from 'node:assert/strict'
import { cleanup, launch, startStatic, waitFor } from './harness.mjs'

let server
let browser
let page

// The chart: viewBox 390 × 160, plot 30..380 × 10..140, x minutes 0 to 60
// (one row a minute, 5.83 px apart), y 0 to 10.
const [L, R, T, B] = [30, 380, 10, 140]
const r2 = (v) => +v.toFixed(2)
const xOf = (m) => r2(L + (m / 60) * (R - L))
const yOf = (v) => r2(B - (v / 10) * (B - T))
const FLOW = (m) => 5 + 3 * Math.sin(m / 7)
// Shots at these minutes (3 and 4, 13 and 14, … a minute apart), at a
// height that varies; goals at 10, 23 and 48, near the top, where a shot
// at 10 and 23 has a dot too (two keyed entries in those rows).
const SHOTS = [3, 4, 7, 10, 13, 14, 22, 23, 30, 31, 33, 40, 47, 48, 55]
const GOALS = [10, 23, 48]
const shotY = (m) => 1 + ((m * 37) % 60) / 10
const goalY = () => 9.2

function flowChart() {
  const rows = []
  for (let m = 0; m <= 60; m++) {
    const v = [[1, 'Flow', FLOW(m).toFixed(1)]]
    if (SHOTS.includes(m)) v.push([2, 'Shots', shotY(m).toFixed(1), `sh-${m}`])
    if (GOALS.includes(m)) v.push([3, 'Goals', 'goal', `g-${m}`])
    rows.push({ t: `${m}:00`, k: String(m), v })
  }
  const tips = { mode: 'x', xs: rows.map((_, m) => xOf(m)), bw: 0, top: T, bottom: B, rows }
  const line = 'M' + rows.map((_, m) => `${xOf(m)},${yOf(FLOW(m))}`).join('L')
  const dot = (m, y, key) => `<circle class="hp-dot" cx="${xOf(m)}" cy="${yOf(y)}" r="4" fill="currentColor" stroke="#fff" stroke-width="2" data-hp-key="${key}"/>`
  return (
    `<svg xmlns="http://www.w3.org/2000/svg" id="fl" class="hp" viewBox="0 0 390 160" width="390" height="160" role="img" aria-label="Shot flow" tabindex="0" ` +
    `data-hp="1" data-hp-plot="${L} ${T} ${R} ${B}" data-hp-x="linear 0 60" data-hp-y="linear 0 10">` +
    `<g class="hp-marks"><g id="fl-s-1" class="hp-series hp-s1" data-hp-series="Flow"><path class="hp-line" d="${line}" fill="none" stroke="currentColor" stroke-width="2"/></g>` +
    `<g id="fl-s-2" class="hp-series hp-s2" data-hp-series="Shots">${SHOTS.map((m) => dot(m, shotY(m), `sh-${m}`)).join('')}</g>` +
    `<g id="fl-s-3" class="hp-series hp-s3" data-hp-series="Goals">${GOALS.map((m) => dot(m, goalY(), `g-${m}`)).join('')}</g></g>` +
    `<g class="hp-hover" aria-hidden="true"><line class="hp-crosshair" visibility="hidden" x1="${L}" x2="${L}" y1="${T}" y2="${B}" stroke="currentColor"/>` +
    `<metadata class="hp-tips">${JSON.stringify(tips)}</metadata></g></svg>`
  )
}
const CHART = flowChart()
// The same chart with goal dots of r 12 (Dot.Radius 12), larger than a
// mouse's 6 px reach.
const BIG = CHART.replace(/<g id="fl-s-3".*?<\/g>/, (g) => g.replaceAll('r="4"', 'r="12"'))

const head = (scripts) =>
  `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>hx-plot marks test</title>` +
  `<meta name="htmx-config" content='{"noSwap":[204,304,"4xx","5xx"]}'>` +
  `<link rel="stylesheet" href="/plot.css">` +
  scripts.map((s) => `<script src="/${s}.js"></script>`).join('') +
  `</head><body>`

before(async () => {
  server = await startStatic()
  const scripts = ['htmx', 'hx-plot', 'hx-plot-marks']
  // A select of the chart in #w asks /detail for #out.
  server.page(
    '/flow',
    head(scripts) +
      `<div id="w">${CHART}</div>` +
      `<div hx-get="/detail" hx-target="#out" hx-trigger="htmx:plot:select from:#w"></div><div id="out"></div></body></html>`,
  )
  let n = 0
  server.handle('/detail', (req, res) => {
    res.writeHead(200, { 'content-type': 'text/html; charset=utf-8', 'cache-control': 'no-store' })
    res.end(`<p id="got">${++n}</p>`)
  })
  server.page('/big', head(scripts) + `<div id="w">${BIG}</div></body></html>`)
  // The same chart polled and morphed.
  server.page('/poll', head(scripts) + `<div id="w" hx-get="/frame" hx-trigger="every 300ms" hx-swap="innerMorph">${CHART}</div></body></html>`)
  server.frames('/frame', [CHART])
  // Back with hx-history-cache after a select that pushed a URL.
  server.page(
    '/hc',
    head(['htmx', 'ext/hx-history-cache', 'hx-plot', 'hx-plot-marks']) +
      `<div id="w" hx-get="/hc2" hx-trigger="htmx:plot:select" hx-target="body" hx-push-url="/hc2">${CHART}</div></body></html>`,
  )
  server.frames('/hc2', ['<p id="p2">page 2</p>'])
  browser = await launch(server.url)
  page = browser.page
  // A phone's width: the chart, 390 px, fills the body inside its 8 px margins.
  await page.setViewportSize({ width: 406, height: 600 })
})

after(cleanup)

const noErrors = () => assert.deepEqual(browser.errors.splice(0).map((e) => e.message), [], 'page errors')
const ready = () => waitFor(page, () => window.hyperplot?.marks && window.htmx, null, { what: 'the extension and the companion' })

// open loads path and records every select's detail in window.__sel, and in
// window.__req how many requests htmx has started and finished.
async function open(path) {
  await page.goto(server.url + path)
  await ready()
  await page.evaluate(() => {
    window.__sel = []
    document.addEventListener('htmx:plot:select', (e) => window.__sel.push(e.detail))
    window.__req = { started: 0, finished: 0 }
    document.addEventListener('htmx:before:request', () => window.__req.started++)
    document.addEventListener('htmx:finally:request', () => window.__req.finished++)
  })
}

// centres returns the client centre of every keyed dot, with its key and series.
const centres = () =>
  page.evaluate(() =>
    [...document.querySelectorAll('#fl circle.hp-dot')].map((c) => {
      const p = new DOMPoint(+c.getAttribute('cx'), +c.getAttribute('cy')).matrixTransform(c.ownerSVGElement.getScreenCTM())
      return { x: p.x, y: p.y, key: c.getAttribute('data-hp-key'), series: c.parentNode.getAttribute('data-hp-series') }
    }),
  )

const sel = () => page.evaluate(() => window.__sel.map((d) => ({ x: d.x, series: d.series, key: d.key ?? null })))
const active = () => page.evaluate(() => [...document.querySelectorAll('[data-hp-active]')].map((e) => e.getAttribute('data-hp-key')))

test('every keyed dot selects at its centre pixel, with its own series and key', async () => {
  await open('/flow')
  const dots = await centres()
  assert.equal(dots.length, SHOTS.length + GOALS.length)
  const width = await page.evaluate(() => document.getElementById('fl').getBoundingClientRect().width)
  assert.equal(width, 390)
  for (const d of dots) await page.mouse.click(Math.round(d.x), Math.round(d.y))
  await waitFor(page, (n) => window.__sel.length === n, dots.length, { what: 'one select per dot' })
  assert.deepEqual(
    await sel(),
    dots.map((d) => ({ x: d.key.replace(/^\D+-/, ''), series: d.series, key: d.key })),
  )
  // A request carries the dot's parameters. The selects above made requests
  // too, and htmx holds one back while another is out and starts it in the
  // same task as that one's end: none is left once all have finished.
  await waitFor(page, () => window.__req.started > 0 && window.__req.started === window.__req.finished, null, { what: 'the requests of those selects' })
  const before = server.log.filter((r) => r.path === '/detail').length
  const d = dots.find((d) => d.key === 'g-10')
  await page.mouse.click(Math.round(d.x), Math.round(d.y))
  await waitFor(page, (n) => document.getElementById('got')?.textContent === String(n), before + 1, { what: 'the request' })
  assert.deepEqual(server.log.filter((r) => r.path === '/detail').at(-1).params, { 'hp-chart': 'fl', 'hp-x': '10', 'hp-series': 'Goals', 'hp-key': 'g-10' })
  noErrors()
})

test('a click up the column, away from the dots, selects the row with no key; one 4 px off a dot selects it', async () => {
  await open('/flow')
  const dots = await centres()
  const g = dots.find((d) => d.key === 'g-48')
  // 15 px below the goal at 48, up the column from the shot there: no dot
  // within 6 px.
  await page.mouse.click(g.x, g.y + 15)
  await page.mouse.click(g.x + 4, g.y)
  await waitFor(page, () => window.__sel.length === 2, null, { what: 'two selects' })
  assert.deepEqual(await sel(), [
    { x: '48', series: '', key: null },
    { x: '48', series: 'Goals', key: 'g-48' },
  ])
  noErrors()
})

test('a click anywhere on a dot larger than the reach selects it: 9 px below an r 12 dot’s centre', async () => {
  await open('/big')
  assert.ok(BIG.includes('r="12"') && BIG !== CHART)
  const g = (await centres()).find((d) => d.key === 'g-48')
  const { scale, r, sw, top, bottom } = await page.evaluate(() => {
    const svg = document.getElementById('fl')
    const m = svg.getScreenCTM()
    const c = svg.querySelector('[data-hp-key="g-48"]')
    const [t, b] = [10, 140].map((y) => new DOMPoint(0, y).matrixTransform(m).y)
    return { scale: Math.hypot(m.a, m.b), r: +c.getAttribute('r'), sw: +c.getAttribute('stroke-width'), top: t, bottom: b }
  })
  // 9 px is beyond a mouse's 6 and within the dot's drawn r plus half its
  // stroke, inside the plot.
  assert.equal(r, 12)
  assert.ok(9 > 6 && 9 < (r + sw / 2) * scale, `scale ${scale}`)
  assert.ok(g.y + 9 > top && g.y + 9 < bottom, 'inside the plot')
  await page.mouse.click(g.x, g.y + 9)
  await waitFor(page, () => window.__sel.length === 1, null, { what: 'the select' })
  assert.deepEqual(await sel(), [{ x: '48', series: 'Goals', key: 'g-48' }])
  // The select fires inside the click; the mark follows at the next render
  // (a frame later), so wait for it rather than read it at once.
  await waitFor(page, () => document.querySelector('[data-hp-active]')?.getAttribute('data-hp-key') === 'g-48', null, { what: 'the mark' })
  assert.deepEqual(await active(), ['g-48'])
  noErrors()
})

test('a touch tap 20 px off a dot selects it, on the second tap', async () => {
  await open('/flow')
  const dots = await centres()
  const s = dots.find((d) => d.key === 'sh-40')
  // 20 px below the shot at 40, which has no other dot within 24 px.
  const [x, y] = [s.x, s.y + 20]
  const cdp = await browser.context.newCDPSession(page)
  await cdp.send('Emulation.setTouchEmulationEnabled', { enabled: true, maxTouchPoints: 1 })
  const tap = async () => {
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x, y }] })
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
    await page.waitForTimeout(350)
  }
  await page.evaluate(() => {
    window.__types = []
    document.addEventListener('pointerdown', (e) => window.__types.push(e.pointerType))
  })
  await tap()
  assert.deepEqual(await sel(), [], 'the first tap shows the tooltip')
  assert.deepEqual(await page.evaluate(() => window.__types), ['touch'])
  await tap()
  await waitFor(page, () => window.__sel.length === 1, null, { what: 'the select' })
  assert.deepEqual(await sel(), [{ x: '40', series: 'Shots', key: 'sh-40' }])
  await cdp.send('Emulation.setTouchEmulationEnabled', { enabled: false })
  await cdp.detach()
  noErrors()
})

test('data-hp-active follows the pointer and the keyboard', async () => {
  await open('/flow')
  const dots = await centres()
  const at = (key) => dots.find((d) => d.key === key)
  await page.mouse.move(at('sh-13').x + 3, at('sh-13').y)
  await waitFor(page, () => document.querySelector('[data-hp-active]')?.getAttribute('data-hp-key') === 'sh-13', null, { what: 'the mark' })
  await page.mouse.move(at('sh-14').x, at('sh-14').y - 2)
  await waitFor(page, () => document.querySelector('[data-hp-active]')?.getAttribute('data-hp-key') === 'sh-14', null, { what: 'the mark' })
  assert.deepEqual(await active(), ['sh-14'])
  // Up the column, off the dots: no mark.
  await page.mouse.move(at('sh-14').x, at('sh-14').y - 30)
  await waitFor(page, () => !document.querySelector('[data-hp-active]'), null, { what: 'no mark' })
  // The keyboard: park the pointer off the chart, past the tooltip's 300 ms
  // grace, then step.
  await page.mouse.move(400, 590)
  await page.waitForTimeout(400)
  await page.focus('#fl')
  await page.keyboard.press('Home')
  assert.deepEqual(await active(), [], 'minute 0: no keyed entry')
  for (let i = 0; i < 3; i++) await page.keyboard.press('ArrowRight')
  assert.deepEqual(await active(), ['sh-3'])
  for (let i = 0; i < 7; i++) await page.keyboard.press('ArrowRight')
  assert.deepEqual(await active(), [], 'minute 10: a shot and a goal, so Enter would send no key')
  await page.keyboard.press('ArrowRight')
  assert.deepEqual(await active(), [])
  await page.keyboard.press('ArrowRight')
  await page.keyboard.press('ArrowRight')
  assert.deepEqual(await active(), ['sh-13'])
  await page.keyboard.press('Enter')
  await waitFor(page, () => window.__sel.length === 1, null, { what: 'the select' })
  assert.deepEqual(await sel(), [{ x: '13', series: '', key: 'sh-13' }], 'Enter sends the marked dot’s key')
  await page.keyboard.press('Escape')
  assert.deepEqual(await active(), [])
  noErrors()
})

test('the tooltip does not catch a click on a dot under it', async () => {
  await open('/flow')
  const dots = await centres()
  // Rest on the shot at 31, low in the plot, until the tooltip shows over
  // the dots above and to its right.
  const s = dots.find((d) => d.key === 'sh-31')
  await page.mouse.move(s.x, s.y)
  await waitFor(page, () => document.querySelector('.hp-tip')?.style.display === '', null, { what: 'the tooltip' })
  await page.waitForTimeout(500)
  const box = await page.evaluate(() => {
    const r = document.querySelector('.hp-tip').getBoundingClientRect()
    return { left: r.left, right: r.right, top: r.top, bottom: r.bottom }
  })
  const under = dots.find((d) => d.x > box.left + 1 && d.x < box.right - 1 && d.y > box.top + 1 && d.y < box.bottom - 1)
  assert.ok(under, `a dot under the tooltip ${JSON.stringify(box)}`)
  assert.equal(
    await page.evaluate(([x, y]) => !!document.elementFromPoint(x, y)?.closest('.hp-tip'), [under.x, under.y]),
    false,
    'the tooltip is not what the pointer hits',
  )
  await page.mouse.click(under.x, under.y)
  await waitFor(page, () => window.__sel.length === 1, null, { what: 'the select' })
  assert.deepEqual(await sel(), [{ x: under.key.replace(/^\D+-/, ''), series: under.series, key: under.key }])
  noErrors()
})

test('a morph keeps data-hp-active on the pointer’s dot; a history-cache copy has none', async () => {
  await open('/poll')
  await page.evaluate(() => {
    window.__swaps = 0
    document.addEventListener('htmx:after:swap', () => window.__swaps++)
  })
  const g = (await centres()).find((d) => d.key === 'g-23')
  await page.mouse.move(g.x, g.y + 2)
  await waitFor(page, () => document.querySelector('[data-hp-active]')?.getAttribute('data-hp-key') === 'g-23', null, { what: 'the mark' })
  // Watch the attribute through three swaps: the morph removes it, and the
  // client puts it back before the frame is drawn.
  await page.evaluate(() => {
    window.__changes = 0
    const el = document.querySelector('[data-hp-active]')
    window.__obs = new MutationObserver((ms) => (window.__changes += ms.length))
    window.__obs.observe(el, { attributes: true, attributeFilter: ['data-hp-active'] })
    window.__frames = 0
    window.__bare = 0
    const tick = () => {
      window.__frames++
      if (!document.querySelector('[data-hp-active]')) window.__bare++
      if (window.__frames < 120) requestAnimationFrame(tick)
    }
    requestAnimationFrame(tick)
  })
  const n = await page.evaluate(() => window.__swaps)
  await waitFor(page, (n) => window.__swaps >= n + 3, n, { what: 'three swaps', timeout: 5000 })
  assert.deepEqual(await active(), ['g-23'])
  const { changes, bare } = await page.evaluate(() => ({ changes: window.__changes, bare: window.__bare }))
  assert.equal(bare, 0, 'no frame without the mark')
  assert.ok(changes >= 2, `the morph removed the attribute and the client put it back (${changes} changes)`)

  // hx-history-cache: the saved copy leaves it out, the page keeps it.
  await open('/hc')
  const g2 = (await centres()).find((d) => d.key === 'g-23')
  await page.mouse.move(g2.x, g2.y)
  await waitFor(page, () => !!document.querySelector('[data-hp-active]'), null, { what: 'the mark' })
  await page.mouse.click(g2.x, g2.y)
  await page.waitForSelector('#p2')
  const saved = await page.evaluate(() =>
    Object.keys(sessionStorage)
      .filter((k) => k.startsWith('htmx-history-') && k !== 'htmx-history-index')
      .map((k) => sessionStorage.getItem(k)),
  )
  assert.ok(saved.some((s) => s.includes('id=\\"fl\\"') || s.includes('id="fl"')), 'the chart page was saved')
  assert.ok(saved.every((s) => !s.includes('data-hp-active')), 'no data-hp-active in the saved copy')
  await page.goBack()
  await page.waitForSelector('#fl')
  assert.deepEqual(await active(), [], 'none on the restored page until the pointer moves')
  await page.mouse.move(g2.x + 1, g2.y)
  await waitFor(page, () => document.querySelector('[data-hp-active]')?.getAttribute('data-hp-key') === 'g-23', null, { what: 'the mark again' })
  noErrors()
})
