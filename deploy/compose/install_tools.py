#!/usr/bin/env python3
"""
Open WebUI Native Artifact Installer

Upserts Fluxibri Tools, Functions, and curated Model Presets for an existing
Open WebUI admin account.
"""

from setup_openwebui import (
    FUNCTIONS_CONFIG,
    MODEL_PRESETS,
    OPENWEB_UI_URL,
    TOOLS_CONFIG,
    require_admin_credentials,
    signin_admin,
    upsert_function,
    upsert_model,
    upsert_tool,
    wait_for_ready,
)


def main() -> None:
    print("🔧 Open WebUI Native Artifact Installer\n")

    try:
        require_admin_credentials()
    except RuntimeError as exc:
        print(f"❌ {exc}")
        raise SystemExit(1) from exc

    if not wait_for_ready(OPENWEB_UI_URL, timeout=30):
        raise SystemExit(1)

    print("🔐 Authenticating as admin...")
    token = signin_admin()
    if not token:
        raise SystemExit(1)

    print("\n🛠️ Upserting tools...")
    for tool in TOOLS_CONFIG:
        upsert_tool(token, tool)

    print("\n⚡ Upserting functions...")
    for function in FUNCTIONS_CONFIG:
        upsert_function(token, function)

    print("\n🧭 Upserting model presets...")
    for model in MODEL_PRESETS:
        upsert_model(token, model)

    print("\n✨ Installation complete!")
    print("\nYou can now use these Open WebUI artifacts:")
    print("  1. @Secure RAG RLS - Search organization knowledge")
    print("  2. @Web Search - Search the internet privately")
    print("  3. @Cognee Knowledge Access - Inspect Cognee knowledge and preview the default dataset")
    print("  4. Cognee Knowledge Actions - Deterministic snapshot + graph actions inside chat")
    print("  5. Fluxibri Knowledge Navigator - Curated preset binding the Cognee tool and graph action")


if __name__ == "__main__":
    main()
