import io
import json
from pathlib import Path
import subprocess
import struct
import sys
import tempfile
import unittest
from unittest import mock
import urllib.error
import zlib

from fluxibri.model3d import Model3DTasks
from harness.model3d import Model3DRunner, check_render, inference, route_message


def png_fixture():
    def chunk(name, body):
        return struct.pack(">I", len(body)) + name + body + struct.pack(">I", zlib.crc32(name + body))
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">II5B", 32, 32, 8, 2, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress((b"\0" + b"\x60\x60\x60" * 32) * 32)) + chunk(b"IEND", b""))


def glb_fixture(folder, *, external=False):
    document = {"asset": {"version": "2.0"}, "meshes": [{"primitives": [{"attributes": {"POSITION": 0}}]}],
                "buffers": [{"uri": "external.bin"} if external else {"byteLength": 12}]}
    data = json.dumps(document).encode()
    data += b" " * (-len(data) % 4)
    (folder / "model.glb").write_bytes(struct.pack("<4sIII4s", b"glTF", 2, 20 + len(data), len(data), b"JSON") + data)
    (folder / "preview.png").write_bytes(png_fixture())


class FixtureRunner(Model3DRunner):
    def __init__(self, path):
        super().__init__(path, "http://127.0.0.1:8091", {"model": "dust:test", "renderer": ["/renderer"]})
        self.inferences = 0
        self.renders = 0

    def render_grant(self, task):
        return True

    def run_child(self, args, task, directory, timeout):
        if args[0] == "/renderer":
            self.renders += 1
            if self.renders == 1:
                return 1
            glb_fixture(Path(args[2]))
        else:
            self.inferences += 1
            Path(args[-1]).write_text(json.dumps({"source": "from sand3d import *\n", "model": "dust:test"}))
        return 0


class Model3DTaskTest(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.path = Path(directory.name)
        self.queue = Model3DTasks(self.path)

    def test_attachment_owned_before_ack_and_duplicate_submission_survives_restart(self):
        image = self.path / "picture.png"
        image.write_bytes(png_fixture())
        first = self.queue.create("A 40 mm box", str(image), "request-1")
        self.assertTrue(first["reference_attached"])
        image.unlink()
        restored = Model3DTasks(self.path)
        repeated = restored.create("A 40 mm box", str(image), "request-1")
        self.assertEqual(first["id"], repeated["id"])
        row = restored.read(first["id"])
        self.assertTrue((restored.directory(first["id"]) / row["reference"]).is_file())
        with self.assertRaises(ValueError):
            restored.create("A 50 mm box", str(image), "request-1")

    def test_cancelled_attempt_cannot_publish_after_retry(self):
        task_id = self.queue.create("A box")["id"]
        attempt = self.queue.claim(task_id)["attempt"]
        self.queue.change(task_id, "cancel")
        self.queue.change(task_id, "retry")
        self.assertFalse(self.queue.advance(task_id, attempt, "finished"))
        self.assertEqual(self.queue.read(task_id)["state"], "queued")

    def test_stage_time_tracks_transition_and_not_polling_or_sharing(self):
        with mock.patch("fluxibri.model3d.time.time", return_value=100):
            queued = self.queue.create("A box")
            task_id = queued["id"]
            claimed = self.queue.claim(task_id)
        self.assertEqual(queued["state_since"], 100)
        self.assertFalse(queued["reference_attached"])
        with mock.patch("fluxibri.model3d.time.time", return_value=125):
            self.queue.advance(task_id, claimed["attempt"], "generating")
        with mock.patch("fluxibri.model3d.time.time", return_value=150):
            self.queue.advance(task_id, claimed["attempt"], "generating")
            self.queue.change(task_id, "share", True)
        row = self.queue.read(task_id)
        self.assertEqual(self.queue.public(row)["state_since"], 125)
        self.assertNotIn("reference_attached", self.queue.public(row, shared_only=True))

    def test_energy_reservation_and_worker_capacity_have_different_status(self):
        self.assertEqual(route_message("power_busy")[0], "waiting_for_power")
        self.assertEqual(route_message("capacity")[0], "waiting_for_worker")
        self.assertNotEqual(route_message("capacity")[1], route_message("upstream")[1])

    def test_busy_and_context_unavailable_wait_for_worker_not_unreachable(self):
        for error in ("busy", "context_unavailable"):
            state, message = route_message(error)
            self.assertEqual(state, "waiting_for_worker")
            self.assertEqual(message, route_message("capacity")[1])

    def test_model_loading_waits_for_worker_with_a_starting_message(self):
        state, message = route_message("model_loading")
        self.assertEqual(state, "waiting_for_worker")
        self.assertIn("starting on demand", message)
        self.assertNotEqual(message, route_message("upstream")[1])

    def test_incomplete_stream_and_token_limit_have_distinct_errors(self):
        frame = b'data: {"model":"test","choices":[{"finish_reason":"length"}]}\n'
        for body, message in ((frame + b"data: [DONE]\n", "token limit"),
                              (frame, "connection ended")):
            with self.subTest(message=message):
                response = io.BytesIO(body)
                response.headers = {"X-Fluxibri-Channel": "dust"}
                with mock.patch("harness.model3d.local_http") as opener:
                    opener.return_value.open.return_value = response
                    with self.assertRaisesRegex(ValueError, message):
                        inference("http://127.0.0.1:8091", "dust:test", 1024, "A box", None)

    def test_inference_requests_the_full_3d_budget(self):
        frames = [
            {"model": "test", "choices": [{"delta": {"content": "from sand3d import *\n"}}]},
            *({"choices": [{"delta": {"content": "# Part detail\n"}}]} for _ in range(1200)),
            {"choices": [{"finish_reason": "stop"}]},
        ]
        events = b"".join(b"data: " + json.dumps(frame).encode() + b"\n" for frame in frames)
        response = io.BytesIO(events + b"data: [DONE]\n")
        response.headers = {"X-Fluxibri-Channel": "dust"}
        with mock.patch("harness.model3d.local_http") as opener:
            open_request = opener.return_value.open
            open_request.return_value = response
            result = inference("http://127.0.0.1:8091", "dust:test", 3072, "A box", None, timeout_s=510)
        request = open_request.call_args.args[0]
        self.assertEqual(open_request.call_args.kwargs["timeout"], 510)
        self.assertEqual(json.loads(request.data)["max_tokens"], 3072)
        self.assertEqual(result["source"].count("# Part detail"), 1200)

    def test_connect_timeout_is_not_reported_as_an_unavailable_gate(self):
        with mock.patch("harness.model3d.local_http") as opener:
            opener.return_value.open.side_effect = urllib.error.URLError(TimeoutError())
            with self.assertRaises(TimeoutError):
                inference("http://127.0.0.1:8091", "dust:test", 3072, "A box", None)

    def test_inference_timeout_stops_without_publishing_source(self):
        task_id = self.queue.create("A box")["id"]
        runner = Model3DRunner(self.path, "http://127.0.0.1:8091",
                               {"model": "dust:test", "max_tokens": 3072, "inference_timeout_s": 510})

        def expire(args, task, directory, seconds):
            self.assertEqual(seconds, 510)
            request = json.loads(Path(args[-2]).read_text())
            self.assertEqual(request["timeout_s"], 510)
            self.assertEqual(request["max_tokens"], 3072)
            Path(args[-1]).write_text(json.dumps({"source": "from sand3d import *\n"}))
            raise TimeoutError

        with mock.patch.object(runner, "run_child", side_effect=expire) as child:
            self.assertTrue(runner.run_one(lambda *a, **k: None))
            self.assertFalse(runner.run_one(lambda *a, **k: None))
        child.assert_called_once()
        result = self.queue.public(self.queue.read(task_id))
        self.assertEqual(result["state"], "failed")
        self.assertIn("did not finish in time", result["error"])
        self.assertEqual(result["artifacts"], [])

    def test_cancel_stops_the_running_3d_child(self):
        task_id = self.queue.create("A box")["id"]
        claimed = self.queue.claim(task_id)
        runner = Model3DRunner(self.path, "http://127.0.0.1:8091", {"model": "dust:test"})
        running = []
        popen = subprocess.Popen

        def start_then_cancel(*args, **kwargs):
            child = popen(*args, **kwargs)
            running.append(child)
            self.queue.change(task_id, "cancel")
            return child

        with mock.patch("harness.model3d.subprocess.Popen", side_effect=start_then_cancel):
            result = runner.run_child([sys.executable, "-c", "import time; time.sleep(60)"],
                                      claimed, self.path, runner.inference_timeout_s)
        self.assertIsNone(result)
        self.assertIsNotNone(running[0].poll())
        self.assertEqual(self.queue.read(task_id)["state"], "cancelled")

    def test_failed_render_reuses_source_and_publishes_one_shared_export(self):
        task_id = self.queue.create("A box")["id"]
        runner = FixtureRunner(self.path)
        self.assertTrue(runner.run_one(lambda *a, **k: None))
        self.assertEqual(self.queue.read(task_id)["state"], "failed")
        self.assertEqual([a["id"] for a in self.queue.public(self.queue.read(task_id))["artifacts"]], ["source"])
        self.queue.change(task_id, "retry")
        self.assertTrue(runner.run_one(lambda *a, **k: None))
        self.assertFalse(runner.run_one(lambda *a, **k: None))
        self.assertEqual((runner.inferences, runner.renders), (1, 2))
        self.assertEqual(self.queue.read(task_id)["state"], "finished")
        with self.assertRaises(KeyError):
            self.queue.artifact(task_id, "model", 0, shared_only=True)
        self.queue.change(task_id, "share", True)
        result = self.queue.artifact(task_id, "model", 0, shared_only=True)
        self.assertEqual(result["mime"], "model/gltf-binary")
        self.assertIsNone(result["next_offset"])
        self.queue.change(task_id, "share", False)
        with self.assertRaises(KeyError):
            self.queue.artifact(task_id, "model", 0, shared_only=True)

    def test_renderer_rejects_external_resources(self):
        glb_fixture(self.path, external=True)
        with self.assertRaisesRegex(ValueError, "own resources"):
            check_render(self.path)


class HttpRenderWorkerRunner(Model3DRunner):
    def __init__(self, path, renderer_url):
        super().__init__(path, "http://127.0.0.1:8091", {"model": "dust:test", "renderer_url": renderer_url})
        self.inferences = 0

    def render_grant(self, task):
        return True

    def run_child(self, args, task, directory, timeout):
        if "--render-http" in args:
            return super().run_child(args, task, directory, timeout)
        self.inferences += 1
        Path(args[-1]).write_text(json.dumps({"source": "from sand3d import *\n", "model": "dust:test"}))
        return 0


class Model3DHttpRendererTest(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.path = Path(directory.name)
        self.queue = Model3DTasks(self.path)

    def _start_worker(self, *, render_fn=None, max_inflight=1):
        from tests.session.test_sand3d_worker import protocol, sand3d_server, valid_glb_bytes, valid_png_bytes
        import threading
        if render_fn is None:
            frame = protocol.pack(valid_glb_bytes(), valid_png_bytes())
            render_fn = lambda _src: frame
        server = sand3d_server.Sand3DServer(
            ("127.0.0.1", 0), render_fn=render_fn, ready_fn=lambda: True,
            max_inflight=max_inflight, quiet=True,
        )
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        self.addCleanup(lambda: (server.shutdown(), server.server_close(), thread.join(timeout=2)))
        return f"http://127.0.0.1:{server.server_address[1]}"

    def test_http_renderer_publishes_verified_artifacts_and_describes_pipeline(self):
        url = self._start_worker()
        task_id = self.queue.create("A 40 mm box")["id"]
        runner = HttpRenderWorkerRunner(self.path, url)
        self.assertEqual(runner.pipeline.describe(),
                         {"name": "model3d", "steps": ["source", "render", "validate", "publish"]})
        self.assertTrue(runner.run_one(lambda *a, **k: None))
        row = self.queue.read(task_id)
        self.assertEqual(row["state"], "finished")
        self.assertEqual(runner.inferences, 1)
        artifacts = {a["id"] for a in self.queue.public(row)["artifacts"]}
        self.assertEqual(artifacts, {"source", "model", "preview"})

    def test_http_renderer_busy_defers_and_reuses_source_on_retry(self):
        from http.server import BaseHTTPRequestHandler, HTTPServer
        import threading
        from tests.session.test_sand3d_worker import valid_glb_bytes, valid_png_bytes
        import base64

        calls = {"n": 0}
        glb_b64 = base64.b64encode(valid_glb_bytes()).decode("ascii")
        png_b64 = base64.b64encode(valid_png_bytes()).decode("ascii")

        class FlakyHandler(BaseHTTPRequestHandler):
            def log_message(self, *args):
                pass

            def do_POST(self):
                size = int(self.headers.get("Content-Length", "0"))
                self.rfile.read(size)
                calls["n"] += 1
                if calls["n"] == 1:
                    body = json.dumps({"error": {"type": "capacity", "message": "busy"}}).encode()
                    self.send_response(429)
                    self.send_header("Content-Type", "application/json")
                    self.send_header("Retry-After", "1")
                    self.send_header("Content-Length", str(len(body)))
                    self.end_headers()
                    self.wfile.write(body)
                    return
                body = json.dumps({"model": "sand3d-blender", "artifacts": {
                    "glb_b64": glb_b64, "png_b64": png_b64,
                }}).encode()
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)

        server = HTTPServer(("127.0.0.1", 0), FlakyHandler)
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        self.addCleanup(lambda: (server.shutdown(), server.server_close(), thread.join(timeout=2)))
        url = f"http://127.0.0.1:{server.server_address[1]}"

        task_id = self.queue.create("A box")["id"]
        runner = HttpRenderWorkerRunner(self.path, url)
        self.assertTrue(runner.run_one(lambda *a, **k: None))
        row = self.queue.read(task_id)
        self.assertEqual(row["state"], "waiting_for_worker")
        self.assertIsNotNone(row.get("retry_at"))
        # Simulate retry window elapsed
        with mock.patch("fluxibri.model3d.time.time", return_value=row["retry_at"] + 5):
            self.assertTrue(runner.run_one(lambda *a, **k: None))
        self.assertEqual(self.queue.read(task_id)["state"], "finished")
        self.assertEqual(runner.inferences, 1)
        self.assertEqual(calls["n"], 2)

    def test_http_renderer_502_fails_task_preserving_source(self):
        def failing(_source):
            raise RuntimeError("boom")

        url = self._start_worker(render_fn=failing)
        task_id = self.queue.create("A box")["id"]
        runner = HttpRenderWorkerRunner(self.path, url)
        self.assertTrue(runner.run_one(lambda *a, **k: None))
        row = self.queue.read(task_id)
        self.assertEqual(row["state"], "failed")
        self.assertEqual([a["id"] for a in self.queue.public(row)["artifacts"]], ["source"])

    def test_config_validates_renderer_url_and_exclusivity(self):
        from fluxibri.config import ConfigError, default_config, validate

        cfg = default_config()
        cfg["model3d"] = {"model": "dust:test", "renderer_url": "http://127.0.0.1:8097"}
        validate(cfg)

        cfg["model3d"] = {"model": "dust:test", "renderer_url": "https://example.com:8097"}
        with self.assertRaises(ConfigError):
            validate(cfg)

        cfg["model3d"] = {
            "model": "dust:test",
            "renderer": ["/usr/bin/true"],
            "renderer_url": "http://127.0.0.1:8097",
        }
        with self.assertRaises(ConfigError):
            validate(cfg)
