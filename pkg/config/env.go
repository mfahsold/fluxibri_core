package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// WriteLocalEnv writes CGO flags to local_env/llama_env.sh.
// The file can be sourced by shell scripts so manual builds
// use the same configuration as the Go CLI.
func WriteLocalEnv() error {
	arch := os.Getenv("GOARCH")
	if arch == "" {
		arch = runtime.GOARCH
	}
	dir := filepath.Join("third_party", "llama.cpp", "build", arch)
	cflags := fmt.Sprintf("-Ithird_party/llama.cpp/llama.cpp -Ithird_party/llama.cpp/llama.cpp/common")
	ldflags := fmt.Sprintf("-L%s -llama -lcurl -pthread -lstdc++", dir)
	out := fmt.Sprintf("export CGO_CFLAGS=\"%s\"\nexport CGO_CXXFLAGS=\"%s\"\nexport CGO_LDFLAGS=\"%s\"\n", cflags, cflags, ldflags)
	if err := os.MkdirAll("local_env", 0o755); err != nil {
		return err
	}
	return os.WriteFile("local_env/llama_env.sh", []byte(out), 0o644)
}
