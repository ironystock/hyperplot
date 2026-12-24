// Bug 2, "the sliding latency line wobbles instead of scrolling" (docs/DESIGN.md,
// Roadmap): in a real browser, when a live chart's x window moves, its line
// moves sideways as one piece and every vertex keeps its height, instead of
// each vertex tweening vertically towards its neighbour's value. Under
// reduced motion, or with the slide turned off, the new frame appears at
// once. Annotations (W13: vertical rules and shaded x ranges, the
// annotations-time fixture's frames on a static page) slide with the data,
// and so do the bars of time bins (W14, the bins-time fixture's frames).
//
// Run with `npm run test:browser` (see harness.mjs).
import { after, before, test } from 'node:test'
import assert from 'node:assert/strict'
import { cleanup, fixture, launch, shot, shots, startDashboard, startStatic, waitFor } from './harness.mjs'

let server
let browser

before(async () => {
  server = await startDashboard()
  browser = await launch(server.url)
  const { page } = browser
  await page.goto(server.url + '/?range=15m')
  await waitFor(page, () => window.htmx && document.querySelector('#latency')?.getAttribute('width') !== '640', null, {
    what: 'the latency chart at its real width',
  })
  await page.evaluate(installSampler)
})

after(cleanup)

// installSampler defines window.__hpSlide(id, series, ms) in the page. It
// waits for the chart's next update that brings new data at the same size,
// then records, on every animation frame for ms milliseconds, the series
// line's d attribute, its computed d (what is drawn, CSS transitions
// included) and the product of the computed transforms of the series group
// and the path (what moves it, slides included), plus the drawn x of every
// x tick label. Frame 0 is the last frame before the update. (The page's
// CSP forbids eval, so the tests call it by name.)
function installSampler() {
  window.__hpSlide = (id, series, ms) => {
    const svg = () => document.getElementById(id)
    const newest = () => JSON.parse(svg().querySelector('metadata.hp-tips').textContent).rows.at(-1).t
    const matrix = (el) => {
      const t = getComputedStyle(el).transform
      return t && t !== 'none' ? new DOMMatrix(t) : new DOMMatrix()
    }
    const sample = () => {
      const s = svg()
      const g = s.querySelector(`g.hp-series[data-hp-series="${series}"]`)
      const path = g.querySelector('path.hp-line')
      const m = matrix(g).multiply(matrix(path))
      return {
        t: performance.now(),
        newest: newest(),
        attr: path.getAttribute('d'),
        drawn: getComputedStyle(path).d,
        m: [m.a, m.b, m.c, m.d, m.e, m.f],
        ticks: [...s.querySelectorAll('g.hp-axis-x > text.hp-tick')].map((e) => [e.textContent, +e.getAttribute('x') + matrix(e).e]),
        geo: ['data-hp-plot', 'data-hp-x'].map((a) => s.getAttribute(a)),
        vb: s.getAttribute('viewBox'),
      }
    }
    return new Promise((resolve, reject) => {
      const first = sample()
      let last = first
      let t0 = 0
      const frames = []
      const deadline = performance.now() + 40000
      const tick = () => {
        const f = sample()
        if (!t0 && f.newest !== first.newest) {
          if (f.vb !== first.vb) return reject(new Error('the chart was resized'))
          t0 = f.t
          frames.push(last)
        }
        if (t0) frames.push(f)
        else last = f
        if (t0 && f.t - t0 > ms) return resolve(frames)
        if (!t0 && f.t > deadline) return reject(new Error('no update in 40 s'))
        requestAnimationFrame(tick)
      }
      requestAnimationFrame(tick)
    })
  }
}

// vertices returns the end points of the segments of a path's data, as
// written in a d attribute or in a computed d (path("M 1 2 C …")).
function vertices(d) {
  const tokens = String(d).match(/[MLCZmlcz]|-?\d*\.?\d+(?:e[-+]?\d+)?/g) ?? []
  const out = []
  let cmd = ''
  let nums = []
  const flush = () => {
    const step = { M: 2, L: 2, C: 6 }[cmd] ?? 0
    for (let i = 0; step && i + step <= nums.length; i += step) out.push([nums[i + step - 2], nums[i + step - 1]])
    nums = []
  }
  for (const t of tokens) {
    if (/[A-Za-z]/.test(t)) {
      flush()
      cmd = t.toUpperCase()
    } else nums.push(Number(t))
  }
  flush()
  return out
}

// drawn returns where a frame draws each vertex of the line, in viewBox units.
function drawn(f) {
  const [a, b, c, d, e, g] = f.m
  return vertices(f.drawn === 'none' ? f.attr : f.drawn).map(([x, y]) => [a * x + c * y + e, b * x + d * y + g])
}

// travel measures, over the frames from the update on, how far each vertex
// strays from where the last frame draws it.
function travel(frames) {
  const end = drawn(frames.at(-1))
  let maxY = 0
  let sumY = 0
  let maxX = 0
  for (const f of frames.slice(1)) {
    const v = drawn(f)
    if (v.length !== end.length) continue
    for (let k = 0; k < v.length; k++) {
      const dy = Math.abs(v[k][1] - end[k][1])
      maxY = Math.max(maxY, dy)
      sumY += dy / v.length
      maxX = Math.max(maxX, Math.abs(v[k][0] - end[k][0]))
    }
  }
  return { maxY, meanY: sumY / Math.max(1, frames.length - 1), maxX }
}

const p99 = (page, ms = 700) => page.evaluate(([ms]) => window.__hpSlide('latency', 'p99', ms), [ms])

test('a moved window slides the line sideways; no vertex moves vertically', async (t) => {
  const { page, errors } = browser
  const frames = await p99(page)
  const moving = frames.slice(1).filter((f) => Math.abs(f.m[4]) > 0.01)
  const tr = travel(frames)
  t.diagnostic(
    `${frames.length - 1} frames after the update, ${moving.length} of them moving; ` +
      `vertex travel: max ${tr.maxY.toFixed(2)} vertical (mean ${tr.meanY.toFixed(2)}), max ${tr.maxX.toFixed(2)} horizontal`,
  )
  assert.notDeepEqual(frames[1].geo, frames[0].geo, 'the x window moved')
  assert.ok(moving.length >= 5, `the slide lasts several frames (${moving.length})`)

  for (const [i, f] of frames.slice(1).entries()) {
    // Nothing tweens the path's shape: what is drawn is the new d itself.
    const want = vertices(f.attr)
    const got = vertices(f.drawn === 'none' ? f.attr : f.drawn)
    assert.equal(got.length, want.length, `frame ${i}: vertex count`)
    for (let k = 0; k < got.length; k++) {
      assert.ok(Math.abs(got[k][0] - want[k][0]) < 0.01 && Math.abs(got[k][1] - want[k][1]) < 0.01, `frame ${i}: vertex ${k} is tweened`)
    }
    // The only motion is horizontal: matrix(a, 0, 0, 1, e, 0).
    const [, b, c, d, , g] = f.m
    assert.ok(Math.abs(b) < 1e-9 && Math.abs(c) < 1e-9 && Math.abs(d - 1) < 1e-9 && Math.abs(g) < 1e-9, `frame ${i}: transform ${f.m}`)
  }
  assert.ok(tr.maxY < 0.5, `vertical travel ${tr.maxY}`)
  assert.ok(tr.maxX > 1, `the line moved sideways (${tr.maxX})`)

  // A vertex in the middle of the line moves left, steadily, to its place.
  const mid = Math.floor(drawn(frames.at(-1)).length / 2)
  const xs = frames.slice(1).map((f) => drawn(f)[mid][0])
  for (let i = 1; i < xs.length; i++) assert.ok(xs[i] <= xs[i - 1] + 0.01, `vertex ${mid} moved right: ${xs[i - 1]} → ${xs[i]}`)

  // Tick labels move with the data and never jump right.
  for (let i = 2; i < frames.length; i++) {
    const before = new Map(frames[i - 1].ticks)
    for (const [label, x] of frames[i].ticks) {
      if (before.has(label)) assert.ok(x <= before.get(label) + 0.01, `tick ${label} moved right: ${before.get(label)} → ${x}`)
    }
  }
  assert.deepEqual(errors, [])
})

test('every slide in a row is a sideways move', async () => {
  const { page } = browser
  for (let i = 0; i < 2; i++) {
    const frames = await p99(page, 500)
    assert.ok(travel(frames).maxY < 0.5, `update ${i}: vertical travel ${travel(frames).maxY}`)
  }
})

test('with slide off the new frame appears at once', async () => {
  const { page } = browser
  await page.evaluate(() => (htmx.config.plot = { slide: false }))
  try {
    const frames = await p99(page, 500)
    for (const f of frames.slice(1)) assert.deepEqual(f.m, [1, 0, 0, 1, 0, 0], 'no slide')
    const tr = travel(frames)
    assert.equal(tr.maxY, 0, 'no tween')
    assert.equal(tr.maxX, 0, 'no tween')
  } finally {
    await page.evaluate(() => delete htmx.config.plot)
  }
})

test('under reduced motion the new frame appears at once', async () => {
  const { page } = browser
  await page.emulateMedia({ reducedMotion: 'reduce' })
  try {
    const frames = await p99(page, 500)
    for (const f of frames.slice(1)) assert.deepEqual(f.m, [1, 0, 0, 1, 0, 0], 'no slide')
    assert.equal(travel(frames).maxY, 0, 'no tween')
  } finally {
    await page.emulateMedia({ reducedMotion: 'no-preference' })
  }
})

const SLIDE = 350 // ms, the extension's default duration
const DRAWN = 6 // the least frames the browser must draw in that time for a test to judge the slide

// slideFrames loads path, runs sample(arg) in the page, which makes one swap
// and returns its frames, and returns those; the first skip of them precede
// the swap. A busy machine may draw only two or three frames while the
// window slides, which cannot show how it moves, so such a run is made
// again, up to eight times in all. It is told by every frame the browser
// drew in the slide's time, moving or not: a chart that fails to slide, or
// stops early, does not get another run.
async function slideFrames(t, page, path, sample, arg, skip = 0) {
  const drawn = []
  while (drawn.length < 8) {
    await page.goto(path)
    await waitFor(page, () => window.hyperplot?._ && window.htmx, null, { what: 'the extension' })
    const frames = await page.evaluate(sample, arg)
    const after = frames.slice(skip)
    drawn.push(after.filter((f) => f.t - after[0].t < SLIDE).length)
    if (drawn.at(-1) >= DRAWN) return frames
    t.diagnostic(`attempt ${drawn.length}: the browser drew ${drawn.at(-1)} frames in the slide's ${SLIDE} ms, too few to judge it`)
  }
  assert.fail(`the browser drew ${drawn.join(', ')} frames in the ${SLIDE} ms of eight slides; the test needs ${DRAWN} in one`)
}

// sampleAnnotations runs in the page: it triggers the swap of #w to the next
// frame of chart id and records, on every animation frame for ms
// milliseconds from the swap on, the drawn transform of the first series
// (its group's times its first path's) and, for every element in
// g.hp-annot and every x-anchored label, its x (x1 or x, or a path's d), its
// classes, its transform attribute and its computed transform. The last
// sample is taken after the slide has ended.
function sampleAnnotations([id, ms]) {
  const svg = () => document.getElementById(id)
  const matrix = (el) => {
    const t = getComputedStyle(el).transform
    const m = t && t !== 'none' ? new DOMMatrix(t) : new DOMMatrix()
    return [m.a, m.b, m.c, m.d, m.e, m.f]
  }
  const before = svg().getAttribute('data-hp-x')
  const sample = () => {
    const s = svg()
    const g = s.querySelector('g.hp-series')
    const sm = new DOMMatrix(matrix(g)).multiply(new DOMMatrix(matrix(g.querySelector('path'))))
    return {
      t: performance.now(),
      series: [sm.a, sm.b, sm.c, sm.d, sm.e, sm.f],
      groups: [...s.querySelectorAll('g.hp-annot')].map((a) => ({ m: matrix(a), attr: a.getAttribute('transform') })),
      els: [...s.querySelectorAll('g.hp-annot *, g.hp-labels > .hp-xa')].map((el) => ({
        id: el.id,
        tag: el.localName,
        cls: el.getAttribute('class') ?? '',
        x: +(el.getAttribute('x1') ?? el.getAttribute('x')),
        d: el.getAttribute('d'),
        attr: el.getAttribute('transform'),
        m: matrix(el),
      })),
      styled: s.querySelectorAll('[style]').length,
    }
  }
  return new Promise((resolve, reject) => {
    const frames = []
    let t0 = 0
    const deadline = performance.now() + 10000
    const tick = () => {
      if (!t0 && svg().getAttribute('data-hp-x') !== before) t0 = performance.now()
      if (t0) frames.push(sample())
      if (t0 && performance.now() - t0 > ms) return setTimeout(() => resolve([...frames, sample()]), 200)
      if (!t0 && performance.now() > deadline) return reject(new Error('no swap in 10 s'))
      requestAnimationFrame(tick)
    }
    requestAnimationFrame(tick)
    htmx.trigger('#w', 'go')
  })
}

// pathXs returns the x of every point of an absolute path's data (M, L, H).
function pathXs(d) {
  const xs = []
  for (const [, cmd, args] of String(d).matchAll(/([MLHVZ])([^MLHVZ]*)/gi)) {
    const v = (args.match(/-?\d*\.?\d+(?:e[-+]?\d+)?/g) ?? []).map(Number)
    if (/[ML]/i.test(cmd)) for (let i = 0; i + 1 < v.length; i += 2) xs.push(v[i])
    else if (/H/i.test(cmd)) xs.push(...v)
  }
  return xs
}

test('rules and spans stay anchored to their data while the window slides', async (t) => {
  // The fixture is read here, not at load, so the dashboard tests above run
  // without it.
  const checks = JSON.parse(fixture('annotations-time/checks.json'))
  const ref = (name) => fixture(`annotations-time/${checks.reference?.[name] ?? `${name}.svg`}`)
  const from = checks.client?.anchored?.from ?? 'frame-a'
  const to = checks.client?.anchored?.frame ?? 'frame-b'
  const [A, B] = [ref(from), ref(to)]
  const id = /^<svg\b[^>]*\sid="([^"]+)"/.exec(A)[1]
  const server = await startStatic()
  server.page(
    '/annotations',
    `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>hx-plot test</title>` +
      `<link rel="stylesheet" href="/plot.css"><script src="/htmx.js"></script><script src="/hx-plot.js"></script></head>` +
      `<body><div id="w" hx-get="/annotations-next" hx-trigger="go" hx-swap="innerMorph">${A}</div></body></html>`,
  )
  server.frames('/annotations-next', [B])
  const { page, errors } = await launch(server.url)
  const frames = await slideFrames(t, page, server.url + '/annotations', sampleAnnotations, [id, 600])
  const end = frames.at(-1)
  const xa = (e) => e.cls.split(/\s+/).includes('hp-xa')
  const moving = frames.filter((f) => Math.abs(f.series[4]) > 0.01)
  t.diagnostic(`${frames.length - 1} frames after the swap, ${moving.length} moving; ${end.els.filter(xa).length} x-anchored annotations`)
  assert.ok(moving.length >= 5, `the window slides for several frames (${moving.length})`)
  assert.ok(end.els.some((e) => xa(e) && e.tag === 'line'), 'a rule anchored to x')
  assert.ok(end.els.some((e) => xa(e) && e.tag === 'path'), 'a span anchored to x')

  const near = (got, want, tol, what) => assert.ok(Math.abs(got - want) <= tol, `${what}: ${got} != ${want}`)
  for (const [i, f] of frames.entries()) {
    const [sa, sb, sc, sd, se, sf] = f.series
    assert.ok(Math.abs(sb) < 1e-9 && Math.abs(sc) < 1e-9 && Math.abs(sd - 1) < 1e-9 && Math.abs(sf) < 1e-9, `frame ${i}: series ${f.series}`)
    for (const g of f.groups) {
      assert.equal(g.attr, null, `frame ${i}: g.hp-annot has no transform attribute`)
      assert.deepEqual(g.m, [1, 0, 0, 1, 0, 0], `frame ${i}: g.hp-annot never moves`)
    }
    for (const e of f.els) {
      const what = `frame ${i}: ${e.tag}#${e.id}`
      assert.equal(e.attr, null, `${what} has no transform attribute`)
      if (!xa(e)) {
        assert.deepEqual(e.m, [1, 0, 0, 1, 0, 0], `${what} is not anchored to x and stays put`)
        continue
      }
      const [a, b, c, d, ex, fy] = e.m
      assert.ok(Math.abs(b) < 1e-9 && Math.abs(c) < 1e-9 && Math.abs(d - 1) < 1e-9 && Math.abs(fy) < 1e-9, `${what}: transform ${e.m}`)
      if (e.tag === 'path') {
        // A span is drawn through the same map as the line, edge for edge.
        for (const x of [Math.min(...pathXs(e.d)), Math.max(...pathXs(e.d))]) near(a * x + ex, sa * x + se, 0.05, `${what}: edge at ${x}`)
      } else {
        // A rule or a label only moves, to where the line's map puts its x.
        near(a, 1, 1e-9, `${what}: not squeezed`)
        near(e.x + ex, sa * e.x + se, 0.05, `${what}: at ${e.x}`)
      }
    }
  }
  assert.deepEqual(end.series, [1, 0, 0, 1, 0, 0], 'the slide ended')
  for (const e of end.els) assert.deepEqual(e.m, [1, 0, 0, 1, 0, 0], `${e.tag}#${e.id} rests where the new frame draws it`)
  assert.equal(end.styled, 0, 'no inline styles left behind')
  assert.deepEqual(
    errors.map((e) => e.message),
    [],
  )
})

// sampleBins runs in the page: it marks every bar of chart id, triggers the
// swap of #w to the next frame, and records, on every animation frame for ms
// milliseconds from the swap on, the drawn box of each bar in viewBox units
// (its computed d through the transforms of the bar and its group), and
// whether it is the node it was before the swap. The first entry is the
// frame before the swap and the last is taken after the slide has ended.
function sampleBins([id, ms]) {
  const svg = () => document.getElementById(id)
  const matrix = (el) => {
    const t = getComputedStyle(el).transform
    return t && t !== 'none' ? new DOMMatrix(t) : new DOMMatrix()
  }
  const was = new Map([...svg().querySelectorAll('path.hp-bin')].map((el) => [el.id, el]))
  const before = svg().getAttribute('data-hp-x')
  const sample = () => ({
    t: performance.now(),
    bars: [...svg().querySelectorAll('path.hp-bin')].map((el) => {
      const m = matrix(el.parentNode).multiply(matrix(el))
      return { id: el.id, kept: was.get(el.id) === el, d: el.getAttribute('d'), drawn: getComputedStyle(el).d, m: [m.a, m.b, m.c, m.d, m.e, m.f] }
    }),
    styled: svg().querySelectorAll('[style]').length,
  })
  return new Promise((resolve, reject) => {
    const frames = [sample()]
    let t0 = 0
    const deadline = performance.now() + 10000
    const tick = () => {
      if (!t0 && svg().getAttribute('data-hp-x') !== before) t0 = performance.now()
      if (t0) frames.push(sample())
      if (t0 && performance.now() - t0 > ms) return setTimeout(() => resolve([...frames, sample()]), 200)
      if (!t0 && performance.now() > deadline) return reject(new Error('no swap in 10 s'))
      requestAnimationFrame(tick)
    }
    requestAnimationFrame(tick)
    htmx.trigger('#w', 'go')
  })
}

test('time bins slide sideways, keep their nodes and read the interval under the pointer', async (t) => {
  const [A, B] = ['frame-a', 'frame-b'].map((name) => fixture(`bins-time/${name}.svg`))
  const server = await startStatic()
  server.page(
    '/bins',
    `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>hx-plot test</title>` +
      `<link rel="stylesheet" href="/plot.css"><script src="/htmx.js"></script><script src="/hx-plot.js"></script></head>` +
      `<body><div id="w" hx-get="/bins-next" hx-trigger="go" hx-swap="innerMorph">${A}</div></body></html>`,
  )
  server.frames('/bins-next', [B])
  const { page, errors } = await launch(server.url)
  const [before, ...frames] = await slideFrames(t, page, server.url + '/bins', sampleBins, ['bt', 600], 1)
  const end = frames.at(-1)
  // The box a bar is drawn in: its path is M x0,base V top H x1 V base Z.
  const box = (b) => {
    const [x0, base, top, x1] = b.d.match(/-?\d*\.?\d+/g).map(Number)
    return { left: b.m[0] * x0 + b.m[4], right: b.m[0] * x1 + b.m[4], base, top }
  }
  const at = (f) => new Map(f.bars.map((b) => [b.id, box(b)]))
  const [first, last] = [at(before), at(end)]
  assert.equal(first.size, 6)
  assert.equal(last.size, 7, 'the bucket that left stays, and one joined')
  const step = first.get(before.bars[1].id).left - first.get(before.bars[0].id).left

  const moving = frames.filter((f) => Math.abs(f.bars[0].m[4]) > 0.01)
  t.diagnostic(`${frames.length - 1} frames after the swap, ${moving.length} moving; a bucket is ${step.toFixed(2)} wide`)
  assert.ok(moving.length >= 5, `the window slides for several frames (${moving.length})`)
  let previous = Infinity
  for (const [i, f] of frames.entries()) {
    const boxes = at(f)
    for (const b of f.bars) {
      const what = `frame ${i}: ${b.id}`
      const [, skewY, skewX, scaleY, , moveY] = b.m
      assert.ok(Math.abs(skewY) < 1e-9 && Math.abs(skewX) < 1e-9 && Math.abs(scaleY - 1) < 1e-9 && Math.abs(moveY) < 1e-9, `${what}: ${b.m} moves sideways only`)
      assert.equal(b.kept, first.has(b.id), `${what}: the same node as before the swap`)
      assert.deepEqual(b.drawn.match(/-?\d*\.?\d+/g).map(Number), b.d.match(/-?\d*\.?\d+/g).map(Number), `${what}: its height does not tween`)
      const was = first.get(b.id)
      if (was) {
        // Between where it was and where it goes, and the same height.
        const { left, right, top } = boxes.get(b.id)
        const to = last.get(b.id)
        assert.ok(left <= was.left + 0.05 && left >= to.left - 0.05, `${what}: left edge ${left} outside ${to.left} to ${was.left}`)
        assert.ok(right <= was.right + 0.05 && right >= to.right - 0.05, `${what}: right edge ${right} outside ${to.right} to ${was.right}`)
        assert.ok(Math.abs(top - was.top) < 0.01, `${what}: top ${top}, was ${was.top}`)
      }
    }
    // The bars stay a bucket apart, 1 unit between them: they move as one.
    const row = f.bars.map((b) => boxes.get(b.id))
    for (let j = 1; j < row.length; j++) assert.ok(Math.abs(row[j].left - row[j - 1].right - 1) < 0.1, `frame ${i}: a gap of ${row[j].left - row[j - 1].right} after bar ${j - 1}`)
    assert.ok(row[0].left <= previous + 0.01, `frame ${i}: the bars never move back`)
    previous = row[0].left
  }
  for (const b of end.bars) assert.deepEqual(b.m, [1, 0, 0, 1, 0, 0], `${b.id} rests where the new frame draws it`)
  assert.equal(end.styled, 0, 'no inline styles left behind')

  // Anywhere over an interval, near its edges too and over the count of
  // zero, the pointer reads that interval.
  const rows = await page.evaluate(() => JSON.parse(document.querySelector('#bt metadata.hp-tips').textContent).rows)
  assert.equal(rows.length, 6)
  for (const [i, b] of end.bars.slice(1).entries()) {
    const { left, right } = last.get(b.id)
    for (const x of [left + 1, (left + right) / 2, right - 1]) {
      const p = await page.evaluate((x) => {
        const s = document.getElementById('bt')
        const q = new DOMPoint(x, 40).matrixTransform(s.getScreenCTM())
        return [q.x, q.y]
      }, x)
      await page.mouse.move(...p)
      await waitFor(page, (t) => [...document.querySelectorAll('.hp-tip')].some((e) => !e.hidden && e.textContent.includes(t)), rows[i].t, {
        what: `the tooltip of ${rows[i].t} at x ${x}`,
      })
    }
  }
  assert.deepEqual(
    errors.map((e) => e.message),
    [],
  )
})

// With HP_SHOTS set, freeze the next update's animations and save the chart
// at 0%, 30% and 100% of their duration.
test('screenshots of one update', { skip: !shots && 'HP_SHOTS is not set' }, async () => {
  const { page } = browser
  const durations = await page.evaluate(
    () =>
      new Promise((resolve) => {
        const svg = () => document.getElementById('latency')
        const newest = () => JSON.parse(svg().querySelector('metadata.hp-tips').textContent).rows.at(-1).t
        const was = newest()
        const check = () => {
          if (newest() === was) return requestAnimationFrame(check)
          // Computing a style starts any CSS transition the update caused.
          getComputedStyle(svg().querySelector('path.hp-line')).d
          window.__hpFrozen = svg().getAnimations({ subtree: true })
          for (const a of window.__hpFrozen) a.pause()
          resolve(window.__hpFrozen.map((a) => a.effect.getTiming().duration))
        }
        requestAnimationFrame(check)
      }),
  )
  assert.ok(durations.length > 0, 'the update animates')
  for (const [name, p] of [
    ['0', 0],
    ['30', 0.3],
    ['100', 1],
  ]) {
    await page.evaluate((p) => {
      for (const a of window.__hpFrozen) a.currentTime = Math.min(p * a.effect.getTiming().duration, a.effect.getTiming().duration - 0.001)
    }, p)
    await shot(page.locator('#latency'), `bug2-latency-${name}pct`)
  }
  await page.evaluate(() => window.__hpFrozen.forEach((a) => a.play()))
})
