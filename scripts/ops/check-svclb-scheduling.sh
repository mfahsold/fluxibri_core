#!/usr/bin/env bash
set -euo pipefail

# Quick diagnostic for svclb / klipper-lb hostPort scheduling conflicts
# Usage: ./scripts/ops/check-svclb-scheduling.sh

echo "Inspect klipper-lb daemonset status (kube-system)"
kubectl -n kube-system get daemonset klipper-lb -o jsonpath='{.status}' | jq || true

echo "\nList svclb/klipper pods and node assignments"
kubectl get pods -n kube-system -o wide | egrep 'klipper|svclb' || true

echo "\nCheck for Pending pods due to hostPort/ports conflicts (events)"
kubectl get events --all-namespaces --sort-by=.lastTimestamp | egrep -i 'hostport|free ports|0/\d+ nodes' | tail -n 50 || true

echo "\nSuggest nodes suitable for svclb (nodes without daemon pod using hostPort 80/443)"
# heuristic: find nodes that do not have a non-terminating pod with hostPort 80/443
kubectl get pods -A -o json | jq -r '.items[] | select(.spec.containers[]?.ports[]? != null) | {ns:.metadata.namespace, name:.metadata.name, node:.spec.nodeName, ports:.spec.containers[].ports[]} ' | sed -n '1,120p' || true

cat <<EOF
If you see Pending pods due to port collisions, recommended actions (non-disruptive):
- Pin svclb to a small set of nodes: scripts/ops/assign-svclb-nodes.sh <node1> <node2>
- Use the dev-slim overlay on developer clusters to avoid svclb on all nodes
- For production, ensure at least 2 dedicated nodes for hostPort services

See: deploy/k3s/overlays/dev-slim/ and deploy/k3s/overlays/dev/patches for examples.
EOF
