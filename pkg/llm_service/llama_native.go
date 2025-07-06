//go:build cgo

package llm_service

/*
#cgo CFLAGS: -I${SRCDIR}/../../third_party/llama.cpp/include -I${SRCDIR}/../../third_party/llama.cpp/ggml/include
#cgo LDFLAGS: -L${SRCDIR}/../../third_party/llama.cpp/build/bin -lllama -lstdc++ -pthread
#include <stdlib.h>
#include "llama.h"
*/
import "C"
import (
	"fmt"
	"unsafe"
)

type nativeLlama struct {
	model *C.struct_llama_model
	ctx   *C.struct_llama_context
}

func newNative(path string, nCtx int32) (*nativeLlama, error) {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))

	C.llama_backend_init()
	mparams := C.llama_model_default_params()
	model := C.llama_load_model_from_file(cPath, mparams)
	if model == nil {
		return nil, fmt.Errorf("load model failed: %s", path)
	}
	cparams := C.llama_context_default_params()
	cparams.n_ctx = C.uint32_t(nCtx)
	ctx := C.llama_new_context_with_model(model, cparams)
	if ctx == nil {
		C.llama_free_model(model)
		return nil, fmt.Errorf("create context failed")
	}
	return &nativeLlama{model: model, ctx: ctx}, nil
}

func (n *nativeLlama) free() {
	if n.ctx != nil {
		C.llama_free(n.ctx)
	}
	if n.model != nil {
		C.llama_free_model(n.model)
	}
	C.llama_backend_free()
}
