"""Loopback FLUX.2 render worker. Each admitted render releases MLX on exit."""

from __future__ import annotations

import argparse
import base64
import json
import os
from pathlib import Path
import secrets
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request
from http.server import BaseHTTPRequestHandler, HTTPServer
from io import BytesIO

from PIL import Image, UnidentifiedImageError

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))
from fluxibri.image_runtime import (IMAGE_TIMEOUT, MAX_IMAGE_REPLY, image_request,  # noqa: E402
                                    reference_bytes)
from fluxibri.matting import (BACKGROUND_PRESETS, apply_background_key,  # noqa: E402
                              format_hex_rgb, key_foreground,
                              measure_perimeter_uniformity, parse_background_spec,
                              vision_matting_available)
from fluxibri.print_profile import (PRINT_DEFAULT_BACKGROUND,  # noqa: E402
                                    PRINT_DEFAULT_DEHALO, PRINT_PROFILE,
                                    prepare_stage1_prompt, print_profile_defaults,
                                    validate_print_profile)

COMMANDS = {"generate": "mflux-generate-flux2", "edit": "mflux-generate-flux2-edit"}
MODEL = "flux2-klein-4b"
DEFAULT_MAX_REQUEST_BYTES = 32 * 1024 * 1024
LOOPBACK_HOSTS = {"127.0.0.1", "localhost", "::1"}


def _is_flux2_family(model_name: str) -> bool:
    """Return True for FLUX.2/FLUX.3 checkpoints whose MFLUX CLI has no negative branch."""
    name = (model_name or "").strip().lower()
    return name.startswith(("flux2-", "flux3-"))


def _is_distilled_flux2(model_name: str) -> bool:
    """Return True for distilled FLUX.2 checkpoints whose MFLUX CLI locks guidance to 1.0."""
    name = (model_name or "").strip().lower()
    return _is_flux2_family(name) and "base" not in name


def _sanitize_log_detail(text: str, limit: int = 280) -> str:
    compact = " ".join((text or "").split())
    return compact[:limit]


def _extract_subprocess_detail(
    returncode: int,
    stderr_bytes: bytes | None,
    stdout_bytes: bytes | None = None,
) -> str:
    lines: list[str] = []
    for raw in (stderr_bytes, stdout_bytes):
        if not raw:
            continue
        for line in raw.decode("utf-8", errors="replace").splitlines():
            stripped = line.strip()
            if stripped:
                lines.append(stripped)
    if not lines:
        return "mflux exited with %d" % returncode
    tail = " | ".join(lines[-3:])
    return _sanitize_log_detail("mflux exited with %d: %s" % (returncode, tail), 300)


def _release_idle_siblings(urls):
    """Ask idle loopback on-demand siblings to unload before allocating MLX VRAM."""
    for url in urls or ():
        parsed = urllib.parse.urlsplit(url)
        if parsed.scheme != "http" or (parsed.hostname or "").lower() not in LOOPBACK_HOSTS:
            continue
        req = urllib.request.Request(url, data=b"", method="POST")
        try:
            with urllib.request.urlopen(req, timeout=5.0) as resp:
                resp.read(256)
                print("Image worker: released sibling port=%s status=%s"
                      % (parsed.port or "-", resp.status), file=sys.stderr, flush=True)
        except urllib.error.HTTPError as err:
            if err.code != 409:
                print("Image worker: sibling release port=%s status=%s"
                      % (parsed.port or "-", err.code), file=sys.stderr, flush=True)
        except OSError:
            pass


class Handler(BaseHTTPRequestHandler):
    def log_message(self, format, *args):  # noqa: A002 - stdlib signature
        if getattr(self.server, "quiet", False):
            return
        super().log_message(format, *args)

    def _log_event(self, message: str) -> None:
        if getattr(self.server, "quiet", False):
            return
        print(message, file=sys.stderr, flush=True)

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

    def _capabilities(self):
        vision_fn = getattr(self.server, "vision_fn", None)
        has_vision = callable(vision_fn) or vision_matting_available()
        model_name = getattr(self.server, "model_name", MODEL)
        return {
            "operations": ["generate", "edit"],
            "supports_negative_prompt": not _is_flux2_family(model_name),
            "accepts_negative_prompt": True,
            "supports_guidance": not _is_distilled_flux2(model_name),
            "accepts_guidance": True,
            "supports_steps_override": True,
            "steps_range": [1, 50],
            "guidance_range": [0.0, 30.0],
            "supports_background_control": True,
            "supports_isolate_reference": True,
            "supports_dehalo": True,
            "supports_soft_matte": True,
            "presets": [PRINT_PROFILE],
            "supports_print_preset": True,
            "print_profile_defaults": print_profile_defaults(),
            "background_presets": ["transparent", *sorted(BACKGROUND_PRESETS)],
            "vision_matting": has_vision,
        }

    def do_GET(self):
        caps = self._capabilities()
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
                "capabilities": caps,
            })
        if self.path == "/v1/models":
            return self.reply(200, {"data": [{
                "id": self.server.model_name,
                "capability": "image",
                "capabilities": caps,
            }]})
        self.reply(404, {"error": {"code": "unknown_endpoint",
                                   "message": "Unknown image endpoint."}})

    def do_POST(self):
        operation = {"/v1/images/generations": "generate", "/v1/images/edits": "edit"}.get(self.path)
        if operation is None:
            return self.reply(404, {"error": {"code": "unknown_endpoint",
                                              "message": "Unknown image endpoint."}})
        started = time.monotonic()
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
            rendered, seed, render_settings, layers, warnings = self.render(operation, payload, reference)
        except subprocess.TimeoutExpired as error:
            elapsed_ms = int((time.monotonic() - started) * 1000)
            self._log_event(
                f"Image worker: render_error op={operation} code=timeout ms={elapsed_ms} "
                f"err={type(error).__name__}"
            )
            return self.error(502, "timeout", "The image render exceeded the worker timeout.")
        except OSError as error:
            elapsed_ms = int((time.monotonic() - started) * 1000)
            detail = _sanitize_log_detail(str(error))
            self._log_event(
                f"Image worker: render_error op={operation} code=backend_unavailable "
                f"ms={elapsed_ms} err={type(error).__name__}: {detail}"
            )
            return self.error(502, "backend_unavailable",
                              "The image renderer could not start.",
                              detail=detail)
        except (RuntimeError, subprocess.SubprocessError) as error:
            elapsed_ms = int((time.monotonic() - started) * 1000)
            detail = _sanitize_log_detail(str(error), 300)
            self._log_event(
                f"Image worker: render_error op={operation} code=render_failed "
                f"ms={elapsed_ms} err={type(error).__name__}: {detail}"
            )
            return self.error(502, "render_failed",
                              "The image render could not finish within the worker limits.",
                              detail=detail)
        entry = {"b64_json": rendered}
        if layers:
            entry["layers"] = layers
        response = {
            "model": self.server.model_name,
            "seed": seed,
            "render_settings": render_settings,
            "data": [entry],
        }
        if warnings:
            response["warnings"] = warnings
        self.reply(200, response)

    def _prepare_reference(
        self,
        reference: bytes,
        payload: dict,
    ) -> tuple[bytes, bool, str | None, str | None]:
        bg_spec = payload.get("background")
        isolate_opt = payload.get("isolate_reference")
        should_isolate = bool(isolate_opt) if isolate_opt is not None else (bg_spec is not None)
        if not should_isolate:
            return reference, False, None, None

        parsed_bg = parse_background_spec(bg_spec) if bg_spec else None
        if parsed_bg is not None and parsed_bg[0] == "rgb" and parsed_bg[1] is not None:
            studio_hex = format_hex_rgb(parsed_bg[1])
        else:
            studio_hex = format_hex_rgb(BACKGROUND_PRESETS["neutral"])

        vision_fn = getattr(self.server, "vision_fn", None)
        strategy = str(payload.get("cutout_strategy") or "auto").strip().lower()
        with Image.open(BytesIO(reference), formats=("JPEG", "PNG")) as ref_img:
            rgba = ref_img.convert("RGBA")
        try:
            isolated, source = apply_background_key(
                rgba,
                studio_hex,
                strategy=strategy,
                vision_fn=vision_fn,
            )
        except RuntimeError as error:
            reason = _sanitize_log_detail(str(error), 200) or "no_foreground_subject"
            self._log_event(
                f"Image worker: reference_isolation_fallback strategy={strategy} reason={reason}"
            )
            return reference, False, None, reason
        buf = BytesIO()
        isolated.convert("RGB").save(buf, format="PNG")
        return buf.getvalue(), True, source, None

    def render(self, operation, payload, reference):
        payload = dict(payload)
        preset = validate_print_profile(payload.get("preset"))
        warnings: list[dict[str, str]] = []
        prompt_direction_added = False
        prompt_warning_codes: list[str] = []
        prompt_text = payload["prompt"]
        if preset == PRINT_PROFILE:
            prompt_text, prompt_direction_added, prompt_warnings = prepare_stage1_prompt(
                prompt_text, profile=preset,
            )
            warnings.extend(prompt_warnings)
            prompt_warning_codes = [item["code"] for item in prompt_warnings]
            if payload.get("background") is None:
                payload["background"] = PRINT_DEFAULT_BACKGROUND
            if "dehalo" not in payload:
                payload["dehalo"] = PRINT_DEFAULT_DEHALO

        steps = payload.get("steps")
        effective_steps = self.server.steps if steps is None else int(steps)
        guidance_val = payload.get("guidance")
        requested_guidance = self.server.guidance if guidance_val is None else float(guidance_val)
        negative_prompt = (payload.get("negative_prompt") or "").strip()
        bg_spec = payload.get("background")
        dehalo = bool(payload.get("dehalo", False))
        dehalo_width = int(payload.get("dehalo_width", 2))
        include_soft_matte = bool(payload.get("include_soft_matte", False))
        strategy = str(payload.get("cutout_strategy") or "auto").strip().lower()

        supports_neg = not _is_flux2_family(self.server.model_name)
        supports_guidance = not _is_distilled_flux2(self.server.model_name)
        guidance_ignored = False
        effective_guidance = requested_guidance
        if requested_guidance is not None and not supports_guidance and float(requested_guidance) != 1.0:
            effective_guidance = 1.0
            guidance_ignored = True
        if preset and negative_prompt and not supports_neg:
            warnings.append({
                "code": "print_negative_prompt_ignored",
                "message": "FLUX.2 has no negative-prompt branch; the print profile "
                           "uses positive-only art direction instead.",
            })

        ref_isolated = False
        ref_isolation_source = None
        ref_isolation_fallback = None
        if reference is not None:
            (
                reference,
                ref_isolated,
                ref_isolation_source,
                ref_isolation_fallback,
            ) = self._prepare_reference(reference, payload)

        _release_idle_siblings(getattr(self.server, "release_urls", ()))

        with tempfile.TemporaryDirectory(prefix="fluxibri-render-") as temporary:
            folder = Path(temporary)
            output = folder / "output.png"
            prompt = folder / "prompt.txt"
            prompt.write_text(prompt_text, encoding="utf-8")
            seed = payload.get("seed", secrets.randbits(32))
            cmd_entry = COMMANDS[operation]
            executable = Path(cmd_entry) if os.path.isabs(cmd_entry) else (Path(sys.executable).parent / cmd_entry)
            command = [str(executable), "--model", str(self.server.model),
                       "--base-model", self.server.model_name,
                       "--steps", str(effective_steps), "--no-exif", "--seed", str(seed),
                       "--width", str(payload["width"]), "--height", str(payload["height"]),
                       "--output", str(output), "--prompt-file", str(prompt)]
            if requested_guidance is not None and supports_guidance:
                command.extend(("--guidance", str(effective_guidance)))
            elif requested_guidance is not None and not supports_guidance and float(requested_guidance) == 1.0:
                command.extend(("--guidance", "1.0"))
            negative_prompt_used = False
            negative_prompt_ignored = False
            if negative_prompt:
                if supports_neg:
                    command.extend(("--negative-prompt", negative_prompt))
                    negative_prompt_used = True
                else:
                    negative_prompt_ignored = True
            if self.server.low_ram:
                command.append("--low-ram")
            if reference is not None:
                path = folder / ("reference.png" if reference.startswith(b"\x89PNG\r\n\x1a\n") else "reference.jpg")
                path.write_bytes(reference)
                command.extend(("--image-paths", str(path)))
            proc = subprocess.run(
                command,
                cwd=folder,
                stdin=subprocess.DEVNULL,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                check=False,
                timeout=max(30, IMAGE_TIMEOUT - 15),
                env={**os.environ, "HF_HUB_OFFLINE": "1", "TRANSFORMERS_OFFLINE": "1"},
            )
            if proc.returncode != 0:
                raise RuntimeError(
                    _extract_subprocess_detail(proc.returncode, proc.stderr, proc.stdout)
                )
            if not output.is_file():
                detail = _extract_subprocess_detail(0, proc.stderr, proc.stdout)
                raise RuntimeError(f"mflux completed without writing output image ({detail})")

            with Image.open(output, formats=("PNG",)) as rendered_img:
                raw_rgb = rendered_img.convert("RGB")
            raw_corner_rgb, raw_uniformity = measure_perimeter_uniformity(raw_rgb)
            background_keyed = False
            background_source = None
            background_fallback = None
            final_bytes = output.read_bytes()
            layers = {}
            if bg_spec:
                vision_fn = getattr(self.server, "vision_fn", None)
                parsed_bg = parse_background_spec(bg_spec)
                want_layers = include_soft_matte or (
                    parsed_bg is not None and parsed_bg[0] == "transparent"
                )
                try:
                    keyed_img, background_source, key_mask = key_foreground(
                        raw_rgb,
                        bg_spec,
                        strategy=strategy,
                        dehalo=dehalo,
                        dehalo_width=dehalo_width,
                        binary_alpha=bool(payload.get("binary_alpha", False)),
                        vision_fn=vision_fn,
                    )
                    out_buf = BytesIO()
                    keyed_img.save(out_buf, format="PNG")
                    final_bytes = out_buf.getvalue()
                    background_keyed = True
                    if want_layers and key_mask is not None:
                        cutout_rgba = raw_rgb.copy().convert("RGBA")
                        cutout_rgba.putalpha(key_mask)
                        cutout_buf = BytesIO()
                        cutout_rgba.save(cutout_buf, format="PNG")
                        matte_buf = BytesIO()
                        key_mask.save(matte_buf, format="PNG")
                        cutout_b64 = base64.b64encode(cutout_buf.getvalue()).decode("ascii")
                        layers = {
                            "cutout": {
                                "b64_json": cutout_b64,
                                "format": "png",
                                "channels": 4,
                            },
                            "soft_matte": {
                                "b64_json": base64.b64encode(matte_buf.getvalue()).decode("ascii"),
                                "format": "png",
                                "channels": 1,
                            },
                        }
                        if parsed_bg is not None and parsed_bg[0] == "transparent":
                            layers["cutout"]["b64_json"] = None
                except RuntimeError as error:
                    background_fallback = _sanitize_log_detail(str(error), 200) or "no_foreground_subject"
                    self._log_event(
                        f"Image worker: background_key_fallback bg={bg_spec} "
                        f"strategy={strategy} reason={background_fallback}"
                    )
                    warnings.append({
                        "code": "background_key_fallback",
                        "message": "Background keying found no separable foreground; "
                                   "the raw render was returned. Retry with a clearer "
                                   "silhouette or request transparent output explicitly.",
                    })
                    if parsed_bg is not None and parsed_bg[0] == "transparent":
                        out_buf = BytesIO()
                        raw_rgb.convert("RGBA").save(out_buf, format="PNG")
                        final_bytes = out_buf.getvalue()

            if len(final_bytes) * 4 / 3 >= MAX_IMAGE_REPLY - 1024:
                raise RuntimeError("The output exceeds the image transport limit")
            render_settings = {
                "steps": effective_steps,
                "guidance": effective_guidance,
                "guidance_ignored": guidance_ignored,
                "negative_prompt_used": negative_prompt_used,
                "negative_prompt_ignored": negative_prompt_ignored,
                "reference_isolated": ref_isolated,
                "reference_isolation_source": ref_isolation_source,
                "raw_corner_rgb": list(raw_corner_rgb),
                "raw_perimeter_uniformity": round(raw_uniformity, 4),
                "background": bg_spec,
                "background_keyed": background_keyed,
                "background_source": background_source,
                "dehalo": dehalo,
                "include_soft_matte": include_soft_matte,
                "layers": sorted(layers),
                "preset": preset,
                "prompt_direction_added": prompt_direction_added,
                "prompt_warnings": prompt_warning_codes,
            }
            if ref_isolation_fallback is not None:
                render_settings["reference_isolation_fallback"] = ref_isolation_fallback
            if background_fallback is not None:
                render_settings["background_fallback"] = background_fallback
            if layers and layers.get("cutout", {}).get("b64_json") is None:
                layers["cutout"]["b64_json"] = base64.b64encode(final_bytes).decode("ascii")
            encoded = base64.b64encode(final_bytes).decode("ascii")
            estimated = len(encoded) + sum(
                len(layer["b64_json"]) for layer in layers.values()
            )
            if estimated + 8192 > MAX_IMAGE_REPLY:
                raise RuntimeError("The output exceeds the image transport limit")
            return encoded, seed, render_settings, layers, warnings


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--model", type=Path, required=True, help="directory of the local MFLUX Q4 pack")
    parser.add_argument("--model-name", default=MODEL, help="advertised model name")
    parser.add_argument("--port", type=int, required=True)
    parser.add_argument("--max-edge", type=int, default=4096, choices=range(256, 4097, 16))
    parser.add_argument("--max-reference-edge", type=int, default=4096)
    parser.add_argument("--max-request-bytes", type=int, default=DEFAULT_MAX_REQUEST_BYTES)
    parser.add_argument("--steps", type=int, default=4)
    parser.add_argument("--guidance", type=float, default=None)
    parser.add_argument("--low-ram", action=argparse.BooleanOptionalAction, default=True)
    parser.add_argument("--release-url", action="append", default=[],
                        help="loopback /_fluxibri/unload URL to notify before rendering")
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
        server.release_urls = tuple(args.release_url)
        server.serve_forever()


if __name__ == "__main__":
    main()
