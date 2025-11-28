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
typedef int32_t (*axclrtGetDevice_t)(int32_t *deviceId);

// Global original pointers
static axclInit_t real_axclInit = NULL;
static axclrtSetDevice_t real_axclrtSetDevice = NULL;
static axclrtCreateContext_t real_axclrtCreateContext = NULL;
static axclrtSetCurrentContext_t real_axclrtSetCurrentContext = NULL;
static axclrtGetDevice_t real_axclrtGetDevice = NULL;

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
    real_axclrtGetDevice = (axclrtGetDevice_t)dlsym(handle, "axclrtGetDevice");
}

// Intercept axclInit
int32_t axclInit(const char *configPath) {
    load_symbols();
    
    fprintf(stderr, "[SHIM] axclInit called with config=%s\n", configPath ? configPath : "NULL");
    
    int32_t ret = real_axclInit(configPath);
    fprintf(stderr, "[SHIM] axclInit returned %d\n", ret);

    if (ret == 0) {
        // Try CreateContext FIRST (like axcl-smi)
        fprintf(stderr, "[SHIM] Injecting axclrtCreateContext(1)...\n");
        void *ctx = NULL;
        int32_t ctxRet = real_axclrtCreateContext(1, &ctx);
        fprintf(stderr, "[SHIM] Injected axclrtCreateContext(1) returned %d, ctx=%p\n", ctxRet, ctx);

        if (ctxRet == 0 && ctx != NULL) {
            fprintf(stderr, "[SHIM] Injecting axclrtSetCurrentContext(ctx)...\n");
            int32_t setCtxRet = real_axclrtSetCurrentContext(ctx);
            fprintf(stderr, "[SHIM] Injected axclrtSetCurrentContext(ctx) returned %d\n", setCtxRet);
        } else {
            // Fallback to SetDevice if CreateContext fails
            fprintf(stderr, "[SHIM] CreateContext failed, falling back to axclrtSetDevice(1)...\n");
            int32_t devRet = real_axclrtSetDevice(1);
            fprintf(stderr, "[SHIM] Injected axclrtSetDevice(1) returned %d\n", devRet);
        }
        
        // Check current device
        int32_t currentDev = -1;
        if (real_axclrtGetDevice) {
            int32_t getRet = real_axclrtGetDevice(&currentDev);
            fprintf(stderr, "[SHIM] Current device after injection: %d (ret=%d)\n", currentDev, getRet);
        }
    }

    return ret;
}

// Intercept axclrtSetDevice
int32_t axclrtSetDevice(int32_t deviceId) {
    load_symbols();
    fprintf(stderr, "[SHIM] App called axclrtSetDevice(%d). Forcing 1.\n", deviceId);
    return real_axclrtSetDevice(1);
}

// Constructor
__attribute__((constructor))
void shim_init() {
    fprintf(stderr, "[SHIM] Loaded (Active Mode v3 - CreateContext First)\n");
}
