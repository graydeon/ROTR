"""Per-hub breakdown of a rotr-opt trips -by-hub file: one line per hub and test day, before and after.

usage: python3 bench/hubs.py FILE [MIN_PER_DAY] [--md]

Prints the distribution of the per-hub change in actual wait (minutes per connection reached), the
top and bottom twenty hubs, and how many hubs save 0.5 min or more with the gain holding: better on
at least two thirds of the test days and in every test week.
"""
import datetime
import sys
from collections import defaultdict

md = "--md" in sys.argv
args = [a for a in sys.argv[1:] if a != "--md"]
path = args[0]
floor = float(args[1]) if len(args) > 1 else 20  # connections with actual times a day
rows = defaultdict(list)
names = {}
with open(path) as f:
    head = f.readline().rstrip("\n").split("\t")
    for line in f:
        r = dict(zip(head, line.rstrip("\n").split("\t")))
        for k in head[4:]:
            r[k] = int(r[k])
        rows[r["hub"]].append(r)
        names[r["hub"]] = (r["name"], r["stops"])


def week(d):
    return datetime.date.fromisoformat(d).isocalendar()[1]


def agg(rs):
    s = defaultdict(int)
    for r in rs:
        for k in r:
            if isinstance(r[k], int):
                s[k] += r[k]
    return s


def per(s, i):
    return s[f"wait{i}"] / s[f"reached{i}"] / 60 if s[f"reached{i}"] else float("nan")


def miss(s, i):
    return 100 * s[f"missed{i}"] / s[f"missknown{i}"] if s[f"missknown{i}"] else float("nan")


ndays = max(len(v) for v in rows.values())
out = []
for h, rs in rows.items():
    s = agg(rs)
    if s["n"] / ndays < floor:
        continue
    d = per(s, 1) - per(s, 0)
    days = [per(r, 1) - per(r, 0) for r in rs if r["reached0"] and r["reached1"]]
    better = sum(x < 0 for x in days)
    weeks = defaultdict(list)
    for r in rs:
        weeks[week(r["date"])].append(r)
    wk = [per(agg(v), 1) - per(agg(v), 0) for v in weeks.values() if agg(v)["reached0"]]
    out.append(dict(hub=h, name=names[h][0], stops=names[h][1], perday=s["n"] / ndays, before=per(s, 0), after=per(s, 1), d=d,
                    m0=miss(s, 0), m1=miss(s, 1), st0=s["stranded0"], st1=s["stranded1"], better=better, ndays=len(days),
                    wkworst=max(wk) if wk else float("nan"), wkbest=min(wk) if wk else float("nan"), nwk=len(wk)))

out.sort(key=lambda r: r["d"])
tot = sum(r["perday"] for r in out)
print(f"{path}: {len(rows)} hubs, {len(out)} with {floor:g}+ connections with actual times a day ({tot:,.0f} a day); {ndays} test days")
ds = sorted(r["d"] for r in out)
q = lambda p: ds[min(len(ds) - 1, int(p * len(ds)))]
print("change per hub, min per connection reached: p5 %+.3f p25 %+.3f median %+.3f p75 %+.3f p95 %+.3f" % (q(.05), q(.25), q(.5), q(.75), q(.95)))
wavg = sum(r["d"] * r["perday"] for r in out) / tot
print("weighted by connections: %+.4f" % wavg)
for cut in (0.25, 0.5, 1.0):
    big = [r for r in out if r["d"] <= -cut]
    hold = [r for r in big if r["better"] >= 2 * r["ndays"] / 3 and r["wkworst"] < 0]
    print(f"hubs saving {cut} min or more: {len(big)} ({sum(r['perday'] for r in big):,.0f} conn/day); "
          f"holding on 2/3 of days and every week: {len(hold)} ({sum(r['perday'] for r in hold):,.0f} conn/day)")
lose = [r for r in out if r["d"] >= 0.25]
print(f"hubs losing 0.25 min or more: {len(lose)}")
if md:
    fmt = "| %s | %s | %d | %.0f | %.2f | %.2f | %+.3f | %.2f | %.2f | %d | %d | %d/%d | %+.3f | %+.3f |"
    hdr = "| Hub (first stop id) | Name | Stops | Conn./day | Before | After | Change | Missed before % | after % | Stranded before | after | Days better | Best week | Worst week |\n|" + "---|" * 14
else:
    fmt = "%-10s %-38s %3d %7.0f %7.2f %7.2f %+7.3f %6.2f %6.2f %5d %5d %3d/%-3d %+7.3f %+7.3f"
    hdr = "%-10s %-38s %3s %7s %7s %7s %7s %6s %6s %5s %5s %7s %7s %7s" % ("hub", "name", "stp", "conn/d", "before", "after", "change", "miss0", "miss1", "str0", "str1", "days", "wkbest", "wkworst")
for title, sel in (("TOP 20 (largest saving)", out[:20]), ("BOTTOM 20 (largest loss)", out[-20:][::-1])):
    print("\n" + title + "\n")
    print(hdr)
    for r in sel:
        name = r["name"] if md else r["name"][:38]
        print(fmt % (r["hub"][:10], name, int(r["stops"]), r["perday"], r["before"], r["after"], r["d"], r["m0"], r["m1"], r["st0"], r["st1"], r["better"], r["ndays"], r["wkbest"], r["wkworst"]))
