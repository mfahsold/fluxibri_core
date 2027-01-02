"""Passive Powergate channel inventory projection and offline local pack inspection.

Never wakes on-demand workers and never calls ``/v1/models``.
"""

from __future__ import annotations

import json
from pathlib import Path
import plistlib
import re
from typing import Any, Dict, List, Mapping, Optional, Tuple
import urllib.error
import urllib.parse
from xml.parsers.expat import ExpatError

from . import gate_config
from .config import (
    ConfigError,
    default_path as default_config_path,
    dossier_config,
    load as load_user_config,
    qualify_model,
    repo_root as default_repo_root,
)
from .gate_http import (
    fetch_channels,
    fetch_gate_json,
    is_loopback_host,
    local_opener,
    normalize_gate_url,
)
from .models_common import (
    PORT_TO_LOCAL_SERVICE,
    SWAPPABLE_WORKERS,
    ModelsControlError,
    _bare_model_name,
    _extract_enable_thinking,
    _find_worker_backup,
    _gate_env_backup_path,
    _resolve_worker_plist_and_label,
    _serialize_pool_member,
    default_backup_dir,
    default_gate_env_path,
    default_hf_cache_dir,
    default_plist_dir,
)
from .power import power_source
from .ui_strings import t

_GGUF_SPLIT_RE = re.compile(r"^(.*)-(\d{5})-of-(\d{5})\.gguf$", re.IGNORECASE)


def _is_gguf_file(path: Path) -> bool:
    try:
        if not path.is_file() or path.stat().st_size < 8:
            return False
        with path.open("rb") as handle:
            return handle.read(4) == b"GGUF"
    except OSError:
        return False


def verify_pack_weights(path: Path, expected_kind: str = "") -> Tuple[str, int]:
    """Verify real model weights exist on disk (rejects metadata-only stubs).

    Returns ``(detected_kind, total_bytes)`` or raises :class:`ModelsControlError`.
    """
    target = Path(path).expanduser()
    if not target.exists():
        raise ModelsControlError("pack_not_found", f"Local model pack not found: {target}")

    if target.is_file():
        if target.suffix.lower() == ".gguf":
            if not _is_gguf_file(target):
                raise ModelsControlError("invalid_pack", f"File is not a valid GGUF pack: {target}")
            total_bytes = target.stat().st_size
            match = _GGUF_SPLIT_RE.match(target.name)
            if match:
                prefix, shard_idx, total_shards = match.group(1), int(match.group(2)), int(match.group(3))
                if shard_idx != 1:
                    raise ModelsControlError(
                        "invalid_pack",
                        f"Select the first shard (00001-of-{total_shards:05d}) for split GGUF packs.",
                    )
                total_bytes = 0
                for idx in range(1, total_shards + 1):
                    shard = target.with_name(f"{prefix}-{idx:05d}-of-{total_shards:05d}.gguf")
                    if not _is_gguf_file(shard):
                        raise ModelsControlError(
                            "incomplete_pack",
                            f"Split GGUF pack is missing shard {idx:05d} of {total_shards:05d}.",
                        )
                    total_bytes += shard.stat().st_size
            if expected_kind and expected_kind != "gguf":
                raise ModelsControlError(
                    "pack_kind_mismatch",
                    f"Expected a {expected_kind} pack, but {target.name} is a gguf file.",
                )
            return "gguf", total_bytes
        raise ModelsControlError("invalid_pack", f"Unsupported local pack file: {target}")

    if not target.is_dir():
        raise ModelsControlError("invalid_pack", f"Local pack path is neither file nor directory: {target}")

    seen_inodes = set()
    gguf_bytes = 0
    mlx_bytes = 0
    for item in target.rglob("*"):
        try:
            if not item.is_file():
                continue
            stat_info = item.stat()
        except OSError:
            continue
        if stat_info.st_size <= 0:
            continue
        inode = (stat_info.st_dev, stat_info.st_ino)
        lower = item.name.lower()
        if lower.endswith(".gguf"):
            if _is_gguf_file(item) and inode not in seen_inodes:
                seen_inodes.add(inode)
                gguf_bytes += stat_info.st_size
        elif lower.endswith(".safetensors") or (lower.startswith("weights") and lower.endswith(".npz")):
            if stat_info.st_size >= 16 and inode not in seen_inodes:
                seen_inodes.add(inode)
                mlx_bytes += stat_info.st_size

    if mlx_bytes > 0:
        detected = "mlx"
        total = mlx_bytes
    elif gguf_bytes > 0:
        detected = "gguf"
        total = gguf_bytes
    else:
        raise ModelsControlError("metadata_only_stub", t("models.stub_rejected"))

    if expected_kind and expected_kind != detected:
        raise ModelsControlError(
            "pack_kind_mismatch",
            f"Expected a {expected_kind} pack, but found {detected} weights at {target}.",
        )
    return detected, total


def _resolve_hf_snapshot(model_dir: Path) -> Optional[Path]:
    snapshots_dir = model_dir / "snapshots"
    if not snapshots_dir.is_dir():
        return None
    snapshots_root = snapshots_dir.resolve()
    ref_main = model_dir / "refs" / "main"
    if ref_main.is_file():
        try:
            rev = ref_main.read_text(encoding="utf-8").strip()
            if rev and "/" not in rev and "\\" not in rev and rev not in (".", ".."):
                candidate = (snapshots_dir / rev).resolve()
                if (
                    candidate.is_dir()
                    and candidate.is_relative_to(snapshots_root)
                    and candidate != snapshots_root
                ):
                    return candidate
        except OSError:
            pass
    candidates = [
        p
        for p in snapshots_dir.iterdir()
        if p.is_dir() and not p.is_symlink() and p.resolve().is_relative_to(snapshots_root)
    ]
    if not candidates:
        return None
    candidates.sort(key=lambda p: p.stat().st_mtime, reverse=True)
    return candidates[0]


def discover_local_packs(
    *,
    repo_root: Optional[Path] = None,
    hf_cache_dir: Optional[Path] = None,
) -> List[Dict[str, Any]]:
    """Scan local ``models/`` and Hugging Face cache offline; skip metadata-only stubs."""
    root = Path(repo_root) if repo_root is not None else default_repo_root()
    hf_dir = Path(hf_cache_dir) if hf_cache_dir is not None else default_hf_cache_dir()
    packs: List[Dict[str, Any]] = []
    seen_ids = set()

    models_dir = root / "models"
    if models_dir.is_dir():
        for gguf in sorted(models_dir.rglob("*.gguf")):
            rel_parts = gguf.relative_to(models_dir).parts
            if len(rel_parts) > 3:
                continue
            match = _GGUF_SPLIT_RE.match(gguf.name)
            if match and int(match.group(2)) > 1:
                continue
            try:
                kind, total_bytes = verify_pack_weights(gguf, expected_kind="gguf")
            except ModelsControlError:
                continue
            pack_id = "models/" + "/".join(rel_parts)
            if pack_id in seen_ids:
                continue
            seen_ids.add(pack_id)
            packs.append({
                "id": pack_id,
                "kind": kind,
                "path": str(gguf.resolve()),
                "size_gb": round(total_bytes / 1_000_000_000.0, 2),
                "verified_weights": True,
            })

    if hf_dir.is_dir():
        for entry in sorted(hf_dir.iterdir()):
            if not entry.is_dir() or not entry.name.startswith("models--"):
                continue
            raw_name = entry.name[len("models--"):]
            parts = raw_name.split("--", 1)
            repo_id = f"{parts[0]}/{parts[1]}" if len(parts) == 2 and all(parts) else raw_name
            snapshot = _resolve_hf_snapshot(entry)
            if snapshot is None:
                continue
            try:
                kind, total_bytes = verify_pack_weights(snapshot)
            except ModelsControlError:
                continue
            if repo_id in seen_ids:
                continue
            seen_ids.add(repo_id)
            packs.append({
                "id": repo_id,
                "kind": kind,
                "path": str(snapshot.resolve()),
                "size_gb": round(total_bytes / 1_000_000_000.0, 2),
                "verified_weights": True,
            })

    packs.sort(key=lambda item: (item["kind"], item["id"]))
    return packs


def _resolve_local_pack(
    pack_id: str,
    expected_kind: str,
    *,
    repo_root: Path,
    hf_cache_dir: Path,
) -> Tuple[str, Path]:
    """Resolve and verify an offline local pack (never downloads from network)."""
    cleaned = str(pack_id or "").strip()
    if not cleaned:
        raise ModelsControlError("bad_request", "pack_id is required.")

    candidate_path = Path(cleaned).expanduser()
    if candidate_path.is_absolute():
        resolved = candidate_path.resolve()
        allowed_roots = [
            (repo_root / "models").resolve(),
            hf_cache_dir.resolve(),
        ]
        if not any(resolved == root or root in resolved.parents for root in allowed_roots):
            raise ModelsControlError(
                "forbidden_pack_path",
                "Local model pack paths must stay under models/ or the Hugging Face cache.",
            )
        verify_pack_weights(resolved, expected_kind=expected_kind)
        return str(resolved), resolved

    if cleaned.startswith("models/"):
        rel_path = (repo_root / cleaned).resolve()
        models_root = (repo_root / "models").resolve()
        if models_root not in rel_path.parents:
            raise ModelsControlError("forbidden_pack_path", "Invalid pack path outside models/.")
        verify_pack_weights(rel_path, expected_kind=expected_kind)
        return str(rel_path), rel_path

    if "/" in cleaned and ".." not in cleaned:
        org, repo = cleaned.split("/", 1)
        hf_entry = hf_cache_dir / f"models--{org}--{repo}"
        snapshot = _resolve_hf_snapshot(hf_entry)
        if snapshot is None:
            raise ModelsControlError(
                "pack_not_found",
                f"Model {cleaned!r} is not present in the local offline cache (auto-download is disabled).",
            )
        verify_pack_weights(snapshot, expected_kind=expected_kind)
        if expected_kind == "gguf":
            ggufs = sorted(
                p for p in snapshot.rglob("*")
                if p.is_file() and p.name.lower().endswith(".gguf") and _is_gguf_file(p)
            )
            preferred = [
                p for p in ggufs
                if not (match := _GGUF_SPLIT_RE.match(p.name)) or int(match.group(2)) == 1
            ]
            chosen = preferred or ggufs
            if not chosen:
                raise ModelsControlError("metadata_only_stub", t("models.stub_rejected"))
            return str(chosen[0].resolve()), chosen[0].resolve()
        return cleaned, snapshot

    raise ModelsControlError(
        "pack_not_found",
        f"Unknown local model pack {cleaned!r}. Download weights explicitly first.",
    )


def _discover_remote_device_names(repo_root: Path) -> set[str]:
    """Collect configured Linux deploy device names from ``deploy/hosts/*/install.json``."""
    devices: set[str] = set()
    hosts_dir = repo_root / "deploy" / "hosts"
    if not hosts_dir.is_dir():
        return devices
    for manifest in sorted(hosts_dir.glob("*/install.json")):
        try:
            data = json.loads(manifest.read_text(encoding="utf-8"))
        except (OSError, ValueError):
            continue
        if isinstance(data, dict):
            device = str(data.get("device") or "").strip()
            if device:
                devices.add(device)
    return devices


def _discover_remote_port_devices(repo_root: Path) -> Dict[int, str]:
    """Map documented remote worker ports to deploy device names from install.json."""
    mapping: Dict[int, str] = {}
    hosts_dir = repo_root / "deploy" / "hosts"
    if not hosts_dir.is_dir():
        return mapping
    for manifest in sorted(hosts_dir.glob("*/install.json")):
        try:
            data = json.loads(manifest.read_text(encoding="utf-8"))
        except (OSError, ValueError):
            continue
        if not isinstance(data, dict):
            continue
        device = str(data.get("device") or "").strip()
        if not device:
            continue
        probe = str(data.get("probe") or "")
        for port_match in re.findall(r":(\d{2,5})/", probe):
            mapping.setdefault(int(port_match), device)
        profiles_dir = data.get("worker_profiles_dir")
        if isinstance(profiles_dir, str) and profiles_dir:
            wdir = repo_root / profiles_dir
            if wdir.is_dir():
                for wfile in sorted(wdir.glob("*.json")):
                    try:
                        wdata = json.loads(wfile.read_text(encoding="utf-8"))
                    except (OSError, ValueError):
                        continue
                    port = wdata.get("port") if isinstance(wdata, dict) else None
                    if isinstance(port, int) and 1 <= port <= 65535:
                        mapping.setdefault(port, device)
    return mapping


def _read_plist_worker_state(plist_path: Path, spec: Mapping[str, Any]) -> Dict[str, Any]:
    installed = plist_path.is_file()
    active_pack = ""
    active_alias = ""
    max_kv_size = int(spec["default_kv"])
    if installed:
        try:
            data = plistlib.loads(plist_path.read_bytes())
            args = data.get("ProgramArguments") or []
            if isinstance(args, list):
                def _arg(*flags: str) -> str:
                    for flag in flags:
                        if flag in args:
                            idx = args.index(flag)
                            if idx + 1 < len(args) and isinstance(args[idx + 1], str):
                                return args[idx + 1]
                    return ""
                active_pack = _arg("--model", "-m")
                active_alias = _arg("--model-name", "--alias") or active_pack
                raw_kv = _arg("--max-kv-size", "--max-seq-length", "-c")
                if raw_kv:
                    try:
                        parsed_kv = int(raw_kv)
                        if parsed_kv > 0:
                            max_kv_size = parsed_kv
                    except ValueError:
                        pass
        except (OSError, ValueError, plistlib.InvalidFileException, ExpatError):
            pass
    return {
        "installed": installed,
        "active_pack": active_pack,
        "active_alias": active_alias,
        "max_kv_size": max_kv_size,
    }


def _passive_loopback_running(port: int, *, opener: Optional[Any] = None, timeout: float = 0.4) -> bool:
    """Read-only GET /healthz on a loopback on-demand proxy (never wakes backend)."""
    http = opener if opener is not None else local_opener()
    url = f"http://127.0.0.1:{port}/healthz"
    try:
        with http.open(url, timeout=timeout) as response:
            body = json.loads(response.read(8192).decode("utf-8", "replace"))
        return isinstance(body, dict) and body.get("backend_running") is True
    except (OSError, ValueError, urllib.error.URLError):
        return False


def _load_local_gate_env(env_path: Path) -> Tuple[Dict[str, str], Optional[gate_config.Settings]]:
    if not env_path.is_file():
        return {}, None
    try:
        raw_values = gate_config.read_env_file(str(env_path))
    except (OSError, ValueError, gate_config.ConfigError):
        return {}, None
    try:
        settings = gate_config.load(raw_values, network_path=env_path.with_name("network.json"))
    except (OSError, ValueError, gate_config.ConfigError):
        settings = None
    return raw_values, settings


def collect_inventory(
    *,
    gate_url: Optional[str] = None,
    env_path: Optional[Path] = None,
    config_path: Optional[Path] = None,
    effective_config: Optional[Mapping[str, Any]] = None,
    plist_dir: Optional[Path] = None,
    backup_dir: Optional[Path] = None,
    repo_root: Optional[Path] = None,
    hf_cache_dir: Optional[Path] = None,
    opener: Optional[Any] = None,
    timeout: float = 2.0,
) -> Dict[str, Any]:
    """Passive inventory snapshot of Powergate channels, config, and offline local packs.

    Never wakes on-demand workers and never calls ``/v1/models``.
    """
    resolved_gate = normalize_gate_url(gate_url)
    resolved_env = Path(env_path) if env_path is not None else default_gate_env_path()
    resolved_cfg_path = Path(config_path) if config_path is not None else default_config_path()
    resolved_plist_dir = Path(plist_dir) if plist_dir is not None else default_plist_dir()
    resolved_backup_dir = Path(backup_dir) if backup_dir is not None else default_backup_dir()
    resolved_root = Path(repo_root) if repo_root is not None else default_repo_root()

    power_payload: Optional[Dict[str, Any]] = None
    channels_payload: Optional[Dict[str, Any]] = None
    try:
        power_payload = fetch_gate_json(resolved_gate, "/power", timeout=timeout, opener=opener)
    except (OSError, ValueError, urllib.error.URLError):
        power_payload = None
    try:
        channels_payload = fetch_channels(resolved_gate, timeout=timeout, opener=opener)
    except (OSError, ValueError, urllib.error.URLError):
        channels_payload = None

    gate_reachable = isinstance(power_payload, dict) and isinstance(channels_payload, dict)
    gate_mode = str((power_payload or {}).get("mode") or "unknown")
    if gate_mode not in ("on", "off"):
        gate_mode = "unknown"
    src = power_source(power_payload) if isinstance(power_payload, dict) else "unknown"

    live_channels_raw = (channels_payload or {}).get("channels")
    live_channels = [c for c in live_channels_raw if isinstance(c, dict)] if isinstance(live_channels_raw, list) else []
    voice_busy = bool((channels_payload or {}).get("voice_busy"))
    any_inflight = any(int(c.get("inflight") or 0) > 0 for c in live_channels)
    busy = voice_busy or any_inflight
    busy_reason = (
        "voice_busy" if voice_busy else ("inflight_requests" if any_inflight else "")
    )

    raw_env, gate_settings = _load_local_gate_env(resolved_env)
    tiers = {
        "small": str(raw_env.get("MODEL_SMALL") or (gate_settings.models.get("small", "") if gate_settings else "")),
        "large": str(raw_env.get("MODEL_LARGE") or (gate_settings.models.get("large", "") if gate_settings else "")),
        "vision": str(raw_env.get("MODEL_VISION") or (gate_settings.vision_model if gate_settings else "")),
        "voice": str(
            raw_env.get("VOICE_ALIAS")
            or raw_env.get("MODEL_VOICE")
            or (gate_settings.voice_model if gate_settings else "")
        ),
    }

    if isinstance(effective_config, Mapping):
        user_cfg = dict(effective_config)
    else:
        try:
            user_cfg = load_user_config(resolved_cfg_path)
        except (ConfigError, OSError, ValueError):
            user_cfg = {}
    d_cfg = dossier_config(user_cfg if user_cfg else None)
    client_prefs = {
        "runtime_model": str((user_cfg.get("runtime") or {}).get("model") or "agent"),
        "dossier_swarm_model": str(d_cfg.get("swarm_model") or "swarm"),
    }

    remote_port_devices = _discover_remote_port_devices(resolved_root)
    known_remote_devices = _discover_remote_device_names(resolved_root)
    live_by_name = {str(c.get("name")): c for c in live_channels if c.get("name")}
    env_channels = gate_settings.channels if gate_settings else {}
    default_channel_name = (
        gate_settings.default_channel().name
        if gate_settings is not None
        else ""
    )
    ordered_names = sorted(set(live_by_name) | set(env_channels))

    channels_out: List[Dict[str, Any]] = []
    loopback_running_by_port: Dict[int, bool] = {}

    for name in ordered_names:
        live = live_by_name.get(name) or {}
        cfg_ch = env_channels.get(name)
        base = str(live.get("base") or (cfg_ch.base if cfg_ch else ""))
        parsed = urllib.parse.urlsplit(base)
        port = parsed.port
        capability = str(live.get("capability") or (cfg_ch.capability if cfg_ch else "unknown"))
        host_group = str(live.get("host_group") or (cfg_ch.physical_group if cfg_ch else "")).strip()
        io_host_group = str(live.get("io_host_group") or (cfg_ch.io_host_group if cfg_ch else "")).strip()
        is_local = (
            is_loopback_host(parsed.hostname)
            and host_group in ("", "local")
            and not (capability == "voice" and io_host_group not in ("", "local"))
        )
        local_service = PORT_TO_LOCAL_SERVICE.get(port, "") if (is_local and port is not None) else ""
        if is_local:
            remote_hint = ""
        else:
            logical_group = io_host_group if capability == "voice" else host_group
            dev = (
                logical_group
                if logical_group in known_remote_devices
                else remote_port_devices.get(port or 0, "")
            )
            remote_hint = (
                t("models.remote_deploy_device", device=dev)
                if dev
                else t("models.remote_deploy_generic")
            )

        raw_models = list(live.get("models") or [])
        if not raw_models and cfg_ch is not None:
            raw_models = list(cfg_ch.models)
            if gate_settings:
                for alias_m, (ch_n, upstream_m) in gate_settings.routes.items():
                    if ch_n == name and upstream_m not in raw_models:
                        raw_models.append(upstream_m)
        bare_models = sorted({_bare_model_name(name, str(m)) for m in raw_models if str(m).strip()})
        routes = [qualify_model(name, m) for m in bare_models]

        backend_running = live.get("backend_running")
        if not isinstance(backend_running, bool):
            backend_running = None
        if is_local and port is not None and isinstance(backend_running, bool):
            loopback_running_by_port[port] = backend_running

        enable_thinking = _extract_enable_thinking(cfg_ch.params if cfg_ch else None)
        max_inflight_raw = live.get("max_inflight")
        if max_inflight_raw is None and cfg_ch is not None and cfg_ch.max_inflight:
            max_inflight_raw = cfg_ch.max_inflight
        metadata_fields: Dict[str, str] = {}
        for field_name in ("family", "accelerator", "size_class"):
            raw_val = live.get(field_name)
            if not isinstance(raw_val, str) or not raw_val.strip():
                raw_val = getattr(cfg_ch, field_name, "") if cfg_ch is not None else ""
            cleaned_val = str(raw_val or "").strip()
            if cleaned_val:
                metadata_fields[field_name] = cleaned_val

        is_default = (
            bool(live["default"])
            if isinstance(live.get("default"), bool)
            else (name == default_channel_name if default_channel_name else False)
        )

        channels_out.append({
            "name": name,
            "capability": capability,
            "energy_class": str(live.get("energy_class") or (cfg_ch.energy_class if cfg_ch else "unknown")),
            "host_group": host_group,
            "io_host_group": io_host_group,
            "default": is_default,
            "base": base,
            "models": bare_models,
            "routes": routes,
            "draw_w": float(live.get("draw_w") if live.get("draw_w") is not None else (cfg_ch.draw_w if cfg_ch else 0.0)),
            "context_window": int(live.get("context_window") or (cfg_ch.context_window if cfg_ch else 0)),
            "max_inflight": int(max_inflight_raw) if isinstance(max_inflight_raw, int) and max_inflight_raw > 0 else None,
            "inflight": int(live.get("inflight") or 0),
            "on_demand": bool(live.get("on_demand") if "on_demand" in live else (cfg_ch.on_demand if cfg_ch else False)),
            "text_only": bool(live.get("text_only") if "text_only" in live else (cfg_ch.text_only if cfg_ch else False)),
            "backend_running": backend_running,
            "energy": live.get("energy") if isinstance(live.get("energy"), dict) else None,
            "circuit_open": bool(live.get("circuit_open", False)),
            "latency_ms": float(live["latency_ms"]) if isinstance(live.get("latency_ms"), (int, float)) else None,
            "enable_thinking": enable_thinking,
            "local_worker_service": local_service,
            "remote_deploy_hint": remote_hint,
            **metadata_fields,
        })

    aliases_out: Dict[str, List[Dict[str, Any]]] = {}
    if gate_settings is not None:
        for alias_name, alias_obj in sorted(gate_settings.model_aliases.items()):
            aliases_out[alias_name] = [_serialize_pool_member(m) for m in alias_obj.members]
        if "swarm" not in aliases_out:
            swarm_members = gate_settings.swarm_members()
            if swarm_members:
                aliases_out["swarm"] = [_serialize_pool_member(m) for m in swarm_members]
    elif isinstance((channels_payload or {}).get("swarm"), dict):
        members = (channels_payload["swarm"]).get("members") or []
        if isinstance(members, list) and members:
            aliases_out["swarm"] = [
                {"model": str(m).strip(), "quality_rank": idx, "role": "text", "text_only": False}
                for idx, m in enumerate(members)
                if isinstance(m, str) and m.strip()
            ]

    local_workers: List[Dict[str, Any]] = []
    rollback_available: Dict[str, bool] = {
        "gate": _gate_env_backup_path(resolved_env).is_file(),
    }
    for service_name, spec in SWAPPABLE_WORKERS.items():
        active_label, plist_path = _resolve_worker_plist_and_label(spec, resolved_plist_dir)
        plist_info = _read_plist_worker_state(plist_path, spec)
        port = int(spec["port"])
        if port in loopback_running_by_port:
            running = loopback_running_by_port[port]
        elif plist_info["installed"]:
            running = _passive_loopback_running(port, opener=opener)
        else:
            running = False
        has_bak = _find_worker_backup(spec, resolved_backup_dir, active_label) is not None
        rollback_available[service_name] = has_bak
        local_workers.append({
            "service": service_name,
            "label": active_label,
            "display_name": spec["display_name"],
            "port": port,
            "kind": spec["kind"],
            "active_pack": plist_info["active_pack"],
            "active_alias": plist_info["active_alias"],
            "max_kv_size": plist_info["max_kv_size"],
            "installed": plist_info["installed"],
            "running": running,
            "rollback_available": has_bak,
        })

    local_packs = discover_local_packs(repo_root=resolved_root, hf_cache_dir=hf_cache_dir)

    gate_label = f"Powergate {gate_mode}" if gate_reachable else "Powergate offline"
    busy_tag = f" · busy ({busy_reason})" if busy else ""
    summary = (
        f"{gate_label} ({src}){busy_tag} · {len(channels_out)} channels · "
        f"{len(local_packs)} verified local packs · "
        f"Small: {tiers['small'] or '-'} · Large: {tiers['large'] or '-'}"
    )

    return {
        "gate_reachable": gate_reachable,
        "gate_mode": gate_mode,
        "power_source": src,
        "busy": busy,
        "busy_reason": busy_reason,
        "tiers": tiers,
        "client_prefs": client_prefs,
        "channels": channels_out,
        "aliases": aliases_out,
        "local_workers": local_workers,
        "local_packs": local_packs,
        "rollback_available": rollback_available,
        "summary": summary,
    }
