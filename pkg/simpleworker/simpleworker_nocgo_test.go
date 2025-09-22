//go:build !cgo

package simpleworker

import (
    "context"
    "testing"
)

// Ensure the stubbed simpleworker returns a clear error without CGO.
func TestRun_NoCGO(t *testing.T) {
    err := Run(context.Background(), Options{Name: "test"}, nil)
    if err == nil {
        t.Fatalf("expected error from Run without CGO")
    }
}

