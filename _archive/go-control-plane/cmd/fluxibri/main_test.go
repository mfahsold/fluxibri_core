// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/buildtags"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/grpcutil"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/credentials/insecure"
)

func TestMain(m *testing.M) {
	if testutil.CurrentTestProfile() == "pure" {
		fmt.Println("skipping cmd/fluxibri tests under TEST_PROFILE=pure")
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestBuildRedisArgs(t *testing.T) {
	args, err := buildRedisArgs("redis-stack-server", "", 1234)
	require.NoError(t, err)
	for _, a := range args {
		require.NotEqual(t, "--loadmodule", a)
	}
	require.Contains(t, args, "--dir")
	require.Contains(t, args, "redis_data")
}

func TestBuildOrRunBinaryReusesExistingWhenFresh(t *testing.T) {
	oldWD, err := os.Getwd()
	require.NoError(t, err)
	defer func() { _ = os.Chdir(oldWD) }()

	tmp := t.TempDir()
	require.NoError(t, os.Chdir(tmp))

	require.NoError(t, os.MkdirAll("build", 0o755))
	binPath := filepath.Join("build", "orchestrator")
	require.NoError(t, os.WriteFile(binPath, []byte("#!/bin/sh\nexit 0\n"), 0o755))
	require.NoError(t, os.WriteFile("dummy.go", []byte("package main\n"), 0o644))
	old := time.Now().Add(-2 * time.Minute)
	require.NoError(t, os.Chtimes("dummy.go", old, old))
	newer := time.Now().Add(-time.Minute)
	require.NoError(t, os.Chtimes(binPath, newer, newer))
	absBinPath, err := filepath.Abs(binPath)
	require.NoError(t, err)

	t.Setenv("FLUXIBRI_BACKEND", "llama")
	t.Setenv("CTX_STORE", "redissearch")
	t.Setenv("LATENT_REASONING_ENABLE", "1")
	t.Setenv("LATENT_REASONER_ADDR", "localhost:9105")
	for _, key := range binaryEnvKeys {
		t.Setenv(key, os.Getenv(key))
	}
	tags := buildtags.Collect()
	require.NoError(t, saveBinaryMetadata(binPath, tags))

	goListJSON := fmt.Sprintf(`{"ImportPath":"%s/cmd/orchestrator","Dir":"%s","GoFiles":["dummy.go"],"Module":{"Path":"%s"}}`, modulePath, tmp, modulePath)

	var calls []string
	oldExec := execCommand
	execCommand = func(name string, args ...string) *exec.Cmd {
		calls = append(calls, strings.Join(append([]string{name}, args...), " "))
		switch {
		case name == "go" && len(args) > 1 && args[0] == "list" && args[1] == "-json":
			return exec.Command("bash", "-lc", fmt.Sprintf("cat <<'EOF'\n%s\nEOF", goListJSON))
		case name == "go" && len(args) > 2 && args[0] == "list" && args[1] == "-json" && args[2] == "-deps":
			return exec.Command("bash", "-lc", "true")
		case name == binPath || name == absBinPath:
			return exec.Command("true")
		default:
			t.Fatalf("unexpected command: %s %v", name, args)
			return exec.Command("false")
		}
	}
	defer func() { execCommand = oldExec }()

	proc, err := buildOrRunBinary("./cmd/orchestrator", nil, false)
	require.NoError(t, err)
	require.NotNil(t, proc)
	<-proc.done

	joined := strings.Join(calls, "\n")
	require.Contains(t, joined, "go list -json")
	require.Contains(t, joined, "-tags=llama")
	require.Contains(t, joined, "latentpb")
	require.NotContains(t, joined, "go build")
}

func TestBuildOrRunBinaryBuildsWhenStale(t *testing.T) {
	oldWD, err := os.Getwd()
	require.NoError(t, err)
	defer func() { _ = os.Chdir(oldWD) }()

	tmp := t.TempDir()
	require.NoError(t, os.Chdir(tmp))

	t.Setenv("FLUXIBRI_BACKEND", "llama")
	t.Setenv("CTX_STORE", "redissearch")
	t.Setenv("WARP_CORE_DISABLE", "")
	t.Setenv("WARP_CORE_FORCE", "")
	t.Setenv("VOICE_WEBRTC_ENABLED", "0")
	t.Setenv("LATENT_REASONING_ENABLE", "1")
	t.Setenv("LATENT_REASONER_ADDR", "localhost:9105")

	require.NoError(t, os.MkdirAll("build", 0o755))
	binPath := filepath.Join("build", "orchestrator")
	require.NoError(t, os.WriteFile(binPath, []byte("#!/bin/sh\nexit 0\n"), 0o755))
	require.NoError(t, os.WriteFile("dummy.go", []byte("package main\n"), 0o644))

	tags := buildtags.Collect()
	require.NoError(t, saveBinaryMetadata(binPath, tags))
	old := time.Now().Add(-2 * time.Minute)
	require.NoError(t, os.Chtimes(binPath, old, old))
	require.NoError(t, os.Chtimes("dummy.go", time.Now(), time.Now()))
	absBinPath, err := filepath.Abs(binPath)
	require.NoError(t, err)

	var calls []string
	oldExec := execCommand
	execCommand = func(name string, args ...string) *exec.Cmd {
		calls = append(calls, strings.Join(append([]string{name}, args...), " "))
		switch {
		case name == "go" && len(args) > 1 && args[0] == "list" && args[1] == "-json":
			json := fmt.Sprintf("{\"ImportPath\":\"%s/cmd/orchestrator\",\"Dir\":\"%s\",\"GoFiles\":[\"dummy.go\"],\"Module\":{\"Path\":\"%s\"}}", modulePath, tmp, modulePath)
			return exec.Command("bash", "-lc", fmt.Sprintf("cat <<'EOF'\n%s\nEOF", json))
		case name == "go" && len(args) > 2 && args[0] == "list" && args[1] == "-json" && args[2] == "-deps":
			return exec.Command("true")
		case name == "go" && len(args) > 0 && args[0] == "build":
			script := fmt.Sprintf("mkdir -p %s && printf '#!/bin/sh\nexit 0\n' > %s && chmod +x %s", filepath.Dir(binPath), binPath, binPath)
			return exec.Command("bash", "-lc", script)
		case name == binPath || name == absBinPath:
			return exec.Command("true")
		default:
			t.Fatalf("unexpected command: %s %v", name, args)
			return exec.Command("false")
		}
	}
	defer func() { execCommand = oldExec }()

	proc, err := buildOrRunBinary("./cmd/orchestrator", nil, false)
	require.NoError(t, err)
	require.NotNil(t, proc)
	<-proc.done

	joined := strings.Join(calls, "\n")
	require.Contains(t, joined, "go build -o ")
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
	require.Contains(t, args, "./deploy/configs/redis.conf:/redis.conf:ro")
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
	tags := buildtags.Collect()
	require.Contains(t, tags, "warp_core")
}

func TestCollectBuildTagsDisableOverridesStore(t *testing.T) {
	t.Setenv("CTX_STORE", "warp")
	t.Setenv("WARP_CORE_DISABLE", "true")
	tags := buildtags.Collect()
	require.NotContains(t, tags, "warp_core")
}

func TestCollectBuildTagsForceFlag(t *testing.T) {
	t.Setenv("CTX_STORE", "redissearch")
	t.Setenv("WARP_CORE_DISABLE", "")
	t.Setenv("WARP_CORE_FORCE", "1")
	tags := buildtags.Collect()
	require.Contains(t, tags, "warp_core")
}

func TestCollectBuildTagsAddsEmbedGRPC(t *testing.T) {
	t.Setenv("CTX_STORE", "warp")
	t.Setenv("WARP_CORE_DISABLE", "")
	t.Setenv("EMBED_GRPC_ADDR", "127.0.0.1:8125")
	tags := buildtags.Collect()
	require.Contains(t, tags, "embed_grpc")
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
	creds, err := grpcutil.ClientTransportCredentials("localhost:9000")
	require.NoError(t, err)
	require.Equal(t, reflect.TypeOf(insecure.NewCredentials()), reflect.TypeOf(creds))
}

func TestEnvExportHelpers(t *testing.T) {
	oldWD, err := os.Getwd()
	require.NoError(t, err)
	defer func() { _ = os.Chdir(oldWD) }()

	tmp := t.TempDir()
	require.NoError(t, os.Chdir(tmp))

	require.NoError(t, os.WriteFile(".env", []byte("FOO=foo\nBAR=default\n"), 0o644))
	require.NoError(t, os.WriteFile(".env.local", []byte("BAR=ba'z\nGRPC_CA_FILE=certs/ca.crt\n"), 0o644))
	t.Setenv("HOME", tmp)

	require.NoError(t, config.LoadAll())

	keys, fallbacks, err := envExportSnapshot()
	require.NoError(t, err)
	require.Contains(t, keys, "FOO")
	require.Contains(t, keys, "BAR")
	require.Contains(t, keys, "GRPC_CA_FILE")

	lines := formatEnvExports(keys, fallbacks, false, false)
	require.NotEmpty(t, lines)
	mapped := make(map[string]string)
	for _, line := range lines {
		parts := strings.SplitN(line, "=", 2)
		require.Len(t, parts, 2)
		key := strings.TrimPrefix(parts[0], "export ")
		mapped[key] = parts[1]
	}
	require.Equal(t, "'foo'", mapped["FOO"])
	require.Equal(t, "'ba'\"'\"'z'", mapped["BAR"])
	require.Equal(t, "'certs/ca.crt'", mapped["GRPC_CA_FILE"])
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
	creds, err := grpcutil.ClientTransportCredentials("localhost:9000")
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
	creds, err := grpcutil.ClientTransportCredentials("localhost:9000")
	require.NoError(t, err)
	require.Equal(t, reflect.TypeOf(insecure.NewCredentials()), reflect.TypeOf(creds))
}
