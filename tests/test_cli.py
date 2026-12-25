import contextlib
import io
import os
import sys
import tempfile
import unittest
from unittest import mock

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
from rotr import boston, cli  # noqa: E402


class Failures(unittest.TestCase):
    """A run that cannot work says why in one line and leaves no broken log behind."""

    def fails(self, *argv):
        with tempfile.TemporaryDirectory() as tmp:
            out = os.path.join(tmp, "log.tsv.gz")
            with contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit) as e:
                cli.main([*argv, "-o", out, "--cache", tmp])
            self.assertEqual(os.listdir(tmp), [])
        self.assertIsInstance(e.exception.code, str)  # printed by Python, exit status 1
        self.assertNotIn("\n", e.exception.code)
        return e.exception.code

    def test_no_pyarrow(self):
        with mock.patch.dict(sys.modules, {"pyarrow": None}):
            for argv in (("subway", "day.parquet"), ("feed", "minneapolis", "2026-11-18")):
                self.assertIn('pip install "rotr[subway]"', self.fails(*argv))

    def test_no_such_file(self):
        self.assertIn("nowhere.csv", self.fails("boston", "nowhere.csv"))

    def test_no_network(self):
        with mock.patch.object(boston, "run", side_effect=OSError("no route to host")):
            self.assertIn("no route to host", self.fails("boston", __file__))


if __name__ == "__main__":
    unittest.main()
