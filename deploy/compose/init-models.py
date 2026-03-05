#!/usr/bin/env python3
"""
OpenWebUI Model Initialization Script
Automatically fetches models from LiteLLM and makes them available to all users.
"""

import sqlite3
import sys
import time
import requests
import uuid
from datetime import datetime

def get_litellm_models():
    """Fetch available models from LiteLLM backend"""
    try:
        # Try without auth first
        response = requests.get(
            "http://litellm:4000/v1/models",
            timeout=2
        )
        if response.status_code == 401:
            # Try with API key
            response = requests.get(
                "http://litellm:4000/v1/models",
                headers={"Authorization": "Bearer sk-no-key-required"},
                timeout=2
            )
        
        if response.status_code == 200:
            data = response.json()
            return [model['id'] for model in data.get('data', [])]
    except Exception as e:
        print(f"⚠️  Could not fetch LiteLLM models: {e}")
    
    return []

def init_models_in_db():
    """Initialize models in OpenWebUI database"""
    db_path = "/app/backend/data/webui.db"
    
    try:
        conn = sqlite3.connect(db_path)
        cursor = conn.cursor()
        
        # Check if we need to wait for DB to be ready
        max_retries = 5
        for attempt in range(max_retries):
            try:
                cursor.execute("SELECT COUNT(*) FROM model")
                cursor.fetchone()
                break
            except sqlite3.OperationalError:
                if attempt < max_retries - 1:
                    print(f"⏳ Waiting for database ({attempt + 1}/{max_retries})...")
                    time.sleep(1)
                else:
                    raise
        
        # Create a system user for models (if not using admin)
        # Or use existing admin user
        cursor.execute("SELECT id FROM user WHERE role = 'admin' LIMIT 1")
        admin_user = cursor.fetchone()
        if not admin_user:
            print("⚠️  No admin user found, cannot create models")
            return False
        
        admin_id = admin_user[0]
        print(f"✓ Found admin user: {admin_id[:8]}...")
        
        # Get models from LiteLLM
        litellm_models = get_litellm_models()
        if not litellm_models:
            print("⚠️  No models found in LiteLLM")
            litellm_models = ["eco", "qwen2.5-0.5b"]  # Fallback defaults
        
        print(f"✓ Available models: {', '.join(litellm_models)}")
        
        # Ensure models exist in database
        current_time = int(time.time() * 1000)  # milliseconds
        
        for model_name in litellm_models:
            cursor.execute("SELECT id FROM model WHERE id = ?", (model_name,))
            existing = cursor.fetchone()
            
            if not existing:
                model_id = str(uuid.uuid4())
                print(f"  Creating model: {model_name}")
                cursor.execute("""
                    INSERT INTO model (id, user_id, base_model_id, name, meta, params, created_at, updated_at, is_active)
                    VALUES (?, ?, NULL, ?, '{}', '{}', ?, ?, 1)
                """, (model_name, admin_id, model_name, current_time, current_time))
            else:
                print(f"  ✓ Model exists: {model_name}")
        
        conn.commit()
        
        # Grant access to public models for all users
        cursor.execute("SELECT id FROM user")
        all_users = [row[0] for row in cursor.fetchall()]
        
        print(f"✓ Found {len(all_users)} users")
        
        for user_id in all_users:
            for model_name in litellm_models:
                cursor.execute(
                    "SELECT id FROM access_grant WHERE resource_type = ? AND resource_id = ? AND principal_id = ?",
                    ("model", model_name, user_id)
                )
                if not cursor.fetchone():
                    grant_id = str(uuid.uuid4())
                    print(f"  Granting {model_name} to user {user_id[:8]}...")
                    cursor.execute("""
                        INSERT INTO access_grant (id, resource_type, resource_id, principal_type, principal_id, permission, created_at)
                        VALUES (?, ?, ?, ?, ?, ?, ?)
                    """, (grant_id, "model", model_name, "user", user_id, "access", current_time))
        
        conn.commit()
        conn.close()
        
        print("✅ All models and access grants initialized!")
        return True
        
    except Exception as e:
        print(f"❌ Error initializing models: {e}")
        import traceback
        traceback.print_exc()
        return False

if __name__ == "__main__":
    print("🚀 OpenWebUI Model Initialization Started")
    success = init_models_in_db()
    sys.exit(0 if success else 1)
