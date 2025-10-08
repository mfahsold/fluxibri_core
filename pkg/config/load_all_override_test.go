// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/spf13/viper"
)

func TestLoadAllOverride(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Environment")
	t.Setenv("NO_DOTENV", "")
	envLoaded = false
	writeLocalEnv = func() error { return nil }
	t.Cleanup(func() { writeLocalEnv = WriteLocalEnv })
	dir := t.TempDir()
	testutil.AssertNoError(t, os.WriteFile(filepath.Join(dir, ".env"), []byte("RETRIEVER_PORT=9105\n"), 0o644), "write .env file")
	cwd, _ := os.Getwd()
	testutil.AssertNoError(t, os.Chdir(dir), "change directory")
	defer func() {
		os.Chdir(cwd)
	}()
	logger.SectionEnd("Setup Test Environment")

	logger.SectionStart("Load Configuration")
	viper.Reset()
	os.Unsetenv("RETRIEVER_PORT")
	testutil.AssertNoError(t, LoadAll(), "load configuration")
	logger.SectionEnd("Load Configuration")

	logger.SectionStart("Verify Override")
	testutil.AssertEqual(t, "9105", viper.GetString("RETRIEVER_PORT"), "viper override")
	logger.Success("Configuration override loading works correctly")
	logger.SectionEnd("Verify Override")
}
