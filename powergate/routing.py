"""Pure model selection: request plus verdict in, one Route out.

``Handler.proxy`` used to decide capability, tier, named-model overrides and
channel in one 200-line method.  This module is the whole decision as a total,
deterministic function over its inputs - no sockets, no clock - so every
branch is a unit test and the decision log is derived from the result instead
of being written in parallel.

The precedence is fixed (docs/architecture.md):

1. content picks the capability (an image part means vision; voice is a
   session, so its model name on a chat request is a 400);
2. surplus picks the tier (``policy.decide``);
3. a named model stays only within the granted watts;
4. the channel table routes the served name or supplies eligible same-tier
   peers for admission before dispatch.
"""

from __future__ import annotations

from dataclasses import dataclass, replace as _replace
from typing import Any, Dict, Optional, Tuple

from config import Channel, Settings
from policy import Decision, decide, decide_image, decide_vision


# The gate's text tiers, ordered. A declared requirement is a floor, never a
# reservation: the energy verdict still decides whether the floor is paid.
# Local on purpose: powergate deploys without the harness package and cannot
# import fluxibri.task_profile. The order is the same contract on both sides.
TIER_RANK = {"idle": 0, "small": 1, "large": 2}
SMALL_ROUTE = "fluxibri-small"
AUTO_ROUTE = "agent"
SWARM_ROUTE = "swarm"
CHAT_COMPLETIONS_PATH = "/v1/chat/completions"
MODEL3D_TASK = "model3d"
# Known image endpoints (for docs/tests). Routing accepts any /v1/images/* path
# so new image operations can be added by workers without a gate code change.
IMAGE_PATHS = ("/v1/images/generations", "/v1/images/edits")


def is_image_path(path: str) -> bool:
    return isinstance(path, str) and path.startswith("/v1/images/")


@dataclass(frozen=True)
class Route:
    """One selection result: what to run, where, or why not."""

    capability: str
    requested: str
    decision: Optional[Decision] = None
    channel: Optional[Channel] = None
    served_model: str = ""
    named_note: str = ""
    required_tier: str = ""
    refused: bool = False       # the gate said no: answer with its verdict
    stale: bool = False
    status: int = 200
    error_type: str = ""
    error_message: str = ""
    retry_after_s: int = 0
    pool: str = ""
    pool_peer: bool = False
    quality_rank: Optional[int] = None
    candidate_count: Optional[int] = None
    rejected: Optional[Tuple[str, ...]] = None
    warm: Optional[bool] = None
    score: Optional[str] = None

    def upstream_payload(self, request: dict) -> dict:
        """Apply the selected worker defaults and the actual completion grant."""
        payload = dict(request, model=self.served_model)
        tool = forced_single_tool(request)
        for key, value in self.channel.forced_tool_params.get(tool, {}).items():
            payload.setdefault(key, value)
        for key, value in (self.channel.params or {}).items():
            payload.setdefault(key, value)
        if self.decision and self.decision.max_tokens:
            limits = (payload.get("max_tokens"), payload.pop("max_completion_tokens", None))
            payload["max_tokens"] = min([self.decision.max_tokens] +
                                        [n for n in limits if type(n) is int and n > 0])
        return payload

    def log_fields(self) -> Dict[str, Any]:
        """The decision-log fields, from the one place that knows them."""
        decision = self.decision
        fields = {
            "capability": self.capability,
            "requested": self.requested or "-",
            "model": self.served_model or (decision.model if decision else "-"),
            "channel": self.channel.name if self.channel else None,
            "tier": decision.tier if decision else "-",
            "required": self.required_tier or None,
            "allowed": self.status < 400,
            "surplus_w": decision.surplus_w if decision else None,
            "reason": (self.error_message if self.status >= 400 and not self.refused
                       else decision.reason if decision else "gating bypassed"),
            "retry_after_s": (self.retry_after_s
                              if self.status >= 400 else None),
            "named": self.named_note or None,
            "pool": self.pool or None,
            "pool_peer": self.pool_peer or None,
        }
        if self.candidate_count is not None:
            fields["candidate_count"] = self.candidate_count
        if self.rejected:
            fields["rejected"] = ",".join(self.rejected)
        if self.warm is not None:
            fields["warm"] = bool(self.warm)
        if self.score:
            fields["score"] = self.score
        return fields


def image_parts(payload: Any) -> int:
    """How many image content parts a chat body carries."""
    if not isinstance(payload, dict):
        return 0
    count = 0
    messages = payload.get("messages")
    for message in messages if isinstance(messages, list) else ():
        content = message.get("content") if isinstance(message, dict) else None
        if isinstance(content, list):
            count += sum(1 for part in content
                         if isinstance(part, dict) and "image_url" in part)
    return count


def granted_watts(settings: Settings, decision: Decision) -> float:
    """The watts the granted tier pays for.

    The tier's own worker sets the envelope: a named or aliased worker
    answers only inside it. An unknown envelope (no draw measured) does not
    limit anything, but a worker without a measured draw is not used.
    """
    model = settings.models.get(decision.tier) if decision else None
    if not model:
        return 0.0
    return settings.channels[settings.route_for(model)[0]].draw_w


def fits_watts(channel: Channel, limit: float) -> bool:
    """True when the granted watts cover this worker."""
    if not limit:
        return True
    if not channel.draw_w:
        return False
    return channel.draw_w <= limit


def keep_named(decision: Decision, model: str, want: str,
               settings: Settings):
    """A model the client named and the table knows keeps its name only
    within the granted energy class: naming is routing, the verdict is
    permission.  Cheaper than granted is always allowed; an unmeasured channel
    is not, while the granted one is measured (unknown is a no).

    Returns the decision and a note for the decision log.
    """
    if not decision.allowed or not model or not settings.routes_model(model):
        return decision, ""
    named = settings.channels[settings.route_for(model)[0]]
    if named.capability != want:
        return decision, ""
    granted = settings.channels[settings.route_for(decision.model)[0]]
    if not fits_watts(named, granted.draw_w):
        if granted.draw_w and not named.draw_w:
            return decision, "named channel has no measured draw"
        return decision, "named channel above the granted watts"
    return _replace(decision, model=model), "named model kept"


def _member_meets_floor(member, required_tier: str) -> bool:
    return not (required_tier == "large" and getattr(member, "floor", "") == "small")


def _member_supports_request(settings: Settings, member, payload: Any,
                             path: str = CHAT_COMPLETIONS_PATH,
                             required_tier: str = "") -> bool:
    if not _member_meets_floor(member, required_tier):
        return False
    tool = forced_single_tool(payload)
    if member.tools and tool not in member.tools:
        return False
    name, served = settings.route_for(member.model)
    return _supports_chat(settings, settings.channels[name], served, payload, path)


def _alias_decision(decision: Decision, alias, settings: Settings,
                    payload: Any = None, path: str = CHAT_COMPLETIONS_PATH,
                    required_tier: str = ""):
    """The strongest eligible worker of an alias.

    The alias is an ordered list, strongest first. Energy is decided by
    the live surplus in the reservation step, not by a static envelope.
    """
    any_chat_match = False
    for member in alias.members:
        if _member_supports_request(settings, member, payload, path, ""):
            any_chat_match = True
        if _member_supports_request(settings, member, payload, path, required_tier):
            return (_replace(decision, model=member.model),
                    "alias %s: %s" % (alias.name, member.model),
                    member.quality_rank, True)
    if required_tier == "large" and any_chat_match:
        return decision, "no alias worker meets the large tier", None, False
    return decision, "no alias worker", None, False


def _swarm_decision(decision: Decision, members, settings: Settings, payload: Any,
                    path: str = CHAT_COMPLETIONS_PATH, required_tier: str = ""):
    """First dynamic swarm member that supports the chat protocol and floor."""
    any_chat_match = False
    for member in members:
        if _member_supports_request(settings, member, payload, path, ""):
            any_chat_match = True
        if _member_supports_request(settings, member, payload, path, required_tier):
            return (_replace(decision, model=member.model),
                    "swarm: %s" % member.model,
                    member.quality_rank, True)
    if required_tier == "large" and any_chat_match:
        return decision, "no swarm worker meets the large tier", None, False
    return decision, "no swarm worker", None, False


def forced_single_tool(payload: Any) -> Optional[str]:
    """The named function when it is also the only one offered."""
    if not isinstance(payload, dict):
        return None
    choice = payload.get("tool_choice")
    tool = None
    if isinstance(choice, dict) and choice.get("type") == "function":
        function = choice.get("function")
        name = function.get("name") if isinstance(function, dict) else None
        offered = payload.get("tools")
        if isinstance(name, str) and isinstance(offered, list) and len(offered) == 1:
            item = offered[0]
            function = item.get("function") if isinstance(item, dict) else None
            if (isinstance(function, dict) and function.get("name") == name
                    and item.get("type") == "function"):
                tool = name
    return tool


def _plain_chat(payload: dict) -> bool:
    if any(field in payload for field in ("tools", "tool_choice", "parallel_tool_calls",
                                           "functions", "function_call", "audio", "web_search_options")):
        return False
    if "modalities" in payload and payload["modalities"] != ["text"]:
        return False
    messages = payload.get("messages")
    if not isinstance(messages, list) or not messages:
        return False
    for message in messages:
        if (not isinstance(message, dict)
                or message.get("role") not in ("system", "developer", "user", "assistant")
                or any(field in message for field in ("tool_calls", "tool_call_id", "function_call", "audio"))):
            return False
        content = message.get("content")
        if isinstance(content, str):
            continue
        if not isinstance(content, list) or not all(
                isinstance(part, dict) and part.get("type") == "text"
                and isinstance(part.get("text"), str) for part in content):
            return False
    return True


def _supports_chat(settings: Settings, channel: Channel, served: str, payload: Any,
                   path: str = CHAT_COMPLETIONS_PATH) -> bool:
    # Older deployments declare plain-text support on pool entries. Keep the
    # same restriction when their model is selected by a qualified or bare name.
    restricted = channel.text_only or any(
        member.text_only and settings.route_for(member.model) == (channel.name, served)
        for members in settings.model_pools.values() for member in members)
    return not restricted or (path == CHAT_COMPLETIONS_PATH and isinstance(payload, dict) and
                              _plain_chat({**(channel.params or {}), **payload}))


def _unsupported_chat(capability: str, requested: str) -> Route:
    return Route(capability, requested, status=400, error_type="unsupported_capability",
                 error_message="the selected worker accepts plain text chat without tools or other media")


def eligible_peers(settings: Settings, pool: str, payload: Any, path=CHAT_COMPLETIONS_PATH,
                   exclude_channel: str = "", max_draw_w: float = 0.0,
                   required_tier: str = ""):
    """Keep only peers qualified for the chat, floor and tool requirements.

    A tier pool holds the peers of that tier; an alias holds the workers of
    a named group. ``exclude_channel`` leaves out the worker that was
    already chosen: a channel is offered once, not twice.
    """
    members = settings.model_pools.get(pool, ())
    alias = settings.model_aliases.get(pool)
    if alias is not None:
        members = alias.members
    elif pool == SWARM_ROUTE:
        members = settings.swarm_members()
    if not members or not isinstance(payload, dict):
        return ()
    eligible = []
    for member in members:
        name, _served = settings.route_for(member.model)
        if name == exclude_channel:
            continue
        if _member_supports_request(settings, member, payload, path, required_tier):
            eligible.append(member)
    return tuple(eligible)


def pool_routes(route: Route, payload: Any, settings: Settings, path=CHAT_COMPLETIONS_PATH):
    candidates = [route]
    for member in eligible_peers(settings, route.pool, payload, path,
                                 exclude_channel=route.channel.name,
                                 max_draw_w=0.0,
                                 required_tier=route.required_tier):
        channel, model = settings.route_for(member.model)
        decision = (_replace(route.decision, model=member.model)
                    if route.decision else None)
        candidates.append(_replace(route, channel=settings.channels[channel],
                                   served_model=model, decision=decision,
                                   named_note="", pool_peer=True,
                                   quality_rank=member.quality_rank))
    return candidates


def select_route(*, payload: Any, job_class: str, metered: bool,
                 settings: Settings, signals=None, stale: bool = False,
                 error: str = "", required_tier: str = "", path: str = CHAT_COMPLETIONS_PATH,
                 task: Optional[str] = None) -> Route:
    """Choose the channel and served model for one request.

    ``metered`` is False for a bypassed or ungated request. Named models
    pass through without an energy verdict. Logical text names still resolve
    to the configured model and pool before reaching a backend.

    ``required_tier`` is the caller's declared floor (``X-Required-Tier``).
    It is a requirement, not a reservation: the energy verdict still decides,
    and a request that cannot be paid at its floor is refused instead of
    silently served by a weaker model.
    """
    requested = payload.get("model", "") if isinstance(payload, dict) else ""
    if not isinstance(requested, str):
        requested = ""
    if task is not None:
        if task != MODEL3D_TASK or path != CHAT_COMPLETIONS_PATH:
            return Route("text", requested, status=400, error_type="bad_request",
                         error_message="X-Fluxibri-Task is only supported for model3d chat completions")
        return select_model3d_route(settings, requested, job_class, metered, signals, stale)
    if is_image_path(path):
        return select_image_route(settings, requested, job_class, metered, signals, stale)
    images = image_parts(payload)
    capability = "vision" if images else "text"
    required = str(required_tier or "").strip().lower()
    if required and required not in ("small", "large"):
        return Route(capability=capability, requested=requested, status=400,
                     error_type="bad_request",
                     error_message="X-Required-Tier must be small or large")

    def route(model: str):
        channel_name, upstream = settings.route_for(model)
        return settings.channels[channel_name], upstream

    if requested:
        requested_channel, requested_model = route(requested)
        specialist = requested_channel.capability == MODEL3D_TASK or any(
            channel.capability == MODEL3D_TASK and requested in channel.models
            for channel in settings.channels.values())
        if specialist:
            return Route(MODEL3D_TASK, requested, status=400, error_type="bad_request",
                         error_message="model3d requires X-Fluxibri-Task and an explicit channel:model")
        if requested_channel.capability == "image":
            return Route(capability=capability, requested=requested, status=400,
                         error_type="bad_request", error_message="use an image endpoint for this model")
        if settings.routes_model(requested) and not _supports_chat(
                settings, requested_channel, requested_model, payload, path):
            return _unsupported_chat(capability, requested)

    if capability == "vision" and not settings.vision_model:
        return Route(capability=capability, requested=requested, status=503,
                     error_type="power_budget",
                     error_message="vision request but no MODEL_VISION channel",
                     retry_after_s=3600)

    if not metered:
        model = requested
        pool = ""
        rank = None
        alias = settings.model_aliases.get(requested)
        if alias is not None:
            chosen_member = next(
                (m for m in alias.members
                 if _member_supports_request(settings, m, payload, path, required)),
                None,
            )
            if chosen_member is not None:
                pool = requested
                model = chosen_member.model
                rank = chosen_member.quality_rank
            elif required == "large":
                model = settings.models["large"]
            else:
                pool = requested
                model = alias.members[0].model if alias.members else requested
        elif requested == SWARM_ROUTE and capability == "text":
            swarm = settings.swarm_members()
            chosen_member = next(
                (m for m in swarm
                 if _member_supports_request(settings, m, payload, path, required)),
                None,
            )
            if chosen_member is not None:
                pool = SWARM_ROUTE
                model = chosen_member.model
                rank = chosen_member.quality_rank
            elif required == "large":
                model = settings.models["large"]
            else:
                pool = SWARM_ROUTE
                model = swarm[0].model if swarm else settings.models["large"]
        elif capability == "vision" and route(model)[0].capability != "vision":
            model = settings.vision_model
        elif requested in (AUTO_ROUTE, SMALL_ROUTE) and capability == "text":
            pool = "small" if requested == SMALL_ROUTE and required != "large" else "large"
            model = settings.models[pool]
        channel, served = route(model) if model else (settings.default_channel(), model)
        if not _supports_chat(settings, channel, served, payload, path):
            return _unsupported_chat(capability, requested)
        return Route(capability=capability, requested=requested,
                     channel=channel, served_model=served, pool=pool,
                     required_tier=required or "", quality_rank=rank)

    pool = ""
    note = ""
    rank = None
    if capability == "vision":
        decision = decide_vision(signals, settings.policy, settings.vision_model)
        decision, note = keep_named(decision, requested, "vision", settings)
    else:
        if settings.voice_model and requested == settings.voice_model:
            return Route(capability="text", requested=requested, status=400,
                         error_type="session",
                         error_message=("voice is a session, not a request: "
                                        "POST /v1/session first"))
        decision = decide(signals, settings.policy, settings.models,
                          job_class=job_class)
        alias = settings.model_aliases.get(requested)
        if alias is not None:
            decision, note, rank, matched = _alias_decision(
                decision, alias, settings, payload, path, required)
            if matched:
                pool = requested
        elif requested == SWARM_ROUTE:
            decision, note, rank, matched = _swarm_decision(
                decision, settings.swarm_members(), settings, payload, path, required)
            if matched:
                pool = SWARM_ROUTE
        elif requested in ("", AUTO_ROUTE, SMALL_ROUTE):
            pool = decision.tier
        if required == "large":
            # A large energy grant does not make an explicitly named small
            # model a large one. The primary and qualified large peers can run.
            qualified = (settings.models["large"], *(member.model for member
                         in eligible_peers(settings, "large", payload, path,
                                           required_tier="large")))
            if (settings.routes_model(requested)
                    and all(settings.route_for(requested) != settings.route_for(model)
                            for model in qualified)):
                note = "named model does not meet the large tier"
            else:
                decision, named = keep_named(decision, requested, "text", settings)
                if named:
                    note = named
        elif requested == SMALL_ROUTE:
            decision, named = keep_named(decision, settings.models["small"], "text", settings)
            if named:
                note = named
            if note == "named model kept":
                pool = "small"
                decision = _replace(decision, max_tokens=settings.policy.small_max_tokens)
                note = "configured small model preferred"
        else:
            decision, named = keep_named(decision, requested, "text", settings)
            if named:
                note = named
    decision = settings.policy.with_signal_freshness(decision, stale=stale)
    if not decision.allowed:
        # The energy verdict is the first answer: its reason and retry time
        # are more useful than "your floor was not reached".
        return Route(capability=capability, requested=requested,
                     decision=decision, required_tier=required or "",
                     refused=True, stale=bool(stale), status=503,
                     retry_after_s=decision.retry_after_s)
    if (metered and required and capability == "text"
            and TIER_RANK[required] > TIER_RANK.get(decision.tier, 0)):
        wait = decision.retry_after_s or settings.policy.retry_after(job_class)
        return Route(capability=capability, requested=requested,
                     decision=decision, required_tier=required, status=503,
                     error_type="power_budget",
                     error_message=("required tier %s not granted "
                                    "(tier %s): %s"
                                    % (required, decision.tier,
                                       decision.reason)),
                     retry_after_s=wait)
    channel, served = route(decision.model)
    if not _supports_chat(settings, channel, served, payload, path):
        return _unsupported_chat(capability, requested)
    return Route(capability=capability, requested=requested,
                 decision=decision, channel=channel, served_model=served,
                 named_note=note, required_tier=required or "", pool=pool,
                 quality_rank=rank)


def select_model3d_route(settings, requested, job_class, metered, signals, stale):
    """Use the background grant and a single declared specialist route for both inputs."""
    if job_class != "background" or not metered:
        return Route(MODEL3D_TASK, requested, status=400, error_type="bad_request",
                     error_message="model3d requires a gated background request")
    name, separator, model = requested.partition(":")
    if not name or not separator or not model:
        return Route(MODEL3D_TASK, requested, status=400, error_type="bad_request",
                     error_message="model3d requires an explicit channel:model")
    channel = settings.channels.get(name)
    if channel is None or channel.capability != MODEL3D_TASK or model not in channel.models:
        return Route(MODEL3D_TASK, requested, status=503, error_type="model3d_unavailable",
                     error_message="the requested model3d worker is unavailable",
                     retry_after_s=settings.policy.retry_after(job_class))
    decision = decide(signals, settings.policy, settings.models, job_class=job_class)
    decision = settings.policy.with_signal_freshness(_replace(decision, model=requested), stale=stale)
    if not decision.allowed:
        return Route(MODEL3D_TASK, requested, decision=decision, status=503,
                     refused=True, stale=stale, retry_after_s=decision.retry_after_s)
    decision = _replace(decision, max_tokens=settings.policy.model3d_max_tokens)
    return Route(MODEL3D_TASK, requested, decision=decision, channel=channel, served_model=model)


def select_image_route(settings, requested, job_class, metered, signals, stale):
    channel = None
    model = None
    if requested:
        # A client names a model, not a worker: image:pixelart means the
        # image capability and the pixelart model, whichever channel serves
        # it. Honour an explicit channel:model form first, then search.
        name, sep, bare = requested.partition(":")
        wanted = bare if sep else requested
        if sep and name in settings.channels:
            candidate = settings.channels[name]
            if candidate.capability == "image" and wanted in candidate.models:
                channel, model = candidate, wanted
        if channel is None:
            for candidate in settings.channels.values():
                if candidate.capability == "image" and wanted in candidate.models:
                    channel, model = candidate, wanted
                    break
        if channel is None:
            return Route("image", requested, status=400, error_type="bad_request",
                         error_message="the requested image model is unavailable")
    if channel is None:
        channel = settings.channel_for_capability("image")
        if channel is not None and channel.models:
            model = channel.models[0]
    if channel is None:
        return Route("image", requested, status=503, error_type="image_unavailable",
                     error_message="no local image worker is configured")
    if model is None or model not in channel.models:
        return Route("image", requested, status=400, error_type="bad_request",
                     error_message="the requested image model is unavailable")
    decision = None
    if metered:
        decision = decide_image(signals, settings.policy, model, channel.draw_w, job_class)
        decision = settings.policy.with_signal_freshness(decision, stale=stale)
        if not decision.allowed:
            return Route("image", requested, decision=decision, status=503,
                         refused=True, stale=stale, retry_after_s=decision.retry_after_s)
    return Route("image", requested, decision=decision, channel=channel, served_model=model)
