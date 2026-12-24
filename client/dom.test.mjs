// Tests for the DOM and htmx wiring in hx-plot.js: registration and the
// extensions allow-list, the extension hooks, the container attributes,
// autosize parameters and events, pointer and keyboard tooltips, select and
// point keys, points hidden by CSS, the status region, and state across
// live updates. They run the real script
// against the small fake browser in fakedom.mjs. Run with: node --test
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { load, Matrix } from './fakedom.mjs'

// plain copies a value out of the script's realm, for deepEqual.
const plain = (v) => JSON.parse(JSON.stringify(v))

const read = (name) => readFileSync(new URL(name, import.meta.url), 'utf8')
const PKG = JSON.parse(read('./package.json'))

const row = (t, p50, p99) => ({ t, v: [[1, 'p50', p50], [2, 'p99', p99]] })

// line returns a mode-x payload with one point per heading, 100 units apart.
function line(...heads) {
  return {
    mode: 'x',
    xs: heads.map((_, i) => i * 100),
    top: 0,
    bottom: 100,
    rows: heads.map((h, i) => row(h, `${10 + i} ms`, `${40 + i} ms`)),
  }
}

const TIPS = line('12:00:01', '12:00:02', '12:00:03')

function focused(opts) {
  const env = load(opts)
  const svg = env.chart({ tips: TIPS })
  svg.focus()
  return { env, svg }
}

const HOOKS = [
  'init',
  'htmx_config_request',
  'htmx_before_swap',
  'htmx_before_morph_attr',
  'htmx_before_settle',
  'htmx_after_swap',
  'htmx_after_process',
  'htmx_before_cleanup',
  'htmx_history_cache_before_save',
  'htmx_history_cache_after_save',
  'htmx_before_viewTransition',
  'htmx_after_viewTransition',
]

test('registers the plot extension once with its hooks, and starts from init', () => {
  const env = load({ companions: ['brush', 'tween', 'marks'] })
  assert.deepEqual([...env.exts.keys()], ['plot'])
  assert.deepEqual(Object.keys(env.ext).sort(), [...HOOKS].sort())
  // SSE messages run the swap hooks; an hx-sse hook would refresh twice.
  assert.equal(env.ext.htmx_sse_after_message, undefined)
  assert.ok(env.internal, 'started')
  assert.ok(env.live?.isConnected, 'status region created')
  const before = Object.values(env.doc.listeners).flat().length
  env.run() // a second <script> tag
  env.run('brush')
  env.run('tween')
  env.run('marks')
  assert.equal(Object.values(env.doc.listeners).flat().length, before, 'listeners added twice')
})

test('the scripts report the package.json version in their banners and at runtime', () => {
  // A release bumps package.json; these must follow it.
  assert.match(PKG.version, /^\d+\.\d+\.\d+/)
  assert.equal(load().window.hyperplot.version, PKG.version)
  for (const name of ['hx-plot', 'hx-plot-brush', 'hx-plot-tween', 'hx-plot-marks']) {
    assert.equal(read(`./${name}.js`).split('\n', 1)[0], `/*! ${name} ${PKG.version} | MIT */`, name)
  }
})

test('does nothing at all when htmx.config.extensions leaves plot out', () => {
  const env = load({ config: { extensions: 'sse,ptag' }, companions: ['brush', 'tween', 'marks'] })
  assert.equal(env.exts.size, 0)
  assert.deepEqual(Object.values(env.doc.listeners).flat(), [], 'no document listeners')
  assert.equal(env.live, null, 'no status region')
  assert.equal(env.internal, undefined)
  const svg = env.chart({ tips: TIPS })
  svg.focus()
  assert.equal(env.key('ArrowRight').defaultPrevented, false)
  assert.equal(env.events.length, 0)
  // The guard still stops a second copy.
  assert.equal(env.window.hyperplot.version, PKG.version)
})

test('starts when the allow-list names plot', () => {
  const env = load({ config: { extensions: 'sse, ptag, plot' } })
  assert.ok(env.ext)
  assert.ok(env.internal)
})

test('works without htmx', () => {
  const { env } = focused({ htmx: false })
  assert.equal(env.exts.size, 0)
  assert.ok(env.key('ArrowRight').defaultPrevented)
  assert.equal(env.live.textContent, '12:00:01: p50 10 ms, p99 40 ms')
})

test('the client’s words come from strings', () => {
  const env = load({ config: { plot: { strings: { noData: 'keine Daten' } } } })
  const svg = env.chart({ tips: { mode: 'x', xs: [0], top: 0, bottom: 100, rows: [{ t: '14 Uhr', v: [[1, 'p99', '–']] }] } })
  svg.focus()
  env.key('Home')
  assert.equal(env.live.textContent, '14 Uhr: p99 keine Daten')
})

test('charts inside hx-ignore are left alone with htmx, not without', () => {
  for (const [htmx, attr, want] of [
    [true, 'hx-ignore', false],
    [true, 'data-hx-ignore', false],
    [false, 'hx-ignore', true],
  ]) {
    const env = load({ htmx })
    const svg = env.chart({ tips: TIPS, parent: env.el('div', { [attr]: '' }, env.doc.body) })
    svg.focus()
    assert.equal(env.key('ArrowRight').defaultPrevented, want, `${attr}, htmx ${htmx}`)
  }
})

test('the status region exists, empty and exposed, before the first keyboard step', () => {
  const env = load()
  const live = env.live
  assert.ok(live?.isConnected, 'created at startup')
  assert.equal(live.getAttribute('role'), 'status')
  assert.equal(live.getAttribute('aria-hidden'), null)
  assert.notEqual(live.style.display, 'none')
  assert.equal(live.style.position, 'absolute', 'visually hidden, not display:none')
  assert.equal(live.textContent, '')
})

test('keyboard steps are announced through the persistent status region', () => {
  const { env } = focused()
  const live = env.live
  const steps = [
    ['ArrowRight', '12:00:01: p50 10 ms, p99 40 ms'],
    ['ArrowRight', '12:00:02: p50 11 ms, p99 41 ms'],
    ['End', '12:00:03: p50 12 ms, p99 42 ms'],
    ['ArrowRight', '12:00:03: p50 12 ms, p99 42 ms'],
    ['Home', '12:00:01: p50 10 ms, p99 40 ms'],
    ['ArrowLeft', '12:00:01: p50 10 ms, p99 40 ms'],
  ]
  for (const [key, want] of steps) {
    assert.ok(env.key(key).defaultPrevented, key)
    assert.equal(env.live, live, 'the region is never replaced')
    assert.equal(live.textContent, want, key)
  }
  assert.equal(env.tip.getAttribute('aria-hidden'), 'true', 'the visual tooltip is not announced')
  assert.equal(env.tip.getAttribute('role'), null)
  assert.equal(env.tip.style.display, '')
  assert.equal(env.tip.textContent, '12:00:0110 msp5040 msp99')
})

test('an empty value shows and reads as nothing, never as no data', () => {
  // Goal markers whose values the server leaves empty (spec/spec.md §3.5).
  const env = load()
  const tips = {
    mode: 'x',
    xs: [0, 100],
    top: 0,
    bottom: 100,
    rows: [
      { t: '10', v: [[1, 'Shots', '6'], [2, 'Goals · Keller', '']] },
      { t: '20', v: [[1, 'Shots', '11'], [2, 'Goals', '–']] },
    ],
  }
  const svg = env.chart({ tips })
  svg.focus()
  env.key('ArrowRight')
  assert.equal(env.live.textContent, '10: Shots 6, Goals · Keller')
  assert.equal(env.tip.textContent, '106ShotsGoals · Keller')
  const vals = env.tip.querySelectorAll('.hp-tip-v')
  assert.equal(vals.length, 2, 'the entry keeps its row')
  assert.equal(vals[1].textContent, '')
  env.key('ArrowRight')
  assert.equal(env.live.textContent, '20: Shots 11, Goals no data', 'a missing value still reads as no data')
})

test('a row that leaves series out shows and reads the entries it has, keyed by slot', () => {
  // Sparse goal markers the server leaves out where they have no point
  // (spec/spec.md §3.5, Dot.OmitMissing): rows list fewer entries than
  // there are series, so an entry is known by its slot, never its place.
  const env = load()
  const tips = {
    mode: 'band',
    xs: [0, 100, 200],
    bw: 80,
    top: 0,
    bottom: 100,
    rows: [
      { t: '10', v: [[1, 'Shots', '6'], [3, 'WPG goals · Connor', '']] },
      { t: '20', v: [[1, 'Shots', '11']] },
      { t: '30', v: [] },
    ],
  }
  const svg = env.chart({ tips })
  const marks = env.el('g', { class: 'hp-marks' }, svg)
  env.el('g', { class: 'hp-series hp-s1' }, marks)
  env.el('g', { class: 'hp-series hp-s2 uta' }, marks)
  env.el('g', { class: 'hp-series hp-s3 wpg' }, marks)
  const keyClasses = () => env.tip.children.filter((r) => r.className === 'hp-tip-row').map((r) => r.children[0].className)
  svg.focus()
  env.key('ArrowRight')
  assert.equal(env.live.textContent, '10: Shots 6, WPG goals · Connor')
  assert.equal(env.tip.style.display, '')
  assert.deepEqual(keyClasses(), ['hp-key hp-s1', 'hp-key hp-s3 wpg'], 'the second entry is keyed by its slot, 3')
  env.key('ArrowRight')
  assert.equal(env.live.textContent, '20: Shots 11')
  assert.deepEqual(keyClasses(), ['hp-key hp-s1'])
  // A row with no entries at all reads and shows its heading alone.
  env.key('ArrowRight')
  assert.equal(env.live.textContent, '30')
  assert.equal(env.tip.style.display, '')
  assert.equal(env.tip.textContent, '30')
  assert.deepEqual(keyClasses(), [])
})

test('ArrowLeft without an active point starts from the last point', () => {
  const { env } = focused()
  env.key('ArrowLeft')
  assert.equal(env.live.textContent, '12:00:03: p50 12 ms, p99 42 ms')
})

test('the keyboard anchors the crosshair and tooltip to the point', () => {
  const { env, svg } = focused()
  env.key('End')
  const cross = svg.querySelector('.hp-crosshair')
  assert.equal(cross.getAttribute('visibility'), 'visible')
  assert.equal(cross.getAttribute('x1'), '200')
  assert.equal(cross.getAttribute('y2'), '100')
  // Point (200, 0) is at (300, 50) on screen. A 40 px tooltip does not fit
  // above it, so it flips below and stays to the right.
  assert.equal(env.tip.style.left, '312px')
  assert.equal(env.tip.style.top, '62px')
})

test('Escape hides the tooltip and the next step is announced again', () => {
  const { env, svg } = focused()
  const live = env.live
  env.key('Home')
  env.key('Escape')
  assert.equal(env.tip.style.display, 'none')
  assert.equal(svg.querySelector('.hp-crosshair').getAttribute('visibility'), 'hidden')
  assert.equal(live.textContent, '', 'cleared, so the same row can be read again')
  env.key('Home')
  assert.equal(env.live, live)
  assert.equal(live.textContent, '12:00:01: p50 10 ms, p99 40 ms')
})

test('focusout hides a keyboard tooltip once focus has really moved', () => {
  const { env, svg } = focused()
  env.key('Home')
  const other = env.el('button', {}, env.doc.body)
  other.focus()
  env.fire('focusout', { target: svg })
  assert.equal(env.tip.style.display, '', 'decided a frame later')
  env.frame()
  assert.equal(env.tip.style.display, 'none')
  assert.equal(svg.querySelector('.hp-crosshair').getAttribute('visibility'), 'hidden')
})

test('a swap that blurs the focused chart while removing it keeps the keyboard point', () => {
  // htmx 4.0.2 innerHTML/outerHTML: the old chart fires focusout while it
  // still reports isConnected, then the swap inserts the new one, and
  // htmx_after_swap runs; htmx focuses the replacement by id.
  const env = load()
  const wrap = env.el('div', {}, env.doc.body)
  const old = env.chart({ tips: TIPS, parent: wrap })
  old.focus()
  env.key('Home')
  env.key('ArrowRight')
  env.key('ArrowRight') // 12:00:03
  env.doc.activeElement = env.doc.body
  env.fire('focusout', { target: old })
  const fresh = env.chart({ tips: line('12:00:02', '12:00:03', '12:00:04', '12:00:05'), parent: env.el('div') })
  wrap.replaceChildren(fresh)
  env.ext.htmx_after_swap()
  env.frame()
  assert.equal(env.doc.activeElement, fresh)
  assert.equal(env.tip.style.display, '')
  assert.equal(env.tip.textContent.slice(0, 8), '12:00:03', 'same row, now at index 1')
  assert.equal(fresh.querySelector('.hp-crosshair').getAttribute('visibility'), 'visible')
  env.key('ArrowRight')
  assert.equal(env.live.textContent.slice(0, 8), '12:00:04', 'the next step continues from the kept point')
})

test('scrolling an element that does not hold the chart keeps a pointer tooltip', () => {
  const env = load()
  const svg = env.chart({ tips: TIPS })
  const log = env.el('div', {}, env.doc.body)
  env.fire('pointermove', { target: svg, clientX: 215, clientY: 80, pointerType: 'mouse' })
  env.frame()
  assert.equal(env.tip.style.display, '')
  env.fireWindow('scroll', { target: log })
  assert.equal(env.tip.style.display, '', 'a followed table or a log scrolled')
  env.fireWindow('scroll', { target: env.doc })
  assert.equal(env.tip.style.display, 'none', 'the page scrolled')
})

test('a keyboard tooltip hides while its point is scrolled off screen and returns with it', () => {
  // The chart is a 2-unit zoom at (100, f); the viewport is 1024×768.
  const env = load()
  const svg = env.chart({ tips: { mode: 'xy', pts: [[10, 10], [50, 50]], rows: [row('a', '1', '2'), row('b', '3', '4')] } })
  const ring = () => svg.querySelector('.hp-focus')
  const scroll = (f) => {
    svg.ctm = new Matrix(2, 0, 0, 2, 100, f)
    env.fireWindow('scroll', { target: env.doc })
  }
  svg.focus()
  env.key('ArrowRight') // a, at viewBox (10, 10)
  assert.equal(env.tip.style.display, '')
  const said = env.live.textContent
  scroll(-10) // screen y 10: still on screen, the tooltip follows
  assert.equal(env.tip.style.display, '')
  assert.equal(env.tip.style.top, '22px', 'flipped below the point')
  scroll(-25) // screen y -5: the bug clamped the tooltip to top 8 here
  assert.equal(env.tip.style.display, 'none')
  assert.equal(ring().getAttribute('visibility'), 'visible', 'the ring stays on its point')
  assert.equal(ring().getAttribute('cx'), '10')
  assert.equal(env.live.textContent, said, 'hiding off screen is not hiding the point')
  env.key('ArrowRight') // b, at viewBox (50, 50): screen y 75, on screen
  assert.equal(env.tip.style.display, '')
  assert.equal(env.tip.textContent.slice(0, 1), 'b')
  env.key('ArrowLeft') // a again, still off screen
  assert.equal(env.tip.style.display, 'none')
  assert.equal(env.live.textContent, 'a: p50 1, p99 2')
  scroll(50) // back: a at screen (120, 70)
  assert.equal(env.tip.style.display, '')
  assert.equal(env.tip.textContent.slice(0, 1), 'a', 'refilled for the row it now shows')
  assert.equal(env.tip.style.left, '132px')
  assert.equal(env.tip.style.top, '18px')
  // Off the other edges: below the viewport, left and right of it.
  for (const m of [new Matrix(2, 0, 0, 2, 100, 760), new Matrix(2, 0, 0, 2, -30, 50), new Matrix(2, 0, 0, 2, 1010, 50)]) {
    svg.ctm = m
    env.fireWindow('resize')
    assert.equal(env.tip.style.display, 'none', `ctm ${m.e}, ${m.f}`)
  }
  scroll(50)
  assert.equal(env.tip.style.display, '')
})

test('in mode x a keyboard tooltip stays while any of the plot is on screen', () => {
  // TIPS spans viewBox y 0 to 100; the anchor is the plot's top.
  const { env, svg } = focused()
  const scroll = (f) => {
    svg.ctm = new Matrix(1, 0, 0, 1, 100, f)
    env.fireWindow('scroll', { target: env.doc })
  }
  env.key('ArrowRight')
  scroll(-60) // the top is off screen, the crosshair still on it
  assert.equal(env.tip.style.display, '')
  scroll(-101) // the whole span is above the viewport
  assert.equal(env.tip.style.display, 'none')
  assert.equal(svg.querySelector('.hp-crosshair').getAttribute('visibility'), 'visible')
  scroll(769) // and below it
  assert.equal(env.tip.style.display, 'none')
  scroll(50)
  assert.equal(env.tip.style.display, '')
})

// The page's scroll-padding-top (a sticky header's height) is a top inset:
// keyboard tooltips hide while their point is under it, and no tooltip is
// placed there.
test('a keyboard tooltip in mode x hides while the plot is under the scroll-padding-top', () => {
  // TIPS spans viewBox y 0 to 100; the anchor is the plot's top.
  const { env, svg } = focused()
  env.doc.documentElement.scrollPaddingTop = '57px'
  const scroll = (f) => {
    svg.ctm = new Matrix(1, 0, 0, 1, 100, f)
    env.fireWindow('scroll', { target: env.doc })
  }
  env.key('ArrowRight')
  assert.equal(env.tip.style.top, '65px', 'the top at screen y 50: below it would be 62, under the header')
  scroll(-20) // the top under the header, the bottom (screen y 80) below it
  assert.equal(env.tip.style.display, '')
  assert.equal(env.tip.style.top, '65px', 'clamped below the header, not at 8 px')
  scroll(-43) // the bottom at screen y 57: still showing
  assert.equal(env.tip.style.display, '')
  scroll(-60) // the bottom at screen y 40: the whole span is under the header
  assert.equal(env.tip.style.display, 'none')
  assert.equal(svg.querySelector('.hp-crosshair').getAttribute('visibility'), 'visible')
  scroll(50)
  assert.equal(env.tip.style.display, '')
})

test('a keyboard tooltip in mode band hides while the plot is under the scroll-padding-top', () => {
  const env = load()
  const tips = { ...line('a', 'b', 'c'), mode: 'band', bw: 80 }
  const svg = env.chart({ tips, ctm: new Matrix(1, 0, 0, 1, 100, -20) })
  env.doc.documentElement.scrollPaddingTop = '57px'
  svg.focus()
  env.key('ArrowRight')
  assert.equal(env.tip.style.display, '')
  assert.equal(env.tip.style.top, '65px')
  assert.equal(svg.querySelector('.hp-band-hl').getAttribute('visibility'), 'visible')
  svg.ctm = new Matrix(1, 0, 0, 1, 100, -50) // the bottom at screen y 50
  env.fireWindow('scroll', { target: env.doc })
  assert.equal(env.tip.style.display, 'none')
  assert.equal(svg.querySelector('.hp-band-hl').getAttribute('visibility'), 'visible')
})

test('a keyboard tooltip in mode xy hides while its point is under the scroll-padding-top', () => {
  // The point is viewBox (10, 10) in a 2-unit zoom: screen y 20 + f.
  const env = load()
  const svg = env.chart({ tips: { mode: 'xy', pts: [[10, 10]], rows: [row('a', '1', '2')] }, ctm: new Matrix(2, 0, 0, 2, 100, 40) })
  env.doc.documentElement.scrollPaddingTop = '57px'
  svg.focus()
  env.key('ArrowRight')
  assert.equal(env.tip.style.display, '')
  assert.equal(env.tip.style.top, '72px', 'the point at screen y 60: flipped below it')
  svg.ctm = new Matrix(2, 0, 0, 2, 100, 10) // the point at screen y 30, under the header
  env.fireWindow('scroll', { target: env.doc })
  assert.equal(env.tip.style.display, 'none')
  assert.equal(svg.querySelector('.hp-focus').getAttribute('visibility'), 'visible')
})

test('the scroll-padding-top is read as the browser computes it', () => {
  // Mode x with the plot's top at screen y -20 and its bottom at 80; the
  // viewport is 768 px tall.
  const cases = [
    ['px', '57px', '', '65px'],
    ['a percentage of the viewport height', '10%', '', '84.8px'],
    ['auto is 0', 'auto', '', '8px'],
    ['negative is 0', '-30px', '', '8px'],
    ['unparsable is 0', 'calc(10% + 20px)', '', '8px'],
    ['more than the viewport hides the keyboard tooltip', '2000px', 'none', null],
  ]
  for (const [name, value, display, top] of cases) {
    const { env, svg } = focused()
    env.doc.documentElement.scrollPaddingTop = value
    svg.ctm = new Matrix(1, 0, 0, 1, 100, -20)
    env.key('ArrowRight')
    assert.equal(env.tip.style.display, display, name)
    if (top) assert.equal(env.tip.style.top, top, name)
  }
  // Under 10% (76.8 px) the plot's bottom at screen y 70 is covered.
  const { env, svg } = focused()
  env.doc.documentElement.scrollPaddingTop = '10%'
  svg.ctm = new Matrix(1, 0, 0, 1, 100, -30)
  env.key('ArrowRight')
  assert.equal(env.tip.style.display, 'none')
})

test('without getComputedStyle the top inset is 0', () => {
  const { env, svg } = focused()
  delete env.window.getComputedStyle
  assert.equal(env.window.getComputedStyle, undefined)
  svg.ctm = new Matrix(1, 0, 0, 1, 100, -60)
  env.key('ArrowRight')
  assert.equal(env.tip.style.display, '')
  assert.equal(env.tip.style.top, '8px')
})

test('a tooltip in an open dialog ignores the scroll-padding-top', () => {
  // The dialog is in the top layer, over any sticky header: the same chart
  // and scroll as the mode x test above, without the inset.
  const env = load()
  const dialog = env.el('dialog', { open: '' }, env.doc.body)
  const svg = env.chart({ tips: TIPS, parent: dialog, ctm: new Matrix(1, 0, 0, 1, 100, -20) })
  env.doc.documentElement.scrollPaddingTop = '57px'
  svg.focus()
  env.key('ArrowRight')
  assert.equal(env.tip.parentNode, dialog)
  assert.equal(env.tip.style.display, '')
  assert.equal(env.tip.style.top, '8px', 'clamped at the viewport edge, not below the header')
  svg.ctm = new Matrix(1, 0, 0, 1, 100, -60) // the bottom at screen y 40: still on screen
  env.fireWindow('scroll', { target: env.doc })
  assert.equal(env.tip.style.display, '')
})

test('a pointer tooltip is placed below the scroll-padding-top', () => {
  const env = load()
  const svg = env.chart({ tips: TIPS })
  env.doc.documentElement.scrollPaddingTop = '57px'
  // Screen (215, 80) is viewBox (115, 30): above it would reach the header.
  env.fire('pointermove', { target: svg, clientX: 215, clientY: 80, pointerType: 'mouse' })
  env.frame()
  assert.equal(env.tip.style.display, '')
  assert.equal(env.tip.style.top, '92px', 'flipped below the pointer')
  // A pointer under the header (one with pointer-events: none lets it
  // through) still gets its tooltip, below the header.
  env.fire('pointermove', { target: svg, clientX: 215, clientY: 55, pointerType: 'mouse' })
  env.frame()
  assert.equal(env.tip.style.top, '67px')
  svg.ctm = new Matrix(1, 0, 0, 1, 100, 10)
  env.fire('pointermove', { target: svg, clientX: 215, clientY: 30, pointerType: 'mouse' })
  env.frame()
  assert.equal(env.tip.style.display, '', 'pointer tooltips do not hide under the inset')
  assert.equal(env.tip.style.top, '65px')
})

test('a pointer tooltip whose point is just off screen still shows', () => {
  // Only the keyboard's tooltip hides off screen; the pointer is on the chart.
  const env = load()
  const svg = env.chart({ tips: { mode: 'xy', pts: [[10, 10]], rows: [row('a', '1', '2')] }, ctm: new Matrix(1, 0, 0, 1, 100, -15) })
  env.fire('pointermove', { target: svg, clientX: 110, clientY: 3, pointerType: 'mouse' })
  env.frame()
  assert.equal(env.tip.style.display, '')
  assert.equal(env.tip.style.top, '8px')
})

test('pointer hover shows the tooltip without announcing it', () => {
  const env = load()
  const svg = env.chart({ tips: TIPS })
  const live = env.live
  // Screen (215, 80) is viewBox (115, 30): nearest x is 100, the second point.
  env.fire('pointermove', { target: svg, clientX: 215, clientY: 80, pointerType: 'mouse' })
  assert.equal(env.tip, null, 'coalesced to the next animation frame')
  env.frame()
  assert.equal(env.tip.style.display, '')
  assert.equal(env.tip.getAttribute('aria-hidden'), 'true')
  assert.equal(env.tip.textContent, '12:00:0211 msp5041 msp99')
  assert.equal(svg.querySelector('.hp-crosshair').getAttribute('x1'), '100')
  assert.equal(live.mutations, 0, 'hover never writes to the status region')

  // Outside the plot's vertical span nothing is active.
  env.fire('pointermove', { target: svg, clientX: 215, clientY: 300, pointerType: 'mouse' })
  env.frame()
  assert.equal(env.tip.style.display, 'none')

  // A keyboard step right after hovering is announced.
  env.fire('pointermove', { target: svg, clientX: 215, clientY: 80, pointerType: 'mouse' })
  env.frame()
  svg.focus()
  env.key('ArrowRight')
  assert.equal(live.textContent, '12:00:03: p50 12 ms, p99 42 ms')
})

test('pointerout to outside the chart hides the tooltip', () => {
  const env = load()
  const svg = env.chart({ tips: TIPS })
  env.fire('pointermove', { target: svg, clientX: 150, clientY: 80, pointerType: 'mouse' })
  env.frame()
  env.fire('pointerout', { target: svg, relatedTarget: env.doc.body, pointerType: 'mouse' })
  assert.equal(env.tip.style.display, 'none')
})

// The tooltip takes no pointer events (v0.19.0): the pointer holds its
// point by the tooltip's box instead, after resting on the point (WCAG
// 1.4.13), and a click where the tooltip lies reaches the chart.
test('the tooltip takes no pointer events; a pointer that rested holds its point on the tooltip by geometry', () => {
  const env = load()
  const tips = { ...TIPS, rows: TIPS.rows.map((r, i) => ({ ...r, k: 'k' + i })) }
  const svg = env.chart({ tips })
  const move = (x, y, target = svg) => {
    env.fire('pointermove', { target, clientX: x, clientY: y, pointerType: 'mouse' })
    env.frame()
  }
  // Screen (215, 140) is viewBox (115, 90): the second point. The tooltip
  // (120 × 40) sits above and right of the pointer: 212 to 332, 88 to 128,
  // over the plot, where viewBox (172, 58) is nearest the third point.
  move(215, 140)
  assert.equal(heading(env), '12:00:02')
  assert.equal(env.tip.style.pointerEvents, 'none', 'inline, like the stylesheet')
  assert.deepEqual([env.tip.style.left, env.tip.style.top], ['212px', '88px'])
  // Scanning: no rest, so the pointer over the tooltip's box moves the point.
  move(272, 108)
  assert.equal(heading(env), '12:00:03')
  // A reader rests on the second point for 400 ms, then moves onto the tooltip.
  move(215, 140)
  env.clock += 400
  move(272, 108)
  assert.equal(heading(env), '12:00:02', 'held on the tooltip')
  env.clock += 1000
  move(280, 110)
  assert.equal(heading(env), '12:00:02', 'still held while it moves on the tooltip')
  // A pointerout from whatever lies under the tooltip leaves the tooltip as
  // it is while the pointer is still on its box…
  const div = env.el('div', {}, env.doc.body)
  env.fire('pointerout', { target: env.doc.body, relatedTarget: div, clientX: 300, clientY: 100, pointerType: 'mouse' })
  assert.equal(heading(env), '12:00:02')
  // …and a click there reaches the chart and selects what lies under it.
  env.click(svg, 272, 108)
  assert.deepEqual(selects(env), [{ chart: 'c1', x: 'k2', series: '', index: 2 }])
  // Leaving the window from the tooltip (no relatedTarget) hides it.
  env.fire('pointerout', { target: env.doc.body, relatedTarget: null, clientX: 400, clientY: 100, pointerType: 'mouse' })
  assert.equal(heading(env), null)
  assert.equal(env.internal.cur(), null)
})

test('a held pointer that moves off the tooltip takes the point under it again; touch never holds', () => {
  const env = load()
  const svg = env.chart({ tips: TIPS })
  const move = (x, y, pointerType = 'mouse') => {
    env.fire('pointermove', { target: svg, clientX: x, clientY: y, pointerType })
    env.frame()
  }
  move(215, 140)
  env.clock += 400
  move(272, 108)
  assert.equal(heading(env), '12:00:02')
  move(130, 140) // off the tooltip, nearest the first point
  assert.equal(heading(env), '12:00:01')
  // Touch: a tap shows the point under it, tooltip or not.
  env.fire('pointerdown', { target: svg, clientX: 215, clientY: 140, pointerType: 'touch' })
  env.frame()
  env.clock += 400
  move(272, 108, 'touch')
  assert.equal(heading(env), '12:00:03')
})

// keys returns the class of each tooltip key, in row order.
const keys = (env) => env.tip.children.filter((r) => r.className === 'hp-tip-row').map((r) => r.children[0].className)

// hover shows the tooltip of the second point of a TIPS chart.
function hover(env, svg) {
  env.fire('pointermove', { target: svg, clientX: 215, clientY: 80, pointerType: 'mouse' })
  env.frame()
  assert.equal(env.tip.style.display, '')
}

test('a tooltip key carries the author classes of its series group, never hp or hp-*', () => {
  const env = load()
  const svg = env.chart({ tips: TIPS })
  const marks = env.el('g', { class: 'hp-marks' }, svg)
  env.el('circle', { class: 'hp-end hp-s1 not-the-group' }, marks)
  env.el('g', { class: 'hp-series hp-s1 team-tor  rival' }, marks)
  env.el('g', { class: 'hp-series hp-s2 hp HP-x Hp-s3 hpx team-bos' }, marks)
  hover(env, svg)
  assert.deepEqual(keys(env), ['hp-key hp-s1 team-tor rival', 'hp-key hp-s2 hpx team-bos'])
})

test('a tooltip key without a series group, or without a slot, has no other class', () => {
  const env = load()
  const tips = { ...TIPS, rows: TIPS.rows.map((r) => ({ ...r, v: [...r.v, [0, 'total', '1']] })) }
  const svg = env.chart({ tips })
  env.el('g', { class: 'hp-series hp-s2' }, env.el('g', { class: 'hp-marks' }, svg))
  hover(env, svg)
  assert.deepEqual(keys(env), ['hp-key hp-s1', 'hp-key hp-s2', 'hp-key'])
})

test('a swap that changes only a series group’s classes refreshes an open tooltip’s keys', () => {
  const env = load()
  const wrap = env.el('div', {}, env.doc.body)
  const svg = env.chart({ tips: TIPS, parent: wrap })
  const g = env.el('g', { class: 'hp-series hp-s1 team-tor' }, env.el('g', { class: 'hp-marks' }, svg))
  hover(env, svg)
  assert.deepEqual(keys(env), ['hp-key hp-s1 team-tor', 'hp-key hp-s2'])
  // The payload is unchanged, so only the post-swap redraw can see it.
  const task = { type: 'main', target: wrap, swapSpec: { style: 'innerMorph' } }
  const ctx = {}
  env.ext.htmx_before_swap(wrap, { ctx, tasks: [task] })
  g.setAttribute('class', 'hp-series hp-s1 team-bos')
  env.ext.htmx_before_settle(wrap, { task, newContent: [], settleTasks: [] })
  env.ext.htmx_after_swap(wrap, { ctx })
  assert.equal(env.tip.style.display, '')
  assert.deepEqual(keys(env), ['hp-key hp-s1 team-bos', 'hp-key hp-s2'])
})

// symbols returns the data-hp-symbol of each tooltip key, in row order.
const symbols = (env) => env.tip.children.filter((r) => r.className === 'hp-tip-row').map((r) => r.children[0].getAttribute('data-hp-symbol'))

test('in modes x and band a tooltip key carries the symbol of its series group', () => {
  for (const tips of [TIPS, { ...TIPS, mode: 'band', bw: 40 }]) {
    const env = load()
    const svg = env.chart({ tips })
    const marks = env.el('g', { class: 'hp-marks' }, svg)
    // One point has a symbol of its own: the row is the series', so its key is too.
    const g = env.el('g', { class: 'hp-series hp-s1', 'data-hp-symbol': 'triangle' }, marks)
    env.el('path', { class: 'hp-dot', d: 'M100,50H100V50M99,49L101,49L101,51Z', 'data-hp-symbol': 'square' }, g)
    env.el('g', { class: 'hp-series hp-s2' }, marks)
    hover(env, svg)
    assert.deepEqual(symbols(env), ['triangle', null], tips.mode)
    assert.deepEqual(keys(env), ['hp-key hp-s1', 'hp-key hp-s2'], 'its class is as before')
  }
})

test('a swap that changes only a series group’s symbol refreshes an open tooltip’s key', () => {
  const env = load()
  const wrap = env.el('div', {}, env.doc.body)
  const svg = env.chart({ tips: TIPS, parent: wrap })
  const g = env.el('g', { class: 'hp-series hp-s1', 'data-hp-symbol': 'x' }, env.el('g', { class: 'hp-marks' }, svg))
  hover(env, svg)
  assert.deepEqual(symbols(env), ['x', null])
  for (const [name, want] of [['diamond', 'diamond'], [null, null]]) {
    const task = { type: 'main', target: wrap, swapSpec: { style: 'innerMorph' } }
    const ctx = {}
    env.ext.htmx_before_swap(wrap, { ctx, tasks: [task] })
    if (name) g.setAttribute('data-hp-symbol', name)
    else g.removeAttribute('data-hp-symbol')
    env.ext.htmx_before_settle(wrap, { task, newContent: [], settleTasks: [] })
    env.ext.htmx_after_swap(wrap, { ctx })
    assert.deepEqual(symbols(env), [want, null])
  }
})

test('xy mode hits the nearest point within the radius', () => {
  const env = load()
  const tips = { mode: 'xy', pts: [[10, 10], [50, 50]], rows: [row('a', '1', '2'), row('b', '3', '4')] }
  const svg = env.chart({ tips, ctm: new Matrix(2, 0, 0, 2, 0, 0) }) // 2× zoom
  env.fire('pointermove', { target: svg, clientX: 105, clientY: 95, pointerType: 'mouse' })
  env.frame()
  assert.equal(env.tip.textContent, 'b3p504p99')
  // The 12 px radius is 6 viewBox units at 2× zoom: 5 units away hits.
  env.fire('pointermove', { target: svg, clientX: 20, clientY: 30, pointerType: 'mouse' })
  env.frame()
  assert.equal(env.tip.textContent, 'a1p502p99')
  env.fire('pointermove', { target: svg, clientX: 20, clientY: 50, pointerType: 'mouse' })
  env.frame()
  assert.equal(env.tip.style.display, 'none', 'outside the hit radius')
})

// SCATTER lists its points series by series, as the server does, so the
// data order jumps around the plot. Point e has no position.
const SCATTER = {
  mode: 'xy',
  pts: [[300, 50], [100, 80], [200, 40], [100, 20], [null, 10]],
  rows: ['a', 'b', 'c', 'd', 'e'].map((t, i) => row(t, String(i), String(i))),
}

const ring = (svg) => svg.querySelectorAll('.hp-focus')

test('the keyboard steps through a scatter plot left to right, then bottom to top', () => {
  const env = load()
  const svg = env.chart({ tips: SCATTER })
  svg.focus()
  const heads = (keys) => keys.map((k) => (env.key(k), env.live.textContent.slice(0, 1)))
  assert.deepEqual(heads(['ArrowRight', 'ArrowRight', 'ArrowRight', 'ArrowRight', 'ArrowRight']), ['b', 'd', 'c', 'a', 'a'])
  assert.deepEqual(heads(['ArrowLeft', 'Home', 'End']), ['c', 'b', 'a'])
  env.key('Escape')
  assert.deepEqual(heads(['ArrowLeft']), ['a'], 'without an active point, from the right end')

  // From a hovered point, the arrows continue in the same order.
  env.fire('pointermove', { target: svg, clientX: 300, clientY: 90, pointerType: 'mouse' }) // c at (200, 40)
  env.frame()
  assert.deepEqual(heads(['ArrowLeft']), ['d'])
})

test('a ring marks the active scatter point for the keyboard and the pointer', () => {
  const env = load()
  const svg = env.chart({ tips: SCATTER })
  svg.focus()
  assert.equal(ring(svg).length, 0, 'added on first use')
  env.key('Home') // b at (100, 80)
  const [el] = ring(svg)
  assert.equal(el.parentNode, svg.querySelector('.hp-hover'))
  assert.equal(el.namespaceURI, 'http://www.w3.org/2000/svg')
  assert.equal(el.getAttribute('aria-hidden'), 'true')
  assert.equal(el.getAttribute('pointer-events'), 'none')
  assert.deepEqual(['cx', 'cy', 'visibility'].map((a) => el.getAttribute(a)), ['100', '80', 'visible'])
  assert.equal(svg.querySelector('.hp-crosshair').getAttribute('visibility'), 'hidden')

  env.key('ArrowRight') // d at (100, 20): same x, so only the ring tells them apart
  assert.deepEqual(['cx', 'cy'].map((a) => el.getAttribute(a)), ['100', '20'])
  assert.equal(ring(svg).length, 1, 'reused')

  env.key('Escape')
  assert.equal(el.getAttribute('visibility'), 'hidden')

  env.fire('pointermove', { target: svg, clientX: 400, clientY: 100, pointerType: 'mouse' }) // a at (300, 50)
  env.frame()
  assert.deepEqual(['cx', 'cy', 'visibility'].map((a) => el.getAttribute(a)), ['300', '50', 'visible'])
  env.fire('pointerout', { target: svg, relatedTarget: env.doc.body, pointerType: 'mouse' })
  assert.equal(el.getAttribute('visibility'), 'hidden')
})

test('a morph that drops the ring gets it back, and other modes hide it', () => {
  const env = load()
  const svg = env.chart({ tips: SCATTER })
  svg.focus()
  env.key('End')
  ring(svg)[0].remove() // the server never sends it, so a morph removes it
  env.ext.htmx_after_swap()
  assert.equal(ring(svg).length, 1)
  assert.equal(ring(svg)[0].getAttribute('visibility'), 'visible')

  env.setTips(svg, line('a', 'b'))
  env.ext.htmx_after_swap()
  assert.equal(ring(svg)[0].getAttribute('visibility'), 'hidden', 'not a scatter plot any more')
  assert.equal(svg.querySelector('.hp-crosshair').getAttribute('visibility'), 'visible')
})

test('a live update does not re-announce the focused point', () => {
  for (const hook of ['htmx_after_swap']) {
    const { env, svg } = focused()
    env.key('ArrowRight')
    env.key('ArrowRight')
    const live = env.live
    const said = live.textContent
    const muts = live.mutations

    // Unchanged data: nothing changes at all.
    const tipMuts = env.tip.mutations
    env.ext[hook]()
    assert.equal(env.tip.mutations, tipMuts, `${hook}: unchanged data refilled the tooltip`)

    // A sliding window: every point moves one index to the left.
    for (let tick = 4; tick < 8; tick++) {
      env.setTips(svg, line(`12:00:0${tick - 2}`, `12:00:0${tick - 1}`, `12:00:0${tick}`))
      env.ext[hook]()
    }
    assert.equal(live.mutations, muts, `${hook}: the status region changed on refresh`)
    assert.equal(live.textContent, said)
    assert.equal(env.doc.activeElement, svg)
    // 12:00:02 moved to index 0 on the first tick and slid out on the next;
    // from then on the reader stays on the oldest point shown.
    assert.equal(env.tip.textContent.slice(0, 8), '12:00:05', hook)
  }
})

test('the keyboard point follows its heading across a sliding window', () => {
  const { env, svg } = focused()
  env.key('Home') // 12:00:01 at index 0
  env.key('ArrowRight') // 12:00:02 at index 1
  env.setTips(svg, line('12:00:02', '12:00:03', '12:00:04'))
  env.ext.htmx_after_swap()
  assert.equal(env.tip.textContent.slice(0, 8), '12:00:02', 'same heading, now at index 0')
  assert.equal(svg.querySelector('.hp-crosshair').getAttribute('x1'), '0')
  env.key('ArrowRight')
  assert.equal(env.live.textContent, '12:00:03: p50 11 ms, p99 41 ms', 'steps from the followed point')
})

test('a chart replaced by a non-morph swap is found again by id and refocused', () => {
  const env = load()
  const wrap = env.el('div', {}, env.doc.body)
  const old = env.chart({ tips: TIPS, parent: wrap })
  old.focus()
  env.key('End')
  const fresh = env.chart({ tips: line('a', 'b'), parent: env.el('div') })
  wrap.replaceChildren(fresh)
  env.ext.htmx_after_swap()
  assert.equal(env.doc.activeElement, fresh)
  assert.equal(env.tip.textContent.slice(0, 1), 'b', 'clamped to the new last point')

  wrap.replaceChildren()
  env.ext.htmx_after_swap()
  assert.equal(env.tip.style.display, 'none', 'hidden once the chart is gone')
})

test('a swap that replaced the body recreates the status region', () => {
  const env = load()
  env.live.remove()
  env.ext.htmx_after_swap()
  assert.ok(env.live?.isConnected)
})

test('a restored page snapshot loses its stale tooltip, status region and marks', () => {
  // htmx's hx-history-cache saves body.outerHTML while a tooltip is shown
  // and swaps that copy back in on Back.
  const env = load()
  const svg = env.chart({ tips: TIPS })
  env.fire('pointermove', { target: svg, clientX: 215, clientY: 80, pointerType: 'mouse' })
  env.frame()
  assert.equal(svg.querySelector('.hp-crosshair').getAttribute('visibility'), 'visible')
  // The snapshot: copies the client does not track.
  const copyTip = env.el('div', { class: 'hp-tip', 'aria-hidden': 'true' })
  const copyLive = env.el('div', { class: 'hp-live', role: 'status' })
  const copy = env.chart({ tips: TIPS, parent: env.el('div') })
  copy.querySelector('.hp-crosshair').setAttribute('visibility', 'visible')
  env.fire('pointermove', { target: env.doc.body, clientX: 1, clientY: 1, pointerType: 'mouse' })
  env.frame()
  env.doc.body.replaceChildren(copy, copyTip, copyLive)
  env.ext.htmx_after_swap()
  assert.equal(env.doc.querySelectorAll('div.hp-tip').length, 0, 'no tooltip left over')
  assert.equal(env.doc.querySelectorAll('[role="status"]').length, 1, 'one status region')
  assert.equal(copy.querySelector('.hp-crosshair').getAttribute('visibility'), 'hidden')
})

test('hx-history-cache’s copy of the page leaves out what the client owns, which comes back after', () => {
  const env = load()
  const svg = env.chart({ tips: { mode: 'xy', pts: [[10, 10]], rows: [{ t: 'a', v: [[1, 's', '1']] }] } })
  svg.focus()
  env.key('Home') // the ring, the tooltip and an announcement
  const ring = svg.querySelector('.hp-focus')
  const hover = ring.parentNode
  const { tip, live } = env
  assert.ok(ring && tip && live)
  env.ext.htmx_history_cache_before_save(env.doc, { target: env.doc.body })
  assert.equal(env.doc.querySelectorAll('div.hp-tip,div.hp-live,.hp-focus').length, 0, 'not in the copy')
  env.ext.htmx_history_cache_after_save(env.doc, {})
  assert.equal(ring.parentNode, hover)
  assert.equal(env.tip, tip)
  assert.equal(env.live, live)
  assert.equal(live.textContent, 'a: s 1', 'the region keeps its text')
  // A save that another extension cancelled: the next swap puts them back.
  env.ext.htmx_history_cache_before_save(env.doc, { target: env.doc.body })
  env.ext.htmx_after_swap()
  assert.equal(ring.parentNode, hover)
  assert.equal(env.doc.querySelectorAll('div.hp-tip').length, 1)
})

test('in an open dialog the tooltip and the status region go inside it', () => {
  const env = load()
  const dialog = env.el('dialog', { open: '' }, env.doc.body)
  const svg = env.chart({ tips: TIPS, parent: dialog })
  const out = env.chart({ id: 'c2', tips: TIPS })
  env.fire('focusin', { target: svg })
  assert.equal(env.live.parentNode, dialog, 'moved when the chart takes focus, before the first step')
  svg.focus()
  env.key('Home')
  assert.equal(env.tip.parentNode, dialog)
  assert.equal(env.live.parentNode, dialog)
  assert.match(env.live.textContent, /^12:00:01: /)
  env.ext.htmx_after_swap()
  assert.equal(env.live.parentNode, dialog, 'a swap leaves it with the active chart')
  env.fire('focusin', { target: out })
  out.focus()
  env.key('Home')
  assert.equal(env.tip.parentNode, env.doc.body)
  assert.equal(env.live.parentNode, env.doc.body)
  assert.equal(env.doc.querySelectorAll('[role="status"]').length, 1)
})

test('in an open popover the tooltip goes inside it, and in a closed one into the body', () => {
  // host asks closest(':is(dialog[open],:popover-open)'): fakedom, like a
  // browser, takes :is() as a forgiving list.
  const env = load()
  const pop = env.el('div', { popover: '' }, env.doc.body)
  const svg = env.chart({ tips: TIPS, parent: pop })
  pop.popoverOpen = true
  svg.focus()
  env.key('Home')
  assert.equal(env.tip.parentNode, pop)
  assert.equal(env.live.parentNode, pop)
  pop.popoverOpen = false
  env.key('ArrowRight')
  assert.equal(env.tip.parentNode, env.doc.body)
})

test('a swap leaves the status region in the dialog whose chart has focus, before any step', () => {
  // A live page swaps between focus and the first arrow key, and after
  // Escape; the region must stay exposed inside the modal dialog.
  const env = load()
  const dialog = env.el('dialog', { open: '' }, env.doc.body)
  const svg = env.chart({ tips: TIPS, parent: dialog })
  env.fire('focusin', { target: svg })
  svg.focus()
  env.ext.htmx_after_swap()
  assert.equal(env.live.parentNode, dialog, 'after a swap with no keyboard point')
  env.key('Home')
  env.key('Escape')
  env.ext.htmx_after_swap()
  assert.equal(env.live.parentNode, dialog, 'after Escape and a swap')
  // A chart that already had focus when the client started (showModal()
  // autofocuses it) gets the region at once.
  const env2 = load({
    before(e) {
      const d = e.el('dialog', { open: '' }, e.doc.body)
      e.chart({ tips: TIPS, parent: d }).focus()
    },
  })
  assert.equal(env2.live.parentNode.localName, 'dialog', 'placed for the chart focused at start-up')
})

test('a payload whose values are not text neither breaks hover nor a swap', () => {
  const env = load()
  const svg = env.chart({ tips: { mode: 'x', xs: [0], top: 0, bottom: 100, rows: [{ t: { toString: 1 }, k: { toString: 1 }, v: [[1, { toString: 1 }, '1']] }] } })
  env.fire('pointermove', { target: svg, clientX: 100, clientY: 60 })
  env.frame()
  assert.equal(env.tip.style.display, '')
  env.ext.htmx_after_swap()
  svg.focus()
  env.key('Home')
  assert.equal(env.live.textContent, '1')
})

test('loaded before htmx (a module htmx), the client decides once the page is parsed', () => {
  // The scripts run while the document is loading and htmx is not there
  // yet; it arrives before DOMContentLoaded, as a module script does.
  let h
  const env = load({
    companions: ['brush', 'tween', 'marks'],
    before(e) {
      e.doc.readyState = 'loading'
      h = e.window.htmx
      delete e.window.htmx
    },
  })
  assert.equal(env.internal, undefined, 'undecided')
  assert.equal(env.exts.size, 0)
  env.window.htmx = h
  env.doc.readyState = 'interactive'
  env.fire('DOMContentLoaded')
  assert.deepEqual([...env.exts.keys()], ['plot'], 'htmx mode')
  assert.ok(env.internal)
  assert.ok(env.window.hyperplot.brush, 'the brush companion started')
  assert.ok(env.window.hyperplot.tween, 'the tween companion started')
  assert.ok(env.window.hyperplot.marks, 'the marks companion started')
  // A gesture request carries its parameters.
  const svg = env.chart({ tips: { mode: 'x', xs: [0], rows: [{ t: 'a', k: 'ka', v: [] }] } })
  svg.focus()
  env.key('Home')
  env.key('Enter')
  const sel = env.events.find((e) => e.type === 'htmx:plot:select')
  const body = new FormData()
  env.ext.htmx_config_request(svg, { ctx: { request: { body, action: '/x' }, target: svg, sourceEvent: { type: sel.type, detail: sel.detail } } })
  assert.equal(body.get('hp-x'), 'ka')
})

test('without htmx, standalone mode starts without a console message, also on a page with htmx attributes', () => {
  // (v0.19.0 removed the warning, for core bytes; spec §6.1.)
  const said = []
  const env = load({
    htmx: false,
    before(e) {
      const log = (m) => said.push(m)
      e.window.console = { ...console, warn: log, log, info: log, error: log }
      e.el('div', { 'hx-get': '/x' }, e.doc.body)
    },
  })
  assert.ok(env.internal, 'started standalone')
  assert.deepEqual(said, [])
})

test('an element named hyperplot does not stop the script or its companions', () => {
  const env = load({
    companions: ['brush', 'tween', 'marks'],
    before(env) {
      // What a browser does for <img name="hyperplot"> or id="hyperplot":
      // a named property on the window's prototype chain, not its own.
      Object.setPrototypeOf(env.window, { hyperplot: { tagName: 'IMG' } })
    },
  })
  assert.ok(env.internal, 'started')
  assert.equal(env.window.hyperplot.version, PKG.version)
  assert.ok(env.window.hyperplot.brush && env.window.hyperplot.tween && env.window.hyperplot.marks, 'companions found it')
})

test('handlers ignore events outside charts', () => {
  const env = load()
  const div = env.el('div', {}, env.doc.body)
  assert.equal(env.key('ArrowRight', div).defaultPrevented, false)
  assert.equal(env.key('a', env.chart({ tips: TIPS })).defaultPrevented, false)
  const svg = env.chart({ id: 'c2', tips: TIPS })
  assert.equal(env.fire('keydown', { key: 'ArrowRight', target: svg, ctrlKey: true }).defaultPrevented, false)
  env.fire('pointermove', { target: div, clientX: 1, clientY: 1, pointerType: 'mouse' })
  env.frame()
  assert.equal(env.tip, null)
  // A chart with a broken payload does nothing.
  const bad = env.chart({ id: 'bad', tips: { mode: 'pie' } })
  assert.equal(env.key('ArrowRight', bad).defaultPrevented, false)
  assert.equal(env.live.textContent, '')
})

// request runs htmx_config_request as htmx 4 does, with a FormData body.
function request(env, elt, { target = elt, body = new FormData(), action = '/charts/latency', sourceEvent } = {}) {
  env.ext.htmx_config_request(elt, { ctx: { request: { action, body }, target, sourceEvent } })
  return Object.fromEntries(body)
}

// getURL runs htmx_config_request for a GET, then merges the body into the
// URL exactly as htmx 4.0.2 does afterwards (htmx.js, usesQueryParams): every
// body key replaces the URL parameters of the same name.
function getURL(env, elt, action) {
  const body = new FormData()
  const ctx = { request: { action, body }, target: elt }
  env.ext.htmx_config_request(elt, { ctx })
  const url = new URL(ctx.request.action, env.doc.baseURI)
  for (const key of body.keys()) url.searchParams.delete(key)
  for (const [key, value] of body) url.searchParams.append(key, value)
  return url.pathname + url.search
}

function autosized(env, { mode = '', w = 640, h = 324, padding = [0, 0, 0, 0], attr = 'hx-plot:autosize' } = {}) {
  const box = env.el('div', { [attr]: mode }, env.doc.body)
  Object.assign(box, { clientWidth: w, clientHeight: h, padding })
  return box
}

test('requests that target an autosize element carry its content width but no height', () => {
  const env = load()
  // A 320 px chart in an inline formatting context makes its wrapper 324 px
  // tall. Sending that back as hp-h would grow the chart on every poll.
  const box = autosized(env, { w: 664, h: 348, padding: [12, 12, 12, 12] })
  assert.deepEqual(request(env, box), { 'hp-w': '640' })
  const inner = env.el('button', {}, box)
  assert.deepEqual(request(env, inner), { 'hp-w': '640' }, 'targeting something inside it')
  assert.deepEqual(request(env, env.el('a', {}, env.doc.body), { target: inner }), { 'hp-w': '640' }, 'from elsewhere')
  // A drill-down from inside a chart's box into another element gets no size.
  assert.deepEqual(request(env, inner, { target: env.el('div', {}, env.doc.body) }), {}, 'targeting elsewhere')
})

test('the attribute works in every spelling htmx accepts', () => {
  for (const [name, attr, config] of [
    ['data- prefix', 'data-hx-plot:autosize', {}],
    ['custom prefix', 'x-hx-plot:autosize', { prefix: 'x-hx-' }],
    ['metaCharacter', 'hx-plot-autosize', { metaCharacter: '-' }],
    ['metaCharacter with the prefix', 'data-hx-plot-autosize', { metaCharacter: '-' }],
    ['colon under a metaCharacter', 'hx-plot:autosize', { metaCharacter: '-' }],
  ]) {
    const env = load({ config })
    const box = autosized(env, { attr, mode: 'both', w: 300, h: 200 })
    assert.deepEqual(request(env, box), { 'hp-w': '300', 'hp-h': '200' }, name)
  }
  // Without htmx: the default spellings, observed at startup.
  let box
  const env = load({ htmx: false, before: (env) => (box = autosized(env, { attr: 'data-hx-plot:autosize', w: 300 })) })
  assert.ok(env.observed.has(box))
})

test('hx-plot:autosize="both" also sends the content height', () => {
  const env = load()
  const box = autosized(env, { mode: 'both', w: 640.4, h: 300, padding: [10, 0, 10.5, 0] })
  assert.deepEqual(request(env, box), { 'hp-w': '640', 'hp-h': '280' })
})

test('autosize never overrides parameters and skips what it cannot send', () => {
  const env = load()
  const box = autosized(env, { mode: 'both' })
  const body = new FormData()
  body.set('hp-w', '999')
  assert.deepEqual(request(env, box, { body }), { 'hp-w': '999', 'hp-h': '324' })

  assert.deepEqual(request(env, autosized(env, { w: 0, h: 0, mode: 'both' })), {}, 'zero sizes are omitted')
  assert.deepEqual(request(env, env.el('div', {}, env.doc.body)), {}, 'not in an autosize element')
  assert.doesNotThrow(() => env.ext.htmx_config_request(box, { ctx: { request: { body: 'raw' } } }))
  assert.doesNotThrow(() => env.ext.htmx_config_request(box, undefined))
})

test('autosize never overrides a size already in the request URL', () => {
  const env = load()
  const box = autosized(env, { mode: 'both', w: 812, h: 300 })
  // A pinned width in hx-get survives htmx's merge of the body into the URL.
  assert.equal(getURL(env, box, '/charts/spark?hp-w=300'), '/charts/spark?hp-w=300&hp-h=300')
  assert.equal(getURL(env, box, 'https://example.test/s?range=1h&hp-h=90'), '/s?range=1h&hp-h=90&hp-w=812')
  assert.equal(getURL(env, box, '/charts/spark?range=1h'), '/charts/spark?range=1h&hp-w=812&hp-h=300')
  // A POST keeps URL parameters too, and the body would win in FormValue.
  assert.deepEqual(request(env, box, { action: '/charts?hp-w=300' }), { 'hp-h': '300' })
  assert.deepEqual(request(env, box, { action: '/charts?hp-w-x=1' }), { 'hp-w': '812', 'hp-h': '300' }, 'exact names only')
  assert.deepEqual(request(env, box, { action: null }), { 'hp-w': '812', 'hp-h': '300' }, 'no URL')
})

test('htmx:plot:resize fires once the content width changes by 8px, debounced', () => {
  const env = load()
  const box = autosized(env, { w: 640 })
  env.ext.htmx_after_process(box) // htmx processed new content
  assert.ok(env.observed.has(box))
  assert.equal(box._htmx?.plot, true, 'htmx state, so that htmx_before_cleanup runs for it')
  const events = []
  // The spread copies the detail out of the script's realm for deepEqual.
  box.addEventListener('htmx:plot:resize', (e) => events.push({ ...e.detail }))

  env.resize(box, 645)
  env.timers()
  assert.deepEqual(events, [], 'under 8px')

  env.resize(box, 700)
  env.resize(box, 720, 200)
  assert.equal(env.pendingTimers, 1, 'debounced')
  env.timers()
  assert.deepEqual(events, [{ width: 720, height: 200 }])

  env.resize(box, 720, 500)
  env.timers()
  assert.equal(events.length, 1, 'height alone is ignored without "both"')

  // Through htmx: not bubbling, so a parent's hx-trigger never sees it.
  assert.deepEqual(
    env.events.map((e) => [e.type, e.bubbles, e.elt === box]),
    [['htmx:plot:resize', false, true]],
  )

  box.remove()
  env.resize(box, 100)
  assert.ok(!env.observed.has(box), 'disconnected elements are unobserved')
})

test('htmx_before_cleanup stops observing', () => {
  const env = load()
  const box = autosized(env)
  env.ext.htmx_after_process(env.doc.body)
  env.ext.htmx_before_cleanup(box, {})
  assert.ok(!env.observed.has(box))
  assert.doesNotThrow(() => env.ext.htmx_before_cleanup(env.doc.body, {}))
})

test('htmx:plot:resize follows the height too with hx-plot:autosize="both"', () => {
  const env = load()
  const box = autosized(env, { mode: 'both', w: 640, h: 320 })
  env.ext.htmx_after_swap()
  const events = []
  box.addEventListener('htmx:plot:resize', (e) => events.push({ ...e.detail }))
  env.resize(box, 640, 360)
  env.timers()
  assert.deepEqual(events, [{ width: 640, height: 360 }])
})

test('htmx:plot:resize takes the metaCharacter spelling, and is a CustomEvent without htmx', () => {
  const env = load({ config: { metaCharacter: '-' } })
  const box = autosized(env, { attr: 'hx-plot-autosize' })
  env.ext.htmx_after_process(box)
  env.resize(box, 700)
  env.timers()
  assert.deepEqual(env.events.map((e) => e.type), ['htmx-plot-resize'])

  let alone
  const env2 = load({ htmx: false, before: (e) => (alone = autosized(e)) })
  const got = []
  alone.addEventListener('htmx:plot:resize', (e) => got.push([e.bubbles, { ...e.detail }]))
  env2.resize(alone, 700)
  env2.timers()
  assert.deepEqual(got, [[false, { width: 700, height: 324 }]])
})

// ---- Select (spec/spec.md §6.6) ----

// selects returns the htmx:plot:select details dispatched so far.
// selects returns the details of the select events, less their modifier
// flags, which must be booleans (see the test of the modifier keys).
const selects = (env) =>
  plain(
    env.events
      .filter((e) => e.type === 'htmx:plot:select')
      .map((e) => {
        const { ctrlKey, metaKey, shiftKey, altKey, ...d } = e.detail
        assert.ok([ctrlKey, metaKey, shiftKey, altKey].every((v) => typeof v === 'boolean'), 'the modifier flags are booleans')
        return d
      }),
  )

const KEYED = {
  mode: 'x',
  xs: [0, 100, 200],
  top: 0,
  bottom: 100,
  rows: ['a', 'b', 'c'].map((t, i) => ({ t, k: `k${i}`, v: [[1, 'p50', String(i)]] })),
}

test('a click selects the point under it, with the series clicked', () => {
  const env = load()
  const svg = env.chart({ tips: KEYED })
  const series = env.el('g', { class: 'hp-series hp-s1', 'data-hp-series': 'p50' }, svg)
  const line = env.el('path', { class: 'hp-line' }, series)
  env.click(svg, 215, 80) // viewBox (115, 30): the second point
  env.click(line, 290, 80) // on the line: the third point, series p50
  env.click(svg, 215, 300) // below the plot: nothing
  assert.deepEqual(selects(env), [
    { chart: 'c1', x: 'k1', series: '', index: 1 },
    { chart: 'c1', x: 'k2', series: 'p50', index: 2 },
  ])
  assert.ok(env.events.every((e) => e.bubbles && e.elt === svg))
})

test('Enter and assistive-technology clicks select the keyboard point', () => {
  const env = load()
  const svg = env.chart({ tips: KEYED })
  svg.focus()
  env.key('Enter') // no keyboard point yet
  env.click(svg, 215, 80, 0) // detail 0 and no keyboard point
  env.key('End')
  assert.ok(env.key('Enter').defaultPrevented)
  env.click(svg, 115, 80, 0) // the coordinates do not matter
  assert.deepEqual(selects(env), [
    { chart: 'c1', x: 'k2', series: '', index: 2 },
    { chart: 'c1', x: 'k2', series: '', index: 2 },
  ])
})

test('a tap selects only the point that was already active', () => {
  const env = load()
  const svg = env.chart({ tips: KEYED })
  const tap = (x) => {
    const p = { target: svg, clientX: x, clientY: 80, pointerType: 'touch', pointerId: 1 }
    env.fire('pointerdown', p)
    // The coalesced hover may run before the click: it must not count.
    env.frame()
    env.fire('pointerup', p)
    env.fire('click', { ...p, detail: 1 })
  }
  tap(215) // shows the tooltip of the second point
  assert.deepEqual(selects(env), [])
  assert.equal(env.tip.style.display, '')
  tap(215) // the second tap on it selects
  tap(290) // a tap elsewhere moves the tooltip
  assert.deepEqual(selects(env), [{ chart: 'c1', x: 'k1', series: '', index: 1 }])
})

test('rows without a key, and charts without a payload, select nothing', () => {
  const env = load()
  const svg = env.chart({ tips: TIPS }) // v0 rows have no k
  env.click(svg, 215, 80)
  const bare = env.el('svg', { class: 'hp', id: 'bare' }, env.doc.body)
  bare.ctm = new Matrix()
  env.click(bare, 5, 5)
  assert.deepEqual(selects(env), [])
})

test('in a scatter plot the selected point names its own series', () => {
  const env = load()
  const tips = {
    mode: 'xy',
    pts: [[10, 10], [50, 50]],
    rows: [
      { t: 'a', k: '1', v: [[1, 'GET', '1']] },
      { t: 'b', k: '2', v: [[2, 'POST', '2']] },
    ],
  }
  const svg = env.chart({ tips })
  for (const [slot, name] of [[1, 'GET'], [2, 'POST']]) env.el('g', { class: `hp-series hp-s${slot}`, 'data-hp-series': name }, svg)
  env.click(svg, 150, 100)
  assert.deepEqual(selects(env), [{ chart: 'c1', x: '2', series: 'POST', index: 1 }])
})

// A series drawn over the axes and rules has its group in a second
// g.hp-marks, g.hp-marks.hp-above (spec/spec.md §3.3): the client finds it
// there as anywhere, for the series a click selects, the series of a
// scatter point and its tooltip key's author classes.
test('a series group in g.hp-marks.hp-above is found like any other', () => {
  let env = load()
  let svg = env.chart({ tips: KEYED })
  env.el('g', { class: 'hp-series hp-s1', 'data-hp-series': 'p50' }, env.el('g', { class: 'hp-marks' }, svg))
  const above = env.el('g', { class: 'hp-marks hp-above' }, svg)
  const goals = env.el('g', { class: 'hp-series hp-s2 goal', 'data-hp-series': 'Goals' }, above)
  const dot = env.el('circle', { class: 'hp-dot' }, goals)
  env.click(dot, 290, 80)
  assert.deepEqual(selects(env), [{ chart: 'c1', x: 'k2', series: 'Goals', index: 2 }])

  env = load()
  svg = env.chart({
    tips: { mode: 'xy', pts: [[10, 10], [50, 50]], rows: [{ t: 'a', k: '1', v: [[1, 'GET', '1']] }, { t: 'b', k: '2', v: [[2, 'POST', '2']] }] },
  })
  env.el('g', { class: 'hp-series hp-s1', 'data-hp-series': 'GET' }, env.el('g', { class: 'hp-marks' }, svg))
  env.el('g', { class: 'hp-series hp-s2', 'data-hp-series': 'POST' }, env.el('g', { class: 'hp-marks hp-above' }, svg))
  env.click(svg, 150, 100)
  assert.deepEqual(selects(env), [{ chart: 'c1', x: '2', series: 'POST', index: 1 }])

  env = load()
  svg = env.chart({ tips: TIPS })
  env.el('g', { class: 'hp-series hp-s1 team-tor' }, env.el('g', { class: 'hp-marks' }, svg))
  env.el('g', { class: 'hp-series hp-s2 goal' }, env.el('g', { class: 'hp-marks hp-above' }, svg))
  hover(env, svg)
  assert.deepEqual(keys(env), ['hp-key hp-s1 team-tor', 'hp-key hp-s2 goal'])
})

test('without htmx a select is a bubbling CustomEvent', () => {
  const env = load({ htmx: false })
  const wrap = env.el('div', {}, env.doc.body)
  const svg = env.chart({ tips: KEYED, parent: wrap })
  const got = []
  wrap.addEventListener('htmx:plot:select', (e) => got.push([e.type, e.cancelable, plain(e.detail)]))
  env.click(svg, 115, 80)
  const none = { ctrlKey: false, metaKey: false, shiftKey: false, altKey: false }
  assert.deepEqual(got, [['htmx:plot:select', true, { chart: 'c1', x: 'k0', series: '', index: 0, ...none }]])
})

test('select events take the metaCharacter spelling', () => {
  const env = load({ config: { metaCharacter: '-' } })
  const svg = env.chart({ tips: KEYED })
  env.click(svg, 115, 80)
  assert.deepEqual(env.events.map((e) => e.type), ['htmx-plot-select'])
})

test('a gesture adds its parameters to the request it triggers, never overriding', () => {
  const env = load()
  const detail = { chart: 'lt', x: '2026-03-03T14:10:00Z', series: '', index: 1 }
  const sourceEvent = { type: 'htmx:plot:select', detail }
  const target = env.el('div', {}, env.doc.body)
  assert.deepEqual(request(env, target, { sourceEvent }), { 'hp-chart': 'lt', 'hp-x': '2026-03-03T14:10:00Z' })
  const body = new FormData()
  body.set('hp-x', 'mine')
  assert.deepEqual(request(env, target, { sourceEvent, body, action: '/d?hp-chart=pinned' }), { 'hp-x': 'mine' })
  // A brush from an autosize element's ancestor that targets it: both.
  const box = autosized(env, { w: 800 })
  const brush = { type: 'htmx:plot:brush', detail: { chart: 'lt', x0: 'a', x1: 'b' } }
  assert.deepEqual(Object.keys(request(env, env.doc.body, { target: box, sourceEvent: brush })), ['hp-w', 'hp-chart', 'hp-x0', 'hp-x1'])
})

// ---- Point keys and hidden points (spec/spec.md §6.5 to §6.7) ----

// dots builds a scatter plot as the server draws one: each point a circle
// in its slot's series group at its payload position (list the points
// series by series), each row keyed by its x and, where keys has an entry,
// with that point key p. The chart's viewBox is the screen moved by
// (100, 50).
function dots(env, pts, { slots = pts.map(() => 1), keys = [] } = {}) {
  const rows = pts.map(([x, y], i) => ({ t: `p${i}`, k: String(x), ...(keys[i] != null && { p: keys[i] }), v: [[slots[i], `s${slots[i]}`, String(y)]] }))
  const svg = env.chart({ tips: { mode: 'xy', pts, rows } })
  const marks = env.el('g', { class: 'hp-marks' }, svg)
  const groups = {}
  const group = (s) => (groups[s] ??= env.el('g', { class: `hp-series hp-s${s}`, 'data-hp-series': `s${s}` }, marks))
  const circles = pts.map(([x, y], i) => env.el('circle', { class: 'hp-dot', cx: x, cy: y, r: 4 }, group(slots[i])))
  return { svg, circles, groups }
}

// at moves the pointer to viewBox (x, y) of a dots chart.
function at(env, svg, x, y) {
  env.fire('pointermove', { target: svg, clientX: x + 100, clientY: y + 50, pointerType: 'mouse' })
  env.frame()
}

// heading returns the tooltip's heading, or null while it is hidden.
const heading = (env) => (env.tip?.style.display === '' ? env.tip.children[0].textContent : null)

const LINE4 = [[10, 10], [20, 10], [30, 10], [40, 10]]

test('a select carries the row’s point key, which becomes hp-key unless the request has one', () => {
  const env = load()
  const { svg } = dots(env, LINE4, { keys: ['ev-1', '', 'ev-3'] })
  for (const x of [10, 20, 30, 40]) env.click(svg, x + 100, 60)
  const got = selects(env)
  assert.deepEqual(got, [
    { chart: 'c1', x: '10', series: 's1', index: 0, key: 'ev-1' },
    { chart: 'c1', x: '20', series: 's1', index: 1 },
    { chart: 'c1', x: '30', series: 's1', index: 2, key: 'ev-3' },
    { chart: 'c1', x: '40', series: 's1', index: 3 },
  ])
  const target = env.el('div', {}, env.doc.body)
  const sourceEvent = { type: 'htmx:plot:select', detail: got[0] }
  assert.deepEqual(request(env, target, { sourceEvent }), { 'hp-chart': 'c1', 'hp-x': '10', 'hp-series': 's1', 'hp-key': 'ev-1' })
  assert.deepEqual(request(env, target, { sourceEvent: { ...sourceEvent, detail: got[1] } }), { 'hp-chart': 'c1', 'hp-x': '20', 'hp-series': 's1' })
  // The author's own hp-key wins, in the body or in the URL.
  const body = new FormData()
  body.set('hp-key', 'mine')
  assert.equal(request(env, target, { sourceEvent, body })['hp-key'], 'mine')
  assert.equal(request(env, target, { sourceEvent, action: '/d?hp-key=pinned' })['hp-key'], undefined)
})

// keyedBars builds a band chart of two bar series in bands at x 100 and
// 200 (viewBox), whose entries carry point keys: band 0 keyed in both
// series, band 1 in series 1 alone.
function keyedBars(env) {
  const tips = {
    mode: 'band',
    xs: [100, 200],
    bw: 100,
    top: 0,
    bottom: 100,
    rows: [
      { t: 'a', k: 'a', v: [[1, 'A', '1', 'a1'], [2, 'B', '2', 'b1']] },
      { t: 'b', k: 'b', v: [[1, 'A', '3', 'a2'], [2, 'B', '4']] },
    ],
  }
  const svg = env.chart({ tips })
  const marks = env.el('g', { class: 'hp-marks' }, svg)
  const groups = [1, 2].map((s) => env.el('g', { class: `hp-series hp-s${s}`, 'data-hp-series': s === 1 ? 'A' : 'B' }, marks))
  const bars = groups.map((g) => [0, 1].map(() => env.el('path', { class: 'hp-bar' }, g)))
  return { svg, groups, bars }
}

test('in modes x and band a select carries the point key of the clicked series, or of the one keyed entry', () => {
  const env = load()
  const { svg, groups, bars } = keyedBars(env)
  // The chart's screen is its viewBox moved by (100, 50) (env.chart).
  env.click(bars[0][0], 200, 100) // A's bar in band 0
  env.click(bars[1][0], 200, 100) // B's bar in band 0
  env.click(svg, 200, 100) // band 0 off the bars: two keyed entries
  env.click(bars[1][1], 300, 100) // B's bar in band 1: no key
  env.click(svg, 300, 100) // band 1 off the bars: A's is the one keyed entry
  svg.focus()
  env.key('Home')
  env.key('Enter') // as a click off the bars
  groups[1].display = 'none' // the page's CSS hides B: A's is the one keyed entry left
  env.key('Enter')
  assert.deepEqual(selects(env), [
    { chart: 'c1', x: 'a', series: 'A', index: 0, key: 'a1' },
    { chart: 'c1', x: 'a', series: 'B', index: 0, key: 'b1' },
    { chart: 'c1', x: 'a', series: '', index: 0 },
    { chart: 'c1', x: 'b', series: 'B', index: 1 },
    { chart: 'c1', x: 'b', series: '', index: 1, key: 'a2' },
    { chart: 'c1', x: 'a', series: '', index: 0 },
    { chart: 'c1', x: 'a', series: '', index: 0, key: 'a1' },
  ])
})

test('a select carries the modifier keys of its click or keydown, and they become no parameters', () => {
  const env = load()
  const { svg, bars } = keyedBars(env)
  env.click(bars[0][0], 200, 100, 1, { ctrlKey: true })
  env.click(bars[0][0], 200, 100, 1, { metaKey: true, shiftKey: true, altKey: true })
  svg.focus()
  env.key('Home')
  env.key('Shift+Enter')
  env.key('Ctrl+Enter') // selects (v0.19.0), with ctrlKey
  env.key('Alt+Enter') // ignored: the browser's, not the chart's
  env.key('Meta+Enter') // selects (v0.19.0), with metaKey
  env.key('Ctrl+Alt+Enter') // ignored: Alt is held
  const got = env.events.filter((e) => e.type === 'htmx:plot:select').map((e) => e.detail)
  const flags = (d) => [d.ctrlKey, d.metaKey, d.shiftKey, d.altKey]
  assert.deepEqual(got.map(flags), [
    [true, false, false, false],
    [false, true, true, true],
    [false, false, true, false],
    [true, false, false, false],
    [false, true, false, false],
  ])
  // Ctrl and Meta with any other key are still the browser's.
  for (const k of ['Ctrl+ArrowRight', 'Meta+ArrowLeft', 'Ctrl+Home', 'Meta+End']) {
    assert.equal(env.key(k).defaultPrevented, false, k)
  }
  assert.equal(env.internal.cur().i, 0, 'the keyboard point stays')
  // Escape with Ctrl or Meta held still hides, as before.
  env.key('Ctrl+Escape')
  assert.equal(env.internal.cur(), null)
  const target = env.el('div', {}, env.doc.body)
  assert.deepEqual(request(env, target, { sourceEvent: { type: 'htmx:plot:select', detail: got[1] } }), {
    'hp-chart': 'c1',
    'hp-x': 'a',
    'hp-series': 'A',
    'hp-key': 'a1',
  })
})

test('without hx-plot-marks.js the companion hooks do nothing: the row rule, and no data-hp-active', () => {
  // A mode-x row whose one keyed entry is a dot's: a click near the dot,
  // or far from it, sends the row's key, as in v0.18.0.
  const env = load()
  const tips = { mode: 'x', xs: [10, 20], top: 0, bottom: 100, rows: [{ t: 'a', k: 'a', v: [[1, 'S', '1', 's0']] }, { t: 'b', k: 'b', v: [[1, 'S', '2']] }] }
  const svg = env.chart({ tips })
  const g = env.el('g', { class: 'hp-series hp-s1', 'data-hp-series': 'S' }, env.el('g', { class: 'hp-marks' }, svg))
  env.el('circle', { class: 'hp-dot', cx: 10, cy: 50, r: 4, 'data-hp-key': 's0' }, g)
  env.fire('pointermove', { target: svg, clientX: 114, clientY: 100, pointerType: 'mouse' })
  env.frame()
  env.click(svg, 114, 100)
  env.click(svg, 112, 140)
  svg.focus()
  env.key('Home')
  env.ext.htmx_history_cache_before_save(env.doc, { target: env.doc.body })
  env.ext.htmx_history_cache_after_save(env.doc, {})
  assert.deepEqual(selects(env), [
    { chart: 'c1', x: 'a', series: '', index: 0, key: 's0' },
    { chart: 'c1', x: 'a', series: '', index: 0, key: 's0' },
  ])
  assert.deepEqual(env.doc.querySelectorAll('[data-hp-active]'), [])
})

test('the pointer passes over dots that CSS hides, for the next nearest in reach', () => {
  const env = load()
  const { svg, circles, groups } = dots(env, [...LINE4, [70, 10]], { slots: [1, 1, 1, 1, 2] })
  at(env, svg, 21, 10)
  assert.equal(heading(env), 'p1')
  circles[1].display = 'none'
  at(env, svg, 21, 10) // CSS toggles need no event: the next move sees them
  assert.equal(heading(env), 'p2', 'p2 (9 units off) rather than p0 (11)')
  circles[2].visibility = 'collapse'
  at(env, svg, 21, 10)
  assert.equal(heading(env), 'p0')
  circles[0].visibility = 'hidden'
  at(env, svg, 21, 10)
  assert.equal(heading(env), null, 'p3 is out of reach')
  assert.equal(svg.querySelector('.hp-focus').getAttribute('visibility'), 'hidden')
  // visibility is inherited, and a dot's own visible shows it again.
  groups[1].visibility = 'hidden'
  circles[0].visibility = 'visible'
  at(env, svg, 21, 10)
  assert.equal(heading(env), 'p0')
  // A hidden series group hides its dots.
  groups[2].display = 'none'
  at(env, svg, 70, 10)
  assert.equal(heading(env), null)
  env.click(svg, 170, 60)
  assert.deepEqual(selects(env), [], 'a hidden dot is never selected')
})

// asSymbol draws point (x, y) of a dots chart as a symbol in place of el, as
// the server does: a path whose d opens M{cx},{cy}H{cx}V{cy}.
function asSymbol(env, el, name) {
  const [x, y] = [el.getAttribute('cx'), el.getAttribute('cy')]
  const g = el.parentNode
  const at = g.children.indexOf(el)
  const path = env.el('path', { class: 'hp-dot', d: `M${x},${y}H${x}V${y}M${x - 4},${y - 4}L${+x + 4},${y - 4}L${x},${+y + 4}Z`, 'data-hp-symbol': name })
  const next = g.children[at + 1] ?? null
  el.remove()
  g.insertBefore(path, next)
  return path
}

test('in mode xy a tooltip key carries the symbol of its own point, and a circle none', () => {
  const env = load()
  const { svg, circles, groups } = dots(env, LINE4)
  groups[1].setAttribute('data-hp-symbol', 'diamond')
  asSymbol(env, circles[1], 'x')
  asSymbol(env, circles[2], 'diamond')
  at(env, svg, 20, 10)
  assert.deepEqual([heading(env), ...symbols(env)], ['p1', 'x'])
  at(env, svg, 30, 10)
  assert.deepEqual([heading(env), ...symbols(env)], ['p2', 'diamond'])
  at(env, svg, 40, 10)
  assert.deepEqual([heading(env), ...symbols(env)], ['p3', null], 'a circle in a series drawn as diamonds: not the series’ symbol')
})

test('dots drawn as symbols are hidden, stepped over and selected as circles are', () => {
  const env = load()
  const { svg, circles } = dots(env, LINE4, { keys: ['a', 'b', 'c', 'd'] })
  const x = asSymbol(env, circles[1], 'x')
  asSymbol(env, circles[3], 'square')
  at(env, svg, 21, 10)
  assert.equal(heading(env), 'p1')
  x.display = 'none'
  at(env, svg, 21, 10)
  assert.equal(heading(env), 'p2', 'the hidden symbol gives way to the next nearest')
  svg.focus()
  env.key('Home')
  env.key('ArrowRight')
  assert.equal(env.live.textContent, 'p2: s1 10', 'the keyboard passes over it')
  env.key('End')
  env.key('Enter')
  assert.deepEqual(selects(env).map((d) => [d.index, d.key]), [[3, 'd']])
})

test('the keyboard steps over dots that CSS hides, and never reads them', () => {
  const env = load()
  const { svg, circles } = dots(env, [[10, 10], [20, 10], [30, 10], [40, 10], [50, 10]])
  svg.focus()
  circles[0].display = 'none'
  circles[2].display = 'none'
  circles[4].display = 'none'
  const steps = (keys) => keys.map((k) => (env.key(k), env.live.textContent))
  assert.deepEqual(steps(['ArrowRight', 'ArrowRight', 'ArrowRight']), ['p1: s1 10', 'p3: s1 10', 'p3: s1 10'], 'from the start, then past the last shown')
  assert.deepEqual(steps(['ArrowLeft', 'ArrowLeft']), ['p1: s1 10', 'p1: s1 10'])
  assert.deepEqual(steps(['End', 'Home']), ['p3: s1 10', 'p1: s1 10'])
  env.key('Escape')
  assert.deepEqual(steps(['ArrowLeft']), ['p3: s1 10'], 'without an active point, from the last shown')
})

test('a keyboard point that CSS hides shows nothing and selects nothing, and the next step starts from it', () => {
  const env = load()
  const { svg, circles } = dots(env, [[10, 10], [20, 10], [30, 10]], { keys: ['a', 'b', 'c'] })
  svg.focus()
  env.key('Home')
  env.key('ArrowRight')
  assert.equal(heading(env), 'p1')
  circles[1].display = 'none'
  env.key('Enter')
  env.click(svg, 0, 0, 0)
  assert.deepEqual(selects(env), [], 'neither Enter nor an assistive-technology click')
  env.fireWindow('scroll') // any redraw
  assert.equal(heading(env), null)
  assert.equal(svg.querySelector('.hp-focus').getAttribute('visibility'), 'hidden')
  env.key('ArrowLeft')
  assert.equal(env.live.textContent, 'p0: s1 10')
  env.key('ArrowRight')
  assert.equal(env.live.textContent, 'p2: s1 10', 'over p1')
  env.key('Enter')
  assert.deepEqual(selects(env), [{ chart: 'c1', x: '30', series: 's1', index: 2, key: 'c' }])
})

test('with every point hidden the keys are left to the page', () => {
  const env = load()
  const { svg, groups } = dots(env, LINE4)
  svg.focus()
  groups[1].display = 'none'
  for (const k of ['ArrowRight', 'ArrowLeft', 'Home', 'End']) assert.equal(env.key(k).defaultPrevented, false, k)
  assert.equal(env.live.textContent, '')
  assert.equal(heading(env), null)
})

test('without checkVisibility (an older browser) every point shows', () => {
  const env = load({ checkVisibility: false })
  const { svg, circles } = dots(env, LINE4)
  circles[1].display = 'none'
  at(env, svg, 21, 10)
  assert.equal(heading(env), 'p1')
  svg.focus()
  env.key('Home')
  env.key('ArrowRight')
  assert.equal(env.live.textContent, 'p1: s1 10')
})

test('the dots are found again when a swap replaced them', () => {
  const env = load()
  const { svg, groups } = dots(env, LINE4)
  at(env, svg, 10, 10)
  assert.equal(heading(env), 'p0')
  // A swap that replaced the circles but not the payload: the old ones,
  // now out of the document, would all count as hidden.
  const fresh = LINE4.map(([x, y]) => env.el('circle', { class: 'hp-dot', cx: x, cy: y, r: 4 }))
  groups[1].replaceChildren(...fresh)
  at(env, svg, 11, 10)
  assert.equal(heading(env), 'p0')
  fresh[0].display = 'none'
  at(env, svg, 12, 10)
  assert.equal(heading(env), 'p1')
})

test('the nearest-point search asks about visibility only near the pointer', () => {
  const env = load()
  // 300 points on a 20 × 15 grid, 10 units apart.
  const pts = Array.from({ length: 300 }, (_, i) => [(i % 20) * 10, Math.floor(i / 20) * 10])
  const { svg, circles } = dots(env, pts)
  at(env, svg, 0, 0) // finds the elements once
  for (const [x, y] of [[53, 47], [101, 2], [190, 140]]) {
    const before = env.doc.visibilityChecks
    at(env, svg, x, y)
    assert.ok(env.doc.visibilityChecks - before <= 4, `${env.doc.visibilityChecks - before} checks at (${x}, ${y})`)
  }
  for (const c of circles) c.display = 'none'
  const before = env.doc.visibilityChecks
  at(env, svg, 53, 47)
  assert.ok(env.doc.visibilityChecks - before <= 8, `${env.doc.visibilityChecks - before} checks with every point hidden`)
  assert.equal(heading(env), null)
})

// SPARSE is a mode-x payload over two series groups: a row with both, one
// with only p99 (a series left out where it has no point), one with a
// heading alone, and one with both.
const SPARSE = {
  mode: 'x',
  xs: [0, 100, 200, 300],
  top: 0,
  bottom: 100,
  rows: [
    { t: 'h0', k: '0', v: [[1, 'p50', '10 ms'], [2, 'p99', '40 ms']] },
    { t: 'h1', k: '1', v: [[2, 'p99', '41 ms']] },
    { t: 'h2', k: '2', v: [] },
    { t: 'h3', k: '3', v: [[1, 'p50', '13 ms'], [2, 'p99', '43 ms']] },
  ],
}

function sparse(env, tips = SPARSE) {
  const svg = env.chart({ tips })
  const marks = env.el('g', { class: 'hp-marks' }, svg)
  const groups = [1, 2].map((s) => env.el('g', { class: `hp-series hp-s${s}`, 'data-hp-series': s === 1 ? 'p50' : 'p99' }, marks))
  return { svg, groups }
}

test('in mode x a hidden series leaves the tooltip and the announcement, and its rows alone are skipped', () => {
  const env = load()
  const { svg, groups } = sparse(env)
  groups[1].display = 'none'
  svg.focus()
  const steps = (keys) => keys.map((k) => (env.key(k), env.live.textContent))
  assert.deepEqual(steps(['ArrowRight', 'ArrowRight', 'ArrowRight', 'ArrowLeft', 'ArrowLeft']), ['h0: p50 10 ms', 'h2', 'h3: p50 13 ms', 'h2', 'h0: p50 10 ms'])
  assert.deepEqual(keys(env), ['hp-key hp-s1'])
  env.key('Escape')
  // The pointer over h1 shows nothing, and a click there selects nothing.
  env.fire('pointermove', { target: svg, clientX: 200, clientY: 80, pointerType: 'mouse' })
  env.frame()
  assert.equal(env.tip.style.display, 'none')
  assert.equal(svg.querySelector('.hp-crosshair').getAttribute('visibility'), 'hidden')
  env.click(svg, 200, 80)
  env.click(svg, 100, 80)
  assert.deepEqual(selects(env), [{ chart: 'c1', x: '0', series: '', index: 0 }])
})

test('a series shown again while the pointer rests on its row comes back into the tooltip', () => {
  const env = load()
  const { svg, groups } = sparse(env)
  groups[1].visibility = 'hidden'
  env.fire('pointermove', { target: svg, clientX: 100, clientY: 80, pointerType: 'mouse' })
  env.frame()
  assert.deepEqual(keys(env), ['hp-key hp-s1'])
  groups[1].visibility = ''
  env.fire('pointermove', { target: svg, clientX: 101, clientY: 80, pointerType: 'mouse' })
  env.frame()
  assert.deepEqual(keys(env), ['hp-key hp-s1', 'hp-key hp-s2'])
  // A filter that swaps one series for the other: as many entries.
  groups[1].visibility = 'hidden'
  env.fire('pointermove', { target: svg, clientX: 102, clientY: 80, pointerType: 'mouse' })
  env.frame()
  assert.deepEqual(keys(env), ['hp-key hp-s1'])
  groups[0].display = 'none'
  groups[1].visibility = ''
  env.fire('pointermove', { target: svg, clientX: 103, clientY: 80, pointerType: 'mouse' })
  env.frame()
  assert.deepEqual(keys(env), ['hp-key hp-s2'])
  assert.equal(env.tip.textContent, 'h040 msp99')
})

test('in mode band a band of hidden series shows no highlight or tooltip', () => {
  const env = load()
  const { svg, groups } = sparse(env, { ...SPARSE, mode: 'band', bw: 100 })
  groups[1].display = 'none'
  env.fire('pointermove', { target: svg, clientX: 200, clientY: 80, pointerType: 'mouse' })
  env.frame()
  assert.equal(heading(env), null)
  assert.equal(svg.querySelector('.hp-band-hl').getAttribute('visibility'), 'hidden')
  env.fire('pointermove', { target: svg, clientX: 400, clientY: 80, pointerType: 'mouse' })
  env.frame()
  assert.equal(heading(env), 'h3')
  assert.equal(svg.querySelector('.hp-band-hl').getAttribute('visibility'), 'visible')
})

// ---- Exact ties, key order and tab stops (spec/spec.md §6.5) ----

// goals builds a scatter plot whose series 1 (Goals, listed first) is drawn
// over the axes, in g.hp-marks.hp-above after the first g.hp-marks, which
// holds series 2 (Shots): Goals' dot at (50, 50) covers the Shots dot
// there. With swap, series 2 is the one in g.hp-marks.hp-above.
function goals(env, { swap = false } = {}) {
  const tips = {
    mode: 'xy',
    pts: [[50, 50], [50, 50], [80, 50]],
    rows: [
      { t: 'goal', k: '1', v: [[1, 'Goals', '1']] },
      { t: 'shot', k: '2', v: [[2, 'Shots', '2']] },
      { t: 'far', k: '3', v: [[2, 'Shots', '3']] },
    ],
  }
  const svg = env.chart({ tips })
  const below = env.el('g', { class: 'hp-marks' }, svg)
  const above = env.el('g', { class: 'hp-marks hp-above' }, svg)
  const g1 = env.el('g', { class: 'hp-series hp-s1', 'data-hp-series': 'Goals' }, swap ? below : above)
  const g2 = env.el('g', { class: 'hp-series hp-s2', 'data-hp-series': 'Shots' }, swap ? above : below)
  const goal = env.el('circle', { cx: 50, cy: 50 }, g1)
  const shot = env.el('circle', { cx: 50, cy: 50 }, g2)
  env.el('circle', { cx: 80, cy: 50 }, g2)
  return { svg, goal, shot }
}

test('of coincident dots the one drawn on top wins, for the pointer and a click', () => {
  let env = load()
  const { svg, goal } = goals(env)
  at(env, svg, 50, 50)
  assert.equal(heading(env), 'goal', 'the Above dot, listed first but drawn later')
  at(env, svg, 53, 46) // 5 units from both
  assert.equal(heading(env), 'goal')
  env.click(svg, 150, 100)
  assert.deepEqual(selects(env), [{ chart: 'c1', x: '1', series: 'Goals', index: 0 }])
  // The top dot hidden, the one under it wins.
  goal.display = 'none'
  at(env, svg, 50, 50)
  assert.equal(heading(env), 'shot')
  env.click(svg, 150, 100)
  assert.deepEqual(selects(env)[1], { chart: 'c1', x: '2', series: 'Shots', index: 1 })

  // Series 2 over the axes instead: it is on top, and wins.
  env = load()
  const other = goals(env, { swap: true })
  at(env, other.svg, 50, 50)
  assert.equal(heading(env), 'shot')
  env.click(other.svg, 150, 100)
  assert.deepEqual(selects(env), [{ chart: 'c1', x: '2', series: 'Shots', index: 1 }])
})

test('of coincident dots in drawing order the later point wins, and only an exact tie changes', () => {
  const env = load()
  const { svg, circles } = dots(env, [[50, 50], [50, 50], [50, 50], [60, 50], [61, 50]], { slots: [1, 1, 2, 2, 2] })
  at(env, svg, 50, 50)
  assert.equal(heading(env), 'p2', 'series 2 is drawn after series 1')
  circles[2].visibility = 'hidden'
  at(env, svg, 50, 50)
  assert.equal(heading(env), 'p1', 'within a series, data order is drawing order')
  // Nearer wins over later: 60.4 is 0.4 from p3 and 0.6 from p4.
  at(env, svg, 60.4, 50)
  assert.equal(heading(env), 'p3')
  at(env, svg, 60.5, 50)
  assert.equal(heading(env), 'p4')
  // The keyboard order is unchanged: by index at the same position.
  svg.focus()
  env.key('Escape')
  env.key('Home')
  assert.equal(env.live.textContent, 'p0: s1 50')
})

test('without the dots’ elements a tie goes to the later point', () => {
  const env = load()
  const tips = { mode: 'xy', pts: [[50, 50], [50, 50], [50, 50]], rows: ['a', 'b', 'c'].map((t) => row(t, '1', '2')) }
  const svg = env.chart({ tips })
  at(env, svg, 50, 50)
  assert.equal(heading(env), 'c')
  // With one element found, it still takes both to compare.
  const g = env.el('g', { class: 'hp-series hp-s1' }, env.el('g', { class: 'hp-marks' }, svg))
  env.el('circle', { cx: 50, cy: 50 }, g)
  env.setTips(svg, { ...tips, pts: [...tips.pts] }) // a new payload: the elements are found again
  at(env, svg, 50, 50)
  assert.equal(heading(env), 'c')
})

test('a key order ko steps through a scatter plot by y, bottom to top or top to bottom', () => {
  for (const [ko, right, ends] of [
    [undefined, ['b', 'd', 'c', 'a', 'a'], ['b', 'a']],
    ['y', ['b', 'a', 'c', 'd', 'd'], ['b', 'd']],
    ['y-desc', ['d', 'c', 'a', 'b', 'b'], ['d', 'b']],
    ['diagonal', ['b', 'd', 'c', 'a', 'a'], ['b', 'a']],
  ]) {
    const env = load()
    const svg = env.chart({ tips: { ...SCATTER, ko } })
    svg.focus()
    const heads = (keys) => keys.map((k) => (env.key(k), env.live.textContent.slice(0, 1)))
    assert.deepEqual(heads(['ArrowRight', 'ArrowRight', 'ArrowRight', 'ArrowRight', 'ArrowRight']), right, `ko ${ko}`)
    assert.deepEqual(heads(['Home', 'End']), ends, `ko ${ko}`)
    env.key('Escape')
    assert.deepEqual(heads(['ArrowLeft']), [ends[1]], `ko ${ko}: without an active point, from the end`)
  }
})

test('a key order ko of the payload of mode x or band changes nothing', () => {
  const env = load()
  const svg = env.chart({ tips: { ...line('a', 'b', 'c'), xs: [0, 100, 200], ko: 'y-desc' } })
  svg.focus()
  assert.deepEqual(['Home', 'ArrowRight', 'ArrowRight'].map((k) => (env.key(k), env.live.textContent.slice(0, 1))), ['a', 'b', 'c'])
})

// hiddenDots adds a scatter plot of two dots with id and tabindex (null for
// none) whose series group CSS hides; set g.display to '' to show them.
function hiddenDots(env, id, tabindex = '0', parent = env.doc.body) {
  const svg = env.chart({ id, parent, tips: { mode: 'xy', pts: [[10, 10], [20, 10]], rows: [row('a', '1', '1'), row('b', '2', '2')] } })
  if (tabindex == null) svg.removeAttribute('tabindex')
  else svg.setAttribute('tabindex', tabindex)
  const g = env.el('g', { class: 'hp-series hp-s1' }, env.el('g', { class: 'hp-marks' }, svg))
  for (const x of [10, 20]) env.el('circle', { cx: x, cy: 10 }, g)
  g.display = 'none'
  return { svg, g }
}

test('a chart whose points CSS all hides is no tab stop until one shows again', () => {
  const env = load()
  const { svg, circles, groups } = dots(env, LINE4, { slots: [1, 1, 2, 2] })
  const box = env.el('input', { type: 'checkbox' }, env.doc.body)
  const tab = () => svg.getAttribute('tabindex')
  groups[1].display = 'none'
  env.fire('change', { target: box })
  env.frame()
  assert.equal(tab(), '0', 'series 2 still shows')
  // The page's own handler runs after the document's capture listener: the
  // check waits a frame for it.
  env.fire('click', { target: box })
  groups[2].visibility = 'hidden'
  assert.equal(tab(), '0', 'not before the frame')
  env.frame()
  assert.equal(tab(), '-1')
  env.fire('click', { target: box })
  env.frame()
  assert.equal(tab(), '-1', 'still hidden')
  circles[3].visibility = 'visible'
  env.fire('change', { target: box })
  env.fire('click', { target: box })
  env.frame()
  assert.equal(tab(), '0', 'one dot shows again')
})

test('a focused chart whose points all hide keeps the focus', () => {
  const env = load()
  const { svg, groups } = dots(env, LINE4)
  svg.focus()
  env.key('Home')
  groups[1].display = 'none'
  env.fire('change', { target: env.doc.body })
  env.frame()
  assert.equal(svg.getAttribute('tabindex'), '-1')
  assert.equal(env.doc.activeElement, svg)
})

test('only a tabindex of 0 is taken, and only one the client took is given back', () => {
  const env = load()
  const charts = [null, '-1', '2', '0'].map((ti, i) => hiddenDots(env, `c${i}`, ti))
  const tabs = () => charts.map(({ svg }) => svg.getAttribute('tabindex'))
  env.fire('change', { target: env.doc.body })
  env.frame()
  assert.deepEqual(tabs(), [null, '-1', '2', '-1'])
  for (const { g } of charts) g.display = ''
  env.fire('change', { target: env.doc.body })
  env.frame()
  assert.deepEqual(tabs(), [null, '-1', '2', '0'], 'the server’s -1 stays')
  // A morph writes the server's 0 back while all is hidden: taken again.
  const last = charts[3]
  last.g.display = 'none'
  env.ext.htmx_after_swap()
  assert.equal(last.svg.getAttribute('tabindex'), '-1', 'after a swap')
  last.svg.setAttribute('tabindex', '0')
  env.ext.htmx_after_swap()
  assert.equal(last.svg.getAttribute('tabindex'), '-1')
  // The page set its own tabindex since: the client leaves it.
  last.svg.setAttribute('tabindex', '3')
  last.g.display = ''
  env.ext.htmx_after_swap()
  assert.equal(last.svg.getAttribute('tabindex'), '3')
  last.g.display = 'none'
  env.ext.htmx_after_swap()
  assert.equal(last.svg.getAttribute('tabindex'), '3')
})

test('with every point shown the tabindex is never written', () => {
  const env = load()
  const { svg, circles } = dots(env, LINE4)
  const sets = []
  const set = svg.setAttribute.bind(svg)
  svg.setAttribute = (k, v) => (sets.push(k), set(k, v))
  circles[0].display = 'none'
  env.fire('change', { target: env.doc.body })
  env.fire('click', { target: env.doc.body })
  env.frame()
  env.ext.htmx_after_swap()
  env.ext.htmx_history_cache_before_save(env.doc, { target: env.doc.body })
  env.ext.htmx_history_cache_after_save(env.doc, {})
  assert.deepEqual(sets, [])
})

test('charts hidden at load, or by a swap, are no tab stops, with or without htmx', () => {
  for (const htmx of [true, false]) {
    const env = load({ htmx, before: (env) => hiddenDots(env, 'early') })
    assert.equal(env.doc.getElementById('early').getAttribute('tabindex'), '-1', `htmx ${htmx}`)
  }
  const env = load()
  const { svg } = hiddenDots(env, 'late')
  assert.equal(svg.getAttribute('tabindex'), '0', 'not yet checked')
  env.ext.htmx_after_swap()
  assert.equal(svg.getAttribute('tabindex'), '-1')
})

test('in modes x and band a chart is no tab stop when every row’s entries are hidden', () => {
  const env = load()
  const { svg, groups } = sparse(env, { ...SPARSE, xs: [0, 100, 200], rows: SPARSE.rows.filter((r) => r.v.length) })
  const band = sparse(env, { ...SPARSE, mode: 'band', bw: 100 })
  band.svg.id = 'c2'
  // A row with no entries is not hidden, so the band chart keeps its stop.
  for (const g of [...groups, ...band.groups]) g.display = 'none'
  env.ext.htmx_after_swap()
  assert.equal(svg.getAttribute('tabindex'), '-1')
  assert.equal(band.svg.getAttribute('tabindex'), '0', 'a row without entries shows')
  groups[1].display = ''
  env.ext.htmx_after_swap()
  assert.equal(svg.getAttribute('tabindex'), '0')
})

test('charts with no points, no payload, no checkVisibility or in hx-ignore keep their tab stop', () => {
  let env = load()
  const empty = env.chart({ id: 'e', tips: { mode: 'xy', pts: [], rows: [] } })
  const bare = env.el('svg', { class: 'hp', id: 'b', tabindex: '0' }, env.doc.body)
  const nan = env.chart({ id: 'n', tips: { mode: 'xy', pts: [[null, 1]], rows: [row('a', '1', '1')] } })
  const ignored = hiddenDots(env, 'i', '0', env.el('div', { 'hx-ignore': '' }, env.doc.body))
  env.ext.htmx_after_swap()
  for (const svg of [empty, bare, nan, ignored.svg]) assert.equal(svg.getAttribute('tabindex'), '0', svg.id)
  env = load({ checkVisibility: false })
  const old = hiddenDots(env, 'o')
  env.ext.htmx_after_swap()
  assert.equal(old.svg.getAttribute('tabindex'), '0', 'every point shows')
})

test('hx-history-cache’s copy of the page keeps the server’s tabindex', () => {
  const env = load()
  const { svg, g } = hiddenDots(env, 'h')
  env.ext.htmx_after_swap()
  assert.equal(svg.getAttribute('tabindex'), '-1')
  env.ext.htmx_history_cache_before_save(env.doc, { target: env.doc.body })
  assert.equal(svg.getAttribute('tabindex'), '0', 'in the copy')
  env.ext.htmx_history_cache_after_save(env.doc, {})
  assert.equal(svg.getAttribute('tabindex'), '-1')
  // The copy, restored on Back: a new chart, still all hidden.
  const copy = hiddenDots(env, 'h2', '0', env.el('div'))
  env.doc.body.replaceChildren(copy.svg)
  env.ext.htmx_after_swap()
  assert.equal(copy.svg.getAttribute('tabindex'), '-1')
  copy.g.display = ''
  env.fire('click', { target: env.doc.body })
  env.frame()
  assert.equal(copy.svg.getAttribute('tabindex'), '0')
  assert.equal(g.display, 'none')
})

test('a tie between points without rows neither throws nor misses', () => {
  const env = load()
  const svg = env.chart({ tips: { mode: 'xy', pts: [[50, 50], [50, 50]] } })
  at(env, svg, 50, 50)
  assert.equal(env.internal.cur()?.i, 1, 'the later point')
  assert.equal(heading(env), null, 'no row, no tooltip')
})

test('a chart that is not rendered at all keeps its tab stop', () => {
  // A closed dialog, a hidden tab panel: its points are hidden with it, but
  // the chart is no tab stop anyway, and must be one once it shows.
  const env = load()
  const panel = env.el('div', {}, env.doc.body)
  const { svg, g } = hiddenDots(env, 'p', '0', panel)
  panel.display = 'none'
  env.ext.htmx_after_swap()
  assert.equal(svg.getAttribute('tabindex'), '0')
  panel.display = ''
  env.fire('click', { target: env.doc.body })
  env.frame()
  assert.equal(svg.getAttribute('tabindex'), '-1', 'shown, with every point hidden')
  panel.display = 'none'
  env.fire('click', { target: env.doc.body })
  env.frame()
  assert.equal(svg.getAttribute('tabindex'), '0', 'given back while the panel is hidden')
  panel.display = ''
  g.display = ''
  env.ext.htmx_after_swap()
  assert.equal(svg.getAttribute('tabindex'), '0')
})
