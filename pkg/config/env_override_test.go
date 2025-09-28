// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadEnvOverride(t *testing.T) {
    t.Setenv("NO_DOTENV", "")
    envLoaded = false
	writeLocalEnv = func() error { return nil }
	t.Cleanup(func() { writeLocalEnv = WriteLocalEnv })
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, ".env"), []byte("ORCHESTRATOR_GRPC_PORT=9100\n"), 0o644)
	cwd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(cwd)

	os.Unsetenv("ORCHESTRATOR_GRPC_PORT")
	if err := LoadEnv(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if os.Getenv("ORCHESTRATOR_GRPC_PORT") != "9100" {
		t.Fatalf("env override failed: %s", os.Getenv("ORCHESTRATOR_GRPC_PORT"))
	}
}
