# Named SSE events

One server-sent event stream that carries two kinds of message: chart
frames, which htmx swaps into the chart, and a named `alert` event, which
makes a second element on the page fetch its own content with an ordinary
GET. It uses htmx's `hx-sse` extension and `hx.Stream`'s `Event` method,
with no script of its own and no `hx-on`.

## Run

```sh
go run ./examples/recipes/sse-events            # http://localhost:8080
go run ./examples/recipes/sse-events -addr :9000
go run ./examples/recipes/sse-events -now 2026-03-03T14:00:00Z -utc   # a fixed start, times in UTC
go run ./examples/recipes/sse-events -speed 10  # an alert every few seconds
```

`-now` starts the clock at that instant and keeps it running (at `-speed`,
default 1); `-utc` draws times in UTC instead of the local zone. The
[recipes index](../README.md#run) lists the flags every recipe takes.

## What to look at

1. The queue depth slides left once a second, under a rule at the limit
   of 700. Each time the line crosses the rule, either way, a row appears
   at the top of "Limit crossings" and the summary above it changes.
2. In devtools' Network panel, open `GET /stream/queue?hp-w=…` and its
   EventStream tab. Most messages have no type: they are the frames, each
   with an `id` (the second it shows). Now and then a message of type
   `alert` comes just before a frame, with data such as
   `above 700 at 14:20:33 (708 jobs)` and no id.
3. Right after each `alert`, a `GET /alerts` appears in the Network panel,
   sent by the panel (`HX-Source: div#alerts`). One more comes each time
   a stream opens, starting with the page's first. Frames send no request.
4. Resize the window. The chart's container fetches a new stream element
   at its new width and the old stream closes, as in the
   [sse-stream](../sse-stream/) recipe. When the new stream opens the
   panel fetches its list once, which catches it up with any crossing
   between the two streams, and from then on it hears the new stream's
   alerts.
5. Stop the server while the page is open, wait for a crossing's worth of
   time, and start it again (without `-now`, which would start the clock
   over, behind the second the page shows). `hx-sse` reconnects with the
   last frame's id as `Last-Event-ID`; if the queue crossed the limit
   since that second, the first message is an `alert`. Either way the
   panel fetches its list when the stream opens again, so it catches up.

## Key code

| What | Where |
|---|---|
| The panel: `hx-get="/alerts" hx-trigger="alert from:body, htmx:sse:after:connection from:body" hx-swap="innerMorph"` | `page.html` |
| The container and the stream element, as in sse-stream | `page.html`; `main.go`: `card` |
| `stream.Event("alert", …)` before `stream.SendID(id, svg)` | `main.go`: `stream` |
| A missed crossing replayed after `stream.LastEventID()` | `main.go`: `stream` |
| `/alerts`: the list rendered from the data, the same template the page uses | `main.go`: `alerts`, `alertsData` |
| The crossings: `depth`, `crossingAt`, `latestCrossing`, `recentCrossings` | `main.go` |
| The limit drawn as `plot.RuleY` on a fixed Y domain | `main.go`: `chart` |

## How it works

`hx-sse` swaps a message without an `event:` field into the stream
element ([spec §4.5](../../../spec/spec.md#45-transports)). A message with
one is not swapped: htmx 4.0.2's `hx-sse` calls
`htmx.trigger(streamElement, name, {data, id})`, which dispatches a DOM
`CustomEvent` with exactly that name (no `htmx:` prefix, and the
`metaCharacter` setting does not rewrite it) on the stream element, with
`bubbles: true`. Any element can react to it with
`hx-trigger="<name> from:<element>"`, as
[Named events](../../../docs/htmx.md#named-events) in the htmx guide
shows.

Three things decide how this page listens:

- **`from:body`, not `from:` the stream element.** htmx finds a `from:`
  element once, when it processes the listening element. Here the stream
  element is replaced on every resize (and the page's first one, which
  has no stream, is replaced on `load`), so a listener on it would hear
  nothing. Body is never replaced, and every named event bubbles to it.
  Use `from:#id` only when the stream element lives as long as the page.
- **The event is a signal, the GET reads the state.** htmx does not send
  the event's data with the request, and the panel does not need it:
  `/alerts` renders the last six crossings from the data and the clock,
  with the template the page itself renders. The data is still useful in
  devtools and to a listener in a script file. Don't reach for `hx-on` or
  a trigger filter (`alert[...]`) to use it: htmx 4.0.2 compiles both with
  `new Function`, which a `script-src 'self'` policy blocks (see
  [Content Security Policy](../../../docs/htmx.md#content-security-policy)).
- **Re-read the list whenever a stream opens.** A new connection (on
  `load`, and after every resize) has no `Last-Event-ID`, so the server
  cannot know what the panel missed while no stream was open: the time
  between rendering the page and the first stream, or between the old
  stream's last frame and the new one's first, which is a second or so of
  clock time at `-speed 1` and ten or more at `-speed 10`. A crossing in
  that gap is never sent as an alert. So the panel also listens for
  `htmx:sse:after:connection from:body`, which `hx-sse` fires, bubbling,
  on the stream element each time a stream opens (reconnects included),
  and fetches the list then too. The GET only re-reads the list, so an
  extra one is harmless.

The stream sends the alert before the frame that first shows the
crossing. An event carries no id, so the frame's id acknowledges
everything before it: a client that drops between the two reconnects
with the previous second and gets the alert again. Twice is harmless,
because the panel's GET only re-reads the list. A new connection reports
crossings from its first frame on, and the panel's GET when it opens
covers the time before that.

The panel swaps with `innerMorph`, and each row's id is the second of its
crossing, so the morph inserts only the new row; with `aria-live="polite"`
on the panel a screen reader announces that row and the new summary.

## A named event or a second stream?

Use a named event on the stream you already have when:

- the second element changes **because of** what the stream reports
  (a crossing, a deploy, a new error), rarely, and can fetch its own
  content with a GET;
- it should stay in step with the chart: one connection keeps the
  alert and the frame that shows it in order;
- you want to spend no extra connection. Over HTTP/1.1 a browser shares
  about six connections per origin across all its tabs, and each stream
  holds one (see the htmx guide's
  [operational notes](../../../docs/htmx.md#operational-notes)).

Open a second stream when:

- the second element's content **is** the payload, updated often enough
  that a GET per event would cost more than pushing the markup;
- it has its own lifetime or URL: it must keep running while the chart's
  stream is replaced (a resize here reconnects the chart's stream, and
  its alerts with it), or it carries different filters, sizes or
  permissions;
- other pages listen to it without the chart.

If the second element changes with every frame, send it in the frame
instead, as an [`hx.Partial`](../../../docs/htmx.md#pattern-4-multi-target-updates)
in the same message.

## Tests

```sh
go test ./examples/recipes/sse-events
```

They check the page (status, CSP header, the pinned htmx and `hx-sse` tags
with their integrity hashes, the container's and the panel's attributes,
no `hx-sse:connect` on the page itself, no `hx-on`, no inline script), the
stream element for several `hp-w` values, and the panel's `/alerts`
answer (summary, newest row first, ids, `<time>` elements). Over a day of
data, crossings alternate up and down and are at least ten seconds apart,
so the depth never flaps across the limit. Through a real
`httptest.Server`, a stream whose clock moves 7 s per tick sends frames
with rising ids and `retry: 2000` on the first, and before a frame an
`alert` event with no id exactly when the queue crossed the limit since
the previous frame, never on a new connection's first frame. A reconnect
with `Last-Event-ID` gets a crossing it missed as an alert before its
first frame (with the pending `retry:`), and does not get the second it
already shows. As in sse-stream, they also check the `503` with
`HX-Reswap: none` when a stream cannot start, that the handler returns
once the client disconnects, that Ctrl-C shuts the server down with a
stream open, and the `-now`, `-speed` and `-utc` flags.

`client/browser/recipe-sse-events.browser.mjs` runs the recipe in Chrome
(`cd client && npm ci`, then
`node --test --test-concurrency=1 --test-timeout=180000 browser/recipe-sse-events.browser.mjs`):
every `alert` event reaches the page as a bubbling event from the stream
element, and every alert and every stream opening is followed by a
`GET /alerts` from the panel; no request comes without one while frames
outnumber alerts. The panel then shows the crossing the event named, and
its summary is what `GET /alerts` answers. After a resize replaces the
stream (the test holds the new stream back for seven seconds, so the
queue crosses the limit while no stream is open), the panel's first
request is the new connection's, its answer shows that crossing, and the
panel still hears the new stream's alerts, all with no page or console
error under the page's policy.
