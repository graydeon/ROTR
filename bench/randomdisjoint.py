"""Control for holding rules: random pairs the learner did NOT pick, with about the same hold time.

usage: python3 bench/randomdisjoint.py RULES PAIRS MIN_DAYS SEED [SCALE] > RANDOM.tsv

Pool: tune-day pairs (rotr-opt hold -pair-stats, the file of the rules' H) that set holds on at
least MIN_DAYS days and are not in RULES. Pairs are drawn at random until the vehicle-seconds of
hold they caused on the tune days reach SCALE (default 1) times what the RULES pairs caused there.
Same maximum hold as RULES.
"""
import random
import sys

rules, pairs, mindays, seed = sys.argv[1], sys.argv[2], int(sys.argv[3]), int(sys.argv[4])
scale = float(sys.argv[5]) if len(sys.argv) > 5 else 1.0
rows = [l.rstrip("\n").split("\t") for l in open(rules)][1:]
chosen = {tuple(r[:4]) for r in rows}
pool, target = [], 0
for l in list(open(pairs))[1:]:
    f = l.rstrip("\n").split("\t")
    if tuple(f[:4]) in chosen:
        target += int(f[6])
    elif int(f[4]) >= mindays and int(f[6]) > 0:
        pool.append((f[:4], int(f[6])))
pool.sort()
random.Random(seed).shuffle(pool)
print("stop\tfrom_route\tto_route\tperiod\tmax_hold_s")
got = n = 0
for p, s in pool:
    if got >= target * scale:
        break
    print("\t".join(p + [rows[0][4]]))
    got, n = got + s, n + 1
print(f"{n} random rules from a pool of {len(pool)} (none of the {len(chosen)} learned); tune hold s {got} against {target}", file=sys.stderr)
