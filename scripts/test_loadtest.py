"""Load-probe tests against a local stub; they pin the arithmetic, not speed."""

import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import loadtest


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_GET(self):
        status = 503 if self.path == "/no" else 200
        self.send_response(status)
        self.send_header("Content-Length", "2")
        self.end_headers()
        self.wfile.write(b"ok")


class Stub:
    def __init__(self):
        self.server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    @property
    def url(self):
        return "http://127.0.0.1:%d" % self.server.server_address[1]

    def close(self):
        self.server.shutdown()
        self.server.server_close()


class LoadtestTest(unittest.TestCase):
    def setUp(self):
        self.stub = Stub()
        self.addCleanup(self.stub.close)

    def test_percentiles_are_nearest_rank(self):
        values = [10, 20, 30, 40]
        self.assertEqual(loadtest.percentile(values, 0.5), 20)
        self.assertEqual(loadtest.percentile(values, 0.95), 40)
        self.assertIsNone(loadtest.percentile([], 0.5))

    def test_counts_ok_statuses(self):
        report = loadtest.run(self.stub.url + "/ok", count=6, concurrency=3)
        self.assertEqual(report["count"], 6)
        self.assertEqual(report["ok"], 6)
        self.assertEqual(report["statuses"], {"200": 6})
        self.assertLessEqual(report["p50_ms"], report["p95_ms"])

    def test_a_failing_endpoint_is_reported_not_raised(self):
        report = loadtest.run(self.stub.url + "/no", count=4, concurrency=2)
        self.assertEqual(report["ok"], 0)
        self.assertEqual(report["statuses"], {"503": 4})

    def test_connection_errors_are_collected(self):
        report = loadtest.run("http://127.0.0.1:1/", count=2, concurrency=1,
                              timeout=2)
        self.assertEqual(report["ok"], 0)
        self.assertEqual(report["statuses"], {"0": 2})
        self.assertTrue(report["errors"])


if __name__ == "__main__":
    unittest.main()
