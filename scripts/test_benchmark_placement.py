"""Vision quality checks grade the content of a completed response."""

import base64
import contextlib
import io
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch
import zlib

from scripts import benchmark_placement as benchmark
from scripts import probe_channel as probe


class VisionPanelTest(unittest.TestCase):
    def test_operator_probes_default_to_the_configured_gate(self):
        configured = "http://127.0.0.1:19091"
        explicit = "http://127.0.0.1:19092/custom/chat/completions"
        with tempfile.TemporaryDirectory() as work:
            path = Path(work) / "config.json"
            path.write_text(json.dumps({"runtime": {"gate_url": configured + "/v1"}}),
                            encoding="utf-8")
            with patch.dict(os.environ, {"FLUXIBRI_CONFIG": str(path)}, clear=True), \
                    patch.object(benchmark, "bursts", return_value=[]) as bursts, \
                    patch.object(probe, "probe", return_value={}) as requests, \
                    contextlib.redirect_stdout(io.StringIO()):
                self.assertEqual(benchmark.main(["--burst-comparison", "--model", "text:fixture"]), 0)
                self.assertEqual(probe.main(["--questions", "de"]), 0)
                expected = configured + "/v1/chat/completions"
                self.assertEqual(bursts.call_args.args[1].url, expected)
                self.assertEqual(requests.call_args.args[0], expected)

                self.assertEqual(probe.main(["--questions", "de", "--url", explicit]), 0)
                self.assertEqual(requests.call_args.args[0], explicit)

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


class CapabilityEvaluationTests(unittest.TestCase):
    def test_candidates_are_discovered_by_capability_not_host_name(self):
        inventory = {"channels": [
            {"name": "primary", "capability": "text", "models": ["model-a", "model-b"]},
            {"name": "edge", "capability": "text", "models": ["model-c"]},
            {"name": "sight", "capability": "vision", "models": ["vlm-a"]},
            {"name": "empty", "capability": "text", "models": []},
            {"name": "voice", "capability": "voice", "models": ["chain"]},
        ]}
        self.assertEqual(benchmark.discover_candidates(inventory, "text"),
                         ["edge:model-c", "primary:model-a", "primary:model-b"])
        self.assertEqual(benchmark.discover_candidates(inventory, "vision"),
                         ["sight:vlm-a"])
        with self.assertRaises(ValueError):
            benchmark.discover_candidates({}, "text")

    def test_capability_run_records_local_content_free_jsonl(self):
        rows = [
            {"model": "primary:model-a", "workload": "lookup", "index": 0,
             "mode": "default", "success": False, "seconds": 0.1},
            {"model": "primary:model-a", "workload": "lookup", "index": 1,
             "mode": "default", "success": True, "seconds": 0.2, "tokens": 4},
        ]
        with tempfile.TemporaryDirectory() as work:
            path = Path(work) / "telemetry" / "benchmarks.jsonl"
            with patch.object(benchmark, "fetch_candidates", return_value=["primary:model-a"]), \
                    patch.object(benchmark, "benchmark", return_value=iter(rows)), \
                    contextlib.redirect_stdout(io.StringIO()) as output:
                self.assertEqual(benchmark.main([
                    "--capability", "text", "--pairs", "1", "--record", str(path)]), 0)
            lines = [json.loads(line) for line in path.read_text(encoding="utf-8").splitlines()]
            self.assertEqual(len(lines), 2)
            self.assertEqual(lines[1]["role"], "text")
            self.assertEqual(lines[1]["candidate"], "primary:model-a")
            self.assertIn("recorded_at", lines[1])
            self.assertNotIn("messages", path.read_text(encoding="utf-8"))
            self.assertEqual(path.stat().st_mode & 0o777, 0o600)
            self.assertEqual(len(output.getvalue().splitlines()), 2)

    def test_discover_prints_inventory_candidates_without_benchmarking(self):
        with patch.object(benchmark, "fetch_candidates", return_value=["edge:model-c"]), \
                patch.object(benchmark, "trial", side_effect=AssertionError("must not call model")), \
                contextlib.redirect_stdout(io.StringIO()) as output:
            self.assertEqual(benchmark.main(["--capability", "text", "--discover"]), 0)
        self.assertEqual(json.loads(output.getvalue()),
                         {"capability": "text", "candidates": ["edge:model-c"]})

    def test_candidates_do_not_duplicate_existing_channel_prefix(self):
        inventory = {"channels": [
            {"name": "vision", "capability": "vision", "models": ["vision:mlx-community/gemma-4-12B-it-4bit"]},
        ]}
        self.assertEqual(benchmark.discover_candidates(inventory, "vision"),
                         ["vision:mlx-community/gemma-4-12B-it-4bit"])
