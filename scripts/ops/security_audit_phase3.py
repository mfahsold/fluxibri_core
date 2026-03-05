#!/usr/bin/env python3
"""
Phase 3 security smoke audit for local deployment.
Checks core auth + isolation invariants (non-destructive).
"""

from __future__ import annotations

import sys
from pathlib import Path

import requests

ROOT = Path(__file__).resolve().parents[2]
SECURE_TOOL_PATH = ROOT / "deploy" / "compose"
if str(SECURE_TOOL_PATH) not in sys.path:
    sys.path.insert(0, str(SECURE_TOOL_PATH))

from secure_rag_tool import Tools  # type: ignore  # noqa: E402

OPENWEB_UI_URL = "http://localhost:3000"
LITELLM_URL = "http://localhost:4000"
ADMIN_EMAIL = "mfahsold@googlemail.com"
ADMIN_PASSWORD = "#D2f3R?_j$_#GbL"


def check(cond: bool, ok: str, fail: str) -> None:
    if not cond:
        raise AssertionError(fail)
    print(f"✅ {ok}")


def main() -> int:
    print("\n🛡️ Phase 3 Security Audit (Smoke)\n")

    litellm_ok = False
    for endpoint in ("/health", "/health/readiness"):
        try:
            probe = requests.get(f"{LITELLM_URL}{endpoint}", timeout=10)
            if probe.status_code == 200:
                litellm_ok = True
                break
        except Exception:
            continue
    check(litellm_ok, "LiteLLM health endpoint reachable", "LiteLLM health check failed")

    health_webui = requests.get(f"{OPENWEB_UI_URL}/health", timeout=10)
    check(health_webui.status_code == 200, "Open WebUI health endpoint reachable", "Open WebUI health check failed")

    bad_login = requests.post(
        f"{OPENWEB_UI_URL}/api/v1/auths/signin",
        json={"email": ADMIN_EMAIL, "password": "wrong-password"},
        timeout=10,
    )
    check(bad_login.status_code in (400, 401), "Invalid credentials are rejected", "Invalid login was unexpectedly accepted")

    unauth_tools = requests.get(f"{OPENWEB_UI_URL}/api/v1/tools/", timeout=10)
    check(unauth_tools.status_code in (401, 403), "Unauthenticated tools API is blocked", "Tools API is exposed without auth")

    login = requests.post(
        f"{OPENWEB_UI_URL}/api/v1/auths/signin",
        json={"email": ADMIN_EMAIL, "password": ADMIN_PASSWORD},
        timeout=10,
    )
    login.raise_for_status()
    token = login.json().get("token")
    check(bool(token), "Admin token issued for valid credentials", "No token issued for valid admin login")

    tools = requests.get(
        f"{OPENWEB_UI_URL}/api/v1/tools/",
        headers={"Authorization": f"Bearer {token}"},
        timeout=10,
    )
    tools.raise_for_status()
    tool_ids = {entry.get("id") for entry in tools.json()}
    check("secure_rag_rls" in tool_ids, "Secure RAG tool present", "Secure RAG tool missing")

    secure_tool = Tools()
    secure_tool.valves.POSTGRES_URL = "postgresql://brain_user:brain_password@localhost:5432/open_brain"
    secure_tool.valves.DEFAULT_ORG_ID = "group-acme-corp"

    malicious = secure_tool.secure_rag_search(query="policy", user_id="alice' OR 1=1 --")
    check("bob's secret" not in malicious.lower(), "Parameterized query blocks SQLi-style data breakout", "Potential SQL injection breakout detected")

    alice = secure_tool.secure_rag_search(query="promotion", user_id="alice")
    bob = secure_tool.secure_rag_search(query="database", user_id="bob")
    check("bob's secret" not in alice.lower(), "Alice cannot read Bob private chunk", "RLS isolation leak: Alice can read Bob")
    check("alice's secret" not in bob.lower(), "Bob cannot read Alice private chunk", "RLS isolation leak: Bob can read Alice")

    print("\n✅ Security smoke audit passed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
