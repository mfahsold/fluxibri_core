// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestCompletionCommands(t *testing.T) {
	shells := []string{"bash", "zsh", "fish", "powershell"}
	tmp := t.TempDir()
	os.Setenv("LOG_FILE", filepath.Join(tmp, "fluxi.log"))
	t.Cleanup(func() { os.Unsetenv("LOG_FILE") })
	for _, sh := range shells {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatalf("pipe: %v", err)
		}
		old := os.Stdout
		os.Stdout = w
		t.Cleanup(func() { os.Stdout = old })
		os.Args = []string{"fluxibri", "completion", sh}
		if err := RunE(); err != nil {
			t.Errorf("%s completion failed: %v", sh, err)
		}
		w.Close()
		io.ReadAll(r)
		r.Close()
	}
}
