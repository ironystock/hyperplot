// The sse-events recipe in a real browser (examples/recipes/sse-events):
// one stream sends the chart as default messages and an "alert" named
// event when the queue crosses its limit. hx-sse (htmx 4.0.2) dispatches
// a named event on the stream element as a bubbling DOM event of that
// name, so the alerts panel's hx-trigger="alert from:body" hears it and
// GETs /alerts. These tests prove, under the page's strict
// Content-Security-Policy and with no hx-on:
//
//   - each alert event is followed by exactly one GET /alerts from the
//     panel (HX-Source: div#alerts), and no GET comes without one, while
//     frames, which clearly outnumber alerts, trigger none;
//   - the panel then shows the crossing the event named;
//   - after a resize replaces the stream element (and its stream), the
//     panel still hears the new stream's alerts: from:body is resolved
//     once, but body is never replaced.
//
// Run with `npm run test:browser` (see harness.mjs), or alone:
// node --test --test-concurrency=1 --test-timeout=180000 browser/recipe-sse-events.browser.mjs
import { after, before, test } from 'node:test'
import assert from 'node:assert/strict'
import { buildGo, cleanup, launch, startServer, waitFor } from './harness.mjs'

const pkg = './examples/recipes/sse-events'
// At -speed 10 each one-second frame moves the clock 10 s on: the queue
// crosses its limit about twice in 75 s of its time, so roughly one frame
// in four carries an alert.
const args = ['-now', '2026-03-03T14:20:00Z', '-utc', '-speed', '10', '-addr', '127.0.0.1:0']

let server
let browser
// The GET /alerts requests the browser sent, with their HX-Source.
const panelRequests = []

before(async () => {
  const bins = buildGo([pkg])
  server = await startServer(bins.bin(pkg), args, { name: 'sse-events' })
  browser = await launch(server.url)
  const { context, page } = browser
  // Count in the page, in the order things happen there. An init script
  // runs before the page's own scripts (and is not subject to its CSP):
  // "A" is an alert event reaching document, "G" the panel's request
  // starting, and frames counts the stream's default messages.
  await context.addInitScript(() => {
    window.__seq = []
    window.__alerts = []
    window.__frames = 0
    // Capture, so this runs before the panel's listener on body (which
    // starts the request inside the dispatch); bubbles is checked as well,
    // since from:body hears only a bubbling event.
    document.addEventListener(
      'alert',
      (e) => {
        window.__seq.push('A')
        window.__alerts.push({
          data: e.detail?.data,
          stream: e.target?.getAttribute?.('hx-sse:connect') ?? null,
          connected: Boolean(e.target?.isConnected),
          bubbles: e.bubbles,
        })
      },
      true,
    )
    document.addEventListener('htmx:before:request', (e) => {
      if (e.target?.id === 'alerts') window.__seq.push('G')
    })
    document.addEventListener('htmx:sse:after:message', (e) => {
      if (!e.detail?.message?.event) window.__frames++
    })
  })
  page.on('request', (r) => {
    if (new URL(r.url()).pathname === '/alerts') panelRequests.push(r.headers()['hx-source'] ?? '')
  })
  const res = await page.goto(server.url + '/')
  assert.equal(res.status(), 200)
})

after(cleanup)

const state = (page) => page.evaluate(() => ({ seq: window.__seq.join(''), alerts: window.__alerts }))

// The clock of an alert's data, "above 700 at 14:21:49 (711 jobs)".
const clockOf = (data) => /\bat (\d\d:\d\d:\d\d)\b/.exec(data)?.[1]

// settled waits until every alert so far has had its GET answered and
// swapped (as many Gs as As, and the panel's newest row at the clock of
// the newest alert), and returns what the page saw at that moment, so an
// alert arriving after the wait cannot change what the test asserts.
const settled = (page, what) =>
  waitFor(
    page,
    () => {
      const seq = window.__seq.join('')
      const a = window.__alerts.at(-1)
      const m = a && /\bat (\d\d:\d\d:\d\d)\b/.exec(a.data)
      const li = document.querySelector('#alerts li')
      const done =
        m &&
        seq.split('A').length === seq.split('G').length &&
        li?.querySelector('time')?.textContent === m[1] &&
        !document.querySelector('#alerts').classList.contains('htmx-request')
      return done ? { seq, alerts: [...window.__alerts], frames: window.__frames, panel: li.textContent.trim() } : null
    },
    null,
    { what, timeout: 30000 },
  )

// panelSent waits until Node has seen the panel's first n requests (its
// request events can trail the page's own count) and checks that each
// came from the panel.
async function panelSent(n) {
  for (let waited = 0; panelRequests.length < n && waited < 5000; waited += 50) {
    await new Promise((r) => setTimeout(r, 50))
  }
  assert.ok(panelRequests.length >= n, `${panelRequests.length} GET /alerts seen, want ${n}`)
  assert.ok(
    panelRequests.slice(0, n).every((h) => h === 'div#alerts'),
    `every GET /alerts comes from the panel (HX-Source): ${panelRequests}`,
  )
}

// checkCausal asserts that the page's sequence is alert, GET, alert, GET…:
// every GET follows its own alert, and nothing else made the panel ask.
function checkCausal(seq) {
  assert.match(seq, /^(AG)+$/, `alerts (A) and panel requests (G) in order: ${seq}`)
}

test('an alert event makes the panel fetch /alerts; frames do not', async () => {
  const { page, errors } = browser
  // No hx-on and no trigger filter anywhere: both are compiled as code,
  // which the CSP forbids, and the recipe needs neither.
  const html = await page.content()
  assert.doesNotMatch(html, /hx-on/, 'the page uses no hx-on')
  assert.match(html, /hx-trigger="alert from:body"/)
  await waitFor(page, () => window.__alerts.length >= 2, null, { what: 'two alert events', timeout: 60000 })
  const s = await settled(page, 'the panel to show the newest alert')
  checkCausal(s.seq)
  assert.ok(s.frames > s.alerts.length, `frames (${s.frames}) outnumber alerts (${s.alerts.length})`)
  await panelSent(s.alerts.length)
  // The event was dispatched on the stream element, which bubbled it to
  // body; the panel's newest row is the crossing the newest event named.
  for (const a of s.alerts) {
    assert.ok(
      a.connected && a.bubbles && a.stream?.startsWith('/stream/queue?hp-w='),
      `a bubbling alert from the stream element: ${JSON.stringify(a)}`,
    )
    assert.match(a.data, /^(above|back below) 700 at \d\d:\d\d:\d\d \(\d+ jobs\)$/)
  }
  const newest = s.alerts.at(-1).data
  assert.ok(s.panel.startsWith(clockOf(newest)), `panel row "${s.panel}" is the alert "${newest}"`)
  assert.deepEqual(errors.map((e) => e.message), [], 'page or console errors (a CSP violation is one)')
})

test('after a resize replaces the stream, the panel still hears its alerts', async () => {
  const { page, errors } = browser
  const before = await state(page)
  const oldStream = before.alerts.at(-1).stream
  await page.setViewportSize({ width: 600, height: 900 })
  // The container fetches a new stream element at its new width and
  // replaces the old one with innerHTML, which closes the old stream.
  const newStream = await waitFor(
    page,
    (old) => {
      const el = document.querySelector('#queue-body [hx-sse\\:connect]')
      const url = el?.getAttribute('hx-sse:connect')
      return url && url !== old ? url : null
    },
    oldStream,
    { what: 'a new stream element at the new width' },
  )
  // From here on the old element is out of the document, and hx-sse
  // dispatches nothing for an element that is not connected.
  const n = (await state(page)).alerts.length
  await waitFor(
    page,
    ([n, url]) => window.__alerts.slice(n).some((a) => a.stream === url),
    [n, newStream],
    { what: 'an alert from the new stream', timeout: 60000 },
  )
  const s = await settled(page, "the panel to show the new stream's alert")
  checkCausal(s.seq)
  await panelSent(s.alerts.length)
  // Only the stream on the page sends alerts: the old one is closed.
  assert.ok(
    s.alerts.slice(n).every((a) => a.stream === newStream && a.connected),
    `alerts after the swap come from ${newStream}: ${JSON.stringify(s.alerts.slice(n))}`,
  )
  assert.equal(await page.locator('[hx-sse\\:connect]').count(), 1, 'one stream element')
  assert.deepEqual(errors.map((e) => e.message), [], 'page or console errors (a CSP violation is one)')
})
