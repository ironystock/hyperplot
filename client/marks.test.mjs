// Tests for hx-plot-marks.js (spec/spec.md §6.5, §6.6, §6.8.8) beyond the
// conformance fixture's "marks" cases: how the pointer finds a keyed dot
// in mode x, what a pointer select then sends, and where data-hp-active
// goes, for the pointer and the keyboard, across swaps and history-cache
// copies. They run the real scripts against the fake browser in
// fakedom.mjs. Run with: node --test
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { load, Matrix } from './fakedom.mjs'

const plain = (v) => JSON.parse(JSON.stringify(v))
const NONE = { ctrlKey: false, metaKey: false, shiftKey: false, altKey: false }
const selects = (env) => plain(env.events.filter((e) => e.type === 'htmx:plot:select').map((e) => e.detail))
const active = (env) => env.doc.querySelectorAll('[data-hp-active]')

// flow builds a chart in hover mode x as the server draws a line beside two
// dot series: rows at viewBox x 10, 20, 30 and 40 (keys k0 to k3), the line
// Flow (slot 1, no keys) and dot series A (slot 2) and B (slot 3), whose
// dots are given as [row, y, key] (key null: the entry has none). The
// screen is the viewBox moved by (100, 50) unless ctm says otherwise.
function flow(env, { a = [], b = [], ctm, id = 'c1', parent } = {}) {
  const xs = [10, 20, 30, 40]
  const entry = (dots, slot, name, j) => {
    const d = dots.find(([r]) => r === j)
    return d ? [[slot, name, String(d[1]), ...(d[2] ? [d[2]] : [])]] : []
  }
  const rows = xs.map((_, j) => ({ t: `r${j}`, k: `k${j}`, v: [[1, 'Flow', '1'], ...entry(a, 2, 'A', j), ...entry(b, 3, 'B', j)] }))
  const svg = env.chart({ id, tips: { mode: 'x', xs, top: 0, bottom: 100, rows }, ...(ctm && { ctm }), ...(parent && { parent }) })
  const marks = env.el('g', { class: 'hp-marks' }, svg)
  const line = env.el('path', { class: 'hp-line', d: 'M10,50L40,50' }, env.el('g', { class: 'hp-series hp-s1', 'data-hp-series': 'Flow' }, marks))
  const series = (slot, name, dots) => {
    const g = env.el('g', { class: `hp-series hp-s${slot}`, 'data-hp-series': name }, marks)
    return dots.map(([j, y, key]) => env.el('circle', { class: 'hp-dot', cx: xs[j], cy: y, r: 4, ...(key && { 'data-hp-key': key }) }, g))
  }
  return { svg, line, a: series(2, 'A', a), b: series(3, 'B', b) }
}

// at moves a pointer to viewBox (x, y) of a chart moved by (100, 50).
function at(env, svg, x, y, pointerType = 'mouse') {
  env.fire('pointermove', { target: svg, clientX: x + 100, clientY: y + 50, pointerType })
  env.frame()
}

const row = (env) => env.internal.cur()?.i ?? -1

test('the companion registers once, only alongside a started core, and waits for an undecided one', () => {
  let env = load({ companions: ['marks'] })
  const hooks = env.window.hyperplot.marks
  assert.deepEqual(Object.keys(hooks).sort(), ['active', 'hit', 'pick'])
  env.run('marks')
  assert.equal(env.window.hyperplot.marks, hooks, 'a second copy does nothing')

  env = load({ companions: ['marks'], config: { extensions: 'sse' } })
  assert.equal(env.window.hyperplot.marks, undefined, 'the core was refused')

  let h
  env = load({
    companions: ['marks'],
    before(e) {
      e.doc.readyState = 'loading'
      h = e.window.htmx
      delete e.window.htmx
    },
  })
  assert.equal(env.window.hyperplot.marks, undefined, 'queued')
  env.window.htmx = h
  env.doc.readyState = 'interactive'
  env.fire('DOMContentLoaded')
  assert.ok(env.window.hyperplot.marks, 'started with the core')

  // Without htmx it works too.
  env = load({ htmx: false, companions: ['marks'] })
  const { svg, a } = flow(env, { a: [[0, 50, 'a0']] })
  at(env, svg, 14, 50)
  assert.deepEqual(active(env), [a[0]])
})

test('the nearest keyed dot within 6 px (24 for touch) makes its row the active one', () => {
  const env = load({ companions: ['marks'] })
  const { svg, a } = flow(env, { a: [[0, 50, 'a0'], [1, 95, 'a1']] })
  // 5.5 px right of A's dot at row 0, where the nearest x is row 1's.
  at(env, svg, 15.5, 50)
  assert.equal(row(env), 0)
  assert.deepEqual(active(env), [a[0]])
  assert.equal(svg.querySelector('.hp-crosshair').getAttribute('x1'), '10', 'the crosshair follows the row')
  // 6.5 px off: out of a mouse's reach, so the nearest x.
  at(env, svg, 16.5, 50)
  assert.equal(row(env), 1)
  assert.deepEqual(active(env), [])
  // A pen reaches 6 px too; a touch 24.
  at(env, svg, 16.5, 50, 'pen')
  assert.equal(row(env), 1)
  at(env, svg, 10, 70, 'touch')
  assert.equal(row(env), 0)
  assert.deepEqual(active(env), [a[0]], '20 px below the dot')
  at(env, svg, 10, 75, 'touch')
  assert.equal(row(env), 1, '25 px from the dot at row 0, 22.4 from the one at row 1')
  assert.deepEqual(active(env), [a[1]])
})

test('reach is in CSS px, whatever the chart’s scale', () => {
  const env = load({ companions: ['marks'] })
  // Drawn at twice its size: 6 px is 3 viewBox units.
  const { svg, a } = flow(env, { a: [[0, 50, 'a0']], ctm: new Matrix(2, 0, 0, 2, 0, 0) })
  const move = (x, y) => {
    env.fire('pointermove', { target: svg, clientX: 2 * x, clientY: 2 * y, pointerType: 'mouse' })
    env.frame()
  }
  a[0].setAttribute('r', 2) // drawn 4 px: the reach is 6
  move(12.9, 50)
  assert.deepEqual(active(env).length, 1)
  move(13.1, 50)
  assert.deepEqual(active(env).length, 0)
  a[0].setAttribute('r', 4) // drawn 8 px: the reach is 8, 4 units
  move(13.9, 50)
  assert.deepEqual(active(env).length, 1)
  move(14.1, 50)
  assert.deepEqual(active(env).length, 0)
})

test('a dot larger than the reach takes the pointer anywhere on it, its stroke included', () => {
  const env = load({ companions: ['marks'] })
  // A's dot at row 0 is r 12 with a stroke 2 wide: 13 px from its centre.
  const { svg, a, b } = flow(env, { a: [[0, 50, 'a0']], b: [[1, 50, 'b1']] })
  a[0].setAttribute('r', 12)
  a[0].setAttribute('stroke-width', 2)
  at(env, svg, 10, 62.9)
  assert.equal(row(env), 0)
  assert.deepEqual(active(env), [a[0]], '12.9 px below its centre')
  at(env, svg, 10, 63.1)
  assert.deepEqual(active(env), [], 'just outside r plus half the stroke')
  // 9 px below its centre a click selects it with its key, as in v0.18.0.
  env.click(svg, 110, 109)
  // Over the large dot's edge, a small dot's centre that is nearer wins.
  at(env, svg, 18, 50)
  assert.deepEqual(active(env), [b[0]], '8 px from A, 2 px from B')
  // A touch still reaches 24 px from it; a small dot, 6 from a mouse.
  at(env, svg, 10, 73, 'touch')
  assert.deepEqual(active(env), [a[0]])
  at(env, svg, 26.5, 50)
  assert.deepEqual(active(env), [], 'B (r 4) is 6.5 px away')
  // An r that is not a number gives no reach of its own.
  a[0].setAttribute('r', 'x')
  at(env, svg, 10, 59)
  assert.deepEqual(active(env), [])
  at(env, svg, 10, 55)
  assert.deepEqual(active(env), [a[0]])
  assert.deepEqual(selects(env), [{ chart: 'c1', x: 'k0', series: 'A', index: 0, key: 'a0', ...NONE }])
})

// triangle returns the d of a triangle of radius r at (x, y) as the server
// writes it: M{cx},{cy}H{cx}V{cy}, then its corners, the apex 1.555 r up.
const triangle = (x, y, r) => `M${x},${y}H${x}V${y}M${x},${y - 1.555 * r}L${x + 1.347 * r},${y + 0.778 * r}L${x - 1.347 * r},${y + 0.778 * r}Z`

// asSymbol draws the dot el as a triangle of radius r, in its place.
function asSymbol(env, el, r = 4) {
  const path = env.el('path', {
    class: 'hp-dot', d: triangle(+el.getAttribute('cx'), +el.getAttribute('cy'), r), 'stroke-width': 2, 'data-hp-symbol': 'triangle', 'data-hp-key': el.getAttribute('data-hp-key'),
  })
  el.parentNode.insertBefore(path, el)
  el.remove()
  return path
}

test('a dot drawn as a symbol is found, selected and marked as a circle is', () => {
  const env = load({ companions: ['marks'] })
  const { svg, a, b } = flow(env, { a: [[0, 50, 'a0'], [1, 50, 'a1']], b: [[1, 20, 'b1'], [2, 20, 'b2']] })
  const tri = asSymbol(env, a[1])
  at(env, svg, 21, 51)
  assert.equal(row(env), 1)
  assert.deepEqual(active(env), [tri])
  env.click(svg, 121, 101)
  assert.deepEqual(selects(env), [{ chart: 'c1', x: 'k1', series: 'A', index: 1, key: 'a1', ...NONE }])
  at(env, svg, 20, 21)
  assert.deepEqual(active(env), [b[0]])
  tri.display = 'none'
  at(env, svg, 20, 50)
  assert.deepEqual(active(env), [], 'hidden by CSS')
  tri.display = ''
  b[0].parentNode.display = 'none'
  svg.focus()
  env.key('Home')
  env.key('ArrowRight')
  assert.deepEqual(active(env), [tri], 'the keyboard’s dot of the one keyed entry')
})

test('a symbol’s reach covers it out to its farthest corner, its stroke included', () => {
  const env = load({ companions: ['marks'] })
  const { svg, a } = flow(env, { a: [[1, 50, 'a1']] })
  // r 10: the apex is 15.55 px up, and with half the stroke 16.55.
  const tri = asSymbol(env, a[0], 10)
  at(env, svg, 20, 33.5)
  assert.deepEqual(active(env), [tri], '16.5 px above its centre')
  at(env, svg, 20, 33.4)
  assert.deepEqual(active(env), [], '16.6 px')
  at(env, svg, 20, 66.5)
  assert.deepEqual(active(env), [tri], 'the reach is a circle, as a dot’s is')
})

test('only keyed dots count: no entry key, no row at its x, or hidden by CSS', () => {
  const env = load({ companions: ['marks'] })
  // A's dot at row 0 has no key in its entry; B's has one, 4 px further.
  const { svg, b } = flow(env, { a: [[0, 50, null]], b: [[0, 46, 'b0']] })
  at(env, svg, 10, 51)
  assert.deepEqual(active(env), [b[0]], 'A’s dot (1 px) is passed over for B’s (5 px)')
  // A dot drawn between rows is no keyed dot.
  b[0].setAttribute('cx', 15)
  at(env, svg, 15, 46)
  assert.deepEqual(active(env), [])
  b[0].setAttribute('cx', 10)
  // A dot the page's CSS hides (its classes, or its series) is passed over,
  // and visibility is asked only of dots in reach: a move by the hidden dot
  // asks once more than one far from every dot, on the same row.
  b[0].display = 'none'
  const checks = (y) => {
    const before = env.doc.visibilityChecks
    at(env, svg, 10, y)
    return env.doc.visibilityChecks - before
  }
  const far = checks(95)
  assert.equal(checks(46), far + 1)
  assert.deepEqual(active(env), [])
  b[0].display = ''
  b[0].parentNode.visibility = 'hidden'
  at(env, svg, 10, 46)
  assert.deepEqual(active(env), [])
})

test('the dot’s entry is the one whose slot’s group holds it', () => {
  const env = load({ companions: ['marks'] })
  // Row 0: A's entry has a key, B's has none; B's dot is the one near.
  const { svg } = flow(env, { a: [[0, 10, 'a0']], b: [[0, 50, null]] })
  at(env, svg, 10, 50)
  assert.deepEqual(active(env), [], 'B’s dot does not borrow A’s key')
  env.click(svg, 110, 100)
  assert.deepEqual(selects(env), [{ chart: 'c1', x: 'k0', series: '', index: 0, ...NONE }], 'and a click there sends no key')
})

test('of keyed dots at the same distance the later in document order wins; a nearer one always does', () => {
  const env = load({ companions: ['marks'] })
  const { svg, a, b } = flow(env, { a: [[0, 46, 'a0']], b: [[0, 54, 'b0']] })
  at(env, svg, 10, 50)
  assert.deepEqual(active(env), [b[0]])
  at(env, svg, 10, 49.9)
  assert.deepEqual(active(env), [a[0]])
})

test('a pointer select sends the active dot’s series and key, or no key; Enter and detail-0 clicks keep the row rule', () => {
  const env = load({ companions: ['marks'] })
  const { svg, line, a } = flow(env, { a: [[1, 80, 'a1']], b: [[1, 20, 'b1'], [2, 30, 'b2']] })
  env.click(a[0], 124, 130) // 4 px off A's dot, on it
  env.click(svg, 124, 130) // the same place, on the svg (pointer capture)
  env.click(line, 130, 100) // on the line, away from the dots
  env.click(svg, 130, 140) // row 2, off everything: B's is the one keyed entry
  env.click(svg, 130, 80, 1, { shiftKey: true }) // on B's dot at row 2, Shift held
  svg.focus()
  env.key('Home')
  env.key('ArrowRight')
  env.key('Enter') // row 1: two keyed entries
  env.key('ArrowRight')
  env.key('Enter') // row 2: one
  env.click(svg, 0, 0, 0) // detail 0: the keyboard point, by the row rule
  assert.deepEqual(selects(env), [
    { chart: 'c1', x: 'k1', series: 'A', index: 1, key: 'a1', ...NONE },
    { chart: 'c1', x: 'k1', series: 'A', index: 1, key: 'a1', ...NONE },
    { chart: 'c1', x: 'k2', series: 'Flow', index: 2, ...NONE },
    { chart: 'c1', x: 'k2', series: '', index: 2, ...NONE },
    { chart: 'c1', x: 'k2', series: 'B', index: 2, key: 'b2', ...NONE, shiftKey: true },
    { chart: 'c1', x: 'k1', series: '', index: 1, ...NONE },
    { chart: 'c1', x: 'k2', series: '', index: 2, key: 'b2', ...NONE },
    { chart: 'c1', x: 'k2', series: '', index: 2, key: 'b2', ...NONE },
  ])
})

test('a tap selects only the row its dot made active before the tap', () => {
  const env = load({ companions: ['marks'] })
  const { svg } = flow(env, { a: [[0, 50, 'a0']] })
  const tap = (x, y) => {
    env.fire('pointerdown', { target: svg, clientX: x + 100, clientY: y + 50, pointerType: 'touch' })
    env.frame()
    env.click(svg, x + 100, y + 50)
  }
  tap(25, 50) // 15 px right of the dot: its row, shown
  assert.deepEqual(selects(env), [])
  assert.equal(row(env), 0)
  tap(25, 50)
  assert.deepEqual(selects(env), [{ chart: 'c1', x: 'k0', series: 'A', index: 0, key: 'a0', ...NONE }])
})

test('the keyboard marks the dot of the row’s one keyed entry, the one whose key Enter sends', () => {
  const env = load({ companions: ['marks'] })
  const { svg, a, b } = flow(env, { a: [[0, 50, 'a0'], [1, 50, 'a1']], b: [[1, 20, 'b1'], [2, 20, 'b2']] })
  svg.focus()
  env.key('Home')
  assert.deepEqual(active(env), [a[0]])
  env.key('ArrowRight')
  assert.deepEqual(active(env), [], 'two keyed entries: none')
  b[0].parentNode.display = 'none' // the page's CSS hides B: A's is the one left
  env.key('ArrowLeft')
  env.key('ArrowRight')
  assert.deepEqual(active(env), [a[1]])
  b[0].parentNode.display = ''
  env.key('End')
  assert.deepEqual(active(env), [], 'row 3 has no keyed entry')
  env.key('ArrowLeft')
  assert.deepEqual(active(env), [b[1]])
  env.key('Escape')
  assert.deepEqual(active(env), [], 'removed on hide')
})

test('band mode marks nothing; mode xy marks the keyed point the pointer or the keyboard is on', () => {
  let env = load({ companions: ['marks'] })
  const band = env.chart({ tips: { mode: 'band', xs: [50], bw: 40, top: 0, bottom: 100, rows: [{ t: 'a', k: 'a', v: [[1, 'A', '1', 'x1']] }] } })
  env.el('rect', { class: 'hp-bar', 'data-hp-key': 'x1' }, env.el('g', { class: 'hp-series hp-s1', 'data-hp-series': 'A' }, env.el('g', { class: 'hp-marks' }, band)))
  band.focus()
  env.key('Home')
  assert.deepEqual(active(env), [])

  env = load({ companions: ['marks'] })
  const pts = [[10, 10], [30, 10], [50, 10]]
  const rows = pts.map(([x], i) => ({ t: `p${i}`, k: String(x), ...(i !== 1 && { p: `key${i}` }), v: [[1, 'S', '1']] }))
  const svg = env.chart({ tips: { mode: 'xy', pts, rows } })
  const g = env.el('g', { class: 'hp-series hp-s1', 'data-hp-series': 'S' }, env.el('g', { class: 'hp-marks' }, svg))
  const circles = pts.map(([x, y]) => env.el('circle', { class: 'hp-dot', cx: x, cy: y, r: 4 }, g))
  at(env, svg, 11, 10)
  assert.deepEqual(active(env), [circles[0]])
  at(env, svg, 31, 10)
  assert.deepEqual(active(env), [], 'a point without a key')
  svg.focus()
  env.key('End')
  assert.deepEqual(active(env), [circles[2]])
  circles[2].display = 'none' // hidden since: the next render shows nothing
  env.fireWindow('resize')
  assert.deepEqual(active(env), [])
  env.key('Home')
  assert.deepEqual(active(env), [circles[0]])
})

test('the mark leaves when the pointer leaves and moves to the next active mark', () => {
  const env = load({ companions: ['marks'] })
  const { svg, a } = flow(env, { a: [[0, 50, 'a0'], [2, 50, 'a2']] })
  at(env, svg, 10, 50)
  assert.deepEqual(active(env), [a[0]])
  at(env, svg, 30, 50)
  assert.deepEqual(active(env), [a[1]])
  assert.equal(a[0].hasAttribute('data-hp-active'), false)
  env.fire('pointerout', { target: svg, relatedTarget: env.doc.body, pointerType: 'mouse' })
  assert.deepEqual(active(env), [])
})

test('a swap that drops the attribute gets it back; a history-cache copy never has it', () => {
  const env = load({ companions: ['marks'] })
  const wrap = env.el('div', {}, env.doc.body)
  const { svg, a } = flow(env, { a: [[0, 50, 'a0']], parent: wrap })
  at(env, svg, 10, 50)
  // A morph keeps the circle and removes what the server did not write.
  const task = { type: 'main', target: wrap, swapSpec: { style: 'innerMorph' } }
  env.ext.htmx_before_swap(wrap, { ctx: {}, tasks: [task] })
  a[0].removeAttribute('data-hp-active')
  env.ext.htmx_before_settle(wrap, { task })
  assert.deepEqual(active(env), [a[0]], 'redrawn inside the swap')
  env.ext.htmx_after_swap(wrap, { ctx: {} })
  assert.deepEqual(active(env), [a[0]])

  let copy
  env.ext.htmx_history_cache_before_save(env.doc, { target: env.doc.body })
  copy = active(env)
  env.ext.htmx_history_cache_after_save(env.doc, {})
  assert.deepEqual(copy, [], 'left out of the copy')
  assert.deepEqual(active(env), [a[0]], 'and back once it is taken')

  // A copy taken some other way and restored: the stale mark goes with the
  // next mark that moves.
  const stale = env.el('circle', { 'data-hp-active': '' }, env.doc.body)
  at(env, svg, 30, 90)
  assert.deepEqual(active(env), [])
  assert.equal(stale.hasAttribute('data-hp-active'), false)
})

test('a swap that replaces the chart, and drops a dot before the pointer’s, marks the new dot under the pointer', () => {
  const env = load({ companions: ['marks'] })
  const wrap = env.el('div', {}, env.doc.body)
  const old = flow(env, { a: [[0, 50, 'a0'], [1, 50, 'a1']], parent: wrap })
  at(env, old.svg, 20, 52)
  assert.deepEqual(active(env), [old.a[1]])
  // An innerHTML swap: a new chart with the same id, a0 gone, so a morph by
  // position would have put a1's dot where a0's was.
  const task = { type: 'main', target: wrap, swapSpec: { style: 'innerHTML' } }
  env.ext.htmx_before_swap(wrap, { ctx: {}, tasks: [task] })
  old.svg.remove()
  const now = flow(env, { a: [[1, 50, 'a1']], parent: wrap })
  env.ext.htmx_before_settle(wrap, { task })
  env.ext.htmx_after_swap(wrap, { ctx: {} })
  env.frame()
  const got = active(env)
  assert.equal(got.length, 1)
  assert.equal(got[0], now.a[0])
  assert.equal(got[0].isConnected, true)
  assert.equal(got[0].getAttribute('data-hp-key'), 'a1')
  assert.equal(row(env), 1)
  // The pointer's dot gone in the next frame: no mark, the row by x.
  env.ext.htmx_before_swap(wrap, { ctx: {}, tasks: [task] })
  now.svg.remove()
  flow(env, { a: [[0, 50, 'a0']], parent: wrap })
  env.ext.htmx_before_settle(wrap, { task })
  env.ext.htmx_after_swap(wrap, { ctx: {} })
  env.frame()
  assert.deepEqual(active(env), [])
  assert.equal(row(env), 1)
})

test('with the brush companion, the click that ends a brush still selects nothing', () => {
  const env = load({ companions: ['brush', 'marks'] })
  const wrap = env.el('div', { 'hx-plot:brush': '' }, env.doc.body)
  const { svg } = flow(env, { a: [[0, 50, 'a0']], parent: wrap })
  svg.setAttribute('data-hp', '1')
  svg.setAttribute('data-hp-plot', '0 0 50 100')
  svg.setAttribute('data-hp-x', 'linear 0 50')
  env.drag(svg, 110, 140, 100)
  assert.equal(env.events.filter((e) => e.type === 'htmx:plot:brush').length, 1)
  assert.deepEqual(selects(env), [])
  // A plain click on the dot afterwards selects it.
  env.click(svg, 110, 100)
  assert.deepEqual(selects(env), [{ chart: 'c1', x: 'k0', series: 'A', index: 0, key: 'a0', ...NONE }])
})
