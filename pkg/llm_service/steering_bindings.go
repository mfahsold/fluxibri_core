//go:build cgo && llama

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package llm_service

/*
#cgo CFLAGS: -I${SRCDIR}/../../third_party/llama.cpp/include -I${SRCDIR}/../../third_party/llama.cpp/common -I${SRCDIR}/../../third_party/llama.cpp/ggml/include -I${SRCDIR}/../../internal/llama/hooks
#cgo pkg-config: llama
#include "../../internal/llama/hooks/steer.h"
#include "../../internal/llama/hooks/steer.c"
*/
import "C"

import (
	"fmt"
	"sync"
	"unsafe"
)

var steerInitOnce sync.Once

func ensureSteerInit() {
	steerInitOnce.Do(func() {
		C.steer_init()
	})
}

func applySteering(cfg SteeringConfig) error {
	if len(cfg.Vector) == 0 {
		return fmt.Errorf("steering vector is empty")
	}
	ensureSteerInit()
	size := C.size_t(len(cfg.Vector)) * C.size_t(unsafe.Sizeof(C.float(0)))
	ptr := C.malloc(size)
	if ptr == nil {
		return fmt.Errorf("allocate steering buffer")
	}
	defer C.free(ptr)
	data := (*[1 << 30]C.float)(ptr)[:len(cfg.Vector):len(cfg.Vector)]
	for i, v := range cfg.Vector {
		data[i] = C.float(v)
	}
	cCfg := C.steer_cfg_t{
		layer_start: C.int(cfg.LayerStart),
		layer_end:   C.int(cfg.LayerEnd),
		gain:        C.float(cfg.Gain),
		vec:         (*C.float)(ptr),
		vec_dim:     C.int(len(cfg.Vector)),
	}
	C.set_steer_config(&cCfg)
	C.steer_enable()
	return nil
}

func disableSteering() {
	C.steer_disable()
}
