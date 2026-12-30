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
import os
from pathlib import Path
import posixpath
import re
import shlex
import shutil
import subprocess
import sys
import time
from typing import Dict, List, Optional, Sequence

if __package__:
    from ._hosts import load_hosts, load_profiles, validate_ssh_target
    from .build_app import owns_bundle
else:
    from _hosts import load_hosts, load_profiles, validate_ssh_target
    from build_app import owns_bundle

REPO = Path(__file__).resolve().parents[1]
DEFAULT_FLUXIBRI_DIR = Path.home() / ".fluxibri"
DEFAULT_LAUNCH_AGENTS = Path.home() / "Library" / "LaunchAgents"
CLUTTER_MARKERS = (".bak", ".before")
PATH_MARKER = "# Added by Fluxibri"
PATH_LINE = 'export PATH="$HOME/.local/bin:$PATH"'

_UNIT_NAME_RE = re.compile(r"^[A-Za-z0-9_.@-]+\.(?:service|socket|timer|target)$")
_INSTANCE_RE = re.compile(r"^[A-Za-z0-9_.-]{1,64}$")
_SAFE_PATH_SEGMENT_RE = re.compile(r"^[A-Za-z0-9._+-]+$")
_FORBIDDEN_ROOTS = frozenset({
    "/", "/bin", "/boot", "/dev", "/etc", "/home", "/lib", "/lib64",
    "/opt", "/proc", "/root", "/run", "/sbin", "/srv", "/sys", "/tmp",
    "/usr", "/var", "/Users", "/Applications", "/System", "/Library",
})


def _validate_unit_name(unit: str) -> str:
    cleaned = str(unit or "").strip()
    if not cleaned or "/" in cleaned or "\\" in cleaned or ".." in cleaned or not _UNIT_NAME_RE.fullmatch(cleaned):
        raise ValueError(f"unsafe systemd unit name: {unit!r}")
    return cleaned


def _validate_instance(inst: str) -> str:
    cleaned = str(inst or "").strip()
    if not cleaned or "/" in cleaned or "\\" in cleaned or ".." in cleaned or not _INSTANCE_RE.fullmatch(cleaned):
        raise ValueError(f"unsafe worker instance name: {inst!r}")
    return cleaned


def _format_remote_root(root: str) -> str:
    """Validate a non-root remote deploy path and return a shell-safe token."""
    cleaned = str(root or "").strip()
    if not cleaned or "\x00" in cleaned or "\n" in cleaned or "\r" in cleaned or "\\" in cleaned:
        raise ValueError(f"unsafe remote root path: {root!r}")
    if cleaned.startswith("$HOME/"):
        rel = cleaned[len("$HOME/"):]
        parts = [p for p in rel.split("/") if p]
        if (not parts or any(p in (".", "..") or not _SAFE_PATH_SEGMENT_RE.fullmatch(p) for p in parts)
                or rel.startswith("/") or "//" in rel):
            raise ValueError(f"unsafe remote root path: {root!r}")
        return "$HOME/" + shlex.quote("/".join(parts))
    if cleaned.startswith("/"):
        raw_parts = cleaned.split("/")
        if any(p in (".", "..") for p in raw_parts):
            raise ValueError(f"unsafe remote root path: {root!r}")
        normalized = posixpath.normpath(cleaned)
        parts = [p for p in normalized.split("/") if p]
        if (normalized in _FORBIDDEN_ROOTS
                or len(parts) < 2
                or any(not _SAFE_PATH_SEGMENT_RE.fullmatch(p) for p in parts)):
            raise ValueError(f"unsafe remote root path: {root!r}")
        return shlex.quote(normalized)
    raise ValueError(f"remote root path must be absolute or under $HOME/: {root!r}")


def is_clutter_file(name: str) -> bool:
    return any(marker in name for marker in CLUTTER_MARKERS)


def list_fluxibri_plists(launch_agents_dir: Path = DEFAULT_LAUNCH_AGENTS) -> List[Path]:
    if not launch_agents_dir.is_dir():
        return []
    return sorted(launch_agents_dir.glob("com.fluxibri.*.plist"))


def build_remote_cleanup_command(profile: dict) -> str:
    """Build a shell command that removes units & deployed source, never models/env."""
    root = str(profile.get("root") or "").strip()
    scope = str(profile.get("scope") or "user")
    if scope not in ("user", "system"):
        raise ValueError(f"unsupported systemd scope: {scope!r}")
    use_sudo = bool(profile.get("sudo"))
    sudo = "sudo -n" if use_sudo else ""
    unit_names = [
        _validate_unit_name(pair.split(":", 1)[1])
        for pair in profile.get("units", [])
        if isinstance(pair, str) and ":" in pair
    ]
    instances = [_validate_instance(str(x)) for x in profile.get("worker_instances", []) if x]
    cmds: List[str] = []
    if scope == "user":
        for unit in unit_names:
            if unit.endswith("@.service"):
                continue
            q_unit = shlex.quote(unit)
            cmds.append(f"systemctl --user disable --now {q_unit} 2>/dev/null || true")
        for inst in instances:
            q_inst = shlex.quote(f"fluxibri-worker@{inst}.service")
            cmds.append(
                f"systemctl --user disable --now {q_inst} 2>/dev/null || true"
            )
        for unit in unit_names:
            cmds.append(f"rm -f $HOME/.config/systemd/user/{shlex.quote(unit)}")
        cmds.append("systemctl --user daemon-reload || true")
    else:
        for unit in unit_names:
            q_unit = shlex.quote(unit)
            q_path = shlex.quote(f"/etc/systemd/system/{unit}")
            cmds.append(f"{sudo} systemctl disable --now {q_unit} 2>/dev/null || true".strip())
            cmds.append(f"{sudo} rm -f {q_path}".strip())
        cmds.append(f"{sudo} systemctl daemon-reload || true".strip())

    cmds.append("rm -f /tmp/fluxibri-bundle.*")
    # Note: profiles with sudo=true may leave root-owned files inside $HOME/fluxibri_core
    # (e.g. Raspberry Pi 5), so always remove deployed source with sudo when configured.
    if root:
        safe_root = _format_remote_root(root)
        if use_sudo:
            cmds.append(f"sudo -n rm -rf {safe_root}")
        else:
            cmds.append(f"rm -rf {safe_root}")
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
    print(f"✓ Backup created: {dest} (mode 0700)")
    return dest


def uninstall_local(
    *,
    launch_agents_dir: Path = DEFAULT_LAUNCH_AGENTS,
    fluxibri_dir: Path = DEFAULT_FLUXIBRI_DIR,
    home_dir: Optional[Path] = None,
    purge_clutter: bool = False,
    dry_run: bool = False,
) -> int:
    uid = os.getuid()
    home = Path(home_dir) if home_dir is not None else Path.home()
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
            print(f"✓ Removed: {label}")

    app_path = home / "Applications" / "Fluxibri.app"
    if app_path.exists() or app_path.is_symlink():
        if owns_bundle(app_path):
            if dry_run:
                print(f"+ (dry-run) rm -rf {app_path}")
            else:
                shutil.rmtree(app_path)
                print(f"✓ Removed: {app_path}")
        else:
            print(f"! Skipped: {app_path} (not owned by Fluxibri)")

    bin_link = home / ".local" / "bin" / "fluxibri"
    sock = fluxibri_dir / "session.sock"
    for target in (bin_link, sock):
        if target.exists() or target.is_symlink():
            if dry_run:
                print(f"+ (dry-run) rm -f {target}")
            elif not target.is_dir() or target.is_symlink():
                target.unlink(missing_ok=True)
                print(f"✓ Removed: {target}")

    rc = home / ".zshrc"
    if not dry_run and rc.is_file():
        contents = rc.read_text(encoding="utf-8")
        installer_block = "\n%s\n%s\n" % (PATH_MARKER, PATH_LINE)
        if installer_block in contents:
            rc.write_text(contents.replace(installer_block, "", 1), encoding="utf-8")

    if purge_clutter and fluxibri_dir.is_dir():
        for item in sorted(fluxibri_dir.iterdir()):
            if item.is_file() and is_clutter_file(item.name):
                if dry_run:
                    print(f"+ (dry-run) rm -f {item}")
                else:
                    item.unlink(missing_ok=True)
                    print(f"✓ Removed backup artifact: {item.name}")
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
            print(f"! Skipped: {dev} (missing from hosts.json or install.json)")
            continue
        try:
            validated_target = validate_ssh_target(target)
            cmd_str = build_remote_cleanup_command(prof)
        except ValueError as error:
            print(f"✗ Refused {dev}: {error}", file=sys.stderr)
            rc = 1
            continue
        if dry_run:
            print(f"+ (dry-run) ssh {dev} {cmd_str}")
            continue
        ssh = ["ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-o", "StrictHostKeyChecking=yes"]
        if key:
            ssh += ["-o", "IdentitiesOnly=yes", "-i", key]
        ssh += ["--", validated_target, cmd_str]
        r = subprocess.run(ssh, capture_output=True, text=True)
        if r.returncode == 0:
            print(f"✓ Cleaned node: {dev}")
        else:
            err = (r.stderr or "").strip().replace(validated_target, f"<{dev}>")[:240]
            print(f"✗ Error on {dev}: {err}", file=sys.stderr)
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
