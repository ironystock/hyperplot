// The little that htmx and the browser leave to do on these pages.

// A list of cities that the reader has used keeps the reader's pick when a
// new answer marks another option as selected (a move of the latitude
// slider, say): that is how <select> works. The answer is right, so apply it.
document.addEventListener('htmx:after:swap', () => {
  for (const option of document.querySelectorAll('#choices option[selected]')) {
    if (!option.selected) option.selected = true
  }
})

// A date typed by hand is a change at every digit: 2027 passes through the
// year 0002, which is out of range, and htmx has the browser say so, which
// takes the digits typed so far. Pass a typed date on when the typing rests,
// and only if it is one of the almanac's.
let keyed = 0
let resting
document.addEventListener('keydown', (event) => { keyed = event.timeStamp }, true)
document.addEventListener('change', (event) => {
  const field = event.target
  if (field.type !== 'date' || !event.isTrusted || event.timeStamp - keyed > 100) return
  event.stopPropagation()
  clearTimeout(resting)
  resting = setTimeout(() => {
    if (field.validity.valid) field.dispatchEvent(new Event('change', { bubbles: true }))
  }, 600)
}, true)

// "Back to live" and "Follow the flight" go away with the view they end. Give
// their focus to the element that takes over.
const heirs = { 'zoom-out': 'zoom-in', follow: 'story-name' }
let leaving = ''
document.addEventListener('htmx:before:swap', () => { leaving = document.activeElement?.id ?? '' })
document.addEventListener('htmx:after:swap', () => {
  if (heirs[leaving] && document.activeElement === document.body) document.getElementById(heirs[leaving])?.focus({ preventScroll: true })
})

// Back and Forward replace the body, and with it the element that has the
// focus. Give the focus to its successor, found by its id.
let focused = ''
document.addEventListener('htmx:before:history:restore', () => {
  focused = document.activeElement?.id ?? ''
  document.addEventListener('htmx:after:swap', function restore() {
    document.removeEventListener('htmx:after:swap', restore)
    if (focused && document.activeElement === document.body) document.getElementById(focused)?.focus({ preventScroll: true })
  })
})
