"""Bounded local image requests shared by the client and the optional worker."""

from __future__ import annotations

import base64
import binascii
import json
import math
import os
import re
import threading as _threading
import time
import urllib.error
import urllib.request

from .gate_http import local_opener, normalize_gate_url
from .matting import CUTOUT_STRATEGIES, parse_background_spec
from .print_profile import validate_print_profile


def _env_int(name: str, default: int, minimum: int = 1) -> int:
    raw = os.environ.get(name, "").strip()
    if not raw:
        return default
    try:
        value = int(raw)
    except ValueError:
        return default
    return value if value >= minimum else default


IMAGE_TIMEOUT = _env_int("FLUXIBRI_IMAGE_TIMEOUT", 600, 30)
MAX_IMAGE_REPLY = _env_int("FLUXIBRI_IMAGE_MAX_REPLY_BYTES", 64 * 1024 * 1024, 1024)
MAX_REFERENCE_BYTES = _env_int("FLUXIBRI_IMAGE_MAX_REFERENCE_BYTES", 16 * 1024 * 1024, 1024)
MAX_PROMPT_CHARS = _env_int("FLUXIBRI_IMAGE_MAX_PROMPT_CHARS", 4000, 64)
MAX_IMAGE_SIDE = _env_int("FLUXIBRI_IMAGE_MAX_SIDE", 4096, 256)
MAX_TARGET_EDGE = _env_int("FLUXIBRI_IMAGE_MAX_TARGET_EDGE", 5120, 256)
MAX_NATIVE_GRID = 2048
# Known operations map to URL path segments. Workers may support additional
# operations; the client validates the core fields and forwards the rest.
OPERATIONS = {"generate": "generations", "edit": "edits"}
_TARGET_RE = re.compile(r"^(\d{2,5})x(\d{2,5})$")
_VALID_DITHERS = (
    "none",
    "ordered",
    "bayer",
    "smooth-gradients",
    "smooth_gradients",
    "gradient-ordered",
    "gradient-bayer",
    "gradient_bayer",
    "rasterize",
    "floyd-steinberg",
    "floyd",
)

# Core fields validated by the client. Workers may accept extra fields
# (e.g. palette, target, cutout, native_size, variation, frames) — unknown
# fields are bounded and passed through so pipelines can extend the contract
# without a client release.
_CORE_FIELDS = {"prompt", "model", "width", "height", "seed", "image"}
_MAX_EXTRA_STRING = 4096
_MAX_EXTRA_ITEMS = 64
_MAX_EXTRA_DEPTH = 6


def _validate_extra(name, value, *, _depth=0):
    """Bound unknown extension fields so they cannot carry unbounded blobs."""
    if _depth > _MAX_EXTRA_DEPTH:
        raise ValueError(f"Image field {name!r} is nested too deeply.")
    if isinstance(value, str):
        if len(value) > _MAX_EXTRA_STRING:
            raise ValueError(f"Image field {name!r} is too large.")
        return
    if isinstance(value, bool) or value is None:
        return
    if isinstance(value, (int, float)):
        if isinstance(value, float) and not math.isfinite(value):
            raise ValueError(f"Image field {name!r} must be a finite number.")
        return
    if isinstance(value, list):
        if len(value) > _MAX_EXTRA_ITEMS:
            raise ValueError(f"Image field {name!r} has too many items.")
        for item in value:
            _validate_extra(name, item, _depth=_depth + 1)
        return
    if isinstance(value, dict):
        if len(value) > _MAX_EXTRA_ITEMS:
            raise ValueError(f"Image field {name!r} has too many entries.")
        for key, item in value.items():
            if not isinstance(key, str) or len(key) > 64:
                raise ValueError(f"Image field {name!r} has an invalid key.")
            _validate_extra(name, item, _depth=_depth + 1)
        return
    raise ValueError(f"Image field {name!r} has an unsupported type.")


def image_request(operation, data, *, allow_extra=True):
    if not isinstance(operation, str) or operation not in OPERATIONS:
        raise ValueError("Image operation must be one of: %s." % ", ".join(sorted(OPERATIONS)))
    if not isinstance(data, dict):
        raise ValueError("An image request must be a JSON object.")
    known = True
    unknown = set(data) - _CORE_FIELDS
    if unknown and not allow_extra:
        raise ValueError("Unsupported image request field.")
    for name in unknown:
        if name == "mask":
            mask = data[name]
            if mask is not None:
                reference_bytes(mask)
            continue
        _validate_extra(name, data[name])
    if "model" in data and (not isinstance(data["model"], str) or len(data["model"]) > 256):
        raise ValueError("Use a configured image model name.")
    if "prompt" in data or known:
        prompt = data.get("prompt")
        if not isinstance(prompt, str) or not prompt.strip() or len(prompt) > MAX_PROMPT_CHARS:
            raise ValueError("Use a style or prompt up to %d characters." % MAX_PROMPT_CHARS)
    negative_prompt = data.get("negative_prompt")
    if negative_prompt is not None:
        if not isinstance(negative_prompt, str) or len(negative_prompt) > MAX_PROMPT_CHARS:
            raise ValueError("Negative prompt must be at most %d characters." % MAX_PROMPT_CHARS)
    steps = data.get("steps")
    if steps is not None and (type(steps) is not int or not 1 <= steps <= 50):
        raise ValueError("Image steps must be an integer between 1 and 50.")
    guidance = data.get("guidance")
    if guidance is not None and (
        isinstance(guidance, bool)
        or not isinstance(guidance, (int, float))
        or not 0.0 <= float(guidance) <= 30.0
    ):
        raise ValueError("Image guidance must be a number between 0.0 and 30.0.")
    background = data.get("background")
    if background is not None:
        parse_background_spec(background)
    preset = data.get("preset")
    if preset is not None:
        validate_print_profile(preset)
    for axis in ("width", "height"):
        if axis in data or known:
            size = data.get(axis)
            if type(size) is not int or not 256 <= size <= MAX_IMAGE_SIDE or size % 16:
                raise ValueError("Image sides must be multiples of 16 between 256 and %d pixels." % MAX_IMAGE_SIDE)
    seed = data.get("seed")
    if seed is not None and (type(seed) is not int or not 0 <= seed < 2**32):
        raise ValueError("The image seed must be an unsigned 32-bit integer.")
    palette = data.get("palette")
    if palette is not None and (type(palette) is not int
                                or not (palette == 0 or 2 <= palette <= 256)):
        raise ValueError("Image palette size must be 0 (no quantization) or between 2 and 256 colours.")
    target = data.get("target")
    if target is not None:
        if not isinstance(target, str) or len(target) > 16 or not _TARGET_RE.fullmatch(target.lower()):
            raise ValueError("Image target must be a WxH dimension string.")
        width_str, height_str = target.lower().split("x", 1)
        if not all(256 <= int(part) <= MAX_TARGET_EDGE and int(part) % 16 == 0
                   for part in (width_str, height_str)):
            raise ValueError("Image target must be between 256 and %d, multiples of 16." % MAX_TARGET_EDGE)
    cutout = data.get("cutout")
    if cutout is not None and type(cutout) is not bool:
        raise ValueError("Image cutout must be boolean.")
    for grid_field in ("native_size", "target_native_grid", "max_native_grid"):
        grid_val = data.get(grid_field)
        if grid_val is not None and (type(grid_val) is not int or not 12 <= grid_val <= MAX_NATIVE_GRID):
            raise ValueError("Image %s must be between 12 and %d pixels." % (grid_field, MAX_NATIVE_GRID))
    variation = data.get("variation")
    if variation is not None and (type(variation) is not int or not 0 <= variation <= 11):
        raise ValueError("Image variation must be between 0 and 11.")
    outline = data.get("outline")
    if outline is not None and (type(outline) is not int or outline not in (1, 2, 3)):
        raise ValueError("Image outline must be 1, 2, or 3.")
    pixel_perfect = data.get("pixel_perfect")
    if pixel_perfect is not None and type(pixel_perfect) is not bool:
        raise ValueError("Image pixel-perfect mode must be boolean.")
    for flag in (
        "palette_foreground",
        "binary_alpha",
        "include_legacy_cutout_alias",
        "include_soft_matte",
        "dehalo",
        "isolate_reference",
        "pixel_cleanup",
    ):
        value = data.get(flag)
        if value is not None and type(value) is not bool:
            raise ValueError("Image %s must be boolean." % flag)
    dehalo_width = data.get("dehalo_width")
    if dehalo_width is not None and (type(dehalo_width) is not int or not 1 <= dehalo_width <= 6):
        raise ValueError("Image dehalo_width must be an integer between 1 and 6.")
    for limit_name in ("min_island_pixels", "min_hole_pixels"):
        limit = data.get(limit_name)
        if limit is not None and (type(limit) is not int or not 1 <= limit <= 64):
            raise ValueError("Image %s must be an integer between 1 and 64." % limit_name)
    cutout_strategy = data.get("cutout_strategy")
    if cutout_strategy is not None and (
        not isinstance(cutout_strategy, str)
        or cutout_strategy.strip().lower() not in CUTOUT_STRATEGIES
    ):
        raise ValueError("Image cutout_strategy must be auto, border_flood, corner_flood, vision, or segmenter.")
    quantizer = data.get("quantizer")
    if quantizer is not None and (not isinstance(quantizer, str) or
                                  quantizer.lower() not in
                                  ("mediancut", "maxcoverage", "fastoctree", "libimagequant")):
        raise ValueError("Image quantizer must be mediancut, maxcoverage, fastoctree or libimagequant.")
    dither = data.get("dither")
    if dither is not None and (not isinstance(dither, str) or
                               dither.lower() not in _VALID_DITHERS):
        raise ValueError("Image dither must be none, ordered, smooth-gradients, rasterize or floyd-steinberg.")
    if operation == "edit":
        reference_bytes(data.get("image"))
    elif "image" in data and known:
        raise ValueError("Use the edit operation for a reference image.")
    return data


def reference_bytes(reference):
    limit = "%d MiB" % max(1, MAX_REFERENCE_BYTES // (1024 * 1024))
    if not isinstance(reference, str) or len(reference) > (MAX_REFERENCE_BYTES + 2) // 3 * 4:
        raise ValueError("An edit requires one reference image up to %s." % limit)
    try:
        image = base64.b64decode(reference, validate=True)
    except (ValueError, binascii.Error) as error:
        raise ValueError("The reference must contain base64 image bytes.") from error
    if not image or len(image) > MAX_REFERENCE_BYTES:
        raise ValueError("An edit requires one reference image up to %s." % limit)
    return image


# Short-lived health cache so we do not probe /healthz on every render.
_health_cache: dict = {}
_health_lock = _threading.Lock()
HEALTH_TTL = 5.0


def _health_ok(gate_url, base, http):
    now = time.monotonic()
    with _health_lock:
        cached = _health_cache.get(base)
        if cached is not None and now - cached[0] < HEALTH_TTL:
            return cached[1]
    try:
        with http.open(base + "/healthz", timeout=3) as health:
            value = json.loads(health.read(4096)).get("image") is True
    except Exception:  # noqa: BLE001 - health probe must never raise
        value = False
    with _health_lock:
        _health_cache[base] = (time.monotonic(), value)
    return value


def _validated_image_endpoint(operation, path):
    if path is None:
        return "/v1/images/" + OPERATIONS[operation]
    if (not isinstance(path, str)
            or not path.startswith("/v1/images/")
            or "\\" in path
            or "?" in path
            or "#" in path):
        raise ValueError("Image requests must target an /v1/images endpoint.")
    suffix = path[len("/v1/images/"):]
    if (not suffix
            or "/" in suffix
            or "\\" in suffix
            or ".." in suffix
            or "%" in suffix
            or suffix == "."):
        raise ValueError("Image requests must target a single /v1/images/<endpoint> path.")
    return path


def render_image(gate_url, operation, data, *, retries=0, path=None):
    try:
        base = normalize_gate_url(gate_url, require_local=True)
    except ValueError as error:
        raise ValueError("Image requests require a local Powergate.") from error
    body = json.dumps(image_request(operation, data)).encode("utf-8")
    endpoint = _validated_image_endpoint(operation, path)
    http = local_opener()
    if not _health_ok(gate_url, base, http):
        return {"status": 503, "payload": {"error": {"type": "image_unavailable",
                 "message": "Image rendering is unavailable on the local gate."}}}
    request = urllib.request.Request(base + endpoint, data=body,
                                     headers={"Content-Type": "application/json"})
    for attempt in range(max(1, retries + 1)):
        try:
            response = http.open(request, timeout=IMAGE_TIMEOUT + 10)
        except urllib.error.HTTPError as error:
            response = error
        except urllib.error.URLError:
            if attempt < retries:
                time.sleep(min(2 ** attempt, 4))
                continue
            return {"status": 503, "payload": {"error": {"type": "image_unavailable",
                     "message": "Image rendering is unavailable on the local gate."}}}
        with response:
            raw = response.read(MAX_IMAGE_REPLY + 1)
            if len(raw) > MAX_IMAGE_REPLY:
                raise ValueError("The image worker returned more than %d MiB." % (MAX_IMAGE_REPLY // (1024 * 1024)))
            try:
                payload = json.loads(raw)
            except (ValueError, UnicodeDecodeError):
                payload = {"error": {
                    "type": "image_invalid_response",
                    "message": "The image gate returned a non-JSON response (HTTP %d)." % response.status,
                }}
            return {"status": response.status, "payload": payload,
                    "model": response.headers.get("X-Power-Model", ""),
                    "retry_after": response.headers.get("Retry-After", ""),
                    "admitted": bool(response.headers.get("X-Fluxibri-Channel"))}
    return {"status": 503, "payload": {"error": {"type": "image_unavailable",
             "message": "Image rendering is unavailable on the local gate."}}}
