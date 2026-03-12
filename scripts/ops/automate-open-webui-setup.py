#!/usr/bin/env python3
"""
Fluxibri Open WebUI Automation Script (SOTA 2026 - v0.8.x compatible)
Purpose: Programmatically configure Open WebUI via REST API with JWT Bootstrap.
"""

import os
import sys
import json
import uuid
import time
import httpx
import logging
import sqlite3
from datetime import datetime, timedelta, timezone

# Configuration
WEBUI_URL = "http://localhost:8080" 
DB_PATH = "/app/backend/data/webui.db"
SECRET_KEY = os.environ.get("WEBUI_SECRET_KEY", "fluxibri-open-webui-secret-key-2026")
LITELLM_URL = "http://litellm.llama-box-system.svc.cluster.local:4000/v1"
LITELLM_KEY = "66ad1aeb284562c34a4031cfd44152b0ff50bff19185d3f6d0a65e60c67a20f7"

logging.basicConfig(level=logging.INFO, format='%(asctime)s - %(levelname)s - %(message)s')
logger = logging.getLogger("webui-automation")

try:
    from jose import jwt
    JOSE_AVAILABLE = True
except ImportError:
    JOSE_AVAILABLE = False

def get_admin_user():
    try:
        conn = sqlite3.connect(DB_PATH)
        cur = conn.cursor()
        cur.execute("SELECT id, email, name, role FROM user WHERE role='admin' LIMIT 1")
        user = cur.fetchone()
        conn.close()
        return user
    except Exception as e:
        logger.error(f"Failed to read database: {e}")
        return None

def generate_admin_token(user):
    if not JOSE_AVAILABLE:
        logger.error("python-jose not available for JWT signing.")
        return None
        
    user_id, email, name, role = user
    payload = {
        "id": user_id,
        "email": email,
        "name": name,
        "role": role,
        "exp": datetime.now(timezone.utc) + timedelta(days=7),
        "jti": str(uuid.uuid4())
    }
    return jwt.encode(payload, SECRET_KEY, algorithm="HS256")

def setup_connections(token):
    headers = {
        "Authorization": f"Bearer {token}",
        "Content-Type": "application/json"
    }

    # 1. OpenAI Config (Note: prefix is /openai, NOT /api/v1/openai)
    logger.info("Configuring OpenAI (LiteLLM)...")
    openai_payload = {
        "ENABLE_OPENAI_API": True,
        "OPENAI_API_BASE_URLS": [LITELLM_URL],
        "OPENAI_API_KEYS": [LITELLM_KEY],
        "OPENAI_API_CONFIGS": {}
    }
    
    # 2. Ollama Config (Note: prefix is /ollama, NOT /api/v1/ollama)
    logger.info("Disabling Ollama...")
    ollama_payload = {
        "ENABLE_OLLAMA_API": False,
        "OLLAMA_BASE_URLS": [],
        "OLLAMA_API_KEYS": [],
        "OLLAMA_API_CONFIGS": {}
    }

    # 3. Models Config (Note: prefix is /api/v1/configs)
    logger.info("Setting Model Defaults...")
    models_payload = {
        "DEFAULT_MODELS": "eco",
        "DEFAULT_PINNED_MODELS": "eco",
        "MODEL_ORDER_LIST": ["eco", "perf", "heavy"],
        "SHOW_ALL_MODELS": False,
        "DEFAULT_MODEL_METADATA": {},
        "DEFAULT_MODEL_PARAMS": {}
    }

    try:
        r1 = httpx.post(f"{WEBUI_URL}/openai/config/update", json=openai_payload, headers=headers)
        logger.info(f"OpenAI: {r1.status_code} {r1.text[:100]}")
        
        r2 = httpx.post(f"{WEBUI_URL}/ollama/config/update", json=ollama_payload, headers=headers)
        logger.info(f"Ollama: {r2.status_code} {r2.text[:100]}")
        
        r3 = httpx.post(f"{WEBUI_URL}/api/v1/configs/models", json=models_payload, headers=headers)
        logger.info(f"Models: {r3.status_code} {r3.text[:100]}")

    except Exception as e:
        logger.error(f"Post-Auth Request Failed: {e}")

if __name__ == "__main__":
    admin = get_admin_user()
    if admin:
        token = generate_admin_token(admin)
        if token:
            setup_connections(token)
    else:
        logger.error("No admin found.")
