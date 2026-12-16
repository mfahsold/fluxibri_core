"""Vision quality checks grade the content of a completed response."""

import base64
import contextlib
import io
import json
import unittest
from unittest.mock import patch
import zlib

from scripts import benchmark_placement as benchmark


class VisionPanelTest(unittest.TestCase):
    def test_http_success_with_a_wrong_color_fails_the_panel(self):
        pack = "local-vlm"
        answers = iter(("Black", "Blue.", "Green", "Yellow"))
        first_pixels = []

        def complete(request, timeout):
            image = json.loads(request.data)["messages"][0]["content"][1]["image_url"]["url"]
            png = base64.b64decode(image.removeprefix("data:image/png;base64,"))
            start = png.index(b"IDAT")
            length = int.from_bytes(png[start - 4:start], "big")
            first_pixels.append(tuple(zlib.decompress(png[start + 4:start + 4 + length])[1:4]))
            body = {"model": pack, "choices": [{"finish_reason": "stop",
                    "message": {"content": next(answers)}}]}
            reply = io.BytesIO(json.dumps(body).encode())
            reply.headers = {"X-Fluxibri-Channel": "vision"}
            return reply

        with patch("sys.argv", ["benchmark_placement.py", "--vision", "--model", "vision:" + pack]), \
                patch.object(benchmark.request, "urlopen", side_effect=complete), \
                contextlib.redirect_stdout(io.StringIO()) as output:
            self.assertEqual(benchmark.main(), 1)

        rows = [json.loads(line) for line in output.getvalue().splitlines()]
        self.assertEqual(first_pixels, [(255, 0, 0), (0, 0, 255), (0, 255, 0), (255, 255, 0)])
        self.assertEqual([row["success"] for row in rows], [False, True, True, True])
        self.assertEqual((rows[0]["expected"], rows[0]["answer"]), ("red", "Black"))
