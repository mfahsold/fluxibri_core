package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/mfahsold/llm_local/pkg/memvid"
)

func usage() {
	fmt.Fprintf(os.Stderr, "Usage: %s <index.mp4> [samples]\n", filepath.Base(os.Args[0]))
	os.Exit(1)
}

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	path := os.Args[1]
	n := 3
	if len(os.Args) > 2 {
		if v, err := strconv.Atoi(os.Args[2]); err == nil && v > 0 {
			n = v
		}
	}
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
	for i, seg := range store.Sample(n) {
		fmt.Printf("[%d] %s\n", i, seg)
	}
}
