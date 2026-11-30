// G1 spike: the byte ledger of mode el, by ablation. Every G1 change in
// hx-plot.js that can be measured on its own sits between the comments
// /*<g1:NAME*/ and /*g1:NAME>*/; this script minifies and gzips the core as
// it is, with each item removed in turn, with all of them removed, and the
// core at f03dd04 (main when G1 ran, v0.2.0), with the same terser
// arguments and gzip level as build.mjs. It prints each item's marginal
// cost (full minus full-without-it); gzip deltas depend on what else is in
// the file, so they do not sum to the total.
//
//	node g1-size.mjs        (after npm ci; TMP or TMPDIR sets where variants go)
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { spawnSync } from 'node:child_process'
import { gzipSync } from 'node:zlib'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

const dir = fileURLToPath(new URL('./', import.meta.url))
const shell = process.platform === 'win32'
const src = readFileSync(join(dir, 'hx-plot.js'), 'utf8')
// (The base the spike measured against, pinned so the ledger stays reproducible.)
const main = spawnSync('git', ['show', 'f03dd04:client/hx-plot.js'], { cwd: dir, encoding: 'utf8' }).stdout
const items = [...new Set([...src.matchAll(/\/\*<g1:(\w+)\*\//g)].map((m) => m[1]))]
const strip = (s, names) => names.reduce((a, n) => a.replace(new RegExp(`/\\*<g1:${n}\\*/[\\s\\S]*?/\\*g1:${n}>\\*/`, 'g'), ''), s)

const tmp = mkdtempSync(join(tmpdir(), 'g1-size-'))
function size(code, name) {
  const file = join(tmp, name + '.js')
  writeFileSync(file, code)
  const args = [file, '--ecma', '2020', '-c', '-m', '--define', 'globalThis.__HYPERPLOT_TEST__=false', '--comments', 'some']
  const r = spawnSync('npx', ['--yes', 'terser@5.36.0', ...args], { cwd: dir, encoding: 'utf8', shell })
  if (r.status !== 0) throw new Error(`terser failed on ${name}:\n${r.stderr || r.error}`)
  const min = r.stdout.replace(/\n$/, '')
  return { min: Buffer.byteLength(min, 'utf8'), gz: gzipSync(min, { level: 9 }).length }
}

try {
  const full = size(src, 'full')
  const base = size(main, 'main')
  const none = size(strip(src, items), 'none')
  const row = (label, s, ref) => console.log(`${label.padEnd(30)} ${String(s.min).padStart(6)} / ${String(s.gz).padStart(5)}   ${ref ? `${ref.min - s.min >= 0 ? '+' : ''}${ref.min - s.min} / ${ref.gz - s.gz >= 0 ? '+' : ''}${ref.gz - s.gz}` : ''}`)
  console.log('variant                           min /    gz   delta')
  row('main (f03dd04)', base)
  row('G1 prototype, everything', full)
  console.log(`  total delta vs main: +${full.min - base.min} / +${full.gz - base.gz}`)
  row('G1 without every g1: item', none)
  console.log(`  core of mode el (no items) vs main: +${none.min - base.min} / +${none.gz - base.gz}`)
  console.log('marginal cost of each item (full minus full without it):')
  for (const n of items) row('  ' + n, size(strip(src, [n]), 'no-' + n), full)
} finally {
  rmSync(tmp, { recursive: true, force: true })
}
