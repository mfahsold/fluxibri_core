"""Foreground matting, border flood-fill, sticker de-haloing, and studio keying.

Shared between Stage-1 generation/editing (``workers/apple-image/server.py``)
and Stage-2 print pixel-art post-processing (``workers/pixelart/server.py``):

1. ``border_flood_mask`` extracts an exact 4-connected outer background when
   the perimeter is uniform, preserving interior motifs such as water bases or
   white rounded badge frames without semantic holes.
2. ``vision_foreground_mask`` invokes macOS 14+ Apple Vision
   (``VNGenerateForegroundInstanceMaskRequest``) on the Apple Neural Engine /
   Metal GPU to produce an 8-bit soft foreground alpha matte for complex photos
   and non-uniform backgrounds.
3. ``peel_sticker_halo`` optionally strips thin white die-cut sticker outlines
   around non-white interior motifs while leaving thick structural badge frames
   intact.
"""

from __future__ import annotations

from collections import deque
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
import threading

try:
    from PIL import Image, ImageChops, ImageFilter
except ImportError:  # pragma: no cover - stdlib-only callers still use parse_background_spec
    Image = ImageChops = ImageFilter = None  # type: ignore[assignment]


REPO_ROOT = Path(__file__).resolve().parents[1]
VISION_SWIFT_SOURCE = REPO_ROOT / "workers" / "vision_matte.swift"
VISION_BUILD_DIR = REPO_ROOT / "build" / "vision-matte.noindex"
VISION_BINARY = VISION_BUILD_DIR / "fluxibri-vision-matte"

BACKGROUND_PRESETS: dict[str, tuple[int, int, int]] = {
    "chroma": (224, 180, 0),          # #E0B400 marigold studio key
    "marigold": (224, 180, 0),
    "chroma-green": (0, 177, 64),
    "green": (0, 177, 64),
    "chroma-magenta": (255, 0, 255),
    "magenta": (255, 0, 255),
    "white": (255, 255, 255),
    "neutral": (216, 216, 216),
    "gray": (216, 216, 216),
    "grey": (216, 216, 216),
}
CUTOUT_STRATEGIES = ("auto", "border_flood", "corner_flood", "vision", "segmenter")
_HEX_COLOR_RE = re.compile(r"^#?([0-9a-fA-F]{6})$")
_vision_compile_lock = threading.Lock()


class ForegroundNotFoundError(RuntimeError):
    """Raised when an image contains no separable foreground subject (e.g. a full-bleed landscape)."""


def parse_background_spec(value: str | None) -> tuple[str, tuple[int, int, int] | None] | None:
    """Parse a studio background specification.

    Returns ``None`` when unset, ``("transparent", None)`` for transparent
    output, or ``("rgb", (r, g, b))`` for a named preset or ``#RRGGBB`` colour.
    """
    if value is None:
        return None
    if not isinstance(value, str):
        raise ValueError("background must be a preset name or #RRGGBB hex string")
    cleaned = value.strip().lower()
    if not cleaned:
        return None
    if cleaned == "transparent":
        return ("transparent", None)
    if cleaned in BACKGROUND_PRESETS:
        return ("rgb", BACKGROUND_PRESETS[cleaned])
    match = _HEX_COLOR_RE.fullmatch(cleaned)
    if match:
        hex_digits = match.group(1)
        rgb = (
            int(hex_digits[0:2], 16),
            int(hex_digits[2:4], 16),
            int(hex_digits[4:6], 16),
        )
        return ("rgb", rgb)
    raise ValueError(
        "background must be transparent, chroma, marigold, white, neutral, "
        "chroma-green, chroma-magenta, or #RRGGBB"
    )


def format_hex_rgb(rgb: tuple[int, int, int]) -> str:
    return "#%02X%02X%02X" % (int(rgb[0]), int(rgb[1]), int(rgb[2]))


def measure_perimeter_uniformity(
    image: Image.Image,
    *,
    tolerance: int = 18,
) -> tuple[tuple[int, int, int], float]:
    """Return ``(dominant_border_rgb, uniformity_ratio)`` across the 1px border."""
    rgb = image.convert("RGB")
    width, height = rgb.size
    if width < 2 or height < 2:
        pixel = rgb.getpixel((0, 0))
        return (int(pixel[0]), int(pixel[1]), int(pixel[2])), 1.0
    raw = rgb.tobytes()
    stride = width * 3
    samples: list[tuple[int, int, int]] = []
    for x in range(width):
        top = x * 3
        bot = (height - 1) * stride + x * 3
        samples.append((raw[top], raw[top + 1], raw[top + 2]))
        samples.append((raw[bot], raw[bot + 1], raw[bot + 2]))
    for y in range(1, height - 1):
        left = y * stride
        right = y * stride + (width - 1) * 3
        samples.append((raw[left], raw[left + 1], raw[left + 2]))
        samples.append((raw[right], raw[right + 1], raw[right + 2]))
    rs = sorted(p[0] for p in samples)
    gs = sorted(p[1] for p in samples)
    bs = sorted(p[2] for p in samples)
    mid = len(samples) // 2
    dominant = (rs[mid], gs[mid], bs[mid])
    matching = sum(
        1
        for r, g, b in samples
        if max(abs(r - dominant[0]), abs(g - dominant[1]), abs(b - dominant[2])) <= tolerance
    )
    return dominant, matching / max(1, len(samples))


def _flood_background_mask(
    rgb: Image.Image,
    dominant: tuple[int, int, int],
    *,
    tolerance: int,
    step_tolerance: int,
    seed_is_background=None,
) -> Image.Image | None:
    """Flood a 4-connected background region matching ``dominant`` from border seeds."""
    width, height = rgb.size
    raw = rgb.tobytes()
    dr, dg, db = dominant
    total = width * height
    visited = bytearray(total)
    queue: deque[int] = deque()

    def matches(idx: int) -> bool:
        off = idx * 3
        return (
            abs(raw[off] - dr) <= tolerance
            and abs(raw[off + 1] - dg) <= tolerance
            and abs(raw[off + 2] - db) <= tolerance
        )

    def try_seed(idx: int) -> None:
        if not visited[idx] and matches(idx) and (
            seed_is_background is None or seed_is_background(idx)
        ):
            visited[idx] = 1
            queue.append(idx)

    last_row = (height - 1) * width
    for x in range(width):
        try_seed(x)
        try_seed(last_row + x)
    for y in range(1, height - 1):
        row = y * width
        try_seed(row)
        try_seed(row + width - 1)

    max_drift = tolerance + 8
    while queue:
        idx = queue.popleft()
        off = idx * 3
        pr, pg, pb = raw[off], raw[off + 1], raw[off + 2]
        x = idx % width
        y = idx // width
        for valid, neighbor in (
            (x > 0, idx - 1),
            (x + 1 < width, idx + 1),
            (y > 0, idx - width),
            (y + 1 < height, idx + width),
        ):
            if not valid or visited[neighbor]:
                continue
            noff = neighbor * 3
            nr, ng, nb = raw[noff], raw[noff + 1], raw[noff + 2]
            if (abs(nr - dr) <= max_drift and abs(ng - dg) <= max_drift and abs(nb - db) <= max_drift
                    and abs(nr - pr) <= step_tolerance and abs(ng - pg) <= step_tolerance
                    and abs(nb - pb) <= step_tolerance):
                visited[neighbor] = 1
                queue.append(neighbor)

    bg_count = sum(visited)
    fg_ratio = 1.0 - (bg_count / max(1, total))
    if fg_ratio < 0.01 or fg_ratio > 0.985:
        return None
    lut = bytes((255, 0))
    mask_bytes = visited.translate(lut + bytes(254))
    return Image.frombytes("L", (width, height), bytes(mask_bytes))


def border_flood_mask(
    image: Image.Image,
    *,
    tolerance: int = 18,
    step_tolerance: int = 10,
    min_uniformity: float = 0.92,
) -> tuple[Image.Image, tuple[int, int, int], float] | None:
    """Extract a 4-connected foreground mask when the outer border is uniform.

    Returns ``(mask_L, border_rgb, uniformity)`` or ``None`` if the perimeter
    is not uniform enough or flood-fill fails to isolate a bounded subject.
    """
    if image.width < 4 or image.height < 4:
        return None
    rgb = image.convert("RGB")
    dominant, uniformity = measure_perimeter_uniformity(rgb, tolerance=tolerance)
    if uniformity < min_uniformity:
        return None
    mask = _flood_background_mask(
        rgb,
        dominant,
        tolerance=tolerance,
        step_tolerance=step_tolerance,
    )
    if mask is None:
        return None
    return mask, dominant, uniformity


def corner_flood_mask(
    image: Image.Image,
    *,
    tolerance: int = 18,
    step_tolerance: int = 10,
    min_corner_uniformity: float = 0.75,
) -> tuple[Image.Image, tuple[int, int, int], float] | None:
    """Recover light-corner backgrounds when the full perimeter is not uniform.

    Landscapes and full-bleed scenes often leave a near-uniform backdrop in
    the four corners while a subject, frame, or horizon touches one side. The
    strict perimeter test rejects that image, so this strategy samples the
    corner patches, takes their dominant colour, and floods only matching
    border pixels inward. Returns ``(mask_L, corner_rgb, uniformity)``.
    """
    if image.width < 8 or image.height < 8:
        return None
    rgb = image.convert("RGB")
    width, height = rgb.size
    patch_w = max(2, min(16, width // 8))
    patch_h = max(2, min(16, height // 8))
    raw = rgb.tobytes()
    channels = ([], [], [])
    for x0, y0 in (
        (0, 0),
        (width - patch_w, 0),
        (0, height - patch_h),
        (width - patch_w, height - patch_h),
    ):
        for y in range(y0, y0 + patch_h):
            row = y * width * 3
            for x in range(x0, x0 + patch_w):
                off = row + x * 3
                channels[0].append(raw[off])
                channels[1].append(raw[off + 1])
                channels[2].append(raw[off + 2])
    if not channels[0]:
        return None
    count = len(channels[0])
    dominant = tuple(sorted(channel)[count // 2] for channel in channels)
    matching = sum(
        1
        for i in range(count)
        if max(abs(channels[0][i] - dominant[0]),
               abs(channels[1][i] - dominant[1]),
               abs(channels[2][i] - dominant[2])) <= tolerance
    )
    uniformity = matching / max(1, count)
    if uniformity < min_corner_uniformity:
        return None

    def corner_seed(idx: int) -> bool:
        x = idx % width
        y = idx // width
        return (
            not (patch_w <= x < width - patch_w and patch_h <= y < height - patch_h)
        )

    mask = _flood_background_mask(
        rgb,
        dominant,
        tolerance=tolerance,
        step_tolerance=step_tolerance,
        seed_is_background=corner_seed,
    )
    if mask is None:
        return None
    return mask, dominant, uniformity


def peel_sticker_halo(
    image: Image.Image,
    mask: Image.Image,
    *,
    width: int = 2,
    white_min: int = 228,
    max_chroma: int = 26,
    bg_rgb: tuple[int, int, int] | None = None,
) -> Image.Image:
    """Peel thin white die-cut sticker outlines without chewing thick white frames."""
    if width < 1:
        return mask
    rgb = image.convert("RGB")
    if mask.size != rgb.size:
        mask = mask.resize(rgb.size, Image.Resampling.NEAREST)
    binary = mask.convert("L").point(lambda v: 255 if v >= 128 else 0)
    if bg_rgb is None:
        bg_rgb, _ = measure_perimeter_uniformity(rgb)
    if min(bg_rgb) >= 218 and (max(bg_rgb) - min(bg_rgb)) <= 24:
        return mask

    r_ch, g_ch, b_ch = rgb.split()
    min_rgb = ImageChops.darker(ImageChops.darker(r_ch, g_ch), b_ch)
    max_rgb = ImageChops.lighter(ImageChops.lighter(r_ch, g_ch), b_ch)
    chroma = ImageChops.subtract(max_rgb, min_rgb)

    near_white = ImageChops.darker(
        min_rgb.point(lambda v: 255 if v >= white_min else 0),
        chroma.point(lambda v: 255 if v <= max_chroma else 0),
    )
    non_white_fg = ImageChops.darker(
        binary,
        ImageChops.lighter(
            min_rgb.point(lambda v: 255 if v < 205 else 0),
            chroma.point(lambda v: 255 if v > 32 else 0),
        ),
    )
    kernel = 2 * (min(6, width) + 2) + 1
    near_colored_interior = non_white_fg.filter(ImageFilter.MaxFilter(kernel))

    current = binary
    for _ in range(min(6, width)):
        eroded = current.filter(ImageFilter.MinFilter(3))
        rim = ImageChops.subtract(current, eroded)
        peel = ImageChops.darker(rim, ImageChops.darker(near_white, near_colored_interior))
        if peel.getbbox() is None:
            break
        current = ImageChops.subtract(current, peel)
    if current.getbbox() is None:
        return mask
    return current


def vision_matting_available() -> bool:
    """Return True when macOS 14+ Apple Vision matting can be built or executed."""
    if sys.platform != "darwin":
        return False
    if VISION_BINARY.is_file() and os.access(VISION_BINARY, os.X_OK):
        return True
    return VISION_SWIFT_SOURCE.is_file() and shutil.which("swiftc") is not None


def _ensure_vision_binary(timeout: int = 45) -> Path:
    if sys.platform != "darwin" or not VISION_SWIFT_SOURCE.is_file():
        raise RuntimeError("Apple Vision foreground matting is unavailable on this host.")
    with _vision_compile_lock:
        if (VISION_BINARY.is_file()
                and os.access(VISION_BINARY, os.X_OK)
                and VISION_BINARY.stat().st_mtime >= VISION_SWIFT_SOURCE.stat().st_mtime):
            return VISION_BINARY
        swiftc = shutil.which("swiftc")
        if not swiftc:
            raise RuntimeError("swiftc is required to compile the Apple Vision matting helper.")
        VISION_BUILD_DIR.mkdir(parents=True, exist_ok=True)
        fd, tmp_name = tempfile.mkstemp(prefix="fluxibri-vision-matte-", dir=VISION_BUILD_DIR)
        os.close(fd)
        tmp_path = Path(tmp_name)
        try:
            subprocess.run(
                [swiftc, "-O", str(VISION_SWIFT_SOURCE), "-o", str(tmp_path)],
                stdin=subprocess.DEVNULL,
                stdout=subprocess.DEVNULL,
                stderr=subprocess.PIPE,
                check=True,
                timeout=timeout,
            )
            tmp_path.chmod(0o755)
            os.replace(tmp_path, VISION_BINARY)
        except Exception:
            tmp_path.unlink(missing_ok=True)
            raise
        return VISION_BINARY


def vision_foreground_mask(image: Image.Image, *, timeout: int = 30) -> Image.Image:
    """Compute an 8-bit soft foreground alpha matte via Apple Vision (ANE/GPU)."""
    binary = _ensure_vision_binary()
    with tempfile.TemporaryDirectory(prefix="fluxibri-vision-matte-") as tmp:
        folder = Path(tmp)
        src = folder / "input.png"
        dst = folder / "mask.png"
        image.convert("RGB").save(src, format="PNG")
        proc = subprocess.run(
            [str(binary), str(src), str(dst)],
            cwd=folder,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.PIPE,
            timeout=timeout,
        )
        if proc.returncode != 0:
            detail = (proc.stderr or b"").decode("utf-8", errors="replace").strip()
            if proc.returncode == 5:
                raise ForegroundNotFoundError(
                    detail or "No foreground subject was detected by Apple Vision."
                )
            raise RuntimeError(detail or ("vision matting exited with %d" % proc.returncode))
        with Image.open(dst, formats=("PNG",)) as raw_mask:
            mask = raw_mask.convert("L")
            if mask.size != image.size:
                mask = mask.resize(image.size, Image.Resampling.BILINEAR)
            return mask


def auto_foreground_mask(
    image: Image.Image,
    *,
    strategy: str = "auto",
    tolerance: int = 18,
    min_uniformity: float = 0.92,
    segmenter_fn=None,
    vision_fn=None,
) -> tuple[Image.Image | None, str | None]:
    """Select and run the best foreground mask extractor for ``image``."""
    mode = (strategy or "auto").strip().lower()
    if mode not in CUTOUT_STRATEGIES:
        raise ValueError(
            "cutout_strategy must be auto, border_flood, corner_flood, vision, or segmenter"
        )

    if mode == "auto" and "A" in image.getbands():
        alpha = image.getchannel("A")
        low, high = alpha.getextrema()
        if low < 255 and high > 0:
            return alpha, "reference_alpha"

    if mode in ("auto", "border_flood"):
        flood = border_flood_mask(image, tolerance=tolerance, min_uniformity=min_uniformity)
        if flood is not None:
            return flood[0], "border_flood"
        if mode == "border_flood":
            return None, None

    if mode in ("auto", "corner_flood"):
        corner = corner_flood_mask(image, tolerance=tolerance)
        if corner is not None:
            return corner[0], "corner_flood"
        if mode == "corner_flood":
            return None, None

    if mode in ("auto", "segmenter") and callable(segmenter_fn):
        candidate = segmenter_fn(image)
        if candidate is not None:
            mask_l = candidate.convert("L")
            if mask_l.getbbox() is not None:
                return mask_l, "segmenter"
    if mode == "segmenter":
        return None, None

    runner = vision_fn if callable(vision_fn) else (
        vision_foreground_mask if vision_matting_available() else None
    )
    if mode in ("auto", "vision") and callable(runner):
        try:
            candidate = runner(image)
        except ForegroundNotFoundError:
            candidate = None
        if candidate is not None:
            mask_l = candidate.convert("L")
            if mask_l.getbbox() is not None:
                return mask_l, "vision"

    return None, None


def key_foreground(
    image: Image.Image,
    background_spec: str,
    *,
    mask: Image.Image | None = None,
    strategy: str = "auto",
    dehalo: bool = False,
    dehalo_width: int = 2,
    binary_alpha: bool = False,
    threshold: int = 128,
    segmenter_fn=None,
    vision_fn=None,
) -> tuple[Image.Image, str, Image.Image | None]:
    """Composite onto a studio key or transparent RGBA and return the final mask.

    The third element is the continuous or thresholded L-mode matte used for
    the composite, so callers can emit an explicit ``soft_matte`` layer instead
    of having to re-derive it post-hoc.
    """
    parsed = parse_background_spec(background_spec)
    if parsed is None:
        return image.copy(), "none", None
    kind, rgb_color = parsed
    source = "explicit_mask"
    if mask is None:
        mask, detected_source = auto_foreground_mask(
            image,
            strategy=strategy,
            segmenter_fn=segmenter_fn,
            vision_fn=vision_fn,
        )
        if mask is None:
            raise ForegroundNotFoundError("Could not separate foreground subject from background.")
        source = detected_source or "auto"
    mask_l = mask.convert("L")
    if mask_l.size != image.size:
        mask_l = mask_l.resize(image.size, Image.Resampling.BILINEAR)
    if dehalo:
        mask_l = peel_sticker_halo(image, mask_l, width=dehalo_width)
    if binary_alpha:
        mask_l = mask_l.point(lambda v: 255 if v >= threshold else 0)
    rgb = image.convert("RGB")
    if kind == "transparent":
        out = rgb.copy().convert("RGBA")
        out.putalpha(mask_l)
        return out, source, mask_l
    assert rgb_color is not None
    backdrop = Image.new("RGB", rgb.size, rgb_color)
    return Image.composite(rgb, backdrop, mask_l), source, mask_l


def apply_background_key(
    image: Image.Image,
    background_spec: str,
    *,
    mask: Image.Image | None = None,
    strategy: str = "auto",
    dehalo: bool = False,
    dehalo_width: int = 2,
    binary_alpha: bool = False,
    threshold: int = 128,
    segmenter_fn=None,
    vision_fn=None,
) -> tuple[Image.Image, str]:
    """Composite the foreground of ``image`` onto a studio key colour or transparent RGBA."""
    out, source, _mask = key_foreground(
        image,
        background_spec,
        mask=mask,
        strategy=strategy,
        dehalo=dehalo,
        dehalo_width=dehalo_width,
        binary_alpha=binary_alpha,
        threshold=threshold,
        segmenter_fn=segmenter_fn,
        vision_fn=vision_fn,
    )
    return out, source
