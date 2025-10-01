// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/config"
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
			content := "#!/bin/sh\necho go version go1.25.1 linux/amd64\n"
			if err := stubExe(filepath.Join(tmp, tname), content); err != nil {
				t.Fatalf("stub %s: %v", tname, err)
			}
			continue
		}
		content := "#!/bin/sh\n"
		if tname == "nm" {
			content += "echo 'T ggml_backend_cpu_repack_buffer_type'\n"
			content += "echo 'T quantize_row_q4_0'\n"
			content += "echo 'T ggml_backend_cpu_reg'\n"
		} else {
			content += "exit 0\n"
		}
		if err := stubExe(filepath.Join(tmp, tname), content); err != nil {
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
	for _, name := range []string{"libllama.a", "libggml-cpu.a", "libggml.a", "libggml-base.a"} {
		os.WriteFile(filepath.Join(libDir, name), []byte("x"), 0o644)
	}
	t.Cleanup(func() { os.RemoveAll(filepath.Join("third_party", "llama.cpp", "build")) })

	err := runCheck(true, false)
	if err == nil {
		t.Fatalf("expected error due to missing ffmpeg")
	}
	if !strings.Contains(err.Error(), "'ffmpeg' not found") {
		t.Fatalf("unexpected error: %v", err)
	}
}
func TestRunCheckEnvFile(t *testing.T) {
	// Skip if required tools or models are not available (development environment)
	if os.Getenv("SMALL_MODEL_PATH") == "" {
		t.Skip("SMALL_MODEL_PATH not set; skipping full environment check test")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not found; skipping full environment check test")
	}

	tmp := t.TempDir()
	// stub all tools
	tools := []string{"go", "git", "cmake", "make", "g++", "curl", "git-lfs", "pkg-config", "docker", "ffmpeg", "nm"}
	for _, tname := range tools {
		content := "#!/bin/sh\n"
		if tname == "go" {
			content += "echo go version go1.25.1 linux/amd64\n"
		}
		if tname == "nm" {
			content += "echo 'T ggml_backend_cpu_repack_buffer_type'\n"
			content += "echo 'T quantize_row_q4_0'\n"
			content += "echo 'T ggml_backend_cpu_reg'\n"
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
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	src := filepath.Join(tmp, "llama.c")
	if err := os.WriteFile(src, []byte("void ggml_backend_cpu_repack_buffer_type(){}"), 0o644); err != nil {
		t.Fatalf("write src: %v", err)
	}
	obj := filepath.Join(libDir, "llama.o")
	if out, err := exec.Command("gcc", "-c", src, "-o", obj).CombinedOutput(); err != nil {
		t.Fatalf("gcc: %v %s", err, out)
	}
	lib := filepath.Join(libDir, "libllama.a")
	if out, err := exec.Command("ar", "rcs", lib, obj).CombinedOutput(); err != nil {
		t.Fatalf("ar: %v %s", err, out)
	}

	cpuSrc := filepath.Join(tmp, "cpu.c")
	cpuBody := "void quantize_row_q4_0(){}\nvoid ggml_backend_cpu_reg(){}"
	if err := os.WriteFile(cpuSrc, []byte(cpuBody), 0o644); err != nil {
		t.Fatalf("write cpu src: %v", err)
	}
	cpuObj := filepath.Join(libDir, "cpu.o")
	if out, err := exec.Command("gcc", "-c", cpuSrc, "-o", cpuObj).CombinedOutput(); err != nil {
		t.Fatalf("gcc cpu: %v %s", err, out)
	}
	cpuLib := filepath.Join(libDir, "libggml-cpu.a")
	if out, err := exec.Command("ar", "rcs", cpuLib, cpuObj).CombinedOutput(); err != nil {
		t.Fatalf("ar cpu: %v %s", err, out)
	}
	for _, name := range []string{"libggml.a", "libggml-base.a"} {
		lib := filepath.Join(libDir, name)
		if out, err := exec.Command("ar", "rcs", lib, obj).CombinedOutput(); err != nil {
			t.Fatalf("ar %s: %v %s", name, err, out)
		}
	}

	pcDir := filepath.Join(libDir, "install", "lib", "pkgconfig")
	if err := os.MkdirAll(pcDir, 0o755); err != nil {
		t.Fatalf("mkdir pc: %v", err)
	}
	pc := filepath.Join(pcDir, "llama.pc")
	pcContent := fmt.Sprintf("prefix=%s\nlibdir=%s\nincludedir=%s\n\nName: llama\nDescription: Llama.cpp static library\nVersion: 0\nCflags: -I${includedir}\nLibs: -L%s -l:libllama.a -l:libggml-cpu.a -l:libggml.a -l:libggml-base.a -lcurl -lm -lpthread -lstdc++\n", libDir, libDir, filepath.Join(libDir, "include"), libDir)
	if err := os.WriteFile(pc, []byte(pcContent), 0o644); err != nil {
		t.Fatalf("write pc: %v", err)
	}

	oldClient := http.DefaultClient
	http.DefaultClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       http.NoBody,
			Request:    r,
		}, nil
	})}
	defer func() { http.DefaultClient = oldClient }()

	_, ldflags, err := config.LlamaFlags()
	if err != nil {
		t.Fatalf("llama flags: %v", err)
	}
	t.Setenv("CGO_LDFLAGS", ldflags)

	t.Cleanup(func() { os.RemoveAll(filepath.Join("third_party", "llama.cpp", "build")) })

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
			content += "echo go version go1.25.1 linux/amd64\n"
		}
		if tname == "nm" {
			content += "echo 'T ggml_backend_cpu_repack_buffer_type'\n"
			content += "echo 'T quantize_row_q4_0'\n"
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
	os.WriteFile(filepath.Join(libDir, "libllama.a"), []byte("x"), 0o644)
	t.Cleanup(func() { os.RemoveAll(filepath.Join("third_party", "llama.cpp", "build")) })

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
			content += "echo go version go1.25.1 linux/amd64\n"
		}
		if tname == "nm" {
			content += "echo 'T ggml_backend_cpu_repack_buffer_type'\n"
			content += "echo 'T quantize_row_q4_0'\n"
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
	os.WriteFile(filepath.Join(libDir, "libllama.a"), []byte("x"), 0o644)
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
