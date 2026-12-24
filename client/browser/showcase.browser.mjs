// The showcase (examples/showcase) in a real browser, under the real htmx
// 4.0.2 and the pages' strict policy. Launch night:
//
//   - one stream moves every chart, the clock and the log, an event is
//     announced as it happens, and there is never a second stream open:
//     not after a zoom, an event, a way back or a new width;
//   - a drag, a drag with the keyboard and the form zoom every chart of the
//     flight, "Back to live" returns, and each view has an address that
//     Back, Forward and a reload show again;
//   - an event opens from its dot and from the log.
//
// A year of light:
//
//   - every control, a click in the year chart and one in the moon calendar
//     change the page, the address and the other controls;
//   - dragging the slider redraws on the way and leaves one step of history;
//   - Back and Forward bring the charts and the controls back.
//
// Both: no sideways scrolling at 360, 768 and 1280 pixels, text contrast of
// 4.5:1, and the pages without JavaScript. The Go tests cover what the
// server answers. Run with `npm run test:browser` (see harness.mjs).
import { after, before, beforeEach, test } from 'node:test'
import assert from 'node:assert/strict'
import { buildGo, cleanup, launch, startServer, waitFor } from './harness.mjs'

const PKG = './examples/showcase'

let live // T+02:35 when it starts, in real time: the engines stop 16 s later
let still // the same clock, a hundred times slower: T+09:30, in orbit
let browser
let page

// The addresses of the launch streams that are open now.
const streams = new Set()

before(async () => {
  const bins = buildGo([PKG])
  const start = (now, speed) =>
    startServer(bins.bin(PKG), ['-addr', '127.0.0.1:0', '-utc', '-now', now, '-speed', speed], { name: 'showcase' })
  still = await start('2026-12-24T20:10:30Z', '0.01')
  browser = await launch('http://127.0.0.1:')
  page = browser.page
  page.setDefaultTimeout(15000)
  const isStream = (r) => new URL(r.url()).pathname === '/launch/stream'
  page.on('request', (r) => isStream(r) && streams.add(r))
  page.on('requestfinished', (r) => streams.delete(r))
  page.on('requestfailed', (r) => streams.delete(r))
  live = await start('2026-12-24T20:03:35Z', '1')
})

beforeEach(async () => {
  await page.goto('about:blank')
  streams.clear()
  browser.errors.length = 0
})

after(async () => {
  await browser?.close()
  await live?.stop()
  await still?.stop()
  await cleanup()
})

const path = () => page.evaluate(() => location.pathname + location.search)
const atPath = (re) => waitFor(page, (src) => new RegExp(src).test(location.pathname + location.search), re.source, { what: `the address ${re}` })
const text = (sel) => page.locator(sel).first().innerText()
const waitText = (sel, re) => waitFor(page, ([s, src]) => new RegExp(src).test(document.querySelector(s)?.textContent), [sel, re.source], { what: `${re} in ${sel}` })
const attr = (sel, name) => page.evaluate(([s, n]) => document.querySelector(s)?.getAttribute(n), [sel, name])
const clean = () => assert.deepEqual(browser.errors.map((e) => e.message), [], 'page or console errors')
const flightCharts = ['altitude', 'speed', 'gap', 'load', 'air']

// connected waits for the stream of the page, and until it is the only one.
async function connected() {
  await waitFor(page, () => document.querySelector('.flight')?.getAttribute('hx-sse:connect'), null, { what: 'the live part' })
  for (let i = 0; i < 100 && streams.size !== 1; i++) await new Promise((r) => setTimeout(r, 50))
  assert.equal(streams.size, 1, `open streams: ${[...streams].map((r) => r.url())}`)
  const [open] = streams
  assert.equal(new URL(open.url()).pathname + new URL(open.url()).search, await attr('.flight', 'hx-sse:connect'))
}

// at returns the client position of a point of the chart's plot, as shares
// of its width and height from the top left.
async function at(id, x, y = 0.5) {
  await page.locator('#' + id).scrollIntoViewIfNeeded()
  return page.evaluate(([id, x, y]) => {
    const svg = document.getElementById(id)
    const [x0, y0, x1, y1] = svg.getAttribute('data-hp-plot').split(' ').map(Number)
    const p = new DOMPoint(x0 + (x1 - x0) * x, y0 + (y1 - y0) * y).matrixTransform(svg.getScreenCTM())
    return [p.x, p.y]
  }, [id, x, y])
}

async function drag(id, from, to) {
  await page.mouse.move(...(await at(id, from)))
  await page.mouse.down()
  await page.mouse.move(...(await at(id, (from + to) / 2)), { steps: 3 })
  await page.mouse.move(...(await at(id, to)), { steps: 3 })
  await page.mouse.up()
}

test('launch night: one stream moves everything and announces events', async () => {
  await page.goto(live.url + '/launch')
  await connected()
  assert.match(await text('.simulated'), /^Simulated flight$/)
  const shown = () => page.evaluate(() => {
    const rows = (id) => JSON.parse(document.querySelector(`#${id} metadata.hp-tips`).textContent).rows
    return {
      clock: document.querySelector('.count').textContent,
      charts: ['altitude', 'speed', 'gap', 'load', 'air'].map((id) => JSON.stringify(rows(id))),
      gauge: document.querySelector('#gauge').textContent,
      propellant: document.querySelector('#propellant').textContent,
    }
  })
  await page.evaluate(() => { document.querySelector('#altitude').mark = document.querySelector('#gauge').mark = 'kept' })
  const first = await shown()
  await waitFor(page, (clock) => document.querySelector('.count').textContent > clock, first.clock, { what: 'the clock to move' })
  await page.waitForTimeout(2500)
  const later = await shown()
  first.charts.forEach((rows, i) => assert.notEqual(later.charts[i], rows, `${flightCharts[i]} moved`))
  assert.notEqual(later.gauge, first.gauge, 'the gauge moved')
  assert.notEqual(later.propellant, first.propellant, 'the tanks moved')
  assert.equal(await page.evaluate(() => document.querySelector('#altitude').mark + document.querySelector('#gauge').mark), 'keptkept', 'the frames were morphed in')

  await waitText('.now', /Booster engines off/)
  await waitText('#status', /^T\+02:51: Booster engines off\.$/)
  await waitText('#story-name', /Booster engines off/)
  assert.equal(await page.locator('#altitude .events .hp-dot').count(), 7, 'a dot for each event so far')
  await connected()
  clean()
})

test('launch night: a drag zooms every chart, and Back to live returns', async () => {
  await page.goto(live.url + '/launch')
  await connected()
  const whole = await attr('#speed', 'data-hp-x')
  await drag('speed', 0.45, 0.7)
  await atPath(/^\/launch\?from=\d+&to=\d+$/)
  const zoomed = await path()
  await waitText('#status', /^Showing T\+/)
  await connected()
  const x = await attr('#altitude', 'data-hp-x')
  assert.notEqual(x, whole)
  for (const id of flightCharts) assert.equal(await attr('#' + id, 'data-hp-x'), x, `${id} is on the same stretch`)
  const clock = await text('.count')
  await waitFor(page, (c) => document.querySelector('.count').textContent > c, clock, { what: 'the clock to run on while zoomed' })
  assert.equal(await attr('#altitude', 'data-hp-x'), x, 'the zoom holds')

  await page.click('#zoom-out')
  await atPath(/^\/launch$/)
  await waitText('#status', /live/)
  await waitFor(page, () => document.activeElement.id === 'zoom-in', null, { what: 'the focus on the zoom button, as Back to live is gone' })
  await connected()
  assert.equal(await page.locator('#zoom-out').count(), 0)

  await page.goBack()
  await atPath(/\?from=/)
  assert.equal(await path(), zoomed)
  await waitFor(page, (x) => document.querySelector('#air')?.getAttribute('data-hp-x') === x, x, { what: 'the zoomed charts' })
  await connected()
  await page.goForward()
  await atPath(/^\/launch$/)
  await waitFor(page, () => !document.querySelector('#zoom-out'), null, { what: 'the live window' })
  await connected()

  await page.goto(live.url + zoomed)
  await connected()
  assert.equal(await attr('#load', 'data-hp-x'), x, 'the address shows the zoom')
  clean()
})

test('launch night: zoom with the form and with the keyboard', async () => {
  await page.goto(still.url + '/launch')
  await connected()
  await page.fill('#from', 'T+01:30')
  await page.fill('#to', '4:00')
  await page.press('#to', 'Enter')
  await atPath(/^\/launch\?from=90&to=240$/)
  await connected()
  assert.equal(await page.inputValue('#from'), 'T+01:30')
  assert.equal(await page.inputValue('#to'), 'T+04:00')
  assert.equal(await page.evaluate(() => document.activeElement.id), 'to', 'the focus stays in the form')

  // Shift and the arrow keys mark a stretch, and Enter zooms to it.
  await page.focus('#altitude')
  for (let i = 0; i < 30; i++) await page.keyboard.press('ArrowRight')
  await page.keyboard.down('Shift')
  for (let i = 0; i < 20; i++) await page.keyboard.press('ArrowRight')
  await page.keyboard.up('Shift')
  await page.keyboard.press('Enter')
  await waitFor(page, () => /from=/.test(location.search) && !/from=90&to=240/.test(location.search), null, { what: 'a zoom from the keyboard' })
  await connected()
  assert.equal(await page.evaluate(() => document.activeElement.id), 'altitude', 'the focus stays on the chart')
  clean()
})

test('launch night: read an event from its dot and from the log', async () => {
  await page.goto(still.url + '/launch')
  await connected()
  const [x, y] = await page.evaluate(() => {
    const dots = [...document.querySelectorAll('#altitude .events .hp-dot')]
    const c = dots[4].getBoundingClientRect() // power, engines, liftoff, mach, max Q
    return [c.x + c.width / 2, c.y + c.height / 2]
  })
  await page.mouse.click(x, y)
  await atPath(/^\/launch\?event=maxq$/)
  await waitText('#story-name', /^Max Q$/)
  await waitText('#status', /^Reading about Max Q\.$/)
  await connected()
  assert.equal(await attr('#read-maxq', 'aria-current'), 'true')

  // From the log, with the keyboard, zoomed in: the zoom stays.
  await page.fill('#from', '60')
  await page.fill('#to', '300')
  await page.click('#zoom-in')
  await atPath(/event=maxq&from=60&to=300/)
  await page.focus('#read-engine-out')
  await page.keyboard.press('Enter')
  await atPath(/event=engine-out&from=60&to=300/)
  await waitText('#story-name', /Engine 5/)
  assert.equal(await page.evaluate(() => document.activeElement.id), 'read-engine-out')
  await connected()

  await page.click('#follow')
  await atPath(/^\/launch\?from=60&to=300$/)
  await waitText('#story-name', /In orbit/)
  await waitFor(page, () => document.activeElement.id === 'story-name', null, { what: 'the focus on the story, as the link is gone' })
  await page.goBack()
  await waitText('#story-name', /Engine 5/)
  await connected()
  clean()
})

// shows checks that the page and all its controls agree on a view.
async function shows({ title, date, place, lat, with: compared }) {
  if (title) await waitText('.title h2', title)
  if (date) {
    await waitFor(page, (d) => document.querySelector('#date')?.value === d, date, { what: `the date ${date}` })
    assert.equal(await page.inputValue('#year-number'), String(Number(date.slice(0, 4))))
    assert.match(await path(), new RegExp('date=' + date))
    const day = new Date(date + 'T00:00:00Z').toLocaleDateString('en-GB', { day: 'numeric', month: 'long', timeZone: 'UTC' })
    assert.ok((await text('#day-name')).includes(day), 'the heading of the day')
    assert.ok((await page.locator('#year .hp-rule-label').textContent()) === day, 'the mark in the year chart')
    const marked = await page.evaluate(() => {
      const n = [...document.querySelector('.calendar').classList].find((c) => /^m\d+$/.test(c)).slice(1)
      return document.querySelector(`#moon .hp-cell[data-hp-i="${n}"]`).textContent
    })
    const [d, month] = day.split(' ')
    assert.ok(marked.includes(month.slice(0, 3)) && marked.includes(d), `the marked cell is ${marked}`)
  }
  if (place !== undefined) assert.equal(await page.inputValue('#place'), place)
  if (lat) assert.equal(await page.inputValue('#lat'), lat)
  if (compared) assert.deepEqual([await page.inputValue('#with-0'), await page.inputValue('#with-1')], compared)
}

test('a year of light: every choice changes the page, the address and the controls', async () => {
  await page.goto(still.url + '/light')
  await shows({ title: /^Reykjavik, 2026$/, place: 'reykjavik', lat: '64', with: ['lisbon', 'nairobi'] })
  assert.equal(await path(), '/light', 'a page load leaves the address alone')

  await page.focus('#place')
  await page.selectOption('#place', 'sydney')
  await atPath(/place=sydney/)
  await shows({ title: /^Sydney, 2026$/, date: '2026-12-24', place: 'sydney', lat: '-34', with: ['lisbon', 'nairobi'] })
  await waitText('#status', /^Sydney, 24 December 2026\. The sun rises at/)
  assert.equal(await page.evaluate(() => document.activeElement.id), 'place', 'the focus stays')

  await page.fill('#date', '2024-02-29')
  await shows({ title: /^Sydney, 2024$/, date: '2024-02-29' })
  await page.fill('#year-number', '2027')
  await page.press('#year-number', 'Enter')
  await shows({ title: /^Sydney, 2027$/, date: '2027-02-28' })

  await page.selectOption('#with-0', 'tromso')
  await atPath(/with=tromso&with=nairobi/)
  await waitFor(page, () => document.querySelectorAll('#daylight .hp-series').length === 3 && /Tromsø/.test(document.querySelector('#daylight').textContent), null, { what: 'Tromsø on the radar' })
  await page.selectOption('#with-1', '')
  await waitFor(page, () => document.querySelectorAll('#daylight .hp-series').length === 2, null, { what: 'two places on the radar' })
  await shows({ with: ['tromso', ''] })

  // A date typed digit by digit: no answer comes between, and it is one step.
  const steps = await page.evaluate(() => history.length)
  await page.locator('#date').click({ position: { x: 12, y: 18 } })
  await page.keyboard.type('06212031', { delay: 120 })
  await atPath(/date=2031-06-21/)
  await shows({ date: '2031-06-21' })
  assert.equal(await page.evaluate(() => history.length), steps + 1, 'one step of history')
  assert.equal(await page.evaluate(() => document.activeElement.id), 'date', 'the focus stays in the date')
  await page.fill('#date', '2027-02-28')
  await shows({ title: /^Sydney, 2027$/, date: '2027-02-28' })

  // A click in the year chart, and one in the moon calendar.
  await page.mouse.click(...(await at('year', 0.5)))
  await waitFor(page, () => /^2027-0[67]/.test(document.querySelector('#date').value), null, { what: 'a date in the middle of the year' })
  await shows({ date: await page.inputValue('#date') })
  await page.locator('#moon .hp-cell[data-hp-i="101"]').click() // the fourth row: 9 April
  await shows({ date: '2027-04-09' })

  await page.click('text=June solstice')
  await shows({ date: '2027-06-22', title: /Sydney/ }) // 00:11 there, still the 21st in Greenwich
  await page.selectOption('#place', '')
  await shows({ title: /^33\.9° S, 2027$/, place: '', lat: '-34' })
  assert.match(await text('.year .note'), /sun time/)
  clean()
})

test('a year of light: the slider redraws on its way and is one step of history', async () => {
  await page.goto(still.url + '/light?place=quito&date=2027-06-21')
  await shows({ title: /^Quito/ })
  await page.waitForLoadState('networkidle')
  const steps = await page.evaluate(() => history.length)
  const asked = []
  const listen = (r) => new URL(r.url()).searchParams.has('preview') && asked.push(r.url())
  page.on('request', listen)
  const box = await page.locator('#lat').boundingBox()
  const x = (lat) => box.x + 8 + ((lat + 90) / 180) * (box.width - 16)
  const y = box.y + box.height / 2
  await page.mouse.move(x(0), y)
  await page.mouse.down()
  for (const lat of [20, 40, 60, 75]) {
    await page.mouse.move(x(lat), y, { steps: 3 })
    await page.waitForTimeout(250)
  }
  await waitText('.title h2', /^7\d\.\d° N/)
  assert.ok(asked.length > 0, 'the page followed the slider')
  assert.match(await path(), /place=quito/, 'no address before the slider is let go')
  assert.equal(await page.inputValue('#place'), '', 'the list says it is no city')
  await page.mouse.up()
  await atPath(/lat=7\d/)
  await waitText('.today .lead', /does not set/)
  assert.equal(await page.evaluate(() => history.length), steps + 1)
  page.off('request', listen)

  await page.focus('#lat')
  await page.keyboard.press('Home')
  await atPath(/lat=-90/)
  await waitText('.today .lead', /does not rise/)
  clean()
})

test('a year of light: Back and Forward', async () => {
  await page.goto(still.url + '/light?place=lisbon&date=2027-03-20')
  await shows({ title: /^Lisbon/, date: '2027-03-20', with: ['', ''] })
  await page.selectOption('#place', 'longyearbyen')
  await shows({ title: /^Longyearbyen/, place: 'longyearbyen', lat: '78' })
  await page.click('text=December solstice')
  await shows({ date: '2027-12-22' })
  await waitText('.today .lead', /does not rise/)
  await page.goBack()
  await shows({ title: /^Longyearbyen/, date: '2027-03-20', place: 'longyearbyen', lat: '78' })
  await page.goBack()
  await shows({ title: /^Lisbon/, date: '2027-03-20', place: 'lisbon', lat: '38.5' })
  await page.goForward()
  await page.goForward()
  await shows({ title: /^Longyearbyen/, date: '2027-12-22', place: 'longyearbyen' })
  await page.selectOption('#place', 'mcmurdo') // the page still works
  await shows({ title: /^McMurdo/, date: '2027-12-22', place: 'mcmurdo' })

  await page.click('text=Night edition')
  await atPath(/edition=night/)
  assert.equal(await page.evaluate(() => document.documentElement.dataset.theme), 'dark')
  await page.click('text=Day after')
  await atPath(/date=2027-12-23&edition=night/)
  clean()
})

test('both pages fit 360, 768 and 1280 pixels, and their text has contrast', async () => {
  for (const at of ['/', '/launch', '/launch?event=lowest&from=60&to=300', '/light?place=tromso&date=2027-12-21&with=quito', '/light?place=tromso&date=2027-12-21&edition=night']) {
    await page.goto(still.url + at)
    for (const width of [1280, 768, 360]) {
      await page.setViewportSize({ width, height: 900 })
      await page.waitForTimeout(100)
      // The charts are drawn at the width they have on the page.
      if (at !== '/') {
        await waitFor(page, () => [...document.querySelectorAll('svg.hp')].every((s) => Math.abs(s.getBoundingClientRect().width - s.viewBox.baseVal.width) < 1.5), null, { what: `charts at their size (${at}, ${width})` })
      }
      const wide = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)
      assert.ok(wide <= 0, `${at} at ${width} scrolls sideways by ${wide}`)
      const poor = await page.evaluate(poorContrast)
      assert.deepEqual(poor, [], `${at} at ${width}: contrast`)
    }
    if (at.startsWith('/launch')) await connected() // a new width closes the old stream
  }
  await page.setViewportSize({ width: 1280, height: 900 })
})

test('launch night: a chart drawn for a new width is never shown at the old one', async () => {
  // htmx gives a new element the width of the old one with its id until the
  // swap settles, which would stretch the chart for a frame.
  await page.addInitScript(() => {
    window.__widths = []
    new MutationObserver((list) => {
      for (const m of list) if (m.target.matches('svg.hp')) window.__widths.push(`${m.target.id}: ${m.oldValue}`)
    }).observe(document, { subtree: true, attributeFilter: ['width'], attributeOldValue: true })
  })
  await page.setViewportSize({ width: 768, height: 900 }) // the first page is drawn for a desktop
  await page.goto(still.url + '/launch')
  await connected()
  const drawn = (width) => waitFor(page, (w) => document.querySelector('#speed').getAttribute('width') === w, width, { what: `charts ${width} wide` })
  await drawn('720')
  await page.setViewportSize({ width: 1280, height: 900 })
  await drawn('795')
  await page.waitForTimeout(100)
  assert.deepEqual(await page.evaluate(() => window.__widths), [])
  clean()
})

test('in forced colors the lines and the marked date take the system\'s colors', async () => {
  try {
    for (const colorScheme of ['light', 'dark']) {
      await page.emulateMedia({ forcedColors: 'active', colorScheme })
      await page.goto(still.url + '/launch')
      const color = (sel, name) => page.evaluate(([sel, name]) => {
        const probe = document.body.appendChild(document.createElement('i'))
        const of = (c) => (probe.style.setProperty('color', c), getComputedStyle(probe).color)
        const all = [of('CanvasText'), of('LinkText')]
        probe.remove()
        return [getComputedStyle(document.querySelector(sel))[name], ...all]
      }, [sel, name])
      for (const sel of ['#altitude .flown .hp-line', '#speed .hp-s1 .hp-line', '#gap .hp-line', '#load .hp-line', '#air .hp-line']) {
        const [got, text] = await color(sel, 'stroke')
        assert.equal(got, text, `${sel} (${colorScheme})`)
      }
      const [plan, , link] = await color('#altitude .plan .hp-line', 'stroke')
      assert.equal(plan, link, `the plan (${colorScheme})`)
      await page.goto(still.url + '/light')
      const [mark, text] = await color('#year .hp-rule-label', 'fill')
      assert.equal(mark, text, `the marked date (${colorScheme})`)
    }
  } finally {
    await page.emulateMedia({ forcedColors: 'none', colorScheme: 'light' })
  }
  clean()
})

// poorContrast runs in the page: the visible text outside the charts, and
// the axis text in them, with less than 4.5:1 against what is behind it.
function poorContrast() {
  const rgb = (s) => (s.match(/[\d.]+/g) ?? [0, 0, 0, 0]).map(Number)
  const lum = (c) => c.slice(0, 3).map((v) => ((v /= 255) <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)).reduce((l, v, i) => l + v * [0.2126, 0.7152, 0.0722][i], 0)
  const over = (a, b) => a.slice(0, 3).map((v, i) => v * (a[3] ?? 1) + b[i] * (1 - (a[3] ?? 1)))
  const poor = []
  for (const el of document.querySelectorAll('body *')) {
    const chart = el.closest('svg')
    if (chart ? !el.matches('text.hp-tick, text.hp-legend') : ![...el.childNodes].some((n) => n.nodeType === 3 && n.data.trim())) continue
    if (!el.getClientRects().length || el.closest('.sr-only, option, script, noscript')) continue
    const css = getComputedStyle(el)
    let back = [255, 255, 255]
    for (let p = el; p; p = p.parentElement) {
      const c = rgb(getComputedStyle(p).backgroundColor)
      if (c.length < 4 || c[3] === 1) { back = c; break }
    }
    const ink = over([...rgb(chart ? css.fill : css.color).slice(0, 3), chart ? Number(css.fillOpacity) : 1], back)
    const [a, b] = [lum(ink), lum(back)]
    const ratio = (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05)
    if (ratio < 4.5) poor.push(`${el.tagName}.${el.getAttribute('class')} "${el.textContent.trim().slice(0, 30)}" ${ratio.toFixed(2)}`)
  }
  return poor
}

test('without JavaScript the pages show everything and the forms work', async () => {
  const cdp = await browser.context.newCDPSession(page)
  await cdp.send('Emulation.setScriptExecutionDisabled', { value: true })
  try {
    await page.goto(still.url + '/launch')
    assert.match(await text('.count'), /^T\+09:3\d$/)
    assert.match(await text('.noscript'), /as it was when the page loaded/)
    assert.equal(await page.locator('svg.hp').count(), 7)
    await page.fill('#from', '1:00')
    await page.fill('#to', '3:00')
    await page.click('#zoom-in')
    await page.waitForURL(/\/launch\?from=1%3A00&to=3%3A00$/)
    assert.equal(await page.inputValue('#to'), 'T+03:00')
    await page.click('#read-maxq')
    await page.waitForURL(/event=maxq&from=60&to=180/)
    assert.equal(await text('#story-name'), 'Max Q')
    await page.click('#zoom-out')
    await page.waitForURL(/\/launch\?event=maxq$/)

    await page.goto(still.url + '/light')
    await page.selectOption('#place', 'tromso')
    await page.fill('#date', '2027-12-21')
    await page.click('#choices button')
    await page.waitForURL(/\/light\?date=2027-12-21&place=tromso&with=lisbon&with=nairobi$/)
    assert.equal(await text('.title h2'), 'Tromsø, 2027')
    assert.match(await text('.today .lead'), /^The sun does not rise/)
    await page.fill('#year-number', '2030')
    await page.click('#choices button')
    await page.waitForURL(/date=2030-12-21/)
    await page.click('text=June solstice')
    await page.waitForURL(/date=2030-06-21/)
    assert.match(await text('.today .lead'), /^The sun does not set/)
    await page.goBack()
    await page.waitForURL(/date=2030-12-21/)
    assert.equal(await page.locator('svg.hp').count(), 4)
  } finally {
    await cdp.send('Emulation.setScriptExecutionDisabled', { value: false })
    await cdp.detach()
  }
  clean()
})
