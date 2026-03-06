import requests
import json
import os
import sys

# Configuration via environment variables (no hardcoded values per AGENTS.md)
BASE_URL = os.environ.get("WEBUI_BASE_URL", "http://localhost:3000").rstrip("/") + "/api/v1"
ADMIN_EMAIL = os.environ.get("WEBUI_ADMIN_EMAIL", "")
ADMIN_PASS = os.environ.get("WEBUI_ADMIN_PASS", "")

if not ADMIN_EMAIL or not ADMIN_PASS:
    print("Error: WEBUI_ADMIN_EMAIL and WEBUI_ADMIN_PASS must be set.")
    print("  export WEBUI_ADMIN_EMAIL=admin@example.com")
    print("  export WEBUI_ADMIN_PASS=yourpassword")
    sys.exit(1)

def login():
    r = requests.post(f"{BASE_URL}/auths/signin", json={"email": ADMIN_EMAIL, "password": ADMIN_PASS})
    if r.status_code == 200:
        return r.json().get('token')
    print("Login failed:", r.text)
    return None

def update_ui_config(token):
    headers = {"Authorization": f"Bearer {token}"}
    
    dir_path = os.path.dirname(os.path.realpath(__file__))
    
    try:
        with open(os.path.join(dir_path, "open-webui-custom.js"), "r") as f:
            custom_js = f.read()
        with open(os.path.join(dir_path, "open-webui-custom.css"), "r") as f:
            custom_css = f.read()
    except Exception as e:
        print(f"Error reading files: {e}")
        return False
        
    print("Setting custom CSS and JS...")
    
    payload = {
        "ui": {
            "APP_NAME": "Fluxibri AI",
            "CUSTOM_CSS": custom_css,
            "CUSTOM_JS": custom_js,
            "SHOW_ADMIN_DETAILS": True
        }
    }
    
    # In versions 0.8+ it is usually POST /api/v1/configs/ui
    r_post = requests.post(f"{BASE_URL}/configs/ui", headers=headers, json=payload)
    print("Status:", r_post.status_code)
    try:
        print("Response:", r_post.json())
    except:
        print("Response (text):", r_post.text)
        
    if r_post.status_code != 200:
        # Try base config
        print("Trying base config endpoint instead...")
        r_base = requests.post(f"{BASE_URL}/configs/base", headers=headers, json={"custom_css": custom_css, "custom_js": custom_js})
        print("Base status:", r_base.status_code)

if __name__ == "__main__":
    token = login()
    if token:
        print("Logged in successfully.")
        update_ui_config(token)
    else:
        print("Could not obtain admin token.")
