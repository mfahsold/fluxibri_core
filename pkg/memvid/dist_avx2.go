// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build memvid_avx2 && amd64

package memvid

/*
#cgo CFLAGS: -O3 -mavx2 -fno-exceptions -fno-asynchronous-unwind-tables
#include <stdint.h>
uint64_t dist_l2_8u_avx2(const uint8_t* a, const uint8_t* b, size_t n);
uint64_t dist_sad_8u_avx2(const uint8_t* a, const uint8_t* b, size_t n);
*/
import "C"

import (
    "unsafe"
)

func DistL2_8u(a, b []byte) (uint64, error) {
    if len(a) != len(b) {
        return 0, ErrMismatchedLength
    }
    if len(a) == 0 {
        return 0, nil
    }
    ua := (*C.uint8_t)(unsafe.Pointer(&a[0]))
    ub := (*C.uint8_t)(unsafe.Pointer(&b[0]))
    n := C.size_t(len(a))
    return uint64(C.dist_l2_8u_avx2(ua, ub, n)), nil
}

func DistSAD_8u(a, b []byte) (uint64, error) {
    if len(a) != len(b) {
        return 0, ErrMismatchedLength
    }
    if len(a) == 0 {
        return 0, nil
    }
    ua := (*C.uint8_t)(unsafe.Pointer(&a[0]))
    ub := (*C.uint8_t)(unsafe.Pointer(&b[0]))
    n := C.size_t(len(a))
    return uint64(C.dist_sad_8u_avx2(ua, ub, n)), nil
}
