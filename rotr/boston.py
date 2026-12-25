"""Boston adapter: MBTA bus arrival and departure history to the rotr event log.

The history ("MBTA Bus Arrival Departure Times", one CSV per month) records only
timing stops, uses the agency's own trip ids, and stamps times on a placeholder
date of 1900-01-01 (1900-01-02 after midnight). Each trip is matched as a whole
to a trip of the timetable that was in force that day. Trips that cannot be
matched are written with an empty trip id and counted, never guessed.
"""
import collections
import csv
import os
import sys
import urllib.request

from .gtfs import Timetable

ARCHIVE = "https://cdn.mbta.com/archive/archived_feeds.txt"
TOLERANCE = 60  # seconds between a recorded scheduled time and the timetable's

FIELDS = ("city", "service_date", "route", "direction", "trip", "stop", "position",
          "sched_arrive", "sched_depart", "actual_arrive", "actual_depart",
          "vehicle", "quality", "timetable_version", "agency_trip")

REASONS = {
    "no_feed": "no timetable for the date",
    "no_route": "route not in the timetable",
    "no_direction": "direction not in the timetable",
    "no_match": f"no timetable trip within {TOLERANCE} s",
    "ambiguous": "two timetable trips fit equally",
    "taken": "timetable trip already matched",
}

Obs = collections.namedtuple("Obs", "order stop point sched actual route direction")


def clock(s):
    """'1900-01-02T00:15:00Z' -> 87300. The Z is wrong: these are Boston local times."""
    if len(s) < 19 or not s.startswith("1900-01-0"):
        return None
    return (int(s[8:10]) - 1) * 86400 + int(s[11:13]) * 3600 + int(s[14:16]) * 60 + int(s[17:19])


def read_history(paths, n):
    """{service date YYYYMMDD: {agency trip id: [Obs]}}. Rows without a trip id go under ''."""
    days = collections.defaultdict(lambda: collections.defaultdict(list))
    s = sys.intern
    for p in paths:
        with open(p, encoding="utf-8-sig", newline="") as f:
            rows = csv.reader(f)
            h = {c: i for i, c in enumerate(next(rows))}
            cols = [h[c] for c in ("service_date", "half_trip_id", "time_point_order", "stop_id", "point_type",
                                   "scheduled", "actual", "route_id", "direction_id")]
            for row in rows:
                n["rows"] += 1
                date, trip, order, stop, point, sched, actual, route, d = (row[i] for i in cols)
                sched = clock(sched)
                if sched is None:
                    n["bad_time"] += 1
                    continue
                days[date.replace("-", "")][trip].append(
                    Obs(int(order), s(stop), s(point), sched, clock(actual), s(route), s(d)))
    return days


def dedupe(rows, n):
    """One row per timing point. Two rows for one point with different actual times: keep neither time."""
    out = {}
    for r in rows:
        old = out.get(r.order)
        if old is None:
            out[r.order] = r
            continue
        n["duplicate_rows"] += 1
        if old.actual != r.actual:
            n["conflicting_rows"] += 1
            out[r.order] = old._replace(actual=None)
    return [out[k] for k in sorted(out)]


def score(trip, rows):
    """How many recorded timing points the timetable trip passes within TOLERANCE."""
    return sum(any(abs(t - r.sched) <= TOLERANCE for t in trip.times.get(r.stop, ())) for r in rows)


def best(pool, rows):
    """(trip, score) or (None, reason). Needs a single best trip that fits at least half the points."""
    ranked = sorted(((score(t, rows), t.id, t) for t in pool), key=lambda x: x[:2], reverse=True)
    if not ranked or ranked[0][0] * 2 < len(rows) or ranked[0][0] == 0:
        return None, "no_match"
    if len(ranked) > 1 and ranked[1][0] == ranked[0][0]:
        return None, "ambiguous"
    return ranked[0][2], ranked[0][0]


def match(trips, on_day, tt, rmap):
    """Match each agency trip to a timetable trip. Returns ({trip id: (agency id, rows)}, [(agency id, rows, reason)])."""
    groups = collections.defaultdict(list)
    failed = []
    for key, rows in trips.items():
        route = rmap(rows[0].route)
        if route is None:
            failed.append((key, rows, "no_route"))
            continue
        d = tt.directions.get((route, rows[0].direction))
        if d is None:
            failed.append((key, rows, "no_direction"))
            continue
        groups[route, d].append((key, rows))

    on = collections.defaultdict(list)
    blocks = collections.defaultdict(list)
    for t in on_day:
        for r in t.routes:
            on[r, t.direction].append(t)
        if t.block:
            blocks[t.block].append(t)

    claims = collections.defaultdict(list)
    for rd, members in groups.items():
        cands = on.get(rd, [])
        index = collections.defaultdict(set)
        for t in cands:
            for stop, times in t.times.items():
                for x in times:
                    index[stop, x].add(t)
        for key, rows in members:
            hits = index.get((rows[0].stop, rows[0].sched))
            trip, why = best(hits, rows) if hits else (None, "no_match")
            if trip is None:
                trip, why = best(cands, rows)
            if trip is None:
                failed.append((key, rows, why))
                continue
            # Some timetables split one run of a bus into two trips on the same block
            # (Boston: 78941965_1 on route 39 continues as 78941965_2 on route 21).
            # Rows the first trip does not visit may match the other part, never a trip on another block.
            mine = [r for r in rows if r.stop in trip.times]
            rest = [r for r in rows if r.stop not in trip.times]
            if rest and trip.block:
                part, s = best([t for t in blocks[trip.block] if t is not trip], rest)
                if part is not None:
                    claims[part.id].append((s, key, rest))
                    rows = mine
            claims[trip.id].append((why, key, rows))

    matched = {}
    for tid, cs in claims.items():
        cs.sort(key=lambda c: c[0], reverse=True)
        top = cs[0]
        if len(cs) > 1 and cs[1][0] == top[0]:
            failed.extend((k, r, "taken") for _, k, r in cs)
            continue
        matched[tid] = top[1:]
        failed.extend((k, r, "taken") for _, k, r in cs[1:])
    return matched, failed


def trip_lines(trip, rows):
    """Per timetable stop: (stop, seq, sched arr, sched dep, actual arr, actual dep, quality),
    and the recorded rows at stops the timetable trip does not visit (detours)."""
    stops = trip.stops
    obs = [None] * len(stops)
    off = []
    i = 0
    for r in rows:
        # a trip may visit a stop twice: the visit whose timetable time is nearest the one recorded
        j = min((k for k in range(i, len(stops)) if stops[k][1] == r.stop), default=None, key=lambda k: min(
            (abs(t - r.sched) for t in stops[k][2:] if t is not None), default=TOLERANCE))
        if j is None:
            off.append(r)
            continue
        obs[j], i = r, j + 1
    # delay at each measured stop; the history time is a departure, except at the last point
    delay = [None] * len(stops)
    for k, r in enumerate(obs):
        if r and r.actual is not None:
            sched = stops[k][2] if r.point == "Endpoint" else stops[k][3]
            delay[k] = r.actual - (sched if sched is not None else r.sched)
    time = [dep if dep is not None else arr for _, _, arr, dep in stops]  # None: the timetable gives the stop no time
    measured = [k for k, x in enumerate(delay) if x is not None and time[k] is not None]
    est = {}
    for a, b in zip(measured, measured[1:]):
        ta, tb = time[a], time[b]
        for k in range(a + 1, b):
            if time[k] is None or delay[k] is not None:
                continue
            f = (time[k] - ta) / (tb - ta) if tb != ta else 0
            est[k] = round(delay[a] + f * (delay[b] - delay[a]))
    out = []
    for k, (seq, stop, arr, dep) in enumerate(stops):
        if delay[k] is not None:
            r = obs[k]
            aa, ad = (r.actual, None) if r.point == "Endpoint" else (None, r.actual)
            q = "measured"
        elif k in est:
            aa = arr + est[k] if arr is not None else None
            ad = dep + est[k] if dep is not None else None
            q = "estimated"
        else:
            aa = ad = None
            q = "missing"
        out.append((stop, seq, arr, dep, aa, ad, q))
    return out, off


def backward(lines):
    """(lines whose actual time is earlier than the line before, how many of those lie between
    two recorded times that are themselves out of order, i.e. come from the history, not the estimates)."""
    acts = [(k, aa if aa is not None else ad, q) for k, (_, _, _, _, aa, ad, q) in enumerate(lines)]
    acts = [x for x in acts if x[1] is not None]
    rec = [x for x in acts if x[2] == "measured"]
    back = from_data = 0
    for (pk, pa, _), (k, a, _) in zip(acts, acts[1:]):
        if a < pa:
            back += 1
            before = max((r for r in rec if r[0] <= pk), default=None)
            after = min((r for r in rec if r[0] >= k), default=None)
            from_data += bool(before and after and after[1] < before[1])
    return back, from_data


def archive(cache, refresh=False):
    """Rows of MBTA's timetable archive, newest first: (start, end, version, url)."""
    path = fetch(ARCHIVE, cache, refresh)
    with open(path, encoding="utf-8-sig", newline="") as f:
        return [(r["feed_start_date"], r["feed_end_date"], r["feed_version"], r["archive_url"])
                for r in csv.DictReader(f)]


def fetch(url, cache, refresh=False):
    path = os.path.join(cache, os.path.basename(url))
    if refresh or not os.path.exists(path):
        os.makedirs(cache, exist_ok=True)
        print(f"fetching {url}", file=sys.stderr)
        part = f"{path}.{os.getpid()}.part"  # its own name: another run may be fetching the same file
        urllib.request.urlretrieve(url, part)
        os.replace(part, path)
    return path


def route_map(tt):
    """History route id -> timetable route id: '01' -> '1', 'SL1' -> '741' (by short name)."""
    short = {s: r for r, s in tt.routes.items()}

    def rmap(r):
        bare = r.lstrip("0") or r
        return bare if bare in tt.routes else short.get(r)
    return rmap


def feed_for(date, feeds):
    """The timetable in force on a date: the newest archive entry whose range covers it."""
    return next((f for f in feeds if f[0] <= date <= f[1]), None)


def run(paths, out, cache):
    """Write the event log for the history files to out. Returns the counts for the summary."""
    n = collections.Counter()
    days = read_history(paths, n)
    feeds = archive(cache)
    if any(feed_for(d, feeds) is None for d in days):
        feeds = archive(cache, refresh=True)
    plan = collections.defaultdict(list)
    for d in days:
        plan[feed_for(d, feeds)].append(d)
    history_routes = {o.route for trips in days.values() for rows in trips.values() for o in rows[:1]}

    out.write("\t".join(FIELDS) + "\n")
    tt = feed = None
    for date in sorted(days):
        trips = days[date]
        loose = trips.pop("", [])
        n["rows_no_trip"] += len(loose)
        trips = {k: dedupe(v, n) for k, v in trips.items()}
        n["trips"] += len(trips)
        iso = f"{date[:4]}-{date[4:6]}-{date[6:]}"
        f = feed_for(date, feeds)
        if f is None:
            matched, failed, version, rmap = {}, [(k, r, "no_feed") for k, r in trips.items()], "", lambda r: None
        else:
            if f != feed:
                feed = f
                tt = Timetable(fetch(f[3], cache), plan[f])
                rmap = route_map(tt)
                scope = {rmap(r) for r in history_routes} - {None}
            on_day = sorted(tt.on[date], key=lambda t: (t.routes[0], t.direction, t.stops[0][3] or 0))
            version = tt.version or f[2]
            matched, failed = match(trips, on_day, tt, rmap)

        lines = []
        flagged = list(failed)
        if f is not None:
            for t in on_day:
                if t.id in matched:
                    key, rows = matched[t.id]
                    n["observed"] += 1
                elif scope.intersection(t.routes):
                    key, rows = "", []
                    n["not_observed"] += 1
                else:
                    continue
                stops, off = trip_lines(t, rows)
                b, bd = backward(stops)
                n["backward"] += b
                n["backward_data"] += bd
                for stop, seq, sa, sd, aa, ad, q in stops:
                    lines.append((t.routes[0], t.direction, t.id, stop, seq, sa, sd, aa, ad, q, key))
                if off:
                    n["rows_off_trip"] += len(off)
                    flagged.append((key, off, "off_trip"))
        done = {k for k, _ in matched.values()}
        n["matched"] += len(done)
        why = {k: w for k, _, w in reversed(failed) if k not in done}
        n["unmatched"] += len(why)
        n.update("why_" + w for w in why.values())
        for key, rows, _ in flagged + [("", [r], "no_trip") for r in loose]:
            for r in rows:
                route = rmap(r.route) or r.route
                d = tt.directions.get((route, r.direction), r.direction) if f else r.direction
                t = (r.sched, None) if r.point == "Endpoint" else (None, r.sched)
                a = (r.actual, None) if r.point == "Endpoint" else (None, r.actual)
                q = "missing" if r.actual is None else "measured"
                lines.append((route, d, "", r.stop, r.order, *t, *a, q, key))
        for route, d, tid, stop, seq, sa, sd, aa, ad, q, key in lines:
            n["lines"] += 1
            n["q_" + q] += 1
            out.write("\t".join(("boston", iso, route, d, tid, stop, str(seq),
                                 *("" if x is None else str(x) for x in (sa, sd, aa, ad)),
                                 "", q, version, key)) + "\n")
        n["days"] += 1
        n["first"] = n["first"] or iso
        n["last"] = iso
    n["feeds"] = len([f for f in plan if f])
    return n


def summary(n):
    pct = lambda a, b: f"{100 * a / b:.1f}%" if b else "-"
    lines = [
        f"service days        {n['days']}  ({n['first']} to {n['last']}, {n['feeds']} timetables)",
        f"rows processed      {n['rows']}",
        f"  bad time          {n['bad_time']}",
        f"  no trip id        {n['rows_no_trip']}",
        f"  duplicates        {n['duplicate_rows']}  ({n['conflicting_rows']} with conflicting times, time dropped)",
        f"  off the timetable trip  {n['rows_off_trip']}  (detour stops, written unmatched)",
        f"trips recorded      {n['trips']}",
        f"  matched           {n['matched']}  ({pct(n['matched'], n['trips'])})",
        f"  unmatched         {n['unmatched']}",
    ]
    lines += [f"    {REASONS[k]:<34}{n['why_' + k]}" for k in REASONS if n["why_" + k]]
    lines += [
        f"timetable trips     {n['observed'] + n['not_observed']}  (on the recorded routes)",
        f"  observed          {n['observed']}",
        f"  no observation    {n['not_observed']}",
        f"lines written       {n['lines']}  (measured {n['q_measured']}, estimated {n['q_estimated']}, missing {n['q_missing']})",
        f"  earlier than the stop before  {n['backward']}  ({n['backward_data']} between recorded times that already go backward)",
    ]
    return "\n".join(lines)
