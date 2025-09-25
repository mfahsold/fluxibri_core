#!/usr/bin/env bash
# Fluxibri quickstart orchestrator – coordinates modular phases.
set -Eeuo pipefail
trap 'echo "❌ ${BASH_SOURCE[0]}:${LINENO}: ${BASH_COMMAND}" >&2' ERR

bootstrap_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
qs_dir="$bootstrap_dir/../quickstart"

# shellcheck disable=SC1091
source "$qs_dir/common.sh"

flux_silence_mise

# Optional thin-delegation mode: doctor -> devcontainer or Makefile tasks
delegate=${QUICKSTART_DELEGATE:-0}
doctor_only=0

normalize_model_env() {
  local -a touched=()
  local var
  local raw
  local fixed
  local cleaned
  local changed
  local -a candidates=(MODEL_CACHE PHI3_PATH MISTRAL_PATH MICRO_PATH SMALL_MODEL_PATH MICRO_MODEL_PATH BIG_MODEL_PATH ONNX_MODEL_PATH CTX_STORE)
  for var in "${candidates[@]}"; do
    raw="${!var:-}"
    [[ -z "$raw" ]] && continue
    cleaned="$raw"
    changed=0
    if [[ ${#cleaned} -gt 1 && ${cleaned:0:1} == '"' && ${cleaned: -1} == '"' ]]; then
      cleaned=${cleaned:1:-1}
    elif [[ ${#cleaned} -gt 1 && ${cleaned:0:1} == "'" && ${cleaned: -1} == "'" ]]; then
      cleaned=${cleaned:1:-1}
    fi
    if [[ "$cleaned" != "$raw" ]]; then
      export "$var=$cleaned"
      raw="$cleaned"
      changed=1
    fi
    # Values copied from .env without expansion look like /fluxibri-models/...
    if [[ "$raw" == /fluxibri-models* ]]; then
      fixed="$HOME$raw"
      if [[ -n "$fixed" ]]; then
        export "$var=$fixed"
        changed=1
      fi
    fi
    (( changed )) && touched+=("$var")
  done
  if (( ${#touched[@]} )); then
    flux_log_info "Normalized model environment variables: ${touched[*]}"
  fi
}

check_hf_login() {
  local token="${HF_TOKEN:-${HUGGINGFACE_TOKEN:-}}"
  local hf_cmd=""
  if command -v huggingface-cli >/dev/null 2>&1; then
    hf_cmd="huggingface-cli"
  elif command -v hf >/dev/null 2>&1; then
    hf_cmd="hf"
  fi

  if [[ -n "$hf_cmd" ]]; then
    if [[ "$hf_cmd" == "huggingface-cli" ]]; then
      if [[ -n "$token" ]]; then
        if "$hf_cmd" whoami --token "$token" >/dev/null 2>&1; then
          flux_log_info "Hugging Face token accepted (huggingface-cli whoami)."
          return 0
        fi
      elif "$hf_cmd" whoami >/dev/null 2>&1; then
        flux_log_info "Hugging Face CLI already logged in (huggingface-cli whoami)."
        return 0
      fi
    else
      if [[ -n "$token" ]]; then
        if HF_TOKEN="$token" "$hf_cmd" auth whoami >/dev/null 2>&1; then
          flux_log_info "Hugging Face token accepted (hf auth whoami)."
          return 0
        fi
      elif "$hf_cmd" auth whoami >/dev/null 2>&1; then
        flux_log_info "Hugging Face CLI already logged in (hf auth whoami)."
        return 0
      fi
    fi
  fi

  if [[ -z "$token" ]]; then
    flux_log_warn "HF_TOKEN is unset; skipping automatic Hugging Face authentication check."
    return 1
  fi

  local tmp status
  tmp=$(mktemp)
  set +e
  status=$(curl -s -o "$tmp" -w '%{http_code}' -H "Authorization: Bearer $token" https://huggingface.co/api/whoami-v2)
  local curl_rc=$?
  set -e
  if [[ "$curl_rc" -eq 0 && "$status" == "200" ]]; then
    local detail=""
    if command -v python3 >/dev/null 2>&1; then
      set +e
      detail=$(python3 - "$tmp" <<'PY'
import json, sys
with open(sys.argv[1], 'r', encoding='utf-8') as fh:
    data = json.load(fh)
user = data.get("name") or data.get("displayName") or "unknown user"
orgs = data.get("orgs") or []
if orgs:
    print(f"{user} (orgs: {', '.join(orgs)})")
else:
    print(user)
PY
 2>/dev/null)
      local parse_rc=$?
      set -e
      if (( parse_rc != 0 )); then
        detail=""
      fi
    fi
    rm -f "$tmp"
    if [[ -n "$detail" ]]; then
      flux_log_info "Hugging Face token accepted for ${detail}."
    else
      flux_log_info "Hugging Face token accepted by whoami-v2 endpoint."
    fi
    return 0
  fi

  local body=""
  if [[ -s "$tmp" ]]; then
    body=$(head -c 256 "$tmp" | tr '\n' ' ')
  fi
  rm -f "$tmp"
  if [[ "$status" == "401" ]]; then
    flux_log_warn "Hugging Face authentication failed (401 Unauthorized). Run 'huggingface-cli login' or update HF_TOKEN. ${body}"
  else
    flux_log_warn "Hugging Face authentication check failed (status ${status:-$curl_rc}). ${body}"
  fi
  return 1
}

prepare=1
build=1
run_quick=1
run_smoke=0
run_preflight=1
do_launch=0
with_redis=${QUICKSTART_WITH_REDIS:-0}
preflight_stack_build=${QUICKSTART_PREFLIGHT_STACK_BUILD:-0}
with_install=${QUICKSTART_WITH_INSTALL:-1}
build_install_prereqs=${QUICKSTART_BUILD_INSTALL_PREREQS:-$with_install}
build_check_env=1
build_stack_images=1
build_skip_cli=0
build_skip_llama=0
build_skip_go_mod=0
build_skip_whisper=0
parallel_build=1
prebuild_all=1

force_prepare=0
force_build=0
force_quick=0
force_smoke=0
force_preflight=0

quick_timeout=${QUICKSTART_TEST_TIMEOUT:-900}
smoke_timeout=${QUICKSTART_SMOKE_TIMEOUT:-1800}

[[ "${QUICKSTART_SKIP_TESTS:-}" == "1" ]] && run_quick=0 && run_smoke=0
[[ "${RUN_SMOKE_TESTS:-}" == "1" ]] && run_smoke=1
[[ "${QUICKSTART_SKIP_PREPARE:-}" == "1" ]] && prepare=0
[[ "${QUICKSTART_SKIP_BUILD:-}" == "1" ]] && build=0
[[ "${QUICKSTART_SKIP_PREFLIGHT:-}" == "1" ]] && run_preflight=0
[[ "${QUICKSTART_SKIP_REDIS:-}" == "1" ]] && with_redis=0
[[ "${QUICKSTART_FORCE_REDIS:-}" == "1" ]] && with_redis=1
[[ "${QUICKSTART_SKIP_WHISPER:-}" == "1" ]] && build_skip_whisper=1

usage() {
  cat <<'EOF'
Fluxibri quickstart orchestrator

Usage: quickstart.sh [options]

  --skip-prepare      Skip environment validation
  --skip-build        Skip artefact build checks
  --skip-tests        Skip quick tests (same as --tests=none)
  --tests=<mode>      Select tests: none|quick|smoke|all
  --smoke             Run smoke tests (alias for --tests=smoke if quick tests disabled)
  --skip-preflight    Skip TUI preflight (install/check without stack build)
  --preflight         Force running the TUI preflight phase
  --preflight-stack-build
                      Build Docker images during preflight (heavier, speeds up first TUI run)
  --parallel-build    Run build and preflight phases in parallel (default)
  --no-parallel-build Disable parallel execution of build and preflight
  --prebuild-all      Prebuild all artefacts even if cached (default)
  --no-prebuild-all   Skip prebuilding cached artefacts
  --launch            Launch the Fluxibri TUI after tests
  --no-launch         Do not launch the TUI (default)
  --with-redis        Start Redis as part of the build phase
  --with-install      Automatically install missing system dependencies (default)
  --no-install        Skip automatic prerequisite installation
  --force             Force all phases to run
  --force-prepare     Force the prepare phase
  --force-build       Force builds regardless of cache
  --force-tests       Force quick tests
  --force-smoke       Force smoke tests
  --force-preflight   Force TUI preflight even if sources unchanged
  --quick-timeout N   Override quick test timeout (seconds)
  --smoke-timeout N   Override smoke test timeout (seconds)
  --skip-cli          Skip rebuilding the fluxibri CLI during build
  --skip-llama        Skip llama.cpp rebuild checks
  --skip-go-mod       Skip 'go mod tidy' during build
  --skip-whisper      Skip Whisper Mini setup (voice prerequisites)
  --prepare-only      Run prepare phase and exit
  --build-only        Run build phase and exit
  --help              Show this help text

Environment toggles:
  QUICKSTART_SKIP_TESTS=1      Skip all tests
  QUICKSTART_SKIP_PREPARE=1    Skip prepare phase
  QUICKSTART_SKIP_BUILD=1      Skip build phase
  QUICKSTART_SKIP_PREFLIGHT=1  Skip TUI preflight
  QUICKSTART_SKIP_REDIS=1      Do not start Redis even if requested elsewhere
  QUICKSTART_WITH_REDIS=1      Start Redis during build
  QUICKSTART_WITH_INSTALL=1    Automatically install missing system dependencies
  QUICKSTART_SKIP_WHISPER=1    Skip Whisper Mini setup
  QUICKSTART_PREFLIGHT_STACK_BUILD=1  Build Docker images during preflight
  QUICKSTART_TEST_TIMEOUT=900  Quick test timeout (seconds)
  QUICKSTART_SMOKE_TIMEOUT=1800 Smoke test timeout (seconds)
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --delegate)
      delegate=1
      ;;
    --doctor|--doctor-only)
      doctor_only=1
      ;;
    --skip-prepare|--no-prepare)
      prepare=0
      ;;
    --prepare-only)
      prepare=1
      build=0
      run_quick=0
      run_smoke=0
      do_launch=0
      ;;
    --skip-build|--no-build)
      build=0
      ;;
    --skip-preflight|--no-preflight)
      run_preflight=0
      ;;
    --build-only)
      prepare=0
      build=1
      run_quick=0
      run_smoke=0
      do_launch=0
      ;;
    --skip-tests|--no-tests)
      run_quick=0
      run_smoke=0
      ;;
    --tests=*)
      value="${1#*=}"
      case "$value" in
        none)
          run_quick=0
          run_smoke=0
          ;;
        quick)
          run_quick=1
          run_smoke=0
          ;;
        smoke)
          run_quick=0
          run_smoke=1
          ;;
        all|both|quick,smoke|smoke,quick)
          run_quick=1
          run_smoke=1
          ;;
        *)
          flux_die "Unknown --tests option: $value"
          ;;
      esac
      ;;
    --smoke)
      run_smoke=1
      ;;
    --preflight)
      run_preflight=1
      ;;
    --preflight-stack-build)
      preflight_stack_build=1
      ;;
    --parallel-build)
      parallel_build=1
      ;;
    --no-parallel-build)
      parallel_build=0
      ;;
    --prebuild-all)
      prebuild_all=1
      ;;
    --no-prebuild-all)
      prebuild_all=0
      ;;
    --launch)
      do_launch=1
      ;;
    --no-launch)
      do_launch=0
      ;;
    --with-redis|--redis)
      with_redis=1
      ;;
    --no-redis)
      with_redis=0
      ;;
    --with-install)
      with_install=1
      build_install_prereqs=1
      ;;
    --no-install)
      with_install=0
      build_install_prereqs=0
      ;;
    --force)
      force_prepare=1
      force_build=1
      force_quick=1
      force_smoke=1
      ;;
    --force-prepare)
      force_prepare=1
      ;;
    --force-build)
      force_build=1
      ;;
    --force-tests|--force-quick)
      force_quick=1
      ;;
    --force-smoke)
      force_smoke=1
      ;;
    --force-preflight)
      force_preflight=1
      ;;
    --quick-timeout)
      quick_timeout="$2"
      shift
      ;;
    --smoke-timeout)
      smoke_timeout="$2"
      shift
      ;;
    --skip-cli)
      build_skip_cli=1
      ;;
    --skip-llama)
      build_skip_llama=1
      ;;
    --skip-go-mod)
      build_skip_go_mod=1
      ;;
    --skip-whisper)
      build_skip_whisper=1
      ;;
    --no-silero|--start-model-server|--webrtc|--k3s-prepare|--k3s-apply|--no-preflight|--energy-profile)
      flux_log_warn "Option '$1' is no longer handled by quickstart. Consult Script Atlas for updated workflows."
      [[ "$1" == "--energy-profile" ]] && shift || true
      ;;
    --help|-h)
      usage
      exit 0
      ;;
    --version)
      echo "quickstart orchestrator"
      exit 0
      ;;
    *)
      flux_die "Unknown option: $1"
      ;;
  esac
  shift
done

if (( doctor_only )); then
  "$qs_dir/../doctor.sh"
  exit 0
fi

if (( delegate )); then
  flux_log_info "Delegating via doctor ➝ devcontainer/Makefile"
  "$qs_dir/../doctor.sh" || true
  if command -v devcontainer >/dev/null 2>&1 && [[ "${QUICKSTART_NO_DEVCONTAINER:-0}" != "1" ]]; then
    flux_log_info "Launching Dev Container (devcontainer up)"
    exec devcontainer up --workspace-folder "$(qs_repo_root)"
  fi
  if command -v make >/dev/null 2>&1; then
    if make -q tui-quick >/dev/null 2>&1; then
      flux_log_info "Running make tui-quick"
      exec make tui-quick
    fi
    flux_log_info "Running make build test"
    exec make build test
  fi
  flux_die "Neither devcontainer nor make found. Install one of them or run quickstart without --delegate."
fi

if [[ "${QUICKSTART_LOG:-1}" == "1" ]]; then
  mkdir -p logs
  ts=$(date '+%Y%m%d-%H%M%S')
  log_file="logs/quickstart_${ts}.log"
  flux_log_info "Logging transcript to ${log_file}"
  exec > >(tee -a "$log_file") 2>&1
fi

repo_root="$(qs_repo_root)"

flux_load_dotenv "$repo_root/.env"
flux_load_dotenv "$repo_root/.env.local"
normalize_model_env
check_hf_login || true

prepare_sources=(
  "$repo_root/scripts/quickstart/prepare.sh"
  "$repo_root/scripts/quickstart/common.sh"
  "$repo_root/.env.example"
)

build_sources=(
  "$repo_root/scripts/quickstart/build.sh"
  "$repo_root/scripts/quickstart/common.sh"
  "$repo_root/cmd"
  "$repo_root/pkg"
  "$repo_root/go.mod"
  "$repo_root/go.sum"
)

quick_sources=(
  "$repo_root/scripts/quickstart/test_quick.sh"
  "$repo_root/scripts/quickstart/common.sh"
  "$repo_root/cmd"
  "$repo_root/pkg"
  "$repo_root/tests"
  "$repo_root/go.mod"
  "$repo_root/go.sum"
)

smoke_sources=(
  "$repo_root/scripts/quickstart/test_smoke.sh"
  "$repo_root/scripts/quickstart/common.sh"
  "$repo_root/tests"
  "$repo_root/cmd"
  "$repo_root/pkg"
  "$repo_root/go.mod"
  "$repo_root/go.sum"
)

preflight_sources=(
  "$repo_root/scripts/checks/tui_preflight.sh"
  "$repo_root/cmd/fluxibri"
  "$repo_root/cmd"
  "$repo_root/pkg"
  "$repo_root/go.mod"
  "$repo_root/go.sum"
)

ensure_llama_submodule() {
  local dir="$repo_root/third_party/llama.cpp"
  if [[ -e "$dir/.git" ]]; then
    return
  fi
  if [[ ! -d "$dir" ]]; then
    flux_log_info "Fetching llama.cpp submodule"
    git -C "$repo_root" submodule update --init --recursive third_party/llama.cpp
    return
  fi
  local total=0
  shopt -s nullglob dotglob
  local entries=("$dir"/*)
  local hidden1=("$dir"/.[!.]*)
  local hidden2=("$dir"/..?*)
  total=$(( ${#entries[@]} + ${#hidden1[@]} + ${#hidden2[@]} ))
  shopt -u dotglob nullglob
  if (( total == 0 )); then
    flux_log_info "Fetching llama.cpp submodule"
    git -C "$repo_root" submodule update --init --recursive third_party/llama.cpp
    return
  fi
  flux_log_warn "llama.cpp directory exists without git metadata; refreshing submodule"
  local backup="${dir}.backup.$(date +%Y%m%d-%H%M%S)"
  mv "$dir" "$backup"
  flux_log_info "Backed up stale llama.cpp to $backup"
  git -C "$repo_root" submodule update --init --recursive third_party/llama.cpp
}

if (( with_install )); then
  "$bootstrap_dir/install_system_prereqs.sh"
fi

ensure_llama_submodule

should_run_phase() {
  local force_flag="$1"; shift
  local phase="$1"; shift
  local stamp
  stamp="$(qs_stamp_path "$phase")"
  if (( force_flag )); then
    return 0
  fi
  if qs_sources_changed_since_stamp "$stamp" "$@"; then
    return 0
  fi
  return 1
}

phases_desc=()
(( prepare )) && phases_desc+=(prepare)
(( build )) && phases_desc+=(build)
(( run_preflight )) && phases_desc+=(preflight)
(( run_quick )) && phases_desc+=(quick-tests)
(( run_smoke )) && phases_desc+=(smoke-tests)
(( do_launch )) && phases_desc+=(launch)
flux_log_info "Selected quickstart phases: ${phases_desc[*]-none}"

run_prepare=0
if (( prepare )); then
  if should_run_phase "$force_prepare" "prepare" "${prepare_sources[@]}"; then
    run_prepare=1
  else
    qs_phase_skip "prepare" "cached results (use --force-prepare to rerun)" "Prepare environment"
  fi
fi

if (( run_prepare )); then
  args=()
  (( force_prepare )) && args+=(--force)
  [[ "${QUICKSTART_SKIP_VOICE:-0}" == "1" ]] && args+=(--skip-voice)
  [[ "${QUICKSTART_SKIP_CHECKS:-0}" == "1" ]] && args+=(--skip-checks)
  if (( with_install )); then
    args+=(--with-install)
  else
    args+=(--no-install)
  fi
  "$qs_dir/prepare.sh" "${args[@]}"
fi

run_build=0
if (( build )); then
  if should_run_phase "$force_build" "build" "${build_sources[@]}"; then
    run_build=1
  else
    qs_phase_skip "build" "cached results (use --force-build to rerun)" "Build artefacts"
  fi
fi

if (( run_build == 0 && build )); then
  if [[ ! -x "$repo_root/fluxibri" ]]; then
    run_build=1
  fi
  go_bin="$(qs_go_bin)"
  arch="$($go_bin env GOARCH 2>/dev/null || echo '')"
  if [[ -n "$arch" ]]; then
    for lib in libllama.a libggml-cpu.a libggml.a libggml-base.a; do
      [[ -f "$repo_root/third_party/llama.cpp/build/$arch/$lib" ]] || { run_build=1; break; }
    done
  fi
fi

if (( run_build )); then
  args=()
  (( force_build )) && args+=(--force)
  (( with_redis )) && args+=(--with-redis)
  (( build_skip_cli )) && args+=(--skip-cli)
  (( build_skip_llama )) && args+=(--skip-llama)
  (( build_skip_go_mod )) && args+=(--skip-go-mod)
  (( build_skip_whisper )) && args+=(--skip-whisper)
  (( prebuild_all )) && args+=(--prebuild-all)
  (( build_install_prereqs )) && args+=(--install-prereqs)
  (( build_check_env )) && args+=(--check-env)
  (( build_stack_images )) && args+=(--build-stack)
  "$qs_dir/build.sh" "${args[@]}"
fi

run_pf=0
if (( run_preflight )); then
  if should_run_phase "$force_preflight" "preflight" "${preflight_sources[@]}"; then
    run_pf=1
  else
    qs_phase_skip "preflight" "cached results (use --force-preflight to rerun)" "Preflight TUI prerequisites"
  fi
fi

if (( run_pf )); then
  args=()
  # Build phase already handled all prerequisites
  "$repo_root/scripts/checks/tui_preflight.sh" "${args[@]}"
fi

if (( run_quick )); then
  args=(--timeout "$quick_timeout")
  (( force_quick )) && args+=(--force)
  "$qs_dir/test_quick.sh" "${args[@]}"
fi

if (( run_smoke )); then
  args=(--timeout "$smoke_timeout")
  (( force_smoke )) && args+=(--force)
  "$qs_dir/test_smoke.sh" "${args[@]}"
fi

# Wait for parallel preflight if running
if [[ -n "${preflight_pid:-}" ]]; then
  flux_log_info "Waiting for parallel preflight to complete"
  wait "$preflight_pid"
fi

if (( do_launch )); then
  "$qs_dir/launch.sh"
else
  flux_log_info "Launch skipped. Run './fluxibri up' when ready."
fi

flux_log_success "Quickstart pipeline complete"
