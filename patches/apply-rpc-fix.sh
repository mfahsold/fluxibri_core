#!/bin/bash
# Apply RPC fixes to llama.cpp
# Author: Matthias Fahsold <mfahsold@googlemail.com>
#
# This script applies two patches:
# 1. Graceful error handling - fixes GGML_ASSERT crashes in distributed inference
# 2. Cross-endpoint buffer validation - detects cross-worker buffer reference issues
#
# For production builds, use Dockerfile.rpc-patched which includes both patches
# with Python-based patching for better reliability.

set -e

RPC_FILE="ggml/src/ggml-rpc/ggml-rpc.cpp"

if [ ! -f "$RPC_FILE" ]; then
    echo "Error: $RPC_FILE not found. Run from llama.cpp root directory."
    exit 1
fi

echo "=== Applying RPC Fixes ==="
echo ""

# Backup original
cp "$RPC_FILE" "${RPC_FILE}.orig"

echo "Patch 1: Graceful Error Handling"
echo "---------------------------------"

# 1. Add response structs after rpc_msg_graph_recompute_req
sed -i '/^struct rpc_msg_graph_recompute_req {/,/^};/ {
    /^};/ a\
\
// Response structs for graph compute operations (added by fluxibri patch)\
struct rpc_msg_graph_compute_rsp {\
    int32_t status;  // ggml_status\
};\
\
struct rpc_msg_graph_recompute_rsp {\
    int32_t status;  // ggml_status\
};
}' "$RPC_FILE"

# 2. Replace GGML_ASSERT in graph_compute with graceful error handling
sed -i 's/GGML_ASSERT(status == GGML_STATUS_SUCCESS && "Unsuccessful graph computations are not supported with RPC");/if (status != GGML_STATUS_SUCCESS) { GGML_LOG_ERROR("[%s] graph compute failed with status %d\\n", __func__, status); }/g' "$RPC_FILE"

# Verify patch 1
if grep -q "graph compute failed with status" "$RPC_FILE"; then
    echo "✓ Server-side error handling patch verified"
else
    echo "✗ Patch 1 verification failed"
    exit 1
fi

echo ""
echo "Patch 2: Cross-Endpoint Buffer Validation"
echo "------------------------------------------"

# 3. Add endpoint field to ggml_backend_rpc_buffer_context
sed -i '/struct ggml_backend_rpc_buffer_context {/,/};/ {
    /uint64_t remote_ptr;/ a\
    std::string endpoint;  // Track which endpoint owns this buffer
}' "$RPC_FILE"

# 4. Store endpoint during buffer allocation
sed -i 's/ctx->remote_ptr = response\.remote_ptr;/ctx->remote_ptr = response.remote_ptr;\n    ctx->endpoint = buft_ctx->endpoint;  \/\/ Store endpoint for cross-endpoint validation/g' "$RPC_FILE"

# Verify patch 2
if grep -q "ctx->endpoint = buft_ctx->endpoint" "$RPC_FILE"; then
    echo "✓ Cross-endpoint buffer validation patch verified"
else
    echo "✗ Patch 2 verification failed (this patch requires Python script for full implementation)"
    echo "  For full patch, use Dockerfile.rpc-patched or run the Python patching scripts"
fi

echo ""
echo "=== Patch Summary ==="
echo "Applied patches:"
echo "  1. GGML_ASSERT replaced with error logging (server won't crash)"
echo "  2. Response structs added for bidirectional error handling"
echo "  3. Endpoint tracking added to buffer context"
echo ""
echo "Note: For complete cross-endpoint validation with warning messages,"
echo "use Dockerfile.rpc-patched which includes Python-based patching."
echo ""
echo "References:"
echo "  - https://github.com/ggml-org/llama.cpp/issues/11929"
echo "  - https://github.com/ggml-org/llama.cpp/discussions/15873"
