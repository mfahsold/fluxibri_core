#!/usr/bin/env bash
# -----------------------------------------------------------------------------
#  run_everything.sh – start dev stack with helpful pre-flight checks
# -----------------------------------------------------------------------------
set -euo pipefail
trap 'echo "\n❌ run stopped @ $LINENO: $BASH_COMMAND" >&2' ERR

# Source .env if present so variable references are expanded
if [[ -f .env ]]; then
  set -a
  source .env
  set +a
fi

need() { command -v "$1" &>/dev/null || { echo "❌ '$1' missing" >&2; return 1; }; }
missing=0

need go || missing=1

# Redis server required when not skipped via env
if [[ "${REDIS_SKIP_START:-}" != 1 && "${REDIS_SKIP_START:-}" != "true" ]]; then
  redis_bin=${REDIS_SERVER_BIN:-redis-server}
  command -v "$redis_bin" &>/dev/null || {
    echo "❌ '$redis_bin' not found. Install Redis or set REDIS_SERVER_BIN" >&2
    missing=1
  }
fi

# run tests unless --skip-tests passed
skip_py=0
for arg in "$@"; do [[ $arg == --skip-tests ]] && skip_py=1; done
if (( !skip_py )); then
  need python3 || missing=1
fi

case $(uname -m) in
  x86_64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) ARCH=amd64 ;;
esac
lib="third_party/go-llama.cpp/build/${ARCH}/libbinding.a"
if [[ ! -f $lib ]]; then
  echo "❌ $lib missing. Run scripts/setup_llama_cpp.sh first" >&2
  missing=1
fi

(( missing )) && exit 1

libdir=$(realpath "third_party/go-llama.cpp/build/${ARCH}")
export CGO_LDFLAGS="-L${libdir} -lbinding -pthread"

exec go run ./cmd/fluxibri dev-up "$@"
