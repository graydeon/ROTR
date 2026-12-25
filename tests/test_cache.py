"""The download cache of the live-feed adapter, against a server on this machine."""
import http.server
import json
import os
import tempfile
import threading
import unittest
from unittest import mock

from rotr import feed

OLD = 1_700_000_000  # November 2023


class Cache(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.dir = tmp.name
        self.files, self.cut, self.asked = {}, 0, []
        test = self

        class Handler(http.server.BaseHTTPRequestHandler):
            def do_GET(self):
                test.asked.append(self.path)
                body = test.files.get(self.path)
                if body is None:
                    self.send_response(404)
                    self.end_headers()
                    return
                self.send_response(200)
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                if test.cut:  # the connection drops partway
                    test.cut -= 1
                    body = body[:len(body) // 2]
                self.wfile.write(body)

            def log_message(self, *a):
                pass
        srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        threading.Thread(target=srv.serve_forever, daemon=True).start()
        self.addCleanup(srv.server_close)
        self.addCleanup(srv.shutdown)
        self.root = f"http://127.0.0.1:{srv.server_port}"
        for p in (mock.patch.object(feed, "ROOT", self.root), mock.patch.object(feed.time, "sleep"),
                  mock.patch.object(feed.sys, "stderr")):
            p.start()
            self.addCleanup(p.stop)
        self.path = os.path.join(self.dir, "f")

    def get(self, **k):
        return feed.get(self.root + "/f", self.path, **k)

    def test_cut_download_is_fetched_again(self):
        self.files["/f"], self.cut = b"0123456789" * 1000, 1
        self.assertEqual(self.get(), self.path)
        with open(self.path, "rb") as f:
            self.assertEqual(f.read(), self.files["/f"])
        self.assertEqual(len(self.asked), 2)

    def test_day_not_published_yet_is_asked_for_again(self):
        today = feed.datetime.datetime.now(feed.datetime.timezone.utc).date().isoformat()
        self.assertIsNone(self.get(day=today))
        self.files["/f"] = b"late"
        self.assertEqual(self.get(day=today), self.path)

    def test_missing_old_day_is_remembered(self):
        for _ in range(2):
            self.assertIsNone(self.get(day="2023-11-01"))
        self.assertEqual(len(self.asked), 1)

    def test_old_schedules_are_fetched_again(self):
        self.files["/schedules.json"] = json.dumps(["new"]).encode()
        path = os.path.join(self.dir, "schedules.json")
        with open(path, "w") as f:
            json.dump(["old"], f)
        os.utime(path, (OLD, OLD))
        self.assertEqual(feed.index("schedules.json", self.dir, need="2023-11-01"), ["old"])
        self.assertEqual(feed.index("schedules.json", self.dir, need="2026-12-10"), ["new"])

    def test_two_runs_do_not_share_a_partial_file(self):
        self.files["/f"] = b"whole"
        with open(self.path + ".part", "wb") as f:  # another run's, half done
            f.write(b"ot")
        self.get()
        with open(self.path + ".part", "rb") as f:
            self.assertEqual(f.read(), b"ot")


if __name__ == "__main__":
    unittest.main()
