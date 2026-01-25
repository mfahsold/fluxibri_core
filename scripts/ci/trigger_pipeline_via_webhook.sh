#!/usr/bin/env bash
# Send a test GitHub webhook payload to the EventListener with HMAC signature
set -euo pipefail
if [ "$#" -lt 3 ]; then
  echo "Usage: $0 <url> <secret> <payload_file>"
  exit 2
fi
URL="$1"
SECRET="$2"
PAYLOAD_FILE="$3"
BODY=$(cat "$PAYLOAD_FILE")
SIG='sha256='$(echo -n "$BODY" | openssl dgst -sha256 -hmac "$SECRET" -r | awk '{print $1}')
curl -v -H "X-GitHub-Event: push" -H "X-Hub-Signature-256: $SIG" -H "Content-Type: application/json" -d "$BODY" "$URL"
