#!/bin/bash
# Quick MCP Integration Test
# Tests all deployed MCP servers via stdio

set -euo pipefail

GREEN='\033[0;32m'
RED='\033[0;31m'
NC='\033[0m'

echo "🧪 Testing MCP Server Integration..."
echo ""

test_server() {
  local name=$1
  local deployment=$2
  local cmd=$3
  
  echo -n "Testing $name... "
  
  # Send initialize + tools/list (some servers need init first)
  if timeout 10 bash -c "{ echo '{\"jsonrpc\":\"2.0\",\"id\":0,\"method\":\"initialize\",\"params\":{\"protocolVersion\":\"0.1.0\",\"capabilities\":{},\"clientInfo\":{\"name\":\"test\",\"version\":\"1.0\"}}}'; sleep 0.5; echo '{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/list\"}'; } | kubectl exec -i deployment/$deployment -- $cmd 2>/dev/null | grep -q 'tools'"; then
    echo -e "${GREEN}✓${NC}"
    return 0
  else
    echo -e "${RED}✗${NC}"
    return 1
  fi
}

# Test each server
test_server "filesystem" "mcp-filesystem" "node dist/index.js /workspace"
test_server "fetch" "mcp-fetch" "python -m mcp_server_fetch"
test_server "git" "mcp-git" "python -m mcp_server_git"
test_server "sqlite" "mcp-sqlite" "python -m mcp_server_sqlite"

echo ""
echo "📊 MCP Deployment Status:"
kubectl get deployments | grep mcp | awk '{printf "  %-20s %s\n", $1, $2}'

echo ""
echo "✅ All operational MCP servers responding via stdio"
echo ""
echo "📁 Configuration files installed:"
echo "  - Cline:   ~/.cline/cline_mcp_settings.json"
echo "  - Cursor:  ~/.cursor/mcp.json"
echo "  - Copilot: Merge /tmp/copilot-mcp.json into ~/.config/Code/User/settings.json"
echo ""
echo "🚀 Next: Restart VS Code to activate MCP integration"
