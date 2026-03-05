#!/usr/bin/env python3
"""
Open WebUI Native Tools Installer
Registers Secure RAG RLS and Web Search tools automatically
"""
import os
import json
import time
import requests
import sys

OPENWEB_UI_URL = os.environ.get("OPENWEB_UI_URL", "http://localhost:3000")
ADMIN_EMAIL = os.environ.get("ADMIN_EMAIL", "mfahsold@googlemail.com")
ADMIN_PASSWORD = os.environ.get("ADMIN_PASSWORD", "#D2f3R?_j$_#GbL")

def get_admin_token():
    """Get admin JWT token from Open WebUI"""
    try:
        resp = requests.post(
            f"{OPENWEB_UI_URL}/api/v1/auths/signin",
            json={"email": ADMIN_EMAIL, "password": ADMIN_PASSWORD},
            timeout=5
        )
        if resp.status_code == 200:
            return resp.json().get("token")
        else:
            print(f"❌ Login failed: {resp.status_code}")
            return None
    except Exception as e:
        print(f"❌ Login error: {e}")
        return None

def install_tool(token, tool_id, tool_name, tool_content, description):
    """Install a native Python tool in Open WebUI"""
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
            timeout=10
        )
        
        if resp.status_code in [200, 201]:
            print(f"✅ Tool '{tool_name}' installed successfully")
            return True
        else:
            print(f"⚠️ Tool '{tool_name}' status {resp.status_code}: {resp.text[:200]}")
            return False
    
    except Exception as e:
        print(f"❌ Installation error for '{tool_name}': {e}")
        return False

def main():
    print("🔧 Open WebUI Native Tools Installer\n")
    
    # Try to connect to Open WebUI
    try:
        requests.get(f"{OPENWEB_UI_URL}/health", timeout=3)
        print(f"✅ Open WebUI is reachable at {OPENWEB_UI_URL}\n")
    except:
        print(f"❌ Cannot reach Open WebUI at {OPENWEB_UI_URL}")
        print(f"   Make sure it's running: docker-compose -f deploy/compose/docker-compose.yml up -d")
        sys.exit(1)
    
    # Get admin token
    print("🔐 Authenticating as admin...")
    token = get_admin_token()
    if not token:
        sys.exit(1)
    print(f"✅ Authenticated. Token: {token[:20]}...\n")
    
    # 1. Install Secure RAG RLS Tool
    print("📚 Installing 'Secure RAG RLS' tool...")
    with open("secure_rag_tool.py", "r") as f:
        rag_tool_content = f.read()
    
    install_tool(
        token,
        "secure_rag_rls",
        "Secure RAG RLS",
        rag_tool_content,
        "Search organization knowledge base with strict row-level security (RLS). Each user can only access public documents and their own private documents."
    )
    
    # 2. Install Web Search Tool
    print("\n🔍 Installing 'Web Search' tool (via SearXNG)...")
    with open("web_search_tool.py", "r") as f:
        web_search_content = f.read()
    
    install_tool(
        token,
        "web_search",
        "Web Search",
        web_search_content,
        "Search the web using SearXNG (privacy-preserving metasearch engine). Aggregates results from Google, Bing, DuckDuckGo, and others without tracking."
    )
    
    print("\n✨ Installation complete!")
    print("\nYou can now use these tools in Open WebUI:")
    print("  1. @Secure RAG RLS - Search organization knowledge")
    print("  2. @Web Search - Search the internet privately")

if __name__ == "__main__":
    main()
