//go:build memvid_avx2 && amd64

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
// SPDX-License-Identifier: AGPL-3.0-or-later

#include <stdint.h>
#include <stddef.h>
#include <immintrin.h> // AVX2

uint64_t dist_sad_8u_avx2(const uint8_t* a, const uint8_t* b, size_t n) {
    size_t i = 0;
    __m256i acc = _mm256_setzero_si256();
    const __m256i ones = _mm256_set1_epi16(1);
    for (; i + 32 <= n; i += 32) {
        __m256i va = _mm256_loadu_si256((const __m256i*)(a + i));
        __m256i vb = _mm256_loadu_si256((const __m256i*)(b + i));
        // compute abs diff via 16-bit lanes
        __m256i vab = _mm256_sub_epi16(_mm256_unpacklo_epi8(va, _mm256_setzero_si256()),
                                       _mm256_unpacklo_epi8(vb, _mm256_setzero_si256()));
        __m256i vab_hi = _mm256_sub_epi16(_mm256_unpackhi_epi8(va, _mm256_setzero_si256()),
                                          _mm256_unpackhi_epi8(vb, _mm256_setzero_si256()));
        vab = _mm256_abs_epi16(vab);
        vab_hi = _mm256_abs_epi16(vab_hi);
        __m256i sum_lo = _mm256_madd_epi16(vab, ones);
        __m256i sum_hi = _mm256_madd_epi16(vab_hi, ones);
        acc = _mm256_add_epi32(acc, sum_lo);
        acc = _mm256_add_epi32(acc, sum_hi);
    }
    // horizontal reduce
    __m128i acc128 = _mm_add_epi32(_mm256_castsi256_si128(acc), _mm256_extracti128_si256(acc, 1));
    uint32_t tmp[4];
    _mm_storeu_si128((__m128i*)tmp, acc128);
    uint64_t total = (uint64_t)tmp[0] + tmp[1] + tmp[2] + tmp[3];
    for (; i < n; ++i) {
        int ai = a[i];
        int bi = b[i];
        total += (ai >= bi) ? (uint64_t)(ai - bi) : (uint64_t)(bi - ai);
    }
    return total;
}

uint64_t dist_l2_8u_avx2(const uint8_t* a, const uint8_t* b, size_t n) {
    size_t i = 0;
    __m256i acc = _mm256_setzero_si256();
    const __m256i ones = _mm256_set1_epi16(1);
    const __m256i z = _mm256_setzero_si256();
    for (; i + 32 <= n; i += 32) {
        __m256i va = _mm256_loadu_si256((const __m256i*)(a + i));
        __m256i vb = _mm256_loadu_si256((const __m256i*)(b + i));
        __m256i a_lo = _mm256_unpacklo_epi8(va, z);
        __m256i a_hi = _mm256_unpackhi_epi8(va, z);
        __m256i b_lo = _mm256_unpacklo_epi8(vb, z);
        __m256i b_hi = _mm256_unpackhi_epi8(vb, z);
        __m256i d_lo = _mm256_sub_epi16(a_lo, b_lo);
        __m256i d_hi = _mm256_sub_epi16(a_hi, b_hi);
        __m256i s_lo = _mm256_mullo_epi16(d_lo, d_lo);
        __m256i s_hi = _mm256_mullo_epi16(d_hi, d_hi);
        __m256i sum_lo32 = _mm256_madd_epi16(s_lo, ones);
        __m256i sum_hi32 = _mm256_madd_epi16(s_hi, ones);
        acc = _mm256_add_epi32(acc, sum_lo32);
        acc = _mm256_add_epi32(acc, sum_hi32);
    }
    __m128i acc128 = _mm_add_epi32(_mm256_castsi256_si128(acc), _mm256_extracti128_si256(acc, 1));
    uint32_t tmp[4];
    _mm_storeu_si128((__m128i*)tmp, acc128);
    uint64_t total = (uint64_t)tmp[0] + tmp[1] + tmp[2] + tmp[3];
    for (; i < n; ++i) {
        int d = (int)a[i] - (int)b[i];
        total += (uint64_t)(d * d);
    }
    return total;
}
