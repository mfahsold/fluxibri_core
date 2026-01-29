#!/bin/bash
# scripts/ops/cluster-harmonize.sh
# Harmonizes CLI configurations (claude-cluster, kubectl) across all nodes.

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CORE_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"
CLAUDE_SCRIPT="$CORE_DIR/scripts/ops/claude-cluster.sh"
CLUSTER_STATE="$CORE_DIR/deploy/k3s/CLUSTER_STATE.md"

if [ ! -f "$CLUSTER_STATE" ]; then
    echo "❌ CLUSTER_STATE.md not found!"
    exit 1
fi

# Define nodes from CLUSTER_STATE.md
# Format: role | hostname | ip | user | arch | notes
NODES=(
    "Control Plane|raspillm8850|192.168.1.12|codeai"
    "GPU Worker|codeaijetson-desktop|192.168.1.15|codeaijetson"
    "GPU Worker|codeai-worker-amd64|192.168.1.37|codeai"
    "Inference Worker|codeai-fluxibriserver|192.168.1.16|codeai"
    "Inference Worker|pi-worker-1|192.168.1.219|codeai"
    "Inference Worker|codeai|192.168.1.240|codeai"
    "Inference Worker|codeai-esprimo-q958|192.168.1.157|codeai"
    "Hybrid Workstation|codeai-thinkpad-t14s-gen-6|192.168.1.237|codeai"
)

# Extract Control Plane IP from the nodes list (first entry)
# shellcheck disable=SC2001
CONTROL_PLANE_IP=$(echo "${NODES[0]}" | cut -d'|' -f3)
CONTROL_PLANE_USER="codeai"

echo "🚀 Starting Cluster Harmonization..."

# 1. Fetch fresh kubeconfig for remote usage
echo "📦 Fetching master kubeconfig..."
KUBECONFIG_CONTENT=$(ssh -o ConnectTimeout=5 "${CONTROL_PLANE_USER}@${CONTROL_PLANE_IP}" "sudo cat /etc/rancher/k3s/k3s.yaml" | \
    sed "s/127.0.0.1/${CONTROL_PLANE_IP}/g" | \
    sed 's|certificate-authority-data:|insecure-skip-tls-verify: true\n    #certificate-authority-data:|')

for NODE_DATA in "${NODES[@]}"; do
    IFS="|" read -r ROLE HOST IP USER <<< "$NODE_DATA"
    echo "--- Node: $HOST ($IP) ---"

    # Check connectivity
    if ! nc -z -w 2 "$IP" 22 > /dev/null 2>&1; then
        echo "⚠️  $HOST ($IP) is unreachable. Skipping."
        continue
    fi

    # a) Install claude-cluster script
    echo "  -> Syncing claude-cluster.sh..."
    ssh "${USER}@${IP}" "mkdir -p ~/bin"
    scp "$CLAUDE_SCRIPT" "${USER}@${IP}:~/bin/claude-cluster"
    ssh "${USER}@${IP}" "chmod +x ~/bin/claude-cluster"

    # b) Configure /etc/hosts for resolution of claude.fluxibri.lan
    # Use Worker Node IP (192.168.1.37) for Ingress as Control Plane (192.168.1.12) does not expose Port 80
    INGRESS_IP="192.168.1.37"
    echo "  -> Configuring /etc/hosts..."
    ssh "${USER}@${IP}" "sudo sed -i '/claude.fluxibri.lan/d' /etc/hosts && echo '$INGRESS_IP claude.fluxibri.lan' | sudo tee -a /etc/hosts > /dev/null"

    # c) Configure .bashrc (alias + path)
    echo "  -> Configuring .bashrc..."
    ssh "${USER}@${IP}" "grep -q 'claude-cluster' ~/.bashrc || echo 'alias claude-cluster=\"~/bin/claude-cluster\"' >> ~/.bashrc"
    ssh "${USER}@${IP}" "grep -q '~/bin' ~/.bashrc || echo 'export PATH=\"\$PATH:\$HOME/bin\"' >> ~/.bashrc"

    # c) Configure .claude.json (bypass onboarding & set cluster API)
    echo "  -> Configuring .claude.json..."
    ssh "${USER}@${IP}" "echo '{\"hasCompletedOnboarding\": true, \"api\": \"console\", \"hasAcceptedTOS\": true, \"apiBaseUrl\": \"http://claude.fluxibri.lan\", \"model\": \"claude-3-5-sonnet-20241022\"}' > ~/.claude.json"

    # d) Install Kubeconfig
    echo "  -> Installing remote kubeconfig..."
    ssh "${USER}@${IP}" "mkdir -p ~/.kube && echo '$KUBECONFIG_CONTENT' > ~/.kube/config && chmod 600 ~/.kube/config"

    echo "  ✅ Done."
done

echo "🎉 Cluster harmonization complete!"
