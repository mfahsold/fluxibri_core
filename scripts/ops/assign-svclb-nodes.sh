#!/usr/bin/env bash
# Idempotent helper to pin the k3s svclb-dnsmasq DaemonSet to a small set of nodes.
# Usage:
#   sudo ./assign-svclb-nodes.sh node1 node2          # label nodes + patch DS
#   sudo ./assign-svclb-nodes.sh --revert             # remove nodeSelector and labels
# If no nodes provided, picks two Ready non-control-plane nodes.

set -euo pipefail
REVERT=0
if [[ ${1-} == "--revert" ]]; then
  REVERT=1
  shift || true
fi
TARGETS=("$@")
if [[ ${#TARGETS[@]} -eq 0 && $REVERT -eq 0 ]]; then
  mapfile -t TARGETS < <(kubectl get nodes --no-headers -o custom-columns=NAME:.metadata.name,ROLES:.metadata.labels | awk '{print $1}' | grep -v control-plane | head -n 2)
fi

DS_NAME=$(kubectl -n kube-system get daemonset -l svccontroller.k3s.cattle.io/svcname=dnsmasq -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || true)
if [[ -z "$DS_NAME" ]]; then
  echo "Error: could not find svclb-dnsmasq daemonset (label svccontroller.k3s.cattle.io/svcname=dnsmasq)." >&2
  kubectl -n kube-system get daemonset -o wide | egrep 'dns|svclb' || true
  exit 2
fi

if [[ $REVERT -eq 1 ]]; then
  echo "Reverting svclb placement: removing nodeSelector from $DS_NAME and unlabeling nodes..."
  kubectl -n kube-system patch daemonset "$DS_NAME" --type='json' -p='[{"op":"remove","path":"/spec/template/spec/nodeSelector"}]' || true
  for n in "${TARGETS[@]}"; do
    echo "Removing label fluxibri.ai/svclb from $n (if present)"
    kubectl label node "$n" fluxibri.ai/svclb- --ignore-not-found || true
  done
  echo "Waiting for rollout to settle..."
  kubectl -n kube-system rollout status daemonset/$DS_NAME --timeout=120s || true
  kubectl -n kube-system get pods -l app=svclb-dnsmasq -o wide || true
  exit 0
fi

echo "Target nodes: ${TARGETS[*]}"
for n in "${TARGETS[@]}"; do
  echo "Labeling node $n: fluxibri.ai/svclb=true"
  kubectl label node "$n" fluxibri.ai/svclb=true --overwrite
done

# Patch the DaemonSet to only schedule on labeled nodes and use the internal registry image (idempotent)
read -r -d '' PATCH <<'EOF' || true
spec:
  template:
    spec:
      nodeSelector:
        fluxibri.ai/svclb: "true"
      containers:
      - name: lb-udp-53
        image: registry.registry.svc.cluster.local:5000/rancher/klipper-lb:v0.4.13
      - name: lb-tcp-53
        image: registry.registry.svc.cluster.local:5000/rancher/klipper-lb:v0.4.13
EOF

echo "Patching daemonset $DS_NAME to pin to labeled nodes and use mirrored image..."
# Use a strategic merge patch that only inserts the nodeSelector and image fields
kubectl -n kube-system patch daemonset "$DS_NAME" --type='strategic' -p "$(cat <<YAML
{"spec":{"template":{"spec":{"nodeSelector":{"fluxibri.ai/svclb":"true"},"containers":[{"name":"lb-udp-53","image":"registry.registry.svc.cluster.local:5000/rancher/klipper-lb:v0.4.13"},{"name":"lb-tcp-53","image":"registry.registry.svc.cluster.local:5000/rancher/klipper-lb:v0.4.13"}]}}}}
YAML
)"

echo "Waiting for daemonset rollout to complete..."
kubectl -n kube-system rollout status daemonset/$DS_NAME --timeout=120s

echo "svclb placement complete. Current pods:"
kubectl -n kube-system get pods -l app=svclb-dnsmasq -o wide

echo "To revert: sudo ./scripts/ops/assign-svclb-nodes.sh --revert <nodes>"
