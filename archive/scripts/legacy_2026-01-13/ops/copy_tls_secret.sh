#!/usr/bin/env bash
set -euo pipefail

NS=${K8S_NS:-kubeai-system}
SRC=${1:-openwebui-tls}
TARGET=${2:-fluxibri-wildcard-tls}
FORCE=${FORCE:-0}

if ! command -v kubectl &>/dev/null; then
  echo "kubectl not found"; exit 1
fi

if ! kubectl get secret -n "$NS" "$SRC" &>/dev/null; then
  echo "Source secret $SRC not found in namespace $NS"; exit 1
fi

if kubectl get secret -n $NS $TARGET &>/dev/null; then
  if [ "$FORCE" -eq 0 ]; then
    echo "Target secret already exists: $TARGET (use FORCE=1 to overwrite)"
    exit 0
  else
    echo "Overwriting target secret: $TARGET"
    kubectl delete secret -n $NS $TARGET || true
  fi
fi

crt=$(kubectl get secret -n $NS $SRC -o jsonpath='{.data.tls\.crt}')
key=$(kubectl get secret -n $NS $SRC -o jsonpath='{.data.tls\.key}')

tmpdir=$(mktemp -d)
echo "$crt" | base64 -d > "$tmpdir/tls.crt"
echo "$key" | base64 -d > "$tmpdir/tls.key"

kubectl create secret tls -n $NS $TARGET --cert="$tmpdir/tls.crt" --key="$tmpdir/tls.key" --dry-run=client -o yaml | kubectl apply -f -

rm -rf "$tmpdir"
echo "Created secret: $TARGET in namespace $NS"
