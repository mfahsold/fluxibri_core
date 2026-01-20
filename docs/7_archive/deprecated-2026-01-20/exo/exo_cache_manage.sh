#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'USAGE'
Usage: scripts/ops/exo_cache_manage.sh [options] <command> [args]

Commands:
  progress                 Show download progress via Exo API
  list                     List cached repos and sizes per pod
  delete <model-id>         Delete a model cache on every Exo pod
  prune-partials            Remove stale .partial files (default: 7 days)

Options:
  --noshard                 Target the exo-noshard deployment defaults
  --namespace <ns>          Kubernetes namespace (default: kubeai-system)
  --label <selector>        Pod label selector (default: app=exo)
  --exo-home <path>         EXO_HOME path in the pod (default: /models/exo)
  --exo-api-url <url>       Exo API base (default: http://exo-api.kubeai-system.svc.cluster.local:80)
  --days <n>                Days threshold for prune-partials (default: 7)
  -h, --help                Show this help

Examples:
  scripts/ops/exo_cache_manage.sh progress
  scripts/ops/exo_cache_manage.sh list
  scripts/ops/exo_cache_manage.sh delete llama-3.2-1b
  scripts/ops/exo_cache_manage.sh prune-partials --days 3
  scripts/ops/exo_cache_manage.sh --noshard list
USAGE
}

NAMESPACE="kubeai-system"
LABEL_SELECTOR="app=exo"
EXO_HOME="/models/exo"
EXO_API_URL="http://exo-api.kubeai-system.svc.cluster.local:80"
PRUNE_DAYS=7

if [[ $# -eq 0 ]]; then
  usage
  exit 1
fi

if [[ "$1" == "--noshard" ]]; then
  LABEL_SELECTOR="app=exo-noshard"
  EXO_HOME="/models/exo-noshard"
  EXO_API_URL="http://exo-noshard-api.kubeai-system.svc.cluster.local:80"
  shift
fi

while [[ $# -gt 0 ]]; do
  case "$1" in
    --namespace)
      NAMESPACE="$2"
      shift 2
      ;;
    --label)
      LABEL_SELECTOR="$2"
      shift 2
      ;;
    --exo-home)
      EXO_HOME="$2"
      shift 2
      ;;
    --exo-api-url)
      EXO_API_URL="$2"
      shift 2
      ;;
    --days)
      PRUNE_DAYS="$2"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      break
      ;;
  esac
done

CMD=${1:-}
shift || true

PODS=$(kubectl -n "${NAMESPACE}" get pods -l "${LABEL_SELECTOR}" -o jsonpath='{.items[*].metadata.name}' 2>/dev/null || true)
if [[ -z "${PODS}" ]]; then
  echo "No Exo pods found in ${NAMESPACE} with selector ${LABEL_SELECTOR}." >&2
  exit 1
fi

case "${CMD}" in
  progress)
    EXO_PROGRESS_JSON=$(curl -s "${EXO_API_URL}/v1/download/progress" || true)
    EXO_PROGRESS_JSON="${EXO_PROGRESS_JSON}" python3 - <<'PY'
import json
import os

raw = os.environ.get("EXO_PROGRESS_JSON", "")
if not raw:
    print("no progress data")
    raise SystemExit(0)

try:
    data = json.loads(raw)
except json.JSONDecodeError:
    print("no progress data")
    raise SystemExit(0)

for node_id, event in data.items():
    shard = event.get("shard", {})
    model = shard.get("model_id", "?")
    downloaded = event.get("downloaded_bytes", 0)
    total = event.get("total_bytes", 0)
    pct = (downloaded / total * 100) if total else 0
    status = event.get("status", "?")
    print(f"{node_id} {model} {pct:.1f}% {status}")
PY
    ;;
  list)
    for pod in ${PODS}; do
      echo "### ${pod}"
      kubectl -n "${NAMESPACE}" exec -i "${pod}" -- env EXO_HOME="${EXO_HOME}" python - <<'PY'
import os
from pathlib import Path

exo_home = Path(os.environ["EXO_HOME"])
root = exo_home / "downloads"
if not root.exists():
    print("no downloads")
    raise SystemExit(0)

def size_bytes(path: Path) -> int:
    total = 0
    for p in path.rglob('*'):
        if p.is_file():
            total += p.stat().st_size
    return total

def fmt(size: int) -> str:
    return f"{size / (1024 ** 3):.2f} GiB"

for entry in sorted(root.iterdir()):
    if not entry.is_dir():
        continue
    print(f"{entry.name} {fmt(size_bytes(entry))}")
PY
    done
    ;;
  delete)
    MODEL_ID=${1:-}
    if [[ -z "${MODEL_ID}" ]]; then
      echo "delete requires a model-id" >&2
      exit 1
    fi
    for pod in ${PODS}; do
      echo "### ${pod}"
      kubectl -n "${NAMESPACE}" exec -i "${pod}" -- env MODEL_ID="${MODEL_ID}" python - <<'PY'
import asyncio
import os
from exo.download.new_shard_download import delete_model

async def main():
    ok = await delete_model(os.environ["MODEL_ID"], "TinygradDynamicShardInferenceEngine")
    print("deleted" if ok else "not found")

asyncio.run(main())
PY
    done
    ;;
  prune-partials)
    for pod in ${PODS}; do
      echo "### ${pod}"
      kubectl -n "${NAMESPACE}" exec -i "${pod}" -- env EXO_HOME="${EXO_HOME}" PRUNE_DAYS="${PRUNE_DAYS}" python - <<'PY'
import os
import time
from pathlib import Path

exo_home = Path(os.environ["EXO_HOME"])
root = exo_home / "downloads"
days = int(os.environ.get("PRUNE_DAYS", "7"))
cutoff = time.time() - (days * 86400)
removed = 0
for path in root.rglob("*.partial"):
    try:
        if path.stat().st_mtime < cutoff:
            print(str(path))
            path.unlink()
            removed += 1
    except FileNotFoundError:
        continue
print(f"removed {removed} partial files older than {days} days")
PY
    done
    ;;
  *)
    usage
    exit 1
    ;;
esac
