//go:build ignore

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mfahsold/fluxibri_core/pkg/memvid"
)

func main() {
	n := flag.Int("n", 3, "number of sample segments")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: %s [options] <index.mp4>\n", filepath.Base(os.Args[0]))
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() < 1 {
		flag.Usage()
		os.Exit(1)
	}
	path := flag.Arg(0)
	store := memvid.NewStore(filepath.Dir(path), path)
	if err := store.Load(); err != nil {
		fmt.Fprintf(os.Stderr, "load failed: %v\n", err)
		os.Exit(1)
	}
	count, size, err := store.Stats()
	if err != nil {
		fmt.Fprintf(os.Stderr, "stat error: %v\n", err)
	}
	fmt.Printf("Segments: %d\nFile size: %d bytes\n", count, size)
	for i, seg := range store.Sample(*n) {
		fmt.Printf("[%d] %s\n", i, seg)
	}
}
