// Hidden points (spec/spec.md §6.5) and point keys (§6.6, §6.7): in a real
// browser, a page stylesheet that hides some dots of a scatter plot (a
// filter checkbox and :has(), no script) takes them out of the pointer's
// nearest-point search, the keyboard's steps, the status region and
// select, through Element.checkVisibility; showing them again brings them
// back, with no event. A select carries the row's point key p as its
// detail's key. The test also measures what the visibility checks cost a
// pointer move over 300 dots, and reports it as a diagnostic. A filter
// whose own script hides every dot takes the chart out of the tab order
// (tabindex -1), focused or not, until a dot shows again; and of two
// coincident dots the pointer and a click take the one painted on top, a
// dot in g.hp-marks.hp-above over one of a series listed after it.
//
// The chart is written here as a server following the spec writes one
// (author classes on each dot, data-hp-key, the ROW field p), so the test
// needs no Go. Run with `npm run test:browser` (see harness.mjs).
import { after, test } from 'node:test'
import assert from 'node:assert/strict'
import { cleanup, launch, startStatic, waitFor } from './harness.mjs'

after(cleanup)

const COLS = 20
const ROWS = 15
const W = 400
const H = 300

// chart returns a 400 × 300 scatter plot of 300 dots on a 20 × 15 grid,
// 18 units apart across and 17 up, in one series. Dots in even columns are
// hits (class k-hit), the others misses (k-miss); each has the point key
// ev-{i}. Its rows read "hit 0", "miss 1", … so a test can tell them apart.
function chart() {
  const pts = []
  const rows = []
  const circles = []
  for (let i = 0; i < COLS * ROWS; i++) {
    const c = i % COLS
    const r = Math.floor(i / COLS)
    const x = 29 + c * 18
    const y = 271 - r * 17
    const kind = c % 2 ? 'miss' : 'hit'
    pts.push([x, y])
    rows.push({ t: `${kind} ${i}`, k: String(c), p: `ev-${i}`, v: [[1, 'Shots', String(r)]] })
    circles.push(
      `<circle class="hp-dot k-${kind}" data-hp-key="ev-${i}" cx="${x}" cy="${y}" r="4" fill="currentColor" stroke="#fff" stroke-width="2"><title>${kind} ${i}</title></circle>`,
    )
  }
  const tips = JSON.stringify({ mode: 'xy', pts, rows })
  return (
    `<svg xmlns="http://www.w3.org/2000/svg" id="ev" class="hp" viewBox="0 0 ${W} ${H}" width="${W}" height="${H}" role="img" ` +
    `aria-labelledby="ev-title" aria-describedby="ev-desc" tabindex="0" data-hp="1" data-hp-plot="20 20 380 280" ` +
    `data-hp-x="linear 0 19" data-hp-y="linear 0 14" font-family="system-ui, sans-serif" font-size="12">` +
    `<title id="ev-title">Events</title><desc id="ev-desc">Scatter plot with 1 series: Shots.</desc>` +
    `<g class="hp-marks"><g id="ev-s-1" class="hp-series hp-s1" data-hp-series="Shots">${circles.join('')}</g></g>` +
    `<g class="hp-hover" aria-hidden="true"><metadata class="hp-tips">${tips}</metadata></g></svg>`
  )
}

// The filter: a checkbox that hides the hits, in the page's stylesheet.
const CSS = 'body:has(#hide:checked) #ev .k-hit{display:none}\n'
// The select detail's modifier flags, for a click or key with none held.
const NO_MODIFIERS = { ctrlKey: false, metaKey: false, shiftKey: false, altKey: false }

// install defines window.__hp in the page (its CSP forbids eval, so the
// test calls the helpers by name):
//   centre(i)        the viewport position of point i's dot;
//   tip()            the tooltip's heading, or null while it is hidden;
//   cost(spots, n)   the mean time in µs of n redraws of the pointer state
//                    at the viewport positions spots in turn, through the
//                    client's internal render: the work of one coalesced
//                    pointer move (the nearest-point search with its
//                    visibility checks, the marks and the tooltip).
function install() {
  window.__hp = {
    centre(i) {
      const r = document.querySelectorAll('#ev circle.hp-dot')[i].getBoundingClientRect()
      return [r.x + r.width / 2, r.y + r.height / 2]
    },
    tip() {
      const el = document.querySelector('div.hp-tip')
      return el && el.style.display !== 'none' ? (el.querySelector('.hp-tip-t')?.textContent ?? '') : null
    },
    cost(spots, n) {
      const I = window.hyperplot._
      const c = I.cur()
      const t0 = performance.now()
      for (let k = 0; k < n; k++) {
        ;[c.x, c.y] = spots[k % spots.length]
        I.render()
      }
      return ((performance.now() - t0) / n) * 1000
    },
  }
}

test('dots hidden by a stylesheet are skipped by the pointer, the keyboard and select, and a select carries the point key', async (t) => {
  const server = await startStatic()
  server.handle('/filter.css', (req, res) => {
    res.writeHead(200, { 'content-type': 'text/css; charset=utf-8', 'cache-control': 'no-store' })
    res.end(CSS)
  })
  server.page(
    '/events',
    `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>hx-plot test</title>` +
      `<link rel="stylesheet" href="/plot.css"><link rel="stylesheet" href="/filter.css">` +
      `<script src="/htmx.js"></script><script src="/hx-plot.js"></script></head>` +
      `<body><label><input type="checkbox" id="hide"> Hide hits</label><div>${chart()}</div></body></html>`,
  )
  const { page, errors } = await launch(server.url)
  await page.goto(server.url + '/events')
  await waitFor(page, () => window.hyperplot?._ && window.htmx, null, { what: 'the extension' })
  assert.equal(await page.evaluate(() => typeof Element.prototype.checkVisibility), 'function', 'this Chrome has checkVisibility')
  await page.evaluate(install)
  await page.evaluate(() => {
    window.__selects = []
    document.addEventListener('htmx:plot:select', (e) => window.__selects.push(e.detail))
  })
  const hidden = () => page.evaluate(() => document.querySelector('#ev .k-hit').checkVisibility({ visibilityProperty: true }) === false)
  const tip = () => page.evaluate(() => window.__hp.tip())

  // Hit 42 (column 2, row 2), with the pointer 7 px toward miss 43, 11 px
  // from it: within the 12 px reach of both.
  const [x, y] = await page.evaluate(() => window.__hp.centre(42))
  const over = async () => {
    await page.mouse.move(x + 7, y)
    await page.waitForTimeout(50)
    return tip()
  }
  assert.equal(await over(), 'hit 42', 'the nearest dot')
  await page.click('#hide')
  assert.ok(await hidden(), 'the stylesheet hides the hits')
  assert.equal(await over(), 'miss 43', 'the nearest shown dot')
  await page.mouse.move(x, y)
  await page.waitForTimeout(50)
  assert.equal(await tip(), null, 'no shown dot within reach of a hidden one')
  await page.mouse.click(x, y)
  // Park the pointer off the chart and outlast the tooltip trap's 300 ms
  // grace, whose replayed pointer move would otherwise take over from the
  // keyboard point on a slow runner.
  await page.mouse.move(1, 1)
  await page.waitForTimeout(400)

  // The keyboard reads only misses, left to right, bottom to top.
  await page.focus('#ev')
  const read = []
  for (const key of ['Home', 'ArrowRight', 'ArrowRight', 'ArrowLeft', 'End']) {
    await page.keyboard.press(key)
    read.push(await page.evaluate(() => document.querySelector('div.hp-live').textContent))
  }
  t.diagnostic(`read: ${read.join(' | ')}`)
  assert.deepEqual(read, ['miss 1: Shots 0', 'miss 21: Shots 1', 'miss 41: Shots 2', 'miss 21: Shots 1', 'miss 299: Shots 14'])
  await page.keyboard.press('Enter')
  assert.deepEqual(await page.evaluate(() => window.__selects), [{ chart: 'ev', x: '19', series: 'Shots', index: 299, key: 'ev-299', ...NO_MODIFIERS }])

  // Shown again, with no event: the pointer finds the hit again.
  await page.click('#hide')
  assert.equal(await over(), 'hit 42')
  await page.mouse.click(x + 7, y)
  const got = await page.evaluate(() => window.__selects)
  assert.deepEqual(got.at(-1), { chart: 'ev', x: '2', series: 'Shots', index: 42, key: 'ev-42', ...NO_MODIFIERS })

  // The cost of a pointer move over 300 dots: all shown, the hits hidden
  // with the pointer over hits (each search then asks about a hidden dot
  // first), and without checkVisibility (the client before this change).
  const spots = await page.evaluate(() => [42, 44, 46, 102, 104, 106, 160, 162].map((i) => window.__hp.centre(i)).map(([x, y]) => [x + 7, y]))
  const n = 3000
  const measure = async (what) => {
    await page.mouse.move(spots[0][0], spots[0][1])
    await page.waitForTimeout(50)
    assert.notEqual(await tip(), null, `${what}: the pointer is on the chart`)
    // A first round warms the caches and the JIT up.
    await page.evaluate(([s, n]) => window.__hp.cost(s, n), [spots, n])
    return page.evaluate(([s, n]) => window.__hp.cost(s, n), [spots, n])
  }
  const shown = await measure('all shown')
  await page.click('#hide')
  const filtered = await measure('hits hidden')
  await page.evaluate(() => {
    window.__keep = Element.prototype.checkVisibility
    Element.prototype.checkVisibility = undefined
  })
  const base = await measure('without checkVisibility')
  await page.evaluate(() => {
    Element.prototype.checkVisibility = window.__keep
  })
  // And one checkVisibility call on its own, over all 300 dots: the most a
  // search could ask about if every dot were within reach.
  const call = await page.evaluate(() => {
    const dots = [...document.querySelectorAll('#ev circle.hp-dot')]
    const t0 = performance.now()
    for (let k = 0; k < 20; k++) for (const d of dots) d.checkVisibility({ visibilityProperty: true })
    return ((performance.now() - t0) / (20 * dots.length)) * 1000
  })
  t.diagnostic(
    `pointer move over 300 dots: ${shown.toFixed(1)} µs all shown, ${filtered.toFixed(1)} µs with the hits hidden, ` +
      `${base.toFixed(1)} µs without checkVisibility; one checkVisibility call ${call.toFixed(2)} µs`,
  )
  assert.ok(filtered < 1000, `a pointer move takes ${filtered.toFixed(1)} µs`)
  assert.deepEqual(
    errors.map((e) => e.message),
    [],
  )
})

// A filter whose own script hides every dot: a change handler on the
// checkbox toggles a class on the body. The client checks after the
// document's change and click events, a frame later, once the handler has
// run.
const FILTER_JS = "document.getElementById('none').addEventListener('change', (e) => document.body.classList.toggle('none', e.target.checked))\n"

test('a chart whose dots a filter all hides is no tab stop until one shows again', async () => {
  const server = await startStatic()
  server.handle('/filter.css', (req, res) => {
    res.writeHead(200, { 'content-type': 'text/css; charset=utf-8', 'cache-control': 'no-store' })
    res.end(CSS + 'body.none #ev .hp-dot{display:none}\n')
  })
  server.handle('/filter.js', (req, res) => {
    res.writeHead(200, { 'content-type': 'text/javascript; charset=utf-8', 'cache-control': 'no-store' })
    res.end(FILTER_JS)
  })
  server.page(
    '/stops',
    `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>hx-plot test</title>` +
      `<link rel="stylesheet" href="/plot.css"><link rel="stylesheet" href="/filter.css">` +
      `<script src="/htmx.js"></script><script src="/hx-plot.js"></script></head>` +
      `<body><label><input type="checkbox" id="hide"> Hide hits</label><label><input type="checkbox" id="none"> Hide all</label>` +
      `<div>${chart()}</div><button id="after">After</button><script src="/filter.js"></script></body></html>`,
  )
  const { page, errors } = await launch(server.url)
  await page.goto(server.url + '/stops')
  await waitFor(page, () => window.hyperplot?._ && window.htmx, null, { what: 'the extension' })
  // Park the pointer off the chart and outlast the tooltip trap's 300 ms
  // grace before any keyboard step.
  await page.mouse.move(1, 1)
  await page.waitForTimeout(400)
  const tabindex = () => page.evaluate(() => document.getElementById('ev').getAttribute('tabindex'))
  const active = () => page.evaluate(() => document.activeElement?.id)
  // tabFrom focuses the element with id and presses Tab: the id of where
  // the focus went.
  const tabFrom = async (id) => {
    await page.focus('#' + id)
    await page.keyboard.press('Tab')
    return active()
  }
  // toggle switches a checkbox with the keyboard (click and change events).
  const toggle = async (id) => {
    await page.focus('#' + id)
    await page.keyboard.press('Space')
  }
  // becomes waits until the chart's tabindex is want; stays waits past the
  // client's frame and returns it.
  const becomes = (want) => waitFor(page, (want) => document.getElementById('ev').getAttribute('tabindex') === want, want, { what: 'tabindex ' + want })
  const stays = async () => {
    await page.waitForTimeout(100)
    return tabindex()
  }

  assert.equal(await tabindex(), '0')
  await toggle('hide')
  assert.equal(await stays(), '0', 'the misses still show')
  assert.equal(await tabFrom('none'), 'ev')
  await toggle('none')
  await becomes('-1')
  assert.equal(await page.evaluate(() => document.body.className), 'none', 'the page’s handler ran')
  assert.equal(await tabFrom('none'), 'after', 'Tab skips the chart')
  await toggle('hide')
  assert.equal(await stays(), '-1', 'still every dot hidden')
  await toggle('none')
  await becomes('0')
  assert.equal(await tabFrom('none'), 'ev', 'the chart is a tab stop again')

  // A focused chart whose dots all hide keeps the focus (the filter
  // toggled by its own click, which also fires change).
  await page.keyboard.press('Home')
  const before = await page.evaluate(() => document.querySelector('div.hp-live').textContent)
  assert.match(before, /^hit 0: /, 'every dot shows')
  await page.evaluate(() => document.getElementById('none').click())
  await becomes('-1')
  assert.equal(await active(), 'ev', 'the focus stays')
  await page.evaluate(() => document.getElementById('none').click())
  await becomes('0')
  assert.deepEqual(
    errors.map((e) => e.message),
    [],
  )
})

// tie returns a scatter plot whose Goals series (listed first in the
// payload) is drawn over the axes, in g.hp-marks.hp-above, after the
// first g.hp-marks, which holds Shots: the goal's dot covers the shot's
// at (100, 100).
function tie() {
  const tips = JSON.stringify({
    mode: 'xy',
    pts: [[100, 100], [100, 100], [150, 60]],
    rows: [
      { t: 'goal', k: '1', v: [[1, 'Goals', '1']] },
      { t: 'shot', k: '2', v: [[2, 'Shots', '2']] },
      { t: 'far', k: '3', v: [[2, 'Shots', '3']] },
    ],
  })
  const dot = (x, y) => `<circle class="hp-dot" cx="${x}" cy="${y}" r="5" fill="currentColor"/>`
  return (
    `<svg xmlns="http://www.w3.org/2000/svg" id="tie" class="hp" viewBox="0 0 200 200" width="200" height="200" role="img" ` +
    `aria-labelledby="tie-title" tabindex="0" data-hp="1" data-hp-plot="20 20 180 180" data-hp-x="linear 0 10" data-hp-y="linear 0 10">` +
    `<title id="tie-title">Goals and shots</title>` +
    `<g class="hp-marks"><g class="hp-series hp-s2" data-hp-series="Shots">${dot(100, 100)}${dot(150, 60)}</g></g>` +
    `<g class="hp-marks hp-above"><g class="hp-series hp-s1" data-hp-series="Goals">${dot(100, 100)}</g></g>` +
    `<g class="hp-hover" aria-hidden="true"><metadata class="hp-tips">${tips}</metadata></g></svg>`
  )
}

test('of coincident dots the pointer and a click take the one painted on top', async () => {
  const server = await startStatic()
  server.page(
    '/tie',
    `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>hx-plot test</title>` +
      `<link rel="stylesheet" href="/plot.css"><script src="/htmx.js"></script><script src="/hx-plot.js"></script></head>` +
      `<body><div>${tie()}</div></body></html>`,
  )
  const { page, errors } = await launch(server.url)
  await page.goto(server.url + '/tie')
  await waitFor(page, () => window.hyperplot?._ && window.htmx, null, { what: 'the extension' })
  await page.evaluate(() => {
    window.__selects = []
    document.addEventListener('htmx:plot:select', (e) => window.__selects.push(e.detail))
  })
  const [x, y, painted] = await page.evaluate(() => {
    const goal = document.querySelector('#tie g.hp-above circle')
    const r = goal.getBoundingClientRect()
    const [x, y] = [r.x + r.width / 2, r.y + r.height / 2]
    return [x, y, document.elementFromPoint(x, y) === goal]
  })
  assert.ok(painted, 'the browser paints the goal on top')
  await page.mouse.move(x, y)
  await page.waitForTimeout(50)
  assert.equal(await page.evaluate(() => document.querySelector('div.hp-tip .hp-tip-t')?.textContent), 'goal')
  await page.mouse.click(x, y)
  assert.deepEqual(await page.evaluate(() => window.__selects), [{ chart: 'tie', x: '1', series: 'Goals', index: 0, ...NO_MODIFIERS }])
  assert.deepEqual(
    errors.map((e) => e.message),
    [],
  )
})
