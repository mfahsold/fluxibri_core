+2
-2

package main

/*
#cgo CFLAGS:  -I${SRCDIR}/../../third_party/go-llama.cpp
#cgo LDFLAGS: -L${SRCDIR}/../../third_party/go-llama.cpp -lbinding -lstdc++ -lm
#include <stdlib.h>
#include "binding.h"
*/
import "C"
import (
	"fmt"
	"unsafe"
)

func main() {
	model := C.CString("models/ggml-model.bin") // Pfad ggf. anpassen
	defer C.free(unsafe.Pointer(model))

	ctx := C.llama_init_from_file(model, 0)
	if ctx == nil {
		panic("konnte Modell nicht laden")
	}
	defer C.llama_free(ctx)

	prompt := C.CString("Hallo, Llama!")
	defer C.free(unsafe.Pointer(prompt))

	C.llama_predict(ctx, prompt, C.bool(true))
	fmt.Println("\nFertig!")
}