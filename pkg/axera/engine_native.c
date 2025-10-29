#include "engine_native.h"

#include <ax_engine_api.h>
#include <ax_sys_api.h>
#include <axcl/axcl_sys.h>
#include <axcl/axcl_rt.h>

#include <errno.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <stdio.h>

#define AXERA_MEM_TAG "fluxibri-npu"
#define AXERA_MAX_MEMORY_BLOCKS 64

typedef struct {
    AX_U64 phy;
    void* vir;
    size_t size;
    int allocator_source; /* 0=host malloc, 1=AX_SYS, 2=AXCL_SYS */
} AxeraMemoryBlock;

static int axera_preferred_device_id = -1;

void axera_engine_set_preferred_device(int device_id) {
    axera_preferred_device_id = device_id;
}

struct AxeraEngine {
    int sys_initialized;
    int engine_initialized;
    int use_axcl_sys;
    int use_axcl_runtime;
    int axcl_device_id;
    int last_status;
    char error_msg[512];
    AxeraMemoryBlock blocks[AXERA_MAX_MEMORY_BLOCKS];
    int block_count;
};

static void axera_set_status(AxeraEngine* engine, int status, const char* detail) {
    if (!engine) {
        return;
    }

    engine->last_status = status;
    if (detail) {
        snprintf(engine->error_msg, sizeof(engine->error_msg), "%s (code %d)", detail, status);
    } else {
        snprintf(engine->error_msg, sizeof(engine->error_msg), "status=%d", status);
    }
}

static void axera_set_message(AxeraEngine* engine, const char* detail, int code) {
    if (!engine) {
        return;
    }

    if (detail) {
        if (code != 0) {
            snprintf(engine->error_msg, sizeof(engine->error_msg), "%s (code %d)", detail, code);
        } else {
            snprintf(engine->error_msg, sizeof(engine->error_msg), "%s", detail);
        }
    } else {
        snprintf(engine->error_msg, sizeof(engine->error_msg), "code=%d", code);
    }
}

static int axera_find_block_index(AxeraEngine* engine, AX_U64 phy) {
    if (!engine) {
        return -1;
    }

    for (int i = 0; i < engine->block_count; ++i) {
        if (engine->blocks[i].phy == phy) {
            return i;
        }
    }

    return -1;
}

AxeraEngine* axera_engine_init(void) {
    AxeraEngine* engine = (AxeraEngine*)calloc(1, sizeof(AxeraEngine));
    if (!engine) {
        return NULL;
    }

    engine->last_status = -1;
    engine->axcl_device_id = -1;
    snprintf(engine->error_msg, sizeof(engine->error_msg), "Axera engine not initialized");

    AX_S32 ret = AX_SYS_Init();
    if (ret != 0) {
        AX_S32 axcl_ret = AXCL_SYS_Init();
        if (axcl_ret != 0) {
            axera_set_status(engine, ret, "AX_SYS_Init failed");
            axera_set_message(engine, "AXCL_SYS_Init fallback failed", axcl_ret);
            return engine;
        }

        engine->sys_initialized = 1;
        engine->use_axcl_sys = 1;
        axera_set_message(engine, "AXCL_SYS_Init fallback ok", 0);

        axclrtDeviceList device_list;
        int device_selected = 0;
        int runtime_started = 0;
        memset(&device_list, 0, sizeof(device_list));

        axclError rt_ret = axclrtGetDeviceList(&device_list);
        if (rt_ret != AXCL_SUCC || device_list.num == 0) {
            axera_set_status(engine, (int)rt_ret, "axclrtGetDeviceList failed");
            goto axcl_cleanup;
        }

        if (axera_preferred_device_id >= 0) {
            int found = 0;
            for (uint32_t i = 0; i < device_list.num; ++i) {
                if (device_list.devices[i] == axera_preferred_device_id) {
                    engine->axcl_device_id = device_list.devices[i];
                    found = 1;
                    break;
                }
            }
            if (!found) {
                axera_set_status(engine, -2, "preferred AXERA_DEVICE_ID not available");
                goto axcl_cleanup;
            }
        } else {
            engine->axcl_device_id = device_list.devices[0];
        }

        rt_ret = axclrtSetDevice(engine->axcl_device_id);
        if (rt_ret != AXCL_SUCC) {
            axera_set_status(engine, (int)rt_ret, "axclrtSetDevice failed");
            goto axcl_cleanup;
        }
        device_selected = 1;

        rt_ret = axclrtEngineInit(AXCL_VNPU_DISABLE);
        if (rt_ret != AXCL_SUCC) {
            axera_set_status(engine, (int)rt_ret, "axclrtEngineInit failed");
            goto axcl_cleanup;
        }
        runtime_started = 1;

        engine->engine_initialized = 1;
        engine->use_axcl_runtime = 1;
        axera_set_status(engine, 0, "Axera engine ready (AXCL runtime)");
        return engine;

axcl_cleanup:
        if (runtime_started) {
            axclrtEngineFinalize();
            runtime_started = 0;
        }
        if (device_selected) {
            axclrtResetDevice(engine->axcl_device_id);
        }
        engine->use_axcl_runtime = 0;
        engine->engine_initialized = 0;
        engine->axcl_device_id = -1;
        AXCL_SYS_Deinit();
        engine->sys_initialized = 0;
        return engine;
    } else {
        engine->sys_initialized = 1;
        engine->use_axcl_sys = 0;
        axera_set_message(engine, "AX_SYS_Init ok", 0);
    }

    AX_ENGINE_NPU_ATTR_T npu_attr;
    memset(&npu_attr, 0, sizeof(npu_attr));
    npu_attr.eHardMode = AX_ENGINE_VIRTUAL_NPU_DISABLE;

    ret = AX_ENGINE_Init(&npu_attr);
    if (ret != 0) {
        axera_set_status(engine, ret, "AX_ENGINE_Init failed");
        if (engine->use_axcl_sys) {
            AXCL_SYS_Deinit();
        } else {
            AX_SYS_Deinit();
        }
        engine->sys_initialized = 0;
        return engine;
    }

    engine->engine_initialized = 1;
    if (engine->use_axcl_sys) {
        axera_set_status(engine, 0, "Axera engine ready (AXCL_SYS)");
    } else {
        axera_set_status(engine, 0, "Axera engine ready");
    }
    return engine;
}

int axera_engine_get_status(AxeraEngine* engine) {
    if (!engine) {
        return -1;
    }

    return engine->last_status;
}

const char* axera_engine_get_error(AxeraEngine* engine) {
    if (!engine) {
        return "engine pointer is NULL";
    }

    return engine->error_msg;
}

void axera_engine_shutdown(AxeraEngine* engine) {
    if (!engine) {
        return;
    }

    for (int i = 0; i < engine->block_count; ++i) {
        AxeraMemoryBlock* block = &engine->blocks[i];
        if (block->vir == NULL) {
            continue;
        }

        if (block->allocator_source == 1) {
            AX_SYS_MemFree(block->phy, block->vir);
        } else if (block->allocator_source == 2) {
            AXCL_SYS_MemFree(block->phy, block->vir);
        } else {
            free(block->vir);
        }
    }

    engine->block_count = 0;

    if (engine->engine_initialized) {
        if (engine->use_axcl_runtime) {
            axclrtEngineFinalize();
            if (engine->axcl_device_id >= 0) {
                axclrtResetDevice(engine->axcl_device_id);
                engine->axcl_device_id = -1;
            }
            engine->use_axcl_runtime = 0;
        } else {
            AX_ENGINE_Deinit();
        }
        engine->engine_initialized = 0;
    }

    if (engine->sys_initialized) {
        if (engine->use_axcl_sys) {
            AXCL_SYS_Deinit();
        } else {
            AX_SYS_Deinit();
        }
        engine->sys_initialized = 0;
    }

    free(engine);
}

uint64_t axera_allocate_npu_memory(AxeraEngine* engine, size_t size) {
    if (!engine || size == 0) {
        return 0;
    }

    if (engine->block_count >= AXERA_MAX_MEMORY_BLOCKS) {
        axera_set_message(engine, "no free memory slots", -2);
        return 0;
    }

    AX_U64 phy = 0;
    void* vir = NULL;
    AX_S32 ret;
    int allocator_source;

    if (engine->use_axcl_sys) {
        ret = AXCL_SYS_MemAlloc(&phy, &vir, size, 128, (const AX_S8*)AXERA_MEM_TAG);
        allocator_source = 2;
    } else {
        ret = AX_SYS_MemAlloc(&phy, &vir, size, 128, (const AX_S8*)AXERA_MEM_TAG);
        allocator_source = 1;
    }

    if (ret != 0 || vir == NULL) {
        allocator_source = 0;
        int align_ret = posix_memalign(&vir, 128, size);
        if (align_ret != 0 || vir == NULL) {
            int err_code = ret != 0 ? ret : -align_ret;
            axera_set_message(engine, "memory allocation failed", err_code);
            return 0;
        }
        phy = (AX_U64)(uintptr_t)vir;
    }

    AxeraMemoryBlock* block = &engine->blocks[engine->block_count++];
    block->phy = phy;
    block->vir = vir;
    block->size = size;
    block->allocator_source = allocator_source;

    axera_set_message(engine, "memory allocation ok", 0);
    return phy;
}

int axera_free_npu_memory(AxeraEngine* engine, uint64_t addr) {
    if (!engine || addr == 0) {
        return -1;
    }

    int index = axera_find_block_index(engine, addr);
    if (index < 0) {
        axera_set_message(engine, "memory block not found", -3);
        return -1;
    }

    AxeraMemoryBlock block = engine->blocks[index];
    if (block.allocator_source == 1) {
        AX_SYS_MemFree(block.phy, block.vir);
    } else if (block.allocator_source == 2) {
        AXCL_SYS_MemFree(block.phy, block.vir);
    } else {
        free(block.vir);
    }

    for (int i = index; i < engine->block_count - 1; ++i) {
        engine->blocks[i] = engine->blocks[i + 1];
    }
    engine->block_count--;

    axera_set_message(engine, "memory free ok", 0);
    return 0;
}

int axera_copy_to_npu(AxeraEngine* engine, uint64_t dest, const void* src, size_t size) {
    if (!engine || !src || size == 0) {
        return -1;
    }

    int index = axera_find_block_index(engine, dest);
    if (index < 0) {
        axera_set_message(engine, "destination block not found", -4);
        return -1;
    }

    AxeraMemoryBlock* block = &engine->blocks[index];
    if (size > block->size) {
        axera_set_message(engine, "copy exceeds buffer size", -5);
        return -1;
    }

    memcpy(block->vir, src, size);
    axera_set_message(engine, "copy to NPU ok", 0);
    return 0;
}

int axera_copy_from_npu(AxeraEngine* engine, void* dest, uint64_t src, size_t size) {
    if (!engine || !dest || size == 0) {
        return -1;
    }

    int index = axera_find_block_index(engine, src);
    if (index < 0) {
        axera_set_message(engine, "source block not found", -6);
        return -1;
    }

    AxeraMemoryBlock* block = &engine->blocks[index];
    if (size > block->size) {
        axera_set_message(engine, "copy exceeds buffer size", -7);
        return -1;
    }

    memcpy(dest, block->vir, size);
    axera_set_message(engine, "copy from NPU ok", 0);
    return 0;
}
