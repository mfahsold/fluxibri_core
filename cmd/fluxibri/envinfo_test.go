// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"io"
	"os"
	"strings"
	"testing"
)

func TestRunEnvInfo(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	defer r.Close()
	old := os.Stdout
	os.Stdout = w
	t.Cleanup(func() { os.Stdout = old })
	defer w.Close()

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
