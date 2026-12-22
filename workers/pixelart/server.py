"""Pixel-art worker: XPixel MLX edit / base generation, palette lock, nearest upscale, cutout layer.

Speaks the same image API as apple-image so Powergate routes to it unchanged.
On ``/v1/images/edits`` the installed XPixel MLX 4-bit CLI (``--xpixel``)
converts a reference image into a native pixel-art sprite with optional
semantic RGBA cutout; an optional ``--renderer`` command supplies a local
text-to-image/edit backend and ``--segmenter`` supplies a pluggable foreground
mask for the separate RGBA cutout layer. Without external backends the worker
answers with a deterministic placeholder (or resized reference on edits) so the
HTTP path stays verifiable.
"""

from __future__ import annotations

import argparse
import base64
from http.server import BaseHTTPRequestHandler, HTTPServer
from io import BytesIO
import json
from pathlib import Path
import secrets
import shutil
import subprocess
import sys
import tempfile

from PIL import Image, ImageChops, UnidentifiedImageError

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))
from fluxibri.image_runtime import (IMAGE_TIMEOUT, MAX_IMAGE_REPLY,  # noqa: E402
                                    image_request, reference_bytes)
from fluxibri.pixelart import (build_pixelart_pipeline,  # noqa: E402
                               describe_pixelart_capabilities, make_pixelart,
                               nearest_upscale, nearest_upscale_to_canvas, sprite_sheet)
from workers.pixelart.gradient_segmenter import gradient_mask  # noqa: E402

MODEL = "pixelart-xpixel"
DEFAULT_XPIXEL = Path(__file__).resolve().parent / ".venv/bin/xpixel"


def _command_segmenter(command_template, *, timeout=60):
    """Wrap an external segmentation CLI (`{input}` -> `{output}` grayscale PNG mask)."""
    def run(image: Image.Image) -> Image.Image:
        with tempfile.TemporaryDirectory(prefix="fluxibri-segment-") as tmp:
            folder = Path(tmp)
            src = folder / "input.png"
            dst = folder / "mask.png"
            image.convert("RGB").save(src, format="PNG")
            command = [part.format(input=str(src), output=str(dst))
                       for part in command_template]
            subprocess.run(command, cwd=folder, stdin=subprocess.DEVNULL,
                           stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                           check=True, timeout=timeout)
            with Image.open(dst, formats=("PNG",)) as mask_image:
                return mask_image.convert("L")
    return run


class Handler(BaseHTTPRequestHandler):
    def log_message(self, format, *args):  # noqa: A002 - stdlib signature
        if getattr(self.server, "quiet", False):
            return
        super().log_message(format, *args)

    def reply(self, status, value):
        body = json.dumps(value).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def _capabilities(self):
        has_segmenter = bool(self.server.segmenter or self.server.segmenter_fn)
        caps = describe_pixelart_capabilities(
            renderer=bool(self.server.renderer),
            segmenter=has_segmenter,
            xpixel=bool(self.server.xpixel),
            max_edge=self.server.max_edge,
        )
        caps["gradient_fallback"] = self.server.gradient_fallback
        return caps

    def do_GET(self):
        pipeline = build_pixelart_pipeline(include_cutout=True).describe()
        caps = self._capabilities()
        if self.path == "/v1/models":
            return self.reply(200, {"data": [{
                "id": MODEL,
                "capability": "image",
                "operations": caps["operations"],
                "pipeline": pipeline,
                "capabilities": caps,
            }]})
        if self.path == "/healthz":
            return self.reply(200, {
                "status": "ok",
                "model": MODEL,
                "capability": "image",
                "renderer": bool(self.server.renderer),
                "xpixel": bool(self.server.xpixel),
                "segmenter": bool(self.server.segmenter or self.server.segmenter_fn),
                "pipeline": pipeline,
                "capabilities": caps,
            })
        self.reply(404, {"error": {"message": "Unknown endpoint."}})

    def do_sprite_sheet(self):
        try:
            size = int(self.headers.get("Content-Length", "0"))
            if not 0 < size <= 16 * 1024 * 1024:
                raise ValueError("Empty or too large.")
            self.connection.settimeout(30)
            raw = json.loads(self.rfile.read(size))
            frames_b64 = raw.get("frames") or []
            if not isinstance(frames_b64, list) or not (1 <= len(frames_b64) <= 64):
                raise ValueError("frames must contain 1-64 base64 images")
            frames = []
            for item in frames_b64:
                if not isinstance(item, str):
                    raise ValueError("Each frame must be a base64 PNG string.")
                with Image.open(BytesIO(base64.b64decode(item, validate=True)), formats=("PNG",)) as frame:
                    frames.append(frame.convert("RGBA"))
            palette = int(raw.get("palette", 32))
            if not 2 <= palette <= 256:
                raise ValueError("palette must be between 2 and 256")
            cols = raw.get("cols")
            rows = raw.get("rows")
            sheet = sprite_sheet(frames, cols=cols, rows=rows, padding=int(raw.get("padding", 0)))
            sheet = make_pixelart(sheet, colors=palette, target=(sheet.width, sheet.height))
            buf = BytesIO()
            sheet.save(buf, format="PNG")
            return self.reply(200, {"model": MODEL, "data": [{"b64_json": base64.b64encode(buf.getvalue()).decode("ascii")}]})
        except (UnidentifiedImageError, Image.DecompressionBombError):
            return self.reply(400, {"error": {"message": "Frames must be valid PNG images."}})
        except (ValueError, TypeError, KeyError, TimeoutError) as error:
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
            if not 0 < size <= 12 * 1024 * 1024:
                raise ValueError("Empty or too large.")
            self.connection.settimeout(30)
            raw = json.loads(self.rfile.read(size))
            if not isinstance(raw, dict):
                raise ValueError("An image request must be a JSON object.")
            palette = int(raw.pop("palette", 32))
            cutout = raw.pop("cutout", False)
            if not isinstance(cutout, bool):
                raise ValueError("cutout must be boolean")
            native_size = raw.pop("native_size", None)
            variation = int(raw.pop("variation", 0))
            if variation < 0 or variation > 11:
                raise ValueError("variation must be between 0 and 11")
            outline = raw.pop("outline", None)
            pixel_perfect = raw.pop("pixel_perfect", True)
            default_outline, default_native_size = ((2, 80), (1, 80), (3, 80))[variation % 3]
            outline = default_outline if outline is None else int(outline)
            native_size = default_native_size if native_size is None else int(native_size)
            if outline not in (1, 2, 3):
                raise ValueError("outline must be 1, 2, or 3")
            if not isinstance(pixel_perfect, bool):
                raise ValueError("pixel_perfect must be boolean")
            if native_size < 12 or native_size > 96:
                raise ValueError("native_size must be between 12 and 96")
            target_parts = str(raw.pop("target", "4096x4096")).lower().split("x")
            target = tuple(int(x) for x in target_parts)
            if len(target) != 2 or not all(256 <= v <= 4096 and v % 16 == 0 for v in target):
                raise ValueError("target must be WxH between 256 and 4096, multiples of 16")
            if not 2 <= palette <= 256:
                raise ValueError("palette must be between 2 and 256")
            mask_b64 = raw.pop("mask", None)
            payload = image_request(operation, raw)
            if max(payload["width"], payload["height"]) > self.server.max_edge:
                raise ValueError("The requested render size exceeds the configured worker limit.")
            reference = None
            if operation == "edit":
                ref_bytes = reference_bytes(payload["image"])
                with Image.open(BytesIO(ref_bytes), formats=("JPEG", "PNG")) as picture:
                    if max(picture.size) > 2048:
                        raise ValueError("Resize the reference to at most 2048 pixels per side.")
                    reference = (ref_bytes, picture.convert("RGB"))
            mask_image = None
            if mask_b64 is not None:
                mask_bytes = reference_bytes(mask_b64)
                with Image.open(BytesIO(mask_bytes), formats=("PNG", "JPEG")) as mask_pic:
                    if max(mask_pic.size) > 4096:
                        raise ValueError("Cutout mask exceeds 4096 pixels per side.")
                    mask_image = mask_pic.convert("L")
        except (UnidentifiedImageError, Image.DecompressionBombError):
            return self.reply(400, {"error": {"message": "Use one JPEG or PNG reference or mask image."}})
        except (ValueError, TypeError, KeyError, TimeoutError) as error:
            return self.reply(400, {"error": {"message": str(error)}})
        try:
            outcome = self.render(
                operation,
                payload,
                palette,
                target,
                native_size=native_size,
                outline=outline,
                pixel_perfect=pixel_perfect,
                cutout=cutout,
                reference=reference,
                mask_image=mask_image,
            )
        except Exception as error:  # noqa: BLE001 - worker boundary
            print(f"Pixelart worker: {type(error).__name__}: {error}", file=sys.stderr, flush=True)
            return self.reply(502, {"error": {"message": "Render failed."}})
        self.reply(200, outcome)

    def render(
        self,
        operation,
        payload,
        palette,
        target,
        *,
        native_size=64,
        outline=2,
        pixel_perfect=False,
        cutout=False,
        reference=None,
        mask_image=None,
    ):
        seed = payload.get("seed", secrets.randbits(32))
        source = "placeholder"
        base = None
        ref_bytes = reference[0] if reference is not None else None

        if operation == "edit" and self.server.xpixel:
            if ref_bytes is None:
                raise ValueError("Pixel-art conversion requires one reference image.")
            with tempfile.TemporaryDirectory(prefix="fluxibri-xpixel-") as tmp:
                folder = Path(tmp)
                reference_path = folder / "reference.png"
                output = folder / "sprite.png"
                reference_path.write_bytes(ref_bytes)
                command = [
                    self.server.xpixel, str(reference_path), "-o", str(output),
                    "--size", str(native_size), "--outline", str(outline),
                    "--transparent", "rgba" if cutout else "rgb",
                    "--backend", "mlx", "--bits", "4", "--seed", str(seed),
                ]
                if pixel_perfect:
                    command.append("--pixel-perfect")
                subprocess.run(
                    command, cwd=folder, stdin=subprocess.DEVNULL,
                    stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                    check=True, timeout=IMAGE_TIMEOUT - 15,
                )
                with Image.open(output) as picture:
                    base = picture.convert("RGBA" if cutout else "RGB")
            source = "xpixel"
        elif reference is not None:
            base = reference[1].resize((payload["width"], payload["height"]), Image.Resampling.BILINEAR)
        else:
            base = self.placeholder(payload["width"], payload["height"])

        if self.server.renderer:
            with tempfile.TemporaryDirectory(prefix="fluxibri-pixelart-") as tmp:
                folder = Path(tmp)
                output = folder / "base.png"
                prompt = folder / "prompt.txt"
                prompt.write_text(payload["prompt"], encoding="utf-8")
                ref_path = ""
                if ref_bytes is not None:
                    ref_file = folder / ("reference.png" if ref_bytes.startswith(b"\x89PNG\r\n\x1a\n") else "reference.jpg")
                    ref_file.write_bytes(ref_bytes)
                    ref_path = str(ref_file)
                command = [part.format(
                    model=str(self.server.model or ""), output=str(output),
                    prompt=str(prompt), width=payload["width"],
                    height=payload["height"], seed=seed,
                    operation=operation, reference=ref_path)
                    for part in self.server.renderer]
                subprocess.run(command, cwd=folder, stdin=subprocess.DEVNULL,
                               stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                               check=True, timeout=IMAGE_TIMEOUT - 15)
                with Image.open(output) as picture:
                    base = picture.convert("RGB")
            source = "renderer"

        # Post-processing is a named pipeline (palette_lock -> nearest_upscale -> optional cutout).
        # The worker keeps the primary RGB image intact on the full target canvas and emits any
        # cutout as an RGBA layer so downstream consumers receive both artefacts under one contract.
        segmenter_fn = self.server.segmenter_fn
        if segmenter_fn is None and self.server.segmenter:
            segmenter_fn = _command_segmenter(self.server.segmenter)
        want_cutout = bool(cutout) or mask_image is not None
        native_rgba = base.mode == "RGBA" and bool(cutout)
        native_alpha = base.getchannel("A") if native_rgba else None
        alpha_extrema = native_alpha.getextrema() if native_alpha is not None else None
        if (native_rgba and mask_image is None and segmenter_fn is None
                and self.server.gradient_fallback
                and alpha_extrema in ((0, 0), (255, 255))):
            # Recover a wholly empty or opaque XPixel alpha only when the
            # native RGB supports a distinguishable light background.
            mask_image = gradient_mask(base)
        refine_cutout = mask_image is not None or segmenter_fn is not None
        if native_rgba and refine_cutout:
            # Segment the native sprite before the target canvas introduces padding.
            # An explicit mask takes precedence over a configured segmenter.
            refinement = mask_image if mask_image is not None else segmenter_fn(base)
            refinement = refinement.convert("L")
            if refinement.size != base.size:
                refinement = refinement.resize(base.size, Image.Resampling.NEAREST)
            if alpha_extrema == (0, 0):
                # XPixel sometimes loses its entire alpha while leaving RGB
                # intact. A supplied/segmented/estimated mask replaces it;
                # otherwise multiplying by zero destroys every pixel.
                alpha = refinement
                base = base.copy()
                base.putalpha(alpha)
            else:
                alpha = ImageChops.multiply(native_alpha, refinement)
            alpha_sprite = Image.new("RGBA", base.size)
            alpha_sprite.putalpha(alpha)
            if target[0] % base.width == 0 and target[1] % base.height == 0:
                alpha_canvas = nearest_upscale(alpha_sprite, *target)
            else:
                alpha_canvas = nearest_upscale_to_canvas(alpha_sprite, *target)
            mask_image = alpha_canvas.getchannel("A")
        pipe = build_pixelart_pipeline(
            include_cutout=want_cutout and (not native_rgba or refine_cutout),
            segmenter=segmenter_fn,
        )
        result = pipe.run({
            "image": base,
            "palette": palette,
            "target": target,
            "cutout": want_cutout and (not native_rgba or refine_cutout),
            "mask": mask_image,
            "cutout_mode": "layer",
        })

        primary_image = result["image"]
        cutout_image = result.get("cutout_image")
        steps = list(result["steps"])

        if native_rgba:
            if cutout_image is None:
                cutout_image = primary_image
            opaque = Image.new("RGB", primary_image.size, (255, 255, 255))
            opaque.paste(primary_image.convert("RGB"), (0, 0), primary_image.getchannel("A"))
            primary_image = opaque
            bounds = cutout_image.getchannel("A").getbbox()
            if bounds is None:
                raise RuntimeError("The pixel-art cutout produced an empty alpha mask")
            cutout_image = cutout_image.crop(bounds)
            steps.append("cutout_trim")

        primary_buf = BytesIO()
        primary_image.save(primary_buf, format="PNG")
        primary_raw = primary_buf.getvalue()

        cutout_raw = None
        if cutout_image is not None:
            cutout_buf = BytesIO()
            cutout_image.convert("RGBA").save(cutout_buf, format="PNG")
            cutout_raw = cutout_buf.getvalue()

        total_bytes = len(primary_raw) + (len(cutout_raw) if cutout_raw is not None else 0)
        if total_bytes * 4 // 3 >= MAX_IMAGE_REPLY - 2048:
            raise RuntimeError("The output exceeds the image transport limit")

        item = {"b64_json": base64.b64encode(primary_raw).decode("ascii")}
        if cutout_raw is not None:
            cutout_b64 = base64.b64encode(cutout_raw).decode("ascii")
            item["cutout_b64_json"] = cutout_b64
            item["layers"] = {
                "cutout": {
                    "b64_json": cutout_b64,
                    "format": "png",
                    "channels": 4,
                },
            }
        return {
            "model": MODEL,
            "seed": seed,
            "source": source,
            "pipeline": result["pipeline"],
            "steps": steps,
            "render_settings": {
                "native_size": native_size,
                "outline": outline,
                "palette": palette,
                "pixel_perfect": pixel_perfect,
                "target": list(target),
            },
            "data": [item],
        }

    @staticmethod
    def placeholder(width, height):
        image = Image.new("RGB", (width, height))
        for x in range(width):
            for y in range(height):
                image.putpixel((x, y), (x % 256, y % 256, (x + y) % 256))
        return image


class PixelArtServer(HTTPServer):
    allow_reuse_address = True

    def __init__(
        self,
        address,
        *,
        renderer=(),
        segmenter=(),
        segmenter_fn=None,
        gradient_fallback=False,
        xpixel=None,
        model="",
        max_edge=2048,
        quiet=False,
    ):
        super().__init__(address, Handler)
        self.renderer = list(renderer)
        self.segmenter = list(segmenter)
        self.segmenter_fn = segmenter_fn
        self.gradient_fallback = gradient_fallback
        self.xpixel = str(Path(xpixel).resolve()) if xpixel else None
        self.model = model
        self.max_edge = max_edge
        self.quiet = quiet


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--host", default="127.0.0.1")
    parser.add_argument("--port", type=int, required=True)
    parser.add_argument("--model", default="", help="local base model pack")
    parser.add_argument("--renderer", nargs="+", default=[],
                        metavar="CMD", help="local text-to-image command with "
                        "{model} {output} {prompt} {width} {height} {seed} {operation} {reference}")
    parser.add_argument("--segmenter", nargs="+", default=[],
                        metavar="CMD", help="optional local cutout segmentation command with "
                        "{input} {output} writing a grayscale PNG mask")
    parser.add_argument("--gradient-fallback", action="store_true",
                        help="estimate a light gradient mask if XPixel alpha is fully opaque or empty")
    parser.add_argument("--max-edge", type=int, default=2048)
    parser.add_argument(
        "--xpixel",
        default=None,
        help="XPixel CLI used for semantic image-to-pixel conversion (auto-detected in .venv/bin/xpixel)",
    )
    args = parser.parse_args()
    if args.renderer and not shutil.which(args.renderer[0]):
        parser.error("--renderer command not found")
    if args.segmenter and not shutil.which(args.segmenter[0]):
        parser.error("--segmenter command not found")
    xpixel_path = None
    if args.xpixel is not None:
        if not Path(args.xpixel).is_file():
            parser.error("--xpixel must point to the installed CLI")
        xpixel_path = args.xpixel
    elif DEFAULT_XPIXEL.is_file():
        xpixel_path = str(DEFAULT_XPIXEL)
    with PixelArtServer(
        (args.host, args.port),
        renderer=args.renderer,
        segmenter=args.segmenter,
        gradient_fallback=args.gradient_fallback,
        xpixel=xpixel_path,
        model=args.model,
        max_edge=args.max_edge,
    ) as server:
        server.serve_forever()


if __name__ == "__main__":
    main()
