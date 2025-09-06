//go:build cgo && bitnet

package bitnet

/*
#cgo pkg-config: bitnet
#include <stdlib.h>
#include "bitnet.h"

// Forward declaration of the trampoline into Go.
extern _Bool go_bitnet_stream(const char* tok, void* user);

// C shim that calls the Go trampoline so we can pass a C function pointer to the C API.
static _Bool c_stream_shim(const char* tok, void* user) {
    return go_bitnet_stream(tok, user);
}
*/
import "C"

import (
    "fmt"
    "runtime/cgo"
    "unsafe"
)

type Context struct{ ptr *C.bitnet_context }

// Init loads the (stub) model and returns a context.
func Init(modelPath string) (*Context, error) {
    cpath := C.CString(modelPath)
    defer C.free(unsafe.Pointer(cpath))
    ctx := C.bitnet_init(cpath)
    if ctx == nil {
        return nil, fmt.Errorf("bitnet_init failed")
    }
    return &Context{ptr: ctx}, nil
}

//export go_bitnet_stream
func go_bitnet_stream(tok *C.char, user unsafe.Pointer) C._Bool {
    h := cgo.Handle(user)
    cb, ok := h.Value().(func(string) bool)
    if !ok || cb == nil {
        return C._Bool(false)
    }
    goTok := C.GoString(tok)
    if !cb(goTok) {
        return C._Bool(false)
    }
    return C._Bool(true)
}

// Generate streams tokens via the callback.
func (c *Context) Generate(prompt string, cb func(string) bool) error {
    if c == nil || c.ptr == nil {
        return fmt.Errorf("nil context")
    }
    cprompt := C.CString(prompt)
    defer C.free(unsafe.Pointer(cprompt))
    h := cgo.NewHandle(cb)
    defer h.Delete()
    rc := C.bitnet_generate(c.ptr, cprompt, (C.bitnet_stream_cb)(C.c_stream_shim), unsafe.Pointer(h))
    if int(rc) != 0 {
        return fmt.Errorf("bitnet_generate failed: %d", int(rc))
    }
    return nil
}

// Close releases resources.
func (c *Context) Close() {
    if c == nil || c.ptr == nil {
        return
    }
    C.bitnet_close(c.ptr)
    c.ptr = nil
}

