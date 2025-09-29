// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !smoke

package tests

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/joho/godotenv"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"k8s.io/apimachinery/pkg/util/wait"
)

func TestMain(m *testing.M) {
	if wd, err := os.Getwd(); err == nil {
		if strings.HasSuffix(wd, string(os.PathSeparator)+"tests") {
			root := filepath.Dir(wd)
			if err := os.Chdir(root); err != nil {
				fmt.Fprintf(os.Stderr, "unable to chdir to repo root: %v\n", err)
			}
			_ = os.Setenv("FLUXIBRI_REPO_ROOT", root)
		}
	}
	_ = godotenv.Load(".env")
	os.Setenv("CI", "1")
	if os.Getenv("SKIP_INTEGRATION_TESTS") == "" {
		os.Setenv("SKIP_INTEGRATION_TESTS", "1")
	}

	if _, err := exec.LookPath("docker"); err == nil {
		name := config.RedisContainerName()
		if err := exec.Command("docker", "inspect", name).Run(); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			var lastOut []byte
			err := wait.PollUntilContextCancel(ctx, time.Second, true, func(ctx context.Context) (bool, error) {
				out, err := exec.CommandContext(ctx, "docker", "exec", name, "redis-cli", "ping").CombinedOutput()
				lastOut = out
				if err != nil {
					return false, nil
				}
				s := strings.TrimSpace(string(out))
				return s == "PONG" || strings.Contains(s, "NOAUTH"), nil
			})
			if err != nil {
				fmt.Fprintf(os.Stderr, "%s unreachable: %v\nlast output: %s\n", name, err, strings.TrimSpace(string(lastOut)))
				os.Exit(1)
			}
		}
	}

	os.Exit(m.Run())
}
