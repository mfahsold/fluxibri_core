// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package memvid

// DistL2_8u computes the sum of squared differences between two equal-length byte slices.
// Intended as a CPU fallback when GPU/NPP kernels are unavailable.
func DistL2_8u(a, b []byte) (uint64, error) {
    if len(a) != len(b) {
        return 0, ErrMismatchedLength
    }
    var sum uint64
    for i := 0; i < len(a); i++ {
        d := int(int16(a[i]) - int16(b[i]))
        sum += uint64(d * d)
    }
    return sum, nil
}

// DistSAD_8u computes the sum of absolute differences between two equal-length byte slices.
func DistSAD_8u(a, b []byte) (uint64, error) {
    if len(a) != len(b) {
        return 0, ErrMismatchedLength
    }
    var sum uint64
    for i := 0; i < len(a); i++ {
        ai, bi := int(a[i]), int(b[i])
        if ai >= bi {
            sum += uint64(ai - bi)
        } else {
            sum += uint64(bi - ai)
        }
    }
    return sum, nil
}

