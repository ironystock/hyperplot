// The little that htmx and the browser leave to do on these pages.

// A list of cities that the reader has used keeps the reader's pick when a
// new answer marks another option as selected (a move of the latitude
// slider, say): that is how <select> works. The answer is right, so apply it.
document.addEventListener('htmx:after:swap', () => {
  for (const option of document.querySelectorAll('#choices option[selected]')) {
    if (!option.selected) option.selected = true
  }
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
