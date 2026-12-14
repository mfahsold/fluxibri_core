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
from typing import Any, Dict, Optional

from config import Channel, Settings
from policy import Decision, decide, decide_vision


# The gate's text tiers, ordered. A declared requirement is a floor, never a
# reservation: the energy verdict still decides whether the floor is paid.
# Local on purpose: powergate deploys without the harness package and cannot
# import fluxibri.task_profile. The order is the same contract on both sides.
TIER_RANK = {"idle": 0, "small": 1, "large": 2}
SMALL_ROUTE = "fluxibri-small"
AUTO_ROUTE = "agent"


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
    pool_tier: str = ""
    pool_peer: bool = False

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
        return {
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
            "pool": self.pool_tier or None,
            "pool_peer": self.pool_peer or None,
        }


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
    if granted.draw_w and not named.draw_w:
        return decision, "named channel has no measured draw"
    if granted.draw_w and named.draw_w > granted.draw_w:
        return decision, "named channel above the granted watts"
    return _replace(decision, model=model), "named model kept"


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


def eligible_peers(settings: Settings, tier: str, payload: Any):
    """Only configured peers, with a matching forced tool for specialists."""
    members = settings.model_pools.get(tier, ())
    if not members or not isinstance(payload, dict):
        return ()
    tool = forced_single_tool(payload)
    return tuple(member for member in members if not member.tools or tool in member.tools)


def pool_routes(route: Route, payload: Any, settings: Settings):
    candidates = [route]
    for member in eligible_peers(settings, route.pool_tier, payload):
        channel, model = settings.route_for(member.model)
        decision = (_replace(route.decision, model=member.model)
                    if route.decision else None)
        candidates.append(_replace(route, channel=settings.channels[channel],
                                   served_model=model, decision=decision,
                                   named_note="", pool_peer=True))
    return candidates


def select_route(*, payload: Any, job_class: str, metered: bool,
                 settings: Settings, signals=None, stale: bool = False,
                 error: str = "", required_tier: str = "") -> Route:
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

    if not metered:
        model = requested
        pool = ""
        if requested in (AUTO_ROUTE, SMALL_ROUTE) and capability == "text":
            pool = "small" if requested == SMALL_ROUTE and required != "large" else "large"
            model = settings.models[pool]
        channel, served = route(model) if model else (settings.default_channel(), model)
        return Route(capability=capability, requested=requested,
                     channel=channel, served_model=served, pool_tier=pool)

    if capability == "vision" and not settings.vision_model:
        # Fail closed: an unmetered forward pass is not a silent detour
        # through the text model.
        return Route(capability="vision", requested=requested, status=503,
                     error_type="power_budget",
                     error_message="vision request but no MODEL_VISION channel",
                     retry_after_s=3600)
    pool = ""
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
        if requested in ("", AUTO_ROUTE, SMALL_ROUTE):
            pool = decision.tier
        if required == "large":
            # A large energy grant does not make an explicitly named small
            # model a large one. The primary and qualified large peers can run.
            qualified = (settings.models["large"], *(member.model for member
                         in eligible_peers(settings, "large", payload)))
            if (settings.routes_model(requested)
                    and all(settings.route_for(requested) != settings.route_for(model)
                            for model in qualified)):
                note = "named model does not meet the large tier"
            else:
                decision, note = keep_named(decision, requested, "text", settings)
        elif requested == SMALL_ROUTE:
            decision, note = keep_named(decision, settings.models["small"], "text", settings)
            if note == "named model kept":
                pool = "small"
                decision = _replace(decision, max_tokens=settings.policy.small_max_tokens)
                note = "configured small model preferred"
        else:
            decision, note = keep_named(decision, requested, "text", settings)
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
    return Route(capability=capability, requested=requested,
                 decision=decision, channel=channel, served_model=served,
                 named_note=note, required_tier=required or "", pool_tier=pool)
