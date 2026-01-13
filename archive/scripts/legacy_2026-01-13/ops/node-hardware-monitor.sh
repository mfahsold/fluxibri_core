#!/usr/bin/env bash
# STATUS: PROD
# Hardware-level monitoring for K3s nodes via SSH
# Provides real-time visibility into node-level operations

set -euo pipefail

SCRIPT_NAME="$(basename "$0")"
NODES="${NODES:-codeai-worker-amd64 codeai-esprimo-q958 codeai-thinkpad-t14s-gen-6 codeaijetson-desktop pi-worker-1 codeai-fluxibriserver}"
CONTROL_PLANE="${CONTROL_PLANE:-192.168.1.12}"

log() { printf '[%s] %s\n' "$(date +%Y-%m-%dT%H:%M:%S%z)" "$*" >&2; }

usage() {
  cat <<EOF
Usage: $SCRIPT_NAME [command] [options]

Hardware-level monitoring for K3s cluster nodes.

Commands:
  pod-logs <pod-name> [namespace]   Show kubelet/containerd logs for specific pod
  image-pull <node> <image>         Monitor image pull progress on node
  disk-usage [node]                 Check disk usage on node(s)
  network-test [node]               Test network connectivity from node(s)
  gpu-status [node]                 Check GPU availability on node(s)
  system-load [node]                Show CPU/memory/disk load
  full-health [node]                Run all health checks

Options:
  --node, -n <name>    Target specific node (default: all workers)
  --tail <lines>       Number of log lines to show (default: 50)
  --follow, -f         Follow logs in real-time

Examples:
  $SCRIPT_NAME pod-logs exo-vllm-0 exo-system
  $SCRIPT_NAME image-pull codeai-thinkpad-t14s-gen-6 vllm/vllm-openai:v0.6.3.post1
  $SCRIPT_NAME disk-usage
  $SCRIPT_NAME system-load --node codeai-fluxibriserver

EOF
  exit 0
}

get_node_ip() {
  local node=$1
  case "$node" in
    codeai-worker-amd64) echo "192.168.1.16" ;;
    codeai-esprimo-q958) echo "192.168.1.17" ;;
    codeai-thinkpad-t14s-gen-6) echo "192.168.1.237" ;;
    codeaijetson-desktop) echo "192.168.1.15" ;;
    pi-worker-1) echo "192.168.1.157" ;;
    codeai-fluxibriserver) echo "192.168.1.16" ;;
    raspillm8850|control-plane) echo "192.168.1.12" ;;
    *) echo "$node" ;;  # Assume IP if not recognized
  esac
}

get_ssh_user() {
  local node=$1
  [[ "$node" == "codeaijetson-desktop" ]] && echo "codeaijetson" || echo "codeai"
}

ssh_exec() {
  local node=$1
  shift
  local ip=$(get_node_ip "$node")
  local user=$(get_ssh_user "$node")
  ssh -o StrictHostKeyChecking=no -o ConnectTimeout=5 "${user}@${ip}" "$@" 2>/dev/null
}

cmd_pod_logs() {
  local pod_name=${1:-}
  local namespace=${2:-default}
  
  [[ -z "$pod_name" ]] && { log "ERROR: pod name required"; exit 1; }
  
  log "Finding node for pod $pod_name in namespace $namespace..."
  local node=$(kubectl get pod "$pod_name" -n "$namespace" -o jsonpath='{.spec.nodeName}' 2>/dev/null)
  
  if [[ -z "$node" ]]; then
    log "ERROR: Pod not found or not scheduled"
    exit 1
  fi
  
  log "Pod running on node: $node"
  log "Fetching kubelet/containerd logs..."
  
  ssh_exec "$node" "sudo journalctl -u k3s-agent -n ${TAIL_LINES:-50} --no-pager | grep -E '${pod_name}|pull|error|warn' | tail -20"
}

cmd_image_pull() {
  local node=${1:-}
  local image=${2:-}
  
  [[ -z "$node" || -z "$image" ]] && { log "ERROR: node and image required"; exit 1; }
  
  log "Monitoring image pull on $node for: $image"
  
  if [[ "${FOLLOW:-false}" == "true" ]]; then
    ssh_exec "$node" "sudo journalctl -u k3s-agent -f --no-pager | grep --line-buffered -i 'pull'"
  else
    ssh_exec "$node" "sudo journalctl -u k3s-agent -n ${TAIL_LINES:-50} --no-pager | grep -i 'pull\|${image}' | tail -20"
  fi
}

cmd_disk_usage() {
  local target_node=${1:-all}
  
  if [[ "$target_node" == "all" ]]; then
    for node in $NODES; do
      log "=== Disk usage on $node ==="
      ssh_exec "$node" "df -h / /var/lib/rancher 2>/dev/null | tail -n +2" || log "  (node unreachable)"
    done
  else
    ssh_exec "$target_node" "df -h /"
  fi
}

cmd_network_test() {
  local target_node=${1:-all}
  
  if [[ "$target_node" == "all" ]]; then
    for node in $NODES; do
      log "Testing network from $node..."
      ssh_exec "$node" "ping -c 2 $CONTROL_PLANE >/dev/null 2>&1 && echo '  ✓ Control-plane reachable' || echo '  ✗ Control-plane unreachable'"
    done
  else
    ssh_exec "$target_node" "ping -c 3 $CONTROL_PLANE"
  fi
}

cmd_gpu_status() {
  local target_node=${1:-all}
  
  check_gpu() {
    local node=$1
    log "=== GPU status on $node ==="
    
    # Try nvidia-smi first
    if ssh_exec "$node" "command -v nvidia-smi >/dev/null 2>&1"; then
      ssh_exec "$node" "nvidia-smi --query-gpu=index,name,memory.used,memory.total,utilization.gpu --format=csv,noheader 2>/dev/null" || log "  nvidia-smi failed"
    # Try rocm-smi for AMD
    elif ssh_exec "$node" "command -v rocm-smi >/dev/null 2>&1"; then
      ssh_exec "$node" "rocm-smi --showuse --showmeminfo vram 2>/dev/null | head -20" || log "  rocm-smi failed"
    # Try Qualcomm tools
    elif ssh_exec "$node" "command -v qaic-util >/dev/null 2>&1"; then
      ssh_exec "$node" "qaic-util -q 2>/dev/null | head -10" || log "  qaic-util failed"
    else
      log "  No GPU tools found"
    fi
  }
  
  if [[ "$target_node" == "all" ]]; then
    for node in codeai-fluxibriserver codeaijetson-desktop codeai-thinkpad-t14s-gen-6; do
      check_gpu "$node"
    done
  else
    check_gpu "$target_node"
  fi
}

cmd_system_load() {
  local target_node=${1:-all}
  
  show_load() {
    local node=$1
    log "=== System load on $node ==="
    ssh_exec "$node" "uptime; free -h | head -2; df -h / | tail -1" 2>/dev/null || log "  (node unreachable)"
  }
  
  if [[ "$target_node" == "all" ]]; then
    for node in $NODES; do
      show_load "$node"
    done
  else
    show_load "$target_node"
  fi
}

cmd_full_health() {
  local target_node=${1:-all}
  
  log "Running full health check on ${target_node}..."
  cmd_system_load "$target_node"
  cmd_disk_usage "$target_node"
  cmd_gpu_status "$target_node"
  cmd_network_test "$target_node"
}

# Parse arguments
TAIL_LINES=50
FOLLOW=false
TARGET_NODE="all"

while [[ $# -gt 0 ]]; do
  case $1 in
    -h|--help) usage ;;
    --tail) TAIL_LINES=$2; shift 2 ;;
    -f|--follow) FOLLOW=true; shift ;;
    -n|--node) TARGET_NODE=$2; shift 2 ;;
    pod-logs|image-pull|disk-usage|network-test|gpu-status|system-load|full-health)
      COMMAND=$1; shift; break ;;
    *) log "Unknown option: $1"; usage ;;
  esac
done

# Execute command
case "${COMMAND:-}" in
  pod-logs) cmd_pod_logs "$@" ;;
  image-pull) cmd_image_pull "$@" ;;
  disk-usage) cmd_disk_usage "${TARGET_NODE}" ;;
  network-test) cmd_network_test "${TARGET_NODE}" ;;
  gpu-status) cmd_gpu_status "${TARGET_NODE}" ;;
  system-load) cmd_system_load "${TARGET_NODE}" ;;
  full-health) cmd_full_health "${TARGET_NODE}" ;;
  "") log "ERROR: No command specified"; usage ;;
  *) log "ERROR: Unknown command: $COMMAND"; usage ;;
esac
