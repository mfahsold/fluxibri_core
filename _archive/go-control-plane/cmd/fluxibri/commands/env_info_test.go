// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/stretchr/testify/require"
)

func TestNewEnvInfoCommandPrintsDetails(t *testing.T) {
	t.Setenv("GO_BINARY", "go")
	t.Setenv("SMALL_MODEL_PATH", "/models/small")
	t.Setenv("BIG_MODEL_PATH", "/models/big")
	t.Setenv("MICRO_MODEL_PATH", "/models/micro")
	t.Setenv("MODEL_CACHE", "/cache")

	execCalls := map[string]int{}
	runner := func(name string, args ...string) *exec.Cmd {
		key := strings.Join(append([]string{name}, args...), " ")
		execCalls[key]++
		switch key {
		case config.GoBinary() + " version":
			return exec.Command("echo", "go version go1.25.0")
		case "docker --version":
			return exec.Command("echo", "Docker version 27.0.0, build cafebabe")
		case "sysctl -n machdep.cpu.brand_string":
			return exec.Command("echo", "Fancy CPU 9000")
		default:
			return exec.Command("false")
		}
	}

	readFile := func(path string) ([]byte, error) {
		switch path {
		case "/etc/os-release":
			return []byte("PRETTY_NAME=\"FluxOS 1.0\"\n"), nil
		case "/proc/cpuinfo":
			if runtime.GOOS == "linux" {
				return []byte("model name\t: Fancy CPU 9000\n"), nil
			}
			return nil, os.ErrNotExist
		default:
			return nil, os.ErrNotExist
		}
	}

	cmd := NewEnvInfoCommand(runner, readFile)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(io.Discard)

	require.NoError(t, cmd.Execute())
	out := buf.String()

	require.Contains(t, out, "go version: go version go1.25.0\n")
	require.Contains(t, out, "os release: FluxOS 1.0")
	require.Contains(t, out, "cpu: Fancy CPU 9000")
	require.Contains(t, out, "docker: Docker version 27.0.0, build cafebabe\n")
	require.Contains(t, out, "SMALL_MODEL_PATH=/models/small")
	require.Contains(t, out, "MICRO_MODEL_PATH=/models/micro")

	if runtime.GOOS == "linux" {
		require.Equal(t, 1, execCalls[config.GoBinary()+" version"])
		require.Equal(t, 1, execCalls["docker --version"])
	} else {
		require.GreaterOrEqual(t, execCalls["sysctl -n machdep.cpu.brand_string"], 1)
	}
}

func TestWriteEnvInfoHandlesMissingBinariesGracefully(t *testing.T) {
	t.Setenv("SMALL_MODEL_PATH", "")
	t.Setenv("BIG_MODEL_PATH", "")
	t.Setenv("MICRO_MODEL_PATH", "")
	t.Setenv("MODEL_CACHE", "")

	buf := new(bytes.Buffer)
	err := writeEnvInfo(buf, func(string, ...string) *exec.Cmd { return nil }, func(string) ([]byte, error) {
		return nil, os.ErrNotExist
	})
	require.NoError(t, err)
	out := buf.String()

	require.Contains(t, out, "go version: go not found")
	require.Contains(t, out, "docker: docker not found")
	require.Contains(t, out, "SMALL_MODEL_PATH=")
	require.Contains(t, out, "MODEL_CACHE=")
}

func TestWriteEnvInfoPropagatesWriterErrors(t *testing.T) {
	errTest := errors.New("boom")
	writer := failingWriter{err: errTest}
	got := writeEnvInfo(&writer, func(string, ...string) *exec.Cmd { return nil }, func(string) ([]byte, error) {
		return nil, os.ErrNotExist
	})
	require.ErrorIs(t, got, errTest)
}

type failingWriter struct {
	err error
}

func (w *failingWriter) Write(p []byte) (int, error) {
	return 0, w.err
}
