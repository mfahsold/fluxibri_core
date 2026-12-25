"""Pure pixel-grid cleanup, silhouette outline and print quality analysis.

All helpers operate on the *native* pixel-art grid (before nearest upscaling),
so a 512-grid print never pays 4096×4096 per-pixel Python work. They are
deliberately conservative: single-pixel lint islands are removed, single-pixel
pinholes filled, and optional outlines stay explicit.
"""

from __future__ import annotations

from collections import deque
import math

from PIL import Image, ImageChops, ImageFilter


def binary_mask(mask: Image.Image) -> Image.Image:
    """Threshold an arbitrary L/RGB mask to strict 0/255 values."""
    return mask.convert("L").point(lambda value: 255 if value >= 128 else 0)


def _scan_components(raw: bytes, width: int, height: int):
    """Yield ``(foreground, touches_border, indices)`` for 4-connected regions."""
    total = width * height
    visited = bytearray(total)
    for start in range(total):
        if visited[start]:
            continue
        value = raw[start]
        foreground = value != 0
        visited[start] = 1
        queue = deque((start,))
        indices = [start]
        touches_border = False
        while queue:
            index = queue.popleft()
            x = index % width
            y = index // width
            if x == 0 or y == 0 or x + 1 == width or y + 1 == height:
                touches_border = True
            if x > 0:
                neighbor = index - 1
                if not visited[neighbor] and (raw[neighbor] != 0) == foreground:
                    visited[neighbor] = 1
                    queue.append(neighbor)
                    indices.append(neighbor)
            if x + 1 < width:
                neighbor = index + 1
                if not visited[neighbor] and (raw[neighbor] != 0) == foreground:
                    visited[neighbor] = 1
                    queue.append(neighbor)
                    indices.append(neighbor)
            if y > 0:
                neighbor = index - width
                if not visited[neighbor] and (raw[neighbor] != 0) == foreground:
                    visited[neighbor] = 1
                    queue.append(neighbor)
                    indices.append(neighbor)
            if y + 1 < height:
                neighbor = index + width
                if not visited[neighbor] and (raw[neighbor] != 0) == foreground:
                    visited[neighbor] = 1
                    queue.append(neighbor)
                    indices.append(neighbor)
        yield foreground, touches_border, indices


def clean_binary_mask(
    mask: Image.Image,
    *,
    min_island_pixels: int = 1,
    min_hole_pixels: int = 1,
) -> tuple[Image.Image, dict[str, int]]:
    """Remove tiny opaque islands and fill tiny enclosed holes on a mask.

    ``min_island_pixels=2`` removes isolated 1-pixel foreground lint;
    ``min_hole_pixels=2`` fills isolated 1-pixel pinholes. Larger structures
    (including intentional 1-pixel lines connected to the motif) stay intact.
    """
    if min_island_pixels < 1 or min_hole_pixels < 1:
        raise ValueError("min_island_pixels and min_hole_pixels must be >= 1")
    binary = binary_mask(mask)
    width, height = binary.size
    low, high = binary.getextrema()
    stats = {
        "removed_islands": 0,
        "removed_island_pixels": 0,
        "filled_holes": 0,
        "filled_hole_pixels": 0,
    }
    if low == high:
        return binary, stats

    raw = binary.tobytes()
    total = width * height
    to_clear: list[int] = []
    to_fill: list[int] = []
    for foreground, touches_border, indices in _scan_components(raw, width, height):
        area = len(indices)
        if foreground:
            if min_island_pixels > 1 and area < min_island_pixels:
                to_clear.extend(indices)
                stats["removed_islands"] += 1
                stats["removed_island_pixels"] += area
        elif not touches_border and min_hole_pixels > 1 and area < min_hole_pixels:
            to_fill.extend(indices)
            stats["filled_holes"] += 1
            stats["filled_hole_pixels"] += area
    if not to_clear and not to_fill:
        return binary, stats
    pixels = bytearray(raw)
    for index in to_clear:
        pixels[index] = 0
    for index in to_fill:
        pixels[index] = 255
    return Image.frombytes("L", (width, height), bytes(pixels)), stats


def _component_summary(mask: Image.Image) -> dict[str, int | None]:
    binary = binary_mask(mask)
    width, height = binary.size
    low, high = binary.getextrema()
    if low == high:
        if high == 0:
            return {
                "island_count": 0,
                "smallest_island_pixels": None,
                "hole_count": 0,
                "smallest_hole_pixels": None,
            }
        return {
            "island_count": 1,
            "smallest_island_pixels": width * height,
            "hole_count": 0,
            "smallest_hole_pixels": None,
        }
    raw = binary.tobytes()
    islands = 0
    smallest_island = None
    holes = 0
    smallest_hole = None
    for foreground, touches_border, indices in _scan_components(raw, width, height):
        area = len(indices)
        if foreground:
            islands += 1
            if smallest_island is None or area < smallest_island:
                smallest_island = area
        elif not touches_border:
            holes += 1
            if smallest_hole is None or area < smallest_hole:
                smallest_hole = area
    return {
        "island_count": islands,
        "smallest_island_pixels": smallest_island,
        "hole_count": holes,
        "smallest_hole_pixels": smallest_hole,
    }


def apply_pixel_outline(
    image: Image.Image,
    mask: Image.Image,
    *,
    color: tuple[int, int, int] = (24, 24, 28),
) -> tuple[Image.Image, Image.Image, int]:
    """Add a crisp 1-native-pixel outline around the binary silhouette.

    Returns ``(image_rgb, expanded_mask, outline_pixel_count)``. The expanded
    mask is concentric with the original silhouette, so the outline stays
    inside the cutout and never becomes a detached outer frame.
    """
    rgb = image.convert("RGB")
    if mask.size != rgb.size:
        raise ValueError("mask must match image dimensions")
    binary = binary_mask(mask)
    dilated = binary.filter(ImageFilter.MaxFilter(3))
    ring = ImageChops.subtract(dilated, binary)
    paint = Image.new("RGB", rgb.size, tuple(color[:3]))
    outlined = Image.composite(paint, rgb, ring)
    outline_pixels = ring.histogram()[255]
    return outlined, dilated, outline_pixels


def analyze_pixel_grid(
    image: Image.Image,
    mask: Image.Image | None,
    *,
    scale: int = 1,
    padding: tuple[int, int, int, int] = (0, 0, 0, 0),
    dtf_min_feature_area: int = 64,
) -> dict:
    """Report edition-independent print quality metrics on the native grid."""
    if scale < 1:
        raise ValueError("scale must be >= 1")
    width, height = image.size
    if mask is None:
        if "A" in image.getbands():
            fg = binary_mask(image.getchannel("A"))
        else:
            fg = Image.new("L", (width, height), 255)
    else:
        if mask.size != image.size:
            raise ValueError("mask must match image dimensions")
        fg = binary_mask(mask)
    histogram = fg.histogram()
    foreground_pixels = histogram[255]
    total = width * height
    colors = image.convert("RGB").getcolors(maxcolors=257)
    palette_colors_used = len(colors) if colors is not None else None
    bbox = fg.getbbox()
    pad_l, pad_t, pad_r, pad_b = (int(value) for value in padding)
    if bbox is None:
        return {
            "native_grid": [width, height],
            "scale_factor": scale,
            "foreground_pixels": 0,
            "coverage": 0.0,
            "palette_colors_used": palette_colors_used,
            "bbox_native": None,
            "bbox_final": None,
            "margins_final_px": None,
            "touches_edge": False,
            "island_count": 0,
            "smallest_island_pixels": None,
            "hole_count": 0,
            "smallest_hole_pixels": None,
            "smallest_feature_final_px": None,
            "min_feature_area_final_px2": None,
            "dtf_min_feature_met": False,
        }
    left, top, right, bottom = bbox
    components = _component_summary(fg)
    smallest_island = components["smallest_island_pixels"]
    min_area_final = smallest_island * scale * scale if smallest_island else None
    min_feature_px = (
        round(math.sqrt(min_area_final), 2) if min_area_final is not None else None
    )
    return {
        "native_grid": [width, height],
        "scale_factor": scale,
        "foreground_pixels": foreground_pixels,
        "coverage": round(foreground_pixels / max(1, total), 4),
        "palette_colors_used": palette_colors_used,
        "bbox_native": [left, top, right, bottom],
        "bbox_final": [
            left * scale + pad_l,
            top * scale + pad_t,
            right * scale + pad_l,
            bottom * scale + pad_t,
        ],
        "margins_final_px": [
            left * scale + pad_l,
            top * scale + pad_t,
            (width - right) * scale + pad_r,
            (height - bottom) * scale + pad_b,
        ],
        "touches_edge": left == 0 or top == 0 or right == width or bottom == height,
        **components,
        "smallest_feature_final_px": min_feature_px,
        "min_feature_area_final_px2": min_area_final,
        "dtf_min_feature_met": bool(
            min_area_final is not None and min_area_final >= dtf_min_feature_area
        ),
    }


def quality_warnings(report: dict, *, dtf_min_feature_area: int = 64) -> list[dict[str, str]]:
    """Return actionable warnings for a print quality report."""
    warnings: list[dict[str, str]] = []
    if report.get("foreground_pixels", 0) and not report.get("dtf_min_feature_met", False):
        warnings.append({
            "code": "small_dtf_feature",
            "message": (
                "The smallest opaque cluster is below the durable DTF feature "
                "target; raise the scale factor or target_native_grid."
            ),
        })
    if report.get("touches_edge", False):
        warnings.append({
            "code": "motif_touches_edge",
            "message": (
                "The motif reaches the canvas edge and may be clipped on a "
                "DTF transfer; add margin around the Stage-1 composition."
            ),
        })
    return warnings
