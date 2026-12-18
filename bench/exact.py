"""Exact answer to a rotr-opt problem, to measure the Go search. Benchmark only: not part of the package.

    rotr-opt run ... -sub R1,R2,... -export problem.txt
    uv run --with ortools python bench/exact.py problem.txt [seconds]

Reads the exported tables and vehicle constraints, solves with OR-Tools CP-SAT, and prints the
best score found, whether it is proven optimal, and the offsets."""
import sys
from ortools.sat.python import cp_model

path = sys.argv[1]
limit = float(sys.argv[2]) if len(sys.argv) > 2 else 600
names, free, pairs, les, fixed, M = {}, {}, [], [], 0, None
for line in open(path):
    f = line.split()
    if f[0] == "m":
        M = int(f[1])
    elif f[0] == "var":
        names[int(f[1])] = f[2]
        free[int(f[1])] = f[3] == "true"
    elif f[0] == "fixed":
        fixed = int(f[1])
    elif f[0] == "pair":
        pairs.append((int(f[1]), int(f[2]), [int(v) for v in f[3:]]))
    elif f[0] == "le":
        les.append((int(f[1]), int(f[2]), int(f[3])))

m = cp_model.CpModel()
x = {i: m.NewIntVar(-M, M, names[i]) for i in names if free[i]}
val = lambda i: x[i] if i >= 0 and free[i] else 0
for a, b, s in les:
    if (a in x) or (b in x):
        m.Add(val(a) - val(b) <= s)
cost = []
for a, b, tab in pairs:
    assert len(tab) == 4 * M + 1
    if not ((a >= 0 and free[a]) or (b >= 0 and free[b])):
        fixed += tab[2 * M]
        continue
    d = m.NewIntVar(0, 4 * M, "")
    m.Add(d == val(a) - val(b) + 2 * M)
    c = m.NewIntVar(min(tab), max(tab), "")
    m.AddElement(d, tab, c)
    cost.append(c)
m.Minimize(sum(cost))
solver = cp_model.CpSolver()
solver.parameters.max_time_in_seconds = limit
solver.parameters.num_workers = 8
st = solver.Solve(m)
print(f"status {solver.StatusName(st)}; score {int(solver.ObjectiveValue()) + fixed}; bound {int(solver.BestObjectiveBound()) + fixed}; {solver.WallTime():.1f} s")
print("offsets", " ".join(f"{names[i]}:{solver.Value(v)}" for i, v in sorted(x.items()) if solver.Value(v)))
