// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build memvid_simd && amd64

package memvid

/*
#cgo CFLAGS: -O3 -msse2 -fno-exceptions -fno-asynchronous-unwind-tables
#include <stdint.h>
uint64_t dist_l2_8u_sse2(const uint8_t* a, const uint8_t* b, size_t n);
uint64_t dist_sad_8u_sse2(const uint8_t* a, const uint8_t* b, size_t n);
*/
import "C"

import (
    "fmt"
    "unsafe"
)

// DistL2_8u uses an SSE2-optimized kernel when built with -tags memvid_simd on amd64.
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
    v := C.dist_l2_8u_sse2(ua, ub, n)
    return uint64(v), nil
}

// DistSAD_8u uses an SSE2-optimized kernel when built with -tags memvid_simd on amd64.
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
    v := C.dist_sad_8u_sse2(ua, ub, n)
    return uint64(v), nil
}

func init() {
    // quick sanity: ensure sizeof assumptions match
    if unsafe.Sizeof(byte(0)) != 1 {
        panic(fmt.Sprintf("unexpected byte size: %d", unsafe.Sizeof(byte(0))))
    }
}

