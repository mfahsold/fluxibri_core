#!/usr/bin/env python
"""Clean up Docker resources for Fluxibri.

Removes containers defined in ``fluxibri/infra/compose.yml`` and optionally
prunes dangling images and volumes. The script can be executed directly or
via ``fluxibri cleanup`` from the CLI.
"""

from __future__ import annotations

import argparse
import subprocess
from pathlib import Path


_COMPOSE_FILE = Path("fluxibri/infra/compose.yml")


def main(argv: list[str] | None = None) -> None:
    parser = argparse.ArgumentParser("cleanup_env")
    parser.add_argument(
        "--force",
        "-f",
        action="store_true",
        help="skip confirmation prompts",
    )
    parser.add_argument(
        "--prune-volumes",
        action="store_true",
        help="remove unused volumes as well",
    )
    args = parser.parse_args(argv)

    subprocess.run([
        "docker",
        "compose",
        "-f",
        str(_COMPOSE_FILE),
        "down",
    ], check=False)

    prune_cmd = ["docker", "system", "prune"]
    if args.prune_volumes:
        prune_cmd.append("--volumes")
    if args.force:
        prune_cmd.append("-f")
    subprocess.run(prune_cmd, check=False)


if __name__ == "__main__":  # pragma: no cover - script mode
    main()
