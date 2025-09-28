// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
    "encoding/json"
    "flag"
    "fmt"
    "os"

    "github.com/mfahsold/fluxibri_core/pkg/warpstore"
)

func main() {
    var (
        warpPath string
        dataPath string
        alpha    float64
    )
    flag.StringVar(&warpPath, "warp", "", "path to warp metadata (.warp.gob)")
    flag.StringVar(&dataPath, "data", "", "JSON file containing an array of embedding vectors ([][]float32)")
    flag.Float64Var(&alpha, "alpha", 0.0, "weighting factor for new samples relative to existing embeddings (0..1)")
    flag.Parse()
    if warpPath == "" {
        fmt.Fprintln(os.Stderr, "--warp is required")
        os.Exit(2)
    }
    store, err := warpstore.Load(warpPath)
    if err != nil {
        fmt.Fprintln(os.Stderr, "load warpstore:", err)
        os.Exit(1)
    }
    var samples [][]float32
    if dataPath != "" {
        b, err := os.ReadFile(dataPath)
        if err != nil {
            fmt.Fprintln(os.Stderr, "read data:", err)
            os.Exit(1)
        }
        if err := json.Unmarshal(b, &samples); err != nil {
            fmt.Fprintln(os.Stderr, "parse data:", err)
            os.Exit(1)
        }
    }
    if err := store.UpdateFromBatch(samples, alpha); err != nil {
        fmt.Fprintln(os.Stderr, "update:", err)
        os.Exit(1)
    }
    if err := store.Save(); err != nil {
        fmt.Fprintln(os.Stderr, "save:", err)
        os.Exit(1)
    }
    fmt.Println("PCA refit complete")
}

