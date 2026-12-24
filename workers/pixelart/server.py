"""Pixel-art worker: XPixel MLX edit / high-detail grid snap, palette lock, upscale, cutout.

Speaks the same image API as apple-image so Powergate routes to it unchanged.
On ``/v1/images/edits`` the installed XPixel MLX CLI converts a reference
image into a native pixel-art sprite up to its 96-pixel native limit; larger
native grids (128-512) use a high-detail grid snap from a high-resolution
reference/renderer instead. Optional ``--renderer`` and ``--segmenter``
commands supply local generation and foreground masks.
"""

from __future__ import annotations

import argparse
import base64
import json
import os
from http.server import BaseHTTPRequestHandler, HTTPServer
from io import BytesIO
from pathlib import Path
import secrets
import shutil
import signal
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request

from PIL import Image, ImageChops, UnidentifiedImageError

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))
from fluxibri.image_runtime import (IMAGE_TIMEOUT, MAX_IMAGE_REPLY, image_request,  # noqa: E402
                                    reference_bytes)
from fluxibri.pixelart import (MAX_NATIVE_SIZE, PRINT_MIN_NATIVE_SIZE,  # noqa: E402
                               PRINT_PROFILE, auto_native_grid,
                               build_pixelart_pipeline,
                               describe_pixelart_capabilities, make_pixelart,
                               nearest_upscale, nearest_upscale_to_canvas,
                               snap_to_grid, sprite_sheet)
from workers.pixelart.gradient_segmenter import gradient_mask  # noqa: E402

MODEL = "pixelart-xpixel"
DEFAULT_XPIXEL = Path(__file__).resolve().parent / ".venv/bin/xpixel"
DEFAULT_MAX_TARGET_EDGE = 5120
DEFAULT_MAX_REFERENCE_EDGE = 4096
DEFAULT_MAX_REQUEST_BYTES = 32 * 1024 * 1024
SUPPORTED_MODELS = ("pixelart-xpixel", "pixelart")
XPIXEL_MAX_NATIVE = 96
NATIVE_PRESETS = (128, 192, 256, 320, 512)


class WorkerError(Exception):
    def __init__(self, code: str, message: str, *, status: int = 502,
                 stage: str = "", detail: str = ""):
        super().__init__(message)
        self.code = code
        self.message = message
        self.status = status
        self.stage = stage
        self.detail = detail


def _command_segmenter(command_template, *, timeout=60, binary=True, threshold=128):
    """Wrap an external segmentation CLI (`{input}` -> `{output}` mask PNG)."""
    def run(image: Image.Image) -> Image.Image:
        with tempfile.TemporaryDirectory(prefix="fluxibri-segment-") as tmp:
            folder = Path(tmp)
            src = folder / "input.png"
            dst = folder / "mask.png"
            image.convert("RGB").save(src, format="PNG")
            command = [part.format(input=str(src), output=str(dst))
                       for part in command_template]
            try:
                subprocess.run(command, cwd=folder, stdin=subprocess.DEVNULL,
                               stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                               check=True, timeout=timeout)
            except subprocess.TimeoutExpired as error:
                raise WorkerError("timeout", "The segmentation backend timed out.",
                                  stage="segmenter", detail=command[0]) from error
            except subprocess.CalledProcessError as error:
                raise WorkerError("segmenter_failed", "The segmentation backend failed.",
                                  stage="segmenter",
                                  detail="exit=%s" % error.returncode) from error
            except OSError as error:
                raise WorkerError("segmenter_unavailable",
                                  "The segmentation backend could not start.",
                                  stage="segmenter", detail=str(error)) from error
            with Image.open(dst, formats=("PNG",)) as mask_image:
                mask = mask_image.convert("L")
                if binary:
                    mask = mask.point(lambda value: 255 if value >= threshold else 0)
                return mask
    return run


def _threshold_mask(mask: Image.Image, threshold: int = 128) -> Image.Image:
    return mask.convert("L").point(lambda value: 255 if value >= threshold else 0)


class Handler(BaseHTTPRequestHandler):
    def log_message(self, format, *args):  # noqa: A002 - stdlib signature
        if getattr(self.server, "quiet", False):
            return
        super().log_message(format, *args)

    def reply(self, status, value, headers=None):
        body = json.dumps(value).encode("utf-8")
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

    def reply_error(self, error: WorkerError):
        payload = {"error": {
            "type": "request" if error.status < 500 else "render",
            "code": error.code,
            "message": error.message,
            "stage": error.stage or "worker",
        }}
        if error.detail:
            payload["error"]["detail"] = error.detail
        return self.reply(error.status, payload, {"X-Fluxibri-Error-Code": error.code})

    def _capabilities(self):
        has_segmenter = bool(self.server.segmenter or self.server.segmenter_fn)
        caps = describe_pixelart_capabilities(
            renderer=bool(self.server.renderer),
            segmenter=has_segmenter,
            xpixel=bool(self.server.xpixel),
            sdxl=bool(self.server.sdxl),
            max_edge=self.server.max_edge,
            max_target_edge=self.server.max_target_edge,
            xpixel_bits=self.server.xpixel_bits,
            binary_alpha=self.server.binary_alpha_default,
        )
        caps["gradient_fallback"] = self.server.gradient_fallback
        caps["max_request_bytes"] = self.server.max_request_bytes
        caps["max_reference_edge"] = self.server.max_reference_edge
        caps["xpixel_lora_scale"] = self.server.xpixel_lora_scale
        caps["xpixel_local_files_only"] = self.server.xpixel_local_files_only
        caps["release_before_render"] = bool(self.server.release_urls)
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
        self.reply(404, {"error": {"type": "not_found", "code": "unknown_endpoint",
                                   "message": "Unknown endpoint."}})

    def do_sprite_sheet(self):
        try:
            size = int(self.headers.get("Content-Length", "0"))
            if not 0 < size <= self.server.max_request_bytes:
                raise WorkerError("request_too_large", "Empty or too large.",
                                  status=400, stage="request")
            self.connection.settimeout(30)
            raw = json.loads(self.rfile.read(size))
            frames_b64 = raw.get("frames") or []
            if not isinstance(frames_b64, list) or not (1 <= len(frames_b64) <= 64):
                raise WorkerError("invalid_frames", "frames must contain 1-64 base64 images",
                                  status=400, stage="request")
            frames = []
            for item in frames_b64:
                if not isinstance(item, str):
                    raise WorkerError("invalid_frames",
                                      "Each frame must be a base64 PNG string.",
                                      status=400, stage="request")
                try:
                    data = base64.b64decode(item, validate=True)
                    with Image.open(BytesIO(data), formats=("PNG",)) as frame:
                        frames.append(frame.convert("RGBA"))
                except (ValueError, UnidentifiedImageError, OSError) as error:
                    raise WorkerError("invalid_frames", "Frames must be valid PNG images.",
                                      status=400, stage="request") from error
            palette = int(raw.get("palette", 32))
            if not (palette == 0 or 2 <= palette <= 256):
                raise WorkerError("invalid_palette",
                                  "palette must be 0 (no quantization) or between 2 and 256",
                                  status=400, stage="request")
            dither = str(raw.get("dither", "none")).lower()
            quantizer = str(raw.get("quantizer", "mediancut")).lower()
            cols = raw.get("cols")
            rows = raw.get("rows")
            try:
                sheet = sprite_sheet(frames, cols=cols, rows=rows,
                                     padding=int(raw.get("padding", 0)))
                sheet = make_pixelart(sheet, colors=palette,
                                      target=(sheet.width, sheet.height),
                                      quantizer=quantizer, dither=dither)
            except ValueError as error:
                raise WorkerError("invalid_request", str(error), status=400,
                                  stage="sprite-sheet") from error
            buf = BytesIO()
            sheet.save(buf, format="PNG")
            return self.reply(200, {"model": MODEL, "data": [{
                "b64_json": base64.b64encode(buf.getvalue()).decode("ascii")}]})
        except WorkerError as error:
            return self.reply_error(error)
        except (UnidentifiedImageError, Image.DecompressionBombError):
            return self.reply_error(WorkerError("invalid_frames",
                                                "Frames must be valid PNG images.",
                                                status=400, stage="sprite-sheet"))
        except (ValueError, TypeError, KeyError, TimeoutError) as error:
            return self.reply_error(WorkerError("invalid_request", str(error), status=400,
                                                stage="sprite-sheet"))

    def _parse_request(self, operation, raw):
        if not isinstance(raw, dict):
            raise WorkerError("invalid_request", "An image request must be a JSON object.",
                              status=400, stage="request")
        preset = raw.pop("preset", None)
        if preset is not None and preset != PRINT_PROFILE:
            raise WorkerError("invalid_preset",
                              "preset must be %s" % PRINT_PROFILE,
                              status=400, stage="request")
        print_preset = preset == PRINT_PROFILE
        if print_preset and operation != "edit":
            raise WorkerError("invalid_preset",
                              "pxltshirt-print requires /v1/images/edits with a reference image",
                              status=400, stage="request")
        palette = int(raw.pop("palette", 32))
        if not (palette == 0 or 2 <= palette <= 256):
            raise WorkerError("invalid_palette",
                              "palette must be 0 (no quantization) or between 2 and 256",
                              status=400, stage="request")
        cutout = raw.pop("cutout", True if print_preset else False)
        if not isinstance(cutout, bool):
            raise WorkerError("invalid_cutout", "cutout must be boolean",
                              status=400, stage="request")
        if print_preset and not cutout:
            raise WorkerError("invalid_preset",
                              "pxltshirt-print requires cutout: true",
                              status=400, stage="request")
        native_explicit = "native_size" in raw
        if print_preset and native_explicit:
            raise WorkerError("invalid_preset",
                              "pxltshirt-print chooses native_size automatically",
                              status=400, stage="request")
        native_value = raw.pop("native_size", None)
        variation = int(raw.pop("variation", 0))
        if variation < 0 or variation > 11:
            raise WorkerError("invalid_variation", "variation must be between 0 and 11",
                              status=400, stage="request")
        outline = raw.pop("outline", None)
        pixel_perfect = raw.pop("pixel_perfect", True)
        default_outline, default_native_size = ((2, 80), (1, 80), (3, 80))[variation % 3]
        try:
            outline = default_outline if outline is None else int(outline)
            native_size = default_native_size if native_value is None else int(native_value)
        except (TypeError, ValueError) as error:
            raise WorkerError("invalid_request", "outline and native_size must be integers",
                              status=400, stage="request") from error
        if outline not in (1, 2, 3):
            raise WorkerError("invalid_outline",
                              "outline must be 1 (lineless), 2 (natural thin), or 3 (crisp 1px dark)",
                              status=400, stage="request")
        if not isinstance(pixel_perfect, bool):
            raise WorkerError("invalid_pixel_perfect", "pixel_perfect must be boolean",
                              status=400, stage="request")
        if native_size < 12 or native_size > MAX_NATIVE_SIZE:
            raise WorkerError("invalid_native_size",
                              "native_size must be between 12 and %d"
                              % MAX_NATIVE_SIZE,
                              status=400, stage="request")
        target_default = "4000x4000" if print_preset else "4096x4096"
        target_parts = str(raw.pop("target", target_default)).lower().split("x")
        try:
            target = tuple(int(x) for x in target_parts)
        except ValueError as error:
            raise WorkerError("invalid_target", "target must be WxH",
                              status=400, stage="request") from error
        if (len(target) != 2
                or not all(256 <= v <= self.server.max_target_edge and v % 16 == 0
                           for v in target)):
            raise WorkerError(
                "invalid_target",
                "target must be WxH between 256 and %d, multiples of 16"
                % self.server.max_target_edge, status=400, stage="request")
        mask_b64 = raw.pop("mask", None)
        dpi = raw.pop("dpi", 300 if print_preset else None)
        if dpi is not None:
            if type(dpi) is not int or not 72 <= dpi <= 1200:
                raise WorkerError("invalid_dpi",
                                  "dpi must be an integer between 72 and 1200",
                                  status=400, stage="request")
        quantizer = str(raw.pop("quantizer", "mediancut")).lower()
        if quantizer not in ("mediancut", "maxcoverage", "fastoctree", "libimagequant"):
            raise WorkerError("invalid_quantizer",
                              "quantizer must be mediancut, maxcoverage, fastoctree or libimagequant",
                              status=400, stage="request")
        dither = str(raw.pop("dither", "none")).lower()
        if dither not in ("none", "ordered", "rasterize", "floyd-steinberg", "floyd"):
            raise WorkerError("invalid_dither",
                              "dither must be none, ordered, rasterize or floyd-steinberg",
                              status=400, stage="request")
        def flag(name, default):
            value = raw.pop(name, default)
            if not isinstance(value, bool):
                raise WorkerError("invalid_" + name, "%s must be boolean" % name,
                                  status=400, stage="request")
            return value
        palette_foreground = flag("palette_foreground", True)
        require_cutout = flag("require_cutout", print_preset)
        binary_alpha = flag("binary_alpha",
                            True if print_preset else self.server.binary_alpha_default)
        include_legacy = flag("include_legacy_cutout_alias",
                              False if print_preset else True)
        model_name = raw.get("model")
        if model_name not in (None, ""):
            if not isinstance(model_name, str):
                raise WorkerError("model_unavailable", "Use a configured image model name.",
                                  status=400, stage="request")
            supported = set(SUPPORTED_MODELS)
            if self.server.model:
                supported.add(self.server.model)
            if model_name == "pixelart-sdxl" and not self.server.sdxl:
                raise WorkerError("model_unavailable",
                                  "The requested pixel-art model is unavailable.",
                                  status=400, stage="request",
                                  detail="pixelart-sdxl requires a configured SDXL backend")
            if model_name not in supported:
                raise WorkerError("model_unavailable",
                                  "The requested pixel-art model is unavailable.",
                                  status=400, stage="request", detail=model_name)
        try:
            payload = image_request(operation, raw)
        except ValueError as error:
            raise WorkerError("invalid_request", str(error), status=400,
                              stage="request") from error
        if max(payload["width"], payload["height"]) > self.server.max_edge:
            raise WorkerError("render_too_large",
                              "The requested render size exceeds the configured worker limit.",
                              status=400, stage="request")
        reference = None
        reference_alpha = None
        if operation == "edit":
            try:
                ref_bytes = reference_bytes(payload["image"])
                with Image.open(BytesIO(ref_bytes), formats=("JPEG", "PNG")) as picture:
                    if max(picture.size) > self.server.max_reference_edge:
                        raise ValueError("Resize the reference to at most %d pixels per side."
                                         % self.server.max_reference_edge)
                    rgba = picture.convert("RGBA")
                    alpha = rgba.getchannel("A")
                    low, high = alpha.getextrema()
                    if low < 255 and high > 0:
                        reference_alpha = alpha
                    reference = (ref_bytes, rgba.convert("RGB"))
            except (UnidentifiedImageError, Image.DecompressionBombError) as error:
                raise WorkerError("invalid_reference",
                                  "Use one JPEG or PNG reference image.",
                                  status=400, stage="reference") from error
            except ValueError as error:
                raise WorkerError("invalid_reference", str(error), status=400,
                                  stage="reference") from error
        mask_image = None
        if mask_b64 is not None:
            try:
                mask_bytes = reference_bytes(mask_b64)
                with Image.open(BytesIO(mask_bytes), formats=("PNG", "JPEG")) as mask_pic:
                    limit = max(self.server.max_reference_edge, self.server.max_target_edge)
                    if max(mask_pic.size) > limit:
                        raise ValueError("Cutout mask exceeds %d pixels per side." % limit)
                    mask_image = mask_pic.convert("L")
            except (UnidentifiedImageError, Image.DecompressionBombError) as error:
                raise WorkerError("invalid_mask",
                                  "Use one JPEG or PNG mask image.",
                                  status=400, stage="mask") from error
            except ValueError as error:
                raise WorkerError("invalid_mask", str(error), status=400,
                                  stage="mask") from error
        if mask_image is None and reference_alpha is not None:
            mask_image = reference_alpha
        if print_preset:
            if reference is None:
                raise WorkerError("invalid_reference",
                                  "pxltshirt-print requires a reference image.",
                                  status=400, stage="reference")
            planned = auto_native_grid(reference[1].size, target,
                                       minimum=PRINT_MIN_NATIVE_SIZE,
                                       maximum=MAX_NATIVE_SIZE)
            if planned is None:
                raise WorkerError(
                    "print_grid_unavailable",
                    "The target must match the reference aspect and allow an exact "
                    "integer pixel grid between %d and %d."
                    % (PRINT_MIN_NATIVE_SIZE, MAX_NATIVE_SIZE),
                    status=400, stage="request",
                    detail="source=%dx%d target=%dx%d"
                    % (*reference[1].size, *target))
            native_size, _scale = planned
        return {
            "payload": payload, "palette": palette, "target": target,
            "native_size": native_size, "native_explicit": native_explicit,
            "outline": outline, "pixel_perfect": pixel_perfect, "cutout": cutout,
            "reference": reference, "mask_image": mask_image,
            "quantizer": quantizer, "dither": dither,
            "palette_foreground": palette_foreground,
            "require_cutout": require_cutout, "preset": preset, "dpi": dpi,
            "binary_alpha": binary_alpha,
            "include_legacy_cutout_alias": include_legacy,
        }

    def do_POST(self):
        if self.path == "/v1/images/sprite-sheet":
            return self.do_sprite_sheet()
        operation = {
            "/v1/images/generations": "generate",
            "/v1/images/edits": "edit",
        }.get(self.path)
        if operation is None:
            return self.reply(404, {"error": {"type": "not_found", "code": "unknown_endpoint",
                                               "message": "Unknown endpoint."}})
        try:
            size = int(self.headers.get("Content-Length", "0"))
            if not 0 < size <= self.server.max_request_bytes:
                raise WorkerError("request_too_large", "The image request is empty or too large.",
                                  status=413, stage="request")
            self.connection.settimeout(30)
            if size > self.server.max_request_bytes:
                raise WorkerError("request_too_large", "The image request is too large.",
                                  status=413, stage="request")
            try:
                raw = json.loads(self.rfile.read(size))
            except (ValueError, UnicodeDecodeError) as error:
                raise WorkerError("invalid_json", "The image request is not valid JSON.",
                                  status=400, stage="request") from error
            options = self._parse_request(operation, raw)
            outcome = self.render(operation, **options)
        except WorkerError as error:
            print("Pixelart worker: %s stage=%s %s" % (error.code, error.stage, error.detail),
                  file=sys.stderr, flush=True)
            return self.reply_error(error)
        except (UnidentifiedImageError, Image.DecompressionBombError):
            return self.reply_error(WorkerError("invalid_reference",
                                                "Use one JPEG or PNG reference or mask image.",
                                                status=400, stage="reference"))
        except (ValueError, TypeError, KeyError, TimeoutError) as error:
            return self.reply_error(WorkerError("invalid_request", str(error), status=400,
                                                stage="request"))
        except Exception as error:  # noqa: BLE001 - worker boundary
            print("Pixelart worker: %s: %s" % (type(error).__name__, error),
                  file=sys.stderr, flush=True)
            return self.reply_error(WorkerError("render_failed", "Render failed.",
                                                stage="render", detail=type(error).__name__))
        self.reply(200, outcome)

    def _run_command(self, command, *, stage, cwd, timeout):
        try:
            subprocess.run(
                command, cwd=cwd, stdin=subprocess.DEVNULL,
                stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                check=True, timeout=timeout,
            )
        except subprocess.TimeoutExpired as error:
            raise WorkerError("timeout", "The %s backend timed out." % stage,
                              stage=stage, detail="%gs" % timeout) from error
        except subprocess.CalledProcessError as error:
            if error.returncode == -int(signal.SIGKILL):
                raise WorkerError("oom_killed",
                                  "The %s backend was killed (out of memory)." % stage,
                                  stage=stage, detail="signal=SIGKILL") from error
            raise WorkerError("process_failed", "The %s backend failed." % stage,
                              stage=stage, detail="exit=%s" % error.returncode) from error
        except OSError as error:
            raise WorkerError("backend_unavailable",
                              "The %s backend could not start." % stage,
                              stage=stage, detail=type(error).__name__) from error

    def _xpixel_command(self, ref_path, output, native_size, outline, cutout, seed, pixel_perfect):
        command = [
            self.server.xpixel, str(ref_path), "-o", str(output),
            "--size", str(native_size), "--outline", str(outline),
            "--transparent", "rgba" if cutout else "rgb",
            "--backend", "mlx", "--bits", str(self.server.xpixel_bits),
            "--seed", str(seed),
        ]
        if pixel_perfect:
            command.append("--pixel-perfect")
        if self.server.xpixel_lora_scale is not None:
            command.extend(("--lora-scale", str(self.server.xpixel_lora_scale)))
        if self.server.xpixel_lora:
            command.extend(("--lora", str(self.server.xpixel_lora)))
        if self.server.xpixel_local_files_only:
            command.append("--local-files-only")
        return command

    def render(
        self,
        operation,
        payload,
        palette,
        target,
        *,
        native_size=64,
        native_explicit=False,
        outline=2,
        pixel_perfect=False,
        cutout=False,
        reference=None,
        mask_image=None,
        quantizer="mediancut",
        dither="none",
        palette_foreground=True,
        require_cutout=False,
        preset=None,
        dpi=None,
        binary_alpha=True,
        include_legacy_cutout_alias=True,
    ):
        self.server.release_workers()
        seed = payload.get("seed", secrets.randbits(32))
        source = "placeholder"
        base = None
        source_size = None
        ref_bytes = reference[0] if reference is not None else None
        high_detail = native_size > XPIXEL_MAX_NATIVE
        xpixel_used = False
        grid_snapped = False
        base_snapped = False

        if operation == "edit" and self.server.xpixel and not high_detail:
            if ref_bytes is None:
                raise WorkerError("invalid_reference",
                                  "Pixel-art conversion requires one reference image.",
                                  status=400, stage="reference")
            with tempfile.TemporaryDirectory(prefix="fluxibri-xpixel-") as tmp:
                folder = Path(tmp)
                reference_path = folder / "reference.png"
                output = folder / "sprite.png"
                reference_path.write_bytes(ref_bytes)
                command = self._xpixel_command(
                    reference_path, output, native_size, outline, cutout, seed, pixel_perfect)
                self._run_command(command, stage="xpixel", cwd=folder,
                                  timeout=max(30, IMAGE_TIMEOUT - 15))
                try:
                    with Image.open(output) as picture:
                        base = picture.convert("RGBA" if cutout else "RGB")
                except (OSError, UnidentifiedImageError) as error:
                    raise WorkerError("invalid_output",
                                      "The xpixel backend did not write a valid image.",
                                      stage="xpixel") from error
            source_size = base.size
            source = "xpixel"
            xpixel_used = True
        elif self.server.renderer:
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
                self._run_command(command, stage="renderer", cwd=folder,
                                  timeout=max(30, IMAGE_TIMEOUT - 15))
                try:
                    with Image.open(output) as picture:
                        base = picture.convert("RGB")
                except (OSError, UnidentifiedImageError) as error:
                    raise WorkerError("invalid_output",
                                      "The renderer did not write a valid image.",
                                      stage="renderer") from error
            source_size = base.size
            source = "renderer"
            if high_detail or native_explicit:
                base = snap_to_grid(base, native_size)
                base_snapped = True
                grid_snapped = high_detail
                if grid_snapped:
                    source = "grid_snap"
        elif reference is not None:
            source_size = reference[1].size
            if high_detail or native_explicit:
                base = snap_to_grid(reference[1], native_size)
                base_snapped = True
                grid_snapped = high_detail
                source = "grid_snap" if grid_snapped else "reference"
            else:
                base = reference[1].resize((payload["width"], payload["height"]),
                                           Image.Resampling.BILINEAR)
                source = "reference"
        else:
            base = self.placeholder(payload["width"], payload["height"])
            source_size = base.size
            if high_detail or native_explicit:
                base = snap_to_grid(base, native_size)
                base_snapped = True
                grid_snapped = high_detail
                if grid_snapped:
                    source = "grid_snap"

        effective_grid = tuple(base.size)
        source_limited = bool(grid_snapped and source_size
                              and max(source_size) < native_size)
        source_mode = base.mode
        segmenter_fn = self.server.segmenter_fn
        if segmenter_fn is None and self.server.segmenter:
            segmenter_fn = _command_segmenter(
                self.server.segmenter, binary=binary_alpha,
                threshold=self.server.segmenter_threshold)
        want_cutout = bool(cutout) or mask_image is not None
        native_rgba = base.mode == "RGBA" and bool(cutout)
        if mask_image is not None and not native_rgba and mask_image.size != base.size:
            if base_snapped:
                mask_image = snap_to_grid(mask_image, native_size)
            else:
                mask_image = mask_image.resize(base.size, Image.Resampling.NEAREST)
            if mask_image.size != base.size:
                mask_image = mask_image.resize(base.size, Image.Resampling.NEAREST)
        if (want_cutout and require_cutout and mask_image is None
                and segmenter_fn is None and not native_rgba):
            raise WorkerError("cutout_unavailable",
                              "A cutout was requested but no mask or segmenter is available.",
                              status=400, stage="cutout")
        native_alpha = base.getchannel("A") if native_rgba else None
        alpha_extrema = native_alpha.getextrema() if native_alpha is not None else None
        palette_mask = None
        if (native_rgba and mask_image is None and segmenter_fn is None
                and self.server.gradient_fallback
                and alpha_extrema in ((0, 0), (255, 255))):
            try:
                mask_image = gradient_mask(base)
            except ValueError as error:
                raise WorkerError("gradient_fallback_ambiguous",
                                  "Gradient fallback could not separate a reliable foreground.",
                                  stage="cutout", detail=str(error)) from error
        refine_cutout = mask_image is not None or segmenter_fn is not None
        if native_rgba and refine_cutout:
            if mask_image is not None:
                refinement = mask_image.convert("L")
            else:
                try:
                    refinement = segmenter_fn(base)
                except WorkerError:
                    raise
                except Exception as error:  # noqa: BLE001 - custom segmenter boundary
                    raise WorkerError("segmenter_failed",
                                      "The segmentation backend failed.",
                                      stage="segmenter", detail=type(error).__name__) from error
                refinement = refinement.convert("L")
            if binary_alpha:
                refinement = _threshold_mask(refinement, self.server.segmenter_threshold)
            if refinement.size != base.size:
                refinement = refinement.resize(base.size, Image.Resampling.NEAREST)
            palette_mask = refinement
            if alpha_extrema == (0, 0):
                alpha = refinement
                base = base.copy()
                base.putalpha(alpha)
            else:
                alpha = ImageChops.multiply(native_alpha, refinement)
            if binary_alpha:
                alpha = _threshold_mask(alpha, self.server.segmenter_threshold)
            alpha_sprite = Image.new("RGBA", base.size)
            alpha_sprite.putalpha(alpha)
            if target[0] % base.width == 0 and target[1] % base.height == 0:
                alpha_canvas = nearest_upscale(alpha_sprite, *target)
            else:
                alpha_canvas = nearest_upscale_to_canvas(alpha_sprite, *target)
            mask_image = alpha_canvas.getchannel("A")
        else:
            if mask_image is not None and binary_alpha:
                mask_image = _threshold_mask(mask_image, self.server.segmenter_threshold)
            if palette_mask is None and want_cutout and mask_image is not None:
                palette_mask = mask_image
            if (palette_mask is None and want_cutout and palette_foreground
                    and segmenter_fn is not None):
                try:
                    palette_mask = segmenter_fn(base)
                except WorkerError:
                    raise
                except Exception as error:  # noqa: BLE001
                    raise WorkerError("segmenter_failed",
                                      "The segmentation backend failed.",
                                      stage="segmenter", detail=type(error).__name__) from error
                palette_mask = palette_mask.convert("L")
                if palette_mask.size != base.size:
                    palette_mask = palette_mask.resize(base.size, Image.Resampling.NEAREST)
                if binary_alpha:
                    palette_mask = _threshold_mask(palette_mask,
                                                   self.server.segmenter_threshold)
        if binary_alpha and mask_image is not None and native_rgba:
            mask_image = _threshold_mask(mask_image, self.server.segmenter_threshold)
        def safe_segmenter(image):
            try:
                mask = segmenter_fn(image)
            except WorkerError:
                raise
            except Exception as error:  # noqa: BLE001 - custom segmenter boundary
                raise WorkerError("segmenter_failed",
                                  "The segmentation backend failed.",
                                  stage="segmenter", detail=type(error).__name__) from error
            mask = mask.convert("L")
            if binary_alpha:
                mask = _threshold_mask(mask, self.server.segmenter_threshold)
            return mask
        pipe = build_pixelart_pipeline(
            include_cutout=want_cutout and (not native_rgba or refine_cutout),
            segmenter=safe_segmenter if segmenter_fn is not None else None,
        )
        result = pipe.run({
            "image": base,
            "palette": palette,
            "target": target,
            "cutout": want_cutout and (not native_rgba or refine_cutout),
            "mask": mask_image,
            "palette_mask": palette_mask,
            "palette_foreground": palette_foreground,
            "quantizer": quantizer,
            "dither": dither,
            "cutout_mode": "layer",
        })

        primary_image = result["image"]
        cutout_image = result.get("cutout_image")
        steps = list(result["steps"])
        crop_bbox = None
        if native_rgba:
            if cutout_image is None:
                cutout_image = primary_image
            opaque = Image.new("RGB", primary_image.size, (255, 255, 255))
            opaque.paste(primary_image.convert("RGB"), (0, 0), primary_image.getchannel("A"))
            primary_image = opaque
            bounds = cutout_image.getchannel("A").getbbox()
            if bounds is None:
                raise WorkerError("empty_alpha_mask",
                                  "The pixel-art cutout produced an empty alpha mask.",
                                  stage="cutout")
            crop_bbox = list(bounds)
            if binary_alpha:
                alpha = _threshold_mask(cutout_image.getchannel("A"),
                                        self.server.segmenter_threshold)
                cutout_image = cutout_image.copy()
                cutout_image.putalpha(alpha)
            cutout_image = cutout_image.crop(bounds)
            steps.append("cutout_trim")
        elif cutout_image is not None:
            bounds = cutout_image.getchannel("A").getbbox()
            if bounds is None:
                raise WorkerError("empty_alpha_mask",
                                  "The pixel-art cutout produced an empty alpha mask.",
                                  stage="cutout")
            crop_bbox = list(bounds)
            if binary_alpha:
                alpha = _threshold_mask(cutout_image.getchannel("A"),
                                        self.server.segmenter_threshold)
                cutout_image = cutout_image.copy()
                cutout_image.putalpha(alpha)

        canvas_size = [primary_image.width, primary_image.height]
        if crop_bbox is None and cutout_image is not None:
            bounds = cutout_image.getchannel("A").getbbox()
            crop_bbox = list(bounds) if bounds else [0, 0, *canvas_size]
        grid_w, grid_h = effective_grid
        scale = max(1, min(target[0] // grid_w, target[1] // grid_h)) if grid_w and grid_h else 1
        scaled_size = [grid_w * scale, grid_h * scale]
        padding = [(target[0] - scaled_size[0]) // 2,
                   (target[1] - scaled_size[1]) // 2,
                   target[0] - scaled_size[0] - (target[0] - scaled_size[0]) // 2,
                   target[1] - scaled_size[1] - (target[1] - scaled_size[1]) // 2]

        save_options = {"format": "PNG"}
        if dpi is not None:
            save_options["dpi"] = (dpi, dpi)
        primary_buf = BytesIO()
        primary_image.save(primary_buf, **save_options)
        primary_raw = primary_buf.getvalue()

        cutout_raw = None
        if cutout_image is not None:
            cutout_buf = BytesIO()
            cutout_image.convert("RGBA").save(cutout_buf, **save_options)
            cutout_raw = cutout_buf.getvalue()

        primary_b64 = base64.b64encode(primary_raw).decode("ascii")
        item = {"b64_json": primary_b64}
        if cutout_raw is not None:
            cutout_b64 = base64.b64encode(cutout_raw).decode("ascii")
            item["layers"] = {
                "cutout": {
                    "b64_json": cutout_b64,
                    "format": "png",
                    "channels": 4,
                },
            }
            if include_legacy_cutout_alias:
                item["cutout_b64_json"] = cutout_b64
        estimated_reply = (len(primary_b64)
                           + (len(cutout_b64) * (2 if include_legacy_cutout_alias else 1)
                              if cutout_raw is not None else 0) + 8192)
        if estimated_reply > MAX_IMAGE_REPLY:
            raise WorkerError("reply_too_large",
                              "The output exceeds the image transport limit.",
                              stage="encode",
                              detail="limit=%d" % MAX_IMAGE_REPLY)
        effective_native = max(effective_grid)
        warnings = []
        if cutout and cutout_image is None:
            warnings.append({
                "code": "cutout_unavailable",
                "message": "No mask or segmenter was available; the cutout layer was omitted.",
            })
        if source_limited:
            warnings.append({
                "code": "source_limited",
                "message": "The requested grid is larger than the source; nearest scaling adds no detail.",
            })
        if any(padding):
            warnings.append({
                "code": "canvas_padding",
                "message": "The target is not an exact integer multiple of the native grid.",
            })
        render_settings = {
            "native_size": native_size,
            "requested_native_size": native_size,
            "effective_native_size": effective_native,
            "native_grid": list(effective_grid),
            "grid_snapped": grid_snapped,
            "source_grid": list(source_size) if source_size else None,
            "source_limited": source_limited,
            "xpixel_used": xpixel_used,
            "outline": outline,
            "palette": palette,
            "pixel_perfect": pixel_perfect,
            "target": list(target),
            "scale_factor": scale,
            "scaled_size": scaled_size,
            "padding": padding,
            "quantizer": quantizer,
            "dither": dither,
            "palette_foreground": palette_foreground,
            "binary_alpha": binary_alpha,
            "include_legacy_cutout_alias": include_legacy_cutout_alias,
            "canvas_size": canvas_size,
            "preset": preset,
            "dpi": dpi,
        }
        if crop_bbox is not None:
            render_settings["crop_bbox"] = crop_bbox
        response = {
            "model": MODEL,
            "seed": seed,
            "source": source,
            "effective_native_size": effective_native,
            "native_grid": list(effective_grid),
            "pipeline": result["pipeline"],
            "steps": steps,
            "render_settings": render_settings,
            "data": [item],
        }
        if preset:
            response["preset"] = preset
        if warnings:
            response["warnings"] = warnings
        if crop_bbox is not None:
            response["crop_bbox"] = crop_bbox
            response["canvas_size"] = canvas_size
        return response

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
        segmenter_threshold=128,
        gradient_fallback=False,
        xpixel=None,
        model="",
        max_edge=4096,
        max_target_edge=DEFAULT_MAX_TARGET_EDGE,
        max_reference_edge=DEFAULT_MAX_REFERENCE_EDGE,
        max_request_bytes=DEFAULT_MAX_REQUEST_BYTES,
        xpixel_bits=4,
        xpixel_lora_scale=None,
        xpixel_lora=None,
        xpixel_local_files_only=True,
        binary_alpha_default=True,
        release_urls=(),
        sdxl=False,
        quiet=False,
    ):
        super().__init__(address, Handler)
        self.renderer = list(renderer)
        self.segmenter = list(segmenter)
        self.segmenter_fn = segmenter_fn
        self.segmenter_threshold = int(segmenter_threshold)
        self.gradient_fallback = gradient_fallback
        self.xpixel = str(Path(xpixel).resolve()) if xpixel else None
        self.model = model
        self.max_edge = max_edge
        self.max_target_edge = max_target_edge
        self.max_reference_edge = max_reference_edge
        self.max_request_bytes = max_request_bytes
        self.xpixel_bits = xpixel_bits
        self.xpixel_lora_scale = xpixel_lora_scale
        self.xpixel_lora = xpixel_lora
        self.xpixel_local_files_only = xpixel_local_files_only
        self.binary_alpha_default = binary_alpha_default
        self.release_urls = tuple(release_urls)
        self.sdxl = sdxl
        self.quiet = quiet

    def release_workers(self):
        if not self.release_urls:
            return
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        for url in self.release_urls:
            started = time.monotonic()
            try:
                request = urllib.request.Request(url, data=b"", method="POST")
                with opener.open(request, timeout=2.0) as response:
                    print("Pixelart worker: release %s -> %s (%.0f ms)"
                          % (url, response.status, (time.monotonic() - started) * 1000),
                          file=sys.stderr, flush=True)
            except (OSError, urllib.error.HTTPError, ValueError) as error:
                code = getattr(error, "code", "")
                print("Pixelart worker: release %s ignored (%s %s)"
                      % (url, type(error).__name__, code),
                      file=sys.stderr, flush=True)


def main(argv=None):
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
    parser.add_argument("--segmenter-threshold", type=int, default=128)
    parser.add_argument("--gradient-fallback", action="store_true",
                        help="estimate a light gradient mask if XPixel alpha is fully opaque or empty")
    parser.add_argument("--max-edge", type=int, default=4096)
    parser.add_argument("--max-target-edge", type=int, default=DEFAULT_MAX_TARGET_EDGE)
    parser.add_argument("--max-reference-edge", type=int, default=DEFAULT_MAX_REFERENCE_EDGE)
    parser.add_argument("--max-request-bytes", type=int, default=DEFAULT_MAX_REQUEST_BYTES)
    parser.add_argument("--xpixel-bits", type=int, choices=(4, 8), default=4)
    parser.add_argument("--xpixel-lora-scale", type=float, default=None)
    parser.add_argument("--xpixel-lora", default=None)
    parser.add_argument("--xpixel-local-files-only", action=argparse.BooleanOptionalAction,
                        default=True)
    parser.add_argument("--release-url", action="append", default=[],
                        metavar="URL", help="POST /_fluxibri/unload to this local on-demand proxy before rendering")
    parser.add_argument("--no-binary-alpha", action="store_true",
                        help="keep soft mask alpha values by default")
    parser.add_argument(
        "--xpixel",
        default=None,
        help="XPixel CLI used for semantic image-to-pixel conversion (auto-detected in .venv/bin/xpixel)",
    )
    args = parser.parse_args(argv)
    if args.renderer and not shutil.which(args.renderer[0]):
        parser.error("--renderer command not found")
    if args.segmenter and not shutil.which(args.segmenter[0]):
        parser.error("--segmenter command not found")
    if args.xpixel_lora and not Path(args.xpixel_lora).is_file():
        parser.error("--xpixel-lora must point to a local LoRA file")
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
        segmenter_threshold=args.segmenter_threshold,
        gradient_fallback=args.gradient_fallback,
        xpixel=xpixel_path,
        model=args.model,
        max_edge=args.max_edge,
        max_target_edge=args.max_target_edge,
        max_reference_edge=args.max_reference_edge,
        max_request_bytes=args.max_request_bytes,
        xpixel_bits=args.xpixel_bits,
        xpixel_lora_scale=args.xpixel_lora_scale,
        xpixel_lora=args.xpixel_lora,
        xpixel_local_files_only=args.xpixel_local_files_only,
        binary_alpha_default=not args.no_binary_alpha,
        release_urls=args.release_url,
    ) as server:
        server.serve_forever()


if __name__ == "__main__":
    main()
