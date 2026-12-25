"""Pixel-art helpers: palette locking, nearest-neighbor upscaling, and cutouts.

These are pure functions over Pillow images so they can be tested without a
model. The worker composes them after generating or converting a base sprite.
"""

from __future__ import annotations

from PIL import Image, ImageChops, ImageFilter

from .pixelart_quality import clean_binary_mask
from .print_profile import (
    EXPLICIT_PRINT_MIN_NATIVE_SIZE,
    PRINT_DEFAULT_MIN_HOLE_PIXELS,
    PRINT_DEFAULT_MIN_ISLAND_PIXELS,
    PRINT_MIN_NATIVE_SIZE,
    PRINT_PROFILE,
    print_profile_defaults,
)


MAX_NATIVE_SIZE = 2048
NATIVE_SIZE_PRESETS = (128, 192, 256, 320, 512, 640, 768, 1000, 1024, 1536, 2000, 2048)

_QUANTIZERS = {
    "mediancut": Image.Quantize.MEDIANCUT,
    "maxcoverage": Image.Quantize.MAXCOVERAGE,
    "fastoctree": Image.Quantize.FASTOCTREE,
    "libimagequant": Image.Quantize.LIBIMAGEQUANT,
}
_SMOOTH_GRADIENT_DITHERS = frozenset({
    "smooth-gradients",
    "smooth_gradients",
    "gradient-ordered",
    "gradient-bayer",
    "gradient_bayer",
})
_DITHERS = {
    "none": Image.Dither.NONE,
    "ordered": Image.Dither.ORDERED,
    "bayer": Image.Dither.ORDERED,
    "rasterize": Image.Dither.RASTERIZE,
    "floyd": Image.Dither.FLOYDSTEINBERG,
    "floyd-steinberg": Image.Dither.FLOYDSTEINBERG,
}
ALL_DITHER_NAMES = tuple(sorted(set(_DITHERS) | set(_SMOOTH_GRADIENT_DITHERS)))


def _quantizer_method(value):
    if value is None:
        return Image.Quantize.MEDIANCUT
    if not isinstance(value, str) or value.lower() not in _QUANTIZERS:
        raise ValueError("quantizer must be mediancut, maxcoverage, fastoctree or libimagequant")
    return _QUANTIZERS[value.lower()]


def _is_smooth_gradient_dither(value) -> bool:
    return isinstance(value, str) and value.lower() in _SMOOTH_GRADIENT_DITHERS


def _dither_mode(value):
    if value is None:
        return Image.Dither.NONE
    if _is_smooth_gradient_dither(value):
        return Image.Dither.NONE
    if not isinstance(value, str) or value.lower() not in _DITHERS:
        raise ValueError(
            "dither must be none, ordered, smooth-gradients, rasterize or floyd-steinberg"
        )
    return _DITHERS[value.lower()]


def _smooth_gradient_mask(rgb: Image.Image) -> Image.Image:
    """Detect smooth continuous-tone gradient spans while excluding flat fills and hard edges.

    Ordered Bayer dithering is permitted only where:
    1. A 9x9 neighbourhood has non-trivial tonal travel (>= 6 levels), so flat
       solid blocks keep zero dither noise, and
    2. No 3x3 sharp step (> 24 levels) occurs within a 2-cell guard band, so
       outlines, badge rims, typography, and hard silhouettes stay razor-sharp.
    """
    if rgb.width < 9 or rgb.height < 9:
        return Image.new("L", rgb.size, 0)
    channels = rgb.split()[:3]
    edge_3 = Image.new("L", rgb.size, 0)
    span_9 = Image.new("L", rgb.size, 0)
    for ch in channels:
        c_edge = ImageChops.subtract(
            ch.filter(ImageFilter.MaxFilter(3)),
            ch.filter(ImageFilter.MinFilter(3)),
        )
        c_span = ImageChops.subtract(
            ch.filter(ImageFilter.MaxFilter(9)),
            ch.filter(ImageFilter.MinFilter(9)),
        )
        edge_3 = ImageChops.lighter(edge_3, c_edge)
        span_9 = ImageChops.lighter(span_9, c_span)

    hard_edge = edge_3.point(lambda v: 255 if v > 24 else 0)
    guarded_edge = hard_edge.filter(ImageFilter.MaxFilter(5))
    not_near_edge = guarded_edge.point(lambda v: 0 if v else 255)
    has_gradient = span_9.point(lambda v: 255 if v >= 6 else 0)
    candidate = ImageChops.darker(has_gradient, not_near_edge)
    return candidate.filter(ImageFilter.MinFilter(3)).filter(ImageFilter.MaxFilter(3))


def _foreground_mask(image, mask=None):
    if mask is not None:
        mask = mask.convert("L")
        if mask.size != image.size:
            mask = mask.resize(image.size, Image.Resampling.NEAREST)
        return mask.point(lambda value: 255 if value > 0 else 0)
    if "A" in image.getbands():
        return image.getchannel("A").point(lambda value: 255 if value > 0 else 0)
    return None


def _build_foreground_palette_image(rgb: Image.Image, selected_mask: Image.Image,
                                    colors: int, method) -> Image.Image | None:
    raw = rgb.tobytes()
    fg = list(selected_mask.getdata())
    pixels = bytearray()
    count = 0
    for index, value in enumerate(fg):
        if value:
            offset = index * 3
            pixels.extend(raw[offset:offset + 3])
            count += 1
    if not count:
        return None
    max_sample = 262144
    step = max(1, count // max_sample)
    sampled = bytearray()
    taken = 0
    for i in range(0, count, step):
        sampled.extend(pixels[i * 3:(i + 1) * 3])
        taken += 1
    cols = min(512, taken)
    rows = (taken + cols - 1) // cols
    padded = bytes(sampled) + bytes(sampled[-3:]) * (cols * rows - taken)
    sample = Image.frombytes("RGB", (cols, rows), padded)
    return sample.quantize(colors=colors, method=method, dither=Image.Dither.NONE)


def palette_lock(image: Image.Image, colors: int = 16, *, quantizer="mediancut",
                 dither="none", mask=None, foreground_aware=False) -> Image.Image:
    """Reduce the image to at most ``colors`` colours (nearest palette).

    ``colors=0`` skips quantization for a true-colour print. A foreground mask
    (or the alpha channel with ``foreground_aware``) keeps large flat
    backgrounds from consuming palette entries; dithering defaults to none so
    pixel-art edges stay crisp, while ``dither="smooth-gradients"`` scopes
    ordered Bayer dithering strictly to smooth low-frequency gradient regions.
    """
    if type(colors) is not int or not (colors == 0 or 2 <= colors <= 256):
        raise ValueError("colors must be 0 (lossless) or between 2 and 256")
    if image.mode not in ("RGB", "RGBA"):
        image = image.convert("RGBA" if "A" in image.getbands() else "RGB")
    if colors == 0:
        return image.copy()
    has_alpha = image.mode == "RGBA"
    rgb = image.convert("RGB")
    alpha = image.getchannel("A") if has_alpha else None
    method = _quantizer_method(quantizer)
    smooth_gradients = _is_smooth_gradient_dither(dither)
    dither_mode = _dither_mode(dither)
    selected_mask = None
    if foreground_aware or mask is not None:
        selected_mask = _foreground_mask(image, mask=mask)

    palette_image = None
    if selected_mask is not None:
        palette_image = _build_foreground_palette_image(rgb, selected_mask, colors, method)

    if smooth_gradients:
        if palette_image is None:
            palette_image = rgb.quantize(colors=colors, method=method, dither=Image.Dither.NONE)
        flat = rgb.quantize(palette=palette_image, dither=Image.Dither.NONE).convert("RGB")
        ordered = rgb.quantize(palette=palette_image, dither=Image.Dither.ORDERED).convert("RGB")
        grad_mask = _smooth_gradient_mask(rgb)
        if selected_mask is not None:
            grad_mask = ImageChops.darker(grad_mask, selected_mask)
        result = Image.composite(ordered, flat, grad_mask)
    elif palette_image is not None:
        result = rgb.quantize(palette=palette_image, dither=dither_mode).convert("RGB")
    else:
        result = rgb.quantize(colors=colors, method=method, dither=dither_mode).convert("RGB")

    if has_alpha:
        result.putalpha(alpha)
    return result


def _scale_mask(image_size, mask: Image.Image, target_width: int,
                target_height: int) -> Image.Image:
    """Scale a binary/native-grid mask with the same geometry as the pixels."""
    if target_width <= 0 or target_height <= 0:
        raise ValueError("target must be positive")
    width, height = image_size
    if target_width % width == 0 and target_height % height == 0:
        return mask.resize((target_width, target_height), Image.Resampling.NEAREST)
    scale = min(target_width // width, target_height // height)
    if scale < 1:
        raise ValueError("target must be >= source size")
    scaled = mask.resize((width * scale, height * scale), Image.Resampling.NEAREST)
    canvas = Image.new(mask.mode, (target_width, target_height), 0)
    canvas.paste(scaled, ((target_width - scaled.width) // 2,
                          (target_height - scaled.height) // 2))
    return canvas


def nearest_upscale(image: Image.Image, target_width: int, target_height: int) -> Image.Image:
    """Scale up using nearest neighbour, preserving the pixel grid."""
    if target_width < image.width or target_height < image.height:
        raise ValueError("target must be >= source size")
    if target_width % image.width != 0 or target_height % image.height != 0:
        raise ValueError("target must be an integer multiple of source size")
    return image.resize((target_width, target_height), Image.Resampling.NEAREST)


def _border_background(image: Image.Image):
    rgb = image.convert("RGB")
    width, height = rgb.size
    step_x = max(1, width // 256)
    step_y = max(1, height // 256)
    samples = []
    for x in range(0, width, step_x):
        samples.append(rgb.getpixel((x, 0)))
        samples.append(rgb.getpixel((x, height - 1)))
    for y in range(0, height, step_y):
        samples.append(rgb.getpixel((0, y)))
        samples.append(rgb.getpixel((width - 1, y)))
    channels = []
    for channel in range(3):
        values = sorted(pixel[channel] for pixel in samples)
        channels.append(values[len(values) // 2])
    return tuple(channels)


def nearest_upscale_to_canvas(image: Image.Image, target_width: int, target_height: int,
                              *, background=None) -> Image.Image:
    """Nearest-scale by an integer factor and centre on a delivery canvas.

    Opaque RGB canvases inherit the median border colour instead of black
    letterbox bars; RGBA canvases stay transparent unless a background is
    supplied explicitly.
    """
    if target_width <= 0 or target_height <= 0:
        raise ValueError("target must be positive")
    scale = min(target_width // image.width, target_height // image.height)
    if scale < 1:
        raise ValueError("target must be >= source size")
    scaled = image.resize((image.width * scale, image.height * scale), Image.Resampling.NEAREST)
    canvas_mode = "RGBA" if "A" in image.getbands() else "RGB"
    if background is None:
        canvas_color = (0, 0, 0, 0) if canvas_mode == "RGBA" else _border_background(image)
    elif canvas_mode == "RGBA":
        canvas_color = tuple(background) if len(background) == 4 else tuple(background) + (255,)
    else:
        canvas_color = tuple(background[:3])
    canvas = Image.new(canvas_mode, (target_width, target_height), canvas_color)
    canvas.paste(scaled.convert(canvas_mode),
                 ((target_width - scaled.width) // 2, (target_height - scaled.height) // 2))
    return canvas


def snap_to_grid(image: Image.Image, native_size: int) -> Image.Image:
    """Downscale a high-resolution base to a native pixel-art grid."""
    if type(native_size) is not int or not 12 <= native_size <= MAX_NATIVE_SIZE:
        raise ValueError("native_size must be between 12 and %d" % MAX_NATIVE_SIZE)
    width, height = image.size
    scale = native_size / max(width, height)
    target = (max(1, min(native_size, round(width * scale))),
              max(1, min(native_size, round(height * scale))))
    resample = Image.Resampling.LANCZOS if scale <= 1 else Image.Resampling.NEAREST
    return image.resize(target, resample)


def valid_print_native_grids(source_size, target, *, minimum=EXPLICIT_PRINT_MIN_NATIVE_SIZE,
                             maximum=MAX_NATIVE_SIZE) -> list[int]:
    """Return sorted exact integer native grids (long side) valid for ``source_size`` and ``target``."""
    sw, sh = (int(source_size[0]), int(source_size[1]))
    tw, th = (int(target[0]), int(target[1]))
    if min(sw, sh, tw, th) < 1:
        return []
    grids: list[int] = []
    largest_scale = max(2, min(tw, th) // 12)
    for scale in range(2, largest_scale + 1):
        if tw % scale or th % scale:
            continue
        grid = (tw // scale, th // scale)
        native = max(grid)
        if native < minimum or native > maximum or native > max(sw, sh):
            continue
        factor = native / max(sw, sh)
        snapped = (max(1, min(native, round(sw * factor))),
                   max(1, min(native, round(sh * factor))))
        if snapped == grid:
            grids.append(native)
    return sorted(set(grids))


def auto_native_grid(source_size, target, *, minimum=12, maximum=MAX_NATIVE_SIZE):
    """Pick the largest exact native grid for a print target and source.

    The grid must preserve the source aspect, divide the target exactly at an
    integer scale of at least 2, fit within ``maximum`` and not exceed the
    source's longest side (so nearest scaling never invents detail). Returns
    ``(native_size, scale)`` or ``None`` when no exact grid exists.
    """
    sw, sh = (int(source_size[0]), int(source_size[1]))
    tw, th = (int(target[0]), int(target[1]))
    if min(sw, sh, tw, th) < 1:
        return None
    largest_scale = max(2, min(tw, th) // 12)
    for scale in range(2, largest_scale + 1):
        if tw % scale or th % scale:
            continue
        grid = (tw // scale, th // scale)
        native = max(grid)
        if native < minimum or native > maximum or native > max(sw, sh):
            continue
        factor = native / max(sw, sh)
        snapped = (max(1, min(native, round(sw * factor))),
                   max(1, min(native, round(sh * factor))))
        if snapped == grid:
            return native, scale
    return None


def plan_print_native_grid(
    source_size,
    target,
    *,
    target_native_grid: int | None = None,
    max_native_grid: int | None = None,
    minimum: int = PRINT_MIN_NATIVE_SIZE,
    maximum: int = MAX_NATIVE_SIZE,
):
    """Resolve the exact native grid for ``pxltshirt-print``.

    When ``target_native_grid`` is provided (e.g. ``512`` on a ``1536x1536``
    Stage-1 render targeting ``4096x4096`` for chunky ``8x`` DTF clusters),
    that exact grid is validated against ``target`` and ``source_size`` using
    ``EXPLICIT_PRINT_MIN_NATIVE_SIZE`` (128). When ``max_native_grid`` is
    provided (e.g. ``768``), the largest exact divisor ``<= max_native_grid``
    is chosen automatically.
    """
    if target_native_grid is not None:
        if target_native_grid < EXPLICIT_PRINT_MIN_NATIVE_SIZE or target_native_grid > maximum:
            return None
        return auto_native_grid(
            source_size,
            target,
            minimum=target_native_grid,
            maximum=target_native_grid,
        )
    if max_native_grid is not None:
        cap = min(maximum, max_native_grid)
        if cap < EXPLICIT_PRINT_MIN_NATIVE_SIZE:
            return None
        return auto_native_grid(
            source_size,
            target,
            minimum=EXPLICIT_PRINT_MIN_NATIVE_SIZE,
            maximum=cap,
        )
    return auto_native_grid(source_size, target, minimum=minimum, maximum=maximum)


def make_pixelart(base: Image.Image, *, colors: int = 16,
                  target: tuple[int, int] = (2048, 2048), quantizer="mediancut",
                  dither="none", mask=None, foreground_aware=False) -> Image.Image:
    """Full pipeline: palette lock + nearest upscale (or centred canvas upscale)."""
    locked = palette_lock(base, colors, quantizer=quantizer, dither=dither,
                          mask=mask, foreground_aware=foreground_aware)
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
    ctx["image"] = palette_lock(
        image, colors=colors,
        quantizer=ctx.get("quantizer", "mediancut"),
        dither=ctx.get("dither", "none"),
        mask=ctx.get("palette_mask"),
        foreground_aware=bool(ctx.get("palette_foreground", False)),
    )
    ctx["palette"] = colors
    return ctx


def _step_pixel_cleanup(ctx):
    """Clean the native mask and snapshot native state for print QA.

    Runs on the native grid right after palette lock and before nearest
    upscaling, so cleanup cost never scales with the delivery canvas.
    """
    image = ctx["image"]
    mask = ctx.get("mask")
    ctx = dict(ctx)
    stats = None
    if mask is not None and ctx.get("pixel_cleanup"):
        cleaned, stats = clean_binary_mask(
            mask,
            min_island_pixels=int(ctx.get("min_island_pixels", PRINT_DEFAULT_MIN_ISLAND_PIXELS)),
            min_hole_pixels=int(ctx.get("min_hole_pixels", PRINT_DEFAULT_MIN_HOLE_PIXELS)),
        )
        ctx["mask"] = cleaned
        mask = cleaned
    ctx["cleanup_stats"] = stats
    ctx["native_image"] = image.copy()
    ctx["native_mask"] = mask.copy() if mask is not None else None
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
    mask = ctx.get("mask")
    if mask is not None:
        if mask.size == image.size:
            ctx["mask"] = _scale_mask(image.size, mask, tw, th)
        else:
            mask = mask.convert("L")
            if mask.size != image.size:
                mask = mask.resize(image.size, Image.Resampling.NEAREST)
            ctx["mask"] = _scale_mask(image.size, mask, tw, th)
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
        Step("pixel_cleanup", _step_pixel_cleanup),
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


def describe_pixelart_capabilities(*, renderer=False, segmenter=False, xpixel=False, sdxl=False,
                                   auto_matting=False, vision_matting=False,
                                   max_edge=2048, max_target_edge=5120,
                                   xpixel_bits=4, binary_alpha=True):
    """Return machine-readable capability metadata for worker discovery."""
    cutout_sources = ["mask", "reference_alpha"]
    cutout = bool(xpixel or segmenter or sdxl or auto_matting)
    if xpixel:
        cutout_sources.append("xpixel")
    if sdxl:
        cutout_sources.append("sdxl")
    if segmenter:
        cutout_sources.append("segmenter")
    if auto_matting:
        cutout_sources.append("border_flood")
        cutout_sources.append("corner_flood")
        if vision_matting:
            cutout_sources.append("vision")
    return {
        "operations": ["generate", "edit", "sprite-sheet"],
        "formats": ["png"],
        "palette_range": [0, 256],
        "palette_unquantized": 0,
        "quantizers": sorted(_QUANTIZERS),
        "dither_modes": ["none", "ordered", "smooth-gradients", "rasterize", "floyd-steinberg"],
        "target_range": [256, max_target_edge],
        "native_size_range": [12, MAX_NATIVE_SIZE],
        "native_size_presets": list(NATIVE_SIZE_PRESETS),
        "print_profiles": [PRINT_PROFILE],
        "print_profile_defaults": print_profile_defaults(),
        "decoupled_native_grid": True,
        "xpixel_native_size_range": [12, 96],
        "high_detail_grid": True,
        "variation_range": [0, 11],
        "max_edge": max_edge,
        "renderer": bool(renderer),
        "xpixel": bool(xpixel),
        "xpixel_bits": int(xpixel_bits),
        "sdxl": bool(sdxl),
        "auto_matting": bool(auto_matting),
        "vision_matting": bool(vision_matting),
        "cutout": cutout,
        "cutout_sources": cutout_sources,
        "cutout_strategies": ["auto", "border_flood", "corner_flood", "vision", "segmenter"],
        "dehalo": True,
        "pixel_cleanup": True,
        "quality_report": True,
        "outline_modes": [1, 2, 3],
        "layers": ["cutout", "soft_matte"],
        "cutout_contract": "RGBA layer + optional soft_matte layer + mask payload per operation contract",
        "cutout_bbox": True,
        "binary_alpha": bool(binary_alpha),
        "scale_factor": True,
        "memory_release": True,
    }
