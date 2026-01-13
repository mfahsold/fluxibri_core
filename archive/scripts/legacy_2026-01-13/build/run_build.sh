#!/usr/bin/env bash
# Consolidated build orchestrator for Fluxibri artefacts and container images.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"

# shellcheck disable=SC1091
if [[ -f "$repo_root/scripts/lib/common.sh" ]]; then
  # shellcheck disable=SC1091
  source "$repo_root/scripts/lib/common.sh"
else
  flux_log_info()  { printf 'ℹ️  %s\n' "$*"; }
  flux_log_warn()  { printf '⚠️  %s\n' "$*" >&2; }
  flux_log_error() { printf '❌ %s\n' "$*" >&2; }
  flux_die()       { flux_log_error "$*"; exit 1; }
fi

usage() {
  cat <<'EOF'
Usage: scripts/build/run_build.sh <subcommand> [options]

Subcommands:
  quickstart [args...]    Run full quickstart pipeline (prepare → build → smoke)
  prepare   [args...]     Run quickstart prepare phase only
  build     [args...]     Run quickstart build phase only
  docker    [options...]  Build container images via docker buildx bake

Options for docker:
  --no-prebuild          Skip quickstart build phase before baking images
  --no-push              Do not push images (use --load instead of --push)
  --push                 Explicitly push images (default behaviour)
  --load                 Load images into local Docker daemon (implies --no-push)
  --target <name>        Build specific bake target (repeatable; default: group "default")
  --progress <mode>      Set buildx progress mode (plain|auto|tty; default: plain)
  --tag <tag>            Override image tag (defaults to git rev-parse --short HEAD)
  --registry <addr>      Override registry (default: localhost:5000)
  --set key=value        Pass through additional bake variables (repeatable)
  --                     Everything after -- is forwarded to docker buildx bake

Examples:
  scripts/build/run_build.sh quickstart --skip-tests
  scripts/build/run_build.sh build --force-build --prebuild-all
  scripts/build/run_build.sh docker --target orchestrator --push
  scripts/build/run_build.sh docker --no-push --load --progress tty
EOF
}

run_quickstart() {
  local mode="$1"; shift || true
  local extra=("$@")
  case "$mode" in
    quickstart)
      "$repo_root/scripts/quickstart.sh" "${extra[@]}"
      ;;
    prepare)
      "$repo_root/scripts/quickstart.sh" --prepare-only "${extra[@]}"
      ;;
    build)
      "$repo_root/scripts/quickstart.sh" --build-only "${extra[@]}"
      ;;
    *)
      flux_die "Unknown quickstart mode: $mode"
      ;;
  esac
}

determine_tag() {
  local tag="${1:-}"
  if [[ -n "$tag" ]]; then
    printf '%s' "$tag"
    return 0
  fi
  if [[ -n "${TAG:-}" && "${TAG}" != "latest" && "${TAG}" != "auto" ]]; then
    printf '%s' "$TAG"
    return 0
  fi
  if command -v git >/dev/null 2>&1; then
    git -C "$repo_root" rev-parse --short HEAD
    return 0
  fi
  printf 'latest'
}

run_docker_bake() {
  flux_require_command docker
  if ! docker buildx version >/dev/null 2>&1; then
    flux_die "docker buildx not available; install buildx plugin first"
  fi

  local run_prebuild=1
  local push=1
  local load=0
  local progress="plain"
  local explicit_targets=0
  local -a targets=("default")
  local -a set_args=()
  local -a passthrough=()
  local tag_override=""
  local registry_override=""

  while [[ $# -gt 0 ]]; do
    case "$1" in
      --no-prebuild)
        run_prebuild=0; shift ;;
      --no-push)
        push=0; shift ;;
      --push)
        push=1; shift ;;
      --load)
        load=1; push=0; shift ;;
      --target)
        [[ $# -ge 2 ]] || flux_die "--target requires a value"
        if (( explicit_targets == 0 )); then
          targets=()
          explicit_targets=1
        fi
        targets+=("$2")
        shift 2 ;;
      --progress)
        [[ $# -ge 2 ]] || flux_die "--progress requires a value"
        progress="$2"; shift 2 ;;
      --set)
        [[ $# -ge 2 ]] || flux_die "--set requires key=value"
        set_args+=("--set" "$2")
        shift 2 ;;
      --tag)
        [[ $# -ge 2 ]] || flux_die "--tag requires a value"
        tag_override="$2"; shift 2 ;;
      --registry)
        [[ $# -ge 2 ]] || flux_die "--registry requires a value"
        registry_override="$2"; shift 2 ;;
      --)
        shift
        passthrough+=("$@")
        break ;;
      -h|--help)
        usage
        return 0 ;;
      *)
        passthrough+=("$1")
        shift ;;
    esac
  done

  export TAG
  TAG="$(determine_tag "$tag_override")"
  export REGISTRY="${registry_override:-${REGISTRY:-localhost:5000}}"

  if (( run_prebuild )); then
    flux_log_info "Running quickstart build phase before docker bake"
    "$repo_root/scripts/quickstart.sh" --build-only --force-build --prebuild-all
  else
    flux_log_info "Skipping quickstart pre-build as requested"
  fi

  local bake_file="$repo_root/deploy/config/docker-bake.hcl"
  if [[ ! -f "$bake_file" ]]; then
    flux_die "docker-bake file not found at $bake_file"
  fi

  local -a cmd=("docker" "buildx" "bake" "-f" "$bake_file" "--progress" "$progress")
  if (( push )); then
    cmd+=("--push")
  elif (( load )); then
    cmd+=("--load")
  fi

  for t in "${targets[@]}"; do
    cmd+=("$t")
  done
  cmd+=("${set_args[@]}")
  cmd+=("${passthrough[@]}")

  flux_log_info "Executing: ${cmd[*]}"
  "${cmd[@]}"
}

main() {
  if [[ $# -eq 0 ]]; then
    usage
    return 1
  fi
  local subcmd="$1"; shift
  case "$subcmd" in
    quickstart)
      run_quickstart quickstart "$@"
      ;;
    prepare)
      run_quickstart prepare "$@"
      ;;
    build)
      run_quickstart build "$@"
      ;;
    docker)
      run_docker_bake "$@"
      ;;
    -h|--help)
      usage
      ;;
    *)
      flux_log_error "Unknown subcommand: $subcmd"
      usage
      return 1
      ;;
  esac
}

main "$@"
