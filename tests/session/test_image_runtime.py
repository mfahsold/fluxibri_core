import base64
import io
import unittest
from unittest import mock

from fluxibri import image_runtime
from fluxibri.image_runtime import image_request, render_image


class TestImageRequest(unittest.TestCase):
    def _base(self, **overrides):
        data = {"prompt": "a blue robot", "width": 512, "height": 512}
        data.update(overrides)
        return data

    def test_generate_accepts_known_fields(self):
        data = self._base(model="pixelart", seed=42)
        self.assertEqual(image_request("generate", data), data)

    def test_allows_extension_fields(self):
        data = self._base(palette=16, target="1024x1024", cutout=True)
        out = image_request("generate", data)
        self.assertEqual(out["palette"], 16)
        self.assertEqual(out["target"], "1024x1024")
        self.assertTrue(out["cutout"])

    def test_rejects_unknown_field_when_strict(self):
        with self.assertRaises(ValueError):
            image_request("generate", self._base(palette=16), allow_extra=False)

    def test_rejects_oversized_extra_string(self):
        with self.assertRaises(ValueError):
            image_request("generate", self._base(note="x" * 5000))

    def test_rejects_bad_extra_type(self):
        with self.assertRaises(ValueError):
            image_request("generate", self._base(bad=object()))

    def test_rejects_bad_prompt(self):
        with self.assertRaises(ValueError):
            image_request("generate", {"prompt": "", "width": 512, "height": 512})

    def test_rejects_bad_size(self):
        with self.assertRaises(ValueError):
            image_request("generate", self._base(width=513))

    def test_rejects_bad_seed(self):
        with self.assertRaises(ValueError):
            image_request("generate", self._base(seed=-1))

    def test_edit_requires_image(self):
        with self.assertRaises(ValueError):
            image_request("edit", self._base())

    def test_generate_rejects_image_field(self):
        with self.assertRaises(ValueError):
            image_request("generate", self._base(image="abc"))

    def test_accepts_high_detail_pixelart_and_stage1_controls(self):
        data = self._base(
            prompt="x" * 4000,
            negative_prompt="white sticker outline",
            steps=8,
            guidance=3.5,
            background="#E0B400",
            isolate_reference=True,
            native_size=2048,
            target_native_grid=512,
            max_native_grid=768,
            palette=0,
            target="5120x5120",
            quantizer="fastoctree",
            dither="smooth-gradients",
            palette_foreground=True,
            binary_alpha=True,
            include_legacy_cutout_alias=False,
            include_soft_matte=True,
            dehalo=True,
            dehalo_width=3,
            cutout_strategy="auto",
            preset="shirt-print",
            pixel_cleanup=True,
            min_island_pixels=2,
            min_hole_pixels=3,
        )
        out = image_request("generate", data)
        self.assertEqual(out["preset"], "shirt-print")
        self.assertTrue(out["pixel_cleanup"])
        self.assertEqual(out["min_island_pixels"], 2)
        self.assertEqual(out["min_hole_pixels"], 3)
        self.assertEqual(out["native_size"], 2048)
        self.assertEqual(out["target_native_grid"], 512)
        self.assertEqual(out["dither"], "smooth-gradients")
        self.assertEqual(out["background"], "#E0B400")
        self.assertEqual(out["palette"], 0)
        self.assertEqual(out["target"], "5120x5120")

    def test_rejects_out_of_range_high_detail_values(self):
        for overrides in (
            {"prompt": "x" * 4001},
            {"negative_prompt": "x" * 4001},
            {"steps": 0},
            {"steps": 51},
            {"guidance": -0.1},
            {"guidance": 30.5},
            {"guidance": True},
            {"background": "neon-chartreuse"},
            {"width": 4096 + 16},
            {"palette": 1},
            {"target": "5136x5136"},
            {"target": "500x500"},
            {"native_size": 2049},
            {"target_native_grid": 2049},
            {"max_native_grid": 11},
            {"dehalo_width": 7},
            {"cutout_strategy": "magic"},
            {"quantizer": "unknown"},
            {"dither": "noise"},
            {"preset": "other-print"},
            {"pixel_cleanup": "yes"},
            {"min_island_pixels": 0},
            {"min_hole_pixels": 65},
        ):
            with self.subTest(overrides=overrides):
                with self.assertRaises(ValueError):
                    image_request("generate", self._base(**overrides))

    def test_rejects_unknown_or_traversal_operations(self):
        for bad_op in ("", "../../v1/session", "../../_fluxibri/unload", "sprite-sheet", "other"):
            with self.subTest(op=bad_op), self.assertRaises(ValueError):
                image_request(bad_op, self._base())

    def test_validates_mask_type_and_size_and_extra_depth(self):
        valid_mask = base64.b64encode(b"png-bytes").decode("ascii")
        out = image_request("generate", self._base(mask=valid_mask))
        self.assertEqual(out["mask"], valid_mask)
        self.assertIsNone(image_request("generate", self._base(mask=None))["mask"])
        for bad_mask in (123, {"raw": "x"}, "not-base64!!!", ""):
            with self.subTest(mask=bad_mask), self.assertRaises(ValueError):
                image_request("generate", self._base(mask=bad_mask))
        nested = "leaf"
        for _ in range(10):
            nested = [nested]
        with self.assertRaises(ValueError):
            image_request("generate", self._base(extra_nested=nested))
        with self.assertRaises(ValueError):
            image_request("generate", self._base(extra_nan=float("nan")))

    def test_render_image_rejects_traversal_paths_and_handles_non_json_replies(self):
        for bad_path in (
            "/v1/images/../../_fluxibri/unload",
            "/v1/images/edits/../unload",
            "/v1/images/%2e%2e/unload",
            "/v1/images/a\\b",
            "/v1/images/",
            "/v1/chat/completions",
        ):
            with self.subTest(path=bad_path), self.assertRaises(ValueError):
                render_image("http://127.0.0.1:8091", "generate", self._base(), path=bad_path)

        class FakeResp(io.BytesIO):
            status = 502
            headers = {}

            def __enter__(self):
                return self

            def __exit__(self, *args):
                return False

        fake_opener = mock.Mock()
        fake_opener.open.return_value = FakeResp(b"<html>502 Bad Gateway</html>")
        with mock.patch.object(image_runtime, "local_opener", return_value=fake_opener), \
                mock.patch.object(image_runtime, "_health_ok", return_value=True):
            res = render_image("http://127.0.0.1:8091", "generate", self._base())
        self.assertEqual(res["status"], 502)
        self.assertEqual(res["payload"]["error"]["type"], "image_invalid_response")


if __name__ == "__main__":
    unittest.main()
