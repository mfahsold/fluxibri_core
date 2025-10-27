#pragma once

#include <cstdint>
#include <vector>
#include <string>
#include <map>

// Axera Engine status codes
typedef int AX_ENGINE_STATUS;

// Axera Engine handle
typedef void* AX_ENGINE_HANDLE;

// ============================================================================
// Engine Controller - C++ wrapper around Axera Engine API
// ============================================================================

class EngineController {
public:
    EngineController();
    ~EngineController();

    /**
     * Initialize the Axera Engine
     * @return 0 on success, non-zero on failure
     */
    int init();

    /**
     * Load a model file (GGUF format)
     * @param model_path Path to GGUF model file
     * @return 0 on success, non-zero on failure
     */
    int load_model(const char* model_path);

    /**
     * Allocate NPU memory for tensor data
     * @param size Size in bytes to allocate
     * @return Allocated memory address, 0 on failure
     */
    uint64_t allocate_npu_memory(size_t size);

    /**
     * Free allocated NPU memory
     * @param address Address of memory to free
     * @return 0 on success, non-zero on failure
     */
    int free_npu_memory(uint64_t address);

    /**
     * Copy data from host to NPU memory
     * @param dest_npu NPU memory address
     * @param src_host Host memory pointer
     * @param size Number of bytes to copy
     * @return 0 on success, non-zero on failure
     */
    int copy_to_npu(uint64_t dest_npu, const void* src_host, size_t size);

    /**
     * Copy data from NPU memory to host
     * @param dest_host Host memory pointer
     * @param src_npu NPU memory address
     * @param size Number of bytes to copy
     * @return 0 on success, non-zero on failure
     */
    int copy_from_npu(void* dest_host, uint64_t src_npu, size_t size);

    /**
     * Execute inference on the model
     * @param input_tensors Map of tensor names to input data pointers
     * @param output_tensors Map of tensor names to output data pointers
     * @return 0 on success, non-zero on failure
     */
    int run_inference(const std::map<std::string, void*>& input_tensors,
                      std::map<std::string, void*>& output_tensors);

    /**
     * Get the last error message
     * @return Error message string
     */
    const char* get_last_error();

    /**
     * Get engine status
     * @return Engine status code
     */
    int get_status();

    /**
     * Get NPU memory statistics
     * @param free_bytes Pointer to store free memory (bytes)
     * @param total_bytes Pointer to store total memory (bytes)
     * @return 0 on success, non-zero on failure
     */
    int get_npu_memory_stats(uint64_t* free_bytes, uint64_t* total_bytes);

    /**
     * Shutdown the Axera Engine
     * @return 0 on success, non-zero on failure
     */
    int shutdown();

private:
    AX_ENGINE_HANDLE engine_handle_;
    std::string last_error_;
    bool initialized_;

    // Helper functions
    void set_error(const char* format, ...);
};
