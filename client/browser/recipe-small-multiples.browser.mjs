// The small-multiples recipe in a real browser
// (examples/recipes/small-multiples): four panels that plot.Align set on the
// same axes, in one polling element, inside one hx-plot:brush. These tests
// prove what the server's own tests cannot see:
//
//   - the panels' plots have one size and line up on the page, in two
//     columns and in the one of a phone, where no panel is wider than the
//     screen;
//   - when the US batch job outgrows the shared y axis, a poll moves it in
//     every panel at once, and every svg stays the element it was;
//   - each panel announces its own data, and keeps its own table open while
//     the polls go on;
//   - one drag, in any panel, zooms them all to one range, Back undoes it,
//     and a range with no data in one panel leaves the others theirs;
//   - the page's legend has the lines' colors, light and dark.
//
// Run with `npm run test:browser` (see harness.mjs), or alone:
// node --test --test-concurrency=1 --test-timeout=180000 browser/recipe-small-multiples.browser.mjs
import { after, before, test } from 'node:test'
import assert from 'node:assert/strict'
import { buildGo, cleanup, launch, shot, startServer, waitFor } from './harness.mjs'

const PKG = './examples/recipes/small-multiples'
const IDS = ['spend-eu', 'spend-us', 'spend-apac', 'spend-latam']

const servers = []
let bins
let browser
let page

// serve starts the recipe with its clock at now.
async function serve(now, speed) {
  const s = await startServer(bins.bin(PKG), ['-addr', '127.0.0.1:0', '-utc', '-now', now, '-speed', String(speed)], { name: 'small-multiples' })
  servers.push(s)
  return s.url
}

before(async () => {
  bins = buildGo([PKG])
  browser = await launch('http://127.0.0.1')
  page = browser.page
})

after(async () => {
  await browser?.close()
  for (const s of servers) await s.stop()
  await cleanup()
})

// panels reads the panels as they stand on the page: the plot's box in CSS
// px, the geometry attributes, and what the reader sees of the axis.
const panels = () =>
  page.evaluate(() =>
    [...document.querySelectorAll('#panels svg.hp')].map((svg) => {
      const box = svg.getBoundingClientRect()
      const [x0, y0, x1, y1] = svg.getAttribute('data-hp-plot').split(' ').map(Number)
      const k = box.width / svg.viewBox.baseVal.width
      return {
        id: svg.id, x: svg.getAttribute('data-hp-x'), y: svg.getAttribute('data-hp-y'),
        left: box.left + x0 * k, right: box.left + x1 * k, top: box.top + y0 * k, height: (y1 - y0) * k,
        svg: { left: box.left, right: box.right },
      }
    }))

const near = (a, b, what) => assert.ok(Math.abs(a - b) < 0.6, `${what}: ${a} and ${b}`)

// together checks that every panel is there on the same axes, and returns
// them.
async function together(what) {
  const list = await panels()
  assert.deepEqual(list.map((p) => p.id), IDS, what)
  for (const p of list) {
    assert.equal(p.x, list[0].x, `${what}: ${p.id} x`)
    assert.equal(p.y, list[0].y, `${what}: ${p.id} y`)
    near(p.right - p.left, list[0].right - list[0].left, `${what}: ${p.id} width`)
    near(p.height, list[0].height, `${what}: ${p.id} height`)
  }
  return list
}

// drag brushes panel id between two fractions of its plot's width.
async function drag(id, from, to) {
  const p = (await panels()).find((p) => p.id === id)
  const y = p.top + p.height / 2
  await page.mouse.move(p.left + (p.right - p.left) * from, y)
  await page.mouse.down()
  await page.mouse.move(p.left + (p.right - p.left) * to, y, { steps: 8 })
  await page.mouse.up()
}

const clean = () => assert.deepEqual(browser.errors.map(String), [], 'errors on the page')

test('the plots line up in two columns, and in one on a phone', async () => {
  await page.goto((await serve('2026-03-03T14:20:00Z', 1)) + '/')
  const wide = await together('wide')
  near(wide[0].top, wide[1].top, 'the first row')
  near(wide[2].top, wide[3].top, 'the second row')
  near(wide[0].left, wide[2].left, 'the first column')
  near(wide[1].left, wide[3].left, 'the second column')
  assert.ok(wide[1].left > wide[0].right, 'two columns')
  await shot(page, 'small-multiples')

  const size = page.viewportSize()
  try {
    await page.setViewportSize({ width: 360, height: 740 })
    const phone = await together('phone')
    for (const p of phone) {
      near(p.left, phone[0].left, 'one column')
      assert.ok(p.svg.left >= 0 && p.svg.right <= 360, `${p.id} fits the screen: ${p.svg.left} to ${p.svg.right}`)
    }
    assert.ok(phone[1].top > phone[0].top + phone[0].height, 'one under the other')
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true, 'no sideways scrolling')
    await shot(page, 'small-multiples-phone')
  } finally {
    await page.setViewportSize(size)
  }
  clean()
})

test('the legend of the page has the colors of the lines, light and dark', async () => {
  for (const scheme of ['light', 'dark']) {
    await page.emulateMedia({ colorScheme: scheme })
    const [keys, lines] = await page.evaluate(() => [
      Object.fromEntries([...document.querySelectorAll('.legend li')].map((li) => [li.textContent.trim(), getComputedStyle(li.querySelector('.hp-key')).backgroundColor])),
      [...document.querySelectorAll('#panels .hp-series')].map((g) => [g.getAttribute('data-hp-series'), getComputedStyle(g).color]),
    ])
    assert.deepEqual(Object.keys(keys), ['Compute', 'Storage', 'Network'])
    assert.equal(new Set(Object.values(keys)).size, 3)
    assert.equal(lines.length, 11, 'LATAM has no Network')
    for (const [name, color] of lines) assert.equal(color, keys[name], `${scheme}: ${name}`)
  }
  await page.emulateMedia({ colorScheme: null })
})

test('each panel announces its own data, and shows its own table', async () => {
  const names = await page.evaluate(() => [...document.querySelectorAll('#panels svg.hp')].map((svg) => [
    document.getElementById(svg.getAttribute('aria-labelledby')).textContent,
    document.getElementById(svg.getAttribute('aria-describedby')).textContent,
  ]))
  assert.deepEqual(names.map((n) => n[0]), ['Spend, EU', 'Spend, US', 'Spend, APAC', 'Spend, LATAM'])
  names.forEach((n, i) => assert.match(n[1], new RegExp(`^Panel ${i + 1} of 4; `)))

  // The last point of each panel: one instant, each panel's own values, as
  // its own table has them.
  const read = {}
  for (const id of IDS) {
    await page.focus('#' + id)
    await page.keyboard.press('End')
    read[id] = await waitFor(page, ({ id, before }) => {
      const s = [...document.querySelectorAll('[role="status"]')].map((e) => e.textContent).find((s) => /^Mar 3/.test(s))
      return document.activeElement.id === id && s && !before.includes(s) && s
    }, { id, before: Object.values(read) }, { what: `the reading of ${id}` })
    const row = await page.evaluate((id) => {
      const table = document.getElementById(id + '-table')
      const heads = [...table.querySelectorAll('thead th')].slice(1).map((th) => th.textContent)
      const cells = [...table.querySelector('tbody tr:last-child').children].map((c) => c.textContent)
      return `${cells[0]}: ${heads.map((h, i) => `${h} ${cells[i + 1]}`).join(', ')}`
    }, id)
    assert.equal(read[id], row, id)
  }
  assert.equal(new Set(Object.values(read).map((s) => s.split(': ')[0])).size, 1, 'one instant in all of them')
  assert.doesNotMatch(read['spend-latam'], /Network/)
  clean()
})

test('one drag in any panel zooms all of them, and Back undoes it', async () => {
  const whole = (await together('live'))[0].x
  // The third panel, over APAC's own gap (14:10 to 14:18 of 13:50 to 14:20).
  await drag('spend-apac', 0.72, 0.9)
  const zoomed = await waitFor(page, (whole) => {
    const x = [...document.querySelectorAll('#panels svg.hp')].map((s) => s.getAttribute('data-hp-x'))
    return x.length === 4 && x[0] !== whole && x.every((v) => v === x[0]) && location.search.includes('from=') && x[0]
  }, whole, { what: 'four zoomed panels' })
  await together('zoomed')
  const [, a, b] = zoomed.split(' ').map(Number)
  assert.ok(b - a > 4 * 60e3 && b - a < 7 * 60e3, `a range of ${(b - a) / 60e3} minutes`)
  const drawn = () => page.evaluate(() => [...document.querySelectorAll('#panels svg.hp')].map((s) => s.querySelectorAll('.hp-line[d]').length))
  assert.deepEqual(await drawn(), [3, 3, 0, 2], 'APAC has no data there, the others have')
  assert.deepEqual(await page.evaluate(() => [...document.querySelectorAll('.panel h2')].map((h) => h.textContent)),
    ['EU', 'US', 'APAC No data in this range', 'LATAM'])
  assert.match(await page.textContent('#zoom-status'), /^Zoomed to 2:1\d:\d\d PM to 2:1\d:\d\d PM\.$/)

  // A second drag, in another panel, narrows all of them again.
  await drag('spend-eu', 0.2, 0.6)
  await waitFor(page, (zoomed) => {
    const x = [...document.querySelectorAll('#panels svg.hp')].map((s) => s.getAttribute('data-hp-x'))
    return x[0] !== zoomed && x.every((v) => v === x[0])
  }, zoomed, { what: 'the second zoom' })
  await together('zoomed twice')

  await page.goBack()
  await waitFor(page, (zoomed) => [...document.querySelectorAll('#panels svg.hp')].every((s) => s.getAttribute('data-hp-x') === zoomed), zoomed, { what: 'the first zoom again' })
  await page.goBack()
  await waitFor(page, () => document.getElementById('zoom-status').textContent.startsWith('Live'), null, { what: 'the live view again' })
  await together('live again')
  clean()
})

test('when one region outgrows the shared axis, a poll moves it in every panel', async () => {
  // The US job starts at 14:25; at -speed 30 that is some 4 s away, and a
  // poll comes every 5 s.
  await page.goto((await serve('2026-03-03T14:23:00Z', 30)) + '/')
  const before = (await together('before the job'))[0]
  await page.evaluate(() => {
    window.__svgs = [...document.querySelectorAll('#panels svg.hp')]
    document.querySelector('#spend-latam').closest('.panel').querySelector('details').open = true
  })
  await waitFor(page, (y) => [...document.querySelectorAll('#panels svg.hp')].every((s) => s.getAttribute('data-hp-y') !== y), before.y, { what: 'a new y axis in every panel' })
  const now = (await together('during the job'))[0]
  assert.ok(+now.y.split(' ')[2] > +before.y.split(' ')[2], `the axis grew: ${before.y}, then ${now.y}`)
  assert.notEqual(now.x, before.x, 'and the window moved')
  const kept = await page.evaluate(() => ({
    same: [...document.querySelectorAll('#panels svg.hp')].every((s, i) => s === window.__svgs[i]),
    open: [...document.querySelectorAll('.panel details')].map((d) => d.open),
  }))
  assert.deepEqual(kept, { same: true, open: [false, false, false, true] }, 'the same svgs, and the open table open')
  clean()
})
