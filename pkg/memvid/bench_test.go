// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package memvid

import (
    "context"
    "math/rand"
    "os"
    "os/exec"
    "testing"
    "time"

    "github.com/mfahsold/llm_local/pkg/config"
)

func BenchmarkDistL2_8u_1MiB(b *testing.B) {
    n := 1 << 20 // 1 MiB
    a := make([]byte, n)
    b2 := make([]byte, n)
    for i := range a { a[i] = byte(rand.Intn(256)) }
    for i := range b2 { b2[i] = byte(rand.Intn(256)) }
    b.ReportAllocs()
    b.ResetTimer()
    var sink uint64
    for i := 0; i < b.N; i++ {
        v, err := DistL2_8u(a, b2)
        if err != nil { b.Fatal(err) }
        sink += v
    }
    _ = sink
}

func BenchmarkDistSAD_8u_1MiB(b *testing.B) {
    n := 1 << 20
    a := make([]byte, n)
    b2 := make([]byte, n)
    for i := range a { a[i] = byte(rand.Intn(256)) }
    for i := range b2 { b2[i] = byte(rand.Intn(256)) }
    b.ReportAllocs()
    b.ResetTimer()
    var sink uint64
    for i := 0; i < b.N; i++ {
        v, err := DistSAD_8u(a, b2)
        if err != nil { b.Fatal(err) }
        sink += v
    }
    _ = sink
}

// Optional encode benchmark (only runs when FFMPEG is present and MEMVID_BENCH=1)
func BenchmarkEncodeMemvidShard_256x144_60(b *testing.B) {
    if testing.Short() || os.Getenv("MEMVID_BENCH") == "" {
        b.Skip("set MEMVID_BENCH=1 to run encode bench")
    }
    if _, err := exec.LookPath(config.FFMPEGPath()); err != nil {
        b.Skip("ffmpeg not found")
    }
    w, h := 256, 144
    frame := make([]byte, w*h + (w*h)/2)
    for i := 0; i < len(frame); i++ { frame[i] = 128 }
    frames := make([][]byte, 60)
    for i := range frames { frames[i] = frame }
    b.ReportAllocs()
    b.ResetTimer()
    for i := 0; i < b.N; i++ {
        ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
        _ = cancel
        out := tempPath("bench_enc_*.mp4")
        if err := EncodeMemvidShard(ctx, frames, w, h, 60, "libx264", out); err != nil {
            b.Fatal(err)
        }
        _ = removeFile(out)
    }
}

    // tiny helpers using stdlib
    func tempPath(pattern string) string { f, _ := os.CreateTemp("", pattern); name := f.Name(); _ = f.Close(); return name }
    func removeFile(path string) error { return os.Remove(path) }
