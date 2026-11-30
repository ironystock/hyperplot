// The server guide (docs/implementing-a-server.md) in a real browser, its
// SSE variant above all. The guide's Python is assembled the way its
// readers assemble it: the spec's Appendix B as hp_wire.py, the guide's
// "server.py, part" blocks in order as server.py, and static/ holding
// htmx 4.0.2, hx-ptag, hx-sse and the client files. A small runner
// imports the guide's Handler and binds a free port. Every page is served
// with a strict Content-Security-Policy added here (the guide's server
// sends none), so an inline script or handler would fail the test.
//
//   - /live, the streamed page: the first frame is painted, the stream
//     connects once with hp-w and is an event stream, its first frame is
//     drawn at the container's width, and a moved window (every 10 s)
//     morphs into the same chart, which slides, keeps the keyboard focus
//     and keeps its table open. No polls, no errors, no failed requests.
//   - /, the polling page: the load poll carries hp-w and redraws the
//     chart at the container's width.
//
// docs/wire_test.go runs the same Python without a browser. Run with
// `npm run test:browser` (see harness.mjs); it needs Python 3.8+ (PYTHON,
// default python3; python on Windows) and npm ci for htmx.
import { after, before, test } from 'node:test'
import assert from 'node:assert/strict'
import { copyFileSync, existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { cleanup, launch, python, startServer, tempDir, waitFor } from './harness.mjs'

const here = fileURLToPath(new URL('.', import.meta.url))
const root = resolve(process.env.HP_REPO || join(here, '..', '..'))
const client = join(here, '..')
const htmxDist = join(client, 'node_modules', 'htmx.org', 'dist')
const CSP = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:"

// pythonBlocks returns the ```python blocks of a Markdown file whose first
// line contains marker, as docs/wire_test.go reads them.
function pythonBlocks(file, marker) {
  const blocks = []
  let cur = null
  for (const line of readFileSync(join(root, file), 'utf8').split('\n')) {
    const trim = line.trim()
    if (cur == null && trim === '```python') cur = []
    else if (cur != null && trim.startsWith('```')) {
      if (cur.length && cur[0].includes(marker)) blocks.push(cur.join('\n') + '\n')
      cur = null
    } else if (cur != null) cur.push(line)
  }
  return blocks
}

// RUNNER serves the guide's Handler on a free port and prints the line
// startServer waits for. The guide's own __main__ takes a fixed port.
const RUNNER = `from http.server import ThreadingHTTPServer

import server

httpd = ThreadingHTTPServer(('127.0.0.1', 0), server.Handler)
print('listening on http://127.0.0.1:%d' % httpd.server_address[1], flush=True)
httpd.serve_forever()
`

let server
let browser
// The requests that failed or answered 4xx/5xx, and every response.
// Recording stops before a page is left, since leaving aborts the stream.
const seen = { on: false, failed: [], responses: [] }

before(async () => {
  const dir = tempDir('hp-guide-')
  const wire = pythonBlocks('spec/spec.md', '')
  assert.equal(wire.length, 1, 'spec.md has one python block (Appendix B)')
  const parts = pythonBlocks('docs/implementing-a-server.md', '# server.py, part')
  assert.equal(parts.length, 5, 'the guide has five server.py parts')
  writeFileSync(join(dir, 'hp_wire.py'), wire[0])
  writeFileSync(join(dir, 'server.py'), parts.join('\n'))
  writeFileSync(join(dir, 'run.py'), RUNNER)
  // The guide's Setup table: these files in static/ next to server.py.
  mkdirSync(join(dir, 'static'))
  for (const [name, from] of [
    ['htmx.min.js', join(htmxDist, 'htmx.min.js')],
    ['hx-ptag.js', join(htmxDist, 'ext', 'hx-ptag.js')],
    ['hx-sse.js', join(htmxDist, 'ext', 'hx-sse.js')],
    ['hx-plot.js', join(client, 'hx-plot.js')],
    ['hx-plot-brush.js', join(client, 'hx-plot-brush.js')],
    ['hx-plot.css', join(client, 'hx-plot.css')],
  ]) {
    assert.ok(existsSync(from), `${from} is missing (npm ci in client/, and go test ./plot -run StylesheetFile -update for hx-plot.css)`)
    copyFileSync(from, join(dir, 'static', name))
  }
  server = await startServer(python, ['-B', join(dir, 'run.py')], { name: 'guide server' })
  browser = await launch(server.url)
  const { page } = browser
  // The guide's server sends no policy; the pages get the strict one the
  // examples send, so a CSP violation shows up as a console error.
  await page.route(
    (u) => u.origin === server.url && (u.pathname === '/' || u.pathname === '/live'),
    async (route) => {
      const res = await route.fetch()
      await route.fulfill({ response: res, headers: { ...res.headers(), 'content-security-policy': CSP } })
    },
  )
  page.on('requestfailed', (r) => seen.on && seen.failed.push(`${r.url()}: ${r.failure()?.errorText}`))
  page.on('response', (r) => {
    if (!seen.on) return
    seen.responses.push({ url: new URL(r.url()), status: r.status(), type: r.headers()['content-type'] ?? '' })
    if (r.status() >= 400) seen.failed.push(`${r.url()}: HTTP ${r.status()}`)
  })
})

after(cleanup)

async function open(page, path) {
  browser.errors.length = 0
  seen.failed.length = 0
  seen.responses.length = 0
  seen.on = true
  const res = await page.goto(server.url + path)
  assert.equal(res.status(), 200, `${path} answered ${res.status()}`)
  assert.equal(res.headers()['content-security-policy'], CSP, `${path} is served under the strict policy`)
}

async function leave(page) {
  seen.on = false
  await page.goto('about:blank').catch(() => {})
}

function assertClean(name) {
  assert.deepEqual(browser.errors.map((e) => e.message), [], `${name}: page or console errors`)
  assert.deepEqual(seen.failed, [], `${name}: failed requests`)
}

// chartWidth returns the viewBox width of #lt, which the server draws at hp-w.
const chartWidth = (page) => page.evaluate(() => Number(document.getElementById('lt')?.viewBox.baseVal.width ?? 0))

test('/live streams the chart over SSE and morphs each moved window in', async () => {
  const { page } = browser
  try {
    await open(page, '/live')
    // The stream's first frame replaces the 640 px first paint with one
    // drawn at the width the stream request carried.
    await waitFor(page, () => {
      const svg = document.getElementById('lt')
      return svg && svg.viewBox.baseVal.width !== 640 && svg.getBoundingClientRect().width > 0
    }, null, { what: 'the first stream frame', timeout: 15000 })
    const streams = seen.responses.filter((r) => r.url.pathname === '/stream')
    assert.equal(streams.length, 1, 'one stream connection')
    assert.match(streams[0].type, /^text\/event-stream/, 'the stream is an event stream')
    const w = Number(streams[0].url.searchParams.get('hp-w'))
    assert.ok(w > 640, `the stream request carries the container's width as hp-w (${streams[0].url.search})`)
    assert.equal(await chartWidth(page), w, 'the streamed frame is drawn at hp-w')

    // The table opened, and keyboard reading, before the window moves.
    await page.evaluate(() => {
      window.__lt = document.getElementById('lt')
      window.__x = window.__lt.getAttribute('data-hp-x')
      // Only a moved window slides: the slide is a Web Animation on the
      // chart, not a CSS transition.
      window.__sliding = () =>
        window.__lt.getAnimations({ subtree: true }).some((a) => !(a instanceof CSSTransition) && !(a instanceof CSSAnimation))
    })
    // The first stream frame changed the width, not the window, so nothing
    // slides once its swap has settled.
    await waitFor(page, () => !window.__sliding(), null, { what: 'no slide before the window moves', timeout: 5000 })
    await page.click('details > summary')
    assert.equal(await page.evaluate(() => document.querySelector('details').open), true, 'the table opens')
    await page.focus('#lt')
    await page.keyboard.press('Home')
    await waitFor(page, () => [...document.querySelectorAll('.hp-live')].some((l) => l.textContent.trim() !== ''), null, {
      what: 'keyboard reading on #lt',
      timeout: 5000,
    })

    // The window moves every 10 s; the next frame is morphed into the
    // same chart, which slides sideways rather than being replaced.
    const moved = await waitFor(
      page,
      () => {
        const svg = document.getElementById('lt')
        if (!svg || svg.getAttribute('data-hp-x') === window.__x) return null
        return {
          same: svg === window.__lt,
          sliding: window.__sliding(),
          focused: document.activeElement === svg,
          open: document.querySelector('details')?.open === true,
        }
      },
      null,
      { what: 'a moved window', timeout: 20000 },
    )
    assert.deepEqual(moved, { same: true, sliding: true, focused: true, open: true }, 'the moved window is morphed in')
    assert.equal(seen.responses.filter((r) => r.url.pathname === '/stream').length, 1, 'still one stream connection')
    assert.deepEqual(seen.responses.filter((r) => r.url.pathname === '/chart').map((r) => r.url.search), [], '/live never polls')
    assertClean('/live')
  } finally {
    await leave(page)
  }
})

test('/ polls the chart at the container width', async () => {
  const { page } = browser
  try {
    await open(page, '/')
    await waitFor(page, () => {
      const svg = document.getElementById('lt')
      return svg && svg.viewBox.baseVal.width !== 640 && svg.getBoundingClientRect().width > 0
    }, null, { what: 'the load poll', timeout: 15000 })
    const poll = seen.responses.find((r) => r.url.pathname === '/chart')
    assert.ok(poll, 'the load poll')
    assert.equal(poll.status, 200)
    assert.equal(await chartWidth(page), Number(poll.url.searchParams.get('hp-w')), 'the poll is drawn at hp-w')
    assert.equal(seen.responses.filter((r) => r.url.pathname === '/stream').length, 0, '/ opens no stream')
    assertClean('/')
  } finally {
    await leave(page)
  }
})
