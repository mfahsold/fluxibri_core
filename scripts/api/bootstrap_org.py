#!/usr/bin/env python3
"""
Open WebUI Organization Bootstrapper
SOTA 2026

Automates the creation of an admin user, multiple standard users, and groups 
via the Open WebUI REST API.

Reduced Friction: Automatically toggles ENABLE_SIGNUP via kubectl exec.
"""

import requests
import json
import os
import sys
import subprocess
import time
import urllib3

# Disable insecure request warnings for local self-signed certs
urllib3.disable_warnings(urllib3.exceptions.InsecureRequestWarning)

BASE_URL = "https://openwebui.fluxibri.lan/api/v1"

class Bootstrapper:
    def __init__(self, admin_email, admin_password, admin_name):
        self.session = requests.Session()
        self.session.headers.update({"Content-Type": "application/json", "Accept": "application/json"})
        self.admin_email = admin_email
        self.admin_password = admin_password
        self.admin_name = admin_name
        self.token = None

    def toggle_signup(self, enable=True):
        """Toggles ENABLE_SIGNUP directly in the SQLite DB via kubectl exec."""
        state = "true" if enable else "false"
        print(f"[*] Setting ENABLE_SIGNUP to {state} in Database...")
        
        # We target the 'config' table where Open WebUI stores PersistentConfig
        python_code = (
            f"import sqlite3, json; "
            f"db=sqlite3.connect('/app/backend/data/webui.db'); "
            f"res = db.execute('SELECT data FROM config WHERE id=1').fetchone(); "
            f"data = json.loads(res[0]); "
            f"data[\"ui\"][\"enable_signup\"] = {'True' if enable else 'False'}; "
            f"db.execute('UPDATE config SET data=? WHERE id=1', (json.dumps(data),)); "
            f"db.commit(); "
            f"print('Done')"
        )
        
        cmd = [
            "kubectl", "exec", "deployment/open-webui", "-n", "default", "--",
            "python", "-c", python_code
        ]
        try:
            subprocess.run(cmd, check=True, capture_output=True, text=True)
            print(f"[+] Signup {'enabled' if enable else 'disabled'} successfully.")
            # Small delay to let the backend pick up the change if it polls
            time.sleep(2)
        except subprocess.CalledProcessError as e:
            print(f"[-] Failed to toggle signup: {e.stderr}")

    def wait_for_backend(self, max_retries=15):
        print("[*] Waiting for Open WebUI backend to be healthy...")
        for i in range(max_retries):
            try:
                resp = requests.get("https://openwebui.fluxibri.lan/health", verify=False, timeout=5)
                if resp.status_code == 200:
                    print("[+] Backend is healthy.")
                    return True
            except:
                pass
            time.sleep(5)
        print("[-] Backend health check timed out.")
        return False

    def signup_admin(self):
        print(f"[*] Registering Admin User: {self.admin_email}...")
        payload = {
            "name": self.admin_name,
            "email": self.admin_email,
            "password": self.admin_password
        }
        try:
            resp = self.session.post(f"{BASE_URL}/auths/signup", json=payload, verify=False, timeout=10)
            if resp.status_code == 200:
                data = resp.json()
                self.token = data.get("token")
                self.session.headers.update({"Authorization": f"Bearer {self.token}"})
                print("[+] Admin registered and authenticated successfully.")
            elif resp.status_code in [400, 403]:
                print(f"[!] Admin signup blocked or exists. Attempting login instead...")
                self.login_admin()
            else:
                print(f"[-] Failed to register admin: {resp.status_code} - {resp.text}")
                sys.exit(1)
        except Exception as e:
            print(f"[-] Signup error: {e}. Trying login...")
            self.login_admin()

    def login_admin(self):
        payload = {
            "email": self.admin_email,
            "password": self.admin_password
        }
        resp = self.session.post(f"{BASE_URL}/auths/signin", json=payload, verify=False)
        if resp.status_code == 200:
            data = resp.json()
            self.token = data.get("token")
            self.session.headers.update({"Authorization": f"Bearer {self.token}"})
            print("[+] Admin logged in successfully.")
        else:
            print(f"[-] Failed to login admin: {resp.status_code} - {resp.text}")
            sys.exit(1)

    def generate_api_key(self):
        print("[*] Generating persistent JWT API Key for Admin...")
        resp = self.session.post(f"{BASE_URL}/auths/api_key", verify=False)
        if resp.status_code == 200:
             key = resp.json().get("api_key")
             print(f"[+] API Key generated.")
             return key
        else:
            return self.token

    def create_user(self, name, email, password, role="user"):
        print(f"[*] Provisioning user: {name} ({email}) with role: {role}...")
        payload = {
            "name": name,
            "email": email,
            "password": password,
            "role": role
        }
        
        # We use the /auths/add endpoint which requires admin privileges
        resp = self.session.post(f"{BASE_URL}/auths/add", json=payload, verify=False)
        
        if resp.status_code == 200:
             print(f"[+] User {email} provisioned successfully.")
             return resp.json().get("id")
        elif resp.status_code == 400 and "already exists" in resp.text.lower():
             print(f"[!] User {email} already exists.")
             return "existing"
        else:
            # Fallback to signup if /add fails (e.g. if we are not yet admin)
            print(f"[-] /auths/add failed ({resp.status_code}). Attemping signup fallback...")
            resp = self.session.post(f"{BASE_URL}/auths/signup", json=payload, verify=False)
            if resp.status_code == 200:
                print(f"[+] User {email} registered via signup.")
                uid = resp.json().get("id")
                if role != "user" and uid:
                    self.update_user_role(uid, role)
                return uid
            
            print(f"[-] Failed to provision user {email}: {resp.status_code} - {resp.text[:100]}")
            return None
            
    def update_user_role(self, user_id, role):
         resp = self.session.post(f"{BASE_URL}/users/update/role", json={"id": user_id, "role": role}, verify=False)
         if resp.status_code == 200:
             print(f"    [+] Role updated to {role}.")

    def get_users(self):
         resp = self.session.get(f"{BASE_URL}/users/all", verify=False)
         if resp.status_code == 200:
             data = resp.json()
             return data if isinstance(data, list) else data.get("data", [])
         return []

    def create_group(self, name, description, user_ids):
        print(f"[*] Creating group: {name}...")
        payload = {"name": name, "description": description, "user_ids": user_ids}
        resp = self.session.post(f"{BASE_URL}/groups/create", json=payload, verify=False)
        if resp.status_code == 200:
             print("[+] Group created.")
             return resp.json()
        return None

if __name__ == "__main__":
    admin_email = "admin@fluxibri.lan"
    admin_password = "OpenWebUi_Admin_2026!"
    
    boot = Bootstrapper(admin_email, admin_password, "Admin_Fluxibri")
    
    if not boot.wait_for_backend():
        sys.exit(1)

    # 1. Enable signup to allow registration
    boot.toggle_signup(enable=True)
    
    # 2. Register Admin
    boot.signup_admin()
    
    # 3. Create Users
    print("\n--- Provisioning Users ---")
    for i in range(1, 6):
        boot.create_user(f"User_{i:02d}", f"user{i}@fluxibri.lan", f"Pass_User_{i:02d}_2026!")
            
    # 4. Create Groups
    print("\n--- Provisioning Groups ---")
    all_users = boot.get_users()
    uids = [u.get("id") for u in all_users if u.get("email") != admin_email and u.get("id")]
    
    if len(uids) >= 5:
        boot.create_group("Research_Team", "Analysts", uids[:3])
        boot.create_group("Dev_Team", "Developers", uids[3:])
    
    # 5. Disable signup for security
    print("\n--- Security Lockdown ---")
    boot.toggle_signup(enable=False)
    
    print("\n[✓] Bootstrap Complete.")
