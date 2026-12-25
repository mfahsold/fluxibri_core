import unittest

from PIL import Image, ImageDraw

from fluxibri.matting import (border_flood_mask, peel_sticker_halo,
                              vision_foreground_mask, vision_matting_available)
from fluxibri.pixelart import (auto_native_grid, build_pixelart_pipeline, cutout_alpha,
                               make_pixelart, nearest_upscale, nearest_upscale_to_canvas,
                               palette_lock, plan_print_native_grid, snap_to_grid,
                               sprite_sheet, valid_print_native_grids)


def sample(size=(32, 32)):
    image = Image.new("RGB", size)
    for x in range(size[0]):
        for y in range(size[1]):
            image.putpixel((x, y), (x * 8 % 256, y * 8 % 256, (x + y) * 4 % 256))
    return image


class PixelArtTest(unittest.TestCase):
    def test_nearest_upscale_to_canvas_preserves_aspect_and_alpha(self):
        image = Image.new("RGBA", (64, 42), (12, 34, 56, 255))
        out = nearest_upscale_to_canvas(image, 2048, 2048)
        self.assertEqual(out.size, (2048, 2048))
        self.assertEqual(out.mode, "RGBA")
        self.assertEqual(out.getpixel((0, 0))[3], 0)

    def test_canvas_keeps_partial_alpha_without_compositing_twice(self):
        image = Image.new("RGBA", (4, 2), (12, 34, 56, 128))
        out = nearest_upscale_to_canvas(image, 16, 16)
        self.assertEqual(out.getpixel((0, 4)), (12, 34, 56, 128))
        self.assertEqual(out.getpixel((0, 0))[3], 0)

    def test_palette_lock_reduces_colours(self):
        locked = palette_lock(sample(), colors=8)
        self.assertLessEqual(len(locked.getcolors(maxcolors=1 << 20) or []), 8)

    def test_palette_lock_keeps_alpha(self):
        image = sample().convert("RGBA")
        image.putalpha(128)
        locked = palette_lock(image, colors=4)
        self.assertEqual(locked.mode, "RGBA")
        self.assertEqual(locked.getchannel("A").getextrema(), (128, 128))

    def test_nearest_upscale_is_exact_multiple(self):
        small = sample((16, 16))
        big = nearest_upscale(small, 64, 64)
        self.assertEqual(big.size, (64, 64))
        self.assertEqual(big.getpixel((0, 0)), small.getpixel((0, 0)))
        self.assertEqual(big.getpixel((3, 3)), small.getpixel((0, 0)))
        self.assertEqual(big.getpixel((4, 4)), small.getpixel((1, 1)))

    def test_nearest_upscale_refuses_non_multiple(self):
        with self.assertRaises(ValueError):
            nearest_upscale(sample((16, 16)), 33, 32)
        with self.assertRaises(ValueError):
            nearest_upscale(sample((16, 16)), 8, 8)

    def test_make_pixelart_reaches_target(self):
        out = make_pixelart(sample((16, 16)), colors=4, target=(64, 64))
        self.assertEqual(out.size, (64, 64))
        self.assertLessEqual(len(out.getcolors(maxcolors=1 << 20) or []), 4)


class HighDetailPixelArtTest(unittest.TestCase):
    def test_foreground_palette_keeps_small_accent_colours(self):
        image = Image.new("RGB", (64, 64), (245, 245, 245))
        for x in range(20, 45):
            for y in range(20, 45):
                image.putpixel((x, y), (20, 180, 90) if x < 32 else (200, 30, 40))
        image.putpixel((31, 31), (10, 20, 250))
        mask = Image.new("L", image.size, 0)
        for x in range(20, 45):
            for y in range(20, 45):
                mask.putpixel((x, y), 255)
        locked = palette_lock(image, colors=4, mask=mask, foreground_aware=True)
        self.assertLessEqual(len(locked.getcolors(maxcolors=1 << 20) or []), 4)
        colors = {color for _, color in locked.getcolors(maxcolors=1 << 20)}
        self.assertGreaterEqual(len(colors), 3)

    def test_palette_lock_zero_preserves_true_colour(self):
        image = sample((16, 16))
        self.assertEqual(palette_lock(image, colors=0).tobytes(), image.tobytes())

    def test_palette_lock_dither_and_quantizer_options(self):
        image = sample((32, 32))
        for method in ("mediancut", "fastoctree", "maxcoverage"):
            with self.subTest(method=method):
                locked = palette_lock(image, colors=8, quantizer=method, dither="ordered")
                self.assertLessEqual(len(locked.getcolors(maxcolors=1 << 20) or []), 8)

    def test_smooth_gradient_dither_targets_skies_and_preserves_flat_blocks_and_edges(self):
        # Upper half: smooth twilight sky gradient (y=0..47).
        # Lower half: flat solid harbour block (y=48..95) separated by a hard edge.
        scene = Image.new("RGB", (96, 96), (30, 90, 140))
        for y in range(48):
            r = 50 + int(y * 2.5)
            g = 40 + int(y * 1.8)
            b = 110 + int(y * 1.6)
            for x in range(96):
                scene.putpixel((x, y), (r, g, b))

        flat_quant = palette_lock(scene, colors=8, dither="none")
        grad_quant = palette_lock(scene, colors=8, dither="smooth-gradients")
        self.assertLessEqual(len(grad_quant.getcolors(maxcolors=1 << 20) or []), 8)

        # Flat solid region (rows 54..90) must stay 100% uniform (zero dither dots).
        flat_region_colors = {
            grad_quant.getpixel((x, y))
            for y in range(54, 90)
            for x in range(8, 88)
        }
        self.assertEqual(len(flat_region_colors), 1)

        # Hard horizon guard band (rows 47..49) must match un-dithered quantization exactly.
        for y in (47, 48, 49):
            for x in range(8, 88):
                self.assertEqual(grad_quant.getpixel((x, y)), flat_quant.getpixel((x, y)))

        # Smooth sky interior (rows 8..40) must receive ordered Bayer variation across X
        # where un-dithered quantization had harsh horizontal solid rows.
        varied_sky_rows = sum(
            1
            for y in range(8, 40)
            if len({grad_quant.getpixel((x, y)) for x in range(8, 88)}) > 1
        )
        self.assertGreater(varied_sky_rows, 4)

    def test_canvas_rgb_padding_uses_border_colour_not_black(self):
        image = Image.new("RGB", (32, 16), (230, 220, 210))
        out = nearest_upscale_to_canvas(image, 128, 128)
        self.assertEqual(out.size, (128, 128))
        self.assertEqual(out.getpixel((0, 0)), (230, 220, 210))
        self.assertEqual(out.getpixel((127, 127)), (230, 220, 210))

    def test_auto_native_grid_chooses_the_largest_exact_detail_grid(self):
        self.assertEqual(auto_native_grid((1024, 1024), (4000, 4000), minimum=500), (1000, 4))
        self.assertEqual(auto_native_grid((1536, 1536), (4000, 4000), minimum=500), (1000, 4))
        self.assertEqual(auto_native_grid((2048, 2048), (4000, 4000), minimum=500), (2000, 2))
        self.assertEqual(auto_native_grid((1024, 1024), (4096, 4096), minimum=500), (1024, 4))
        self.assertEqual(auto_native_grid((1024, 768), (4096, 3072), minimum=500), (1024, 4))
        self.assertIsNone(auto_native_grid((1024, 1024), (4000, 4800), minimum=500))
        self.assertIsNone(auto_native_grid((256, 256), (4000, 4000), minimum=500))

    def test_plan_print_native_grid_decouples_stage1_from_chunky_dtf_clusters(self):
        # 1536/2048 Stage-1 -> 512 native grid -> 4096 target (exact 8x DTF clusters)
        self.assertEqual(
            plan_print_native_grid((1536, 1536), (4096, 4096), target_native_grid=512),
            (512, 8),
        )
        self.assertEqual(
            plan_print_native_grid((2048, 2048), (3840, 3840), target_native_grid=640),
            (640, 6),
        )
        self.assertEqual(
            plan_print_native_grid((2048, 2048), (3840, 3840), target_native_grid=768),
            (768, 5),
        )
        # max_native_grid=768 automatically selects 512 on 4096x4096 and 500 on 4000x4000
        self.assertEqual(
            plan_print_native_grid((1536, 1536), (4096, 4096), max_native_grid=768),
            (512, 8),
        )
        self.assertEqual(
            plan_print_native_grid((1536, 1536), (4000, 4000), max_native_grid=768),
            (500, 8),
        )
        # Non-divisor target_native_grid is rejected cleanly, and valid_print_native_grids reports divisors.
        self.assertIsNone(
            plan_print_native_grid((1536, 1536), (4096, 4096), target_native_grid=600)
        )
        self.assertIn(512, valid_print_native_grids((1536, 1536), (4096, 4096)))

    def test_snap_to_grid_limits_long_side_and_high_detail_upscale(self):
        source = Image.new("RGB", (1024, 768), (10, 20, 30))
        grid = snap_to_grid(source, 256)
        self.assertEqual(grid.size, (256, 192))
        out = make_pixelart(grid, colors=0, target=(1024, 1024))
        self.assertEqual(out.size, (1024, 1024))
        self.assertEqual(out.getpixel((0, 0)), out.getpixel((3, 3)))
        large = snap_to_grid(Image.new("RGB", (2048, 1536), (10, 20, 30)), 1024)
        self.assertEqual(large.size, (1024, 768))
        maximum = snap_to_grid(Image.new("RGB", (4096, 3072), (10, 20, 30)), 2048)
        self.assertEqual(maximum.size, (2048, 1536))
        with self.assertRaisesRegex(ValueError, "2048"):
            snap_to_grid(source, 2049)


class SpriteSheetTest(unittest.TestCase):
    def test_tiles_frames(self):
        frames = [Image.new("RGBA", (8, 8), (i, 0, 0, 255)) for i in range(4)]
        sheet = sprite_sheet(frames, cols=2, rows=2, padding=1)
        self.assertEqual(sheet.size, (2 * 8 + 1, 2 * 8 + 1))
        self.assertEqual(sheet.getpixel((0, 0)), (0, 0, 0, 255))
        self.assertEqual(sheet.getpixel((9, 0)), (1, 0, 0, 255))

    def test_empty_raises(self):
        with self.assertRaises(ValueError):
            sprite_sheet([])


class CutoutAndMattingTest(unittest.TestCase):
    def test_pipeline_upscales_mask_on_the_same_grid_and_canvas(self):
        image = Image.new("RGB", (2, 2), (10, 20, 30))
        image.putpixel((1, 0), (200, 40, 60))
        mask = Image.new("L", (2, 2), 0)
        mask.putpixel((1, 0), 255)
        for target in ((8, 8), (10, 8)):
            with self.subTest(target=target):
                result = build_pixelart_pipeline(include_cutout=True).run({
                    "image": image, "palette": 0, "target": target,
                    "cutout": True, "mask": mask, "cutout_mode": "layer",
                })
                cutout = result["cutout_image"]
                self.assertEqual(cutout.size, target)
                alpha = cutout.getchannel("A")
                left = (target[0] - 8) // 2
                self.assertEqual(alpha.getpixel((0, 0)), 0)
                self.assertEqual(alpha.getpixel((left + 5, 1)), 255)
                self.assertEqual(alpha.getpixel((left + 3, 1)), 0)
                self.assertEqual(alpha.getpixel((left + 7, 3)), 255)

    def test_applies_mask(self):
        img = Image.new("RGB", (4, 4), (255, 0, 0))
        mask = Image.new("L", (4, 4), 128)
        out = cutout_alpha(img, mask)
        self.assertEqual(out.mode, "RGBA")
        self.assertEqual(out.getchannel("A").getextrema(), (128, 128))
        self.assertEqual(out.getpixel((0, 0))[:3], (255, 0, 0))

    def test_border_flood_and_dehalo_preserve_white_badge_frame_and_strip_thin_halo(self):
        # Case A (906a3c22): dusty purple outer BG (165,104,159) + thick 14px white badge border.
        badge = Image.new("RGB", (160, 160), (165, 104, 159))
        draw = ImageDraw.Draw(badge)
        draw.rounded_rectangle((20, 20, 139, 139), radius=18, fill=(255, 255, 255))
        draw.rounded_rectangle((34, 34, 125, 125), radius=10, fill=(55, 70, 130))
        flood = border_flood_mask(badge)
        self.assertIsNotNone(flood)
        badge_mask, dominant, uniformity = flood
        self.assertEqual(dominant, (165, 104, 159))
        self.assertEqual(uniformity, 1.0)
        # Bottom white badge rim must remain 100% intact even with dehalo enabled!
        dehaloed_badge = peel_sticker_halo(badge, badge_mask, width=2)
        self.assertEqual(dehaloed_badge.getpixel((80, 138)), 255)
        self.assertEqual(dehaloed_badge.getpixel((80, 22)), 255)
        self.assertEqual(dehaloed_badge.getpixel((5, 5)), 0)

        # Case B (25a9a01a): slate blue outer BG (128,152,176) + boat + distinct water base + 2px white sticker halo.
        boat = Image.new("RGB", (160, 160), (128, 152, 176))
        bdraw = ImageDraw.Draw(boat)
        bdraw.rectangle((38, 48, 121, 117), fill=(248, 248, 248))  # 2px white sticker halo
        bdraw.rectangle((40, 50, 119, 95), fill=(190, 55, 35))     # boat hull
        bdraw.rectangle((40, 96, 119, 115), fill=(28, 92, 168))    # water base
        boat_flood = border_flood_mask(boat)
        self.assertIsNotNone(boat_flood)
        boat_mask = boat_flood[0]
        self.assertEqual(boat_mask.getpixel((80, 108)), 255)       # water base preserved!
        cleaned_boat = peel_sticker_halo(boat, boat_mask, width=2)
        self.assertEqual(cleaned_boat.getpixel((39, 80)), 0)       # 2px white halo stripped!
        self.assertEqual(cleaned_boat.getpixel((80, 70)), 255)     # hull preserved!
        self.assertEqual(cleaned_boat.getpixel((80, 108)), 255)    # water base still preserved!

    def test_apple_vision_gpu_matting_when_available(self):
        if not vision_matting_available():
            self.skipTest("macOS Apple Vision matting unavailable on this platform")
        # Non-uniform split/gradient backdrop where border flood-fill does not apply.
        scene = Image.new("RGB", (256, 256))
        for y in range(256):
            for x in range(256):
                scene.putpixel((x, y), (30 + (x * 160) // 255, 45 + (y * 120) // 255, 110))
        draw = ImageDraw.Draw(scene)
        draw.rounded_rectangle((64, 56, 192, 200), radius=24, fill=(240, 195, 50),
                               outline=(255, 255, 255), width=6)
        draw.ellipse((96, 88, 160, 152), fill=(200, 45, 35))
        matte = vision_foreground_mask(scene)
        self.assertEqual(matte.size, (256, 256))
        self.assertEqual(matte.mode, "L")
        self.assertLess(matte.getpixel((4, 4)), 32)
        self.assertGreater(matte.getpixel((128, 128)), 220)


if __name__ == "__main__":
    unittest.main()
