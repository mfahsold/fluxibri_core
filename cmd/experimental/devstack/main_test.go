// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/mfahsold/fluxibri_core/tests"
	"k8s.io/apimachinery/pkg/util/wait"
)

func TestMain(m *testing.M) {
	os.Setenv("AUTO_SETUP_LLAMA", "0")
	os.Exit(m.Run())
}

func TestFlagForwarding(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Flag Forwarding Test Setup")
	if os.Getenv("RUN_DEVSTACK_TESTS") == "" {
		t.Skip("devstack tests disabled")
	}
	tests.RequireLlamaLib(t)
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..")
	tmp := t.TempDir()
	fluxiDir := filepath.Join(tmp, "cmd", "fluxibri")
	err := os.MkdirAll(fluxiDir, 0o755)
	testutil.AssertNoError(t, err, "creating fluxi directory")
	logger.Metric("fluxi_dir", fluxiDir, "path")

	err = os.WriteFile(filepath.Join(fluxiDir, "go.mod"), []byte("module fluxi\n\ngo 1.25"), 0o644)
	testutil.AssertNoError(t, err, "writing go.mod")
	logger.Success("Go module created")

	outFile := filepath.Join(tmp, "args")
	stub := `package main
import (
        "os"
        "strings"
)
func main() {
        f, _ := os.Create(os.Getenv("OUT_FILE"))
        defer f.Close()
        f.WriteString(strings.Join(os.Args[1:], " "))
}`
	err = os.WriteFile(filepath.Join(fluxiDir, "main.go"), []byte(stub), 0o644)
	testutil.AssertNoError(t, err, "writing main.go stub")
	logger.Success("Main stub created")

	logger.SectionEnd("Flag Forwarding Test Setup")

	logger.SectionStart("Flag Forwarding Execution")
	cmd := exec.Command(config.GoBinary(), "run", "-C", root, "./cmd/devstack", "--dry-run", "--build-images", "--rebuild-binding", "--auto-download")
	cmd.Env = append(os.Environ(),
		"OUT_FILE="+outFile,
		"FLUXIBRI_DIR="+fluxiDir,
		"DEVSTACK_SKIP_PREREQS=1",
	)
	out, err := cmd.CombinedOutput()
	testutil.AssertNoError(t, err, "running devstack command")
	logger.Metric("command_output", string(out), "text")

	data, err := os.ReadFile(outFile)
	testutil.AssertNoError(t, err, "reading output file")
	args := string(data)
	logger.Metric("captured_args", args, "text")

	testutil.AssertTrue(t, strings.Contains(args, "--dry-run"), "dry-run flag forwarded")
	testutil.AssertTrue(t, strings.Contains(args, "--build-images"), "build-images flag forwarded")
	testutil.AssertTrue(t, strings.Contains(args, "--rebuild-binding"), "rebuild-binding flag forwarded")
	testutil.AssertTrue(t, strings.Contains(args, "--auto-download"), "auto-download flag forwarded")
	logger.Success("All flags forwarded correctly")

	logger.SectionEnd("Flag Forwarding Execution")
}

func TestMissingScript(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Missing Script Test Setup")
	tests.RequireLlamaLib(t)
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not available; skipping devstack prerequisite test")
	}
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..")
	logger.Metric("root_dir", root, "path")

	logger.SectionEnd("Missing Script Test Setup")

	logger.SectionStart("Missing Script Execution")
	cmd := exec.Command(config.GoBinary(), "run", "-C", root, "./cmd/devstack")
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), "DEVSTACK_SKIP_PREREQS=1", "AUTO_SETUP_LLAMA=0")
	err := cmd.Run()
	testutil.AssertError(t, err, "expected error when script is missing")
	logger.Success("Error correctly returned for missing script")

	logger.SectionEnd("Missing Script Execution")
}

func TestAutoLoadEnv(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Auto Load Env Test Setup")
	tests.RequireLlamaLib(t)
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..")
	tmp := t.TempDir()
	fluxiDir := filepath.Join(tmp, "cmd", "fluxibri")
	loadenvDir := filepath.Join(tmp, "cmd", "loadenv")

	err := os.MkdirAll(fluxiDir, 0o755)
	testutil.AssertNoError(t, err, "creating fluxi directory")
	err = os.MkdirAll(loadenvDir, 0o755)
	testutil.AssertNoError(t, err, "creating loadenv directory")

	err = os.WriteFile(filepath.Join(fluxiDir, "go.mod"), []byte("module fluxi\n\ngo 1.25"), 0o644)
	testutil.AssertNoError(t, err, "writing fluxi go.mod")
	err = os.WriteFile(filepath.Join(loadenvDir, "go.mod"), []byte("module loadenv\n\ngo 1.25"), 0o644)
	testutil.AssertNoError(t, err, "writing loadenv go.mod")

	outFile := filepath.Join(tmp, "env")
	fluxiStub := `package main
import (
        "os"
)
func main() {
        f, _ := os.Create(os.Getenv("OUT_FILE"))
        defer f.Close()
        f.WriteString(os.Getenv("CGO_CFLAGS") + "\n" + os.Getenv("CGO_LDFLAGS"))
}`
	err = os.WriteFile(filepath.Join(fluxiDir, "main.go"), []byte(fluxiStub), 0o644)
	testutil.AssertNoError(t, err, "writing fluxi stub")

	loadStub := `package main
import (
        "os"
)
func main() {
        os.MkdirAll("config/env", 0o755)
        os.WriteFile("config/env/llama_env.sh", []byte("export CGO_CFLAGS=\"-I/test\"\nexport CGO_LDFLAGS=\"-L/test\""), 0o644)
}`
	err = os.WriteFile(filepath.Join(loadenvDir, "main.go"), []byte(loadStub), 0o644)
	testutil.AssertNoError(t, err, "writing loadenv stub")

	// Ensure PATH only contains our stubs so docker is not detected
	// (the test validates env forwarding, not docker/compose health).
	binDir := filepath.Join(tmp, "bin")
	err = os.Mkdir(binDir, 0o755)
	testutil.AssertNoError(t, err, "creating bin directory")

	realGo, err := exec.LookPath(config.GoBinary())
	testutil.AssertNoError(t, err, "finding go binary")

	goStub := fmt.Sprintf("#!/bin/sh\nexec %s \"$@\"\n", realGo)
	err = os.WriteFile(filepath.Join(binDir, "go"), []byte(goStub), 0o755)
	testutil.AssertNoError(t, err, "writing go stub")

	logger.Success("Test environment setup complete")

	logger.SectionEnd("Auto Load Env Test Setup")

	logger.SectionStart("Auto Load Env Execution")
	cmd := exec.Command(config.GoBinary(), "run", "-C", root, "./cmd/devstack")
	cmd.Env = append(os.Environ(),
		"OUT_FILE="+outFile,
		"CGO_CFLAGS=",
		"CGO_LDFLAGS=",
		// Ensure this pure-Go test invocation does not require a system C compiler
		// when PATH is intentionally minimized.
		"CGO_ENABLED=0",
		"FLUXIBRI_DIR="+fluxiDir,
		"FLUXIBRI_LOADENV_DIR="+loadenvDir,
		"DEVSTACK_SKIP_PREREQS=1",
		"PATH="+binDir,
	)
	out, err := cmd.CombinedOutput()
	testutil.AssertNoError(t, err, "running devstack command")
	logger.Metric("command_output", string(out), "text")

	data, err := os.ReadFile(outFile)
	testutil.AssertNoError(t, err, "reading env file")
	envData := string(data)
	logger.Metric("env_data", envData, "text")

	testutil.AssertEqual(t, "-I/test\n-L/test", envData, "environment variables forwarded correctly")
	logger.Success("Environment variables correctly forwarded")

	logger.SectionEnd("Auto Load Env Execution")
}

func TestMissingEnvFile(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Missing Env File Test Setup")
	tests.RequireLlamaLib(t)
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..")
	tmp := t.TempDir()
	fluxiDir := filepath.Join(tmp, "cmd", "fluxibri")
	loadenvDir := filepath.Join(tmp, "cmd", "loadenv")

	err := os.MkdirAll(fluxiDir, 0o755)
	testutil.AssertNoError(t, err, "creating fluxi directory")
	err = os.MkdirAll(loadenvDir, 0o755)
	testutil.AssertNoError(t, err, "creating loadenv directory")

	err = os.WriteFile(filepath.Join(fluxiDir, "go.mod"), []byte("module fluxi\n\ngo 1.25"), 0o644)
	testutil.AssertNoError(t, err, "writing fluxi go.mod")
	err = os.WriteFile(filepath.Join(loadenvDir, "go.mod"), []byte("module loadenv\n\ngo 1.25"), 0o644)
	testutil.AssertNoError(t, err, "writing loadenv go.mod")

	fluxiStub := `package main
func main() {}
`
	err = os.WriteFile(filepath.Join(fluxiDir, "main.go"), []byte(fluxiStub), 0o644)
	testutil.AssertNoError(t, err, "writing fluxi stub")

	loadStub := `package main
func main() {}
`
	err = os.WriteFile(filepath.Join(loadenvDir, "main.go"), []byte(loadStub), 0o644)
	testutil.AssertNoError(t, err, "writing loadenv stub")

	logger.Success("Test environment setup complete")

	logger.SectionEnd("Missing Env File Test Setup")

	logger.SectionStart("Missing Env File Execution")
	cmd := exec.Command(config.GoBinary(), "run", "-C", root, "./cmd/devstack")
	cmd.Env = append(os.Environ(),
		"CGO_CFLAGS=",
		"CGO_LDFLAGS=",
		"FLUXIBRI_DIR="+fluxiDir,
		"FLUXIBRI_LOADENV_DIR="+loadenvDir,
	)
	cmd.Dir = tmp
	err = cmd.Run()
	testutil.AssertError(t, err, "expected error when env file is missing")
	logger.Success("Error correctly returned for missing env file")

	logger.SectionEnd("Missing Env File Execution")
}

func TestRunSmokeTests(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Run Smoke Tests Setup")
	if os.Getenv("RUN_DEVSTACK_TESTS") == "" {
		t.Skip("devstack tests disabled")
	}
	tests.RequireLlamaLib(t)

	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..")
	tmp := t.TempDir()

	fluxiDir := filepath.Join(tmp, "cmd", "fluxibri")
	err := os.MkdirAll(fluxiDir, 0o755)
	testutil.AssertNoError(t, err, "creating fluxi directory")

	err = os.WriteFile(filepath.Join(fluxiDir, "go.mod"), []byte("module fluxi\n\ngo 1.25"), 0o644)
	testutil.AssertNoError(t, err, "writing go.mod")

	err = os.WriteFile(filepath.Join(fluxiDir, "main.go"), []byte("package main\nfunc main() {}"), 0o644)
	testutil.AssertNoError(t, err, "writing main.go stub")

	binDir := filepath.Join(tmp, "bin")
	err = os.Mkdir(binDir, 0o755)
	testutil.AssertNoError(t, err, "creating bin directory")

	logFile := filepath.Join(tmp, "bash.log")
	bashStub := fmt.Sprintf("#!/bin/sh\necho \"$@\" >> %s\n", logFile)
	err = os.WriteFile(filepath.Join(binDir, "bash"), []byte(bashStub), 0o755)
	testutil.AssertNoError(t, err, "writing bash stub")

	realGo, err := exec.LookPath(config.GoBinary())
	testutil.AssertNoError(t, err, "finding go binary")

	goStub := fmt.Sprintf("#!/bin/sh\nexec %s \"$@\"\n", realGo)
	err = os.WriteFile(filepath.Join(binDir, "go"), []byte(goStub), 0o755)
	testutil.AssertNoError(t, err, "writing go stub")

	logger.Success("Test environment setup complete")

	logger.SectionEnd("Run Smoke Tests Setup")

	logger.SectionStart("Run Smoke Tests Execution")
	cmd := exec.Command(config.GoBinary(), "run", "-C", root, "./cmd/devstack")
	cmd.Env = append(os.Environ(),
		"RUN_SMOKE_TESTS=1",
		"FLUXIBRI_DIR="+fluxiDir,
		"CGO_CFLAGS=1",
		"CGO_LDFLAGS=1",
		"PATH="+binDir+":"+os.Getenv("PATH"),
	)
	out, err := cmd.CombinedOutput()
	testutil.AssertNoError(t, err, "running devstack command")
	logger.Metric("command_output", string(out), "text")

	data, err := os.ReadFile(logFile)
	testutil.AssertNoError(t, err, "reading log file")
	logData := string(data)
	logger.Metric("bash_log", logData, "text")

	testutil.AssertTrue(t, strings.Contains(logData, "run_smoke_tests.sh"), "smoke script was executed")
	logger.Success("Smoke tests script executed correctly")

	logger.SectionEnd("Run Smoke Tests Execution")
}

func TestRedisContainerHealthy(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Redis Container Health Check Setup")
	if os.Getenv("RUN_DEVSTACK_TESTS") == "" {
		t.Skip("devstack tests disabled")
	}
	name := config.RedisContainerName()
	logger.Metric("container_name", name, "text")

	useDocker := false
	if _, err := exec.LookPath("docker"); err == nil {
		if err := exec.Command("docker", "inspect", name).Run(); err == nil {
			useDocker = true
			logger.Success("Docker container found")
		} else {
			logger.Metric("connection_method", "direct_redis", "text")
		}
	} else {
		logger.Metric("docker_available", "false", "boolean")
	}

	logger.SectionEnd("Redis Container Health Check Setup")

	if !useDocker {
		logger.SectionStart("Direct Redis Connection Test")
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		args := []string{"-h", config.RedisHost(), "-p", fmt.Sprint(config.RedisPort()), "PING"}
		if pw := config.RedisPassword(); pw != "" {
			args = append([]string{"-a", pw}, args...)
		}
		logger.Metric("redis_args", fmt.Sprintf("%v", args), "text")

		pong, err := exec.CommandContext(ctx, "redis-cli", args...).CombinedOutput()
		if err != nil || strings.TrimSpace(string(pong)) != "PONG" {
			t.Skipf("%s container not running and ping to %s failed: %v - %s", name, config.RedisAddr(), err, strings.TrimSpace(string(pong)))
		}
		logger.Success("Direct Redis connection successful")
		logger.SectionEnd("Direct Redis Connection Test")
		return
	}

	logger.SectionStart("Docker Container Health Check")
	// skip when container exists but is not running
	out, err := exec.Command("docker", "inspect", "--format", "{{.State.Running}}", name).CombinedOutput()
	testutil.AssertNoError(t, err, "inspecting docker container")
	if strings.TrimSpace(string(out)) != "true" {
		t.Skipf("%s exists but is not running", name)
	}
	logger.Success("Docker container is running")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var lastOut []byte
	err = wait.PollUntilContextCancel(ctx, time.Second, true, func(ctx context.Context) (bool, error) {
		out, err := exec.CommandContext(ctx, "docker", "exec", name, "redis-cli", "ping").CombinedOutput()
		lastOut = out
		if err != nil {
			logger.Metric("ping_attempt", "failed", "status")
			return false, nil
		}
		result := strings.TrimSpace(string(out)) == "PONG"
		if result {
			logger.Success("Redis ping successful")
		}
		return result, nil
	})
	testutil.AssertNoError(t, err, "Redis container health check")
	logger.Metric("final_ping_output", strings.TrimSpace(string(lastOut)), "text")

	logger.SectionEnd("Docker Container Health Check")
}
