#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-or-later
# Fluxibri Environment Validation & Setup Script
# 
# PURPOSE: Validate and prepare .env configuration before running quickstart
# 
# USAGE:
#   ./scripts/validate_env.sh                    # Check current setup
#   ./scripts/validate_env.sh --init             # Initialize .env if missing
#   ./scripts/validate_env.sh --fix              # Fix detected issues
#   ./scripts/validate_env.sh --help             # Show this help
#
# EXIT CODES:
#   0 = All checks passed, ready to build
#   1 = Validation failed, user action required
#   2 = Fatal error (missing files, permission denied, etc.)

set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/.." && pwd)"
cd "$repo_root"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
BOLD='\033[1m'
NC='\033[0m' # No Color

# Script state
MODE="check"  # check|init|fix
FAILED=0
WARNINGS=0
HINTS=()

# Configuration
REQUIRED_VARS=(
    "REDIS_URL"
    "REDIS_HOST"
    "ORCHESTRATOR_HOST"
    "ORCHESTRATOR_GRPC_PORT"
    "ORCHESTRATOR_ADDR"
    "STREAM_STOP_SEQUENCES"
    "NODE_REGISTRY_BACKEND"
    "MODEL_CACHE"
    "SMALL_MODEL_PATH"
    "MICRO_MODEL_PATH"
    "BIG_MODEL_PATH"
    "FLUXIBRI_BACKEND"
    "HF_TOKEN"
)

# Parse command-line arguments
parse_args() {
    for arg in "$@"; do
        case "$arg" in
            --init)   MODE="init" ;;
            --fix)    MODE="fix" ;;
            --help)   show_help; exit 0 ;;
            *)        echo "Unknown option: $arg"; show_help; exit 2 ;;
        esac
    done
}

show_help() {
    cat << 'EOF'
╔════════════════════════════════════════════════════════════════════╗
║  Fluxibri Environment Validation & Setup Script                   ║
╚════════════════════════════════════════════════════════════════════╝

USAGE:
  ./scripts/validate_env.sh [OPTIONS]

OPTIONS:
  --init              Initialize .env if missing (copy from .env.example)
  --fix               Attempt to fix detected issues automatically
  --help              Show this help message

EXAMPLES:

  # 1. First time setup (creates .env if missing)
  ./scripts/validate_env.sh --init
  
  # 2. Check current environment
  ./scripts/validate_env.sh
  
  # 3. Fix detected issues
  ./scripts/validate_env.sh --fix

EXIT CODES:
  0 = All checks passed ✅
  1 = Validation failed (user action required) ⚠️
  2 = Fatal error (missing files, permissions, etc.) ❌

WHAT THIS SCRIPT CHECKS:

  ✓ .env file exists
  ✓ All required variables are defined
  ✓ Variable values are not placeholders
  ✓ HF_TOKEN is set and non-empty
  ✓ Paths are valid and accessible
  ✓ Port numbers are valid (1-65535)
  ✓ URLs are properly formatted
  ✓ Directory structure exists

CONFIGURATION FILES:

  .env          - Primary configuration (team defaults, tracked in git)
  .env.local    - Machine overrides (gitignored, optional)
  .env.example  - Reference template

CONFIGURATION HIERARCHY:

  1. Process environment variables (highest priority)
  2. .env.local (machine-specific overrides)
  3. .env (team defaults) ← This script validates here
  4. Code defaults (lowest priority)

FOR MORE INFORMATION:

  - Quick Start: SETUP.md
  - Configuration Guide: docs/technical/guides/Environment.md
  - Troubleshooting: docs/technical/guides/Troubleshooting.md

EOF
}

# Logging functions
log_info() {
    echo -e "${BLUE}ℹ️${NC}  $*"
}

log_success() {
    echo -e "${GREEN}✅${NC} $*"
}

log_warn() {
    echo -e "${YELLOW}⚠️${NC}  $*"
    WARNINGS=$((WARNINGS + 1))
}

log_error() {
    echo -e "${RED}❌${NC} $*"
    FAILED=$((FAILED + 1))
}

log_fatal() {
    echo -e "${RED}🚨${NC} FATAL: $*" >&2
    exit 2
}

add_hint() {
    HINTS+=("  💡 $*")
}

print_hints() {
    if [ ${#HINTS[@]} -gt 0 ]; then
        echo ""
        echo "💡 HINTS:"
        for hint in "${HINTS[@]}"; do
            echo "$hint"
        done
    fi
}

# Check if .env files exist
check_env_exists() {
    log_info "Checking environment files..."
    
    if [ ! -f ".env" ]; then
        if [ ! -f ".env.example" ]; then
            log_fatal ".env.example not found (corrupted repo?)"
        fi
        
        if [ "$MODE" = "init" ]; then
            log_info "Creating .env from .env.example..."
            cp .env.example .env
            log_success ".env created"
            return 0
        else
            log_error ".env file not found"
            add_hint "Run: ./scripts/validate_env.sh --init"
            return 1
        fi
    fi
    
    log_success ".env file exists"
    return 0
}

# Load .env file into associative array
load_env() {
    declare -gA ENV_VARS
    local key value
    
    while IFS='=' read -r key value; do
        # Skip comments and empty lines
        [[ "$key" =~ ^[[:space:]]*# ]] && continue
        [[ -z "$key" ]] && continue
        
        # Remove leading/trailing whitespace
        key=$(echo "$key" | xargs)
        value=$(echo "$value" | xargs)
        
        # Remove quotes if present
        value="${value%\"}"
        value="${value#\"}"
        value="${value%\'}"
        value="${value#\'}"
        
        ENV_VARS["$key"]="$value"
    done < .env
}

# Expand variables in value (e.g., $HOME, ${MODEL_CACHE})
expand_value() {
    local value="$1"
    local expanded=0
    
    # Expand $HOME
    value="${value/\$HOME/$HOME}"
    value="${value//\~/$HOME}"
    
    # Expand other variables from ENV_VARS (multiple passes for nested vars)
    for pass in {1..5}; do  # Max 5 passes to resolve nested variables
        if [[ $value =~ \$\{([A-Z_][A-Z0-9_]*)\} ]]; then
            local var_name="${BASH_REMATCH[1]}"
            if [ -v "ENV_VARS[$var_name]" ]; then
                local var_value="${ENV_VARS[$var_name]}"
                value="${value//\$\{$var_name\}/$var_value}"
                expanded=1
            else
                break
            fi
        else
            break
        fi
    done
    
    echo "$value"
}

# Check if variable exists and is not a placeholder
check_variable() {
    local var_name="$1"
    local allow_placeholder="${2:-false}"
    
    if [ -z "${ENV_VARS[$var_name]:-}" ]; then
        log_error "Variable not defined: $var_name"
        add_hint "Add to .env: $var_name=value"
        return 1
    fi
    
    local value="${ENV_VARS[$var_name]}"
    
    # Check for placeholder values
    if [[ "$value" =~ REPLACE_ME|your_token_here|placeholder|TODO|FIXME ]]; then
        if [ "$allow_placeholder" = "true" ]; then
            log_warn "Placeholder value: $var_name=$value"
            if [[ "$var_name" == *"TOKEN"* ]] || [[ "$var_name" == *"PASSWORD"* ]]; then
                add_hint "Set real value for $var_name (check https://huggingface.co/settings/tokens for HF_TOKEN)"
            fi
            return 1
        fi
    fi
    
    # Validate specific variables
    case "$var_name" in
        *_PORT | *_GRPC_PORT)
            if ! [[ "$value" =~ ^[0-9]+$ ]] || [ "$value" -lt 1 ] || [ "$value" -gt 65535 ]; then
                log_error "Invalid port number: $var_name=$value (must be 1-65535)"
                return 1
            fi
            ;;
        *_URL)
            if ! [[ "$value" =~ ^(redis|http|https|grpc)://.+ ]]; then
                log_error "Invalid URL format: $var_name=$value"
                add_hint "URL should start with protocol (redis://, http://, etc.)"
                return 1
            fi
            ;;
        *_PATH | *_CACHE)
            local expanded=$(expand_value "$value")
            # Allow variables that reference other variables
            if [[ "$value" =~ \$\{[A-Z_] ]]; then
                # Variables referencing other vars are OK for now
                return 0
            fi
            # Don't check if it exists for first run, just that it looks like a path
            if ! [[ "$expanded" =~ ^/ ]] && ! [[ "$expanded" =~ ^\. ]] && ! [[ "$expanded" =~ ^\$ ]]; then
                log_error "Invalid path format: $var_name=$value"
                add_hint "Paths should start with /, ~, or . (use \$HOME for home directory)"
                return 1
            fi
            ;;
    esac
    
    return 0
}

# Check all required variables
check_required_variables() {
    log_info "Checking required variables..."
    echo ""
    
    local failed_checks=0
    
    for var in "${REQUIRED_VARS[@]}"; do
        if check_variable "$var" true; then
            echo -e "${GREEN}  ✓${NC} $var"
        else
            failed_checks=$((failed_checks + 1))
        fi
    done
    
    if [ $failed_checks -eq 0 ]; then
        log_success "All required variables present and valid"
        return 0
    else
        log_error "$failed_checks required variable(s) have issues"
        return 1
    fi
}

# Check HuggingFace token specifically
check_hf_token() {
    log_info "Checking Hugging Face token..."
    
    local token="${ENV_VARS[HF_TOKEN]:-}"
    
    if [ -z "$token" ] || [[ "$token" == "hf_your_token_here" ]]; then
        log_warn "HF_TOKEN is not set or is a placeholder"
        add_hint "Get a token: https://huggingface.co/settings/tokens"
        add_hint "Set in .env.local: echo 'HF_TOKEN=hf_...' >> .env.local"
        return 1
    fi
    
    if ! [[ "$token" =~ ^hf_ ]]; then
        log_warn "HF_TOKEN doesn't look like a valid Hugging Face token (should start with 'hf_')"
        return 1
    fi
    
    log_success "HF_TOKEN appears valid"
    return 0
}

# Check directory structure
check_directories() {
    log_info "Checking directory structure..."
    echo ""
    
    local dirs_to_check=(
        "scripts"
        "cmd/fluxibri"
        "pkg"
        "deploy/compose"
        "docs"
    )
    
    local failed=0
    for dir in "${dirs_to_check[@]}"; do
        if [ -d "$dir" ]; then
            echo -e "${GREEN}  ✓${NC} $dir/"
        else
            log_error "Missing directory: $dir"
            failed=$((failed + 1))
        fi
    done
    
    if [ $failed -eq 0 ]; then
        log_success "All required directories present"
        return 0
    else
        return 1
    fi
}

# Check if model cache directory is writable
check_model_cache() {
    log_info "Checking model cache directory..."
    
    local cache_path="${ENV_VARS[MODEL_CACHE]:-}"
    local expanded=$(expand_value "$cache_path")
    
    if [ -z "$expanded" ]; then
        log_error "MODEL_CACHE is not set"
        return 1
    fi
    
    if [ ! -d "$expanded" ]; then
        if [ "$MODE" = "fix" ] || [ "$MODE" = "init" ]; then
            log_info "Creating model cache directory: $expanded"
            mkdir -p "$expanded" || {
                log_error "Cannot create model cache directory (permission denied): $expanded"
                return 1
            }
        else
            log_warn "Model cache directory doesn't exist: $expanded"
            add_hint "Run: ./scripts/validate_env.sh --fix"
            return 1
        fi
    fi
    
    if [ ! -w "$expanded" ]; then
        log_error "Model cache directory is not writable: $expanded"
        add_hint "Check permissions: chmod u+w '$expanded'"
        return 1
    fi
    
    log_success "Model cache directory: $expanded"
    return 0
}

# Check Docker and required tools
check_tools() {
    log_info "Checking required tools..."
    echo ""
    
    local tools=(
        "docker:Docker (container runtime)"
        "docker-compose:Docker Compose (container orchestration)"
        "go:Go (build tools)"
        "git:Git (version control)"
    )
    
    local missing=0
    for tool_spec in "${tools[@]}"; do
        local cmd="${tool_spec%%:*}"
        local label="${tool_spec##*:}"
        
        if [[ "$cmd" == "docker-compose" ]]; then
            if command -v docker-compose &> /dev/null; then
                local version=$(docker-compose --version 2>&1 | head -1)
                echo -e "${GREEN}  ✓${NC} $label: $version"
            elif docker compose version &> /dev/null; then
                local version=$(docker compose version 2>&1 | head -1)
                echo -e "${GREEN}  ✓${NC} $label: $version"
            else
                log_warn "Missing: $label (install docker-compose-plugin or ensure Docker Desktop provides 'docker compose')"
                missing=$((missing + 1))
            fi
        elif command -v "$cmd" &> /dev/null; then
            local version=$($cmd --version 2>&1 | head -1)
            echo -e "${GREEN}  ✓${NC} $label: $version"
        else
            log_warn "Missing: $label (command: $cmd)"
            missing=$((missing + 1))
        fi
    done
    
    if [ $missing -gt 0 ]; then
        add_hint "Install missing tools (system-specific, see SETUP.md)"
        return 1
    fi
    
    log_success "All required tools present"
    return 0
}

# Perform all validations
run_validation() {
    echo ""
    echo "╔════════════════════════════════════════════════════════════════════╗"
    echo "║  Fluxibri Environment Validation                                  ║"
    echo "╚════════════════════════════════════════════════════════════════════╝"
    echo ""
    
    local validation_failed=0
    
    # Step 1: Check .env exists
    if ! check_env_exists; then
        validation_failed=1
    fi
    
    echo ""
    
    # Step 2: Load .env (required for subsequent checks)
    if [ ! -f ".env" ]; then
        log_fatal ".env file missing and cannot be created"
    fi
    load_env
    
    # Step 3: Check required variables
    if ! check_required_variables; then
        validation_failed=1
    fi
    
    echo ""
    
    # Step 4: Check HF token
    if ! check_hf_token; then
        validation_failed=1
    fi
    
    echo ""
    
    # Step 5: Check directories
    if ! check_directories; then
        validation_failed=1
    fi
    
    echo ""
    
    # Step 6: Check model cache
    if ! check_model_cache; then
        validation_failed=1
    fi
    
    echo ""
    
    # Step 7: Check tools (warning, not fatal)
    check_tools
    
    echo ""
    echo "╔════════════════════════════════════════════════════════════════════╗"
    
    if [ $FAILED -eq 0 ]; then
        echo -e "║  ${GREEN}✅ All checks passed!${NC}                                          ║"
    else
        echo -e "║  ${RED}❌ Validation failed with $FAILED error(s)${NC}                      ║"
    fi
    
    if [ $WARNINGS -gt 0 ]; then
        echo -e "║  ${YELLOW}⚠️  $WARNINGS warning(s)${NC}                                               ║"
    fi
    
    echo "╚════════════════════════════════════════════════════════════════════╝"
    
    print_hints
    
    echo ""
    
    if [ $FAILED -gt 0 ]; then
        echo "📋 NEXT STEPS:"
        echo ""
        if [ "$MODE" = "check" ]; then
            echo "  1. Review errors above"
            echo "  2. Edit .env or .env.local"
            echo "  3. Run again: ./scripts/validate_env.sh"
            echo ""
            echo "  Or auto-fix simple issues:"
            echo "    ./scripts/validate_env.sh --fix"
        fi
        return 1
    fi
    
    return 0
}

# Main entry point
main() {
    parse_args "$@"
    
    case "$MODE" in
        check)
            run_validation
            ;;
        init)
            log_info "Initializing .env configuration..."
            check_env_exists
            echo ""
            run_validation
            ;;
        fix)
            log_info "Attempting to fix configuration issues..."
            check_env_exists
            echo ""
            check_model_cache
            echo ""
            run_validation
            ;;
    esac
}

main "$@"
