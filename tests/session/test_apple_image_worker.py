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

from PIL import Image, ImageDraw

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT))
from fluxibri.matting import ForegroundNotFoundError  # noqa: E402

path = ROOT / "workers/apple-image/server.py"
spec = importlib.util.spec_from_file_location("apple_image_worker_server", path)
apple_server = importlib.util.module_from_spec(spec)
spec.loader.exec_module(apple_server)


def _png_b64(image):
    buf = BytesIO()
    image.save(buf, format="PNG")
    return base64.b64encode(buf.getvalue()).decode("ascii")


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
    def test_cfg_and_flux2_cli_flag_rules_and_limits_are_enforced(self):
        with tempfile.TemporaryDirectory(prefix="fluxibri-fake-mflux-") as tmp:
            folder = Path(tmp)
            args_file = folder / "args.json"
            script = folder / "fake_mflux.py"
            # Mimic real MFLUX flux2_*_generate.py CLI validation:
            # - --negative-prompt exits(2) for flux2-* models
            # - --guidance != 1.0 exits(2) for distilled flux2-* (without 'base')
            script.write_text(
                f"#!{sys.executable}\n"
                "import json, sys\n"
                "from PIL import Image\n"
                "argv = sys.argv[1:]\n"
                "base_model = argv[argv.index('--base-model') + 1] if '--base-model' in argv else ''\n"
                "if base_model.startswith('flux2-'):\n"
                "    if '--negative-prompt' in argv:\n"
                "        sys.stderr.write('--negative-prompt is not supported for FLUX.2.\\n')\n"
                "        sys.exit(2)\n"
                "    if '--guidance' in argv and 'base' not in base_model:\n"
                "        g = float(argv[argv.index('--guidance') + 1])\n"
                "        if g != 1.0:\n"
                "            sys.stderr.write('--guidance is only supported for FLUX.2 base models.\\n')\n"
                "            sys.exit(2)\n"
                f"open({str(args_file)!r}, 'w').write(json.dumps(argv))\n"
                "output = argv[argv.index('--output') + 1]\n"
                "Image.new('RGB', (16, 16), (20, 30, 40)).save(output, format='PNG')\n",
                encoding="utf-8",
            )
            script.chmod(script.stat().st_mode | stat.S_IXUSR)
            model = folder / "model"
            model.mkdir()
            original = apple_server.COMMANDS
            apple_server.COMMANDS = {"generate": str(script), "edit": str(script)}
            self.addCleanup(setattr, apple_server, "COMMANDS", original)

            # 1) CFG model (qwen-image) forwards both --guidance and --negative-prompt.
            cfg_server = apple_server.HTTPServer(("127.0.0.1", 0), apple_server.Handler)
            cfg_server.model = model.resolve()
            cfg_server.model_name = "qwen-image"
            cfg_server.max_edge = 1024
            cfg_server.max_reference_edge = 1024
            cfg_server.max_request_bytes = 8 * 1024 * 1024
            cfg_server.steps = 8
            cfg_server.guidance = 4.5
            cfg_server.low_ram = False
            cfg_server.quiet = True
            cfg_thread = threading.Thread(target=cfg_server.serve_forever, daemon=True)
            cfg_thread.start()
            self.addCleanup(lambda: (cfg_server.shutdown(), cfg_server.server_close(), cfg_thread.join(timeout=2)))
            cfg_base = f"http://127.0.0.1:{cfg_server.server_address[1]}"

            status, health = _http_json(cfg_base + "/healthz")
            self.assertEqual(status, 200)
            self.assertTrue(health["capabilities"]["supports_negative_prompt"])
            self.assertTrue(health["capabilities"]["supports_guidance"])

            status, body = _http_json(cfg_base + "/v1/images/generations", {
                "prompt": "isolated emblem",
                "negative_prompt": "white sticker outline, watermark",
                "steps": 6,
                "guidance": 6.0,
                "width": 512,
                "height": 512,
            })
            self.assertEqual(status, 200, body)
            args = json.loads(args_file.read_text())
            self.assertEqual(args[args.index("--steps") + 1], "6")
            self.assertEqual(args[args.index("--guidance") + 1], "6.0")
            self.assertEqual(args[args.index("--negative-prompt") + 1],
                             "white sticker outline, watermark")
            self.assertTrue(body["render_settings"]["negative_prompt_used"])

            # 2) Distilled FLUX.2 (flux2-klein-4b) accepts negative_prompt & guidance in JSON
            # without crashing MFLUX's strict CLI validator.
            server = apple_server.HTTPServer(("127.0.0.1", 0), apple_server.Handler)
            server.model = model.resolve()
            server.model_name = "flux2-klein-4b"
            server.max_edge = 1024
            server.max_reference_edge = 1024
            server.max_request_bytes = 8 * 1024 * 1024
            server.steps = 4
            server.guidance = None
            server.low_ram = False
            server.quiet = True
            thread = threading.Thread(target=server.serve_forever, daemon=True)
            thread.start()
            self.addCleanup(lambda: (server.shutdown(), server.server_close(), thread.join(timeout=2)))
            base = f"http://127.0.0.1:{server.server_address[1]}"

            status, health = _http_json(base + "/healthz")
            self.assertEqual(status, 200)
            self.assertFalse(health["capabilities"]["supports_negative_prompt"])
            self.assertTrue(health["capabilities"]["accepts_negative_prompt"])
            self.assertFalse(health["capabilities"]["supports_guidance"])
            self.assertTrue(health["capabilities"]["supports_background_control"])
            self.assertTrue(health["capabilities"]["supports_isolate_reference"])

            status, body = _http_json(base + "/v1/images/generations", {
                "prompt": "woodblock mountain scene",
                "negative_prompt": "white sticker outline, blurry",
                "guidance": 4.0,
                "width": 512,
                "height": 512,
            })
            self.assertEqual(status, 200, body)
            args = json.loads(args_file.read_text())
            self.assertNotIn("--negative-prompt", args)
            self.assertNotIn("--guidance", args)
            self.assertFalse(body["render_settings"]["negative_prompt_used"])
            self.assertTrue(body["render_settings"]["negative_prompt_ignored"])
            self.assertEqual(body["render_settings"]["guidance"], 1.0)
            self.assertTrue(body["render_settings"]["guidance_ignored"])

            status, error = _http_json(base + "/v1/images/generations", {
                "prompt": "too large", "width": 1040, "height": 1040,
            })
            self.assertEqual(status, 400)
            self.assertEqual(error["error"]["code"], "invalid_request")

    def test_edit_isolates_reference_photo_and_rekeys_drifted_background_and_halo(self):
        with tempfile.TemporaryDirectory(prefix="fluxibri-fake-mflux-edit-") as tmp:
            folder = Path(tmp)
            ref_corner_file = folder / "ref_corner.json"
            script = folder / "fake_mflux_edit.py"
            # Fake MFLUX inspects the --image-paths reference it received, then
            # simulates Stage-1 palette drift (slate-blue 128,152,176 outer
            # background + a 2px white die-cut sticker halo around a red boat).
            script.write_text(
                f"#!{sys.executable}\n"
                "import json, sys\n"
                "from PIL import Image, ImageDraw\n"
                "if '--negative-prompt' in sys.argv:\n"
                "    sys.stderr.write('--negative-prompt is not supported for FLUX.2.\\n')\n"
                "    sys.exit(2)\n"
                "ref_path = sys.argv[sys.argv.index('--image-paths') + 1]\n"
                "ref_img = Image.open(ref_path).convert('RGB')\n"
                f"open({str(ref_corner_file)!r}, 'w').write(json.dumps(list(ref_img.getpixel((0, 0)))))\n"
                "out = Image.new('RGB', (128, 128), (128, 152, 176))\n"
                "draw = ImageDraw.Draw(out)\n"
                "draw.rectangle((30, 30, 97, 97), fill=(250, 250, 250))\n"
                "draw.rectangle((32, 32, 95, 95), fill=(210, 45, 35))\n"
                "out.save(sys.argv[sys.argv.index('--output') + 1], format='PNG')\n",
                encoding="utf-8",
            )
            script.chmod(script.stat().st_mode | stat.S_IXUSR)
            model = folder / "model"
            model.mkdir()
            original = apple_server.COMMANDS
            apple_server.COMMANDS = {"generate": str(script), "edit": str(script)}
            self.addCleanup(setattr, apple_server, "COMMANDS", original)

            def fake_vision(img):
                mask = Image.new("L", img.size, 0)
                ImageDraw.Draw(mask).rectangle((24, 24, 103, 103), fill=255)
                return mask

            server = apple_server.HTTPServer(("127.0.0.1", 0), apple_server.Handler)
            server.model = model.resolve()
            server.model_name = "flux2-klein-4b"
            server.max_edge = 1024
            server.max_reference_edge = 1024
            server.max_request_bytes = 8 * 1024 * 1024
            server.steps = 4
            server.guidance = None
            server.low_ram = False
            server.vision_fn = fake_vision
            server.quiet = True
            thread = threading.Thread(target=server.serve_forever, daemon=True)
            thread.start()
            self.addCleanup(lambda: (server.shutdown(), server.server_close(), thread.join(timeout=2)))
            base = f"http://127.0.0.1:{server.server_address[1]}"

            # Build a non-uniform twilight/water customer photo so reference
            # isolation exercises the Vision matte path before MFLUX runs.
            customer_photo = Image.new("RGB", (128, 128))
            for y in range(128):
                for x in range(128):
                    customer_photo.putpixel((x, y), (40 + x, 60 + y // 2, 140))
            ImageDraw.Draw(customer_photo).rectangle((32, 32, 95, 95), fill=(200, 60, 40))

            status, body = _http_json(base + "/v1/images/edits", {
                "prompt": "Isolated on marigold background, harbour boat",
                "negative_prompt": "white sticker halo",
                "isolate_reference": True,
                "width": 256,
                "height": 256,
                "background": "chroma",
                "dehalo": True,
                "dehalo_width": 2,
                "image": _png_b64(customer_photo),
            })
            self.assertEqual(status, 200, body)
            # Reference photo saw noisy background replaced by #E0B400 (224,180,0) BEFORE MFLUX!
            self.assertEqual(json.loads(ref_corner_file.read_text()), [224, 180, 0])
            settings = body["render_settings"]
            self.assertTrue(settings["reference_isolated"])
            self.assertEqual(settings["reference_isolation_source"], "vision")
            self.assertEqual(settings["raw_corner_rgb"], [128, 152, 176])
            self.assertTrue(settings["background_keyed"])
            self.assertEqual(settings["background_source"], "border_flood")

            rendered = Image.open(BytesIO(base64.b64decode(body["data"][0]["b64_json"])))
            self.assertEqual(rendered.mode, "RGB")
            self.assertEqual(rendered.getpixel((0, 0)), (224, 180, 0))
            # The 2px white sticker halo at (30, 50) was peeled and replaced by marigold key,
            # while the red boat interior at (50, 50) remained intact.
            self.assertEqual(rendered.getpixel((30, 50)), (224, 180, 0))
            self.assertEqual(rendered.getpixel((50, 50)), (210, 45, 35))

            # Transparent background returns a 4-channel RGBA PNG directly.
            status, trans_body = _http_json(base + "/v1/images/edits", {
                "prompt": "Transparent boat cutout",
                "width": 256,
                "height": 256,
                "background": "transparent",
                "dehalo": True,
                "binary_alpha": True,
                "image": _png_b64(customer_photo),
            })
            self.assertEqual(status, 200, trans_body)
            rgba = Image.open(BytesIO(base64.b64decode(trans_body["data"][0]["b64_json"])))
            self.assertEqual(rgba.mode, "RGBA")
            self.assertEqual(rgba.getpixel((0, 0))[3], 0)
            self.assertEqual(rgba.getpixel((30, 50))[3], 0)
            self.assertEqual(rgba.getpixel((50, 50)), (210, 45, 35, 255))
            layers = trans_body["data"][0]["layers"]
            self.assertEqual(set(layers), {"cutout", "soft_matte"})
            self.assertEqual(layers["cutout"]["channels"], 4)
            self.assertEqual(layers["soft_matte"]["channels"], 1)

            # Solid-key output can still emit RGBA cutout + 1-channel soft_matte layers.
            status, layer_body = _http_json(base + "/v1/images/edits", {
                "prompt": "Keyed boat with soft matte layer",
                "width": 256,
                "height": 256,
                "background": "chroma",
                "include_soft_matte": True,
                "image": _png_b64(customer_photo),
            })
            self.assertEqual(status, 200, layer_body)
            self.assertEqual(layer_body["render_settings"]["layers"],
                             ["cutout", "soft_matte"])
            layer_cutout = Image.open(BytesIO(base64.b64decode(
                layer_body["data"][0]["layers"]["cutout"]["b64_json"])))
            layer_matte = Image.open(BytesIO(base64.b64decode(
                layer_body["data"][0]["layers"]["soft_matte"]["b64_json"])))
            self.assertEqual(layer_cutout.mode, "RGBA")
            self.assertEqual(layer_cutout.getpixel((50, 50))[3], 255)
            self.assertEqual(layer_cutout.getpixel((0, 0))[3], 0)
            self.assertEqual(layer_matte.mode, "L")
            self.assertEqual(layer_matte.getpixel((50, 50)), 255)
            self.assertEqual(layer_matte.getpixel((0, 0)), 0)

    def test_print_preset_composes_positive_art_direction_defaults_and_warns(self):
        with tempfile.TemporaryDirectory(prefix="fluxibri-fake-mflux-print-") as tmp:
            folder = Path(tmp)
            prompt_file = folder / "prompt.json"
            script = folder / "fake_mflux_print.py"
            script.write_text(
                f"#!{sys.executable}\n"
                "import json, sys\n"
                "from PIL import Image, ImageDraw\n"
                "prompt_path = sys.argv[sys.argv.index('--prompt-file') + 1]\n"
                f"open({str(prompt_file)!r}, 'w').write(json.dumps(open(prompt_path).read()))\n"
                "out = Image.new('RGB', (128, 128), (210, 170, 0))\n"
                "draw = ImageDraw.Draw(out)\n"
                "draw.ellipse((32, 32, 95, 95), fill=(200, 50, 35))\n"
                "out.save(sys.argv[sys.argv.index('--output') + 1], format='PNG')\n",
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
            server.steps = 4
            server.guidance = None
            server.low_ram = False
            server.quiet = True
            thread = threading.Thread(target=server.serve_forever, daemon=True)
            thread.start()
            self.addCleanup(lambda: (server.shutdown(), server.server_close(), thread.join(timeout=2)))
            base = f"http://127.0.0.1:{server.server_address[1]}"

            status, health = _http_json(base + "/healthz")
            self.assertEqual(status, 200)
            self.assertIn("pxltshirt-print", health["capabilities"]["presets"])
            self.assertTrue(health["capabilities"]["supports_print_preset"])

            status, body = _http_json(base + "/v1/images/generations", {
                "prompt": "retro harbour boat emblem with text and a frame",
                "negative_prompt": "white sticker outline",
                "preset": "pxltshirt-print",
                "include_soft_matte": True,
                "width": 256,
                "height": 256,
            })
            self.assertEqual(status, 200, body)
            sent_prompt = json.loads(prompt_file.read_text())
            self.assertIn("retro harbour boat emblem", sent_prompt)
            self.assertIn("Single centered iconic emblem illustration", sent_prompt)
            self.assertNotIn("No text", sent_prompt)
            settings = body["render_settings"]
            self.assertEqual(settings["preset"], "pxltshirt-print")
            self.assertEqual(settings["background"], "#E0B400")
            self.assertTrue(settings["dehalo"])
            self.assertTrue(settings["background_keyed"])
            self.assertTrue(settings["prompt_direction_added"])
            self.assertEqual(set(settings["prompt_warnings"]),
                             {"print_prompt_lettering", "print_prompt_frame"})
            warning_codes = {item["code"] for item in body.get("warnings", [])}
            self.assertIn("print_prompt_lettering", warning_codes)
            self.assertIn("print_prompt_frame", warning_codes)
            self.assertIn("print_negative_prompt_ignored", warning_codes)
            self.assertEqual(settings["layers"], ["cutout", "soft_matte"])
            self.assertEqual(body["data"][0]["layers"]["soft_matte"]["channels"], 1)
            rendered = Image.open(BytesIO(base64.b64decode(body["data"][0]["b64_json"])))
            self.assertEqual(rendered.getpixel((0, 0)), (224, 180, 0))

    def test_edit_landscape_without_foreground_subject_falls_back_cleanly_without_502(self):
        with tempfile.TemporaryDirectory(prefix="fluxibri-fake-mflux-landscape-") as tmp:
            folder = Path(tmp)
            ref_corner_file = folder / "ref_corner.json"
            script = folder / "fake_mflux_landscape.py"
            # Simulate a full-bleed woodblock landscape output (non-uniform perimeter).
            script.write_text(
                f"#!{sys.executable}\n"
                "import json, sys\n"
                "from PIL import Image\n"
                "ref_path = sys.argv[sys.argv.index('--image-paths') + 1]\n"
                "ref_img = Image.open(ref_path).convert('RGB')\n"
                f"open({str(ref_corner_file)!r}, 'w').write(json.dumps(list(ref_img.getpixel((0, 0)))))\n"
                "out = Image.new('RGB', (64, 64))\n"
                "for y in range(64):\n"
                "    for x in range(64):\n"
                "        out.putpixel((x, y), ((x * 4) % 256, (y * 4) % 256, 90))\n"
                "out.save(sys.argv[sys.argv.index('--output') + 1], format='PNG')\n",
                encoding="utf-8",
            )
            script.chmod(script.stat().st_mode | stat.S_IXUSR)
            model = folder / "model"
            model.mkdir()
            original = apple_server.COMMANDS
            apple_server.COMMANDS = {"generate": str(script), "edit": str(script)}
            self.addCleanup(setattr, apple_server, "COMMANDS", original)

            def no_subject_vision(_img):
                raise ForegroundNotFoundError("No foreground subject was detected by Apple Vision.")

            server = apple_server.HTTPServer(("127.0.0.1", 0), apple_server.Handler)
            server.model = model.resolve()
            server.model_name = "flux2-klein-4b"
            server.max_edge = 1024
            server.max_reference_edge = 1024
            server.max_request_bytes = 8 * 1024 * 1024
            server.steps = 4
            server.guidance = None
            server.low_ram = False
            server.vision_fn = no_subject_vision
            server.quiet = True
            thread = threading.Thread(target=server.serve_forever, daemon=True)
            thread.start()
            self.addCleanup(lambda: (server.shutdown(), server.server_close(), thread.join(timeout=2)))
            base = f"http://127.0.0.1:{server.server_address[1]}"

            landscape_photo = Image.new("RGB", (64, 64))
            for y in range(64):
                for x in range(64):
                    landscape_photo.putpixel((x, y), (30 + x * 2, 80 + y * 2, 160))

            status, body = _http_json(base + "/v1/images/edits", {
                "prompt": "Woodblock print mountain lake landscape",
                "negative_prompt": "blurry, watermark",
                "isolate_reference": True,
                "background": "chroma",
                "dehalo": True,
                "width": 256,
                "height": 256,
                "image": _png_b64(landscape_photo),
            })
            self.assertEqual(status, 200, body)
            # Original top-left pixel (30, 80, 160) passed straight to MFLUX instead of 502!
            self.assertEqual(json.loads(ref_corner_file.read_text()), [30, 80, 160])
            settings = body["render_settings"]
            self.assertFalse(settings["reference_isolated"])
            self.assertIsNone(settings["reference_isolation_source"])
            self.assertIn("foreground", settings["reference_isolation_fallback"].lower())
            self.assertFalse(settings["background_keyed"])
            self.assertIn("foreground", settings["background_fallback"].lower())


if __name__ == "__main__":
    unittest.main()
