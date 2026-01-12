#!/bin/sh
# Simple healthcheck for canary image
# Returns 0 always (this container is a canary smoke test)
set -e
# Basic check: shell exists
if [ -n "$(command -v sh)" ]; then
  exit 0
fi
exit 1
