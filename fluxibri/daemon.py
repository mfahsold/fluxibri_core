#!/usr/bin/env python3
"""Run the local Fluxibri application-session service."""

from __future__ import annotations

import argparse
import logging
import os
from pathlib import Path
import signal
import sys

from .api import PROTOCOL_VERSION, serve
from .config import default_path, default_socket, load
from .service import SessionService


def main(argv=None) -> int:
    root = Path(__file__).resolve().parents[1]
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--socket", type=Path, default=default_socket())
    parser.add_argument("--config", type=Path, default=default_path())
    parser.add_argument("--root", type=Path, default=root)
    parser.add_argument("--standalone", action="store_true",
                        help="development only: do not require a power grant")
    parser.add_argument("--check", action="store_true",
                        help="validate configuration and exit")
    args = parser.parse_args(argv)
    try:
        config = load(args.config)
    except Exception as error:
        print("fluxibri-sessiond: %s" % error, file=sys.stderr)
        return 2
    if args.check:
        print("configuration ok; protocol %d; socket %s" % (
            PROTOCOL_VERSION, args.socket))
        return 0
    level = config.get("logging", {}).get("level", "INFO")
    logging.basicConfig(
        level=getattr(logging, level, logging.INFO),
        format="%(asctime)s %(levelname)s %(name)s %(message)s")
    config.setdefault("runtime", {})["control_socket"] = str(args.socket)
    service = SessionService(args.root, args.config, config=config,
                             power_required=not args.standalone)
    def stop(signum, frame):
        raise SystemExit(0)
    signal.signal(signal.SIGTERM, stop)
    signal.signal(signal.SIGINT, stop)
    try:
        serve(args.socket, service)
    except RuntimeError as error:
        print("fluxibri-sessiond: %s" % error, file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
