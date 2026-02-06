import re
import sys

with open('ggml/src/ggml-rpc/ggml-rpc.cpp', 'r') as f:
    lines = f.readlines()

# Step 1: Find the RPC_STATUS_ASSERT definition line and add macros after it
macros_inserted = False
new_macros = '''
// Graceful error handling macros for RPC - log and return appropriate values
// These replace RPC_STATUS_ASSERT in functions where graceful degradation is preferred
// Added by fluxibri_core RPC patch - see https://github.com/ggml-org/llama.cpp/issues/11929
#define RPC_CHECK_VOID(x) \\
    if (!(x)) { GGML_LOG_ERROR("[RPC] Communication failed in %s\\n", __func__); return; }
#define RPC_CHECK_BOOL(x) \\
    if (!(x)) { GGML_LOG_ERROR("[RPC] Communication failed in %s\\n", __func__); return false; }
#define RPC_CHECK_STATUS(x) \\
    if (!(x)) { GGML_LOG_ERROR("[RPC] Communication failed in %s\\n", __func__); return GGML_STATUS_FAILED; }
#define RPC_CHECK_PTR(x) \\
    if (!(x)) { GGML_LOG_ERROR("[RPC] Communication failed in %s\\n", __func__); return nullptr; }
#define RPC_CHECK_SIZE(x, default_val) \\
    if (!(x)) { GGML_LOG_ERROR("[RPC] Communication failed in %s\\n", __func__); return default_val; }
#define RPC_CHECK_UINT(x, default_val) \\
    if (!(x)) { GGML_LOG_ERROR("[RPC] Communication failed in %s\\n", __func__); return default_val; }
#define RPC_CHECK_OUTPARAM(x, cleanup_code) \\
    if (!(x)) { GGML_LOG_ERROR("[RPC] Communication failed in %s\\n", __func__); cleanup_code; return; }

'''

for i, line in enumerate(lines):
    if '#define RPC_STATUS_ASSERT(x)' in line:
        lines[i] = line + new_macros
        macros_inserted = True
        print(f"Inserted macros after line {i+1}")
        break

if not macros_inserted:
    print("ERROR: Could not find RPC_STATUS_ASSERT definition")
    sys.exit(1)

# Step 2: Identify each function by scanning backwards from RPC_STATUS_ASSERT lines
# Map each RPC_STATUS_ASSERT location to the appropriate replacement
def find_function_at_line(lines, line_idx):
    """Find the function name that contains the given line by scanning backwards."""
    brace_depth = 0
    for i in range(line_idx, -1, -1):
        line = lines[i]
        # Count braces (simplified - just for function detection)
        brace_depth += line.count('}') - line.count('{')
        # Look for function signature pattern when we're at depth 0 or just entered function
        if brace_depth <= 0:
            # Match function definitions like: static void func_name(...) {
            match = re.search(r'\b((?:static\s+)?(?:enum\s+)?\w+(?:\s*\*)?)\s+(\w+)\s*\([^)]*\)\s*\{?\s*$', line)
            if match:
                return match.group(2)
            # Also try multiline case where { is on next line
            match = re.search(r'\b((?:static\s+)?(?:enum\s+)?\w+(?:\s*\*)?)\s+(\w+)\s*\([^)]*\)\s*$', line)
            if match:
                return match.group(2)
    return None

# Replacement rules by function name (function -> replacement)
replacement_rules = {
    'check_server_version': 'RPC_CHECK_BOOL(status)',
    'ggml_backend_rpc_buffer_free_buffer': 'RPC_CHECK_VOID(status)',
    'ggml_backend_rpc_buffer_get_base': 'RPC_CHECK_PTR(status)',
    'ggml_backend_rpc_buffer_init_tensor': 'RPC_CHECK_STATUS(status)',
    'ggml_backend_rpc_buffer_set_tensor': 'RPC_CHECK_VOID(status)',
    'ggml_backend_rpc_buffer_get_tensor': 'RPC_CHECK_VOID(status)',
    'ggml_backend_rpc_buffer_cpy_tensor': 'RPC_CHECK_BOOL(status)',
    'ggml_backend_rpc_buffer_clear': 'RPC_CHECK_VOID(status)',
    'ggml_backend_rpc_buffer_type_alloc_buffer': 'RPC_CHECK_PTR(status)',
    'ggml_backend_rpc_buffer_type_get_alloc_size': 'RPC_CHECK_SIZE(status, ggml_nbytes(tensor))',
    'ggml_backend_rpc_graph_compute': 'RPC_CHECK_STATUS(status)',
    'get_alignment': 'RPC_CHECK_SIZE(status, 1)',
    'get_max_size': 'RPC_CHECK_SIZE(status, 0)',
    'get_device_memory': 'RPC_CHECK_OUTPARAM(status, (*free = 0, *total = 0))',
    'ggml_backend_rpc_get_device_count': 'RPC_CHECK_UINT(status, 0)',
}

# Find all RPC_STATUS_ASSERT(status) lines and replace them
replaced_count = 0
for i, line in enumerate(lines):
    if 'RPC_STATUS_ASSERT(status)' in line:
        func_name = find_function_at_line(lines, i)
        if func_name and func_name in replacement_rules:
            replacement = replacement_rules[func_name]
            lines[i] = line.replace('RPC_STATUS_ASSERT(status)', replacement)
            replaced_count += 1
            print(f"Line {i+1}: Replaced in {func_name} -> {replacement}")
        else:
            print(f"Line {i+1}: WARNING - Unknown function '{func_name}', keeping RPC_STATUS_ASSERT")

# Write result
with open('ggml/src/ggml-rpc/ggml-rpc.cpp', 'w') as f:
    f.writelines(lines)

# Count results
content = ''.join(lines)
check_count = content.count('RPC_CHECK_')
remaining_assert = content.count('RPC_STATUS_ASSERT(status)')

print(f"\n=== Patch Summary ===")
print(f"Applied {replaced_count} replacements ({check_count} RPC_CHECK macros in file)")
print(f"Remaining RPC_STATUS_ASSERT(status) calls: {remaining_assert}")

if replaced_count < 15:
    print("WARNING: Fewer replacements than expected (should be ~17)!")
    sys.exit(1)
print("SUCCESS: Patch applied successfully!")
