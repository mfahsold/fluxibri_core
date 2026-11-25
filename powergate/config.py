"""Validated configuration for the power gate.

Environment variables and an optional KEY=VALUE file become one Settings
object. `server.py --check` prints it, so a typo costs a second instead of a
systemd restart loop.

Precedence: the real environment wins over the file. That keeps a one-off
override on the command line a one-off.
"""

import json
import urllib.parse
from dataclasses import dataclass
from typing import Dict, List, Tuple

from budget import Policy, policy_from_json

DEFAULTS = {
    "POWERGATE_BIND": "127.0.0.1",
    "POWERGATE_PORT": "8090",
    "POWERGATE_MODE": "on",
    "UPSTREAM_BASE": "http://127.0.0.1:8080/v1",
    "ENERGY_ENDPOINT": "",
    "ENERGY_TIMEOUT": "3",
    "ENERGY_TTL": "10",
    "ENERGY_STALE_MAX": "300",
    "BYPASS_TOKEN": "",
    "MODEL_SMALL": "bonsai-9b",
    "MODEL_LARGE": "bonsai-27b",
    "POLICY_JSON": "",
}

KEYS = tuple(DEFAULTS)


class ConfigError(Exception):
    """Every problem found, not only the first one."""

    def __init__(self, problems: List[str]):
        self.problems = list(problems)
        super().__init__("; ".join(self.problems))


@dataclass(frozen=True)
class Settings:
    bind: str
    port: int
    mode: str
    upstream: str
    endpoint: str
    timeout: float
    ttl: float
    stale_max: float
    bypass: str
    models: Dict[str, str]
    policy: Policy
    warnings: Tuple[str, ...] = ()


def read_env_file(path: str) -> Dict[str, str]:
    """Parse KEY=VALUE lines the way systemd's EnvironmentFile does.

    Comments, blank lines, an optional `export` prefix, matching quotes and
    CRLF line endings are accepted. Anything else is reported with a line
    number instead of being skipped silently.
    """
    values: Dict[str, str] = {}
    problems: List[str] = []
    with open(path, encoding="utf-8") as handle:
        for number, raw in enumerate(handle, 1):
            line = raw.rstrip("\r\n").strip()
            if not line or line.startswith("#"):
                continue
            if line.startswith("export "):
                line = line[len("export "):].strip()
            key, sep, value = line.partition("=")
            key = key.strip()
            value = value.strip()
            if not sep or not key:
                problems.append("%s:%d: expected KEY=VALUE, got %r" % (path, number, line))
                continue
            if len(value) >= 2 and value[0] == value[-1] and value[0] in "'\"":
                value = value[1:-1]
            values[key] = value
    if problems:
        raise ConfigError(problems)
    return values


def _number(values, key, cast, problems, minimum=None):
    raw = values.get(key, "")
    try:
        number = cast(raw)
    except (TypeError, ValueError):
        problems.append("%s must be a number, got %r" % (key, raw))
        return cast(DEFAULTS[key])
    if minimum is not None and number < minimum:
        problems.append("%s must be >= %s, got %s" % (key, minimum, number))
    return number


def load(environ: Dict[str, str]) -> Settings:
    values = dict(DEFAULTS)
    for key in KEYS:
        if environ.get(key, "") != "":
            values[key] = environ[key]

    problems: List[str] = []
    warnings: List[str] = []

    port = _number(values, "POWERGATE_PORT", int, problems, 1)
    if port > 65535:
        problems.append("POWERGATE_PORT must be <= 65535, got %d" % port)
    timeout = _number(values, "ENERGY_TIMEOUT", float, problems, 0.1)
    ttl = _number(values, "ENERGY_TTL", float, problems, 0.0)
    stale_max = _number(values, "ENERGY_STALE_MAX", float, problems, 0.0)
    if ttl > stale_max:
        problems.append(
            "ENERGY_TTL (%gs) must not exceed ENERGY_STALE_MAX (%gs)" % (ttl, stale_max))

    mode = values["POWERGATE_MODE"].strip().lower()
    if mode not in ("on", "off"):
        problems.append("POWERGATE_MODE must be 'on' or 'off', got %r" % values["POWERGATE_MODE"])

    endpoint = values["ENERGY_ENDPOINT"].strip()
    if mode == "on" and not endpoint:
        problems.append(
            "ENERGY_ENDPOINT is required when gating is on; use POWERGATE_MODE=off to bypass")
    if endpoint:
        parsed = urllib.parse.urlparse(endpoint)
        if parsed.scheme not in ("http", "https") or not parsed.netloc:
            problems.append("ENERGY_ENDPOINT must be an http(s) URL, got %r" % endpoint)

    upstream = values["UPSTREAM_BASE"].strip().rstrip("/")
    parsed_upstream = urllib.parse.urlparse(upstream)
    if parsed_upstream.scheme not in ("http", "https") or not parsed_upstream.netloc:
        problems.append("UPSTREAM_BASE must be an http(s) URL, got %r" % upstream)

    bind = values["POWERGATE_BIND"].strip()
    if not bind:
        problems.append("POWERGATE_BIND must not be empty")

    bypass = values["BYPASS_TOKEN"]
    if bypass and len(bypass) < 12:
        problems.append("BYPASS_TOKEN must be at least 12 characters or empty")
    elif bypass and len(bypass) < 16:
        warnings.append("BYPASS_TOKEN is shorter than 16 characters")

    model_small = values["MODEL_SMALL"].strip()
    model_large = values["MODEL_LARGE"].strip()
    if not model_small or not model_large:
        problems.append("MODEL_SMALL and MODEL_LARGE must not be empty")

    policy = Policy()
    raw_policy = values["POLICY_JSON"].strip()
    if raw_policy:
        try:
            policy = policy_from_json(raw_policy)
        except (ValueError, json.JSONDecodeError) as exc:
            problems.append("POLICY_JSON is not valid: %s" % exc)
        else:
            problems.extend("POLICY_JSON: " + problem for problem in policy.validate())

    if problems:
        raise ConfigError(problems)
    return Settings(
        bind=bind,
        port=port,
        mode=mode,
        upstream=upstream,
        endpoint=endpoint,
        timeout=timeout,
        ttl=ttl,
        stale_max=stale_max,
        bypass=bypass,
        models={"small": model_small, "large": model_large},
        policy=policy,
        warnings=tuple(warnings),
    )


def describe(settings: Settings) -> str:
    """What `--check` prints: enough to see a mistake without reading the code."""
    policy = settings.policy
    bypass = "set (%d chars)" % len(settings.bypass) if settings.bypass else "disabled"
    energy = "not configured (gating bypassed)" if not settings.endpoint else (
        "%s (timeout %gs, ttl %gs, stale after %gs)"
        % (settings.endpoint, settings.timeout, settings.ttl, settings.stale_max))
    lines = [
        "powergate config ok",
        "  bind            %s:%d" % (settings.bind, settings.port),
        "  upstream        %s" % settings.upstream,
        "  mode            %s" % settings.mode,
        "  energy          %s" % energy,
        "  models          small=%s large=%s"
        % (settings.models["small"], settings.models["large"]),
        "  policy          reserve %g W, small >= %g W, large >= %g W, batch >= %g W"
        % (policy.reserve_w, policy.small_threshold_w,
           policy.large_threshold_w, policy.batch_threshold_w),
        "  battery         floor %g %%, buffer %g %%"
        % (policy.battery_floor, policy.battery_buffer),
        "  bypass          %s" % bypass,
    ]
    return "\n".join(lines)
