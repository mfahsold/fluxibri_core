"""Loopback FLUX.2 render worker. Each admitted render releases MLX on exit."""

import argparse
import base64
import json
import os
from pathlib import Path
import secrets
import subprocess
import sys
import tempfile
from http.server import BaseHTTPRequestHandler, HTTPServer
from io import BytesIO

from PIL import Image, UnidentifiedImageError

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))
from fluxibri.image_runtime import (IMAGE_TIMEOUT, MAX_IMAGE_REPLY, image_request,  # noqa: E402
                                    reference_bytes)

COMMANDS = {"generate": "mflux-generate-flux2", "edit": "mflux-generate-flux2-edit"}
MODEL = "flux2-klein-4b"
DEFAULT_MAX_REQUEST_BYTES = 32 * 1024 * 1024


class Handler(BaseHTTPRequestHandler):
    def reply(self, status, value, headers=None):
        body = json.dumps(value).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        for key, item in (headers or {}).items():
            self.send_header(key, item)
        self.end_headers()
        try:
            self.wfile.write(body)
        except (BrokenPipeError, ConnectionResetError):
            pass

    def error(self, status, code, message, detail=""):
        payload = {"error": {"type": "request" if status < 500 else "render",
                             "code": code, "message": message}}
        if detail:
            payload["error"]["detail"] = detail
        return self.reply(status, payload, {"X-Fluxibri-Error-Code": code})

    def do_GET(self):
        if self.path == "/healthz":
            return self.reply(200, {
                "status": "ok", "model": self.server.model_name,
                "capability": "image",
                "max_edge": self.server.max_edge,
                "steps": self.server.steps,
                "guidance": self.server.guidance,
                "low_ram": self.server.low_ram,
                "max_request_bytes": self.server.max_request_bytes,
                "max_reference_edge": self.server.max_reference_edge,
            })
        if self.path == "/v1/models":
            return self.reply(200, {"data": [{"id": self.server.model_name}]})
        self.reply(404, {"error": {"code": "unknown_endpoint",
                                   "message": "Unknown image endpoint."}})

    def do_POST(self):
        operation = {"/v1/images/generations": "generate", "/v1/images/edits": "edit"}.get(self.path)
        if operation is None:
            return self.reply(404, {"error": {"code": "unknown_endpoint",
                                              "message": "Unknown image endpoint."}})
        try:
            size = int(self.headers.get("Content-Length", "0"))
            if not 0 < size <= self.server.max_request_bytes:
                raise ValueError("The image request is empty or too large.")
            self.connection.settimeout(30)
            payload = image_request(operation, json.loads(self.rfile.read(size)))
            if payload.get("model", self.server.model_name) != self.server.model_name:
                return self.error(400, "model_unavailable", "This image model is unavailable.")
            if max(payload["width"], payload["height"]) > self.server.max_edge:
                raise ValueError("The requested render size exceeds the configured worker limit.")
            reference = reference_bytes(payload["image"]) if operation == "edit" else None
            if reference is not None:
                with Image.open(BytesIO(reference), formats=("JPEG", "PNG")) as picture:
                    if max(picture.size) > self.server.max_reference_edge:
                        raise ValueError("Resize the reference to at most %d pixels per side."
                                         % self.server.max_reference_edge)
        except (UnidentifiedImageError, Image.DecompressionBombError):
            return self.error(400, "invalid_reference", "Use one JPEG or PNG reference image.")
        except (ValueError, TimeoutError) as error:
            return self.error(400, "invalid_request", str(error))
        try:
            rendered, seed = self.render(operation, payload, reference)
        except subprocess.TimeoutExpired as error:
            print(f"Image worker: timeout {type(error).__name__}", file=sys.stderr, flush=True)
            return self.error(502, "timeout", "The image render exceeded the worker timeout.")
        except OSError as error:
            print(f"Image worker: {type(error).__name__}", file=sys.stderr, flush=True)
            return self.error(502, "backend_unavailable",
                              "The image renderer could not start.")
        except (RuntimeError, subprocess.SubprocessError) as error:
            print(f"Image worker: {type(error).__name__}", file=sys.stderr, flush=True)
            return self.error(502, "render_failed",
                              "The image render could not finish within the worker limits.",
                              detail=str(error)[:300])
        self.reply(200, {"model": self.server.model_name, "seed": seed,
                         "data": [{"b64_json": rendered}]})

    def render(self, operation, payload, reference):
        with tempfile.TemporaryDirectory(prefix="fluxibri-render-") as temporary:
            folder = Path(temporary)
            output = folder / "output.png"
            prompt = folder / "prompt.txt"
            prompt.write_text(payload["prompt"], encoding="utf-8")
            seed = payload.get("seed", secrets.randbits(32))
            executable = Path(sys.executable).parent / COMMANDS[operation]
            command = [str(executable), "--model", str(self.server.model),
                       "--base-model", self.server.model_name,
                       "--steps", str(self.server.steps), "--no-exif", "--seed", str(seed),
                       "--width", str(payload["width"]), "--height", str(payload["height"]),
                       "--output", str(output), "--prompt-file", str(prompt)]
            if self.server.guidance is not None:
                command.extend(("--guidance", str(self.server.guidance)))
            if self.server.low_ram:
                command.append("--low-ram")
            if reference is not None:
                path = folder / ("reference.png" if reference.startswith(b"\x89PNG\r\n\x1a\n") else "reference.jpg")
                path.write_bytes(reference)
                command.extend(("--image-paths", str(path)))
            subprocess.run(command, cwd=folder, stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
                           stderr=subprocess.DEVNULL, check=True, timeout=max(30, IMAGE_TIMEOUT - 15),
                           env={**os.environ, "HF_HUB_OFFLINE": "1", "TRANSFORMERS_OFFLINE": "1"})
            if output.stat().st_size * 4 / 3 >= MAX_IMAGE_REPLY - 1024:
                raise RuntimeError("The output exceeds the image transport limit")
            return base64.b64encode(output.read_bytes()).decode("ascii"), seed


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--model", type=Path, required=True, help="directory of the local MFLUX Q4 pack")
    parser.add_argument("--model-name", default=MODEL, help="advertised model name")
    parser.add_argument("--port", type=int, required=True)
    parser.add_argument("--max-edge", type=int, default=2048, choices=range(256, 4097, 16))
    parser.add_argument("--max-reference-edge", type=int, default=4096)
    parser.add_argument("--max-request-bytes", type=int, default=DEFAULT_MAX_REQUEST_BYTES)
    parser.add_argument("--steps", type=int, default=4)
    parser.add_argument("--guidance", type=float, default=None)
    parser.add_argument("--low-ram", action=argparse.BooleanOptionalAction, default=True)
    args = parser.parse_args(argv)
    if not args.model.is_dir():
        parser.error("--model must point to an existing local model directory")
    if args.steps < 1 or args.steps > 100:
        parser.error("--steps must be between 1 and 100")
    if args.max_reference_edge < 256:
        parser.error("--max-reference-edge must be at least 256")
    with HTTPServer(("127.0.0.1", args.port), Handler) as server:
        server.model = args.model.resolve()
        server.model_name = args.model_name
        server.max_edge = args.max_edge
        server.max_reference_edge = args.max_reference_edge
        server.max_request_bytes = args.max_request_bytes
        server.steps = args.steps
        server.guidance = args.guidance
        server.low_ram = args.low_ram
        server.serve_forever()


if __name__ == "__main__":
    main()
