package tests

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfahsold/llm_local/pkg/config"
	"github.com/mfahsold/llm_local/testhelpers"
)

func TestFluxibriDevstackDryRun(t *testing.T) {
	if os.Getenv("RUN_DEVSTACK_TESTS") == "" {
		t.Skip("devstack tests disabled")
	}
	RequireLlamaLib(t)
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
	realGo, err := exec.LookPath(config.GoBinary())
	if err != nil {
		t.Fatalf("find go: %v", err)
	}
	stub("go", "#!/bin/sh\nif [ \"$1\" = \"version\" ]; then echo go version go1.24.1 linux/amd64; exit 0; fi\nexec "+realGo+" \"$@\"\n")
	tools := []string{"git", "cmake", "make", "g++", "curl", "git-lfs", "pkg-config", "docker", "ffmpeg"}
	for _, tname := range tools {
		stub(tname, "#!/bin/sh\nexit 0\n")
	}

	model := filepath.Join(tmp, "model.gguf")
	if err := os.WriteFile(model, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(testhelpers.EnsureTool(t, config.GoBinary()), "run", "./cmd/fluxibri", "devstack", "--dry-run")
	cmd.Dir = repoRoot
	env := append([]string{"PATH=" + binDir + ":" + os.Getenv("PATH")}, os.Environ()...)
	env = append(env,
		"SMALL_MODEL_PATH="+model,
		"BIG_MODEL_PATH=",
		"CGO_ENABLED=1",
	)
	cmd.Env = env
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

func TestFluxibriDevstackModelCache(t *testing.T) {
	if os.Getenv("RUN_DEVSTACK_TESTS") == "" {
		t.Skip("devstack tests disabled")
	}
	RequireLlamaLib(t)
	repoRoot, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}

	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	if err := os.Mkdir(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	bashLog := filepath.Join(tmp, "bash.log")
	mountLog := filepath.Join(tmp, "mount.log")

	stub := func(name, content string) {
		if err := os.WriteFile(filepath.Join(binDir, name), []byte(content), 0o755); err != nil {
			t.Fatalf("stub %s: %v", name, err)
		}
	}

	stub("bash", fmt.Sprintf("#!/bin/sh\necho \"$@\" >> %s\n", bashLog))
	stub("mount", fmt.Sprintf("#!/bin/sh\necho \"$@\" >> %s\ntouch \"$2/.mounted\"\n", mountLog))
	stub("mountpoint", "#!/bin/sh\nif [ \"$1\" = \"-q\" ]; then shift; fi\n[ -f \"$1/.mounted\" ]\n")
	stub("sudo", "#!/bin/sh\nshift\n$@")
	tools := []string{"git", "cmake", "make", "g++", "curl", "git-lfs", "pkg-config", "docker", "ffmpeg"}
	for _, tname := range tools {
		stub(tname, "#!/bin/sh\nexit 0\n")
	}
	realGo2, err := exec.LookPath(config.GoBinary())
	if err != nil {
		t.Fatalf("find go: %v", err)
	}
	stub("go", "#!/bin/sh\nif [ \"$1\" = \"version\" ]; then echo go version go1.24.1 linux/amd64; exit 0; fi\nexec "+realGo2+" \"$@\"\n")

	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", binDir+":"+oldPath)
	defer os.Setenv("PATH", oldPath)

	model := filepath.Join(tmp, "model.gguf")
	if err := os.WriteFile(model, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	cacheDir := filepath.Join(tmp, "cache")
	if err := os.Mkdir(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	os.Setenv("MODEL_CACHE_SERVER", filepath.Join(tmp, "remote"))
	os.Setenv("MODEL_CACHE", cacheDir)
	defer os.Unsetenv("MODEL_CACHE_SERVER")
	defer os.Unsetenv("MODEL_CACHE")

	cmd := exec.Command(testhelpers.EnsureTool(t, config.GoBinary()), "run", "./cmd/fluxibri", "devstack", "--dry-run")
	cmd.Dir = repoRoot
	env2 := append([]string{"PATH=" + binDir + ":" + os.Getenv("PATH")}, os.Environ()...)
	env2 = append(env2,
		"SMALL_MODEL_PATH="+model,
		"BIG_MODEL_PATH=",
		"CGO_ENABLED=1",
	)
	cmd.Env = env2
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("devstack: %v\n%s", err, out)
	}
	data, err := os.ReadFile(bashLog)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if !strings.Contains(string(data), "scripts/mount_model_cache.sh") {
		t.Fatalf("mount script not invoked, log: %s", data)
	}
	if _, err := os.Stat(filepath.Join(cacheDir, ".mounted")); err != nil {
		t.Fatalf("cache not mounted: %v", err)
	}
}
