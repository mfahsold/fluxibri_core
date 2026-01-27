import subprocess
import os

nodes = [
    {"ip": "192.168.1.12", "user": "codeai", "name": "raspillm8850"},
    {"ip": "192.168.1.15", "user": "codeaijetson", "name": "codeaijetson-desktop"},
    {"ip": "192.168.1.37", "user": "codeai", "name": "codeai-worker-amd64"},
    {"ip": "192.168.1.16", "user": "codeai", "name": "codeai-fluxibriserver"},
    {"ip": "192.168.1.219", "user": "codeai", "name": "pi-worker-1"},
    {"ip": "192.168.1.240", "user": "codeai", "name": "codeai-compute"},
    {"ip": "192.168.1.157", "user": "codeai", "name": "codeai-esprimo-q958"},
]

host_entry = "192.168.1.12 claude.fluxibri.lan"

def update_node(node):
    print(f"--- Updating {node['name']} ({node['ip']}) ---")
    ssh_target = f"{node['user']}@{node['ip']}"
    
    # Command to check and add entry if missing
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
            print(f"SUCCESS: {node['name']} updated or already correct.")
        else:
            print(f"FAILED: {node['name']} - {result.stderr.strip()}")
    except Exception as e:
        print(f"ERROR connecting to {node['name']}: {str(e)}")

for node in nodes:
    update_node(node)
