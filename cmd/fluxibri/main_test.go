package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestModulesDirectoryRelative(t *testing.T) {
	os.Setenv("REDIS_MODULES_DIR", "modules")
	t.Cleanup(func() { os.Unsetenv("REDIS_MODULES_DIR") })
	dir := modulesDirectory()
	require.True(t, filepath.IsAbs(dir))
}
