#!/bin/bash
#
# Cline - Fluxibri Integration Setup Script
# This script helps set up Cline (Roo Code) to use Fluxibri's LLM-D endpoint
#

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
BOLD='\033[1m'
NC='\033[0m' # No Color

# Configuration file paths
EXAMPLE_CONFIG="${REPO_ROOT}/examples/vscode-cline-fluxibri-setup.json"
VSCODE_GLOBAL_SETTINGS="${HOME}/.config/Code/User/settings.json"
VSCODE_LOCAL_SETTINGS="${REPO_ROOT}/.vscode/settings.json"

echo -e "${BLUE}${BOLD}🧠 Fluxibri - Cline Integration Setup${NC}"
echo -e "${BLUE}=======================================${NC}"

# Check if Cline/Roo Code extension is potentially installed
echo -e "\n${YELLOW}Checking for VS Code and Cline extension...${NC}"
if ! command -v code &> /dev/null; then
    echo -e "${YELLOW}⚠️  VS Code CLI not found. Make sure VS Code is installed and 'code' command is available.${NC}"
    echo -e "   You can install it manually or continue with manual setup."
fi

# Check API server status
echo -e "\n${YELLOW}Checking Fluxibri API server status...${NC}"
if curl -s http://localhost:8100/health &> /dev/null; then
    echo -e "${GREEN}✅ API server is running on port 8100${NC}"
else
    echo -e "${YELLOW}⚠️  API server not detected on port 8100${NC}"
    echo -e "   Make sure to start it with: go run ./cmd/fluxibri api server &"
    echo -e "   Or use the full dev stack: go run ./cmd/fluxibri dev-up"
fi

# Create .vscode directory if it doesn't exist
mkdir -p "${REPO_ROOT}/.vscode"

# Check for existing configuration
if [ -f "$VSCODE_LOCAL_SETTINGS" ]; then
    echo -e "\n${YELLOW}Found existing local VS Code settings${NC}"
    read -p "Do you want to merge with the Cline configuration? (y/n): " -n 1 -r
    echo
    if [[ ! $REPLY =~ ^[Yy]$ ]]; then
        echo "Skipping configuration setup. You can manually copy the example configuration."
        exit 0
    fi
else
    echo -e "\n${YELLOW}Setting up Cline configuration in project .vscode/settings.json${NC}"
fi

# Copy the configuration
cp "$EXAMPLE_CONFIG" "$VSCODE_LOCAL_SETTINGS"
echo -e "${GREEN}✅ Configuration copied to: ${VSCODE_LOCAL_SETTINGS}${NC}"

# Detect OS for VS Code settings location hint
if [[ "$OSTYPE" == " darwin"* ]]; then
    SETTINGS_HINT="${HOME}/Library/Application Support/Code/User/settings.json"
elif [[ "$OSTYPE" == "msys" ]] || [[ "$OSTYPE" == "win32" ]]; then
    SETTINGS_HINT="%APPDATA%\\Code\\User\\settings.json"
else
    SETTINGS_HINT="~/.config/Code/User/settings.json"
fi

echo -e "\n${BLUE}${BOLD}Setup Complete!${NC}"
echo -e "${BLUE}================${NC}"
echo -e "${GREEN}✅ Cline configuration added to project${NC}"
echo -e "${GREEN}✅ VS Code settings updated${NC}"
echo -e "\n${YELLOW}Next steps:${NC}"
echo -e "1. ${BOLD}Reload VS Code${NC} to pick up the new settings"
echo -e "2. ${BOLD}Open Cline sidebar${NC} in VS Code"
echo -e "3. ${BOLD}Select 'Fluxibri'${NC} from the model provider dropdown"
echo -e "4. ${BOLD}Test the connection${NC} by asking a simple question"
echo -e "\n${YELLOW}If using a different API port, update this in VS Code:${NC}"
echo -e "  - Search for 'cline.customProviders' in VS Code settings"
echo -e "  - Change 'baseUrl' if needed (default: http://localhost:8100/v1)"
echo -e "\n${YELLOW}For global Cline settings (all projects):${NC}"
echo -e "  - Copy configuration to: ${SETTINGS_HINT}"
echo -e "\n${BLUE}Need help? Check: docs/technical/guides/Cline_Fluxibri_Integration_Guide.md${NC}"

# Offer to test the configuration
echo -e "\n${YELLOW}Would you like to test the API server connection?${NC}"
read -p "Run basic connectivity test? (y/n): " -n 1 -r
echo
if [[ $REPLY =~ ^[Yy]$ ]]; then
    echo -e "\n${YELLOW}Testing API server connectivity...${NC}"

    # Test health endpoint
    if curl -s http://localhost:8100/health &> /dev/null; then
        echo -e "${GREEN}✅ API server health check: PASS${NC}"
    else
        echo -e "${RED}❌ API server health check: FAIL${NC}"
        echo -e "${YELLOW}Make sure the API server is running on port 8100${NC}"
    fi

    # Test models endpoint
    if curl -s http://localhost:8100/v1/models &> /dev/null; then
        echo -e "${GREEN}✅ Models endpoint check: PASS${NC}"
    else
        echo -e "${RED}❌ Models endpoint check: FAIL${NC}"
    fi

    echo -e "\n${BLUE}If tests fail, ensure Fluxibri is running with a full stack.${NC}"
    echo -e "${BLUE}Start with: go run ./cmd/fluxibri dev-up${NC}"
fi

echo -e "\n${GREEN}${BOLD}Setup complete! Happy coding with Fluxibri + Cline! 🚀${NC}"
