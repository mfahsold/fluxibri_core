package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestFlagForwarding(t *testing.T) {
	pkgDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("pwd: %v", err)
	}
	repoRoot := filepath.Dir(filepath.Dir(pkgDir))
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
	if err := os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module stub\n"), 0o644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
	bin := filepath.Join(tmp, "devstack")
	build := exec.Command("go", "build", "-C", repoRoot, "-o", bin, "./cmd/devstack")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build devstack: %v\n%s", err, out)
	}
	cmd := exec.Command(bin, "--dry-run", "--build-images", "--rebuild-binding", "--auto-download")
	cmd.Dir = tmp
	cmd.Env = append(os.Environ(), "OUT_FILE="+outFile)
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
	pkgDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("pwd: %v", err)
	}
	repoRoot := filepath.Dir(filepath.Dir(pkgDir))
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "devstack")
	build := exec.Command("go", "build", "-C", repoRoot, "-o", bin, "./cmd/devstack")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build devstack: %v\n%s", err, out)
	}
	cmd := exec.Command(bin)
	cmd.Dir = tmp
	if err := cmd.Run(); err == nil {
		t.Fatal("expected error")
	}
}
