"""Shared operator host-alias and host-profile loaders for deployment scripts.

Reads ``~/.fluxibri/hosts.json`` (or ``$FLUXIBRI_HOSTS_FILE``) and tracked
``deploy/hosts/*/install.json`` manifests from one place so onboarding,
artifact promotion, channel leasing, EdgeEver setup, and uninstallation stay
in sync. Standard library only.
"""

from __future__ import annotations

import json
import os
from pathlib import Path
import re
from typing import Any, Dict, Optional

REPO = Path(__file__).resolve().parents[1]
DEFAULT_HOSTS_FILE = Path.home() / ".fluxibri" / "hosts.json"
SSH_TARGET_RE = re.compile(r"^[A-Za-z0-9._-]+(?:@[A-Za-z0-9._:-]+)?$")


def hosts_file_path(override: Optional[Path] = None) -> Path:
    """Resolve the local SSH hosts mapping path."""
    if override is not None:
        return Path(override)
    env = os.environ.get("FLUXIBRI_HOSTS_FILE", "").strip()
    return Path(env).expanduser() if env else DEFAULT_HOSTS_FILE


def validate_ssh_target(target: str) -> str:
    """Validate an SSH alias or ``user@host`` target strictly."""
    cleaned = str(target or "").strip()
    if not cleaned or not SSH_TARGET_RE.fullmatch(cleaned):
        raise ValueError(
            f"invalid SSH target {target!r}: expected user@host or SSH alias"
        )
    return cleaned


def load_hosts(path: Optional[Path] = None) -> Dict[str, str]:
    """Load ``{device: ssh_target}`` from ``~/.fluxibri/hosts.json``."""
    target = hosts_file_path(path)
    try:
        if not target.is_file():
            return {}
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


def load_profiles(repo: Path = REPO) -> Dict[str, Dict[str, Any]]:
    """Load all tracked ``deploy/hosts/*/install.json`` manifests keyed by device."""
    return {device: data for device, (data, _path) in load_profile_entries(repo).items()}


def load_profile_entries(repo: Path = REPO) -> Dict[str, tuple[Dict[str, Any], Path]]:
    """Load ``deploy/hosts/*/install.json`` manifests with their file paths."""
    entries: Dict[str, tuple[Dict[str, Any], Path]] = {}
    for path in sorted((Path(repo) / "deploy" / "hosts").glob("*/install.json")):
        try:
            data = json.loads(path.read_text(encoding="utf-8"))
        except (OSError, ValueError):
            continue
        if isinstance(data, dict) and isinstance(data.get("device"), str) and data["device"]:
            entries[data["device"]] = (data, path)
    return entries
