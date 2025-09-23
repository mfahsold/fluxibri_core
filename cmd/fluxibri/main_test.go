// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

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
	require.Contains(t, args, "--dir")
	require.Contains(t, args, "redis_data")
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
	require.Contains(t, args, "./redis.conf:/redis.conf:ro")
	require.Contains(t, args, "redis_data:/data")
	require.Equal(t, "sh", args[len(args)-3])
	require.Equal(t, "-c", args[len(args)-2])
	require.Contains(t, args[len(args)-1], "redis-stack-server /tmp/redis.conf")
}
