"""The rider bar (bench/riderbar.py) on two hand-made kinds of connection."""
import gzip
import os
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "bench"))
import riderbar  # noqa: E402

A, B = ("1", "10", "0", "20", "1", "0"), ("2", "10", "0", "30", "1", "0")
W = {A: [2.0], B: [0.5]}


def line(s, d, k, v):
    return "\t".join((s, d, k[0]) + k + tuple(map(str, v))) + "\n"


class Bar(unittest.TestCase):
    def rows(self, stranded=0):
        with tempfile.TemporaryDirectory() as t:
            p = os.path.join(t, "x.kinds.gz")
            with gzip.open(p, "wt") as f:
                f.write("header\n")
                for s, d in (("tune", "2026-10-01"), ("test", "2026-11-02")):
                    # A: 10 connections, 10 min each to 9; B: 10 connections, 10 min each to 12, one missed before
                    f.write(line(s, d, A, [10, 10, 6000, 0, 10, 0, 10, 5400, 0, 10, 0]))
                    f.write(line(s, d, B, [10, 10, 6000, 1, 10, 0, 10 - stranded, 7200, 0, 10, stranded]))
            return list(riderbar.kinds(p))

    def test_by_hand(self):
        tot, day = riderbar.score(self.rows(), W, 0)
        t = tot["test"]
        self.assertAlmostEqual(t.wait(0), 10)          # 20 riders on A, 5 on B
        self.assertAlmostEqual(t.dwait(), -0.4)        # (20 * -1 + 5 * 2) / 25
        self.assertAlmostEqual(t.miss(0), 2)           # 0.5 of 25
        self.assertAlmostEqual(t.saved(), 10 / 60)     # 10 rider-minutes
        self.assertEqual(riderbar.better(day["test"]), (1, 1, 1, 1))
        self.assertEqual(riderbar.bar(tot["tune"], t), "PASS")

    def test_without_the_gaining_pair(self):
        tot, _ = riderbar.score(self.rows(), W, 0, {A[:5]})
        self.assertAlmostEqual(tot["test"].dwait(), 2)

    def test_stranding_fails(self):
        tot, _ = riderbar.score(self.rows(stranded=1), W, 0)
        self.assertTrue(riderbar.bar(tot["tune"], tot["test"]).startswith("no"))


if __name__ == "__main__":
    unittest.main()
