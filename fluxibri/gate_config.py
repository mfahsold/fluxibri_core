"""Thin Python client bridge to the single-authority Rust Powergate CLI.

All configuration validation, policy evaluation, and fleet dispatch live in
`rust-gate/` (`fluxibri-gate`). This module parses KEY=VALUE env files and
delegates validation and pure evaluation to `fluxibri-gate --check`,
`--eval-policy`, and `--eval-fleet`, failing closed if the binary is absent.
"""

from __future__ import annotations

from dataclasses import asdict, dataclass, field
import json
import os
from pathlib import Path
import shutil
import subprocess
from typing import Any, Dict, Iterable, List, Mapping, Optional, Tuple


REPO_ROOT = Path(__file__).resolve().parents[1]

DEFAULT_MODELS = {"small": "qwen3.5-4b", "large": "mlx-community/gemma-4-12B-it-4bit"}

DEFAULTS: Dict[str, str] = {
    "POWERGATE_BIND": "127.0.0.1",
    "POWERGATE_PORT": "8091",
    "POWERGATE_LISTEN_BACKLOG": "32",
    "POWERGATE_CONTEXT_COUNT_TIMEOUT_S": "5",
    "POWERGATE_MODE": "on",
    "UPSTREAM_BASE": "http://127.0.0.1:8080/v1",
    "ENERGY_ENDPOINT": "",
    "ENERGY_TIMEOUT": "3",
    "ENERGY_TTL": "10",
    "ENERGY_STALE_MAX": "30",
    "BYPASS_TOKEN": "",
    "MODEL_SMALL": DEFAULT_MODELS["small"],
    "MODEL_LARGE": DEFAULT_MODELS["large"],
    "POLICY_JSON": "",
    "CHANNELS_JSON": "",
    "MODEL_POOLS_JSON": "",
    "MODEL_VISION": "",
    "MODEL_VOICE": "",
    "VOICE_ALIAS": "",
}


class ConfigError(Exception):
    """Configuration validation failure reported by `fluxibri-gate`."""

    def __init__(self, problems: List[str]):
        self.problems = list(problems)
        super().__init__("; ".join(self.problems))


@dataclass(frozen=True)
class Policy:
    reserve_w: float = 100.0
    small_threshold_w: float = 100.0
    large_threshold_w: float = 450.0
    batch_threshold_w: float = 900.0
    small_max_tokens: int = 512
    large_max_tokens: int = 2048
    batch_max_tokens: int = 8192
    battery_floor: float = 30.0
    battery_buffer: float = 70.0
    cheap_price_eur_kwh: float = 0.15
    allow_cheap_grid: bool = False
    allow_green_grid: bool = False
    green_grid_min_renewable_pct: float = 75.0
    green_grid_max_co2_g_kwh: float = 150.0
    green_grid_max_price_eur_kwh: float = 0.05
    voice_min_surplus_w: float = 300.0
    voice_draw_w: float = 20.0
    voice_max_minutes: int = 10
    voice_quality_draw_w: float = 0.0
    voice_quality_min_surplus_w: float = 0.0
    background_energy_budget_wh: float = 0.0
    vision_min_surplus_w: float = 150.0
    burst_min_surplus_w: float = 500.0
    background_retry_after_s: int = 900
    low_production_w: float = 50.0
    interactive_retry_after_s: int = 120
    scarcity_retry_after_s: int = 300
    model3d_max_tokens: int = 4096

    def to_dict(self) -> Dict[str, Any]:
        return asdict(self)


@dataclass(frozen=True)
class Decision:
    allowed: bool
    tier: str
    model: str
    max_tokens: int
    reason: str
    retry_after_s: int
    surplus_w: float
    seconds: int = 0
    job_class: str = "interactive"


@dataclass(frozen=True)
class Channel:
    name: str
    base: str
    capability: str
    timeout: float
    energy_class: str = "burst"
    session_base: str = ""
    models: Tuple[str, ...] = ()
    draw_w: float = 0.0
    params: Dict[str, Any] = field(default_factory=dict, hash=False)
    forced_tool_params: Dict[str, Any] = field(default_factory=dict, hash=False)
    max_inflight: int = 0
    max_slots: int = 0
    host_group: str = ""
    io_host_group: str = ""
    physical_group: str = "local"
    default: bool = False
    on_demand: bool = False
    text_only: bool = False
    context_window: int = 0
    context_counter: str = ""
    context_margin_tokens: int = 0
    family: str = ""
    accelerator: str = ""
    size_class: str = ""


@dataclass(frozen=True)
class PoolMember:
    model: str
    tools: Tuple[str, ...] = ()
    text_only: bool = False
    quality_rank: Optional[int] = None
    floor: str = ""
    role: str = ""


@dataclass(frozen=True)
class ModelAlias:
    name: str
    members: Tuple[PoolMember, ...]
    ordered: bool = True


@dataclass(frozen=True)
class Settings:
    bind: str
    port: int
    listen_backlog: int
    context_count_timeout_s: float
    mode: str
    upstream: str
    endpoint: str
    timeout: float
    ttl: float
    stale_max: float
    models: Dict[str, str]
    policy: Policy
    channels: Dict[str, Channel]
    routes: Dict[str, Tuple[str, str]]
    voice_model: str
    vision_model: str
    model_pools: Dict[str, Tuple[PoolMember, ...]] = field(default_factory=dict)
    model_aliases: Dict[str, ModelAlias] = field(default_factory=dict)
    network_profile: Dict[str, Any] = field(default_factory=dict)
    _default_channel_name: str = ""
    _swarm_members: Tuple[PoolMember, ...] = ()

    def default_channel(self) -> Channel:
        if self._default_channel_name in self.channels:
            return self.channels[self._default_channel_name]
        for ch in self.channels.values():
            if ch.capability == "text":
                return ch
        raise AssertionError("config guarantees a text channel")

    def swarm_members(self) -> Tuple[PoolMember, ...]:
        return self._swarm_members

    def route_for(self, model: str) -> Tuple[str, str]:
        hit = self.routes.get(model)
        if hit:
            return hit
        channel_name, sep, bare = model.partition(":")
        if sep and bare and channel_name in self.channels:
            return channel_name, bare
        return self.default_channel().name, model

    def routes_model(self, model: str) -> bool:
        if model in self.routes:
            return True
        channel_name, sep, bare = model.partition(":")
        return bool(sep) and bool(bare) and channel_name in self.channels

    def channel_for_capability(self, capability: str) -> Optional[Channel]:
        for ch in self.channels.values():
            if ch.capability == capability:
                return ch
        return None


def gate_binary(repo_root: Optional[Path] = None) -> Path:
    """Locate the production Rust `fluxibri-gate` binary; fail closed if absent."""
    override = os.environ.get("FLUXIBRI_GATE_BIN", "").strip()
    if override:
        path = Path(override).expanduser()
        if path.is_file() and os.access(path, os.X_OK):
            return path
        raise ConfigError([f"FLUXIBRI_GATE_BIN is not an executable file: {override}"])
    root = repo_root or REPO_ROOT
    release = root / "build" / "cargo.noindex" / "release" / "fluxibri-gate"
    debug = root / "build" / "cargo.noindex" / "debug" / "fluxibri-gate"
    built = [p for p in (release, debug) if p.is_file() and os.access(p, os.X_OK)]
    if len(built) == 2:
        # Prefer the fresher build so local dev changes are never shadowed by a stale release binary.
        return debug if debug.stat().st_mtime_ns > release.stat().st_mtime_ns else release
    if built:
        return built[0]
    found = shutil.which("fluxibri-gate")
    if found:
        return Path(found)
    raise ConfigError(["fluxibri-gate binary not found; build it with `make rust-gate`"])


def read_env_file(path: str) -> Dict[str, str]:
    """Parse KEY=VALUE lines the way systemd's EnvironmentFile does."""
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


def _encode_env_stdin(values: Mapping[str, str]) -> str:
    lines: List[str] = []
    for key, raw_value in values.items():
        if raw_value is None:
            continue
        value = str(raw_value)
        if value == "":
            continue
        if "\n" in value or "\r" in value:
            if key in ("CHANNELS_JSON", "POLICY_JSON", "MODEL_POOLS_JSON"):
                value = value.replace("\r", " ").replace("\n", " ")
            else:
                raise ConfigError([f"{key} must not contain newlines"])
        if len(value) >= 2 and value[0] == value[-1] and value[0] in "'\"":
            quote = "'" if value[0] == '"' else '"'
            value = f"{quote}{value}{quote}"
        lines.append(f"{key}={value}")
    return "\n".join(lines) + ("\n" if lines else "")


def _parse_member(raw: Mapping[str, Any]) -> PoolMember:
    return PoolMember(
        model=str(raw["model"]),
        tools=tuple(str(t) for t in (raw.get("tools") or ())),
        text_only=bool(raw.get("text_only", False)),
        quality_rank=raw.get("quality_rank"),
        floor=str(raw.get("floor") or ""),
        role=str(raw.get("role") or ""),
    )


def _policy_from_dict(raw: Mapping[str, Any]) -> Policy:
    known = set(Policy.__dataclass_fields__)
    return Policy(**{k: v for k, v in raw.items() if k in known})


def load(values: Mapping[str, str], *, network_path: Any = None) -> Settings:
    """Validate and materialize Powergate settings via `fluxibri-gate --check --json`."""
    binary = gate_binary()
    env_text = _encode_env_stdin(values)
    cmd = [str(binary), "--check", "--json", "--env-only", "--env", "-"]
    if network_path is not None:
        cmd.extend(["--network", str(network_path)])
    try:
        result = subprocess.run(
            cmd, input=env_text, text=True, capture_output=True, timeout=15, check=False,
        )
    except (OSError, subprocess.TimeoutExpired) as error:
        raise ConfigError([f"failed to run fluxibri-gate --check: {error}"]) from error
    try:
        data = json.loads(result.stdout) if result.stdout.strip() else {}
    except ValueError as error:
        raise ConfigError([f"invalid JSON from fluxibri-gate --check: {result.stderr.strip() or error}"]) from error
    if result.returncode != 0 or not data.get("ok"):
        problems = data.get("problems")
        if isinstance(problems, list) and problems:
            raise ConfigError([str(p) for p in problems])
        raise ConfigError([result.stderr.strip() or "Powergate configuration rejected"])

    channels: Dict[str, Channel] = {}
    for name, ch in (data.get("channels") or {}).items():
        channels[name] = Channel(
            name=name,
            base=str(ch["base"]),
            capability=str(ch["capability"]),
            timeout=float(ch["timeout"]),
            energy_class=str(ch.get("energy_class") or "burst"),
            session_base=str(ch.get("session_base") or ""),
            models=tuple(str(m) for m in (ch.get("models") or ())),
            draw_w=float(ch.get("draw_w") or 0.0),
            params=dict(ch.get("params") or {}),
            forced_tool_params=dict(ch.get("forced_tool_params") or {}),
            max_inflight=int(ch.get("max_inflight") or ch.get("max_slots") or 0),
            max_slots=int(ch.get("max_slots") or ch.get("max_inflight") or 0),
            host_group=str(ch.get("host_group") or ""),
            io_host_group=str(ch.get("io_host_group") or ""),
            physical_group=str(ch.get("physical_group") or "local"),
            default=bool(ch.get("default", False)),
            on_demand=bool(ch.get("on_demand", False)),
            text_only=bool(ch.get("text_only", False)),
            context_window=int(ch.get("context_window") or 0),
            context_counter=str(ch.get("context_counter") or ""),
            context_margin_tokens=int(ch.get("context_margin_tokens") or 0),
            family=str(ch.get("family") or ""),
            accelerator=str(ch.get("accelerator") or ""),
            size_class=str(ch.get("size_class") or ""),
        )

    routes = {
        str(model): (str(pair[0]), str(pair[1]))
        for model, pair in (data.get("routes") or {}).items()
    }
    model_pools = {
        str(tier): tuple(_parse_member(m) for m in members)
        for tier, members in (data.get("model_pools") or {}).items()
    }
    model_aliases = {
        str(name): ModelAlias(
            name=str(name),
            members=tuple(_parse_member(m) for m in (alias.get("members") or ())),
            ordered=bool(alias.get("ordered", True)),
        )
        for name, alias in (data.get("model_aliases") or {}).items()
    }
    swarm_members = tuple(_parse_member(m) for m in (data.get("swarm_members") or ()))
    raw_net = data.get("network_profile") or {}
    network_profile = {
        "mode": str(raw_net.get("mode") or "lan"),
        "revision": str(raw_net.get("revision") or ""),
    }
    return Settings(
        bind=str(data["bind"]),
        port=int(data["port"]),
        listen_backlog=int(data.get("listen_backlog") or 32),
        context_count_timeout_s=float(data.get("context_count_timeout_s") or 5.0),
        mode=str(data["mode"]),
        upstream=str(data.get("upstream") or ""),
        endpoint=str(data.get("endpoint") or ""),
        timeout=float(data.get("timeout") or 3.0),
        ttl=float(data.get("ttl") or 10.0),
        stale_max=float(data.get("stale_max") or 30.0),
        models={str(k): str(v) for k, v in (data.get("models") or {}).items()},
        policy=_policy_from_dict(data.get("policy") or {}),
        channels=channels,
        routes=routes,
        voice_model=str(data.get("voice_model") or ""),
        vision_model=str(data.get("vision_model") or ""),
        model_pools=model_pools,
        model_aliases=model_aliases,
        network_profile=network_profile,
        _default_channel_name=str(data.get("default_channel") or ""),
        _swarm_members=swarm_members,
    )


def _run_jsonl_batch(flag: str, rows: Iterable[Mapping[str, Any]], *, timeout: float) -> List[Dict[str, Any]]:
    items = list(rows)
    if not items:
        return []
    binary = gate_binary()
    payload = "".join(json.dumps(item) + "\n" for item in items)
    result = subprocess.run(
        [str(binary), flag],
        input=payload,
        text=True,
        capture_output=True,
        timeout=timeout,
        check=False,
    )
    if result.returncode != 0:
        raise RuntimeError(f"fluxibri-gate {flag} failed: {result.stderr.strip() or result.returncode}")
    lines = result.stdout.splitlines()
    if len(lines) != len(items):
        raise RuntimeError(f"fluxibri-gate {flag} returned {len(lines)} rows for {len(items)} inputs")
    return [json.loads(line) for line in lines]


def eval_policy_batch(rows: Iterable[Mapping[str, Any]], *, timeout: float = 30.0) -> List[Dict[str, Any]]:
    """Evaluate a batch of policy/telemetry rows via one `fluxibri-gate --eval-policy` process."""
    return _run_jsonl_batch("--eval-policy", rows, timeout=timeout)


def eval_fleet_batch(rows: Iterable[Mapping[str, Any]], *, timeout: float = 60.0) -> List[Dict[str, Any]]:
    """Evaluate a batch of fleet dispatch rows via one `fluxibri-gate --eval-fleet` process."""
    return _run_jsonl_batch("--eval-fleet", rows, timeout=timeout)


class PolicyEvaluator:
    """Persistent line-buffered `fluxibri-gate --eval-policy` subprocess for trace replays."""

    def __init__(self):
        binary = gate_binary()
        self._proc = subprocess.Popen(
            [str(binary), "--eval-policy"],
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
            bufsize=1,
        )

    def evaluate(self, row: Mapping[str, Any]) -> Dict[str, Any]:
        if self._proc.poll() is not None or self._proc.stdin is None or self._proc.stdout is None:
            raise RuntimeError("fluxibri-gate --eval-policy process is not running")
        self._proc.stdin.write(json.dumps(row) + "\n")
        self._proc.stdin.flush()
        line = self._proc.stdout.readline()
        if not line:
            stderr = self._proc.stderr.read() if self._proc.stderr else ""
            raise RuntimeError(f"fluxibri-gate --eval-policy exited unexpectedly: {stderr.strip()}")
        return json.loads(line)

    def close(self) -> None:
        proc = getattr(self, "_proc", None)
        if proc is None:
            return
        try:
            if proc.stdin and not proc.stdin.closed:
                proc.stdin.close()
        except OSError:
            pass
        try:
            proc.wait(timeout=3)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.wait()
        for stream in (proc.stdout, proc.stderr):
            try:
                if stream and not stream.closed:
                    stream.close()
            except OSError:
                pass
        self._proc = None

    def __enter__(self) -> "PolicyEvaluator":
        return self

    def __exit__(self, *_exc: Any) -> None:
        self.close()

    def __del__(self) -> None:
        self.close()
