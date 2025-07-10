package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestRunEnvInfo(t *testing.T) {
	var buf bytes.Buffer
	old := os.Stdout
	os.Stdout = &buf
	t.Cleanup(func() { os.Stdout = old })

	runEnvInfo(nil, nil)

	out := buf.String()
	if !strings.Contains(out, "go version") {
		t.Fatalf("missing go version: %q", out)
	}
	if !strings.Contains(out, "os release") {
		t.Fatalf("missing os release: %q", out)
	}
}
