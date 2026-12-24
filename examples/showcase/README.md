# Showcase

Two whole pages drawn by hyperplot, to show how far server-rendered charts
go when the page around them is designed too. Every chart is ordinary
output of the Go reference server, kept live by htmx 4 and hx-plot.

- **Launch night** (`/launch`): a rocket's ascent told live, from the count
  to orbit. The flight is simulated and the rocket fictional.
- **A year of light** (`/light`): an almanac of the sun and the moon for a
  place, a date and a year of your choice, computed by the server.

## Run

```sh
go run ./examples/showcase              # http://localhost:8080
go run ./examples/showcase -speed 10    # the flight and the calendar 10x faster
go run ./examples/showcase -addr :9000
go run ./examples/showcase -now 2026-12-24T20:02:00Z -utc   # T+01:00 of a flight, times in UTC
```

A count starts on every full hour and every twelve minutes after it, so
`-now` with the hour and a few minutes opens the page anywhere in the
flight: 0 to 1 minutes past is the count, 10:30 is in orbit. `-speed` takes a
number in (0, 1000]; `-now` anchors the clock rather than freezing it, and
`-utc` takes today's date in UTC instead of the local zone. The same
request at the same second of the clock gets the same bytes. The pages load
htmx 4.0.2 and the launch its `hx-sse` extension from a CDN, so the browser
needs network access; the server serves everything else itself.

## What to try: launch night

1. **One stream moves everything.** In devtools, Network, open
   `/launch/stream` and watch the EventStream tab: one message a second,
   whose `id:` is the second and whose `data:` is the whole live part:
   seven charts, the clock, the story and the log. htmx morphs it in, so in
   Elements the nodes stay and only their text and paths change.
2. **Drag across any of the time charts** to zoom in, or focus one, hold Shift
   with the arrow keys and press Enter, or fill in From and To. All five
   move, the clock runs on, and the address holds the view:
   `/launch?from=90&to=240`. Back undoes it.
3. **Click a dot** on the altitude line, or a name in the log, to read about
   that event. The request carries the dot's key, `hp-key=maxq`.
4. **Still one stream.** After each of those the list in the Network tab has one
   more `/launch/stream` and only the last is open: the answer replaces the
   streaming element instead of morphing a new address into it.
5. **Come late.** Open the page at T+09:00 and the flight so far is in it.
   Turn JavaScript off and reload: the charts are there, and the zoom, the
   log's links and Back to live still work.
6. **Watch the engine count** at T+01:38. The plan did not have that.

## What to try: a year of light

1. **Drag the latitude slider** from pole to pole. It asks while you drag,
   at most every 150 ms (`preview=1`), and only where you let go becomes a
   step in the history.
2. **Go to Tromsø, Longyearbyen or McMurdo Station.** Where the sun does not
   set or rise, the charts, the words and the times say so.
3. **Click a day** in the year chart or the moon calendar, or focus one,
   step with the arrow keys and press Enter.
4. **Mind the clock.** Cities show local time, with the steps where clocks
   change; a bare latitude keeps sun time, and the note under the chart says
   which it is.
5. **Try 29 February**, then another year. Or 21 June in Sydney.
6. **Turn JavaScript off.** The form is a plain `GET` with a Show button. Its
   fields go to `/light`, which answers with a redirect to the short address
   of the choice, the same one htmx puts in the address bar.

## Accuracy

The sun's and the moon's positions follow Jean Meeus, *Astronomical
Algorithms* (2nd ed., 1998). [sky_test.go](sky_test.go) compares them with
tables of the [US Naval Observatory](https://aa.usno.navy.mil/data):

| What | Agrees with the tables | Tested on |
|---|---|---|
| Sunrise, sunset, solar noon, civil twilight | to the minute (61 s, as the tables are rounded to minutes) | 19 days from 1975 to 2090 in ten cities, from Singapore to Longyearbyen and McMurdo |
| Moonrise and moonset | within 2 minutes | 12 of those days |
| New, full and half moons | within 3 minutes | 30 of them in 1975, 2000, 2027 and 2060, and all 50 of 2026, asked for from every day before them |
| Share of the moon that is lit | to the table's 1% | the first five days of each month of 2027 |
| Equinoxes and solstices | the right date | 2027, in three time zones |

Rise and set are for the upper edge of the sun on a level horizon at sea
level in average air. Real horizons and real air differ, most of all near
the poles, where the sun moves along the horizon and a little bending of
light can shift a sunrise by many minutes. Times of cities are as good as
the time zone database that Go embeds (`time/tzdata`): it knows the past
from 1970 on, and takes today's rules for the years to come.

## Key code

| What | Where |
|---|---|
| The flight: thrust, drag, gravity, propellant | [flight.go](flight.go) `simulate` |
| The events and their stories | [events.go](events.go) |
| Five charts on one time axis, labelled as a count | [launchcharts.go](launchcharts.go) `moment.axis`, `tick` |
| Phases and event lines: `plot.SpanX`, `plot.RuleX` with `Class` | [launchcharts.go](launchcharts.go) `phases`, `rules` |
| Dots that name what they stand for: `Dot.Keys`, `Dot.ValueFormat`, `OmitMissing` | [launchcharts.go](launchcharts.go) `altitudeChart` |
| `plot.Gauge` and `plot.Bullet` with targets | [launchcharts.go](launchcharts.go) `speedGauge`, `propellantChart` |
| Two gestures and a stream, one answer | [templates/launch.html](templates/launch.html), [launch.go](launch.go) `gestureView`, `launchFlight` |
| SSE: `hx.NewStream`, `Retry`, `SendID`, `LastEventID` | [launch.go](launch.go) `launchStream` |
| Bands that hide what is under them, and a line over them (`plot.Shape` with `Over`) | [lightcharts.go](lightcharts.go) `yearChart` |
| `plot.Radar` for up to three places | [lightcharts.go](lightcharts.go) `daylightRadar` |
| `plot.Heatmap`, on its side on a phone, with one cell outlined | [lightcharts.go](lightcharts.go) `moonCalendar`, `moonMarkCSS` |
| One form for two pairs of fields that say the same thing | [light.go](light.go) `choiceOf` |
| Every choice an address: `HX-Push-Url`, or a redirect without script | [light.go](light.go) `light` |
| The sun and the moon | [sky.go](sky.go) |
| Clocks, daylight saving time, days without a sunrise | [places.go](places.go) |
| A chart's width from one number for the whole page (`hx-plot:autosize`) | [launch.go](launch.go) `columns`, [light.go](light.go) `lightColumns` |
| Two themes: `plot.TraceTheme().Dark` in both modes, and a paper of its own | [server.go](server.go) `glass`, [lightcharts.go](lightcharts.go) `paper` |

## How it works

**One width for a page of charts.** Each page asks for its content once more
when it has loaded, with the width of the whole content area (`hp-w`,
[spec §4.6](../../spec/spec.md#46-size-parameters)). The server knows the
layout: it uses the same breakpoints as the stylesheet's container queries
and draws every chart at the width its column will have.

**What the page shows is what the address says.** Both pages read their
state from the query and write it back in one order, so a view has one
address. A gesture's answer carries `HX-Push-Url` only when the view differs
from the one in `HX-Current-URL`, so a resize adds nothing to the history.
Anything that is not valid is left out, and the page falls back to a
default; nothing from a query is echoed as it came.

**The stream's element is replaced, not morphed.** The stream's address
names the view, because each reader's charts depend on it. htmx 4.0.2 keeps
the old connection when a morph changes `hx-sse:connect` on a connected
element ([docs/htmx.md](../../docs/htmx.md)), so these swaps are a plain
`innerHTML`, and the messages inside the stream are morphs.

**A plan and a flight.** `simulate` runs twice, once with an engine that
stops at T+98 s. Everything on the page is read from those two lists of
readings, so the speed, the altitude and the propellant cannot disagree.

## Tests

```sh
go test ./examples/showcase
cd client && node --test --test-concurrency=1 --test-timeout=180000 browser/showcase.browser.mjs   # needs npm ci
```

[sky_test.go](sky_test.go) holds the published values.
[launch_test.go](launch_test.go) adds up the climb and the speed and
compares the sums with the altitude and the distance, holds the propellant
against the rocket equation, checks the numbers the stories state, and
drives every gesture and the stream. [light_test.go](light_test.go) covers
how the form and addresses are read, clicks on the charts, the words for
polar days, leap years and clock changes, and every city.
[main_test.go](main_test.go) covers the routes, the Content Security Policy,
well-formed SVG, unique ids, hostile parameters and equal bytes for equal
requests. [showcase.browser.mjs](../../client/browser/showcase.browser.mjs)
drives both pages in Chrome.
