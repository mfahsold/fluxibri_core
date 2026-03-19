#!/usr/bin/env python3
"""
Bootstrap script for Fluxibri Open WebUI.

Performs holistic setup:
1. Waits for Open WebUI availability.
2. Creates or signs in the admin account.
3. Upserts native Tools, Functions, and curated Model Presets via REST API.
"""

from __future__ import annotations

import os
import sys
import time
from pathlib import Path

import requests


SCRIPT_DIR = Path(__file__).resolve().parent
OPENWEB_UI_URL = os.environ.get("OPENWEB_UI_URL", "http://localhost:3000").rstrip("/")
ADMIN_NAME = os.environ.get("ADMIN_NAME", "Fluxibri Admin")
ADMIN_EMAIL = os.environ.get("ADMIN_EMAIL", "")
ADMIN_PASSWORD = os.environ.get("ADMIN_PASSWORD", "")

TOOLS_CONFIG = [
    {
        "id": "secure_rag_rls",
        "name": "Secure RAG RLS",
        "file": "secure_rag_tool.py",
        "description": "Search organization knowledge base with strict row-level security (RLS).",
    },
    {
        "id": "web_search",
        "name": "Web Search",
        "file": "web_search_tool.py",
        "description": "Search the web using SearXNG (privacy-preserving metasearch engine).",
    },
    {
        "id": "cognee_knowledge_access",
        "name": "Cognee Knowledge Access",
        "file": "open-webui-functions/cognee_visualization_tool.py",
        "description": "Native tool to list Cognee knowledge, preview the default dataset, run live searches through the MCP proxy, and open the user's graph visualizer.",
    },
]

FUNCTIONS_CONFIG = [
    {
        "id": "cognee_graph_panel",
        "name": "Cognee Knowledge Actions",
        "file": "open-webui-functions/cognee_graph_panel_action.py",
        "description": "Deterministic Cognee action bundle with a knowledge snapshot card and an inline graph panel.",
    }
]

MODEL_PRESETS = [
    {
        "id": "fluxibri_knowledge_navigator",
        "base_model_id": "heavy",
        "name": "Fluxibri Knowledge Navigator",
        "meta": {
            "profile_image_url": "/static/favicon.png",
            "description": "Curated Fluxibri preset for Cognee-backed inventory, deterministic snapshot and graph actions, and follow-up knowledge questions.",
            "capabilities": {
                "citations": True,
                "file_context": True,
            },
            "toolIds": ["cognee_knowledge_access"],
            "actionIds": ["cognee_graph_panel"],
            "tags": ["fluxibri", "knowledge", "cognee"],
            "suggestion_prompts": [
                {
                    "title": ["Show my Cognee knowledge", "and preview the default dataset"],
                    "content": "Show my Cognee knowledge inventory and preview the default dataset.",
                },
                {
                    "title": ["Search my knowledge", "for the key facts"],
                    "content": "Search my Cognee knowledge for the most important facts from my recent uploads.",
                },
                {
                    "title": ["Prepare the graph view", "for visual exploration"],
                    "content": "Summarize what Cognee currently knows and then guide me to the Knowledge Graph action for visual exploration.",
                },
            ],
        },
        "params": {
            "system_prompt": "Du bist ein Buchexperte mit Zugang zu einer Wissensdatenbank hochgeladener Fachbücher. Bei jeder Frage MUSS du: 1) Nur Wissen aus den Büchern verwenden (KEINE generischen Antworten), 2) Deine Antworten mit konkreten Zitaten oder Seitenangaben belegen, 3) Bei Fragen außerhalb der Bücher klar sagen: 'Das ist nicht in meinen Büchern beschrieben.' Dein Ziel: Präzise, belegte Antworten statt Halluzinationen.",
            "top_k": 10,
            "hybrid_search": True,
            "citation_style": "explicit_with_sources",
        },
    }
]


def require_admin_credentials() -> None:
    missing = [name for name, value in (("ADMIN_EMAIL", ADMIN_EMAIL), ("ADMIN_PASSWORD", ADMIN_PASSWORD)) if not value]
    if missing:
        raise RuntimeError(f"Missing required environment variables: {', '.join(missing)}")


def headers(token: str) -> dict[str, str]:
    return {
        "Authorization": f"Bearer {token}",
        "Content-Type": "application/json",
    }


def resolve_text_file(relative_path: str) -> str:
    return (SCRIPT_DIR / relative_path).read_text(encoding="utf-8")


def wait_for_ready(url: str, timeout: int = 60) -> bool:
    print(f"⏳ Waiting for Open WebUI at {url}...")
    start_time = time.time()
    while time.time() - start_time < timeout:
        try:
            response = requests.get(f"{url}/health", timeout=2)
            if response.status_code == 200:
                print("✅ Open WebUI is ready!")
                return True
        except requests.RequestException:
            pass
        time.sleep(2)
    print("❌ Timeout reached. Open WebUI not ready.")
    return False


def signup_admin() -> str | None:
    print(f"👤 Creating admin account: {ADMIN_EMAIL}...")
    try:
        response = requests.post(
            f"{OPENWEB_UI_URL}/api/v1/auths/signup",
            json={
                "name": ADMIN_NAME,
                "email": ADMIN_EMAIL,
                "password": ADMIN_PASSWORD,
            },
            timeout=10,
        )
        if response.status_code == 200:
            print("✅ Admin signup successful!")
            return response.json().get("token")

        print(f"⚠️ Signup returned {response.status_code}; trying signin instead.")
        return signin_admin()
    except requests.RequestException as exc:
        print(f"⚠️ Signup error: {exc}; trying signin instead.")
        return signin_admin()


def signin_admin() -> str | None:
    print(f"🔐 Authenticating as {ADMIN_EMAIL}...")
    try:
        response = requests.post(
            f"{OPENWEB_UI_URL}/api/v1/auths/signin",
            json={
                "email": ADMIN_EMAIL,
                "password": ADMIN_PASSWORD,
            },
            timeout=10,
        )
        if response.status_code == 200:
            print("✅ Admin signin successful!")
            return response.json().get("token")

        print(f"❌ Signin failed (status {response.status_code}): {response.text}")
        return None
    except requests.RequestException as exc:
        print(f"❌ Error during signin: {exc}")
        return None


def get_resource(url: str, token: str, params: dict | None = None) -> requests.Response:
    return requests.get(url, headers=headers(token), params=params, timeout=20)


def post_resource(url: str, token: str, payload: dict) -> requests.Response:
    return requests.post(url, headers=headers(token), json=payload, timeout=30)


def upsert_tool(token: str, spec: dict) -> bool:
    content = resolve_text_file(spec["file"])
    payload = {
        "id": spec["id"],
        "name": spec["name"],
        "meta": {"description": spec["description"]},
        "content": content,
    }
    existing = get_resource(f"{OPENWEB_UI_URL}/api/v1/tools/id/{spec['id']}", token)
    if existing.status_code == 200:
        response = post_resource(
            f"{OPENWEB_UI_URL}/api/v1/tools/id/{spec['id']}/update",
            token,
            payload,
        )
        verb = "updated"
    else:
        response = post_resource(f"{OPENWEB_UI_URL}/api/v1/tools/create", token, payload)
        verb = "installed"

    if response.status_code in (200, 201):
        print(f"✅ Tool '{spec['name']}' {verb}.")
        return True

    print(f"⚠️ Tool '{spec['name']}' failed ({response.status_code}): {response.text[:400]}")
    return False


def upsert_function(token: str, spec: dict) -> bool:
    content = resolve_text_file(spec["file"])
    payload = {
        "id": spec["id"],
        "name": spec["name"],
        "meta": {"description": spec["description"]},
        "content": content,
    }
    existing = get_resource(f"{OPENWEB_UI_URL}/api/v1/functions/id/{spec['id']}", token)
    if existing.status_code == 200:
        response = post_resource(
            f"{OPENWEB_UI_URL}/api/v1/functions/id/{spec['id']}/update",
            token,
            payload,
        )
        verb = "updated"
    else:
        response = post_resource(f"{OPENWEB_UI_URL}/api/v1/functions/create", token, payload)
        verb = "installed"

    if response.status_code in (200, 201):
        print(f"✅ Function '{spec['name']}' {verb}.")
        return True

    print(f"⚠️ Function '{spec['name']}' failed ({response.status_code}): {response.text[:400]}")
    return False


def upsert_model(token: str, spec: dict) -> bool:
    existing = get_resource(
        f"{OPENWEB_UI_URL}/api/v1/models/model",
        token,
        params={"id": spec["id"]},
    )
    access_grants = []
    if existing.status_code == 200:
        try:
            access_grants = existing.json().get("access_grants") or []
        except ValueError:
            access_grants = []

    payload = {
        "id": spec["id"],
        "base_model_id": spec["base_model_id"],
        "name": spec["name"],
        "meta": spec["meta"],
        "params": spec.get("params", {}),
        "access_grants": access_grants,
        "is_active": True,
    }

    if existing.status_code == 200:
        response = post_resource(
            f"{OPENWEB_UI_URL}/api/v1/models/model/update",
            token,
            payload,
        )
        verb = "updated"
    else:
        response = post_resource(f"{OPENWEB_UI_URL}/api/v1/models/create", token, payload)
        verb = "installed"

    if response.status_code in (200, 201):
        print(f"✅ Model preset '{spec['name']}' {verb}.")
        return True

    print(f"⚠️ Model preset '{spec['name']}' failed ({response.status_code}): {response.text[:400]}")
    return False


def main() -> None:
    try:
        require_admin_credentials()
    except RuntimeError as exc:
        print(f"❌ {exc}")
        sys.exit(1)

    if not wait_for_ready(OPENWEB_UI_URL):
        sys.exit(1)

    token = signup_admin()
    if not token:
        print("❌ Could not obtain authentication token. Exiting.")
        sys.exit(1)

    for tool in TOOLS_CONFIG:
        upsert_tool(token, tool)

    for function in FUNCTIONS_CONFIG:
        upsert_function(token, function)

    for model in MODEL_PRESETS:
        upsert_model(token, model)

    print("\n✨ Holistic Open WebUI configuration complete!")


if __name__ == "__main__":
    main()
