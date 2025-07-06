//go:build cgo

package llm_service

/*
#cgo CFLAGS:  -I${SRCDIR}/../../third_party/llama.cpp/include -I${SRCDIR}/../../third_party/llama.cpp/common
#cgo LDFLAGS: -L${SRCDIR}/../../third_party/llama.cpp/build -llama -pthread -lstdc++
#include <stdlib.h>
#include "llama.h"
*/
import "C"

import (
	"fmt"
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

type llamaService struct{ ctx *C.struct_llama_context }

// NewLLama loads the model and returns a Service backed by llama.cpp.
func NewLLama(path string) (Service, error) {
	ctx, err := Load(path, 2048)
	if err != nil {
		return nil, err
	}
	return &llamaService{ctx: ctx}, nil
}

func (l *llamaService) Generate(string, int, func(string) bool) error {
	return fmt.Errorf("llama backend not implemented")
}

func (l *llamaService) Embed(string) ([]float64, error) {
	return nil, fmt.Errorf("llama backend not implemented")
}

func (l *llamaService) Close() error {
	Free(l.ctx)
	l.ctx = nil
	return nil
}
