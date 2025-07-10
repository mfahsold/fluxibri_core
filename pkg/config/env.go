package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/joho/godotenv"
)

// WriteLocalEnv writes CGO flags to local_env/llama_env.sh. The file can be
// sourced by shell scripts so manual builds use the same configuration as the Go
// CLI. The helper now ignores the GOARCH environment variable and always uses
// the host architecture detected by Go. Build the llama library for your machine
// before invoking this function.
func WriteLocalEnv() error {
	arch := runtime.GOARCH
	buildDir := filepath.Join("third_party", "llama.cpp", "build", arch)
	absBuildDir, err := filepath.Abs(buildDir)
	if err != nil {
		return err
	}
	includeDir := filepath.Join("third_party", "llama.cpp")
	absIncludeDir, err := filepath.Abs(includeDir)
	if err != nil {
		return err
	}
	cflags := fmt.Sprintf("-I%s -I%s/common", absIncludeDir, absIncludeDir)
	ldflags := fmt.Sprintf("-L%s -l:libllama.a -lcurl -pthread -lstdc++", absBuildDir)
	out := fmt.Sprintf("export CGO_CFLAGS=\"%s\"\nexport CGO_CXXFLAGS=\"%s\"\nexport CGO_LDFLAGS=\"%s\"\n", cflags, cflags, ldflags)
	if err := os.MkdirAll("local_env", 0o755); err != nil {
		return err
	}
	return os.WriteFile("local_env/llama_env.sh", []byte(out), 0o644)
}

var defaults = map[string]string{
	"REDIS_HOST":             "localhost",
	"REDIS_PORT":             "6379",
	"ORCHESTRATOR_GRPC_PORT": "9000",
	"RETRIEVER_PORT":         "9001",
}

// LoadEnv reads .env, applies defaults when values are missing and
// exports the variables. Existing environment settings take precedence.
// The function also persists CGO flags under local_env/.
func LoadEnv() error {
	vars, err := godotenv.Read(".env")
	if err != nil && !os.IsNotExist(err) {
		return err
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
