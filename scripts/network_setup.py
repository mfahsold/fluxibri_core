#!/usr/bin/env python
"""Configure local network interface based on infra/nodes.yaml."""

from __future__ import annotations

import sys
from pathlib import Path


# ensure repo root is on sys.path when executed directly
# ruff: off
BASE_DIR = Path(__file__).resolve().parents[1]
if str(BASE_DIR) not in sys.path:
    sys.path.insert(0, str(BASE_DIR))

import argparse  # noqa: E402
import logging  # noqa: E402
import os  # noqa: E402
import shutil  # noqa: E402
import subprocess  # noqa: E402

# ruff: on

try:
    from fluxibri.orchestrator.node_registry import NodeRegistry
except ModuleNotFoundError as exc:  # pragma: no cover - missing deps
    missing = exc.name if hasattr(exc, "name") else str(exc)
    raise SystemExit(
        f"Missing dependency {missing}. "
        "Run `poetry install` and invoke this script via "
        "`sudo $(poetry run which python) scripts/network_setup.py`."
    ) from exc


_DEF_IFACE = None
_DEF_FILE = Path("infra/nodes.yaml")
_DEF_PREFIX = "24"


def _run(cmd: list[str], dry_run: bool) -> None:
    logging.info("%s", " ".join(cmd))
    if not dry_run:
        subprocess.run(cmd, check=True)


def _check_iface(iface: str) -> None:
    if not Path(f"/sys/class/net/{iface}").exists():
        raise RuntimeError(f"network interface {iface} not found")


def _find_iface() -> str:
    """Return the interface used for the default route or the first non-loopback."""
    if shutil.which("ip"):
        try:
            out = subprocess.check_output(["ip", "route", "show", "default"], text=True)
            parts = out.split()
            if "dev" in parts:
                dev_idx = parts.index("dev") + 1
                if dev_idx < len(parts):
                    return parts[dev_idx]
        except subprocess.CalledProcessError:
            pass
    for p in Path("/sys/class/net").iterdir():
        if p.name != "lo":
            return p.name
    raise RuntimeError("no network interface found")


def _require_root(dry_run: bool) -> None:
    if dry_run:
        return
    if os.geteuid() != 0:
        raise PermissionError("root privileges required -- run with sudo or --dry-run")


def _parse_ip(addr: str) -> tuple[str, str]:
    if "/" in addr:
        ip, prefix = addr.split("/", 1)
    else:
        ip, prefix = addr, _DEF_PREFIX
    return ip, prefix


def _nmcli_connection(iface: str) -> str | None:
    if not shutil.which("nmcli"):
        return None
    try:
        out = subprocess.check_output(
            ["nmcli", "-t", "-f", "DEVICE,CONNECTION", "device", "status"],
            text=True,
        )
    except subprocess.CalledProcessError:
        return None
    for line in out.splitlines():
        dev, conn = line.split(":", 1)
        if dev == iface and conn and conn != "--":
            return conn
    return None


def _assign_ip(ip: str, prefix: str, iface: str, dry_run: bool) -> None:
    """Assign ``ip`` to ``iface`` using nmcli, netplan or ip."""
    full = f"{ip}/{prefix}"
    conn = _nmcli_connection(iface)
    if conn:
        cmds = [
            ["nmcli", "con", "mod", conn, "ipv4.addresses", full, "ipv4.method", "manual"],
            ["nmcli", "con", "up", conn],
        ]
    elif shutil.which("netplan"):
        cmds = [
            ["netplan", "set", f"ethernets.{iface}.addresses=[{full}]"],
            ["netplan", "apply"],
        ]
    elif shutil.which("ip"):
        cmds = [
            ["ip", "addr", "flush", "dev", iface],
            ["ip", "addr", "add", full, "dev", iface],
        ]
    else:
        raise RuntimeError("no network configuration tool found (nmcli, netplan or ip)")
    for cmd in cmds:
        _run(cmd, dry_run)

    if shutil.which("ip"):
        _run(["ip", "link", "set", iface, "up"], dry_run)


def _get_mac(iface: str) -> str:
    path = Path(f"/sys/class/net/{iface}/address")
    try:
        return path.read_text().strip().upper()
    except FileNotFoundError as exc:
        out = subprocess.check_output(["ip", "link", "show", iface], text=True)
        for part in out.split():
            if part.count(":") == 5:
                return part.upper()
        raise RuntimeError(f"unable to determine MAC for {iface}") from exc


def _set_gateway(gateway: str, iface: str, dry_run: bool) -> None:
    conn = _nmcli_connection(iface)
    if conn:
        cmds = [
            ["nmcli", "con", "mod", conn, "ipv4.gateway", gateway],
            ["nmcli", "con", "up", conn],
        ]
    elif shutil.which("netplan"):
        cmds = [
            ["netplan", "set", f"ethernets.{iface}.gateway4={gateway}"],
            ["netplan", "apply"],
        ]
    elif shutil.which("ip"):
        cmds = [["ip", "route", "add", "default", "via", gateway, "dev", iface]]
    else:
        raise RuntimeError("no network configuration tool found (nmcli, netplan or ip)")
    for cmd in cmds:
        _run(cmd, dry_run)


def _set_hostname(hostname: str, dry_run: bool) -> None:
    if shutil.which("hostnamectl"):
        _run(["hostnamectl", "set-hostname", hostname], dry_run)
    else:
        _run(["hostname", hostname], dry_run)


def main(argv: list[str] | None = None) -> None:
    parser = argparse.ArgumentParser(description="setup network interface")
    parser.add_argument("node", nargs="?", help="node name in nodes.yaml")
    parser.add_argument(
        "--iface",
        default=_DEF_IFACE,
        help="network interface (auto-detected if omitted)",
    )
    parser.add_argument("--file", type=Path, default=_DEF_FILE, help="nodes file")
    parser.add_argument("--prefix", type=str, help="CIDR prefix length")
    parser.add_argument("--gateway", help="set default gateway")
    parser.add_argument("--ip", help="override IP address from nodes.yaml")
    parser.add_argument("--hostname", help="set system hostname")
    parser.add_argument("--detect", action="store_true", help="auto-detect node via MAC")
    parser.add_argument("--dry-run", action="store_true", help="print commands only")
    parser.add_argument("--list", action="store_true", help="list nodes")
    args = parser.parse_args(argv)

    logging.basicConfig(level=logging.INFO, format="%(message)s")

    if not args.iface:
        args.iface = _find_iface()
        logging.info("auto-detected interface %s", args.iface)
    elif not Path(f"/sys/class/net/{args.iface}").exists():
        logging.info("interface %s not found, trying auto-detect", args.iface)
        args.iface = _find_iface()
        logging.info("auto-detected interface %s", args.iface)

    registry = NodeRegistry(args.file)

    if args.list:
        for n in registry.list_nodes():
            print(f"{n.name}: {n.ip}")
        return

    entry = None
    if args.node:
        entry = registry.nodes.get(args.node)
        if not entry:
            parser.error(f"{args.node} not found in {args.file}")
    elif args.detect:
        mac = _get_mac(args.iface)
        for n in registry.list_nodes():
            if n.mac.upper() == mac:
                args.node = n.name
                entry = n
                logging.info("detected node %s by MAC %s", n.name, mac)
                break
        if entry is None:
            parser.error(f"no entry with MAC {mac} in {args.file}")
    else:
        parser.error("node required unless --detect is used")

    _require_root(args.dry_run)
    _check_iface(args.iface)

    chosen_ip = args.ip if args.ip else entry.ip
    ip, prefix = _parse_ip(chosen_ip)
    if args.prefix:
        prefix = args.prefix

    _assign_ip(ip, prefix, args.iface, args.dry_run)
    if args.gateway:
        _set_gateway(args.gateway, args.iface, args.dry_run)
    if args.hostname:
        _set_hostname(args.hostname, args.dry_run)

    mac = _get_mac(args.iface)
    if args.dry_run:
        logging.info("Would register %s with %s/%s", args.node, ip, mac)
    else:
        registry.register(args.node, ip, mac)
        logging.info("Registered %s with %s/%s", args.node, ip, mac)


if __name__ == "__main__":  # pragma: no cover - script mode
    main()
