// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !memvid_simd && !memvid_avx2
// +build !memvid_simd,!memvid_avx2

package memvid

// DistL2_8u computes the sum of squared differences between two equal-length byte slices.
// Intended as a CPU fallback when GPU/NPP kernels are unavailable.
func DistL2_8u(a, b []byte) (uint64, error) {
    if len(a) != len(b) {
        return 0, ErrMismatchedLength
    }
    var sum uint64
    n := len(a)
    i := 0
    // unroll by 16 for better ILP
    for i+16 <= n {
        for k := 0; k < 16; k++ {
            d := int(int16(a[i+k]) - int16(b[i+k]))
            sum += uint64(d * d)
        }
        i += 16
    }
    for i < n {
        d := int(int16(a[i]) - int16(b[i]))
        sum += uint64(d * d)
        i++
    }
    return sum, nil
}

// DistSAD_8u computes the sum of absolute differences between two equal-length byte slices.
func DistSAD_8u(a, b []byte) (uint64, error) {
    if len(a) != len(b) {
        return 0, ErrMismatchedLength
    }
    var sum uint64
    n := len(a)
    i := 0
    for i+16 <= n {
        for k := 0; k < 16; k++ {
            ai, bi := int(a[i+k]), int(b[i+k])
            if ai >= bi {
                sum += uint64(ai - bi)
            } else {
                sum += uint64(bi - ai)
            }
        }
        i += 16
    }
    for i < n {
        ai, bi := int(a[i]), int(b[i])
        if ai >= bi {
            sum += uint64(ai - bi)
        } else {
            sum += uint64(bi - ai)
        }
        i++
    }
    return sum, nil
}
