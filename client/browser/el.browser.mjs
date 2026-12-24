// Hover mode el (spec/spec.md §3.5.1, §6.5) in a real browser, whose hit
// testing it rests on: the reference server's pies (goldens and the pie-el
// fixture) and treemap (the treemap-el fixture), and small hand-written charts for what a pie does not do (a
// grid of cells, row bands under bars, tiles that a swap moves). It checks
// what lies under the pointer beside labels, holes and clip edges, the
// outline and its halo in both themes and in forced colors, the tooltip
// beside a fast pointer, touch, keys and scrolling, and swaps under a
// resting pointer, with and without a view transition.
//
// Run with `npm run test:browser` (see harness.mjs).
import { after, before, test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { cleanup, fixture, launch, shot, startStatic, waitFor } from './harness.mjs'

after(cleanup)

const golden = (name) => readFileSync(new URL(`../../plot/testdata/${name}.svg`, import.meta.url), 'utf8')

// ---- Hand-written charts. ----

const rect = (x, y, w, h) => `M${x},${y}h${w}v${h}h${-w}Z`
// target draws row i of rows as a path.
const target = (id, i, row, d, attrs = 'fill="currentColor" stroke="#fff"') =>
  `<path id="${id}-e-${i}" data-hp-i="${i}" d="${d}" ${attrs}><title>${row.t}: ${row.v.map(([, n, v]) => n + ' ' + v).join(', ')}</title></path>`

function chart(id, w, h, marks, pts, rows, { anim = false, clip = [0, 0, w, h], labels = '' } = {}) {
  const [l, t, r, b] = clip
  return (
    `<svg xmlns="http://www.w3.org/2000/svg" id="${id}" class="hp${anim ? ' hp-anim' : ''}" viewBox="0 0 ${w} ${h}" width="${w}" height="${h}" role="img" ` +
    `aria-labelledby="${id}-title" tabindex="0" data-hp="1" data-hp-plot="0 0 ${w} ${h}"><title id="${id}-title">${id}</title>` +
    `<defs><clipPath id="${id}-clip"><rect x="${l}" y="${t}" width="${r - l}" height="${b - t}"/></clipPath></defs>` +
    `<g class="hp-marks" clip-path="url(#${id}-clip)">${marks}</g><g class="hp-labels" pointer-events="none" aria-hidden="true">${labels}</g>` +
    `<g class="hp-hover" aria-hidden="true"><metadata class="hp-tips">${JSON.stringify({ mode: 'el', pts, rows })}</metadata></g></svg>`
  )
}
const row = (t, slot = 1, name = 'Load', v = '1') => ({ t, k: t, v: [[slot, name, v]] })

// cells is a grid of 24 px cells, as a heatmap draws them.
function cells(id, cols, lines) {
  const rows = []
  const pts = []
  let d = ''
  for (let i = 0; i < cols * lines; i++) {
    const [x, y] = [24 * (i % cols), 24 * Math.floor(i / cols)]
    rows.push(row(`C${i % cols} R${Math.floor(i / cols)}`))
    pts.push([x + 12, y + 12])
    d += target(id, i, rows[i], rect(x, y, 24, 24), 'fill="currentColor" fill-opacity="0.4" stroke="#fff"')
  }
  return chart(id, 24 * cols, 24 * lines, `<g class="hp-series hp-s1" data-hp-series="Load">${d}</g>`, pts, rows)
}

// bands is a horizontal bar chart: hit-only row bands under the bars, the
// last cut off by the plot's clip below y 140, and a label over the first.
function bands(id) {
  const rows = ['A', 'B', 'C', 'D'].map((t) => row(t))
  const hits = rows.map((r, i) => target(id, i, r, rect(0, 40 * i, 200, 40), 'class="hp-hit" fill="none" pointer-events="all"')).join('')
  const bars = rows.map((r, i) => `<path class="hp-bar" d="${rect(0, 40 * i + 8, 60 + 20 * i, 24)}" fill="currentColor"/>`).join('')
  return chart(id, 200, 160, `${hits}<g class="hp-series hp-s2" data-hp-series="Bars">${bars}</g>`, rows.map((_, i) => [180, 40 * i + 20]), rows, {
    clip: [0, 0, 200, 140],
    labels: '<text class="hp-label" x="100" y="24">over the band</text>',
  })
}

// tiles is two tiles that meet at x = split.
function tiles(split, anim) {
  const rows = [row('Tile A', 1), row('Tile B', 2)]
  const marks =
    `<g id="tl-s-a" class="hp-series hp-s1" data-hp-series="A">${target('tl', 0, rows[0], rect(0, 0, split, 200))}</g>` +
    `<g id="tl-s-b" class="hp-series hp-s2" data-hp-series="B">${target('tl', 1, rows[1], rect(split, 0, 300 - split, 200))}</g>`
  return chart('tl', 300, 200, marks, [[split / 2, 100], [(split + 300) / 2, 100]], rows, { anim })
}

// ---- Pages and helpers. ----

const CSS = '.row{display:flex;flex-wrap:wrap;gap:24px;padding:60px 24px 24px;align-items:flex-start}.tall{height:3000px}[data-theme=dark]{background:#1a1a19}'
const REC = `window.sel = []
window.ev = []
document.addEventListener('htmx:plot:select', (e) => window.sel.push([e.detail.chart, e.detail.x, e.detail.series]))
for (const t of ['pointermove', 'pointercancel']) document.addEventListener(t, (e) => window.ev.push([t, e.target.id]), true)`

let server
let browser
let page

before(async () => {
  server = await startStatic()
  const file = (path, type, body) =>
    server.handle(path, (req, res) => {
      res.writeHead(200, { 'content-type': type })
      res.end(body)
    })
  file('/el.css', 'text/css; charset=utf-8', CSS)
  file('/el.js', 'text/javascript; charset=utf-8', REC)
  const html = (body, attrs = '') =>
    `<!doctype html><html lang="en" ${attrs}><head><meta charset="utf-8"><title>hx-plot test</title><link rel="stylesheet" href="/plot.css">` +
    `<link rel="stylesheet" href="/el.css"><script src="/htmx.js"></script><script src="/hx-plot.js"></script><script src="/el.js"></script></head><body>${body}</body></html>`
  const all = `<div class="row">${golden('pie')}${golden('donut')}${fixture('pie-el/chart.svg')}${cells('hm', 12, 4)}${bands('rb')}</div><div class="tall"></div>`
  server.page('/', html(all))
  server.page('/dark', html(all, 'data-theme="dark"'))
  for (const [name, anim, swap] of [
    ['snap', false, 'innerMorph'],
    ['anim', true, 'innerMorph'],
    ['vt', false, 'innerMorph transition:true'],
    ['vt-anim', true, 'innerMorph transition:true'],
  ]) {
    server.page(`/${name}`, html(`<div class="row"><div id="w" hx-get="/${name}-next" hx-trigger="go" hx-swap="${swap}">${tiles(100, anim)}</div></div>`))
    server.frames(`/${name}-next`, [tiles(200, anim)])
  }
  for (const [path, attrs] of [['/treemap', ''], ['/treemap-dark', 'data-theme="dark"']]) {
    server.page(path, html(`<div class="row">${fixture('treemap-el/chart.svg')}${golden('treemap')}</div>`, attrs))
  }
  // The fixture, and a frame whose Compute has shrunk from x 180 to 120.
  const tm = fixture('treemap-el/chart.svg')
  const moved = tm.replace('M0,18H180V200H0Z', 'M0,18H120V200H0Z').replace('M180,18H300V139.33H180Z', 'M120,18H300V139.33H120Z').replace('M180,139.33H300V200H180Z', 'M120,139.33H300V200H120Z')
  server.page('/glide', html(`<div class="row"><div id="w" hx-get="/glide-next" hx-trigger="go" hx-swap="innerMorph">${tm}</div></div>`))
  server.frames('/glide-next', [moved])
  // The next frame has lost the first two leaves of Cloud, so that its Other
  // is row 0, and the Other of People, the nearer one to row 2, is row 2.
  const fewer = tm
    .replace(/<path id="tm-e-(93dd26dc|fc96d780)".*?<\/path>/g, '')
    .replace('data-hp-i="2"', 'data-hp-i="0"')
    .replace('data-hp-i="3"', 'data-hp-i="1"')
    .replace(/(<metadata class="hp-tips">)(.*?)(<\/metadata>)/, (_, a, json, b) => {
      const t = JSON.parse(json)
      return a + JSON.stringify({ ...t, pts: t.pts.slice(2), rows: t.rows.slice(2) }) + b
    })
  server.page('/leaves', html(`<div id="w" hx-get="/leaves-next" hx-trigger="go" hx-swap="innerMorph">${tm}</div>${fixture('treemap-el/table.html')}`))
  server.frames('/leaves-next', [fewer])
  server.page('/poll', html(`<div class="row"><div hx-get="/poll-next" hx-trigger="every 200ms" hx-swap="innerMorph">${golden('pie')}</div></div>`))
  server.frames('/poll-next', [golden('pie')])
  browser = await launch(server.url)
  page = browser.page
})

const OFF = [1275, 895]
const settle = () => page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))))
async function open(path) {
  await page.goto(server.url + path)
  await waitFor(page, () => window.hyperplot?._ && window.htmx, null, { what: 'the extension' })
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
/** heading is the tooltip's heading, or '' when it is hidden. */
const heading = () =>
  page.evaluate(() => {
    const tip = document.querySelector('.hp-tip')
    return tip?.style.display === '' ? tip.querySelector('.hp-tip-t').textContent : ''
  })
// leave takes the pointer off the charts and waits for the tooltip to go. A
// pointer that rested 400 ms, as a busy machine makes it do, may otherwise
// hold the tooltip on its way to the next point (§6.5).
async function leave() {
  await page.mouse.move(...OFF)
  await waitFor(page, () => document.querySelector('.hp-tip')?.style.display !== '', null, { what: 'the tooltip to hide' })
}
async function hover(id, p) {
  await page.mouse.move(...(await client(id, p)))
  await settle()
  return heading()
}
const tipsOf = (id) => page.evaluate((id) => JSON.parse(document.querySelector(`#${id} metadata.hp-tips`).textContent), id)
const noErrors = () => assert.deepEqual(browser.errors.splice(0).map((e) => e.message), [], 'page errors')

// ---- Hits. ----

test('each slice of the reference pies is hit at its middle, and the hole and the page around are not', async () => {
  await open('/')
  for (const id of ['spend-pie', 'errors-donut', 'pi']) {
    const { pts, rows } = await tipsOf(id)
    // Rows that share an anchor (slices of 0% side by side) read as the later.
    for (const [i, p] of pts.entries()) {
      const last = pts.findLastIndex((q) => q[0] === p[0] && q[1] === p[1])
      assert.equal(await hover(id, p), rows[last].t, `${id} row ${i}`)
    }
    // Just inside its rim, over each target: its own native title too.
    const titles = await page.evaluate(
      (id) =>
        [...document.querySelectorAll(`#${id} [data-hp-i]`)].map((e) => {
          const len = e.getTotalLength()
          const m = e.getScreenCTM()
          const pts = JSON.parse(document.querySelector(`#${id} metadata.hp-tips`).textContent).pts
          const p = new DOMPoint(...pts[e.getAttribute('data-hp-i')]).matrixTransform(m)
          return len > 0 && document.elementFromPoint(p.x, p.y) === e
        }),
      id,
    )
    assert.ok(titles.length >= 4 && titles.every(Boolean), `${id}: nothing lies over a slice's middle`)
  }
  assert.equal(await hover('errors-donut', [210, 138]), '', 'the hole')
  assert.equal(await hover('spend-pie', [40, 169]), '', 'beside the pie')
  noErrors()
})

test('a label and a bar over a target are looked past, and a target is not hit where the clip cuts it', async () => {
  await open('/')
  const under = async (p) => {
    const [x, y] = await client('rb', p)
    return page.evaluate(([x, y]) => document.elementFromPoint(x, y).getAttribute('data-hp-i'), [x, y])
  }
  assert.equal(await under([130, 20]), '0', 'the label lets the pointer through to the band, so its native title shows')
  assert.equal(await hover('rb', [130, 20]), 'A')
  assert.equal(await hover('rb', [30, 60]), 'B', 'over a bar')
  assert.equal(await hover('rb', [100, 132]), 'D')
  assert.equal(await hover('rb', [100, 150]), '', 'below the clip')
  noErrors()
})

test('a click selects the slice, the bar’s series over a band, and none beside the bar', async () => {
  await open('/')
  for (const [id, p] of [['spend-pie', [384, 158]], ['rb', [30, 60]], ['rb', [150, 60]], ['pi', [98.8, 56.8]]]) {
    await page.mouse.click(...(await client(id, p)))
  }
  assert.deepEqual(await page.evaluate(() => window.sel), [['spend-pie', 'Compute', 'Compute'], ['rb', 'B', 'Bars'], ['rb', 'B', ''], ['pi', 'Gone', 'Gone']])
  noErrors()
})

test('a tile is hit under its labels, beside its borders and in its corners, and selects by leaf and group', async () => {
  await open('/treemap')
  for (const id of ['tm', 'spend-treemap']) {
    const { pts, rows } = await tipsOf(id)
    const drawn = await page.evaluate((id) => [...document.querySelectorAll(`#${id} [data-hp-i]`)].map((e) => {
      const b = e.getBBox()
      return [+e.getAttribute('data-hp-i'), b.x, b.y, b.width, b.height]
    }), id)
    for (const [i, x, y, w, h] of drawn) {
      // Its middle, where its name is, and inside each corner, on the
      // border of its group for some.
      for (const p of [pts[i], [x + 10, y + 11], [x + 1, y + 1], [x + w - 1, y + 1], [x + 1, y + h - 1], [x + w - 1, y + h - 1]]) {
        const [cx, cy] = await client(id, p)
        assert.equal(await page.evaluate(([x, y]) => document.elementFromPoint(x, y).getAttribute('data-hp-i'), [cx, cy]), String(i), `${id} row ${i} at ${p}: its native title`)
        await leave()
        assert.equal(await hover(id, p), rows[i].t, `${id} row ${i} at ${p}`)
      }
    }
  }
  await page.evaluate(() => document.addEventListener('htmx:plot:select', (e) => (window.last = [e.detail.x, e.detail.y, e.detail.series])))
  await page.mouse.click(...(await client('tm', [240, 170])))
  assert.deepEqual(await page.evaluate(() => window.last), ['Other', 'Cloud', 'Cloud'])
  await page.focus('#tm')
  for (const k of ['End', 'Enter']) await page.keyboard.press(k)
  assert.equal(await heading(), 'People, Other', 'the leaf without a tile')
  assert.deepEqual(await page.evaluate(() => window.last), ['Other', 'People', 'People'])
  noErrors()
})

test('a morph keeps a keyboard reader on the leaf with both keys, not on its namesake', async () => {
  await open('/leaves')
  await page.focus('#tm')
  for (const k of ['Home', 'ArrowDown', 'ArrowDown']) await page.keyboard.press(k)
  assert.equal(await heading(), 'Cloud, Other')
  await page.evaluate(() => {
    document.addEventListener('htmx:plot:select', (e) => (window.last = [e.detail.x, e.detail.y, e.detail.index]))
    document.addEventListener('htmx:after:swap', () => (window.swapped = true))
    htmx.trigger('#w', 'go')
  })
  await waitFor(page, () => window.swapped, null, { what: 'the swap' })
  await settle()
  assert.equal((await tipsOf('tm')).rows.length, 3)
  assert.equal(await heading(), 'Cloud, Other')
  await page.keyboard.press('Enter')
  assert.deepEqual(await page.evaluate(() => window.last), ['Other', 'Cloud', 0])
  noErrors()
})

test('a treemap table sets both columns of names at the left', async () => {
  await open('/leaves')
  const aligned = await page.evaluate(() => [...document.querySelectorAll('.hp-table tr')].map((tr) => [...tr.children].map((c) => getComputedStyle(c).textAlign[0]).join('')))
  assert.deepEqual([aligned[0], aligned[1], aligned.at(-1)], ['llrrr', 'llrrr', 'lrrr'])
  noErrors()
})

for (const path of ['/treemap', '/treemap-dark']) {
  test(`the names on the tiles have 4.5:1 on their wash (${path})`, async (t) => {
    await open(path)
    const got = await page.evaluate(() => {
      const rgb = (c) => {
        const cv = Object.assign(document.createElement('canvas'), { width: 1, height: 1 }).getContext('2d')
        cv.fillStyle = c
        cv.fillRect(0, 0, 1, 1)
        return [...cv.getImageData(0, 0, 1, 1).data].slice(0, 3)
      }
      const svg = document.getElementById('spend-treemap')
      const vars = getComputedStyle(svg)
      const surface = rgb(vars.getPropertyValue('--hp-surface'))
      const wash = +getComputedStyle(svg.querySelector('.hp-tile')).fillOpacity
      return {
        wash,
        surface,
        border: rgb(getComputedStyle(svg.querySelector('.hp-group')).stroke),
        gap: rgb(getComputedStyle(svg.querySelector('.hp-tile')).stroke),
        ink: ['.hp-tile-label', '.hp-group-label'].map((s) => getComputedStyle(svg.querySelector(s))).map((s) => [rgb(s.fill), s.stroke]),
        // Every slot's wash, blended over the surface.
        tiles: [1, 2, 3, 4, 5, 6, 7, 8].map((n) => rgb(vars.getPropertyValue('--hp-series-' + n)).map((v, i) => v * wash + surface[i] * (1 - wash))),
      }
    })
    assert.equal(got.wash, 0.3)
    assert.deepEqual([got.border, got.gap], [got.surface, got.surface], 'tiles and groups are parted in the surface color')
    for (const [ink, stroke] of got.ink) {
      assert.equal(stroke, 'none')
      const c = got.tiles.map((w) => contrast(ink, w))
      t.diagnostic(`names against slots 1 to 8: ${c.map((v) => v.toFixed(2)).join(' ')}`)
      assert.ok(c.every((v) => v >= 4.5), c.join())
    }
    await hover('spend-treemap', (await tipsOf('spend-treemap')).pts[0])
    await shot(page.locator('.row'), 'el' + path.replace('/', '-'))
    noErrors()
  })
}

// ---- The outline. ----

// strokes reads the outline over the active row of chart id: its strokes,
// the page's surface, and the slots' colors, as [r, g, b].
const strokes = (id) =>
  page.evaluate((id) => {
    const svg = document.getElementById(id)
    const rgb = (c) => {
      const cv = Object.assign(document.createElement('canvas'), { width: 1, height: 1 }).getContext('2d')
      cv.fillStyle = c
      cv.fillRect(0, 0, 1, 1)
      return [...cv.getImageData(0, 0, 1, 1).data].slice(0, 3)
    }
    const of = (sel) => rgb(getComputedStyle(svg.querySelector(sel)).stroke)
    const vars = getComputedStyle(svg)
    return {
      halo: of('.hp-halo'),
      focus: of('path.hp-focus'),
      slice: of('.hp-slice'),
      surface: rgb(vars.getPropertyValue('--hp-surface')),
      slots: [1, 2, 3, 4, 5, 6, 7, 8].map((n) => rgb(vars.getPropertyValue('--hp-series-' + n))),
      neutral: rgb(vars.getPropertyValue('--hp-text-muted')),
      d: [svg.querySelector('.hp-halo'), svg.querySelector('path.hp-focus')].map((e) => e.getAttribute('d')),
      target: svg.querySelector('[data-hp-i="0"]').getAttribute('d'),
      over: !!(svg.querySelector('.hp-halo').compareDocumentPosition(svg.querySelector('path.hp-focus')) & 4),
    }
  }, id)
const lum = (c) => c.map((v) => ((v /= 255), v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)).reduce((a, v, i) => a + v * [0.2126, 0.7152, 0.0722][i], 0)
const contrast = (a, b) => (Math.max(lum(a), lum(b)) + 0.05) / (Math.min(lum(a), lum(b)) + 0.05)

for (const path of ['/', '/dark']) {
  test(`the outline copies the slice over a halo in the surface color, and stands out on every slot (${path})`, async (t) => {
    await open(path)
    assert.equal(await hover('spend-pie', [384, 158]), 'Compute')
    const s = await strokes('spend-pie')
    assert.deepEqual(s.d, [s.target, s.target])
    assert.ok(s.over, 'the outline over the halo')
    assert.deepEqual(s.halo, s.surface)
    assert.deepEqual(s.slice, s.surface, 'slices are parted in the surface color')
    assert.ok(contrast(s.focus, s.halo) >= 3, `outline on halo ${contrast(s.focus, s.halo)}`)
    // On each slot the line or its halo is seen (WCAG 1.4.11).
    const seen = [...s.slots, s.neutral].map((c) => Math.max(contrast(s.focus, c), contrast(s.halo, c)))
    t.diagnostic(`outline or halo against slots 1 to 8 and Other: ${seen.map((v) => v.toFixed(2)).join(' ')}`)
    assert.ok(seen.every((v) => v >= 3), seen.join())
    await shot(page.locator('#spend-pie'), 'el-outline' + path.replace('/', '-'))
    noErrors()
  })
}

test('in forced colors slices stay parted and the outline is the system’s highlight', async () => {
  await page.emulateMedia({ forcedColors: 'active' })
  try {
    await open('/')
    await hover('spend-pie', [384, 158])
    const s = await strokes('spend-pie')
    const sys = await page.evaluate(() => {
      const out = {}
      for (const c of ['Canvas', 'Highlight']) {
        const cv = Object.assign(document.createElement('canvas'), { width: 1, height: 1 }).getContext('2d')
        cv.fillStyle = c
        cv.fillRect(0, 0, 1, 1)
        out[c] = [...cv.getImageData(0, 0, 1, 1).data].slice(0, 3)
      }
      return out
    })
    assert.deepEqual([s.slice, s.halo, s.focus], [sys.Canvas, sys.Canvas, sys.Highlight])
    await shot(page.locator('#spend-pie'), 'el-forced')
    await open('/treemap')
    const seps = await page.evaluate(() => ['.hp-tile', '.hp-group'].map((s) => getComputedStyle(document.querySelector(s)).stroke))
    const canvas = `rgb(${sys.Canvas.join(', ')})`
    assert.deepEqual(seps, [canvas, canvas], 'tiles and groups stay parted')
    await shot(page.locator('.row'), 'el-treemap-forced')
    noErrors()
  } finally {
    await page.emulateMedia({ forcedColors: 'none' })
  }
})

// ---- The tooltip. ----

test('a fast pointer never lands in the tooltip: the row under it is read, and a click there selects it', async () => {
  await open('/')
  // Up and to the right, where the tooltip goes, 16 and 24 px a frame.
  for (const step of [16, 24]) {
    const [x, y] = await client('spend-pie', [300, 260])
    await page.mouse.move(...OFF)
    await page.mouse.move(x, y)
    await settle()
    for (let k = 1; k <= 5; k++) {
      const p = [x + step * k, y - step * k]
      await page.mouse.move(...p)
      await settle()
      const want = await page.evaluate(([x, y]) => document.elementFromPoint(x, y)?.closest('[data-hp-i] ')?.querySelector('title').textContent.split(':')[0] ?? '', p)
      assert.equal(await heading(), want, `${step} px, step ${k}`)
      const n = await page.evaluate(() => window.sel.length)
      await page.mouse.click(...p)
      assert.deepEqual(await page.evaluate((n) => window.sel.slice(n).map((s) => s[1]), n), want ? [want] : [], `${step} px, click ${k}`)
    }
  }
  noErrors()
})

// ---- Touch and keys. ----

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

test('touch: a sideways scrub follows the finger through the cells it is captured from, without scrolling', async () => {
  await open('/')
  const pts = []
  for (let c = 0; c < 12; c++) pts.push(await client('hm', [24 * c + 12, 36]))
  await page.evaluate(() => (window.ev = []))
  const seen = await touch(pts)
  assert.equal(seen[0], 'C0 R1')
  assert.equal(seen.at(-1), 'C11 R1')
  assert.ok(new Set(seen).size >= 10, seen.join())
  const { ev, scroll } = await page.evaluate(() => ({ ev: window.ev, scroll: scrollY }))
  assert.ok(!ev.some(([t]) => t === 'pointercancel') && scroll === 0)
  assert.deepEqual([...new Set(ev.filter(([t]) => t === 'pointermove').map(([, id]) => id))], ['hm-e-12'], 'every move goes to the pressed cell')
  noErrors()
})

test('touch: a vertical drag over a chart scrolls the page and hides the tooltip', async () => {
  await open('/')
  const pts = []
  for (let k = 0; k <= 10; k++) pts.push(await client('rb', [150, 130 - 14 * k]))
  const seen = await touch(pts)
  assert.equal(seen[0], 'D')
  await waitFor(page, () => scrollY > 0, null, { what: 'the page to scroll' })
  assert.equal(await heading(), '')
  noErrors()
})

test('touch: the first tap shows a slice and the second selects it, with the tooltip clear of the finger', async () => {
  await open('/')
  const p = await client('spend-pie', [400, 200])
  assert.deepEqual(await touch([p]), ['Compute'])
  assert.deepEqual(await page.evaluate(() => window.sel), [])
  const tip = await page.evaluate(() => document.querySelector('.hp-tip').getBoundingClientRect().toJSON())
  assert.ok(p[0] < tip.left || p[0] > tip.right || p[1] < tip.top || p[1] > tip.bottom, JSON.stringify([p, tip]))
  await touch([p])
  assert.deepEqual(await page.evaluate(() => window.sel), [['spend-pie', 'Compute', 'Compute']])
  noErrors()
})

test('keys step through the slices, and past the last one the page scrolls', async () => {
  await open('/')
  await page.focus('#pi')
  const read = []
  for (let i = 0; i < 5; i++) {
    await page.keyboard.press('ArrowDown')
    read.push(await page.evaluate(() => document.querySelector('.hp-live').textContent.split(':')[0]))
  }
  assert.deepEqual(read, ['Search', 'Direct', '<b>&"', 'Gone', 'Other'])
  assert.equal(await page.evaluate(() => scrollY), 0)
  await page.keyboard.press('ArrowDown')
  await waitFor(page, () => scrollY > 0, null, { what: 'the page to scroll' })
  noErrors()
})

test('slices the page hides are passed over by the pointer, the keys and the tab stop', async () => {
  await open('/')
  const tabindex = () => page.getAttribute('#spend-pie', 'tabindex')
  /** hide applies css to the page (none: takes it back), and clicks beside the charts, after which the client reads the page again. */
  const hide = async (css) => {
    // (A constructed sheet, which the page's strict style-src allows.)
    await page.evaluate((css) => {
      const sheet = new CSSStyleSheet()
      sheet.replaceSync(css)
      document.adoptedStyleSheets = [sheet]
    }, css)
    await page.mouse.click(...OFF)
    await settle()
  }
  const { pts, rows } = await tipsOf('spend-pie')
  // By its group, and by the target alone.
  for (const css of ['#spend-pie g.hp-s2{display:none}', '#spend-pie [data-hp-i="1"]{visibility:hidden}']) {
    await hide(css)
    assert.equal(await hover('spend-pie', pts[1]), '', css)
    await page.focus('#spend-pie')
    const read = []
    for (const key of ['Home', 'ArrowRight', 'ArrowUp']) {
      await page.keyboard.press(key)
      read.push(await page.evaluate(() => document.querySelector('.hp-live').textContent.split(':')[0]))
    }
    assert.deepEqual(read, [rows[0].t, rows[2].t, rows[0].t], css)
    assert.equal(await tabindex(), '0')
  }
  await hide('#spend-pie g.hp-series{display:none}')
  assert.equal(await tabindex(), '-1', 'nothing left to step through')
  await hide('')
  assert.equal(await tabindex(), '0')
  noErrors()
})

// ---- Swaps under a resting pointer: the tiles' border passes it. ----

/** swap rests the pointer on tile B, swaps in a frame where tile A is there, and samples the tooltip's heading every frame for ms. */
async function swap(path, ms) {
  await open(path)
  assert.equal(await hover('tl', [150, 100]), 'Tile B')
  return page.evaluate(
    (ms) =>
      new Promise((done) => {
        const seen = []
        const end = performance.now() + ms
        const tick = () => {
          const tip = document.querySelector('.hp-tip')
          const h = tip.style.display === '' ? tip.querySelector('.hp-tip-t').textContent : ''
          if (seen.at(-1) !== h) seen.push(h)
          if (performance.now() < end) requestAnimationFrame(tick)
          else done(seen)
        }
        tick() // before the trigger: the swap can be done by the next frame
        htmx.trigger('#w', 'go')
      }),
    ms,
  )
}

for (const name of ['snap', 'anim', 'vt', 'vt-anim']) {
  test(`a swap under a resting pointer reads the new row there, and never blinks (${name})`, async () => {
    assert.deepEqual(await swap('/' + name, 1500), ['Tile B', 'Tile A'])
    const d = await page.evaluate(() => document.querySelector('#tl path.hp-focus').getAttribute('d'))
    assert.equal(d, rect(0, 0, 200, 200), 'the outline is the new frame’s')
    noErrors()
  })
}

for (const motion of ['no-preference', 'reduce']) {
  test(`a treemap's tiles glide to their new places, unless motion is reduced (${motion})`, async () => {
    await page.emulateMedia({ reducedMotion: motion })
    try {
      await open('/glide')
      // The x of the edge Compute and Storage share, from each, per frame.
      const r = await page.evaluate(
        () =>
          new Promise((done) => {
            const [a, b] = document.querySelectorAll('#tm .hp-tile')
            const nums = (e) => getComputedStyle(e).d.match(/-?[\d.]+/g).map(Number)
            const seen = []
            let end = 0
            document.addEventListener('htmx:after:swap', () => (end ||= performance.now() + 700))
            const tick = (now) => {
              // Compute's right edge is its largest x, Storage's left its first.
              seen.push([nums(a)[2], nums(b)[0]])
              if (end && now > end) done({ seen, same: a.isConnected && b.isConnected })
              else requestAnimationFrame(tick)
            }
            tick(0) // before the trigger: the swap can be done by the next frame
            htmx.trigger('#w', 'go')
          }),
      )
      assert.ok(r.same, 'the morph keeps the tiles')
      assert.deepEqual(r.seen.at(0), [180, 180])
      assert.deepEqual(r.seen.at(-1), [120, 120])
      const between = r.seen.filter(([x]) => x > 121 && x < 179)
      if (motion === 'reduce') assert.equal(between.length, 0, 'a tile moved under reduced motion')
      else assert.ok(between.length > 0, 'no frame between the two places')
      for (const [x, y] of r.seen) assert.ok(Math.abs(x - y) < 0.01, `the shared edge parted: ${x} and ${y}`)
      noErrors()
    } finally {
      await page.emulateMedia({ reducedMotion: 'no-preference' })
    }
  })
}

test('polls under a resting pointer never leave a frame without the outline', async () => {
  await open('/poll')
  await hover('spend-pie', [384, 158])
  const r = await page.evaluate(
    () =>
      new Promise((done) => {
        let bare = 0
        let swaps = 0
        const first = document.getElementById('spend-pie').querySelector('[data-hp-i]')
        document.addEventListener('htmx:after:swap', () => swaps++)
        const tick = () => {
          for (const c of ['.hp-halo', '.hp-focus']) if (document.querySelector('#spend-pie ' + c)?.getAttribute('visibility') !== 'visible') bare++
          if (swaps < 4) requestAnimationFrame(tick)
          else done({ bare, same: first.isConnected })
        }
        requestAnimationFrame(tick)
      }),
  )
  assert.deepEqual(r, { bare: 0, same: true })
  noErrors()
})
