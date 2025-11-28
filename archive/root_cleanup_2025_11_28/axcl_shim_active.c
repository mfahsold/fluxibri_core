#define _GNU_SOURCE
#include <dlfcn.h>
#include <stdio.h>
#include <stdint.h>
#include <pthread.h>
#include <stdlib.h>

typedef int32_t axclError;

// Function pointers
static axclError (*real_axclrtSetDevice)(int32_t deviceId) = NULL;
static axclError (*real_axclrtGetDeviceCount)(int32_t *count) = NULL;
static axclError (*real_axclInit)(const char *config) = NULL;
static axclError (*real_axclrtCreateContext)(void **context, int32_t deviceId) = NULL;

void init_shim() {
    if (!real_axclrtSetDevice) {
        real_axclrtSetDevice = dlsym(RTLD_NEXT, "axclrtSetDevice");
        real_axclrtGetDeviceCount = dlsym(RTLD_NEXT, "axclrtGetDeviceCount");
        real_axclInit = dlsym(RTLD_NEXT, "axclInit");
        real_axclrtCreateContext = dlsym(RTLD_NEXT, "axclrtCreateContext");
    }
}

__attribute__((constructor))
void shim_ctor() {
    init_shim();
    fprintf(stderr, "[SHIM] Loaded (Active Mode - Force Device 1).\n");
}

axclError axclInit(const char *config) {
    init_shim();
    fprintf(stderr, "[SHIM] axclInit called with config=%s\n", config ? config : "NULL");
    axclError ret = real_axclInit(config);
    fprintf(stderr, "[SHIM] axclInit returned %d\n", ret);

    if (ret == 0) {
        fprintf(stderr, "[SHIM] Injecting axclrtSetDevice(1)...\n");
        axclError devRet = real_axclrtSetDevice(1);
        fprintf(stderr, "[SHIM] Injected axclrtSetDevice(1) returned %d\n", devRet);
    }

    return ret;
}

axclError axclrtSetDevice(int32_t deviceId) {
    init_shim();
    fprintf(stderr, "[SHIM] axclrtSetDevice called with %d\n", deviceId);
    // Force device 1
    if (deviceId != 1) {
        fprintf(stderr, "[SHIM] Overriding deviceId %d to 1\n", deviceId);
        deviceId = 1;
    }
    axclError ret = real_axclrtSetDevice(deviceId);
    fprintf(stderr, "[SHIM] axclrtSetDevice returned %d\n", ret);
    return ret;
}

axclError axclrtGetDeviceCount(int32_t *count) {
    init_shim();
    axclError ret = real_axclrtGetDeviceCount(count);
    fprintf(stderr, "[SHIM] axclrtGetDeviceCount returned %d, count=%d\n", ret, count ? *count : -1);
    return ret;
}

axclError axclrtCreateContext(void **context, int32_t deviceId) {
    init_shim();
    fprintf(stderr, "[SHIM] axclrtCreateContext called with deviceId %d\n", deviceId);
    if (deviceId != 1) {
        fprintf(stderr, "[SHIM] Overriding CreateContext deviceId %d to 1\n", deviceId);
        deviceId = 1;
    }
    axclError ret = real_axclrtCreateContext(context, deviceId);
    fprintf(stderr, "[SHIM] axclrtCreateContext returned %d\n", ret);
    return ret;
}
