// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/credentials/insecure"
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

func TestCollectBuildTagsIncludesWarpWhenStoreWarp(t *testing.T) {
	t.Setenv("CTX_STORE", "warp")
	t.Setenv("WARP_CORE_DISABLE", "")
	t.Setenv("FLUXIBRI_BACKEND", "llama")
	t.Setenv("VOICE_WEBRTC_ENABLED", "0")
	tags := collectBuildTags()
	require.Contains(t, tags, "warp_core")
}

func TestCollectBuildTagsDisableOverridesStore(t *testing.T) {
	t.Setenv("CTX_STORE", "warp")
	t.Setenv("WARP_CORE_DISABLE", "true")
	tags := collectBuildTags()
	require.NotContains(t, tags, "warp_core")
}

func TestCollectBuildTagsForceFlag(t *testing.T) {
	t.Setenv("CTX_STORE", "redissearch")
	t.Setenv("WARP_CORE_DISABLE", "")
	t.Setenv("WARP_CORE_FORCE", "1")
	tags := collectBuildTags()
	require.Contains(t, tags, "warp_core")
}

func TestClientTransportCredentialsInsecureByDefault(t *testing.T) {
	t.Setenv("WORKER_INSECURE", "")
	t.Setenv("GRPC_INSECURE", "")
	t.Setenv("GRPC_SKIP_VERIFY", "")
	t.Setenv("GRPC_CA_FILE", "")
	t.Setenv("CA_CERT", "")
	t.Setenv("TLS_CERT", "")
	t.Setenv("TLS_KEY", "")
	t.Setenv("GRPC_CERT_FILE", "")
	t.Setenv("GRPC_KEY_FILE", "")
	t.Setenv("GRPC_SERVER_NAME", "")
	creds, err := clientTransportCredentials("localhost:9000")
	require.NoError(t, err)
	require.Equal(t, reflect.TypeOf(insecure.NewCredentials()), reflect.TypeOf(creds))
}

func TestClientTransportCredentialsRespectsSkipVerify(t *testing.T) {
	t.Setenv("WORKER_INSECURE", "")
	t.Setenv("GRPC_INSECURE", "")
	t.Setenv("GRPC_SKIP_VERIFY", "1")
	t.Setenv("GRPC_CA_FILE", "")
	t.Setenv("CA_CERT", "")
	t.Setenv("TLS_CERT", "")
	t.Setenv("TLS_KEY", "")
	t.Setenv("GRPC_CERT_FILE", "")
	t.Setenv("GRPC_KEY_FILE", "")
	t.Setenv("GRPC_SERVER_NAME", "")
	creds, err := clientTransportCredentials("localhost:9000")
	require.NoError(t, err)
	require.NotEqual(t, reflect.TypeOf(insecure.NewCredentials()), reflect.TypeOf(creds))
}

func TestClientTransportCredentialsWorkerInsecure(t *testing.T) {
	t.Setenv("WORKER_INSECURE", "1")
	t.Setenv("GRPC_SKIP_VERIFY", "1")
	t.Setenv("GRPC_INSECURE", "")
	t.Setenv("GRPC_CA_FILE", "")
	t.Setenv("CA_CERT", "")
	t.Setenv("TLS_CERT", "")
	t.Setenv("TLS_KEY", "")
	t.Setenv("GRPC_CERT_FILE", "")
	t.Setenv("GRPC_KEY_FILE", "")
	t.Setenv("GRPC_SERVER_NAME", "")
	creds, err := clientTransportCredentials("localhost:9000")
	require.NoError(t, err)
	require.Equal(t, reflect.TypeOf(insecure.NewCredentials()), reflect.TypeOf(creds))
}
