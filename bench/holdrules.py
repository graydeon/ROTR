"""Holding rules from tune-day pair statistics (rotr-opt hold -pair-stats).

usage: python3 bench/holdrules.py PAIRS H MIN_RATIO MIN_DAYS > RULES.tsv

A pair (stop, from route, to route, period) becomes a rule with maximum hold H seconds if, on the
tune days, holds it set fired on at least MIN_DAYS days and its own riders gained at least
MIN_RATIO connection-minutes per vehicle-minute of hold it caused. Evidence columns follow.
"""
import sys

path, H, ratio, mindays = sys.argv[1], int(sys.argv[2]), float(sys.argv[3]), int(sys.argv[4])
print("stop\tfrom_route\tto_route\tperiod\tmax_hold_s\ttune_days_fired\ttune_holds\ttune_hold_min\ttune_connections\ttune_gain_min\tgain_per_hold_min")
rows = []
with open(path) as f:
    f.readline()
    for line in f:
        s, a, b, p, days, holds, sec, n, gain = line.rstrip("\n").split("\t")
        days, holds, sec, n, gain = int(days), int(holds), int(sec), int(n), int(gain)
        if sec > 0 and days >= mindays and gain / sec >= ratio:
            rows.append((s, a, b, p, H, days, holds, sec / 60, n, gain / 60, gain / sec))
rows.sort(key=lambda r: -r[10])
for r in rows:
    print("%s\t%s\t%s\t%s\t%d\t%d\t%d\t%.1f\t%d\t%.1f\t%.2f" % r)
print(f"{len(rows)} rules", file=sys.stderr)
