# Errors and noSwap

What a live chart does when its server fails: it keeps its last good frame,
and a status line says what went wrong. The chart polls every two seconds;
radio buttons make the next polls answer `503` with `Retry-After`, `500`,
`429` with `Retry-After`, a response slower than the page's timeout, or
`204` "nothing new".

## Run

```sh
go run ./examples/recipes/errors-noswap            # http://localhost:8080
go run ./examples/recipes/errors-noswap -addr :9000
go run ./examples/recipes/errors-noswap -now 2026-03-03T14:00:00Z -utc   # a fixed start, times in UTC
```

`-now` starts the clock at that instant and keeps it running (at `-speed`,
default 1); `-utc` draws times in UTC instead of the local zone. The
[recipes index](../README.md#run) lists the flags every recipe takes.

## What to look at

1. Pick **503**. The next poll answers `503 Service Unavailable` with
   `Retry-After: 5`. The chart stays as it was, and the status line reads
   *Last poll: 503 Service Unavailable (the metrics store is down for
   maintenance). The chart keeps its last good frame. Waiting
   5 s before the next poll, as Retry-After asks.* In devtools' Network
   panel the polls now come about six seconds apart instead of two: htmx
   keeps its two-second interval, and the script skips the polls at two
   and four seconds, so the first one after the five-second wait is the
   one at six.
2. Pick **500**. The server's render fails (the recipe feeds it one value
   too few). The answer is a plain-text `500`, never half an SVG, and the
   error itself is in the server's log, not the page.
3. Pick **Slow**. The server takes five seconds; the page gives up at three
   (`hx-config='{"timeout":3000}'`), htmx fires `htmx:error`, and the status
   line says the poll timed out. The server's log shows that it noticed the
   client go away and wrote nothing.
4. Pick **204**. Nothing new: htmx swaps nothing, and the status line says so.
5. Pick **Healthy**. The next poll answers `200`, the line slides on, and the
   status line reads *Live*.
6. Try it by hand: `curl -i 'localhost:8080/charts/requests?fail=503'`
   (or `500`, `429`, `204`, `slow`), and stop the server while the page is
   open: the status line says the server may be down, and the chart stays.

## Key code

| What | Where |
|---|---|
| `"noSwap":[204,304,"4xx","5xx"]` keeps every error off the chart | `page.html`: `htmx-config` |
| `hx-include="#fail"` sends the picked mode as `?fail=` with every poll | `page.html` |
| `hx-config='{"timeout":3000}'` makes a slow poll fail in 3 s, not htmx's default 60 | `page.html` |
| Each mode's status, `Retry-After`, plain-text reason and log line | `main.go`: `requests` |
| The whole chart is rendered before the first byte is written | `main.go`: `requests` |
| The slow mode stops, writing nothing, when the client goes away | `main.go`: `requests` |
| The status line, written with `textContent` | `status.js` |
| Polls inside a `Retry-After` wait are skipped | `status.js`: `htmx:before:request` |

## How it works

**The client keeps the chart.** htmx 4 swaps every response except those in
`htmx.config.noSwap`, which defaults to `[204, 304]`. The page sets it to
`[204,304,"4xx","5xx"]`, so a client or server error, whether this
handler, a proxy or a middleware wrote it, never replaces the chart
([spec §4.5](../../../spec/spec.md#45-transports);
[Errors your handler never sees](../../../docs/htmx.md#errors-your-handler-never-sees)
in the htmx guide). A timeout or a dropped connection has no response at
all, so there is nothing to swap. Either way the chart keeps its last good
frame, and since the next good frame keeps `id="requests"`, `innerMorph`
slides the line on from there when the server recovers.

**The server says what happened.** The handler in `main.go`:

- renders the chart into memory first (`Render` returns the bytes or an
  error), so a failure is known before anything is written: the answer is a
  clean `500`, never a `200` with half an SVG;
- answers a failure with its status and a short `text/plain` reason
  (`http.Error`), and keeps the detail (here, the render error) for its log;
- sends `Retry-After` (in seconds) with a `503` or a `429`, when it knows
  the client should wait;
- sends `Cache-Control: no-store` on every answer, so no cache keeps a
  failure, or a stale chart, after the server has recovered;
- answers "nothing new" with a bodiless `204`, which htmx does not swap;
- logs every failure, quoting a bad parameter with `%q`; and
- in the slow mode waits on the wall clock, stopping as soon as the
  request's context ends, so a client that gave up gets nothing at all.

**The status line.** The page's policy allows scripts from its own origin
only (`script-src 'self'`), so the status line is written by a script file,
`status.js`, and not by inline script or `hx-on`, which htmx 4.0.2 compiles
with `new Function` (blocked by that policy). The script listens for three
htmx events from the polling wrapper:

- `htmx:after:request` fires for every answer, before htmx decides whether
  to swap it, so it sees the `204`s and the errors that noSwap keeps off the
  chart. The script reads the status and `Retry-After`, and shows a short
  `text/plain` body as the server's reason (a proxy's HTML error page it
  leaves out).
- `htmx:error` fires when there is no answer: the request's abort signal
  says `timeout` when the `hx-config` timeout ran out; anything else means
  the server could not be reached.
- `htmx:before:request` is cancelled while a `Retry-After` wait runs. htmx
  does not read `Retry-After` and keeps polling every two seconds; the
  script skips those polls, so the server is asked again only after the wait,
  at the first two-second poll after it (six seconds after a
  `Retry-After: 5`).

It writes with `textContent`, and only when the text changes, so the
`role="status"` line is not announced again for every identical answer.

Why not without a script? An htmx attribute or a server-sent fragment can
tell the reader about an answer that has a body, but not about the others:

- In htmx 4.0.2's source, `hx-status:5xx="…"` never applies here: htmx
  tries the exact code, then `50x`, then `5xx`, and checks each against
  `noSwap` before `hx-status`, so `"5xx"` in noSwap wins. An exact
  `hx-status:503` or a `hx-status:50x` is tried before the `"5xx"` pattern
  and would override noSwap for those codes, which is easy to do by
  accident.
- In htmx 4.0.2's source, noSwap turns off only the main swap, so an
  `<hx-partial hx-target="#status">` in the error body would still reach
  the status line. But only for errors this handler wrote: a `204` has no
  body, a timeout or a dropped connection has no response, and a proxy's
  error page has no partial. The [filters recipe](../filters-form/) uses `<hx-partial>` for
  its summary line on a `200`.

The script covers every case with one mechanism.

## Tests

```sh
go test ./examples/recipes/errors-noswap
cd client && node --test --test-concurrency=1 --test-timeout=180000 browser/recipe-errors-noswap.browser.mjs
```

The Go tests check the page (status, CSP header, the pinned htmx tag, the
noSwap config, the polling, include and timeout attributes, the radios,
that every script is a file, no `style` or `on*` attributes), that the
page always loads healthy, each mode's status, `Retry-After`,
`Cache-Control`, content type, body and log line, that a render error
goes to the log and not to the client, that the slow mode waits and
writes nothing to a client that has gone, that rendering is
deterministic, and that `status.js` uses `textContent` only. The browser
test runs the recipe in Chrome: the chart keeps its frame through `503`s
(which come at least `Retry-After` apart), `500`s, a timeout and `204`s,
the status line says which, the server sees a timed-out poll leave,
Healthy brings the chart back, and with the server stopped the chart
stays and the status line says the server may be down.
