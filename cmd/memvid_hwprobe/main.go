// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
    "flag"
    "fmt"
    "os"
    "path/filepath"

    "github.com/mfahsold/llm_local/pkg/memvid"
)

func main() {
    max := flag.Int("n", 32, "max frames to probe")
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
    probe, err := memvid.ProbeCUDAZeroCopy(path, *max)
    if err != nil {
        fmt.Fprintf(os.Stderr, "probe failed: %v\n", err)
        os.Exit(1)
    }
    fmt.Printf("CUDA HW decode: frames=%d size=%dx%d\n", probe.Frames, probe.Width, probe.Height)
}

