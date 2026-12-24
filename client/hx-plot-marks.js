/*! hx-plot-marks 0.19.0 | MIT */
// hx-plot-marks: keyed marks for hx-plot.js (spec/spec.md §6.5, §6.6). In a
// chart in hover mode x (a line or area beside dots with point keys), the
// pointer finds the keyed dot under it, not only its column: the nearest
// keyed dot within 6 CSS px (24 for touch), or anywhere on a larger dot, is
// the active dot, its row is the active row, and a click then selects with that dot's series and
// point key; a click on no keyed dot selects with no key. Without this
// script the row rule applies: a click sends the key of the clicked
// series' entry, or of the row's one keyed entry. It also marks the active
// keyed mark with data-hp-active (that dot; for the keyboard, the dot whose
// key Enter sends; in mode xy, the keyed point the pointer or the keyboard
// is on), so a page's CSS can ring it.
//
// It is an optional companion of hx-plot.js and does nothing on its own.
// Load it after hx-plot.js:
//
//	<script src="/hx-plot.js"></script>
//	<script src="/hx-plot-marks.js"></script>
(function marks() {
  'use strict'
  const G = globalThis
  // Only alongside a started hx-plot.js (htmx may have refused it), once.
  // (An own property only: an element named "hyperplot" is not the script.)
  const H = Object.prototype.hasOwnProperty.call(G, 'hyperplot') ? G.hyperplot : null
  if (typeof document === 'undefined' || !H || H.marks) return
  // (hx-plot.js runs this script again when it starts, should it decide its
  // mode only once the page is parsed.)
  if (!H._) return void (H.later ||= []).push(marks)
  const doc = document
  const A = 'data-hp-active'
  let act = null // the active dot of the last hit: {svg, j (its row), el, key, series}
  let marked = null // the element that carries data-hp-active

  // shows reports whether el is rendered (as hx-plot.js reads it).
  const shows = (el) => !el?.checkVisibility || el.checkVisibility({ visibilityProperty: true })
  // group returns chart svg's series group with slot s, or null.
  const group = (svg, s) => svg.querySelector('g.hp-series.hp-s' + s)
  // nums returns the numbers that place the dot el: its centre (cx, cy),
  // and for a dot drawn as a symbol (path.hp-dot) the numbers of its d,
  // M{cx},{cy}H{cx}V{cy}M{x},{y}L{x},{y}…Z (spec/spec.md §3.3): the centre
  // twice, then the outline's corners.
  const nums = (el) => (el.getAttribute('d')?.match(/-?[\d.]+/g) || [el.getAttribute('cx'), el.getAttribute('cy')]).map(Number)
  // rowOf returns the row whose x is the dot el's (within 0.03 units: both
  // are written to 2 decimals), or -1.
  const rowOf = (t, el, [cx] = nums(el)) => t.xs.findIndex((x) => Math.abs(x - cx) < 0.03)
  // dotsOf returns the dots of series group g at row j.
  const dotsOf = (t, g, j) => [...(g?.querySelectorAll('.hp-dot') || [])].filter((el) => rowOf(t, el) === j)

  // mark moves data-hp-active to el (null: nowhere). It sets the attribute
  // every time, since a morph removes it from an element it keeps, and
  // when the mark moves it also clears any copy of it (a page copy that
  // another script restored).
  function mark(el) {
    if (marked !== el) {
      marked?.removeAttribute(A)
      for (const e of doc.querySelectorAll('[' + A + ']')) e.removeAttribute(A)
      marked = el
    }
    el?.setAttribute(A, '')
  }

  // The hooks hx-plot.js calls (with its internal API I first).
  H.marks = {
    // hit finds the active dot for a pointer at client (x, y) on chart svg
    // with payload t and screen matrix m: in mode x, the nearest .hp-dot
    // (a circle, or a symbol's path) of a g.hp-series within its reach that
    // renders, lies at a row's x and whose series' entry in that row (the
    // entry whose slot's group is the dot's parent) has a point key; on an
    // exact tie the later dot wins. A dot's reach is 6 CSS px (24 for
    // touch), or its drawn radius (its r, or how far a symbol's farthest
    // corner lies) plus half its stroke-width, scaled, when that is more,
    // so a click anywhere on a large dot takes it. It returns the dot's
    // row, or nothing.
    hit(I, svg, t, m, x, y, touch) {
      act = null
      if (t.mode !== 'x') return
      const p = new DOMPoint(x, y).matrixTransform(m.inverse())
      // Distances in CSS px, squared; s is the scale (CSS px per unit), squared.
      const s = m.a * m.a + m.b * m.b
      let best = Infinity
      for (const el of svg.querySelectorAll('g.hp-series>.hp-dot')) {
        const n = nums(el)
        const d = ((n[0] - p.x) ** 2 + (n[1] - p.y) ** 2) * s
        // (A missing attribute reads 0; one that is not a number, no reach of its own.)
        const corners = n.map((v, i) => (i % 2 ? 0 : Math.hypot(v - n[0], n[i + 1] - n[1])))
        const r = Math.max(el.getAttribute('r'), ...corners) + el.getAttribute('stroke-width') / 2 || 0
        if (!(d <= best && d <= Math.max((touch ? 24 : 6) ** 2, r * r * s))) continue
        const j = rowOf(t, el)
        const g = el.parentNode
        const key = t.rows[j]?.v.find((v) => group(svg, v[0]) === g)?.[3]
        if (key && shows(el)) {
          best = d
          act = { svg, j, el, key, series: g.getAttribute('data-hp-series') }
        }
      }
      return act?.j
    },
    // pick returns what a pointer select of row i sends in mode x: the
    // active dot's [series, key], or no key ("") when the pointer is on no
    // keyed dot, the series then being the one hx-plot.js finds. In the
    // other modes it returns nothing, and the row rule applies.
    pick(I, svg, t, i) {
      if (t?.mode === 'x') return act?.svg === svg && act.j === i ? [act.series, act.key] : [, '']
    },
    // active marks the active keyed mark of state c (the active chart's
    // cur: svg, point i, src "p" or "k"), or nothing without c: in mode x
    // the pointer's active dot, or the keyboard's dot of the row's one
    // keyed entry among those the reader sees (the key Enter sends); in
    // mode xy the point's element when the row has a key p and it renders.
    // For the keyboard a row with two or more keyed entries marks nothing;
    // the pointer's dot is marked whatever the count. Band mode marks
    // nothing.
    active(I, c) {
      const t = c && I.tips(c.svg)
      let el = null
      if (t?.mode === 'xy') el = (t.rows[c.i]?.p && shows(t.els?.[c.i]) && t.els?.[c.i]) || null
      else if (t?.mode === 'x') {
        if (c.src === 'p') el = act?.svg === c.svg && act.j === c.i ? act.el : null
        else {
          const [a, b] = t.rows[c.i]?.v.filter((v) => v[3] && shows(group(c.svg, v[0]))) || []
          el = (a && !b && dotsOf(t, group(c.svg, a[0]), c.i)[0]) || null
        }
      }
      mark(el)
    },
  }
})()
