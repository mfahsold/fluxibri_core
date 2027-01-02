"""Plain-language snapshot of the household cluster and its energy state.

Powergate remains the sole authority. This module only reads the gate's
existing passive ``/power`` and ``/channels`` responses plus optional local
queue/session counters and projects them into a small, stable shape for the
TUI, CLI, session API, desktop window, voice tool and MCP tools.

It never probes a worker directly and never wakes an on-demand worker: a
sleeping device is reported from the gate's own inventory.
"""

from __future__ import annotations

from typing import Any, Callable, Dict, List, Mapping, Optional

from .gate_http import (
    classify_channel_state,
    fetch_channels,
    fetch_gate_json,
    normalize_gate_url,
)
from .power import capability_verdicts, power_source
from .presentation import explain_power_reason, format_wait
from .ui_strings import t

SNAPSHOT_VERSION = 1
STATES = ("ready", "busy", "standby", "warming", "offline", "unknown")
_CAPABILITY_KEYS = {
    "text": "system.capability.text",
    "voice": "system.capability.voice",
    "vision": "system.capability.vision",
    "image": "system.capability.image",
    "model3d": "system.capability.model3d",
}
_STATE_KEYS = {state: "system.device.state." + state for state in STATES}


def _finite(value: Any) -> Optional[float]:
    if type(value) not in (int, float):
        return None
    number = float(value)
    if number != number or number in (float("inf"), float("-inf")):
        return None
    if abs(number) > 10**12:
        return None
    return number


def _count(value: Any) -> int:
    number = _finite(value)
    return max(0, int(number)) if number is not None else 0


def channel_state(channel: Mapping[str, Any]) -> str:
    """Derive one plain state for a gate channel from passive fields only."""
    return classify_channel_state(channel)


def _device(channel: Mapping[str, Any]) -> Dict[str, Any]:
    from urllib.parse import urlsplit

    base = str(channel.get("base") or "")
    parsed = urlsplit(base)
    state = channel_state(channel)
    models = [str(item) for item in (channel.get("models") or []) if isinstance(item, str)]
    max_inflight = _finite(channel.get("max_inflight"))
    context_window = _finite(channel.get("context_window"))
    return {
        "name": str(channel.get("name") or "?"),
        "host": parsed.hostname or "",
        "host_group": str(channel.get("host_group") or ""),
        "io_host_group": str(channel.get("io_host_group") or ""),
        "port": parsed.port,
        "capability": str(channel.get("capability") or "unknown"),
        "accelerator": str(channel.get("accelerator") or ""),
        "family": str(channel.get("family") or ""),
        "size_class": str(channel.get("size_class") or ""),
        "energy_class": str(channel.get("energy_class") or ""),
        "context_window": int(context_window) if context_window and context_window > 0 else None,
        "text_only": channel.get("text_only") is True,
        "state": state,
        "on_demand": channel.get("on_demand") is True,
        "backend_running": (channel.get("backend_running")
                            if isinstance(channel.get("backend_running"), bool) else None),
        "models": models,
        "inflight": _count(channel.get("inflight")),
        "max_inflight": int(max_inflight) if max_inflight and max_inflight > 0 else None,
        "wanted": _count(channel.get("wanted")),
        "draw_w": _finite(channel.get("draw_w")),
        "latency_ms": _finite(channel.get("latency_ms")),
        "circuit_open": channel.get("circuit_open") is True,
        "voice_yield": channel.get("voice_yield") is True,
    }


def _energy(power: Optional[Mapping[str, Any]]) -> Dict[str, Any]:
    unavailable = {
        "reachable": False,
        "available": False,
        "mode": "unknown",
        "source": "unknown",
        "development": False,
        "simulated": False,
        "pv_w": None,
        "load_w": None,
        "charge_w": None,
        "surplus_w": None,
        "battery_soc": None,
        "allowed": {"text": None, "vision": None, "voice": None},
        "voice_busy": False,
        "voice_seconds": 0,
        "tier": "",
        "reason": "",
        "code": "",
        "retry_after_s": None,
        "used_wh": None,
        "budget_wh": None,
    }
    if not isinstance(power, Mapping) or power.get("reachable") is False:
        return unavailable
    if power.get("error"):
        return {**unavailable, "reachable": True}
    mode = str(power.get("mode") or "unknown")
    if mode not in ("on", "off"):
        mode = "unknown"
    source = power_source(dict(power))
    signals = power.get("signals") if isinstance(power.get("signals"), Mapping) else {}
    decision = power.get("decision") if isinstance(power.get("decision"), Mapping) else {}
    voice = power.get("voice") if isinstance(power.get("voice"), Mapping) else {}
    energy = power.get("energy") if isinstance(power.get("energy"), Mapping) else {}
    verdicts = capability_verdicts(dict(power))
    return {
        "reachable": True,
        "available": True,
        "mode": mode,
        "source": source,
        "development": mode == "off" or source == "development",
        "simulated": source == "simulated",
        "pv_w": _finite(signals.get("pv_w")),
        "load_w": _finite(signals.get("load_w")),
        "charge_w": _finite(signals.get("battery_charge_w")),
        "surplus_w": _finite(decision.get("surplus_w", 0)),
        "battery_soc": _finite(signals.get("battery_soc")),
        "allowed": {name: verdicts.get(name) for name in ("text", "vision", "voice")},
        "voice_busy": bool(voice.get("busy")),
        "voice_seconds": _count(voice.get("seconds")),
        "tier": str(decision.get("tier") or ""),
        "reason": str(decision.get("reason") or ""),
        "code": str(decision.get("code") or ""),
        "retry_after_s": _finite(decision.get("retry_after_s")),
        "used_wh": _finite(energy.get("used_wh")),
        "budget_wh": _finite(energy.get("budget_wh")),
    }


def _cluster(channels_payload: Optional[Mapping[str, Any]],
             inventory_error: str) -> Dict[str, Any]:
    reported = (channels_payload.get("channels")
                if isinstance(channels_payload, Mapping) else None)
    error = inventory_error
    if not error:
        if not isinstance(reported, list) or not reported:
            error = "invalid"
        elif any(not isinstance(item, Mapping) for item in reported):
            error = "invalid"
    if error:
        return {
            "ok": False,
            "error": error,
            "devices": [],
            "routes": [],
            "active": [],
            "totals": {
                "devices": 0, "ready": 0, "busy": 0, "standby": 0,
                "warming": 0, "offline": 0, "unknown": 0,
                "online": 0, "available": 0,
                "inflight": 0, "waiting": 0,
                "free_slots": 0, "total_slots": 0,
            },
            "swarm": None,
        }
    devices = sorted((_device(item) for item in reported),
                     key=lambda item: (item["name"], item["capability"]))
    counts = {state: sum(device["state"] == state for device in devices)
              for state in STATES}
    online = counts["ready"] + counts["busy"]
    available = online + counts["standby"] + counts["warming"]
    free_slots = 0
    total_slots = 0
    for device in devices:
        if device["state"] in ("offline", "unknown"):
            continue
        slots = device["max_inflight"] or 1
        total_slots += slots
        free_slots += max(0, slots - device["inflight"])
    aliases = channels_payload.get("aliases")
    routes = ([str(item) for item in aliases if isinstance(item, str)]
              if isinstance(aliases, list) else [])
    swarm = None
    raw_swarm = channels_payload.get("swarm")
    if isinstance(raw_swarm, Mapping):
        swarm = {
            key: _count(raw_swarm.get(key))
            for key in ("nodes", "online_nodes", "resident_slots", "total_slots")
        }
        if raw_swarm.get("auto_workers") is not None:
            swarm["auto_workers"] = _count(raw_swarm.get("auto_workers"))
    raw_active = channels_payload.get("active")
    active: List[Dict[str, Any]] = []
    if isinstance(raw_active, list):
        for item in raw_active:
            if not isinstance(item, Mapping):
                continue
            entry: Dict[str, Any] = {
                "id": str(item.get("id") or ""),
                "requested": str(item.get("requested") or ""),
                "channel": str(item.get("channel") or ""),
                "model": str(item.get("model") or ""),
                "pool": str(item.get("pool") or ""),
                "required_tier": str(item.get("required_tier") or ""),
                "warm": item.get("warm") if isinstance(item.get("warm"), bool) else None,
                "phase": str(item.get("phase") or ""),
                "elapsed_ms": _count(item.get("elapsed_ms")),
                "rejected": [str(r) for r in (item.get("rejected") or []) if isinstance(r, str)],
            }
            surplus = _finite(item.get("surplus_w"))
            if surplus is not None:
                entry["surplus_w"] = surplus
            active.append(entry)
    return {
        "ok": True,
        "error": "",
        "devices": devices,
        "routes": routes,
        "active": active,
        "swarm": swarm,
        "totals": {
            "devices": len(devices),
            **counts,
            "online": online,
            "available": available,
            "inflight": sum(device["inflight"] for device in devices),
            "waiting": sum(device["wanted"] for device in devices),
            "free_slots": free_slots,
            "total_slots": total_slots,
        },
    }


def _activity(queue: Optional[Mapping[str, Any]],
              sessions: Any) -> Dict[str, Any]:
    result: Dict[str, Any] = {"queue": None, "active_conversations": None}
    if isinstance(queue, Mapping):
        result["queue"] = {
            "pending": _count(queue.get("pending")),
            "finished": _count(queue.get("finished")),
        }
        scheduler = queue.get("scheduler")
        if isinstance(scheduler, Mapping) and scheduler.get("state"):
            result["queue"]["scheduler_state"] = str(scheduler["state"])
    if isinstance(sessions, (list, tuple)):
        active = [item for item in sessions
                  if not isinstance(item, Mapping)
                  or item.get("lifecycle") not in ("closed", "failed")]
        result["active_conversations"] = len(active)
    elif isinstance(sessions, int) and not isinstance(sessions, bool):
        result["active_conversations"] = max(0, sessions)
    return result


def build_system_status(power: Optional[Mapping[str, Any]] = None,
                        channels_payload: Optional[Mapping[str, Any]] = None,
                        *,
                        queue: Optional[Mapping[str, Any]] = None,
                        sessions: Any = None,
                        inventory_error: str = "") -> Dict[str, Any]:
    """Pure projection from gate payloads and local counters."""
    energy = _energy(power)
    cluster = _cluster(channels_payload, inventory_error)
    activity = _activity(queue, sessions)
    notes: List[str] = []
    if energy["development"]:
        notes.append("development_mode")
    if energy["simulated"]:
        notes.append("simulated_power")
    if not energy["available"]:
        notes.append("energy_unavailable")
    if not cluster["ok"]:
        notes.append("cluster_unavailable")
    if cluster["ok"] and any(device["on_demand"] for device in cluster["devices"]):
        notes.append("on_demand_devices")
    if (not energy["available"] or not cluster["ok"]
            or cluster["totals"]["offline"] > 0):
        health = "limited"
        if not energy["available"] and not cluster["ok"]:
            health = "offline"
    else:
        health = "ok"
    return {
        "version": SNAPSHOT_VERSION,
        "health": health,
        "energy": energy,
        "cluster": cluster,
        "activity": activity,
        "notes": notes,
    }


def collect_system_status(gate_url: str = "", *, timeout: float = 1.0,
                          fetch_json: Optional[Callable[[str, float], Dict[str, Any]]] = None,
                          power: Optional[Mapping[str, Any]] = None,
                          queue: Optional[Mapping[str, Any]] = None,
                          sessions: Any = None) -> Dict[str, Any]:
    """Read ``/power`` and ``/channels`` passively and build the snapshot.

    Only the gate origin is contacted. Worker bases, on-demand wake routes and
    health probes are never requested from here.
    """
    raw_url = str(gate_url or "").strip()
    if not raw_url:
        return build_system_status(power, None, queue=queue, sessions=sessions,
                                   inventory_error="unreachable")
    try:
        base = normalize_gate_url(raw_url)
    except ValueError:
        return build_system_status(power, None, queue=queue, sessions=sessions,
                                   inventory_error="unreachable")
    if power is None:
        try:
            power = (fetch_json(base + "/power", timeout) if fetch_json is not None
                     else fetch_gate_json(base, "/power", timeout=timeout))
        except Exception:
            power = None
    inventory_error = ""
    channels_payload: Optional[Dict[str, Any]] = None
    try:
        channels_payload = (fetch_json(base + "/channels", timeout) if fetch_json is not None
                            else fetch_channels(base, timeout=timeout))
    except Exception:
        inventory_error = "unreachable"
    if not isinstance(channels_payload, Mapping):
        inventory_error = inventory_error or "unreachable"
        channels_payload = None
    return build_system_status(power, channels_payload, queue=queue,
                               sessions=sessions, inventory_error=inventory_error)


def _capability_label(capability: str) -> str:
    key = _CAPABILITY_KEYS.get(capability)
    return t(key) if key else capability


def _state_label(device: Mapping[str, Any]) -> str:
    state = str(device.get("state") or "unknown")
    return t(_STATE_KEYS.get(state, "system.device.state.unknown"))


def _verdict(value: Any, reason: str, wait: Any) -> str:
    if value is True:
        return t("system.state.available")
    if value is False:
        detail = reason
        if wait:
            detail = f"{detail}, {format_wait(wait)}" if detail else format_wait(wait)
        if detail:
            return t("system.verdict.reason", state=t("system.state.waiting"),
                     reason=detail)
        return t("system.state.waiting")
    return t("system.state.unknown")


def render_system_cluster(snapshot: Optional[Mapping[str, Any]]) -> str:
    """Render only the device, model and activity block of a snapshot."""
    if not isinstance(snapshot, Mapping):
        return ""
    cluster = snapshot.get("cluster") if isinstance(snapshot.get("cluster"), Mapping) else {}
    lines: List[str] = []
    if not cluster.get("ok"):
        lines.append(t("system.cluster.unavailable",
                       error=str(cluster.get("error") or "unknown")))
        return "\n".join(lines)
    totals = cluster.get("totals") if isinstance(cluster.get("totals"), Mapping) else {}
    lines.append(t("system.cluster.heading"))
    lines.append(t(
        "system.cluster.summary",
        ready=_count(totals.get("ready")),
        busy=_count(totals.get("busy")),
        standby=_count(totals.get("standby")),
        offline=_count(totals.get("offline")),
        total=_count(totals.get("devices")),
    ))
    devices = cluster.get("devices") if isinstance(cluster.get("devices"), list) else []
    for device in devices:
        if not isinstance(device, Mapping):
            continue
        details: List[str] = []
        models = device.get("models") or []
        if models:
            details.append(t("system.device.models",
                             models=", ".join(str(model) for model in models)))
        if device.get("state") not in ("offline", "unknown"):
            maximum = device.get("max_inflight") or 1
            details.append(t("system.device.active",
                             inflight=_count(device.get("inflight")),
                             max=int(maximum)))
        if device.get("on_demand") and device.get("state") == "standby":
            details.append(t("system.device.on_demand"))
        if device.get("draw_w") is not None:
            details.append(t("system.device.power",
                             watts=float(device["draw_w"])))
        lines.append(t(
            "system.device.line",
            name=str(device.get("name") or "?"),
            capability=_capability_label(str(device.get("capability") or "unknown")),
            state=_state_label(device),
            details=(" · " + " · ".join(details)) if details else "",
        ))
    models_in_use = sorted({
        str(model) for device in devices if isinstance(device, Mapping)
        for model in (device.get("models") or [])
    })
    if models_in_use:
        lines.append(t("system.cluster.models", models=", ".join(models_in_use)))
    lines.append(t(
        "system.cluster.activity",
        running=_count(totals.get("inflight")),
        waiting=_count(totals.get("waiting")),
        free=_count(totals.get("free_slots")),
    ))
    return "\n".join(lines)


def render_system_devices_summary(snapshot: Optional[Mapping[str, Any]]) -> str:
    """One compact line about the devices only, without repeating energy."""
    if not isinstance(snapshot, Mapping):
        return ""
    cluster = snapshot.get("cluster") if isinstance(snapshot.get("cluster"), Mapping) else {}
    if not cluster.get("ok"):
        return t("system.summary.cluster_unavailable")
    totals = cluster.get("totals") if isinstance(cluster.get("totals"), Mapping) else {}
    return t(
        "system.summary.cluster",
        ready=_count(totals.get("online")),
        total=_count(totals.get("devices")),
        running=_count(totals.get("inflight")),
        waiting=_count(totals.get("waiting")),
    )


def render_system_status(snapshot: Optional[Mapping[str, Any]]) -> str:
    """Render the snapshot as plain English UI lines (German via locale)."""
    if not isinstance(snapshot, Mapping):
        return t("system.cluster.unavailable", error="unknown")
    energy = snapshot.get("energy") if isinstance(snapshot.get("energy"), Mapping) else {}
    cluster = snapshot.get("cluster") if isinstance(snapshot.get("cluster"), Mapping) else {}
    activity = snapshot.get("activity") if isinstance(snapshot.get("activity"), Mapping) else {}
    lines: List[str] = [t("system.heading")]

    if not energy.get("available"):
        lines.append(t("system.energy.unavailable"))
    elif energy.get("development"):
        lines.append(t("system.energy.dev"))
    else:
        allowed = energy.get("allowed") or {}
        icon = "🌙"
        if allowed.get("text") is True and allowed.get("voice") is True:
            icon, headline = "☀️", t("power.headline.full")
        elif allowed.get("text") is True:
            icon, headline = "⛅", t("power.headline.ready")
        else:
            headline = t("power.headline.pause")
        soc = ""
        if energy.get("battery_soc") is not None:
            soc = t("system.energy.soc", percent=float(energy["battery_soc"]))
        lines.append(t(
            "system.energy.line",
            icon=icon, headline=headline,
            pv=float(energy.get("pv_w") or 0),
            load=float(energy.get("load_w") or 0),
            surplus=float(energy.get("surplus_w") or 0),
            soc=soc,
        ))
        if energy.get("simulated"):
            lines.append(t("system.energy.simulated"))
        if energy.get("budget_wh"):
            lines.append(t("system.energy.budget",
                           used=float(energy.get("used_wh") or 0),
                           budget=float(energy["budget_wh"])))

    if energy.get("available"):
        allowed = energy.get("allowed") or {}
        reason = explain_power_reason(str(energy.get("reason") or ""))
        voice_reason = (t("power.reason.busy") if energy.get("voice_busy")
                        else reason)
        lines.append(t(
            "system.available",
            text=_verdict(allowed.get("text"), reason, energy.get("retry_after_s")),
            voice=_verdict(allowed.get("voice"), voice_reason, None),
            vision=_verdict(allowed.get("vision"), reason, energy.get("retry_after_s")),
        ))

    cluster_text = render_system_cluster(snapshot)
    if cluster_text:
        lines.append("")
        lines.extend(cluster_text.splitlines())

    queue = activity.get("queue")
    if isinstance(queue, Mapping):
        lines.append(t("system.queue.line",
                       pending=_count(queue.get("pending")),
                       finished=_count(queue.get("finished"))))
    if activity.get("active_conversations") is not None:
        lines.append(t("system.activity.sessions",
                       count=_count(activity.get("active_conversations"))))

    notes = snapshot.get("notes") if isinstance(snapshot.get("notes"), list) else []
    note_lines = [t("system.note." + str(note)) for note in notes
                  if str(note) in ("development_mode", "simulated_power",
                                   "energy_unavailable", "cluster_unavailable")]
    if note_lines:
        lines.append("")
        for note in note_lines:
            lines.append("• " + note)
    return "\n".join(lines)


def render_system_summary(snapshot: Optional[Mapping[str, Any]]) -> str:
    """One compact line for banners and headers."""
    if not isinstance(snapshot, Mapping):
        return ""
    energy = snapshot.get("energy") if isinstance(snapshot.get("energy"), Mapping) else {}
    parts: List[str] = []
    if not energy.get("available"):
        parts.append(t("system.summary.energy_unavailable"))
    elif energy.get("development"):
        parts.append(t("system.summary.dev"))
    else:
        allowed = energy.get("allowed") or {}
        if allowed.get("text") is True and allowed.get("voice") is True:
            icon, headline = "☀️", t("power.headline.full")
        elif allowed.get("text") is True:
            icon, headline = "⛅", t("power.headline.ready")
        else:
            icon, headline = "🌙", t("power.headline.pause")
        parts.append(t("system.summary.energy", icon=icon, headline=headline))
    parts.append(render_system_devices_summary(snapshot))
    return " · ".join(part for part in parts if part)


def _tool_wait(seconds: Any) -> str:
    from .ui_strings import model_text

    value = _finite(seconds)
    if value is None or value <= 0:
        return ""
    if value < 90:
        return model_text("system_tool.wait_seconds", seconds=int(round(value)))
    return model_text("system_tool.wait_minutes", minutes=max(1, round(value / 60)))


def _tool_verdict(value: Any, wait: Any = None) -> str:
    from .ui_strings import model_text

    if value is True:
        return model_text("system_tool.verdict.allowed")
    if value is False:
        note = _tool_wait(wait)
        if note:
            return model_text("system_tool.verdict.waiting_retry", wait=note)
        return model_text("system_tool.verdict.waiting")
    return model_text("system_tool.verdict.unknown")


def _tool_capability(capability: str) -> str:
    from .ui_strings import model_text

    key = capability if capability in _CAPABILITY_KEYS else "unknown"
    return model_text("system_tool.capability." + key)


def format_system_status_text(snapshot: Optional[Mapping[str, Any]]) -> str:
    """Plain household-language summary for the voice/text model."""
    from .ui_strings import model_text

    if not isinstance(snapshot, Mapping):
        return model_text("system_tool.unavailable")
    energy = snapshot.get("energy") if isinstance(snapshot.get("energy"), Mapping) else {}
    cluster = snapshot.get("cluster") if isinstance(snapshot.get("cluster"), Mapping) else {}
    lines: List[str] = []

    if not energy.get("available"):
        lines.append(model_text("system_tool.energy_unavailable"))
    elif energy.get("development"):
        lines.append(model_text("system_tool.energy_dev"))
        allowed = energy.get("allowed") or {}
        lines.append(model_text(
            "system_tool.available",
            text=_tool_verdict(allowed.get("text"), energy.get("retry_after_s")),
            voice=_tool_verdict(allowed.get("voice")),
            vision=_tool_verdict(allowed.get("vision"), energy.get("retry_after_s")),
        ))
    else:
        allowed = energy.get("allowed") or {}
        if allowed.get("text") is True and allowed.get("voice") is True:
            headline = model_text("system_tool.headline.full")
        elif allowed.get("text") is True:
            headline = model_text("system_tool.headline.ready")
        else:
            headline = model_text("system_tool.headline.pause")
        soc = ""
        if energy.get("battery_soc") is not None:
            soc = model_text("system_tool.energy_soc",
                             percent=float(energy["battery_soc"]))
        lines.append(model_text(
            "system_tool.energy", headline=headline,
            pv=float(energy.get("pv_w") or 0),
            load=float(energy.get("load_w") or 0),
            surplus=float(energy.get("surplus_w") or 0),
            soc=soc,
        ))
        if energy.get("simulated"):
            lines.append(model_text("system_tool.energy_simulated"))
        lines.append(model_text(
            "system_tool.available",
            text=_tool_verdict(allowed.get("text"), energy.get("retry_after_s")),
            voice=_tool_verdict(allowed.get("voice")),
            vision=_tool_verdict(allowed.get("vision"), energy.get("retry_after_s")),
        ))

    if not cluster.get("ok"):
        lines.append(model_text("system_tool.cluster_unavailable",
                                error=str(cluster.get("error") or "unknown")))
    else:
        totals = cluster.get("totals") if isinstance(cluster.get("totals"), Mapping) else {}
        lines.append(model_text(
            "system_tool.cluster",
            devices=_count(totals.get("devices")),
            ready=_count(totals.get("ready")),
            busy=_count(totals.get("busy")),
            standby=_count(totals.get("standby")),
            offline=_count(totals.get("offline")),
        ))
        devices = cluster.get("devices") if isinstance(cluster.get("devices"), list) else []
        for device in devices:
            if not isinstance(device, Mapping):
                continue
            state = str(device.get("state") or "unknown")
            details: List[str] = []
            models = device.get("models") or []
            if models:
                details.append(model_text("system_tool.device_models",
                                          models=", ".join(str(model) for model in models)))
            hw_parts: List[str] = []
            accel = str(device.get("accelerator") or "").strip()
            size_class = str(device.get("size_class") or "").strip()
            ctx = device.get("context_window")
            if accel:
                hw_parts.append(accel)
            if size_class:
                hw_parts.append(size_class)
            if isinstance(ctx, int) and ctx > 0:
                hw_parts.append(f"{ctx // 1024}k ctx" if ctx >= 1024 and ctx % 1024 == 0 else f"{ctx} ctx")
            if hw_parts:
                details.append(", ".join(hw_parts))
            if device.get("draw_w") is not None:
                details.append(model_text("system_tool.device_power",
                                          watts=float(device["draw_w"])))
            if state not in ("offline", "unknown"):
                maximum = device.get("max_inflight") or 1
                details.append(model_text(
                    "system_tool.device_active",
                    inflight=_count(device.get("inflight")), max=int(maximum)))
            if device.get("on_demand") and state == "standby":
                details.append(model_text("system_tool.device_standby"))
            lines.append(model_text(
                "system_tool.device",
                name=str(device.get("name") or "?"),
                capability=_tool_capability(str(device.get("capability") or "unknown")),
                state=model_text("system_tool.state." + state
                                 if state in STATES else "system_tool.state.unknown"),
                details=(", " + "; ".join(details)) if details else "",
            ))
        lines.append(model_text(
            "system_tool.activity",
            running=_count(totals.get("inflight")),
            waiting=_count(totals.get("waiting")),
            free=_count(totals.get("free_slots")),
        ))
        notes = snapshot.get("notes") if isinstance(snapshot.get("notes"), list) else []
        if "development_mode" in notes:
            lines.append(model_text("system_tool.note.development"))
    return "\n".join(lines)[:3600] or model_text("system_tool.unavailable")
