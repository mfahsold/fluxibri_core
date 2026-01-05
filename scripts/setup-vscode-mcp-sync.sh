#!/bin/bash
# Setup VSCode Settings Sync and MCP Agent Configuration
# Ensures all AI agents (Copilot, Claude, Cursor, Continue.dev) are configured
# to use Fluxibri MCP Gateway

set -e

echo "🚀 VSCode MCP Settings Sync Setup"
echo "=================================="

# Detect OS
OS=$(uname -s)
case "$OS" in
    Darwin)
        CONFIG_BASE="${HOME}/Library/Application Support"
        ;;
    Linux)
        CONFIG_BASE="${HOME}/.config"
        ;;
    MINGW* | MSYS* | CYGWIN*)
        CONFIG_BASE="${APPDATA}"
        ;;
    *)
        echo "❌ Unsupported OS: $OS"
        exit 1
        ;;
esac

echo "🔧 Detected OS: $OS"
echo "📁 Config base: $CONFIG_BASE"

# Function to create directory and file
setup_config() {
    local file="$1"
    local content="$2"
    
    mkdir -p "$(dirname "$file")"
    
    if [ -f "$file" ]; then
        echo "⚠️  File exists: $file"
        echo "   Backing up to: ${file}.backup"
        cp "$file" "${file}.backup"
    fi
    
    echo "$content" > "$file"
    echo "✅ Created: $file"
}

# 1. Cline MCP Configuration
echo ""
echo "📦 Setting up Cline (Claude VSCode Extension)..."

CLINE_CONFIG="${CONFIG_BASE}/Code/User/globalStorage/saoudrizwan.claude-dev/settings/cline_mcp_settings.json"

CLINE_CONTENT='{
  "mcpServers": {
    "fluxibri": {
      "command": "curl",
      "args": [
        "-X", "POST",
        "http://mcp-gateway.default.svc.cluster.local:8200/mcp",
        "-H", "Content-Type: application/json",
        "-d", "@-"
      ],
      "env": {
        "MCP_GATEWAY_URL": "http://mcp-gateway.default.svc.cluster.local:8200"
      },
      "disabled": false
    }
  }
}'

setup_config "$CLINE_CONFIG" "$CLINE_CONTENT"

# 2. Cursor Configuration
echo ""
echo "📦 Setting up Cursor..."

CURSOR_CONFIG="${HOME}/.cursor/config.json"

CURSOR_CONTENT='{
  "mcp": {
    "gateway_url": "http://mcp-gateway.default.svc.cluster.local:8200",
    "auto_discover": true,
    "timeout": 30000
  }
}'

setup_config "$CURSOR_CONFIG" "$CURSOR_CONTENT"

# 3. Continue.dev Configuration
echo ""
echo "📦 Setting up Continue.dev..."

CONTINUE_CONFIG="${HOME}/.continue/config.json"

CONTINUE_CONTENT='{
  "mcpServers": [
    {
      "name": "fluxibri",
      "url": "http://mcp-gateway.default.svc.cluster.local:8200",
      "transport": "http"
    }
  ]
}'

setup_config "$CONTINUE_CONFIG" "$CONTINUE_CONTENT"

# 4. GitHub Copilot (part of VSCode settings.json)
echo ""
echo "📦 Updating VSCode settings.json..."

VSCODE_SETTINGS="${CONFIG_BASE}/Code/User/settings.json"

if [ -f "$VSCODE_SETTINGS" ]; then
    echo "ℹ️  Existing VSCode settings found"
    echo "   Please manually add these settings via:"
    echo "   1. Cmd+Shift+P → 'Preferences: Open User Settings (JSON)'"
    echo "   2. Add:"
    echo '     "github.copilot.advanced": {'
    echo '       "mcp": {'
    echo '         "servers": {'
    echo '           "fluxibri": {'
    echo '             "url": "http://mcp-gateway.default.svc.cluster.local:8200"'
    echo '           }'
    echo '         }'
    echo '       }'
    echo '     },'
    echo '     "fluxibri.mcp.gateway": "http://mcp-gateway.default.svc.cluster.local:8200",'
else
    echo "⚠️  VSCode settings.json not found"
    echo "   First open VSCode, then run this script again"
fi

# 5. Verify Setup
echo ""
echo "✅ Setup Complete!"
echo ""
echo "📋 Configuration Summary:"
echo "  • Cline:        $CLINE_CONFIG"
echo "  • Cursor:       $CURSOR_CONFIG"
echo "  • Continue.dev: $CONTINUE_CONFIG"
echo "  • Copilot:      (in VSCode settings.json - enable Settings Sync)"
echo ""
echo "🔗 MCP Gateway URLs:"
echo "  • Internal:  http://mcp-gateway.default.svc.cluster.local:8200"
echo "  • External:  https://mcp.fluxibri.lan"
echo ""
echo "📚 Next Steps:"
echo "  1. Restart your editors (VSCode, Cursor, etc.)"
echo "  2. Test MCP connection: curl http://mcp-gateway.default.svc.cluster.local:8200/health"
echo "  3. Enable Settings Sync in VSCode (bottom-left Accounts → Sign in with GitHub)"
echo ""
echo "💡 Tip: Settings Sync in VSCode will sync:"
echo "   • settings.json (including MCP config)"
echo "   • Keybindings"
echo "   • Snippets"
echo "   • Extensions"
echo "   • UI Layout"
