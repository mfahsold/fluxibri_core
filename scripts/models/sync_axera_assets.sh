#!/usr/bin/env bash
set -euo pipefail

script_name=$(basename "$0")

usage() {
  cat <<EOF
Usage: ${script_name} --remote user@host --bundle Qwen3-0.6B-ax630c --model qwen3-0.6b [options]

Required flags:
  --remote         SSH target that hosts the Axera package (e.g., codeai@192.168.1.13)
  --bundle         Remote directory name under the vendor root (e.g., qwen3-0.6B-ax630c)
  --model          Local model folder under models/axera (e.g., qwen3-0.6b)

Optional flags:
  --remote-root    Base directory on the remote machine (default: /opt/m5stack/data)
  --components     Comma-separated list (axmodel,tokenizer,weights,lib,python_libs). Default: axmodel,tokenizer,weights
  --dry-run        Passes --dry-run to rsync for validation without copying files
  -h, --help       Show this message
EOF
}

REMOTE=""
BUNDLE=""
MODEL=""
REMOTE_ROOT="/opt/m5stack/data"
COMPONENTS="axmodel,tokenizer,weights"
DRY_RUN=0

while [[ $# -gt 0 ]]; do
  case "$1" in
    --remote)
      REMOTE="$2"
      shift 2
      ;;
    --bundle)
      BUNDLE="$2"
      shift 2
      ;;
    --model)
      MODEL="$2"
      shift 2
      ;;
    --remote-root)
      REMOTE_ROOT="$2"
      shift 2
      ;;
    --components)
      COMPONENTS="$2"
      shift 2
      ;;
    --dry-run)
      DRY_RUN=1
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Unknown argument: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
done

if [[ -z "$REMOTE" || -z "$BUNDLE" || -z "$MODEL" ]]; then
  echo "Missing required arguments." >&2
  usage >&2
  exit 1
fi

REPO_ROOT=$(git rev-parse --show-toplevel)
AXERA_ROOT="${REPO_ROOT}/models/axera"
MODEL_DIR="${AXERA_ROOT}/${MODEL}"
REMOTE_BASE="${REMOTE_ROOT%/}/${BUNDLE}"
RSYNC_PREFIX="${REMOTE}:${REMOTE_BASE}"

mkdir -p "$MODEL_DIR"

IFS=',' read -r -a COMPONENT_LIST <<< "$COMPONENTS"

if [[ ${#COMPONENT_LIST[@]} -eq 0 ]]; then
  echo "No components specified." >&2
  exit 1
fi

declare -a RSYNC_FLAGS=("-av" "--ignore-existing" "--ignore-missing-args")
if [[ $DRY_RUN -eq 1 ]]; then
  RSYNC_FLAGS+=("--dry-run")
fi

component_patterns() {
  local component="$1"
  case "$component" in
    axmodel)
      printf '%s\n' '*.axmodel'
      ;;
    tokenizer)
      printf '%s\n' 'tokenizer/'
      ;;
    weights)
      printf '%s\n' '*.bin' '*.bf16' '*.safetensors'
      ;;
    lib)
      printf '%s\n' 'lib/*.so' 'lib64/*.so'
      ;;
    python_libs)
      printf '%s\n' 'python_libs/*.whl' 'python_libs/requirements*.txt'
      ;;
    *)
      return 1
      ;;
  esac
}

sync_component() {
  local component="$1"
  local dest="${MODEL_DIR}/${component}"
  mapfile -t patterns < <(component_patterns "$component" 2>/dev/null || true)

  if [[ ${#patterns[@]} -eq 0 ]]; then
    echo "Skipping unknown component: ${component}" >&2
    return 0
  fi

  mkdir -p "$dest"

  local success=0
  for pattern in "${patterns[@]}"; do
    [[ -z "$pattern" ]] && continue
    if rsync "${RSYNC_FLAGS[@]}" "${RSYNC_PREFIX}/${pattern}" "$dest/"; then
      success=1
    fi
  done

  if [[ $success -eq 0 ]]; then
    echo "Warning: no files copied for component ${component}." >&2
    return 1
  fi
}

exit_code=0
for component in "${COMPONENT_LIST[@]}"; do
  component=$(echo "$component" | xargs)
  [[ -z "$component" ]] && continue
  if ! sync_component "$component"; then
    exit_code=1
  fi
done

if [[ $exit_code -ne 0 ]]; then
  echo "One or more components were missing. Review warnings above." >&2
fi

exit $exit_code
