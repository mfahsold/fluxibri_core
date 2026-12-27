"""User-level application configuration, separate from Powergate policy.

The default file is ``~/.fluxibri/config.json``.  Values are resolved once per
session and frozen into its snapshot; changing the file affects new sessions,
never a conversation that is already running.
"""

from __future__ import annotations

import copy
import ipaddress
import json
import math
import os
import plistlib
import re
import stat
import sys
import tempfile
from pathlib import Path
from typing import Any, Dict, Mapping, Optional
from urllib.parse import urlsplit
from xml.parsers.expat import ExpatError

SCHEMA_VERSION = 1
DEFAULT_PROFILE = "household"
SESSIOND_LABEL = "com.fluxibri.sessiond"
_LAUNCH_AGENT_LIMIT = 64 * 1024

# The local defaults, named once.  Deployments override them in
# ~/.fluxibri/config.json; code that needs a fallback imports these instead of
# copying the literal (voice_runtime does, for example).  Ports are the
# documented fleet convention (docs/architecture.md), not free choices.
DEFAULT_GATE_URL = "http://127.0.0.1:8091"
DEFAULT_ASR_URL = "http://127.0.0.1:8086/asr"
DEFAULT_TTS_URL = "http://127.0.0.1:8085/tts"
DEFAULT_CHAT_URL = DEFAULT_GATE_URL + "/v1/chat/completions"
AUTO_TEXT_MODEL = "agent"
DEFAULT_VOICE_MODEL = AUTO_TEXT_MODEL
TURN_DETECTORS = ("dsp", "smart_turn_v3", "atd_nano")
DEFAULT_TURN_DETECTOR = "dsp"
DEFAULT_MODEL3D_MAX_TOKENS = 3072
DEFAULT_MODEL3D_INFERENCE_TIMEOUT_S = 540

DOSSIER_MODES = ("auto", "swarm", "sequential")
DEFAULT_DOSSIER_CONFIG: Dict[str, Any] = {
    "mode": "auto",
    "max_words": 50000,
    "max_chars": 300000,
    "max_sections": 64,
    "section_words": 0,
    "words_per_page": 350,
    "parallel_workers": 0,
    "swarm_model": "swarm",
}

DEFAULT_I18N_CONFIG: Dict[str, str] = {
    "ui": "en",
    "household": "de",
}
_LOCALE_TAG_RE = re.compile(r"^[a-z]{2}(?:-[A-Za-z0-9]{2,8})?$")
_TIMEZONE_RE = re.compile(r"^[A-Za-z0-9_+-]+(?:/[A-Za-z0-9_+-]+){0,2}$")
_LOCATION_KEYS = frozenset({"city", "lat", "lon", "timezone"})

DEFAULTS: Dict[str, Any] = {
    "schema": SCHEMA_VERSION,
    "default_profile": DEFAULT_PROFILE,
    "profiles": {
        DEFAULT_PROFILE: {
            "persona": "default",
            "voice": {
                "name": "DE-F",
                "mode": "half_duplex",
                "asr": "local",
                "turn_detector": DEFAULT_TURN_DETECTOR,
                "turn_model_dir": "",
            },
            "audio": {
                "input": "",
                "output": "",
                "buffer_ms": 2.0,
                "margin_ms": 15.0,
                "aec": False,
            },
        }
    },
    "runtime": {
        "gate_url": DEFAULT_GATE_URL,
        "asr_url": DEFAULT_ASR_URL,
        "tts_url": DEFAULT_TTS_URL,
        "chat_url": DEFAULT_CHAT_URL,
        "model": DEFAULT_VOICE_MODEL,
        "searxng_url": "",
    },
    "dossier": copy.deepcopy(DEFAULT_DOSSIER_CONFIG),
    "i18n": copy.deepcopy(DEFAULT_I18N_CONFIG),
    "logging": {
        "level": "INFO",
    },
}


class ConfigError(ValueError):
    pass


def repo_root() -> Path:
    """Checkout root containing ``fluxibri/``, ``harness/``, ``prompts/``, and ``tasks/``."""
    override = os.environ.get("FLUXIBRI_CORE", "").strip()
    if override:
        return Path(override).expanduser()
    return Path(__file__).resolve().parents[1]


def _installed_session_path(option: str, previous_install: bool) -> Optional[Path]:
    """Read the paths kept by this user's macOS installation."""
    if sys.platform != "darwin":
        return None
    path = Path.home() / "Library" / "LaunchAgents" / (SESSIOND_LABEL + ".plist")
    try:
        fd = os.open(path, os.O_RDONLY | os.O_NONBLOCK | os.O_NOFOLLOW)
        with os.fdopen(fd, "rb") as handle:
            info = os.fstat(handle.fileno())
            if (not stat.S_ISREG(info.st_mode) or info.st_uid != os.getuid()
                    or info.st_mode & (stat.S_IWGRP | stat.S_IWOTH)):
                return None
            data = handle.read(_LAUNCH_AGENT_LIMIT + 1)
        if len(data) > _LAUNCH_AGENT_LIMIT:
            return None
        agent = plistlib.loads(data)
        if not isinstance(agent, dict) or agent.get("Label") != SESSIOND_LABEL:
            return None
        args = agent.get("ProgramArguments")
        if (not isinstance(args, list) or len(args) != 9
                or not all(isinstance(arg, str) and "\0" not in arg for arg in args)
                or not Path(args[0]).is_absolute()
                or args[1:3] != ["-m", "fluxibri.daemon"]):
            return None
        parameters = dict(zip(args[3::2], map(Path, args[4::2])))
        if (parameters.keys() != {"--root", "--config", "--socket"}
                or not all(value.is_absolute() for value in parameters.values())
                or agent.get("WorkingDirectory") != str(parameters["--root"])):
            return None
        if not previous_install and parameters["--root"].resolve() != repo_root().resolve():
            return None
        return parameters[option]
    except (OSError, ValueError, TypeError, RuntimeError, plistlib.InvalidFileException, ExpatError):
        return None


def default_path(*, previous_install: bool = False) -> Path:
    """Resolve the config path, including a moved checkout during setup."""
    override = os.environ.get("FLUXIBRI_CONFIG", "").strip()
    if override:
        return Path(override).expanduser()
    return (_installed_session_path("--config", previous_install)
            or Path.home() / ".fluxibri" / "config.json")


def default_socket(*, previous_install: bool = False) -> Path:
    """Resolve the session socket shared by the installed local clients."""
    override = os.environ.get("FLUXIBRI_SESSION_SOCKET", "").strip()
    if override:
        return Path(override).expanduser()
    return (_installed_session_path("--socket", previous_install)
            or Path.home() / ".fluxibri" / "session.sock")


def default_tasks_dir(root: Optional[Path] = None) -> Path:
    override = os.environ.get("FLUXIBRI_TASKS_DIR", "").strip()
    if override:
        return Path(override).expanduser()
    return (root if root is not None else repo_root()) / "tasks"


def default_state_dir() -> Path:
    override = os.environ.get("FLUXIBRI_STATE_DIR")
    return Path(override).expanduser() if override else Path.home() / ".fluxibri" / "state"


def default_memory_dir() -> Path:
    """Use the shared checkout journal regardless of the launch directory."""
    override = os.environ.get("FLUXIBRI_MEMORY")
    return Path(override).expanduser() if override else repo_root() / "tasks" / "memory"


def default_prompts_dir() -> Path:
    return Path.home() / ".fluxibri" / "prompts"


def default_locales_dir() -> Path:
    return Path.home() / ".fluxibri" / "locales"


def default_turn_model_dir(backend: str) -> Path:
    """Default operator-staged turn-detector weights directory."""
    if not isinstance(backend, str) or backend not in TURN_DETECTORS or backend == DEFAULT_TURN_DETECTOR:
        raise ConfigError("turn model directory requires a neural turn_detector backend (smart_turn_v3 or atd_nano)")
    return Path.home() / ".fluxibri" / "models" / "turn" / backend


def validate_locale_tag(value: Any, label: str) -> str:
    if not isinstance(value, str) or not _LOCALE_TAG_RE.fullmatch(value.strip()):
        raise ConfigError("%s must be an ISO/BCP-47 locale tag (e.g. en, de, fr)" % label)
    return value.strip().lower()


def validate_location_config(value: Mapping[str, Any]) -> Dict[str, Any]:
    """Validate optional installation location metadata (city and/or lat+lon)."""
    raw = _mapping(value, "location")
    _unknown_keys(raw, set(_LOCATION_KEYS), "location")
    city_raw = raw.get("city", "")
    if city_raw is None:
        city = ""
    elif isinstance(city_raw, str):
        city = " ".join(city_raw.split()).strip()
        if len(city) > 120 or not all(ch.isprintable() for ch in city):
            raise ConfigError("location.city must be a printable place name up to 120 characters")
    else:
        raise ConfigError("location.city must be a string")

    tz_raw = raw.get("timezone", "")
    if tz_raw is None:
        tz = ""
    elif isinstance(tz_raw, str):
        tz = tz_raw.strip()
        if tz and (len(tz) > 64 or not _TIMEZONE_RE.fullmatch(tz)):
            raise ConfigError("location.timezone must be an IANA timezone name (e.g. Europe/Berlin)")
    else:
        raise ConfigError("location.timezone must be a string")

    lat_raw = raw.get("lat")
    lon_raw = raw.get("lon")
    if (lat_raw is None) != (lon_raw is None):
        raise ConfigError("location.lat and location.lon must be set together")
    lat: Optional[float] = None
    lon: Optional[float] = None
    if lat_raw is not None:
        if isinstance(lat_raw, bool) or not isinstance(lat_raw, (int, float)) or not math.isfinite(lat_raw) or not -90.0 <= float(lat_raw) <= 90.0:
            raise ConfigError("location.lat must be a finite number in -90..90")
        lat = float(lat_raw)
    if lon_raw is not None:
        if isinstance(lon_raw, bool) or not isinstance(lon_raw, (int, float)) or not math.isfinite(lon_raw) or not -180.0 <= float(lon_raw) <= 180.0:
            raise ConfigError("location.lon must be a finite number in -180..180")
        lon = float(lon_raw)
    return {"city": city, "lat": lat, "lon": lon, "timezone": tz}


def configured_location(cfg: Optional[Mapping[str, Any]] = None,
                        *, path: Optional[Path] = None) -> Optional[Dict[str, Any]]:
    """Return validated installation location only when city or lat+lon is genuinely set."""
    loaded: Optional[Mapping[str, Any]] = cfg
    if loaded is None:
        try:
            loaded = load(path)
        except (ConfigError, OSError, ValueError):
            return None
    if not isinstance(loaded, Mapping):
        return None
    raw = loaded.get("location")
    if raw is None:
        return None
    try:
        normalized = validate_location_config(raw)
    except ConfigError:
        return None
    if normalized["city"] or (normalized["lat"] is not None and normalized["lon"] is not None):
        return normalized
    return None


def validate_i18n_config(value: Mapping[str, Any]) -> Dict[str, str]:
    raw = _mapping(value, "i18n")
    _unknown_keys(raw, set(DEFAULT_I18N_CONFIG), "i18n")
    merged = {**DEFAULT_I18N_CONFIG, **raw}
    return {
        "ui": validate_locale_tag(merged["ui"], "i18n.ui"),
        "household": validate_locale_tag(merged["household"], "i18n.household"),
    }


def i18n_config(config: Optional[Mapping[str, Any]] = None,
                *, path: Optional[Path] = None,
                profile_name: Optional[str] = None) -> Dict[str, str]:
    """Return validated UI and household locale settings."""
    cfg: Optional[Mapping[str, Any]] = config
    if cfg is None:
        try:
            cfg = load(path)
        except ConfigError:
            return copy.deepcopy(DEFAULT_I18N_CONFIG)
    resolved = validate_i18n_config(cfg.get("i18n", {}) if isinstance(cfg, Mapping) else {})
    profiles = cfg.get("profiles") if isinstance(cfg, Mapping) else None
    if isinstance(profiles, Mapping):
        chosen = profile_name or cfg.get("default_profile", DEFAULT_PROFILE)
        prof = profiles.get(chosen)
        if isinstance(prof, Mapping) and "language" in prof:
            resolved["household"] = validate_locale_tag(
                prof["language"], "profile %s.language" % chosen
            )
    return resolved


def default_config() -> Dict[str, Any]:
    return copy.deepcopy(DEFAULTS)


def gate_base_url(gate_url: str) -> str:
    return gate_url.strip().rstrip("/").removesuffix("/v1")


def chat_url_for_gate(gate_url: str) -> str:
    return gate_base_url(gate_url) + "/v1/chat/completions"


def qualify_model(channel: str, model: str) -> str:
    """Format ``channel:model`` without duplicating an existing ``channel:`` prefix."""
    chan = str(channel or "").strip()
    mod = str(model or "").strip()
    if not mod:
        return chan
    if chan and mod.startswith(chan + ":"):
        return mod
    return f"{chan}:{mod}" if chan else mod


def default_gate_url(config: Optional[Mapping[str, Any]] = None) -> str:
    """Resolve the Powergate base URL from env, user config, or schema defaults."""
    override = os.environ.get("FLUXIBRI_URL", "").strip()
    if override:
        return gate_base_url(override)
    cfg: Optional[Mapping[str, Any]] = config
    if cfg is None:
        try:
            cfg = load()
        except ConfigError:
            cfg = DEFAULTS
    url = str((cfg.get("runtime") or {}).get("gate_url")
              or DEFAULTS["runtime"]["gate_url"]).strip()
    return gate_base_url(url)


def active_persona(profile_name: Optional[str] = None,
                   config: Optional[Mapping[str, Any]] = None) -> str:
    """Return the configured persona ID for the active (or named) profile."""
    cfg: Optional[Mapping[str, Any]] = config
    if cfg is None:
        try:
            cfg = load()
        except ConfigError:
            cfg = DEFAULTS
    profiles = cfg.get("profiles") if isinstance(cfg, Mapping) else {}
    default_name = cfg.get("default_profile", DEFAULT_PROFILE) if isinstance(cfg, Mapping) else DEFAULT_PROFILE
    chosen = profile_name or default_name
    profile = profiles.get(chosen) if isinstance(profiles, Mapping) else None
    if isinstance(profile, Mapping) and str(profile.get("persona", "")).strip():
        return str(profile["persona"]).strip()
    return str(DEFAULTS["profiles"][DEFAULT_PROFILE]["persona"])


def validate_dossier_config(value: Mapping[str, Any]) -> Dict[str, Any]:
    """Validate and normalize the dossier & swarm configuration block."""
    raw = _mapping(value, "dossier")
    _unknown_keys(raw, set(DEFAULT_DOSSIER_CONFIG), "dossier")
    merged = {**DEFAULT_DOSSIER_CONFIG, **raw}
    mode = merged["mode"]
    if mode not in DOSSIER_MODES:
        raise ConfigError("dossier.mode must be auto, swarm, or sequential")
    bounds = (
        ("max_words", 500, 200000),
        ("max_chars", 2500, 1200000),
        ("max_sections", 4, 256),
        ("words_per_page", 150, 800),
        ("parallel_workers", 0, 16),
    )
    for key, lo, hi in bounds:
        item = merged[key]
        if type(item) is not int or not lo <= item <= hi:
            raise ConfigError("dossier.%s must be an integer in %d..%d" % (key, lo, hi))
    section_words = merged["section_words"]
    if type(section_words) is not int or (section_words != 0 and not 100 <= section_words <= 1000):
        raise ConfigError("dossier.section_words must be 0 (auto) or an integer in 100..1000")
    swarm_model = merged["swarm_model"]
    if not isinstance(swarm_model, str) or not re.fullmatch(r"[\w./:-]{1,128}", swarm_model.strip(), re.ASCII):
        raise ConfigError("dossier.swarm_model must name a valid route or model")
    merged["swarm_model"] = swarm_model.strip()
    return merged


def dossier_config(config: Optional[Mapping[str, Any]] = None,
                   *, path: Optional[Path] = None) -> Dict[str, Any]:
    """Return the validated dossier & swarm configuration."""
    if config is not None:
        if "dossier" in config and isinstance(config.get("dossier"), Mapping):
            return validate_dossier_config(config["dossier"])
        if any(key in config for key in DEFAULT_DOSSIER_CONFIG):
            return validate_dossier_config(config)
        return copy.deepcopy(DEFAULT_DOSSIER_CONFIG)
    try:
        loaded = load(path)
    except ConfigError:
        return copy.deepcopy(DEFAULT_DOSSIER_CONFIG)
    return validate_dossier_config(loaded.get("dossier", {}))


def _atomic_write_json(target: Path, candidate: Mapping[str, Any]) -> None:
    """Atomically write a validated user configuration object with mode 0600."""
    target.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
    payload = json.dumps(candidate, indent=2, ensure_ascii=False) + "\n"
    fd, tmp_name = tempfile.mkstemp(prefix=".config-", suffix=".tmp", dir=str(target.parent))
    try:
        os.chmod(tmp_name, 0o600)
        with os.fdopen(fd, "w", encoding="utf-8") as handle:
            handle.write(payload)
            handle.flush()
            os.fsync(handle.fileno())
        os.replace(tmp_name, target)
    except Exception:
        try:
            os.unlink(tmp_name)
        except OSError:
            pass
        raise


def _read_raw_config(target: Path) -> Dict[str, Any]:
    if target.exists():
        try:
            existing = json.loads(target.read_text(encoding="utf-8"))
        except (OSError, ValueError) as error:
            raise ConfigError("configuration is not readable: %s" % error) from error
        if not isinstance(existing, dict):
            raise ConfigError("configuration must be a JSON object")
        return existing
    return default_config()


def save_dossier_config(updates: Mapping[str, Any], *, path: Optional[Path] = None) -> Dict[str, Any]:
    """Validate and persist dossier & swarm settings into config.json atomically."""
    if not isinstance(updates, Mapping):
        raise ConfigError("dossier settings update must be an object")
    target = Path(path) if path else default_path()
    existing = _read_raw_config(target)
    current = existing.get("dossier")
    merged_dossier = {
        **DEFAULT_DOSSIER_CONFIG,
        **(current if isinstance(current, dict) else {}),
        **dict(updates),
    }
    validated = validate_dossier_config(merged_dossier)
    candidate = copy.deepcopy(existing)
    candidate["dossier"] = validated
    # Validate full merged config before writing to disk.
    full = _merge(default_config(), candidate)
    runtime = candidate.get("runtime")
    if isinstance(runtime, dict) and isinstance(runtime.get("gate_url"), str) and "chat_url" not in runtime:
        full["runtime"]["chat_url"] = chat_url_for_gate(runtime["gate_url"])
    validate(full)
    _atomic_write_json(target, candidate)
    return validated


def _prepare_client_route_prefs(
    updates: Mapping[str, Any], *, path: Optional[Path] = None
) -> tuple[Path, Dict[str, Any], Dict[str, str]]:
    """Validate client route preferences and return ``(target_path, raw_config, prefs)``."""
    if not isinstance(updates, Mapping):
        raise ConfigError("client_prefs must be an object")
    allowed = {"runtime_model", "dossier_swarm_model"}
    unknown = sorted(set(updates) - allowed)
    if unknown:
        raise ConfigError("unknown client_prefs key(s): " + ", ".join(unknown))
    target = Path(path) if path else default_path()
    existing = _read_raw_config(target)
    candidate = copy.deepcopy(existing)
    if "runtime_model" in updates and updates["runtime_model"] is not None:
        model = updates["runtime_model"]
        if not isinstance(model, str) or not re.fullmatch(r"[\w./:-]{1,128}", model.strip(), re.ASCII):
            raise ConfigError("client_prefs.runtime_model must name a valid route or model")
        runtime = candidate.get("runtime")
        if not isinstance(runtime, dict):
            runtime = copy.deepcopy(DEFAULTS["runtime"])
            candidate["runtime"] = runtime
        runtime["model"] = model.strip()
    if "dossier_swarm_model" in updates and updates["dossier_swarm_model"] is not None:
        swarm_model = updates["dossier_swarm_model"]
        if not isinstance(swarm_model, str) or not re.fullmatch(r"[\w./:-]{1,128}", swarm_model.strip(), re.ASCII):
            raise ConfigError("client_prefs.dossier_swarm_model must name a valid route or model")
        dossier = candidate.get("dossier")
        merged_dossier = {
            **DEFAULT_DOSSIER_CONFIG,
            **(dossier if isinstance(dossier, dict) else {}),
            "swarm_model": swarm_model.strip(),
        }
        candidate["dossier"] = validate_dossier_config(merged_dossier)
    full = _merge(default_config(), candidate)
    runtime = candidate.get("runtime")
    if isinstance(runtime, dict) and isinstance(runtime.get("gate_url"), str) and "chat_url" not in runtime:
        full["runtime"]["chat_url"] = chat_url_for_gate(runtime["gate_url"])
    validate(full)
    return target, candidate, {
        "runtime_model": str(full["runtime"]["model"]),
        "dossier_swarm_model": str(full["dossier"]["swarm_model"]),
    }


def validate_client_route_prefs(updates: Mapping[str, Any], *, path: Optional[Path] = None) -> Dict[str, str]:
    """Validate client route preferences against config.json without modifying disk."""
    _target, _candidate, prefs = _prepare_client_route_prefs(updates, path=path)
    return prefs


def save_client_route_prefs(updates: Mapping[str, Any], *, path: Optional[Path] = None) -> Dict[str, str]:
    """Validate and atomically persist client route preferences (runtime.model / dossier.swarm_model)."""
    target, candidate, prefs = _prepare_client_route_prefs(updates, path=path)
    _atomic_write_json(target, candidate)
    return prefs


def _merge(base: Dict[str, Any], overlay: Mapping[str, Any]) -> Dict[str, Any]:
    for key, value in overlay.items():
        if isinstance(value, Mapping) and isinstance(base.get(key), dict):
            _merge(base[key], value)
        else:
            base[key] = copy.deepcopy(value)
    return base


def load(path: Optional[Path] = None) -> Dict[str, Any]:
    """Load and validate, returning defaults when no file exists."""

    target = Path(path) if path else default_path()
    if not target.exists():
        return default_config()
    try:
        raw = json.loads(target.read_text(encoding="utf-8"))
    except (OSError, ValueError) as error:
        raise ConfigError("configuration is not readable: %s" % error)
    if not isinstance(raw, dict):
        raise ConfigError("configuration must be a JSON object")
    if raw.get("schema", SCHEMA_VERSION) != SCHEMA_VERSION:
        raise ConfigError("unsupported configuration schema")
    config = _merge(default_config(), raw)
    runtime = raw.get("runtime")
    if isinstance(runtime, dict) and isinstance(runtime.get("gate_url"), str) and "chat_url" not in runtime:
        config["runtime"]["chat_url"] = chat_url_for_gate(runtime["gate_url"])
    validate(config)
    config["runtime"]["gate_url"] = gate_base_url(config["runtime"]["gate_url"])
    return config


def _mapping(value: Any, label: str) -> Mapping[str, Any]:
    if not isinstance(value, Mapping):
        raise ConfigError("%s must be an object" % label)
    return value


def _unknown_keys(value: Mapping[str, Any], allowed: set, label: str) -> None:
    unknown = sorted(map(str, set(value) - allowed))
    if unknown:
        raise ConfigError("%s has unknown key(s): %s" % (label, ", ".join(unknown)))


def _http_url(value: Any, label: str):
    if not isinstance(value, str) or not value.strip():
        raise ConfigError("%s must be a non-empty HTTP(S) URL" % label)
    try:
        parsed = urlsplit(value.strip())
        port = parsed.port  # Access validates malformed and out-of-range ports.
    except ValueError as error:
        raise ConfigError("%s is invalid: %s" % (label, error))
    if (parsed.scheme not in ("http", "https") or not parsed.hostname
            or parsed.username is not None or parsed.password is not None
            or parsed.query or parsed.fragment):
        raise ConfigError("%s must be an absolute HTTP(S) URL without credentials, query or fragment" % label)
    if port == 0 or parsed.netloc.endswith(":"):
        raise ConfigError("%s port must be in 1..65535" % label)
    hostname = parsed.hostname.lower()
    try:
        ipaddress.ip_address(hostname)
    except ValueError:
        domain = hostname[:-1] if hostname.endswith(".") else hostname
        labels = domain.split(".")
        if (len(domain) > 253 or not domain
                or any(not re.fullmatch(r"[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?", label)
                       for label in labels)):
            raise ConfigError("%s has an invalid hostname" % label)
    path = parsed.path.rstrip("/")
    if parsed.path not in ("", "/", path):
        raise ConfigError("%s must not have a trailing slash" % label)
    return (parsed.scheme.lower(), parsed.hostname.lower(),
            port or (443 if parsed.scheme == "https" else 80), path)


def _private_worker_url(value: Any, label: str):
    """An HTTP(S) worker on loopback, the LAN, or a private name."""
    service = _http_url(value, label)
    hostname = service[1]
    try:
        local = (ipaddress.ip_address(hostname).is_private
                 or ipaddress.ip_address(hostname).is_loopback
                 or ipaddress.ip_address(hostname).is_link_local)
    except ValueError:
        local = hostname == "localhost" or hostname.endswith(
            (".local", ".lan", ".home", ".home.arpa", ".internal"))
    if not local:
        raise ConfigError("%s must point to a local or private-network worker" % label)
    return service


def validate(config: Mapping[str, Any], *, allow_service_fields: bool = False) -> None:
    config = _mapping(config, "configuration")
    _unknown_keys(config, {"schema", "default_profile", "profiles", "runtime", "dossier",
                           "i18n", "logging", "model3d", "maps", "documents", "location"},
                  "configuration")
    if config.get("schema") != SCHEMA_VERSION or isinstance(config.get("schema"), bool):
        raise ConfigError("unsupported configuration schema")
    profiles = _mapping(config.get("profiles"), "profiles")
    if not profiles:
        raise ConfigError("at least one profile is required")
    default = config.get("default_profile")
    if not isinstance(default, str) or default not in profiles:
        raise ConfigError("default_profile %r does not exist" % default)
    for name, profile_value in profiles.items():
        if not isinstance(name, str) or not name.strip():
            raise ConfigError("profile names must be non-empty strings")
        profile = _mapping(profile_value, "profile %s" % name)
        # `language` and voice.brain/tts are accepted for old config files,
        # but are not selectors in the current runtime.
        _unknown_keys(profile, {"persona", "voice", "audio", "language"},
                      "profile %s" % name)
        if "persona" in profile and (not isinstance(profile["persona"], str)
                                      or not profile["persona"].strip()):
            raise ConfigError("profile %s: persona must be a non-empty string" % name)
        if "language" in profile:
            validate_locale_tag(profile["language"], "profile %s: language" % name)
        voice = _mapping(profile.get("voice", {}), "profile %s.voice" % name)
        _unknown_keys(voice, {"name", "mode", "asr", "brain", "tts",
                              "turn_detector", "turn_model_dir"},
                      "profile %s.voice" % name)
        if voice.get("name", "DE-F") not in ("DE-F", "DE-M"):
            raise ConfigError("profile %s: voice.name must be DE-F or DE-M" % name)
        if voice.get("brain", "voice:chain") != "voice:chain":
            raise ConfigError("profile %s: voice.brain is not configurable; select the brain in Powergate" % name)
        if voice.get("tts", "pi") != "pi":
            raise ConfigError("profile %s: voice.tts is not a selector; configure runtime.tts_url" % name)
        if voice.get("mode") not in ("half_duplex", "full_duplex"):
            raise ConfigError("profile %s: voice.mode must be half_duplex or full_duplex" % name)
        if voice.get("asr") not in ("auto", "local", "pi"):
            raise ConfigError("profile %s: voice.asr must be auto, local or pi" % name)
        turn_detector = voice.get("turn_detector", DEFAULT_TURN_DETECTOR)
        if not isinstance(turn_detector, str) or turn_detector not in TURN_DETECTORS:
            raise ConfigError(
                "profile %s: voice.turn_detector must be dsp, smart_turn_v3 or atd_nano" % name
            )
        turn_model_dir = voice.get("turn_model_dir", "")
        if (not isinstance(turn_model_dir, str) or "\0" in turn_model_dir
                or (turn_model_dir and not turn_model_dir.isprintable())):
            raise ConfigError("profile %s: voice.turn_model_dir must be a printable path string" % name)
        audio = _mapping(profile.get("audio", {}), "profile %s.audio" % name)
        _unknown_keys(audio, {"input", "output", "buffer_ms", "margin_ms", "aec"},
                      "profile %s.audio" % name)
        for key in ("input", "output"):
            if key in audio and not isinstance(audio[key], str):
                raise ConfigError("profile %s: audio.%s must be a string" % (name, key))
        for key in ("buffer_ms", "margin_ms"):
            value = audio.get(key)
            if (isinstance(value, bool) or not isinstance(value, (int, float))
                    or not math.isfinite(value) or not 0 <= value <= 1000):
                raise ConfigError("profile %s: audio.%s must be a finite number in 0..1000" % (name, key))
        if "aec" in audio and type(audio["aec"]) is not bool:
            raise ConfigError("profile %s: audio.aec must be a boolean" % name)

    runtime = _mapping(config.get("runtime", {}), "runtime")
    _unknown_keys(runtime, {"gate_url", "asr_url", "tts_url", "tts_profiles", "chat_url", "model",
                            "searxng_url", "control_socket", "document_converter"}, "runtime")
    converter = runtime.get("document_converter")
    if "document_converter" in runtime and (not isinstance(converter, str) or "\0" in converter
                                            or not Path(converter).is_absolute()):
        raise ConfigError("runtime.document_converter must be an absolute executable path")
    gate = _http_url(runtime.get("gate_url"), "runtime.gate_url")
    try:
        gate_is_loopback = (gate[1] == "localhost"
                            or ipaddress.ip_address(gate[1]).is_loopback)
    except ValueError:
        gate_is_loopback = False
    if not gate_is_loopback:
        raise ConfigError("runtime.gate_url must point to a local Powergate on loopback")
    if gate[3] not in ("", "/v1"):
        raise ConfigError("runtime.gate_url path must be empty or /v1")
    chat = _http_url(runtime.get("chat_url"), "runtime.chat_url")
    if chat[:3] != gate[:3] or chat[3] != "/v1/chat/completions":
        raise ConfigError("runtime.chat_url must use runtime.gate_url and end in /v1/chat/completions")
    for key in ("asr_url", "tts_url"):
        _private_worker_url(runtime.get(key), "runtime.%s" % key)
    if "tts_profiles" in runtime:
        speech_profiles = _mapping(runtime["tts_profiles"], "runtime.tts_profiles")
        tiers = ("economy", "quality")
        if set(speech_profiles) != set(tiers):
            raise ConfigError("runtime.tts_profiles requires economy and quality")
        for tier in tiers:
            label = "runtime.tts_profiles." + tier
            speech = _mapping(speech_profiles[tier], label)
            _unknown_keys(speech, {"url", "model"}, label)
            _private_worker_url(speech.get("url"), label + ".url")
            model = speech.get("model")
            if not isinstance(model, str) or not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._-]{0,63}", model):
                raise ConfigError(label + ".model must be a short model name")
        if speech_profiles["economy"]["url"] == speech_profiles["quality"]["url"]:
            raise ConfigError("speech profiles must point to distinct workers")
    if runtime.get("searxng_url"):
        _private_worker_url(runtime.get("searxng_url"), "runtime.searxng_url")
    value = runtime.get("model")
    if not isinstance(value, str) or not value.strip():
        raise ConfigError("runtime.model must be a non-empty string")
    # Old config.json defaults exposed this service-owned socket field. It is
    # never user-selectable; accept only the old empty placeholder and discard
    # it from the resolved snapshot.
    control_socket = runtime.get("control_socket", "")
    if control_socket != "":
        if not allow_service_fields:
            raise ConfigError("runtime.control_socket is service-managed")
        if not isinstance(control_socket, str) or not Path(control_socket).is_absolute():
            raise ConfigError("runtime.control_socket must be an absolute service path")
    if "dossier" in config:
        validate_dossier_config(config["dossier"])
    if "i18n" in config:
        validate_i18n_config(config["i18n"])
    logging = _mapping(config.get("logging", {}), "logging")
    _unknown_keys(logging, {"level"}, "logging")
    if logging.get("level") not in ("DEBUG", "INFO", "WARNING", "ERROR"):
        raise ConfigError("logging.level is invalid")
    if "documents" in config:
        documents = _mapping(config["documents"], "documents")
        _unknown_keys(documents, {"roots"}, "documents")
        roots = documents.get("roots", [])
        if not isinstance(roots, list) or any(
                not isinstance(root, str) or not root.isprintable()
                or not Path(root).is_absolute() or Path(root).parent == Path(root)
                for root in roots):
            raise ConfigError("documents.roots must be a list of absolute folder paths below the filesystem root")
    if "model3d" in config:
        design = _mapping(config["model3d"], "model3d")
        _unknown_keys(design, {"model", "renderer", "renderer_url", "max_tokens", "inference_timeout_s"}, "model3d")
        model = design.get("model")
        if not isinstance(model, str) or not re.fullmatch(r"[\w.-]+:[\w./-]+", model, re.ASCII):
            raise ConfigError("model3d.model must name a configured channel and model")
        renderer = design.get("renderer", [])
        if (not isinstance(renderer, list)
                or any(not isinstance(arg, str) or not arg or "\0" in arg for arg in renderer)
                or (renderer and not Path(renderer[0]).is_absolute())):
            raise ConfigError("model3d.renderer must be an argument list with an absolute executable")
        renderer_url = design.get("renderer_url", "")
        if renderer_url:
            _private_worker_url(renderer_url, "model3d.renderer_url")
        elif "renderer_url" in design and renderer_url != "":
            raise ConfigError("model3d.renderer_url must be a private HTTP(S) worker URL")
        if renderer and renderer_url:
            raise ConfigError("configure either model3d.renderer or model3d.renderer_url, not both")
        max_tokens = design.get("max_tokens", DEFAULT_MODEL3D_MAX_TOKENS)
        if type(max_tokens) is not int or not 1 <= max_tokens <= 4096:
            raise ConfigError("model3d.max_tokens must be an integer in 1..4096")
        timeout = design.get("inference_timeout_s", DEFAULT_MODEL3D_INFERENCE_TIMEOUT_S)
        if type(timeout) is not int or not 1 <= timeout <= 900:
            raise ConfigError("model3d.inference_timeout_s must be an integer in 1..900")
    if "maps" in config:
        maps = _mapping(config["maps"], "maps")
        _unknown_keys(maps, {"geocoder_url", "geometry"}, "maps")
        scheme, host, _, route = _http_url(maps.get("geocoder_url"), "maps.geocoder_url")
        if scheme != "http" or host not in ("127.0.0.1", "::1") or route:
            raise ConfigError("maps.geocoder_url must be a loopback HTTP origin")
        path = maps.get("geometry")
        if not isinstance(path, str) or "\0" in path or not Path(path).is_absolute():
            raise ConfigError("maps.geometry must be an absolute local path")
    if "location" in config:
        validate_location_config(config["location"])


def resolve(config: Mapping[str, Any], profile_name: Optional[str] = None,
            overrides: Optional[Mapping[str, Any]] = None) -> Dict[str, Any]:
    """Resolve one immutable session snapshot.

    Overrides use dotted keys such as ``voice.name`` or ``audio.input``.  A
    deliberately small whitelist keeps request payloads from writing arbitrary
    daemon configuration.
    """

    # The daemon injects its private control socket after loading the
    # user-owned file. It is an internal service field, never an effective
    # setting returned to clients or accepted from config.json.
    validate(config, allow_service_fields=True)
    profiles = config["profiles"]
    if profile_name is not None and (not isinstance(profile_name, str)
                                     or not profile_name.strip()):
        raise ConfigError("profile name must be a non-empty string")
    name = profile_name if profile_name is not None else config["default_profile"]
    if name not in profiles:
        raise ConfigError("unknown profile %r" % name)
    override_values = _mapping(overrides or {}, "session overrides")
    snapshot: Dict[str, Any] = {
        "profile": name,
        "persona": profiles[name].get("persona", "default"),
        "voice": {
            "name": profiles[name].get("voice", {}).get("name", "DE-F"),
            "mode": profiles[name].get("voice", {}).get("mode", "half_duplex"),
            "asr": profiles[name].get("voice", {}).get("asr", "local"),
            "turn_detector": profiles[name].get("voice", {}).get("turn_detector", DEFAULT_TURN_DETECTOR),
            "turn_model_dir": profiles[name].get("voice", {}).get("turn_model_dir", ""),
        },
        "audio": _merge(
            copy.deepcopy(DEFAULTS["profiles"][DEFAULT_PROFILE]["audio"]),
            profiles[name].get("audio", {})),
        "runtime": {key: copy.deepcopy(value) for key, value in
                    config.get("runtime", {}).items() if key != "control_socket"},
        "dossier": dossier_config(config),
        "i18n": i18n_config(config, profile_name=name),
        "logging": copy.deepcopy(config.get("logging", {})),
    }
    if "documents" in config:
        snapshot["documents"] = copy.deepcopy(config["documents"])
    if "location" in config:
        snapshot["location"] = validate_location_config(config["location"])
    allowed = {
        "voice.name", "voice.mode", "voice.asr", "voice.turn_detector",
        "audio.input", "audio.output", "audio.buffer_ms", "audio.margin_ms", "audio.aec",
        "i18n.ui", "i18n.household",
    }
    if snapshot["voice"].get("asr") == "auto":
        # Legacy profile values used to say auto, but this runtime always chose
        # local first. Make the effective configuration show that real choice.
        snapshot["voice"]["asr"] = "local"
    for dotted, value in override_values.items():
        if not isinstance(dotted, str) or dotted not in allowed:
            raise ConfigError("unknown session override %r" % dotted)
        section, key = dotted.split(".", 1)
        snapshot[section][key] = copy.deepcopy(value)
    if snapshot["voice"].get("asr") == "auto":
        snapshot["voice"]["asr"] = "local"
    validate({"schema": SCHEMA_VERSION,
              "default_profile": name,
              "profiles": {name: {"persona": snapshot["persona"],
                                   "voice": snapshot["voice"],
                                   "audio": snapshot["audio"]}},
              "runtime": snapshot["runtime"],
              "dossier": snapshot["dossier"],
              "i18n": snapshot["i18n"],
              "logging": snapshot["logging"],
              **({"location": snapshot["location"]} if "location" in snapshot else {})})
    return snapshot
