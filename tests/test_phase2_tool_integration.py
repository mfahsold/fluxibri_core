#!/usr/bin/env python3
"""
Phase 2 validation for local Open WebUI + Secure RAG integration.
Checks:
1) Native tool registration in Open WebUI
2) Secure RAG query behavior per user
3) User-specific isolation
4) Tool -> inference chaining via LiteLLM
"""

from __future__ import annotations

import os
import sys
from pathlib import Path

import requests

ROOT = Path(__file__).resolve().parents[1]
SECURE_TOOL_PATH = ROOT / "deploy" / "compose"
if str(SECURE_TOOL_PATH) not in sys.path:
    sys.path.insert(0, str(SECURE_TOOL_PATH))

from secure_rag_tool import Tools  # type: ignore  # noqa: E402

OPENWEB_UI_URL = os.environ.get("OPENWEB_UI_URL", "http://localhost:3000")
LITELLM_URL = os.environ.get("LITELLM_URL", "http://localhost:4000")
LITELLM_API_KEY = os.environ.get("LITELLM_API_KEY", "sk-no-key-required")
ADMIN_EMAIL = os.environ.get("ADMIN_EMAIL", "mfahsold@googlemail.com")
ADMIN_PASSWORD = os.environ.get("ADMIN_PASSWORD", "#D2f3R?_j$_#GbL")

DB_URL = os.environ.get(
    "POSTGRES_URL",
    "postgresql://brain_user:brain_password@localhost:5432/open_brain",
)
ORG_ID = os.environ.get("ORG_ID", "group-acme-corp")


def assert_ok(condition: bool, success: str, failure: str) -> None:
    if condition:
        print(f"✅ {success}")
        return
    raise AssertionError(failure)


def openwebui_token() -> str:
    response = requests.post(
        f"{OPENWEB_UI_URL}/api/v1/auths/signin",
        json={"email": ADMIN_EMAIL, "password": ADMIN_PASSWORD},
        timeout=10,
    )
    response.raise_for_status()
    token = response.json().get("token")
    if not token:
        raise RuntimeError("No token returned from Open WebUI auth")
    return token


def test_tool_registration() -> None:
    token = openwebui_token()
    response = requests.get(
        f"{OPENWEB_UI_URL}/api/v1/tools/",
        headers={"Authorization": f"Bearer {token}"},
        timeout=10,
    )
    response.raise_for_status()
    tools = response.json()
    tool_ids = {tool.get("id") for tool in tools}

    assert_ok(
        "secure_rag_rls" in tool_ids,
        "Open WebUI lists tool 'secure_rag_rls'",
        "Tool 'secure_rag_rls' is not registered in Open WebUI",
    )
    assert_ok(
        "web_search" in tool_ids,
        "Open WebUI lists tool 'web_search'",
        "Tool 'web_search' is not registered in Open WebUI",
    )


def test_secure_rag_queries_and_isolation() -> tuple[str, str]:
    tool = Tools()
    tool.valves.POSTGRES_URL = DB_URL
    tool.valves.DEFAULT_ORG_ID = ORG_ID

    alice = tool.secure_rag_search(query="promotion plan", user_id="alice")
    bob = tool.secure_rag_search(query="production database", user_id="bob")
    charlie = tool.secure_rag_search(query="AI policy", user_id="charlie")

    assert_ok(
        "alice" in alice.lower() or "q3 promotion" in alice.lower(),
        "Alice query returned scoped result",
        "Alice query did not return expected scoped content",
    )
    assert_ok(
        "bob" in bob.lower() or "production database" in bob.lower(),
        "Bob query returned scoped result",
        "Bob query did not return expected scoped content",
    )
    assert_ok(
        "acme" in charlie.lower() or "org-public" in charlie.lower(),
        "Charlie query returned org-public knowledge",
        "Charlie query did not return org-public knowledge",
    )

    assert_ok(
        "bob's secret" not in alice.lower(),
        "Alice cannot see Bob private content",
        "Isolation failed: Alice result leaks Bob private content",
    )
    assert_ok(
        "alice's secret" not in bob.lower(),
        "Bob cannot see Alice private content",
        "Isolation failed: Bob result leaks Alice private content",
    )

    return alice, bob


def test_tool_chaining_with_inference(alice_context: str) -> None:
    payload = {
        "model": "eco",
        "messages": [
            {
                "role": "system",
                "content": "You summarize supplied secure context in one sentence.",
            },
            {
                "role": "user",
                "content": (
                    "Context from Secure RAG tool:\n"
                    f"{alice_context}\n\n"
                    "Question: Summarize what this says about Alice's plan."
                ),
            },
        ],
        "temperature": 0.1,
    }

    response = requests.post(
        f"{LITELLM_URL}/v1/chat/completions",
        headers={"Authorization": f"Bearer {LITELLM_API_KEY}"},
        json=payload,
        timeout=30,
    )
    response.raise_for_status()
    data = response.json()

    content = (
        data.get("choices", [{}])[0]
        .get("message", {})
        .get("content", "")
        .strip()
        .lower()
    )

    assert_ok(
        len(content) > 10,
        "LiteLLM returned non-empty chained inference response",
        "Tool chaining failed: empty inference response",
    )
    assert_ok(
        "alice" in content or "promotion" in content or "plan" in content,
        "Inference response reflects Secure RAG context",
        "Tool chaining failed: response does not reflect supplied context",
    )


def main() -> int:
    print("\n🔗 PHASE 2 VALIDATION: TOOL INTEGRATION + RLS + CHAINING\n")
    try:
        test_tool_registration()
        alice_result, _ = test_secure_rag_queries_and_isolation()
        test_tool_chaining_with_inference(alice_result)
    except Exception as exc:
        print(f"\n❌ Phase 2 validation failed: {exc}")
        return 1

    print("\n✅ Phase 2 validation completed successfully")
    print("   - Native tools registered")
    print("   - Secure RAG queries functional")
    print("   - User isolation verified")
    print("   - Tool -> inference chaining verified")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
