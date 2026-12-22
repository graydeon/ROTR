"""What a hold does to the same vehicle's next trip, from the timetable's vehicle blocks.

usage: python3 bench/nexttrip.py HOLDS VERSIONS FEED_DIR...

HOLDS: rotr-opt hold -holds file. VERSIONS: lines "service_date timetable_version" (from the event
log). FEED_DIR: unpacked timetables; the one whose feed_info feed_version matches is used per date.

A held trip ends late by the sum of its holds (the model carries a hold to the trip's end with no
recovery). Layover is the next trip's scheduled start in the same block minus this trip's actual
arrival at its last stop. Counted per day: held trips whose layover the hold leaves under 3
minutes, and held trips the hold makes end after the next trip should start. Each also split by
whether that was already so without the hold. The holding model itself ignores all of this.
"""
import csv
import datetime
import os
import sys
from collections import defaultdict


def secs(s):
    h, m, x = s.split(":")
    return int(h) * 3600 + int(m) * 60 + int(x)


def feed(d):
    """trip -> (block, service, first departure), service calendar"""
    trips = {}
    with open(os.path.join(d, "trips.txt"), newline="") as f:
        for r in csv.DictReader(f):
            if r.get("block_id"):
                trips[r["trip_id"]] = [r["block_id"], r["service_id"], None, 1 << 30]
    with open(os.path.join(d, "stop_times.txt"), newline="") as f:
        for r in csv.DictReader(f):
            t = trips.get(r["trip_id"])
            if t is not None and int(r["stop_sequence"]) < t[3]:
                t[3], t[2] = int(r["stop_sequence"]), secs(r["departure_time"])
    cal, exc = {}, defaultdict(dict)
    with open(os.path.join(d, "calendar.txt"), newline="") as f:
        for r in csv.DictReader(f):
            cal[r["service_id"]] = r
    p = os.path.join(d, "calendar_dates.txt")
    if os.path.exists(p):
        with open(p, newline="") as f:
            for r in csv.DictReader(f):
                exc[r["date"]][r["service_id"]] = r["exception_type"] == "1"
    return trips, cal, exc


def next_start(fd, date):
    """trip -> scheduled start of the next trip of its block on date"""
    trips, cal, exc = fd
    ymd = date.replace("-", "")
    wd = datetime.date.fromisoformat(date).strftime("%A").lower()
    on = {s for s, r in cal.items() if r[wd] == "1" and r["start_date"] <= ymd <= r["end_date"]}
    for s, v in exc.get(ymd, {}).items():
        (on.add if v else on.discard)(s)
    by = defaultdict(list)
    for t, (b, s, st, _) in trips.items():
        if s in on and st is not None:
            by[b].append((st, t))
    out = {}
    for v in by.values():
        v.sort()
        for (_, a), (st, _) in zip(v, v[1:]):
            out[a] = st
    return out


def main(argv):
    holds, versions, dirs = argv[0], argv[1], argv[2:]
    ver = dict(l.split() for l in open(versions))
    byver = {}
    for d in dirs:
        with open(os.path.join(d, "feed_info.txt"), newline="") as f:
            byver[next(csv.DictReader(f))["feed_version"]] = d
    late = defaultdict(lambda: [0, None, None])  # (date, trip) -> seconds held, last sched, last actual
    with open(holds) as f:
        for r in csv.DictReader(f, delimiter="\t"):
            x = late[r["date"], r["trip"]]
            x[0] += int(r["held_s"])
            x[1], x[2] = int(r["trip_last_sched_arrive"]), r["trip_last_actual_arrive"]
    feeds, nxt = {}, {}
    n = defaultdict(int)
    dates = sorted({d for d, _ in late})
    for (date, trip), (D, se, ae) in late.items():
        if date not in nxt:
            v = ver[date]
            if v not in feeds:
                feeds[v] = feed(byver[v])
            nxt[date] = next_start(feeds[v], date)
        n["held"] += 1
        st = nxt[date].get(trip)
        if st is None:
            n["last of its block, or no block"] += 1
            continue
        if ae == "":
            n["next trip, end not observed"] += 1
            continue
        before = st - int(ae)
        after = before - D
        n["next trip, end observed"] += 1
        if after < 180:
            n["under3"] += 1
            if before < 180:
                n["under3_already"] += 1
        if after < 0:
            n["late"] += 1
            if before < 0:
                n["late_already"] += 1
    k = len(dates)
    print(f"{holds}: {k} days")
    for key in ["held", "last of its block, or no block", "next trip, end not observed", "next trip, end observed"]:
        print(f"  held trips a day, {key}: {n[key] / k:.0f}")
    print(f"  hold leaves under 3 min before the vehicle's next trip: {n['under3'] / k:.0f} a day ({n['under3_already'] / k:.0f} were under 3 min without the hold, {(n['under3'] - n['under3_already']) / k:.0f} newly)")
    print(f"  held trip ends after the next trip should start: {n['late'] / k:.0f} a day ({n['late_already'] / k:.0f} already did without the hold, {(n['late'] - n['late_already']) / k:.0f} newly)")
    print(f"NEXT\t{n['held'] / k:.0f}\t{n['next trip, end observed'] / k:.0f}\t{n['under3'] / k:.0f}\t{(n['under3'] - n['under3_already']) / k:.0f}\t{n['late'] / k:.0f}\t{(n['late'] - n['late_already']) / k:.0f}")


if __name__ == "__main__":
    main(sys.argv[1:])
