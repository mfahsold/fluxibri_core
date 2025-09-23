// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package logging

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInit(t *testing.T) {
	err := InitWithFormat("debug", "json")
	require.NoError(t, err)
	require.NotNil(t, Logger)
}

func TestInitWithFile(t *testing.T) {
	err := InitWithFileFormat("debug", "test.log", "json")
	require.NoError(t, err)
	require.NotNil(t, Logger)
	_ = Logger.Sync()
	os.Remove("test.log")
}
func TestInitFromEnv(t *testing.T) {
	require.NoError(t, os.Setenv("LOG_LEVEL", "debug"))
	require.NoError(t, os.Setenv("LOG_FORMAT", "json"))
	t.Cleanup(func() { require.NoError(t, os.Unsetenv("LOG_LEVEL")) })
	t.Cleanup(func() { require.NoError(t, os.Unsetenv("LOG_FORMAT")) })
	err := InitFromEnv("info")
	require.NoError(t, err)
	require.NotNil(t, Logger)
}
