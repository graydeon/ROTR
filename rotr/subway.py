"""Boston subway adapter: MBTA LAMP subway performance files to the rotr event log.

LAMP publishes one Parquet file per service day, one row per trip and stop, with
the arrival as a Unix time (stop_timestamp) and the time stopped (dwell_time_seconds).
Rows whose trip id is a timetable trip running that day are written against it.
Trips the realtime feed made up itself (ids starting ADDED-) are written with an
empty trip id: LAMP attaches scheduled times to them, but those times are not a
real match (one Orange Line timetable trip was given to nine ADDED trips spread
over a morning), so they are not used. Non-revenue trips are dropped.

Needs pyarrow: pip install "rotr[subway]".
"""
import collections
import datetime
import statistics
import zoneinfo

from . import boston
from .gtfs import Timetable, read

TZ = zoneinfo.ZoneInfo("America/New_York")
COLS = ("service_date", "trip_id", "route_id", "direction_id", "stop_id", "stop_sequence", "stop_timestamp",
        "move_timestamp", "dwell_time_seconds", "vehicle_id", "scheduled_arrival_time")

SAME = 120  # seconds: one vehicle at one station twice within this is one visit recorded twice

REASONS = {
    "added": "made up by the realtime feed (ADDED-)",
    "not_on_day": "timetable trip not running that day",
    "unknown": "not in the timetable",
    "wrong_route": "route or direction differs from the timetable",
}

Obs = collections.namedtuple("Obs", "seq stop station arr dep vehicle sched route direction")


def origin(date):
    """Unix time of a service day's zero: noon minus 12 hours, local time (the GTFS rule, right across DST)."""
    d = datetime.datetime(int(date[:4]), int(date[4:6]), int(date[6:]), 12, tzinfo=TZ)
    return int(d.timestamp()) - 43200


def read_days(paths, n):
    """{service date YYYYMMDD: {realtime trip id: [LAMP rows]}}, non-revenue trips dropped."""
    import pyarrow.parquet as pq
    days = collections.defaultdict(lambda: collections.defaultdict(list))
    for p in paths:
        for r in pq.read_table(p, columns=list(COLS)).to_pylist():
            n["rows"] += 1
            if r["trip_id"].startswith("NONREV-"):
                n["nonrev_rows"] += 1
                continue
            days[str(r["service_date"])][r["trip_id"]].append(r)
    return days


def observe(rows, o, parent, n):
    """One trip's LAMP rows as [Obs] in stop order, times in seconds from the service day's zero o."""
    rows.sort(key=lambda r: r["stop_sequence"])
    out = []
    for k, r in enumerate(rows):
        ts, dwell = r["stop_timestamp"], r["dwell_time_seconds"]
        nxt = rows[k + 1]["move_timestamp"] if k + 1 < len(rows) else None
        arr = ts - o if ts is not None else None
        # leaving this stop: arrival + dwell, else when the train set off for the next stop
        dep = arr + dwell if arr is not None and dwell is not None else (nxt - o if nxt is not None else None)
        n["no_arrival"] += arr is None
        out.append(Obs(r["stop_sequence"], r["stop_id"], parent.get(r["stop_id"]) or r["stop_id"], arr, dep,
                       r["vehicle_id"] or "", r["scheduled_arrival_time"], r["route_id"], str(int(r["direction_id"]))))
    return out


def place(trip, rows, parent):
    """Rows matched to the trip's stops by station, in order. Returns ({stop index: Obs}, [rows that do not fit])."""
    stations = [parent.get(s) or s for _, s, _, _ in trip.stops]
    got, off, i = {}, [], 0
    for r in rows:
        j = next((k for k in range(i, len(stations)) if stations[k] == r.station), None)
        if j is None:
            off.append(r)
            continue
        got[j], i = r, j + 1
    return got, off


def run(paths, out, cache):
    """Write the event log for the LAMP files to out. Returns the counts for the summary."""
    n = collections.Counter()
    days = read_days(paths, n)
    feeds = boston.archive(cache)
    if any(boston.feed_for(d, feeds) is None for d in days):
        feeds = boston.archive(cache, refresh=True)
    plan = collections.defaultdict(list)
    for d in days:
        plan[boston.feed_for(d, feeds)].append(d)
    parent = {}
    for f in plan:
        if f:
            parent.update(read(boston.fetch(f[3], cache), "stops.txt", "stop_id", "parent_station"))
    tt = feed = None
    delays = collections.defaultdict(list)

    out.write("\t".join(boston.FIELDS) + "\n")
    for date in sorted(days):
        o = origin(date)
        trips = {tid: observe(rows, o, parent, n) for tid, rows in days.pop(date).items()}
        iso = f"{date[:4]}-{date[4:6]}-{date[6:]}"
        f = boston.feed_for(date, feeds)
        if f is None:
            n["why_no_feed"] += len(trips)
            on, version = {}, ""
        else:
            if f != feed:
                feed = f
                tt = Timetable(boston.fetch(f[3], cache), plan[f], route_types=("0", "1"))
            on = {t.id: t for t in tt.on[date]}
            version = tt.version or f[2]
        n["trips"] += len(trips)

        lines, flagged, matched = [], [], {}
        for tid, rows in trips.items():
            t = on.get(tid)
            if t is None:
                why = "added" if tid.startswith("ADDED-") else "not_on_day" if tt and tid in tt.trips else "unknown"
            elif rows[0].route not in t.routes or rows[0].direction != t.direction:
                why = "wrong_route"
            else:
                matched[tid] = rows
                continue
            n["why_" + why] += 1
            flagged.append((tid, rows))
        n["matched"] += len(matched)
        n["rows_matched"] += sum(map(len, matched.values()))

        trains = collections.defaultdict(list)  # (vehicle, station) -> arrivals written under a timetable trip
        for tid in sorted(on, key=lambda k: (on[k].routes[0], on[k].direction, on[k].stops[0][3] or 0, k)):
            t = on[tid]
            got, off = place(t, matched.get(tid, []), parent)
            n["observed" if tid in matched else "not_observed"] += 1
            for k, (seq, stop, sa, sd) in enumerate(t.stops):
                r = got.get(k)
                if r and r.sched is not None:
                    n["sched_same" if r.sched == sa else "sched_differs"] += 1
                if r and (r.arr is not None or r.dep is not None):
                    trains[r.vehicle, r.station].append(r.arr)
                    if r.arr is not None and sa is not None:
                        delays[date].append(r.arr - sa)
                    lines.append((t.routes[0], t.direction, tid, stop, seq, sa, sd, r.arr, r.dep, r.vehicle, "measured", tid))
                else:
                    lines.append((t.routes[0], t.direction, tid, stop, seq, sa, sd, None, None, r.vehicle if r else "", "missing", tid if r else ""))
            if off:
                n["rows_off_trip"] += len(off)
                flagged.append((tid, off))

        for key, rows in flagged:
            for r in rows:
                if r.arr is not None and any(a is not None and abs(a - r.arr) <= SAME for a in trains[r.vehicle, r.station]):
                    n["duplicate"] += 1  # the same train at the same station, already written under its timetable trip
                    continue
                q = "missing" if r.arr is None and r.dep is None else "measured"
                lines.append((r.route, r.direction, "", r.stop, r.seq, None, None, r.arr, r.dep, r.vehicle, q, key))

        for route, d, tid, stop, seq, sa, sd, aa, ad, vehicle, q, key in lines:
            n["lines"] += 1
            n["q_" + q] += 1
            n["unmatched_lines"] += not tid
            out.write("\t".join(("boston", iso, route, d, tid, stop, str(seq),
                                 *("" if x is None else str(x) for x in (sa, sd, aa, ad)),
                                 vehicle, q, version, key)) + "\n")
        n["days"] += 1
        n["first"] = n["first"] or iso
        n["last"] = iso
    n["feeds"] = len([f for f in plan if f])
    med = {d: statistics.median(v) for d, v in delays.items() if v}
    if med:
        n["delay_all"] = statistics.median(x for v in delays.values() for x in v)
        n["delay_lo"], n["delay_hi"] = min(med.values()), max(med.values())
    return n


def summary(n):
    pct = lambda a, b: f"{100 * a / b:.1f}%" if b else "-"
    lines = [
        f"service days        {n['days']}  ({n['first']} to {n['last']}, {n['feeds']} timetables)",
        f"rows processed      {n['rows']}",
        f"  non-revenue       {n['nonrev_rows']}  (dropped)",
        f"  no arrival time   {n['no_arrival']}",
        f"  off the timetable trip  {n['rows_off_trip']}  (written unmatched)",
        f"trips recorded      {n['trips']}",
        f"  matched           {n['matched']}  ({pct(n['matched'], n['trips'])}; {pct(n['rows_matched'], n['rows'] - n['nonrev_rows'])} of revenue rows)",
        f"  unmatched         {n['trips'] - n['matched']}",
    ]
    lines += [f"    {REASONS[k]:<46}{n['why_' + k]}" for k in REASONS if n["why_" + k]]
    lines += [
        f"  rows repeating a matched train  {n['duplicate']}  (same vehicle and station within {SAME} s; dropped)",
        f"timetable trips     {n['observed'] + n['not_observed']}",
        f"  observed          {n['observed']}",
        f"  no observation    {n['not_observed']}",
        f"lines written       {n['lines']}  (measured {n['q_measured']}, missing {n['q_missing']}; {n['unmatched_lines']} without a trip)",
        f"  LAMP's scheduled time equals the timetable's  {n['sched_same']} of {n['sched_same'] + n['sched_differs']}",
    ]
    if "delay_all" in n:
        lines.append(f"  median arrival minus schedule  {n['delay_all']:+.0f} s  (daily medians {n['delay_lo']:+.0f} to {n['delay_hi']:+.0f} s)")
    return "\n".join(lines)
