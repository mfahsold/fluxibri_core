#!/usr/bin/env bash
set -euo pipefail

# Lightweight diagnostic script to collect registry/network/troubleshooting info
# Usage: scripts/ops/registry-troubleshoot.sh [registry-host:port]

REGISTRY=${1:-192.168.1.12:30500}
OUTDIR=${OUTDIR:-/tmp/registry-troubleshoot-$(date +%s)}
mkdir -p "$OUTDIR"

echo "[check] registry: $REGISTRY"
echo "registry: $REGISTRY" > "$OUTDIR/summary.txt"

# Use the registry-healthcheck for endpoint checks (JSON)
echo "== registry-healthcheck (json) ==" > "$OUTDIR/healthcheck.json"
FLUXIBRI_REGISTRY="$REGISTRY" CLUSTERIP_REGISTRY="$REGISTRY" bash "$(cd "$(dirname "$0")/../" && pwd)/registry-healthcheck.sh" --json --timeout 5 | tee "$OUTDIR/healthcheck.json"

# Also keep quick raw curls for debug
echo "== curl http ==" > "$OUTDIR/curl_http.txt"
curl -v --max-time 5 "http://$REGISTRY/v2/_catalog" &>> "$OUTDIR/curl_http.txt" || true

echo "== curl https ==" > "$OUTDIR/curl_https.txt"
curl -v --max-time 5 "https://$REGISTRY/v2/_catalog" &>> "$OUTDIR/curl_https.txt" || true

# Kernel networking checks
echo "== sysctl net.ipv4.ip_forward ==" > "$OUTDIR/sysctl.txt"
sysctl net.ipv4.ip_forward &>> "$OUTDIR/sysctl.txt" || true

# nft/iptable rules (if available)
if command -v nft >/dev/null 2>&1; then
  echo "== nft list ruleset ==" > "$OUTDIR/nft_list.txt"
  sudo nft list ruleset &>> "$OUTDIR/nft_list.txt" || true
fi

if command -v iptables >/dev/null 2>&1; then
  echo "== iptables -t nat -S ==" > "$OUTDIR/iptables_nat.txt"
  sudo iptables -t nat -S &>> "$OUTDIR/iptables_nat.txt" || true
fi

# kube-proxy & kubelet status (if kubectl available)
if command -v kubectl >/dev/null 2>&1; then
  echo "== kube-proxy pods ==" > "$OUTDIR/kube_proxy.txt"
  kubectl get pods -n kube-system -l k8s-app=kube-proxy -o wide &>> "$OUTDIR/kube_proxy.txt" || true

  echo "== try in-cluster curl pod ==" > "$OUTDIR/kubectl_curl.txt"
  kubectl run --rm -i --restart=Never curl-test --image=curlimages/curl --command -- sh -c "curl -vk https://$REGISTRY/v2/_catalog" &>> "$OUTDIR/kubectl_curl.txt" || true
fi

# Print summary
echo "Collected diagnostics in $OUTDIR"
ls -l "$OUTDIR"

echo "Done"
