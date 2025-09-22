#!/usr/bin/env bash
set -euo pipefail

# Generate Fluxibri interface documentation (CLI + gRPC)
# Usage:
#   scripts/generate_interface_docs.sh cli   # only CLI docs
#   scripts/generate_interface_docs.sh grpc  # only gRPC docs
#   scripts/generate_interface_docs.sh all   # both

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")"/.. && pwd)"
OUT_CLI="$ROOT_DIR/docs/technical/reference/generated/cli"
OUT_GRPC="$ROOT_DIR/docs/technical/reference/generated/grpc"

mkdir -p "$OUT_CLI" "$OUT_GRPC"

task="${1:-all}"

gen_cli() {
  echo "▶ Generating CLI docs into $OUT_CLI" >&2
  (
    cd "$ROOT_DIR"
    # Build a local binary to ensure subcommands are recognized reliably
    go build -o build/fluxibri ./cmd/fluxibri
    ./build/fluxibri docgen cli --out "$OUT_CLI"
  )
}

ensure_protoc_gen_doc() {
  if ! command -v protoc-gen-doc >/dev/null 2>&1; then
    echo "• Installing protoc-gen-doc (requires Go) …" >&2
    GOBIN="$(go env GOPATH)/bin" go install github.com/pseudomuto/protoc-gen-doc/cmd/protoc-gen-doc@latest
  fi
}

gen_grpc() {
  echo "▶ Generating gRPC docs into $OUT_GRPC" >&2
  ensure_protoc_gen_doc
  # One Markdown per proto file
  shopt -s globstar nullglob
  local protos=("$ROOT_DIR"/proto/**/*.proto)
  if ((${#protos[@]} == 0)); then
    echo "No .proto files found under proto/" >&2
    return 0
  fi
  for f in "${protos[@]}"; do
    base="$(basename "$f" .proto)"
    echo "  - $base.proto" >&2
    protoc \
      -I "$ROOT_DIR/proto" -I "$ROOT_DIR" \
      --doc_out="$OUT_GRPC" \
      --doc_opt=markdown,"${base}.md" \
      "$f"
  done
}

case "$task" in
  cli) gen_cli ;;
  grpc) gen_grpc ;;
  all) gen_cli; gen_grpc ;;
  *) echo "Usage: $0 [cli|grpc|all]" >&2; exit 2 ;;
esac

echo "✔ Done." >&2
