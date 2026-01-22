#!/usr/bin/env bash
set -euo pipefail

# Check registry NodePort reachability and provide safe port-forward fallback.
# Usage: ./scripts/ops/check-registry-nodeport.sh [NODEPORT_HOST[:PORT]]

HOST=${1:-127.0.0.1:30500}
TIMEOUT=${TIMEOUT:-5}

echo "Checking registry at http://$HOST/v2/ (timeout ${TIMEOUT}s)"
if curl -sS --max-time $TIMEOUT "http://$HOST/v2/" >/dev/null 2>&1; then
  echo "OK: registry reachable at $HOST"
  exit 0
fi

echo "WARN: registry not reachable at $HOST"

echo "Checking in-cluster registry service (cluster DNS) via ephemeral pod..."
if kubectl -n registry run --rm -i --restart=Never curl-test --image=curlimages/curl:8.4.0 -- curl -sS --max-time $TIMEOUT http://registry:5000/v2/_catalog >/dev/null 2>&1; then
  echo "OK: in-cluster registry service reachable (registry:5000)"
else
  echo "ERROR: in-cluster registry service not reachable or returned error"
fi

cat <<EOF
Workarounds:
- If NodePort is blocked on your host, run:
    kubectl -n registry port-forward svc/registry 5000:5000 &
  then use http://127.0.0.1:5000 as registry address.
- To mirror images from within cluster (works around host networking issues):
    kubectl -n registry run --rm -i --restart=Never mirror --image=quay.io/skopeo/stable -- /bin/sh -c "skopeo copy --all docker://SOURCE docker://DEST"

See: deploy/k3s/config-global.yaml and docs/2_how-to/deploy/montage-developer-quickstart.md
EOF
