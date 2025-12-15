#!/usr/bin/env bash
set -euo pipefail

namespace=${NAMESPACE:-kubeai-system}
job_name=${JOB_NAME:-model-storage-init}
manifest=${MANIFEST_PATH:-/home/matthias/fluxibri_core/deploy/k3s/apps/shared-storage/model-storage-setup.yaml}

if [[ ${1:-} == "-h" || ${1:-} == "--help" ]]; then
  cat <<'EOF'
(Re)run the shared model directory init Job.

Why: Kubernetes Jobs have an immutable pod template; if the YAML changes, `kubectl apply`
will fail unless you delete the old Job.

Usage:
  scripts/k3s/models/init_shared_model_dirs.sh

Environment variables:
  NAMESPACE      Namespace (default: kubeai-system)
  JOB_NAME       Job name (default: model-storage-init)
  MANIFEST_PATH  Path to model-storage-setup.yaml
EOF
  exit 0
fi

if ! command -v kubectl >/dev/null 2>&1; then
  echo "error: kubectl not found" >&2
  exit 1
fi

kubectl -n "${namespace}" delete job "${job_name}" --ignore-not-found
kubectl apply -f "${manifest}"

echo "Applied Job ${namespace}/${job_name}"
echo "Logs: kubectl -n ${namespace} logs -f job/${job_name}"
