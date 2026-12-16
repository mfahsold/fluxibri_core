"""Verify that the Axera worker bounds its request independently of Powergate."""

import importlib.util
import json
from pathlib import Path
import unittest
from unittest import mock


path = Path(__file__).resolve().parents[2] / "workers/pi-vision/npu_server.py"
spec = importlib.util.spec_from_file_location("pi_vision_worker", path)
vision = importlib.util.module_from_spec(spec)
spec.loader.exec_module(vision)


class VisionRequestTests(unittest.TestCase):
    def handler(self, content_length, raw=b""):
        handler = object.__new__(vision.Handler)
        handler.headers = {"Content-Length": str(content_length)}
        handler.rfile = mock.Mock()
        handler.rfile.read.return_value = raw
        handler._json = mock.Mock()
        return handler

    def test_worker_rejects_an_oversized_request_before_reading_any_body(self):
        handler = self.handler(vision.MAX_REQUEST_BODY_BYTES + 1)

        handler.do_POST()

        handler.rfile.read.assert_not_called()
        self.assertEqual(handler._json.call_args.args[0], 413)
        self.assertTrue(handler.close_connection)

    def test_worker_checks_that_the_advertised_body_arrived(self):
        request = json.dumps({"messages": []}).encode()
        for extra in (0, 1):
            with self.subTest(extra=extra):
                length = len(request) + extra
                handler = self.handler(length, request)
                handler.do_POST()
                handler.rfile.read.assert_called_once_with(length)
                self.assertEqual(handler._json.call_args.args[0], 400 if extra else 200)
