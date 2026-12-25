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
import types
import unittest

from rotr import boston
from rotr.gtfs import read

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

    def test_matched_trips_agree_with_history(self):
        trips = {tid: (route, d) for tid, route, d in read(GTFS, "trips.txt", "trip_id", "route_id", "direction_id")}
        # scheduled time Boston recorded for each agency trip at each timing stop, read straight from the CSV
        recorded = {}
        with open(os.path.join(HERE, "history.csv"), newline="") as f:
            for r in csv.DictReader(f):
                day, clock = r["scheduled"][8:10], r["scheduled"][11:19]
                h, m, s = map(int, clock.split(":"))
                key = (r["half_trip_id"], r["stop_id"])
                self.assertNotIn(key, recorded, "a stop twice in one trip would need matching by order")
                recorded[key] = (r["point_type"], (int(day) - 1) * 86400 + h * 3600 + m * 60 + s)
        matched = [x for x in self.log if x["trip"] and x["agency_trip"]]
        compared = 0
        for line in matched:
            self.assertIn(line["trip"], trips)
            self.assertEqual(trips[line["trip"]], (line["route"], line["direction"]))
            rec = recorded.get((line["agency_trip"], line["stop"]))
            if rec:
                point, sched = rec
                self.assertEqual(int(line["sched_arrive" if point == "Endpoint" else "sched_depart"]), sched, line)
                compared += 1
        # every recorded row of a matched trip was compared, except rows at stops the trip does not visit
        agency = {x["agency_trip"] for x in matched}
        rows = sum(1 for k in recorded if k[0] in agency)
        off = sum(1 for x in self.log if not x["trip"] and x["agency_trip"] in agency)
        self.assertEqual(compared, rows - off)
        self.assertGreater(compared, 2000)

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


class TripLines(unittest.TestCase):
    """A loop A B C B D made up here, five minutes between stops from 10:00."""

    def lines(self, times, seen):
        trip = types.SimpleNamespace(stops=[(i + 1, s, t, t) for i, (s, t) in enumerate(zip("ABCBD", times))])
        rows = [boston.Obs(i, s, "Midpoint", sched, act, "r", "d") for i, (s, sched, act) in enumerate(seen)]
        out, off = boston.trip_lines(trip, rows)
        self.assertEqual(off, [])
        return [(x[0], x[5], x[6]) for x in out]

    def test_second_visit_of_a_stop(self):
        # exactly on time, and the first B is not recorded
        got = self.lines([0, 300, 600, 900, 1200], [("A", 0, 0), ("B", 900, 900), ("D", 1200, 1200)])
        self.assertEqual(got, [("A", 0, "measured"), ("B", 300, "estimated"), ("C", 600, "estimated"),
                               ("B", 900, "measured"), ("D", 1200, "measured")])

    def test_stop_without_a_time(self):
        got = self.lines([0, 300, None, 900, 1200], [("A", 0, 60), ("D", 1200, 1260)])
        self.assertEqual(got, [("A", 60, "measured"), ("B", 360, "estimated"), ("C", None, "missing"),
                               ("B", 960, "estimated"), ("D", 1260, "measured")])


if __name__ == "__main__":
    unittest.main()
