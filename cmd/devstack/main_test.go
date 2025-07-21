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

	"github.com/mfahsold/llm_local/pkg/config"
	"github.com/mfahsold/llm_local/tests"
	"k8s.io/apimachinery/pkg/util/wait"
)

func TestFlagForwarding(t *testing.T) {
	if os.Getenv("RUN_DEVSTACK_TESTS") == "" {
		t.Skip("devstack tests disabled")
	}
	tests.RequireLlamaLib(t)
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..")
	tmp := t.TempDir()
	fluxiDir := filepath.Join(tmp, "cmd", "fluxibri")
	if err := os.MkdirAll(fluxiDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(fluxiDir, "go.mod"), []byte("module fluxi\n\ngo 1.24"), 0o644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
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
	if err := os.WriteFile(filepath.Join(fluxiDir, "main.go"), []byte(stub), 0o644); err != nil {
		t.Fatalf("write stub: %v", err)
	}
	cmd := exec.Command(config.GoBinary(), "run", "-C", root, "./cmd/devstack", "--dry-run", "--build-images", "--rebuild-binding", "--auto-download")
	cmd.Env = append(os.Environ(),
		"OUT_FILE="+outFile,
		"FLUXIBRI_DIR="+fluxiDir,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("devstack: %v\n%s", err, out)
	}
	data, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	args := string(data)
	if !strings.Contains(args, "--dry-run") || !strings.Contains(args, "--build-images") || !strings.Contains(args, "--rebuild-binding") || !strings.Contains(args, "--auto-download") {
		t.Fatalf("flags not forwarded: %q", args)
	}
}

func TestMissingScript(t *testing.T) {
	tests.RequireLlamaLib(t)
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..")
	cmd := exec.Command(config.GoBinary(), "run", "-C", root, "./cmd/devstack")
	cmd.Dir = t.TempDir()
	if err := cmd.Run(); err == nil {
		t.Fatal("expected error")
	}
}

func TestAutoLoadEnv(t *testing.T) {
	tests.RequireLlamaLib(t)
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..")
	tmp := t.TempDir()
	fluxiDir := filepath.Join(tmp, "cmd", "fluxibri")
	loadenvDir := filepath.Join(tmp, "cmd", "loadenv")
	if err := os.MkdirAll(fluxiDir, 0o755); err != nil {
		t.Fatalf("mkdir fluxi: %v", err)
	}
	if err := os.MkdirAll(loadenvDir, 0o755); err != nil {
		t.Fatalf("mkdir loadenv: %v", err)
	}
	if err := os.WriteFile(filepath.Join(fluxiDir, "go.mod"), []byte("module fluxi\n\ngo 1.24"), 0o644); err != nil {
		t.Fatalf("write go.mod fluxi: %v", err)
	}
	if err := os.WriteFile(filepath.Join(loadenvDir, "go.mod"), []byte("module loadenv\n\ngo 1.24"), 0o644); err != nil {
		t.Fatalf("write go.mod loadenv: %v", err)
	}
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
	if err := os.WriteFile(filepath.Join(fluxiDir, "main.go"), []byte(fluxiStub), 0o644); err != nil {
		t.Fatalf("write fluxi stub: %v", err)
	}
	loadStub := `package main
import (
        "os"
)
func main() {
        os.MkdirAll("local_env", 0o755)
        os.WriteFile("local_env/llama_env.sh", []byte("export CGO_CFLAGS=\"-I/test\"\nexport CGO_LDFLAGS=\"-L/test\""), 0o644)
}`
	if err := os.WriteFile(filepath.Join(loadenvDir, "main.go"), []byte(loadStub), 0o644); err != nil {
		t.Fatalf("write loadenv stub: %v", err)
	}
	cmd := exec.Command(config.GoBinary(), "run", "-C", root, "./cmd/devstack")
	cmd.Env = append(os.Environ(),
		"OUT_FILE="+outFile,
		"CGO_CFLAGS=",
		"CGO_LDFLAGS=",
		"FLUXIBRI_DIR="+fluxiDir,
		"FLUXIBRI_LOADENV_DIR="+loadenvDir,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("devstack: %v\n%s", err, out)
	}
	data, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatalf("read env: %v", err)
	}
	if string(data) != "-I/test\n-L/test" {
		t.Fatalf("env not forwarded: %q", string(data))
	}
}

func TestMissingEnvFile(t *testing.T) {
	tests.RequireLlamaLib(t)
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..")
	tmp := t.TempDir()
	fluxiDir := filepath.Join(tmp, "cmd", "fluxibri")
	loadenvDir := filepath.Join(tmp, "cmd", "loadenv")
	if err := os.MkdirAll(fluxiDir, 0o755); err != nil {
		t.Fatalf("mkdir fluxi: %v", err)
	}
	if err := os.MkdirAll(loadenvDir, 0o755); err != nil {
		t.Fatalf("mkdir loadenv: %v", err)
	}
	if err := os.WriteFile(filepath.Join(fluxiDir, "go.mod"), []byte("module fluxi\n\ngo 1.24"), 0o644); err != nil {
		t.Fatalf("write go.mod fluxi: %v", err)
	}
	if err := os.WriteFile(filepath.Join(loadenvDir, "go.mod"), []byte("module loadenv\n\ngo 1.24"), 0o644); err != nil {
		t.Fatalf("write go.mod loadenv: %v", err)
	}
	fluxiStub := `package main
func main() {}
`
	if err := os.WriteFile(filepath.Join(fluxiDir, "main.go"), []byte(fluxiStub), 0o644); err != nil {
		t.Fatalf("write fluxi stub: %v", err)
	}
	loadStub := `package main
func main() {}
`
	if err := os.WriteFile(filepath.Join(loadenvDir, "main.go"), []byte(loadStub), 0o644); err != nil {
		t.Fatalf("write loadenv stub: %v", err)
	}
	cmd := exec.Command(config.GoBinary(), "run", "-C", root, "./cmd/devstack")
	cmd.Env = append(os.Environ(),
		"CGO_CFLAGS=",
		"CGO_LDFLAGS=",
		"FLUXIBRI_DIR="+fluxiDir,
		"FLUXIBRI_LOADENV_DIR="+loadenvDir,
	)
	cmd.Dir = tmp
	if err := cmd.Run(); err == nil {
		t.Fatal("expected error")
	}
}

func TestRunSmokeTests(t *testing.T) {
	if os.Getenv("RUN_DEVSTACK_TESTS") == "" {
		t.Skip("devstack tests disabled")
	}
	tests.RequireLlamaLib(t)

	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..")
	tmp := t.TempDir()

	fluxiDir := filepath.Join(tmp, "cmd", "fluxibri")
	if err := os.MkdirAll(fluxiDir, 0o755); err != nil {
		t.Fatalf("mkdir fluxi: %v", err)
	}
	if err := os.WriteFile(filepath.Join(fluxiDir, "go.mod"), []byte("module fluxi\n\ngo 1.24"), 0o644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
	if err := os.WriteFile(filepath.Join(fluxiDir, "main.go"), []byte("package main\nfunc main() {}"), 0o644); err != nil {
		t.Fatalf("write stub: %v", err)
	}

	binDir := filepath.Join(tmp, "bin")
	if err := os.Mkdir(binDir, 0o755); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	logFile := filepath.Join(tmp, "bash.log")
	bashStub := fmt.Sprintf("#!/bin/sh\necho \"$@\" >> %s\n", logFile)
	if err := os.WriteFile(filepath.Join(binDir, "bash"), []byte(bashStub), 0o755); err != nil {
		t.Fatalf("write bash stub: %v", err)
	}
	realGo, err := exec.LookPath(config.GoBinary())
	if err != nil {
		t.Fatalf("find go: %v", err)
	}
	goStub := fmt.Sprintf("#!/bin/sh\nexec %s \"$@\"\n", realGo)
	if err := os.WriteFile(filepath.Join(binDir, "go"), []byte(goStub), 0o755); err != nil {
		t.Fatalf("write go stub: %v", err)
	}

	cmd := exec.Command(config.GoBinary(), "run", "-C", root, "./cmd/devstack")
	cmd.Env = append(os.Environ(),
		"RUN_SMOKE_TESTS=1",
		"FLUXIBRI_DIR="+fluxiDir,
		"CGO_CFLAGS=1",
		"CGO_LDFLAGS=1",
		"PATH="+binDir+":"+os.Getenv("PATH"),
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("devstack: %v\n%s", err, out)
	}
	data, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if !strings.Contains(string(data), "run_smoke_tests.sh") {
		t.Fatalf("smoke script not executed: %s", data)
	}
}

func TestRedisContainerHealthy(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("docker not found")
	}

	t.Setenv("REDIS_CONTAINER_NAME", "redis-stack")
	name := config.RedisContainerName()
	if err := exec.Command("docker", "inspect", name).Run(); err != nil {
		t.Skipf("%s not running", name)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var lastOut []byte
	err := wait.PollUntilContextCancel(ctx, time.Second, true, func(ctx context.Context) (bool, error) {
		out, err := exec.CommandContext(ctx, "docker", "exec", name, "redis-cli", "ping").CombinedOutput()
		lastOut = out
		if err != nil {
			return false, nil
		}
		return strings.TrimSpace(string(out)) == "PONG", nil
	})
	if err != nil {
		t.Fatalf("%s unreachable: %v\nlast output: %s", name, err, strings.TrimSpace(string(lastOut)))
	}
}

func TestWaitForContainerHealthyFallback(t *testing.T) {
	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	if err := os.Mkdir(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	stub := func(name, content string) {
		if err := os.WriteFile(filepath.Join(binDir, name), []byte(content), 0o755); err != nil {
			t.Fatalf("stub %s: %v", name, err)
		}
	}
	stub("docker", "#!/bin/sh\nexit 1\n")
	stub("redis-server", "#!/bin/sh\nexit 0\n")
	stub("pidof", "#!/bin/sh\nexit 0\n")
	oldPath := os.Getenv("PATH")
	if err := os.Setenv("PATH", binDir+":"+oldPath); err != nil {
		t.Fatalf("set PATH: %v", err)
	}
	defer func() { _ = os.Setenv("PATH", oldPath) }()

	if err := waitForContainerHealthy(2 * time.Second); err != nil {
		t.Fatalf("fallback failed: %v", err)
	}
}
