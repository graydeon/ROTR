"""One table row per rotr-opt hold SUMMARY line: wait change, missed, stranded, vehicle-minutes
of hold a day, and connection-minutes gained per vehicle-minute held, over the whole scope.

usage: python3 bench/holdrow.py DAYS OUT.txt...
"""
import re
import sys

days = int(sys.argv[1])
print("run\tH\twait_change_min\tmissed_before\tmissed_after\tstranded_before\tstranded_after\tholds_day\tveh_min_day\tconn_min_per_veh_min\tdays_better")
for path in sys.argv[2:]:
    for l in open(path):
        if "SUMMARY" not in l:
            continue
        f = l.strip().split("\t")
        H = f[1].split()[1]
        n = int(f[20].split()[2])  # whole scope, with or without a rule
        dw = float(f[21])
        mb, ma = f[22].split()[1], f[23]
        sb, sa = f[24].split()[1], f[25]
        holds, vm = f[15].split()[1], float(f[17].split()[1])
        ratio = -dw * n / days / vm if vm else 0
        name = re.sub(r".*/(e8-|final-)?|\.txt$", "", path)
        print(f"{name}\t{H}\t{dw:+.3f}\t{mb}\t{ma}\t{sb}\t{sa}\t{holds}\t{vm:.0f}\t{ratio:.1f}\t{f[19].split()[2]}")
