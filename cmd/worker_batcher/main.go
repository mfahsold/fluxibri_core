//go:build batcherproto

package main

import "fmt"

func main() {
	// TODO: manage a prompt queue and process items sequentially
	// TODO: expose a request API to submit prompts
	// TODO: persist and reuse the KV cache between jobs
	fmt.Println("worker_batcher prototype")
}
