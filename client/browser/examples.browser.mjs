// Every example in a real browser (examples/README.md): the two pages of
// the showcase, the Go dashboard, sensors, builds and gallery, the chart types, the fifteen Go recipes,
// and the Python and Node servers; variants.browser.mjs,
// variants-shapes.browser.mjs, variants-parts.browser.mjs and
// variants-comparisons.browser.mjs open the variants' pages the same way. Each one is started on a free port in turn, opened
// in one Chrome (reused from example to example), and checked
// (examples.mjs) for what any reader would notice first:
//
//   - the page answers 200 and draws all its charts, each with a size;
//   - nothing fails: no page error, no console error (a Content-Security-
//     Policy violation is one; every example sends a strict policy), no
//     failed request and no 4xx or 5xx response;
//   - the page loads hx-plot.js (all but sparkline-table, which runs no
//     script) and keyboard reading works on a chart;
//   - a live example updates a chart on its own (a poll or an SSE message
//     with new data), and a gesture example answers its gesture (a brush
//     zooms, a select opens the detail, a filter change redraws).
//
// The per-example behaviour is tested in depth by each example's own tests
// (go test, unittest, node --test) and the dashboard's browser tests; this
// file checks that every example still works end to end in a browser.
// charttypes and standalone-svg write files rather than serving, so their
// files are served here and opened directly and through <img>.
//
// Run with `npm run test:browser` (see harness.mjs). The Python example
// needs Python 3.10+ (PYTHON, default python3; python on Windows).
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import {
  all, assertClean, autosized, bins, browser, brushZoom, cellFocus, darkTheme, filterChange, heatCells, hover, leave, notModified, openExamples, pickDay, record, rinkColors, selectDay, selectService,
} from './examples.mjs'
import { python, startStatic, tempDir, waitFor } from './harness.mjs'

// Simulated time runs this many times faster in the examples that take a
// speed flag, so a live chart's window moves within a few seconds.
const SPEED = '30'

// The examples, in the order of examples/README.md (examples.mjs says what
// an entry holds).
const examples = [
  { name: 'showcase-launch', go: 'showcase', path: '/launch', args: ['-now', '2026-12-24T20:02:00Z'], charts: 7, live: '#altitude', shot: true },
  { name: 'showcase-light', go: 'showcase', path: '/light', charts: 4, check: pickDay, shot: true },
  { name: 'python', cmd: [python, 'examples/python/server.py', '--speed', SPEED], addr: '--addr', charts: 3, live: '#throughput-body svg.hp', shot: true },
  { name: 'node', cmd: ['node', 'examples/node/server.mjs', '--speed', SPEED], addr: '--addr', charts: 3, live: '#throughput-body svg.hp', shot: true },
  { name: 'dashboard', go: 'dashboard', args: ['-speed', SPEED], charts: 8, live: '#throughput' },
  { name: 'sensors', go: 'sensors', args: ['-speed', SPEED], charts: 14, live: '#tiles svg.hp-spark', shot: true },
  { name: 'builds', go: 'builds', args: ['-speed', SPEED], charts: 5, check: selectDay, shot: true },
  { name: 'gallery', go: 'gallery', charts: 62, check: all(darkTheme, cellFocus), shot: true },
  { name: 'polling-ptag', go: 'recipes/polling-ptag', charts: 1, live: '#connections', liveTimeout: 25000, check: notModified },
  { name: 'sse-stream', go: 'recipes/sse-stream', charts: 1, live: '#throughput' },
  { name: 'sse-events', go: 'recipes/sse-events', charts: 1, live: '#queue' },
  { name: 'filters-form', go: 'recipes/filters-form', charts: 3, check: filterChange },
  { name: 'select-drilldown', go: 'recipes/select-drilldown', charts: 1, check: selectService },
  { name: 'brush-zoom', go: 'recipes/brush-zoom', charts: 1, check: brushZoom },
  { name: 'small-multiples', go: 'recipes/small-multiples', charts: 4, live: '#spend-us', liveTimeout: 40000 },
  { name: 'errors-noswap', go: 'recipes/errors-noswap', charts: 1, live: '#requests', liveTimeout: 25000 },
  { name: 'static-page', go: 'recipes/static-page', charts: 2, check: hover },
  { name: 'sizing', go: 'recipes/sizing', charts: 3, check: autosized },
  { name: 'theming', go: 'recipes/theming', charts: 3, check: darkTheme },
  { name: 'trace-theme', go: 'recipes/trace-theme', charts: 3, check: darkTheme },
  { name: 'sparkline-table', go: 'recipes/sparkline-table', charts: 10, kbd: false },
  { name: 'shot-map', go: 'recipes/shot-map', charts: 4, check: all(rinkColors, heatCells, darkTheme), shot: true },
  // charttypes and standalone-svg write files: their own tests below.
]

openExamples(examples, ['./examples/charttypes', './examples/recipes/standalone-svg'])

// charttypes writes the README's chart-type thumbnails: every file must
// render through <img> at 320 × 160, as GitHub shows it, and open on its
// own; each one but the sparklines is a chart.
test('charttypes', async () => {
  const { page } = browser
  const out = tempDir('hp-charttypes-')
  const run = spawnSync(bins.bin('./examples/charttypes'), ['-out', out], { encoding: 'utf8' })
  assert.equal(run.status, 0, run.stderr)
  const svgs = readdirSync(out).filter((f) => f.endsWith('.svg'))
  assert.equal(svgs.length, 48, `expected a light and a dark file for twenty-four types, got ${svgs}`)
  const server = await startStatic()
  for (const f of svgs) {
    server.handle('/' + f, (req, res) => res.writeHead(200, { 'content-type': 'image/svg+xml' }).end(readFileSync(join(out, f))))
  }
  server.page('/index.html', '<!doctype html><title>Chart types</title>' + svgs.map((f) => `<img src="${f}" alt="${f}">`).join(''))
  try {
    record()
    await page.goto(server.url + '/index.html')
    const images = await waitFor(
      page,
      (n) => {
        const imgs = [...document.images]
        return imgs.length >= n && imgs.every((i) => i.complete) && imgs.map((i) => [i.getAttribute('src'), i.naturalWidth, i.naturalHeight])
      },
      svgs.length,
      { what: 'the thumbnails' },
    )
    for (const [src, w, h] of images) assert.ok(w === 320 && h === 160, `${src} renders ${w} × ${h}, want 320 × 160`)
    for (const f of svgs) {
      await page.goto(server.url + '/' + f)
      const root = await page.evaluate(() => {
        const r = document.documentElement
        const box = r.getBoundingClientRect()
        return { name: r.localName, hp: r.getAttribute('data-hp'), w: box.width, h: box.height }
      })
      assert.equal(root.name, 'svg', f)
      assert.equal(root.hp, f.startsWith('sparklines') ? null : '1', `${f}: data-hp`)
      assert.ok(root.w > 0 && root.h > 0, `${f} has a size`)
    }
    assertClean('charttypes')
  } finally {
    await leave(page)
    await server.close()
  }
})

test('standalone-svg', async () => {
  const { page } = browser
  const out = tempDir('hp-standalone-')
  const run = spawnSync(bins.bin('./examples/recipes/standalone-svg'), ['-out', out], { encoding: 'utf8' })
  assert.equal(run.status, 0, run.stderr)
  const files = readdirSync(out)
  const svgs = files.filter((f) => f.endsWith('.svg'))
  assert.ok(svgs.length >= 2, `expected SVG files, got ${files}`)
  // Served as a static host would serve them; index.html gets the strict
  // policy of the other examples, so its <img> tags must be same-origin.
  const server = await startStatic()
  const types = { '.svg': 'image/svg+xml', '.css': 'text/css; charset=utf-8' }
  for (const f of files) {
    const type = types[f.slice(f.lastIndexOf('.'))]
    if (type) server.handle('/' + f, (req, res) => res.writeHead(200, { 'content-type': type }).end(readFileSync(join(out, f))))
  }
  server.page('/index.html', readFileSync(join(out, 'index.html'), 'utf8'))
  try {
    record()
    await page.goto(server.url + '/index.html')
    const images = await waitFor(
      page,
      (n) => {
        const imgs = [...document.images]
        return imgs.length >= n && imgs.every((i) => i.complete) && imgs.map((i) => [i.getAttribute('src'), i.naturalWidth])
      },
      svgs.length,
      { what: 'the images on index.html' },
    )
    for (const [src, w] of images) assert.ok(w > 0, `${src} did not render`)
    for (const f of svgs) {
      await page.goto(server.url + '/' + f)
      const root = await page.evaluate(() => {
        const r = document.documentElement
        const box = r.getBoundingClientRect()
        return { name: r.localName, hp: r.getAttribute('data-hp'), w: box.width, h: box.height }
      })
      assert.equal(root.name, 'svg', f)
      assert.equal(root.hp, '1', `${f} is a chart (data-hp)`)
      assert.ok(root.w > 0 && root.h > 0, `${f} has a size`)
    }
    assertClean('standalone-svg')
  } finally {
    await leave(page)
    await server.close()
  }
})
