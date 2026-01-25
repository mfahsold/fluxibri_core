#!/usr/bin/env bash
set -euo pipefail

# Guard to prevent deploying to the wrong Kubernetes cluster.
# Default expectation: the Fluxibri control-plane API server at https://control-plane.local:6443.
# Override expected server with KUBE_GUARD_EXPECT_SERVER or disable with SKIP_KUBE_GUARD=1.
# Allow intentional mismatches with KUBE_GUARD_ALLOW_MISMATCH=1.

if [ "${SKIP_KUBE_GUARD:-0}" = "1" ]; then
  echo "[kubecontext-guard] SKIP_KUBE_GUARD=1 set; skipping context guard."
  exit 0
fi

expected_server=${KUBE_GUARD_EXPECT_SERVER:-https://control-plane.local:6443}
allow_mismatch=${KUBE_GUARD_ALLOW_MISMATCH:-0}

current_context=$(kubectl config current-context 2>/dev/null || true)
current_server=$(kubectl config view --minify -o jsonpath='{.clusters[0].cluster.server}' 2>/dev/null || true)

if [ -z "$current_context" ]; then
  echo "[kubecontext-guard] ERROR: No current kube context configured. Set KUBECONFIG or run kubectl config use-context <ctx>." >&2
  exit 1
fi

if [ -z "$current_server" ]; then
  echo "[kubecontext-guard] ERROR: Unable to detect cluster server for context '$current_context'." >&2
  exit 1
fi

echo "[kubecontext-guard] Context: $current_context"
echo "[kubecontext-guard] API server: $current_server"

auth_hint="Set KUBE_GUARD_ALLOW_MISMATCH=1 to override, or set KUBE_GUARD_EXPECT_SERVER=<url> to update the expected value."

if [ -n "$expected_server" ] && [ "$current_server" != "$expected_server" ] && [ "$allow_mismatch" != "1" ]; then
  echo "[kubecontext-guard] ERROR: Cluster server mismatch." >&2
  echo "[kubecontext-guard] Expected: $expected_server" >&2
  echo "[kubecontext-guard] Actual:   $current_server" >&2
  echo "[kubecontext-guard] $auth_hint" >&2
  exit 1
fi

echo "[kubecontext-guard] OK: context matches expected cluster."
