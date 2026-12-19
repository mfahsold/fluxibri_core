import base64
import importlib.util
import json
from pathlib import Path
import struct
import threading
import unittest
import urllib.error
import urllib.request
import zlib


def _load_sand3d_module(name):
    root = Path(__file__).resolve().parents[2] / "workers" / "sand3d"
    spec = importlib.util.spec_from_file_location(f"sand3d_{name}", root / f"{name}.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


protocol = _load_sand3d_module("protocol")
sand3d_server = _load_sand3d_module("server")


def valid_png_bytes():
    def chunk(tag, body):
        return struct.pack(">I", len(body)) + tag + body + struct.pack(">I", zlib.crc32(tag + body))
    return (
        b"\x89PNG\r\n\x1a\n"
        + chunk(b"IHDR", struct.pack(">II5B", 16, 16, 8, 2, 0, 0, 0))
        + chunk(b"IDAT", zlib.compress((b"\x00" + b"\x40\x50\x60" * 16) * 16))
        + chunk(b"IEND", b"")
    )


def valid_glb_bytes(*, external=False):
    bin_chunk = struct.pack("<9f", 0.0, 0.0, 0.0, 1.0, 0.0, 0.0, 0.0, 1.0, 0.0)
    gltf = {
        "asset": {"version": "2.0"},
        "scenes": [{"nodes": [0]}],
        "nodes": [{"mesh": 0}],
        "buffers": [{"uri": "external.bin"} if external else {"byteLength": len(bin_chunk)}],
        "bufferViews": [{"buffer": 0, "byteOffset": 0, "byteLength": len(bin_chunk)}],
        "accessors": [{
            "bufferView": 0,
            "componentType": 5126,
            "count": 3,
            "type": "VEC3",
            "min": [0.0, 0.0, 0.0],
            "max": [1.0, 1.0, 0.0],
        }],
        "meshes": [{"primitives": [{"attributes": {"POSITION": 0}}]}],
    }
    json_bytes = json.dumps(gltf).encode("utf-8")
    json_bytes += b" " * (-len(json_bytes) % 4)
    bin_padded = bin_chunk + b"\x00" * (-len(bin_chunk) % 4)
    total = 12 + 8 + len(json_bytes) + 8 + len(bin_padded)
    return (
        struct.pack("<4sIII4s", b"glTF", 2, total, len(json_bytes), b"JSON")
        + json_bytes
        + struct.pack("<I4s", len(bin_padded), b"BIN\x00")
        + bin_padded
    )


def _http_json(url, payload=None):
    data = json.dumps(payload).encode("utf-8") if payload is not None else None
    headers = {"Content-Type": "application/json"} if data is not None else {}
    req = urllib.request.Request(url, data=data, headers=headers, method="POST" if data is not None else "GET")
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    try:
        with opener.open(req, timeout=5) as resp:
            return resp.status, dict(resp.headers), json.loads(resp.read())
    except urllib.error.HTTPError as err:
        with err:
            return err.code, dict(err.headers), json.loads(err.read())


class Sand3DWorkerServerTest(unittest.TestCase):
    def _start(self, *, render_fn=None, ready_fn=lambda: True, max_inflight=1):
        if render_fn is None:
            frame = protocol.pack(valid_glb_bytes(), valid_png_bytes())
            render_fn = lambda _src: frame
        server = sand3d_server.Sand3DServer(
            ("127.0.0.1", 0),
            render_fn=render_fn,
            ready_fn=ready_fn,
            max_inflight=max_inflight,
            quiet=True,
        )
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        self.addCleanup(lambda: (server.shutdown(), server.server_close(), thread.join(timeout=2)))
        port = server.server_address[1]
        return f"http://127.0.0.1:{port}"

    def test_healthz_and_models_declare_pipeline_and_capabilities(self):
        base = self._start(ready_fn=lambda: True)
        status, _, health = _http_json(base + "/healthz")
        self.assertEqual(status, 200)
        self.assertEqual(health["status"], "ok")
        self.assertTrue(health["renderer_ready"])
        self.assertEqual(health["capability"], "render3d")
        self.assertEqual(health["pipeline"]["name"], "sand3d")
        self.assertEqual(health["capabilities"]["formats"], ["glb", "png"])

        status, _, models = _http_json(base + "/v1/models")
        self.assertEqual(status, 200)
        item = models["data"][0]
        self.assertEqual(item["id"], sand3d_server.MODEL)
        self.assertEqual(item["capability"], "render3d")
        self.assertEqual(item["operations"], ["render"])

    def test_healthz_reports_degraded_when_image_missing(self):
        base = self._start(ready_fn=lambda: False)
        status, _, health = _http_json(base + "/healthz")
        self.assertEqual(status, 200)
        self.assertEqual(health["status"], "degraded")
        self.assertFalse(health["renderer_ready"])

    def test_renders_text_and_b64_source_and_validates_artifacts(self):
        seen = []
        frame = protocol.pack(valid_glb_bytes(), valid_png_bytes())

        def fake_render(source):
            seen.append(source)
            return frame

        base = self._start(render_fn=fake_render)
        status, _, body = _http_json(base + "/v1/renders", {"source": "from sand3d import *\n"})
        self.assertEqual(status, 200)
        self.assertEqual(body["pipeline"], "sand3d")
        glb = base64.b64decode(body["artifacts"]["glb_b64"], validate=True)
        png = base64.b64decode(body["artifacts"]["png_b64"], validate=True)
        protocol.validate_glb(glb)
        protocol.validate_png(png)

        encoded = base64.b64encode(b"from sand3d import box\n").decode("ascii")
        status2, _, _ = _http_json(base + "/v1/renders", {"source_b64": encoded})
        self.assertEqual(status2, 200)
        self.assertEqual(seen, [b"from sand3d import *\n", b"from sand3d import box\n"])

    def test_rejects_bad_requests_with_400(self):
        base = self._start()
        for bad in (
            {},
            {"source": "   "},
            {"source": "from sand3d import *", "source_b64": "YWJj"},
            {"source": "from sand3d import *", "model": "other"},
            {"source_b64": "not-valid-base64!!!"},
            {"source": "x" * (protocol.SOURCE_MAX + 1)},
        ):
            status, _, body = _http_json(base + "/v1/renders", bad)
            self.assertEqual(status, 400, msg=f"expected 400 for {bad!r}, got {body}")

    def test_returns_429_with_retry_after_when_busy(self):
        started = threading.Event()
        release = threading.Event()
        frame = protocol.pack(valid_glb_bytes(), valid_png_bytes())

        def slow_render(_source):
            started.set()
            release.wait(timeout=5)
            return frame

        base = self._start(render_fn=slow_render, max_inflight=1)
        first_result = {}

        def run_first():
            first_result["out"] = _http_json(base + "/v1/renders", {"source": "from sand3d import *\n"})

        worker = threading.Thread(target=run_first, daemon=True)
        worker.start()
        self.assertTrue(started.wait(timeout=3))
        status, headers, body = _http_json(base + "/v1/renders", {"source": "from sand3d import *\n"})
        release.set()
        worker.join(timeout=3)
        self.assertEqual(status, 429)
        self.assertEqual(body["error"]["type"], "capacity")
        self.assertIn("Retry-After", headers)
        self.assertEqual(first_result["out"][0], 200)

    def test_maps_timeout_to_504_and_invalid_artifacts_to_502(self):
        def timeout_render(_source):
            raise TimeoutError("exceeded")

        base_timeout = self._start(render_fn=timeout_render)
        status, _, body = _http_json(base_timeout + "/v1/renders", {"source": "from sand3d import *\n"})
        self.assertEqual(status, 504)
        self.assertEqual(body["error"]["type"], "timeout")

        # Renderer returns an unvalidated / corrupted frame (external URI GLB).
        bad_glb = valid_glb_bytes(external=True)
        bad_png = valid_png_bytes()
        bad_frame = protocol.FRAME.pack(protocol.MAGIC, len(bad_glb), len(bad_png)) + bad_glb + bad_png
        base_bad = self._start(render_fn=lambda _src: bad_frame)
        status, _, body = _http_json(base_bad + "/v1/renders", {"source": "from sand3d import *\n"})
        self.assertEqual(status, 502)
        self.assertEqual(body["error"]["type"], "render_failed")


if __name__ == "__main__":
    unittest.main()
