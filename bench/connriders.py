"""Estimated riders per connection, two ways, from public counts and a survey of other years.

usage: python3 bench/connriders.py KEYS COUNTS.jsonl SURVEY.csv FEED_DIR OUT.tsv

KEYS: rotr-opt hold -conn-keys (every kind of connection with how many there were); several
files separated by commas are added up.
COUNTS: weekday boardings and alightings per stop, route and direction (as bench/riders.py).
SURVEY: the Travel Behavior Inventory 2022 transit on-board survey, weekday records.
FEED_DIR: one timetable, for each route's direction letters.

OUT, one line per kind of connection (stop, from route, from direction, to route, to direction):

  riders_survey  The survey's weighted share of each route's riders who transfer next to each
                 other route, times the route's counted weekday boardings: riders a day from
                 route A to route B. They are placed on the places where A meets B in proportion
                 to A's alightings there times B's boardings there, and shared equally among the
                 day's connections of that kind, never more per connection than the average
                 alightings of one trip of A at the stop.
  riders_flat25  A's alightings at the stop, a flat 25% of them transferring, shared among the
                 departing routes and directions by their boardings there. Scale it for another rate.

ESTIMATES, not counts: other years' riders laid over this timetable, no time of day.
"""
import csv
import json
import os
import sys
from collections import defaultdict

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from riders import NAMED  # noqa: E402

# routes renumbered since the survey and the counts: old -> route id in the timetable
RENAMED = {"21": "922", "6": "925"}


def rid(name):
    """route id from a survey or counts name: '21 Uptown - Lake St', 'METRO Blue Line', 'Blue Line'"""
    name = name.strip()
    for k, v in NAMED.items():
        if name.endswith(k):
            return v
    r = name.split()[0] if name else ""
    return RENAMED.get(r, r)


def main(argv):
    keys, counts, survey, feed, out = argv
    letter = {}
    with open(feed + "/trips.txt", newline="") as f:
        for r in csv.DictReader(f):
            letter[r["route_id"], r["direction_id"]] = r["direction"][:1]
    on, off, tot, trips = defaultdict(float), defaultdict(float), defaultdict(float), defaultdict(float)
    for line in open(counts):
        r = json.loads(line)
        if r["Schedule"] != "Weekday" or r["Ons"] is None or not r["Dir"]:
            continue
        k = (NAMED.get(r["Route"], r["Route"]), r["Dir"][0], str(int(r["Site_id"])))
        on[k] += r["Ons"]
        off[k] += r["Offs"] or 0.0
        trips[k] += r["Trips"] or 0.0
        tot[rid(r["Route"])] += r["Ons"]
    has = {k[0] for k in on}
    # survey: riders of A who transfer next to B, as a share of A's riders
    T, S = defaultdict(float), defaultdict(float)
    with open(survey, encoding="latin-1", newline="") as f:
        for r in csv.DictReader(f):
            w = float(r["pe_adjusted_ulw"] or 0)
            a = rid(r["route"])
            S[a] += w
            if r["trip_next_route"]:
                T[a, rid(r["trip_next_route"])] += w
    N = {ab: t / S[ab[0]] * tot[ab[0]] for ab, t in T.items() if tot.get(ab[0])}
    # kinds of connection
    kn, kto = defaultdict(int), {}
    days, best = 0, defaultdict(int)
    for path in keys.split(","):
        with open(path) as f:
            days += int(f.readline().rstrip("\n").split("days=")[1])
            for line in f:
                s, a, da, b, db, to, n = line.rstrip("\n").split("\t")
                k = (s, a, da, b, db)
                kn[k] += int(n)
                best[k, to] += int(n)
                if best[k, to] > best[k, kto.get(k)]:
                    kto[k] = to
    w, wsum = {}, defaultdict(float)
    bshare = defaultdict(float)
    for k in kn:
        s, a, da, b, db = k
        al = off.get((a, letter.get((a, da)), s), 0.0) if a in has else 1.0
        bo = on.get((b, letter.get((b, db)), kto[k]), 0.0) if b in has else 1.0
        w[k] = al * bo
        wsum[a, b] += w[k]
        bshare[s, a, da] += on.get((b, letter.get((b, db)), kto[k]), 0.0)
    placed = flat = capped = 0.0
    with open(out, "w") as o:
        o.write("stop\tfrom_route\tfrom_direction\tto_route\tto_direction\triders_survey\triders_flat25\n")
        for k in sorted(kn):
            s, a, da, b, db = k
            per_day = kn[k] / days
            rs = N.get((a, b), 0.0) * w[k] / wsum[a, b] / per_day if wsum[a, b] > 0 else 0.0
            ka = (a, letter.get((a, da)), s)
            if a in has:  # no more riders can transfer than get off a trip here
                cap = off.get(ka, 0.0) / trips[ka] if trips.get(ka) else 0.0
                capped += max(0.0, rs - cap) * per_day
                rs = min(rs, cap)
            sh = bshare[s, a, da]
            rf = 0.25 * off.get((a, letter.get((a, da)), s), 0.0) * on.get((b, letter.get((b, db)), kto[k]), 0.0) / sh / per_day if sh > 0 else 0.0
            placed += rs * per_day
            flat += rf * per_day
            o.write("%s\t%.5f\t%.5f\n" % ("\t".join(k), rs, rf))
    allN, allS, allT = sum(N.values()), sum(S.values()), sum(T.values())
    conns = sum(kn.values()) / days
    print(f"survey: {allS:.0f} weighted weekday boardings, {allT:.0f} ({100 * allT / allS:.1f}%) transfer next to a named route")
    print(f"counts: {sum(tot.values()):.0f} weekday boardings; survey shares on counted boardings give {allN:.0f} transfers a day")
    print(f"placed on connections: {placed:.0f} a day ({100 * placed / allN:.1f}% of them), {placed / conns:.3f} riders per connection over {conns:.0f} connections a day; "
          f"{capped:.0f} a day dropped because they exceeded what gets off a trip at the stop (route pairs that meet at few places in this model)")
    print(f"flat 25%: {flat:.0f} transfers a day, {flat / conns:.3f} riders per connection; equal to the survey estimate in total at a flat rate of {25 * placed / flat:.1f}%")
    miss = sorted(((n, ab) for ab, n in N.items() if wsum.get(ab, 0) == 0), reverse=True)[:8]
    print("largest route pairs with survey transfers and no connection:", [(a, b, round(n)) for n, (a, b) in miss])


if __name__ == "__main__":
    main(sys.argv[1:])
