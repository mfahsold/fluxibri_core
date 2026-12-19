import unittest

from fluxibri.pipeline import Pipeline, PipelineRegistry, Step
from fluxibri.pixelart import build_pixelart_pipeline
from PIL import Image


class TestPipeline(unittest.TestCase):
    def test_runs_steps_in_order(self):
        calls = []

        def a(ctx):
            calls.append("a")
            ctx["n"] = ctx.get("n", 0) + 1
            return ctx

        def b(ctx):
            calls.append("b")
            ctx["n"] = ctx.get("n", 0) + 10
            return ctx

        p = Pipeline("demo", [Step("a", a), Step("b", b)])
        out = p.run({"n": 0})
        self.assertEqual(calls, ["a", "b"])
        self.assertEqual(out["n"], 11)
        self.assertEqual(out["steps"], ["a", "b"])

    def test_conditional_step(self):
        p = Pipeline("demo", [
            Step("a", lambda ctx: {**ctx, "a": True}),
            Step("b", lambda ctx: {**ctx, "b": True}, when=lambda ctx: False),
            Step("c", lambda ctx: {**ctx, "c": True}, when=lambda ctx: True),
        ])
        out = p.run({})
        self.assertTrue(out.get("a"))
        self.assertNotIn("b", out)
        self.assertTrue(out.get("c"))
        self.assertEqual(out["steps"], ["a", "c"])

    def test_registry(self):
        reg = PipelineRegistry()
        reg.register("x", lambda v=1: Pipeline("x", [Step("s", lambda ctx: {**ctx, "v": v})]))
        self.assertEqual(reg.names(), ["x"])
        self.assertEqual(reg.build("x", v=7).run({})["v"], 7)
        with self.assertRaises(KeyError):
            reg.build("missing")

    def test_pixelart_pipeline_build(self):
        pipe = build_pixelart_pipeline()
        self.assertEqual(pipe.name, "pixelart")
        names = [s.name for s in pipe.steps]
        self.assertIn("palette_lock", names)
        self.assertIn("nearest_upscale", names)

    def test_pixelart_pipeline_runs(self):
        image = Image.new("RGB", (32, 32), "red")
        pipe = build_pixelart_pipeline()
        out = pipe.run({"image": image, "palette": 8, "target": (128, 128)})
        self.assertEqual(out["image"].size, (128, 128))
        self.assertEqual(out["pipeline"], "pixelart")
        self.assertIn("palette_lock", out["steps"])

    def test_pixelart_pipeline_optional_cutout(self):
        image = Image.new("RGB", (32, 32), "white")
        mask = Image.new("L", (32, 32), 255)
        pipe = build_pixelart_pipeline(include_cutout=True)
        out = pipe.run({"image": image, "palette": 8, "target": (64, 64),
                        "cutout": True, "mask": mask})
        self.assertEqual(out["image"].mode, "RGBA")
        self.assertIn("cutout_alpha", out["steps"])

    def test_pixelart_pipeline_cutout_skipped_without_mask(self):
        image = Image.new("RGB", (32, 32), "white")
        pipe = build_pixelart_pipeline(include_cutout=True)
        out = pipe.run({"image": image, "palette": 8, "target": (64, 64), "cutout": True})
        self.assertEqual(out["image"].mode, "RGB")
        self.assertNotIn("cutout_alpha", out["steps"])


    def test_pixelart_pipeline_cutout_layer_mode_and_segmenter(self):
        image = Image.new("RGB", (32, 32), (10, 20, 30))
        called = []

        def fake_segmenter(img):
            called.append(img.size)
            mask = Image.new("L", img.size, 0)
            mask.putpixel((0, 0), 255)
            return mask

        pipe = build_pixelart_pipeline(include_cutout=True, segmenter=fake_segmenter)
        out = pipe.run({"image": image, "palette": 8, "target": (64, 64),
                        "cutout": True, "cutout_mode": "layer"})
        self.assertEqual(called, [(64, 64)])
        self.assertEqual(out["image"].mode, "RGB")
        self.assertEqual(out["cutout_image"].mode, "RGBA")
        self.assertEqual(out["cutout_image"].size, (64, 64))
        self.assertEqual(out["layers"]["cutout"].getpixel((0, 0))[3], 255)
        self.assertEqual(out["layers"]["cutout"].getpixel((1, 1))[3], 0)
        self.assertIn("cutout_alpha", out["steps"])


if __name__ == "__main__":
    unittest.main()
