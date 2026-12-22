"""Load estimate along one trip (bench/riders.py): alightings scaled so the trip ends empty,
load never negative, nobody boards at the last stop or alights at the first.

Run: python -m unittest discover tests
"""
import os
import sys
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(__file__), "..", "bench"))
import riders  # noqa: E402


class Profile(unittest.TestCase):
    def test_trip(self):
        # raw alightings (43) do not balance boardings (17); the third stop wants more off than are on board
        p = riders.profile([("a", 10, 5), ("b", 4, 2), ("c", 0, 30), ("d", 3, 6)], None)
        self.assertEqual(p[0][2], 0)  # nobody alights at the first stop
        self.assertEqual(p[-1][1], 0)  # nobody boards at the last
        self.assertAlmostEqual(p[-1][3], 0)  # ends empty
        self.assertTrue(all(r[3] >= 0 for r in p))
        self.assertAlmostEqual(sum(r[1] for r in p), sum(r[2] for r in p))
        self.assertEqual([r[4] for r in p], [4, 0, 0, 0])  # boarding later
        self.assertAlmostEqual(p[1][3], 10 + 4 - 2 * 14 / 38)


if __name__ == "__main__":
    unittest.main()
