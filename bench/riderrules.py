"""Holding rules chosen on ESTIMATED riders, from tune-day pair statistics that carry rider
columns (rotr-opt hold -pair-stats with -loads and -conn-riders).

usage: python3 bench/riderrules.py PAIRS H MIN_RATIO MIN_DAYS > RULES.tsv

A pair (stop, from route, to route, period) becomes a rule with maximum hold H seconds if, on the
tune days, holds it set fired on at least MIN_DAYS days and the estimated rider-minutes of wait
its own connections saved are at least MIN_RATIO times the estimated rider-minutes its holds
cost riders on the bus and boarding later. MIN_RATIO 1 means net above zero.
"""
import sys

path, H, ratio, mindays = sys.argv[1], int(sys.argv[2]), float(sys.argv[3]), int(sys.argv[4])
print("stop\tfrom_route\tto_route\tperiod\tmax_hold_s\ttune_days_fired\ttune_holds\ttune_hold_min\ttune_rider_min_saved\ttune_rider_min_delayed\tsaved_per_delayed")
rows = []
with open(path) as f:
    f.readline()
    for line in f:
        s, a, b, p, days, holds, sec, n, gain, rg, rc = line.rstrip("\n").split("\t")
        days, holds, sec, rg, rc = int(days), int(holds), int(sec), float(rg), float(rc)
        if sec > 0 and days >= mindays and rg > 0 and rg >= ratio * rc:
            rows.append((s, a, b, p, H, days, holds, sec / 60, rg / 60, rc / 60, rg / rc if rc else float("inf")))
rows.sort(key=lambda r: -(r[8] - r[9]))
for r in rows:
    print("%s\t%s\t%s\t%s\t%d\t%d\t%d\t%.1f\t%.1f\t%.1f\t%.2f" % r)
print(f"{len(rows)} rules", file=sys.stderr)
