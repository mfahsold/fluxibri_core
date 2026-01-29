import subprocess
import os
import re

# Resolve paths
script_dir = os.path.dirname(os.path.abspath(__file__))
config_path = os.path.join(script_dir, "../config/cluster_hosts.sh")

nodes = []
ingress_ip = None

# Parse Bash config (Single Source of Truth)
try:
    with open(config_path, "r") as f:
        content = f.read()
        
        # Extract Ingress IP
        ingress_match = re.search(r'export INGRESS_IP="([\d\.]+)"', content)
        if ingress_match:
            ingress_ip = ingress_match.group(1)
        
        # Extract Nodes
        # Looking for strings inside HOSTS_CONFIG=( ... )
        in_array = False
        for line in content.splitlines():
            line = line.strip()
            if line.startswith("HOSTS_CONFIG=("):
                in_array = True
                continue
            if line == ")":
                in_array = False
                continue
                
            if in_array and "|" in line:
                # Remove quotes and parse
                clean_line = line.strip('"').strip("'")
                parts = clean_line.split("|")
                # Schema: "role|hostname|ip|username"
                if len(parts) >= 4:
                    nodes.append({
                        "role": parts[0],
                        "name": parts[1],
                        "ip": parts[2],
                        "user": parts[3]
                    })

    if not ingress_ip:
        raise ValueError("INGRESS_IP not found in config")
        
except Exception as e:
    print(f"Error parsing config: {e}")
    print("Falling back to hardcoded defaults (legacy)")
    ingress_ip = "192.168.1.37"
    nodes = [
        {"ip": "192.168.1.12", "user": "codeai", "name": "raspillm8850"},
    ]

# Define the Host Entry
host_entry = f"{ingress_ip} claude.fluxibri.lan"
print(f"Ensuring host entry: {host_entry}")

def update_node(node):
    print(f"--- Updating {node['name']} ({node['ip']}) ---")
    ssh_target = f"{node['user']}@{node['ip']}"
    
    # Command to check and add entry if missing
    # Note: Requires sudo NOPASSWD or interactive session (batch mode might fail if sudo requires pw)
    cmd = (
        f"grep -q 'claude.fluxibri.lan' /etc/hosts || "
        f"echo '{host_entry}' | sudo tee -a /etc/hosts"
    )
    
    try:
        # Use -o ConnectTimeout to fail fast
        result = subprocess.run(
            ["ssh", "-o", "ConnectTimeout=5", "-o", "BatchMode=yes", ssh_target, cmd],
            capture_output=True, text=True
        )
        
        if result.returncode == 0:
            print("✅ Success")
        else:
            print(f"❌ Failed: {result.stderr.strip()}")
            if "sudo" in result.stderr:
                print("   (Hint: Check sudo NOPASSWD settings)")
    except Exception as Ex:
        print(f"⚠️ Error: {Ex}")

# Execute
for node in nodes:
    update_node(node)
