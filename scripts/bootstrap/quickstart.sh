#!/bin/bash
# Fluxibri Quickstart - SOTA 2026 Edition
# Simplifies the onboarding process for new developers

set -euo pipefail

# Colors
GREEN='\033[0;32m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
NC='\033[0m'

echo -e "${CYAN}🚀 Fluxibri Quickstart (SOTA 2026)${NC}"
echo "----------------------------------------"

# 1. Check prerequisites
echo -e "${BLUE}▶ Checking prerequisites...${NC}"
make check-prereqs || { echo "❌ Prerequisites check failed. Please install dependencies."; exit 1; }

# 2. Build fluxibri binary
echo -e "${BLUE}▶ Building fluxibri CLI...${NC}"
go build -o fluxibri ./cmd/fluxibri
echo -e "${GREEN}✓ fluxibri CLI built successfully.${NC}"

# 3. Run doctor
echo -e "${BLUE}▶ Running cluster diagnostics (doctor)...${NC}"
./fluxibri doctor || echo "⚠️ Cluster issues found, but continuing bootstrap..."

# 4. Setup multi-arch builder
echo -e "${BLUE}▶ Setting up multi-arch build environment...${NC}"
make dev-setup

# 5. Bootstrap local registry if needed
echo -e "${BLUE}▶ Ensuring local registry is reachable...${NC}"
make dev-check || echo "⚠️ Local registry not reachable via NodePort. You might need to use port-forwarding."

echo ""
echo -e "${GREEN}✅ Quickstart complete!${NC}"
echo "----------------------------------------"
echo "Next steps:"
echo "1. Run './fluxibri up' to launch the TUI"
echo "2. Run './fluxibri devstack' to deploy a local development stack"
echo "3. Visit 'docs/2_how-to/dev/Developer_Quickstart.md' for more info"
echo ""
