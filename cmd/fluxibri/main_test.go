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

func TestBuildRedisArgs(t *testing.T) {
	tmpDir := t.TempDir()
	os.Setenv("REDIS_MODULES_DIR", tmpDir)
	t.Cleanup(func() { os.Unsetenv("REDIS_MODULES_DIR") })
	mod := filepath.Join(tmpDir, "test.so")
	require.NoError(t, os.WriteFile(mod, []byte("x"), 0o644))

	args, err := buildRedisArgs("redis-server", "", 1234)
	require.NoError(t, err)
	require.Contains(t, args, "--loadmodule")
	require.Contains(t, args, mod)

	args, err = buildRedisArgs("redis-stack-server", "", 1234)
	require.NoError(t, err)
	for _, a := range args {
		require.NotEqual(t, "--loadmodule", a)
	}
}
func TestBuildRedisArgsMissingConf(t *testing.T) {
	_, err := buildRedisArgs("redis-server", "/does/not/exist", 1234)
	require.Error(t, err)
}
