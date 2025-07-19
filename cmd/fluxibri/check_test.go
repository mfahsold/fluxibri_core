package main

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func stubExe(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o755)
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestRunCheckMissingTool(t *testing.T) {
	tmp := t.TempDir()
	// create stubs for all tools except ffmpeg
       tools := []string{"go", "git", "cmake", "make", "g++", "curl", "git-lfs", "pkg-config", "docker", "nm"}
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
	os.Setenv("PATH", tmp)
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
        libs := []string{"libllama.a", "libggml-cpu.a", "libggml.a", "libggml-base.a"}
        for _, l := range libs {
                os.WriteFile(filepath.Join(libDir, l), []byte("x"), 0o644)
        }
	t.Cleanup(func() { os.RemoveAll(filepath.Join("third_party", "llama.cpp", "build")) })

	os.Setenv("AI_OFFLINE_MODE", "1")
	defer os.Unsetenv("AI_OFFLINE_MODE")

	err := runCheck(true, false)
	if err == nil {
		t.Fatalf("expected error due to missing ffmpeg")
	}
}
func TestRunCheckEnvFile(t *testing.T) {
	tmp := t.TempDir()
	// stub all tools
       tools := []string{"go", "git", "cmake", "make", "g++", "curl", "git-lfs", "pkg-config", "docker", "ffmpeg", "nm"}
	for _, tname := range tools {
		content := "#!/bin/sh\n"
		if tname == "go" {
			content += "echo go version go1.24.1 linux/amd64\n"
		}
		if err := stubExe(filepath.Join(tmp, tname), content); err != nil {
			t.Fatalf("stub %s: %v", tname, err)
		}
	}
	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", tmp+":"+oldPath)
	defer os.Setenv("PATH", oldPath)

	// create env file with model path
	model := filepath.Join(tmp, "model.gguf")
	os.WriteFile(model, []byte("x"), 0o644)
	os.WriteFile(filepath.Join(tmp, ".env"), []byte("SMALL_MODEL_PATH="+model+"\n"), 0o644)
	cwd, _ := os.Getwd()
	os.Chdir(tmp)
	defer os.Chdir(cwd)

	libDir := filepath.Join("third_party", "llama.cpp", "build", runtime.GOARCH)
	os.MkdirAll(libDir, 0o755)
        libs := []string{"libllama.a", "libggml-cpu.a", "libggml.a", "libggml-base.a"}
        for _, l := range libs {
                os.WriteFile(filepath.Join(libDir, l), []byte("x"), 0o644)
        }
	t.Cleanup(func() { os.RemoveAll(filepath.Join("third_party", "llama.cpp", "build")) })

	os.Setenv("AI_OFFLINE_MODE", "1")
	defer os.Unsetenv("AI_OFFLINE_MODE")

	if err := runCheck(true, false); err != nil {
		t.Fatalf("runCheck: %v", err)
	}
}

func TestRunCheckBigModelMissing(t *testing.T) {
	tmp := t.TempDir()
       tools := []string{"go", "git", "cmake", "make", "g++", "curl", "git-lfs", "pkg-config", "docker", "ffmpeg", "nm"}
	for _, tname := range tools {
		content := "#!/bin/sh\n"
		if tname == "go" {
			content += "echo go version go1.24.1 linux/amd64\n"
		}
		if err := stubExe(filepath.Join(tmp, tname), content); err != nil {
			t.Fatalf("stub %s: %v", tname, err)
		}
	}
	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", tmp+":"+oldPath)
	defer os.Setenv("PATH", oldPath)

	model := filepath.Join(tmp, "model.gguf")
	os.WriteFile(model, []byte("x"), 0o644)
	os.Setenv("SMALL_MODEL_PATH", model)
	os.Setenv("BIG_MODEL_PATH", filepath.Join(tmp, "big.gguf"))
	defer func() {
		os.Unsetenv("SMALL_MODEL_PATH")
		os.Unsetenv("BIG_MODEL_PATH")
	}()

	libDir := filepath.Join("third_party", "llama.cpp", "build", runtime.GOARCH)
	os.MkdirAll(libDir, 0o755)
        libs := []string{"libllama.a", "libggml-cpu.a", "libggml.a", "libggml-base.a"}
        for _, l := range libs {
                os.WriteFile(filepath.Join(libDir, l), []byte("x"), 0o644)
        }
	t.Cleanup(func() { os.RemoveAll(filepath.Join("third_party", "llama.cpp", "build")) })

	os.Setenv("AI_OFFLINE_MODE", "1")
	defer os.Unsetenv("AI_OFFLINE_MODE")

	if err := runCheck(true, false); err == nil {
		t.Fatalf("expected error due to missing BIG_MODEL_PATH file")
	}
}

func TestRunCheckNetworkError(t *testing.T) {
	tmp := t.TempDir()
       tools := []string{"go", "git", "cmake", "make", "g++", "curl", "git-lfs", "pkg-config", "docker", "ffmpeg", "nm"}
	for _, tname := range tools {
		content := "#!/bin/sh\n"
		if tname == "go" {
			content += "echo go version go1.24.1 linux/amd64\n"
		}
		if err := stubExe(filepath.Join(tmp, tname), content); err != nil {
			t.Fatalf("stub %s: %v", tname, err)
		}
	}
	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", tmp+":"+oldPath)
	defer os.Setenv("PATH", oldPath)

	model := filepath.Join(tmp, "model.gguf")
	os.WriteFile(model, []byte("x"), 0o644)
	os.Setenv("SMALL_MODEL_PATH", model)
	os.Setenv("BIG_MODEL_PATH", "")
	defer func() {
		os.Unsetenv("SMALL_MODEL_PATH")
		os.Unsetenv("BIG_MODEL_PATH")
	}()

	libDir := filepath.Join("third_party", "llama.cpp", "build", runtime.GOARCH)
	os.MkdirAll(libDir, 0o755)
        libs := []string{"libllama.a", "libggml-cpu.a", "libggml.a", "libggml-base.a"}
        for _, l := range libs {
                os.WriteFile(filepath.Join(libDir, l), []byte("x"), 0o644)
        }
	t.Cleanup(func() { os.RemoveAll(filepath.Join("third_party", "llama.cpp", "build")) })

	oldClient := http.DefaultClient
	http.DefaultClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return nil, errors.New("boom")
	})}
	defer func() { http.DefaultClient = oldClient }()

	r, w, errPipe := os.Pipe()
	if errPipe != nil {
		t.Fatalf("pipe: %v", errPipe)
	}
	oldErr := os.Stderr
	os.Stderr = w
	defer func() { os.Stderr = oldErr }()

	err := runCheck(true, false)
	w.Close()
	outBytes, _ := io.ReadAll(r)
	out := string(outBytes)

	if err == nil {
		t.Fatalf("expected error due to network issue")
	}
	if !strings.Contains(out, "boom") {
		t.Fatalf("expected underlying error message, got %q", out)
	}
}
