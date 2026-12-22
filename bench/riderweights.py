"""Control weights for the rider-weighted search: writes RIDERS again with extra columns.

usage: python3 bench/riderweights.py RIDERS.tsv OUT.tsv

shuffle1..3  the first estimate's riders per connection swapped at random between stop and route
             pairs; each pair keeps its own pattern over the day
noise1..3    the first estimate, each pair times a random number between 0.7 and 1.3
Only for rotr-opt trips -rider-weight; results are scored with the real estimates.
"""
import random
import sys


def controls(rows, seed):
    """rows: [(pair, today, day)] riders per connection with and without time of day -> shuffled, noisy"""
    rng = random.Random(seed)
    day = {k: d for k, _, d in rows}
    ks = sorted(day)
    other = ks[:]
    rng.shuffle(other)
    take = dict(zip(ks, other))
    noise = {k: rng.uniform(0.7, 1.3) for k in ks}
    return ([day[take[k]] * (t / d if d else 1.0) for k, t, d in rows], [t * noise[k] for k, t, _ in rows])


def main(src, dst):
    with open(src) as f:
        head = f.readline().rstrip("\n").split("\t")
        lines = [l.rstrip("\n").split("\t") for l in f]
    a, b = head.index("riders_survey"), head.index("riders_survey_day")
    rows = [(tuple(x[:5]), float(x[a]), float(x[b])) for x in lines]
    cols = {}
    for s in (1, 2, 3):
        cols[f"shuffle{s}"], cols[f"noise{s}"] = controls(rows, s)
    with open(dst, "w") as o:
        o.write("\t".join(head + list(cols)) + "\n")
        for i, x in enumerate(lines):
            o.write("\t".join(x + [f"{c[i]:.5f}" for c in cols.values()]) + "\n")


if __name__ == "__main__":
    main(*sys.argv[1:])
