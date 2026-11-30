// The errors-noswap recipe (examples/recipes/errors-noswap) in a real
// browser, under the real htmx 4.0.2 and the recipe's strict policy:
//
//   - a 503 with Retry-After and a 500 leave the last good frame on screen
//     (noSwap), the status line says which and why, and status.js skips
//     the polls inside the Retry-After wait;
//   - a poll that times out (hx-config timeout) and a 204 keep the frame
//     too, and say so, and the server sees the timed-out client leave;
//   - picking Healthy again brings the chart back to life;
//   - with the server stopped, the frame stays and the status says so.
//
// The recipe's own tests (go test) cover each answer on the server; this
// file proves what only the browser shows: what htmx swaps and what it
// does not, and that status.js runs under script-src 'self'.
//
// Chrome logs each 4xx/5xx as a console error and htmx logs htmx:error,
// so the console is expected to have errors here; the tests fail on a
// page error or a Content Security Policy violation instead. Run with
// `npm run test:browser` (see harness.mjs).
import { after, before, test } from 'node:test'
import assert from 'node:assert/strict'
import { buildGo, cleanup, launch, startServer, waitFor } from './harness.mjs'

const PKG = './examples/recipes/errors-noswap'

let server
let browser
let page
// Each answer to a poll: {status, at} with at in ms since the test began.
const polls = []
const pageErrors = []
const policy = []
const t0 = Date.now()

before(async () => {
  const bins = buildGo([PKG])
  // -speed 30: a 10-second bucket passes in a third of a second, so every
  // healthy poll draws a new frame.
  server = await startServer(bins.bin(PKG), ['-addr', '127.0.0.1:0', '-speed', '30'], { name: 'errors-noswap' })
  browser = await launch(server.url)
  page = browser.page
  page.on('response', (r) => {
    if (new URL(r.url()).pathname === '/charts/requests') polls.push({ status: r.status(), at: Date.now() - t0 })
  })
  page.on('pageerror', (e) => pageErrors.push(e))
  page.on('console', (m) => /Content Security Policy|Refused to/i.test(m.text()) && policy.push(m.text()))
})

after(async () => {
  await browser?.close()
  await server?.stop()
  await cleanup()
})

const frame = () => page.evaluate(() => document.getElementById('requests')?.getAttribute('data-hp-x') ?? null)
const status = () => page.evaluate(() => {
  const el = document.getElementById('status')
  return { text: el.textContent, state: el.getAttribute('data-state') }
})
const count = (code) => polls.filter((p) => p.status === code).length

// pick checks the radio for fail mode value ('' is Healthy).
const pick = (value) => page.check(`input[name="fail"][value="${value}"]`)

// waitStatus waits until the status line's text matches re.
const waitStatus = (re, what, timeout = 20000) =>
  waitFor(page, (src) => new RegExp(src).test(document.getElementById('status').textContent), re.source, { what, timeout })

// waitPolls waits until n answers with status code have arrived.
async function waitPolls(code, n, timeout = 20000) {
  for (let waited = 0; count(code) < n; waited += 100) {
    if (waited > timeout) assert.fail(`waited ${timeout} ms for ${n} answers of ${code}; got ${polls.map((p) => p.status)}`)
    await new Promise((r) => setTimeout(r, 100))
  }
}

// live waits for a healthy poll to draw a frame other than from, and
// returns it.
async function live(from) {
  await waitStatus(/^Live: the last poll answered 200/, 'the Live status')
  return waitFor(page, (from) => {
    const x = document.getElementById('requests')?.getAttribute('data-hp-x')
    return x && x !== from && x
  }, from, { what: 'a new frame' })
}

// kept asserts that the chart on screen is still the frame good, whole,
// and that no error body was swapped into its wrapper.
async function kept(good, what) {
  const got = await page.evaluate(() => {
    const wrap = document.getElementById('requests-poll')
    return {
      x: document.getElementById('requests')?.getAttribute('data-hp-x'),
      svgs: wrap.querySelectorAll('svg.hp').length,
      children: wrap.children.length,
      text: wrap.textContent,
    }
  })
  assert.equal(got.x, good, `${what}: the frame changed`)
  assert.equal(got.svgs, 1, `${what}: ${got.svgs} charts in the wrapper`)
  assert.equal(got.children, 1, `${what}: the wrapper has ${got.children} children`)
  assert.doesNotMatch(got.text, /maintenance|could not be drawn|too many requests/i, `${what}: an error body was swapped`)
}

function assertClean() {
  assert.deepEqual(pageErrors.map(String), [], 'page errors')
  assert.deepEqual(policy, [], 'policy violations')
}

test('the chart keeps its last good frame through a 503 and a 500, and the status says why', async () => {
  await page.goto(server.url + '/')
  const first = await frame()
  assert.ok(first, 'the page draws the chart')
  let good = await live(first)
  // While healthy the console is clean, as examples.browser.mjs expects
  // of every example.
  assert.deepEqual(browser.errors.map(String), [], 'console errors while healthy')
  assert.deepEqual(polls.filter((p) => p.status !== 200), [], 'non-200 polls while healthy')

  // 503 with Retry-After: 5.
  await pick('503')
  await waitStatus(/^Last poll: 503 Service Unavailable \(the metrics store is down/, 'the 503 status')
  good = await frame() // the last 200 may have landed between the pick and the 503
  assert.equal((await status()).state, 'error')
  assert.match((await status()).text, /keeps its last good frame\. Waiting 5 s before the next poll, as Retry-After asks\./)
  const n = count(503)
  await waitPolls(503, n + 1, 15000)
  await kept(good, 'after two 503s')
  // status.js skipped the polls inside the wait: the second 503 came at
  // least the 5 s Retry-After after the first, not one 2-second poll later.
  // (In practice 6 s: htmx's every 2s keeps its own interval, so the
  // first poll after the wait is the one at 6 s.)
  const fives = polls.filter((p) => p.status === 503)
  const gap = fives[n].at - fives[n - 1].at
  assert.ok(gap >= 5000, `the next 503 came ${gap} ms after the first; Retry-After asks for 5 s`)

  // 500: the render fails, nothing half-drawn reaches the page, no wait.
  await pick('500')
  await waitStatus(/^Last poll: 500 Internal Server Error \(the chart could not be drawn\)\. The chart keeps its last good frame\.$/, 'the 500 status')
  const m = count(500)
  await waitPolls(500, m + 2, 15000)
  await kept(good, 'after the 500s')

  // Healthy again: the chart moves on.
  await pick('')
  await live(good)
  assertClean()
})

test('a timeout and a 204 keep the frame too', async () => {
  await page.goto(server.url + '/')
  let good = await live(await frame())
  await pick('slow')
  await waitStatus(/^Last poll: timed out, no answer within 3 s\. The chart keeps its last good frame\.$/, 'the timeout status')
  good = await frame() // a healthy poll may have landed before the pick
  await new Promise((r) => setTimeout(r, 3500)) // another poll times out
  await kept(good, 'after a timeout')
  // htmx's abort reached the server: the handler saw its context end.
  assert.match(server.log(), /fail=slow: the client gave up before the answer/)

  await pick('204')
  await waitStatus(/^Last poll: 204 No Content\. Nothing new/, 'the 204 status', 25000)
  assert.equal((await status()).state, 'idle')
  const n = count(204)
  await waitPolls(204, n + 2)
  await kept(good, 'after the 204s')

  await pick('')
  await live(good)
  assertClean()
})

// Last, since it stops the server: a poll with no answer at all.
test('a stopped server keeps the frame, and the status says so', async () => {
  await page.goto(server.url + '/')
  const good = await live(await frame())
  await server.stop()
  await waitStatus(/^Last poll: no answer, the server may be down\. The chart keeps its last good frame\.$/, 'the server-down status')
  await new Promise((r) => setTimeout(r, 2500)) // another poll fails
  await kept(good, 'with the server stopped')
  assertClean()
})
