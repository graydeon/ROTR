"""Estimated riders per connection, two ways, from public counts and a survey of other years.

usage: python3 bench/connriders.py KEYS COUNTS.jsonl SURVEY.csv FEED_DIR OUT.tsv

KEYS: rotr-opt hold -conn-keys (every kind of connection with how many there were); several
files separated by commas are added up.
COUNTS: weekday boardings and alightings per stop, route and direction (as bench/riders.py).
SURVEY: the Travel Behavior Inventory 2022 transit on-board survey, weekday records.
FEED_DIR: one timetable, for each route's direction letters.

OUT, one line per kind of connection (stop, from route, from direction, to route, to direction)
and period of the feeder's scheduled arrival (0: before 9:00, 1: to 13:30, 2: to 16:00, 3: to 18:30,
4: after), riders per connection:

  riders_survey_day  The survey's weighted share of each route's riders who transfer next to each
                 other route, times the route's counted weekday boardings: riders a day from
                 route A to route B. They are placed on the places where A meets B in proportion
                 to A's alightings there times B's boardings there, and shared equally among the
                 day's connections of that kind, never more per connection than the average
                 alightings of one trip of A at the stop.
  riders_flat25_day  A's average alightings per trip at the stop, a flat 25% of them transferring,
                 shared among the departing routes and directions by their boardings there. Scale it
                 for another rate. A trip never sends on more than 25% of its alightings.
  riders_survey, riders_flat25  The same two with time of day: every kind keeps its riders a day, but
                 its connections in a period carry more or fewer, by the survey's share of
                 transferring riders who boarded in that period against the period's share of
                 connections; one set of shares for feeders on rail and rapid bus, one for local bus.

ESTIMATES, not counts: other years' riders laid over this timetable.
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


PERIODS = 5


def periods(t):
    """share of each period in a survey answer to "what time did you board" (one-hour bands)"""
    if t == "1:00 pm - 2:00 pm":
        return [0, .5, .5, 0, 0]
    if t.startswith("Before"):
        h = 5
    elif t.startswith("After"):
        h = 21
    else:
        h = int(t.split(":")[0]) % 12 + (12 if t.split()[1] == "pm" else 0)
        if t.startswith("6:31"):
            h = 19
    p = 0 if h < 9 else 1 if h < 13 else 2 if h < 16 else 3 if h < 18.5 else 4
    return [float(i == p) for i in range(PERIODS)]


def factors(share, used):
    """riders per connection in each period relative to the day's average: share of transferring
    riders over share of rider-weighted connections"""
    s, u = sum(share), sum(used)
    return [(a / s) / (b / u) if b else 0.0 for a, b in zip(share, used)]


def by_period(day, n, f):
    """riders per connection in each period; n connections a day in each, f relative riders. The
    total over the day stays day * sum(n)."""
    k = sum(a * b for a, b in zip(n, f))
    return [day * sum(n) * x / k for x in f] if k else [day] * len(n)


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
    share = {True: [0.0] * PERIODS, False: [0.0] * PERIODS}  # rail and rapid bus, or local bus
    rapid = set(NAMED.values())
    with open(survey, encoding="latin-1", newline="") as f:
        for r in csv.DictReader(f):
            w = float(r["pe_adjusted_ulw"] or 0)
            a = rid(r["route"])
            S[a] += w
            if r["trip_next_route"]:
                T[a, rid(r["trip_next_route"])] += w
                if r["time_on"]:
                    for i, x in enumerate(periods(r["time_on"])):
                        share[a in rapid][i] += x * w
    N = {ab: t / S[ab[0]] * tot[ab[0]] for ab, t in T.items() if tot.get(ab[0])}
    # kinds of connection
    kn, kto, kp = defaultdict(int), {}, defaultdict(lambda: [0] * PERIODS)
    days, best = 0, defaultdict(int)
    for path in keys.split(","):
        with open(path) as f:
            days += int(f.readline().rstrip("\n").split("days=")[1])
            for line in f:
                s, a, da, b, db, p, to, n = line.rstrip("\n").split("\t")
                k = (s, a, da, b, db)
                kn[k] += int(n)
                kp[k][int(p)] += int(n)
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
    rows = []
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
        rf = 0.25 * off.get(ka, 0.0) / trips[ka] * on.get((b, letter.get((b, db)), kto[k]), 0.0) / sh if sh > 0 and trips.get(ka) else 0.0
        placed += rs * per_day
        flat += rf * per_day
        rows.append((k, rs, rf))
    # time of day
    f = []
    for e in (1, 2):
        used = {True: [0.0] * PERIODS, False: [0.0] * PERIODS}
        for r in rows:
            for p in range(PERIODS):
                used[r[0][1] in rapid][p] += r[e] * kp[r[0]][p]
        f.append({c: factors(share[c], used[c]) for c in used if sum(used[c])})
    with open(out, "w") as o:
        o.write("stop\tfrom_route\tfrom_direction\tto_route\tto_direction\tperiod\triders_survey\triders_flat25\triders_survey_day\triders_flat25_day\n")
        for k, rs, rf in rows:
            c = k[1] in rapid
            s, t = (by_period(x, kp[k], g[c]) if x else [0.0] * PERIODS for x, g in zip((rs, rf), f))
            for p in range(PERIODS):
                if kp[k][p]:
                    o.write("%s\t%d\t%.5f\t%.5f\t%.5f\t%.5f\n" % ("\t".join(k), p, s[p], t[p], rs, rf))
    for c, name in ((True, "rail and rapid bus"), (False, "local bus")):
        print(f"{name}: transferring riders by period {[round(x / sum(share[c]), 3) for x in share[c]]}; riders per connection against the day's average, survey {[round(x, 2) for x in f[0][c]]}, flat {[round(x, 2) for x in f[1][c]]}")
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
