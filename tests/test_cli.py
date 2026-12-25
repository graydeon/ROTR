import contextlib
import gzip
import io
import os
import sys
import tempfile
import unittest
from unittest import mock

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
from rotr import boston, cli, feed  # noqa: E402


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


class OldLog(unittest.TestCase):
    def test_failed_run_keeps_the_old_log(self):
        def run(agency, dates, out, cache, positions=False):
            out.write("half")
            if fail:
                raise OSError("connection lost")
            return {}
        with tempfile.TemporaryDirectory() as tmp:
            for name, op in (("log.tsv", open), ("log.tsv.gz", gzip.open)):
                path = os.path.join(tmp, name)
                with op(path, "wt") as f:
                    f.write("old")
                args = ["feed", "minneapolis", "2026-11-18", "-o", path, "--cache", tmp]
                with mock.patch.object(feed, "run", run), mock.patch.object(feed, "summary", lambda n: ""), \
                        mock.patch.dict(sys.modules, {"pyarrow": sys}), contextlib.redirect_stderr(io.StringIO()):
                    fail = True
                    self.assertRaises(SystemExit, cli.main, args)
                    with op(path, "rt") as f:
                        self.assertEqual(f.read(), "old")
                    fail = False
                    cli.main(args)
                    with op(path, "rt") as f:
                        self.assertEqual(f.read(), "half")
            self.assertEqual(sorted(os.listdir(tmp)), ["log.tsv", "log.tsv.gz"])


class Days(unittest.TestCase):
    def test_days(self):
        self.assertEqual(cli.days(["2026-11-29..2026-12-01", "2026-11-30", "2026-11-28"]),
                         ["20261128", "20261129", "20261130", "20261201"])
        with self.assertRaisesRegex(SystemExit, "ends before it starts"):
            cli.days(["2026-11-20..2026-11-16"])


if __name__ == "__main__":
    unittest.main()
