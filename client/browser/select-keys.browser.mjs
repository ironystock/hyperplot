// Selects under the real htmx 4.0.2 on static pages (no Go): the point keys
// of modes x and band (spec/spec.md §6.6), which a click on a dot of a
// line-and-dot chart and Enter on a bar chart send as hp-key; the modifier
// flags of a Ctrl-click, of Shift+Enter and of Ctrl+Enter, which are in the
// detail and in no parameter; and the client README's two ways to leave a modified click
// alone, a trigger filter (on a page without a CSP: htmx compiles filters
// with new Function) and a capture listener (under the strict CSP). Every
// test fails on a page error.
//
// Run with `npm run test:browser` (see harness.mjs).
import { after, before, test } from 'node:test'
import assert from 'node:assert/strict'
import { cleanup, fixture, launch, startStatic, waitFor } from './harness.mjs'

let server
let browser
let page

const KX = fixture('dot-keys-x/chart.svg') // id kx, mode x: the Flow line, and Shots and Goals dots with keys
const BK = fixture('bar-keys-band/chart.svg') // id bk, mode band: North and South bars with keys, West without

const head = `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>hx-plot select test</title>
<link rel="stylesheet" href="/plot.css"><script src="/htmx.js"></script><script src="/hx-plot.js"></script></head><body>`
// A select of the chart in #w asks /detail for the box #out, unless filter
// (an hx-trigger filter) says no.
const select = (chart, filter = '') =>
  `${head}<div id="w">${chart}</div>` +
  `<div hx-get="/detail" hx-target="#out" hx-trigger="htmx:plot:select${filter} from:#w"></div><div id="out"></div></body></html>`
const MODIFIED = '[!(detail.ctrlKey || detail.metaKey || detail.shiftKey || detail.altKey)]'

before(async () => {
  server = await startStatic()
  server.page('/x', select(KX))
  server.page('/band', select(BK))
  server.page('/filter', select(KX, MODIFIED), { csp: false })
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
const ready = () => waitFor(page, () => window.hyperplot?._ && window.htmx, null, { what: 'the extension' })

// open loads path and records every select's detail in window.__sel.
async function open(path) {
  await page.goto(server.url + path)
  await ready()
  await page.evaluate(() => {
    window.__sel = []
    document.addEventListener('htmx:plot:select', (e) => window.__sel.push(e.detail))
  })
}

// details returns the parameters of the requests to /detail so far.
const details = () => server.log.filter((r) => r.path === '/detail').map((r) => r.params)

// next waits for request number n to /detail and returns its parameters.
async function next(n) {
  await waitFor(page, (n) => document.getElementById('got')?.textContent === String(n), n, { what: `request ${n}` })
  return details().at(-1)
}

// centre returns the client coordinates of the middle of the element sel,
// checking that it is what the pointer hits there.
async function centre(sel) {
  const [x, y, hit] = await page.evaluate((sel) => {
    const r = document.querySelector(sel).getBoundingClientRect()
    const x = r.x + r.width / 2
    const y = r.y + r.height / 2
    return [x, y, document.elementFromPoint(x, y) === document.querySelector(sel)]
  }, sel)
  assert.ok(hit, `${sel} is under the pointer`)
  return [x, y]
}

test('in mode x a click on a dot sends its point key, a click on the line none, and a Ctrl-click its ctrlKey', async () => {
  const before = details().length
  await open('/x')
  await page.mouse.click(...(await centre('circle[data-hp-key="s1"]')))
  assert.deepEqual(await next(before + 1), { 'hp-chart': 'kx', 'hp-x': '1', 'hp-series': 'Shots', 'hp-key': 's1' })
  // A point on the Flow line, near its start (x 1), clear of the dots.
  const [lx, ly] = await page.evaluate(() => {
    const path = document.querySelector('#kx path.hp-line')
    const p = path.getPointAtLength(4).matrixTransform(path.getScreenCTM())
    return [p.x, p.y]
  })
  assert.equal(await page.evaluate(([x, y]) => document.elementFromPoint(x, y)?.getAttribute('class'), [lx, ly]), 'hp-line')
  await page.mouse.click(lx, ly)
  assert.deepEqual(await next(before + 2), { 'hp-chart': 'kx', 'hp-x': '1', 'hp-series': 'Flow' }, 'a series without keys')
  // Ctrl held: the detail says so; the parameters are the same.
  await page.keyboard.down('Control')
  await page.mouse.click(...(await centre('circle[data-hp-key="g1"]')))
  await page.keyboard.up('Control')
  assert.deepEqual(await next(before + 3), { 'hp-chart': 'kx', 'hp-x': '1', 'hp-series': 'Goals', 'hp-key': 'g1' })
  const sel = await page.evaluate(() => window.__sel)
  assert.deepEqual(
    sel.map((d) => [d.series, d.key, d.ctrlKey, d.metaKey, d.shiftKey, d.altKey]),
    [
      ['Shots', 's1', false, false, false, false],
      ['Flow', undefined, false, false, false, false],
      ['Goals', 'g1', true, false, false, false],
    ],
  )
  noErrors()
})

test('in mode band Enter sends the one keyed entry, none for two, and Shift+Enter and Ctrl+Enter their flags', async () => {
  const before = details().length
  await open('/band')
  // The pointer parked off the chart, and past the tooltip's 300 ms grace.
  await page.mouse.move(1, 1)
  await page.waitForTimeout(350)
  await page.focus('#bk')
  await page.keyboard.press('End')
  await page.keyboard.press('Enter')
  assert.deepEqual(await next(before + 1), { 'hp-chart': 'bk', 'hp-x': 'Q3', 'hp-key': 's3' }, "North's Q3 bar is not drawn")
  await page.keyboard.press('Home')
  await page.keyboard.press('Enter')
  assert.deepEqual(await next(before + 2), { 'hp-chart': 'bk', 'hp-x': 'Q1' }, 'two keyed entries: no key')
  await page.keyboard.press('ArrowRight')
  await page.keyboard.press('Shift+Enter')
  assert.deepEqual(await next(before + 3), { 'hp-chart': 'bk', 'hp-x': 'Q2', 'hp-key': 'n2' })
  // Ctrl+Enter selects too (v0.19.0), with its ctrlKey; Alt+Enter is the
  // browser's.
  await page.keyboard.press('Control+Enter')
  assert.deepEqual(await next(before + 4), { 'hp-chart': 'bk', 'hp-x': 'Q2', 'hp-key': 'n2' })
  await page.keyboard.press('Alt+Enter')
  await page.waitForTimeout(300)
  const sel = await page.evaluate(() => window.__sel)
  assert.deepEqual(
    sel.map((d) => [d.x, d.key, d.shiftKey, d.ctrlKey]),
    [
      ['Q3', 's3', false, false],
      ['Q1', undefined, false, false],
      ['Q2', 'n2', true, false],
      ['Q2', 'n2', false, true],
    ],
  )
  assert.equal(details().length, before + 4)
  noErrors()
})

test('the README recipes leave a modified click alone: a trigger filter, and a capture listener under a CSP', async () => {
  // The filter (a page without a CSP: htmx compiles it with new Function).
  let before = details().length
  await open('/filter')
  const dot = await centre('circle[data-hp-key="s2"]')
  await page.keyboard.down('Shift')
  await page.mouse.click(...dot)
  await page.keyboard.up('Shift')
  await page.mouse.click(...dot)
  assert.deepEqual(await next(before + 1), { 'hp-chart': 'kx', 'hp-x': '2', 'hp-series': 'Shots', 'hp-key': 's2' })
  await page.waitForTimeout(300)
  assert.equal(details().length, before + 1, 'the Shift-click made no request')
  assert.deepEqual((await page.evaluate(() => window.__sel)).map((d) => d.shiftKey), [true, false])
  // The capture listener of a script file, under the strict CSP.
  before = details().length
  await open('/x')
  await page.evaluate(() =>
    document.addEventListener(
      'htmx:plot:select',
      (e) => {
        const d = e.detail
        if (d.ctrlKey || d.metaKey || d.shiftKey || d.altKey) e.stopPropagation()
      },
      true,
    ),
  )
  await page.keyboard.down('Alt')
  await page.mouse.click(...dot)
  await page.keyboard.up('Alt')
  await page.mouse.click(...dot)
  assert.deepEqual(await next(before + 1), { 'hp-chart': 'kx', 'hp-x': '2', 'hp-series': 'Shots', 'hp-key': 's2' })
  await page.waitForTimeout(300)
  assert.equal(details().length, before + 1, 'the Alt-click made no request')
  noErrors()
})
