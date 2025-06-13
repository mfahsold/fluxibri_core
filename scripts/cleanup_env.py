#!/usr/bin/env python
"""Clean up Docker resources for Fluxibri.

Removes containers defined in ``deploy/compose/docker-compose.yml`` and optionally
prunes dangling images and volumes. The script can be executed directly or
via ``fluxibri cleanup`` from the CLI.
"""

from __future__ import annotations

import argparse
import subprocess
from pathlib import Path


_COMPOSE_FILE = Path("deploy/compose/docker-compose.yml")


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
    parser.add_argument(
        "--profile",
        action="append",
        help="docker compose profile to clean (can be used multiple times)",
    )
    parser.add_argument(
        "--prune-builder",
        action="store_true",
        help="also remove BuildKit cache entries",
    )
    parser.add_argument(
        "--reset-daemon",
        action="store_true",
        help="wipe the Docker data directory and restart the daemon",
    )
    args = parser.parse_args(argv)

    compose_cmd = [
        "docker",
        "compose",
        "-f",
        str(_COMPOSE_FILE),
    ]
    if args.profile:
        for profile in args.profile:
            compose_cmd += ["--profile", profile]
    compose_cmd.append("down")
    subprocess.run(compose_cmd, check=False)

    prune_cmd = ["docker", "system", "prune"]
    if args.prune_volumes:
        prune_cmd.append("--volumes")
    if args.force:
        prune_cmd.append("-f")
    subprocess.run(prune_cmd, check=False)

    if args.prune_builder:
        builder_cmd = ["docker", "builder", "prune", "-a"]
        if args.force:
            builder_cmd.append("-f")
        subprocess.run(builder_cmd, check=False)

    if args.reset_daemon:
        subprocess.run(["sudo", "systemctl", "stop", "docker"], check=False)
        paths = ["/var/lib/docker", "/var/lib/containerd"]
        rootless = Path.home() / ".local/share/docker"
        if rootless.exists():
            paths.append(str(rootless))
        for p in paths:
            subprocess.run(["sudo", "rm", "-rf", p], check=False)
        subprocess.run(["sudo", "systemctl", "start", "docker"], check=False)


if __name__ == "__main__":  # pragma: no cover - script mode
    main()
