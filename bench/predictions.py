"""Feeder predictions as the live feed stood, for a holding rule that knows only predictions.

usage: python3 bench/predictions.py AGENCY RULES DATES OUT.tsv.gz LOG.tsv.gz... [--cache DIR]

For each service date (comma-separated, YYYY-MM-DD), each visit in the event log by a rule's
feeder (its stop and from route) gets every distinct prediction of its arrival that the archived
trip_updates snapshots held from 15 minutes before to 5 minutes after it arrived. One line each:

    date route direction stop sched_arrive feed_time predicted_arrive

times in seconds of the service day (noon minus 12 h), lines of a visit in feed-time order.
Reads the archive cache written by `rotr feed`; fetches nothing.
"""
import csv
import gzip
import os
import sys
from collections import defaultdict

from rotr.feed import AGENCIES, COLS, BATCH, origin, utc_days, index, feeds


def main(argv):
    cache = "data/feed/cache"
    if "--cache" in argv:
        i = argv.index("--cache")
        cache = argv[i + 1]
        del argv[i:i + 2]
    agency, rules, dates, out, logs = argv[0], argv[1], argv[2].split(","), argv[3], argv[4:]
    import pyarrow as pa
    import pyarrow.compute as pc
    import pyarrow.parquet as pq
    cfg = AGENCIES[agency]
    want = set()
    with open(rules) as f:
        for i, r in enumerate(csv.reader(f, delimiter="\t")):
            if i:
                want.add((r[0], r[1]))  # stop, from route
    # visits: date -> (agency trip, stop) -> (route, dir, sched arrive, actual arrive)
    visits = defaultdict(dict)
    days = set(dates)
    for path in logs:
        with gzip.open(path, "rt") as f:
            head = f.readline().rstrip("\n").split("\t")
            ix = {k: i for i, k in enumerate(head)}
            for line in f:
                x = line.rstrip("\n").split("\t")
                if x[ix["service_date"]] not in days or (x[ix["stop"]], x[ix["route"]]) not in want:
                    continue
                sa = x[ix["sched_arrive"]]
                aa = x[ix["actual_arrive"]] or x[ix["actual_depart"]]
                if not sa or not aa:
                    continue
                visits[x[ix["service_date"]]][x[ix["agency_trip"]], x[ix["stop"]]] = (
                    x[ix["route"]], x[ix["direction"]], int(sa), int(aa))
    inv = index("inventory.json", cache)
    tu = feeds(inv, cfg, "trip_updates")
    n = 0
    with gzip.open(out, "wt") as w:
        w.write("date\troute\tdirection\tstop\tsched_arrive\tfeed_time\tpredicted_arrive\n")
        for date in sorted(dates):
            v = visits.get(date, {})
            if not v:
                continue
            ymd = date.replace("-", "")
            o = origin(ymd, cfg["tz"])
            trips = pa.array(sorted({t for t, _ in v}))
            stops = pa.array(sorted({s for _, s in v}))
            rows = defaultdict(dict)  # (trip, stop) -> feed time -> predicted arrival
            for fd in tu:
                for day in utc_days(ymd, cfg["tz"]):
                    p = os.path.join(cache, "rt", "trip_updates", day, fd["base64url"] + ".parquet")
                    if not os.path.exists(p):
                        continue
                    f = pq.ParquetFile(p)
                    for b in f.iter_batches(batch_size=BATCH, columns=["feed_timestamp", "trip_id", "start_date", "stop_id", "arrival_time", "departure_time"]):
                        t = pa.Table.from_batches([b])
                        t = t.filter(pc.and_(pc.equal(t["start_date"], ymd), pc.is_in(t["trip_id"], value_set=trips)))
                        t = t.filter(pc.is_in(pc.cast(t["stop_id"], pa.string()), value_set=stops))
                        for r in t.to_pylist():
                            k = (r["trip_id"], str(r["stop_id"]))
                            vis = v.get(k)
                            a = r["arrival_time"] if r["arrival_time"] is not None else r["departure_time"]
                            if vis is None or a is None:
                                continue
                            ts = r["feed_timestamp"] - o
                            if vis[3] - 900 <= ts <= vis[3] + 300:
                                rows[k][ts] = a - o
            for k, byts in rows.items():
                route, d, sa, _ = v[k]
                last = None
                for ts in sorted(byts):
                    if byts[ts] != last:
                        w.write(f"{date}\t{route}\t{d}\t{k[1]}\t{sa}\t{ts}\t{byts[ts]}\n")
                        last = byts[ts]
                        n += 1
            print(f"{date}: {len(v)} visits, {len(rows)} with predictions", file=sys.stderr)
    print(f"{n} lines", file=sys.stderr)


if __name__ == "__main__":
    main(sys.argv[1:])
