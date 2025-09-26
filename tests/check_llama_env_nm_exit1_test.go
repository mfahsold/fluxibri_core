// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/config"
)

func TestCheckLlamaEnvNmExit1(t *testing.T) {
	RequireLlamaEnv(t)

	nmPath, err := exec.LookPath("nm")
	if err != nil {
		t.Skip("nm not found")
	}

	tmp := t.TempDir()
	stub := filepath.Join(tmp, "nm")
	script := fmt.Sprintf("#!/bin/sh\n%s \"$@\"\nif [ \"$1\" = \"-u\" ]; then exit 1; fi\n", nmPath)
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatalf("write stub: %v", err)
	}
	oldPath := os.Getenv("PATH")
	if err := os.Setenv("PATH", tmp+":"+oldPath); err != nil {
		t.Fatalf("setenv: %v", err)
	}
	defer func() {
		if err := os.Setenv("PATH", oldPath); err != nil {
			t.Fatalf("reset PATH: %v", err)
		}
	}()

	if err := config.CheckLlamaEnv(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
