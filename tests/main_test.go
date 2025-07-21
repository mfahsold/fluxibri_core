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
	"k8s.io/apimachinery/pkg/util/wait"
)

func TestMain(m *testing.M) {
	_ = godotenv.Load(".env")
	os.Setenv("CI", "1")

	container := os.Getenv("REDIS_CONTAINER_NAME")
	if container == "" {
		container = "redis-stack"
	}

	reachable := false
	if _, err := exec.LookPath("docker"); err == nil {
		if err := exec.Command("docker", "inspect", container).Run(); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			var lastOut []byte
			err := wait.PollUntilContextCancel(ctx, time.Second, true, func(ctx context.Context) (bool, error) {
				out, err := exec.CommandContext(ctx, "docker", "exec", container, "redis-cli", "ping").CombinedOutput()
				lastOut = out
				if err != nil {
					return false, nil
				}
				return strings.TrimSpace(string(out)) == "PONG", nil
			})
			if err != nil {
				fmt.Fprintf(os.Stderr, "%s unreachable: %v\nlast output: %s\n", container, err, strings.TrimSpace(string(lastOut)))
				os.Exit(1)
			}
			reachable = true
		}
	}

	if !reachable {
		if _, err := exec.LookPath("pgrep"); err == nil {
			if err := exec.Command("pgrep", "redis-server").Run(); err == nil {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				out, err := exec.CommandContext(ctx, "redis-cli", "ping").CombinedOutput()
				if err == nil && strings.TrimSpace(string(out)) == "PONG" {
					reachable = true
				}
			}
		}
	}

	if !reachable {
		fmt.Fprintln(os.Stderr, "redis not reachable; skipping tests")
		os.Exit(0)
	}

	os.Exit(m.Run())
}
