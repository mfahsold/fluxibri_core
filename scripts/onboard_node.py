#!/usr/bin/env python3
"""Guided onboarding and rollout helper for Fluxibri nodes.

Reads ``deploy/hosts/*/install.json`` manifests and operator SSH aliases from
``~/.fluxibri/hosts.json`` (never committed) so non-technical users can inspect,
register, check, and deploy nodes without memorizing shell flags.

Examples:
    python3 scripts/onboard_node.py                   # interactive menu
    python3 scripts/onboard_node.py list --probe
    python3 scripts/onboard_node.py check --device fluxibri-server
    python3 scripts/onboard_node.py register --device pi --host user@host
    python3 scripts/onboard_node.py deploy --device pi --dry-run
"""

from __future__ import annotations

import argparse
from dataclasses import dataclass
import json
import os
from pathlib import Path
import shlex
import subprocess
import sys
from typing import Dict, List, Optional, Sequence

if __package__:
    from ._hosts import (
        hosts_file_path,
        load_hosts,
        load_profile_entries,
        validate_ssh_target,
    )
else:
    from _hosts import (
        hosts_file_path,
        load_hosts,
        load_profile_entries,
        validate_ssh_target,
    )

REPO = Path(__file__).resolve().parents[1]
HOSTS_DIR = REPO / "deploy" / "hosts"
INSTALL_SCRIPT = REPO / "scripts" / "install_remote.sh"


@dataclass(frozen=True)
class NodeProfile:
    device: str
    scope: str
    sudo: bool
    probe: str
    units: List[str]
    manifest_path: str
    role: str = ""


def discover_profiles(repo: Path = REPO) -> List[NodeProfile]:
    profiles: List[NodeProfile] = []
    for device, (data, path) in sorted(load_profile_entries(repo).items()):
        scope = str(data.get("scope") or "user")
        role = str(data.get("role") or "").strip() or f"{scope} systemd worker"
        profiles.append(
            NodeProfile(
                device=device,
                scope=scope,
                sudo=bool(data.get("sudo")),
                probe=str(data.get("probe") or ""),
                units=list(data.get("units") or []),
                manifest_path=str(path.relative_to(repo)),
                role=role,
            )
        )
    return profiles


def register_host(device: str, target: str, *, hosts_path: Optional[Path] = None, repo: Path = REPO) -> Path:
    known = {p.device for p in discover_profiles(repo)}
    if device not in known:
        raise ValueError(f"unknown device {device!r} (available: {', '.join(sorted(known))})")
    cleaned_target = validate_ssh_target(target)
    path = hosts_file_path(hosts_path)
    data = load_hosts(path)
    data[device] = cleaned_target
    path.parent.mkdir(parents=True, exist_ok=True)
    tmp = path.with_suffix(".json.tmp")
    tmp.write_text(json.dumps(data, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    os.chmod(tmp, 0o600)
    tmp.replace(path)
    os.chmod(path, 0o600)
    return path


def build_deploy_command(
    *,
    device: str,
    host: str = "",
    key: str = "",
    dry_run: bool = False,
    restart: bool = False,
    allow_dirty: bool = False,
    repo: Path = REPO,
) -> List[str]:
    cmd = ["bash", str(repo / "scripts" / "install_remote.sh"), "--device", device]
    if host:
        cmd += ["--host", validate_ssh_target(host)]
    if key:
        cmd += ["--key", key]
    if dry_run:
        cmd.append("--dry-run")
    if restart:
        cmd.append("--restart")
    if allow_dirty:
        cmd.append("--allow-dirty")
    return cmd


def _ssh_check(target: str, probe_cmd: str, key: str = "") -> Dict[str, object]:
    cmd = ["ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", "-o", "StrictHostKeyChecking=yes"]
    if key:
        cmd += ["-o", "IdentitiesOnly=yes", "-i", key]
    remote_script = (
        'printf "OS=%s\\nKERNEL=%s\\nARCH=%s\\n" "$(uname -s)" "$(uname -r)" "$(uname -m)"; '
        'if command -v free >/dev/null 2>&1; then free -m | awk \'/^Mem:/ {print "MEM_AVAIL_MB=" $7}\'; fi; '
        'df -Pk / 2>/dev/null | awk \'NR==2 {printf "DISK_AVAIL_GB=%.1f\\n", $4/1024/1024}\'; '
        'if command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; then echo "DOCKER=1"; else echo "DOCKER=0"; fi; '
        + (f'if ({probe_cmd}) >/dev/null 2>&1; then echo "SERVICE=1"; else echo "SERVICE=0"; fi' if probe_cmd else 'echo "SERVICE=0"')
    )
    cmd += ["--", target, f"bash -c {shlex.quote(remote_script)}"]
    r = subprocess.run(cmd, capture_output=True, text=True)
    if r.returncode != 0:
        err = (r.stderr or "").strip().replace(target, "<host>")
        return {"ok": False, "error": err or f"ssh exit {r.returncode}"}
    info: Dict[str, object] = {"ok": True}
    for line in r.stdout.splitlines():
        if "=" in line:
            k, v = line.split("=", 1)
            info[k.strip()] = v.strip()
    return info


def cmd_list(*, probe: bool = False, key: str = "") -> int:
    profiles = discover_profiles()
    hosts = load_hosts()
    print("Fluxibri node profiles:")
    for prof in profiles:
        configured = "configured" if prof.device in hosts else "unconfigured"
        line = f"  • {prof.device:<16} [{configured:<12}] {prof.role}"
        if probe and prof.device in hosts:
            status = _ssh_check(hosts[prof.device], prof.probe, key=key)
            if status.get("ok"):
                svc = "service ok" if status.get("SERVICE") == "1" else "service stopped"
                dkr = "Docker ok" if status.get("DOCKER") == "1" else "no Docker"
                line += f"  → {status.get('ARCH', '?')}, {svc}, {dkr}"
            else:
                line += "  → unreachable"
        print(line)
    print("\nTip: `fluxibri nodes check --device <name>` inspects one node in detail.")
    print("     `fluxibri nodes deploy --device <name> --dry-run` previews the installation.")
    return 0


def cmd_check(*, device: str, key: str = "") -> int:
    profiles = {p.device: p for p in discover_profiles()}
    if device not in profiles:
        print(f"✗ Unknown device '{device}'. Available: {', '.join(sorted(profiles))}", file=sys.stderr)
        return 2
    hosts = load_hosts()
    target = hosts.get(device, "")
    if not target:
        print(f"✗ '{device}' is not registered in ~/.fluxibri/hosts.json yet.")
        print(f"  Register: fluxibri nodes register --device {device} --host user@hostname")
        return 2
    prof = profiles[device]
    status = _ssh_check(target, prof.probe, key=key)
    if not status.get("ok"):
        print(f"✗ {device} unreachable: {status.get('error')}")
        return 1
    print(f"✓ {device} ({status.get('OS', '?')} {status.get('ARCH', '?')}, kernel {status.get('KERNEL', '?')})")
    mem = status.get("MEM_AVAIL_MB")
    disk = status.get("DISK_AVAIL_GB")
    if mem:
        print(f"  Free RAM: {int(str(mem)) / 1024:.1f} GiB · Free disk: {disk} GiB")
    print(f"  Fluxibri service: {'running ✓' if status.get('SERVICE') == '1' else 'not responding yet'}")
    print(f"  Docker Compose: {'ready ✓' if status.get('DOCKER') == '1' else 'not installed (optional for EdgeEver)'}")
    return 0


def cmd_deploy(args: argparse.Namespace) -> int:
    profiles = {p.device: p for p in discover_profiles()}
    if args.device not in profiles:
        print(f"✗ Unknown device '{args.device}'. Available: {', '.join(sorted(profiles))}", file=sys.stderr)
        return 2
    try:
        cmd = build_deploy_command(
            device=args.device,
            host=args.host or "",
            key=args.key or "",
            dry_run=args.dry_run,
            restart=args.restart,
            allow_dirty=args.allow_dirty,
        )
    except ValueError as error:
        print(f"✗ {error}", file=sys.stderr)
        return 2
    print("Starting rollout:", " ".join(shlex.quote(part) for part in cmd))
    return subprocess.call(cmd)


def _interactive_menu() -> int:
    while True:
        print("\n=== Fluxibri Node Assistant ===")
        print("  1) List all nodes (probe status)")
        print("  2) Register node (~/.fluxibri/hosts.json)")
        print("  3) Preview node rollout (--dry-run)")
        print("  4) Deploy node (install_remote.sh)")
        print("  5) Install / configure EdgeEver workspace")
        print("  0) Exit")
        choice = input("Selection: ").strip()
        if choice == "0" or not choice:
            return 0
        if choice == "1":
            cmd_list(probe=True)
        elif choice == "2":
            device = input("Device name (e.g. fluxibri-server, pi, jetson): ").strip()
            host = input("SSH target (e.g. user@hostname): ").strip()
            try:
                path = register_host(device, host)
                print(f"✓ Saved to {path} (mode 0600)")
            except ValueError as error:
                print(f"✗ {error}")
        elif choice in ("3", "4"):
            device = input("Device name: ").strip()
            ns = argparse.Namespace(
                device=device,
                host="",
                key="",
                dry_run=(choice == "3"),
                restart=(choice == "4"),
                allow_dirty=False,
            )
            cmd_deploy(ns)
        elif choice == "5":
            subprocess.call([sys.executable, str(REPO / "scripts" / "install_edgeever.py")])
        else:
            print("Please enter 0-5.")


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(description="Guided onboarding and rollout for Fluxibri nodes.")
    sub = parser.add_subparsers(dest="action")

    p_list = sub.add_parser("list", help="List known node profiles")
    p_list.add_argument("--probe", action="store_true", help="Check SSH reachability and service health")
    p_list.add_argument("--key", default="")

    p_check = sub.add_parser("check", help="Check readiness of one configured node")
    p_check.add_argument("--device", required=True)
    p_check.add_argument("--key", default="")

    p_reg = sub.add_parser("register", help="Save a node SSH alias in ~/.fluxibri/hosts.json")
    p_reg.add_argument("--device", required=True)
    p_reg.add_argument("--host", required=True)

    p_dep = sub.add_parser("deploy", help="Roll out Fluxibri to a configured node")
    p_dep.add_argument("--device", required=True)
    p_dep.add_argument("--host", default="")
    p_dep.add_argument("--key", default="")
    p_dep.add_argument("--dry-run", action="store_true")
    p_dep.add_argument("--restart", action="store_true")
    p_dep.add_argument("--allow-dirty", action="store_true")
    return parser


def main(argv: Optional[Sequence[str]] = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)
    if args.action is None:
        if sys.stdin.isatty():
            return _interactive_menu()
        return cmd_list(probe=False)
    if args.action == "list":
        return cmd_list(probe=args.probe, key=args.key)
    if args.action == "check":
        return cmd_check(device=args.device, key=args.key)
    if args.action == "register":
        try:
            path = register_host(args.device, args.host)
        except ValueError as error:
            print(f"✗ {error}", file=sys.stderr)
            return 2
        print(f"✓ Saved '{args.device}' to {path} (mode 0600).")
        return 0
    if args.action == "deploy":
        return cmd_deploy(args)
    return 2


if __name__ == "__main__":
    raise SystemExit(main())
