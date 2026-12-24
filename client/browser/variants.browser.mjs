// The variants' pages (examples/variants) of lines, areas, dots,
// annotations and compact charts in a real browser; the other pages are in
// variants-shapes.browser.mjs, variants-parts.browser.mjs and
// variants-comparisons.browser.mjs. Each is opened and
// checked as examples.browser.mjs does the other examples, and the server
// is started once per page.
//
// Run with `npm run test:browser` (see harness.mjs).
import { all, openExamples, variantsBrush, variantsDark, variantsMatrix, variantsSelect } from './examples.mjs'

// The variants take no -speed: the stream sends a frame a real second and
// the polls run every 2 s over 10-second buckets, so a faster clock snaps
// the slide (spec §6.8.3, rule 9) and leaves no 304s. A polled card
// changes within a bucket and a poll, hence its liveTimeout.
const examples = [
  { name: 'variants-line', go: 'variants', path: '/line', charts: 16, live: ['#line-stream', '#line-poll'], liveTimeout: 25000, check: all(variantsMatrix, variantsSelect('line-select'), variantsBrush('line-brush')), shot: true },
  { name: 'variants-area', go: 'variants', path: '/area', charts: 12, live: ['#area-stream', '#area-poll'], liveTimeout: 25000, check: variantsSelect('area-select') },
  { name: 'variants-scatter', go: 'variants', path: '/scatter', charts: 14, live: ['#scatter-stream', '#scatter-poll'], liveTimeout: 25000, check: all(variantsSelect('scatter-select'), variantsBrush('scatter-brush')) },
  { name: 'variants-annotations', go: 'variants', path: '/annotations', charts: 21, live: ['#annotations-stream', '#annotations-poll'], liveTimeout: 25000, check: variantsBrush('annotations-brush') },
  { name: 'variants-compact', go: 'variants', path: '/compact', charts: 20, live: ['#compact-live-table', '#compact-live-sparks-body'], liveTimeout: 25000, check: variantsDark, shot: true },
]

openExamples(examples)
