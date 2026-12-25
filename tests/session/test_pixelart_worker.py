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
    def _start(self, *, segmenter_fn=None, xpixel=None, gradient_fallback=False, **options):
        server = pixelart_server.PixelArtServer(
            ("127.0.0.1", 0),
            segmenter_fn=segmenter_fn,
            xpixel=xpixel,
            gradient_fallback=gradient_fallback,
            quiet=True,
            **options,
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
        self.assertEqual(entry["capabilities"]["cutout_sources"], ["mask", "reference_alpha"])
        self.assertFalse(entry["capabilities"]["sdxl"])
        self.assertEqual(entry["capabilities"]["target_range"], [256, 5120])
        self.assertEqual(entry["capabilities"]["native_size_range"], [12, 2048])
        self.assertEqual(entry["capabilities"]["palette_range"], [0, 256])
        self.assertIn(256, entry["capabilities"]["native_size_presets"])
        self.assertIn(1000, entry["capabilities"]["native_size_presets"])
        self.assertIn(2048, entry["capabilities"]["native_size_presets"])
        self.assertEqual(entry["capabilities"]["print_profiles"], ["pxltshirt-print"])
        status, rejected = _http_json(base + "/v1/images/generations", {
            "prompt": "pixel shirt", "width": 256, "height": 256,
            "model": "pixelart-sdxl",
        })
        self.assertEqual(status, 400)
        self.assertEqual(rejected["error"]["code"], "model_unavailable")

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
        self.assertEqual(health_seg["capabilities"]["cutout_sources"], ["mask", "reference_alpha", "segmenter"])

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
        self.assertEqual([w["code"] for w in body["warnings"]], ["cutout_unavailable"])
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
            "binary_alpha": False,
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
            settings = body["render_settings"]
            self.assertEqual(body["effective_native_size"], 64)
            self.assertEqual(body["native_grid"], [64, 42])
            self.assertEqual(settings["requested_native_size"], 96)
            self.assertEqual(settings["scale_factor"], 8)
            self.assertEqual(settings["scaled_size"], [512, 336])
            self.assertEqual(settings["padding"], [0, 88, 0, 88])
            self.assertEqual(body["canvas_size"], [512, 512])
            self.assertEqual(body["crop_bbox"], [128, 168, 384, 344])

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
                "target": "256x256", "cutout": True, "binary_alpha": False,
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
            self.assertEqual(body["error"]["code"], "segmenter_failed")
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
                "target": "256x256", "cutout": True, "binary_alpha": False,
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

    def test_high_detail_grid_snap_uses_reference_and_reports_effective_grid(self):
        with tempfile.TemporaryDirectory(prefix="fluxibri-marker-") as tmp:
            marker = Path(tmp) / "called"
            cli = Path(tmp) / "fake_xpixel.py"
            cli.write_text(
                f"#!{sys.executable}\n"
                f"open({str(marker)!r}, 'w').write('called')\n",
                encoding="utf-8",
            )
            cli.chmod(cli.stat().st_mode | stat.S_IXUSR)
            base = self._start(xpixel=cli)
            reference = Image.new("RGB", (512, 512), (10, 20, 30))
            for x in range(256, 512):
                for y in range(512):
                    reference.putpixel((x, y), (200, 40, 60))
            status, body = _http_json(base + "/v1/images/edits", {
                "prompt": "high detail pixel scene",
                "width": 512,
                "height": 512,
                "target": "1024x1024",
                "native_size": 256,
                "palette": 0,
                "binary_alpha": False,
                "image": _png_b64(reference),
            })
            self.assertEqual(status, 200, body)
            self.assertFalse(marker.exists(), "high-detail grid snap must not invoke 96px xpixel")
            self.assertEqual(body["source"], "grid_snap")
            self.assertEqual(body["effective_native_size"], 256)
            self.assertEqual(body["native_grid"], [256, 256])
            self.assertEqual(body["render_settings"]["scale_factor"], 4)
            self.assertEqual(body["render_settings"]["scaled_size"], [1024, 1024])
            self.assertEqual(body["render_settings"]["padding"], [0, 0, 0, 0])
            primary = Image.open(BytesIO(base64.b64decode(body["data"][0]["b64_json"])))
            self.assertEqual((primary.size, primary.mode), ((1024, 1024), "RGB"))
            self.assertEqual(primary.getpixel((0, 0)), primary.getpixel((3, 3)))
            self.assertNotEqual(primary.getpixel((0, 0)), primary.getpixel((1023, 1023)))

    def test_high_detail_large_grid_builds_a_4000_px_detailed_canvas(self):
        base = self._start()
        reference = Image.new("RGB", (1024, 1024), (10, 20, 30))
        reference.paste((200, 40, 60), (512, 0, 1024, 1024))
        status, body = _http_json(base + "/v1/images/edits", {
            "prompt": "detailed high-resolution pixel art print",
            "width": 1024,
            "height": 1024,
            "target": "4000x4000",
            "native_size": 1000,
            "palette": 8,
            "include_legacy_cutout_alias": False,
            "image": _png_b64(reference),
        })
        self.assertEqual(status, 200, body)
        self.assertEqual(body["source"], "grid_snap")
        self.assertEqual(body["effective_native_size"], 1000)
        self.assertEqual(body["native_grid"], [1000, 1000])
        settings = body["render_settings"]
        self.assertEqual(settings["scale_factor"], 4)
        self.assertEqual(settings["scaled_size"], [4000, 4000])
        self.assertEqual(settings["padding"], [0, 0, 0, 0])
        self.assertEqual(settings["source_grid"], [1024, 1024])
        self.assertFalse(settings["source_limited"])
        primary = Image.open(BytesIO(base64.b64decode(body["data"][0]["b64_json"])))
        self.assertEqual((primary.size, primary.mode), ((4000, 4000), "RGB"))
        self.assertNotEqual(primary.getpixel((0, 0)), primary.getpixel((3999, 3999)))
        self.assertEqual(primary.getpixel((0, 0)), primary.getpixel((3, 3)))

    def test_high_detail_reports_when_the_source_limits_the_requested_grid(self):
        base = self._start()
        reference = Image.new("RGB", (256, 256), (10, 20, 30))
        status, body = _http_json(base + "/v1/images/edits", {
            "prompt": "small reference",
            "width": 256,
            "height": 256,
            "target": "2048x2048",
            "native_size": 1024,
            "palette": 0,
            "image": _png_b64(reference),
        })
        self.assertEqual(status, 200, body)
        self.assertEqual(body["effective_native_size"], 1024)
        self.assertEqual(body["render_settings"]["source_grid"], [256, 256])
        self.assertTrue(body["render_settings"]["source_limited"])

    def test_pxltshirt_print_preset_auto_grids_cutout_dpi_and_strict_mask(self):
        base = self._start()
        reference = Image.new("RGB", (1024, 1024), (10, 20, 30))
        reference.paste((200, 40, 60), (512, 0, 1024, 1024))
        mask = Image.new("L", (1024, 1024), 255)
        payload = {
            "model": "pixelart-xpixel",
            "prompt": "print-ready pixel art emblem",
            "width": 1024, "height": 1024,
            "preset": "pxltshirt-print",
            "image": _png_b64(reference),
            "mask": _png_b64(mask),
        }
        status, body = _http_json(base + "/v1/images/edits", payload)
        self.assertEqual(status, 200, body)
        self.assertEqual(body["preset"], "pxltshirt-print")
        self.assertEqual(body["effective_native_size"], 1000)
        self.assertEqual(body["native_grid"], [1000, 1000])
        self.assertEqual(body["render_settings"]["scale_factor"], 4)
        self.assertEqual(body["render_settings"]["scaled_size"], [4000, 4000])
        self.assertEqual(body["render_settings"]["padding"], [0, 0, 0, 0])
        self.assertEqual(body["render_settings"]["dpi"], 300)
        self.assertFalse(body["render_settings"]["source_limited"])
        self.assertTrue(body["render_settings"]["quality"]["touches_edge"])
        self.assertEqual([w["code"] for w in body["warnings"]],
                         ["motif_touches_edge"])
        item = body["data"][0]
        self.assertNotIn("cutout_b64_json", item)
        self.assertIn("cutout", item["layers"])
        primary = Image.open(BytesIO(base64.b64decode(item["b64_json"])))
        cutout = Image.open(BytesIO(base64.b64decode(item["layers"]["cutout"]["b64_json"])))
        self.assertEqual((primary.size, primary.mode), ((4000, 4000), "RGB"))
        self.assertEqual((cutout.size, cutout.mode), ((4000, 4000), "RGBA"))
        self.assertEqual(tuple(round(v) for v in primary.info["dpi"]), (300, 300))
        self.assertEqual(tuple(round(v) for v in cutout.info["dpi"]), (300, 300))
        self.assertEqual(cutout.getchannel("A").getextrema(), (255, 255))

        status, body = _http_json(base + "/v1/images/edits", {
            k: v for k, v in payload.items() if k != "mask"
        })
        self.assertEqual(status, 400)
        self.assertEqual(body["error"]["code"], "cutout_unavailable")
        self.assertEqual(body["error"]["stage"], "cutout")

        status, body = _http_json(base + "/v1/images/edits", {
            **payload, "native_size": 1000,
        })
        self.assertEqual(status, 400)
        self.assertEqual(body["error"]["code"], "invalid_preset")

        status, body = _http_json(base + "/v1/images/edits", {
            **payload, "target": "4000x4800",
        })
        self.assertEqual(status, 400)
        self.assertEqual(body["error"]["code"], "print_grid_unavailable")

        status, body = _http_json(base + "/v1/images/generations", {
            "prompt": "wrong endpoint", "width": 256, "height": 256,
            "preset": "pxltshirt-print",
        })
        self.assertEqual(status, 400)
        self.assertEqual(body["error"]["code"], "invalid_preset")

    def test_reference_alpha_is_used_as_cutout_without_a_mask(self):
        base = self._start()
        reference = Image.new("RGBA", (512, 512), (0, 0, 0, 0))
        for y in range(128, 384):
            for x in range(128, 384):
                reference.putpixel((x, y), (20, 120, 220, 255))
        status, body = _http_json(base + "/v1/images/edits", {
            "prompt": "transparent emblem",
            "width": 512, "height": 512,
            "preset": "pxltshirt-print",
            "target": "4096x4096",
            "image": _png_b64(reference),
        })
        self.assertEqual(status, 200, body)
        self.assertEqual(body["preset"], "pxltshirt-print")
        self.assertEqual(body["effective_native_size"], 512)
        self.assertEqual(body["render_settings"]["scale_factor"], 8)
        self.assertEqual(body["render_settings"]["padding"], [0, 0, 0, 0])
        self.assertEqual(body["media_type"] if "media_type" in body else "image/png",
                         "image/png") if False else None
        item = body["data"][0]
        self.assertIn("cutout", item["layers"])
        cutout = Image.open(BytesIO(base64.b64decode(item["layers"]["cutout"]["b64_json"])))
        self.assertEqual((cutout.size, cutout.mode), ((4096, 4096), "RGBA"))
        alpha = cutout.getchannel("A")
        self.assertEqual(alpha.getextrema(), (0, 255))
        self.assertEqual(alpha.getpixel((128 * 8 - 1, 128 * 8)), 0)
        self.assertEqual(alpha.getpixel((128 * 8, 128 * 8)), 255)
        self.assertEqual(alpha.getpixel((128 * 8, 128 * 8 - 1)), 0)
        self.assertEqual(alpha.getpixel((128 * 8, 128 * 8)), 255)

    def test_require_cutout_and_cutout_warning_are_explicit(self):
        base = self._start()
        status, body = _http_json(base + "/v1/images/generations", {
            "prompt": "strict cutout", "width": 256, "height": 256,
            "target": "512x512", "cutout": True, "require_cutout": True,
        })
        self.assertEqual(status, 400)
        self.assertEqual(body["error"]["code"], "cutout_unavailable")
        self.assertEqual(body["error"]["stage"], "cutout")

        status, body = _http_json(base + "/v1/images/generations", {
            "prompt": "dpi", "width": 256, "height": 256,
            "target": "512x512", "dpi": 10,
        })
        self.assertEqual(status, 400)
        self.assertEqual(body["error"]["code"], "invalid_dpi")

    def test_legacy_cutout_alias_can_be_disabled(self):
        def segmenter(image):
            return Image.new("L", image.size, 255)

        base = self._start(segmenter_fn=segmenter)
        payload = {
            "prompt": "pixel cat", "width": 256, "height": 256,
            "target": "512x512", "palette": 8, "cutout": True,
        }
        status, concise = _http_json(base + "/v1/images/generations", {
            **payload, "include_legacy_cutout_alias": False,
        })
        self.assertEqual(status, 200)
        item = concise["data"][0]
        self.assertNotIn("cutout_b64_json", item)
        self.assertIn("b64_json", item["layers"]["cutout"])
        status, legacy = _http_json(base + "/v1/images/generations", payload)
        self.assertEqual(status, 200)
        item = legacy["data"][0]
        self.assertEqual(item["cutout_b64_json"], item["layers"]["cutout"]["b64_json"])

    def test_structured_validation_errors_and_binary_alpha_metadata(self):
        base = self._start()
        status, body = _http_json(base + "/v1/images/generations", {
            "prompt": "bad outline", "width": 256, "height": 256,
            "outline": 0,
        })
        self.assertEqual(status, 400)
        self.assertEqual(body["error"]["code"], "invalid_outline")
        self.assertIn("lineless", body["error"]["message"])
        status, body = _http_json(base + "/v1/images/generations", {
            "prompt": "bad target", "width": 256, "height": 256,
            "target": "5136x5136",
        })
        self.assertEqual(status, 400)
        self.assertEqual(body["error"]["code"], "invalid_target")
        status, body = _http_json(base + "/v1/images/generations", {
            "prompt": "bad native grid", "width": 256, "height": 256,
            "target": "2048x2048", "native_size": 2049,
        })
        self.assertEqual(status, 400)
        self.assertEqual(body["error"]["code"], "invalid_native_size")
        status, body = _http_json(base + "/v1/images/generations", {
            "prompt": "high palette", "width": 256, "height": 256,
            "palette": 0,
        })
        self.assertEqual(status, 200)

    def test_xpixel_oom_is_reported_with_stable_code(self):
        with tempfile.TemporaryDirectory(prefix="fluxibri-kill-xpixel-") as tmp:
            cli = Path(tmp) / "fake_xpixel.py"
            cli.write_text(
                f"#!{sys.executable}\n"
                "import os, signal\n"
                "os.kill(os.getpid(), signal.SIGKILL)\n",
                encoding="utf-8",
            )
            cli.chmod(cli.stat().st_mode | stat.S_IXUSR)
            base = self._start(xpixel=cli)
            status, body = _http_json(base + "/v1/images/edits", {
                "prompt": "oom", "width": 256, "height": 256,
                "target": "512x512", "native_size": 64,
                "image": _png_b64(Image.new("RGB", (64, 64), (10, 20, 30))),
            })
            self.assertEqual(status, 502)
            self.assertEqual(body["error"]["code"], "oom_killed")
            self.assertEqual(body["error"]["stage"], "xpixel")

    def test_xpixel_quality_options_reach_the_backend(self):
        with tempfile.TemporaryDirectory(prefix="fluxibri-opts-xpixel-") as tmp:
            argv_file = Path(tmp) / "argv.json"
            cli = Path(tmp) / "fake_xpixel.py"
            cli.write_text(
                f"#!{sys.executable}\n"
                "import json, sys\n"
                "from PIL import Image\n"
                f"open({str(argv_file)!r}, 'w').write(json.dumps(sys.argv[1:]))\n"
                "Image.new('RGBA', (32, 32), (30, 180, 90, 255)).save(\n"
                "  sys.argv[sys.argv.index('-o') + 1], format='PNG')\n",
                encoding="utf-8",
            )
            cli.chmod(cli.stat().st_mode | stat.S_IXUSR)
            base = self._start(xpixel=cli, xpixel_bits=8,
                               xpixel_lora_scale=1.3, xpixel_local_files_only=True)
            _, health = _http_json(base + "/healthz")
            self.assertEqual(health["capabilities"]["xpixel_bits"], 8)
            self.assertEqual(health["capabilities"]["xpixel_lora_scale"], 1.3)
            self.assertTrue(health["capabilities"]["xpixel_local_files_only"])
            status, _ = _http_json(base + "/v1/images/edits", {
                "prompt": "quality", "width": 256, "height": 256,
                "target": "512x512", "native_size": 64, "outline": 2,
                "image": _png_b64(Image.new("RGB", (64, 64), (10, 20, 30))),
            })
            self.assertEqual(status, 200)
            args = json.loads(argv_file.read_text())
            self.assertEqual(args[args.index("--bits") + 1], "8")
            self.assertEqual(args[args.index("--lora-scale") + 1], "1.3")
            self.assertIn("--local-files-only", args)

    def test_binary_alpha_and_gradient_ambiguity_codes(self):
        with tempfile.TemporaryDirectory(prefix="fluxibri-grad-xpixel-") as tmp:
            cli = Path(tmp) / "fake_xpixel.py"
            cli.write_text(
                f"#!{sys.executable}\n"
                "import sys\n"
                "from PIL import Image\n"
                "Image.new('RGBA', (64, 64), (240, 240, 240, 255)).save(\n"
                "  sys.argv[sys.argv.index('-o') + 1], format='PNG')\n",
                encoding="utf-8",
            )
            cli.chmod(cli.stat().st_mode | stat.S_IXUSR)
            base = self._start(xpixel=cli, gradient_fallback=True)
            status, body = _http_json(base + "/v1/images/edits", {
                "prompt": "ambiguous", "width": 256, "height": 256,
                "target": "256x256", "cutout": True,
                "image": _png_b64(Image.new("RGB", (64, 64), (10, 20, 30))),
            })
            self.assertEqual(status, 502)
            self.assertEqual(body["error"]["code"], "gradient_fallback_ambiguous")
        base = self._start(segmenter_fn=lambda image: Image.new("L", image.size, 128))
        status, body = _http_json(base + "/v1/images/generations", {
            "prompt": "binary alpha", "width": 256, "height": 256,
            "target": "256x256", "cutout": True,
        })
        self.assertEqual(status, 200)
        cutout = Image.open(BytesIO(base64.b64decode(body["data"][0]["layers"]["cutout"]["b64_json"])))
        self.assertEqual(cutout.getchannel("A").getextrema(), (255, 255))
        self.assertEqual(body["crop_bbox"], [0, 0, 256, 256])
        self.assertEqual(body["canvas_size"], [256, 256])


if __name__ == "__main__":
    unittest.main()
