// Every example in a real browser (examples/README.md): the Go dashboard,
// sensors, builds and gallery, every page of the variants, the chart
// types, the fourteen Go recipes, and the Python and Node servers. Each one is started on a free
// port in turn (the variants once per page), opened in one Chrome
// (reused from example to example), and checked for what any reader would
// notice first:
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
import { after, before, test } from 'node:test'
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { buildGo, cleanup, launch, python, shot, startServer, startStatic, tempDir, waitFor } from './harness.mjs'

// Simulated time runs this many times faster in the examples that take a
// speed flag, so a live chart's window moves within a few seconds.
const SPEED = '30'

// What counts as a chart: a chart (svg.hp, spec/spec.md §1) or a
// sparkline (svg.hp-spark with role="img", as Sparkline draws it). The
// 10x10 color-key swatches of the dashboard and builds pages are
// svg.hp-spark too, but aria-hidden decorations with no role, so they
// cannot stand in for a chart that failed to draw.
const CHARTS = 'svg.hp[data-hp], svg.hp-spark[role="img"]'

// The examples, in the order of examples/README.md. go: a main package
// under examples/; cmd: any other command. charts: how many charts
// (CHARTS) the page draws on load; it must draw exactly that many, each
// with a size. kbd: false for a page that loads no hx-plot.js; every
// other page must load it and answer the keyboard. live: a chart (or a
// list of them) that must change on its own. check: the example's gesture
// or feature. path:
// the page to open, if not /.
//
// The variants take no -speed: the stream sends a frame a real second and
// the polls run every 2 s over 10-second buckets, so a faster clock snaps
// the slide (spec §6.8.3, rule 9) and leaves no 304s. A polled card
// changes within a bucket and a poll, hence its liveTimeout.
const examples = [
  { name: 'python', cmd: [python, 'examples/python/server.py', '--speed', SPEED], addr: '--addr', charts: 3, live: '#throughput-body svg.hp', shot: true },
  { name: 'node', cmd: ['node', 'examples/node/server.mjs', '--speed', SPEED], addr: '--addr', charts: 3, live: '#throughput-body svg.hp', shot: true },
  { name: 'dashboard', go: 'dashboard', args: ['-speed', SPEED], charts: 8, live: '#throughput' },
  { name: 'sensors', go: 'sensors', args: ['-speed', SPEED], charts: 14, live: '#tiles svg.hp-spark', shot: true },
  { name: 'builds', go: 'builds', args: ['-speed', SPEED], charts: 5, check: selectDay, shot: true },
  { name: 'gallery', go: 'gallery', charts: 48, check: all(darkTheme, cellFocus), shot: true },
  { name: 'variants-line', go: 'variants', path: '/line', charts: 16, live: ['#line-stream', '#line-poll'], liveTimeout: 25000, check: all(variantsMatrix, variantsSelect('line-select'), variantsBrush('line-brush')), shot: true },
  { name: 'variants-area', go: 'variants', path: '/area', charts: 12, live: ['#area-stream', '#area-poll'], liveTimeout: 25000, check: variantsSelect('area-select') },
  { name: 'variants-bar', go: 'variants', path: '/bar', charts: 11, live: '#bar-poll', liveTimeout: 25000, check: variantsSelect('bar-select') },
  { name: 'variants-horizontal', go: 'variants', path: '/horizontal', charts: 11, live: '#horizontal-poll', liveTimeout: 25000, check: variantsSelect('horizontal-select'), shot: true },
  { name: 'variants-histogram', go: 'variants', path: '/histogram', charts: 13, live: ['#histogram-stream', '#histogram-poll'], liveTimeout: 25000, check: all(variantsSelect('histogram-select'), variantsBrush('histogram-brush')), shot: true },
  { name: 'variants-waterfall', go: 'variants', path: '/waterfall', charts: 11, live: '#waterfall-poll', liveTimeout: 25000, check: variantsSelect('waterfall-select') },
  { name: 'variants-box', go: 'variants', path: '/box', charts: 11, live: '#box-poll', liveTimeout: 25000, check: variantsSelect('box-select') },
  { name: 'variants-candle', go: 'variants', path: '/candle', charts: 11, live: ['#candle-stream', '#candle-poll'], liveTimeout: 25000, check: all(variantsSelect('candle-select'), variantsBrush('candle-brush')), shot: true },
  { name: 'variants-pie', go: 'variants', path: '/pie', charts: 11, live: '#pie-poll', liveTimeout: 25000, check: variantsSelect('pie-select'), shot: true },
  { name: 'variants-funnel', go: 'variants', path: '/funnel', charts: 8, live: '#funnel-poll', liveTimeout: 25000, check: variantsSelect('funnel-select') },
  { name: 'variants-scatter', go: 'variants', path: '/scatter', charts: 14, live: ['#scatter-stream', '#scatter-poll'], liveTimeout: 25000, check: all(variantsSelect('scatter-select'), variantsBrush('scatter-brush')) },
  { name: 'variants-annotations', go: 'variants', path: '/annotations', charts: 21, live: ['#annotations-stream', '#annotations-poll'], liveTimeout: 25000, check: variantsBrush('annotations-brush') },
  { name: 'variants-compact', go: 'variants', path: '/compact', charts: 20, live: ['#compact-live-table', '#compact-live-sparks-body'], liveTimeout: 25000, check: variantsDark, shot: true },
  { name: 'polling-ptag', go: 'recipes/polling-ptag', charts: 1, live: '#connections', liveTimeout: 25000, check: notModified },
  { name: 'sse-stream', go: 'recipes/sse-stream', charts: 1, live: '#throughput' },
  { name: 'sse-events', go: 'recipes/sse-events', charts: 1, live: '#queue' },
  { name: 'filters-form', go: 'recipes/filters-form', charts: 3, check: filterChange },
  { name: 'select-drilldown', go: 'recipes/select-drilldown', charts: 1, check: selectService },
  { name: 'brush-zoom', go: 'recipes/brush-zoom', charts: 1, check: brushZoom },
  { name: 'errors-noswap', go: 'recipes/errors-noswap', charts: 1, live: '#requests', liveTimeout: 25000 },
  { name: 'static-page', go: 'recipes/static-page', charts: 2, check: hover },
  { name: 'sizing', go: 'recipes/sizing', charts: 3, check: autosized },
  { name: 'theming', go: 'recipes/theming', charts: 3, check: darkTheme },
  { name: 'trace-theme', go: 'recipes/trace-theme', charts: 3, check: darkTheme },
  { name: 'sparkline-table', go: 'recipes/sparkline-table', charts: 10, kbd: false },
  { name: 'shot-map', go: 'recipes/shot-map', charts: 4, check: all(rinkColors, heatCells, darkTheme), shot: true },
  // charttypes and standalone-svg write files: their own tests below.
]

let bins
let browser
// The current example's requests that failed or answered 4xx/5xx, and its
// responses. Recording stops before the page is left, since leaving
// aborts the open stream and any poll in flight.
const seen = { on: false, failed: [], responses: [] }

before(async () => {
  // A Set: the variants' pages are six entries of one package.
  bins = buildGo([...new Set(examples.filter((e) => e.go).map((e) => './examples/' + e.go)), './examples/charttypes', './examples/recipes/standalone-svg'])
  // Every example listens on 127.0.0.1; requests anywhere else are
  // refused, apart from the pinned htmx files (see launch).
  browser = await launch('http://127.0.0.1:')
  const { page } = browser
  page.on('requestfailed', (r) => seen.on && seen.failed.push(`${r.url()}: ${r.failure()?.errorText}`))
  page.on('response', (r) => {
    if (!seen.on) return
    seen.responses.push({ url: r.url(), status: r.status() })
    if (r.status() >= 400) seen.failed.push(`${r.url()}: HTTP ${r.status()}`)
  })
})

after(cleanup)

for (const ex of examples) {
  test(ex.name, async () => {
    const { page } = browser
    const [cmd, ...args] = ex.go ? [bins.bin('./examples/' + ex.go), ...(ex.args ?? [])] : ex.cmd
    const server = await startServer(cmd, [...args, ex.addr ?? '-addr', '127.0.0.1:0'], { name: ex.name })
    try {
      await open(page, server.url + (ex.path ?? '/'), ex)
      if (ex.live) await updates(page, ex.live, ex.liveTimeout)
      await ex.check?.(page, server.url)
      if (ex.shot) await shot(page.locator('body'), 'example-' + ex.name)
      assertClean(ex.name)
    } finally {
      await leave(page)
      await server.stop()
    }
  })
}

// charttypes writes the README's chart-type thumbnails: every file must
// render through <img> at 320 × 160, as GitHub shows it, and open on its
// own; each one but the sparklines is a chart.
test('charttypes', async () => {
  const { page } = browser
  const out = tempDir('hp-charttypes-')
  const run = spawnSync(bins.bin('./examples/charttypes'), ['-out', out], { encoding: 'utf8' })
  assert.equal(run.status, 0, run.stderr)
  const svgs = readdirSync(out).filter((f) => f.endsWith('.svg'))
  assert.equal(svgs.length, 26, `expected a light and a dark file for thirteen types, got ${svgs}`)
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

// record forgets the last example's errors and requests and starts
// recording the next one's.
function record() {
  browser.errors.length = 0
  seen.failed.length = 0
  seen.responses.length = 0
  seen.on = true
}

// open loads url and checks what every example must do.
async function open(page, url, ex) {
  record()
  const res = await page.goto(url)
  assert.equal(res.status(), 200, `${url} answered ${res.status()}`)
  await page.evaluate(installSignature)
  // Every chart the page has must be drawn with a size: one hidden by a
  // CSS rule or a failed swap has a zero box.
  const count = () =>
    page.evaluate((sel) => {
      const all = [...document.querySelectorAll(sel)]
      const drawn = all.filter((s) => {
        const r = s.getBoundingClientRect()
        return r.width > 0 && r.height > 0
      })
      const name = (s) => (s.id ? '#' + s.id : (s.getAttribute('aria-label') ?? s.outerHTML.slice(0, 60)))
      return { all: all.length, drawn: drawn.length, hidden: all.filter((s) => !drawn.includes(s)).map(name) }
    }, CHARTS)
  try {
    await waitFor(
      page,
      ([sel, n]) =>
        [...document.querySelectorAll(sel)].filter((s) => {
          const r = s.getBoundingClientRect()
          return r.width > 0 && r.height > 0
        }).length >= n,
      [CHARTS, ex.charts],
      { what: `${ex.charts} drawn charts`, timeout: 15000 },
    )
  } finally {
    const c = await count()
    assert.deepEqual(
      { charts: c.all, drawn: c.drawn },
      { charts: ex.charts, drawn: ex.charts },
      `${ex.name}: expected ${ex.charts} charts, all drawn; hidden: ${c.hidden.join(', ') || 'none'}`,
    )
  }
  // The page loads hx-plot.js unless the example says it has no script,
  // so a page that drops its script tag fails here rather than skipping
  // the check below.
  const loaded = await page.evaluate(() => Boolean(window.hyperplot))
  assert.equal(loaded, ex.kbd !== false, ex.kbd === false ? `${ex.name} should load no hx-plot.js` : `${ex.name} does not load hx-plot.js`)
  if (ex.kbd === false) return
  // Keyboard reading (spec §6.5): Home on a chart with data announces its
  // first row in the live region.
  const id = await page.evaluate(() => {
    const chart = [...document.querySelectorAll('svg.hp[data-hp][id]')].find((s) => {
      const tips = s.querySelector('metadata.hp-tips')
      return tips && JSON.parse(tips.textContent).rows.length > 0
    })
    return chart?.id ?? null
  })
  assert.ok(id, `${ex.name}: no chart with an id and data to read with the keyboard`)
  await page.focus(`[id="${id}"]`)
  await page.keyboard.press('Home')
  await waitFor(page, () => [...document.querySelectorAll('.hp-live')].some((l) => l.textContent.trim() !== ''), null, {
    what: `keyboard reading on #${id}`,
    timeout: 5000,
  })
  await page.keyboard.press('Escape')
}

// leave stops recording and leaves the page, which closes its streams.
async function leave(page) {
  seen.on = false
  await page.goto('about:blank').catch(() => {})
}

function assertClean(name) {
  assert.deepEqual(browser.errors.map((e) => e.message), [], `${name}: page or console errors`)
  assert.deepEqual(seen.failed, [], `${name}: failed requests`)
}

// installSignature defines window.__hpSignature(sel) in the page: what the
// chart sel shows, independent of its size: the rows of its hover payload
// (spec §3.5), or the markup of a chart without one (a sparkline). It is
// installed by an evaluate, since the pages' policy forbids eval.
function installSignature() {
  window.__hpSignature = (sel) => {
    const el = document.querySelector(sel)
    if (!el) return null
    const tips = el.querySelector('metadata.hp-tips')
    return tips ? JSON.stringify(JSON.parse(tips.textContent).rows) : el.innerHTML
  }
}

// changed waits until the chart sel shows different data than first.
const changed = (page, sel, first, opts) =>
  waitFor(
    page,
    ([sel, first]) => {
      const sig = window.__hpSignature(sel)
      return sig && sig !== first
    },
    [sel, first],
    opts,
  )

// updates waits until the chart sel shows different data on its own.
// sel may be a list: every chart is read first, then each must change.
async function updates(page, sel, timeout = 15000) {
  const sels = [sel].flat()
  const firsts = await page.evaluate((sels) => sels.map((s) => window.__hpSignature(s)), sels)
  for (const [i, s] of sels.entries()) {
    assert.ok(firsts[i], `no ${s}`)
    await changed(page, s, firsts[i], { what: `a live update of ${s}`, timeout })
  }
}

// plotPoint returns page coordinates at fraction f across the plot of
// chart id, halfway down.
async function plotPoint(page, id, f) {
  const box = await page.locator('#' + id).boundingBox()
  const [vb, left, top, right, bottom] = await page.evaluate((id) => {
    const el = document.getElementById(id)
    return [el.viewBox.baseVal.width, ...el.getAttribute('data-hp-plot').split(' ').map(Number)]
  }, id)
  const k = box.width / vb
  return [box.x + (left + f * (right - left)) * k, box.y + ((top + bottom) / 2) * k]
}

// polling-ptag: the polls go out, and unchanged data answers 304. The data
// moves in real 10-second buckets and the page polls every 2 s, so a poll
// answers 304 only when it falls in the same bucket as the render it
// echoes the tag of. Which polls those are depends on the wall clock: if
// the page loads in the last 2 s of a bucket, the first poll already
// crosses into the next one and answers 200 with new data. So wait for a
// 304 rather than expecting one among the polls so far: the poll after
// any 200 is in that 200's bucket, so one comes within one poll interval;
// 12 s (more than a bucket plus a poll) leaves room for a slow machine.
async function notModified() {
  const polls = () => seen.responses.filter((r) => r.url.includes('/charts/connections'))
  for (let waited = 0; waited < 12000 && !polls().some((r) => r.status === 304); waited += 100) {
    await new Promise((r) => setTimeout(r, 100))
  }
  assert.ok(
    polls().some((r) => r.status === 304),
    `expected a 304 among the polls within 12 s, got ${polls().map((r) => r.status)}`,
  )
}

// brush-zoom: a drag across the chart zooms it through the server and
// pushes the range into the URL (spec §5.3).
async function brushZoom(page) {
  const span = () =>
    page.evaluate(() => {
      const [, d0, d1] = document.getElementById('latency').getAttribute('data-hp-x').split(' ')
      return d1 - d0
    })
  const before = await span()
  const [x0, y] = await plotPoint(page, 'latency', 0.3)
  const [x1] = await plotPoint(page, 'latency', 0.7)
  await page.mouse.move(x0, y)
  await page.mouse.down()
  await page.mouse.move(x1, y, { steps: 10 })
  await page.mouse.up()
  await waitFor(
    page,
    (before) => {
      const [, d0, d1] = document.getElementById('latency').getAttribute('data-hp-x').split(' ')
      return d1 - d0 < before * 0.7 && location.search.includes('from=')
    },
    before,
    { what: 'the zoomed chart' },
  )
}

// select-drilldown: Enter on a keyboard point selects that bar (spec
// §6.6), and the server answers with the service's detail chart.
async function selectService(page) {
  await page.focus('#errors')
  await page.keyboard.press('Home')
  await page.keyboard.press('Enter')
  await waitFor(page, () => document.getElementById('service-errors'), null, { what: 'the detail chart' })
}

// builds: the same drill-down on the days chart.
async function selectDay(page) {
  await page.focus('#days')
  await page.keyboard.press('End')
  await page.keyboard.press('Enter')
  await waitFor(page, () => document.getElementById('day-detail-heading'), null, { what: 'the day detail' })
}

// filters-form: one change to the form redraws the charts and pushes the
// filtered view into the URL.
async function filterChange(page) {
  const first = await page.evaluate(() => window.__hpSignature('#latency'))
  await page.locator('#filters input[type="checkbox"]').first().click()
  await changed(page, '#latency', first, { what: 'the filtered charts' })
  assert.match(await page.evaluate(() => location.search), /region=/, 'the filtered view is in the URL')
}

// sizing: hx-plot:autosize fetches the chart at its box's width (hp-w,
// spec §6.7), and the server draws it at that width.
async function autosized(page) {
  const sent = () => {
    const r = seen.responses.findLast((r) => r.status === 200 && /\/charts\/width\?(?:.*&)?hp-w=\d+/.test(r.url))
    return r && new URL(r.url).searchParams.get('hp-w')
  }
  for (let i = 0; i < 100 && !sent(); i++) await new Promise((r) => setTimeout(r, 100))
  const w = sent()
  assert.ok(w, 'expected a request for /charts/width with hp-w')
  await waitFor(page, (w) => document.getElementById('width')?.getAttribute('width') === w, w, {
    what: `the autosized chart at width ${w}`,
  })
}

// static-page: hovering a chart shows hx-plot.js's tooltip without htmx.
async function hover(page) {
  const [x, y] = await plotPoint(page, 'latency', 0.5)
  await page.mouse.move(x, y)
  await waitFor(page, () => document.querySelector('.hp-tip')?.style.display === '' && document.querySelector('.hp-tip-t')?.textContent, null, {
    what: 'the tooltip',
  })
  await page.mouse.move(0, 0)
}

// gallery, theming, trace-theme: the dark link is a plain link; the server writes
// data-theme on <html> and the charts draw in the dark palette.
async function darkTheme(page, url) {
  const ink = () => page.evaluate(() => getComputedStyle(document.querySelector('svg.hp')).getPropertyValue('--hp-series-1'))
  const light = await ink()
  const res = await page.goto(url + '/?theme=dark')
  assert.equal(res.status(), 200)
  assert.equal(await page.evaluate(() => document.documentElement.dataset.theme), 'dark')
  assert.notEqual(await ink(), light, 'the dark page looks different')
}

// shot-map: rink.css colors the rink's markings by their classes, and
// under forced colors (a Windows contrast theme) they take the system's
// CanvasText instead, as the core stylesheet paints every shape there:
// rink.css's rules sit inside @media (forced-colors: none).
async function rinkColors(page, url) {
  const res = await page.goto(url + '/?theme=light')
  assert.equal(res.status(), 200)
  const inks = () =>
    page.evaluate(() => {
      const stroke = (cls) => getComputedStyle(document.querySelector(`#rink path.hp-shape.${cls}`)).stroke
      return { red: stroke('red'), blue: stroke('blue'), boards: stroke('boards'), text: getComputedStyle(document.body).color }
    })
  const light = await inks()
  assert.deepEqual([light.red, light.blue, light.boards], ['rgb(200, 16, 46)', 'rgb(0, 51, 160)', 'rgb(75, 86, 97)'], 'rink.css colors the markings')
  await page.emulateMedia({ forcedColors: 'active' })
  try {
    const forced = await inks()
    for (const cls of ['red', 'blue', 'boards']) assert.equal(forced[cls], forced.text, `under forced colors .${cls} is CanvasText`)
  } finally {
    await page.emulateMedia({ forcedColors: 'none' })
  }
}

// shot-map's heat map: each cell fills from its step's token of the
// rink theme's ramp, opaque (the light ramp's step 1 is the recipe's own
// #cfe1f2), and the rink's lines sit over the cells in g.hp-overlay, still
// colored by rink.css.
async function heatCells(page, url) {
  const res = await page.goto(url + '/?theme=light')
  assert.equal(res.status(), 200)
  const got = await page.evaluate(() => {
    const style = (sel) => getComputedStyle(document.querySelector(sel))
    const q1 = style('#heat path.hp-cell.hp-q1')
    return {
      q1: q1.fill,
      opacity: q1.fillOpacity,
      red: style('#heat g.hp-overlay path.hp-shape.red').stroke,
      washes: [...document.querySelectorAll('#heat g.hp-annot path.hp-shape')].map((p) => p.classList[p.classList.length - 1]),
    }
  })
  assert.equal(got.q1, 'rgb(207, 225, 242)', 'step 1 fills from the rink theme\'s ramp')
  assert.equal(got.opacity, '1', 'cells are opaque')
  assert.equal(got.red, 'rgb(200, 16, 46)', 'the lines over the cells keep rink.css\'s colors')
  assert.deepEqual(got.washes, ['ice', 'crease-area'], 'only the washes stay under the cells')
}

// gallery's room heat map (cells in the default theme): hovering a cell of
// the ramp's darkest steps rings it with circle.hp-focus, and the ring
// stays visible over it (ADR 0008, "Reading limits"). The bare ring, in
// the text ink, measured about 1.4:1 against hp-q7 in light and 1.05:1 in
// dark; the stylesheet edges it with a surface-colored halo (Canvas under
// forced colors), so some pixel of the ring reaches 3:1 against the cell
// (WCAG 1.4.11) whatever the step. This measures the pixels Chrome draws,
// along a ray from the ring's centre through the ring and its halo, in
// both schemes, with and without forced colors. Under forced colors the
// cells also keep their ramp (g.hp-marks opts out of forcing) and are
// parted by Canvas hairlines.
async function cellFocus(page, url) {
  // A second page with no policy decodes the screenshots on a canvas.
  const decoder = await page.context().newPage()
  try {
    for (const theme of ['light', 'dark']) {
      for (const forced of ['none', 'active']) {
        await page.emulateMedia({ forcedColors: forced })
        const res = await page.goto(`${url}/?theme=${theme}`)
        assert.equal(res.status(), 200)
        for (const q of ['hp-q7', 'hp-q6']) {
          const what = `room-heat ${q}, ${theme}, forced colors ${forced}`
          const cell = page.locator(`#room-heat path.hp-cell.${q}`).first()
          await cell.scrollIntoViewIfNeeded()
          const box = await cell.boundingBox()
          await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2)
          await waitFor(page, () => document.querySelector('#room-heat .hp-focus')?.getAttribute('visibility') === 'visible', null, {
            what: `the ring on ${what}`,
          })
          const got = await page.evaluate((q) => {
            // color resolves a CSS color to rgb(), unforced as the marks
            // are (the CSSOM is not inline markup, so the page's policy
            // allows it).
            const color = (c, parent = document.body) => {
              const probe = document.createElement('div')
              probe.style.forcedColorAdjust = 'none'
              probe.style.color = c
              parent.append(probe)
              const out = getComputedStyle(probe).color
              probe.remove()
              return out
            }
            const svg = document.querySelector('#room-heat')
            const r = svg.querySelector('.hp-focus').getBoundingClientRect()
            const cell = getComputedStyle(svg.querySelector(`path.hp-cell.${q}`))
            return {
              x: r.x + r.width / 2,
              y: r.y + r.height / 2,
              fill: cell.fill,
              stroke: cell.stroke,
              canvas: color('Canvas'),
              step: color(getComputedStyle(svg).getPropertyValue(`--hp-seq-${q.slice(4)}`).trim(), svg.parentNode),
            }
          }, q)
          if (forced === 'active') {
            assert.equal(got.stroke, got.canvas, `${what}: Canvas hairlines part the cells`)
            assert.equal(got.fill, got.step, `${what}: the cell keeps its step of the ramp`)
          }
          const png = await page.screenshot({ clip: { x: Math.round(got.x) - 16, y: Math.round(got.y) - 16, width: 32, height: 32 } })
          const ray = await decoder.evaluate(async (b64) => {
            const img = new Image()
            img.src = 'data:image/png;base64,' + b64
            await img.decode()
            const c = document.createElement('canvas')
            c.width = img.width
            c.height = img.height
            const g = c.getContext('2d')
            g.drawImage(img, 0, 0)
            // 3 to 10 CSS px right of the centre: the ring (r 7, 2 px wide)
            // and its halo on both sides, and no further, since the
            // tooltip sits 12 px off the centre.
            const k = img.width / 32
            return Array.from({ length: Math.round(8 * k) }, (_, i) => [...g.getImageData(Math.round(19 * k) + i, Math.round(16 * k), 1, 1).data].slice(0, 3))
          }, png.toString('base64'))
          const fill = got.fill.match(/\d+/g).map(Number)
          const best = Math.max(...ray.map((p) => contrast(p, fill)))
          assert.ok(best >= 3, `${what}: the focus ring reaches ${best.toFixed(2)}:1 against the cell (${got.fill}), under 3:1`)
        }
        await page.mouse.move(0, 0)
      }
    }
  } finally {
    await page.emulateMedia({ forcedColors: 'none' })
    await decoder.close()
  }
}

// contrast is the WCAG contrast ratio of two sRGB colors, each [r, g, b]
// in 0 to 255.
function contrast(a, b) {
  const lum = (c) => {
    const [r, g, bl] = c.map((v) => ((v /= 255) <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4))
    return 0.2126 * r + 0.7152 * g + 0.0722 * bl
  }
  const [hi, lo] = [lum(a), lum(b)].sort((x, y) => y - x)
  return (hi + 0.05) / (lo + 0.05)
}

// all runs checks one after another, as one example's check.
function all(...checks) {
  return async (page, url) => {
    for (const check of checks) await check(page, url)
  }
}

// aside opens url in a second page of the same Chrome and runs fn on it:
// the variants' pages stream and poll, and leaving the main page would
// abort those requests mid-recording. The second page is held to the
// same rules as the main one: no page or console error (a CSP violation
// is one), no failed request, no 4xx or 5xx, checked before it closes.
async function aside(page, url, fn) {
  const p = await page.context().newPage()
  const bad = []
  p.on('pageerror', (e) => bad.push(e.message))
  p.on('console', (m) => m.type() === 'error' && bad.push(m.text()))
  p.on('requestfailed', (r) => bad.push(`${r.url()}: ${r.failure()?.errorText}`))
  p.on('response', (r) => r.status() >= 400 && bad.push(`${r.url()}: HTTP ${r.status()}`))
  try {
    const res = await p.goto(url)
    assert.equal(res.status(), 200, `${url} answered ${res.status()}`)
    const out = await fn(p)
    assert.deepEqual(bad, [], `${url}: errors or failed requests`)
    return out
  } finally {
    p.removeAllListeners()
    await p.close()
  }
}

// variants: the index's matrix. Every check mark opens a card that is on
// its page, and every dash gives a reason (build refuses a page that has
// neither for a mode). At phone width the matrix scrolls in its own box
// and the page does not scroll sideways (the cells' .sr-only spans are
// absolutely positioned, so the box must be their containing block).
async function variantsMatrix(page, url) {
  const cells = await aside(page, url + '/', async (p) => {
    const out = await p.evaluate(() => ({
      links: [...document.querySelectorAll('table.matrix td.yes a')].map((a) => a.href),
      reasons: [...document.querySelectorAll('table.matrix td.gap')].map((td) => td.querySelector('.reason')?.textContent.trim() ?? ''),
      cells: document.querySelectorAll('table.matrix tbody td').length,
    }))
    await p.setViewportSize({ width: 390, height: 844 })
    out.phone = await p.evaluate(() => {
      const de = document.documentElement
      return { scrollWidth: de.scrollWidth, clientWidth: de.clientWidth }
    })
    return out
  })
  assert.ok(
    cells.phone.scrollWidth <= cells.phone.clientWidth,
    `variants: the index scrolls sideways at 390 px: scrollWidth ${cells.phone.scrollWidth}, clientWidth ${cells.phone.clientWidth}`,
  )
  assert.equal(cells.links.length + cells.reasons.length, cells.cells, 'variants: a matrix cell is neither a link nor a reason')
  assert.ok(cells.links.length >= 40, `variants: ${cells.links.length} matrix links`)
  assert.deepEqual(
    cells.reasons.filter((r) => r === ''),
    [],
    'variants: a dash without a reason',
  )
  // One visit per page, then every anchor the matrix links on it.
  const byPage = Map.groupBy(cells.links, (href) => href.split('#')[0])
  for (const [href, links] of byPage) {
    const missing = await aside(page, href, (p) =>
      p.evaluate((ids) => ids.filter((id) => !document.getElementById(id)), links.map((l) => new URL(l).hash.slice(1))),
    )
    assert.deepEqual(missing, [], `${href} lacks the cards its matrix links name`)
  }
}

// variants: Enter on a select card's first point opens its detail panel,
// whose chart is #ID-panel, and Close empties it again.
function variantsSelect(id) {
  return async (page) => {
    await page.focus('#' + id)
    await page.keyboard.press('Home')
    await page.keyboard.press('Enter')
    await waitFor(page, (id) => document.getElementById(id + '-panel'), id, { what: `the ${id} detail` })
    assert.match(await page.locator(`#${id}-detail-status`).textContent(), /^Showing /)
    await page.locator(`#${id}-detail button`).click()
    await waitFor(page, (id) => !document.getElementById(id + '-panel'), id, { what: `the ${id} detail closed` })
  }
}

// variants: a drag across a brush card zooms it through the server, with
// its status line, and Reset zoom draws the whole range again.
function variantsBrush(id) {
  return async (page) => {
    const span = () =>
      page.evaluate((id) => {
        const [, d0, d1] = document.getElementById(id).getAttribute('data-hp-x').split(' ')
        return d1 - d0
      }, id)
    const whole = await span()
    await page.locator('#' + id).scrollIntoViewIfNeeded()
    const [x0, y] = await plotPoint(page, id, 0.3)
    const [x1] = await plotPoint(page, id, 0.7)
    await page.mouse.move(x0, y)
    await page.mouse.down()
    await page.mouse.move(x1, y, { steps: 10 })
    await page.mouse.up()
    await waitFor(
      page,
      ([id, whole]) => {
        const [, d0, d1] = document.getElementById(id).getAttribute('data-hp-x').split(' ')
        return d1 - d0 < whole * 0.7 && document.getElementById(id + '-status').textContent.startsWith('Zoomed to ')
      },
      [id, whole],
      { what: `the zoomed ${id}` },
    )
    await page.locator(`#ex-${id} button`, { hasText: 'Reset zoom' }).click()
    await waitFor(
      page,
      ([id, whole]) => {
        const [, d0, d1] = document.getElementById(id).getAttribute('data-hp-x').split(' ')
        return d1 - d0 === whole && document.getElementById(id + '-status').textContent.startsWith('The whole range')
      },
      [id, whole],
      { what: `${id} reset` },
    )
  }
}

// variants: the scheme and palette links write data-theme on <html> and
// swap the stylesheet: Trace's first series is its yellow in dark.
async function variantsDark(page, url) {
  const href = await page.evaluate(() => document.querySelector('.card-themes a[href*="theme=dark"]')?.href)
  assert.ok(href, 'variants: no Dark link on a themes card')
  await aside(page, url + '/compact?palette=trace&theme=dark', async (p) => {
    assert.equal(await p.evaluate(() => document.documentElement.dataset.theme), 'dark')
    const ink = await p.evaluate(() => getComputedStyle(document.querySelector('svg.hp, svg.hp-spark')).getPropertyValue('--hp-series-1').trim())
    assert.equal(ink.toLowerCase(), '#fae431', 'Trace in dark')
  })
}
