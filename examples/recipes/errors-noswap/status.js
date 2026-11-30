// status.js: the errors-noswap recipe's status line. It tells the reader
// how the chart's last poll went, and waits out a Retry-After.
//
// A script file, because the page's policy is script-src 'self': no
// inline script, and no hx-on (htmx 4.0.2 compiles hx-on code with
// new Function, which that policy blocks). It listens for htmx's own
// events from the polling wrapper, #requests-poll:
//
//   htmx:after:request  every answer: 200, 204, 4xx and 5xx alike. It
//                       fires before htmx decides whether to swap, so it
//                       sees the answers noSwap keeps off the chart.
//   htmx:error          no answer at all: the hx-config timeout, or the
//                       server is unreachable.
//   htmx:before:request cancelled while a Retry-After wait runs, so the
//                       polls inside the wait are skipped. htmx itself
//                       ignores Retry-After and keeps polling every 2 s.
//
// It writes with textContent only, and only when the text changes, so the
// role="status" line is not announced again for every identical answer.
;(() => {
  'use strict'

  const POLL = 'requests-poll'
  let resumeAt = 0 // Date.now() before which polls are skipped

  const fromPoll = (e) => e.target instanceof Element && e.target.id === POLL

  const say = (state, text) => {
    const el = document.getElementById('status')
    if (!el) return
    el.setAttribute('data-state', state)
    if (el.textContent !== text) el.textContent = text
  }

  // retrySeconds reads Retry-After: delay-seconds, or an HTTP date
  // (RFC 9110 §10.2.3). It returns 0 when there is none.
  const retrySeconds = (headers) => {
    const v = (headers?.get('Retry-After') || '').trim()
    if (/^\d+$/.test(v)) return Number(v)
    const at = Date.parse(v)
    return Number.isNaN(at) ? 0 : Math.max(0, Math.ceil((at - Date.now()) / 1000))
  }

  // reason is a short plain-text body, the server's own words for the
  // failure. HTML (a proxy's error page) and long bodies are left out.
  const reason = (headers, text) => {
    const type = headers?.get('Content-Type') || ''
    const s = (text || '').trim()
    return type.startsWith('text/plain') && s && s.length <= 120 && !s.includes('\n') ? s : ''
  }

  document.addEventListener('htmx:before:request', (e) => {
    if (fromPoll(e) && Date.now() < resumeAt) e.preventDefault()
  })

  document.addEventListener('htmx:after:request', (e) => {
    const res = e.detail?.ctx?.response
    if (!fromPoll(e) || !res) return
    const status = res.status
    if (status < 400) {
      resumeAt = 0
      if (status === 204) say('idle', 'Last poll: 204 No Content. Nothing new, so the chart stays as it is.')
      else say('ok', `Live: the last poll answered ${status} and the chart was redrawn.`)
      return
    }
    const name = [status, res.raw?.statusText].filter(Boolean).join(' ')
    const why = reason(res.headers, e.detail.ctx.text)
    const wait = retrySeconds(res.headers)
    resumeAt = wait ? Date.now() + wait * 1000 : 0
    say(
      'error',
      `Last poll: ${name}${why ? ` (${why})` : ''}. The chart keeps its last good frame.` +
        (wait ? ` Waiting ${wait} s before the next poll, as Retry-After asks.` : ''),
    )
  })

  document.addEventListener('htmx:error', (e) => {
    const ctx = e.detail?.ctx // htmx:error from a swap or an init carries no ctx
    if (!fromPoll(e) || !ctx) return
    resumeAt = 0
    if (ctx.request?.signal?.reason === 'timeout') {
      say('error', 'Last poll: timed out, no answer within 3 s. The chart keeps its last good frame.')
    } else {
      say('error', 'Last poll: no answer, the server may be down. The chart keeps its last good frame.')
    }
  })
})()
