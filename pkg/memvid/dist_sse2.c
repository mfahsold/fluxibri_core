//go:build memvid_simd && amd64

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
// SPDX-License-Identifier: AGPL-3.0-or-later

#include <stdint.h>
#include <stddef.h>
#include <emmintrin.h> // SSE2

uint64_t dist_sad_8u_sse2(const uint8_t* a, const uint8_t* b, size_t n) {
    size_t i = 0;
    __m128i acc = _mm_setzero_si128(); // will hold two 64-bit sums
    for (; i + 16 <= n; i += 16) {
        __m128i va = _mm_loadu_si128((const __m128i*)(a + i));
        __m128i vb = _mm_loadu_si128((const __m128i*)(b + i));
        __m128i sad = _mm_sad_epu8(va, vb);
        acc = _mm_add_epi64(acc, sad);
    }
    // horizontal add 2x64 lanes
    uint64_t tmp[2];
    _mm_storeu_si128((__m128i*)tmp, acc);
    uint64_t sum = tmp[0] + tmp[1];
    for (; i < n; ++i) {
        int ai = a[i];
        int bi = b[i];
        sum += (ai >= bi) ? (uint64_t)(ai - bi) : (uint64_t)(bi - ai);
    }
    return sum;
}

uint64_t dist_l2_8u_sse2(const uint8_t* a, const uint8_t* b, size_t n) {
    size_t i = 0;
    __m128i acc = _mm_setzero_si128(); // 4x int32 lanes accumulating partial sums
    const __m128i z = _mm_setzero_si128();
    const __m128i ones = _mm_set1_epi16(1);
    for (; i + 16 <= n; i += 16) {
        __m128i va = _mm_loadu_si128((const __m128i*)(a + i));
        __m128i vb = _mm_loadu_si128((const __m128i*)(b + i));
        // unpack to 16-bit
        __m128i a_lo = _mm_unpacklo_epi8(va, z);
        __m128i a_hi = _mm_unpackhi_epi8(va, z);
        __m128i b_lo = _mm_unpacklo_epi8(vb, z);
        __m128i b_hi = _mm_unpackhi_epi8(vb, z);
        // signed 16-bit diffs
        __m128i d_lo = _mm_sub_epi16(a_lo, b_lo);
        __m128i d_hi = _mm_sub_epi16(a_hi, b_hi);
        // square in 16-bit (max 255^2=65025 fits)
        __m128i s_lo = _mm_mullo_epi16(d_lo, d_lo);
        __m128i s_hi = _mm_mullo_epi16(d_hi, d_hi);
        // madd with ones to accumulate adjacent pairs into 32-bit
        __m128i sum_lo32 = _mm_madd_epi16(s_lo, ones);
        __m128i sum_hi32 = _mm_madd_epi16(s_hi, ones);
        acc = _mm_add_epi32(acc, sum_lo32);
        acc = _mm_add_epi32(acc, sum_hi32);
    }
    // horizontal sum of 4x int32 lanes
    uint32_t t[4];
    _mm_storeu_si128((__m128i*)t, acc);
    uint64_t total = (uint64_t)t[0] + (uint64_t)t[1] + (uint64_t)t[2] + (uint64_t)t[3];
    for (; i < n; ++i) {
        int d = (int)a[i] - (int)b[i];
        total += (uint64_t)(d * d);
    }
    return total;
}
