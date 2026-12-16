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
from fluxibri.image_runtime import IMAGE_TIMEOUT, MAX_IMAGE_REPLY, image_request, reference_bytes

COMMANDS = {"generate": "mflux-generate-flux2", "edit": "mflux-generate-flux2-edit"}
MODEL = "flux2-klein-4b"


class Handler(BaseHTTPRequestHandler):
    def reply(self, status, value):
        body = json.dumps(value).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path == "/v1/models":
            return self.reply(200, {"data": [{"id": MODEL}]})
        self.reply(404, {"error": {"message": "Unknown image endpoint."}})

    def do_POST(self):
        operation = {"/v1/images/generations": "generate", "/v1/images/edits": "edit"}.get(self.path)
        if operation is None:
            return self.reply(404, {"error": {"message": "Unknown image endpoint."}})
        try:
            size = int(self.headers.get("Content-Length", "0"))
            if not 0 < size <= 8 * 1024 * 1024:
                raise ValueError("The image request is empty or too large.")
            self.connection.settimeout(30)
            payload = image_request(operation, json.loads(self.rfile.read(size)))
            if payload.get("model", MODEL) != MODEL:
                raise ValueError("This image model is unavailable.")
            if max(payload["width"], payload["height"]) > self.server.max_edge:
                raise ValueError("The requested render size exceeds the configured worker limit.")
            reference = reference_bytes(payload["image"]) if operation == "edit" else None
            if reference is not None:
                with Image.open(BytesIO(reference), formats=("JPEG", "PNG")) as picture:
                    if max(picture.size) > 2048:
                        raise ValueError("Resize the reference to at most 2048 pixels per side.")
        except (UnidentifiedImageError, Image.DecompressionBombError):
            return self.reply(400, {"error": {"message": "Use one JPEG or PNG reference image."}})
        except (ValueError, TimeoutError) as error:
            return self.reply(400, {"error": {"message": str(error)}})
        try:
            rendered, seed = self.render(operation, payload, reference)
        except (OSError, RuntimeError, subprocess.SubprocessError) as error:
            print(f"Image worker: {type(error).__name__}", file=sys.stderr, flush=True)
            return self.reply(502, {"error": {"message": "The image render could not finish within the worker limits."}})
        self.reply(200, {"model": MODEL, "seed": seed, "data": [{"b64_json": rendered}]})

    def render(self, operation, payload, reference):
        with tempfile.TemporaryDirectory(prefix="fluxibri-render-") as temporary:
            folder = Path(temporary)
            output = folder / "output.png"
            prompt = folder / "prompt.txt"
            prompt.write_text(payload["prompt"], encoding="utf-8")
            seed = payload.get("seed", secrets.randbits(32))
            executable = Path(sys.executable).parent / COMMANDS[operation]
            command = [str(executable), "--model", str(self.server.model), "--base-model", MODEL,
                       "--steps", "4", "--low-ram", "--no-exif", "--seed", str(seed),
                       "--width", str(payload["width"]), "--height", str(payload["height"]),
                       "--output", str(output), "--prompt-file", str(prompt)]
            if reference is not None:
                path = folder / ("reference.png" if reference.startswith(b"\x89PNG\r\n\x1a\n") else "reference.jpg")
                path.write_bytes(reference)
                command.extend(("--image-paths", str(path)))
            subprocess.run(command, cwd=folder, stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
                           stderr=subprocess.DEVNULL, check=True, timeout=IMAGE_TIMEOUT - 15,
                           env={**os.environ, "HF_HUB_OFFLINE": "1", "TRANSFORMERS_OFFLINE": "1"})
            if output.stat().st_size * 4 / 3 >= MAX_IMAGE_REPLY - 1024:
                raise RuntimeError("The output exceeds the image transport limit")
            return base64.b64encode(output.read_bytes()).decode("ascii"), seed


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--model", type=Path, required=True, help="directory of the local MFLUX Q4 pack")
    parser.add_argument("--port", type=int, required=True)
    parser.add_argument("--max-edge", type=int, default=1536, choices=range(256, 2049, 16))
    args = parser.parse_args()
    if not args.model.is_dir():
        parser.error("--model must point to an existing local model directory")
    with HTTPServer(("127.0.0.1", args.port), Handler) as server:
        server.model = args.model.resolve()
        server.max_edge = args.max_edge
        server.serve_forever()


if __name__ == "__main__":
    main()
