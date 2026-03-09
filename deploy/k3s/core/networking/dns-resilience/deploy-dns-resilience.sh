#!/bin/bash
# deploy-dns-resilience.sh
# Deploys resilient DNS configuration to all K3s nodes
#
# This script:
# 1. Deploys fallback resolv.conf to all nodes
# 2. Optionally deploys NodeLocal DNSCache
# 3. Configures systemd-resolved isolation

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../../../.." && pwd)"
CONFIG_GLOBAL="${CONFIG_GLOBAL:-${REPO_ROOT}/deploy/k3s/config-global.yaml}"
SSH_USER="${SSH_USER:-}"
SSH_OPTS=(
    -o BatchMode=yes
    -o StrictHostKeyChecking=accept-new
    -o ConnectTimeout=10
)
NODE_SSH_LIB="${REPO_ROOT}/scripts/ops/lib/node_ssh.sh"

if [[ -f "$NODE_SSH_LIB" ]]; then
    # shellcheck source=/dev/null
    source "$NODE_SSH_LIB"
fi

readarray -t ALL_NODES < <(node_ssh_all_names "$CONFIG_GLOBAL")
readarray -t CONTROL_PLANES < <(node_ssh_control_planes "$CONFIG_GLOBAL")
CONTROL_PLANE="${CONTROL_PLANES[0]:-}"
WORKER_NODES=()
for node in "${ALL_NODES[@]}"; do
    [[ "$node" == "$CONTROL_PLANE" ]] && continue
    WORKER_NODES+=("$node")
done

log() {
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] $*"
}

ssh_target_for_node() {
    node_ssh_target "$1" "$CONFIG_GLOBAL"
}

deploy_resolv_conf() {
    local node=$1
    local node_ip
    log "Deploying resolv.conf.fallback to $node..."
    node_ip="$(node_ssh_ip "$node" "$CONFIG_GLOBAL")"

    if ! ping -c 1 -W 2 "$node_ip" &>/dev/null; then
        log "WARNING: $node is unreachable, skipping"
        return 1
    fi

    scp "${SSH_OPTS[@]}" "${SCRIPT_DIR}/resolv.conf.fallback" "$(ssh_target_for_node "$node"):/tmp/" || return 1
    ssh "${SSH_OPTS[@]}" "$(ssh_target_for_node "$node")" "sudo mkdir -p /etc/rancher/k3s && sudo cp /tmp/resolv.conf.fallback /etc/rancher/k3s/resolv.conf" || return 1

    log "SUCCESS: resolv.conf deployed to $node"
}

restart_k3s_service() {
    local node=$1
    local service=$2

    log "Restarting $service on $node..."
    ssh "${SSH_OPTS[@]}" "$(ssh_target_for_node "$node")" "sudo systemctl restart $service" || {
        log "WARNING: Failed to restart $service on $node"
        return 1
    }
    log "SUCCESS: $service restarted on $node"
}

deploy_nodelocaldns() {
    log "Deploying NodeLocal DNSCache to cluster..."

    # First, update the ConfigMap with actual cluster DNS IP
    local cluster_dns
    cluster_dns=$(ssh "${SSH_OPTS[@]}" "$(ssh_target_for_node "$CONTROL_PLANE")" \
        "sudo k3s kubectl get svc -n kube-system kube-dns -o jsonpath='{.spec.clusterIP}'")

    log "Cluster DNS IP: $cluster_dns"

    # Apply the manifest with substitution
    sed "s/__PILLAR__CLUSTER__DNS__/${cluster_dns}/g" "${SCRIPT_DIR}/nodelocaldns.yaml" | \
        ssh "${SSH_OPTS[@]}" "$(ssh_target_for_node "$CONTROL_PLANE")" "sudo k3s kubectl apply -f -"

    log "SUCCESS: NodeLocal DNSCache deployed"
}

verify_dns() {
    local node=$1
    log "Verifying DNS on $node..."

    local ok=0

    # Check host fallback resolv.conf
    if ssh "${SSH_OPTS[@]}" "$(ssh_target_for_node "$node")" "grep -q 'nameserver 8.8.8.8' /etc/rancher/k3s/resolv.conf"; then
        log "OK: Host fallback resolv.conf present on $node"
    else
        log "WARN: Host fallback resolv.conf missing on $node"
        ok=1
    fi

    # Check NodeLocal iptables redirect
    if ssh "${SSH_OPTS[@]}" "$(ssh_target_for_node "$node")" "sudo iptables -t nat -L -n | grep -q 169.254.20.10.*dpt:53"; then
        log "OK: NodeLocal iptables redirect active on $node"
    else
        log "WARN: NodeLocal iptables redirect missing on $node"
        ok=1
    fi

    # Check external reachability
    if ssh "${SSH_OPTS[@]}" "$(ssh_target_for_node "$node")" "ping -c 1 -W 2 google.com" &>/dev/null; then
        log "OK: External DNS working on $node"
    else
        log "WARN: External DNS failed on $node"
        ok=1
    fi

    return $ok
}

verify_cluster_objects() {
    log "Checking NodeLocal DNS DaemonSet status..."
    ssh "${SSH_OPTS[@]}" "$(ssh_target_for_node "$CONTROL_PLANE")" \
        "sudo k3s kubectl get ds node-local-dns -n kube-system -o jsonpath='{.status.numberReady}/{.status.desiredNumberScheduled}'" \
        && echo || log "WARN: Could not read NodeLocal DNS status"
}

main() {
    local cmd="${1:-all}"

    if [[ -z "$CONTROL_PLANE" ]]; then
        echo "No control-plane node configured in $CONFIG_GLOBAL"
        exit 1
    fi

    case "$cmd" in
        resolv)
            log "Deploying resolv.conf to all nodes..."
            for node in "${ALL_NODES[@]}"; do
                deploy_resolv_conf "$node" || true
            done
            ;;
        restart)
            log "Restarting K3s services..."
            restart_k3s_service "$CONTROL_PLANE" "k3s"
            for node in "${WORKER_NODES[@]}"; do
                restart_k3s_service "$node" "k3s-agent" || true
            done
            ;;
        nodelocaldns)
            deploy_nodelocaldns
            ;;
        verify)
            log "Verifying DNS on all nodes..."
            verify_cluster_objects || true
            for node in "${ALL_NODES[@]}"; do
                verify_dns "$node" || true
            done
            ;;
        all)
            log "=== Full DNS Resilience Deployment ==="

            log "Step 1: Deploy resolv.conf fallback..."
            for node in "${ALL_NODES[@]}"; do
                deploy_resolv_conf "$node" || true
            done

            log "Step 2: Verify DNS..."
            for node in "${ALL_NODES[@]}"; do
                verify_dns "$node" || true
            done

            log "Step 3: Deploy NodeLocal DNSCache (optional)..."
            read -p "Deploy NodeLocal DNSCache? [y/N] " -n 1 -r
            echo
            if [[ $REPLY =~ ^[Yy]$ ]]; then
                deploy_nodelocaldns
            fi

            log "=== Deployment Complete ==="
            ;;
        *)
            echo "Usage: $0 {all|resolv|restart|nodelocaldns|verify}"
            exit 1
            ;;
    esac
}

main "$@"
