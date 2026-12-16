"""Launch the shared Mac media client from the terminal."""

import argparse
import json
import os
from pathlib import Path
import subprocess
import sys

from .config import default_socket
from .native import app_bundles
from .ui_strings import t


def is_shortcut(message):
    return message.strip().lower() in ("/cheese", "📸")


def _client_binary(*, camera=False):
    for bundle in app_bundles():
        contents = bundle / "Contents"
        binary = contents / "MacOS" / "Fluxibri"
        try:
            config = json.loads((contents / "Resources" / "config.json").read_text(encoding="utf-8"))
        except (OSError, ValueError):
            continue
        if (isinstance(config, dict) and config.get("photoTerminal") is True
                and (not camera or config.get("photoCameraHandoff") is True)
                and os.access(binary, os.X_OK)):
            return binary
    return None


def main(argv=None, *, socket_path=None):
    parser = argparse.ArgumentParser(prog="fluxibri photo", description=t("photo.help"))
    source = parser.add_mutually_exclusive_group()
    source.add_argument("--capture", metavar="PNG", help=t("photo.capture"))
    source.add_argument("--preview", metavar="FILE", help=t("photo.preview"))
    source.add_argument("--input", metavar="FILE", help=t("photo.input"))
    parser.add_argument("--style", help=t("photo.style"))
    parser.add_argument("--shirt", action="store_true", help=t("photo.shirt"))
    parser.add_argument("--output", metavar="PNG", help=t("photo.output"))
    parser.add_argument("--cutout", metavar="PNG", help=t("photo.cutout"))
    parser.add_argument("--subject", metavar="NUMBER", type=int, help=t("photo.subject"))
    parser.add_argument("--style-subject", action="store_true", help=t("photo.style_subject"))
    args = parser.parse_args(argv)
    if args.subject is not None and not 1 <= args.subject <= sys.maxsize:
        parser.error(t("photo.bad_subject"))
    if args.style is not None and (not args.style.strip() or len(args.style) > 1400):
        parser.error(t("photo.bad_style"))
    if args.shirt and args.style is not None and len(args.style) > 600:
        parser.error(t("photo.bad_print_style"))
    if args.shirt and (args.output is None or args.style_subject):
        parser.error(t("photo.shirt_output"))
    if not args.shirt and ((args.style is None) != (args.output is None)
                           or (args.style_subject and args.style is None)):
        parser.error(t("photo.style_output"))
    if (args.capture or args.preview) and (args.style or args.shirt or args.cutout or args.subject is not None):
        parser.error(t("photo.source_only"))
    for key in ("capture", "output", "cutout"):
        value = getattr(args, key)
        if value and Path(value).suffix.lower() != ".png":
            parser.error(t("photo.png_required"))
    if sys.platform != "darwin":
        print(t("photo.platform"), file=sys.stderr)
        return 1
    camera = not (args.preview or args.input)
    binary = _client_binary(camera=camera)
    if binary is None:
        print(t("photo.camera_client" if camera else "photo.unavailable"), file=sys.stderr)
        return 1
    request = vars(args)
    request["interactive"] = not any(request.values())
    request["socket"] = str(socket_path or default_socket())
    for key in ("input", "preview", "capture", "cutout", "output"):
        if request[key]:
            request[key] = str(Path(request[key]).expanduser().absolute())
    try:
        return subprocess.call([str(binary), "--photo-terminal", json.dumps(request)])
    except KeyboardInterrupt:
        return 130
    except OSError as error:
        print(t("photo.launch_failed", error=error), file=sys.stderr)
        return 1
