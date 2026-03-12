#!/usr/bin/env python3
"""
Open WebUI REST API Client
SOTA 2026

This script provides a clean class wrapper to interact with the Open WebUI HTTP REST API.
It demonstrates how to authenticate, list models, fetch users, and send a chat completion prompt.

Usage:
  export WEBUI_API_KEY="your-jwt-api-key-here"
  export WEBUI_URL="https://openwebui.fluxibri.lan" # or http://localhost:8080 if port forwarded
  python3 scripts/api/openwebui_client.py
"""

import os
import sys
import json
import argparse
import requests

class OpenWebUIClient:
    def __init__(self, base_url: str, api_key: str):
        self.base_url = base_url.rstrip("/")
        self.session = requests.Session()
        self.session.headers.update({
            "Authorization": f"Bearer {api_key}",
            "Content-Type": "application/json",
            "Accept": "application/json"
        })

    def get_models(self):
        """Fetch available models (typically populated from LiteLLM)."""
        url = f"{self.base_url}/api/models"
        response = self.session.get(url, verify=False) # Disable verify for local certs if needed
        response.raise_for_status()
        return response.json()

    def get_users(self):
        """Fetch all registered users (Requires Admin API Key)."""
        url = f"{self.base_url}/api/v1/users"
        response = self.session.get(url, verify=False)
        response.raise_for_status()
        return response.json()

    def chat_completion(self, model: str, message: str):
        """Send a basic chat completion request in OpenAI format."""
        url = f"{self.base_url}/api/chat/completions"
        payload = {
            "model": model,
            "messages": [
                {"role": "user", "content": message}
            ]
        }
        response = self.session.post(url, json=payload, verify=False)
        response.raise_for_status()
        return response.json()


def main():
    parser = argparse.ArgumentParser(description="Open WebUI API Client Tool")
    parser.add_argument("--url", default=os.getenv("WEBUI_URL", "https://openwebui.fluxibri.lan"), 
                        help="Base URL for Open WebUI (default: https://openwebui.fluxibri.lan)")
    parser.add_argument("--key", default=os.getenv("WEBUI_API_KEY"), 
                        help="JWT API Key (default: looks for WEBUI_API_KEY env var)")
    parser.add_argument("--action", choices=["models", "users", "chat"], default="models",
                        help="Action to perform")
    parser.add_argument("--model", default="gpt-3.5-turbo", help="Model ID to use for chat (default: gpt-3.5-turbo)")
    parser.add_argument("--prompt", default="Hello, cluster!", help="Prompt text for chat action")

    args = parser.parse_args()

    if not args.key:
        print("Error: API Key is required. Set WEBUI_API_KEY or pass --key", file=sys.stderr)
        sys.exit(1)

    # Disable annoying warnings for self-signed certificates in dev environments
    import urllib3
    urllib3.disable_warnings(urllib3.exceptions.InsecureRequestWarning)

    client = OpenWebUIClient(args.url, args.key)

    try:
        if args.action == "models":
            print("[*] Fetching Models...")
            res = client.get_models()
            print(json.dumps(res, indent=2))
        elif args.action == "users":
            print("[*] Fetching Users...")
            res = client.get_users()
            print(json.dumps(res, indent=2))
        elif args.action == "chat":
            print(f"[*] Sending prompt: '{args.prompt}' to model: {args.model}")
            res = client.chat_completion(args.model, args.prompt)
            print(json.dumps(res, indent=2))
    except requests.exceptions.HTTPError as e:
        print(f"[-] HTTP Error: {e.response.status_code} - {e.response.text}", file=sys.stderr)
    except Exception as e:
        print(f"[-] Error: {e}", file=sys.stderr)

if __name__ == "__main__":
    main()
