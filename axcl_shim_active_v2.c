#define _GNU_SOURCE
#include <stdio.h>
#include <dlfcn.h>
#include <stdint.h>
#include <stdlib.h>

// Typedefs
typedef int32_t (*axclInit_t)(const char *configPath);
typedef int32_t (*axclrtSetDevice_t)(int32_t deviceId);
typedef int32_t (*axclrtCreateContext_t)(int32_t deviceId, void **context);
typedef int32_t (*axclrtSetCurrentContext_t)(void *context);

// Global original pointers
static axclInit_t real_axclInit = NULL;
static axclrtSetDevice_t real_axclrtSetDevice = NULL;
static axclrtCreateContext_t real_axclrtCreateContext = NULL;
static axclrtSetCurrentContext_t real_axclrtSetCurrentContext = NULL;

// Helper to load symbols
void load_symbols() {
    if (real_axclInit) return;
    
    void *handle = dlopen("/usr/lib/axcl/libaxcl_rt.so", RTLD_LAZY);
    if (!handle) {
        fprintf(stderr, "[SHIM] Failed to dlopen libaxcl_rt.so: %s\n", dlerror());
        return;
    }

    real_axclInit = (axclInit_t)dlsym(handle, "axclInit");
    real_axclrtSetDevice = (axclrtSetDevice_t)dlsym(handle, "axclrtSetDevice");
    real_axclrtCreateContext = (axclrtCreateContext_t)dlsym(handle, "axclrtCreateContext");
    real_axclrtSetCurrentContext = (axclrtSetCurrentContext_t)dlsym(handle, "axclrtSetCurrentContext");

    if (!real_axclInit || !real_axclrtSetDevice || !real_axclrtCreateContext || !real_axclrtSetCurrentContext) {
        fprintf(stderr, "[SHIM] Failed to load one or more symbols\n");
    }
}

// Intercept axclInit
int32_t axclInit(const char *configPath) {
    load_symbols();
    
    fprintf(stderr, "[SHIM] axclInit called with config=%s\n", configPath ? configPath : "NULL");
    
    int32_t ret = real_axclInit(configPath);
    fprintf(stderr, "[SHIM] axclInit returned %d\n", ret);

    if (ret == 0) {
        // Force Device 1
        fprintf(stderr, "[SHIM] Injecting axclrtSetDevice(1)...\n");
        int32_t devRet = real_axclrtSetDevice(1);
        fprintf(stderr, "[SHIM] Injected axclrtSetDevice(1) returned %d\n", devRet);

        // Force Create Context
        fprintf(stderr, "[SHIM] Injecting axclrtCreateContext(1)...\n");
        void *ctx = NULL;
        int32_t ctxRet = real_axclrtCreateContext(1, &ctx);
        fprintf(stderr, "[SHIM] Injected axclrtCreateContext(1) returned %d, ctx=%p\n", ctxRet, ctx);

        if (ctxRet == 0 && ctx != NULL) {
            fprintf(stderr, "[SHIM] Injecting axclrtSetCurrentContext(ctx)...\n");
            int32_t setCtxRet = real_axclrtSetCurrentContext(ctx);
            fprintf(stderr, "[SHIM] Injected axclrtSetCurrentContext(ctx) returned %d\n", setCtxRet);
        }
    }

    return ret;
}

// Intercept axclrtSetDevice to prevent the app from setting it back to 0
int32_t axclrtSetDevice(int32_t deviceId) {
    load_symbols();
    fprintf(stderr, "[SHIM] App called axclrtSetDevice(%d). Forcing 1.\n", deviceId);
    return real_axclrtSetDevice(1);
}

// Constructor to announce presence
__attribute__((constructor))
void shim_init() {
    fprintf(stderr, "[SHIM] Loaded (Active Mode v2 - Force Device 1 + Explicit Context)\n");
}
