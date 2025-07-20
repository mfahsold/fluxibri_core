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

	if _, err := exec.LookPath("docker"); err == nil {
		if err := exec.Command("docker", "inspect", "redis-stack").Run(); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			var lastOut []byte
			err := wait.PollUntilContextCancel(ctx, time.Second, true, func(ctx context.Context) (bool, error) {
				out, err := exec.CommandContext(ctx, "docker", "exec", "redis-stack", "redis-cli", "ping").CombinedOutput()
				lastOut = out
				if err != nil {
					return false, nil
				}
				return strings.TrimSpace(string(out)) == "PONG", nil
			})
			if err != nil {
				fmt.Fprintf(os.Stderr, "redis-stack unreachable: %v\nlast output: %s\n", err, strings.TrimSpace(string(lastOut)))
				os.Exit(1)
			}
		}
	}

	os.Exit(m.Run())
}
