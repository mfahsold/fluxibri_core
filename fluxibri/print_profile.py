"""Shared PxlTshirt print art direction, defaults and prompt safeguards.

The profile is deliberately pure data plus tiny pure functions so both the
Stage-1 FLUX worker and the Stage-2 pixel-art worker can apply the same
contract without importing each other or any image library.
"""

from __future__ import annotations

import re

PRINT_PROFILE = "pxltshirt-print"
PRINT_DEFAULT_BACKGROUND = "#E0B400"
PRINT_DEFAULT_DEHALO = True
PRINT_DEFAULT_PALETTE = 32
PRINT_DEFAULT_DITHER = "none"
PRINT_DEFAULT_OUTLINE = 1  # lineless: Stage-1 art owns its silhouette; no doubled rim
PRINT_DEFAULT_TARGET = "4000x4000"
PRINT_DEFAULT_DPI = 300
PRINT_DEFAULT_PIXEL_CLEANUP = True
PRINT_DEFAULT_MIN_ISLAND_PIXELS = 2
PRINT_DEFAULT_MIN_HOLE_PIXELS = 2
PRINT_MIN_NATIVE_SIZE = 500
EXPLICIT_PRINT_MIN_NATIVE_SIZE = 128
PRINT_DTF_MIN_FEATURE_PX = 8
PRINT_DTF_MIN_FEATURE_AREA = PRINT_DTF_MIN_FEATURE_PX**2  # 64 final px²
PRINT_OUTLINE_COLORS = {2: (32, 32, 36), 3: (16, 16, 18)}

# Positive-only art direction: FLUX.2 ignores negative prompts and mentioning
# words such as "text" or "logo" in a positive prompt can induce ghost
# lettering. Keep the direction descriptive and lettering-free.
PRINT_ART_DIRECTION = (
    "Single centered iconic emblem illustration for a screen-printed T-shirt, "
    "bold flat solid spot colors, crisp clean silhouette, simple bold readable "
    "shapes designed to stay readable at small pixel sizes, limited color "
    "palette, generous empty margin around the motif, perfectly uniform solid "
    "studio backdrop, clean vector-like finish, strong graphic contrast."
)

# Used only by CFG-capable models that actually accept --negative-prompt.
PRINT_NEGATIVE_PROMPT = (
    "text, lettering, letters, typography, logo, watermark, signature, "
    "frame, border, sticker outline, drop shadow, gradient, photo, "
    "3d render, mockup, blurry, noisy, cropped, off-center"
)

_PROMPT_RISKS = (
    (
        "lettering",
        re.compile(
            r"\b(text|lettering|letters|typography|typeface|font|slogan|caption|"
            r"wordmark|watermark|signature|logo|logos)\b",
            re.IGNORECASE,
        ),
        "print_prompt_lettering",
        "Stage-1 prompt names lettering; FLUX.2 can bake ghost lettering under "
        "the compositor headline. Describe only the illustration.",
    ),
    (
        "frame",
        re.compile(r"\b(frame|border|sticker outline|die-cut|outline)\b", re.IGNORECASE),
        "print_prompt_frame",
        "Stage-1 prompt names a frame or outline; that rim is preserved by every "
        "matte and can look like a doubled border. Let Stage 2 add an outline only "
        "when explicitly requested.",
    ),
)


def validate_print_profile(value: str | None) -> str | None:
    """Return the canonical profile name or raise ``ValueError``."""
    if value is None:
        return None
    if not isinstance(value, str) or value.strip() != PRINT_PROFILE:
        raise ValueError("preset must be %s" % PRINT_PROFILE)
    return PRINT_PROFILE


def inspect_print_prompt(prompt: str) -> list[dict[str, str]]:
    """Return warning payloads for prompt terms that hurt clean print output."""
    text = " ".join(str(prompt or "").split())
    warnings: list[dict[str, str]] = []
    for _name, pattern, code, message in _PROMPT_RISKS:
        if pattern.search(text):
            warnings.append({"code": code, "message": message})
    return warnings


def compose_print_prompt(
    prompt: str,
    *,
    profile: str | None = PRINT_PROFILE,
) -> tuple[str, bool]:
    """Append the print art direction once and report whether it was added."""
    if profile is None:
        return prompt, False
    validate_print_profile(profile)
    cleaned = " ".join(str(prompt or "").split())
    if PRINT_ART_DIRECTION.casefold() in cleaned.casefold():
        return cleaned, False
    if not cleaned:
        return PRINT_ART_DIRECTION, True
    return "%s %s" % (cleaned, PRINT_ART_DIRECTION), True


def prepare_stage1_prompt(
    prompt: str,
    *,
    profile: str | None = PRINT_PROFILE,
) -> tuple[str, bool, list[dict[str, str]]]:
    """Return ``(composed_prompt, direction_added, warnings)`` for Stage 1."""
    warnings = inspect_print_prompt(prompt) if profile else []
    composed, added = compose_print_prompt(prompt, profile=profile)
    return composed, added, warnings


def print_profile_defaults() -> dict:
    """Machine-readable defaults advertised by both image workers."""
    return {
        "name": PRINT_PROFILE,
        "stage1": {
            "background": PRINT_DEFAULT_BACKGROUND,
            "dehalo": PRINT_DEFAULT_DEHALO,
            "art_direction": PRINT_ART_DIRECTION,
        },
        "stage2": {
            "target": PRINT_DEFAULT_TARGET,
            "palette": PRINT_DEFAULT_PALETTE,
            "dither": PRINT_DEFAULT_DITHER,
            "outline": PRINT_DEFAULT_OUTLINE,
            "dpi": PRINT_DEFAULT_DPI,
            "binary_alpha": True,
            "pixel_cleanup": PRINT_DEFAULT_PIXEL_CLEANUP,
            "min_island_pixels": PRINT_DEFAULT_MIN_ISLAND_PIXELS,
            "min_hole_pixels": PRINT_DEFAULT_MIN_HOLE_PIXELS,
            "dtf_min_feature_px": PRINT_DTF_MIN_FEATURE_PX,
            "dtf_min_feature_area": PRINT_DTF_MIN_FEATURE_AREA,
        },
    }
