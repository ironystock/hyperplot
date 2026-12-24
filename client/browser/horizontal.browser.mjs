// Horizontal charts and funnels (spec/spec.md §3.5.1, row bands) as the
// reference server draws them, in a real browser: the variants example's
// /horizontal and /funnel pages on a phone-sized screen. It checks what
// only a browser knows: whether long category names, for which the server
// makes room by Helvetica's widths, stay inside the chart when drawn;
// whether a swipe down a chart that fills the screen scrolls the page; and
// what lies under a finger or a pointer on a bar, beside it, and on the
// labels.
//
// Run with `npm run test:browser` (see harness.mjs).
import { after, before, test } from 'node:test'
import assert from 'node:assert/strict'
import { buildGo, cleanup, launch, shot, startServer, waitFor } from './harness.mjs'

after(cleanup)

const PHONE = { width: 360, height: 420 }

let server
let browser
let page

before(async () => {
  const built = buildGo(['./examples/variants'])
  server = await startServer(built.bin('./examples/variants'), ['-addr', '127.0.0.1:0', '-now', '2026-03-03T14:20:30Z', '-utc'], { name: 'variants' })
  browser = await launch(server.url)
  page = browser.page
  await page.setViewportSize(PHONE)
  await page.addInitScript(() => {
    window.sel = []
    document.addEventListener('htmx:plot:select', (e) => window.sel.push([e.detail.chart, e.detail.x, e.detail.series]))
  })
})

const settle = () => page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))))
const noErrors = () => assert.deepEqual(browser.errors.splice(0).map((e) => e.message), [], 'page errors')

async function open(path) {
  await page.mouse.move(0, 0)
  await page.goto(server.url + path)
  await waitFor(page, () => window.hyperplot?._ && window.htmx, null, { what: 'the extension' })
}
/** show scrolls chart id so that its top is at the top of the screen, below the page's sticky parts. */
async function show(id) {
  await page.evaluate((id) => scrollTo(0, document.getElementById(id).getBoundingClientRect().top + scrollY - 40), id)
  await settle()
}
/** heading is the tooltip's heading, or '' when it is hidden. */
const heading = () =>
  page.evaluate(() => {
    const tip = document.querySelector('.hp-tip')
    return tip?.style.display === '' ? tip.querySelector('.hp-tip-t').textContent : ''
  })
/** middle returns the client position of the middle of the elements' box that sel matches. */
const middle = (sel) =>
  page.evaluate((sel) => {
    const r = document.querySelector(sel).getBoundingClientRect()
    return [r.x + r.width / 2, r.y + r.height / 2]
  }, sel)
/** rowPoint returns a client position in row i of chart id: at the fraction fx of its band's width, in its middle. */
const rowPoint = (id, i, fx) =>
  page.evaluate(
    ([id, i, fx]) => {
      const r = document.querySelector(`#${id} .hp-hit[data-hp-i="${i}"]`).getBoundingClientRect()
      return [r.x + r.width * fx, r.y + r.height / 2]
    },
    [id, i, fx],
  )

// heard starts listening for the page's next event of a type, and returns a
// function that waits until the page has handled it and drawn a frame since.
async function heard(type) {
  await page.evaluate((type) => {
    window.heard = false
    addEventListener(type, () => requestAnimationFrame(() => requestAnimationFrame(() => (window.heard = true))), { once: true })
  }, type)
  return () => waitFor(page, () => window.heard, null, { what: `the page to handle a ${type}` })
}

// touch presses the client points in turn with one finger and lifts it,
// and returns the tooltip's heading after each. It reads the first when the
// page has handled the press, and a tap (one point) ends when the page has
// handled its click; a move may bring no event, as the page may scroll
// instead, so it waits wait ms.
async function touch(points, wait = 40) {
  const cdp = await page.context().newCDPSession(page)
  const seen = []
  try {
    await cdp.send('Emulation.setTouchEmulationEnabled', { enabled: true, maxTouchPoints: 1 })
    const pressed = await heard('pointerdown')
    for (const [i, [x, y]] of points.entries()) {
      await cdp.send('Input.dispatchTouchEvent', { type: i ? 'touchMove' : 'touchStart', touchPoints: [{ x, y }] })
      await (i ? page.waitForTimeout(wait) : pressed())
      seen.push(await heading())
    }
    const clicked = points.length === 1 && (await heard('click'))
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
    await (clicked ? clicked() : page.waitForTimeout(wait))
  } finally {
    await cdp.send('Emulation.setTouchEmulationEnabled', { enabled: false }).catch(() => {})
    await cdp.detach()
  }
  return seen
}

// ---- Long names at phone width. ----

// texts measures the text of every chart: how far it reaches past the
// chart's sides and its top or bottom, a row label past the plot's left edge, and the overlap of
// two row labels, all in chart units.
const texts = () =>
  page.evaluate(() => {
    const out = []
    for (const svg of document.querySelectorAll('svg.hp')) {
      const [, , w, h] = svg.getAttribute('viewBox').split(' ').map(Number)
      const plot = Number(svg.getAttribute('data-hp-plot').split(' ')[0])
      const labels = [...svg.querySelectorAll('.hp-axis-y .hp-tick')]
      let below = -Infinity
      for (const t of svg.querySelectorAll('text')) {
        const b = t.getBBox()
        out.push({ id: svg.id, text: t.textContent, side: Math.max(-b.x, b.x + b.width - w), end: Math.max(-b.y, b.y + b.height - h) })
        if (labels.includes(t)) {
          Object.assign(out.at(-1), { row: true, inPlot: b.x + b.width - plot, overlap: below - b.y })
          below = b.y + b.height
        }
      }
    }
    return out
  })

for (const width of [360, 320]) {
  test(`long names stay inside the chart, off the plot and off each other, at ${width} px`, async (t) => {
    await page.setViewportSize({ ...PHONE, width })
    try {
      for (const [path, id] of [['/horizontal', 'horizontal-autosize'], ['/funnel', 'funnel-autosize']]) {
        await open(path)
        // The sized cards are drawn at the box's own width, so their text
        // is at its full size there.
        const drawn = await waitFor(
          page,
          (id) => {
            const svg = document.getElementById(id)
            return Math.abs(svg.viewBox.baseVal.width - svg.getBoundingClientRect().width) < 1 && svg.viewBox.baseVal.width
          },
          id,
          { what: `${id} drawn at its box's width` },
        ).then(() => page.evaluate((id) => document.getElementById(id).viewBox.baseVal.width, id))
        assert.ok(drawn < width, `${id} is ${drawn} wide`)
        const worst = (e) => Math.max(...e.map((e) => e.side)).toFixed(2)
        t.diagnostic(`${path}: worst reach past a side in this system's own font ${worst(await texts())}`)
        // Checked in the font the server measures by, since the system's
        // differs from machine to machine.
        await page.evaluate(() => {
          const sheet = new CSSStyleSheet()
          sheet.replaceSync('.hp{font-family:Arial,"Liberation Sans",Helvetica,sans-serif}')
          document.adoptedStyleSheets = [sheet]
        })
        const all = await texts()
        const rows = all.filter((e) => e.row)
        assert.ok(rows.length > 20 && rows.some((e) => e.id === id), `${rows.length} row labels`)
        t.diagnostic(`${path}: worst reach past a side ${worst(all)}, past the top or bottom ${Math.max(...all.map((e) => e.end)).toFixed(2)}, into the plot ${Math.max(...rows.map((e) => e.inPlot)).toFixed(2)}, over the row above ${Math.max(...rows.map((e) => e.overlap)).toFixed(2)}`)
        assert.deepEqual(all.filter((e) => e.side > 0.5), [], `${path}: text past the chart's side`)
        // A box's height includes the font's ascent and descent, a little
        // more than the ink.
        assert.deepEqual(all.filter((e) => e.end > 2), [], `${path}: text past the chart's top or bottom`)
        assert.deepEqual(rows.filter((e) => e.inPlot > 0), [], `${path}: a name in the plot`)
        assert.deepEqual(rows.filter((e) => e.overlap > 3), [], `${path}: names over each other`)
        await shot(page.locator('#' + id), `${id}-${width}`)
      }
      noErrors()
    } finally {
      await page.setViewportSize(PHONE)
    }
  })
}

// ---- Touch. ----

test('touch: a swipe over a chart taller than the screen scrolls the page both ways, and selects nothing', async () => {
  await open('/horizontal')
  // A screen the chart fills from edge to edge, so that a reader could not
  // get past a chart that kept the touch.
  const tall = await page.evaluate(() => document.getElementById('horizontal-select').getBoundingClientRect().height)
  const height = Math.floor(tall) - 20
  await page.setViewportSize({ ...PHONE, height })
  try {
    await page.evaluate(() => scrollTo(0, document.getElementById('horizontal-select').getBoundingClientRect().top + scrollY + 10))
    await settle()
    for (const up of [true, false]) {
      const from = await page.evaluate(() => scrollY)
      // The finger goes down on a bar.
      const [x, y] = await rowPoint('horizontal-select', up ? 3 : 0, 0.2)
      const pts = []
      for (let k = 0; k <= 10; k++) pts.push([x, y + ((up ? -0.7 : 0.7) * height * k) / 10])
      const seen = await touch(pts)
      assert.equal(seen[0], up ? 'Careers' : 'Pricing', 'the row under the finger')
      await waitFor(page, ([from, up]) => (up ? scrollY > from + 40 : scrollY < from - 40), [from, up], { what: 'the page to scroll' })
      assert.equal(await heading(), '', 'no tooltip left behind')
      await page.waitForTimeout(400) // a fling, if any, ends
      await page.evaluate(() => scrollTo(0, document.getElementById('horizontal-select').getBoundingClientRect().top + scrollY + 10))
      await settle()
    }
    assert.deepEqual(await page.evaluate(() => window.sel), [])
    noErrors()
  } finally {
    await page.setViewportSize(PHONE)
  }
})

test('touch: a tap anywhere in a row reads it, and a second one selects it', async () => {
  for (const [path, id, i, row, series] of [
    ['/horizontal', 'horizontal-select', 1, 'Documentation', ''],
    ['/funnel', 'funnel-select', 3, 'Welcome', ''],
  ]) {
    await open(path)
    await show(id)
    const p = await rowPoint(id, i, 0.97) // beside the bars
    assert.deepEqual(await touch([p]), [row])
    assert.deepEqual(await page.evaluate(() => window.sel), [])
    await touch([p])
    assert.deepEqual(await page.evaluate(() => window.sel), [[id, row, series]])
  }
  noErrors()
})

test('touch: every row of the automatic height is at least 24 px, a finger’s least target', async () => {
  for (const path of ['/horizontal', '/funnel']) {
    await open(path)
    const rows = await page.evaluate(() =>
      [...document.querySelectorAll('svg.hp .hp-hit')].map((e) => ({ id: e.id, h: e.getBBox().height })),
    )
    assert.ok(rows.length > 20)
    assert.deepEqual(rows.filter((r) => r.h < 24), [])
  }
  noErrors()
})

// ---- The keyboard. ----

test('keys step down the rows of a chart taller than the screen, each scrolled into view with its outline and tooltip', async () => {
  await open('/horizontal')
  // Room for about two rows; and a sticky header's inset at the top.
  await page.setViewportSize({ width: 700, height: 180 })
  try {
    await page.evaluate(() => (document.documentElement.style.scrollPaddingTop = '30px'))
    const top = await page.evaluate(() => document.getElementById('horizontal-select').getBoundingClientRect().top + scrollY - 40)
    await page.evaluate((top) => scrollTo(0, top), top)
    await page.evaluate(() => document.getElementById('horizontal-select').focus({ preventScroll: true }))
    const read = async (key) => {
      await page.keyboard.press(key)
      // The tooltip is placed again a frame after the scroll.
      await settle()
      await settle()
      const { y0, y1, vh, live } = await page.evaluate(() => {
        const r = document.querySelector('#horizontal-select path.hp-focus[visibility="visible"]').getBoundingClientRect()
        return { y0: r.top, y1: r.bottom, vh: innerHeight, live: document.querySelector('.hp-live').textContent }
      })
      assert.ok(y0 >= 29 && y1 <= vh + 1, `after ${key} the row's outline is at ${y0} to ${y1} of ${vh}`)
      assert.equal(live.split(':')[0], await heading(), 'the row announced is the one shown')
      return heading()
    }
    const down = ['Pricing', 'Documentation', 'Blog & changelog', 'Careers']
    for (const row of down) assert.equal(await read('ArrowDown'), row)
    for (const row of down.slice(0, -1).reverse()) assert.equal(await read('ArrowUp'), row)
    assert.equal(await read('End'), 'Careers')
    // A row in view already moves nothing.
    const at = await page.evaluate(() => scrollY)
    assert.equal(await read('End'), 'Careers')
    assert.equal(await page.evaluate(() => scrollY), at)
    // Past the last row the page scrolls on.
    await page.keyboard.press('ArrowDown')
    await waitFor(page, (at) => scrollY > at, at, { what: 'the page to scroll' })
    await page.keyboard.press('Enter')
    assert.deepEqual(await page.evaluate(() => window.sel), [['horizontal-select', 'Careers', '']])
    noErrors()
  } finally {
    await page.setViewportSize(PHONE)
  }
})

// ---- The pointer. ----

test('the pointer reads the row from a bar and from beside it, and a click names the bar’s series', async () => {
  await open('/horizontal')
  await show('horizontal-select')
  const bar = await middle('#horizontal-select .hp-s2 .hp-bar') // Pricing, phone
  await page.mouse.move(...bar)
  await settle()
  assert.equal(await heading(), 'Pricing')
  // Each bar keeps its own native title, over its row's.
  const title = await page.evaluate(([x, y]) => document.elementFromPoint(x, y).querySelector('title').textContent, bar)
  assert.match(title, /^phone · Pricing: /)
  await page.mouse.click(...bar)
  await page.mouse.click(...(await rowPoint('horizontal-select', 2, 0.98)))
  assert.deepEqual(await page.evaluate(() => window.sel), [
    ['horizontal-select', 'Pricing', 'phone'],
    ['horizontal-select', 'Blog & changelog', ''],
  ])
  noErrors()
})

test('the rows leave no gap: the pointer reads one on every pixel down the plot', async () => {
  await open('/horizontal')
  await show('horizontal-ranked')
  const { x, y0, y1, names } = await page.evaluate(() => {
    const svg = document.getElementById('horizontal-ranked')
    const [l, t, r, b] = svg.getAttribute('data-hp-plot').split(' ').map(Number)
    const m = svg.getScreenCTM()
    const at = (x, y) => new DOMPoint(x, y).matrixTransform(m)
    return {
      x: at((l + r) / 2, 0).x,
      y0: at(0, t).y,
      y1: at(0, b).y,
      names: JSON.parse(svg.querySelector('metadata.hp-tips').textContent).rows.map((r) => r.t),
    }
  })
  const seen = []
  for (let y = Math.ceil(y0) + 1; y < y1 - 1; y++) {
    await page.mouse.move(x, y)
    await settle()
    const h = await heading()
    if (h !== seen.at(-1)) seen.push(h)
  }
  assert.deepEqual(seen, names)
  noErrors()
})
