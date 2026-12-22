import os
import sys
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "bench"))
import waitsplit  # noqa: E402


class WaitSplit(unittest.TestCase):
    """A every 12 min onto B every 30, first rider waits 3 min (as in internal/wait/split_test.go)"""

    def test_on_paper(self):
        k = {"gap_from": 720, "gap_to": 1800, "phase": 180, "trips_from": 15}
        self.assertEqual(waitsplit.on_paper(k), (900, 720))  # 3, 9, 15, 21, 27 min; at best 0, 6, 12, 18, 24
        k["trips_from"] = 1  # one trip can always be met
        self.assertEqual(waitsplit.on_paper(k), (180, 0))

    def test_parts_add_up(self):
        k = {"n_act": 2, "floor_act": 240, "sched_act": 1800, "sched_best_act": 1440, "actual": 1920}
        n, floor, headway, timing, delay, actual = waitsplit.parts(k)
        self.assertEqual((headway, timing, delay), (1440, 360, 120))
        self.assertEqual(headway + timing + delay, actual)


if __name__ == "__main__":
    unittest.main()
