#!/bin/bash
set -e

# Best practice: Define output directories
GOGEN_DIR="internal/gen/proto/go"
PYGEN_DIR="internal/gen/proto/python"

# Clean previous generations
echo "▶ cleaning generated protobuf files"
rm -rf "$GOGEN_DIR"
rm -rf "$PYGEN_DIR"
mkdir -p "$GOGEN_DIR"
mkdir -p "$PYGEN_DIR"

# Generate Go files
echo "▶ regenerating Go protobuf files"
GOPATH=$(go env GOPATH)
PROTOC_GEN_GO_PATH="$GOPATH/bin/protoc-gen-go"
PROTOC_GEN_GO_GRPC_PATH="$GOPATH/bin/protoc-gen-go-grpc"

protoc -I. \
    --plugin=protoc-gen-go=$PROTOC_GEN_GO_PATH \
    --plugin=protoc-gen-go-grpc=$PROTOC_GEN_GO_GRPC_PATH \
    --go_out="$GOGEN_DIR" --go_opt=paths=source_relative \
    --go-grpc_out="$GOGEN_DIR" --go-grpc_opt=paths=source_relative \
    $(find proto -name '*.proto')

# Move proto files from proto/ subdirectory to root of $GOGEN_DIR
if [ -d "$GOGEN_DIR/proto" ]; then
    # Use find to handle nested directories gracefully
    find "$GOGEN_DIR/proto" -mindepth 2 -type f -exec mv -t "$GOGEN_DIR" {} +
    # Clean up the now-empty proto directory structure
    find "$GOGEN_DIR/proto" -type d -empty -delete
fi

# Generate Python files (optional, don't fail if grpc_tools not installed)
echo "▶ regenerating Python protobuf files"
if python3 -m grpc_tools.protoc -I. \
    --python_out="$PYGEN_DIR" \
    --grpc_python_out="$PYGEN_DIR" \
    $(find proto -name '*.proto') 2>/dev/null; then
    # Create __init__.py files for Python packages
    find "$PYGEN_DIR" -type d -exec touch {}/__init__.py \;
    echo "✅ Python protobuf generation complete."
else
    echo "⚠️  Python protobuf generation skipped (grpc_tools not installed)"
    echo "   Install with: pip3 install grpcio-tools"
fi

echo "✅ Go protobuf generation complete."
