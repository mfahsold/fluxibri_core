package config

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// nm output patterns for verifying the llama build. Compiled once at startup
// to avoid repeated regexp compilation during environment checks.
var (
	repackRe = regexp.MustCompile(`[TW] .*ggml_backend_cpu_repack_buffer_type`)
	quantRe  = regexp.MustCompile(`[TW] .*quantize_row_q4_0`)
)

// WriteLlamaEnv writes CGO flags to local_env/llama_env.sh. The file can be
// sourced by shell scripts so manual builds use the same configuration as the Go
// CLI. The helper now ignores the GOARCH environment variable and always uses
// the host architecture detected by Go. Build the llama library for your machine
// before invoking this function.
func LlamaFlags() (string, string, error) {
	arch := runtime.GOARCH
	buildDir := filepath.Join("third_party", "llama.cpp", "build", arch)
	absBuildDir, err := filepath.Abs(buildDir)
	if err != nil {
		return "", "", err
	}
	includeDir := filepath.Join("third_party", "llama.cpp")
	absIncludeDir, err := filepath.Abs(includeDir)
	if err != nil {
		return "", "", err
	}
	cflags := fmt.Sprintf("-I%s -I%s/common -I%s/ggml/include", absIncludeDir, absIncludeDir, absIncludeDir)
	ldflags := fmt.Sprintf("-L%s -l:libllama.a -l:libggml-cpu.a -l:libggml.a -l:libggml-base.a -lcurl -lm -pthread -lstdc++", absBuildDir)
	return cflags, ldflags, nil
}

func WriteLlamaEnv() error {
	cflags, ldflags, err := LlamaFlags()
	if err != nil {
		return err
	}
	out := fmt.Sprintf("export CGO_CFLAGS=\"%s\"\nexport CGO_CXXFLAGS=\"%s\"\nexport CGO_LDFLAGS=\"%s\"\n", cflags, cflags, ldflags)
	if err := os.MkdirAll("local_env", 0o755); err != nil {
		return err
	}
	return os.WriteFile("local_env/llama_env.sh", []byte(out), 0o644)
}

// CheckLlamaEnv verifies that libllama.a exists for the current architecture
// and that CGO_LDFLAGS contains the correct path. It mirrors the logic from
// scripts/check_llama_env.sh so tests can depend on a single source.
func CheckLlamaEnv(ctx context.Context) error {
	arch := runtime.GOARCH
	dir := filepath.Join("third_party", "llama.cpp", "build", arch)
	lib := filepath.Join(dir, "libllama.a")
	cpu := filepath.Join(dir, "libggml-cpu.a")
	ggml := filepath.Join(dir, "libggml.a")
	base := filepath.Join(dir, "libggml-base.a")
	libs := []string{lib, cpu, ggml, base}
	for _, l := range libs {
		if _, err := os.Stat(l); err != nil {
			flags := "--arch " + arch
			if os.Getenv("LLAMA_LTO") == "1" {
				flags = "--lto " + flags
			}
			return fmt.Errorf("%s missing. Run scripts/setup_llama_cpp.sh %s", l, flags)
		}
	}
	if _, err := exec.LookPath("nm"); err != nil {
		return fmt.Errorf("'nm' not found in PATH")
	}
	cmdCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cmdCtx, "nm", "-g", lib).Output()
	if err != nil {
		return fmt.Errorf("nm failed: %w", err)
	}
	if !repackRe.Match(out) {
		out, err = exec.CommandContext(cmdCtx, "nm", "-g", cpu).Output()
		if err != nil || !repackRe.Match(out) {
			return fmt.Errorf("%s missing ggml_backend_cpu_repack_buffer_type. Run scripts/setup_llama_cpp.sh --force", lib)
		}
	}
	out, err = exec.CommandContext(cmdCtx, "nm", "-g", cpu).Output()
	if err != nil {
		return fmt.Errorf("nm failed: %w", err)
	}
	if !quantRe.Match(out) {
		return fmt.Errorf("%s built without k-quants. Run scripts/setup_llama_cpp.sh --force", cpu)
	}
	_, ldflags, err := LlamaFlags()
	if err != nil {
		return err
	}
	if env := os.Getenv("CGO_LDFLAGS"); !strings.Contains(env, ldflags) {
		return fmt.Errorf("CGO_LDFLAGS not set for llama.cpp. Run 'go run ./cmd/llama_flags > local_env/llama_env.sh && source local_env/llama_env.sh'")
	}
	return nil
}

func WriteONNXEnv() error {
	home, _ := os.UserHomeDir()
	locations := []string{
		"/usr/local/lib/libonnxruntime.so",
		filepath.Join(home, ".local", "lib", "libonnxruntime.so"),
	}
	libdir := ""
	for _, p := range locations {
		if _, err := os.Stat(p); err == nil {
			libdir = filepath.Dir(p)
			break
		}
	}
	if libdir == "" {
		if out, err := exec.Command("ldconfig", "-p").Output(); err == nil {
			for _, line := range strings.Split(string(out), "\n") {
				if strings.Contains(line, "libonnxruntime.so") {
					fields := strings.Fields(line)
					if len(fields) > 0 {
						libdir = filepath.Dir(fields[len(fields)-1])
						break
					}
				}
			}
		}
	}
	ldpath := os.Getenv("LD_LIBRARY_PATH")
	if libdir != "" {
		if ldpath != "" {
			ldpath = libdir + ":" + ldpath
		} else {
			ldpath = libdir
		}
	}
	out := fmt.Sprintf("export LD_LIBRARY_PATH=\"%s\"\n", ldpath)
	if err := os.MkdirAll("local_env", 0o755); err != nil {
		return err
	}
	return os.WriteFile("local_env/onnx_env.sh", []byte(out), 0o644)
}

func WriteLocalEnv() error {
	if err := WriteLlamaEnv(); err != nil {
		return err
	}
	return WriteONNXEnv()
}

var defaults = map[string]string{
	"REDIS_HOST":             "localhost",
	"REDIS_PORT":             "6379",
	"ORCHESTRATOR_GRPC_PORT": "9000",
	"RETRIEVER_PORT":         "9001",
	"CTX_STORE":              "redissearch",
	"HARDWARE_FILE":          "infra/hardware.yaml",
}

// envLoaded tracks whether LoadEnv has processed the .env file.
var envLoaded bool

// LoadEnv reads .env, applies defaults when values are missing and
// exports the variables. Existing environment settings take precedence.
// The function also persists CGO flags under local_env/.
func LoadEnv() error {
	vars, err := godotenv.Read(".env")
	if err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		vars = map[string]string{}
	}
	if vars == nil {
		vars = map[string]string{}
	}
	for k, v := range defaults {
		if vars[k] == "" {
			vars[k] = v
		}
	}
	for k, v := range vars {
		if os.Getenv(k) == "" {
			os.Setenv(k, v)
		}
	}
	envLoaded = true
	return WriteLocalEnv()
}

// LoadAll merges LoadEnv and Load so .env values and defaults are
// applied before Viper picks up the configuration. Use this helper
// instead of calling godotenv directly in new commands.
func LoadAll() error {
	if err := LoadEnv(); err != nil {
		return err
	}
	Load()
	return nil
}

// CheckPrerequisites validates that llama.cpp libraries and the
// RediSearch module are present. It delegates the heavy lifting to
// CheckLlamaEnv for the C libraries and then ensures `redisearch.so`
// exists in `$REDIS_MODULES_DIR` or `/usr/lib/redis/modules`.
func CheckPrerequisites(ctx context.Context) error {
	if err := CheckLlamaEnv(ctx); err != nil {
		return err
	}

	if mod := os.Getenv("REDISEARCH_MODULE"); mod != "" {
		if !filepath.IsAbs(mod) {
			if abs, err := filepath.Abs(mod); err == nil {
				mod = abs
			}
		}
		if _, err := os.Stat(mod); err == nil {
			return nil
		}
	}

	dir := os.Getenv("REDIS_MODULES_DIR")
	if dir == "" {
		dir = "/usr/lib/redis/modules"
	}
	if !filepath.IsAbs(dir) {
		if abs, err := filepath.Abs(dir); err == nil {
			dir = abs
		}
	}
	mod := filepath.Join(dir, "redisearch.so")
	if _, err := os.Stat(mod); err != nil {
		return fmt.Errorf("redisearch.so not found in %s", dir)
	}
	return nil
}
