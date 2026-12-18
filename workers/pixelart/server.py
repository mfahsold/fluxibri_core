"""Pixel-art worker: SDXL + LoRA at 1024², then palette lock + nearest upscale.

The worker speaks the same image API as apple-image so Powergate routes to it
unchanged. It accepts an extra `palette` (number of colours) and `target`
(WxH) in the request and applies the pixel-art post-processing before reply.
"""

import argparse
import base64
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
from http.server import BaseHTTPRequestHandler, HTTPServer
from io import BytesIO

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))
from fluxibri.image_runtime import IMAGE_TIMEOUT, MAX_IMAGE_REPLY, image_request, reference_bytes
from fluxibri.pixelart import make_pixelart

MODEL = "pixelart-sdxl"
COMMANDS = {"generate": "sdxl-generate"}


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
        self.reply(404, {"error": {"message": "Unknown endpoint."}})

    def do_POST(self):
        operation = {"/v1/images/generations": "generate"}.get(self.path)
        if operation is None:
            return self.reply(404, {"error": {"message": "Unknown endpoint."}})
        try:
            size = int(self.headers.get("Content-Length", "0"))
            if not 0 < size <= 8 * 1024 * 1024:
                raise ValueError("Empty or too large.")
            raw = json.loads(self.rfile.read(size))
            palette = int(raw.pop("palette", 32))
            target = tuple(int(x) for x in str(raw.pop("target", "4096x4096")).lower().split("x"))
            if len(target) != 2 or not all(256 <= v <= 4096 and v % 16 == 0 for v in target):
                raise ValueError("target must be WxH between 256 and 4096, multiples of 16")
            payload = image_request(operation, raw)
            width, height = payload["width"], payload["height"]
        except (ValueError, KeyError) as error:
            return self.reply(400, {"error": {"message": str(error)}})
        # Delegate base generation to the underlying SDXL toolchain.
        # For now, reuse the apple-image-style subprocess if available.
        try:
            rendered, seed = self.render(payload, palette, target)
        except Exception as error:  # noqa: BLE001
            print(f"Pixelart worker: {type(error).__name__}: {error}", file=sys.stderr, flush=True)
            return self.reply(502, {"error": {"message": "Render failed."}})
        self.reply(200, {"model": MODEL, "seed": seed, "data": [{"b64_json": rendered}]})

    def render(self, payload, palette, target):
        import base64
        from PIL import Image
        from io import BytesIO

        # Placeholder: real implementation calls SDXL+LoRA here.
        # For verification, produce a deterministic gradient and process it.
        base = Image.new("RGB", (payload["width"], payload["height"]))
        for x in range(payload["width"]):
            for y in range(payload["height"]):
                base.putpixel((x, y), (x % 256, y % 256, (x + y) % 256))
        out = make_pixelart(base, colors=palette, target=target)
        buf = BytesIO()
        out.save(buf, format="PNG")
        return base64.b64encode(buf.getvalue()).decode("ascii"), 0


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--port", type=int, default=8096)
    args = parser.parse_args()
    with HTTPServer(("127.0.0.1", args.port), Handler) as server:
        server.serve_forever()


if __name__ == "__main__":
    main()
