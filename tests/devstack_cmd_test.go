package tests

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestFluxibriDevstackDryRun(t *testing.T) {
	repoRoot, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}

	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	if err := os.Mkdir(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	logFile := filepath.Join(tmp, "bash.log")

	stub := func(name, content string) {
		if err := os.WriteFile(filepath.Join(binDir, name), []byte(content), 0o755); err != nil {
			t.Fatalf("stub %s: %v", name, err)
		}
	}

	stub("bash", "#!/bin/sh\necho \"$@\" >> \""+logFile+"\"\nexit 0\n")
	stub("go", "#!/bin/sh\necho go version go1.24.1 linux/amd64\n")
	tools := []string{"git", "cmake", "make", "g++", "curl", "git-lfs", "pkg-config", "docker", "ffmpeg"}
	for _, tname := range tools {
		stub(tname, "#!/bin/sh\nexit 0\n")
	}

	model := filepath.Join(tmp, "model.gguf")
	if err := os.WriteFile(model, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("go", "run", "./cmd/fluxibri", "devstack", "--dry-run")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(),
		"PATH="+binDir+":"+os.Getenv("PATH"),
		"SMALL_MODEL_PATH="+model,
		"BIG_MODEL_PATH=",
		"AI_OFFLINE_MODE=1",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("devstack: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "dry run complete") {
		t.Fatalf("unexpected output: %s", out)
	}
	data, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if !strings.Contains(string(data), "scripts/setup_llama_cpp.sh") {
		t.Fatalf("setup_llama_cpp.sh not invoked, log: %s", data)
	}
}
