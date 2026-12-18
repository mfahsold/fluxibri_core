"""Pixel-art helpers: palette locking and nearest-neighbor upscaling.

These are pure functions over Pillow images so they can be tested without a
model. The worker composes them after generating the base 1024x1024 image.
"""

from __future__ import annotations

from PIL import Image


def palette_lock(image: Image.Image, colors: int = 16) -> Image.Image:
    """Reduce the image to at most ``colors`` colours (nearest palette)."""
    if colors < 2 or colors > 256:
        raise ValueError("colors must be between 2 and 256")
    if image.mode not in ("RGB", "RGBA"):
        image = image.convert("RGB")
    has_alpha = image.mode == "RGBA"
    if has_alpha:
        rgb = image.convert("RGB")
        alpha = image.getchannel("A")
    else:
        rgb = image
        alpha = None
    quantized = rgb.quantize(colors=colors, method=Image.Quantize.MEDIANCUT)
    result = quantized.convert("RGB")
    if has_alpha:
        result.putalpha(alpha)
    return result


def nearest_upscale(image: Image.Image, target_width: int, target_height: int) -> Image.Image:
    """Scale up using nearest neighbour, preserving the pixel grid."""
    if target_width < image.width or target_height < image.height:
        raise ValueError("target must be >= source size")
    if target_width % image.width != 0 or target_height % image.height != 0:
        raise ValueError("target must be an integer multiple of source size")
    return image.resize((target_width, target_height), Image.Resampling.NEAREST)


def make_pixelart(base: Image.Image, *, colors: int = 16,
                  target: tuple[int, int] = (2048, 2048)) -> Image.Image:
    """Full pipeline: palette lock + nearest upscale."""
    locked = palette_lock(base, colors)
    return nearest_upscale(locked, target[0], target[1])
