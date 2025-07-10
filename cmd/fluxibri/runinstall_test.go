package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRunInstallAptCommands(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("apt flow not used on darwin")
	}
	tmp := t.TempDir()
	aptLog := filepath.Join(tmp, "apt.log")
	aptGet := filepath.Join(tmp, "apt-get")
	aptCache := filepath.Join(tmp, "apt-cache")
	aptStub := "#!/bin/sh\necho \"$@\" >> \"" + aptLog + "\"\nif [ \"$1\" = install ]; then echo DEBIAN_FRONTEND=$DEBIAN_FRONTEND >> \"" + aptLog + "\"; fi\n"
	cacheStub := "#!/bin/sh\necho \"$@\" >> \"" + aptLog + "\"\nexit 0\n"
	require.NoError(t, writeStub(aptGet, aptStub))
	require.NoError(t, writeStub(aptCache, cacheStub))

	t.Setenv("PATH", tmp+":"+os.Getenv("PATH"))
	require.NoError(t, runInstall(true, false))

	data, err := os.ReadFile(aptLog)
	require.NoError(t, err)
	out := string(data)
	require.Contains(t, out, "update")
	require.Contains(t, out, "install")
	require.Contains(t, out, "DEBIAN_FRONTEND=noninteractive")
}

func TestRunInstallVerbose(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("apt flow not used on darwin")
	}
	tmp := t.TempDir()
	logPath := filepath.Join(tmp, "apt.log")
	aptGet := filepath.Join(tmp, "apt-get")
	aptCache := filepath.Join(tmp, "apt-cache")
	aptStub := "#!/bin/sh\necho \"$@\" >> \"" + logPath + "\"\n"
	cacheStub := "#!/bin/sh\nexit 0\n"
	require.NoError(t, writeStub(aptGet, aptStub))
	require.NoError(t, writeStub(aptCache, cacheStub))
	t.Setenv("PATH", tmp+":"+os.Getenv("PATH"))

	require.NoError(t, runInstall(true, true))
	data, err := os.ReadFile(logPath)
	require.NoError(t, err)
	out := string(data)
	require.Contains(t, out, "Debug::pkgProblemResolver=yes")
}

func TestRunInstallAbort(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("apt flow not used on darwin")
	}
	r, w, _ := os.Pipe()
	_, _ = w.Write([]byte("n\n"))
	w.Close()
	old := os.Stdin
	os.Stdin = r
	defer func() { os.Stdin = old }()

	err := runInstall(false, false)
	require.Error(t, err)
}

func TestRunInstallNoAptGet(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("apt flow not used on darwin")
	}
	t.Setenv("PATH", filepath.Join(t.TempDir(), "bin"))
	err := runInstall(true, false)
	require.Error(t, err)
}

func TestRunInstallFallback(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("apt flow not used on darwin")
	}
	tmp := t.TempDir()
	logPath := filepath.Join(tmp, "apt.log")
	aptGet := filepath.Join(tmp, "apt-get")
	aptCache := filepath.Join(tmp, "apt-cache")
	aptStub := "#!/bin/sh\necho \"$@\" >> \"" + logPath + "\"\n"
	cacheStub := "#!/bin/sh\nexit 1\n"
	require.NoError(t, writeStub(aptGet, aptStub))
	require.NoError(t, writeStub(aptCache, cacheStub))
	t.Setenv("PATH", tmp+":"+os.Getenv("PATH"))

	require.NoError(t, runInstall(true, false))
	data, err := os.ReadFile(logPath)
	require.NoError(t, err)
	if !strings.Contains(string(data), "redis-server") {
		t.Errorf("fallback not used: %s", data)
	}
}
