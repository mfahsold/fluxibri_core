package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestFlagForwarding(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatalf("pwd: %v", err)
	}
	tmp := t.TempDir()
	scriptDir := filepath.Join(tmp, "scripts")
	if err := os.Mkdir(scriptDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	outFile := filepath.Join(tmp, "args")
	script := filepath.Join(scriptDir, "dev_stack.sh")
	content := "#!/usr/bin/env bash\n" + "echo \"$@\" > " + filepath.ToSlash(outFile) + "\n"
	if err := os.WriteFile(script, []byte(content), 0o755); err != nil {
		t.Fatalf("write script: %v", err)
	}
	cmd := exec.Command("go", "run", filepath.Join(root, "cmd", "devstack"), "--dry-run", "--build-images", "--rebuild-binding")
	cmd.Dir = tmp
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("devstack: %v\n%s", err, out)
	}
	data, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	args := string(data)
	if !strings.Contains(args, "--dry-run") || !strings.Contains(args, "--build-images") || !strings.Contains(args, "--rebuild-binding") {
		t.Fatalf("flags not forwarded: %q", args)
	}
}

func TestMissingScript(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatalf("pwd: %v", err)
	}
	tmp := t.TempDir()
	cmd := exec.Command("go", "run", filepath.Join(root, "cmd", "devstack"))
	cmd.Dir = tmp
	if err := cmd.Run(); err == nil {
		t.Fatal("expected error")
	}
}
