// The variants' pages (examples/variants) of the parts of a whole (pies,
// funnels, treemaps), of values against a scale (bullets, gauges) and of
// grids (heatmaps) in a real browser; variants.browser.mjs and
// variants-shapes.browser.mjs open the others, and the first says how.
//
// Run with `npm run test:browser` (see harness.mjs).
import { openExamples, variantsSelect } from './examples.mjs'

const examples = [
  { name: 'variants-pie', go: 'variants', path: '/pie', charts: 11, live: '#pie-poll', liveTimeout: 25000, check: variantsSelect('pie-select'), shot: true },
  { name: 'variants-funnel', go: 'variants', path: '/funnel', charts: 8, live: '#funnel-poll', liveTimeout: 25000, check: variantsSelect('funnel-select') },
  { name: 'variants-treemap', go: 'variants', path: '/treemap', charts: 10, live: '#treemap-poll', liveTimeout: 25000, check: variantsSelect('treemap-select'), shot: true },
  { name: 'variants-bullet', go: 'variants', path: '/bullet', charts: 10, live: '#bullet-poll', liveTimeout: 25000, check: variantsSelect('bullet-select'), shot: true },
  { name: 'variants-gauge', go: 'variants', path: '/gauge', charts: 9, live: '#gauge-poll', liveTimeout: 25000, check: variantsSelect('gauge-select'), shot: true },
  { name: 'variants-heatmap', go: 'variants', path: '/heatmap', charts: 11, live: '#heatmap-poll', liveTimeout: 25000, check: variantsSelect('heatmap-select'), shot: true },
  { name: 'variants-dumbbell', go: 'variants', path: '/dumbbell', charts: 11, live: '#dumbbell-poll', liveTimeout: 25000, check: variantsSelect('dumbbell-select'), shot: true },
  { name: 'variants-slope', go: 'variants', path: '/slope', charts: 9, live: '#slope-poll', liveTimeout: 25000, check: variantsSelect('slope-select'), shot: true },
  { name: 'variants-diverging', go: 'variants', path: '/diverging', charts: 10, live: '#diverging-poll', liveTimeout: 25000, check: variantsSelect('diverging-select'), shot: true },
]

openExamples(examples)
