"""Estimated riders on board every bus trip, from average weekday boardings and alightings per
stop, route and direction (Metropolitan Council, "Transit Stops Boardings and Alightings").

usage: python3 bench/riders.py COUNTS.jsonl VERSIONS OUT.tsv.gz FEED_DIR... [--show TRIP]

COUNTS: the layer's weekday records, one JSON object per line (Route, Dir, Site_id, Ons, Offs).
VERSIONS: lines "service_date timetable_version"; each feed is read for the first date it is in
force. OUT: one line per bus trip and stop:

    trip position stop board alight load_after board_later

An ESTIMATE, not a count. Each stop's average weekday boardings and alightings on a route and
direction are shared equally among the timetable's trips of that route and direction that serve
the stop, whatever the time of day. Along each trip alightings are scaled so that the trip ends
empty, and the load is never negative. load_after is riders on board leaving the stop;
board_later is riders boarding at later stops of the trip. Trips of routes with no counts get no
lines. A trip id in several feeds keeps the lines of the last feed read.
"""
import csv
import datetime
import gzip
import json
import os
import sys
from collections import defaultdict

NAMED = {"Blue Line": "901", "Green Line": "902", "Red Line": "903", "Orange Line": "904", "Gold Line": "905",
         "A Line": "921", "B Line": "922", "C Line": "923", "D Line": "924", "E Line": "925"}


def counts(path):
    """(route, direction letter, stop) -> [ons, offs]"""
    out = {}
    for line in open(path):
        r = json.loads(line)
        if r["Schedule"] != "Weekday" or r["Ons"] is None or not r["Dir"]:
            continue
        k = (NAMED.get(r["Route"], r["Route"]), r["Dir"][0], str(int(r["Site_id"])))
        out[k] = [r["Ons"], r["Offs"] or 0.0]
    return out


def running(d, date):
    ymd = date.replace("-", "")
    wd = datetime.date.fromisoformat(date).strftime("%A").lower()
    on = set()
    with open(os.path.join(d, "calendar.txt"), newline="") as f:
        for r in csv.DictReader(f):
            if r[wd] == "1" and r["start_date"] <= ymd <= r["end_date"]:
                on.add(r["service_id"])
    p = os.path.join(d, "calendar_dates.txt")
    if os.path.exists(p):
        with open(p, newline="") as f:
            for r in csv.DictReader(f):
                if r["date"] == ymd:
                    (on.add if r["exception_type"] == "1" else on.discard)(r["service_id"])
    return on


def profile(stops, per):
    """stops: [(stop, board, alight)] raw per-trip values in order -> [(stop, b, a, load, later)]"""
    b = [x[1] for x in stops]
    a = [x[2] for x in stops]
    b[-1], a[0] = 0.0, 0.0
    tb, ta = sum(b), sum(a)
    k = tb / ta if ta > 0 else 0.0
    out, load = [], 0.0
    for i, (s, _, _) in enumerate(stops):
        off = min(load, a[i] * k)
        if i == len(stops) - 1:
            off = load
        load = load - off + b[i]
        out.append([s, b[i], off, load, 0.0])
    later = 0.0
    for row in reversed(out):
        row[4] = later
        later += row[1]
    return out


def main(argv):
    show = None
    if "--show" in argv:
        i = argv.index("--show")
        show = argv[i + 1]
        del argv[i:i + 2]
    cnt = counts(argv[0])
    first = {}
    for l in open(argv[1]):
        d, v = l.split()
        first[v] = min(d, first.get(v, d))
    lines = {}
    for d in argv[3:]:
        with open(os.path.join(d, "feed_info.txt"), newline="") as f:
            v = next(csv.DictReader(f))["feed_version"]
        if v not in first:
            continue
        bus = set()
        with open(os.path.join(d, "routes.txt"), newline="") as f:
            for r in csv.DictReader(f):
                if r["route_type"] == "3":
                    bus.add(r["route_id"])
        on = running(d, first[v])
        trips = {}
        with open(os.path.join(d, "trips.txt"), newline="") as f:
            for r in csv.DictReader(f):
                if r["service_id"] in on:
                    trips[r["trip_id"]] = (r["route_id"], r["direction"][:1])
        st = defaultdict(list)
        with open(os.path.join(d, "stop_times.txt"), newline="") as f:
            for r in csv.DictReader(f):
                if r["trip_id"] in trips:
                    st[r["trip_id"]].append((int(r["stop_sequence"]), r["stop_id"]))
        serve = defaultdict(int)  # (route, dir, stop) -> trips a day
        for t, ss in st.items():
            for s in {s for _, s in ss}:
                serve[trips[t] + (s,)] += 1
        tot = est = ntrip = nest = 0
        for t, ss in st.items():
            route, dr = trips[t]
            if route not in bus:
                continue
            ss.sort()
            ntrip += 1
            raw, any_ = [], False
            for _, s in ss:
                c = cnt.get((route, dr, s))
                n = serve[route, dr, s]
                if c:
                    any_ = True
                    raw.append((s, c[0] / n, c[1] / n))
                else:
                    raw.append((s, 0.0, 0.0))
            if not any_:
                continue
            nest += 1
            lines[t] = [(pos + 1,) + tuple(row) for pos, row in enumerate(profile(raw, None))]
            est += sum(r[2] for r in lines[t])
        allb = sum(c[0] for k, c in cnt.items() if k[0] in bus)
        used = sum(c[0] for k, c in cnt.items() if k[0] in bus and serve.get(k))
        print(f"{v} ({first[v]}): {ntrip} bus trips, {nest} with an estimate; boardings laid on trips {est:.0f} a day; "
              f"counted on these bus routes {allb:.0f}, at stops the timetable still serves {used:.0f}", file=sys.stderr)
    with gzip.open(argv[2], "wt") as w:
        w.write("trip\tposition\tstop\tboard\talight\tload_after\tboard_later\n")
        for t in sorted(lines):
            for pos, s, b, a, load, later in lines[t]:
                w.write(f"{t}\t{pos}\t{s}\t{b:.3f}\t{a:.3f}\t{load:.3f}\t{later:.3f}\n")
    if show:
        print("trip %s\npos\tstop\tboard\talight\tload\tboard_later" % show)
        for pos, s, b, a, load, later in lines[show]:
            print(f"{pos}\t{s}\t{b:.2f}\t{a:.2f}\t{load:.2f}\t{later:.2f}")


if __name__ == "__main__":
    main(sys.argv[1:])
