//go:build cgo

package llm_service

/*
#cgo CFLAGS:  -I${SRCDIR}/../../third_party/llama.cpp/include -I${SRCDIR}/../../third_party/llama.cpp/ggml/include
#cgo LDFLAGS: -L${SRCDIR}/../../third_party/llama.cpp/build/bin -lllama -ldl -pthread -lstdc++
#include <stdlib.h>
#include <stdint.h>
#include "llama.h"

// -------- COMPAT-LAYER (llama.cpp ≥ v0.2.0) --------------------
static struct llama_context *llama_init_from_file_compat(
        const char *path, int32_t n_ctx) {

    // 1) Modell laden
    struct llama_model_params mparams = llama_model_default_params();
    struct llama_model *model = llama_load_model_from_file(path, mparams);
    if (!model) return NULL;

    // 2) Kontext erzeugen
    struct llama_context_params cparams = llama_context_default_params();
    cparams.n_ctx = n_ctx;
    return llama_new_context_with_model(model, cparams);
}

static void llama_free_compat(struct llama_context *ctx) {
    if (!ctx) return;
    struct llama_model *model = llama_get_model(ctx);
    llama_free(ctx);
    llama_free_model(model);
}
// ----------------------------------------------------------------
*/
import "C"
import (
	"fmt"
	"unsafe"
)

// Load initialisiert Llama wie zuvor, aber über den Compat‑Wrapper.
func Load(path string, nCtx int32) (*C.struct_llama_context, error) {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))

	ctx := C.llama_init_from_file_compat(cPath, C.int32_t(nCtx))
	if ctx == nil {
		return nil, fmt.Errorf("llama_init_from_file_compat failed for %s", path)
	}
	return ctx, nil
}

// Free gibt Speicher vollständig frei.
func Free(ctx *C.struct_llama_context) {
	C.llama_free_compat(ctx)
}
