package tests

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/mfahsold/llm_local/pkg/config"
)

func TestCheckPrerequisitesMissingRedisearch(t *testing.T) {
	tmp := t.TempDir()
	cwd, _ := os.Getwd()
	os.Chdir(tmp)
	defer os.Chdir(cwd)
	os.Setenv("REDIS_MODULES_DIR", tmp)
	t.Cleanup(func() { os.Unsetenv("REDIS_MODULES_DIR") })

	arch := runtime.GOARCH
	libDir := filepath.Join("third_party", "llama.cpp", "build", arch)
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	src := filepath.Join(tmp, "dummy.c")
	code := "void ggml_backend_cpu_repack_buffer_type(){} void quantize_row_q4_0(){}"
	if err := os.WriteFile(src, []byte(code), 0o644); err != nil {
		t.Fatalf("write src: %v", err)
	}
	obj := filepath.Join(libDir, "dummy.o")
	if out, err := exec.Command("gcc", "-c", src, "-o", obj).CombinedOutput(); err != nil {
		t.Fatalf("gcc: %v %s", err, out)
	}
	for _, lib := range []string{"libllama.a", "libggml-cpu.a", "libggml.a", "libggml-base.a"} {
		if out, err := exec.Command("ar", "rcs", filepath.Join(libDir, lib), obj).CombinedOutput(); err != nil {
			t.Fatalf("ar: %v %s", err, out)
		}
	}
	_, ldflags, err := config.LlamaFlags()
	if err != nil {
		t.Fatalf("flags: %v", err)
	}
	os.Setenv("CGO_LDFLAGS", ldflags)

	if err := config.CheckPrerequisites(context.Background()); err == nil {
		t.Fatal("expected missing redisearch.so error")
	}
}

func TestCheckPrerequisites(t *testing.T) {
	tmp := t.TempDir()
	cwd, _ := os.Getwd()
	os.Chdir(tmp)
	defer os.Chdir(cwd)
	os.Setenv("REDIS_MODULES_DIR", tmp)
	t.Cleanup(func() { os.Unsetenv("REDIS_MODULES_DIR") })

	arch := runtime.GOARCH
	libDir := filepath.Join("third_party", "llama.cpp", "build", arch)
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	src := filepath.Join(tmp, "dummy.c")
	code := "void ggml_backend_cpu_repack_buffer_type(){} void quantize_row_q4_0(){}"
	if err := os.WriteFile(src, []byte(code), 0o644); err != nil {
		t.Fatalf("write src: %v", err)
	}
	obj := filepath.Join(libDir, "dummy.o")
	if out, err := exec.Command("gcc", "-c", src, "-o", obj).CombinedOutput(); err != nil {
		t.Fatalf("gcc: %v %s", err, out)
	}
	for _, lib := range []string{"libllama.a", "libggml-cpu.a", "libggml.a", "libggml-base.a"} {
		if out, err := exec.Command("ar", "rcs", filepath.Join(libDir, lib), obj).CombinedOutput(); err != nil {
			t.Fatalf("ar: %v %s", err, out)
		}
	}
	_, ldflags, err := config.LlamaFlags()
	if err != nil {
		t.Fatalf("flags: %v", err)
	}
	os.Setenv("CGO_LDFLAGS", ldflags)

	// create redisearch.so
	mod := filepath.Join(tmp, "redisearch.so")
	if err := os.WriteFile(mod, []byte("x"), 0o644); err != nil {
		t.Fatalf("write so: %v", err)
	}

	if err := config.CheckPrerequisites(context.Background()); err != nil {
		t.Fatalf("CheckPrerequisites: %v", err)
	}
}

func TestCheckPrerequisitesModuleEnv(t *testing.T) {
	tmp := t.TempDir()
	cwd, _ := os.Getwd()
	os.Chdir(tmp)
	defer os.Chdir(cwd)

	arch := runtime.GOARCH
	libDir := filepath.Join("third_party", "llama.cpp", "build", arch)
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	src := filepath.Join(tmp, "dummy.c")
	code := "void ggml_backend_cpu_repack_buffer_type(){} void quantize_row_q4_0(){}"
	if err := os.WriteFile(src, []byte(code), 0o644); err != nil {
		t.Fatalf("write src: %v", err)
	}
	obj := filepath.Join(libDir, "dummy.o")
	if out, err := exec.Command("gcc", "-c", src, "-o", obj).CombinedOutput(); err != nil {
		t.Fatalf("gcc: %v %s", err, out)
	}
	for _, lib := range []string{"libllama.a", "libggml-cpu.a", "libggml.a", "libggml-base.a"} {
		if out, err := exec.Command("ar", "rcs", filepath.Join(libDir, lib), obj).CombinedOutput(); err != nil {
			t.Fatalf("ar: %v %s", err, out)
		}
	}
	_, ldflags, err := config.LlamaFlags()
	if err != nil {
		t.Fatalf("flags: %v", err)
	}
	os.Setenv("CGO_LDFLAGS", ldflags)

	mod := filepath.Join(tmp, "redisearch.so")
	if err := os.WriteFile(mod, []byte("x"), 0o644); err != nil {
		t.Fatalf("write so: %v", err)
	}
	os.Setenv("REDISEARCH_MODULE", mod)
	t.Cleanup(func() { os.Unsetenv("REDISEARCH_MODULE") })

	if err := config.CheckPrerequisites(context.Background()); err != nil {
		t.Fatalf("CheckPrerequisites: %v", err)
	}
}
