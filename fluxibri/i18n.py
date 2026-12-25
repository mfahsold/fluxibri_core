"""Configurable multilingual catalog loader and protocol sentinel helpers.

Built-in locale bundles live in ``locales/<locale>.json`` and may be overlaid
or extended with custom languages in ``~/.fluxibri/locales/<locale>.json`` (or
``$FLUXIBRI_LOCALES_DIR``). Each bundle organizes strings into three channels:

- ``ui``: Display labels, headlines, and diagnostics for CLI, TUI, and desktop.
- ``spoken``: Spoken household voice replies.
- ``model``: Model-facing prompts, grounding instructions, and tool errors.

Active locales resolve from scoped context overrides, environment variables
(``FLUXIBRI_UI_LOCALE``, ``FLUXIBRI_HOUSEHOLD_LOCALE``, ``FLUXIBRI_LOCALE``),
or ``~/.fluxibri/config.json`` (``i18n.ui`` / ``i18n.household`` / profile
``language``), defaulting to ``ui="en"`` and ``household="de"``.
"""

from __future__ import annotations

from contextlib import contextmanager
import contextvars
import json
import os
from pathlib import Path
import re
from typing import Any, Dict, Iterator, List, Mapping, Optional, Tuple

from .config import ConfigError, default_locales_dir, default_path, i18n_config, repo_root

REPO_LOCALES_DIR = repo_root() / "locales"
DEFAULT_UI_LOCALE = "en"
DEFAULT_HOUSEHOLD_LOCALE = "de"
NAMESPACES = ("ui", "spoken", "model")

TOOL_ERROR_PREFIXES: Tuple[str, ...] = ("werkzeug-fehler:", "tool-error:")
FETCH_ERROR_PREFIXES: Tuple[str, ...] = ("Fehler:", "Error:")
SOURCE_HEADER_PREFIXES: Tuple[str, ...] = ("Quelle: ", "Source: ")

_SAFE_LOCALE_RE = re.compile(r"^[a-z]{2}(?:-[a-z0-9]{2,8})?$")

_CTX_UI_LOCALE: contextvars.ContextVar[Optional[str]] = contextvars.ContextVar(
    "fluxibri_ui_locale", default=None
)
_CTX_HOUSEHOLD_LOCALE: contextvars.ContextVar[Optional[str]] = contextvars.ContextVar(
    "fluxibri_household_locale", default=None
)

_BUNDLE_CACHE: Dict[Tuple[str, Tuple[Tuple[str, int], ...]], Dict[str, Dict[str, str]]] = {}
_CONFIG_LOCALE_CACHE: Tuple[Optional[str], float, Dict[str, str]] = (None, -1.0, {})


def normalize_locale(value: Optional[str], default: str = DEFAULT_UI_LOCALE) -> str:
    """Normalize BCP-47 / POSIX locale tags (e.g. ``de_DE.UTF-8`` -> ``de-de``)."""
    raw = str(value or "").strip()
    if not raw:
        return default
    cleaned = raw.split(".", 1)[0].split("@", 1)[0].replace("_", "-").lower()
    if cleaned in ("c", "posix"):
        return default
    if _SAFE_LOCALE_RE.match(cleaned):
        return cleaned
    primary = cleaned.split("-", 1)[0]
    if re.fullmatch(r"[a-z]{2}", primary):
        return primary
    return default


def locale_chain(tag: str, fallback: str) -> List[str]:
    """Ordered lookup chain: exact tag -> primary subtag -> fallback."""
    norm = normalize_locale(tag, default=fallback)
    chain: List[str] = [norm]
    primary = norm.split("-", 1)[0]
    if primary not in chain:
        chain.append(primary)
    fb = normalize_locale(fallback, default=DEFAULT_UI_LOCALE)
    if fb not in chain:
        chain.append(fb)
    if DEFAULT_UI_LOCALE not in chain:
        chain.append(DEFAULT_UI_LOCALE)
    return chain


def locale_dirs() -> List[Path]:
    """Search path from lowest to highest precedence so later files overlay earlier ones."""
    dirs: List[Path] = []
    if REPO_LOCALES_DIR.is_dir():
        dirs.append(REPO_LOCALES_DIR)
    user_dir = default_locales_dir()
    if user_dir not in dirs:
        dirs.append(user_dir)
    env_override = os.environ.get("FLUXIBRI_LOCALES_DIR", "").strip()
    if env_override:
        env_path = Path(env_override).expanduser()
        if env_path in dirs:
            dirs.remove(env_path)
        dirs.append(env_path)
    return dirs


def reload_catalogs() -> None:
    """Clear in-memory locale bundle and config caches."""
    global _CONFIG_LOCALE_CACHE
    _BUNDLE_CACHE.clear()
    _CONFIG_LOCALE_CACHE = (None, -1.0, {})


def _configured_locales() -> Dict[str, str]:
    global _CONFIG_LOCALE_CACHE
    try:
        cfg_path = default_path()
    except Exception:
        return {"ui": DEFAULT_UI_LOCALE, "household": DEFAULT_HOUSEHOLD_LOCALE}
    path_key = str(cfg_path)
    try:
        mtime = cfg_path.stat().st_mtime if cfg_path.exists() else 0.0
    except OSError:
        mtime = 0.0
    cached_path, cached_mtime, cached_val = _CONFIG_LOCALE_CACHE
    if cached_path == path_key and cached_mtime == mtime and cached_val:
        return cached_val
    try:
        resolved = i18n_config(path=cfg_path)
    except ConfigError:
        resolved = {"ui": DEFAULT_UI_LOCALE, "household": DEFAULT_HOUSEHOLD_LOCALE}
    _CONFIG_LOCALE_CACHE = (path_key, mtime, resolved)
    return resolved


def active_ui_locale() -> str:
    """Return the active display/UI locale."""
    ctx = _CTX_UI_LOCALE.get()
    if ctx:
        return normalize_locale(ctx, default=DEFAULT_UI_LOCALE)
    env = (
        os.environ.get("FLUXIBRI_UI_LOCALE", "").strip()
        or os.environ.get("FLUXIBRI_LOCALE", "").strip()
    )
    if env:
        return normalize_locale(env, default=DEFAULT_UI_LOCALE)
    return normalize_locale(
        _configured_locales().get("ui"), default=DEFAULT_UI_LOCALE
    )


def active_household_locale() -> str:
    """Return the active household spoken/model/tool locale."""
    ctx = _CTX_HOUSEHOLD_LOCALE.get()
    if ctx:
        return normalize_locale(ctx, default=DEFAULT_HOUSEHOLD_LOCALE)
    env = (
        os.environ.get("FLUXIBRI_HOUSEHOLD_LOCALE", "").strip()
        or os.environ.get("FLUXIBRI_LOCALE", "").strip()
    )
    if env:
        return normalize_locale(env, default=DEFAULT_HOUSEHOLD_LOCALE)
    return normalize_locale(
        _configured_locales().get("household"), default=DEFAULT_HOUSEHOLD_LOCALE
    )


@contextmanager
def use_locale(
    *, ui: Optional[str] = None, household: Optional[str] = None
) -> Iterator[None]:
    """Temporarily bind UI and/or household locales within the current context."""
    tok_ui = _CTX_UI_LOCALE.set(ui) if ui is not None else None
    tok_hh = _CTX_HOUSEHOLD_LOCALE.set(household) if household is not None else None
    try:
        yield
    finally:
        if tok_ui is not None:
            _CTX_UI_LOCALE.reset(tok_ui)
        if tok_hh is not None:
            _CTX_HOUSEHOLD_LOCALE.reset(tok_hh)


def _load_locale_bundle(tag: str) -> Dict[str, Dict[str, str]]:
    files: List[Tuple[Path, int]] = []
    for base in locale_dirs():
        candidate = base / f"{tag}.json"
        try:
            st = candidate.stat()
        except OSError:
            continue
        files.append((candidate, st.st_mtime_ns))
    sig = (tag, tuple((str(p), m) for p, m in files))
    cached = _BUNDLE_CACHE.get(sig)
    if cached is not None:
        return cached
    merged: Dict[str, Dict[str, str]] = {ns: {} for ns in NAMESPACES}
    for path, _ in files:
        try:
            raw = json.loads(path.read_text(encoding="utf-8"))
        except (OSError, ValueError):
            continue
        if not isinstance(raw, dict):
            continue
        for ns in NAMESPACES:
            section = raw.get(ns)
            if isinstance(section, dict):
                for key, val in section.items():
                    if isinstance(key, str) and isinstance(val, str):
                        merged[ns][key] = val
    _BUNDLE_CACHE[sig] = merged
    return merged


def resolve_template(
    namespace: str,
    key: str,
    *,
    locale: Optional[str] = None,
    default_locale: str = DEFAULT_UI_LOCALE,
    fallback_table: Optional[Mapping[str, str]] = None,
) -> Optional[str]:
    """Resolve a raw format template across user and repo locale bundles."""
    chosen = locale or (
        active_ui_locale() if namespace == "ui" else active_household_locale()
    )
    for candidate in locale_chain(chosen, fallback=default_locale):
        bundle = _load_locale_bundle(candidate)
        section = bundle.get(namespace)
        if section and key in section:
            return section[key]
        if candidate == default_locale and fallback_table and key in fallback_table:
            return fallback_table[key]
    if fallback_table and key in fallback_table:
        return fallback_table[key]
    return None


def is_tool_error(text: object) -> bool:
    """Return True if ``text`` starts with any recognized tool-error sentinel."""
    if not isinstance(text, str):
        return False
    stripped = text.lstrip()
    if stripped.startswith(TOOL_ERROR_PREFIXES):
        return True
    custom_prefix = resolve_template(
        "model", "tool.error_prefix", default_locale=DEFAULT_HOUSEHOLD_LOCALE
    )
    return bool(custom_prefix and stripped.startswith(custom_prefix))


def is_source_error(text: object) -> bool:
    """Return True if ``text`` starts with a tool-error or fetch-error sentinel."""
    if not isinstance(text, str):
        return False
    if is_tool_error(text):
        return True
    stripped = text.lstrip()
    if stripped.startswith(FETCH_ERROR_PREFIXES):
        return True
    custom_fetch = resolve_template(
        "model", "fetch.error_prefix", default_locale=DEFAULT_HOUSEHOLD_LOCALE
    )
    return bool(custom_fetch and stripped.startswith(custom_fetch))


def wrap_tool_error(detail: object, *, locale: Optional[str] = None) -> str:
    """Prefix ``detail`` with the active locale's tool-error sentinel once."""
    msg = str(detail or "").strip()
    if is_tool_error(msg):
        return msg
    prefix = (
        resolve_template(
            "model",
            "tool.error_prefix",
            locale=locale,
            default_locale=DEFAULT_HOUSEHOLD_LOCALE,
        )
        or "werkzeug-fehler:"
    )
    return f"{prefix} {msg}" if msg else prefix
