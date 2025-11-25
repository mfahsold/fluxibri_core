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
static int (*real_pthread_create)(pthread_t *thread, const pthread_attr_t *attr,
                          void *(*start_routine) (void *), void *arg) = NULL;

void init_shim() {
    if (!real_axclrtSetDevice) {
        real_axclrtSetDevice = dlsym(RTLD_NEXT, "axclrtSetDevice");
        real_axclrtGetDeviceCount = dlsym(RTLD_NEXT, "axclrtGetDeviceCount");
        real_axclInit = dlsym(RTLD_NEXT, "axclInit");
        real_axclrtCreateContext = dlsym(RTLD_NEXT, "axclrtCreateContext");
        real_pthread_create = dlsym(RTLD_NEXT, "pthread_create");
    }
}

// Constructor to run at startup
__attribute__((constructor))
void shim_ctor() {
    init_shim();
    fprintf(stderr, "[SHIM] Loaded. Initializing AXCL and setting device 0...\n");
    if (real_axclInit) {
        axclError ret = real_axclInit(NULL);
        fprintf(stderr, "[SHIM] axclInit returned %d\n", ret);
    }
    if (real_axclrtSetDevice) {
        axclError ret = real_axclrtSetDevice(0);
        fprintf(stderr, "[SHIM] axclrtSetDevice(0) returned %d\n", ret);
    }
}

// Thread wrapper
struct thread_arg {
    void *(*start_routine)(void *);
    void *arg;
};

void *thread_wrapper(void *arg) {
    struct thread_arg *ta = (struct thread_arg *)arg;
    void *(*start_routine)(void *) = ta->start_routine;
    void *real_arg = ta->arg;
    free(ta);

    init_shim();
    if (real_axclrtSetDevice) {
        // Force device 0 in every thread
        axclError ret = real_axclrtSetDevice(0);
        // fprintf(stderr, "[SHIM] Thread: axclrtSetDevice(0) returned %d\n", ret);
    }

    return start_routine(real_arg);
}

int pthread_create(pthread_t *thread, const pthread_attr_t *attr,
                   void *(*start_routine) (void *), void *arg) {
    init_shim();
    struct thread_arg *ta = malloc(sizeof(struct thread_arg));
    ta->start_routine = start_routine;
    ta->arg = arg;
    return real_pthread_create(thread, attr, thread_wrapper, ta);
}

axclError axclrtSetDevice(int32_t deviceId) {
    init_shim();
    fprintf(stderr, "[SHIM] axclrtSetDevice called with %d\n", deviceId);
    // Force 0 if it tries something else, or just pass through
    if (deviceId != 0) {
         fprintf(stderr, "[SHIM] Overriding deviceId %d to 0\n", deviceId);
         deviceId = 0;
    }
    return real_axclrtSetDevice(deviceId);
}

axclError axclrtGetDeviceCount(int32_t *count) {
    init_shim();
    axclError ret = real_axclrtGetDeviceCount(count);
    fprintf(stderr, "[SHIM] axclrtGetDeviceCount returned %d, count=%d\n", ret, *count);
    return ret;
}

axclError axclrtCreateContext(void **context, int32_t deviceId) {
    init_shim();
    fprintf(stderr, "[SHIM] axclrtCreateContext called with deviceId %d\n", deviceId);
    if (deviceId != 0) {
        fprintf(stderr, "[SHIM] Overriding CreateContext deviceId %d to 0\n", deviceId);
        deviceId = 0;
    }
    axclError ret = real_axclrtCreateContext(context, deviceId);
    fprintf(stderr, "[SHIM] axclrtCreateContext returned %d\n", ret);
    return ret;
}
