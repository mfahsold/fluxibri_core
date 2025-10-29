#ifndef AXERA_ENGINE_NATIVE_H
#define AXERA_ENGINE_NATIVE_H

#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C"
{
#endif

    typedef struct AxeraEngine AxeraEngine;

    void axera_engine_set_preferred_device(int device_id);
    AxeraEngine *axera_engine_init(void);
    int axera_engine_get_status(AxeraEngine *engine);
    const char *axera_engine_get_error(AxeraEngine *engine);
    void axera_engine_shutdown(AxeraEngine *engine);
    uint64_t axera_allocate_npu_memory(AxeraEngine *engine, size_t size);
    int axera_free_npu_memory(AxeraEngine *engine, uint64_t addr);
    int axera_copy_to_npu(AxeraEngine *engine, uint64_t dest, const void *src, size_t size);
    int axera_copy_from_npu(AxeraEngine *engine, void *dest, uint64_t src, size_t size);

#ifdef __cplusplus
}
#endif

#endif /* AXERA_ENGINE_NATIVE_H */
