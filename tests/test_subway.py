"""Subway adapter on one real service day of one line.

Fixture: the Blue Line on 2026-11-04, cut from MBTA's LAMP subway file for that
day and the timetable in force (archive entry 20261103), trimmed to the Blue Line.
It holds real ADDED trips, non-revenue trips, trips past midnight and scheduled
trips with no observation. The expected values are read straight from the Parquet
file, not through the adapter.

Run: python -m unittest discover tests
"""
import collections
import csv
import datetime
import io
import os
import unittest

from rotr.gtfs import read

try:
    import pyarrow.parquet as pq
    from rotr import subway
except ImportError:
    pq = None

HERE = os.path.join(os.path.dirname(__file__), "fixture", "subway")
GTFS = os.path.join(HERE, "gtfs")
LAMP = os.path.join(HERE, "2026-11-04-subway-on-time-performance-v1.parquet")
# 2026-11-04 is standard time in Boston (UTC-5), so the service day starts at 05:00 UTC
ZERO = int(datetime.datetime(2026, 11, 4, 5, tzinfo=datetime.timezone.utc).timestamp())


@unittest.skipIf(pq is None, 'needs pyarrow: pip install "rotr[subway]"')
class LineDay(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        out = io.StringIO()
        cls.n = subway.run([LAMP], out, HERE)
        out.seek(0)
        cls.log = list(csv.DictReader(out, delimiter="\t"))
        cls.trips = collections.defaultdict(list)
        for line in cls.log:
            if line["trip"]:
                cls.trips[line["trip"]].append(line)
        cls.rows = pq.read_table(LAMP).to_pylist()
        cls.parent = dict(read(GTFS, "stops.txt", "stop_id", "parent_station"))

    def test_times_increase_through_midnight(self):
        late = [t for t in self.trips.values() if any(x["actual_arrive"] and int(x["actual_arrive"]) >= 86400 for x in t)]
        self.assertGreater(len(late), 5)
        for t in late:
            sched = [int(x["sched_arrive"]) for x in t]
            self.assertEqual(sched, sorted(sched))
            arr = [int(x["actual_arrive"]) for x in t if x["actual_arrive"]]
            self.assertEqual(arr, sorted(arr))
            for x in t:
                if x["actual_arrive"] and x["actual_depart"]:
                    self.assertGreaterEqual(int(x["actual_depart"]), int(x["actual_arrive"]))

    def test_matched_rows_agree_with_lamp(self):
        trips = {tid: (route, d) for tid, route, d in read(GTFS, "trips.txt", "trip_id", "route_id", "direction_id")}
        lines = {(x["trip"], self.parent.get(x["stop"]) or x["stop"]): x for x in self.log if x["trip"]}
        compared = 0
        for r in self.rows:
            if r["trip_id"] not in trips:
                continue
            x = lines[r["trip_id"], r["parent_station"]]
            self.assertEqual(trips[x["trip"]], (x["route"], x["direction"]))
            self.assertEqual(x["vehicle"], r["vehicle_id"])
            if r["scheduled_arrival_time"] is not None:
                self.assertEqual(int(x["sched_arrive"]), r["scheduled_arrival_time"])
            if r["stop_timestamp"] is None:
                continue
            self.assertEqual(x["quality"], "measured")
            self.assertEqual(int(x["actual_arrive"]), r["stop_timestamp"] - ZERO)
            if r["dwell_time_seconds"] is not None:
                self.assertEqual(int(x["actual_depart"]), r["stop_timestamp"] - ZERO + r["dwell_time_seconds"])
            compared += 1
        self.assertGreater(compared, 4000)

    def test_unobserved_trip_still_appears(self):
        # 78879122 leaves Bowdoin at 12:15; that hour the Blue Line ran about 15 minutes late and the trip has no row
        self.assertNotIn("78879122", {r["trip_id"] for r in self.rows})
        t = self.trips["78879122"]
        self.assertEqual(len(t), 12)
        self.assertTrue(all(x["quality"] == "missing" and not x["actual_arrive"] and not x["agency_trip"] for x in t))
        scheduled = {tid for tid, in read(GTFS, "trips.txt", "trip_id")}
        self.assertEqual(scheduled, set(self.trips))
        self.assertEqual(self.n["not_observed"], 30)

    def test_added_trips_are_flagged_not_matched(self):
        written = collections.Counter(x["agency_trip"] for x in self.log if x["agency_trip"].startswith("ADDED-"))
        added = [r for r in self.rows if r["trip_id"].startswith("ADDED-")]
        self.assertTrue(added)
        for x in self.log:
            if x["agency_trip"].startswith("ADDED-"):
                self.assertEqual((x["trip"], x["sched_arrive"], x["sched_depart"]), ("", "", ""))
        # every ADDED row is written, or dropped because the same train is already written within 120 s
        seen = collections.defaultdict(list)
        for x in self.log:
            if x["trip"] and x["actual_arrive"]:
                seen[x["vehicle"], self.parent.get(x["stop"]) or x["stop"]].append(int(x["actual_arrive"]))
        dropped = sum(1 for r in added if r["stop_timestamp"] is not None and any(
            abs(a - (r["stop_timestamp"] - ZERO)) <= 120 for a in seen[r["vehicle_id"], r["parent_station"]]))
        self.assertGreater(dropped, 0)
        self.assertEqual(sum(written.values()) + dropped, len(added))
        self.assertFalse([x for x in self.log if x["agency_trip"].startswith("NONREV-")])
        self.assertEqual(self.n["nonrev_rows"], sum(r["trip_id"].startswith("NONREV-") for r in self.rows))


if __name__ == "__main__":
    unittest.main()
