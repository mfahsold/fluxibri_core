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
typedef int32_t (*axclrtGetDeviceCount_t)(int32_t *count);
typedef int32_t (*axclrtGetCurrentContext_t)(void **context);

// Global original pointers
static axclInit_t real_axclInit = NULL;
static axclrtSetDevice_t real_axclrtSetDevice = NULL;
static axclrtCreateContext_t real_axclrtCreateContext = NULL;
static axclrtSetCurrentContext_t real_axclrtSetCurrentContext = NULL;
static axclrtGetDevice_t real_axclrtGetDevice = NULL;
static axclrtGetDeviceCount_t real_axclrtGetDeviceCount = NULL;
static axclrtGetCurrentContext_t real_axclrtGetCurrentContext = NULL;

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
    real_axclrtGetDeviceCount = (axclrtGetDeviceCount_t)dlsym(handle, "axclrtGetDeviceCount");
    real_axclrtGetCurrentContext = (axclrtGetCurrentContext_t)dlsym(handle, "axclrtGetCurrentContext");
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
    }

    return ret;
}

// Intercept axclrtSetDevice
int32_t axclrtSetDevice(int32_t deviceId) {
    load_symbols();
    fprintf(stderr, "[SHIM] App called axclrtSetDevice(%d). Forcing 1.\n", deviceId);
    return real_axclrtSetDevice(1);
}

// Intercept axclrtGetDeviceCount
int32_t axclrtGetDeviceCount(int32_t *count) {
    load_symbols();
    int32_t ret = real_axclrtGetDeviceCount(count);
    fprintf(stderr, "[SHIM] App called axclrtGetDeviceCount. Real count=%d. Forcing 2.\n", *count);
    *count = 2; // Force 2 devices
    return ret;
}

// Intercept axclrtGetCurrentContext
int32_t axclrtGetCurrentContext(void **context) {
    load_symbols();
    int32_t ret = real_axclrtGetCurrentContext(context);
    // fprintf(stderr, "[SHIM] App called axclrtGetCurrentContext. ret=%d, ctx=%p\n", ret, *context);
    return ret;
}

// Constructor
__attribute__((constructor))
void shim_init() {
    fprintf(stderr, "[SHIM] Loaded (Active Mode v5 - Force Device Count 2)\n");
}
