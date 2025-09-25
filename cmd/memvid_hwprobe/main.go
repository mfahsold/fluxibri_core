// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
    "flag"
    "fmt"
    "os"
    "path/filepath"
    "strings"

    "github.com/mfahsold/llm_local/pkg/memvid"
)

func main() {
    max := flag.Int("n", 32, "max frames to probe")
    device := flag.String("device", "cuda", "hw device: cuda|vaapi|qsv")
    flag.Usage = func() {
        fmt.Fprintf(flag.CommandLine.Output(), "Usage: %s [-n frames] <video>\n", filepath.Base(os.Args[0]))
        flag.PrintDefaults()
    }
    flag.Parse()
    if flag.NArg() < 1 {
        flag.Usage()
        os.Exit(2)
    }
    path := flag.Arg(0)
    var (
        probe *memvid.CUDAHWProbe
        err error
    )
    switch strings.ToLower(*device) {
    case "cuda":
        probe, err = memvid.ProbeCUDAZeroCopy(path, *max)
    case "vaapi":
        probe, err = memvid.ProbeVAAPIZeroCopy(path, *max)
    case "qsv":
        probe, err = memvid.ProbeQSVZeroCopy(path, *max)
    default:
        fmt.Fprintf(os.Stderr, "unknown device %q (use cuda|vaapi|qsv)\n", *device)
        os.Exit(2)
    }
    if err != nil {
        fmt.Fprintf(os.Stderr, "probe failed: %v\n", err)
        os.Exit(1)
    }
    fmt.Printf("%s HW decode: frames=%d size=%dx%d\n", strings.ToUpper(*device), probe.Frames, probe.Width, probe.Height)
}
