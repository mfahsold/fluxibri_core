package main

import (
	"flag"
	"log"

	"github.com/mfahsold/llm_local/pkg/ragnarok"
)

func main() {
	dataset := flag.String("dataset", "", "path to benchmark dataset")
	flag.Parse()
	if *dataset == "" {
		log.Fatal("-dataset is required")
	}
	if err := ragnarok.Run(*dataset); err != nil {
		log.Fatalf("benchmark failed: %v", err)
	}
}
