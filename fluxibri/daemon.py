#!/usr/bin/env python3
"""Run the local Fluxibri application-session service."""

from __future__ import annotations

import argparse
import fcntl
import logging
import os
from pathlib import Path
import signal
import sys

from .api import PROTOCOL_VERSION, serve
from .config import default_path, default_socket, default_state_dir, load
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
    os.environ["FLUXIBRI_CONFIG"] = str(args.config.absolute())
    level = config.get("logging", {}).get("level", "INFO")
    logging.basicConfig(
        level=getattr(logging, level, logging.INFO),
        format="%(asctime)s %(levelname)s %(name)s %(message)s")
    config.setdefault("runtime", {})["control_socket"] = str(args.socket)

    def stop(signum, frame):
        raise SystemExit(0)
    signal.signal(signal.SIGTERM, stop)
    signal.signal(signal.SIGINT, stop)
    try:
        state_dir = default_state_dir().resolve()
        runtime_dir = state_dir / "run" if os.environ.get("FLUXIBRI_STATE_DIR") else None
        state_dir.mkdir(mode=0o700, parents=True, exist_ok=True)
        flags = os.O_RDWR | os.O_CREAT | os.O_NOFOLLOW
        with os.fdopen(os.open(state_dir / "sessiond.lock", flags, 0o600), "r+b") as owner:
            try:
                fcntl.flock(owner, fcntl.LOCK_EX | fcntl.LOCK_NB)
            except BlockingIOError:
                raise RuntimeError("Another session service already owns this state directory.") from None
            service = SessionService(args.root, args.config, config=config,
                                     state_dir=state_dir, runtime_dir=runtime_dir,
                                     power_required=not args.standalone)
            serve(args.socket, service)
    except (OSError, RuntimeError) as error:
        print("fluxibri-sessiond: %s" % error, file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
