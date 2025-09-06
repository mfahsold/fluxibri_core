// Minimal BitNet C API stub for cgo integration
// This is a placeholder that simulates a model which streams a few tokens.
#pragma once

#include <stdbool.h>

#ifdef __cplusplus
extern "C" {
#endif

typedef struct bitnet_context bitnet_context;

// Streaming callback type. Return false to stop generation.
typedef bool (*bitnet_stream_cb)(const char* token, void* user_data);

// Initialize a BitNet context for the given (fake) model path. Returns NULL on error.
bitnet_context* bitnet_init(const char* model_path);

// Generate tokens for the given prompt and invoke the streaming callback.
// Returns 0 on success, non-zero on failure.
int bitnet_generate(bitnet_context* ctx, const char* prompt, bitnet_stream_cb cb, void* user_data);

// Free resources held by the context.
void bitnet_close(bitnet_context* ctx);

#ifdef __cplusplus
}
#endif

