package tests

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFluxibriCheckCommand(t *testing.T) {
	repoRoot, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}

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

	stub("go", "#!/bin/sh\necho go version go1.24.1 linux/amd64\n")
	tools := []string{"git", "cmake", "make", "g++", "curl", "git-lfs", "pkg-config", "docker"}
	for _, tname := range tools {
		stub(tname, "#!/bin/sh\nexit 0\n")
	}
	stub("bash", "#!/bin/sh\nexit 0\n")
	// ffmpeg intentionally missing

	llamaDir := filepath.Join(repoRoot, "third_party", "llama.cpp")
	libDir := filepath.Join(llamaDir, "build", runtime.GOARCH)

	// if the repository already contains the submodule we should not remove
	// it during cleanup. In this case only create the placeholder library
	// when missing and clean up that file afterwards.
	existing := false
	if fi, err := os.Stat(llamaDir); err == nil && fi.IsDir() {
		existing = true
	}
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		t.Fatal(err)
	}
	libFile := filepath.Join(libDir, "libllama.a")
	if _, err := os.Stat(libFile); os.IsNotExist(err) {
		if err := os.WriteFile(libFile, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if existing {
			t.Cleanup(func() { os.Remove(libFile) })
		} else {
			t.Cleanup(func() { os.RemoveAll(llamaDir) })
		}
	} else if !existing {
		// file exists but directory did not before; ensure cleanup
		t.Cleanup(func() { os.RemoveAll(llamaDir) })
	}

	model := filepath.Join(tmp, "model.gguf")
	if err := os.WriteFile(model, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("go", "run", "./cmd/fluxibri", "check", "--strict")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(),
		"PATH="+binDir+":"+os.Getenv("PATH"),
		"SMALL_MODEL_PATH="+model,
		"BIG_MODEL_PATH=",
	)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatal("expected failure due to missing ffmpeg")
	}
	if !strings.Contains(string(out), "'ffmpeg' not found") {
		t.Fatalf("unexpected output: %s", out)
	}
}
