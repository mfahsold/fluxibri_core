package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func stubExe(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o755)
}

func TestRunCheckMissingTool(t *testing.T) {
	tmp := t.TempDir()
	// create stubs for all tools except ffmpeg
	tools := []string{"go", "git", "cmake", "make", "g++", "curl", "git-lfs", "pkg-config", "docker"}
	for _, tname := range tools {
		if tname == "go" {
			content := "#!/bin/sh\necho go version go1.24.1 linux/amd64\n"
			if err := stubExe(filepath.Join(tmp, tname), content); err != nil {
				t.Fatalf("stub %s: %v", tname, err)
			}
			continue
		}
		if err := stubExe(filepath.Join(tmp, tname), "#!/bin/sh\nexit 0\n"); err != nil {
			t.Fatalf("stub %s: %v", tname, err)
		}
	}
	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", tmp+":"+oldPath)
	defer os.Setenv("PATH", oldPath)

	// model path
	model := filepath.Join(tmp, "model.gguf")
	os.WriteFile(model, []byte("x"), 0o644)
	os.Setenv("SMALL_MODEL_PATH", model)
	os.Setenv("BIG_MODEL_PATH", "")
	defer func() {
		os.Unsetenv("SMALL_MODEL_PATH")
		os.Unsetenv("BIG_MODEL_PATH")
	}()

	// create llama library
	libDir := filepath.Join("third_party", "llama.cpp", "build", runtime.GOARCH)
	os.MkdirAll(libDir, 0o755)
	os.WriteFile(filepath.Join(libDir, "libllama.a"), []byte("x"), 0o644)
	t.Cleanup(func() { os.RemoveAll(filepath.Join("third_party", "llama.cpp", "build")) })

	os.Setenv("AI_OFFLINE_MODE", "1")
	defer os.Unsetenv("AI_OFFLINE_MODE")

	err := runCheck(true, false)
	if err == nil {
		t.Fatalf("expected error due to missing ffmpeg")
	}
}
