import os
import subprocess

# Resolve paths
script_dir = os.path.dirname(os.path.abspath(__file__))
config_path = os.path.join(script_dir, "../config/cluster_hosts.sh")

nodes = []
ingress_ip = None

# Parse Bash config by sourcing it in a shell, so compatibility logic stays in one place.
try:
    result = subprocess.run(
        [
            "bash",
            "-lc",
            (
                f"source {config_path!r}; "
                "printf 'INGRESS=%s\\n' \"$INGRESS_IP\"; "
                "for node in \"${HOSTS_CONFIG[@]}\"; do printf 'NODE=%s\\n' \"$node\"; done"
            ),
        ],
        capture_output=True,
        text=True,
        check=True,
    )

    for raw_line in result.stdout.splitlines():
        if raw_line.startswith("INGRESS="):
            ingress_ip = raw_line.split("=", 1)[1].strip() or None
            continue
        if raw_line.startswith("NODE="):
            parts = raw_line.split("=", 1)[1].split("|")
            if len(parts) >= 4:
                nodes.append(
                    {
                        "role": parts[0],
                        "name": parts[1],
                        "ip": parts[2],
                        "user": parts[3],
                    }
                )

    if not ingress_ip or not nodes:
        raise ValueError("cluster host compatibility config returned no usable nodes")

except Exception as e:
    print(f"Error parsing config: {e}")
    raise SystemExit(1)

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
