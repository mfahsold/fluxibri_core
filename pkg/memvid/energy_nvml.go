// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build memvid_nvml

package memvid

/*
#cgo LDFLAGS: -lnvidia-ml

#include <nvml.h>
#include <stdlib.h>

static const char* nvml_errstr(nvmlReturn_t r) {
    return nvmlErrorString(r);
}
*/
import "C"

import (
    "errors"
    "fmt"
)

type nvmlDevice = C.nvmlDevice_t

// buildNVMLSampler creates a sampler using NVML's total energy consumption counter (mJ).
// Requires GPUs that support nvmlDeviceGetTotalEnergyConsumption.
func buildNVMLSampler() (energySampler, string, uint64, error) {
    if rc := C.nvmlInit_v2(); rc != C.NVML_SUCCESS {
        return nil, "", 0, errors.New(C.GoString(C.nvml_errstr(rc)))
    }
    var dev nvmlDevice
    if rc := C.nvmlDeviceGetHandleByIndex_v2(0, &dev); rc != C.NVML_SUCCESS {
        return nil, "", 0, errors.New(C.GoString(C.nvml_errstr(rc)))
    }
    // sampler reads total energy in mJ and converts to µJ (×1000)
    s := func() (uint64, error) {
        var energy C.ulonglong
        if rc := C.nvmlDeviceGetTotalEnergyConsumption(dev, &energy); rc != C.NVML_SUCCESS {
            return 0, errors.New(C.GoString(C.nvml_errstr(rc)))
        }
        return uint64(energy) * 1000, nil
    }
    // NVML does not expose a wrap value; pick a large default (approx. 2^63-1 mJ)
    wrap := uint64(0)
    return s, fmt.Sprintf("gpu0"), wrap, nil
}

