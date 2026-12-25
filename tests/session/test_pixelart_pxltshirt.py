import base64
from http.server import BaseHTTPRequestHandler, HTTPServer
import importlib.util
from io import BytesIO
import json
from pathlib import Path
import sys
import threading
import unittest
import urllib.error
import urllib.request

from PIL import Image, ImageDraw


def _load_pixelart_server():
    path = Path(__file__).resolve().parents[2] / "workers" / "pixelart" / "server.py"
    spec = importlib.util.spec_from_file_location("pixelart_worker_server_pxl", path)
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
    req = urllib.request.Request(
        url,
        data=data,
        headers=headers,
        method="POST" if data is not None else "GET",
    )
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    try:
        with opener.open(req, timeout=15) as resp:
            return resp.status, json.loads(resp.read())
    except urllib.error.HTTPError as err:
        with err:
            return err.code, json.loads(err.read())


class PixelArtPxlTshirtUpgradesTest(unittest.TestCase):
    def _start(self, *, auto_matting=True, vision_fn=None, **options):
        server = pixelart_server.PixelArtServer(
            ("127.0.0.1", 0),
            auto_matting=auto_matting,
            vision_fn=vision_fn,
            quiet=True,
            **options,
        )
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        self.addCleanup(lambda: (server.shutdown(), server.server_close(), thread.join(timeout=2)))
        return f"http://127.0.0.1:{server.server_address[1]}"

    def test_auto_matting_advertises_sources_layers_and_smooth_gradients_dither(self):
        base = self._start(
            auto_matting=True,
            vision_fn=lambda img: Image.new("L", img.size, 255),
        )
        status, health = _http_json(base + "/healthz")
        self.assertEqual(status, 200)
        self.assertTrue(health["auto_matting"])
        caps = health["capabilities"]
        self.assertTrue(caps["cutout"])
        self.assertTrue(caps["auto_matting"])
        self.assertTrue(caps["vision_matting"])
        self.assertTrue(caps["decoupled_native_grid"])
        self.assertIn("border_flood", caps["cutout_sources"])
        self.assertIn("vision", caps["cutout_sources"])
        self.assertIn("smooth-gradients", caps["dither_modes"])
        self.assertEqual(caps["layers"], ["cutout", "soft_matte"])

    def test_pxltshirt_print_border_flood_and_dehalo_without_client_mask(self):
        base = self._start(auto_matting=True)
        # Uniform slate-blue backdrop (128,152,176) + 2px white sticker halo + boat + water base.
        stage1 = Image.new("RGB", (512, 512), (128, 152, 176))
        draw = ImageDraw.Draw(stage1)
        draw.rectangle((126, 158, 385, 353), fill=(250, 250, 250))  # 2px white sticker halo
        draw.rectangle((128, 160, 383, 299), fill=(205, 50, 35))    # boat hull
        draw.rectangle((128, 300, 383, 351), fill=(24, 88, 164))    # water base

        status, body = _http_json(base + "/v1/images/edits", {
            "prompt": "harbour boat emblem",
            "width": 512,
            "height": 512,
            "preset": "pxltshirt-print",
            "target": "1024x1024",
            "target_native_grid": 256,
            "dehalo": True,
            "dehalo_width": 2,
            "image": _png_b64(stage1),
        })
        self.assertEqual(status, 200, body)
        settings = body["render_settings"]
        self.assertEqual(settings["cutout_source"], "border_flood")
        self.assertEqual(settings["effective_native_size"], 256)
        self.assertEqual(settings["scale_factor"], 4)
        self.assertEqual(settings["padding"], [0, 0, 0, 0])
        self.assertTrue(settings["dehalo"])

        cutout = Image.open(BytesIO(base64.b64decode(body["data"][0]["layers"]["cutout"]["b64_json"])))
        self.assertEqual((cutout.size, cutout.mode), ((1024, 1024), "RGBA"))
        alpha = cutout.getchannel("A")
        self.assertEqual(alpha.getextrema(), (0, 255))
        # Outer background and 2px white halo (around x=127*2=254) are transparent,
        # while both hull and water base remain opaque!
        self.assertEqual(alpha.getpixel((0, 0)), 0)
        self.assertEqual(alpha.getpixel((127 * 2, 512)), 0)
        self.assertEqual(alpha.getpixel((512, 460)), 255)   # hull
        self.assertEqual(alpha.getpixel((512, 650)), 255)   # water base

    def test_pxltshirt_print_vision_fallback_and_soft_matte_layer_on_nonuniform_scene(self):
        calls = []

        def fake_vision(img):
            calls.append(img.size)
            matte = Image.new("L", img.size, 0)
            draw = ImageDraw.Draw(matte)
            draw.rectangle((128, 128, 383, 383), fill=160)
            draw.rectangle((160, 160, 351, 351), fill=255)
            return matte

        base = self._start(auto_matting=True, vision_fn=fake_vision)
        # Non-uniform split backdrop forces fallback from border_flood to vision_fn.
        stage1 = Image.new("RGB", (512, 512), (30, 30, 35))
        stage1.paste((235, 225, 210), (0, 0, 256, 512))
        ImageDraw.Draw(stage1).ellipse((160, 160, 351, 351), fill=(220, 70, 40))

        status, body = _http_json(base + "/v1/images/edits", {
            "prompt": "complex photo emblem",
            "width": 512,
            "height": 512,
            "preset": "pxltshirt-print",
            "target": "1024x1024",
            "target_native_grid": 256,
            "include_soft_matte": True,
            "image": _png_b64(stage1),
        })
        self.assertEqual(status, 200, body)
        self.assertEqual(calls, [(512, 512)])
        self.assertEqual(body["render_settings"]["cutout_source"], "vision")
        layers = body["data"][0]["layers"]
        self.assertIn("cutout", layers)
        self.assertIn("soft_matte", layers)
        self.assertEqual(layers["soft_matte"]["channels"], 1)

        cutout = Image.open(BytesIO(base64.b64decode(layers["cutout"]["b64_json"])))
        soft_matte = Image.open(BytesIO(base64.b64decode(layers["soft_matte"]["b64_json"])))
        self.assertEqual(set(cutout.getchannel("A").getdata()), {0, 255})
        self.assertEqual((soft_matte.size, soft_matte.mode), ((1024, 1024), "L"))
        # Soft matte preserves intermediate feathered alpha values between 0 and 255.
        soft_values = set(soft_matte.getdata())
        self.assertTrue(any(0 < v < 255 for v in soft_values))

    def test_decoupled_target_native_grid_512_from_1536_stage1_and_smooth_gradients(self):
        base = self._start(auto_matting=True)
        # 1536x1536 Stage-1 badge on uniform marigold backdrop with twilight sky gradient interior.
        stage1 = Image.new("RGB", (1536, 1536), (224, 180, 0))
        badge_sky = Image.new("RGB", (960, 960))
        for y in range(960):
            color = (45 + (y * 120) // 960, 35 + (y * 90) // 960, 105 + (y * 80) // 960)
            ImageDraw.Draw(badge_sky).line(((0, y), (959, y)), fill=color)
        stage1.paste((255, 255, 255), (256, 256, 1280, 1280))  # 32px crisp white badge border
        stage1.paste(badge_sky, (288, 288))

        status, body = _http_json(base + "/v1/images/edits", {
            "prompt": "twilight harbour badge",
            "width": 1536,
            "height": 1536,
            "preset": "pxltshirt-print",
            "target": "4096x4096",
            "target_native_grid": 512,
            "dither": "smooth-gradients",
            "image": _png_b64(stage1),
        })
        self.assertEqual(status, 200, body)
        self.assertEqual(body["effective_native_size"], 512)
        self.assertEqual(body["native_grid"], [512, 512])
        settings = body["render_settings"]
        self.assertEqual(settings["scale_factor"], 8)
        self.assertEqual(settings["padding"], [0, 0, 0, 0])
        self.assertFalse(settings["source_limited"])
        self.assertEqual(settings["dither"], "smooth-gradients")
        self.assertEqual(settings["cutout_source"], "border_flood")
        self.assertNotIn("warnings", body)

        # Incompatible target_native_grid returns print_grid_unavailable with valid_grids hint.
        status, bad = _http_json(base + "/v1/images/edits", {
            "prompt": "bad divisor",
            "width": 1536,
            "height": 1536,
            "preset": "pxltshirt-print",
            "target": "4096x4096",
            "target_native_grid": 600,
            "image": _png_b64(stage1),
        })
        self.assertEqual(status, 400)
        self.assertEqual(bad["error"]["code"], "print_grid_unavailable")
        self.assertIn("512", bad["error"]["detail"])

    def test_peer_release_skips_pure_pillow_print_snap_and_fires_for_renderer(self):
        unloads = []

        class UnloadStub(BaseHTTPRequestHandler):
            def log_message(self, format, *args):  # noqa: A002
                return

            def do_POST(self):
                unloads.append(self.path)
                self.send_response(200)
                self.send_header("Content-Length", "2")
                self.end_headers()
                self.wfile.write(b"{}")

        stub = HTTPServer(("127.0.0.1", 0), UnloadStub)
        stub_thread = threading.Thread(target=stub.serve_forever, daemon=True)
        stub_thread.start()
        self.addCleanup(lambda: (stub.shutdown(), stub.server_close(), stub_thread.join(timeout=2)))
        unload_url = f"http://127.0.0.1:{stub.server_address[1]}/_fluxibri/unload"

        # 1. Pure-Pillow high-detail pxltshirt-print must NOT evict warm peer models.
        base_print = self._start(auto_matting=True, release_urls=(unload_url,))
        stage1 = Image.new("RGB", (512, 512), (224, 180, 0))
        ImageDraw.Draw(stage1).rectangle((128, 128, 383, 383), fill=(32, 64, 128))
        status, body = _http_json(base_print + "/v1/images/edits", {
            "prompt": "keep peers warm",
            "width": 512,
            "height": 512,
            "preset": "pxltshirt-print",
            "target": "1024x1024",
            "target_native_grid": 256,
            "image": _png_b64(stage1),
        })
        self.assertEqual(status, 200, body)
        self.assertEqual(unloads, [])

        # 2. Heavy subprocess renderer MUST evict peers before spawning.
        renderer_cmd = [
            sys.executable,
            "-c",
            "from PIL import Image; import sys; Image.new('RGB', (256, 256), (40, 80, 120)).save(sys.argv[1])",
            "{output}",
        ]
        base_heavy = self._start(
            auto_matting=False,
            renderer=renderer_cmd,
            release_urls=(unload_url,),
        )
        status, body = _http_json(base_heavy + "/v1/images/generations", {
            "prompt": "heavy renderer generation",
            "width": 256,
            "height": 256,
            "target": "512x512",
            "native_size": 64,
        })
        self.assertEqual(status, 200, body)
        self.assertEqual(unloads, ["/_fluxibri/unload"])


class PixelArtPrintQualityTest(unittest.TestCase):
    def _start(self, **options):
        server = pixelart_server.PixelArtServer(
            ("127.0.0.1", 0),
            auto_matting=True,
            quiet=True,
            **options,
        )
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        self.addCleanup(lambda: (server.shutdown(), server.server_close(), thread.join(timeout=2)))
        return f"http://127.0.0.1:{server.server_address[1]}"

    def _print_payload(self, **overrides):
        reference = Image.new("RGB", (256, 256), (224, 180, 0))
        ImageDraw.Draw(reference).rectangle((50, 50, 69, 69), fill=(32, 64, 128))
        mask = Image.new("L", (256, 256), 0)
        draw = ImageDraw.Draw(mask)
        draw.rectangle((50, 50, 69, 69), fill=255)
        mask.putpixel((200, 200), 255)  # isolated lint island
        mask.putpixel((55, 55), 0)      # isolated pinhole
        return {
            "prompt": "harbour badge emblem",
            "width": 256,
            "height": 256,
            "preset": "pxltshirt-print",
            "target": "512x512",
            "target_native_grid": 256,
            "image": _png_b64(reference),
            "mask": _png_b64(mask),
            **overrides,
        }

    def test_print_preset_defaults_clean_lint_fill_pinholes_and_report_quality(self):
        base = self._start()
        status, health = _http_json(base + "/healthz")
        self.assertEqual(status, 200)
        defaults = health["capabilities"]["print_profile_defaults"]
        self.assertEqual(defaults["stage1"]["background"], "#E0B400")
        self.assertEqual(defaults["stage2"]["outline"], 1)
        self.assertEqual(defaults["stage2"]["dtf_min_feature_area"], 64)

        status, body = _http_json(base + "/v1/images/edits", self._print_payload())
        self.assertEqual(status, 200, body)
        settings = body["render_settings"]
        self.assertEqual(settings["outline"], 1)
        self.assertTrue(settings["dehalo"])
        self.assertTrue(settings["pixel_cleanup"])
        self.assertEqual(settings["min_island_pixels"], 2)
        self.assertEqual(settings["min_hole_pixels"], 2)
        self.assertEqual(settings["pixel_cleanup_stats"]["removed_islands"], 1)
        self.assertEqual(settings["pixel_cleanup_stats"]["filled_holes"], 1)
        self.assertFalse(settings["outline_applied"])
        self.assertEqual(settings["outline_pixels"], 0)
        quality = settings["quality"]
        self.assertEqual(quality["foreground_pixels"], 400)
        self.assertEqual(quality["bbox_native"], [50, 50, 70, 70])
        self.assertEqual(quality["margins_final_px"], [100, 100, 372, 372])
        self.assertEqual(quality["scale_factor"], 2)
        self.assertTrue(quality["dtf_min_feature_met"])
        self.assertFalse(quality["touches_edge"])
        self.assertNotIn("warnings", body)

        cutout = Image.open(BytesIO(base64.b64decode(
            body["data"][0]["layers"]["cutout"]["b64_json"])))
        alpha = cutout.getchannel("A")
        self.assertEqual(alpha.getpixel((200 * 2, 200 * 2)), 0)   # lint removed
        self.assertEqual(alpha.getpixel((55 * 2, 55 * 2)), 255)   # pinhole filled
        self.assertEqual(alpha.getpixel((50 * 2, 50 * 2)), 255)

    def test_explicit_print_outline_is_applied_on_grid_snap_path_only_when_requested(self):
        base = self._start()
        status, body = _http_json(base + "/v1/images/edits", self._print_payload(outline=3))
        self.assertEqual(status, 200, body)
        settings = body["render_settings"]
        self.assertTrue(settings["outline_explicit"])
        self.assertTrue(settings["outline_applied"])
        self.assertGreater(settings["outline_pixels"], 0)
        self.assertEqual(settings["outline"], 3)
        self.assertIn("pixel_outline", body["steps"])
        self.assertEqual(settings["quality"]["bbox_native"], [49, 49, 71, 71])
        cutout = Image.open(BytesIO(base64.b64decode(
            body["data"][0]["layers"]["cutout"]["b64_json"])))
        self.assertEqual(cutout.getchannel("A").getpixel((49 * 2, 49 * 2)), 255)
        self.assertEqual(cutout.getchannel("A").getpixel((48 * 2, 48 * 2)), 0)
        outline_pixel = cutout.getpixel((49 * 2, 49 * 2))
        self.assertLess(sum(outline_pixel[:3]), 180)

    def test_small_dtf_feature_warning_is_reported_when_cleanup_disabled(self):
        base = self._start()
        status, body = _http_json(base + "/v1/images/edits", self._print_payload(
            pixel_cleanup=False, min_island_pixels=1, min_hole_pixels=1,
        ))
        self.assertEqual(status, 200, body)
        quality = body["render_settings"]["quality"]
        self.assertEqual(quality["smallest_island_pixels"], 1)
        self.assertEqual(quality["min_feature_area_final_px2"], 4)
        self.assertFalse(quality["dtf_min_feature_met"])
        self.assertEqual([item["code"] for item in body["warnings"]],
                         ["small_dtf_feature"])


if __name__ == "__main__":
    unittest.main()
