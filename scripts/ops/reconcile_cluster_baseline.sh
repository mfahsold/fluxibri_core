#!/usr/bin/env bash
# Reconcile the Fluxibri K3s baseline in a repeatable, idempotent way.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

MODE="apply"
CONFIG_PATH=""

log() {
    echo "[baseline] $*"
}

warn() {
    echo "[baseline] warning: $*" >&2
}

die() {
    echo "[baseline] error: $*" >&2
    exit 1
}

require_bin() {
    command -v "$1" >/dev/null 2>&1 || die "missing required binary: $1"
}

usage() {
    cat <<'EOF'
Usage: reconcile_cluster_baseline.sh [--apply|--check] [--config PATH]

Modes:
  --apply   Reconcile the live cluster baseline (default)
  --check   Verify baseline drift without mutating the cluster

Options:
  --config PATH   Override deploy/k3s/config-global.yaml
  --help          Show this help text
EOF
}

while [[ $# -gt 0 ]]; do
    case "$1" in
        --apply)
            MODE="apply"
            shift
            ;;
        --check)
            MODE="check"
            shift
            ;;
        --config)
            CONFIG_PATH="$2"
            shift 2
            ;;
        -h|--help)
            usage
            exit 0
            ;;
        *)
            die "unknown option: $1"
            ;;
    esac
done

require_bin bash
require_bin kubectl
require_bin make
require_bin jq
require_bin rg
require_bin curl

[[ -n "$CONFIG_PATH" ]] || CONFIG_PATH="$REPO_ROOT/deploy/k3s/config-global.yaml"
[[ -f "$CONFIG_PATH" ]] || die "config file not found: $CONFIG_PATH"

kubectl cluster-info >/dev/null 2>&1 || die "cannot reach Kubernetes cluster"

run_labels() {
    if [[ "$MODE" == "apply" ]]; then
        bash "$REPO_ROOT/scripts/ops/apply_node_labels_from_config.sh" --config "$CONFIG_PATH"
    else
        bash "$REPO_ROOT/scripts/ops/apply_node_labels_from_config.sh" --config "$CONFIG_PATH" --check
    fi
}

run_config_validation() {
    log "Running enhanced configuration validation..."
    if [[ "$MODE" == "apply" ]]; then
        bash "$REPO_ROOT/scripts/ops/enhanced/validate_config_schema.sh" "$CONFIG_PATH" "strict"
    else
        bash "$REPO_ROOT/scripts/ops/enhanced/validate_config_schema.sh" "$CONFIG_PATH" "warn"
    fi
}

run_registry_check() {
    local control_plane_ip
    control_plane_ip="$(kubectl get nodes -l node-role.kubernetes.io/control-plane -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}' 2>/dev/null || true)"
    if [[ -z "$control_plane_ip" ]]; then
        warn "skipping registry NodePort probe because control-plane IP could not be detected"
        return 0
    fi

    bash "$REPO_ROOT/scripts/ops/check-registry-nodeport.sh" "${control_plane_ip}:30500"
}

run_registry_distribution() {
    if [[ "$MODE" == "apply" ]]; then
        bash "$REPO_ROOT/scripts/ops/push-registry-config.sh"
    else
        bash "$REPO_ROOT/scripts/ops/push-registry-config.sh" --check
    fi
}

apply_targeted_manifests() {
    local manifest
    local manifests=(
        "$REPO_ROOT/deploy/k3s/core/mcp-servers/mcp-fetch-deployment.yaml"
        "$REPO_ROOT/deploy/k3s/core/mcp-servers/mcp-router.yaml"
        "$REPO_ROOT/deploy/k3s/core/mcp-servers/mcp-searxng.yaml"
        "$REPO_ROOT/deploy/k3s/core/cognee/cognee-mcp-user-proxy.yaml"
        "$REPO_ROOT/deploy/k3s/core/cognee/resources/docling-deployment.yaml"
        "$REPO_ROOT/deploy/k3s/core/cognee/resources/ingest-status-api.yaml"
        "$REPO_ROOT/deploy/k3s/core/cognee/resources/ingest-watcher.yaml"
    )

    for manifest in "${manifests[@]}"; do
        kubectl apply -f "$manifest" >/dev/null
        log "applied $(realpath --relative-to="$REPO_ROOT" "$manifest")"
    done

    kubectl -n default rollout status deployment/mcp-fetch --timeout=180s >/dev/null
    kubectl -n default rollout status deployment/mcp-router --timeout=180s >/dev/null
    kubectl -n default rollout status deployment/mcp-searxng --timeout=180s >/dev/null
    kubectl -n default rollout status deployment/cognee-mcp-user-proxy --timeout=180s >/dev/null
    kubectl -n default rollout status deployment/docling --timeout=180s >/dev/null
    kubectl -n default rollout status deployment/ingest-status-api --timeout=180s >/dev/null
    kubectl -n default rollout status deployment/ingest-watcher --timeout=180s >/dev/null
}

check_deployment_nodes() {
    local namespace=$1
    local selector=$2
    local description=$3
    local workstation_nodes
    workstation_nodes="$(kubectl get nodes -l fluxibri.ai/workstation=true -o json | jq -r '.items[].metadata.name')"

    [[ -n "$workstation_nodes" ]] || return 0

    local pods_json
    pods_json="$(kubectl -n "$namespace" get pods -l "$selector" -o json)"
    local offenders=""
    while IFS= read -r node; do
        [[ -z "$node" ]] && continue
        local matched
        matched="$(echo "$pods_json" | jq -r --arg node "$node" '.items[] | select(.spec.nodeName == $node and .status.phase == "Running") | .metadata.name')"
        if [[ -n "$matched" ]]; then
            offenders+="$node: $(echo "$matched" | tr '\n' ' ')\n"
        fi
    done <<< "$workstation_nodes"

    if [[ -n "$offenders" ]]; then
        die "$description still runs on workstation node(s): $(printf '%b' "$offenders" | tr '\n' '; ')"
    fi

    log "$description is off workstation nodes"
}

run_workstation_exclusion_checks() {
    check_deployment_nodes "default" "app=mcp-fetch" "mcp-fetch"
    check_deployment_nodes "default" "app=mcp-router" "mcp-router"
    check_deployment_nodes "default" "app=mcp-searxng" "mcp-searxng"
    check_deployment_nodes "default" "app=cognee-mcp-user-proxy" "cognee-mcp-user-proxy"
    check_deployment_nodes "keda" "app=keda-operator" "keda-operator"
    check_deployment_nodes "keda" "app=keda-operator-metrics-apiserver" "keda-operator-metrics-apiserver"
    check_deployment_nodes "keda" "app=keda-admission-webhooks" "keda-admission-webhooks"
}

run_nonrunning_pod_check() {
    local output
    output="$(kubectl get pods -A --field-selector=status.phase!=Running,status.phase!=Succeeded --no-headers 2>/dev/null || true)"
    if [[ -n "$output" ]]; then
        echo "$output" >&2
        die "non-running pods detected"
    fi
    log "all pods are Running or Succeeded"
}

run_keda() {
    if [[ "$MODE" == "apply" ]]; then
        make -C "$REPO_ROOT/deploy/k3s" install-keda >/dev/null
    else
        kubectl -n keda get deploy keda-operator >/dev/null 2>&1 || die "keda-operator deployment missing"
        kubectl -n keda get deploy keda-operator-metrics-apiserver >/dev/null 2>&1 || die "keda metrics apiserver deployment missing"
        kubectl -n keda get deploy keda-admission-webhooks >/dev/null 2>&1 || die "keda admission webhooks deployment missing"
    fi
}

run_preflight() {
    bash "$REPO_ROOT/deploy/k3s/pre-flight-check.sh" >/dev/null
    log "preflight checks passed"
}

main() {
    log "mode: $MODE"
    run_preflight
    run_config_validation
    run_labels
    run_registry_check
    run_registry_distribution
    run_keda

    if [[ "$MODE" == "apply" ]]; then
        apply_targeted_manifests
    fi

    run_workstation_exclusion_checks
    run_nonrunning_pod_check
    log "cluster baseline is aligned"
}

main
