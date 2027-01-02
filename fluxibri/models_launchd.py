"""Safe Powergate routing updates, local Mac LaunchAgent swaps, unloads, and rollback."""

from __future__ import annotations

import json
import os
from pathlib import Path
import plistlib
import re
import shutil
import subprocess
import time
from typing import Any, Callable, Dict, List, Mapping, Optional
import urllib.error
import urllib.parse
import urllib.request
from xml.parsers.expat import ExpatError
from xml.sax.saxutils import escape as xml_escape

from . import gate_config
from .config import (
    ConfigError,
    default_path as default_config_path,
    repo_root as default_repo_root,
    save_client_route_prefs,
    validate_client_route_prefs,
)
from .gate_http import (
    fetch_channels,
    is_loopback_host,
    local_opener,
    normalize_gate_url,
)
from .models_common import (
    ALLOWLISTED_UNLOAD_PORTS,
    GATE_LABEL,
    LOCAL_SERVICE_PORTS,
    SWAPPABLE_WORKERS,
    ModelsControlError,
    _atomic_write_text,
    _canonical_service_name,
    _env_with_values,
    _find_worker_backup,
    _gate_env_backup_path,
    _gate_env_lock,
    _plist_backup_path,
    _resolve_worker_plist_and_label,
    _sanitize_pool_member_input,
    default_backup_dir,
    default_gate_env_path,
    default_hf_cache_dir,
    default_plist_dir,
)
from .models_inventory import (
    _read_plist_worker_state,
    _resolve_local_pack,
    collect_inventory,
)
from .ui_strings import t


def _assert_gate_idle(gate_url: str, *, opener: Optional[Any] = None) -> None:
    try:
        payload = fetch_channels(gate_url, timeout=2.0, opener=opener)
    except (OSError, ValueError, urllib.error.URLError) as error:
        raise ModelsControlError("gate_unreachable", t("models.gate_unreachable")) from error
    if payload.get("voice_busy"):
        raise ModelsControlError("gate_busy", t("models.busy_voice"))
    if any(int(c.get("inflight") or 0) > 0 for c in (payload.get("channels") or []) if isinstance(c, dict)):
        raise ModelsControlError("gate_busy", t("models.busy_inflight"))


def _restart_powergate(
    gate_url: str,
    *,
    runner: Callable[..., Any] = subprocess.run,
    opener: Optional[Any] = None,
    sleeper: Callable[[float], None] = time.sleep,
    monotonic: Callable[[], float] = time.monotonic,
    wait_s: float = 10.0,
) -> bool:
    parsed = urllib.parse.urlsplit(gate_url)
    if not is_loopback_host(parsed.hostname):
        raise ModelsControlError("non_local_gate", "Only a local loopback Powergate can be restarted automatically.")
    uid = os.getuid()
    try:
        proc = runner(
            ["/bin/launchctl", "kickstart", "-k", f"gui/{uid}/{GATE_LABEL}"],
            capture_output=True,
            text=True,
            timeout=10,
            check=False,
        )
    except (OSError, subprocess.TimeoutExpired):
        return False
    if getattr(proc, "returncode", 1) != 0:
        return False
    deadline = monotonic() + wait_s
    while monotonic() < deadline:
        try:
            payload = fetch_channels(gate_url, timeout=1.5, opener=opener)
            if isinstance(payload.get("channels"), list) and payload["channels"]:
                return True
        except (OSError, ValueError, urllib.error.URLError):
            pass
        sleeper(0.25)
    return False


def _apply_channel_updates(
    channels_obj: Dict[str, Any],
    updates: Mapping[str, Any],
) -> None:
    allowed_fields = {"enable_thinking", "params", "draw_w", "max_inflight", "context_window", "text_only"}
    for ch_name, patch in updates.items():
        if ch_name not in channels_obj or not isinstance(channels_obj[ch_name], dict):
            raise ModelsControlError("unknown_channel", f"Unknown channel in channel_updates: {ch_name}")
        if not isinstance(patch, Mapping):
            raise ModelsControlError("bad_request", f"channel_updates[{ch_name}] must be an object.")
        unknown = sorted(set(patch) - allowed_fields)
        if unknown:
            raise ModelsControlError(
                "bad_request",
                f"Unsupported channel_updates key(s) for {ch_name}: {', '.join(unknown)}",
            )
        entry = channels_obj[ch_name]
        if "params" in patch:
            if not isinstance(patch["params"], Mapping):
                raise ModelsControlError("bad_request", f"{ch_name}.params must be an object.")
            entry["params"] = dict(patch["params"])
        if "enable_thinking" in patch:
            val = patch["enable_thinking"]
            if val is not None and type(val) is not bool:
                raise ModelsControlError("bad_request", f"{ch_name}.enable_thinking must be true, false, or null.")
            params = dict(entry.get("params") or {})
            kwargs = dict(params.get("chat_template_kwargs") or {})
            if val is None:
                kwargs.pop("enable_thinking", None)
                if kwargs:
                    params["chat_template_kwargs"] = kwargs
                else:
                    params.pop("chat_template_kwargs", None)
            else:
                kwargs["enable_thinking"] = val
                params["chat_template_kwargs"] = kwargs
            if params:
                entry["params"] = params
            else:
                entry.pop("params", None)
        for field in ("draw_w", "max_inflight", "context_window", "text_only"):
            if field in patch and patch[field] is not None:
                entry[field] = patch[field]


def save_and_apply_routing(
    *,
    tiers: Optional[Mapping[str, Any]] = None,
    aliases: Optional[Mapping[str, Any]] = None,
    channel_updates: Optional[Mapping[str, Any]] = None,
    client_prefs: Optional[Mapping[str, Any]] = None,
    apply: bool = True,
    gate_url: Optional[str] = None,
    env_path: Optional[Path] = None,
    config_path: Optional[Path] = None,
    plist_dir: Optional[Path] = None,
    backup_dir: Optional[Path] = None,
    repo_root: Optional[Path] = None,
    hf_cache_dir: Optional[Path] = None,
    opener: Optional[Any] = None,
    runner: Callable[..., Any] = subprocess.run,
    sleeper: Callable[[float], None] = time.sleep,
    monotonic: Callable[[], float] = time.monotonic,
) -> Dict[str, Any]:
    """Validate, back up, save, and optionally apply routing changes to Powergate."""
    resolved_gate = normalize_gate_url(gate_url)
    resolved_env = Path(env_path) if env_path is not None else default_gate_env_path()
    resolved_cfg = Path(config_path) if config_path is not None else default_config_path()

    if client_prefs:
        try:
            validate_client_route_prefs(client_prefs, path=resolved_cfg)
        except (ConfigError, OSError, ValueError) as error:
            raise ModelsControlError("config_error", str(error)) from error

    gate_changed = bool(tiers or aliases is not None or channel_updates)
    applied = False
    rolled_back = False
    warning = ""

    if gate_changed:
        with _gate_env_lock(resolved_env):
            if not resolved_env.is_file():
                raise ModelsControlError("env_missing", f"Powergate environment file not found: {resolved_env}")
            try:
                original_text = resolved_env.read_text(encoding="utf-8")
                values = gate_config.read_env_file(str(resolved_env))
            except (OSError, ValueError, gate_config.ConfigError) as error:
                raise ModelsControlError("env_invalid", f"Cannot read Powergate config: {error}") from error

            updates: Dict[str, str] = {}
            if tiers:
                tier_map = {
                    "small": "MODEL_SMALL",
                    "large": "MODEL_LARGE",
                    "vision": "MODEL_VISION",
                    "voice": "VOICE_ALIAS",
                }
                unknown_tiers = sorted(set(tiers) - set(tier_map))
                if unknown_tiers:
                    raise ModelsControlError("bad_request", f"Unknown tier(s): {', '.join(unknown_tiers)}")
                for tier_key, env_key in tier_map.items():
                    if tier_key in tiers and tiers[tier_key] is not None:
                        val = str(tiers[tier_key]).strip()
                        if val:
                            updates[env_key] = val

            if channel_updates:
                raw_channels = values.get("CHANNELS_JSON", "").strip()
                if not raw_channels:
                    raise ModelsControlError("env_invalid", "CHANNELS_JSON is empty in powergate.env.")
                try:
                    channels_obj = json.loads(raw_channels)
                except ValueError as error:
                    raise ModelsControlError("env_invalid", f"CHANNELS_JSON is invalid JSON: {error}") from error
                if not isinstance(channels_obj, dict):
                    raise ModelsControlError("env_invalid", "CHANNELS_JSON must be a JSON object.")
                _apply_channel_updates(channels_obj, channel_updates)
                updates["CHANNELS_JSON"] = json.dumps(channels_obj, ensure_ascii=False, separators=(",", ":"))

            if aliases is not None:
                if not isinstance(aliases, Mapping):
                    raise ModelsControlError("bad_request", "aliases must be an object mapping alias names to member lists.")
                raw_pools = values.get("MODEL_POOLS_JSON", "").strip()
                try:
                    pools_obj = json.loads(raw_pools) if raw_pools else {}
                except ValueError as error:
                    raise ModelsControlError("env_invalid", f"MODEL_POOLS_JSON is invalid JSON: {error}") from error
                if not isinstance(pools_obj, dict):
                    raise ModelsControlError("env_invalid", "MODEL_POOLS_JSON must be a JSON object.")
                cleaned_aliases: Dict[str, Any] = {}
                for name, members in aliases.items():
                    if not isinstance(name, str) or not name.strip() or not isinstance(members, list):
                        raise ModelsControlError("bad_request", f"Alias {name!r} must map to a member list.")
                    alias_key = name.strip()
                    cleaned_aliases[alias_key] = [
                        _sanitize_pool_member_input(item, alias_key) for item in members
                    ]
                if cleaned_aliases:
                    pools_obj["aliases"] = cleaned_aliases
                    raw_ch_str = updates.get("CHANNELS_JSON") or values.get("CHANNELS_JSON", "").strip()
                    if raw_ch_str:
                        try:
                            ch_map = json.loads(raw_ch_str)
                        except ValueError:
                            ch_map = None
                        if isinstance(ch_map, dict):
                            changed_ch = False
                            for members in cleaned_aliases.values():
                                for item in members:
                                    mod = item.get("model", "") if isinstance(item, Mapping) else ""
                                    ch_n, sep, bare = str(mod).partition(":")
                                    if sep and bare and ch_n in ch_map and isinstance(ch_map[ch_n], dict):
                                        cur_models = list(ch_map[ch_n].get("models") or [])
                                        if bare not in cur_models and ch_map[ch_n].get("capability") == "text":
                                            cur_models.append(bare)
                                            ch_map[ch_n]["models"] = cur_models
                                            changed_ch = True
                            if changed_ch:
                                updates["CHANNELS_JSON"] = json.dumps(ch_map, ensure_ascii=False, separators=(",", ":"))
                else:
                    pools_obj.pop("aliases", None)
                updates["MODEL_POOLS_JSON"] = json.dumps(pools_obj, ensure_ascii=False, separators=(",", ":")) if pools_obj else ""

            candidate_values = {**values, **updates}
            try:
                gate_config.load(candidate_values, network_path=resolved_env.with_name("network.json"))
            except (ValueError, gate_config.ConfigError) as error:
                raise ModelsControlError("invalid_gate_config", f"Powergate rejected the updated configuration: {error}") from error

            if apply:
                _assert_gate_idle(resolved_gate, opener=opener)

            backup_path = _gate_env_backup_path(resolved_env)
            _atomic_write_text(backup_path, original_text, mode=0o600)
            rendered = _env_with_values(original_text, updates)
            _atomic_write_text(resolved_env, rendered, mode=0o600)

            if apply:
                restarted = _restart_powergate(
                    resolved_gate,
                    runner=runner,
                    opener=opener,
                    sleeper=sleeper,
                    monotonic=monotonic,
                )
                if not restarted:
                    _atomic_write_text(resolved_env, original_text, mode=0o600)
                    _restart_powergate(
                        resolved_gate,
                        runner=runner,
                        opener=opener,
                        sleeper=sleeper,
                        monotonic=monotonic,
                    )
                    rolled_back = True
                    warning = "Powergate did not become ready after applying routing; previous powergate.env was restored."
                else:
                    applied = True
                    warning = t("models.restart_ledger_warning")
            else:
                warning = "Saved to powergate.env; restart Powergate to apply."

    if client_prefs and not rolled_back:
        try:
            save_client_route_prefs(client_prefs, path=resolved_cfg)
        except (ConfigError, OSError, ValueError) as error:
            raise ModelsControlError("config_error", str(error)) from error

    inventory = collect_inventory(
        gate_url=resolved_gate,
        env_path=resolved_env,
        config_path=resolved_cfg,
        plist_dir=plist_dir,
        backup_dir=backup_dir,
        repo_root=repo_root,
        hf_cache_dir=hf_cache_dir,
        opener=opener,
    )
    return {
        "ok": not rolled_back,
        "applied": applied,
        "rolled_back": rolled_back,
        "warning": warning,
        "inventory": inventory,
    }


def unload_local_worker(
    *,
    service: Optional[str] = None,
    port: Optional[int] = None,
    gate_url: Optional[str] = None,
    env_path: Optional[Path] = None,
    config_path: Optional[Path] = None,
    plist_dir: Optional[Path] = None,
    backup_dir: Optional[Path] = None,
    repo_root: Optional[Path] = None,
    hf_cache_dir: Optional[Path] = None,
    opener: Optional[Any] = None,
    include_inventory: bool = True,
) -> Dict[str, Any]:
    """Unload an idle local Mac on-demand worker via loopback POST /_fluxibri/unload."""
    target_port: Optional[int] = None
    if service:
        key = _canonical_service_name(service)
        if key not in LOCAL_SERVICE_PORTS:
            raise ModelsControlError(
                "invalid_service",
                f"Unknown local worker service: {key} (allowed: {', '.join(sorted(LOCAL_SERVICE_PORTS))})",
            )
        target_port = LOCAL_SERVICE_PORTS[key]
    if port is not None:
        if type(port) is not int or port not in ALLOWLISTED_UNLOAD_PORTS:
            raise ModelsControlError(
                "forbidden_port",
                f"Port {port!r} is not an allowlisted local Mac worker port.",
            )
        if target_port is not None and target_port != port:
            raise ModelsControlError("bad_request", "service and port refer to different local workers.")
        target_port = port
    if target_port is None:
        raise ModelsControlError("bad_request", "Specify service or port to unload.")

    http = opener if opener is not None else local_opener()
    url = f"http://127.0.0.1:{target_port}/_fluxibri/unload"
    req = urllib.request.Request(url, data=b"", method="POST")
    ok = False
    unloaded = False
    status_label = "error"
    detail = ""
    try:
        with http.open(req, timeout=10.0) as response:
            body = json.loads(response.read(8192).decode("utf-8", "replace") or "{}")
            ok = True
            unloaded = True
            status_label = str(body.get("status") or "unloaded")
            detail = f"Unloaded local worker on 127.0.0.1:{target_port}."
    except urllib.error.HTTPError as error:
        raw = error.read(8192)
        try:
            body = json.loads(raw.decode("utf-8", "replace") or "{}")
        except ValueError:
            body = {}
        if error.code == 409:
            ok = False
            unloaded = False
            status_label = "busy"
            detail = f"Worker on 127.0.0.1:{target_port} is busy (HTTP 409); wait until idle."
        else:
            ok = False
            status_label = f"http_{error.code}"
            detail = str((body.get("error") or {}).get("message") or f"Worker returned HTTP {error.code}.")
    except (OSError, urllib.error.URLError) as error:
        ok = True
        unloaded = False
        status_label = "stopped"
        detail = f"Local worker proxy on 127.0.0.1:{target_port} is not running ({error})."

    out: Dict[str, Any] = {
        "ok": ok,
        "unloaded": unloaded,
        "status": status_label,
        "detail": detail,
    }
    if include_inventory:
        out["inventory"] = collect_inventory(
            gate_url=gate_url,
            env_path=env_path,
            config_path=config_path,
            plist_dir=plist_dir,
            backup_dir=backup_dir,
            repo_root=repo_root,
            hf_cache_dir=hf_cache_dir,
            opener=opener,
        )
    return out


def _render_local_worker_plist(
    service: str,
    *,
    pack_value: str,
    alias: str,
    max_kv_size: int,
    existing_plist: Path,
    repo_root: Path,
    label_override: Optional[str] = None,
) -> str:
    service = _canonical_service_name(service)
    spec = SWAPPABLE_WORKERS[service]
    active_label = label_override or spec["label"]
    template_path = repo_root / spec["template"]
    if not template_path.is_file():
        raise ModelsControlError("template_missing", f"Worker template missing: {template_path}")

    existing_args: List[str] = []
    existing_env: Dict[str, str] = {}
    if existing_plist.is_file():
        try:
            parsed = plistlib.loads(existing_plist.read_bytes())
            if isinstance(parsed.get("ProgramArguments"), list):
                existing_args = [str(a) for a in parsed["ProgramArguments"]]
            if isinstance(parsed.get("EnvironmentVariables"), dict):
                existing_env = {str(k): str(v) for k, v in parsed["EnvironmentVariables"].items()}
        except (OSError, ValueError, plistlib.InvalidFileException, ExpatError):
            pass

    def _keep(flag: str, fallback: str) -> str:
        if flag in existing_args:
            idx = existing_args.index(flag)
            if idx + 1 < len(existing_args):
                return existing_args[idx + 1]
        return fallback

    proxy_bin = str(repo_root / "build/cargo.noindex/release/fluxibri-on-demand")
    if existing_args and Path(existing_args[0]).is_absolute():
        proxy_bin = existing_args[0]
    idle_seconds = _keep("--idle-seconds", "900")
    log_path = str(Path.home() / "Library" / "Logs" / spec["log_name"])
    compile_loc = existing_env.get(
        "UNSLOTH_COMPILE_LOCATION",
        str(Path.home() / ".cache" / "fluxibri" / "unsloth-compiled"),
    )

    if service == "vision":
        replacements = {
            "@LABEL@": active_label,
            "@PROXY_BIN@": proxy_bin,
            "@PORT@": str(spec["port"]),
            "@BACKEND_PORT@": str(spec["backend_port"]),
            "@IDLE_SECONDS@": idle_seconds,
            "@PYTHON@": str(repo_root / "workers/unsloth-text/.venv/bin/python"),
            "@SERVER@": str(repo_root / "workers/unsloth-text/server.py"),
            "@MODEL@": pack_value,
            "@MODEL_NAME@": alias,
            "@MAX_KV_SIZE@": str(max_kv_size),
            "@PREFILL_STEP_SIZE@": _keep("--prefill-step-size", existing_env.get("PREFILL_STEP_SIZE", "512")),
            "@HF_OFFLINE@": "1",
            "@COMPILE_LOCATION@": compile_loc,
            "@WORKDIR@": str(repo_root / "workers/unsloth-text"),
            "@LOG@": log_path,
        }
    elif service == "code":
        llama_bin = shutil.which("llama-server") or "/opt/homebrew/bin/llama-server"
        if "--" in existing_args:
            dash_idx = existing_args.index("--")
            if dash_idx + 1 < len(existing_args):
                llama_bin = existing_args[dash_idx + 1]
        replacements = {
            "@LABEL@": active_label,
            "@PROXY_BIN@": proxy_bin,
            "@PORT@": str(spec["port"]),
            "@BACKEND_PORT@": str(spec["backend_port"]),
            "@IDLE_SECONDS@": idle_seconds,
            "@LLAMA_SERVER@": llama_bin,
            "@MODEL@": pack_value,
            "@ALIAS@": alias,
            "@CTX@": str(max_kv_size),
            "@SLOTS@": _keep("-np", "2"),
            "@WORKDIR@": str(repo_root),
            "@LOG@": log_path,
        }
    else:  # unsloth pilot (:8099)
        replacements = {
            "@LABEL@": active_label,
            "@PROXY_BIN@": proxy_bin,
            "@PORT@": str(spec["port"]),
            "@BACKEND_PORT@": str(spec["backend_port"]),
            "@IDLE_SECONDS@": idle_seconds,
            "@START_TIMEOUT@": _keep("--start-timeout", "300"),
            "@WORKER_PYTHON@": str(repo_root / "workers/unsloth-text/.venv/bin/python"),
            "@WORKER_SERVER@": str(repo_root / "workers/unsloth-text/server.py"),
            "@MODEL@": pack_value,
            "@MODEL_NAME@": alias,
            "@MAX_SEQ_LENGTH@": str(max_kv_size),
            "@MAX_REQUEST_BYTES@": _keep("--max-request-bytes", "8388608"),
            "@MAX_OUTPUT_TOKENS@": _keep("--max-output-tokens", "8192"),
            "@COMPILE_LOCATION@": compile_loc,
            "@WORKDIR@": str(repo_root / "workers/unsloth-text"),
            "@LOG@": log_path,
        }

    text = template_path.read_text(encoding="utf-8")
    for token, value in replacements.items():
        text = text.replace(token, xml_escape(value))
    plistlib.loads(text.encode("utf-8"))
    return text


def _bootstrap_local_agent(
    label: str,
    plist_path: Path,
    port: int,
    *,
    runner: Callable[..., Any] = subprocess.run,
    opener: Optional[Any] = None,
    sleeper: Callable[[float], None] = time.sleep,
    monotonic: Callable[[], float] = time.monotonic,
    wait_s: float = 20.0,
) -> bool:
    uid = os.getuid()
    job = f"gui/{uid}/{label}"
    runner(["/bin/launchctl", "bootout", job], capture_output=True, text=True, timeout=10, check=False)
    unload_deadline = monotonic() + 5.0
    while monotonic() < unload_deadline:
        probe = runner(["/bin/launchctl", "print", job], capture_output=True, text=True, timeout=5, check=False)
        if getattr(probe, "returncode", 1) != 0:
            break
        sleeper(0.25)
    runner(["/bin/launchctl", "enable", job], capture_output=True, text=True, timeout=10, check=False)
    booted = False
    for attempt in range(4):
        res = runner(
            ["/bin/launchctl", "bootstrap", f"gui/{uid}", str(plist_path)],
            capture_output=True,
            text=True,
            timeout=10,
            check=False,
        )
        if getattr(res, "returncode", 1) == 0:
            booted = True
            break
        sleeper(0.4 + attempt * 0.2)
    if not booted:
        return False
    http = opener if opener is not None else local_opener()
    ready_deadline = monotonic() + wait_s
    while monotonic() < ready_deadline:
        try:
            with http.open(f"http://127.0.0.1:{port}/healthz", timeout=1.5) as response:
                if getattr(response, "status", 200) == 200:
                    return True
        except (OSError, urllib.error.URLError):
            pass
        sleeper(0.3)
    return False


def swap_local_worker(
    *,
    service: str,
    pack_id: str,
    alias: str = "",
    max_kv_size: Optional[int] = None,
    update_gate_routing: bool = False,
    confirm: bool = False,
    gate_url: Optional[str] = None,
    env_path: Optional[Path] = None,
    config_path: Optional[Path] = None,
    plist_dir: Optional[Path] = None,
    backup_dir: Optional[Path] = None,
    repo_root: Optional[Path] = None,
    hf_cache_dir: Optional[Path] = None,
    opener: Optional[Any] = None,
    runner: Callable[..., Any] = subprocess.run,
    sleeper: Callable[[float], None] = time.sleep,
    monotonic: Callable[[], float] = time.monotonic,
) -> Dict[str, Any]:
    """Safely hot-swap the local Mac model pack with drain, backup, verify, and rollback."""
    if confirm is not True:
        raise ModelsControlError("confirmation_required", t("models.confirm_required"))
    service = _canonical_service_name(service)
    if service not in SWAPPABLE_WORKERS:
        allowed = ", ".join(SWAPPABLE_WORKERS)
        raise ModelsControlError(
            "invalid_service",
            f"Unsupported local worker service: {service!r} (expected one of: {allowed}).",
        )

    spec = SWAPPABLE_WORKERS[service]
    resolved_gate = normalize_gate_url(gate_url)
    resolved_env = Path(env_path) if env_path is not None else default_gate_env_path()
    resolved_cfg = Path(config_path) if config_path is not None else default_config_path()
    resolved_plist_dir = Path(plist_dir) if plist_dir is not None else default_plist_dir()
    resolved_backup_dir = Path(backup_dir) if backup_dir is not None else default_backup_dir()
    resolved_root = Path(repo_root) if repo_root is not None else default_repo_root()
    resolved_hf = Path(hf_cache_dir) if hf_cache_dir is not None else default_hf_cache_dir()

    pack_arg, pack_path = _resolve_local_pack(
        pack_id,
        spec["kind"],
        repo_root=resolved_root,
        hf_cache_dir=resolved_hf,
    )
    resolved_alias = str(alias or "").strip() or (
        pack_id if spec["kind"] == "mlx" else pack_path.stem
    )
    if not re.fullmatch(r"[\w./:-]{1,128}", resolved_alias, re.ASCII):
        raise ModelsControlError("bad_request", "alias contains unsupported characters.")

    kv_tokens = int(spec["default_kv"]) if max_kv_size is None else max_kv_size
    if type(kv_tokens) is not int or not 512 <= kv_tokens <= 262144:
        raise ModelsControlError("bad_request", "max_kv_size must be an integer in 512..262144.")

    # Drain target worker + heavy Mac peers (16 GB unified memory ceiling!).
    for port in (int(spec["port"]), *spec["peer_ports"]):
        unload_res = unload_local_worker(
            port=port,
            gate_url=resolved_gate,
            opener=opener,
            include_inventory=False,
        )
        if not unload_res.get("ok"):
            raise ModelsControlError(
                "peer_busy",
                f"{t('models.peer_busy')} ({unload_res.get('detail')})",
            )

    active_label, plist_path = _resolve_worker_plist_and_label(spec, resolved_plist_dir)
    plist_bak = _plist_backup_path(resolved_backup_dir, active_label)
    prior_plist_text = plist_path.read_text(encoding="utf-8") if plist_path.is_file() else None
    prior_alias = _read_plist_worker_state(plist_path, spec)["active_alias"] if prior_plist_text else ""

    if prior_plist_text is not None:
        _atomic_write_text(plist_bak, prior_plist_text, mode=0o600)

    def _current_inventory() -> Dict[str, Any]:
        return collect_inventory(
            gate_url=resolved_gate,
            env_path=resolved_env,
            config_path=resolved_cfg,
            plist_dir=resolved_plist_dir,
            backup_dir=resolved_backup_dir,
            repo_root=resolved_root,
            hf_cache_dir=resolved_hf,
            opener=opener,
        )

    def _restore_prior_plist() -> bool:
        if prior_plist_text is None:
            return False
        _atomic_write_text(plist_path, prior_plist_text, mode=0o644)
        _bootstrap_local_agent(
            active_label,
            plist_path,
            int(spec["port"]),
            runner=runner,
            opener=opener,
            sleeper=sleeper,
            monotonic=monotonic,
        )
        return True

    rendered_plist = _render_local_worker_plist(
        service,
        pack_value=pack_arg,
        alias=resolved_alias,
        max_kv_size=kv_tokens,
        existing_plist=plist_path,
        repo_root=resolved_root,
        label_override=active_label,
    )
    _atomic_write_text(plist_path, rendered_plist, mode=0o644)

    ready = _bootstrap_local_agent(
        active_label,
        plist_path,
        int(spec["port"]),
        runner=runner,
        opener=opener,
        sleeper=sleeper,
        monotonic=monotonic,
    )

    if not ready:
        rolled_back = _restore_prior_plist()
        return {
            "ok": False,
            "swapped": False,
            "rolled_back": rolled_back,
            "detail": (
                f"Worker {service} failed readiness check after swap; previous plist was restored."
                if rolled_back
                else f"Worker {service} failed readiness check after swap."
            ),
            "inventory": _current_inventory(),
        }

    detail = f"Swapped local worker {service} (:{spec['port']}) to {resolved_alias}."
    rolled_back = False
    if update_gate_routing and resolved_env.is_file():
        try:
            _update_gate_for_local_swap(
                service=service,
                port=int(spec["port"]),
                old_alias=prior_alias,
                new_alias=resolved_alias,
                max_kv_size=kv_tokens,
                gate_url=resolved_gate,
                env_path=resolved_env,
                opener=opener,
                runner=runner,
                sleeper=sleeper,
                monotonic=monotonic,
            )
            detail += " Updated Powergate routing."
        except ModelsControlError as error:
            rolled_back = _restore_prior_plist()
            return {
                "ok": False,
                "swapped": False,
                "rolled_back": rolled_back,
                "detail": f"Powergate routing update failed ({error}); restored previous state.",
                "inventory": _current_inventory(),
            }

    return {
        "ok": True,
        "swapped": True,
        "rolled_back": rolled_back,
        "detail": detail,
        "inventory": _current_inventory(),
    }


def _update_gate_for_local_swap(
    *,
    service: str,
    port: int,
    old_alias: str,
    new_alias: str,
    max_kv_size: int,
    gate_url: str,
    env_path: Path,
    opener: Optional[Any],
    runner: Callable[..., Any],
    sleeper: Callable[[float], None],
    monotonic: Callable[[], float],
) -> None:
    with _gate_env_lock(env_path):
        _update_gate_for_local_swap_locked(
            service=service,
            port=port,
            old_alias=old_alias,
            new_alias=new_alias,
            max_kv_size=max_kv_size,
            gate_url=gate_url,
            env_path=env_path,
            opener=opener,
            runner=runner,
            sleeper=sleeper,
            monotonic=monotonic,
        )


def _update_gate_for_local_swap_locked(
    *,
    service: str,
    port: int,
    old_alias: str,
    new_alias: str,
    max_kv_size: int,
    gate_url: str,
    env_path: Path,
    opener: Optional[Any],
    runner: Callable[..., Any],
    sleeper: Callable[[float], None],
    monotonic: Callable[[], float],
) -> None:
    original_text = env_path.read_text(encoding="utf-8")
    values = gate_config.read_env_file(str(env_path))
    raw_channels = values.get("CHANNELS_JSON", "").strip()
    if not raw_channels:
        return
    channels_obj = json.loads(raw_channels)
    if not isinstance(channels_obj, dict):
        return
    updates: Dict[str, str] = {}
    matched_channels = []
    for ch_name, entry in channels_obj.items():
        if not isinstance(entry, dict):
            continue
        parsed = urllib.parse.urlsplit(str(entry.get("base") or ""))
        entry_host_group = str(entry.get("host_group") or "").strip()
        if (
            is_loopback_host(parsed.hostname)
            and entry_host_group in ("", "local")
            and parsed.port == port
        ):
            matched_channels.append(ch_name)
            models = list(entry.get("models") or [])
            if models:
                models = [new_alias if m == old_alias else m for m in models]
                if new_alias not in models:
                    models.append(new_alias)
                entry["models"] = models
            if entry.get("context_window") and entry.get("capability") == "text":
                entry["context_window"] = max_kv_size

    if not matched_channels:
        return
    default_channel_name = next(
        (
            ch_n
            for ch_n, entry in channels_obj.items()
            if isinstance(entry, dict)
            and entry.get("capability") == "text"
            and entry.get("default") is True
        ),
        None,
    )
    if default_channel_name is None:
        if (
            isinstance(channels_obj.get("text"), dict)
            and channels_obj["text"].get("capability") == "text"
        ):
            default_channel_name = "text"
        else:
            text_names = [
                ch_n
                for ch_n, entry in channels_obj.items()
                if isinstance(entry, dict) and entry.get("capability") == "text"
            ]
            if len(text_names) == 1:
                default_channel_name = text_names[0]
    default_matched = default_channel_name in matched_channels
    updates["CHANNELS_JSON"] = json.dumps(channels_obj, ensure_ascii=False, separators=(",", ":"))
    for env_key in ("MODEL_SMALL", "MODEL_LARGE", "MODEL_VISION"):
        cur = values.get(env_key, "").strip()
        if not cur:
            continue
        ch_part, sep, bare = cur.partition(":")
        if sep and ch_part in matched_channels and (not old_alias or bare == old_alias):
            updates[env_key] = f"{ch_part}:{new_alias}"
        elif not sep and old_alias and cur == old_alias and default_matched:
            updates[env_key] = new_alias

    raw_pools = values.get("MODEL_POOLS_JSON", "").strip()
    if raw_pools and old_alias:
        try:
            pools_obj = json.loads(raw_pools)
        except ValueError:
            pools_obj = None
        if isinstance(pools_obj, dict):
            def _rewrite_members(members: Any) -> bool:
                changed = False
                if not isinstance(members, list):
                    return False
                for item in members:
                    if not isinstance(item, dict) or not isinstance(item.get("model"), str):
                        continue
                    cur_m = item["model"]
                    ch_p, sep, bare_m = cur_m.partition(":")
                    if sep and ch_p in matched_channels and bare_m == old_alias:
                        item["model"] = f"{ch_p}:{new_alias}"
                        changed = True
                    elif not sep and cur_m == old_alias and default_matched:
                        item["model"] = new_alias
                        changed = True
                return changed

            pools_changed = False
            for tier_key in ("small", "large"):
                pools_changed |= _rewrite_members(pools_obj.get(tier_key))
            if isinstance(pools_obj.get("aliases"), dict):
                for alias_members in pools_obj["aliases"].values():
                    pools_changed |= _rewrite_members(alias_members)
            if pools_changed:
                updates["MODEL_POOLS_JSON"] = json.dumps(pools_obj, ensure_ascii=False, separators=(",", ":"))

    candidate = {**values, **updates}
    try:
        gate_config.load(candidate, network_path=env_path.with_name("network.json"))
    except (ValueError, gate_config.ConfigError) as error:
        raise ModelsControlError("invalid_gate_config", str(error)) from error
    _assert_gate_idle(gate_url, opener=opener)
    _atomic_write_text(_gate_env_backup_path(env_path), original_text, mode=0o600)
    _atomic_write_text(env_path, _env_with_values(original_text, updates), mode=0o600)
    if not _restart_powergate(
        gate_url,
        runner=runner,
        opener=opener,
        sleeper=sleeper,
        monotonic=monotonic,
    ):
        _atomic_write_text(env_path, original_text, mode=0o600)
        _restart_powergate(
            gate_url,
            runner=runner,
            opener=opener,
            sleeper=sleeper,
            monotonic=monotonic,
        )
        raise ModelsControlError("gate_restart_failed", "Powergate did not become ready after local swap.")


def rollback_target(
    *,
    target: str,
    confirm: bool = False,
    gate_url: Optional[str] = None,
    env_path: Optional[Path] = None,
    config_path: Optional[Path] = None,
    plist_dir: Optional[Path] = None,
    backup_dir: Optional[Path] = None,
    repo_root: Optional[Path] = None,
    hf_cache_dir: Optional[Path] = None,
    opener: Optional[Any] = None,
    runner: Callable[..., Any] = subprocess.run,
    sleeper: Callable[[float], None] = time.sleep,
    monotonic: Callable[[], float] = time.monotonic,
) -> Dict[str, Any]:
    """Restore a saved backup for Powergate or a local Mac worker LaunchAgent."""
    if confirm is not True:
        raise ModelsControlError("confirmation_required", t("models.confirm_required"))
    if target != "gate":
        target = _canonical_service_name(target)
    valid_targets = ("gate", *SWAPPABLE_WORKERS)
    if target not in valid_targets:
        raise ModelsControlError(
            "invalid_target",
            f"Unknown rollback target: {target!r} (expected one of: {', '.join(valid_targets)}).",
        )

    resolved_gate = normalize_gate_url(gate_url)
    resolved_env = Path(env_path) if env_path is not None else default_gate_env_path()
    resolved_cfg = Path(config_path) if config_path is not None else default_config_path()
    resolved_plist_dir = Path(plist_dir) if plist_dir is not None else default_plist_dir()
    resolved_backup_dir = Path(backup_dir) if backup_dir is not None else default_backup_dir()

    if target == "gate":
        with _gate_env_lock(resolved_env):
            bak = _gate_env_backup_path(resolved_env)
            if not bak.is_file():
                raise ModelsControlError("no_backup", "No Powergate backup snapshot is available to restore.")
            try:
                bak_text = bak.read_text(encoding="utf-8")
                values = gate_config.read_env_file(str(bak))
                gate_config.load(values, network_path=resolved_env.with_name("network.json"))
            except (OSError, ValueError, gate_config.ConfigError) as error:
                raise ModelsControlError("invalid_backup", f"Powergate backup failed validation: {error}") from error
            _assert_gate_idle(resolved_gate, opener=opener)
            _atomic_write_text(resolved_env, bak_text, mode=0o600)
            if not _restart_powergate(
                resolved_gate,
                runner=runner,
                opener=opener,
                sleeper=sleeper,
                monotonic=monotonic,
            ):
                raise ModelsControlError("gate_restart_failed", "Powergate did not become ready after rollback.")
            detail = "Restored powergate.env from backup and restarted Powergate."
    else:
        spec = SWAPPABLE_WORKERS[target]
        active_label, _plist_path = _resolve_worker_plist_and_label(spec, resolved_plist_dir)
        bak = _find_worker_backup(spec, resolved_backup_dir, active_label)
        if bak is None:
            raise ModelsControlError("no_backup", f"No backup LaunchAgent is available for {target}.")
        try:
            bak_text = bak.read_text(encoding="utf-8")
            parsed_bak = plistlib.loads(bak_text.encode("utf-8"))
        except (OSError, ValueError, plistlib.InvalidFileException, ExpatError) as error:
            raise ModelsControlError("invalid_backup", f"Backup plist for {target} is invalid: {error}") from error
        restore_label = str(parsed_bak.get("Label") or active_label).strip() or active_label
        restore_path = resolved_plist_dir / f"{restore_label}.plist"
        unload_res = unload_local_worker(
            port=int(spec["port"]),
            gate_url=resolved_gate,
            opener=opener,
            include_inventory=False,
        )
        if not unload_res.get("ok"):
            raise ModelsControlError("worker_busy", str(unload_res.get("detail") or "Worker is busy."))
        _atomic_write_text(restore_path, bak_text, mode=0o644)
        if not _bootstrap_local_agent(
            restore_label,
            restore_path,
            int(spec["port"]),
            runner=runner,
            opener=opener,
            sleeper=sleeper,
            monotonic=monotonic,
        ):
            raise ModelsControlError("worker_restart_failed", f"Local worker {target} did not become ready after rollback.")
        detail = f"Restored {target} LaunchAgent from backup and verified health."

    inv = collect_inventory(
        gate_url=resolved_gate,
        env_path=resolved_env,
        config_path=resolved_cfg,
        plist_dir=resolved_plist_dir,
        backup_dir=resolved_backup_dir,
        repo_root=repo_root,
        hf_cache_dir=hf_cache_dir,
        opener=opener,
    )
    return {
        "ok": True,
        "restored": target,
        "detail": detail,
        "inventory": inv,
    }
