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

def nearest_upscale_to_canvas(image: Image.Image, target_width: int, target_height: int) -> Image.Image:
    """Nearest-scale by an integer factor and center on an RGBA delivery canvas."""
    if target_width <= 0 or target_height <= 0:
        raise ValueError("target must be positive")
    scale = min(target_width // image.width, target_height // image.height)
    if scale < 1:
        raise ValueError("target must be >= source size")
    scaled = image.resize((image.width * scale, image.height * scale), Image.Resampling.NEAREST)
    canvas_mode = "RGBA" if "A" in image.getbands() else "RGB"
    canvas_color = (0, 0, 0, 0) if canvas_mode == "RGBA" else (0, 0, 0)
    canvas = Image.new(canvas_mode, (target_width, target_height), canvas_color)
    canvas.paste(
        scaled.convert(canvas_mode),
        ((target_width - scaled.width) // 2, (target_height - scaled.height) // 2),
        scaled.convert("RGBA").getchannel("A") if canvas_mode == "RGBA" else None,
    )
    return canvas


def make_pixelart(base: Image.Image, *, colors: int = 16,
                  target: tuple[int, int] = (2048, 2048)) -> Image.Image:
    """Full pipeline: palette lock + nearest upscale."""
    locked = palette_lock(base, colors)
    if target[0] % locked.width == 0 and target[1] % locked.height == 0:
        return nearest_upscale(locked, target[0], target[1])
    return nearest_upscale_to_canvas(locked, target[0], target[1])


def sprite_sheet(frames, *, cols=None, rows=None, padding=0):
    """Tile RGBA frames into one sheet. Returns a PIL image."""
    if not frames:
        raise ValueError("no frames")
    w, h = frames[0].size
    n = len(frames)
    if cols is None:
        cols = int(n ** 0.5) or 1
    if rows is None:
        rows = (n + cols - 1) // cols
    sheet = Image.new("RGBA", (cols * (w + padding) - padding,
                               rows * (h + padding) - padding), (0, 0, 0, 0))
    for i, frame in enumerate(frames):
        x = (i % cols) * (w + padding)
        y = (i // cols) * (h + padding)
        sheet.paste(frame.convert("RGBA"), (x, y))
    return sheet


def cutout_alpha(image, mask):
    """Apply a grayscale mask (0-255) as alpha channel."""
    if image.mode != "RGB":
        image = image.convert("RGB")
    mask = mask.convert("L")
    if mask.size != image.size:
        mask = mask.resize(image.size, Image.Resampling.NEAREST)
    out = image.convert("RGBA")
    out.putalpha(mask)
    return out
