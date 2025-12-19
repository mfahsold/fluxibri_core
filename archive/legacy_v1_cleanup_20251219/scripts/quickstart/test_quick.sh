#!/usr/bin/env bash
# Quickstart quick-tests phase: run the fast Go tes    arch=\"$(flux_detect_arch)\" suite.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/common.sh"

force=0
timeout_seconds=${QUICKSTART_TEST_TIMEOUT:-600}
failfast_default=${QUICKSTART_FAILFAST:-1}
pkg_filter=${QUICK_TEST_PKGS:-}

detect_cpu_count() {
  if [[ -n "${QUICKSTART_CPU_COUNT:-}" ]]; then
    echo "$QUICKSTART_CPU_COUNT"
    return
  fi
  if command -v nproc >/dev/null 2>&1; then
    nproc
    return
  fi
  if command -v sysctl >/dev/null 2>&1; then
    sysctl -n hw.logicalcpu 2>/dev/null && return
  fi
  echo 1
}

cpu_count="$(detect_cpu_count 2>/dev/null | tr -d '\r')"
if [[ -z "$cpu_count" || ! "$cpu_count" =~ ^[0-9]+$ ]] || (( cpu_count < 1 )); then
  cpu_count=1
fi
concurrency_flags=(-p "$cpu_count" -parallel "$cpu_count")

usage() {
  cat <<'EOF'
Usage: test_quick.sh [--force] [--timeout <seconds>]

Runs 'make test-quick' (CGO disabled by default) under a timeout guard.
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --force)
      force=1
      ;;
    --timeout)
      timeout_seconds="$2"
      shift
      ;;
    --no-failfast)
      failfast_default=0
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      flux_die "Unknown test option: $1"
      ;;
  esac
  shift
done

run_mode=${QUICKSTART_TEST_MODE:-changed}
if [[ "$run_mode" == "core" ]]; then
  phase_id="quicktests-core"
  phase_label="Quick core tests"
else
  phase_id="quicktests"
  phase_label="Quick tests"
fi
qs_phase_start "$phase_id" "$phase_label"

repo_root="$(qs_repo_root)"
cd "$repo_root"
export FLUXIBRI_REPO_ROOT="$repo_root"

# Default to the pure test profile so quick runs avoid external prerequisites.
if [[ -z "${TEST_PROFILE:-}" ]]; then
  export TEST_PROFILE="pure"
  flux_log_info "Quick tests using TEST_PROFILE=pure"
else
  flux_log_info "Quick tests using TEST_PROFILE=${TEST_PROFILE}"
fi

# Derive SMALL_MODEL_PATH from .env/.env.local without polluting the environment (keep pkg/config tests' defaults intact)
if [[ -z "${SMALL_MODEL_PATH:-}" ]]; then
  sm_eval="$(bash -lc 'set -a; [[ -f .env ]] && source .env; [[ -f .env.local ]] && source .env.local; printf "%s" "$SMALL_MODEL_PATH"')"
  if [[ -n "$sm_eval" ]]; then
    export SMALL_MODEL_PATH="$sm_eval"
  fi
fi

if [[ -f config/env/llama_env.sh ]]; then
  # shellcheck disable=SC1091
  source config/env/llama_env.sh
  if [[ -z ${CGO_CXXFLAGS:-} || -z ${CGO_CFLAGS:-} ]]; then
    flux_log_warn "CGO flags empty; regenerating via go run ./cmd/tools/llama_flags"
    arch="$(go env GOARCH 2>/dev/null || echo arm64)"
    pkg_paths=("$repo_root/third_party/llama.cpp/build/${arch}" "$repo_root/third_party/llama.cpp/build/${arch}/install/lib/pkgconfig")
    joined_paths="$(printf '%s:' "${pkg_paths[@]}")"
    joined_paths="${joined_paths%:}"
    if [[ -n ${PKG_CONFIG_PATH:-} ]]; then
      joined_paths="$joined_paths:${PKG_CONFIG_PATH}"
    fi
    if ! PKG_CONFIG_PATH="$joined_paths" go run ./cmd/tools/llama_flags > config/env/llama_env.sh; then
      flux_log_error "failed to regen llama env; tests may fail"
    else
      export PKG_CONFIG_PATH="$joined_paths"
      # shellcheck disable=SC1091
      source config/env/llama_env.sh
    fi
  fi
  export CGO_CFLAGS_ALLOW='-f.*'
  export CGO_LDFLAGS_ALLOW='-f.*'
  unset pkg_paths joined_paths arch
else
  flux_log_warn "config/env/llama_env.sh missing; llama-dependent tests may fail"
fi

stamp="$(qs_stamp_path "$phase_id")"

# Default to changed-only mode, but allow full run
if [[ "$run_mode" == "full" ]]; then
  flux_log_info "Running full quick test suite"
  pkg_filter=""
elif [[ "$run_mode" == "core" ]]; then
  flux_log_info "Running core tests only"
  pkg_filter="$(echo "$QUICK_TEST_CORE_PACKAGES" | tr '\n' ' ')"
else # 'changed' is the default
  if (( force == 0 )) && [[ -f "$stamp" ]]; then
    pkg_filter=$(scripts/checks/go_pkgs_from_stamp.sh "$stamp" ./cmd ./pkg ./tests)
    if [[ -z "$pkg_filter" ]]; then
      qs_phase_skip "$phase_id" "sources unchanged" "$phase_label"
      exit 0
    fi
    flux_log_info "Testing changed packages"
  else
    flux_log_info "No stamp file or --force used, running full quick suite"
    pkg_filter=""
  fi
fi

if [[ -n "$pkg_filter" ]]; then
  pkg_filter=$(tr '\n' ' ' <<<"$pkg_filter" | sed -e 's/[[:space:]]\+/ /g' -e 's/^ //;s/ $//')
else
  pkg_filter="${QUICK_TEST_PACKAGES:-}"
fi

if [[ -z "$pkg_filter" ]]; then
  pkg_filter="./pkg/... ./tests"
fi

# Always run the CLI tests so config/env handling stays realistic.
if ! grep -Eq "(^| )\./cmd/fluxibri(/|$)" <<<"$pkg_filter"; then
  pkg_filter+=" ./cmd/fluxibri"
fi

extra_packages=$(echo "${QUICK_TEST_EXTRA_PACKAGES:-}" | tr '\n' ' ' | sed -e 's/[[:space:]]\+/ /g' -e 's/^ //;s/ $//')
if [[ -n "$extra_packages" ]]; then
  pkg_filter+=" $extra_packages"
fi

pkg_filter=$(echo "$pkg_filter" | sed -e 's/[[:space:]]\+/ /g' -e 's/^ //;s/ $//')
export QUICK_TEST_PACKAGES="$pkg_filter"
flux_log_info "Quick tests packages: $pkg_filter"

ensure_local_redis() {
  # Only ensure when orchestrator package is included or when tests expect a default Redis.
  if ! grep -Eq '(pkg/orchestrator|cmd/orchestrator|./tests)' <<<"$pkg_filter"; then
    return 0
  fi
  # If a local Redis answers on 127.0.0.1:6379, nothing to do.
  if command -v redis-cli >/dev/null 2>&1; then
    if redis-cli -h 127.0.0.1 -p 6379 ping >/dev/null 2>&1; then
      return 0
    fi
  fi
  # Try to bring up the lightweight Redis stack via Docker if available.
  if command -v docker >/dev/null 2>&1; then
    flux_log_info "Ensuring local Redis for tests (127.0.0.1:6379)"
    scripts/start_redis_stack.sh 6379 || true
    if ! scripts/wait_for_redis.sh; then
      flux_log_warn "Redis did not become healthy; orchestrator tests may fail"
    fi
  else
    flux_log_warn "Docker not available and no Redis on 127.0.0.1:6379 — some tests may fail"
  fi
}

check_cli_prereqs() {
  if [[ "${QUICKSTART_TEST_SKIP_PREREQS:-0}" == "1" ]]; then
    flux_log_info "Skipping quick-test prerequisite checks (QUICKSTART_TEST_SKIP_PREREQS=1)."
    return
  fi

  local -a missing=()
  if ! command -v ffmpeg >/dev/null 2>&1; then
    missing+=("ffmpeg (install via system package manager; required for memvid/voice tests)")
  fi
  if [[ -z "${SMALL_MODEL_PATH:-}" ]]; then
    missing+=("SMALL_MODEL_PATH environment variable (set to your small model GGUF path; see docs/model setup)")
  fi

  if (( ${#missing[@]} )); then
    flux_log_error "Quick tests prerequisites missing:"
    local item
    for item in "${missing[@]}"; do
      flux_log_error "  - ${item}"
    done
    flux_log_info "Resolve the prerequisites above or rerun quickstart with QUICKSTART_SKIP_TESTS=1 to bypass tests temporarily."
    return 1
  fi
}

ensure_local_redis

if ! check_cli_prereqs; then
  exit 1
fi

extra_flags=()
if (( failfast_default == 1 )); then
  extra_flags+=('-failfast')
fi
export QUICK_TEST_FLAGS="${QUICK_TEST_FLAGS:-} ${extra_flags[*]}"

run_go_tests() {
  local packages="$1"
  local -a flags
  read -r -a flags <<< "${QUICK_TEST_FLAGS:-}"
  local tags="${QUICK_TEST_TAGS:-}"
  local cgo="${QUICK_TEST_CGO:-0}"
  
  # For pkg/retriever specifically, we need to exclude warp_core integration tests
  # in quick mode since they require full Warp-Core setup
  local build_tags=""
  if [[ -n "$tags" ]]; then
    build_tags="$tags"
  fi
  
  local pkg
  for pkg in $packages; do
    local cmd_desc="go test"
    if [[ -n "$build_tags" ]]; then
      cmd_desc+=" -tags $build_tags"
    fi
    cmd_desc+=" -p $cpu_count -parallel $cpu_count"
    if (( ${#flags[@]} )); then
      cmd_desc+=" ${flags[*]}"
    fi
    cmd_desc+=" $pkg"
    flux_log_info "▶ $cmd_desc"
    local -a env_prefix=(env "CGO_ENABLED=$cgo")
    if [[ $pkg == ./cmd/fluxibri* ]]; then
      env_prefix+=("NO_DOTENV=")
    else
      env_prefix+=("NO_DOTENV=1")
    fi
    local -a cmd=("${env_prefix[@]}" go test)
    cmd+=("${concurrency_flags[@]}")
    # Use -short flag for quick tests to skip environment-sensitive tests
    cmd+=(-short)
    if [[ -n "$build_tags" ]]; then
      cmd+=(-tags "$build_tags")
    fi
    cmd+=(${flags[@]})
    cmd+=("$pkg")
    if ! qs_timeout_cmd "$timeout_seconds" "${cmd[@]}"; then
      return 1
    fi
  done
  return 0
}

if ! run_go_tests "$pkg_filter"; then
  flux_die "Quick tests failed"
fi

qs_phase_complete "$phase_id" "$phase_label"
