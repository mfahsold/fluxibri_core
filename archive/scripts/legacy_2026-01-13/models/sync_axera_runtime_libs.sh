#!/usr/bin/env bash
set -eu

usage() {
  cat <<'EOF'
Usage: sync_axera_runtime_libs.sh --model <name> [options]

Copies Axera runtime libraries from the Axera node into the model PVC so
axera-worker can resolve shared libraries from /model/lib.

Options:
  --model           Model folder name under the PVC (required)
  --namespace       Kubernetes namespace (default: kubeai-system)
  --helper-pod      Helper pod name (default: pvc-helper)
  --source-dir      Host-mounted source dir (default: /host/usr/lib/axcl)
  --dest-dir        Destination dir inside PVC (default: /mnt/data/<model>/lib)
  --dry-run         List candidate libs without copying
  -h, --help        Show this help

Environment overrides:
  KUBEAI_NAMESPACE  Namespace default (same as --namespace)
  AXERA_HELPER_POD  Helper pod name
EOF
}

MODEL=""
NAMESPACE=${KUBEAI_NAMESPACE:-kubeai-system}
HELPER_POD=${AXERA_HELPER_POD:-pvc-helper}
SOURCE_DIR="/host/usr/lib/axcl"
DEST_DIR=""
DRY_RUN=0

while [[ $# -gt 0 ]]; do
  case "$1" in
    --model)
      MODEL="$2"
      shift 2
      ;;
    --namespace)
      NAMESPACE="$2"
      shift 2
      ;;
    --helper-pod)
      HELPER_POD="$2"
      shift 2
      ;;
    --source-dir)
      SOURCE_DIR="$2"
      shift 2
      ;;
    --dest-dir)
      DEST_DIR="$2"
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

if [[ -z "$MODEL" ]]; then
  echo "Missing required --model argument." >&2
  usage >&2
  exit 1
fi

if [[ -z "$DEST_DIR" ]]; then
  DEST_DIR="/mnt/data/${MODEL}/lib"
fi

if ! command -v kubectl >/dev/null 2>&1; then
  echo "kubectl not found in PATH" >&2
  exit 1
fi

ensure_helper() {
  if ! kubectl -n "$NAMESPACE" get pod "$HELPER_POD" >/dev/null 2>&1; then
    echo "▶ Creating helper pod (${HELPER_POD})"
    kubectl apply -f deploy/k3s/kubeai/models/helper-pod.yaml
  fi
  kubectl -n "$NAMESPACE" wait --for=condition=Ready pod/"$HELPER_POD" --timeout=120s
}

copy_libs() {
  local mode="$1"
  local src="$2"
  local dest="$3"

  local cmd
  cmd=$(
    cat <<EOF
set -euo pipefail
if [ ! -d "$src" ]; then
  echo "Source directory missing: $src" >&2
  exit 2
fi
mkdir -p "$dest"
found=0
for pattern in libax* libspdlog* libfmt*; do
  for file in "$src"/\$pattern; do
    if [ ! -e "\$file" ]; then
      continue
    fi
    found=1
    if [ "$mode" = "dry-run" ]; then
      printf '%s\n' "\$file"
    else
      cp -av "\$file" "$dest"/
    fi
  done
done
if [ "\$found" -eq 0 ]; then
  echo "No matching libs found under $src" >&2
  exit 3
fi
if [ "$mode" != "dry-run" ]; then
  ls -la "$dest"
fi
EOF
  )

  kubectl -n "$NAMESPACE" exec "$HELPER_POD" -- /bin/sh -c "$cmd"
}

ensure_helper

if [[ $DRY_RUN -eq 1 ]]; then
  echo "▶ Dry run: listing libs from ${SOURCE_DIR}"
  copy_libs "dry-run" "$SOURCE_DIR" "$DEST_DIR"
  exit 0
fi

echo "▶ Syncing runtime libs from ${SOURCE_DIR} -> ${DEST_DIR}"
copy_libs "copy" "$SOURCE_DIR" "$DEST_DIR"

echo "✓ Runtime libs synced for model ${MODEL}"
