package main

import (
	"io"
	"os"
	"strings"
	"testing"
)

func TestRunEnvInfo(t *testing.T) {
	r, w, _ := os.Pipe()
	old := os.Stdout
	os.Stdout = w
	t.Cleanup(func() { os.Stdout = old })

	runEnvInfo(nil, nil)
	w.Close()
	outBytes, _ := io.ReadAll(r)

	out := string(outBytes)
	if !strings.Contains(out, "go version") {
		t.Fatalf("missing go version: %q", out)
	}
	if !strings.Contains(out, "os release") {
		t.Fatalf("missing os release: %q", out)
	}
}
