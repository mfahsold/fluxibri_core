//go:build ignore
//go:build ignore
//go:build ignore

package main

import (
	"fmt"
	"net/http"
	"time"
)

// Simple test to verify health endpoints work
func main() {
	// Test health endpoint
	resp1, err1 := http.Get("http://localhost:8081/health")
	if err1 != nil {
		fmt.Printf("Health endpoint test failed: %v\n", err1)
	} else {
		fmt.Printf("Health endpoint status: %d\n", resp1.StatusCode)
		resp1.Body.Close()
	}

	// Test ready endpoint
	resp2, err2 := http.Get("http://localhost:8081/ready")
	if err2 != nil {
		fmt.Printf("Ready endpoint test failed: %v\n", err2)
	} else {
		fmt.Printf("Ready endpoint status: %d\n", resp2.StatusCode)
		resp2.Body.Close()
	}

	time.Sleep(time.Second) // Let goroutines clean up
}
