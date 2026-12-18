import unittest

from PIL import Image

from fluxibri.pixelart import make_pixelart, nearest_upscale, palette_lock


def sample(size=(32, 32)):
    image = Image.new("RGB", size)
    for x in range(size[0]):
        for y in range(size[1]):
            image.putpixel((x, y), (x * 8 % 256, y * 8 % 256, (x + y) * 4 % 256))
    return image


class PixelArtTest(unittest.TestCase):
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


if __name__ == "__main__":
    unittest.main()
