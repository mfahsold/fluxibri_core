"""Validated configuration for the power gate.

Environment variables and an optional KEY=VALUE file become one Settings
object. `server.py --check` prints it, so a typo costs a second instead of a
systemd restart loop.

Precedence: the real environment wins over the file. That keeps a one-off
override on the command line a one-off.
"""

import json
import math
import re
import urllib.parse
from dataclasses import dataclass, field, replace
from typing import Dict, List, Optional, Tuple

if __package__:
    from . import network
    from .context_budget import COUNT_PATHS
    from .policy import DEFAULT_MODELS, ENERGY_CLASSES, Policy, policy_from_json
else:
    import network
    from context_budget import COUNT_PATHS
    from policy import DEFAULT_MODELS, ENERGY_CLASSES, Policy, policy_from_json

# Seconds one request to a channel may take. Derived from the energy class:
# a burst decodes for a while, a forward pass is one shot, voice is not
# proxied at all (its grant lives in /v1/session).
DEFAULT_TIMEOUTS = {"text": 600.0, "vision": 120.0, "voice": 30.0, "image": 600.0,
                    "model3d": 600.0}
LOCAL_HOST_GROUP = "local"
CHANNEL_ACCELERATORS = ("gpu", "npu", "cpu", "apple")
CHANNEL_SIZE_CLASSES = ("small", "medium", "large")

DEFAULTS = {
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
    # One source with the policy's tier defaults; a deployment overrides both.
    "MODEL_SMALL": DEFAULT_MODELS["small"],
    "MODEL_LARGE": DEFAULT_MODELS["large"],
    "POLICY_JSON": "",
    "CHANNELS_JSON": "",
    "MODEL_POOLS_JSON": "",
    "MODEL_VISION": "",
    "MODEL_VOICE": "",
    "VOICE_ALIAS": "",
}

KEYS = tuple(DEFAULTS)


class ConfigError(Exception):
    """Every problem found, not only the first one."""

    def __init__(self, problems: List[str]):
        self.problems = list(problems)
        super().__init__("; ".join(self.problems))


@dataclass(frozen=True)
class Channel:
    """One upstream the gate can talk to, and how much power it needs.

    base          http(s) URL prefix; OpenAI paths join like UPSTREAM_BASE
    capability    text | vision | voice | image | model3d; determines energy class
    timeout       seconds per request to this channel
    session_base  for voice: the URL a granted client contacts directly
    models        extra model names that route to this channel verbatim
    draw_w        watts the upstream burns while serving (0 = unknown);
                  required for energy accounting while a budget is set
    params        request fields merged into the JSON body (caller fields win)
    forced_tool_params  per-tool defaults for single, explicitly forced calls
    headers       request headers for this channel only: an upstream key the
                  caller never sees (for example a local server token).
                  A header the caller sent itself wins.
    host_group    physical host sharing exclusive image resources; declare
                  the remote group when the base is a loopback tunnel
    configured_io_host_group  optional explicit remote I/O host group (JSON key
                  "io_host_group"); keeps physical_group=="local" on voice
                  while identifying the remote board for voice-yield and grouping
    default       optional bool (capability=="text" only, at most one channel);
                  marks this text channel as the default route without requiring
                  the literal name "text"
    on_demand     opening the endpoint can load the worker; diagnostics
                  should use the gate inventory instead of probing directly
    text_only     accept plain text chat without tool protocol
    context_window and context_counter  qualified per-slot window and counting API for text chat
    context_margin_tokens  space for generation-side tokens omitted by the counter
    family        optional lowercase model-family tag ([a-z0-9._-])
    accelerator   optional hardware class: gpu | npu | cpu | apple
    size_class    optional parameter/footprint tier: small | medium | large
    """

    name: str
    base: str
    capability: str
    timeout: float
    session_base: str = ""
    models: tuple = ()
    draw_w: float = 0.0
    params: dict = ()  # dict at runtime; () keeps the dataclass hashable default
    headers: dict = ()  # same idiom: caller-visible intent merged here
    max_inflight: int = 0  # 0 retains the backend's own admission behavior
    forced_tool_params: dict = field(default_factory=dict, hash=False)
    host_group: str = ""
    configured_io_host_group: str = ""
    default: bool = False
    on_demand: bool = False
    text_only: bool = False
    context_window: int = 0
    context_counter: str = ""
    context_margin_tokens: int = 0
    family: str = ""
    accelerator: str = ""
    size_class: str = ""

    @property
    def energy_class(self) -> str:
        return ENERGY_CLASSES[self.capability]

    @property
    def physical_group(self) -> str:
        if self.host_group:
            return self.host_group
        hostname = urllib.parse.urlsplit(self.base).hostname
        # A voice grant covers the local audio path and its remote stages.
        if self.capability == "voice" or hostname in ("127.0.0.1", "::1", "localhost"):
            return LOCAL_HOST_GROUP
        return hostname or LOCAL_HOST_GROUP

    @property
    def io_host_group(self) -> str:
        """Remote physical host serving this channel's I/O, or empty if local.

        A voice grant always protects the local host against exclusive image
        renders via ``physical_group``. ``io_host_group`` additionally identifies
        the remote board hosting ASR/TTS so co-located burst text workers yield
        automatically while a voice session is active — and rejoin immediately
        once it ends.
        """
        if self.configured_io_host_group:
            return (
                ""
                if self.configured_io_host_group == LOCAL_HOST_GROUP
                else self.configured_io_host_group
            )
        if self.host_group and self.host_group != LOCAL_HOST_GROUP:
            return self.host_group
        hostname = urllib.parse.urlsplit(self.base).hostname
        if not hostname or hostname in ("127.0.0.1", "::1", "localhost"):
            return ""
        return hostname


@dataclass(frozen=True)
class PoolMember:
    model: str
    tools: Tuple[str, ...]
    text_only: bool = False
    quality_rank: Optional[int] = None
    floor: str = ""
    role: str = ""


@dataclass(frozen=True)
class ModelAlias:
    """A named group of workers a client can ask for by that name.

    A tier pool holds peers inside one tier's watt envelope and shares the
    load between them. An alias is an ordered list of workers of different
    strength: the strongest that is free answers, the others are the
    fallback. The name is what the client asks for.
    """

    name: str
    members: Tuple[PoolMember, ...]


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
    bypass: str
    models: Dict[str, str]
    policy: Policy
    channels: Dict[str, Channel]
    routes: Dict[str, tuple]  # advertised model name -> (channel name, upstream name)
    voice_model: str
    vision_model: str
    warnings: Tuple[str, ...] = ()
    model_pools: Dict[str, Tuple[PoolMember, ...]] = field(default_factory=dict)
    model_aliases: Dict[str, ModelAlias] = field(default_factory=dict)
    network_profile: dict = field(default_factory=dict)

    def route_for(self, model: str) -> tuple:
        """Where an advertised model is served; unknown names ride the text
        channel. `channel:model` is the spelled-out form of the same fact:
        it routes to that channel and the upstream sees the bare name — a
        client that says which machine should answer means it (the alias
        fields in MODEL_* accept this form since the first channel table)."""
        hit = self.routes.get(model)
        if hit:
            return hit
        channel_name, sep, bare = model.partition(":")
        if sep and bare and channel_name in self.channels:
            return channel_name, bare
        return self.default_channel().name, model

    def routes_model(self, model: str) -> bool:
        """True if route_for resolves model to an actual channel, not the
        default ride-through: either a name the table advertises or a
        `channel:model` form whose channel exists."""
        if model in self.routes:
            return True
        channel_name, sep, bare = model.partition(":")
        return bool(sep) and bool(bare) and channel_name in self.channels

    def default_channel(self) -> Channel:
        for channel in self.channels.values():
            if channel.capability == "text" and channel.default:
                return channel
        named = self.channels.get("text")
        if named is not None and named.capability == "text":
            return named
        for channel in self.channels.values():
            if channel.capability == "text":
                return channel
        raise AssertionError("config guarantees a text channel")

    def channel_for_capability(self, capability: str):
        for channel in self.channels.values():
            if channel.capability == capability:
                return channel
        return None

    def max_inflight(self, channel: Channel) -> int:
        # Text and vision can share one physical model server.
        return max(c.max_inflight for c in self.channels.values()
                   if c.base == channel.base)

    def _primary_model_for_channel(self, channel: Channel) -> str:
        for tier in ("large", "small"):
            model = self.models.get(tier, "")
            if model:
                ch_name, served = self.route_for(model)
                if ch_name == channel.name and served:
                    return served
        for _alias, (ch_name, served) in self.routes.items():
            if ch_name == channel.name and served:
                return served
        if channel.models:
            return channel.models[0]
        return self.models.get("large") or self.models.get("small") or ""

    def swarm_members(self) -> Tuple[PoolMember, ...]:
        """Dynamic capability pool spanning every configured text channel.

        An explicit ``swarm`` alias overrides this synthesis; otherwise every
        configured ``text`` channel participates automatically as nodes join
        or leave ``CHANNELS_JSON`` without static per-node reservation lists.
        """
        explicit = self.model_aliases.get("swarm")
        if explicit is not None:
            return explicit.members
        members: List[PoolMember] = []
        seen_channels = set()
        fleet = self.model_aliases.get("fleet")
        if fleet is not None:
            for member in fleet.members:
                ch_name, _served = self.route_for(member.model)
                ch = self.channels.get(ch_name)
                if ch is not None and ch.capability == "text" and ch_name not in seen_channels:
                    seen_channels.add(ch_name)
                    members.append(member)
        remaining = [
            ch for ch in self.channels.values()
            if ch.capability == "text" and ch.name not in seen_channels
        ]
        default_name = self.default_channel().name
        remaining.sort(key=lambda ch: (
            1 if ch.on_demand else 0,
            0 if ch.name == default_name else 1,
            -ch.context_window,
            ch.name,
        ))
        for ch in remaining:
            served = self._primary_model_for_channel(ch)
            if not served:
                continue
            seen_channels.add(ch.name)
            members.append(PoolMember("%s:%s" % (ch.name, served), (), text_only=ch.text_only,
                                       role=ch.capability))
        return tuple(members)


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
    if isinstance(number, float) and not math.isfinite(number):
        problems.append("%s must be finite" % key)
        return cast(DEFAULTS[key])
    if minimum is not None and number < minimum:
        problems.append("%s must be >= %s, got %s" % (key, minimum, number))
    return number


def load(environ: Dict[str, str], *, network_path=None) -> Settings:
    values = dict(DEFAULTS)
    for key in KEYS:
        if environ.get(key, "") != "":
            values[key] = environ[key]

    problems: List[str] = []
    warnings: List[str] = []
    try:
        profile = network.load(environ.get("FLUXIBRI_NETWORK_CONFIG") or network_path)
    except ValueError as error:
        raise ConfigError([str(error)]) from error

    def endpoint_for(url):
        try:
            return network.endpoint(url, profile)
        except ValueError as error:
            problems.append("Network endpoint: " + str(error))
            return url

    port = _number(values, "POWERGATE_PORT", int, problems, 1)
    if port > 65535:
        problems.append("POWERGATE_PORT must be <= 65535, got %d" % port)
    listen_backlog = _number(values, "POWERGATE_LISTEN_BACKLOG", int, problems, 1)
    if listen_backlog > 2**31 - 1:
        problems.append("POWERGATE_LISTEN_BACKLOG exceeds the socket backlog range")
    context_count_timeout = _number(
        values, "POWERGATE_CONTEXT_COUNT_TIMEOUT_S", float, problems, 0.1)
    energy_timeout = _number(values, "ENERGY_TIMEOUT", float, problems, 0.1)
    ttl = _number(values, "ENERGY_TTL", float, problems, 0.0)
    stale_max = _number(values, "ENERGY_STALE_MAX", float, problems, 0.0)
    if ttl > stale_max:
        problems.append(
            "ENERGY_TTL (%gs) must not exceed ENERGY_STALE_MAX (%gs)" % (ttl, stale_max))

    mode = values["POWERGATE_MODE"].strip().lower()
    if mode not in ("on", "off"):
        problems.append("POWERGATE_MODE must be 'on' or 'off', got %r" % values["POWERGATE_MODE"])

    endpoint = endpoint_for(values["ENERGY_ENDPOINT"].strip())
    if mode == "on" and not endpoint:
        problems.append(
            "ENERGY_ENDPOINT is required when gating is on; use POWERGATE_MODE=off to bypass")
    if endpoint:
        parsed = urllib.parse.urlparse(endpoint)
        if parsed.scheme not in ("http", "https") or not parsed.netloc:
            problems.append("ENERGY_ENDPOINT must be an http(s) URL, got %r" % endpoint)

    upstream = endpoint_for(values["UPSTREAM_BASE"].strip().rstrip("/"))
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
    # A code default is a guess about a deployment, not a fact.  Say it out
    # loud instead of silently routing to a model this house may not run.
    if not environ.get("MODEL_SMALL"):
        warnings.append("MODEL_SMALL is not set; using the default %r" % model_small)
    if not environ.get("MODEL_LARGE"):
        warnings.append("MODEL_LARGE is not set; using the default %r" % model_large)

    channels: Dict[str, Channel] = {}
    # Routing tables: names a client may ask for. Channel extras register
    # first, aliases below may not silently re-route them.
    routes: Dict[str, tuple] = {}
    models: Dict[str, str] = {}

    raw_channels = values["CHANNELS_JSON"].strip()
    if raw_channels:
        try:
            entries = json.loads(raw_channels)
        except ValueError as exc:
            problems.append("CHANNELS_JSON is not valid JSON: %s" % exc)
            entries = None
        if entries is not None:
            if not isinstance(entries, dict) or not entries:
                problems.append("CHANNELS_JSON must be a non-empty object of channels")
                entries = {}
            for name, entry in sorted(entries.items()):
                if not isinstance(entry, dict):
                    problems.append("channel %r must be an object" % name)
                    continue
                unknown = set(entry) - {"base", "capability", "timeout_s", "session_base",
                                        "models", "draw_w", "params", "headers",
                                        "max_inflight", "forced_tool_params", "host_group",
                                        "io_host_group", "default",
                                        "on_demand", "text_only", "context_window", "context_counter",
                                        "context_margin_tokens", "family", "accelerator", "size_class"}
                if unknown:
                    problems.append("channel %r has unknown keys: %s"
                                    % (name, ", ".join(sorted(unknown))))
                capability = str(entry.get("capability", ""))
                if capability not in ENERGY_CLASSES:
                    problems.append("channel %r: capability must be one of %s, got %r"
                                    % (name, ", ".join(sorted(ENERGY_CLASSES)), capability))
                    continue
                base = str(entry.get("base", "")).strip().rstrip("/")
                parsed_base = urllib.parse.urlparse(base)
                if parsed_base.scheme not in ("http", "https") or not parsed_base.netloc:
                    problems.append("channel %r: base must be an http(s) URL, got %r"
                                    % (name, entry.get("base", "")))
                    continue
                timeout = entry.get("timeout_s", DEFAULT_TIMEOUTS[capability])
                try:
                    timeout = float(timeout)
                except (TypeError, ValueError):
                    problems.append("channel %r: timeout_s must be a number, got %r"
                                    % (name, entry.get("timeout_s")))
                    continue
                if not math.isfinite(timeout) or timeout <= 0:
                    problems.append("channel %r: timeout_s must be > 0" % name)
                    continue
                extra = entry.get("models", []) or []
                if not isinstance(extra, list) or any(
                        not isinstance(m, str) or not m.strip() for m in extra):
                    problems.append("channel %r: models must be a list of names"
                                    % name)
                    continue
                draw = entry.get("draw_w", 0.0)
                try:
                    draw = float(draw)
                except (TypeError, ValueError):
                    problems.append("channel %r: draw_w must be a number, got %r"
                                    % (name, entry.get("draw_w")))
                    continue
                if not math.isfinite(draw) or draw < 0:
                    problems.append("channel %r: draw_w must be >= 0" % name)
                    continue
                params = entry.get("params", {}) or {}
                if not isinstance(params, dict) or any(
                        not isinstance(k, str) for k in params):
                    problems.append("channel %r: params must be an object of "
                                    "request fields" % name)
                    continue
                forced_params = entry.get("forced_tool_params", {})
                if not isinstance(forced_params, dict) or any(
                        not tool.strip() or not isinstance(fields, dict)
                        for tool, fields in forced_params.items()):
                    problems.append("channel %r: forced_tool_params must map tool names "
                                    "to objects of request fields" % name)
                    continue
                headers = entry.get("headers", {}) or {}
                if (not isinstance(headers, dict)
                        or any(not isinstance(k, str) or not isinstance(v, str)
                               for k, v in headers.items())):
                    problems.append("channel %r: headers must be an object of "
                                    "string name/value pairs" % name)
                    continue
                capacity = entry.get("max_inflight", 0)
                if type(capacity) is not int or capacity < 0:
                    problems.append("channel %r: max_inflight must be a nonnegative integer"
                                    % name)
                    continue
                host_group = entry.get("host_group", "")
                if "host_group" in entry and (not isinstance(host_group, str) or not re.fullmatch(
                        r"[a-z0-9][a-z0-9._-]{0,62}", host_group)):
                    problems.append("channel %r: host_group must be a lowercase host label" % name)
                    continue
                io_host_group = ""
                if "io_host_group" in entry:
                    raw_io_host_group = entry["io_host_group"]
                    if not isinstance(raw_io_host_group, str) or not re.fullmatch(
                            r"[a-z0-9][a-z0-9._-]{0,62}", raw_io_host_group):
                        problems.append("channel %r: io_host_group must be a lowercase host label" % name)
                        continue
                    io_host_group = raw_io_host_group
                is_default = False
                if "default" in entry:
                    raw_default = entry["default"]
                    if type(raw_default) is not bool:
                        problems.append("channel %r: default must be a boolean" % name)
                        continue
                    if capability != "text":
                        problems.append("channel %r: default is only allowed on text channels" % name)
                        continue
                    is_default = raw_default
                on_demand = entry.get("on_demand", False)
                if type(on_demand) is not bool:
                    problems.append("channel %r: on_demand must be a boolean" % name)
                    continue
                text_only = entry.get("text_only", False)
                if type(text_only) is not bool or (text_only and (capability != "text" or forced_params)):
                    problems.append("channel %r: text_only must be a boolean and requires a text channel without forced tools" % name)
                    continue
                window = entry.get("context_window", 0)
                counter = entry.get("context_counter", "")
                margin = entry.get("context_margin_tokens", 0)
                if (type(window) is not int or window < 0 or not isinstance(counter, str)
                        or (window and (capability != "text" or counter not in COUNT_PATHS))
                        or (counter and not window)):
                    problems.append("channel %r: set a positive per-slot context_window and "
                                    "a context_counter (chat or responses) on a text channel" % name)
                    continue
                if type(margin) is not int or margin < 0 or (margin and margin >= window):
                    problems.append("channel %r: context_margin_tokens must be nonnegative and "
                                    "leave room in context_window" % name)
                    continue
                family = ""
                if "family" in entry:
                    raw_family = entry["family"]
                    if not isinstance(raw_family, str) or not re.fullmatch(
                            r"[a-z0-9._-]+", raw_family):
                        problems.append(
                            "channel %r: family must be a non-empty lowercase ASCII tag ([a-z0-9._-])"
                            % name)
                        continue
                    family = raw_family
                accelerator = ""
                if "accelerator" in entry:
                    raw_accelerator = entry["accelerator"]
                    if (not isinstance(raw_accelerator, str)
                            or raw_accelerator not in CHANNEL_ACCELERATORS):
                        problems.append("channel %r: accelerator must be one of %s"
                                        % (name, ", ".join(CHANNEL_ACCELERATORS)))
                        continue
                    accelerator = raw_accelerator
                size_class = ""
                if "size_class" in entry:
                    raw_size_class = entry["size_class"]
                    if (not isinstance(raw_size_class, str)
                            or raw_size_class not in CHANNEL_SIZE_CLASSES):
                        problems.append("channel %r: size_class must be one of %s"
                                        % (name, ", ".join(CHANNEL_SIZE_CLASSES)))
                        continue
                    size_class = raw_size_class
                if capability == "image" and (parsed_base.hostname not in ("127.0.0.1", "::1")
                                              or parsed_base.username or not extra or draw <= 0 or capacity != 1):
                    problems.append("channel %r: image requires a loopback worker, model, positive draw_w and max_inflight 1" % name)
                    continue
                if capability == "image" and timeout < DEFAULT_TIMEOUTS[capability]:
                    problems.append("channel %r: image timeout_s must cover the worker deadline (at least %g)"
                                    % (name, DEFAULT_TIMEOUTS[capability]))
                    continue
                if capability == "model3d" and (parsed_base.hostname not in ("127.0.0.1", "::1")
                                                or parsed_base.username is not None
                                                or not extra or draw <= 0 or capacity < 1):
                    problems.append("channel %r: model3d requires a loopback worker, model, positive draw_w and max_inflight" % name)
                    continue
                channels[name] = Channel(name=name, base=endpoint_for(base), capability=capability,
                                         timeout=timeout,
                                         session_base=endpoint_for(str(entry.get("session_base", "")).rstrip("/")),
                                         models=tuple(m.strip() for m in extra),
                                         draw_w=draw, params=params, headers=headers,
                                         max_inflight=capacity, forced_tool_params=forced_params,
                                         host_group=host_group,
                                         configured_io_host_group=io_host_group,
                                         default=is_default,
                                         on_demand=on_demand, text_only=text_only,
                                         context_window=window, context_counter=counter,
                                         context_margin_tokens=margin, family=family,
                                         accelerator=accelerator, size_class=size_class)
                # Extra names ride straight to this channel, unrenamed; a clash
                # with an alias is caught where the alias binds.
                if capability != "model3d":
                    for m in channels[name].models:
                        routes.setdefault(m, (name, m))
                        models.setdefault(m, m)

    # Without CHANNELS_JSON the single UPSTREAM_BASE is the whole table, so an
    # existing deployment reads and runs unchanged.
    if not channels and not any("channel" in problem for problem in problems):
        channels["text"] = Channel(name="text", base=upstream, capability="text",
                                   timeout=DEFAULT_TIMEOUTS["text"])

    capacity_by_base = {}
    group_by_base = {}
    for channel in channels.values():
        if channel.capability != "voice":
            group = channel.physical_group
            if group_by_base.setdefault(channel.base, group) != group:
                problems.append("channel %r: host_group conflicts with a shared endpoint" % channel.name)
        if channel.max_inflight:
            previous = capacity_by_base.setdefault(channel.base, channel.max_inflight)
            if previous != channel.max_inflight:
                problems.append("channel %r: max_inflight conflicts with a shared endpoint"
                                % channel.name)

    text_channels = [c for c in channels.values() if c.capability == "text"]
    if channels and not text_channels:
        problems.append("CHANNELS_JSON must carry at least one channel with capability text")
    explicit_defaults = [c for c in text_channels if c.default]
    if len(explicit_defaults) > 1:
        problems.append(
            "at most one text channel may set default=true (found: %s)"
            % ", ".join(sorted(c.name for c in explicit_defaults)))
    named = [c for c in text_channels if c.name == "text"]
    if len(explicit_defaults) == 1:
        default_text = explicit_defaults[0]
    elif named:
        default_text = named[0]
    elif len(text_channels) == 1:
        default_text = text_channels[0]
    else:
        default_text = None
    if text_channels and default_text is None and len(explicit_defaults) <= 1:
        problems.append(
            "with several text channels one must set default=true or be named 'text' (the default route)")

    def resolve_alias(key: str, raw: str, want: str):
        """`channel:model` or a bare model name -> (Channel, upstream name)."""
        raw = raw.strip()
        if not raw:
            return None
        channel_name, sep, model = raw.partition(":")
        if sep:
            channel = channels.get(channel_name)
            if channel is None:
                problems.append("%s refers to unknown channel %r" % (key, channel_name))
                return None
            effective = want or "text"  # plain aliases are chat models: text only
            if channel.capability != effective:
                problems.append("%s: channel %r is %s, but this alias needs %s"
                                % (key, channel_name, channel.capability, effective))
                return None
            if not model:
                problems.append("%s: %r has no model name after the colon" % (key, raw))
                return None
            return channel, model
        if want:
            candidates = [c for c in channels.values() if c.capability == want]
            if len(candidates) != 1:
                problems.append(
                    "%s: model on a %s capability needs the 'channel:model' form "
                    "(channels: %s)" % (key, want, ", ".join(sorted(c.name for c in candidates))
                                        or "none configured"))
                return None
            return candidates[0], raw
        if default_text is None:
            problems.append("%s: no default text channel to resolve %r" % (key, raw))
            return None
        return default_text, raw

    voice_model = vision_model = ""

    def bind_alias(key: str, raw: str, want: str, alias: str):
        resolved = resolve_alias(key, raw, want)
        if resolved is None:
            return
        channel, model = resolved
        # The client sees the model name, so that is the routing key: decide()
        # answers with a name, and the server looks the channel up by it.
        # A unified multimodal server (e.g. Gemma 4 MLX on one port) may serve
        # both text and vision on the same base URL when the second alias spells
        # out its channel (`vision:model`); keep the qualified key in routes so
        # each capability keeps its own energy class without loading two copies.
        if model in routes and routes[model] != (channel.name, model):
            existing = channels.get(routes[model][0])
            qualified = "%s:%s" % (channel.name, model)
            if (":" in raw and existing is not None
                    and existing.base == channel.base
                    and existing.capability != channel.capability):
                routes[qualified] = (channel.name, model)
                models[alias] = qualified
                return
            problems.append("%s: model %r is already routed to channel %r by another alias"
                            % (key, model, routes[model][0]))
            return
        routes[model] = (channel.name, model)
        models[alias] = model

    bind_alias("MODEL_SMALL", model_small, "", "small")
    bind_alias("MODEL_LARGE", model_large, "", "large")
    vision_alias = values["MODEL_VISION"].strip()
    if vision_alias:
        bind_alias("MODEL_VISION", vision_alias, "vision", "vision")
        vision_model = models.get("vision", "")
    # VOICE_ALIAS is the honest spelling since 2026-12-01: what a voice
    # session meters is the chain (ear, brain, mouth), not a model.
    # MODEL_VOICE keeps working for household files already written — the
    # sacred ones are never edited from under a running gate.
    voice_alias = values["VOICE_ALIAS"].strip()
    if not voice_alias and values["MODEL_VOICE"].strip():
        voice_alias = values["MODEL_VOICE"].strip()
        warnings.append("MODEL_VOICE is renamed VOICE_ALIAS; the old key "
                        "still works (voice is a session of workers now)")
    if voice_alias:
        bind_alias("VOICE_ALIAS", voice_alias, "voice", "voice")
        voice_model = models.get("voice", "")

    if any(c.capability == "voice" for c in channels.values()) and not voice_model:
        problems.append("a voice channel is configured but VOICE_ALIAS "
                        "(or legacy MODEL_VOICE) is empty; "
                        "sessions would have a door with no room behind it")
    if any(c.capability == "vision" for c in channels.values()) and not vision_model:
        problems.append("a vision channel is configured but MODEL_VISION is empty")
    for channel in channels.values():
        if channel.capability == "model3d":
            conflicts = sorted(set(channel.models) & (set(routes) | {"agent", "fluxibri-small"}))
            if conflicts:
                problems.append("channel %r: model3d models overlap ordinary chat names: %s"
                                % (channel.name, ", ".join(conflicts)))


    policy = Policy()
    raw_policy = values["POLICY_JSON"].strip()
    if raw_policy:
        try:
            policy = policy_from_json(raw_policy)
        except (ValueError, json.JSONDecodeError) as exc:
            problems.append("POLICY_JSON is not valid: %s" % exc)
        else:
            problems.extend("POLICY_JSON: " + problem for problem in policy.validate())

    if policy.background_energy_budget_wh > 0:
        for channel in channels.values():
            if channel.capability == "text" and channel.draw_w <= 0:
                warnings.append(
                    "channel %r has no draw_w: background requests on it are "
                    "refused while the energy budget is set" % channel.name)

    model_pools, model_aliases = _load_model_pools(values["MODEL_POOLS_JSON"], models,
                                                    routes, channels, problems)
    if problems:
        raise ConfigError(problems)
    return Settings(
        bind=bind,
        port=port,
        listen_backlog=listen_backlog,
        context_count_timeout_s=context_count_timeout,
        mode=mode,
        upstream=default_text.base if default_text else upstream,
        endpoint=endpoint,
        timeout=energy_timeout,
        ttl=ttl,
        stale_max=stale_max,
        bypass=bypass,
        models=models,
        policy=policy,
        channels=channels,
        routes=routes,
        voice_model=voice_model,
        vision_model=vision_model,
        warnings=tuple(warnings),
        model_pools=model_pools,
        model_aliases=model_aliases,
        network_profile=network.active(profile),
    )


def _pool_member(raw, label, problems):
    """One pool or alias member: a model name with its tool requirements."""
    allowed = {"model", "tools", "text_only", "quality_rank", "floor", "role"}
    if not isinstance(raw, dict) or set(raw) - allowed:
        problems.append("%s member must have model and may set tools, text_only, "
                        "quality_rank, floor or role" % label)
        return None
    model = raw.get("model")
    tools = raw.get("tools", [])
    text_only = raw.get("text_only", False)
    if (not isinstance(model, str) or not model.strip() or model.strip() != model
            or not isinstance(tools, list)
            or any(not isinstance(tool, str) or not tool.strip()
                   or tool.strip() != tool for tool in tools)):
        problems.append("%s needs a model name and a list of tool names" % label)
        return None
    if type(text_only) is not bool or (text_only and tools):
        problems.append("%s text_only must be a boolean and cannot be enabled with "
                        "forced tools" % label)
        return None
    quality_rank = None
    if "quality_rank" in raw:
        quality_rank = raw["quality_rank"]
        if type(quality_rank) is not int or quality_rank < 0:
            problems.append("%s quality_rank must be a nonnegative integer" % label)
            return None
    floor = ""
    if "floor" in raw:
        floor = raw["floor"]
        if not isinstance(floor, str) or floor not in ("small", "large"):
            problems.append("%s floor must be 'small' or 'large'" % label)
            return None
    role = ""
    if "role" in raw:
        role = raw["role"]
        if not isinstance(role, str) or not role.strip() or role.strip() != role:
            problems.append("%s role must be a non-empty label" % label)
            return None
    return PoolMember(model, tuple(tools), text_only, quality_rank, floor, role)


def _member_target(member, routes, channels):
    """Where a member runs: an explicit channel:model, or an advertised name."""
    channel_name, sep, served = member.model.partition(":")
    channel = channels.get(channel_name) if sep else None
    if channel and served in channel.models:
        return channel.name, served
    return routes.get(member.model)


def _load_model_pools(raw, models, routes, channels, problems):
    """Validate opt-in peers against their tier's existing power envelope."""
    if not raw.strip():
        return {}, {}
    try:
        entries = json.loads(raw)
    except ValueError as exc:
        problems.append("MODEL_POOLS_JSON is not valid JSON: %s" % exc)
        return {}, {}
    if not isinstance(entries, dict) or set(entries) - {"small", "large", "aliases"}:
        problems.append("MODEL_POOLS_JSON must be an object with small or large keys "
                        "and an optional aliases object")
        return {}, {}

    pools = {}
    for tier, members in entries.items():
        if tier == "aliases":
            continue
        if not isinstance(members, list):
            problems.append("MODEL_POOLS_JSON %s pool must be a list" % tier)
            continue
        primary = routes.get(models.get(tier, ""))
        configured = []
        seen = {primary}
        for raw_member in members:
            member = _pool_member(raw_member, "MODEL_POOLS_JSON %s" % tier, problems)
            if member is None:
                continue
            target = _member_target(member, routes, channels)
            if target not in seen and target and primary:
                channel = channels[target[0]]
                if (channel.capability == "text" and not (channel.text_only and member.tools)
                        and 0 < channel.draw_w
                        and channel.max_inflight > 0):
                    seen.add(target)
                    member = replace(
                        member,
                        floor=tier if not member.floor else member.floor,
                        role=member.role or channel.capability,
                    )
                    configured.append(member)
                    continue
            problems.append("MODEL_POOLS_JSON %s model %r must be a distinct configured text "
                            "route with max_inflight and a measured draw_w"
                            % (tier, member.model))
        pools[tier] = tuple(configured)

    aliases = {}
    if "aliases" not in entries:
        return pools, aliases
    raw_aliases = entries["aliases"]
    if not isinstance(raw_aliases, dict):
        problems.append("MODEL_POOLS_JSON aliases must be an object")
        return pools, aliases
    for name, members in raw_aliases.items():
        label = "MODEL_POOLS_JSON alias %r" % name
        if (not isinstance(name, str) or not name.strip() or name != name.strip()
                or name in models or name in routes):
            problems.append("%s needs a name that is neither a tier nor a model" % label)
            continue
        if not isinstance(members, list) or not members:
            problems.append("%s must be a non-empty list of members" % label)
            continue
        configured = []
        seen = set()
        for raw_member in members:
            member = _pool_member(raw_member, label, problems)
            if member is None:
                continue
            target = _member_target(member, routes, channels)
            if target and target not in seen:
                channel = channels[target[0]]
                if (channel.capability == "text" and 0 < channel.draw_w
                        and channel.max_inflight > 0):
                    seen.add(target)
                    member = replace(member, role=member.role or channel.capability)
                    configured.append(member)
                    continue
            problems.append("%s model %r must be a distinct configured text route "
                            "with max_inflight and a measured draw_w"
                            % (label, member.model))
        if configured:
            aliases[name] = ModelAlias(name, tuple(configured))
    return pools, aliases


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
        "  listen backlog  %d" % settings.listen_backlog,
        "  context count   timeout %gs" % settings.context_count_timeout_s,
        "  upstream        %s" % settings.upstream,
        "  channels        " + ", ".join(
            "%s(%s/%s)" % (c.name, c.capability, c.energy_class)
            for c in settings.channels.values()),
        "  session         %s" % ("voice via VOICE_ALIAS=%s" % settings.voice_model
                                  if settings.voice_model else "no voice channel"),
        "  mode            %s" % settings.mode,
        "  energy          %s" % energy,
        "  models          small=%s large=%s"
        % (settings.models["small"], settings.models["large"]),
        "  model peers     " + (", ".join(
            "%s=%s" % (tier, "/".join(member.model for member in members))
            for tier, members in settings.model_pools.items() if members) or "none"),
        "  policy          reserve %g W, small >= %g W, large >= %g W, batch >= %g W"
        % (policy.reserve_w, policy.small_threshold_w,
           policy.large_threshold_w, policy.batch_threshold_w),
        "  retry           interactive %d s, scarcity %d s, background %d s; low PV below %g W"
        % (policy.interactive_retry_after_s, policy.scarcity_retry_after_s,
           policy.background_retry_after_s, policy.low_production_w),
        "  battery         floor %g %%, buffer %g %%"
        % (policy.battery_floor, policy.battery_buffer),
        "  green grid      %s" % (
            "enabled (renewable >= %g %%, price <= %g EUR/kWh, co2 <= %g g/kWh)"
            % (policy.green_grid_min_renewable_pct,
               policy.green_grid_max_price_eur_kwh,
               policy.green_grid_max_co2_g_kwh)
            if policy.allow_green_grid else "disabled"
        ),
        "  budget          %g Wh/day background"
        % policy.background_energy_budget_wh if policy.background_energy_budget_wh
        else "  budget          none (power thresholds only)",
        "  bypass          %s" % bypass,
    ]
    return "\n".join(lines)
