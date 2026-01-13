#!/usr/bin/env bash
set -euo pipefail

namespace=${NAMESPACE:-kubeai-system}
job_name=${JOB_NAME:-model-storage-init}

script_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
repo_root=$(cd "${script_dir}/../../.." && pwd)
manifest=${MANIFEST_PATH:-${repo_root}/deploy/k3s/apps/shared-storage/model-storage-setup.yaml}
node_selector=

if [[ ${1:-} == "-h" || ${1:-} == "--help" ]]; then
  cat <<'EOF'
(Re)run the shared model directory init Job.

Why: Kubernetes Jobs have an immutable pod template; if the YAML changes, `kubectl apply`
will fail unless you delete the old Job.

Usage:
  scripts/k3s/models/init_shared_model_dirs.sh [--node-selector key=value]

Options:
  --node-selector  Optional nodeSelector as key=value (e.g. fluxibri.io/nfs-models=true)

Environment variables:
  NAMESPACE      Namespace (default: kubeai-system)
  JOB_NAME       Job name (default: model-storage-init)
  MANIFEST_PATH  Path to model-storage-setup.yaml
EOF
  exit 0
fi

while [[ $# -gt 0 ]]; do
  case "$1" in
    --node-selector) node_selector=$2; shift 2 ;;
    *) echo "error: unknown arg: $1" >&2; exit 2 ;;
  esac
done

if ! command -v kubectl >/dev/null 2>&1; then
  echo "error: kubectl not found" >&2
  exit 1
fi

kubectl -n "${namespace}" delete job "${job_name}" --ignore-not-found

if [[ -n ${node_selector} ]]; then
  if ! command -v jq >/dev/null 2>&1; then
    echo "error: jq not found (required for --node-selector)" >&2
    echo "hint: sudo apt install -y jq" >&2
    exit 1
  fi
  if [[ ${node_selector} != *"="* ]]; then
    echo "error: --node-selector must be key=value" >&2
    exit 2
  fi
  node_key=${node_selector%%=*}
  node_value=${node_selector#*=}
  if [[ -z ${node_key} || -z ${node_value} ]]; then
    echo "error: --node-selector must be key=value" >&2
    exit 2
  fi

  kubectl create -f "${manifest}" --dry-run=client -o json \
    | jq --arg ns "${namespace}" --arg name "${job_name}" --arg k "${node_key}" --arg v "${node_value}" \
      '.metadata.namespace=$ns | .metadata.name=$name | .spec.template.spec.nodeSelector[$k]=$v' \
    | kubectl apply -f -
else
  kubectl apply -f "${manifest}"
fi

echo "Applied Job ${namespace}/${job_name}"
echo "Logs: kubectl -n ${namespace} logs -f job/${job_name}"
