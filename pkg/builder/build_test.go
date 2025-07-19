package build

import (
	"errors"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	tests "github.com/mfahsold/llm_local/tests"
)

func TestWaitForRegistryTimeout(t *testing.T) {
	oldDial := dialTimeout
	dialTimeout = func(network, addr string, timeout time.Duration) (net.Conn, error) {
		return nil, errors.New("fail")
	}
	defer func() { dialTimeout = oldDial }()
	start := time.Now()
	if err := waitForRegistry("127.0.0.1", "1", 2*time.Second); err == nil {
		t.Fatal("expected error")
	}
	if time.Since(start) < 2*time.Second {
		t.Fatalf("waitForRegistry returned too soon: %v", time.Since(start))
	}
}

func TestBuildFailsWhenRegistryUnreachable(t *testing.T) {
	tests.RequireLlamaEnv(t)
	oldCmd := ExecCommand
	oldDial := dialTimeout
	defer func() { ExecCommand = oldCmd; dialTimeout = oldDial }()

	type call struct {
		name string
		args []string
	}
	var called []call
	ExecCommand = func(name string, args ...string) *exec.Cmd {
		called = append(called, call{name: name, args: append([]string(nil), args...)})
		return exec.Command("true")
	}
	dialTimeout = func(network, addr string, timeout time.Duration) (net.Conn, error) {
		return nil, errors.New("fail")
	}
	tmp, err := os.MkdirTemp("", "cache")
	if err != nil {
		t.Fatal(err)
	}
	os.Setenv("CACHE_DIR", tmp)
	os.Setenv("REGISTRY_HOST", "127.0.0.1")
	os.Setenv("REGISTRY_PORT", "1")
	defer os.RemoveAll(tmp)

	err = Build("test", "linux/amd64", true, false)
	if err == nil {
		t.Fatal("expected error")
	}
	want := call{name: "docker", args: []string{"compose", "-f", "docker-compose.registry.yml", "up", "-d"}}
	found := false
	for _, c := range called {
		if c.name == want.name && strings.Join(c.args, " ") == strings.Join(want.args, " ") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("compose not called with expected args: %v", called)
	}
}
