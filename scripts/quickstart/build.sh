#!/usr/bin/env bash
# Quickstart build phase: compile required binaries when artefacts are stale.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/common.sh"
# shellcheck disable=SC1091
source "$script_dir/viper_bridge.sh"
# shellcheck disable=SC1091
source "$script_dir/../lib/build_helpers.sh"

qs_buildkit_config_file=""

qs_cleanup_buildkit_config() {
  if [[ -n "$qs_buildkit_config_file" && -f "$qs_buildkit_config_file" ]]; then
    rm -f "$qs_buildkit_config_file" 2>/dev/null || true
    qs_buildkit_config_file=""
  fi
}

trap 'qs_cleanup_buildkit_config' EXIT

qs_setup_buildkit_registry_mirror() {
  # Respect pre-set BuildKit config (caller may provide custom file)
  if [[ -n "${BUILDKITD_CONFIG:-}" ]]; then
    return 0
  fi

  local mirror="${DOCKERHUB_MIRROR:-${DOCKER_REGISTRY_MIRROR:-${QUICKSTART_REGISTRY_MIRROR:-}}}"
  if [[ -z "$mirror" ]]; then
    # Allow config override via Viper (future-proof)
    mirror="$(qs_viper_get "DOCKERHUB_MIRROR" 2>/dev/null || true)"
  fi
  if [[ -z "$mirror" ]]; then
    # Fall back to local registry when it points to loopback or LAN; common offline setup
    local reg
    reg="$(qs_viper_registry 2>/dev/null || echo "localhost:5000")"
    if [[ -n "$reg" ]]; then
      case "$reg" in
        localhost:*|127.*|10.*|192.168.*|172.1[6-9].*|172.2[0-9].*|172.3[0-1].*)
          mirror="$reg"
          ;;
      esac
    fi
  fi

  if [[ -z "$mirror" ]]; then
    return 0
  fi

  local url="$mirror"
  local scheme=""
  if [[ "$url" =~ ^https?:// ]]; then
    scheme="${url%%://*}"
  else
    scheme="http"
    url="http://$url"
  fi

  # Extract registry host (strip optional scheme/path)
  local host_part="$url"
  host_part="${host_part#*://}"
  host_part="${host_part%%/*}"

  if [[ -z "$host_part" ]]; then
    return 0
  fi

  local tmp
  tmp="$(mktemp)"
  {
    printf '[registry."docker.io"]\n'
    printf '  mirrors = ["%s"]\n' "$url"
    if [[ "$scheme" == "http" ]]; then
      printf '[registry."docker.io".tls]\n'
      printf '  insecure = true\n'
    fi
    printf '[registry."%s"]\n' "$host_part"
    if [[ "$scheme" == "http" ]]; then
      printf '  http = true\n'
      printf '  insecure = true\n'
    else
      printf '  http = false\n'
    fi
  } >"$tmp"

  export BUILDKITD_CONFIG="$tmp"
  qs_buildkit_config_file="$tmp"
  flux_log_info "Using Docker registry mirror for quickstart builds: $url"
  
  # Force builder recreation if config changed (ensures mirror takes effect)
  # The builder stores config at creation time, not at bake time
  if command -v docker >/dev/null 2>&1; then
    if docker buildx inspect llmbuilder >/dev/null 2>&1; then
      flux_log_info "Recreating builder to apply registry mirror config..."
      docker buildx rm llmbuilder 2>/dev/null || true
    fi
  fi
}

# Prepopulate local registry with required base images
qs_prepopulate_local_registry() {
  local registry="${1:-localhost:5000}"
  
  # Skip if registry is not local/LAN (external registries manage their own content)
  case "$registry" in
    localhost:*|127.*|10.*|192.168.*|172.1[6-9].*|172.2[0-9].*|172.3[0-1].*)
      # Local registry - proceed with population
      ;;
    *)
      # External registry - skip
      return 0
      ;;
  esac
  
  # Check if registry is reachable
  local host_port="$registry"
  if ! nc -z "${host_port%%:*}" "${host_port##*:}" 2>/dev/null; then
    flux_log_warn "Local registry ${registry} not reachable; start it with: docker compose -f docker-compose.registry.yml up -d"
    return 1
  fi
  
  flux_log_info "Prepopulating local registry ${registry} with base images..."
  
  # Required base images for Fluxibri builds
  local -a base_images=(
    "docker/dockerfile:1.4"
    "docker/dockerfile:1.6"
    "python:3.13-slim"
    "golang:1.25"
  )
  
  local failed=0
  local pulled=0
  for img in "${base_images[@]}"; do
    # Mirror path: store exactly as Docker Hub serves it
    # BuildKit expects docker.io/library/python -> localhost:5000/library/python
    # BUT the mirror config rewrites docker.io -> localhost:5000
    # So we need to preserve the full docker.io path structure
    local target="${registry}/${img}"
    
    # Quick check: does the image exist in registry already?
    if docker manifest inspect "${target}" >/dev/null 2>&1; then
      flux_log_info "  ✓ ${img} already in registry"
      continue
    fi
    
    # Strategy: Use local cache first, pull from Hub as fallback
    local need_pull=false
    if docker image inspect "${img}" >/dev/null 2>&1; then
      flux_log_info "  ✓ ${img} found in local Docker cache"
    else
      need_pull=true
      flux_log_info "  ↓ Pulling ${img} from Docker Hub..."
      
      # Try pull with retries (Docker Hub may be degraded)
      local max_attempts=3
      local attempt=1
      while (( attempt <= max_attempts )); do
        if timeout 60 docker pull "${img}" >/dev/null 2>&1; then
          flux_log_info "    ✓ Pull succeeded (attempt ${attempt}/${max_attempts})"
          ((pulled++))
          break
        else
          if (( attempt < max_attempts )); then
            local wait_time=$((attempt * 2))
            flux_log_warn "    ⏳ Attempt ${attempt}/${max_attempts} failed, retrying in ${wait_time}s..."
            sleep "$wait_time"
          else
            flux_log_warn "  ✗ Failed to pull ${img} after ${max_attempts} attempts (Docker Hub may be experiencing issues)"
            flux_log_warn "    Check https://www.dockerstatus.com/ for service status"
            failed=1
            continue 2  # Skip to next image
          fi
        fi
        ((attempt++))
      done
    fi
    
    # Tag for local registry
    docker tag "${img}" "${target}"
    
    # Push to local registry
    flux_log_info "  ↑ Pushing to ${target}..."
    if ! docker push "${target}" 2>/dev/null; then
      flux_log_warn "  ✗ Failed to push ${img} to local registry"
      failed=1
      continue
    fi
    
    flux_log_info "  ✓ ${img} → ${target}"
  done
  
  if (( failed )); then
    flux_log_warn "Some base images failed to populate; builds may fail if Docker Hub is unreachable"
    flux_log_warn "You can manually prepopulate with: docker pull <image> && docker tag <image> ${registry}/<image> && docker push ${registry}/<image>"
    return 1
  fi
  
  if (( pulled > 0 )); then
    flux_log_info "✅ Successfully pulled ${pulled} image(s) from Docker Hub"
  fi
  flux_log_info "✅ Local registry prepopulation complete (all ${#base_images[@]} base images available)"
  return 0
}

# SIMPLIFIED APPROACH: No registry mirroring/prepopulation needed for local development
# - Docker will cache base images (golang:1.25, python:3.13-slim) automatically
# - Local registry (localhost:5000) is ONLY for storing built Fluxibri images
# - BuildKit pulls base images from Docker Hub as needed (or uses Docker's cache)
#
# Advanced users can enable registry mirroring by setting DOCKERHUB_MIRROR env var
# (useful for air-gapped environments or when Docker Hub is slow/down)

if [[ "${ENABLE_DOCKERHUB_MIRROR:-0}" == "1" ]]; then
  flux_log_info "Setting up BuildKit registry mirror (ENABLE_DOCKERHUB_MIRROR=1)"
  qs_setup_buildkit_registry_mirror
else
  flux_log_info "⏭ Skipping registry mirror setup (using Docker Hub directly)"
  flux_log_info "   Base images will be pulled from Docker Hub and cached locally"
  flux_log_info "   Set ENABLE_DOCKERHUB_MIRROR=1 if you need offline/air-gapped builds"
fi

force=0
with_redis=0
skip_llama=0
skip_cli=0
skip_tidy=0
prebuild_all=0
install_prereqs=0
check_env=0
build_stack=0
skip_whisper=0

usage() {
  cat <<'EOF'
Usage: build.sh [options]

  --force           Rebuild all artefacts regardless of cache state
  --with-redis      Start Redis stack after builds complete
  --skip-llama      Skip llama.cpp static library checks
  --skip-cli        Skip rebuilding the fluxibri CLI
  --skip-go-mod     Skip 'go mod tidy' before builds
  --prebuild-all    Prebuild all artefacts even if cached
  --install-prereqs Install prerequisites after CLI build
  --check-env       Verify environment after CLI build
  --build-stack     Build stack images after CLI build
  --skip-whisper    Skip Whisper Mini setup (voice prerequisites)
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --force)
      force=1
      ;;
    --with-redis)
      with_redis=1
      ;;
    --skip-llama)
      skip_llama=1
      ;;
    --skip-cli)
      skip_cli=1
      ;;
    --skip-go-mod)
      skip_tidy=1
      ;;
    --prebuild-all)
      prebuild_all=1
      ;;
    --install-prereqs)
      install_prereqs=1
      ;;
    --check-env)
      check_env=1
      ;;
    --build-stack)
      build_stack=1
      ;;
    --skip-whisper)
      skip_whisper=1
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      flux_die "Unknown build option: $1"
      ;;
  esac
  shift
done

phase_id="build"
phase_label="Build artefacts"
qs_phase_start "$phase_id" "$phase_label"

repo_root="$(qs_repo_root)"
cd "$repo_root"

go_bin="$(qs_go_bin)"

if (( skip_tidy == 0 )); then
  flux_run_step "Running go mod tidy" "$go_bin" mod tidy
fi

arch="$($go_bin env GOARCH)"
libdir="third_party/llama.cpp/build/$arch"

# ARCHIVED (October 2025): CGO llama.cpp builds disabled by default
# Reason: LocalAI/Ollama HTTP backends replace CGO workers
# To re-enable: Set FLUXIBRI_BACKEND=llama.cpp in .env.local
# See: scripts/archive/deprecated_2025_10_21/cgo_workers/DEPRECATED_CGO_WORKERS.md
backend="${FLUXIBRI_BACKEND:-localai}"
if [[ "$backend" == "llama.cpp" ]]; then
  flux_log_info "CGO llama.cpp backend enabled (FLUXIBRI_BACKEND=llama.cpp)"
else
  flux_log_info "HTTP-only backend mode (FLUXIBRI_BACKEND=$backend) - skipping CGO llama.cpp builds"
  skip_llama=1
fi

validate_llama_env_file() {
  local file="$1"
  if [[ ! -s "$file" ]]; then
    flux_log_error "Generated llama_env.sh is empty"
    return 1
  fi
  if ! grep -q 'export CGO_CFLAGS="-I' "$file"; then
    flux_log_error "Generated llama_env.sh missing CGO_CFLAGS include paths"
    return 1
  fi
  if ! grep -q 'export CGO_CXXFLAGS="-I' "$file"; then
    flux_log_error "Generated llama_env.sh missing CGO_CXXFLAGS include paths"
    return 1
  fi
  if ! grep -q 'export CGO_LDFLAGS="-L' "$file"; then
    flux_log_error "Generated llama_env.sh missing CGO_LDFLAGS library paths"
    return 1
  fi
  return 0
}

if (( skip_llama == 0 )); then
  need_llama=$force
  (( prebuild_all )) && need_llama=1
  if (( need_llama == 0 )); then
    for lib in libllama.a libggml-cpu.a libggml.a libggml-base.a; do
      if [[ ! -f "$libdir/$lib" ]]; then
        need_llama=1
        break
      fi
    done
  fi

  if (( need_llama )); then
    args=(--arch "$arch")
    (( force )) && args+=(--force)
    setup_llama_script="$repo_root/scripts/setup_llama_cpp.sh"
    if [[ ! -f "$setup_llama_script" ]]; then
      setup_llama_script="$repo_root/scripts/bootstrap/setup_llama_cpp.sh"
    fi
    if [[ ! -f "$setup_llama_script" ]]; then
      flux_die "Missing setup_llama_cpp.sh; expected at scripts/bootstrap/setup_llama_cpp.sh"
    fi
    flux_run_step "Building llama.cpp" bash "$setup_llama_script" "${args[@]}"
  else
    qs_phase_skip "llama.cpp" "artifacts up to date"
  fi

  pkgdir="$libdir/install/lib/pkgconfig"
  if [[ -d "$pkgdir" ]]; then
    export PKG_CONFIG_PATH="$pkgdir${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}"
  fi

  mkdir -p local_env
  tmp_flags="$(mktemp)"
  if ! flux_run_step_sh "Generating llama CGO flags" "$go_bin run ./cmd/llama_flags > \"$tmp_flags\""; then
    rc=$?
    rm -f "$tmp_flags"
    exit "$rc"
  fi
  if ! validate_llama_env_file "$tmp_flags"; then
    flux_log_info "See docs/technical/guides/Troubleshooting.md for remediation steps"
    rm -f "$tmp_flags"
    exit 1
  fi
  if [[ -f config/env/llama_env.sh ]] && cmp -s "$tmp_flags" config/env/llama_env.sh; then
    rm "$tmp_flags"
    flux_log_info "↺ llama CGO flags unchanged"
  else
    mv "$tmp_flags" config/env/llama_env.sh
  fi
  # shellcheck disable=SC1091
  source config/env/llama_env.sh
  export CGO_CFLAGS_ALLOW='-f.*'
  export CGO_LDFLAGS_ALLOW='-f.*'

  if ! flux_run_step "Validating llama environment" scripts/checks/check_llama_env.sh; then
    flux_log_error "llama environment validation failed"
    exit 1
  fi

  # The validation step can rebuild llama.cpp and regenerate env flags; reload them.
  # shellcheck disable=SC1091
  source config/env/llama_env.sh
  export CGO_CFLAGS_ALLOW='-f.*'
  export CGO_LDFLAGS_ALLOW='-f.*'
  
  # ONNX Runtime installation (for ONNX backend support)
  # Check if ONNX Runtime 1.22.0+ is installed
  need_onnx=0
  onnx_version_file="/usr/local/lib/libonnxruntime.so.1.22.0"
  onnx_stamp_file="$repo_root/.cache/onnx_runtime_installed"
  
  if [[ ! -f "$onnx_version_file" ]]; then
    need_onnx=1
  elif (( prebuild_all )) && [[ ! -f "$onnx_stamp_file" ]]; then
    need_onnx=1
  fi
  
  if (( need_onnx )); then
    if [[ -x "$repo_root/scripts/install_onnxruntime.sh" ]]; then
      flux_log_info "📦 Installing ONNX Runtime 1.22.0 for ONNX backend support..."
      if flux_run_step "Installing ONNX Runtime" bash "$repo_root/scripts/install_onnxruntime.sh" 1.22.0; then
        # Create stamp file to track successful installation
        mkdir -p "$repo_root/.cache"
        echo "$(date -u +%Y-%m-%dT%H:%M:%SZ)" > "$onnx_stamp_file"
        flux_log_success "✅ ONNX Runtime 1.22.0 installed successfully"
        
        # Update LD_LIBRARY_PATH in llama_env.sh if not already present
        if ! grep -q "LD_LIBRARY_PATH.*usr/local/lib" config/env/llama_env.sh 2>/dev/null; then
          flux_log_info "📝 Adding /usr/local/lib to LD_LIBRARY_PATH in llama_env.sh"
          {
            echo ""
            echo "# ONNX Runtime library path (added by quickstart)"
            echo "export LD_LIBRARY_PATH=\"/usr/local/lib\${LD_LIBRARY_PATH:+:\$LD_LIBRARY_PATH}\""
          } >> config/env/llama_env.sh
          
          # Reload environment with updated LD_LIBRARY_PATH
          # shellcheck disable=SC1091
          source config/env/llama_env.sh
        fi
      else
        flux_log_warn "⚠️  ONNX Runtime installation failed (non-critical)"
        flux_log_info "   ONNX backend will be unavailable (llama-server HTTP fallback will be used)"
        flux_log_info "   To install manually: sudo ./scripts/install_onnxruntime.sh 1.22.0"
      fi
    else
      flux_log_warn "⚠️  ONNX Runtime installation script not found (scripts/install_onnxruntime.sh)"
      flux_log_info "   ONNX backend will be unavailable"
    fi
  else
    flux_log_info "↺ ONNX Runtime 1.22.0 already installed"
  fi
fi

if (( skip_cli == 0 )); then
  rebuild=$force
  (( prebuild_all )) && rebuild=1
  if (( rebuild == 0 )); then
    pkg_stamp="config/env/llama_env.sh"
    if ! qs_up_to_date ./fluxibri cmd pkg go.mod go.sum "$pkg_stamp"; then
      rebuild=1
    fi
  fi
  if (( rebuild )); then
    if [[ -d "$repo_root/fluxibri" && ! -L "$repo_root/fluxibri" ]]; then
      flux_log_info "Cleaning leftover ./fluxibri directory before rebuild"
      rm -rf "$repo_root/fluxibri"
    fi
    tag_args=()
    if tag_list="$(qs_collect_build_tags)"; then
      if [[ -n "$tag_list" ]]; then
        tag_args=(-tags "$tag_list")
      fi
    else
      flux_log_warn "Unable to collect build tags; building fluxibri without dynamic tags"
    fi
    # Export CGO flags to environment so they're inherited by subprocesses
    # Note: CGO_CFLAGS, CGO_CXXFLAGS, CGO_LDFLAGS are already exported by llama_env.sh
    # We only need to ensure CGO_ENABLED is set for the build
    export CGO_ENABLED=1
    # Use parallel builds: reduce parallelism for CGO builds to avoid linker issues
    ncpu=$(nproc 2>/dev/null || echo "4")
    # Reduce parallelism for CGO builds to avoid slow linking
    if [[ -n "$tag_list" && "$tag_list" == *"llama"* ]]; then
      build_parallelism=2
    else
      build_parallelism=$ncpu
    fi
    echo "▶ Compiling Go packages with $build_parallelism parallel workers ..."
    flux_run_step "Building fluxibri CLI" "$go_bin" build -v -p="$build_parallelism" "${tag_args[@]}" -o fluxibri ./cmd/fluxibri
  else
    qs_phase_skip "fluxibri CLI" "binary up to date"
  fi
fi

if (( skip_whisper == 0 )); then
  default_whisper_bin="$repo_root/local_tools/whisper/bin/whisper"
  whisper_bin="${WHISPER_BIN:-$default_whisper_bin}"
  whisper_model="${WHISPER_MODEL_PATH:-$repo_root/local_tools/whisper/models/ggml-small.en-q5_1.bin}"
  if [[ -x "$whisper_bin" && -f "$whisper_model" ]]; then
    qs_phase_skip "whisper" "voice tooling up to date" "Whisper Mini setup"
  else
    flux_run_step "Installing Whisper Mini (voice prerequisites)" "$repo_root/scripts/bootstrap/setup_whisper_mini.sh"
  fi
fi

flux_cli_path() {
  if [[ -x ./fluxibri && ! -d ./fluxibri ]]; then
    printf './fluxibri'
  elif [[ -x ./build/fluxibri ]]; then
    printf './build/fluxibri'
  elif [[ -x ./fluxibri/fluxibri ]]; then
    printf './fluxibri/fluxibri'
  else
    printf ''
  fi
}

if (( install_prereqs )); then
  if cli_bin=$(flux_cli_path) && [[ -n "$cli_bin" ]]; then
    flux_run_step "Installing prerequisites" "$cli_bin" install --yes
  else
    flux_run_step "Installing prerequisites" "$go_bin" run ./cmd/fluxibri install --yes
  fi
fi

if (( check_env )); then
  if cli_bin=$(flux_cli_path) && [[ -n "$cli_bin" ]]; then
    flux_run_step "Verifying environment" "$cli_bin" check --strict -v
  else
    flux_run_step "Verifying environment" "$go_bin" run ./cmd/fluxibri check --strict -v
  fi
fi

if (( build_stack )); then
  # Registry mirror already configured at script start (see top of file)
  # SMART REBUILD: Detect if source code changed since last image build
  # This prevents using stale Docker images when Go code is modified
  stack_rebuild=$force
  stack_no_cache=""
  
  if (( stack_rebuild == 0 )); then
    flux_log_info "Checking if Docker images need rebuild..."
    
    # Get current TAG (from git or environment)
    current_tag="${TAG:-$(git rev-parse --short HEAD 2>/dev/null || echo 'unknown')}"
    
    # Get registry from Viper configuration (no hardcoded localhost:5000)
    registry="$(qs_viper_registry)"
    test_image="${registry}/fluxibri-orchestrator:${current_tag}"
    
    if img_created=$(docker inspect "$test_image" --format '{{.Created}}' 2>/dev/null); then
      # Convert ISO8601 to epoch for comparison
      img_epoch=$(date -d "$img_created" +%s 2>/dev/null || echo "0")
      
      # Find newest .go file in source tree
      if newest_go=$(find cmd pkg -name '*.go' -printf '%T@\n' 2>/dev/null | sort -n | tail -1); then
        newest_go_int=$(printf '%.0f' "$newest_go" 2>/dev/null || echo "0")
        
        if [[ "$newest_go_int" -gt 0 && "$img_epoch" -gt 0 ]]; then
          if (( newest_go_int > img_epoch )); then
            flux_log_warn "Source code is newer than Docker images"
            flux_log_warn "  Newest .go file: $(date -d "@$newest_go_int" '+%Y-%m-%d %H:%M:%S')"
            flux_log_warn "  Image build time: $(date -d "@$img_epoch" '+%Y-%m-%d %H:%M:%S')"
            flux_log_warn "  Forcing rebuild to include code changes"
            stack_rebuild=1
          else
            flux_log_info "Images are up-to-date (no source changes since last build)"
          fi
        else
          flux_log_warn "Could not compare timestamps, forcing rebuild"
          stack_rebuild=1
        fi
      else
        flux_log_warn "Could not find .go files, forcing rebuild"
        stack_rebuild=1
      fi
    else
      flux_log_warn "Image ${test_image} not found in registry, forcing build"
      stack_rebuild=1
    fi
  fi
  
  if (( stack_rebuild )); then
    flux_log_info "Building stack images (with source changes detection)"
  else
    flux_log_info "Skipping stack build (images up-to-date, use --force to rebuild)"
    # Skip the actual build but keep the CLI rebuild below
    stack_no_cache="--skip"
  fi
  
  platforms="${QUICKSTART_STACK_PLATFORMS:-linux/${arch}}"
  
  if [[ "$stack_no_cache" != "--skip" ]]; then
    # Build stack images with automatic retry and recovery
    build_command=""
    if cli_bin=$(flux_cli_path) && [[ -n "$cli_bin" ]]; then
      build_command="$cli_bin install stack --mode docker --build --compose=false --push=false --platform $platforms -v"
    else
      build_command="$go_bin run ./cmd/fluxibri install stack --mode docker --build --compose=false --push=false --platform $platforms -v"
    fi
    
    build_retry "$build_command" \
      --max-attempts 2 \
      --initial-delay 5 \
      --backoff-multiplier 2 \
      --pre-check true \
      --auto-recover true || return 1
  else
    # Ensure .env.runtime stays in sync even when images are up to date
    if cli_bin=$(flux_cli_path) && [[ -n "$cli_bin" ]]; then
      flux_run_step "Refreshing stack runtime env" "$cli_bin" install stack --mode docker --compose=false --push=false -v
    else
      flux_run_step "Refreshing stack runtime env" "$go_bin" run ./cmd/fluxibri install stack --mode docker --compose=false --push=false -v
    fi
  fi
  
  # ROBUSTNESS FIX: Rebuild CLI after stack build to sync git hash
  # Docker images embed the current git hash; CLI binary must match to find them
  flux_log_info "Rebuilding CLI binary to sync with freshly built Docker images"
  tag_args=()
  if tag_list="$(qs_collect_build_tags)"; then
    if [[ -n "$tag_list" ]]; then
      tag_args=(-tags "$tag_list")
    fi
  fi
  export CGO_ENABLED=1
  ncpu=$(nproc 2>/dev/null || echo "4")
  # Reduce parallelism for CGO builds to avoid slow linking
  if [[ -n "$tag_list" && "$tag_list" == *"llama"* ]]; then
    build_parallelism=2
  else
    build_parallelism=$ncpu
  fi
  echo "▶ Recompiling Go packages with $build_parallelism parallel workers ..."
  flux_run_step "Rebuilding fluxibri CLI (post-stack-build sync)" "$go_bin" build -v -p="$build_parallelism" "${tag_args[@]}" -o fluxibri ./cmd/fluxibri
fi

if (( with_redis )); then
  flux_run_step "Starting Redis stack" scripts/start_redis_stack.sh
  if ! scripts/wait_for_redis.sh; then
    flux_log_warn "Redis did not become healthy; check logs/redis"
  fi
fi

qs_phase_complete "$phase_id" "$phase_label"

# Write a stamp file so quickstart knows the build phase completed successfully.
# This allows future quickstart runs to skip the build phase when sources
# haven't changed, avoiding costly rebuilds.
mkdir -p "$repo_root/logs"
echo "$(date -u '+%Y-%m-%dT%H:%M:%SZ')" > "$repo_root/logs/.qs_build_stamp"
flux_log_info "Wrote quickstart build stamp: $repo_root/logs/.qs_build_stamp"
