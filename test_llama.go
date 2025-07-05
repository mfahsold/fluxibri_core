package main

/*
#cgo CFLAGS:   -I${SRCDIR}/third_party/go-llama.cpp
#cgo LDFLAGS:  -L${SRCDIR}/third_party/go-llama.cpp -lbinding
#include <stdlib.h>
#include "binding.h"
*/
import "C"

import (
	"fmt"
	"unsafe"
)

func main() {
	// Modell laden
	modelPath := C.CString("pfad/zum/model.bin") // <-- Pfad zum GGML- oder GGUF-Modell anpassen
	defer C.free(unsafe.Pointer(modelPath))

	ctx := C.llama_init_from_file(modelPath, 0)
	if ctx == nil {
		panic("konnte Modell nicht laden")
	}
	defer C.llama_free(ctx)

	// Prompt erzeugen
	prompt := C.CString("Hallo, Llama!")
	defer C.free(unsafe.Pointer(prompt))

	// Anfrage senden
	C.llama_predict(ctx, prompt, C.bool(true))

	fmt.Println("Fertig!")
}
