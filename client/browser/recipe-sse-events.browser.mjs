// The sse-events recipe in a real browser (examples/recipes/sse-events):
// one stream sends the chart as default messages and an "alert" named
// event when the queue crosses its limit. hx-sse (htmx 4.0.2) dispatches
// a named event on the stream element as a bubbling DOM event of that
// name, so the alerts panel's hx-trigger="alert from:body" hears it and
// GETs /alerts. The panel also GETs /alerts on htmx:sse:after:connection
// from:body, which hx-sse fires, bubbling, on the stream element each time
// a stream opens: a new stream has no Last-Event-ID, so it cannot replay a
// crossing that happened while no stream was open. These tests prove,
// under the page's strict Content-Security-Policy and with no hx-on:
//
//   - each alert event and each stream connection is followed by a GET
//     /alerts from the panel (HX-Source: div#alerts), and no GET comes
//     without one, while frames, which clearly outnumber alerts, trigger
//     none;
//   - the panel then shows the crossing the event named, and its summary
//     is what GET /alerts answers;
//   - after a resize replaces the stream element (and its stream), the
//     panel catches up with a crossing that happened while no stream was
//     open (the test holds the new stream back long enough for one), and
//     still hears the new stream's alerts: from:body is resolved once, but
//     body is never replaced.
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
// The depth stays on one side of the limit for under 60 s of the recipe's
// clock, 6 s of real time at -speed 10. Holding a new stream back for
// longer than that puts a crossing in the gap between two streams.
const gapMs = 7000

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
  // "A" is an alert event reaching document, "C" a stream opening, "G"
  // the panel's request starting, and frames counts the stream's default
  // messages. After each of the panel's swaps, panels records its newest
  // row and summary, with the length of seq at that moment.
  await context.addInitScript(() => {
    window.__seq = []
    window.__alerts = []
    window.__conns = []
    window.__panels = []
    window.__frames = 0
    // Capture, so these run before the panel's listeners on body (which
    // start the request inside the dispatch); bubbles is checked as well,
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
    document.addEventListener(
      'htmx:sse:after:connection',
      (e) => {
        window.__seq.push('C')
        window.__conns.push({ stream: e.target?.getAttribute?.('hx-sse:connect') ?? null, bubbles: e.bubbles })
      },
      true,
    )
    document.addEventListener('htmx:before:request', (e) => {
      if (e.target?.id === 'alerts') window.__seq.push('G')
    })
    document.addEventListener('htmx:after:swap', (e) => {
      if (e.target?.id !== 'alerts') return
      window.__panels.push({
        at: window.__seq.length,
        row: document.querySelector('#alerts li')?.id ?? null,
        summary: document.querySelector('#alerts .summary')?.textContent ?? null,
      })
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

const state = (page) =>
  page.evaluate(() => ({
    seq: window.__seq.join(''),
    alerts: window.__alerts,
    conns: window.__conns,
    panels: window.__panels,
  }))

// The clock of an alert's data, "above 700 at 14:21:49 (711 jobs)".
const clockOf = (data) => /\bat (\d\d:\d\d:\d\d)\b/.exec(data)?.[1]

// settled waits until every alert and connection so far has had its GET
// answered and swapped (seq ends in a G and the panel is not requesting;
// when an alert was the last signal, the panel's newest row is at its
// clock), and returns what the page saw at that moment, so an alert
// arriving after the wait cannot change what the test asserts.
const settled = (page, what) =>
  waitFor(
    page,
    () => {
      const seq = window.__seq.join('')
      const a = window.__alerts.at(-1)
      const m = a && /\bat (\d\d:\d\d:\d\d)\b/.exec(a.data)
      const li = document.querySelector('#alerts li')
      const lastSignal = seq.replace(/G/g, '').at(-1)
      const done =
        seq.endsWith('G') &&
        (lastSignal !== 'A' || li?.querySelector('time')?.textContent === m?.[1]) &&
        !document.querySelector('#alerts').classList.contains('htmx-request')
      return done
        ? {
            seq,
            alerts: [...window.__alerts],
            conns: [...window.__conns],
            frames: window.__frames,
            panel: li?.textContent.trim() ?? '',
            summary: document.querySelector('#alerts .summary')?.textContent ?? '',
          }
        : null
    },
    null,
    { what, timeout: 30000 },
  )

// serverSummary is the summary GET /alerts answers now. Node fetches it,
// not the page, so the page's request log holds the panel's GETs only.
async function serverSummary() {
  const res = await fetch(server.url + '/alerts')
  assert.equal(res.status, 200)
  const m = /<p class="summary">([^<]*)<\/p>/.exec(await res.text())
  assert.ok(m, 'GET /alerts has a summary')
  return m[1]
}

// matchesServer checks that the panel's summary, once settled, is what
// GET /alerts answers. The recipe's clock runs between the two reads, so
// a mismatch counts only when no alert follows it within a frame or so:
// a crossing in between is the stream's to report, and the panel then
// catches up.
async function matchesServer(page, what) {
  for (let tries = 0; ; tries++) {
    const s = await settled(page, what)
    const server = await serverSummary()
    if (s.summary === server) return
    await new Promise((r) => setTimeout(r, 1500))
    if ((await state(page)).seq === s.seq || tries >= 3) {
      assert.fail(`${what}: the panel says "${s.summary}", GET /alerts says "${server}"`)
    }
  }
}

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

// checkCausal asserts that every panel request (G) follows its own alert
// (A) or stream connection (C), and that nothing else made the panel ask.
// A signal that lands while a request runs waits for it (htmx's default
// "queue first"), so two close signals can share a G.
function checkCausal(seq) {
  assert.match(seq, /^([AC]+G)+$/, `alerts (A), connections (C) and panel requests (G) in order: ${seq}`)
}

const count = (seq, c) => seq.split(c).length - 1

// isStream matches the URL of the recipe's event stream.
const isStream = (u) => u.pathname === '/stream/queue'

test('an alert event or a new stream makes the panel fetch /alerts; frames do not', async () => {
  const { page, errors } = browser
  // No hx-on and no trigger filter anywhere: both are compiled as code,
  // which the CSP forbids, and the recipe needs neither.
  const html = await page.content()
  assert.doesNotMatch(html, /hx-on/, 'the page uses no hx-on')
  assert.match(html, /hx-trigger="alert from:body, htmx:sse:after:connection from:body"/)
  // The stream opened once ("load" swapped in the stream element), and
  // the panel re-read the list for it before any alert came.
  const first = await settled(page, 'the panel to answer the first connection')
  assert.match(first.seq, /^CG/, `the first stream's connection makes the panel ask: ${first.seq}`)
  assert.ok(
    first.conns[0].bubbles && first.conns[0].stream?.startsWith('/stream/queue?hp-w='),
    `a bubbling htmx:sse:after:connection from the stream element: ${JSON.stringify(first.conns[0])}`,
  )
  await matchesServer(page, 'the panel after the page loads')
  await waitFor(page, () => window.__alerts.length >= 2, null, { what: 'two alert events', timeout: 60000 })
  const s = await settled(page, 'the panel to show the newest alert')
  checkCausal(s.seq)
  assert.equal(count(s.seq, 'C'), 1, `one stream so far: ${s.seq}`)
  assert.ok(s.frames > s.alerts.length, `frames (${s.frames}) outnumber alerts (${s.alerts.length})`)
  await panelSent(count(s.seq, 'G'))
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
  await matchesServer(page, 'the panel after the alerts')
  assert.deepEqual(errors.map((e) => e.message), [], 'page or console errors (a CSP violation is one)')
})

test('after a resize replaces the stream, the panel catches up and still hears its alerts', async () => {
  const { page, errors } = browser
  const before = await state(page)
  const oldStream = before.alerts.at(-1).stream
  // Hold the next stream back for longer than the depth stays on one side
  // of the limit, so a crossing happens while no stream is open. No stream
  // sends that crossing as an alert: only the connection's GET shows it.
  let held = false
  const hold = async (route) => {
    if (!held) {
      held = true
      await new Promise((r) => setTimeout(r, gapMs))
    }
    await route.continue()
  }
  await page.route(isStream, hold)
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
  const swapped = await state(page)
  const n = swapped.alerts.length
  const lastPanel = swapped.panels.at(-1)
  // The held stream opens: its connection makes the panel ask, and the
  // answer has the crossing no stream reported.
  await waitFor(page, (url) => window.__conns.some((c) => c.stream === url), newStream, {
    what: 'the new stream to open',
    timeout: gapMs + 30000,
  })
  await page.unroute(isStream, hold)
  await settled(page, 'the panel to answer the new connection')
  const caught = await state(page)
  const sinceSwap = caught.seq.slice(swapped.seq.length)
  assert.match(sinceSwap, /^CG/, `the new connection is the first thing that makes the panel ask: ${sinceSwap}`)
  // The panel as the connection's GET left it, before any alert.
  const afterConn = caught.panels.find((p) => p.at > swapped.seq.length + 1)
  assert.ok(afterConn, `the panel swapped after the new connection: ${JSON.stringify(caught.panels)}`)
  assert.notEqual(
    afterConn.row,
    lastPanel?.row,
    `a crossing while no stream was open shows after the connection (was ${JSON.stringify(lastPanel)}, now ${JSON.stringify(afterConn)})`,
  )
  await matchesServer(page, 'the panel after the new stream opens')
  // The new stream's own alerts reach the panel too.
  await waitFor(
    page,
    ([n, url]) => window.__alerts.slice(n).some((a) => a.stream === url),
    [n, newStream],
    { what: 'an alert from the new stream', timeout: 60000 },
  )
  const s = await settled(page, "the panel to show the new stream's alert")
  checkCausal(s.seq)
  await panelSent(count(s.seq, 'G'))
  // Only the stream on the page sends alerts: the old one is closed.
  assert.ok(
    s.alerts.slice(n).every((a) => a.stream === newStream && a.connected),
    `alerts after the swap come from ${newStream}: ${JSON.stringify(s.alerts.slice(n))}`,
  )
  assert.equal(await page.locator('[hx-sse\\:connect]').count(), 1, 'one stream element')
  await matchesServer(page, "the panel after the new stream's alert")
  assert.deepEqual(errors.map((e) => e.message), [], 'page or console errors (a CSP violation is one)')
})
