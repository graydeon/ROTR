"""rotr command line."""
import argparse
import gzip
import os
import sys

from . import __version__, boston


def main(argv=None):
    p = argparse.ArgumentParser(prog="rotr", description="Route Offset Transfer Retimer.")
    p.add_argument("--version", action="version", version=f"rotr {__version__}")
    sub = p.add_subparsers(dest="cmd", required=True)
    b = sub.add_parser("boston", help="MBTA bus arrival/departure history to the event log",
                       description="Write the rotr event log for MBTA bus history CSV files. "
                                   "Timetables are downloaded from the MBTA archive into the cache.")
    b.add_argument("history", nargs="+", help="MBTA-Bus-Arrival-Departure-Times_YYYY-MM.csv")
    s = sub.add_parser("subway", help="MBTA subway performance files (LAMP) to the event log",
                       description="Write the rotr event log for MBTA LAMP subway on-time performance files, "
                                   "one Parquet file per service day. Needs pyarrow: pip install \"rotr[subway]\".")
    s.add_argument("history", nargs="+", help="YYYY-MM-DD-subway-on-time-performance-v1.parquet")
    for x in (b, s):
        x.add_argument("-o", "--out", default="-", help="event log, tab separated; .gz is compressed (default: stdout)")
        x.add_argument("--cache", default=os.path.join(os.environ.get("XDG_CACHE_HOME") or os.path.expanduser("~/.cache"), "rotr"),
                       help="where timetables are kept (default: %(default)s)")
    a = p.parse_args(argv)

    if a.cmd == "subway":
        from . import subway as mod
    else:
        mod = boston
    if a.out == "-":
        n = mod.run(a.history, sys.stdout, a.cache)
    else:
        opener = gzip.open if a.out.endswith(".gz") else open
        with opener(a.out, "wt", encoding="utf-8", newline="") as out:
            n = mod.run(a.history, out, a.cache)
    print(mod.summary(n), file=sys.stderr)


if __name__ == "__main__":
    main()
