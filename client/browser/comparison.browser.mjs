// Dumbbells, slope charts and diverging bars (spec/spec.md §3.3
// "Comparisons of categories") as the reference server draws them, in a
// real browser: the dumbbell-band, slope-band and diverging-band fixtures,
// two of the goldens on their side, and the variants example's /dumbbell,
// /slope and /diverging pages on a phone-sized screen. It checks what only
// a browser knows: what lies under the pointer on a dot, on the line between
// two and on a segment; which elements a morph keeps, and that they glide,
// while values change, meet, come and go; the colors under forced colors;
// and whether the names stay inside the chart when drawn.
//
// Run with `npm run test:browser` (see harness.mjs).
import { after, before, test } from 'node:test'
import assert from 'node:assert/strict'
import { buildGo, cleanup, fixture, launch, shot, startServer, startStatic, waitFor } from './harness.mjs'

after(cleanup)

const WIDE = { width: 1280, height: 900 }
const db = fixture('dumbbell-band/chart.svg')
const sl = fixture('slope-band/chart.svg')
const dv = fixture('diverging-band/chart.svg')
const dh = fixture('../../plot/testdata/dumbbell_horizontal.svg')
const vh = fixture('../../plot/testdata/diverging_horizontal.svg')

/** edit replaces each text of doc, which must hold it. */
const edit = (doc, ...pairs) =>
  pairs.reduce((s, [a, b]) => {
    assert.ok(a instanceof RegExp ? a.test(s) : s.includes(a), `the fixture has no ${a}`)
    return s.replace(a, b)
  }, doc)

const DIAMOND = (x, y) => `M${x},${y}H${x}V${y}M${x},${y - 6}L${x + 6},${y}L${x},${y + 6}L${x - 6},${y}L${x - 3},${y - 3}Z`
// The next frame of dumbbell-band: Ohio's first value is higher, and Iowa's
// second.
const dbNext = edit(db, ['cx="59.5" cy="132.4"', 'cx="59.5" cy="92.4"'], ['M59.5,41.2V132.4', 'M59.5,41.2V92.4'], [/(id="db-d-41293f26-121cd4c9" class="hp-dot" d=")[^"]*/, '$1' + DIAMOND(130.5, 64.8)], ['M130.5,41.2V124.8', 'M130.5,41.2V64.8'])
// One in which Ohio's two values are equal, side by side without a line,
// and Texas has its first.
const dbTie = edit(
  dbNext,
  ['cx="59.5" cy="92.4"', 'cx="53.5" cy="41.2"'],
  [/(id="db-d-41293f26-b92c839a" class="hp-dot" d=")[^"]*/, '$1' + DIAMOND(65.5, 41.2)],
  [/<path id="db-l-b92c839a".*?\/>/, ''],
  [/(<path id="db-l-121cd4c9".*?\/>)/, '$1<path id="db-l-e6f6f93a" class="hp-link" d="M272.5,64V150" fill="none" stroke="currentColor" stroke-width="1"/>'],
  [/(<circle id="db-d-46294705-6b63eded".*?<\/circle>)/, '$1<circle id="db-d-46294705-e6f6f93a" class="hp-dot" cx="272.5" cy="150" r="5" fill="currentColor" stroke="#fff" stroke-width="2"></circle>'],
)
// The next frame of slope-band: Ohio ends lower, so no label has moved.
const slNext = edit(sl, ['L231.2,41.2"', 'L231.2,94"'], ['cx="231.2" cy="41.2"', 'cx="231.2" cy="94"'], [/x="253.2" y="41.2"(.*?)>58% Ohio/, 'x="239.2" y="94"$1>51% Ohio'], ['x="253.2" y="124.8"', 'x="239.2" y="124.8"'], ['x="253.2" y="55.2"', 'x="239.2" y="48.8"'], [/<path class="hp-leader".*?\/>/, ''])
// The next frame of diverging-band: fewer agree on Service, and Prices has a
// value for Agree.
const dvNext = edit(
  dv,
  ['M106.61,103.98V79.18A0,0,0,0,1,106.61,79.18H130.61A0,0,0,0,1,130.61,79.18V103.98Z', 'M106.61,103.98V95A0,0,0,0,1,106.61,95H130.61A0,0,0,0,1,130.61,95V103.98Z'],
  ['M106.61,77.18V64.42A4,4,0,0,1,110.61,60.42H126.61A4,4,0,0,1,130.61,64.42V77.18Z', 'M106.61,93V80.24A4,4,0,0,1,110.61,76.24H126.61A4,4,0,0,1,130.61,80.24V93Z'],
  [/(<path id="dv-b-c6362be3-b643c704".*?<\/path>)/, '$1<path id="dv-b-c6362be3-02d4683b" class="hp-bar" d="M286.2,111V102A0,0,0,0,1,286.2,102H310.2A0,0,0,0,1,310.2,102V111Z" fill="currentColor"></path>'],
)

let server
let variants
let browser
let page
let phone

before(async () => {
  server = await startStatic()
  const file = (path, type, body) =>
    server.handle(path, (req, res) => {
      res.writeHead(200, { 'content-type': type })
      res.end(body)
    })
  file('/c.css', 'text/css; charset=utf-8', '.row{display:flex;flex-wrap:wrap;gap:24px;padding:60px 24px 24px}')
  file('/c.js', 'text/javascript; charset=utf-8', `window.sel = []
document.addEventListener('htmx:plot:select', (e) => window.sel.push([e.detail.chart, e.detail.x, e.detail.series]))`)
  const html = (body) =>
    '<!doctype html><html lang="en"><head><meta charset="utf-8"><title>hx-plot test</title><link rel="stylesheet" href="/plot.css">' +
    `<link rel="stylesheet" href="/c.css"><script src="/htmx.js"></script><script src="/hx-plot.js"></script><script src="/c.js"></script></head><body>${body}</body></html>`
  server.page('/', html(`<div class="row">${db}${sl}${dv}${dh}${vh}</div>`))
  file('/force.js', 'text/javascript; charset=utf-8', 'hyperplot.tween.force = true')
  const forced = (page) => page.replace('<script src="/c.js">', '<script src="/hx-plot-tween.js"></script><script src="/force.js"></script>$&')
  for (const [name, from, to] of [['db', db, dbNext], ['tie', db, dbTie], ['untie', dbTie, db], ['sl', sl, slNext], ['collide', slNext, sl], ['dv', dv, dvNext], ['dv-back', dvNext, dv], ['tween', dv, dvNext]]) {
    const doc = html(`<div class="row"><div id="w" hx-get="/${name}-next" hx-trigger="go" hx-swap="innerMorph">${from}</div></div>`)
    server.page('/' + name, name === 'tween' ? forced(doc) : doc)
    server.frames(`/${name}-next`, [to])
  }
  browser = await launch(server.url)
  page = browser.page
  await page.setViewportSize(WIDE)
  const built = buildGo(['./examples/variants'])
  variants = await startServer(built.bin('./examples/variants'), ['-addr', '127.0.0.1:0', '-now', '2026-03-03T14:20:30Z', '-utc'], { name: 'variants' })
  // A browser of its own: one reaches a single server.
  phone = await launch(variants.url)
})

const settle = () => page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))))
const noErrors = () => assert.deepEqual(browser.errors.splice(0).map((e) => e.message), [], 'page errors')
async function open(path) {
  await page.mouse.move(0, 0)
  await page.goto(server.url + path)
  await waitFor(page, () => window.hyperplot?._ && window.htmx, null, { what: 'the extension' })
}
/** middle returns the client point in the middle of an element, or at another share of its height, scrolled into view. */
const middle = (sel, down = 0.5) =>
  page.evaluate(
    ([sel, down]) => {
      const e = document.querySelector(sel)
      e.scrollIntoView({ block: 'center' })
      const r = e.getBoundingClientRect()
      return [r.x + r.width / 2, r.y + r.height * down]
    },
    [sel, down],
  )
/** tip is the tooltip's lines, or none when it is hidden. */
const tip = () =>
  page.evaluate(() => {
    const tip = document.querySelector('.hp-tip')
    return tip?.style.display === '' ? [...tip.querySelectorAll('.hp-tip-t,.hp-tip-n,.hp-tip-v')].map((e) => e.textContent).filter(Boolean) : []
  })
/** over returns the class of what lies under a client point. */
const over = (p) => page.evaluate(([x, y]) => document.elementFromPoint(x, y).getAttribute('class'), p)

// ---- The pointer, touch and the keyboard. ----

for (const [name, sel, cls, cat, series, has, down] of [
  ['a dot', '#db-d-46294705-b92c839a', 'hp-dot', 'Ohio', '2020', '58%; Change +12%'],
  ["the other series' dot", '#db-d-41293f26-b92c839a', 'hp-dot', 'Ohio', '2025', '46%'],
  ['one of two equal dots', '#db-d-46294705-6b63eded', 'hp-dot', 'Utah', '2020', '50%; Change 0%'],
  ['and the other', '#db-d-41293f26-6b63eded', 'hp-dot', 'Utah', '2025', '50%; Change 0%'],
  ['the line between two dots', '#db-l-b92c839a', /^hp( |$)/, 'Ohio', '', '58%; Change +12%'],
  ['a dot in a row', '#dumbbell-h-d-a7dd3a69-6b63eded', 'hp-dot', 'Utah', 'After', '8 ms; Change −37 ms'],
  ['the line in a row', '#dumbbell-h-l-38cd596e', 'hp-hit', 'Commonwealth of Massachusetts', '', '140 ms; Change −1,060 ms'],
  ['a segment', '#dv-b-c6362be3-b643c704', 'hp-bar', 'Service', 'Agree', '40%'],
  ['the neutral segment', '#dv-b-e9330778-b643c704', 'hp-bar', 'Service', 'Neutral', '15%', 0.25],
  // The 1 px center line is drawn over the bar and has the pointer there.
  ['the center line on the neutral segment', '#dv-b-e9330778-b643c704', 'hp-baseline', 'Service', '', '15%'],
  ['a segment in a row', '#diverging-h-s-f5af6643 .hp-bar', 'hp-bar', 'Quick service', 'Strongly disagree', '40%'],
  ['a dot of a slope', '#sl-s-6b63eded .hp-dot:last-child', 'hp-dot', '2025', 'Utah', '47%'],
]) {
  test(`${name} reads its whole category, and a click names what is under it`, async () => {
    await open('/')
    const p = await middle(sel, down)
    await page.mouse.move(...p)
    await settle()
    if (cls instanceof RegExp) assert.match(await over(p), cls)
    else assert.equal(await over(p), cls)
    const lines = await tip()
    assert.ok(lines.includes(cat) && lines.includes(has), `the tooltip is ${lines.join(' | ')}`)
    await page.mouse.click(...p)
    assert.deepEqual(await page.evaluate(() => window.sel.map(([, x, s]) => [x, s])), [[cat, series]])
    noErrors()
  })
}

test("the neutral level's key in the tooltip has the ink of its bar, and no other level's", async () => {
  await open('/')
  await page.mouse.move(...(await middle('#dv-b-c6362be3-b643c704')))
  await settle()
  const got = await page.evaluate(() => {
    const ink = (e) => getComputedStyle(e).color
    return { keys: [...document.querySelectorAll('.hp-tip .hp-key')].map(ink), bars: [...document.querySelectorAll('#dv .hp-series')].map(ink) }
  })
  assert.equal(new Set(got.bars).size, 5, 'five inks')
  assert.deepEqual(got.keys, got.bars)
  noErrors()
})

test('the keyboard reads every series of a category and the change, and a tap reads a row', async () => {
  await open('/')
  const live = () => page.evaluate(() => document.querySelector('.hp-live').textContent)
  for (const [id, key, want] of [
    ['db', 'ArrowRight', 'Ohio: 2020 46%, 2025 58%; Change +12%'],
    ['db', 'End', 'Texas: 2020 no data, 2025 55%'],
    ['dumbbell-h', 'ArrowDown', 'Commonwealth of Massachusetts: Before 1,200 ms, After 140 ms; Change −1,060 ms'],
    ['sl', 'ArrowRight', '2020: Ohio 46%, Iowa 58%, Utah 52%'],
    ['dv', 'End', 'Prices: Strongly disagree 20%, Disagree 28%, Neutral 0%, Agree no data, Strongly agree 22%'],
  ]) {
    await page.locator('#' + id).focus()
    await page.keyboard.press(key)
    await settle()
    assert.equal(await live(), want)
  }
  await page.keyboard.press('Enter')
  assert.deepEqual(await page.evaluate(() => window.sel), [['dv', 'Prices', '']])
  await page.locator('#dv').evaluate((e) => e.blur())
  const [x, y] = await middle('#dumbbell-h-l-38cd596e')
  const cdp = await page.context().newCDPSession(page)
  try {
    await cdp.send('Emulation.setTouchEmulationEnabled', { enabled: true, maxTouchPoints: 1 })
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x, y }] })
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
    await settle()
    assert.ok((await tip()).includes('140 ms; Change −1,060 ms'))
  } finally {
    await cdp.send('Emulation.setTouchEmulationEnabled', { enabled: false }).catch(() => {})
    await cdp.detach()
  }
  noErrors()
})

// ---- Live updates. ----

/** swapped triggers the swap, samples the box of each selector's first element every frame, as [top, bottom] in the page, and returns them with which of the elements the page still holds. */
const swapped = (sels) =>
  page.evaluate(
    (sels) =>
      new Promise((done) => {
        const els = sels.map((s) => document.querySelector(s))
        const seen = []
        let end = 0
        document.addEventListener('htmx:after:swap', () => (end ||= performance.now() + 700))
        const tick = (now) => {
          seen.push(els.map((e) => (e.isConnected ? [e.getBoundingClientRect().top, e.getBoundingClientRect().bottom] : [0, 0])))
          if (end && now > end) done({ seen, same: sels.map((s, i) => els[i].isConnected && document.querySelector(s) === els[i]) })
          else requestAnimationFrame(tick)
        }
        tick(0) // before the trigger: the swap can be done by the next frame
        htmx.trigger('#w', 'go')
      }),
    sels,
  )
const list = (els) => [...els].map((e) => [...e.attributes].map((a) => `${a.name}=${a.value}`).concat(e.children.length ? '' : e.textContent).join(' '))
/** nodes lists the marks and labels of a chart in the page, and parsed those of one that is not. */
const nodes = (id) => page.evaluate(`(${list})(document.querySelectorAll('#${id} .hp-marks *:not(title), #${id} .hp-labels *'))`)
const parsed = (svg) => page.evaluate(`(${list})(new DOMParser().parseFromString(${JSON.stringify(svg)}, 'text/html').querySelectorAll('.hp-marks *:not(title), .hp-labels *'))`)

/** glides checks that an edge (0 the top, 1 the bottom) of element i stood between its two places, or under reduced motion never. */
function glides(r, i, edge, motion, what) {
  const [a, b] = [r.seen.at(0)[i][edge], r.seen.at(-1)[i][edge]]
  assert.ok(Math.abs(a - b) > 8, `${what} moved from ${a} to ${b}`)
  const between = r.seen.filter((f) => f[i][edge] > Math.min(a, b) + 1 && f[i][edge] < Math.max(a, b) - 1).length
  if (motion === 'reduce') assert.equal(between, 0, `${what} moved under reduced motion`)
  else assert.ok(between > 0, `no frame between the two places of ${what}`)
}

for (const motion of ['no-preference', 'reduce']) {
  test(`dots, links, lines and segments keep their elements and glide to their new places, unless motion is reduced (${motion})`, async () => {
    await page.emulateMedia({ reducedMotion: motion })
    try {
      await open('/db')
      let r = await swapped(['#db-d-46294705-b92c839a', '#db-l-b92c839a', '#db-d-41293f26-121cd4c9', '#db-d-46294705-6b63eded'])
      assert.deepEqual(r.same, [true, true, true, true])
      glides(r, 0, 0, motion, 'the circle')
      glides(r, 1, 1, motion, 'the link')
      glides(r, 2, 0, motion, 'the diamond')
      assert.ok(r.seen.every((f) => f[3][0] === r.seen[0][3][0]), 'what did not change stays')
      assert.deepEqual(await nodes('db'), await parsed(dbNext))
      await open('/sl')
      r = await swapped(['#sl-s-b92c839a .hp-line', '#sl-s-b92c839a .hp-dot:last-child', '#sl .hp-end-label:nth-child(4)', '#sl .hp-end-label:nth-child(6)'])
      assert.deepEqual(r.same, [true, true, true, true])
      glides(r, 0, 0, motion, 'the line')
      glides(r, 1, 0, motion, 'its end')
      assert.deepEqual(await nodes('sl'), await parsed(slNext))
      await open('/dv')
      r = await swapped(['#dv-b-c6362be3-b643c704', '#dv-b-46e68935-b643c704', '#dv-b-e9330778-b643c704'])
      assert.deepEqual(r.same, [true, true, true])
      glides(r, 0, 0, motion, 'the segment')
      glides(r, 1, 1, motion, 'the one beyond it')
      assert.ok(r.seen.every((f) => f[2][0] === r.seen[0][2][0]), 'the neutral level stays')
      assert.deepEqual(await nodes('dv'), await parsed(dvNext))
      noErrors()
    } finally {
      await page.emulateMedia({ reducedMotion: 'no-preference' })
    }
  })
}

for (const [name, id, to, sels] of [
  ['tie', 'db', dbTie, ['#db-d-46294705-b92c839a', '#db-d-41293f26-b92c839a', '#db-l-121cd4c9', '#db-d-41293f26-e6f6f93a']],
  ['untie', 'db', db, ['#db-d-46294705-b92c839a', '#db-d-41293f26-b92c839a', '#db-l-121cd4c9', '#db-d-41293f26-e6f6f93a']],
  ['collide', 'sl', sl, ['#sl-s-b92c839a .hp-line', '#sl .hp-end-label:nth-child(4)', '#sl .hp-end-label:nth-child(6)']],
  ['dv-back', 'dv', dv, ['#dv-b-c6362be3-b643c704', '#dv-b-46e68935-02d4683b']],
  ['tween', 'dv', dvNext, ['#dv-b-c6362be3-b643c704', '#dv-b-46e68935-02d4683b']],
]) {
  test(`values that meet, come or go leave every other mark its element, and the chart ends as the new frame (${name})`, async () => {
    await open('/' + name)
    const r = await swapped(sels)
    assert.deepEqual(r.same, sels.map(() => true))
    assert.deepEqual(await nodes(id), await parsed(to))
    noErrors()
  })
}

// ---- Color. ----

test('in forced colors leaders and names are text, and links and the neutral level show on the canvas', async () => {
  await page.emulateMedia({ forcedColors: 'active' })
  try {
    await open('/')
    const [got, text, canvas] = await page.evaluate(() => {
      const css = (s, p) => getComputedStyle(document.querySelector(s))[p]
      const sys = (c) => {
        const e = document.body.appendChild(document.createElement('i'))
        e.style.color = c
        const v = getComputedStyle(e).color
        e.remove()
        return v
      }
      return [
        { link: css('#db .hp-link', 'stroke'), leader: css('#sl .hp-leader', 'stroke'), label: css('#sl .hp-end-label', 'fill'), neutral: css('#dv .hp-neutral', 'color') },
        sys('CanvasText'),
        sys('Canvas'),
      ]
    })
    assert.notEqual(got.neutral, canvas)
    assert.notEqual(got.link, canvas)
    assert.deepEqual([got.leader, got.label], [text, text])
    await shot(page.locator('.row'), 'comparison-forced')
    noErrors()
  } finally {
    await page.emulateMedia({ forcedColors: 'none' })
  }
})

// ---- Text at phone width. ----

for (const width of [360, 320]) {
  test(`names and values stay inside the chart and off each other at ${width} px`, async (t) => {
    const { page, errors } = phone
    await page.setViewportSize({ width, height: 640 })
    for (const slug of ['dumbbell', 'slope', 'diverging']) {
      const id = slug + '-autosize'
      await page.goto(`${variants.url}/${slug}`)
      await waitFor(
        page,
        (id) => {
          const svg = document.getElementById(id)
          return Math.abs(svg.viewBox.baseVal.width - svg.getBoundingClientRect().width) < 1
        },
        id,
        { what: `${id} drawn at its box's width` },
      )
      // Checked in the font the server measures by, since the system's
      // differs from machine to machine.
      const texts = await page.evaluate(() => {
        const sheet = new CSSStyleSheet()
        sheet.replaceSync('.hp{font-family:Arial,"Liberation Sans",Helvetica,sans-serif}')
        document.adoptedStyleSheets = [sheet]
        const out = []
        for (const svg of document.querySelectorAll('svg.hp')) {
          // Only the charts drawn at the box's width: text that the browser
          // scales down is not as wide as its size says.
          if (Math.abs(svg.viewBox.baseVal.width - svg.getBoundingClientRect().width) >= 1) continue
          const [, , w, h] = svg.getAttribute('viewBox').split(' ').map(Number)
          const boxes = [...svg.querySelectorAll('text')].map((t) => ({ t: t.textContent, b: t.getBBox() }))
          for (const [i, { t, b }] of boxes.entries()) {
            const hit = boxes.slice(0, i).find((o) => Math.min(o.b.x + o.b.width, b.x + b.width) - Math.max(o.b.x, b.x) > 0.5 && Math.min(o.b.y + o.b.height, b.y + b.height) - Math.max(o.b.y, b.y) > 4)
            out.push({ id: svg.id, text: t, side: Math.max(-b.x, b.x + b.width - w), end: Math.max(-b.y, b.y + b.height - h), over: hit?.t ?? '' })
          }
        }
        return out
      })
      assert.ok(texts.length > 8 && texts.some((e) => e.id === id), `${texts.length} texts`)
      t.diagnostic(`/${slug}: worst reach past a side ${Math.max(...texts.map((e) => e.side)).toFixed(2)}, past the top or bottom ${Math.max(...texts.map((e) => e.end)).toFixed(2)}`)
      assert.deepEqual(texts.filter((e) => e.side > 0.5), [], `/${slug}: text past the chart's side`)
      assert.deepEqual(texts.filter((e) => e.end > 2), [], `/${slug}: text past the chart's top or bottom`)
      assert.deepEqual(texts.filter((e) => e.over), [], `/${slug}: text over other text`)
      await shot(page.locator('#' + id), `${id}-${width}`)
    }
    assert.deepEqual(errors.splice(0).map((e) => e.message), [], 'page errors')
  })
}
