"""Live-feed adapter on two mini caches.

nyc: a made-up subway in the shape of New York's feed (tests/made_up.py): trips starting 22:30 to 24:20
(their rows are all in the next UTC day's file; trips past midnight; trips not in the timetable).
msp: real data, Minneapolis route 54 from the gtfsrt.io archive, same day:
a canceled trip, skipped and no-data stops, normal trips, rows in both UTC day files. It holds the timetable version in force, cut to the route.
Cut with notes/checks/cut_fixture.py.
Expected times are worked out here from the Parquet rows directly, not through the adapter.

Run: python -m unittest discover tests
"""
import collections
import csv
import datetime
import io
import os
import shutil
import tempfile
import unittest
import zoneinfo

try:
    import pyarrow as pa
    import pyarrow.parquet as pq
    from rotr import feed
except ImportError:
    pq = None

HERE = os.path.join(os.path.dirname(__file__), "fixture", "feed")
DATE = "20261118"


def expected(cache, tz):
    """{(realtime trip, stop sequence or None, stop): arrival in seconds from the day's zero, or None}"""
    last = {}
    for root, _, files in os.walk(os.path.join(cache, "rt")):
        for f in files:
            for r in pq.read_table(os.path.join(root, f)).to_pylist():
                if r["start_date"] != DATE or r["stop_id"] is None:
                    continue
                k = (r["trip_id"], r.get("stop_sequence"), r["stop_id"])
                if k not in last or r["feed_timestamp"] >= last[k]["feed_timestamp"]:
                    last[k] = r
    noon = datetime.datetime(2026, 11, 18, 12, tzinfo=zoneinfo.ZoneInfo(tz))
    zero = int(noon.timestamp()) - 12 * 3600
    out = {}
    for k, r in last.items():
        t = r["arrival_time"] if r["arrival_time"] is not None else r["departure_time"]
        ok = r.get("stop_schedule_relationship") not in (1, 2) and t is not None \
            and t <= r["feed_timestamp"] + 60
        out[k] = t - zero if ok else None
    return out


@unittest.skipIf(pq is None, 'needs pyarrow: pip install "rotr[subway]"')
class FeedDay(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.mkdtemp()
        cls.nyc = cls.run_city("nyc", "nyc-subway")
        cls.msp = cls.run_city("msp", "minneapolis")

    @classmethod
    def tearDownClass(cls):
        shutil.rmtree(cls.tmp)

    @classmethod
    def run_city(cls, name, agency):
        cache = os.path.join(cls.tmp, name)
        if name == "nyc":
            import made_up
            made_up.write(cache)
        else:
            shutil.copytree(os.path.join(HERE, name), cache)
        out = io.StringIO()
        n = feed.run(agency, [DATE], out, cache)
        out.seek(0)
        return n, list(csv.DictReader(out, delimiter="\t")), cache

    def check_times(self, log, cache, tz, seq_in_feed):
        exp = expected(cache, tz)
        by_trip_stop = collections.defaultdict(list)
        for (rid, seq, stop), t in exp.items():
            by_trip_stop[rid, stop].append((seq, t))
        checked = 0
        for x in log:
            if x["quality"] != "predicted":
                continue
            seq = int(x["position"]) if seq_in_feed and x["position"] else None
            t = exp.get((x["agency_trip"], seq, x["stop"]))
            if t is None and len(by_trip_stop[x["agency_trip"], x["stop"]]) == 1:
                t = by_trip_stop[x["agency_trip"], x["stop"]][0][1]
            self.assertEqual(int(x["actual_arrive"]), t, x)
            checked += 1
        self.assertGreater(checked, 50)
        # nothing the rules reject gets a time
        rejected = {(rid, stop) for (rid, seq, stop), t in exp.items() if t is None}
        for x in log:
            if (x["agency_trip"], x["stop"]) in rejected and len(by_trip_stop[x["agency_trip"], x["stop"]]) == 1:
                self.assertEqual(x["quality"], "missing", x)

    def test_times_are_the_last_prediction(self):
        self.check_times(self.nyc[1], self.nyc[2], "America/New_York", False)
        self.check_times(self.msp[1], self.msp[2], "America/Chicago", True)

    def test_every_timetable_trip_has_lines_with_its_schedule(self):
        for n, log, cache in (self.nyc, self.msp):
            folder = next(os.path.join(cache, "gtfs", d) for d in os.listdir(os.path.join(cache, "gtfs"))
                          if not d.endswith(".zip"))
            services = feed.Timetable(folder, [DATE], route_types=None).on[DATE]
            want = {(t.id, stop): (sa, sd) for t in services for _, stop, sa, sd in t.stops}
            got = {(x["trip"], x["stop"]): (int(x["sched_arrive"]), int(x["sched_depart"])) for x in log if x["trip"]}
            self.assertEqual(got, want)

    def test_trips_past_midnight(self):
        late = collections.defaultdict(list)
        for x in self.nyc[1]:
            if x["trip"]:
                late[x["trip"]].append(x)
        past = [t for t in late.values() if int(t[-1]["sched_arrive"]) >= 86400]
        self.assertTrue(past)
        # times after midnight stay on the service day: 00:30 is 88200, not 1800
        after = [int(x["actual_arrive"]) for x in self.nyc[1] if x["actual_arrive"]]
        self.assertGreater(sum(a >= 86400 for a in after), 5)
        self.assertFalse([a for a in after if a < 4 * 3600])
        for t in past:
            sched = [int(x["sched_arrive"]) for x in t]
            self.assertEqual(sched, sorted(sched))

    def test_trip_not_in_timetable_is_flagged(self):
        n, log, _ = self.nyc
        self.assertGreater(n["why_unknown"], 0)
        loose = [x for x in log if not x["trip"]]
        self.assertTrue(loose)
        for x in loose:
            self.assertEqual(x["sched_arrive"], "")
            self.assertTrue(x["agency_trip"])

    def test_trip_id_without_its_path(self):
        """'081000_X..N' in the feed is the timetable's '..._081000_X..N01R', the only trip that starts so."""
        got = {x["agency_trip"]: x["trip"] for x in self.nyc[1] if x["agency_trip"].endswith(("..N", "..S"))}
        self.assertGreater(len(got), 1)
        for rid, trip in got.items():
            self.assertEqual(trip, f"MADEUP-Weekday-00_{rid}01R")

    def test_direction_without_a_timetable_trip(self):
        """New York gives no direction: it is that of the timetable's trips at the same stops."""
        log = self.nyc[1]
        ways = collections.defaultdict(set)
        for x in log:
            if x["trip"]:
                ways[x["stop"][-1]].add(x["direction"])
        self.assertEqual(ways, {"N": {"0"}, "S": {"1"}})
        loose = [x for x in log if not x["trip"]]
        self.assertEqual({x["stop"][-1] for x in loose}, {"N", "S"})
        for x in loose:
            self.assertEqual({x["direction"]}, ways[x["stop"][-1]], x)
        # the subway feed also gives 0 for trains both ways
        south = feed.Seen("6", "0", {}, 0, "", False)
        self.assertEqual(feed.direction(south, "601S", "nyct"), "1")
        self.assertEqual(feed.direction(south, "601S", "exact"), "0")

    def test_first_stop_equal_to_schedule_is_missing(self):
        n, log, _ = self.nyc
        self.assertGreater(n["first_is_schedule"], 0)
        for x in log:
            if x["trip"] and x["position"] == "1" and x["quality"] == "predicted":
                self.assertNotEqual(x["actual_depart"], x["sched_depart"])

    def test_canceled_skipped_and_no_data(self):
        n, log, cache = self.msp
        self.assertEqual(n["canceled"], 1)
        self.assertGreater(n["stop_skipped"], 0)
        self.assertGreater(n["stop_no_data"], 0)
        canceled = set()
        for root, _, files in os.walk(os.path.join(cache, "rt")):
            for f in files:
                t = pq.read_table(os.path.join(root, f), columns=["trip_id", "schedule_relationship"]).to_pylist()
                canceled |= {r["trip_id"] for r in t if r["schedule_relationship"] == 3}
        lines = [x for x in log if x["agency_trip"] in canceled]
        self.assertTrue(lines)
        self.assertTrue(all(x["quality"] == "missing" and not x["actual_arrive"] for x in lines))

    def test_timetable_in_force(self):
        v = lambda got, start: {"_feed_digest": got, "date_retrieved": got + "T05:15:00Z", "feed_start_date": start}
        sched = [{"schedule_url": "u", "base64url": "b", "versions": [
            v("2026-11-01", "20261031"), v("2026-11-08", "20261107"), v("2026-11-20", "20261107")]}]
        pick = lambda d: feed.timetable_version(sched, "u", d)["_feed_digest"]
        self.assertEqual(pick("20261106"), "2026-11-01")
        self.assertEqual(pick("20261107"), "2026-11-08")  # starts Saturday, fetched Sunday morning UTC
        self.assertEqual(pick("20261119"), "2026-11-08")  # a later revision is not used before it existed
        self.assertEqual(pick("20261121"), "2026-11-20")
        self.assertIsNone(feed.timetable_version(sched, "u", "20261030"))

    def test_joined_timetables_keep_row_order(self):
        """Joined in source order, first copy of a repeated row kept: the same files on every run."""
        cache = os.path.join(self.tmp, "join")
        a = [f"s{i * 7919 % 400000}" for i in range(400000)]
        b = a[:1000] + [f"t{i * 7919 % 400000}" for i in range(400000)]
        versions = []
        for digest, ids in (("v1:aaaaaaaaaaaa", a), ("v1:bbbbbbbbbbbb", b)):
            d = os.path.join(cache, "schedules", digest.replace(":", "-"))
            os.makedirs(d)
            for name in feed.GTFS_FILES:
                open(os.path.join(d, name + ".parquet.404"), "w").close()
            pq.write_table(pa.table({"stop_id": ids}), os.path.join(d, "stops.parquet"))
            versions.append(dict(_feed_digest=digest, base64url="x"))
        with open(os.path.join(feed.gtfs_folder(versions, cache), "stops.txt")) as f:
            self.assertTrue([r["stop_id"] for r in csv.DictReader(f)] == a + b[1000:])

    def test_never_due(self):
        n = collections.Counter()
        self.assertIsNone(feed.reached((1000 + feed.LATE + 1, None, 1000, None), n))
        self.assertEqual(feed.reached((1000 + feed.LATE, None, 1000, None), n), (1060, 1060))
        self.assertIsNone(feed.reached((900, 900, 1000, feed.NO_DATA), n))
        self.assertEqual((n["stop_not_due"], n["stop_lead"], n["stop_no_data"]), (1, 1, 1))

    def test_first_near(self):
        """The earliest position within NEAR m of the stop the vehicle reports; farther pings, other start
        dates and unknown stops are ignored. Stop at (45, -93); 0.0001 deg latitude is about 11 m."""
        import pyarrow as pa
        rows = [  # trip, start date, stop, lat, lon, timestamp, feed_timestamp
            ("t1", DATE, "s", 45.0009, -93.0, 100, 110),   # about 100 m away: no
            ("t1", DATE, "s", 45.0004, -93.0, 130, 140),   # about 44 m: first near
            ("t1", DATE, "s", 45.0, -93.0, 160, 170),
            ("t2", DATE, "s", 45.0, -93.0, None, 200),     # no vehicle timestamp: the feed's
            ("t3", "20261117", "s", 45.0, -93.0, 50, 60),  # another service day
            ("t1", DATE, "x", 45.0, -93.0, 10, 20),        # stop not in the timetable
        ]
        cols = ["trip_id", "start_date", "stop_id", "latitude", "longitude", "timestamp", "feed_timestamp"]
        t = pa.table({c: [r[i] for r in rows] for i, c in enumerate(cols)})
        with tempfile.TemporaryDirectory() as d:
            p = os.path.join(d, "vp.parquet")
            pq.write_table(t, p)
            got = feed.first_near([p], DATE, {"s": (45.0, -93.0)}, collections.Counter())
        self.assertEqual(got, {("t1", "s"): 130, ("t2", "s"): 200})


if __name__ == "__main__":
    unittest.main()
