package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/mfahsold/llm_local/tests"
	"github.com/stretchr/testify/require"
)

func TestFlagForwarding(t *testing.T) {
	tests.RequireLlamaLib(t)
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..")
	tmp := t.TempDir()
	fluxiDir := filepath.Join(tmp, "cmd", "fluxibri")
	if err := os.MkdirAll(fluxiDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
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
        cmd := exec.Command("go", "run", "-C", root, "./cmd/devstack", "--dry-run", "--build-images", "--rebuild-binding", "--auto-download")
        cmd.Env = append(os.Environ(),
                "OUT_FILE="+outFile,
                "FLUXIBRI_DIR="+filepath.Join(tmp, "cmd"),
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
	cmd := exec.Command("go", "run", "-C", root, "./cmd/devstack")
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
        cmd := exec.Command("go", "run", "-C", root, "./cmd/devstack")
        cmd.Env = append(os.Environ(),
                "OUT_FILE="+outFile,
                "CGO_CFLAGS=",
                "CGO_LDFLAGS=",
                "FLUXIBRI_DIR="+filepath.Join(tmp, "cmd"),
                "FLUXIBRI_LOADENV_DIR="+filepath.Join(tmp, "cmd", "loadenv"),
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

func TestRedisContainerHealthy(t *testing.T) {
        if _, err := exec.LookPath("docker"); err != nil {
                t.Skip("docker not found")
        }
        if out, err := exec.Command("docker", "inspect", "redis-stack").CombinedOutput(); err != nil {
                t.Skipf("redis-stack container missing: %v", err)
        } else {
                require.Eventually(t, func() bool {
                        out, _ := exec.Command("docker", "inspect", "--format", "{{.State.Health.Status}}", "redis-stack").Output()
                        return strings.TrimSpace(string(out)) == "healthy"
                }, 2*time.Minute, time.Second)
        }
}
