// Minimal BitNet C implementation stub.
#include <stdlib.h>
#include <string.h>
#include "bitnet.h"

struct bitnet_context {
    char *model_path;
};

bitnet_context* bitnet_init(const char* model_path) {
    if (!model_path || strlen(model_path) == 0) {
        return NULL;
    }
    bitnet_context* ctx = (bitnet_context*)calloc(1, sizeof(bitnet_context));
    if (!ctx) return NULL;
    ctx->model_path = strdup(model_path);
    if (!ctx->model_path) {
        free(ctx);
        return NULL;
    }
    return ctx;
}

int bitnet_generate(bitnet_context* ctx, const char* prompt, bitnet_stream_cb cb, void* user_data) {
    if (!ctx || !cb) return 1;
    // Fake streaming: echo prompt back with a prefix in a few chunks.
    const char* pre = "[bitnet] ";
    if (!cb(pre, user_data)) return 0;
    if (prompt && prompt[0] != '\0') {
        size_t n = strlen(prompt);
        // chunk by ~16 bytes
        for (size_t i = 0; i < n; i += 16) {
            char buf[32];
            size_t m = (n - i) < 16 ? (n - i) : 16;
            memcpy(buf, prompt + i, m);
            buf[m] = '\0';
            if (!cb(buf, user_data)) return 0;
        }
    } else {
        if (!cb("<empty>", user_data)) return 0;
    }
    if (!cb("\n", user_data)) return 0;
    return 0;
}

void bitnet_close(bitnet_context* ctx) {
    if (!ctx) return;
    if (ctx->model_path) free(ctx->model_path);
    free(ctx);
}

