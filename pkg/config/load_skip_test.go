// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
)

func TestLoadSkipAfterLoadEnv(t *testing.T) {
    t.Setenv("NO_DOTENV", "")
    envLoaded = false
	viper.Reset()
	writeLocalEnv = func() error { return nil }
	t.Cleanup(func() { writeLocalEnv = WriteLocalEnv })
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, ".env"), []byte("REDIS_HOST=fromfile\n"), 0o644)
	cwd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(cwd)

	t.Setenv("REDIS_HOST", "")
	if err := LoadEnv(); err != nil {
		t.Fatalf("loadenv: %v", err)
	}
	t.Setenv("REDIS_HOST", "custom")
	Load()
	if os.Getenv("REDIS_HOST") != "custom" {
		t.Fatalf("env overwritten: %s", os.Getenv("REDIS_HOST"))
	}
}
