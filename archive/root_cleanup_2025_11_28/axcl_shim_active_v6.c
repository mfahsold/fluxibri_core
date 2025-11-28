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
typedef int32_t (*axclrtMalloc_t)(void **devPtr, size_t size, int32_t policy);
typedef int32_t (*axclrtMallocCached_t)(void **devPtr, size_t size, int32_t policy);

// Global original pointers
static axclInit_t real_axclInit = NULL;
static axclrtSetDevice_t real_axclrtSetDevice = NULL;
static axclrtCreateContext_t real_axclrtCreateContext = NULL;
static axclrtSetCurrentContext_t real_axclrtSetCurrentContext = NULL;
static axclrtGetDevice_t real_axclrtGetDevice = NULL;
static axclrtGetDeviceCount_t real_axclrtGetDeviceCount = NULL;
static axclrtGetCurrentContext_t real_axclrtGetCurrentContext = NULL;
static axclrtMalloc_t real_axclrtMalloc = NULL;
static axclrtMallocCached_t real_axclrtMallocCached = NULL;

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
    real_axclrtMalloc = (axclrtMalloc_t)dlsym(handle, "axclrtMalloc");
    real_axclrtMallocCached = (axclrtMallocCached_t)dlsym(handle, "axclrtMallocCached");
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

// Intercept axclrtGetDevice
int32_t axclrtGetDevice(int32_t *deviceId) {
    load_symbols();
    int32_t ret = real_axclrtGetDevice(deviceId);
    fprintf(stderr, "[SHIM] App called axclrtGetDevice. ret=%d, devId=%d\n", ret, *deviceId);
    return ret;
}

// Intercept axclrtMalloc
int32_t axclrtMalloc(void **devPtr, size_t size, int32_t policy) {
    load_symbols();
    int32_t ret = real_axclrtMalloc(devPtr, size, policy);
    fprintf(stderr, "[SHIM] App called axclrtMalloc(size=%zu). ret=%d\n", size, ret);
    return ret;
}

// Intercept axclrtMallocCached
int32_t axclrtMallocCached(void **devPtr, size_t size, int32_t policy) {
    load_symbols();
    int32_t ret = real_axclrtMallocCached(devPtr, size, policy);
    fprintf(stderr, "[SHIM] App called axclrtMallocCached(size=%zu). ret=%d\n", size, ret);
    return ret;
}

// Constructor
__attribute__((constructor))
void shim_init() {
    fprintf(stderr, "[SHIM] Loaded (Active Mode v6 - Malloc Trace)\n");
}
