"""Shared constants, errors, paths, locking, and pool helpers for model lifecycle control.

All Powergate policy, admission, and routing validation stays owned by
``rust-gate/`` (via ``fluxibri.gate_config``). This internal module holds the
small, dependency-free primitives shared by ``models_inventory``,
``models_launchd``, ``models_bench``, and the ``models_ctl`` CLI/facade.
"""

from __future__ import annotations

import contextlib
import fcntl
import os
from pathlib import Path
import tempfile
import threading
from typing import Any, Dict, List, Mapping, Optional, Tuple

TELEMETRY_SCHEMA = 1
GATE_LABEL = "com.fluxibri.powergate"

# Loopback on-demand worker ports registered by deploy/hosts/workstation/ and
# scripts/setup.py. Port 8099 (com.fluxibri.unsloth) stays active while the
# optional workstation Unsloth MLX pilot template and setup tests depend on it.
ALLOWLISTED_UNLOAD_PORTS = frozenset({8090, 8094, 8095, 8096, 8099})
LOCAL_SERVICE_PORTS: Dict[str, int] = {
    "vision": 8090,
    "image": 8094,
    "code": 8095,
    "pixelart": 8096,
    "unsloth": 8099,
}
# Minimal compatibility alias for pre-migration workstations still carrying
# com.fluxibri.smolswarm.plist before scripts/setup.py retires it to `code`.
LEGACY_SERVICE_ALIASES: Dict[str, str] = {
    "smolswarm": "code",
}
PORT_TO_LOCAL_SERVICE: Dict[int, str] = {port: name for name, port in LOCAL_SERVICE_PORTS.items()}

SWAPPABLE_WORKERS: Dict[str, Dict[str, Any]] = {
    "vision": {
        "service": "vision",
        "label": "com.fluxibri.vision",
        "display_name": "Unified MLX (Text & Vision)",
        "port": 8090,
        "backend_port": 8290,
        "kind": "mlx",
        "template": "deploy/hosts/workstation/com.fluxibri.vision.plist.template",
        "log_name": "vision.log",
        "default_kv": 8192,
        "peer_ports": (8094, 8095, 8096, 8099),
    },
    "code": {
        "service": "code",
        "label": "com.fluxibri.code",
        "legacy_labels": ("com.fluxibri.smolswarm",),
        "display_name": "Local GGUF (llama.cpp)",
        "port": 8095,
        "backend_port": 8295,
        "kind": "gguf",
        "template": "deploy/hosts/workstation/com.fluxibri.code.plist.template",
        "log_name": "fluxibri-code.log",
        "default_kv": 65536,
        "peer_ports": (8090, 8094, 8096, 8099),
    },
    "unsloth": {
        "service": "unsloth",
        "label": "com.fluxibri.unsloth",
        "display_name": "Unsloth MLX Pilot",
        "port": 8099,
        "backend_port": 8299,
        "kind": "mlx",
        "template": "deploy/hosts/workstation/com.fluxibri.unsloth.plist.template",
        "log_name": "fluxibri-unsloth.log",
        "default_kv": 4096,
        "peer_ports": (8090, 8094, 8095, 8096),
    },
}


class ModelsControlError(RuntimeError):
    """Structured failure with a stable machine-readable code."""

    def __init__(self, code: str, message: str):
        super().__init__(message)
        self.code = code
        self.message = message


def _canonical_service_name(name: str) -> str:
    cleaned = str(name or "").strip()
    return LEGACY_SERVICE_ALIASES.get(cleaned, cleaned)


def default_gate_env_path() -> Path:
    override = os.environ.get("FLUXIBRI_POWERGATE_ENV", "").strip()
    if override:
        return Path(override).expanduser()
    return Path.home() / ".fluxibri" / "powergate.env"


def default_benchmarks_path() -> Path:
    override = os.environ.get("FLUXIBRI_BENCHMARKS_PATH", "").strip()
    if override:
        return Path(override).expanduser()
    return Path.home() / ".fluxibri" / "telemetry" / "benchmarks.jsonl"


def default_plist_dir() -> Path:
    override = os.environ.get("FLUXIBRI_LAUNCH_AGENTS_DIR", "").strip()
    if override:
        return Path(override).expanduser()
    return Path.home() / "Library" / "LaunchAgents"


def default_backup_dir() -> Path:
    override = os.environ.get("FLUXIBRI_BACKUP_DIR", "").strip()
    if override:
        return Path(override).expanduser()
    return Path.home() / ".fluxibri" / "backups"


def default_hf_cache_dir() -> Path:
    override = os.environ.get("HF_HUB_CACHE", "").strip()
    if override:
        return Path(override).expanduser()
    hf_home = os.environ.get("HF_HOME", "").strip()
    if hf_home:
        return Path(hf_home).expanduser() / "hub"
    return Path.home() / ".cache" / "huggingface" / "hub"


_ENV_THREAD_LOCKS: Dict[str, threading.Lock] = {}
_ENV_THREAD_LOCKS_GUARD = threading.Lock()


@contextlib.contextmanager
def _gate_env_lock(env_path: Path):
    """Serialize powergate.env and backup mutations across threads and processes."""
    target = Path(env_path)
    target.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
    lock_path = target.with_name(target.name + ".lock")
    key = str(lock_path.resolve())
    with _ENV_THREAD_LOCKS_GUARD:
        tlock = _ENV_THREAD_LOCKS.setdefault(key, threading.Lock())
    with tlock:
        fd = os.open(lock_path, os.O_CREAT | os.O_RDWR, 0o600)
        try:
            fcntl.flock(fd, fcntl.LOCK_EX)
            yield
        finally:
            try:
                fcntl.flock(fd, fcntl.LOCK_UN)
            finally:
                os.close(fd)


def _gate_env_backup_path(env_path: Path) -> Path:
    return env_path.with_name(env_path.name + ".bak")


def _plist_backup_path(backup_dir: Path, label: str) -> Path:
    return backup_dir / f"{label}.plist.bak"


def _resolve_worker_plist_and_label(
    spec: Mapping[str, Any],
    plist_dir: Path,
) -> Tuple[str, Path]:
    """Return active ``(label, plist_path)``, falling back to legacy installed plists."""
    primary_label = str(spec["label"])
    primary_path = plist_dir / f"{primary_label}.plist"
    if primary_path.is_file():
        return primary_label, primary_path
    for legacy_label in spec.get("legacy_labels", ()):
        legacy_path = plist_dir / f"{legacy_label}.plist"
        if legacy_path.is_file():
            return str(legacy_label), legacy_path
    return primary_label, primary_path


def _find_worker_backup(
    spec: Mapping[str, Any],
    backup_dir: Path,
    active_label: str,
) -> Optional[Path]:
    candidates = [active_label, str(spec["label"]), *spec.get("legacy_labels", ())]
    seen = set()
    for label in candidates:
        if label in seen:
            continue
        seen.add(label)
        bak = _plist_backup_path(backup_dir, label)
        if bak.is_file():
            return bak
    return None


def _atomic_write_text(path: Path, text: str, mode: int = 0o600) -> None:
    path.parent.mkdir(parents=True, exist_ok=True, mode=0o700 if mode == 0o600 else 0o755)
    fd, tmp_name = tempfile.mkstemp(prefix=f".{path.name}-", suffix=".tmp", dir=str(path.parent))
    try:
        os.chmod(tmp_name, mode)
        with os.fdopen(fd, "w", encoding="utf-8") as handle:
            handle.write(text)
            handle.flush()
            os.fsync(handle.fileno())
        os.replace(tmp_name, path)
    except Exception:
        try:
            os.unlink(tmp_name)
        except OSError:
            pass
        raise


def _env_with_values(text: str, updates: Mapping[str, str]) -> str:
    """Replace KEY=VALUE lines in powergate.env without disturbing comments."""
    lines: List[str] = []
    seen = set()
    for raw in text.splitlines():
        key, sep, _value = raw.partition("=")
        name = key.strip().removeprefix("export ").strip()
        if sep and not raw.lstrip().startswith("#") and name in updates:
            lines.append(f"{name}={updates[name]}")
            seen.add(name)
        else:
            lines.append(raw)
    for name, value in updates.items():
        if name not in seen:
            lines.append(f"{name}={value}")
    return "\n".join(lines) + "\n"


def _extract_enable_thinking(params: Any) -> Optional[bool]:
    if not isinstance(params, Mapping):
        return None
    kwargs = params.get("chat_template_kwargs")
    if isinstance(kwargs, Mapping) and isinstance(kwargs.get("enable_thinking"), bool):
        return bool(kwargs["enable_thinking"])
    if isinstance(params.get("enable_thinking"), bool):
        return bool(params["enable_thinking"])
    return None


def _bare_model_name(channel_name: str, model_id: str) -> str:
    prefix = channel_name + ":"
    return model_id[len(prefix):] if model_id.startswith(prefix) else model_id


def _serialize_pool_member(member: Any) -> Dict[str, Any]:
    """Serialize a Powergate ``PoolMember`` omitting unset optional keys.

    Powergate rejects explicit empty ``floor``/``role`` strings or ``null``
    ``quality_rank`` in ``MODEL_POOLS_JSON``.
    """
    entry: Dict[str, Any] = {
        "model": str(member.model).strip(),
        "text_only": bool(member.text_only),
    }
    tools = [
        str(tool)
        for tool in (getattr(member, "tools", ()) or ())
        if isinstance(tool, str) and tool
    ]
    if tools:
        entry["tools"] = tools
    floor = getattr(member, "floor", "")
    if isinstance(floor, str) and floor.strip():
        entry["floor"] = floor.strip()
    role = getattr(member, "role", "")
    if isinstance(role, str) and role.strip():
        entry["role"] = role.strip()
    rank = getattr(member, "quality_rank", None)
    if type(rank) is int and rank >= 0:
        entry["quality_rank"] = rank
    return entry


def _sanitize_pool_member_input(item: Any, alias_name: str) -> Dict[str, Any]:
    """Strip unset sentinel fields from incoming alias member payloads before validation.

    Non-empty invalid values (for example ``floor="huge"`` or negative
    ``quality_rank``) are preserved so ``fluxibri.gate_config.load()`` still rejects them.
    """
    if not isinstance(item, Mapping):
        raise ModelsControlError("bad_request", f"Alias {alias_name!r} members must be JSON objects.")
    cleaned = dict(item)
    if "floor" in cleaned and cleaned["floor"] in (None, ""):
        cleaned.pop("floor")
    if "role" in cleaned and cleaned["role"] in (None, ""):
        cleaned.pop("role")
    if "quality_rank" in cleaned and cleaned["quality_rank"] is None:
        cleaned.pop("quality_rank")
    if "tools" in cleaned and (cleaned["tools"] is None or cleaned["tools"] == []):
        cleaned.pop("tools")
    if "text_only" in cleaned and cleaned["text_only"] is None:
        cleaned.pop("text_only")
    return cleaned


def _find_channel_for_route(
    route: str,
    channels_by_name: Mapping[str, Mapping[str, Any]],
) -> Optional[Mapping[str, Any]]:
    ch_name, sep, bare = route.partition(":")
    if sep:
        ch = channels_by_name.get(ch_name)
        return ch if isinstance(ch, Mapping) else None
    for ch in channels_by_name.values():
        if isinstance(ch, Mapping) and bare in (ch.get("models") or ()):
            return ch
    for ch in channels_by_name.values():
        if isinstance(ch, Mapping) and ch.get("default") is True:
            return ch
    ch = channels_by_name.get("text")
    return ch if isinstance(ch, Mapping) else None
