#!/bin/bash
# Auto-detect and label all K3s nodes with hardware capabilities
# Part of PRD Appendix Technical Specifications - Node Capability Manifest

set -euo pipefail

echo "=== Hardware Capability Detection & Labeling ==="
echo ""

NODES=$(kubectl get nodes -o jsonpath='{.items[*].metadata.name}')

for NODE in $NODES; do
    echo "[$NODE] Detecting hardware..."
    
    # Get node IP
    NODE_IP=$(kubectl get node "$NODE" -o jsonpath='{.status.addresses[?(@.type=="InternalIP")].address}')
    
    # Skip if no IP
    if [[ -z "$NODE_IP" ]]; then
        echo "  ⚠ No IP found, skipping"
        continue
    fi
    
    # Detect via SSH (try passwordless)
    if ssh -o ConnectTimeout=3 -o BatchMode=yes "codeai@$NODE_IP" exit 2>/dev/null; then
        echo "  ✓ SSH accessible"
        
        # CPU Info
        CPU_MODEL=$(ssh "codeai@$NODE_IP" "lscpu | grep 'Model name' | cut -d: -f2 | xargs | sed 's/ /-/g' | tr '[:upper:]' '[:lower:]' | cut -d- -f1-3")
        CPU_CORES=$(ssh "codeai@$NODE_IP" "nproc")
        CPU_ARCH=$(ssh "codeai@$NODE_IP" "uname -m")
        
        # Memory
        MEM_GB=$(ssh "codeai@$NODE_IP" "free -g | awk '/^Mem:/{print \$2}'")
        
        # GPU Detection
        GPU_INFO=$(ssh "codeai@$NODE_IP" "lspci 2>/dev/null | grep -i 'vga\|3d\|display' | head -1 || echo 'none'")
        
        # Network
        NET_SPEED=$(ssh "codeai@$NODE_IP" "ethtool \$(ip route | grep default | awk '{print \$5}' | head -1) 2>/dev/null | grep Speed | awk '{print \$2}' || echo 'unknown'")
        
        # Apply labels
        kubectl label node "$NODE" \
            "hardware.fluxibri.io/cpu=$CPU_MODEL" \
            "hardware.fluxibri.io/cores=$CPU_CORES" \
            "hardware.fluxibri.io/arch=$CPU_ARCH" \
            "hardware.fluxibri.io/memory=${MEM_GB}GB" \
            --overwrite 2>/dev/null || echo "  ⚠ Label failed"
        
        # GPU label (only if detected)
        if [[ "$GPU_INFO" != "none" ]] && [[ -n "$GPU_INFO" ]]; then
            GPU_VENDOR=$(echo "$GPU_INFO" | grep -oiE 'nvidia|amd|intel' | head -1 | tr '[:upper:]' '[:lower:]' || echo 'unknown')
            kubectl label node "$NODE" "hardware.fluxibri.io/gpu=$GPU_VENDOR" --overwrite 2>/dev/null
            echo "  GPU: $GPU_VENDOR"
        fi
        
        # Network tier classification
        if [[ "$NET_SPEED" =~ "1000" ]] || [[ "$NET_SPEED" =~ "Gb" ]]; then
            kubectl label node "$NODE" "network.fluxibri.io/tier=fast" --overwrite 2>/dev/null
        elif [[ "$NET_SPEED" =~ "100" ]]; then
            kubectl label node "$NODE" "network.fluxibri.io/tier=standard" --overwrite 2>/dev/null
        fi
        
        echo "  CPU: $CPU_MODEL ($CPU_CORES cores, $CPU_ARCH)"
        echo "  RAM: ${MEM_GB}GB"
        echo "  Net: $NET_SPEED"
        
    else
        echo "  ⚠ SSH not accessible, using existing labels only"
    fi
    
    echo ""
done

echo "=== Hardware Labeling Complete ==="
echo ""
echo "View labels: kubectl get nodes --show-labels"
echo "Filter by capability: kubectl get nodes -l hardware.fluxibri.io/gpu=nvidia"
