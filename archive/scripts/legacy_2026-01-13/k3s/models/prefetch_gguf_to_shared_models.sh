#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'EOF'
Prefetch a GGUF model into the cluster's shared RWX model cache PVC.

This creates a short-lived Kubernetes Job that downloads a file into:
  /models/gguf/llm/<dest_rel>

Usage:
  scripts/k3s/models/prefetch_gguf_to_shared_models.sh --url <https-url> --dest <relative-path.gguf>

Options:
  --url        HTTPS URL to a .gguf file
  --dest       Relative path under /models/gguf/llm/ (e.g. qwen2.5-32b/q4_k_m/model.gguf)
  --sha256     Optional expected sha256
  --namespace  Namespace (default: kubeai-system)
  --pvc        PVC name (default: shared-models-cache)
  --node-selector Optional nodeSelector as key=value (e.g. fluxibri.io/nfs-models=true)

Examples:
  scripts/k3s/models/prefetch_gguf_to_shared_models.sh \
    --url "https://example.invalid/model.gguf" \
    --dest "qwen2.5-32b-instruct/q4_k_m/model.gguf"
EOF
}

namespace=kubeai-system
pvc=shared-models-cache
url=
dest=
sha256=
node_selector=

while [[ $# -gt 0 ]]; do
  case "$1" in
    -h|--help) usage; exit 0 ;;
    --namespace) namespace=$2; shift 2 ;;
    --pvc) pvc=$2; shift 2 ;;
    --url) url=$2; shift 2 ;;
    --dest) dest=$2; shift 2 ;;
    --sha256) sha256=$2; shift 2 ;;
    --node-selector) node_selector=$2; shift 2 ;;
    *) echo "error: unknown arg: $1" >&2; usage; exit 2 ;;
  esac
done

if [[ -z ${url} || -z ${dest} ]]; then
  usage
  exit 2
fi

if ! command -v kubectl >/dev/null 2>&1; then
  echo "error: kubectl not found" >&2
  exit 1
fi

# Job name must be a DNS label
job_suffix=$(echo "${dest}" | tr '[:upper:]/._' '[:lower:]---' | sed -E 's/[^a-z0-9-]+/-/g; s/^-+//; s/-+$//' | cut -c1-40 | sed -E 's/-+$//')
if [[ -z ${job_suffix} ]]; then
  echo "error: derived job name is empty; choose a different --dest" >&2
  exit 2
fi
job_name="prefetch-gguf-${job_suffix}"

dest_abs="/models/gguf/llm/${dest}"
dest_dir=$(dirname "${dest_abs}")

node_selector_yaml=""
if [[ -n ${node_selector} ]]; then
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
  node_selector_yaml=$(cat <<EOF
      nodeSelector:
        ${node_key}: "${node_value}"
EOF
  )
fi

cat <<YAML | kubectl apply -f -
apiVersion: batch/v1
kind: Job
metadata:
  name: ${job_name}
  namespace: ${namespace}
spec:
  backoffLimit: 2
  template:
    spec:
${node_selector_yaml}
      restartPolicy: Never
      containers:
        - name: fetch
          image: curlimages/curl:8.6.0
          securityContext:
            runAsUser: 0
            runAsGroup: 0
          command: ["/bin/sh", "-lc"]
          args:
            - |
              set -euo pipefail
              mkdir -p "${dest_dir}"
              echo "Downloading to: ${dest_abs}"
              curl -L --fail --retry 3 --retry-delay 2 -o "${dest_abs}.partial" "${url}"
              mv "${dest_abs}.partial" "${dest_abs}"
              ls -lh "${dest_abs}"
              if [ -n "${sha256}" ]; then
                echo "${sha256}  ${dest_abs}" | sha256sum -c -
              fi
          volumeMounts:
            - name: models
              mountPath: /models
      volumes:
        - name: models
          persistentVolumeClaim:
            claimName: ${pvc}
YAML

echo "Applied Job ${namespace}/${job_name}"
echo "Follow logs: kubectl -n ${namespace} logs -f job/${job_name}"
