import importlib.util
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

from PIL import Image, ImageDraw


SCRIPT = Path(__file__).resolve().parents[2] / "workers/pixelart/gradient_segmenter.py"
spec = importlib.util.spec_from_file_location("gradient_segmenter", SCRIPT)
segmenter = importlib.util.module_from_spec(spec)
spec.loader.exec_module(segmenter)


def example():
    image = Image.new("RGB", (96, 96))
    for y in range(image.height):
        for x in range(image.width):
            value = 205 + (x * 25 // 95) + (y * 15 // 95)
            image.putpixel((x, y), (value, value, value))
    draw = ImageDraw.Draw(image)
    draw.rectangle((30, 25, 65, 75), fill=(30, 50, 80))
    draw.rectangle((42, 40, 50, 48), fill=(225, 225, 225))
    return image


class GradientSegmenterTest(unittest.TestCase):
    def test_gradient_and_enclosed_pale_detail(self):
        mask = segmenter.gradient_mask(example())
        self.assertEqual(mask.mode, "L")
        for corner in ((0, 0), (95, 0), (0, 95), (95, 95)):
            self.assertEqual(mask.getpixel(corner), 0)
        self.assertEqual(mask.getpixel((32, 30)), 255)
        self.assertEqual(mask.getpixel((46, 44)), 255)

    def test_rejects_colored_corners_and_uniform_background(self):
        for image in (Image.new("RGB", (96, 96), (0, 180, 0)),
                      Image.new("RGB", (96, 96), (220, 220, 220))):
            with self.assertRaises(ValueError):
                segmenter.gradient_mask(image)

    def test_cli_writes_mask_and_failure_leaves_no_output(self):
        with tempfile.TemporaryDirectory() as folder:
            source = Path(folder) / "input.png"
            result = Path(folder) / "mask.png"
            example().save(source)
            run = subprocess.run([sys.executable, str(SCRIPT), str(source), str(result)],
                                 capture_output=True, check=False)
            self.assertEqual(run.returncode, 0, run.stderr)
            with Image.open(result) as image:
                self.assertEqual((image.mode, image.getpixel((0, 0))), ("L", 0))
            result.unlink()
            Image.new("RGB", (96, 96), (220, 220, 220)).save(source)
            run = subprocess.run([sys.executable, str(SCRIPT), str(source), str(result)],
                                 capture_output=True, check=False)
            self.assertNotEqual(run.returncode, 0)
            self.assertFalse(result.exists())


if __name__ == "__main__":
    unittest.main()
