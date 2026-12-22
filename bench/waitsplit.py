"""Where the minutes of a transfer go, from bench/waitsplit (one line per kind of connection).

usage: python3 bench/waitsplit.py KINDS.tsv [RIDERS.tsv] [--long] [--top N FEED_DIR]

Prints, per connection and per estimated rider (each estimate in RIDERS, bench/connriders.py):
  floor     walk and margin, arrival to ready
  headway   scheduled wait left when each kind alone is timed as well as one offset can
  timing    scheduled wait as it stands less that
  delay     actual wait less scheduled wait
for the connections with actual times, and floor, headway and timing for every scheduled one.
The wait other ROTR pages report starts when the rider is ready: headway + timing + delay.
Then the same by how often the two routes run, and the check on paper: with even headways A and B
the waits lie gcd(A, B) apart, so over whole cycles timing can win less than the gcd; over a few
trips it can win more, by missing the worst gaps.
--long: waits over the limit (listed apart) counted in full instead of left out as stranded.
--top N: the N kinds of pair with most rider wait, stop names from FEED_DIR.

NOT TIMETABLES: every kind has its own best offset. Rider numbers are ESTIMATES, never measured.
"""
import csv
import sys
from collections import defaultdict
from math import gcd

KEY = ("stop", "from_route", "from_direction", "to_route", "to_direction", "period")
FREQUENT = 15 * 60


def read(path):
    with open(path) as f:
        for r in csv.DictReader(f, delimiter="\t"):
            yield {k: v if k in KEY or k in ("tier", "to_stop") else int(v) for k, v in r.items()}


def riders(path):
    with open(path) as f:
        names = f.readline().rstrip("\n").split("\t")[6:8]
        return names, {tuple(x[:6]): [float(v) for v in x[6:8]] for x in (l.rstrip("\n").split("\t") for l in f)}


def parts(k, long=False):
    """(n, floor, headway, timing, delay, actual) in seconds, connections with actual times"""
    v = [k["n_act"], k["floor_act"], k["sched_best_act"], k["sched_act"] - k["sched_best_act"], k["actual"] - k["sched_act"], k["actual"]]
    if long:
        w = [k["n_long"], k["floor_long"], k["sched_best_long"], k["sched_long"] - k["sched_best_long"], k["actual_long"] - k["sched_long"], k["actual_long"]]
        v = [a + b for a, b in zip(v, w)]
    return v


def sched(k):
    """(n, floor, headway, timing), every scheduled connection"""
    return [k["n"], k["floor"], k["sched_best"], k["sched"] - k["sched_best"]]


def often(k):
    a, b = (0 < k[h] <= FREQUENT for h in ("head_from", "head_to"))
    return {(1, 1): "both every 15 min or better", (1, 0): "frequent onto infrequent", (0, 1): "infrequent onto frequent", (0, 0): "both infrequent"}[a, b]


def ratio(k):
    a, b = (round(k[h] / 60) for h in ("head_from", "head_to"))
    if not a or not b:
        return "one of them has no headway (a single trip)"
    if a == b:
        return "headways equal"
    return "one a multiple of the other" if a % b == 0 or b % a == 0 else "neither"


def table(title, rows, w, key, long, names):
    print(f"\n## {title}")
    units = [("per connection", lambda k: 1.0)]
    for i, n in enumerate(names):
        units.append((n, lambda k, i=i: w.get(tuple(k[c] for c in KEY), (0, 0))[i]))
    print("unit\tgroup\tshare%\tfloor\theadway\ttiming\tdelay\twait(headway+timing+delay)\tarrival to departure\tcheck\t| every scheduled: share%\tfloor\theadway\ttiming\tsched wait")
    for name, of in units:
        t, s = defaultdict(lambda: [0.0] * 6), defaultdict(lambda: [0.0] * 4)
        for k in rows:
            r = of(k)
            if r:
                g = key(k)
                for i, x in enumerate(parts(k, long)):
                    t[g][i] += r * x
                for i, x in enumerate(sched(k)):
                    s[g][i] += r * x
        nt, ns = sum(v[0] for v in t.values()), sum(v[0] for v in s.values())
        for g in sorted(s, key=lambda g: -s[g][0]):
            n, fl, he, ti, de, ac = t[g]
            m = lambda x: x / n / 60 if n else 0.0
            q = [x / s[g][0] / 60 for x in s[g][1:]]
            err = m(he) + m(ti) + m(de) - m(ac)
            print(f"{name}\t{g}\t{100 * n / nt:.1f}\t{m(fl):.2f}\t{m(he):.2f}\t{m(ti):.2f}\t{m(de):.2f}\t{m(ac):.2f}\t{m(fl) + m(ac):.2f}\t{'ok' if abs(err) < 1e-6 else err}"
                  f"\t| {100 * s[g][0] / ns:.1f}\t{q[0]:.2f}\t{q[1]:.2f}\t{q[2]:.2f}\t{q[1] + q[2]:.2f}")


def on_paper(k):
    """(wait as it stands, best over whole-minute offsets), s, from the two even gaps, the first
    feeder's wait and the number of feeders alone"""
    a, b, p, n = k["gap_from"], k["gap_to"], k["phase"], k["trips_from"]
    f = lambda x: sum((p + x - i * a) % b for i in range(n)) / n
    return f(0), min(f(60 * j) for j in range(-(-(-b // 120)), -(-b // 120) + 1))


def paper(rows, w):
    """kinds where both routes run at even gaps: the split against the two headways alone"""
    print("\n## Check on paper: both routes at even gaps, every feeder of the period a connection")
    even = [k for k in rows if k["even"] and k["n"] == k["trips_from"] * k["days"]]
    left = [k for k in rows if k["even"] and k["n"] != k["trips_from"] * k["days"]]
    r = lambda ks: 100 * sum(w.get(tuple(k[c] for c in KEY), (0,))[0] * k["n"] for k in ks) / max(1e-9, sum(w.get(tuple(k[c] for c in KEY), (0,))[0] * k["n"] for k in rows))
    print(f"even kinds {len(even)} ({sum(k['n'] for k in even)} connections, {r(even):.1f}% of riders); {len(left)} more left out: some feeder there has a wait over 60 min and is no connection")
    for whole in (1, 0):
        ks = [k for k in even if (k["trips_from"] % (k["gap_to"] // gcd(k["gap_from"], k["gap_to"])) == 0) == whole]
        if not ks:
            continue
        n = sum(k["n"] for k in ks)
        p = [on_paper(k) for k in ks]
        bad = [k for k, (s, b) in zip(ks, p) if abs(k["sched"] / k["n"] - s) > 1 or abs(k["sched_best"] / k["n"] - b) > 1]
        g = [gcd(k["gap_from"], k["gap_to"]) for k in ks]
        print(f"{'whole cycles' if whole else 'part cycles '}: {len(ks)} kinds; equal to paper {len(ks) - len(bad)}; timing measured {sum(k['sched'] - k['sched_best'] for k in ks) / n / 60:.3f} min, "
              f"on paper {sum((s - b) * k['n'] for k, (s, b) in zip(ks, p)) / n / 60:.3f}, by the gcd rule {sum((k['phase'] % x // 60) * 60 * k['n'] for k, x in zip(ks, g)) / n / 60:.3f}; largest timing beyond the gcd {max((k['sched'] - k['sched_best']) / k['n'] - x for k, x in zip(ks, g)) / 60:+.1f} min")
        for k in bad[:4]:
            print(f"  differs: {[k[c] for c in KEY]} gaps {k['gap_from'] / 60:g} and {k['gap_to'] / 60:g}, first wait {k['phase']} s, {k['trips_from']} feeders: measured {k['sched'] / k['n']:.0f} best {k['sched_best'] / k['n']:.0f}, paper {on_paper(k)}")


def main(a):
    long = "--long" in a
    files = [x for x in a if x.endswith(".tsv")]
    rows = list(read(files[0]))
    names, w = riders(files[1]) if len(files) > 1 else ([], {})
    for k in rows:  # the parts must add up in every kind
        n, fl, he, ti, de, ac = parts(k, True)
        assert he + ti + de == ac and k["sched_best"] <= k["sched"], k
    print(f"{len(rows)} kinds; the parts add up to the actual wait in every one")
    n = sum(k["n"] for k in rows)
    print(f"{n} scheduled connections, {sum(k['n_act'] for k in rows)} with actual times and reached, {sum(k['stranded'] for k in rows)} stranded, {sum(k['n_long'] for k in rows)} over the limit")
    for i, e in enumerate(names):
        g = lambda f: sum(w.get(tuple(k[c] for c in KEY), (0, 0))[i] * k[f] for k in rows)
        print(f"riders ({e}): {g('n'):.0f} on scheduled connections, {g('n_act'):.0f} with actual times and reached, {g('stranded'):.0f} stranded, {g('n_long'):.0f} over the limit")
    table("All", rows, w, lambda k: "all", long, names)
    table("How often the two routes run", rows, w, often, long, names)
    table("The two headways", rows, w, ratio, long, names)
    table("Tier", rows, w, lambda k: k["tier"], long, names)
    paper(rows, w)
    if "--top" in a:
        i = a.index("--top")
        top(rows, w, int(a[i + 1]), a[i + 2])


def top(rows, w, n, feed):
    def col(f, k, v):
        with open(f"{feed}/{f}", newline="", encoding="utf-8-sig") as h:
            return {r[k]: r[v] for r in csv.DictReader(h)}
    stop, route = col("stops.txt", "stop_id", "stop_name"), col("routes.txt", "route_id", "route_short_name")
    long = col("routes.txt", "route_id", "route_long_name")
    g = defaultdict(list)
    for k in rows:
        r = w.get(tuple(k[c] for c in KEY), (0, 0))[0]
        if r:
            g[tuple(k[c] for c in KEY[:5])].append((r, k))
    print(f"\n## {n} pairs with most estimated riders (survey), every scheduled connection")
    for key in sorted(g, key=lambda p: -sum(r * k["n"] for r, k in g[p]))[:n]:
        s, a, da, b, db = key
        nm = lambda x: route.get(x) or long.get(x, x)
        print(f"{stop.get(s, s)} ({s}): {nm(a)}/{da} to {nm(b)}/{db}")
        for r, k in sorted(g[key], key=lambda x: x[1]["period"]):
            m = k["n"] * 60
            print(f"   period {k['period']} riders {r * k['n']:.0f}\theadways {k['head_from'] / 60:.0f}, {k['head_to'] / 60:.0f}\tscheduled {k['sched'] / m:.2f}\tbest {k['sched_best'] / m:.2f} at {k['best'] // 60:+d} min\tfloor {k['floor'] / m:.2f}\tfrom stop {k['to_stop']}")


if __name__ == "__main__":
    main(sys.argv[1:])
