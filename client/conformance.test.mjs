// The client expectations of the conformance fixtures (spec/conformance,
// spec/spec.md): every "client" section of a checks.json and the "client"
// cases of params.json, run against the reference files through the real
// scripts (hx-plot.js and hx-plot-brush.js, and for a "marks" section also
// hx-plot-marks.js) in the fake browser of fakedom.mjs. Each reference
// chart is drawn 1:1, so client coordinates are viewBox coordinates,
// unless a case gives a scale. Run with: node --test
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { load, Matrix } from './fakedom.mjs'

globalThis.__HYPERPLOT_TEST__ = true
await import('./hx-plot.js')
const { parseTips, frameOf, slideOf, announcement } = globalThis.__hyperplotTest

const FIXTURES = new URL('../spec/conformance/', import.meta.url)
const read = (path) => readFileSync(new URL(path, FIXTURES), 'utf8')
const json = (path) => JSON.parse(read(path))
const plain = (v) => JSON.parse(JSON.stringify(v))
const near = (got, want, tol, what) => assert.ok(Math.abs(got - want) <= tol, `${what}: ${got} != ${want}`)

const CHARTS = [
  'line-time',
  'bars-band',
  'scatter-xy',
  'escaping',
  'empty',
  'waterfall-band',
  'box-band',
  'candle-time',
  'series-class',
  'markers-time',
  'annotations-linear',
  'annotations-shape',
  'bubble-xy',
  'cells-xy',
  'dot-keys-xy',
  'dot-symbols-xy',
  'keyorder-xy',
  'bar-keys-band',
  'dot-keys-x',
  'log-y',
  'log-x',
  'bins-linear',
  'pie-el',
  'hbar-el',
  'funnel-el',
  'treemap-el',
  'bullet-band',
  'bullet-el',
  'gauge-el',
  'heatmap-el',
  'radar-el',
  'units-el',
  'dumbbell-band',
  'slope-band',
  'diverging-band',
]

// (multiples has panels in place of a chart: its tests are its own, below.)

// SLIDES are the fixtures drawn as frames of a sliding window: their client
// sections hold slide decisions and the anchored elements of a slide. The log
// fixtures are charts too, whose decisions are between their reference and
// frames given by their attributes, and a horizontal chart's two frames are
// one, which no x scale lets slide.
const SLIDES = ['slide', 'annotations-time', 'above-time', 'log-y', 'log-x', 'bins-time', 'hbar-el', 'bullet-el']

// page loads the client and a fixture's chart (or the chart xml), inside an
// element with hx-plot:brush that is also the swap target, with the
// companions named (by default the brush) and drawn at scale.
function page(file, xml = read(file), { companions = ['brush'], scale = 1 } = {}) {
  const env = load({ companions })
  const wrap = env.el('div', { 'hx-plot:brush': '' }, env.doc.body)
  const svg = env.parse(xml, wrap)
  svg.ctm = new Matrix(scale, 0, 0, scale, 0, 0)
  return { env, svg, wrap }
}

const MARKS = ['brush', 'marks']

// cover puts the elements that the selectors over name under the pointer,
// topmost first: what hit testing finds there (mode el, spec §6.5), which
// the fake browser cannot tell without a layout.
function cover(env, svg, over = []) {
  env.doc.under = over.map((sel) => {
    const el = svg.querySelector(sel)
    assert.ok(el, sel)
    return el
  })
}

// tap sends two touch taps at client (x, y) on target, as a browser fires
// them (pointerdown, a frame, click): the first shows the tooltip, the
// second selects (spec §6.6).
function tap(env, target, x, y) {
  for (let n = 0; n < 2; n++) {
    env.fire('pointerdown', { target, clientX: x, clientY: y, pointerId: 9, pointerType: 'touch', button: 0 })
    env.frame()
    env.click(target, x, y)
  }
}

// runSelect runs one select expectation of a fixture on a new page and
// checks the select it dispatches (or none), its parameters, and, when
// given, the element that carries data-hp-active.
function runSelect(file, s, companions) {
  const { env, svg } = page(file, undefined, { companions, scale: s.scale })
  // What the page's CSS hides (display: none), before anything else.
  for (const sel of s.hide || []) {
    const els = svg.querySelectorAll(sel)
    assert.ok(els.length, sel)
    for (const el of els) el.display = 'none'
  }
  svg.focus()
  for (const k of s.keys || []) env.key(k)
  const at = s.click || s.tap
  if (at) {
    const target = s.target === 'svg' ? svg : svg.querySelector(s.target)
    assert.ok(target, s.target)
    if (s.over) cover(env, svg, s.over)
    else if (target !== svg) env.doc.under = [target]
    if (s.tap) tap(env, target, at[0], at[1])
    else env.click(target, at[0], at[1], s.clickDetail ?? 1, s.modifiers)
  }
  const got = gestures(env, 'htmx:plot:select')
  assert.deepEqual(plain(got.map((e) => e.detail)), s.detail ? [{ ...NO_MODIFIERS, ...s.detail }] : [], s.note)
  if (s.params) {
    const body = requestFor(env, got[0])
    assert.deepEqual(Object.fromEntries(body), s.params)
    if (s.query) assert.equal(new URLSearchParams(body).toString(), s.query)
  }
  if (s.active !== undefined) checkActive(env, svg, s.active, s.note)
}

// checkActive checks that the element sel names (none for null) is the one
// that carries data-hp-active.
function checkActive(env, svg, sel, note) {
  const want = sel == null ? null : svg.querySelector(sel)
  assert.ok(sel == null || want, sel)
  // (Compared by identity: a failing deepEqual would print the whole tree.)
  const got = env.doc.querySelectorAll('[data-hp-active]')
  const name = (el) => (el ? `${el.localName} ${el.getAttribute('data-hp-key') ?? ''}` : 'none')
  assert.equal(got.length, want ? 1 : 0, `${note}: ${got.map(name)}`)
  assert.ok(!want || got[0] === want, `${note}: ${name(got[0])} for ${name(want)}`)
  if (want) assert.equal(want.getAttribute('data-hp-active'), '')
}

const gestures = (env, type) => env.events.filter((e) => e.type === type)

// The modifier flags of a select's detail (spec §6.6), false unless an
// expectation says otherwise.
const NO_MODIFIERS = { ctrlKey: false, metaKey: false, shiftKey: false, altKey: false }

// requestFor runs htmx_config_request for a request that event triggered and
// returns the parameters the extension added.
function requestFor(env, event) {
  const body = new FormData()
  env.ext.htmx_config_request(env.doc.body, {
    ctx: { request: { action: '/x', body }, target: env.doc.body, sourceEvent: { type: event.type, detail: event.detail } },
  })
  return body
}

// morph swaps target the way htmx does, with the svg's attributes and
// content replaced by the next frame's (the svg element itself stays).
function morph(env, target, svg, xml) {
  const task = { type: 'main', target, swapSpec: { style: 'innerMorph' } }
  const ctx = {}
  env.ext.htmx_before_swap(target, { ctx, tasks: [task] })
  const next = env.parse(xml)
  for (const k of [...svg.attrs.keys()]) svg.removeAttribute(k)
  for (const [k, v] of next.attrs) svg.setAttribute(k, v)
  svg.replaceChildren(...next.children)
  env.ext.htmx_before_settle(target, { task, newContent: [], settleTasks: [] })
  env.ext.htmx_after_swap(target, { ctx })
}

const midY = (svg) => {
  const [, top, , bottom] = svg.getAttribute('data-hp-plot').split(' ').map(Number)
  return (top + bottom) / 2
}

for (const name of CHARTS) {
  const checks = json(`${name}/checks.json`)
  const c = checks.client
  const file = `${name}/${checks.reference?.chart ?? 'chart.svg'}`

  test(`${name}: geometry and payload`, () => {
    const { svg } = page(file)
    if (c.geometry) {
      const f = frameOf((k) => svg.getAttribute(k))
      assert.deepEqual(f.plot, c.geometry.plot)
      if (c.geometry.x) assert.deepEqual([f.kind, ...(f.ok ? [f.d0, f.d1] : [])], c.geometry.x)
      else assert.equal(svg.getAttribute('data-hp-x'), null)
      const [kind, y0, y1] = svg.getAttribute('data-hp-y')?.split(' ') ?? []
      assert.deepEqual(kind && [kind, +y0, +y1], c.geometry.y)
    }
    const t = parseTips(svg.querySelector('metadata.hp-tips').textContent)
    assert.equal(t.mode, c.tips.mode)
    assert.equal(/xy|el/.test(t.mode) ? t.pts.length : t.xs.length, c.tips.n)
    assert.deepEqual(t.ord, c.tips.ord)
    assert.deepEqual(
      t.rows.map((r) => r.k),
      c.tips.k,
    )
    if (c.tips.ky) assert.deepEqual(t.rows.map((r) => r.ky), c.tips.ky)
    assert.equal(t.cols, c.tips.cols)
    // Every target's native title is what the client would announce for its
    // row (spec §3.7).
    for (const el of svg.querySelectorAll('[data-hp-i]')) {
      assert.equal(el.children[0].localName, 'title')
      assert.equal(el.children[0].textContent, announcement(t.rows[el.getAttribute('data-hp-i')]))
    }
  })

  for (const h of c.hover || []) {
    test(`${name}: hover at ${h.at}`, () => {
      const { env, svg } = page(file)
      cover(env, svg, h.over)
      env.fire('pointermove', { target: svg, clientX: h.at[0], clientY: h.at[1], pointerType: 'mouse' })
      env.frame()
      assert.equal(env.internal.cur()?.i ?? -1, h.index, h.note)
    })
  }

  for (const h of c.tooltip || []) {
    test(`${name}: tooltip at ${h.at}`, () => {
      const { env, svg } = page(file)
      cover(env, svg, h.over)
      env.fire('pointermove', { target: svg, clientX: h.at[0], clientY: h.at[1], pointerType: 'mouse' })
      env.frame()
      const [head, ...rows] = env.tip.children
      assert.equal(head.className, 'hp-tip-t')
      assert.equal(head.textContent, h.heading)
      assert.deepEqual(
        rows.map((r, i) => {
          const [key, value, label] = r.children
          // keys, when given, is each key's whole class: hp-key, hp-s{slot}
          // and the author classes of the series group with that slot. A
          // slot 0 entry's key is hp-key alone.
          const slot = h.rows[i]?.[0]
          const want = h.keys ? h.keys[i] : slot === 0 ? 'hp-key' : `hp-key hp-s${slot}`
          // symbols, when given, is each key's data-hp-symbol, null for none.
          if (h.symbols) assert.equal(key.getAttribute('data-hp-symbol'), h.symbols[i], h.note)
          assert.deepEqual([r.className, key.className, value.localName, label.className], ['hp-tip-row', want, 'b', 'hp-tip-n'])
          return [Number(key.className.match(/hp-s(\d)/)?.[1] ?? 0), label.textContent, value.textContent]
        }),
        h.rows,
      )
      // Nothing in the tooltip was made from data: only the client's elements.
      for (const el of env.tip.descendants()) assert.ok(/^(div|span|b)$/.test(el.localName) && el.children.length <= 3)
    })
  }

  for (const k of c.keyboard || []) {
    test(`${name}: keyboard ${k.keys.join(', ')}`, () => {
      const { env, svg } = page(file)
      svg.focus()
      let e
      for (const key of k.keys) {
        e = env.key(key)
        // A key that stays on its cell has it read again in a later frame.
        env.frame()
      }
      assert.equal(env.live.textContent, k.live, k.note)
      if (k.consumed !== undefined) assert.equal(e.defaultPrevented, k.consumed, k.note)
    })
  }

  const what = (s) => [s.keys, s.click && `click ${s.click}`, s.tap && `tap ${s.tap}`, s.scale && `at scale ${s.scale}`].filter(Boolean).join(', ')
  for (const [i, s] of (c.select || []).entries()) {
    test(`${name}: select ${i + 1} (${what(s)})`, () => runSelect(file, s))
    // The marks companion changes nothing outside mode x (spec §6.6): the
    // same expectations hold with it loaded.
    if (c.tips.mode !== 'x') test(`${name}: select ${i + 1} with hx-plot-marks.js, unchanged`, () => runSelect(file, s, MARKS))
  }

  // The "marks" section: the reference client with hx-plot-marks.js.
  for (const [i, h] of (c.marks?.hover || []).entries()) {
    test(`${name}: with hx-plot-marks.js, hover ${i + 1} at ${h.at}${h.scale ? ' at scale ' + h.scale : ''}`, () => {
      const { env, svg } = page(file, undefined, { companions: MARKS, scale: h.scale })
      env.fire('pointermove', { target: svg, clientX: h.at[0], clientY: h.at[1], pointerType: 'mouse' })
      env.frame()
      assert.equal(env.internal.cur()?.i ?? -1, h.index, h.note)
      if (h.active !== undefined) checkActive(env, svg, h.active, h.note)
    })
  }
  for (const [i, s] of (c.marks?.select || []).entries()) {
    test(`${name}: with hx-plot-marks.js, select ${i + 1} (${what(s)})`, () => runSelect(file, s, MARKS))
  }

  for (const [i, b] of (c.brush || []).entries()) {
    test(`${name}: brush ${i + 1} (${b.from} to ${b.to})`, () => {
      const { env, svg } = page(file)
      env.drag(svg, b.from, b.to, midY(svg))
      const got = gestures(env, 'htmx:plot:brush')
      assert.deepEqual(plain(got.map((e) => e.detail)), b.detail ? [b.detail] : [], b.note)
      if (!b.detail) return
      assert.deepEqual(gestures(env, 'htmx:plot:select'), [], 'the click that ends a brush selects nothing')
      if (b.params) assert.deepEqual(Object.fromEntries(requestFor(env, got[0])), b.params)
      if (b.rect) {
        const r = svg.querySelector('rect.hp-brush')
        for (const [k, v] of Object.entries(b.rect)) near(+r.getAttribute(k), v, 0.01, k)
      }
    })
  }

  for (const [i, b] of (c.keyboardBrush || []).entries()) {
    test(`${name}: keyboard brush ${i + 1} (${b.keys.join(', ')})`, () => {
      const { env, svg } = page(file)
      svg.focus()
      for (const k of b.keys) env.key(k)
      const got = gestures(env, 'htmx:plot:brush')
      assert.deepEqual(plain(got.map((e) => e.detail)), b.detail ? [b.detail] : [], b.note)
      assert.deepEqual(gestures(env, 'htmx:plot:select'), [], 'Enter commits the range instead of selecting')
      if (b.rect) {
        const r = svg.querySelector('rect.hp-brush')
        for (const [k, v] of Object.entries(b.rect)) near(+r.getAttribute(k), v, 0.01, k)
      }
    })
  }
}

// multiples: the panels of one figure, on one page inside one hx-plot:brush.
// Each is read, and brushed, on its own; their shared x domain and plot make
// the same drag the same range in all of them.
{
  const checks = json('multiples/checks.json')
  const c = checks.client.panels
  const figure = () => {
    const env = load({ companions: ['brush'] })
    const wrap = env.el('div', { 'hx-plot:brush': '' }, env.doc.body)
    const panels = {}
    for (const [name, file] of Object.entries(checks.reference)) {
      if (name.endsWith('-table')) continue
      panels[name] = env.parse(read(`multiples/${file}`), wrap)
      panels[name].ctm = new Matrix(1, 0, 0, 1, 0, 0)
    }
    return { env, panels }
  }

  test('multiples: the keyboard reads each panel in turn', () => {
    const { env, panels } = figure()
    for (const k of c.keyboard) {
      panels[k.panel].focus()
      for (const key of k.keys) {
        env.key(key)
        env.frame()
      }
      assert.equal(env.live.textContent, k.live, k.panel)
    }
  })

  test('multiples: one drag is one range in every panel', () => {
    const b = c.brush
    const { env, panels } = figure()
    for (const svg of Object.values(panels)) env.drag(svg, b.from, b.to, midY(svg))
    const got = gestures(env, 'htmx:plot:brush').map((e) => plain(e.detail))
    assert.deepEqual(got, b.charts.map((chart) => ({ chart, x0: b.x0, x1: b.x1 })))
  })
}

const nums = (s) => s.match(/-?[\d.]+(?:e[-+]?\d+)?/g).map(Number)

// rootAttrs reads the attributes of an SVG document's root element.
function rootAttrs(xml) {
  const tag = /^<svg\b([^>]*)>/.exec(xml)[1]
  return Object.fromEntries([...tag.matchAll(/([\w:-]+)="([^"]*)"/g)].map((m) => [m[1], m[2]]))
}

// pathXs returns the x of every point of an absolute path's data (M, L and
// H; V moves only vertically).
function pathXs(d) {
  const xs = []
  for (const [, cmd, args] of d.matchAll(/([MLHVZ])([^MLHVZ]*)/gi)) {
    const v = args.trim() ? nums(args) : []
    if (/[ML]/i.test(cmd)) for (let i = 0; i + 1 < v.length; i += 2) xs.push(v[i])
    else if (/H/i.test(cmd)) xs.push(...v)
  }
  return xs
}

// startOf parses an anchored element's start transform, translateX(b px)
// with an optional scaleX(a), into [b, a].
function startOf(el, what) {
  assert.equal(el.animations.length, 1, `${what}: one animation`)
  const [k0, k1] = el.animations[0].keyframes
  assert.equal(k1.transform, 'none', what)
  const m = /^translateX\((-?[\d.e+-]+)px\)(?: scaleX\((-?[\d.e+-]+)\))?$/.exec(k0.transform)
  assert.ok(m, `${what}: transform ${k0.transform}`)
  return [Number(m[1]), m[2] == null ? 1 : Number(m[2])]
}

// checkAnnotations checks that the annotations of svg, just slid from the
// frame drawn by fromXml with the map x_old = r.a · x_new + r.b, stay
// anchored (spec/spec.md §3.3 and §6.8.3): each hp-xa element in g.hp-annot
// or g.hp-labels has one animation from where its data was drawn (a span's
// path takes the affine map, a rule's line and a label only move, by
// (a - 1)·x + b with x their own x1 or x), each rule and span present in
// both frames starts where the old frame drew it (within tol: rules sit on
// half pixels), and nothing else in g.hp-annot moves. It returns the number
// of hp-xa annotations.
function checkAnnotations(env, svg, fromXml, r, tol = 1) {
  const old = env.parse(fromXml)
  const annot = svg.querySelectorAll('g.hp-annot')
  for (const g of annot) {
    assert.ok(!g.animations.length && !g.hasAttribute('transform'), 'g.hp-annot itself never moves')
  }
  const els = [...annot.flatMap((g) => g.querySelectorAll('*')), ...svg.querySelectorAll('g.hp-labels > .hp-xa')]
  let n = 0
  for (const el of els) {
    const what = `${el.localName}#${el.id}`
    assert.ok(!el.hasAttribute('transform'), `${what}: no transform attribute`)
    if (!el.className.split(/\s+/).includes('hp-xa')) {
      assert.equal(el.animations.length, 0, `${what} is not anchored to x, so it does not slide`)
      continue
    }
    n++
    const [b, a] = startOf(el, what)
    const was = el.id ? old.querySelector('#' + el.id) : null
    if (el.localName === 'path') {
      near(a, r.a, 1e-5, `${what}: scale`)
      near(b, r.b, 1e-4, `${what}: shift`)
      if (was) {
        const [now, then] = [pathXs(el.getAttribute('d')), pathXs(was.getAttribute('d'))]
        near(Math.min(...now) * a + b, Math.min(...then), tol, `${what}: its left edge starts where the old frame drew it`)
        near(Math.max(...now) * a + b, Math.max(...then), tol, `${what}: its right edge starts where the old frame drew it`)
      }
    } else {
      const attr = el.localName === 'line' ? 'x1' : 'x'
      const x = +el.getAttribute(attr)
      assert.equal(a, 1, `${what}: only moves`)
      near(b, (r.a - 1) * x + r.b, 1e-4, `${what}: shift`)
      if (el.localName === 'line') {
        assert.equal(el.getAttribute('x2'), el.getAttribute('x1'), `${what} is vertical`)
        if (was) near(x + b, +was.getAttribute('x1'), tol, `${what}: starts where the old frame drew it`)
      }
    }
  }
  return n
}

for (const dir of SLIDES) {
  const checks = json(`${dir}/checks.json`)
  const cl = checks.client
  const ref = (name) => `${dir}/${checks.reference?.[name] ?? `${name}.svg`}`
  // frame returns a named frame's geometry: a reference file, or a set of
  // root attributes (or another fixture's file) under client.frames.
  const frame = (name) => {
    const f = cl.frames?.[name]
    const attrs = f ? (f.file ? rootAttrs(read(`${dir}/${f.file}`)) : f) : rootAttrs(read(ref(name)))
    return frameOf((k) => attrs[k] ?? null)
  }
  // client.slide is a list of decisions, or one result for frame-a to frame-b.
  const decisions = Array.isArray(cl.slide) ? cl.slide : cl.slide ? [{ from: 'frame-a', to: 'frame-b', result: cl.slide }] : []

  if (decisions.length) {
    test(`${dir}: the slide decisions`, () => {
      const tol = cl.tolerance ?? 1e-6
      for (const c of decisions) {
        const name = `${c.from} → ${c.to}${c.config ? ' ' + JSON.stringify(c.config) : ''}${c.scale ? ' at scale ' + c.scale : ''}`
        const r = slideOf(frame(c.from), frame(c.to), { ...c.config, scale: c.scale ?? 1 })
        assert.equal(r.outcome, c.result, name)
        if (c.reason) assert.equal(r.reason, c.reason, name)
        for (const k of ['s', 'a', 'b']) {
          if (c[k] != null && c.result === 'slide') near(r[k], c[k], tol, `${name}: ${k}`)
        }
      }
    })
  }

  const an = cl.anchored
  if (an) {
    const from = an.from ?? 'frame-a'
    test(`${dir}: the anchored elements of ${an.frame} start where ${from} drew their data`, () => {
      const { env, svg, wrap } = page(ref(from))
      morph(env, wrap, svg, read(ref(an.frame)))
      const anims = env.doc.animations
      assert.equal(anims.length, an.count)
      const anchored = new Set(an.selectors.flatMap((s) => svg.querySelectorAll(s)))
      assert.deepEqual(new Set(anims.map((a) => a.el)), anchored)
      for (const s of an.notAnchored ?? []) {
        for (const el of svg.querySelectorAll(s)) assert.ok(!el.animations.length, s)
      }
      for (const e of an.effects ?? []) {
        const el = svg.querySelectorAll(e.sel).find((x) => e.text == null || x.textContent === e.text)
        assert.ok(el, e.sel)
        const [a] = el.animations
        assert.equal(/scaleX/.test(a.keyframes[0].transform), e.effect === 'affine', e.sel)
        nums(a.keyframes[0].transform).forEach((v, i) => near(v, nums(e.transform)[i], 1e-4, e.sel))
        assert.equal(a.keyframes[1].transform, 'none')
      }
      for (const p of an.positions ?? []) {
        const el = svg.querySelectorAll(p.sel).find((x) => p.text == null || x.textContent === p.text)
        assert.ok(el, p.sel)
        assert.equal(+el.getAttribute(p.attr), p.to)
        near(p.to + nums(el.animations[0].keyframes[0].transform)[0], p.from, an.positionTolerance, p.text ?? p.sel)
      }
      // Annotations, where the frames have them, slide with the data.
      const r = slideOf(frame(from), frame(an.frame))
      assert.equal(r.outcome, 'slide')
      const n = checkAnnotations(env, svg, read(ref(from)), r)
      if (svg.querySelector('g.hp-annot')) assert.ok(n > 0, 'the annotations include elements anchored to x')
    })
  }

  const b = cl.brushAcrossSwap
  if (b) {
    test(`${dir}: a pointer brush keeps its press as a data value across a swap`, () => {
      const { env, svg, wrap } = page(ref(b.before))
      let anchor
      env.drag(svg, b.from, b.to, midY(svg), {
        between: () => {
          morph(env, wrap, svg, read(ref(b.after)))
          anchor = +svg.querySelector('rect.hp-brush').getAttribute('x')
        },
      })
      near(anchor, b.anchorAfter, 0.01, 'the rectangle is redrawn from the press value')
      assert.deepEqual(plain(gestures(env, 'htmx:plot:brush').map((e) => e.detail)), [b.detail], b.note)
    })
  }
}

// The client needs no change for annotations (spec/spec.md §3.3): the slide
// fixture's frames with a g.hp-annot added, as a W13 server draws one (a
// span across the window's start and a rule, both hp-xa, a SpanY-like span
// that is not, and the rule's label in g.hp-labels), slide their x-anchored
// annotations with the data and leave the rest in place.
test('annotations slide with the data: spans take the affine map, rules and labels only move', () => {
  const t = (iso) => Date.parse(iso)
  const withAnnotations = (xml) => {
    const attrs = rootAttrs(xml)
    const [, d0, d1] = attrs['data-hp-x'].split(' ').map(Number)
    const [left, top, right, bottom] = attrs['data-hp-plot'].split(' ').map(Number)
    const x = (ms) => +(left + ((ms - d0) / (d1 - d0)) * (right - left)).toFixed(2)
    const [s0, s1, rule] = [x(t('2026-03-03T14:03:00Z')), x(t('2026-03-03T14:08:00Z')), Math.floor(x(t('2026-03-03T14:20:00Z'))) + 0.5]
    const annot =
      `<g class="hp-annot" clip-path="url(#sl-clip)" aria-hidden="true">` +
      `<path id="sl-a-1" class="hp-span hp-xa" d="M${s0},${top}H${s1}V${bottom}H${s0}Z"/>` +
      `<path id="sl-a-2" class="hp-span" d="M${left},30H${right}V50H${left}Z"/>` +
      `<line id="sl-a-3" class="hp-rule hp-rule-x hp-xa" x1="${rule}" x2="${rule}" y1="${top}" y2="${bottom}"/></g>`
    const label = `<text id="sl-a-3-l" class="hp-label hp-rule-label hp-xa" x="${rule + 3}" y="${top + 10}">Deploy</text>`
    return xml.replace('<g class="hp-marks"', annot + '<g class="hp-marks"').replace('<g class="hp-labels" aria-hidden="true">', (g) => g + label)
  }
  const [a, b] = ['frame-a', 'frame-b'].map((f) => withAnnotations(read(`slide/${f}.svg`)))
  assert.match(b, /hp-annot.*hp-rule-label/s)
  const { env, svg, wrap } = page(null, a)
  morph(env, wrap, svg, b)
  const r = slideOf(frameOf((k) => rootAttrs(a)[k] ?? null), frameOf((k) => rootAttrs(b)[k] ?? null))
  assert.equal(r.outcome, 'slide')
  assert.equal(checkAnnotations(env, svg, a, r), 3, 'the span, the rule and its label')
  assert.equal(svg.querySelector('#sl-a-2').animations.length, 0, 'a SpanY stays put')
})

// Bubbles (spec §3.7) are hovered by their centres, as dots are: in the
// bubble-xy reference a small us-east bubble sits inside a big eu-west one,
// and a pointer on each bubble's centre activates that bubble's own row,
// so the small one stays reachable under the big one's area. The centres
// come from the reference's pts, so this holds whatever the layout.
test('bubble-xy: a pointer on each bubble centre activates its own row, the small bubble inside the big one too', () => {
  const file = 'bubble-xy/chart.svg'
  const t = parseTips(page(file).svg.querySelector('metadata.hp-tips').textContent)
  const series = t.rows.map((r) => r.v[0][1])
  assert.deepEqual(series, ['eu-west', 'eu-west', 'us-east', 'us-east'])
  const [big, small] = [t.pts[0], t.pts[2]]
  assert.ok(Math.hypot(small[0] - big[0], small[1] - big[1]) < 16, 'the small bubble lies inside the big one (r 16)')
  for (const [i, [x, y]] of t.pts.entries()) {
    const { env, svg } = page(file)
    env.fire('pointermove', { target: svg, clientX: x, clientY: y, pointerType: 'mouse' })
    env.frame()
    assert.equal(env.internal.cur()?.i, i, `${series[i]} at ${t.rows[i].k}`)
  }
})

const params = json('params.json')
for (const c of params.client) {
  test(`params: ${c.name}`, () => {
    const env = load({ config: c.metaCharacter ? { metaCharacter: c.metaCharacter } : {} })
    let target = env.el('div', {}, env.doc.body)
    if (c.autosize) {
      target = env.el('div', { 'hx-plot:autosize': c.autosize.mode }, env.doc.body)
      Object.assign(target, { clientWidth: c.autosize.width, clientHeight: c.autosize.height })
    }
    const body = new FormData()
    for (const [k, v] of Object.entries(c.body)) body.set(k, v)
    const ctx = { request: { action: c.action, body }, target, sourceEvent: c.event }
    env.ext.htmx_config_request(target, { ctx })
    const added = [...body].filter(([k]) => !(k in c.body))
    assert.deepEqual(added, Object.entries(c.adds), c.note)
    if (c.url) {
      // As htmx 4.0.2 builds a GET: body keys replace URL parameters, then append.
      const url = new URL(c.action, env.doc.baseURI)
      for (const k of body.keys()) url.searchParams.delete(k)
      for (const [k, v] of body) url.searchParams.append(k, v)
      assert.equal(url.pathname + url.search, c.url)
    }
  })
}
