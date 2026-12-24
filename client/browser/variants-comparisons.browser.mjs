// The variants' pages (examples/variants) of comparisons between categories
// (dumbbells, slopes, diverging bars) in a real browser;
// variants.browser.mjs opens the first of the others, and says how.
//
// Run with `npm run test:browser` (see harness.mjs).
import { openExamples, variantsSelect } from './examples.mjs'

const examples = [
  { name: 'variants-dumbbell', go: 'variants', path: '/dumbbell', charts: 11, live: '#dumbbell-poll', liveTimeout: 25000, check: variantsSelect('dumbbell-select'), shot: true },
  { name: 'variants-slope', go: 'variants', path: '/slope', charts: 9, live: '#slope-poll', liveTimeout: 25000, check: variantsSelect('slope-select'), shot: true },
  { name: 'variants-diverging', go: 'variants', path: '/diverging', charts: 10, live: '#diverging-poll', liveTimeout: 25000, check: variantsSelect('diverging-select'), shot: true },
]

openExamples(examples)
