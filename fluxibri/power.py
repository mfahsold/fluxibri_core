"""Powergate adapter: the session service holds a lease, never policy."""

from __future__ import annotations

from dataclasses import dataclass
import json
import urllib.error
import urllib.request
from typing import Any, Dict, Tuple


_STATUS_FIELDS = {
    "signals": ("pv_w", "load_w", "battery_charge_w", "battery_soc"),
    "decision": ("allowed", "tier", "surplus_w", "reason", "retry_after_s"),
    "voice": ("allowed", "busy", "seconds", "image_busy", "reason"),
    "energy": ("used_wh", "budget_wh"),
}


def power_source(power) -> str:
    if power.get("mode") == "off":
        return "development"
    source = power.get("source")
    return source if source in ("simulated", "exporter") else "unknown"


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
