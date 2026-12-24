// Radars and unit charts (spec/spec.md §3.5.1) in a real browser, with the
// reference server's goldens and the radar-el and units-el fixtures: the
// spokes' wedges and the rows' bands by pointer, native title and table;
// which series a click names where outlines cross, on a wash, on an icon
// and between icons; the arrow keys and the announcement, values that are
// missing included; a morph with other values under the pointer; the marks
// in forced colors; a phone's width in the font the server measures by; and the
// released client that does not know hover mode el (spec §2.3).
//
// Run with `npm run test:browser` (see harness.mjs).
import { after, before, test } from 'node:test'
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { cleanup, fixture, launch, shot, startStatic, waitFor } from './harness.mjs'

after(cleanup)

const root = new URL('../../', import.meta.url)
const golden = (name) => readFileSync(new URL(`plot/testdata/${name}.svg`, root), 'utf8')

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
const old = released('hx-plot.js')

// The next frame of each fixture, as the server would draw it. In the radar
// 2026's Speed falls from 65 to 33, and its Range, missing until now, stays
// missing; among the units a person joins Design and Support's men leave.
const swapAll = (s, pairs) =>
  pairs.reduce((s, [a, b]) => {
    assert.ok(s.includes(a), `the fixture holds ${a}`)
    return s.replaceAll(a, b)
  }, s)
const RADAR = fixture('radar-el/chart.svg')
const RADAR2 = swapAll(RADAR, [['L160,78.55L', 'L160,108.31L'], ['cy="78.55"', 'cy="108.31"'], ['2026 65', '2026 33'], ['Speed: 65', 'Speed: 33'], ['"2026","65"', '"2026","33"']])
const UNITS = fixture('units-el/chart.svg')
const lastPerson = /( d="M80\.59,153\.07[^"]*")( fill="currentColor"><title>Men · Support: )12 people/
assert.match(UNITS, lastPerson)
const UNITS2 = swapAll(UNITS.replace(lastPerson, '$20 people'), [['Men 12 people', 'Men 0 people'], ['"Men","12 people"', '"Men","0 people"']])

const CSS = '.row{display:flex;flex-wrap:wrap;gap:24px;padding:60px 24px 24px;align-items:flex-start}[data-theme=dark]{background:#1a1a19}body.phone{margin:0}'
const REC = `window.sel = []
document.addEventListener('htmx:plot:select', (e) => window.sel.push([e.detail.chart, e.detail.x, e.detail.series]))`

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
  file('/rd.css', 'text/css', CSS)
  file('/rd.js', 'text/javascript', REC)
  const html = (body, { theme = 'light', client = '', cls = '' } = {}) =>
    `<!doctype html><html lang="en" data-theme="${theme}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>hx-plot test</title><link rel="stylesheet" href="/plot.css">` +
    `<link rel="stylesheet" href="/rd.css"><script src="/htmx.js"></script><script src="${client}/hx-plot.js"></script><script src="/rd.js"></script></head><body class="${cls}">${body}</body></html>`
  const all =
    `<div class="row">${golden('radar')}${golden('radar_fill')}${RADAR}${golden('units')}${golden('units_raised')}${UNITS}</div>` +
    fixture('radar-el/table.html') +
    fixture('units-el/table.html')
  for (const theme of ['light', 'dark']) server.page('/' + theme, html(all, { theme }))
  server.page('/swap', html(['ra', 'un'].map((id) => `<div id="w-${id}" hx-get="/next-${id}" hx-trigger="go" hx-swap="innerMorph">${id === 'ra' ? RADAR : UNITS}</div>`).join('')))
  server.frames('/next-ra', [RADAR2])
  server.frames('/next-un', [UNITS2])
  server.page('/phone', html([RADAR, golden('radar_fill'), golden('radar_empty'), UNITS, golden('units_raised'), golden('units_empty')].join(''), { cls: 'phone' }))
  if (old) {
    file('/old/hx-plot.js', 'text/javascript', old)
    server.page('/old', html(all, { client: '/old' }))
  }
  browser = await launch(server.url)
  page = browser.page
})

const settle = () => page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))))
async function open(path) {
  await page.goto(server.url + path)
  await waitFor(page, () => window.htmx && document.querySelector('svg.hp'), null, { what: 'the page' })
  await page.mouse.move(1275, 895)
  await settle()
}
/** client scrolls chart id into view and maps its viewBox point to client coordinates. */
const client = (id, [x, y]) =>
  page.evaluate(
    ([id, x, y]) => {
      const svg = document.getElementById(id)
      svg.scrollIntoView({ block: 'nearest' })
      const p = new DOMPoint(x, y).matrixTransform(svg.getScreenCTM())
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
async function hover(id, p) {
  await page.mouse.move(...(await client(id, p)))
  await settle()
  return tip()
}
const tipsOf = (id) => page.evaluate((id) => JSON.parse(document.querySelector(`#${id} metadata.hp-tips`).textContent), id)
const live = () => page.evaluate(() => document.querySelector('[role=status]')?.textContent ?? '')
const reading = (r, none = '–') => `${r.t}: ` + r.v.map(([, name, v]) => `${name} ${v === '–' ? none : v}`).join(', ')
const noErrors = () => assert.deepEqual(browser.errors.splice(0).map((e) => e.message), [], 'page errors')
/** at is the point r px from the center of the radar-el fixture, a degrees clockwise from 12 o'clock. */
const at = (r, a) => [160 + r * Math.sin((a * Math.PI) / 180), 139 - r * Math.cos((a * Math.PI) / 180)]

test('the pointer reads every series on the nearest spoke, from the center to just past the rim', async () => {
  await open('/light')
  const { rows } = await tipsOf('ra')
  const table = await page.evaluate(() => [...document.querySelectorAll('#ra-table tbody tr')].map((tr) => [...tr.children].map((c) => c.textContent)))
  for (const [i, r] of rows.entries()) {
    // Close to the center, on the rim, beside the spoke on either side.
    for (const p of [at(5, 72 * i), at(93, 72 * i), at(99, 72 * i), at(60, 72 * i - 33), at(60, 72 * i + 33)]) {
      assert.equal(await hover('ra', p), reading(r), `at ${p}`)
    }
    const wedge = await page.evaluate((i) => document.querySelector(`#ra [data-hp-i="${i}"] > title`).textContent, i)
    assert.equal(wedge, reading(r, 'no data'))
    assert.deepEqual(table[i], [r.t, ...r.v.map(([, , v]) => (v === '–' ? '– no data' : v))])
  }
  assert.equal(await hover('ra', at(106, 0)), '', 'past the reach of the wedges')
  assert.equal(await hover('ra', [5, 235]), '', 'in the corner')
  noErrors()
})

test('a click names the topmost outline or dot under it, and no series on a wash or beside the outlines', async () => {
  await open('/light')
  // In the fixture 2026 lies over 2025 and is washed. The outlines cross
  // between Speed and Power, and between Comfort and Price.
  const [cross, own] = await page.evaluate(() => {
    const [a, b] = [...document.querySelectorAll('#ra path.hp-radar')]
    const pts = (p) => Array.from({ length: 2001 }, (_, i) => p.getPointAtLength((i / 2000) * p.getTotalLength()))
    const [pa, pb] = [pts(a), pts(b)]
    const gap = (p, qs) => Math.min(...qs.map((q) => Math.hypot(p.x - q.x, p.y - q.y)))
    const hit = pa.reduce((m, p) => (gap(p, pb) < gap(m, pb) ? p : m))
    // The middle of 2025's edge from Power to Range, where 2026 is broken.
    return [[hit.x, hit.y], [(208.65 + 199.36) / 2, (123.19 + 193.17) / 2]]
  })
  const clicks = [
    [cross, '2026'], // both outlines: the later one is on top
    [own, '2025'],
    [[160, 64.6], '2025'], // its dot at Speed
    [[160, 78.55], '2026'],
    [at(20, 0), ''], // inside both: the wash lets the pointer through
    [at(20, 216), ''],
    [at(90, 144), ''], // outside both
  ]
  for (const [p, series] of clicks) {
    await page.evaluate(() => (window.sel = []))
    const read = await hover('ra', p)
    await page.mouse.click(...(await client('ra', p)))
    const [[chart, x, s]] = await page.evaluate(() => window.sel)
    assert.deepEqual([chart, s], ['ra', series], `a click at ${p}`)
    assert.equal(read.split(':')[0], x, 'the click is on the spoke the tooltip reads')
  }
  noErrors()
})

test('a unit chart reads the row under the pointer, and a click on an icon names its series', async () => {
  await open('/light')
  const { rows } = await tipsOf('un')
  for (const [i, r] of rows.entries()) {
    for (const x of [76, 200, 318]) assert.equal(await hover('un', [x, 51.67 + 51.33 * i]), reading(r))
  }
  assert.equal(await hover('un', [40, 51]), '', 'on the names')
  const clicks = [
    [[82, 55], 'Engineering', 'Women'],
    [[172, 55], 'Engineering', 'Men'],
    [[91, 55], 'Engineering', ''], // between two icons
    [[82, 106], 'Design', 'Men'], // 3 women are no icon, so the men come first
    [[300, 155], 'Support', ''],
  ]
  for (const [p, x, series] of clicks) {
    await page.evaluate(() => (window.sel = []))
    await page.mouse.click(...(await client('un', p)))
    assert.deepEqual(await page.evaluate(() => window.sel), [['un', x, series]], `a click at ${p}`)
  }
  // What the icons show is what the words say, rounded to tens: halves up.
  const shown = await page.evaluate(() => [...document.querySelectorAll('#un path.hp-units')].map((p) => [p.querySelector('title').textContent, (p.getAttribute('d') ?? '').split('Z').length - 1]))
  assert.deepEqual(shown, [
    ['Women · Engineering: 37 people', 4],
    ['Women · Design: 3 people', 0],
    ['Women · Support: no data', 0],
    ['Men · Engineering: 52 people', 5],
    ['Men · Design: 35 people', 4],
    ['Men · Support: 12 people', 1],
  ])
  noErrors()
})

test('the arrow keys go around the spokes and down the rows, and say what has no data', async () => {
  await open('/light')
  for (const id of ['ra', 'un']) {
    const { rows } = await tipsOf(id)
    await page.evaluate((id) => {
      window.sel = []
      document.getElementById(id).focus()
    }, id)
    for (const r of rows) {
      await page.keyboard.press('ArrowRight')
      await settle()
      assert.equal(await live(), reading(r, 'no data'))
      assert.equal(await tip(), reading(r))
    }
    await page.keyboard.press('Home')
    await page.keyboard.press('ArrowDown')
    await settle()
    assert.equal(await live(), reading(rows[1], 'no data'))
    // The ring is on the wedge or the band.
    const [ring, target] = await page.evaluate((id) => ['path.hp-focus', '[data-hp-i="1"]'].map((s) => document.querySelector(`#${id} ${s}`).getAttribute('d')), id)
    assert.equal(ring, target)
    await page.keyboard.press('Enter')
    assert.deepEqual(await page.evaluate(() => window.sel), [[id, rows[1].k, '']])
  }
  noErrors()
})

test('a morph with other values keeps the targets and reads the new values under the pointer', async () => {
  await open('/swap')
  await page.evaluate(() => (window.was = ['ra', 'un'].flatMap((id) => [...document.querySelectorAll(`#${id} [data-hp-i], #${id} .hp-series`)])))
  const swap = async (id) => {
    await page.evaluate((id) => {
      window.done = false
      document.addEventListener('htmx:after:settle', () => (window.done = true), { once: true })
      htmx.trigger('#w-' + id, 'go')
    }, id)
    await waitFor(page, () => window.done, null, { what: 'the swap' })
    await settle()
  }
  assert.equal(await hover('ra', at(60, 5)), 'Speed: 2025 80, 2026 65')
  await swap('ra')
  assert.equal(await tip(), 'Speed: 2025 80, 2026 33')
  // CSS moves the outline and its dot there together.
  await waitFor(page, () => getComputedStyle(document.querySelectorAll('#ra .hp-s2 circle')[0]).cy === '108.31px', null, { what: 'the dot at its new value' })
  assert.match(await page.evaluate(() => getComputedStyle(document.querySelector('#ra .hp-s2 .hp-radar')).d), /160[ ,]108\.31/)

  await page.evaluate(() => document.getElementById('un').focus())
  await page.keyboard.press('End')
  await settle()
  assert.equal(await live(), 'Support: Women no data, Men 12 people')
  await swap('un')
  assert.equal(await tip(), 'Support: Women –, Men 0 people')
  assert.equal(await page.evaluate(() => document.querySelector('#un .hp-s2 path:last-of-type').hasAttribute('d')), false, 'the last icon left')
  assert.ok(await page.evaluate(() => window.was.length === 12 && window.was.every((e) => e.isConnected)), 'every target and series is the same element')
  noErrors()
})

test('icons keep their shape while they move and grow, though they are made of arcs', async () => {
  await open('/swap')
  const [from, mid, to] = await page.evaluate(() => {
    const p = document.querySelector('#un .hp-s2 path.hp-units')
    const nums = (d) => d.match(/-?[\d.]+/g).map(Number)
    // Every icon half as large again, 20 to the right and 10 up; its arcs'
    // flags stay (spec §3.5.1).
    const x = (v) => +v * 1.5 + 20
    const y = (v) => +v * 1.5 - 10
    const d = p.getAttribute('d')
    const next = d
      .replace(/A([\d.]+),([\d.]+),0,(\d),(\d),([\d.]+),([\d.]+)/g, (_, rx, ry, l, s, a, b) => `a${rx * 1.5},${ry * 1.5},0,${l},${s},${x(a)},${y(b)}`)
      .replace(/M([\d.]+),([\d.]+)/g, (_, a, b) => `M${x(a)},${y(b)}`)
      .replace(/H([\d.]+)/g, (_, a) => `H${x(a)}`)
      .replace(/V([\d.]+)/g, (_, b) => `V${y(b)}`)
      .replaceAll('a', 'A')
    p.getBoundingClientRect()
    p.setAttribute('d', next)
    p.getBoundingClientRect()
    const t = p.getAnimations().find((a) => a.transitionProperty === 'd')
    t.pause()
    t.currentTime = 100
    return [nums(d), nums(getComputedStyle(p).d), nums(next)]
  })
  const k = (mid[0] - from[0]) / (to[0] - from[0])
  assert.ok(k > 0.1 && k < 0.9, `on its way: ${k}`)
  // Every coordinate and radius is as far as the first, so each frame is the
  // icon itself, moved and enlarged.
  assert.equal(mid.length, from.length)
  mid.forEach((v, i) => assert.ok(Math.abs(v - (from[i] + (to[i] - from[i]) * k)) < 0.02, `number ${i}: ${v}`))
  noErrors()
})

for (const scheme of ['light', 'dark']) {
  test(`in forced colors every outline, icon and legend key shows on the canvas (${scheme})`, async () => {
    await page.emulateMedia({ forcedColors: 'active', colorScheme: scheme })
    try {
      await open('/' + scheme)
      const got = await page.evaluate(() => {
        const cv = Object.assign(document.createElement('canvas'), { width: 1, height: 1 }).getContext('2d')
        const rgb = (c) => {
          cv.clearRect(0, 0, 1, 1)
          cv.fillStyle = c
          cv.fillRect(0, 0, 1, 1)
          return [...cv.getImageData(0, 0, 1, 1).data].slice(0, 3)
        }
        const all = (sel, prop) => [...document.querySelectorAll(sel)].map((e) => rgb(getComputedStyle(e)[prop]))
        return {
          canvas: rgb('Canvas'),
          outlines: all('#ra .hp-radar', 'stroke'),
          lineKeys: all('#ra line.hp-key', 'stroke'),
          icons: all('#un .hp-series path[d]', 'fill'),
          iconKeys: all('#un path.hp-key', 'fill'),
          rings: all('#ra .hp-grid path, #ra .hp-spoke', 'stroke'),
          ringOpacity: Number(getComputedStyle(document.querySelector('#ra .hp-spoke')).strokeOpacity),
        }
      })
      const lum = (c) => c.map((v) => ((v /= 255), v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)).reduce((a, v, i) => a + v * [0.2126, 0.7152, 0.0722][i], 0)
      const contrast = (a, b) => (Math.max(lum(a), lum(b)) + 0.05) / (Math.min(lum(a), lum(b)) + 0.05)
      // 2.88 is the light palette's second slot on white (DESIGN.md,
      // "Default theme tokens"); forced colors leave a mark its slot, as in every chart.
      for (const c of [...got.outlines, ...got.icons, ...got.iconKeys]) assert.ok(Number(contrast(c, got.canvas).toFixed(2)) >= 2.88, `${c} on ${got.canvas}`)
      assert.deepEqual(got.lineKeys, got.outlines, 'the legend keys are the outlines’ colors')
      assert.notDeepEqual(got.outlines[0], got.outlines[1])
      // Women's icons, then Men's, then the key of what an icon stands for.
      assert.deepEqual(got.icons, [got.iconKeys[0], got.iconKeys[1], got.iconKeys[1], got.iconKeys[1]])
      assert.equal(new Set(got.iconKeys.map(String)).size, 3)
      assert.ok(got.rings.every((c) => String(c) !== String(got.canvas)))
      await shot(page.locator('.row'), 'radar-units-forced-' + scheme)
      noErrors()
    } finally {
      await page.emulateMedia({ forcedColors: 'none', colorScheme: null })
    }
  })
}

test('on a phone no name is cut off or touches another, and the whole tooltip is on screen', async () => {
  await page.setViewportSize({ width: 340, height: 640 })
  try {
    await open('/phone')
    // The names are checked in the font the server measures by, since the
    // system's differs from machine to machine.
    const got = await page.evaluate(() => {
      const sheet = new CSSStyleSheet()
      sheet.replaceSync('.hp{font-family:Arial,"Liberation Sans",Helvetica,sans-serif}')
      document.adoptedStyleSheets = [sheet]
      const names = [...document.querySelectorAll('svg.hp')].map((svg) => {
        const box = svg.getBoundingClientRect()
        const texts = [...svg.querySelectorAll('.hp-tick, .hp-legend-label')].map((e) => [e.textContent, e.getBoundingClientRect()])
        const bad = texts.filter(([, a]) => a.left < box.left - 0.5 || a.right > box.right + 0.5 || a.top < box.top - 0.5 || a.bottom > box.bottom + 0.5).map(([t]) => t)
        texts.forEach(([t, a], i) =>
          texts.slice(i + 1).forEach(([u, b]) => {
            if (a.left < b.right && b.left < a.right && a.top < b.bottom - 1 && b.top < a.bottom - 1) bad.push(`${t} × ${u}`)
          }),
        )
        return [svg.id, texts.length > 1, bad]
      })
      document.adoptedStyleSheets = []
      return names
    })
    assert.deepEqual(got, ['ra', 'fill-radar', 'radar-empty', 'un', 'raised-units', 'units-empty'].map((id) => [id, true, []]))
    assert.ok((await page.evaluate(() => document.documentElement.scrollWidth)) <= 340, 'the page does not scroll sideways')
    for (const id of ['ra', 'fill-radar', 'un', 'raised-units']) {
      const { pts, rows } = await tipsOf(id)
      for (const [i, p] of pts.entries()) {
        assert.equal(await hover(id, p), reading(rows[i]))
        const t = await page.evaluate(() => document.querySelector('.hp-tip').getBoundingClientRect().toJSON())
        assert.ok(t.left >= 0 && t.right <= 340, `the tooltip is cut off: ${t.left} to ${t.right}`)
      }
    }
    noErrors()
  } finally {
    await page.setViewportSize({ width: 1280, height: 900 })
  }
})

test(`the ${RELEASED} client leaves both as they are: the values in native titles and tables, and none that is wrong`, { skip: !old && `no ${RELEASED} in this checkout` }, async () => {
  await open('/old')
  assert.ok(await page.evaluate(() => window.hyperplot), 'the old client runs')
  for (const id of ['ra', 'un']) {
    const { pts, rows } = await tipsOf(id)
    for (const [i, r] of rows.entries()) {
      // Off the marks, where the spoke's or the row's own title is.
      const p = id === 'ra' ? at(97, 72 * i + 20) : [310, pts[i][1]]
      assert.equal(await hover(id, p), '')
      assert.equal(await page.evaluate(([x, y]) => document.elementFromPoint(x, y).querySelector('title')?.textContent, await client(id, p)), reading(r, 'no data'))
      await page.mouse.click(...(await client(id, p)))
    }
    await page.evaluate((id) => document.getElementById(id).focus({ preventScroll: true }), id)
    for (const k of ['ArrowRight', 'End', 'Enter']) await page.keyboard.press(k)
    await settle()
    assert.deepEqual([await live(), await page.evaluate(() => window.sel)], ['', []], 'no key or click reads or selects')
  }
  noErrors()
})
