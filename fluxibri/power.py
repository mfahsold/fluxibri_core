"""Powergate adapter: the session service holds a lease, never policy."""

from __future__ import annotations

from dataclasses import dataclass
import json
import math
import urllib.error
import urllib.request
from typing import Any, Dict, Tuple


_STATUS_FIELDS = {
    "signals": ("pv_w", "load_w", "battery_charge_w", "battery_soc"),
    "decision": ("allowed", "tier", "surplus_w", "reason", "code", "retry_after_s"),
    "vision": ("allowed", "reason", "code", "model", "surplus_w", "min_surplus_w",
               "retry_after_s"),
    "voice": ("allowed", "busy", "seconds", "image_busy", "reason", "code",
              "retry_after_s"),
    "energy": ("used_wh", "budget_wh"),
}


def power_source(power) -> str:
    if not isinstance(power, dict):
        return "unknown"
    if power.get("mode") == "off":
        return "development"
    source = power.get("source")
    return source if source in ("simulated", "exporter") else "unknown"


def capability_verdicts(power: Dict[str, Any]) -> Dict[str, Any]:
    """Return independently reported gate verdicts; never infer or coerce one."""
    result = {"text": None, "vision": None, "voice": None}
    if not isinstance(power, dict) or power.get("reachable") is False or power.get("error"):
        return result
    age = power.get("age_s")
    if (power.get("mode") not in ("on", "off") or power_source(power) == "unknown"
            or type(age) not in (int, float) or age < 0
            or (isinstance(age, float) and not math.isfinite(age))):
        return result
    for name, section in (("text", "decision"), ("vision", "vision"), ("voice", "voice")):
        value = power.get(section)
        if isinstance(value, dict) and type(value.get("allowed")) is bool:
            result[name] = value["allowed"]
    return result


def workspace_power(power: Dict[str, Any]) -> Dict[str, Any]:
    """Project the gate response to the fields shared by workspace clients."""
    result = {key: power[key] for key in ("reachable", "mode", "source") if key in power}
    if power.get("error"):
        result["error"] = "Power reading unavailable." if power.get("reachable") else "Powergate unavailable."
    for section, fields in _STATUS_FIELDS.items():
        values = power.get(section)
        if isinstance(values, dict):
            result[section] = {key: values[key] for key in fields if key in values}
    return result


@dataclass(frozen=True)
class PowerAdmission:
    grant_id: str = ""
    seconds: int = 0
    code: str = ""
    reason: str = ""
    tts_tier: str = "standard"


class PowerClient:
    def __init__(self, base_url: str, model: str = "voice:chain", timeout: float = 5.0,
                 *, adaptive_tts: bool = False):
        base = base_url.rstrip("/")
        if base.endswith("/v1"):
            base = base[:-3].rstrip("/")
        self.base_url = base
        self.model = model
        self.timeout = timeout
        self.adaptive_tts = adaptive_tts

    def _admission(self, grant_id: str, body: Dict[str, Any]) -> PowerAdmission:
        tier = "standard"
        if self.adaptive_tts:
            tier = "quality" if body.get("tts_tier") == "quality" else "economy"
        return PowerAdmission(grant_id, int(body.get("seconds_left", 0)), tts_tier=tier)

    def _post(self, path: str, body: Dict[str, Any]) -> Tuple[int, Dict[str, Any]]:
        request = urllib.request.Request(
            self.base_url + path,
            data=json.dumps(body).encode("utf-8"),
            method="POST",
            headers={"Content-Type": "application/json"},
        )
        try:
            with urllib.request.urlopen(request, timeout=self.timeout) as response:
                return response.status, json.loads(response.read() or b"{}")
        except urllib.error.HTTPError as error:
            try:
                return error.code, json.loads(error.read() or b"{}")
            except ValueError:
                return error.code, {}
        except (urllib.error.URLError, OSError, ValueError) as error:
            return 0, {"error": {"message": str(error)}}

    def acquire(self) -> PowerAdmission:
        payload = {"capability": "voice"}
        if self.adaptive_tts:
            payload["adaptive_tts"] = True
        status, body = self._post("/v1/session", payload)
        if status == 200 and body.get("grant_id"):
            return self._admission(str(body["grant_id"]), body)
        error = body.get("error") or {}
        reason = error.get("message") or (
            "gate unavailable" if status == 0 else "gate HTTP %s" % status)
        if status == 0:
            code = "power_unavailable"
        elif status == 429:
            code = "power_busy"
        elif error.get("type") == "power_busy":
            code = "power_contention"
        else:
            code = "power_insufficient"
        return PowerAdmission(code=code, reason=reason)

    def renew(self, grant_id: str) -> PowerAdmission:
        if not grant_id:
            return PowerAdmission(reason="no grant")
        status, body = self._post("/v1/session/renew", {"grant_id": grant_id})
        if status == 200:
            return self._admission(grant_id, body)
        return PowerAdmission(reason=(body.get("error") or {}).get("message") or "gate HTTP %s" % status)

    def release(self, grant_id: str) -> bool:
        if not grant_id:
            return True
        status, receipt = self._post("/v1/session/end", {"grant_id": grant_id})
        return status == 200 and isinstance(receipt, dict) and receipt.get("released") is True

    def status(self) -> Dict[str, Any]:
        if not self.base_url:
            return {"reachable": False, "error": "no gate configured"}
        try:
            with urllib.request.urlopen(self.base_url + "/power", timeout=self.timeout) as response:
                body = json.loads(response.read() or b"{}")
            if not isinstance(body, dict):
                raise ValueError("invalid power response")
            body["reachable"] = True
            return body
        except (urllib.error.URLError, OSError, ValueError) as error:
            return {"reachable": False, "error": str(error)}


def live_swarm_status(gate_url: str, timeout: float = 1.0) -> Dict[str, Any]:
    """Query Powergate ``/channels`` for live swarm routes and auto concurrency.

    Always returns a complete dictionary with safe defaults so callers (dossier
    waves, dialog tools, desktop UI) degrade gracefully when Powergate is
    unreachable or runs an older channel payload.
    """
    fallback: Dict[str, Any] = {
        "reachable": False,
        "routes": ["swarm", "fleet", "agent"],
        "nodes": 0,
        "online_nodes": 0,
        "resident_slots": 0,
        "total_slots": 0,
        "auto_workers": 3,
        "members": [],
    }
    base = (gate_url or "").strip().rstrip("/")
    if base.endswith("/v1"):
        base = base[:-3].rstrip("/")
    if not base:
        return fallback
    try:
        with urllib.request.urlopen(base + "/channels", timeout=timeout) as response:
            body = json.loads(response.read() or b"{}")
    except (urllib.error.URLError, OSError, ValueError):
        return fallback
    if not isinstance(body, dict):
        return fallback
    aliases = body.get("aliases")
    routes = [str(item) for item in aliases if isinstance(item, str) and item.strip()] if isinstance(aliases, list) else []
    if "swarm" not in routes:
        routes.insert(0, "swarm")
    swarm = body.get("swarm")
    if isinstance(swarm, dict):
        auto_w = int(swarm.get("auto_workers") or 1)
        return {
            "reachable": True,
            "routes": routes,
            "nodes": int(swarm.get("nodes") or 0),
            "online_nodes": int(swarm.get("online_nodes") or 0),
            "resident_slots": int(swarm.get("resident_slots") or 0),
            "total_slots": int(swarm.get("total_slots") or 0),
            "auto_workers": max(1, min(16, auto_w)),
            "members": [str(m) for m in (swarm.get("members") or []) if isinstance(m, str)],
        }
    channels = body.get("channels") if isinstance(body.get("channels"), list) else []
    text_channels = [
        ch for ch in channels
        if isinstance(ch, dict) and ch.get("capability") == "text"
    ]
    online_channels = [
        ch for ch in text_channels
        if not ch.get("circuit_open") and not ch.get("voice_yield")
        and ch.get("last_outcome") not in ("upstream_error", "upstream_truncated")
    ]
    total_slots = sum(
        max(0, int(ch.get("max_inflight") or 1) - int(ch.get("inflight") or 0))
        for ch in online_channels
    )
    resident_slots = sum(
        max(0, int(ch.get("max_inflight") or 1) - int(ch.get("inflight") or 0))
        for ch in online_channels if not ch.get("on_demand")
    )
    return {
        "reachable": True,
        "routes": routes,
        "nodes": len(text_channels),
        "online_nodes": len(online_channels),
        "resident_slots": resident_slots,
        "total_slots": total_slots,
        "auto_workers": max(1, min(16, max(1, total_slots))),
        "members": [str(ch.get("name", "")) for ch in text_channels if ch.get("name")],
    }
