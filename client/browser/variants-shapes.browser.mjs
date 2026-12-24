// The variants' pages (examples/variants) of bars, boxes, candles, slices
// and other shapes in a real browser; variants.browser.mjs opens the
// others and says how.
//
// Run with `npm run test:browser` (see harness.mjs).
import { all, openExamples, variantsBrush, variantsSelect } from './examples.mjs'

const examples = [
  { name: 'variants-bar', go: 'variants', path: '/bar', charts: 11, live: '#bar-poll', liveTimeout: 25000, check: variantsSelect('bar-select') },
  { name: 'variants-horizontal', go: 'variants', path: '/horizontal', charts: 11, live: '#horizontal-poll', liveTimeout: 25000, check: variantsSelect('horizontal-select'), shot: true },
  { name: 'variants-histogram', go: 'variants', path: '/histogram', charts: 13, live: ['#histogram-stream', '#histogram-poll'], liveTimeout: 25000, check: all(variantsSelect('histogram-select'), variantsBrush('histogram-brush')), shot: true },
  { name: 'variants-waterfall', go: 'variants', path: '/waterfall', charts: 11, live: '#waterfall-poll', liveTimeout: 25000, check: variantsSelect('waterfall-select') },
  { name: 'variants-box', go: 'variants', path: '/box', charts: 11, live: '#box-poll', liveTimeout: 25000, check: variantsSelect('box-select') },
  { name: 'variants-candle', go: 'variants', path: '/candle', charts: 11, live: ['#candle-stream', '#candle-poll'], liveTimeout: 25000, check: all(variantsSelect('candle-select'), variantsBrush('candle-brush')), shot: true },
  { name: 'variants-pie', go: 'variants', path: '/pie', charts: 11, live: '#pie-poll', liveTimeout: 25000, check: variantsSelect('pie-select'), shot: true },
  { name: 'variants-funnel', go: 'variants', path: '/funnel', charts: 8, live: '#funnel-poll', liveTimeout: 25000, check: variantsSelect('funnel-select') },
  { name: 'variants-treemap', go: 'variants', path: '/treemap', charts: 10, live: '#treemap-poll', liveTimeout: 25000, check: variantsSelect('treemap-select'), shot: true },
  { name: 'variants-bullet', go: 'variants', path: '/bullet', charts: 10, live: '#bullet-poll', liveTimeout: 25000, check: variantsSelect('bullet-select'), shot: true },
  { name: 'variants-gauge', go: 'variants', path: '/gauge', charts: 9, live: '#gauge-poll', liveTimeout: 25000, check: variantsSelect('gauge-select'), shot: true },
  { name: 'variants-heatmap', go: 'variants', path: '/heatmap', charts: 11, live: '#heatmap-poll', liveTimeout: 25000, check: variantsSelect('heatmap-select'), shot: true },
]

openExamples(examples)
