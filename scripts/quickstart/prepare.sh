#!/usr/bin/env bash
# Quickstart prepare phase: load env, validate prerequisites, and surface
# missing dependencies without performing system installs.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"
# shellcheck disable=SC1091
source "$script_dir/common.sh"
# shellcheck disable=SC1091
source "$script_dir/viper_bridge.sh"

# ══════════════════════════════════════════════════════════════════════════════
# Environment Validation (CRITICAL - runs first before any other work)
# ══════════════════════════════════════════════════════════════════════════════
# Validate .env configuration before proceeding with preparation
# This catches missing variables early and provides actionable hints
# ══════════════════════════════════════════════════════════════════════════════

validate_env_check() {
    # Run environment validation script if it exists
    if [[ -x "$repo_root/scripts/validate_env.sh" ]]; then
        flux_log_info "Validating environment configuration..."
        if ! "$repo_root/scripts/validate_env.sh"; then
            flux_log_warn "Environment validation found issues (non-critical for prepare phase)"
            flux_log_info "Run './scripts/validate_env.sh --fix' to auto-fix simple issues"
        fi
    fi
}

# Guard for optional debug logging (common.sh may not have flux_log_debug)
if ! command -v flux_log_debug >/dev/null 2>&1; then
  flux_log_debug() {
    # Silent debug logging when function not available
    return 0
  }
fi

force=0
skip_checks=0
skip_voice=${QUICKSTART_SKIP_VOICE:-0}
with_install=${QUICKSTART_WITH_INSTALL:-1}
skip_models=0

# Enhanced preflight checks - validate prerequisites before doing any work
quickstart_preflight() {
  validate_env_check
  
  flux_log_info "🔍 Running preflight checks..."
  local missing=()
  local warnings=()
  local errors=()
  
  # Critical commands required for quickstart
  local required_commands=(go docker git curl jq)
  for cmd in "${required_commands[@]}"; do
    if ! command -v "$cmd" >/dev/null 2>&1; then
      missing+=("$cmd")
    fi
  done

  if ! command -v docker-compose >/dev/null 2>&1 && ! docker compose version >/dev/null 2>&1; then
    missing+=("docker-compose-plugin")
  fi
  
  # Docker daemon status (critical)
  if command -v docker >/dev/null 2>&1; then
    if ! docker info >/dev/null 2>&1; then
      errors+=("Docker daemon not running (try: sudo systemctl start docker)")
    fi
  fi
  
  # Go version check (minimum Go 1.21)
  if command -v go >/dev/null 2>&1; then
    local go_version
    go_version=$(go version | awk '{print $3}' | sed 's/go//')
    local major minor
    IFS='.' read -r major minor _ <<< "$go_version"
    if (( major < 1 || (major == 1 && minor < 21) )); then
      warnings+=("Go ${go_version} detected (minimum recommended: 1.21)")
    fi
  fi
  
  # Registry reachability (warning only, we'll try to start it)
  local registry
  registry=$(qs_viper_registry 2>/dev/null || echo "localhost:5000")
  if ! curl -sf "http://${registry}/v2/_catalog" >/dev/null 2>&1; then
    warnings+=("Registry ${registry} not reachable (will attempt to start during deploy)")
  fi
  
  # Git repository check
  if [[ ! -d .git ]]; then
    errors+=("Not in a git repository (TAG detection will fail)")
  fi
  
  # Report findings
  if (( ${#missing[@]} > 0 )); then
    flux_log_error "❌ Missing required commands: ${missing[*]}"
    flux_log_info "   Install with: sudo apt install -y ${missing[*]}"
    return 1
  fi
  
  if (( ${#errors[@]} > 0 )); then
    for error in "${errors[@]}"; do
      flux_log_error "❌ ${error}"
    done
    return 1
  fi
  
  if (( ${#warnings[@]} > 0 )); then
    for warn in "${warnings[@]}"; do
      flux_log_warn "⚠️  ${warn}"
    done
  fi
  
  flux_log_success "✅ Preflight checks passed"
  return 0
}

usage() {
  cat <<'EOF'
Usage: prepare.sh [--force] [--skip-checks] [--skip-voice] [--with-install] [--no-install] [--skip-models]

Validates the local environment for Fluxibri and installs missing dependencies by default.
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --force)
      force=1
      ;;
    --skip-checks)
      skip_checks=1
      ;;
    --skip-voice)
      skip_voice=1
      ;;
    --with-install)
      with_install=1
      ;;
    --no-install)
      with_install=0
      ;;
    --skip-models)
      skip_models=1
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      flux_die "Unknown prepare option: $1"
      ;;
  esac
  shift
done

phase_id="prepare"
phase_label="Prepare environment"
qs_phase_start "$phase_id" "$phase_label"

repo_root="$(qs_repo_root)"
cd "$repo_root"

# Prefetch common config values (parallel pre-load for speed)
qs_viper_prefetch

# Run preflight checks first (fail fast on missing prerequisites)
if ! quickstart_preflight; then
  flux_die "Preflight checks failed - fix errors above before continuing"
fi

flux_load_dotenv .env
flux_load_dotenv .env.local

if [[ ! -f .env ]] && [[ -f .env.example ]]; then
  flux_log_info "Copying .env.example to .env"
  cp .env.example .env
  # Reload .env after copying to ensure variables are available
  flux_load_dotenv .env
fi

touch .env.local

# ══════════════════════════════════════════════════════════════════════════════
# Backend Configuration (Updated 2025-10-21 for Multi-Backend Architecture)
# ══════════════════════════════════════════════════════════════════════════════
# Set LocalAI as default backend (replaced old llama.cpp-only assumption)
# Users can override in .env.local: FLUXIBRI_BACKEND=ollama or FLUXIBRI_BACKEND=llama.cpp
# ══════════════════════════════════════════════════════════════════════════════
if ! grep -q '^FLUXIBRI_BACKEND=' .env.local; then
  echo 'FLUXIBRI_BACKEND=localai' >> .env.local
  flux_log_info "Set FLUXIBRI_BACKEND=localai (default for multi-backend architecture)"
fi

# Helper function to write/update env vars in .env.local
# Used by Docker config functions below
# IMPORTANT: Values are written WITHOUT quotes (Docker Compose .env format)
ensure_env_local_var() {
  local key="$1" val="$2"
  [[ -z "$key" || -z "$val" ]] && return 0

  # Strip quotes from value if present (Docker Compose .env files don't use quotes)
  val="${val%\"}"  # Remove trailing quote
  val="${val#\"}"  # Remove leading quote

  if grep -q "^${key}=" .env.local 2>/dev/null; then
    sed -i.bak "s|^${key}=.*|${key}=${val}|" .env.local || true
    rm -f .env.local.bak 2>/dev/null || true
  else
    printf '%s=%s\n' "$key" "$val" >> .env.local
  fi
  export "$key=$val"
}

generate_random_secret() {
  local length="${1:-32}"
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -base64 $((length * 2)) | tr -d '+/=' | cut -c1-"${length}"
  elif command -v python3 >/dev/null 2>&1; then
    python3 - <<PYTHON
import secrets
import string
alphabet = string.ascii_letters + string.digits
print(''.join(secrets.choice(alphabet) for _ in range(${length})))
PYTHON
  else
    tr -dc 'A-Za-z0-9' </dev/urandom | head -c "${length}"
  fi
}

ensure_secret_var() {
  local key="$1"
  local length="${2:-32}"
  if grep -q "^${key}=" .env.local 2>/dev/null; then
    flux_log_debug "${key} already present in .env.local"
    return 0
  fi
  local secret
  secret="$(generate_random_secret "${length}")"
  printf '%s=%s\n' "$key" "$secret" >> .env.local
  flux_log_info "Generated ${key} in .env.local"
}

# Ensure TAG is set to current git commit hash (CRITICAL for Docker image resolution)
# Per AGENTS.md and CHANGELOG_docker_tagging_fix.md: Never use TAG=latest
ensure_docker_tag() {
  local current_tag
  current_tag=$(git rev-parse --short HEAD 2>/dev/null || echo "unknown")
  if [[ "$current_tag" == "unknown" ]]; then
    flux_log_warn "Could not determine git commit hash; TAG will remain unset"
    return 1
  fi
  
  # Check for uncommitted changes (CRITICAL for development workflow)
  # Prevents stale code in Docker images when developer forgets to commit
  if [[ -n "$(git status --porcelain 2>/dev/null)" ]]; then
    flux_log_warn "⚠️  Uncommitted changes detected in working directory"
    flux_log_warn "    Code changes won't be reflected in Docker images with TAG=${current_tag}"
    flux_log_warn "    Images will contain code from commit ${current_tag}, not current working directory"
    
    if [[ "${QUICKSTART_ALLOW_DIRTY:-0}" != "1" ]]; then
      flux_log_error "❌ Cannot proceed with uncommitted changes in development mode"
      flux_log_error ""
      flux_log_info "📋 Solutions:"
      flux_log_info "  1. Commit changes:     git add -A && git commit -m 'WIP: description'"
      flux_log_info "  2. Stash changes:      git stash"
      flux_log_info "  3. Override (unsafe):  export QUICKSTART_ALLOW_DIRTY=1 before running"
      flux_log_error ""
      flux_log_info "💡 Why this matters:"
      flux_log_info "   Docker images are tagged with git commit hash (${current_tag})"
      flux_log_info "   If you have uncommitted changes, the images won't contain your new code"
      flux_log_info "   This leads to confusing bugs where your changes don't appear in running containers"
      return 1
    else
      flux_log_warn "    ⚡ Proceeding anyway (QUICKSTART_ALLOW_DIRTY=1)"
      flux_log_warn "    Docker images may not reflect working directory state"
      # Append -dirty suffix to TAG for visibility in logs/containers
      current_tag="${current_tag}-dirty"
      flux_log_warn "    TAG modified to: ${current_tag}"
    fi
  fi
  
  # CRITICAL: Expand TAG=auto in .env to actual git hash
  # Per AGENTS.md: TAG auto-derives from git for reproducibility
  # Docker Compose reads .env by default, so we expand TAG=auto there (not .env.local)
  # This is DRY: single source (.env) that both Docker Compose and scripts read
  
  # Clean up any hardcoded TAG in .env.local (migration safety from old approach)
  if grep -q '^TAG=' .env.local 2>/dev/null; then
    flux_log_warn "Removing hardcoded TAG from .env.local (TAG now managed in .env)"
    sed -i.bak '/^TAG=/d' .env.local || true
    rm -f .env.local.bak 2>/dev/null || true
  fi
  
  # Expand TAG=auto in .env to actual git hash (DRY approach)
  if grep -q '^TAG=auto' .env 2>/dev/null; then
    # Use in-place sed with backup for safety
    if [[ "$OSTYPE" == "darwin"* ]]; then
      sed -i.bak "s/^TAG=auto$/TAG=${current_tag}/" .env
    else
      sed -i.bak "s/^TAG=auto$/TAG=${current_tag}/" .env
    fi
    rm -f .env.bak 2>/dev/null || true
    flux_log_info "Expanded TAG=auto in .env to git commit: $current_tag"
  fi
  
  export TAG="$current_tag"
  flux_log_info "Docker TAG set to git commit: $current_tag"
}

# Ensure REGISTRY is set for local development
# Value comes from Viper configuration (via config_helper)
# Can be overridden in .env.local for production (ghcr.io, etc.)
ensure_docker_registry() {
  # Get registry from Viper (respects .env, .env.local, config.toml hierarchy)
  local registry
  registry="$(qs_viper_registry)"
  
  if ! grep -q '^REGISTRY=' .env.local 2>/dev/null; then
    printf 'REGISTRY=%s\n' "$registry" >> .env.local
    export REGISTRY="$registry"
    flux_log_info "Docker REGISTRY set to: $registry (from Viper config)"
  else
    # Already set in .env.local - respect that value
    export REGISTRY
    flux_log_info "Docker REGISTRY already configured: $REGISTRY"
  fi
}

ensure_n8n_secrets() {
  local db_user="${N8N_DB_USER:-n8n}"
  local auth_user="${N8N_BASIC_AUTH_USER:-fluxibri}"

  ensure_env_local_var N8N_DB_USER "$db_user"
  ensure_secret_var N8N_DB_PASSWORD 32
  ensure_env_local_var N8N_BASIC_AUTH_USER "$auth_user"
  ensure_secret_var N8N_BASIC_AUTH_PASSWORD 32
  ensure_secret_var N8N_ENCRYPTION_KEY 48
}

ensure_warp_embed_endpoint() {
  local default_endpoint="http://embed_server:8125"
  local current="${WARP_EMBED_ENDPOINT:-}"
  if [[ -n "$current" ]]; then
    return 0
  fi
  if grep -q '^WARP_EMBED_ENDPOINT=' .env.local 2>/dev/null; then
    current="$(grep '^WARP_EMBED_ENDPOINT=' .env.local | tail -n1 | cut -d'=' -f2-)"
    if [[ -n "$current" ]]; then
      export WARP_EMBED_ENDPOINT="$current"
      return 0
    fi
  fi
  printf 'WARP_EMBED_ENDPOINT=%s\n' "$default_endpoint" >> .env.local
  export WARP_EMBED_ENDPOINT="$default_endpoint"
  flux_log_info "WARP_EMBED_ENDPOINT not set; defaulting to $default_endpoint"
}

# DRY PRINCIPLE: Generate deploy/compose/.env.compose for docker-compose YAML interpolation
# This file is the single source of truth for ${VAR} substitution in docker-compose.yml
# New developers will have this auto-generated so they don't need to worry about it
ensure_env_compose() {
  local registry="${REGISTRY:-localhost:5000}"
  local tag="${TAG:-local}"
  local backend="${FLUXIBRI_BACKEND:-localai}"
  local warp_endpoint="${WARP_EMBED_ENDPOINT:-}"
  
  # Use the shared DRY helper: envcompose-helper (wraps pkg/envcompose)
  # This ensures prepare.sh and install_stack.go generate identical .env.compose files
  local envcompose_helper="./envcompose-helper"
  
  # Build envcompose-helper if needed
  if [[ ! -x "$envcompose_helper" ]]; then
    local go_bin
    go_bin="$(qs_go_bin)"
    # Build just this binary
    if ! "$go_bin" build -ldflags "-s -w" ./cmd/envcompose-helper; then
      flux_log_error "Failed to build envcompose-helper"
      return 1
    fi
  fi
  
  if "$envcompose_helper" \
    -registry "$registry" \
    -tag "$tag" \
    -backend "$backend" \
    -warp-endpoint "$warp_endpoint"; then
    flux_log_info "Generated deploy/compose/.env.compose for docker-compose interpolation"
  else
    flux_log_error "Failed to generate .env.compose using envcompose-helper"
    return 1
  fi
}

# Ensure MODEL_CACHE has expanded absolute path (no $HOME or shell variables)
# Docker Compose cannot handle unexpanded shell variables in volume mounts
ensure_model_cache_absolute() {
  # Read MODEL_CACHE from environment (already loaded and expanded by flux_load_dotenv)
  local model_cache="${MODEL_CACHE:-}"
  if [[ -z "$model_cache" ]]; then
    flux_log_warn "MODEL_CACHE not set in .env - skipping expansion"
    return 0
  fi
  
  # MODEL_CACHE is already expanded by bash when we sourced .env
  # But Docker Compose reads .env directly and can't expand $HOME
  # So we MUST write the expanded value to .env.local to override .env
  ensure_env_local_var MODEL_CACHE "$model_cache"
  flux_log_info "MODEL_CACHE set in .env.local: $model_cache"
  
  # Ensure directory exists
  if [[ ! -d "$model_cache" ]]; then
    mkdir -p "$model_cache" 2>/dev/null || flux_log_warn "Could not create MODEL_CACHE directory: $model_cache"
  fi
}

# Derive and set model paths based on MODEL_CACHE if not already configured
# This ensures end users don't need to manually configure all model paths
ensure_model_paths_from_cache() {
  local model_cache="${MODEL_CACHE:-}"
  if [[ -z "$model_cache" ]]; then
    return 0
  fi
  
  local wrote=0
  
  # Define model path mappings (variable -> relative path)
  declare -A path_mappings=(
    [PHI3_PATH]="${model_cache}/phi-3.5-mini-instruct"
    [MISTRAL_PATH]="${model_cache}/mistral-7b-instruct-v0.2"
    [MICRO_PATH]="${model_cache}/tinyllama-1.1b-chat"
    [SMALL_MODEL_PATH]="${model_cache}/phi-3.5-mini-instruct/Phi-3.5-mini-Instruct-Q4_K_M.gguf"
    [MICRO_MODEL_PATH]="${model_cache}/tinyllama-1.1b-chat/tinyllama-1.1b-chat-v1.0.Q4_K_M.gguf"
    [BIG_MODEL_PATH]="${model_cache}/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf"
  )
  
  # Set paths if not already in .env.local
  local var path
  for var in "${!path_mappings[@]}"; do
    path="${path_mappings[$var]}"
    if ! grep -q "^${var}=" .env.local 2>/dev/null; then
      printf '%s=%s\n' "$var" "$path" >> .env.local
      export "$var=$path"
      wrote=1
    fi
  done
  
  if (( wrote )); then
    flux_log_info "Derived model paths from MODEL_CACHE and added to .env.local"
  fi
}

# Ensure model paths are derived from MODEL_CACHE before any model operations
ensure_model_paths_from_cache

# Run Docker configuration setup
ensure_docker_tag
ensure_docker_registry
ensure_model_cache_absolute
ensure_n8n_secrets
ensure_warp_embed_endpoint
ensure_env_compose
# sync_env_local_to_compose removed - docker-compose reads from repo root directly

normalize_persist_model_paths() {
  # Persist absolute paths into .env.local when .env contains unexpanded /fluxibri-models prefixed entries
  local -a vars=(
    MODEL_CACHE
    PHI3_PATH
    MISTRAL_PATH
    MICRO_PATH
    LLAMA31_PATH
    QWEN25_PATH
    QWEN25_CODER_PATH
    DEEPSEEK_CODER_PATH
    GEMMA2_PATH
    SMALL_MODEL_PATH
    MICRO_MODEL_PATH
    BIG_MODEL_PATH
    LLAMA31_MODEL_PATH
    QWEN25_MODEL_PATH
    CODER_MODEL_PATH
    CODER_ALT_MODEL_PATH
    GEMMA2_MODEL_PATH
    ONNX_MODEL_PATH
  )
  local var val fixed
  local wrote=0
  for var in "${vars[@]}"; do
    val="${!var:-}"
    [[ -z "$val" ]] && continue
    # Some loaders treat "$HOME" as empty and yield "/fluxibri-models/..." — fix by prefixing $HOME
    if [[ "$val" == /fluxibri-models* ]]; then
      fixed="$HOME${val}"
      if ! grep -q "^${var}=" .env.local; then
        printf '%s=%s\n' "$var" "$fixed" >> .env.local
        wrote=1
      fi
    fi
  done
  if (( wrote )); then
    flux_log_info "Normalized model paths persisted to .env.local"
  fi
  return 0
}

sanitize_env_local_empty_overrides() {
  # Prevent empty overrides in .env.local from shadowing valid .env values for
  # critical model repo/path variables. If a line like VAR= exists in .env.local but
  # .env provides a non-empty default, drop the empty override so devstack/model
  # helpers work non-interactively.
  local -a keys=(
    MICRO_MODEL_REPO SMALL_MODEL_REPO BIG_MODEL_REPO LLAMA31_MODEL_REPO
    QWEN25_MODEL_REPO CODER_MODEL_REPO CODER_ALT_MODEL_REPO GEMMA2_MODEL_REPO
    ONNX_MODEL_REPO
    MICRO_MODEL_PATH SMALL_MODEL_PATH BIG_MODEL_PATH LLAMA31_MODEL_PATH
    QWEN25_MODEL_PATH CODER_MODEL_PATH CODER_ALT_MODEL_PATH GEMMA2_MODEL_PATH
    ONNX_MODEL_PATH
  )
  local key base has_empty=0 removed=()
  for key in "${keys[@]}"; do
    local base=""
    if base_line=$(grep -E "^${key}=" .env 2>/dev/null); then
      base="${base_line#${key}=}"
    fi
    if grep -q -E "^${key}=(\"\"|)$" .env.local 2>/dev/null; then
      if [[ -n "$base" ]]; then
        # Remove the empty override to let .env value apply
        # shellcheck disable=SC2016
        sed -i.bak -E "/^${key}=(\"\"|)$/d" .env.local || true
        # Ensure the current shell reflects the baseline value
        export "$key=$base"
        removed+=("$key")
        has_empty=1
      fi
    fi
  done
  if (( has_empty )); then
    flux_log_info "Removed empty overrides in .env.local for: ${removed[*]}"
  fi
}

# Export PyTorch Perceiver model to ONNX for latent reasoning
export_latent_model_onnx() {
  local latent_path="${LATENT_MODEL_PATH:-}"
  local latent_repo="${LATENT_MODEL_REPO:-deepmind/language-perceiver}"
  local export_enabled="${LATENT_MODEL_EXPORT_ENABLED:-1}"
  
  # Skip if export disabled
  if [[ "$export_enabled" != "1" ]]; then
    return 0
  fi
  
  # Skip if no latent model configured
  if [[ -z "$latent_path" ]]; then
    return 0
  fi
  
  local expanded="${latent_path/#\~/$HOME}"
  expanded="${expanded%/}"
  
  # Skip if ONNX model already exists
  if [[ -s "$expanded" ]]; then
    flux_log_debug "ONNX latent model exists: $expanded"
    return 0
  fi
  
  # Check if export script exists
  local export_script="$repo_root/scripts/export_perceiver_onnx.py"
  if [[ ! -x "$export_script" ]]; then
    flux_log_warn "PyTorch→ONNX export script not found: $export_script"
    flux_log_info "Using PerceiverLite CPU fallback (no ONNX model required)"
    return 0
  fi
  
  # Check if Python3 and PyTorch available
  if ! command -v python3 >/dev/null 2>&1; then
    flux_log_debug "python3 not found; skipping ONNX export (using PerceiverLite fallback)"
    return 0
  fi
  
  # Quick check for PyTorch availability
  if ! python3 -c "import torch" 2>/dev/null; then
    flux_log_debug "PyTorch not available; skipping ONNX export (using PerceiverLite fallback)"
    flux_log_info "Install PyTorch to enable ONNX export: pip install torch transformers onnx onnxruntime huggingface-hub"
    return 0
  fi
  
  # Run export
  flux_log_info "Exporting Perceiver model to ONNX (first-time setup, may take 2-3 minutes)..."
  local latent_size="${LATENT_MODEL_LATENT_SIZE:-32}"
  local vector_dim="${LATENT_MODEL_VECTOR_DIM:-256}"
  
  if "$export_script" \
      --repo "$latent_repo" \
      --output "$expanded" \
      --latent-size "$latent_size" \
      --vector-dim "$vector_dim" \
      --quantize \
      --validate; then
    flux_log_info "✅ ONNX latent model exported: $expanded"
    
    # Extract SHA256 from export output and update .env.local
    if [[ -f "$expanded" ]]; then
      local sha256
      sha256=$(sha256sum "$expanded" | awk '{print $1}')
      ensure_env_local_var LATENT_MODEL_SHA256 "$sha256"
      flux_log_info "SHA256 written to .env.local: $sha256"
    fi
  else
    flux_log_warn "ONNX export failed; system will use PerceiverLite CPU fallback"
    flux_log_info "Check dependencies: pip install torch transformers onnx onnxruntime huggingface-hub"
  fi
}

ensure_models_with_fluxibri() {
  if (( model_repo_defined == 0 )); then
    return 0
  fi
  flux_log_info "Running 'fluxibri model ensure' to validate local weights"
  if ! "${flux_cmd[@]}" model ensure; then
    flux_log_warn "'fluxibri model ensure' failed; the orchestrator will rescan models asynchronously at runtime."
    return 1
  fi
  return 0
}

# If HF_TOKEN is unset but the CLI has a cached token, persist it to .env.local
ensure_hf_token_env() {
  if [[ -z "${HF_TOKEN:-}" ]]; then
    local cache_token="$HOME/.cache/huggingface/token"
    if [[ -f "$cache_token" ]] && read -r _token <"$cache_token" && [[ -n "$_token" ]]; then
      if ! grep -q '^HF_TOKEN=' .env.local; then
        echo "HF_TOKEN=$_token" >> .env.local
        echo 'HUGGINGFACE_TOKEN=${HF_TOKEN}' >> .env.local
        flux_log_info "Cached Hugging Face token exported to .env.local"
        # shell session won't see it until reload; export for the remainder of this run
        export HF_TOKEN="$_token"
        export HUGGINGFACE_TOKEN="$_token"
      fi
    fi
  fi
}

# ══════════════════════════════════════════════════════════════════════════════
# LEGACY MIGRATION FUNCTION (Keep until 2026-Q1)
# ══════════════════════════════════════════════════════════════════════════════
# Migrates old TinyLlama model paths to new Gemma-2B defaults
# This function will be removed in 2026-Q1 after migration window closes
# See: scripts/archive/deprecated_2025_10_21/DEPRECATED.md
# ══════════════════════════════════════════════════════════════════════════════
migrate_legacy_model_paths() {
  local updated=0
  if [[ -f .env.local ]]; then
    if grep -q 'SMALL_MODEL_PATH=.*TinyLlama-1.1B-Chat-v1.0-GGUF' .env.local 2>/dev/null; then
      sed -i.bak '/^SMALL_MODEL_PATH=.*TinyLlama-1\.1B-Chat-v1\.0-GGUF/d' .env.local || true
      updated=1
    fi
    if grep -q 'SMALL_MODEL_REPO=.*TinyLlama' .env.local 2>/dev/null; then
      sed -i.bak '/^SMALL_MODEL_REPO=.*TinyLlama/d' .env.local || true
      updated=1
    fi
  fi
  if (( updated )); then
    flux_log_info "Removed legacy TinyLlama overrides from .env.local so new Gemma defaults apply"
  fi
}
# ══════════════════════════════════════════════════════════════════════════════

ensure_tls_bundle() {
  if [[ "${WORKER_INSECURE:-}" == "1" ]]; then
    return 0
  fi
  local tls_dir="${QUICKSTART_TLS_DIR:-certs}"
  local server_cert="${GRPC_CERT_FILE:-}"
  local server_key="${GRPC_KEY_FILE:-}"
  local ca_cert="${GRPC_CA_FILE:-${CA_CERT:-}}"
  local worker_cert="${TLS_CERT:-}"
  local worker_key="${TLS_KEY:-}"

  local have_server=0
  local have_worker=0
  if [[ -n "$server_cert" && -n "$server_key" && -f "${server_cert/#\~/$HOME}" && -f "${server_key/#\~/$HOME}" ]]; then
    have_server=1
  fi
  if [[ -n "$worker_cert" && -n "$worker_key" && -f "${worker_cert/#\~/$HOME}" && -f "${worker_key/#\~/$HOME}" ]]; then
    have_worker=1
  fi
  if [[ -n "$ca_cert" && ! -f "${ca_cert/#\~/$HOME}" ]]; then
    have_server=0
  fi

  local need_refresh=0
  if (( ! have_server )) || (( ! have_worker )); then
    need_refresh=1
  else
    local svc
    for svc in orchestrator retriever embed_server latentreasoner; do
      local cert_path="$tls_dir/${svc}.crt"
      local key_path="$tls_dir/${svc}.key"
      if [[ ! -f "$cert_path" || ! -f "$key_path" ]]; then
        need_refresh=1
        break
      fi
    done
  fi
  if (( ! need_refresh )); then
    return 0
  fi

  flux_log_info "TLS certificates missing; generating a local bundle in ${tls_dir}"
  if ! flux_run_step "Generating TLS bundle" bash "$repo_root/scripts/setup_tls.sh" "$tls_dir"; then
    flux_log_warn "TLS generation failed; set WORKER_INSECURE=1 to start without TLS or rerun after installing openssl"
    return 0
  fi

  ensure_env_local_var GRPC_CERT_FILE "$tls_dir/orchestrator.crt"
  ensure_env_local_var GRPC_KEY_FILE "$tls_dir/orchestrator.key"
  ensure_env_local_var GRPC_CA_FILE "$tls_dir/ca.crt"
  ensure_env_local_var CA_CERT "$tls_dir/ca.crt"
  ensure_env_local_var TLS_CERT "$tls_dir/worker.crt"
  ensure_env_local_var TLS_KEY "$tls_dir/worker.key"
  ensure_env_local_var EMBED_CA_FILE "$tls_dir/ca.crt"
  ensure_env_local_var EMBED_TLS_CERT "$tls_dir/worker.crt"
  ensure_env_local_var EMBED_TLS_KEY "$tls_dir/worker.key"
}

normalize_persist_model_paths
sanitize_env_local_empty_overrides
migrate_legacy_model_paths
ensure_tls_bundle
ensure_hf_token_env

warn_missing_redis_password() {
  # Warn when Redis has no password configured, as fresh clones often forget it.
  # The dev stack will start and tests will pass, but it is insecure.
  if [[ -z "${REDIS_PASSWORD:-}" ]]; then
    flux_log_warn "REDIS_PASSWORD is unset; local Redis will run without authentication. Set REDIS_PASSWORD in .env to secure your dev stack."
  fi
}

warn_missing_redis_password

install_packages() {
  local manager="$1"; shift || true
  local -a pkgs=("$@")
  (( ${#pkgs[@]} )) || return 0

  case "$manager" in
    apt)
      flux_log_info "Installing missing apt packages: ${pkgs[*]}"
      if command -v sudo >/dev/null 2>&1; then
        sudo apt-get update -qq
        sudo apt-get install -y "${pkgs[@]}"
      else
        apt-get update -qq
        apt-get install -y "${pkgs[@]}"
      fi
      ;;
    dnf)
      flux_log_info "Installing missing dnf packages: ${pkgs[*]}"
      if command -v sudo >/dev/null 2>&1; then
        sudo dnf install -y "${pkgs[@]}"
      else
        dnf install -y "${pkgs[@]}"
      fi
      ;;
    brew)
      flux_log_info "Installing missing Homebrew packages: ${pkgs[*]}"
      brew install "${pkgs[@]}"
      ;;
  esac
}

warn_missing_packages() {
  local manager="$1"; shift || true
  local -a pkgs=("$@")
  (( ${#pkgs[@]} )) || return 0
  case "$manager" in
    apt)
      flux_log_warn "Missing apt packages: ${pkgs[*]}"
      flux_log_info "Install with: sudo apt-get install -y ${pkgs[*]}"
      ;;
    dnf)
      flux_log_warn "Missing dnf packages: ${pkgs[*]}"
      flux_log_info "Install with: sudo dnf install -y ${pkgs[*]}"
      ;;
    brew)
      flux_log_warn "Missing Homebrew packages: ${pkgs[*]}"
      flux_log_info "Install with: brew install ${pkgs[*]}"
      ;;
  esac
}

append_missing_pkg() {
  local registry="$1"; shift
  local pkg="$1"
  [[ -n "$pkg" ]] || return 0
  local var="${registry}_pkgs"
  declare -n arr_ref="$var"
  for existing in "${arr_ref[@]}"; do
    [[ "$existing" == "$pkg" ]] && return 0
  done
  arr_ref+=("$pkg")
}

handle_missing_packages() {
  local manager="$1"
  local var="${manager}_pkgs"
  declare -n arr_ref="$var"
  (( ${#arr_ref[@]} )) || return 0

  case "$manager" in
    apt)
      command -v apt-get >/dev/null 2>&1 || return 0
      ;;
    dnf)
      command -v dnf >/dev/null 2>&1 || return 0
      ;;
    brew)
      command -v brew >/dev/null 2>&1 || return 0
      ;;
    *)
      return 0
      ;;
  esac

  if (( with_install )); then
    install_packages "$manager" "${arr_ref[@]}"
  else
    warn_missing_packages "$manager" "${arr_ref[@]}"
  fi
}

apt_pkgs=()
dnf_pkgs=()
brew_pkgs=()

ensure_command() {
  local raw_candidates="$1"
  local apt_pkg="$2"
  local dnf_pkg="$3"
  local brew_pkg="$4"
  shift 4 || true
  local explain="$*"

  IFS=' ' read -r -a candidates <<< "$raw_candidates"

  local found=0
  for cmd in "${candidates[@]}"; do
    [[ -z "$cmd" ]] && continue
    if command -v "$cmd" >/dev/null 2>&1; then
      found=1
      break
    fi
  done

  if (( found )); then
    return 0
  fi

  [[ -n "$apt_pkg" ]] && append_missing_pkg apt "$apt_pkg"
  [[ -n "$dnf_pkg" ]] && append_missing_pkg dnf "$dnf_pkg"
  [[ -n "$brew_pkg" ]] && append_missing_pkg brew "$brew_pkg"

  if [[ -n "$explain" ]]; then
    flux_log_warn "$explain"
  fi
  # Do not fail the prepare phase under set -e; missing commands are handled later
  # via handle_missing_packages, which will install or warn as configured.
  return 0
}

check_core_build_tooling() {
  # Go toolchain (install pinned toolchain when missing or too old)
  if (( with_install )); then
    if ! "$script_dir/../checks/check_go_version.sh" --strict >/dev/null 2>&1; then
      flux_run_step "Installing Go toolchain" "$repo_root/scripts/bootstrap/install_go_local.sh"
    fi
  fi

  ensure_command cmake cmake cmake cmake \
    "cmake missing – required to build third_party/llama.cpp"

  # C++ compiler: accept g++, clang++, or c++
  ensure_command "g++ clang++ c++" "build-essential" "gcc-c++" "llvm" \
    "C++ compiler missing – install g++/clang++ to build llama.cpp"

  ensure_command make build-essential make make \
    "make missing – required for native builds"
  ensure_command git git git git \
    "git missing – required to fetch submodules"
  ensure_command pkg-config pkg-config pkgconf-pkg-config pkg-config \
    "pkg-config missing – required to detect libcurl development headers"
  ensure_command ccache ccache ccache ccache \
    "ccache missing – install it to enable compiler caching for llama.cpp builds"
ensure_command openssl openssl openssl openssl \
    "openssl missing – required to generate TLS certificates"
  ensure_docker_compose
  ensure_command "redis-stack-server redis-server" "redis-stack-server" "redis" "redis" \
    "Redis binary missing – install redis-stack-server (preferred) or redis-server"
}

check_libcurl_headers() {
  if ! command -v pkg-config >/dev/null 2>&1; then
    return 0
  fi

  if pkg-config --exists libcurl; then
    return 0
  fi

  append_missing_pkg apt libcurl4-openssl-dev
  append_missing_pkg dnf libcurl-devel
  append_missing_pkg brew curl
  flux_log_warn "libcurl development headers missing – llama.cpp build will fail"
}

check_media_tooling() {
ensure_command ffmpeg ffmpeg ffmpeg ffmpeg \
    "ffmpeg missing – required for media tests and voice pipelines"
}

ensure_docker_compose() {
  if command -v docker-compose >/dev/null 2>&1; then
    return 0
  fi
  if docker compose version >/dev/null 2>&1; then
    return 0
  fi
  append_missing_pkg apt docker-compose-plugin
  append_missing_pkg dnf docker-compose
  append_missing_pkg brew docker-compose
  flux_log_warn "Docker Compose missing – install docker-compose-plugin (or ensure Docker Desktop provides 'docker compose')"
}

check_core_build_tooling
check_libcurl_headers
check_media_tooling

handle_missing_packages apt
handle_missing_packages dnf
handle_missing_packages brew

model_missing_vars=()
model_missing_paths=()
model_repo_defined=0
model_pairs=(
  "SMALL_MODEL_REPO:SMALL_MODEL_PATH"
  "MICRO_MODEL_REPO:MICRO_MODEL_PATH"
  "BIG_MODEL_REPO:BIG_MODEL_PATH"
  "LLAMA31_MODEL_REPO:LLAMA31_MODEL_PATH"
  "QWEN25_MODEL_REPO:QWEN25_MODEL_PATH"
  "CODER_MODEL_REPO:CODER_MODEL_PATH"
  "CODER_ALT_MODEL_REPO:CODER_ALT_MODEL_PATH"
  "GEMMA2_MODEL_REPO:GEMMA2_MODEL_PATH"
  "ONNX_MODEL_REPO:ONNX_MODEL_PATH"
  "LATENT_MODEL_REPO:LATENT_MODEL_PATH"
)

append_unique() {
  local -n ref="$1"
  local value="$2"
  for item in "${ref[@]}"; do
    [[ "$item" == "$value" ]] && return 0
  done
  ref+=("$value")
}

collect_model_requirements() {
  model_missing_vars=()
  model_missing_paths=()
  model_repo_defined=0
  local pairs=(
    "SMALL_MODEL_REPO:SMALL_MODEL_PATH"
    "MICRO_MODEL_REPO:MICRO_MODEL_PATH"
    "BIG_MODEL_REPO:BIG_MODEL_PATH"
    "LLAMA31_MODEL_REPO:LLAMA31_MODEL_PATH"
    "QWEN25_MODEL_REPO:QWEN25_MODEL_PATH"
    "CODER_MODEL_REPO:CODER_MODEL_PATH"
    "CODER_ALT_MODEL_REPO:CODER_ALT_MODEL_PATH"
    "GEMMA2_MODEL_REPO:GEMMA2_MODEL_PATH"
    "ONNX_MODEL_REPO:ONNX_MODEL_PATH"
    "LATENT_MODEL_REPO:LATENT_MODEL_PATH"
  )
  local entry repo_var path_var repo path expanded
  for entry in "${pairs[@]}"; do
    IFS=: read -r repo_var path_var <<< "$entry"
    repo="${!repo_var:-}"
    path="${!path_var:-}"
    if [[ -n "$repo" ]]; then
      model_repo_defined=1
    else
      append_unique model_missing_vars "$repo_var"
    fi
    if [[ -z "$path" ]]; then
      append_unique model_missing_vars "$path_var"
      continue
    fi
    expanded=${path/#\~/$HOME}
    expanded=${expanded%/}
    if [[ ! -f "$expanded" ]]; then
      append_unique model_missing_paths "$path_var:$expanded"
    fi
  done
  if [[ -z ${HF_TOKEN:-} ]]; then
    append_unique model_missing_vars "HF_TOKEN"
  fi
}

ensure_model_directories() {
  local entry dir
  for entry in "${model_missing_paths[@]}"; do
    dir="${entry#*:}"
    dir="${dir%/*}"
    [[ -n "$dir" ]] && flux_ensure_dir "$dir"
  done
}

report_model_gaps() {
  if (( ${#model_missing_vars[@]} )); then
    flux_log_warn "Missing model configuration: ${model_missing_vars[*]}"
  fi
  if (( ${#model_missing_paths[@]} )); then
    local entry var path
    for entry in "${model_missing_paths[@]}"; do
      var=${entry%%:*}
      path=${entry#*:}
      flux_log_warn "$var target '$path' missing"
    done
  fi
}

maybe_download_models() {
  local model_env_cmd
  model_env_cmd="${flux_cmd[*]} model env --download"
  collect_model_requirements
  if (( ${#model_missing_paths[@]} == 0 )); then
    report_model_gaps
    return
  fi
  if (( with_install == 0 )); then
    report_model_gaps
    flux_log_info "Run '${model_env_cmd}' (or rerun quickstart without '--no-install') to fetch weights."
    return
  fi
  if (( ${#model_missing_vars[@]} )); then
    local unresolved_repo=0
    for var in "${model_missing_vars[@]}"; do
      if [[ "$var" != *_PATH ]]; then
        unresolved_repo=1
        break
      fi
    done
    if (( unresolved_repo )); then
      report_model_gaps
      flux_log_warn "Model files cannot be downloaded automatically until the configuration above is resolved."
      return
    fi
  fi
  if (( model_repo_defined == 0 )); then
    report_model_gaps
    flux_log_warn "No model repositories configured; skipping download."
    return
  fi

  flux_log_info "Fetching configured models via fluxibri (env/Viper driven)"
  if ! "${flux_cmd[@]}" model env --download; then
    flux_log_warn "'${model_env_cmd}' failed; inspect logs above."
  fi
  collect_model_requirements
  
  # Export latent model to ONNX if PyTorch available (after model downloads)
  export_latent_model_onnx || true

  if (( ${#model_missing_paths[@]} )); then
    flux_log_warn "Some model files are still missing after download attempts; verify configuration or download manually with 'huggingface-cli download'."
  fi

  ensure_models_with_fluxibri || true

  report_model_gaps
}

# ══════════════════════════════════════════════════════════════════════════════
# LocalAI/Ollama Model Preparation (Added 2025-10-21)
# ══════════════════════════════════════════════════════════════════════════════

maybe_pull_localai_models() {
  if [[ "${LOCALAI_ENABLED:-0}" != "1" ]]; then
    return 0
  fi
  
  local model="${LOCALAI_MODEL:-phi-2}"
  
  flux_log_info "🔍 Checking LocalAI model configuration..."
  
  # LocalAI supports multiple model loading strategies:
  # 1. YAML configs in /models directory
  # 2. LOCALAI_STARTUP_MODEL env var (auto-download on startup)
  # 3. LOCALAI_EXTRA_ARGS for command-line model specification
  
  if [[ -n "${LOCALAI_STARTUP_MODEL:-}" ]]; then
    flux_log_info "  ✓ LocalAI configured with LOCALAI_STARTUP_MODEL=${LOCALAI_STARTUP_MODEL}"
    flux_log_info "    Model will be auto-downloaded on first container startup"
    return 0
  fi
  
  # Check if model directory exists and has configurations
  local model_dir="${MODEL_CACHE:-${HOME}/fluxibri-models}/localai"
  if [[ -d "$model_dir" ]] && compgen -G "${model_dir}/*.yaml" >/dev/null; then
    local count
    count=$(find "$model_dir" -name "*.yaml" | wc -l)
    flux_log_info "  ✓ Found ${count} LocalAI model config(s) in ${model_dir}"
    return 0
  fi
  
  # No explicit config found - warn and rely on defaults
  flux_log_warn "  ⚠️  No LocalAI model configuration detected"
  flux_log_info "     Models will be auto-downloaded when LocalAI container starts"
  flux_log_info "     Configure via: LOCALAI_STARTUP_MODEL=${model} in .env.local"
  flux_log_info "     Or place YAML configs in: ${model_dir}/"
}

maybe_pull_ollama_models() {
  if [[ "${OLLAMA_ENABLED:-0}" != "1" ]]; then
    return 0
  fi
  
  local model="${OLLAMA_MODEL:-llama3:8b}"
  
  flux_log_info "🔍 Checking Ollama model: ${model}..."
  
  # Check if ollama CLI is available on host
  if ! command -v ollama >/dev/null 2>&1; then
    flux_log_warn "  ⚠️  ollama CLI not available on host"
    flux_log_info "     Models must be pulled manually after container starts:"
    flux_log_info "     docker exec -it compose-ollama-1 ollama pull ${model}"
    return 0
  fi
  
  # Attempt to check if model exists
  if ollama list 2>/dev/null | grep -q "^${model}"; then
    flux_log_success "  ✅ Ollama model ${model} already present"
    return 0
  fi
  
  # Try to pull model if CLI available and connected
  if [[ $(( with_install )) -eq 1 ]]; then
    flux_log_info "  📥 Pulling Ollama model ${model} (this may take several minutes)..."
    if timeout 300 ollama pull "$model" 2>/dev/null; then
      flux_log_success "  ✅ Ollama model ${model} ready"
    else
      flux_log_warn "  ⚠️  Failed to pull ${model} (will retry when container starts)"
      flux_log_info "     Run manually: docker exec -it compose-ollama-1 ollama pull ${model}"
    fi
  else
    flux_log_info "  ⚠️  Model not found (install skipped with --no-install)"
    flux_log_info "     Pull manually: ollama pull ${model}"
  fi
}

validate_backend_registry() {
  local registry_file="${repo_root}/deploy/config/backends.yaml"
  
  flux_log_info "🔍 Validating backend registry..."
  
  # Ensure backends.yaml exists (copy from example if missing)
  if [[ ! -f "$registry_file" ]]; then
    flux_log_warn "  ⚠️  Backend registry not found: ${registry_file}"
    if [[ -f "${registry_file}.example" ]]; then
      flux_log_info "     Copying from backends.yaml.example..."
      cp "${registry_file}.example" "$registry_file"
      flux_log_success "  ✅ Backend registry initialized"
    else
      flux_log_error "  ❌ backends.yaml.example not found!"
      return 1
    fi
  fi
  
  # Validate YAML syntax if yq available
  if command -v yq >/dev/null 2>&1; then
    if ! yq eval '.' "$registry_file" >/dev/null 2>&1; then
      flux_log_error "  ❌ Invalid YAML syntax in ${registry_file}"
      flux_log_info "     Fix syntax errors or restore from backends.yaml.example"
      return 1
    fi
    flux_log_debug "  ✓ YAML syntax valid"
  fi
  
  # Check for required backend definitions based on enabled services
  local warnings=()
  
  if [[ "${LOCALAI_ENABLED:-0}" == "1" ]]; then
    if ! grep -q 'name:.*localai' "$registry_file"; then
      warnings+=("LocalAI enabled but no 'localai_*' backends found in registry")
    fi
  fi
  
  if [[ "${OLLAMA_ENABLED:-0}" == "1" ]]; then
    if ! grep -q 'name:.*ollama' "$registry_file"; then
      warnings+=("Ollama enabled but no 'ollama_*' backends found in registry")
    fi
  fi
  
  # Report warnings
  if (( ${#warnings[@]} > 0 )); then
    for warn in "${warnings[@]}"; do
      flux_log_warn "  ⚠️  ${warn}"
    done
    flux_log_info "     Check deploy/config/backends.yaml.example for reference"
  fi
  
  flux_log_success "✅ Backend registry validated"
}

qs_prepare_go_run_flux_cmd
go_run_flux_cmd=("${QS_GO_RUN_FLUX_CMD[@]}")

flux_cmd=("./fluxibri")
if [[ ! -x ./fluxibri ]]; then
  flux_cmd=("${go_run_flux_cmd[@]}")
fi

if (( skip_models == 0 )); then
  maybe_download_models
  # Pull LocalAI/Ollama models after llama.cpp models
  maybe_pull_localai_models
  maybe_pull_ollama_models
else
  flux_log_info "Skipping model downloads (--skip-models specified)"
  collect_model_requirements
  report_model_gaps
fi

# Validate backend registry after model preparation
validate_backend_registry || flux_log_warn "Backend registry validation failed (non-fatal)"

if (( skip_checks == 0 )); then
  if ! "${flux_cmd[@]}" check --strict -v; then
    status=$?
    if (( status == 139 )) && [[ "${flux_cmd[0]}" == "./fluxibri" ]]; then
      fallback_cmd="${go_run_flux_cmd[*]}"
      flux_log_warn "'fluxibri check --strict -v' crashed (signal 11). Falling back to a fresh '${fallback_cmd} check --strict -v'."
      if ! "${go_run_flux_cmd[@]}" check --strict -v; then
        if (( with_install )); then
          flux_log_info "Attempting to auto-install missing prerequisites via 'fluxibri install --yes' …"
          if ! "${go_run_flux_cmd[@]}" install --yes -v; then
            flux_log_warn "Automatic install failed. See above for errors and rerun './fluxibri install --yes' manually."
          fi
          # Re-run the strict check to confirm
          if ! "${go_run_flux_cmd[@]}" check --strict -v; then
            flux_log_warn "Prerequisite check still failing after install. You may need to restart your shell (docker group) or start Docker."
          else
            flux_log_info "Prerequisite check succeeded after install."
          fi
        else
          flux_log_warn "Prerequisite check reported issues. Run './fluxibri install --yes' or rerun quickstart without '--no-install' to address them."
        fi
      else
        flux_log_info "Prerequisite check succeeded via fallback run. Rebuild the CLI to refresh './fluxibri' before re-running quickstart."
      fi
    else
      if (( with_install )); then
        # Auto-install when strict check fails and installs are allowed
        flux_log_info "Attempting to auto-install missing prerequisites via './fluxibri install --yes' …"
        if ! "${flux_cmd[@]}" install --yes -v; then
          flux_log_warn "Automatic install failed. Inspect the log above and rerun './fluxibri install --yes' manually."
        fi
        if ! "${flux_cmd[@]}" check --strict -v; then
          flux_log_warn "Prerequisite check still failing after install. You may need to restart your shell (docker group) or start Docker."
        else
          flux_log_info "Prerequisite check succeeded after install."
        fi
      else
        flux_log_warn "Prerequisite check reported issues. Run './fluxibri install --yes' or rerun quickstart without '--no-install' to address them."
      fi
    fi
  fi
fi

check_memvid_packages() {
  local missing=()
  if command -v dpkg >/dev/null 2>&1 && command -v apt-get >/dev/null 2>&1; then
    local deb_pkgs=(libqrencode-dev libzbar-dev)
    for pkg in "${deb_pkgs[@]}"; do
      dpkg -s "$pkg" >/dev/null 2>&1 || missing+=("$pkg")
    done
    if (( with_install )) && (( ${#missing[@]} )); then
      install_packages apt "${missing[@]}"
    else
      warn_missing_packages apt "${missing[@]}"
    fi
  elif command -v dnf >/dev/null 2>&1; then
    local rpm_pkgs=(qrencode-devel zbar-devel)
    for pkg in "${rpm_pkgs[@]}"; do
      rpm -q "$pkg" >/dev/null 2>&1 || missing+=("$pkg")
    done
    if (( with_install )) && (( ${#missing[@]} )); then
      install_packages dnf "${missing[@]}"
    else
      warn_missing_packages dnf "${missing[@]}"
    fi
  elif command -v brew >/dev/null 2>&1; then
    local brew_pkgs=(qrencode zbar)
    for pkg in "${brew_pkgs[@]}"; do
      brew list --versions "$pkg" >/dev/null 2>&1 || missing+=("$pkg")
    done
    if (( with_install )) && (( ${#missing[@]} )); then
      install_packages brew "${missing[@]}"
    else
      warn_missing_packages brew "${missing[@]}"
    fi
  fi
}

check_webrtc_packages() {
  local missing=()
  if command -v dpkg >/dev/null 2>&1 && command -v apt-get >/dev/null 2>&1; then
    local deb_pkgs=(libopus0 libopus-dev)
    for pkg in "${deb_pkgs[@]}"; do
      dpkg -s "$pkg" >/dev/null 2>&1 || missing+=("$pkg")
    done
    if (( with_install )) && (( ${#missing[@]} )); then
      install_packages apt "${missing[@]}"
    else
      warn_missing_packages apt "${missing[@]}"
    fi
  elif command -v dnf >/dev/null 2>&1; then
    local rpm_pkgs=(opusfile opus-devel)
    for pkg in "${rpm_pkgs[@]}"; do
      rpm -q "$pkg" >/dev/null 2>&1 || missing+=("$pkg")
    done
    if (( with_install )) && (( ${#missing[@]} )); then
      install_packages dnf "${missing[@]}"
    else
      warn_missing_packages dnf "${missing[@]}"
    fi
  elif command -v brew >/dev/null 2>&1; then
    local brew_pkgs=(opus)
    for pkg in "${brew_pkgs[@]}"; do
      brew list --versions "$pkg" >/dev/null 2>&1 || missing+=("$pkg")
    done
    if (( with_install )) && (( ${#missing[@]} )); then
      install_packages brew "${missing[@]}"
    else
      warn_missing_packages brew "${missing[@]}"
    fi
  fi
}

check_memvid_packages

if [[ "${QUICKSTART_ENABLE_WEBRTC:-1}" == "1" ]]; then
  check_webrtc_packages
fi

if (( skip_voice == 0 )); then
  default_whisper_bin="$repo_root/local_tools/whisper/bin/whisper"
  default_whisper_model="$repo_root/local_tools/whisper/models/ggml-small.en-q5_1.bin"

  if [[ ( -z "${WHISPER_BIN:-}" || ! -x "${WHISPER_BIN:-}" ) && -x "$default_whisper_bin" ]]; then
    export WHISPER_BIN="$default_whisper_bin"
    ensure_env_local_var WHISPER_BIN "$default_whisper_bin"
    flux_log_info "WHISPER_BIN defaulted to repo-local Whisper Mini binary"
  fi

  if [[ ( -z "${WHISPER_MODEL_PATH:-}" || ! -f "${WHISPER_MODEL_PATH:-}" ) && -f "$default_whisper_model" ]]; then
    export WHISPER_MODEL_PATH="$default_whisper_model"
    ensure_env_local_var WHISPER_MODEL_PATH "$default_whisper_model"
    flux_log_info "WHISPER_MODEL_PATH defaulted to repo-local Whisper Mini model"
  fi

  if [[ -z "${WHISPER_BIN:-}" || ! -x "${WHISPER_BIN:-}" ]]; then
    flux_log_warn "WHISPER_BIN is unset or not executable. See docs/technical/guides/Whisper_Mini_Setup.md"
  fi
  if [[ -z "${WHISPER_MODEL_PATH:-}" || ! -f "${WHISPER_MODEL_PATH:-}" ]]; then
    flux_log_warn "WHISPER_MODEL_PATH is missing. Run scripts/bootstrap/setup_whisper_mini.sh or provide your own model."
  fi
fi

# ══════════════════════════════════════════════════════════════════════════════
# LocalAI/Ollama Backend Validation (Added 2025-10-21)
# ══════════════════════════════════════════════════════════════════════════════
validate_localai_ollama_backends() {
  flux_log_info "🔍 Validating LocalAI/Ollama backend configuration..."
  
  local warnings=()
  local backend="${FLUXIBRI_BACKEND:-llama.cpp}"
  
  # Check LocalAI configuration if enabled
  if [[ "${LOCALAI_ENABLED:-0}" == "1" || "$backend" == "localai" ]]; then
    local localai_url="${LOCALAI_URL:-http://localhost:8080}"
    local localai_model="${LOCALAI_MODEL:-phi-2}"
    
    if [[ -z "${LOCALAI_MODEL:-}" ]]; then
      warnings+=("LOCALAI_ENABLED=1 but LOCALAI_MODEL not set (default: phi-2)")
    fi
    
    flux_log_info "  ✓ LocalAI configured: ${localai_url} (model: ${localai_model})"
    flux_log_info "    Threads: ${LOCALAI_THREADS:-4}, Context: ${LOCALAI_CONTEXT_SIZE:-2048}, GPU layers: ${LOCALAI_GPU_LAYERS:-0}"
  fi
  
  # Check Ollama configuration if enabled
  if [[ "${OLLAMA_ENABLED:-0}" == "1" || "$backend" == "ollama" ]]; then
    local ollama_url="${OLLAMA_URL:-http://localhost:11434}"
    local ollama_model="${OLLAMA_MODEL:-llama3:8b}"
    
    if [[ -z "${OLLAMA_MODEL:-}" ]]; then
      warnings+=("OLLAMA_ENABLED=1 but OLLAMA_MODEL not set (default: llama3:8b)")
    fi
    
    flux_log_info "  ✓ Ollama configured: ${ollama_url} (model: ${ollama_model})"
  fi
  
  # Check worker backend mappings
  local pico_backend="${WORKER_PICO_BACKEND:-ollama}"
  local micro_backend="${WORKER_MICRO_BACKEND:-ollama}"
  local small_backend="${WORKER_SMALL_BACKEND:-localai}"
  local big_backend="${WORKER_BIG_BACKEND:-localai}"
  
  flux_log_info "  ✓ Worker tier mappings:"
  flux_log_info "    Pico:  ${pico_backend}"
  flux_log_info "    Micro: ${micro_backend}"
  flux_log_info "    Small: ${small_backend}"
  flux_log_info "    Big:   ${big_backend}"
  
  # Report warnings
  if (( ${#warnings[@]} > 0 )); then
    for warn in "${warnings[@]}"; do
      flux_log_warn "  ⚠️  ${warn}"
    done
  fi
  
  flux_log_success "✅ Backend configuration validated"
}

validate_localai_ollama_backends

qs_phase_complete "$phase_id" "$phase_label"
