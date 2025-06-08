#!/usr/bin/env python
"""Configure local network interface based on infra/nodes.yaml."""

from __future__ import annotations

import argparse
import logging
import shutil
import subprocess
from pathlib import Path

from fluxibri.orchestrator.node_registry import NodeRegistry


_DEF_IFACE = "eth0"
_DEF_FILE = Path("infra/nodes.yaml")


def _run(cmd: list[str], dry_run: bool) -> None:
    logging.info("%s", " ".join(cmd))
    if not dry_run:
        subprocess.run(cmd, check=True)


def _assign_ip(ip: str, iface: str, dry_run: bool) -> None:
    """Assign ``ip`` to ``iface`` using nmcli or netplan."""
    if shutil.which("nmcli"):
        cmds = [
            ["nmcli", "con", "mod", iface, "ipv4.addresses", ip, "ipv4.method", "manual"],
            ["nmcli", "con", "up", iface],
        ]
    elif shutil.which("netplan"):
        cmds = [
            ["netplan", "set", f"ethernets.{iface}.addresses=[{ip}/24]"],
            ["netplan", "apply"],
        ]
    else:
        raise RuntimeError("neither nmcli nor netplan found")
    for cmd in cmds:
        _run(cmd, dry_run)


def _get_mac(iface: str) -> str:
    path = Path(f"/sys/class/net/{iface}/address")
    return path.read_text().strip().upper()


def main(argv: list[str] | None = None) -> None:
    parser = argparse.ArgumentParser(description="setup network interface")
    parser.add_argument("node", help="node name in nodes.yaml")
    parser.add_argument("--iface", default=_DEF_IFACE, help="network interface")
    parser.add_argument("--file", type=Path, default=_DEF_FILE, help="nodes file")
    parser.add_argument("--dry-run", action="store_true", help="print commands only")
    args = parser.parse_args(argv)

    logging.basicConfig(level=logging.INFO, format="%(message)s")

    registry = NodeRegistry(args.file)
    entry = registry.nodes.get(args.node)
    if not entry:
        parser.error(f"{args.node} not found in {args.file}")

    _assign_ip(entry.ip, args.iface, args.dry_run)
    mac = _get_mac(args.iface)
    if args.dry_run:
        logging.info("Would register %s with %s/%s", args.node, entry.ip, mac)
    else:
        registry.register(args.node, entry.ip, mac)
        logging.info("Registered %s with %s/%s", args.node, entry.ip, mac)


if __name__ == "__main__":  # pragma: no cover - script mode
    main()
