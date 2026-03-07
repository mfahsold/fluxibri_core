#!/usr/bin/env python3
"""
Bootstrap script for Fluxibri Open WebUI.
Performs holistic setup:
1. Waits for Open WebUI availability.
2. Creates the first Admin Account (Signup).
3. Installs all Native Python Tools via REST API.
"""
import os
import json
import time
import requests
import sys

# Configuration
OPENWEB_UI_URL = os.environ.get("OPENWEB_UI_URL", "http://localhost:3000")
ADMIN_NAME = "Fluxibri Admin"
ADMIN_EMAIL = os.environ.get("ADMIN_EMAIL", "mfahsold@googlemail.com")
ADMIN_PASSWORD = os.environ.get("ADMIN_PASSWORD", "#D2f3R?_j$_#GbL")

TOOLS_CONFIG = [
    {
        "id": "secure_rag_rls",
        "name": "Secure RAG RLS",
        "file": "secure_rag_tool.py",
        "description": "Search organization knowledge base with strict row-level security (RLS)."
    },
    {
        "id": "web_search",
        "name": "Web Search",
        "file": "web_search_tool.py",
        "description": "Search the web using SearXNG (privacy-preserving metasearch engine)."
    },
    {
        "id": "cognee_graph_visualizer",
        "name": "Cognee Graph Visualizer",
        "file": "open-webui-functions/cognee_visualization_tool.py",
        "description": "Native tool to fetch and visualize Cognee Knowledge Graphs directly in chat."
    }
]

def wait_for_ready(url, timeout=60):
    """Wait for Open WebUI to be reachable and healthy"""
    print(f"⏳ Waiting for Open WebUI at {url}...")
    start_time = time.time()
    while time.time() - start_time < timeout:
        try:
            resp = requests.get(f"{url}/health", timeout=2)
            if resp.status_code == 200:
                print("✅ Open WebUI is ready!")
                return True
        except:
            pass
        time.sleep(2)
    print("❌ Timeout reached. Open WebUI not ready.")
    return False

def signup_admin():
    """Sign up the first user as admin"""
    print(f"👤 Creating admin account: {ADMIN_EMAIL}...")
    try:
        resp = requests.post(
            f"{OPENWEB_UI_URL}/api/v1/auths/signup",
            json={
                "name": ADMIN_NAME,
                "email": ADMIN_EMAIL,
                "password": ADMIN_PASSWORD
            },
            timeout=10
        )
        if resp.status_code == 200:
            data = resp.json()
            print("✅ Admin signup successful!")
            return data.get("token")
        else:
            print(f"⚠️ Signup failed or user already exists (Status {resp.status_code}): {resp.text}")
            # Try signin instead
            return signin_admin()
    except Exception as e:
        print(f"❌ Error during signup: {e}")
        return None

def signin_admin():
    """Sign in existing admin"""
    print(f"🔐 Authenticating as {ADMIN_EMAIL}...")
    try:
        resp = requests.post(
            f"{OPENWEB_UI_URL}/api/v1/auths/signin",
            json={
                "email": ADMIN_EMAIL,
                "password": ADMIN_PASSWORD
            },
            timeout=10
        )
        if resp.status_code == 200:
            print("✅ Admin signin successful!")
            return resp.json().get("token")
        else:
            print(f"❌ Signin failed (Status {resp.status_code}): {resp.text}")
            return None
    except Exception as e:
        print(f"❌ Error during signin: {e}")
        return None

def install_tool(token, tool_id, tool_name, tool_content, description):
    """Install tool via API"""
    print(f"🛠️ Installing tool: {tool_name} ({tool_id})...")
    try:
        resp = requests.post(
            f"{OPENWEB_UI_URL}/api/v1/tools/create",
            headers={
                "Authorization": f"Bearer {token}",
                "Content-Type": "application/json"
            },
            json={
                "id": tool_id,
                "name": tool_name,
                "meta": {"description": description},
                "content": tool_content
            },
            timeout=30 # Larger timeout for complex tools
        )
        if resp.status_code in [200, 201]:
            print(f"✅ Tool '{tool_name}' installed.")
            return True
        else:
            # Check if it fails because it already exists
            if "already exists" in resp.text.lower():
                 print(f"ℹ️ Tool '{tool_name}' already exists. Skipping.")
                 return True
            print(f"⚠️ Tool '{tool_name}' failed (Status {resp.status_code}): {resp.text}")
            return False
    except Exception as e:
        print(f"❌ Installation error: {e}")
        return False

def main():
    if not wait_for_ready(OPENWEB_UI_URL):
        sys.exit(1)
    
    token = signup_admin()
    if not token:
        print("❌ Could not obtain authentication token. Exiting.")
        sys.exit(1)
        
    for tool in TOOLS_CONFIG:
        path = tool["file"]
        if not os.path.isabs(path):
            # Paths relative to the script's directory if needed
            # For simplicity, assume running from correctly mapped folder
            pass
        
        try:
            with open(path, "r") as f:
                content = f.read()
            install_tool(token, tool["id"], tool["name"], content, tool["description"])
        except FileNotFoundError:
            print(f"❌ File not found: {path}")
        except Exception as e:
            print(f"❌ Error reading {path}: {e}")

    print("\n✨ Holistic configuration complete!")

if __name__ == "__main__":
    main()
