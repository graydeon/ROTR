"""Boston adapter on one real service day of one route.

Fixture: Silver Line SL3 (timetable route 743) on 2026-11-12, cut from MBTA's
bus history for November 2026 and the timetable in force that day (archive
entry 20261112), trimmed to route 743. One trip (agency id 999999) is made up:
a copy of a real trip moved to 03:13, when the SL3 does not run, so it cannot match.

Run: python -m unittest discover tests
"""
import csv
import io
import os
import unittest

from rotr import boston
from rotr.gtfs import read, seconds

HERE = os.path.join(os.path.dirname(__file__), "fixture")
GTFS = os.path.join(HERE, "gtfs")


class RouteDay(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        out = io.StringIO()
        cls.n = boston.run([os.path.join(HERE, "history.csv")], out, HERE)
        out.seek(0)
        cls.log = list(csv.DictReader(out, delimiter="\t"))
        cls.trips = {}
        for line in cls.log:
            if line["trip"]:
                cls.trips.setdefault(line["trip"], []).append(line)

    def test_times_increase_through_midnight(self):
        late = [t for t in self.trips.values()
                if int(t[0]["sched_depart"]) < 86400 <= int(t[-1]["sched_arrive"])
                and any(x["quality"] == "measured" and int(x["actual_arrive"] or x["actual_depart"]) >= 86400 for x in t)]
        self.assertTrue(late, "no observed trip crosses midnight")
        for t in late:
            pos = [int(x["position"]) for x in t]
            self.assertEqual(pos, sorted(pos))
            sched = [int(x["sched_depart"]) for x in t]
            self.assertEqual(sched, sorted(sched))
            actual = [int(x["actual_arrive"] or x["actual_depart"]) for x in t if x["quality"] != "missing"]
            self.assertEqual(actual, sorted(actual))

    def test_matched_trips_agree_with_timetable(self):
        trips = {tid: (route, d) for tid, route, d in read(GTFS, "trips.txt", "trip_id", "route_id", "direction_id")}
        times = {(tid, seq, stop): (seconds(a), seconds(d)) for tid, seq, stop, a, d in
                 read(GTFS, "stop_times.txt", "trip_id", "stop_sequence", "stop_id", "arrival_time", "departure_time")}
        matched = [line for line in self.log if line["trip"] and line["agency_trip"]]
        self.assertGreater(len(matched), 1000)
        for line in matched:
            self.assertIn(line["trip"], trips)
            self.assertEqual(trips[line["trip"]], (line["route"], line["direction"]))
            self.assertEqual(times[line["trip"], line["position"], line["stop"]],
                             (int(line["sched_arrive"]), int(line["sched_depart"])))

    def test_unobserved_trip_still_appears(self):
        # 78591592 leaves at 19:11; the history goes from the 19:05 trip to the 19:18 one
        t = self.trips["78591592"]
        self.assertTrue(all(x["quality"] == "missing" and not x["actual_depart"] and not x["agency_trip"] for x in t))
        scheduled = {tid for tid, in read(GTFS, "trips.txt", "trip_id")}
        self.assertEqual(scheduled, set(self.trips))
        self.assertEqual(self.n["not_observed"], 1)

    def test_unmatchable_trip_is_flagged(self):
        fake = [x for x in self.log if x["agency_trip"] == "999999"]
        with open(os.path.join(HERE, "history.csv"), newline="") as f:
            rows = sum(1 for r in csv.DictReader(f) if r["half_trip_id"] == "999999")
        self.assertEqual(len(fake), rows)
        self.assertTrue(all(x["trip"] == "" for x in fake))
        self.assertEqual(self.n["why_no_match"], 1)


if __name__ == "__main__":
    unittest.main()
