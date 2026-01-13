#!/bin/bash
# setup-distributed-buildkit.sh
# One-command setup for distributed multi-architecture builds across all cluster nodes

set -e

REGISTRY="192.168.1.12:5000"
BUILDKIT_VERSION="v0.13.2"

echo "╔════════════════════════════════════════════════════════════════╗"
echo "║     Fluxibri Distributed Buildkit Setup (All Nodes)            ║"
echo "╚════════════════════════════════════════════════════════════════╝"
echo ""

# Node configuration: IP:hostname[:ssh-user]:platforms
declare -A NODES=(
  ["192.168.1.15"]="jetson-builder:codeaijetson:arm64"
  ["192.168.1.16"]="amd-gpu-builder:amd64"
  ["192.168.1.237"]="laptop-builder:amd64,arm64"
  ["192.168.1.37"]="x86-builder:amd64"
  ["192.168.1.17"]="pi5-builder:arm64"
  ["192.168.1.157"]="esprimo-builder:amd64"
  ["192.168.1.12"]="control-plane-builder:arm64"
)

# Step 1: Test connectivity to all nodes
echo "[1/5] Testing connectivity to all nodes..."
for ip in "${!NODES[@]}"; do
  if ping -c 1 -W 2 "$ip" &> /dev/null; then
    echo "  ✅ $ip online"
  else
    echo "  ❌ $ip offline (skipping)"
  fi
done

# Step 2: Install Buildkit on all accessible nodes
echo ""
echo "[2/5] Installing buildkit on all nodes..."
for ip in "${!NODES[@]}"; do
  host_info="${NODES[$ip]}"
  hostname="${host_info%%:*}"
  remainder="${host_info#*:}"
  ssh_user="${remainder%%:*}"
  if [[ "$remainder" == *":"*"" ]]; then
    arch="${remainder#*:}"
  else
    ssh_user="codeai"
    arch="$remainder"
  fi
  
  echo ""
  echo "  Installing on $hostname ($ip, arch: $arch)..."
  
  ssh -o ConnectTimeout=5 -o StrictHostKeyChecking=no ${ssh_user}@$ip << EOF 2>/dev/null || echo "  ⚠️  Installation failed, continuing..."
    # Determine architecture
    ARCH=$(uname -m)
    if [ "$ARCH" = "aarch64" ]; then
      BUILDKIT_ARCH="arm64"
    else
      BUILDKIT_ARCH="amd64"
    fi
    
    # Install buildkit
    BUILDKIT_VERSION="v0.13.2"
    cd /tmp
    
    if ! command -v buildctl &> /dev/null; then
      echo "    Downloading buildkit-$BUILDKIT_VERSION..."
      curl -sL https://github.com/moby/buildkit/releases/download/$BUILDKIT_VERSION/buildkit-$BUILDKIT_VERSION.linux-$BUILDKIT_ARCH.tar.gz \
        -o buildkit.tar.gz
      sudo tar xzf buildkit.tar.gz -C /usr/local
      rm buildkit.tar.gz
    fi
    
    # Ensure buildkitd can be started
    if ! command -v buildkitd &> /dev/null; then
      echo "    ⚠️  buildkitd installation failed"
      exit 1
    fi
    
    echo "    ✅ buildkit installed ($(buildctl version))"

    # Ensure buildkitd is running and socket is reachable
    if ! getent group docker >/dev/null; then
      sudo groupadd docker >/dev/null 2>&1 || true
    fi
    sudo usermod -aG docker ${ssh_user} >/dev/null 2>&1 || true

    sudo pkill -f "buildkitd" >/dev/null 2>&1 || true
    sudo mkdir -p /run/buildkit
    sudo sh -c 'nohup buildkitd --addr unix:///run/buildkit/buildkitd.sock --group docker >/var/log/buildkitd.log 2>&1 &'
    sleep 1
    if [ ! -S /run/buildkit/buildkitd.sock ]; then
      echo "    ⚠️  buildkitd socket missing after start attempt"
    else
      sudo chgrp docker /run/buildkit/buildkitd.sock >/dev/null 2>&1 || true
      sudo chmod 660 /run/buildkit/buildkitd.sock >/dev/null 2>&1 || true
    fi
EOF
done

# Step 3: Create docker buildx builder
echo ""
echo "[3/5] Creating distributed docker buildx builder..."

# Remove old builder if exists
docker buildx rm distributed-builder 2>/dev/null || true
sleep 1

# Create new builder with all nodes
FIRST_NODE=true
for ip in "${!NODES[@]}"; do
  host_info="${NODES[$ip]}"
  hostname="${host_info%%:*}"
  remainder="${host_info#*:}"
  ssh_user="${remainder%%:*}"
  if [[ "$remainder" == *":"*"" ]]; then
    platforms="${remainder#*:}"
  else
    ssh_user="codeai"
    platforms="$remainder"
  fi
  
  echo "  Adding $hostname ($ip) with platforms: $platforms..."
  
  if [ "$FIRST_NODE" = true ]; then
    docker buildx create \
      --name distributed-builder \
      --node "$hostname" \
      ssh://${ssh_user}@${ip}:22 \
      --platform "linux/$platforms" \
      2>/dev/null || echo "  ⚠️  Could not add as primary node"
    FIRST_NODE=false
  else
    docker buildx create \
      --name distributed-builder \
      --append \
      --node "$hostname" \
      ssh://${ssh_user}@${ip}:22 \
      --platform "linux/$platforms" \
      2>/dev/null || echo "  ⚠️  Could not add as secondary node"
  fi
done

# Step 4: Bootstrap and verify
echo ""
echo "[4/5] Bootstrapping builder and verifying..."
docker buildx use distributed-builder
docker buildx inspect --bootstrap

# Step 5: Configure registry
echo ""
echo "[5/5] Configuring registry access..."

echo "  Registry: $REGISTRY"
echo "  Endpoint: http://$REGISTRY/v2/_catalog"

# Test registry
if curl -s "$REGISTRY/v2/_catalog" &>/dev/null; then
  echo "  ✅ Registry accessible"
  
  # Get repository count
  REPO_COUNT=$(curl -s "$REGISTRY/v2/_catalog" | grep -o '"repositories":\[' | wc -l)
  echo "  📦 Current repositories: $(curl -s "$REGISTRY/v2/_catalog" | jq '.repositories | length')"
else
  echo "  ⚠️  Registry not accessible at $REGISTRY"
  echo "  Make sure registry service is running:"
  echo "    kubectl get svc -n registry"
fi

# Summary
echo ""
echo "╔════════════════════════════════════════════════════════════════╗"
echo "║                    ✅ Setup Complete!                          ║"
echo "╚════════════════════════════════════════════════════════════════╝"
echo ""
echo "Next Steps:"
echo ""
echo "1. Build a multi-architecture image:"
echo "   docker buildx build --platform linux/amd64,linux/arm64 \\"
echo "     -t $REGISTRY/myapp:latest --push ."
echo ""
echo "2. Check builder status:"
echo "   docker buildx ls"
echo "   docker buildx inspect distributed-builder"
echo ""
echo "3. Monitor registry:"
echo "   curl $REGISTRY/v2/_catalog | jq"
echo ""
echo "4. View build cache:"
echo "   docker buildx du"
echo ""
echo "For complete documentation, see:"
echo "   docs/2_how-to/DISTRIBUTED_MULTIARCH_BUILD_GUIDE.md"
