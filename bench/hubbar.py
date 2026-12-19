"""Both bars for a rotr-opt trips run, from its -by-hub-tune and -by-hub files.

usage: python3 bench/hubbar.py NAME TUNE_HUBS TEST_HUBS [MIN_PER_DAY]

City bar: 0.25 min less wait per connection on the test days, or 1 point fewer missed, keeping half
the tune-day gain, and no more stranded. Hub bar: hubs named on the tune days only (saving 0.5 min
or more, better on 2/3 of tune days and in every tune week), then on the test days still saving
0.5 min or more, better on 2/3 of days and in every week, carrying 5% or more of the hub
connections; the city average no worse and no hub losing 0.25 min or more. Averages are over
connections with actual times, riders reached; hubs under MIN_PER_DAY (20) such connections a
day are left out of the hub counts but kept in the city totals.
"""
import datetime
import sys
from collections import defaultdict


def read(path):
    rows = defaultdict(list)
    names = {}
    with open(path) as f:
        head = f.readline().rstrip("\n").split("\t")
        for line in f:
            r = dict(zip(head, line.rstrip("\n").split("\t")))
            for k in head[4:]:
                r[k] = int(r[k])
            rows[r["hub"]].append(r)
            names[r["hub"]] = r["name"]
    return rows, names


def agg(rs):
    s = defaultdict(int)
    for r in rs:
        for k, v in r.items():
            if isinstance(v, int):
                s[k] += v
    return s


def per(s, i):
    return s[f"wait{i}"] / s[f"reached{i}"] / 60 if s[f"reached{i}"] else 0.0


def hubs(rows, floor):
    ndays = max(len(v) for v in rows.values())
    out = {}
    for h, rs in rows.items():
        s = agg(rs)
        if s["n"] / ndays < floor:
            continue
        days = [per(r, 1) - per(r, 0) for r in rs if r["reached0"] and r["reached1"]]
        weeks = defaultdict(list)
        for r in rs:
            weeks[datetime.date.fromisoformat(r["date"]).isocalendar()[1]].append(r)
        wk = [per(agg(v), 1) - per(agg(v), 0) for v in weeks.values() if agg(v)["reached0"]]
        d = per(s, 1) - per(s, 0)
        holds = sum(x < 0 for x in days) >= 2 * len(days) / 3 and wk and max(wk) < 0
        out[h] = dict(d=d, perday=s["n"] / ndays, holds=holds)
    return out


def city(rows):
    s = agg([r for rs in rows.values() for r in rs])
    m = lambda i: 100 * s[f"missed{i}"] / s[f"missknown{i}"]
    return per(s, 1) - per(s, 0), per(s, 0), m(0), m(1), s["stranded0"], s["stranded1"], s["n"]


name, tp, sp = sys.argv[1:4]
floor = float(sys.argv[4]) if len(sys.argv) > 4 else 20
tr, names = read(tp)
sr, names2 = read(sp)
names.update(names2)
th, sh = hubs(tr, floor), hubs(sr, floor)
tc, sc = city(tr), city(sr)
nd = max(len(v) for v in sr.values())
total = sc[6] / nd
named = sorted((h for h, r in th.items() if r["d"] <= -0.5 and r["holds"]), key=lambda h: th[h]["d"])
kept = [h for h in named if h in sh and sh[h]["d"] <= -0.5 and sh[h]["holds"]]
share = lambda hs: 100 * sum(sh[h]["perday"] for h in hs if h in sh) / total
big = lambda cut: [h for h, r in sh.items() if r["d"] <= -cut and r["holds"]]
lose = [h for h, r in sh.items() if r["d"] >= 0.25]
city_pass = (sc[0] <= -0.25 or sc[3] <= sc[2] - 1) and sc[0] <= tc[0] / 2 and sc[5] <= sc[4]
hub_pass = share(kept) >= 5 and sc[0] <= 0 and not lose
print(f"{name}\tcity tune {tc[0]:+.4f}\ttest {sc[0]:+.4f} (from {sc[1]:.3f})\tmissed {sc[2]:.3f}->{sc[3]:.3f}\tstranded {sc[4]}->{sc[5]}"
      f"\ttest hubs >=0.5 holding {len(big(0.5))} ({share(big(0.5)):.1f}%)\t>=1 {len(big(1))} ({share(big(1)):.1f}%)\tlosing >=0.25 {len(lose)}"
      f"\tnamed on tune {len(named)}, kept on test {len(kept)} ({share(kept):.1f}%)\tcity bar {'PASS' if city_pass else 'no'}\thub bar {'PASS' if hub_pass else 'no'}")
for h in named:
    s = sh.get(h)
    print(f"  named {h}\t{names[h]}\ttune {th[h]['d']:+.3f}\ttest {s['d'] if s else float('nan'):+.3f}\t{'holds' if s and s['holds'] else 'does not hold'}\t{s['perday'] if s else 0:.0f}/day")
for h in sorted(lose, key=lambda h: -sh[h]["d"]):
    print(f"  losing {h}\t{names[h]}\ttest {sh[h]['d']:+.3f}\t{sh[h]['perday']:.0f}/day")
