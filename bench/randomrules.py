"""Control for holding rules: as many random pairs as RULES has, same maximum hold, drawn from the
tune-day pairs (rotr-opt hold -pair-stats) that fired on at least MIN_DAYS days and whose feeder
(stop, from route) has predictions extracted (is in UNION).

usage: python3 bench/randomrules.py RULES PAIRS UNION MIN_DAYS SEED > RANDOM.tsv
"""
import random
import sys

rules, pairs, union, mindays, seed = sys.argv[1], sys.argv[2], sys.argv[3], int(sys.argv[4]), int(sys.argv[5])
rows = [l.rstrip("\n").split("\t") for l in open(rules)][1:]
feeders = {tuple(l.split("\t")[:2]) for l in list(open(union))[1:]}
pool = []
for l in list(open(pairs))[1:]:
    f = l.rstrip("\n").split("\t")
    if int(f[4]) >= mindays and (f[0], f[1]) in feeders:
        pool.append(f[:4])
pool.sort()
pick = random.Random(seed).sample(pool, len(rows))
print("stop\tfrom_route\tto_route\tperiod\tmax_hold_s")
for p in pick:
    print("\t".join(p + [rows[0][4]]))
print(f"{len(pick)} random rules from {len(pool)} pairs", file=sys.stderr)
