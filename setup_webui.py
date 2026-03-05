import requests
import json

BASE_URL = "http://localhost:3000/api/v1"

def signup(name, email, password):
    r = requests.post(f"{BASE_URL}/auths/signup", json={
        "name": name,
        "email": email,
        "password": password
    })
    return r

# Try to register admin
print("Attempting to register Admin user...")
r = signup("Admin", "admin@acme.corp", "password123")
print("Admin SignUp:", r.status_code, r.text)

token = ""
if r.status_code == 200:
    token = r.json().get('token')
else:
    # try login
    r_login = requests.post(f"{BASE_URL}/auths/signin", json={"email": "admin@acme.corp", "password": "password123"})
    if r_login.status_code == 200:
        token = r_login.json().get('token')
        print("Logged in as Admin")
    else:
        print("Could not login as admin:", r_login.text)

if token:
    headers = {"Authorization": f"Bearer {token}"}
    
    # Create Organization Group
    r_group = requests.post(f"{BASE_URL}/groups/create", headers=headers, json={"name": "acme_corp", "description": "ACME Corporation"})
    print("Group create:", r_group.status_code, r_group.text)
    
    # Enable signup globally just in case
    requests.post(f"{BASE_URL}/auths/admin/config", headers=headers, json={"ENABLE_SIGNUP": True})
    
    # Register test users
    print("Attempting to register Test Users...")
    r1 = signup("Alice Dev", "alice@acme.corp", "password123")
    print("Alice SignUp:", r1.status_code, r1.text)

    r2 = signup("Bob Sales", "bob@acme.corp", "password123")
    print("Bob SignUp:", r2.status_code, r2.text)

