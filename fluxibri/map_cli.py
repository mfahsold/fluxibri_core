"""Access the same local map scene from the terminal."""

import argparse
import json
import subprocess
import sys
from urllib.parse import urlencode

from .api import ApiError, ControlClient
from .config import default_socket
from .native import app_bundles
from .ui_strings import t


def shortcut(text):
    command, _, request = text.strip().partition(" ")
    if command.lower() != "/map":
        return None
    return [part.strip() for part in request.split(";") if part.strip()]


def show(places, *, client=None, as_json=False, open_native=False):
    if not places:
        print(t("map.help"))
        return 2
    if open_native:
        for bundle in app_bundles() if sys.platform == "darwin" else ():
            binary = bundle / "Contents" / "MacOS" / "Fluxibri"
            if binary.is_file():
                try:
                    return subprocess.call([str(binary), "--map", *places])
                except OSError:
                    break
        print(t("map.no_app"))
        return 1
    control = ControlClient(default_socket(), timeout=12) if client is None else client
    try:
        scene = control.call("map.scene", places=places)
    except (ApiError, OSError, ConnectionError) as error:
        print(t("map.error", error=error))
        return 1
    if as_json:
        print(json.dumps(scene, ensure_ascii=False))
    else:
        print(scene["label"])
        for pin in scene["pins"]:
            coordinates = urlencode({"mlat": pin["lat"], "mlon": pin["lon"]})
            print(f"{pin['title']} — https://www.openstreetmap.org/?{coordinates}"
                  f"#map=17/{pin['lat']}/{pin['lon']}")
        print(scene["attribution"])
    return 0


def main(argv=None):
    parser = argparse.ArgumentParser(prog="fluxibri map", description=t("map.command"))
    parser.add_argument("places", nargs="+", help=t("map.places"))
    output = parser.add_mutually_exclusive_group()
    output.add_argument("--json", action="store_true", help=t("map.json"))
    output.add_argument("--open", action="store_true", help=t("map.open"))
    args = parser.parse_args(argv)
    return show(args.places, as_json=args.json, open_native=args.open)
