"""HTTP worker wrapping the isolated Sand3D Docker renderer.

Exposes the same inspectable worker contract as the other local services
(``/healthz``, ``/v1/models``, ``POST /v1/renders``) while preserving every
container limit and artifact validation enforced by ``render_local.py`` and
``protocol.py``.
"""

from __future__ import annotations

import argparse
import base64
import binascii
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import threading

_HERE = Path(__file__).resolve().parent
if str(_HERE) not in sys.path:
    sys.path.insert(0, str(_HERE))

from protocol import GLB_MAX, PNG_MAX, SOURCE_MAX, unpack  # noqa: E402
from render_local import IMAGE, render as render_isolated  # noqa: E402

MODEL = "sand3d-blender"
CAPABILITY = "render3d"
PIPELINE = {
    "name": "sand3d",
    "steps": ["validate_source", "render_isolated", "validate_artifacts"],
}
MAX_REQUEST_BYTES = 512 * 1024
BUSY_RETRY_AFTER_S = 15


def image_ready(image_name: str | None = None) -> bool:
    """Return True when the configured local Sand3D Docker image resolves."""
    target = image_name or os.environ.get("FLUXIBRI_SAND3D_IMAGE", IMAGE)
    try:
        resolved = subprocess.check_output(
            ["docker", "image", "inspect", "--format", "{{.Id}}", "--", target],
            text=True,
            stderr=subprocess.DEVNULL,
            timeout=5,
        ).strip()
    except (OSError, subprocess.SubprocessError):
        return False
    return bool(re.fullmatch(r"sha256:[a-f0-9]{64}", resolved))


def capabilities_payload(*, max_inflight: int = 1, sandbox: str = "docker") -> dict:
    return {
        "operations": ["render"],
        "formats": ["glb", "png"],
        "sandbox": sandbox,
        "max_source_bytes": SOURCE_MAX,
        "max_glb_bytes": GLB_MAX,
        "max_png_bytes": PNG_MAX,
        "max_inflight": max_inflight,
    }


def decode_source(payload: object, *, expected_model: str = MODEL) -> bytes:
    """Validate a render request payload and return bounded UTF-8 source bytes."""
    if not isinstance(payload, dict):
        raise ValueError("Render request must be a JSON object.")
    model = payload.get("model")
    if model is not None and model != expected_model:
        raise ValueError("Unknown 3D render model.")
    has_text = "source" in payload and payload["source"] is not None
    has_b64 = "source_b64" in payload and payload["source_b64"] is not None
    if has_text == has_b64:
        raise ValueError("Provide exactly one of 'source' or 'source_b64'.")
    if has_text:
        raw = payload["source"]
        if not isinstance(raw, str) or not raw.strip():
            raise ValueError("Sand3D source must be a non-empty string.")
        source = raw.encode("utf-8")
    else:
        encoded = payload["source_b64"]
        if not isinstance(encoded, str) or not encoded.strip():
            raise ValueError("Sand3D source_b64 must be a non-empty base64 string.")
        if len(encoded) > (SOURCE_MAX + 2) // 3 * 4 + 4:
            raise ValueError("Sand3D source exceeds the worker size limit.")
        try:
            source = base64.b64decode(encoded, validate=True)
        except (ValueError, binascii.Error) as error:
            raise ValueError("Sand3D source_b64 is not valid base64.") from error
        if not source.strip():
            raise ValueError("Sand3D source must not be empty.")
    if len(source) > SOURCE_MAX:
        raise ValueError("Sand3D source exceeds the worker size limit.")
    return source


class Handler(BaseHTTPRequestHandler):
    def log_message(self, format, *args):  # noqa: A002 - stdlib signature
        if getattr(self.server, "quiet", False):
            return
        super().log_message(format, *args)

    def reply(self, status: int, value: dict, headers: dict | None = None) -> None:
        body = json.dumps(value).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        for name, item in (headers or {}).items():
            self.send_header(name, str(item))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self) -> None:
        caps = capabilities_payload(
            max_inflight=self.server.max_inflight,
            sandbox=self.server.sandbox,
        )
        if self.path == "/v1/models":
            return self.reply(200, {
                "data": [{
                    "id": self.server.model,
                    "capability": CAPABILITY,
                    "operations": caps["operations"],
                    "pipeline": PIPELINE,
                    "capabilities": caps,
                }],
            })
        if self.path == "/healthz":
            ready = bool(self.server.ready_fn())
            return self.reply(200, {
                "status": "ok" if ready else "degraded",
                "model": self.server.model,
                "capability": CAPABILITY,
                "renderer_ready": ready,
                "pipeline": PIPELINE,
                "capabilities": caps,
            })
        self.reply(404, {"error": {"message": "Unknown 3D renderer endpoint."}})

    def do_POST(self) -> None:
        if self.path != "/v1/renders":
            return self.reply(404, {"error": {"message": "Unknown 3D renderer endpoint."}})
        try:
            size = int(self.headers.get("Content-Length", "0"))
            if not 0 < size <= MAX_REQUEST_BYTES:
                raise ValueError("The 3D render request is empty or too large.")
            self.connection.settimeout(30)
            payload = json.loads(self.rfile.read(size))
            source = decode_source(payload, expected_model=self.server.model)
        except (ValueError, UnicodeDecodeError, TimeoutError) as error:
            return self.reply(400, {"error": {"type": "bad_request", "message": str(error)}})

        if not self.server.slots.acquire(blocking=False):
            return self.reply(
                429,
                {"error": {"type": "capacity", "message": "The 3D render worker is busy."}},
                headers={"Retry-After": str(BUSY_RETRY_AFTER_S)},
            )
        try:
            frame = self.server.render_fn(source)
            glb, png = unpack(frame)
        except TimeoutError:
            return self.reply(504, {"error": {"type": "timeout",
                                              "message": "The isolated 3D renderer timed out."}})
        except Exception as error:  # noqa: BLE001 - worker boundary
            print(f"Sand3D worker: {type(error).__name__}: {error}", file=sys.stderr, flush=True)
            return self.reply(502, {"error": {"type": "render_failed",
                                              "message": "The isolated 3D renderer failed."}})
        finally:
            self.server.slots.release()

        self.reply(200, {
            "model": self.server.model,
            "pipeline": PIPELINE["name"],
            "steps": list(PIPELINE["steps"]),
            "artifacts": {
                "glb_b64": base64.b64encode(glb).decode("ascii"),
                "png_b64": base64.b64encode(png).decode("ascii"),
            },
        })


class Sand3DServer(ThreadingHTTPServer):
    daemon_threads = True
    allow_reuse_address = True

    def __init__(
        self,
        address: tuple[str, int],
        *,
        model: str = MODEL,
        max_inflight: int = 1,
        render_fn=render_isolated,
        ready_fn=image_ready,
        sandbox: str = "docker",
        quiet: bool = False,
    ):
        if max_inflight < 1:
            raise ValueError("max_inflight must be >= 1")
        super().__init__(address, Handler)
        self.model = model
        self.max_inflight = max_inflight
        self.slots = threading.Semaphore(max_inflight)
        self.render_fn = render_fn
        self.ready_fn = ready_fn
        self.sandbox = sandbox
        self.quiet = quiet


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--host", default="127.0.0.1", help="bind address (default: 127.0.0.1)")
    parser.add_argument("--port", type=int, default=8097, help="listen port (default: 8097)")
    parser.add_argument("--model", default=MODEL, help="advertised render model ID")
    parser.add_argument("--max-inflight", type=int, default=1, help="concurrent render cap")
    args = parser.parse_args()
    if args.max_inflight < 1:
        parser.error("--max-inflight must be at least 1")
    with Sand3DServer((args.host, args.port), model=args.model, max_inflight=args.max_inflight) as server:
        server.serve_forever()
    return 0


if __name__ == "__main__":
    sys.exit(main())
