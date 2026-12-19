"""Bounded local image requests shared by the client and the optional worker."""

import base64
import binascii
import json
import urllib.error
import urllib.parse
import urllib.request

IMAGE_TIMEOUT = 600
MAX_IMAGE_REPLY = 24 * 1024 * 1024
MAX_REFERENCE_BYTES = 5 * 1024 * 1024
OPERATIONS = {"generate": "generations", "edit": "edits"}


def image_request(operation, data):
    if operation not in OPERATIONS or not isinstance(data, dict):
        raise ValueError("An image request must generate or edit an image.")
    supported = {
        "prompt", "model", "width", "height", "seed", "image",
        "palette", "target", "cutout", "native_size", "variation",
    }
    if set(data) - supported:
        raise ValueError("Unsupported image request field.")
    if "model" in data and (not isinstance(data["model"], str) or len(data["model"]) > 256):
        raise ValueError("Use a configured image model name.")
    prompt = data.get("prompt")
    if not isinstance(prompt, str) or not prompt.strip() or len(prompt) > 1600:
        raise ValueError("Use a style or prompt up to 1600 characters.")
    for axis in ("width", "height"):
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
    if operation == "edit":
        reference_bytes(data.get("image"))
    elif "image" in data:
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


def render_image(gate_url, operation, data):
    gate = urllib.parse.urlsplit(gate_url)
    if (gate.scheme not in ("http", "https") or gate.hostname not in ("127.0.0.1", "::1", "localhost")
            or gate.username or gate.query or gate.fragment):
        raise ValueError("Image requests require a local Powergate.")
    body = json.dumps(image_request(operation, data)).encode("utf-8")
    prefix = gate_url.rstrip("/")
    base = prefix[:-3] if prefix.endswith("/v1") else prefix
    http = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
    with http.open(base + "/healthz", timeout=3) as health:
        if json.loads(health.read(4096)).get("image") is not True:
            return {"status": 503, "payload": {"error": {"type": "image_unavailable",
                     "message": "Image rendering is unavailable on the local gate."}}}
    request = urllib.request.Request(base + "/v1/images/" + OPERATIONS[operation], data=body,
                                     headers={"Content-Type": "application/json"})
    try:
        response = http.open(request, timeout=IMAGE_TIMEOUT + 10)
    except urllib.error.HTTPError as error:
        response = error
    with response:
        raw = response.read(MAX_IMAGE_REPLY + 1)
        if len(raw) > MAX_IMAGE_REPLY:
            raise ValueError("The image worker returned more than 24 MiB.")
        return {"status": response.status, "payload": json.loads(raw),
                "model": response.headers.get("X-Power-Model", ""),
                "retry_after": response.headers.get("Retry-After", ""),
                "admitted": bool(response.headers.get("X-Fluxibri-Channel"))}
