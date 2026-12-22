"""Time of day in the rider estimate (bench/connriders.py): the daily total stays, periods split by hand."""
import os
import sys
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "bench"))
import connriders  # noqa: E402
import riderweights  # noqa: E402


class TimeOfDay(unittest.TestCase):
    def test_bands(self):
        self.assertEqual(connriders.periods("8:00 am - 9:00 am"), [1, 0, 0, 0, 0])
        self.assertEqual(connriders.periods("12:00 pm - 1:00 pm"), [0, 1, 0, 0, 0])
        self.assertEqual(connriders.periods("1:00 pm - 2:00 pm"), [0, .5, .5, 0, 0])
        self.assertEqual(connriders.periods("6:00 pm - 6:30 pm"), [0, 0, 0, 1, 0])
        self.assertEqual(connriders.periods("6:31 pm - 7:00 pm"), [0, 0, 0, 0, 1])
        self.assertEqual(connriders.periods("After 9:00 pm"), [0, 0, 0, 0, 1])

    def test_total_kept(self):
        # half the riders in a period with a quarter of the connections: twice the average each
        f = connriders.factors([50, 50], [25, 75])
        self.assertAlmostEqual(f[0], 2)
        self.assertAlmostEqual(f[1], 2 / 3)
        r = connriders.by_period(0.5, [10, 30], f)  # 20 riders a day
        self.assertAlmostEqual(r[0], 1)
        self.assertAlmostEqual(r[1], 1 / 3)
        self.assertAlmostEqual(r[0] * 10 + r[1] * 30, 20)

    def test_controls(self):
        rows = [((str(i),), 2.0 * i, float(i)) for i in range(50)]
        shuffled, noisy = riderweights.controls(rows, 1)
        # the same day weights, each twice as heavy in this period except where the pair had none
        back = sorted(x / 2 if r[2] else x for x, r in zip(shuffled, rows))
        self.assertEqual(back, [float(i) for i in range(50)])
        self.assertNotEqual(shuffled, [r[1] for r in rows])
        for x, r in zip(noisy, rows):
            self.assertTrue(0.7 * r[1] <= x <= 1.3 * r[1])


if __name__ == "__main__":
    unittest.main()
