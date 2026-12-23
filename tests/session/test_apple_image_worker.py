import base64
from io import BytesIO
import importlib.util
import json
from pathlib import Path
import stat
import sys
import tempfile
import threading
import unittest
import urllib.error
import urllib.request

from PIL import Image

ROOT = Path(__file__).resolve().parents[2]
path = ROOT / "workers/apple-image/server.py"
spec = importlib.util.spec_from_file_location("apple_image_worker_server", path)
apple_server = importlib.util.module_from_spec(spec)
spec.loader.exec_module(apple_server)


def _http_json(url, payload=None):
    data = json.dumps(payload).encode() if payload is not None else None
    headers = {"Content-Type": "application/json"} if data is not None else {}
    request = urllib.request.Request(url, data=data, headers=headers,
                                     method="POST" if data is not None else "GET")
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    try:
        with opener.open(request, timeout=10) as response:
            return response.status, json.loads(response.read())
    except urllib.error.HTTPError as error:
        with error:
            return error.code, json.loads(error.read())


class AppleImageWorkerTest(unittest.TestCase):
    def test_quality_parameters_reach_mflux_and_limits_are_enforced(self):
        with tempfile.TemporaryDirectory(prefix="fluxibri-fake-mflux-") as tmp:
            folder = Path(tmp)
            args_file = folder / "args.json"
            script = folder / "fake_mflux.py"
            script.write_text(
                f"#!{sys.executable}\n"
                "import json, sys\n"
                "from PIL import Image\n"
                f"open({str(args_file)!r}, 'w').write(json.dumps(sys.argv[1:]))\n"
                "output = sys.argv[sys.argv.index('--output') + 1]\n"
                "Image.new('RGB', (16, 16), (20, 30, 40)).save(output, format='PNG')\n",
                encoding="utf-8",
            )
            script.chmod(script.stat().st_mode | stat.S_IXUSR)
            model = folder / "model"
            model.mkdir()
            original = apple_server.COMMANDS
            apple_server.COMMANDS = {"generate": str(script), "edit": str(script)}
            self.addCleanup(setattr, apple_server, "COMMANDS", original)
            server = apple_server.HTTPServer(("127.0.0.1", 0), apple_server.Handler)
            server.model = model.resolve()
            server.model_name = "flux2-klein-4b"
            server.max_edge = 1024
            server.max_reference_edge = 1024
            server.max_request_bytes = 8 * 1024 * 1024
            server.steps = 8
            server.guidance = 4.5
            server.low_ram = False
            thread = threading.Thread(target=server.serve_forever, daemon=True)
            thread.start()
            self.addCleanup(lambda: (server.shutdown(), server.server_close(), thread.join(timeout=2)))
            base = f"http://127.0.0.1:{server.server_address[1]}"
            status, health = _http_json(base + "/healthz")
            self.assertEqual(status, 200)
            self.assertEqual((health["steps"], health["guidance"], health["low_ram"]),
                             (8, 4.5, False))
            status, body = _http_json(base + "/v1/images/generations", {
                "prompt": "a detailed scene", "width": 512, "height": 512,
            })
            self.assertEqual(status, 200, body)
            self.assertEqual(body["model"], "flux2-klein-4b")
            image = Image.open(BytesIO(base64.b64decode(body["data"][0]["b64_json"])))
            self.assertEqual(image.size, (16, 16))
            args = json.loads(args_file.read_text())
            self.assertEqual(args[args.index("--steps") + 1], "8")
            self.assertEqual(args[args.index("--guidance") + 1], "4.5")
            self.assertNotIn("--low-ram", args)
            status, error = _http_json(base + "/v1/images/generations", {
                "prompt": "too large", "width": 1040, "height": 1040,
            })
            self.assertEqual(status, 400)
            self.assertEqual(error["error"]["code"], "invalid_request")


if __name__ == "__main__":
    unittest.main()
