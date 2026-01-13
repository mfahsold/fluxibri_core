#!/bin/sh
# Simple smoke test helper for the Tekton pipeline
set -eux
EL_URL=${1:-http://localhost:8080/}
PAYLOAD='{"action":"opened","pull_request":{"head":{"sha":"smoketest"}},"repository":{"clone_url":"https://github.com/mfahsold/fluxibri_core.git"}}'
SECRET=${2:-}
if [ -n "$SECRET" ]; then
  SIG='sha256='$(echo -n "$PAYLOAD" | openssl dgst -sha256 -hmac "$SECRET" -r | awk '{print $1}')
  curl -v -H "X-GitHub-Event: pull_request" -H "X-Hub-Signature-256: $SIG" -H "Content-Type: application/json" -d "$PAYLOAD" "$EL_URL"
else
  curl -v -H "X-GitHub-Event: pull_request" -H "Content-Type: application/json" -d "$PAYLOAD" "$EL_URL"
fi
