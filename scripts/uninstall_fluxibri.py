#!/usr/bin/env python3
"""Safe, backup-first uninstall and cleanup helper for Fluxibri.

Removes workstation LaunchAgents (including custom tunnel/map/sample agents
that ``setup.py --uninstall-gate`` does not manage), ``~/Applications/Fluxibri.app``,
and remote node systemd units + deployed source trees.

**Always preserves** model weights, Python virtual environments, compiled
runtime binaries (e.g. ``llama-server``), notes, chats, memories, SSH keys,
and core household configuration (unless ``--purge-clutter`` removes only
``.bak-*`` / ``.before-*`` files after creating a timestamped backup).

Examples:
    python3 scripts/uninstall_fluxibri.py --dry-run
    python3 scripts/uninstall_fluxibri.py --local-only --purge-clutter
    python3 scripts/uninstall_fluxibri.py --nodes fluxibri-server,pi --dry-run
"""

from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import time
from typing import Dict, List, Optional, Sequence

REPO = Path(__file__).resolve().parents[1]
DEFAULT_HOSTS_FILE = Path.home() / ".fluxibri" / "hosts.json"
DEFAULT_FLUXIBRI_DIR = Path.home() / ".fluxibri"
DEFAULT_LAUNCH_AGENTS = Path.home() / "Library" / "LaunchAgents"
CLUTTER_MARKERS = (".bak", ".before")


def is_clutter_file(name: str) -> bool:
    return any(marker in name for marker in CLUTTER_MARKERS)


def list_fluxibri_plists(launch_agents_dir: Path = DEFAULT_LAUNCH_AGENTS) -> List[Path]:
    if not launch_agents_dir.is_dir():
        return []
    return sorted(launch_agents_dir.glob("com.fluxibri.*.plist"))


def load_hosts(path: Optional[Path] = None) -> Dict[str, str]:
    target = path or Path(os.environ.get("FLUXIBRI_HOSTS_FILE") or DEFAULT_HOSTS_FILE)
    if not target.is_file():
        return {}
    try:
        raw = json.loads(target.read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return {}
    if not isinstance(raw, dict):
        return {}
    return {
        str(k): str(v).strip()
        for k, v in raw.items()
        if isinstance(k, str) and isinstance(v, str) and v.strip()
    }


def load_profiles(repo: Path = REPO) -> Dict[str, dict]:
    out: Dict[str, dict] = {}
    for path in sorted((repo / "deploy" / "hosts").glob("*/install.json")):
        try:
            data = json.loads(path.read_text(encoding="utf-8"))
        except (OSError, ValueError):
            continue
        if isinstance(data, dict) and data.get("device"):
            out[str(data["device"])] = data
    return out


def build_remote_cleanup_command(profile: dict) -> str:
    """Build a shell command that removes units & deployed source, never models/env."""
    root = str(profile.get("root") or "").strip()
    scope = str(profile.get("scope") or "user")
    use_sudo = bool(profile.get("sudo"))
    sudo = "sudo -n" if use_sudo else ""
    unit_names = [
        pair.split(":", 1)[1]
        for pair in profile.get("units", [])
        if isinstance(pair, str) and ":" in pair
    ]
    instances = [str(x) for x in profile.get("worker_instances", []) if x]
    cmds: List[str] = []
    if scope == "user":
        for unit in unit_names:
            if unit.endswith("@.service"):
                continue
            cmds.append(f"systemctl --user disable --now {unit} 2>/dev/null || true")
        for inst in instances:
            cmds.append(
                f"systemctl --user disable --now fluxibri-worker@{inst}.service 2>/dev/null || true"
            )
        for unit in unit_names:
            cmds.append(f"rm -f $HOME/.config/systemd/user/{unit}")
        cmds.append("systemctl --user daemon-reload || true")
    else:
        for unit in unit_names:
            cmds.append(f"{sudo} systemctl disable --now {unit} 2>/dev/null || true".strip())
            cmds.append(f"{sudo} rm -f /etc/systemd/system/{unit}".strip())
        cmds.append(f"{sudo} systemctl daemon-reload || true".strip())

    cmds.append("rm -f /tmp/fluxibri-bundle.*")
    # Note: profiles with sudo=true may leave root-owned files inside $HOME/fluxibri_core
    # (e.g. Raspberry Pi 5), so always remove deployed source with sudo when configured.
    if root:
        if use_sudo:
            cmds.append(f"sudo -n rm -rf {root}")
        else:
            cmds.append(f"rm -rf {root}")
    return "; ".join(cmds)


def create_backup(
    *,
    fluxibri_dir: Path = DEFAULT_FLUXIBRI_DIR,
    launch_agents_dir: Path = DEFAULT_LAUNCH_AGENTS,
    backup_root: Optional[Path] = None,
    dry_run: bool = False,
) -> Path:
    stamp = time.strftime("%Y%m%d-%H%M%S")
    dest = (backup_root or Path.home()) / f".fluxibri-backup-{stamp}"
    if dry_run:
        print(f"+ (dry-run) Backup -> {dest}")
        return dest
    (dest / "LaunchAgents").mkdir(parents=True, mode=0o700)
    (dest / "fluxibri").mkdir(parents=True, mode=0o700)
    os.chmod(dest, 0o700)
    for plist in list_fluxibri_plists(launch_agents_dir):
        shutil.copy2(plist, dest / "LaunchAgents" / plist.name)
    if fluxibri_dir.is_dir():
        for item in fluxibri_dir.iterdir():
            if item.name in ("session.sock", "run"):
                continue
            target = dest / "fluxibri" / item.name
            if item.is_dir():
                shutil.copytree(item, target, symlinks=True)
            elif item.is_file() or item.is_symlink():
                shutil.copy2(item, target, follow_symlinks=False)
    print(f"✓ Backup erstellt: {dest} (mode 0700)")
    return dest


def uninstall_local(
    *,
    launch_agents_dir: Path = DEFAULT_LAUNCH_AGENTS,
    fluxibri_dir: Path = DEFAULT_FLUXIBRI_DIR,
    purge_clutter: bool = False,
    dry_run: bool = False,
) -> int:
    uid = os.getuid()
    plists = list_fluxibri_plists(launch_agents_dir)
    if not dry_run:
        subprocess.run(["pkill", "-x", "Fluxibri"], capture_output=True)
    else:
        print("+ (dry-run) pkill -x Fluxibri")

    for plist in plists:
        label = plist.stem
        if dry_run:
            print(f"+ (dry-run) launchctl bootout gui/{uid}/{label} && rm -f {plist}")
        else:
            subprocess.run(
                ["launchctl", "bootout", f"gui/{uid}/{label}"],
                capture_output=True,
            )
            plist.unlink(missing_ok=True)
            print(f"✓ Entfernt: {label}")

    app_path = Path.home() / "Applications" / "Fluxibri.app"
    bin_link = Path.home() / "bin" / "fluxibri"
    sock = fluxibri_dir / "session.sock"
    for target in (app_path, bin_link, sock):
        if target.exists() or target.is_symlink():
            if dry_run:
                print(f"+ (dry-run) rm -rf {target}")
            elif target.is_dir() and not target.is_symlink():
                shutil.rmtree(target)
                print(f"✓ Entfernt: {target}")
            else:
                target.unlink(missing_ok=True)
                print(f"✓ Entfernt: {target}")

    if purge_clutter and fluxibri_dir.is_dir():
        for item in sorted(fluxibri_dir.iterdir()):
            if item.is_file() and is_clutter_file(item.name):
                if dry_run:
                    print(f"+ (dry-run) rm -f {item}")
                else:
                    item.unlink(missing_ok=True)
                    print(f"✓ Altlast entfernt: {item.name}")
    return 0


def uninstall_remote_nodes(
    devices: Sequence[str],
    *,
    hosts: Dict[str, str],
    profiles: Dict[str, dict],
    key: str = "",
    dry_run: bool = False,
) -> int:
    rc = 0
    for dev in devices:
        prof = profiles.get(dev)
        target = hosts.get(dev, "")
        if not prof or not target:
            print(f"! Übersprungen: {dev} (fehlt in hosts.json oder install.json)")
            continue
        cmd_str = build_remote_cleanup_command(prof)
        if dry_run:
            print(f"+ (dry-run) ssh {dev} {cmd_str}")
            continue
        ssh = ["ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-o", "StrictHostKeyChecking=yes"]
        if key:
            ssh += ["-o", "IdentitiesOnly=yes", "-i", key]
        ssh += ["--", target, cmd_str]
        r = subprocess.run(ssh, capture_output=True, text=True)
        if r.returncode == 0:
            print(f"✓ Node aufgeräumt: {dev}")
        else:
            err = (r.stderr or "").strip().replace(target, f"<{dev}>")[:240]
            print(f"✗ Fehler auf {dev}: {err}", file=sys.stderr)
            rc = 1
    return rc


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(description="Safe, backup-first Fluxibri uninstall & node cleanup.")
    p.add_argument("--dry-run", action="store_true", help="Print actions without changing anything")
    p.add_argument("--no-backup", action="store_true", help="Skip creating ~/.fluxibri-backup-<ts>")
    p.add_argument("--local-only", action="store_true", help="Only uninstall local workstation")
    p.add_argument("--nodes", default="", help="Comma-separated devices to clean (default: all configured)")
    p.add_argument("--purge-clutter", action="store_true", help="Remove .bak* / .before* files in ~/.fluxibri after backup")
    p.add_argument("--key", default="", help="Optional SSH private key path")
    return p


def main(argv: Optional[Sequence[str]] = None) -> int:
    args = build_parser().parse_args(argv)
    if not args.no_backup:
        create_backup(dry_run=args.dry_run)
    uninstall_local(purge_clutter=args.purge_clutter, dry_run=args.dry_run)
    if args.local_only:
        return 0
    hosts = load_hosts()
    profiles = load_profiles()
    if args.nodes:
        devices = [d.strip() for d in args.nodes.split(",") if d.strip()]
    else:
        devices = sorted(d for d in profiles if d in hosts)
    return uninstall_remote_nodes(devices, hosts=hosts, profiles=profiles, key=args.key, dry_run=args.dry_run)


if __name__ == "__main__":
    raise SystemExit(main())
