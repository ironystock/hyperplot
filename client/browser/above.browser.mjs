// Series over the axes and rules (spec/spec.md §3.3, Dot.Above): in a real
// browser, a dot in g.hp-marks.hp-above paints over the x axis line, so
// the pointer finds the dot, not the line (in g.hp-marks, the line takes
// it); and htmx's morph keeps the series in that group, and its dots as
// the same elements, when the id-less g.hp-rules appears and vanishes
// beside it between frames (a RuleY entering and leaving the y domain).
// The above-time fixture's frames on a static page, with a rule added to
// the middle frame the way the reference server draws one.
//
// Run with `npm run test:browser` (see harness.mjs).
import { after, test } from 'node:test'
import assert from 'node:assert/strict'
import { cleanup, fixture, launch, startStatic, waitFor } from './harness.mjs'

after(cleanup)

// withRule returns a frame with a g.hp-rules holding one rule at y,
// straight before g.hp-marks.hp-above, as the reference writes a RuleY.
function withRule(svg, y) {
  const rules =
    `<g class="hp-rules" aria-hidden="true" font-size="10"><line class="hp-rule" x1="28.82" x2="228" y1="${y}" y2="${y}" ` +
    `stroke="currentColor" stroke-opacity="0.5"/></g>`
  const out = svg.replace('<g class="hp-marks hp-above"', rules + '<g class="hp-marks hp-above"')
  assert.notEqual(out, svg)
  return out
}

// state describes the chart in the page: its root groups' classes in
// order, where each series group is, whether the dots are the elements
// the page had before (marked by mark), the ids that repeat, and what the
// pointer finds at the first dot's centre.
function state() {
  const svg = document.getElementById('ab')
  const groups = [...svg.children].filter((e) => e.localName === 'g').map((e) => e.getAttribute('class'))
  const series = [...svg.querySelectorAll('g.hp-series')].map((g) => [g.getAttribute('data-hp-series'), g.parentNode.getAttribute('class')])
  const dots = [...svg.querySelectorAll('g.hp-series[data-hp-series="Deploys"] circle.hp-dot')]
  const ids = [...svg.querySelectorAll('[id]')].map((e) => e.id)
  const dot = dots[0]
  const r = dot.getBoundingClientRect()
  const hit = document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2)
  return {
    groups,
    series,
    kept: dots.map((d) => d.__mark === true),
    repeated: ids.filter((id, i) => ids.indexOf(id) !== i),
    hit: hit === dot ? 'the dot' : `${hit?.localName}.${hit?.getAttribute('class')}`,
  }
}

// inMarks returns a frame with the series of g.hp-marks.hp-above moved
// into the first g.hp-marks, as a chart without Above draws them, and the
// above group kept, empty, so state still finds its parent.
function inMarks(svg) {
  const m = /(<g class="hp-marks hp-above"[^>]*>)(.*?<\/g>)<\/g>/.exec(svg)
  assert.ok(m)
  const out = svg
    .replace(m[0], m[1] + '</g>')
    .replace('</g></g><g class="hp-axis hp-axis-x"', `</g>${m[2]}</g><g class="hp-axis hp-axis-x"`)
  assert.notEqual(out, svg)
  return out
}

function mark() {
  for (const d of document.querySelectorAll('#ab circle.hp-dot')) d.__mark = true
}

test('a dot above the axis line takes the pointer, and stays above across morphs that add and drop g.hp-rules', async (t) => {
  const A = fixture('above-time/frame-a.svg')
  const B = fixture('above-time/frame-b.svg')
  const server = await startStatic()
  server.page(
    '/above',
    `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>hx-plot test</title>` +
      `<link rel="stylesheet" href="/plot.css"><script src="/htmx.js"></script><script src="/hx-plot.js"></script></head>` +
      `<body><div id="w" hx-get="/above-next" hx-trigger="go" hx-swap="innerMorph">${A}</div></body></html>`,
  )
  // The rule appears with frame-b, then the next frame drops it again.
  server.frames('/above-next', [withRule(B, 98.5), B])
  const { page, errors } = await launch(server.url)
  await page.goto(server.url + '/above')
  await waitFor(page, () => window.hyperplot?._ && window.htmx, null, { what: 'the extension' })

  const base = ['hp-legend', 'hp-grid', 'hp-marks', 'hp-axis hp-axis-x', 'hp-axis hp-axis-y']
  const tail = ['hp-marks hp-above', 'hp-labels', 'hp-hover']
  const series = [
    ['p99', 'hp-marks'],
    ['Deploys', 'hp-marks hp-above'],
  ]
  const check = (s, groups, what) => {
    assert.deepEqual(s.groups, groups, `${what}: root groups`)
    assert.deepEqual(s.series, series, `${what}: series groups`)
    assert.deepEqual(s.repeated, [], `${what}: ids are unique`)
    assert.equal(s.hit, 'the dot', `${what}: the pointer finds the dot, not the axis line or the rule`)
  }
  check(await page.evaluate(state), [...base, ...tail], 'frame-a')

  const swaps = [
    ['the rule appears', [...base, 'hp-rules', ...tail]],
    ['the rule goes', [...base, ...tail]],
  ]
  for (const [what, groups] of swaps) {
    await page.evaluate(mark)
    const before = await page.evaluate(() => document.querySelector('#ab metadata.hp-tips').textContent)
    await page.evaluate(() => htmx.trigger(document.getElementById('w'), 'go'))
    await waitFor(
      page,
      ([n, old]) => document.querySelectorAll('#ab > g').length === n && document.querySelector('#ab metadata.hp-tips').textContent !== old,
      [groups.length, what === 'the rule appears' ? before : ''],
      { what },
    )
    // Let the slide finish: hit-testing uses the dots' final place.
    await new Promise((r) => setTimeout(r, 700))
    const s = await page.evaluate(state)
    t.diagnostic(`${what}: dots kept their elements: ${s.kept.join(', ')}`)
    check(s, groups, what)
    // The morph matches the series group by its id and its dots by
    // position, so the dots stay the same elements.
    assert.deepEqual(s.kept, [true, true], `${what}: the dots are the elements they were`)
  }
  // Without hp-above the same dot is under the axis line, which takes
  // the pointer at its centre: what Above fixes.
  await page.evaluate((flat) => {
    document.getElementById('w').innerHTML = flat
  }, inMarks(B))
  assert.match((await page.evaluate(state)).hit, /^line\.hp-baseline/, 'a dot in g.hp-marks is under the axis line')
  assert.deepEqual(
    errors.map((e) => e.message),
    [],
  )
})
