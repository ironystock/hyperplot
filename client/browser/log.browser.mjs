// Log axes under the real htmx 4.0.2 on static pages (no Go), with the
// spec's log-y and log-x references. The client has no code for the kind
// log: it treats an x kind it does not know like band (spec/spec.md §4.2),
// and does not read data-hp-y. So these tests pin what a client released
// before log axes does with them (they were written against the scripts of
// v0.19.0, unchanged): on a log x axis hover, the keyboard and a select
// work, a drag and Shift with the arrow keys brush nothing, and a moved
// window is drawn where it belongs without a slide; on a log y axis
// everything works, the slide and the brush included.
//
// Run with `npm run test:browser` (see harness.mjs).
import { after, before, test } from 'node:test'
import assert from 'node:assert/strict'
import { cleanup, fixture, launch, startStatic, waitFor } from './harness.mjs'

let server
let browser
let page

const LX = fixture('log-x/chart.svg') // id lx: dots at x 1, 10, 100 and 1000 on log 1 1000
const LY = fixture('log-y/chart.svg') // id ly: lines over 2:00 to 2:30 PM on log 1 1000

// moved returns a chart as its server would draw it dx viewBox units
// further along, with the root's data-hp-x to: every x in the marks, the
// ticks and the labels less dx, and the first n points of the metadata gone
// (they left the window).
function moved(svg, dx, to, n) {
  const x = (v) => String(+(+v - dx).toFixed(2))
  const tips = /(<metadata class="hp-tips">)(.*?)(<\/metadata>)/
  const t = JSON.parse(tips.exec(svg)[2])
  t.rows = t.rows.slice(n)
  if (t.xs) t.xs = t.xs.slice(n).map((v) => +x(v))
  if (t.pts) t.pts = t.pts.slice(n).map(([px, py]) => [+x(px), py])
  const [head, rest] = svg.split('<g class="hp-marks"')
  const [marks, hover] = rest.split('<g class="hp-hover"')
  return (
    head.replace(/ data-hp-x="[^"]*"/, ` data-hp-x="${to}"`) +
    '<g class="hp-marks"' +
    marks
      .replace(/ c?x="([^"]*)"/g, (m, v) => m.replace(v, x(v)))
      .replace(/([ML])([-\d.]+),/g, (_, c, v) => c + x(v) + ',') +
    '<g class="hp-hover"' +
    hover.replace(tips, (_, a, b, c) => a + JSON.stringify(t) + c)
  )
}

const pageOf = (chart, next) =>
  `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>hx-plot log test</title>
<link rel="stylesheet" href="/plot.css"><script src="/htmx.js"></script><script src="/hx-plot.js"></script>
<script src="/hx-plot-brush.js"></script></head><body>
<div id="w" hx-plot:brush hx-get="${next}" hx-trigger="go" hx-swap="innerMorph">${chart}</div>
<div hx-get="/detail" hx-target="#out" hx-trigger="htmx:plot:select from:#w, htmx:plot:brush from:#w"></div><div id="out"></div></body></html>`

before(async () => {
  server = await startStatic()
  // 1 to 1,000 becomes 2 to 2,000: log10(2) of 68 units a decade.
  server.page('/x', pageOf(LX, '/x-next'))
  server.frames('/x-next', [moved(LX, 68 * Math.log10(2), 'log 2 2000', 1)])
  // 2:00 to 2:30 PM becomes 2:05 to 2:35: 5 of 30 minutes over 176.36.
  server.page('/y', pageOf(LY, '/y-next'))
  server.frames('/y-next', [moved(LY, 176.36 / 6, 'time 1772546700000 1772548500000', 1)])
  let n = 0
  server.handle('/detail', (req, res) => {
    res.writeHead(200, { 'content-type': 'text/html; charset=utf-8', 'cache-control': 'no-store' })
    res.end(`<p id="got">${++n}</p>`)
  })
  browser = await launch(server.url)
  page = browser.page
})

after(cleanup)

const noErrors = () => assert.deepEqual(browser.errors.splice(0).map((e) => e.message), [], 'page errors')
const details = () => server.log.filter((r) => r.path === '/detail').map((r) => r.params)

// open loads path and records every gesture in window.__got.
async function open(path) {
  await page.mouse.move(1, 1)
  await page.goto(server.url + path)
  await waitFor(page, () => window.hyperplot?._ && window.htmx, null, { what: 'the extension' })
  await page.evaluate(() => {
    window.__got = []
    for (const e of ['select', 'brush']) document.addEventListener('htmx:plot:' + e, () => window.__got.push(e))
  })
}

// next waits for request number n to /detail and returns its parameters.
async function next(n) {
  await waitFor(page, (n) => document.getElementById('got')?.textContent === String(n), n, { what: `request ${n}` })
  return details().at(-1)
}

// at returns the client coordinates of a point in the chart's own units.
const at = (id, x, y) =>
  page.evaluate(
    ([id, x, y]) => {
      const svg = document.getElementById(id)
      const p = new DOMPoint(x, y).matrixTransform(svg.getScreenCTM())
      return [p.x, p.y]
    },
    [id, x, y],
  )

const tip = () => page.evaluate(() => [...document.querySelectorAll('.hp-tip')].filter((e) => e.checkVisibility()).map((e) => e.textContent)[0])

async function drag(id, from, to, y) {
  await page.mouse.move(...(await at(id, from, y)))
  await page.mouse.down()
  await page.mouse.move(...(await at(id, (from + to) / 2, y)), { steps: 4 })
  await page.mouse.move(...(await at(id, to, y)), { steps: 4 })
  const rect = await page.evaluate((id) => !!document.querySelector(`#${id} rect.hp-brush`)?.checkVisibility(), id)
  await page.mouse.up()
  return rect
}

// swap swaps the next frame in and returns what is animated just after:
// the client's own animations by their first transform, and the
// stylesheet's transitions by property.
async function swap(id) {
  return page.evaluate(
    (id) =>
      new Promise((ok) => {
        document.addEventListener(
          'htmx:after:swap',
          () =>
            requestAnimationFrame(() => {
              const all = document.getElementById(id).getAnimations({ subtree: true })
              ok({
                slides: all.filter((a) => !(a instanceof CSSTransition)).map((a) => a.effect.getKeyframes()[0].transform),
                transitions: [...new Set(all.filter((a) => a instanceof CSSTransition).map((a) => a.transitionProperty))].sort(),
              })
            }),
          { once: true },
        )
        window.htmx.trigger('#w', 'go')
      }),
    id,
  )
}

// settled waits for every animation in the chart to end.
const settled = (id) => waitFor(page, (id) => !document.getElementById(id).getAnimations({ subtree: true }).length, id, { what: 'the animations to end' })

test('on a log x axis hover, the keyboard and a click read and select the points', async () => {
  const before = details().length
  await open('/x')
  await page.mouse.move(...(await at('lx', 160, 62)))
  await waitFor(page, () => document.querySelector('.hp-tip')?.checkVisibility(), null, { what: 'the tooltip' })
  assert.match(await tip(), /^100.*PUT/)
  await page.mouse.down()
  await page.mouse.up()
  assert.deepEqual(await next(before + 1), { 'hp-chart': 'lx', 'hp-x': '100', 'hp-series': 'PUT' })
  await page.focus('#lx')
  await page.keyboard.press('Home')
  await page.keyboard.press('ArrowRight')
  await page.keyboard.press('Enter')
  assert.deepEqual(await next(before + 2), { 'hp-chart': 'lx', 'hp-x': '10', 'hp-series': 'GET' })
  noErrors()
})

test('a log x axis is not brushed, by drag or by keyboard: no rectangle, event or request', async () => {
  const before = details().length
  await open('/x')
  // Pressed and released away from the points, so the click selects none.
  assert.equal(await drag('lx', 50, 200, 90), false, 'no brush rectangle')
  await page.waitForTimeout(200)
  assert.deepEqual(await page.evaluate(() => window.__got), [])
  await page.focus('#lx')
  await page.keyboard.press('Home')
  await page.keyboard.press('Shift+ArrowRight')
  assert.equal(await page.evaluate(() => !!document.querySelector('#lx rect.hp-brush')?.checkVisibility()), false)
  await page.keyboard.press('Enter')
  assert.deepEqual(await next(before + 1), { 'hp-chart': 'lx', 'hp-x': '10', 'hp-series': 'GET' }, 'Shift+ArrowRight only stepped')
  assert.deepEqual(await page.evaluate(() => window.__got), ['select'])
  noErrors()
})

test('a moved log x window does not slide: the stylesheet moves the marks, which end where they are drawn', async () => {
  await open('/x')
  const got = await swap('lx')
  assert.deepEqual(got.slides, [], 'the client animates nothing')
  assert.deepEqual(got.transitions, ['cx'], 'the stylesheet moves the dots')
  await settled('lx')
  const dots = await page.evaluate(() =>
    [...document.querySelectorAll('#lx circle.hp-dot')].map((c) => [+c.getAttribute('cx'), parseFloat(getComputedStyle(c).cx)]),
  )
  assert.deepEqual(dots.map(([a]) => a), [3.53, 71.53, 207.53, 139.53, 255.06])
  for (const [attr, drawn] of dots) assert.ok(Math.abs(attr - drawn) < 0.01, `${drawn} is not ${attr}`)
  // The new frame is live: a hover reads the point where it now is.
  await page.mouse.move(...(await at('lx', 139.53, 62)))
  await waitFor(page, () => document.querySelector('.hp-tip')?.checkVisibility(), null, { what: 'the tooltip' })
  assert.match(await tip(), /^100.*PUT/)
  noErrors()
})

test('a time window slides on a log y axis as on a linear one', async () => {
  await open('/y')
  const got = await swap('ly')
  const lines = got.slides.filter((s) => /scaleX/.test(s))
  assert.equal(lines.length, 2, `both lines slide: ${got.slides}`)
  for (const s of lines) assert.match(s, /^translateX\(29\.39\d*px\) scaleX\(1\)$/)
  await settled('ly')
  assert.equal(await page.evaluate(() => document.querySelector('#ly path.hp-line').getAttribute('d')), 'M-0.57,98L58.22,62.55L117,27.1')
  noErrors()
})

test('a time axis is brushed and selected on a log y axis', async () => {
  const before = details().length
  await open('/y')
  assert.equal(await drag('ly', 28.82, 117, 62), true, 'the brush rectangle')
  const range = await next(before + 1)
  assert.equal(range['hp-chart'], 'ly')
  // To the second: the mouse lands on whole CSS pixels.
  const near = (got, want) => assert.ok(Math.abs(Date.parse(got) - Date.parse(want)) < 6000, `${got} is not about ${want}`)
  near(range['hp-x0'], '2026-03-03T14:00:00Z')
  near(range['hp-x1'], '2026-03-03T14:15:00Z')
  await page.keyboard.press('Escape')
  await page.mouse.click(...(await at('ly', 88, 90)))
  assert.deepEqual(await next(before + 2), { 'hp-chart': 'ly', 'hp-x': '2026-03-03T14:10:00Z' })
  noErrors()
})
