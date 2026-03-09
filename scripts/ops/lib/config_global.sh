#!/bin/bash
#
# config_global.sh
# Minimal helper for reading deploy/k3s/config-global.yaml.
# Uses python3 if available; falls back to a basic parser for limited keys.
#

config_global_default_path() {
    if [ -n "${FLUXIBRI_CONFIG_GLOBAL:-}" ]; then
        echo "$FLUXIBRI_CONFIG_GLOBAL"
        return 0
    fi

    local lib_dir
    lib_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
    local repo_root
    repo_root="$(cd "$lib_dir/../../.." && pwd)"
    echo "$repo_root/deploy/k3s/config-global.yaml"
}

config_global_export() {
    local config_path="${1:-$(config_global_default_path)}"

    if ! command -v python3 >/dev/null 2>&1; then
        return 1
    fi

    python3 - "$config_path" <<'PY'
import sys
import shlex

path = sys.argv[1]
text = ""
try:
    with open(path, "r", encoding="utf-8") as fh:
        text = fh.read()
except Exception:
    print("CONFIG_GLOBAL_ERROR='config-global.yaml not readable'")
    sys.exit(0)

def clean(value):
    if value is None:
        return ""
    return str(value).strip().strip('"').strip("'")

data = None
try:
    import yaml  # type: ignore
except Exception:
    yaml = None

cluster_domain = ""
registry_url = ""
registry_external_ip = ""
registry_external_port = ""
control_plane_host = ""
hostnames = {}
nfs_server = ""
nfs_path = ""

if yaml is not None:
    try:
        parsed = yaml.safe_load(text) or {}
        registry = parsed.get("registry", {}) if isinstance(parsed, dict) else {}
        cluster = parsed.get("cluster", {}) if isinstance(parsed, dict) else {}
        control_plane = cluster.get("controlPlane", {}) if isinstance(cluster, dict) else {}
        registry_url = clean(registry.get("url", ""))
        registry_external_ip = clean(registry.get("externalIP", "")) or clean(registry.get("host", ""))
        registry_external_port = clean(registry.get("externalPort", "")) or clean(registry.get("port", ""))
        cluster_domain = clean(cluster.get("clusterDomain", ""))
        control_plane_host = clean(control_plane.get("host", ""))
        hostnames = cluster.get("hostnames", {}) if isinstance(cluster, dict) else {}
        storage = parsed.get("storage", {}) if isinstance(parsed, dict) else {}
        nfs = storage.get("nfs", {}) if isinstance(storage, dict) else {}
        main_nfs = nfs.get("main", {}) if isinstance(nfs, dict) else {}
        nfs_server = clean(main_nfs.get("server", ""))
        nfs_path = clean(main_nfs.get("path", ""))
    except Exception:
        hostnames = {}

if not cluster_domain and not registry_url and not registry_external_ip and not registry_external_port and not control_plane_host and not hostnames and not nfs_server and not nfs_path:
    in_registry = False
    in_cluster = False
    in_control_plane = False
    in_hostnames = False
    in_storage = False
    in_nfs = False
    in_nfs_main = False
    for line in text.splitlines():
        stripped = line.strip()
        if not stripped or stripped.startswith("#"):
            continue
        indent = len(line) - len(line.lstrip(" "))
        if indent == 0:
            in_registry = stripped.startswith("registry:")
            in_cluster = stripped.startswith("cluster:")
            in_storage = stripped.startswith("storage:")
            in_hostnames = False
            in_nfs = False
            in_nfs_main = False
            continue
        if in_registry and indent == 2 and stripped.startswith("url:"):
            registry_url = clean(stripped.split(":", 1)[1])
        if in_registry and indent == 2 and stripped.startswith("externalIP:"):
            registry_external_ip = clean(stripped.split(":", 1)[1])
        if in_registry and indent == 2 and stripped.startswith("externalPort:"):
            registry_external_port = clean(stripped.split(":", 1)[1])
        if in_registry and indent == 2 and stripped.startswith("host:") and not registry_external_ip:
            registry_external_ip = clean(stripped.split(":", 1)[1])
        if in_registry and indent == 2 and stripped.startswith("port:") and not registry_external_port:
            registry_external_port = clean(stripped.split(":", 1)[1])
        if in_cluster:
            if indent == 2 and stripped.startswith("controlPlane:"):
                in_control_plane = True
                in_hostnames = False
                continue
            if indent == 2 and stripped.startswith("clusterDomain:"):
                cluster_domain = clean(stripped.split(":", 1)[1])
            if indent == 2 and stripped.startswith("hostnames:"):
                in_hostnames = True
                in_control_plane = False
                continue
            if in_control_plane:
                if indent == 4 and stripped.startswith("host:"):
                    control_plane_host = clean(stripped.split(":", 1)[1])
                elif indent <= 2:
                    in_control_plane = False
            if in_hostnames:
                if indent == 4 and ":" in stripped:
                    key, value = stripped.split(":", 1)
                    hostnames[key.strip()] = clean(value)
                elif indent <= 2:
                    in_hostnames = False
        if in_storage:
            if indent == 2 and stripped.startswith("nfs:"):
                in_nfs = True
                in_nfs_main = False
                continue
            if in_nfs:
                if indent == 4 and stripped.startswith("main:"):
                    in_nfs_main = True
                    continue
                if in_nfs_main:
                    if indent == 6 and stripped.startswith("server:"):
                        nfs_server = clean(stripped.split(":", 1)[1])
                    elif indent == 6 and stripped.startswith("path:"):
                        nfs_path = clean(stripped.split(":", 1)[1])
                    elif indent <= 4:
                        in_nfs_main = False
                if indent <= 2:
                    in_nfs = False

def emit(key, value):
    print(f"{key}={shlex.quote(clean(value))}")

emit("K3S_CLUSTER_DOMAIN", cluster_domain)
emit("REGISTRY_URL", registry_url)
emit("REGISTRY_EXTERNAL_IP", registry_external_ip)
emit("REGISTRY_EXTERNAL_PORT", registry_external_port)
emit("CONTROL_PLANE_HOST", control_plane_host)
emit("HOSTNAME_OPENWEBUI", hostnames.get("openwebui", ""))
emit("HOSTNAME_N8N", hostnames.get("n8n", ""))
emit("HOSTNAME_COMFYUI", hostnames.get("comfyui", ""))
emit("HOSTNAME_GRAFANA", hostnames.get("grafana", ""))
emit("HOSTNAME_PROMETHEUS", hostnames.get("prometheus", ""))
emit("HOSTNAME_REGISTRY", hostnames.get("registry", ""))
emit("HOSTNAME_API", hostnames.get("api", ""))
emit("HOSTNAME_LLAMA_BOX", hostnames.get("llama-box", ""))
emit("NFS_MAIN_SERVER", nfs_server)
emit("NFS_MAIN_PATH", nfs_path)
PY
}

config_global_nodes() {
    local config_path="${1:-$(config_global_default_path)}"

    if ! command -v python3 >/dev/null 2>&1; then
        return 1
    fi

    python3 - "$config_path" <<'PY'
import sys

path = sys.argv[1]
text = ""
try:
    with open(path, "r", encoding="utf-8") as fh:
        text = fh.read()
except Exception:
    sys.exit(0)

def clean(value):
    if value is None:
        return ""
    return str(value).strip().strip('"').strip("'")

data = None
try:
    import yaml  # type: ignore
except Exception:
    yaml = None

nodes = []

if yaml is not None:
    try:
        parsed = yaml.safe_load(text) or {}
        cluster = parsed.get("cluster", {}) if isinstance(parsed, dict) else {}
        nodes = cluster.get("nodes", []) if isinstance(cluster, dict) else []
    except Exception:
        nodes = []

if not nodes:
    in_cluster = False
    in_nodes = False
    current = None
    for line in text.splitlines():
        stripped = line.strip()
        if not stripped or stripped.startswith("#"):
            continue
        indent = len(line) - len(line.lstrip(" "))
        if indent == 0:
            in_cluster = stripped.startswith("cluster:")
            in_nodes = False
            continue
        if in_cluster:
            if indent == 2 and stripped.startswith("nodes:"):
                in_nodes = True
                continue
            if in_nodes:
                if indent == 4 and stripped.startswith("-"):
                    if current:
                        nodes.append(current)
                    current = {}
                    rest = stripped[1:].strip()
                    if rest and ":" in rest:
                        key, value = rest.split(":", 1)
                        current[key.strip()] = clean(value)
                    continue
                if indent == 6 and ":" in stripped and current is not None:
                    key, value = stripped.split(":", 1)
                    current[key.strip()] = clean(value)
                    continue
                if indent <= 2 and current:
                    nodes.append(current)
                    current = None
                    in_nodes = False
    if current:
        nodes.append(current)

for node in nodes:
    name = clean(node.get("name", ""))
    ip = clean(node.get("ip", ""))
    arch = clean(node.get("arch", ""))
    role = clean(node.get("role", ""))
    gpu = clean(node.get("gpu", ""))
    print(f"{name}|{ip}|{arch}|{role}|{gpu}")
PY
}

config_global_nodes_full() {
    local config_path="${1:-$(config_global_default_path)}"

    if ! command -v python3 >/dev/null 2>&1; then
        return 1
    fi

    python3 - "$config_path" <<'PY'
import sys

path = sys.argv[1]
text = ""
try:
    with open(path, "r", encoding="utf-8") as fh:
        text = fh.read()
except Exception:
    sys.exit(0)

def clean(value):
    if value is None:
        return ""
    return str(value).strip().strip('"').strip("'")

data = None
try:
    import yaml  # type: ignore
except Exception:
    yaml = None

nodes = []

if yaml is not None:
    try:
        parsed = yaml.safe_load(text) or {}
        cluster = parsed.get("cluster", {}) if isinstance(parsed, dict) else {}
        nodes = cluster.get("nodes", []) if isinstance(cluster, dict) else []
    except Exception:
        nodes = []

if not nodes:
    in_cluster = False
    in_nodes = False
    current = None
    for line in text.splitlines():
        stripped = line.strip()
        if not stripped or stripped.startswith("#"):
            continue
        indent = len(line) - len(line.lstrip(" "))
        if indent == 0:
            in_cluster = stripped.startswith("cluster:")
            in_nodes = False
            continue
        if in_cluster:
            if indent == 2 and stripped.startswith("nodes:"):
                in_nodes = True
                continue
            if in_nodes:
                if indent == 4 and stripped.startswith("-"):
                    if current:
                        nodes.append(current)
                    current = {}
                    rest = stripped[1:].strip()
                    if rest and ":" in rest:
                        key, value = rest.split(":", 1)
                        current[key.strip()] = clean(value)
                    continue
                if indent == 6 and ":" in stripped and current is not None:
                    key, value = stripped.split(":", 1)
                    current[key.strip()] = clean(value)
                    continue
                if indent <= 2 and current:
                    nodes.append(current)
                    current = None
                    in_nodes = False
    if current:
        nodes.append(current)

for node in nodes:
    name = clean(node.get("name", ""))
    ip = clean(node.get("ip", ""))
    arch = clean(node.get("arch", ""))
    role = clean(node.get("role", ""))
    gpu_type = clean(node.get("gpu_type", ""))
    ssd_type = clean(node.get("ssd_type", ""))
    user = clean(node.get("user", ""))
    print(f"{name}|{ip}|{arch}|{role}|{gpu_type}|{ssd_type}|{user}")
PY
}
