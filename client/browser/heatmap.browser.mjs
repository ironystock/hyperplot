// A heatmap (spec/spec.md §3.5.1) in a real browser: the reference server's
// goldens and the heatmap-el fixture. It measures the values printed in the
// cells against every step of the ramp, in both themes, light, dark and
// forced colors; reads every cell by pointer, by its native title and by
// touch; steps in four directions beside a page that could scroll; keeps the
// reader's cell through a morph that adds a column and drops a row; fits a
// phone; and proves that the released client that knows neither hover mode el
// nor cols leaves the chart whole (spec §2.3).
//
// Run with `npm run test:browser` (see harness.mjs).
import { after, before, test } from 'node:test'
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { cleanup, fixture, launch, shot, startStatic, waitFor } from './harness.mjs'

after(cleanup)

const root = new URL('../../', import.meta.url)
const read = (path) => readFileSync(new URL(path, root), 'utf8')
const golden = (name) => read(`plot/testdata/${name}.svg`)
// The Trace theme's stylesheet in one mode, from a chart that carries it.
const traceCSS = (mode) => /<style>([\s\S]*?)<\/style>/.exec(read('examples/recipes/trace-theme/preview/' + `latency-${mode}.svg`))[1]

// released reads a client file of a release tag, or returns null in a
// checkout without the tag (CI's is shallow).
const RELEASED = 'v0.20.0'
function released(file) {
  try {
    return execFileSync('git', ['show', `${RELEASED}:client/${file}`], { cwd: root, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] })
  } catch {
    return null
  }
}

// grid draws a heatmap as the reference server does, one 40 × 30 px cell a
// value: rows and cols name them, and value(row, col) gives a cell's text,
// "–" for one without data.
function grid(id, rows, cols, value) {
  const pts = []
  const list = []
  let d = ''
  rows.forEach((ky, r) =>
    cols.forEach((k, c) => {
      const [i, x, y, v] = [list.length, 40 * c, 30 * r, value(ky, k)]
      list.push({ t: `${ky}, ${k}`, k, ky, v: [[0, 'Load', v]] })
      pts.push([x + 20, y + 15])
      const paint = v === '–' ? 'class="hp-cell hp-nodata" fill="none" stroke="currentColor" pointer-events="all"' : 'class="hp-cell hp-q3" fill="currentColor" fill-opacity="0.42"'
      d += `<path id="${id}-e-${ky}-${k}" data-hp-i="${i}" d="M${x},${y}H${x + 40}V${y + 30}H${x}Z" ${paint}><title>${ky}, ${k}: Load ${v === '–' ? 'no data' : v}</title></path>`
    }),
  )
  const [w, h] = [40 * cols.length, 30 * rows.length]
  return (
    `<svg xmlns="http://www.w3.org/2000/svg" id="${id}" class="hp hp-anim" viewBox="0 0 ${w} ${h}" width="${w}" height="${h}" role="img" aria-labelledby="${id}-title" ` +
    `tabindex="0" data-hp="1" data-hp-plot="0 0 ${w} ${h}" data-hp-x="band"><title id="${id}-title">Load</title><g class="hp-marks"><g id="${id}-s" class="hp-series hp-s1" ` +
    `data-hp-series="Load">${d}</g></g><g class="hp-hover" aria-hidden="true"><metadata class="hp-tips">${JSON.stringify({ mode: 'el', cols: cols.length, pts, rows: list })}</metadata></g></svg>`
  )
}

const CSS = '.row{display:flex;flex-wrap:wrap;gap:24px;padding:60px 24px 24px;align-items:flex-start}.tall{height:3000px}[data-theme=dark]{background:#1a1a19}body.phone{margin:0}#h-e-1-b{display:none}#h-e-2-c,#h-e-3-a{visibility:hidden}'
const REC = `window.sel = []
window.said = []
document.addEventListener('htmx:plot:select', (e) => window.sel.push([e.detail.x, e.detail.y, e.detail.series]))
document.addEventListener('htmx:plot:brush', () => window.sel.push('brush'))
new MutationObserver(() => {
  const live = document.querySelector('[role=status]')
  if (live) window.said.push(live.textContent)
}).observe(document, { subtree: true, childList: true, characterData: true })`

const old = released('hx-plot.js')

let server
let browser
let page

before(async () => {
  server = await startStatic()
  const file = (path, type, body) =>
    server.handle(path, (req, res) => {
      res.writeHead(200, { 'content-type': type + '; charset=utf-8' })
      res.end(body)
    })
  file('/hm.css', 'text/css', CSS)
  file('/hm.js', 'text/javascript', REC)
  const html = (body, { attrs = '', css = '/plot.css', client = '', cls = '' } = {}) =>
    `<!doctype html><html lang="en" ${attrs}><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>hx-plot test</title><link rel="stylesheet" href="${css}">` +
    `<link rel="stylesheet" href="/hm.css"><script src="/htmx.js"></script><script src="${client}/hx-plot.js"></script><script src="${client}/hx-plot-brush.js"></script><script src="/hm.js"></script></head>` +
    `<body class="${cls}">${body}</body></html>`
  const all = `<div class="row">${golden('heatmap')}${golden('heatmap_week')}${fixture('heatmap-el/chart.svg')}</div>${fixture('heatmap-el/table.html')}<div class="tall"></div>`
  for (const mode of ['light', 'dark']) {
    file(`/trace-${mode}.css`, 'text/css', traceCSS(mode))
    for (const [theme, css] of [['default', '/plot.css'], ['trace', `/trace-${mode}.css`]]) server.page(`/${theme}-${mode}`, html(all, { attrs: `data-theme="${mode}"`, css }))
  }
  server.page('/phone', html(golden('heatmap_week'), { cls: 'phone' }))
  const value = (more) => (r, c) => (r === 'Tue' && c === '11' ? '–' : `${c}${more}`)
  const first = grid('g', ['Mon', 'Tue', 'Wed', 'Thu'], ['09', '10', '11', '12'], value(' ms'))
  // The next frame has a new first column and no Monday, so every cell that
  // stays has another place and another row in the metadata.
  const next = grid('g', ['Tue', 'Wed', 'Thu'], ['08', '09', '10', '11', '12'], value('.5 ms'))
  const swap = `<div id="w" hx-get="/next" hx-trigger="go" hx-swap="innerMorph" hx-plot:brush="">${first}</div><div class="tall"></div>`
  server.page('/swap', html(swap))
  server.frames('/next', [next])
  const nums = (n) => Array.from({ length: n }, (_, i) => String(i + 1))
  const abc = ['a', 'b', 'c']
  const name = (_, c) => c
  server.page(
    '/hidden',
    html(
      `<div class="row">${grid('h', nums(3), abc, name)}${grid('row', ['1'], abc, name)}${grid('col', nums(3), ['a'], name)}</div>${grid('tall', nums(40), ['a', 'b'], name)}`,
    ),
  )
  if (old) {
    file('/old/hx-plot.js', 'text/javascript', old)
    file('/old/hx-plot-brush.js', 'text/javascript', released('hx-plot-brush.js'))
    server.page('/old', html(all, { client: '/old' }))
    server.page('/old-swap', html(swap, { client: '/old' }))
  }
  browser = await launch(server.url)
  page = browser.page
})

const OFF = [1275, 895]
const settle = () => page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))))
async function open(path) {
  await page.goto(server.url + path)
  await waitFor(page, () => window.htmx && document.querySelector('svg.hp'), null, { what: 'the page' })
  await page.mouse.move(...OFF)
  await settle()
}
/** client maps the viewBox point (x, y) of chart id to client coordinates. */
const client = (id, [x, y]) =>
  page.evaluate(
    ([id, x, y]) => {
      const p = new DOMPoint(x, y).matrixTransform(document.getElementById(id).getScreenCTM())
      return [p.x, p.y]
    },
    [id, x, y],
  )
/** tip is what the tooltip shows, "" when it is hidden or there is none. */
const tip = () =>
  page.evaluate(() => {
    const el = document.querySelector('.hp-tip')
    if (el?.style.display !== '') return ''
    return el.querySelector('.hp-tip-t').textContent + ': ' + [...el.querySelectorAll('.hp-tip-row')].map((r) => `${r.children[2].textContent} ${r.children[1].textContent}`).join(', ')
  })
const tipsOf = (id) => page.evaluate((id) => JSON.parse(document.querySelector(`#${id} metadata.hp-tips`).textContent), id)
const live = () => page.evaluate(() => document.querySelector('[role=status]')?.textContent ?? '')
const noErrors = () => assert.deepEqual(browser.errors.splice(0).map((e) => e.message), [], 'page errors')
const lum = (c) => c.map((v) => ((v /= 255), v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)).reduce((a, v, i) => a + v * [0.2126, 0.7152, 0.0722][i], 0)
const contrast = (a, b) => (Math.max(lum(a), lum(b)) + 0.05) / (Math.min(lum(a), lum(b)) + 0.05)

// paints reads the computed colors of the golden heatmap, whose cells have a
// value on each of the seven steps: per step the cell's fill, that of its
// legend key and the ink of its value; the outline of a cell without data
// and of its legend key; and the surface.
const paints = () =>
  page.evaluate(() => {
    const rgb = (c) => {
      const cv = Object.assign(document.createElement('canvas'), { width: 1, height: 1 }).getContext('2d')
      cv.fillStyle = c
      cv.fillRect(0, 0, 1, 1)
      return [...cv.getImageData(0, 0, 1, 1).data].slice(0, 3)
    }
    const svg = document.getElementById('p95-heatmap')
    const of = (sel) => getComputedStyle(svg.querySelector(sel))
    const steps = [1, 2, 3, 4, 5, 6, 7].map((n) => {
      const [cell, key, ink] = [of('path.hp-q' + n), of('rect.hp-key.hp-q' + n), of('text.hp-cell-label.hp-q' + n)]
      return { cell: rgb(cell.fill), opacity: cell.fillOpacity, key: rgb(key.fill), ink: rgb(ink.fill), halo: ink.stroke }
    })
    const none = of('path.hp-cell.hp-nodata')
    return {
      steps,
      none: { fill: none.fill, stroke: rgb(none.stroke), key: rgb(of('path.hp-key.hp-nodata').stroke) },
      gap: rgb(of('path.hp-cell.hp-q1').stroke),
      surface: rgb(getComputedStyle(svg).getPropertyValue('--hp-surface')),
      system: Object.fromEntries(['Canvas', 'CanvasText'].map((c) => [c, rgb(c)])),
    }
  })

for (const theme of ['default', 'trace']) {
  for (const mode of ['light', 'dark']) {
    for (const forced of [false, true]) {
      const name = `${theme}-${mode}` + (forced ? '-forced' : '')
      test(`the value printed on each step has 4.5:1, and the legend's keys are the cells' colors (${name})`, async (t) => {
        if (forced) await page.emulateMedia({ forcedColors: 'active', colorScheme: mode })
        try {
          await open(`/${theme}-${mode}`)
          const p = await paints()
          const c = p.steps.map((s) => contrast(s.ink, s.cell))
          t.diagnostic(`values on steps 1 to 7: ${c.map((v) => v.toFixed(2)).join(' ')}`)
          assert.ok(c.every((v) => v >= 4.5), c.join())
          for (const [i, s] of p.steps.entries()) {
            assert.deepEqual([s.key, s.opacity, s.halo], [s.cell, '1', 'none'], `step ${i + 1}`)
          }
          assert.equal(new Set(p.steps.map((s) => s.cell.join())).size, 7, 'seven colors, in forced colors too')
          const surface = forced ? p.system.Canvas : p.surface
          assert.deepEqual(p.gap, surface, 'cells are parted in the color behind them')
          assert.equal(p.none.fill, 'none')
          assert.deepEqual(p.none.key, p.none.stroke)
          if (forced) assert.deepEqual(p.none.stroke, p.system.CanvasText)
          const none = contrast(p.none.stroke, surface)
          t.diagnostic(`a cell without data: ${none.toFixed(2)}`)
          assert.ok(none >= 3, `a cell without data: ${none}`)
          await shot(page.locator('.row'), 'heatmap-' + name)
          noErrors()
        } finally {
          if (forced) await page.emulateMedia({ forcedColors: 'none', colorScheme: null })
        }
      })
    }
  }
}

test('every cell is read by the pointer, by its native title and in the table, one without data too', async () => {
  await open('/default-light')
  const { pts, rows } = await tipsOf('hm')
  const table = await page.evaluate(() => [...document.querySelectorAll('#hm-table tbody td')].map((td) => td.textContent))
  for (const [i, r] of rows.entries()) {
    const [, name, v] = r.v[0]
    const p = await client('hm', pts[i])
    await page.mouse.move(...p)
    await settle()
    assert.equal(await tip(), `${r.t}: ${name} ${v}`)
    const under = await page.evaluate(([x, y]) => document.elementFromPoint(x, y).querySelector('title')?.textContent, p)
    assert.equal(under, `${r.t}: ${name} ${v === '–' ? 'no data' : v}`, 'the value printed over a cell lets the pointer through')
    assert.equal(table[i], v === '–' ? '– no data' : v)
  }
  // Its key is slot 0's: no slot colors the cell, and beside "–" a dash
  // would read as another missing value (spec §3.5).
  assert.equal(await page.evaluate(() => getComputedStyle(document.querySelector('.hp-tip .hp-key')).display), 'none')
  // Off its slash, a cell without data is still that cell.
  await page.mouse.move(...(await client('hm', [240, 80])))
  await settle()
  assert.equal(await tip(), 'Tue, Noon: Latency –')
  await page.mouse.click(...(await client('hm', [240, 80])))
  await page.mouse.click(...(await client('hm', [120, 122])))
  assert.deepEqual(await page.evaluate(() => window.sel), [['Noon', 'Tue', 'Latency'], ['Night', 'Wed & Thu', 'Latency']])
  noErrors()
})

test('the arrows step in four directions, stop at the edges and never scroll the page', async () => {
  await open('/default-light')
  await page.evaluate(() => document.getElementById('hm').focus({ preventScroll: true }))
  const at = []
  const keys = ['ArrowRight', 'ArrowDown', 'ArrowRight', 'ArrowRight', 'ArrowUp', 'End', 'Home', 'Control+End', 'Control+Home']
  for (const k of keys) {
    await page.keyboard.press(k)
    await settle()
    at.push((await live()).split(':')[0])
  }
  assert.deepEqual(at, ['Mon, Night', 'Tue, Night', 'Tue, Morning', 'Tue, Noon', 'Mon, Noon', 'Mon, Evening', 'Mon, Night', 'Wed & Thu, Evening', 'Mon, Night'])
  // At an edge the cell is said again: the region empties and fills.
  for (const k of ['ArrowUp', 'ArrowLeft']) {
    await page.evaluate(() => (window.said = []))
    await page.keyboard.press(k)
    await settle()
    assert.deepEqual(await page.evaluate(() => window.said), ['', 'Mon, Night: Latency 0 ms'], k)
  }
  await page.keyboard.press('Control+End')
  for (let i = 0; i < 5; i++) await page.keyboard.press('ArrowDown')
  await settle()
  assert.equal(await live(), 'Wed & Thu, Evening: Latency no data')
  assert.equal(await page.evaluate(() => scrollY), 0, 'the page did not scroll')
  // The ring is on the cell, over a halo.
  const ring = await page.evaluate(() => {
    const [halo, focus] = ['.hp-halo', 'path.hp-focus'].map((s) => document.querySelector('#hm ' + s))
    return [halo, focus].map((e) => [e.getAttribute('visibility'), e.getAttribute('d')])
  })
  const d = await page.evaluate(() => document.querySelector('#hm [data-hp-i="11"]').getAttribute('d'))
  assert.deepEqual(ring, [['visible', d], ['visible', d]])
  await page.keyboard.press('Enter')
  assert.deepEqual(await page.evaluate(() => window.sel), [['Evening', 'Wed & Thu', 'Latency']])
  noErrors()
})

test('the keys pass over cells the page hides, step one row or one column, and scroll the cell into view', async () => {
  await open('/hidden')
  // walk focuses chart id, presses the keys and returns the headings read.
  const walk = async (id, keys) => {
    await page.evaluate((id) => document.getElementById(id).focus({ preventScroll: true }), id)
    const at = []
    for (const k of keys) {
      await page.keyboard.press(k)
      await settle()
      at.push((await live()).split(':')[0])
    }
    return at
  }
  assert.deepEqual(
    await walk('h', ['Home', 'ArrowRight', 'ArrowDown', 'ArrowDown', 'ArrowLeft', 'ArrowUp', 'End']),
    // b1 is hidden with display: none, and c2 and a3 with visibility.
    ['1, a', '1, c', '3, c', '3, c', '3, b', '2, b', '2, b'],
  )
  assert.deepEqual(await walk('row', ['ArrowRight', 'ArrowRight', 'ArrowDown', 'ArrowUp', 'End']), ['1, a', '1, b', '1, b', '1, b', '1, c'])
  assert.deepEqual(await walk('col', ['ArrowDown', 'ArrowDown', 'ArrowRight', 'End', 'Control+End']), ['1, a', '2, a', '2, a', '2, a', '3, a'])
  assert.equal(await page.evaluate(() => scrollY), 0)
  // A chart taller than the window: the cell of each step is on screen.
  await walk('tall', ['Home'])
  for (let i = 1; i < 40; i++) {
    await page.keyboard.press('ArrowDown')
    await settle()
    const box = await page.evaluate((i) => document.querySelector(`#tall [data-hp-i="${2 * i}"]`).getBoundingClientRect().toJSON(), i)
    assert.ok(box.top >= -1 && box.bottom <= 901, `row ${i + 1} is at ${box.top} to ${box.bottom}`)
  }
  assert.equal(await live(), '40, a: Load a')
  noErrors()
})

test('touch: a scrub reads cell after cell, and a second tap on a cell selects it', async () => {
  await open('/default-light')
  const cdp = await page.context().newCDPSession(page)
  const send = (type, ...touchPoints) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints })
  try {
    await cdp.send('Emulation.setTouchEmulationEnabled', { enabled: true, maxTouchPoints: 1 })
    const { pts } = await tipsOf('hm')
    const seen = []
    for (const [n, i] of [4, 5, 6, 7].entries()) {
      const [x, y] = await client('hm', pts[i])
      await send(n ? 'touchMove' : 'touchStart', { x, y })
      await page.waitForTimeout(40)
      seen.push(await tip())
    }
    await send('touchEnd')
    assert.deepEqual(seen, ['Tue, Night: Latency −3 ms', 'Tue, Morning: Latency 9.5 ms', 'Tue, Noon: Latency –', 'Tue, Evening: Latency 20 ms'])
    const [x, y] = await client('hm', pts[10])
    for (let k = 0; k < 2; k++) {
      await page.waitForTimeout(400) // two taps, not a double tap
      await send('touchStart', { x, y })
      await send('touchEnd')
      await page.waitForTimeout(60)
      assert.equal(await tip(), 'Wed & Thu, Noon: Latency 61 ms')
    }
    assert.deepEqual(await page.evaluate(() => window.sel), [['Noon', 'Wed & Thu', 'Latency']])
  } finally {
    await cdp.send('Emulation.setTouchEmulationEnabled', { enabled: false }).catch(() => {})
    await cdp.detach()
  }
  noErrors()
})

const swapped = (n) =>
  page.evaluate(
    (n) =>
      new Promise((done) => {
        document.addEventListener('htmx:after:swap', () => setTimeout(() => done(n), 600), { once: true })
        htmx.trigger('#w', 'go')
      }),
    n,
  )

test('a morph that adds a column and drops a row keeps the reader’s cell, and the keys go on from there', async () => {
  await open('/swap')
  await page.evaluate(() => document.getElementById('g').focus({ preventScroll: true }))
  for (const k of ['ArrowRight', 'ArrowDown', 'ArrowDown', 'ArrowRight']) await page.keyboard.press(k)
  await settle()
  assert.equal(await live(), 'Wed, 10: Load 10 ms')
  await page.evaluate(() => (window.was = document.getElementById('g-e-Wed-10')))
  await swapped()
  assert.ok(await page.evaluate(() => window.was.isConnected && window.was.getAttribute('data-hp-i') === '7'), 'the cell is the same element at its new place')
  assert.equal(await tip(), 'Wed, 10: Load 10.5 ms')
  const ring = await page.evaluate(() => [document.querySelector('#g path.hp-focus').getAttribute('d'), window.was.getAttribute('d')])
  assert.equal(ring[0], ring[1])
  // Up is the row above in the new grid, whose width is another.
  const at = []
  for (const k of ['ArrowUp', 'ArrowRight', 'Home']) {
    await page.keyboard.press(k)
    await settle()
    at.push(await live())
  }
  assert.deepEqual(at, ['Tue, 10: Load 10.5 ms', 'Tue, 11: Load no data', 'Tue, 08: Load 08.5 ms'])
  noErrors()
})

test('a week of hours fits a phone: whole rows of 24 px, no two labels touching, and every hour reachable', async () => {
  await page.setViewportSize({ width: 320, height: 640 })
  try {
    await open('/phone')
    const got = await page.evaluate(() => {
      const box = (e) => e.getBoundingClientRect()
      const texts = [...document.querySelectorAll('.hp-axis-x .hp-tick, .hp-axis-y .hp-tick, .hp-legend-label')].map(box)
      const hit = texts.some((a, i) => texts.some((b, j) => i < j && a.left < b.right && b.left < a.right && a.top < b.bottom - 1 && b.top < a.bottom - 1))
      const cell = box(document.querySelector('[data-hp-i="0"]'))
      return { scroll: document.documentElement.scrollWidth, hit, w: cell.width, h: cell.height }
    })
    assert.equal(got.scroll, 320, 'the page does not scroll sideways')
    assert.ok(!got.hit, 'two labels touch')
    assert.ok(got.w > 5 && got.h > 18, `a cell is ${got.w} × ${got.h}`)
    const { pts, rows } = await tipsOf('week-heatmap')
    for (const i of [0, 23, 100, 167]) {
      await page.mouse.move(...(await client('week-heatmap', pts[i])))
      await settle()
      assert.equal((await tip()).split(':')[0], rows[i].t)
      const t = await page.evaluate(() => document.querySelector('.hp-tip').getBoundingClientRect().toJSON())
      assert.ok(t.left >= 0 && t.right <= 320, `the tooltip is cut off: ${t.left} to ${t.right}`)
    }
    await shot(page.locator('svg'), 'heatmap-phone')
    noErrors()
  } finally {
    await page.setViewportSize({ width: 1280, height: 900 })
  }
})

// ---- The released client, which knows neither mode el nor cols. ----

test(`the ${RELEASED} client leaves a heatmap as it is: every value in the cells' titles and the table, and no wrong one`, { skip: !old && `no ${RELEASED} in this checkout` }, async () => {
  await open('/old')
  assert.ok(await page.evaluate(() => window.hyperplot), 'the old client runs')
  const { pts, rows } = await tipsOf('hm')
  const table = await page.evaluate(() => [...document.querySelectorAll('#hm-table tbody td')].map((td) => td.textContent))
  for (const [i, r] of rows.entries()) {
    const p = await client('hm', pts[i])
    await page.mouse.move(...p)
    await settle()
    assert.equal(await tip(), '', 'no tooltip, so none that is wrong')
    const v = r.v[0][2] === '–' ? 'no data' : r.v[0][2]
    assert.equal(await page.evaluate(([x, y]) => document.elementFromPoint(x, y).querySelector('title')?.textContent, p), `${r.t}: Latency ${v}`)
    assert.equal(table[i], v === 'no data' ? '– no data' : v)
    await page.mouse.click(...p)
  }
  await page.evaluate(() => document.getElementById('hm').focus({ preventScroll: true }))
  for (const k of ['ArrowRight', 'Home', 'End', 'Enter']) await page.keyboard.press(k)
  await settle()
  assert.deepEqual([await live(), await page.evaluate(() => window.sel)], ['', []], 'no key reads or selects a cell')
  assert.equal(await page.evaluate(() => document.querySelector('#hm .hp-focus, #hm .hp-halo')), null)
  noErrors()
})

test(`the ${RELEASED} client morphs a heatmap whose columns move, without sliding or brushing it`, { skip: !old && `no ${RELEASED} in this checkout` }, async () => {
  await open('/old-swap')
  // A drag across the columns, inside hx-plot:brush.
  await page.mouse.move(...(await client('g', [20, 40])))
  await page.mouse.down()
  await page.mouse.move(...(await client('g', [130, 45])), { steps: 5 })
  await page.mouse.up()
  assert.deepEqual(await page.evaluate(() => [window.sel, document.querySelector('.hp-brush')]), [[], null])
  await page.evaluate(() => {
    window.was = document.getElementById('g-e-Wed-10')
    window.moved = 0
    const tick = () => {
      const g = document.querySelector('#g .hp-marks')
      if (getComputedStyle(g).transform !== 'none' || g.getAnimations({ subtree: true }).some((a) => !(a instanceof CSSTransition))) window.moved++
      requestAnimationFrame(tick)
    }
    tick()
  })
  await swapped()
  const got = await page.evaluate(() => ({
    same: window.was.isConnected,
    moved: window.moved,
    d: window.was.getAttribute('d'),
    drawn: getComputedStyle(window.was).d.match(/-?[\d.]+/g).map(Number).slice(0, 2),
    titles: [...document.querySelectorAll('#g [data-hp-i] > title')].map((t) => t.textContent),
  }))
  assert.deepEqual([got.same, got.moved, got.d, got.drawn], [true, 0, 'M80,30H120V60H80Z', [80, 30]])
  const { rows } = await tipsOf('g')
  assert.deepEqual(got.titles, rows.map((r) => `${r.t}: Load ${r.v[0][2] === '–' ? 'no data' : r.v[0][2]}`))
  noErrors()
})
