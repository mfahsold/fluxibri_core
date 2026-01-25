#!/usr/bin/env python3
"""
Canonical Example: Accessing the Distributed Inference Stack
Fluxibri Cluster (SOTA 2026)

This script demonstrates how to use the OpenAI-compatible API provided by
the llama-box inference stack from within or outside the cluster.

Prerequisites:
    pip install openai
"""

import os
import json
import requests
from typing import List, Dict

# Configuration (Single Source of Truth)
# Internal URL: http://llama-box-api.llama-box-system.svc.cluster.local:8080
# External URL: http://<any-node-ip>:30080
API_BASE_URL = os.getenv("LLM_API_BASE", "http://llm.fluxibri.lan/v1")
API_KEY = os.getenv("LLM_API_KEY", "fluxibri-not-needed-locally")

def test_connection():
    """Verify API connectivity and list available models."""
    print(f"▶ Connecting to: {API_BASE_URL}")
    try:
        response = requests.get(f"{API_BASE_URL}/models", timeout=5)
        response.raise_for_status()
        models = response.json()
        print(f"✓ Connected. Available models:")
        for model in models.get('data', []):
            print(f"  - {model['id']}")
        return True
    except Exception as e:
        print(f"✗ Connection failed: {e}")
        return False

def chat_completion(messages: List[Dict], model: str = None):
    """Run a simple chat completion."""
    
    # Discover model if not specified (DRY)
    if not model:
        try:
            models = requests.get(f"{API_BASE_URL}/models").json()
            model = models["data"][0]["id"]
        except Exception:
            model = "default"
            
    print(f"\n▶ Prompting model: {model}...")
    
    payload = {
        "model": model,
        "messages": messages,
        "temperature": 0.7,
        "max_tokens": 512,
        "stream": True
    }
    
    try:
        response = requests.post(
            f"{API_BASE_URL}/chat/completions",
            json=payload,
            stream=True,
            timeout=120
        )
        response.raise_for_status()
        
        print("Response: ", end="", flush=True)
        for line in response.iter_lines():
            if line:
                line_str = line.decode('utf-8')
                if line_str.startswith("data: "):
                    if line_str == "data: [DONE]":
                        break
                    try:
                        chunk = json.loads(line_str[6:])
                        content = chunk['choices'][0].get('delta', {}).get('content', '')
                        print(content, end="", flush=True)
                    except json.JSONDecodeError:
                        continue
        print("\n")
    except Exception as e:
        print(f"\n✗ Request failed: {e}")

if __name__ == "__main__":
    if test_connection():
        messages = [
            {"role": "system", "content": "You are a helpful assistant running on the Fluxibri AI Cluster."},
            {"role": "user", "content": "Explain what distributed inference is in 2 sentences."}
        ]
        chat_completion(messages)
