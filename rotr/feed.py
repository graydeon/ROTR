"""Live-feed adapter: an agency's archived GTFS-realtime feed to the rotr event log.

Source: the gtfsrt.io archive (Jarvus Innovations), one Parquet file per feed and
UTC day, and its copies of each agency's timetable (schedules.json). Only the data
is used; the archiver's code (AGPL-3.0) is not.

The feed holds predictions, not recorded arrivals. A stop's time is the last
prediction for it before it left the trip's list of upcoming stops, kept only if
that prediction was due by then (no later than LATE seconds after it was last seen).
A stop that leaves the list while still predicted well in the future, or is still
pending when the trip vanishes, was skipped or the trip was cut short: no time.

City-specific settings live in AGENCIES. The only special rule is New York subway
trip ids, which are a suffix of the timetable's (see nyct_key).

Needs pyarrow: pip install "rotr[subway]".
"""
import collections
import datetime
import json
import os
import statistics
import sys
import time
import urllib.request
import zipfile
import zoneinfo

from .boston import FIELDS
from .gtfs import Timetable, read

ROOT = "https://storage.googleapis.com/parquet.gtfsrt.io"
LATE = 60  # seconds a stop's last prediction may lie after it was last seen and still count as reached
QUALITY = "predicted"  # a time worked out from live predictions, not a recorded one
POSITIONED = "positioned"  # first vehicle position within NEAR m of the stop: its own label, never mixed with predicted
NEAR = 50  # metres
LATEST = 7  # days after which a day file the archive does not have is taken as never coming

# feed: (agency_id, system_id prefix) in the inventory; schedules: timetable URLs as the archive names them
AGENCIES = {
    "nyc-subway": dict(city="nyc", tz="America/New_York", feed=("mta", "subway-"), trip_key="nyct",
                       schedules=["http://web.mta.info/developers/data/nyct/subway/google_transit.zip"]),
    "nyc-bus": dict(city="nyc", tz="America/New_York", feed=("mta", "bus"), trip_key="exact",
                    schedules=[f"http://web.mta.info/developers/data/nyct/bus/google_transit_{b}.zip"
                               for b in ("bronx", "brooklyn", "manhattan", "queens", "staten_island")]
                    + ["http://web.mta.info/developers/data/busco/google_transit.zip"]),
    "minneapolis": dict(city="minneapolis", tz="America/Chicago", feed=("metro-transit-mpls", ""), trip_key="exact",
                        schedules=["https://svc.metrotransit.org/mtgtfs/gtfs.zip"]),
}
GTFS_FILES = ("agency", "calendar", "calendar_dates", "trips", "stop_times", "routes", "stops", "transfers",
              "feed_info", "directions")
COLS = ("feed_timestamp", "trip_id", "route_id", "direction_id", "start_date", "stop_sequence", "stop_id",
        "arrival_time", "departure_time", "vehicle_id", "schedule_relationship", "stop_schedule_relationship")
BATCH = 4_000_000  # rows read at a time
SKIPPED, NO_DATA, CANCELED = 1, 2, 3  # GTFS-realtime StopTimeUpdate / TripDescriptor ScheduleRelationship
Seen = collections.namedtuple("Seen", "route direction stops last vehicle canceled")


def written_since(path, day, days):
    """True if the file at path was written at least `days` days after the UTC date `day` (YYYY-MM-DD) began."""
    begins = datetime.datetime.fromisoformat(day).replace(tzinfo=datetime.timezone.utc).timestamp()
    return os.path.getmtime(path) >= begins + days * 86400


def get(url, path, refresh=False, day=None):
    """Download url to path once. Returns path, or None if the server has no such file.
    day (YYYY-MM-DD): the UTC date the file holds. That it is missing is remembered only when seen LATEST
    days on or later, since the archive may still publish it."""
    if os.path.exists(path) and not refresh:
        return path
    if os.path.exists(path + ".404") and not refresh and (day is None or written_since(path + ".404", day, LATEST)):
        return None
    os.makedirs(os.path.dirname(path), exist_ok=True)
    print(f"fetching {url}", file=sys.stderr)
    part = f"{path}.{os.getpid()}.part"  # its own name: another run may be fetching the same file
    for attempt in range(4):
        try:
            with urllib.request.urlopen(url, timeout=60) as r, open(part, "wb") as f:
                while chunk := r.read(1 << 20):
                    f.write(chunk)
                size = r.headers["Content-Length"]
                if size and f.tell() != int(size):
                    raise OSError(f"{url}: got {f.tell()} of {size} bytes")
            os.replace(part, path)
            return path
        except urllib.error.HTTPError as e:
            if e.code == 404:
                open(path + ".404", "w").close()  # remembered, so a cache can stand alone offline
                return None
            if attempt == 3:
                raise
        except OSError:  # timeouts and dropped connections
            if attempt == 3:
                raise
        time.sleep(5 * (attempt + 1))


def index(name, cache, need=None):
    """inventory.json or schedules.json, downloaded again when it does not reach the date `need`: the
    inventory by its own dates, the schedules (which may not change for weeks) by when they were fetched."""
    path = os.path.join(cache, name)
    get(f"{ROOT}/{name}", path)
    with open(path) as f:
        data = json.load(f)
    if need and (max(x["date_max"] for x in data) < need if name == "inventory.json"
                 else not written_since(path, need, 2)):  # timetable_version looks at the day after too
        get(f"{ROOT}/{name}", path, refresh=True)
        with open(path) as f:
            data = json.load(f)
    return data


def iso(d):
    return f"{d[:4]}-{d[4:6]}-{d[6:]}"


def origin(date, tz):
    """Unix time of a service day's zero: noon minus 12 hours, local time (the GTFS rule, right across DST)."""
    d = datetime.datetime(int(date[:4]), int(date[4:6]), int(date[6:]), 12, tzinfo=zoneinfo.ZoneInfo(tz))
    return int(d.timestamp()) - 43200


def utc_days(date, tz):
    """UTC dates whose files can hold the trips of a service day: from local midnight to 30 hours later."""
    o = origin(date, tz)
    first = datetime.datetime.fromtimestamp(o, datetime.timezone.utc).date()
    last = datetime.datetime.fromtimestamp(o + 30 * 3600, datetime.timezone.utc).date()
    return [(first + datetime.timedelta(k)).isoformat() for k in range((last - first).days + 1)]


def feeds(inv, cfg, feed_type):
    agency, system = cfg["feed"]
    return [x for x in inv if x["agency_id"] == agency and x["feed_type"] == feed_type
            and (x["system_id"] or "").startswith(system)]


def timetable_version(sched, url, date):
    """The archived timetable in force on a date: of the versions the archive had that day (UTC) whose
    feed_start_date (when given) has begun, the one that starts latest, then the latest retrieved.
    A version starting on the date itself also counts if fetched the next UTC day: the archive often
    gets it only after that day's service began (Minneapolis: starts Saturday, fetched Sunday 05:15 UTC).
    Returns the version dict or None."""
    s = next((x for x in sched if x["schedule_url"] == url), None)
    if s is None:
        return None
    d = datetime.date(int(date[:4]), int(date[4:6]), int(date[6:]))
    by = (d + datetime.timedelta(1)).isoformat()
    on = d.isoformat()
    ok = [v for v in s["versions"] if (v["feed_start_date"] or "") <= date and (
        v["date_retrieved"][:10] <= on or v["date_retrieved"][:10] == by and v["feed_start_date"] == date)]
    if not ok:
        return None
    return dict(max(ok, key=lambda v: (v["feed_start_date"] or "", v["date_retrieved"])), base64url=s["base64url"])


def gtfs_folder(versions, cache):
    """Write the archived timetable tables as one GTFS folder of text files and return its path.
    Several timetables (New York's bus boroughs) are joined: rows appended, repeated rows dropped."""
    import pyarrow.csv as pacsv
    import pyarrow.parquet as pq
    import pyarrow as pa
    key = "+".join(v["_feed_digest"].split(":")[1][:12] for v in versions)
    folder = os.path.join(cache, "gtfs", key)
    if os.path.exists(os.path.join(folder, "done")):
        return folder
    os.makedirs(folder, exist_ok=True)
    for name in GTFS_FILES:
        parts = []
        for v in versions:
            url = f"{ROOT}/schedules/base64url={v['base64url']}/_feed_digest={v['_feed_digest']}/{name}.parquet"
            p = get(url, os.path.join(cache, "schedules", v["_feed_digest"].replace(":", "-"), name + ".parquet"))
            if p:
                parts.append(pq.read_table(p))
        if not parts:
            continue
        t = pa.concat_tables(parts, promote_options="permissive")
        if len(parts) > 1:
            # drop repeated rows (shared stops, agency), first copies in their order: rotr-opt's results depend on row order
            cols = t.column_names
            t = t.append_column("row", pa.array(range(len(t)))).group_by(cols).aggregate([("row", "min")])
            t = t.sort_by("row_min").select(cols)
        t = t.cast(pa.schema([(c, pa.string()) for c in t.column_names]))
        pacsv.write_csv(t, os.path.join(folder, name + ".txt"),
                        pacsv.WriteOptions(quoting_style="needed"))
    with zipfile.ZipFile(folder + ".zip", "w", zipfile.ZIP_DEFLATED) as z:
        for f in sorted(os.listdir(folder)):
            z.write(os.path.join(folder, f), f)
    open(os.path.join(folder, "done"), "w").close()
    return folder


def nyct_key(trip_id):
    """New York subway: realtime '104950_A..S58R' is the tail of timetable 'AFA26GEN-1038-Weekday-00_104950_A..S58R'."""
    return trip_id.split("_", 1)[1] if trip_id.count("_") >= 2 else trip_id


def direction(obs, stop, trip_key):
    """Direction of a train that has no timetable trip, at one of its stops. The New York subway feed gives
    none, or 0 for both ways; there the stop id ends in N (0 in the timetable) or S (1)."""
    if trip_key == "nyct" and stop[-1:] in ("N", "S"):
        return "01"[stop[-1] == "S"]
    return obs.direction


def last_predictions(paths, date, n):
    """{realtime trip id: Seen} for trips the feed says start on `date` (YYYYMMDD).
    Seen.stops maps (stop_sequence, stop_id) to the stop's last row: (arrive, depart, last seen, stop relationship).
    Files are read in batches and reduced as they go, so a day of 150 million rows fits in memory."""
    import pyarrow as pa
    import pyarrow.compute as pc
    import pyarrow.parquet as pq
    trip_parts, stop_parts, snaps = [], [], set()
    for p in paths:
        f = pq.ParquetFile(p)
        cols = [c for c in COLS if c in f.schema_arrow.names]
        for b in f.iter_batches(batch_size=BATCH, columns=cols):
            t = pa.Table.from_batches([b])
            t = t.filter(pc.equal(t["start_date"], date))
            if not t.num_rows:
                continue
            for c in COLS:
                if c not in t.column_names:
                    t = t.append_column(c, pa.nulls(t.num_rows, f.schema_arrow.field(c).type
                                                    if c in f.schema_arrow.names else pa.int64()))
            n["rows"] += t.num_rows
            snaps.update(pc.unique(t["feed_timestamp"]).to_pylist())
            t = t.sort_by("feed_timestamp")
            trip_parts.append(t.group_by("trip_id", use_threads=False).aggregate(
                [(c, "last") for c in ("feed_timestamp", "route_id", "direction_id", "vehicle_id", "schedule_relationship")]))
            t = t.filter(pc.is_valid(t["stop_id"]))
            stop_parts.append(_last_stop(t))
    n["snapshots"] += len(snaps)
    if not trip_parts:
        return {}
    trips = pa.concat_tables(trip_parts, promote_options="permissive")
    trips = trips.sort_by("feed_timestamp_last").group_by("trip_id", use_threads=False).aggregate(
        [(c + "_last", "last") for c in ("feed_timestamp", "route_id", "direction_id", "vehicle_id", "schedule_relationship")])
    stops = pa.concat_tables(stop_parts, promote_options="permissive").rename_columns(
        ["trip_id", "stop_sequence", "stop_id", "feed_timestamp", "arrival_time", "departure_time", "stop_schedule_relationship"])
    stops = _last_stop(stops)
    out = {}
    for r in trips.to_pylist():
        d = r["direction_id_last_last"]
        out[r["trip_id"]] = Seen(r["route_id_last_last"] or "", "" if d is None else str(d), {},
                                 r["feed_timestamp_last_last"], r["vehicle_id_last_last"] or "",
                                 r["schedule_relationship_last_last"] == CANCELED)
    for r in stops.to_pylist():
        out[r["trip_id"]].stops[r["stop_sequence"], r["stop_id"]] = (
            r["arrival_time_last"], r["departure_time_last"], r["feed_timestamp_last"], r["stop_schedule_relationship_last"])
    return out


def _last_stop(t):
    """The last row of each (trip, stop_sequence, stop_id), rows in time order."""
    return t.sort_by("feed_timestamp").group_by(["trip_id", "stop_sequence", "stop_id"], use_threads=False).aggregate(
        [(c, "last") for c in ("feed_timestamp", "arrival_time", "departure_time", "stop_schedule_relationship")])


def first_near(paths, date, stops, n):
    """{(realtime trip id, stop id): Unix time of the first vehicle position within NEAR m of that stop},
    for trips the feed says start on `date`. Only the stop the vehicle itself reports is tried. Pings come
    every 20 to 40 s, so a bus passing a stop at speed is often never within NEAR: coverage is partial."""
    import math
    import pyarrow as pa
    import pyarrow.compute as pc
    import pyarrow.parquet as pq
    ids = pa.array(sorted(stops))
    lat = pa.array([stops[s][0] for s in ids.to_pylist()], pa.float64())
    lon = pa.array([stops[s][1] for s in ids.to_pylist()], pa.float64())
    cos = math.cos(math.radians(statistics.median(lat.to_pylist()) if len(lat) else 0))
    parts = []
    for p in paths:
        f = pq.ParquetFile(p)
        for b in f.iter_batches(batch_size=BATCH, columns=["trip_id", "start_date", "stop_id", "latitude",
                                                            "longitude", "timestamp", "feed_timestamp"]):
            t = pa.Table.from_batches([b])
            t = t.filter(pc.and_(pc.equal(t["start_date"], date), pc.is_valid(t["latitude"])))
            i = pc.index_in(pc.cast(t["stop_id"], pa.string()), value_set=ids)
            t = t.append_column("i", i).filter(pc.is_valid(i))
            if not t.num_rows:
                continue
            n["vp_rows"] += t.num_rows
            dy = pc.multiply(pc.subtract(pc.cast(t["latitude"], pa.float64()), pc.take(lat, t["i"])), 111195.0)
            dx = pc.multiply(pc.subtract(pc.cast(t["longitude"], pa.float64()), pc.take(lon, t["i"])), 111195.0 * cos)
            near = pc.less_equal(pc.add(pc.multiply(dx, dx), pc.multiply(dy, dy)), float(NEAR * NEAR))
            t = t.filter(near)
            ts = pc.coalesce(pc.cast(t["timestamp"], pa.int64()), pc.cast(t["feed_timestamp"], pa.int64()))
            t = pa.table({"trip_id": t["trip_id"], "stop_id": pc.cast(t["stop_id"], pa.string()), "ts": ts})
            parts.append(t.group_by(["trip_id", "stop_id"], use_threads=False).aggregate([("ts", "min")]))
    if not parts:
        return {}
    t = pa.concat_tables(parts).group_by(["trip_id", "stop_id"], use_threads=False).aggregate([("ts_min", "min")])
    return {(r["trip_id"], r["stop_id"]): r["ts_min_min"] for r in t.to_pylist()}


def reached(pred, n):
    """(arrive, depart) from a stop's last prediction, or None when it was never due.
    A stop whose last row says SKIPPED or NO_DATA (no prediction, only the schedule) was not observed."""
    a, d, seen, rel = pred
    if rel in (SKIPPED, NO_DATA):
        n["stop_skipped" if rel == SKIPPED else "stop_no_data"] += 1
        return None
    t = a if a is not None else d
    if t is None or t > seen + LATE:
        n["stop_not_due"] += 1
        return None
    n["stop_lead"] += 1
    return a if a is not None else d, d if d is not None else a


def run(agency, dates, out, cache, positions=False):
    """Write the event log for an agency's service dates (YYYYMMDD) to out. Returns the counts for the summary.
    positions: also fill visits with no predicted time from vehicle positions, labelled 'positioned'."""
    cfg = AGENCIES[agency]
    n = collections.Counter()
    inv = index("inventory.json", cache, need=iso(max(dates)))
    sched = index("schedules.json", cache, need=iso(max(dates)))
    tu = feeds(inv, cfg, "trip_updates")
    vp = feeds(inv, cfg, "vehicle_positions") if positions else []
    if positions and not vp:
        sys.exit(f"rotr feed: no vehicle_positions for {agency} in the archive")
    if not tu:
        sys.exit(f"rotr feed: no trip_updates for {agency} in the archive")
    delays, versions_used = collections.defaultdict(list), set()
    out.write("\t".join(FIELDS) + "\n")
    for date in sorted(dates):
        o = origin(date, cfg["tz"])
        versions = [timetable_version(sched, u, date) for u in cfg["schedules"]]
        if not all(versions):
            n["no_timetable_days"] += 1
            print(f"rotr feed: no archived timetable for {date}", file=sys.stderr)
            continue
        folder = gtfs_folder(versions, cache)
        tt = Timetable(folder, [date], route_types=None)
        version = tt.version or "+".join(v["_feed_digest"][3:15] for v in versions)
        versions_used.add(version)
        paths = []
        for f in tu:
            for day in utc_days(date, cfg["tz"]):
                p = get(f"{ROOT}/trip_updates/date={day}/base64url={f['base64url']}/data.parquet",
                        os.path.join(cache, "rt", "trip_updates", day, f["base64url"] + ".parquet"), day=day)
                if p:
                    paths.append(p)
                else:
                    n["files_missing"] += 1
        rt = last_predictions(paths, date, n)
        near = {}
        if vp:
            vpaths = [p for f in vp for day in utc_days(date, cfg["tz"]) if (p := get(
                f"{ROOT}/vehicle_positions/date={day}/base64url={f['base64url']}/data.parquet",
                os.path.join(cache, "rt", "vehicle_positions", day, f["base64url"] + ".parquet"), day=day))]
            near = first_near(vpaths, date, {s: (float(la), float(lo)) for s, la, lo in read(
                folder, "stops.txt", "stop_id", "stop_lat", "stop_lon") if la and lo}, n)
        on = tt.on[date]
        by_key = {nyct_key(t.id) if cfg["trip_key"] == "nyct" else t.id: t for t in on}
        n["trips"] += len(rt)
        matched, unmatched = {}, []
        for rid, obs in rt.items():
            k = nyct_key(rid) if cfg["trip_key"] == "nyct" else rid
            t = by_key.get(k)
            if t is None and cfg["trip_key"] == "nyct":
                # the realtime id may leave off the path: '074200_E..N' for '074200_E..N72R'
                cands = [x for kk, x in by_key.items() if kk.startswith(k)]
                t = cands[0] if len(cands) == 1 else None
            if t is None or t.id in matched:
                n["why_" + ("taken" if t else "unknown")] += 1
                unmatched.append((rid, obs))
                continue
            matched[t.id] = (rid, obs)
        n["matched"] += len(matched)

        lines = []
        for t in sorted(on, key=lambda x: (x.routes[0], x.direction, x.stops[0][3] or 0, x.id)):
            rid, obs = matched.get(t.id, ("", None))
            n["observed" if obs else "not_observed"] += 1
            if obs and obs.canceled:
                n["canceled"] += 1
            stops = obs.stops if obs and not obs.canceled else {}
            by_stop = collections.defaultdict(list)
            for (seq, stop), pred in stops.items():
                by_stop[stop].append((seq, pred))
            for seq, stop, sa, sd in t.stops:
                pred = stops.get((seq, stop))
                if pred is None and len(by_stop.get(stop, ())) == 1:
                    pred = by_stop[stop][0][1]  # feed gives no stop_sequence, or a different one
                got = reached(pred, n) if pred else None
                if got and seq == t.stops[0][0] and got[1] - o == sd:
                    # the first stop's time is the timetable's to the second: the feed shows the scheduled
                    # departure until the vehicle leaves, so this is the schedule, not an observation
                    n["first_is_schedule"] += 1
                    got = None
                if got:
                    aa, ad = got[0] - o, got[1] - o
                    if sa is not None:
                        delays[date].append(aa - sa)
                    lines.append((t.routes[0], t.direction, t.id, stop, seq, sa, sd, aa, ad, obs.vehicle, QUALITY, rid))
                elif (pt := near.get((rid, stop))) is not None and seq != t.stops[0][0] and len(by_stop.get(stop, ())) <= 1 \
                        and sum(x[1] == stop for x in t.stops) == 1:
                    # no predicted time, but the vehicle was seen within NEAR m of the stop (not the first stop,
                    # where it waits before leaving; not a stop the trip visits twice)
                    n["positioned"] += 1
                    lines.append((t.routes[0], t.direction, t.id, stop, seq, sa, sd, pt - o, pt - o, obs.vehicle, POSITIONED, rid))
                else:
                    lines.append((t.routes[0], t.direction, t.id, stop, seq, sa, sd, None, None, "", "missing", rid))
        for rid, obs in unmatched:
            for (seq, stop), pred in sorted(obs.stops.items(), key=lambda x: x[1][0] or x[1][1] or 0):
                got = None if obs.canceled else reached(pred, n)
                if got:
                    lines.append((obs.route, direction(obs, stop, cfg["trip_key"]), "", stop, "" if seq is None else seq,
                                  None, None, got[0] - o, got[1] - o, obs.vehicle, QUALITY, rid))
        for route, d, tid, stop, seq, sa, sd, aa, ad, veh, q, key in lines:
            n["lines"] += 1
            n["q_" + q] += 1
            n["unmatched_lines"] += not tid
            out.write("\t".join((cfg["city"], iso(date), route, d, tid, stop, str(seq),
                                 *("" if x is None else str(x) for x in (sa, sd, aa, ad)),
                                 veh, q, version, key)) + "\n")
        n["days"] += 1
        n["first"] = n["first"] or iso(date)
        n["last"] = iso(date)
    n["versions"] = len(versions_used)
    med = {d: statistics.median(v) for d, v in delays.items() if v}
    if med:
        n["delay_all"] = statistics.median(x for v in delays.values() for x in v)
        n["delay_lo"], n["delay_hi"] = min(med.values()), max(med.values())
    return n


def summary(n):
    pct = lambda a, b: f"{100 * a / b:.1f}%" if b else "-"
    lines = [
        f"service days        {n['days']}  ({n['first']} to {n['last']}, {n['versions']} timetables)",
        f"feed rows read      {n['rows']}  ({n['snapshots']} snapshots; {n['files_missing']} day files missing)",
        f"realtime trips      {n['trips']}",
        f"  matched           {n['matched']}  ({pct(n['matched'], n['trips'])})",
        f"  not in the timetable          {n['why_unknown']}",
        f"  timetable trip already taken  {n['why_taken']}",
        f"timetable trips     {n['observed'] + n['not_observed']}",
        f"  observed          {n['observed']}",
        f"  no observation    {n['not_observed']}",
        f"  canceled in the feed          {n['canceled']}",
        f"stops in the feed   {n['stop_lead'] + n['stop_not_due'] + n['stop_skipped'] + n['stop_no_data']}",
        f"  reached           {n['stop_lead']}",
        f"  never due         {n['stop_not_due']}  (last prediction more than {LATE} s after it left the feed)",
        f"  marked skipped    {n['stop_skipped']}",
        f"  marked no data    {n['stop_no_data']}  (the feed had only the schedule)",
        f"  first stop equal to the timetable  {n['first_is_schedule']}  (written missing: the feed repeats the schedule there)",
        f"lines written       {n['lines']}  ({QUALITY} {n['q_' + QUALITY]}, {POSITIONED} {n['q_' + POSITIONED]}, "
        f"missing {n['q_missing']}; {n['unmatched_lines']} without a trip)",
    ]
    if n["no_timetable_days"]:
        lines.append(f"days skipped        {n['no_timetable_days']}  (no archived timetable)")
    if "delay_all" in n:
        lines.append(f"  median arrival minus schedule  {n['delay_all']:+.0f} s  "
                     f"(daily medians {n['delay_lo']:+.0f} to {n['delay_hi']:+.0f} s)")
    return "\n".join(lines)
