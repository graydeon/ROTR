"""Results of rotr-opt trips in estimated riders, from its -by-kind files.

usage: python3 bench/riderbar.py RIDERS.tsv KINDS.gz... [--drop N] [--pairs] [--places] [--names FEED_DIR]

RIDERS: riders per connection (bench/connriders.py). Every connection with actual times counts by its
estimated riders. One row per run and estimate: minutes of transfer wait per rider reached (tune, test),
missed and stranded in riders, percent of rider transfer wait, rider-hours a day, test days and weeks
better, and the rider bar: on the test days 0.25 min less wait per rider or 1 point fewer missed, at
least half the tune-day gain kept (of the measure that passes), and no more riders stranded.
Rider-hours cover connections with actual times only; a rider stranded counts as 60 min there.
--drop N: leave out the N stop and route pairs that gain most rider wait on the test days.
--pairs, --places: the pairs and the hubs that gain and lose most on the test days (first estimate).

ESTIMATES: other years' riders laid over this timetable, never measured.
"""
import csv
import datetime
import gzip
import os
import sys
from collections import defaultdict

F = ("n", "reached0", "wait0", "missed0", "missknown0", "stranded0", "reached1", "wait1", "missed1", "missknown1", "stranded1")
STRANDED = 3600


def riders(path):
    with open(path) as f:
        names = f.readline().rstrip("\n").split("\t")[6:]
        return names, {tuple(x[:6]): [float(v) for v in x[6:]] for x in (l.rstrip("\n").split("\t") for l in f)}


def kinds(path):
    """yields set, date, place, (stop, from, dir, to, dir, period), the F values"""
    with gzip.open(path, "rt") as f:
        f.readline()
        for l in f:
            x = l.rstrip("\n").split("\t")
            yield x[0], x[1], x[2], tuple(x[3:9]), [int(v) for v in x[9:]]


def add(t, w, v):
    for i, x in enumerate(v):
        t[i] += w * x


class T(list):
    """totals in the order of F, in riders"""

    def __init__(self):
        super().__init__([0.0] * len(F))

    wait = lambda s, i: s[2 + 5 * i] / s[1 + 5 * i] / 60 if s[1 + 5 * i] else 0.0
    miss = lambda s, i: 100 * s[3 + 5 * i] / s[4 + 5 * i] if s[4 + 5 * i] else 0.0
    stranded = lambda s, i: s[5 + 5 * i]
    dwait = lambda s: s.wait(1) - s.wait(0)
    dmiss = lambda s: s.miss(1) - s.miss(0)
    saved = lambda s: (s[2] - s[7] + STRANDED * (s[5] - s[10])) / 3600  # rider-hours


def bar(tune, test):
    """the rider bar, and why not"""
    w = test.dwait() <= -0.25 and test.dwait() <= tune.dwait() / 2
    m = test.dmiss() <= -1 and test.dmiss() <= tune.dmiss() / 2
    if not (w or m):
        return "no"
    return "PASS" if test.stranded(1) <= test.stranded(0) + 1e-6 else "no (stranded)"


def score(rows, w, e, skip=()):
    tot = {"tune": T(), "test": T()}
    day = {"tune": defaultdict(T), "test": defaultdict(T)}
    for s, d, _, k, v in rows:
        r = w.get(k)
        if r and r[e] and k[:5] not in skip:
            add(tot[s], r[e], v)
            add(day[s][d], r[e], v)
    return tot, day


def groups(rows, w, e, key):
    tot, day = defaultdict(T), defaultdict(lambda: defaultdict(T))
    for s, d, place, k, v in rows:
        r = w.get(k)
        if s == "test" and r and r[e]:
            g = key(place, k)
            add(tot[g], r[e], v)
            add(day[g][d], r[e], v)
    return tot, day


def week(d):
    return datetime.date.fromisoformat(d).isocalendar()[1]


def better(day):
    """days better, days, weeks better, weeks"""
    wk = defaultdict(T)
    for d, t in day.items():
        add(wk[week(d)], 1, t)
    return sum(t.dwait() < 0 for t in day.values()), len(day), sum(t.dwait() < 0 for t in wk.values()), len(wk)


def names(feed):
    stop, route = {}, {}
    if feed:
        with open(feed + "/stops.txt", newline="", encoding="utf-8-sig") as f:
            stop = {r["stop_id"]: r["stop_name"] for r in csv.DictReader(f)}
        with open(feed + "/routes.txt", newline="", encoding="utf-8-sig") as f:
            route = {r["route_id"]: r["route_short_name"] or r["route_long_name"] for r in csv.DictReader(f)}
    return stop, route


def main(a):
    drop = int(a[a.index("--drop") + 1]) if "--drop" in a else 0
    feed = a[a.index("--names") + 1] if "--names" in a else None
    files = [x for i, x in enumerate(a) if not x.startswith("--") and a[i - 1] not in ("--drop", "--names")]
    est, w = riders(files[0])
    stop, route = names(feed)
    pair = lambda p, k: k[:5]
    print("run\testimate\ttune\ttest\tfrom\tmissed_before\tmissed_after\tstranded_before\tstranded_after\tpercent_wait\trider_hours_day\tdays\tweeks\tbar")
    for path in files[1:]:
        rows = list(kinds(path))
        run = os.path.basename(path).replace(".kinds.gz", "")
        for e, name in enumerate(est):
            skip = set()
            if drop:
                g, _ = groups(rows, w, e, pair)
                skip = set(sorted(g, key=lambda k: -g[k].saved())[:drop])
            tot, day = score(rows, w, e, skip)
            u, s = tot["tune"], tot["test"]
            n = len(day["test"])
            b = better(day["test"])
            print(f"{run}{f' without top {drop}' if drop else ''}\t{name}\t{u.dwait():+.3f}\t{s.dwait():+.3f}\t{s.wait(0):.2f}\t{s.miss(0):.2f}\t{s.miss(1):.2f}\t{s.stranded(0) / n:.1f}\t{s.stranded(1) / n:.1f}"
                  f"\t{100 * s.dwait() / s.wait(0):+.1f}%\t{s.saved() / n:+.1f}\t{b[0]}/{b[1]}\t{b[2]}/{b[3]}\t{bar(u, s)}")
        for flag, key, title in (("--pairs", pair, "stop and route pairs"), ("--places", lambda p, k: p, "hubs")):
            if flag not in a:
                continue
            g, days = groups(rows, w, 0, key)
            n = len({d for x in days.values() for d in x})
            order = sorted(g, key=lambda k: -g[k].saved())
            total = sum(t.saved() for t in g.values())
            print(f"# {run}, {est[0]}: {title} by rider-hours saved a day on the test days (all: {total / n:+.2f}; gaining {sum(t.saved() for t in g.values() if t.saved() > 0) / n:+.2f}, losing {sum(t.saved() for t in g.values() if t.saved() < 0) / n:+.2f})")
            for k in order[:10] + order[-10:]:
                t, b = g[k], better(days[k])
                label = stop.get(k, k) if flag == "--places" else f"{stop.get(k[0], k[0])} ({k[0]}): {route.get(k[1], k[1])}/{k[2]} to {route.get(k[3], k[3])}/{k[4]}"
                print(f"  {t.saved() / n:+.2f}\t{label}\triders {t[0] / n:.0f}/day\twait {t.wait(0):.2f} -> {t.wait(1):.2f}\tmissed {t.miss(0):.1f} -> {t.miss(1):.1f}\tdays {b[0]}/{b[1]}\tweeks {b[2]}/{b[3]}")


if __name__ == "__main__":
    main(sys.argv[1:])
