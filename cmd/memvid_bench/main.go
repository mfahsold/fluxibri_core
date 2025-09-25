// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
    "flag"
    "fmt"
    "os"
    "os/exec"
    "path/filepath"
    "strings"
    "time"

    "github.com/mfahsold/llm_local/pkg/memvid"
    "context"
)

func main() {
    var (
        mode    = flag.String("mode", "decode", "bench: decode|encode|dist")
        device  = flag.String("device", "", "hwaccel for decode smoke: cuda|vaapi|qsv|none")
        source  = flag.String("energy", "", "energy source: auto|rapl|nvml|levelzero (optional)")
        width   = flag.Int("w", 1920, "encode: width")
        height  = flag.Int("h", 1080, "encode: height")
        frames  = flag.Int("n", 180, "encode/decode: frame count")
        encoder = flag.String("encoder", "libx264", "encode: ffmpeg encoder (h264_nvenc|hevc_qsv|...)")
    )
    flag.Usage = func() {
        fmt.Fprintf(flag.CommandLine.Output(), "Usage: %s [options] <file>\n", filepath.Base(os.Args[0]))
        flag.PrintDefaults()
    }
    flag.Parse()

    var in string
    if *mode == "decode" || *mode == "dist" {
        if flag.NArg() < 1 {
            flag.Usage()
            os.Exit(2)
        }
        in = flag.Arg(0)
    }

    sampler, tag, wrap, _ := memvid.NewEnergySampler(*source)
    startUj := uint64(0)
    if sampler != nil {
        if v, err := sampler(); err == nil {
            startUj = v
        }
    }
    t0 := time.Now()

    switch strings.ToLower(*mode) {
    case "decode":
        if err := ffmpegNull(*device, in); err != nil {
            fmt.Fprintf(os.Stderr, "decode failed: %v\n", err)
            os.Exit(1)
        }
    case "encode":
        // Synthesize gray NV12 frames and encode to a temp file.
        out := filepath.Join(os.TempDir(), fmt.Sprintf("memvid_bench_%d.mp4", time.Now().UnixNano()))
        buf := makeNV12Gray(*width, *height)
        framesBuf := make([][]byte, *frames)
        for i := 0; i < *frames; i++ { framesBuf[i] = buf }
        ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
        defer cancel()
        if err := memvid.EncodeMemvidShard(ctx, framesBuf, *width, *height, 30, *encoder, out); err != nil {
            fmt.Fprintf(os.Stderr, "encode failed: %v\n", err)
            os.Exit(1)
        }
        _ = os.Remove(out)
    case "dist":
        // Allocate two Y planes and compute distances repeatedly.
        w, h := 1024, 576
        a := make([]byte, w*h)
        b := make([]byte, w*h)
        for i := range a { a[i] = byte(i) }
        for i := range b { b[i] = byte(255 - (i & 255)) }
        var sum uint64
        for i := 0; i < 500; i++ {
            v, err := memvid.DistL2_8u(a, b)
            if err != nil { fmt.Fprintln(os.Stderr, err); os.Exit(1) }
            sum += v
        }
        // prevent dead-code elimination
        if sum == 0 { fmt.Print("") }
    default:
        fmt.Fprintf(os.Stderr, "unknown mode %q\n", *mode)
        os.Exit(2)
    }

    dur := time.Since(t0)
    var deltaUj uint64
    if sampler != nil {
        if v, err := sampler(); err == nil {
            if v >= startUj {
                deltaUj = v - startUj
            } else if wrap > 0 {
                deltaUj = (wrap - startUj) + v
            }
        }
    }
    if tag != "" {
        fmt.Printf("time=%0.3fs energy=%0.6f J (source=%s)\n", dur.Seconds(), float64(deltaUj)/1e6, tag)
    } else {
        fmt.Printf("time=%0.3fs\n", dur.Seconds())
    }
}

func ffmpegNull(device, path string) error {
    args := []string{"-hide_banner", "-loglevel", "error"}
    if device != "" && device != "none" {
        args = append(args, "-hwaccel", device)
    }
    args = append(args, "-i", path, "-f", "null", "-")
    cmd := exec.Command("ffmpeg", args...)
    cmd.Stderr = os.Stderr
    return cmd.Run()
}

func makeNV12Gray(w, h int) []byte {
    y := make([]byte, w*h)
    for i := range y { y[i] = 128 }
    uv := make([]byte, (w*h)/2)
    for i := range uv { uv[i] = 128 }
    return append(y, uv...)
}

 
