#include "engine_controller.hpp"
#include <cstring>
#include <cstdarg>
#include <cstdio>

// Include Axera Engine API headers
// Note: These paths should match the Axera SDK installation
extern "C" {
#include "ax_engine_api.h"
#include "ax_sys_api.h"
#include "ax_base_type.h"
}

// ============================================================================
// EngineController Implementation
// ============================================================================

EngineController::EngineController()
    : engine_handle_(nullptr),
      initialized_(false),
      last_error_("") {
}

EngineController::~EngineController() {
    if (initialized_) {
        shutdown();
    }
}

int EngineController::init() {
    // Initialize Axera system
    AX_ENGINE_STATUS ret = AX_ENGINE_Init();
    if (ret != 0) {
        set_error("Failed to initialize Axera Engine: error code 0x%x", ret);
        return ret;
    }

    initialized_ = true;
    last_error_ = "Successfully initialized Axera Engine";
    return 0;
}

int EngineController::load_model(const char* model_path) {
    if (!initialized_) {
        set_error("Engine not initialized. Call init() first");
        return -1;
    }

    if (!model_path) {
        set_error("Model path is null");
        return -1;
    }

    // Create engine from GGUF file
    // Note: This uses Axera's model loading API
    // The actual implementation depends on Axera SDK version
    AX_ENGINE_STATUS ret = AX_ENGINE_Create(model_path, &engine_handle_);
    if (ret != 0) {
        set_error("Failed to load model %s: error code 0x%x", model_path, ret);
        return ret;
    }

    last_error_ = "Model loaded successfully";
    return 0;
}

uint64_t EngineController::allocate_npu_memory(size_t size) {
    if (!initialized_) {
        set_error("Engine not initialized");
        return 0;
    }

    // Allocate NPU memory using Axera API
    // Note: The actual API may differ depending on Axera version
    void* npu_mem = nullptr;

    AX_ENGINE_STATUS ret = AX_ENGINE_AllocMemory(size, &npu_mem);
    if (ret != 0) {
        set_error("Failed to allocate %zu bytes of NPU memory: error code 0x%x", size, ret);
        return 0;
    }

    return reinterpret_cast<uint64_t>(npu_mem);
}

int EngineController::free_npu_memory(uint64_t address) {
    if (!initialized_) {
        set_error("Engine not initialized");
        return -1;
    }

    if (address == 0) {
        set_error("Invalid memory address");
        return -1;
    }

    void* npu_mem = reinterpret_cast<void*>(address);

    AX_ENGINE_STATUS ret = AX_ENGINE_FreeMemory(npu_mem);
    if (ret != 0) {
        set_error("Failed to free NPU memory at 0x%llx: error code 0x%x", address, ret);
        return ret;
    }

    return 0;
}

int EngineController::copy_to_npu(uint64_t dest_npu, const void* src_host, size_t size) {
    if (!initialized_) {
        set_error("Engine not initialized");
        return -1;
    }

    if (!src_host || dest_npu == 0) {
        set_error("Invalid source or destination address");
        return -1;
    }

    void* dest = reinterpret_cast<void*>(dest_npu);

    // Use Axera's memory copy API
    AX_ENGINE_STATUS ret = AX_ENGINE_Copy(dest, (void*)src_host, size, AX_ENGINE_COPY_HOST_TO_DEVICE);
    if (ret != 0) {
        set_error("Failed to copy %zu bytes to NPU: error code 0x%x", size, ret);
        return ret;
    }

    return 0;
}

int EngineController::copy_from_npu(void* dest_host, uint64_t src_npu, size_t size) {
    if (!initialized_) {
        set_error("Engine not initialized");
        return -1;
    }

    if (!dest_host || src_npu == 0) {
        set_error("Invalid source or destination address");
        return -1;
    }

    void* src = reinterpret_cast<void*>(src_npu);

    // Use Axera's memory copy API
    AX_ENGINE_STATUS ret = AX_ENGINE_Copy(dest_host, src, size, AX_ENGINE_COPY_DEVICE_TO_HOST);
    if (ret != 0) {
        set_error("Failed to copy %zu bytes from NPU: error code 0x%x", size, ret);
        return ret;
    }

    return 0;
}

int EngineController::run_inference(const std::map<std::string, void*>& input_tensors,
                                    std::map<std::string, void*>& output_tensors) {
    if (!initialized_ || !engine_handle_) {
        set_error("Engine not initialized or model not loaded");
        return -1;
    }

    // Prepare input/output tensors for Axera Engine
    // Note: This is a simplified implementation
    // Real implementation would map GGUF tensors to Axera tensor format

    // Execute inference
    AX_ENGINE_STATUS ret = AX_ENGINE_Run(engine_handle_);
    if (ret != 0) {
        set_error("Inference execution failed: error code 0x%x", ret);
        return ret;
    }

    // Get results from NPU
    // This would populate output_tensors map

    return 0;
}

const char* EngineController::get_last_error() {
    return last_error_.c_str();
}

int EngineController::get_status() {
    if (!initialized_) {
        return -1; // Not initialized
    }

    if (!engine_handle_) {
        return -2; // Model not loaded
    }

    // Query Axera Engine status
    AX_ENGINE_STATUS ret = AX_ENGINE_GetStatus(engine_handle_);
    return ret;
}

int EngineController::get_npu_memory_stats(uint64_t* free_bytes, uint64_t* total_bytes) {
    if (!initialized_ || !free_bytes || !total_bytes) {
        set_error("Invalid parameters for memory stats");
        return -1;
    }

    // Query NPU memory statistics
    AX_ENGINE_STATUS ret = AX_ENGINE_GetMemoryStats(free_bytes, total_bytes);
    if (ret != 0) {
        set_error("Failed to get NPU memory stats: error code 0x%x", ret);
        return ret;
    }

    return 0;
}

int EngineController::shutdown() {
    if (!initialized_) {
        return 0; // Already shutdown
    }

    if (engine_handle_) {
        AX_ENGINE_STATUS ret = AX_ENGINE_Release(engine_handle_);
        if (ret != 0) {
            set_error("Failed to release engine handle: error code 0x%x", ret);
            engine_handle_ = nullptr;
            return ret;
        }
        engine_handle_ = nullptr;
    }

    AX_ENGINE_STATUS ret = AX_ENGINE_Deinit();
    if (ret != 0) {
        set_error("Failed to deinitialize Axera Engine: error code 0x%x", ret);
        return ret;
    }

    initialized_ = false;
    last_error_ = "Engine shutdown successfully";
    return 0;
}

void EngineController::set_error(const char* format, ...) {
    va_list args;
    va_start(args, format);

    // Format error message
    char buffer[1024];
    vsnprintf(buffer, sizeof(buffer), format, args);
    last_error_ = buffer;

    va_end(args);
}
