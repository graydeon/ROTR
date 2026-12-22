"""Holding in estimated rider-minutes a day, from rotr-opt hold run with -loads and -conn-riders.

usage: python3 bench/riderrow.py OUT.txt...

Per run and H. gained: wait saved minus wait added over every connection, times its estimated
riders (first estimate in the riders file: the survey's). on_board: minutes held times riders on
the bus. later: minutes held times riders who board later on the trip. net = gained - on_board -
later. net_w2 counts waiting double (gained and later are waiting, on_board is riding).
Sensitivity: loads at half, as estimated and double; riders per connection from the survey, and
from a flat 15%, 25% and 35% of alightings (second estimate is the 25% one). lo..hi are the
smallest and largest net over those twelve cases; the verdict is "pays" if every case is above
zero, "loses" if every case is below, "undecided" otherwise.

ESTIMATES: counts and a survey of other years laid over this timetable. Not measured.
"""
import re
import sys

print("run\tH\tveh_min\tgained\ton_board\tlater\tnet\tnet_w2\tlo\thi\tverdict\tlo_w2\thi_w2\tverdict_w2\tgained_flat25\tload_cover\tconn_cover")
for path in sys.argv[1:]:
    name = re.sub(r".*/(e8-)?(r-)?|\.txt$", "", path)
    cost, waits, H = None, {}, None
    for l in open(path):
        f = l.strip().split("\t")
        if f[0] == "RIDERCOST":
            cost = [float(x) for x in f[1:]]
        elif f[0] == "RIDERWAIT":
            waits[int(f[1])] = [float(x) for x in f[2:]]
        elif f[0] == "SUMMARY":
            H, vm = f[1].split()[1], f[17].split()[1]
            on, later, lc = cost
            g = {"survey": waits[1][0] - waits[1][1]}
            for r in (15, 25, 35):
                g[r] = (waits[2][0] - waits[2][1]) * r / 25
            nets, nets2 = [], []
            for k in (0.5, 1, 2):
                for v in g.values():
                    nets.append(v - k * (on + later))
                    nets2.append(2 * v - k * (on + 2 * later))
            verdict = lambda x: "pays" if min(x) > 0 else "loses" if max(x) < 0 else "undecided"
            gs = g["survey"]
            print(f"{name}\t{H}\t{vm}\t{gs:.0f}\t{on:.0f}\t{later:.0f}\t{gs - on - later:.0f}\t{2 * gs - on - 2 * later:.0f}\t{min(nets):.0f}\t{max(nets):.0f}\t{verdict(nets)}"
                  f"\t{min(nets2):.0f}\t{max(nets2):.0f}\t{verdict(nets2)}\t{g[25]:.0f}\t{100 * lc:.0f}%\t{100 * waits[1][4]:.0f}%")
