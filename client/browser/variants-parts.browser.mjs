// The variants' pages (examples/variants) of the parts of a whole (pies,
// funnels, treemaps), of values against a scale (bullets, gauges), of
// grids (heatmaps), radars and units in a real browser; variants.browser.mjs,
// variants-shapes.browser.mjs and variants-comparisons.browser.mjs open the
// others, and the first says how.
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
  { name: 'variants-radar', go: 'variants', path: '/radar', charts: 12, live: '#radar-poll', liveTimeout: 25000, check: variantsSelect('radar-select'), shot: true },
  { name: 'variants-units', go: 'variants', path: '/units', charts: 11, live: '#units-poll', liveTimeout: 25000, check: variantsSelect('units-select'), shot: true },
]

openExamples(examples)
