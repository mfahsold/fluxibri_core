"""Powergate adapter: the session service holds a lease, never policy."""

from __future__ import annotations

import json
import urllib.error
import urllib.request
from typing import Any, Dict, Tuple


class PowerClient:
    def __init__(self, base_url: str, model: str = "voice:chain", timeout: float = 5.0):
        base = base_url.rstrip("/")
        if base.endswith("/v1"):
            base = base[:-3].rstrip("/")
        self.base_url = base
        self.model = model
        self.timeout = timeout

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

    def acquire(self) -> Tuple[bool, str, str, int]:
        status, body = self._post("/v1/session", {"capability": "voice"})
        if status == 200 and body.get("grant_id"):
            return True, "", str(body["grant_id"]), int(body.get("seconds_left", 0))
        reason = (body.get("error") or {}).get("message") or (
            "gate unavailable" if status == 0 else "gate HTTP %s" % status)
        if status == 0:
            reason = "powergate_unavailable: " + reason
        return False, reason, "", 0

    def renew(self, grant_id: str) -> Tuple[bool, str, int]:
        if not grant_id:
            return False, "no grant", 0
        status, body = self._post("/v1/session/renew", {"grant_id": grant_id})
        if status == 200:
            return True, "", int(body.get("seconds_left", 0))
        return False, (body.get("error") or {}).get("message") or "gate HTTP %s" % status, 0

    def release(self, grant_id: str) -> bool:
        if not grant_id:
            return True
        status, _ = self._post("/v1/session/end", {"grant_id": grant_id})
        return status == 200

    def status(self) -> Dict[str, Any]:
        if not self.base_url:
            return {"reachable": False, "error": "no gate configured"}
        try:
            with urllib.request.urlopen(self.base_url + "/power", timeout=self.timeout) as response:
                body = json.loads(response.read() or b"{}")
            body["reachable"] = True
            return body
        except (urllib.error.URLError, OSError, ValueError) as error:
            return {"reachable": False, "error": str(error)}
