// Tests for the grid of hover mode el in hx-plot.js (a heatmap's cells, the
// payload's cols; spec/spec.md §3.5, §6.5), on hand-written charts. The
// heatmap-el fixture runs in conformance.test.mjs, and
// browser/heatmap.browser.mjs has what needs a browser.
// Run with: node --test
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { load, Matrix } from './fakedom.mjs'

// payload is a grid of rows × cols cells "r{r}c{c}", each at its place.
// Every cell of the anti-diagonal has no value.
function payload(rows, cols, more = {}) {
  const pts = []
  const list = []
  for (let r = 0; r < rows; r++) {
    for (let c = 0; c < cols; c++) {
      pts.push([10 + 20 * c, 10 + 20 * r])
      list.push({ t: `r${r}, c${c}`, k: `c${c}`, ky: `r${r}`, v: [[0, 'N', r + c === cols - 1 ? '–' : `${r}${c}`]] })
    }
  }
  return { mode: 'el', cols, pts, rows: list, ...more }
}

const xml = (tips) =>
  '<svg id="g" class="hp" tabindex="0" data-hp="1" data-hp-x="band" data-hp-plot="0 0 100 100"><g class="hp-marks">' +
  '<g class="hp-series hp-s1" data-hp-series="N">' +
  tips.rows.map((r, i) => `<path id="g-e-${i}" class="hp-cell" data-hp-i="${i}" d="M0,0H1V1H0Z"/>`).join('') +
  `</g></g><g class="hp-hover"><metadata class="hp-tips">${JSON.stringify(tips)}</metadata></g></svg>`

function page(tips) {
  const env = load()
  const box = env.el('div', {}, env.doc.body)
  const svg = env.parse(xml(tips), box)
  svg.ctm = new Matrix(1, 0, 0, 1, 0, 0)
  svg.focus()
  const cell = (i) => svg.querySelector('#g-e-' + i)
  // step presses key and returns the cell it leads to, with "!" when the
  // key was left to the page.
  const step = (key) => {
    const e = env.key(key)
    env.frame()
    const i = env.internal.cur()?.i
    return (i == null ? 'none' : tips.rows[i].k.slice(1) + ',' + tips.rows[i].ky.slice(1)) + (e.defaultPrevented ? '' : '!')
  }
  const steps = (keys) => keys.split(' ').map(step).join(' ')
  return { env, svg, box, cell, step, steps }
}

test('the arrows step four ways and stop at every edge; the keys are never the page’s', () => {
  const { steps } = page(payload(3, 4))
  // Cells are written column,row.
  assert.equal(steps('ArrowRight ArrowRight ArrowRight ArrowRight ArrowRight'), '0,0 1,0 2,0 3,0 3,0', 'Right stops at the end of the row')
  assert.equal(steps('ArrowDown ArrowDown ArrowDown'), '3,1 3,2 3,2', 'Down keeps the column')
  assert.equal(steps('ArrowRight'), '3,2', 'no wrap past the last cell')
  assert.equal(steps('ArrowLeft ArrowLeft ArrowLeft ArrowLeft'), '2,2 1,2 0,2 0,2', 'Left does not wrap to the row above')
  assert.equal(steps('ArrowUp ArrowUp ArrowUp'), '0,1 0,0 0,0')
})

test('Home and End stay in the row, and with Ctrl go to the first and last cell', () => {
  const { steps } = page(payload(3, 4))
  assert.equal(steps('Home ArrowDown ArrowRight End End Home Home'), '0,0 0,1 1,1 3,1 3,1 0,1 0,1')
  assert.equal(steps('Ctrl+End Ctrl+End Ctrl+Home Ctrl+Home'), '3,2 3,2 0,0 0,0')
})

test('without an active cell a key starts at the end it steps away from', () => {
  for (const key of ['ArrowRight', 'ArrowDown', 'Home', 'Ctrl+Home']) assert.equal(page(payload(3, 4)).step(key), '0,0', key)
  for (const key of ['ArrowLeft', 'ArrowUp', 'End', 'Ctrl+End']) assert.equal(page(payload(3, 4)).step(key), '3,2', key)
})

test('other keys with Ctrl, Meta or Alt stay the browser’s', () => {
  const { steps } = page(payload(3, 4))
  steps('ArrowDown')
  assert.equal(steps('Ctrl+ArrowDown Ctrl+ArrowRight Meta+Home Meta+End Alt+Home Ctrl+Alt+End PageDown a'), Array(8).fill('0,0!').join(' '))
  // Without a grid Ctrl+Home is the browser's as well.
  const flat = page(payload(3, 4, { cols: undefined }))
  flat.step('ArrowRight')
  assert.equal(flat.steps('Ctrl+End End Ctrl+Home'), '0,0! 3,2 3,2!')
})

test('one row or one column is a grid like any other', () => {
  const row = page(payload(1, 3))
  assert.equal(row.steps('ArrowRight ArrowDown ArrowUp ArrowRight End ArrowRight Home ArrowLeft'), '0,0 0,0 0,0 1,0 2,0 2,0 0,0 0,0')
  const column = page(payload(3, 1))
  assert.equal(column.steps('ArrowRight ArrowRight ArrowDown End Home ArrowDown ArrowDown Ctrl+Home Ctrl+End'), '0,0 0,0 0,1 0,1 0,1 0,2 0,2 0,0 0,2')
  const one = page(payload(1, 1))
  assert.equal(one.steps('End ArrowLeft ArrowRight ArrowUp ArrowDown Ctrl+End'), Array(6).fill('0,0').join(' '))
})

test('each cell is announced, one without data too, and a key stopped at an edge announces its cell again', () => {
  const { env } = page(payload(2, 2))
  const said = []
  const press = (key) => {
    env.key(key)
    said.push(env.live.textContent)
    env.frame()
    said.push(env.live.textContent)
  }
  press('ArrowRight')
  press('ArrowRight')
  // The region is emptied and written a frame later: a status region that
  // does not change is not read.
  press('ArrowRight')
  press('Home')
  press('Home')
  const [a, b] = ['r0, c0: N 00', 'r0, c1: N no data']
  assert.deepEqual(said, [a, a, b, b, '', b, a, a, '', a])
  // The reading that is due does not outlive the active cell.
  env.key('Home')
  env.key('Escape')
  env.frame()
  assert.equal(env.live.textContent, '')
})

test('cells the page hides are stepped over in all four directions, and at the last one shown the key stays', () => {
  const { cell, steps, env } = page(payload(3, 4))
  for (const i of [1, 4, 6, 9, 11]) cell(i).display = 'none' // 1,0 0,1 2,1 1,2 3,2
  assert.equal(steps('Home ArrowRight'), '0,0 2,0')
  assert.equal(steps('ArrowDown ArrowRight ArrowLeft'), '2,2 2,2 0,2')
  assert.equal(steps('ArrowUp ArrowRight ArrowRight'), '0,0 2,0 3,0')
  assert.equal(steps('ArrowDown ArrowDown Home End'), '3,1 3,1 1,1 3,1')
  assert.equal(steps('Ctrl+End Ctrl+Home'), '2,2 0,0')
  // A cell hidden while it is active shows nothing; the next step starts
  // from it, and a key with nothing left to show is the page's.
  cell(0).display = 'none'
  assert.equal(steps('ArrowUp'), '0,0!')
  assert.equal(steps('ArrowRight'), '2,0')
  for (let i = 0; i < 12; i++) cell(i).display = 'none'
  assert.equal(steps('ArrowRight Home Ctrl+End'), '2,0! 2,0! 2,0!')
  assert.equal(env.key('ArrowDown').defaultPrevented, false)
})

test('the keys start from the cell the pointer is on', () => {
  const { env, svg, cell, steps } = page(payload(3, 4))
  env.doc.under = [cell(6)]
  env.fire('pointermove', { target: cell(6), clientX: 50, clientY: 30, pointerType: 'mouse' })
  env.frame()
  assert.equal(env.internal.cur().i, 6)
  svg.focus()
  assert.equal(steps('ArrowDown'), '2,2')
})

test('a select sends the column, the row and the series; the tooltip shows no colour key', () => {
  const { env, box, steps } = page(payload(3, 4))
  const got = []
  box.addEventListener('htmx:plot:select', (e) => got.push([e.detail.x, e.detail.y, e.detail.series, e.detail.index]))
  steps('Ctrl+End Enter ArrowUp Enter')
  assert.deepEqual(got, [['c3', 'r2', 'N', 11], ['c3', 'r1', 'N', 7]])
  assert.equal(env.tip.children[1].children[0].className, 'hp-key')
})

test('a keyboard reader stays on the same column and row when a swap adds a column or drops a row', () => {
  const { env, svg, box, steps } = page(payload(3, 4))
  const morph = (tips) => {
    const task = { type: 'main', target: box, swapSpec: { style: 'innerMorph' } }
    const ctx = {}
    env.ext.htmx_before_swap(box, { ctx, tasks: [task] })
    svg.querySelector('metadata').textContent = JSON.stringify(tips)
    env.ext.htmx_before_settle(box, { task })
    env.ext.htmx_after_swap(box, { ctx })
    const { i } = env.internal.cur()
    return [tips.rows[i].t, i]
  }
  steps('Ctrl+Home ArrowDown ArrowRight ArrowRight')
  assert.deepEqual(morph(payload(3, 5)), ['r1, c2', 7])
  env.key('ArrowDown')
  assert.equal(env.internal.cur().i, 12, 'steps by the new number of columns')
  // Its row leaves: the index is kept, inside the chart.
  assert.deepEqual(morph(payload(2, 5)), ['r1, c4', 9])
  const told = env.live.textContent
  assert.equal(told, 'r2, c2: N –'.replace('–', 'no data'), 'a swap is not announced')
})

test('a cols that is no whole number of rows is none: the rows step one after another', () => {
  for (const cols of [0, -4, 1.5, 5, 24, '4', true, null, [4], {}]) {
    const { steps } = page(payload(3, 4, { cols }))
    assert.equal(steps('Home ArrowDown End ArrowRight'), '0,0 1,0 3,2 3,2!', JSON.stringify(cols))
  }
  // Nor is one whose cells do not all have a place, or are not all there.
  const tips = payload(3, 4)
  tips.pts[5] = ['x', 1]
  assert.equal(page(tips).steps('Home ArrowDown'), '0,0 1,0')
  const short = payload(3, 4)
  short.rows.length = 8
  assert.equal(page(short).steps('Home ArrowDown'), '0,0 1,0')
})
