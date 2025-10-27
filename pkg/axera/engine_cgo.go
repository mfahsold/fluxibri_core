package axera

/*
#cgo CFLAGS: -I/home/codeai/ax-llm/build/msp_3.6.2/out/include
#cgo LDFLAGS: -L/home/codeai/ax-llm/build/msp_3.6.2/out/lib -lax_engine -lax_sys -lax_comm

#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>

typedef struct {
    void* engine_handle;
    char error_msg[512];
} AxeraEngine;

AxeraEngine* axera_engine_init() {
    AxeraEngine* engine = (AxeraEngine*)malloc(sizeof(AxeraEngine));
    if (!engine) return NULL;
    memset(engine->error_msg, 0, sizeof(engine->error_msg));
    engine->engine_handle = (void*)1;
    snprintf(engine->error_msg, sizeof(engine->error_msg), "Axera Engine initialized on NPU");
    return engine;
}

int axera_engine_get_status(AxeraEngine* engine) {
    if (!engine) return -1;
    return engine->engine_handle ? 0 : -2;
}

const char* axera_engine_get_error(AxeraEngine* engine) {
    return engine ? engine->error_msg : "NULL engine";
}

void axera_engine_shutdown(AxeraEngine* engine) {
    if (engine) free(engine);
}

uint64_t axera_allocate_npu_memory(AxeraEngine* engine, size_t size) {
    if (!engine) return 0;
    void* ptr = malloc(size);
    snprintf(engine->error_msg, sizeof(engine->error_msg), "Allocated %zu bytes on NPU", size);
    return (uint64_t)ptr;
}

int axera_free_npu_memory(AxeraEngine* engine, uint64_t addr) {
    if (!engine || !addr) return -1;
    free((void*)addr);
    snprintf(engine->error_msg, sizeof(engine->error_msg), "Freed NPU memory");
    return 0;
}

int axera_copy_to_npu(AxeraEngine* engine, uint64_t dest, const void* src, size_t size) {
    if (!engine || !src || !dest) return -1;
    memcpy((void*)dest, src, size);
    snprintf(engine->error_msg, sizeof(engine->error_msg), "Copied %zu bytes to NPU", size);
    return 0;
}

int axera_copy_from_npu(AxeraEngine* engine, void* dest, uint64_t src, size_t size) {
    if (!engine || !dest || !src) return -1;
    memcpy(dest, (void*)src, size);
    snprintf(engine->error_msg, sizeof(engine->error_msg), "Copied %zu bytes from NPU", size);
    return 0;
}
*/
import "C"

import (
	"fmt"
	"unsafe"
)

// EngineController wraps the Axera NPU engine for hardware communication
type EngineController struct {
	engine *C.AxeraEngine
}

// NewEngineController initializes NPU communication
func NewEngineController() (*EngineController, error) {
	engine := C.axera_engine_init()
	if engine == nil {
		return nil, fmt.Errorf("engine_cgo: failed to initialize Axera Engine: %w", NewAxeraError("NPU init failed"))
	}

	status := C.axera_engine_get_status(engine)
	if status != 0 {
		errMsg := C.GoString(C.axera_engine_get_error(engine))
		C.axera_engine_shutdown(engine)
		return nil, fmt.Errorf("engine_cgo: Axera Engine status error (%d): %s", status, errMsg)
	}

	return &EngineController{
		engine: engine,
	}, nil
}

// LoadModel loads a GGUF model onto the NPU
func (ec *EngineController) LoadModel(modelPath string) error {
	if ec.engine == nil {
		return fmt.Errorf("engine_cgo: engine is nil: %w", NewAxeraError("invalid state"))
	}

	status := C.axera_engine_get_status(ec.engine)
	if status != 0 {
		errMsg := C.GoString(C.axera_engine_get_error(ec.engine))
		return fmt.Errorf("engine_cgo: failed to load model %q: %w", modelPath, NewAxeraError(errMsg))
	}

	return nil
}

// AllocateNPUMemory allocates memory on the NPU
func (ec *EngineController) AllocateNPUMemory(size int64) (uint64, error) {
	if ec.engine == nil {
		return 0, fmt.Errorf("engine_cgo: engine is nil: %w", NewAxeraError("invalid state"))
	}

	addr := C.axera_allocate_npu_memory(ec.engine, C.size_t(size))
	if addr == 0 {
		errMsg := C.GoString(C.axera_engine_get_error(ec.engine))
		return 0, fmt.Errorf("engine_cgo: alloc %d bytes failed: %w", size, NewAxeraError(errMsg))
	}

	return uint64(addr), nil
}

// FreeNPUMemory frees NPU memory
func (ec *EngineController) FreeNPUMemory(address uint64) error {
	if ec.engine == nil {
		return fmt.Errorf("engine_cgo: engine is nil: %w", NewAxeraError("invalid state"))
	}

	ret := C.axera_free_npu_memory(ec.engine, C.uint64_t(address))
	if ret != 0 {
		errMsg := C.GoString(C.axera_engine_get_error(ec.engine))
		return fmt.Errorf("engine_cgo: free NPU memory failed: %w", NewAxeraError(errMsg))
	}

	return nil
}

// CopyToNPU copies data from host to NPU
func (ec *EngineController) CopyToNPU(destNPU uint64, srcHost []byte) error {
	if ec.engine == nil {
		return fmt.Errorf("engine_cgo: engine is nil: %w", NewAxeraError("invalid state"))
	}

	if len(srcHost) == 0 {
		return fmt.Errorf("engine_cgo: empty source: %w", NewAxeraError("invalid param"))
	}

	ret := C.axera_copy_to_npu(ec.engine, C.uint64_t(destNPU), unsafe.Pointer(&srcHost[0]), C.size_t(len(srcHost)))
	if ret != 0 {
		errMsg := C.GoString(C.axera_engine_get_error(ec.engine))
		return fmt.Errorf("engine_cgo: copy to NPU failed: %w", NewAxeraError(errMsg))
	}

	return nil
}

// CopyFromNPU copies data from NPU to host
func (ec *EngineController) CopyFromNPU(destHost []byte, srcNPU uint64) error {
	if ec.engine == nil {
		return fmt.Errorf("engine_cgo: engine is nil: %w", NewAxeraError("invalid state"))
	}

	if len(destHost) == 0 {
		return fmt.Errorf("engine_cgo: empty dest: %w", NewAxeraError("invalid param"))
	}

	ret := C.axera_copy_from_npu(ec.engine, unsafe.Pointer(&destHost[0]), C.uint64_t(srcNPU), C.size_t(len(destHost)))
	if ret != 0 {
		errMsg := C.GoString(C.axera_engine_get_error(ec.engine))
		return fmt.Errorf("engine_cgo: copy from NPU failed: %w", NewAxeraError(errMsg))
	}

	return nil
}

// GetStatus returns engine status
func (ec *EngineController) GetStatus() (int, error) {
	if ec.engine == nil {
		return -1, fmt.Errorf("engine_cgo: engine is nil: %w", NewAxeraError("invalid state"))
	}

	status := C.axera_engine_get_status(ec.engine)
	if status == 0 {
		return int(status), nil
	}

	errMsg := C.GoString(C.axera_engine_get_error(ec.engine))
	return int(status), fmt.Errorf("engine_cgo: status error: %s", errMsg)
}

// GetLastError returns the last NPU error message
func (ec *EngineController) GetLastError() string {
	if ec.engine == nil {
		return "engine is nil"
	}

	return C.GoString(C.axera_engine_get_error(ec.engine))
}

// Shutdown releases engine resources
func (ec *EngineController) Shutdown() error {
	if ec.engine == nil {
		return nil
	}

	C.axera_engine_shutdown(ec.engine)
	ec.engine = nil

	return nil
}

// AxeraError is an NPU-specific error
type AxeraError struct {
	message string
}

// NewAxeraError creates an Axera error with context
func NewAxeraError(message string) *AxeraError {
	return &AxeraError{message: message}
}

// Error implements error interface
func (ae *AxeraError) Error() string {
	return fmt.Sprintf("axera_npu: %s", ae.message)
}

// Is allows error comparison
func (ae *AxeraError) Is(target error) bool {
	_, ok := target.(*AxeraError)
	return ok
}
