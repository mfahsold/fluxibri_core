import base64
import importlib.util
from io import BytesIO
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


def _load_pixelart_server():
    path = Path(__file__).resolve().parents[2] / "workers" / "pixelart" / "server.py"
    spec = importlib.util.spec_from_file_location("pixelart_worker_server", path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


pixelart_server = _load_pixelart_server()


def _png_b64(image):
    buf = BytesIO()
    image.save(buf, format="PNG")
    return base64.b64encode(buf.getvalue()).decode("ascii")


def _http_json(url, payload=None):
    data = json.dumps(payload).encode("utf-8") if payload is not None else None
    headers = {"Content-Type": "application/json"} if data is not None else {}
    req = urllib.request.Request(url, data=data, headers=headers, method="POST" if data is not None else "GET")
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    try:
        with opener.open(req, timeout=10) as resp:
            return resp.status, json.loads(resp.read())
    except urllib.error.HTTPError as err:
        with err:
            return err.code, json.loads(err.read())


class PixelArtWorkerServerTest(unittest.TestCase):
    def _start(self, *, segmenter_fn=None, xpixel=None, gradient_fallback=False):
        server = pixelart_server.PixelArtServer(
            ("127.0.0.1", 0),
            segmenter_fn=segmenter_fn,
            xpixel=xpixel,
            gradient_fallback=gradient_fallback,
            quiet=True,
        )
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        self.addCleanup(lambda: (server.shutdown(), server.server_close(), thread.join(timeout=2)))
        return f"http://127.0.0.1:{server.server_address[1]}"

    def test_models_and_healthz_declare_capabilities_and_cutout_status(self):
        base = self._start(segmenter_fn=None)
        status, models = _http_json(base + "/v1/models")
        self.assertEqual(status, 200)
        entry = models["data"][0]
        self.assertEqual(entry["id"], "pixelart-xpixel")
        self.assertEqual(entry["capability"], "image")
        self.assertEqual(entry["operations"], ["generate", "edit", "sprite-sheet"])
        self.assertEqual(entry["pipeline"]["name"], "pixelart")
        self.assertFalse(entry["capabilities"]["cutout"])
        self.assertEqual(entry["capabilities"]["cutout_sources"], ["mask"])

        status, health = _http_json(base + "/healthz")
        self.assertEqual(status, 200)
        self.assertFalse(health["segmenter"])
        self.assertFalse(health["xpixel"])
        self.assertFalse(health["capabilities"]["cutout"])

        # With a segmenter configured, cutout capability is advertised as True.
        base_seg = self._start(segmenter_fn=lambda img: Image.new("L", img.size, 255))
        _, health_seg = _http_json(base_seg + "/healthz")
        self.assertTrue(health_seg["segmenter"])
        self.assertTrue(health_seg["capabilities"]["cutout"])
        self.assertEqual(health_seg["capabilities"]["cutout_sources"], ["mask", "segmenter"])

    def test_generation_without_segmenter_or_mask_omits_cutout_layer(self):
        base = self._start(segmenter_fn=None)
        status, body = _http_json(base + "/v1/images/generations", {
            "prompt": "retro robot",
            "width": 256,
            "height": 256,
            "palette": 8,
            "target": "512x512",
            "cutout": True,
        })
        self.assertEqual(status, 200)
        self.assertEqual(body["pipeline"], "pixelart")
        self.assertNotIn("cutout_alpha", body["steps"])
        item = body["data"][0]
        self.assertNotIn("cutout_b64_json", item)
        self.assertNotIn("layers", item)
        primary = Image.open(BytesIO(base64.b64decode(item["b64_json"])))
        self.assertEqual((primary.format, primary.size, primary.mode), ("PNG", (512, 512), "RGB"))

    def test_generation_with_segmenter_emits_primary_and_rgba_cutout_layer(self):
        def fake_segmenter(img):
            mask = Image.new("L", img.size, 0)
            for x in range(10, 20):
                for y in range(10, 20):
                    mask.putpixel((x, y), 255)
            return mask

        base = self._start(segmenter_fn=fake_segmenter)
        status, body = _http_json(base + "/v1/images/generations", {
            "prompt": "pixel cat",
            "width": 256,
            "height": 256,
            "palette": 8,
            "target": "512x512",
            "cutout": True,
        })
        self.assertEqual(status, 200)
        self.assertIn("cutout_alpha", body["steps"])
        item = body["data"][0]
        self.assertIn("cutout_b64_json", item)
        self.assertEqual(item["cutout_b64_json"], item["layers"]["cutout"]["b64_json"])
        self.assertEqual(item["layers"]["cutout"]["channels"], 4)

        primary = Image.open(BytesIO(base64.b64decode(item["b64_json"])))
        cutout = Image.open(BytesIO(base64.b64decode(item["cutout_b64_json"])))
        self.assertEqual((primary.format, primary.size, primary.mode), ("PNG", (512, 512), "RGB"))
        self.assertEqual((cutout.format, cutout.size, cutout.mode), ("PNG", (512, 512), "RGBA"))
        self.assertEqual(cutout.getpixel((15, 15))[3], 255)
        self.assertEqual(cutout.getpixel((0, 0))[3], 0)

    def test_edit_endpoint_accepts_reference_and_explicit_mask(self):
        base = self._start(segmenter_fn=None)
        ref = Image.new("RGB", (64, 64), (200, 40, 20))
        mask = Image.new("L", (64, 64), 128)
        status, body = _http_json(base + "/v1/images/edits", {
            "prompt": "pixel shirt graphic",
            "width": 256,
            "height": 256,
            "palette": 4,
            "target": "512x512",
            "variation": 1,
            "cutout": True,
            "image": _png_b64(ref),
            "mask": _png_b64(mask),
        })
        self.assertEqual(status, 200)
        item = body["data"][0]
        primary = Image.open(BytesIO(base64.b64decode(item["b64_json"])))
        cutout = Image.open(BytesIO(base64.b64decode(item["layers"]["cutout"]["b64_json"])))
        self.assertEqual(primary.size, (512, 512))
        self.assertEqual(cutout.mode, "RGBA")
        self.assertEqual(cutout.getchannel("A").getextrema(), (128, 128))

    def test_xpixel_edit_preserves_canonical_rgb_and_trims_rgba_cutout(self):
        with tempfile.TemporaryDirectory(prefix="fluxibri-fake-xpixel-") as tmp:
            fake_cli = Path(tmp) / "fake_xpixel.py"
            fake_cli.write_text(
                f"#!{sys.executable}\n"
                "import sys\n"
                "from PIL import Image\n"
                "out = sys.argv[sys.argv.index('-o') + 1]\n"
                "assert sys.argv[sys.argv.index('--size') + 1] == '96'\n"
                "assert sys.argv[sys.argv.index('--outline') + 1] == '1'\n"
                "assert '--pixel-perfect' in sys.argv\n"
                "img = Image.new('RGBA', (64, 42), (0, 0, 0, 0))\n"
                "for x in range(16, 48):\n"
                "    for y in range(10, 32):\n"
                "        img.putpixel((x, y), (30, 180, 90, 255))\n"
                "img.save(out, format='PNG')\n",
                encoding="utf-8",
            )
            fake_cli.chmod(fake_cli.stat().st_mode | stat.S_IXUSR)
            base = self._start(xpixel=fake_cli, gradient_fallback=True)
            _, health = _http_json(base + "/healthz")
            self.assertTrue(health["xpixel"])
            self.assertTrue(health["capabilities"]["cutout"])
            self.assertIn("xpixel", health["capabilities"]["cutout_sources"])

            ref = Image.new("RGB", (64, 64), (10, 20, 30))
            status, body = _http_json(base + "/v1/images/edits", {
                "prompt": "pixel mascot",
                "width": 256,
                "height": 256,
                "palette": 8,
                "target": "512x512",
                "variation": 2,
                "native_size": 96,
                "outline": 1,
                "pixel_perfect": True,
                "cutout": True,
                "image": _png_b64(ref),
            })
            self.assertEqual(status, 200)
            self.assertEqual(body["source"], "xpixel")
            self.assertIn("cutout_trim", body["steps"])
            item = body["data"][0]
            primary = Image.open(BytesIO(base64.b64decode(item["b64_json"])))
            cutout = Image.open(BytesIO(base64.b64decode(item["cutout_b64_json"])))
            self.assertEqual((primary.size, primary.mode), ((512, 512), "RGB"))
            # Background outside the sprite is composited to opaque white on the primary layer.
            self.assertEqual(primary.getpixel((0, 0)), (255, 255, 255))
            # Cutout is trimmed to the visible non-transparent sprite bounds.
            self.assertEqual(cutout.mode, "RGBA")
            self.assertLess(cutout.width, 512)
            self.assertLess(cutout.height, 512)
            self.assertEqual(item["cutout_b64_json"], item["layers"]["cutout"]["b64_json"])

    def test_canvas_upscale_for_non_multiple_target_and_rejects_bad_target(self):
        base = self._start()
        status, body = _http_json(base + "/v1/images/generations", {
            "prompt": "centered canvas",
            "width": 256,
            "height": 256,
            "target": "768x768",
        })
        self.assertEqual(status, 200)
        primary = Image.open(BytesIO(base64.b64decode(body["data"][0]["b64_json"])))
        self.assertEqual(primary.size, (768, 768))

        status, err = _http_json(base + "/v1/images/generations", {
            "prompt": "bad target",
            "width": 256,
            "height": 256,
            "target": "500x500",
        })
        self.assertEqual(status, 400)
        self.assertIn("multiples of 16", err["error"]["message"])

    def test_xpixel_segmenter_refines_alpha_and_explicit_mask_takes_precedence(self):
        with tempfile.TemporaryDirectory(prefix="fluxibri-fake-xpixel-") as tmp:
            cli = Path(tmp) / "fake_xpixel.py"
            cli.write_text(
                f"#!{sys.executable}\n"
                "import sys\n"
                "from PIL import Image, ImageDraw\n"
                "img = Image.new('RGBA', (64, 64), (0, 0, 0, 0))\n"
                "ImageDraw.Draw(img).rectangle((16, 16, 47, 47), fill=(20, 180, 90, 255))\n"
                "img.save(sys.argv[sys.argv.index('-o') + 1], format='PNG')\n",
                encoding="utf-8",
            )
            cli.chmod(cli.stat().st_mode | stat.S_IXUSR)
            calls = []
            failures = []

            def segmenter(image):
                calls.append(image.size)
                if failures:
                    raise RuntimeError("segmentation unavailable")
                mask = Image.new("L", image.size, 0)
                # Include transparent XPixel background to verify it stays transparent.
                for x in range(image.width // 2):
                    for y in range(image.height):
                        mask.putpixel((x, y), 255)
                return mask

            base = self._start(segmenter_fn=segmenter, xpixel=cli)
            payload = {
                "prompt": "pixel mascot", "width": 256, "height": 256,
                "target": "256x256", "cutout": True,
                "image": _png_b64(Image.new("RGB", (64, 64), (10, 20, 30))),
            }
            status, body = _http_json(base + "/v1/images/edits", payload)
            self.assertEqual(status, 200)
            self.assertEqual(calls, [(64, 64)])
            self.assertIn("cutout_alpha", body["steps"])
            cutout = Image.open(BytesIO(base64.b64decode(body["data"][0]["cutout_b64_json"])))
            self.assertEqual(cutout.size, (64, 128))
            self.assertEqual(cutout.getchannel("A").getextrema(), (255, 255))

            payload["mask"] = _png_b64(Image.new("L", (64, 64), 128))
            status, body = _http_json(base + "/v1/images/edits", payload)
            self.assertEqual(status, 200)
            self.assertEqual(len(calls), 1, "explicit mask must bypass the segmenter")
            cutout = Image.open(BytesIO(base64.b64decode(body["data"][0]["cutout_b64_json"])))
            self.assertEqual(cutout.size, (128, 128))
            self.assertEqual(cutout.getchannel("A").getextrema(), (128, 128))

            del payload["mask"]
            failures.append(True)
            status, body = _http_json(base + "/v1/images/edits", payload)
            self.assertEqual(status, 502)
            self.assertEqual(body["error"]["message"], "Render failed.")
            failures.clear()
            status, body = _http_json(base + "/v1/images/edits", payload)
            self.assertEqual(status, 200)
            self.assertIn("cutout_b64_json", body["data"][0])

    def test_xpixel_opaque_gradient_fallback_and_unsuitable_retry(self):
        with tempfile.TemporaryDirectory(prefix="fluxibri-fake-xpixel-") as tmp:
            cli = Path(tmp) / "fake_xpixel.py"
            cli.write_text(
                f"#!{sys.executable}\n"
                "import sys\n"
                "from PIL import Image, ImageDraw\n"
                "seed = sys.argv[sys.argv.index('--seed') + 1]\n"
                "a = 0 if seed in ('3', '4') else 255\n"
                "img = Image.new('RGBA', (64, 64))\n"
                "for y in range(64):\n"
                "    for x in range(64):\n"
                "        v = 205 + x // 4 + y // 6\n"
                "        img.putpixel((x, y), (v, v, v, a))\n"
                "if seed not in ('2', '4'):\n"
                "    ImageDraw.Draw(img).ellipse((15, 15, 48, 48), fill=(20, 80, 120, a))\n"
                "img.save(sys.argv[sys.argv.index('-o') + 1], format='PNG')\n",
                encoding="utf-8",
            )
            cli.chmod(cli.stat().st_mode | stat.S_IXUSR)
            base = self._start(xpixel=cli, gradient_fallback=True)
            _, health = _http_json(base + "/healthz")
            self.assertTrue(health["capabilities"]["gradient_fallback"])
            payload = {
                "prompt": "pixel mascot", "width": 256, "height": 256,
                "target": "256x256", "cutout": True, "seed": 1,
                "image": _png_b64(Image.new("RGB", (64, 64), (10, 20, 30))),
            }
            status, body = _http_json(base + "/v1/images/edits", payload)
            self.assertEqual(status, 200)
            self.assertIn("cutout_alpha", body["steps"])
            cutout = Image.open(BytesIO(base64.b64decode(body["data"][0]["cutout_b64_json"])))
            self.assertEqual(cutout.getchannel("A").getextrema(), (0, 255))
            self.assertEqual(cutout.getpixel((0, 0))[3], 0)
            payload["seed"] = 2
            status, _ = _http_json(base + "/v1/images/edits", payload)
            self.assertEqual(status, 502)
            payload["seed"] = 1
            self.assertEqual(_http_json(base + "/v1/images/edits", payload)[0], 200)
            payload["seed"] = 3
            status, body = _http_json(base + "/v1/images/edits", payload)
            self.assertEqual(status, 200)
            cutout = Image.open(BytesIO(base64.b64decode(body["data"][0]["cutout_b64_json"])))
            primary = Image.open(BytesIO(base64.b64decode(body["data"][0]["b64_json"])))
            self.assertEqual(cutout.getchannel("A").getextrema(), (0, 255))
            self.assertEqual(cutout.getpixel((0, 0))[3], 0)
            self.assertEqual(primary.getpixel((0, 0)), (255, 255, 255))
            self.assertNotEqual(primary.getpixel((128, 128)), (255, 255, 255))
            payload["seed"] = 4
            self.assertEqual(_http_json(base + "/v1/images/edits", payload)[0], 502)
            payload["seed"] = 3
            self.assertEqual(_http_json(base + "/v1/images/edits", payload)[0], 200)

    def test_xpixel_empty_alpha_uses_mask_or_segmenter_before_gradient(self):
        with tempfile.TemporaryDirectory(prefix="fluxibri-fake-xpixel-") as tmp:
            cli = Path(tmp) / "fake_xpixel.py"
            cli.write_text(
                f"#!{sys.executable}\n"
                "import sys\n"
                "from PIL import Image\n"
                "Image.new('RGBA', (64, 64), (20, 80, 120, 0)).save(\n"
                "    sys.argv[sys.argv.index('-o') + 1], format='PNG')\n",
                encoding="utf-8",
            )
            cli.chmod(cli.stat().st_mode | stat.S_IXUSR)
            calls = []
            def segmenter(image):
                calls.append(image.size)
                return Image.new("L", image.size, 128)

            base = self._start(xpixel=cli, segmenter_fn=segmenter, gradient_fallback=True)
            payload = {
                "prompt": "pixel mascot", "width": 256, "height": 256,
                "target": "256x256", "cutout": True,
                "image": _png_b64(Image.new("RGB", (64, 64), (10, 20, 30))),
            }
            status, body = _http_json(base + "/v1/images/edits", payload)
            self.assertEqual(status, 200)
            self.assertEqual(calls, [(64, 64)])
            cutout = Image.open(BytesIO(base64.b64decode(body["data"][0]["cutout_b64_json"])))
            self.assertEqual(cutout.getchannel("A").getextrema(), (128, 128))
            primary = Image.open(BytesIO(base64.b64decode(body["data"][0]["b64_json"])))
            self.assertNotEqual(primary.getpixel((128, 128)), (255, 255, 255))
            payload["mask"] = _png_b64(Image.new("L", (64, 64), 64))
            status, body = _http_json(base + "/v1/images/edits", payload)
            self.assertEqual(status, 200)
            self.assertEqual(calls, [(64, 64)])
            cutout = Image.open(BytesIO(base64.b64decode(body["data"][0]["cutout_b64_json"])))
            self.assertEqual(cutout.getchannel("A").getextrema(), (64, 64))
            payload["mask"] = _png_b64(Image.new("L", (64, 64), 0))
            self.assertEqual(_http_json(base + "/v1/images/edits", payload)[0], 502)
            payload["mask"] = _png_b64(Image.new("L", (64, 64), 64))
            self.assertEqual(_http_json(base + "/v1/images/edits", payload)[0], 200)

    def test_xpixel_refined_mask_tracks_nonuniform_exact_upscale(self):
        with tempfile.TemporaryDirectory(prefix="fluxibri-fake-xpixel-") as tmp:
            cli = Path(tmp) / "fake_xpixel.py"
            cli.write_text(
                f"#!{sys.executable}\n"
                "import sys\n"
                "from PIL import Image\n"
                "Image.new('RGBA', (64, 32), (20, 80, 120, 255)).save(\n"
                "    sys.argv[sys.argv.index('-o') + 1], format='PNG')\n",
                encoding="utf-8",
            )
            cli.chmod(cli.stat().st_mode | stat.S_IXUSR)

            def half_mask(image):
                mask = Image.new("L", image.size, 0)
                for y in range(image.height // 2):
                    for x in range(image.width):
                        mask.putpixel((x, y), 255)
                return mask

            base = self._start(xpixel=cli, segmenter_fn=half_mask)
            status, body = _http_json(base + "/v1/images/edits", {
                "prompt": "wide sprite", "width": 256, "height": 256,
                "target": "256x256", "cutout": True,
                "image": _png_b64(Image.new("RGB", (64, 32), (20, 30, 40))),
            })
            self.assertEqual(status, 200)
            cutout = Image.open(BytesIO(base64.b64decode(body["data"][0]["cutout_b64_json"])))
            self.assertEqual(cutout.size, (256, 128))


if __name__ == "__main__":
    unittest.main()
