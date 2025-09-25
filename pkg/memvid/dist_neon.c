//go:build memvid_simd && arm64

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
// SPDX-License-Identifier: AGPL-3.0-or-later

#include <stdint.h>
#include <stddef.h>
#include <arm_neon.h>

uint64_t dist_sad_8u_neon(const uint8_t* a, const uint8_t* b, size_t n) {
    size_t i = 0;
    uint64x2_t acc = vdupq_n_u64(0);
    for (; i + 32 <= n; i += 32) {
        uint8x16_t va0 = vld1q_u8(a + i);
        uint8x16_t vb0 = vld1q_u8(b + i);
        uint8x16_t va1 = vld1q_u8(a + i + 16);
        uint8x16_t vb1 = vld1q_u8(b + i + 16);
        uint8x16_t abd0 = vabdq_u8(va0, vb0);
        uint8x16_t abd1 = vabdq_u8(va1, vb1);
        uint16x8_t pair0 = vpaddlq_u8(abd0);
        uint16x8_t pair1 = vpaddlq_u8(abd1);
        uint32x4_t sum0 = vpaddlq_u16(pair0);
        uint32x4_t sum1 = vpaddlq_u16(pair1);
        uint64x2_t sum0_64 = vpaddlq_u32(sum0);
        uint64x2_t sum1_64 = vpaddlq_u32(sum1);
        acc = vaddq_u64(acc, sum0_64);
        acc = vaddq_u64(acc, sum1_64);
    }
    uint64_t buf[2];
    vst1q_u64(buf, acc);
    uint64_t total = buf[0] + buf[1];
    for (; i < n; ++i) {
        int ai = a[i];
        int bi = b[i];
        total += (ai >= bi) ? (uint64_t)(ai - bi) : (uint64_t)(bi - ai);
    }
    return total;
}

uint64_t dist_l2_8u_neon(const uint8_t* a, const uint8_t* b, size_t n) {
    size_t i = 0;
    uint32x4_t acc0 = vdupq_n_u32(0);
    uint32x4_t acc1 = vdupq_n_u32(0);
    for (; i + 32 <= n; i += 32) {
        uint8x16_t va0 = vld1q_u8(a + i);
        uint8x16_t vb0 = vld1q_u8(b + i);
        uint8x16_t va1 = vld1q_u8(a + i + 16);
        uint8x16_t vb1 = vld1q_u8(b + i + 16);
        int16x8_t d0 = vreinterpretq_s16_u16(vsubl_u8(vget_low_u8(va0), vget_low_u8(vb0)));
        int16x8_t d1 = vreinterpretq_s16_u16(vsubl_u8(vget_high_u8(va0), vget_high_u8(vb0)));
        int16x8_t d2 = vreinterpretq_s16_u16(vsubl_u8(vget_low_u8(va1), vget_low_u8(vb1)));
        int16x8_t d3 = vreinterpretq_s16_u16(vsubl_u8(vget_high_u8(va1), vget_high_u8(vb1)));
        int16x8_t sq0 = vmulq_s16(d0, d0);
        int16x8_t sq1 = vmulq_s16(d1, d1);
        int16x8_t sq2 = vmulq_s16(d2, d2);
        int16x8_t sq3 = vmulq_s16(d3, d3);
        uint32x4_t sum0 = vpaddlq_u16(vreinterpretq_u16_s16(sq0));
        uint32x4_t sum1 = vpaddlq_u16(vreinterpretq_u16_s16(sq1));
        uint32x4_t sum2 = vpaddlq_u16(vreinterpretq_u16_s16(sq2));
        uint32x4_t sum3 = vpaddlq_u16(vreinterpretq_u16_s16(sq3));
        acc0 = vaddq_u32(acc0, sum0);
        acc0 = vaddq_u32(acc0, sum1);
        acc1 = vaddq_u32(acc1, sum2);
        acc1 = vaddq_u32(acc1, sum3);
    }
    uint32_t buf0[4], buf1[4];
    vst1q_u32(buf0, acc0);
    vst1q_u32(buf1, acc1);
    uint64_t total = (uint64_t)buf0[0] + buf0[1] + buf0[2] + buf0[3] + buf1[0] + buf1[1] + buf1[2] + buf1[3];
    for (; i < n; ++i) {
        int d = (int)a[i] - (int)b[i];
        total += (uint64_t)(d * d);
    }
    return total;
}
