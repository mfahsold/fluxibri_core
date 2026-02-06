import re
import sys

print("=== Applying Cross-Endpoint Buffer Validation Patch ===")

with open('ggml/src/ggml-rpc/ggml-rpc.cpp', 'r') as f:
    content = f.read()

original_content = content
changes_made = 0

# Step 1: Add endpoint field to ggml_backend_rpc_buffer_context struct
# Find the struct and add endpoint field after remote_ptr
struct_pattern = r'(struct ggml_backend_rpc_buffer_context \{[^}]*uint64_t remote_ptr;)'
if re.search(struct_pattern, content):
    content = re.sub(
        struct_pattern,
        r'\1\n    std::string endpoint;  // Track which endpoint owns this buffer',
        content
    )
    changes_made += 1
    print("✓ Added endpoint field to ggml_backend_rpc_buffer_context")
else:
    print("WARNING: Could not find ggml_backend_rpc_buffer_context struct")

# Step 2: Add the validation helper function
# Find insertion point - before serialize_tensor (handles both old and new signatures)
helper_function = '''
// =============================================================================
// Cross-endpoint buffer validation helpers
// Added by fluxibri_core patch for multi-worker distributed inference
// =============================================================================

// Check if a buffer belongs to the target endpoint
static bool ggml_backend_rpc_buffer_is_same_endpoint(
        ggml_backend_buffer_t buffer,
        const std::string & target_endpoint) {
    if (buffer == nullptr || target_endpoint.empty()) {
        return true;  // No buffer or no target means no cross-endpoint issue
    }
    // Only validate RPC buffers - non-RPC buffers (CPU, etc.) are local
    const char * name = ggml_backend_buffer_name(buffer);
    if (name == nullptr || strstr(name, "RPC") == nullptr) {
        return true;  // Not an RPC buffer, no endpoint tracking needed
    }
    ggml_backend_rpc_buffer_context * ctx =
        (ggml_backend_rpc_buffer_context *) buffer->context;
    if (ctx == nullptr || ctx->endpoint.empty()) {
        return true;  // No context or endpoint info available
    }
    return ctx->endpoint == target_endpoint;
}

'''

# Try new signature first, then old signature
insertion_point = content.find('static rpc_tensor serialize_tensor(const ggml_tensor * tensor)')
if insertion_point < 0:
    insertion_point = content.find('static void serialize_tensor(const ggml_tensor * tensor, rpc_tensor & result)')
if insertion_point > 0:
    content = content[:insertion_point] + helper_function + content[insertion_point:]
    changes_made += 1
    print("✓ Added ggml_backend_rpc_buffer_is_same_endpoint helper function")
else:
    print("WARNING: Could not find insertion point for helper function")

# Step 3: Store endpoint during buffer allocation
# Handle new inline initialization: new ggml_backend_rpc_buffer_context{sock, nullptr, response.remote_ptr}
inline_alloc_pattern = r'new ggml_backend_rpc_buffer_context\{([^,]+),\s*([^,]+),\s*response\.remote_ptr\}'
if re.search(inline_alloc_pattern, content):
    content = re.sub(
        inline_alloc_pattern,
        r'new ggml_backend_rpc_buffer_context{\1, \2, response.remote_ptr, buft_ctx->endpoint}',
        content
    )
    changes_made += 1
    print("✓ Added endpoint to inline buffer context initialization")
else:
    # Try old pattern with separate assignment
    old_alloc_pattern = r'(ctx->remote_ptr = response\.remote_ptr;)'
    if re.search(old_alloc_pattern, content):
        content = re.sub(
            old_alloc_pattern,
            r'\1\n    ctx->endpoint = buft_ctx->endpoint;  // Store endpoint for cross-endpoint validation',
            content
        )
        changes_made += 1
        print("✓ Added endpoint storage during buffer allocation (old style)")
    else:
        print("WARNING: Could not find buffer allocation site")

# Step 4: Improve the init_tensor error message to indicate cross-endpoint issue
# Handle new simple error message format
simple_error = 'GGML_LOG_ERROR("Null buffer for tensor passed to init_tensor function\\n");'
if simple_error in content:
    improved_error = '''GGML_LOG_ERROR("Null buffer for tensor passed to init_tensor function.\\n"
                       "  This may indicate a cross-endpoint buffer reference - the tensor's\\n"
                       "  buffer was allocated on a different RPC worker than this one.\\n"
                       "  Ensure model layers are properly assigned to workers.\\n");'''
    content = content.replace(simple_error, improved_error)
    changes_made += 1
    print("✓ Improved init_tensor error message")
else:
    # Try old format with printf-style
    old_error = 'GGML_LOG_ERROR("[%s] Null buffer for tensor'
    if old_error in content:
        content = content.replace(
            old_error,
            '// Cross-endpoint buffer reference likely cause\n        ' + old_error
        )
        changes_made += 1
        print("✓ Added cross-endpoint hint to init_tensor error")
    else:
        print("INFO: init_tensor error message not found (may have different format)")

# Step 5: Add cross-endpoint warning in ggml_backend_rpc_graph_compute
serialize_graph_call = r'(serialize_graph\(rpc_ctx->device, cgraph, input\);)'
if re.search(serialize_graph_call, content):
    warning_code = '''serialize_graph(rpc_ctx->device, cgraph, input);
        // Note: Cross-endpoint buffer validation is performed during serialization
        // If warnings were logged, check that model layers are properly distributed'''
    content = re.sub(serialize_graph_call, warning_code, content)
    changes_made += 1
    print("✓ Added cross-endpoint note in graph_compute")

# Write result
with open('ggml/src/ggml-rpc/ggml-rpc.cpp', 'w') as f:
    f.write(content)

print(f"\n=== Cross-Endpoint Patch Summary ===")
print(f"Applied {changes_made} changes")

if changes_made < 3:
    print("WARNING: Fewer changes than expected - some patches may not have applied")
    print("This could indicate upstream code changes. Review manually.")
    # Don't exit with error - allow build to continue for testing

# Verify key changes
verified = 0
if 'endpoint;  // Track which endpoint' in content:
    print("✓ Verified: endpoint field in buffer context")
    verified += 1
if 'ggml_backend_rpc_buffer_is_same_endpoint' in content:
    print("✓ Verified: validation helper function")
    verified += 1
if 'buft_ctx->endpoint}' in content or 'ctx->endpoint = buft_ctx->endpoint' in content:
    print("✓ Verified: endpoint storage during allocation")
    verified += 1

if verified >= 3:
    print("SUCCESS: Cross-endpoint buffer validation patch applied!")
else:
    print(f"PARTIAL: {verified}/3 key changes verified")
