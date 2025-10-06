// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package query

// fastScanAccumulate performs the core ADC accumulation for a single
// candidate using a layout that mirrors the FastScan approach Faiss uses: we
// walk the PQ codes sequentially and touch at most one LUT entry per
// sub-quantiser. The outer caller guarantees that both slices have the same
// length (m sub-quantisers). The function returns the accumulated distance and
// a bool indicating whether all lookups were valid. When cutoff > 0 the loop
// exits early as soon as the partial sum exceeds the provided threshold,
// enabling upstream heaps to avoid touching low-quality candidates.
//
// The implementation keeps allocation-free sequential access so the compiler
// can auto-vectorise the loop (AVX2/NEON) while preserving the exact summation
// order of the legacy path for bit-for-bit parity.
func fastScanAccumulate(codes []uint8, tables [][]float32, cutoff float32) (float32, bool) {
	m := len(codes)
	if m == 0 || len(tables) < m {
		return 0, false
	}

	var sum float32
	for i := 0; i < m; i++ {
		table := tables[i]
		code := int(codes[i])
		if code >= len(table) {
			return 0, false
		}
		sum += table[code]
		if cutoff > 0 && sum > cutoff {
			return sum, true
		}
	}

	return sum, true
}
