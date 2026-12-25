"""rotr command line."""
import argparse
import contextlib
import datetime
import gzip
import os
import sys

from . import __version__, boston, feed


def days(args):
    """['2026-11-16..2026-11-18', '2026-11-20'] -> ['20261116', '20261117', '20261118', '20261120']"""
    out = set()  # a day named twice is written once
    for a in args:
        lo, _, hi = a.partition("..")
        d, end = datetime.date.fromisoformat(lo), datetime.date.fromisoformat(hi or lo)
        if end < d:
            sys.exit(f"rotr feed: {a}: the range ends before it starts")
        while d <= end:
            out.add(d.strftime("%Y%m%d"))
            d += datetime.timedelta(1)
    return sorted(out)


@contextlib.contextmanager
def writing(path):
    """path open for text, .gz compressed. A file is written under another name and renamed when complete,
    so a run that fails leaves an earlier log as it was; a pipe or device is written straight."""
    part = path if os.path.exists(path) and not os.path.isfile(path) else f"{path}.{os.getpid()}.part"
    try:
        with (gzip.open if path.endswith(".gz") else open)(part, "wt", encoding="utf-8", newline="") as out:
            yield out
        if part != path:
            os.replace(part, path)
    except BaseException:
        if part != path and os.path.exists(part):
            os.remove(part)
        raise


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
    f = sub.add_parser("feed", help="an agency's archived live feed (gtfsrt.io) to the event log",
                       description="Write the rotr event log for an agency's service days from the gtfsrt.io archive of "
                                   "its live feed. Times are the feed's last prediction before each stop was passed, "
                                   "marked 'predicted'. Feeds and timetables are downloaded into the cache. "
                                   "Needs pyarrow: pip install \"rotr[subway]\".")
    f.add_argument("agency", choices=sorted(feed.AGENCIES))
    f.add_argument("dates", nargs="+", help="service days: YYYY-MM-DD, or a range YYYY-MM-DD..YYYY-MM-DD")
    f.add_argument("--positions", action="store_true",
                   help="fill visits with no predicted time from vehicle positions (first position within "
                        f"{feed.NEAR} m of the stop), marked 'positioned'")
    for x in (b, s, f):
        x.add_argument("-o", "--out", default="-", help="event log, tab separated; .gz is compressed (default: stdout)")
        x.add_argument("--cache", default=os.path.join(os.environ.get("XDG_CACHE_HOME") or os.path.expanduser("~/.cache"), "rotr"),
                       help="where timetables are kept (default: %(default)s)")
    a = p.parse_args(argv)

    if a.cmd != "boston":
        try:
            import pyarrow  # noqa: F401  before any download, not after
        except ModuleNotFoundError:
            sys.exit(f'rotr: {a.cmd} needs pyarrow: pip install "rotr[subway]"')
    for path in getattr(a, "history", ()):
        if not os.path.exists(path):
            sys.exit(f"rotr: no such file: {path}")

    if a.cmd == "subway":
        from . import subway as mod
    else:
        mod = feed if a.cmd == "feed" else boston
    go = (lambda out: feed.run(a.agency, days(a.dates), out, a.cache, a.positions)) if a.cmd == "feed" else \
        (lambda out: mod.run(a.history, out, a.cache))
    if a.out == "-":
        n = go(sys.stdout)
    else:
        try:
            with writing(a.out) as out:
                n = go(out)
        except OSError as e:
            sys.exit(f"rotr: {e}")
    print(mod.summary(n), file=sys.stderr)


if __name__ == "__main__":
    main()
