// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"

	"github.com/mfahsold/fluxibri_core/pkg/config"
)

func TestDevUpLoadsEnv(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not found")
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, ".env"), []byte("REDIS_HOST=1.2.3.4\n"), 0o644)
	cwd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(cwd)

	os.Unsetenv("REDIS_HOST")
	viper.Reset()
	require.NoError(t, config.LoadAll())
	viper.Set("DEVUP_TEST", "init")

	runDevUp(false, nil, 0)

	if got := os.Getenv("REDIS_HOST"); got != "1.2.3.4" {
		t.Fatalf("env not loaded: %q", got)
	}
}
