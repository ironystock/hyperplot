"""render_align.py: small multiples, the panels of one figure on shared
axes, as Go's plot.Align (plot/align.go).

    panels = align([eu, us, apac])

A figure of several charts, one per region, host or customer, is read by
comparing them, so equal things must look equal: align returns copies of
the charts with the same scales, one colour and one shape per series name,
and plots in one place. The page lays them out; each stays a chart of its
own, rendered by render.render, with its own id, table and tooltips.

It reads what each chart asks alone (render.prepare, or the plan of an
element chart), works out what they ask together, and writes that into the
copies as fields a caller could set too: domains, categories, slots,
symbols, thresholds and least margins. The two things no field can say, the
kind of x axis of a chart without x values and the ticks of a domain that
is rounded already, go into Chart.shared.
"""

from __future__ import annotations

import math
from dataclasses import dataclass, replace
from datetime import timedelta
from typing import Callable, Iterable, NamedTuple, Optional, Sequence

import render_el
import render_heatmap
import render_radar
import render_ranges
import render_rows
import render_treemap
import render_units
from hp_wire import wire_text
from render import (_KIND_VALUES, _UNIX, ELEMENTS, MAX_CELLS, MAX_SERIES, NAMED, ONCE_PER_CATEGORY, RuleX,
                    SpanX, Chart, Draft, Heatmap, Margins, Mark, Pie, Shared, Ticks, Units, XExtent, _annot_xs,
                    _check_id, _desc, _shift, _x_kind, bubble_max, lay_out, plan, prepare, x_linear)
from render_comparisons import fill_shapes
from render_frame import MAX_MARGIN, Box, common_round

SHARES = ('xy', 'x', 'y', 'none')
MAX_PANELS = 64  # the most charts align takes, as in Go
# How often at most it looks for domains that hold every bubble, and for
# margins that hold every label. Both only grow, and settle in two or three.
MAX_PASSES = 8


def align(charts: Sequence[Chart], share: str = 'xy') -> list[Chart]:
    """Copies of charts, set to be read side by side.

    share names the axes whose scales become the same in every chart: 'xy'
    both, 'x' or 'y' one of them (say so on the page: a reader takes equal
    heights for equal), 'none' neither. Whatever it says, a series name has
    one colour in every chart, dumbbells of one name have one shape, and
    the plots line up: those of charts on axes with each other, and so those
    of treemaps, all with the same margins; and those of pies, gauges and
    radars with those of their kind and of their width and height, since one
    of another size has nothing to line up with them.

    A numeric or time axis gets the least domain that holds every chart's
    own: its data, zero where a chart draws bars or areas, room for
    bubbles, and a domain a chart fixes, which is used as it is when it
    holds all the rest. Categories get one list, in which each chart keeps
    its order as far as they agree; one that a chart lacks keeps an empty
    place there. Axes are shared by their role: a horizontal chart shares
    its categories as x and its values as y. A heatmap shares its columns
    as x, its rows and its thresholds, and so its colours, as y; radars
    their spokes as x and their rings as y; units their categories as x and
    what an icon stands for as y; a funnel its stages as x. A pie, a
    treemap and a gauge have no axis to share. Bubbles have one
    bubble.max unless share is 'none'.

    A chart without data takes part: it draws the shared axes and adds no
    values. One chart alone, or the only one of its kind, has nothing to
    share but its slots and symbols, and is drawn as it was. Give each chart
    an id and a title that names its panel. For a live figure align all its
    charts on every render, or fix the domains.

    Neither the charts nor their marks are changed; the copies share the
    data columns with them. Raises ValueError for no charts or more than
    64, a chart that cannot be rendered (naming it: "chart 2: ..."), an
    unknown share, x values of different kinds, or a log and a linear axis,
    where the axis is shared, one name pinned to two slots or two to one,
    more than eight names in all, thresholds that differ between heatmaps
    that share y, and categories that contradict the order of a waterfall's
    or a funnel's steps."""
    if not 1 <= len(charts) <= MAX_PANELS:
        raise ValueError(f'align takes 1 to {MAX_PANELS} charts, not {len(charts)}')
    if share not in SHARES:
        raise ValueError(f'unknown share {share!r} (one of {", ".join(SHARES)})')
    f = _Figure([replace(c, marks=list(c.marks)) for c in charts], 'x' in share, 'y' in share)
    f.slots()
    f.shapes()
    if len(f.out) == 1:
        return f.out  # nothing to share: its own layout stands, to the byte
    if f.x:
        f.x_kinds()
        f.categories()
    f.domains()
    if f.y:
        f.radars()
        f.heatmaps()
    f.line_up()
    return f.out


class ColorName(NamedTuple):
    """What a colour stands for: a series' name and how many series of that
    name come before it in its chart, or for a series without a name its
    place among the series."""
    name: str
    n: int

    def __str__(self) -> str:
        return repr(self.name) if self.name else f'series {self.n + 1}'


@dataclass
class ColorUse:
    """One place where a chart uses a colour."""
    key: ColorName
    chart: int
    what: str  # the mark, for errors
    pin: int  # the slot the caller gave it, 0 for none
    neutral: bool  # drawn in neutral ink: it takes a slot after all others
    set: Callable[[int], None]  # gives it one, in the copy


def _planned(c: Chart):
    """Chart c as its own module lays it out: a render.Plan, or the plan of
    an element chart."""
    el = next((m for m in c.marks if isinstance(m, ELEMENTS)), None)
    if el is None:
        return plan(c)
    render_rows.check_horizontal(c)
    _check_id(c)
    if el.kind == 'pie':
        return render_el.plan(c)
    if el.kind == 'funnel':
        return render_rows.plan_funnel(c)
    if el.kind == 'gauge':
        return render_ranges.plan_gauge(c)
    module = {'treemap': render_treemap, 'heatmap': render_heatmap, 'radar': render_radar, 'units': render_units}[el.kind]
    p = module.build(c)
    module.layout(p)
    return p


def _in_chart(i: int, e: ValueError) -> ValueError:
    return ValueError(f'chart {i}: {e}')


def _union(spans: Iterable[Optional[tuple]], key: Callable = lambda v: v) -> Optional[tuple]:
    """The least domain that holds spans, None without any."""
    ends = [v for s in spans if s is not None for v in s]
    return (min(ends, key=key), max(ends, key=key)) if ends else None


def _instant(t) -> timedelta:
    """An aware datetime for comparing: two of one time zone compare by the
    clock on the wall."""
    return t - _UNIX


class _Figure:
    """The state of one align: the copies it returns, what each chart was as
    given, a Draft for one on axes or an element chart's plan, and which
    axes are shared."""

    def __init__(self, out: list[Chart], x: bool, y: bool):
        self.out, self.x, self.y = out, x, y
        self.given: list = []
        for i, c in enumerate(out):
            try:
                if any(isinstance(m, ELEMENTS) for m in c.marks):
                    self.given.append(_planned(c))
                else:
                    self.given.append(prepare(c))
                    lay_out(self.given[i])  # what is wrong with it alone is said here
            except ValueError as e:
                raise _in_chart(i, e) from e
        self.axes = [i for i, d in enumerate(self.given) if isinstance(d, Draft)]
        self.kind: Optional[str] = None  # the x axis's, where it is shared

    def set(self, i: int, **fields) -> None:
        self.out[i] = replace(self.out[i], **fields)

    # ---- Colours and shapes -----------------------------------------------------

    def uses(self, i: int) -> list[ColorUse]:
        """The colours of chart i."""
        c, out, seen = self.out[i], [], {}

        def add(name: str, what: str, pin: int, neutral: bool, set_: Callable[[int], None]) -> None:
            n = seen.get(name, 0) if name else len(out)
            seen[name] = seen.get(name, 0) + 1
            out.append(ColorUse(ColorName(name, n), i, what, pin, neutral, set_))
        for k, m in enumerate(c.marks):
            if isinstance(m, Pie):  # a slice is named by its category
                pie = c.marks[k] = replace(m, slots=[0] * len(m.xs))
                for j, x in enumerate(m.xs):
                    cat = wire_text(x or '')
                    add(cat, f'{_desc(k, m)}: category {cat!r}', m.slots[j] if m.slots is not None else 0,
                        bool(m.other) and cat == wire_text(m.other), lambda slot, pie=pie, j=j: pie.slots.__setitem__(j, slot))
            elif isinstance(m, NAMED) and not isinstance(m, Heatmap):  # not an annotation, nor what the ramp colours
                name = m.name or (c.y_label if m.kind == 'gauge' else '')
                add(wire_text(name), _desc(k, m), m.slot, m.kind == 'diverging' and m.neutral,
                    lambda slot, k=k, m=m: c.marks.__setitem__(k, replace(m, slot=slot)))
        return out

    def slots(self) -> None:
        """One slot for each name in all charts: the one a chart pins it to,
        or the lowest free one in order of appearance."""
        uses = sorted((u for i in range(len(self.out)) for u in self.uses(i)), key=lambda u: u.neutral)
        names = list(dict.fromkeys(u.key for u in uses))
        pinned: dict[ColorName, ColorUse] = {}
        for u in uses:
            if not u.pin:
                continue
            was = next((w for w in pinned.values() if w.pin == u.pin), pinned.get(u.key))
            if was is not None and (was.key, was.pin) != (u.key, u.pin):
                raise ValueError(f'chart {u.chart}: {u.what}: slot {u.pin}, but chart {was.chart} pins {was.key} to slot '
                                 f'{was.pin}')
            pinned.setdefault(u.key, u)
        if len(names) > MAX_SERIES:
            raise ValueError(f'the charts have {len(names)} series names; at most {MAX_SERIES} can be told apart by colour, '
                             'so name each series for what it measures and say in title what sets its chart apart')
        slots = [pinned[n].pin if n in pinned else 0 for n in names]
        render_el.fill_slots(slots)  # no two are the same
        at = dict(zip(names, slots))
        for u in uses:
            u.set(at[u.key])

    def shapes(self) -> None:
        """One shape for the dumbbells of each name: the symbol of the first
        chart that sets one, or the first shape free in order of
        appearance. A chart that sets another keeps it, and one that has
        the shape for another name already picks its own."""
        symbols: dict[ColorName, str] = {}
        uses, taken = [], []  # taken: the symbols each chart has
        for c in self.out:
            seen: dict[str, int] = {}
            taken.append(set())
            for k, m in enumerate(c.marks):
                if not isinstance(m, Mark) or m.kind != 'dumbbell':
                    continue
                name = wire_text(m.name or '')
                key = ColorName(name, seen.get(name, 0))
                seen[name] = key.n + 1
                symbols[key] = symbols.get(key) or m.symbol
                if m.symbol:
                    taken[-1].add(m.symbol)
                else:
                    uses.append((c, taken[-1], k, key))
        names = list(symbols.values())
        fill_shapes(names)
        symbols = dict(zip(symbols, names))
        for c, has, k, key in uses:
            if symbols[key] not in has:
                has.add(symbols[key])
                c.marks[k] = replace(c.marks[k], symbol=symbols[key])

    # ---- The x axis ---------------------------------------------------------------

    def kind_of(self, i: int) -> tuple[Optional[str], str]:
        """The kind of chart i's x values, None when it has none, or none
        yet, and what has them."""
        c, d = self.out[i], self.given[i]
        if not isinstance(d, Draft):
            return ('band' if c.marks[0].kind in ('funnel', 'heatmap', 'radar', 'units') else None), _desc(0, c.marks[0])
        for k, m in enumerate(c.marks):
            if isinstance(m, NAMED):
                xs = m.edges if m.kind == 'bins' else () if m.kind == 'cells' else m.xs
                kind = 'linear' if m.kind == 'cells' else 'band' if m.kind in ONCE_PER_CATEGORY else _x_kind(k, m, xs)
                if kind is not None:
                    return kind, _desc(k, m)
        if d.x.kind is not None:  # by its domain, its categories or being horizontal
            return d.x.kind, 'the chart'
        for k, m in enumerate(c.marks):
            if isinstance(m, (RuleX, SpanX)) and (kind := _x_kind(k, m, _annot_xs(m))) is not None:
                return kind, _desc(k, m)
        return None, ''

    def x_kinds(self) -> None:
        """Check that the charts have one kind of x values, and give it to
        those without any, once a chart draws an axis of it. A heatmap
        counts before it has columns, as in Go."""
        first, drawn = 0, False
        for i, d in enumerate(self.given):
            drawn = drawn or (d.x.kind is not None if isinstance(d, Draft) else
                              bool(self.cats(i)) or self.out[i].marks[0].kind == 'heatmap')
            kind, what = self.kind_of(i)
            if kind is None:
                continue
            if self.kind is None:
                self.kind, first = kind, i
            elif kind != self.kind:
                raise ValueError(f'chart {i}: {what} has {_KIND_VALUES[kind]} for x, but chart {first} has '
                                 f'{_KIND_VALUES[self.kind]}; charts that share x need one kind')
        if not drawn:
            self.kind = None
        for i in self.axes:
            self.set(i, shared=replace(self.out[i].shared or Shared(), kind=self.kind))

    def cats(self, i: int) -> list[str]:
        """The categories of chart i."""
        d = self.given[i]
        if isinstance(d, Draft):
            return [wire_text(k) for k in d.x.cats]
        kind = d.c.marks[0].kind
        return ([s.k for s in d.stages] if kind == 'funnel' else d.cols if kind == 'heatmap' else
                d.cats if kind in ('radar', 'units') else [])

    def categories(self) -> None:
        """One list of categories for the charts over categories."""
        every = merge_order([self.cats(i) for i in range(len(self.out))])
        for i, d in enumerate(self.given if every else ()):
            kind, _ = self.kind_of(i)
            if kind == 'band' or kind is None and isinstance(d, Draft):
                self.set(i, categories=list(every))

    # ---- The domains ----------------------------------------------------------------

    def domains(self) -> None:
        """One x domain, one y domain and one largest bubble for the charts on
        axes, each where it is shared. One alone keeps its own."""
        if len(self.axes) < 2 or not (self.x or self.y):
            return
        drafts = {i: replace(self.given[i]) for i in self.axes}
        sized = [i for i, d in drafts.items() if any(s.sized for s in d.series)]
        most = max((bubble_max(drafts[i].c, drafts[i].series) for i in sized), default=0.0)
        for i in sized:
            self.set(i, bubble=replace(self.out[i].bubble, max=most))
        first = self.axes[0]
        for i in self.axes:
            for axis, shared in (('x', self.x and self.kind == 'linear'), ('y', self.y)):
                log, other = (getattr(self.out[j], f'{axis}_log') for j in (i, first))
                if shared and log != other:
                    names = {True: 'log', False: 'linear'}
                    raise ValueError(f"chart {i}: the {axis} axis is {names[log]}, but chart {first}'s is {names[other]}; "
                                     'charts that share it need one scale')

        # Each chart is laid out again as if the data of all were its own.
        self.join(drafts)
        ticks: dict[str, dict[int, Ticks]] = {'x': {}, 'y': {}}
        self.draw(drafts, ticks, self.axes)
        # Rounding differs where the plots do, and bubbles that fit one chart
        # may not fit another. So the domain is the union of what they draw,
        # and again of what their bubbles need in that.
        for n in range(MAX_PASSES + 1):
            for axis, own in ticks.items():
                self.unite(axis, own)
            if n == MAX_PASSES or not sized:
                break
            for i in sized:
                c = self.out[i]
                drafts[i].fitted = True
                drafts[i].c = replace(drafts[i].c, x_domain=c.x_domain, y_domain=c.y_domain, shared=c.shared)
                if self.kind == 'time':
                    drafts[i].fit_x = False  # each chart has made room for its own already
            self.draw(drafts, ticks, sized)
            if all(t.domain == getattr(self.out[i], f'{axis}_domain') for axis, own in ticks.items() for i, t in own.items()):
                break
        if self.y:
            signless = self.signless()
            for i in self.axes:
                self.set(i, shared=replace(self.out[i].shared or Shared(), signless=signless))

    def signless(self) -> bool:
        """Whether the charts on axes that draw series all draw diverging
        bars, or, aligned before, one without any draws an axis for them."""
        some = False
        for i in self.axes:
            c, series = self.given[i].c, self.given[i].series
            if series and series[0].kind != 'diverging':  # which are drawn alone
                return False
            some = some or bool(series) or c.shared is not None and c.shared.signless
        return some

    def join(self, drafts: dict[int, Draft]) -> None:
        """Make each of the charts on axes ask what all of them ask of the axes
        they share."""
        ds = list(drafts.values())
        time, ranged = self.kind == 'time', self.x and self.kind in ('time', 'linear')

        def within(whole: Optional[tuple], fixed: Optional[tuple], zero: bool = False) -> bool:
            """Whether the domains that callers fixed hold everything: that is
            their choice, and is not rounded."""
            return fixed is not None and whole == fixed and (not zero or whole[0] <= 0 <= whole[1])
        y_fixed = _union(d.c.y_domain for d in ds)
        y = _union([y_fixed, *((d.lo, d.hi) for d in ds if d.c.y_domain is None and d.lo is not None)])
        free = [d for d in ds if d.c.y_domain is None]
        zero, centered = any(d.zero for d in free), any(d.centered for d in free)
        fix_y = within(y, y_fixed, zero) and not centered

        key = _instant if time else lambda v: v
        x_fixed = _union((_x_domain(d.c) for d in ds if ranged), key)
        free = [d for d in ds if ranged and d.c.x_domain is None]
        x = _union([x_fixed, *((_shift(d.x.lo, -d.x.pad), _shift(d.x.hi, d.x.pad)) if time else (d.x.lo, d.x.hi)
                               for d in free if d.x.lo is not None)], key)
        fix_x = within(x, x_fixed)
        extent = XExtent(self.kind, *(x or (None, None)), pad=timedelta(0) if time else
                         max((d.x.pad for d in free if d.x.lo is not None), default=0.0), whole=any(d.x.whole for d in free))
        for i, d in drafts.items():
            d.c = replace(d.c, bubble=self.out[i].bubble)
            if self.y:
                d.c = replace(d.c, y_domain=y if fix_y else None)
                d.lo, d.hi, d.zero, d.centered, d.fit_y = *(y or (None, None)), zero, centered, not fix_y
            if ranged:
                d.c = replace(d.c, x_domain=x if fix_x else None)
                d.x, d.fit_x = extent, not fix_x

    def draw(self, drafts: dict[int, Draft], ticks: dict[str, dict[int, Ticks]], which: Iterable[int]) -> None:
        """Lay out the charts named and note the domains they draw, and their
        tick steps, in ticks."""
        for i in which:
            try:
                p = lay_out(drafts[i])
            except ValueError as e:
                raise _in_chart(i, e) from e
            if self.y:
                ticks['y'][i] = Ticks((p.y.y0, p.y.y1), getattr(p.y, 'step', 0.0), p.y.extended)
            if self.x and p.x is not None and p.x.kind != 'band':
                ticks['x'][i] = Ticks(p.x.domain, getattr(p.x, 'step', 0.0), getattr(p.x, 'extended', False))

    def unite(self, axis: str, own: dict[int, Ticks]) -> None:
        """Give the charts the union of the domains they draw. One that
        bubbles extended ends on no round number, so all take the widest
        step of those. Else charts of one width take the widest step with
        which one of them drew that domain: how many ticks fit goes by the
        plot, and they are about to get the narrowest plot of them."""
        if (domain := _union((t.domain for t in own.values()), _instant if axis == 'x' and self.kind == 'time' else
                             lambda v: v)) is None:
            return
        step = max((t.step for t in own.values() if t.extended), default=0.0)
        drawn: dict[float, float] = {}  # by width
        for i, t in own.items():
            if t.domain == domain:
                w = self.out[i].width
                drawn[w] = max(drawn.get(w, 0.0), t.step)
        for i in self.axes:
            if i in own:
                own[i] = replace(own[i], domain=domain)
            t = Ticks(domain, step or drawn.get(self.out[i].width, 0.0), bool(step))
            shared = replace(self.out[i].shared or Shared(), **{axis: t})
            self.set(i, shared=shared, **{f'{axis}_domain': domain})

    # ---- Radars and heatmaps -----------------------------------------------------------

    def of_kind(self, kind: str) -> list[int]:
        """The element charts whose marks are of one kind."""
        return [i for i, c in enumerate(self.out) if i not in self.axes and c.marks[0].kind == kind]

    def radars(self) -> None:
        """One scale for the rings of the radars."""
        which = self.of_kind('radar')
        ps = [self.given[i] for i in which]
        fixed = _union(p.c.y_domain for p in ps)
        free = [p for p in ps if p.c.y_domain is None and not p.empty]
        values = _union((0.0, v) for p in free for s in p.series for v in s.ys if v is not None)
        domain = _union([fixed, *((p.lo, p.hi) for p in free)])
        if fixed and (values is None or fixed[0] <= values[0] and values[1] <= fixed[1]):
            domain = fixed
        for i in which if domain else ():  # no data
            self.set(i, y_domain=domain)

    def heatmaps(self) -> None:
        """One list of rows and one set of thresholds for the heatmaps."""
        which, edges, first, values = self.of_kind('heatmap'), None, 0, []
        for i in which:
            p = self.given[i]
            if own := list(p.mark.thresholds):
                if edges is None:
                    edges, first = own, i
                elif own != edges:
                    raise ValueError(f"chart {i}: {_desc(0, p.mark)}: thresholds differ from chart {first}'s; charts that "
                                     'share y colour by one set')
            else:
                values += p.vals if p.c.y_domain is None else p.c.y_domain
        if edges is None:
            edges = render_heatmap.auto_steps(values)
        rows = merge_order([self.given[i].rows for i in which])
        for i in which:
            p, m = self.given[i], replace(self.out[i].marks[0], thresholds=list(edges))
            if p.rows != rows:
                # The whole grid, without a value where the chart has none:
                # the cells that a grid without them draws the same way.
                listed = self.out[i].categories or ()
                if (n := max(len(listed), len(p.cols)) * len(rows)) > MAX_CELLS:
                    raise ValueError(f'chart {i}: {_desc(0, m)}: with the rows and columns of the other charts, {len(rows)} '
                                     f'rows by {n // len(rows)} columns are {n} cells, more than {MAX_CELLS}')
                cols, nc = p.cols or list(listed), len(p.cols)
                at = {r: k for k, r in enumerate(p.rows)}
                m = replace(m, xs=cols * len(rows), rows=[r for r in rows for _ in cols],
                            ys=[p.vals[at[r] * nc + k] if r in at else None for r in rows for k in range(len(cols))])
            self.out[i].marks[0] = m

    # ---- The plots -----------------------------------------------------------------

    def line_up(self) -> None:
        """Give the charts whose plots are of one kind the widest margins any
        of them needs, and units one value per icon. Either may take room
        from a plot, and with it change the labels beside it, so it goes on
        until nothing grows. Round plots, which stand in the middle of the
        room they have, have more around them than they need: those get one
        box instead."""
        kinds = [_box_kind(c) for c in self.out]
        for n in range(MAX_PASSES + 1):
            plans, margins = [], {}
            for i, c in enumerate(self.out):
                try:
                    p = _planned(c)
                except ValueError as e:
                    raise _in_chart(i, e) from e
                plans.append(p)
                if not kinds[i].size and kinds.count(kinds[i]) > 1:
                    m = margins.get(kinds[i], Margins())
                    margins[kinds[i]] = _widest(m, p.c, p.frame if i in self.axes else p.box)
            if n == 0:
                self.line_up_round(kinds, plans)
            if n == MAX_PASSES:
                return
            pers = [p.per for p in plans if isinstance(p, render_units.UnitsPlan)] if self.y else []
            done = True
            for i, (c, p) in enumerate(zip(self.out, plans)):
                if (m := margins.get(kinds[i])) is not None and tuple(c.min_margins) != m:
                    self.set(i, min_margins=m)
                    done = False
                if isinstance(p, render_units.UnitsPlan) and len(pers) > 1 and p.asked != max(pers):
                    self.out[i].marks[:] = [replace(u, per=max(pers)) for u in c.marks if isinstance(u, Units)]
                    done = False
            if done:
                return

    def line_up_round(self, kinds: list[BoxKind], plans: list) -> None:
        """One box for the round plots of one kind in charts of one size."""
        for kind in dict.fromkeys(kinds):
            alike = [i for i, k in enumerate(kinds) if k == kind]
            if kind.size and len(alike) > 1:
                m = common_round([(plans[i].c, plans[i].round, plans[i].box) for i in alike])
                for i in alike:
                    self.set(i, min_margins=m)


def _x_domain(c: Chart) -> Optional[tuple]:
    """The x domain a chart fixes, as its axis would draw it: one value is
    widened."""
    d = c.x_domain
    if d is None or c.x_log or hasattr(d[0], 'tzinfo'):
        return d
    return x_linear(d).domain


class BoxKind(NamedTuple):
    """A kind of plot: align lines up those of one kind."""
    mark: str  # '' on axes, or with the rows and columns of one
    size: Optional[tuple] = None  # of a chart with a round plot, which has nothing to line up with in one of another size


def _box_kind(c: Chart) -> BoxKind:
    kind = getattr(next((m for m in c.marks if isinstance(m, ELEMENTS)), None), 'kind', '')
    if kind in ('pie', 'gauge', 'radar'):
        return BoxKind(kind, (c.width, c.height))
    return BoxKind(kind if kind == 'treemap' else '')


def _widest(m: Margins, c: Chart, box: Box) -> Margins:
    """The larger of each side of m and of the margins around box, the plot of
    c, these rounded up to the two decimals data-hp-plot is written with:
    every chart that is given them then has them exactly, whatever it needs
    itself."""
    left, top, right, bottom = box
    own = top, c.width - right, c.height - bottom, left
    return Margins(*(min(max(a, math.ceil(b * 100 - 1e-6) / 100), MAX_MARGIN) for a, b in zip(m, own)))


# ---- One order of several lists -------------------------------------------------------

def merge_order(lists: Sequence[Sequence[str]]) -> list[str]:
    """The distinct strings of lists in one order, in which every list keeps
    its own, so that months stay in order when each list lacks some of
    them. Where two lists contradict each other, the earlier one wins."""
    every = _insert_order(lists)
    at = {s: i for i, s in enumerate(every)}
    if all(at[a] <= at[b] for l in lists for a, b in zip(l, l[1:])):
        return every
    # before[s] holds the strings that come before s, by the lists read so
    # far and what follows from them.
    before: dict[str, set[str]] = {s: set() for s in every}
    for l in lists:
        for a, b in zip(l, l[1:]):
            if a == b or b in before[a] or a in before[b]:
                continue  # an earlier list has them so, or the other way round
            for s, first in before.items():
                if s == b or b in first:
                    first.add(a)
                    first |= before[a]
    # Each string in turn, after those that come before it.
    out: dict[str, None] = {}
    for s in every:
        stack = [s]
        while stack:
            first = min((b for b in before[stack[-1]] if b not in out), key=at.__getitem__, default=None)
            if first is None:
                out.setdefault(stack.pop())
            else:
                stack.append(first)
    return list(out)


def _insert_order(lists: Sequence[Sequence[str]]) -> list[str]:
    """The distinct strings of lists. The first list keeps its order; a
    string that is new in a later one goes straight after the one before it
    there, or, at the start of the list, before the next one known. A list
    may tell too late what comes first of two strings that the lists before
    it left open: merge_order puts that right."""
    after, prior = {None: None}, {None: None}  # a ring, from None
    for l in lists:
        last = prior[next((s for s in l if s in after), None)]  # for a list with nothing known: the end
        for s in l:
            if s not in after:
                after[s], prior[s] = after[last], last
                prior[after[s]] = after[last] = s
            last = s
    out, s = [], after[None]
    while s is not None:
        out.append(s)
        s = after[s]
    return out
