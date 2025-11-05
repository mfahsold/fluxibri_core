#!/bin/bash
# Import OpenWebUI Tools from JSON exports
# Usage: ./scripts/import-openwebui-tools.sh [tools_directory]
#
# Prerequisites:
# 1. OpenWebUI must be running
# 2. Admin account must exist
# 3. API key must be set in environment: export OPENWEBUI_API_KEY="sk-..."
#
# To get API key:
#   - OpenWebUI → Settings → Account → API Key

set -e

# Configuration
BASE_URL="${OPENWEBUI_BASE_URL:-http://openwebui.fluxibri.lan}"
TOOLS_DIR="${1:-deploy/k3s/openwebui-tools}"
API_KEY="${OPENWEBUI_API_KEY}"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

echo -e "${BLUE}=================================="
echo "OpenWebUI Tool Import Script"
echo "=================================="
echo -e "${NC}"

# Check prerequisites
if [ -z "$API_KEY" ]; then
    echo -e "${RED}Error: OPENWEBUI_API_KEY environment variable not set${NC}"
    echo ""
    echo "To get your API key:"
    echo "  1. Open: $BASE_URL"
    echo "  2. Go to: Settings → Account"
    echo "  3. Copy your API Key"
    echo "  4. Export: export OPENWEBUI_API_KEY='sk-your-key-here'"
    echo ""
    exit 1
fi

if [ ! -d "$TOOLS_DIR" ]; then
    echo -e "${RED}Error: Tools directory not found: $TOOLS_DIR${NC}"
    echo ""
    echo "Usage: $0 [tools_directory]"
    echo ""
    echo "Example: $0 deploy/k3s/openwebui-tools"
    echo ""
    exit 1
fi

# Check if OpenWebUI is accessible
echo -e "${BLUE}Checking OpenWebUI accessibility...${NC}"
if ! curl -sf "$BASE_URL" > /dev/null 2>&1; then
    echo -e "${RED}Error: Cannot reach OpenWebUI at $BASE_URL${NC}"
    echo ""
    echo "Make sure OpenWebUI is running:"
    echo "  kubectl get pod open-webui-0 -n kubeai-system"
    echo ""
    exit 1
fi
echo -e "${GREEN}✓ OpenWebUI is accessible${NC}"
echo ""

# Find all tool JSON files
TOOL_FILES=()
while IFS= read -r -d '' file; do
    TOOL_FILES+=("$file")
done < <(find "$TOOLS_DIR" -type f -name "*.json" -print0 2>/dev/null)

if [ ${#TOOL_FILES[@]} -eq 0 ]; then
    echo -e "${YELLOW}No tool JSON files found in $TOOLS_DIR${NC}"
    echo ""
    echo "To export tools from OpenWebUI:"
    echo "  1. Admin Panel → Database"
    echo "  2. Click 'Export Tools'"
    echo "  3. Save JSON file to $TOOLS_DIR/"
    echo ""
    exit 0
fi

echo -e "${BLUE}Found ${#TOOL_FILES[@]} tool file(s) to import:${NC}"
for file in "${TOOL_FILES[@]}"; do
    echo "  - $(basename "$file")"
done
echo ""

# Import each tool
SUCCESS_COUNT=0
FAIL_COUNT=0
SKIPPED_COUNT=0

for tool_file in "${TOOL_FILES[@]}"; do
    TOOL_NAME=$(basename "$tool_file" .json)
    echo -e "${BLUE}Importing: $TOOL_NAME${NC}"

    # Validate JSON
    if ! jq empty "$tool_file" 2>/dev/null; then
        echo -e "${RED}  ✗ Invalid JSON format${NC}"
        FAIL_COUNT=$((FAIL_COUNT + 1))
        continue
    fi

    # Import tool via API
    # Note: Exact endpoint may vary. Check /docs for current API schema.
    # This is a placeholder implementation.

    RESPONSE=$(curl -s -w "\n%{http_code}" \
        -X POST "$BASE_URL/api/v1/tools/import" \
        -H "Authorization: Bearer $API_KEY" \
        -H "Content-Type: application/json" \
        -d @"$tool_file" 2>&1)

    HTTP_CODE=$(echo "$RESPONSE" | tail -n1)
    BODY=$(echo "$RESPONSE" | sed '$d')

    case $HTTP_CODE in
        200|201)
            echo -e "${GREEN}  ✓ Successfully imported${NC}"
            SUCCESS_COUNT=$((SUCCESS_COUNT + 1))
            ;;
        409)
            echo -e "${YELLOW}  ⊘ Already exists (skipped)${NC}"
            SKIPPED_COUNT=$((SKIPPED_COUNT + 1))
            ;;
        401)
            echo -e "${RED}  ✗ Authentication failed - check API key${NC}"
            FAIL_COUNT=$((FAIL_COUNT + 1))
            ;;
        404)
            echo -e "${RED}  ✗ Import endpoint not found${NC}"
            echo -e "${YELLOW}  ℹ API import may not be available. Try manual import:${NC}"
            echo "    1. Open: $BASE_URL"
            echo "    2. Workspace → Tools → Import Tools"
            echo "    3. Upload: $tool_file"
            FAIL_COUNT=$((FAIL_COUNT + 1))
            ;;
        *)
            echo -e "${RED}  ✗ Import failed (HTTP $HTTP_CODE)${NC}"
            echo "  Response: $BODY"
            FAIL_COUNT=$((FAIL_COUNT + 1))
            ;;
    esac
    echo ""
done

# Summary
echo -e "${BLUE}=================================="
echo "Import Summary"
echo "==================================${NC}"
echo -e "${GREEN}Successful: $SUCCESS_COUNT${NC}"
echo -e "${YELLOW}Skipped:    $SKIPPED_COUNT${NC}"
echo -e "${RED}Failed:     $FAIL_COUNT${NC}"
echo ""

if [ $FAIL_COUNT -gt 0 ]; then
    echo -e "${YELLOW}Some imports failed. Check errors above.${NC}"
    echo ""
    echo "Manual import alternative:"
    echo "  1. Open: $BASE_URL"
    echo "  2. Go to: Workspace → Tools"
    echo "  3. Click: Import Tools"
    echo "  4. Upload JSON files from: $TOOLS_DIR"
    echo ""
    exit 1
fi

echo -e "${GREEN}All tools imported successfully!${NC}"
echo ""
echo "Next steps:"
echo "  1. Open: $BASE_URL"
echo "  2. Go to: Workspace → Tools"
echo "  3. Verify imported tools"
echo "  4. Enable tools for specific models in Workspace → Models"
echo ""

exit 0
