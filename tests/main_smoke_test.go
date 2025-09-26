// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build smoke

package tests

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/joho/godotenv"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"k8s.io/apimachinery/pkg/util/wait"
)

func TestMain(m *testing.M) {
	_ = godotenv.Load(".env")
	os.Setenv("CI", "1")
	os.Setenv("RUN_SMOKE_TESTS", "1")
	os.Setenv("RUN_DEVSTACK_TESTS", "1")
	_ = os.Unsetenv("SKIP_INTEGRATION_TESTS")
	_ = logging.InitFromEnv("info")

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
