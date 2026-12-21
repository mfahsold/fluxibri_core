"""Bounded local image requests shared by the client and the optional worker."""

import base64
import binascii
import json
import threading as _threading
import time
import urllib.error
import urllib.parse
import urllib.request

IMAGE_TIMEOUT = 600
MAX_IMAGE_REPLY = 24 * 1024 * 1024
MAX_REFERENCE_BYTES = 5 * 1024 * 1024
# Known operations map to URL path segments. Workers may support additional
# operations; the client validates the core fields and forwards the rest.
OPERATIONS = {"generate": "generations", "edit": "edits"}

# Core fields validated by the client. Workers may accept extra fields
# (e.g. palette, target, cutout, native_size, variation, frames) — unknown
# fields are bounded and passed through so pipelines can extend the contract
# without a client release.
_CORE_FIELDS = {"prompt", "model", "width", "height", "seed", "image"}
_MAX_EXTRA_STRING = 4096
_MAX_EXTRA_ITEMS = 64


def _validate_extra(name, value):
    """Bound unknown extension fields so they cannot carry unbounded blobs."""
    if isinstance(value, str):
        if len(value) > _MAX_EXTRA_STRING:
            raise ValueError(f"Image field {name!r} is too large.")
        return
    if isinstance(value, bool) or value is None:
        return
    if isinstance(value, (int, float)):
        return
    if isinstance(value, list):
        if len(value) > _MAX_EXTRA_ITEMS:
            raise ValueError(f"Image field {name!r} has too many items.")
        for item in value:
            _validate_extra(name, item)
        return
    if isinstance(value, dict):
        if len(value) > _MAX_EXTRA_ITEMS:
            raise ValueError(f"Image field {name!r} has too many entries.")
        for key, item in value.items():
            if not isinstance(key, str) or len(key) > 64:
                raise ValueError(f"Image field {name!r} has an invalid key.")
            _validate_extra(name, item)
        return
    raise ValueError(f"Image field {name!r} has an unsupported type.")


def image_request(operation, data, *, allow_extra=True):
    if not isinstance(operation, str) or not operation:
        raise ValueError("An image request must name an operation.")
    if not isinstance(data, dict):
        raise ValueError("An image request must be a JSON object.")
    # Known operations keep their strict core validation. Unknown operations
    # are allowed when the caller provides an explicit endpoint path; the
    # worker owns validation for its own extension fields.
    known = operation in OPERATIONS
    unknown = set(data) - _CORE_FIELDS
    if unknown and not allow_extra:
        raise ValueError("Unsupported image request field.")
    for name in unknown:
        _validate_extra(name, data[name])
    if "model" in data and (not isinstance(data["model"], str) or len(data["model"]) > 256):
        raise ValueError("Use a configured image model name.")
    if "prompt" in data or known:
        prompt = data.get("prompt")
        if not isinstance(prompt, str) or not prompt.strip() or len(prompt) > 1600:
            raise ValueError("Use a style or prompt up to 1600 characters.")
    for axis in ("width", "height"):
        if axis in data or known:
            size = data.get(axis)
            if type(size) is not int or not 256 <= size <= 2048 or size % 16:
                raise ValueError("Image sides must be multiples of 16 between 256 and 2048 pixels.")
    seed = data.get("seed")
    if seed is not None and (type(seed) is not int or not 0 <= seed < 2**32):
        raise ValueError("The image seed must be an unsigned 32-bit integer.")
    palette = data.get("palette")
    if palette is not None and (type(palette) is not int or not 2 <= palette <= 256):
        raise ValueError("Image palette size must be between 2 and 256 colours.")
    target = data.get("target")
    if target is not None and (not isinstance(target, str) or len(target) > 16):
        raise ValueError("Image target must be a bounded dimension string.")
    cutout = data.get("cutout")
    if cutout is not None and type(cutout) is not bool:
        raise ValueError("Image cutout must be boolean.")
    native_size = data.get("native_size")
    if native_size is not None and (type(native_size) is not int or not 12 <= native_size <= 96):
        raise ValueError("Image native size must be between 12 and 96 pixels.")
    variation = data.get("variation")
    if variation is not None and (type(variation) is not int or not 0 <= variation <= 11):
        raise ValueError("Image variation must be between 0 and 11.")
    outline = data.get("outline")
    if outline is not None and (type(outline) is not int or outline not in (1, 2, 3)):
        raise ValueError("Image outline must be 1, 2, or 3.")
    pixel_perfect = data.get("pixel_perfect")
    if pixel_perfect is not None and type(pixel_perfect) is not bool:
        raise ValueError("Image pixel-perfect mode must be boolean.")
    if operation == "edit":
        reference_bytes(data.get("image"))
    elif "image" in data and known:
        raise ValueError("Use the edit operation for a reference image.")
    return data


def reference_bytes(reference):
    if not isinstance(reference, str) or len(reference) > (MAX_REFERENCE_BYTES + 2) // 3 * 4:
        raise ValueError("An edit requires one reference image up to 5 MiB.")
    try:
        image = base64.b64decode(reference, validate=True)
    except (ValueError, binascii.Error) as error:
        raise ValueError("The reference must contain base64 image bytes.") from error
    if not image or len(image) > MAX_REFERENCE_BYTES:
        raise ValueError("An edit requires one reference image up to 5 MiB.")
    return image


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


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


def render_image(gate_url, operation, data, *, retries=0, path=None):
    gate = urllib.parse.urlsplit(gate_url)
    if (gate.scheme not in ("http", "https") or gate.hostname not in ("127.0.0.1", "::1", "localhost")
            or gate.username or gate.query or gate.fragment):
        raise ValueError("Image requests require a local Powergate.")
    body = json.dumps(image_request(operation, data)).encode("utf-8")
    prefix = gate_url.rstrip("/")
    base = prefix[:-3] if prefix.endswith("/v1") else prefix
    http = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
    if not _health_ok(gate_url, base, http):
        return {"status": 503, "payload": {"error": {"type": "image_unavailable",
                 "message": "Image rendering is unavailable on the local gate."}}}
    endpoint = path or ("/v1/images/" + OPERATIONS.get(operation, operation))
    if not endpoint.startswith("/v1/images/"):
        raise ValueError("Image requests must target an /v1/images endpoint.")
    request = urllib.request.Request(base + endpoint, data=body,
                                     headers={"Content-Type": "application/json"})
    last_error = None
    for attempt in range(max(1, retries + 1)):
        try:
            response = http.open(request, timeout=IMAGE_TIMEOUT + 10)
        except urllib.error.HTTPError as error:
            response = error
        except urllib.error.URLError as error:
            last_error = error
            if attempt < retries:
                time.sleep(min(2 ** attempt, 4))
                continue
            return {"status": 503, "payload": {"error": {"type": "image_unavailable",
                     "message": "Image rendering is unavailable on the local gate."}}}
        with response:
            raw = response.read(MAX_IMAGE_REPLY + 1)
            if len(raw) > MAX_IMAGE_REPLY:
                raise ValueError("The image worker returned more than 24 MiB.")
            return {"status": response.status, "payload": json.loads(raw),
                    "model": response.headers.get("X-Power-Model", ""),
                    "retry_after": response.headers.get("Retry-After", ""),
                    "admitted": bool(response.headers.get("X-Fluxibri-Channel"))}
    return {"status": 503, "payload": {"error": {"type": "image_unavailable",
             "message": "Image rendering is unavailable on the local gate."}}}
