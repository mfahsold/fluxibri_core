#!/usr/bin/env python3
"""OpenAI-compatible vision front for the Axera AX650 / AX8850 NPU HAT.

Wraps the prebuilt AXCL sample binaries. A lock serializes image requests,
matching the gate's capacity. Detection and classification overlap for that image.
Images arrive as data-URLs in chat content parts; the answer describes what
the hat sees, with boxes and confidence. Stdlib only. When the compiled
``fluxibri-ax-vision`` Rust binary is present (and ``FLUXIBRI_AX_VISION_PYTHON``
is not enabled), the CLI entrypoint hands off via ``os.execv`` while preserving
instant stdlib Python rollback.
"""
import base64
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import threading
from concurrent.futures import ThreadPoolExecutor
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

BASE = os.path.abspath(os.environ.get("NPU_BASE", os.path.expanduser("~/axcl_tests")))
LIB = os.environ.get("NPU_LIB", "/usr/lib/axcl")
CFG = os.environ.get("NPU_CFG", "/usr/local/axcl/axcl.json")
DETECT = os.path.join(BASE, "cv_demo", "axcl_sample_yolov5s")
DETECT_MODEL = os.path.join(BASE, "cv_demo", "yolov5s.axmodel")
CLASSIFY = os.path.join(BASE, "cv_demo", "axcl_sample_classification")
CLASSIFY_MODEL = os.path.join(BASE, "cv_demo", "mobilenetv2.axmodel")
MODEL_ID = os.environ.get("NPU_MODEL_ID", "ax-vision")
DEFAULT_BIND = "127.0.0.1"
# Accept the same envelope as Powergate, including base64 image data.
MAX_REQUEST_BODY_BYTES = 32 * 1024 * 1024
REQUEST_IDLE_TIMEOUT_S = 5
LOCK = threading.Lock()
BOX = re.compile(r"^(\d+):\s+(\d+)%,\s*\[\s*(\d+),\s*(\d+),\s*(\d+),\s*(\d+)\],\s*(.+)$")
TOP = re.compile(r"^(\d+):\s+([\d.]+)%,\s+(.+)$")


def native_binary(script_path=None):
    """Return an executable fluxibri-ax-vision Rust binary, or None for Python fallback."""
    if os.environ.get("FLUXIBRI_AX_VISION_PYTHON", "").strip().lower() in ("1", "true", "yes"):
        return None
    override = os.environ.get("FLUXIBRI_AX_VISION_BIN", "").strip()
    here = Path(script_path or __file__).resolve()
    candidates = []
    if override:
        candidates.append(Path(override))
    candidates.append(here.with_name("fluxibri-ax-vision"))
    if len(here.parents) > 2:
        candidates.append(
            here.parents[2] / "build" / "cargo.noindex" / "release" / "fluxibri-ax-vision"
        )
    for candidate in candidates:
        if not (candidate.is_file() and os.access(candidate, os.X_OK)):
            continue
        try:
            if candidate.resolve() == here:
                continue
            with candidate.open("rb") as handle:
                first_line = handle.readline(128)
            if first_line.startswith(b"#!") and b"python" in first_line.lower():
                continue
        except OSError:
            continue
        return candidate
    return None


def run(argv, image_path):
    env = dict(os.environ, LD_LIBRARY_PATH=LIB)
    out = subprocess.run(argv, capture_output=True, text=True, timeout=90, env=env,
                         cwd=os.path.dirname(image_path), check=True)
    return out.stdout


def detect(path):
    stdout = run([DETECT, "--model=" + DETECT_MODEL, "--image=" + path, "-c", CFG], path)
    found = []
    for line in stdout.splitlines():
        m = BOX.match(line.strip())
        if m:
            found.append({"label": m.group(7).strip(), "confidence": int(m.group(2)) / 100.0,
                          "box": [int(m.group(i)) for i in range(3, 7)]})
    return found


def classify(path):
    stdout = run([CLASSIFY, "--model=" + CLASSIFY_MODEL, "--image=" + path, "-c", CFG, "-t", "3"], path)
    tags = []
    for line in stdout.splitlines():
        m = TOP.match(line.strip())
        if m:
            tags.append({"label": m.group(3).strip(), "confidence": float(m.group(2)) / 100.0})
    return tags


def image_from(body):
    messages = body.get("messages", [])
    if not isinstance(messages, list):
        raise ValueError("messages must be a list")
    for msg in reversed(messages):
        if not isinstance(msg, dict):
            raise ValueError("messages must contain objects")
        content = msg.get("content")
        if isinstance(content, list):
            for part in content:
                if not isinstance(part, dict):
                    raise ValueError("content parts must be objects")
                if part.get("type") != "image_url":
                    continue
                image_url = part.get("image_url", {})
                url = image_url.get("url", "") if isinstance(image_url, dict) else None
                if not isinstance(url, str):
                    raise ValueError("image_url must contain a URL string")
                if url.startswith("data:"):
                    _, _, encoded = url.partition(",")
                    if not encoded:
                        raise ValueError("missing image data")
                    return base64.b64decode(encoded, validate=True)
    return None


class Handler(BaseHTTPRequestHandler):
    def setup(self):
        super().setup()
        self.connection.settimeout(REQUEST_IDLE_TIMEOUT_S)

    def log_message(self, *args):
        pass

    def _json(self, code, payload, extra=None):
        data = json.dumps(payload).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        for k, v in (extra or {}).items():
            self.send_header(k, v)
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        clean = self.path.split("?", 1)[0].rstrip("/")
        if clean in ("/v1/models", "/models"):
            self._json(200, {"object": "list", "data": [
                {"id": MODEL_ID, "object": "model", "owned_by": "ax650-npu"}]})
        elif clean in ("/health", "/healthz"):
            self._json(200, {"status": "ok", "device": "/dev/axcl_host"})
        else:
            self._json(404, {"error": {"message": "not found"}})

    def do_POST(self):
        clean = self.path.split("?", 1)[0].rstrip("/")
        if clean != "/v1/chat/completions":
            return self._json(404, {"error": {"message": "not found"}})
        try:
            n = int(self.headers.get("Content-Length", "0"))
            if n <= 0:
                raise ValueError("invalid content length")
            if n > MAX_REQUEST_BODY_BYTES:
                self.close_connection = True
                return self._json(413, {"error": {"message": "vision request is too large"}})
            raw = self.rfile.read(n)
            if len(raw) != n:
                raise ValueError("incomplete body")
            body = json.loads(raw)
            if not isinstance(body, dict):
                raise ValueError("body must be an object")
        except ValueError:
            return self._json(400, {"error": {"message": "invalid json"}})
        try:
            blob = image_from(body)
        except ValueError as exc:
            return self._json(400, {"error": {"message": str(exc)}})
        if blob is None:
            return self._json(200, self._answer(
                "This channel analyses images. Send content parts with an image_url (data URL)."))
        try:
            with tempfile.TemporaryDirectory(prefix="fluxibri-vision-") as directory:
                # The sample detector can write a fixed-name annotated image.
                # Keep its outputs with this upload and remove them together.
                image_path = os.path.join(directory, "input.jpg")
                with open(image_path, "wb") as image:
                    image.write(blob)
                # Keep both processes within the same request's device reservation.
                with LOCK, ThreadPoolExecutor(max_workers=1) as pool:
                    classification = pool.submit(classify, image_path)
                    objects = detect(image_path)
                    tags = classification.result()
        except (subprocess.SubprocessError, OSError) as exc:
            return self._json(500, {"error": {"message": "npu run failed: %s" % exc}})
        lines = []
        if objects:
            lines.append("Detected: " + ", ".join(
                "%s %d%% at %s" % (o["label"], round(o["confidence"] * 100), o["box"])
                for o in objects) + ".")
        else:
            lines.append("Detected: nothing above threshold.")
        if tags:
            lines.append("Scene guess: " + ", ".join(
                "%s %.1f%%" % (t["label"], t["confidence"] * 100.0) for t in tags) + ".")
        self._json(200, self._answer("\n".join(lines)))

    def _answer(self, text):
        approx = max(1, len(text) // 4)
        return {"id": "npu-1", "object": "chat.completion", "created": 0,
                "model": MODEL_ID,
                "choices": [{"index": 0, "finish_reason": "stop",
                             "message": {"role": "assistant", "content": text}}],
                "usage": {"prompt_tokens": 0, "completion_tokens": approx,
                          "total_tokens": approx}}


if __name__ == "__main__":
    binary = native_binary()
    if binary is not None:
        os.execv(str(binary), [str(binary), *sys.argv[1:]])
    port = int(os.environ.get("NPU_PORT", "8082"))
    bind = os.environ.get("NPU_BIND", DEFAULT_BIND)
    ThreadingHTTPServer((bind, port), Handler).serve_forever()
