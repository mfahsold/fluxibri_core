#!/usr/bin/env bash
# Idempotent helper to attempt recovery of node-local-dns on k3s nodes.
# Usage: sudo ./fix-node-local-dns.sh [--dry-run] [node1 node2 ...]
# - If no nodes provided, runs against all Ready nodes in the cluster (EXCEPT control-plane by default).
# - Designed for on-prem clusters where kernel modules may be missing after a reboot.

set -euo pipefail
DRY_RUN=0
if [[ "${1-}" == "--dry-run" ]]; then
  DRY_RUN=1
  shift || true
fi
TARGETS=("$@")
if [[ ${#TARGETS[@]} -eq 0 ]]; then
  # default: all non-control-plane Ready nodes
  mapfile -t TARGETS < <(kubectl get nodes -o jsonpath='{range .items[?(@.status.conditions[?(@.type=="Ready")].status=="True")]}{.metadata.name} {end}' | tr ' ' '\n' | grep -v control-plane || true)
fi
if [[ ${#TARGETS[@]} -eq 0 ]]; then
  echo "No target nodes found; exiting." >&2
  exit 0
fi

echo "Targets: ${TARGETS[*]}"
for n in "${TARGETS[@]}"; do
  echo "\n--- $n: checking prerequisites ---"
  if [[ $DRY_RUN -eq 1 ]]; then
    echo "DRY-RUN: would ssh $n and run module checks + restart k3s-agent + delete node-local-dns pod"
    continue
  fi

  echo "Attempting to load conntrack/xt modules on $n (requires sudo)"
  ssh -o BatchMode=yes -o ConnectTimeout=10 "$n" \
    "sudo modprobe nf_conntrack nf_conntrack_netlink xt_conntrack xt_CT iptable_raw iptable_filter || true; sudo sysctl -w net.netfilter.nf_conntrack_max=131072 || true"

  echo "Restarting k3s agent on $n"
  ssh -o BatchMode=yes -o ConnectTimeout=10 "$n" "sudo systemctl restart k3s-agent.service || sudo systemctl restart k3s.service || sudo systemctl restart kubelet.service"

  echo "Forcing node-local-dns pod recreation on $n (kubectl executed from control-plane)"
  POD=$(kubectl -n kube-system get pods -l k8s-app=node-local-dns -o jsonpath='{.items[?(@.spec.nodeName=="'"$n"'" )].metadata.name}' || true)
  if [[ -n "$POD" ]]; then
    kubectl -n kube-system delete pod "$POD" --wait=false || true
    echo "Deleted $POD (will be recreated by DaemonSet)"
  else
    echo "No node-local-dns pod currently scheduled on $n"
  fi

  echo "Waiting 10s for pods to stabilize..."
  sleep 10
  kubectl -n kube-system get pod -l k8s-app=node-local-dns -o wide | sed -n '1,120p'
  echo "Run: kubectl -n kube-system logs <pod> -c node-cache --tail=120 to inspect remaining errors."
done

echo "\nIf modules cannot be loaded on a node, either (a) reboot the host with a kernel that contains conntrack/xt modules, or (b) cordon the node and run workloads on healthy nodes while you repair it. See docs/2_how-to/deploy/montage-preview-slo.md#troubleshooting for step-by-step guidance." 