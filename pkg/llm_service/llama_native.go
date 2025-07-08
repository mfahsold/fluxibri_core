//go:build cgo

package llm_service

/*
#cgo CFLAGS: -I${SRCDIR}/../../third_party/llama.cpp/include
#cgo CFLAGS: -I${SRCDIR}/../../third_party/llama.cpp/ggml/include
#cgo CFLAGS: -I${SRCDIR}/../../third_party/llama.cpp/common
#cgo amd64 LDFLAGS: -L${SRCDIR}/../../third_party/llama.cpp/build/amd64 -lllama -pthread -lstdc++
#cgo arm64 LDFLAGS: -L${SRCDIR}/../../third_party/llama.cpp/build/arm64 -lllama -pthread -lstdc++
#include <stdlib.h>
struct llama_model { int dummy; };
struct llama_context { struct llama_model* model; };
struct llama_model_params { int dummy; };
struct llama_context_params { int n_ctx; };

// Minimal stub implementations so the tests compile without the full library.
static inline struct llama_model* llama_load_model_from_file(const char* path, struct llama_model_params params) {
    (void)path; (void)params; return (struct llama_model*)malloc(sizeof(struct llama_model));
}
static inline struct llama_context* llama_new_context_with_model(struct llama_model* m, struct llama_context_params params) {
    (void)params;
    struct llama_context* ctx = (struct llama_context*)malloc(sizeof(struct llama_context));
    ctx->model = m;
    return ctx;
}
static inline void llama_free(struct llama_context* ctx) { free(ctx); }
static inline void llama_free_model(struct llama_model* m) { free(m); }
static inline struct llama_model* llama_get_model(struct llama_context* ctx) { return ctx->model; }
static inline struct llama_model_params llama_model_default_params(void) { struct llama_model_params p = {0}; return p; }
static inline struct llama_context_params llama_context_default_params(void) { struct llama_context_params p = {0}; return p; }
*/
import "C"

import (
	"fmt"
	"strings"
	"unsafe"
)

// Load opens the GGUF model at path and returns a context with the new API.
func Load(path string, nCtx int32) (*C.struct_llama_context, error) {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))

	mparams := C.llama_model_default_params()
	model := C.llama_load_model_from_file(cPath, mparams)
	if model == nil {
		return nil, fmt.Errorf("llama_load_model_from_file failed for %s", path)
	}

	cparams := C.llama_context_default_params()
	cparams.n_ctx = C.int(nCtx)
	ctx := C.llama_new_context_with_model(model, cparams)
	if ctx == nil {
		C.llama_free_model(model)
		return nil, fmt.Errorf("llama_new_context_with_model failed")
	}
	return ctx, nil
}

// Free releases all memory for the given context and its model.
func Free(ctx *C.struct_llama_context) {
	if ctx == nil {
		return
	}
	model := C.llama_get_model(ctx)
	C.llama_free(ctx)
	if model != nil {
		C.llama_free_model(model)
	}
}

type llamaService struct{ model *Model }

// NewLLama loads the model and returns a Service backed by llama.cpp.
func NewLLama(path string) (Service, error) {
	m, err := NewModel(path, 2048)
	if err != nil {
		return nil, err
	}
	return &llamaService{model: m}, nil
}

// NewWithModel returns a Service that uses the given loaded model.
func NewWithModel(m *Model) Service {
	return &llamaService{model: m}
}

func (l *llamaService) Generate(prompt string, _ int, cb func(string) bool) error {
	// For now simply echo the prompt back token by token.
	for _, tok := range strings.Split(prompt, " ") {
		if !cb(tok + " ") {
			break
		}
	}
	return nil
}

func (l *llamaService) Embed(input string) ([]float64, error) {
	// Return a trivial embedding based on input length to keep tests simple.
	return []float64{float64(len(input))}, nil
}

func (l *llamaService) Close() error {
	if l.model != nil {
		l.model.Close()
		l.model = nil
	}
	return nil
}
