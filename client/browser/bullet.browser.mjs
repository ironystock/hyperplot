// Bullets and gauges (spec/spec.md §3.3 "Ranges and targets", §3.5.1) as
// the reference server draws them, in a real browser: the bullet-band,
// bullet-el and gauge-el fixtures, and the variants example's /bullet and
// /gauge pages on a phone-sized screen. It checks what only a browser
// knows: what lies under the pointer on a bar, a target, a range and an
// arc; which elements a morph keeps, and which of them glide, while the
// values, the targets and the number of ranges change; the colors under
// forced colors; and whether the text stays inside the chart when drawn.
//
// Run with `npm run test:browser` (see harness.mjs).
import { after, before, test } from 'node:test'
import assert from 'node:assert/strict'
import { buildGo, cleanup, fixture, launch, shot, startServer, startStatic, waitFor } from './harness.mjs'

after(cleanup)

const WIDE = { width: 1280, height: 900 }
const band = fixture('bullet-band/chart.svg')
const el = fixture('bullet-el/chart.svg')
const gauge = fixture('gauge-el/chart.svg')

/** edit replaces each text of doc, which must hold it. */
const edit = (doc, ...pairs) =>
  pairs.reduce((s, [a, b]) => {
    assert.ok(a instanceof RegExp ? a.test(s) : s.includes(a), `the fixture has no ${a}`)
    return s.replace(a, b)
  }, doc)

// The next frame of bullet-el: North's bar is shorter and its target lower.
const moved = edit(el, ['H247.84V70.33', 'H120V70.33'], ['M206.23,58.33H209.23V74.33H206.23Z', 'M106.23,58.33H109.23V74.33H106.23Z'])
// One with two ranges in place of three: a path less, and a line less in
// every category.
const fewer = edit(moved, [/<path class="hp-range hp-range3".*?\/>/, ''], ['M241.5,54.33V78.33M241.5,99V123M241.5,143.67V167.67', ''])
// The next frame of bullet-el with another range too: the first ends higher.
const scaled = edit(moved, [/(class="hp-range hp-range1" d="[^"]*?H)140\.88/, '$1180'])
// bullet-band once South has a value: a bar, before the target it had.
const arrived = edit(band, ['<path id="bu-t-0004fb3b-b3e29f1a"', '<path id="bu-b-0004fb3b-b3e29f1a" class="hp-bar hp-bullet" d="M164.41,178V100H172.41V178Z" fill="currentColor"></path>$&'])
// The next frame of gauge-el: a smaller arc, up to the target's place.
const lower = edit(gauge, [/(class="hp-gauge-value" d=")[^"]*/, '$1M25.25,140A94.75,94.75,0,0,1,53,73L61.84,81.84A82.25,82.25,0,0,0,37.75,140Z'])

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
  file('/b.css', 'text/css; charset=utf-8', '.row{display:flex;flex-wrap:wrap;gap:24px;padding:60px 24px 24px}')
  file('/b.js', 'text/javascript; charset=utf-8', `window.sel = []
document.addEventListener('htmx:plot:select', (e) => window.sel.push([e.detail.chart, e.detail.x, e.detail.series]))`)
  const html = (body) =>
    '<!doctype html><html lang="en"><head><meta charset="utf-8"><title>hx-plot test</title><link rel="stylesheet" href="/plot.css">' +
    `<link rel="stylesheet" href="/b.css"><script src="/htmx.js"></script><script src="/hx-plot.js"></script><script src="/b.js"></script></head><body>${body}</body></html>`
  server.page('/', html(`<div class="row">${band}${el}${gauge}</div>`))
  // A page of its own loads the tween companion, forced as in an engine
  // whose CSS cannot set d.
  file('/force.js', 'text/javascript; charset=utf-8', 'hyperplot.tween.force = true')
  const forced = (page) => page.replace('<script src="/b.js">', '<script src="/hx-plot-tween.js"></script><script src="/force.js"></script>$&')
  for (const [name, from, to] of [['glide', el, moved], ['fewer', el, fewer], ['more', fewer, el], ['gauge', gauge, lower], ['arrive', band, arrived], ['leave', arrived, band], ['tween', el, scaled], ['tween-gauge', gauge, lower]]) {
    const doc = html(`<div class="row"><div id="w" hx-get="/${name}-next" hx-trigger="go" hx-swap="innerMorph">${from}</div></div>`)
    server.page('/' + name, name.startsWith('tween') ? forced(doc) : doc)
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
/** at maps the viewBox point (x, y) of chart id to client coordinates. */
const at = (id, [x, y]) =>
  page.evaluate(
    ([id, x, y]) => {
      const p = new DOMPoint(x, y).matrixTransform(document.getElementById(id).getScreenCTM())
      return [p.x, p.y]
    },
    [id, x, y],
  )
/** tip is the tooltip's text, or '' when it is hidden. */
const tip = () =>
  page.evaluate(() => {
    const tip = document.querySelector('.hp-tip')
    return tip?.style.display === '' ? [...tip.querySelectorAll('.hp-tip-t,.hp-tip-n,.hp-tip-v')].map((e) => e.textContent).filter(Boolean).sort().join(' | ') : ''
  })
/** over returns the class of what lies under a client point. */
const over = (p) => page.evaluate(([x, y]) => document.elementFromPoint(x, y).getAttribute('class'), p)

// ---- The pointer, touch and the keyboard. ----

for (const [id, points] of [
  ['bu', [
    [[75, 120], 'hp-bar hp-bullet', 'North', 'Revenue'],
    [[70, 94.2], 'hp-target', 'North', 'Revenue'],
    [[168, 111], 'hp-target', 'South', 'Revenue'],
    [[66, 140], 'hp-range hp-range1', 'North', ''],
    [[262, 60], /^hp( |$)/, 'West', ''],
  ]],
  ['bh', [
    [[60, 66], 'hp-bar hp-bullet', 'North', 'Revenue'],
    [[207.7, 60], 'hp-target', 'North', 'Revenue'],
    [[174, 111], 'hp-target', 'South', 'Revenue'],
    [[60, 58], 'hp-hit', 'North', ''],
    [[300, 155], 'hp-hit', 'West', ''],
  ]],
]) {
  test(`a bar, a target, a range and the space beside them all read their category, and the first two name the series (${id})`, async () => {
    await open('/')
    for (const [xy, cls, cat, series] of points) {
      const p = await at(id, xy)
      await page.mouse.move(...p)
      await settle()
      if (cls instanceof RegExp) assert.match(await over(p), cls)
      else assert.equal(await over(p), cls, `at ${xy}`)
      assert.ok((await tip()).split(' | ').includes(cat), `at ${xy} the tooltip is ${await tip()}`)
      const n = await page.evaluate(() => window.sel.length)
      await page.mouse.click(...p)
      assert.deepEqual(await page.evaluate((n) => window.sel.slice(n), n), [[id, cat, series]], `a click at ${xy}`)
    }
    noErrors()
  })
}

test('a gauge reads from anywhere on its ring, whatever is drawn there, and not from the space inside it', async () => {
  await open('/')
  const reading = ['CPU', '72%; Target 80%; Range Good; Scale 0% to 100%'].sort().join(' | ')
  // On the value's arc, beside it on a range, on the target, past the target.
  for (const xy of [[58, 78], [26, 105], [191.5, 88], [208, 120]]) {
    const p = await at('ga', xy)
    await page.mouse.move(0, 0)
    await page.mouse.move(...p)
    await settle()
    assert.equal(await over(p), 'hp-hit', `at ${xy}`)
    assert.equal(await tip(), reading, `at ${xy}`)
  }
  await page.mouse.click(...(await at('ga', [191.5, 88])))
  await page.mouse.move(...(await at('ga', [120, 126])))
  await settle()
  assert.equal(await tip(), '', 'inside the ring')
  assert.deepEqual(await page.evaluate(() => window.sel), [['ga', 'CPU', 'CPU']])
  noErrors()
})

test('the keyboard reads the target and the range, and a tap reads a gauge', async () => {
  await open('/')
  const live = () => page.evaluate(() => document.querySelector('.hp-live').textContent)
  for (const [id, key, want] of [
    ['bu', 'ArrowRight', 'North: Revenue 310 K; Target 250 K; Range above Good'],
    ['bh', 'End', 'West: Revenue 140 K; Range Poor'],
    ['bh', 'ArrowUp', 'South: Revenue Target 200 K'],
    ['ga', 'ArrowRight', 'CPU: 72%; Target 80%; Range Good; Scale 0% to 100%'],
  ]) {
    await page.locator('#' + id).focus()
    await page.keyboard.press(key)
    await settle()
    assert.equal(await live(), want)
  }
  const outline = await page.evaluate(() => {
    const g = document.querySelector('#ga path.hp-focus')
    return [g.getAttribute('visibility'), g.getAttribute('d') === document.querySelector('#ga .hp-hit').getAttribute('d')]
  })
  assert.deepEqual(outline, ['visible', true], 'the ring is the focus state')
  await page.keyboard.press('Enter')
  assert.deepEqual(await page.evaluate(() => window.sel), [['ga', 'CPU', 'CPU']])
  await page.locator('#ga').evaluate((e) => e.blur())
  const [x, y] = await at('ga', [58, 78])
  const cdp = await page.context().newCDPSession(page)
  try {
    await cdp.send('Emulation.setTouchEmulationEnabled', { enabled: true, maxTouchPoints: 1 })
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x, y }] })
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
    await settle()
    assert.match(await tip(), /Range Good/)
  } finally {
    await cdp.send('Emulation.setTouchEmulationEnabled', { enabled: false }).catch(() => {})
    await cdp.detach()
  }
  noErrors()
})

// ---- Live updates. ----

/** swapped triggers the swap, samples the d of each selector's first element every frame (the drawn one, or with attr the attribute), and returns them with which of the elements the page still holds. */
const swapped = (sels, attr = false) =>
  page.evaluate(
    ([sels, attr]) =>
      new Promise((done) => {
        const els = sels.map((s) => document.querySelector(s))
        const seen = []
        let end = 0
        document.addEventListener('htmx:after:swap', () => (end ||= performance.now() + 700))
        const tick = (now) => {
          seen.push(els.map((e) => (attr ? e.getAttribute('d') : getComputedStyle(e).d).match(/-?[\d.]+/g).map(Number)))
          if (end && now > end) done({ seen, same: sels.map((s, i) => els[i].isConnected && document.querySelector(s) === els[i]) })
          else requestAnimationFrame(tick)
        }
        tick(0) // before the trigger: the swap can be done by the next frame
        htmx.trigger('#w', 'go')
      }),
    [sels, attr],
  )
/** nodes lists the class and d of a chart's paths. */
const nodes = (sel) => page.evaluate((sel) => [...document.querySelectorAll(sel)].map((e) => [e.id, e.getAttribute('class'), e.getAttribute('d'), e.getAttribute('fill')]), sel)
/** parsed is nodes of a chart that is not in the page. */
const parsed = (svg, sel) =>
  page.evaluate(
    ([svg, sel]) => [...new DOMParser().parseFromString(svg, 'text/html').querySelectorAll(sel)].map((e) => [e.id, e.getAttribute('class'), e.getAttribute('d'), e.getAttribute('fill')]),
    [svg, sel],
  )

for (const motion of ['no-preference', 'reduce']) {
  test(`a bar and its target keep their elements and glide to their new places, unless motion is reduced (${motion})`, async () => {
    await page.emulateMedia({ reducedMotion: motion })
    try {
      await open('/glide')
      const r = await swapped(['#bh-b-0004fb3b-675e4fa4', '#bh-t-0004fb3b-675e4fa4', '#bh-t-0004fb3b-b3e29f1a', '#bh .hp-ranges .hp-range1'])
      assert.deepEqual(r.same, [true, true, true, true])
      // The bar's end and the target's near edge.
      const ends = (f) => [Math.max(...f[0].filter((_, i) => i !== 1)), f[1][0]]
      assert.deepEqual(ends(r.seen.at(0)), [247.84, 206.23])
      assert.deepEqual(ends(r.seen.at(-1)), [120, 106.23])
      for (const [i, lo, hi] of [[0, 121, 246], [1, 107, 205]]) {
        const between = r.seen.filter((f) => ends(f)[i] > lo && ends(f)[i] < hi)
        if (motion === 'reduce') assert.equal(between.length, 0, 'moved under reduced motion')
        else assert.ok(between.length > 0, `no frame between the two places of ${['the bar', 'the target'][i]}`)
      }
      for (const f of r.seen) assert.deepEqual([f[2], f[3]], [r.seen[0][2], r.seen[0][3]], 'what did not change stays')
      noErrors()
    } finally {
      await page.emulateMedia({ reducedMotion: 'no-preference' })
    }
  })
}

for (const [name, to, n] of [['fewer', fewer, 3], ['more', el, 4]]) {
  test(`a swap that changes the number of ranges ends as the new frame, its bars and targets kept (${name})`, async () => {
    await open('/' + name)
    const r = await swapped(['#bh-b-0004fb3b-675e4fa4', '#bh-t-0004fb3b-675e4fa4', '#bh .hp-ranges .hp-range1'])
    assert.deepEqual(r.same, [true, true, true])
    const got = await nodes('#bh .hp-ranges > *, #bh .hp-series > *')
    assert.deepEqual(got, await parsed(to, '.hp-ranges > *, .hp-series > *'))
    assert.equal((await nodes('#bh .hp-ranges > *')).length, n)
    noErrors()
  })
}

for (const [name, to] of [['arrive', arrived], ['leave', band]]) {
  test(`a value that comes or goes keeps the target it stands under (${name})`, async () => {
    await open('/' + name)
    const r = await swapped(['#bu-t-0004fb3b-b3e29f1a', '#bu-b-0004fb3b-675e4fa4', '#bu-b-0004fb3b-6b1595ce'])
    assert.deepEqual(r.same, [true, true, true])
    assert.deepEqual(await nodes('#bu .hp-series > *'), await parsed(to, '.hp-series > *'))
    noErrors()
  })
}

test('where CSS cannot animate d, the tween companion moves bars and targets, ranges snap, and a gauge is left alone', async () => {
  await open('/tween')
  const r = await swapped(['#bh-b-0004fb3b-675e4fa4', '#bh-t-0004fb3b-675e4fa4', '#bh .hp-ranges .hp-range1'], true)
  const between = (i, at, lo, hi) => r.seen.filter((f) => f[i][at] > lo && f[i][at] < hi).length
  assert.ok(between(0, 2, 121, 246) > 0, 'the bar moves')
  assert.ok(between(1, 0, 107, 205) > 0, 'the target moves')
  assert.equal(new Set(r.seen.map((f) => String(f[2]))).size, 2, 'the range is at its old end or at its new one')
  assert.deepEqual(await nodes('#bh .hp-ranges > *, #bh .hp-series > *'), await parsed(scaled, '.hp-ranges > *, .hp-series > *'))
  await open('/tween-gauge')
  const g = await swapped(['#ga .hp-gauge-value'], true)
  assert.equal(new Set(g.seen.map((f) => String(f[0]))).size, 2, 'the arc is at the old value or at the new one')
  noErrors()
})

test('a gauge keeps its elements and jumps to the new value', async () => {
  await open('/gauge')
  const r = await swapped(['#ga .hp-gauge-value', '#ga-t-3c2510a9-3c2510a9', '#ga-e-3c2510a9'])
  assert.deepEqual(r.same, [true, true, true])
  assert.equal(new Set(r.seen.map((f) => String(f[0]))).size, 2, 'the arc is at the old value or at the new one')
  assert.deepEqual(await nodes('#ga .hp-series > *'), await parsed(lower, '.hp-series > *'))
  noErrors()
})

// ---- Color. ----

test('a bar is outlined in the surface color, under its own fill, and a gauge is not', async () => {
  await open('/')
  const got = await page.evaluate(() => {
    const css = (s) => {
      const c = getComputedStyle(document.querySelector(s))
      return [c.stroke, c.strokeWidth, c.paintOrder.split(' ')[0]]
    }
    return [css('#bu .hp-bullet'), css('#bh .hp-bullet'), css('#ga .hp-gauge-value')[0], getComputedStyle(document.querySelector('#bu .hp-bg') ?? document.querySelector('#bu')).getPropertyValue('--hp-surface')]
  })
  const surface = 'rgb(255, 255, 255)'
  assert.deepEqual(got, [[surface, '2px', 'stroke'], [surface, '2px', 'stroke'], 'none', '#ffffff'])
  noErrors()
})

test('in forced colors the edges and targets are text, the ranges gray, and both are drawn', async () => {
  await page.emulateMedia({ forcedColors: 'active' })
  try {
    await open('/')
    const [got, sys, bars, canvas] = await page.evaluate(() => {
      const css = (s, p) => getComputedStyle(document.querySelector(s))[p]
      const sys = {}
      for (const c of ['Canvas', 'CanvasText', 'GrayText']) {
        const e = document.body.appendChild(document.createElement('i'))
        e.style.color = c
        sys[c] = getComputedStyle(e).color
        e.remove()
      }
      return [
        ['#bu', '#bh', '#ga'].map((id) => [css(id + ' .hp-target', 'color'), css(id + ' .hp-range-edge', 'stroke'), css(id + ' .hp-range1', 'color')]),
        [sys.CanvasText, sys.CanvasText, sys.GrayText],
        ['#bu', '#bh'].map((id) => css(id + ' .hp-bullet', 'stroke')),
        [sys.Canvas, sys.Canvas],
      ]
    })
    assert.deepEqual(got, [sys, sys, sys])
    assert.deepEqual(bars, canvas)
    await shot(page.locator('.row'), 'bullet-forced')
    noErrors()
  } finally {
    await page.emulateMedia({ forcedColors: 'none' })
  }
})

// ---- Text at phone width. ----

for (const width of [360, 320]) {
  test(`long names, values and range names stay inside the chart and off each other at ${width} px`, async (t) => {
    const { page, errors } = phone
    await page.setViewportSize({ width, height: 640 })
    for (const [path, id] of [['/bullet', 'bullet-autosize'], ['/gauge', 'gauge-autosize']]) {
      await page.goto(variants.url + path)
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
      t.diagnostic(`${path}: worst reach past a side ${Math.max(...texts.map((e) => e.side)).toFixed(2)}, past the top or bottom ${Math.max(...texts.map((e) => e.end)).toFixed(2)}`)
      assert.deepEqual(texts.filter((e) => e.side > 0.5), [], `${path}: text past the chart's side`)
      assert.deepEqual(texts.filter((e) => e.end > 2), [], `${path}: text past the chart's top or bottom`)
      assert.deepEqual(texts.filter((e) => e.over), [], `${path}: text over other text`)
      await shot(page.locator('#' + id), `${id}-${width}`)
    }
    assert.deepEqual(errors.splice(0).map((e) => e.message), [], 'page errors')
  })
}
