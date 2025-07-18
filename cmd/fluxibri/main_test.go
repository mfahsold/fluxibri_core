package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBuildRedisArgs(t *testing.T) {
	args, err := buildRedisArgs("redis-stack-server", "", 1234)
	require.NoError(t, err)
	for _, a := range args {
		require.NotEqual(t, "--loadmodule", a)
	}
}
func TestBuildRedisArgsMissingConf(t *testing.T) {
	_, err := buildRedisArgs("redis-server", "/does/not/exist", 1234)
	require.Error(t, err)
}

func TestBuildDockerRedisArgs(t *testing.T) {
	args := buildDockerRedisArgs(4321)
	require.Equal(t, "docker", args[0])
	require.Contains(t, args, "redis/redis-stack-server:latest")
	require.Contains(t, args, "4321:6379")
}
