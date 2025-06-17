package workerutil

import (
	"os"
	"testing"
	"time"
)

func TestEnvDuration(t *testing.T) {
	const key = "TEST_INTERVAL_SEC"
	os.Setenv(key, "2")
	defer os.Unsetenv(key)
	if d := EnvDuration(key, 5*time.Second); d != 2*time.Second {
		t.Fatalf("expected 2s, got %v", d)
	}
	os.Setenv(key, "bad")
	if d := EnvDuration(key, 5*time.Second); d != 5*time.Second {
		t.Fatalf("expected fallback, got %v", d)
	}
}
