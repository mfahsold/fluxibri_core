"""Pixel-art helpers: palette locking, nearest-neighbor upscaling, and cutouts.

These are pure functions over Pillow images so they can be tested without a
model. The worker composes them after generating or converting a base sprite.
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
    """Nearest-scale by an integer factor and center on an RGB/RGBA delivery canvas."""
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
    """Full pipeline: palette lock + nearest upscale (or centred canvas upscale)."""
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


# --- Pipeline integration -------------------------------------------------

def _step_palette_lock(ctx):
    image = ctx["image"]
    colors = int(ctx.get("palette", 32))
    ctx = dict(ctx)
    ctx["image"] = palette_lock(image, colors=colors)
    ctx["palette"] = colors
    return ctx


def _step_upscale(ctx):
    image = ctx["image"]
    target = ctx.get("target")
    if target is None:
        return ctx
    tw, th = (int(target[0]), int(target[1]))
    ctx = dict(ctx)
    if tw % image.width == 0 and th % image.height == 0:
        ctx["image"] = nearest_upscale(image, tw, th)
    else:
        ctx["image"] = nearest_upscale_to_canvas(image, tw, th)
    ctx["target"] = (tw, th)
    return ctx


def _make_cutout_step(default_segmenter=None):
    def _step_cutout(ctx):
        image = ctx["image"]
        mask = ctx.get("mask")
        if mask is None:
            segmenter = ctx.get("segmenter") or default_segmenter
            if callable(segmenter):
                mask = segmenter(image)
        if mask is None:
            return ctx
        cutout_image = cutout_alpha(image, mask)
        ctx = dict(ctx)
        layers = dict(ctx.get("layers") or {})
        layers["cutout"] = cutout_image
        ctx["layers"] = layers
        ctx["cutout_image"] = cutout_image
        ctx["cutout"] = True
        if ctx.get("cutout_mode", "replace") != "layer":
            ctx["image"] = cutout_image
        return ctx

    return _step_cutout


def build_pixelart_pipeline(*, include_cutout=False, segmenter=None):
    """Build the default pixel-art post-processing pipeline.

    The pipeline expects ``image`` in the context and optionally ``palette``,
    ``target`` (w, h), ``cutout``, ``mask``, ``segmenter``, and ``cutout_mode``
    (``"replace"`` updates ``image`` in place; ``"layer"`` keeps ``image``
    intact and emits the RGBA cutout in ``cutout_image`` and ``layers["cutout"]``).
    """
    from .pipeline import Pipeline, Step

    steps = [
        Step("palette_lock", _step_palette_lock),
        Step("nearest_upscale", _step_upscale, when=lambda ctx: ctx.get("target") is not None),
    ]
    if include_cutout:
        steps.append(Step(
            "cutout_alpha",
            _make_cutout_step(segmenter),
            when=lambda ctx: bool(ctx.get("cutout")) and (
                ctx.get("mask") is not None
                or callable(ctx.get("segmenter"))
                or callable(segmenter)
            ),
        ))
    return Pipeline("pixelart", steps)


def describe_pixelart_capabilities(*, renderer=False, segmenter=False, xpixel=False, sdxl=False, max_edge=2048):
    """Return machine-readable capability metadata for worker discovery.
    
    The "cutout" flag is True only when explicit cutout modes beyond the default "mask" source are enabled.
    Cutout sources: "mask" (default segmentation), "xpixel" (XL CLI), "segmenter" (CLI mask), "sdxl" (SDXL-based).
    The "layers" field describes the RGBA layer output format.
    """
    cutout_sources = ["mask"]
    cutout = bool(xpixel or segmenter or sdxl)  # True only for explicit modes
    if xpixel:
        cutout_sources.append("xpixel")
    if sdxl:
        cutout_sources.append("sdxl")
    if segmenter:
        cutout_sources.append("segmenter")
    return {
        "operations": ["generate", "edit", "sprite-sheet"],
        "formats": ["png"],
        "palette_range": [2, 256],
        "target_range": [256, 4096],
        "native_size_range": [12, 96],
        "variation_range": [0, 11],
        "max_edge": max_edge,
        "renderer": bool(renderer),
        "xpixel": bool(xpixel),
        "sdxl": bool(sdxl),
        "cutout": cutout,
        "cutout_sources": cutout_sources,
        "layers": ["cutout"],
        "cutout_contract": "RGBA layer + mask payload per operation contract",
    }
