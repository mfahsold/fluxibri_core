#!/usr/bin/env bash
set -euo pipefail

# Simple registry connectivity smoke test for developers and CI
# Checks both HTTP (IP) and HTTPS (DNS) endpoints and provides remediation hints.

REGISTRY_IP=${REGISTRY_IP:-192.168.1.12:5000}
REGISTRY_TLS=${REGISTRY_TLS:-registry.fluxibri.lan:5000}
IMAGE_NAME=${IMAGE_NAME:-fluxibri/registry-smoke}
TAG=${TAG:-smoketest}

say() { echo -e "$1"; }
pass() { say "✅ $1"; }
warn() { say "⚠️  $1"; }
fail() { say "❌ $1"; }

say "Registry smoke test\n  HTTP (IP):  http://${REGISTRY_IP}\n  HTTPS (DNS): https://${REGISTRY_TLS}"

# 1) HTTP catalog check (IP)
if curl -fsS --max-time 5 "http://${REGISTRY_IP}/v2/_catalog" >/dev/null; then
  pass "HTTP catalog reachable at ${REGISTRY_IP}"
else
  warn "HTTP catalog not reachable at ${REGISTRY_IP}"
  warn "- Ensure registry service is running and reachable on LAN"
fi

# 2) HTTPS base API check (DNS)
if curl -fsS --max-time 5 "https://${REGISTRY_TLS}/v2/" >/dev/null; then
  pass "TLS endpoint reachable at ${REGISTRY_TLS}"
else
  warn "TLS endpoint not reachable or CA not trusted: ${REGISTRY_TLS}"
  warn "- Install the cluster CA on your builder host"
  warn "- Or place CA at /etc/docker/certs.d/${REGISTRY_TLS}/ca.crt for Docker"
fi

# 3) Buildx cache ref sanity (localhost pitfalls)
if [[ "${FLUXIBRI_CACHE_REF:-}" =~ localhost:5000|127\.0\.0\.1:5000 ]]; then
  fail "FLUXIBRI_CACHE_REF points to localhost; remote builders cannot reach host-local registry."
  say  "Use REGISTRY_TLS=${REGISTRY_TLS} (TLS) or REGISTRY_IP=${REGISTRY_IP} (HTTP) instead."
fi

# 4) Optional tags listing on HTTP (does not require CA)
if command -v jq >/dev/null 2>&1; then
  curl -fsS "http://${REGISTRY_IP}/v2/_catalog" | jq -r '.repositories[]' 2>/dev/null | head -10 | sed 's/^/  • /' || true
fi

say "\nHints:"
say "- For BuildKit registry cache: --cache-to/from type=registry,ref=${REGISTRY_TLS}/${IMAGE_NAME}:buildcache (requires CA)"
say "- Avoid localhost in refs when using remote or docker-container builders."
