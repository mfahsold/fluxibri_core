#!/bin/bash
# Apply RPC error handling fix to llama.cpp
# Author: Matthias Fahsold <mfahsold@googlemail.com>
# This fixes GGML_ASSERT crashes in distributed inference

set -e

RPC_FILE="ggml/src/ggml-rpc/ggml-rpc.cpp"

if [ ! -f "$RPC_FILE" ]; then
    echo "Error: $RPC_FILE not found. Run from llama.cpp root directory."
    exit 1
fi

echo "Applying RPC error handling fix..."

# Backup original
cp "$RPC_FILE" "${RPC_FILE}.orig"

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

# 3. Modify the client-side graph_compute to handle responses
# This is more complex, so we'll use a Python script for precise patching

echo "Patch applied. Note: Full client-side changes require manual review."
echo "Key changes:"
echo "  - GGML_ASSERT replaced with error logging (server won't crash)"
echo "  - Response structs added for future bidirectional error handling"

# Verify patch was applied
if grep -q "graph compute failed with status" "$RPC_FILE"; then
    echo "✓ Server-side error handling patch verified"
else
    echo "✗ Patch verification failed"
    exit 1
fi
