"""Pixel-art worker: base generation, palette lock, nearest upscale.

Speaks the same image API as apple-image so Powergate routes to it unchanged.
The base renderer is a local command (MFLUX/SDXL or any local text-to-image
CLI) configured with ``--renderer``; without one the worker answers with a
deterministic placeholder so the HTTP path stays verifiable.
"""

import argparse
import base64
import json
from pathlib import Path
import secrets
import shutil
import subprocess
import sys
import tempfile
from http.server import BaseHTTPRequestHandler, HTTPServer
from io import BytesIO

from PIL import Image

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))
from fluxibri.image_runtime import IMAGE_TIMEOUT, MAX_IMAGE_REPLY, image_request
from fluxibri.pixelart import make_pixelart, sprite_sheet

MODEL = "pixelart-xpixel"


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

    def do_sprite_sheet(self):
        try:
            size = int(self.headers.get("Content-Length", "0"))
            raw = json.loads(self.rfile.read(size))
            frames_b64 = raw.get("frames") or []
            if not (1 <= len(frames_b64) <= 64):
                raise ValueError("frames must contain 1-64 base64 images")
            from io import BytesIO
            import base64 as _b64
            frames = []
            for item in frames_b64:
                frames.append(Image.open(BytesIO(_b64.b64decode(item, validate=True))))
            palette = int(raw.get("palette", 32))
            cols = raw.get("cols")
            rows = raw.get("rows")
            sheet = sprite_sheet(frames, cols=cols, rows=rows, padding=int(raw.get("padding", 0)))
            sheet = make_pixelart(sheet, colors=palette, target=(sheet.width, sheet.height))
            buf = BytesIO()
            sheet.save(buf, format="PNG")
            return self.reply(200, {"model": MODEL, "data": [{"b64_json": _b64.b64encode(buf.getvalue()).decode("ascii")}]} )
        except Exception as error:  # noqa: BLE001
            return self.reply(400, {"error": {"message": str(error)}})

    def do_POST(self):
        if self.path == "/v1/images/sprite-sheet":
            return self.do_sprite_sheet()
        operation = {
            "/v1/images/generations": "generate",
            "/v1/images/edits": "edit",
        }.get(self.path)
        if operation is None:
            return self.reply(404, {"error": {"message": "Unknown endpoint."}})
        try:
            size = int(self.headers.get("Content-Length", "0"))
            if not 0 < size <= 8 * 1024 * 1024:
                raise ValueError("Empty or too large.")
            raw = json.loads(self.rfile.read(size))
            palette = int(raw.pop("palette", 32))
            cutout = raw.pop("cutout", False)
            if not isinstance(cutout, bool):
                raise ValueError("cutout must be boolean")
            native_size = int(raw.pop("native_size", 64))
            variation = int(raw.pop("variation", 0))
            outline, native_size = ((2, 64), (1, 48), (3, 72))[variation % 3]
            if native_size < 12 or native_size > 96:
                raise ValueError("native_size must be between 12 and 96")
            target = tuple(int(x) for x in str(raw.pop("target", "4096x4096")).lower().split("x"))
            if len(target) != 2 or not all(256 <= v <= 4096 and v % 16 == 0 for v in target):
                raise ValueError("target must be WxH between 256 and 4096, multiples of 16")
            if not 2 <= palette <= 256:
                raise ValueError("palette must be between 2 and 256")
            payload = image_request(operation, raw)
            reference = payload.get("image")
        except (ValueError, KeyError) as error:
            return self.reply(400, {"error": {"message": str(error)}})
        try:
            rendered, cutout_rendered, seed = self.render(
                operation, payload, reference, palette, target, native_size, variation, cutout,
            )
        except Exception as error:  # noqa: BLE001 - worker boundary
            print(f"Pixelart worker: {type(error).__name__}: {error}", file=sys.stderr, flush=True)
            return self.reply(502, {"error": {"message": "Render failed."}})
        item = {"b64_json": rendered}
        if cutout_rendered is not None:
            item["cutout_b64_json"] = cutout_rendered
        self.reply(200, {"model": MODEL, "seed": seed, "data": [item]})

    def render(self, operation, payload, reference, palette, target, native_size, variation, cutout):
        outline = (2, 1, 3)[variation % 3]
        seed = payload.get("seed", secrets.randbits(32))
        base = None
        if operation == "edit":
            if not reference:
                raise ValueError("Pixel-art conversion requires one reference image.")
            import base64 as _b64
            with tempfile.TemporaryDirectory(prefix="fluxibri-xpixel-") as tmp:
                folder = Path(tmp)
                reference_path = folder / "reference.png"
                output = folder / "sprite.png"
                reference_path.write_bytes(_b64.b64decode(reference, validate=True))
                command = [
                    self.server.xpixel, str(reference_path), "-o", str(output),
                    "--size", str(native_size), "--outline", "2",
                    "--transparent", "rgba" if cutout else "rgb",
                    "--backend", "mlx", "--bits", "4", "--seed", str(seed),
                ]
                command[command.index("--outline") + 1] = str(outline)
                subprocess.run(
                    command, cwd=folder, stdin=subprocess.DEVNULL,
                    stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                    check=True, timeout=IMAGE_TIMEOUT - 15,
                )
                with Image.open(output) as picture:
                    base = picture.convert("RGBA" if cutout else "RGB")
        if base is None:
            base = self.placeholder(payload["width"], payload["height"])
        if self.server.renderer:
            with tempfile.TemporaryDirectory(prefix="fluxibri-pixelart-") as tmp:
                folder = Path(tmp)
                output = folder / "base.png"
                prompt = folder / "prompt.txt"
                prompt.write_text(payload["prompt"], encoding="utf-8")
                command = [part.format(
                    model=str(self.server.model or ""), output=str(output),
                    prompt=str(prompt), width=payload["width"],
                    height=payload["height"], seed=seed)
                    for part in self.server.renderer]
                subprocess.run(command, cwd=folder, stdin=subprocess.DEVNULL,
                               stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                               check=True, timeout=IMAGE_TIMEOUT - 15)
                with Image.open(output) as picture:
                    base = picture.convert("RGB")
        out = make_pixelart(base, colors=palette, target=target)
        cutout_out = out if cutout and out.mode == "RGBA" else None
        if cutout_out is not None:
            bounds = cutout_out.getchannel("A").getbbox()
            if bounds is None:
                raise RuntimeError("The pixel-art cutout produced an empty alpha mask")
            cutout_out = cutout_out.crop(bounds)
            alpha = cutout_out.getchannel("A")
            opaque = Image.new("RGB", cutout_out.size, (255, 255, 255))
            opaque.paste(cutout_out.convert("RGB"), (0, 0), alpha)
            out = opaque
        buffer = BytesIO()
        out.save(buffer, format="PNG")
        if len(buffer.getvalue()) * 4 // 3 >= MAX_IMAGE_REPLY - 1024:
            raise RuntimeError("The output exceeds the image transport limit")
        cutout_encoded = None
        if cutout_out is not None:
            cutout_buffer = BytesIO()
            cutout_out.save(cutout_buffer, format="PNG")
            cutout_encoded = base64.b64encode(cutout_buffer.getvalue()).decode("ascii")
        return base64.b64encode(buffer.getvalue()).decode("ascii"), cutout_encoded, seed

    @staticmethod
    def placeholder(width, height):
        image = Image.new("RGB", (width, height))
        for x in range(width):
            for y in range(height):
                image.putpixel((x, y), (x % 256, y % 256, (x + y) % 256))
        return image


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--port", type=int, required=True)
    parser.add_argument("--model", default="", help="local base model pack")
    parser.add_argument("--renderer", nargs="+", default=[],
                        metavar="CMD", help="local text-to-image command with "
                        "{model} {output} {prompt} {width} {height} {seed}")
    parser.add_argument("--max-edge", type=int, default=2048)
    parser.add_argument(
        "--xpixel",
        default=str(Path(__file__).resolve().parent / ".venv/bin/xpixel"),
        help="XPixel CLI used for semantic image-to-pixel conversion",
    )
    args = parser.parse_args()
    if args.renderer and not shutil.which(args.renderer[0]):
        parser.error("--renderer command not found")
    with HTTPServer(("127.0.0.1", args.port), Handler) as server:
        server.renderer = args.renderer
        server.model = args.model
        server.max_edge = args.max_edge
        if not Path(args.xpixel).is_file():
            parser.error("--xpixel must point to the installed CLI")
        server.xpixel = str(Path(args.xpixel).resolve())
        server.serve_forever()


if __name__ == "__main__":
    main()
