// Tests for hover mode el in hx-plot.js (spec/spec.md §3.5.1, §6.5, §6.6):
// charts whose marks are hit themselves, on hand-written charts that take
// the paths a pie does not (row bands outside every series group, targets
// that are not paths, charts that animate). conformance.test.mjs runs a
// pie's fixture, and browser/el.browser.mjs what needs real hit testing.
// Run with: node --test
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { load, Matrix } from './fakedom.mjs'

const plain = (v) => JSON.parse(JSON.stringify(v))

// bands is a chart as a server draws horizontal bars: one hit-only target
// per category across the plot, outside the series groups, a bar per series
// over it, and rows that list every series. The third row has no target,
// and the fourth no position.
const TIPS = {
  mode: 'el',
  pts: [[50, 10], [50, 30], [50, 90], ['x', 1]],
  rows: ['A', 'B', 'C', 'D'].map((k, i) => ({ t: k, k, v: [[1, '2025', `${i}`], [2, '2026', `${10 + i}`]] })),
}
const bands = (tips = TIPS, cls = 'hp') =>
  `<svg id="b" class="${cls}" tabindex="0" data-hp="1" data-hp-plot="0 0 100 100"><g class="hp-marks">` +
  '<rect id="b-e-a" class="hp-hit" data-hp-i="0"/><path id="b-e-b" class="hp-hit" data-hp-i="1" d="M0,20H100V40H0Z"/>' +
  '<g class="hp-series hp-s1" data-hp-series="2025"><path id="b-b-1-a" d=""/></g>' +
  '<g class="hp-series hp-s2" data-hp-series="2026"><path id="b-b-2-a" d=""/></g></g>' +
  `<g class="hp-hover"><metadata class="hp-tips">${JSON.stringify(tips)}</metadata></g></svg>`

function page({ xml = bands(), ...opts } = {}) {
  const env = load(opts)
  const box = env.el('div', {}, env.doc.body)
  const svg = env.parse(xml, box)
  svg.ctm = new Matrix(1, 0, 0, 1, 100, 50)
  const q = (s) => svg.querySelector(s)
  q('rect').bbox = { x: 0, y: 0, width: 100, height: 20 }
  const move = (x, y, over = [], pointerType = 'mouse') => {
    env.doc.under = over
    env.fire('pointermove', { target: svg.contains(over[0]) ? over[0] : svg, clientX: x, clientY: y, pointerType })
    env.frame()
    return env.internal.cur()?.i ?? -1
  }
  return { env, svg, box, q, move }
}

// swap runs the hooks of a morph swap of box, with change() as the morph.
function swap(env, box, change = () => {}, swapSpec = {}) {
  const task = { type: 'main', target: box, swapSpec: { style: 'innerMorph', ...swapSpec } }
  const ctx = {}
  env.ext.htmx_before_swap(box, { ctx, tasks: [task] })
  change()
  env.ext.htmx_before_settle(box, { task })
  env.ext.htmx_after_swap(box, { ctx })
}

test('a pointer activates the topmost target under it, past what is none', () => {
  const { env, svg, q, move } = page()
  const other = env.el('g', { class: 'hp-marks' }, env.doc.body) // not of this chart
  const foreign = env.el('path', { 'data-hp-i': '1' }, other)
  assert.equal(move(110, 55, [foreign, q('#b-b-1-a'), q('#b-e-a'), svg]), 0)
  assert.equal(move(110, 80, [q('#b-e-b')]), 1)
  assert.deepEqual([...env.tip.children].map((r) => r.textContent), ['B', '12025', '112026'])
})

test('a pointer off every target activates the nearest anchor within its reach', () => {
  const { move } = page()
  assert.equal(move(150 + 12, 140), 2)
  assert.equal(move(150 + 13, 140), -1)
  assert.equal(move(150 + 24, 140, [], 'touch'), 2)
  assert.equal(move(150 + 25, 140, [], 'touch'), -1)
})

test('an index that names no row, or a row without a position, is not hit', () => {
  const { svg, q, move } = page()
  for (const i of ['7', '-1', 'x', '']) {
    q('#b-e-a').setAttribute('data-hp-i', i)
    svg.querySelector('metadata').textContent += ' ' // a new payload, so the targets are read again
    assert.equal(move(110, 55, [q('#b-e-a')]), -1, i)
  }
  // Row 3 has no position to show it at.
  q('#b-e-a').setAttribute('data-hp-i', '3')
  assert.equal(move(110, 55, [q('#b-e-a')]), -1)
})

test('the outline copies a path, boxes any other target, and rings a row without one, over a halo', () => {
  const { q, svg, move } = page()
  const outline = () => ['.hp-halo', '.hp-focus'].map((c) => q(c)?.getAttribute('d'))
  const same = (d) => assert.deepEqual(outline(), [d, d])
  move(110, 80, [q('#b-e-b')])
  same('M0,20H100V40H0Z')
  move(110, 55, [q('#b-e-a')])
  same('M-2,-2h104v24h-104Z')
  move(150, 140)
  same('M43,90a7,7 0 1 0 14,0a7,7 0 1 0-14,0')
  const kids = q('.hp-hover').children.map((e) => e.getAttribute('class'))
  assert.deepEqual(kids, ['hp-tips', 'hp-halo', 'hp-focus'], 'the halo under the outline')
  for (const c of ['.hp-halo', '.hp-focus']) {
    const e = q(c)
    assert.deepEqual([e.localName, e.getAttribute('fill'), e.getAttribute('pointer-events'), e.getAttribute('vector-effect')], ['path', 'none', 'none', 'non-scaling-stroke'])
  }
  move(300, 300)
  assert.deepEqual(['.hp-halo', '.hp-focus'].map((c) => q(c).getAttribute('visibility')), ['hidden', 'hidden'])
  assert.equal(svg.querySelectorAll('path.hp-focus').length, 1)
})

test('the tooltip follows a mouse on both axes, and stays at the anchor for touch, keys and reduced motion', () => {
  const at = (env) => [env.tip.style.left, env.tip.style.top]
  const anchor = ['162px', '128px'] // (150, 80) + 12, and 80 + 12 below it
  let p = page()
  p.move(110, 85, [p.q('#b-e-b')])
  assert.deepEqual(at(p.env), ['122px', '33px'])
  p.move(130, 87, [p.q('#b-e-b')])
  assert.deepEqual(at(p.env), ['142px', '35px'])
  p = page()
  p.move(110, 85, [p.q('#b-e-b')], 'touch')
  assert.deepEqual(at(p.env), [anchor[0], '28px'])
  p = page({ reducedMotion: true })
  p.move(110, 85, [p.q('#b-e-b')])
  assert.deepEqual(at(p.env), [anchor[0], '28px'])
  p = page()
  p.svg.focus()
  p.env.key('Home')
  p.env.key('ArrowDown')
  assert.deepEqual(at(p.env), [anchor[0], '28px'])
})

test('keys step in row order, over rows without a position, and leave steps past an end to the page', () => {
  const { env, svg } = page()
  svg.focus()
  const step = (key) => {
    const e = env.key(key)
    return [env.live.textContent.slice(0, 1), e.defaultPrevented]
  }
  assert.deepEqual(step('ArrowDown'), ['A', true])
  assert.deepEqual(step('ArrowUp'), ['A', false])
  assert.deepEqual(step('ArrowLeft'), ['A', false])
  assert.deepEqual(step('ArrowDown'), ['B', true])
  assert.deepEqual(step('ArrowRight'), ['C', true])
  assert.deepEqual(step('ArrowDown'), ['C', false], 'row D has no position')
  assert.deepEqual(step('ArrowUp'), ['B', true])
  assert.deepEqual(step('End'), ['C', true])
  assert.deepEqual(step('PageDown'), ['C', false])
  assert.equal(env.live.textContent, 'C: 2025 2, 2026 12')
})

test('a key step scrolls the target of its row into view, by the least distance; a pointer and a swap scroll nothing', () => {
  const { env, svg, q, move, box } = page()
  const seen = []
  for (const s of ['a', 'b']) q('#b-e-' + s).scrollIntoView = (o) => seen.push([s, plain(o)])
  move(110, 80, [q('#b-e-b')])
  svg.focus()
  env.key('Home')
  env.key('ArrowDown')
  env.key('End') // a row without a target
  assert.deepEqual(seen, [['a', { block: 'nearest' }], ['b', { block: 'nearest' }]])
  env.key('Home')
  swap(env, box, () => {})
  env.timers()
  assert.equal(env.internal.cur().i, 0)
  assert.equal(seen.length, 3, 'one more, for the key alone')
})

test('ArrowDown and ArrowUp stay the page’s in the other modes', () => {
  const env = load()
  const svg = env.chart({ tips: { mode: 'x', xs: [0, 1], rows: [{ t: 'a', v: [] }, { t: 'b', v: [] }] } })
  svg.focus()
  assert.equal(env.key('ArrowDown').defaultPrevented, false)
  assert.equal(env.internal.cur(), null)
})

test('rows CSS hides are passed over, and a step with only hidden rows left is the page’s', () => {
  const { env, svg, q, move } = page()
  q('#b-e-b').display = 'none'
  assert.equal(move(110, 80, [q('#b-e-b')]), -1)
  svg.focus()
  env.key('Home')
  env.key('ArrowDown')
  assert.equal(env.internal.cur().i, 2, 'from A over B to C')
  q('#b-e-a').visibility = 'hidden'
  assert.equal(env.key('ArrowUp').defaultPrevented, false)
  assert.equal(env.internal.cur().i, 2)
  // A hidden series group's entries are left out, as in mode band.
  q('g.hp-s1').display = 'none'
  env.key('End')
  assert.equal(env.live.textContent, 'C: 2026 12')
  q('g.hp-s2').display = 'none'
  assert.equal(env.key('End').defaultPrevented, false, 'every row is hidden')
})

test('select names the clicked series, else that of the row’s target, else that of its entry’s slot', () => {
  const selected = (env) => plain(env.events.filter((e) => e.type === 'htmx:plot:select').map(({ detail: d }) => [d.x, d.series, d.index]))
  const { env, svg, q } = page()
  env.doc.under = [q('#b-b-2-a'), q('#b-e-a')]
  env.click(q('#b-b-2-a'), 110, 55) // on a bar over the band
  env.doc.under = [q('#b-e-a')]
  env.click(q('#b-e-a'), 190, 55) // on the band beside it
  svg.focus()
  env.key('Home')
  env.key('Enter')
  assert.deepEqual(selected(env), [['A', '2026', 0], ['A', '', 0], ['A', '', 0]])

  // A target inside a group, and a row without one whose entry names a slot.
  const p = page()
  p.svg.querySelector('metadata').textContent = JSON.stringify({
    mode: 'el',
    pts: [[10, 10], [50, 90], [90, 10]],
    rows: [{ t: 'a', k: 'a', v: [[2, '', '1']] }, { t: 'b', k: 'b', v: [[2, '', '0']] }, { t: 'c', k: 'c', v: [[0, '', '0']] }],
  })
  for (const e of p.svg.querySelectorAll('[data-hp-i]')) e.removeAttribute('data-hp-i')
  p.q('#b-b-1-a').setAttribute('data-hp-i', '0')
  p.svg.focus()
  for (const key of ['Home', 'Enter', 'ArrowDown', 'Enter', 'ArrowDown', 'Enter']) p.env.key(key)
  assert.deepEqual(selected(p.env), [['a', '2025', 0], ['b', '2026', 1], ['c', '', 2]])
})

test('the select of a row band carries the point key of the clicked bar’s entry, or of its row’s one keyed entry', () => {
  // A band row's entries may carry keys (spec §3.5), as in mode band.
  const tips = { ...TIPS, rows: TIPS.rows.map((r) => ({ ...r, v: [[...r.v[0], 'k25'], r.k === 'A' ? [...r.v[1], 'k26'] : r.v[1]] })) }
  const { env, q } = page({ xml: bands(tips) })
  const keys = () => env.events.filter((e) => e.type === 'htmx:plot:select').map((e) => e.detail.key)
  const click = (over) => {
    env.doc.under = over
    env.click(over[0], 110, 55)
  }
  click([q('#b-b-1-a'), q('#b-e-a')])
  click([q('#b-b-2-a'), q('#b-e-a')])
  click([q('#b-e-a')]) // two keys in the row, and no bar to tell them apart
  click([q('#b-e-b')])
  assert.deepEqual(keys(), ['k25', 'k26', undefined, 'k25'])
})

// groups is a treemap's payload: rows named by a leaf k and its group ky.
const groups = (...pairs) => ({
  mode: 'el',
  pts: pairs.map((_, i) => [50, 10 + 20 * i]),
  rows: pairs.map(([ky, k]) => ({ t: `${ky}, ${k}`, k, ky, v: [[1, 'Spend', '1']] })),
})

test('a select sends the row’s second key as y, and leaves it out of a row without one', () => {
  const details = ({ env, svg }, ...keys) => {
    svg.focus()
    for (const k of keys) env.key(k)
    return env.events.filter((e) => e.type === 'htmx:plot:select').map((e) => plain(e.detail))
  }
  const [a, b] = details(page({ xml: bands(groups(['g', 'x'], ['h', 'x'])) }), 'Home', 'Enter', 'ArrowDown', 'Enter')
  assert.deepEqual([a.x, a.y, a.index], ['x', 'g', 0])
  assert.deepEqual([b.x, b.y, b.index], ['x', 'h', 1])
  const [c] = details(page(), 'Home', 'Enter')
  assert.equal('y' in c, false)
})

test('a keyboard reader stays on the row with both keys when a swap reorders them', () => {
  const { env, svg, box, q } = page({ xml: bands(groups(['g', 'x'], ['g', 'y'], ['h', 'x'], ['h', 'y'])) })
  const next = (tips) => swap(env, box, () => (q('metadata').textContent = JSON.stringify(tips)))
  svg.focus()
  for (const k of ['Home', 'ArrowDown', 'ArrowDown']) env.key(k)
  assert.equal(env.internal.cur().i, 2)
  // The leaf x of g is nearer to where the reader was than h's.
  next(groups(['h', 'x'], ['h', 'y'], ['g', 'x'], ['g', 'y']))
  assert.equal(env.internal.cur().i, 0)
  // h's x is gone: the reader stays at that place, not on another x.
  next(groups(['h', 'y'], ['g', 'x'], ['g', 'y']))
  assert.equal(env.internal.cur().i, 0)
  assert.equal(env.internal.tips(svg).rows[0].k, 'y')
})

test('a swap under a resting pointer hits again at once, and once more when an animated chart has settled', () => {
  for (const anim of [false, true]) {
    const { env, box, q, move } = page({ xml: bands(TIPS, anim ? 'hp hp-anim' : 'hp') })
    move(110, 55, [q('#b-e-a')])
    env.timers()
    swap(env, box, () => (env.doc.under = [q('#b-e-b')]))
    assert.equal(env.internal.cur().i, 1)
    env.doc.under = [q('#b-e-a')]
    env.timers()
    assert.equal(env.internal.cur().i, anim ? 0 : 1)
  }
})

test('the later hit waits out a view transition', () => {
  const { env, box, q, move } = page({ xml: bands(TIPS, 'hp hp-anim') })
  move(110, 55, [q('#b-e-a')])
  const task = { type: 'main', target: box, swapSpec: { style: 'innerMorph' } }
  const ctx = {}
  env.ext.htmx_before_swap(box, { ctx, tasks: [task] })
  env.ext.htmx_before_viewTransition()
  env.ext.htmx_before_settle(box, { task })
  env.doc.under = []
  env.timers()
  assert.equal(env.internal.cur()?.i, 0, 'the pointer is over a snapshot: nothing changes')
  env.doc.under = [q('#b-e-b')]
  env.ext.htmx_after_viewTransition()
  env.ext.htmx_after_swap(box, { ctx })
  assert.equal(env.internal.cur().i, 1)
})

test('targets replaced by a swap are found again', () => {
  const { env, svg, box, q, move } = page()
  move(110, 80, [q('#b-e-b')])
  swap(env, box, () => {
    const marks = q('g.hp-marks')
    q('#b-e-b').remove()
    const next = env.el('path', { id: 'b-e-b', class: 'hp-hit', 'data-hp-i': '1', d: 'M0,20H90V40H0Z' }, marks)
    env.doc.under = [next]
    for (const c of ['.hp-halo', '.hp-focus']) q(c).remove() // as a morph does
  })
  assert.equal(q('.hp-focus').getAttribute('d'), 'M0,20H90V40H0Z')
  assert.equal(svg.querySelectorAll('.hp-halo').length, 1)
})

test('the history cache’s copy holds neither the outline nor its halo, and the page keeps them', () => {
  const { env, q, move } = page()
  move(110, 80, [q('#b-e-b')])
  env.ext.htmx_history_cache_before_save(env.doc, { target: env.doc.body })
  assert.equal(env.doc.querySelectorAll('.hp-halo,.hp-focus').length, 0)
  env.ext.htmx_history_cache_after_save(env.doc, {})
  assert.deepEqual(q('.hp-hover').children.map((e) => e.getAttribute('class')), ['hp-tips', 'hp-halo', 'hp-focus'])
})

test('in mode el a tooltip key carries the symbol of its series group, with or without a target', () => {
  const { env, q, move } = page()
  const symbols = () => env.tip.children.slice(1).map((r) => r.children[0].getAttribute('data-hp-symbol'))
  q('g.hp-s2').setAttribute('data-hp-symbol', 'diamond')
  // The row lists both series, so the target's own symbol says nothing.
  q('#b-e-b').setAttribute('data-hp-symbol', 'x')
  assert.equal(move(110, 80, [q('#b-e-b')]), 1)
  assert.deepEqual(symbols(), [null, 'diamond'])
  q('#b-e-b').remove()
  assert.equal(move(110, 55, [q('#b-e-a')]), 0)
  assert.deepEqual(symbols(), [null, 'diamond'])
})

test('a tooltip key takes hp-neutral from its series group, and no other hp class', () => {
  const { env, q, move } = page()
  q('g.hp-s1').setAttribute('class', 'hp-series hp-s1 hp-neutral hp-neutrals mine HP-x')
  move(110, 80, [q('#b-e-b')])
  assert.equal(env.tip.children[1].children[0].className, 'hp-key hp-s1 hp-neutral mine')
})
