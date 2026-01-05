#!/bin/bash
# Quick setup script for Fluxibri MCP Search integration
# Usage: bash scripts/setup-mcp-search.sh

set -e

echo "╔════════════════════════════════════════════════════════╗"
echo "║  Fluxibri MCP Search Integration Setup               ║"
echo "║  SearxNG + MCP Search Server (SOTA 2026)             ║"
echo "╚════════════════════════════════════════════════════════╝"
echo ""

# Configuration
REGISTRY="192.168.1.12:5000"
BUILDER="secure-multiarch"

# Step 1: Deploy SearxNG
echo "Step 1: Deploying SearxNG search engine..."
kubectl apply -f deploy/k3s/apps/search/searxng.yaml

# Wait for SearxNG to be ready
echo "  Waiting for SearxNG pods to be ready..."
kubectl wait --for=condition=ready pod -l app=searxng -n search --timeout=180s || \
  echo "  ⚠️  SearxNG pods not ready yet, continuing..."

# Check SearxNG status
SEARXNG_PODS=$(kubectl get pods -n search -l app=searxng --no-headers 2>/dev/null | wc -l)
echo "  ✓ SearxNG deployed ($SEARXNG_PODS pods)"
echo ""

# Step 2: Build MCP Search Server image
echo "Step 2: Building MCP Search Server multi-arch image..."
if docker buildx inspect "$BUILDER" >/dev/null 2>&1; then
    echo "  Using builder: $BUILDER"
    
    LOG="/tmp/mcp-search-build-$(date +%s).log"
    docker buildx build \
        --builder "$BUILDER" \
        --platform linux/amd64,linux/arm64 \
        -t "$REGISTRY/fluxibri/mcp-search:latest" \
        -f Dockerfile.mcp-search \
        --push \
        . 2>&1 | tee "$LOG" &
    
    BUILD_PID=$!
    echo "  Build started (PID: $BUILD_PID)"
    echo "  Log: $LOG"
    echo ""
    echo "  Monitor progress: tail -f $LOG"
    echo "  (Build will continue in background)"
else
    echo "  ⚠️  Builder '$BUILDER' not found. Run setup first:"
    echo "     docker buildx create --name $BUILDER --driver docker-container --use --bootstrap"
    exit 1
fi

# Step 3: Instructions for deployment
echo ""
echo "Step 3: After build completes, deploy MCP Search Server:"
echo "  kubectl apply -f deploy/k3s/core/mcp-servers/mcp-search-deployment.yaml"
echo ""

# Step 4: VS Code configuration
echo "Step 4: Configure VS Code MCP integration:"
echo ""
echo "Add to your VS Code settings.json (~/.config/Code/User/settings.json):"
echo ""
cat << 'EOF'
{
  "github.copilot.advanced": {
    "mcp": {
      "servers": {
        "fluxibri-search": {
          "command": "kubectl",
          "args": [
            "exec", "-i", "-n", "mcp-servers",
            "deployment/mcp-search", "--",
            "node", "/app/mcp-search-wrapper.js"
          ],
          "description": "Fluxibri web search (SearxNG cluster)"
        }
      }
    }
  }
}
EOF

echo ""
echo "Or use ready-made config:"
echo "  cp examples/vscode-mcp-fluxibri-search.json ~/.config/Code/User/settings.json"
echo ""

# Step 5: Testing
echo "═══════════════════════════════════════"
echo "Testing & Verification"
echo "═══════════════════════════════════════"
echo ""
echo "1. Test SearxNG directly:"
echo "   kubectl port-forward -n search svc/searxng 8080:80"
echo "   curl 'http://localhost:8080/search?q=kubernetes&format=json' | jq '.results[:3]'"
echo ""
echo "2. After MCP Search is deployed, test it:"
echo "   echo '{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/list\"}' | \\"
echo "     kubectl exec -i -n mcp-servers deployment/mcp-search -- \\"
echo "     node /app/mcp-search-wrapper.js"
echo ""
echo "3. In VS Code:"
echo "   - Reload MCP: Ctrl+Shift+P → 'GitHub Copilot: Reload MCP Servers'"
echo "   - Ask Copilot: 'Search the web for Kubernetes best practices'"
echo ""

# Summary
echo "═══════════════════════════════════════"
echo "Setup Summary"
echo "═══════════════════════════════════════"
echo ""
echo "✓ SearxNG deployed (2 replicas)"
echo "⏳ MCP Search build in progress"
echo "ℹ️  Next: Deploy MCP Search after build completes"
echo "ℹ️  Full docs: docs/2_how-to/setup/MCP_Search_Integration.md"
echo ""

# Wait for build completion (optional)
read -p "Wait for build to complete? (y/n) " -n 1 -r
echo
if [[ $REPLY =~ ^[Yy]$ ]]; then
    echo "Waiting for build (PID: $BUILD_PID)..."
    wait $BUILD_PID
    BUILD_EXIT=$?
    
    if [ $BUILD_EXIT -eq 0 ]; then
        echo "✓ Build completed successfully"
        echo ""
        echo "Deploying MCP Search Server..."
        kubectl apply -f deploy/k3s/core/mcp-servers/mcp-search-deployment.yaml
        
        echo "  Waiting for pods to be ready..."
        kubectl wait --for=condition=ready pod -l app=mcp-search -n mcp-servers --timeout=120s || \
          echo "  ⚠️  Pods not ready yet, check: kubectl get pods -n mcp-servers"
        
        echo ""
        echo "✓ MCP Search Server deployed!"
        echo ""
        echo "Test it now:"
        echo "  echo '{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/list\"}' | \\"
        echo "    kubectl exec -i -n mcp-servers deployment/mcp-search -- \\"
        echo "    node /app/mcp-search-wrapper.js"
    else
        echo "❌ Build failed (exit code: $BUILD_EXIT)"
        echo "   Check logs: cat $LOG"
        exit 1
    fi
else
    echo ""
    echo "Build running in background (PID: $BUILD_PID)"
    echo "Check progress: tail -f $LOG"
fi
