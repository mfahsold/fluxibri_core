#!/bin/bash
# =============================================================================
# Quick Multi-Node Setup Script
# =============================================================================
# Automates Raspberry Pi 5 + Laptop multi-node deployment
# 
# Usage:
#   On RPi5:  ./quick_multinode_setup.sh --role coordinator --ip 192.168.2.50
#   On Laptop: ./quick_multinode_setup.sh --role worker --ip 192.168.2.109 --coordinator-ip 192.168.2.50
#
# See: docs/how-to/deploy/Multinode_RPi5_Setup_Guide.md
# =============================================================================

set -euo pipefail

ROLE=""
LOCAL_IP=""
COORDINATOR_IP=""
REDIS_PASSWORD="fluxibri_multinode_2025"

usage() {
    cat <<EOF
Usage: $0 --role <coordinator|worker> --ip <local-ip> [--coordinator-ip <ip>]

Arguments:
  --role             Node role: 'coordinator' (RPi5) or 'worker' (laptop)
  --ip               Local IP address (e.g., 192.168.2.50)
  --coordinator-ip   Coordinator IP (required for worker nodes)
  --password         Redis password (default: fluxibri_multinode_2025)

Examples:
  # Setup Raspberry Pi 5 as coordinator
  $0 --role coordinator --ip 192.168.2.50

  # Setup laptop as worker
  $0 --role worker --ip 192.168.2.109 --coordinator-ip 192.168.2.50
EOF
    exit 1
}

while [[ $# -gt 0 ]]; do
    case $1 in
        --role)
            ROLE="$2"
            shift 2
            ;;
        --ip)
            LOCAL_IP="$2"
            shift 2
            ;;
        --coordinator-ip)
            COORDINATOR_IP="$2"
            shift 2
            ;;
        --password)
            REDIS_PASSWORD="$2"
            shift 2
            ;;
        *)
            usage
            ;;
    esac
done

if [[ -z "$ROLE" ]] || [[ -z "$LOCAL_IP" ]]; then
    usage
fi

if [[ "$ROLE" == "worker" ]] && [[ -z "$COORDINATOR_IP" ]]; then
    echo "ERROR: --coordinator-ip required for worker nodes"
    usage
fi

echo "=== Fluxibri Multi-Node Quick Setup ==="
echo "Role: $ROLE"
echo "Local IP: $LOCAL_IP"
[[ -n "$COORDINATOR_IP" ]] && echo "Coordinator IP: $COORDINATOR_IP"
echo ""

# =============================================================================
# Step 1: Verify Prerequisites
# =============================================================================
echo "Step 1: Checking prerequisites..."

if ! command -v docker &> /dev/null; then
    echo "ERROR: Docker not found. Install Docker first."
    exit 1
fi

if ! command -v git &> /dev/null; then
    echo "ERROR: Git not found. Install git first."
    exit 1
fi

echo "✅ Prerequisites OK"
echo ""

# =============================================================================
# Step 2: Test Network Connectivity
# =============================================================================
if [[ "$ROLE" == "worker" ]]; then
    echo "Step 2: Testing connectivity to coordinator..."
    if ! ping -c 3 "$COORDINATOR_IP" &> /dev/null; then
        echo "ERROR: Cannot reach coordinator at $COORDINATOR_IP"
        echo "Check network configuration and firewall rules"
        exit 1
    fi
    echo "✅ Coordinator reachable"
    echo ""
fi

# =============================================================================
# Step 3: Generate .env.local
# =============================================================================
echo "Step 3: Generating .env.local configuration..."

if [[ "$ROLE" == "coordinator" ]]; then
    cat > .env.local <<EOF
# =============================================================================
# Raspberry Pi 5 - Main Node Configuration (Auto-generated)
# =============================================================================
REGISTRY=localhost:5000
TAG=latest

# Redis Configuration
REDIS_HOST=0.0.0.0
REDIS_PORT=6379
REDIS_URL=redis://:${REDIS_PASSWORD}@${LOCAL_IP}:6379/0
REDIS_PASSWORD=${REDIS_PASSWORD}

# Orchestrator Configuration
ORCHESTRATOR_HOST=0.0.0.0
ORCHESTRATOR_GRPC_PORT=9000
ORCHESTRATOR_ADVERTISE_ADDR=${LOCAL_IP}:9000

# API Server Configuration
API_SERVER_HOST=0.0.0.0
API_SERVER_PORT=8100

# Retriever Configuration
RETRIEVER_HOST=0.0.0.0
RETRIEVER_GRPC_PORT=9001
RETRIEVER_ADVERTISE_ADDR=${LOCAL_IP}:9001

# Embed Server Configuration
EMBED_GRPC_ADDR=${LOCAL_IP}:8125
EMBED_GRPC_PORT=8125
EMBED_HOST=0.0.0.0

# Service Registry
SERVICE_REGISTRY_ENABLED=1
SERVICE_REGISTRY_TTL_SEC=30
SERVICE_REGISTRY_HEARTBEAT_INTERVAL_SEC=10
NODE_REGISTRY_BACKEND=redis

# TLS Configuration (will be generated)
WORKER_INSECURE=0
GRPC_INSECURE=0
RETRIEVER_INSECURE=0
EMBED_INSECURE=0
GRPC_CERT_FILE=$(pwd)/certs/orchestrator.crt
GRPC_KEY_FILE=$(pwd)/certs/orchestrator.key
GRPC_CA_FILE=$(pwd)/certs/ca.crt
TLS_CERT=$(pwd)/certs/orchestrator.crt
TLS_KEY=$(pwd)/certs/orchestrator.key
RETRIEVER_TLS_CERT=$(pwd)/certs/retriever.crt
RETRIEVER_TLS_KEY=$(pwd)/certs/retriever.key
EMBED_TLS_CERT=$(pwd)/certs/worker.crt
EMBED_TLS_KEY=$(pwd)/certs/worker.key

# Worker Configuration
WORKER_MICRO_ENABLED=1
WORKER_MICRO_HEALTH_PORT=8081
WORKER_MICRO_ADDR=${LOCAL_IP}:8081

# Hardware Settings (RPi5)
LLAMA_N_GPU_LAYERS=0
MAKE_JOBS=4
CMAKE_BUILD_PARALLEL_LEVEL=4
LLAMA_ARM_BASELINE=armv8.2-a+fp16

# Ollama Backend
OLLAMA_HOST=http://${LOCAL_IP}:11434
LLMD_MICRO_MODEL=qwen2.5:0.5b
OLLAMA_CODING_MODEL=qwen2.5-coder:7b-instruct
EOF

    echo "✅ Coordinator .env.local created"
    echo ""
    echo "⚠️  NEXT STEPS:"
    echo "1. Edit .env.local and set HF_TOKEN=your_token_here"
    echo "2. Generate TLS certificates:"
    echo "   ./scripts/setup_tls.sh --hosts \"orchestrator.local,${LOCAL_IP},worker.local\""
    echo "3. Build and start stack:"
    echo "   ./scripts/quickstart.sh --force-build --prebuild-all"
    echo "   ./fluxibri up --non-interactive"
    echo ""

elif [[ "$ROLE" == "worker" ]]; then
    cat > .env.local <<EOF
# =============================================================================
# Laptop - Hardware Worker Configuration (Auto-generated)
# =============================================================================
REGISTRY=localhost:5000
TAG=latest

# Redis Connection
REDIS_URL=redis://:${REDIS_PASSWORD}@${COORDINATOR_IP}:6379/0
REDIS_PASSWORD=${REDIS_PASSWORD}

# Orchestrator Connection
ORCHESTRATOR_ADDR=${COORDINATOR_IP}:9000
ORCHESTRATOR_ADVERTISE_ADDR=${COORDINATOR_IP}:9000

# Retriever Connection
RETRIEVER_ADDR=${COORDINATOR_IP}:9001

# Embed Server Connection
EMBED_GRPC_ADDR=${COORDINATOR_IP}:8125

# Service Registry
SERVICE_REGISTRY_ENABLED=1
SERVICE_REGISTRY_TTL_SEC=30
SERVICE_REGISTRY_HEARTBEAT_INTERVAL_SEC=10
NODE_REGISTRY_BACKEND=redis

# TLS Configuration
WORKER_INSECURE=0
GRPC_INSECURE=0
RETRIEVER_INSECURE=0
EMBED_INSECURE=0
GRPC_CERT_FILE=$(pwd)/certs/worker.crt
GRPC_KEY_FILE=$(pwd)/certs/worker.key
GRPC_CA_FILE=$(pwd)/certs/ca.crt
TLS_CERT=$(pwd)/certs/worker.crt
TLS_KEY=$(pwd)/certs/worker.key

# Worker Configuration
WORKER_SMALL_ENABLED=1
WORKER_BIG_ENABLED=1
WORKER_SMALL_HEALTH_PORT=8082
WORKER_BIG_HEALTH_PORT=8083
WORKER_SMALL_ADDR=${LOCAL_IP}:8082
WORKER_BIG_ADDR=${LOCAL_IP}:8083

# Hardware Settings (GPU)
GGML_USE_VULKAN=1
LLAMA_N_GPU_LAYERS=-1
MAKE_JOBS=8
CMAKE_BUILD_PARALLEL_LEVEL=8

# Ollama Backend
OLLAMA_HOST=http://${COORDINATOR_IP}:11434
LLMD_SMALL_MODEL=qwen2.5:7b
LLMD_BIG_MODEL=qwen2.5:14b
OLLAMA_CODING_MODEL=command-r:35b-instruct

# Disable coordinator services
ENABLE_ORCHESTRATOR=0
ENABLE_API_SERVER=0
ENABLE_RETRIEVER=0
ENABLE_REDIS=0
ENABLE_EMBED_SERVER=0
EOF

    echo "✅ Worker .env.local created"
    echo ""
    echo "⚠️  NEXT STEPS:"
    echo "1. Copy TLS certificates from coordinator:"
    echo "   scp -r user@${COORDINATOR_IP}:~/fluxibri_core/certs $(pwd)/"
    echo "2. Edit .env.local and set HF_TOKEN=your_token_here"
    echo "3. Build workers:"
    echo "   ./scripts/quickstart.sh --build-only"
    echo "4. Start workers:"
    echo "   docker compose -f deploy/compose/docker-compose.yml up -d worker_small worker_big"
    echo ""
fi

# =============================================================================
# Step 4: Firewall Configuration Hints
# =============================================================================
echo "Step 4: Firewall configuration (manual steps)..."
echo ""

if [[ "$ROLE" == "coordinator" ]]; then
    echo "On Raspberry Pi 5, run these commands to open required ports:"
    echo ""
    echo "# Using ufw (Ubuntu/Debian):"
    echo "sudo ufw allow from 192.168.2.0/24 to any port 6379 proto tcp comment 'Redis'"
    echo "sudo ufw allow from 192.168.2.0/24 to any port 9000 proto tcp comment 'Orchestrator'"
    echo "sudo ufw allow from 192.168.2.0/24 to any port 9001 proto tcp comment 'Retriever'"
    echo "sudo ufw allow from 192.168.2.0/24 to any port 8100 proto tcp comment 'API Server'"
    echo "sudo ufw allow from 192.168.2.0/24 to any port 8125 proto tcp comment 'Embed Server'"
    echo "sudo ufw reload"
    echo ""
    echo "# Or using iptables:"
    echo "sudo iptables -A INPUT -s 192.168.2.0/24 -p tcp --dport 6379 -j ACCEPT"
    echo "sudo iptables -A INPUT -s 192.168.2.0/24 -p tcp --dport 9000 -j ACCEPT"
    echo "sudo iptables -A INPUT -s 192.168.2.0/24 -p tcp --dport 9001 -j ACCEPT"
    echo "sudo iptables -A INPUT -s 192.168.2.0/24 -p tcp --dport 8100 -j ACCEPT"
    echo "sudo iptables -A INPUT -s 192.168.2.0/24 -p tcp --dport 8125 -j ACCEPT"
    echo "sudo netfilter-persistent save"
    echo ""

elif [[ "$ROLE" == "worker" ]]; then
    echo "On Laptop, run these commands to open worker health check ports:"
    echo ""
    echo "# Using firewalld (Fedora/RHEL):"
    echo "sudo firewall-cmd --permanent --add-rich-rule='rule family=\"ipv4\" source address=\"${COORDINATOR_IP}\" port port=\"8082-8083\" protocol=\"tcp\" accept'"
    echo "sudo firewall-cmd --reload"
    echo ""
    echo "# Or using ufw:"
    echo "sudo ufw allow from ${COORDINATOR_IP} to any port 8082:8083 proto tcp comment 'Worker Health'"
    echo ""
fi

echo "=== Setup Complete ==="
echo ""
echo "Review the .env.local file and follow the NEXT STEPS above."
echo "For detailed instructions, see: docs/how-to/deploy/Multinode_RPi5_Setup_Guide.md"
