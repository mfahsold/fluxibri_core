// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/testhelpers"
)

func TestDownloadModelsEnvPermission(t *testing.T) {
	if os.Getenv("RUN_DEVSTACK_TESTS") == "" {
		t.Skip("devstack tests disabled")
	}
	RequireLlamaLib(t)
	testhelpers.UnsetAliases(t)

	repoRoot, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}

	tmp := t.TempDir()
	if err := os.Chmod(tmp, 0o777); err != nil {
		t.Fatal(err)
	}
	gocache := filepath.Join(tmp, "gocache")
	if err := os.Mkdir(gocache, 0o777); err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(tmp, "cache")
	if err := os.Mkdir(cache, 0o555); err != nil {
		t.Fatal(err)
	}

	src := filepath.Join(tmp, "src.gguf")
	if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(testhelpers.EnsureTool(t, config.GoBinary()), "run", "./cmd/download_models_env", "--no-dotenv", "--download")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(),
		"SMALL_MODEL_REPO=file://"+src,
		"MODEL_CACHE="+cache,
		"GOCACHE="+gocache,
		"CGO_ENABLED=1",
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 65534, Gid: 65534}}
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected failure\n%s", out)
	}
	if !strings.Contains(string(out), "permission denied: set MODEL_CACHE to a writable directory") {
		t.Fatalf("unexpected output: %s", out)
	}
}
