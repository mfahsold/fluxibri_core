#!/usr/bin/env bash
# File: scripts/security/rotate-secrets.sh
# Purpose: Interactive script to rotate all Fluxibri secrets
# Usage: ./rotate-secrets.sh [--dry-run]

set -euo pipefail

# Configuration
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"

# Colors
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
BLUE='\033[0;34m'
NC='\033[0m'

# Check if dry-run mode
DRY_RUN=false
if [[ "${1:-}" == "--dry-run" ]]; then
    DRY_RUN=true
    echo -e "${YELLOW}🔍 DRY-RUN MODE: No changes will be made${NC}"
fi

# Function: Banner
banner() {
    cat <<'EOF'
╔════════════════════════════════════════════════════════════╗
║        Fluxibri Secrets Rotation Tool                     ║
║        Secure, auditable, best-practice rotation          ║
╚════════════════════════════════════════════════════════════╝
EOF
}

# Function: Check prerequisites
check_prerequisites() {
    echo -e "${BLUE}📋 Checking prerequisites...${NC}"
    
    local missing_tools=()
    
    # Check kubectl
    if ! command -v kubectl &>/dev/null; then
        missing_tools+=("kubectl")
    fi
    
    # Check openssl
    if ! command -v openssl &>/dev/null; then
        missing_tools+=("openssl")
    fi
    
    # Check jq
    if ! command -v jq &>/dev/null; then
        missing_tools+=("jq (optional, but recommended)")
    fi
    
    if [[ ${#missing_tools[@]} -gt 0 ]]; then
        echo -e "${RED}❌ Missing required tools: ${missing_tools[*]}${NC}"
        exit 1
    fi
    
    # Check cluster access
    if ! kubectl cluster-info &>/dev/null; then
        echo -e "${RED}❌ Cannot connect to Kubernetes cluster${NC}"
        echo "Run: kubectl cluster-info"
        exit 1
    fi
    
    echo -e "${GREEN}✅ All prerequisites met${NC}"
}

# Function: Generate secure password
generate_password() {
    "$SCRIPT_DIR/generate-secure-password.sh" --length 32 --type base64 2>/dev/null
}

# Function: Confirm action
confirm() {
    local prompt="$1"
    local response
    
    echo -e "${YELLOW}$prompt (yes/no): ${NC}"
    read -r response
    
    if [[ "$response" != "yes" ]]; then
        echo "❌ Aborted"
        exit 1
    fi
}

# Function: Rotate HF_TOKEN
rotate_hf_token() {
    echo -e "\n${BLUE}🔑 HF_TOKEN (Hugging Face)${NC}"
    echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
    echo "This token requires MANUAL generation:"
    echo "1. Go to: https://huggingface.co/settings/tokens"
    echo "2. Click 'New token' → Generate access token"
    echo "3. Scope: repo (fine-grained access)"
    echo "4. Copy the token"
    echo ""
    echo "Then store in External Secrets Operator or Vault:"
    echo "kubectl create secret generic hf-token \\"
    echo "  --from-literal=token=hf_xxxxx \\"
    echo "  -n external-secrets"
    echo ""
    echo -e "${GREEN}✅ Manual step documented${NC}"
}

# Function: Rotate REDIS_PASSWORD
rotate_redis() {
    echo -e "\n${BLUE}🔑 REDIS_PASSWORD${NC}"
    echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
    
    # Check if Redis is deployed
    if ! kubectl get deployment redis &>/dev/null 2>&1; then
        echo -e "${YELLOW}⚠️  Redis deployment not found (may not be deployed yet)${NC}"
        return
    fi
    
    # Generate new password
    NEW_PASSWORD=$(generate_password)
    echo "Generated new password: ${NEW_PASSWORD:0:8}... (32 chars)"
    
    if [[ "$DRY_RUN" == true ]]; then
        echo -e "${YELLOW}[DRY-RUN] Would update redis-credentials secret${NC}"
        echo -e "${YELLOW}[DRY-RUN] Would restart Redis deployment${NC}"
        return
    fi
    
    confirm "Update REDIS_PASSWORD in cluster?"
    
    # Update secret
    kubectl patch secret redis-credentials \
        -p "{\"data\":{\"password\":\"$(echo -n "$NEW_PASSWORD" | base64)\"}}" || {
        echo -e "${RED}❌ Failed to update secret${NC}"
        return 1
    }
    
    # Restart Redis
    kubectl rollout restart deployment/redis
    kubectl rollout status deployment/redis --timeout=60s
    
    echo -e "${GREEN}✅ REDIS_PASSWORD rotated successfully${NC}"
    echo "📝 Save password securely: $NEW_PASSWORD"
}

# Function: Rotate N8N_DB_PASSWORD
rotate_n8n_db() {
    echo -e "\n${BLUE}🔑 N8N_DB_PASSWORD (PostgreSQL)${NC}"
    echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
    
    # Check if n8n is deployed
    if ! kubectl get deployment n8n &>/dev/null 2>&1; then
        echo -e "${YELLOW}⚠️  n8n deployment not found (may not be deployed yet)${NC}"
        return
    fi
    
    # Generate new password
    NEW_PASSWORD=$(generate_password)
    echo "Generated new password: ${NEW_PASSWORD:0:8}... (32 chars)"
    
    if [[ "$DRY_RUN" == true ]]; then
        echo -e "${YELLOW}[DRY-RUN] Would update PostgreSQL user password${NC}"
        echo -e "${YELLOW}[DRY-RUN] Would update n8n deployment env${NC}"
        echo -e "${YELLOW}[DRY-RUN] Would restart n8n${NC}"
        return
    fi
    
    confirm "Update N8N_DB_PASSWORD (requires PostgreSQL access)?"
    
    # Update PostgreSQL user password
    kubectl exec -it deployment/postgres -- \
        psql -U postgres -c "ALTER USER n8n WITH PASSWORD '$NEW_PASSWORD';" || {
        echo -e "${RED}❌ Failed to update PostgreSQL password${NC}"
        return 1
    }
    
    # Update n8n deployment
    kubectl set env deployment/n8n "DB_POSTGRESDB_PASSWORD=$NEW_PASSWORD"
    
    # Restart n8n
    kubectl rollout restart deployment/n8n
    kubectl rollout status deployment/n8n --timeout=60s
    
    echo -e "${GREEN}✅ N8N_DB_PASSWORD rotated successfully${NC}"
    echo "📝 Save password securely: $NEW_PASSWORD"
}

# Function: Rotate N8N_BASIC_AUTH_PASSWORD
rotate_n8n_auth() {
    echo -e "\n${BLUE}🔑 N8N_BASIC_AUTH_PASSWORD (UI Login)${NC}"
    echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
    
    # Check if n8n is deployed
    if ! kubectl get deployment n8n &>/dev/null 2>&1; then
        echo -e "${YELLOW}⚠️  n8n deployment not found (may not be deployed yet)${NC}"
        return
    fi
    
    # Generate new password
    NEW_PASSWORD=$(generate_password)
    echo "Generated new password: ${NEW_PASSWORD:0:8}... (32 chars)"
    
    if [[ "$DRY_RUN" == true ]]; then
        echo -e "${YELLOW}[DRY-RUN] Would update n8n deployment env${NC}"
        echo -e "${YELLOW}[DRY-RUN] Would restart n8n${NC}"
        return
    fi
    
    confirm "Update N8N_BASIC_AUTH_PASSWORD?"
    
    # Update n8n deployment
    kubectl set env deployment/n8n "N8N_BASIC_AUTH_PASSWORD=$NEW_PASSWORD"
    
    # Restart n8n
    kubectl rollout restart deployment/n8n
    kubectl rollout status deployment/n8n --timeout=60s
    
    echo -e "${GREEN}✅ N8N_BASIC_AUTH_PASSWORD rotated successfully${NC}"
    echo "📝 Save password securely: $NEW_PASSWORD"
}

# Function: Summary
summary() {
    echo -e "\n${GREEN}╔════════════════════════════════════════════════════════════╗${NC}"
    echo -e "${GREEN}║           Secrets Rotation Complete                       ║${NC}"
    echo -e "${GREEN}╚════════════════════════════════════════════════════════════╝${NC}"
    
    echo ""
    echo "📋 Next Steps:"
    echo "  1. Save all generated passwords in secure secrets management (Vault/ESO)"
    echo "  2. Update .env.local files if used locally (NEVER commit to git)"
    echo "  3. Verify services are running: kubectl get pods"
    echo "  4. Update documentation: docs/2_how-to/secure/Repository_Secrets_Cleanup.md"
    echo "  5. Consider git history cleanup (BFG) before public release"
    echo ""
    echo "📖 Documentation:"
    echo "  - Action Plan: SECRETS_CLEANUP_ACTION_PLAN.md"
    echo "  - Cleanup Guide: docs/2_how-to/secure/Repository_Secrets_Cleanup.md"
    echo ""
    echo -e "${YELLOW}⚠️  CRITICAL: All old passwords are now INVALID. Update all systems.${NC}"
}

# Main execution
main() {
    banner
    check_prerequisites
    
    echo ""
    echo "This script will rotate the following secrets:"
    echo "  1. HF_TOKEN (manual)"
    echo "  2. REDIS_PASSWORD (automated)"
    echo "  3. N8N_DB_PASSWORD (automated)"
    echo "  4. N8N_BASIC_AUTH_PASSWORD (automated)"
    echo ""
    
    if [[ "$DRY_RUN" == false ]]; then
        confirm "Proceed with secrets rotation?"
    fi
    
    rotate_hf_token
    rotate_redis
    rotate_n8n_db
    rotate_n8n_auth
    
    summary
}

# Run main
main
